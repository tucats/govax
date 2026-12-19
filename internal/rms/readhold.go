package rms

import (
	"errors"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/ods2/filespec"
)

// A whole-file reader is one of the file's openers while it reads
// (docs/planning/PHASE-155 - library updates.md, decisions 8 to 10).
//
// A DCL command in Go reads a file whole (MACRO its source, LINK its
// objects, @ a procedure, RUN an image with paging off, COPY its input).
// On VMS each of those utilities opens the file with RMS, as a reader
// asking to GET records, and RMS arbitrates the open against the file's
// other openers by the File Applications guide's sharing rules
// (sharing.go): an opener that keeps readers out (a creator, DCL's
// OPEN/WRITE, OPEN/READ/WRITE, an LBR$OPEN to update) refuses it, as does
// a writer the reader doesn't share. VMS 7.1's utilities then failed at
// once with RMS$_FLK in their own messages (testdata/shr155).
//
// So a whole-file reader here takes what such an open takes, for as long
// as it reads: an opener claim (FAC=GET with the command's sharing) and a
// file system access (reading, denying others what the sharing doesn't
// let them do), the reader's hold, an ACPFile. It reads the file through
// the access's File, the one copy of the header its accessors share, and
// lets both go when it has read it. A conflict is a *LockedError naming
// the file found.
//
// The sharing is the command's, as VMS 7.1's showed it:
//
//   - ShareReaders (SHR=GET): COPY's input, and every other reader
//     (MACRO, LINK, @, RUN, LIBRARY's input, DIFFERENCES; unconfirmed
//     for all but COPY, which a writer sharing reading or writing
//     refused, testdata/shr155's W2 and W3).
//   - ShareAll (SHR=GET+PUT+UPD+DEL): TYPE and SEARCH, which read a file
//     a writer sharing reading had open (W2, W3).
//
// The same process is another opener: RMS arbitrates streams, not
// processes, so a command reading a file its own process has open to
// write with no sharing is refused, as VMS 7.3's TYPE was
// (testdata/dcl50's F9).

// ReaderSharing is what a whole-file reader lets other openers do with
// the file while it reads it (see above).
type ReaderSharing int

const (
	// ShareReaders lets others read the file, and no one write it:
	// SHR=GET, RMS's default for a reader.
	ShareReaders ReaderSharing = iota

	// ShareAll lets others read and write it: TYPE's and SEARCH's
	// SHR=GET+PUT+UPD+DEL.
	ShareAll
)

// shr is the FAB$B_SHR the sharing is.
func (r ReaderSharing) shr() byte {
	if r == ShareAll {
		return typeSharing
	}

	return shrGet
}

// hostOps is the sharing as the host file layer's operations.
func (r ReaderSharing) hostOps() hfs.Ops {
	return hfs.Ops(sharingOps(facGet, r.shr()))
}

// holdToRead takes a whole-file reader's hold (see above) on the file m
// on the volume mounted on device, with sharing shr: a *LockedError
// naming the file name if another opener's access or sharing conflicts.
// The caller reads the file through the hold's File and deaccesses it
// when done.
func (s *Session) holdToRead(device string, m filespec.Match, shr byte, name string) (*ACPFile, error) {
	fid := fileIDFrom(m.Fid)

	claim := s.Mounts.claimOpen(device, fid, facGet, shr, s.PID)
	if claim == nil {
		return nil, &LockedError{Name: name}
	}

	mode := accessMode(facGet, shr)

	a, err := s.Mounts.ACPAccessWith(device, fid, ACPAccessMode{NoRead: mode.NoRead, NoWrite: mode.NoWrite})
	if err != nil {
		claim.release()

		switch {
		case errors.Is(err, ErrACPAccessConflict):
			return nil, &LockedError{Name: name}
		case errors.Is(err, ErrACPNoSuchFile):
			// Deleted while another process has it open: gone, as
			// RMS's $OPEN finds it (RMS$_FNF).
			return nil, &NotFoundError{Spec: name}
		}

		return nil, err
	}

	a.claim = claim

	return a, nil
}

// releaseRead lets a reader's hold go; a nil hold is none.
func releaseRead(hold *ACPFile) {
	if hold != nil {
		_ = hold.Deaccess()
	}
}
