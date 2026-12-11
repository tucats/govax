# Phase 171 — EDT: startup files, macros, the journal, and HELP

**Status:** planned 2026-12-11; not started.

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 171. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it, the manual, and a
probe, and rewrites the subtasks before any other work starts.

## Goal

EDT's session is set up and kept as VMS's is: the startup files in the
Dictionary's order, macros as line-mode commands, a journal of every
session that `EDIT/EDT/RECOVER` replays after a lost line, and HELP from
EDT's own library.

## What this phase has

- **Startup files** (manual 1.6; DCL Dictionary): `/COMMAND=file`
  (type `.EDT`), else the logical name `EDTSYS`, else
  `SYS$LIBRARY:EDTSYS.EDT`, else `EDTINI`, else `EDTINI.EDT` in the
  default directory; `/NOCOMMAND`; SET COMMAND within a startup file
  (a missing file ignored); SET VERIFY, SHOW COMMAND; only the
  one-line INSERT and REPLACE in a startup file; SET MODE CHANGE.
- **Macros** (manual 1.8): DEFINE MACRO name, the buffer of that name
  run as line-mode commands, a macro that redefines a command, CLEAR
  removing it, INCLUDE to load one.
- **The journal** (manual 1.5; Decision 8): written to `name.JOU` (or
  `/JOURNAL=file`) in the default directory, deleted by EXIT and QUIT
  unless `/SAVE`, kept when the session ends abnormally (a hung-up
  line, a stopped process); `/NOJOURNAL`, `/READ_ONLY`; three Ctrl/Z
  as QUIT/SAVE; `/RECOVER` replaying it, then journaling on into the
  same file; the last keys before a crash may be lost.
- **HELP** (Decision 11): `SYS$HELP:EDTHELP.HLB`, written from the
  manual; line mode's HELP with topics and subtopics (`HELP CHANGE
  SUBCOMMANDS TADJ`, `HELP DEFINE KEY VT100`); SET HELP and SHOW HELP;
  the keypad key help that Phase 170's PF2 shows.

## Subtasks (as now seen)

1. **The survey and its probe** (`testdata/edt171`): the startup order
   with each file present or missing, SET VERIFY's output, a macro's
   behavior and errors, the journal's name and when it is deleted or
   kept, `/RECOVER`'s screen as it replays, `/RECOVER` with no journal,
   HELP's topic list and prompts (layout only). Settle the journal's
   format with the author if Decision 8 changed. Rewrite subtasks 2 to
   8.
2. **Startup files**: the search order, SET COMMAND, SET VERIFY, SHOW
   COMMAND, the rules for what a startup file may contain.
3. **Macros**: DEFINE MACRO, running one, CLEAR.
4. **The journal**: written as keys and lines are read, flushed at each
   wait, kept or deleted by the rules above; a test that hangs a
   session's line up partway.
5. **`/RECOVER`**: the replay, then the session going on; the errors.
6. **HELP**: EDTHELP.HLB's sources and its `go generate` step (with a
   `TestCommittedImage`-style check), line mode's HELP, SET and SHOW
   HELP, and the keypad key help.
7. **The oracle**: `edt171`'s logs replayed; the recovery test.
8. **Documents**: USERS-GUIDE.md's sections, doc.go, the system
   volume's `SYS$LIBRARY:EDTSYS.EDT` (absent by default, as on VMS, or
   a sample: the survey decides).

## Where things stand

Not started.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
