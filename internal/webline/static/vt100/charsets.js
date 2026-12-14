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
  "◆", // 140 diamond
  "▒", // 141 checkerboard (the error indicator)
  "␉", // 142 horizontal tab
  "␌", // 143 form feed
  "␍", // 144 carriage return
  "␊", // 145 line feed
  "°", // 146 degree symbol
  "±", // 147 plus/minus
  "␤", // 150 new line
  "␋", // 151 vertical tab
  "┘", // 152 lower-right corner
  "┐", // 153 upper-right corner
  "┌", // 154 upper-left corner
  "└", // 155 lower-left corner
  "┼", // 156 crossing lines
  "⎺", // 157 horizontal line, scan 1
  "⎻", // 160 horizontal line, scan 3
  "─", // 161 horizontal line, scan 5
  "⎼", // 162 horizontal line, scan 7
  "⎽", // 163 horizontal line, scan 9
  "├", // 164 left "T"
  "┤", // 165 right "T"
  "┴", // 166 bottom "T"
  "┬", // 167 top "T"
  "│", // 170 vertical bar
  "≤", // 171 less than or equal to
  "≥", // 172 greater than or equal to
  "π", // 173 pi
  "≠", // 174 not equal to
  "£", // 175 UK pound sign
  "·", // 176 centered dot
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
    return "£";
  }
  if (cs === Charset.SPECIAL_GRAPHICS && b >= 0x5f && b <= 0x7e) {
    return SPECIAL_GRAPHICS[b - 0x5f];
  }
  return String.fromCharCode(b);
}
