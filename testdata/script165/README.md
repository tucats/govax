# script165 — terminal scripts

Fixtures for Phase 165's terminal scripts
(`docs/planning/PHASE-165 - terminal scripts.md`): scripts in
`internal/termscript`'s grammar and the captures they are expected to
make. Expected captures use the type `.capture`, since `*.out` is ignored
by git.

Every expected capture here was worked out by hand from the capture's
rules (the phase doc's Decision 4) and govax's known output, then compared
with a run; none was copied from a run unchecked.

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
