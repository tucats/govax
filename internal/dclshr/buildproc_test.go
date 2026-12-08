package dclshr_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/vmsimage"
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

		committed, err := dclshr.Files.ReadFile(image.committed)
		if err != nil {
			t.Fatal(err)
		}

		compareSections(t, image.name, built, committed)
	}

	// TYPE is the new TYPE.EXE, on the new DCLSHR.EXE.
	if got := s.Run("TYPE A.TXT"); got != "alpha\n" {
		t.Errorf("TYPE with the built images: %q", got)
	}
}

// compareSections reports where the image built differs from the image
// committed: their image sections, by address, size, type, and the bytes
// of each section the file holds.
func compareSections(t *testing.T, name string, built, committed []byte) {
	t.Helper()

	b, err := vmsimage.ReadImage(built)
	if err != nil {
		t.Fatalf("%s built: %v", name, err)
	}

	c, err := vmsimage.ReadImage(committed)
	if err != nil {
		t.Fatalf("%s committed: %v", name, err)
	}

	if len(b.ISDs) != len(c.ISDs) {
		t.Fatalf("%s: %d sections built, %d committed", name, len(b.ISDs), len(c.ISDs))
	}

	for i, bi := range b.ISDs {
		ci := c.ISDs[i]
		if bi.Address() != ci.Address() || bi.Pages != ci.Pages || bi.Type() != ci.Type() || bi.GlobalName != ci.GlobalName {
			t.Errorf("%s section %d: built %+v, committed %+v", name, i, bi, ci)

			continue
		}

		if bi.VBN == 0 || ci.VBN == 0 {
			continue // demand zero: nothing in the file
		}

		bb := vmsimage.Blocks(built, bi.VBN, uint32(bi.Pages))
		cb := vmsimage.Blocks(committed, ci.VBN, uint32(ci.Pages))

		if !bytes.Equal(bb, cb) {
			t.Errorf("%s section %d (at %08X, %d pages): its bytes differ", name, i, bi.Address(), bi.Pages)
		}
	}
}
