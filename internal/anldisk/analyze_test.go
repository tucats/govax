package anldisk_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// sample is a built sample volume's bytes, built once.
var sample = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "anldisk")
	if err != nil {
		return nil, err
	}

	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "sample.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		return nil, err
	}

	return os.ReadFile(path)
})

// damaged copies the sample volume, applies harm to it, and returns the
// copy's path.
func damaged(t *testing.T, harm func(v *damage.Volume) error) string {
	t.Helper()

	data, err := sample()
	if err != nil {
		t.Fatalf("BuildSample: %v", err)
	}

	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	v, err := damage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	err = harm(v)
	if cErr := v.Close(); err == nil {
		err = cErr
	}

	if err != nil {
		t.Fatalf("damaging the sample: %v", err)
	}

	return path
}

// analyze runs the engine on the container at path.
func analyze(t *testing.T, path string) *anldisk.Report {
	t.Helper()

	c, err := diskimage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer c.Close()

	now, _ := vmstime.ParseVMSTime("01-JAN-2090 00:00:00.00")

	r, err := anldisk.Analyze(c, anldisk.Options{Now: now})
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	return r
}

// messages is the report's findings as VMS shows them, one after another.
func messages(r *anldisk.Report) string {
	var b strings.Builder
	for _, f := range r.Findings {
		b.WriteString(f.Message())
		b.WriteString("\n")
	}

	return b.String()
}

// number looks a sample file's number up.
func number(t *testing.T, v *damage.Volume, spec string) uint32 {
	t.Helper()

	n, err := v.Number(spec)
	if err != nil {
		t.Fatal(err)
	}

	return n
}

// openQuota is what every govax volume reports: it has no QUOTA.SYS.
const openQuota = "%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS\n-SYSTEM-W-NOSUCHFILE, no such file\n"

func TestCleanSample(t *testing.T) {
	t.Parallel()

	r := analyze(t, damaged(t, func(*damage.Volume) error { return nil }))

	if got := messages(r); got != openQuota {
		t.Errorf("a clean volume reports:\n%s", got)
	}

	if len(r.Files) != 62 { // 61 files, and MANY.DAT's extension header
		t.Errorf("%d headers, want 62", len(r.Files))
	}

	extensions := 0
	for _, f := range r.Files {
		if f.Segment != 0 {
			extensions++

			if f.Segment != 1 || f.Directory != "" {
				t.Errorf("extension header %+v", f)
			}
		}
	}

	if extensions != 1 {
		t.Errorf("%d extension headers, want 1", extensions)
	}

	if f := r.Files[0]; f.Name != "INDEXF.SYS;1" || f.Directory != "[000000]" {
		t.Errorf("file 1 is %+v", f)
	}
}

// TestFindings damages the sample one way at a time and checks what the
// engine says, message by message, after OPENQUOTA.
// damageCase is one way to harm the sample volume and the findings
// ANALYZE/DISK_STRUCTURE then reports.
type damageCase struct {
	name string
	harm func(t *testing.T, v *damage.Volume) error
	want []string // each finding's message, its first line enough
}

// damageCases are TestFindings's cases, which TestRepairCases repairs.
var damageCases = []damageCase{
	{"checksum", func(t *testing.T, v *damage.Volume) error {
		return v.BadChecksum(number(t, v, damage.SampleNotes))
	}, []string{
		"%ANALDISK-W-BADHEADER, file (17,1,1) \n\tinvalid file header\n-ANALDISK-I-BAD_CHECKSUM, header checksum invalid\n" +
			"-ANALDISK-I-INVHEADER_BUSY, invalid file header marked \"busy\"\n\tin index file bitmap",
		"%ANALDISK-W-ALLOCCLR, blocks incorrectly marked allocated\n\tLBN 124 to 124, RVN 1",
		"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry\n\t[A]NOTES.TXT;1\n-ANALDISK-I-BAD_DIRHEADER, no valid file header for directory",
		"%ANALDISK-W-FREESPADRIFT, free block count of 1951 is incorrect (RVN 1);\n\tthe correct value is 1952",
	}},
	{"map before ident", func(t *testing.T, v *damage.Volume) error {
		return v.SetAreaOffsets(number(t, v, "[C]C01.TXT;1"), 40, 30, 255, 255)
	}, []string{
		"%ANALDISK-W-BADHEADER, file (21,1,1) \n\tinvalid file header\n-ANALDISK-I-BAD_MPOFFSET, MPOFFSET field is bad\n-ANALDISK-I-INVHEADER_BUSY",
		"%ANALDISK-W-ALLOCCLR",
		"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry\n\t[C]C01.TXT;1",
		"%ANALDISK-W-FREESPADRIFT",
	}},
	{"future dates", func(t *testing.T, v *damage.Volume) error {
		future, _ := vmstime.ParseVMSTime("01-JAN-2100 00:00:00.00")
		n := number(t, v, "[C]C03.TXT;1")

		if err := v.SetDate(n, damage.Revised, future); err != nil {
			return err
		}

		return v.SetDate(n, damage.Created, future)
	}, []string{
		"%ANALDISK-W-FUTCREDAT, file (23,1,1) [C]C03.TXT;1\n\tcreation date is in the future",
		"%ANALDISK-W-FUTREVDAT, file (23,1,1) [C]C03.TXT;1\n\trevision date is in the future",
	}},
	{"end of file and high block", func(t *testing.T, v *damage.Volume) error {
		if err := v.SetEndOfFile(number(t, v, "[C]C06.TXT;1"), 50, 0); err != nil {
			return err
		}

		return v.SetHighBlock(number(t, v, "[C]C07.TXT;1"), 9)
	}, []string{
		"%ANALDISK-W-BADEFBLK, file (26,1,1) [C]C06.TXT;1\n\tinconsistent EFBLK and map area",
		"%ANALDISK-I-BADHIGHWATER, file (26,1,1) C06.TXT;1\n\tinconsistent highwater mark and EFBLK",
		"%ANALDISK-W-BADHIBLK, file (27,1,1) [C]C07.TXT;1\n\tinconsistent HIBLK and map area",
	}},
	{"record attributes", func(t *testing.T, v *damage.Volume) error {
		if err := v.SetRecordAttributes(number(t, v, "[C]C08.TXT;1"), ondisk.AttrImpliedCC|0x20); err != nil {
			return err
		}

		return v.SetRecordAttributes(number(t, v, "[C]C09.TXT;1"), ondisk.AttrFortranCC|ondisk.AttrImpliedCC|ondisk.AttrNoSpan)
	}, []string{
		"%ANALDISK-I-BAD_RECATTR, file (28,1,1) [C]C08.TXT;1\n\tfile record format: Variable\n" +
			"\tinconsistent file attributes: Implied carriage control, Bit 5",
		"%ANALDISK-I-BAD_RECATTR, file (29,1,1) [C]C09.TXT;1\n\tfile record format: Variable\n" +
			"\tinconsistent file attributes: FORTRAN carriage control, Implied carriage control, Non-spanned",
	}},
	{"characteristics", func(t *testing.T, v *damage.Volume) error {
		if err := v.SetCharacteristics(number(t, v, "[C]C08.TXT;1"), ondisk.FchMarkDel, 0); err != nil {
			return err
		}

		if err := v.SetCharacteristics(number(t, v, "[C]C09.TXT;1"), ondisk.FchLocked, 0); err != nil {
			return err
		}

		return v.SetCharacteristics(number(t, v, "[C]C10.TXT;1"), ondisk.FchDirectory, 0)
	}, []string{
		"%ANALDISK-W-DELHEADER, file (28,1,1) C08.TXT;1\n\tmarked for delete",
		"%ANALDISK-W-LOCKHEADER, file (29,1,1) [C]C09.TXT;1\n\tdeaccess locked",
		"%ANALDISK-W-DIRNAME, directory file [C]C10.TXT;1 is not named '.DIR;1'",
		"%ANALDISK-W-BADDIRATTR, directory [C.C10] has invalid attributes\n-ANALDISK-I-BAD_DIRCONTIG, directory file not contiguous\n" +
			"-ANALDISK-I-BAD_DIRNOSPAN, NOSPAN bit not set in directory file header\n-ANALDISK-I-BAD_DIREFBLK, EFBLK indicates zero length directory file",
	}},
	{"extension sequence", func(t *testing.T, v *damage.Volume) error {
		h, _, err := v.Header(number(t, v, damage.SampleMany))
		if err != nil {
			return err
		}

		return v.SetSegment(h.ExtensionFid.Number(), 5)
	}, []string{
		// Named by the header read last, the extension, which has no
		// name; its blocks count as in use.
		"%ANALDISK-W-INVEXTHDR, file (64,2,1) \n\tinvalid extension file header sequence",
		"%ANALDISK-W-BADHIBLK, file (62,2,1) \n",
		"%ANALDISK-W-BADEFBLK, file (62,2,1) \n",
		"%ANALDISK-W-LOSTEXTHDR, file (64,2,1) \n\tclaims to be an extension file header",
	}},
	{"extension link", func(t *testing.T, v *damage.Volume) error {
		return v.SetExtension(number(t, v, damage.SampleDeep), ondisk.Fid{Num: 590, Seq: 1})
	}, []string{
		"%ANALDISK-W-READHEADER, file (590,1,1) \n\tfile header read error\n-SYSTEM-W-ENDOFFILE, end of file",
	}},
	{"bitmap", func(t *testing.T, v *damage.Volume) error {
		if err := v.SetBitmap(2380, 10, true); err != nil {
			return err
		}

		extents, err := v.Map(number(t, v, damage.SampleNotes))
		if err != nil {
			return err
		}

		return v.SetBitmap(extents[0].StartLBN, extents[0].Count, false)
	}, []string{
		"%ANALDISK-W-ALLOCSET, blocks incorrectly marked free\n\tLBN 124 to 124, RVN 1",
		"%ANALDISK-W-ALLOCCLR, blocks incorrectly marked allocated\n\tLBN 2380 to 2389, RVN 1",
		"%ANALDISK-W-FREESPADRIFT, free block count of 1942 is incorrect (RVN 1);\n\tthe correct value is 1951",
	}},
	{"multiply allocated", func(t *testing.T, v *damage.Volume) error {
		target, err := v.Map(number(t, v, "[C]C02.TXT;1"))
		if err != nil {
			return err
		}

		return v.MoveExtent(number(t, v, "[C]C01.TXT;1"), target[0].StartLBN)
	}, []string{
		"%ANALDISK-W-ALLOCCLR, blocks incorrectly marked allocated\n\tLBN 128 to 128, RVN 1",
		"%ANALDISK-W-MULTALLOC, file (21,1,1) [C]C01.TXT;1\n\tmultiply allocated blocks\n\tVBN 1 to 1\n\tLBN 129 to 129, RVN 1",
		"%ANALDISK-W-MULTALLOC, file (22,1,1) [C]C02.TXT;1\n\tmultiply allocated blocks\n\tVBN 1 to 1\n\tLBN 129 to 129, RVN 1",
		"%ANALDISK-W-FREESPADRIFT",
	}},
	{"delete cut short", func(t *testing.T, v *damage.Volume) error {
		return v.FreeHeader(number(t, v, damage.SampleOne))
	}, []string{
		// Its checksum good: not a valid deleted header (ANA2).
		"%ANALDISK-W-BADHEADER, file (19,1,1) \n\tinvalid file header\n-ANALDISK-I-FIDNUM_ZERO, file number zero but not a valid deleted header",
		"%ANALDISK-W-ALLOCCLR",
		"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry\n\t[D]ONE.TXT;1",
		"%ANALDISK-W-FREESPADRIFT",
	}},
	{"entries", func(t *testing.T, v *damage.Volume) error {
		if err := v.SetEntryFid("[C]C05.TXT;1", ondisk.Fid{Num: 590, Seq: 9}); err != nil {
			return err
		}

		if err := v.SetSequence(number(t, v, "[C]C06.TXT;1"), 77); err != nil {
			return err
		}

		dirD, err := v.Lookup(damage.SampleDirD)
		if err != nil {
			return err
		}

		return v.SetBacklink(number(t, v, "[C]C07.TXT;1"), dirD)
	}, []string{
		"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry\n\t[C]C05.TXT;1\n-ANALDISK-I-BAD_DIRHEADER, no valid file header for directory",
		"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry\n\t[C]C06.TXT;1\n-ANALDISK-I-BAD_DIRFIDSEQ, invalid file sequence number in directory file ID",
		"%ANALDISK-W-BACKLINK, directory (13,1,1) [000000]C.DIR;1\n\tincorrect back link for entry C07.TXT;1",
		"%ANALDISK-W-LOSTHEADER, file (25,1,1) C05.TXT;1\n\tnot found in a directory",
		"%ANALDISK-W-LOSTHEADER, file (26,77,1) C06.TXT;1\n\tnot found in a directory",
	}},
	{"bad directory record", func(t *testing.T, v *damage.Volume) error {
		return v.SetFirstRecordSize(number(t, v, damage.SampleDirB), 1, 3)
	}, []string{
		"%ANALDISK-W-BADDIR, directory [A.B] has invalid format\n-ANALDISK-I-BAD_DIRSIZE, directory record has invalid size",
		"%ANALDISK-W-LOSTHEADER, file (18,1,1) DEEP.TXT;1\n\tnot found in a directory",
	}},
	{"alternate home block", func(t *testing.T, v *damage.Volume) error {
		return v.WriteLBN(v.Home.AlternateHomeLBN, make([]byte, 512))
	}, []string{
		"%ANALDISK-W-CHKALTHOME, invalid alternate home block, VBN 3, RVN 1",
	}},
	{"alternate index file header", func(t *testing.T, v *damage.Volume) error {
		return v.WriteLBN(v.Home.AlternateIndexLBN, make([]byte, 512))
	}, []string{
		"%ANALDISK-W-ALTIHDBAD, invalid alternate index file header, RVN 1",
	}},
	{"storage control block", func(t *testing.T, v *damage.Volume) error {
		extents, err := v.Map(2)
		if err != nil {
			return err
		}

		raw, err := v.ReadLBN(extents[0].StartLBN)
		if err != nil {
			return err
		}

		raw[40] ^= 0xFF

		return v.WriteLBN(extents[0].StartLBN, raw)
	}, []string{
		"%ANALDISK-W-CHKSCB, invalid storage control block, RVN 1",
	}},
	// A valid header with its bit clear: nothing (ANA2's C03.TXT).
	{"index bit cleared", func(t *testing.T, v *damage.Volume) error {
		return v.SetIndexBit(number(t, v, "[C]C03.TXT;1"), false)
	}, nil},
	{"index bit set over a free slot", func(t *testing.T, v *damage.Volume) error {
		return v.SetIndexBit(263, true)
	}, []string{
		"%ANALDISK-W-BADHEADER, file (263,0,1) \n\tinvalid file header\n-ANALDISK-I-IDLEHEADER_BUSY, idle file header marked \"busy\"\n\tno user action necessary",
	}},
	{"lost files", func(t *testing.T, v *damage.Volume) error {
		if err := v.RemoveEntry(damage.SampleSmall1); err != nil {
			return err
		}

		return v.RemoveEntry(damage.SampleDirB)
	}, []string{
		"%ANALDISK-W-LOSTHEADER, file (12,1,1) B.DIR;1\n\tnot found in a directory",
		"%ANALDISK-W-LOSTHEADER, file (15,1,1) SMALL.TXT;1\n\tnot found in a directory",
	}},
}

func TestFindings(t *testing.T) {
	t.Parallel()

	for _, test := range damageCases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			r := analyze(t, damaged(t, func(v *damage.Volume) error { return test.harm(t, v) }))

			// Every volume lacks QUOTA.SYS, so OPENQUOTA is always there:
			// after stage 1's findings, before the rest. Set it aside.
			var got []anldisk.Finding
			quota := false
			for _, f := range r.Findings {
				if f.Ident == "OPENQUOTA" {
					quota = true
					continue
				}
				got = append(got, f)
			}

			if !quota {
				t.Fatalf("no OPENQUOTA:\n%s", messages(r))
			}

			if len(got) != len(test.want) {
				t.Fatalf("%d findings, want %d:\n%s", len(got), len(test.want), messages(r))
			}

			for i, want := range test.want {
				if !strings.HasPrefix(got[i].Message(), want) {
					t.Errorf("finding %d:\n%s\nwant it to start\n%s", i, got[i].Message(), want)
				}
			}
		})
	}
}

// TestListing checks /LIST's layout against VMS 7.1's
// (testdata/vms88/vax/disk.lis): title, time, a blank line, then a line
// per header, the owner in column 111. The volume is the Phase 163
// probe's ANA0 as VMS listed it (judgedVolume), for the line of
// MANY.DAT's extension header.
func TestListing(t *testing.T) {
	t.Parallel()

	r := analyze(t, judgedVolume(t, 0))

	at, err := vmstime.ParseVMSTime("04-NOV-2026 14:07:24.81")
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(r.Listing("DISK.LIS", at), "\n")

	want := []string{
		"Listing of index file on DISK.LIS",
		" 4-NOV-2026 14:07:24.81",
		"",
		"(00000001,00001,001)  INDEXF.SYS;1" + strings.Repeat(" ", 76) + "[1,4]",
	}

	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d:\n%q\nwant\n%q", i+1, lines[i], w)
		}
	}

	if len(lines) != 3+len(r.Files)+1 {
		t.Errorf("%d lines for %d headers", len(lines), len(r.Files))
	}

	// MANY.DAT's extension header has no ident area, and VMS 7.1 showed
	// the bytes where its name would be, its retrieval pointers, the
	// multinational ones as they are (the Phase 163 probe, V0D, byte for
	// byte; the probe's ANA0 is this sample).
	wantExtension := "(00000064,00002,001)  .@\xd3..@\xd5..@\xd7..@\xd9..@\xdc." +
		strings.Repeat(" ", 68) + "[1,4]  extension 1"

	if !slices.Contains(lines[3:], wantExtension) {
		t.Errorf("MANY.DAT's extension header isn't listed as VMS listed it:\n%q", wantExtension)
	}
}

// TestBitsToSet: a valid header whose index file bitmap bit is clear is
// reported by nothing, as VMS 7.1 reported it (the probe's ANA2), but
// /REPAIR is to set its bit.
func TestBitsToSet(t *testing.T) {
	t.Parallel()

	var c03 uint32

	r := analyze(t, damaged(t, func(v *damage.Volume) error {
		c03 = number(t, v, "[C]C03.TXT;1")

		return v.SetIndexBit(c03, false)
	}))

	if !slices.Equal(r.BitsToSet, []uint32{c03}) {
		t.Errorf("BitsToSet is %v, want [%d]", r.BitsToSet, c03)
	}
}
