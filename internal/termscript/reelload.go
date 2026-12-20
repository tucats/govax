package termscript

import (
	"fmt"
	"strconv"
)

// ATTACH REEL and DETACH REEL: a reel put in a tape drive, and taken out,
// out of band (docs/planning/PHASE-198 - magtape driver.md, Decision 9).
// An operator at a VAX loads a drive by hand while a program waits for
// it, and a script must be able to do the same while the session's
// terminal is busy: MOUNT/FOREIGN of an empty drive waits for a reel and
// reads nothing in the meantime, so a command typed there to load one
// would wait behind it. simh's connection reaches its console with
// Ctrl/E, which the VAX never sees. govax's connection (TRANSPORT
// GOVAX) has these statements, which its terminal carries out in govax
// itself, as the host's own attach (--attach): nothing is typed, nothing
// is checked but the drive and the file, and no operator is told.
//
//	ATTACH REEL "MUA2:" "/path/to/reel.tap" WRITE
//	ATTACH REEL "MUA3:" "/path/to/short.tap" NOWRITE CAPACITY 1
//	DETACH REEL "MUA2:"
//
// NOWRITE puts the reel in write-locked, a reel without its write ring;
// CAPACITY m gives it an end of tape after m million bytes of its file
// (0 none), as SYSMAN's CONTAINER ATTACH/CAPACITY does. A Terminal that
// isn't a ReelLoader fails both statements.

// A ReelLoader is a Terminal whose system can load a tape drive itself,
// out of band (above): govax's (corevms.ScriptTerminal).
type ReelLoader interface {
	// AttachReel puts the reel file in the tape drive device,
	// write-locked if writeLocked, with capacity, in millions of bytes,
	// "" for the system's default. It returns when the reel is in the
	// drive, or why it can't be.
	AttachReel(device, file string, writeLocked bool, capacity string) error

	// DetachReel takes the reel out of the tape drive device, which must
	// have nothing mounted.
	DetachReel(device string) error
}

// attachReelDef and detachReelDef are the statements' rows.
var (
	attachReelDef = &stmtDef{words: []string{"ATTACH", "REEL"}, args: []argKind{argString, argString, argWord},
		choices: []string{"WRITE", "NOWRITE"}, quals: map[string]argKind{"CAPACITY": argNumber},
		run: func(s *Session, st *Statement) error {
			capacity := ""
			if v, ok := st.Quals["CAPACITY"]; ok {
				capacity = strconv.FormatFloat(v, 'f', -1, 64)
			}

			return s.AttachReel(st.Strings[0], st.Strings[1], st.Words[0] == "NOWRITE", capacity)
		}}
	detachReelDef = &stmtDef{words: []string{"DETACH", "REEL"}, args: []argKind{argString},
		run: func(s *Session, st *Statement) error {
			return s.DetachReel(st.Strings[0])
		}}
)

// AttachReel puts a reel in a tape drive out of band: ATTACH REEL. The
// device and file are in the key notation.
func (s *Session) AttachReel(device, file string, writeLocked bool, capacity string) error {
	s.begin(func() string {
		text := fmt.Sprintf("ATTACH REEL %s %s", quote(device), quote(file))
		if writeLocked {
			text += " NOWRITE"
		} else {
			text += " WRITE"
		}

		if capacity != "" {
			text += " CAPACITY " + capacity
		}

		return text
	})

	loader, ok := s.term.(ReelLoader)
	if !ok {
		return s.fail("this terminal can't load a tape drive itself (ATTACH REEL is govax's)")
	}

	dev, err := s.decode(device)
	if err != nil {
		return err
	}

	path, err := s.decode(file)
	if err != nil {
		return err
	}

	if err := loader.AttachReel(string(dev), string(path), writeLocked, capacity); err != nil {
		return s.fail(fmt.Sprintf("the reel %s can't be put in %s, %v", path, dev, err))
	}

	return nil
}

// DetachReel takes a reel out of a tape drive out of band: DETACH REEL.
func (s *Session) DetachReel(device string) error {
	s.begin(func() string { return "DETACH REEL " + quote(device) })

	loader, ok := s.term.(ReelLoader)
	if !ok {
		return s.fail("this terminal can't unload a tape drive itself (DETACH REEL is govax's)")
	}

	dev, err := s.decode(device)
	if err != nil {
		return err
	}

	if err := loader.DetachReel(string(dev)); err != nil {
		return s.fail(fmt.Sprintf("the reel can't be taken out of %s, %v", dev, err))
	}

	return nil
}
