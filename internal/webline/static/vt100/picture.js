// @ts-check
//
// picture.js: a terminal's screen drawn as text.
//
// picture gives a screen in internal/vtscreen's Picture form, character
// for character: a heading with the size, the cursor, and the modes that
// matter to keys and layout; each row in full between bars, with its
// line size; then the renditions as runs of columns. Terminal scripts'
// captures show screens this way, and the cross-check compares the
// core's pictures with vtscreen's. For example:
//
//   SCREEN 80x24, cursor 3,1, keypad numeric, cursor keys normal
//      1 |The first line of the file                    ...|
//     24 | Buffer: MAIN                                 ...|
//        reverse: row 24, columns 1-80
//
// state gives what the picture leaves out: the pending wrap, the
// rendition and character sets in use, DECSC's saved cursor, every mode,
// the tab stops, the LEDs, and the bells. vtscreen's State gives the same
// text, so the cross-check compares everything, not only what shows.

import { Attr, LineSize } from "./screen.js";
import { Charset } from "./charsets.js";

/** @typedef {import("./screen.js").Screen} Screen */
/** @typedef {import("./screen.js").CursorState} CursorState */
/** @typedef {import("./terminal.js").Terminal} Terminal */

/** The renditions in the order the picture lists them, with their names. */
const RENDITIONS = [
  { attr: Attr.BOLD, name: "bold" },
  { attr: Attr.UNDERLINE, name: "underline" },
  { attr: Attr.BLINK, name: "blink" },
  { attr: Attr.REVERSE, name: "reverse" },
];

/**
 * The screen as text for people to read, in vtscreen's Picture form.
 *
 * @param {Screen} s
 * @returns {string}
 */
export function picture(s) {
  const out = [heading(s)];

  for (let r = 0; r < s.rows; r++) {
    let line = `${String(r + 1).padStart(4)} |${s.row(r + 1)}|`;
    switch (s.grid[r].size) {
      case LineSize.DOUBLE_WIDTH:
        line += " double width";
        break;
      case LineSize.DOUBLE_HEIGHT_TOP:
        line += " double height, top half";
        break;
      case LineSize.DOUBLE_HEIGHT_BOTTOM:
        line += " double height, bottom half";
        break;
    }
    out.push(line);
  }

  for (let r = 0; r < s.rows; r++) {
    for (const { attr, name } of RENDITIONS) {
      const list = runs(s, r, attr);
      if (list !== "") {
        out.push(`     ${name}: row ${r + 1}, columns ${list}`);
      }
    }
  }

  return out.join("\n");
}

/**
 * The picture's first line.
 *
 * @param {Screen} s
 */
function heading(s) {
  const { row, col } = s.cursor();
  const m = s.modes;
  const parts = [`SCREEN ${s.cols}x${s.rows}, cursor ${row},${col}`];

  parts.push(m.keypadApplication ? "keypad application" : "keypad numeric");
  parts.push(m.cursorKeys ? "cursor keys application" : "cursor keys normal");

  // The rest only when they differ from the power-up state.
  if (!m.ansi) {
    parts.push("VT52 mode");
  }
  if (s.top !== 0 || s.bottom !== s.rows - 1) {
    parts.push(`scrolling region ${s.top + 1}-${s.bottom + 1}`);
  }
  if (m.origin) {
    parts.push("origin mode");
  }
  if (!m.autowrap) {
    parts.push("no autowrap");
  }
  if (m.newLine) {
    parts.push("new line mode");
  }
  if (m.reverseScreen) {
    parts.push("reverse screen");
  }

  return parts.join(", ");
}

/**
 * The columns of row r (counted from 0) whose cells have attr, as runs
 * counted from 1: "1-5, 10, 12-14". Empty when there are none.
 *
 * @param {Screen} s
 * @param {number} r
 * @param {number} attr
 */
function runs(s, r, attr) {
  const parts = [];
  const attrs = s.grid[r].attrs;
  const width = s.width(r);

  for (let c = 0; c < width; ) {
    if ((attrs[c] & attr) === 0) {
      c++;
      continue;
    }
    const start = c;
    while (c < width && (attrs[c] & attr) !== 0) {
      c++;
    }
    parts.push(c - start === 1 ? `${start + 1}` : `${start + 1}-${c}`);
  }

  return parts.join(", ");
}

/**
 * A rendition's names, or "none".
 *
 * @param {number} attr
 */
function renditionNames(attr) {
  const names = RENDITIONS.filter((r) => (attr & r.attr) !== 0).map((r) => r.name);
  return names.length === 0 ? "none" : names.join(" ");
}

/**
 * A character set's name.
 *
 * @param {number} cs
 */
function charsetName(cs) {
  switch (cs) {
    case Charset.UK:
      return "UK";
    case Charset.SPECIAL_GRAPHICS:
      return "special graphics";
  }
  return "ASCII";
}

/**
 * A cursor state's rendition and character sets.
 *
 * @param {CursorState} c
 */
function cursorDetail(c) {
  return `rendition ${renditionNames(c.attr)}, G0 ${charsetName(c.g[0])}, ` +
    `G1 ${charsetName(c.g[1])}, using G${c.shift}`;
}

/**
 * The state the picture doesn't show, as lines of text, in the form
 * vtscreen's State gives:
 *
 *   STATE pending wrap no, rendition none, G0 ASCII, G1 ASCII, using G0
 *   saved cursor none
 *   modes ANSI DECAWM DECARM
 *   tab stops 9 17 25 ...
 *   LEDs none
 *   bells 0
 *
 * @param {Terminal} t
 * @returns {string}
 */
export function state(t) {
  const s = t.screen;
  const m = s.modes;
  const lines = [];

  lines.push(`STATE pending wrap ${s.pendingWrap ? "yes" : "no"}, ${cursorDetail(s.cur)}`);

  if (s.saved === null) {
    lines.push("saved cursor none");
  } else {
    lines.push(`saved cursor ${s.saved.row + 1},${s.saved.col + 1}, ${cursorDetail(s.saved)}`);
  }

  /** @type {[boolean, string][]} */
  const modes = [
    [m.ansi, "ANSI"],
    [m.cursorKeys, "DECCKM"],
    [m.keypadApplication, "DECKPAM"],
    [m.columns132, "DECCOLM"],
    [m.smoothScroll, "DECSCLM"],
    [m.reverseScreen, "DECSCNM"],
    [m.origin, "DECOM"],
    [m.autowrap, "DECAWM"],
    [m.autoRepeat, "DECARM"],
    [m.interlace, "DECINLM"],
    [m.newLine, "LNM"],
  ];
  const set = modes.filter(([on]) => on).map(([, name]) => name);
  lines.push(`modes ${set.length === 0 ? "none" : set.join(" ")}`);

  const stops = [];
  for (let c = 0; c < s.tabs.length; c++) {
    if (s.tabs[c]) {
      stops.push(c + 1);
    }
  }
  lines.push(`tab stops ${stops.length === 0 ? "none" : stops.join(" ")}`);

  const leds = [];
  t.leds.forEach((on, i) => {
    if (on) {
      leds.push(i + 1);
    }
  });
  lines.push(`LEDs ${leds.length === 0 ? "none" : leds.join(" ")}`);

  lines.push(`bells ${t.bells}`);

  return lines.join("\n");
}
