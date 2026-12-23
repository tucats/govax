// @ts-check
//
// scrollback.js: the lines that have scrolled off the top of the screen,
// kept so the person at the terminal can scroll back to them, as a host
// terminal window (macOS's Terminal, xterm) keeps them.
//
// A VT100 keeps nothing that leaves its screen; this is the page's, not
// the terminal's. The core hands over each line that scrolls off the top
// of the whole screen (Screen.scrolledOff); the Scrollback keeps the last
// `limit` of them, the oldest dropped first, and nothing at all when the
// limit is 0. They are kept in the page's memory only: never stored,
// never sent, gone when the page is closed (or cleared from the
// settings, on a shared browser).
//
// The Scrollback also knows where the view is: `offset` lines above the
// live screen, 0 when the screen shows what the host wrote last. While
// the view is back, new lines arriving move it on with them, so what the
// person is reading stays put, as in Terminal.
//
// The thumb functions are the scroll bar's arithmetic: where its thumb
// is and how large, and the offset a point on its track stands for.
//
// This file touches no web page, so node tests it
// (jstest/scrollback.test.js); main.js joins it to the screen and the
// scroll bar.

/** The most lines the settings allow, and the default. */
export const MAX_SCROLLBACK = 10000;
export const DEFAULT_SCROLLBACK = 1000;

/**
 * What the Scrollback keeps of a line: the screen's Row (screen.js),
 * which it is given and keeps as it is.
 *
 * @typedef {import("./vt100/screen.js").Row} Row
 */

/** The lines scrolled off the screen, and the view's place among them. */
export class Scrollback {
  /** @param {number} limit the most lines kept; 0 keeps none */
  constructor(limit) {
    /** @private @type {(Row | undefined)[]} a ring of `limit` slots */
    this.ring = [];
    /** @private the oldest line's slot */
    this.start = 0;
    /** @private how many lines are kept */
    this.count = 0;
    /** @private */
    this.max = 0;
    /** how many lines above the live screen the view is: 0 is the screen itself */
    this.offset = 0;
    this.setLimit(limit);
  }

  /** @returns {number} the most lines kept */
  get limit() {
    return this.max;
  }

  /** @returns {number} how many lines are kept */
  get length() {
    return this.count;
  }

  /**
   * Changes how many lines are kept: a smaller limit drops the oldest
   * lines, a larger one keeps the lines there are and room for more.
   *
   * @param {number} limit
   */
  setLimit(limit) {
    limit = Math.min(Math.max(Math.floor(limit) || 0, 0), MAX_SCROLLBACK);
    const keep = Math.min(this.count, limit);
    /** @type {(Row | undefined)[]} */
    const ring = new Array(limit);
    for (let i = 0; i < keep; i++) {
      ring[i] = this.line(this.count - keep + i);
    }
    this.ring = ring;
    this.start = 0;
    this.count = keep;
    this.max = limit;
    this.offset = Math.min(this.offset, keep);
  }

  /**
   * Keeps a line that scrolled off the screen, dropping the oldest when
   * the limit is reached. A view that is back moves on a line, so it
   * shows what it showed (unless it was on the oldest line, now gone).
   *
   * @param {Row} row
   */
  push(row) {
    if (this.max === 0) {
      return;
    }
    if (this.count < this.max) {
      this.ring[(this.start + this.count) % this.max] = row;
      this.count++;
    } else {
      this.ring[this.start] = row;
      this.start = (this.start + 1) % this.max;
    }
    if (this.offset > 0) {
      this.offset = Math.min(this.offset + 1, this.count);
    }
  }

  /**
   * A kept line: 0 is the oldest, length - 1 the one that left the
   * screen last.
   *
   * @param {number} i
   * @returns {Row}
   */
  line(i) {
    if (i < 0 || i >= this.count) {
      throw new RangeError(`no scrollback line ${i} of ${this.count}`);
    }
    return /** @type {Row} */ (this.ring[(this.start + i) % this.max]);
  }

  /** Forgets every line kept, and the view goes back to the screen. */
  clear() {
    this.ring = new Array(this.max);
    this.start = 0;
    this.count = 0;
    this.offset = 0;
  }

  /**
   * Moves the view: lines > 0 back (up, toward older lines), < 0 forward,
   * no further than the oldest line or the screen.
   *
   * @param {number} lines
   * @returns {boolean} whether the view moved
   */
  scrollBy(lines) {
    return this.scrollTo(this.offset + lines);
  }

  /**
   * Puts the view offset lines above the screen, within what is kept.
   *
   * @param {number} offset
   * @returns {boolean} whether the view moved
   */
  scrollTo(offset) {
    const to = Math.min(Math.max(Math.round(offset), 0), this.count);
    if (to === this.offset) {
      return false;
    }
    this.offset = to;
    return true;
  }
}

/** The smallest thumb, in pixels, however many lines are kept: one a finger can hold. */
export const MIN_THUMB = 24;

/**
 * The scroll bar's thumb: its top and height in pixels on a track of
 * trackHeight. Its height is the screen's share of all the lines (the
 * screen's and the scrollback's), and its place is the view's: at the
 * bottom for the live screen, at the top for the oldest line. With
 * nothing kept the thumb fills the track.
 *
 * @param {number} trackHeight
 * @param {number} rows the screen's rows
 * @param {number} length the lines kept
 * @param {number} offset the view's place (Scrollback.offset)
 * @returns {{top: number, height: number}}
 */
export function thumb(trackHeight, rows, length, offset) {
  if (length <= 0 || trackHeight <= 0) {
    return { top: 0, height: Math.max(trackHeight, 0) };
  }
  const height = Math.min(Math.max((trackHeight * rows) / (rows + length), MIN_THUMB), trackHeight);
  const travel = trackHeight - height;
  return { top: (travel * (length - offset)) / length, height };
}

/**
 * The view's place for a thumb whose top is at y on the track (a drag):
 * the inverse of thumb, held within what is kept.
 *
 * @param {number} y the thumb's top, in pixels from the track's top
 * @param {number} trackHeight
 * @param {number} rows
 * @param {number} length
 * @returns {number} the offset, a whole number of lines
 */
export function offsetForThumb(y, trackHeight, rows, length) {
  if (length <= 0) {
    return 0;
  }
  const { height } = thumb(trackHeight, rows, length, 0);
  const travel = trackHeight - height;
  if (travel <= 0) {
    return 0;
  }
  const fraction = Math.min(Math.max(y / travel, 0), 1);
  return Math.round(length - fraction * length);
}

/**
 * How many lines a wheel's turn scrolls, from a WheelEvent's deltaY and
 * deltaMode (0 pixels, 1 lines, 2 pages), with the pixels left over
 * from earlier turns, so a trackpad's many small deltas add up to lines
 * as one large one would. Positive is back (up): the wheel turned toward
 * the person, deltaY negative.
 *
 * @param {number} deltaY
 * @param {number} deltaMode
 * @param {number} carry pixels left over from the last turn
 * @param {number} lineHeight a line's height in pixels
 * @param {number} rows the screen's rows (a page's lines)
 * @returns {{lines: number, carry: number}} the lines to scroll, and the pixels left
 */
export function wheelLines(deltaY, deltaMode, carry, lineHeight, rows) {
  let pixels;
  switch (deltaMode) {
    case 1:
      pixels = deltaY * lineHeight;
      break;
    case 2:
      pixels = deltaY * lineHeight * Math.max(rows - 1, 1);
      break;
    default:
      pixels = deltaY;
  }
  const total = carry - pixels;
  const lines = Math.trunc(total / lineHeight);
  return { lines, carry: total - lines * lineHeight };
}
