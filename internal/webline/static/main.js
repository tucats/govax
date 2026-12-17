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
//   keypad.js      the on-screen keypad and control keys
//   paste.js       paste, paced as typing; copy, tidied
//   bytelog.js     the bytes received and sent, kept for the test hook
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
import { decodeKey, isMac, keyDescription, textBytes } from "./keyboard.js";
import { Connection } from "./connection.js";
import { STATE_HINTS, SettingsPanel, StatusBar } from "./status.js";
import { answerbackBytes, lineHeightFor, loadSettings, saveSettings } from "./settings.js";
import { Bell } from "./bell.js";
import { Keypad } from "./keypad.js";
import { Paster, copyText } from "./paste.js";
import { ByteLog } from "./bytelog.js";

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
const inputElement = /** @type {HTMLTextAreaElement} */ (byId("input"));
const keyInfoElement = byId("keyinfo");
const fullScreenButton = byId("fullscreen-button");
const keypadButton = byId("keypad-button");

/** Copy and paste are Command's on a Mac, Ctrl+Shift's elsewhere (keyboard.js). */
const mac = isMac(navigator);

/** The key display: each key's event shown in the status bar (?keys). */
const showKeys = new URLSearchParams(location.search).has("keys");
keyInfoElement.hidden = !showKeys;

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

/** A character cell's size in CSS pixels, as fit last measured it. */
const cell = { width: 9, height: 18 };

/**
 * The screen's size that fits the area: its width and height over a
 * character cell's, measured from ten M's in the terminal's font.
 *
 * @returns {[number, number]} columns and rows
 */
function fit() {
  const box = measureElement.getBoundingClientRect();
  cell.width = box.width / 10;
  cell.height = lineHeightFor(settings.fontSize);
  const columns = Math.floor(areaElement.clientWidth / cell.width);
  const rows = Math.floor(areaElement.clientHeight / cell.height);
  return [
    Math.min(Math.max(columns, MIN_COLUMNS), MAX_COLUMNS),
    Math.min(Math.max(rows, MIN_ROWS), MAX_ROWS),
  ];
}

let [columns, rows] = fit();
const terminal = new Terminal(columns, rows);
terminal.answerback = answerbackBytes(settings.answerback);

const renderer = new Renderer(screenElement, terminal);
const status = new StatusBar();
const bell = new Bell(screenElement);
bell.kind = settings.bell;

/** BEL characters the bell has answered (the core counts them). */
let bellsSeen = 0;

/**
 * The last of what govax sent and the page sent, for the test hook: 8
 * MiB each, as much as any test or capture reads, however long the
 * session.
 */
const LOG_KEEP = 8 << 20;
const received = new ByteLog(LOG_KEEP);
const sent = new ByteLog(LOG_KEEP);

/**
 * Sends bytes to govax, keeping a copy for the test hook.
 *
 * @param {ArrayLike<number>} bytes
 */
function send(bytes) {
  sent.push(bytes);
  connection.send(bytes);
}

const scheme = location.protocol === "https:" ? "wss:" : "ws:";

/** Connections made (the test hook's), the first at the page's load. */
let connections = 0;

/**
 * Opens a connection to govax: a new session, which the page's size
 * begins. A Return that made it (after a logout or a lost connection)
 * is sent once it is open, to start the login dialog, as the Return
 * typed at a VMS terminal does.
 *
 * @param {boolean} withReturn
 * @returns {Connection}
 */
function connect(firstKey) {
  connections++;
  const c = new Connection(`${scheme}//${location.host}/terminal`, {
    open() {
      c.control({ size: [columns, rows] });
      if (firstKey !== null) {
        send(firstKey);
      }
    },
    data(bytes) {
      received.push(bytes);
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
      status.showState(s, STATE_HINTS[s] ?? "");
      document.title = s === "connected" ? "govax" : `govax (${s})`;
    },
  });
  return c;
}

let connection = connect(null);
status.showState(connection.state);

// Leaving the page, by closing its tab or going to another page, hangs
// the line up, as switching a terminal off does: govax ends the session
// on it. A browser may keep a page it left, to show again at once if
// the user goes back (its back/forward cache), and would keep the page's
// connection open meanwhile, and the session with it. A page shown again
// that way finds its connection closed, and Return logs in again.
window.addEventListener("pagehide", () => connection.close());

/**
 * Return (or another key that begins VMS's login dialog) after a
 * session's end: a new connection and a new login, its first key the one
 * typed, with the screen's text kept and the modes a new session expects
 * (Terminal.softReset), and the window's size again if DECCOLM had
 * changed it.
 *
 * @param {number[]} firstKey
 */
function reconnect(firstKey) {
  paster.cancel();
  terminal.softReset();
  refit();
  renderer.invalidate();
  draw();
  connection = connect(firstKey);
}

/**
 * The keys that begin VMS's login dialog at a terminal nobody is logged
 * in at, by name, and their codes: Return, Ctrl/C, Ctrl/Y, and Ctrl/Z
 * (internal/logindialog). After a session's end they connect again.
 */
const LOGIN_KEYS = new Map([
  ["RETURN", [0x0d]],
  ["CTRL/C", [0x03]],
  ["CTRL/Y", [0x19]],
  ["CTRL/Z", [0x1a]],
]);

let drawPending = false;

/** Draws the screen at the browser's next frame, once however many changes come before it. */
function draw() {
  if (!drawPending) {
    drawPending = true;
    requestAnimationFrame(render);
  }
}

/**
 * How the screen is scaled to fit the area, as [x, y], or null when it
 * needn't be. The screen's size is the area's (fit), except after DECCOLM
 * has made it 80 or 132 columns (or a RIS has undone a DECCOLM), until
 * the area's size next changes (refit). Then its columns fill the area's
 * width exactly, as a VT100's do in either width, and its lines are
 * scaled as much, or less if they would no longer fit: so 132 columns in
 * a narrow window are smaller characters, and 80 in a wide one wider
 * characters on the same lines.
 *
 * @returns {[number, number] | null}
 */
function screenScale() {
  const size = terminal.screen.size();
  if (size.columns === columns && size.rows === rows) {
    return null;
  }
  const x = areaElement.clientWidth / (size.columns * cell.width);
  const y = Math.min(x, areaElement.clientHeight / (size.rows * cell.height));
  return [x, y];
}

/** Draws the screen (the rows that changed since the last frame) and the status bar. */
function render() {
  drawPending = false;
  renderer.draw();

  const scale = screenScale();
  const transform = scale === null ? "" : `scale(${scale[0]}, ${scale[1]})`;
  if (screenElement.style.transform !== transform) {
    screenElement.style.transform = transform;
  }

  // The text area follows the cursor, so an input method's window opens
  // beside it.
  const at = terminal.screen.cursor();
  const [sx, sy] = scale ?? [1, 1];
  inputElement.style.left = `${(at.col - 1) * cell.width * sx}px`;
  inputElement.style.top = `${(at.row - 1) * cell.height * sy}px`;

  const size = terminal.screen.size();
  status.showSize(size.columns, size.rows, scale === null ? "" : "DECCOLM");
  status.showLEDs(terminal.leds);
  keypad.showMode(terminal.screen.modes.keypadApplication);
}

/** Gives the keyboard's focus to the terminal (its text area). */
function focusTerminal() {
  inputElement.focus({ preventScroll: true });
}

/**
 * Shows whether the terminal has the keyboard's focus: the cursor blinks
 * while it has, and is an outline while it hasn't (another window, or
 * the settings panel, has the keys).
 */
function showFocus() {
  const elsewhere = document.activeElement instanceof Element && document.activeElement.closest("#settings") !== null;
  screenElement.classList.toggle("focused", document.hasFocus() && !elsewhere);
}

window.addEventListener("focus", showFocus);
window.addEventListener("blur", showFocus);
document.addEventListener("focusin", showFocus);
document.addEventListener("focusout", () => setTimeout(showFocus, 0));

// A click on the screen that selects nothing gives the terminal the keys
// back; one that selects text leaves the selection to be copied.
areaElement.addEventListener("mouseup", () => {
  const selection = window.getSelection();
  if (selection === null || selection.isCollapsed) {
    focusTerminal();
  }
});

/**
 * Makes the screen the size that fits the area, if it isn't, and tells
 * govax: after the area's size changes, or the font's. A screen DECCOLM
 * made 80 or 132 columns wide goes back to the area's size, and govax
 * hears of it, as of any resize.
 */
function refit() {
  const [c, r] = fit();
  const size = terminal.screen.size();
  if (c === columns && r === rows && size.columns === c && size.rows === r) {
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
    // The panel's own settings; the keypad's is the keypad button's.
    settings = { ...settings, fontSize: changed.fontSize, bell: changed.bell, answerback: changed.answerback };
    saveSettings(storage(), settings);
    terminal.answerback = answerbackBytes(settings.answerback);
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
    // The panel's field had the keys: the terminal takes them back.
    focusTerminal();
  },
);

/**
 * Sends a key the keyboard decoded: a character's byte, or a named key's
 * bytes in the terminal's present modes.
 *
 * @param {{name: string} | {text: string}} k
 */
function typeKey(k) {
  // With the session over, a key that begins VMS's login dialog
  // (Return, Ctrl/C, Ctrl/Y, Ctrl/Z) begins another; other keys do
  // nothing.
  if (connection.isOver()) {
    const first = "name" in k ? LOGIN_KEYS.get(k.name) : undefined;
    if (first !== undefined) {
      reconnect(first);
    }
    return;
  }
  // A key typed during a paste ends the paste.
  paster.cancel();
  if ("text" in k) {
    send(textBytes(k.text));
    return;
  }
  // BREAK has no code: govax's lines have no break condition to send.
  const code = terminal.key(k.name);
  if (code !== null) {
    send(textBytes(code));
  }
}

/** Sends pastes, and other text that arrives all at once, at a typist's pace. */
const paster = new Paster(send);

// The on-screen keypad: its keys sent as the same keys typed would be.
const keypad = new Keypad(
  byId("keypad"),
  (name) => {
    bell.unlock();
    typeKey({ name });
  },
  () => terminal.screen.modes.autoRepeat,
);

/**
 * Shows or hides the on-screen keypad; the screen's area, and so the
 * terminal, is narrower while it shows (the ResizeObserver below sees
 * it).
 *
 * @param {boolean} shown
 */
function showKeypad(shown) {
  keypad.show(shown);
  keypadButton.setAttribute("aria-pressed", String(shown));
}

showKeypad(settings.keypad);
refit(); // the screen first fitted the area without the keypad

keypadButton.addEventListener("click", () => {
  const shown = !keypad.isShown();
  showKeypad(shown);
  settings = { ...settings, keypad: shown };
  saveSettings(storage(), settings);
});

// A button in the status bar takes the focus when clicked; the terminal
// takes it back, unless the click opened the settings.
byId("status").addEventListener("click", () => {
  if (!panel.isOpen()) {
    focusTerminal();
  }
});

document.addEventListener("keydown", (e) => {
  // The settings panel's keys are its own.
  if (e.target instanceof Element && e.target.closest("#settings")) {
    return;
  }
  const k = decodeKey(e, mac);
  if (showKeys) {
    keyInfoElement.textContent = keyDescription(e, k);
  }
  if (k === null) {
    // The browser's paste (Cmd+V, or Ctrl+Shift+V off a Mac) goes to the
    // focused element: the terminal takes the focus first, if it hasn't
    // it (the screen's text was selected, say), so the paste comes to it.
    const pasteKey = e.code === "KeyV" && (mac ? e.metaKey : e.ctrlKey && e.shiftKey);
    if (pasteKey && document.activeElement !== inputElement) {
      focusTerminal();
    }
    return;
  }
  e.preventDefault();
  bell.unlock();

  // DECARM reset: a key held down sends once, its repeats ignored.
  if (e.repeat && !terminal.screen.modes.autoRepeat) {
    return;
  }
  typeKey(k);
});

/**
 * Sends the text that has arrived in the text area (an input method's
 * composition, a phone's keyboard, an insertion), as a paste is sent,
 * and empties it.
 */
function takeInput() {
  const text = inputElement.value;
  inputElement.value = "";
  paster.paste(text);
}

// A paste: the clipboard's text, typed at a typist's pace (paste.js), in
// place of the browser putting it in the text area.
document.addEventListener("paste", (e) => {
  if (e.target instanceof Element && e.target.closest("#settings")) {
    return;
  }
  e.preventDefault();
  paster.paste(e.clipboardData?.getData("text/plain") ?? "");
  focusTerminal();
});

// A copy of the screen's text: the browser's selection, each line's
// trailing blanks (the screen's empty cells) dropped.
document.addEventListener("copy", (e) => {
  const selection = window.getSelection();
  if (selection === null || selection.isCollapsed || !screenElement.contains(selection.anchorNode)) {
    return;
  }
  e.preventDefault();
  e.clipboardData?.setData("text/plain", copyText(selection.toString()));
});

inputElement.addEventListener("input", (e) => {
  // While an input method composes, the text isn't settled: it is sent
  // when the composition ends.
  if (!(e instanceof InputEvent && e.isComposing)) {
    takeInput();
  }
});
inputElement.addEventListener("compositionend", takeInput);

// Full screen: the page fills the display, and where the browser has the
// Keyboard Lock API (Chrome, Edge), the keys it otherwise keeps for
// itself (Ctrl+W, Ctrl+T, Ctrl+N, Escape) come to the terminal; Escape
// held down leaves full screen.
let keyboardLocked = false;

if (!document.fullscreenEnabled) {
  fullScreenButton.hidden = true;
}

fullScreenButton.addEventListener("click", () => {
  if (document.fullscreenElement) {
    document.exitFullscreen().catch(() => {});
  } else {
    document.documentElement.requestFullscreen({ navigationUI: "hide" }).catch(() => {});
  }
  focusTerminal();
});

document.addEventListener("fullscreenchange", () => {
  const full = document.fullscreenElement !== null;
  fullScreenButton.setAttribute("aria-pressed", String(full));
  /** @type {{lock?: () => Promise<void>, unlock?: () => void} | undefined} */
  const keyboard = /** @type {any} */ (navigator).keyboard;
  if (full && keyboard?.lock) {
    keyboard.lock().then(
      () => {
        keyboardLocked = document.fullscreenElement !== null;
      },
      () => {
        keyboardLocked = false;
      },
    );
  } else if (!full) {
    keyboard?.unlock?.();
    keyboardLocked = false;
  }
  focusTerminal();
});

// The screen follows its area's size: the window's, less the status bar
// and the keypad, in CSS pixels (so the browser's zoom changes it too).
// A resize sends one size, once the area has held still a moment, not
// every size a window passes through as its corner is dragged.
// A ResizeObserver also calls at once when it starts, and the area may
// be told of a change that leaves its size as it was: only a new size is
// a resize (one that would undo a DECCOLM).
let resizeTimer = 0;
let areaSize = `${areaElement.clientWidth}x${areaElement.clientHeight}`;

new ResizeObserver(() => {
  const now = `${areaElement.clientWidth}x${areaElement.clientHeight}`;
  if (now === areaSize) {
    return;
  }
  areaSize = now;
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(refit, RESIZE_DELAY_MS);
}).observe(areaElement);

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
 * A log's bytes from an offset, for the test hook.
 *
 * @param {ByteLog} log
 * @param {number} from
 */
function logged(log, from) {
  const r = log.from(from);
  return { data: byteString(r.bytes), start: r.start, end: log.end };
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
    /** how many connections the page has made */
    connections: () => connections,
    /**
     * What govax has sent from byte offset `from` on, a character a byte,
     * the offset its end is at, and the offset it starts at (later than
     * from if the start was dropped: the page keeps the last 8 MiB), for a
     * terminal script's capture.
     *
     * @param {number} [from]
     */
    received: (from = 0) => logged(received, from),
    /** the same for what the page has sent */
    sent: (from = 0) => logged(sent, from),
    /** a promise kept once the screen has been drawn, for a screenshot */
    drawn: () => new Promise((ok) => requestAnimationFrame(() => requestAnimationFrame(() => ok(true)))),
    /** the settings in use */
    settings: () => ({ ...settings }),
    /** the bell: how it rings, and how many rings it has made */
    bell: () => ({ kind: bell.kind, rung: bell.rung }),
    /** the on-screen keypad: whether it shows, and whether it shows EDT's names */
    keypad: () => ({ shown: keypad.isShown(), edt: keypad.showsEDT() }),
    /** whether a paste is still being sent */
    pasting: () => paster.busy(),
    /** whether the settings panel is open */
    settingsOpen: () => panel.isOpen(),
    /** the id of the element with the keyboard's focus ("input" is the terminal's) */
    focus: () => (document.activeElement instanceof Element ? document.activeElement.id : ""),
    /** whether the page is full screen, and the browser's keys are the page's */
    fullScreen: () => ({ full: document.fullscreenElement !== null, keyboardLocked }),
  }),
});

draw();
focusTerminal();
