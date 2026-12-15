// @ts-check
//
// settings.js: the page's settings, kept in the browser.
//
// A person's choices (the font's size, how the bell rings, the
// answerback message, whether the on-screen keypad shows) are kept in the
// browser's local storage for the server's address, so the next visit
// finds them as they were left. Nothing is kept on the server, and
// nothing kept here is secret: local storage is the page's own, and no
// other site can read it.
//
// Everything is checked when it is read back, since what is stored may
// have been written by an older page, or by hand in the browser's
// developer tools: a value out of its range is brought within it, and
// one of the wrong kind is the default's.
//
// This file touches no web page (the storage is given to it), so node
// tests it (jstest/settings.test.js).

/** The key the settings are kept under, as one JSON object. */
export const STORAGE_KEY = "govax.settings";

/** The font sizes allowed, in CSS pixels. */
export const MIN_FONT_SIZE = 8;
export const MAX_FONT_SIZE = 36;

/**
 * A VT100's answerback message is at most 20 characters, typed in
 * SET-UP (the guide's "Answerback Message").
 */
export const MAX_ANSWERBACK = 20;

/**
 * How the bell (BEL, Ctrl/G) rings: the screen flashes, the speaker
 * beeps, or nothing happens.
 *
 * @typedef {"flash" | "sound" | "none"} BellKind
 */

/** @type {BellKind[]} */
export const BELL_KINDS = ["flash", "sound", "none"];

/**
 * The page's settings.
 *
 * @typedef {object} Settings
 * @property {number} fontSize the terminal font's size, in CSS pixels
 * @property {BellKind} bell how the bell rings
 * @property {string} answerback what ENQ is answered with
 * @property {boolean} keypad whether the on-screen keypad shows
 */

/** @returns {Settings} the settings a first visit has */
export function defaultSettings() {
  return { fontSize: 15, bell: "flash", answerback: "", keypad: false };
}

/**
 * A text kept as an answerback: printable ASCII only (a VT100's SET-UP
 * takes nothing else), at most MAX_ANSWERBACK characters.
 *
 * @param {string} text
 * @returns {string}
 */
export function cleanAnswerback(text) {
  return text.replace(/[^\x20-\x7e]/g, "").slice(0, MAX_ANSWERBACK);
}

/**
 * Settings made sound: each field of the right kind and within its range,
 * the default's otherwise.
 *
 * @param {any} raw what was stored, parsed (anything at all)
 * @returns {Settings}
 */
export function checkSettings(raw) {
  const s = defaultSettings();
  if (raw === null || typeof raw !== "object") {
    return s;
  }
  if (typeof raw.fontSize === "number" && Number.isFinite(raw.fontSize)) {
    s.fontSize = Math.min(Math.max(Math.round(raw.fontSize), MIN_FONT_SIZE), MAX_FONT_SIZE);
  }
  if (BELL_KINDS.includes(raw.bell)) {
    s.bell = raw.bell;
  }
  if (typeof raw.answerback === "string") {
    s.answerback = cleanAnswerback(raw.answerback);
  }
  if (typeof raw.keypad === "boolean") {
    s.keypad = raw.keypad;
  }
  return s;
}

/**
 * What loadSettings and saveSettings need of a Storage (window's
 * localStorage, or a test's map).
 *
 * @typedef {object} StorageLike
 * @property {(key: string) => string | null} getItem
 * @property {(key: string, value: string) => void} setItem
 */

/**
 * The settings kept in storage, or the defaults where there are none, or
 * where the browser keeps no storage for the page (a private window may
 * refuse it, and the attempt throws).
 *
 * @param {StorageLike | null} storage
 * @returns {Settings}
 */
export function loadSettings(storage) {
  try {
    const text = storage?.getItem(STORAGE_KEY);
    return checkSettings(text ? JSON.parse(text) : null);
  } catch {
    return defaultSettings();
  }
}

/**
 * Keeps the settings in storage, if the browser lets the page keep
 * anything; if it doesn't, they last as long as the page.
 *
 * @param {StorageLike | null} storage
 * @param {Settings} settings
 */
export function saveSettings(storage, settings) {
  try {
    storage?.setItem(STORAGE_KEY, JSON.stringify(checkSettings(settings)));
  } catch {
    // Storage refused: the settings hold until the page is closed.
  }
}

/**
 * The height of a line of the terminal for a font size: a fifth more
 * than the font, in whole pixels, so that rows never drift from the
 * cell the page measures.
 *
 * @param {number} fontSize
 * @returns {number}
 */
export function lineHeightFor(fontSize) {
  return Math.round(fontSize * 1.2);
}
