package termscript

import (
	"fmt"
	"io"
	"strings"
)

// CaptureWidth is the most characters of notation an output line of a
// capture holds before the capture breaks it. A line's last token is never
// split, and a trailing space written <SP> can add three more.
const CaptureWidth = 120

// The capture's tags: the first character of each line, before a space.
const (
	tagEnded  = '|' // the session ended the line with CR LF
	tagBroken = ':' // the capture broke the line; nothing lies between
	tagEvent  = '#' // a script event, not output
)

// ASCII control characters the capture looks at.
const (
	byteLF  = 0x0A
	byteCR  = 0x0D
	byteESC = 0x1B
)

// A CaptureWriter writes a session's output, and the script's events
// between it, as a capture (the package doc). Output comes through Write
// in pieces of any size, as it arrives: an escape sequence or a CR LF
// pair may be split between two writes, so the writer holds a pending
// CR and an unfinished escape sequence until it knows what follows.
//
// A CaptureWriter is not safe for use by several goroutines at once.
type CaptureWriter struct {
	w io.Writer

	// line is the notation of the output line in progress, without its
	// tag.
	line []byte

	// cr says a CR was the last byte: if an LF follows, the two end the
	// line (tag "|"); otherwise the CR is written as <CR>.
	cr bool

	// esc is an escape sequence begun and not yet finished: the capture
	// can't tell whether to break the line before it until it knows the
	// sequence's final character.
	esc []byte

	// err is the first error from w; once set, nothing more is written.
	err error
}

// NewCaptureWriter returns a CaptureWriter that writes the capture to w.
func NewCaptureWriter(w io.Writer) *CaptureWriter {
	return &CaptureWriter{w: w}
}

// Write takes output the session sent. It always takes all of p; the
// error is the first one writing the capture met.
func (c *CaptureWriter) Write(p []byte) (int, error) {
	for _, b := range p {
		c.put(b)
	}

	return len(p), c.err
}

// Event writes a script event: each line of text as a "#" line. The
// output line in progress is ended first (tag ":"), with whatever is
// pending, so that the event stands exactly where it happened in the
// output.
func (c *CaptureWriter) Event(text string) error {
	c.flushPending()

	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			c.writeString(string(tagEvent) + "\n")
		} else {
			c.writeString(string(tagEvent) + " " + line + "\n")
		}
	}

	return c.err
}

// Flush ends the output line in progress, writing a pending CR or
// unfinished escape sequence as it stands. Call it when the capture ends.
func (c *CaptureWriter) Flush() error {
	c.flushPending()

	return c.err
}

// put takes one byte of output.
func (c *CaptureWriter) put(b byte) {
	// An escape sequence in progress takes the byte if it can; if the
	// byte can't continue it, the sequence is written as it stands, and
	// the byte is taken as any other.
	if c.esc != nil {
		switch escapeNext(c.esc, b) {
		case escMore:
			c.esc = append(c.esc, b)

			return
		case escDone:
			c.esc = append(c.esc, b)
			c.finishEscape()

			return
		case escBroken:
			c.emitAll(c.esc)
			c.esc = nil
		}
	}

	// A CR waits to see whether an LF follows it.
	if c.cr {
		c.cr = false

		if b == byteLF {
			c.endLine(tagEnded)

			return
		}

		c.emit(byteCR)
	}

	switch b {
	case byteCR:
		c.cr = true
	case byteLF:
		// A lone LF: shown, and the line broken after it.
		c.emit(byteLF)
		c.endLine(tagBroken)
	case byteESC, byteCSI:
		c.esc = []byte{b}
	default:
		c.emit(b)
	}
}

// finishEscape writes a finished escape sequence, on a new line if it
// moves the cursor or erases and the line in progress has something on
// it.
func (c *CaptureWriter) finishEscape() {
	if movesCursor(c.esc) && len(c.line) > 0 {
		c.endLine(tagBroken)
	}

	c.emitAll(c.esc)
	c.esc = nil
}

// flushPending writes what waits (an unfinished escape sequence, a CR)
// as it stands, and ends the line in progress, if it has anything on it,
// as broken by the capture.
func (c *CaptureWriter) flushPending() {
	if c.esc != nil {
		c.emitAll(c.esc)
		c.esc = nil
	}

	if c.cr {
		c.cr = false
		c.emit(byteCR)
	}

	if len(c.line) > 0 {
		c.endLine(tagBroken)
	}
}

// emitAll adds each byte's notation to the line in progress.
func (c *CaptureWriter) emitAll(bs []byte) {
	for _, b := range bs {
		c.emit(b)
	}
}

// emit adds one byte's notation to the line in progress, breaking the line
// first if the notation would take it past CaptureWidth.
func (c *CaptureWriter) emit(b byte) {
	t := token(b)

	if len(c.line) > 0 && len(c.line)+len(t) > CaptureWidth {
		c.endLine(tagBroken)
	}

	c.line = append(c.line, t...)
}

// endLine writes the line in progress with its tag, and starts a new one.
// A space at the line's end is written <SP>. An empty line is written as
// the tag alone, so that it has no trailing blank either.
func (c *CaptureWriter) endLine(tag byte) {
	line := c.line
	c.line = c.line[:0]

	if len(line) == 0 {
		c.writeString(string(tag) + "\n")

		return
	}

	text := string(line)
	if strings.HasSuffix(text, " ") {
		text = text[:len(text)-1] + "<SP>"
	}

	c.writeString(string(tag) + " " + text + "\n")
}

// writeString writes s to the capture, unless an earlier write failed.
func (c *CaptureWriter) writeString(s string) {
	if c.err == nil {
		_, c.err = io.WriteString(c.w, s)
	}
}

// What a byte does to an escape sequence in progress (escapeNext).
type escapeStep int

const (
	escMore   escapeStep = iota // the byte continues the sequence
	escDone                     // the byte is the sequence's final character
	escBroken                   // the byte can't be part of the sequence
)

// escapeNext says what byte b does to the escape sequence seq, which has
// begun (with ESC or the 8-bit CSI) and isn't finished. The forms are
// those of the VT100 User Guide's chapter 3 (ANSI X3.41 and X3.64):
//
//	ESC [ params intermediates final    a control sequence (CSI); the
//	                                    8-bit CSI stands for ESC [
//	ESC intermediates final             an escape sequence
//
// where a parameter byte is 0x30 to 0x3F (digits, ";", and the private
// markers "?" and the like), an intermediate 0x20 to 0x2F, a control
// sequence's final 0x40 to 0x7E, and an escape sequence's 0x30 to 0x7E.
// Any other byte (a control character in the middle, say) breaks the
// sequence: the capture writes what it had, and takes the byte afresh.
func escapeNext(seq []byte, b byte) escapeStep {
	csi := seq[0] == byteCSI || len(seq) >= 2 && seq[1] == '['

	if !csi {
		switch {
		case len(seq) == 1 && b == '[':
			return escMore // ESC [ begins a control sequence
		case b >= 0x20 && b <= 0x2F:
			return escMore
		case b >= 0x30 && b <= 0x7E:
			return escDone
		}

		return escBroken
	}

	// In a control sequence, parameters come before intermediates.
	afterIntro := seq[1:]
	if seq[0] == byteESC {
		afterIntro = seq[2:]
	}

	inIntermediates := len(afterIntro) > 0 && afterIntro[len(afterIntro)-1] <= 0x2F

	switch {
	case b >= 0x30 && b <= 0x3F && !inIntermediates:
		return escMore
	case b >= 0x20 && b <= 0x2F:
		return escMore
	case b >= 0x40 && b <= 0x7E:
		return escDone
	}

	return escBroken
}

// movesCursor reports whether a finished escape sequence moves the cursor
// or erases, so that the capture starts a new line for it: in a control
// sequence with no intermediates, CUU, CUD, CUF, CUB (A to D), CUP (H),
// HVP (f), ED (J), EL (K), and DECSTBM (r); in an escape sequence with no
// intermediates, IND (D), RI (M), NEL (E), DECSC (7), and DECRC (8).
// ESC # 8, DECALN, has an intermediate and isn't DECRC.
func movesCursor(seq []byte) bool {
	final := seq[len(seq)-1]
	body := seq[1 : len(seq)-1] // what lies between the introducer and the final

	if seq[0] == byteESC && len(seq) >= 2 && seq[1] == '[' && len(seq) > 2 {
		body = seq[2 : len(seq)-1]

		return noIntermediates(body) && strings.IndexByte("ABCDHfJKr", final) >= 0
	}

	if seq[0] == byteCSI {
		return noIntermediates(body) && strings.IndexByte("ABCDHfJKr", final) >= 0
	}

	return len(body) == 0 && strings.IndexByte("DME78", final) >= 0
}

// noIntermediates reports whether a control sequence's parameters and
// intermediates hold no intermediate byte (0x20 to 0x2F).
func noIntermediates(body []byte) bool {
	for _, b := range body {
		if b <= 0x2F {
			return false
		}
	}

	return true
}

// DecodeCapture reads a capture and returns the bytes of output it holds,
// exactly as the session sent them: each "|" line's notation and a CR LF,
// each ":" line's notation alone, and the "#" lines left out. The output
// a CAPTURE OFF left out is, of course, not there.
func DecodeCapture(text string) ([]byte, error) {
	var out []byte

	lines := strings.Split(text, "\n")

	// A capture ends with a newline, which leaves an empty last element.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	for n, line := range lines {
		if line == "" {
			return nil, fmt.Errorf("line %d is empty, a capture line starts with a tag", n+1)
		}

		tag := line[0]
		if tag == tagEvent {
			continue
		}

		if tag != tagEnded && tag != tagBroken {
			return nil, fmt.Errorf("line %d starts with %q, not a capture tag", n+1, tag)
		}

		body := line[1:]
		if body != "" {
			if body[0] != ' ' {
				return nil, fmt.Errorf("line %d has no space after its tag", n+1)
			}

			body = body[1:]
		}

		b, err := DecodeString(body, nil)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n+1, err)
		}

		out = append(out, b...)

		if tag == tagEnded {
			out = append(out, byteCR, byteLF)
		}
	}

	return out, nil
}
