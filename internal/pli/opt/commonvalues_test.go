package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// upTo runs the passes before the one named, and the expansion of calls
// in line where Optimize does it.
func upTo(prog compiled, name string) {
	for i, p := range Passes {
		if p.Name == name {
			return
		}

		if i == inlineAfter() {
			Inline(prog.Program)
		}

		run(prog.Program, Passes[i:i+1])
	}
}

// computationsOf counts the statements and terminators of a routine that
// compute an operation of the kind given.
func computationsOf(r *ir.Routine, kind ir.OpKind) int {
	n := 0

	count := &rewriter{value: func(v ir.Value) ir.Value {
		if op, ok := v.(*ir.Op); ok && op.Kind == kind {
			n++
		}

		return v
	}}

	for _, b := range r.Blocks {
		count.stmts(b.Stmts)
		count.term(b.End)
	}

	return n
}

// TestCommonValues: commonvalues.go's example. ROW * COL is computed in
// an IF's test and three times in its DO group, in another block; after
// the pass it is computed once, into a temporary, which the group reads.
// (A product, which simplify.go can't fold into a subscript's
// displacement as it would a sum with a constant.)
func TestCommonValues(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (BOARD, COUNT)(100) FIXED BINARY(31), (ROW, COL) FIXED BINARY(31);",
		"    GET LIST(ROW, COL, BOARD, COUNT);",
		"    IF BOARD(ROW * COL) = 0 THEN DO;",
		"        BOARD(ROW * COL) = 1;",
		"        COUNT(ROW * COL) = COUNT(ROW * COL) + 1;",
		"    END;",
		"    PUT SKIP LIST(BOARD(1), COUNT(1));",
		"END T;")

	upTo(prog, "common values")
	r := routineNamed(t, prog, "T")

	if n := computationsOf(r, ir.Mul); n != 2 {
		t.Fatalf("%d products before the pass, want 2: the test's, and the group's, which cse.go made one\n%s", n, ir.Dump(prog.Program))
	}

	CommonValues(r, NewStorage(r, Summarize(prog.Program)))

	if err := ir.Check(r); err != nil {
		t.Fatal(err)
	}

	if n := computationsOf(r, ir.Mul); n != 1 {
		t.Errorf("%d products after the pass, want 1\n%s", n, ir.Dump(prog.Program))
	}

	if !slices.ContainsFunc(r.Slots, func(s *ir.Slot) bool { return strings.HasPrefix(s.Name, "$G") }) {
		t.Errorf("no temporary of the pass's")
	}
}

// TestCommonValuesRefusals: the value isn't reused where one way to the
// second computation changes what it reads, where a way doesn't compute
// it at all, or where a call between may change a variable an ON-unit
// sets; and a variable's own step stays a step.
func TestCommonValuesRefusals(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		lines []string
		kind  ir.OpKind
		want  int
	}{
		// ROW changes on one way from the first product to the second.
		{"an operand changed on one way", []string{
			"    DECLARE (A, B)(100) FIXED BINARY(31), (ROW, COL, N) FIXED BINARY(31);",
			"    GET LIST(ROW, COL, N, A, B);",
			"    A(ROW * COL) = 1;",
			"    IF N > 0 THEN ROW = ROW + 1;",
			"    B(ROW * COL) = 2;",
			"    PUT SKIP LIST(A(1), B(1));",
		}, ir.Mul, 2},
		// Only the THEN part computes it before the last statement.
		{"computed on one way only", []string{
			"    DECLARE (A, B)(100) FIXED BINARY(31), (ROW, COL, N) FIXED BINARY(31);",
			"    GET LIST(ROW, COL, N, A, B);",
			"    IF N > 0 THEN A(ROW * COL) = 1;",
			"    B(ROW * COL) = 2;",
			"    PUT SKIP LIST(A(1), B(1));",
		}, ir.Mul, 2},
		// Computed on both ways: once on each, and the last reuses it.
		{"computed on every way", []string{
			"    DECLARE (A, B)(100) FIXED BINARY(31), (ROW, COL, N) FIXED BINARY(31);",
			"    GET LIST(ROW, COL, N, A, B);",
			"    IF N > 0 THEN A(ROW * COL) = 1;",
			"    ELSE A(ROW * COL) = 3;",
			"    B(ROW * COL) = 2;",
			"    PUT SKIP LIST(A(1), B(1));",
		}, ir.Mul, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lines := slices.Concat([]string{"T: PROCEDURE OPTIONS(MAIN);"}, tc.lines, []string{"END T;"})
			prog := lowerWith(t, true, lines...)

			upTo(prog, "common values")
			r := routineNamed(t, prog, "T")
			CommonValues(r, NewStorage(r, Summarize(prog.Program)))

			if err := ir.Check(r); err != nil {
				t.Fatal(err)
			}

			if n := computationsOf(r, tc.kind); n != tc.want {
				t.Errorf("%d computations after the pass, want %d\n%s", n, tc.want, ir.Dump(prog.Program))
			}
		})
	}
}

// TestGuardedValues: a value in the right-hand side of an & or an | is
// computed only if the left side didn't settle the test. No pass may
// compute it before the test (cse.go, commonvalues.go) or before the
// loop (invariant.go): with N zero, these programs would divide by zero,
// as they did from Phase 131 until Phase 205 found it.
func TestGuardedValues(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		lines []string
	}{
		{"twice in one test", []string{
			"    IF N ^= 0 & 100 / N > 3 & 100 / N < 9 THEN S = 1;",
		}},
		{"with |", []string{
			"    IF N = 0 | 100 / N > 3 | 100 / N < 1 THEN S = 1;",
		}},
		{"in a loop it doesn't change in", []string{
			"    DO I = 1 TO 10;",
			"        IF N ^= 0 & 100 / N > 3 THEN S = S + 1;",
			"        S = S + I;",
			"    END;",
		}},
		{"in two tests", []string{
			"    IF N ^= 0 & 100 / N > 3 THEN S = 1;",
			"    IF N ^= 0 & 100 / N < 9 THEN S = S + 2;",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lines := slices.Concat([]string{
				"T: PROCEDURE OPTIONS(MAIN);",
				"    DECLARE (N, S, I) FIXED BINARY(31);",
				"    GET LIST(N);",
				"    S = 0;",
			}, tc.lines, []string{
				"    PUT SKIP LIST(S);",
				"END T;",
			})

			prog := lowerWith(t, true, lines...)
			Optimize(prog.Program)

			// Every division is in a test's own right-hand side still:
			// none is a statement of its own, where it would be
			// computed whatever the left side said.
			for _, b := range routineNamed(t, prog, "T").Blocks {
				for _, st := range b.Stmts {
					divides := false

					(&rewriter{value: func(v ir.Value) ir.Value {
						if op, ok := v.(*ir.Op); ok && op.Kind == ir.Div {
							divides = true
						}

						return v
					}}).stmt(st)

					if divides {
						t.Errorf("a division moved out of its test: %s\n%s", ir.Statement(st), ir.Dump(prog.Program))
					}
				}
			}
		})
	}
}

// TestGuardedValuesOf: what guardedValues marks. The leftmost comparison
// of a test is always made; everything to the right of an & or an |, at
// any depth, only sometimes.
func TestGuardedValuesOf(t *testing.T) {
	t.Parallel()

	load := func(name string) *ir.Load {
		return &ir.Load{From: ir.Mem{Slot: &ir.Slot{Name: name, Size: 4}}, W: ir.Long}
	}

	a, b, c, d := load("A"), load("B"), load("C"), load("D")
	zero := func() ir.Value { return &ir.Const{W: ir.Long} }

	cmp := func(v ir.Value) ir.Cond { return &ir.Cmp{Rel: ir.Gt, Left: v, Right: zero()} }

	// (A > 0 & B > 0) | ^(C > 0 & D > 0)
	test := &ir.Or{
		Left:  &ir.And{Left: cmp(a), Right: cmp(b)},
		Right: &ir.Not{Of: &ir.And{Left: cmp(c), Right: cmp(d)}},
	}

	guarded := guardedValues(&ir.Branch{If: test})

	if guarded[a] || !guarded[b] || !guarded[c] || !guarded[d] {
		t.Errorf("guarded: A %v, B %v, C %v, D %v; want only A not", guarded[a], guarded[b], guarded[c], guarded[d])
	}

	if guardedValues(&ir.Branch{If: cmp(a)}) != nil || guardedValues(&ir.Jump{}) != nil {
		t.Errorf("a test with no & or |, or a jump, has guarded values")
	}
}
