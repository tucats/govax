// @ts-check
//
// parser.js: the VT100's byte parser.
//
// A VT100 receives one byte at a time from the host. Most bytes are
// characters to show, but some start a sequence: ESC (0x1B) and the
// bytes after it make an escape sequence or a control sequence that
// moves the cursor, erases, sets a mode, and so on. The parser is the
// state machine that sorts the bytes into those kinds, following DEC's
// VT100 User Guide, chapter 3 ("Control Characters", "Control
// Sequences"). It knows what a sequence looks like, not what it means:
// when it has read a whole one, it hands it to its handler (terminal.js),
// which carries it out on the screen.
//
// The kinds of input, and the handler method each one calls:
//
//   - a printable character (0x20 to 0x7E, or 0xA0 to 0xFF) between
//     sequences: print(byte);
//   - a control character (0x00 to 0x1F, and DEL, 0x7F): control(byte).
//     The guide says a control character acts at once even in the middle
//     of a sequence, and the sequence then goes on. ESC instead starts a
//     new sequence, abandoning one in progress, and the handler isn't
//     told. CAN (0x18) and SUB (0x1A) abandon a sequence and are then
//     passed to control, which shows the error character;
//   - an escape sequence, ESC, any intermediates (0x20 to 0x2F, such as
//     the "(" of SCS or the "#" of DECDWL), and a final character:
//     esc(intermediates, final);
//   - a control sequence, ESC [, an optional private marker ("?" for
//     DEC's private modes), numeric parameters separated by ";", and a
//     final character: csi(marker, params, final);
//   - in VT52 mode (the handler says when, through vt52Mode), ESC and
//     one character: vt52(final); or ESC Y and two bytes giving a line
//     and a column: vt52Position(line, column).
//
// Beyond the VT100: the 8-bit controls 0x80 to 0x9F, which DEC's later
// terminals understand, are each taken as ESC and the byte 0x40 less for
// the five a host might send (CSI, IND, NEL, HTS, RI); the others are
// ignored. And 0xA0 to 0xFF are shown as Latin-1 characters. govax's
// internal/vtscreen makes the same choices, and the cross-check holds the
// two to each other.
//
// For readers new to JavaScript: this file is an ES module. "export"
// makes a name visible to a file that imports it; everything else is
// private to the file. A "class" is a constructor function with methods;
// "this" inside a method is the object it was called on. The comments
// that begin with "/**" are JSDoc: they give each function's types, which
// an editor checks (the "@ts-check" line above asks it to) with no build
// step.

/**
 * What the parser calls with each piece of input it has sorted.
 *
 * @typedef {object} Handler
 * @property {(b: number) => void} print a printable byte
 * @property {(b: number) => void} control a control character, or CAN or SUB
 * @property {(intermediates: string, final: number) => void} esc an ANSI escape sequence
 * @property {(marker: string, params: number[], final: number) => void} csi a control sequence
 * @property {(final: number) => void} vt52 a VT52 escape sequence other than ESC Y
 * @property {(line: number, column: number) => void} vt52Position VT52's ESC Y and its two bytes, as received
 * @property {() => boolean} vt52Mode whether the terminal is in VT52 mode (DECANM reset)
 */

/**
 * The parser's states: what the bytes read so far have begun.
 *
 * @enum {string}
 */
export const State = Object.freeze({
  GROUND: "ground", // between sequences: characters are shown
  ESCAPE: "escape", // ESC read
  ESC_INTER: "escape intermediate", // ESC and one or more intermediates read
  CSI: "control sequence", // ESC [ (or the 8-bit CSI) read
  VT52_LINE: "VT52 line", // VT52's ESC Y read: the line comes next
  VT52_COLUMN: "VT52 column", // ESC Y and the line read: the column comes next
});

/**
 * The largest value a parameter can have: a longer run of digits stays
 * at it, so a number can't grow without limit. No VT100 parameter means
 * anything near it.
 */
export const MAX_PARAM = 16383;

// The bytes the parser itself looks at.
const ESC = 0x1b;
const CAN = 0x18;
const SUB = 0x1a;
const DEL = 0x7f;
const LEFT_BRACKET = 0x5b; // "[", which makes ESC a control sequence's start
const LETTER_Y = 0x59; // "Y", VT52's direct cursor address

/** The parser: feed it bytes with put or write. */
export class Parser {
  /**
   * @param {Handler} handler what the sorted input goes to
   */
  constructor(handler) {
    /** @private */
    this.handler = handler;
    this.reset();
  }

  /**
   * Abandons any sequence in progress: the next byte is read as if it
   * came between sequences.
   */
  reset() {
    /** @type {State} the state now; tests read it */
    this.state = State.GROUND;

    // An escape sequence's intermediates, as a string of characters.
    /** @private */
    this.inter = "";

    // A control sequence's parameters (0 for one left out, which means
    // its default), and whether a digit or ";" has begun the last one.
    /** @private @type {number[]} */
    this.params = [];
    /** @private */
    this.started = false;

    // The control sequence's private marker ("<", "=", ">", or "?"), ""
    // for none; and whether the sequence has a form no VT100 sequence
    // has (an intermediate, a colon, a marker after a parameter), in
    // which case it is read to its end and not carried out.
    /** @private */
    this.marker = "";
    /** @private */
    this.ignore = false;

    // A VT52 ESC Y's line byte, until its column comes.
    /** @private */
    this.vt52Line = 0;
  }

  /**
   * Reads bytes from the host.
   *
   * @param {ArrayLike<number>} bytes the bytes, each 0 to 255
   */
  write(bytes) {
    for (let i = 0; i < bytes.length; i++) {
      this.put(bytes[i]);
    }
  }

  /**
   * Reads one byte from the host.
   *
   * @param {number} b the byte, 0 to 255
   */
  put(b) {
    // Control characters act whatever the state; so do the 8-bit ones.
    if (b < 0x20 || b === DEL) {
      this.controlByte(b);
      return;
    }

    if (b >= 0x80 && b <= 0x9f) {
      this.c1Byte(b);
      return;
    }

    switch (this.state) {
      case State.GROUND:
        this.handler.print(b);
        break;
      case State.ESCAPE:
        this.escapeByte(b);
        break;
      case State.ESC_INTER:
        this.escInterByte(b);
        break;
      case State.CSI:
        this.csiByte(b);
        break;
      case State.VT52_LINE:
        this.vt52Line = b;
        this.state = State.VT52_COLUMN;
        break;
      case State.VT52_COLUMN:
        this.state = State.GROUND;
        this.handler.vt52Position(this.vt52Line, b);
        break;
    }
  }

  /**
   * A control character: ESC starts a sequence, CAN and SUB end one, and
   * every other one is the handler's, leaving the state as it was.
   *
   * @private
   * @param {number} b
   */
  controlByte(b) {
    if (b === ESC) {
      this.reset();
      this.state = State.ESCAPE;
      return;
    }

    if (b === CAN || b === SUB) {
      this.reset();
    }

    this.handler.control(b);
  }

  /**
   * An 8-bit control character (0x80 to 0x9F). A sequence in progress is
   * abandoned, as for ESC.
   *
   * @private
   * @param {number} b
   */
  c1Byte(b) {
    this.reset();

    switch (b) {
      case 0x9b: // CSI
        this.state = State.CSI;
        break;
      case 0x84: // IND
      case 0x85: // NEL
      case 0x88: // HTS
      case 0x8d: // RI
        this.handler.esc("", b - 0x40);
        break;
    }
  }

  /**
   * The byte after ESC.
   *
   * @private
   * @param {number} b
   */
  escapeByte(b) {
    if (this.handler.vt52Mode()) {
      // VT52 mode has no intermediates and no control sequences: ESC
      // and one character, or ESC Y and two more.
      if (b === LETTER_Y) {
        this.state = State.VT52_LINE;
      } else {
        this.state = State.GROUND;
        this.handler.vt52(b);
      }
      return;
    }

    if (b === LEFT_BRACKET) {
      this.reset();
      this.state = State.CSI;
    } else if (b >= 0x20 && b <= 0x2f) {
      this.inter += String.fromCharCode(b);
      this.state = State.ESC_INTER;
    } else {
      this.state = State.GROUND;
      this.handler.esc("", b);
    }
  }

  /**
   * A byte after ESC and an intermediate: another intermediate, or the
   * final character.
   *
   * @private
   * @param {number} b
   */
  escInterByte(b) {
    if (b >= 0x20 && b <= 0x2f) {
      this.inter += String.fromCharCode(b);
      return;
    }

    const inter = this.inter;
    this.reset();
    this.handler.esc(inter, b);
  }

  /**
   * A byte of a control sequence: a digit or ";" of the parameters, a
   * private marker before them, an intermediate, or the final character,
   * which ends the sequence.
   *
   * @private
   * @param {number} b
   */
  csiByte(b) {
    if (b >= 0x30 && b <= 0x39) {
      // A digit: the last parameter grows by it ("0" is 0x30).
      if (!this.started) {
        this.params.push(0);
        this.started = true;
      }
      const last = this.params.length - 1;
      this.params[last] = Math.min(this.params[last] * 10 + (b - 0x30), MAX_PARAM);
    } else if (b === 0x3b) {
      // ";" ends a parameter; one with no digits is 0, its default.
      if (!this.started) {
        this.params.push(0);
      }
      this.started = false;
    } else if (b >= 0x3c && b <= 0x3f) {
      // "<", "=", ">", "?": a private marker, only as the first byte.
      if (this.params.length === 0 && !this.started && this.marker === "") {
        this.marker = String.fromCharCode(b);
      } else {
        this.ignore = true;
      }
    } else if (b === 0x3a || (b >= 0x20 && b <= 0x2f)) {
      // A colon, or an intermediate: no VT100 control sequence has one.
      this.ignore = true;
    } else {
      // The final character (0x40 to 0x7E, or a byte above 0x9F).
      const marker = this.marker;
      const params = this.params;
      const ignore = this.ignore;
      this.reset();
      if (!ignore) {
        this.handler.csi(marker, params, b);
      }
    }
  }
}
