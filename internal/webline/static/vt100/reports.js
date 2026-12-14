// @ts-check
//
// reports.js: what the VT100 answers when the host asks about it.
//
// Some sequences are questions: DA and DECID (what are you?), DSR (are
// you working? where is the cursor?), DECREQTPARM (how is the line
// set?), VT52 mode's identify, and the ENQ control character (the
// answerback message). The terminal answers by sending bytes back, as if
// they were typed; VMS asks some of them at login and at SET
// TERMINAL/INQUIRE, and takes a VT100's answers as a VT100's. The
// answers here are govax's internal/vtscreen's, so the two models say the
// same (Phase 165's doc gives the reasons for each).

/**
 * The answer to DA (ESC [ c, or ESC [ 0 c) and DECID (ESC Z): "I am a
 * VT100 with the advanced video option" (the guide's DA: class 1, option
 * 2).
 */
export const DEVICE_ATTRIBUTES = "\x1b[?1;2c";

/** VT52 mode's answer to identify (ESC Z): "I am a VT52". */
export const VT52_IDENTIFY = "\x1b/Z";

/** DSR 5's answer: the terminal is ready, with no malfunctions. */
export const STATUS_READY = "\x1b[0n";

/**
 * DSR 6's answer, the cursor position report (CPR): the line and
 * column, counted from 1 (the line from the top margin in origin mode,
 * which the caller works out).
 *
 * @param {number} line
 * @param {number} column
 */
export function cursorPositionReport(line, column) {
  return `\x1b[${line};${column}R`;
}

/**
 * DECREPTPARM, the answer to DECREQTPARM (ESC [ sol x): a report (2 when
 * the request's sol is 0, so the terminal may also report unasked; 3
 * when it is 1, only on request), no parity (1), 8 bits (1), 9600 baud
 * each way (112), the bit rate multiplier 16 (1), and no STP switches
 * (0). Any other sol is no request: the answer is empty.
 *
 * @param {number} sol
 */
export function terminalParameters(sol) {
  switch (sol) {
    case 0:
      return "\x1b[2;1;1;112;112;1;0x";
    case 1:
      return "\x1b[3;1;1;112;112;1;0x";
  }
  return "";
}
