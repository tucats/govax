# Phase 170 — EDT: keypad mode

**Status:** planned 2026-12-11; not started.

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 170. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it, the manual, and a
probe, and rewrites the subtasks before any other work starts.

## Goal

CHANGE (with SET KEYPAD, the default) is EDT's keypad mode on a VT100:
the keypad of figure 1-1, the arrows, BACKSPACE, DELETE, LINEFEED, TAB,
RETURN, and the control keys of section 1.2, each with its preset
nokeypad definition (SHOW KEY shows them), GOLD for the alternate
functions and repeat counts, typed text inserted at the cursor (with
SET WRAP), and keys defined by DEFINE KEY and Ctrl/K. The VT52 keypad
and the LK201's extra keys are out of scope (the author).

## What keypad mode has (the manual, Part II)

- **The functions**: ADVANCE, APPEND, BACKSPACE, BACKUP, BOTTOM, CHAR,
  CHNGCASE (its chart), COMMAND, CUT, DEL C, DEL EOL, DELETE, DEL L,
  DEL W, DOWN, ENTER, EOL, FILL, FIND, FNDNXT, GOLD, HELP, LEFT, LINE,
  LINEFEED, OPEN LINE, PAGE, PASTE, REPLACE, RESET, RETURN, RIGHT,
  SECT, SELECT, SPECINS, SUBS, TAB, TOP, UND C, UND L, UND W, UP, WORD;
  Ctrl/A, C, D, E, F, K, L, M, R, T, U, W, X, Z and their GOLD forms.
- **GOLD**: alternate functions; GOLD digits as a repeat count (to
  32,767), GOLD minus for one reversed command; GOLD and a keyboard
  character as a definable key; SET NOREPEAT.
- **Definitions**: keypad keys by EDT's numbers (figure 1-4), CONTROL,
  GOLD CONTROL, GOLD character, [GOLD] DELETE; linked keys (BACKSPACE
  and Ctrl/H, TAB and Ctrl/I, LINEFEED and Ctrl/J, RETURN and Ctrl/M);
  keys that can't be defined; a definition without a final period
  waiting for the next key; Ctrl/U and RESET while defining.
- **Prompts**: "Search for:", "Command:", "Press the key you wish to
  define", "Now enter the definition terminated by ENTER", SPECINS's
  number at the foot; ADVANCE and BACKUP ending a FIND prompt.
- **HELP** (PF2): the keypad diagram and the control keys' list, then a
  key's help for each key pressed, the space bar to leave.

## Subtasks (as now seen)

1. **The survey and its probe** (`testdata/edt170`, keypad mode at
   24 × 80 on the simh VAX): each function's screen and cursor, the
   CHNGCASE chart's rows, GOLD counts and GOLD minus, SUBS's steps,
   Ctrl/K's dialogue, SHOW KEY's texts for the presets, SPECINS, the
   prompts, and the HELP screens' layout (not their text, Decision 11).
   Rewrite subtasks 2 to 10.
2. **The key table**: keys by name and number, the presets as nokeypad
   strings, the linked keys, the keys that can't be defined.
3. **GOLD and the pending command**: the alternate functions, repeat
   counts, GOLD minus, typed text, and the definition that waits for
   the next key.
4. **The functions' special cases** that a nokeypad string alone does
   not give (the CHNGCASE chart, ENTER, RESET, the vertical column),
   each against the probe's screens.
5. **Definitions**: DEFINE KEY, Ctrl/K's dialogue, DEFK, SHOW KEY.
6. **Prompts**: FIND, COMMAND (line-mode commands from keypad mode, with
   "Press return to continue"), SPECINS.
7. **The keypad HELP**: the diagram for the terminal's width, the key
   help screens (text from Phase 171's library; until then, the
   manual's one-line function list).
8. **termscript's EDT key names**: GOLD, the functions by name (`KEY
   FNDNXT`, `KEY GOLD FIND`), a GOLD count, so scripts read as the
   manual's examples do.
9. **The oracle**: `edt170`'s scripts against govax, screen for screen.
10. **Documents and a hands-on check**: USERS-GUIDE.md's keypad section
    with the Mac's keyboard recipe (Phase 165's follow-up), doc.go, and
    a checklist for the author at Terminal.app and iTerm2.

## Where things stand

Not started.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
