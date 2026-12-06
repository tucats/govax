package rms

import "github.com/tucats/ods2/volume"

// Yield points inside a long DCL command (docs/planning/PHASE-146 - commands
// in Go.md, Decision 2).
//
// A DCL command is Go, and nothing else runs while it does, so a command
// that loops over many files or blocks gives the machine up now and then,
// at a yield point between two whole operations (dclshell's cmdyield.go).
// Some of those loops are RMS's own: a wildcard COPY, DELETE, or RENAME,
// and the blocks or records of one large file. While a DCL command that
// wants them runs, the Session holds its yield point (Yielding), and those
// loops call it.
//
// Another process may change a volume while the command has given the
// machine up. What a loop holds across a yield point must stay valid: the
// volume's storage bitmaps are shared by everyone who uses the volume, and
// a file the command is writing is its own. A directory is not: its header
// (its size and where its blocks are) is read when it is opened, and
// another process adding to the directory may move it on. So a loop that
// holds a directory opens it again after a yield point that gave the
// machine up.

// yieldBlocks is how many blocks, or records, a loop over one file reads
// or writes between two of its yield points.
const yieldBlocks = 128

// Yielding makes point the session's yield point (see above) until restore
// is called. point reports whether it gave the machine up. The session's
// process runs nothing else meanwhile, so no other caller of the session
// meets it.
func (s *Session) Yielding(point func() bool) (restore func()) {
	saved := s.yield
	s.yield = point

	return func() { s.yield = saved }
}

// yieldPoint is a yield point of a loop of RMS's: it reports whether the
// machine was given up meanwhile.
func (s *Session) yieldPoint() bool {
	if s == nil || s.yield == nil {
		return false
	}

	return s.yield()
}

// blockYields is a loop over the blocks or records of one file: tick is
// called for each, and every yieldBlocks of them it is a yield point.
// yielded reports whether any of them gave the machine up.
type blockYields struct {
	s       *Session
	n       int
	yielded bool
}

// tick counts one block or record (see blockYields). A nil blockYields
// counts nothing.
func (y *blockYields) tick() {
	if y == nil || y.s == nil || y.s.yield == nil {
		return
	}

	y.n++
	if y.n%yieldBlocks == 0 && y.s.yieldPoint() {
		y.yielded = true
	}
}

// blocks returns a blockYields for one file's loop, nil when the session
// has no yield point.
func (s *Session) blocks() *blockYields {
	if s == nil || s.yield == nil {
		return nil
	}

	return &blockYields{s: s}
}

// gaveUp reports whether y's loop gave the machine up.
func (y *blockYields) gaveUp() bool { return y != nil && y.yielded }

// reopenDirectory opens *dir, a directory on vol, again from its file ID,
// after a yield point that gave the machine up (see above).
func reopenDirectory(vol *volume.Volume, dir **volume.Directory) error {
	d := *dir
	if d == nil || d.File == nil {
		return nil
	}

	fresh, err := vol.OpenDirectory(d.Header.Fid)
	if err != nil {
		return err
	}

	*dir = fresh

	return nil
}
