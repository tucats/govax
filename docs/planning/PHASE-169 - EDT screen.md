# Phase 169 — EDT: the screen

**Status:** done 2026-12-12, all nine subtasks; the author's hands-on
check ("Where things stand") passed in full the same day, at the
single-user console and over SSH.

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

## Subtasks (rewritten from the run, 2026-12-12)

1. **The survey and its probe** (`testdata/edt169`, nokeypad mode at
   24 × 80 on the simh VAX). (done 2026-12-12; the third part read the
   same day)
2. **Key reads** (Decision 8). (done 2026-12-12)
   - The Terminal's `ReadKey`: one key, no echo, with escape sequences
     (CSI and SS3, the arrows and the keypad) assembled into a key.
   - At a session's terminal and at the console, through corevms's Go
     read path given the `$QIO` path's options (no echo, no filter,
     escape, one character). As done, the one key is ttline's own
     `Params.Key`, not a one-character buffer, which would cut an
     escape sequence short (SS$_PARTESCAPE).
   - The CPU given to others while it waits.
   - Ctrl/C cancels the read with the driver's ` Cancel ` echo, and
     Ctrl/Y interrupts it as a line read is interrupted (Decisions 5
     and 18 of Phase 166).
   - DEFK's and HELP's `readKey` moved to it.
   - Tested with a virtual line.
3. **termscript's sizes** (Decision 11). (done 2026-12-12)
   - `SET SIZE columns rows`: the screen model resized, and the
     Terminal's line too where it can be (a govax line's width and
     page; a host pseudo-terminal's window size).
   - Tests at 132 × 50 and 100 × 30.
4. **The screen manager** (Decisions 1 to 5, 9): a package-level type
   in `internal/edt`, plain Go, holding what the terminal shows.
   - The window: its top as a row of the buffer's rows, SET LINES and
     SET CURSOR, TOP's hold, and the scrolling rule with its limits.
   - The rows of a line: truncated with the diamond, or wrapped with
     `◆ `; tabs by the row's columns; Appendix A's symbols under
     EIGHTBIT and NOEIGHTBIT; SET TEXT's `[EOB]` and `<FF>`; SHL's
     shift; the cursor's place (the clamp at the last column).
   - The select range's reverse video.
   - Going in and out: the sequences of Decision 9.
   - Drawing: a picture of what the screen should show, compared with
     what it shows, and the rows that differ rewritten; a scroll by
     the region (LF at the window's foot, `ESC M` at its top) where the
     window moved less than its height and SET TERMINAL SCROLL is on.
   - Tests against vtscreen after every change, at 80 × 24, 132 × 50,
     and 100 × 30. (done 2026-12-12)
5. **Nokeypad mode on the screen** (Decisions 6, 7, 10). (done
   2026-12-12)
   - CHANGE at a VT100: the loop, the command line read key by key
     with EDT's echo on the command row, DELETE, Ctrl/U, other
     control keys put in the line as `^x`, the row below when it is
     long.
   - The arrows acting at once.
   - Messages on the message row, with BEL unless SET QUIET.
   - The insert state of I and R on the screen: keys into the text,
     RETURN splitting, DELETE, TAB, control keys inserted, Ctrl/Z
     ending it, `I` on the command row while it lasts.
   - EX, QUIT, EXT EXIT, and CHANGE again.
   - TOP, SHL, SHR, REF made real.
   - The window kept between EX and CHANGE as VMS keeps it (Decision 2).
6. **The screen's settings at any size** (Decisions 3, 12). (done
   2026-12-12)
   - SET LINES' pull on SET CURSOR, fixed (7:14 to 7:7).
   - SET LINES, SET CURSOR, SET SCREEN (and DECCOLM's rule), SET
     TRUNCATE, SET TEXT, SET TERMINAL SCROLL, EDIT, and EIGHTBIT, each
     redrawing the screen as VMS does when given in nokeypad mode.
   - SET WRAP in the insert state (C01, Decision 7).
   - The scaling rules at other page lengths.
7. **EXT, Ctrl/C, Ctrl/Y, and refresh** (Decisions 6, 13, 14). (done
   2026-12-12)
   - EXT's one line on the message row; more lines scrolled up the
     whole screen, then "Press return to continue", then the window
     redrawn.
   - Ctrl/C in a command line, at an empty one, and in the insert
     state (C05, Decision 14); any key at "Press return to continue"
     (C04).
   - Ctrl/Y and CONTINUE leaving DCL's lines until REF.
8. **The oracle.** (done 2026-12-12)
   - `TestEDT169Oracle`: the three scripts typed at govax, compared
     case by case by their screens' pictures (the cursor, the rows,
     the reverse runs), as Decision 7 of Phase 166 has it.
   - `internal/edt`'s screen tests replaying the same screens through
     `Run` with a fake terminal feeding a vtscreen.
   - The cases govax doesn't match listed with their reasons.
   - Screens at 132 × 50 and 100 × 30 worked by hand from Decision 12.
9. **Documents and a hands-on check**: USERS-GUIDE.md's nokeypad
   screen, doc.go, CLAUDE.md's map, DEVIATIONS.md for what stays
   unconfirmed, and a checklist for the author at a real terminal
   (sizes, a resize between sessions, 132 columns). (done 2026-12-12)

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

## The probe's run (2026-12-12)

The author ran `edt169.script` on the simh VAX (VMS 7.1, EDT V3.12-03).
The capture is `testdata/edt169/vax/edt169.capture`, and it has no
failed wait. Rows below are counted from 1, as the pictures count them.
The cursor's line in the window is counted from 0, as SET CURSOR counts
it.

### The first half: the layout, scrolling, SET CURSOR, SET LINES, TOP

- **The layout** (W01). The window is rows 1 to 22, which are also the
  scrolling region (`ESC [;22r`). The command line is row 23, and
  messages are on row 24. Both are in reverse video, and both are empty
  while EDT waits for a command.
- **The command line.**
  - EDT echoes each key itself, in reverse video on row 23 (`ESC [7m
    ESC [23H` and the key).
  - RETURN clears rows 23 and 24 (`ESC [23H ESC [J`) before the
    command runs.
  - A message goes on row 24 in reverse video, and the command line is
    left as typed: "Advance past bottom of buffer", "Backup past top of
    buffer", and "Numeric value illegal" from EXT. The next command
    clears both rows.
- **One line of EXT's output** goes on row 24 like a message, with no
  "Press return to continue": `7:14` after EXT SHOW CURSOR (W06). The
  RETURN typed after it was an empty command line, which only cleared
  rows 23 and 24.
- **Going in.** CHANGE sends `ESC \ ESC < ESC [?6l ESC [m ESC )0
  ESC [4l`, then `ESC [H ESC [?3l` (80 columns), `ESC [;22r`, `ESC [H
  ESC >` (the keypad numeric), and `ESC [J`. Then it writes the window's
  lines, each ended by CR LF, and addresses the cursor. An empty line is
  skipped with a cursor address (`ESC [6H`). Before CHANGE from line
  mode, `ESC [2A ESC [J ESC [22A` clears line mode's last output (W01's
  second CHANGE).
- **Going out.** EX echoes `EX` on row 23. It then sets the region to
  the whole screen (`ESC [;24r ESC [m`), goes to row 24, and sends LF,
  which scrolls the whole screen up a line. Line mode's prompt `CR *`
  follows on row 24. The window's text is left on the screen. QUIT does
  the same and then sends line mode's leaving sequence (Phase 166's
  Decision 15).
- **Where CHANGE puts the cursor's line** (W02, W03). Its line goes on
  row 8, the line SET CURSOR's top (7) names, unless that would put the
  window above line 1 or `[EOB]` above row 22:
  - line 30 had line 23 at the top, and CHANGE 12 had line 5;
  - CHANGE 58 had line 40 at the top, with the cursor on row 19 and
    `[EOB]` on row 22;
  - CHANGE END had `[EOB]` on row 22;
  - a short file, or an empty buffer, starts at row 1.
  A string range puts the cursor after the string (`CHANGE "Line 45"`
  at column 8).
- **Scrolling** (W04, W05, W06). After each command line, if the
  cursor's line is below SET CURSOR's bottom, the window moves down
  until it is on that line; if above the top, up until it is on that
  line. Two limits come after that: the window's top is never above
  line 1, and `[EOB]` is never above the window's last row.
  - Steps of one line and jumps of 10 and 20 alike leave the cursor on
    row 15 going down and row 8 going up, at 7:14.
  - With SET CURSOR 1:20, the cursor stops on rows 2 and 21; with 9:11,
    on 10 and 12; with 0:21, on 1 and 22.
  - EXT SET CURSOR 9:11, with the cursor on row 4 (line 5, the window
    from line 2), moved the window to line 1 at once (the cursor on row
    5). So the rule is applied after every command line, not only on a
    move.
  - Near the ends, the limits win. From line 48, `10L` reached line 58,
    on row 19, with line 40 at the top; at line 1 the cursor can be on
    any row above the top line.
  - The arrows act at once, with no RETURN, and are scrolled by the
    same rule. An arrow's error goes on row 24 with nothing on row 23.
    UP and DOWN keep V's column (Phase 168).
- **The bytes of a scroll.**
  - Going down, EDT scrolls one line at a time: `ESC [22H` and LF, then
    the new line.
  - Going up, it scrolls with `ESC M` at row 1 and writes the line.
  - When the new window doesn't overlap the old one (`40L` from line
    20), it rewrites every row, each ended by `ESC [K`.
  - The cursor is moved by relative steps (`ESC [nA`, `ESC [nB`).
  - These bytes are recorded but needn't be matched (Decision 7).
- **SET LINES** (W06).
  - The region and the window shrink to that many rows, and the rows
    below are cleared.
  - SET CURSOR is pulled in: the bottom becomes the lines less one if it
    was more, and the top becomes the bottom if it was more. So 7:14
    became 7:9 at 10 lines and 7:7 at 8, and stayed 7:7 at 22. This is
    the manual's `7:7`, and Phase 167's G02 (0:21 to 0:9) fits it too.
  - govax's `setLines` makes the top one less than the bottom (6:7),
    which is wrong. With 7:7 the cursor is held on row 8. *(Fixed in
    subtask 6.)*
  - SET LINES 23 is "Numeric value illegal". So is SET CURSOR 5:22.
  - SET LINES 1 sets no region (`ESC [;1r` is no region to a VT100). The
    cursor is on row 1, each L scrolling.
  - Changing SET LINES applies the rule to the new window size at once.
    Back at 22 lines, the window from line 54 moved up to line 40, so
    that `[EOB]` was on row 22.
- **TOP** (W07).
  - TOP puts the cursor's line at the window's top only if the window
    stays full, the line's number plus the lines less one at most
    `[EOB]`'s. In NUM.TXT (60 lines, `[EOB]` 61), line 40 went to the
    top, with `[EOB]` on row 22, and line 41 didn't move.
  - Where it can't, TOP does nothing, and gives no message. The
    window is then the one the line's moves gave (`BR 40L TOP` left
    line 41 on row 15). At `[EOB]` it does nothing. Under SET LINES 5
    the same rule holds with 4 for 21 (line 57 to the top, 58 not).
  - The cursor keeps its column.
  - **A line TOP put at the top stays there**: after `10L TOP` the moves
    L, 5L, and -3L left line 11 at the top, the cursor on rows 2, 7, and
    4. That is above SET CURSOR's top, which would otherwise have
    scrolled the window. What ends this hold the run doesn't show.
- **PAGE and TOP** (W08). PAGETOP is PAGE and then TOP, with TOP's rule:
  the form feed at line 12 went to the top, and the one at line 40 (11
  lines from the end) didn't. The manual's "more than 22 lines" is the
  same rule. A form feed shows as `<FF>`, and the cursor after it is in
  column 5.

### The second half: lines, the select range, the command line, EXT, inserts

`vax/edt169b.capture` has one failed wait, at I01's second QUIT. The
generator gave that session two QUITs, the first typed in the insert
state as text. The case still shows a 13-line insert, and the rest of
the run is unaffected.

- **Truncated lines** (L01).
  - A line no longer than the width shows whole: 80 characters fill the
    row. A longer one shows width − 1 characters and the diamond, sent
    as `SO` `` ` `` `SI` (G1 is the special graphics set, `ESC )0` on
    going in).
  - The cursor never leaves the screen. Anywhere past the last column
    (on the 81st character, the 170th, or the terminator of an
    80-character line) it is on the last column. The view doesn't
    scroll sideways.
  - A tab goes to the next 8-column stop, and the cursor on it is on
    its first column. Appendix A's symbols take their width (`<ESC>`,
    `<FF>`, `<DEL>`, `<u">` for 252), and the cursor on one is on its
    first column. Under EIGHTBIT, 252 is `ü` (one column), and the
    line is redrawn when the setting changes.
- **SHL and SHR** (L01). Each shifts every line's display by 8 columns
  times the count, and the shifts add up. SHR stops at 0, a count past
  it ignored. A shifted line is cut by the same rule from its shifted
  start (the diamond when more remains than the width). A cursor left
  of the view is on column 1. The whole window is rewritten.
- **SET NOTRUNCATE** (L02).
  - A line's first row holds the width's characters. Each row after
    it is `◆ ` and then width − 2 more: 81 characters take two rows
    (`◆ 1`), 158 exactly two, 159 three, 250 four.
  - A tab goes to the 8-column stop of its own row, `◆ ` counted
    (`◆ T10   end`).
  - The cursor is on its character's row and column. A terminator
    that would fall past the last column is on the last column.
  - UP and DOWN keep the column within the whole line (DOWN from the
    82nd character landed in `T10` on the tab line's second row).
- **Scrolling counts rows.** Under NOTRUNCATE the window's top and
  SET CURSOR's lines are screen rows, and the scrolling rule is the
  first half's: EL on the 250-character line, its last row on row 17,
  scrolled the window two rows (the cursor on row 15). EL on the next
  line didn't scroll, because `[EOB]` was already on row 22. Whether
  the window can start on a wrapped part of a line is `edt169c`'s C07.
  *(C07: it can.)*
- **SET SCREEN in nokeypad mode** (L03).
  - SET SCREEN 132 sets the region to the whole screen, sends `ESC [H
    ESC [?3h`, and redraws everything.
  - SET SCREEN 100 does the same, on a 132-column screen with lines
    cut at 100.
  - SET SCREEN 40 gives 80 columns with lines cut at 40.
  - SET SCREEN 80 goes back to 80.
  - SHOW SCREEN shows the width on the message row.
  - QUIT after CHANGE at 132 (line mode's SET SCREEN 132) adds
    `ESC [H ESC [?3l` to the leaving sequence, the terminal's own 80
    columns. The screen is cleared by it.
- **The select range** (R01). The characters from the select mark up to
  the cursor (not including the cursor's) are in reverse video, both
  ways. Line terminators, empty lines, and `[EOB]` are never shown
  reversed. A range past the last column reverses through the
  diamond's column. A range scrolled off the top stays reversed on what
  is still shown.
- **The command line** (M01).
  - While a command is typed the cursor is on row 23 after it, and
    DELETE erases the last key.
  - Ctrl/U erases the whole line, the cursor going back to the text.
  - Ctrl/W and Ctrl/Z are put in the line as `^W` and `^Z`, so the
    line fails ("Invalid subcommand"). Neither refreshes nor ends
    anything here, and REF is the only refresh in nokeypad mode.
  - A line longer than the width goes on to row 24. When it fails, the
    message overwrites row 24.
  - An empty line does nothing.
  - `3C)` runs `3C` with no message (Phase 168's top-level `)`), and
    `40000L` is "Numeric value illegal".
- **The bell.**
  - Each message comes after BEL, then `ESC [24H ESC [K` and the text
    in reverse video.
  - Under SET QUIET there is no BEL.
  - BELL rings in both (`BEL` after its echo).
- **Ctrl/C** (M01). With `4C` typed, Ctrl/C wrote the terminal
  driver's echo (` Cancel ` in reverse video, between `ESC 7` and
  `ESC 8`).
  - The `L` typed next was echoed by the driver and not run.
  - EDT then redrew the whole window, rang, wrote "Aborted by CTRL/C"
    on row 24, and cleared rows 23 and 24 at once.
  - The cursor went from the first line's column 6 to 1,1. Whether that
    is the buffer's top, the window's, or the line's start is
    `edt169c`'s C05. *(Misread: the cursor was at 1,1 before the
    Ctrl/C, put there by the error before it. C05: it stays where it
    was.)*
- **EXT's output** (X02, W06).
  - One line goes on row 24 like a message, and no RETURN is asked for:
    `EXT TYPE 5`, SHOW SCREEN's `80`, SHOW CURSOR's `7:14`. Its rows
    are cleared by the next key.
  - Two or more lines (SHOW BUFFER's, TYPE 1:30's, an error's caret and
    message, `TYPE 10; SHOW BUFFER`) make EDT set the region to the
    whole screen. The output then scrolls up from row 24, the command
    line with it, as line mode writes it. Then comes "Press return to
    continue" on row 24, and RETURN redraws the window.
  - The window after it is the one before, unless the EXT moved the
    cursor (TYPE sets the current line, and `CHANGE ;5L` moved it five
    lines).
  - EXT FIND =PASTE shows the PASTE buffer (`[EOB]` alone), and =MAIN
    MAIN again.
- **The insert state** (I01).
  - `I` and RETURN leave `I` in reverse video on row 23 and put the
    cursor back in the text. Each key typed goes into the text at once.
    EDT rewrites the rest of the line after the key, since the terminal
    is NOEDIT.
  - RETURN splits the line, DELETE erases the character before the
    cursor, and TAB inserts a tab.
  - Ctrl/U is inserted (`^U` shown).
  - Ctrl/Z ends the state and clears row 23. `Iabc^Z` inserts with no
    insert state, and `BR RW` deletes the word and enters it, `BR RW`
    left on row 23.
  - Typing past the last column shows the diamond, the cursor staying
    on the last column.
- **Inserted lines keep the cursor's row** (I01, D01).
  - Thirteen lines inserted at row 13 of a full window scrolled the rows
    above it up (`ESC [;13r` and LF at row 13), the cursor staying on
    row 13.
  - PASTE of ten lines at row 15 moved the window's top from line 11 to
    line 21.
  - In a short buffer (`[EOB]` on row 7), RETURN pushed the lines below
    down, as the `[EOB]` limit requires.
  - Lines deleted (D5L, CUT10L) are filled from below, the cursor
    keeping its row. Near the end, `[EOB]` rises and the window moves
    up to keep it on row 22.
  - `edt169c`'s C02 asks the rule near the window's top and below SET
    CURSOR's bottom. *(C02: an insert keeps the cursor's row only below
    SET CURSOR's top line; see the third part.)*
- **SET WRAP in the insert state** (I01). With SET WRAP 30, nothing
  wrapped as text was typed past column 30. At Ctrl/Z the line was
  broken after the blank that ended the text typed (column 51), the
  rest (`Short line one`) on a new line, the cursor at its start. What
  rule that is, `edt169c`'s C01 asks. *(C01: one break at the insert's
  end; see the third part.)*
- **D past the end** (D01). `ER -3L D5L` deleted the last three lines
  and then said "Advance past bottom of buffer", and UNDL put back the
  last one. govax's engine already does the same.
- **SET TERMINAL EDIT, NOSCROLL** (D01) change the bytes only: EDIT
  uses insert and delete line, and NOSCROLL sets no region and rewrites
  the rows. The screens are the same.
- **SET TEXT** (T01) changes `[EOB]` and `<FF>` on the screen at once.
- **Keypad mode's way in and out** (K01), for Phase 170.
  - Going in is nokeypad's, but `ESC =` (the application keypad) for
    `ESC >`. The cursor keys stay normal.
  - DOWN sent `ESC [?8l`, LF, and `ESC [?8h` (auto-repeat off around
    the move).
  - Ctrl/Z sent `ESC >` and left as EX does.
- **Leaving** (E01).
  - EXT EXIT writes the file's summary on row 24 in reverse video, then
    leaves as QUIT does.
  - EX, line mode's TYPE WHOLE, and CHANGE put the cursor at the
    buffer's first line, column 1 (Phase 168's Decision 2: TYPE WHOLE
    reached the end).
- **Ctrl/Y and CONTINUE** (E01).
  - Ctrl/Y wrote the driver's ` Interrupt ` echo in reverse video over
    row 3, and DCL's prompt followed on row 5. CONTINUE was echoed after
    it.
  - EDT redrew nothing: its next command moved the cursor relative to
    where it thought it was, and the junk stayed until REF cleared it.

### The third part: `edt169c.script` (written 2026-12-12)

469 statements, 139 screens, for what the first two left open:

- C01: SET WRAP in the insert state, with text ending with a blank and
  without, a short insert, the one-line form, an insert at a line's
  end, and SET NOWRAP.
- C02: lines inserted and deleted near the window's top, between SET
  CURSOR's lines, below them, and at `[EOB]`, and PASTE at each.
- C03: what ends TOP's hold: moves past the bottom line and above the
  window, a delete, an EXT, REF.
- C04: keys other than RETURN at "Press return to continue".
- C05: Ctrl/C away from the buffer's top, at an empty command line, and
  in the insert state.
- C06: the arrows while a command is typed, and in the insert state.
- C07: a window whose top would fall on a wrapped part of a line.

The phase goes on without it, what it would settle marked unconfirmed.

### The third part's run (2026-12-12)

`vax/edt169c.capture` has no failed wait.

- **SET WRAP in the insert state** (C01, SET WRAP 30). Nothing wraps
  while text is typed: the screen showed 40 characters on one row. At
  the insert's end (Ctrl/Z, or `^Z` in the one-line form) EDT looks
  once at the cursor. If its column is past the wrap column, the line
  is broken after the last blank before the cursor, and the cursor
  goes with the text after the break.
  - Text ending with a blank (`aaa ... jjj `, cursor at column 41):
    the break is after that blank, which stays at the end of the first
    line. The rest of the old line (`Alpha line one`) starts the next.
  - Text ending without one (`kkk ... qqq rrr`, cursor at 32): the
    break is after `qqq `, and `rrrAlpha line one` is the next line,
    the cursor after `rrr` (3,4).
  - A short insert (`short `, cursor at 10) isn't broken.
  - The one-line form `Isss ... zzz ^Z` does the same.
  - At a line's end (` one ... seven `, cursor at 77): the break after
    the last blank leaves an empty line after it (1.21 in TYPE WHOLE),
    the cursor on it.
  - SET NOWRAP: no break (`nowrap ... hhh `, cursor at 40).
- **Inserted lines and the window** (C02, SET CURSOR 7:14, rows 8 to
  15).
  - An insert on a row below SET CURSOR's top row keeps the cursor's
    row, the rows above scrolling up: rows 11 and 14 (typed) and 15
    (PASTE of three lines).
  - On the top row or above it, the window stays and the rows below
    are pushed down: row 4 (typed, the cursor to row 5), row 8 and row
    3 (PASTE, the cursor to rows 11 and 6).
  - Then the scrolling rule and its limits, as after any command. At
    `[EOB]` (row 22, the window from line 40), two lines typed left the
    cursor on row 21 on the new empty line, `[EOB]` on row 22: the
    rule put the cursor on row 15, and the limit pulled it back.
  - Deletes (CUT3L, D3L at rows 12 and 3, D5L near the end) fill from
    below, the cursor keeping its row, as the second half showed.
- **TOP's hold** (C03).
  - `10L TOP`, then `13L`, `L`, `L`: the cursor reached row 15, and
    the next L scrolled as usual (line 12 at the top).
  - A move above the window (`-L` from line 11 at the top) scrolls as
    usual, the cursor on row 8.
  - Neither an error (`3L D`, "Invalid entity", which still moved the
    cursor) nor a delete (DL) ends the hold: after them `-L` put the
    cursor on row 3, the window not moving.
  - The script's EXT and REF steps were each followed by a move above
    the window, which scrolls anyway. Whether they, or a scroll
    downward, end the hold is still not shown.
- **"Press return to continue"** (C04). Any key ends it: `L`, SPACE,
  DOWN, and Ctrl/Z each redrew the window and were thrown away (the
  cursor didn't move, and EDT stayed in nokeypad mode). The RETURN
  after each was an empty command line.
  - EXT's output is written in the command row's reverse video unless
    it sets its own: SHOW BUFFER's lines were reversed, and TYPE's
    lines begin with `ESC [m`. "Press return to continue " (with its
    blank) is in reverse video.
- **Ctrl/C** (C05, the window from line 17, the cursor on row 15).
  Ctrl/C doesn't end EDT's key read. The driver echoes ` Cancel `
  from where the terminal's cursor is, and EDT notes it and reads on.
  The echo was CR, then `ESC 7 ESC [7m Cancel ESC [m ESC 8`, then CR
  LF, with `4C` echoed on row 23; at the empty command line and in the
  insert state it began with CR LF instead of CR. Which the VMS driver
  sends depends on where it thinks the cursor is (unconfirmed:
  subtask 7 checks govax's driver against these bytes).
  - With `4C` typed: the next key, `L`, was echoed after the notice as
    part of the command line, with no cursor address. RETURN ended the
    line, which wasn't run. EDT redrew the window, rang, wrote "Aborted
    by CTRL/C" on row 24, and cleared rows 23 and 24 at once. The
    cursor stayed where it was (15,6).
  - At an empty command line: the next key (`L`) wasn't echoed or run.
    EDT redrew the window, rang, and wrote "CTRL/C ignored" on row 24.
    The RETURN after it was an empty command line, which cleared it.
  - In the insert state: the keys after it (`def`) went on into the
    text, echoed where the terminal's cursor was (two rows down, past
    the notice), so the screen was wrong until Ctrl/Z ended the insert.
    Then EDT redrew the window, rang, and wrote "CTRL/C ignored", which
    stayed until the next key.
  - EDT's redraws after a Ctrl/C address the cursor relatively from
    where it believes the cursor is (`ESC [14A`); the screen comes out
    right because the window's rows are all rewritten.
- **The arrows** (C06).
  - In a command line being typed, an arrow ends the line as RETURN
    does, without making its own move: `2` then DOWN gave "Invalid
    subcommand" (as `2` alone does), and `EL` then LEFT left the cursor
    at the line's end.
  - In the insert state, an arrow's escape sequence goes into the
    text as its characters: `ab`, LEFT, `c`, DOWN, `d`, UP made `Alpha
    line oneab<ESC>[Dc<ESC>[Bd<ESC>[A`, as TYPE WHOLE showed.
- **NOTRUNCATE and the window's top** (C07, SET LINES 10, so SET
  CURSOR 7:9, rows 8 to 10).
  - `BR 8L` put line 9's first row on row 10, and the window's top on
    line 4's second row (`◆ 1`). The window may start on a wrapped
    part of a line.
  - EL on line 9 (four rows) scrolled until its last row was on row 10,
    as the second half showed.
  - `-L` then went to line 9's start, three rows up, on row 7. The rule
    would scroll one row, the cursor on row 8. EDT scrolled three
    (`ESC M` three times), so the cursor stayed on row 10, line 9's
    start where `BR 8L` had put it. "A move within a line keeps the
    cursor's row" doesn't explain it: L02's EL went down within one
    line by the rule (line 9's start on row 14, its end put on row 15,
    not kept on 14). No rule from the run covers both; this one screen
    is unexplained.
  - Further `-L` moves followed the rule (row 9, then row 7 to row 8,
    the window up a row).
  - `EXT SET LINES 22` filled the rows below, the window's top kept.

## Decisions (from the run)

1. **The layout.** At a page of P lines, the window is rows 1 to SET
   LINES (P − 2 at most), the scrolling region the same. The command
   row is P − 1 and the message row P, whatever SET LINES is (W06's
   SHOW CURSOR at 10 lines was on rows 23 and 24). Both are in reverse
   video and empty while EDT waits.
2. **The window is a span of the buffer's screen rows.** A line is one
   row when truncated, and as many as its wrapped parts under
   NOTRUNCATE.
   - After each command line, and after each key in the insert state: a
     cursor row below SET CURSOR's bottom moves the window down until it
     is on the bottom; one above the top moves it up until it is on the
     top. While TOP's hold lasts, the rule is applied after each command
     instead, so a move above the window ends the hold and scrolls at
     once. *(Subtask 4 made it each command, from W07's `BR 40L TOP`
     alone, typed with TOP holding line 40 at the top, which left line
     41 on row 15. The oracle (subtask 8) showed C02's `BR 14L` and
     W08's `ADV BR 35L PAGE TOP` keeping the window where a rule after
     BR would have moved it, so the rule is after the line again, and
     W07's two `BR nL TOP` lines, both typed under the hold, are what
     the hold's rule per command gives. Unconfirmed beyond these five
     lines.)*
   - Then the limits: the window's top no higher than the buffer's
     first row, and `[EOB]` no higher than the window's last row (the
     window full whenever the buffer can fill it).
   - Inserted lines (typed or pasted) keep the cursor's row, the rows
     above scrolling up, when the cursor is below SET CURSOR's top row;
     on that row or above it the window stays and the rows below are
     pushed down (C02). The scrolling rule and its limits then apply.
     Deleted lines are filled from below.
   - CHANGE puts the cursor on SET CURSOR's top row, with the limits.
   - A window may start on a wrapped part of a line (C07).
   - C07's `-L` from a 4-row line's end to its start scrolled the
     window three rows, not the rule's one. No rule from the run
     explains it (L02's EL within a line followed the rule). govax
     follows the rule there, and the oracle lists that screen
     (unconfirmed).
3. **SET LINES pulls SET CURSOR in**: the bottom becomes min(bottom,
   lines − 1), and the top becomes min(top, bottom). It never pushes
   them out. SET LINES and SET CURSOR apply the scrolling rule at once.
4. **TOP** puts the cursor's line at the window's top when the window
   stays full, and otherwise does nothing, silently.
   - PAGETOP is PAGE and TOP.
   - After TOP, the top bound is suspended: moves within the window
     don't scroll it up. Errors and deletes keep the hold (C03). Moves
     past the bottom row or above the window scroll as usual. govax
     ends the hold whenever the window moves, and keeps it through REF
     and EXT's redraws (unconfirmed: C03 doesn't show either).
5. **A line's rows.**
   - Truncated: whole when no longer than the width, otherwise
     width − 1 columns and the diamond. Shifted by SHL's columns
     first.
   - Wrapped (NOTRUNCATE): the width's columns, then `◆ ` and
     width − 2 columns per row.
   - Tabs are laid out by the row's columns. Appendix A's symbols are
     drawn whole.
   - The cursor is on its character's first column, clamped to the
     last column, and to column 1 left of a shifted view.
   - The select range is in reverse video over its characters, through
     the diamond's column when it goes past it.
6. **The command line** is read key by key and echoed by EDT on the
   command row.
   - DELETE erases the last key, and Ctrl/U erases the whole line.
   - Any other control key goes in the line as `^x`, so Ctrl/W and
     Ctrl/Z are not commands there.
   - The arrows act at once when the line is empty. In a line being
     typed, an arrow ends the line as RETURN does, without its own
     move (C06).
   - On the screen, V's column (UP's and DOWN's) is the column the
     whole line shows the character in, tabs and symbols taking their
     width (L02's DOWN onto T10's 1). *(Found by the oracle, subtask
     8.)*
   - A message replaces the message row with BEL first, unless SET
     QUIET. The command stays on its row until the next key.
7. **The insert state** (I, R) takes keys into the text at the cursor.
   - RETURN splits the line, DELETE erases back (Phase 168's joining
     at a line's start), and TAB inserts a tab.
   - Other control keys are inserted, and Ctrl/Z ends it. An escape
     sequence (an arrow) is inserted as its characters (C06).
   - SET WRAP: nothing wraps while typing. When the insert ends, if
     the cursor's column is past the wrap column, the line is broken
     after the last blank before the cursor (C01).
8. **Key reads.** EDT reads one key at a time without the driver's echo.
   Escape sequences are assembled into keys. The driver's ` Cancel `
   and ` Interrupt ` echoes stay the driver's.
9. **The bytes.** Going in and going out are VMS's sequences, byte for
   byte (cheap, and a real terminal shows them):
   - in: `ESC \ ESC < ESC [?6l ESC [m ESC )0 ESC [4l ESC [H`, DECCOLM,
     the region, `ESC [H`, `ESC >` (nokeypad) or `ESC =` (keypad),
     `ESC [J`;
   - out: the command echoed, the region the whole screen, the cursor
     to the last row (`ESC [24H` at 24 lines) and LF, then line mode's
     prompt, or the leaving sequence with DECCOLM back to the
     terminal's width when it changed.
   Between them only the screens are matched (Phase 166's Decision 7).
   govax draws the rows that differ and scrolls with the region when
   SET TERMINAL SCROLL is on and the window moved less than its
   height. It doesn't use a VT102's insert and delete line (SET
   TERMINAL EDIT is kept and shown, and changes nothing drawn).
10. **The command row's echoes and the messages** are VMS's texts, from
    Phases 166 to 168. One line of EXT's output is a message.
11. **termscript's size is a statement**, `SET SIZE columns rows`, so
    that a script carries its size to any runner. A runner whose
    Terminal can't be resized fails the statement.
12. **The scaling rules** (Phase 166's Decision 6), each VMS's at 24
    lines:
    - the window: the page less two lines; SET LINES 1 to that;
    - SET CURSOR's default: a third and two thirds of the window, as
      Phase 167 made it (7:14 at 22, 9:18 at 28, 16:32 at 48);
    - TOP and PAGETOP: no number of their own. "The window stays full"
      is already the window's size, so they scale by themselves;
    - SECT: the keypad's `16L.` becomes `nL.`, n being 16 × the
      window's lines / 22, rounded down (16 at 22, 20 at 28, 34 at 48),
      from the terminal's page and not SET LINES (the manual: SET LINES
      doesn't change SECT). This is Phase 170's key table. The author
      chose scaling over VMS's 16 at every size (2026-12-12);
    - SET SCREEN: at a terminal whose width is 80 or 132, a width above
      80 sends `ESC [?3h` and one of 80 or less `ESC [?3l`, as on VMS.
      At a terminal of any other width, EDT sends no DECCOLM, and the
      screen's width is the smaller of SET SCREEN's and the terminal's
      (govax's choice: the terminal can't show more).
13. **EXT's output**: one line is a message; two or more scroll the
    whole screen as line mode's output, then "Press return to
    continue" waits. Any key ends it and is thrown away (C04), and the
    window is redrawn. The output keeps the command row's reverse video
    unless it sets its own (TYPE's lines reset it), and "Press return
    to continue " is in reverse video.
14. **Ctrl/C and Ctrl/Y.** Ctrl/C is echoed ` Cancel ` by the driver,
    and EDT notes it and reads on (C05). The cursor stays where it was.
    - In a command line being typed, the line isn't run at its RETURN:
      EDT redraws, rings, and shows "Aborted by CTRL/C", cleared at
      once.
    - At an empty command line, the next key is thrown away: EDT
      redraws, rings, and shows "CTRL/C ignored".
    - In the insert state, keys go on into the text. At Ctrl/Z, EDT
      redraws, rings, and shows "CTRL/C ignored".
    - govax echoes what EDT echoes where EDT believes the cursor is,
      and so doesn't copy VMS's junk rows between the Ctrl/C and the
      redraw. The oracle lists those screens; the screens after the
      redraw are compared (Phase 166's Decision 7).
    After Ctrl/Y and CONTINUE, EDT redraws nothing until REF, as VMS.

## Where things stand

The phase is done: CHANGE at a VT100 under SET NOKEYPAD is VMS's
nokeypad screen, at any terminal size, held to the probe's pictures by
`TestEDT169Oracle` (16 of 26 cases match in every picture; the rest
differ only where the oracle lists why). What stays different or
unconfirmed is DEVIATIONS.md's "[Phase 169] EDT's screen": the window's
rule beyond the five lines that show it and C07's `-L`, what ends TOP's
hold, SHOW BUFFER's read-ahead, the driver's Cancel and Interrupt
notices, and govax's choices for what the run didn't try.

Follow-ups:

- Phase 170 (keypad mode) uses the screen as it stands, and scales
  SECT (Decision 12).
- A probe could settle the window's rule (lines with BR under and
  without TOP's hold), SHOW BUFFER's read-ahead, and the driver's rule
  for a notice's CR or CR LF.

**The author's hands-on check** (at a real terminal). *Run 2026-12-12:
every item passed, at the single-user console and at an SSH session to
multiuser govax.*

1. At an 80 × 24 terminal window, at the single-user console: `EDIT/EDT`
   a file of 40 lines or more, `SET NOKEYPAD`, `CHANGE`. The window fills
   rows 1 to 22, rows 23 and 24 are empty, and the cursor is on line 1.
2. Type `30L` and RETURN: the command echoes in reverse video on row 23,
   and line 31 lands on row 15. Type `XYZ`: the bell, and "Invalid
   subcommand" on row 24, cleared by the next key. Try DELETE and Ctrl/U
   on a typed line, and the arrow keys.
3. `I`, RETURN, some text, RETURN, TAB, DELETE, Ctrl/Z: the text goes in
   as typed, `I` stays on row 23 until Ctrl/Z.
4. `EXT SHOW BUFFER`: two lines, "Press return to continue", any key
   draws the window again.
5. Type `4C`, Ctrl/C, then RETURN: "Aborted by CTRL/C" flashes and the
   line isn't run. Ctrl/Y, then `CONTINUE`: DCL's lines stay until `REF`.
6. `EX` (back to `*`), `CHANGE`, then `QUIT`: DCL's prompt on the last
   row, the terminal's keypad and modes as they were (type at DCL, use
   the arrows for recall).
7. Resize the window to about 100 × 30 between sessions, `EDIT/EDT`
   again: `SHOW SCREEN` shows 100, and on the screen the window is 28
   rows, `EXT SHOW CURSOR` 9:18.
8. Resize during a session: the window follows, the command row on the
   page's next to last row.
9. 132 columns: at an 80-column window, `EXT SET SCREEN 132` on the
   screen (the terminal must allow DECCOLM; in xterm, "Allow 80/132
   column switching"), a long line shown to column 132, then `EXT SET
   SCREEN 80` and `QUIT`. The terminal is back at 80 columns.
10. The same at an SSH session's terminal (multiuser govax).
11. A long line: the diamond (◆) in column 80; `EXT SET NOTRUNCATE`
    wraps it with `◆ ` at each row's start. This needs the terminal's
    DEC special graphics; a terminal without them shows a backquote.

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
- The author ran `edt169.script`: `vax/edt169.capture`, no failed wait.
  Read it, its 144 screens summarized by command, cursor, and rows.
  Wrote "The first half" of the probe's run: the layout, the command
  line and messages, the bytes going in and out, where CHANGE puts the
  line, the scrolling rule and its limits, SET LINES' pull on SET
  CURSOR (7:7, which `setLines` gets wrong), TOP's rule and its hold,
  and PAGETOP as PAGE and TOP.
- The author ran `edt169b.script`: `vax/edt169b.capture`, one failed
  wait. The generator gave I01's second session two QUITs, the first
  typed as text in the insert state. Read it, and wrote "The second
  half": long lines both ways, SHL and SHR, SET SCREEN, the select
  range, the command line, the bell, Ctrl/C, EXT's output and "Press
  return to continue", the insert state, inserted and deleted lines,
  SET TEXT, keypad mode's way in and out, leaving, Ctrl/Y.
  - ER -3L D5L's delete past the end was tried on govax's engine (a
    host file in hardcopy change mode): it deletes to the end and errs,
    as VMS did.
- Wrote 14 decisions (the scaling rules in Decision 12, SECT's for the
  author to confirm) and subtasks 2 to 9 rewritten.
- Wrote `edt169c.script` (S04, C01 to C07, X04; 469 statements, 139
  screens) for what the run left open. It parses. The phase doesn't
  wait for it.
- Subtask 1 done.
- SECT scales with the page: `nL.` with n = 16 × window lines / 22,
  rounded down, the window from the terminal's page, not SET LINES
  (the author's choice; Decision 12).
- Subtask 2 done: key reads.
  - ttline's `Params.Key`: the first key ends the read, a character as
    the line's one character (a UTF-8 character whole), a control
    character (DEL among them) as its terminator, an escape sequence
    as its terminator whole (MaxLen doesn't cut it) or BadEscape.
    Nothing is edited or filtered, whatever the terminal's line editing.
  - corevms's `ReadTerminalKey` and `KeyReads` (`keyread.go`): a
    synchronous read in the terminal's queue, as a line read is, with
    no echo, no filter, and escape; the driver keeps its result as a
    `$QIO` read's (`take`, `hasResult`), not in the cooked lines, so a
    Ctrl/Z is a key, not the input's end. `TerminalReadReady` knows it.
    A line read of the process's left in the queue gives way to it.
  - dclshell: `CommandIO.ReadKey` and `KeyReads`. The session path
    (`readSessionCommandIO`) and the console's (`readDrivenWith`) take
    the read to make, so key reads wait, cancel, and interrupt as line
    reads do: the CPU handed back or lent, Ctrl/C's ` Cancel `, Ctrl/Y's
    level and CONTINUE, a hang-up.
  - edt: the optional `KeyReader` (`ReadKey`, `KeyReads`); dclcmd's
    `edtTerminal` is one. DEFK's and HELP's `readKey` reads a key there,
    and keeps the line read standing in for keys elsewhere.
  - Tests: ttline's `TestKeyReads`; corevms's `TestKeyRead*` (a
    virtual line: keys typed ahead, escape sequences, Ctrl/Z, a line
    read before and after, a hang-up, Ctrl/C, the scheduler off);
    edt's `TestChangeKeyReads`; multitest's `TestEDTKeyReadsSession`
    and `TestEDTKeyReadsConsole` (Up whole and unechoed, DEFK taking
    HELP's H with ELP typed ahead as on VMS, HELP's keys, Ctrl/C,
    Ctrl/Y and CONTINUE).
  - `TestProbeSessions`' terminal reads keys too, and X01 is no longer
    a known difference: from DEFK on its output is VMS's byte for byte,
    compared joined (`probeSessionJoined`), as the probe typed each line
    there while EDT still worked on the one before and the capture's
    steps split the output elsewhere.
- The author ran `edt169c.script`: `vax/edt169c.capture`, no failed
  wait. Read it, and wrote "The third part's run": SET WRAP's one break
  at the insert's end, inserts keeping the cursor's row only below SET
  CURSOR's top row, TOP's hold kept through errors and deletes, any key
  at "Press return to continue", Ctrl/C noted and read past, the
  arrows ending a command line and inserted as text in the insert
  state, and a window starting on a wrapped part of a line. Decisions
  2, 4, 6, 7, 13, and 14 updated, and the second half's pointers to
  edt169c marked. The second half's note that Ctrl/C moved the cursor
  to 1,1 was a misreading: it was there already.
- Subtask 3 done: termscript's sizes.
  - `SET SIZE columns rows` (`Session.SetSize`): the Terminal told
    first, if it is a `Resizer`, then the screen model resized
    (vtscreen's new `Resize`: what fits stays, the region the whole
    screen, the cursor kept on it, RIS going back to the new size, and
    DECCOLM's mode set at 132). A Terminal that isn't one fails the
    statement, the size kept.
  - `corevms.ScriptTerminal.Resize`: the virtual line's size, which
    now also wakes the machine and is taken once (`TakeResize`), so the
    terminal's width and page follow as at an SSH client's window
    change (`serviceResizes`). `HostTerminal.Resize`: the
    pseudo-terminal's window size (SIGWINCH to the program).
  - Tests: vtscreen's `TestResize`; termscript's `TestSetSize` (132 ×
    50 and 100 × 30, a Terminal that can't be resized, one that
    refuses) and `TestHostTerminalSize` (`stty size`); multitest's
    `TestScriptSizesSession` and `TestScriptSizesConsole` (F$GETDVI's
    DEVBUFSIZ and TT_PAGE, EDT's SHOW SCREEN at 100, and EDT's
    leaving sequence addressing row 30). corevms's `TestVirtualLine`
    counts the resize's wake-up.
  - USERS-GUIDE.md's statement table has SET SIZE.
- Subtask 4 done: the screen manager (`screen.go`, `screenrows.go`).
  - A line's rows (`layoutLine`): truncated, shifted by SHL's columns,
    the diamond when more remains than the width, a symbol or tab the
    left edge cuts as blanks (L01's `    end`), and by govax's choice one
    the diamond cuts too; or wrapped under NOTRUNCATE, `◆ ` and width −
    2 columns a row, a tab to its own row's stop (L02's `◆ T10   end`).
    Each byte's row and column, the cursor clamped to the last column
    and to column 1 left of the view. Form feeds as SET TEXT PAGE's
    text, [EOB] as SET TEXT END's, never shifted. The select range's
    characters reversed, never a terminator, and the diamond when the
    range goes past it.
  - The window: its top a buffer mark (`buffer.Mark`, new: it keeps to
    its line through inserts and deletes) and a row of its line, so
    a window can start on a wrapped part (C07). `center` (CHANGE's),
    `settle` (the rule for lines put in, by `buffer.Grown`, also new;
    the scrolling rule; the limits), TOP (`topLine`) and its hold,
    SHL's and SHR's shift.
  - **Decision 2 refined**: the rule applies after each command, not
    each command line (`nkLine` settles the window after each). W07's
    `BR 40L TOP`, typed while TOP held line 40 at the top, left line 41
    on row 15: BR scrolled to the buffer's top and 40L down again. With
    the rule after the whole line the window wouldn't have moved.
  - The frame (the window, blank rows below a short SET LINES, the
    command and message rows in reverse video, the cursor) and drawing:
    the going-in sequence of Decision 9, DECCOLM at a terminal 80 or
    132 wide only (`resize` for SET SCREEN), the region the window's
    rows under SCROLL and none for one row, then each row rewritten from
    its first difference, after a scroll of the region by the rows that
    leave most already shown (LF at its foot, `ESC M` at its top). REF's
    `forget` clears and draws it all.
  - Tests (`screen_test.go`, every draw checked against the frame
    painted afresh on a vtscreen of its own): L01's truncated lines and
    cursor, EIGHTBIT; SHL and SHR; L02's wrapped lines; R01's select
    range; W02, W04, W06, and W07's windows (every W07 step, SET LINES 5
    included, as VMS showed it); C02's inserts and deletes; SET SCREEN's
    widths (L03) and a terminal 100 wide; the going-in bytes; and
    moves, messages, a long command, NOTRUNCATE, and REF at 80 × 24,
    132 × 50, and 100 × 30, SET CURSOR scaled to 16:32 and 9:18.
    `buffer`'s `TestMarks`.
- Subtask 5 done: nokeypad mode on the screen (`screenmode.go`).
  - CHANGE at a VT100 under SET NOKEYPAD (and not under SET KEYPAD,
    which is Phase 170's, nor at a VT52) runs the screen: the going-in
    bytes, the window centered (Decision 2's CHANGE), the commands
    given with CHANGE run, then a loop that draws and reads a command
    line key by key. Hardcopy change mode is unchanged.
  - The command row (`typeScreenLine`): EDT's echo in reverse video on
    the command row, running on to the message row when longer than a
    row; DELETE, Ctrl/U (back to the text), other control keys put in
    the line and echoed `^x`; the first key clears the last command and
    its message; an empty line clears them; an arrow at an empty line
    runs at once (its message on the message row alone), and in a
    typed line ends it unmoved (C06).
  - A command line's run (`screenLine`): its output taken from the
    session's writes, which go to the screen's pending text while it is
    on (`write`, `leave`, and SET SCREEN's width sequence held back);
    an error is the message row's, with BEL unless SET QUIET, the
    command kept on its row; one line of output is a message; more is
    shown with "Press return to continue" (subtask 7 makes it VMS's).
  - The window settled after each command of a line (subtask 4's
    `nkLine`) and after each key of the insert state.
  - The insert state (`screenInsert`): I or R alone (with no ^Z) leaves
    the command on its row and takes keys into the text: RETURN splits,
    DELETE is `-DC` (joining at a line's start), TAB and other control
    keys and escape sequences are inserted as characters, Ctrl/Z ends
    it and clears the row, and SET WRAP then breaks the line after the
    last blank before the cursor when the cursor is past the wrap
    column (C01, `wrapInsert`). I with ^Z inserts and wraps at once.
    R deletes the select range first.
  - TOP, SHL and SHR (8 columns times the count), REF, and BELL (BEL on
    the screen) made real.
  - Leaving: EX back to line mode (the region the whole page, the
    cursor to the last row, LF, then the `*` prompt), QUIT and EXT
    EXIT/QUIT by the leaving sequence, the window centered again at the
    next CHANGE.
  - Tests (`screenmode_test.go`, `Run` at a terminal reading keys into
    a vtscreen): W01's in and out (the going-in bytes twice, EX's
    screen, QUIT's bytes); M01's command row (echo, DELETE, Ctrl/U,
    errors and bells, SET QUIET, BELL, `3C)`, a line of 89 keys,
    Ctrl/W); the arrows (W05, C06); I01's insert state; C01's SET WRAP;
    X02's EXT (one line, more, any key redraws, `EXT FIND =PASTE`);
    TOP, SHL, SHR, REF; CHANGE under SET KEYPAD and at a VT52; 132 × 50
    and 100 × 30. multitest's `TestEDTScreenSession` and
    `TestEDTScreenConsole` type a session at a govax terminal and the
    driven console (CHANGE, I, text, Ctrl/Z, an error, EX, QUIT) and
    check the screen.
- Subtask 6 done: the screen's settings at any size.
  - SET LINES pulls SET CURSOR in as W06 showed: the bottom to the
    lines less one, the top to the bottom (`setLines`; it made the top
    one less than the bottom). 7:14 is 7:9 at 10 lines and 7:7 at 8,
    kept at 22, the cursor then held on row 8. SET CURSOR typed with
    the top equal to the bottom stays "Numeric value illegal" (the
    manual's rule; the run tried no such case).
  - The settings given with EXT on the screen redraw it by the screen's
    differences after the command line: SET LINES and SET CURSOR
    (the scrolling rule applied at once, the region and the rows below
    a shorter window), SET SCREEN (DECCOLM at an 80- or 132-column
    terminal, lines cut at the width), SET TRUNCATE, SET TEXT, SET
    TERMINAL SCROLL and EIGHTBIT. SET TERMINAL EDIT changes nothing
    drawn (Decision 9). SET KEYPAD and SET TERMINAL VT52 or HCPY given
    with EXT take effect at the next CHANGE (govax's choice,
    unconfirmed: the run gave neither on the screen).
  - SET WRAP in the insert state was subtask 5's (`wrapInsert`).
  - Sizes: the window is SET LINES, at most the page less two, and SET
    CURSOR's bounds are pulled in to the window shown (`bounds`). A
    terminal resized under EDT (termscript's SET SIZE, a host window)
    is measured before each draw and before each command line: a page
    of another length moves the command and message rows to its last
    two, the scrolling rule applied to the window at once, and the
    terminal's region sent again (`forget` now forgets the region too).
    VMS's EDT reads the page once; this is govax's choice
    (unconfirmed). SET CURSOR's default and SET LINES' most scale with
    the page from Phase 167; SECT's scaling is Phase 170's.
  - Tests: `TestScreenLines` (W06's every SET LINES step: 7:9, 7:7, the
    hold on row 8, SET LINES 23 and SET CURSOR 5:22 illegal, one line
    with no region, 22 again), `TestScreenSettings` (L03's SET SCREEN
    132, 40, 100, 80 and the columns each gives, NOTRUNCATE, SET TEXT
    END, EIGHTBIT, NOSCROLL and SCROLL, QUIT at 132 putting 80 columns
    back), `TestScreenResized` (24 rows to 12 to 30, at 80 and 100
    columns).
- Subtask 7 done: EXT's output, Ctrl/C, Ctrl/Y, and refresh.
  - EXT's output (Decision 13, X02): none clears the command and
    message rows at once (`EXT SET TAB 4`, `EXT FIND =PASTE`); one line
    is the message row's, with no "Press return to continue", ringing
    only if it rang (an error's BEL); two or more are written from the
    message row, each line's end scrolling the whole page up with the
    command, then "Press return to continue " (`showOutput`).
  - Their rendition is the command row's reverse video until TYPE's
    lines, which on the screen begin with `ESC [m` (`typeCommand`
    writes `plainOutput`); "Press return to continue " is in reverse
    video, `ESC [7m` written again before it when TYPE's lines turned
    it off. One line of TYPE's is a message in normal video
    (`screenText.plain`). Every reverse video run of X02's screens is
    matched (`TestScreenEXT`'s `reverses`).
  - Any key at "Press return to continue" ends it and is thrown away
    (C04's L, DOWN, Ctrl/Z), and the page is drawn again; a Ctrl/C or
    Ctrl/Y read there ends it too (govax's choice, unconfirmed).
  - Ctrl/C (Decision 14, C05): EDT notes it and reads on. In a typed
    line, keys go on into it, and at its RETURN (or an arrow ending it)
    the line isn't run: the page is drawn again over the driver's
    Cancel, BEL, "Aborted by CTRL/C", cleared at once. At an empty line
    the next key is thrown away and the page drawn again with BEL and
    "CTRL/C ignored", which stays until the next key. In the insert
    state the keys go on into the text, and Ctrl/Z ends it with the
    page drawn again, BEL, and "CTRL/C ignored". SET QUIET drops the
    BEL. govax draws every key where EDT believes the cursor is, so
    VMS's junk rows between the Ctrl/C and the redraw aren't copied
    (C05's screens 365 to 378).
  - The driver's Cancel notice at EDT's key read: VMS's was CR (a line
    typed) or CR LF (an empty line), `ESC 7 ESC [7m Cancel ESC [m ESC
    8`, then CR LF. govax's is CR LF or CR by its cursor's column, and
    a blank row after (corevms's `notice`, from DCL's records). Only
    the rows before EDT's redraw differ; which rule VMS's driver
    follows the run doesn't show (unconfirmed, for DEVIATIONS.md).
  - Ctrl/Y and CONTINUE (E01): the read resumed, EDT draws nothing, and
    DCL's rows stay until REF, which `forget`s and draws the page.
  - Tests: `TestScreenEXT` (X02 step by step, every reverse run; C04),
    `TestScreenCtrlC` (C05's three cases, the bells, SET QUIET),
    `TestScreenCtrlY`; the key-reading test terminal writes the driver's
    Cancel on the screen, so the redraw has to cover it. multitest's
    screen script adds Ctrl/C in a typed line and at an empty one, EXT
    TYPE WHOLE and a key at "Press return to continue", and Ctrl/Y,
    CONTINUE, and REF, at a session's terminal and the driven console.
- Subtask 8 done: the oracle.
  - `TestEDT169Oracle` (multitest, `edt169oracle_test.go`) types the
    three scripts at the driven console, a key when the terminal reads,
    keeps their SCREENs, and compares each case's pictures with VMS's
    in order (the header with the cursor, modes, and region; every row;
    every reverse video run). A picture at DCL's prompt is compared as
    VMS's prompt, beginning with CR LF, would have left it.
    `GOVAX_EDT169_DUMP` writes both sides of a differing case. The run
    takes a second.
  - Found and fixed on the way:
    - **The driver wrapped EDT's screen.** EDT's writes went through
      the terminal driver's formatting, whose column doesn't follow
      `ESC [nH`, so it broke rows at what it took for column 80. VMS's
      EDT ends each row it draws with CR LF; govax's addresses each row
      instead, so its screen is written unformatted, as IO$M_NOFORMAT:
      `edt.RawWriter`, `dclcmd.CommandIO.WriteTerminalRaw`, and
      corevms's `Environment.WriteOutputRaw`. Line mode is still
      formatted.
    - **The window's rule is per line again** (Decision 2, revised:
      per command only under TOP's hold). C02 and W08.
    - **V's column on the screen** is the shown column of the whole
      line (Decision 6). L02.
    - **Leaving after a Ctrl/C**: a QUIT or EXT EXIT from a screen a
      Ctrl/C was read on begins with CR LF, not CR, as line mode's
      output does after a cancelled read (M01's and C05's last
      pictures; `screen.cancelled`). After EX the same is unconfirmed,
      and govax writes CR.
  - 16 cases match in every picture: W01 to W08, L01 to L03, R01, I01,
    T01, C02, C06. The other 10 differ only in the pictures the oracle
    lists (`edt169Theirs`): the driver's Cancel and Interrupt notices
    and VMS's rows a row off after them (M01 28; C05 4, 7 to 12; E01 9
    to 11); SHOW BUFFER's count of lines read, VMS reading further
    ahead on the screen (X02, C03, C04: 44 for a window of 22, by a rule
    the run doesn't show); SET TERMINAL EDIT's VT102 insert and delete
    line on the probe's VT100 (D01 11 to 13); keypad mode (K01, Phase
    170); VMS's driver wrapping EXT TYPE's long line by its own column
    count (C01 22); C07's `-L` (6, 7, and the QUIT after).
  - `internal/edt`'s replay: the scripts need DCL to make their files
    and the oracle runs them in a second, so a second replay of every
    picture through `Run` would repeat it. `screenmode_test.go`'s tests
    take the cases' screens through `Run` by hand instead.
  - Other sizes: `TestScreenSizesRun` and `TestScreenSizes` (132 × 50,
    100 × 30, worked from Decision 12), and multitest's
    `TestEDTScreenSizes` at a govax terminal resized by SET SIZE: a
    132-column line whole, the command and message rows 49 and 50, SET
    CURSOR 16:32, and at 100 × 30, 9:18 and rows 29 and 30.
  - testdata/edt169's README has the oracle's section.
- Subtask 9 done: the documents.
  - USERS-GUIDE.md: EDT's introduction says what CHANGE is where, and a
    new section, "Nokeypad mode on the screen", covers the window, the
    command row, the scrolling rules and SET CURSOR, SET LINES, TOP,
    SHL, SHR, REF, long lines, SET SCREEN 132, the insert state and SET
    WRAP, EXT's output, Ctrl/C and Ctrl/Y, and the ways out, with a
    screen from a run (`2L S/Tuesday/Wednesday/`, then `EL` typed).
    DEFK's and HELP's paragraph no longer says they read a line.
  - doc.go: the Terminal's KeyReader and RawWriter, and Phase 169's
    files. CLAUDE.md: the phase done, Phase 170 next; the map's EDT entry
    names RawWriter and the oracle. PLAN.md: 169 done.
    VAX-VMS-INTERNALS.md: the output queue's column doesn't follow
    cursor moves, so a full-screen program writes unformatted.
  - DEVIATIONS.md: a "[Phase 169] EDT's screen" entry, and the Phase
    168 entry's items Phase 169 resolved marked so (key reads, CHANGE
    at a VT100 under SET NOKEYPAD, V's column on the screen).
  - The author's checklist is in "Where things stand".
- The author's hands-on check: all eleven items passed, at the
  single-user console and logged in over SSH. Nothing to fix.
