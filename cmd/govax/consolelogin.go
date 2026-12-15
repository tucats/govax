package main

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/logindialog"
)

// The console's login dialog (docs/planning/PHASE-185 - console
// logins.md, D.3 and D.4). In a multiuser system whose console is a
// terminal like the others (corevms.System.ConsoleReturns), the host
// terminal is OPA0:'s line for govax's whole run. While a session is
// logged in there, its keys go to the session's terminal driver; between
// sessions they go to this dialog, VMS's login dialog
// (internal/logindialog), which runs on a goroutine of its own, as the
// web listener's does:
//
//   - A Return starts the dialog; each username and password is checked
//     (check), and a login is posted to the machine (login), which
//     starts the session on OPA0:. The keys typed meanwhile go to the
//     session.
//   - A dialog that ends without a login leaves the line waiting, as at
//     a VMS console, for the next Return.
//   - When the session ends (its LOGOUT, a STOP), corevms gives the
//     line back (hostKeyLine.Release), with the keys typed ahead, and a
//     new dialog waits.
//   - What the console is sent while no one is logged in there (OPCOM,
//     a broadcast, the shutdown's lines) comes to the dialog
//     (corevms.System.SetIdleConsole) and is shown on rows of its own
//     (logindialog's Message).
//   - The host terminal's input ending shuts the system down (D.9).
//
// Nothing is written while the console waits (D.14).

// consoleDialog is the console's login dialog and what it is told. Its
// methods but run are safe to call from any goroutine; none of them
// waits for the dialog.
type consoleDialog struct {
	line *hostKeyLine

	// announcement is SYS$ANNOUNCE's text now; retryLimit and
	// retryTimeout are LGI_RETRY_LIM and LGI_RETRY_TMO.
	announcement func() string
	retryLimit   int
	retryTimeout time.Duration

	// check checks a username and password (the console's rules, through
	// the break-in Checker); needsPassword, when not nil, says whether a
	// username is asked its password (an open account isn't).
	check         func(username, password string) bool
	needsPassword func(username string) bool

	// login posts a checked username's login at the console to the
	// machine, and returns nil once its session exists, or the refusal.
	login func(username string) error

	// shutDown asks for the system's shutdown: the host terminal's input
	// has ended.
	shutDown func()

	// mu guards what the other goroutines leave for the dialog: the keys
	// typed, the messages, a release of the line, and the stop.
	mu       sync.Mutex
	keys     []byte
	messages []string
	released bool
	column   int
	stopping bool

	// wake wakes the dialog's goroutine; done is closed when it returns.
	wake chan struct{}
	done chan struct{}
}

// newConsoleDialog makes the console's dialog on line; run starts it.
func newConsoleDialog(line *hostKeyLine) *consoleDialog {
	return &consoleDialog{line: line, wake: make(chan struct{}, 1), done: make(chan struct{})}
}

// poke wakes the dialog's goroutine.
func (c *consoleDialog) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// onKeys takes keys typed while the dialog has the line (the line's
// goroutine).
func (c *consoleDialog) onKeys(keys []byte) {
	c.mu.Lock()
	c.keys = append(c.keys, keys...)
	c.mu.Unlock()
	c.poke()
}

// onHangUp is the host terminal's input ending while the dialog has the
// line: the system shuts down (D.9).
func (c *consoleDialog) onHangUp() {
	if c.shutDown != nil {
		c.shutDown()
	}
}

// onRelease is the line given back by the session that ended
// (hostKeyLine.Release), the cursor left at column.
func (c *consoleDialog) onRelease(column int) {
	c.mu.Lock()
	c.released, c.column = true, column
	c.mu.Unlock()
	c.poke()
}

// Write takes a message for the console while no one is logged in
// there (corevms.System.SetIdleConsole): shown by the dialog's
// goroutine, in order with what the dialog writes. It never waits.
func (c *consoleDialog) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.messages = append(c.messages, string(p))
	c.mu.Unlock()
	c.poke()

	return len(p), nil
}

// stop ends the dialog once it has shown the messages left for it, and
// waits for it, a second at most.
func (c *consoleDialog) stop() {
	c.mu.Lock()
	c.stopping = true
	c.mu.Unlock()
	c.poke()

	select {
	case <-c.done:
	case <-time.After(time.Second):
	}
}

// take returns what has been left for the dialog since the last take,
// and forgets it.
func (c *consoleDialog) take() (keys []byte, messages []string, released bool, column int, stopping bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	keys, messages, released, column, stopping = c.keys, c.messages, c.released, c.column, c.stopping
	c.keys, c.messages, c.released = nil, nil, false

	return keys, messages, released, column, stopping
}

// takeKeys returns the keys typed since the last take, and forgets them.
func (c *consoleDialog) takeKeys() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()

	keys := c.keys
	c.keys = nil

	return keys
}

// newDialog is a fresh dialog, waiting, its cursor where the last left
// it (atStart).
func (c *consoleDialog) newDialog(atStart bool) *logindialog.Dialog {
	announcement := ""
	if c.announcement != nil {
		announcement = c.announcement()
	}

	d := logindialog.New(logindialog.Config{
		Announcement:  announcement,
		RetryLimit:    c.retryLimit,
		RetryTimeout:  c.retryTimeout,
		NeedsPassword: c.needsPassword,
	})
	d.SetLineStart(atStart)

	return d
}

// run is the dialog's goroutine, until stop. With active, the dialog has
// the line at once (no one was logged in at boot); otherwise a session
// has it until it gives it back.
func (c *consoleDialog) run(active bool) {
	defer close(c.done)

	d := c.newDialog(true)
	if active {
		c.line.SetKeys(c.onKeys, c.onHangUp)
	}

	timer := time.NewTimer(time.Hour)
	defer timer.Stop()

	for {
		timer.Reset(time.Hour)

		if deadline := d.Deadline(); active && !deadline.IsZero() {
			timer.Reset(max(time.Until(deadline), time.Nanosecond))
		}

		select {
		case <-c.wake:
		case <-timer.C:
		}

		keys, messages, released, column, stopping := c.take()

		if released {
			// The session's end: a new dialog waits, the line's keys (the
			// session's type-ahead first) its own.
			active = true
			d = c.newDialog(column == 0)
			c.line.SetKeys(c.onKeys, c.onHangUp)
		}

		for _, m := range messages {
			c.write(d.Message(m))
		}

		if stopping {
			return
		}

		if !active {
			continue
		}

		c.write(d.Tick(time.Now()))

		if d.State() == logindialog.Ended {
			d = c.newDialog(d.LineStart())
		}

		for i, b := range keys {
			step := d.Key(b, time.Now())
			if step.Check == nil {
				c.write(step)

				if d.State() == logindialog.Ended {
					d = c.newDialog(d.LineStart())
				}

				continue
			}

			// A check: the keys after it are the dialog's to hold, or the
			// session's after a login.
			var loggedIn bool

			d, loggedIn = c.checkStep(d, step, keys[i+1:])
			if loggedIn {
				active = false
			}

			break
		}
	}
}

// checkStep writes the step that asks for a check, and checks it. On a
// login the line goes to the session, with the keys typed after the
// password (after, and any typed since), and it reports true. On a
// failure those keys go to the dialog, which drops them (as VMS does),
// and on a refusal of the login itself the dialog ends, the keys left
// for the next one. It returns the dialog that goes on: a new one when
// this one has ended.
func (c *consoleDialog) checkStep(d *logindialog.Dialog, step logindialog.Step, after []byte) (*logindialog.Dialog, bool) {
	c.write(step)

	a := step.Check
	ok := c.check != nil && c.check(a.Username, a.Password) && !a.Abandoned

	if !ok {
		now := time.Now()

		for _, b := range append(after, c.takeKeys()...) {
			d.Key(b, now)
		}

		c.write(d.Verdict(false, now))

		if d.State() == logindialog.Ended {
			return c.newDialog(d.LineStart()), false
		}

		return d, false
	}

	// The line stops giving its keys to the dialog, and the keys typed
	// after the password are put back on it, before those it holds, for
	// the session to read.
	c.line.detach()
	c.line.unread(append(after, c.takeKeys()...))

	if err := c.login(d.Username()); err != nil {
		c.write(d.Refuse(refusalText(err), time.Now()))
		d = c.newDialog(d.LineStart())

		// The keys come back to the dialog.
		c.line.SetKeys(c.onKeys, c.onHangUp)

		return d, false
	}

	d.Verdict(true, time.Now())

	return d, true
}

// refusalText is what a refused login at the console is told: the
// refusal's text, as a remote login is told it.
func refusalText(err error) string {
	var refusal *corevms.LoginRefusal
	if errors.As(err, &refusal) {
		return refusal.Text
	}

	return "%" + err.Error()
}

// write writes a step's output to the line.
func (c *consoleDialog) write(step logindialog.Step) {
	if len(step.Output) > 0 {
		_, _ = c.line.Write(slices.Clone(step.Output))
	}
}
