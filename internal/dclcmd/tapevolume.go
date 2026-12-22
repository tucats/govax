package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// A command's wait for a volume of a tape set (docs/planning/PHASE-200
// - RMS and DCL on tape.md, "Volume sets: the design", item 4): when an
// rms function a utility calls needs another volume, the TAPES operators
// are asked (corevms's TapeVolumeWait) and the command waits, the other
// processes running (Context.Wait), as an operator-assisted mount does;
// once the volume is there, the function is called again (a switch is a
// retry). A Ctrl/Y gives the request up; a forced exit ends it with the
// exit's status.

// errTapeVolumeCanceled is a wait for a tape volume a Ctrl/Y ended: the
// command ends with no message of its own.
var errTapeVolumeCanceled = errors.New("the wait for a tape volume was canceled")

// AwaitTapeVolume is rms.Session's AwaitTapeVolume for c's command:
// the operators asked for the volume need names, the command waiting
// until it is there (nil) or won't be (awaitTapeVolume's errors).
// Without a process, or a way to wait, it is need itself, the function's
// failure.
func (c *Context) AwaitTapeVolume(need *rms.TapeVolumeNeeded) error {
	if c.RTL == nil || c.Wait == nil {
		return need
	}

	return c.awaitTapeVolume(need)
}

// awaitTapeVolume asks the operators for the volume need names and waits
// until it is there (nil) or won't be: a *rms.TapeVolumeFailure (the
// operator aborted a REMOUNT, or the reel couldn't be read; in a
// single-user system, at once, since no one can answer), or
// errTapeVolumeCanceled, or a forced exit's status.
func (c *Context) awaitTapeVolume(need *rms.TapeVolumeNeeded) error {
	w := c.RTL.TapeVolume(need)

	if w.Unanswerable() {
		w.Cancel()

		return &rms.TapeVolumeFailure{Err: rms.ErrTapeVolumeAborted}
	}

	for {
		if done, err := w.Step(); done {
			if err != nil {
				return &rms.TapeVolumeFailure{Err: err}
			}

			return nil
		}

		// A reel the stacker loaded, refused, leaves a request that no
		// one may be able to answer either.
		if w.Unanswerable() {
			w.Cancel()

			return &rms.TapeVolumeFailure{Err: rms.ErrTapeVolumeAborted}
		}

		// A wait that ends with no answer (assistWait passed) goes on.
		_, interrupted := c.Wait(w.Ready, assistWait)

		switch {
		case interrupted && c.ForcedExit != nil:
			if st, forced := c.ForcedExit(); forced {
				w.Cancel()

				return c.tapeVolumeForced(st)
			}

			fallthrough
		case interrupted:
			w.Cancel()

			return errTapeVolumeCanceled
		}
	}
}

// tapeVolumeForced ends a wait for a tape volume a forced exit ended, as
// the exit ends the image on VMS (a batch job's STOP/QUEUE/ENTRY, which
// VMS 7.1's jobs waiting for a volume ended with "%JBC-F-JOBABORT, job
// aborted during execution", testdata/rms200b's R02 and X01): the
// exit's status shown, and the command failing with it, its message
// shown and $STATUS the status itself, as an assisted mount's (forced).
func (c *Context) tapeVolumeForced(status uint32) error {
	text := strings.TrimPrefix(ConditionLine(status), "-")
	c.Printf("%%%s\n", text)
	c.setStatus(status)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: status, Text: text})
}
