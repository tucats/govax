package link

import (
	"testing"
	"time"

	"github.com/tucats/govax/internal/message"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/vmsimage"
)

// docs/planning/PHASE-214 - message utility.md, subtask 5. The Message
// utility's object modules put their sections in program sections with the
// VEC attribute, and each module's longword of the image's message vector
// is stored by TIR$C_STO_PIRR, a self-relative reference. These tests link
// such modules and read the image back with vmsimage, which follows the
// vector to each section. The console's TestLink214Oracle holds the same
// images to VMS's, byte for byte.

// messageModule compiles a message source into its object module. file is
// the name of a message file for MESSAGE/FILE_NAME, "" for the messages
// themselves.
func messageModule(t *testing.T, src, file string) *obj.Module {
	t.Helper()

	r := message.Compile([]message.Source{{Name: "T", Spec: "T.MSG", Text: []byte(src)}})
	if !r.OK() {
		t.Fatalf("the source didn't compile: %v", r.Diagnostics)
	}

	m, err := r.Object(message.ObjectOptions{Language: "TEST", Created: time.Unix(0, 0), Pointer: file})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

// Two facilities, each with one message.
const (
	messageSourceA = "\t.TITLE\tMSGA\n\t.FACILITY\tMSGA,1001 /PREFIX=MSGA_\n\t.SEVERITY\tERROR\nONE\t<the first message>\n\t.END\n"
	messageSourceB = "\t.TITLE\tMSGB\n\t.FACILITY\tMSGB,1002 /PREFIX=MSGB_\n\t.SEVERITY\tWARNING\nTWO\t<the second message>\n\t.END\n"

	// The condition values of the two messages, less their severities:
	// the facility number with the customer's bit (bit 27 of the value),
	// the bit that marks a facility's own message (bit 15), and message
	// number 1.
	messageCodeA = (1001|0x800)<<16 | 0x8000 | 1<<3
	messageCodeB = (1002|0x800)<<16 | 0x8000 | 1<<3
)

// messageMain is a program that the message modules are linked with.
const messageMain = "\t.TITLE MAIN\n\t.PSECT CODE,EXE,NOWRT\n\t.ENTRY START,0\n\tRET\n\t.END START\n"

// messagesOf links the inputs and reads the image's message sections.
func messagesOf(t *testing.T, opts Options, inputs ...Input) (*vmsimage.Image, []vmsimage.MessageVector) {
	t.Helper()

	opts.ImageName = "T"

	linked, err := Link(inputs, opts)
	if err != nil {
		t.Fatal(err)
	}

	img, err := vmsimage.ReadImage(linked.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	for _, v := range img.Messages {
		if v.Err != nil {
			t.Errorf("the vector in section %d: %v", v.ISD+1, v.Err)
		}
	}

	return img, img.Messages
}

// TestLinkMessageFile checks a message file, LINK/SHAREABLE of a message
// module alone: one image section, marked as a protected vector, that
// holds the module's messages, and no fixup section.
func TestLinkMessageFile(t *testing.T) {
	img, vectors := messagesOf(t, Options{Shareable: true},
		Input{File: "a.obj", Module: messageModule(t, messageSourceA, "")})

	if len(img.ISDs) != 1 {
		t.Fatalf("%d image sections, want 1", len(img.ISDs))
	}

	const want = isdVECTOR | isdPROTECT
	if got := img.ISDs[0].Flags & (want | isdWRT | isdFIXUPVEC); got != want {
		t.Errorf("the section's flags are %#x, want VECTOR and PROTECT (%#x)", got, want)
	}

	if img.Fixups != nil {
		t.Error("a message file has a fixup section")
	}

	if len(vectors) != 1 || len(vectors[0].Entries) != 1 || vectors[0].Entries[0].Messages == nil {
		t.Fatalf("the image's message sections are %+v, want one section of messages", vectors)
	}

	m, found := vectors[0].Entries[0].Messages.Lookup(messageCodeA)
	if !found || m.Name != "ONE" || m.Text != "the first message" {
		t.Errorf("message %#x is %+v (found %v), want ONE, the first message", messageCodeA, m, found)
	}
}

// TestLinkMessageOrder checks that a program's message vector lists its
// modules' sections in the order of the link, which is the order that
// $GETMSG searches them in, and that a pointer module's entry names its
// file.
func TestLinkMessageOrder(t *testing.T) {
	main := Input{File: "main.obj", Module: macroModule(t, messageMain)}
	a := Input{File: "a.obj", Module: messageModule(t, messageSourceA, "")}
	b := Input{File: "b.obj", Module: messageModule(t, messageSourceB, "")}

	for _, tc := range []struct {
		name   string
		inputs []Input
		codes  []uint32
	}{
		{"A then B", []Input{main, a, b}, []uint32{messageCodeA, messageCodeB}},
		{"B then A", []Input{main, b, a}, []uint32{messageCodeB, messageCodeA}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, vectors := messagesOf(t, Options{}, tc.inputs...)

			if len(vectors) != 1 || len(vectors[0].Entries) != len(tc.codes) {
				t.Fatalf("the image's message sections are %+v, want one vector of %d", vectors, len(tc.codes))
			}

			for i, code := range tc.codes {
				s := vectors[0].Entries[i].Messages
				if s == nil {
					t.Fatalf("entry %d is not a section of messages", i+1)
				}

				if _, found := s.Lookup(code); !found {
					t.Errorf("entry %d has no message %#x", i+1, code)
				}
			}
		})
	}

	// A pointer module's program sections are writable, so the linker
	// puts them in an image section of their own, with a vector of its
	// own: the image has two vectors.
	t.Run("pointer", func(t *testing.T) {
		p := Input{File: "p.obj", Module: messageModule(t, messageSourceA, "PROBE_DIR:AFILE")}

		img, vectors := messagesOf(t, Options{}, main, p, b)

		if len(vectors) != 2 || len(vectors[0].Entries) != 1 || len(vectors[1].Entries) != 1 {
			t.Fatalf("the image's message sections are %+v, want two vectors of one entry", vectors)
		}

		if vectors[0].Entries[0].Messages == nil || img.ISDs[vectors[0].ISD].Flags&isdWRT != 0 {
			t.Errorf("vector 1 is %+v, want a section of messages in a read-only image section", vectors[0])
		}

		e := vectors[1].Entries[0]
		if e.Pointer == nil || e.Pointer.File != "PROBE_DIR:AFILE" || img.ISDs[vectors[1].ISD].Flags&isdWRT == 0 {
			t.Errorf("vector 2 is %+v, want a pointer to PROBE_DIR:AFILE in a writable image section", vectors[1])
		}
	})
}

// TestRelativeReference checks TIR$C_STO_PIRR's three cases by the Linker
// manual's rule. The top of the stack is a data item's address, and the
// longword under it is where the reference is made from.
func TestRelativeReference(t *testing.T) {
	for _, tc := range []struct {
		name       string
		from, item value
		loc, want  uint32
	}{
		// An absolute item is stored as it is: the second longword is
		// only removed.
		{"absolute", value{v: 0x1000, rel: true}, value{v: 0x1234}, 0x600, 0x1234},

		// A relocatable item is stored as its distance from the
		// second longword.
		{"relocatable", value{v: 0x600, rel: true}, value{v: 0x618, rel: true}, 0x700, 0x18},

		// A second longword of -1 stands for the place where the
		// longword is stored.
		{"from here", value{v: 0xFFFFFFFF}, value{v: 0x618, rel: true}, 0x610, 8},

		// An item before the place gives a negative distance.
		{"backward", value{v: 0xFFFFFFFF}, value{v: 0x600, rel: true}, 0x610, 0xFFFFFFF0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := relativeReference(tc.item, tc.from, tc.loc)
			if err != nil {
				t.Fatal(err)
			}

			if got != tc.want {
				t.Errorf("the longword is %#x, want %#x", got, tc.want)
			}
		})
	}

	if _, err := relativeReference(value{v: 8, img: "LIBRTL"}, value{v: 0xFFFFFFFF}, 0); err == nil {
		t.Error("a reference to a shareable image's symbol was given a value")
	}
}
