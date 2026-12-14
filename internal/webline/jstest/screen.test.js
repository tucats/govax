// @ts-check
//
// The screen's tests: writing, the control characters, moving,
// scrolling, the scrolling region, and erasing. Each expected screen is
// worked out by hand from the VT100 User Guide's chapter 3 (the section
// each test names), never copied from a run; they are the cases of
// internal/vtscreen's screen_test.go, which were worked the same way, so
// that both models meet the same expectations. Most use a small screen,
// so the expected rows are short to write.

import { test } from "node:test";
import assert from "node:assert/strict";

import { powerUpModes } from "../static/vt100/screen.js";
import { run, wantText, wantCursor } from "./helpers.js";

test("power-up: blank, home, the whole screen the region, ANSI mode with autowrap", () => {
  const t = run(80, 24, "");
  assert.deepEqual(t.screen.size(), { columns: 80, rows: 24 });
  wantCursor(t, 1, 1);
  assert.deepEqual(t.screen.margins(), { top: 1, bottom: 24 });
  assert.deepEqual(t.screen.modes, powerUpModes());
  assert.equal(t.screen.text(), "\n".repeat(23));
});

test("a screen is at least 2 by 2", () => {
  assert.deepEqual(run(0, 1, "").screen.size(), { columns: 2, rows: 2 });
});

test("autowrap: the 11th character on a 10-column line wraps", () => {
  // The 10th leaves the cursor in the last column.
  let t = run(10, 3, "0123456789");
  wantText(t, "0123456789", "", "");
  wantCursor(t, 1, 10);

  t.write("AB");
  wantText(t, "0123456789", "AB", "");
  wantCursor(t, 2, 3);

  // A carriage return cancels the pending wrap: the next character
  // replaces the first on the same line.
  t = run(10, 3, "0123456789\rX");
  wantText(t, "X123456789", "", "");
  wantCursor(t, 1, 2);

  // A wrap on the last line scrolls the screen up.
  t = run(4, 2, "\x1b[2;1Habcdef");
  wantText(t, "abcd", "ef");
  wantCursor(t, 2, 3);
});

test("control characters (table 3-10)", () => {
  // BS stops at the left margin; HT goes to the next stop (every eight
  // columns at power-up), or to the right margin; CR to the left margin.
  let t = run(20, 3, "\bab\bX\tY\tZ\rC");
  wantText(t, "CX      Y       Z", "", "");
  wantCursor(t, 1, 2);

  // LF, VT, and FF each move down a line without returning.
  t = run(10, 4, "a\nb\vc\fd");
  wantText(t, "a", " b", "  c", "   d");

  // NUL, DEL, ENQ, and the unused controls do nothing; BEL is counted.
  t = run(10, 2, "a\x00\x7f\x05\x01\x07b");
  wantText(t, "ab", "");
  assert.equal(t.bells, 1);
});

test("scrolling: LF and IND at the bottom margin, RI at the top, NEL", () => {
  let t = run(5, 3, "1\r\n2\r\n3\r\n4");
  wantText(t, "2", "3", "4");
  wantCursor(t, 3, 2);

  // RI at the top line scrolls down, a blank line coming in at the top.
  t = run(5, 3, "1\r\n2\r\n3\x1b[H\x1bMx");
  wantText(t, "x", "1", "2");

  // NEL is a carriage return and an index; IND keeps the column.
  t = run(5, 3, "ab\x1bDc\x1bEd");
  wantText(t, "ab", "  c", "d");
});

test("the scrolling region: DECSTBM", () => {
  const t = run(5, 5, "A\r\nB\r\nC\r\nD\r\nE\x1b[2;4r");
  wantCursor(t, 1, 1);
  assert.deepEqual(t.screen.margins(), { top: 2, bottom: 4 });

  // An LF on the bottom margin scrolls lines 2 to 4 only.
  t.write("\x1b[4;1H\nx");
  wantText(t, "A", "C", "D", "x", "E");

  // RI on the top margin scrolls them down.
  t.write("\x1b[2;1H\x1bMy");
  wantText(t, "A", "y", "C", "D", "E");

  // Below the region, an LF on the last line doesn't scroll.
  t.write("\x1b[5;1H\n\nz");
  wantText(t, "A", "y", "C", "D", "z");

  // Top not above bottom: ignored, the cursor left where it was.
  t.write("\x1b[3;3H\x1b[4;4r");
  assert.deepEqual(t.screen.margins(), { top: 2, bottom: 4 });
  wantCursor(t, 3, 3);

  // No parameters: the whole screen again.
  t.write("\x1b[r");
  assert.deepEqual(t.screen.margins(), { top: 1, bottom: 5 });
});

test("cursor movement: CUU, CUD, CUF, CUB, CUP, HVP", () => {
  /** @type {[string, number, number][]} */
  const cases = [
    ["\x1b[3;4H", 3, 4],
    ["\x1b[3;4f", 3, 4], // HVP is CUP
    ["\x1b[H", 1, 1], // no parameters: home
    ["\x1b[0;0H", 1, 1], // 0 is the default, 1
    ["\x1b[;5H", 1, 5], // the line left out
    ["\x1b[99;99H", 5, 10], // clamped to the screen
    ["\x1b[3;4H\x1b[A", 2, 4], // CUU's default, 1
    ["\x1b[3;4H\x1b[0A", 2, 4], // a parameter of 0 is 1
    ["\x1b[3;4H\x1b[9A", 1, 4], // stops at the top margin
    ["\x1b[3;4H\x1b[2B", 5, 4], // CUD
    ["\x1b[3;4H\x1b[9B", 5, 4], // stops at the bottom margin
    ["\x1b[3;4H\x1b[3C", 3, 7], // CUF
    ["\x1b[3;4H\x1b[99C", 3, 10], // stops at the right margin
    ["\x1b[3;4H\x1b[2D", 3, 2], // CUB
    ["\x1b[3;4H\x1b[99D", 3, 1], // stops at the left margin
    ["\x1b[003;0004H", 3, 4], // leading zeroes are ignored
  ];
  for (const [out, row, col] of cases) {
    assert.deepEqual(run(10, 5, out).screen.cursor(), { row, col }, JSON.stringify(out));
  }

  // With a region of lines 2 to 4: CUU and CUD stop at its margins from
  // inside it, and at the screen's edge from outside it.
  const region = "\x1b[2;4r";
  /** @type {[string, number, number][]} */
  const inRegion = [
    [region + "\x1b[3;1H\x1b[9A", 2, 1],
    [region + "\x1b[3;1H\x1b[9B", 4, 1],
    [region + "\x1b[1;1H\x1b[9B", 4, 1], // from above, it stops at the bottom margin
    [region + "\x1b[5;1H\x1b[9A", 2, 1], // from below, at the top margin
    [region + "\x1b[1;1H\x1b[A", 1, 1],
    [region + "\x1b[5;1H\x1b[B", 5, 1],
  ];
  for (const [out, row, col] of inRegion) {
    assert.deepEqual(run(10, 5, out).screen.cursor(), { row, col }, JSON.stringify(out));
  }
});

test("erasing: ED and EL with each parameter; the cursor doesn't move", () => {
  const fill = "abcde\r\nfghij\r\nklmno\x1b[2;3H"; // the cursor on the "h"
  /** @type {[string, string[]][]} */
  const cases = [
    ["\x1b[J", ["abcde", "fg", ""]],
    ["\x1b[0J", ["abcde", "fg", ""]],
    ["\x1b[1J", ["", "   ij", "klmno"]],
    ["\x1b[2J", ["", "", ""]],
    ["\x1b[K", ["abcde", "fg", "klmno"]],
    ["\x1b[1K", ["abcde", "   ij", "klmno"]],
    ["\x1b[2K", ["abcde", "", "klmno"]],
    ["\x1b[5J", ["abcde", "fghij", "klmno"]], // other values: nothing
  ];
  for (const [seq, rows] of cases) {
    const t = run(5, 3, fill + seq);
    wantText(t, ...rows);
    wantCursor(t, 2, 3);
  }
});

test("embedded controls: a control acts in a sequence; ESC restarts; CAN and SUB end it", () => {
  // BS inside ESC [ 2 C: the cursor goes back one, then forward two.
  let t = run(10, 2, "abc\x1b[2\bCX");
  wantText(t, "abc X", "");

  // ESC inside a sequence abandons it: ESC [ 3 is lost, ESC [ 1 C acts.
  t = run(10, 2, "\x1b[3\x1b[1CY");
  wantText(t, " Y", "");

  // CAN: the sequence is not carried out; the error character shows, and
  // the rest is text.
  t = run(10, 2, "\x1b[2\x18C");
  wantText(t, "\u2592C", "");

  t = run(10, 2, "a\x1aB");
  wantText(t, "a\u2592B", "");
});

test("sequences a VT100 doesn't have are read to their end and do nothing", () => {
  for (const out of [
    "\x1b[>5h", // another private marker
    "\x1b[1?h", // a marker after a parameter
    "\x1b[1 q", // an intermediate
    "\x1b[1:2m", // a colon
    "\x1b[5S", // a final the VT100 hasn't
    "\x1b%G", // an escape sequence it hasn't
    "\x1b(%5", // two intermediates
    "\x1b[?1;2;3J", // a private ED
  ]) {
    const t = run(10, 2, "a" + out + "b");
    wantText(t, "ab", "");
    assert.deepEqual(t.screen.modes, powerUpModes(), JSON.stringify(out));
  }
});
