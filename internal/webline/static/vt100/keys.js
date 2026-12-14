// @ts-check
//
// keys.js: the bytes a VT100 sends for each key.
//
// The page (keyboard.js, in a later phase) turns a browser's key event
// into a key's name (RETURN, UP, PF1, KP7, CTRL/Z, ...), and keyCode
// here turns the name into the bytes a VT100 sends when that key is
// pressed. The names are govax's terminal scripts' (SCRIPTING.md's list),
// and the table is internal/vtscreen's KeyCode's, so a script's KEY and a
// key pressed in the browser send the same.
//
// Most keys always send the same bytes. Three groups don't: the cursor
// (arrow) keys and the auxiliary keypad send different codes in the
// modes the host has set (DECANM, DECCKM, DECKPAM/DECKPNM), and RETURN
// sends CR LF instead of CR in new line mode (LNM). That is why keyCode
// takes the modes: a Terminal's key method gives it the screen's.
//
// The codes come from the VT100 User Guide's chapter 3: table 3-4 (the
// function keys), table 3-5 (CTRL with a key), table 3-6 (the cursor
// keys), and tables 3-7 and 3-8 (the auxiliary keypad in VT52 and ANSI
// mode). The LK201 keyboard's editing and function keys (FIND, DO, F6
// to F20, ...), which a VT100 doesn't have, send the codes a VT220 sends
// in its VT100 mode, ESC [ n ~, because EDT gives them meanings.

/** @typedef {import("./screen.js").Modes} Modes */

/** A name that isn't a key keyCode knows. */
export class KeyError extends Error {
  /** @param {string} name */
  constructor(name) {
    super(`${JSON.stringify(name)} is not a key name`);
    this.name = "KeyError";
    /** the name asked for */
    this.keyName = name;
  }
}

/**
 * How a key's code is worked out from the modes.
 *
 * @enum {number}
 */
const Kind = Object.freeze({
  FIXED: 0, // always the same bytes
  RETURN: 1, // CR, or CR LF in new line mode
  CURSOR: 2, // an arrow key: table 3-6
  KEYPAD: 3, // a keypad key other than PF1-PF4: tables 3-7 and 3-8
  PF: 4, // PF1-PF4: ESC P in VT52 mode, ESC O P in ANSI mode
});

/**
 * One key. For FIXED, text is the code. For CURSOR and PF, final is the
 * letter after ESC, ESC [, or ESC O. For KEYPAD, text is the
 * numeric-mode code and final the application-mode letter.
 *
 * @typedef {object} KeyDef
 * @property {Kind} kind
 * @property {string} [text]
 * @property {string} [final]
 */

/** @type {Map<string, KeyDef>} every key name but CTRL/x, upper case */
const KEYS = new Map([
  // Table 3-4, the function keys.
  ["RETURN", { kind: Kind.RETURN }],
  ["LINEFEED", { kind: Kind.FIXED, text: "\n" }],
  ["BACKSPACE", { kind: Kind.FIXED, text: "\b" }],
  ["TAB", { kind: Kind.FIXED, text: "\t" }],
  ["SPACE", { kind: Kind.FIXED, text: " " }],
  ["ESCAPE", { kind: Kind.FIXED, text: "\x1b" }],
  ["DELETE", { kind: Kind.FIXED, text: "\x7f" }],

  // Table 3-6, the cursor keys.
  ["UP", { kind: Kind.CURSOR, final: "A" }],
  ["DOWN", { kind: Kind.CURSOR, final: "B" }],
  ["RIGHT", { kind: Kind.CURSOR, final: "C" }],
  ["LEFT", { kind: Kind.CURSOR, final: "D" }],

  // Tables 3-7 and 3-8, the auxiliary keypad.
  ["PF1", { kind: Kind.PF, final: "P" }],
  ["PF2", { kind: Kind.PF, final: "Q" }],
  ["PF3", { kind: Kind.PF, final: "R" }],
  ["PF4", { kind: Kind.PF, final: "S" }],
  ["KP0", { kind: Kind.KEYPAD, text: "0", final: "p" }],
  ["KP1", { kind: Kind.KEYPAD, text: "1", final: "q" }],
  ["KP2", { kind: Kind.KEYPAD, text: "2", final: "r" }],
  ["KP3", { kind: Kind.KEYPAD, text: "3", final: "s" }],
  ["KP4", { kind: Kind.KEYPAD, text: "4", final: "t" }],
  ["KP5", { kind: Kind.KEYPAD, text: "5", final: "u" }],
  ["KP6", { kind: Kind.KEYPAD, text: "6", final: "v" }],
  ["KP7", { kind: Kind.KEYPAD, text: "7", final: "w" }],
  ["KP8", { kind: Kind.KEYPAD, text: "8", final: "x" }],
  ["KP9", { kind: Kind.KEYPAD, text: "9", final: "y" }],
  ["KPMINUS", { kind: Kind.KEYPAD, text: "-", final: "m" }],
  ["KPCOMMA", { kind: Kind.KEYPAD, text: ",", final: "l" }],
  ["KPPERIOD", { kind: Kind.KEYPAD, text: ".", final: "n" }],
  // ENTER's numeric code is "the same as RETURN", which code works out
  // when text is empty.
  ["ENTER", { kind: Kind.KEYPAD, text: "", final: "M" }],

  // The LK201's keys, as a VT220 sends them: ESC [ n ~.
  ["FIND", { kind: Kind.FIXED, text: "\x1b[1~" }],
  ["INSERT", { kind: Kind.FIXED, text: "\x1b[2~" }],
  ["REMOVE", { kind: Kind.FIXED, text: "\x1b[3~" }],
  ["SELECT", { kind: Kind.FIXED, text: "\x1b[4~" }],
  ["PREV", { kind: Kind.FIXED, text: "\x1b[5~" }],
  ["NEXT", { kind: Kind.FIXED, text: "\x1b[6~" }],
  ["F6", { kind: Kind.FIXED, text: "\x1b[17~" }],
  ["F7", { kind: Kind.FIXED, text: "\x1b[18~" }],
  ["F8", { kind: Kind.FIXED, text: "\x1b[19~" }],
  ["F9", { kind: Kind.FIXED, text: "\x1b[20~" }],
  ["F10", { kind: Kind.FIXED, text: "\x1b[21~" }],
  ["F11", { kind: Kind.FIXED, text: "\x1b[23~" }],
  ["F12", { kind: Kind.FIXED, text: "\x1b[24~" }],
  ["F13", { kind: Kind.FIXED, text: "\x1b[25~" }],
  ["F14", { kind: Kind.FIXED, text: "\x1b[26~" }],
  ["HELP", { kind: Kind.FIXED, text: "\x1b[28~" }], // F15
  ["DO", { kind: Kind.FIXED, text: "\x1b[29~" }], // F16
  ["F17", { kind: Kind.FIXED, text: "\x1b[31~" }],
  ["F18", { kind: Kind.FIXED, text: "\x1b[32~" }],
  ["F19", { kind: Kind.FIXED, text: "\x1b[33~" }],
  ["F20", { kind: Kind.FIXED, text: "\x1b[34~" }],
]);

/**
 * The keys other than letters that table 3-5 lets CTRL turn into a
 * control code, with the code each sends. A VT100's keyboard sends RS
 * with "~" and US with "?"; "^" and "_", which later keyboards use and
 * which ASCII's own table pairs with those codes, are accepted too.
 *
 * @type {Map<string, number>}
 */
const CTRL_KEYS = new Map([
  ["SPACE", 0x00],
  ["@", 0x00],
  ["[", 0x1b],
  ["\\", 0x1c],
  ["]", 0x1d],
  ["~", 0x1e],
  ["^", 0x1e],
  ["?", 0x1f],
  ["_", 0x1f],
]);

/**
 * The bytes a VT100 sends for the named key when its modes are m, as a
 * string of characters below U+0100 (each one byte). Names are
 * case-blind. BREAK gives null: it sends no character, but holds the
 * line in its zero state for a moment, which a caller gives as a line
 * condition if its line has one. A name that isn't a key throws a
 * KeyError.
 *
 * @param {string} name
 * @param {Modes} m
 * @returns {string | null}
 */
export function keyCode(name, m) {
  const upper = name.toUpperCase();

  if (upper === "BREAK") {
    return null;
  }

  if (upper.startsWith("CTRL/")) {
    const c = ctrlCode(upper.slice(5));
    if (c === null) {
      throw new KeyError(name);
    }
    return String.fromCharCode(c);
  }

  const k = KEYS.get(upper);
  if (k === undefined) {
    throw new KeyError(name);
  }
  return code(k, m);
}

/**
 * Whether name is a key keyCode knows, BREAK included.
 *
 * @param {string} name
 */
export function isKey(name) {
  const upper = name.toUpperCase();
  if (upper === "BREAK" || KEYS.has(upper)) {
    return true;
  }
  return upper.startsWith("CTRL/") && ctrlCode(upper.slice(5)) !== null;
}

/**
 * Every key name, sorted (by character code, as Go sorts strings), with
 * CTRL/A to CTRL/Z and the other CTRL keys among them.
 *
 * @returns {string[]}
 */
export function keyNames() {
  const names = ["BREAK", ...KEYS.keys()];
  for (let c = 0x41; c <= 0x5a; c++) {
    names.push("CTRL/" + String.fromCharCode(c));
  }
  for (const k of CTRL_KEYS.keys()) {
    names.push("CTRL/" + k);
  }
  // The default sort compares UTF-16 code units, which for these ASCII
  // names is byte order.
  return names.sort();
}

/**
 * Table 3-5: the code CTRL with the named key sends, or null. A letter
 * gives its position in the alphabet (CTRL/A is 1, SOH), whether or not
 * SHIFT is down, so a lowercase letter, which the caller has already
 * raised, is the same key.
 *
 * @param {string} key
 * @returns {number | null}
 */
function ctrlCode(key) {
  if (key.length === 1 && key >= "A" && key <= "Z") {
    return key.charCodeAt(0) - 0x40;
  }
  const c = CTRL_KEYS.get(key);
  return c === undefined ? null : c;
}

/**
 * A key's bytes in the modes m.
 *
 * @param {KeyDef} k
 * @param {Modes} m
 * @returns {string}
 */
function code(k, m) {
  switch (k.kind) {
    case Kind.RETURN:
      return returnCode(m);

    case Kind.CURSOR:
      // Table 3-6. The guide's DECCKM entry says cursor key mode is
      // "only effective when the terminal is in keypad application mode"
      // and in ANSI mode, so DECCKM alone doesn't give the application
      // codes (an unconfirmed reading, vtscreen's too).
      if (!m.ansi) {
        return "\x1b" + k.final;
      }
      if (m.cursorKeys && m.keypadApplication) {
        return "\x1bO" + k.final;
      }
      return "\x1b[" + k.final;

    case Kind.PF:
      // Tables 3-7 and 3-8: PF1 to PF4 send the same code in either
      // keypad mode.
      return (m.ansi ? "\x1bO" : "\x1b") + k.final;

    case Kind.KEYPAD:
      if (!m.keypadApplication) {
        return k.text === "" ? returnCode(m) : /** @type {string} */ (k.text); // ENTER: "same as RETURN key"
      }
      return (m.ansi ? "\x1bO" : "\x1b?") + k.final;
  }
  return /** @type {string} */ (k.text);
}

/**
 * What RETURN sends: CR, or CR LF in new line mode (table 3-4's note, and
 * LNM).
 *
 * @param {Modes} m
 */
function returnCode(m) {
  return m.newLine ? "\r\n" : "\r";
}
