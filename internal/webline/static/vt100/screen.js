// @ts-check
//
// screen.js: the VT100's screen.
//
// A Screen is the grid of characters a VT100 shows, and the state behind
// it: the cursor, the scrolling region, the tab stops, the modes, and
// each line's size. Its methods are the operations the terminal's
// sequences ask for (terminal.js decides which): write a character, move
// the cursor, scroll, erase. The rules are DEC's VT100 User Guide's,
// chapter 3, and where the guide leaves a point open, the choice made is
// govax's internal/vtscreen's (Phase 165's doc lists them), since the
// cross-check holds the two models to each other.
//
// Coordinates: the guide numbers lines and columns from 1, with the home
// position at line 1, column 1, and so does the Screen's public API
// (cursor, cell, row, lineSize, margins). Inside, rows and columns count
// from 0, as JavaScript's arrays do.
//
// The screen touches no web page: it is plain data, so node runs it in
// tests, and the page (render.js) draws it.

import { Charset } from "./charsets.js";

/**
 * A character's renditions, as SGR sets them, as bits that can be
 * combined: a VT100 with the advanced video option can show any mix.
 */
export const Attr = Object.freeze({
  BOLD: 1,
  UNDERLINE: 2,
  BLINK: 4,
  REVERSE: 8,
});

/**
 * A line's size, as DECDWL, DECDHL, and DECSWL set it.
 *
 * @enum {number}
 */
export const LineSize = Object.freeze({
  SINGLE_WIDTH: 0, // the default, DECSWL (ESC # 5)
  DOUBLE_WIDTH: 1, // DECDWL (ESC # 6)
  DOUBLE_HEIGHT_TOP: 2, // DECDHL's top half (ESC # 3)
  DOUBLE_HEIGHT_BOTTOM: 3, // DECDHL's bottom half (ESC # 4)
});

/**
 * The screen's modes, which SM, RM, and the keypad sequences set (the
 * guide's "Modes"). Each is true when the mode is set.
 *
 * @typedef {object} Modes
 * @property {boolean} ansi DECANM: ANSI mode; false is VT52 mode
 * @property {boolean} cursorKeys DECCKM: the cursor keys send application codes
 * @property {boolean} keypadApplication DECKPAM: the keypad sends application codes; false is DECKPNM
 * @property {boolean} columns132 DECCOLM: 132 columns
 * @property {boolean} smoothScroll DECSCLM: smooth scrolling (noted only)
 * @property {boolean} reverseScreen DECSCNM: dark characters on a light screen
 * @property {boolean} origin DECOM: lines counted from the top margin
 * @property {boolean} autowrap DECAWM: a character past the right margin goes to the next line
 * @property {boolean} autoRepeat DECARM: keys repeat
 * @property {boolean} interlace DECINLM: interlaced video (noted only)
 * @property {boolean} newLine LNM: LF also returns the carriage, RETURN sends CR LF
 */

/**
 * The modes after power-up and RIS. A VT100 takes them from SET-UP; these
 * are a VMS user's usual choices (ANSI mode, autowrap, auto repeat).
 *
 * @returns {Modes}
 */
export function powerUpModes() {
  return {
    ansi: true,
    cursorKeys: false,
    keypadApplication: false,
    columns132: false,
    smoothScroll: false,
    reverseScreen: false,
    origin: false,
    autowrap: true,
    autoRepeat: true,
    interlace: false,
    newLine: false,
  };
}

/**
 * The cursor and what goes with it: what DECSC saves and DECRC restores,
 * "the cursor position, graphic rendition, and character set".
 *
 * @typedef {object} CursorState
 * @property {number} row the line, counted from 0
 * @property {number} col the column, counted from 0
 * @property {number} attr the renditions given to characters written (Attr bits)
 * @property {number[]} g the character sets designated as G0 and G1 (charsets.js)
 * @property {number} shift 0 when G0 is in use (SI), 1 for G1 (SO)
 */

/** @returns {CursorState} the power-up cursor: home, plain, ASCII. */
function homeCursor() {
  return { row: 0, col: 0, attr: 0, g: [Charset.ASCII, Charset.ASCII], shift: 0 };
}

/**
 * One line of the screen: a character and a rendition for each column,
 * and the line's size. A blank cell holds a space with no rendition (the
 * VT100 erases to spaces).
 */
export class Row {
  /** @param {number} columns */
  constructor(columns) {
    /** @type {string[]} each column's character, as shown */
    this.chars = new Array(columns).fill(" ");
    /** each column's renditions (Attr bits) */
    this.attrs = new Uint8Array(columns);
    /** @type {LineSize} */
    this.size = LineSize.SINGLE_WIDTH;
  }
}

/** A VT100's screen. */
export class Screen {
  /**
   * A screen of columns by rows in the VT100's power-up state: blank,
   * the cursor home, the scrolling region the whole screen, a tab stop
   * every eight columns. A VT100 has 24 rows and 80 or 132 columns; any
   * size of at least 2 by 2 is allowed.
   *
   * @param {number} columns
   * @param {number} rows
   */
  constructor(columns, rows) {
    /** the width RIS goes back to: the size given here, or by resize */
    this.initialCols = Math.max(columns, 2);
    /** the screen's height */
    this.rows = Math.max(rows, 2);
    /** the screen's width now (DECCOLM changes it) */
    this.cols = this.initialCols;
    /** @type {Row[]} */
    this.grid = [];
    /** @type {CursorState} */
    this.cur = homeCursor();
    /** a character was written in the last column, and autowrap is to take the next one to the next line */
    this.pendingWrap = false;
    /** @type {CursorState | null} DECSC's saved cursor; null before the first */
    this.saved = null;
    /** the scrolling region's top and bottom lines, counted from 0, inclusive */
    this.top = 0;
    this.bottom = this.rows - 1;
    /** @type {boolean[]} tabs[col] says a tab stop is set in that column */
    this.tabs = [];
    /** @type {Modes} */
    this.modes = powerUpModes();
    /**
     * Told of each line that scrolls off the top of the whole screen
     * (scrollUp), for the page's scrollback; null when nobody listens.
     * The Row given is no longer the screen's, so the listener may keep
     * it. Nothing a VT100 does depends on it: vtscreen has no such
     * listener, and the cross-check never sets one.
     *
     * @type {((row: Row) => void) | null}
     */
    this.scrolledOff = null;
    this.reset();
  }

  /** Puts the screen in its power-up state (also RIS and DECTST). */
  reset() {
    this.modes = powerUpModes();
    this.modes.columns132 = this.initialCols === 132;
    this.setColumns(this.initialCols);

    this.cur = homeCursor();
    this.saved = null;

    // A stop every eight columns: 9, 17, 25, ... counted from 1.
    this.tabs = new Array(Math.max(this.initialCols, 132)).fill(false);
    for (let c = 8; c < this.tabs.length; c += 8) {
      this.tabs[c] = true;
    }
  }

  /**
   * Makes the screen columns wide and clears it: the margins become the
   * whole screen and the cursor goes home (DECCOLM's rule).
   *
   * @param {number} columns
   */
  setColumns(columns) {
    this.cols = columns;
    this.grid = [];
    for (let r = 0; r < this.rows; r++) {
      this.grid.push(new Row(columns));
    }
    while (this.tabs.length < columns) {
      this.tabs.push(false);
    }
    this.top = 0;
    this.bottom = this.rows - 1;
    this.cur.row = 0;
    this.cur.col = 0;
    this.pendingWrap = false;
  }

  // --- Reading the screen ---

  /** @returns {{columns: number, rows: number}} the screen's size now */
  size() {
    return { columns: this.cols, rows: this.rows };
  }

  /** @returns {{row: number, col: number}} the cursor, counted from 1 at the top left */
  cursor() {
    return { row: this.cur.row + 1, col: this.cur.col + 1 };
  }

  /** @returns {{top: number, bottom: number}} the scrolling region's lines, counted from 1 */
  margins() {
    return { top: this.top + 1, bottom: this.bottom + 1 };
  }

  /**
   * @param {number} row a line, counted from 1
   * @returns {LineSize} its size (single width for a line off the screen)
   */
  lineSize(row) {
    if (row < 1 || row > this.rows) {
      return LineSize.SINGLE_WIDTH;
    }
    return this.grid[row - 1].size;
  }

  /**
   * The cell at line row, column col (counted from 1). A position off the
   * screen, or past a doubled line's half, is a blank.
   *
   * @param {number} row
   * @param {number} col
   * @returns {{char: string, attr: number}}
   */
  cell(row, col) {
    if (row < 1 || row > this.rows || col < 1 || col > this.width(row - 1)) {
      return { char: " ", attr: 0 };
    }
    const line = this.grid[row - 1];
    return { char: line.chars[col - 1], attr: line.attrs[col - 1] };
  }

  /**
   * The text of line row (counted from 1) with its trailing blanks: as
   * many characters as the line holds (half the columns for a doubled
   * line).
   *
   * @param {number} row
   * @returns {string}
   */
  row(row) {
    if (row < 1 || row > this.rows) {
      return "";
    }
    return this.grid[row - 1].chars.slice(0, this.width(row - 1)).join("");
  }

  /**
   * @returns {string} the whole screen's text: each line without its
   * trailing blanks, the lines joined by newlines
   */
  text() {
    const lines = [];
    for (let r = 1; r <= this.rows; r++) {
      lines.push(this.row(r).replace(/ +$/, ""));
    }
    return lines.join("\n");
  }

  /**
   * @param {number} row a line, counted from 0
   * @returns {number} how many characters it holds: half the columns
   * for a double-width or double-height line
   */
  width(row) {
    if (this.grid[row].size !== LineSize.SINGLE_WIDTH) {
      return Math.floor(this.cols / 2);
    }
    return this.cols;
  }

  // --- Writing characters ---

  /**
   * Puts a character at the cursor with the current rendition, and moves
   * the cursor on. In the last column the cursor stays, with a wrap
   * pending when autowrap is set: the next character goes to the start of
   * the next line (scrolling if need be), as the guide's WRAPAROUND says
   * of the 81st character. With autowrap reset, each character past the
   * last replaces the one there.
   *
   * @param {string} ch the character, as shown
   */
  print(ch) {
    if (this.pendingWrap && this.modes.autowrap) {
      this.cur.col = 0;
      this.index();
    }
    this.pendingWrap = false;

    const w = this.width(this.cur.row);
    this.cur.col = Math.min(this.cur.col, w - 1);
    const line = this.grid[this.cur.row];
    line.chars[this.cur.col] = ch;
    line.attrs[this.cur.col] = this.cur.attr;

    if (this.cur.col === w - 1) {
      this.pendingWrap = this.modes.autowrap;
    } else {
      this.cur.col++;
    }
  }

  // --- Moving the cursor ---

  /** Notes that the cursor moved other than by writing: no wrap is pending. */
  moved() {
    this.pendingWrap = false;
  }

  /**
   * Keeps the cursor within its line after a move up or down: on a
   * doubled line, a cursor past the right margin goes to the margin.
   */
  fitColumn() {
    this.cur.col = Math.min(this.cur.col, this.width(this.cur.row) - 1);
  }

  /**
   * IND (and LF): the cursor down a line, the region scrolling up when
   * the cursor is on its bottom margin. Below the region, on the last
   * line, the cursor stays.
   */
  index() {
    this.moved();
    if (this.cur.row === this.bottom) {
      this.scrollUp();
    } else if (this.cur.row < this.rows - 1) {
      this.cur.row++;
    }
    this.fitColumn();
  }

  /** RI: the cursor up a line, the region scrolling down on its top margin. */
  reverseIndex() {
    this.moved();
    if (this.cur.row === this.top) {
      this.scrollDown();
    } else if (this.cur.row > 0) {
      this.cur.row--;
    }
    this.fitColumn();
  }

  /** NEL: an index and a carriage return. */
  nextLine() {
    this.index();
    this.cur.col = 0;
  }

  /** LF (and VT and FF): an index, and in new line mode a return too. */
  lineFeed() {
    this.index();
    if (this.modes.newLine) {
      this.cur.col = 0;
    }
  }

  /** CR: the cursor to the start of its line. */
  carriageReturn() {
    this.moved();
    this.cur.col = 0;
  }

  /** BS: the cursor one left, unless it is at the left margin. */
  backspace() {
    this.moved();
    this.cur.col = Math.max(Math.min(this.cur.col, this.width(this.cur.row) - 1) - 1, 0);
  }

  /** HT: the cursor to the next tab stop, or to the right margin if none. */
  tab() {
    this.moved();
    const w = this.width(this.cur.row);
    for (let c = this.cur.col + 1; c < w; c++) {
      if (this.tabs[c]) {
        this.cur.col = c;
        return;
      }
    }
    this.cur.col = w - 1;
  }

  /**
   * CUU: n lines up, stopping at the top margin, or at the top line for a
   * cursor already above the region.
   *
   * @param {number} n
   */
  up(n) {
    this.moved();
    const limit = this.cur.row < this.top ? 0 : this.top;
    this.cur.row = Math.max(this.cur.row - n, limit);
    this.fitColumn();
  }

  /**
   * CUD: n lines down, stopping at the bottom margin, or at the last line
   * for a cursor already below the region.
   *
   * @param {number} n
   */
  down(n) {
    this.moved();
    const limit = this.cur.row > this.bottom ? this.rows - 1 : this.bottom;
    this.cur.row = Math.min(this.cur.row + n, limit);
    this.fitColumn();
  }

  /**
   * CUF: n columns right, stopping at the right margin.
   *
   * @param {number} n
   */
  forward(n) {
    this.moved();
    this.cur.col = Math.min(this.cur.col + n, this.width(this.cur.row) - 1);
  }

  /**
   * CUB: n columns left, stopping at the left margin.
   *
   * @param {number} n
   */
  backward(n) {
    this.moved();
    this.cur.col = Math.max(Math.min(this.cur.col, this.width(this.cur.row) - 1) - n, 0);
  }

  /**
   * CUP and HVP: line and column counted from 1, relative to the top
   * margin in origin mode, where the cursor can't leave the region.
   *
   * @param {number} line
   * @param {number} col
   */
  position(line, col) {
    this.moved();
    let row = line - 1;
    if (this.modes.origin) {
      row = Math.min(Math.max(row + this.top, this.top), this.bottom);
    } else {
      row = Math.min(Math.max(row, 0), this.rows - 1);
    }
    this.cur.row = row;
    this.cur.col = Math.min(Math.max(col - 1, 0), this.width(row) - 1);
  }

  /** The cursor to line 1, column 1, as origin mode counts them. */
  home() {
    this.position(1, 1);
  }

  /**
   * VT52's ESC Y: line and column each as received, the number plus 37
   * octal (a space is line or column 1), kept on the screen.
   *
   * @param {number} lineByte
   * @param {number} colByte
   */
  directAddress(lineByte, colByte) {
    this.moved();
    this.cur.row = Math.min(Math.max(lineByte - 0x20, 0), this.rows - 1);
    this.cur.col = Math.min(Math.max(colByte - 0x20, 0), this.width(this.cur.row) - 1);
  }

  /** VT52's ESC H: the cursor to the top left, whatever the margins. */
  absoluteHome() {
    this.moved();
    this.cur.row = 0;
    this.cur.col = 0;
  }

  // --- Scrolling and erasing ---

  /**
   * The region's lines up one: the top one lost, a blank line at the
   * bottom. When the region is the whole screen, the line lost is handed
   * to scrolledOff, if anyone listens. A smaller region's lines (EDT's
   * text between its status lines, say) are not: they are a program
   * redrawing part of its screen, not text leaving it.
   */
  scrollUp() {
    const [gone] = this.grid.splice(this.top, 1);
    this.grid.splice(this.bottom, 0, new Row(this.cols));
    if (this.scrolledOff !== null && this.top === 0 && this.bottom === this.rows - 1) {
      this.scrolledOff(gone);
    }
  }

  /** The region's lines down one: the bottom one lost, a blank line at the top. */
  scrollDown() {
    this.grid.splice(this.bottom, 1);
    this.grid.splice(this.top, 0, new Row(this.cols));
  }

  /**
   * Blanks a line's cells from column from to column to, counted from 0
   * and inclusive.
   *
   * @param {number} row
   * @param {number} from
   * @param {number} to
   */
  eraseCells(row, from, to) {
    const line = this.grid[row];
    for (let c = Math.max(from, 0); c <= Math.min(to, this.cols - 1); c++) {
      line.chars[c] = " ";
      line.attrs[c] = 0;
    }
  }

  /**
   * Blanks a whole line and makes it single width, as ED does with "any
   * complete line erased".
   *
   * @param {number} row
   */
  eraseLine(row) {
    this.grid[row] = new Row(this.cols);
  }

  /**
   * ED: 0 from the cursor to the end of the screen, 1 from the start of
   * the screen to the cursor, 2 the whole screen. The cursor stays.
   *
   * @param {number} mode
   */
  eraseInDisplay(mode) {
    switch (mode) {
      case 0:
        this.eraseCells(this.cur.row, this.cur.col, this.cols - 1);
        for (let r = this.cur.row + 1; r < this.rows; r++) {
          this.eraseLine(r);
        }
        break;
      case 1:
        for (let r = 0; r < this.cur.row; r++) {
          this.eraseLine(r);
        }
        this.eraseCells(this.cur.row, 0, this.cur.col);
        break;
      case 2:
        for (let r = 0; r < this.rows; r++) {
          this.eraseLine(r);
        }
        break;
    }
  }

  /**
   * EL: 0 from the cursor to the end of the line, 1 from the start of the
   * line to the cursor, 2 the whole line.
   *
   * @param {number} mode
   */
  eraseInLine(mode) {
    switch (mode) {
      case 0:
        this.eraseCells(this.cur.row, this.cur.col, this.cols - 1);
        break;
      case 1:
        this.eraseCells(this.cur.row, 0, this.cur.col);
        break;
      case 2:
        this.eraseCells(this.cur.row, 0, this.cols - 1);
        break;
    }
  }

  /**
   * Makes the screen columns by rows, as an emulator's window does when
   * it is made larger or smaller (a VT100 can't be). What fits stays
   * where it is, the rest is lost, and new cells are blank. The scrolling
   * region becomes the whole screen, the cursor and DECSC's saved cursor
   * are kept on it (the cursor within its line's width, if the line is
   * doubled), and RIS goes back to this size. DECCOLM's mode says
   * whether the width is 132.
   *
   * @param {number} columns
   * @param {number} rows
   */
  resize(columns, rows) {
    columns = Math.max(columns, 2);
    rows = Math.max(rows, 2);

    /** @type {Row[]} */
    const grid = [];
    for (let r = 0; r < rows; r++) {
      const line = new Row(columns);
      if (r < this.rows) {
        const old = this.grid[r];
        const n = Math.min(columns, this.cols);
        for (let c = 0; c < n; c++) {
          line.chars[c] = old.chars[c];
          line.attrs[c] = old.attrs[c];
        }
        line.size = old.size;
      }
      grid.push(line);
    }

    this.grid = grid;
    this.cols = columns;
    this.rows = rows;
    this.initialCols = columns;
    this.modes.columns132 = columns === 132;
    while (this.tabs.length < columns) {
      this.tabs.push(false);
    }

    this.top = 0;
    this.bottom = rows - 1;
    this.cur.row = Math.min(this.cur.row, rows - 1);
    this.cur.col = Math.min(this.cur.col, columns - 1);
    this.fitColumn(); // a doubled line holds half the new width
    this.pendingWrap = false;

    if (this.saved !== null) {
      this.saved.row = Math.min(this.saved.row, rows - 1);
      this.saved.col = Math.min(this.saved.col, columns - 1);
    }
  }

  /**
   * DECSTBM: the scrolling region from line top to line bottom (counted
   * from 1; 0 for the defaults, the whole screen). The top must be above
   * the bottom, or the sequence is ignored. The cursor goes home.
   *
   * @param {number} top
   * @param {number} bottom
   */
  setMargins(top, bottom) {
    if (top === 0) {
      top = 1;
    }
    if (bottom === 0 || bottom > this.rows) {
      bottom = this.rows;
    }
    if (top >= bottom) {
      return;
    }
    this.top = top - 1;
    this.bottom = bottom - 1;
    this.home();
  }

  // --- Tab stops ---

  /** HTS: a tab stop at the cursor's column. */
  setTabStop() {
    this.tabs[this.cur.col] = true;
  }

  /** TBC 0: the tab stop at the cursor's column cleared. */
  clearTabStop() {
    this.tabs[this.cur.col] = false;
  }

  /** TBC 3: every tab stop cleared. */
  clearAllTabStops() {
    this.tabs.fill(false);
  }

  // --- Line sizes and the alignment pattern ---

  /**
   * DECDWL, DECDHL, DECSWL: the cursor's line's size. A line made double
   * width or double height loses the characters past its new width, and
   * the cursor stays over its character unless that is past the right
   * margin.
   *
   * @param {LineSize} size
   */
  setLineSize(size) {
    const row = this.cur.row;
    this.grid[row].size = size;
    if (size !== LineSize.SINGLE_WIDTH) {
      this.eraseCells(row, Math.floor(this.cols / 2), this.cols - 1);
    }
    this.cur.col = Math.min(this.cur.col, this.width(row) - 1);
    this.moved();
  }

  /** DECALN: the whole screen filled with "E", nothing else changed. */
  alignment() {
    for (const line of this.grid) {
      line.chars.fill("E");
      line.attrs.fill(0);
    }
  }

  // --- Saving the cursor ---

  /** DECSC: the cursor, its rendition, and its character sets saved. */
  saveCursor() {
    this.saved = { ...this.cur, g: [...this.cur.g] };
  }

  /**
   * DECRC: what DECSC saved brought back, kept on the screen. With
   * nothing saved, the cursor goes home with the power-up rendition and
   * character sets.
   */
  restoreCursor() {
    this.moved();
    if (this.saved === null) {
      this.cur = homeCursor();
      return;
    }
    this.cur = { ...this.saved, g: [...this.saved.g] };
    this.cur.row = Math.min(this.cur.row, this.rows - 1);
    this.cur.col = Math.min(this.cur.col, this.width(this.cur.row) - 1);
  }
}
