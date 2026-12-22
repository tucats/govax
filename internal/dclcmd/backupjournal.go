package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// BACKUP/JOURNAL (docs/planning/PHASE-202 - image and incremental
// backup.md, subtask 6), as VMS 7.1's BACKUP did it (testdata/inc202's
// J01 and E01).
//
// A save with /JOURNAL[=file] records itself in the journal, BACKUP.BJL
// in the default directory unless the qualifier names one (its type BJL
// unless it gives one): the save set, its volume or volumes, and each
// file saved but directory files, by directory, in the order saved
// (internal/backup's journal.go has the format). The journal's highest
// version is appended to, in place; with none there, version 1 is made, a
// file of fixed-length 512-byte records. With /LOG the save first says
//
//	%BACKUP-I-JOURNAL, journaling to DUA1:[INC202]INC202.BJL;1
//
// BACKUP/LIST/JOURNAL[=file], with no input, lists the journal, on
// SYS$OUTPUT or into /LIST's file:
//
//	Listing of BACKUP journal
//	Journal file DUA1:[INC202]INC202.BJL;1 on 22-DEC-2026 06:51:04.83
//	(blank)
//	Save set J1.BCK created on 22-DEC-2026 06:50:55.09
//	Volume number 1, volume label FULL01
//	    [A]A1.TXT;1
//	    ...
//	(blank)
//	End of BACKUP journal
//
// The label is padded to 12 columns, "unknown" for a disk save set's; a
// file saved without its data has " file header only" after it. /SELECT
// and /EXCLUDE choose files, /SINCE and /BEFORE save sets by the time
// they were made, and a save set left with no files isn't listed. With an
// input, /LIST lists the save set and the journal is ignored.
//
// Unconfirmed: what a restore or a compare does with /JOURNAL (govax
// ignores it); the messages for a journal that can't be made, written,
// or read, and what a listing of a damaged journal shows (govax lists
// what it could read, then READERR).

// journalDefault is the journal's default name and type.
const journalDefault = "BACKUP.BJL"

// backupJournal is a save's journal, from the save's start to its end.
type backupJournal struct {
	c *Context

	// name is the journal's full name, for messages; loc its location.
	name string
	loc  rms.FileLocation

	// created is a journal the save made, held until it's written;
	// nil for one appended to.
	created *rms.SaveSetOutput

	w *backup.JournalWriter
}

// journalSpec is the journal file spec names, its defaults applied.
func (c *Context) journalSpec(spec string) string {
	if parsed, _, err := c.ContainerSession.Parse(spec, journalDefault, "", true, false); err == nil {
		return parsed.String()
	}

	return spec
}

// openJournal opens the save's journal before the save takes any file,
// summary the save set's summary and label its first volume's label ("" for
// a disk save set): the highest version found, or a new file made.
func (c *Context) openJournal(cmd BackupCommand, summary backup.Summary, label string) (*backupJournal, error) {
	s := c.ContainerSession
	spec := c.journalSpec(cmd.JournalFile)
	j := &backupJournal{c: c, w: backup.NewJournalWriter(summary.Name, summary.Date, label, 1)}

	loc, err := s.LocateOutput(spec, false)
	if err != nil {
		return nil, j.openFailure(err, spec)
	}

	switch found, _ := s.Search(spec); {
	case loc.Host:
		j.name, j.loc = loc.Name, loc
	case len(found) > 0:
		j.name, j.loc = found[0], rms.FileLocation{Name: found[0]}
	default:
		// A new journal extends by a block at a time (VMS 7.1's:
		// "Extend: 1", testdata/inc202's J01).
		out, err := s.CreateSaveSet(loc, rms.SaveSetOptions{BlockSize: 512, Extend: 1})
		if err != nil {
			return nil, j.openFailure(err, spec)
		}

		j.name, j.loc, j.created = out.Name, rms.FileLocation{Name: out.Name}, out
	}

	return j, nil
}

// saveJournal is a save's journal, opened (openJournal), or nil without
// /JOURNAL.
func (c *Context) saveJournal(cmd BackupCommand, summary backup.Summary, label string) (*backupJournal, error) {
	if !cmd.Journal {
		return nil, nil
	}

	return c.openJournal(cmd, summary, label)
}

// openFailure is a journal that can't be found or made: OPENOUT,
// severity F, over RMS's condition (unconfirmed: govax's choice, as for
// a save set that can't be made).
func (j *backupJournal) openFailure(err error, spec string) error {
	if lnmErr := logicalNameFailure(err); lnmErr != nil {
		return lnmErr
	}

	cond := j.c.ContainerSession.Condition(err, spec, journalDefault, true)

	return backupMessageWith(saveSetOpenOut, fileErrorCauses(err), cond.Name)
}

// file records a file saved, full its full name ("DUA2:[A]A1.TXT;1").
func (j *backupJournal) file(full string, headerOnly bool) {
	dir, name := journalName(full)
	j.w.File(dir, name, headerOnly)
}

// journalName is a file's directory, without brackets, and its name,
// type, and version, from its full name.
func journalName(full string) (dir, name string) {
	end := strings.LastIndexAny(full, "]>")
	if end < 0 {
		if i := strings.LastIndexByte(full, ':'); i >= 0 {
			return "", full[i+1:]
		}

		return "", full
	}

	start := strings.LastIndexAny(full[:end], "[<")

	return full[start+1 : end], full[end+1:]
}

// finish writes the save's session into the journal: a new journal's
// whole contents, or the end of one appended to. A journal that can't be
// written is WRITEERR with RMS's reason, its severity counted toward the
// command's status.
func (j *backupJournal) finish(s *backupSave) {
	data := j.w.Bytes()

	var err error

	if j.created != nil {
		err = j.created.Finish(data)
		j.created = nil
	} else {
		_, err = j.c.ContainerSession.AppendBytes(j.loc, data)
	}

	if err != nil {
		s.messageWith(vmsdef.BackupWriteErr, fileErrorCauses(err), j.name)
	}
}

// release lets a journal the save made go, unwritten, for a save that
// ended without its save set.
func (j *backupJournal) release() {
	if j.created != nil {
		j.created.Release()
		j.created = nil
	}
}

// listJournal is BACKUP/LIST/JOURNAL with no input: the journal's
// listing.
func (c *Context) listJournal(cmd BackupCommand) error {
	s := c.ContainerSession
	spec := c.journalSpec(cmd.JournalFile)

	failure := func(err error) error {
		if lnmErr := logicalNameFailure(err); lnmErr != nil {
			return lnmErr
		}

		// As a save set that can't be read is reported.
		cond := s.Condition(err, spec, journalDefault, false)

		return c.backupOpenFailure(&SaveSetOpenError{Name: cond.Name, Cause: err})
	}

	loc, err := s.Locate(spec, false)
	if err != nil {
		return failure(err)
	}

	data, found, err := s.ReadRawFile(loc)
	if err != nil {
		return failure(err)
	}

	name := found.Name
	if name == "" {
		name = loc.Name
	}

	sel, err := c.FileSelection(SelectionQualifiers{Since: cmd.Selection.Since, Before: cmd.Selection.Before})
	if err != nil {
		return err
	}

	choose := newBackupSelection(cmd.Select, cmd.Selection.Exclude)
	sets, readErr := backup.ReadJournal(data)

	l := &backupListing{c: c, toFile: cmd.ListFile != ""}
	l.line("Listing of BACKUP journal")
	l.line(fmt.Sprintf("Journal file %s on %s", name, journalTime(c.now())))

	for _, set := range sets {
		if sel.Since != 0 && set.Created < sel.Since || sel.Before != 0 && set.Created >= sel.Before {
			continue
		}

		listJournalSaveSet(l, set, choose)
	}

	l.line("")
	l.line("End of BACKUP journal\r\n")

	if err := l.flush(cmd.ListFile); err != nil {
		return err
	}

	if errors.Is(readErr, backup.ErrBadJournal) {
		c.Printf("%s\n", BackupLine(vmsdef.BackupReadErr, name))

		return vmserrors.InhibitMessage(vmserrors.ConditionError{
			Status: vmsdef.BackupReadErr | stsInhibitMsg,
			Text:   vmsdef.FormatMessage(vmsdef.BackupReadErr, name),
		})
	}

	// Success is %X10000001, as BACKUP's other ends give it (VMS 7.1:
	// testdata/inc202's J01).
	if c.SetStatus != nil {
		c.SetStatus(ssNormal | stsInhibitMsg)
	}

	return nil
}

// listJournalSaveSet lists one save set of a journal: a blank line, its
// name and time, and each volume's number and label and the files on it
// that choose takes; nothing when it takes none.
func listJournalSaveSet(l *backupListing, set *backup.JournalSaveSet, choose backupSelection) {
	var lines []string

	for _, v := range set.Volumes {
		var files []string

		for _, f := range v.Files {
			name := "[" + f.Directory + "]" + f.Name
			if _, ok := choose.selected(name); !ok {
				continue
			}

			if f.HeaderOnly {
				name += " file header only"
			}

			files = append(files, "    "+name)
		}

		if len(files) == 0 {
			continue
		}

		label := v.Label
		if label == "" {
			label = fmt.Sprintf("%-*s", backup.JournalLabelSize, "unknown")
		}

		lines = append(lines, fmt.Sprintf("Volume number %d, volume label %s", v.Number, label))
		lines = append(lines, files...)
	}

	if len(lines) == 0 {
		return
	}

	l.line("")
	l.line(fmt.Sprintf("Save set %s created on %s", set.Name, journalTime(set.Created)))

	for _, line := range lines {
		l.line(line)
	}
}

// journalTime is a time as a journal's listing shows it,
// "22-DEC-2026 06:50:55.09".
func journalTime(t uint64) string {
	text, _ := corevms.FormatTime(t, false)

	return text
}
