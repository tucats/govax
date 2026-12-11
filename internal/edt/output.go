package edt

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is how line mode writes to the terminal (the phase doc's
// Decision 15, from testdata/edt166's captures):
//
//   - At a terminal, what EDT writes after it has read a line begins with
//     a CR, and its prompts do too ("\r*", and INSERT's insert state's
//     "\r" and twelve blanks). After a read a Ctrl/C cancelled, that CR is
//     a CR LF instead, as the driver's " Cancel " echo leaves the cursor
//     where the next line begins. Lines end with "\n", which the terminal
//     writes as CR LF.
//   - A line is shown with its number in twelve columns, then its text,
//     a tab taken to the next 8-column stop of the screen, and a line
//     wider than the terminal broken at its width, the rest from column 1
//     after a CR LF and a CR ("...shows a\r\n\r line longer").
//   - Leaving EDT at a terminal writes the sequence that puts a VT100's
//     modes back as EDT found them, its cursor at the foot of the page.
//   - In a procedure (SYS$INPUT not a terminal) none of the CRs, and no
//     leaving sequence, are written.

// The leads before EDT's output (session.lead).
const (
	leadCR        = "\r"
	leadCancelled = "\r\n"
)

// tabStop is the columns between the screen's tab stops.
const tabStop = 8

// write writes text, after the lead the last read left.
func (s *session) write(text string) {
	if s.lead != "" {
		s.term.Write(s.lead)
		s.lead = ""
	}

	s.term.Write(text)
}

// leave writes, at a terminal, text and then the leaving sequence: the
// VT100's renditions off, G1 ASCII, the scrolling region the whole page,
// the cursor at the page's foot, and the numeric keypad (VMS's ESC [24H at
// 24 lines). In a procedure it writes nothing.
func (s *session) leave(text string) {
	if !s.term.Interactive() {
		return
	}

	_, height := s.term.Size()
	s.write(text + fmt.Sprintf("\x1b[m\x1b)B\x1b[;r\x1b[%dH\r\x1b>", height))
}

// showLine shows line i of b as line mode does, or "[EOB]" at its end;
// brief, if not 0, is how many characters of its text to show (TYPE
// /BRIEF).
func (s *session) showLine(b *buffer.Buffer, i, brief int) {
	l, ok := b.Line(i)
	if !ok {
		s.write("[EOB]\n")

		return
	}

	text := l.Text
	if brief > 0 && len(text) > brief {
		text = text[:brief]
	}

	shown := expandTabs(l.Num.Column() + text)

	width, _ := s.term.Size()
	if width <= 0 {
		width = len(shown)
	}

	brk := "\n"
	if s.term.Interactive() {
		brk = "\n\r"
	}

	var out strings.Builder

	for len(shown) > width {
		out.WriteString(shown[:width] + brk)
		shown = shown[width:]
	}

	out.WriteString(shown + "\n")
	s.write(out.String())
}

// expandTabs is text with each tab taken to the next tab stop, the text's
// first character in column 1.
func expandTabs(text string) string {
	if !strings.Contains(text, "\t") {
		return text
	}

	var out strings.Builder

	for i := 0; i < len(text); i++ {
		if text[i] != '\t' {
			out.WriteByte(text[i])

			continue
		}

		out.WriteByte(' ')

		for out.Len()%tabStop != 0 {
			out.WriteByte(' ')
		}
	}

	return out.String()
}
