package opt

import (
	"strings"
	"testing"
)

// TestLinkage: linkage.go's FIB, its parameter read through AP, no static
// link saved or passed, and its value returned in R0; and a procedure
// whose parameter a nested one reads keeps the parameter's copy. The
// nested one keeps the link it is given, but where it arrived, in R1 (the
// register allocator's doing): nothing reads its frame's copy, so there
// is none.
func TestLinkage(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"R: PROCEDURE OPTIONS(MAIN);",
		"    PUT SKIP LIST(FIB(10), OUTER(3));",
		"FIB: PROCEDURE(N) RETURNS(FIXED BINARY(31));",
		"    DECLARE N FIXED BINARY(31);",
		"    IF N < 2 THEN RETURN(N);",
		"    RETURN(FIB(N - 1) + FIB(N - 2));",
		"END FIB;",
		"OUTER: PROCEDURE(K) RETURNS(FIXED BINARY(31));",
		"    DECLARE K FIXED BINARY(31);",
		"    RETURN(INNER());",
		"INNER: PROCEDURE RETURNS(FIXED BINARY(31));",
		"    RETURN(K * 2);",
		"END INNER;",
		"END OUTER;",
		"END R;")

	Optimize(prog.Program)
	var code []string

	// The instructions only: the storage map still names the slots.
	for _, line := range generate(t, prog, true) {
		if !strings.Contains(line, " = ") {
			code = append(code, line)
		}
	}

	text := strings.Join(code, "\n")

	for _, want := range []string{
		"CMPL @4(AP),#2",
		"MOVL @4(AP),R0\nRET",
		"MOVL 4(AP),R.OUTER.K(FP)", // INNER reads K through OUTER's frame
		"MULL3 @R.OUTER.K(R1),#2,R0",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}

	for _, unwanted := range []string{"R.FIB.$LINK", "R.FIB.N(FP)", "R.FIB.$$RESULT", "R.OUTER.INNER.$LINK(FP)"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("%q is left in\n%s", unwanted, text)
		}
	}
}

// TestLongResults: a function's longword value is received as a longword,
// not as the quadword R0 and R1 are, so it can stay in a register: the
// caller of a FIXED BINARY(31) function and of a POINTER function stores
// no quadword in its frame. A FLOAT BINARY(53) function's value is all
// of R0 and R1, and is still stored as one.
func TestLongResults(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (N, K) FIXED BINARY(31), X FLOAT BINARY(53);",
		"    DECLARE 1 CELL BASED(P), 2 NEXT POINTER, 2 COUNT FIXED BINARY(31);",
		"    DECLARE P POINTER;",
		"    GET LIST(N);",
		"    K = TWICE(N) + 1;",
		"    P = FIND(K);",
		"    P->COUNT = P->COUNT + K;",
		"    X = HALF(N);",
		"    PUT LIST(K, X);",
		"TWICE: PROCEDURE(A) RETURNS(FIXED BINARY(31));",
		"    DECLARE A FIXED BINARY(31);",
		"    RETURN(A + A);",
		"END TWICE;",
		"FIND: PROCEDURE(A) RETURNS(POINTER);",
		"    DECLARE A FIXED BINARY(31), Q POINTER;",
		"    ALLOCATE CELL SET(Q);",
		"    Q->COUNT = A;",
		"    RETURN(Q);",
		"END FIND;",
		"HALF: PROCEDURE(A) RETURNS(FLOAT BINARY(53));",
		"    DECLARE A FIXED BINARY(31);",
		"    RETURN(A / 2.0E0);",
		"END HALF;",
		"END T;")
	Optimize(prog.Program)

	text := strings.Join(generate(t, prog, true), "\n")

	main, _, _ := strings.Cut(text, ".ENTRY T.TWICE,")

	if n := strings.Count(main, "MOVQ R0,"); n != 1 {
		t.Errorf("T stores %d functions' values as quadwords: want HALF's alone:\n%s", n, main)
	}

	for _, want := range []string{"CALLS #1,G^T.TWICE\nADDL3 R0,#1,", "CALLS #1,G^T.FIND\nMOVL R0,"} {
		if !strings.Contains(main, want) {
			t.Errorf("no %q in T: a longword value isn't used from R0:\n%s", want, main)
		}
	}
}
