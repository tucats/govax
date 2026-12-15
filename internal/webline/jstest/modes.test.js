// @ts-check
//
// Modes, tab stops, renditions, line sizes, saving the cursor, the
// alignment pattern, reset, and resizing. Each expected screen is worked
// out by hand from the VT100 User Guide's chapter 3, the cases those of
// internal/vtscreen's screen_test.go (see screen.test.js).

import { test } from "node:test";
import assert from "node:assert/strict";

import { Attr, LineSize, powerUpModes } from "../static/vt100/screen.js";
import { Charset } from "../static/vt100/charsets.js";
import { run, wantText, wantCursor } from "./helpers.js";

test("DECAWM reset: characters at the right margin replace the one there", () => {
  const t = run(10, 3, "\x1b[?7l0123456789AB");
  wantText(t, "012345678B", "", "");
  wantCursor(t, 1, 10);
});

test("DECOM: lines count from the top margin, the cursor held in the region", () => {
  const t = run(10, 6, "\x1b[3;5r\x1b[?6h");
  wantCursor(t, 3, 1);

  t.write("\x1b[2;4H");
  wantCursor(t, 4, 4);

  t.write("\x1b[9;1H");
  wantCursor(t, 5, 1); // held at the bottom margin

  // Resetting the mode sends the cursor home, the screen's top left.
  t.write("\x1b[?6l");
  wantCursor(t, 1, 1);
});

test("tab stops: HTS and TBC", () => {
  // A stop set in column 4, and the one in column 9 cleared.
  let t = run(20, 2, "\x1b[1;4H\x1bH\x1b[1;9H\x1b[g\r\tA\tB");
  wantText(t, "   A            B", "");

  // All cleared: a tab goes to the right margin.
  t = run(20, 2, "\x1b[3g\tC");
  wantText(t, "                   C", "");

  // TBC's other values are ignored.
  t = run(20, 2, "\x1b[2g\tD");
  wantText(t, "        D", "");
});

test("SGR: renditions add up until 0; others ignored; in order", () => {
  const t = run(10, 2, "a\x1b[1mb\x1b[4;7mc\x1b[mD\x1b[5;31me\x1b[0;04;005mf\x1b[;7mg");
  const want = [
    0,
    Attr.BOLD,
    Attr.BOLD | Attr.UNDERLINE | Attr.REVERSE,
    0,
    Attr.BLINK,
    Attr.UNDERLINE | Attr.BLINK,
    Attr.REVERSE,
  ];
  want.forEach((a, i) => assert.equal(t.screen.cell(1, i + 1).attr, a, `column ${i + 1}`));

  // Erasing leaves blanks with no rendition.
  t.write("\x1b[7m\x1b[1;1H\x1b[K");
  assert.deepEqual(t.screen.cell(1, 1), { char: " ", attr: 0 });
});

test("DECSC and DECRC: the position and the rendition", () => {
  let t = run(10, 3, "\x1b[2;3H\x1b[1m\x1b7\x1b[m\x1b[H\x1b8q");
  wantText(t, "", "  q", "");
  wantCursor(t, 2, 4);
  assert.equal(t.screen.cell(2, 3).attr, Attr.BOLD);

  // Nothing saved: home, with the power-up rendition.
  t = run(10, 3, "\x1b[2;3H\x1b[7m\x1b8q");
  wantText(t, "q", "", "");
  assert.equal(t.screen.cell(1, 1).attr, 0);
});

test("SM and RM, ANSI and DEC private, and the keypad modes", () => {
  const t = run(80, 24, "\x1b[?1h\x1b=\x1b[?4;5;8;9h\x1b[20h");
  assert.deepEqual(t.screen.modes, {
    ...powerUpModes(),
    cursorKeys: true,
    keypadApplication: true,
    smoothScroll: true,
    reverseScreen: true,
    interlace: true,
    newLine: true,
  });

  t.write("\x1b[?1l\x1b>\x1b[?4;5;8;9l\x1b[20l\x1b[?0h\x1b[?99h");
  assert.deepEqual(t.screen.modes, { ...powerUpModes(), autoRepeat: false });
});

test("LNM: LF also returns the carriage", () => {
  wantText(run(10, 3, "\x1b[20hab\ncd"), "ab", "cd", "");
});

test("DECCOLM: 132 or 80 columns, the screen cleared, the margins reset, the cursor home", () => {
  const t = run(80, 24, "text\x1b[5;10r\x1b[10;10H\x1b[?3h");
  assert.equal(t.screen.size().columns, 132);
  assert.equal(t.screen.modes.columns132, true);
  wantCursor(t, 1, 1);
  assert.deepEqual(t.screen.margins(), { top: 1, bottom: 24 });
  assert.equal(t.screen.text().trim(), "");

  t.write("\x1b[1;132HZ");
  assert.equal(t.screen.cell(1, 132).char, "Z");

  t.write("\x1b[?3l");
  assert.equal(t.screen.size().columns, 80);
});

test("line sizes: DECDWL, DECDHL, DECSWL", () => {
  // A doubled line holds half the columns, loses what was past them, and
  // wraps at its half.
  const t = run(10, 3, "0123456789\x1b[1;8H\x1b#6");
  assert.equal(t.screen.lineSize(1), LineSize.DOUBLE_WIDTH);
  assert.equal(t.screen.row(1), "01234");
  wantCursor(t, 1, 5); // past the right margin: moved to it

  t.write("XY");
  wantText(t, "0123X", "Y", "");

  t.write("\x1b[1;1H\x1b#5");
  assert.equal(t.screen.row(1), "0123X     ");

  // Moving onto a doubled line past its right margin puts the cursor at
  // the margin.
  t.write("\x1b[1;1H\x1b#6\x1b[2;9H\x1bM");
  wantCursor(t, 1, 5);

  t.write("\x1b[2;9H\x1b[A");
  wantCursor(t, 1, 5);

  t.write("\x1b[2;1H\x1b#3\x1b[3;1H\x1b#4");
  assert.equal(t.screen.lineSize(2), LineSize.DOUBLE_HEIGHT_TOP);
  assert.equal(t.screen.lineSize(3), LineSize.DOUBLE_HEIGHT_BOTTOM);

  // ED's whole lines become single width.
  t.write("\x1b[2J");
  assert.equal(t.screen.lineSize(2), LineSize.SINGLE_WIDTH);
  assert.equal(t.screen.lineSize(3), LineSize.SINGLE_WIDTH);
});

test("DECALN fills the screen with E", () => {
  wantText(run(3, 2, "\x1b#8"), "EEE", "EEE");
});

test("RIS and DECTST: the power-up state", () => {
  let t = run(10, 4, "text\x1b[2;3r\x1b[?1h\x1b=\x1b[1m\x1b[3g\x1b7\x1b[1q\x1bc");
  wantText(t, "", "", "", "");
  wantCursor(t, 1, 1);
  assert.deepEqual(t.screen.modes, powerUpModes());
  assert.deepEqual(t.leds, [false, false, false, false]);
  assert.deepEqual(t.screen.margins(), { top: 1, bottom: 4 });

  // The tab stops and the rendition are back too.
  t.write("\tq");
  wantText(t, "        q", "", "", "");
  assert.equal(t.screen.cell(1, 9).attr, 0);

  t = run(10, 2, "x\x1b[?6h\x1b[2;0y");
  wantText(t, "", "");
  assert.deepEqual(t.screen.modes, powerUpModes());

  // DECTST with a first parameter other than 2 does nothing.
  t = run(10, 2, "x\x1b[?6h\x1b[1;0y");
  wantText(t, "x", "");
  assert.equal(t.screen.modes.origin, true);
});

test("DECLL: the LEDs", () => {
  const t = run(10, 2, "\x1b[1;3q");
  assert.deepEqual(t.leds, [true, false, true, false]);
  t.write("\x1b[q\x1b[4;9q");
  assert.deepEqual(t.leds, [false, false, false, true]);
});

test("resize: what fits stays, the margins the whole screen, the cursor kept on it", () => {
  const t = run(10, 4, "ab\r\ncd\r\nef\x1b[2;3r\x1b[4;9H");
  t.resize(5, 2);
  assert.deepEqual(t.screen.size(), { columns: 5, rows: 2 });
  wantText(t, "ab", "cd");
  wantCursor(t, 2, 5);
  assert.deepEqual(t.screen.margins(), { top: 1, bottom: 2 });

  // Larger again: the new cells are blank, and the last column takes
  // characters.
  t.resize(132, 50);
  wantText(t, "ab", "cd", ...new Array(48).fill(""));
  assert.equal(t.screen.modes.columns132, true);
  t.write("\x1b[50;132HZ");
  assert.equal(t.screen.cell(50, 132).char, "Z");

  // RIS keeps the new size.
  t.write("\x1bc");
  assert.deepEqual(t.screen.size(), { columns: 132, rows: 50 });
});

test("resize keeps DECSC's saved cursor on the screen", () => {
  const t = run(10, 5, "\x1b[5;10H\x1b7");
  t.resize(4, 3);
  t.write("\x1b8");
  wantCursor(t, 3, 4);
});

test("resize keeps the cursor within a doubled line's half of the new width", () => {
  // 41 columns hold 20 doubled characters. Found by random.test.js.
  const t = run(80, 24, "\x1b[1;80H\x1b#3");
  wantCursor(t, 1, 40);
  t.resize(41, 5);
  wantCursor(t, 1, 20);
});

test("DECRC twice: what is changed after the first doesn't reach the saved state", () => {
  // DECSC at 1,1 with no rendition; DECRC; bold and a move; DECRC again
  // must bring back 1,1 with no rendition.
  const t = run(10, 3, "\x1b7\x1b8\x1b[1m\x1b[2;2H\x1b8x");
  wantText(t, "x", "", "");
  assert.equal(t.screen.cell(1, 1).attr, 0);
});

test("softReset: the modes a new session expects, the text kept", () => {
  // EDT's kind of state: keypad and cursor keys in application mode, a
  // scrolling region, origin mode, the screen in reverse; "ab" written
  // at the region's line 2 (row 3); then a saved cursor, reverse video
  // and bold, G0 the special graphics, the LEDs lit, auto repeat off.
  const t = run(
    20,
    6,
    "\x1b=\x1b[?1h\x1b[2;4r\x1b[?6h\x1b[?5h\x1b[2;1Hab\x1b7\x1b[1;7m\x1b(0\x1b[1;2q\x1b[?8l",
  );
  t.softReset();
  const s = t.screen;
  assert.deepEqual(s.modes, powerUpModes());
  assert.deepEqual(s.margins(), { top: 1, bottom: 6 });
  assert.equal(s.cur.attr, 0);
  assert.deepEqual(s.cur.g, [Charset.ASCII, Charset.ASCII]);
  assert.equal(s.saved, null);
  assert.deepEqual(t.leds, [false, false, false, false]);
  // The text and the cursor stay where they were.
  wantText(t, "", "", "ab", "", "", "");
  wantCursor(t, 3, 3);
  // What is written now is plain ASCII.
  t.write("q");
  wantText(t, "", "", "abq", "", "", "");
  assert.equal(s.cell(3, 3).attr, 0);
});

test("softReset keeps DECCOLM's width", () => {
  const t = run(80, 6, "\x1b[?3h");
  t.softReset();
  assert.equal(t.screen.size().columns, 132);
  assert.equal(t.screen.modes.columns132, true);
});
