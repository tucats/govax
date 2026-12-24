package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// simplified is the optimized code of a main procedure with the
// declarations and statements given, after reading its variables' values
// from the terminal, so that the compiler knows nothing of them.
func simplified(t *testing.T, lines ...string) string {
	t.Helper()

	source := append([]string{
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (X, Y, Z, I) FIXED BINARY(31), W FIXED BINARY(15), A(100) FIXED BINARY(31);",
		"    GET LIST(X, I, W);",
	}, lines...)
	source = append(source, "    PUT SKIP LIST(Y, Z);", "END T;")

	prog := lowerWith(t, true, source...)
	Optimize(prog.Program)

	return strings.Join(generate(t, prog, true), "\n")
}

// count is how many of code's instructions have the opcode given (ADDL
// counts ADDL2 and ADDL3).
func count(code, opcode string) int {
	n := 0

	for _, line := range strings.Split(code, "\n") {
		if strings.HasPrefix(line, opcode) {
			n++
		}
	}

	return n
}

// TestSimplifyConstants: simplify.go's rules that gather constants, each
// where it is safe and where it isn't.
func TestSimplifyConstants(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		what, statement string
		has             []string
		adds            int
	}{
		{"constants pushing the same way are one", "Y = 1 + X + 2;", []string{"#3,"}, 1},
		{"and across a multiplication's scale", "Y = 2 * X * 4;", []string{"MULL3 T.X(FP),#8,", "#8,T.X(FP)"}, 0},
		{"constants pushing opposite ways aren't joined for an X that could be anything: X + 5 might overflow where X + 2 doesn't",
			"Y = (X + 5) - 3;", []string{"#5,", "#-3,"}, 2},
		{"but are for an X too small for X + 5 to overflow, here a FIXED BINARY(15) value", "Y = (W + 5) - 3;", []string{"#2,"}, 1},
		{"as are the terms round a variable no larger", "Y = (W + 5) + (W - 7) + 1;", []string{"#-1,"}, 2},
		{"multiplying by one and adding zero do nothing", "Y = X * 1 + 0;", []string{"MOVL T.X(FP),"}, 0},
	} {
		code := simplified(t, "    "+c.what[:0]+c.statement)

		found := false
		for _, want := range c.has {
			found = found || strings.Contains(code, want)
		}

		if !found {
			t.Errorf("%s: %s has none of %q:\n%s", c.what, c.statement, c.has, code)
		}

		if n := count(code, "ADDL"); n != c.adds {
			t.Errorf("%s: %s has %d additions, want %d:\n%s", c.what, c.statement, n, c.adds, code)
		}
	}
}

// TestSimplifySubscripts: a subscript's constant part goes into the
// element's displacement, so A(I + 1) and A(I - 1) are both A indexed by
// I, at two displacements, and nothing is added.
func TestSimplifySubscripts(t *testing.T) {
	t.Parallel()

	code := simplified(t, "    Y = A(I + 1) + A(I - 1);", "    Z = A(2 * I + 3);")

	for _, want := range []string{"T.A(FP)[", "T.A-8(FP)[", "T.A+8(FP)["} {
		if !strings.Contains(code, want) {
			t.Errorf("no %q in\n%s", want, code)
		}
	}

	if n := count(code, "ADDL3 T.I") + count(code, "ADDL3 #1,") + count(code, "ADDL2 #"); n != 0 {
		t.Errorf("a subscript's constant is still added:\n%s", code)
	}
}

// TestSimplifyMod: MOD by a power of two is a mask; by another constant,
// of a value known not to be negative, the remainder with no test of its
// sign; and of a value that may be negative, the test stays.
func TestSimplifyMod(t *testing.T) {
	t.Parallel()

	mask := simplified(t, "    Y = MOD(X, 8);")
	if !strings.Contains(mask, "BICL3 #-8,T.X(FP),") || count(mask, "DIVL") != 0 {
		t.Errorf("MOD(X, 8) isn't X's low bits:\n%s", mask)
	}

	// I is 1 or more wherever it is read: a DO variable started at 1 and
	// stepped by 1.
	// (K isn't read from the terminal: a variable GET stores into may
	// hold anything.)
	known := simplified(t, "    DECLARE K FIXED BINARY(31);", "    DO K = 1 TO 50;", "        Y = Y + MOD(K * 7, 13);", "    END;")
	if count(known, "DIVL") != 1 || count(known, "BLSS") != 0 || strings.Contains(known, "#13,R") && count(known, "ADDL2 #13") != 0 {
		t.Errorf("MOD of a value that can't be negative still tests its sign:\n%s", known)
	}

	unknown := simplified(t, "    Y = MOD(X, 13);")
	if count(unknown, "BLSS")+count(unknown, "BGEQ") == 0 {
		t.Errorf("MOD of a value that may be negative lost its test:\n%s", unknown)
	}
}

// TestRanges: ranges.go's example, and a variable read before it is
// stored, which has no range.
func TestRanges(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (N, I, U, V) FIXED BINARY(31);",
		"    N = 17;",
		"    DO I = 1 TO 1500;",
		"        N = MOD(N * 57 + 91, 211);",
		"    END;",
		"    V = U + 1;",
		"    U = 3;",
		"    PUT SKIP LIST(N, V);",
		"END T;")

	// As the pass sees it the second time it runs. The first time, the
	// remainder's range includes what MOD's correction for a negative
	// remainder would store, a range that feeds itself and so can only
	// be called "0 or more". That is enough to settle the correction's
	// test, which takes the correction out, and what is left has the
	// exact range.
	run(prog.Program, []Pass{{"flatten", Flatten}, {"forward", Forward}, {"simplify", Simplify}, {"forward", Forward}})

	r := routineNamed(t, prog, "T")
	rg := newRanges(r, NewStorage(r, Summarize(prog.Program)))

	// The range of a variable where the PUT statement reads it: the
	// statement's first read of the slot, the address taken for its
	// item's descriptor not being one.
	last := func(name string) (interval, bool) {
		slot := slotNamed(t, r, name)

		var (
			found interval
			ok    bool
		)

		for _, b := range r.Blocks {
			for i, st := range b.Stmts {
				for _, read := range readsOfSlots(st, nil, map[*ir.Slot]bool{slot: true}) {
					rg.at = site{b, i}
					found, ok = rg.ofSlot(read)
				}
			}
		}

		return found, ok
	}

	if n, ok := last("N"); !ok || n.lo != 0 || n.hi != 210 {
		t.Errorf("N's range is %v (%v), want from 0 to 210", n, ok)
	}

	if i, ok := last("I"); !ok || i.lo != 1 {
		t.Errorf("I's range is %v (%v), want from 1", i, ok)
	}

	// U's one read, in V = U + 1, comes before its store.
	if u, ok := last("U"); ok {
		t.Errorf("U, read before it is stored, has the range %v", u)
	}
}
