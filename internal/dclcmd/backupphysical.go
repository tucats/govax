package dclcmd

import (
	"bytes"
	"errors"
	"strings"

	"github.com/tucats/govax/internal/backup"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// This file is BACKUP/PHYSICAL (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 12): a disk's logical blocks, without
// regard to its files, saved to a save set, restored from one, copied
// to another disk, or compared, as VMS 7.1's BACKUP/PHYSICAL did
// (testdata/inc202's P01). The save set is a physical save set
// (internal/backup's physical.go).
//
// The rules are the System Management Utilities manual's (7-73), and
// P01's:
//
//   - /DELETE, /IMAGE, /INCREMENTAL, /JOURNAL, and /RECORD are
//     INCONQUALS: "qualifier /RECORD contradicts qualifier /PHYSICAL".
//   - An input or output that isn't a save set is a device and nothing
//     more, or PHYFILSPE; a copy's or compare's two disks differ
//     (PHYSAMEDEV, govax's).
//   - The input disk is mounted foreign, or the process holds LOG_IO or
//     PHY_IO (P01 saved DUA2: mounted Files-11, as SYSTEM). The output
//     disk is mounted foreign (MOUNTFOR, as an image restore's), and so
//     is the second disk of a compare of two disks.
//   - A restore's output has as many blocks as the disk saved, and a
//     copy's as the input (PHYSIZE, govax's), for the manual's "the
//     same type of device".
//   - A physical save set is read only by a physical restore or compare
//     (PHYSET), and a physical operation reads only a physical save set
//     (NONPHYSET); a listing lists either.
//
// /LOG says "%BACKUP-S-COPIED, copied DUA2:" after a save, and
// "%BACKUP-S-CREATED, created DUA3:" after a restore; a compare that
// finds the disk and the save set alike says nothing. A copy's /LOG is
// the restore's (unconfirmed), and a difference is VERIFYERR for each
// block, "verification error for block 1 of DUA3:" (unconfirmed).
//
// The volume record names the device ":" alone, as VMS 7.1's did, which
// it listed so (why is unconfirmed).

// physicalInput is the disk a physical save or copy reads: shown is the
// device as the command gave it ("DUA2:").
type physicalInput struct {
	disk  *rms.PhysicalDisk
	shown string
}

// physicalChunk is how many blocks a copy or a compare reads at a time.
const physicalChunk = 128

// physicalCommand carries out a /PHYSICAL command, reporting whether it
// was one (a listing with /PHYSICAL is a listing).
func (c *Context) physicalCommand(cmd *BackupCommand) (bool, error) {
	if !cmd.Physical || cmd.List {
		return false, nil
	}

	for _, q := range []struct {
		on   bool
		name string
	}{
		{cmd.Delete, "/DELETE"}, {cmd.Image, "/IMAGE"}, {cmd.Incremental, "/INCREMENTAL"},
		{cmd.Journal, "/JOURNAL"}, {cmd.Record, "/RECORD"},
	} {
		if q.on {
			return true, backupMessage(vmsdef.BackupInconQuals, q.name, "/PHYSICAL")
		}
	}

	if !cmd.Input.SaveSet && (len(cmd.Inputs) > 1 || !deviceOnly(cmd.Input.Text)) ||
		!cmd.Output.SaveSet && !deviceOnly(cmd.Output.Text) {
		return true, backupMessage(vmsdef.BackupPhyFilSpe)
	}

	op, err := BackupOperationFor(cmd.Input, cmd.Output, false, cmd.Compare)
	if err != nil {
		return true, backupOperationFailure(err)
	}

	if _, err := qualifierProtection(cmd.Protection, backupSyntax); err != nil {
		return true, err
	}

	if err := c.tapeQualifiers(*cmd, op); err != nil {
		return true, err
	}

	switch op {
	case BackupRestore:
		return true, c.physicalRestore(*cmd)
	case BackupCompare:
		return true, c.physicalCompareSaveSet(*cmd)
	case BackupCopy, BackupCompareFiles:
		return true, c.physicalDisks(*cmd, op == BackupCompareFiles)
	}

	in, err := c.physicalSource(cmd.Input.Text)
	if err != nil {
		return true, err
	}

	cmd.physical = in

	return true, c.saveSaveSet(*cmd)
}

// shownDevice is a specification that names a device alone, as BACKUP
// shows it: upper case, with its colon.
func shownDevice(text string) string {
	return strings.ToUpper(strings.TrimSpace(text))
}

// physicalMount is how the drive a physical operation names is
// mounted: nothing mounted, a volume mounted Files-11, a disk mounted
// foreign by the caller's job or the system, or one another job mounted
// foreign, which is no disk of the caller's.
type physicalMount int

const (
	physicalNotMounted physicalMount = iota
	physicalFiles11
	physicalForeign
	physicalOthers
)

// physicalDrive is the drive a device specification names, and how it
// is mounted; ok is false for a device that doesn't exist.
func (c *Context) physicalDrive(shown string) (drive string, mount physicalMount, ok bool) {
	drive, err := c.mountDevice(c.ResolveUnit(shown))
	if err != nil {
		return "", physicalNotMounted, false
	}

	if m, foreign := c.Mounts.ForeignDiskMounted(drive); foreign {
		if c.RTL != nil && m.Owner.MountsBy(c.RTL.JobMaster()) == 0 && m.Owner.Kind != rms.MountSystem {
			return drive, physicalOthers, true
		}

		return drive, physicalForeign, true
	}

	if _, mounted := c.Mounts.Lookup(drive); mounted {
		return drive, physicalFiles11, true
	}

	return drive, physicalNotMounted, true
}

// physicalSource opens the input disk of a physical save or copy: one
// mounted foreign, or, with LOG_IO or PHY_IO, one mounted Files-11. A
// drive with nothing mounted is OPENIN with DEVNOTMOUNT, and a volume
// mounted Files-11 without the privilege OPENIN with NOPRIV, and one
// another job mounted foreign OPENIN with DEVALLOC, whatever the
// privileges (all unconfirmed: P01 ran as SYSTEM).
func (c *Context) physicalSource(text string) (*physicalInput, error) {
	shown := shownDevice(text)

	drive, mount, ok := c.physicalDrive(shown)

	switch {
	case !ok:
		return nil, backupParse(rms.FileCondition{Name: shown, Status: rmsDEV})
	case mount == physicalNotMounted:
		return nil, backupMessageWith(vmsdef.BackupOpenIn, []uint32{vmsdef.Symbols["SS$_DEVNOTMOUNT"]}, shown)
	case mount == physicalOthers:
		return nil, backupMessageWith(vmsdef.BackupOpenIn, []uint32{vmsdef.Symbols["SS$_DEVALLOC"]}, shown)
	case mount == physicalFiles11 && c.RTL != nil && !c.RTL.MayDoLogicalIO():
		return nil, backupMessageWith(vmsdef.BackupOpenIn, []uint32{vmsdef.Symbols["SS$_NOPRIV"]}, shown)
	}

	disk, err := c.Mounts.PhysicalInput(drive)
	if err != nil {
		return nil, backupMessageWith(vmsdef.BackupOpenIn, []uint32{vmsdef.Symbols["SS$_DEVNOTMOUNT"]}, shown)
	}

	return &physicalInput{disk: disk, shown: shown}, nil
}

// physicalTarget opens the output disk of a physical restore or copy,
// or the second disk of a compare of two: one mounted foreign, else
// MOUNTFOR for a volume mounted Files-11 and OPENOUT with DEVNOTMOUNT
// for a drive with nothing mounted, and OPENOUT with DEVALLOC for one
// another job mounted foreign (unconfirmed). One mounted foreign
// that can't be written is OPENOUT with WRITLCK, as an image restore's
// is; a compare's needn't be writable.
func (c *Context) physicalTarget(text string, compare bool) (*rms.PhysicalDisk, string, error) {
	shown := shownDevice(text)

	drive, mount, ok := c.physicalDrive(shown)

	switch {
	case !ok:
		return nil, shown, backupParse(rms.FileCondition{Name: shown, Status: rmsDEV})
	case mount == physicalFiles11:
		return nil, shown, backupMessage(vmsdef.BackupMountFor, shown)
	case mount == physicalOthers:
		return nil, shown, backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_DEVALLOC"]}, shown)
	case mount == physicalNotMounted:
		return nil, shown, backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_DEVNOTMOUNT"]}, shown)
	}

	var (
		disk *rms.PhysicalDisk
		err  error
	)

	if compare {
		disk, err = c.Mounts.PhysicalInput(drive)
	} else {
		disk, err = c.Mounts.PhysicalOutput(drive)
	}

	if errors.Is(err, rms.ErrForeignWriteLocked) {
		return nil, shown, backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_WRITLCK"]}, shown)
	}

	if err != nil {
		return nil, shown, backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_DEVNOTMOUNT"]}, shown)
	}

	return disk, shown, nil
}

// physicalVolume is a physical save's volume record for the disk in: its
// geometry, its type's (the well-known disk of its size, its media type
// its drive's first two letters), and its label.
func (c *Context) physicalVolume(in *physicalInput) backup.PhysicalVolume {
	p := backup.PhysicalVolume{TotalBlocks: in.disk.Blocks, Device: ":", Label: in.disk.Label}

	if name, ok := iodev.DiskTypeForBlocks(in.disk.Blocks); ok {
		if known, ok := iodev.DiskTypeOptions(name); ok && known.Sectors*known.Cylinders != 0 {
			p.Sectors = uint8(known.Sectors)
			p.Cylinders = uint16(known.Cylinders)
			p.Tracks = uint8(in.disk.Blocks / (known.Sectors * known.Cylinders))
		}

		drive, _ := c.mountDevice(c.ResolveUnit(in.shown))
		p.MediaID = iodev.MediaID(name, drive[:min(2, len(drive))])
	}

	return p
}

// physicalSave writes a physical save's records, the volume record and
// then every block of the input disk, in place of a save's files
// (fillSaveSet).
func (s *backupSave) physicalSave() {
	in := s.cmd.physical

	if err := s.w.AddPhysicalVolume(s.c.physicalVolume(in)); err != nil {
		return
	}

	n := 0

	_ = s.w.AddDisk(0, in.disk.Blocks, func(at, count uint32) ([]byte, error) {
		s.c.recordYield(n)
		n++

		return in.disk.Read(at, count)
	})

	s.any = true
}

// physicalSaveSet is the first save set the input names, read whole for
// a physical restore or compare (a save set across reels read to its
// end).
func (c *Context) physicalSaveSet(cmd BackupCommand) (*SaveSetInput, error) {
	ins, err := c.saveSetInputs(cmd, false)
	if err != nil {
		return nil, err
	}

	in := ins[0]

	for in.next != nil {
		if err := in.next(); err != nil {
			return nil, err
		}
	}

	return in, nil
}

// physicalRestore writes a physical save set's blocks to the disk the
// output names.
func (c *Context) physicalRestore(cmd BackupCommand) error {
	out, shown, err := c.physicalTarget(cmd.Output.Text, false)
	if err != nil {
		return err
	}

	in, err := c.physicalSaveSet(cmd)
	if err != nil {
		return err
	}

	saved := in.Set.Physical.TotalBlocks
	if out.Blocks != saved {
		return backupMessage(vmsdef.BackupPhySize, shown, out.Blocks, saved)
	}

	r := &backupRestore{c: c, log: cmd.Log}
	r.note(in.warning)

	for i, run := range in.Set.LBNs {
		c.recordYield(i)

		if err := out.Write(run.LBN, run.Data); err != nil {
			return backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_DRVERR"]}, shown)
		}
	}

	c.Mounts.Restored(out)

	if cmd.Log {
		r.message(vmsdef.BackupCreated, shown)
	}

	if cmd.Verify {
		r.message(vmsdef.BackupStartVerify)
		r.compareRuns(in.Set.LBNs, out, shown)
	}

	return r.physicalFinish(in)
}

// physicalCompareSaveSet compares a physical save set's blocks with the
// disk the output names.
func (c *Context) physicalCompareSaveSet(cmd BackupCommand) error {
	disk, shown, err := c.physicalTarget(cmd.Output.Text, true)
	if err != nil {
		return err
	}

	in, err := c.physicalSaveSet(cmd)
	if err != nil {
		return err
	}

	r := &backupRestore{c: c, log: cmd.Log}
	r.note(in.warning)
	r.compareRuns(in.Set.LBNs, disk, shown)

	return r.physicalFinish(in)
}

// compareRuns compares a save set's runs of blocks with disk's, one
// VERIFYERR for each block that differs.
func (r *backupRestore) compareRuns(runs []backup.LBNRun, disk *rms.PhysicalDisk, shown string) {
	for i, run := range runs {
		r.c.recordYield(i)

		n := uint32(len(run.Data) / backup.LBNSize)

		data, err := disk.Read(run.LBN, n)
		if err != nil {
			r.message(vmsdef.BackupVerifyErr, run.LBN, shown)

			continue
		}

		r.compareBlocks(run.LBN, run.Data, data, shown)
	}
}

// compareBlocks reports each block of want, from lbn on, that got
// doesn't hold.
func (r *backupRestore) compareBlocks(lbn uint32, want, got []byte, shown string) {
	for at := 0; at < len(want); at += backup.LBNSize {
		end := at + backup.LBNSize
		if !bytes.Equal(want[at:end], got[at:end]) {
			r.message(vmsdef.BackupVerifyErr, lbn+uint32(at/backup.LBNSize), shown)
		}
	}
}

// physicalFinish ends a physical restore or compare: XORERRS for blocks
// rebuilt, and the command's status.
func (r *backupRestore) physicalFinish(in *SaveSetInput) error {
	r.files = 1

	return r.finish(in)
}

// physicalDisks copies one disk's blocks to another, or with compare
// compares them.
func (c *Context) physicalDisks(cmd BackupCommand, compare bool) error {
	in, err := c.physicalSource(cmd.Input.Text)
	if err != nil {
		return err
	}

	out, shown, err := c.physicalTarget(cmd.Output.Text, compare)
	if err != nil {
		return err
	}

	a, _ := c.mountDevice(c.ResolveUnit(in.shown))
	if b, _ := c.mountDevice(c.ResolveUnit(shown)); strings.EqualFold(a, b) {
		return backupMessage(vmsdef.BackupPhySameDev, shown)
	}

	if out.Blocks != in.disk.Blocks {
		return backupMessage(vmsdef.BackupPhySize, shown, out.Blocks, in.disk.Blocks)
	}

	r := &backupRestore{c: c, log: cmd.Log}

	if compare {
		r.compareDisks(in, out, shown)

		return r.physicalFinish(&SaveSetInput{Set: &backup.SaveSet{}})
	}

	for lbn, i := uint32(0), 0; lbn < in.disk.Blocks; lbn, i = lbn+physicalChunk, i+1 {
		c.recordYield(i)

		n := min(physicalChunk, in.disk.Blocks-lbn)

		data, err := in.disk.Read(lbn, n)
		if err != nil {
			return backupMessageWith(vmsdef.BackupOpenIn, []uint32{vmsdef.Symbols["SS$_DRVERR"]}, in.shown)
		}

		if err := out.Write(lbn, data); err != nil {
			return backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_DRVERR"]}, shown)
		}
	}

	c.Mounts.Restored(out)

	if cmd.Log {
		r.message(vmsdef.BackupCreated, shown)
	}

	// /VERIFY reads both disks again and compares them.
	if cmd.Verify {
		r.message(vmsdef.BackupStartVerify)
		r.compareDisks(in, out, shown)
	}

	return r.physicalFinish(&SaveSetInput{Set: &backup.SaveSet{}})
}

// compareDisks compares the input disk's blocks with out's, one
// VERIFYERR for each block that differs.
func (r *backupRestore) compareDisks(in *physicalInput, out *rms.PhysicalDisk, shown string) {
	for lbn, i := uint32(0), 0; lbn < in.disk.Blocks; lbn, i = lbn+physicalChunk, i+1 {
		r.c.recordYield(i)

		n := min(physicalChunk, in.disk.Blocks-lbn)

		want, err := in.disk.Read(lbn, n)
		if err != nil {
			r.message(vmsdef.BackupOpenIn, in.shown)

			return
		}

		got, err := out.Read(lbn, n)
		if err != nil {
			r.message(vmsdef.BackupVerifyErr, lbn, shown)

			continue
		}

		r.compareBlocks(lbn, want, got, shown)
	}
}
