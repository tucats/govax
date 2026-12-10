package damage

import (
	"fmt"

	"github.com/tucats/govax/internal/rms"
)

// SampleBlocks is the size of a sample volume: an RX33's, small enough to
// copy about freely and to attach to the simh VAX.
const SampleBlocks = 2400

// The sample volume's files (BuildSample), for the tests and the probe to
// damage by name.
const (
	SampleSmall1 = "[A]SMALL.TXT;1"
	SampleSmall2 = "[A]SMALL.TXT;2"
	SampleNotes  = "[A]NOTES.TXT;1"
	SampleMany   = "[A]MANY.DAT;1" // a file in many extents, with an extension header
	SampleDeep   = "[A.B]DEEP.TXT;1"
	SampleDirB   = "[A]B.DIR;1"
	SampleDirC   = "[000000]C.DIR;1" // a directory of two blocks
	SampleDirD   = "[000000]D.DIR;1"
	SampleOne    = "[D]ONE.TXT;1"
	SampleTwo    = "[D]TWO.TXT;1"
)

// SampleCount is how many files [C] holds, C01.TXT to C40.TXT: enough
// for its directory to need two blocks.
const SampleCount = 40

// BuildSample makes a container at path holding a small ODS-2 volume,
// labeled label, made by govax's RMS as any govax volume is, with the
// files the Sample names say: [A] with two versions of SMALL.TXT, NOTES.TXT,
// and MANY.DAT, written into a fragmented volume so that its map needs an
// extension header; [A.B] with DEEP.TXT; [C] with SampleCount files; [D]
// with ONE.TXT and TWO.TXT. The volume is dismounted when it returns.
func BuildSample(path, label string) error {
	if err := rms.InitializeContainer(path, SampleBlocks, label, 1, "RX33"); err != nil {
		return err
	}

	mounts := rms.NewMountTable()
	if err := mounts.Mount("DUA0", path, true); err != nil {
		return err
	}

	err := fillSample(rms.NewSession(mounts), mounts)
	if dErr := mounts.Dismount("DUA0"); dErr != nil && err == nil {
		err = dErr
	}

	return err
}

// lines is n short text records, each naming its file and its number.
func lines(name string, n int) [][]byte {
	out := make([][]byte, n)
	for i := range out {
		out[i] = fmt.Appendf(nil, "%s line %d", name, i+1)
	}

	return out
}

// fillSample makes the sample's directories and files.
func fillSample(s *rms.Session, mounts *rms.MountTable) error {
	if err := s.SetDefault("DUA0:[000000]"); err != nil {
		return err
	}

	for _, dir := range []string{"DUA0:[A.B]", "DUA0:[C]", "DUA0:[D]"} {
		if _, err := s.CreateDirectory(dir, rms.CreateDirectoryOptions{}); err != nil {
			return fmt.Errorf("damage: creating %s: %w", dir, err)
		}
	}

	create := func(spec string, records [][]byte) error {
		_, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA0:" + spec}, rms.TextRecords, records)
		if err != nil {
			return fmt.Errorf("damage: creating %s: %w", spec, err)
		}

		return nil
	}

	for _, f := range []struct {
		spec string
		n    int
	}{
		{"[A]SMALL.TXT", 3}, {"[A]SMALL.TXT", 4}, {"[A]NOTES.TXT", 10},
		{"[A.B]DEEP.TXT", 5}, {"[D]ONE.TXT", 2}, {"[D]TWO.TXT", 2},
	} {
		if err := create(f.spec, lines(f.spec, f.n)); err != nil {
			return err
		}
	}

	for i := 1; i <= SampleCount; i++ {
		spec := fmt.Sprintf("[C]C%02d.TXT", i)
		if err := create(spec, lines(spec, 1)); err != nil {
			return err
		}
	}

	return fragmentedFile(s, mounts, create)
}

// fragmentedFile writes MANY.DAT into holes: two hundred one-block
// files are made, then a filler taking every block left, then every other
// one-block file is deleted, so that the only free space is a hundred
// holes of one block. MANY.DAT, of about ninety blocks, is then many
// extents, more than one header's map area holds. The filler and the
// other files are deleted last.
func fragmentedFile(s *rms.Session, mounts *rms.MountTable, create func(string, [][]byte) error) error {
	const holes = 200

	if _, err := s.CreateDirectory("DUA0:[HOLES]", rms.CreateDirectoryOptions{}); err != nil {
		return err
	}

	for i := range holes {
		if err := create(fmt.Sprintf("[HOLES]H%03d.TMP", i), lines("H", 1)); err != nil {
			return err
		}
	}

	stats, _, err := mounts.VolumeStats("DUA0")
	if err != nil {
		return err
	}

	// A few blocks are left for the headers and directory blocks the
	// steps below may need.
	filler := rms.FileLocation{Name: "DUA0:[HOLES]FILLER.TMP"}
	if _, err := s.CreateRecordFileAllocated(filler, rms.TextRecords, lines("F", 1), stats.FreeBlocks-4); err != nil {
		return fmt.Errorf("damage: creating the filler: %w", err)
	}

	for i := 0; i < holes; i += 2 {
		if _, err := s.Delete(fmt.Sprintf("DUA0:[HOLES]H%03d.TMP;*", i)); err != nil {
			return err
		}
	}

	// Records of 500 bytes are about a block each.
	big := make([][]byte, 90)
	for i := range big {
		big[i] = make([]byte, 500)
		copy(big[i], fmt.Sprintf("MANY.DAT record %d", i+1))
	}

	if err := create("[A]MANY.DAT", big); err != nil {
		return err
	}

	if _, err := s.Delete("DUA0:[HOLES]*.*;*"); err != nil {
		return err
	}

	_, err = s.Delete("DUA0:[000000]HOLES.DIR;1")

	return err
}
