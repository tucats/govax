# Phase 183 — The web terminal: the terminal in the browser

**Status:** planned 2026-12-14; not started.

This phase is part of the web terminal program (Phases 179 to 184).
The program's plan, survey, and decisions are in
[Phase 179](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md);
this doc refines that plan's entry for Phase 183. Where the two differ,
this doc wins, and its progress log says why. The program's "Rules for
every commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and the browsers'
behavior, and rewrites the subtasks before any other work starts.

## Goal

The page becomes a terminal a person is glad to use: the screen drawn
with its renditions and line attributes, filling the window and
following its size (Decision 12); the keyboard a VT100's, with the
Mac's keypad as PF1 to PF4 and the rest, and an on-screen keypad for a
keyboard without one (Decision 13); paste, copy, the bell; a status bar
saying whether the terminal is connected; and LOGOUT leaving a
terminal that Return logs in again (Decision 8). Each behavior is
tested in the browser through Phase 182's harness.

## What the page has

- **Rendering** (Decision 11): rows of runs, redrawn when changed,
  once a frame; bold, underline, blink, reverse, and their
  combinations; double-width and double-height lines; reverse screen;
  the cursor (a block, blinking, hidden when the window loses focus);
  the special graphics set.
- **The keyboard** (Decision 13): the main keys, Ctrl+keys, the arrows
  by DECCKM, the keypad by DECKPAM and by `code`, F1 to F4, auto-repeat
  and DECARM; what the browser keeps (A.9) and full screen with
  Keyboard Lock.
- **The on-screen keypad** and control-key buttons, laid out as a
  VT100's keypad, usable by mouse or touch; EDT's functions named on
  the keys while DECKPAM is set (a choice; the survey decides).
- **Size**: the cell measured, columns and rows from the window, the
  `size` message debounced, a font-size control, DECCOLM's 80 or 132
  columns (question 6's answer).
- **Paste, copy, bell**: paste paced as keys; selection and copy as
  text in the special graphics' Unicode; the bell as a flash, a sound,
  or nothing (a setting).
- **The status bar**: connected, logged out, lost; the keyboard LEDs
  (DECLL); the size; the settings (font size, bell, answerback),
  kept in the browser's local storage.
- **Connection states**: Return after a logout or a lost connection
  opens a new one and a new dialog.

## Subtasks (as now seen)

1. **The survey.** The first page as Phase 182 left it; DOM against
   canvas measured on EDT's scrolling at 132 × 50 in headless Chrome;
   the keyboard events Chrome and Safari give on a Mac for every key
   (a table, from a test page); Backspace's code as govax's console
   treats it; question 6's answer. Rewrite subtasks 2 to 10.
2. **Rendering.**
3. **The keyboard.**
4. **The on-screen keypad and control-key buttons.**
5. **Size, resizing, and DECCOLM.**
6. **Paste, copy, the bell, and the status bar.**
7. **Connection states** and Return to log in again.
8. **Browser tests of each**, through the harness, Chrome always and
   Safari where enabled.
9. **The author's first hands-on check**: a checklist (Safari and
   Chrome, the Mac's keypad, a laptop's keyboard with the on-screen
   keypad, resizing during EDT, copy and paste, sleep and wake), its
   results logged here.
10. **Documents**: the page's README, USERS-GUIDE.md's chapter begun.

## Where things stand

Not started.

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc).
