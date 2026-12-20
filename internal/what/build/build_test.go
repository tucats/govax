package build

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmsimage"
	"github.com/tucats/govax/internal/what"
)

// TestCommittedImage checks that the committed what.exe is what the
// embedded source builds: run "go generate ./internal/what" after changing
// the source, or after a change to the compiler, MACRO, or LINK that
// changes what they make of it.
func TestCommittedImage(t *testing.T) {
	t.Parallel()

	// The committed image built again with the version it names
	// (buildver.Committed), so a new govax build breaks nothing.
	committed := what.Image()

	built, err := buildver.Committed(committed, func(version string) ([]byte, error) {
		return Build(what.Files, version)
	})
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(built, committed) {
		t.Errorf("internal/what/%s (%d bytes) isn't what its source builds (%d bytes): run go generate ./internal/what",
			what.ImageFile, len(committed), len(built))
	}
}

// TestImageShape checks that WHAT.EXE is a program named WHAT that uses
// PLIGRTL, and that it was linked without traceback, so that INSTALL will
// give it privileges (testdata/what159's V.6): its first transfer address
// is its own, not SYS$IMGSTA's, and it doesn't ask for the debugger.
func TestImageShape(t *testing.T) {
	t.Parallel()

	program := what.Image()

	img, err := vmsimage.ReadImage(program)
	if err != nil {
		t.Fatal(err)
	}

	if img.Name != what.Name {
		t.Errorf("image name %q, want %q", img.Name, what.Name)
	}

	if img.Transfers[0] == vmsdef.LibrarySymbols["SYS$IMGSTA"] || img.LinkFlags&vmsimage.IHDFlagLNKDEBUG != 0 {
		t.Errorf("WHAT.EXE was linked with traceback: transfer %08X, flags %08X", img.Transfers[0], img.LinkFlags)
	}

	if want := "PLIGRTL"; !bytes.Contains(program, append([]byte{byte(len(want))}, want...)) {
		t.Errorf("WHAT.EXE doesn't use %s", want)
	}
}
