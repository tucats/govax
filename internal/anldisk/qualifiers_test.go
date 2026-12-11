package anldisk_test

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// TestHomeBlocks leaves a copy of the home block in a block no file has,
// as an earlier INITIALIZE might: /HOMEBLOCKS's scan ends the run with
// STARTHMSCAN and ENDHMSCAN, as VMS 7.1's did (the Phase 163 probe, V0C),
// and with /REPAIR erases the copy.
func TestHomeBlocks(t *testing.T) {
	t.Parallel()

	const homeLBN = 1 // where a volume's primary home block is

	old := uint32(0)

	path := damaged(t, func(v *damage.Volume) error {
		home, err := v.ReadLBN(homeLBN)
		if err != nil {
			return err
		}

		for lbn := uint32(500); ; lbn++ {
			allocated, err := v.Allocated(lbn)
			if err != nil {
				return err
			}

			if !allocated {
				old = lbn

				return v.WriteLBN(lbn, home)
			}
		}
	})

	now, _ := vmstime.ParseVMSTime("01-JAN-2090 00:00:00.00")

	c, err := diskimage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	scan, err := anldisk.Analyze(c, anldisk.Options{Now: now, HomeBlocks: true})
	_ = c.Close()

	if err != nil {
		t.Fatal(err)
	}

	got := messages(scan)
	want := "%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS\n-SYSTEM-W-NOSUCHFILE, no such file\n" +
		"%ANALDISK-I-STARTHMSCAN, starting home block scan RVN 1\n" +
		"%ANALDISK-I-ENDHMSCAN, home block scan completed RVN 1\n"

	if got != want {
		t.Errorf("scan:\n%s\nwant\n%s", got, want)
	}

	report, failed, err := rms.RepairContainer(path, anldisk.Options{Now: now, HomeBlocks: true})
	if err != nil || len(failed) > 0 {
		t.Fatalf("repair: %v %v", err, failed)
	}

	erased := 0
	for _, r := range report.Repairs {
		if r.Kind == anldisk.EraseHomeBlock {
			erased++

			if r.LBN != old {
				t.Errorf("erased LBN %d, want %d", r.LBN, old)
			}
		}
	}

	if erased != 1 {
		t.Errorf("%d home blocks erased, want 1", erased)
	}

	c, err = diskimage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer c.Close()

	b := make([]byte, ondisk.BlockSize)
	if err := c.ReadBlock(old, b); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(b, make([]byte, ondisk.BlockSize)) {
		t.Error("the old home block is still there")
	}

	if err := c.ReadBlock(homeLBN, b); err != nil || !isHome(b) {
		t.Error("the volume's own home block is gone")
	}
}

// isHome says b is a home block: its format field is ODS-2's.
func isHome(b []byte) bool {
	h, err := ondisk.DecodeHomeBlock(b)

	return err == nil && h.Format == ondisk.HomeBlockFormatID
}

// flakyDisk is a disk whose block lbn reads differently each time, as a
// failing drive's might.
type flakyDisk struct {
	anldisk.Disk
	lbn   uint32
	reads byte
}

func (d *flakyDisk) ReadBlock(lbn uint32, buf []byte) error {
	if err := d.Disk.ReadBlock(lbn, buf); err != nil {
		return err
	}

	if lbn == d.lbn {
		d.reads++
		buf[0] ^= d.reads
	}

	return nil
}

// TestReadCheck has a file's block read differently twice: /READ_CHECK
// reports it, and a scan without it doesn't look.
func TestReadCheck(t *testing.T) {
	t.Parallel()

	var notes uint32

	path := damaged(t, func(v *damage.Volume) error {
		notes = number(t, v, damage.SampleNotes)

		return nil
	})

	c, err := diskimage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer c.Close()

	v, err := damage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	extents, err := v.Map(notes)
	_ = v.Close()

	if err != nil || len(extents) == 0 {
		t.Fatalf("NOTES.TXT's map: %v", err)
	}

	now, _ := vmstime.ParseVMSTime("01-JAN-2090 00:00:00.00")
	disk := &flakyDisk{Disk: c, lbn: extents[0].StartLBN}

	for _, check := range []bool{false, true} {
		r, err := anldisk.Analyze(disk, anldisk.Options{Now: now, ReadCheck: check})
		if err != nil {
			t.Fatal(err)
		}

		found := false
		for _, f := range r.Findings {
			if f.Ident == "READCHECK" {
				found = true

				if f.File != notes {
					t.Errorf("READCHECK names file %d, want %d", f.File, notes)
				}
			}
		}

		if found != check {
			t.Errorf("/READ_CHECK %v: READCHECK reported %v\n%s", check, found, messages(r))
		}
	}
}
