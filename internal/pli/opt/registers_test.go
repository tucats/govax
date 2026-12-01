package opt

import (
	"slices"
	"strings"
	"testing"
)

// TestRegisters: a loop's variables are register cells, and AOBLEQ closes
// the loop on one; a variable PUT LIST writes is a cell too, its home
// written before the PUT's calls; a variable an ON-unit writes out by PUT
// LIST, which reaches it only by its address, stays in memory.
func TestRegisters(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, S, DONE) FIXED BINARY(31);",
		"    ON FINISH PUT SKIP LIST(DONE);",
		"    S = 0; DONE = 0;",
		"    DO I = 1 TO 10;",
		"        S = S + I;",
		"        DONE = DONE + 1;",
		"    END;",
		"    PUT SKIP LIST(S);",
		"END T;")

	Optimize(prog.Program)

	r := routineNamed(t, prog, "T")
	cells := cellsOf(r)

	if !slices.Contains(cells, "I") || !slices.Contains(cells, "S") || slices.Contains(cells, "DONE") {
		t.Errorf("cells %v: want I and S, and not DONE, which the ON-unit writes out", cells)
	}

	code := generate(t, prog, true)
	text := strings.Join(code, "\n")

	if !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "AOBLEQ #10,R") }) {
		t.Errorf("no AOBLEQ on a register:\n%s", text)
	}

	if !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "MOVL R") && strings.HasSuffix(s, ",T.S(FP)") }) {
		t.Errorf("S's home isn't written before the PUT:\n%s", text)
	}
}
