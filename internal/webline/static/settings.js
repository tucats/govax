// @ts-check
//
// settings.js: the page's settings, kept in the browser.
//
// A person's choices (the font's size, how the bell rings, the
// answerback message, whether the on-screen keypad shows, how many lines
// the scrollback keeps) are kept in the
// browser's local storage for the server's address, so the next visit
// finds them as they were left. Nothing is kept on the server, and
// nothing kept here is secret: local storage is the page's own, and no
// other site can read it. (The scrollback's lines themselves are never
// kept: only how many there may be.)
//
// Everything is checked when it is read back, since what is stored may
// have been written by an older page, or by hand in the browser's
// developer tools: a value out of its range is brought within it, and
// one of the wrong kind is the default's.
//
// This file touches no web page (the storage is given to it), so node
// tests it (jstest/settings.test.js).

import { DEFAULT_SCROLLBACK, MAX_SCROLLBACK } from "./scrollback.js";

/** The key the settings are kept under, as one JSON object. */
export const STORAGE_KEY = "govax.settings";

/** The font sizes allowed, in CSS pixels. */
export const MIN_FONT_SIZE = 8;
export const MAX_FONT_SIZE = 36;

/**
 * A VT100's answerback message is at most 20 characters, control
 * characters among them, typed in SET-UP (the guide's "Setting the
 * Answerback Message"). It is the bytes sent that are counted.
 */
export const MAX_ANSWERBACK = 20;

/**
 * The longest answerback the settings keep as written: 20 bytes, each
 * written with a name of up to five characters ("<ESC>").
 */
export const MAX_ANSWERBACK_TEXT = 5 * MAX_ANSWERBACK;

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
 * @property {string} answerback what ENQ is answered with, as written
 *   (answerbackBytes gives the bytes)
 * @property {boolean} keypad whether the on-screen keypad shows
 * @property {number} scrollback how many lines that scroll off the
 *   screen are kept to scroll back to (scrollback.js); 0 keeps none and
 *   shows no scroll bar
 */

/** @returns {Settings} the settings a first visit has */
export function defaultSettings() {
  return { fontSize: 15, bell: "flash", answerback: "", keypad: false, scrollback: DEFAULT_SCROLLBACK };
}

/**
 * A scrollback size made sound: a whole number of lines from 0 to
 * MAX_SCROLLBACK.
 *
 * @param {number} lines
 * @returns {number}
 */
export function cleanScrollback(lines) {
  return Math.min(Math.max(Math.round(lines), 0), MAX_SCROLLBACK);
}

/**
 * A text kept as an answerback: the notation answerbackBytes reads, so
 * printable ASCII only, at most MAX_ANSWERBACK_TEXT characters. A control
 * character is written by its name, as terminal scripts write one.
 *
 * @param {string} text
 * @returns {string}
 */
export function cleanAnswerback(text) {
  return text.replace(/[^\x20-\x7e]/g, "").slice(0, MAX_ANSWERBACK_TEXT);
}

/**
 * The ASCII names of the control characters 0x00 to 0x1F, in order: the
 * names terminal scripts write them by (docs/SCRIPTING.md, section 9).
 */
const CONTROL_NAMES = [
  "NUL", "SOH", "STX", "ETX", "EOT", "ENQ", "ACK", "BEL",
  "BS", "HT", "LF", "VT", "FF", "CR", "SO", "SI",
  "DLE", "DC1", "DC2", "DC3", "DC4", "NAK", "SYN", "ETB",
  "CAN", "EM", "SUB", "ESC", "FS", "GS", "RS", "US",
];

/**
 * The byte a name in angle brackets stands for, as terminal scripts read
 * one: a control character's ASCII name (CR, ESC), SP, LT (the "<"
 * itself), DEL; ^ and a key (^M, ^[, ^? for DEL); or x and two
 * hexadecimal digits. Names are in either case. -1 for a name that
 * isn't one, or a byte from 80 (hexadecimal) up, which a VT100's
 * answerback can't hold.
 *
 * @param {string} name what is between the brackets
 * @returns {number}
 */
function nameByte(name) {
  const upper = name.toUpperCase();
  const control = CONTROL_NAMES.indexOf(upper);
  if (control >= 0) {
    return control;
  }
  switch (upper) {
    case "SP":
      return 0x20;
    case "LT":
      return 0x3c;
    case "DEL":
      return 0x7f;
  }
  if (upper.length === 2 && upper[0] === "^") {
    if (upper[1] === "?") {
      return 0x7f;
    }
    const c = upper.charCodeAt(1);
    return c >= 0x40 && c <= 0x5f ? c - 0x40 : -1;
  }
  if (/^X[0-7][0-9A-F]$/.test(upper)) {
    return parseInt(upper.slice(1), 16);
  }
  return -1;
}

/**
 * The answerback's bytes, one character each, from the text the settings
 * keep: a name in angle brackets the notation knows is its byte (GOVAX<CR>
 * ends with a carriage return), and every other character is itself, a
 * "<" that starts no such name too, so that nothing typed is refused. At
 * most MAX_ANSWERBACK bytes; the rest isn't sent.
 *
 * @param {string} text
 * @returns {string}
 */
export function answerbackBytes(text) {
  let out = "";
  for (let i = 0; i < text.length && out.length < MAX_ANSWERBACK; i++) {
    if (text[i] === "<") {
      const end = text.indexOf(">", i + 1);
      const b = end < 0 ? -1 : nameByte(text.slice(i + 1, end));
      if (b >= 0) {
        out += String.fromCharCode(b);
        i = end;
        continue;
      }
    }
    out += text[i];
  }
  return out;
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
  if (typeof raw.scrollback === "number" && Number.isFinite(raw.scrollback)) {
    s.scrollback = cleanScrollback(raw.scrollback);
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
