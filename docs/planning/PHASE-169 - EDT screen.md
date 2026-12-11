# Phase 169 — EDT: the screen

**Status:** planned 2026-12-11; not started.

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

## Where things stand

Not started.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
