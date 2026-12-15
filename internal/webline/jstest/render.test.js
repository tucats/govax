// @ts-check
//
// The page's drawing (static/render.js): a row split into runs of one
// rendition, the cursor's cell a run of its own, and the key that says
// whether a row must be drawn again. The Renderer itself needs a page,
// and webline's browser tests draw with it; these are the parts that
// don't. Each expected run is worked out by hand from what the host
// wrote.

import { test } from "node:test";
import assert from "node:assert/strict";

import { renditionClasses, rowKey, rowRuns } from "../static/render.js";
import { Attr, LineSize } from "../static/vt100/screen.js";
import { run } from "./helpers.js";

/**
 * A row's runs as [text, attr, cursor] triples, for a short comparison.
 *
 * @param {import("../static/vt100/terminal.js").Terminal} t
 * @param {number} r the row, counted from 1
 * @param {number} cursorCol the cursor's column, counted from 0, or -1
 */
function runs(t, r, cursorCol = -1) {
  const s = t.screen;
  return rowRuns(s.grid[r - 1], s.width(r - 1), cursorCol).map((x) => [x.text, x.attr, x.cursor]);
}

test("a plain row is one run", () => {
  const t = run(10, 2, "hello");
  assert.deepEqual(runs(t, 1), [["hello     ", 0, false]]);
});

test("a run for each change of rendition", () => {
  // "ab" plain, "cd" bold and reverse, "e" underlined, the rest blank.
  const t = run(8, 2, "ab\x1b[1;7mcd\x1b[0;4me\x1b[m");
  assert.deepEqual(runs(t, 1), [
    ["ab", 0, false],
    ["cd", Attr.BOLD | Attr.REVERSE, false],
    ["e", Attr.UNDERLINE, false],
    ["   ", 0, false],
  ]);
});

test("the cursor's cell is a run of its own", () => {
  const t = run(6, 2, "abcdef");
  assert.deepEqual(runs(t, 1, 2), [
    ["ab", 0, false],
    ["c", 0, true],
    ["def", 0, false],
  ]);
  // At either end of the row.
  assert.deepEqual(runs(t, 1, 0), [
    ["a", 0, true],
    ["bcdef", 0, false],
  ]);
  assert.deepEqual(runs(t, 1, 5), [
    ["abcde", 0, false],
    ["f", 0, true],
  ]);
});

test("the cursor within a run of another rendition", () => {
  const t = run(6, 2, "\x1b[7mabc\x1b[m");
  assert.deepEqual(runs(t, 1, 1), [
    ["a", Attr.REVERSE, false],
    ["b", Attr.REVERSE, true],
    ["c", Attr.REVERSE, false],
    ["   ", 0, false],
  ]);
});

test("a doubled line's runs are half the columns", () => {
  // DECDWL on a 10-column screen: five characters, drawn twice as wide.
  const t = run(10, 2, "\x1b#6wide!");
  assert.equal(t.screen.lineSize(1), LineSize.DOUBLE_WIDTH);
  assert.deepEqual(runs(t, 1), [["wide!", 0, false]]);
});

test("the special graphics set is drawn as Unicode", () => {
  // ESC ( 0: G0 the special graphics set; l q k are a box's top.
  const t = run(4, 2, "\x1b(0lqk\x1b(B");
  assert.deepEqual(runs(t, 1), [["\u250c\u2500\u2510 ", 0, false]]);
});

test("rendition classes", () => {
  assert.equal(renditionClasses(0), "");
  assert.equal(renditionClasses(Attr.BOLD), "b");
  assert.equal(renditionClasses(Attr.BOLD | Attr.UNDERLINE | Attr.BLINK | Attr.REVERSE), "b u k r");
  assert.equal(renditionClasses(Attr.BLINK | Attr.REVERSE), "k r");
});

test("a row's key changes with whatever changes its look", () => {
  const t = run(6, 3, "abc");
  const s = t.screen;
  const key = () => rowKey(s.grid[0], s.width(0), -1);

  const plain = key();
  assert.equal(rowKey(s.grid[1], s.width(1), -1), rowKey(s.grid[2], s.width(2), -1));

  // A character.
  t.write("\x1b[1;2HX");
  const changed = key();
  assert.notEqual(changed, plain);

  // A rendition alone: the same character written bold.
  t.write("\x1b[1;2H\x1b[1mX\x1b[m");
  assert.notEqual(key(), changed);
  const bold = key();

  // The line's size.
  t.write("\x1b[1;1H\x1b#6");
  assert.notEqual(key(), bold);

  // The cursor's column, with nothing else changed.
  assert.notEqual(rowKey(s.grid[1], s.width(1), 0), rowKey(s.grid[1], s.width(1), -1));
  assert.notEqual(rowKey(s.grid[1], s.width(1), 0), rowKey(s.grid[1], s.width(1), 1));
});

test("a row's key is the same for the same look", () => {
  const t = run(6, 3, "abc\r\nabc");
  const s = t.screen;
  assert.equal(rowKey(s.grid[0], s.width(0), 1), rowKey(s.grid[1], s.width(1), 1));
});
