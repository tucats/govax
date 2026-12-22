package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// BACKUP/IMAGE's restore (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 9): an image save set's volume onto a
// disk mounted foreign (rms's imagerestore.go). Each file the restore
// makes is CREATED with /LOG, in the save set's order, the four reserved
// files saved as headers only left out, and a file found in no directory
// shown with an empty one, as VMS 7.1 showed them:
//
//	%BACKUP-S-CREATED, created DUA3:[000000]000000.DIR;1
//	%BACKUP-S-CREATED, created DUA3:[A]A1.TXT;1
//	...
//	%BACKUP-S-CREATED, created DUA3:[000000]VOLSET.SYS;1
//	%BACKUP-S-CREATED, created DUA3:[]LOST.TXT;1
//
// (testdata/inc202's R01 and R03), EXTINDEXF before them when the index
// file had to grow (R03). An output with no volume mounted ends the
// command as an image copy's does (imageCopyOutput), naming the save
// set's volume label; one mounted Files-11 is MOUNTFOR (unconfirmed).
// Another job's foreign disk is as one with nothing mounted
// (unconfirmed): the restore writes only a disk the caller's job
// mounted, which is why rms's restore asks no file's protection.
// /SELECT and /EXCLUDE are ignored, as an image save ignores them
// (unconfirmed for a restore): a selective restore leaves out /IMAGE
// (R04).

// imageRestore is BACKUP/IMAGE from a save set to a disk.
func (c *Context) imageRestore(cmd BackupCommand) error {
	ins, err := c.saveSetInputs(cmd, false)
	if err != nil {
		return err
	}

	in := ins[0]
	if len(in.Set.Volumes) == 0 {
		return backupMessage(vmsdef.BackupNotImgSet, in.Expanded)
	}

	r := &backupRestore{c: c, log: cmd.Log}

	if err := c.imageRestoreFrom(cmd, in, r); err != nil {
		return err
	}

	return r.finish(in)
}

// imageRestoreFrom puts the volume of the image save set in onto the disk
// the output names, reporting through r: an image restore's work, and an
// image copy's second half (backupcopy.go).
func (c *Context) imageRestoreFrom(cmd BackupCommand, in *SaveSetInput, r *backupRestore) error {
	shown := strings.ToUpper(strings.TrimSpace(cmd.Output.Text))
	label := strings.TrimRight(in.Set.Volumes[0].Label, " ")

	physical, err := c.mountDevice(c.ResolveUnit(shown))
	if err != nil {
		return backupParse(rms.FileCondition{Name: shown + "[" + label + "].;", Status: rmsDNR})
	}

	// Another job's foreign disk is no disk of the caller's: as one with
	// nothing mounted (unconfirmed).
	m, foreign := c.Mounts.ForeignDiskMounted(physical)
	if foreign && c.RTL != nil && m.Owner.MountsBy(c.RTL.JobMaster()) == 0 && m.Owner.Kind != rms.MountSystem {
		foreign = false
	}

	if !foreign {
		if _, mounted := c.Mounts.Lookup(physical); mounted {
			return backupMessage(vmsdef.BackupMountFor, shown)
		}

		return backupParse(rms.FileCondition{Name: shown + "[" + label + "].;", Status: rmsDNR})
	}

	target, err := c.Mounts.BeginImageRestore(physical, rms.ImageRestoreOptions{
		Initialize: !cmd.NoInitialize,
		Volume:     in.Set.Volumes[0],
		FileIDs:    in.Set.FileIDs,
	})
	if errors.Is(err, rms.ErrForeignWriteLocked) {
		return backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_WRITLCK"]}, shown)
	}

	if err != nil {
		return backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_BADPARAM"]}, shown)
	}

	r.note(in.warning)

	if target.Extended {
		r.message(vmsdef.BackupExtIndexF, shown)
	}

	err = in.walkFiles(true, func(f *backup.File) {
		c.yieldPoint()

		name := shown + f.Name

		made, err := target.Restore(f)
		if err != nil {
			r.message(vmsdef.BackupOpenOut, name)
			c.Printf("-%s\n", strings.TrimPrefix(FileFailure(err, name).Error(), "%"))

			return
		}

		if !made {
			return
		}

		r.files++

		if r.log {
			r.message(vmsdef.BackupCreated, name)
		}
	}, nil, nil)

	if ferr := target.Finish(); err == nil {
		err = ferr
	}

	return err
}

// An image compare (subtask 9): an image save set's files held up
// against a volume mounted Files-11, each under the name it was saved
// with. VMS 7.1's compare of the volume its restore had just made said
// nothing, status 1 (testdata/inc202's R01). The reserved files saved as
// headers only aren't compared, nor a file found in no directory, which
// no name reaches (unconfirmed: VMS's compare may reach it by its file
// ID). A directory file is compared, as an image restore writes its
// blocks as saved. An output mounted foreign is MOUNTF11, naming the
// save set's volume:
//
//	%BACKUP-F-MOUNTF11, DUA3:[INC202]*.*;* must be mounted Files-11
//
// (C01, an image copy's compare; a save set's is unconfirmed).

// imageCompare is BACKUP/IMAGE/COMPARE from a save set to a disk.
func (c *Context) imageCompare(cmd BackupCommand) error {
	ins, err := c.saveSetInputs(cmd, false)
	if err != nil {
		return err
	}

	in := ins[0]
	if len(in.Set.Volumes) == 0 {
		return backupMessage(vmsdef.BackupNotImgSet, in.Expanded)
	}

	r := &backupRestore{c: c, log: cmd.Log}

	if err := c.imageCompareFrom(cmd, in, r); err != nil {
		return err
	}

	return r.finish(in)
}

// imageCompareFrom holds the files of the image save set in up against the
// volume the output names, reporting through r: an image compare's work,
// and the second half of an image compare of two disks (backupcopy.go).
func (c *Context) imageCompareFrom(cmd BackupCommand, in *SaveSetInput, r *backupRestore) error {
	shown := strings.ToUpper(strings.TrimSpace(cmd.Output.Text))
	label := strings.TrimRight(in.Set.Volumes[0].Label, " ")

	if physical, err := c.mountDevice(c.ResolveUnit(shown)); err == nil {
		if _, foreign := c.Mounts.ForeignDiskMounted(physical); foreign {
			return backupMessage(vmsdef.BackupMountF11, shown+"["+label+"]*.*;*")
		}
	}

	target, err := c.restoreTarget(BackupSpecifier{Text: shown + "[*...]"})
	if err != nil {
		return backupParse(rms.FileCondition{Name: shown + "[" + label + "].;", Status: rmsDNR})
	}

	r.note(in.warning)

	return in.walkFiles(true, func(f *backup.File) {
		if imageHeaderOnly(f) || strings.HasPrefix(f.Name, "[]") {
			return
		}

		c.yieldPoint()

		r.compareFile(f, target.location(parseSavedName(f.Name), nil))
	}, nil, nil)
}

// imageHeaderOnly reports whether f is one of the reserved files an image
// save keeps only the header of: INDEXF.SYS, BITMAP.SYS, BADBLK.SYS, and
// BADLOG.SYS.
func imageHeaderOnly(f *backup.File) bool {
	switch f.FID[0] {
	case 1, 2, 3, 9:
		return f.FID[2]>>8 == 0
	}

	return false
}
