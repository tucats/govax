package build

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/mountcmd"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmsimage"
)

// TestCommittedImages checks that the committed vmount.exe and
// dismount.exe are what the embedded sources build: run "go generate
// ./internal/mountcmd" after changing a source, or after a change to the
// compiler, MACRO, or LINK that changes what they make of it.
func TestCommittedImages(t *testing.T) {
	t.Parallel()

	for _, p := range mountcmd.Programs {
		// Each committed image built again with the version it names
		// (buildver.Committed), so a new govax build breaks nothing.
		committed := p.Bytes()

		built, err := buildver.Committed(committed, func(version string) ([]byte, error) {
			return Build(mountcmd.Files, p, version)
		})
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(built, committed) {
			t.Errorf("internal/mountcmd/%s (%d bytes) isn't what its source builds (%d bytes): run go generate ./internal/mountcmd",
				p.Image, len(committed), len(built))
		}
	}
}

// TestImageShape checks that each image is a program of its name, linked
// without traceback, that uses PLIGRTL and the service's image: MOUNTSHR
// for VMOUNT, DISMNTSHR for DISMOUNT.
func TestImageShape(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		program mountcmd.Program
		uses    string
	}{
		{mountcmd.Mount, "MOUNTSHR"},
		{mountcmd.Dismount, "DISMNTSHR"},
	} {
		data := c.program.Bytes()

		img, err := vmsimage.ReadImage(data)
		if err != nil {
			t.Fatal(err)
		}

		if img.Name != c.program.Name {
			t.Errorf("image name %q, want %q", img.Name, c.program.Name)
		}

		if img.Transfers[0] == vmsdef.LibrarySymbols["SYS$IMGSTA"] || img.LinkFlags&vmsimage.IHDFlagLNKDEBUG != 0 {
			t.Errorf("%s was linked with traceback: transfer %08X, flags %08X", c.program.Name, img.Transfers[0], img.LinkFlags)
		}

		for _, want := range []string{"PLIGRTL", c.uses} {
			if !bytes.Contains(data, append([]byte{byte(len(want))}, want...)) {
				t.Errorf("%s doesn't use %s", c.program.Name, want)
			}
		}
	}
}
