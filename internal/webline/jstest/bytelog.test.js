// @ts-check
//
// The page's log of bytes (static/bytelog.js): bytes read back from any
// offset, the oldest chunks dropped past the limit, offsets still counted
// from the first byte.

import { test } from "node:test";
import assert from "node:assert/strict";

import { ByteLog } from "../static/bytelog.js";

/** @param {string} s */
function bytes(s) {
  return Array.from(s, (c) => c.charCodeAt(0));
}

/** @param {Uint8Array} b */
function str(b) {
  return String.fromCharCode(...b);
}

test("bytes read back from an offset", () => {
  const log = new ByteLog(100);
  log.push(bytes("hello "));
  log.push(bytes("world"));
  log.push([]);
  assert.equal(log.end, 11);
  assert.equal(str(log.from(0).bytes), "hello world");
  assert.equal(str(log.from(4).bytes), "o world");
  assert.equal(str(log.from(6).bytes), "world");
  assert.equal(str(log.from(11).bytes), "");
  assert.equal(str(log.from(99).bytes), "");
  assert.equal(log.from(99).start, 11);
});

test("the oldest chunks are dropped past the limit", () => {
  const log = new ByteLog(10);
  log.push(bytes("aaaa")); // 0-3
  log.push(bytes("bbbb")); // 4-7
  log.push(bytes("cccc")); // 8-11: 12 bytes, and 8 without the first, under 10: all kept
  assert.equal(log.start, 0);
  log.push(bytes("dddd")); // 12-15: "aaaa" dropped (12 kept), "bbbb" not (8 would be under 10)
  assert.equal(log.start, 4);
  assert.equal(log.end, 16);
  // Asked from a dropped offset: what is kept, and where it starts.
  const r = log.from(0);
  assert.equal(str(r.bytes), "bbbbccccdddd");
  assert.equal(r.start, 4);
  assert.equal(str(log.from(10).bytes), "ccdddd");
});

test("a chunk larger than the limit is kept whole", () => {
  const log = new ByteLog(4);
  log.push(bytes("x"));
  log.push(bytes("0123456789"));
  assert.equal(log.start, 1);
  assert.equal(str(log.from(0).bytes), "0123456789");
});
