// @ts-check
//
// helpers.js: what the screen tests share. Not a test file itself (its
// name doesn't end ".test.js"), so node --test runs it only when a test
// imports it.

import assert from "node:assert/strict";

import { Terminal } from "../static/vt100/terminal.js";

/**
 * Makes a columns-by-rows terminal and gives it out, the host's bytes
 * written as a string (each character one byte).
 *
 * @param {number} columns
 * @param {number} rows
 * @param {string} out
 */
export function run(columns, rows, out) {
  const t = new Terminal(columns, rows);
  t.write(out);
  return t;
}

/**
 * Checks the screen's text: each row without trailing blanks.
 *
 * @param {Terminal} t
 * @param {...string} rows
 */
export function wantText(t, ...rows) {
  assert.equal(t.screen.text(), rows.join("\n"));
}

/**
 * Checks the cursor's position, counted from 1.
 *
 * @param {Terminal} t
 * @param {number} row
 * @param {number} col
 */
export function wantCursor(t, row, col) {
  assert.deepEqual(t.screen.cursor(), { row, col });
}

/**
 * The terminal's replies so far, as a string.
 *
 * @param {Terminal} t
 */
export function replies(t) {
  return String.fromCharCode(...t.takeReplies());
}
