// @ts-check
//
// charsets.js: the VT100's character sets.
//
// A VT100 holds two character sets at a time, G0 and G1; SCS (ESC ( x
// for G0, ESC ) x for G1) says which set each is, and SI and SO choose
// which of the two the printable characters are shown in (the guide's
// "SCS - Select Character Set" and table 3-9). The sets differ only in a
// few codes: the United Kingdom set shows a pound sign for "#", and the
// special graphics set shows line-drawing pieces and symbols for the
// codes 137 to 176 octal ("_" to "~"). Each is mapped here to the
// nearest Unicode character, so the screen holds text a page can show
// and a test can compare as a string.

/**
 * The sets SCS can designate.
 *
 * @enum {number}
 */
export const Charset = Object.freeze({
  ASCII: 0, // the United States set (ESC ( B), the power-up set
  UK: 1, // the United Kingdom set (ESC ( A)
  SPECIAL_GRAPHICS: 2, // the special graphics and line drawing set (ESC ( 0)
});

/**
 * The set an SCS final character designates, or null for a final that
 * designates none. The alternate character ROM sets (1 and 2) need a ROM
 * a VT100 seldom had: they are taken as the standard set and the special
 * graphics set, which such a ROM's sets are alternatives to.
 *
 * @param {number} final
 * @returns {Charset | null}
 */
export function charsetFor(final) {
  switch (String.fromCharCode(final)) {
    case "A":
      return Charset.UK;
    case "B":
    case "1":
      return Charset.ASCII;
    case "0":
    case "2":
      return Charset.SPECIAL_GRAPHICS;
  }
  return null;
}

/**
 * Table 3-9: the character shown for each code from 137 octal to 176
 * octal with the special graphics set. Written as "\u" escapes, with
 * each one's name, so the file is plain ASCII.
 */
const SPECIAL_GRAPHICS = [
  " ", // 137 blank
  "\u25c6", // 140 diamond
  "\u2592", // 141 checkerboard (the error indicator)
  "\u2409", // 142 horizontal tab
  "\u240c", // 143 form feed
  "\u240d", // 144 carriage return
  "\u240a", // 145 line feed
  "\u00b0", // 146 degree symbol
  "\u00b1", // 147 plus/minus
  "\u2424", // 150 new line
  "\u240b", // 151 vertical tab
  "\u2518", // 152 lower-right corner
  "\u2510", // 153 upper-right corner
  "\u250c", // 154 upper-left corner
  "\u2514", // 155 lower-left corner
  "\u253c", // 156 crossing lines
  "\u23ba", // 157 horizontal line, scan 1
  "\u23bb", // 160 horizontal line, scan 3
  "\u2500", // 161 horizontal line, scan 5
  "\u23bc", // 162 horizontal line, scan 7
  "\u23bd", // 163 horizontal line, scan 9
  "\u251c", // 164 left "T"
  "\u2524", // 165 right "T"
  "\u2534", // 166 bottom "T"
  "\u252c", // 167 top "T"
  "\u2502", // 170 vertical bar
  "\u2264", // 171 less than or equal to
  "\u2265", // 172 greater than or equal to
  "\u03c0", // 173 pi
  "\u2260", // 174 not equal to
  "\u00a3", // 175 UK pound sign
  "\u00b7", // 176 centered dot
];

/**
 * The character shown for a printable code in a set: 0x20 to 0x7E
 * through the set; 0xA0 to 0xFF as the Latin-1 character, whatever the
 * set (beyond the VT100, which has only 7-bit sets: DEC's later
 * terminals show their multinational set there, which Latin-1 nearly
 * is).
 *
 * @param {Charset} cs
 * @param {number} b
 * @returns {string}
 */
export function translate(cs, b) {
  if (cs === Charset.UK && b === 0x23) {
    return "\u00a3";
  }
  if (cs === Charset.SPECIAL_GRAPHICS && b >= 0x5f && b <= 0x7e) {
    return SPECIAL_GRAPHICS[b - 0x5f];
  }
  return String.fromCharCode(b);
}
