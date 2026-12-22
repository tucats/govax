package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// BACKUP/INCREMENTAL's restore (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 10): an incremental save set laid over
// the volume mounted Files-11 that the output names (rms's
// increstore.go, which has the rules). With /LOG each thing it does is
// shown in the save set's order, as VMS 7.1 showed them
// (testdata/inc202's R03, INC2.BCK after INC1.BCK):
//
//	%BACKUP-S-INCDELETE, deleted DUA3:[000000.C]C1.TXT;1
//	%BACKUP-S-INCDELETE, deleted DUA3:[000000]C.DIR;1
//	%BACKUP-S-CREATED, created DUA3:[A]NEW.TXT;1
//	%BACKUP-S-INCDELETE, deleted DUA3:[A.SUB]S1.TXT;1
//	%BACKUP-S-CREATED, created DUA3:[A.SUB]S2.TXT;1
//	%BACKUP-S-CREATED, created DUA3:[B]B1.TXT;1
//
// and CREDIR for a directory made ("created directory DUA3:[C]"). Without
// /LOG it says nothing (R04). A save set with nothing to do says nothing
// either: no NOFILES (unconfirmed). A file that can't be made is OPENOUT
// with the reason on the next line, and one that can't be deleted
// DELETEERR, and the restore goes on (both unconfirmed). Every file is
// given its saved owner, the manual's /BY_OWNER=ORIGINAL.
//
// The output must be a device and nothing more, and the input a save
// set, or the command ends with INCFILSPE (%X10A380CC), before the save
// set is read (R04, E01). /IMAGE with /INCREMENTAL is INCONQUALS (E01).
// A save set qualifier on the input (/REWIND) is taken (R04). The restore
// needs write access to the volume's INDEXF.SYS, as an image save does,
// or it ends with OPENOUT over NOPRIV, naming it (govax's message: the
// probe ran as SYSTEM).

// incrementalCommand checks an /INCREMENTAL command's qualifiers and
// specifiers. A listing takes /INCREMENTAL and ignores it (unconfirmed).
func incrementalCommand(cmd BackupCommand) error {
	if !cmd.Incremental || cmd.List {
		return nil
	}

	if cmd.Image {
		return backupMessage(vmsdef.BackupInconQuals, "/INCREMENTAL", "/IMAGE")
	}

	if !cmd.Input.SaveSet || len(cmd.Inputs) > 1 ||
		cmd.Output != nil && (cmd.Output.SaveSet || !deviceOnly(cmd.Output.Text)) {
		return backupMessage(vmsdef.BackupIncFilSpe)
	}

	return nil
}

// incrementalRestore is BACKUP/INCREMENTAL from a save set to a volume.
func (c *Context) incrementalRestore(cmd BackupCommand) error {
	shown := strings.ToUpper(strings.TrimSpace(cmd.Output.Text))

	physical, err := c.mountDevice(c.ResolveUnit(shown))
	if err == nil {
		if _, foreign := c.Mounts.ForeignDiskMounted(physical); foreign {
			return backupMessage(vmsdef.BackupMountF11, shown)
		}
	}

	target, err := c.restoreTarget(*cmd.Output)
	if err != nil {
		return backupParse(c.ContainerSession.Condition(err, shown, "", true))
	}

	inc, err := c.ContainerSession.BeginIncrementalRestore(target.device, shown)
	if denied, ok := rms.IsDenied(err); ok {
		return backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_NOPRIV"]}, denied.Name)
	}

	if errors.Is(err, rms.ErrACPWriteLocked) {
		return backupMessageWith(vmsdef.BackupOpenOut, []uint32{vmsdef.Symbols["SS$_WRITLCK"]}, shown)
	}

	if err != nil {
		return backupParse(c.ContainerSession.Condition(err, shown, "", true))
	}

	ins, err := c.saveSetInputs(cmd, false)
	if err != nil {
		return err
	}

	in := ins[0]

	r := &backupRestore{c: c, log: cmd.Log}
	r.note(in.warning)

	report := func(e rms.IncrementalEvent) {
		if !r.log {
			return
		}

		switch e.Kind {
		case rms.IncrementalDeleted:
			r.message(vmsdef.BackupIncDelete, e.Name)
		case rms.IncrementalCreatedDirectory:
			r.message(vmsdef.BackupCreDir, e.Name)
		case rms.IncrementalCreated:
			r.message(vmsdef.BackupCreated, e.Name)
		}
	}

	err = in.walkFiles(true, func(f *backup.File) {
		c.yieldPoint()

		// Every record counts, so no NOFILES follows (unconfirmed).
		r.files++

		if err := inc.Restore(f, report); err != nil {
			r.incrementalFailure(shown+f.Name, err)
		}
	}, nil, nil)

	if ferr := inc.Finish(); err == nil {
		err = ferr
	}

	if err != nil {
		return err
	}

	return r.finish(in)
}

// incrementalFailure reports what an incremental restore couldn't do:
// DELETEERR for a file it couldn't delete, OPENOUT for one it couldn't
// make, named as name, each with its reason on the next line.
func (r *backupRestore) incrementalFailure(name string, err error) {
	var deleting *rms.IncrementalDeleteError
	if errors.As(err, &deleting) {
		r.message(vmsdef.BackupDeleteErr, deleting.Name)
		r.c.Printf("%s\n", incrementalReason(deleting.Err, deleting.Name))

		return
	}

	r.openOutFailure(rms.FileLocation{Name: name}, err)
}

// incrementalReason is the line after DELETEERR: why the file stayed.
func incrementalReason(err error, name string) string {
	switch {
	case errors.Is(err, rms.ErrACPAccessConflict):
		return ConditionLine(vmsdef.Symbols["SS$_ACCONFLICT"])
	case isDeniedErr(err):
		return ConditionLine(vmsdef.Symbols["SS$_NOPRIV"])
	}

	return "-" + strings.TrimPrefix(FileFailure(err, name).Error(), "%")
}
