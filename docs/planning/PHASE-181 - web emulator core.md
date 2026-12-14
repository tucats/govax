# Phase 181 — The web terminal: the emulator's core

**Status:** planned and done 2026-12-14.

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

## The survey (subtask 1, 2026-12-14)

### What vtscreen has, against the guide

The guide's chapter 3 lists, under "Valid ANSI Mode Control
Sequences", CPR, CUB, CUD, CUF, CUP, CUU, DA, DECALN, DECANM, DECARM,
DECAWM, DECCKM, DECCOLM, DECDHL, DECDWL, DECID, DECINLM, DECKPAM,
DECKPNM, DECLL, DECOM, DECRC, DECREPTPARM, DECREQTPARM, DECSC,
DECSCLM, DECSCNM, DECSTBM, DECSWL, DECTST, DSR, ED, EL, HTS, HVP, IND,
LNM, NEL, RI, RIS, RM, SCS, SGR, SM, and TBC; under "Valid VT52 Mode
Control Sequences" the fifteen VT52 sequences; and table 3-10's
control characters. `internal/vtscreen` (Phase 165) carries out every
one of them, and its doc.go and the Phase 165 doc list them. Its
structure, file by file:

- `parse.go`: the state machine (ground, escape, escape with
  intermediates, control sequence, VT52's ESC Y line and column), with
  controls acting inside a sequence, ESC restarting, CAN and SUB
  ending one with the error character, C1 bytes (CSI, IND, NEL, HTS,
  RI) as their ESC forms, 0xA0 to 0xFF as Latin-1, parameters capped at
  16383, and a sequence of a form no VT100 has read to its end and
  ignored. The dispatch (`escDispatch`, `lineDispatch`, `csiDispatch`,
  `setPrivateMode`, `vt52Dispatch`) and the reports (DA, DSR, CPR,
  DECREPTPARM, the VT52 identify) are here too.
- `screen.go`: the grid, line sizes, the cursor and its pending wrap,
  DECSC's saved state, the scrolling region, tabs, modes, LEDs, bells,
  replies; `New`, `reset`, `setColumns` (DECCOLM's clear), `Resize`;
  writing, moving, scrolling, erasing, margins, line sizes, DECALN.
- `charset.go`: the three sets and table 3-9 as Unicode.
- `keys.go`: `KeyCode` by name and modes, tables 3-4 to 3-8 and the
  LK201's ESC [ n ~.
- `picture.go`: `Picture`, the form the cross-check compares.

The thirteen choices the guide leaves open (Phase 165's subtask 3 log)
and the five of the key encoder (its subtask 4) are the core's too: the
core is held to vtscreen, so it makes each the same way, and
DEVIATIONS.md's entry (subtask 9) lists them once for both.

### What the core adds or leaves

- **An answerback** (Decision 14): ENQ sends it; empty by default, so
  the core and vtscreen agree unless the page sets one.
- **Bytes as numbers.** The core takes a `Uint8Array` (a WebSocket's
  binary message) or any array of byte values, and for tests a string
  of code points below 256.
- **What Phase 183 needs** and the core leaves to it: which rows
  changed since the last frame (rendering's dirty rows), the cursor's
  visibility, and the bell's sound. The grid is kept as a row object
  per line (characters, renditions, line size), so dirty rows are a
  flag on each, added with rendering.
- **A state dump** for the cross-check: the picture leaves out the
  pending wrap, the rendition and character sets in use, DECSC's saved
  state, the tab stops, LEDs, bells, and modes not in its heading.
  vtscreen gains an exported `State()` giving them as text, and the core
  the same, so the cross-check compares everything, not only what
  shows. (vtscreen's API grows; nothing it does changes.)

### Layout and style

- **Where.** The core is `internal/webline/static/vt100/`, so the page
  (Phase 183, in `static/`) imports it and govax serves it, embedded,
  as it serves `index.html`. Its tests and the cross-check's node
  script are `internal/webline/jstest/`, outside `static/`, so they are
  never embedded or served.
- **Files** (Decision 10's, with one more): `parser.js` (the state
  machine only: it calls a handler's `print`, `control`, `esc`,
  `csi`, `vt52`, and `vt52Position`, and asks it whether the terminal
  is in VT52 mode); `screen.js` (the grid, cursor, region, tabs,
  renditions, line sizes, modes, and every operation on them);
  `charsets.js`; `reports.js` (the answers' texts); `keys.js`;
  `terminal.js` (the one more: `Terminal`, a Parser and a Screen, the
  dispatch of each sequence to the screen, the replies, bells, LEDs,
  and the answerback: vtscreen's parse.go less its state machine);
  `picture.js` (the picture and the state dump).
- **Style.** ES2020 modules served as written (`import`/`export`
  with relative `./name.js` paths, which both a browser and node
  resolve); classes for the parser, screen, and terminal, plain
  functions elsewhere; `// @ts-check` and JSDoc types on every export,
  so an editor checks types with no build step; `"use strict"` is
  implied by modules. Comments for a reader new to JavaScript and to
  the VT100, as the project's Go is commented.
- **node.** Found as `GOVAX_NODE`, if set, or `node` on `PATH`. The
  minimum is version 22: it runs a `.js` file with `import` as a
  module with no `package.json` (module detection) and has `node
  --test` and `node:test`'s `assert`. node 26.13 is installed here.
  The Go test that runs them (`internal/webline`'s `TestVT100Core`)
  skips, saying why, with no node or an older one, so the Go suite
  passes on a machine without it (the program's rule).
- **Tests.** `node:test` and `node:assert/strict`, no packages. Each
  file `jstest/NAME.test.js` tests one module; the Go test passes them
  to `node --test` by name. Each expected screen is worked by hand from
  the guide, never copied from a run; vtscreen's own cases, which were
  worked the same way, are carried over case for case, so that both
  models meet the same hand-worked expectations.

## Subtasks (rewritten by the survey)

1. **The survey** (done 2026-12-14).
2. **The parser** (`parser.js`), with node tests of its states
   through a recording handler, and the Go test that runs the node
   tests (`TestVT100Core`, moved here from subtask 7 so that every
   subtask's tests run in `go test` from the start) (done 2026-12-14).
3. **The screen and the terminal**: `screen.js`'s grid, cursor,
   writing and autowrap, the control characters, moving, scrolling and
   the region, erasing; `terminal.js` dispatching the sequences that
   use them; node tests (done 2026-12-14).
4. **Modes, tabs, renditions, line attributes**: SM and RM, the
   private modes with DECCOLM's clear and origin mode, HTS and TBC,
   SGR, DECDHL, DECDWL, DECSWL, DECALN, DECSC and DECRC, RIS and
   DECTST, resizing; node tests (done 2026-12-14).
5. **Character sets and VT52 mode** (`charsets.js`; the VT52
   dispatch); node tests (done 2026-12-14).
6. **Reports, keys, and the picture** (`reports.js`, `keys.js`,
   `picture.js`): DA, DECID, DSR, CPR, DECREQTPARM, the VT52
   identify, the answerback; every key in every mode; the picture and
   the state dump; node tests (done 2026-12-14).
7. **The tests' inventory**: every vtscreen test's cases have a node
   counterpart (a list in the log); a node test of random input (no
   exception, the cursor on the screen and within its line, the margins
   in order, as vtscreen's fuzz test checks); deliberate breaks of the
   core, each caught (done 2026-12-14).
8. **The cross-check**: vtscreen's `State()`; `jstest/crosscheck.js`,
   reading streams and printing the picture, state, and replies after
   each step; `TestVT100CrossCheck` feeding the same streams to
   vtscreen and comparing, over every capture in `testdata` (a step at
   each event line, `SET SIZE` resizing), a corpus written for the
   sequences no capture uses (`testdata/vt181`, in capture notation),
   and seeded random streams; and the key table in every mode. A
   difference is settled from the guide, vtscreen fixed when it is
   vtscreen's (done 2026-12-14).
9. **Documents**: `static/vt100/README.md` (how the core is built and
   tested, for a reader new to JavaScript), DEVIATIONS.md, CLAUDE.md's
   map, PLAN.md (done 2026-12-14).

## Where things stand

Done. The core is complete and held to vtscreen; nothing of it is
open. For Phase 183 (the page), as the survey noted:

- **Dirty rows.** Rendering rebuilds only rows that changed: a flag on
  each `Row` (set by every write, erase, and scroll, and by DECCOLM,
  resize, and the line sizes), cleared when the page draws.
- **The cursor's visibility and the bell's sound** are the page's.
- **DECARM** (auto repeat off) is a mode the core keeps
  (`modes.autoRepeat`); the keyboard is to honour it.
- **DECSCNM, blink, and the LEDs** are kept by the core; the page
  draws them.

Unconfirmed choices (the guide's open points, made as vtscreen makes
them) are DEVIATIONS.md's "[Phase 181] The web terminal's VT100
core".

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc).
- Subtask 1, the survey: vtscreen read beside the guide's chapter 3
  (every sequence in the guide's contents is there); the core's layout
  (`static/vt100/`, tests in `jstest/`), style, and node's minimum
  (22) settled; a `Terminal` (`terminal.js`) added to Decision 10's
  files for the dispatch, and `picture.js` for the picture; vtscreen to
  gain `State()` for the cross-check; the Go test runner moved to
  subtask 2; subtasks 2 to 9 rewritten.
- Subtask 2, the parser: `static/vt100/parser.js`, a `Parser` over a
  handler (`print`, `control`, `esc`, `csi`, `vt52`, `vt52Position`,
  and `vt52Mode`, which the parser asks after ESC). It keeps vtscreen's
  rules: controls act inside a sequence; ESC restarts; CAN and SUB
  abandon a sequence and go to the handler; an escape sequence's
  intermediates are passed whole (the terminal ignores two or more);
  parameters default to 0 and are capped at 16383; a marker other than
  first, a colon, or an intermediate makes a control sequence ignored;
  the C1 bytes CSI, IND, NEL, HTS, RI act as their ESC forms (and CSI
  starts a control sequence even in VT52 mode, as vtscreen's does),
  other C1 bytes are dropped; a byte above 0x9F ends a control sequence
  as its final. `jstest/parser.test.js`: 22 tests through a recording
  handler. `internal/webline/vt100_test.go`'s `TestVT100Core` runs
  `node --test` over `jstest/*.test.js` (node from `GOVAX_NODE` or
  `PATH`, version 22 or later, skipped otherwise; checked both ways,
  and that a failing node test fails it).
- Subtask 3, the screen and the terminal: `static/vt100/screen.js`
  (`Screen`: a `Row` per line, each a character and a rendition per
  column and the line's size; the cursor and its pending wrap; writing
  with autowrap's rule; BS, HT, LF, CR, IND, RI, NEL; CUU, CUD, CUF,
  CUB, CUP with origin mode's limits; scrolling within the region;
  ED, EL; DECSTBM; VT52's direct address and home, ready for subtask 5)
  and `terminal.js` (`Terminal`, the parser's handler: the control
  characters, IND, NEL, RI, and the control sequences for those; BELs
  counted; the replies kept as bytes for `takeReplies`). Its `write`
  takes a `Uint8Array`, an array of bytes, or a string of characters
  below U+0100. `jstest/screen.test.js`: vtscreen's hand-worked cases
  for power-up, autowrap, the controls, scrolling, the region, the
  cursor's moves, erasing, embedded controls, and ignored sequences
  (10 tests), with `jstest/helpers.js` for `run`, `wantText`, and
  `wantCursor`.
- Subtask 4, modes, tabs, renditions, line attributes: the screen's
  `resize`, `setTabStop`, `clearTabStop`, `clearAllTabStops`,
  `setLineSize`, `alignment`, `saveCursor`, `restoreCursor` (DECSC's
  copy taken whole, its character sets' array too, so a later SCS
  can't reach it); the terminal's DECSC, DECRC, HTS, RIS, DECKPAM,
  DECKPNM, ESC # (DECDHL, DECSWL, DECDWL, DECALN), SGR, SM and RM's
  LNM, the private modes 1 to 9 (DECCOLM's clear, DECOM's home,
  DECAWM's reset dropping a pending wrap), TBC, DECLL (the LEDs, on
  the terminal), DECTST, and `reset` and `resize`.
  `jstest/modes.test.js`: 14 tests, vtscreen's cases (the parts of
  DECSC's and RIS's that touch the character sets come with subtask 5)
  and three more worked by hand: DECTST with a first parameter other
  than 2, and DECSC's cursor kept on a smaller screen.
- Subtask 5, character sets and VT52 mode: `static/vt100/charsets.js`
  (`Charset`, `charsetFor` with the alternate ROM sets as vtscreen
  takes them, table 3-9 as Unicode written as `\u` escapes so the file
  stays ASCII, `translate` with 0xA0 to 0xFF as Latin-1 in any set);
  the terminal's SCS for G0 and G1, SO and SI, printing through the set
  in use, and the VT52 dispatch (the cursor moves, graphics mode in and
  out, home, reverse line feed, the two erases, identify, the keypad
  modes, ESC <). `jstest/charsets.test.js`: 10 tests, vtscreen's cases
  and three more worked by hand (SO saved by DECSC and an SCS after
  DECSC not reaching the saved sets; RIS putting the sets back; ESC Y
  past the screen's edge).
- Subtask 6, reports, keys, and the picture: `static/vt100/reports.js`
  (DA's and DECID's `ESC [ ? 1 ; 2 c`, the VT52 identify, DSR 5's
  ready, CPR, DECREPTPARM for sol 0 and 1); the terminal's DA (a
  parameter other than 0 is a report, not answered), DECID, DSR with
  origin mode's CPR, DECREQTPARM, and ENQ sending `answerback` (empty
  by default, so nothing, as vtscreen); `keys.js` (`keyCode` by name
  and modes, vtscreen's table and rules, BREAK giving null and an
  unknown name a `KeyError`; `isKey`; `keyNames`, sorted by code as Go
  sorts), and the terminal's `key`; `picture.js` (`picture`, vtscreen's
  form character for character, and `state`, the hidden state: the
  pending wrap, the rendition and sets in use, DECSC's saved cursor,
  every mode, the tab stops, LEDs, bells; vtscreen gains the same in
  subtask 8). Tests: `reports.test.js` (3), `keys.test.js` (8, every
  case of vtscreen's keys_test.go but ParseKeyRepeat, which is the
  script language's, not the terminal's), `picture.test.js` (5: two of
  vtscreen's, and three worked by hand for the line sizes' notes and
  the state). One hand working was wrong the first time (a column 20
  taken as the last after DECCOLM had made the screen 132 wide); the
  model was right, and the case now writes in column 132.
- Subtask 7, the tests' inventory. Every vtscreen test has its node
  counterpart: TestPowerUp, TestControlCharacters, TestScrolling,
  TestScrollingRegion, TestCursorMovement, TestErase,
  TestEmbeddedControls, TestIgnoredSequences in `screen.test.js`;
  TestPrintAndAutowrap in `screen.test.js` and (DECAWM reset)
  `modes.test.js`; TestOriginMode in `modes.test.js` and (its CPR)
  `reports.test.js`; TestTabStops, TestRendition, TestModes,
  TestColumns, TestLineSize, TestAlignmentAndReset, TestLEDs,
  TestResize in `modes.test.js`; TestSaveRestore in `modes.test.js`
  and (the sets) `charsets.test.js`; TestCharacterSets, TestVT52Mode,
  TestEightBit in `charsets.test.js`; TestReplies in
  `reports.test.js`; TestFunctionKeys, TestCursorKeys, TestKeypad,
  TestControlKeys, TestLK201Keys, TestKeyErrors, TestKeyNames,
  TestScreenKey in `keys.test.js` (TestParseKeyRepeat is the script
  language's, not the terminal's); TestPicture in `picture.test.js`;
  FuzzScreen's seeds and its saved input in `random.test.js`.
  - `random.test.js`: 3,000 seeded random streams (mostly pieces of
    sequences, some any byte) at four sizes, a resize in the middle of
    a fifth of them, each checked as FuzzScreen checks (no exception,
    the cursor on the screen and within its line, the margins in
    order, the rows whole) and drawn as a picture and a state. It found
    a bug in **both** models at once: a resize narrower than a doubled
    line's position left the cursor past the line's half-width
    (vtscreen's `Resize` keeps the cursor within the columns, not the
    line). Both now fit the cursor to its line; vtscreen's TestResize
    and `modes.test.js` each have the case (vtscreen's fails without
    the fix). It changes nothing any capture or oracle sees: no
    session resizes with the cursor on a doubled line.
  - Deliberate breaks, each caught by the tests named: tab stops a
    column early (4 tests), CUU ignoring the top margin (1), autowrap
    never pending (3), no parameter cap (1), CAN and SUB not ending a
    sequence (2), DECCKM without DECKPAM (2), SO not shifting (3), a
    wrong corner in table 3-9 (2), CPR ignoring origin mode (1), the
    picture's row numbers (2), and DECRC sharing the saved cursor
    rather than copying it, which no test caught at first: a test of
    DECRC twice, with the rendition changed between, now does.
  - The tool that wrote the files had turned the `\u` escapes of
    table 3-9, the error character, and the tests' expected screens
    into the characters themselves, so the files weren't the plain
    ASCII `charsets.js`'s comment says. They are escapes again, and
    `TestVT100CoreASCII` (Go, no node needed) keeps the core and its
    tests ASCII.
- Subtask 8, the cross-check. vtscreen's `State()` (picture.go, with
  `TestState`, the same two cases as `picture.test.js`) writes the
  hidden state as the core's `state` does. `jstest/crosscheck.js`
  reads a JSON file of streams (each a size and steps: bytes, or a
  resize) and writes, to a file the test names (node may write a pipe
  asynchronously), a JSON line per step: the picture, the state, and
  the replies. `internal/webline/vt100_cross_test.go`:
  - `TestVT100CrossCheck` gathers every `*.capture` in testdata (a
    step at each run of output between event lines, `SET SIZE`
    resizing; 80 by 24 to begin with, termscript's default), every
    ttprobe `*.raw` log (`termscript.ReadRecord`: a step for each
    case's lead and each piece's output), `testdata/vt181`'s streams,
    and 2,000 seeded random streams (math/rand/v2's PCG, with resizes
    between steps), runs them through crosscheck.js and vtscreen, and
    compares after each step, reporting a stream's first difference
    with the step's event line. 2,082 streams, 20,395 steps, about a
    second. **No difference**: the two models agree on everything,
    from the first run.
  - `TestVT100CrossCheckKeys`: the same key names, and every key's code
    in all sixteen combinations of DECANM, DECCKM, DECKPAM, and LNM.
  - Since a check that never fails proves nothing, it was broken on
    purpose: CUP's column one short (caught by every capture, at the
    first CPR); EL 1 sparing the cursor's cell (*not* caught: no capture
    sends EL 1, and the random streams hadn't); a scan of the captures'
    sequences found what else they never send (ESC D and E, SCS for G0,
    ESC #, ED 1 and EL 1, TBC, DECLL, DECREQTPARM, DECTST, RIS, DECAWM
    reset, LNM, VT52 mode, CAN and SUB, most C1 controls).
    `testdata/vt181` (ten streams, with a README) covers them: EL 1 is
    then caught by `erase.stream`, VT52's ESC I by `vt52.stream`, SCS
    for G0 by `charsets.stream`, DECDHL by `lines.stream`, DECREPTPARM
    for sol 1 by `reports.stream` alone, and the resize of subtask 7 by
    `resize.stream`.
- Subtask 9, the documents: the core's README is
  `internal/webline/jstest/README.md`, not in `static/vt100/` as
  planned, since everything under `static/` is served to browsers;
  `terminal.js` and webline's doc.go ("The page's VT100") point to it.
  DEVIATIONS.md's "[Phase 181] The web terminal's VT100 core" lists the
  open points both models share. CLAUDE.md's map (webline, vtscreen)
  and its phase paragraph; PLAN.md's row and summary. Phase 181 is
  done.
