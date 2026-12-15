package corevms

import (
	"io"
	"slices"
)

// Logins at a multiuser system's console (docs/planning/PHASE-185 -
// console logins.md).
//
// In Phase 184's console the session logged in at OPA0: at boot lasts as
// long as the system: its LOGOUT is the system's shutdown. In this
// phase's, the console is a terminal like the others, as VMS's is: a
// session there logs out with LOGOUT's report, and OPA0: waits for the
// next Return, which starts VMS's login dialog. Anyone may log in there,
// any number of times while the system runs.
//
// The dialog isn't the machine's: like the web listener's, it runs on a
// goroutine of the front end's (cmd/govax's consolelogin.go), on the line
// the host terminal is. The machine's part is here:
//
//   - System.ConsoleReturns says the console is this phase's.
//   - When the console's session ends (its LOGOUT, a STOP, an abandoned
//     password change), its line isn't hung up, as a remote line is: it
//     is released (ReturnableLine), once what the session wrote has gone
//     out, with the keys typed ahead and where the cursor was left, and
//     the dialog takes it again. During a shutdown it hangs up as before.
//   - A dialog's login is posted to the machine (PostConsoleLogin), which
//     starts the session on its own goroutine, as PostLogin does for the
//     listeners.
//   - While no one is logged in at OPA0:, what the console is sent
//     (OPCOM's messages, a broadcast, SET DEBUG's trace, the shutdown's
//     last lines) goes to the idle console's writer (SetIdleConsole),
//     which the dialog shows on rows of its own.

// ReturnableLine is a Line that outlives the session on it: a multiuser
// system's console line (see above).
type ReturnableLine interface {
	Line

	// Release gives the line back once its session is over and what the
	// session wrote has gone out. The line stops giving its keys to the
	// Terminal first, holding any that come; then it calls finish, which
	// lets the Terminal go (it writes nothing more) and returns what was
	// typed ahead and not read, to go before the keys held, and the
	// column where the cursor was left (0 at the start of a row). Called
	// once, from the machine's goroutine or the Terminal's output
	// goroutine.
	Release(finish func() (typeAhead []byte, column int))
}

// returnsLine reports whether t's line is given back when its session
// ends, rather than hung up (see above): t is the console's, in a system
// whose console is this phase's, on a ReturnableLine, and the system
// isn't shutting down.
func (sys *System) returnsLine(t *Terminal) bool {
	if !sys.ConsoleReturns || t.device != sys.ConsoleDevice() || sys.ShutdownRequested() {
		return false
	}

	_, ok := t.line.(ReturnableLine)

	return ok
}

// endLine is the end of the line once the session on it is over and its
// output has gone (closeLine): released, when closeLine was asked to, or
// hung up.
func (d *drivenState) endLine(release bool) {
	r, ok := d.t.line.(ReturnableLine)
	if !release || !ok {
		d.t.line.HangUp()

		return
	}

	r.Release(func() ([]byte, int) {
		d.mu.Lock()
		typeAhead, column := slices.Clone(d.typeAhead), d.cursor.col
		d.typeAhead = nil
		d.mu.Unlock()

		// The driver lets the line go as a hang-up does, so that nothing
		// it still holds reaches the line, and nothing waits on it.
		d.hangUp()

		return typeAhead, column
	})
}

// ConsoleSession is the master of the session logged in at the console,
// OPA0:, or nil when no one is.
func (sys *System) ConsoleSession() *Environment {
	for _, env := range sys.sessions() {
		if sys.consoleSession(env) {
			return env
		}
	}

	return nil
}

// SetIdleConsole gives the System the writer of what the console is sent
// while no one is logged in there (see above): w is given each message,
// whole, its lines ended by newlines, and shows it on rows of its own.
// Nil for none: a console with no terminal, whose messages go to
// ConsoleLog.
func (sys *System) SetIdleConsole(w io.Writer) {
	if w == nil {
		sys.idleConsole = nil

		return
	}

	sys.idleConsole = &Terminal{device: sys.ConsoleDevice(), out: w}
}

// idleConsoleTerminal is the idle console as a Terminal that a broadcast
// or OPCOM can write to: its writer, given while no one is logged in at
// the console; nil while someone is, or when there is no writer.
func (sys *System) idleConsoleTerminal() *Terminal {
	if sys.idleConsole == nil || sys.ConsoleTerminal() != nil {
		return nil
	}

	return sys.idleConsole
}

// idleTerminalFor is the idle console's Terminal when device names the
// console and no one is logged in there, else nil: a broadcast or REPLY
// to OPA0: by name reaches it.
func (sys *System) idleTerminalFor(device string) *Terminal {
	if terminalName(device) != sys.ConsoleDevice() {
		return nil
	}

	return sys.idleConsoleTerminal()
}

// IdleConsoleWriter is the idle console's writer, or nil while someone
// is logged in at the console or there is no writer: for what process
// 1's DCL writes during a shutdown (SYSHUTDWN.COM's lines).
func (sys *System) IdleConsoleWriter() io.Writer {
	if t := sys.idleConsoleTerminal(); t != nil {
		return t.out
	}

	return nil
}

// WriteIdleConsole writes text, one or more lines, to the idle console,
// and reports whether there was one to take it (see above). For the
// shutdown's lines when no one is logged in at the console.
func (sys *System) WriteIdleConsole(text string) bool {
	t := sys.idleConsoleTerminal()
	if t == nil {
		return false
	}

	t.write(text + "\n")

	return true
}

// PostConsoleLogin asks the machine to run start, a login at the console
// (the console package's, which starts the session on the console's
// device), on the machine's goroutine, and waits for its answer: nil, or
// the refusal as a *LoginRefusal. It is refused with the shutdown's
// notice once the system is shutting down. Any goroutine may call it but
// the machine's, which serves it.
func (sys *System) PostConsoleLogin(start func() error) error {
	return sys.post(&loginRequest{start: start, done: make(chan error, 1)})
}
