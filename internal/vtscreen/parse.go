package vtscreen

import "fmt"

// The parser's states: what the bytes read so far have begun.
type parseState uint8

const (
	stGround   parseState = iota // between sequences: characters are shown
	stEscape                     // ESC read
	stEscInter                   // ESC and one or more intermediates read
	stCSI                        // ESC [ (or the 8-bit CSI) read: a control sequence
	stVT52Line                   // VT52's ESC Y read: the line comes next
	stVT52Col                    // VT52's ESC Y and the line read: the column comes next
)

// maxParam caps a parameter's value, so that a long run of digits can't
// overflow; no VT100 parameter means anything near it.
const maxParam = 16383

// parser is the state of a sequence being read.
type parser struct {
	state parseState

	// An escape sequence's intermediates (0x20 to 0x2F), such as the "("
	// of SCS or the "#" of DECDWL.
	inter []byte

	// A control sequence's parameters, 0 for one left out (the default),
	// and whether a digit or ";" has been read for the last one.
	params  []int
	started bool

	// private is the sequence's private marker ("?" for DEC's private
	// modes), 0 for none. ignore says the sequence has a form no VT100
	// sequence has (an intermediate, a marker after a parameter); it is
	// read to its end and not carried out.
	private byte
	ignore  bool

	// vt52Line is the line of a VT52 ESC Y, until its column comes.
	vt52Line byte
}

// Control characters the parser acts on (table 3-10).
const (
	cBEL = 0x07
	cBS  = 0x08
	cHT  = 0x09
	cLF  = 0x0A
	cVT  = 0x0B
	cFF  = 0x0C
	cCR  = 0x0D
	cSO  = 0x0E
	cSI  = 0x0F
	cCAN = 0x18
	cSUB = 0x1A
	cESC = 0x1B
	cDEL = 0x7F
)

// put reads one byte from the host.
func (s *Screen) put(b byte) {
	switch {
	case b < 0x20 || b == cDEL:
		s.control(b)

		return
	case b >= 0x80 && b <= 0x9F:
		s.c1(b)

		return
	}

	switch s.p.state {
	case stGround:
		s.printByte(b)
	case stEscape:
		s.escapeByte(b)
	case stEscInter:
		s.escInterByte(b)
	case stCSI:
		s.csiByte(b)
	case stVT52Line:
		s.p.vt52Line = b
		s.p.state = stVT52Col
	case stVT52Col:
		// ESC Y line column: each is the number plus 37 octal, so 40
		// octal (a space) is line or column 1.
		s.p.state = stGround
		s.moved()
		s.cur.row = min(max(int(s.p.vt52Line)-0x20, 0), s.rows-1)
		s.cur.col = min(max(int(b)-0x20, 0), s.width(s.cur.row)-1)
	}
}

// printByte shows a printable byte at the cursor: 0x20 to 0x7E through
// the character set in use, and 0xA0 to 0xFF as the Latin-1 character
// (beyond the VT100, which has only 7-bit sets: DEC's later terminals
// show the multinational set there, which Latin-1 nearly is).
func (s *Screen) printByte(b byte) {
	if b >= 0xA0 {
		s.print(rune(b))

		return
	}

	s.print(translate(s.cur.g[s.cur.shift], b))
}

// control acts on a control character, which the guide says is carried
// out at once even within a sequence; the sequence then goes on. The
// exceptions are ESC, which begins a new sequence, and CAN and SUB, which
// end the sequence, not carried out, and show the error character.
func (s *Screen) control(b byte) {
	switch b {
	case cESC:
		s.p = parser{state: stEscape}
	case cCAN, cSUB:
		s.p = parser{}
		s.print(ErrorCharacter)
	case cBEL:
		s.bells++
	case cBS:
		s.backspace()
	case cHT:
		s.tab()
	case cLF, cVT, cFF:
		s.lineFeed()
	case cCR:
		s.carriageReturn()
	case cSO:
		s.cur.shift = 1
	case cSI:
		s.cur.shift = 0
	}

	// NUL and DEL are ignored; ENQ would send the answerback message,
	// which is empty; XON and XOFF control the terminal's own sending.
	// Every other control character does nothing.
}

// c1 acts on an 8-bit control character (0x80 to 0x9F). A VT100 has
// none; DEC's later terminals take each as ESC and the character 0x40
// less, and so does the model for the ones a host might send: CSI, IND,
// NEL, HTS, and RI. Any other is ignored. Either way a sequence in
// progress is abandoned, as for ESC.
func (s *Screen) c1(b byte) {
	s.p = parser{}

	switch b {
	case 0x9B:
		s.p.state = stCSI
	case 0x84, 0x85, 0x88, 0x8D:
		s.escDispatch(b - 0x40)
	}
}

// escapeByte reads the byte after ESC.
func (s *Screen) escapeByte(b byte) {
	if !s.modes.ANSI {
		s.vt52Dispatch(b)

		return
	}

	switch {
	case b == '[':
		s.p = parser{state: stCSI}
	case b >= 0x20 && b <= 0x2F:
		s.p.inter = append(s.p.inter, b)
		s.p.state = stEscInter
	default:
		s.p.state = stGround
		s.escDispatch(b)
	}
}

// escInterByte reads a byte after ESC and an intermediate.
func (s *Screen) escInterByte(b byte) {
	if b >= 0x20 && b <= 0x2F {
		s.p.inter = append(s.p.inter, b)

		return
	}

	inter := s.p.inter
	s.p = parser{}

	if len(inter) != 1 {
		return // no VT100 sequence has two intermediates
	}

	switch inter[0] {
	case '#':
		s.lineDispatch(b)
	case '(', ')':
		if cs, ok := charsetFor(b); ok {
			s.cur.g[inter[0]-'('] = cs
		}
	}
}

// escDispatch carries out an ANSI-mode escape sequence with no
// intermediate: ESC and its final character.
func (s *Screen) escDispatch(final byte) {
	switch final {
	case '7':
		s.saveCursor()
	case '8':
		s.restoreCursor()
	case 'D':
		s.index()
	case 'E':
		s.index()
		s.cur.col = 0
	case 'M':
		s.reverseIndex()
	case 'H':
		s.tabs[s.cur.col] = true
	case 'c':
		s.reset()
	case '=':
		s.modes.KeypadApplication = true
	case '>':
		s.modes.KeypadApplication = false
	case 'Z':
		s.reply(deviceAttributes)
	}
}

// lineDispatch carries out ESC # and its final: the line sizes, and
// DECALN.
func (s *Screen) lineDispatch(final byte) {
	switch final {
	case '3':
		s.setLineSize(DoubleHeightTop)
	case '4':
		s.setLineSize(DoubleHeightBottom)
	case '5':
		s.setLineSize(SingleWidth)
	case '6':
		s.setLineSize(DoubleWidth)
	case '8':
		s.alignment()
	}
}

// csiByte reads a byte of a control sequence: parameters (digits and
// ";"), a private marker before them, intermediates, and the final
// character, which ends the sequence.
func (s *Screen) csiByte(b byte) {
	p := &s.p

	switch {
	case b >= '0' && b <= '9':
		if !p.started {
			p.params = append(p.params, 0)
			p.started = true
		}

		last := &p.params[len(p.params)-1]
		*last = min(*last*10+int(b-'0'), maxParam)
	case b == ';':
		if !p.started {
			p.params = append(p.params, 0)
		}

		p.started = false
	case b >= 0x3C && b <= 0x3F:
		// "<", "=", ">", "?": a private marker, only as the first byte.
		if len(p.params) == 0 && !p.started && p.private == 0 {
			p.private = b
		} else {
			p.ignore = true
		}
	case b == ':':
		p.ignore = true
	case b >= 0x20 && b <= 0x2F:
		p.ignore = true // no VT100 control sequence has an intermediate
	default:
		// The final character, 0x40 to 0x7E.
		seq := *p
		s.p = parser{}

		if !seq.ignore {
			s.csiDispatch(seq, b)
		}
	}
}

// param is a control sequence's parameter i, or def when it was left out
// or is 0 ("a value of 0 ... the default parameter value is used").
func param(params []int, i, def int) int {
	if i < len(params) && params[i] != 0 {
		return params[i]
	}

	return def
}

// selective is a control sequence's selective parameters: each given, or
// a single 0 when there are none.
func selective(params []int) []int {
	if len(params) == 0 {
		return []int{0}
	}

	return params
}

// deviceAttributes is the answer to DA and DECID: a VT100 with the
// advanced video option.
const deviceAttributes = "\x1b[?1;2c"

// csiDispatch carries out a control sequence.
func (s *Screen) csiDispatch(seq parser, final byte) {
	ps := seq.params

	if seq.private == '?' {
		switch final {
		case 'h', 'l':
			for _, m := range selective(ps) {
				s.setPrivateMode(m, final == 'h')
			}
		}

		return
	}

	if seq.private != 0 {
		return // no VT100 sequence has another marker
	}

	switch final {
	case 'A':
		s.up(param(ps, 0, 1))
	case 'B':
		s.down(param(ps, 0, 1))
	case 'C':
		s.forward(param(ps, 0, 1))
	case 'D':
		s.backward(param(ps, 0, 1))
	case 'H', 'f':
		s.position(param(ps, 0, 1), param(ps, 1, 1))
	case 'J':
		s.eraseInDisplay(param(ps, 0, 0))
	case 'K':
		s.eraseInLine(param(ps, 0, 0))
	case 'm':
		s.selectRendition(ps)
	case 'r':
		s.setMargins(param(ps, 0, 0), param(ps, 1, 0))
	case 'h', 'l':
		for _, m := range selective(ps) {
			if m == 20 {
				s.modes.NewLine = final == 'h'
			}
		}
	case 'g':
		switch param(ps, 0, 0) {
		case 0:
			s.tabs[s.cur.col] = false
		case 3:
			clear(s.tabs)
		}
	case 'c':
		if param(ps, 0, 0) == 0 {
			s.reply(deviceAttributes)
		}
	case 'n':
		s.statusReport(param(ps, 0, 0))
	case 'q':
		s.loadLEDs(ps)
	case 'x':
		s.reportParameters(param(ps, 0, 0))
	case 'y':
		// DECTST, ESC [ 2 ; Ps y: the tests end, or with Ps 0 none is
		// run, and the terminal is reset either way.
		if param(ps, 0, 0) == 2 {
			s.reset()
		}
	}
}

// selectRendition is SGR: each parameter in order, 0 turning every
// rendition off; values other than 0, 1, 4, 5, and 7 are ignored.
func (s *Screen) selectRendition(params []int) {
	for _, v := range selective(params) {
		switch v {
		case 0:
			s.cur.attr = 0
		case 1:
			s.cur.attr |= Bold
		case 4:
			s.cur.attr |= Underline
		case 5:
			s.cur.attr |= Blink
		case 7:
			s.cur.attr |= Reverse
		}
	}
}

// setPrivateMode sets or resets one of DEC's private modes (the guide's
// "DEC Private Modes" table). Other values are ignored.
func (s *Screen) setPrivateMode(mode int, set bool) {
	switch mode {
	case 1:
		s.modes.CursorKeys = set
	case 2:
		// Only the reset matters: in VT52 mode the VT100 reads no ANSI
		// sequence, and ESC < goes back.
		if !set {
			s.modes.ANSI = false
		}
	case 3:
		// 132 or 80 columns: the screen is cleared, the margins are the
		// whole screen, and the cursor goes home.
		s.modes.Columns132 = set
		if set {
			s.setColumns(132)
		} else {
			s.setColumns(80)
		}
	case 4:
		s.modes.SmoothScroll = set
	case 5:
		s.modes.ReverseScreen = set
	case 6:
		s.modes.Origin = set
		s.home()
	case 7:
		s.modes.Autowrap = set
		if !set {
			s.pendingWrap = false
		}
	case 8:
		s.modes.AutoRepeat = set
	case 9:
		s.modes.Interlace = set
	}
}

// statusReport answers DSR: 5 asks for the status (always "ready, no
// malfunctions"), 6 for the cursor position (CPR), counted from the top
// margin in origin mode.
func (s *Screen) statusReport(ps int) {
	switch ps {
	case 5:
		s.reply("\x1b[0n")
	case 6:
		line := s.cur.row + 1
		if s.modes.Origin {
			line -= s.top
		}

		s.reply(fmt.Sprintf("\x1b[%d;%dR", line, s.cur.col+1))
	}
}

// loadLEDs is DECLL: each parameter in order, 0 clearing L1 to L4, 1 to
// 4 lighting one.
func (s *Screen) loadLEDs(params []int) {
	for _, v := range selective(params) {
		switch {
		case v == 0:
			s.leds = [4]bool{}
		case v >= 1 && v <= 4:
			s.leds[v-1] = true
		}
	}
}

// reportParameters answers DECREQTPARM (ESC [ sol x) with DECREPTPARM:
// a report (2, or 3 when the terminal is to report only on request), no
// parity (1), 8 bits (1), 9600 baud each way (112), the bit rate
// multiplier 16 (1), and no STP switches (0).
func (s *Screen) reportParameters(sol int) {
	switch sol {
	case 0:
		s.reply("\x1b[2;1;1;112;112;1;0x")
	case 1:
		s.reply("\x1b[3;1;1;112;112;1;0x")
	}
}

// vt52Dispatch carries out a VT52-mode escape sequence (the guide's
// "Valid VT52 Mode Control Sequences"): ESC and one character, or ESC Y
// and two more.
func (s *Screen) vt52Dispatch(final byte) {
	s.p.state = stGround

	switch final {
	case 'A':
		s.up(1)
	case 'B':
		s.down(1)
	case 'C':
		s.forward(1)
	case 'D':
		s.backward(1)
	case 'F':
		s.cur.g[s.cur.shift] = SpecialGraphics
	case 'G':
		s.cur.g[s.cur.shift] = ASCII
	case 'H':
		s.moved()
		s.cur.row, s.cur.col = 0, 0
	case 'I':
		s.reverseIndex()
	case 'J':
		s.eraseInDisplay(0)
	case 'K':
		s.eraseInLine(0)
	case 'Y':
		s.p.state = stVT52Line
	case 'Z':
		s.reply("\x1b/Z")
	case '=':
		s.modes.KeypadApplication = true
	case '>':
		s.modes.KeypadApplication = false
	case '<':
		s.modes.ANSI = true
	}
}
