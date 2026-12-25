package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// heldElements are how many temporaries LoopElements made in the
// program's first routine.
func heldElements(prog compiled) int {
	n := 0

	for _, s := range prog.Routines[0].Slots {
		if strings.HasPrefix(s.Name, "$L") && strings.Contains(s.Note, "held through its loop") {
			n++
		}
	}

	return n
}

// TestLoopElements: elements.go's example. The element a matrix product's
// inner loop adds into is loaded before the loop, added into in a
// register, and stored after it: the loop itself has no reference to C.
// A floating element is held the same way, by floating moves.
func TestLoopElements(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (A, B, C)(8, 8) FIXED BINARY(31), F(4) FLOAT BINARY(53), (I, J, K) FIXED BINARY(31);",
		"    GET LIST(A, B, C, F);",
		"    DO I = 1 TO 8;",
		"        DO J = 1 TO 8;",
		"            DO K = 1 TO 8;",
		"                C(I, J) = C(I, J) + A(I, K) * B(K, J);",
		"            END;",
		"        END;",
		"    END;",
		"    DO K = 1 TO 8;",
		"        F(2) = F(2) * 1.5E0 + K;",
		"    END;",
		"    PUT SKIP LIST(C(1, 1), F(2));",
		"END T;")

	Optimize(prog.Program)

	var loads, stores, floats int

	for _, b := range prog.Routines[0].Blocks {
		for _, st := range b.Stmts {
			text := ir.Statement(st)

			switch {
			case strings.HasPrefix(text, "assign $L") && strings.Contains(text, "= C"):
				loads++
			case strings.HasPrefix(text, "assign C") && strings.Contains(text, "$L"):
				stores++
			case strings.HasPrefix(text, "float $L") && strings.Contains(text, "= F+8"),
				strings.HasPrefix(text, "float F+8") && strings.Contains(text, "= $L"):
				floats++
			}
		}
	}

	if loads != 1 || stores != 1 || floats != 2 {
		t.Errorf("%d loads of C's element, %d stores of it, %d moves of F's: want 1, 1, and 2\n%s", loads, stores, floats, ir.Dump(prog.Program))
	}

	// The inner loop: the product added into a register.
	code := strings.Join(generate(t, prog, true), "\n")

	i := strings.Index(code, "MULL3 T.A")
	if i < 0 {
		t.Fatalf("no product in\n%s", code)
	}

	next := strings.SplitN(code[i:], "\n", 3)[1]
	if !strings.HasPrefix(next, "ADDL2 R0,R") {
		t.Errorf("after the product comes %q, want an addition into a register", next)
	}
}

// TestLoopElementsRefusals: the elements that stay in memory, each for
// one of holdElement's reasons.
func TestLoopElementsRefusals(t *testing.T) {
	t.Parallel()

	program := func(loop ...string) []string {
		lines := []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE C(8, 8) FIXED BINARY(31), W(8) FIXED BINARY(15), (I, J, K, N) FIXED BINARY(31), P POINTER;",
			"    GET LIST(C, W, I, J);",
			"    DO K = 1 TO 8;",
		}

		lines = append(lines, loop...)

		return append(lines,
			"    END;",
			"    PUT SKIP LIST(C(1, 1), N);",
			"OTHER: PROCEDURE(E);",
			"    DECLARE E FIXED BINARY(31);",
			"    PUT SKIP LIST(E);",
			"    IF E > 0 THEN CALL OTHER(E - 1);", // (calls itself, so it isn't expanded in line)
			"END OTHER;",
			"END T;")
	}

	for name, tc := range map[string]struct {
		held  int
		lines []string
	}{
		"an element, held":                    {1, program("        C(I, J) = C(I, J) + K;")},
		"two elements that may be one":        {0, program("        C(I, J) = C(I, J) + K;", "        C(J, I) = C(J, I) + 1;")},
		"a subscript the loop changes":        {0, program("        C(I, J) = C(I, J) + K;", "        J = MOD(J, 8) + 1;")},
		"a subscript that is the loop's own":  {0, program("        C(I, K) = C(I, K) + K;")},
		"an element passed by reference":      {0, program("        C(I, J) = C(I, J) + K;", "        CALL OTHER(C(I, J));")},
		"the array's address taken elsewhere": {0, append(program("        C(I, J) = C(I, J) + K;")[:3], append([]string{"    P = ADDR(C);"}, program("        C(I, J) = C(I, J) + K;")[3:]...)...)},
		"an element printed in the loop":      {0, program("        C(I, J) = C(I, J) + K;", "        PUT SKIP LIST(C(I, J));")},
		"a word, not a longword":              {0, program("        W(I) = W(I) + 1;")},
		"an access only on some trips":        {0, program("        IF K > 4 THEN C(I, J) = C(I, J) + K;")},
		"read on every trip, stored on some":  {1, program("        N = N + C(2, 3);", "        IF K > 4 THEN C(2, 3) = C(2, 3) + K;")},
		"a whole array assigned in the loop":  {0, program("        C(I, J) = C(I, J) + K;", "        IF K = 8 THEN C = 0;")},
		"a scalar, which is the allocator's":  {0, program("        N = N + K;")},
	} {
		prog := lowerWith(t, true, tc.lines...)
		Optimize(prog.Program)

		if got := heldElements(prog); got != tc.held {
			t.Errorf("%s: %d elements held, want %d\n%s", name, got, tc.held, ir.Dump(prog.Program))
		}
	}

	// Under /DEBUG nothing is held: the debugger reads elements from
	// memory.
	prog := lowerWith(t, true, program("        C(I, J) = C(I, J) + K;")...)
	prog.DebugSymbols = true

	Optimize(prog.Program)

	if got := heldElements(prog); got != 0 {
		t.Errorf("under /DEBUG, %d elements held", got)
	}
}

// TestSubscriptsLeaveLoops: a subscript's arithmetic moves out of a loop
// from blocks that don't run on every trip (invariant.go's "a
// subscript's own arithmetic"): neither arm of the IF computes I*8 + J.
// A division in the same place stays where it is.
func TestSubscriptsLeaveLoops(t *testing.T) {
	t.Parallel()

	inLoop := func(statement string, kind ir.OpKind) bool {
		prog := lowerWith(t, true,
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE C(8, 8) FIXED BINARY(31), A(100) FIXED BINARY(31), (I, J, K, N, M) FIXED BINARY(31);",
			"    GET LIST(N, I, J, M, A, C);",
			"    DO K = 1 TO N;",
			"        IF A(K) > 0 THEN "+statement,
			"        ELSE C(I, J) = C(I, J) - 1;",
			"    END;",
			"    PUT SKIP LIST(C(I, J));",
			"END T;")

		Optimize(prog.Program)

		return loopOfComputation(t, routineNamed(t, prog, "T"), kind)
	}

	if inLoop("C(I, J) = C(I, J) + A(K);", ir.Mul) {
		t.Errorf("I*8 is still computed in the loop")
	}

	if !inLoop("C(I, J) = C(I, J) + 100 / M;", ir.Div) {
		t.Errorf("100 / M was moved out of the arm that guards it")
	}
}

// TestSteppedSubscripts: strength.go's "any subscript with a
// multiplication in it". B(K, J)'s element number, K*40 + J, is stepped
// by 40 with K: the inner loop has no multiplication but the product
// itself, and the stepping is an addition of 40 beside K's own step.
func TestSteppedSubscripts(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (A, B)(40, 40) FIXED BINARY(31), (J, K, N, S) FIXED BINARY(31);",
		"    GET LIST(A, B, J, N);",
		"    S = 0;",
		"    DO K = 1 TO N;",
		"        S = S + B(K, J);",
		"    END;",
		"    PUT SKIP LIST(S);",
		"END T;")

	Optimize(prog.Program)

	code := generate(t, prog, true)

	// The loop: from its label back to the instruction that closes it.
	end := slices.IndexFunc(code, func(line string) bool { return strings.HasPrefix(line, "AOBLEQ ") })
	if end < 0 {
		t.Fatalf("no loop closed by AOBLEQ in\n%s", strings.Join(code, "\n"))
	}

	start := end
	for start > 0 && !strings.HasSuffix(code[start], ":") {
		start--
	}

	loop := strings.Join(code[start:end+1], "\n")

	if strings.Contains(loop, "MULL") || !strings.Contains(loop, "ADDL2 #40,R") {
		t.Errorf("the loop multiplies, or doesn't step by 40:\n%s", loop)
	}
}
