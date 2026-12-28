package browsertest

import "testing"

// TestDevToolsListening holds the pattern for the line Chrome writes when
// its debugging port is open: the port and the path of a whole line, and
// nothing of a line Chrome hasn't finished writing.
func TestDevToolsListening(t *testing.T) {
	t.Parallel()

	const whole = "\nDevTools listening on ws://127.0.0.1:60746/devtools/browser/e1819f56-72fe-4728-bdee-fda2b28c135b\n"

	m := devToolsListening.FindStringSubmatch("[0101/000000:ERROR:something.cc(1)] a line before it" + whole + "a line after it\n")
	if m == nil {
		t.Fatal("the line wasn't found")
	}

	if m[1] != "60746" || m[2] != "/devtools/browser/e1819f56-72fe-4728-bdee-fda2b28c135b" {
		t.Errorf("the port is %q and the path %q", m[1], m[2])
	}

	// Each shorter beginning of the line is a line still being written.
	for n := range len(whole) - 1 {
		if m := devToolsListening.FindStringSubmatch(whole[:n]); m != nil {
			t.Fatalf("%q was taken for a whole line: %q", whole[:n], m)
		}
	}
}
