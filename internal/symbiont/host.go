package symbiont

import "bytes"

// The host file (Decision 16): what a printer sends its device, as a text
// file the host's print command can print.
//
// The device stream puts the paper's motion *before* each record: a line
// feed, or a form feed when the record starts a new page. A host text
// file instead ends each line. So every line feed and form feed of the
// stream ends the line before it, and a form feed is also kept, at the
// start of the next line, to break the page there. The form feed that
// ends the job is left off, since the host's print command ends its own
// last page. A carriage return inside a line stays as it is, and a
// /PASSALL file's bytes are written untouched (but the form feed the
// symbiont adds after them is a page break like any other).

// Host is the job's pieces as a host text file: each through the driver,
// as Stream sends them, then turned into lines ended by "\n", or by
// "\r\n" when crlf (a Windows host).
func (p *Printer) Host(pieces []Piece, crlf bool) []byte {
	h := hostWriter{eol: "\n"}
	if crlf {
		h.eol = "\r\n"
	}

	for _, piece := range pieces {
		if !piece.Raw {
			h.convert(p.Device.Apply(piece.Data))

			continue
		}

		data := piece.Data
		ends := len(data) > 0 && data[len(data)-1] == '\f'

		if ends {
			data = data[:len(data)-1]
		}

		h.raw(data)

		if ends {
			h.convert([]byte{'\f'})
		}
	}

	return h.finish()
}

// hostWriter builds a host file a byte at a time.
type hostWriter struct {
	out      bytes.Buffer
	eol      string
	started  bool // anything written yet
	inLine   bool // the current line has text
	pendingF bool // a form feed to start the next line
}

// begin starts the next line's text, with the page break owed it.
func (h *hostWriter) begin() {
	if h.pendingF {
		h.out.WriteByte('\f')
		h.pendingF = false
	}

	h.started = true
	h.inLine = true
}

// convert turns stream bytes into host lines.
func (h *hostWriter) convert(b []byte) {
	for _, c := range b {
		switch c {
		case '\n':
			if h.pendingF {
				// A page with nothing on its first line but motion.
				h.begin()
			}

			h.out.WriteString(h.eol)
			h.started = true
			h.inLine = false
		case '\f':
			if h.pendingF {
				// Two page breaks in a row: an empty page between.
				h.begin()
			}

			// The form feed ends the line before it, unless the file
			// hasn't started: its first page needs no break.
			if h.started {
				h.out.WriteString(h.eol)
				h.pendingF = true
			}

			h.inLine = false
		default:
			if !h.inLine {
				h.begin()
			}

			h.out.WriteByte(c)
		}
	}
}

// raw writes bytes as they are.
func (h *hostWriter) raw(b []byte) {
	if len(b) == 0 {
		return
	}

	h.begin()
	h.out.Write(b)
	h.inLine = b[len(b)-1] != '\n'
}

// finish ends the last line; a page break still owed is the job's last
// form feed, left off.
func (h *hostWriter) finish() []byte {
	if h.inLine {
		h.out.WriteString(h.eol)
	}

	return h.out.Bytes()
}
