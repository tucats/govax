// @ts-check
//
// Random input: whatever bytes the host sends, the terminal mustn't throw,
// put its cursor off the screen or past its line's width, or break its
// margins, and its rows keep their size. This is what internal/vtscreen's
// FuzzScreen checks of vtscreen; here the inputs come from a seeded
// generator, so a failure is the same on every run and names its seed.

import { test } from "node:test";
import assert from "node:assert/strict";

import { Terminal } from "../static/vt100/terminal.js";
import { picture, state } from "../static/vt100/picture.js";

/**
 * A small seeded random number generator (mulberry32): each call gives
 * a number from 0 up to 1, the same sequence for the same seed.
 *
 * @param {number} seed
 */
function generator(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/**
 * The pieces random streams are made of: bytes that start or continue
 * sequences, and whole sequences, so that most of what is generated
 * means something to the terminal rather than being plain text.
 */
const PIECES = [
  "\x1b", "\x1b[", "\x1b[?", "\x1b#", "\x1b(", "\x1b)", ";", "?", "0", "1", "2", "3",
  "5", "6", "7", "8", "9", "99", "132", "A", "B", "C", "D", "H", "J", "K", "M", "Y",
  "c", "f", "g", "h", "l", "m", "n", "q", "r", "x", "y", "Z", "=", ">", "<", "E", "F",
  "G", "I", "\r", "\n", "\b", "\t", "\x0e", "\x0f", "\x18", "\x1a", "\x07", "\x05",
  "\x9b", "\x84", "\x85", "\x88", "\x8d", "\x90", "\xe9", " ", "~", "_",
  "\x1b[?2l", "\x1b[?3h", "\x1b[?3l", "\x1b[?6h", "\x1b[?7l", "\x1b[2;4r", "\x1b#6",
  "\x1b#3", "\x1b#8", "\x1b7", "\x1b8", "\x1bc", "\x1b(0",
];

/**
 * Checks a terminal's invariants after input.
 *
 * @param {Terminal} t
 * @param {string} what the input, for the failure's message
 */
function check(t, what) {
  const s = t.screen;
  const { columns, rows } = s.size();
  const { row, col } = s.cursor();
  const where = `after ${JSON.stringify(what)}`;

  assert.ok(row >= 1 && row <= rows && col >= 1 && col <= columns, `cursor ${row},${col} off the screen ${where}`);
  assert.ok(col <= s.width(row - 1), `cursor ${row},${col} past its line's width ${where}`);

  const { top, bottom } = s.margins();
  assert.ok(top >= 1 && bottom <= rows && top < bottom, `margins ${top}-${bottom} ${where}`);

  assert.equal(s.grid.length, rows, `rows ${where}`);
  for (const line of s.grid) {
    assert.equal(line.chars.length, columns, `a row's width ${where}`);
    assert.equal(line.attrs.length, columns, `a row's renditions ${where}`);
  }
  assert.equal(s.text().split("\n").length, rows, `text lines ${where}`);
  assert.ok(s.tabs.length >= columns, `tab stops ${where}`);

  picture(s);
  state(t);
}

test("vtscreen's fuzz seeds", () => {
  for (const out of [
    "\x1b[2;4r\x1b[?6h\x1b[99;99H\x1b#6abcdefghijkl\x1bM\x1bD\x1b[?3h\x1b[?3l",
    "\x1b[?2l\x1bY\x7f\x7f\x1bI\x1b<\x9b6n\x1b[c",
    "\x1b7\x1b[?3h\x1b[1;132H\x1b[?3l\x1b8x",
    "0000\x1b#600\x1bD0000\x1bM", // the input that found Phase 165's item 11
  ]) {
    const t = new Terminal(20, 6);
    t.write(out);
    check(t, out);
  }
});

test("random streams keep the screen whole", () => {
  for (let seed = 1; seed <= 3000; seed++) {
    const rand = generator(seed);
    const sizes = [[20, 6], [80, 24], [3, 2], [132, 5]];
    const [columns, rows] = sizes[seed % sizes.length];
    const t = new Terminal(columns, rows);

    let out = "";
    const n = 1 + Math.floor(rand() * 80);
    for (let i = 0; i < n; i++) {
      // Mostly pieces; now and then any byte at all.
      out += rand() < 0.85
        ? PIECES[Math.floor(rand() * PIECES.length)]
        : String.fromCharCode(Math.floor(rand() * 256));
    }

    // Now and then the window changes size in the middle.
    const cut = Math.floor(rand() * out.length);
    t.write(out.slice(0, cut));
    if (rand() < 0.2) {
      t.resize(2 + Math.floor(rand() * 40), 2 + Math.floor(rand() * 10));
    }
    t.write(out.slice(cut));

    check(t, `seed ${seed}: ${out}`);
  }
});
