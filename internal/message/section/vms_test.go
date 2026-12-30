package section

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests in this file hold the package to the files that VMS 7.1's
// MESSAGE and LINK made in Phase 214's two probes: testdata/msg214/vax and
// testdata/msg214b/vax. Each helper below reads just enough of a VMS object
// module or image to find the bytes of its sections. They are the tests' own
// so that the package stays a leaf.

// probeFile reads one file that a probe brought back from VMS.
func probeFile(t testing.TB, probe, name string) []byte {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", probe, "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	return b
}

// imageVector returns the bytes of an image's vectored image section: the
// one whose descriptor has ISD$V_VECTOR, bit 17 of its flags. A VMS image's
// header gives the offset of its first image section descriptor in its first
// word. Each descriptor starts with its own size, and the list ends with a
// size of 0 or -1.
func imageVector(t testing.TB, image []byte) []byte {
	t.Helper()

	const vector = 1 << 17

	at := int(binary.LittleEndian.Uint16(image))

	for at+16 <= len(image) {
		size := int(binary.LittleEndian.Uint16(image[at:]))
		if size == 0 || size == 0xFFFF {
			break
		}

		pages := int(binary.LittleEndian.Uint16(image[at+2:]))
		flags := binary.LittleEndian.Uint32(image[at+8:])
		block := int(binary.LittleEndian.Uint32(image[at+12:]))

		if flags&vector != 0 {
			// Virtual block numbers start at 1, and a block is 512
			// bytes. The linker does not write the zeros that end an
			// image's last block, so the file may be shorter than the
			// pages say.
			start := (block - 1) * 512
			end := min(start+pages*512, len(image))

			return image[start:end]
		}

		at += size
	}

	t.Fatal("the image has no vectored image section")

	return nil
}

// objectSections returns the bytes that an object module stores in each of
// its program sections, by the section's name. It understands the commands
// that the Message utility writes (MESSAGE-FORMAT.md, section 5.3) and stops
// the test at any other. For a module that another language processor wrote
// (the probes' MACRO programs) it returns nothing.
func objectSections(t testing.TB, object []byte) map[string][]byte {
	t.Helper()

	var (
		names    []string // program sections in the order defined
		contents = map[string][]byte{}
		stack    []int64 // the linker's stack, for the three stack commands
		current  string  // the program section being stored into
		location int
	)

	// A host copy of a VMS object file is its records, each after a word
	// with its length and padded to an even length.
	for at := 0; at+2 <= len(object); {
		n := int(binary.LittleEndian.Uint16(object[at:]))
		r := object[at+2 : at+2+n]
		at += 2 + n + n&1

		switch r[0] {
		case 0: // a header record: subtype 1 names the language processor
			if r[1] == 1 && !bytes.HasPrefix(r[2:], []byte("Message ")) {
				return nil
			}

		case 1: // a global symbol directory record
			for p := 1; p < len(r); {
				switch r[p] {
				case 0: // a program section: alignment, flags, allocation, name
					allocation := int(binary.LittleEndian.Uint32(r[p+4:]))
					name := string(r[p+9 : p+9+int(r[p+8])])
					names = append(names, name)
					contents[name] = make([]byte, allocation)
					p += 9 + len(name)
				case 1: // a symbol definition: type, flags, section, value, name
					p += 10 + int(r[p+9])
				default:
					t.Fatalf("directory entry of type %d", r[p])
				}
			}

		case 2: // a text record
			for p := 1; p < len(r); {
				c := r[p]

				switch {
				case c >= 0x80: // store immediate: 256-c bytes follow
					count := 256 - int(c)
					copy(contents[current][location:], r[p+1:p+1+count])
					location += count
					p += 1 + count
				case c == 0x01: // stack a signed byte
					stack = append(stack, int64(int8(r[p+1])))
					p += 2
				case c == 0x04: // stack a program section's base plus a byte
					stack = append(stack, int64(r[p+1])<<32|int64(r[p+2]))
					p += 3
				case c == 0x50: // set the location from the stack
					top := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					current, location = names[top>>32], int(top&0xFFFFFFFF)
					p++
				case c == 0x2A, c == 0x27: // store a relative longword, store repeated bytes
					stack = stack[:len(stack)-2]
					location += 4
					p++
				default:
					t.Fatalf("text command %02X", c)
				}
			}
		}
	}

	return contents
}

// roundTrip parses a section that VMS wrote and writes it again, which must
// give VMS's bytes back.
func roundTrip(t *testing.T, vms []byte) *Section {
	t.Helper()

	s, err := Parse(vms)
	if err != nil {
		t.Fatal(err)
	}

	again, err := s.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(again, vms) {
		t.Errorf("written again, the section differs from VMS's:\n got %d bytes % X\nwant %d bytes % X",
			len(again), head(again), len(vms), head(vms))
	}

	return s
}

// head is the start of b, for a failure's message.
func head(b []byte) []byte {
	return b[:min(len(b), 96)]
}

// TestVMSMessageFiles reads the message files that VMS's LINK made, and
// writes each section again byte for byte.
func TestVMSMessageFiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		probe, file string
		messages    int
		facility    Facility
		first       Message
	}{
		{"msg214", "mafile.exe", 3, Facility{0xBE9, "MSGA"},
			Message{Code: 0x0BE98008, Name: "ONE", Text: "the first message"}},
		{"msg214", "mffile.exe", 24, Facility{0xBEA, "MSGF"},
			Message{Code: 0x0BEA8008, Name: "OK", Text: "success text"}},
		{"msg214", "mlfile.exe", 300, Facility{0xBF1, "MSGL"}, Message{}},
		{"msg214b", "bafile.exe", 7, Facility{0xBE9, "MSGA"},
			Message{Code: 0x0BE98008, Name: "ONE", Text: "the first message"}},
		{"msg214b", "bbfile.exe", 3, Facility{0xBE9, "MSGA"},
			Message{Code: 0x0BE98008, Name: "ONE", Text: "the first message, as BB has it"}},
		{"msg214b", "bofile.exe", 1, Facility{0x001, "RMS"},
			Message{Code: 0x00018290, Name: "FNF", Text: "file not found, as the probe says it"}},
	}

	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			t.Parallel()

			vector := imageVector(t, probeFile(t, test.probe, test.file))

			offsets, err := ReadVector(vector)
			if err != nil {
				t.Fatal(err)
			}

			// A message file's one section follows the header, its
			// longword, and the zero.
			if len(offsets) != 1 || offsets[0] != 24 {
				t.Fatalf("the vector lists %v, want one section at 24", offsets)
			}

			// The image section is padded to a page: give the round
			// trip the section alone.
			size := binary.LittleEndian.Uint32(vector[offsets[0]+4:])
			s := roundTrip(t, vector[offsets[0]:offsets[0]+int(size)])

			if len(s.Messages) != test.messages {
				t.Errorf("%d messages, want %d", len(s.Messages), test.messages)
			}

			if len(s.Facilities) != 1 || s.Facilities[0] != test.facility {
				t.Errorf("facilities %v, want %v", s.Facilities, test.facility)
			}

			if test.first.Name != "" && s.Messages[0] != test.first {
				t.Errorf("first message %+v, want %+v", s.Messages[0], test.first)
			}
		})
	}
}

// TestVMSFields checks the two fields that $GETMSG returns beside the text,
// in BA's messages: TWO has an FAO count of 2 and USER a user value of 200.
func TestVMSFields(t *testing.T) {
	t.Parallel()

	entries, err := Read(imageVector(t, probeFile(t, "msg214b", "bafile.exe")))
	if err != nil {
		t.Fatal(err)
	}

	s := entries[0].Messages

	// MSGA_TWO is %X0BE98012, an error. Any severity and any control bits
	// find the same message.
	for _, value := range []uint32{0x0BE98012, 0x0BE98010, 0x0BE98017, 0xFBE98012} {
		m, ok := s.Lookup(value)
		if !ok || m.Name != "TWO" || m.FAOCount != 2 || m.Text != "the second message, with !AS and !UL" {
			t.Errorf("Lookup(%08X) = %+v, %v", value, m, ok)
		}
	}

	if m, ok := s.Lookup(0x0BE9803A); !ok || m.Name != "USER" || m.UserValue != 200 {
		t.Errorf("MSGA_USER = %+v, %v", m, ok)
	}

	// A message number that BA does not have, and another facility.
	for _, value := range []uint32{0x0BE98FFA, 0x0BEA800A, 0} {
		if m, ok := s.Lookup(value); ok {
			t.Errorf("Lookup(%08X) found %+v", value, m)
		}
	}

	if name, ok := s.FacilityName(0xBE9); !ok || name != "MSGA" {
		t.Errorf("facility 0xBE9 = %q, %v", name, ok)
	}

	if _, ok := s.FacilityName(0xBEA); ok {
		t.Error("facility 0xBEA was found")
	}
}

// TestVMSPrograms reads the vectors of programs that were linked with
// message modules: two modules in each order, and each kind of pointer.
func TestVMSPrograms(t *testing.T) {
	t.Parallel()

	// MB1 was linked with BA's module (7 messages) and then BB's (3). MB1R
	// has them the other way round. The vector keeps the link order, which
	// is the order that $GETMSG searches in.
	for file, want := range map[string][2]int{"mb1.exe": {7, 3}, "mb1r.exe": {3, 7}} {
		entries, err := Read(imageVector(t, probeFile(t, "msg214b", file)))
		if err != nil {
			t.Fatal(err)
		}

		if len(entries) != 2 || entries[0].Messages == nil || entries[1].Messages == nil {
			t.Fatalf("%s: entries %+v", file, entries)
		}

		got := [2]int{len(entries[0].Messages.Messages), len(entries[1].Messages.Messages)}
		if got != want {
			t.Errorf("%s: sections of %v messages, want %v", file, got, want)
		}
	}

	for file, want := range map[string]string{"mbp.exe": "PROBE_DIR:BAFILE", "mbq.exe": "MSG214PF"} {
		entries, err := Read(imageVector(t, probeFile(t, "msg214b", file)))
		if err != nil {
			t.Fatal(err)
		}

		if len(entries) != 1 || entries[0].Pointer == nil || entries[0].Pointer.File != want {
			t.Errorf("%s: entries %+v, want a pointer to %s", file, entries, want)
		}
	}
}

// TestVMSObjects reads the section of every object module that the probes
// brought back, and writes each again byte for byte. The modules cover the
// forms that the larger files do not: two facilities, a message with no
// facility, an empty text, the greatest message and facility numbers.
func TestVMSObjects(t *testing.T) {
	t.Parallel()

	sections, pointers := 0, 0

	for _, probe := range []string{"msg214", "msg214b"} {
		files, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", probe, "vax", "*.obj"))
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range files {
			name := filepath.Base(path)
			contents := objectSections(t, probeFile(t, probe, name))

			if b, ok := contents["MSGPTR$SECTION"]; ok {
				pointers++

				p, err := ParsePointer(b)
				if err != nil {
					t.Errorf("%s: %v", name, err)

					continue
				}

				if again, _ := p.Bytes(); !bytes.Equal(again, b) {
					t.Errorf("%s: the pointer written again differs", name)
				}

				if !bytes.Equal(contents["MSGPTR$AAAAAAAA"], VectorHeader[:]) {
					t.Errorf("%s: the vector's header is % X", name, contents["MSGPTR$AAAAAAAA"])
				}
			}

			b, ok := contents["MSG$SECTION"]
			if !ok {
				continue
			}

			sections++

			if !bytes.Equal(contents["MSG$AAAAAAAAAAA"], VectorHeader[:]) {
				t.Errorf("%s: the vector's header is % X", name, contents["MSG$AAAAAAAAAAA"])
			}

			// E06 has the text of 256 bytes, which VMS writes with a
			// count of 0. Parsed, the text is empty, so it cannot be
			// written back alike: TestText256 has it.
			if name == "e06.obj" {
				continue
			}

			t.Run(strings.TrimSuffix(name, ".obj"), func(t *testing.T) { roundTrip(t, b) })
		}
	}

	// A guard against a glob that finds nothing.
	if sections < 30 || pointers < 4 {
		t.Errorf("read %d message sections and %d pointers, want 30 and 4 at least", sections, pointers)
	}
}

// TestVMSForms checks what particular object modules of the probe show.
func TestVMSForms(t *testing.T) {
	t.Parallel()

	parse := func(file string) *Section {
		s, err := Parse(objectSections(t, probeFile(t, "msg214", file))["MSG$SECTION"])
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}

		return s
	}

	// C07 is two sources in one module: two facilities, in order of their
	// numbers.
	if s := parse("c07.obj"); len(s.Facilities) != 2 ||
		s.Facilities[0] != (Facility{0xBE9, "MSGA"}) || s.Facilities[1] != (Facility{0xBF0, "MSGG"}) {
		t.Errorf("c07: facilities %v", s.Facilities)
	}

	// E11 defines a message before any facility: facility 0 with no
	// customer bit, and no row in the table for it.
	if s := parse("e11.obj"); len(s.Messages) != 2 || s.Messages[0].Code != 0x00008008 ||
		s.Messages[0].Name != "EARLY" || len(s.Facilities) != 1 {
		t.Errorf("e11: %+v", s)
	}

	// E13: a name of 16 characters is cut to 15.
	if s := parse("e13.obj"); s.Messages[0].Name != "NAME_OF_16_CHAR" {
		t.Errorf("e13: first name %q", s.Messages[0].Name)
	}

	// E31: the message after number 4095 is number 0, which sorts first.
	if s := parse("e31.obj"); s.Messages[0].Code != 0x0BF28000 || s.Messages[0].Name != "PAST" ||
		s.Messages[1].Code != 0x0BF2FFF8 {
		t.Errorf("e31: %+v", s.Messages)
	}

	// E34: an empty text, and a text of one space.
	if s := parse("e34.obj"); s.Messages[0].Text != "" || s.Messages[1].Text != " " {
		t.Errorf("e34: texts %q and %q", s.Messages[0].Text, s.Messages[1].Text)
	}

	// ML: 300 messages, whose index is a root block over five leaves.
	s := parse("ml.obj")
	if len(s.Messages) != 300 {
		t.Fatalf("ml: %d messages", len(s.Messages))
	}

	for i, m := range s.Messages {
		if want := uint32(0x0BF18000 | (i+1)<<3); m.Code != want {
			t.Fatalf("ml: message %d has code %08X, want %08X", i, m.Code, want)
		}
	}
}

// TestText256 holds the writer to what VMS does with a text of 256 bytes
// (the probe's E06): every byte is written and the count byte is 0. The
// reader then finds an empty text.
func TestText256(t *testing.T) {
	t.Parallel()

	vms := objectSections(t, probeFile(t, "msg214", "e06.obj"))["MSG$SECTION"]

	s, err := Parse(vms)
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Messages) != 2 || s.Messages[0].Name != "T256" || s.Messages[0].Text != "" {
		t.Fatalf("parsed %+v", s.Messages)
	}

	s.Messages[0].Text = strings.Repeat("a", 256)

	got, err := s.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, vms) {
		t.Error("the section with a text of 256 bytes differs from VMS's")
	}

	s.Messages[0].Text += "a"
	if _, err := s.Bytes(); err == nil {
		t.Error("a text of 257 bytes was written")
	}
}
