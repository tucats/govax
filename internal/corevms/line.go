package corevms

import (
	"io"
	"os/exec"
	"sync"
)

// Lines (docs/planning/PHASE-141 - multiuser.md, subtask 7).
//
// On VMS a terminal device is the far end of a line: a serial port to a
// VT100, a LAT or TELNET session. The terminal driver doesn't care which;
// it takes the characters that come in, sends the ones that go out, and
// hears when the line drops. govax's Terminal is the same: it talks to a
// Line, which is where its keys come from and its output goes. The host
// terminal govax was started at is one kind (cmd/govax's hostLine), a
// network connection will be another (the SSH listener the multiuser
// program adds), and a test's scripted line, VirtualLine, a third.
//
// A Line is used from two sides. The machine's goroutine reads and writes
// it, through the Terminal. The line's own goroutine (the one reading the
// host terminal or the connection) delivers keys into it, and then calls
// the wake-up it was given, so that a machine waiting idle for a key
// looks again at once (System.Wake).

// Line is the connection a Terminal talks to.
//
// Read reads the keys that have come, waiting for some if none has; a
// Line that can say whether a read would wait is also a TerminalSource
// (Ready), and a Terminal reads one only when it is ready, so that a
// process waiting for a line waits in the scheduler, not in Read. A Line
// that can't say (a script, a file) is read when a read comes, as it
// always has been. Read returns io.EOF once the line has hung up and
// what came before has been read.
//
// Write sends what is written to the terminal: echoes, prompts, a
// program's output.
type Line interface {
	io.Reader
	io.Writer

	// Size is the terminal's width and length in characters, as the far
	// end reports them, or 0, 0 when it doesn't.
	Size() (columns, rows int)

	// Type is the far end's name for its terminal type ("xterm-256color",
	// "vt100"), or "" when it gives none.
	Type() string

	// HangUp drops the line: reads end, and what is written is lost.
	HangUp()

	// SetWakeUp gives the line the function it calls, on its own
	// goroutine, when keys come or it hangs up. Nil for none.
	SetWakeUp(wake func())
}

// echoLine is a Line that can say whether its far end is a terminal that
// wants what is typed echoed: an SSH session without a pty isn't
// (docs/planning/PHASE-147 - SSH.md, Decision 7). A Line that can't say
// is echoed.
type echoLine interface {
	Echo() bool
}

// controllerLine is a Line that takes its unit from a terminal
// controller of its own: a browser's line names WebController
// (docs/planning/PHASE-179 - web terminal plan and server.md, Decision
// 6). A Line that doesn't say takes one of the units SetTerminalUnits
// makes.
type controllerLine interface {
	Controller() string
}

// hostProgramLine is a Line that can run a host program at its far end,
// the keys typed there the program's while it runs: an SSH session with a
// pty, on a pseudo-terminal it relays (docs/planning/PHASE-147 - SSH.md,
// Decision 10). CanRunHostProgram says whether it can now.
type hostProgramLine interface {
	CanRunHostProgram() bool
	RunHostProgram(cmd *exec.Cmd) error
}

// HostProgramRunner returns how a host program runs at t's line, its far
// end's terminal (hostProgramLine), or nil if the line can't run one. Any
// goroutine may call what it returns.
func (t *Terminal) HostProgramRunner() func(cmd *exec.Cmd) error {
	if l, ok := t.line.(hostProgramLine); ok && l.CanRunHostProgram() {
		return l.RunHostProgram
	}

	return nil
}

// streamLine is the Line a Terminal made from two host streams has
// (NewTerminal): its input and its output, either of which may be nil,
// with no size, type, or wake-up. Hanging it up ends its reads.
type streamLine struct {
	in  io.Reader
	out io.Writer

	mu   sync.Mutex
	hung bool
}

// sourceLine is streamLine for an input that is a TerminalSource: the
// line can say whether a read would wait.
type sourceLine struct{ *streamLine }

// Ready is the input's (TerminalSource), or true once hung up.
func (l sourceLine) Ready() bool { return l.hungUp() || l.in.(TerminalSource).Ready() }

// newStreamLine returns the Line of the streams in and out: one that is
// a TerminalSource when in is.
func newStreamLine(in io.Reader, out io.Writer) Line {
	l := &streamLine{in: in, out: out}

	if _, ok := in.(TerminalSource); ok {
		return sourceLine{l}
	}

	return l
}

func (l *streamLine) Read(p []byte) (int, error) {
	if l.in == nil || l.hungUp() {
		return 0, io.EOF
	}

	return l.in.Read(p)
}

func (l *streamLine) Write(p []byte) (int, error) {
	if l.out == nil || l.hungUp() {
		return len(p), nil
	}

	return l.out.Write(p)
}

func (l *streamLine) Size() (columns, rows int) { return 0, 0 }
func (l *streamLine) Type() string              { return "" }
func (l *streamLine) SetWakeUp(func())          {}

func (l *streamLine) HangUp() {
	l.mu.Lock()
	l.hung = true
	l.mu.Unlock()
}

func (l *streamLine) hungUp() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.hung
}

// VirtualLine is a scripted Line for tests (Decision 2 of the multiuser
// plan): the test types keys into it (Feed) and reads what the terminal
// wrote (Output), in its own process, on the instruction-count clock, so
// a run is the same each time. It is a TerminalSource: a read is ready
// when a key has been fed, or the line has hung up. A Read with nothing
// fed waits until something is, or the line hangs up.
type VirtualLine struct {
	mu      sync.Mutex
	changed *sync.Cond

	keys     []byte
	output   []byte
	hung     bool
	columns  int
	rows     int
	termType string
	wake     func()
	resized  bool // Resize was called since the last TakeResize

	// notify, if set, is called after output is written or the line hangs
	// up (SetNotify): a script engine's signal (ScriptTerminal).
	notify func()
}

// NewVirtualLine returns a virtual line whose far end is a terminal of
// type termType, columns wide and rows long.
func NewVirtualLine(termType string, columns, rows int) *VirtualLine {
	l := &VirtualLine{termType: termType, columns: columns, rows: rows}
	l.changed = sync.NewCond(&l.mu)

	return l
}

// Feed types keys at the far end, and calls the wake-up. Keys fed after
// the line hung up are lost.
func (l *VirtualLine) Feed(keys string) {
	l.mu.Lock()

	if !l.hung {
		l.keys = append(l.keys, keys...)
	}

	wake := l.wake

	l.changed.Broadcast()
	l.mu.Unlock()

	if wake != nil {
		wake()
	}
}

// Output is everything written to the line so far.
func (l *VirtualLine) Output() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return string(l.output)
}

// TakeOutput is Output, which it then forgets.
func (l *VirtualLine) TakeOutput() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	s := string(l.output)
	l.output = nil

	return s
}

// Resize says the far end's terminal is now columns wide and rows long,
// as an SSH client's window-change does: the machine gives the terminal
// its new width and page (TakeResize), and the wake-up is called so it
// does so at once.
func (l *VirtualLine) Resize(columns, rows int) {
	l.mu.Lock()
	l.columns, l.rows = columns, rows
	l.resized = true
	wake := l.wake
	l.mu.Unlock()

	if wake != nil {
		wake()
	}
}

// TakeResize reports whether Resize has been called since the last call.
func (l *VirtualLine) TakeResize() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	r := l.resized
	l.resized = false

	return r
}

// Read takes the keys fed and not yet read, waiting for some if none
// are: io.EOF once the line has hung up and they have all been read.
func (l *VirtualLine) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	for len(l.keys) == 0 && !l.hung {
		l.changed.Wait()
	}

	if len(l.keys) == 0 {
		return 0, io.EOF
	}

	n := copy(p, l.keys)
	l.keys = l.keys[n:]

	return n, nil
}

// Ready makes VirtualLine a TerminalSource: a key is waiting, or the
// line has hung up.
func (l *VirtualLine) Ready() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.keys) > 0 || l.hung
}

// Write records p as the terminal's output; after a hang-up it is lost.
func (l *VirtualLine) Write(p []byte) (int, error) {
	l.mu.Lock()

	if !l.hung {
		l.output = append(l.output, p...)
	}

	notify := l.notify
	l.mu.Unlock()

	if notify != nil {
		notify()
	}

	return len(p), nil
}

// OutputBytes is everything written to the line so far, as Output, but
// without copying it: the slice is the line's own, to be read and never
// changed. Output only grows (unless TakeOutput forgets it), so bytes once
// returned stay as they are.
func (l *VirtualLine) OutputBytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.output[:len(l.output):len(l.output)]
}

// SetNotify gives the function called, outside the line's lock, after
// output is written to the line and when it hangs up; nil removes it.
func (l *VirtualLine) SetNotify(notify func()) {
	l.mu.Lock()
	l.notify = notify
	l.mu.Unlock()
}

// Poke calls the notification SetNotify gave, as output would: something
// the far end watches has changed (a console's dialog begins to wait for
// a key).
func (l *VirtualLine) Poke() {
	l.mu.Lock()
	notify := l.notify
	l.mu.Unlock()

	if notify != nil {
		notify()
	}
}

// Size is the width and length NewVirtualLine or Resize gave.
func (l *VirtualLine) Size() (columns, rows int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.columns, l.rows
}

// Type is the terminal type NewVirtualLine gave.
func (l *VirtualLine) Type() string { return l.termType }

// HangUp drops the line: a read waiting ends, reads end with io.EOF once
// the keys fed are read, and the wake-up is called.
func (l *VirtualLine) HangUp() {
	l.mu.Lock()
	l.hung = true
	wake := l.wake
	notify := l.notify
	l.changed.Broadcast()
	l.mu.Unlock()

	if wake != nil {
		wake()
	}

	if notify != nil {
		notify()
	}
}

// HungUp reports whether the line has hung up.
func (l *VirtualLine) HungUp() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.hung
}

// SetWakeUp gives the line its wake-up.
func (l *VirtualLine) SetWakeUp(wake func()) {
	l.mu.Lock()
	l.wake = wake
	l.mu.Unlock()
}
