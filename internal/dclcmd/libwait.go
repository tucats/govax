package dclcmd

import (
	"errors"
	"strings"
	"time"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// Waiting for a library another process has (docs/planning/PHASE-155 -
// library updates.md).
//
// On VMS, LIBRARIAN and LINK open a library with the LBR$ routines, and
// LBR$OPEN of a library another process has open in a way that excludes
// it doesn't fail at once: it tries again, about once a second, for two
// minutes, and then fails with RMS$_FLK. VMS 7.1 showed it for each
// (testdata/lbr155): LIBRARIAN waited for a program's LBR$OPEN to update
// (H01, H02) or to read (H06), and for DCL's OPEN/READ/WRITE (H07); LINK
// waited for an object library held to update (H05). A reader shares the
// library with other readers at once (H06).
//
// govax's commands read a library whole (and LIBRARY writes it back
// whole), so the open is a read: LIBRARY's of a library it changes holds
// it for update (library.go's holdLibrary), and a reader's is refused
// while another process holds the library to update (readLibrary). A
// refusal is a *rms.LockedError, which waitForLibrary waits out.

// libraryWait is how long a command waits for another process to let a
// library go before it gives up with RMS$_FLK: VMS 7.1's, two minutes
// (testdata/lbr155's H02, H05, and H06 gave up after 121 to 122 seconds,
// as LBR$OPEN did in testdata/help90's LBR90X).
var libraryWait = 120 * time.Second

// SetLibraryWait makes the commands' wait for a library d, not VMS's two
// minutes, until the function it returns is called: for a test that
// replays VMS's waits (and the wait's end) faster.
func SetLibraryWait(d time.Duration) (restore func()) {
	was := libraryWait
	libraryWait = d

	return func() { libraryWait = was }
}

// errLibraryInterrupted is a wait for a library that a Ctrl/Y or Ctrl/C
// ended, the command to end with it (waitForLibrary).
var errLibraryInterrupted = errors.New("the wait for the library was interrupted")

// waitForLibrary opens a library by try, which reports the file it found:
// while another process has the library (a *rms.LockedError from try),
// it waits (Context.Wait) for free to report that the file found may be
// tried again, and tries again, for up to libraryWait in all. It returns
// try's last error: a *rms.LockedError when the time is up, or at once
// where the command can't wait, and errLibraryInterrupted when a Ctrl/Y
// or Ctrl/C typed during the wait ended it.
func (c *Context) waitForLibrary(try func() (rms.FileLocation, error), free func(rms.FileLocation) bool) (rms.FileLocation, error) {
	deadline := time.Now().Add(libraryWait)

	for {
		found, err := try()

		var locked *rms.LockedError
		if !errors.As(err, &locked) {
			return found, err
		}

		left := time.Until(deadline)
		if c.Wait == nil || left <= 0 {
			return found, err
		}

		waited, interrupted := c.Wait(func() bool { return free(found) }, left)

		switch {
		case interrupted:
			return found, errLibraryInterrupted
		case !waited:
			return found, err
		}
	}
}

// readLibrary reads the library at loc for a command that only reads it
// (LINK, LIBRARY/LIST), as LBR$OPEN to read opens one: while another
// process holds it to update, the command waits its turn
// (waitForLibrary). Its errors are waitForLibrary's and ReadRawFile's;
// libraryOpenFailure makes them the command's.
func (c *Context) readLibrary(loc rms.FileLocation) ([]byte, rms.FileLocation, error) {
	s := c.ContainerSession

	var data []byte

	found, err := c.waitForLibrary(func() (rms.FileLocation, error) {
		d, found, err := s.ReadShared(loc)
		data = d

		return found, err
	}, s.ReadFree)

	return data, found, err
}

// rmsFLK is RMS$_FLK, "file currently locked by another user".
var rmsFLK = vmsdef.Symbols["RMS$_FLK"]

// ssControlY is SS$_CONTROLY, the status of a command a Ctrl/Y ended.
var ssControlY = vmsdef.Symbols["SS$_CONTROLY"]

// libraryOpenFailure is err, an open of the library at spec that failed
// (waitForLibrary), as the command whose message prefix is prefix
// ("LIBRAR-F", "LINK-F") and whose OPENIN is openIn reports it. A library
// another process had is OPENIN over RMS$_FLK, as VMS 7.1's were
// (testdata/lbr155):
//
//	%LINK-F-OPENIN, error opening SYS$SYSDEVICE:[L155]L155O.OLB;1 as input
//	-RMS-E-FLK, file currently locked by another user
//
// with $STATUS OPENIN, its message shown; bare names the library without
// its version number ("L155.TLB;"). A wait a Ctrl/Y ended is the
// command's end with no message, $STATUS SS$_CONTROLY, as an image a
// Ctrl/Y ends. Any other error is FileFailure's.
func libraryOpenFailure(err error, prefix string, openIn uint32, spec string, bare bool) error {
	var locked *rms.LockedError

	switch {
	case errors.Is(err, errLibraryInterrupted):
		return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: ssControlY, Text: prefix})
	case !errors.As(err, &locked):
		return FileFailure(err, spec)
	}

	name := locked.Name
	if i := strings.LastIndexByte(name, ';'); bare && i >= 0 {
		name = name[:i+1]
	}

	return vmserrors.ConditionError{
		Status: openIn | stsInhibitMsg,
		Text:   prefix + "-OPENIN, error opening " + name + " as input\n" + ConditionLine(rmsFLK),
	}
}
