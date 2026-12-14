# script165 — terminal scripts

Fixtures for Phase 165's terminal scripts
(`docs/planning/PHASE-165 - terminal scripts.md`): scripts in
`internal/termscript`'s grammar and the captures they are expected to
make. Expected captures use the type `.capture`, since `*.out` is ignored
by git.

Every expected capture here was worked out by hand from the capture's
rules (the phase doc's Decision 4) and govax's known output, then compared
with a run; none was copied from a run unchecked.

## Running the examples

`session.script` and `fullscreen.script` are examples for users. Copy
this directory, and in the copy run

```sh
govax --script session.script
govax --script fullscreen.script
```

Each writes its capture beside the script (`session.out`,
`fullscreen.out`) and exits with status 0 when every wait and check was
met. Compare a capture with its expected one (`session.capture`,
`fullscreen.capture`): they should be the same but for the count on the
`# N bytes of output left out` line, the boot's output, which changes
with govax's version, the date, and the system volume.
`cmd/govax`'s `TestScriptExamples` runs both this way, against a scratch
system volume, and compares the captures with that line's count read as
any count.

## session.script and session.capture

A DCL session at the console: a symbol and a lexical function, line
recall with Up and the line edited with Delete, part of the output
caught with WAIT MATCH and typed back with `<$1>`, and a command DCL
doesn't know. CAPTURE OFF, the first statement, leaves out the boot
however far it has got, and CAPTURE ON comes once DCL waits at its
first prompt. Worked by hand:

- each TYPE's echo and output end with CR LF (`|` lines), and the
  prompt `$ ` ends a `:` line, its trailing space written `<SP>`;
- a WAIT "text" is noted after its match, so the match's line is a `:`
  line, and the CR LF after it an empty `|` line;
- Up, at DCL's prompt, is echoed as VMS's driver echoes it (testdata/tt143):
  Ctrl/B's code `<STX>` and a carriage return, then the row erased
  (`<ESC>[K`, before which the capture breaks), the prompt, and the
  recalled line, the most recent first: `KEY UP UP` shows the WRITE
  command, then the assignment;
- Delete at the end of the line is `<BS> <BS>` (BS SPACE BS) for each
  character, four for `VAX"`, and `VMS"` typed after it makes the
  assignment `NAME = "VMS"`, so the WRITE command recalled and entered
  with RETURN writes `3 letters in VMS`;
- F$GETDVI's device name for the console is `_TTA0:`, so the WAIT MATCH's
  group is `TTA0`;
- the console's LOGOUT writes only its echo before the session ends.

## fullscreen.script and fullscreen.capture

KEYPAD (below) assembled, linked, and run from host files, `MACRO
"./keypad.mar"`, `LINK "./keypad.obj"`, and `RUN "./keypad"` (none of
which writes anything when all goes well), then four keys, a SCREEN,
and PF4. Worked by hand:

- KEYPAD's screen is written as it is in KEYPAD.MAR's SETUP: the
  capture breaks before the erase (`<ESC>[2J`), each cursor address
  (`<ESC>[1;1H`, `<ESC>[24;1H`, `<ESC>[2;1H`), and the scrolling
  region (`<ESC>[2;23r`), but not before a mode or a rendition
  (`<ESC>[?1h<ESC>=` stays on one line, and `<ESC>[7m...<ESC>[m` stays
  with the status line);
- keypad 7, Up, Ctrl/Z, and PF1 show `KEY w`, `KEY A`, `KEY ^Z`, `KEY P`
  on lines 2 to 5 (the read doesn't echo the keys), the cursor at 6,1;
- the screen's picture: those lines, the title, the status line in
  reverse video in columns 1 to 11 of row 24, both modes application,
  and the region 2 to 23;
- PF4's RESET breaks before `<ESC>[r` and `<ESC>[24;1H`, its CR LF ends
  a `|` line, and the CR LF on line 24, with the region the whole
  screen again, scrolls it, leaving `PF4 TO EXIT` on line 23 and DCL's
  prompt on line 24.

## compare.capture

The console's dialog in `internal/multitest`'s `TestCompareCaptureFile`:
two commands at the driven console's `$` prompt, one between `CAPTURE
OFF` and `CAPTURE ON`, then LOGOUT. Worked by hand:

- the capture opens with the script's start, then the console's boot
  output (multitest's `%SYSTEM-S-INIT, Kernel initialized`, an empty
  line, and the prompt, written `<CR>$ `), which WAIT INPUT on line 2 is
  noted after, since a WAIT is noted where it was met;
- each TYPE's echo and output follow it, `|` lines for those the
  session ended with CR LF, and the prompt `$ ` on a `:` line, its
  trailing space written `<SP>`;
- the left-out command's 41 bytes are `WRITE SYS$OUTPUT "LEFT OUT"`
  (27), CR LF, `LEFT OUT` (8), CR LF, and `$ ` (2);
- the console's LOGOUT writes only its echo before the session ends.

## keypad.mar and keypad.script

The full-screen check in `internal/multitest`'s `TestKeypadScript`.
KEYPAD.MAR draws a screen as EDT will: application cursor keys and keypad
(`ESC [?1h`, `ESC =`), a cleared screen, `KEYPAD TEST` on line 1, `PF4
TO EXIT` in reverse video on line 24, and a scrolling region of lines 2
to 23 with the cursor at its top. For each key it reads (no echo, an
escape sequence taken as data) it writes `KEY c`, c being the sequence's
last character or `^x` for a control character, then CR LF. PF4 resets
the modes and the region, puts the cursor on line 24, and exits.

The script's expected screens, worked by hand from the VT100 User
Guide's key tables (application mode: keypad n is `ESC O` and p to y,
ENTER `ESC O M`, PF1 to PF4 `ESC O P` to `S`, the arrows `ESC O A` to
`D`):

- keypad 7, Up, Ctrl/Z, ENTER: `KEY w`, `KEY A`, `KEY ^Z`, `KEY M` on
  lines 2 to 5, the cursor at 6,1;
- twelve keys typed ahead in one KEY, keypad 0 to 6, 8, 9, minus,
  comma, period (p to v, x, y, m, l, n): `KEY p` on line 6 through `KEY
  n` on line 17, the cursor at 18,1;
- Down, Right, Left, PF1, PF2, PF3 (keys 17 to 22): written on lines 18
  to 23, and the CR LF after key 22, on line 23, the region's last,
  scrolls the region once: key 1 goes, `KEY A` (key 2) is on line 2,
  `KEY R` (key 22) on line 22, line 23 is blank, the cursor at 23,1, and
  lines 1 and 24 untouched;
- keypad 5 three times (`KEY u`): each written on line 23 and scrolling
  the region again, so keys 5 to 25 are on lines 2 to 22: `KEY p` on
  line 2, `KEY R` on line 19, `KEY u` on 20 to 22, the cursor at 23,1;
- PF4: the region reset, the cursor on line 24, then CR LF scrolls the
  whole screen once, so `PF4 TO EXIT` is on line 23 and DCL's `$ ` on
  line 24, the cursor at 24,3.

## tt143.script

Phase 143's terminal probe (`testdata/tt143`), its DCL cases S00 to H02,
in the terminal scripts' grammar, for `govax script --command` against
simh's VAX. termscript's `TestTT143Script` writes it from
`testdata/tt143/tt143.script` (`GOVAX_TT143_UPDATE=1`) and fails when it
is out of date. Since Phase 178 the conversion is tools/ttconvert's
(termscript's `ConvertTTProbe`): each ttprobe CASE a CASE block, each
SEND a TYPE, KEY, or SEND of the same keys, each WAIT the same text in
the key notation, with the probe's pacing (`SET KEYDELAY 50`, `SET
TIMEOUT 20`, a SLEEP 0.05 after each send). A06 is left out (it types
Ctrl/E, simh's stop key), and so are TTQIO's cases, I00 on (they need
the TTQIO program). An INTERACT at the top lets the person running it
boot VMS and log in, as ttprobe left that to them before Ctrl/\.

The script's opening comment says how to run it. `TestTT143Compare`
(given `GOVAX_TT143_CAPTURE`) then holds the capture to
`vax/tt143.raw`, case by case, with line ends and fill brought to one
form; E01 (Ctrl/T's status line) and G01 and G02 (a subprocess's write)
depend on the moment and are only reported. `TestTT143CompareSelf`
checks that comparison's reading (termscript's `ReadRecord`, the log's
cases and the capture's) against the log itself. A capture made before
Phase 178, whose cases were NOTEs, has no CASE notes for it to read.
