// @ts-check
//
// The key encoder. The expected codes are copied by hand from the VT100
// User Guide's chapter 3 (the table each test names) and, for the
// LK201's keys, from the codes a VT220 sends (ESC [ n ~), never from a
// run; the cases are vtscreen's keys_test.go's.

import { test } from "node:test";
import assert from "node:assert/strict";

import { keyCode, keyNames, isKey, KeyError } from "../static/vt100/keys.js";
import { powerUpModes } from "../static/vt100/screen.js";
import { Terminal } from "../static/vt100/terminal.js";

/** @typedef {import("../static/vt100/screen.js").Modes} Modes */

/**
 * The power-up modes changed by some.
 *
 * @param {Partial<Modes>} some
 * @returns {Modes}
 */
function withModes(some) {
  return { ...powerUpModes(), ...some };
}

// The modes the tests use, each from power-up (ANSI, numeric keypad,
// cursor key mode reset, new line mode reset).
const ansiNumeric = powerUpModes();
const ansiAppl = withModes({ keypadApplication: true });
const ansiCKM = withModes({ keypadApplication: true, cursorKeys: true });
const ckmOnly = withModes({ cursorKeys: true });
const vt52Numeric = withModes({ ansi: false });
const vt52Appl = withModes({ ansi: false, keypadApplication: true });
const newLine = withModes({ newLine: true });

/**
 * Checks one key's code in one set of modes.
 *
 * @param {string} name
 * @param {Modes} m
 * @param {string} want
 */
function wantKey(name, m, want) {
  assert.equal(keyCode(name, m), want, `${name} in ${JSON.stringify(m)}`);
}

test("table 3-4: the function keys, the same in every mode but RETURN in LNM", () => {
  /** @type {[string, string][]} */
  const cases = [
    ["RETURN", "\r"],
    ["LINEFEED", "\n"],
    ["BACKSPACE", "\b"],
    ["TAB", "\t"],
    ["SPACE", " "],
    ["ESCAPE", "\x1b"],
    ["DELETE", "\x7f"],
  ];
  for (const [name, want] of cases) {
    for (const m of [ansiNumeric, ansiAppl, ansiCKM, vt52Numeric, vt52Appl]) {
      wantKey(name, m, want);
    }
  }
  wantKey("RETURN", newLine, "\r\n");
  wantKey("LINEFEED", newLine, "\n");
});

test("table 3-6: the cursor keys, DECCKM counting only with DECKPAM", () => {
  /** @type {[string, string, string, string][]} */
  const cases = [
    ["UP", "\x1bA", "\x1b[A", "\x1bOA"],
    ["DOWN", "\x1bB", "\x1b[B", "\x1bOB"],
    ["RIGHT", "\x1bC", "\x1b[C", "\x1bOC"],
    ["LEFT", "\x1bD", "\x1b[D", "\x1bOD"],
  ];
  for (const [name, vt52, reset, set] of cases) {
    wantKey(name, vt52Numeric, vt52);
    wantKey(name, vt52Appl, vt52);
    wantKey(name, ansiNumeric, reset);
    wantKey(name, ansiAppl, reset);
    wantKey(name, ckmOnly, reset);
    wantKey(name, ansiCKM, set);
  }
});

test("tables 3-7 and 3-8: the keypad in VT52 and ANSI, numeric and application", () => {
  /** @type {[string, string, string, string][]} */
  const cases = [
    ["KP0", "0", "\x1b?p", "\x1bOp"],
    ["KP1", "1", "\x1b?q", "\x1bOq"],
    ["KP2", "2", "\x1b?r", "\x1bOr"],
    ["KP3", "3", "\x1b?s", "\x1bOs"],
    ["KP4", "4", "\x1b?t", "\x1bOt"],
    ["KP5", "5", "\x1b?u", "\x1bOu"],
    ["KP6", "6", "\x1b?v", "\x1bOv"],
    ["KP7", "7", "\x1b?w", "\x1bOw"],
    ["KP8", "8", "\x1b?x", "\x1bOx"],
    ["KP9", "9", "\x1b?y", "\x1bOy"],
    ["KPMINUS", "-", "\x1b?m", "\x1bOm"],
    ["KPCOMMA", ",", "\x1b?l", "\x1bOl"],
    ["KPPERIOD", ".", "\x1b?n", "\x1bOn"],
    ["ENTER", "\r", "\x1b?M", "\x1bOM"],
  ];
  for (const [name, numeric, vt52A, ansiA] of cases) {
    wantKey(name, vt52Numeric, numeric);
    wantKey(name, ansiNumeric, numeric);
    wantKey(name, vt52Appl, vt52A);
    wantKey(name, ansiAppl, ansiA);
  }

  // ENTER in numeric mode is "same as RETURN key", new line mode
  // included; in application mode it is not.
  wantKey("ENTER", newLine, "\r\n");
  wantKey("ENTER", withModes({ newLine: true, keypadApplication: true }), "\x1bOM");

  /** @type {[string, string, string][]} */
  const pf = [
    ["PF1", "\x1bP", "\x1bOP"],
    ["PF2", "\x1bQ", "\x1bOQ"],
    ["PF3", "\x1bR", "\x1bOR"],
    ["PF4", "\x1bS", "\x1bOS"],
  ];
  for (const [name, vt52, ansi] of pf) {
    wantKey(name, vt52Numeric, vt52);
    wantKey(name, vt52Appl, vt52);
    wantKey(name, ansiNumeric, ansi);
    wantKey(name, ansiAppl, ansi);
  }
});

test("table 3-5: CTRL with each key, in either case", () => {
  for (let i = 0; i < 26; i++) {
    const upper = String.fromCharCode(0x41 + i);
    const want = String.fromCharCode(i + 1);
    wantKey("CTRL/" + upper, ansiNumeric, want);
    wantKey("ctrl/" + upper.toLowerCase(), vt52Appl, want);
  }
  /** @type {[string, string][]} */
  const others = [
    ["CTRL/SPACE", "\x00"],
    ["CTRL/@", "\x00"],
    ["CTRL/[", "\x1b"],
    ["CTRL/\\", "\x1c"],
    ["CTRL/]", "\x1d"],
    ["CTRL/~", "\x1e"],
    ["CTRL/^", "\x1e"],
    ["CTRL/?", "\x1f"],
    ["CTRL/_", "\x1f"],
  ];
  for (const [name, want] of others) {
    wantKey(name, ansiAppl, want);
  }
});

test("the LK201's keys send ESC [ n ~ whatever the modes", () => {
  /** @type {[string, string][]} */
  const cases = [
    ["FIND", "\x1b[1~"],
    ["INSERT", "\x1b[2~"],
    ["REMOVE", "\x1b[3~"],
    ["SELECT", "\x1b[4~"],
    ["PREV", "\x1b[5~"],
    ["NEXT", "\x1b[6~"],
    ["F6", "\x1b[17~"],
    ["F7", "\x1b[18~"],
    ["F8", "\x1b[19~"],
    ["F9", "\x1b[20~"],
    ["F10", "\x1b[21~"],
    ["F11", "\x1b[23~"],
    ["F12", "\x1b[24~"],
    ["F13", "\x1b[25~"],
    ["F14", "\x1b[26~"],
    ["HELP", "\x1b[28~"],
    ["DO", "\x1b[29~"],
    ["F17", "\x1b[31~"],
    ["F18", "\x1b[32~"],
    ["F19", "\x1b[33~"],
    ["F20", "\x1b[34~"],
  ];
  for (const [name, want] of cases) {
    for (const m of [ansiNumeric, ansiCKM, vt52Appl]) {
      wantKey(name, m, want);
    }
  }
});

test("the refusals: BREAK, and names that aren't keys", () => {
  assert.equal(keyCode("break", ansiNumeric), null);
  assert.ok(isKey("Break") && isKey("kp7") && isKey("CTRL/z"));
  for (const name of ["", "CTRL/", "CTRL/1", "CTRL/AB", "KP10", "F5", "GOLD", "PF5", "CTRL/RETURN"]) {
    assert.throws(
      () => keyCode(name, ansiNumeric),
      (err) => err instanceof KeyError && err.keyName === name,
      JSON.stringify(name),
    );
    assert.equal(isKey(name), false, JSON.stringify(name));
  }
});

test("keyNames: every name a key, sorted, with the counts expected", () => {
  // 7 function keys, BREAK, 4 cursor keys, 18 keypad keys, 21 LK201
  // keys, 26 CTRL letters, and 9 other CTRL keys.
  const names = keyNames();
  assert.equal(names.length, 7 + 1 + 4 + 18 + 21 + 26 + 9);
  assert.deepEqual([...names].sort(), names);
  for (const name of names) {
    assert.ok(isKey(name), name);
  }
});

test("a terminal's key follows the modes the host sets", () => {
  const t = new Terminal(80, 24);
  /** @param {string} name @param {string} want */
  const key = (name, want) => assert.equal(t.key(name), want, name);

  key("UP", "\x1b[A");
  key("KP7", "7");

  t.write("\x1b=\x1b[?1h");
  key("UP", "\x1bOA");
  key("KP7", "\x1bOw");

  t.write("\x1b>");
  key("UP", "\x1b[A"); // DECCKM still set, but counts only with DECKPAM
  key("KP7", "7");

  t.write("\x1b[?2l\x1b=");
  key("UP", "\x1bA");
  key("KP7", "\x1b?w");
  key("PF1", "\x1bP");

  t.write("\x1b[20h"); // LNM is an ANSI sequence: in VT52 mode it is text
  key("RETURN", "\r");
});
