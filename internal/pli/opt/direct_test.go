package opt

import (
	"strings"
	"testing"
)

// TestStoreDirect: direct.go's example. GET LIST's value, converted from
// packed decimal, goes straight into a FIXED BINARY(31) variable; a
// FIXED BINARY(15) one, which needs a conversion of its own, still gets
// it through the temporary.
func TestStoreDirect(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE N FIXED BINARY(31), W FIXED BINARY(15), F FLOAT BINARY(53), K FIXED BINARY(31);",
		"    GET LIST(N, W, F);",
		"    K = F;",
		"    PUT SKIP LIST(N, W, K);",
		"END T;")

	Optimize(prog.Program)

	code := strings.Join(generate(t, prog, true), "\n")

	if !strings.Contains(code, "CVTPL #31,T.$P1(FP),T.N(FP)") {
		t.Errorf("N isn't converted into directly")
	}

	if strings.Contains(code, "CVTPL #31,T.$P1(FP),T.W(FP)") {
		t.Errorf("W, a word, is converted into as though it were a longword")
	}

	if !strings.Contains(code, ",T.K(FP)") || !strings.Contains(code, "CVTDL T.F(FP),T.K(FP)") {
		t.Errorf("K = F isn't one conversion into K")
	}

	if t.Failed() {
		t.Log("\n" + code)
	}
}
