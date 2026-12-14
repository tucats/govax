// @ts-check
//
// crosscheck.js: the JavaScript side of the cross-check between the web
// terminal's core and govax's internal/vtscreen
// (docs/planning/PHASE-181 - web emulator core.md, subtask 8).
// internal/webline's TestVT100CrossCheck runs it; it isn't a test file
// itself (its name doesn't end ".test.js").
//
//   node crosscheck.js streams FILE OUT
//
// reads FILE, a JSON object {"streams": [...]}, each stream
// {"columns": c, "rows": r, "steps": [...]}, each step either
// {"bytes": BASE64} (output from the host) or {"resize": [c, r]}. For each
// stream it makes a Terminal of the size given, carries out each step,
// and after each one writes a line of JSON to the file OUT:
// {"s": stream, "i": step, "p": picture, "t": state, "r": replies}, the
// replies as hexadecimal. The Go test does the same with vtscreen and
// compares the lines.
//
//   node crosscheck.js keys OUT
//
// writes to OUT one JSON object: "names", keyNames's list, and "codes",
// for each name and each of the sixteen combinations of DECANM, DECCKM,
// DECKPAM, and LNM, the key's code as hexadecimal ("BREAK" for BREAK's
// null), keyed "NAME/abcd", the four letters 0 or 1 for each mode in
// that order.
//
// The output goes to a file rather than to standard output, which node
// may write asynchronously to a pipe: a file is written as it is asked.

import { closeSync, openSync, readFileSync, writeSync } from "node:fs";
import process, { argv } from "node:process";

import { Terminal } from "../static/vt100/terminal.js";
import { picture, state } from "../static/vt100/picture.js";
import { keyCode, keyNames } from "../static/vt100/keys.js";
import { powerUpModes } from "../static/vt100/screen.js";

/**
 * Bytes, or a string of characters below U+0100, as hexadecimal.
 *
 * @param {ArrayLike<number> | string} b
 */
function hex(b) {
  let out = "";
  for (let i = 0; i < b.length; i++) {
    const v = typeof b === "string" ? b.charCodeAt(i) : b[i];
    out += v.toString(16).padStart(2, "0");
  }
  return out;
}

/**
 * Writes the lines, a block at a time: one write per line would be slow
 * for the hundreds of thousands a run can have.
 */
class Output {
  /** @param {string} file */
  constructor(file) {
    /** @type {string[]} */
    this.lines = [];
    this.fd = openSync(file, "w");
  }
  /** @param {object} value */
  line(value) {
    this.lines.push(JSON.stringify(value));
    if (this.lines.length >= 1000) {
      this.flush();
    }
  }
  flush() {
    if (this.lines.length > 0) {
      writeSync(this.fd, this.lines.join("\n") + "\n");
      this.lines = [];
    }
  }
  close() {
    this.flush();
    closeSync(this.fd);
  }
}

/**
 * @param {string} file
 * @param {string} outFile
 */
function streams(file, outFile) {
  const input = JSON.parse(readFileSync(file, "utf8"));
  const out = new Output(outFile);

  input.streams.forEach((/** @type {any} */ stream, /** @type {number} */ s) => {
    const t = new Terminal(stream.columns, stream.rows);
    stream.steps.forEach((/** @type {any} */ step, /** @type {number} */ i) => {
      if (step.resize) {
        t.resize(step.resize[0], step.resize[1]);
      } else {
        t.write(Buffer.from(step.bytes, "base64"));
      }
      out.line({ s, i, p: picture(t.screen), t: state(t), r: hex(t.takeReplies()) });
    });
  });

  out.close();
}

/** @param {string} outFile */
function keys(outFile) {
  const names = keyNames();
  /** @type {Record<string, string>} */
  const codes = {};

  for (const name of names) {
    for (let bits = 0; bits < 16; bits++) {
      const m = powerUpModes();
      m.ansi = (bits & 8) !== 0;
      m.cursorKeys = (bits & 4) !== 0;
      m.keypadApplication = (bits & 2) !== 0;
      m.newLine = (bits & 1) !== 0;
      const label = [8, 4, 2, 1].map((b) => ((bits & b) !== 0 ? "1" : "0")).join("");
      const code = keyCode(name, m);
      codes[`${name}/${label}`] = code === null ? "BREAK" : hex(code);
    }
  }

  const out = new Output(outFile);
  out.line({ names, codes });
  out.close();
}

switch (argv[2]) {
  case "streams":
    streams(argv[3], argv[4]);
    break;
  case "keys":
    keys(argv[3]);
    break;
  default:
    console.error("usage: node crosscheck.js streams FILE OUT | keys OUT");
    process.exitCode = 2;
}
