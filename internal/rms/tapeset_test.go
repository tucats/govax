package rms

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
)

// Tape volume sets (tapeset.go), held to VMS 7.1's reels
// (testdata/rms200b).

// rms200bDay is the day VMS 7.1 wrote rms200b's reels, 21-DEC-2026.
var rms200bDay = ansilabel.Date{Year: 2026, Day: 355}

// rms200bCapacity is the capacity each reel of rms200b was loaded with
// (TAPE_LOAD's CAPACITY 1, simh's CAPACITY=1: a million bytes).
const rms200bCapacity = 1_000_000

// lettersRecord is RMS200's PUTN record i of size bytes from seed: byte
// j the letter seed+i+j (mod 26).
func lettersRecord(size, seed, i int) []byte {
	rec := make([]byte, size)
	for j := range rec {
		rec[j] = byte('A' + (seed+i+j)%26)
	}

	return rec
}

// setReel is a blank reel initialized as label on rms200b's day, through
// drive (which it leaves empty), at path in dir.
func setReel(t *testing.T, mt *MountTable, drive, dir, name, label string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if label == "" {
		return path
	}

	if _, err := mt.Attach(drive, AttachOptions{Path: path, Tape: true, Capacity: rms200bCapacity}); err != nil {
		t.Fatal(err)
	}

	if err := mt.InitializeTape(drive, TapeInitOptions{Label: label, Today: rms200bDay}); err != nil {
		t.Fatal(err)
	}

	if err := mt.Detach(drive); err != nil {
		t.Fatal(err)
	}

	return path
}

// mountSet loads path in MUA0: and mounts it as the first volume of the
// set labels, as rms200b's jobs mounted theirs.
func mountSet(t *testing.T, mt *MountTable, path string, labels ...string) {
	t.Helper()

	if _, err := mt.Attach("MUA0:", AttachOptions{Path: path, Tape: true, Capacity: rms200bCapacity}); err != nil {
		t.Fatal(err)
	}

	read, err := mt.ReadTapeLabels("MUA0:")
	if err != nil || !read.Labeled() {
		t.Fatalf("labels: %+v %v", read, err)
	}

	m := TapeMount{
		Volume: *read.Volume, Writable: true, Owner: Ownership{Kind: MountSystem}, BlockSize: 2048,
		Labels: labels, Relative: 1, SetID: read.Volume.ID,
	}

	if err := mt.MountTapeLabeled("MUA0:", m); err != nil {
		t.Fatal(err)
	}
}

// operator answers need: the reel at path loaded in MUA0: (the drive
// left empty by the ACP's unload) and the answer given to the ACP.
func operator(t *testing.T, mt *MountTable, path string, a TapeVolumeAnswer) error {
	t.Helper()

	if _, loaded := mt.Tape("MUA0:"); loaded {
		t.Fatal("the ACP left the reel in the drive")
	}

	if _, err := mt.Attach("MUA0:", AttachOptions{Path: path, Tape: true, Capacity: rms200bCapacity}); err != nil {
		t.Fatal(err)
	}

	return mt.TapeNextVolume("MUA0:", a)
}

// writeBigDat writes rms200b's BIG.DAT, 600 records of 2000 bytes from
// seed, through the ACP and a stream as a program's $CREATE and $PUTs
// do, answering the request for the next volume with answer; then, with
// small, SMALL.DAT, a record, after it.
func writeBigDat(t *testing.T, mt *MountTable, seed int, small bool, answer func(*TapeVolumeNeeded) error) {
	t.Helper()

	create := func(name string) (*TapeFile, *TapeStream) {
		c := TapeCreate{
			Name: name, Attributes: &ACPAttributes{RecordAttributes: tapeFAT(2, 2, 0, 0)},
			RecordAttributes: true, Expiration: true, Today: rms200bDay, BlockSize: 2048, PrintControlKept: true,
		}

		f, _, err := mt.TapeACPCreate("MUA0:", c, true)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}

		s, err := f.Stream()
		if err != nil {
			t.Fatal(err)
		}

		return f, s
	}

	// retry calls op until it needs no volume, answering each need.
	retry := func(what string, op func() error) {
		for range 5 {
			err := op()

			need := AsTapeVolumeNeeded(err)
			if need == nil {
				if err != nil {
					t.Fatalf("%s: %v", what, err)
				}

				return
			}

			if err := answer(need); err != nil && AsTapeVolumeNeeded(err) == nil {
				t.Fatalf("%s: the answer: %v", what, err)
			}
		}

		t.Fatalf("%s: still waiting for a volume", what)
	}

	f, s := create("BIG.DAT;0")

	for i := range 600 {
		rec := lettersRecord(2000, seed, i)
		retry("put", func() error { return s.Put(rec) })
	}

	retry("flush", s.Flush)
	retry("close", f.Deaccess)

	if !small {
		return
	}

	f, s = create("SMALL.DAT;0")
	retry("put", func() error { return s.Put([]byte("SMALL.DAT - after BIG.DAT")) })
	retry("flush", s.Flush)
	retry("close", f.Deaccess)
}

// sameReel compares the reel at path with VMS 7.1's at want.
func sameReel(t *testing.T, path, want string) {
	t.Helper()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	vms, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, vms) {
		gotRecords, vmsRecords := reelRecords(t, path), reelRecords(t, want)
		for i := range min(len(gotRecords), len(vmsRecords)) {
			if !bytes.Equal(gotRecords[i], vmsRecords[i]) {
				t.Errorf("%s: record %d is %q, VMS's %q", filepath.Base(path), i, gotRecords[i], vmsRecords[i])

				return
			}
		}

		t.Errorf("%s: %d records (%d bytes), VMS's %d (%d bytes)", filepath.Base(path), len(gotRecords), len(got), len(vmsRecords), len(vms))
	}
}

// TestTapeVolumeSetWritesAsVMS: rms200b's W01 again. BIG.DAT written
// on RMS201 reaches the end of the tape after 487 blocks; the volume is
// ended (EOV labels, the reel unloaded) and RMS202 asked for, a MOUNT;
// loaded and answered, the file goes on there, section 2, with SMALL.DAT
// after it. Both reels are VMS 7.1's byte for byte.
func TestTapeVolumeSetWritesAsVMS(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	mt := NewMountTable()

	t.Cleanup(func() { _ = mt.DetachAll() })

	set1 := setReel(t, mt, "MUA1:", dir, "set1.tap", "RMS201")
	set2 := setReel(t, mt, "MUA1:", dir, "set2.tap", "RMS202")
	mountSet(t, mt, set1, "RMS201", "RMS202")

	asked := 0

	writeBigDat(t, mt, 8, true, func(need *TapeVolumeNeeded) error {
		asked++

		if need.Request != TapeMountVolume || need.Relative != 2 || need.Label != "RMS202" || need.Trouble != TapeTroubleNone {
			t.Errorf("request %d: %+v", asked, need)
		}

		return operator(t, mt, set2, TapeVolumeAnswer{})
	})

	if asked != 1 {
		t.Errorf("%d requests, want 1", asked)
	}

	if m, _ := mt.TapeMounted("MUA0:"); m.Relative != 2 || m.Volume.ID != "RMS202" {
		t.Errorf("the mount after: volume %d, %s", m.Relative, m.Volume.ID)
	}

	sameReel(t, set1, "../../testdata/rms200b/vax/set1.tap")
	sameReel(t, set2, "../../testdata/rms200b/vax/set2.tap")
}

// TestTapeVolumeSetNewVolumes: rms200b's X01 to X03, a wrong reel
// loaded for the next volume, then each of the operator's answers to
// MOUNT NEW. The wrong reel (RMS399) is refused unchanged, the request
// MOUNT NEW; RMS302 then taken by its label; RMS599, a scratch volume,
// initialized as RMS502 (REPLY/INITIALIZE_TAPE); a blank reel, refused
// as blank, then initialized as RMS602 (REPLY/BLANK_TAPE). Each second
// volume is VMS 7.1's byte for byte, and RMS399 is as it was.
func TestTapeVolumeSetNewVolumes(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name, first, second string
		seed                int
		vmsFirst, vmsSecond string
		wrong               string // the reel loaded first, its label ("" blank)
		trouble             TapeVolumeTrouble
		answer              TapeVolumeAnswer
		reloadWrong         bool
	}{
		{"X01", "RMS301", "RMS302", 9, "set3.tap", "set4.tap", "RMS399", TapeTroubleWrongVolume, TapeVolumeAnswer{Label: "RMS302"}, false},
		{"X02", "RMS501", "RMS502", 10, "set5.tap", "scratch.tap", "RMS599", TapeTroubleWrongVolume, TapeVolumeAnswer{Label: "RMS502", Initialize: true}, true},
		{"X03", "RMS601", "RMS602", 11, "set6.tap", "blank.tap", "", TapeTroubleBlank, TapeVolumeAnswer{Label: "RMS602", Blank: true}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			mt := NewMountTable()

			t.Cleanup(func() { _ = mt.DetachAll() })

			first := setReel(t, mt, "MUA1:", dir, "first.tap", c.first)
			wrong := setReel(t, mt, "MUA1:", dir, "wrong.tap", c.wrong)
			second := setReel(t, mt, "MUA1:", dir, "second.tap", c.second)
			mountSet(t, mt, first, c.first, c.second)

			before, _ := os.ReadFile(wrong)
			asked := 0

			writeBigDat(t, mt, c.seed, false, func(need *TapeVolumeNeeded) error {
				asked++

				switch asked {
				case 1:
					if need.Request != TapeMountVolume || need.Label != c.second {
						t.Errorf("request 1: %+v", need)
					}

					err := operator(t, mt, wrong, TapeVolumeAnswer{Label: "rms200b wrong"})

					again := AsTapeVolumeNeeded(err)
					if again == nil || again.Request != TapeMountNewVolume || again.Trouble != c.trouble || again.Label != c.second {
						t.Errorf("the wrong reel: %+v %v", again, err)
					}

					return err
				case 2:
					if c.reloadWrong {
						return operator(t, mt, wrong, c.answer)
					}

					return operator(t, mt, second, c.answer)
				}

				t.Errorf("request %d: %+v", asked, need)

				return nil
			})

			if asked != 2 {
				t.Errorf("%d requests, want 2", asked)
			}

			reel := second
			if c.reloadWrong {
				reel = wrong
			} else if after, _ := os.ReadFile(wrong); !bytes.Equal(before, after) {
				t.Errorf("the wrong reel was changed")
			}

			sameReel(t, first, "../../testdata/rms200b/vax/"+c.vmsFirst)
			sameReel(t, reel, "../../testdata/rms200b/vax/"+c.vmsSecond)
		})
	}
}
