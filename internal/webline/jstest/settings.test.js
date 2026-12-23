// @ts-check
//
// The page's settings (static/settings.js): kept in a storage, read back
// checked, the defaults wherever what was kept is missing, of the wrong
// kind, or out of range, and nothing thrown when the browser keeps no
// storage.

import { test } from "node:test";
import assert from "node:assert/strict";

import {
  MAX_ANSWERBACK,
  MAX_ANSWERBACK_TEXT,
  MAX_FONT_SIZE,
  MIN_FONT_SIZE,
  STORAGE_KEY,
  answerbackBytes,
  checkSettings,
  cleanAnswerback,
  cleanScrollback,
  defaultSettings,
  lineHeightFor,
  loadSettings,
  saveSettings,
} from "../static/settings.js";
import { MAX_SCROLLBACK } from "../static/scrollback.js";

/** A storage held in a Map, as a browser's localStorage behaves. */
class MapStorage {
  constructor() {
    /** @type {Map<string, string>} */
    this.items = new Map();
  }

  /** @param {string} key */
  getItem(key) {
    return this.items.get(key) ?? null;
  }

  /**
   * @param {string} key
   * @param {string} value
   */
  setItem(key, value) {
    this.items.set(key, value);
  }
}

/** A storage that refuses, as a private window's may. */
const refusing = {
  getItem() {
    throw new Error("SecurityError");
  },
  setItem() {
    throw new Error("QuotaExceededError");
  },
};

test("a first visit has the defaults", () => {
  assert.deepEqual(loadSettings(new MapStorage()), {
    fontSize: 15,
    bell: "flash",
    answerback: "",
    keypad: false,
    scrollback: 1000,
  });
  assert.deepEqual(loadSettings(null), defaultSettings());
});

test("settings kept are read back", () => {
  const st = new MapStorage();
  const s = { fontSize: 20, bell: /** @type {const} */ ("sound"), answerback: "VT100 #7", keypad: true, scrollback: 250 };
  saveSettings(st, s);
  assert.deepEqual(loadSettings(st), s);
  assert.equal(typeof st.getItem(STORAGE_KEY), "string");
});

test("what was kept is checked", () => {
  // Each field wrong in its own way.
  assert.deepEqual(checkSettings({ fontSize: 2, bell: "trumpet", answerback: 7, keypad: "yes", scrollback: "lots" }), {
    fontSize: MIN_FONT_SIZE,
    bell: "flash",
    answerback: "",
    keypad: false,
    scrollback: 1000,
  });
  assert.equal(checkSettings({ fontSize: 99 }).fontSize, MAX_FONT_SIZE);
  assert.equal(checkSettings({ fontSize: 12.6 }).fontSize, 13);
  assert.equal(checkSettings({ fontSize: NaN }).fontSize, 15);
  // The scrollback: a whole number of lines from none to MAX_SCROLLBACK.
  assert.equal(checkSettings({ scrollback: 0 }).scrollback, 0);
  assert.equal(checkSettings({ scrollback: -5 }).scrollback, 0);
  assert.equal(checkSettings({ scrollback: 99999 }).scrollback, MAX_SCROLLBACK);
  assert.equal(checkSettings({ scrollback: 500.4 }).scrollback, 500);
  assert.equal(checkSettings({ scrollback: Infinity }).scrollback, 1000);
  assert.equal(cleanScrollback(10001), 10000);
  assert.deepEqual(checkSettings("not an object"), defaultSettings());
  assert.deepEqual(checkSettings(null), defaultSettings());
});

test("text that isn't JSON is the defaults", () => {
  const st = new MapStorage();
  st.setItem(STORAGE_KEY, "{not json");
  assert.deepEqual(loadSettings(st), defaultSettings());
});

test("a storage that refuses is no storage", () => {
  assert.deepEqual(loadSettings(refusing), defaultSettings());
  assert.doesNotThrow(() => saveSettings(refusing, defaultSettings()));
});

test("the answerback kept: printable ASCII, the notation's length", () => {
  assert.equal(cleanAnswerback("abc\r\x1b[2Jdef"), "abc[2Jdef");
  assert.equal(cleanAnswerback("caf\u00e9"), "caf");
  assert.equal(cleanAnswerback("<CR>".repeat(30)), "<CR>".repeat(25));
  assert.equal(MAX_ANSWERBACK_TEXT, 100);
});

test("the answerback's bytes: control characters by name, as scripts write them", () => {
  assert.equal(answerbackBytes(""), "");
  assert.equal(answerbackBytes("VT100 #7"), "VT100 #7");
  assert.equal(answerbackBytes("GOVAX<CR>"), "GOVAX\r");
  assert.equal(answerbackBytes("<cr><Lf><ESC>[c"), "\r\n\x1b[c");
  assert.equal(answerbackBytes("<NUL><US><SP><DEL>"), "\x00\x1f \x7f");
  assert.equal(answerbackBytes("<^M><^j><^[><^?><^@>"), "\r\n\x1b\x7f\x00");
  assert.equal(answerbackBytes("<x0D><x7e>"), "\r~");
  assert.equal(answerbackBytes("a<LT>b"), "a<b");
});

test("the answerback's bytes: a < that starts no name is itself", () => {
  assert.equal(answerbackBytes("a<b"), "a<b");
  assert.equal(answerbackBytes("<CR"), "<CR");
  assert.equal(answerbackBytes("<CRLF>"), "<CRLF>");
  assert.equal(answerbackBytes("<><CR>"), "<>\r");
  assert.equal(answerbackBytes("<^1>"), "<^1>");
  // A VT100's answerback is 7-bit: no CSI, no byte from 80 up.
  assert.equal(answerbackBytes("<CSI><x9B>"), "<CSI><x9B>");
  assert.equal(answerbackBytes("<<CR>"), "<\r");
});

test("the answerback's bytes: at most 20, the rest not sent", () => {
  assert.equal(answerbackBytes("x".repeat(30)), "x".repeat(MAX_ANSWERBACK));
  assert.equal(answerbackBytes("<CR>".repeat(25)), "\r".repeat(20));
  assert.equal(answerbackBytes("x".repeat(19) + "<CR>"), "x".repeat(19) + "\r");
  assert.equal(answerbackBytes("x".repeat(20) + "<CR>"), "x".repeat(20));
});

test("a line's height is the font's and a fifth, in whole pixels", () => {
  assert.equal(lineHeightFor(15), 18);
  assert.equal(lineHeightFor(10), 12);
  assert.equal(lineHeightFor(13), 16);
});
