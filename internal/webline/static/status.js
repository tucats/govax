// @ts-check
//
// status.js: the status bar under the screen, and the settings panel it
// opens.
//
// The bar shows where the connection is (connecting, connected, logged
// out, lost), the four programmable LEDs a VT100's keyboard has, which
// the host lights with DECLL (ESC [ Ps q), and the screen's size in
// columns and rows. Its buttons open the settings, and (later subtasks)
// show the on-screen keypad and take the page to full screen.
//
// The settings panel changes the font's size, how the bell rings, and
// the answerback message (control characters written by name: <CR>);
// each change takes effect at once and is kept
// (settings.js). Keys typed in the panel are the panel's: main.js sends
// none of them to the host.

import {
  BELL_KINDS,
  MAX_ANSWERBACK_TEXT,
  MAX_FONT_SIZE,
  MIN_FONT_SIZE,
  cleanAnswerback,
} from "./settings.js";

/**
 * The words the bar shows for each of the connection's states
 * (connection.js).
 *
 * @type {Record<string, string>}
 */
export const STATE_WORDS = {
  connecting: "Connecting",
  connected: "Connected",
  loggedout: "Logged out",
  refused: "Login refused",
  shutdown: "govax has shut down",
  closed: "Connection lost",
};

/**
 * What the bar suggests in each state that ends a connection: Return
 * makes a new one (main.js).
 *
 * @type {Record<string, string>}
 */
export const STATE_HINTS = {
  loggedout: "press Return to log in",
  refused: "press Return to try again",
  shutdown: "press Return to connect again",
  closed: "press Return to connect again",
};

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

/** The status bar. */
export class StatusBar {
  constructor() {
    /** @private */
    this.state = byId("state");
    /** @private */
    this.size = byId("size");
    /** @private @type {HTMLElement[]} */
    this.leds = [...byId("leds").querySelectorAll(".led")].map((e) => /** @type {HTMLElement} */ (e));
    /** @private */
    this.shownLEDs = "";
    /** @private */
    this.shownSize = "";
  }

  /**
   * Shows the connection's state, and a hint of what to do about it.
   *
   * @param {string} state
   * @param {string} [hint]
   */
  showState(state, hint = "") {
    const words = STATE_WORDS[state] ?? state;
    this.state.textContent = hint === "" ? words : `${words}: ${hint}`;
    this.state.className = `state-${state}`;
  }

  /**
   * Lights the LEDs that are on (DECLL's L1 to L4).
   *
   * @param {boolean[]} on
   */
  showLEDs(on) {
    const key = on.map((x) => (x ? "1" : "0")).join("");
    if (key === this.shownLEDs) {
      return;
    }
    this.shownLEDs = key;
    this.leds.forEach((led, i) => led.classList.toggle("on", on[i] === true));
  }

  /**
   * Shows the screen's size, with a note when it isn't the window's
   * (DECCOLM's 80 or 132 columns).
   *
   * @param {number} columns
   * @param {number} rows
   * @param {string} [note]
   */
  showSize(columns, rows, note = "") {
    const text = `${columns}\u00d7${rows}` + (note === "" ? "" : ` (${note})`); // the multiplication sign
    if (text !== this.shownSize) {
      this.shownSize = text;
      this.size.textContent = text;
    }
  }
}

/**
 * The settings panel: opened and closed by the bar's Settings button,
 * each change handed to onChange at once.
 */
export class SettingsPanel {
  /**
   * @param {import("./settings.js").Settings} settings what the panel starts showing
   * @param {(s: import("./settings.js").Settings) => void} onChange
   * @param {() => void} onClose the panel closed: the terminal takes the keys again
   */
  constructor(settings, onChange, onClose) {
    /** @private */
    this.settings = { ...settings };
    /** @private */
    this.onChange = onChange;
    /** @private */
    this.onClose = onClose;
    /** @private */
    this.panel = byId("settings");
    /** @private */
    this.button = byId("settings-button");
    /** @private */
    this.fontSize = byId("font-size");
    /** @private */
    this.answerback = /** @type {HTMLInputElement} */ (byId("answerback"));

    this.button.addEventListener("click", () => (this.isOpen() ? this.close() : this.open()));
    byId("settings-close").addEventListener("click", () => this.close());
    byId("font-smaller").addEventListener("click", () => this.setFontSize(this.settings.fontSize - 1));
    byId("font-larger").addEventListener("click", () => this.setFontSize(this.settings.fontSize + 1));

    for (const kind of BELL_KINDS) {
      const radio = /** @type {HTMLInputElement} */ (byId(`bell-${kind}`));
      radio.addEventListener("change", () => {
        if (radio.checked) {
          this.change({ bell: kind });
        }
      });
    }

    this.answerback.maxLength = MAX_ANSWERBACK_TEXT;
    this.answerback.addEventListener("input", () => {
      const clean = cleanAnswerback(this.answerback.value);
      if (clean !== this.answerback.value) {
        this.answerback.value = clean;
      }
      this.change({ answerback: clean });
    });

    // Escape, or Return in the answerback, closes the panel.
    this.panel.addEventListener("keydown", (e) => {
      if (e.key === "Escape" || (e.key === "Enter" && e.target === this.answerback)) {
        e.preventDefault();
        this.close();
      }
    });

    this.show();
  }

  /** @returns {boolean} whether the panel is open */
  isOpen() {
    return !this.panel.hidden;
  }

  /** Opens the panel, the answerback's field taking the keys. */
  open() {
    this.show();
    this.panel.hidden = false;
    this.button.setAttribute("aria-expanded", "true");
  }

  /** Closes the panel; the terminal takes the keys again. */
  close() {
    if (!this.isOpen()) {
      return;
    }
    this.panel.hidden = true;
    this.button.setAttribute("aria-expanded", "false");
    this.onClose();
  }

  /**
   * @private
   * @param {number} size
   */
  setFontSize(size) {
    this.change({ fontSize: Math.min(Math.max(size, MIN_FONT_SIZE), MAX_FONT_SIZE) });
  }

  /**
   * @private
   * @param {Partial<import("./settings.js").Settings>} part
   */
  change(part) {
    this.settings = { ...this.settings, ...part };
    this.show();
    this.onChange({ ...this.settings });
  }

  /** @private Shows the settings' values in the panel. */
  show() {
    this.fontSize.textContent = `${this.settings.fontSize}`;
    for (const kind of BELL_KINDS) {
      /** @type {HTMLInputElement} */ (byId(`bell-${kind}`)).checked = this.settings.bell === kind;
    }
    if (document.activeElement !== this.answerback) {
      this.answerback.value = this.settings.answerback;
    }
  }
}
