// @ts-check
//
// Character sets (SCS, SO, SI, table 3-9) and VT52 mode (DECANM and the
// guide's "Valid VT52 Mode Control Sequences"). Each expected screen is
// worked out by hand from the VT100 User Guide's chapter 3, the cases
// those of internal/vtscreen's screen_test.go (see screen.test.js).

import { test } from "node:test";
import assert from "node:assert/strict";

import { Charset, charsetFor, translate } from "../static/vt100/charsets.js";
import { Attr } from "../static/vt100/screen.js";
import { run, wantText, wantCursor, replies } from "./helpers.js";

test("SCS, SO, SI, and table 3-9", () => {
  /** @type {[string, string][]} */
  const cases = [
    ["\x1b(0lqk\r\nx x\r\nmqj", "\u250c\u2500\u2510\n\u2502 \u2502\n\u2514\u2500\u2518"],
    [
      "\x1b(0_`afgjklmnopqrstuvwxyz{|}~",
      " \u25c6\u2592\u00b0\u00b1\u2518\u2510\u250c\u2514\u253c\u23ba\u23bb\u2500\u23bc\u23bd" +
        "\u251c\u2524\u2534\u252c\u2502\u2264\u2265\u03c0\u2260\u00a3\u00b7",
    ],
    ["\x1b(0ABC^\x1b(BAB", "ABC^AB"], // only 137 to 176 octal change
    ["\x1b(A#3\x1b(B#", "\u00a33#"], // the UK set's one difference
    ["\x1b)0aq\x0eaq\x0faq", "aq\u2592\u2500aq"], // G1 by SO, G0 again by SI
    ["\x1b(1q\x1b(2q", "q\u2500"], // the alternate ROM sets
    ["\x1b(Zq", "q"], // an unknown set changes nothing
  ];
  for (const [out, want] of cases) {
    assert.equal(run(30, 3, out).screen.text().replace(/\n+$/, ""), want, JSON.stringify(out));
  }
});

test("table 3-9's codes the guide names, and the sets' finals", () => {
  // Spot checks against the table's own rows, apart from the list above.
  assert.equal(translate(Charset.SPECIAL_GRAPHICS, 0x6a), "\u2518"); // 152, lower-right corner
  assert.equal(translate(Charset.SPECIAL_GRAPHICS, 0x7e), "\u00b7"); // 176, centered dot
  assert.equal(translate(Charset.SPECIAL_GRAPHICS, 0x5e), "^"); // 136, unchanged
  assert.equal(translate(Charset.UK, 0x24), "$"); // only "#" differs
  assert.equal(translate(Charset.SPECIAL_GRAPHICS, 0xe9), "\u00e9"); // Latin-1 in any set
  assert.equal(charsetFor(0x42), Charset.ASCII);
  assert.equal(charsetFor(0x41), Charset.UK);
  assert.equal(charsetFor(0x30), Charset.SPECIAL_GRAPHICS);
  assert.equal(charsetFor(0x5a), null);
});

test("DECSC saves the character sets with the position and rendition; DECRC restores them", () => {
  let t = run(10, 3, "\x1b[2;3H\x1b[1m\x1b(0\x1b7\x1b[m\x1b(B\x1b[H\x1b8q");
  wantText(t, "", "  \u2500", "");
  wantCursor(t, 2, 4);
  assert.equal(t.screen.cell(2, 3).attr, Attr.BOLD);

  // The shift (SO) is saved too, and a set designated after DECSC
  // doesn't reach the saved state.
  t = run(10, 3, "\x1b)0\x0e\x1b7\x0f\x1b)B\x1b8q");
  wantText(t, "\u2500", "", "");

  // Nothing saved: the power-up set.
  t = run(10, 3, "\x1b(0\x1b8q");
  wantText(t, "q", "", "");
});

test("RIS puts the character sets back", () => {
  const t = run(10, 2, "\x1b(0\x1b)0\x0e\x1bcq");
  wantText(t, "q", "");
});

test("VT52 mode: DECANM reset, and ESC Y's line and column", () => {
  // ESC Y line column, each plus 37 octal: line 3, column 6.
  const t = run(10, 5, "\x1b[?2l\x1bY\x22\x25X");
  wantText(t, "", "", "     X", "", "");
  assert.equal(t.screen.modes.ansi, false);

  // In VT52 mode an ANSI sequence isn't read: ESC [ is a VT52 ESC with
  // an unknown final, and the rest is text.
  t.write("\x1bH\x1b[2J");
  wantText(t, "2J", "", "     X", "", "");
});

test("VT52 mode: the cursor moves, graphics, identify, and the keypad", () => {
  const t = run(10, 4, "\x1b[?2labc\x1bD\x1bD\x1bBd\x1bAe\x1bCf\x1bFq\x1bGq\x1b=\x1bZ");
  wantText(t, "abe f\u2500q", " d", "", "");
  assert.equal(replies(t), "\x1b/Z");
  assert.equal(t.screen.modes.keypadApplication, true);
  t.write("\x1b>");
  assert.equal(t.screen.modes.keypadApplication, false);
});

test("VT52 mode: home, reverse line feed, and erasing", () => {
  // ESC H home, ESC I a reverse line feed at the top (a scroll down),
  // ESC Y to line 2, ESC K erasing it, ESC Y to line 1 column 2, and ESC
  // J erasing to the end of the screen.
  const t = run(10, 3, "\x1b[?2la\r\nb\r\nc\x1bH\x1bIX\x1bY\x21\x20\x1bK");
  wantText(t, "X", "", "b");
  t.write("\x1bY\x20\x21\x1bJ");
  wantText(t, "X", "", "");
});

test("VT52 mode: ESC Y beyond the screen stops at its edge", () => {
  const t = run(10, 5, "\x1b[?2l\x1bY\x7e\x7eZ");
  wantCursor(t, 5, 10);
  wantText(t, "", "", "", "", "         Z");
});

test("VT52 mode: ESC < goes back to ANSI mode", () => {
  wantText(run(10, 2, "\x1b[?2l\x1b<\x1b[1;3HZ"), "  Z", "");
});

test("bytes beyond the VT100's 7 bits: C1 controls and Latin-1", () => {
  // CSI 2;3 H, then NEL to line 3, IND there scrolling up, RI back to
  // line 2, and 0x90 (DCS) ignored.
  wantText(run(10, 3, "a\x9b2;3Hb\x85c\x84d\x8de\x90f\xe9"), "  b", "c ef\u00e9", " d");
  wantText(run(10, 3, "\xe9t\xe9"), "\u00e9t\u00e9", "", "");
});
