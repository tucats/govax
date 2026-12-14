// @ts-check
//
// terminal.js: the VT100 as a whole, less its keyboard's keys and the
// page that draws it.
//
// A Terminal joins a Parser (parser.js), which sorts the host's bytes
// into characters, controls, and sequences, to a Screen (screen.js),
// which keeps the grid and the cursor. Between them is the dispatch: the
// methods here are the parser's handler, and each decides what a
// sequence means and calls the screen's operation for it. The rest of
// the terminal's state is here too: the bells rung, and the answers to
// the host's questions, kept until the page sends them.
//
// To add a sequence: a case in esc, csi, or vt52 below calling a screen
// method that carries it out (adding the method if need be), a node test
// in jstest/ with a screen worked out by hand from the guide, and the
// same in internal/vtscreen (parse.go and screen.go), so that the
// cross-check still finds the two the same.

import { Parser } from "./parser.js";
import { Screen } from "./screen.js";

// The control characters the terminal acts on (the guide's table 3-10).
const BEL = 0x07;
const BS = 0x08;
const HT = 0x09;
const LF = 0x0a;
const VT = 0x0b;
const FF = 0x0c;
const CR = 0x0d;
const CAN = 0x18;
const SUB = 0x1a;

/**
 * What CAN and SUB display: the special graphics set's checkerboard,
 * "the error character" of table 3-10.
 */
export const ERROR_CHARACTER = "▒";

/**
 * A parameter of a control sequence: params[i], or def when it was left
 * out or is 0 (the guide: "a value of 0 ... the default parameter value
 * is used").
 *
 * @param {number[]} params
 * @param {number} i
 * @param {number} def
 */
function param(params, i, def) {
  return i < params.length && params[i] !== 0 ? params[i] : def;
}

/** A VT100: give it the host's bytes with write, and read its screen. */
export class Terminal {
  /**
   * @param {number} columns
   * @param {number} rows
   */
  constructor(columns, rows) {
    /** the screen, which the page draws and the tests read */
    this.screen = new Screen(columns, rows);
    /** @private */
    this.parser = new Parser(this);
    /** BEL characters received */
    this.bells = 0;
    /** @type {number[]} answers to the host not yet collected (takeReplies) */
    this.replies = [];
  }

  /**
   * Takes bytes the host sent: a Uint8Array (a WebSocket's binary
   * message), an array of byte values, or, for tests, a string whose
   * characters are all below U+0100, each one byte.
   *
   * @param {ArrayLike<number> | string} data
   */
  write(data) {
    if (typeof data === "string") {
      for (let i = 0; i < data.length; i++) {
        this.parser.put(data.charCodeAt(i) & 0xff);
      }
      return;
    }
    this.parser.write(data);
  }

  /**
   * The answers the terminal has made to the host's questions since the
   * last call, as bytes for the page to send; they are then forgotten.
   *
   * @returns {number[]}
   */
  takeReplies() {
    const r = this.replies;
    this.replies = [];
    return r;
  }

  /**
   * Keeps an answer for takeReplies.
   *
   * @param {string} text
   */
  reply(text) {
    for (let i = 0; i < text.length; i++) {
      this.replies.push(text.charCodeAt(i));
    }
  }

  // --- The parser's handler ---

  /**
   * A printable byte: shown at the cursor.
   *
   * @param {number} b
   */
  print(b) {
    this.screen.print(String.fromCharCode(b));
  }

  /**
   * A control character (table 3-10). NUL and DEL are ignored; so are
   * the unused ones.
   *
   * @param {number} b
   */
  control(b) {
    const s = this.screen;
    switch (b) {
      case CAN:
      case SUB:
        s.print(ERROR_CHARACTER);
        break;
      case BEL:
        this.bells++;
        break;
      case BS:
        s.backspace();
        break;
      case HT:
        s.tab();
        break;
      case LF:
      case VT:
      case FF:
        s.lineFeed();
        break;
      case CR:
        s.carriageReturn();
        break;
    }
  }

  /**
   * An ANSI-mode escape sequence: ESC, its intermediates, and its final.
   *
   * @param {string} inter
   * @param {number} final
   */
  esc(inter, final) {
    if (inter !== "") {
      return;
    }
    const s = this.screen;
    switch (String.fromCharCode(final)) {
      case "D": // IND
        s.index();
        break;
      case "E": // NEL
        s.nextLine();
        break;
      case "M": // RI
        s.reverseIndex();
        break;
    }
  }

  /**
   * A control sequence: ESC [, a private marker, parameters, and its
   * final.
   *
   * @param {string} marker
   * @param {number[]} ps
   * @param {number} final
   */
  csi(marker, ps, final) {
    if (marker !== "") {
      return; // no VT100 sequence has another marker
    }
    const s = this.screen;
    switch (String.fromCharCode(final)) {
      case "A": // CUU
        s.up(param(ps, 0, 1));
        break;
      case "B": // CUD
        s.down(param(ps, 0, 1));
        break;
      case "C": // CUF
        s.forward(param(ps, 0, 1));
        break;
      case "D": // CUB
        s.backward(param(ps, 0, 1));
        break;
      case "H": // CUP
      case "f": // HVP
        s.position(param(ps, 0, 1), param(ps, 1, 1));
        break;
      case "J": // ED
        s.eraseInDisplay(param(ps, 0, 0));
        break;
      case "K": // EL
        s.eraseInLine(param(ps, 0, 0));
        break;
      case "r": // DECSTBM
        s.setMargins(param(ps, 0, 0), param(ps, 1, 0));
        break;
    }
  }

  /**
   * A VT52-mode escape sequence other than ESC Y.
   *
   * @param {number} final
   */
  vt52(final) {
    void final; // carried out in a later subtask
  }

  /**
   * VT52's ESC Y: the cursor to a line and column.
   *
   * @param {number} line
   * @param {number} column
   */
  vt52Position(line, column) {
    this.screen.directAddress(line, column);
  }

  /** @returns {boolean} whether the terminal is in VT52 mode */
  vt52Mode() {
    return !this.screen.modes.ansi;
  }
}
