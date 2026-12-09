package what_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/what"
)

// TestBuildProcedure runs BUILDWHAT.COM on govax: from the default
// directory, it builds WHAT.EXE there from SYS$EXAMPLES:WHAT.PLI, with
// govax's own PLI and LINK, and leaves no object behind; the image it
// builds holds what the committed one holds, section for section; and
// with INSTALL it makes a new version in SYS$SYSTEM, which the WHAT
// command then runs.
func TestBuildProcedure(t *testing.T) {
	t.Parallel()

	s := whatSystem(t)

	if out := s.Run("@SYS$EXAMPLES:BUILDWHAT INSTALL"); out != "WHAT.EXE built\n" {
		t.Fatalf("BUILDWHAT printed:\n%s", out)
	}

	for spec, want := range map[string]bool{
		"SYS$SYSDEVICE:[TEST]WHAT.EXE": true,
		"SYS$SYSTEM:WHAT.EXE;2":        true,
		"SYS$SYSDEVICE:[TEST]*.OBJ":    false,
		"SYS$EXAMPLES:*.OBJ":           false,
		"SYS$EXAMPLES:*.EXE":           false,
	} {
		if got := s.Run(`WRITE SYS$OUTPUT F$SEARCH("` + spec + `") .NES. ""`); got != map[bool]string{true: "1\n", false: "0\n"}[want] {
			t.Errorf("F$SEARCH of %s: %s", spec, got)
		}
	}

	// The image the procedure built, against the committed one. Their
	// headers differ: the link's time and the tools' names, which the
	// committed image has fixed (internal/what/build).
	host := filepath.Join(t.TempDir(), what.ImageFile)
	s.Quietly(`COPY/BINARY SYS$SYSDEVICE:[TEST]WHAT.EXE "` + host + `"/HOST`)

	built, err := os.ReadFile(host)
	if err != nil {
		t.Fatal(err)
	}

	consoletest.SameSections(t, "WHAT.EXE", built, what.Image())

	// WHAT is the new WHAT.EXE, which INSTALL accepts /PRIVILEGED: the
	// procedure linked it /NOTRACEBACK, as the committed image is.
	s.Quietly("INSTALL ADD SYS$SYSTEM:WHAT.EXE/PRIVILEGED=(WORLD)")

	want := "WHAT on BabyGrand at DD-MMM-YYYY HH:MM:SS, showing 1 user\n" + columns + console
	if got := masked(s.Run("WHAT")); got != want {
		t.Errorf("WHAT, built by BUILDWHAT:\n%s\nwant:\n%s", got, want)
	}
}
