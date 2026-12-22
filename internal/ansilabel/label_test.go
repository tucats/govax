package ansilabel

import (
	"bytes"
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/tapeimage"
)

// TestLeaf holds the package to its doc.go: it imports nothing of
// govax's.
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

// reelLabels is every 80-byte record of a reel VMS wrote that begins
// with a label's identifier, in order.
func reelLabels(t *testing.T, name string) [][]byte {
	t.Helper()

	image, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tp197", "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	tape, _, err := tapeimage.Open(tapeimage.NewBuffer(image), tapeimage.Options{})
	if err != nil {
		t.Fatal(err)
	}

	var labels [][]byte

	for {
		rec, st, err := tape.ReadForward()
		if err != nil {
			t.Fatal(err)
		}

		switch st {
		case tapeimage.StatusOK:
			if Identify(rec) != "" {
				labels = append(labels, rec)
			}

			continue
		case tapeimage.StatusTapeMark:
			continue
		}

		return labels
	}
}

// TestReelsRoundTrip parses every label on tp197's reels, INITIALIZE's
// (first.tap) and COPY's (files.tap), and formats it again: the bytes
// must be VMS's own, so that govax writes labels as VMS does.
func TestReelsRoundTrip(t *testing.T) {
	t.Parallel()

	for _, reel := range []string{"first.tap", "files.tap"} {
		labels := reelLabels(t, reel)
		if len(labels) == 0 {
			t.Fatalf("%s: no labels", reel)
		}

		for i, rec := range labels {
			l, err := Parse(rec)
			if err != nil {
				t.Fatalf("%s label %d %q: %v", reel, i, rec, err)
			}

			if got := l.Format(); !bytes.Equal(got, rec) {
				t.Errorf("%s label %d:\n got %q\nwant %q", reel, i, got, rec)
			}

			if l.Name() != string(rec[:4]) {
				t.Errorf("%s label %d: Name %q", reel, i, l.Name())
			}
		}
	}
}

// TestInitializeLabels is first.tap's labels, INITIALIZE MUA0: FIRST1
// on 20-DEC-2026, read field by field and written from fields.
func TestInitializeLabels(t *testing.T) {
	t.Parallel()

	labels := reelLabels(t, "first.tap")
	if len(labels) != 5 {
		t.Fatalf("%d labels, want VOL1 HDR1 HDR2 EOF1 EOF2", len(labels))
	}

	day := Date{Year: 2026, Day: 354}

	vol := &Volume1{ID: "FIRST1", Version: StandardVersion}
	hdr1 := &Header1{
		Kind: KindHeader, FileSet: "FIRST1", Section: 1, Sequence: 0, Generation: 1,
		Created: day, Expires: day, System: Implementation,
	}
	hdr2 := &Header2{RecordFormat: FormatFixed}
	eof1 := *hdr1
	eof1.Kind = KindEOF
	eof2 := *hdr2
	eof2.Kind = KindEOF

	want := []Label{vol, hdr1, hdr2, &eof1, &eof2}
	for i, l := range want {
		if got := l.Format(); !bytes.Equal(got, labels[i]) {
			t.Errorf("%s:\n got %q\nwant %q", l.Name(), got, labels[i])
		}
	}

	h, err := ParseHeader1(labels[1])
	if err != nil {
		t.Fatal(err)
	}

	if *h != *hdr1 {
		t.Errorf("HDR1 = %+v, want %+v", *h, *hdr1)
	}

	if h.Version() != 1 || h.Kind.Trailer() {
		t.Errorf("version %d, trailer %v", h.Version(), h.Kind.Trailer())
	}
}

// TestFileLabels is files.tap's labels for its files: the names in HDR1
// and HDR4, the block counts in EOF1, the record formats and form
// controls in HDR2, and the attributes in HDR3.
func TestFileLabels(t *testing.T) {
	t.Parallel()

	var (
		names  []string
		counts []int
		hdr2s  []*Header2
		hdr3s  []*Header3
		fileID string
	)

	for _, rec := range reelLabels(t, "files.tap") {
		l, err := Parse(rec)
		if err != nil {
			t.Fatal(err)
		}

		switch h := l.(type) {
		case *Header1:
			if h.Kind == KindEOF {
				counts = append(counts, h.BlockCount)
			} else {
				fileID = h.FileID
			}
		case *Header2:
			if h.Kind == KindHeader {
				hdr2s = append(hdr2s, h)
			}
		case *Header3:
			if h.Kind == KindHeader {
				hdr3s = append(hdr3s, h)
			}
		case *Header4:
			if h.Kind == KindHeader {
				names = append(names, JoinName(fileID, h.NameRest))
			}
		}
	}

	wantNames := []string{"TP197T.TXT", "TP197V.TXT", "TP197B.BIN", "TPVAL.OBJ", "TPVAL.EXE", "TP197_A_LONGER_NAME.TXT"}
	if strings.Join(names, " ") != strings.Join(wantNames, " ") {
		t.Errorf("names %q, want %q", names, wantNames)
	}

	if want := []int{1, 1, 1, 1, 2, 1}; !equalInts(counts, want) {
		t.Errorf("block counts %v, want %v", counts, want)
	}

	formats := ""
	for _, h := range hdr2s {
		formats += string(h.RecordFormat) + string(h.FormControl) + strconv.Itoa(h.RecordLength) + " "
	}

	if want := "D 2048 D 204 UM512 DM466 FM512 D 2048 "; formats != want {
		t.Errorf("HDR2s %q, want %q", formats, want)
	}

	// TP197V.TXT: variable (02), carriage return (02), records of up to
	// 200 bytes (%XC8); EFBLK 1 (bytes 8 to 11, high word first).
	a := hdr3s[1].Attributes
	if a[0] != 2 || a[1] != 2 || a[2] != 0xC8 || a[3] != 0 || a[10] != 1 {
		t.Errorf("TP197V.TXT's attributes % X", a)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// TestParseErrors: a record not 80 bytes, one that isn't a label, and
// labels with malformed fields.
func TestParseErrors(t *testing.T) {
	t.Parallel()

	if _, err := Parse(make([]byte, 79)); !errors.Is(err, ErrSize) {
		t.Errorf("79 bytes: %v", err)
	}

	if _, err := Parse(bytes.Repeat([]byte("X"), Size)); !errors.Is(err, ErrUnknown) {
		t.Errorf("data: %v", err)
	}

	if _, err := Parse(append([]byte("UHL1"), bytes.Repeat([]byte(" "), 76)...)); !errors.Is(err, ErrUnknown) {
		t.Errorf("a user label: %v", err)
	}

	good := (&Header1{FileID: "A.B", FileSet: "V", Section: 1, Sequence: 1, Generation: 1}).Format()

	for _, bad := range []struct {
		pos   int
		text  string
		field string
	}{
		{28, "00X1", "file section number"},
		{55, "1 2   ", "block count"},
		{42, "126354", "creation date"},
		{48, "026400", "expiration date"},
	} {
		rec := append([]byte(nil), good...)
		copy(rec[bad.pos-1:], bad.text)

		var fe *FieldError
		if _, err := Parse(rec); !errors.As(err, &fe) || fe.Field != bad.field {
			t.Errorf("%q at %d: %v, want a %s error", bad.text, bad.pos, err, bad.field)
		}
	}

	hdr3 := (&Header3{}).Format()
	copy(hdr3[10:], "G")

	if _, err := Parse(hdr3); err == nil {
		t.Error("HDR3 with a G in it parsed")
	}

	for _, bad := range []struct {
		pos  int
		text string
	}{
		{7, "ZZ"},     // not an access letter, nor octal
		{8, "9"},      // not octal
		{13, "000 0"}, // part blank
	} {
		vol2 := (&Volume2{Owner: 0x10004, Protection: 0xFF00}).Format()
		copy(vol2[bad.pos:], bad.text)

		if _, err := Parse(vol2); err == nil {
			t.Errorf("VOL2 %q parsed", vol2[:20])
		}
	}
}

// TestBlankNumbers: a numeric field of spaces reads as 0, and one padded
// with leading spaces as its number (other systems' tapes).
func TestBlankNumbers(t *testing.T) {
	t.Parallel()

	rec := (&Header1{FileID: "X"}).Format()
	copy(rec[27:], "    ")   // section
	copy(rec[54:], "    12") // block count

	h, err := ParseHeader1(rec)
	if err != nil {
		t.Fatal(err)
	}

	if h.Section != 0 || h.BlockCount != 12 {
		t.Errorf("section %d, block count %d", h.Section, h.BlockCount)
	}
}

// TestVolumes: VOL1 with every field both ways.
func TestVolumes(t *testing.T) {
	t.Parallel()

	v := &Volume1{ID: "TAPE01", Accessibility: 'A', Implementation: Implementation, Owner: "OWNER ID 14CHR", Version: '3'}

	rec := v.Format()
	if want := "VOL1TAPE01A             DECFILE11A   OWNER ID 14CHR                            3"; string(rec) != want {
		t.Errorf("VOL1 %q\nwant %q", rec, want)
	}

	back, err := ParseVolume1(rec)
	if err != nil || *back != *v {
		t.Errorf("VOL1 back %+v, %v", back, err)
	}

}

// TestVolume2: VOL2 as VMS 7.1 wrote it for each of testdata/ans199b's
// protections and owners (and ans199's P01), and read back as VMS read
// it: only the group's and world's read and write kept, a category that
// may write a blank field with no number.
func TestVolume2(t *testing.T) {
	t.Parallel()

	const p01 = 0xFA00 // (S:RWED,O:RWED,G:RE,W)

	uic := func(g, m uint32) uint32 { return g<<16 | m }

	for _, c := range []struct {
		name       string
		owner      uint32
		protection uint16
		want       string // positions 5-19
		back       Volume2
	}{
		{"ans199 P01", uic(0o200, 0o200), p01, "D%C000200A00200",
			Volume2{Owner: uic(0o200, 0o200), Protection: 0x3200, GroupKnown: true, MemberKnown: true}},
		{"V01 all", uic(0o200, 0o200), 0x0000, "D%C            ", Volume2{}},
		{"V02 none", uic(0o200, 0o200), 0xFFFF, "D%C000200000200",
			Volume2{Owner: uic(0o200, 0o200), Protection: 0x3300, GroupKnown: true, MemberKnown: true}},
		{"V03 read", uic(0o200, 0o200), 0xEEEE, "D%CA00200A00200",
			Volume2{Owner: uic(0o200, 0o200), Protection: 0x2200, GroupKnown: true, MemberKnown: true}},
		{"V04 write", uic(0o200, 0o200), 0xDDDD, "D%C            ", Volume2{}},
		{"V05 execute", uic(0o200, 0o200), 0xBBBB, "D%C000200000200",
			Volume2{Owner: uic(0o200, 0o200), Protection: 0x3300, GroupKnown: true, MemberKnown: true}},
		{"V06 delete", uic(0o200, 0o200), 0x7777, "D%C000200000200",
			Volume2{Owner: uic(0o200, 0o200), Protection: 0x3300, GroupKnown: true, MemberKnown: true}},
		{"V07 world read", uic(0o200, 0o200), 0xE000, "D%CA00200      ",
			Volume2{Owner: uic(0o200, 0), Protection: 0x2000, GroupKnown: true}},
		{"V08 each its own", uic(0o200, 0o200), 0xFDEC, "D%C000200      ",
			Volume2{Owner: uic(0o200, 0), Protection: 0x3000, GroupKnown: true}},
		{"V09 [1,4]", uic(1, 4), p01, "D%C000001A00004",
			Volume2{Owner: uic(1, 4), Protection: 0x3200, GroupKnown: true, MemberKnown: true}},
		{"V10 [377,1]", uic(0o377, 1), p01, "D%C000377A00001",
			Volume2{Owner: uic(0o377, 1), Protection: 0x3200, GroupKnown: true, MemberKnown: true}},
		{"V11 [37776,123456]", uic(0o37776, 0o123456), p01, "D%C037776B23456",
			Volume2{Owner: uic(0o37776, 0o123456), Protection: 0x3200, GroupKnown: true, MemberKnown: true}},
	} {
		rec := (&Volume2{Owner: c.owner, Protection: c.protection}).Format()
		if got := string(rec[4:19]); got != c.want || strings.TrimSpace(string(rec[19:])) != "" {
			t.Errorf("%s: VOL2 %q, want %q", c.name, rec, c.want)
		}

		back, err := ParseVolume2(rec)
		if err != nil || *back != c.back {
			t.Errorf("%s: read back %+v, %v; want %+v", c.name, back, err, c.back)
		}
	}
	// The owner a blank field didn't record is the mounter's: VMS gave
	// [200,4] to SYSTEM's mount of V07 and V08, and [1,4] of V01.
	back, _ := ParseVolume2((&Volume2{Owner: uic(0o200, 0o200), Protection: 0xE000}).Format())
	if got := back.OwnerFor(uic(1, 4)); got != uic(0o200, 4) {
		t.Errorf("V07's owner for [1,4]: %o", got)
	}

	all, _ := ParseVolume2((&Volume2{Owner: uic(0o200, 0o200)}).Format())
	if got := all.OwnerFor(uic(1, 4)); got != uic(1, 4) {
		t.Errorf("V01's owner for [1,4]: %o", got)
	}
}

// TestHeader4: a name's rest, at most 62 characters, its length at 68.
func TestHeader4(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("X", 70)
	h := &Header4{Kind: KindEOV, NameRest: long}

	rec := h.Format()
	if string(rec[:4]) != "EOV4" || string(rec[67:69]) != "62" {
		t.Errorf("%q", rec)
	}

	back, err := ParseHeader4(rec)
	if err != nil || back.NameRest != long[:NameRestSize] || back.Kind != KindEOV {
		t.Errorf("back %+v, %v", back, err)
	}

	// A rest with trailing spaces of its own keeps them, by its length.
	h = &Header4{NameRest: "AB  "}

	back, err = ParseHeader4(h.Format())
	if err != nil || back.NameRest != "AB  " {
		t.Errorf("rest %q, %v", back.NameRest, err)
	}
}

// TestHeader2Attributes: RMS's attributes in HDR2 (position 16 not a
// space) are positions 16 to 36 and 38 to 50, around the form control.
func TestHeader2Attributes(t *testing.T) {
	t.Parallel()

	attrs := "ABCDEFGHIJKLMNOPQRSTUVWXYZ01234567"
	h := &Header2{Kind: KindHeader, RecordFormat: FormatVariable, BlockLength: 2048, RecordLength: 80, RMSAttributes: attrs, FormControl: FormControlFortran, BufferOffset: 4}

	rec := h.Format()
	if rec[15] != 'A' || rec[36] != 'A' || rec[37] != 'V' || string(rec[50:52]) != "04" {
		t.Errorf("%q", rec)
	}

	back, err := ParseHeader2(rec)
	if err != nil || *back != *h {
		t.Errorf("back %+v, %v", back, err)
	}
}

// TestDates: the Julian form both ways, the century character, leap
// years, and no date.
func TestDates(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		text string
		date Date
		ok   bool
	}{
		{"026354", Date{2026, 354}, true},
		{" 99001", Date{1999, 1}, true},
		{"000366", Date{2000, 366}, true},
		{" 00366", Date{}, false}, // 1900 isn't a leap year
		{"024366", Date{2024, 366}, true},
		{"025366", Date{}, false},
		{" 00000", Date{}, true},
		{"000000", Date{}, true},
		{"126354", Date{}, false},
		{"02635A", Date{}, false},
		{"02635", Date{}, false},
	} {
		d, ok := ParseDate(c.text)
		if ok != c.ok || d != c.date {
			t.Errorf("ParseDate(%q) = %v, %v", c.text, d, ok)
		}
	}

	if s := (Date{2026, 5}).String(); s != "026005" {
		t.Errorf("%q", s)
	}

	if s := (Date{1999, 365}).String(); s != " 99365" {
		t.Errorf("%q", s)
	}

	if s := (Date{}).String(); s != " 00000" {
		t.Errorf("%q", s)
	}

	when := time.Date(2026, time.December, 20, 14, 52, 0, 0, time.UTC)
	if d := DateOf(when); d != (Date{2026, 354}) {
		t.Errorf("DateOf %v", d)
	}

	if tm := (Date{2026, 354}).Time(time.UTC); !tm.Equal(time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Time %v", tm)
	}

	if !(Date{}).Before(Date{1999, 1}) || !(Date{2026, 1}).Before(Date{2026, 2}) || (Date{2027, 1}).Before(Date{2026, 300}) {
		t.Error("Before")
	}
}

// TestVersions: the guide's formula both ways.
func TestVersions(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ v, g, gv int }{
		{1, 1, 0}, {2, 1, 1}, {100, 1, 99}, {101, 2, 0}, {32767, 328, 66},
	} {
		if g, gv := Generation(c.v); g != c.g || gv != c.gv {
			t.Errorf("Generation(%d) = %d, %d", c.v, g, gv)
		}

		if v := Version(c.g, c.gv); v != c.v {
			t.Errorf("Version(%d, %d) = %d", c.g, c.gv, v)
		}
	}

	if v := Version(9999, 99); v != (9998*100+100)%32768 {
		t.Errorf("Version(9999, 99) = %d", v)
	}

	if v := Version(0, 0); v != 1 {
		t.Errorf("Version(0, 0) = %d", v)
	}

	h := &Header1{}
	h.SetVersion(150)

	if h.Generation != 2 || h.GenVersion != 49 || h.Version() != 150 {
		t.Errorf("%+v", h)
	}
}

// TestFileSpecs: the File Applications guide's examples (1.3.1.6.1), as
// what each gives to HDR1 and what the ACP returns.
func TestFileSpecs(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		spec, name string
		version    int
		ansi       bool
		hdr1       string
	}{
		{`"AB2&D""FgHI*k4"" -M";2`, `AB2&D"FGHI*K4" -M`, 2, true, `AB2&D"FGHI*K4" -M`},
		{`"          "`, ``, 0, true, `                 `},
		{`"""""""""""""""""""""""""""";`, `"""""""""""""`, 0, true, `"""""""""""""    `},
		{`"DWDEVOP.DAT"`, `DWDEVOP.DAT`, 0, false, `DWDEVOP.DAT      `},
		{`"VMS_LONG_FILENAME.LONG_FILETYPE"`, `VMS_LONG_FILENAME.LONG_FILETYPE`, 0, false, `VMS_LONG_FILENAME`},
		{`tp197t.txt;1`, `TP197T.TXT`, 1, false, `TP197T.TXT       `},
		{`ABC.;`, `ABC`, 0, false, `ABC              `},
		{`ABC.DEF.7`, `ABC.DEF`, 7, false, `ABC.DEF          `},
	} {
		fs, err := ParseFileSpec(c.spec)
		if err != nil {
			t.Errorf("%s: %v", c.spec, err)
			continue
		}

		if fs.Name != c.name || fs.Version != c.version || fs.ANSI != c.ansi || fs.Wild {
			t.Errorf("%s: %+v", c.spec, fs)
		}

		id, _ := SplitName(fs.Name)
		if got := string((&Header1{FileID: id}).Format()[4:21]); got != c.hdr1 {
			t.Errorf("%s: HDR1 %q, want %q", c.spec, got, c.hdr1)
		}
	}

	wild, err := ParseFileSpec("TP*.T%T;*")
	if err != nil || !wild.Wild || !wild.WildVersion || wild.Name != "TP*.T%T" {
		t.Errorf("wild %+v, %v", wild, err)
	}

	for _, bad := range []string{
		``, `"unterminated`, `"ABC"X`, `A B.C`, `"` + strings.Repeat("X ", 9) + `"`, `ABC;--1`, `ABC;40000`,
		`ABC;X`, strings.Repeat("A", 40) + ".B", "\"TAB\tIN\"", `"lower*"`,
	} {
		if fs, err := ParseFileSpec(bad); err == nil && bad != `"lower*"` {
			t.Errorf("%q parsed: %+v", bad, fs)
		}
	}

	// A version, ";0" too, is given or not; a negative one is a relative
	// version, which VMS 7.1's ACP took and found nothing for
	// (testdata/ans199's A04).
	for spec, want := range map[string]FileSpec{
		"ABC":    {Name: "ABC"},
		"ABC;0":  {Name: "ABC", HasVersion: true},
		"ABC;-1": {Name: "ABC", Version: -1, HasVersion: true},
	} {
		if fs, err := ParseFileSpec(spec); err != nil || fs != want {
			t.Errorf("%s: %+v, %v", spec, fs, err)
		}
	}

	// A quoted name with a wildcard in it is an ANSI name, not a wildcard.
	if fs, err := ParseFileSpec(`"lower*"`); err != nil || fs.Wild || !fs.ANSI || fs.Name != "LOWER*" {
		t.Errorf(`"lower*": %+v, %v`, fs, err)
	}
}

// TestNames: SplitName, JoinName, and SpecOf.
func TestNames(t *testing.T) {
	t.Parallel()

	id, rest := SplitName("TP197_A_LONGER_NAME.TXT")
	if id != "TP197_A_LONGER_NA" || rest != "ME.TXT" {
		t.Errorf("%q %q", id, rest)
	}

	if got := JoinName(id, rest); got != "TP197_A_LONGER_NAME.TXT" {
		t.Errorf("%q", got)
	}

	if got := JoinName("ABC  ", ""); got != "ABC" {
		t.Errorf("%q", got)
	}

	id, rest = SplitName(strings.Repeat("N", 100))
	if len(id)+len(rest) != MaxNameSize {
		t.Errorf("%d", len(id)+len(rest))
	}

	for _, c := range []struct {
		name string
		v    int
		spec string
	}{
		{"TP197T.TXT", 1, "TP197T.TXT;1"},
		// A name without a period is quoted, an empty type after it
		// (VMS 7.1: "A_LONG_FILE_NAME_".;1, testdata/rms200's B02).
		{"ABC", 3, `"ABC".;3`},
		{"A_LONG_FILE_NAME_", 1, `"A_LONG_FILE_NAME_".;1`},
		{`AB2&D"FGHI*K4" -M`, 2, `"AB2&D""FGHI*K4"" -M".;2`},
		{"A B", 1, `"A B".;1`},
		{"A B.C", 1, `"A B.C";1`},
	} {
		if got := SpecOf(c.name, c.v); got != c.spec {
			t.Errorf("SpecOf(%q, %d) = %q, want %q", c.name, c.v, got, c.spec)
		}
	}
}

// FuzzParse feeds Parse any 80 bytes (and other sizes): it may fail but
// never panic, and a label it reads formats back to 80 bytes that parse
// again to the same label.
func FuzzParse(f *testing.F) {
	f.Add([]byte("VOL1FIRST1                                                                     3"))
	f.Add((&Header1{FileID: "X", Created: Date{2026, 1}}).Format())
	f.Add((&Header2{RecordFormat: 'D', RMSAttributes: "Z"}).Format())
	f.Add((&Header3{}).Format())
	f.Add((&Header4{NameRest: "ME.TXT"}).Format())
	f.Add((&Volume2{}).Format())
	f.Add([]byte("HDR4"))

	f.Fuzz(func(t *testing.T, rec []byte) {
		l, err := Parse(rec)
		if err != nil {
			return
		}

		out := l.Format()
		if len(out) != Size {
			t.Fatalf("%s formatted to %d bytes", l.Name(), len(out))
		}

		again, err := Parse(out)
		if err != nil {
			t.Fatalf("%q formatted as %q, which doesn't parse: %v", rec, out, err)
		}

		if !bytes.Equal(again.Format(), out) {
			t.Fatalf("%q: %q then %q", rec, out, again.Format())
		}
	})
}

// FuzzFileSpec feeds ParseFileSpec anything: it may fail but never
// panic, a name it reads fits a tape, and a version is from -32,767
// (a relative version) to 32,767.
func FuzzFileSpec(f *testing.F) {
	f.Add(`"AB2&D""FgHI*k4"" -M";2`)
	f.Add("TP*.T%T;*")
	f.Add("ABC.DEF.7")
	f.Add("0;-1")

	f.Fuzz(func(t *testing.T, spec string) {
		fs, err := ParseFileSpec(spec)
		if err != nil {
			return
		}

		if len(fs.Name) > MaxNameSize || fs.Version < -MaxVersion || fs.Version > MaxVersion {
			t.Fatalf("%q: %+v", spec, fs)
		}
	})
}
