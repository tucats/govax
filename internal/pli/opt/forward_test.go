package opt

import (
	"slices"
	"strings"
	"testing"
)

// TestForward: forward.go's example. N's constant reaches the loop's limit
// across blocks, the test on the way in is settled and goes, the limit's
// control slot is never stored, and AOBLEQ closes the loop on the
// constant.
func TestForward(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, N, S) FIXED BINARY(31);",
		"    S = 0;",
		"    N = 64;",
		"    DO I = 1 TO N;",
		"        S = S + I;",
		"    END;",
		"    PUT SKIP LIST(S);",
		"END T;")

	Optimize(prog.Program)
	code := generate(t, prog, true)
	text := strings.Join(code, "\n")

	if !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "AOBLEQ #64,T.I(FP),") }) {
		t.Errorf("no AOBLEQ #64 closes the loop:\n%s", text)
	}

	if strings.Contains(text, "T.$E") || strings.Contains(text, "CMPL T.I(FP)") {
		t.Errorf("the limit's slot or the test on the way in is left:\n%s", text)
	}
}

// TestForwardKeepsFrameLinks: the static link and an ON-unit's argument
// list stay stored in the frame, where nested routines and the condition
// handler read them, though the routine's own statements read them once
// or not at all.
func TestForwardKeepsFrameLinks(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE N FIXED BINARY(31);",
		"    N = 0;",
		"    CALL P;",
		"P:  PROCEDURE;",
		"    ON ZERODIVIDE PUT SKIP LIST(ONCODE());",
		"    N = 1 / N;",
		"END P;",
		"END T;")

	Optimize(prog.Program)
	text := strings.Join(generate(t, prog, true), "\n")

	for _, want := range []string{"MOVL R1,T.P.$LINK(FP)", "$ARGLIST(FP)"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}
