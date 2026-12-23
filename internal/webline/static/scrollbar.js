// @ts-check
//
// scrollbar.js: the scroll bar beside the screen, for the scrollback
// (scrollback.js).
//
// It is the page's own, a track and a thumb drawn in terminal.css's
// colors, not the browser's: the screen is never taller than its area
// (main.js draws the view's lines into the same rows), so there is
// nothing for the browser to scroll, and the page's own bar looks the
// same in every browser and on every system, a column of fixed width
// docked at the screen's right as the keypad is. While it shows, the
// screen's area, and so the terminal, is that much narrower.
//
// The thumb is dragged to move the view; a press on the track above or
// below it moves the view a screenful, and repeats while held, as a
// desktop's scroll bars do. The wheel (main.js) and Shift with Page Up,
// Page Down, Home, and End move it too.

import { offsetForThumb, thumb } from "./scrollback.js";

/** How long a press on the track waits before it repeats, and between repeats. */
const REPEAT_DELAY_MS = 350;
const REPEAT_EVERY_MS = 60;

/** The scroll bar. */
export class ScrollBar {
  /**
   * @param {HTMLElement} element the bar's element, holding the thumb
   * @param {object} on what the bar asks for
   * @param {(offset: number) => void} on.scrollTo the view at offset lines above the screen (a drag)
   * @param {(pages: number) => void} on.page the view a screenful back (1) or forward (-1)
   */
  constructor(element, on) {
    /** @private */
    this.element = element;
    /** @private */
    this.on = on;
    /** @private @type {HTMLElement} */
    this.thumbElement = /** @type {HTMLElement} */ (element.querySelector(".thumb"));
    /** @private the last update's figures, which a drag and a held press read */
    this.figures = { rows: 0, length: 0, offset: 0 };
    /** @private what update last drew, so an unchanged bar isn't drawn again */
    this.drawn = "";
    /** @private @type {number | null} during a drag, the pointer's distance below the thumb's top */
    this.grip = null;
    /** @private */
    this.repeatTimer = 0;

    this.thumbElement.addEventListener("pointerdown", (e) => this.startDrag(e));
    this.thumbElement.addEventListener("pointermove", (e) => this.drag(e));
    this.thumbElement.addEventListener("pointerup", (e) => this.endDrag(e));
    this.thumbElement.addEventListener("pointercancel", (e) => this.endDrag(e));
    element.addEventListener("pointerdown", (e) => this.pressTrack(e));
    element.addEventListener("pointerup", () => this.stopRepeat());
    element.addEventListener("pointerleave", () => this.stopRepeat());
    element.addEventListener("pointercancel", () => this.stopRepeat());
  }

  /** @returns {boolean} whether the bar shows */
  isShown() {
    return !this.element.hidden;
  }

  /**
   * Shows or hides the bar; the area beside it is narrower or wider for
   * it, which main.js's ResizeObserver sees.
   *
   * @param {boolean} shown
   */
  show(shown) {
    this.element.hidden = !shown;
    this.drawn = "";
  }

  /**
   * Places the thumb for the screen's rows, the lines kept, and the
   * view's offset, and tells assistive technology where the view is.
   *
   * @param {number} rows
   * @param {number} length
   * @param {number} offset
   */
  update(rows, length, offset) {
    this.figures = { rows, length, offset };
    if (this.element.hidden) {
      return;
    }
    const track = this.element.clientHeight;
    const key = `${track}|${rows}|${length}|${offset}`;
    if (key === this.drawn) {
      return;
    }
    this.drawn = key;
    const t = thumb(track, rows, length, offset);
    this.thumbElement.style.top = `${t.top}px`;
    this.thumbElement.style.height = `${t.height}px`;
    this.element.classList.toggle("empty", length === 0);
    this.element.classList.toggle("back", offset > 0);
    // The ARIA scroll bar's value: the view's first line, from the oldest
    // (0) to the live screen (length).
    this.element.setAttribute("aria-valuemax", String(length));
    this.element.setAttribute("aria-valuenow", String(length - offset));
  }

  /**
   * @private
   * @param {PointerEvent} e
   */
  startDrag(e) {
    if (e.button !== 0 || this.figures.length === 0) {
      return;
    }
    e.preventDefault();
    e.stopPropagation(); // not a press on the track
    this.grip = e.clientY - this.thumbElement.getBoundingClientRect().top;
    this.thumbElement.setPointerCapture(e.pointerId);
    this.element.classList.add("dragging");
  }

  /**
   * @private
   * @param {PointerEvent} e
   */
  drag(e) {
    if (this.grip === null) {
      return;
    }
    const y = e.clientY - this.element.getBoundingClientRect().top - this.grip;
    const { rows, length } = this.figures;
    this.on.scrollTo(offsetForThumb(y, this.element.clientHeight, rows, length));
  }

  /**
   * @private
   * @param {PointerEvent} e
   */
  endDrag(e) {
    if (this.grip === null) {
      return;
    }
    this.grip = null;
    if (this.thumbElement.hasPointerCapture(e.pointerId)) {
      this.thumbElement.releasePointerCapture(e.pointerId);
    }
    this.element.classList.remove("dragging");
  }

  /**
   * A press on the track: a screenful toward the press, repeated while
   * the press is held and the thumb hasn't reached it.
   *
   * @private
   * @param {PointerEvent} e
   */
  pressTrack(e) {
    if (e.button !== 0 || e.target !== this.element) {
      return;
    }
    e.preventDefault();
    const y = e.clientY;
    const step = () => {
      const box = this.thumbElement.getBoundingClientRect();
      if (y < box.top) {
        this.on.page(1);
        return true;
      }
      if (y > box.bottom) {
        this.on.page(-1);
        return true;
      }
      return false;
    };
    this.stopRepeat();
    if (!step()) {
      return;
    }
    const repeat = () => {
      if (step()) {
        this.repeatTimer = setTimeout(repeat, REPEAT_EVERY_MS);
      }
    };
    this.repeatTimer = setTimeout(repeat, REPEAT_DELAY_MS);
  }

  /** @private */
  stopRepeat() {
    clearTimeout(this.repeatTimer);
    this.repeatTimer = 0;
  }
}
