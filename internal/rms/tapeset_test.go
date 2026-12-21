package rms

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

// copyReel copies VMS 7.1's reel name (testdata/rms200b/vax) into dir,
// for a test to load without touching the original.
func copyReel(t *testing.T, dir, name string) string {
	t.Helper()

	data, err := os.ReadFile("../../testdata/rms200b/vax/" + name)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// mountBigDatSet mounts VMS's set1 and set2 (copies) as the set
// RMS201,RMS202, RMS201 loaded in MUA0:, giving the paths of the reels.
func mountBigDatSet(t *testing.T) (mt *MountTable, set1, set2 string) {
	t.Helper()

	dir := t.TempDir()
	mt = NewMountTable()

	t.Cleanup(func() { _ = mt.DetachAll() })

	set1, set2 = copyReel(t, dir, "set1.tap"), copyReel(t, dir, "set2.tap")
	mountSet(t, mt, set1, "RMS201", "RMS202")

	return mt, set1, set2
}

// openBigDat mounts VMS's set1 and set2 (copies) as RMS201 and RMS202
// and opens BIG.DAT for reading, giving the file, its stream, and an
// operator that loads RMS202 for the one request, counting requests.
func openBigDat(t *testing.T) (*TapeFile, *TapeStream, func(*TapeVolumeNeeded) error, *int) {
	t.Helper()

	mt, _, set2 := mountBigDatSet(t)

	info, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "BIG.DAT;0", Rewind: true})
	if err != nil {
		t.Fatal(err)
	}

	f, err := mt.TapeACPAccess("MUA0:", info, TapeAccess{})
	if err != nil {
		t.Fatal(err)
	}

	s, err := f.Stream()
	if err != nil {
		t.Fatal(err)
	}

	asked := new(int)

	answer := func(need *TapeVolumeNeeded) error {
		*asked++

		if need.Request != TapeMountVolume || need.Relative != 2 || need.Label != "RMS202" {
			t.Errorf("request %d: %+v", *asked, need)
		}

		return operator(t, mt, set2, TapeVolumeAnswer{})
	}

	return f, s, answer, asked
}

// getAcross is the stream's next record, each request for a volume
// answered.
func getAcross(t *testing.T, s *TapeStream, answer func(*TapeVolumeNeeded) error) ([]byte, error) {
	t.Helper()

	for range 3 {
		rec, err := s.Get()

		need := AsTapeVolumeNeeded(err)
		if need == nil {
			return rec, err
		}

		if err := answer(need); err != nil {
			t.Fatalf("the answer: %v", err)
		}
	}

	t.Fatal("still waiting for a volume")

	return nil, nil
}

// TestTapeVolumeSetReadsAcross: rms200b's R01. BIG.DAT read from VMS's
// RMS201 gives its 487 records there, then, at the EOV labels, asks for
// RMS202 (MOUNT relative volume 2), where the other 113 follow; then
// the end of the file.
func TestTapeVolumeSetReadsAcross(t *testing.T) {
	t.Parallel()

	_, s, answer, asked := openBigDat(t)

	for i := range 600 {
		rec, err := getAcross(t, s, answer)
		if err != nil {
			t.Fatalf("record %d: %v", i+1, err)
		}

		if want := lettersRecord(2000, 8, i); !bytes.Equal(rec, want) {
			t.Fatalf("record %d is %.20q..., want %.20q...", i+1, rec, want)
		}
	}

	if _, err := getAcross(t, s, answer); !errors.Is(err, ErrACPEndOfFile) {
		t.Errorf("after the last record: %v", err)
	}

	if *asked != 1 {
		t.Errorf("%d requests, want 1", *asked)
	}
}

// TestTapeVolumeSetNextVolume: rms200b's N01. After BIG.DAT's first
// record, $NXTVOL asks for RMS202 and, once it is there, succeeds; the
// next record is RMS202's first, record 487 as the probe counts them
// from 0 (RMS201 holds 0 to 486, a record a block).
func TestTapeVolumeSetNextVolume(t *testing.T) {
	t.Parallel()

	f, s, answer, asked := openBigDat(t)

	if _, err := getAcross(t, s, answer); err != nil {
		t.Fatal(err)
	}

	err := f.NextVolume()
	if need := AsTapeVolumeNeeded(err); need == nil {
		t.Fatalf("$NXTVOL: %v, want a request", err)
	} else if err := answer(need); err != nil {
		t.Fatal(err)
	}

	if err := f.NextVolume(); err != nil {
		t.Fatalf("$NXTVOL again: %v", err)
	}

	s.Reset()

	rec, err := getAcross(t, s, answer)
	if err != nil {
		t.Fatal(err)
	}

	if want := lettersRecord(2000, 8, 487); !bytes.Equal(rec, want) {
		t.Errorf("after $NXTVOL: %.20q..., want record 487's %.20q...", rec, want)
	}

	if *asked != 1 {
		t.Errorf("%d requests, want 1", *asked)
	}
}

// tapeFilesAcross is s.TapeFiles of spec, each request for a volume
// answered by loading the reel reels names for its label (with the
// label as the reply's text), the requests returned.
func tapeFilesAcross(t *testing.T, s *Session, spec string, reels map[string]string) ([]TapeEntry, []TapeVolumeNeeded) {
	t.Helper()

	n, ok := s.TapeNameOf(spec)
	if !ok {
		t.Fatalf("%s isn't on a tape", spec)
	}

	var asked []TapeVolumeNeeded

	for range 5 {
		files, err := s.TapeFiles(n)

		need := AsTapeVolumeNeeded(err)
		if need == nil {
			if err != nil {
				t.Fatalf("%s: %v", spec, err)
			}

			return files, asked
		}

		asked = append(asked, *need)

		if err := operator(t, s.Mounts, reels[need.Label], TapeVolumeAnswer{Label: need.Label}); err != nil {
			t.Fatalf("%s: the answer: %v", spec, err)
		}
	}

	t.Fatalf("%s: still waiting for a volume", spec)

	return nil, nil
}

// requestsOf are needs as "VERB n LABEL" strings.
func requestsOf(needs []TapeVolumeNeeded) []string {
	var list []string
	for _, n := range needs {
		list = append(list, fmt.Sprintf("%s %d %s", n.Request.Verb(), n.Relative, n.Label))
	}

	return list
}

// TestTapeVolumeSetListing: rms200b's D01. A listing of every file from
// RMS201 asks for RMS202 (MOUNT) and gives BIG.DAT, (1,1,1), its blocks
// its two sections' (487 + 113), and SMALL.DAT, (2,1,2), at its place on
// RMS202. A second listing starts from the set's start again: REMOUNT
// RMS201, then MOUNT RMS202 again, the same files.
func TestTapeVolumeSetListing(t *testing.T) {
	t.Parallel()

	mt, set1, set2 := mountBigDatSet(t)
	s := &Session{Mounts: mt}
	reels := map[string]string{"RMS201": set1, "RMS202": set2}

	want := []string{"BIG.DAT;1 (1,1,1) 1:1 600", "SMALL.DAT;1 (2,1,2) 2:2 1"}

	list := func(files []TapeEntry) []string {
		var got []string
		for _, e := range files {
			got = append(got, fmt.Sprintf("%s (%d,%d,%d) %d:%d %d", e.Spec, e.ID.Num, e.ID.Seq, e.ID.Rvn, e.Relative, e.Index, e.Blocks))
		}

		return got
	}

	files, asked := tapeFilesAcross(t, s, "MUA0:*.*;*", reels)
	if got := list(files); !slices.Equal(got, want) {
		t.Errorf("the first listing: %q, want %q", got, want)
	}

	if got := requestsOf(asked); !slices.Equal(got, []string{"MOUNT 2 RMS202"}) {
		t.Errorf("the first listing's requests: %q", got)
	}

	files, asked = tapeFilesAcross(t, s, "MUA0:*.*;*", reels)
	if got := list(files); !slices.Equal(got, want) {
		t.Errorf("the second listing: %q, want %q", got, want)
	}

	if got := requestsOf(asked); !slices.Equal(got, []string{"REMOUNT 1 RMS201", "MOUNT 2 RMS202"}) {
		t.Errorf("the second listing's requests: %q", got)
	}
}

// TestTapeVolumeSetLookups: rms200b's R01 and C01. BIG.DAT, looked up
// from the set's start, is found on RMS201 with no request; read across
// to RMS202 and closed, SMALL.DAT is found after it there, again with
// no request. Looking BIG.DAT up then goes back: REMOUNT RMS201
// (unconfirmed: what VMS asks for to open a file before the volume
// loaded).
func TestTapeVolumeSetLookups(t *testing.T) {
	t.Parallel()

	mt, set1, set2 := mountBigDatSet(t)
	s := &Session{Mounts: mt}
	reels := map[string]string{"RMS201": set1, "RMS202": set2}

	files, asked := tapeFilesAcross(t, s, "MUA0:BIG.DAT", reels)
	if len(files) != 1 || files[0].Relative != 1 || files[0].Index != 1 || len(asked) != 0 {
		t.Fatalf("BIG.DAT: %+v, requests %q", files, requestsOf(asked))
	}

	f, err := mt.TapeACPAccess("MUA0:", files[0].TapeFileInfo, TapeAccess{})
	if err != nil {
		t.Fatal(err)
	}

	st, err := f.Stream()
	if err != nil {
		t.Fatal(err)
	}

	answer := func(need *TapeVolumeNeeded) error {
		return operator(t, mt, reels[need.Label], TapeVolumeAnswer{})
	}

	records := 0

	for {
		_, err := getAcross(t, st, answer)
		if errors.Is(err, ErrACPEndOfFile) {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		records++
	}

	if err := f.Deaccess(); err != nil {
		t.Fatal(err)
	}

	if records != 600 {
		t.Errorf("BIG.DAT: %d records, want 600", records)
	}

	files, asked = tapeFilesAcross(t, s, "MUA0:SMALL.DAT", reels)
	if len(files) != 1 || files[0].ID != (FileID{Num: 2, Seq: 1, Rvn: 2}) || len(asked) != 0 {
		t.Fatalf("SMALL.DAT: %+v, requests %q", files, requestsOf(asked))
	}

	if records, err := s.ReadTapeFile("MUA0", files[0]); err != nil || len(records) != 1 || string(records[0]) != "SMALL.DAT - after BIG.DAT" {
		t.Errorf("SMALL.DAT: %q %v", records, err)
	}

	files, asked = tapeFilesAcross(t, s, "MUA0:BIG.DAT", reels)
	if len(files) != 1 || files[0].Relative != 1 {
		t.Errorf("BIG.DAT again: %+v", files)
	}

	if got := requestsOf(asked); !slices.Equal(got, []string{"REMOUNT 1 RMS201"}) {
		t.Errorf("BIG.DAT again: requests %q", got)
	}
}
