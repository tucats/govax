package consoletest

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/vmsimage"
)

// SameSections reports where an image a build procedure made on govax,
// built, differs from the image committed for it, committed: their image
// sections, by address, size, type, and the bytes of each section the
// file holds. Their headers aren't compared: the link's time and the
// tools' names, which a committed image has fixed, differ. name is the
// image's, for the messages.
func SameSections(t testing.TB, name string, built, committed []byte) {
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
