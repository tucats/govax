package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// This file is BACKUP/IMAGE's save (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 8): the whole of a mounted volume in a
// save set, every file on it (rms.ImageSearch's order) and the volume's
// parameters, which an image restore initializes its output from. The
// save set has a volume summary record and a file ID record after its
// summary (internal/backup's volsummary.go), as VMS 7.1's had
// (testdata/inc202's I01 and I02).
//
// An image save takes every file: /SINCE, /BEFORE, /EXCLUDE, and the
// rest of the input's file selection are ignored, as VMS 7.1 ignored
// them (I03: /SINCE=TODAY and /EXCLUDE=[A]*.* saved the whole volume,
// status 1). A file marked NOBACKUP is saved without its data, as in any
// save.

// deviceOnly reports whether text names a device and nothing more
// ("DUA2:", "SYS$SYSDEVICE:").
func deviceOnly(text string) bool {
	t := strings.TrimSpace(text)
	i := strings.Index(t, ":")

	return i > 0 && i == len(t)-1
}

// imageCommand checks an /IMAGE command's specifiers, as VMS 7.1's
// BACKUP did (testdata/inc202's I03): an input or an output that isn't
// a save set must be a device and nothing more, or the command ends with
// IMGFILSPE (%X10A380C4). For a save it reads the input volume into
// cmd.image. An input list of more than one element is IMGFILSPE too
// (unconfirmed: a volume set's devices are not yet supported).
func (c *Context) imageCommand(cmd *BackupCommand) error {
	if !cmd.Image {
		return nil
	}

	// /DELETE would delete the volume's every file, the reserved files
	// too: refused (unconfirmed: the probe didn't ask VMS).
	if cmd.Delete {
		return backupMessage(vmsdef.BackupInconQuals, "/DELETE", "/IMAGE")
	}

	if !cmd.Input.SaveSet && (len(cmd.Inputs) > 1 || !deviceOnly(cmd.Input.Text)) ||
		cmd.Output != nil && !cmd.Output.SaveSet && !deviceOnly(cmd.Output.Text) {
		return backupMessage(vmsdef.BackupImgFilSpe)
	}

	if cmd.Input.SaveSet || cmd.Output == nil {
		return nil
	}

	vol, err := c.ContainerSession.ImageVolume(cmd.Input.Text)

	// One whose INDEXF.SYS the process may not write: OPENIN over
	// NOPRIV, naming it (govax's message: the probe ran as SYSTEM).
	if denied, ok := rms.IsDenied(err); ok {
		return backupMessageWith(vmsdef.BackupOpenIn, []uint32{vmsdef.Symbols["SS$_NOPRIV"]}, denied.Name)
	}

	if err != nil {
		return backupParse(c.ContainerSession.Condition(err, cmd.Input.Text, "", false))
	}

	cmd.image = vol

	if !cmd.Output.SaveSet {
		return c.imageCopyOutput(cmd)
	}

	return nil
}

// imageCopyOutput checks the output device of an image copy, or of an
// image compare of two disks, before the input is read. A copy's must be
// a disk the caller's job mounted foreign: one with no volume mounted
// ends the command as VMS 7.1's did (I03), naming the device with the
// input volume's label as its directory, and one mounted Files-11 is
// MOUNTFOR (unconfirmed), as an image restore's is:
//
//	%BACKUP-F-PARSE, error opening DUA3:[INC202].;
//	-RMS-E-DNR, device not ready, not mounted, or unavailable
//
// A compare's must be mounted Files-11, or it is MOUNTF11, as VMS 7.1's
// was (C01):
//
//	%BACKUP-F-MOUNTF11, DUA3:[INC202]*.*;* must be mounted Files-11
func (c *Context) imageCopyOutput(cmd *BackupCommand) error {
	shown := strings.ToUpper(strings.TrimSpace(cmd.Output.Text))

	foreign, mounted := false, false

	if physical, err := c.mountDevice(c.ResolveUnit(shown)); err == nil {
		m, ok := c.Mounts.ForeignDiskMounted(physical)
		foreign = ok && (c.RTL == nil || m.Owner.MountsBy(c.RTL.JobMaster()) != 0 || m.Owner.Kind == rms.MountSystem)
		_, mounted = c.Mounts.Lookup(physical)
	}

	if cmd.Compare {
		if foreign {
			return backupMessage(vmsdef.BackupMountF11, shown+"["+cmd.image.Label+"]*.*;*")
		}

		return nil
	}

	if foreign {
		return nil
	}

	if mounted {
		return backupMessage(vmsdef.BackupMountFor, shown)
	}

	return backupParse(rms.FileCondition{
		Name:   shown + "[" + cmd.image.Label + "].;",
		Status: rmsDNR,
	})
}

// imageRecords writes what an image save set has after its summary: the
// volume summary and the file ID records.
func imageRecords(w *backup.Writer, vol *rms.ImageVolume) error {
	if err := w.AddVolume(vol.Summary); err != nil {
		return err
	}

	return w.AddFileIDs(vol.FileIDs)
}

// imageSearch saves every file of the image save's input volume.
func (s *backupSave) imageSearch() {
	if err := s.c.ContainerSession.ImageSearch(s.cmd.Input.Text, s.file); err != nil {
		failure := BackupLine(vmsdef.BackupSearchFail, strings.ToUpper(s.cmd.Input.Text))
		s.c.Printf("%s\n-%s\n", failure, strings.TrimPrefix(FileFailure(err, s.cmd.Input.Text).Error(), "%"))
		s.note(vmsdef.BackupSearchFail)
	}
}
