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

// write writes text, after the lead the last read left. On the screen
// it is kept for the screen to show after the command line
// (screenmode.go).
func (s *session) write(text string) {
	if s.onScreen() {
		s.scr.pending.WriteString(text)
		s.lead = ""

		return
	}

	if s.lead != "" {
		s.term.Write(s.lead)
		s.lead = ""
	}

	s.term.Write(text)
}

// leave writes, at a terminal, text and then the leaving sequence: the
// VT100's renditions off, G1 ASCII, the scrolling region the whole page,
// the cursor at the page's foot, the terminal's own width if SET SCREEN
// changed it, and the numeric keypad (VMS's ESC [24H at 24 lines). In a
// procedure it writes nothing.
func (s *session) leave(text string) {
	// On the screen, the screen leaves first (screenmode.go's exitScreen).
	if !s.term.Interactive() || s.onScreen() {
		return
	}

	// A startup file's QUIT or EXIT writes its text now, and the leaving
	// sequence once the start is shown (testdata/edt171's C12).
	if s.inStartup() {
		s.write(text)

		return
	}

	// A hardcopy terminal has no modes to put back (unconfirmed).
	if s.startKind == hardcopyKind {
		s.write(text)

		return
	}

	_, height := s.term.Size()

	// A SET SCREEN width other than the terminal's is put back, after a
	// line's end (testdata/edt167b's Z02, left at 60 columns).
	restore := ""
	if s.set.Screen != s.startScreen {
		restore = "\n" + screenWidthSequence(s.startScreen)
	}

	s.write(text + fmt.Sprintf("\x1b[m\x1b)B\x1b[;r\x1b[%dH%s\r\x1b>", height, restore))
}

// showLine shows line i of b as line mode does, or SET TEXT END's text
// ("[EOB]") at its end; brief, if not 0, is how many characters of its
// text to show (TYPE /BRIEF).
//
// The line is its number in twelve columns (none with SET NONUMBERS),
// then its text as displayed shows it. A line wider than the screen
// breaks at its width, the rest from column 1: after a CR LF and a CR at
// the terminal's own width (Phase 166), after a CR LF alone at another
// SET SCREEN width (testdata/edt167b's Y01 at 40 columns).
func (s *session) showLine(b *buffer.Buffer, i, brief int) {
	l, ok := b.Line(i)
	if !ok {
		s.write(s.symbols(s.set.TextEnd, 0) + "\n")

		return
	}

	text := l.Text
	if brief > 0 && len(text) > brief {
		text = text[:brief]
	}

	prefix := ""
	if s.set.Numbers {
		prefix = l.Num.Column()
	}

	shown := prefix + s.displayed(text, len(prefix))

	width := s.screenWidth()

	brk := "\n"
	if s.term.Interactive() && (s.set.Screen == s.startScreen || s.set.Screen == wideScreen) {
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

// wideScreen is a VT100's width in 132-column mode.
const wideScreen = 132

// displayed is a line's text as TYPE shows it, its first character in
// column col (from 0): with SET CASE UPPER a quote before each capital,
// the Multinational set's too (testdata/edt167b's Y01: 'F'<U">'R), with
// LOWER before each small letter (G02; unconfirmed for the 8-bit ones),
// then its symbols.
func (s *session) displayed(text string, col int) string {
	if s.set.Case != caseNone {
		var marked strings.Builder

		for i := 0; i < len(text); i++ {
			c := text[i]
			if (s.set.Case == caseUpper && isCapital(c)) || (s.set.Case == caseLower && isSmall(c)) {
				marked.WriteByte('\'')
			}

			marked.WriteByte(c)
		}

		text = marked.String()
	}

	return s.symbols(text, col)
}

// symbols is text as EDT shows it, its first character in column col
// (from 0): each tab taken to the next tab stop, and each character that
// isn't a printable ASCII one as its symbol in Appendix A's table
// (mcsSymbols). With SET TERMINAL EIGHTBIT, the Multinational set's
// graphic characters are sent as they are (Y01).
func (s *session) symbols(text string, col int) string {
	var out strings.Builder

	for i := 0; i < len(text); i++ {
		c := text[i]

		switch {
		case c == '\t':
			out.WriteByte(' ')

			for (col+out.Len())%tabStop != 0 {
				out.WriteByte(' ')
			}

		case c >= ' ' && c < 0x7F:
			out.WriteByte(c)

		case s.set.Terminal.EightBit && isMCSGraphic(c):
			out.WriteByte(c)

		default:
			out.WriteString(mcsSymbols[c])
		}
	}

	return out.String()
}

// isMCSGraphic reports whether c is one of the DEC Multinational set's
// graphic characters above ASCII (mcsGraphics).
func isMCSGraphic(c byte) bool { return mcsGraphics[c] != "" }

// mcsSymbols is each code's symbol, from the EDT Reference Manual's
// Appendix A (Table A-1): ^@ to ^_ for the C0 codes but <LF>, <VT>,
// <FF>, <CR>, <ESC>; <DEL>; the C1 codes by name, <X80> where none; the
// letters and signs by their symbols; a reserved code <Xnn>. The manual
// prints quotes as typographic marks, here ' and `; its <I'> for 207 and
// <Y'> for 221 are taken as the umlauts their descriptions say, <I"> and
// <Y"> (unconfirmed: the probe tried neither), and its XB4 as <XB4>.
// Printable ASCII is itself; a tab is expanded, not looked up.
var mcsSymbols = func() (t [256]string) {
	for c := 0; c < 0x20; c++ {
		t[c] = "^" + string(rune('@'+c))
	}

	t['\n'], t['\v'], t['\f'], t['\r'], t[0x1B] = "<LF>", "<VT>", "<FF>", "<CR>", "<ESC>"
	t[0x7F] = "<DEL>"

	for c := 0x80; c < 0x100; c++ {
		t[c] = fmt.Sprintf("<X%02X>", c)
	}

	c1 := []string{
		0x84: "IND", "NEL", "SSA", "ESA", "HTS", "HTJ", "VTS", "PLD", "PLU", "RI", "SS2", "SS3",
		"DCS", "PU1", "PU2", "STS", "CCH", "MW", "SPA", "EPA",
		0x9B: "CSI", "ST", "OSC", "PM", "APC",
	}

	for c, name := range c1 {
		if name != "" {
			t[c] = "<" + name + ">"
		}
	}

	for c, sym := range mcsGraphics {
		if sym != "" {
			t[c] = "<" + sym + ">"
		}
	}

	return t
}()

// mcsGraphics is each of the Multinational set's graphic characters above
// ASCII by its symbol's text, "" for the other codes: Table A-1's letters
// and signs. The manual's cent sign prints as "C\ " and is taken as C/
// (unconfirmed).
var mcsGraphics = func() (t [256]string) {
	signs := map[byte]string{
		0xA1: "!!", 0xA2: "C/", 0xA3: "L-", 0xA5: "Y-", 0xA7: "S0", 0xA8: "X0", 0xA9: "C0",
		0xAA: "a_", 0xAB: "<<", 0xB0: "0^", 0xB1: "+-", 0xB2: "2^", 0xB3: "3^", 0xB5: "/U",
		0xB6: "P!", 0xB7: ".^", 0xB9: "1^", 0xBA: "0_", 0xBB: ">>", 0xBC: "14", 0xBD: "12",
		0xBF: "??", 0xC6: "AE", 0xC7: "C,", 0xD1: "N~", 0xD7: "OE", 0xD8: "O/", 0xDF: "ss",
		0xE6: "ae", 0xE7: "c,", 0xF1: "n~", 0xF7: "oe", 0xF8: "o/",
	}

	// The letters with marks, capital and small: A, E, I, O, U, and Y, with
	// the marks Table A-1 gives each, in its order.
	marked := []struct {
		at    byte
		base  string
		marks string
	}{
		{0xC0, "A", "`'^~\"*"}, {0xC8, "E", "`'^\""}, {0xCC, "I", "`'^\""},
		{0xD2, "O", "`'^~\""}, {0xD9, "U", "`'^\""}, {0xDD, "Y", "\""},
	}

	for _, m := range marked {
		for k, mark := range m.marks {
			upper := m.at + byte(k)
			t[upper] = m.base + string(mark)
			t[upper+0x20] = strings.ToLower(m.base) + string(mark)
		}
	}

	for c, sym := range signs {
		t[c] = sym
	}

	return t
}()

// cursorText is the cursor's line as hardcopy change mode shows it (the
// phase doc's "The probe's run", 1, and edt168c's Y07): the line's text
// with the cursor's character in brackets, `<CR>` in them for its
// terminator, and SET TEXT END's text alone, with no brackets added, at
// the buffer's end. A tab is expanded from the column the output has
// reached, the "[" before it counted ("[" and seven blanks and "]" for a
// tab in column 0). The line isn't broken at the width here.
func (s *session) cursorText(w walker, p pos) string {
	t, ok := w.text(p.line)
	if !ok {
		return s.symbols(s.set.TextEnd, 0)
	}

	var out strings.Builder

	for i := 0; i < len(t); i++ {
		if i == p.col {
			out.WriteByte('[')
		}

		out.WriteString(s.symbols(t[i:i+1], out.Len()))

		if i == p.col {
			out.WriteByte(']')
		}
	}

	if p.col >= len(t) {
		out.WriteString("[<CR>]")
	}

	return out.String()
}

// cursorShown is cursorText broken at the terminal's width, a line's end
// at each break: the width the terminal had when EDT began, whatever SET
// SCREEN says, the brackets counted (edt168c's Y07: a line of 83 broke
// after 80 at SET SCREEN 40, and the cursor in column 79 split its
// brackets).
func (s *session) cursorShown(w walker, p pos) string {
	text := s.cursorText(w, p)

	width := s.startScreen
	if width <= 0 {
		width = 80
	}

	var out strings.Builder

	for len(text) > width {
		out.WriteString(text[:width] + "\n")
		text = text[width:]
	}

	out.WriteString(text)

	return out.String()
}
