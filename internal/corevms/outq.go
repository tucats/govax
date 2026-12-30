package corevms

import (
	"bytes"
	"slices"

	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/ttline"
	"github.com/tucats/govax/internal/vmsdef"
)

// A driven terminal's output (docs/planning/PHASE-143 - terminal line
// editing.md, Decision 12).
//
// On VMS a terminal's output doesn't go straight to the wire: the driver
// queues it, formats it on the way (a new line, tabs, wrapping at the
// width), and sends it as fast as the line takes it. Keys can stop it
// (Ctrl/S), start it again (Ctrl/Q), or throw it away (Ctrl/O), and a
// program's output never lands in the middle of a line being typed.
// govax's driven terminal does the same.
//
// # The queue
//
// Everything a driven terminal sends goes into one queue of chunks: the
// echo of keys, and the writes of programs, formatted. A goroutine
// (drain) sends them to the line, one at a time, outside the driver's
// lock, so a slow line holds up nobody but itself; it runs only while
// there is something to send, and Ctrl/S stops it. A chunk remembers
// whether it is echo: Ctrl/O throws away the writes still queued, never
// the echo.
//
// # Formatting
//
// A write is formatted as it is queued (format): a newline becomes CR LF,
// a tab becomes spaces to the next stop of 8 (without MECHTAB), a form
// feed becomes line feeds to the top of the next page and a vertical tab
// four line feeds (both without MECHFORM),
// and a character that would pass the width starts a new row (with WRAP),
// unless the write has IO$M_NOFORMAT. The column the cursor is at is kept
// across everything queued, the echo too, so a write after a prompt knows
// where it starts.
//
// # Writes during a read
//
// A read is *started* once a key has gone into its line (the I/O User's
// Reference Manual, 5.1.2.1, and the Internals book, 19.4.1). From then
// until it ends, a write waits, unless it is a breakthrough write
// (IO$M_BREAKTHRU) or the read echoes nothing. A write that does go out
// while a line is shown (before the read started, or breaking through)
// is put on a row of its own; the prompt and the line are not shown again
// after it (the probe: neither after a write before the read started nor
// after a breakthrough write), unless the write has IO$M_REFRESH. A timed
// read's time starts again (table 5.6).
//
// Who waits depends on the writer:
//
//   - a $QIO write is left pending, in the terminal's queue of writes
//     (Terminal.writes), and completes when it is queued (serviceWrites);
//   - the synchronous writers (RMS's $PUT to the terminal, PutOutput, the
//     DECC$ and EXE$ output shims) wait in the scheduler before writing,
//     in LEF (awaitTerminalOutput), and write when they are called again;
//   - any other write (a notice to the terminal, a process with the
//     scheduler off) is never made to wait: it is held in the driver
//     (drivenState.held) and queued when the read ends.
//
// # The water marks
//
// A writer also waits while the queue holds more than highWater bytes,
// until the line has taken it below lowWater: a program writing faster
// than the line takes it is held back, as VMS holds it, instead of the
// queue growing without end.

// The output queue's water marks, in bytes (govax's choice; Decision 12).
// A writer waits once the queue passes highWater, until it drains below
// lowWater. A virtual line or a host terminal takes 4 KB at once, so a
// program is held back only by a slow line or Ctrl/S.
const (
	highWater = 4096
	lowWater  = 1024
)

// noticeBacklog is the most a terminal's queue may hold for a broadcast
// to be queued after it (govax's choice, 16 times highWater: about sixty
// of OPCOM's alarms). A broadcast never waits at the water marks, so a
// terminal whose line doesn't drain (Ctrl/S held, a connection gone
// quiet) would otherwise take every message sent to it into the host's
// memory. One past it is dropped, the terminal counted as refusing it,
// as VMS's OPCOM gives up on a terminal whose $BRKTHRU write times out
// (docs/planning/PHASE-192 - device security.md, subtask 13: a security
// alarm or a REQUEST sent in a loop).
const noticeBacklog = 16 * highWater

// takesNotice reports whether the queue has room for a broadcast:
// it holds less than noticeBacklog, or a write would go nowhere (a
// hang-up, Ctrl/O).
func (d *drivenState) takesNotice() bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.hung || d.discard || d.pendingBytes < noticeBacklog
}

// outputEcho is the echo of Ctrl/O, which turns output off and on: "Output
// off" or "Output on" (ttline.Notice) on a line of its own, as
// interruptEcho writes Interrupt, a blank row after it. The probe saw
// "Output off" so, in reverse video on a VT100, and DCL's prompt after
// the blank row (testdata/mu151's case T07); "Output on" is written the
// same way (unconfirmed: neither probe saw one). d.mu is held.
func (d *drivenState) outputEcho(off bool) string {
	word := "Output on"
	if off {
		word = "Output off"
	}

	return d.notice(word)
}

// The write modifiers, from $IODEF.
var (
	ioModBreakthru = ioCode("IO$M_BREAKTHRU")
	ioModRefresh   = ioCode("IO$M_REFRESH")
	ioModCanCtrlO  = ioCode("IO$M_CANCTRLO")
	ioModNoFormat  = ioCode("IO$M_NOFORMAT")
	ioWritePBlk    = ioCode("IO$_WRITEPBLK")
)

// ssControlO is the status of a write that Ctrl/O threw away.
var ssControlO = vmsdef.Symbols["SS$_CONTROLO"]

// writeOpts is how one write goes out: breakthru is never held by a read
// or the water mark; noFormat is sent as it is; canCtrlO turns Ctrl/O off
// first.
type writeOpts struct {
	breakthru, noFormat, canCtrlO, refresh bool

	// ownRow puts the write on a row of its own even when no line is
	// being typed: a new line first if the cursor isn't at the start of a
	// row, a carriage return if it is (Ctrl/T's line, ctrlt.go).
	ownRow bool

	// overprint says the write is a record whose carriage control puts
	// nothing before it (a print record's prefix of 0, FORTRAN's "+"),
	// written after a line that ended. VMS's terminal is sent a line
	// feed before a line and a carriage return after it, so such a
	// record is written over the line before; the line feed that the
	// line's end left owed (drivenState.lfOwed) is the one such a record
	// doesn't have, and isn't sent. VMS 7.1's TYPE of a print file wrote
	// "01 8D second\r00 8D nothing before\r" (testdata/fil211's T01).
	overprint bool
}

// outChunk is one piece of the output queue: bytes ready for the line,
// and whether they are echo, which Ctrl/O keeps.
type outChunk struct {
	data []byte
	echo bool
}

// heldWrite is a write that never waits, held while a read is started.
type heldWrite struct {
	data []byte
	opts writeOpts
}

// cursorState is where the terminal's cursor is after what has been
// queued: its column, whether the last byte was a carriage return (so a
// newline after it is a line feed alone), and how far into an escape
// sequence the output is (escNone, escStart, escCSI), whose bytes take no
// columns.
//
// It also keeps three things VMS's driver writes by (docs/planning/
// PHASE-177 - connections.md, subtask 3):
//
//   - open: VMS's driver would have the cursor away from the left
//     margin. A character that takes a column opens the row, and so does
//     an escape sequence in a formatted write, whose characters VMS's
//     driver counts as printing; a carriage return (a formatted newline's
//     too) closes it, a line feed alone leaves it as it was. A line
//     read's prompt on an open row starts with CR LF (promptText): VMS's
//     DCL prompted after CR LF when EDT's leaving sequence ended
//     "\r\x1b>", and after a CR alone when EDT's QUIT ended "\x1b>\r"
//     or SET TERMINAL's unformatted "\x1b[?3l\x1b>" followed a line's
//     end (testdata/edt166, edt168, tt143); it prompted after CR LF
//     following LOGINOUT's "22:21\r" and SET TERMINAL/INQUIRE's
//     formatted sequences (testdata/exit175).
//   - crOwed: a line read has just ended its row (Return's CR LF, or
//     Ctrl/Z's Exit), and the next formatted write starts with a carriage
//     return: VMS's first record after a command read starts with one
//     ("MK\r\n\rENDMARK"). An unformatted write between leaves it owed
//     (SET TERMINAL's "\x1b[?3h\x1b>\r%DELETE").
//   - crlfOwed: a record read (RMS's $GET) has ended with its row open,
//     its terminator not echoed as a line's end (an escape sequence,
//     RAB$V_RNF's Ctrl/U, RAB$V_RNE's Return), and the next formatted
//     write starts with CR LF: VMS 7.1 wrote "G> AB\r\n#G1" after AB
//     and PF1, and "G> \r\n#G1" after RAB$V_RNE's SECRET and Return
//     (testdata/get190's G17, G18, G22).
//   - blankOwed: a notice (Interrupt, Output off) has ended its row, and
//     the blank row VMS leaves after one is owed: the next formatted
//     write, or a prompt but a record read's, starts with CR LF
//     (noticeEnd).
//   - bare: a notice (Interrupt, Output off) has just ended its row,
//     or a timed line read that ran out has ended its row (expireLine),
//     and a prompt after it starts with no carriage return of its own.
//
// And line, the rows the terminal has moved down since the top of its
// page, by every line feed sent, the echo's too: a form feed at a
// terminal without MECHFORM is the line feeds from there to the next
// page's top (formFeed).
type cursorState struct {
	col     int
	afterCR bool
	esc     int
	line    int

	open, crOwed, crlfOwed, blankOwed, bare bool
}

// newRow is the cursor at the start of the next row, after a CR LF sent
// from st: its page's line moves down one.
func (st cursorState) newRow() cursorState {
	return cursorState{line: st.line + 1}
}

// lines is st with the line feeds in p, sent as they are, counted.
func (st cursorState) lines(p []byte) cursorState {
	st.line += bytes.Count(p, []byte{'\n'})

	return st
}

// The states of cursorState.esc.
const (
	escNone = iota
	escStart
	escCSI
)

// outFormat is how a write is formatted: raw sends it as it is
// (IO$M_NOFORMAT); otherwise tabs become spaces unless mechTab, a form
// feed becomes line feeds unless mechForm (nothing if page is 0), a character
// past width starts a new row if wrap, and lowercase letters become
// uppercase if upcase.
type outFormat struct {
	raw, mechTab, mechForm, wrap, upcase bool
	width, page                          int
}

// format is p as it goes to the line from cursor st with formatting f,
// and the cursor after it.
func format(p []byte, st cursorState, f outFormat) ([]byte, cursorState) {
	out := make([]byte, 0, len(p)+len(p)/8)

	// The carriage return a line read's end left owed starts the next
	// formatted write, unless it starts with its own; an unformatted one
	// leaves it owed.
	if st.crOwed && !f.raw && len(p) > 0 {
		if p[0] != '\r' {
			out = append(out, '\r')
			st.col, st.afterCR = 0, true
		}

		st.crOwed = false
	}

	// The blank row a notice left owed.
	if st.blankOwed && !f.raw && len(p) > 0 {
		out = append(out, '\r', '\n')
		st.col, st.open, st.afterCR = 0, false, false
		st.line++
		st.blankOwed = false
	}

	// The CR LF an open record read left owed, unless the write starts
	// a row of its own.
	if st.crlfOwed && !f.raw && len(p) > 0 {
		if p[0] != '\r' && p[0] != '\n' {
			out = append(out, '\r', '\n')
			st.col, st.open, st.afterCR = 0, false, false
			st.line++
		}

		st.crlfOwed = false
	}

	for _, b := range p {
		st.bare = false

		// VMS's driver counts an escape sequence's characters in a
		// formatted write as printing (open), though they take no column
		// here.
		if !f.raw && (b == 0x1B || st.esc != escNone) {
			st.open = true
		}

		switch {
		case st.esc == escStart:
			// ESC [ starts a control sequence. Otherwise an escape
			// sequence is ESC, any intermediate characters (space to
			// "/"), and a final character: ESC > is two, ESC ) B three
			// (the VT100 User Guide's escape sequences).
			switch {
			case b == '[':
				st.esc = escCSI
			case b < 0x20 || b > 0x2F:
				st.esc = escNone
			}

			out = append(out, b)

		case st.esc == escCSI:
			// A control sequence ends at its final character.
			if b >= 0x40 && b <= 0x7E {
				st.esc = escNone
			}

			out = append(out, b)

		case b == 0x1B:
			st.esc = escStart
			out = append(out, b)

		case b == '\n' && !f.raw:
			if !st.afterCR {
				out = append(out, '\r')
			}

			out = append(out, '\n')
			st.col, st.open = 0, false
			st.line++

		case b == '\n':
			// A line feed in a write sent as it is still moves the
			// terminal down a row.
			out = append(out, b)
			st.line++

		case b == ttFormFeed && !f.raw:
			out, st = formFeed(out, st, f)

		case b == ttVerticalTab && !f.raw && !f.mechForm:
			for range ttVerticalTabLines {
				out = append(out, '\n')
			}

			st.line += ttVerticalTabLines

		case b == '\r':
			out = append(out, b)
			st.col, st.open = 0, false

		case b == '\b':
			out = append(out, b)
			st.col = max(st.col-1, 0)

		case b == '\t':
			stop := (st.col/ttTabStop + 1) * ttTabStop
			if !f.raw && f.wrap && f.width > 0 {
				stop = min(stop, max(f.width, st.col))
			}

			if f.raw || f.mechTab {
				out = append(out, b)
			} else {
				for range stop - st.col {
					out = append(out, ' ')
				}
			}

			st.col = stop

		case b < 0x20 || b == 0x7F:
			// Another control character takes no column.
			out = append(out, b)

		case b&0xC0 == 0x80:
			// The rest of a UTF-8 character takes no column of its own.
			out = append(out, b)

		default:
			if !f.raw && f.wrap && f.width > 0 && st.col >= f.width {
				out = append(out, '\r', '\n')
				st.col = 0
				st.line++
			}

			if f.upcase && !f.raw && b >= 'a' && b <= 'z' {
				b -= 'a' - 'A'
			}

			out = append(out, b)
			st.col++
			st.open = true
		}

		st.afterCR = b == '\r'
	}

	return out, st
}

// formFeed appends a form feed in a formatted write to out, from cursor
// st, and returns the cursor after it. At a terminal with MECHFORM (SET
// TERMINAL/FORM) the form feed is sent, and the terminal is at the top of
// a page. At one whose page length is 0 it is nothing: VMS 7.1 sent no
// line feed for DUMP's form feed at SET TERMINAL/PAGE=0 (testdata/
// ana163's DUMP/RECORD, its heading on the row after the command's).
// Otherwise it is line feeds
// to the top of the next page, the page's length less the rows moved
// down since the top of this one, then a carriage return, as the I/O
// User's Reference Manual's 5.3.2 says ("the number of line feeds
// generated depends on the current page position and the length of the
// page. By producing a carriage return after the last line feed, a form
// feed also moves the cursor to the left margin").
//
// VMS 7.1's counts fit that (testdata/xch178's T03 and DUMP's page
// breaks, testdata/edt172's F01 at pages of 24 and 10), each record's
// line feed before it counted. Its carriage return, though, came among
// the line feeds, not after them, at a place no rule of the page
// settles (20 of 23 line feeds, then the CR, at a page of 24; 8 of 9 at
// a page of 10): govax sends it after the last, as the manual says
// (DEVIATIONS.md). And xch178's T01 sent one line feed more than the
// rows counted from DUMP's last page break would give (unconfirmed:
// something between counted no row at VMS).
func formFeed(out []byte, st cursorState, f outFormat) ([]byte, cursorState) {
	if f.mechForm {
		out = append(out, ttFormFeed)
		st.line = 0

		return out, st
	}

	if f.page <= 0 {
		return out, st
	}

	for range f.page - st.line%f.page {
		out = append(out, '\n')
	}

	out = append(out, '\r')
	st.col, st.line, st.open = 0, 0, false

	return out, st
}

// ttTabStop is the driver's tab spacing: a stop every 8 columns (the I/O
// User's Reference Manual, table 5.1).
const ttTabStop = 8

// outFormat is how a write is formatted on this terminal now, by its
// characteristics (Decision 13): PASTHRU formats nothing, as
// IO$M_NOFORMAT; NOLOWERCASE makes letters uppercase. d.mu is held.
func (d *drivenState) outFormat(raw bool) outFormat {
	c := d.chars

	return outFormat{
		raw: raw || c.passThru, mechTab: c.mechTab, mechForm: c.mechForm,
		wrap: c.wrap, upcase: !c.lower, width: c.width, page: c.page,
	}
}

// queue adds data to the output queue, and starts the drain. d.mu is
// held.
func (d *drivenState) queue(data []byte, echo bool) {
	if d.hung {
		return
	}

	// A formatted write's owed line feed goes first (drivenState.lfOwed).
	if d.lfOwed {
		d.lfOwed = false
		data = append([]byte("\n"), data...)
	}

	if len(data) == 0 {
		return
	}

	// The cursor is at the start of a console message's row: output that
	// would write over it moves down a row first (consolemsg.go).
	if d.onMessage {
		d.onMessage = false

		if !bytes.HasPrefix(data, []byte("\n")) && !bytes.HasPrefix(data, []byte("\r\n")) {
			data = append([]byte("\n"), data...)
		}
	}

	d.pending = append(d.pending, outChunk{data: data, echo: echo})
	d.pendingBytes += len(data)

	if d.pendingBytes > highWater {
		d.full = true
	}

	d.kick()
}

// echo queues p, the driver's own echo, and moves the cursor past it.
// d.mu is held.
func (d *drivenState) echo(p []byte) {
	if len(p) == 0 {
		return
	}

	_, d.cursor = format(p, d.cursor, outFormat{raw: true})
	d.queue(p, true)
}

// echoEditor queues echo, the editor's, and takes the cursor's column
// from the editor, which knows where its edits left it. d.mu is held.
func (d *drivenState) echoEditor(echo []byte) {
	if len(echo) == 0 {
		return
	}

	d.queue(echo, true)

	// A row the read's own Return ended (Return as data, or at a read-
	// verify field's ANY position) owes a carriage return, as a finished
	// line's does: VMS 7.1 wrote Ctrl/Y's notice after "\r" there
	// (testdata/get190b's V43; Return as data's, unconfirmed).
	col := d.editor.Column()
	d.cursor = cursorState{col: col, open: col != 0, line: d.cursor.lines(echo).line,
		crOwed: col == 0 && bytes.HasSuffix(echo, []byte("\r\n"))}
}

// kick starts the drain if there is something to send and nothing stops
// it. d.mu is held.
func (d *drivenState) kick() {
	if d.draining || d.stopped || len(d.pending) == 0 {
		return
	}

	d.draining = true

	go d.drain()
}

// drain sends the output queue to the line until it is empty or Ctrl/S
// stops it: the terminal's connection goroutine for output. Each chunk is
// written outside the lock. When the queue falls below the low-water mark
// the writers waiting for it are woken.
func (d *drivenState) drain() {
	d.mu.Lock()

	for len(d.pending) > 0 && !d.stopped && !d.hung {
		c := d.pending[0]
		d.pending = d.pending[1:]
		d.pendingBytes -= len(c.data)

		d.mu.Unlock()
		_, _ = d.t.line.Write(c.data)
		d.mu.Lock()
	}

	hangUp := d.closing && len(d.pending) == 0 && !d.hung
	giveBack := d.giveBack

	// A line that is to end is ended, hung up or given back, before the
	// drain says it is done, so that whoever waits for the output (settle,
	// OutputDrained) finds the line ended too. With the hang-up after,
	// one who had waited for a session's last output and then asked
	// whether its line had hung up could ask between the two, and be
	// told that it hadn't.
	if hangUp {
		d.mu.Unlock()
		d.endLine(giveBack)
		d.mu.Lock()
	}

	d.draining = false
	d.changed.Broadcast()

	wake := d.relieved()

	d.mu.Unlock()

	if wake != nil {
		wake()
	}
}

// closeLine hangs up the line, or with release gives it back
// (consoleline.go), once the output queue has drained: at once if it is
// empty, else when the drain empties it (a queue Ctrl/S holds waits for
// Ctrl/Q). The session that wrote it is over (completeInteractive). The
// machine's.
func (d *drivenState) closeLine(release bool) {
	d.mu.Lock()

	// The last line's owed line feed: never sent at a line given back,
	// where the console's dialog starts on the row, as on VMS; sent
	// before a hang-up, so that whatever the far end shows next (a
	// host's shell, at govax's end) starts on a row of its own.
	if release {
		d.lfOwed = false
	} else {
		d.queue(nil, false)
	}

	d.closing, d.giveBack = true, release
	now := !d.draining && len(d.pending) == 0 && !d.hung
	d.mu.Unlock()

	if now {
		d.endLine(release)
	}
}

// relieved clears full once the queue is below the low-water mark, and
// returns the wake-up to call, for the writers waiting; nil if there is
// none to call. d.mu is held.
func (d *drivenState) relieved() func() {
	if !d.full || d.pendingBytes >= lowWater {
		return nil
	}

	d.full = false

	return d.wake
}

// settle waits until the drain has sent what it can: the queue is empty,
// or Ctrl/S holds it. For a virtual line's reader (DrivenVirtualLine).
func (d *drivenState) settle() {
	d.mu.Lock()
	defer d.mu.Unlock()

	for d.draining {
		d.changed.Wait()
	}
}

// endRow ends the row the cursor is on, if anything stands on it: the
// line feed the last record left owed (lfOwed) is sent, or, after a
// write that ended with no line's end, a carriage return and a line
// feed. On a fresh row it sends nothing. For Terminal.EndRow.
func (d *drivenState) endRow() {
	d.mu.Lock()
	defer d.mu.Unlock()

	switch {
	case d.lfOwed:
		d.queue(nil, false)
	case d.cursor.col != 0 || d.cursor.open:
		d.queue([]byte("\r\n"), false)
		d.cursor = d.cursor.newRow()
	}
}

// holding reports whether a write must wait for the read now armed: it
// has started, and it echoes. d.mu is held.
func (d *drivenState) holding() bool {
	return d.editor != nil && d.started && !d.spec.noEcho
}

// writable reports whether a write made now would go out without
// waiting: nothing holds it, or nothing will (Ctrl/O, a hang-up).
func (d *drivenState) writable() bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.hung || d.discard || !d.holding() && !d.full
}

// write is a write of p to the terminal: data as it comes from the writer
// (carriage control already applied), to be formatted. It returns the
// write's status and true, or false if the write must wait (a started
// read holds it, or the queue is above its high-water mark) and wasn't
// made. With force it never waits: what a read holds is kept in held, and
// the water mark is passed.
func (d *drivenState) write(p []byte, w writeOpts, force bool) (uint32, bool) {
	d.t.refreshChars()
	d.mu.Lock()
	defer d.mu.Unlock()

	if w.canCtrlO {
		d.discard = false
	}

	switch {
	case d.hung:
		return ssHangUp, true
	case d.discard:
		return ssControlO, true
	case w.breakthru:
	case d.holding():
		if !force {
			return 0, false
		}

		d.held = append(d.held, heldWrite{data: slices.Clone(p), opts: w})

		return ssNormal, true
	case d.full && !force:
		return 0, false
	}

	d.emit(p, w)

	return ssNormal, true
}

// emit formats p and queues it. A write that goes out while a line is
// shown is put on a row of its own, and the prompt and line are shown
// again after it only for IO$M_REFRESH; a timed read's time starts again.
// d.mu is held.
func (d *drivenState) emit(p []byte, w writeOpts) {
	// A write that reaches the screen while a read-verify read waits
	// ends it, SS$_OPINCOMPL (the I/O User's Reference Manual, 5.3.1.4).
	aborted := d.editor != nil && d.editor.Verifying()
	if aborted {
		d.abortVerify()

		// The read's row is owed its end after the write: VMS 7.1 wrote
		// CR LF before the next record (testdata/get190b's V16).
		defer func() { d.cursor.crlfOwed = true }()
	}

	over := d.editor != nil && !d.spec.noEcho

	switch {
	case (over || w.ownRow) && d.cursor.col != 0:
		d.queue([]byte("\r\n"), false)
		d.cursor = d.cursor.newRow()
	case w.ownRow:
		d.queue([]byte("\r"), false)
		d.cursor = cursorState{afterCR: true, line: d.cursor.line}
	}

	if w.overprint && d.lfOwed {
		d.lfOwed = false
		d.cursor.line--
	}

	out, cursor := format(p, d.cursor, d.outFormat(w.noFormat))
	d.cursor = cursor

	// A formatted write's last line feed is owed until more output comes
	// (drivenState.lfOwed): a record's end, a newline the write ends
	// with. A program's own carriage return and line feed ($QIO's bytes)
	// are sent as they are.
	if !w.noFormat && bytes.HasSuffix(out, []byte("\r\n")) && recordEnd(p) {
		d.queue(out[:len(out)-1], false)
		d.lfOwed = true
	} else {
		d.queue(out, false)
	}

	if !over {
		return
	}

	if d.cursor.col != 0 {
		d.queue([]byte("\r\n"), false)
		d.cursor = d.cursor.newRow()
	}

	// Not in PASTHRU (the I/O User's Reference Manual, 5.3.1).
	if w.refresh && !d.chars.passThru {
		d.echoEditor(d.editor.Redisplay())
	}

	d.keyed, d.keyedFor = true, d.armed
}

// abortVerify ends the armed read, a read-verify read, with
// SS$_OPINCOMPL: its result is the field as it stands. d.mu is held.
func (d *drivenState) abortVerify() {
	r, e := d.armed, d.editor
	res := ttline.Result{Line: []byte(e.Line()), Cursor: e.Cursor(), Verify: true}

	d.endRead()
	d.result, d.resultFor = &drivenResult{res: res, status: ssOpIncompl}, r
	d.changed.Broadcast()
}

// release queues the writes a read held, the read having ended. d.mu is
// held.
func (d *drivenState) release() {
	held := d.held
	d.held = nil

	for _, h := range held {
		if !d.discard && !d.hung {
			d.emit(h.data, h.opts)
		}
	}
}

// endRead forgets the read being edited, and releases the writes it held.
// d.mu is held.
func (d *drivenState) endRead() {
	d.editor, d.armed, d.started = nil, nil, false
	d.release()
}

// setDiscard turns Ctrl/O on or off. Turning it on throws away the writes
// queued and not yet sent. d.mu is held.
func (d *drivenState) setDiscard(on bool) {
	d.discard = on

	if !on {
		return
	}

	kept := d.pending[:0]
	d.pendingBytes = 0

	for _, c := range d.pending {
		if c.echo {
			kept = append(kept, c)
			d.pendingBytes += len(c.data)
		} else {
			// The line feed a write thrown away owed goes with it.
			d.lfOwed = false
		}
	}

	d.pending = kept
}

// ctrlO is Ctrl/O typed while no read waits: output off, or on again,
// echoed. d.mu is held.
func (d *drivenState) ctrlO() {
	// A read turns Ctrl/O off, and Ctrl/O typed while one waits does
	// nothing: VMS V7.1 echoed nothing, and the command's output after it
	// was shown (testdata/mu151's case T07).
	if d.editor != nil {
		return
	}

	d.setDiscard(!d.discard)

	d.echo([]byte(d.outputEcho(d.discard)))
	d.cursor.bare, d.cursor.blankOwed = true, true
}

// setStopped is Ctrl/S (on) and Ctrl/Q (off): the drain stops, or starts
// again. d.mu is held.
func (d *drivenState) setStopped(on bool) {
	d.stopped = on
	d.kick()
}

// drivenWrite is a $QIO write (ttWrite) of text, its data with carriage
// control applied, on a driven terminal (over says the carriage control
// puts it over the line before, writeOpts.overprint): it is queued now, or left pending
// in the terminal's queue of writes while a started read or the water
// mark holds it, behind any write already waiting (serviceWrites). A
// breakthrough write never waits. With the scheduler off nothing waits.
func (env *Environment) drivenWrite(req *ioRequest, term *Terminal, text []byte, count uint16, over bool) (ioStatus, uint32) {
	opts := writeOpts{
		overprint: over,
		breakthru: req.modified(ioModBreakthru),
		noFormat:  req.modified(ioModNoFormat) || req.function == ioWritePBlk,
		canCtrlO:  req.modified(ioModCanCtrlO),
		refresh:   req.modified(ioModRefresh),
	}

	if env.engine == nil {
		st, _ := term.drv.write(text, opts, true)

		return ioStatus{status: st, count: count}, 0
	}

	if len(term.writes) == 0 || opts.breakthru {
		if st, ok := term.drv.write(text, opts, false); ok {
			return ioStatus{status: st, count: count}, 0
		}
	}

	sys := env.System
	if len(term.writes) == 0 {
		sys.writing = append(sys.writing, term)
	}

	term.writes = append(term.writes, &terminalWrite{env: env, req: req, data: text, opts: opts, count: count})

	return ioStatus{}, ioPending
}

// terminalWrite is a $QIO write waiting in a driven terminal's queue of
// writes.
type terminalWrite struct {
	env   *Environment
	req   *ioRequest
	data  []byte
	opts  writeOpts
	count uint16
}

// serviceWrites queues the pending $QIO writes of t, a driven terminal, in
// order, completing each, until one must still wait. A request completed
// meanwhile (cancelled) just leaves the queue. When none is left, the read
// at the head of t's queue, which waited for them, is armed.
func (sys *System) serviceWrites(t *Terminal) {
	for len(t.writes) > 0 {
		w := t.writes[0]

		if !w.req.done {
			st, ok := t.drv.write(w.data, w.opts, false)
			if !ok {
				return
			}

			w.env.completeIO(w.req, ioStatus{status: st, count: w.count})
		}

		t.writes = t.writes[1:]
	}

	t.writes = nil

	if i := slices.Index(sys.writing, t); i >= 0 {
		sys.writing = slices.Delete(sys.writing, i, i+1)
	}

	t.promptHead()
}

// awaitTerminalOutput is the first step of a synchronous write to env's
// terminal (RMS's $PUT, PutOutput, the output shims): on a driven
// terminal whose output a started read or the water mark holds, or with
// $QIO writes waiting before it, the process waits, in LEF, until the
// write can go out, and the service is called again (ErrWait). The wait is
// for a key or the line, which come in the host's time. nil when the write
// may go ahead.
func (env *Environment) awaitTerminalOutput() error {
	t := env.terminal
	if t == nil || t.drv == nil || env.engine == nil {
		return nil
	}

	ready := func() bool { return len(t.writes) == 0 && t.drv.writable() }
	if ready() {
		return nil
	}

	err := env.waitOn(sched.StateLEF, sched.ResourceNone, sched.ClassTerminalOutput, ready)
	env.pendingWait.hostTimed = true

	return err
}

// AwaitTerminalOutput is awaitTerminalOutput, for RMS (rms.Context).
func (env *Environment) AwaitTerminalOutput() error { return env.awaitTerminalOutput() }

// OutputHeld reports whether a write to t would wait now: t is driven,
// and a started read, Ctrl/S, or the water mark holds its output. For a
// writer outside the machine that paces itself (tools/ttdriven). Safe to
// call from any goroutine.
func (t *Terminal) OutputHeld() bool {
	if t.drv == nil {
		return false
	}

	t.drv.mu.Lock()
	defer t.drv.mu.Unlock()

	return !t.drv.hung && !t.drv.discard && (t.drv.holding() || t.drv.full || t.drv.stopped)
}

// recordEnd reports whether p, a formatted write, ends with a newline of
// its own, not a carriage return and line feed: a record's end, which
// the driver turns into CR LF.
func recordEnd(p []byte) bool {
	n := len(p)

	return n > 0 && p[n-1] == '\n' && (n == 1 || p[n-2] != '\r')
}
