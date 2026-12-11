package vtscreen

// Charset is one of the character sets SCS can designate as G0 or G1
// (the VT100 User Guide, chapter 3, "SCS - Select Character Set").
type Charset uint8

const (
	// ASCII is the United States set (ESC ( B), the power-up set.
	ASCII Charset = iota

	// UK is the United Kingdom set (ESC ( A): ASCII with the pound sign in
	// place of "#".
	UK

	// SpecialGraphics is the special graphics and line drawing set (ESC (
	// 0): codes 137 to 176 octal replaced as table 3-9 gives them.
	SpecialGraphics
)

// charsetFor is the set an SCS final character designates. The alternate
// character ROM sets (1 and 2) need a ROM a VT100 seldom had: they are
// taken as the standard set and the special graphics set, which is what
// such a ROM's sets are alternatives to. Any other final designates
// nothing (ok false).
func charsetFor(final byte) (cs Charset, ok bool) {
	switch final {
	case 'A':
		return UK, true
	case 'B', '1':
		return ASCII, true
	case '0', '2':
		return SpecialGraphics, true
	}

	return ASCII, false
}

// specialGraphics is table 3-9: the character shown for each code from
// 137 octal ("_") to 176 octal ("~") with the special graphics set, as
// the nearest Unicode character, so that a screen's text can be read and
// compared as a string.
var specialGraphics = [32]rune{
	' ',      // 137 blank
	'◆', // 140 diamond
	'▒', // 141 checkerboard (the error indicator)
	'␉', // 142 horizontal tab
	'␌', // 143 form feed
	'␍', // 144 carriage return
	'␊', // 145 line feed
	'°', // 146 degree symbol
	'±', // 147 plus/minus
	'␤', // 150 new line
	'␋', // 151 vertical tab
	'┘', // 152 lower-right corner
	'┐', // 153 upper-right corner
	'┌', // 154 upper-left corner
	'└', // 155 lower-left corner
	'┼', // 156 crossing lines
	'⎺', // 157 horizontal line, scan 1
	'⎻', // 160 horizontal line, scan 3
	'─', // 161 horizontal line, scan 5
	'⎼', // 162 horizontal line, scan 7
	'⎽', // 163 horizontal line, scan 9
	'├', // 164 left "T"
	'┤', // 165 right "T"
	'┴', // 166 bottom "T"
	'┬', // 167 top "T"
	'│', // 170 vertical bar
	'≤', // 171 less than or equal to
	'≥', // 172 greater than or equal to
	'π', // 173 pi
	'≠', // 174 not equal to
	'£', // 175 UK pound sign
	'·', // 176 centered dot
}

// ErrorCharacter is what CAN and SUB display: the special graphics set's
// checkerboard, "the error character" of table 3-10.
const ErrorCharacter = '▒'

// translate is the character shown for a printable code (0x20 to 0x7E)
// in character set cs.
func translate(cs Charset, b byte) rune {
	switch {
	case cs == UK && b == '#':
		return '£'
	case cs == SpecialGraphics && b >= 0x5F && b <= 0x7E:
		return specialGraphics[b-0x5F]
	}

	return rune(b)
}
