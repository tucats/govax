package ttline

// The control keys the editor knows, by the byte the terminal sends.
// "Ctrl/X" is the key X held down with Ctrl: the letter's code less 64.
const (
	keyCtrlA  = 0x01 // insert or overstrike
	keyCtrlB  = 0x02 // recall the previous line
	keyCtrlC  = 0x03 // interrupt (the caller's; F6 maps to it)
	keyCtrlD  = 0x04 // cursor left
	keyCtrlE  = 0x05 // cursor to the end
	keyCtrlF  = 0x06 // cursor right
	keyCtrlH  = 0x08 // cursor to the start (Backspace on a VT keyboard)
	keyTab    = 0x09 // Ctrl/I
	keyCtrlJ  = 0x0A // erase a word (line feed)
	keyCR     = 0x0D // Return
	keyCtrlR  = 0x12 // show the line again
	keyCtrlU  = 0x15 // erase to the start
	keyCtrlV  = 0x16 // quote the next key
	keyCtrlX  = 0x18 // purge: as Ctrl/U here
	keyCtrlZ  = 0x1A // end of input
	keyEscape = 0x1B // starts an escape sequence
	keyDEL    = 0x7F // erase a character (the key marked <X])
	keySS3    = 0x8F // 8-bit form of ESC O
	keyCSI    = 0x9B // 8-bit form of ESC [
)

// editingKeys are the control keys that edit while line editing is on:
// they act before the terminator set is looked at (the I/O User's
// Reference Manual, 5.3.1.2: "Certain control keys will not act as
// terminators unless IO$M_NOFILTR is specified").
var editingKeys = map[byte]bool{
	keyCtrlA: true, keyCtrlB: true, keyCtrlD: true, keyCtrlE: true,
	keyCtrlF: true, keyCtrlH: true, keyCtrlJ: true, keyCtrlR: true,
	keyCtrlU: true, keyCtrlV: true, keyCtrlX: true, keyDEL: true,
}

// isControl reports whether b is a control character: 0-31, DEL, or one
// of the 8-bit controls, 128-159.
func isControl(b byte) bool { return b < 0x20 || b == keyDEL || (b >= 0x80 && b <= 0x9F) }

// isWordTerminator reports whether b ends a word for Ctrl/J: "all control
// characters, space, comma, dash, period, and ! " # $ & ' ( ) + @ [ \ ] ^
// { | } ~ / : ; = ?" (the I/O User's Reference Manual, table 5.1).
func isWordTerminator(b byte) bool {
	if isControl(b) {
		return true
	}

	switch b {
	case ' ', ',', '-', '.', '!', '"', '#', '$', '&', '\'', '(', ')', '+', '@',
		'[', '\\', ']', '^', '{', '|', '}', '~', '/', ':', ';', '=', '?':
		return true
	}

	return false
}

// Set is a read's terminator set: a 256-bit mask, bit n for character n,
// as the $QIO read's p4 describes it.
type Set [8]uint32

// Has reports whether b is in the set.
func (s *Set) Has(b byte) bool { return s[b/32]&(1<<(b%32)) != 0 }

// Add puts b in the set.
func (s *Set) Add(b byte) { s[b/32] |= 1 << (b % 32) }

// DefaultSet is the terminator set of a read that names none (p4 of 0):
// every control character 0-31 but backspace, tab, line feed, vertical
// tab, and form feed; DEL; the 8-bit controls 128-159; and 255 (the I/O
// User's Reference Manual, 5.3.1.2).
func DefaultSet() Set {
	var s Set

	for b := 0; b < 0x20; b++ {
		switch b {
		case 0x08, 0x09, 0x0A, 0x0B, 0x0C:
		default:
			s.Add(byte(b))
		}
	}

	s.Add(keyDEL)

	for b := 0x80; b <= 0x9F; b++ {
		s.Add(byte(b))
	}

	s.Add(0xFF)

	return s
}

// The escape sequences that are editing keys, by what follows the
// sequence's introducer (ESC [ or CSI, ESC O or SS3). A VT100 sends the
// arrows as ESC [ A (or ESC O A in its "application cursor keys" mode); a
// VT220 and xterm send their function keys as ESC [ n ~.
const (
	seqUp    = "A"
	seqDown  = "B"
	seqRight = "C"
	seqLeft  = "D"
	seqF6    = "17~" // Ctrl/C
	seqF10   = "21~" // Ctrl/Z
	seqF12   = "24~" // Ctrl/H
	seqF13   = "25~" // Ctrl/J
	seqF14   = "26~" // Ctrl/A
)

// escState is where a scanner is in an escape sequence.
type escState int

const (
	escNone    escState = iota
	escStarted          // ESC seen
	escCSI              // ESC [ or CSI: parameters, then intermediates, then a final
	escCSIInt           // CSI's intermediates have begun: no more parameters
	escSS3              // ESC O or SS3: intermediates, then a final 0x40-0x7E
	escGeneric          // ESC then intermediates: then a final 0x30-0x7E
)

// escResult is what a byte does to an escape sequence.
type escResult int

const (
	escMore     escResult = iota // the sequence goes on
	escComplete                  // the byte ended a valid sequence
	escBad                       // the byte can't be in the sequence
)

// scanner checks an escape sequence's syntax a byte at a time, by the
// forms the I/O User's Reference Manual (5.1.1.4) gives:
//
//	ESC <int>...<int> <fin>                 int 0x20-0x2F, fin 0x30-0x7E
//	ESC ; <int>...<int> <fin>
//	ESC [ <par>...<par> <int>...<int> <fin> par 0x30-0x3F, fin 0x40-0x7E
//	ESC O <int>...<int> <fin>               fin 0x40-0x7E
//
// with CSI (0x9B) for ESC [ and SS3 (0x8F) for ESC O on an 8-bit
// terminal.
type scanner struct {
	state escState
	seq   []byte
}

// active reports whether a sequence has begun.
func (s *scanner) active() bool { return s.state != escNone }

// start begins a sequence with its introducer, ESC, CSI, or SS3.
func (s *scanner) start(b byte) {
	s.seq = append(s.seq[:0], b)

	switch b {
	case keyCSI:
		s.state = escCSI
	case keySS3:
		s.state = escSS3
	default:
		s.state = escStarted
	}
}

// add takes the sequence's next byte.
func (s *scanner) add(b byte) escResult {
	s.seq = append(s.seq, b)

	switch s.state {
	case escStarted:
		switch {
		case b == '[':
			s.state = escCSI
		case b == 'O':
			s.state = escSS3
		case b == ';' || (b >= 0x20 && b <= 0x2F):
			// ESC ; is an introducer, as ESC [ is, not a final.
			s.state = escGeneric
		case b >= 0x30 && b <= 0x7E:
			return escComplete
		default:
			return escBad
		}

	case escCSI:
		switch {
		case b >= 0x30 && b <= 0x3F:
		case b >= 0x20 && b <= 0x2F:
			s.state = escCSIInt
		case b >= 0x40 && b <= 0x7E:
			return escComplete
		default:
			return escBad
		}

	case escCSIInt, escSS3:
		switch {
		case b >= 0x20 && b <= 0x2F:
		case b >= 0x40 && b <= 0x7E:
			return escComplete
		default:
			return escBad
		}

	case escGeneric:
		switch {
		case b >= 0x20 && b <= 0x2F:
		case b >= 0x30 && b <= 0x7E:
			return escComplete
		default:
			return escBad
		}
	}

	return escMore
}

// reset forgets the sequence.
func (s *scanner) reset() { s.state = escNone }

// body is what follows a complete sequence's introducer (ESC [, CSI,
// ESC O, or SS3), and whether it had one of those introducers: "A" for
// ESC [ A.
func body(seq []byte) (string, bool) {
	switch {
	case len(seq) >= 2 && seq[0] == keyEscape && (seq[1] == '[' || seq[1] == 'O'):
		return string(seq[2:]), true
	case len(seq) >= 1 && (seq[0] == keyCSI || seq[0] == keySS3):
		return string(seq[1:]), true
	}

	return "", false
}
