// @ts-check
//
// The parser's tests: each feeds bytes to a Parser whose handler records
// every call, and checks the calls and the state left. The expected calls
// are worked out from the VT100 User Guide's chapter 3 ("Control
// Characters", "Control Sequences") and the parser's documented choices.
//
// Run them with "node --test internal/webline/jstest/" (or through Go:
// internal/webline's TestVT100Core).

import { test } from "node:test";
import assert from "node:assert/strict";

import { Parser, State, MAX_PARAM } from "../static/vt100/parser.js";

/**
 * A handler that records each call as a short string, so a test can
 * compare a list.
 */
class Recorder {
  constructor() {
    /** @type {string[]} */
    this.calls = [];
    this.inVT52 = false;
  }
  /** @param {number} b */
  print(b) {
    this.calls.push(`print ${String.fromCharCode(b)}`);
  }
  /** @param {number} b */
  control(b) {
    this.calls.push(`control ${b.toString(16)}`);
  }
  /** @param {string} inter @param {number} final */
  esc(inter, final) {
    this.calls.push(`esc ${JSON.stringify(inter)} ${String.fromCharCode(final)}`);
  }
  /** @param {string} marker @param {number[]} params @param {number} final */
  csi(marker, params, final) {
    this.calls.push(`csi ${JSON.stringify(marker)} [${params.join(",")}] ${String.fromCharCode(final)}`);
  }
  /** @param {number} final */
  vt52(final) {
    this.calls.push(`vt52 ${String.fromCharCode(final)}`);
  }
  /** @param {number} line @param {number} column */
  vt52Position(line, column) {
    this.calls.push(`vt52Position ${line} ${column}`);
  }
  vt52Mode() {
    return this.inVT52;
  }
}

/**
 * Feeds text (each character's code a byte) to a new parser.
 *
 * @param {string} text
 * @param {boolean} [vt52] whether the handler is in VT52 mode
 */
function parse(text, vt52 = false) {
  const r = new Recorder();
  r.inVT52 = vt52;
  const p = new Parser(r);
  p.write(Array.from(text, (c) => c.charCodeAt(0)));
  return { calls: r.calls, state: p.state };
}

test("printable characters are printed, between sequences", () => {
  const { calls, state } = parse("Ab ~");
  assert.deepEqual(calls, ["print A", "print b", "print  ", "print ~"]);
  assert.equal(state, State.GROUND);
});

test("bytes 0xA0 to 0xFF are printed too", () => {
  const { calls } = parse("\xa0\xe9\xff");
  assert.deepEqual(calls, ["print \xa0", "print \xe9", "print \xff"]);
});

test("control characters go to the handler, DEL among them", () => {
  const { calls } = parse("\x07\x08\x09\x0a\x0d\x0e\x0f\x00\x7f");
  assert.deepEqual(calls, [
    "control 7", "control 8", "control 9", "control a", "control d",
    "control e", "control f", "control 0", "control 7f",
  ]);
});

test("each state, as a control sequence is read", () => {
  const r = new Recorder();
  const p = new Parser(r);
  assert.equal(p.state, State.GROUND);
  p.put(0x1b);
  assert.equal(p.state, State.ESCAPE);
  p.put(0x5b); // [
  assert.equal(p.state, State.CSI);
  p.put(0x31); // 1
  assert.equal(p.state, State.CSI);
  p.put(0x48); // H
  assert.equal(p.state, State.GROUND);
  assert.deepEqual(r.calls, ['csi "" [1] H']);
});

test("an escape sequence with no intermediate", () => {
  assert.deepEqual(parse("\x1b7\x1bD\x1bc").calls, ['esc "" 7', 'esc "" D', 'esc "" c']);
});

test("an escape sequence with intermediates (SCS, DECDWL)", () => {
  const { calls, state } = parse("\x1b(0\x1b#6\x1b( !B");
  assert.deepEqual(calls, ['esc "(" 0', 'esc "#" 6', 'esc "( !" B']);
  assert.equal(state, State.GROUND);
});

test("the intermediate state lasts until the final character", () => {
  const r = new Recorder();
  const p = new Parser(r);
  p.write([0x1b, 0x28]);
  assert.equal(p.state, State.ESC_INTER);
  p.put(0x42);
  assert.equal(p.state, State.GROUND);
});

test("a control sequence's parameters, defaults left out as 0", () => {
  assert.deepEqual(parse("\x1b[H\x1b[;5H\x1b[12;H\x1b[1;2;3m\x1b[;m").calls, [
    'csi "" [] H',
    'csi "" [0,5] H',
    'csi "" [12] H',
    'csi "" [1,2,3] m',
    'csi "" [0] m',
  ]);
});

test("leading zeros, and a parameter's cap", () => {
  assert.deepEqual(parse("\x1b[007A").calls, ['csi "" [7] A']);
  assert.deepEqual(parse("\x1b[99999999999999999999B").calls, [`csi "" [${MAX_PARAM}] B`]);
});

test("a private marker, only as the first byte", () => {
  assert.deepEqual(parse("\x1b[?1;7h\x1b[>c").calls, ['csi "?" [1,7] h', 'csi ">" [] c']);
});

test("forms no VT100 sequence has are read to their end and ignored", () => {
  // A marker after a parameter, a second marker, a colon, an
  // intermediate: each sequence is dropped and the next byte is printed.
  const { calls, state } = parse("\x1b[1?hA\x1b[??hB\x1b[1:2mC\x1b[1 qD");
  assert.deepEqual(calls, ["print A", "print B", "print C", "print D"]);
  assert.equal(state, State.GROUND);
});

test("a control character inside a sequence acts, and the sequence goes on", () => {
  // The guide: "If a control character is received within a sequence,
  // the terminal performs the function and then continues".
  assert.deepEqual(parse("\x1b[1\x0d2;\x083H").calls, ["control d", "control 8", 'csi "" [12,3] H']);
  assert.deepEqual(parse("\x1b(\x0a0").calls, ["control a", 'esc "(" 0']);
  assert.deepEqual(parse("\x1b\x07D").calls, ["control 7", 'esc "" D']);
});

test("ESC inside a sequence starts a new one", () => {
  assert.deepEqual(parse("\x1b[12\x1b[3A").calls, ['csi "" [3] A']);
  assert.deepEqual(parse("\x1b(\x1bM").calls, ['esc "" M']);
  assert.equal(parse("\x1b[5\x1b").state, State.ESCAPE);
});

test("CAN and SUB end a sequence, which isn't carried out", () => {
  const { calls, state } = parse("\x1b[12\x18A\x1b(\x1aB");
  assert.deepEqual(calls, ["control 18", "print A", "control 1a", "print B"]);
  assert.equal(state, State.GROUND);
  // Between sequences they go to the handler too (it shows the error
  // character either way).
  assert.deepEqual(parse("\x18").calls, ["control 18"]);
});

test("8-bit controls: CSI, IND, NEL, HTS, RI as their ESC forms", () => {
  assert.deepEqual(parse("\x9b2J\x84\x85\x88\x8d").calls, [
    'csi "" [2] J', 'esc "" D', 'esc "" E', 'esc "" H', 'esc "" M',
  ]);
});

test("other 8-bit controls are ignored, and abandon a sequence", () => {
  const { calls, state } = parse("\x1b[1\x90A\x80\x9fB");
  assert.deepEqual(calls, ["print A", "print B"]);
  assert.equal(state, State.GROUND);
});

test("a byte above 0x9F ends a control sequence as its final", () => {
  assert.deepEqual(parse("\x1b[1\xe9").calls, ['csi "" [1] \xe9']);
});

test("VT52 mode: ESC and one character, with no control sequences", () => {
  const { calls, state } = parse("\x1bA\x1b[\x1bH\x1b<", true);
  assert.deepEqual(calls, ["vt52 A", "vt52 [", "vt52 H", "vt52 <"]);
  assert.equal(state, State.GROUND);
});

test("VT52 mode: ESC Y with its line and column, as received", () => {
  const r = new Recorder();
  r.inVT52 = true;
  const p = new Parser(r);
  p.write([0x1b, 0x59]);
  assert.equal(p.state, State.VT52_LINE);
  p.put(0x25);
  assert.equal(p.state, State.VT52_COLUMN);
  p.put(0x2a);
  assert.equal(p.state, State.GROUND);
  assert.deepEqual(r.calls, ["vt52Position 37 42"]);
});

test("VT52 mode: a control character inside ESC Y acts, and ESC Y goes on", () => {
  assert.deepEqual(parse("\x1bY\x0d !", true).calls, ["control d", "vt52Position 32 33"]);
});

test("the 8-bit CSI is still a control sequence in VT52 mode", () => {
  assert.deepEqual(parse("\x9b2J", true).calls, ['csi "" [2] J']);
});

test("reset abandons a sequence", () => {
  const r = new Recorder();
  const p = new Parser(r);
  p.write([0x1b, 0x5b, 0x31]);
  p.reset();
  p.put(0x41);
  assert.deepEqual(r.calls, ["print A"]);
});
