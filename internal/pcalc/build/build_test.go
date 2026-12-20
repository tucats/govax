package build

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/pcalc"
	"github.com/tucats/govax/internal/vmsimage"
)

// TestCommittedImage checks that the committed pcalc.exe is what the
// embedded sources build: run "go generate ./internal/pcalc" after
// changing PCALC's sources, or after a change to the compiler, MACRO, or
// LINK that changes what they make of them.
func TestCommittedImage(t *testing.T) {
	// The committed image built again with the version it names
	// (buildver.Committed), so a new govax build breaks nothing.
	built, err := buildver.Committed(pcalc.Image(), func(version string) ([]byte, error) {
		return Build(pcalc.Files, version)
	})
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(built, pcalc.Image()) {
		t.Fatalf("internal/pcalc/pcalc.exe (%d bytes) isn't what its sources build (%d bytes): run go generate ./internal/pcalc",
			len(pcalc.Image()), len(built))
	}
}

// TestImageShape checks the image is a program named PCALC, and that its
// shareable image list (each a counted name in its fixup section) names the
// run-time libraries PCALC's calls need: PLIGRTL for its I/O and
// conditions, MTHRTL for its mathematics, LIBRTL for LIB$FIND_FILE and
// LIB$GET_FOREIGN, and LBRSHR for HELP.
func TestImageShape(t *testing.T) {
	data := pcalc.Image()

	img, err := vmsimage.ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	if img.Name != ImageName {
		t.Errorf("image name %q, want %q", img.Name, ImageName)
	}

	for _, want := range []string{"PLIGRTL", "MTHRTL", "LIBRTL", "LBRSHR"} {
		if !bytes.Contains(data, append([]byte{byte(len(want))}, want...)) {
			t.Errorf("PCALC.EXE doesn't use %s", want)
		}
	}
}
