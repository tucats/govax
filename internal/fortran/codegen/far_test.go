package codegen

import (
	"strings"
	"testing"
)

// TestFarBranches checks that a routine longer than a BRW reaches (32,767
// bytes) assembles: the jump from the end of its long loop back to the
// start, and the one past its long IF, are JMPs (macgen.Far), and a
// routine that isn't that long has none.
func TestFarBranches(t *testing.T) {
	t.Parallel()

	program := func(statements int) []string {
		lines := []string{
			"      PROGRAM FAR",
			"      INTEGER I, J, K, A(10)",
			"      DO 10 I = 1, 3",
			"      IF (J .GT. K) THEN",
		}

		for range statements {
			lines = append(lines, "        A(I) = A(J) + A(K) * (I + J)")
		}

		return append(lines, "      END IF", "10    CONTINUE", "      END")
	}

	out := generate(t, "FAR.FOR", program(2500)...)
	assemble(t, "FAR", out)

	if text := strings.Join(out, "\n"); !strings.Contains(text, "JMP\tL^") {
		t.Error("no JMP in a routine longer than a BRW reaches")
	}

	out = generate(t, "FAR.FOR", program(25)...)
	assemble(t, "FAR", out)

	if text := strings.Join(out, "\n"); strings.Contains(text, "JMP") {
		t.Errorf("a JMP in a short routine:\n%s", text)
	}
}
