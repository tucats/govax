package dclcmd

import (
	"bytes"
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// BACKUP's copy and its compare of files with files (docs/planning/PHASE-202
// - image and incremental backup.md, subtask 11): neither specifier a
// save set. A copy is a save and a restore at once, as VMS 7.1's showed
// (testdata/inc202's C01 and C02). The input's files are saved into a
// save set held in memory, with what a save says of them as it reads
// them (NOBACKUP for a file marked NOBACKUP, whether or not /LOG is
// given), and then restored from it to the output, with what a restore
// says (CREDIR and CREATED, with /LOG). /RECORD's pass and /DELETE's come
// after, as a save's do:
//
//	%BACKUP-I-NOBACKUP, DUA2:[B]NOBAK.TXT;1 data not copied, file marked NOBACKUP
//	%BACKUP-S-CREDIR, created directory DUA1:[INC202.C02R]
//	%BACKUP-S-CREATED, created DUA1:[INC202.C02R]B1.TXT;1
//	...
//	%BACKUP-I-STARTRECORD, starting backup date recording pass
//
// The output is a restore's (restoreTarget): [dir] puts every file in
// dir, and [dir...] carries below dir the part of each file's directory
// that the input's "..." matched (unconfirmed: C02 copied to [dir]).
//
// With /IMAGE, the input volume is saved as an image save saves it, and
// restored onto the output disk, mounted foreign, as an image restore
// puts it back: NOBACKUP first, then CREATED for each file (C01).
//
// A compare of files with files (/COMPARE) saves the input's files in
// the same way, without NOBACKUP (unconfirmed), and holds each up against the file of its name in the
// output, as a compare of a save set does: COMPARED with /LOG, naming the
// output's file, and VERIFYERR for each block that differs (C02). With
// /IMAGE, the input volume's files are held up against the output volume
// mounted Files-11, as an image compare of a save set does (C01's
// MOUNTF11 for one mounted foreign).

// backupCopy is BACKUP's copy: files to files, or with /IMAGE a volume to
// a disk.
func (c *Context) backupCopy(cmd BackupCommand) error {
	s, in, err := c.saveInMemory(cmd)
	if err != nil {
		return err
	}

	r := &s.backupRestore

	if cmd.image != nil {
		err = c.imageRestoreFrom(cmd, in, r)
	} else {
		err = c.restoreFrom(cmd, in, r, c.copySelection(cmd))
	}

	if err != nil {
		return err
	}

	s.record()
	s.deleteSaved()

	return s.finish()
}

// backupCompareFiles is BACKUP/COMPARE of files with files, or with /IMAGE of a
// volume with a volume.
func (c *Context) backupCompareFiles(cmd BackupCommand) error {
	s, in, err := c.saveInMemory(cmd)
	if err != nil {
		return err
	}

	r := &s.backupRestore

	if cmd.image != nil {
		if err := c.imageCompareFrom(cmd, in, r); err != nil {
			return err
		}

		return s.finish()
	}

	target, err := c.restoreTarget(*cmd.Output)
	if denied := hostDenied(err); denied != nil {
		return backupMessageWith(vmsdef.BackupOpenIn, []uint32{rmsPRV}, denied.MessageName())
	}

	if err != nil {
		return FileFailure(err, cmd.Output.Text)
	}

	selected := c.copySelection(cmd)

	err = in.walkFiles(true, func(f *backup.File) {
		carried, _ := selected(f.Name)

		c.yieldPoint()

		r.compare(f, target.location(parseSavedName(f.Name), carried))
	}, nil, nil)
	if err != nil {
		return err
	}

	return s.finish()
}

// saveInMemory saves the command's input into a save set held in memory,
// as a save would, saying only what a save says whether or not /LOG is
// given: the first half of a copy or of a compare of files. It gives the
// save's progress, through which the rest reports, and the save set.
func (c *Context) saveInMemory(cmd BackupCommand) (*backupSave, *SaveSetInput, error) {
	summary, err := c.saveSummary(cmd, false)
	if err != nil {
		return nil, nil, err
	}

	filter, err := c.saveFilter(cmd)
	if err != nil {
		return nil, nil, err
	}

	quiet := cmd
	quiet.Log = false

	s, data, err := c.fillSaveSet(quiet, summary, filter, nil, nil)
	if err != nil {
		return nil, nil, err
	}

	s.cmd = cmd
	s.log = cmd.Log

	set, err := backup.Read(bytes.NewReader(data), int64(len(data)), backup.Options{})
	if err != nil {
		return nil, nil, err
	}

	name := strings.ToUpper(strings.TrimSpace(cmd.Input.Text))

	return s, &SaveSetInput{Name: name, Expanded: name, Set: set}, nil
}

// copySelection gives the part of a saved file's directory that a copy
// to [dir...] carries below dir: what the "..." of the input element it
// was found by matched, none for an element without one, and its whole
// directory for a file no element's pattern matches.
func (c *Context) copySelection(cmd BackupCommand) func(string) ([]string, bool) {
	var patterns []rms.NamePattern

	previous := ""

	for _, input := range cmd.Inputs {
		input = stickyDefaults(input, previous)
		previous = input

		expanded, err := c.ContainerSession.ExpandName(input)
		if err != nil {
			continue
		}

		_, rest, found := strings.Cut(expanded, ":")
		if !found {
			rest = expanded
		}

		patterns = append(patterns, rms.ParseNamePattern(rest))
	}

	return func(name string) ([]string, bool) {
		saved := parseSavedName(name)

		for _, p := range patterns {
			if carried, ok := match(p, saved); ok {
				return carried, true
			}
		}

		return saved.dirs, true
	}
}
