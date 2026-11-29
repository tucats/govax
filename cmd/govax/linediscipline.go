package main

import (
	"io"
	"sync"
	"sync/atomic"
	"unicode/utf8"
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
// It reads the keys, as bytes, from source, and gives attentionStdin's
// pump exactly the reads a cooked Unix terminal gives it, so the pump
// treats both hosts alike:
//
//   - A line ended by Return is one read: the line and a newline. Return
//     is echoed as a new line.
//   - CTRL/Z after some text ends the line without a newline: one read of
//     the text alone. CTRL/Z on an empty line is a read of nothing, with
//     io.EOF. (The pump makes VMS's CTRL/Z of both, as on Unix.)
//   - DEL or Backspace erases the last character typed, and CTRL/U the
//     whole line, on the screen too.
//   - CTRL/C and CTRL/Y are passed on at once, each a read of its own, and
//     the line typed so far is dropped, as a Unix terminal's interrupt
//     drops it. (The pump takes them as the keys, where Unix makes them
//     signals.)
//   - Printable characters, UTF-8 too, are kept and echoed. Other control
//     characters are kept and not echoed. An escape sequence (an arrow
//     key's) is dropped: there's no cursor to move in a line being typed
//     this way.
//
// While readline reads a command line (atPrompt), every byte is passed on
// as it comes, with no editing and no echo: readline does both. A line
// half typed when the prompt starts is passed on then, as raw bytes, as a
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
	// typed is echoed but Return's new line.
	noEcho atomic.Bool

	// mu is held by Read: one read at a time.
	mu sync.Mutex

	// line is the line being typed, not yet given to a reader.
	line []byte

	// ready is what the next Read returns; eof says it returns io.EOF
	// with nothing (CTRL/Z on an empty line).
	ready []byte
	eof   bool

	// raw is keys read from source and not yet handled: what followed
	// the key that ended a read.
	raw []byte

	// escape is the state of an escape sequence being dropped.
	escape escapeState
}

// escapeState is where the discipline is in an escape sequence it drops.
type escapeState int

const (
	escNone     escapeState = iota
	escStarted              // ESC seen
	escSequence             // ESC [ or ESC O seen: until the final byte
)

// The keys the discipline edits with, besides the VMS control keys.
const (
	charBackspace = 0x08
	charCtrlU     = 0x15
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
		if len(d.line) > 0 && d.atPrompt() {
			d.ready, d.line = d.line, nil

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
		d.escape = escNone
		d.ready = append(append(d.ready, d.line...), b)
		d.line = nil

		return false
	}

	if d.dropEscape(b) {
		return false
	}

	switch b {
	case '\r', '\n':
		d.write("\r\n", true)
		d.ready = append(d.line, '\n')
		d.line = nil

		return true

	case charCtrlZ:
		if len(d.line) == 0 {
			d.eof = true
		} else {
			d.ready, d.line = d.line, nil
		}

		return true

	case charCtrlC, charCtrlY:
		d.line = nil
		d.ready = []byte{b}

		return true

	case charDEL, charBackspace:
		d.erase()

	case charCtrlU:
		for len(d.line) > 0 {
			d.erase()
		}

	default:
		d.line = append(d.line, b)

		if b >= ' ' || b == '\t' {
			d.write(string([]byte{b}), false) // a byte, not a rune: UTF-8 comes a byte at a time
		}
	}

	return false
}

// dropEscape reports whether b is part of an escape sequence, which the
// discipline drops: ESC, then [ or O, then bytes up to the final one
// (@ to ~). An ESC followed by anything else is dropped alone, and the
// byte after it handled as usual.
func (d *lineDiscipline) dropEscape(b byte) bool {
	switch d.escape {
	case escStarted:
		if b == '[' || b == 'O' {
			d.escape = escSequence

			return true
		}

		d.escape = escNone

	case escSequence:
		if b >= 0x40 && b <= 0x7E {
			d.escape = escNone
		}

		return true
	}

	if b == charEscape {
		d.escape = escStarted

		return true
	}

	return false
}

// erase takes the last character (a whole UTF-8 sequence) off the line,
// and off the screen if it was echoed.
func (d *lineDiscipline) erase() {
	if len(d.line) == 0 {
		return
	}

	r, size := utf8.DecodeLastRune(d.line)
	d.line = d.line[:len(d.line)-size]

	if r >= ' ' || r == utf8.RuneError {
		d.write("\b \b", false)
	}
}

// write echoes text, unless the echo is off and always is false (always is
// Return's new line, which is echoed even then, as ECHONL does on Unix).
func (d *lineDiscipline) write(text string, always bool) {
	if d.echo == nil || (d.noEcho.Load() && !always) {
		return
	}

	_, _ = io.WriteString(d.echo, text)
}
