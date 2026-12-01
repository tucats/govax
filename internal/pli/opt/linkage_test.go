package opt

import (
	"strings"
	"testing"
)

// TestLinkage: linkage.go's FIB, its parameter read through AP, no static
// link saved or passed, and its value returned in R0; and a procedure
// whose parameter a nested one reads keeps the parameter's copy, as one
// whose link the nested one walks keeps its link.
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
		"MOVL R1,R.OUTER.INNER.$LINK(FP)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}

	for _, unwanted := range []string{"R.FIB.$LINK", "R.FIB.N(FP)", "R.FIB.$$RESULT"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("%q is left in\n%s", unwanted, text)
		}
	}
}
