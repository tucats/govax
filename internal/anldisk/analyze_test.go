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
func TestFindings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		harm func(t *testing.T, v *damage.Volume) error
		want []string // each finding's message, its first line enough
	}{
		{"checksum", func(t *testing.T, v *damage.Volume) error {
			return v.BadChecksum(number(t, v, damage.SampleNotes))
		}, []string{
			"%ANALDISK-W-BADHEADER, file (17,1,1) [A]NOTES.TXT;1\n\tinvalid file header\n-ANALDISK-I-INVHEADER_BUSY,",
			"%ANALDISK-W-ALLOCCLR, blocks incorrectly marked allocated\n\tLBN 124 to 124, RVN 1",
			"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry [A]NOTES.TXT;1",
		}},
		{"map before ident", func(t *testing.T, v *damage.Volume) error {
			return v.SetAreaOffsets(number(t, v, "[C]C01.TXT;1"), 40, 30, 255, 255)
		}, []string{
			"%ANALDISK-W-BADHEADER, file (21,1,1) [C]C01.TXT;1\n\tinvalid file header\n-ANALDISK-I-BAD_MPOFFSET, MPOFFSET field is bad\n-ANALDISK-I-INVHEADER_BUSY",
			"%ANALDISK-W-ALLOCCLR",
			"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry [C]C01.TXT;1",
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
			"%ANALDISK-I-BADHIGHWATER, file (26,1,1) [C]C06.TXT;1\n\tinconsistent highwater mark and EFBLK",
			"%ANALDISK-W-BADHIBLK, file (27,1,1) [C]C07.TXT;1\n\tinconsistent HIBLK and map area",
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
			"%ANALDISK-W-DELHEADER, file (28,1,1) [C]C08.TXT;1\n\tmarked for delete",
			"%ANALDISK-W-LOCKHEADER, file (29,1,1) [C]C09.TXT;1\n\tdeaccess locked",
			"%ANALDISK-W-DIRNAME, directory file [C]C10.TXT;1 is not named '.DIR;1'",
		}},
		{"extension sequence", func(t *testing.T, v *damage.Volume) error {
			h, _, err := v.Header(number(t, v, damage.SampleMany))
			if err != nil {
				return err
			}

			return v.SetSegment(h.ExtensionFid.Number(), 5)
		}, []string{
			"%ANALDISK-W-INVEXTHDR, file (62,2,1) [A]MANY.DAT;1\n\tinvalid extension file header sequence",
			"%ANALDISK-W-BADHIBLK, file (62,2,1) [A]MANY.DAT;1",
			"%ANALDISK-W-BADEFBLK, file (62,2,1) [A]MANY.DAT;1",
			"%ANALDISK-W-LOSTEXTHDR, file (64,2,1) \n\tlost extension file header",
			// The extension header's blocks, between the holes' files.
			"%ANALDISK-W-ALLOCEXT, blocks allocated to lost extension file header\n\tLBN 467 to 467, RVN 1",
			"%ANALDISK-W-ALLOCEXT", "%ANALDISK-W-ALLOCEXT", "%ANALDISK-W-ALLOCEXT, blocks allocated to lost extension file header\n\tLBN 473 to 474",
			"%ANALDISK-W-ALLOCEXT", "%ANALDISK-W-ALLOCEXT", "%ANALDISK-W-ALLOCEXT", "%ANALDISK-W-ALLOCEXT",
		}},
		{"extension link", func(t *testing.T, v *damage.Volume) error {
			return v.SetExtension(number(t, v, damage.SampleDeep), ondisk.Fid{Num: 590, Seq: 1})
		}, []string{
			"%ANALDISK-W-INVEXTFID, file (18,1,1) [A.B]DEEP.TXT;1\n\tinvalid extension file header forward link",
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
		}},
		{"multiply allocated", func(t *testing.T, v *damage.Volume) error {
			target, err := v.Map(number(t, v, "[C]C02.TXT;1"))
			if err != nil {
				return err
			}

			return v.MoveExtent(number(t, v, "[C]C01.TXT;1"), target[0].StartLBN)
		}, []string{
			"%ANALDISK-W-ALLOCCLR, blocks incorrectly marked allocated\n\tLBN 128 to 128, RVN 1",
			"%ANALDISK-W-MULTALLOC, file (21,1,1) [C]C01.TXT;1\n\tmultiply allocated blocks VBN 1 to 1 LBN 129 to 129, RVN 1",
			"%ANALDISK-W-MULTALLOC, file (22,1,1) [C]C02.TXT;1\n\tmultiply allocated blocks VBN 1 to 1 LBN 129 to 129, RVN 1",
		}},
		{"delete cut short", func(t *testing.T, v *damage.Volume) error {
			return v.FreeHeader(number(t, v, damage.SampleOne))
		}, []string{
			"%ANALDISK-W-BADHEADER, file (19,1,1) [D]ONE.TXT;1\n\tinvalid file header\n-ANALDISK-I-HEADER_DEL, deleted file header\n-ANALDISK-I-DELHEADER_BUSY",
			"%ANALDISK-W-ALLOCCLR",
			"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry [D]ONE.TXT;1",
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
			"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry [C]C05.TXT;1",
			"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry [C]C06.TXT;1",
			"%ANALDISK-W-BACKLINK, incorrect directory back link [C]C07.TXT;1",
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
		{"index bit cleared", func(t *testing.T, v *damage.Volume) error {
			return v.SetIndexBit(number(t, v, "[C]C03.TXT;1"), false)
		}, []string{
			"%ANALDISK-W-ALLOCCLR",
			"%ANALDISK-W-BADDIRENT, invalid file identification in directory entry [C]C03.TXT;1",
		}},
		{"index bit set over a free slot", func(t *testing.T, v *damage.Volume) error {
			return v.SetIndexBit(263, true)
		}, []string{
			"%ANALDISK-W-BADHEADER, file (263,",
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

	for _, test := range tests {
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
// per header, the owner in column 111.
func TestListing(t *testing.T) {
	t.Parallel()

	r := analyze(t, damaged(t, func(*damage.Volume) error { return nil }))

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
