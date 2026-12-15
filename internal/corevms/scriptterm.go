package corevms

import (
	"sync"
	"sync/atomic"
)

// ScriptTerminal is a driven virtual line as the far end a terminal
// script types at (docs/planning/PHASE-165 - terminal scripts.md,
// Decisions 8 and 9). It has the methods of internal/termscript's
// Terminal interface, which it satisfies without importing the package:
// cmd/govax's --script and internal/multitest give one to the script
// engine, which then drives the session on the line from a goroutine of
// its own while the machine runs on another.
//
// The engine asks it three kinds of question:
//
//   - what the line has been sent (Output), without waiting for the
//     terminal's output queue, so a long burst of output doesn't hold up a
//     script's timeouts;
//   - whether anything has changed (Changed), a channel closed when output
//     reaches the line, the line hangs up, the session ends, or the
//     machine begins to wait with nothing to run;
//   - whether the session waits for keys (WaitingForInput): the
//     terminal's read is armed with its prompt written, its output has all
//     been sent, and the machine waits in the host with no process to run
//     (System.Idle). Those three together are what make a script's capture
//     the same from run to run: the command before has finished all it
//     will do before the script types the next.
type ScriptTerminal struct {
	line *DrivenVirtualLine
	sys  atomic.Pointer[System]
	term atomic.Pointer[Terminal]

	mu      sync.Mutex
	changed chan struct{}
	ended   atomic.Bool

	// dialog, when set (SetDialog), is a console's login dialog on the
	// line, asked whether it waits for a key while no session has the
	// line.
	dialog atomic.Pointer[func() bool]
}

// SetDialog makes the line a console's whose sessions come and go
// (System.ConsoleReturns), with a login dialog between them
// (internal/consoledialog): WaitingForInput then asks the Terminal of
// whichever session has the line now (DrivenVirtualLine.Session), and
// while none has it, reading, the dialog's report that it waits for a
// key. The dialog's Config.Waiting should poke the line
// (VirtualLine.Poke), so that a script waiting for input looks again.
func (s *ScriptTerminal) SetDialog(reading func() bool) {
	s.dialog.Store(&reading)
	s.signal()
}

// NewScriptTerminal returns line as a script's terminal, and sets the
// line's notification to signal it (Close takes it away). sys, if not
// nil, is the System whose Terminal drives the line (Attach). Until both
// it and the Terminal are known, the session isn't waiting for input.
func NewScriptTerminal(sys *System, line *DrivenVirtualLine) *ScriptTerminal {
	s := &ScriptTerminal{line: line, changed: make(chan struct{})}

	line.SetNotify(s.signal)

	if sys != nil {
		s.Attach(sys, nil)
	}

	return s
}

// Attach gives the System that drives the line and its Terminal on it,
// whose read WaitingForInput looks at (process 1's, for the console's
// line), and moves the idle notification to that System. cmd/govax
// attaches once the console has booted, since STARTUP.COM's
// INITIALIZE/MEMORY makes a new System and process 1. A nil t leaves the
// Terminal as it was.
func (s *ScriptTerminal) Attach(sys *System, t *Terminal) {
	if old := s.sys.Swap(sys); old != nil && old != sys {
		old.SetIdleNotify(nil)
	}

	sys.SetIdleNotify(s.signal)

	if t != nil {
		s.term.Store(t)
	}

	s.signal()
}

// SetTerminal gives the Terminal on the line, as Attach does.
func (s *ScriptTerminal) SetTerminal(t *Terminal) {
	s.term.Store(t)
	s.signal()
}

// Close takes away the notifications NewScriptTerminal and Attach set.
func (s *ScriptTerminal) Close() {
	s.line.SetNotify(nil)

	if sys := s.sys.Load(); sys != nil {
		sys.SetIdleNotify(nil)
	}
}

// signal closes the channel Changed gave, and makes a new one.
func (s *ScriptTerminal) signal() {
	s.mu.Lock()
	close(s.changed)
	s.changed = make(chan struct{})
	s.mu.Unlock()
}

// Feed types keys at the line.
//
// The machine isn't idle from here until it has taken the keys and waits
// again: its idle flag, set when it began to wait, is cleared first, so
// that a WAIT INPUT just after a key (a Ctrl/C at a read that stays
// armed until the key is acted on) isn't met by the wait the key ends.
func (s *ScriptTerminal) Feed(keys []byte) {
	if sys := s.sys.Load(); sys != nil {
		sys.idleNow.Store(false)
	}

	s.line.Feed(string(keys))
}

// Output is everything the line has been sent so far, not copied: the
// caller reads it and never changes it.
func (s *ScriptTerminal) Output() []byte { return s.line.OutputBytes() }

// Changed returns a channel closed at the next change (the type's
// comment).
func (s *ScriptTerminal) Changed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.changed
}

// WaitingForInput reports that the session waits for keys (the type's
// comment).
func (s *ScriptTerminal) WaitingForInput() bool {
	t, sys := s.term.Load(), s.sys.Load()

	if reading := s.dialog.Load(); reading != nil {
		if sys == nil || s.Ended() {
			return false
		}

		if t = s.line.Session(); t == nil {
			return (*reading)() && sys.Idle()
		}
	}

	if t == nil || sys == nil || s.Ended() {
		return false
	}

	return t.ReadArmed() && t.OutputDrained() && sys.Idle()
}

// Ended reports that the session is over: End was called, or the line
// hung up.
func (s *ScriptTerminal) Ended() bool { return s.ended.Load() || s.line.HungUp() }

// End says the session is over without the line hanging up: the console's
// reading loop has returned (LOGOUT, EXIT). It first waits for the
// terminal's output queue to drain, so the session's last output (the
// echo of LOGOUT) is on the line before a script's WAIT END is met.
func (s *ScriptTerminal) End() {
	s.line.drained()
	s.ended.Store(true)
	s.signal()
}

// Resize says the far end's screen is now columns wide and rows long (a
// script's SET SIZE): the line reports the new size, and its terminal
// takes it as its width and page, as at an SSH client's window-change:
// the machine does so at its next look at its terminals (serviceResizes),
// or when a program asks the terminal's size.
func (s *ScriptTerminal) Resize(columns, rows int) error {
	s.line.Resize(columns, rows)
	s.signal()

	return nil
}

// HangUp hangs the line up, as a modem's drop would.
func (s *ScriptTerminal) HangUp() { s.line.HangUp() }
