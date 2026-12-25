package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// loopOfComputation is whether the block computing an operation of the
// kind given (the first one found) is in a loop, after the passes.
func loopOfComputation(t *testing.T, r *ir.Routine, kind ir.OpKind) bool {
	t.Helper()

	g := NewGraph(r)

	for _, b := range r.Blocks {
		found := false

		rw := &rewriter{inner: true, value: func(v ir.Value) ir.Value {
			if op, ok := v.(*ir.Op); ok && op.Kind == kind {
				found = true
			}

			return v
		}}
		rw.stmts(b.Stmts)
		rw.term(b.End)

		if found {
			return g.LoopOf(b) != nil
		}
	}

	t.Fatalf("no %s in %s", kind, r.Name)

	return false
}

// TestCommonSubexpressions: a subscript computed twice in a statement is
// computed once.
func TestCommonSubexpressions(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (A, B)(100) FIXED BINARY(31), (I, J) FIXED BINARY(31);",
		"    GET LIST(I, J);",
		"    A(I * J + 1) = B(I * J + 1) + A(I * J + 1);",
		"    PUT SKIP LIST(A(13));",
		"END T;")

	Optimize(prog.Program)

	if n := strings.Count(strings.Join(generate(t, prog, true), "\n"), "MULL"); n != 1 {
		t.Errorf("I*J is computed %d times, want 1", n)
	}
}

// TestCommonSubexpressionsSameEveryTime: two computations as large as each
// other, each made twice in one statement, are given their temporaries in
// one order every time: the choice between them doesn't follow the order a
// Go map's keys come out in, which differs from run to run (Phase 133
// found PCALC's image differing one build in five).
func TestCommonSubexpressionsSameEveryTime(t *testing.T) {
	t.Parallel()

	source := []string{
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (A, B)(100) FIXED BINARY(31), (I, J, K, L) FIXED BINARY(31);",
		"    GET LIST(I, J, K, L);",
		"    A(I * J) = B(K * L) + A(I * J) + B(K * L);",
		"    PUT SKIP LIST(A(12));",
		"END T;",
	}

	var first string

	for k := range 20 {
		prog := lowerWith(t, true, source...)
		Optimize(prog.Program)

		code := strings.Join(generate(t, prog, true), "\n")
		if k == 0 {
			first = code
		} else if code != first {
			t.Fatalf("compilation %d differs from the first", k+1)
		}
	}
}

// TestLoopInvariants: a computation the loop doesn't change is computed
// before it; a division in a block that doesn't run on every trip stays,
// so that a loop whose trips never reach it doesn't divide by zero. (The
// test is one the loop's bounds don't settle: I > 50 here would be known
// never to hold, flowranges.go, and the division would be gone.)
func TestLoopInvariants(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE X(10) FIXED BINARY(31), (I, J, K, M, Y) FIXED BINARY(31);",
		"    GET LIST(J, K, M); Y = 0;",
		"    DO I = 1 TO 10;",
		"        X(I) = J * K + I;",
		"        IF I > 5 THEN Y = Y + 100 / M;",
		"    END;",
		"    PUT SKIP LIST(X(2), Y);",
		"END T;")

	Optimize(prog.Program)
	r := routineNamed(t, prog, "T")

	if loopOfComputation(t, r, ir.Mul) {
		t.Errorf("J*K is still computed in the loop:\n%s", ir.Dump(prog.Program))
	}

	if !loopOfComputation(t, r, ir.Div) {
		t.Errorf("100/M was moved out of its block:\n%s", ir.Dump(prog.Program))
	}
}
