# edt169 — EDT's screen, in nokeypad mode at 24 × 80

The probe for `docs/planning/PHASE-169 - EDT screen.md`, subtask 1:
what VMS's EDT puts on a VT100's screen in nokeypad mode (SET NOKEYPAD,
then CHANGE), and the bytes it sends to draw it. After each command
line, the script takes a picture of the screen (`SCREEN`): the 24 rows,
the cursor, the modes, and the reverse-video runs. Those pictures are
the oracle for Phase 169 (subtask 8). The capture also holds every byte
EDT sent, so the update strategy can be studied too.

Earlier probes are the oracle for the modes without a screen:
`testdata/edt166` and `testdata/edt167` for line mode, and
`testdata/edt168` for hardcopy change mode.

Everything is typed by two terminal scripts (`internal/termscript`).
`govax script --command` runs them against the simh VAX's console as
SYSTEM (Phase 165, Decision 12). The scripts make their files
themselves, with CREATE and a small command procedure, in
`SYS$SYSDEVICE:[EDT169]`. The first script empties that directory first.
Nothing is copied to the VAX.

| File | What it holds |
| ---- | ------------- |
| `edt169.script` | The first half: the first screen and the bytes going in and out; scrolling; the arrow keys and V; SET CURSOR and SET LINES; TOP and PAGE TOP |
| `edt169b.script` | The second half: long lines (truncated and wrapped), SHL and SHR, SET SCREEN, the select range, the command line and its messages, EXT's output, the insert state, deletes, SET TEXT, keypad mode's way in and out, Ctrl/Y |
| `vax/edt169.capture` | The first half's capture (2026-12-12) |
| `vax/edt169b.capture` | The second half's capture (2026-12-12) |
| `edt169c.script` | A short third part: what the first two left open (SET WRAP in the insert state, inserted and deleted lines and the window, what ends TOP's hold, "Press return to continue" with other keys, Ctrl/C away from the top, the arrows in a command line and in the insert state, a window starting on a wrapped part of a line) |
| `vax/edt169c.capture` | The third part's capture (2026-12-12) |

## Running it

From the repository root, with the simh VAX's `.ini`, run the first
half and then the second:

```sh
govax script --command "vax <your simh .ini>" \
    --output edt169.out testdata/edt169/edt169.script
govax script --command "vax <your simh .ini>" \
    --output edt169b.out testdata/edt169/edt169b.script
govax script --command "vax <your simh .ini>" \
    --output edt169c.out testdata/edt169/edt169c.script
```

At each INTERACT, boot VMS (or, the second time, find it at DCL), log in
as SYSTEM, and press Ctrl/\ at the `$ ` prompt. Then copy each `.out` to
`testdata/edt169/vax/` as `edt169.capture`, `edt169b.capture`, and
`edt169c.capture`. Git ignores `*.out`. The later scripts use the files
the first made, and each sets the directory itself, so VMS may be booted
again between them.

L03 (in the second half) switches the terminal to 132 columns
(`ESC [?3h`) and back. The operator's own terminal, which watches the
session, may switch with it.

## Waits and safety keys

- **Waits.** EDT's line-mode prompt is matched by `<CR>*`, and DCL's by
  `<NUL>$ `, as in Phases 166 to 168. Nokeypad mode has no prompt: SET
  PROMPT NOKEYPAD's default is empty. So each command line typed there
  is followed by `WAIT QUIET 1` (a second with nothing sent) and then a
  `SCREEN`. CHANGE, EX, and anything else whose answer isn't known get
  `WAIT QUIET 2`.
- **Every session** opens a file's version 1, and every session ends
  with QUIT. QUIT ends EDT from nokeypad mode and from line mode alike,
  so it is safe where the mode isn't known. Every case therefore begins
  from the same text. The one file written is SHORT.TXT;2, by E01's EXT
  EXIT, and no later case reads it.
- **EX** is typed only where EDT is known to be in nokeypad mode. In
  line mode, EX would be EXIT.
- **Keypad mode** is entered once, in K01. Ctrl/Z leaves it, and the
  session then quits from line mode. Nothing is typed as text in
  keypad mode.
- **"Press return to continue".** After each EXT command whose answer
  isn't known, the script presses RETURN. Where EDT didn't ask, that
  RETURN is an empty command line, and the next screen shows what it
  did.
- **Failed waits.** A failed WAIT is recorded in the capture and
  doesn't end the run.

## The files

| File | Made by | What it holds |
| ---- | ------- | ------------- |
| `SHORT.TXT` | CREATE (S02) | Edt168's LIST.TXT: six lines of different lengths, the fifth empty |
| `NUM.TXT` | `MKFILES.COM` (S02) | 60 lines, `Line nn of NUM.TXT, a numbered line`, but each seventh is only `Line nn` (for V's column) |
| `PAGES.TXT` | `MKFILES.COM` | 50 lines, `Page text nn`, but lines 12 and 40 are a form feed alone |
| `LONG.TXT` | `MKFILES.COM` | 13 lines: 14 characters; a ruler (`123456789A123456789B...`) cut to 79, 80, 81, 100, and 170 characters; `T0` to `T10` with a tab after each, then `end`, reaching column 89; `Esc`, ESC, `ff`, FF, `e8`, code 252, `del`, DEL, `end`; rulers of 250, 158, and 159; an empty line; 15 characters |

The ruler's tenth columns are labelled `A` to `Y` (`A` at 10, `J` at
100, `K` at 110), so a picture shows which columns are on the screen.
`MKFILES.COM` makes the control characters with DCL's bit-field
assignment (`T[0,8] = 9`), so the terminal never sends them. It was run
on govax, and the three files' records were as intended.

## The cases

`edt169.script`:

| Case | What it shows |
| ---- | ------------- |
| S01, S02 | The terminal (VT100, 80 × 24), the directory, the files |
| W01 | SHOW TERMINAL, SCREEN, CURSOR, LINES at the start; the first screen of a short file; EX and the screen it leaves; CHANGE again after line mode's TYPE; QUIT from the screen |
| W02 | The first screen of a 60-line file; CHANGE after TYPE 30, and CHANGE at lines 58, 12, a string, and END (where each line lands in the window) |
| W03 | The first screen of an empty buffer; CHANGE =OTHER (a new buffer) |
| W04 | L down to SET CURSOR's bottom line and past it, one line at a time and in jumps of 10 and 20, to `[EOB]` and past it; then up past the top line, in steps and jumps; strings both ways; ER, BR |
| W05 | The arrow keys: DOWN and UP across short lines (the column kept), RIGHT at a line's end, LEFT at its start, at `[EOB]` and the top; V and `-2V` |
| W06 | SHOW CURSOR; SET CURSOR 1:20, 9:11, 0:21, 7:14, each with moves past its lines; SET LINES 10 (the window's foot), 8, 22, 23 (refused), 1; SHOW CURSOR after each (the manual's 7:7 at 8 lines); SET CURSOR 5:22 (refused) |
| W07 | TOP from the top, from line 11, then L and moves (does the line stay at the top?); TOP with 22, 21, and 20 lines below; from a column; at `[EOB]`; under SET LINES 5 |
| W08 | PAGE and TOP on PAGES.TXT; PAGETOP; PAGE TOP; BACK PAGETOP; the form feed's line on the screen |
| X01 | The directory |

`edt169b.script`:

| Case | What it shows |
| ---- | ------------- |
| S03 | The terminal and the directory (VMS may have been booted again since the first half) |
| L01 | Truncated lines: the diamond at 79, 80, 81, 100, 170 characters; the cursor at a long line's end and at columns 79 to 81; SHL, 2SHL, SHR, 5SHR, 3SHL, 9SHR; the cursor on a tab and past column 80 on the tab line; ESC, FF, code 252, and DEL on the screen; SET TERMINAL EIGHTBIT and NOEIGHTBIT with REF |
| L02 | SET NOTRUNCATE: the diamond and blank of a wrapped part; the cursor on it; DOWN and UP through it; the 250-character line over four rows; 158 and 159 at the edge; SET TRUNCATE again |
| L03 | SET SCREEN 132 in nokeypad mode (the screen's width, a long line); SHOW SCREEN; SET SCREEN 40 and 100 (neither 80 nor 132); SET SCREEN 80; line mode's SET SCREEN 132 before CHANGE, then QUIT (is 80 columns restored?) |
| R01 | The select range: SEL and moves forward over characters, a line end, two lines, and to a line's end; backward; over the empty line; to `[EOB]`; DESEL; on NUM.TXT scrolled off the top; on LONG.TXT past column 80 |
| M01 | The command line: keys echoed before RETURN; DELETE and Ctrl/U on it; "Invalid subcommand", "Backup past top of buffer", "String was not found", "Parenthesis mismatch", "Numeric value illegal" (which row, with a bell, and whether the next command clears them); empty command lines; a 90-character command line; BELL; SET QUIET and NOQUIET; Ctrl/W and REF; Ctrl/C with keys typed; Ctrl/W with keys typed; Ctrl/Z at the command line |
| X02 | EXT SHOW BUFFER, TYPE 1:30 (more than a screen), TYPE 5 (one line), SET TAB 4 (no output), an unknown command, SHOW SCREEN, each followed by RETURN (or L) for "Press return to continue"; EXT FIND =PASTE and =MAIN (another buffer on the screen); two commands after EXT; `CHANGE ;5L` after EXT |
| I01 | I alone: the command line in the insert state; text typed, RETURN, DELETE, TAB, Ctrl/U, Ctrl/Z; `Iabc^Z`; RW then text; 12 lines inserted (the window scrolling as they are typed); a 79-character line made 81 (the diamond appearing); SET WRAP 30 and text typed past column 30 |
| D01 | D5L (lines pulled up from below), UNDL, CUT10L and PASTE, D near `[EOB]`; SET TERMINAL EDIT's deletes and inserts; SET TERMINAL NOSCROLL's scrolling, then SCROLL |
| T01 | SET TEXT PAGE and SET TEXT END on the screen |
| K01 | Keypad mode's first screen (CHANGE with SET KEYPAD), Down, Ctrl/Z to line mode, SHOW MODE |
| E01 | EX then line mode's TYPE WHOLE then CHANGE (the screen redrawn?); EXT EXIT from the screen; Ctrl/Y on the screen, CONTINUE, then a command and REF |
| X03 | The directory |

`edt169c.script`:

| Case | What it shows |
| ---- | ------------- |
| S04 | The terminal and the directory |
| C01 | SET WRAP 30 in the insert state: text past column 30 ending with a blank and without, a short insert, the one-line form, an insert at a line's end; then SET NOWRAP |
| C02 | Lines inserted at rows 4, 11, and 15 of a full window; PASTE of three lines after a cut in the middle, at row 3, and at row 15; D3L at rows 15 and 3; lines inserted at `[EOB]`; D5L near the end |
| C03 | TOP's hold after `10L TOP`: moves to and past SET CURSOR's bottom line and back; a move above the window; D and DL; an EXT with "Press return to continue"; REF |
| C04 | "Press return to continue" answered with `L`, SPACE, DOWN, and Ctrl/Z, each followed by RETURN |
| C05 | Ctrl/C with keys typed, the window away from the top; Ctrl/C at an empty command line; Ctrl/C in the insert state |
| C06 | DOWN after `2` is typed, LEFT after `EL`; LEFT, DOWN, and UP in the insert state |
| C07 | SET NOTRUNCATE and SET LINES 10: a move that would put a wrapped part of a line at the window's top |
| X04 | The directory |

## The run

The author ran the three scripts on 2026-12-12 (VMS 7.1, EDT
V3.12-03). What they show is the phase doc's "The probe's run".

- `edt169.capture` has no failed wait.
- `edt169b.capture` has one, at I01's second QUIT. The generator gave
  that session two QUITs, so the first was typed as text in the insert
  state, before the twelve lines. The case shows thirteen inserted
  lines rather than twelve. Everything after it is unaffected.
- `edt169c.capture` has no failed wait. C03's EXT and REF steps were
  followed by a move above the window, which scrolls in any case, so
  they don't show whether either ends TOP's hold.

## What the run changes on the VAX

The run makes `SYS$SYSDEVICE:[EDT169]` and its files, which the next run
empties. It leaves the terminal at VT100, 80 × 24, with Ctrl/T and Ctrl/Y
enabled.

## The oracle

`internal/multitest`'s `TestEDT169Oracle` types the three scripts at
govax's driven console, each key when the terminal reads, takes the
same pictures (`SCREEN`), and compares each case's pictures with VMS's
in order: the cursor, the keypad and cursor key modes and the
scrolling region, every row, and the reverse video runs. The bytes
between pictures aren't compared, since govax draws a screen its own
way (Phase 166's Decision 7). A picture at DCL's prompt is compared as
VMS's prompt, which begins with CR LF, would have left it, a row
lower. `GOVAX_EDT169_DUMP=dir` writes both sides of each case that
differs to `dir`.

16 of the 26 cases match in every picture. The other 10 differ only in
the pictures the oracle lists, with the reasons:

- the driver's Cancel and Interrupt notices (M01, C05, E01) and VMS's
  echo and redraw a row off after them (C05);
- SHOW BUFFER's count of the lines read, VMS's EDT reading further
  ahead on the screen (X02, C03, C04);
- SET TERMINAL EDIT, where VMS drew with a VT102's insert and delete
  line, which the probe's VT100 hasn't (D01);
- keypad mode, Phase 170's (K01);
- VMS's driver wrapping EXT TYPE's long line by its own column count
  (C01);
- C07's `-L` within a wrapped line, which scrolled three rows where the
  rule scrolls one.

`internal/edt`'s `screenmode_test.go` takes the cases' screens through
`Run` at a terminal that reads keys into a vtscreen, worked by hand from
the captures (W01, W05, W06, L03, M01, X02, I01, C01, C04, C05, C06).
