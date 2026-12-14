// @ts-check
//
// The terminal's answers: DA, DECID, DSR, CPR, DECREQTPARM, and the
// answerback. The expected answers are the guide's (chapter 3's entry
// for each), with the values vtscreen chose where the guide gives a
// choice; the cases are vtscreen's TestReplies, with origin mode's CPR
// from its TestOriginMode.

import { test } from "node:test";
import assert from "node:assert/strict";

import { run, replies } from "./helpers.js";

test("DA, DECID, DSR, CPR, and DECREQTPARM", () => {
  /** @type {[string, string][]} */
  const cases = [
    ["\x1b[c", "\x1b[?1;2c"],
    ["\x1b[0c", "\x1b[?1;2c"],
    ["\x1b[1c", ""], // a DA with a parameter is a report, not a request
    ["\x1bZ", "\x1b[?1;2c"],
    ["\x1b[5n", "\x1b[0n"],
    ["\x1b[3;7H\x1b[6n", "\x1b[3;7R"],
    ["\x1b[7n", ""], // DSR asks nothing else
    ["\x1b[x", "\x1b[2;1;1;112;112;1;0x"],
    ["\x1b[1x", "\x1b[3;1;1;112;112;1;0x"],
    ["\x1b[2x", ""], // no request
    ["\x1b[c\x1b[5n", "\x1b[?1;2c\x1b[0n"],
  ];
  for (const [out, want] of cases) {
    const t = run(10, 5, out);
    assert.equal(replies(t), want, JSON.stringify(out));
    assert.equal(replies(t), "", "kept after takeReplies");
  }
});

test("CPR counts from the top margin in origin mode", () => {
  const t = run(10, 6, "\x1b[3;5r\x1b[?6h\x1b[9;1H\x1b[6n");
  assert.equal(replies(t), "\x1b[3;1R");
});

test("ENQ sends the answerback, empty unless set", () => {
  const t = run(10, 2, "\x05");
  assert.equal(replies(t), "");
  t.answerback = "GOVAX";
  t.write("a\x05b");
  assert.equal(replies(t), "GOVAX");
  assert.equal(t.screen.text(), "ab\n");
});
