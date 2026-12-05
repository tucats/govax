package main

import (
	"io"
	"sync"
	"sync/atomic"

	"github.com/tucats/govax/internal/ttline"
)

// lineDiscipline is the line editing and echo a terminal driver does for a
// program's read, done by govax, for a host whose terminal govax keeps in
// raw mode for the whole session: the Windows console
// (docs/planning/PHASE-118 - Windows terminal.md, A.5). On macOS and Linux
// the host's terminal driver does this in its ordinary ("cooked") mode,
// and govax switches to raw mode only while readline reads a command
// line. A Windows console can't be switched under a read that is waiting,
// so govax never switches it, and does the cooked mode's work here.
//
// The editing is VMS's: each line is edited by internal/ttline, the line
// editor govax's driven terminals use, with line editing on, no length
// limit, and the one-line recall VMS's driver gives a program's read
// (Up or Ctrl/B brings back the last line read). So a program's read at
// the Windows console has VMS's editing keys: the arrows, Ctrl/A (insert
// or overstrike), Ctrl/E, Ctrl/H (the line's start, not an erase), Ctrl/J
// (a word), DEL, Ctrl/U, Ctrl/R, Ctrl/V, Tab (docs/planning/PHASE-143 -
// terminal line editing.md, Decision 14).
//
// It reads the keys, as bytes, from source, and gives attentionStdin's
// pump exactly the reads a cooked Unix terminal gives it, so the pump
// treats both hosts alike:
//
//   - A line ended by Return is one read: the line and a newline. Return
//     is echoed as a new line.
//   - CTRL/Z after some text ends the line without a newline: one read of
//     the text alone. CTRL/Z on an empty line is a read of nothing, with
//     io.EOF. (The pump makes VMS's CTRL/Z of both, as on Unix, and echoes
//     *Exit* itself: the editor's echo of it is dropped.)
//   - CTRL/C and CTRL/Y (and F6, which is CTRL/C) are passed on at once,
//     each a read of its own, and the line typed so far is dropped, as a
//     Unix terminal's interrupt drops it. (The pump takes them as the
//     keys, where Unix makes them signals.)
//   - Other control keys that edit nothing are ignored, as VMS ignores
//     them with line editing on; so is an escape sequence that is no
//     editing key (ttline.Params.DropSequences): a cooked line can't end
//     in one.
//   - With the echo off (SET TERMINAL/NOECHO) the line isn't edited, as
//     VMS's NOECHO read isn't: DEL, Ctrl/U, and Ctrl/R still act, and any
//     other control key ends the line, as a terminator of VMS's default
//     set, given on with a newline. Return's new line is echoed, as ECHONL
//     does on Unix.
//
// The console's width isn't known to the discipline, nor the column the
// program's prompt left the cursor in, so a line isn't wrapped by the
// editor: the console wraps it, and the cursor can't be moved back over
// the wrap.
//
// While readline reads a command line (atPrompt), every byte is passed on
// as it comes, with no editing and no echo: readline does both. A line
// half typed when the prompt starts is passed on then, as it stands, as a
// Unix terminal's waiting characters are when readline makes it raw.
type lineDiscipline struct {
	// source gives the keys. A Read that returns nothing and no error
	// lets the discipline look at atPrompt again (a source woken because
	// the prompt began, so a line half typed is handed over at once).
	source io.Reader

	// atPrompt reports whether readline is reading a command line.
	atPrompt func() bool

	// echo is where typed characters are echoed (the terminal).
	echo io.Writer

	// noEcho is set while the echo is off (SET TERMINAL/NOECHO): nothing
	// typed is echoed but Return's new line. It is read when a line
	// starts.
	noEcho atomic.Bool

	// mu is held by Read: one read at a time.
	mu sync.Mutex

	// editor is the line being typed, nil before its first key;
	// lineNoEcho, whether the echo was off when it started.
	editor     *ttline.Editor
	lineNoEcho bool

	// last is the last line read, for the editor's recall.
	last string

	// ready is what the next Read returns; eof says it returns io.EOF
	// with nothing (CTRL/Z on an empty line).
	ready []byte
	eof   bool

	// raw is keys read from source and not yet handled: what followed
	// the key that ended a read.
	raw []byte
}

// Keys named here and in consolekeys.go, besides the VMS control keys.
const (
	charBackspace = 0x08
	charCR        = '\r'
	charEscape    = 0x1B
	charDEL       = 0x7F
)

// newLineDiscipline returns a discipline reading keys from source and
// echoing on echo; atPrompt says when readline is reading.
func newLineDiscipline(source io.Reader, atPrompt func() bool, echo io.Writer) *lineDiscipline {
	return &lineDiscipline{source: source, atPrompt: atPrompt, echo: echo}
}

// setEcho turns the echo on or off, and returns what puts it back as it
// was: DCL's Interpreter.TerminalEcho for a terminal govax echoes itself.
func (d *lineDiscipline) setEcho(on bool) (restore func()) {
	was := !d.noEcho.Swap(!on)

	return func() { d.noEcho.Store(!was) }
}

// Read gives the next read a cooked terminal would give: see
// lineDiscipline.
func (d *lineDiscipline) Read(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if len(p) == 0 {
		return 0, nil
	}

	buf := make([]byte, 256)

	for {
		if len(d.ready) > 0 {
			n := copy(p, d.ready)
			d.ready = d.ready[n:]

			return n, nil
		}

		if d.eof {
			d.eof = false

			return 0, io.EOF
		}

		if len(d.raw) > 0 {
			keys := d.raw
			d.raw = nil
			d.handle(keys)

			continue
		}

		// At a prompt, a line half typed goes to readline as it is.
		if d.editor != nil && d.atPrompt() {
			d.ready, d.editor = []byte(d.editor.Line()), nil

			continue
		}

		n, err := d.source.Read(buf)
		if n > 0 {
			d.raw = append(d.raw, buf[:n]...)

			continue
		}

		if err != nil {
			return 0, err
		}
	}
}

// handle takes keys until one ends a read (ready or eof is set); the rest
// wait in raw.
func (d *lineDiscipline) handle(keys []byte) {
	for i, b := range keys {
		if d.key(b) {
			d.raw = append(d.raw, keys[i+1:]...)

			return
		}
	}
}

// key handles one key, and reports whether it ended a read. At a prompt
// no key does: what readline is to read collects in ready, and Read
// returns it when the keys read so far run out.
func (d *lineDiscipline) key(b byte) bool {
	if d.atPrompt() {
		if d.editor != nil {
			d.ready = append(d.ready, d.editor.Line()...)
			d.editor = nil
		}

		d.ready = append(d.ready, b)

		return false
	}

	if b == charCtrlC || b == charCtrlY {
		d.editor = nil
		d.ready = []byte{b}

		return true
	}

	if d.editor == nil {
		d.editor = d.newEditor()
	}

	echo, done := d.editor.Key(b)
	if !done {
		d.write(echo)

		return false
	}

	res := d.editor.Result()
	d.editor = nil

	return d.finish(res, echo)
}

// newEditor starts a line: line editing on unless the echo is off, no
// prompt (the program wrote its own), the last line to recall.
func (d *lineDiscipline) newEditor() *ttline.Editor {
	d.lineNoEcho = d.noEcho.Load()

	p := ttline.Params{
		Editing:       true,
		NoEcho:        d.lineNoEcho,
		MechTab:       true,
		DropSequences: true,
	}

	if d.last != "" {
		p.Recall = []string{d.last}
	}

	e, _ := ttline.New(p)

	return e
}

// finish hands on res, a finished line, its last key's echo being echo,
// and reports that it ended a read (see lineDiscipline).
func (d *lineDiscipline) finish(res ttline.Result, echo []byte) bool {
	if res.Reason == ttline.Interrupt {
		d.ready = []byte{charCtrlC}

		return true
	}

	if len(res.Line) > 0 {
		d.last = string(res.Line)
	}

	if len(res.Terminator) == 1 && res.Terminator[0] == charCtrlZ {
		if len(res.Line) == 0 {
			d.eof = true
		} else {
			d.ready = res.Line
		}

		return true
	}

	d.write(echo)

	if len(res.Terminator) == 1 && res.Terminator[0] == charCR && d.lineNoEcho {
		d.write([]byte("\r\n"))
	}

	d.ready = append(res.Line, '\n')

	return true
}

// write echoes text.
func (d *lineDiscipline) write(text []byte) {
	if d.echo == nil || len(text) == 0 {
		return
	}

	_, _ = d.echo.Write(text)
}
