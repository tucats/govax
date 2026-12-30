package corevms

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// A driven terminal's output queue (outq.go; docs/planning/PHASE-143 -
// terminal line editing.md, subtask 5).

var (
	modBreakthru = vmsdef.Symbols["IO$M_BREAKTHRU"]
	modCanCtrlO  = vmsdef.Symbols["IO$M_CANCTRLO"]
	modNoFormat  = vmsdef.Symbols["IO$M_NOFORMAT"]
)

// TestFormat: how a write is formatted from a cursor: a newline becomes
// CR LF (a line feed alone after a carriage return), a tab spaces to the
// next stop, a character past the width a new row; escape sequences, the
// rest of a UTF-8 character, and control characters take no column; raw
// output is sent as it is.
func TestFormat(t *testing.T) {
	wrap := outFormat{wrap: true, width: 10}

	cases := []struct {
		name string
		in   string
		from int
		f    outFormat
		want string
		col  int
	}{
		{"newline", "ab\ncd", 0, wrap, "ab\r\ncd", 2},
		{"CR LF kept", "ab\r\ncd", 0, wrap, "ab\r\ncd", 2},
		{"tab", "a\tb", 0, wrap, "a       b", 9},
		{"tab from a column", "\tb", 3, wrap, "     b", 9},
		{"tab at the width", "\tb", 9, wrap, " \r\nb", 1},
		{"mechtab", "a\tb", 0, outFormat{mechTab: true, wrap: true, width: 10}, "a\tb", 9},
		{"wrap", "0123456789ab", 0, wrap, "0123456789\r\nab", 2},
		{"no wrap", "0123456789ab", 0, outFormat{width: 10}, "0123456789ab", 12},
		{"escape sequence", "\x1b[1mab\x1b7c", 0, wrap, "\x1b[1mab\x1b7c", 3},
		{"intermediate character", "\x1b)Bab", 0, wrap, "\x1b)Bab", 2},
		{"UTF-8", "é€", 0, wrap, "é€", 2},
		{"backspace", "ab\bc", 0, wrap, "ab\bc", 2},
		{"bell", "a\ab", 0, wrap, "a\ab", 2},
		{"raw", "ab\n\tc", 0, outFormat{raw: true, wrap: true, width: 10}, "ab\n\tc", 9},
	}

	for _, c := range cases {
		out, st := format([]byte(c.in), cursorState{col: c.from}, c.f)
		if string(out) != c.want || st.col != c.col {
			t.Errorf("%s: %q, column %d; want %q, column %d", c.name, out, st.col, c.want, c.col)
		}
	}

	// A sequence split across two writes.
	_, st := format([]byte("ab\x1b["), cursorState{}, wrap)
	if _, st = format([]byte("2Jc"), st, wrap); st.col != 3 {
		t.Errorf("a split sequence: column %d, want 3", st.col)
	}
}

// TestFormatFormFeed: a form feed at a terminal without MECHFORM is line
// feeds to the top of the next page, then a carriage return, counted from
// the rows the terminal has moved down since the top of this one (the I/O
// User's Reference Manual's 5.3.2; testdata/xch178's T03 and
// testdata/edt172's F01 for the counts, docs/planning/PHASE-178 - running
// probes.md, subtask 3). With MECHFORM, or unformatted, the form feed is
// sent; at a page of 0 nothing is (testdata/ana163's DUMP).
func TestFormatFormFeed(t *testing.T) {
	page24 := outFormat{wrap: true, width: 80, page: 24}

	cases := []struct {
		name string
		in   string
		line int
		f    outFormat
		want string
		end  int
	}{
		// xch178's T03: ten rows down, the record's own line feed
		// counted, then 14 to the top.
		{"T03", "\n\f\r", 9, page24, "\n" + strings.Repeat("\n", 14) + "\r\r", 0},
		// edt172's F01: a form feed starting a record, its line feed the
		// second row of the page.
		{"FF then C", "\n\fC\r", 1, page24, "\n" + strings.Repeat("\n", 22) + "\rC\r", 0},
		{"page of 10", "\n\f\r", 0, outFormat{page: 10}, "\n" + strings.Repeat("\n", 9) + "\r\r", 0},
		{"a page and more down", "\f", 30, page24, strings.Repeat("\n", 18) + "\r", 0},
		{"rows counted", "a\nb\n", 3, page24, "a\r\nb\r\n", 5},
		{"wrap counted", "0123456789ab", 0, outFormat{wrap: true, width: 10, page: 24}, "0123456789\r\nab", 1},
		{"MECHFORM", "\f", 5, outFormat{mechForm: true, page: 24}, "\f", 0},
		{"page 0", "\fX", 5, outFormat{}, "X", 5},
		{"raw", "\f\n", 5, outFormat{raw: true, page: 24}, "\f\n", 6},
	}

	// Each write starts after a record's carriage return, so its line
	// feed is sent alone.
	for _, c := range cases {
		out, st := format([]byte(c.in), cursorState{line: c.line, afterCR: true}, c.f)
		if string(out) != c.want || st.line != c.end {
			t.Errorf("%s: %q, line %d; want %q, line %d", c.name, out, st.line, c.want, c.end)
		}
	}
}

// TestFormatVerticalTab: a vertical tab at a terminal without MECHFORM is
// four line feeds, each a row counted toward the page, as VMS 7.1's
// DIFFERENCES showed a record holding LF, VT, FF, and CR (testdata/
// ms203, F02: 29 line feeds where the LF and VT reached the top of a
// page, the form feed then a whole page). With MECHFORM, or unformatted,
// the vertical tab is sent.
func TestFormatVerticalTab(t *testing.T) {
	page24 := outFormat{wrap: true, width: 80, page: 24}

	cases := []struct {
		name string
		in   string
		line int
		f    outFormat
		want string
		end  int
	}{
		{"four rows", "a\vb", 2, page24, "a\n\n\n\nb", 6},
		{"F02", "\n\v\f\r", 19, page24, "\n" + strings.Repeat("\n", 4) + strings.Repeat("\n", 24) + "\r\r", 0},
		{"MECHFORM", "\v", 5, outFormat{mechForm: true, page: 24}, "\v", 5},
		{"raw", "\v", 5, outFormat{raw: true, page: 24}, "\v", 5},
	}

	for _, c := range cases {
		out, st := format([]byte(c.in), cursorState{line: c.line, afterCR: true}, c.f)
		if string(out) != c.want || st.line != c.end {
			t.Errorf("%s: %q, line %d; want %q, line %d", c.name, out, st.line, c.want, c.end)
		}
	}
}

// TestFormatOwedCR: the carriage return a line read's end leaves owed
// (cursorState.crOwed) starts the next formatted write, unless that
// starts with its own, as VMS wrote "MK\r\n\rENDMARK" and
// "\r\n\r\nDirectory" (testdata/exit175, ana163); an unformatted write
// leaves it owed, as SET TERMINAL's did ("\x1b[?3h\x1b>\r%DELETE").
// Formatted, an escape sequence opens the row, as VMS's driver counts
// it (EDT's leaving sequence); unformatted, it doesn't.
func TestFormatOwedCR(t *testing.T) {
	cases := []struct {
		name, in, want string
		f              outFormat
		owed, open     bool
	}{
		{"a line", "ENDMARK\n", "\rENDMARK\r\n", outFormat{}, false, false},
		{"a blank line first", "\nDirectory\n", "\r\nDirectory\r\n", outFormat{}, false, false},
		{"cursor addressing first", "\x1b[5;10HMIDDLE", "\r\x1b[5;10HMIDDLE", outFormat{}, false, true},
		{"raw escape sequences", "\x1b[?3h\x1b>", "\x1b[?3h\x1b>", outFormat{raw: true}, true, false},
		{"its own CR", "\rX", "\rX", outFormat{}, false, true},
		{"raw", "X", "X", outFormat{raw: true}, true, true},
	}

	for _, c := range cases {
		out, st := format([]byte(c.in), cursorState{crOwed: true}, c.f)
		if string(out) != c.want || st.crOwed != c.owed || st.open != c.open {
			t.Errorf("%s: %q, owed %v, open %v; want %q, owed %v, open %v", c.name, out, st.crOwed, st.open, c.want, c.owed, c.open)
		}
	}

	// VMS's driver's column: a carriage return closes the row, and a
	// formatted escape sequence after it opens it again.
	for _, c := range []struct {
		in   string
		f    outFormat
		open bool
	}{
		{"22:21\r", outFormat{}, false},
		{"22:21\r\x1b[c", outFormat{}, true},
		{"\r\x1b>", outFormat{}, true},
		{"\x1b>\r", outFormat{}, false},
		{"\r\x1b>", outFormat{raw: true}, false},
		{"ab\n", outFormat{raw: true}, true},
	} {
		if _, st := format([]byte(c.in), cursorState{}, c.f); st.open != c.open {
			t.Errorf("%q (raw %v): open %v, want %v", c.in, c.f.raw, st.open, c.open)
		}
	}
}

// outputFixture is drivenFixture with functions that make a $QIO read and
// a $QIO write of the terminal, each with its own IOSB, and report the
// IOSB's status and count.
type outputFixture struct {
	env  *Environment
	line *DrivenVirtualLine
	a    *arena
	ch   uint32

	readIOSB, writeIOSB, buf uint32
}

func newOutputFixture(t *testing.T) *outputFixture {
	t.Helper()

	env, line, a, ch := drivenFixture(t)

	return &outputFixture{env: env, line: line, a: a, ch: ch, readIOSB: a.alloc(8), writeIOSB: a.alloc(8), buf: a.alloc(80)}
}

// read makes a $QIO read with prompt.
func (f *outputFixture) read(t *testing.T, prompt string) {
	t.Helper()

	wantR0(t, callQIO(t, f.env, qioArgs{
		efn: 1, channel: f.ch, function: fnReadPrompt, iosb: f.readIOSB,
		p: [6]uint32{f.buf, 80, 0, 0, f.a.str(prompt), uint32(len(prompt))},
	}), ssNormal)
}

// write makes a $QIO write of text, with no carriage control.
func (f *outputFixture) write(t *testing.T, modifiers uint32, text string) {
	t.Helper()

	putBytes(t, f.env, f.writeIOSB, make([]byte, 8))

	wantR0(t, callQIO(t, f.env, qioArgs{
		efn: 2, channel: f.ch, function: fnWriteVBlk | modifiers, iosb: f.writeIOSB,
		p: [6]uint32{f.a.str(text), uint32(len(text))},
	}), ssNormal)
}

// written is the write's IOSB status, 0 while it is pending.
func (f *outputFixture) written() uint16 {
	st, _, _ := readIOSB(f.a, f.writeIOSB)

	return st
}

// TestOutput_heldByRead: a write made once a key has gone into the read's
// line waits, pending, until the read ends, and then goes out after the
// line's echo.
func TestOutput_heldByRead(t *testing.T) {
	f := newOutputFixture(t)

	f.read(t, "? ")
	f.line.Feed("ab")
	f.write(t, 0, "hello\n")

	if f.env.PendingIO() != 2 || f.written() != 0 {
		t.Fatalf("pending %d, write status %d; want the write held", f.env.PendingIO(), f.written())
	}

	f.line.Feed("c\r")
	f.env.pollEvents()

	if f.written() != uint16(ssNormal) {
		t.Errorf("the write's status %d after the read ended, want SS$_NORMAL", f.written())
	}

	// The read's Return owes the next formatted write a carriage return,
	// as VMS 7.1's did after an item-list read (testdata/get190b's Q03).
	if got := f.line.TakeOutput(); got != "? abc\r\n\rhello\r" {
		t.Errorf("output %q, want the line, then the write", got)
	}
}

// TestOutput_endRow: EndRow sends the line feed the last record left
// owed, so that the row ends; after a write with no line's end it sends
// CR LF; and on a fresh row, or asked twice, it sends nothing.
func TestOutput_endRow(t *testing.T) {
	f := newOutputFixture(t)
	term := f.env.terminal

	term.EndRow()

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("EndRow on a fresh row sent %q, want nothing", got)
	}

	f.write(t, 0, "hello\n")

	if got := f.line.TakeOutput(); got != "hello\r" {
		t.Fatalf("output %q, want the record with its line feed owed", got)
	}

	term.EndRow()

	if got := f.line.TakeOutput(); got != "\n" {
		t.Errorf("EndRow after a record sent %q, want the owed line feed", got)
	}

	term.EndRow()

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("a second EndRow sent %q, want nothing", got)
	}

	f.write(t, 0, "abc")
	term.EndRow()

	if got := f.line.TakeOutput(); got != "abc\r\n" {
		t.Errorf("output %q, want the text and then EndRow's CR LF", got)
	}

	term.EndRow()

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("EndRow on the new row sent %q, want nothing", got)
	}
}

// TestOutput_beforeStart: a write made before the read has a key goes out
// at once, on a row of its own; the prompt isn't shown again (the probe's
// R20), unless the write has IO$M_REFRESH.
func TestOutput_beforeStart(t *testing.T) {
	f := newOutputFixture(t)

	f.read(t, "? ")
	f.write(t, 0, "hello\n")

	if f.written() != uint16(ssNormal) {
		t.Fatalf("the write's status %d, want it done", f.written())
	}

	if got := f.line.TakeOutput(); got != "? \r\nhello\r" {
		t.Errorf("output %q, want the write on its own row", got)
	}

	f.write(t, vmsdef.Symbols["IO$M_REFRESH"], "again\n")

	if got := f.line.TakeOutput(); got != "\nagain\r\n? " {
		t.Errorf("output %q, want the write, then the prompt again (IO$M_REFRESH)", got)
	}
}

// TestOutput_breakthrough: a breakthrough write is not held by a started
// read: it goes out at once, on a row of its own, the line not shown
// again (the probe's R19).
func TestOutput_breakthrough(t *testing.T) {
	f := newOutputFixture(t)

	f.read(t, "? ")
	f.line.Feed("ab")
	f.write(t, modBreakthru, "news\n")

	if f.written() != uint16(ssNormal) {
		t.Fatalf("the write's status %d, want it done", f.written())
	}

	if got := f.line.TakeOutput(); got != "? ab\r\nnews\r" {
		t.Errorf("output %q, want the write on a row of its own", got)
	}
}

// TestOutput_ctrlSQ: Ctrl/S holds the output, echo too; Ctrl/Q sends it.
func TestOutput_ctrlSQ(t *testing.T) {
	f := newOutputFixture(t)

	f.line.Feed("\x13")
	f.write(t, 0, "one\n")
	f.read(t, "> ")
	f.line.Feed("x")

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("output %q while Ctrl/S held it", got)
	}

	f.line.Feed("\x11")

	if got := f.line.TakeOutput(); got != "one\r\n> x" {
		t.Errorf("output %q after Ctrl/Q, want all of it in order", got)
	}
}

// TestOutput_ctrlO: Ctrl/O throws away the writes queued and those made
// after it, which complete with SS$_CONTROLO, but not the echo; a write
// with IO$M_CANCTRLO turns it off, as does the next read. Typed while a
// read waits it does nothing (VMS V7.1, testdata/mu151's case T07).
func TestOutput_ctrlO(t *testing.T) {
	f := newOutputFixture(t)

	f.line.Feed("\x13")
	f.write(t, 0, "queued\n")
	f.line.Feed("\x0f\x11")

	if got := f.line.TakeOutput(); got != f.env.terminal.drv.outputEcho(true) {
		t.Errorf("output %q, want the echo alone, the queued write thrown away", got)
	}

	f.write(t, 0, "lost\n")

	if f.written() != uint16(ssControlO) || f.line.TakeOutput() != "" {
		t.Errorf("a write after Ctrl/O: status %d; want SS$_CONTROLO, nothing sent", f.written())
	}

	f.write(t, modCanCtrlO, "seen\n")

	// The blank row the notice owed comes first.
	if f.written() != uint16(ssNormal) || f.line.TakeOutput() != "\r\nseen\r" {
		t.Error("a write with IO$M_CANCTRLO didn't turn Ctrl/O off")
	}

	f.line.Feed("\x0f")
	f.line.TakeOutput()
	f.read(t, "> ")
	f.write(t, 0, "after\n")

	if got := f.line.TakeOutput(); !strings.Contains(got, "after") {
		t.Errorf("output %q: the read didn't turn Ctrl/O off", got)
	}

	// At the read, which still waits, it does nothing.
	f.line.Feed("\x0f")

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("output %q: Ctrl/O at a read echoed", got)
	}

	f.write(t, 0, "still\n")

	if got := f.line.TakeOutput(); !strings.Contains(got, "still") {
		t.Errorf("output %q: Ctrl/O at a read turned output off", got)
	}

	// With no read, typed twice, it turns output off and on again.
	f.line.Feed("x\r")
	f.env.pollEvents()
	f.line.TakeOutput()
	f.line.Feed("\x0f\x0f")

	if got := f.line.TakeOutput(); !strings.Contains(got, f.env.terminal.drv.outputEcho(false)) {
		t.Errorf("output %q, want Ctrl/O's second echo", got)
	}
}

// TestOutput_waterMark: past the high-water mark a $QIO write waits, and
// so does a synchronous writer; both go on when the line has taken the
// queue below the low-water mark.
func TestOutput_waterMark(t *testing.T) {
	f := newOutputFixture(t)
	p := newProcess(t, f.env)
	p.terminal = f.env.terminal

	f.line.Feed("\x13")

	// 1,000 bytes as queued: 20 rows of 48 characters and CR LF.
	chunk := strings.Repeat(strings.Repeat("x", 48)+"\n", 20)
	for range 5 {
		f.write(t, 0, chunk)
	}

	if f.written() != uint16(ssNormal) {
		t.Fatal("the write that passed the high-water mark waited")
	}

	f.write(t, 0, "last\n")

	if f.written() != 0 || !f.env.hostTimedWaiter() {
		t.Fatalf("a write above the high-water mark: status %d; want it pending, a wait for the host", f.written())
	}

	if err := p.awaitTerminalOutput(); !errors.Is(err, ErrWait) {
		t.Fatalf("a synchronous writer: %v, want ErrWait", err)
	}

	p.enterWait(true)
	wantState(t, p, sched.StateLEF, sched.ResourceNone)

	f.line.Feed("\x11")
	f.line.TakeOutput()
	f.env.pollEvents()

	if f.written() != uint16(ssNormal) {
		t.Errorf("the pending write's status %d after the queue drained", f.written())
	}

	wantState(t, p, sched.StateCOM, sched.ResourceNone)

	if got := f.line.TakeOutput(); got != "\nlast\r" {
		t.Errorf("output %q, want the last write", got)
	}
}

// TestOutput_heldSynchronous: a synchronous writer waits for a started
// read; a write that can't wait (the terminal's output stream) is held in
// the driver and sent when the read ends.
func TestOutput_heldSynchronous(t *testing.T) {
	f := newOutputFixture(t)
	p := newProcess(t, f.env)
	p.terminal = f.env.terminal

	f.read(t, "? ")
	f.line.Feed("a")

	if err := p.awaitTerminalOutput(); !errors.Is(err, ErrWait) {
		t.Errorf("a synchronous writer during a started read: %v, want ErrWait", err)
	}

	p.enterWait(true)

	_, _ = f.env.terminal.Output().Write([]byte("held\n"))

	if got := f.line.TakeOutput(); got != "? a" {
		t.Errorf("output %q, want the write held", got)
	}

	f.line.Feed("\r")
	f.env.pollEvents()

	if got := f.line.TakeOutput(); got != "\r\n\rheld\r" {
		t.Errorf("output %q, want the held write after the line", got)
	}

	wantState(t, p, sched.StateCOM, sched.ResourceNone)
}

// TestOutput_timedRestart: a write that goes out over a timed read starts
// its time again.
func TestOutput_timedRestart(t *testing.T) {
	f := newOutputFixture(t)

	now := uint64(1_000_000_000)
	f.env.Clock = func() uint64 { return now }

	wantR0(t, callQIO(t, f.env, qioArgs{efn: 1, channel: f.ch, function: fnReadVBlk | modTimed, iosb: f.readIOSB, p: [6]uint32{f.buf, 20, 5}}), ssNormal)

	now += seconds(4)
	f.write(t, modBreakthru, "news\n")
	f.env.pollEvents()

	now += seconds(4)
	f.env.pollEvents()

	if st, _, _ := readIOSB(f.a, f.readIOSB); st != 0 {
		t.Errorf("the read ended (%d) 4 seconds after a write broke through", st)
	}

	now += seconds(2)
	f.env.pollEvents()

	if st, _, _ := readIOSB(f.a, f.readIOSB); st != uint16(ssTimeout) {
		t.Errorf("the read's status %d, want SS$_TIMEOUT", st)
	}
}

// TestOutput_noFormatAndInterrupt: IO$M_NOFORMAT sends a write as it is;
// Ctrl/C taken resets Ctrl/S, and a hang-up throws the queue away.
func TestOutput_noFormatAndInterrupt(t *testing.T) {
	f := newOutputFixture(t)

	f.write(t, modNoFormat, "a\nb")

	if got := f.line.TakeOutput(); got != "a\nb" {
		t.Errorf("NOFORMAT: %q, want the data as it is", got)
	}

	enableAST(t, f.env, f.ch, fnCtrlCAST, 0x4000, 0, 0)
	f.line.Feed("\x13")
	f.write(t, 0, "c\n")
	f.line.Feed("\x03")
	f.env.pollEvents()

	if got := f.line.TakeOutput(); got != "c\r\n"+f.env.terminal.drv.interruptNotice(AttentionCtrlY) {
		t.Errorf("after Ctrl/C: %q, want Ctrl/S reset, the write and *Interrupt*", got)
	}

	f.line.Feed("\x13")
	f.write(t, 0, "gone\n")
	f.line.HangUp()
	f.line.Feed("\x11")

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("after a hang-up: %q, want the queue thrown away", got)
	}

	f.write(t, 0, "late\n")

	if f.written() != uint16(ssHangUp) {
		t.Errorf("a write after a hang-up: %d, want SS$_HANGUP", f.written())
	}
}

// TestOutput_twoTerminals: one terminal's output held by Ctrl/S, a write
// waiting on it, while a line is edited and read on another; then keys
// typed on a goroutine of their own while the machine writes and reads
// (go test -race).
func TestOutput_twoTerminals(t *testing.T) {
	f := newOutputFixture(t)

	other := NewDrivenVirtualLine("vt100", 80, 24)
	term := NewTerminalOn("TTA1", other)
	f.env.AddTerminal(term)

	p := newProcess(t, f.env)
	p.terminal = term

	f.line.Feed("\x13")

	for range 6 {
		f.write(t, 0, strings.Repeat(strings.Repeat("x", 48)+"\n", 20))
	}

	if f.written() != 0 {
		t.Fatal("no write waits on the held terminal")
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		for _, k := range "line\r" {
			other.Feed(string(k))
		}
	}()

	for {
		text, ok, err := p.ReadInputLine("> ", 80)
		p.enterWait(errors.Is(err, ErrWait))

		if errors.Is(err, ErrWait) {
			f.env.System.waitForTerminalInput(terminalPoll)
			f.env.pollEvents()

			continue
		}

		if err != nil || !ok || text != "line" {
			t.Fatalf("the read on TTA1: %q, %v, %v", text, ok, err)
		}

		break
	}

	<-done

	if got := other.TakeOutput(); got != "\r> line\r\n" {
		t.Errorf("TTA1's output %q", got)
	}

	if f.written() != 0 || f.line.Output() != "" {
		t.Error("TTA0's output went out while Ctrl/S held it")
	}

	// Keys and writes at once on TTA0.
	f.line.Feed("\x11")

	typed := make(chan struct{})

	go func() {
		defer close(typed)

		for range 50 {
			f.line.Feed("k\x13\x11")
		}
	}()

	for range 50 {
		_, _ = f.env.terminal.Output().Write([]byte("out\n"))
		f.env.pollEvents()
	}

	<-typed
	f.line.Feed("\x11")

	if got := f.line.Output(); !strings.Contains(got, "out\r\n") {
		t.Errorf("TTA0's output has no write: %q", got[:min(len(got), 80)])
	}
}

// slowHangUpLine is a driven virtual line whose HangUp says that it has
// begun and then waits to be let go on: a test sees the terminal's state
// while its line is being hung up.
type slowHangUpLine struct {
	*DrivenVirtualLine

	begun, goOn chan struct{}
}

func (l *slowHangUpLine) HangUp() {
	close(l.begun)
	<-l.goOn

	l.DrivenVirtualLine.HangUp()
}

// TestOutput_endedBeforeDrained: a terminal closed with output still
// queued hangs its line up when the last of it has gone, and says that
// its output has drained only when the line has hung up. Whoever waits
// for a session's last output (Settle, OutputDrained, a virtual line's
// Output) finds the line ended too. With the two the other way round,
// a test that read a session's last output and then asked whether its
// line had hung up was told, on a busy host, that it hadn't
// (multitest's TestShutdownInCommand, 2026-12-27).
func TestOutput_endedBeforeDrained(t *testing.T) {
	f := newOutputFixture(t)
	term := f.env.terminal

	slow := &slowHangUpLine{DrivenVirtualLine: f.line, begun: make(chan struct{}), goOn: make(chan struct{})}
	term.line = slow

	// Ctrl/S holds the queue, so the terminal is closed with a line
	// still to send; Ctrl/Q lets it go.
	f.line.Feed("\x13")
	f.write(t, 0, "last\n")
	term.drv.closeLine(false)

	if term.HungUp() {
		t.Fatal("the line was hung up with output still queued")
	}

	f.line.Feed("\x11")

	select {
	case <-slow.begun:
	case <-time.After(10 * time.Second):
		t.Fatal("the line wasn't hung up once its output had gone")
	}

	// The hang-up has begun and not finished: the output isn't called
	// drained yet.
	if term.OutputDrained() {
		t.Error("the output is called drained before the line has hung up")
	}

	close(slow.goOn)
	term.Settle()

	if !term.HungUp() {
		t.Error("the output has drained and the line hasn't hung up")
	}

	if got := f.line.Output(); !strings.Contains(got, "last") {
		t.Errorf("output %q, want the last write in it", got)
	}
}
