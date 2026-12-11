# Phase 167 — EDT: line mode

**Status:** planned 2026-12-11; not started.

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 167. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, including what Phase 166 delivered, checks each requirement
below against it, against the manual, and against a probe of EDT on the
simh VAX, and rewrites the subtasks before any other work starts.

## Goal

Every line-mode command of the manual's Part III works as VMS 7.x's
EDT does it, with the same output and messages: a user can do all their
editing at the `*` prompt. At the end of this phase only CHANGE is
missing (it says so), and the help (Phase 171).

## What line mode has (the manual, Part III)

- **Specifiers**: range (`.`, numbers with fractions, `THRU` and `:`,
  `WHOLE`, `BEGIN`, `END`, `BEFORE`, `REST`, `SELECT`, `"string"` and
  `-"string"`, `+n`, `-n`, combinations such as `"Dear Sir:"+1`, `%` in
  front of a word in the implied TYPE); buffer (`=name`, `BUFFER name`,
  a bare name for CLEAR); string (either quote; `/s1/s2/` with any
  delimiter but `%` and `_`).
- **Qualifiers**: `/BRIEF[:n]`, `/DUPLICATE:n`, `/NOTYPE`, `/QUERY`
  (Y, N, A, Q), `/SAVE`, `/SEQUENCE[:initial[:increment]]`, `/STAY`.
- **Commands**: CHANGE (until Phase 169: a message), CLEAR, COPY,
  DEFINE KEY (stored for Phase 170), DEFINE MACRO (Phase 171), DELETE,
  EXIT, FILL, FIND, HELP (Phase 171), INCLUDE, INSERT, MOVE, NEXT, the
  implied TYPE, PRINT, QUIT, REPLACE, RESEQUENCE, SUBSTITUTE,
  SUBSTITUTE NEXT, TAB ADJUST, TYPE, WRITE.
- **SET and SHOW**: AUTOREPEAT, CASE, COMMAND, CURSOR, ENTITY, FNF,
  HELP, KEYPAD, LINES, MODE, NUMBERS, PARAGRAPH, PROMPT, QUIET, REPEAT,
  SCREEN, SEARCH, SUMMARY, TAB, TERMINAL, TEXT, TRUNCATE, VERIFY, WORD,
  WRAP; SHOW BUFFER, FILES, KEY, VERSION. The screen's settings are
  stored and shown here and take effect in Phase 169.
- **Search** (SET SEARCH): GENERAL, EXACT, WPS, CASE INSENSITIVE,
  DIACRITICAL INSENSITIVE over the DEC Multinational Character Set;
  BOUNDED at page markers. Shared with the other modes.
- **Display**: line numbers right-aligned before a tab; SET NONUMBERS;
  SET CASE's apostrophe flags; long lines wrapped at the screen width;
  `[EOB]`; the control-character symbols of Appendix A.

## Subtasks (as now seen)

1. **The survey and its probe** (`testdata/edt167`): each command's
   output and messages, abbreviations and their minimums, every range
   form, `/QUERY`'s prompts and answers, the numbers given to copied
   and inserted lines, RESEQUENCE's report, FILL's breaks, the
   diacritical rules of each SET SEARCH form, SHOW's texts, and the
   errors (a bad range, a line not found, a null string, "No
   substitutions"). Rewrite subtasks 2 to 10. *(From Phase 166's runs,
   A.5 and A.6: also the numbers INSERT gives once 0.01 has no room; a
   `VFC` file EDT didn't write (a batch log) and a stream file read;
   SHOW BUFFER's `*` while MAIN is unread, which Phase 166 found VMS
   shows; V01's SHOW texts, which were read one command late.)*
2. **The range specifier**, complete, parsed and resolved against the
   buffer model, with the current line's movement after each command.
3. **Buffers**: the buffer specifier in every command, FIND (lines and
   strings, `FIND =MAIN .` and its position memory), CLEAR, SHOW
   BUFFER (with MAIN's `*` count while unread, if govax reads lazily;
   the survey decides).
4. **Copying and deleting**: COPY, MOVE, DELETE, REPLACE (both forms),
   `/QUERY`, `/DUPLICATE`, and their reports.
5. **Search and substitution**: the search state shared with the other
   modes, SET and SHOW SEARCH, SUBSTITUTE with `/BRIEF`, `/NOTYPE`, and
   `/QUERY`, SUBSTITUTE NEXT and NEXT with omitted strings.
6. **Files and numbering**: RESEQUENCE, `/SEQUENCE` on EXIT and WRITE,
   INCLUDE, WRITE, PRINT (its form feeds and numbered lines).
7. **Formatting**: FILL with SET WRAP and the screen width, TAB ADJUST
   with SET TAB.
8. **SET and SHOW**: the rest of the list above, each stored where the
   later phases will read it.
9. **The oracle**: `edt167`'s logs replayed; the engine's own tests.
10. **Documents**: USERS-GUIDE.md's line-mode section, doc.go.

## Where things stand

Not started.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
