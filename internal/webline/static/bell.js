// @ts-check
//
// bell.js: the terminal's bell (BEL, Ctrl/G).
//
// A VT100 beeps. A web page that beeps unasked is unwelcome, so the page
// flashes the screen by default, and the settings offer a beep or
// nothing instead. The beep is made by the Web Audio API, a short tone
// from an oscillator, so there is no sound file to serve. A browser lets
// a page make a sound only after the person has used it (a key, a
// click), so the sound is readied by the first key (unlock).
//
// Several bells close together (a program ringing at a burst of errors)
// ring once: rings within MIN_INTERVAL_MS of the last are dropped.

/** Rings closer together than this are one. */
export const MIN_INTERVAL_MS = 100;

/** How long the flash lasts. */
const FLASH_MS = 120;

/** The beep: its pitch, length, and loudness (0 to 1). */
const BEEP_HZ = 880;
const BEEP_SECONDS = 0.12;
const BEEP_GAIN = 0.08;

/** The terminal's bell. */
export class Bell {
  /**
   * @param {HTMLElement} screen the element that flashes
   */
  constructor(screen) {
    /** @private */
    this.screen = screen;
    /** @type {import("./settings.js").BellKind} */
    this.kind = "flash";
    /** rings made (not dropped), for the test hook */
    this.rung = 0;
    /** @private when the last ring was made, by performance.now */
    this.last = -Infinity;
    /** @private @type {AudioContext | null} */
    this.audio = null;
    /** @private */
    this.flashTimer = 0;
  }

  /**
   * Readies the sound, from a person's key or click: a browser starts an
   * AudioContext only in answer to one.
   */
  unlock() {
    if (this.kind !== "sound") {
      return;
    }
    if (this.audio === null && typeof AudioContext === "function") {
      try {
        this.audio = new AudioContext();
      } catch {
        this.audio = null;
      }
    }
    if (this.audio !== null && this.audio.state === "suspended") {
      this.audio.resume().catch(() => {});
    }
  }

  /** Rings the bell, as the settings say, unless it rang just now. */
  ring() {
    const now = performance.now();
    if (this.kind === "none" || now - this.last < MIN_INTERVAL_MS) {
      return;
    }
    this.last = now;
    this.rung++;
    if (this.kind === "sound") {
      this.beep();
    } else {
      this.flash();
    }
  }

  /** @private The screen's colors inverted for a moment. */
  flash() {
    this.screen.classList.add("flash");
    clearTimeout(this.flashTimer);
    this.flashTimer = setTimeout(() => this.screen.classList.remove("flash"), FLASH_MS);
  }

  /** @private A short tone, if the browser has let the page make sound. */
  beep() {
    const a = this.audio;
    if (a === null || a.state !== "running") {
      return;
    }
    const osc = a.createOscillator();
    const gain = a.createGain();
    osc.type = "square";
    osc.frequency.value = BEEP_HZ;
    gain.gain.value = BEEP_GAIN;
    osc.connect(gain);
    gain.connect(a.destination);
    osc.start();
    osc.stop(a.currentTime + BEEP_SECONDS);
  }
}
