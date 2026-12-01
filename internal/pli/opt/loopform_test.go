package opt

import (
	"slices"
	"strings"
	"testing"
)

// TestACBL: a BY loop of a variable step is closed by one ACBL, its test
// joined to its step.
func TestACBL(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (K, P, S) FIXED BINARY(31);",
		"    P = 3; S = 0;",
		"    DO K = 1 TO 100 BY P;",
		"        S = S + K;",
		"    END;",
		"    PUT SKIP LIST(S);",
		"END T;")

	Optimize(prog.Program)
	code := generate(t, prog, true)

	if !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "ACBL #100,") }) {
		t.Errorf("no ACBL closes the loop:\n%s", strings.Join(code, "\n"))
	}
}

// TestStrengthReduction: a packed element's index is a byte offset
// stepped with the loop, not the variable multiplied by the element's
// size on each reference.
func TestStrengthReduction(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE BAL(20) FIXED DECIMAL(11,2), I FIXED BINARY(31);",
		"    DO I = 1 TO 20;",
		"        BAL(I) = BAL(I) + 1;",
		"    END;",
		"    PUT SKIP LIST(BAL(20));",
		"END T;")

	Optimize(prog.Program)
	code := generate(t, prog, true)
	text := strings.Join(code, "\n")

	if strings.Contains(text, "MULL2 #6,") {
		t.Errorf("the index is still multiplied:\n%s", text)
	}

	if !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "ADDL2 #6,R") }) {
		t.Errorf("no byte offset steps by 6:\n%s", text)
	}
}
