// @ts-check
//
// paste.js: text pasted into the terminal, sent as typed keys, and text
// copied from its screen.
//
// A paste is typed, not dropped in at once: govax's terminal driver keeps
// what is typed ahead of a read in a buffer of limited size, and a long
// paste sent whole could overrun it while a program is busy. So a paste
// is sent CHUNK bytes at a time, one chunk each INTERVAL_MS (about four
// thousand characters a second). A key typed during a paste ends it, the
// rest unsent, and is sent at once: Ctrl/C stops a paste that has gone
// wrong.
//
// A line's end in the pasted text (LF, CR LF, or CR) is RETURN's CR, as
// typing the text would send. Other control characters are dropped: a
// text copied from a web page can hide them, and a hidden Ctrl/Y or ESC
// would act on the host as if typed. Tab stays.
//
// Copying is the browser's own (the screen is text in the page); the copy
// is tidied by copyText: each line's trailing blanks, which are only the
// screen's empty cells, are dropped.
//
// This file touches no web page (its timers are given to it), so node
// tests it (jstest/paste.test.js).

import { textBytes } from "./keyboard.js";

/** A paste's bytes sent at a time. */
export const CHUNK = 128;

/** The time between a paste's chunks. */
export const INTERVAL_MS = 30;

/**
 * The bytes a pasted text is sent as: line ends as CR, Tab kept, other
 * control characters dropped, and characters beyond Latin-1 (which a
 * VT100 can't send) dropped.
 *
 * @param {string} text
 * @returns {number[]}
 */
export function pasteBytes(text) {
  const lines = text.replace(/\r\n?|\n/g, "\r");
  // Keep CR and HT; drop the rest of C0, DEL, and C1.
  const clean = lines.replace(/[\x00-\x08\x0a-\x0c\x0e-\x1f\x7f-\x9f]/g, "");
  return textBytes(clean);
}

/**
 * A copied text tidied: each line without its trailing blanks.
 *
 * @param {string} text
 * @returns {string}
 */
export function copyText(text) {
  return text
    .split(/\r?\n/)
    .map((line) => line.replace(/[ \u00a0]+$/, ""))
    .join("\n");
}

/**
 * Timers, as the browser's setTimeout and clearTimeout (a test gives its
 * own).
 *
 * @typedef {object} Timers
 * @property {(f: () => void, ms: number) => number} set
 * @property {(id: number) => void} clear
 */

/** Sends pastes at a typist's pace. */
export class Paster {
  /**
   * @param {(bytes: number[]) => void} send sends bytes to the host
   * @param {Timers} [timers]
   */
  constructor(send, timers) {
    /** @private */
    this.send = send;
    /** @private */
    this.timers = timers ?? {
      set: (f, ms) => setTimeout(f, ms),
      clear: (id) => clearTimeout(id),
    };
    /** @private @type {number[]} what is still to be sent */
    this.pending = [];
    /** @private */
    this.timer = 0;
  }

  /**
   * Pastes text: its first chunk sent now, the rest paced. A paste made
   * while another is still being sent goes after it.
   *
   * @param {string} text
   */
  paste(text) {
    const bytes = pasteBytes(text);
    if (bytes.length === 0) {
      return;
    }
    const idle = this.pending.length === 0;
    for (const b of bytes) {
      this.pending.push(b);
    }
    if (idle) {
      this.next();
    }
  }

  /** @returns {boolean} whether a paste is still being sent */
  busy() {
    return this.pending.length > 0;
  }

  /**
   * Ends the paste being sent, its rest unsent.
   *
   * @returns {boolean} whether there was one
   */
  cancel() {
    const was = this.busy();
    this.pending = [];
    this.timers.clear(this.timer);
    this.timer = 0;
    return was;
  }

  /** @private Sends a chunk, and sets the timer for the next. */
  next() {
    this.timer = 0;
    const chunk = this.pending.splice(0, CHUNK);
    if (chunk.length > 0) {
      this.send(chunk);
    }
    if (this.pending.length > 0) {
      this.timer = this.timers.set(() => this.next(), INTERVAL_MS);
    }
  }
}
