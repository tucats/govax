package consoledialog

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/logindialog"
)

// Line is the console's line as the dialog uses it.
type Line interface {
	// SetKeys gives the line the handlers of its keys and of its input's
	// end; the keys it holds go to keys at once.
	SetKeys(keys func([]byte), hangUp func())

	// Detach takes the handlers away: keys typed from now on are held
	// for the next SetKeys.
	Detach()

	// Unread puts keys back on the line, before those it holds.
	Unread(keys []byte)

	// Write writes to the far end.
	Write(p []byte) (int, error)
}

// Config is what the dialog is told by its caller.
type Config struct {
	// Announcement is SYS$ANNOUNCE's text now; RetryLimit and
	// RetryTimeout are LGI_RETRY_LIM and LGI_RETRY_TMO.
	Announcement func() string
	RetryLimit   int
	RetryTimeout time.Duration

	// Check checks a username and password (the console's rules,
	// through the break-in Checker); NeedsPassword, when not nil, says
	// whether a username is asked its password (an open account isn't).
	Check         func(username, password string) bool
	NeedsPassword func(username string) bool

	// Login posts a checked username's login at the console to the
	// machine, and returns nil once its session exists, or the refusal
	// (a corevms.LoginRefusal's text is told the terminal).
	Login func(username string) error

	// ShutDown asks for the system's shutdown: the line's input has
	// ended while the dialog had it.
	ShutDown func()

	// Waiting, when not nil, is called each time the dialog begins to
	// wait for a key with nothing left to do (Reading turns true), so
	// that a terminal script waiting for input looks again.
	Waiting func()
}

// Dialog is the console's login dialog and what it is told. Its methods
// but Run are safe to call from any goroutine; none of them waits for
// the dialog.
type Dialog struct {
	line Line
	cfg  Config

	// mu guards what the other goroutines leave for the dialog: the keys
	// typed, the messages, a release of the line, and the stop; and
	// whether the dialog waits for a key (reading).
	mu       sync.Mutex
	keys     []byte
	messages []string
	released bool
	column   int
	stopping bool
	reading  bool

	// wake wakes the dialog's goroutine; done is closed when it returns.
	wake chan struct{}
	done chan struct{}
}

// New makes the console's dialog on line; Run starts it.
func New(line Line, cfg Config) *Dialog {
	return &Dialog{line: line, cfg: cfg, wake: make(chan struct{}, 1), done: make(chan struct{})}
}

// poke wakes the dialog's goroutine.
func (c *Dialog) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// onKeys takes keys typed while the dialog has the line (the line's
// goroutine).
func (c *Dialog) onKeys(keys []byte) {
	c.mu.Lock()
	c.keys = append(c.keys, keys...)
	c.reading = false
	c.mu.Unlock()
	c.poke()
}

// onHangUp is the line's input ending while the dialog has it: the
// system shuts down (D.9).
func (c *Dialog) onHangUp() {
	if c.cfg.ShutDown != nil {
		c.cfg.ShutDown()
	}
}

// Released is the line given back by the session that ended
// (corevms.ReturnableLine), the cursor left at column.
func (c *Dialog) Released(column int) {
	c.mu.Lock()
	c.released, c.column = true, column
	c.reading = false
	c.mu.Unlock()
	c.poke()
}

// Write takes a message for the console while no one is logged in there
// (corevms.System.SetIdleConsole): shown by the dialog's goroutine, in
// order with what the dialog writes. It never waits.
func (c *Dialog) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.messages = append(c.messages, string(p))
	c.reading = false
	c.mu.Unlock()
	c.poke()

	return len(p), nil
}

// Reading reports whether the dialog has the line and waits for a key,
// with nothing typed, shown, or checked left to do: at the waiting
// line, `Username:`, or `Password:`.
func (c *Dialog) Reading() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.reading
}

// Stop ends the dialog once it has shown the messages left for it, and
// waits for it, a second at most.
func (c *Dialog) Stop() {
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
func (c *Dialog) take() (keys []byte, messages []string, released bool, column int, stopping bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	keys, messages, released, column, stopping = c.keys, c.messages, c.released, c.column, c.stopping
	c.keys, c.messages, c.released = nil, nil, false

	return keys, messages, released, column, stopping
}

// takeKeys returns the keys typed since the last take, and forgets them.
func (c *Dialog) takeKeys() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()

	keys := c.keys
	c.keys = nil

	return keys
}

// settle notes that the dialog, active or not, has done all it was left:
// with the line its own (active) and nothing new left meanwhile, it now
// waits for a key, and Config.Waiting is told.
func (c *Dialog) settle(active bool) {
	c.mu.Lock()
	was := c.reading
	c.reading = active && len(c.keys) == 0 && len(c.messages) == 0 && !c.released && !c.stopping
	now := c.reading
	c.mu.Unlock()

	if now && !was && c.cfg.Waiting != nil {
		c.cfg.Waiting()
	}
}

// newDialog is a fresh dialog, waiting, its cursor where the last left
// it (atStart).
func (c *Dialog) newDialog(atStart bool) *logindialog.Dialog {
	announcement := ""
	if c.cfg.Announcement != nil {
		announcement = c.cfg.Announcement()
	}

	d := logindialog.New(logindialog.Config{
		Announcement:  announcement,
		RetryLimit:    c.cfg.RetryLimit,
		RetryTimeout:  c.cfg.RetryTimeout,
		NeedsPassword: c.cfg.NeedsPassword,
	})
	d.SetLineStart(atStart)

	return d
}

// Run is the dialog's goroutine, until Stop. With active, the dialog has
// the line at once (no one was logged in at boot); otherwise a session
// has it until it gives it back.
func (c *Dialog) Run(active bool) {
	defer close(c.done)

	d := c.newDialog(true)
	if active {
		c.line.SetKeys(c.onKeys, c.onHangUp)
	}

	timer := time.NewTimer(time.Hour)
	defer timer.Stop()

	for {
		c.settle(active)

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
			// A dialog not yet started takes SYS$ANNOUNCE's text as it is
			// now, as VMS's reads it at the Return.
			if d.State() == logindialog.Idle {
				d = c.newDialog(d.LineStart())
			}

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
func (c *Dialog) checkStep(d *logindialog.Dialog, step logindialog.Step, after []byte) (*logindialog.Dialog, bool) {
	c.write(step)

	a := step.Check
	ok := c.cfg.Check != nil && c.cfg.Check(a.Username, a.Password) && !a.Abandoned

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
	c.line.Detach()
	c.line.Unread(append(after, c.takeKeys()...))

	var err error
	if c.cfg.Login != nil {
		err = c.cfg.Login(d.Username())
	} else {
		err = errors.New("no login")
	}

	if err != nil {
		c.write(d.Refuse(RefusalText(err), time.Now()))
		d = c.newDialog(d.LineStart())

		// The keys come back to the dialog.
		c.line.SetKeys(c.onKeys, c.onHangUp)

		return d, false
	}

	d.Verdict(true, time.Now())

	return d, true
}

// RefusalText is what a refused login at the console is told: the
// refusal's text, as a remote login is told it.
func RefusalText(err error) string {
	var refusal *corevms.LoginRefusal
	if errors.As(err, &refusal) {
		return refusal.Text
	}

	var le *corevms.LoginError
	if errors.As(err, &le) {
		return le.Shown()
	}

	return "%" + err.Error()
}

// write writes a step's output to the line.
func (c *Dialog) write(step logindialog.Step) {
	if len(step.Output) > 0 {
		_, _ = c.line.Write(slices.Clone(step.Output))
	}
}
