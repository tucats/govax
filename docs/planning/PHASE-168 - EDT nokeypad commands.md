# Phase 168 — EDT: nokeypad commands and hardcopy change mode

**Status:** planned 2026-12-11; not started.

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 168. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it, the manual, and a
probe, and rewrites the subtasks before any other work starts.

## Goal

The nokeypad command language of the manual's Part IV runs against the
buffer model with a cursor: every verb, entity, count, sign, string, and
buffer specifier, and the commands run together on one line. It is the
engine under both screen modes: a keypad key is a nokeypad string
(Decision 4). This phase tests it without a screen, through hardcopy
change mode (SET TERMINAL HCPY, CHANGE), which prints the current line
with the cursor's character in brackets at a `C*` prompt.

## What the language has (the manual, Part IV)

- **Form**: `[+|-][count] VERB [+|-][count]entity[=buffer]`; no spaces
  within a command, spaces optional between commands; `n(...)` repeats;
  a final `.` (in key definitions) runs the commands.
- **Entities**: C, L, BL, EL, NL, W, BW, EW, SEN, BSEN, ESEN, PAR, BPAR,
  EPAR, PAGE, BPAGE, EPAGE, BR, ER, SR, V, `"string"`, and SET ENTITY's
  delimiters, SET WORD [NO]DELIMITER, SET PARAGRAPH [NO]WPS.
- **Verbs**: the move command (an entity alone), ADV, BACK, APPEND, ASC,
  BELL, CHGC, CHGL, CHGU, `^c`, CLSS, CUT, D, DATE, DEFK, DESEL, DLWC,
  DMOV, DUPC, EX, EXT, FILL, HELP, I (both forms), KS, PASTE, QUIT, R,
  REF, RESET, S, SEL, SHL, SHR, SN, SSEL, TAB, TADJ, TC, TD, TGSEL, TI,
  TOP, UNDC, UNDL, UNDW, XLATE; the prompt `?'text'`; GOLD and RESET as
  key-definition words.
- **State**: the direction (ADV, BACK), the select range, the delete
  character, word, and line buffers (with `<CR>` for a line terminator),
  the search and substitute buffers, the PASTE buffer's partial lines,
  the default case of DLWC, DUPC, DMOV, the tab size and level.

XLATE has no calling program at a terminal; the survey decides what it
does there (VMS's message, from a probe). REF, TOP, SHL, and SHR do
nothing visible in hardcopy change mode and are finished in Phase 169.

## Subtasks (as now seen)

1. **The survey and its probe** (`testdata/edt168`, in hardcopy change
   mode on the simh VAX, where the cursor shows as text): each entity's
   movement in both directions from chosen positions, at line ends and
   the buffer's ends; each verb's effect and the cursor after it; the
   undelete cases; CHGC's table (the keypad CHNGCASE chart); SUBS's
   definition `CUTSR=DELETE PASTEKS""`; the error texts. Rewrite
   subtasks 2 to 10.
2. **The parser**: commands into a tree, with counts, signs, entities,
   strings (with `^c` and the prompt form), buffers, and repeats; the
   errors.
3. **The cursor model and entities**: a position in the buffer (line and
   column, the line terminator as a position, `[EOB]`), each entity's
   movement in each direction, SET ENTITY, the word and paragraph
   options.
4. **The editing verbs**: D, I, R, CHGC/CHGL/CHGU, DATE, ASC, `^c`, the
   default case.
5. **The delete buffers**: D's three buffers and UNDC, UNDL, UNDW, with
   the cursor after each as the manual gives it.
6. **Select ranges and buffers**: SEL, DESEL, TGSEL, SSEL, SR; CUT,
   APPEND, PASTE (any buffer), KS; S, SN, CLSS.
7. **Tabs**: TAB, TADJ, TC, TD, TI; FILL with entities.
8. **Hardcopy change mode**: the `C*` loop, the printed line, EX, EXT,
   QUIT, and CHANGE from line mode when the terminal is HCPY.
9. **The oracle**: `edt168`'s logs replayed; the engine's tests.
10. **Documents**: USERS-GUIDE.md's nokeypad section, doc.go.

## Where things stand

Not started.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
