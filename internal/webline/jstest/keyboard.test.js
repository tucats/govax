// @ts-check
//
// The page's keyboard (static/keyboard.js): key events, as a
// browser reports them, to VT100 keys. The cases are the survey's key
// table (docs/planning/PHASE-182 - web browser under test.md), written
// by hand; internal/browsertest's keys.go is the same table from the
// other side, and webline's browser tests type every name through a real
// browser.

import { test } from "node:test";
import assert from "node:assert/strict";

import { decodeKey, isMac, keyDescription, textBytes } from "../static/keyboard.js";

/**
 * A key event: key and code, and the modifiers named in mods (C ctrl, S
 * shift, A alt, M meta).
 *
 * @param {string} key
 * @param {string} code
 * @param {string} [mods]
 */
function ev(key, code, mods = "") {
  return {
    key,
    code,
    ctrlKey: mods.includes("C"),
    shiftKey: mods.includes("S"),
    altKey: mods.includes("A"),
    metaKey: mods.includes("M"),
  };
}

test("keys found by code", () => {
  /** @type {[string, string, string][]} key, code, name */
  const cases = [
    ["Enter", "Enter", "RETURN"],
    ["Tab", "Tab", "TAB"],
    ["Escape", "Escape", "ESCAPE"],
    ["Backspace", "Backspace", "DELETE"],
    ["ArrowUp", "ArrowUp", "UP"],
    ["ArrowDown", "ArrowDown", "DOWN"],
    ["ArrowLeft", "ArrowLeft", "LEFT"],
    ["ArrowRight", "ArrowRight", "RIGHT"],
    ["Clear", "NumLock", "PF1"],
    ["NumLock", "NumLock", "PF1"],
    ["=", "NumpadEqual", "PF2"],
    ["/", "NumpadDivide", "PF3"],
    ["*", "NumpadMultiply", "PF4"],
    ["F1", "F1", "PF1"],
    ["F4", "F4", "PF4"],
    ["0", "Numpad0", "KP0"],
    ["7", "Numpad7", "KP7"],
    ["9", "Numpad9", "KP9"],
    ["-", "NumpadSubtract", "KPMINUS"],
    ["+", "NumpadAdd", "KPCOMMA"],
    [".", "NumpadDecimal", "KPPERIOD"],
    ["Enter", "NumpadEnter", "ENTER"],
    ["Home", "Home", "FIND"],
    ["Insert", "Insert", "INSERT"],
    ["Delete", "Delete", "REMOVE"],
    ["End", "End", "SELECT"],
    ["PageUp", "PageUp", "PREV"],
    ["PageDown", "PageDown", "NEXT"],
    ["F6", "F6", "F6"],
    ["F14", "F14", "F14"],
    ["F15", "F15", "HELP"],
    ["F16", "F16", "DO"],
    ["F20", "F20", "F20"],
  ];
  for (const [key, code, name] of cases) {
    assert.deepEqual(decodeKey(ev(key, code)), { name }, `${key} ${code}`);
  }
  // A key with no code the page knows is found by its key: Safari's
  // Insert, which a Mac lacks.
  assert.deepEqual(decodeKey(ev("Insert", "Unidentified")), { name: "INSERT" });
  // A keypad key with NumLock off on a PC reports an arrow's key: the
  // code still says which it is.
  assert.deepEqual(decodeKey(ev("ArrowUp", "Numpad8")), { name: "KP8" });
});

test("Ctrl with a key is its control key", () => {
  assert.deepEqual(decodeKey(ev("z", "KeyZ", "C")), { name: "CTRL/Z" });
  assert.deepEqual(decodeKey(ev("Z", "KeyZ", "CS")), { name: "CTRL/Z" });
  assert.deepEqual(decodeKey(ev(" ", "Space", "C")), { name: "CTRL/SPACE" });
  assert.deepEqual(decodeKey(ev("@", "Digit2", "CS")), { name: "CTRL/@" });
  assert.deepEqual(decodeKey(ev("[", "BracketLeft", "C")), { name: "CTRL/[" });
  assert.deepEqual(decodeKey(ev("\\", "Backslash", "C")), { name: "CTRL/\\" });
  assert.deepEqual(decodeKey(ev("]", "BracketRight", "C")), { name: "CTRL/]" });
  assert.deepEqual(decodeKey(ev("~", "Backquote", "CS")), { name: "CTRL/~" });
  assert.deepEqual(decodeKey(ev("^", "Digit6", "CS")), { name: "CTRL/^" });
  assert.deepEqual(decodeKey(ev("?", "Slash", "CS")), { name: "CTRL/?" });
  assert.deepEqual(decodeKey(ev("_", "Minus", "CS")), { name: "CTRL/_" });
  // Ctrl with a key that has no control code is the browser's.
  assert.equal(decodeKey(ev("1", "Digit1", "C")), null);
  // Ctrl with a key found by code is that key.
  assert.deepEqual(decodeKey(ev("ArrowUp", "ArrowUp", "C")), { name: "UP" });
});

test("printing keys type their character", () => {
  assert.deepEqual(decodeKey(ev("a", "KeyA")), { text: "a" });
  assert.deepEqual(decodeKey(ev("A", "KeyA", "S")), { text: "A" });
  assert.deepEqual(decodeKey(ev(" ", "Space")), { text: " " });
  assert.deepEqual(decodeKey(ev("7", "Digit7")), { text: "7" });
  assert.deepEqual(decodeKey(ev("$", "Digit4", "S")), { text: "$" });
  // Option (Alt) on a Mac types another character, which is sent.
  assert.deepEqual(decodeKey(ev("\u00e5", "KeyA", "A")), { text: "\u00e5" });
});

test("keys left to the browser", () => {
  assert.equal(decodeKey(ev("c", "KeyC", "M")), null, "Cmd+C");
  assert.equal(decodeKey(ev("Enter", "Enter", "M")), null, "Cmd+Return");
  assert.equal(decodeKey(ev("Shift", "ShiftLeft", "S")), null);
  assert.equal(decodeKey(ev("Control", "ControlLeft", "C")), null);
  assert.equal(decodeKey(ev("Dead", "KeyE", "A")), null);
  assert.equal(decodeKey({ ...ev("a", "KeyA"), isComposing: true }), null);
  assert.equal(decodeKey(ev("CapsLock", "CapsLock")), null);
});

test("text as bytes", () => {
  assert.deepEqual(textBytes("A\r\u001b[A"), [0x41, 0x0d, 0x1b, 0x5b, 0x41]);
  assert.deepEqual(textBytes("\u00e5"), [0xe5]);
  assert.deepEqual(textBytes("x\u20acy\u{1f600}"), [0x78, 0x79], "beyond Latin-1, left out");
});

test("copy and paste off a Mac are the browser's", () => {
  // Ctrl+Shift+C and Ctrl+Shift+V: the browser's copy and paste, except
  // on a Mac, where they are Command's and Ctrl+Shift is the terminal's.
  assert.equal(decodeKey(ev("C", "KeyC", "CS"), false), null);
  assert.equal(decodeKey(ev("V", "KeyV", "CS"), false), null);
  assert.deepEqual(decodeKey(ev("C", "KeyC", "CS"), true), { name: "CTRL/C" });
  assert.deepEqual(decodeKey(ev("V", "KeyV", "CS"), true), { name: "CTRL/V" });
  // Ctrl alone is the terminal's everywhere.
  assert.deepEqual(decodeKey(ev("c", "KeyC", "C"), false), { name: "CTRL/C" });
  assert.deepEqual(decodeKey(ev("v", "KeyV", "C"), false), { name: "CTRL/V" });
  // Ctrl+Shift with another letter is still its control code.
  assert.deepEqual(decodeKey(ev("Z", "KeyZ", "CS"), false), { name: "CTRL/Z" });
});

test("a Mac, by the navigator's platform or agent", () => {
  assert.equal(isMac({ platform: "MacIntel" }), true);
  assert.equal(isMac({ platform: "iPad" }), true);
  assert.equal(isMac({ platform: "Win32" }), false);
  assert.equal(isMac({ platform: "Linux x86_64" }), false);
  assert.equal(isMac({ platform: "", userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)" }), true);
  assert.equal(isMac({}), false);
});

test("the key display", () => {
  const kp7 = { ...ev("7", "Numpad7"), location: 3 };
  assert.equal(keyDescription(kp7, decodeKey(kp7)), 'code Numpad7, key "7" keypad: KP7');
  const ctrlZ = ev("z", "KeyZ", "C");
  assert.equal(keyDescription(ctrlZ, decodeKey(ctrlZ)), 'code KeyZ, key "z" Ctrl: CTRL/Z');
  const a = { ...ev("a", "KeyA"), repeat: true };
  assert.equal(keyDescription(a, decodeKey(a)), 'code KeyA, key "a" repeat: text "a"');
  const cmdC = ev("c", "KeyC", "M");
  assert.equal(keyDescription(cmdC, decodeKey(cmdC)), 'code KeyC, key "c" Cmd: left to the browser');
  const clear = { key: "Clear", code: "NumLock", location: 3 };
  assert.equal(keyDescription(clear, decodeKey(clear)), 'code NumLock, key "Clear" keypad: PF1');
});
