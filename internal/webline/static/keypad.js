// @ts-check
//
// keypad.js: a VT100's keypad on the screen, and the keys a browser
// keeps for itself.
//
// A laptop's keyboard has no keypad, and EDT is edited with one. The
// on-screen keypad is a VT100's (the guide's figure 3-3): PF1 to PF4
// across the top, then 7 8 9 -, 4 5 6 comma, 1 2 3 and a tall ENTER, a
// wide 0 and the period; above it the VT100's four arrow keys, and below
// it buttons for the control keys a browser may keep (Ctrl+W, Ctrl+T, on
// Windows and Linux) or a laptop lacks (BACKSPACE and LINEFEED are keys
// of their own on a VT100). A key is pressed by the mouse, a pen, or a
// finger; held, it repeats as a VT100's keys do, unless the host has
// turned auto repeat off (DECARM).
//
// While the host has the keypad in application mode (DECKPAM), the keys
// show EDT's functions as EDT's keypad diagram does (HELP in keypad
// mode, and internal/bootdata/files/edthelp/keypad.hlp): each key's
// function, and below the line its function after GOLD (PF1). EDT is the
// keypad's one user in govax.
//
// The layout is data (KEYPAD_KEYS, ARROW_KEYS, CONTROL_KEYS), which node
// tests (jstest/keypad.test.js); the Keypad class builds it in the page.
// A key's name is a VT100 key's name as keys.js knows it, so main.js
// sends what the same key on a keyboard would.

/**
 * A key of the keypad: its VT100 name, the legend on its cap, EDT's
 * function and GOLD function for it, and its place in the keypad's grid
 * (columns and rows counted from 1; a key may span two).
 *
 * @typedef {object} PadKey
 * @property {string} name the VT100 key (keys.js)
 * @property {string} legend what the key's cap says
 * @property {string} edt EDT's function
 * @property {string} gold EDT's function after GOLD ("" for none)
 * @property {number} col
 * @property {number} row
 * @property {number} [cols] columns it spans (1 if not given)
 * @property {number} [rows] rows it spans (1 if not given)
 */

/** @type {PadKey[]} the keypad, as a VT100's */
export const KEYPAD_KEYS = [
  { name: "PF1", legend: "PF1", edt: "GOLD", gold: "", col: 1, row: 1 },
  { name: "PF2", legend: "PF2", edt: "HELP", gold: "", col: 2, row: 1 },
  { name: "PF3", legend: "PF3", edt: "FNDNXT", gold: "FIND", col: 3, row: 1 },
  { name: "PF4", legend: "PF4", edt: "DEL L", gold: "UND L", col: 4, row: 1 },
  { name: "KP7", legend: "7", edt: "PAGE", gold: "COMMAND", col: 1, row: 2 },
  { name: "KP8", legend: "8", edt: "SECT", gold: "FILL", col: 2, row: 2 },
  { name: "KP9", legend: "9", edt: "APPEND", gold: "REPLACE", col: 3, row: 2 },
  { name: "KPMINUS", legend: "-", edt: "DEL W", gold: "UND W", col: 4, row: 2 },
  { name: "KP4", legend: "4", edt: "ADVANCE", gold: "BOTTOM", col: 1, row: 3 },
  { name: "KP5", legend: "5", edt: "BACKUP", gold: "TOP", col: 2, row: 3 },
  { name: "KP6", legend: "6", edt: "CUT", gold: "PASTE", col: 3, row: 3 },
  { name: "KPCOMMA", legend: ",", edt: "DEL C", gold: "UND C", col: 4, row: 3 },
  { name: "KP1", legend: "1", edt: "WORD", gold: "CHNGCASE", col: 1, row: 4 },
  { name: "KP2", legend: "2", edt: "EOL", gold: "DEL EOL", col: 2, row: 4 },
  { name: "KP3", legend: "3", edt: "CHAR", gold: "SPECINS", col: 3, row: 4 },
  { name: "ENTER", legend: "ENTER", edt: "ENTER", gold: "SUBS", col: 4, row: 4, rows: 2 },
  { name: "KP0", legend: "0", edt: "LINE", gold: "OPEN LINE", col: 1, row: 5, cols: 2 },
  { name: "KPPERIOD", legend: ".", edt: "SELECT", gold: "RESET", col: 3, row: 5 },
];

/**
 * A button that isn't a keypad key: its VT100 name, its legend, and what
 * it does, for the button's tooltip.
 *
 * @typedef {object} ButtonKey
 * @property {string} name
 * @property {string} legend
 * @property {string} title
 */

/** @type {ButtonKey[]} the VT100's arrow keys, in its order */
export const ARROW_KEYS = [
  { name: "UP", legend: "\u2191", title: "Up arrow" }, // an arrow up
  { name: "DOWN", legend: "\u2193", title: "Down arrow" }, // an arrow down
  { name: "LEFT", legend: "\u2190", title: "Left arrow" }, // an arrow left
  { name: "RIGHT", legend: "\u2192", title: "Right arrow" }, // an arrow right
];

/** @type {ButtonKey[]} the control keys a browser may keep, and a VT100's keys a laptop lacks */
export const CONTROL_KEYS = [
  { name: "CTRL/C", legend: "Ctrl/C", title: "Ctrl/C: cancel" },
  { name: "CTRL/Y", legend: "Ctrl/Y", title: "Ctrl/Y: interrupt" },
  { name: "CTRL/T", legend: "Ctrl/T", title: "Ctrl/T: the process's status" },
  { name: "CTRL/Z", legend: "Ctrl/Z", title: "Ctrl/Z: end of file; EDT's line mode" },
  { name: "CTRL/W", legend: "Ctrl/W", title: "Ctrl/W: display the screen again" },
  { name: "CTRL/U", legend: "Ctrl/U", title: "Ctrl/U: erase the line" },
  { name: "CTRL/O", legend: "Ctrl/O", title: "Ctrl/O: output off and on" },
  { name: "ESCAPE", legend: "Esc", title: "Escape" },
  { name: "BACKSPACE", legend: "BS", title: "BACKSPACE (Ctrl/H): to the start of the line" },
  { name: "LINEFEED", legend: "LF", title: "LINEFEED (Ctrl/J): erase to the start of a word" },
  { name: "TAB", legend: "Tab", title: "Tab" },
  { name: "DELETE", legend: "Del", title: "DELETE: erase a character" },
];

/** A held key's first repeat comes after this, then one each REPEAT_MS. */
export const REPEAT_DELAY_MS = 500;
export const REPEAT_MS = 50;

/**
 * Every key the on-screen keypad has, by name: the keypad's, the
 * arrows', and the buttons'.
 *
 * @returns {string[]}
 */
export function keypadNames() {
  return [...ARROW_KEYS, ...KEYPAD_KEYS, ...CONTROL_KEYS].map((k) => k.name);
}

/** The on-screen keypad. */
export class Keypad {
  /**
   * Builds the keypad in element (emptied first).
   *
   * @param {HTMLElement} element the keypad's place in the page
   * @param {(name: string) => void} press sends a key, by its VT100 name
   * @param {() => boolean} autoRepeat whether held keys repeat (DECARM)
   */
  constructor(element, press, autoRepeat) {
    /** @private */
    this.element = element;
    /** @private */
    this.press = press;
    /** @private */
    this.autoRepeat = autoRepeat;
    /** @private */
    this.repeatTimer = 0;
    /** @private */
    this.edt = false;

    element.replaceChildren();

    const arrows = this.group("arrows", "The arrow keys");
    for (const k of ARROW_KEYS) {
      arrows.appendChild(this.button(k.name, k.legend, k.title));
    }

    const pad = this.group("pad", "The keypad");
    for (const k of KEYPAD_KEYS) {
      const b = this.button(k.name, k.legend, k.name === k.legend ? k.name : `${k.name} (${k.legend})`);
      b.style.gridColumn = `${k.col} / span ${k.cols ?? 1}`;
      b.style.gridRow = `${k.row} / span ${k.rows ?? 1}`;
      // EDT's names, shown only in keypad application mode (terminal.css).
      const fn = document.createElement("span");
      fn.className = "fn";
      fn.textContent = k.edt;
      const gold = document.createElement("span");
      gold.className = "gold";
      gold.textContent = k.gold;
      b.append(fn, gold);
      pad.appendChild(b);
    }

    const controls = this.group("controls", "Control keys");
    for (const k of CONTROL_KEYS) {
      controls.appendChild(this.button(k.name, k.legend, k.title));
    }

    // A press is over when the pointer is lifted, leaves, or is taken
    // away (a touch become a scroll); its repeats stop.
    for (const kind of ["pointerup", "pointercancel", "lostpointercapture"]) {
      element.addEventListener(kind, () => this.release());
    }
  }

  /** @returns {boolean} whether the keypad shows */
  isShown() {
    return !this.element.hidden;
  }

  /**
   * Shows or hides the keypad.
   *
   * @param {boolean} shown
   */
  show(shown) {
    this.element.hidden = !shown;
    if (!shown) {
      this.release();
    }
  }

  /**
   * Shows EDT's functions on the keys, or the keys' own legends alone: the
   * former while the keypad is in application mode (DECKPAM).
   *
   * @param {boolean} application
   */
  showMode(application) {
    if (application !== this.edt) {
      this.edt = application;
      this.element.classList.toggle("edt", application);
    }
  }

  /** @returns {boolean} whether EDT's functions show */
  showsEDT() {
    return this.edt;
  }

  /**
   * @private
   * @param {string} className
   * @param {string} label
   * @returns {HTMLElement}
   */
  group(className, label) {
    const g = document.createElement("div");
    g.className = className;
    g.setAttribute("role", "group");
    g.setAttribute("aria-label", label);
    this.element.appendChild(g);
    return g;
  }

  /**
   * A key's button. It never takes the focus (the terminal keeps the
   * keys), and it acts when pressed, not when released, as a key does.
   *
   * @private
   * @param {string} name
   * @param {string} legend
   * @param {string} title
   * @returns {HTMLButtonElement}
   */
  button(name, legend, title) {
    const b = document.createElement("button");
    b.type = "button";
    b.tabIndex = -1;
    b.dataset.key = name;
    b.title = title;
    const cap = document.createElement("span");
    cap.className = "legend";
    cap.textContent = legend;
    b.appendChild(cap);
    b.addEventListener("pointerdown", (e) => {
      e.preventDefault(); // no focus taken, no text selected
      try {
        b.setPointerCapture(e.pointerId);
      } catch {
        // A pointer the browser doesn't know (a test's event): no capture.
      }
      this.release();
      this.press(name);
      this.repeatTimer = setTimeout(() => this.repeat(name), REPEAT_DELAY_MS);
    });
    // A click with no pointer (a screen reader's, or the keyboard's on a
    // focused button) presses the key once.
    b.addEventListener("click", (e) => {
      if (e.detail === 0) {
        this.press(name);
      }
    });
    return b;
  }

  /**
   * @private
   * @param {string} name
   */
  repeat(name) {
    if (!this.autoRepeat()) {
      return;
    }
    this.press(name);
    this.repeatTimer = setTimeout(() => this.repeat(name), REPEAT_MS);
  }

  /** @private The held key let go: no more repeats. */
  release() {
    clearTimeout(this.repeatTimer);
    this.repeatTimer = 0;
  }
}
