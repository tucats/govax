# Phase 181 — The web terminal: the emulator's core

**Status:** planned 2026-12-14; not started.

This phase is part of the web terminal program (Phases 179 to 184).
The program's plan, survey, and decisions are in
[Phase 179](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md);
this doc refines that plan's entry for Phase 181. Where the two differ,
this doc wins, and its progress log says why. The program's "Rules for
every commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and the VT100 guide,
and rewrites the subtasks before any other work starts.

## Goal

A VT100 with the advanced video option, in JavaScript written from DEC's
*VT100 User Guide* (Decision 10): the bytes from the host in, the screen
(characters, renditions, line attributes, cursor, modes) and the
terminal's replies out, and a key's bytes in the present modes. It
touches no DOM, so node runs it, and it gives the same screen as
`vtscreen` for every byte stream govax has (Decision 15). Nothing is
copied from any other emulator.

## What the core has

- **The parser** (`parser.js`): the state machine that sorts bytes
  into printable characters, C0 controls (acting even within a
  sequence), ESC sequences with intermediates, and control sequences
  with parameters; CAN and SUB; parameter limits.
- **The screen** (`screen.js`): the grid at any size; the cursor and
  the last-column flag (autowrap's rule); erasing; the scrolling region
  and IND, RI, NEL, LF in it; DECSC and DECRC; origin mode; tab stops;
  SGR's renditions; DECDHL, DECDWL, and DECSWL; DECALN; DECSCNM; RIS;
  resizing, and DECCOLM's clear.
- **Character sets** (`charsets.js`): G0 and G1, SO and SI, the UK,
  ASCII, and special graphics sets, mapped to Unicode for display.
- **VT52 mode** and DECANM's way in and out.
- **Reports** (`reports.js`): DA, DECID, DSR, CPR, DECREQTPARM, the
  answerback, with vtscreen's values.
- **Keys** (`keys.js`): a key's name to its bytes by DECCKM, DECKPAM,
  LNM, and VT52 mode, the same table as vtscreen's `KeyCode`.
- **The picture**: the screen in vtscreen's picture form, for the
  cross-check and the browser tests.

## Subtasks (as now seen)

1. **The survey.** Read the guide's chapter 3 again beside
   `vtscreen`'s code and tests; list every sequence and mode, what
   vtscreen does, and what it logged as unconfirmed; choose the files'
   layout and the JavaScript style (modules, JSDoc, classes or plain
   functions); settle how node is found (`GOVAX_NODE`, `PATH`) and the
   minimum version. Rewrite subtasks 2 to 9.
2. **The parser**, with node tests of its states.
3. **The screen**: grid, cursor, wrap, erase, the scrolling region.
4. **Modes, tabs, renditions, line attributes.**
5. **Character sets and VT52 mode.**
6. **Reports and keys.**
7. **node tests** (`node --test`, no packages): each feature's screens
   worked by hand from the guide, never copied from a run; a Go test
   that runs them when node is present.
8. **The cross-check**: a node script that reads a byte stream and
   prints the picture after each step; a Go test feeding the same
   streams to vtscreen and comparing, over every capture in `testdata`
   (EDT's probes, the script corpus, conn177) and a corpus of streams
   written for the sequences no capture uses. A difference is a bug in
   one of the two: each is settled from the guide, vtscreen fixed too
   when it is vtscreen's.
9. **Documents**: the core's own README beside it (how it is built and
   tested, for a reader new to JavaScript), DEVIATIONS.md for
   unconfirmed points, CLAUDE.md's map.

## Where things stand

Not started.

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc).
