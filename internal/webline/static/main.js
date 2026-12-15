// @ts-check
//
// main.js: the web terminal's page, which joins its parts.
//
//   vt100/         the VT100 itself (the core): the host's bytes in, the
//                  screen and the answers out, a key's name to its bytes
//   render.js      the screen drawn, a row element per line
//   keyboard.js    a browser's key event to the VT100 key it is
//   connection.js  the WebSocket to govax
//   status.js      the status bar and the settings panel
//   settings.js    the settings, kept in the browser
//   bell.js        the bell
//
// govax's output goes to the core, and the screen is drawn at the next
// frame; keys go to govax as a VT100 sends them; the screen's size is
// what fits in the page's area, in character cells of the terminal's
// font, sent to govax when it changes.
//
// window.govaxTerminal is the test hook, which internal/browsertest's
// tests and tools/look read through the browser's driver; nothing on the
// page uses it.

import { Terminal } from "./vt100/terminal.js";
import { picture, state } from "./vt100/picture.js";
import { Renderer } from "./render.js";
import { decodeKey, textBytes } from "./keyboard.js";
import { Connection } from "./connection.js";
import { SettingsPanel, StatusBar } from "./status.js";
import { lineHeightFor, loadSettings, saveSettings } from "./settings.js";
import { Bell } from "./bell.js";

/** The smallest screen the page makes, however small the window. */
const MIN_COLUMNS = 20;
const MIN_ROWS = 5;

/** The largest, VMS's largest terminal (the server clamps to the same). */
const MAX_COLUMNS = 511;
const MAX_ROWS = 255;

/** How long the window's size must hold before the screen follows it. */
const RESIZE_DELAY_MS = 100;

/**
 * The element with an id, which the page must have.
 *
 * @param {string} id
 * @returns {HTMLElement}
 */
function byId(id) {
  const e = document.getElementById(id);
  if (e === null) {
    throw new Error(`the page has no #${id}`);
  }
  return e;
}

const screenElement = byId("screen");
const areaElement = byId("area");
const measureElement = byId("measure");

/**
 * The browser's local storage for the page, or null where the browser
 * keeps none (reading it can throw, in a private window).
 *
 * @returns {Storage | null}
 */
function storage() {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

let settings = loadSettings(storage());

/**
 * Sets the terminal's font size: the screen's and the measuring
 * element's, through terminal.css's custom properties.
 *
 * @param {number} size in CSS pixels
 */
function applyFont(size) {
  const root = document.documentElement.style;
  root.setProperty("--font-size", `${size}px`);
  root.setProperty("--line-height", `${lineHeightFor(size)}px`);
}

applyFont(settings.fontSize);

/**
 * The screen's size that fits the area: its width and height over a
 * character cell's, measured from ten M's in the terminal's font.
 *
 * @returns {[number, number]} columns and rows
 */
function fit() {
  const box = measureElement.getBoundingClientRect();
  const cellWidth = box.width / 10;
  const cellHeight = lineHeightFor(settings.fontSize);
  const columns = Math.floor(areaElement.clientWidth / cellWidth);
  const rows = Math.floor(areaElement.clientHeight / cellHeight);
  return [
    Math.min(Math.max(columns, MIN_COLUMNS), MAX_COLUMNS),
    Math.min(Math.max(rows, MIN_ROWS), MAX_ROWS),
  ];
}

let [columns, rows] = fit();
const terminal = new Terminal(columns, rows);
terminal.answerback = settings.answerback;

const renderer = new Renderer(screenElement, terminal);
const status = new StatusBar();
const bell = new Bell(screenElement);
bell.kind = settings.bell;

/** BEL characters the bell has answered (the core counts them). */
let bellsSeen = 0;

/** @type {Uint8Array[]} everything govax sent, in order */
const received = [];
let receivedLength = 0;
/** @type {number[]} everything the page sent as keys or answers */
const sent = [];

/**
 * Sends bytes to govax, keeping a copy for the test hook.
 *
 * @param {ArrayLike<number>} bytes
 */
function send(bytes) {
  for (let i = 0; i < bytes.length; i++) {
    sent.push(bytes[i]);
  }
  connection.send(bytes);
}

const scheme = location.protocol === "https:" ? "wss:" : "ws:";
const connection = new Connection(`${scheme}//${location.host}/terminal`, {
  open() {
    connection.control({ size: [columns, rows] });
  },
  data(bytes) {
    received.push(bytes);
    receivedLength += bytes.length;
    terminal.write(bytes);
    // The core answers some of what the host sends (DA, DSR, ENQ):
    // the answers go back at once, as a VT100's would.
    const replies = terminal.takeReplies();
    if (replies.length > 0) {
      send(replies);
    }
    if (terminal.bells !== bellsSeen) {
      bellsSeen = terminal.bells;
      bell.ring();
    }
    draw();
  },
  state(s) {
    status.showState(s);
    document.title = s === "connected" ? "govax" : `govax (${s})`;
  },
});
status.showState(connection.state);

let drawPending = false;

/** Draws the screen at the browser's next frame, once however many changes come before it. */
function draw() {
  if (!drawPending) {
    drawPending = true;
    requestAnimationFrame(render);
  }
}

/** Draws the screen (the rows that changed since the last frame) and the status bar. */
function render() {
  drawPending = false;
  renderer.draw();
  const size = terminal.screen.size();
  status.showSize(size.columns, size.rows);
  status.showLEDs(terminal.leds);
}

/**
 * Shows whether the page has the keyboard's focus: the cursor blinks
 * while it has, and is an outline while it hasn't.
 */
function showFocus() {
  screenElement.classList.toggle("focused", document.hasFocus());
}

window.addEventListener("focus", showFocus);
window.addEventListener("blur", showFocus);
showFocus();

/**
 * Makes the screen the size that fits the area, if it isn't, and tells
 * govax.
 */
function refit() {
  const [c, r] = fit();
  if (c === columns && r === rows) {
    return;
  }
  columns = c;
  rows = r;
  terminal.resize(columns, rows);
  connection.control({ size: [columns, rows] });
  draw();
}

const panel = new SettingsPanel(
  settings,
  (changed) => {
    const fontChanged = changed.fontSize !== settings.fontSize;
    settings = changed;
    saveSettings(storage(), settings);
    terminal.answerback = settings.answerback;
    bell.kind = settings.bell;
    bell.unlock(); // a click in the panel is a person's: the sound may start
    if (fontChanged) {
      applyFont(settings.fontSize);
      renderer.invalidate();
      refit();
      draw();
    }
  },
  () => {
    // The panel's field had the keys: the page takes them back.
    if (document.activeElement instanceof HTMLElement) {
      document.activeElement.blur();
    }
  },
);

document.addEventListener("keydown", (e) => {
  // The settings panel's keys are its own.
  if (e.target instanceof Element && e.target.closest("#settings")) {
    return;
  }
  const k = decodeKey(e);
  if (k === null) {
    return;
  }
  e.preventDefault();
  bell.unlock();

  if ("text" in k) {
    send(textBytes(k.text));
    return;
  }
  // BREAK has no code: govax's lines have no break condition to send.
  const code = terminal.key(k.name);
  if (code !== null) {
    send(textBytes(code));
  }
});

let resizeTimer = 0;

window.addEventListener("resize", () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(refit, RESIZE_DELAY_MS);
});

/**
 * Bytes as a string, a character a byte, which a driver's JSON carries
 * whole.
 *
 * @param {ArrayLike<number>} bytes
 */
function byteString(bytes) {
  let s = "";
  for (let i = 0; i < bytes.length; i += 4096) {
    s += String.fromCharCode(...Array.prototype.slice.call(bytes, i, i + 4096));
  }
  return s;
}

/**
 * The bytes received from offset on, joined.
 *
 * @param {number} from
 */
function receivedFrom(from) {
  const out = new Uint8Array(Math.max(receivedLength - from, 0));
  let at = 0;
  let n = 0;
  for (const chunk of received) {
    const start = Math.max(from - at, 0);
    if (start < chunk.length) {
      out.set(chunk.subarray(start), n);
      n += chunk.length - start;
    }
    at += chunk.length;
  }
  return out;
}

// The test hook.
Object.defineProperty(window, "govaxTerminal", {
  value: Object.freeze({
    /** the screen in vtscreen's picture form */
    picture: () => picture(terminal.screen),
    /** what the picture doesn't show, in vtscreen's State form */
    state: () => state(terminal),
    /** the screen's size, [columns, rows] */
    size: () => [terminal.screen.size().columns, terminal.screen.size().rows],
    /** the connection's state (connection.js) */
    connection: () => connection.state,
    /**
     * What govax has sent from byte offset `from` on, a character a byte,
     * and the offset its end is at, for a terminal script's capture.
     *
     * @param {number} [from]
     */
    received: (from = 0) => ({ data: byteString(receivedFrom(from)), end: receivedLength }),
    /** the same for what the page has sent */
    sent: (from = 0) => ({ data: byteString(sent.slice(from)), end: sent.length }),
    /** a promise kept once the screen has been drawn, for a screenshot */
    drawn: () => new Promise((ok) => requestAnimationFrame(() => requestAnimationFrame(() => ok(true)))),
    /** the settings in use */
    settings: () => ({ ...settings }),
    /** the bell: how it rings, and how many rings it has made */
    bell: () => ({ kind: bell.kind, rung: bell.rung }),
    /** whether the settings panel is open */
    settingsOpen: () => panel.isOpen(),
  }),
});

draw();
