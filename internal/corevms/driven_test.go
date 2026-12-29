package corevms

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/ttline"
	"github.com/tucats/govax/internal/vmsdef"
)

// Driven terminals (driven.go; docs/planning/PHASE-143 - terminal line
// editing.md, subtask 4): keys pushed by the line, edited at once, the
// finished lines read by the read paths.

var (
	fnTTYReadAll = vmsdef.Symbols["IO$_TTYREADALL"]
	modNoEcho    = vmsdef.Symbols["IO$M_NOECHO"]
	modTimed     = vmsdef.Symbols["IO$M_TIMED"]
	modPurge     = vmsdef.Symbols["IO$M_PURGE"]
	modTypeahead = vmsdef.Symbols["IO$M_TYPEAHDCNT"]
)

// drivenFixture is an Environment with the scheduler on whose terminal,
// TTA0, is driven by a virtual line, with a user-mode channel to it.
func drivenFixture(t *testing.T) (*Environment, *DrivenVirtualLine, *arena, uint32) {
	t.Helper()

	env, _, a, ch := qioFixture(t, "")
	withScheduler(env)

	line := NewDrivenVirtualLine("vt100", 80, 24)
	term := NewTerminalOn("TTA0", line)
	env.AddTerminal(term)
	env.terminal = term

	if !term.Driven() {
		t.Fatal("a Terminal on a DrivenVirtualLine isn't driven")
	}

	return env, line, a, ch
}

// drivenReader is a process on env's driven terminal, and a function that
// makes its line read (LIB$GET_INPUT's) as a shim would: again after each
// wait.
func drivenReader(t *testing.T, env *Environment) (*Environment, func(prompt string) (string, bool, error)) {
	t.Helper()

	p := newProcess(t, env)
	p.terminal = env.terminal

	return p, func(prompt string) (string, bool, error) {
		line, ok, err := p.ReadInputLine(prompt, 80)
		p.enterWait(errors.Is(err, ErrWait))

		return line, ok, err
	}
}

// TestDriven_lineRead: a line read's prompt is echoed when it is armed;
// each key is echoed as it is typed and edited (DEL); the read waits in
// LEF until Return, which echoes CR LF, and gets the edited line.
func TestDriven_lineRead(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	p, read := drivenReader(t, env)

	if _, _, err := read("$ "); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	// A line read's prompt comes after a carriage return, as VMS writes
	// one (promptText).
	if got := line.TakeOutput(); got != "\r$ " {
		t.Errorf("echoed %q, want the prompt", got)
	}

	line.Feed("abd")

	if got := line.TakeOutput(); got != "abd" {
		t.Errorf("echoed %q, want the keys", got)
	}

	env.pollEvents()
	wantState(t, p, sched.StateLEF, sched.ResourceNone)

	line.Feed("\x7fc\r")
	env.pollEvents()
	wantState(t, p, sched.StateCOM, sched.ResourceNone)

	if !strings.HasSuffix(line.TakeOutput(), "c\r\n") {
		t.Error("Return didn't echo CR LF")
	}

	if got, ok, err := read("$ "); err != nil || !ok || got != "abc" {
		t.Errorf("the read: %q, %v, %v; want abc", got, ok, err)
	}

	if got := line.TakeOutput(); got != "" {
		t.Errorf("the read made again echoed %q", got)
	}
}

// TestDriven_typeAhead: keys typed with no read wait unechoed; the next
// read takes them first, echoing them after its prompt, and what is left
// over waits for the read after it.
func TestDriven_typeAhead(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	_, read := drivenReader(t, env)

	line.Feed("one\rtw")

	if got := line.TakeOutput(); got != "" {
		t.Errorf("type-ahead echoed %q", got)
	}

	if got, ok, err := read("> "); err != nil || !ok || got != "one" {
		t.Fatalf("the first read: %q, %v, %v; want one", got, ok, err)
	}

	if got := line.TakeOutput(); got != "\r> one\r\n" {
		t.Errorf("echoed %q, want the line typed ahead after its prompt, the rest not yet", got)
	}

	line.Feed("o\r")

	if got, ok, err := read("> "); err != nil || !ok || got != "two" {
		t.Errorf("the second read: %q, %v, %v; want two", got, ok, err)
	}

	if got := line.TakeOutput(); got != "\r> two\r\n" {
		t.Errorf("echoed %q, want the rest echoed when the next read took it", got)
	}
}

// TestDriven_ctrlZ: Ctrl/Z on an empty line is the end of the input;
// after text it ends the line, and the next line read is the end of the
// input, *Exit* echoed after its prompt.
func TestDriven_ctrlZ(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	_, read := drivenReader(t, env)

	line.Feed("\x1a")

	if _, ok, err := read("> "); err != nil || ok {
		t.Errorf("Ctrl/Z on an empty line: ok %v, %v; want the end of the input", ok, err)
	}

	line.Feed("abc\x1a")

	if got, ok, err := read("> "); err != nil || !ok || got != "abc" {
		t.Errorf("Ctrl/Z after text: %q, %v, %v; want abc", got, ok, err)
	}

	line.TakeOutput()

	if _, ok, err := read("> "); err != nil || ok {
		t.Errorf("the read after: ok %v, %v; want the end of the input", ok, err)
	}

	if got := line.TakeOutput(); got != "\r> "+ttline.Notice("Exit", true)+"\r\n" {
		t.Errorf("echoed %q, want the prompt and Exit", got)
	}
}

// TestDriven_recall: a read recalls the terminal's last line (Up); a CLI's
// read recalls from its own buffer, and starts with a recalled command.
func TestDriven_recall(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	p, read := drivenReader(t, env)

	line.Feed("first\r\x1b[A\r")

	if got, _, _ := read("> "); got != "first" {
		t.Fatalf("the first read: %q", got)
	}

	if got, _, _ := read("> "); got != "first" {
		t.Errorf("Up recalled %q, want first", got)
	}

	// DCL's buffer, oldest first, and a command put back.
	opts := TerminalReadOptions{Recall: []string{"older", "newer"}, Initial: "SHOW"}
	line.TakeOutput()
	line.Feed(" TIME\r\x1b[A\x1b[A\r")

	if got, _, err := p.ReadCommandLineWith("$ ", 80, opts); err != nil || got != "SHOW TIME" {
		t.Errorf("the read with starting text: %q, %v", got, err)
	}

	if got := line.TakeOutput(); !strings.HasPrefix(got, "\r$ SHOW TIME") {
		t.Errorf("echoed %q, want the prompt and the starting text", got)
	}

	if got, _, err := p.ReadCommandLineWith("$ ", 80, TerminalReadOptions{Recall: opts.Recall}); err != nil || got != "older" {
		t.Errorf("Up twice recalled %q, %v; want older", got, err)
	}
}

// TestDriven_hostInitial: on a terminal the host edits, a recalled
// command is written after the prompt, and what is typed is added to it.
func TestDriven_hostInitial(t *testing.T) {
	env, out := fixture()
	env.setConsoleIn(strings.NewReader(" TIME\n"))

	got, ok, err := env.ReadCommandLineWith("$ ", 80, TerminalReadOptions{Initial: "SHOW"})
	if err != nil || !ok || got != "SHOW TIME" || out.String() != "$ SHOW" {
		t.Errorf("read %q, %v, %v, wrote %q; want SHOW TIME after \"$ SHOW\"", got, ok, err, out.String())
	}
}

// TestDriven_qio: a $QIO read with a prompt pends with nothing typed,
// completes when Return is typed (the buffer holds the line and its
// terminator, the IOSB its count and terminator), and with IO$M_ESCAPE
// an escape sequence ends a read as its terminator, whole.
func TestDriven_qio(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	wantR0(t, callQIO(t, env, qioArgs{
		efn: 5, channel: ch, function: fnReadPrompt, iosb: iosb,
		p: [6]uint32{buf, 20, 0, 0, a.str("? "), 2},
	}), ssNormal)

	if env.PendingIO() != 1 || line.TakeOutput() != "? " {
		t.Fatalf("after $QIO: pending %d; want the read pending, its prompt echoed", env.PendingIO())
	}

	line.Feed("ab")
	env.pollEvents()

	if env.PendingIO() != 1 {
		t.Fatal("a partial line completed the read")
	}

	line.Feed("\r")
	env.pollEvents()

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 2 || info != 0x1000D {
		t.Errorf("IOSB = %d, %d, %#x; want SS$_NORMAL, 2, 0x1000D", st, n, info)
	}

	if got := a.readString(buf, 3); got != "ab\r" {
		t.Errorf("buffer %q, want ab and the terminator", got)
	}

	// PF1, ESC O P, typed ahead: with IO$M_ESCAPE the line ends at it.
	// (Without it, line editing on, it is dropped: VMS 7.1's RMS read
	// took AB, PF1, and X as ABX, testdata/get190's G21;
	// TestDriven_qioDropsSequence.)
	line.Feed("x\x1bOP")

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk | ioModEscape, iosb: iosb,
		p: [6]uint32{buf, 20}}), ssNormal)

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 1 || info != 0x3001B {
		t.Errorf("IOSB = %d, %d, %#x; want SS$_NORMAL, 1, ESC of size 3", st, n, info)
	}

	if got := a.readString(buf, 4); got != "x\x1bOP" {
		t.Errorf("buffer %q, want x and the sequence", got)
	}
}

// TestDriven_qioModifiers: IO$M_NOECHO echoes nothing typed; IO$M_TIMED
// with no time reads the type-ahead only (SS$_TIMEOUT for a line it
// doesn't finish); IO$M_PURGE empties it first; IO$_TTYREADALL takes
// control keys not in its terminator mask as data; IO$M_TYPEAHDCNT counts the type-ahead.
func TestDriven_qioModifiers(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	qio := func(function uint32, p ...uint32) {
		t.Helper()

		var args [6]uint32
		copy(args[:], p)

		wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: function, iosb: iosb, p: args}), ssNormal)
	}

	line.Feed("secret\r")
	qio(fnReadVBlk|modNoEcho, buf, 20)

	if st, n, _ := readIOSB(a, iosb); st != ssNormal || n != 6 || line.TakeOutput() != "" {
		t.Errorf("NOECHO: IOSB %d, %d; want the line, nothing echoed", st, n)
	}

	line.Feed("ab")
	qio(fnReadVBlk|modTimed, buf, 20, 0)

	if st, n, _ := readIOSB(a, iosb); st != uint16(ssTimeout) || n != 2 || a.readString(buf, 2) != "ab" {
		t.Errorf("TIMED 0: IOSB %d, %d; want SS$_TIMEOUT with ab", st, n)
	}

	line.Feed("old")
	qio(fnSenseMode|modTypeahead, buf, 8)

	if n := a.readLong(buf) & 0xFFFF; n != 3 || a.readString(buf+2, 1) != "o" {
		t.Errorf("TYPEAHDCNT: %d, want 3 keys, the first o", n)
	}

	qio(fnReadVBlk|modPurge, buf, 20)
	line.Feed("new\r")
	env.pollEvents()

	if st, n, _ := readIOSB(a, iosb); st != ssNormal || n != 3 || a.readString(buf, 3) != "new" {
		t.Errorf("PURGE: IOSB %d, %d, %q; want new alone", st, n, a.readString(buf, 3))
	}

	// With a mask of Return alone (the short form: a mask size of 0, then
	// the mask of the control characters).
	returnOnly := a.quad(int64(1<<ttCarriageReturn) << 32)

	line.Feed("a\x04b\r")
	qio(fnTTYReadAll, buf, 20, 0, returnOnly)

	if st, n, _ := readIOSB(a, iosb); st != ssNormal || n != 3 || a.readString(buf, 3) != "a\x04b" {
		t.Errorf("TTYREADALL: IOSB %d, %d; want Ctrl/D as data", st, n)
	}
}

// TestDriven_overrun: a key that finds the type-ahead full is dropped with
// a bell, and the next $QIO read returns SS$_DATAOVERUN.
func TestDriven_overrun(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	line.Feed(strings.Repeat("x", typeAheadSize) + "yz")

	if got := line.TakeOutput(); got != "\a\a" {
		t.Errorf("echoed %q, want a bell for each key dropped", got)
	}

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk, iosb: iosb, p: [6]uint32{buf, 10}}), ssNormal)

	if st, n, _ := readIOSB(a, iosb); st != uint16(ssDataOverun) || n != 10 {
		t.Errorf("IOSB %d, %d; want SS$_DATAOVERUN with a buffer full", st, n)
	}
}

// TestDriven_hangUp: a hang-up ends the reads: a line read finds the end
// of the input, a $QIO read completes with SS$_ABORT.
func TestDriven_hangUp(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	p, read := drivenReader(t, env)
	iosb, buf := a.alloc(8), a.alloc(20)

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk, iosb: iosb, p: [6]uint32{buf, 20}}), ssNormal)

	if _, _, err := read("> "); !errors.Is(err, ErrWait) {
		t.Fatalf("the line read: %v, want ErrWait behind the $QIO read", err)
	}

	line.Feed("half")
	line.HangUp()
	env.pollEvents()

	if st, _, _ := readIOSB(a, iosb); st != uint16(ssHangUp) {
		t.Errorf("the $QIO read's status %d, want SS$_HANGUP", st)
	}

	wantState(t, p, sched.StateCOM, sched.ResourceNone)

	if _, ok, err := read("> "); err != nil || ok {
		t.Errorf("the line read: ok %v, %v; want the end of the input", ok, err)
	}
}

// TestDriven_interrupt: Ctrl/C at a terminal nobody is attached to, with no
// AST for it, is ignored, unechoed. Taken by an AST, it empties the
// type-ahead, echoes *Interrupt*, and completes the $QIO read with
// SS$_CONTROLC.
func TestDriven_interrupt(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk, iosb: iosb, p: [6]uint32{buf, 20}}), ssNormal)

	line.Feed("ab\x03")
	env.pollEvents()

	if env.PendingIO() != 1 || line.TakeOutput() != "ab" || env.terminal.PendingInterrupt() != 0 {
		t.Fatalf("an untaken Ctrl/C: pending %d; want the read still pending, nothing echoed or left", env.PendingIO())
	}

	enableAST(t, env, ch, fnCtrlCAST, 0x4000, 0, 0)

	// The echo as it is with the cursor after "ab", not at the margin.
	want := env.terminal.drv.interruptNotice(AttentionCtrlY)

	line.Feed("\x03")
	env.pollEvents()

	if st, _, _ := readIOSB(a, iosb); st != uint16(ssControlC) {
		t.Errorf("the read's status %d, want SS$_CONTROLC", st)
	}

	if got := line.TakeOutput(); got != want || !strings.HasPrefix(got, "\r\n") {
		t.Errorf("echoed %q, want *Interrupt*", got)
	}
}

// TestDriven_interruptAtMargin: with the cursor at the left margin (a
// program's line ended its row), Ctrl/C's Interrupt goes on that row,
// with nothing before it, and its row ended, as VMS V7.1's Ctrl/Y did
// (testdata/mu151's case D04); the blank row after it is owed to what
// comes next (noticeEnd).
func TestDriven_interruptAtMargin(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk, iosb: iosb, p: [6]uint32{buf, 20}}), ssNormal)
	enableAST(t, env, ch, fnCtrlCAST, 0x4000, 0, 0)

	d := env.terminal.drv
	d.mu.Lock()
	d.echo([]byte("LSPIN STARTED\r\n"))
	d.mu.Unlock()
	line.TakeOutput()

	line.Feed("\x03")
	env.pollEvents()

	want := ttline.Notice("Interrupt", d.chars.ansi) + "\r\n"
	if got := line.TakeOutput(); got != want {
		t.Errorf("echoed %q, want %q", got, want)
	}
}

// TestDriven_ctrlXAndT: Ctrl/X empties the type-ahead; Ctrl/T, with
// SET CONTROL=T, goes to the status line's hook, and is otherwise an
// ordinary key.
func TestDriven_ctrlXAndT(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	buf := a.alloc(8)
	term := env.terminal

	line.Feed("abc\x18d")

	wantR0(t, callQIO(t, env, qioArgs{channel: ch, function: fnSenseMode | modTypeahead, p: [6]uint32{buf, 8}}), ssNormal)

	if n := a.readLong(buf) & 0xFFFF; n != 1 {
		t.Errorf("after Ctrl/X, %d keys typed ahead; want d alone", n)
	}

	var status []*Terminal

	env.TerminalStatus = func(t *Terminal) { status = append(status, t) }

	line.Feed("\x14")
	env.pollEvents()

	if len(status) != 0 {
		t.Error("Ctrl/T went to the hook without SET CONTROL=T")
	}

	term.SetControlT(true)
	line.Feed("\x14")
	env.pollEvents()

	if len(status) != 1 || status[0] != term {
		t.Errorf("the hook was called %d times; want once, for the terminal", len(status))
	}
}

// TestDriven_noScheduler: with the scheduler off a line read waits in the
// terminal's input for its line, typed on another goroutine.
func TestDriven_noScheduler(t *testing.T) {
	env, _ := fixture()

	line := NewDrivenVirtualLine("vt100", 80, 24)
	env.terminal = NewTerminalOn("", line)

	go func() {
		for _, k := range "late\r" {
			line.Feed(string(k))
		}
	}()

	if got, ok, err := env.ReadInputLine("> ", 80); err != nil || !ok || got != "late" {
		t.Errorf("read %q, %v, %v; want late", got, ok, err)
	}
}

// TestDriven_race: keys typed on the line's goroutine while the machine
// reads line after line (go test -race).
func TestDriven_race(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	_, read := drivenReader(t, env)

	const lines = 50

	var wg sync.WaitGroup

	wg.Add(1)

	go func() {
		defer wg.Done()

		for range lines {
			for _, k := range "key\r" {
				line.Feed(string(k))
			}
		}
	}()

	for got := 0; got < lines; {
		text, ok, err := read("> ")

		switch {
		case errors.Is(err, ErrWait):
			env.System.waitForTerminalInput(terminalPoll)
			env.pollEvents()
		case err != nil || !ok || text != "key":
			t.Fatalf("line %d: %q, %v, %v", got, text, ok, err)
		default:
			got++
		}
	}

	wg.Wait()
}

// TestDriven_promptText: a line read's prompt is written as VMS writes
// one (docs/planning/PHASE-177 - connections.md, subtask 3): after a CR
// on a row VMS's driver has at the left margin, after CR LF on one it
// hasn't, after nothing following a notice's blank row or a CR just
// written, and after LF and CR following a console message; DCL's
// command prompt with a NUL first, and the debugger's with eight; a $QIO
// read's, a plain one, and one with its own CR as they are.
func TestDriven_promptText(t *testing.T) {
	cases := []struct {
		name    string
		cursor  cursorState
		message bool
		spec    readSpec
		want    string
	}{
		{"a closed row", cursorState{}, false, readSpec{prompt: "_To: "}, "\r_To: "},
		{"DCL's", cursorState{}, false, readSpec{prompt: "$ ", command: true}, "\r\x00$ "},
		{"an open row", cursorState{col: 4, open: true}, false, readSpec{prompt: "$ ", command: true}, "\r\n\x00$ "},
		{"open at the margin", cursorState{open: true}, false, readSpec{prompt: "SYSGEN> "}, "\r\nSYSGEN> "},
		{"after a notice", cursorState{bare: true}, false, readSpec{prompt: "$ ", command: true}, "\x00$ "},
		{"after a CR", cursorState{afterCR: true}, false, readSpec{prompt: "$ ", command: true}, "\x00$ "},
		{"after a console message", cursorState{afterCR: true}, true, readSpec{prompt: "$ ", command: true}, "\n\r\x00$ "},
		{"a $QIO read's", cursorState{}, false, readSpec{prompt: "Old password: ", qio: true}, "Old password: "},
		{"a plain one", cursorState{}, false, readSpec{prompt: "REQUEST - Message? ", plainPrompt: true}, "REQUEST - Message? "},
		{"its own CR", cursorState{}, false, readSpec{prompt: "\r*"}, "\r*"},
		{"none", cursorState{}, false, readSpec{}, ""},
		{"given already", cursorState{}, false, readSpec{prompt: "\r\x00$ ", command: true, shown: true}, "\r\x00$ "},
		// The debugger's: eight NULs, after a carriage return, or after
		// its lead, a session's first prompt's CR LF (testdata/mu151's D
		// cases).
		{"the debugger's", cursorState{}, false, readSpec{prompt: "DBG> ", debugger: true},
			"\r\x00\x00\x00\x00\x00\x00\x00\x00DBG> "},
		{"the debugger's first", cursorState{}, false, readSpec{prompt: "DBG> ", debugger: true, lead: "\r\n"},
			"\r\n\x00\x00\x00\x00\x00\x00\x00\x00DBG> "},
		{"the debugger's on an open row", cursorState{col: 4, open: true}, false, readSpec{prompt: "DBG> ", debugger: true},
			"\r\n\x00\x00\x00\x00\x00\x00\x00\x00DBG> "},
	}

	for _, c := range cases {
		d := &drivenState{cursor: c.cursor, onMessage: c.message}
		if got := d.promptText(c.spec); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestDriven_owedCR: DCL's command read writes "\r\0$ "; a write after
// the line Return ended starts with a carriage return, as the first line
// of a command's output does on VMS ("MK\r\n\rENDMARK"), and the next
// prompt after it starts with its own.
func TestDriven_owedCR(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	p, _ := drivenReader(t, env)

	read := func() (string, bool, error) {
		text, ok, err := p.ReadCommandLineWith("$ ", 80, TerminalReadOptions{Command: true})
		p.enterWait(errors.Is(err, ErrWait))

		return text, ok, err
	}

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	line.Feed("MK\r")

	if got, ok, err := read(); err != nil || !ok || got != "MK" {
		t.Fatalf("the read: %q, %v, %v; want MK", got, ok, err)
	}

	if _, ok := env.terminal.drv.write([]byte("ENDMARK\n"), writeOpts{}, true); !ok {
		t.Fatal("the write was held")
	}

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the second read: %v, want ErrWait", err)
	}

	if got, want := line.TakeOutput(), "\r\x00$ MK\r\n\rENDMARK\r\n\r\x00$ "; got != want {
		t.Errorf("the terminal got %q, want %q", got, want)
	}
}

// TestDriven_qioDropsSequence: without IO$M_ESCAPE or the terminal's
// ESCAPE, line editing on, an escape sequence that is no editing key is
// dropped, as VMS 7.1's RMS read took AB, PF1, and X as ABX
// (testdata/get190's G21).
func TestDriven_qioDropsSequence(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	line.Feed("x\x1bOPy\r")

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk, iosb: iosb, p: [6]uint32{buf, 20}}), ssNormal)

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 2 || info != 0x1000D {
		t.Errorf("IOSB = %d, %d, %#x; want SS$_NORMAL, 2, 0x1000D", st, n, info)
	}

	if got := a.readString(buf, 2); got != "xy" {
		t.Errorf("buffer %q, want xy", got)
	}
}
