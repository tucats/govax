// @ts-check
//
// Paste and copy (static/paste.js): a paste's bytes (line ends as CR,
// control characters dropped), its pace (CHUNK bytes each INTERVAL_MS,
// on a clock of the test's own), a paste ended by cancel, and a copy's
// trailing blanks dropped.

import { test } from "node:test";
import assert from "node:assert/strict";

import { CHUNK, INTERVAL_MS, Paster, copyText, pasteBytes } from "../static/paste.js";

/** @param {number[]} bytes */
function str(bytes) {
  return String.fromCharCode(...bytes);
}

test("a paste's bytes", () => {
  assert.equal(str(pasteBytes("dir\nshow time\r\ntype x\ry")), "dir\rshow time\rtype x\ry");
  // Tab stays; the other control characters, DEL, and C1 go.
  assert.equal(str(pasteBytes("a\tb\x19c\x1b[2Jd\x7fe\x85f\x03g")), "a\tbc[2Jdefg");
  // Latin-1 is a byte; beyond it, nothing.
  assert.equal(str(pasteBytes("caf\u00e9 \u2603!")), "caf\xe9 !");
  assert.equal(pasteBytes("").length, 0);
});

/** A clock for the Paster: timers run when the test advances it. */
class Clock {
  constructor() {
    this.now = 0;
    /** @type {{at: number, f: () => void, id: number}[]} */
    this.timers = [];
    this.nextId = 1;
  }

  /** @type {import("../static/paste.js").Timers} */
  get functions() {
    return {
      set: (f, ms) => {
        const id = this.nextId++;
        this.timers.push({ at: this.now + ms, f, id });
        return id;
      },
      clear: (id) => {
        this.timers = this.timers.filter((t) => t.id !== id);
      },
    };
  }

  /** @param {number} ms */
  advance(ms) {
    const end = this.now + ms;
    for (;;) {
      this.timers.sort((a, b) => a.at - b.at);
      const t = this.timers[0];
      if (t === undefined || t.at > end) {
        break;
      }
      this.timers.shift();
      this.now = t.at;
      t.f();
    }
    this.now = end;
  }
}

test("a paste is paced", () => {
  const clock = new Clock();
  /** @type {number[][]} */
  const sent = [];
  const p = new Paster((b) => sent.push(b), clock.functions);

  const text = "x".repeat(CHUNK * 2 + 44);
  p.paste(text);
  // The first chunk at once.
  assert.deepEqual(
    sent.map((c) => c.length),
    [CHUNK],
  );
  assert.equal(p.busy(), true);

  clock.advance(INTERVAL_MS - 1);
  assert.equal(sent.length, 1);
  clock.advance(1);
  assert.equal(sent.length, 2);
  clock.advance(INTERVAL_MS);
  assert.deepEqual(
    sent.map((c) => c.length),
    [CHUNK, CHUNK, 44],
  );
  assert.equal(p.busy(), false);
  assert.equal(str(sent.flat()), text);
});

test("a second paste goes after the first", () => {
  const clock = new Clock();
  /** @type {number[][]} */
  const sent = [];
  const p = new Paster((b) => sent.push(b), clock.functions);

  p.paste("a".repeat(CHUNK + 1));
  p.paste("bc");
  assert.equal(sent.length, 1);
  clock.advance(INTERVAL_MS);
  assert.equal(str(sent.flat()), "a".repeat(CHUNK + 1) + "bc");
  assert.equal(p.busy(), false);
});

test("cancel ends a paste", () => {
  const clock = new Clock();
  /** @type {number[][]} */
  const sent = [];
  const p = new Paster((b) => sent.push(b), clock.functions);

  p.paste("y".repeat(CHUNK * 5));
  assert.equal(p.cancel(), true);
  clock.advance(INTERVAL_MS * 10);
  assert.equal(sent.flat().length, CHUNK);
  assert.equal(p.busy(), false);
  assert.equal(p.cancel(), false);

  // A paste after it starts afresh.
  p.paste("z");
  assert.equal(str(sent.flat().slice(CHUNK)), "z");
});

test("a short text is sent at once", () => {
  const clock = new Clock();
  /** @type {number[][]} */
  const sent = [];
  const p = new Paster((b) => sent.push(b), clock.functions);
  p.paste("show time\n");
  assert.equal(str(sent.flat()), "show time\r");
  assert.equal(p.busy(), false);
  assert.equal(clock.timers.length, 0);
});

test("a copy's trailing blanks are dropped", () => {
  assert.equal(copyText("$ dir      \nDirectory X   \n\n   \nend"), "$ dir\nDirectory X\n\n\nend");
  assert.equal(copyText("  indented  \r\nnext"), "  indented\nnext");
});
