// Command gen makes the Phase 163 probe's volumes (testdata/ana163/README.md):
// five RX33 containers, each internal/anldisk/damage's sample volume, the
// first left whole and the others damaged, one kind of damage to a volume,
// for VMS's ANALYZE/DISK_STRUCTURE to judge. From the repository root:
//
//	go run ./testdata/ana163/gen
//
// It writes testdata/disks/ana163-N.dsk (N 0 to 4) and a copy of each,
// ana163-N.orig, to keep as it was when VMS's /REPAIR has changed the
// other; and testdata/ana163/volumes.txt, what was done to each volume, by
// file number, for reading VMS's log beside.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// volumeSpec is one probe volume: its label and what is done to it.
type volumeSpec struct {
	label string
	what  string
	harm  func(v *damage.Volume, log func(string, ...any)) error
}

// future is a date well after any run of the probe: 1-JAN-2100.
var future = func() vmstime.VMSTime {
	t, err := vmstime.ParseVMSTime("01-JAN-2100 00:00:00.00")
	if err != nil {
		panic(err)
	}

	return t
}()

var volumes = []volumeSpec{
	{"ANA0", "whole: no damage", func(*damage.Volume, func(string, ...any)) error { return nil }},
	{"ANA1", "headers (stage 3)", headers},
	{"ANA2", "bitmaps and allocation (stages 3 and 4)", bitmaps},
	{"ANA3", "directories (stage 5)", directories},
	{"ANA4", "lost files, no directory errors (stage 6)", lost},
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run() error {
	var record strings.Builder

	fmt.Fprintf(&record, "# What testdata/ana163/gen did to each probe volume (written by it).\n")

	for i, spec := range volumes {
		path := filepath.Join("testdata", "disks", fmt.Sprintf("ana163-%d.dsk", i))

		fmt.Fprintf(&record, "\n%s (%s), %s:\n", spec.label, filepath.Base(path), spec.what)

		if err := damage.BuildSample(path, spec.label); err != nil {
			return err
		}

		v, err := damage.Open(path)
		if err != nil {
			return err
		}

		log := func(format string, args ...any) {
			fmt.Fprintf(&record, "- "+format+"\n", args...)
		}

		err = spec.harm(v, log)
		if cErr := v.Close(); cErr != nil && err == nil {
			err = cErr
		}

		if err != nil {
			return fmt.Errorf("%s: %w", spec.label, err)
		}

		if err := copyFile(path, strings.TrimSuffix(path, ".dsk")+".orig"); err != nil {
			return err
		}
	}

	return os.WriteFile(filepath.Join("testdata", "ana163", "volumes.txt"), []byte(record.String()), 0o644)
}

// copyFile copies a container.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}

	defer in.Close()

	out, err := os.Create(to)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()

		return err
	}

	return out.Close()
}

// fileNumber looks up spec, naming it in the record.
func fileNumber(v *damage.Volume, spec string) (uint32, error) {
	return v.Number(spec)
}

// each runs steps in order, stopping at the first error.
func each(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

// headers damages a header in each of stage 3's ways, each in a file of
// its own.
func headers(v *damage.Volume, log func(string, ...any)) error {
	n := map[string]uint32{}
	for _, spec := range []string{damage.SampleNotes, damage.SampleDeep, damage.SampleMany} {
		num, err := fileNumber(v, spec)
		if err != nil {
			return err
		}

		n[spec] = num
	}

	for i := 1; i <= 10; i++ {
		spec := fmt.Sprintf("[C]C%02d.TXT;1", i)

		num, err := fileNumber(v, spec)
		if err != nil {
			return err
		}

		n[spec] = num
	}

	many, _, err := v.Header(n[damage.SampleMany])
	if err != nil {
		return err
	}

	ext := many.ExtensionFid.Number()
	c := func(i int) uint32 { return n[fmt.Sprintf("[C]C%02d.TXT;1", i)] }

	log("%s, file %d: checksum spoiled", damage.SampleNotes, n[damage.SampleNotes])
	log("[C]C01.TXT;1, file %d: map area before the ident area (map offset 30, ident 40)", c(1))
	log("[C]C02.TXT;1, file %d: ACL area before the map area (ACL offset 90, map 100)", c(2))
	log("[C]C03.TXT;1, file %d: creation date 1-JAN-2100", c(3))
	log("[C]C04.TXT;1, file %d: revision date 1-JAN-2100", c(4))
	log("[C]C05.TXT;1, file %d: backup date 1-JAN-2100", c(5))
	log("[C]C06.TXT;1, file %d: end of file block 50, past its one block", c(6))
	log("[C]C07.TXT;1, file %d: highest block 9, where its map has one", c(7))
	log("[C]C08.TXT;1, file %d: marked for delete", c(8))
	log("[C]C09.TXT;1, file %d: deaccess locked", c(9))
	log("[C]C10.TXT;1, file %d: marked a directory", c(10))
	log("%s, file %d: its extension header, file %d, made segment 5", damage.SampleMany, n[damage.SampleMany], ext)
	log("%s, file %d: an extension link to file 590, not in use", damage.SampleDeep, n[damage.SampleDeep])

	return each(
		func() error { return v.BadChecksum(n[damage.SampleNotes]) },
		func() error { return v.SetAreaOffsets(c(1), 40, 30, 255, 255) },
		func() error { return v.SetAreaOffsets(c(2), 40, 100, 90, 255) },
		func() error { return v.SetDate(c(3), damage.Created, future) },
		func() error { return v.SetDate(c(4), damage.Revised, future) },
		func() error { return v.SetDate(c(5), damage.BackedUp, future) },
		func() error { return v.SetEndOfFile(c(6), 50, 0) },
		func() error { return v.SetHighBlock(c(7), 9) },
		func() error { return v.SetCharacteristics(c(8), ondisk.FchMarkDel, 0) },
		func() error { return v.SetCharacteristics(c(9), ondisk.FchLocked, 0) },
		func() error { return v.SetCharacteristics(c(10), ondisk.FchDirectory, 0) },
		func() error { return v.SetSegment(ext, 5) },
		func() error { return v.SetExtension(n[damage.SampleDeep], ondisk.Fid{Num: 590, Seq: 1}) },
	)
}

// freeSlot is the lowest file number above 16 whose header INDEXF.SYS
// maps, whose bit is clear, and whose header is a deleted one.
func freeSlot(v *damage.Volume) (uint32, error) {
	for n := uint32(17); n <= v.Home.MaxFiles; n++ {
		if in, err := v.IndexBit(n); err != nil || in {
			continue
		}

		if h, _, err := v.Header(n); err == nil && h.Fid.Number() == 0 {
			return n, nil
		}
	}

	return 0, fmt.Errorf("no free header slot")
}

// freeRun is the first run of count blocks the bitmap marks free, from
// the volume's end backward.
func freeRun(v *damage.Volume, count uint32) (uint32, error) {
	for start := uint32(damage.SampleBlocks) - count - 10; start > 1000; start-- {
		free := true

		for b := start; b < start+count && free; b++ {
			alloc, err := v.Allocated(b)
			if err != nil {
				return 0, err
			}

			free = !alloc
		}

		if free {
			return start, nil
		}
	}

	return 0, fmt.Errorf("no free run of %d blocks", count)
}

// bitmaps makes the storage bitmap and the index file bitmap disagree with
// the headers: blocks no file has marked allocated, a file's blocks marked
// free, a block two files claim, a header in use whose bit is clear, a
// bit set over a free slot, a delete cut short, and a lost extension
// header.
func bitmaps(v *damage.Volume, log func(string, ...any)) error {
	notes, err := fileNumber(v, damage.SampleNotes)
	if err != nil {
		return err
	}

	c01, _ := fileNumber(v, "[C]C01.TXT;1")
	c02, _ := fileNumber(v, "[C]C02.TXT;1")
	c03, _ := fileNumber(v, "[C]C03.TXT;1")
	one, _ := fileNumber(v, damage.SampleOne)

	many, err := fileNumber(v, damage.SampleMany)
	if err != nil {
		return err
	}

	notesMap, err := v.Map(notes)
	if err != nil {
		return err
	}

	c01Map, _ := v.Map(c01)
	c02Map, _ := v.Map(c02)

	slot, err := freeSlot(v)
	if err != nil {
		return err
	}

	run, err := freeRun(v, 10)
	if err != nil {
		return err
	}

	log("LBN %d to %d, no file's, marked allocated", run, run+9)
	log("%s, file %d: its first extent, %d blocks at LBN %d, marked free",
		damage.SampleNotes, notes, notesMap[0].Count, notesMap[0].StartLBN)
	log("[C]C01.TXT;1, file %d: its extent moved from LBN %d to C02.TXT's, LBN %d (file %d)",
		c01, c01Map[0].StartLBN, c02Map[0].StartLBN, c02)
	log("[C]C03.TXT;1, file %d: its index file bitmap bit cleared", c03)
	log("file %d, a deleted header: its index file bitmap bit set", slot)
	log("%s, file %d: its header rewritten as deleted, its bit, entry, and blocks left", damage.SampleOne, one)
	log("%s, file %d: its link to its extension header cleared", damage.SampleMany, many)

	return each(
		func() error { return v.SetBitmap(run, 10, true) },
		func() error { return v.SetBitmap(notesMap[0].StartLBN, notesMap[0].Count, false) },
		func() error { return v.MoveExtent(c01, c02Map[0].StartLBN) },
		func() error { return v.SetIndexBit(c03, false) },
		func() error { return v.SetIndexBit(slot, true) },
		func() error { return v.FreeHeader(one) },
		func() error { return v.SetExtension(many, ondisk.Fid{}) },
	)
}

// directories damages directories and their entries: an entry naming a
// file not in use, an entry whose sequence isn't its header's, a file
// whose back link names another directory, an entry removed (a lost
// file), and a directory block with a record of a size no record has.
func directories(v *damage.Volume, log func(string, ...any)) error {
	c06, err := fileNumber(v, "[C]C06.TXT;1")
	if err != nil {
		return err
	}

	c07, _ := fileNumber(v, "[C]C07.TXT;1")
	c08, _ := fileNumber(v, "[C]C08.TXT;1")

	dirB, err := fileNumber(v, damage.SampleDirB)
	if err != nil {
		return err
	}

	dirD, err := v.Lookup(damage.SampleDirD)
	if err != nil {
		return err
	}

	log("[C]C05.TXT;1: its entry made to name (590,9,0), not in use")
	log("[C]C06.TXT;1, file %d: its header's sequence made 77, its entry's 1", c06)
	log("[C]C07.TXT;1, file %d: its back link made [D]'s, file %d", c07, dirD.Number())
	log("[C]C08.TXT;1, file %d: its entry removed", c08)
	log("[A.B], file %d: its first record's size made 3", dirB)

	return each(
		func() error { return v.SetEntryFid("[C]C05.TXT;1", ondisk.Fid{Num: 590, Seq: 9}) },
		func() error { return v.SetSequence(c06, 77) },
		func() error { return v.SetBacklink(c07, dirD) },
		func() error { return v.RemoveEntry("[C]C08.TXT;1") },
		func() error { return v.SetFirstRecordSize(dirB, 1, 3) },
	)
}

// lost leaves files in no directory, with no directory error to stop
// their being entered in [SYSLOST]: a file whose back link is its
// directory, a file with no back link, and a directory, [A.B], which
// holds a file of its own.
func lost(v *damage.Volume, log func(string, ...any)) error {
	small, err := fileNumber(v, damage.SampleSmall1)
	if err != nil {
		return err
	}

	one, _ := fileNumber(v, damage.SampleOne)
	dirB, _ := fileNumber(v, damage.SampleDirB)

	log("%s, file %d: its entry removed, its back link [A]'s", damage.SampleSmall1, small)
	log("%s, file %d: its entry removed, its back link cleared", damage.SampleOne, one)
	log("%s, file %d: its entry removed; [A.B]DEEP.TXT;1 is in it", damage.SampleDirB, dirB)

	return each(
		func() error { return v.RemoveEntry(damage.SampleSmall1) },
		func() error { return v.RemoveEntry(damage.SampleOne) },
		func() error { return v.SetBacklink(one, ondisk.Fid{}) },
		func() error { return v.RemoveEntry(damage.SampleDirB) },
	)
}
