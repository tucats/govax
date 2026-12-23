// @ts-check
//
// render.js: the VT100's screen drawn in the page.
//
// The screen is a <div> holding one <div class="row"> per line of the
// terminal. A row holds a <span class="line">, and in it a <span> for
// each run of characters with the same renditions, so that a line of
// plain text with one word in reverse video is three spans. A rendition
// is a CSS class on its run (terminal.css has their looks):
//
//	b  bold         u  underline      k  blink       r  reverse
//	c  the cursor's cell
//
// A line's size is a class on its row: dw for double width (the line's
// characters drawn twice as wide by a CSS transform), dht and dhb for
// the top and bottom halves of a double-height line (twice as wide and
// twice as high, each row showing its half). The whole screen in
// reverse (DECSCNM) is the class "reverse" on the screen's element.
//
// Drawing is done at most once a frame (main.js asks for it after the
// host's output), and only the rows that changed are built again: for
// each row the Renderer keeps a key made of everything that decides its
// look (rowKey), and a row whose key is the one drawn last is left
// alone. A scroll changes every row's key, and drawing all of a 132 by
// 50 screen takes under half a millisecond (the phase doc's survey), so
// nothing cleverer is needed.
//
// With a scrollback (scrollback.js) the screen's element shows the view:
// the screen's rows when the view is the live screen, and when it is
// back, kept lines above the screen's top ones, as many rows in all. A
// kept line has no cursor, and is drawn as wide as it was when it left
// the screen, or the screen's width if that is less.
//
// rowRuns, rowKey, and viewRow touch no web page, so node tests them
// (jstest/render.test.js); the Renderer needs a document.

import { Attr, LineSize } from "./vt100/screen.js";

/**
 * A run of characters with the same renditions, and whether it is the
 * cursor's cell (which is always a run of its own).
 *
 * @typedef {object} Run
 * @property {string} text the characters
 * @property {number} attr their renditions (screen.js's Attr bits)
 * @property {boolean} cursor the run is the cursor's one cell
 */

/**
 * What rowRuns and rowKey need of a screen's row (screen.js's Row).
 *
 * @typedef {object} RowLike
 * @property {string[]} chars
 * @property {ArrayLike<number>} attrs
 * @property {number} size
 */

/**
 * A row's runs: its first width characters (a doubled line shows half
 * the columns) split wherever the renditions change, and around the
 * cursor's column, if the cursor is on the row (cursorCol counts from 0;
 * -1 when it isn't).
 *
 * @param {RowLike} row
 * @param {number} width
 * @param {number} cursorCol
 * @returns {Run[]}
 */
export function rowRuns(row, width, cursorCol) {
  /** @type {Run[]} */
  const runs = [];
  let start = 0;
  for (let c = 1; c <= width; c++) {
    const split =
      c === width || row.attrs[c] !== row.attrs[start] || c === cursorCol || c - 1 === cursorCol;
    if (split) {
      runs.push({
        text: row.chars.slice(start, c).join(""),
        attr: row.attrs[start],
        cursor: start === cursorCol,
      });
      start = c;
    }
  }
  return runs;
}

/**
 * A key for everything that decides how a row looks: its size, the
 * cursor's column on it (-1 if none), its characters, and their
 * renditions. Two rows with the same key are drawn the same.
 *
 * @param {RowLike} row
 * @param {number} width
 * @param {number} cursorCol
 * @returns {string}
 */
export function rowKey(row, width, cursorCol) {
  let attrs = "";
  for (let c = 0; c < width; c++) {
    attrs += String.fromCharCode(65 + row.attrs[c]);
  }
  return `${row.size}|${cursorCol}|${attrs}|${row.chars.slice(0, width).join("")}`;
}

/**
 * The CSS classes for a run's renditions, separated by spaces.
 *
 * @param {number} attr
 * @returns {string}
 */
export function renditionClasses(attr) {
  const names = [];
  if (attr & Attr.BOLD) {
    names.push("b");
  }
  if (attr & Attr.UNDERLINE) {
    names.push("u");
  }
  if (attr & Attr.BLINK) {
    names.push("k");
  }
  if (attr & Attr.REVERSE) {
    names.push("r");
  }
  return names.join(" ");
}

/**
 * The width to draw a kept line at: its own columns, or the screen's if
 * the screen is narrower now, halved for a doubled line (as
 * Screen.width).
 *
 * @param {RowLike} row
 * @param {number} columns the screen's width now
 * @returns {number}
 */
export function keptWidth(row, columns) {
  const w = Math.min(row.chars.length, columns);
  return row.size === LineSize.SINGLE_WIDTH ? w : Math.floor(w / 2);
}

/**
 * What the view's row r (counted from 0) shows, offset lines above the
 * live screen: a kept line ({kept: index}, 0 the oldest) or one of the
 * screen's ({screen: index}).
 *
 * @param {number} r
 * @param {number} offset
 * @param {number} kept how many lines the scrollback keeps
 * @returns {{kept: number} | {screen: number}}
 */
export function viewRow(r, offset, kept) {
  const screen = r - offset;
  return screen >= 0 ? { screen } : { kept: kept + screen };
}

/** The class on a row for its line size. */
const SIZE_CLASSES = ["row", "row dw", "row dht", "row dhb"];

/**
 * Draws a Terminal's screen into an element, a row element per line.
 */
export class Renderer {
  /**
   * @param {HTMLElement} element the screen's element, emptied and filled with rows
   * @param {import("./vt100/terminal.js").Terminal} terminal
   * @param {import("./scrollback.js").Scrollback | null} [scrollback] the lines kept, and the view's place
   */
  constructor(element, terminal, scrollback = null) {
    /** @private */
    this.element = element;
    /** @private */
    this.terminal = terminal;
    /** @private */
    this.scrollback = scrollback;
    /** @private @type {HTMLElement[]} the row elements, top to bottom */
    this.rows = [];
    /** @private @type {string[]} each row element's key as last drawn */
    this.keys = [];
    element.replaceChildren();
  }

  /**
   * Draws what changed since the last draw: rows whose key changed (the
   * view's, if it is back), the screen's reverse video, and the number of
   * rows if the screen's height changed.
   */
  draw() {
    const s = this.terminal.screen;
    const cursor = s.cursor();

    while (this.rows.length < s.rows) {
      const row = document.createElement("div");
      this.element.appendChild(row);
      this.rows.push(row);
      this.keys.push("");
    }
    while (this.rows.length > s.rows) {
      this.rows.pop()?.remove();
      this.keys.pop();
    }

    const offset = this.scrollback?.offset ?? 0;
    const kept = this.scrollback?.length ?? 0;
    for (let r = 0; r < s.rows; r++) {
      const at = viewRow(r, offset, kept);
      let row, width, cursorCol;
      if ("screen" in at) {
        row = s.grid[at.screen];
        width = s.width(at.screen);
        cursorCol = cursor.row === at.screen + 1 ? Math.min(cursor.col - 1, width - 1) : -1;
      } else {
        row = /** @type {import("./scrollback.js").Scrollback} */ (this.scrollback).line(at.kept);
        width = keptWidth(row, s.cols);
        cursorCol = -1;
      }
      const key = rowKey(row, width, cursorCol);
      if (key !== this.keys[r]) {
        this.keys[r] = key;
        this.drawRow(this.rows[r], row, width, cursorCol);
      }
    }

    this.element.classList.toggle("reverse", s.modes.reverseScreen);
  }

  /** Forgets what was drawn, so the next draw builds every row again. */
  invalidate() {
    this.keys.fill("");
  }

  /**
   * Builds one row's element.
   *
   * @private
   * @param {HTMLElement} element
   * @param {import("./vt100/screen.js").Row} row
   * @param {number} width
   * @param {number} cursorCol
   */
  drawRow(element, row, width, cursorCol) {
    element.className = SIZE_CLASSES[row.size] ?? "row";
    const line = document.createElement("span");
    line.className = "line";
    for (const run of rowRuns(row, width, cursorCol)) {
      const span = document.createElement("span");
      let names = renditionClasses(run.attr);
      if (run.cursor) {
        names = names === "" ? "c" : names + " c";
      }
      if (names !== "") {
        span.className = names;
      }
      span.textContent = run.text;
      line.appendChild(span);
    }
    element.replaceChildren(line);
  }
}

