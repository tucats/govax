// @ts-check
//
// The page's settings (static/settings.js): kept in a storage, read back
// checked, the defaults wherever what was kept is missing, of the wrong
// kind, or out of range, and nothing thrown when the browser keeps no
// storage.

import { test } from "node:test";
import assert from "node:assert/strict";

import {
  MAX_FONT_SIZE,
  MIN_FONT_SIZE,
  STORAGE_KEY,
  checkSettings,
  cleanAnswerback,
  defaultSettings,
  lineHeightFor,
  loadSettings,
  saveSettings,
} from "../static/settings.js";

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
  });
  assert.deepEqual(loadSettings(null), defaultSettings());
});

test("settings kept are read back", () => {
  const st = new MapStorage();
  const s = { fontSize: 20, bell: /** @type {const} */ ("sound"), answerback: "VT100 #7", keypad: true };
  saveSettings(st, s);
  assert.deepEqual(loadSettings(st), s);
  assert.equal(typeof st.getItem(STORAGE_KEY), "string");
});

test("what was kept is checked", () => {
  // Each field wrong in its own way.
  assert.deepEqual(checkSettings({ fontSize: 2, bell: "trumpet", answerback: 7, keypad: "yes" }), {
    fontSize: MIN_FONT_SIZE,
    bell: "flash",
    answerback: "",
    keypad: false,
  });
  assert.equal(checkSettings({ fontSize: 99 }).fontSize, MAX_FONT_SIZE);
  assert.equal(checkSettings({ fontSize: 12.6 }).fontSize, 13);
  assert.equal(checkSettings({ fontSize: NaN }).fontSize, 15);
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

test("the answerback: printable ASCII, at most 20 characters", () => {
  assert.equal(cleanAnswerback("abc\r\x1b[2Jdef"), "abc[2Jdef");
  assert.equal(cleanAnswerback("caf\u00e9"), "caf");
  assert.equal(cleanAnswerback("x".repeat(30)), "x".repeat(20));
});

test("a line's height is the font's and a fifth, in whole pixels", () => {
  assert.equal(lineHeightFor(15), 18);
  assert.equal(lineHeightFor(10), 12);
  assert.equal(lineHeightFor(13), 16);
});
