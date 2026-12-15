// @ts-check
//
// bytelog.js: the bytes the page has received or sent, kept for the test
// hook (main.js's window.govaxTerminal), which tests and tools/look read
// to see what passed, and from which a terminal script's capture can be
// written (Phase 184).
//
// A long session would keep growing a copy of everything, so a ByteLog
// keeps only its last `keep` bytes (some more, since it drops whole
// chunks, as they came). Offsets still count from the session's first
// byte: a reader that asks for bytes already dropped is given what is
// kept, and told where that starts.
//
// This file touches no web page, so node tests it (jstest/bytelog.test.js).

/** Bytes kept, the oldest dropped first. */
export class ByteLog {
  /** @param {number} keep how many of the last bytes to keep, at least */
  constructor(keep) {
    /** @private */
    this.keep = keep;
    /** @private @type {Uint8Array[]} the chunks kept, oldest first */
    this.chunks = [];
    /** the offset of the first byte kept */
    this.start = 0;
    /** the offset after the last byte: every byte ever logged */
    this.end = 0;
  }

  /**
   * Logs bytes.
   *
   * @param {ArrayLike<number>} bytes
   */
  push(bytes) {
    if (bytes.length === 0) {
      return;
    }
    this.chunks.push(Uint8Array.from(bytes));
    this.end += bytes.length;
    while (this.chunks.length > 1 && this.end - this.start - this.chunks[0].length >= this.keep) {
      this.start += /** @type {Uint8Array} */ (this.chunks.shift()).length;
    }
  }

  /**
   * The bytes from offset `from` to the end, joined; from the first kept,
   * if `from` was dropped.
   *
   * @param {number} from
   * @returns {{bytes: Uint8Array, start: number}} the bytes, and the offset they start at
   */
  from(from) {
    const start = Math.min(Math.max(from, this.start), this.end);
    const out = new Uint8Array(this.end - start);
    let at = this.start;
    let n = 0;
    for (const chunk of this.chunks) {
      const skip = Math.max(start - at, 0);
      if (skip < chunk.length) {
        out.set(chunk.subarray(skip), n);
        n += chunk.length - skip;
      }
      at += chunk.length;
    }
    return { bytes: out, start };
  }
}
