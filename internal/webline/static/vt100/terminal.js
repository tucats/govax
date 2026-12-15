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
// cross-check still finds the two the same. internal/webline/jstest's
// README.md says how the core is built and tested.

import { Charset, charsetFor, translate } from "./charsets.js";
import { Parser } from "./parser.js";
import { keyCode } from "./keys.js";
import {
  DEVICE_ATTRIBUTES,
  STATUS_READY,
  VT52_IDENTIFY,
  cursorPositionReport,
  terminalParameters,
} from "./reports.js";
import { Attr, LineSize, Screen, powerUpModes } from "./screen.js";

// The control characters the terminal acts on (the guide's table 3-10).
const ENQ = 0x05;
const BEL = 0x07;
const BS = 0x08;
const HT = 0x09;
const LF = 0x0a;
const VT = 0x0b;
const FF = 0x0c;
const CR = 0x0d;
const SO = 0x0e;
const SI = 0x0f;
const CAN = 0x18;
const SUB = 0x1a;

/**
 * What CAN and SUB display: the special graphics set's checkerboard,
 * "the error character" of table 3-10.
 */
export const ERROR_CHARACTER = "\u2592";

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

/**
 * A control sequence's selective parameters: each one given, or a single
 * 0 when there are none.
 *
 * @param {number[]} params
 */
function selective(params) {
  return params.length === 0 ? [0] : params;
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
    /** the programmable LEDs L1 to L4, as DECLL has set them */
    this.leds = [false, false, false, false];
    /**
     * The answerback message ENQ sends: a VT100's is typed in SET-UP; the
     * page's settings give this one. Empty, the default, sends nothing.
     */
    this.answerback = "";
  }

  /**
   * The bytes the named key sends with the terminal's modes as they are
   * now (keys.js's keyCode): a string of characters below U+0100, or null
   * for BREAK. Throws a KeyError for a name that isn't a key.
   *
   * @param {string} name
   * @returns {string | null}
   */
  key(name) {
    return keyCode(name, this.screen.modes);
  }

  /**
   * Resizes the screen (the window's size changed): see Screen.resize.
   *
   * @param {number} columns
   * @param {number} rows
   */
  resize(columns, rows) {
    this.screen.resize(columns, rows);
  }

  /** RIS and DECTST: the terminal back in its power-up state. */
  reset() {
    this.screen.reset();
    this.leds = [false, false, false, false];
  }

  /**
   * Readies the terminal for a new session on a new connection, as the
   * page does when Return logs in again after a logout or a lost
   * connection. It is the page's, not a sequence's (a VT100 never knows
   * its line has dropped), and vtscreen has no counterpart. The modes go
   * back to their power-up settings (the keypad numeric, the cursor keys
   * normal, the screen dark), the scrolling region becomes the whole
   * screen, the rendition and character sets are the power-up's, nothing
   * is saved or pending, and the LEDs go out: a session lost in EDT
   * would otherwise leave the keypad in application mode for the next
   * login's username. The text, the cursor's place, the tab stops, and
   * the width stay.
   */
  softReset() {
    const s = this.screen;
    const columns132 = s.modes.columns132;
    s.modes = powerUpModes();
    s.modes.columns132 = columns132;
    s.top = 0;
    s.bottom = s.rows - 1;
    s.cur.attr = 0;
    s.cur.g = [Charset.ASCII, Charset.ASCII];
    s.cur.shift = 0;
    s.saved = null;
    s.pendingWrap = false;
    this.leds = [false, false, false, false];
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
   * A printable byte: shown at the cursor, through the character set in
   * use (G0 or G1, as SI and SO chose).
   *
   * @param {number} b
   */
  print(b) {
    const cur = this.screen.cur;
    this.screen.print(translate(cur.g[cur.shift], b));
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
      case ENQ:
        this.reply(this.answerback);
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
      case SO: // G1 in use
        s.cur.shift = 1;
        break;
      case SI: // G0 in use
        s.cur.shift = 0;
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
    if (inter === "#") {
      this.lineDispatch(final);
      return;
    }
    if (inter === "(" || inter === ")") {
      // SCS: ESC ( designates G0, ESC ) G1.
      const cs = charsetFor(final);
      if (cs !== null) {
        this.screen.cur.g[inter === "(" ? 0 : 1] = cs;
      }
      return;
    }
    if (inter !== "") {
      return;
    }
    const s = this.screen;
    switch (String.fromCharCode(final)) {
      case "7": // DECSC
        s.saveCursor();
        break;
      case "8": // DECRC
        s.restoreCursor();
        break;
      case "H": // HTS
        s.setTabStop();
        break;
      case "c": // RIS
        this.reset();
        break;
      case "=": // DECKPAM
        s.modes.keypadApplication = true;
        break;
      case ">": // DECKPNM
        s.modes.keypadApplication = false;
        break;
      case "Z": // DECID
        this.reply(DEVICE_ATTRIBUTES);
        break;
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
   * ESC # and its final: the line sizes, and DECALN.
   *
   * @param {number} final
   */
  lineDispatch(final) {
    const s = this.screen;
    switch (String.fromCharCode(final)) {
      case "3": // DECDHL, top half
        s.setLineSize(LineSize.DOUBLE_HEIGHT_TOP);
        break;
      case "4": // DECDHL, bottom half
        s.setLineSize(LineSize.DOUBLE_HEIGHT_BOTTOM);
        break;
      case "5": // DECSWL
        s.setLineSize(LineSize.SINGLE_WIDTH);
        break;
      case "6": // DECDWL
        s.setLineSize(LineSize.DOUBLE_WIDTH);
        break;
      case "8": // DECALN
        s.alignment();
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
    if (marker === "?") {
      const f = String.fromCharCode(final);
      if (f === "h" || f === "l") {
        for (const m of selective(ps)) {
          this.setPrivateMode(m, f === "h");
        }
      }
      return;
    }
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
      case "m": // SGR
        this.selectRendition(ps);
        break;
      case "r": // DECSTBM
        s.setMargins(param(ps, 0, 0), param(ps, 1, 0));
        break;
      case "h": // SM
      case "l": // RM
        // The one ANSI mode a VT100 has that SM and RM change: LNM, 20.
        for (const m of selective(ps)) {
          if (m === 20) {
            s.modes.newLine = final === 0x68; // "h"
          }
        }
        break;
      case "g": // TBC
        switch (param(ps, 0, 0)) {
          case 0:
            s.clearTabStop();
            break;
          case 3:
            s.clearAllTabStops();
            break;
        }
        break;
      case "c": // DA: with a parameter other than 0 it is a report, not a request
        if (param(ps, 0, 0) === 0) {
          this.reply(DEVICE_ATTRIBUTES);
        }
        break;
      case "n": // DSR
        this.statusReport(param(ps, 0, 0));
        break;
      case "x": // DECREQTPARM
        this.reply(terminalParameters(param(ps, 0, 0)));
        break;
      case "q": // DECLL
        this.loadLEDs(ps);
        break;
      case "y": // DECTST
        // ESC [ 2 ; Ps y: the tests end, or with Ps 0 none is run, and
        // the terminal is reset either way.
        if (param(ps, 0, 0) === 2) {
          this.reset();
        }
        break;
    }
  }

  /**
   * SGR: each parameter in order, 0 turning every rendition off; values
   * other than 0, 1, 4, 5, and 7 are ignored.
   *
   * @param {number[]} params
   */
  selectRendition(params) {
    const cur = this.screen.cur;
    for (const v of selective(params)) {
      switch (v) {
        case 0:
          cur.attr = 0;
          break;
        case 1:
          cur.attr |= Attr.BOLD;
          break;
        case 4:
          cur.attr |= Attr.UNDERLINE;
          break;
        case 5:
          cur.attr |= Attr.BLINK;
          break;
        case 7:
          cur.attr |= Attr.REVERSE;
          break;
      }
    }
  }

  /**
   * Sets or resets one of DEC's private modes (the guide's "DEC Private
   * Modes"). Other values are ignored.
   *
   * @param {number} mode
   * @param {boolean} set
   */
  setPrivateMode(mode, set) {
    const s = this.screen;
    const m = s.modes;
    switch (mode) {
      case 1: // DECCKM
        m.cursorKeys = set;
        break;
      case 2: // DECANM
        // Only the reset matters: in VT52 mode no ANSI sequence is read,
        // and ESC < goes back.
        if (!set) {
          m.ansi = false;
        }
        break;
      case 3: // DECCOLM
        // 132 or 80 columns: the screen is cleared, the margins are the
        // whole screen, and the cursor goes home.
        m.columns132 = set;
        s.setColumns(set ? 132 : 80);
        break;
      case 4: // DECSCLM
        m.smoothScroll = set;
        break;
      case 5: // DECSCNM
        m.reverseScreen = set;
        break;
      case 6: // DECOM
        m.origin = set;
        s.home();
        break;
      case 7: // DECAWM
        m.autowrap = set;
        if (!set) {
          s.pendingWrap = false;
        }
        break;
      case 8: // DECARM
        m.autoRepeat = set;
        break;
      case 9: // DECINLM
        m.interlace = set;
        break;
    }
  }

  /**
   * DSR: 5 asks for the status, 6 for the cursor position (CPR), its
   * line counted from the top margin in origin mode. Other values ask
   * nothing.
   *
   * @param {number} ps
   */
  statusReport(ps) {
    const s = this.screen;
    switch (ps) {
      case 5:
        this.reply(STATUS_READY);
        break;
      case 6: {
        let line = s.cur.row + 1;
        if (s.modes.origin) {
          line -= s.top;
        }
        this.reply(cursorPositionReport(line, s.cur.col + 1));
        break;
      }
    }
  }

  /**
   * DECLL: each parameter in order, 0 turning L1 to L4 off, 1 to 4
   * lighting one.
   *
   * @param {number[]} params
   */
  loadLEDs(params) {
    for (const v of selective(params)) {
      if (v === 0) {
        this.leds = [false, false, false, false];
      } else if (v >= 1 && v <= 4) {
        this.leds[v - 1] = true;
      }
    }
  }

  /**
   * A VT52-mode escape sequence other than ESC Y (the guide's "Valid VT52
   * Mode Control Sequences").
   *
   * @param {number} final
   */
  vt52(final) {
    const s = this.screen;
    switch (String.fromCharCode(final)) {
      case "A": // cursor up
        s.up(1);
        break;
      case "B": // cursor down
        s.down(1);
        break;
      case "C": // cursor right
        s.forward(1);
        break;
      case "D": // cursor left
        s.backward(1);
        break;
      case "F": // enter graphics mode: the set in use becomes special graphics
        s.cur.g[s.cur.shift] = Charset.SPECIAL_GRAPHICS;
        break;
      case "G": // exit graphics mode
        s.cur.g[s.cur.shift] = Charset.ASCII;
        break;
      case "H": // cursor to home
        s.absoluteHome();
        break;
      case "I": // reverse line feed
        s.reverseIndex();
        break;
      case "J": // erase to end of screen
        s.eraseInDisplay(0);
        break;
      case "K": // erase to end of line
        s.eraseInLine(0);
        break;
      case "Z": // identify
        this.reply(VT52_IDENTIFY);
        break;
      case "=": // enter alternate keypad mode
        s.modes.keypadApplication = true;
        break;
      case ">": // exit alternate keypad mode
        s.modes.keypadApplication = false;
        break;
      case "<": // enter ANSI mode
        s.modes.ansi = true;
        break;
    }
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
