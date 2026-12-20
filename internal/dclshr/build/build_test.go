package build

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/vmsimage"
)

// TestCommittedImage checks that the committed dclshr.exe and type.exe
// are what the embedded sources build: run "go generate
// ./internal/dclshr" after changing the sources, or after a change to the
// compiler, MACRO, or LINK that changes what they make of them.
func TestCommittedImage(t *testing.T) {
	// Each committed image built again with the version it names
	// (buildver.Committed), so a new govax build breaks nothing: DCLSHR,
	// then TYPE against the DCLSHR built.
	committed, _ := dclshr.Image(dclshr.Name)

	shr, err := buildver.Committed(committed, func(version string) ([]byte, error) {
		return Shareable(dclshr.Files, version)
	})
	if err != nil {
		t.Fatal(err)
	}

	program, err := buildver.Committed(dclshr.TypeImage(), func(version string) ([]byte, error) {
		return Type(dclshr.Files, shr, version)
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range []struct {
		file             string
		built, committed []byte
	}{
		{dclshr.ImageFile, shr, committed},
		{dclshr.TypeImageFile, program, dclshr.TypeImage()},
	} {
		if !bytes.Equal(f.built, f.committed) {
			t.Errorf("internal/dclshr/%s (%d bytes) isn't what its sources build (%d bytes): run go generate ./internal/dclshr",
				f.file, len(f.committed), len(f.built))
		}
	}
}

// TestImageShape checks that DCLSHR is a shareable image whose universal
// symbols are its transfer vector's entries, at 8 bytes apiece in the
// vector's order, and that TYPE is a program named TYPE that uses DCLSHR
// and PLIGRTL.
func TestImageShape(t *testing.T) {
	shr, _ := dclshr.Image(dclshr.Name)

	src, name, err := link.ReadShareableImage(shr)
	if err != nil || name != dclshr.Name {
		t.Fatalf("ReadShareableImage: %q, %v", name, err)
	}

	want := []string{"DCL$FILE_LIST", "DCL$NEXT_FILE", "DCL$END_FILE_LIST", "DCL$FILE_MESSAGE"}
	if len(src.Symbols) != len(want) {
		t.Errorf("DCLSHR defines %d universal symbols, want %d", len(src.Symbols), len(want))
	}

	for i, symbol := range want {
		d, ok := src.Symbols[symbol]
		if !ok {
			t.Errorf("DCLSHR doesn't define %s", symbol)

			continue
		}

		if d.Value != uint32(8*i) {
			t.Errorf("%s is at %d, want %d", symbol, d.Value, 8*i)
		}
	}

	program := dclshr.TypeImage()

	img, err := vmsimage.ReadImage(program)
	if err != nil {
		t.Fatal(err)
	}

	if img.Name != TypeName {
		t.Errorf("image name %q, want %q", img.Name, TypeName)
	}

	for _, want := range []string{dclshr.Name, "PLIGRTL"} {
		if !bytes.Contains(program, append([]byte{byte(len(want))}, want...)) {
			t.Errorf("TYPE.EXE doesn't use %s", want)
		}
	}
}
