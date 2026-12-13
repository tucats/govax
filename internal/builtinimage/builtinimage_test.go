package builtinimage

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/ftnrtl"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rtlimage"
)

// TestFind checks that each library is found by its name in any case, and
// that no other name is.
func TestFind(t *testing.T) {
	ftn, _ := ftnrtl.Image(ftnrtl.Name)
	pli, _ := plirtl.Image(plirtl.Name)
	shr, _ := dclshr.Image(dclshr.Name)
	lib, _ := rtlimage.Image("LIBRTL")

	for name, want := range map[string][]byte{
		"FTNRTL": ftn, "ftnrtl": ftn, " FtnRtl ": ftn,
		"PLIGRTL": pli, "pligrtl": pli,
		"DCLSHR": shr, "dclshr": shr,
		"LIBRTL": lib, "librtl": lib,
	} {
		got, ok := Find(name)
		if !ok || !bytes.Equal(got, want) {
			t.Errorf("Find(%q) = %d bytes, %v", name, len(got), ok)
		}
	}

	for _, name := range []string{"FORRTL", "PLIRTL", "GOVAX$PLIRTL", "FCALC", "TYPE", ""} {
		if _, ok := Find(name); ok {
			t.Errorf("Find(%q) found an image", name)
		}
	}
}

// TestImagesAreTheirNames checks that each row's image is a shareable
// image of the row's name, every universal symbol of which starts with the
// row's prefix: LINK asks an image only about names with it, so a routine
// without it could never be linked to.
func TestImagesAreTheirNames(t *testing.T) {
	for _, image := range Images {
		src, name, err := link.ReadShareableImage(image.Bytes())
		if err != nil || name != image.Name {
			t.Errorf("%s: ReadShareableImage: %q, %v", image.Name, name, err)

			continue
		}

		if len(src.Symbols) == 0 {
			t.Errorf("%s defines no symbols", image.Name)
		}

		for symbol := range src.Symbols {
			if !strings.HasPrefix(symbol, image.Prefix) {
				t.Errorf("%s defines %s, without the prefix %s", image.Name, symbol, image.Prefix)
			}
		}
	}
}
