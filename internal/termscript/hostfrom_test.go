package termscript

import (
	"os"
	"path/filepath"
	"testing"
)

// TestHostFrom: a path a script or probe names is from its directory,
// unless it is absolute or starts with "~", a home directory
// (internal/hostpath), as INCLUDE, TYPE FILE, a probe's SEND, FETCH,
// TAPE, and CAPTURE all take one.
func TestHostFrom(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}

	dir := t.TempDir()

	for name, want := range map[string]string{
		"~/probes/x.tap":                 filepath.Join(home, "probes", "x.tap"),
		"vax/x.tap":                      filepath.Join(dir, "vax", "x.tap"),
		filepath.Join(dir, "abs", "y.c"): filepath.Join(dir, "abs", "y.c"),
	} {
		if got := hostFrom(dir, name); got != want {
			t.Errorf("hostFrom(%q) = %q, want %q", name, got, want)
		}
	}

	if got := fromProbeDir(filepath.Join(dir, "p.probe"), "~/run.capture"); got != filepath.Join(home, "run.capture") {
		t.Errorf("fromProbeDir(~/run.capture) = %q", got)
	}
}
