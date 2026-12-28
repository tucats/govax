package corevms

import (
	"testing"

	iodev "github.com/tucats/govax/internal/io"
)

// A driven terminal's characteristics (termchars.go; docs/planning/PHASE-143
// - terminal line editing.md, subtask 6).

// charsFixture is drivenFixture with a function that changes the driven
// terminal's device record, as SET TERMINAL would, and one that reads a
// line with the "> " prompt.
func charsFixture(t *testing.T) (*outputFixture, *iodev.Device, func() string) {
	t.Helper()

	f := newOutputFixture(t)

	rec, ok := f.env.Devices.Find("TTA0")
	if !ok {
		t.Fatal("no TTA0 record")
	}

	_, read := drivenReader(t, f.env)

	return f, rec, func() string {
		t.Helper()

		line, ok, err := read("> ")
		if err != nil || !ok {
			t.Fatalf("the read: %q, %v, %v", line, ok, err)
		}

		return line
	}
}

// TestChars_defaults: a driven terminal with no device record gets one,
// with a new driven terminal's characteristics and its line's size; a
// record with no characteristics is given them.
func TestChars_defaults(t *testing.T) {
	env, _ := fixture()

	line := NewDrivenVirtualLine("vt100", 100, 30)
	env.AddTerminal(NewTerminalOn("TTA7", line))

	d, ok := env.Devices.Find("TTA7")
	if !ok {
		t.Fatal("no record made for a new driven terminal")
	}

	if d.DevClass != iodev.DeviceClassTT || d.DevType != ttTypeVT100 || d.DevBufSize != 100 || d.DevDepend>>24 != 30 {
		t.Errorf("class %d type %d, %d by %d; want a VT100, 100 by 30", d.DevClass, d.DevType, d.DevBufSize, d.DevDepend>>24)
	}

	if d.DevDepend&0xFFFFFF != defaultTTChars || d.DevDepend2 != defaultTT2Chars {
		t.Errorf("characteristics %#x, %#x; want the defaults", d.DevDepend, d.DevDepend2)
	}

	// A record STARTUP.COM made, with no characteristics, and a line with
	// no size.
	env.Devices.Define("TTA8", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT, DevBufSize: 132})
	env.AddTerminal(NewTerminalOn("TTA8", NewDrivenVirtualLine("", 0, 0)))

	if d, _ := env.Devices.Find("TTA8"); d.DevBufSize != 80 || d.DevDepend>>24 != 24 || d.DevDepend2 != defaultTT2Chars {
		t.Errorf("%d by %d, %#x; want 80 by 24 and the defaults", d.DevBufSize, d.DevDepend>>24, d.DevDepend2)
	}
}

// TestChars_editing: LINE_EDITING, INSERT, NOECHO, and NOLOWERCASE, read
// at each read.
func TestChars_editing(t *testing.T) {
	f, rec, read := charsFixture(t)

	// Left, then c: overstrike, by default.
	f.line.Feed("ab\x1b[Dc\r")

	if got := read(); got != "ac" {
		t.Errorf("overstrike: %q, want ac", got)
	}

	rec.DevDepend2 |= tt2Insert
	f.line.Feed("ab\x1b[Dc\r")

	if got := read(); got != "acb" {
		t.Errorf("SET TERMINAL/INSERT: %q, want acb", got)
	}

	// Line editing off: the arrow is dropped.
	rec.DevDepend2 &^= tt2Editing
	f.line.Feed("ab\x1b[Dc\r")

	if got := read(); got != "abc" {
		t.Errorf("SET TERMINAL/NOLINE_EDITING: %q, want abc", got)
	}

	rec.DevDepend |= ttNoEcho
	f.line.TakeOutput()
	f.line.Feed("secret\r")

	if got := read(); got != "secret" || f.line.TakeOutput() != "\r> " {
		t.Errorf("SET TERMINAL/NOECHO: %q; want the line, only the prompt echoed", got)
	}

	rec.DevDepend &^= ttNoEcho | ttLower
	f.line.Feed("abc\r")

	if got := read(); got != "ABC" {
		t.Errorf("SET TERMINAL/NOLOWERCASE: %q, want ABC", got)
	}

	// The write after a read's end starts with the carriage return the
	// read left owed (cursorState.crOwed), and owes its own line feed
	// (drivenState.lfOwed).
	f.line.TakeOutput()
	f.write(t, 0, "out\n")

	if got := f.line.TakeOutput(); got != "\rOUT\r" {
		t.Errorf("SET TERMINAL/NOLOWERCASE output %q, want OUT", got)
	}
}

// TestChars_output: WRAP and the width, MECHTAB, PASTHRU. Each write's
// last line feed is owed until the next (drivenState.lfOwed).
func TestChars_output(t *testing.T) {
	f, rec, _ := charsFixture(t)

	rec.DevBufSize = 10
	f.write(t, 0, "0123456789abc\n")

	if got := f.line.TakeOutput(); got != "0123456789\r\nabc\r" {
		t.Errorf("width 10: %q", got)
	}

	rec.DevDepend &^= ttWrap
	f.write(t, 0, "0123456789abc\n")

	if got := f.line.TakeOutput(); got != "\n0123456789abc\r" {
		t.Errorf("NOWRAP: %q", got)
	}

	f.write(t, 0, "a\tb\n")

	if got := f.line.TakeOutput(); got != "\na\tb\r" {
		t.Errorf("TAB (MECHTAB), the default: %q", got)
	}

	rec.DevDepend &^= ttMechTab
	f.write(t, 0, "a\tb\n")

	if got := f.line.TakeOutput(); got != "\na       b\r" {
		t.Errorf("NOTAB: %q", got)
	}

	rec.DevDepend2 |= tt2PassThru
	f.write(t, 0, "a\tb\n")

	if got := f.line.TakeOutput(); got != "\na\tb\n" {
		t.Errorf("PASTHRU: %q, want it as it is", got)
	}
}

// TestChars_keys: NOTTSYNC makes Ctrl/S an ordinary key; NOTYPE_AHEAD
// drops keys typed with no read; PASTHRU makes Ctrl/H, an editing key,
// data.
func TestChars_keys(t *testing.T) {
	f, rec, read := charsFixture(t)

	rec.DevDepend &^= ttTTSync
	f.write(t, 0, "x\n")
	f.line.Feed("\x13")
	f.write(t, 0, "y\n")

	if got := f.line.TakeOutput(); got != "x\r\ny\r" {
		t.Errorf("NOTTSYNC: Ctrl/S stopped the output: %q", got)
	}

	// The Ctrl/S, an ordinary key with no read, was typed ahead: Ctrl/X
	// empties the type-ahead.
	f.line.Feed("\x18")

	rec.DevDepend |= ttNoTypeahd
	f.env.terminal.refreshChars()
	f.line.Feed("lost")
	f.line.Feed("kept\r")

	// The keys before the read was armed are gone; the read sees none.
	f.line.TakeOutput()

	if n, _ := f.env.terminal.drv.typeAheadCount(); n != 0 {
		t.Errorf("NOTYPE_AHEAD: %d keys typed ahead", n)
	}

	rec.DevDepend &^= ttNoTypeahd
	rec.DevDepend2 |= tt2PassThru
	f.env.terminal.refreshChars()
	f.line.Feed("a\bb\r")

	if got := read(); got != "a\bb" {
		t.Errorf("PASTHRU: %q, want Ctrl/H as data", got)
	}
}

// TestChars_resize: a line that reports a new size sets the record's width
// and page length at the next look.
func TestChars_resize(t *testing.T) {
	f, rec, _ := charsFixture(t)

	f.write(t, 0, "x\n")

	if rec.DevBufSize != 80 || rec.DevDepend>>24 != 24 {
		t.Fatalf("%d by %d before the resize, want 80 by 24", rec.DevBufSize, rec.DevDepend>>24)
	}

	// SET TERMINAL/WIDTH stays until the window changes.
	rec.DevBufSize = 132
	f.write(t, 0, "x\n")

	if rec.DevBufSize != 132 {
		t.Errorf("width %d, want SET TERMINAL's 132 kept", rec.DevBufSize)
	}

	f.line.Resize(120, 40)
	f.write(t, 0, "x\n")

	if rec.DevBufSize != 120 || rec.DevDepend>>24 != 40 || rec.DevDepend&ttWrap == 0 {
		t.Errorf("%d by %d after the resize, want 120 by 40, the characteristics kept", rec.DevBufSize, rec.DevDepend>>24)
	}

	// The size is the far end's to state. One past VMS's largest is the
	// largest: the width sizes buffers, and the page length is a byte,
	// in which 70,000 rows would be 112 (docs/SECURITY.md, S6-3).
	f.line.Resize(4_000_000_000, 70_000)
	f.write(t, 0, "x\n")

	if rec.DevBufSize != MaxTerminalColumns || rec.DevDepend>>24 != MaxTerminalRows {
		t.Errorf("%d by %d after a resize past the limits, want %d by %d",
			rec.DevBufSize, rec.DevDepend>>24, MaxTerminalColumns, MaxTerminalRows)
	}

	if c, r := f.env.terminal.lineSize(); c != MaxTerminalColumns || r != MaxTerminalRows {
		t.Errorf("lineSize %d by %d, want %d by %d", c, r, MaxTerminalColumns, MaxTerminalRows)
	}
}

// TestChars_inquiry: SET TERMINAL/INQUIRE's question (TerminalInquiry) is
// answered with a line's size, and not by a line that reports none, nor
// for a device that isn't a terminal; its answer (Inquired) makes the
// settings a VT100 that size with Scope and a VT100's display
// characteristics, keeping the rest. A login's inquiry
// (InquireLoginTerminal) gives the record the line's size, and a line with
// no size leaves it as it was.
func TestChars_inquiry(t *testing.T) {
	env, _ := fixture()

	line := NewDrivenVirtualLine("vt100", 150, 40)
	env.AddTerminal(NewTerminalOn("TTA7", line))
	env.AddTerminal(NewTerminalOn("TTA8", NewDrivenVirtualLine("", 0, 0)))
	env.Devices.Define("DUA9", iodev.DeviceOptions{})

	if c, r, ok, st := env.TerminalInquiry("TTA7"); !ok || st != 0 || c != 150 || r != 40 {
		t.Errorf("TTA7: %d by %d, %v, %#x; want 150 by 40 answered", c, r, ok, st)
	}

	if _, _, ok, st := env.TerminalInquiry("TTA8"); ok || st != 0 {
		t.Errorf("TTA8, no size: answered %v, status %#x; want no answer, status 0", ok, st)
	}

	if _, _, ok, st := env.TerminalInquiry("DUA9"); ok || st != ssIvDevNam {
		t.Errorf("a disk: answered %v, status %#x; want IVDEVNAM", ok, st)
	}

	// An LA36's settings, hardcopy, with Wrap and Escape.
	s := TerminalSettings{Type: 32, Width: 132, Page: 66, Characteristics: ttWrap | ttEscape}
	s.Inquired(150, 40)

	if s.Type != uint8(ttTypeVT100) || s.Width != 150 || s.Page != 40 {
		t.Errorf("type %d, %d by %d; want a VT100, 150 by 40", s.Type, s.Width, s.Page)
	}

	if s.Characteristics != ttWrap|ttEscape|ttScope || s.Extended != inquiredTT2Chars {
		t.Errorf("characteristics %#x, %#x; want Wrap, Escape, Scope and the display's", s.Characteristics, s.Extended)
	}

	// A login: a record STARTUP.COM's DEFINE/DEVICE made 80 by 24.
	rec, _ := env.Devices.Find("TTA7")
	defaultChars(rec, 80, 24)

	env.terminal = env.System.Terminal("TTA7")
	env.InquireLoginTerminal()

	if rec.DevBufSize != 150 || rec.DevDepend>>24 != 40 {
		t.Errorf("after the login's inquiry %d by %d, want 150 by 40", rec.DevBufSize, rec.DevDepend>>24)
	}

	rec8, _ := env.Devices.Find("TTA8")
	rec8.DevBufSize = 100

	env.terminal = env.System.Terminal("TTA8")
	env.InquireLoginTerminal()

	if rec8.DevBufSize != 100 {
		t.Errorf("no size: width %d after the login's inquiry, want 100 kept", rec8.DevBufSize)
	}
}
