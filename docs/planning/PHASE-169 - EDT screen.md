# Phase 169 — EDT: the screen

**Status:** begun 2026-12-12. Subtask 1's probe (`testdata/edt169`)
waits for its run on the simh VAX.

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 169. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it, the manual, and a
probe, and rewrites the subtasks before any other work starts.

## Goal

SET NOKEYPAD and CHANGE put the buffer on the screen, at the terminal's
size (Decision 6): the text window, the command line at the foot, the
cursor where the buffer's cursor is, the select range in reverse video,
`[EOB]`, long lines marked with a diamond or wrapped by SET NOTRUNCATE,
and scrolling by SET CURSOR's rules. At 24 × 80 each screen a probe
checks is VMS's (Decision 7). Keys are read one at a time without echo,
while other processes run.

## What the screen has

- **The layout**: the window of SET LINES lines (the page less two by
  default), the message and command lines; on a VT100, scrolling
  regions (SET TERMINAL [NO]SCROLL) and, with EDIT, insert and delete
  line and character (SET TERMINAL [NO]EDIT).
- **Settings**: SET SCREEN (any width, Decision 6; DECCOLM when it is
  80 or 132 and the terminal can), SET LINES, SET CURSOR top:bottom,
  SET [NO]TRUNCATE, SET WRAP (wrapping as text is typed; keypad mode's
  in Phase 170, but its rule lives here), SET TEXT END and PAGE, SET
  [NO]QUIET's bell, SET TERMINAL [NO]EIGHTBIT.
- **Commands that are about the screen**: REF, TOP, SHL, SHR, PAGE's
  PAGETOP; the vertical column kept across V (UP and DOWN).
- **The scaling rules** of Decision 6, written here: SET CURSOR's
  default (7:14 at 22 lines), TOP's and PAGETOP's thresholds, SECT's 16
  (the survey decides whether SECT scales), each equal to VMS's at 24
  lines.

## Subtasks (as now seen)

1. **The survey and its probe** (`testdata/edt169`, nokeypad mode at
   24 × 80 on the simh VAX): the first screen, scrolling at the cursor
   bounds, long lines both ways, the select range, the command line and
   messages, REF, TOP, SHL, SHR, SET SCREEN 132, and what EDT sends on
   entering and leaving the screen. Write the scaling rules. Rewrite
   subtasks 2 to 9.
2. **Key reads**: a read of one key without echo at a session's
   terminal and at the console, escape sequences assembled into keys,
   the CPU given to others while it waits, Ctrl/C as EDT's, and the
   terminal's application keypad set and reset. Tested with a virtual
   line.
3. **termscript's sizes**: a script sets the terminal's width and page
   (`SET SIZE`, or a `--script` option; the survey decides), so the
   screen model and the terminal agree; tests at 132 × 50 and 100 × 30.
4. **The screen manager**: the picture of the window from the buffer
   model, and the sequences that bring the terminal's screen to it,
   checked against vtscreen after every operation.
5. **Nokeypad mode on the screen**: the command line, its editing, and
   the loop; EX back to line mode.
6. **The screen's settings at any size**, with the scaling rules.
7. **Messages, prompts, and refresh**: errors on the message line, the
   bell, "Press return to continue" after a line-mode command's output,
   REF and Ctrl/W.
8. **The oracle**: `edt169`'s scripts run against govax, `EXPECT
   SCREEN` against the VAX's screens; screens at other sizes worked by
   hand.
9. **Documents and a hands-on check**: USERS-GUIDE.md, doc.go, and a
   checklist for the author at a real terminal (sizes, a resize between
   sessions, 132 columns).

## The survey (subtask 1, 2026-12-12)

### The manual

The *OpenVMS EDT Reference Manual*'s pages on the screen were read:
Part I's 1.4 (nokeypad mode), SET CURSOR, SET LINES, SET QUIET, SET
SCREEN, SET TERMINAL, SET TEXT, SET TRUNCATE, SET PROMPT, the keypad's
PAGE, SECT, and COMMAND (for "Press return to continue"), and Part IV's
REF, SHL, SHR, TOP, the arrow keys, I, Ctrl/C, and Ctrl/Z. The text was
taken from `OVMS_EDT_REF.pdf` with `pdftotext`; the scratch copy isn't
kept. Below is what the manual says, and where it leaves gaps.

- **Nokeypad mode's screen** (1.4). The text is on the upper lines of
  the screen. Commands are shown at the bottom as they are typed, and
  RETURN runs them. SET PROMPT NOKEYPAD's default is empty, so there is
  no prompt to wait for.
- **The insert state** (I). `I` and RETURN leave the I on the command
  line, and the cursor goes back to the text. What is typed then goes
  into the text, the DELETE key editing it, until Ctrl/Z (or `^Z`) ends
  the state and the I goes from the command line. `Itext^Z` and RETURN
  inserts text at the cursor. In hardcopy change mode, I alone started
  no insert state (Phase 168's run). The screen is where it does.
- **SET CURSOR top:bottom.**
  - The lines are counted from 0 at the window's top. The default is
    7:14, and the most is 0:21 in 22 lines.
  - Moving down, the screen scrolls when the cursor would pass the
    bottom line ("when you move the cursor down to the 15th line"),
    and moving up, when it would pass the top line. Scrolling stops
    near the buffer's ends.
  - The top must be less than the bottom. SET CURSOR does nothing in
    line mode.
- **SET LINES n** is 1 to 22, 22 being the default. It doesn't change
  SECT's 16 lines.
  - When the lines are made too few for SET CURSOR's values, EDT pulls
    those values in. It doesn't push them out again when the lines are
    made more.
  - The manual's example shows `7:7` after SET LINES 8, which breaks its
    own top-below-bottom rule. Phase 167's G02 showed 0:21 becoming 0:9
    at 10 lines. W06 asks what 7:14 becomes.
- **SET SCREEN** is 80 or 132 in the screen modes at a VT100, and 1 to
  132 at a hardcopy terminal. In line mode EDT wraps a line at the
  width.
- **The diamond.** In a screen mode, a line no longer than the width
  shows whole. A longer one shows its first width − 1 characters, and
  a diamond goes in the last column.
- **SET NOTRUNCATE** wraps a long line at the width, its wrapped part
  starting with a diamond and a blank (`♦ resentative`). It doesn't
  consider words. SET WRAP is what breaks lines at words as text is
  typed, in keypad mode. Whether it does so in nokeypad mode's insert
  state isn't said (I01 asks).
- **SET TERMINAL.**
  - SCROLL uses the VT100's scrolling regions.
  - EIGHTBIT shows codes 128 to 255 as themselves, and NOEIGHTBIT as
    symbols (`<A">`).
  - EDIT uses a VT102's IL, DL, IRM, and DCH.
  - SET TERMINAL VT100, VT52, or HCPY must not be given in a screen
    mode. What happens if one is isn't said.
- **SET TEXT END and PAGE** replace `[EOB]` and `<FF>` on the screen,
  with printing characters only, on one line.
- **SET QUIET** silences the bell that comes with an error message in a
  screen mode. BELL still rings.
- **REF** clears and redraws the whole screen, dropping anything that
  isn't the text, such as a broadcast message. In keypad mode Ctrl/R
  and Ctrl/W do the same. Whether Ctrl/W does in nokeypad mode is a
  probe case.
- **TOP** puts the cursor's line at the window's top, the cursor
  keeping its column.
  - It does nothing unless enough lines follow: "normally ... 21 lines
    below the current line", fewer under SET LINES.
  - Once a line is at the top, EDT "tries to keep it there as long as
    possible".
  - The manual's SET LINES 5 example moves the fourth line to the top
    from a screen showing lines 1 to 5. That fits the rule only if the
    cursor was on line 4, which the example doesn't show.
- **PAGE and TOP.** The keypad's PAGE is `PAGETOP.`, that is, PAGE and
  then TOP. The manual says the page marker's line goes to the top "if
  there are more than 22 lines between the page marker and the end of
  the buffer". That is one more than TOP's own 21, which W07 and W08
  test.
- **SECT** is `16L.`, 16 lines whatever SET LINES is.
- **SHL and SHR** shift the whole buffer's view by eight columns times
  the count.
  - SHR goes no further right than SHL went left, and a count past that
    is ignored.
  - The manual's examples show the diamond still in the last column
    after a shift.
- **The arrow keys.** RIGHT on a line terminator goes to the next
  line's first character. The arrows are "not true nokeypad commands"
  (keys, not words). UP and DOWN are `-V` and `+V`, keeping the column
  (Phase 168).
- **"Press return to continue"** follows a line-mode command's output
  in the screen modes (COMMAND's and Ctrl/C's examples, with EXT SHOW
  BUFFER). Which outputs ask for it isn't said.
- **What the manual doesn't say.**
  - Which rows the window, a message, and the command line take.
  - What is drawn when EDT enters and leaves a screen.
  - Whether a jump beyond the window scrolls or redraws, and where the
    cursor's line lands.
  - Where the cursor shows on a tab and past the screen's edge.
  - How the select range shows.
  - How long a message stays.
  - What Ctrl/Z, Ctrl/U, Ctrl/W, and Ctrl/C do at the command line.
  - What EDT shows after Ctrl/Y and CONTINUE.

### The code (Phases 166 to 168)

- **Settings** (`settings.go`) already hold every screen setting, with
  its bounds:
  - `CursorTop` and `CursorBottom` default to a third and two thirds of
    the lines (7:14 at 22). That is a scaling rule already, Phase 167's,
    and it is to be checked against the probe.
  - `Lines` defaults to the page less two. SET LINES takes up to the
    page less two and pulls SET CURSOR in. SET CURSOR's bottom must be
    below `Lines`.
  - SET SCREEN takes 1 to 255 and, at a VT100, writes `ESC [H` and
    `ESC [?3l` or `ESC [?3h`.
  - `Truncate`, `Quiet`, `TextEnd`, `TextPage`, `Wrap`, and the
    terminal's `Scroll`, `EightBit`, and `Edit`.
  - Nothing reads them yet but SHOW, and FILL (`Wrap`).
- **CHANGE** (`change.go`) at a VT100 or VT52 is "Unrecognized
  command". REF, TOP, SHL, and SHR are `screenVerb`, which does nothing.
  Hardcopy change mode's loop (`changeLoop`) is the model for the
  screen's: a command line read, run one command at a time by the
  engine (`nkrun.go`), then the result shown. The screen loop shows the
  window instead of a line. EX, QUIT, EXT, the insert state of I and R
  (Phase 168's Decision 7), and DEFK's and HELP's key reads (now a line
  read: `readKey`) are where it differs.
- **The engine** gives the screen what it needs to draw:
  - the cursor (`cursor.go`'s `pos`, a line and a column) in each
    buffer;
  - the select range (`select.go`);
  - the messages (`nkError`);
  - the current buffer.
  Nothing yet keeps a window: which line is at the top, the shift (SHL,
  SHR), or a line TOP put at the top.
- **The display** (`output.go`): `displayed` gives a line with Appendix
  A's symbols and tabs expanded from a column. Line mode's leaving
  sequence (`ESC [m ESC )B ESC [;r ESC [24H ... CR ESC >`) already
  resets a scrolling region and the keypad. The screen's own drawing is
  new.
- **The keys** (`keys.go`): keypad 7 is `PAGETOP.`. The nokeypad parser
  takes the longest word, so `PAGETOP` reads as PAGE and then TOP.
- **The Terminal** (`edt.go`) has `ReadLine`, `Write`, `Interactive`,
  and `Size`, and no read of single keys.
  - DCL's side (`dclcmd/edt.go`'s `edtTerminal`) reads lines through
    `CommandIO.ReadLine`.
  - corevms's Go-path reads (`TerminalReadOptions`) have only `Recall`,
    `Initial`, and `NoEcho`. The `$QIO` path's `readSpec` has the rest:
    `maxLen`, `noEcho`, `noFilter`, `passAll`, `escape`, and
    terminators. Subtask 2 gives the Go path what a key read needs.
- **termscript and vtscreen.**
  - `vtscreen.New(cols, rows)` makes a screen of any size.
  - DECCOLM switches it between 80 and 132 columns.
  - The special graphics set has the diamond (`` ` ``).
  - Pictures show reverse video as runs.
  - No statement sets a script's size. That is subtask 3. The simh
    probe is 80 × 24.

### The probe

The probe is `testdata/edt169`. Its README lists the cases and the
files. `edt169.script` (S01, S02, W01 to W08, X01; 582 statements, 144
screens) and `edt169b.script` (S03, L01 to L03, R01, M01, X02, I01, D01,
T01, K01, E01, X03; 847 statements, 247 screens) run one after the
other, and they make every file. Both parse. MKFILES.COM ran on govax
and wrote NUM.TXT, PAGES.TXT, and LONG.TXT as intended (each record's
length and its control bytes checked). Nokeypad mode has no prompt, so
each command line is followed by WAIT QUIET 1 and a SCREEN. The run is
to settle these questions, for the scaling rules and subtasks 2 to 9:

1. **The layout** (W01 to W03). Which rows the window, the message
   line, and the command line take, and what EDT sends on entering a
   screen (clearing, a scrolling region, the keypad's mode) and on
   leaving it by EX, QUIT, EXT EXIT, and Ctrl/Z in keypad mode (K01).
   Also, where CHANGE puts the current line in the window, near the
   buffer's top, middle, and end, and in an empty buffer.
2. **Scrolling** (W04, W06). The cursor at SET CURSOR's lines, moving
   one line at a time and in jumps. Whether a jump beyond the window
   scrolls or redraws, and where the cursor's line then lands. Near
   `[EOB]` and the top. With SET CURSOR 1:20, 9:11, and 0:21. The
   bytes under SCROLL and NOSCROLL (D01).
3. **The arrows and V** (W05): the column kept across short lines, and
   RIGHT and LEFT at a line's ends.
4. **SET LINES** (W06): the window's foot, the rows below it, SET
   CURSOR pulled in (the manual's `7:7`), and the bounds.
5. **TOP and PAGE TOP** (W07, W08): the threshold (21 or 22 lines
   below?), whether the line stays at the top after moves, and the
   same under SET LINES 5.
6. **Long lines** (L01, L02):
   - the diamond at widths around 80;
   - the cursor past column 80 (does the view shift?);
   - SHL and SHR;
   - tabs and Appendix A's symbols on the screen, under EIGHTBIT and
     NOEIGHTBIT;
   - SET NOTRUNCATE's wrapped parts, with the cursor on them.
7. **SET SCREEN in a screen mode** (L03): 132, and widths that are
   neither 80 nor 132. Whether QUIT restores 80 columns.
8. **The select range** (R01): its rendition over characters, line
   terminators, an empty line, and `[EOB]`, scrolled off, and past
   column 80.
9. **The command line and messages** (M01):
   - the keys' echo and their editing;
   - each message's row and bell, and when it is cleared;
   - an empty command line;
   - a command line longer than the screen;
   - SET QUIET and BELL;
   - Ctrl/W, REF, Ctrl/C, and Ctrl/Z at the command line.
10. **EXT's output** (X02): which outputs end with "Press return to
    continue", and which keys end it. Also, another buffer on the
    screen.
11. **The insert state** (I01):
    - the I on the command line;
    - text echoed in the window;
    - RETURN, DELETE, TAB, and Ctrl/U;
    - the window scrolling as lines are typed;
    - the diamond appearing as a line grows;
    - SET WRAP's effect in nokeypad mode.
12. **Deletes** (D01): the window after lines go, and SET TERMINAL
    EDIT's sequences.
13. **SET TEXT** on the screen (T01).
14. **Ctrl/Y and CONTINUE** (E01): what is on the screen after them,
    and whether EDT redraws.

The scaling rules (Decision 6's TOP, PAGETOP, SET CURSOR's default, and
whether SECT scales) are to be written from the run's answers to
questions 2, 4, and 5, with subtasks 2 to 9 rewritten after them.

## Where things stand

Subtask 1 is begun. The survey is written, and the probe
(`testdata/edt169`) is written and checked. The next step is the
author's run of both scripts on the simh VAX. After it come the scaling
rules, the decisions, and subtasks 2 to 9 rewritten.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).

### 2026-12-12

- Subtask 1 begun.
  - Read the EDT Reference Manual's pages on the screen (its text by
    `pdftotext`; the scratch copy isn't kept). Surveyed `internal/edt`
    (settings, CHANGE, the engine, the display, the Terminal),
    dclcmd's `edtTerminal`, corevms's read options, and termscript's
    and vtscreen's support for sizes, 132 columns, the special graphics
    set, and reverse video.
  - Wrote "The survey" and the probe `testdata/edt169`:
    `edt169.script` (11 cases) and `edt169b.script` (13 cases), with
    its README.
  - Both scripts parse (582 and 847 statements). MKFILES.COM ran on
    govax and wrote NUM.TXT, PAGES.TXT, and LONG.TXT as intended.
  - Waiting for the author's run on the simh VAX.
