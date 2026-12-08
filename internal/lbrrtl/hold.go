package lbrrtl

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// Holding a library open (subtask 11d, round 3b). A library is read whole
// when LBR$OPEN opens it and written back by LBR$CLOSE, but while it's
// open its file is held as VMS 7.1's LBRSHR held it (testdata/help90's
// LBR90X, cases 12 to 17): opened to update, no one else may read or
// write it; opened to read, others may read it but not write it.
//
//   - An open that conflicts with another process's hold waits until the
//     hold goes (X13 and X14 waited 76 seconds, until X12 closed WX, and
//     then opened it). The manual says LBR$OPEN retries every second for 30
//     seconds and then returns RMS$_FLK; VMS 7.1's in one image gave FLK
//     after 120 seconds, so govax waits up to 120 (openRetry; unconfirmed
//     for another process, whose holder never held it that long).
//   - An open that conflicts with the image's own hold can't succeed, and
//     is RMS$_FLK with the status value SS$_ACCONFLICT, the control index
//     gone (X15, X16, and round 3's case 31). VMS 7.1 took its 120 seconds
//     to say so; govax says so at once.
//   - Two opens to read share the file (X17).
//
// A hold is let go before the routines write the file (LBR$CLOSE, and
// LBR$FLUSH, which takes it again after), and at image rundown.
//
// LIBRARY takes the same hold on a library it changes (rms.UpdateHold), so
// a program's open library and a LIBRARY command wait for each other. A
// host library has no access to hold: one opened to update is held by a
// claim among the system's host file openers (rms.Session.HoldHostFile),
// as LIBRARY holds one, which a program's HFS$OPEN or EXE$OPEN of it sees
// too, and one opened to read isn't held (docs/planning/PHASE-155 -
// library updates.md; PHASE-156 - host file system library.md, subtask 7).

// openRetry is how long LBR$OPEN waits for another process's hold to go.
const openRetry = 120 * vmsdef.TicksPerSecond

// ssAccConflict is SS$_ACCONFLICT, a locked library's status value.
const ssAccConflict = 0x00000800

// holdLibrary holds the library c opens, at found: 0 and no error when
// it's held (or isn't to be: a host file opened to read), RMS$_FLK when it
// can't be, and
// corevms.ErrWait while it waits for another process's hold to go, after
// which LBR$OPEN runs again from its start.
func holdLibrary(env *corevms.Environment, c *control, n uint32, found rms.FileLocation) (uint32, error) {
	update := c.function == funcUpdate

	if env.Session == nil || (found.Host && !update) {
		c.holdUntil = 0

		return 0, nil
	}

	st := stateOf(env)

	// take holds the library, reporting whether another hold conflicts.
	take := func() (conflict bool) {
		if found.Host {
			h, err := env.Session.HoldHostFile(found)
			if err != nil {
				var locked *rms.LockedError

				return errors.As(err, &locked)
			}

			c.hostHeld = h

			return false
		}

		f, err := env.Session.HoldFile(found, update)
		if err != nil {
			return errors.Is(err, rms.ErrACPAccessConflict)
		}

		c.held = f

		return false
	}

	if !take() {
		// Held, or for another failure not held, as before holds.
		c.heldName, c.holdUntil = found.Name, 0

		return 0, nil
	}

	if st.holds(found.Name) || (c.holdUntil != 0 && env.Clock() >= c.holdUntil) {
		delete(st.controls, n)
		st.stv = ssAccConflict

		return rmsFLK, nil
	}

	if c.holdUntil == 0 {
		c.holdUntil = env.Clock() + openRetry
	}

	// The wait's test takes the hold and lets it go again: LBR$OPEN, run
	// again, reads the file before it holds it.
	return 0, env.WaitFor(func() bool {
		if take() {
			return false
		}

		c.release()

		return true
	}, c.holdUntil)
}

// holds reports whether one of the image's control indexes holds the file
// name names.
func (st *state) holds(name string) bool {
	for _, o := range st.controls {
		if (o.held != nil || o.hostHeld != nil) && strings.EqualFold(o.heldName, name) {
			return true
		}
	}

	return false
}

// release lets c's hold go.
func (c *control) release() {
	if c.held != nil {
		_ = c.held.Deaccess()
		c.held = nil
	}

	c.hostHeld.Release()
	c.hostHeld = nil
}

// Rundown lets every hold go at image rundown (corevms.ImageRundowner).
func (st *state) Rundown() {
	for _, c := range st.controls {
		c.release()
	}
}
