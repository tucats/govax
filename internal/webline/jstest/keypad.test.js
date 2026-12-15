// @ts-check
//
// The on-screen keypad's layout (static/keypad.js): a VT100's keypad,
// every key a VT100 key the core knows, laid out without overlaps as the
// guide's figure 3-3 shows it, with EDT's functions as EDT's keypad
// diagram names them (internal/bootdata/files/edthelp/keypad.hlp).

import { test } from "node:test";
import assert from "node:assert/strict";

import { ARROW_KEYS, CONTROL_KEYS, KEYPAD_KEYS, keypadNames } from "../static/keypad.js";
import { isKey } from "../static/vt100/keys.js";

test("every key is a VT100 key, once", () => {
  const names = keypadNames();
  for (const n of names) {
    assert.ok(isKey(n), `${n} isn't a key`);
  }
  assert.equal(new Set(names).size, names.length);
});

test("the keypad is a VT100's: 18 keys filling a 4 by 5 grid", () => {
  assert.equal(KEYPAD_KEYS.length, 18);
  /** @type {string[][]} */
  const grid = Array.from({ length: 5 }, () => Array(4).fill(""));
  for (const k of KEYPAD_KEYS) {
    for (let r = k.row; r < k.row + (k.rows ?? 1); r++) {
      for (let c = k.col; c < k.col + (k.cols ?? 1); c++) {
        assert.equal(grid[r - 1][c - 1], "", `${k.name} overlaps ${grid[r - 1][c - 1]}`);
        grid[r - 1][c - 1] = k.name;
      }
    }
  }
  assert.deepEqual(grid, [
    ["PF1", "PF2", "PF3", "PF4"],
    ["KP7", "KP8", "KP9", "KPMINUS"],
    ["KP4", "KP5", "KP6", "KPCOMMA"],
    ["KP1", "KP2", "KP3", "ENTER"],
    ["KP0", "KP0", "KPPERIOD", "ENTER"],
  ]);
});

test("EDT's names, as its keypad diagram has them", () => {
  /** @type {Record<string, [string, string]>} */
  const want = {
    PF1: ["GOLD", ""],
    PF2: ["HELP", ""],
    PF3: ["FNDNXT", "FIND"],
    PF4: ["DEL L", "UND L"],
    KP7: ["PAGE", "COMMAND"],
    KP8: ["SECT", "FILL"],
    KP9: ["APPEND", "REPLACE"],
    KPMINUS: ["DEL W", "UND W"],
    KP4: ["ADVANCE", "BOTTOM"],
    KP5: ["BACKUP", "TOP"],
    KP6: ["CUT", "PASTE"],
    KPCOMMA: ["DEL C", "UND C"],
    KP1: ["WORD", "CHNGCASE"],
    KP2: ["EOL", "DEL EOL"],
    KP3: ["CHAR", "SPECINS"],
    ENTER: ["ENTER", "SUBS"],
    KP0: ["LINE", "OPEN LINE"],
    KPPERIOD: ["SELECT", "RESET"],
  };
  for (const k of KEYPAD_KEYS) {
    assert.deepEqual([k.edt, k.gold], want[k.name], k.name);
  }
});

test("the arrows and the control keys", () => {
  assert.deepEqual(
    ARROW_KEYS.map((k) => k.name),
    ["UP", "DOWN", "LEFT", "RIGHT"],
  );
  // The control keys a browser keeps on Windows and Linux (Ctrl+T, Ctrl+W),
  // the ones VMS users reach for, and the VT100's own keys a laptop lacks.
  for (const name of ["CTRL/C", "CTRL/Y", "CTRL/T", "CTRL/W", "CTRL/Z", "BACKSPACE", "LINEFEED"]) {
    assert.ok(
      CONTROL_KEYS.some((k) => k.name === name),
      `no ${name} button`,
    );
  }
});
