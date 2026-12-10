package rms

import (
	"errors"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/volume"
)

// What SUBMIT asks of RMS (docs/planning/PHASE-98 - batch queues.md,
// subtask 7): the command procedures a job is to run. VMS's SUBMIT opens
// each file "as input" and hands the queue manager its name and file ID,
// so the job runs the file it was given even when a later version is made
// (the phase doc's A.1). A missing file is SUBMIT's OPENIN, naming the
// file as $PARSE expanded it:
//
//	%SUBMIT-F-OPENIN, error opening DUA1:[000000]NOSUCH98.COM; as input
//	-RMS-E-FNF, file not found

// JobFile is one file a job will run: its full name, with the device a
// concealed logical name hides ("_DUA0:[W159C]W159CB.COM;1" for
// SYS$SYSDEVICE:[W159C]W159CB.COM, as VMS 7.1's SHOW QUEUE/FULL showed it:
// testdata/what159's round 3), and its file ID. A name through a rooted
// logical name keeps the root's brackets ("_DUA0:[SYS0.][SYSMGR]A.COM;1"),
// as NAM$V_NOCONCEAL writes it (unconfirmed: the probe submitted no file so).
type JobFile struct {
	Name string
	ID   FileID

	// Directory is the file ID of its directory, the file header's back
	// link: $GETQUI's FILE_IDENTIFICATION gives it (NAM$W_DID's place).
	Directory FileID

	// Blocks is the file's size in blocks, its end-of-file block: what
	// SHOW QUEUE counts for a print job.
	Blocks int
}

// JobFiles finds the files spec names, ".COM" its default type, in
// $SEARCH's order: every match of a wildcard, each element of a search
// list. Each must be readable by the session's process. A spec that names
// none is a *DCLFileError with its expanded name (RMS$_FNF, or RMS$_DNF
// for a directory that isn't there); a file the process may not read is
// one with RMS$_PRV.
func (s *Session) JobFiles(spec string) ([]JobFile, error) {
	return s.JobFilesSelected(spec, FileSelection{})
}

// JobFilesSelected is JobFiles of the files sel, the file selection
// qualifiers, selects. A spec whose files sel all leaves out is the
// *DCLFileError of one that names none (unconfirmed:
// docs/planning/PHASE-139 - file selection qualifiers.md's probe); a file
// left out is never checked for read access. With /CONFIRM, each file is
// asked about first; a spec whose files were all passed over is no files
// and no error.
func (s *Session) JobFilesSelected(spec string, sel FileSelection) ([]JobFile, error) {
	return s.JobFilesFor(spec, ".COM", "SUBMIT", sel)
}

// JobFilesFor is JobFilesSelected with defaults of the command's own:
// PRINT's files have the default spec ".LIS" (or the type of the file
// before them, which the caller gives), and /CONFIRM's question names
// verb ("PRINT file").
func (s *Session) JobFilesFor(spec, defaults, verb string, sel FileSelection) ([]JobFile, error) {
	p, _, err := s.Parse(spec, defaults, "", true, false)
	if err != nil {
		return nil, err
	}

	expanded := p.String()

	var (
		files     []JobFile
		confirmed bool // a file was found and selected, if not taken
	)

	err = s.eachSpec(expanded, func(vol *volume.Volume, r resolvedSpec) error {
		matches, err := s.globChecked(vol, r.Spec)
		if _, denied := IsDenied(err); denied {
			return err
		}

		if err != nil {
			return &NotFoundError{Spec: expanded}
		}

		selected := 0
		taken := selectMatches(vol, matches, sel)

		for _, m := range taken {
			if (r.Spec.Name == "" && m.Name != "") || (r.Spec.Type == "" && m.Type != "") {
				continue
			}

			selected++

			name := r.shownFile(m)

			// /CONFIRM: a file passed over is not checked for access.
			if !sel.Confirm.Confirm(verb + " " + name) {
				continue
			}

			f, err := s.openChecked(vol, m, security.Read, name)
			if err != nil {
				return err
			}

			id := FileID{Num: m.Fid.Num, Seq: m.Fid.Seq, Rvn: m.Fid.Rvn, Nmx: m.Fid.Nmx}
			files = append(files, JobFile{
				Name: r.name.physicalFile(m.Dirs, m.ShortName(';')), ID: id, Blocks: int(f.UsedBlocks()),
				Directory: fileIDFrom(f.Header.Backlink),
			})
		}

		if selected == 0 {
			return &NotFoundError{Spec: expanded, LeftOut: len(matches) > 0 && len(taken) == 0}
		}

		confirmed = true

		return nil
	})

	var notFound *NotFoundError

	switch {
	case len(files) > 0 && err == nil:
		return files, nil
	case confirmed && err == nil:
		// Every file found was passed over at /CONFIRM's question.
		return nil, nil
	case errors.As(err, &notFound) && notFound.LeftOut:
		// Files found, every one left out by the selection: none taken
		// from this element, as none from /CONFIRM's (the job fails
		// only if no element gives one: corevms.ErrNoFileSelected).
		return nil, nil
	case err == nil || errors.As(err, &notFound) || isNotFound(err):
		return nil, s.NotFound(expanded)
	}

	if e := s.DeniedFileError(err, expanded, false); e != nil {
		return nil, e
	}

	return nil, err
}
