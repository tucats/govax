package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/gopackages/app-cli/ui"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// Reports of the host's locks (docs/planning/PHASE-207 - container
// locking.md, Decisions 11 to 17), set up as govax starts.
//
// Every govax process names itself in a record beside each lock it takes
// (hostlock's holders.go), in the profile directory's "holders", which
// all of one user's govax processes share whatever their profiles. A
// session also has a Reporter (hostdiag), which its System uses to tell
// the console and the host log of a lock it was refused.
//
// The options --log and --log-file are gopackages'. "--log host" has the
// host log keep every lock taken and released, not only the refusals;
// --log-file names a file that gets the host log's lines as well.

// holdersDirectory is the records' directory, in the profile directory.
const holdersDirectory = "holders"

// hostLogger is gopackages' logger for the host log, "HOST".
var hostLogger int

// hostReports makes this session's reports; nil for a host command such as
// "govax tape", whose own error names the holder (holderError).
var hostReports *hostdiag.Reporter

// defineHostLogger makes "host" a name that --log takes. It comes before
// the command line is read.
func defineHostLogger() { hostLogger = ui.DefineLogger("HOST", false) }

// nameHostProcess says what the records of this process's locks say:
// command is the kind of command it runs.
func nameHostProcess(command string) {
	dir := rootOverride // a test's

	if dir == "" {
		var err error
		if dir, err = profileDirectory(); err != nil {
			return
		}
	}

	p := hostlock.Process{Directory: filepath.Join(dir, holdersDirectory), Profile: settings.ProfileName, Command: command}

	if ui.IsActive(hostLogger) {
		p.Trace = func(text string) { hostReports.Detail(text) }
	}

	hostlock.SetProcess(p)
}

// sessionCommand is the kind of session a run is, for its records.
func sessionCommand() string {
	switch {
	case multiuser.set:
		return "multiuser"
	case console.CommandLineString != "":
		return "command"
	}

	return "console"
}

// startHostReports sets up a session's reports, its host log in root. A
// one-shot command's are logged only, never shown. A long wait for a lock
// stops the machine, which shows the others, so it is written to errOut
// at once.
func startHostReports(root string, oneShot bool, errOut io.Writer) {
	also := func(line string) {
		if ui.CurrentLogFile() != "" {
			ui.WriteLog(hostLogger, "%s", line)
		}
	}

	r := &hostdiag.Reporter{Log: hostdiag.NewLog(filepath.Join(root, hostdiag.LogName), also),
		Profile: settings.ProfileName, LogOnly: oneShot}
	hostReports = r

	hostlock.OnLongWait(func(path string, holders []hostlock.Holder) {
		for _, line := range r.Waiting(path, holders) {
			// The terminal may be raw, where a line feed alone doesn't
			// return the cursor.
			fmt.Fprint(errOut, line, "\r\n")
		}
	})
}

// busyRoot is ROOTBUSY for the root at root, whose file at path is
// locked, with who holds it on the lines below. Whoever reads it is at
// the host, starting govax or changing its profiles.
func busyRoot(root, path string) error {
	return holderError(vmserrors.New(vmserrors.GOVAX_ROOTBUSY, rms.QuoteHost(root)), path)
}

// holderError is cause's message followed by who holds the file at path.
func holderError(cause error, path string) error {
	r := &hostdiag.Reporter{Profile: settings.ProfileName}

	return &heldError{cause: cause, text: strings.Join(append([]string{cause.Error()}, r.HolderLines(path)...), "\n")}
}

// lockedError is a host command's failure with the file at path: that
// another process has it, naming who, or err itself when that isn't why.
func lockedError(err error, path string) error {
	if !errors.Is(err, hostlock.ErrLocked) {
		return err
	}

	return holderError(fmt.Errorf("%s is %w", rms.QuoteHost(path), hostlock.ErrLocked), path)
}

// heldError is an error with its holders' lines.
type heldError struct {
	text  string
	cause error
}

func (e *heldError) Error() string { return e.text }
func (e *heldError) Unwrap() error { return e.cause }
