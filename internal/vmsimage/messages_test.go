package vmsimage

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// The images that VMS V7.1's LINK made of Phase 214's probe modules
// (testdata/msg214/README.md).
func probeImage(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "msg214", "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// TestMessageVectors reads the message sections of VMS's own images: a
// message file, a program linked with a message module, a program linked
// with a pointer to a message file, and a program linked with a module of
// symbols alone, which has no section.
func TestMessageVectors(t *testing.T) {
	// MSGA_ONE of the probe's MA.MSG, less its severity.
	const one = 0x0BE98008

	for _, tc := range []struct {
		file    string
		isd     int    // the vector's image section, counted from 0
		pointer string // the file that a pointer names, "" for messages
	}{
		{"mafile.exe", 0, ""},
		{"mamain.exe", 2, ""},
		{"maptr.exe", 2, "PROBE_DIR:MAFILE"},
		{"mapts.exe", 2, "MSG214NF"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			img, err := ReadImage(probeImage(t, tc.file))
			if err != nil {
				t.Fatal(err)
			}

			if len(img.Messages) != 1 {
				t.Fatalf("%d vectors, want 1", len(img.Messages))
			}

			v := img.Messages[0]
			if v.Err != nil || v.ISD != tc.isd || len(v.Entries) != 1 {
				t.Fatalf("the vector is %+v, want one entry in section %d", v, tc.isd)
			}

			e := v.Entries[0]

			if tc.pointer != "" {
				if e.Pointer == nil || e.Pointer.File != tc.pointer {
					t.Errorf("the entry is %+v, want a pointer to %s", e, tc.pointer)
				}

				return
			}

			if e.Messages == nil {
				t.Fatal("the entry is not a section of messages")
			}

			if m, found := e.Messages.Lookup(one); !found || m.Name != "ONE" {
				t.Errorf("message %#x is %+v (found %v), want ONE", one, m, found)
			}
		})
	}

	t.Run("mant.exe", func(t *testing.T) {
		img, err := ReadImage(probeImage(t, "mant.exe"))
		if err != nil {
			t.Fatal(err)
		}

		if len(img.Messages) != 0 {
			t.Errorf("an image with no message section has %+v", img.Messages)
		}
	})
}

// TestMessageVectorsDamaged checks what the reader makes of a vector that
// is not one of messages, and of a file that ends early.
func TestMessageVectorsDamaged(t *testing.T) {
	data := probeImage(t, "mafile.exe")

	img, err := ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	start := int(img.ISDs[0].VBN-1) * BlockSize

	// A vector whose first longword is not 2 is another kind of vector,
	// such as a privileged shareable image's. It is passed over.
	t.Run("another vector", func(t *testing.T) {
		other := append([]byte(nil), data...)
		other[start] = 1

		img, err := ReadImage(other)
		if err != nil {
			t.Fatal(err)
		}

		if len(img.Messages) != 0 || len(img.Problems) != 0 {
			t.Errorf("the image has %+v and the problems %+v, want neither", img.Messages, img.Problems)
		}
	})

	// A file that ends anywhere in the section gives an error or fewer
	// entries, and never a panic.
	t.Run("short file", func(t *testing.T) {
		for end := start; end < len(data); end += 7 {
			img, err := ReadImage(data[:end])
			if err != nil {
				continue
			}

			for _, v := range img.Messages {
				if v.Err == nil && len(v.Entries) == 0 {
					t.Errorf("a file of %d bytes: a vector with no entry and no error", end)
				}
			}
		}
	})
}

// TestMessageVectorsRepeated checks that an image's message section is
// parsed once, however many image sections name it. The descriptor of a
// message file's vector is repeated in the header, as a hostile file may
// have it, and every vector's entry is then the same parsed section.
func TestMessageVectorsRepeated(t *testing.T) {
	data := append([]byte(nil), probeImage(t, "mafile.exe")...)
	le := binary.LittleEndian

	// The descriptors are a list in the header: each begins with its own
	// size, and a size of 0 ends the list. The first is the vector's.
	first := int(le.Uint16(data[IHDISDOffset:]))
	size := int(le.Uint16(data[first:]))

	end := first
	for n := int(le.Uint16(data[end:])); n != 0; n = int(le.Uint16(data[end:])) {
		end += n
	}

	// Copies of the first descriptor go where the list ended, as many as
	// the header block has room for, and the list ends after them.
	copies := 0
	for ; end+size+2 <= BlockSize && copies < 20; copies++ {
		copy(data[end:], data[first:first+size])
		end += size
	}

	le.PutUint16(data[end:], 0)

	if copies < 5 {
		t.Fatalf("the header has room for %d copies only", copies)
	}

	img, err := ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	if len(img.Messages) != copies+1 {
		t.Fatalf("%d vectors, want %d", len(img.Messages), copies+1)
	}

	shared := img.Messages[0].Entries[0].Messages

	for i, v := range img.Messages {
		if v.Err != nil || len(v.Entries) != 1 || v.Entries[0].Messages != shared {
			t.Fatalf("vector %d: %+v, want the one parsed section", i, v)
		}
	}
}
