// @ts-check
//
// The scrollback (static/scrollback.js) and the core's part in it
// (Screen.scrolledOff): which lines leave the screen and are kept, the
// limit and the oldest dropped, the view's place as lines arrive, and the
// scroll bar's and the wheel's arithmetic. Each expected line and number
// is worked out by hand from what the host wrote.

import { test } from "node:test";
import assert from "node:assert/strict";

import {
  MAX_SCROLLBACK,
  MIN_THUMB,
  Scrollback,
  offsetForThumb,
  thumb,
  wheelLines,
} from "../static/scrollback.js";
import { Terminal } from "../static/vt100/terminal.js";
import { LineSize, Row } from "../static/vt100/screen.js";
import { keptWidth, viewRow } from "../static/render.js";

/**
 * A terminal whose scrolled-off lines go to a scrollback of limit lines.
 *
 * @param {number} columns
 * @param {number} rows
 * @param {number} limit
 */
function withScrollback(columns, rows, limit) {
  const t = new Terminal(columns, rows);
  const sb = new Scrollback(limit);
  t.screen.scrolledOff = (row) => sb.push(row);
  return { t, sb };
}

/**
 * The kept lines' text, oldest first, without trailing blanks.
 *
 * @param {Scrollback} sb
 */
function kept(sb) {
  return Array.from({ length: sb.length }, (_, i) => sb.line(i).chars.join("").trimEnd());
}

/**
 * A row holding text.
 *
 * @param {string} text
 */
function rowOf(text) {
  const r = new Row(10);
  [...text].forEach((ch, i) => (r.chars[i] = ch));
  return r;
}

test("lines that scroll off the top of the screen are kept, oldest first", () => {
  const { t, sb } = withScrollback(10, 3, 100);
  // Five lines on a three-line screen: "1" and "2" scroll off.
  t.write("1\r\n2\r\n3\r\n4\r\n5");
  assert.deepEqual(kept(sb), ["1", "2"]);
  assert.equal(t.screen.text(), "3\n4\n5");
  assert.equal(sb.offset, 0);
});

test("a line kept keeps its renditions and its size", () => {
  const { t, sb } = withScrollback(10, 2, 100);
  t.write("\x1b#6\x1b[1mBIG\x1b[m\r\n\r\n");
  assert.equal(sb.length, 1);
  const row = sb.line(0);
  assert.equal(row.size, LineSize.DOUBLE_WIDTH);
  assert.equal(row.chars.slice(0, 3).join(""), "BIG");
  assert.notEqual(row.attrs[0], 0);
  // It is no longer the screen's: writing on the screen leaves it alone.
  t.write("\x1b[Hxxxx");
  assert.equal(sb.line(0).chars.slice(0, 3).join(""), "BIG");
});

test("a scrolling region smaller than the screen keeps nothing", () => {
  // EDT's way: a region between status lines, its lines scrolled by
  // index at the region's bottom. They are redrawn, not leaving.
  const { t, sb } = withScrollback(10, 5, 100);
  t.write("\x1b[1;4r\x1b[4;1Ha\nb\nc\n");
  assert.equal(sb.length, 0);
  // A region from line 2 to the bottom keeps nothing either.
  t.write("\x1b[2;5r\x1b[5;1H\n\n");
  assert.equal(sb.length, 0);
  // The whole screen again: what leaves the top is kept.
  t.write("\x1b[r\x1b[5;1H\n");
  assert.equal(sb.length, 1);
});

test("reverse index, erasing, and clearing keep nothing", () => {
  const { t, sb } = withScrollback(10, 3, 100);
  t.write("1\r\n2\r\n3\x1b[H\x1bM\x1bM\x1b[2J\x1b[K\x1bc");
  assert.equal(sb.length, 0);
});

test("the limit: the oldest lines are dropped", () => {
  const { t, sb } = withScrollback(10, 2, 3);
  t.write("a\r\nb\r\nc\r\nd\r\ne\r\nf");
  // a to d left the screen (e and f are on it); the last three are kept.
  assert.deepEqual(kept(sb), ["b", "c", "d"]);
  assert.equal(sb.length, 3);
  assert.equal(sb.limit, 3);
});

test("a limit of 0 keeps nothing", () => {
  const { t, sb } = withScrollback(10, 2, 0);
  t.write("a\r\nb\r\nc\r\nd");
  assert.equal(sb.length, 0);
  assert.equal(sb.scrollBy(5), false);
  assert.equal(sb.offset, 0);
});

test("a smaller limit drops the oldest; a larger keeps what there is", () => {
  const sb = new Scrollback(5);
  for (const s of ["a", "b", "c", "d", "e"]) {
    sb.push(rowOf(s));
  }
  sb.scrollTo(4);
  sb.setLimit(2);
  assert.deepEqual(kept(sb), ["d", "e"]);
  assert.equal(sb.offset, 2); // held within what is kept
  sb.setLimit(4);
  assert.deepEqual(kept(sb), ["d", "e"]);
  sb.push(rowOf("f"));
  sb.push(rowOf("g"));
  sb.push(rowOf("h"));
  assert.deepEqual(kept(sb), ["e", "f", "g", "h"]);
  sb.setLimit(0);
  assert.equal(sb.length, 0);
  assert.equal(sb.offset, 0);
});

test("the limit is held between 0 and MAX_SCROLLBACK", () => {
  assert.equal(new Scrollback(-3).limit, 0);
  assert.equal(new Scrollback(MAX_SCROLLBACK + 1).limit, MAX_SCROLLBACK);
  assert.equal(new Scrollback(NaN).limit, 0);
  assert.equal(new Scrollback(12.7).limit, 12);
});

test("the ring wraps many times and still gives the last lines in order", () => {
  const sb = new Scrollback(7);
  for (let i = 0; i < 100; i++) {
    sb.push(rowOf(String(i)));
  }
  assert.deepEqual(kept(sb), ["93", "94", "95", "96", "97", "98", "99"]);
  assert.throws(() => sb.line(7), RangeError);
  assert.throws(() => sb.line(-1), RangeError);
});

test("clear forgets every line and brings the view back", () => {
  const sb = new Scrollback(5);
  sb.push(rowOf("a"));
  sb.push(rowOf("b"));
  sb.scrollTo(2);
  sb.clear();
  assert.equal(sb.length, 0);
  assert.equal(sb.offset, 0);
  assert.equal(sb.limit, 5);
  sb.push(rowOf("c"));
  assert.deepEqual(kept(sb), ["c"]);
});

test("the view: scrolled within what is kept", () => {
  const sb = new Scrollback(10);
  for (const s of ["a", "b", "c", "d"]) {
    sb.push(rowOf(s));
  }
  assert.equal(sb.scrollBy(3), true);
  assert.equal(sb.offset, 3);
  assert.equal(sb.scrollBy(10), true);
  assert.equal(sb.offset, 4); // no further than the oldest
  assert.equal(sb.scrollBy(1), false);
  assert.equal(sb.scrollBy(-2), true);
  assert.equal(sb.offset, 2);
  assert.equal(sb.scrollTo(-5), true);
  assert.equal(sb.offset, 0); // no further than the screen
  assert.equal(sb.scrollTo(0), false);
});

test("lines arriving while the view is back leave it on what it showed", () => {
  const sb = new Scrollback(4);
  for (const s of ["a", "b", "c"]) {
    sb.push(rowOf(s));
  }
  sb.scrollTo(2); // the view's top line is "b"
  sb.push(rowOf("d"));
  assert.equal(sb.offset, 3);
  assert.equal(kept(sb)[sb.length - sb.offset], "b");
  // At the limit, the oldest goes; the view stays on "b" while it can.
  sb.push(rowOf("e"));
  assert.deepEqual(kept(sb), ["b", "c", "d", "e"]);
  assert.equal(sb.offset, 4);
  assert.equal(kept(sb)[sb.length - sb.offset], "b");
  // "b" goes too: the view is on the oldest there is.
  sb.push(rowOf("f"));
  assert.equal(sb.offset, 4);
  // At the screen, lines arriving leave the view at the screen.
  sb.scrollTo(0);
  sb.push(rowOf("g"));
  assert.equal(sb.offset, 0);
});

test("the view's rows: kept lines above the screen's", () => {
  // Three rows on the screen, five lines kept, the view two back: the
  // last two kept lines, then the screen's first.
  assert.deepEqual(viewRow(0, 2, 5), { kept: 3 });
  assert.deepEqual(viewRow(1, 2, 5), { kept: 4 });
  assert.deepEqual(viewRow(2, 2, 5), { screen: 0 });
  // At the screen, every row is the screen's.
  assert.deepEqual(viewRow(0, 0, 5), { screen: 0 });
  // Further back than the screen is high: every row kept.
  assert.deepEqual(viewRow(0, 5, 5), { kept: 0 });
  assert.deepEqual(viewRow(2, 5, 5), { kept: 2 });
});

test("a kept line is drawn as wide as it was, or as the screen is now", () => {
  const r = new Row(132);
  assert.equal(keptWidth(r, 80), 80);
  assert.equal(keptWidth(new Row(80), 132), 80);
  r.size = LineSize.DOUBLE_WIDTH;
  assert.equal(keptWidth(r, 80), 40);
  r.size = LineSize.DOUBLE_HEIGHT_TOP;
  assert.equal(keptWidth(r, 132), 66);
});

test("the thumb: the screen's share of the lines, placed as the view is", () => {
  // Nothing kept: the whole track.
  assert.deepEqual(thumb(400, 24, 0, 0), { top: 0, height: 400 });
  // 20 rows and 60 kept: a quarter of the track (100 of 400), 300 pixels
  // to travel; at the screen it is at the bottom, at the oldest line at
  // the top, halfway back halfway.
  assert.deepEqual(thumb(400, 20, 60, 0), { top: 300, height: 100 });
  assert.deepEqual(thumb(400, 20, 60, 60), { top: 0, height: 100 });
  assert.deepEqual(thumb(400, 20, 60, 30), { top: 150, height: 100 });
  // Many lines: never smaller than a finger's width.
  assert.equal(thumb(400, 24, 10000, 0).height, MIN_THUMB);
  assert.equal(thumb(400, 24, 10000, 0).top, 400 - MIN_THUMB);
  // A track with no height draws nothing.
  assert.deepEqual(thumb(0, 24, 5, 0), { top: 0, height: 0 });
});

test("a dragged thumb's place is the view's", () => {
  // The track above: 300 pixels of travel over 60 lines, 5 a line.
  assert.equal(offsetForThumb(300, 400, 20, 60), 0);
  assert.equal(offsetForThumb(0, 400, 20, 60), 60);
  assert.equal(offsetForThumb(150, 400, 20, 60), 30);
  assert.equal(offsetForThumb(296, 400, 20, 60), 1);
  // Beyond the ends, held at them.
  assert.equal(offsetForThumb(-50, 400, 20, 60), 60);
  assert.equal(offsetForThumb(999, 400, 20, 60), 0);
  // Nothing kept, or nowhere to travel: the screen.
  assert.equal(offsetForThumb(10, 400, 20, 0), 0);
  assert.equal(offsetForThumb(10, 20, 24, 5), 0);
  // The two agree at every line.
  for (let offset = 0; offset <= 76; offset++) {
    assert.equal(offsetForThumb(thumb(400, 24, 76, offset).top, 400, 24, 76), offset);
  }
});

test("the wheel: pixels, lines, and pages to lines, a trackpad's turns added up", () => {
  // A wheel's notch toward the person (deltaY negative) is back.
  assert.deepEqual(wheelLines(-54, 0, 0, 18, 24), { lines: 3, carry: 0 });
  assert.deepEqual(wheelLines(54, 0, 0, 18, 24), { lines: -3, carry: 0 });
  // Lines and pages (a page a screenful less one line).
  assert.deepEqual(wheelLines(-2, 1, 0, 18, 24), { lines: 2, carry: 0 });
  assert.deepEqual(wheelLines(1, 2, 0, 18, 24), { lines: -23, carry: 0 });
  // A trackpad's small turns: 4 pixels at a time, a line at the fifth.
  let carry = 0;
  let lines = 0;
  for (let i = 0; i < 5; i++) {
    const w = wheelLines(-4, 0, carry, 18, 24);
    carry = w.carry;
    lines += w.lines;
  }
  assert.equal(lines, 1);
  assert.equal(carry, 2);
});
