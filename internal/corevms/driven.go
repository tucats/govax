package corevms

import (
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tucats/govax/internal/ttline"
	"github.com/tucats/govax/internal/vmsdef"
)

// Driven terminals (docs/planning/PHASE-143 - terminal line editing.md,
// Decisions 1 and 8 to 11).
//
// A *host-edited* terminal is one whose lines something else edits (the
// host's terminal driver, for a one-shot command whose output isn't the
// terminal, or nothing at all, for a pipe), and the Terminal pulls
// finished lines from it (line.go). A *driven* terminal is one govax is the
// terminal driver for: its Line pushes each key as it is typed, on the
// line's own goroutine, and the Terminal edits it at once with the line
// editor (internal/ttline), echoing as VMS's driver echoes, whether or
// not the machine is running. A Line that pushes its keys is a KeyLine.
//
// # What happens to a key
//
// The line's goroutine hands each key to the Terminal (drivenState.keys),
// which takes the Terminal's lock and looks at the key:
//
//   - Ctrl/C and Ctrl/Y act at once, read or no read: they are noted as
//     interrupts (Terminal.Interrupt), which the machine offers to the
//     processes at its next look (offerInterrupts, drivenInterrupt).
//   - Ctrl/X empties the type-ahead, and goes to the editor if a read is
//     being edited, where it cancels the line.
//   - Ctrl/T, when the terminal's DCL has SET CONTROL=T (SetControlT), is
//     noted for the status line (System.TerminalStatus).
//   - Ctrl/O, Ctrl/S, and Ctrl/Q control the output (outq.go): Ctrl/O
//     throws it away until it is typed again or a read starts, Ctrl/S
//     stops it, and Ctrl/Q starts it again.
//   - Any other key goes to the editor if a read is armed, else into the
//     type-ahead, unechoed (the I/O User's Reference Manual, 5.1.1.5).
//
// # Reads
//
// A read waits its turn in the Terminal's queue (terminal.go) as on any
// terminal. When it reaches the head, where a host-edited terminal writes
// its prompt, a driven one *arms* it (drivenState.arm): the editor starts
// with the read's parameters, echoes the prompt, and takes the type-ahead
// first. When the line ends:
//
//   - a line read (DCL's, LIB$GET_INPUT, RMS's $GET, the DECC$ and EXE$
//     input shims) gets it as bytes in the buffer those paths already
//     read (cooked): the line, then its end (a newline, or Ctrl/Z), so
//     the four paths read it as they read a host's line;
//   - a $QIO read gets the editor's result itself (drivenResult), since
//     its terminator can be a whole escape sequence and its status can say
//     so (ttdriver.go, drivenQIORead).
//
// The read is disarmed, and the System's wake-up is raised, so that a
// machine waiting idle for a key looks again at once.
//
// # Locking
//
// Everything the line's goroutine touches is drivenState's, under its
// lock: the type-ahead, the editor, the finished line, the output queue. The Terminal's
// queue of reads is the machine's alone. The line's goroutine calls no
// other part of govax: the rule for connection goroutines (Phase 141,
// Part C).

// KeyLine is a Line that pushes its keys: a Terminal on one is driven.
type KeyLine interface {
	Line

	// SetKeys gives the line the functions it calls on its own goroutine:
	// keys with each run of keys typed, hangUp when the line drops. Keys
	// that came before SetKeys are given at once.
	SetKeys(keys func(p []byte), hangUp func())
}

// typeAheadSize is how many keys a driven terminal holds typed ahead:
// govax's choice, larger than VMS's default (Decision 11).
const typeAheadSize = 4096

// The control keys a driven terminal acts on itself.
const (
	keyCtrlO = 0x0F
	keyCtrlQ = 0x11
	keyCtrlS = 0x13
	keyCtrlT = 0x14
	keyCtrlX = 0x18
	keyBell  = 0x07
)

// The driver's statuses.
var (
	ssControlC   = vmsdef.Symbols["SS$_CONTROLC"]
	ssControlY   = vmsdef.Symbols["SS$_CONTROLY"]
	ssDataOverun = vmsdef.Symbols["SS$_DATAOVERUN"]
	ssBadEscape  = vmsdef.Symbols["SS$_BADESCAPE"]
	ssPartEscape = vmsdef.Symbols["SS$_PARTESCAPE"]
)

// interruptNotice is what a driven terminal echoes for a Ctrl/C or Ctrl/Y
// that something takes: Interrupt (ttline.Notice) on a line of its own
// (the I/O User's Reference Manual, table 5.1: CR LF, the word, CR LF; the
// probe saw the same, the word in reverse video on a VT100). With the
// cursor at the left margin already (a program's output ended its row)
// the word goes on that row, after a carriage return, with no blank row
// before it, as VMS V7.1's did (testdata/mu151's cases T08 and D04).
//
// A blank row follows it (noticeEnd).
//
// A Ctrl/C a command in Go takes (Terminal.SetCommandCtrlC) is echoed
// Cancel, as VMS 7.1's driver echoed one EDT took (testdata/edt166's
// C02); whether it echoes Cancel for every Ctrl/C an image's AST takes is
// unconfirmed, so a VAX program's is still echoed Interrupt.
func (d *drivenState) interruptNotice(key byte) string {
	if d.t.takesCancel(key) {
		return d.notice("Cancel")
	}

	return d.notice("Interrupt")
}

// notice is word (ttline.Notice) on a row of its own, as interruptEcho
// and outputEcho write it, and then noticeEnd. On an open row it starts
// with CR LF. At the left margin it starts with the carriage return a
// line read's Return left owed, if one is (after DCL's "WAIT
// 00:00:10\r\n", testdata/mu151's T08), and with nothing after a
// program's record (after LSPIN's "LSPIN STARTED\r\n", mu151's D04;
// after GT190's START, testdata/get190's G26). d.mu is held.
func (d *drivenState) notice(word string) string {
	start := ""

	switch {
	case d.cursor.col != 0:
		start = "\r\n"
	case d.cursor.crOwed:
		start = "\r"
	}

	d.cursor.crOwed = false

	return start + ttline.Notice(word, d.chars.ansi) + noticeEnd
}

// noticeEnd ends a notice's row. VMS writes a record as a line feed, the
// text, and a carriage return, and DCL's prompt the same way (CR LF and
// "$ "): the cursor rests on the row just written, and the next record's
// line feed moves it down. So a record or DCL's prompt after a notice
// (DCL's, after Ctrl/Y) comes after a blank row (VMS V7.1, testdata/
// mu151's cases T07, T08, and D04; tt143's A22), but RMS's prompt for a
// $GET of TT:, written as it is, comes on the row after the notice's
// (testdata/get190's G26: "\x1b8\r\nG> "). govax ends each line it
// writes with CR LF instead, so the blank row is owed (cursorState's
// blankOwed), for the next formatted write or DCL's prompt to pay.
const noticeEnd = "\r\n"

// exitEcho is the echo of the end of file a line read gets after Ctrl/Z
// ended the line before it with text in it: the prompt is followed by
// Exit, as Ctrl/Z on an empty line shows it.
func (d *drivenState) exitEcho() string {
	return ttline.Notice("Exit", d.chars.ansi) + "\r\n"
}

// readSpec is a read's parameters, for the editor of a driven terminal.
type readSpec struct {
	prompt string
	maxLen int

	// qio is a $QIO read, whose line goes to its request; otherwise it
	// is a line read, whose line goes into the bytes the read paths read.
	// gets is a line read by DECC$GETS or EXE$INPUT, whose lines all end
	// in a newline, Ctrl/Z's too.
	qio, gets bool

	// terminators is the read's own terminator set, nil for the default.
	terminators *ttline.Set

	// The read's modifiers (ttdriver.go, Decision 9).
	noEcho, trmNoEcho, noFilter, passAll, escape, upcase, purge bool

	// recall is the lines the read recalls, the oldest first, when
	// ownRecall: DCL's recall buffer. Otherwise the read recalls the
	// terminal's own one line, the last line read (Decision 6).
	recall    []string
	ownRecall bool

	// initial is the text the line starts with: a command RECALL put
	// back, or an item-list read's TRM$_INISTRNG (preloaded), echoed
	// from echoFrom (TRM$_INIOFFSET; ttline's Params.Preloaded).
	initial   string
	echoFrom  int
	preloaded bool

	// An item-list read's own: noEdit turns line editing off
	// (TRM$M_TM_NOEDIT), noRecall the recall of the last line
	// (TRM$M_TM_NORECALL), and escapeRoom is the bytes past maxLen an
	// escape sequence ending the read may use (TRM$_ESCTRMOVR).
	noEdit, noRecall bool
	escapeRoom       int

	// verify makes the read a read-verify read: its field (ttline's
	// verify.go), the initial text the field's starting contents.
	verify *ttline.Verify

	// key is a read of one key (ReadTerminalKey): a line read whose
	// result is kept as a $QIO read's is (take), so that the key's
	// escape sequence comes whole.
	key bool

	// record is RMS's $GET of the terminal (ReadTerminalRecord): a line
	// read, its prompt and echo laid out as one's, whose result is kept
	// as a $QIO read's is, so that RMS has its terminator.
	record bool

	// command is DCL's read of a command line, whose prompt has a NUL
	// before it (promptText); plainPrompt is a line read whose prompt is
	// written as it is, as a $QIO read's is (SET PASSWORD's).
	command, plainPrompt bool

	// debugger is the debugger's read of a command, whose prompt has
	// debuggerFill before it, and lead what is written before that in
	// place of the prompt's own carriage control
	// (TerminalReadOptions.Debugger, Lead).
	debugger bool
	lead     string

	// shown is set once prompt has been given its carriage control
	// (promptText), so that a read started again doesn't get it twice.
	shown bool

	// timed is a line read with a time limit, limit in VMS time units (0
	// reads the type-ahead only): TerminalReadOptions.Timed. Its queue
	// entry carries them (terminalRead).
	timed bool
	limit uint64
}

// promptText is the prompt spec's read writes, as VMS writes a line
// read's: after a carriage return, or after CR LF when the row is open
// (a character written since the last line feed), and with nothing
// before it after a notice's blank row (Interrupt, Output off) or a
// carriage return just written. DCL's
// command prompt has a NUL after that: VMS's DCL writes its prompt, "$ "
// or SET PROMPT's, as "\r\0$ ", where a utility's ("\rSYSMAN> "), a
// parameter's ("\r_To: "), and a program's RMS prompt have none
// (testdata/conn177's C01, and every probe's record: docs/planning/
// PHASE-177 - connections.md, subtask 3). A $QIO read's prompt, a key
// read's, a plain one, and one that starts with its own CR or LF are
// written as they are. d.mu is held.
//
// The debugger's prompt has eight NULs where DCL's has one: VMS 7.1
// wrote "value returned is 0000000C\r\n" and then "\r", eight NULs, and
// "DBG> " (testdata/mu151's D03), and the same after a Ctrl/C that
// stopped the image (D02). Before a session's first prompt it wrote CR
// LF and the NULs (D01), which the debugger's reader asks for as the
// read's lead.
func (d *drivenState) promptText(spec readSpec) string {
	p := spec.prompt

	if spec.shown || spec.qio || spec.key || spec.plainPrompt || p == "" || p[0] == '\r' || p[0] == '\n' {
		return p
	}

	if spec.command {
		p = "\x00" + p
	}

	if spec.debugger {
		p = debuggerFill + p

		if spec.lead != "" {
			return spec.lead + p
		}
	}

	switch {
	case d.onMessage:
		// A console message left the cursor at its row's start, a line
		// feed owed (consolemsg.go).
		return "\n\r" + p
	case d.cursor.col != 0 || d.cursor.open:
		return "\r\n" + p
	case d.cursor.blankOwed && !spec.record:
		// The blank row after a notice (noticeEnd).
		return "\r\n" + p
	case d.cursor.bare || d.cursor.afterCR:
		// A carriage return just written serves as the prompt's own.
		return p
	case spec.record:
		// RMS's prompt for a $GET of TT: at the start of a row has no
		// carriage return before it: VMS 7.1 wrote "GT 0 PU\r\nG> "
		// (testdata/get190).
		return p
	}

	return "\r" + p
}

// debuggerFill is what VMS's debugger writes between its prompt's
// carriage control and "DBG> ": eight NULs (testdata/mu151).
const debuggerFill = "\x00\x00\x00\x00\x00\x00\x00\x00"

// drivenResult is a $QIO read's finished line: the editor's result, and
// status, a status that overrides the one the result implies (SS$_HANGUP
// for a hang-up, SS$_DATAOVERUN, SS$_TIMEOUT), or 0.
type drivenResult struct {
	res    ttline.Result
	status uint32
}

// drivenState is a driven Terminal's driver: what the line's goroutine
// and the machine share, under mu.
type drivenState struct {
	t *Terminal

	mu sync.Mutex

	// changed is broadcast when a line finishes or the line hangs up: for
	// a read that blocks, with the scheduler off.
	changed *sync.Cond

	// wake is the System's wake-up (AddTerminal), nil for none.
	wake func()

	// typeAhead is what was typed with no read armed; overrun is set when
	// a key found it full, for the next $QIO read (SS$_DATAOVERUN).
	typeAhead []byte
	overrun   bool

	// editor is the line being edited, for armed, the read at the head of
	// the queue, with armed's parameters, spec. overrunRead says armed
	// returns SS$_DATAOVERUN.
	editor      *ttline.Editor
	armed       *terminalRead
	spec        readSpec
	overrunRead bool

	// cooked is the finished lines of line reads, not yet read: what the
	// Terminal's input stream gives (drivenInput).
	cooked []byte

	// result is the finished line of resultFor, a $QIO read, not yet
	// taken (take).
	result    *drivenResult
	resultFor *terminalRead

	// last is the last line read: the terminal's own recall (Decision 6).
	last string

	// eofNext says Ctrl/Z ended the last line read with text in it: the
	// next line read is end of file, as at the console's prompt.
	eofNext bool

	// hung is set when the line has hung up; closing when the session on
	// it is over, and the line is to hang up once its output has gone
	// (closeLine), or with giveBack, to be given back (consoleline.go).
	hung, closing, giveBack bool

	// lfOwed is a formatted write's last line feed, not yet sent: VMS's
	// driver ends a record with a carriage return and moves down a row
	// only when more output comes, so a session's last line (LOGINOUT's
	// report) leaves the cursor on its row, and the console's next
	// dialog starts there (testdata/opa185's L01). queue sends it before
	// the next output; a line given back drops it, and a hang-up sends
	// it (closeLine).
	lfOwed bool

	// keyed is set when a key went to the editor of keyedFor, the armed
	// read, or a write interrupted it: a timed read's time starts again
	// (takeKeyed).
	keyed    bool
	keyedFor *terminalRead

	// started says a key has gone into the armed read's line: writes wait
	// for it to end (outq.go).
	started bool

	// The output queue (outq.go): the chunks not yet sent and their size;
	// whether the drain is running; full, set when the queue passed the
	// high-water mark and not yet below the low; stopped by Ctrl/S;
	// discard, Ctrl/O; the writes held for a started read; and where the
	// cursor is after what is queued.
	pending      []outChunk
	pendingBytes int
	draining     bool
	full         bool
	stopped      bool
	discard      bool
	held         []heldWrite
	cursor       cursorState

	// onMessage says the cursor is at the start of a console message's
	// last row (consolemsg.go): the next output that doesn't start with a
	// line feed gets one first, rather than writing over the message.
	onMessage bool

	// chars are the terminal's characteristics, as refreshChars last read
	// them from its device record; lineColumns and lineRows the size its
	// line reported then (termchars.go).
	chars                 termChars
	lineColumns, lineRows int

	// lastKey is when the last key came, for the idle timeout
	// (idlelogout.go).
	lastKey time.Time

	// echoedKey says an interrupt key the terminal's route took has been
	// echoed already, and keyEnded the read it ended then (keys), so that
	// interrupted neither echoes it again nor ends a read armed since.
	echoedKey bool
	keyEnded  *terminalRead

	// cutLine is the line as it stood in the read that the last Ctrl/C
	// or Ctrl/Y was typed at, "" if none was armed: what VMS's READ
	// takes as its record (Terminal.InterruptedLine).
	cutLine string
}

// drive makes t a driven terminal on line: its input is the finished
// lines, its output goes to the line under the driver's lock, and the
// line pushes its keys to the driver.
func (t *Terminal) drive(line KeyLine) {
	d := &drivenState{t: t}
	d.changed = sync.NewCond(&d.mu)

	// Until it is in a System's table, a new driven terminal's own
	// characteristics (termchars.go).
	t.drv = d
	t.refreshChars()

	t.drv = d
	t.in = drivenInput{d}
	t.out = drivenOutput{d}

	if s, ok := line.(settler); ok {
		s.setSettle(d.settle)
	}

	line.SetKeys(d.keys, d.hangUp)
}

// settler is a line whose reader waits for the terminal's output queue to
// drain before looking at what was sent (DrivenVirtualLine).
type settler interface {
	setSettle(settle func())
}

// Driven reports whether govax is t's terminal driver: its line pushes
// keys (KeyLine).
func (t *Terminal) Driven() bool { return t.drv != nil }

// SetControlT says whether Ctrl/T typed at t is the status line's key:
// SET CONTROL=T in the DCL of the process t is attached to. Safe to call
// from any goroutine.
func (t *Terminal) SetControlT(on bool) { t.controlT.Store(on) }

// ControlT reports whether Ctrl/T typed at t is the status line's key
// (SetControlT).
func (t *Terminal) ControlT() bool { return t.controlT.Load() }

// setWake gives the driver the System's wake-up.
func (d *drivenState) setWake(wake func()) {
	d.mu.Lock()
	d.wake = wake
	d.mu.Unlock()
}

// keys is the line's goroutine's: it handles each key typed (this file's
// opening comment), and raises the wake-up if a line finished.
func (d *drivenState) keys(p []byte) {
	d.mu.Lock()

	finished := false

	if len(p) > 0 {
		d.lastKey = time.Now()
	}

	for _, b := range p {
		if d.hung {
			break
		}

		// An IO$_TTYREADALL read takes the control keys as data, but
		// Ctrl/S and Ctrl/Q (the probe: Ctrl/Y typed during one was echoed
		// and kept; unconfirmed for Ctrl/C, Ctrl/O, Ctrl/T, and Ctrl/X).
		if d.editor != nil && d.spec.passAll && b != keyCtrlS && b != keyCtrlQ {
			if d.key(b) {
				finished = true
			}

			continue
		}

		switch b {
		case AttentionCtrlC, AttentionCtrlY:
			d.t.keyAtRead.Store(d.editor != nil)

			d.cutLine = ""
			if d.editor != nil {
				d.cutLine = d.editor.Line()
			}

			d.t.Interrupt(b)

			// A key the terminal's route took (single-user's console)
			// goes to the machine at once, which may write before the
			// System next looks at the terminal: the echo goes now, so
			// that it comes before what the machine writes.
			if d.t.routed.Load() && !d.echoedKey {
				d.interruptEcho(b, false)
				d.echoedKey, d.keyEnded = true, d.armed
				d.endRead()
			}

			continue

		case keyCtrlO:
			d.ctrlO()

			continue

		case keyCtrlS, keyCtrlQ:
			// With TTSYNC; without it they are ordinary keys.
			if d.chars.ttSync {
				d.setStopped(b == keyCtrlS)

				continue
			}

		case keyCtrlT:
			if d.t.controlT.Load() {
				// Ctrl/T cancels Ctrl/O (table 5.1).
				d.discard = false
				d.t.noteStatus()

				continue
			}

		case keyCtrlX:
			d.typeAhead, d.overrun = d.typeAhead[:0], false

			if d.editor == nil {
				continue
			}
		}

		if d.key(b) {
			finished = true
		}
	}

	wake := d.wake
	d.mu.Unlock()

	if finished && wake != nil {
		wake()
	}
}

// key gives b to the editor, or, with no read armed, keeps it in the
// type-ahead: a key that finds that full is dropped, with a bell. It
// reports whether a line finished. d.mu is held.
func (d *drivenState) key(b byte) bool {
	if d.editor == nil {
		// NOTYPEAHD: a key typed with no read is dropped.
		if d.chars.noTypeAhead {
			return false
		}

		if len(d.typeAhead) >= typeAheadSize {
			d.overrun = true
			d.echo([]byte{keyBell})

			return false
		}

		d.typeAhead = append(d.typeAhead, b)

		return false
	}

	d.keyed, d.keyedFor = true, d.armed
	d.started = true

	echo, done := d.editor.Key(b)
	d.echoEditor(echo)

	if !done {
		return false
	}

	return d.finish(d.editor.Result())
}

// owe sets what a read of spec that finished with res owes the next
// formatted write. A line read that ended its row (Return's CR LF,
// Ctrl/Z's Exit) owes it a carriage return (cursorState), before the
// writes it held go out; a record read, or a $QIO's that wrote on the
// row (a prompt or an echo), that left its row open owes it CR LF
// (testdata/get190b's Q01 and V01). A $QIO read that writes nothing, a
// program's key at a time with IO$M_NOECHO, leaves the row to the
// program (testdata/script165's keypad). d.mu is held.
func (d *drivenState) owe(spec readSpec, res ttline.Result) {
	if !spec.key && !spec.noEcho && d.cursor.col == 0 && res.Reason == ttline.Terminated {
		d.cursor.crOwed = true
	}

	wrote := spec.record || spec.qio && (!spec.noEcho || spec.prompt != "")
	if wrote && d.cursor.col != 0 && res.Reason != ttline.Interrupt {
		d.cursor.crlfOwed = true
	}
}

// finish delivers res, the armed read's finished line, and disarms the
// read. It reports whether a line was delivered: F6, the editor's
// Interrupt, is Ctrl/C instead, and the line starts again. d.mu is held.
func (d *drivenState) finish(res ttline.Result) bool {
	r, spec := d.armed, d.spec

	d.owe(spec, res)

	d.endRead()

	if res.Reason == ttline.Interrupt {
		d.t.Interrupt(AttentionCtrlC)
		d.start(r, spec, false)

		return false
	}

	// A CLI's command read ended by an escape sequence that is no editing
	// key (PF1, CSI 31~, or Left with line editing off) starts again on a
	// new line, its prompt and the line typed so far written again, as
	// VMS's DCL does (testdata/tt143's cases A17 and B03).
	if !spec.qio && spec.ownRecall && res.Reason == ttline.Terminated && isEscapeSequence(res.Terminator) {
		spec.initial = string(res.Line)
		d.echo([]byte("\r\n"))
		d.start(r, spec, true)

		return false
	}

	if len(res.Line) > 0 && !spec.noEcho {
		d.last = string(res.Line)
	}

	// The line is delivered (Terminal.LinesRead).
	d.t.linesRead.Add(1)

	// A record Ctrl/Z ended with text in it makes the next line read end
	// of file, as lineBytes does for a line read's.
	if spec.record && res.Reason == ttline.Terminated && len(res.Line) > 0 &&
		len(res.Terminator) == 1 && res.Terminator[0] == ctrlZ {
		d.eofNext = true
	}

	if spec.qio || spec.key || spec.record {
		dr := &drivenResult{res: res}
		if d.overrunRead {
			dr.status = ssDataOverun
		}

		d.result, d.resultFor = dr, r
	} else {
		d.cooked = append(d.cooked, d.lineBytes(res, spec)...)
	}

	d.changed.Broadcast()

	return true
}

// lineBytes is a line read's finished line as the read paths read it: the
// text, then a newline for its end (Return, or any other terminator), or
// Ctrl/Z, which with text before it makes the next line read end of file.
// A line that filled the read has no end, but for DECC$GETS's, whose lines
// always end in a newline (govax's choice: a Ctrl/Z there is a newline
// too).
func (d *drivenState) lineBytes(res ttline.Result, spec readSpec) []byte {
	out := slices.Clone(res.Line)

	switch {
	case spec.gets:
		out = append(out, '\n')
	case res.Reason == ttline.Full:
	case len(res.Terminator) == 1 && res.Terminator[0] == ctrlZ && spec.ownRecall && len(res.Line) > 0:
		// A CLI's command ended by Ctrl/Z runs, with no end of file
		// after it, as VMS's DCL ran W "z" then Ctrl/Z (testdata/tt143's
		// case A21).
		out = append(out, '\n')
	case len(res.Terminator) == 1 && res.Terminator[0] == ctrlZ:
		out = append(out, ctrlZ)
		d.eofNext = len(res.Line) > 0
	default:
		out = append(out, '\n')
	}

	return out
}

// arm starts r's line, r having reached the head of the terminal's queue:
// the editor echoes its prompt and takes the type-ahead. The terminal's
// characteristics are read first. The machine's.
func (d *drivenState) arm(r *terminalRead) {
	d.t.refreshChars()
	d.mu.Lock()
	defer d.mu.Unlock()

	d.start(r, r.spec, true)
}

// start is arm, with the prompt echoed only if echoPrompt. A line read
// after a line Ctrl/Z ended gets its end of file at once. It reports
// whether the line finished from the type-ahead. d.mu is held.
func (d *drivenState) start(r *terminalRead, spec readSpec, echoPrompt bool) bool {
	if d.hung {
		return false
	}

	if spec.purge {
		d.typeAhead, d.overrun = d.typeAhead[:0], false
	}

	// Every read turns Ctrl/O off (table 5.1).
	d.discard = false

	// The prompt's carriage control (promptText) settles the carriage
	// return a line read before it left owed.
	spec.prompt, spec.shown = d.promptText(spec), true
	d.cursor.crOwed, d.cursor.crlfOwed, d.cursor.blankOwed = false, false, false

	// A record read gets its end of file with nothing written: VMS 7.1's
	// RMS wrote neither the prompt nor Ctrl/Z's Exit for the $GET after a
	// line Ctrl/Z ended (testdata/get190's G14).
	if spec.record && d.eofNext {
		d.eofNext = false
		d.result = &drivenResult{res: ttline.Result{Terminator: []byte{ctrlZ}, Reason: ttline.Terminated}}
		d.resultFor = r
		d.t.linesRead.Add(1)
		d.changed.Broadcast()

		return true
	}

	if !spec.qio && !spec.key && d.eofNext {
		d.eofNext = false
		d.emit([]byte(spec.prompt), writeOpts{})
		d.echo([]byte(d.exitEcho()))
		d.cooked = append(d.cooked, ctrlZ)
		d.t.linesRead.Add(1)
		d.changed.Broadcast()

		return true
	}

	// A terminal set NOECHO echoes no read (Decision 13).
	spec.noEcho = spec.noEcho || d.chars.noEcho

	e, echo := d.newEditor(spec)
	d.editor, d.armed, d.spec, d.started = e, r, spec, spec.initial != ""

	d.overrunRead = spec.qio && d.overrun
	if spec.qio {
		d.overrun = false
	}

	if echoPrompt {
		d.echoEditor(echo)
	}

	// A read its initial string filled has ended already, before any key
	// (testdata/get190b's Q25); the type-ahead stays for the next read.
	if e.Done() {
		return d.finish(e.Result())
	}

	pending := d.typeAhead
	d.typeAhead = nil

	for i, b := range pending {
		if d.key(b) {
			d.typeAhead = append(d.typeAhead, pending[i+1:]...)

			return true
		}
	}

	return false
}

// newEditor starts the editor for a read of spec, its prompt formatted as
// a write is, from where the cursor is now, and returns it with its first
// echo. d.mu is held.
func (d *drivenState) newEditor(spec readSpec) (*ttline.Editor, []byte) {
	p := d.params(spec)
	p.Prompt, _ = format([]byte(spec.prompt), d.cursor, d.outFormat(false))
	p.Column = d.cursor.col

	return ttline.New(p)
}

// params is the editor's parameters for a read of spec on this terminal:
// the read's modifiers, and the terminal's characteristics (Decision 13).
// NOLOWERCASE makes input uppercase, as IO$M_CVTLOW does; PASTHRU passes
// every key but a terminator as data. d.mu is held.
func (d *drivenState) params(spec readSpec) ttline.Params {
	c := d.chars

	// A DECC$GETS line's newline must fit in its buffer.
	maxLen := spec.maxLen
	if spec.gets && maxLen > 1 {
		maxLen--
	}

	// A read that doesn't echo recalls nothing of its own: the last line
	// may be a command, not to be put into a password unseen.
	recall := spec.recall
	if !spec.ownRecall {
		recall = nil

		if d.last != "" && !spec.noEcho && !spec.noRecall {
			recall = []string{d.last}
		}
	}

	return ttline.Params{
		Prompt:      []byte(spec.prompt),
		MaxLen:      maxLen,
		Terminators: spec.terminators,
		NoEcho:      spec.noEcho || c.noEcho,
		TrmNoEcho:   spec.trmNoEcho,
		Editing:     c.editing && !spec.noEdit,
		Insert:      c.insert,
		NoFilter:    spec.noFilter,
		PassAll:     spec.passAll || c.passThru,
		Escape:      spec.escape || c.escape,
		Upcase:      spec.upcase || !c.lower,
		Width:       c.width,
		Wrap:        c.wrap,
		MechTab:     c.mechTab,
		Recall:      recall,
		NoRecall:    spec.noRecall,
		CLIRecall:   spec.ownRecall,
		ANSI:        c.ansi,
		Initial:     spec.initial,
		EchoFrom:    spec.echoFrom,
		Preloaded:   spec.preloaded,
		EscapeRoom:  spec.escapeRoom,
		Verify:      spec.verify,
		Key:         spec.key,
	}
}

// abort ends r, a read that is cancelled, if it is the read that is
// armed, and returns its line as far as it was typed: nil otherwise.
// The row that the prompt and what was typed are on is ended as a timed
// read's that ran out is (endTimedRow): VMS 7.1 wrote "T211X> abc\r\n"
// and then the program's next record, with no carriage return of its
// own (testdata/tty211's X01 and X02). The machine's.
func (d *drivenState) abort(r *terminalRead) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.armed != r || d.editor == nil {
		return nil
	}

	typed := []byte(d.editor.Line())
	d.endRead()
	d.endTimedRow()

	return typed
}

// disarm forgets r: it has left the queue, done or cancelled. A line being
// edited for it is dropped, and so is a finished $QIO line it didn't take.
// The machine's.
func (d *drivenState) disarm(r *terminalRead) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.armed == r {
		d.endRead()
	}

	if d.resultFor == r {
		d.result, d.resultFor = nil, nil
	}
}

// take returns r's finished line, a $QIO read's, which it forgets: ok is
// false while there is none. After a hang-up there is always one, with
// SS$_HANGUP (Phase 144's Decision 13, from the I/O manual's 5.1.3.1, in
// place of Phase 143's SS$_ABORT).
func (d *drivenState) take(r *terminalRead) (drivenResult, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.resultFor == r && d.result != nil {
		dr := *d.result
		d.result, d.resultFor = nil, nil

		return dr, true
	}

	if d.hung {
		return drivenResult{status: ssHangUp}, true
	}

	return drivenResult{}, false
}

// hasResult reports whether take has r's finished line, or the line has
// hung up: whether r may be taken without waiting.
func (d *drivenState) hasResult(r *terminalRead) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.resultFor == r && d.result != nil || d.hung
}

// takeKeyed reports whether a key has gone to r's editor since the last
// look, and forgets it.
func (d *drivenState) takeKeyed(r *terminalRead) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	keyed := d.keyed && d.keyedFor == r
	d.keyed, d.keyedFor = false, nil

	return keyed
}

// expire ends r, a timed $QIO read whose time has run out: it gets the
// line as far as it was typed, with SS$_TIMEOUT, unless its line
// finished meanwhile. A read that wrote on its row (a prompt or an echo)
// has the row ended as a timed line read's is: VMS 7.1 wrote "Q> \r\n"
// before the next record (testdata/get190b's Q06); one that wrote
// nothing, a program's key with IO$M_NOECHO, leaves the row to the
// program. The machine's.
func (d *drivenState) expire(r *terminalRead) drivenResult {
	d.mu.Lock()

	var typed []byte
	if d.armed == r {
		spec := d.spec
		typed = []byte(d.editor.Line())
		d.endRead()

		if !spec.noEcho || spec.prompt != "" {
			d.endTimedRow()
		}
	}

	d.mu.Unlock()

	if dr, ok := d.take(r); ok {
		return dr
	}

	return drivenResult{res: ttline.Result{Line: typed}, status: ssTimeout}
}

// expireLine ends r, a timed line read whose time has run out, and
// returns its line as far as it was typed. ended is false when r wasn't
// being edited: its line may have finished meanwhile, for the read paths
// to read. The row the prompt and what was typed are on is ended with CR
// LF, and the next record starts on the row after it with no carriage
// return of its own, where one after a line Return ended has one: VMS
// 7.1 wrote "T> ABC\r\nERROR LABEL" for a READ/TIME_OUT that ran out
// (testdata/read189's T05; a read that doesn't echo ends it too,
// unconfirmed). The machine's.
func (d *drivenState) expireLine(r *terminalRead) (typed []byte, ended bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.armed != r {
		return nil, false
	}

	typed = []byte(d.editor.Line())
	d.endRead()
	d.endTimedRow()

	return typed, true
}

// expireRecord ends r, a timed record read (ReadTerminalRecord) whose
// time has run out: it gets the line as far as it was typed, with
// SS$_TIMEOUT, the row ended as expireLine ends a line read's, unless
// its line finished meanwhile. The machine's.
func (d *drivenState) expireRecord(r *terminalRead) drivenResult {
	d.mu.Lock()

	var typed []byte
	if d.armed == r {
		typed = []byte(d.editor.Line())
		d.endRead()
		d.endTimedRow()
	}

	d.mu.Unlock()

	if dr, ok := d.take(r); ok {
		return dr
	}

	return drivenResult{res: ttline.Result{Line: typed}, status: ssTimeout}
}

// endTimedRow ends the row a timed line or record read that ran out left:
// an open row with CR LF, after which DCL's prompt has no carriage return
// either (read189's T16, "Data:\t\r\n\x00$ "); at the left margin
// (no prompt, nothing typed) nothing is written, and the next record
// starts with a carriage return: VMS 7.1 wrote "GT 3 T\r\n\r#G1"
// (testdata/get190's G08). d.mu is held.
func (d *drivenState) endTimedRow() {
	if d.cursor.col == 0 && !d.cursor.open {
		d.cursor.crOwed = true

		return
	}

	d.echo([]byte("\r\n"))
	d.cursor.bare = true
}

// wait is take for a read with the scheduler off: it blocks until r's line
// has come.
func (d *drivenState) wait(r *terminalRead) drivenResult {
	d.mu.Lock()

	for !(d.resultFor == r && d.result != nil) && !d.hung {
		d.changed.Wait()
	}

	d.mu.Unlock()

	dr, _ := d.take(r)

	return dr
}

// poll is a $QIO read with a time limit of 0 (IO$M_TIMED): it reads the
// type-ahead and no more. A line the type-ahead doesn't finish is returned
// as far as it goes, with SS$_TIMEOUT. The machine's.
func (d *drivenState) poll(spec readSpec) drivenResult {
	d.t.refreshChars()
	d.mu.Lock()
	defer d.mu.Unlock()

	if spec.purge {
		d.typeAhead = d.typeAhead[:0]
	}

	d.discard = false

	// The prompt is laid out as an armed read's (start), and a read that
	// runs out ends its row as a timed read does: VMS 7.1 wrote "Q> \r\n"
	// before the next record (testdata/get190b's Q07).
	spec.prompt, spec.shown = d.promptText(spec), true
	d.cursor.crOwed, d.cursor.crlfOwed, d.cursor.blankOwed = false, false, false

	e, echo := d.newEditor(spec)
	echoed := func(p []byte) {
		d.queue(p, true)
		d.cursor = cursorState{col: e.Column(), line: d.cursor.lines(p).line}
	}

	echoed(echo)

	if e.Done() {
		d.last = string(e.Result().Line)
		d.owe(spec, e.Result())

		return drivenResult{res: e.Result()}
	}

	pending := d.typeAhead
	d.typeAhead = nil

	for i, b := range pending {
		out, done := e.Key(b)
		echoed(out)

		if done {
			d.typeAhead = append(d.typeAhead, pending[i+1:]...)
			d.last = string(e.Result().Line)
			d.owe(spec, e.Result())

			return drivenResult{res: e.Result()}
		}
	}

	d.endTimedRow()

	return drivenResult{res: ttline.Result{Line: []byte(e.Line())}, status: ssTimeout}
}

// ready reports whether the machine has something to look at: a finished
// line, or a hang-up (waitForTerminalInput).
func (d *drivenState) Ready() bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	return len(d.cooked) > 0 || d.result != nil || d.hung
}

// hangUp is the line's goroutine's: the line has dropped. The line being
// edited is dropped; reads find the end of the input, and $QIO reads
// SS$_HANGUP.
func (d *drivenState) hangUp() {
	d.mu.Lock()
	d.hung = true
	d.editor, d.armed, d.started = nil, nil, false
	d.pending, d.pendingBytes, d.held, d.full = nil, 0, nil, false
	d.changed.Broadcast()
	wake := d.wake
	d.mu.Unlock()

	if wake != nil {
		wake()
	}
}

// typeAheadCount is how many keys are typed ahead, and the first of them
// (0 for none): IO$M_TYPEAHDCNT's answer.
func (d *drivenState) typeAheadCount() (int, byte) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if len(d.typeAhead) == 0 {
		return 0, 0
	}

	return len(d.typeAhead), d.typeAhead[0]
}

// interrupted is the driver's part of a Ctrl/C or Ctrl/Y that something
// took: the type-ahead is emptied, the line being edited is dropped, and
// Interrupt is echoed (ttline.Notice), or, quiet, a new line only
// (Terminal.InterruptQuietly). It returns the read that was armed, if
// any. The machine's.
func (d *drivenState) interrupted(key byte, quiet bool) *terminalRead {
	d.mu.Lock()
	defer d.mu.Unlock()

	// A key the terminal's route took was echoed, and the read armed
	// then ended, as it was typed (keys): a read armed since is another's,
	// and stays.
	if d.echoedKey {
		armed := d.keyEnded
		d.echoedKey, d.keyEnded = false, nil

		return armed
	}

	d.interruptEcho(key, quiet)

	armed := d.armed
	d.endRead()

	return armed
}

// interruptEcho is the echo part of interrupted: the type-ahead emptied,
// Ctrl/S and Ctrl/O reset, and Interrupt echoed, or, quiet, a new line.
// d.mu is held.
func (d *drivenState) interruptEcho(key byte, quiet bool) {
	d.typeAhead, d.overrun = d.typeAhead[:0], false

	// Ctrl/C and Ctrl/Y reset Ctrl/S and Ctrl/O (table 5.1).
	d.setDiscard(false)
	d.setStopped(false)

	// Quiet, the debugger's prompt comes on a row of its own, with no
	// blank row before it (VMS V7.1, testdata/mu151's case D02). Else a
	// CLI's command read, as any record, starts again after the blank
	// row noticeEnd leaves, as VMS's DCL prompted again after Ctrl/Y
	// (testdata/tt143's case A22).
	switch {
	case !quiet:
		d.echo([]byte(d.interruptNotice(key)))
		d.cursor.bare, d.cursor.blankOwed = true, true
	case d.cursor.col != 0:
		d.echo([]byte("\r\n"))
	}
}

// drivenInterrupt is what a Ctrl/C or Ctrl/Y (key) that something took
// does to t, a driven terminal (Decision 10): the driver's part
// (interrupted), then every $QIO read in t's queue completes with
// SS$_CONTROLC or SS$_CONTROLY, and a line read at the head whose line
// was being edited starts again, its prompt written again. While a
// command in Go holds the terminal's keys (Terminal.SetCommandCtrlC), its
// read isn't started again: the command drops it, and its prompt isn't
// written for a read that won't be made. The machine's.
func (sys *System) drivenInterrupt(t *Terminal, key byte, quiet bool) {
	sys.interruptReads(t, key, quiet, !t.commandCtrlC.Load())
}

// drivenInterruptRouted is drivenInterrupt for a key t's route gave the
// engine (Terminal.SetInterruptRoute): single-user govax's console. If
// the engine still holds the key, the image running is about to be
// offered it, and most likely stopped (DCL's Ctrl/Y level): the line
// read at the head, which may be that image's (LIB$GET_INPUT, RMS's
// $GET), isn't armed again, so that its prompt isn't written for a read
// that won't be made. If an AST takes the key instead, the image's read,
// tried again, arms it then (awaitTerminal). A key the engine has already
// taken, or a key at process 1's own prompt, which the route kept from
// the engine, starts the line again, as drivenInterrupt does.
func (sys *System) drivenInterruptRouted(t *Terminal, key byte) {
	rearm := sys.engine == nil || sys.engine.PendingAttention() != key

	sys.interruptReads(t, key, false, rearm)
}

// interruptReads is drivenInterrupt's work; rearm false leaves a line
// read at the head unarmed (drivenInterruptRouted).
func (sys *System) interruptReads(t *Terminal, key byte, quiet, rearm bool) {
	armed := t.drv.interrupted(key, quiet)

	status := ssControlY
	if key == AttentionCtrlC {
		status = ssControlC
	}

	for i := len(t.queue) - 1; i >= 0; i-- {
		r := t.queue[i]
		if r.req == nil {
			continue
		}

		sys.removeRead(t, i)

		if !r.req.done {
			r.env.completeIO(r.req, ioStatus{status: status})
		}
	}

	if len(t.queue) > 0 && t.queue[0] == armed {
		armed.prompted = false
	}

	if rearm {
		t.promptHead()
	}
}

// drivenInput is a driven terminal's input stream: the finished lines of
// line reads. It is a TerminalSource: ready when a line is there, or the
// line has hung up. A read with nothing there waits for a line (the
// scheduler off); after a hang-up, and the lines read, it is the end.
type drivenInput struct{ d *drivenState }

func (in drivenInput) Read(p []byte) (int, error) {
	d := in.d

	d.mu.Lock()
	defer d.mu.Unlock()

	for len(d.cooked) == 0 && !d.hung {
		d.changed.Wait()
	}

	if len(d.cooked) == 0 {
		return 0, io.EOF
	}

	n := copy(p, d.cooked)
	d.cooked = d.cooked[n:]

	return n, nil
}

func (in drivenInput) Ready() bool {
	in.d.mu.Lock()
	defer in.d.mu.Unlock()

	return len(in.d.cooked) > 0 || in.d.hung
}

// drivenOutput is a driven terminal's output stream: what is written goes
// into its output queue (outq.go), formatted, behind the echo. It never
// waits: a write that a started read holds is held in the driver until
// the read ends. A writer that can wait asks awaitTerminalOutput first.
type drivenOutput struct{ d *drivenState }

func (out drivenOutput) Write(p []byte) (int, error) {
	out.d.write(p, writeOpts{}, true)

	return len(p), nil
}

// WriteOver is Write of a record that has nothing before it and follows
// a line that ended: it writes over that line (rms.OverprintWriter).
func (out drivenOutput) WriteOver(p []byte) (int, error) {
	out.d.write(p, writeOpts{overprint: true}, true)

	return len(p), nil
}

// DrivenVirtualLine is a VirtualLine that pushes its keys (KeyLine): a
// Terminal on it is driven. Feed gives the keys to the Terminal at once,
// on the caller's goroutine, which is the line's goroutine.
type DrivenVirtualLine struct {
	*VirtualLine

	kmu    sync.Mutex
	keys   func([]byte)
	hangUp func()
	held   []byte

	// released counts the Releases, and column is where the last left
	// the cursor (ReturnableLine); onRelease, when not nil, is told each
	// (SetOnRelease).
	released, column int
	onRelease        func(column int)

	// session is the Terminal the line's session is on (HoldTerminal),
	// nil once it has given the line back.
	session atomic.Pointer[Terminal]

	// settle waits for the Terminal's output queue to drain (setSettle).
	settle func()
}

func (l *DrivenVirtualLine) setSettle(settle func()) {
	l.kmu.Lock()
	l.settle = settle
	l.kmu.Unlock()
}

// drained waits until the Terminal has sent what it can to the line.
func (l *DrivenVirtualLine) drained() {
	l.kmu.Lock()
	settle := l.settle
	l.kmu.Unlock()

	if settle != nil {
		settle()
	}
}

// Output is everything the Terminal has sent to the line so far, once its
// output queue has drained (or Ctrl/S holds it).
func (l *DrivenVirtualLine) Output() string {
	l.drained()

	return l.VirtualLine.Output()
}

// TakeOutput is Output, which it then forgets.
func (l *DrivenVirtualLine) TakeOutput() string {
	l.drained()

	return l.VirtualLine.TakeOutput()
}

// NewDrivenVirtualLine returns a driven virtual line whose far end is a
// terminal of type termType, columns wide and rows long.
func NewDrivenVirtualLine(termType string, columns, rows int) *DrivenVirtualLine {
	return &DrivenVirtualLine{VirtualLine: NewVirtualLine(termType, columns, rows)}
}

// SetKeys gives the line its Terminal's key and hang-up handlers, and
// the keys fed before it.
func (l *DrivenVirtualLine) SetKeys(keys func([]byte), hangUp func()) {
	l.kmu.Lock()
	l.keys, l.hangUp = keys, hangUp
	held := l.held
	l.held = nil
	l.kmu.Unlock()

	if len(held) > 0 && keys != nil {
		keys(held)
	}
}

// Feed types keys at the far end. Keys fed after the line hung up are
// lost.
func (l *DrivenVirtualLine) Feed(keys string) {
	if l.HungUp() {
		return
	}

	l.kmu.Lock()

	if l.keys == nil {
		l.held = append(l.held, keys...)
		l.kmu.Unlock()

		return
	}

	push := l.keys
	l.kmu.Unlock()

	push([]byte(keys))
}

// Release is the line given back when its session ends at a console
// that is a terminal like the others (ReturnableLine): its Terminal
// takes no more keys, and the keys typed ahead, with any fed since, are
// held for the next Terminal on it, as the console's login dialog gets
// them on the host terminal. A test logs in again on the line.
func (l *DrivenVirtualLine) Release(finish func() ([]byte, int)) {
	l.kmu.Lock()
	l.keys, l.hangUp = nil, nil
	l.kmu.Unlock()

	typeAhead, column := finish()

	l.session.Store(nil)

	l.kmu.Lock()
	l.held = append(slices.Clone(typeAhead), l.held...)
	l.released++
	l.column = column
	onRelease := l.onRelease
	l.kmu.Unlock()

	if onRelease != nil {
		onRelease(column)
	}
}

// SetOnRelease gives the function told the cursor's column at each
// Release: a console's login dialog (internal/consoledialog), which
// takes the line back.
func (l *DrivenVirtualLine) SetOnRelease(onRelease func(column int)) {
	l.kmu.Lock()
	l.onRelease = onRelease
	l.kmu.Unlock()
}

// Detach takes the line's keys and hang-up away from its Terminal (or
// dialog): keys fed from now on are held for the next SetKeys.
func (l *DrivenVirtualLine) Detach() {
	l.kmu.Lock()
	l.keys, l.hangUp = nil, nil
	l.kmu.Unlock()
}

// Unread puts keys back on the line, before those it holds; while
// something has the keys, they go to it at once.
func (l *DrivenVirtualLine) Unread(keys []byte) {
	if len(keys) == 0 {
		return
	}

	l.kmu.Lock()

	push := l.keys
	if push == nil {
		l.held = append(slices.Clone(keys), l.held...)
	}

	l.kmu.Unlock()

	if push != nil {
		push(keys)
	}
}

// HoldTerminal is told the Terminal a session is made on (TerminalHolder):
// the line's, until it is given back.
func (l *DrivenVirtualLine) HoldTerminal(t *Terminal) { l.session.Store(t) }

// Session is the Terminal the line's session is on, or nil when none is:
// before a login on a console's line, and once its session has given it
// back.
func (l *DrivenVirtualLine) Session() *Terminal { return l.session.Load() }

// Released is how many times the line has been given back (Release), and
// the column where the last left the cursor, once the Terminal's output
// has drained.
func (l *DrivenVirtualLine) Released() (count, column int) {
	l.drained()

	l.kmu.Lock()
	defer l.kmu.Unlock()

	return l.released, l.column
}

// HangUp drops the line, and tells its Terminal.
func (l *DrivenVirtualLine) HangUp() {
	l.VirtualLine.HangUp()

	l.kmu.Lock()
	hangUp := l.hangUp
	l.kmu.Unlock()

	if hangUp != nil {
		hangUp()
	}
}

// ReadArmed reports whether a read waits for t's line: the line being
// edited is a read's, with its prompt written, and nothing typed yet has
// finished it. False for a terminal that isn't driven, or whose line has
// hung up. A test that types at a terminal (internal/multitest) types
// its next line when the terminal is ready for it.
func (t *Terminal) ReadArmed() bool {
	if t.drv == nil {
		return false
	}

	d := t.drv

	d.mu.Lock()
	defer d.mu.Unlock()

	return d.armed != nil && !d.hung
}

// OutputDrained reports whether everything written to t has been sent to
// its line: the output queue is empty, its drain isn't running, and no
// write waits for a read to end. True for a terminal that isn't driven,
// and for one whose line has hung up (its output is lost). Unlike
// DrivenVirtualLine.Output, it doesn't wait.
func (t *Terminal) OutputDrained() bool {
	if t.drv == nil {
		return true
	}

	d := t.drv

	d.mu.Lock()
	defer d.mu.Unlock()

	return d.hung || !d.draining && len(d.pending) == 0 && len(d.held) == 0
}

// Settle waits until a driven terminal's output queue has been sent to
// its line, or Ctrl/S holds it, as a virtual line's reader waits (the
// queue is sent by a goroutine of its own, outq.go). govax's end waits
// here before it gives the host's terminal back, so that the last lines
// a one-shot command wrote aren't lost when the process exits. A terminal
// that isn't driven has no queue: it returns at once.
func (t *Terminal) Settle() {
	if t.drv != nil {
		t.drv.settle()
	}
}

// EndRow ends the row a driven terminal's cursor is on, if anything
// stands on it, so that what the far end shows next starts on a row of
// its own: the line feed the last record left owed (drivenState.lfOwed,
// which a hang-up sends the same way) or, after a write with no line's
// end, a carriage return and a line feed. A fresh row gets nothing.
// govax's end at a one-shot command asks it before Settle and giving the
// host's terminal back (cmd/govax's drivenConsole.close): the program's
// last record ends with a carriage return, as VMS's driver sends one,
// and the host shell's prompt would otherwise be written over it. A
// terminal that isn't driven has no row of its own: nothing is done.
func (t *Terminal) EndRow() {
	if t.drv != nil {
		t.drv.endRow()
	}
}

// isEscapeSequence reports whether a line's terminator is an escape
// sequence (ESC, or the 8-bit CSI or SS3, and what follows).
func isEscapeSequence(t []byte) bool {
	return len(t) > 1 && (t[0] == 0x1B || t[0] == 0x9B || t[0] == 0x8F)
}

// HungUp reports whether t's line has hung up: a driven terminal's
// (Line has no such question; a terminal the host edits says false).
func (t *Terminal) HungUp() bool {
	if t.drv == nil {
		return false
	}

	t.drv.mu.Lock()
	defer t.drv.mu.Unlock()

	return t.drv.hung
}
