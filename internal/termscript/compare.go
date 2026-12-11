package termscript

import (
	"fmt"
	"strings"
)

// compareContext is how many lines CompareCapture shows on each side of
// the first line that differs.
const compareContext = 3

// CompareCapture compares a capture with the expected one, both as text,
// and returns nil when they are the same. Otherwise its error names the
// first line that differs (counted from 1) and shows the two around it,
// each line marked "-" (expected) or "+" (got) where they differ. A test
// helper that reads the expected capture from a file is
// multitest.CompareCapture; this one imports no testing package, so that
// govax's own binary doesn't carry one.
func CompareCapture(got, want string) error {
	if got == want {
		return nil
	}

	g := strings.Split(got, "\n")
	w := strings.Split(want, "\n")

	i := 0
	for i < len(g) && i < len(w) && g[i] == w[i] {
		i++
	}

	var sb strings.Builder

	fmt.Fprintf(&sb, "the capture differs at line %d", i+1)

	if len(g) != len(w) {
		fmt.Fprintf(&sb, " (it has %d lines, the expected %d)", len(g), len(w))
	}

	from := max(0, i-compareContext)

	for j := from; j < i; j++ {
		sb.WriteString("\n  " + w[j])
	}

	for j := i; j < min(len(w), i+compareContext+1); j++ {
		sb.WriteString("\n- " + w[j])
	}

	for j := i; j < min(len(g), i+compareContext+1); j++ {
		sb.WriteString("\n+ " + g[j])
	}

	return fmt.Errorf("%s", sb.String())
}
