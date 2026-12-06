//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Windows console, made to behave for govax as a Unix terminal does
// (docs/planning/PHASE-118 - Windows terminal.md). The rule that makes it
// work: nothing ever waits in a read of the console while its mode
// changes. A console read (ReadConsoleW, what os.Stdin's Read becomes) is
// started under one mode and goes on under it, line input and all, even
// after the mode changes; govax's pump starts its next read as soon as
// the last one ends, so readline's switches to raw mode and back came
// under a waiting read, and the keys typed at a prompt weren't echoed
// until Return.
//
// So the console's mode is set once, when govax starts (vmsTerminalMode),
// and left alone until govax ends or a host program borrows the terminal
// (hostMode). It is raw the whole time: no line input, no echo, no
// CTRL/C processing. What a cooked terminal would do for a program's read
// (echo, editing, Return) is govax's line discipline (linediscipline.go),
// over the reader here. And the reader (terminalInput) reads key events
// (ReadConsoleInputW) only after a wait that takes nothing
// (WaitForMultipleObjects on the console's input handle, which is
// signaled while input is waiting), as select(2) is used on Unix, so it
// can stop for a host program and be woken without a key.

// The console functions golang.org/x/sys/windows doesn't have.
var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procReadConsoleInputW = kernel32.NewProc("ReadConsoleInputW")
)

// keyEventType is INPUT_RECORD's EventType for a key; the others (mouse,
// window size, menu, focus) are dropped.
const keyEventType = 0x0001

// inputRecord is the console's INPUT_RECORD: an event type, then a union
// of the event records, 4-byte aligned, the largest 16 bytes.
type inputRecord struct {
	eventType uint16
	_         uint16
	event     [16]byte
}

// keyEventRecord is KEY_EVENT_RECORD, the union's member for a key.
type keyEventRecord struct {
	keyDown         int32
	repeatCount     uint16
	virtualKeyCode  uint16
	virtualScanCode uint16
	unicodeChar     uint16
	controlKeyState uint32
}

// key returns a key event record as a consoleKey.
func (r *inputRecord) key() consoleKey {
	k := (*keyEventRecord)(unsafe.Pointer(&r.event[0]))

	return consoleKey{
		Down:       k.keyDown != 0,
		Repeat:     k.repeatCount,
		VirtualKey: k.virtualKeyCode,
		Char:       k.unicodeChar,
		State:      k.controlKeyState,
	}
}

// govaxInputMode is the console input mode govax runs with, from the mode
// it found: no line input, echo, or CTRL/C processing (the line discipline
// and the pump do those), no mouse or window events (dropped anyway), and
// the VT input govax's readline turns on itself (vtInput: false where the
// console refuses it, a Windows older than 10's 1607).
func govaxInputMode(found uint32, vtInput bool) uint32 {
	mode := found &^ (windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT |
		windows.ENABLE_MOUSE_INPUT | windows.ENABLE_WINDOW_INPUT)

	if vtInput {
		mode |= windows.ENABLE_VIRTUAL_TERMINAL_INPUT
	}

	return mode
}

// vmsTerminalMode sets the console on fd (os.Stdin's handle) to govax's
// mode for the session: raw input (govaxInputMode), and the output's VT
// processing, so the escape sequences readline writes are carried out. It
// returns a func that puts both back as they were (safe to call more than
// once), and false, with nothing changed, if fd isn't a console. hostMode
// gives a host program the console as govax found it, until the func it
// returns sets govax's mode again.
func vmsTerminalMode(fd int) (restore func(), hostMode func() (back func()), ok bool) {
	unchanged := func() (back func()) { return func() {} }
	in := windows.Handle(fd)

	var savedIn uint32
	if err := windows.GetConsoleMode(in, &savedIn); err != nil {
		return func() {}, unchanged, false
	}

	govaxIn := govaxInputMode(savedIn, true)
	if windows.SetConsoleMode(in, govaxIn) != nil {
		govaxIn = govaxInputMode(savedIn, false)
		if windows.SetConsoleMode(in, govaxIn) != nil {
			return func() {}, unchanged, false
		}
	}

	// The output, if it is a console too (not redirected to a file).
	out := windows.Handle(os.Stdout.Fd())

	var savedOut uint32

	outConsole := windows.GetConsoleMode(out, &savedOut) == nil
	govaxOut := savedOut | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING

	setGovax := func() {
		_ = windows.SetConsoleMode(in, govaxIn)

		if outConsole {
			_ = windows.SetConsoleMode(out, govaxOut)
		}
	}

	setSaved := func() {
		_ = windows.SetConsoleMode(in, savedIn)

		if outConsole {
			_ = windows.SetConsoleMode(out, savedOut)
		}
	}

	setGovax()

	var once sync.Once

	restore = func() { once.Do(setSaved) }

	hostMode = func() (back func()) {
		setSaved()

		return setGovax
	}

	return restore, hostMode, true
}

// terminalInput reads the console's keys for the pump (through the line
// discipline), as bytes a Unix terminal would send (keyTranslator). It
// waits for keys without taking any, so that it can stop while a host
// program has the console (pause), and so that wake can end a wait with
// no key, which the line discipline takes as a sign to look at the
// prompt again.
type terminalInput struct {
	console windows.Handle

	// woken is an event wake sets, ending a wait for keys.
	woken windows.Handle

	// mu is held for each read of the console, and paused is changed
	// under it, so that when pause has returned no read is going on and
	// none will start. resumed is closed by resume, for a Read waiting at
	// pause's request.
	mu      sync.Mutex
	paused  bool
	resumed chan struct{}

	// keys turns key events into bytes; pending is what a short Read
	// couldn't take.
	keys    keyTranslator
	pending []byte

	// trace, when GOVAX_KEYTRACE names a file, gets a line for each event
	// read and the bytes it made: how the keys a console sends can be
	// seen when one doesn't do what's expected.
	trace io.Writer
}

// newTerminalInput returns a reader of the console on fd.
func newTerminalInput(fd int) *terminalInput {
	t := &terminalInput{console: windows.Handle(fd)}

	// An auto-reset event: each wake ends one wait.
	if ev, err := windows.CreateEvent(nil, 0, 0, nil); err == nil {
		t.woken = ev
	}

	if path := os.Getenv("GOVAX_KEYTRACE"); path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			t.trace = f
		}
	}

	return t
}

// Read returns the bytes of the next keys that make any, waiting for
// them. It returns nothing, and no error, when wake ended the wait.
func (t *terminalInput) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	for {
		woken, err := t.wait()
		if err != nil {
			return 0, err
		}

		if woken {
			return 0, nil
		}

		n, read, err := t.readIfAllowed(p)
		if read {
			return n, err
		}
	}
}

// wait waits until the console has input, or wake is called (woken).
func (t *terminalInput) wait() (woken bool, err error) {
	t.mu.Lock()
	ready := len(t.pending) > 0
	t.mu.Unlock()

	if ready {
		return false, nil
	}

	handles := []windows.Handle{t.console}
	if t.woken != 0 {
		handles = append(handles, t.woken)
	}

	ev, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
	if err != nil {
		return false, fmt.Errorf("waiting for the console: %w", err)
	}

	return ev == windows.WAIT_OBJECT_0+1, nil
}

// readIfAllowed reads the events waiting, if the console isn't lent, and
// returns their bytes; read says whether it returned any. While the
// console is lent it waits for its return.
func (t *terminalInput) readIfAllowed(p []byte) (n int, read bool, err error) {
	t.mu.Lock()

	if t.paused {
		resumed := t.resumed
		t.mu.Unlock()
		<-resumed

		return 0, false, nil
	}

	defer t.mu.Unlock()

	if len(t.pending) == 0 {
		if err := t.readEvents(); err != nil {
			return 0, true, err
		}
	}

	if len(t.pending) == 0 {
		return 0, false, nil // only events that make nothing
	}

	n = copy(p, t.pending)
	t.pending = t.pending[n:]

	return n, true, nil
}

// readEvents reads the events the console has waiting, never more (so it
// never waits), and appends their bytes to pending. mu is held.
func (t *terminalInput) readEvents() error {
	var count uint32
	if err := windows.GetNumberOfConsoleInputEvents(t.console, &count); err != nil {
		return fmt.Errorf("reading the console: %w", err)
	}

	if count == 0 {
		return nil
	}

	records := make([]inputRecord, min(count, 64))

	var read uint32

	r, _, callErr := procReadConsoleInputW.Call(uintptr(t.console), uintptr(unsafe.Pointer(&records[0])),
		uintptr(len(records)), uintptr(unsafe.Pointer(&read)))
	if r == 0 {
		return fmt.Errorf("reading the console: %w", callErr)
	}

	// The console's VT input decides whether keys with no character are
	// translated here (keyTranslator); readline turns it on after govax
	// starts, so it is asked each time.
	var mode uint32
	if windows.GetConsoleMode(t.console, &mode) == nil {
		t.keys.vtInput = mode&windows.ENABLE_VIRTUAL_TERMINAL_INPUT != 0
	}

	for i := range records[:read] {
		if records[i].eventType != keyEventType {
			continue
		}

		e := records[i].key()
		before := len(t.pending)
		t.pending = t.keys.translate(e, t.pending)

		if t.trace != nil {
			fmt.Fprintf(t.trace, "down=%v vk=%#04x char=%#04x state=%#04x repeat=%d vt=%v -> %q\n",
				e.Down, e.VirtualKey, e.Char, e.State, e.Repeat, t.keys.vtInput, t.pending[before:])
		}
	}

	return nil
}

// wake ends a wait for keys, if one is going on, or the next one: Read
// then returns nothing. The line discipline is woken so when the prompt
// begins, to hand a line half typed to readline at once.
func (t *terminalInput) wake() {
	if t.woken != 0 {
		_ = windows.SetEvent(t.woken)
	}
}

// pause stops the reads. When it returns, the console's keys are left for
// a host program.
func (t *terminalInput) pause() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.paused = true
	t.resumed = make(chan struct{})
}

// resume starts the reads again.
func (t *terminalInput) resume() {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.paused {
		t.paused = false

		close(t.resumed)
	}
}

// consoleInput is how the pump reads the console once vmsTerminalMode has
// made it raw for the session: through the line discipline over keys,
// which edits and echoes a program's line on out as a Unix terminal
// driver would, its echo SET TERMINAL/NOECHO's switch. bind ties the
// discipline to the pump: it reads the prompt from it, the pump wakes the
// reader when a prompt begins (so a line half typed goes to readline at
// once), and CTRL/Y outside a prompt is a key (keysAsBytes), there being
// no signal for it.
func consoleInput(keys *terminalInput, _ int, out io.Writer) consoleSetup {
	var pump atomic.Pointer[attentionStdin]

	atPrompt := func() bool {
		s := pump.Load()

		return s != nil && s.atPrompt.Load()
	}

	d := newLineDiscipline(keys, atPrompt, out)

	return consoleSetup{
		input: d,
		echo:  d.setEcho,
		bind: func(s *attentionStdin) {
			s.keysAsBytes.Store(true)
			s.onPrompt = keys.wake
			pump.Store(s)
		},
	}
}

// rawTerminal is the command line's raw mode, which on the console is
// nothing to do: the console is raw for the whole session
// (vmsTerminalMode), since changing its mode under a waiting read is what
// lost the echo.
func rawTerminal(int) (makeRaw, restore func() error) {
	none := func() error { return nil }

	return none, none
}

// noOutputProcessing is nothing to do on the Windows console, whose
// output govax's VT processing carries out as it comes (vmsTerminalMode).
func noOutputProcessing(int) {}
