package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmsdef"
)

// A driven terminal's characteristics (docs/planning/PHASE-143 - terminal
// line editing.md, Decision 13).
//
// A terminal's characteristics live in its device record, where VMS keeps
// them in the UCB: the type in DevType, the width in DevBufSize, the TT$M_
// bits and the page length in DevDepend, the TT2$M_ bits in DevDepend2
// (ttdriver.go). IO$_SETMODE, SET TERMINAL, and DEFINE/DEVICE change them
// there. A driven terminal obeys them: it reads the record each time a
// read is armed and each time it is written (refreshChars), so a change
// takes effect at the next read or write, and keeps what it read, decoded,
// for the line's goroutine (termChars).
//
// # A new driven terminal
//
// A driven terminal whose record is missing, or has no characteristics at
// all (a record DEFINE/DEVICE made with none), gets the characteristics of
// the User's Manual's SHOW TERMINAL example (2.8): a VT100 with Echo,
// Type_ahead, Lowercase, Tab, Wrap, Scope, Broadcast, Hostsync, TTsync,
// Eightbit, Line Editing, Overstrike editing, ANSI_CRT, Advanced_video,
// DEC_CRT, DEC_CRT2, and Edit_mode, 80 columns by 24 lines unless its line
// reports a size.
//
// # Two sets
//
// VMS keeps two sets of a terminal's characteristics (docs/planning/
// PHASE-150 - operators and users.md, Decision 15): the current ones,
// which IO$_SETMODE and SET TERMINAL change and the driver obeys, and the
// permanent ones, which IO$_SETCHAR and SET TERMINAL/PERMANENT change,
// with the current ones (LOG_IO or PHY_IO). IO$_SENSEMODE, SHOW TERMINAL,
// and $GETDVI read the current set; IO$_SENSECHAR and SHOW
// TERMINAL/PERMANENT the permanent one. The current set is the record's
// own fields; the permanent set is its Permanent, taken from the current
// one before that first changes (keepPermanent), so that it is what the
// record was made with: an idle unit's values (interactive.go), or a
// terminal's first characteristics.
//
// When a session ends, its unit's current set returns to the permanent
// one, so that what a user changed for a session is gone at the next
// login. A login starts from a new driven terminal's characteristics, as
// if SET TERMINAL/INQUIRE had asked the terminal what it is; on a unit
// whose permanent set has been changed, it starts from that set instead,
// with the inquiry's answer laid over it: the type, the line's size, and
// the display's characteristics (govax's choice, unconfirmed). Process 1
// in single-user govax logs in the same way (InquireLoginTerminal).
//
// # SET TERMINAL/INQUIRE
//
// govax is the terminal driver, so its inquiry sends the terminal no
// escape sequence: the line already knows the window's size (the host
// terminal's, an SSH client's window-change). SET TERMINAL/INQUIRE lays
// the same answer over the current set (TerminalInquiry): a VT100 of the
// line's size, or 80 by 24 with /INQUIRE=OLD, as the DCL Dictionary says
// of VMS before V6.2. A line that reports no size (a batch job's, a
// script's) gives no answer, and nothing changes, without a message, as
// the manual says of a terminal whose response isn't recognized.
//
// # A resized window
//
// VMS's terminals don't change size by themselves; a window does. When a
// driven terminal's line reports a size other than the one it reported at
// the last look, the record's width and page length become the new size
// (govax's choice). The size is looked at when the characteristics are.

// The characteristics' bits, from $TTDEF and $TT2DEF.
var (
	ttNoEcho    = vmsdef.Symbols["TT$M_NOECHO"]
	ttNoTypeahd = vmsdef.Symbols["TT$M_NOTYPEAHD"]
	ttLower     = vmsdef.Symbols["TT$M_LOWER"]
	ttMechTab   = vmsdef.Symbols["TT$M_MECHTAB"]
	ttMechForm  = vmsdef.Symbols["TT$M_MECHFORM"]
	ttWrap      = vmsdef.Symbols["TT$M_WRAP"]
	ttScope     = vmsdef.Symbols["TT$M_SCOPE"]
	ttHostSync  = vmsdef.Symbols["TT$M_HOSTSYNC"]
	ttTTSync    = vmsdef.Symbols["TT$M_TTSYNC"]
	ttEightBit  = vmsdef.Symbols["TT$M_EIGHTBIT"]
	ttEscape    = vmsdef.Symbols["TT$M_ESCAPE"]

	tt2Editing  = vmsdef.Symbols["TT2$M_EDITING"]
	tt2Insert   = vmsdef.Symbols["TT2$M_INSERT"]
	tt2PassThru = vmsdef.Symbols["TT2$M_PASTHRU"]
	tt2AnsiCRT  = vmsdef.Symbols["TT2$M_ANSICRT"]
	tt2AVO      = vmsdef.Symbols["TT2$M_AVO"]
	tt2DecCRT   = vmsdef.Symbols["TT2$M_DECCRT"]
	tt2DecCRT2  = vmsdef.Symbols["TT2$M_DECCRT2"]
	tt2Edit     = vmsdef.Symbols["TT2$M_EDIT"]

	ttTypeVT100 = vmsdef.Symbols["TT$_VT100"]
)

// The characteristics a new driven terminal has (this file's opening
// comment): the TT$M_ bits and the TT2$M_ bits.
var (
	defaultTTChars  = ttLower | ttMechTab | ttWrap | ttScope | ttHostSync | ttTTSync | ttEightBit
	defaultTT2Chars = tt2Editing | tt2AnsiCRT | tt2AVO | tt2DecCRT | tt2DecCRT2 | tt2Edit
)

// The size a new driven terminal has when its line reports none.
const (
	defaultColumns = 80
	defaultRows    = 24
)

// drivenDevChar is the device characteristics (DEVCHAR) a driven
// terminal's record is made with when it has none: those STARTUP.COM gives
// TTA0:.
const drivenDevChar = 201588743

// termChars are the characteristics a driven terminal obeys, decoded
// (Decision 13).
type termChars struct {
	noEcho, noTypeAhead, lower, mechTab, mechForm, wrap, ttSync, escape bool
	editing, insert, passThru, ansi                                     bool
	width, page                                                         int
}

// decodeChars is the characteristics in device record d.
func decodeChars(d *iodev.Device) termChars {
	tt, tt2 := d.DevDepend, d.DevDepend2

	width := int(d.DevBufSize)
	if width <= 0 {
		width = defaultColumns
	}

	return termChars{
		noEcho:      tt&ttNoEcho != 0,
		noTypeAhead: tt&ttNoTypeahd != 0,
		lower:       tt&ttLower != 0,
		mechTab:     tt&ttMechTab != 0,
		mechForm:    tt&ttMechForm != 0,
		wrap:        tt&ttWrap != 0,
		ttSync:      tt&ttTTSync != 0,
		escape:      tt&ttEscape != 0,
		editing:     tt2&tt2Editing != 0,
		insert:      tt2&tt2Insert != 0,
		passThru:    tt2&tt2PassThru != 0,
		ansi:        tt2&(tt2AnsiCRT|tt2DecCRT) != 0,
		width:       width,
		page:        int(tt >> 24),
	}
}

// defaultChars gives d, a driven terminal's record, the characteristics
// of a new driven terminal, columns by rows.
func defaultChars(d *iodev.Device, columns, rows int) {
	d.DevClass = iodev.DeviceClassTT
	d.DevType = ttTypeVT100
	d.DevBufSize = uint32(columns)
	d.DevDepend = defaultTTChars | uint32(rows&0xFF)<<24
	d.DevDepend2 = defaultTT2Chars

	if d.DevChar == 0 {
		d.DevChar = drivenDevChar
	}
}

// inquiredTT2Chars are the TT2$M_ bits an inquiry sets at a login on a
// unit whose permanent set has been changed (this file's opening
// comment): a VT100's display.
var inquiredTT2Chars = tt2AnsiCRT | tt2AVO | tt2DecCRT | tt2DecCRT2 | tt2Edit

// loginChars gives d, the device record of a unit a session is starting
// on, the characteristics the session starts with (this file's opening
// comment), columns by rows.
func loginChars(d *iodev.Device, columns, rows int) {
	keepPermanent(d)

	if !d.Permanent.Changed {
		defaultChars(d, columns, rows)

		return
	}

	setCurrentChars(d, inquiredChars(d.Permanent, columns, rows))
	d.DevClass = iodev.DeviceClassTT
}

// inquiredChars is set c with a terminal inquiry's answer laid over it
// (this file's opening comment): a VT100, columns by rows, Scope, and a
// VT100's display characteristics. The rest of c is kept. A login's
// inquiry and SET TERMINAL/INQUIRE's are this one.
func inquiredChars(c iodev.TerminalChars, columns, rows int) iodev.TerminalChars {
	c.Type = ttTypeVT100
	c.BufSize = uint32(columns)
	c.Depend = c.Depend&0xFFFFFF | ttScope | uint32(rows&0xFF)<<24
	c.Depend2 |= inquiredTT2Chars

	return c
}

// InquireLoginTerminal is the terminal inquiry at process 1's login in
// single-user govax, as a session's login makes it on its unit
// (startSession): the console's characteristics, which STARTUP.COM's
// DEFINE/DEVICE made 80 columns by 24 lines, take the size of the window
// govax runs in. A line that reports no size (govax's input or output
// isn't a terminal) gives no answer, and the terminal keeps the
// characteristics it has. The machine's.
func (env *Environment) InquireLoginTerminal() {
	t := env.terminal
	if t == nil {
		return
	}

	columns, rows := boundSize(t.line.Size())
	if columns <= 0 || rows <= 0 {
		return
	}

	if rec := t.record(); rec != nil {
		loginChars(rec, columns, rows)
		t.refreshChars()
	}
}

// currentChars is d's current set of characteristics.
func currentChars(d *iodev.Device) iodev.TerminalChars {
	return iodev.TerminalChars{Type: d.DevType, BufSize: d.DevBufSize, Depend: d.DevDepend, Depend2: d.DevDepend2}
}

// setCurrentChars makes c d's current set of characteristics.
func setCurrentChars(d *iodev.Device, c iodev.TerminalChars) {
	d.DevType, d.DevBufSize, d.DevDepend, d.DevDepend2 = c.Type, c.BufSize, c.Depend, c.Depend2
}

// keepPermanent takes d's permanent set from its current one, if it has
// none yet (this file's opening comment): called before the current set
// changes.
func keepPermanent(d *iodev.Device) {
	if !d.Permanent.Kept {
		d.Permanent = currentChars(d)
		d.Permanent.Kept = true
	}
}

// permanentChars is d's permanent set of characteristics.
func permanentChars(d *iodev.Device) iodev.TerminalChars {
	keepPermanent(d)

	return d.Permanent
}

// setPermanentChars makes c d's permanent set of characteristics, as
// IO$_SETCHAR and SET TERMINAL/PERMANENT do.
func setPermanentChars(d *iodev.Device, c iodev.TerminalChars) {
	c.Kept, c.Changed = true, true
	d.Permanent = c
}

// restorePermanent returns d's current set to its permanent one, as at
// the end of a session: a record with no permanent set kept has had no
// other.
func restorePermanent(d *iodev.Device) {
	if d.Permanent.Kept {
		setCurrentChars(d, d.Permanent)
	}
}

// MaxTerminalColumns and MaxTerminalRows are the largest width and page
// length a terminal has: VMS's limits (SET TERMINAL/WIDTH's 511 and
// /PAGE's 255; the page length is a byte of the device's characteristics).
const (
	MaxTerminalColumns = 511
	MaxTerminalRows    = 255
)

// boundSize holds a size that a terminal's line reports to VMS's limits.
// The size is the far end's to state (an SSH client's window, in 32
// bits; a browser's), and the width becomes the terminal's device buffer
// size, by which RMS sizes a read's buffer and the commands lay out what
// they write. The listeners bound what they take; this is the one place
// that every line's size passes, whatever the line (docs/SECURITY.md,
// finding S6-3).
func boundSize(columns, rows int) (int, int) {
	return min(columns, MaxTerminalColumns), min(rows, MaxTerminalRows)
}

// lineSize is the size t's line reports, held to VMS's limits, or the
// default size where it reports none.
func (t *Terminal) lineSize() (columns, rows int) {
	columns, rows = boundSize(t.line.Size())
	if columns <= 0 || rows <= 0 {
		return defaultColumns, defaultRows
	}

	return columns, rows
}

// record is t's device record in its System's device table, made with a
// new driven terminal's characteristics if there is none, or given them if
// it has none; nil for a terminal in no System's table, or a System with
// no device table. The machine's.
func (t *Terminal) record() *iodev.Device {
	if t.sys == nil || t.sys.Devices == nil || t.device == "" {
		return nil
	}

	d, found := t.sys.Devices.Find(t.device)
	if !found {
		d = t.sys.Devices.Define(t.device, iodev.DeviceOptions{DevClass: iodev.DeviceClassTT})
	}

	if d.DevDepend == 0 && d.DevDepend2 == 0 {
		columns, rows := t.lineSize()
		defaultChars(d, columns, rows)
	}

	return d
}

// refreshChars reads t's characteristics from its device record into its
// driver (this file's opening comment), first giving the record the
// line's size if the line reports a new one. A terminal with no record has
// a new driven terminal's characteristics, its line's size. The machine's.
func (t *Terminal) refreshChars() {
	d := t.drv
	if d == nil {
		return
	}

	columns, rows := boundSize(t.line.Size())
	resized := columns > 0 && rows > 0 && (columns != d.lineColumns || rows != d.lineRows)

	var chars termChars

	if rec := t.record(); rec != nil {
		if resized && d.lineColumns != 0 {
			keepPermanent(rec)
			rec.DevBufSize = uint32(columns)
			rec.DevDepend = rec.DevDepend&0xFFFFFF | uint32(rows&0xFF)<<24
		}

		chars = decodeChars(rec)
	} else {
		var rec iodev.Device

		c, r := t.lineSize()
		defaultChars(&rec, c, r)
		chars = decodeChars(&rec)
	}

	d.mu.Lock()
	d.chars = chars

	if resized {
		d.lineColumns, d.lineRows = columns, rows
	}

	d.mu.Unlock()
}

// resizeLine is a Line that says when its far end's window has changed
// size (an SSH session's window-change): TakeResize reports whether it
// has since the last call. Any goroutine may call it.
type resizeLine interface {
	TakeResize() bool
}

// serviceResizes gives each terminal whose line's window has changed its
// new size at once, rather than at its next read: a session waiting at
// its prompt has armed its read already. The machine's.
func (sys *System) serviceResizes() {
	for _, t := range sys.terminals {
		if r, ok := t.line.(resizeLine); ok && r.TakeResize() {
			t.refreshChars()
		}
	}
}

// ScreenSize is t's width and page length as SET TERMINAL/WIDTH and /PAGE
// leave them: its device record's, or, for a terminal with none, its
// line's size. A page under 2 lines (SET TERMINAL/PAGE=0) gives the line's
// length, or a new driven terminal's. The machine's.
func (t *Terminal) ScreenSize() (columns, rows int) {
	t.refreshChars()

	if rec := t.record(); rec != nil {
		chars := decodeChars(rec)
		columns, rows = chars.width, chars.page
	} else {
		columns, rows = t.lineSize()
	}

	if rows < 2 {
		_, rows = t.lineSize()
	}

	return columns, rows
}

// IsConsole reports whether t is sys's console terminal, the operator's
// (ConsoleDevice).
func (t *Terminal) IsConsole(sys *System) bool {
	return terminalName(t.device) == terminalName(sys.ConsoleDevice())
}
