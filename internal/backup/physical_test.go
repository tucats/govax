package backup

import (
	"bytes"
	"testing"
)

// physicalSet is VMS 7.1's physical save set PHYS.BCK (testdata/inc202's
// phys.tap, 8192-byte blocks), its blocks and as read.
func physicalSet(t *testing.T) ([]byte, *SaveSet) {
	t.Helper()

	data := reelBlocks(t, "../../testdata/inc202/vax/phys.tap", 8192)

	set, err := Read(bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}

	return data, set
}

// TestPhysicalAsVMS reads VMS 7.1's physical save of an RX33: its volume
// record gives the disk's geometry, media ID, device name, and label,
// and its logical block records every block of the disk, 0 to 2399.
func TestPhysicalAsVMS(t *testing.T) {
	t.Parallel()

	_, set := physicalSet(t)

	p := set.Physical
	if p == nil {
		t.Fatal("no physical volume record")
	}

	if p.Sectors != 15 || p.Tracks != 2 || p.Cylinders != 80 || p.TotalBlocks != 2400 ||
		p.MediaID != 0x25658021 || p.SerialNumber != 0 || p.Device != ":" || p.Label != "INC202      " {
		t.Errorf("the physical volume record: %+v", *p)
	}

	if name := MediaName(p.MediaID); name != "RX33" {
		t.Errorf("the media ID names %q", name)
	}

	if n := set.PhysicalBlocks(); n != 2400 {
		t.Errorf("the records hold %d blocks", n)
	}

	if len(set.Files) != 0 || len(set.Volumes) != 0 {
		t.Errorf("%d files, %d volume summaries", len(set.Files), len(set.Volumes))
	}

	// LBN 1 is the home block: its volume name at offset 0x1D8.
	home := set.LBNs[0].Data[LBNSize : 2*LBNSize]
	if got := string(home[0x1D8 : 0x1D8+12]); got != "INC202      " {
		t.Errorf("the home block's label %q", got)
	}
}

// TestPhysicalWriterAsVMS writes a physical save set again from what was
// read of VMS's: the summary, the volume record, and the disk's blocks
// in one run. Every block, the redundancy blocks too, must be VMS's,
// byte for byte: the records packed as VMS packed them, 14 blocks of the
// disk in the first save set block and 15 in each after.
func TestPhysicalWriterAsVMS(t *testing.T) {
	t.Parallel()

	data, set := physicalSet(t)

	var disk []byte
	for _, r := range set.LBNs {
		disk = append(disk, r.Data...)
	}

	var out bytes.Buffer

	w, err := NewWriter(&out, set.Summary, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.AddPhysicalVolume(*set.Physical); err != nil {
		t.Fatal(err)
	}

	if err := w.AddBlocks(0, disk); err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	got := out.Bytes()
	if len(got) != len(data) {
		t.Fatalf("%d blocks written, VMS wrote %d", len(got)/8192, len(data)/8192)
	}

	for i := 0; i < len(data); i += 8192 {
		if !bytes.Equal(got[i:i+8192], data[i:i+8192]) {
			for j := i; j < i+8192; j++ {
				if got[j] != data[j] {
					t.Fatalf("block %d differs from offset %d: % x, VMS's % x", i/8192+1, j-i, got[j:min(j+16, i+8192)], data[j:min(j+16, i+8192)])
				}
			}
		}
	}
}
