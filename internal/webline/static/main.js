// @ts-check
//
// main.js: the first page (Phase 182). The VT100 core (vt100/) is drawn
// on a <pre> as plain text, with the cursor a block; keys go to govax as
// a VT100 sends them (keyboard.js, then the core's key codes); govax's
// output goes to the core; the screen's size is the window's, in
// character cells of the page's font. Phase 183 makes it a terminal a
// person is glad to use: renditions, the keypad on screen, paste, the
// bell, a status bar, and logging in again after LOGOUT.
//
// window.govaxTerminal is the test hook, which internal/browsertest's
// tests and tools/look read through the browser's driver; nothing on the
// page uses it.

import { Terminal } from "./vt100/terminal.js";
import { picture, state } from "./vt100/picture.js";
import { decodeKey, textBytes } from "./keyboard.js";
import { Connection } from "./connection.js";

/** The smallest screen the page makes, however small the window. */
const MIN_COLUMNS = 20;
const MIN_ROWS = 5;

/** The largest, VMS's largest terminal (the server clamps to the same). */
const MAX_COLUMNS = 511;
const MAX_ROWS = 255;

/** How long the window's size must hold before the screen follows it. */
const RESIZE_DELAY_MS = 100;

const screenElement = /** @type {HTMLElement} */ (document.getElementById("screen"));
const measureElement = /** @type {HTMLElement} */ (document.getElementById("measure"));

/**
 * The screen's size that fits the window: its width and height over a
 * character cell's, measured from ten M's in the terminal's font.
 *
 * @returns {[number, number]} columns and rows
 */
function fit() {
  const box = measureElement.getBoundingClientRect();
  const cellWidth = box.width / 10;
  const cellHeight = box.height;
  const columns = Math.floor(window.innerWidth / cellWidth);
  const rows = Math.floor(window.innerHeight / cellHeight);
  return [
    Math.min(Math.max(columns, MIN_COLUMNS), MAX_COLUMNS),
    Math.min(Math.max(rows, MIN_ROWS), MAX_ROWS),
  ];
}

let [columns, rows] = fit();
const terminal = new Terminal(columns, rows);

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
    draw();
  },
  state(s) {
    document.title = s === "connected" ? "govax" : `govax (${s})`;
  },
});

let drawPending = false;

/** Draws the screen at the browser's next frame, once however many changes come before it. */
function draw() {
  if (!drawPending) {
    drawPending = true;
    requestAnimationFrame(render);
  }
}

/** Draws the screen: its rows as text, the cursor's cell in a span of its own. */
function render() {
  drawPending = false;
  const s = terminal.screen;
  const cursor = s.cursor();

  const lines = [];
  for (let r = 1; r <= s.rows; r++) {
    lines.push(s.row(r));
  }

  // The text before the cursor, the cursor's character, and the rest.
  const line = lines[cursor.row - 1].padEnd(cursor.col, " ");
  const head = lines.slice(0, cursor.row - 1).concat(line.slice(0, cursor.col - 1)).join("\n");
  const tail = [line.slice(cursor.col)].concat(lines.slice(cursor.row)).join("\n");

  const block = document.createElement("span");
  block.className = "cursor";
  block.textContent = line.charAt(cursor.col - 1);

  screenElement.replaceChildren(document.createTextNode(head), block, document.createTextNode(tail));
}

document.addEventListener("keydown", (e) => {
  const k = decodeKey(e);
  if (k === null) {
    return;
  }
  e.preventDefault();

  if ("text" in k) {
    send(textBytes(k.text));
    return;
  }
  // BREAK has no code: it is a condition of the line, which the page
  // doesn't send yet.
  const code = terminal.key(k.name);
  if (code !== null) {
    send(textBytes(code));
  }
});

let resizeTimer = 0;

window.addEventListener("resize", () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => {
    const [c, r] = fit();
    if (c === columns && r === rows) {
      return;
    }
    columns = c;
    rows = r;
    terminal.resize(columns, rows);
    connection.control({ size: [columns, rows] });
    draw();
  }, RESIZE_DELAY_MS);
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
  }),
});

draw();
