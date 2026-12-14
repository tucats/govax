// @ts-check
//
// The picture and the state dump, worked by hand: the picture's cases are
// vtscreen's TestPicture's, so the two give the same form.

import { test } from "node:test";
import assert from "node:assert/strict";

import { picture, state } from "../static/vt100/picture.js";
import { run } from "./helpers.js";

test("the picture: heading, rows between bars, line sizes, rendition runs", () => {
  const t = run(
    12,
    4,
    "\x1b[1;1H\x1b[7mMAIN\x1b[m  \x1b[1mb\x1b[m\x1b[1mold\x1b[m" +
      "\x1b[2;1H\x1b(0lqk\x1b(B" +
      "\x1b[3;1H\x1b#6wide" +
      "\x1b[4;1H\x1b[4mu\x1b[mx\x1b[4;5mu\x1b[m" +
      "\x1b[2;3r\x1b=\x1b[?1h\x1b[2;2H",
  );
  assert.equal(
    picture(t.screen),
    [
      "SCREEN 12x4, cursor 2,2, keypad application, cursor keys application, scrolling region 2-3",
      "   1 |MAIN  bold  |",
      "   2 |\u250c\u2500\u2510         |",
      "   3 |wide  | double width",
      "   4 |uxu         |",
      "     bold: row 1, columns 7-10",
      "     reverse: row 1, columns 1-4",
      "     underline: row 4, columns 1, 3",
      "     blink: row 4, columns 3",
    ].join("\n"),
  );
});

test("the heading lists the other modes only when they differ from power-up", () => {
  assert.equal(
    picture(run(10, 2, "\x1b[?2l").screen).split("\n")[0],
    "SCREEN 10x2, cursor 1,1, keypad numeric, cursor keys normal, VT52 mode",
  );
  assert.equal(
    picture(run(10, 2, "\x1b[?6h\x1b[?7l\x1b[20h\x1b[?5h").screen).split("\n")[0],
    "SCREEN 10x2, cursor 1,1, keypad numeric, cursor keys normal, origin mode, no autowrap, " +
      "new line mode, reverse screen",
  );
});

test("the line sizes' notes", () => {
  const lines = picture(run(4, 3, "\x1b#3\r\n\x1b#4\r\n\x1b#6").screen).split("\n");
  assert.deepEqual(lines.slice(1), [
    "   1 |  | double height, top half",
    "   2 |  | double height, bottom half",
    "   3 |  | double width",
  ]);
});

test("the state at power-up", () => {
  assert.equal(
    state(run(20, 2, "")),
    [
      "STATE pending wrap no, rendition none, G0 ASCII, G1 ASCII, using G0",
      "saved cursor none",
      "modes ANSI DECAWM DECARM",
      // Stops every eight columns of the 132 a VT100 can have: 9 to 129.
      "tab stops 9 17 25 33 41 49 57 65 73 81 89 97 105 113 121 129",
      "LEDs none",
      "bells 0",
    ].join("\n"),
  );
});

test("the state after the hidden parts change", () => {
  const t = run(
    20,
    3,
    "\x1b[2;5H\x1b[1;5m\x1b)0\x0e\x1b7\x1b[m\x0f\x1b(A" +
      "\x1b[3g\x1b[1;4H\x1bH\x1b[2;4q\x07\x07\x1b[?1;3;7h\x1b=\x1b[20h" +
      "\x1b[1;132Hx\x1b[?7h",
  );
  // DECCOLM (?3h) made the screen 132 columns wide, so x written in
  // column 132 leaves a wrap pending; ?7h sets autowrap, already set, and
  // the wrap stays.
  assert.equal(
    state(t),
    [
      "STATE pending wrap yes, rendition none, G0 UK, G1 special graphics, using G0",
      "saved cursor 2,5, rendition bold blink, G0 ASCII, G1 special graphics, using G1",
      "modes ANSI DECCKM DECKPAM DECCOLM DECAWM DECARM LNM",
      "tab stops 4",
      "LEDs 2 4",
      "bells 2",
    ].join("\n"),
  );
});
