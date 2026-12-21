package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/backup"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// BACKUP's save sets on tape (docs/planning/PHASE-201 - BACKUP on
// tape.md). A specifier on a tape drive, "MUA1:A1.BCK" or
// "TAPE$BCK001:A1.BCK", is a save set whether or not it says /SAVE_SET,
// the file name after the device the save set's name. BACKUP mounts the
// tape itself, foreign, as VMS 7.1's did (testdata/bck201): a private
// mount whose label is the one BACKUP asks for, "%MOUNT-I-MOUNTED, BCK001
// mounted on _SIMVAX$MUA1:" even before the reel's own label is read,
// and leaves it mounted when the command ends, as VMS's did, so the next
// BACKUP to the drive prints nothing of a mount. Then it reads the reel's
// labels, and its own label processing writes the save set
// (rms/tapesaveset.go).
//
// The label asked for is the output's /LABEL, else the first six
// characters of the save set's name: VMS 7.1 took WEEKLY2.BCK for a reel
// labeled WEEKLY, and refused OTHER.BCK on one labeled BCK001
// (testdata/bck201's W02 and W05). That a name's type isn't part of it,
// "A1" for A1.BCK, is unconfirmed: the probe's names were six characters
// or more, or came with /LABEL.

// tapeSaveSetBlockSize is a save set's block size on tape when
// /BLOCK_SIZE isn't given: 8192, as VMS 7.1's BACKUP wrote
// (testdata/tp197's saveset.tap).
const tapeSaveSetBlockSize = 8192

// backupTape is a BACKUP specifier on a tape drive.
type backupTape struct {
	// physical is the drive's name ("MUA1"), drive its device record.
	physical string
	drive    *iodev.Device

	// name is the save set's name, upper case, without a directory or a
	// version ("A1.BCK"); "" when the specifier gives none.
	name string
}

// tapeSpecifier is spec's tape drive and save set name, when spec names
// a tape drive.
func (c *Context) tapeSpecifier(spec BackupSpecifier) (backupTape, bool) {
	if spec.Host || strings.Contains(spec.Text, "::") {
		return backupTape{}, false
	}

	device, rest, found := strings.Cut(strings.TrimSpace(spec.Text), ":")
	if !found || device == "" {
		return backupTape{}, false
	}

	physical, err := c.mountDevice(c.ResolveUnit(device))
	if err != nil {
		return backupTape{}, false
	}

	d, tape := c.tapeDrive(physical)
	if !tape {
		return backupTape{}, false
	}

	// A tape has no directories: "[000000]" is how VMS names a save set
	// on one (NOT1STVOL's "MUA1:[000000]MV.BCK;").
	name := strings.ToUpper(strings.TrimSpace(rest))
	if i := strings.LastIndexAny(name, "]>"); i >= 0 {
		name = name[i+1:]
	}

	name, _, _ = strings.Cut(name, ";")

	return backupTape{physical: physical, drive: d, name: name}, true
}

// label is the volume label BACKUP asks for: spec's /LABEL, else the
// save set name's first six characters (this file's comment).
func (t backupTape) label(spec BackupSpecifier) string {
	label := ""
	if len(spec.Label) > 0 {
		label = spec.Label[0]
	} else {
		label, _, _ = strings.Cut(t.name, ".")
	}

	label = strings.ToUpper(strings.TrimSpace(label))
	if len(label) > 6 {
		label = label[:6]
	}

	return label
}

// mountForBackup mounts the tape in t's drive foreign for BACKUP, as
// label, unless it is mounted foreign already. A labeled mount, the
// user's own, is refused (unconfirmed: VMS 7.1's BACKUP failed with an
// access violation writing to one, testdata/bck201's W08).
func (c *Context) mountForBackup(t backupTape, label string) error {
	if m, mounted := c.Mounts.TapeMounted(t.physical); mounted {
		if !m.Foreign {
			return mountFailure(vmserrors.MOUNT_DEVMOUNT)
		}

		return nil
	}

	q := MountQualifiers{Write: true, Foreign: true}
	if err := c.mountTape(t.drive, t.physical, label, "", q, rms.MountPrivate); err != nil {
		return err
	}

	c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_MOUNTED, label, c.driveName(t.physical)))

	return nil
}

// tapeLabelMismatch is BACKUP's MOUNTERR for a reel in t's drive whose
// label isn't the one asked for, and the command's end: ABORT, as for an
// operator's QUIT (the question of subtask 3 not yet asked).
func (c *Context) tapeLabelMismatch(t backupTape) error {
	device := strings.TrimSuffix(c.driveName(t.physical), ":")

	c.Printf("%s\n%s\n", BackupLine(vmsdef.BackupMountErr, 1, device), vmsdef.BackupLabelMismatch)

	return backupMessage(vmsdef.BackupAbort)
}

// saveToTape is a save to the save set on tape t, its summary and
// filter made: the tape mounted, its label checked, the save set filled
// and written.
func (c *Context) saveToTape(cmd BackupCommand, t backupTape, summary backup.Summary, filter saveFilter) error {
	label := t.label(*cmd.Output)

	if err := c.mountForBackup(t, label); err != nil {
		return err
	}

	labels, err := c.Mounts.ReadTapeLabels(t.physical)
	if err != nil {
		return c.tapeWriteFailure(t, err)
	}

	if !labels.Labeled() || labels.Volume.ID != label {
		return c.tapeLabelMismatch(t)
	}

	summary.Name = t.name
	summary.Device = c.writtenOn(t.physical)

	s, data, err := c.fillSaveSet(cmd, summary, filter)
	if err != nil {
		return err
	}

	w := rms.TapeSaveSetWrite{
		Name:      t.name,
		Rewind:    cmd.Output.Rewind,
		Volume:    ansilabel.Volume1{ID: label, Version: ansilabel.StandardVersion},
		FileSet:   label,
		Blocks:    data,
		BlockSize: int(summary.BlockSize),
		Today:     c.today(),
	}

	if _, err := c.Mounts.WriteTapeSaveSet(t.physical, w); err != nil {
		return c.tapeWriteFailure(t, err)
	}

	return s.after(data)
}

// tapeWriteFailure is BACKUP's OPENOUT for a save set on t that can't be
// written, err the reason: the reel write-locked (SS$_WRITLCK) or the
// drive empty (SS$_MEDOFL). What VMS 7.1 says is unconfirmed.
func (c *Context) tapeWriteFailure(t backupTape, err error) error {
	var causes []uint32

	switch {
	case errors.Is(err, rms.ErrTapeWriteLocked):
		causes = []uint32{ssWRITLCK}
	case errors.Is(err, rms.ErrTapeNotLoaded):
		causes = []uint32{ssMedOfl}
	}

	if len(causes) == 0 {
		return err
	}

	return backupMessageWith(saveSetOpenOut, causes, t.physical+":"+t.name+";")
}
