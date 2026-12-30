package console

import (
	"errors"
	"io"
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// The console's reading loop for input that isn't a terminal: a pipe, a
// file given as govax's standard input, or a test's script
// (docs/planning/PHASE-152 - one footing.md, D.4). Each line is read as
// it stands, with no prompt, no editing, and no echo, so that a script's
// transcript is its commands' output alone. A terminal's lines are
// RunDriven's.

// ErrReadInterrupted is what a read of the console's input returns when
// Ctrl/C or Ctrl/Y ends it before a line is finished. RunLines drops the
// line it was reading and reads the next.
var ErrReadInterrupted = errors.New("terminal read interrupted")

// The keys a line of input may hold that RunLines gives VMS's meanings.
const (
	keyCtrlC = 0x03
	keyCtrlZ = 0x1A
)

// LineHooks are what the front end gives RunLines beyond the input: both
// may be nil.
type LineHooks struct {
	// Stop reports whether govax is to end now (a signal asked it to):
	// asked before each line is read, and after each command.
	Stop func() bool

	// BeforeCommand is called before each line is run: the front end
	// forgets a Ctrl/C or Ctrl/Y that interrupted the last command.
	BeforeCommand func()
}

// RunLines reads and runs the lines of r until the session ends (LOGOUT,
// EXIT, or hooks.Stop) or r does. Each read takes one byte at a time, so
// that the lines after a command are left in r for what it reads: a
// procedure's INQUIRE reads the console's input too. h keeps the lines
// typed at DBG> and ASM>, as at a terminal; nil keeps none.
//
// A Ctrl/C byte drops the line being read. A Ctrl/Z byte is end of file
// at the prompt (EndOfFile) on an empty line; after some text, it ends
// the line, and the end of file is the next read's.
func (c *Console) RunLines(d *Dispatcher, r io.Reader, h PromptHistory, hooks LineHooks) {
	stop := func() bool { return hooks.Stop != nil && hooks.Stop() }

	var lines lineReader

	for c.Running() && !stop() {
		// Reading these lines never has the machine look at its events,
		// which is when it shows the host's reports.
		c.showHostReports()

		_, mode := c.PromptMode(d)

		// A command RECALL put back is the line's starting text.
		initial := ""
		if mode == "" {
			initial = c.TakeRecalled()
		}

		text, end, err := lines.read(r)

		switch {
		case err != nil && errors.Is(err, ErrReadInterrupted):
			d.CancelContinuation()

			continue

		case err != nil && text == "":
			return

		case end == keyCtrlC:
			d.CancelContinuation()

			continue

		case end == keyCtrlZ && text == "":
			d.CancelContinuation()
			c.EndOfFile(d)

			continue
		}

		line := initial + text

		if mode != "" && h != nil && strings.TrimSpace(line) != "" {
			h.Add(mode, line)
		}

		if hooks.BeforeCommand != nil {
			hooks.BeforeCommand()
		}

		// A command that has shown its own messages (RENAME) returns its
		// failure with the message inhibited.
		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			c.Printf("%s", c.FailureText(err))
		}
	}
}

// lineReader reads RunLines' lines, keeping the end of file a Ctrl/Z
// after a line's text leaves for the next read.
type lineReader struct {
	eofPending bool
}

// read reads one line from r, a byte at a time: its text, without the
// newline (or the carriage return and newline) that ended it, and the key
// that ended it, if it was Ctrl/C or Ctrl/Z, else 0. err is r's error,
// with whatever text came before it.
func (l *lineReader) read(r io.Reader) (text string, end byte, err error) {
	if l.eofPending {
		l.eofPending = false

		return "", keyCtrlZ, nil
	}

	var (
		line []byte
		b    [1]byte
	)

	for {
		n, err := r.Read(b[:])
		if n == 0 {
			if err == nil {
				continue
			}

			return string(line), 0, err
		}

		switch b[0] {
		case '\n':
			return strings.TrimSuffix(string(line), "\r"), 0, nil

		case keyCtrlC:
			return "", keyCtrlC, nil

		case keyCtrlZ:
			if len(line) > 0 {
				l.eofPending = true
			}

			return string(line), keyCtrlZ, nil
		}

		line = append(line, b[0])
	}
}
