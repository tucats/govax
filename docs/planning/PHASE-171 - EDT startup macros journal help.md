# Phase 171 — EDT: startup files, macros, the journal, and HELP

**Status:** planned 2026-12-11; subtask 1 begun 2026-12-12 (the survey
and the probe written, waiting for the probe's run).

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

## The survey (subtask 1, 2026-12-12)

### The manual

The *OpenVMS EDT Reference Manual*'s Part I sections 1.5 (the journal),
1.6 (startup command files), and 1.8 (macros) were read, and Part III's
DEFINE MACRO, HELP, INCLUDE, QUIT, SET COMMAND, SET HELP, SET VERIFY,
SHOW COMMAND, and SHOW HELP, Part II's HELP function, and the DCL
Dictionary's EDIT/EDT (the text by `pdftotext`; the scratch copy isn't
kept). What they say:

- **The startup files.** "These files can contain only line-mode
  commands", SET and DEFINE KEY most often; a Ctrl/M in a SET or DEFINE
  KEY must be typed from change mode. The order is the Dictionary's:
  `/COMMAND=file` (type `.EDT`, no wildcards); else the logical name
  EDTSYS; else `SYS$LIBRARY:EDTSYS.EDT`; else the logical name EDTINI;
  else `EDTINI.EDT` in the default directory; else the defaults. The
  manual's 1.6 and SET COMMAND leave the logical names out. Only one of
  them is read: a system file that wants the user's must end with SET
  COMMAND EDTINI.EDT (SET COMMAND's example). `/NOCOMMAND` skips them
  all.
- **SET COMMAND file** works only in a startup file. It needs at least
  the name; the type defaults to `.EDT`. A missing file is ignored and
  the current file goes on. Its example puts commands after a SET
  COMMAND, which suggests a nested file returns to the one that named it
  (the probe's C08). At the prompt Phase 167's probe found it silent.
- **SHOW COMMAND** in a startup file shows that file's name as EDT reads
  it; its example shows `EDTSYS` and then `EDTEXPERT`, the names without
  type or directory (or the logical name, for EDTSYS: C05 settles which).
  During the session it shows nothing.
- **SET VERIFY** shows a startup file's or a macro's commands as they
  run. Its example shows the commands after SET VERIFY, each on a line
  of its own, before the first line of the input or "Input file does
  not exist".
- **Macros.** A macro is a buffer of line-mode commands; DEFINE MACRO
  name adds the name to the line-mode commands, and the name is then a
  command. It may come before or after the buffer has its text. A macro
  named as a command (TYPE) takes its place until CLEAR name deletes
  the macro (CLEAR is given the macro's name "as the buffer
  specifier"). INCLUDE puts a stored macro in its buffer. In a startup
  file the macro's text is made with the one-line INSERT (`INSERT;
  INSERT; DATE:`), comments after `!` on the same line.
- **The journal** records each keystroke. EXIT and QUIT delete it; it is
  kept when the session ends abruptly, and by EXIT/SAVE, QUIT/SAVE, and
  three Ctrl/Z. Its name is the input's with type `.JOU`, in the
  *default* directory unless `/JOURNAL=file` names another; "the last
  few commands ... may not be recorded". `/NOJOURNAL` writes none;
  `/READ_ONLY` is `/NOJOURNAL/NOOUTPUT`; `/NOOUTPUT` still journals.
  `/RECOVER` "reads the appropriate journal and processes whatever
  commands it contains", then journals the new work into the same file;
  a journal under another name needs `/RECOVER/JOURNAL=file`. QUIT's
  page suggests editing a saved journal ("delete the last few commands
  from the journal file") before `/RECOVER`, so VMS's journal can be
  edited as text (J05's DUMP/RECORD shows its records).
- **HELP [topic [subtopic [subsubtopic]]]**, any time at the `*`
  prompt, from keypad mode's COMMAND, from nokeypad's EXT. HELP alone
  gives general information and how to ask for a topic. The manual's
  examples are the topics' shape: `HELP JOURNAL`, `HELP CHANGE
  HARDCOPY`, `HELP DEFINE KEY VT100`, `HELP RESEQUENCE /SEQUENCE`,
  `HELP CHANGE SUBCOMMANDS`, `HELP CHANGE SUBCOMMANDS TADJ`, `HELP EXIT
  /SAVE`. SET HELP [file] (default `SYS$HELP:EDTHELP.HLB`; SET HELP
  alone or SET HELP EDTHELP goes back to it) and SHOW HELP (`Help file
  name: SYS$COMMON:[SYSHLP]EDTHELP.HLB;1`, the probe's text, as Phase
  167's G02 saw). The keypad's HELP key uses "the HELP file that is
  currently available" too (H07 sees whether it reads the library).

### The code (Phases 166 to 170)

- **The session's start** (`files.go`'s `start`) opens the input and
  shows its first line; nothing reads a startup file. `Options.Command`
  and `Options.Journal` (`edt.go`) are filled from the command and read
  by nothing. A startup file is a second source of line-mode commands
  for `commandLine` (`line.go`), with no prompt and no echo but SET
  VERIFY's.
- **SET COMMAND** (`settings.go`'s `setCommandFile`) keeps its file for
  SHOW and does nothing else; SHOW COMMAND shows it. **SET VERIFY** is a
  flag (`Settings.Verify`) shown by SHOW VERIFY and read by nothing.
- **DEFINE MACRO** (`keys.go`'s `defineCommand`) checks its name as a
  buffer name and nothing more. Line mode's dispatch (`line.go`'s
  command table) is a fixed table: a macro is a name looked up before
  it, its buffer's lines run through `commandLine`. **CLEAR**
  (`buffers.go`) deletes a buffer; it is to remove the macro too.
  **INCLUDE** (`filecmds.go`) reads into any buffer already.
- **The journal**: none. `dclcmd/edt.go` refuses `/RECOVER` with
  `%EDT-E-NORECOVER` (Phase 166's Decision 19); `/JOURNAL`,
  `/NOJOURNAL`, and `/SAVE` are accepted and do nothing (`exitCommand`,
  `quitCommand`, three Ctrl/Z in `lineMode`). Every key and line EDT
  reads comes through the `Terminal` (`edt.go`): line mode's `s.read`,
  the screen's key reads (`screenmode.go`, `keypadmode.go`), the
  prompts (`prompts.go`), and the insert state. A journal is a wrapper
  there: each line or key read is written as it is read, and a replay
  is a Terminal that gives the journal's reads first, then the real
  terminal's. The `FileSystem` (`files.go`, `dclcmd/edtfiles.go` over
  `rms/edtfile.go`) is to gain the journal's create, append, flush,
  delete, and read.
- **HELP**: line mode's HELP (`settings.go`'s `helpCommand`) says the
  library can't be opened; SET HELP and SHOW HELP work against
  `HelpLocator` (`findHelp` names `SYS$HELP:EDTHELP.HLB` when it's
  there, which it isn't yet). The keypad's HELP (`keypadhelp.go`) draws
  VMS's diagram and layout with govax's own page texts in Go; hardcopy
  change mode's HELP gives line mode's message (`change.go`).
  `internal/help` has DCL's HELP sessions (topics, subtopics, prompts,
  "Additional information available:"), and `internal/bootdata`'s
  `HelpLibraries` builds each library from `.hlp` sources (`mkhelp`, a
  `go generate` step with its test); EDTHELP.HLB is one more entry.

### The probe

The probe is `testdata/edt171`. Its README lists the cases and the
files. Three scripts run one after the other, and the first makes every
file: `edt171.script` (S01, S02, C01 to C14, M01 to M08, X01; 849
statements) for the startup files and the macros, `edt171b.script`
(S03, J01 to J05, R01 to R08, X02; 535 statements) for the journal and
`/RECOVER`, `edt171c.script` (S04, H01 to H08; 276 statements) for HELP.
All three parse. Nothing is written outside `SYS$SYSDEVICE:[EDT171]`:
`SYS$LIBRARY:EDTSYS.EDT` is tried with SYS$LIBRARY a process logical
name for one EDIT at a time (C06). The run is to settle these
questions, for subtasks 2 to 8:

1. **The order** (C01 to C06): which file each combination reads, what
   a missing `/COMMAND` file says (and `$STATUS`), `/COMMAND` with no
   file, whether a logical name's file takes `.EDT` and the default
   directory or SYS$LIBRARY, whether a missing EDTSYS or EDTINI file
   falls through to the next, and that only one is read.
2. **SHOW COMMAND's name** (C02 to C08): as typed, as the logical name,
   or the file's full name; when it is written (at once, or when the
   file is done, as the manual says).
3. **SET VERIFY's output** (C07, C08, M06): each command's line, its
   case, comments and blank lines, whether SET NOVERIFY and SET VERIFY
   themselves show, where it falls before the first line, and macros.
4. **SET COMMAND** (C08, C14): nested files and the return, a missing
   one, recursion's end, and SET COMMAND at the prompt.
5. **Errors and odd commands in a startup file** (C09 to C12): how an
   error shows and whether the file goes on, a bare INSERT, SET MODE
   CHANGE and CHANGE (the screen at the start), and QUIT.
6. **Macros** (C13, M01 to M08): running, case, abbreviation, words
   after the name, `;` after it, an empty macro, a macro named TYPE and
   CLEAR, an error midway, DEFINE MACRO's name rules, a macro that
   changes buffer or calls another, its buffer edited later, a bare
   INSERT in a macro, SET VERIFY, COMMAND and EXT, recursion.
7. **The journal** (J01 to J05): its size as commands are typed (when
   VMS writes it), its attributes and records, the versions EXIT/SAVE,
   QUIT/SAVE, and three Ctrl/Z leave, a second session's journal, its
   directory for an input elsewhere, `/JOURNAL`'s forms, `/NOJOURNAL`,
   `/READ_ONLY`, `/NOOUTPUT`.
8. **`/RECOVER`** (R01 to R08): what the replay shows (the outputs again,
   or nothing, and in keypad mode the screen), the mode it ends in,
   whether the journal goes on in the same file, a second recovery, no
   journal (the message and `$STATUS`), `/NOJOURNAL` and `/READ_ONLY`,
   `/JOURNAL`, another file's journal, a journal ending in QUIT/SAVE or
   three Ctrl/Z, the startup file during recovery, and an input changed
   since.
9. **HELP** (H01 to H08, layout only): HELP alone, a topic, a subtopic,
   "Additional information available:", whether it prompts (`Topic?`)
   or pauses after a page, abbreviations and wildcards, topics it lacks,
   EDTHELP.HLB's top-level topics (LIBRARY/LIST), SET HELP to another
   library and HELP there, HELP from COMMAND and EXT on the screen, the
   keypad's HELP key under another library, and HELP in a procedure.

The phase waits for the run before rewriting subtasks 2 to 8.

## Where things stand

Subtask 1 is begun: the survey is written and the probe,
`testdata/edt171`, is ready to run on the simh VAX. Once its captures
are in `vax/`, subtask 1 reads them, writes the decisions, and rewrites
subtasks 2 to 8.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).

### 2026-12-12

- Subtask 1 begun.
  - Read the EDT Reference Manual's journal, startup file, and macro
    sections (1.5, 1.6, 1.8), Part III's DEFINE MACRO, HELP, INCLUDE,
    QUIT, SET COMMAND, SET HELP, SET VERIFY, SHOW COMMAND, and SHOW HELP,
    Part II's HELP function, and the DCL Dictionary's EDIT/EDT.
  - Surveyed `internal/edt` as Phase 170 left it (the session's start,
    SET COMMAND, SET VERIFY, DEFINE MACRO, CLEAR, INCLUDE, the reads a
    journal would wrap, HELP, SET HELP, the keypad's HELP),
    `dclcmd/edt.go`'s `/RECOVER` refusal, and `bootdata`'s help
    libraries.
  - Wrote "The survey" and the probe `testdata/edt171`: `edt171.script`
    (25 cases), `edt171b.script` (15), and `edt171c.script` (9), with
    its README. All three parse.
  - Waiting for the author's run on the simh VAX.
