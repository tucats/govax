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
		"    I = 3; J = 4;",
		"    A(I * J + 1) = B(I * J + 1) + A(I * J + 1);",
		"    PUT SKIP LIST(A(13));",
		"END T;")

	Optimize(prog.Program)

	if n := strings.Count(strings.Join(generate(t, prog, true), "\n"), "MULL"); n != 1 {
		t.Errorf("I*J is computed %d times, want 1", n)
	}
}

// TestLoopInvariants: a computation the loop doesn't change is computed
// before it; a division in a block that doesn't run on every trip stays,
// so that a loop whose trips never reach it doesn't divide by zero.
func TestLoopInvariants(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE X(10) FIXED BINARY(31), (I, J, K, M, Y) FIXED BINARY(31);",
		"    J = 3; K = 5; M = 0; Y = 0;",
		"    DO I = 1 TO 10;",
		"        X(I) = J * K + I;",
		"        IF I > 50 THEN Y = Y + 100 / M;",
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
