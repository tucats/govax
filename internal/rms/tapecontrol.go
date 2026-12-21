package rms

import "math"

// IO$_ACPCONTROL's tape functions (docs/planning/PHASE-199 - ANSI tape
// volumes.md, subtask 5), the I/O manual's FIB$W_CNTRLFUNC values for a
// magnetic tape: rewind to the beginning of the file or the volume,
// position at the end of the volume, space the file's blocks forward or
// back, and clear a serious exception. A file written and not yet given
// its trailers gets them before a rewind or a space moves the tape off
// its end: "the magtape ACP does not allow the reading of a file that
// has been written until one of three events occurs: the file is
// deaccessed, rewound, or backspaced." Where VMS 7.1 leaves the tape
// and what it says in the cases the manual doesn't give are
// testdata/ans199's to settle (unconfirmed until then).

// trailAndReturn gives f, if written, its trailer labels, and brings the
// tape back to the end of its data, before the tape mark that ends it:
// back over the two marks that end the volume and the trailers' mark,
// the trailer labels between.
func (f *TapeFile) trailAndReturn(u *TapeUnit) error {
	if f.trailed {
		return nil
	}

	if err := f.writeTrailers(u); err != nil {
		return err
	}

	for range 3 {
		if r, err := u.SkipRecords(-math.MaxInt32); err != nil || r.Outcome != TapeMark {
			return tapeFailure(r, err)
		}
	}

	return nil
}

// toDataStart brings the tape to the beginning of f's data, just past its
// header labels' tape mark.
func (f *TapeFile) toDataStart(u *TapeUnit) error {
	if err := seekFile(u, f.info.Index); err != nil {
		return err
	}

	if _, end, err := readHeaders(u); err != nil || end {
		if err == nil {
			err = ErrACPNoSuchFile
		}

		return err
	}

	f.blocks, f.atEnd = 0, false

	return nil
}

// TapeACPRewindFile is FIB$C_REWINDFIL: the tape at the beginning of the
// file accessed on device (f), given its trailers first if it was
// written; with no file accessed, at the header labels of the file the
// tape is at or before.
func (t *MountTable) TapeACPRewindFile(device string, f *TapeFile) error {
	_, acp, u, err := t.labeledMount(device)
	if err != nil {
		return err
	}

	if f == nil {
		if acp.open != nil {
			return ErrACPAccessConflict
		}

		return seekFile(u, acp.next)
	}

	if acp.open != f {
		return ErrACPNotMounted
	}

	if err := f.trailAndReturn(u); err != nil {
		return err
	}

	return f.toDataStart(u)
}

// TapeACPRewindVolume is FIB$C_REWINDVOL: the tape at its beginning, the
// first file the current position's. It is refused while a file is
// accessed on the volume (ErrTapeFileAccessed, VMS 7.1's SS$_FILALRACC,
// testdata/ans199's A06).
func (t *MountTable) TapeACPRewindVolume(device string) error {
	_, acp, u, err := t.labeledMount(device)
	if err != nil {
		return err
	}

	if acp.open != nil {
		return ErrTapeFileAccessed
	}

	if r := u.Rewind(); r.Outcome != TapeOK {
		return tapeFailure(r, nil)
	}

	acp.next = 1

	return nil
}

// TapeACPPositionEnd is FIB$C_POSEND: the tape at the end of the volume,
// between the two tape marks that end it, where a create at the current
// position writes a file after the last (in place of INITIALIZE's empty
// file when that is all the tape holds). It is refused while a file is
// accessed (ErrTapeFileAccessed, as REWINDVOL).
func (t *MountTable) TapeACPPositionEnd(device string) error {
	_, acp, u, err := t.labeledMount(device)
	if err != nil {
		return err
	}

	if acp.open != nil {
		return ErrTapeFileAccessed
	}

	files := 0
	empty := false

	last, _, err := scanFiles(u, 1, func(e tapeEntry) bool {
		files, empty = e.index, e.hdrs.empty()

		return false
	})
	if err != nil {
		return err
	}

	acp.next = last

	if files == 1 && empty {
		acp.next = 1

		return seekFile(u, 1)
	}

	return nil
}

// TapeACPSpace is FIB$C_SPACE: the tape moved n blocks through the data
// of the file accessed (f), forward for a positive n and back for a
// negative one, after its trailers if it was written. A move that would
// leave the data stops at its edge, the blocks moved returned with
// ErrACPEndOfFile past its end and ErrTapeBeginningOfFile before its
// beginning (VMS 7.1's SS$_ENDOFFILE and SS$_BEGOFFILE, testdata/ans199's
// A06); a space of 0 only lets a file written be read.
func (t *MountTable) TapeACPSpace(device string, f *TapeFile, n int) (int, error) {
	_, acp, u, err := t.labeledMount(device)
	if err != nil {
		return 0, err
	}

	if f == nil || acp.open != f {
		return 0, ErrACPNotMounted
	}

	if err := f.trailAndReturn(u); err != nil {
		return 0, err
	}

	// A read that met the data's tape mark left the tape past it.
	if f.atEnd {
		if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeMark {
			return 0, tapeFailure(r, err)
		}

		f.atEnd = false
	}

	switch {
	case n > 0:
		r, err := u.SkipRecords(n)
		if err != nil {
			return 0, err
		}

		switch r.Outcome {
		case TapeOK:
			f.blocks += r.Count

			return r.Count, nil
		case TapeMark:
			// Back before the mark, inside the data.
			moved := r.Count - 1
			f.blocks += moved

			if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeMark {
				return moved, tapeFailure(r, err)
			}

			return moved, ErrACPEndOfFile
		default:
			return 0, tapeFailure(r, nil)
		}
	case n < 0:
		want := -n
		short := want > f.blocks
		want = min(want, f.blocks)

		if want > 0 {
			r, err := u.SkipRecords(-want)
			if err != nil {
				return 0, err
			}

			if r.Outcome != TapeOK {
				return 0, tapeFailure(r, nil)
			}
		}

		f.blocks -= want

		if short {
			return -want, ErrTapeBeginningOfFile
		}

		return -want, nil
	}

	return 0, nil
}

// TapeACPClearException is FIB$C_CLSEREXCP: a serious exception cleared.
// govax's drive keeps none (a tape mark read or EOT met stops nothing
// after it), so it only checks the volume is mounted.
func (t *MountTable) TapeACPClearException(device string) error {
	_, _, _, err := t.labeledMount(device)

	return err
}
