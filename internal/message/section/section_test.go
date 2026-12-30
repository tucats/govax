package section

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// TestLeaf holds the package to its doc.go: it imports nothing of govax's.
func TestLeaf(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.HasPrefix(p, "github.com/tucats/govax/") {
				t.Errorf("%s imports %s", e.Name(), p)
			}
		}
	}
}

// numbered makes a section of n messages in one facility, numbered from 1,
// each with a text of a different length.
func numbered(n int) *Section {
	s := &Section{Facilities: []Facility{{Number: 0xBE9, Name: "MSGA"}}}

	for i := 1; i <= n; i++ {
		s.Messages = append(s.Messages, Message{
			Code:      0x0BE98000 | uint32(i)<<3,
			Name:      fmt.Sprintf("M%d", i),
			FAOCount:  uint8(i % 4),
			UserValue: uint8(i),
			Text:      strings.Repeat("x", i%50),
		})
	}

	return s
}

// TestIndexShapes writes and reads sections at the sizes where the index
// changes shape: 63 messages fill one block, 64 need a root and two leaves,
// 3,969 fill 63 leaves, and 3,970 need a third level.
func TestIndexShapes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		messages int
		root     int // the root block's size in bytes
	}{
		{0, 8},
		{1, 16},
		{63, 8 + 63*8},
		{64, 8 + 2*8},
		{126, 8 + 2*8},
		{127, 8 + 3*8},
		{63 * 63, 8 + 63*8},
		{63*63 + 1, 8 + 2*8},
	}

	for _, test := range tests {
		s := numbered(test.messages)

		b, err := s.Bytes()
		if err != nil {
			t.Fatal(err)
		}

		if root := int(binary.LittleEndian.Uint16(b[HeaderSize:])); root != test.root {
			t.Errorf("%d messages: the root block is %d bytes, want %d", test.messages, root, test.root)
		}

		if size := binary.LittleEndian.Uint32(b[4:]); int(size) != len(b) {
			t.Errorf("%d messages: the header says %d bytes of %d", test.messages, size, len(b))
		}

		got, err := Parse(b)
		if err != nil {
			t.Fatalf("%d messages: %v", test.messages, err)
		}

		if len(got.Messages) != test.messages || (test.messages > 0 && !reflect.DeepEqual(got, s)) {
			t.Errorf("%d messages: read back differs", test.messages)
		}

		// Every message is found, and the numbers on each side of them
		// are not.
		for _, m := range s.Messages {
			if found, ok := got.Lookup(m.Code | 2); !ok || found != m {
				t.Fatalf("%d messages: Lookup(%08X) = %+v, %v", test.messages, m.Code, found, ok)
			}
		}

		if _, ok := got.Lookup(0x0BE98000); ok {
			t.Errorf("%d messages: number 0 was found", test.messages)
		}

		if _, ok := got.Lookup(0x0BE98000 | uint32(test.messages+1)<<3); ok {
			t.Errorf("%d messages: number %d was found", test.messages, test.messages+1)
		}
	}
}

// TestBytesSorts gives the writer its messages and facilities out of order.
func TestBytesSorts(t *testing.T) {
	t.Parallel()

	s := &Section{
		Messages: []Message{
			{Code: 0x0BF08008, Name: "LATER", Text: "the second facility"},
			{Code: 0x0BE98010, Name: "TWO", Text: "two"},
			{Code: 0x0BE98008, Name: "ONE", Text: "one"},
		},
		Facilities: []Facility{{0xBF0, "MSGG"}, {0xBE9, "MSGA"}},
	}

	b, err := s.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	got, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}

	if got.Messages[0].Name != "ONE" || got.Messages[1].Name != "TWO" || got.Messages[2].Name != "LATER" {
		t.Errorf("messages %+v", got.Messages)
	}

	if got.Facilities[0].Name != "MSGA" || got.Facilities[1].Name != "MSGG" {
		t.Errorf("facilities %+v", got.Facilities)
	}

	// The caller's slices are left as they were.
	if s.Messages[0].Name != "LATER" || s.Facilities[0].Name != "MSGG" {
		t.Error("Bytes sorted its caller's slices")
	}
}

// TestBytesRefuses checks what the writer will not write.
func TestBytesRefuses(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("N", 256)

	tests := map[string]*Section{
		"one code twice":     {Messages: []Message{{Code: 8, Name: "A"}, {Code: 8, Name: "B"}}},
		"a long name":        {Messages: []Message{{Code: 8, Name: long}}},
		"a long text":        {Messages: []Message{{Code: 8, Name: "A", Text: long + "x"}}},
		"one facility twice": {Facilities: []Facility{{1, "A"}, {1, "B"}}},
		"a long facility":    {Facilities: []Facility{{1, long}}},
	}

	for name, s := range tests {
		if _, err := s.Bytes(); !errors.Is(err, ErrEncode) {
			t.Errorf("%s: error %v", name, err)
		}
	}

	if _, err := (Pointer{File: long}).Bytes(); !errors.Is(err, ErrEncode) {
		t.Errorf("a long file specification: error %v", err)
	}
}

// TestParseRefuses damages a good section one way at a time. Each must be
// refused with ErrFormat, and none may panic.
func TestParseRefuses(t *testing.T) {
	t.Parallel()

	good, err := numbered(3).Bytes()
	if err != nil {
		t.Fatal(err)
	}

	le := binary.LittleEndian

	// The places of a section of three messages: the root block at 40
	// with three entries, then the records.
	const (
		index  = HeaderSize
		entry0 = index + 8
		entry1 = entry0 + 8
	)

	record0 := int(le.Uint32(good[entry0+4:]))
	facilities := int(le.Uint32(good[12:]))

	tests := map[string]func(b []byte) []byte{
		"empty":                     func(b []byte) []byte { return nil },
		"seven bytes":               func(b []byte) []byte { return b[:7] },
		"no mark":                   func(b []byte) []byte { le.PutUint16(b[2:], 1235); return b },
		"an unknown kind":           func(b []byte) []byte { b[0] = 2; return b },
		"a pointer":                 func(b []byte) []byte { b[0] = KindPointer; return b },
		"less than a header":        func(b []byte) []byte { return b[:HeaderSize-1] },
		"a size past the end":       func(b []byte) []byte { le.PutUint32(b[4:], uint32(len(b)+1)); return b },
		"a size under the header":   func(b []byte) []byte { le.PutUint32(b[4:], HeaderSize-1); return b },
		"a huge size":               func(b []byte) []byte { le.PutUint32(b[4:], 0xFFFFFFFF); return b },
		"cut short":                 func(b []byte) []byte { return b[:len(b)-1] },
		"the index past the end":    func(b []byte) []byte { le.PutUint32(b[8:], uint32(len(b)-4)); return b },
		"the index far away":        func(b []byte) []byte { le.PutUint32(b[8:], 0xFFFFFFFC); return b },
		"a block smaller than 8":    func(b []byte) []byte { le.PutUint16(b[index:], 4); return b },
		"a block of odd size":       func(b []byte) []byte { le.PutUint16(b[index:], 8+12); return b },
		"a block past the end":      func(b []byte) []byte { le.PutUint16(b[index:], 0xFFF8); return b },
		"codes that descend":        func(b []byte) []byte { le.PutUint32(b[entry1:], le.Uint32(b[entry0:])-8); return b },
		"one code twice":            func(b []byte) []byte { le.PutUint32(b[entry1:], le.Uint32(b[entry0:])); return b },
		"a record past the end":     func(b []byte) []byte { le.PutUint32(b[entry0+4:], uint32(len(b))); return b },
		"a record far away":         func(b []byte) []byte { le.PutUint32(b[entry0+4:], 0xFFFFFFF0); return b },
		"a record of 10 bytes":      func(b []byte) []byte { le.PutUint16(b[record0:], 10); return b },
		"a record of huge size":     func(b []byte) []byte { le.PutUint16(b[record0:], 0xFFFE); return b },
		"a name past its record":    func(b []byte) []byte { b[record0+9] = 255; return b },
		"a text past its record":    func(b []byte) []byte { b[record0+9+1+2] = 255; return b },
		"a block that names itself": func(b []byte) []byte { le.PutUint32(b[entry0+4:], index+1); return b },
		"a block before its parent": func(b []byte) []byte { le.PutUint32(b[entry0+4:], 8+1); return b },
		"facilities past the end":   func(b []byte) []byte { le.PutUint32(b[12:], uint32(len(b)-1)); return b },
		"facilities of huge size":   func(b []byte) []byte { le.PutUint16(b[facilities:], 0xFFFF); return b },
		"a facility name too long":  func(b []byte) []byte { b[facilities+4] = 200; return b },
		"a facility entry cut":      func(b []byte) []byte { le.PutUint16(b[facilities:], 2); return b },
	}

	if _, err := Parse(good); err != nil {
		t.Fatalf("the undamaged section: %v", err)
	}

	for name, damage := range tests {
		s, err := Parse(damage(append([]byte(nil), good...)))
		if !errors.Is(err, ErrFormat) {
			t.Errorf("%s: parsed as %+v with error %v", name, s, err)
		}
	}
}

// TestParseBlocksNamedOften gives the reader an index in which every entry of
// every block names the next block, eight blocks deep, and the last block is
// empty. Followed naively that is 63 to the seventh power visits. The reader
// must refuse it at once.
func TestParseBlocksNamedOften(t *testing.T) {
	t.Parallel()

	const (
		levels = 7
		block  = 8 + IndexEntries*8
	)

	b := make([]byte, HeaderSize+levels*block+8)
	le := binary.LittleEndian
	le.PutUint16(b[2:], Mark)
	le.PutUint32(b[4:], uint32(len(b)))
	le.PutUint32(b[8:], HeaderSize)
	le.PutUint32(b[12:], uint32(len(b)-2))

	for level := 0; level < levels; level++ {
		at := HeaderSize + level*block
		le.PutUint16(b[at:], block)

		for e := 0; e < IndexEntries; e++ {
			le.PutUint32(b[at+8+e*8+4:], uint32(at+block)+1)
		}
	}

	// The last block: a header and no entries.
	le.PutUint16(b[HeaderSize+levels*block:], 8)

	start := time.Now()

	if _, err := Parse(b); !errors.Is(err, ErrFormat) {
		t.Errorf("error %v", err)
	}

	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the refusal took %v", took)
	}
}

// TestPointer writes and reads a pointer section, and refuses damaged ones.
func TestPointer(t *testing.T) {
	t.Parallel()

	b, err := Pointer{File: "SYS$MESSAGE:JSONMSG"}.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	if kind, err := Kind(b); err != nil || kind != KindPointer {
		t.Errorf("Kind = %d, %v", kind, err)
	}

	if p, err := ParsePointer(b); err != nil || p.File != "SYS$MESSAGE:JSONMSG" {
		t.Errorf("ParsePointer = %+v, %v", p, err)
	}

	// Bytes after the section are not its concern.
	if p, err := ParsePointer(append(b, 1, 2, 3)); err != nil || p.File != "SYS$MESSAGE:JSONMSG" {
		t.Errorf("with bytes after it: %+v, %v", p, err)
	}

	damage := map[string]func(b []byte) []byte{
		"messages":            func(b []byte) []byte { b[0] = KindMessages; return b },
		"no mark":             func(b []byte) []byte { b[2] = 0; return b },
		"a size past the end": func(b []byte) []byte { b[4]++; return b },
		"a size of 8":         func(b []byte) []byte { b[4] = 8; return b },
		"a name too long":     func(b []byte) []byte { b[8]++; return b },
		"cut short":           func(b []byte) []byte { return b[:len(b)-1] },
	}

	for name, f := range damage {
		if p, err := ParsePointer(f(append([]byte(nil), b...))); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: parsed as %+v with error %v", name, p, err)
		}
	}
}

// TestVector builds a vector of two message sections and a pointer and reads
// it back, then damages it.
func TestVector(t *testing.T) {
	t.Parallel()

	one, _ := numbered(2).Bytes()
	two, _ := numbered(70).Bytes()
	three, _ := Pointer{File: "ELSEWHERE"}.Bytes()

	v := BuildVector(one, two, three)

	if !bytes.Equal(v[:16], VectorHeader[:]) {
		t.Errorf("the vector starts % X", v[:16])
	}

	offsets, err := ReadVector(v)
	if err != nil {
		t.Fatal(err)
	}

	// The header, three longwords, and the zero come to 32 bytes.
	want := []int{32, 32 + len(one), 32 + len(one) + len(two)}
	if !reflect.DeepEqual(offsets, want) {
		t.Errorf("offsets %v, want %v", offsets, want)
	}

	entries, err := Read(v)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 3 || len(entries[0].Messages.Messages) != 2 ||
		len(entries[1].Messages.Messages) != 70 || entries[2].Pointer.File != "ELSEWHERE" {
		t.Errorf("entries %+v", entries)
	}

	// A damaged second section costs only itself.
	damaged := append([]byte(nil), v...)
	damaged[offsets[1]+2] = 0

	entries, err = Read(damaged)
	if !errors.Is(err, ErrFormat) || len(entries) != 2 || entries[1].Pointer == nil {
		t.Errorf("with one section damaged: %+v, %v", entries, err)
	}

	le := binary.LittleEndian

	refused := map[string]func(b []byte) []byte{
		"too short":              func(b []byte) []byte { return b[:19] },
		"another type of vector": func(b []byte) []byte { b[0] = 1; return b },
		"a list with no end":     func(b []byte) []byte { return b[:28] },
		"a section before it":    func(b []byte) []byte { le.PutUint32(b[16:], uint32(0xFFFFFFFF-99)); return b },
		"a section past the end": func(b []byte) []byte { le.PutUint32(b[16:], uint32(len(b))); return b },
	}

	for name, f := range refused {
		_, err := ReadVector(f(append([]byte(nil), v...)))
		if !errors.Is(err, ErrFormat) {
			t.Errorf("%s: error %v", name, err)
		}
	}

	if _, err := ReadVector([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}); !errors.Is(err, ErrNotMessages) {
		t.Errorf("another type of vector: error %v", err)
	}
}

// TestVectorLimit lists 50 sections. The reader takes the first 41, the
// limit that the Internals book gives for an image.
func TestVectorLimit(t *testing.T) {
	t.Parallel()

	one, _ := numbered(1).Bytes()

	var sections [][]byte
	for i := 0; i < 50; i++ {
		sections = append(sections, one)
	}

	offsets, err := ReadVector(BuildVector(sections...))
	if err != nil || len(offsets) != MaxSections {
		t.Errorf("%d offsets, error %v", len(offsets), err)
	}
}

// FuzzParse gives the reader arbitrary bytes. It must never panic. What it
// accepts must be writable, and must read back the same.
func FuzzParse(f *testing.F) {
	for _, n := range []int{0, 1, 3, 64, 130} {
		b, _ := numbered(n).Bytes()
		f.Add(b)
	}

	f.Add(probeFile(f, "msg214", "mafile.exe")[0x218:])
	f.Add(objectSections(f, probeFile(f, "msg214", "e11.obj"))["MSG$SECTION"])
	f.Add(objectSections(f, probeFile(f, "msg214", "e06.obj"))["MSG$SECTION"])

	f.Fuzz(func(t *testing.T, b []byte) {
		s, err := Parse(b)
		if err != nil {
			if !errors.Is(err, ErrFormat) {
				t.Fatalf("an error that is not ErrFormat: %v", err)
			}

			return
		}

		out, err := s.Bytes()
		if err != nil {
			// The reader takes a facility table as it finds it. The
			// writer refuses one number twice.
			if !errors.Is(err, ErrEncode) {
				t.Fatalf("an error that is not ErrEncode: %v", err)
			}

			return
		}

		again, err := Parse(out)
		if err != nil {
			t.Fatalf("what Bytes wrote does not parse: %v", err)
		}

		sort.SliceStable(s.Facilities, func(i, j int) bool { return s.Facilities[i].Number < s.Facilities[j].Number })

		if !reflect.DeepEqual(again.Messages, s.Messages) || !reflect.DeepEqual(again.Facilities, s.Facilities) {
			t.Fatalf("read back differs:\n got %+v\nwant %+v", again, s)
		}

		// Every message that was read is found by its code.
		for _, m := range s.Messages {
			if m.Code&^CodeMask != 0 {
				continue
			}

			if found, ok := s.Lookup(m.Code); !ok || found != m {
				t.Fatalf("Lookup(%08X) = %+v, %v", m.Code, found, ok)
			}
		}
	})
}

// FuzzRead gives the vector's reader arbitrary bytes. It must never panic,
// and every offset it returns must lie within the bytes.
func FuzzRead(f *testing.F) {
	one, _ := numbered(2).Bytes()
	two, _ := Pointer{File: "ELSEWHERE"}.Bytes()
	f.Add(BuildVector(one, two))
	f.Add(BuildVector())
	f.Add(probeFile(f, "msg214b", "mb1.exe")[0xC00:])
	f.Add(probeFile(f, "msg214b", "mbp.exe")[0xC00:])

	f.Fuzz(func(t *testing.T, b []byte) {
		offsets, err := ReadVector(b)
		if err != nil {
			if !errors.Is(err, ErrFormat) {
				t.Fatalf("an error that is not ErrFormat: %v", err)
			}
		}

		if len(offsets) > MaxSections {
			t.Fatalf("%d offsets", len(offsets))
		}

		for _, off := range offsets {
			if off < 0 || off+8 > len(b) {
				t.Fatalf("offset %d of %d bytes", off, len(b))
			}
		}

		entries, err := Read(b)
		if err != nil && !errors.Is(err, ErrFormat) {
			t.Fatalf("an error that is not ErrFormat: %v", err)
		}

		for _, e := range entries {
			if (e.Messages == nil) == (e.Pointer == nil) {
				t.Fatalf("an entry with both or neither: %+v", e)
			}
		}
	})
}

// repeatedIndex returns a section of n messages whose index names the
// first message's record for every code: what a hostile file can hold,
// since nothing in the format ties a record to one code. The first
// message's text is 200 characters.
func repeatedIndex(t *testing.T, n int) []byte {
	t.Helper()

	if n > IndexEntries {
		t.Fatalf("%d messages need more than one index block", n)
	}

	s := numbered(n)
	s.Messages[0].Text = strings.Repeat("a long text ", 16) + "12345678"

	b, err := s.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	le := binary.LittleEndian

	// With one index block, the header's root is the block, and each of
	// its entries is a code and the offset of the code's record.
	root := le.Uint32(b[8:])
	first := le.Uint32(b[root+indexHeader+4:])

	for e := 0; e < n; e++ {
		le.PutUint32(b[root+indexHeader+uint32(e)*entrySize+4:], first)
	}

	return b
}

// TestParseSharesText checks that the messages of a section hold no copy
// of their own of a text: an index that names one record for every code
// costs one text, not one for each code.
func TestParseSharesText(t *testing.T) {
	t.Parallel()

	s, err := Parse(repeatedIndex(t, IndexEntries))
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Messages) != IndexEntries {
		t.Fatalf("%d messages, want %d", len(s.Messages), IndexEntries)
	}

	first := s.Messages[0]
	if len(first.Text) != 200 || first.Name != "M1" {
		t.Fatalf("the first message is %q %q", first.Name, first.Text)
	}

	for i, m := range s.Messages {
		if m.Text != first.Text || m.Name != first.Name {
			t.Fatalf("message %d is %q %q, want the first record's", i, m.Name, m.Text)
		}

		// The same bytes, not equal ones: the strings start at one
		// address.
		if unsafe.StringData(m.Text) != unsafe.StringData(first.Text) ||
			unsafe.StringData(m.Name) != unsafe.StringData(first.Name) {
			t.Fatalf("message %d has a copy of its own of the record's strings", i)
		}
	}
}

// TestReaderSharesSections checks that a file's section is parsed once,
// however many entries and vectors name it: a vector of MaxSections
// entries that all name one section, read as two vectors of one file,
// gives every entry the same parsed section.
func TestReaderSharesSections(t *testing.T) {
	t.Parallel()

	one, _ := numbered(40).Bytes()

	// A vector of MaxSections entries, then the section. Each longword
	// of the list holds the distance from itself to the section.
	list := len(VectorHeader)
	at := list + 4*MaxSections + 4

	b := append([]byte(nil), VectorHeader[:]...)
	b = append(b, make([]byte, at-list)...)

	for i := 0; i < MaxSections; i++ {
		binary.LittleEndian.PutUint32(b[list+4*i:], uint32(at-(list+4*i)))
	}

	b = append(b, one...)

	r := NewReader(b)

	var all []Entry

	for range 2 {
		entries, err := r.Vector(0, len(b))
		if err != nil || len(entries) != MaxSections {
			t.Fatalf("%d entries, error %v; want %d and none", len(entries), err, MaxSections)
		}

		all = append(all, entries...)
	}

	for i, e := range all {
		if e.Messages == nil || e.Messages != all[0].Messages {
			t.Fatalf("entry %d has a parse of its own", i)
		}
	}

	if _, ok := all[0].Messages.Lookup(0x0BE98000 | 7<<3); !ok {
		t.Error("the shared section lacks its messages")
	}

	// Read is the same for a file of one vector.
	entries, err := Read(b)
	if err != nil || len(entries) != MaxSections || entries[1].Messages != entries[0].Messages {
		t.Errorf("Read: %d entries, error %v, or parses of their own", len(entries), err)
	}

	// A range that is not in the file is refused.
	if _, err := r.Vector(0, len(b)+1); !errors.Is(err, ErrFormat) {
		t.Errorf("a vector past the file's end: %v, want ErrFormat", err)
	}
}

// TestReaderBudget checks that the sections of one file hold no more
// bytes together than the file has: sections that overlap, as no
// linker's do, are refused once they do.
func TestReaderBudget(t *testing.T) {
	t.Parallel()

	first, _ := numbered(30).Bytes()
	second, _ := numbered(60).Bytes()

	// The first section claims the second's bytes as its own too. A
	// section may be longer than what its index uses, so each of the two
	// is sound alone.
	binary.LittleEndian.PutUint32(first[4:], uint32(len(first)+len(second)))

	b := BuildVector(first, second)

	entries, err := Read(b)
	if len(entries) != 1 || entries[0].Messages == nil || len(entries[0].Messages.Messages) != 30 {
		t.Fatalf("%d entries; want the first section alone", len(entries))
	}

	if !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), "more bytes than the file") {
		t.Errorf("the error is %v, want the refusal of the second section", err)
	}

	// Sections that do not overlap fit, whatever their number.
	first, _ = numbered(30).Bytes()

	entries, err = Read(BuildVector(first, second, first, second))
	if err != nil || len(entries) != 4 {
		t.Errorf("four sections side by side: %d entries, error %v", len(entries), err)
	}
}
