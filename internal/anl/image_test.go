package anl

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmsimage"
)

// imageFixtureDirs hold real LINK's images with VMS's ANALYZE/IMAGE
// output for each beside them (NAME.EXE and NAME.ANI, or NAME.ANL in the
// last directory, whose images hold message sections).
var imageFixtureDirs = []string{
	"../../testdata/mar/vax",
	"../../testdata/link/vax",
	"../../testdata/mar/list/vax",
	"../../testdata/mar/round/vax",
	"../../testdata/mar/dst/vax",
	"../../testdata/link68/vax",
	messageFixtureDir,
}

// messageFixtureDir holds the images of Phase 214's probe.
const messageFixtureDir = "../../testdata/msg214/vax"

// imageFixture is one image and its real analysis.
type imageFixture struct {
	name     string
	data     []byte
	analysis []byte
}

// imageFixtures returns every image that has an analysis beside it.
func imageFixtures(t *testing.T) []imageFixture {
	t.Helper()

	var out []imageFixture

	for _, dir := range imageFixtureDirs {
		// The other directories' NAME.ANL is the report on NAME.OBJ.
		pattern := "*.ani"
		if dir == messageFixtureDir {
			pattern = "*.anl"
		}

		anis, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			t.Fatal(err)
		}

		for _, ani := range anis {
			// A report with no image beside it is of an object module.
			data, err := os.ReadFile(strings.TrimSuffix(ani, filepath.Ext(ani)) + ".exe")
			if err != nil {
				continue
			}

			analysis, err := os.ReadFile(ani)
			if err != nil {
				t.Fatal(err)
			}

			out = append(out, imageFixture{name: ani, data: data, analysis: analysis})
		}
	}

	if len(out) < 30 {
		t.Fatalf("found %d image fixtures, want at least 30", len(out))
	}

	return out
}

// TestReadImageFixtures decodes every fixture image without a problem.
func TestReadImageFixtures(t *testing.T) {
	for _, f := range imageFixtures(t) {
		img, err := vmsimage.ReadImage(f.data)
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}

		if len(img.Problems) != 0 {
			t.Errorf("%s: %v", f.name, img.Problems)
		}

		// A based shareable image with nothing to fix up has none
		// (testdata/link68's SHR3), and its header says so.
		if img.Fixups == nil && img.IAFVA != 0 {
			t.Errorf("%s: no fixup section", f.name)
		}
	}
}

// TestReadImageAddr checks every field of ADDR.EXE against what VMS's
// analysis of it (addr.ani) shows.
func TestReadImageAddr(t *testing.T) {
	data, err := os.ReadFile("../../testdata/link/vax/addr.exe")
	if err != nil {
		t.Fatal(err)
	}

	img, err := vmsimage.ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	if img.MajorID != "02" || img.MinorID != "05" || img.Blocks != 1 || img.Type != 1 {
		t.Errorf("fixed header: %q %q %d %d", img.MajorID, img.MinorID, img.Blocks, img.Type)
	}

	if img.LinkFlags&0xFF != 0xA8 {
		t.Errorf("link flags %#x", img.LinkFlags)
	}

	if img.Transfers != [3]uint32{0x7FFEDF68, 0x400, 0} {
		t.Errorf("transfers %#x", img.Transfers)
	}

	if img.DSTVBN != 5 || img.DSTBlocks != 1 || img.GSTVBN != 0 {
		t.Errorf("DST %d/%d, GST %d", img.DSTVBN, img.DSTBlocks, img.GSTVBN)
	}

	if img.Name != "ADDR" || img.FileID != "V1.0" || img.LinkerID != "V11-39" {
		t.Errorf("identification %q %q %q", img.Name, img.FileID, img.LinkerID)
	}

	if got := vmsTime(vmsdef.GoTime(img.LinkTime)); got != "30-SEP-2026 06:01:55.86" {
		t.Errorf("link time %s", got)
	}

	if len(img.ISDs) != 5 {
		t.Fatalf("%d ISDs", len(img.ISDs))
	}

	stack, global := img.ISDs[3], img.ISDs[4]

	if stack.Size != 12 || stack.Pages != 20 || stack.Address() != 0x7FFFD800 || stack.Type() != 253 {
		t.Errorf("stack ISD %+v", stack)
	}

	if global.Size != 31 || global.Pages != 264 || global.GlobalName != "LIBRTL_001" ||
		global.GlobalIdent != 0x0100000E || global.Match() != 2 || global.Type() != 3 {
		t.Errorf("global ISD %+v", global)
	}

	f := img.Fixups
	want := &vmsimage.Fixups{
		VA: 0x600, Base: 0x200, ShareCount: 2,
		GFixOffset: 0x40, DotAddrOffset: 0xDC, ChgPrtOffset: 0x50, ShlOffset: 0x5C,
		Shared:      []string{"", "LIBRTL"},
		GRefs:       []vmsimage.RefList{{Image: 1, Values: []uint32{0x478}}},
		DotAddrRefs: []vmsimage.RefList{{Image: 1, Values: []uint32{0}}},
		Protections: []vmsimage.Protection{{Address: 0x400, Pages: 1, Code: 0x0D}},
	}

	if !reflect.DeepEqual(f, want) {
		t.Errorf("fixups\n got %+v\nwant %+v", f, want)
	}
}

// TestReadImageContinuedISDs checks an ISD list that goes on in a second
// header block, and that a short file isn't an image.
func TestReadImageContinuedISDs(t *testing.T) {
	data := make([]byte, 3*vmsimage.BlockSize)
	le := binary.LittleEndian

	le.PutUint16(data[vmsimage.IHDISDOffset:], 0x1F0)
	data[vmsimage.IHDBlockCount] = 2

	// One ISD at the end of the first block, then a continuation mark.
	le.PutUint16(data[0x1F0:], vmsimage.ISDPrivateLength)
	le.PutUint16(data[0x1F2:], 1)
	le.PutUint32(data[0x1F4:], 1)
	le.PutUint16(data[0x1F0+vmsimage.ISDPrivateLength:], vmsimage.ISDContinue)

	// The next, at the start of the second.
	le.PutUint16(data[vmsimage.BlockSize:], vmsimage.ISDDemandZeroLength)
	le.PutUint16(data[vmsimage.BlockSize+2:], 4)
	le.PutUint32(data[vmsimage.BlockSize+4:], 2)

	img, err := vmsimage.ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	if len(img.ISDs) != 2 || img.ISDs[1].Pages != 4 || img.ISDs[1].Address() != 0x400 {
		t.Errorf("ISDs %+v", img.ISDs)
	}

	if len(img.Problems) != 0 {
		t.Errorf("problems %v", img.Problems)
	}

	if _, err := vmsimage.ReadImage(data[:100]); err == nil {
		t.Error("a 100-byte file read as an image")
	}
}

// imagePageHeaderRE matches a page header of real ANALYZE/IMAGE's output.
var imagePageHeaderRE = regexp.MustCompile("\f\nAnalyze Image[^\n]*\n[^\n]*\nANALYZ V07-04\n\n")

// imagePageContent is an image analysis's text without its page layout.
func imagePageContent(analysis []byte) string {
	text := imagePageHeaderRE.ReplaceAllString(string(analysis), "")

	if i := strings.LastIndex(text, "\nANAL"); i >= 0 {
		text = text[:i+1]
	}

	return text
}

// TestImageContent checks every line ANALYZE/IMAGE shows for each
// fixture, ignoring how the lines are laid out on pages.
func TestImageContent(t *testing.T) {
	for _, f := range imageFixtures(t) {
		img, err := vmsimage.ReadImage(f.data)
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}

		rep := AnalyzeImage(img, ImageOptions{})

		var b bytes.Buffer
		if err := WriteText(&b, rep.Lines); err != nil {
			t.Fatal(err)
		}

		if diff := firstDiff(imagePageContent(f.analysis), b.String()); diff != "" {
			t.Errorf("%s: %s", f.name, diff)
		}
	}
}

// imageTimeRE matches the time in an ANALYZE/IMAGE page header.
var imageTimeRE = regexp.MustCompile(`(?m)^(Analyze Image {1,40})[ 0-9]{2}-[A-Z]{3}-[0-9]{4} [0-9:.]{11}`)

// TestImagePages compares each fixture's whole analysis, page layout
// included, masking only the page headers' times.
func TestImagePages(t *testing.T) {
	when := time.Date(2026, time.October, 5, 9, 8, 7, 650_000_000, time.UTC)

	for _, f := range imageFixtures(t) {
		text := string(f.analysis)

		lines := strings.Split(text, "\n")
		file := lines[2]
		command := strings.TrimRight(lines[len(lines)-2], " ")

		img, err := vmsimage.ReadImage(f.data)
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}

		rep := AnalyzeImage(img, ImageOptions{})

		var b bytes.Buffer

		p := NewPager(&b, TitleImage, file, command)
		p.Now = func() time.Time { return when }

		if err := p.Write(rep.Lines); err != nil {
			t.Fatal(err)
		}

		if err := p.Close(); err != nil {
			t.Fatal(err)
		}

		want := imageTimeRE.ReplaceAllString(text, "${1}"+vmsTime(when))
		if diff := firstDiff(want, b.String()); diff != "" {
			t.Errorf("%s: %s", f.name, diff)
		}
	}
}

// TestImageErrors damages ADDR.EXE in one way at a time and checks the
// error each gets, where it's shown, and the closing count.
func TestImageErrors(t *testing.T) {
	good, err := os.ReadFile("../../testdata/link/vax/addr.exe")
	if err != nil {
		t.Fatal(err)
	}

	le := binary.LittleEndian

	// ADDR.EXE's ISDs start at 0xB0 (the first ISD's flags at 0xB8), its
	// global section ISD is the fifth, and its fixup section is at VBN 4,
	// with the G^ list's image index at +0x44.
	const (
		firstISD = 0xB0
		fixups   = 3 * vmsimage.BlockSize
	)

	tests := []struct {
		name   string
		damage func(b []byte)
		want   string
		after  string // the line the error follows
		errors int    // how many errors in all, when not 1
	}{
		{
			name:   "image type",
			damage: func(b []byte) { b[vmsimage.IHDImageType] = 9 },
			want:   "***  Image type 9 is undefined.",
			after:  "\t\timage type: unknown (9)",
		},
		{
			name:   "format",
			damage: func(b []byte) { copy(b[vmsimage.IHDMajorIDOffset:], "03") },
			want:   "***  Image format 03.05 is not the VAX image format, 02.05.",
			after:  "\t\timage type: executable (IHD$K_EXE)",
		},
		{
			name:   "block offset",
			damage: func(b []byte) { le.PutUint16(b[vmsimage.IHDImgIDOffset:], 0x1F0) },
			want:   "***  The identification block's offset, 496, is outside the header.",
			after:  "\t\tThere are no patches at this time.",
		},
		{
			name:   "ISD size",
			damage: func(b []byte) { le.PutUint16(b[firstISD:], 5) },
			want:   "***  Image section descriptor 1's size, 5, is invalid.",
			after:  "",
			errors: 2, // and then no section holds the fixup section
		},
		{
			name:   "section type",
			damage: func(b []byte) { b[firstISD+vmsimage.ISDFlagsOffset+3] = 7 },
			want:   "***  Section type 7 is undefined.",
			after:  "\t\t\tsection type: unknown (7)",
		},
		{
			name:   "VBN",
			damage: func(b []byte) { le.PutUint32(b[firstISD+vmsimage.ISDVBNOffset:], 40) },
			want:   "***  The section's blocks, 40 to 40, are not in the file's 5 blocks of image sections.",
			after:  "\t\t\tbase VBN: 40",
		},
		{
			name:   "image index",
			damage: func(b []byte) { le.PutUint32(b[fixups+0x44:], 7) },
			want:   "***  Image 7 is not a shareable image in the shareable image list.",
			after:  "\t\t1 reference to image 7:",
		},
		{
			name:   "fixup section",
			damage: func(b []byte) { le.PutUint32(b[vmsimage.IHDIAFVA:], 0x10000) },
			want:   "***  No image section holds the fixup section at %X'00010000'.",
			after:  "\t\t\tglobal section name: \"LIBRTL_001\"",
		},
	}

	for _, tt := range tests {
		b := bytes.Clone(good)
		tt.damage(b)

		img, err := vmsimage.ReadImage(b)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}

		rep := AnalyzeImage(img, ImageOptions{})

		want := max(tt.errors, 1)
		if rep.Errors != want {
			t.Errorf("%s: %d errors, want %d", tt.name, rep.Errors, want)
		}

		found := false

		for i, l := range rep.Lines {
			if l.Text != tt.want {
				continue
			}

			found = true

			if tt.after != "" && (i == 0 || rep.Lines[i-1].Text != tt.after) {
				t.Errorf("%s: error follows %q, want %q", tt.name, rep.Lines[i-1].Text, tt.after)
			}
		}

		if !found {
			var text bytes.Buffer
			_ = WriteText(&text, rep.Lines)
			t.Errorf("%s: no %q in\n%s", tt.name, tt.want, text.String())
		}

		closing := fmt.Sprintf("The analysis uncovered %d error%s.", want, plural(want))
		if last := rep.Lines[len(rep.Lines)-3].Text; last != closing {
			t.Errorf("%s: closing line %q", tt.name, last)
		}
	}
}
