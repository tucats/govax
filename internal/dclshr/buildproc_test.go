package dclshr_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/dclshr"
)

// TestBuildProcedure runs BUILDDCLSHR.COM on govax (docs/planning/
// PHASE-154 - native TYPE.md, subtask 9): it builds DCLSHR.EXE and
// TYPE.EXE from the sources in SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR], with
// govax's own PLI, MACRO, and LINK, and leaves no objects behind; the
// images it builds hold what the committed ones hold, section for
// section; and with INSTALL it makes new versions in SYS$SHARE and
// SYS$SYSTEM, which TYPE then runs.
func TestBuildProcedure(t *testing.T) {
	t.Parallel()

	s := typeSystem(t)
	s.WriteText("[TEST]A.TXT", "alpha")

	if out := s.Run("@SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]BUILDDCLSHR INSTALL"); out != "DCLSHR.EXE and TYPE.EXE built\n" {
		t.Fatalf("BUILDDCLSHR printed:\n%s", out)
	}

	for spec, want := range map[string]bool{
		"SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]DCLSHR.EXE": true,
		"SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]TYPE.EXE":   true,
		"SYS$SHARE:DCLSHR.EXE;2":                         true,
		"SYS$SYSTEM:TYPE.EXE;2":                          true,
		"SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]*.OBJ":      false,
	} {
		if got := s.Run(`WRITE SYS$OUTPUT F$SEARCH("` + spec + `") .NES. ""`); got != map[bool]string{true: "1\n", false: "0\n"}[want] {
			t.Errorf("F$SEARCH of %s: %s", spec, got)
		}
	}

	// The images the procedure built, against the committed ones: the
	// same sections, mapped at the same places, holding the same bytes.
	// Their headers differ: the link's time and the tools' names, which
	// the committed images have fixed (internal/dclshr/build).
	dir := t.TempDir()

	for _, image := range []struct{ name, committed string }{
		{"DCLSHR.EXE", dclshr.ImageFile},
		{"TYPE.EXE", dclshr.TypeImageFile},
	} {
		host := filepath.Join(dir, image.committed)
		s.Quietly(`COPY/BINARY SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]` + image.name + ` "` + host + `"/HOST`)

		built, err := os.ReadFile(host)
		if err != nil {
			t.Fatal(err)
		}

		committed, err := fs.ReadFile(dclshr.Files, image.committed)
		if err != nil {
			t.Fatal(err)
		}

		consoletest.SameSections(t, image.name, built, committed)
	}

	// TYPE is the new TYPE.EXE, on the new DCLSHR.EXE.
	if got := s.Run("TYPE A.TXT"); got != "alpha\n" {
		t.Errorf("TYPE with the built images: %q", got)
	}
}
