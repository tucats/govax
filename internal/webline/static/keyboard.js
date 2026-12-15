// @ts-check
//
// keyboard.js: a browser's key event to the VT100 key it is.
//
// A browser tells a page of each key pressed with a KeyboardEvent, which
// names it twice: `key`, what it means with the modifiers held ("a",
// "A", "Enter", "7"), and `code`, where it is on the keyboard ("KeyA",
// "Enter", "Numpad7"). The keypad's 7 and the main keyboard's 7 differ
// only in code, so the keypad is found by code, and everything else that
// types a character by key.
//
// decodeKey gives either a VT100 key's name, as govax's terminal scripts
// name keys (RETURN, PF1, KP7, CTRL/Z, ...; vt100/keys.js turns the name
// into the bytes it sends in the terminal's present modes), or the text a
// key typed, or null for a key the terminal leaves to the browser (Cmd+C
// on a Mac, a modifier alone, a dead key).
//
// The table is the same as internal/browsertest's keys.go, which a test
// of webline types into the page key by key: change one and the other
// with it. main.js decides what a decoded key does (DECARM, the settings
// panel's keys); keyDescription is the key display (?keys in the page's
// address) a person reads to see what their keyboard sends.

import { isKey } from "./vt100/keys.js";

/**
 * The keys found by code, whatever their key and modifiers say: the
 * keypad, the arrows, and the keys that type no character.
 *
 * @type {Map<string, string>}
 */
const BY_CODE = new Map([
  ["Enter", "RETURN"],
  ["Tab", "TAB"],
  ["Escape", "ESCAPE"],
  // The key above Return (Backspace on a PC, delete on a Mac) is the
  // VT100's DELETE, which sends DEL.
  ["Backspace", "DELETE"],

  ["ArrowUp", "UP"],
  ["ArrowDown", "DOWN"],
  ["ArrowLeft", "LEFT"],
  ["ArrowRight", "RIGHT"],

  // The keypad's top row (a Mac's Clear, =, /, *) is PF1 to PF4, and so
  // are F1 to F4, for a keyboard without a keypad. The keypad's + is
  // where the VT100's comma key is.
  ["NumLock", "PF1"],
  ["NumpadEqual", "PF2"],
  ["NumpadDivide", "PF3"],
  ["NumpadMultiply", "PF4"],
  ["F1", "PF1"],
  ["F2", "PF2"],
  ["F3", "PF3"],
  ["F4", "PF4"],
  ["Numpad0", "KP0"],
  ["Numpad1", "KP1"],
  ["Numpad2", "KP2"],
  ["Numpad3", "KP3"],
  ["Numpad4", "KP4"],
  ["Numpad5", "KP5"],
  ["Numpad6", "KP6"],
  ["Numpad7", "KP7"],
  ["Numpad8", "KP8"],
  ["Numpad9", "KP9"],
  ["NumpadSubtract", "KPMINUS"],
  ["NumpadAdd", "KPCOMMA"],
  ["NumpadDecimal", "KPPERIOD"],
  ["NumpadEnter", "ENTER"],

  // The LK201's editing keys, on the six above a PC's arrows.
  ["Home", "FIND"],
  ["Insert", "INSERT"],
  ["Delete", "REMOVE"],
  ["End", "SELECT"],
  ["PageUp", "PREV"],
  ["PageDown", "NEXT"],

  // The LK201's function keys; its F15 and F16 are HELP and DO.
  ["F6", "F6"],
  ["F7", "F7"],
  ["F8", "F8"],
  ["F9", "F9"],
  ["F10", "F10"],
  ["F11", "F11"],
  ["F12", "F12"],
  ["F13", "F13"],
  ["F14", "F14"],
  ["F15", "HELP"],
  ["F16", "DO"],
  ["F17", "F17"],
  ["F18", "F18"],
  ["F19", "F19"],
  ["F20", "F20"],
]);

/**
 * The keys found by their key when the browser gives no code it knows:
 * a Mac has no Insert key, and Safari gives one pressed some other way
 * (by a driver, or a PC keyboard) the code "Unidentified".
 *
 * @type {Map<string, string>}
 */
const BY_KEY = new Map([["Insert", "INSERT"]]);

/**
 * What decodeKey needs of a KeyboardEvent (a test gives a plain object).
 *
 * @typedef {object} KeyEventLike
 * @property {string} key
 * @property {string} code
 * @property {boolean} [ctrlKey]
 * @property {boolean} [shiftKey]
 * @property {boolean} [altKey]
 * @property {boolean} [metaKey]
 * @property {boolean} [isComposing]
 */

/**
 * The VT100 key a key event is: {name} for a named key, {text} for a
 * character typed, or null for a key left to the browser.
 *
 * On a Mac, copy and paste are Command's (Cmd+C, Cmd+V), which the
 * browser keeps. Elsewhere they are Ctrl's, which are the terminal's
 * (Ctrl/C interrupts, Ctrl/V is a VT100's SYN), so a terminal program's
 * copy and paste there are Ctrl+Shift+C and Ctrl+Shift+V, left to the
 * browser here when mac is false.
 *
 * @param {KeyEventLike} e
 * @param {boolean} [mac] the browser runs on a Mac
 * @returns {{name: string} | {text: string} | null}
 */
export function decodeKey(e, mac = false) {
  // An input method's composition, and the Command key's combinations,
  // are the browser's and the system's.
  if (e.isComposing || e.metaKey) {
    return null;
  }

  if (!mac && e.ctrlKey && e.shiftKey && !e.altKey && (e.code === "KeyC" || e.code === "KeyV")) {
    return null;
  }

  const named = BY_CODE.get(e.code) ?? BY_KEY.get(e.key);
  if (named !== undefined) {
    return { name: named };
  }

  // Ctrl with a key: its control code (the guide's table 3-5), by what
  // the key means, so Ctrl+Shift+` is CTRL/~ as on a VT100's keyboard.
  if (e.ctrlKey && !e.altKey) {
    const name = "CTRL/" + (e.key === " " ? "SPACE" : e.key.toUpperCase());
    return isKey(name) ? { name } : null;
  }

  // A key that types one character (a letter, a digit, a space, an
  // accented letter on a layout that has one).
  if (e.key.length === 1) {
    return { text: e.key };
  }

  return null;
}

/**
 * The bytes a typed text is sent as: one a character, for the
 * characters below U+0100 (ASCII and Latin-1, a VT100's 8-bit range);
 * others can't be sent and are left out.
 *
 * @param {string} text
 * @returns {number[]}
 */
export function textBytes(text) {
  const out = [];
  for (const ch of text) {
    const c = ch.codePointAt(0) ?? 0x100;
    if (c < 0x100) {
      out.push(c);
    }
  }
  return out;
}

/**
 * Whether the browser runs on a Mac (or an iPad or iPhone, whose
 * keyboards have Command too).
 *
 * @param {{platform?: string, userAgent?: string}} nav the browser's navigator
 * @returns {boolean}
 */
export function isMac(nav) {
  return /Mac|iPhone|iPad|iPod/.test(nav.platform || nav.userAgent || "");
}

/**
 * A line describing a key event for the key display: what the browser
 * reported (code, key, the keypad's location, the modifiers, a repeat)
 * and what the terminal makes of it.
 *
 * @param {KeyEventLike & {location?: number, shiftKey?: boolean, repeat?: boolean}} e
 * @param {{name: string} | {text: string} | null} decoded
 * @returns {string}
 */
export function keyDescription(e, decoded) {
  const mods = [];
  if (e.ctrlKey) {
    mods.push("Ctrl");
  }
  if (e.shiftKey) {
    mods.push("Shift");
  }
  if (e.altKey) {
    mods.push("Alt");
  }
  if (e.metaKey) {
    mods.push("Cmd");
  }
  let what = "left to the browser";
  if (decoded !== null) {
    what = "name" in decoded ? decoded.name : `text ${JSON.stringify(decoded.text)}`;
  }
  const where = e.location === 3 ? " keypad" : "";
  const repeat = e.repeat ? " repeat" : "";
  const held = mods.length > 0 ? " " + mods.join("+") : "";
  return `code ${e.code || "(none)"}, key ${JSON.stringify(e.key)}${where}${held}${repeat}: ${what}`;
}
