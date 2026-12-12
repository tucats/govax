# Phase 171 — EDT: startup files, macros, the journal, and HELP

**Status:** planned 2026-12-11; done 2026-12-12.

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

Rewritten 2026-12-12 from the probe's run (Decisions 1 to 12).

1. **The survey and its probe** (`testdata/edt171`, four scripts on the
   simh VAX): the startup order with each file present or missing, SHOW
   COMMAND, SET COMMAND, SET VERIFY, errors and odd commands in a
   startup file, the macros' rules, the journal's name, form, and life,
   `/RECOVER`'s replay in line and keypad mode and its errors, and
   HELP's topics and layout. Rewrite subtasks 2 to 8. (done 2026-12-12)
2. **Startup files** (Decisions 1 to 4): the search order and its
   messages (`Command file does not exist`, EDITORABO's value in
   `vmsdef`), a startup file read as line-mode commands after the input
   and the journal are opened, blank lines and comments, errors going
   on, a bare INSERT, CHANGE refused, SET MODE CHANGE starting change
   mode, QUIT and EXIT; SET COMMAND as a transfer; SHOW COMMAND's names;
   SET VERIFY's echo. (done 2026-12-12)
3. **Macros** (Decision 5): DEFINE MACRO making its buffer, a macro's
   name looked up before the commands, in full and in any case; its
   lines read as it runs; errors going on; a bare INSERT; CLEAR ending
   it; the depth limit. (done 2026-12-12)
4. **The journal** (Decision 6): the FileSystem's journal (create,
   append, flush, close, delete); the lines and keys EDT reads written as
   records, flushed at each wait for input; kept or deleted by the
   rules; a lost session's journal kept (hang-up, Ctrl/Y and an image,
   STOP), with a multitest test that hangs a line up partway. (done
   2026-12-12)
5. **`/RECOVER`** (Decision 7): dclcmd's refusal (Phase 166's Decision
   19) gone; the startup file, the replay with its echo in line mode
   and on the screen, a last ending record skipped, the redraw, the
   session journaling on into the same file; no journal's message;
   `/NOJOURNAL` and `/READ_ONLY`. (done 2026-12-12)
6. **HELP** (Decisions 8 to 10): EDTHELP.HLB's sources in
   `bootdata/files/edthelp` (VMS's topic tree, govax's words) and its
   `HelpLibraries` entry with mkhelp's check, on the system volume as
   `SYS$HELP:EDTHELP.HLB`; line mode's HELP through `internal/help` in
   EDT's layout; HELP from COMMAND and EXT; the keypad's HELP reading
   its diagram and pages from the library, and "No help available for
   that key" from one without them. (done 2026-12-12)
7. **The oracle**: `TestEDT171Oracle` over the four captures, HELP's
   cases held by their layout (the names, the lists, the blank lines,
   the prompts), not VMS's text; C14's 58,000 lines cut to a few passes;
   the recovery test. (done 2026-12-12)
8. **Documents**: USERS-GUIDE.md's EDT sections (startup files, macros,
   the journal and `/RECOVER`, HELP), doc.go, VAX-VMS-INTERNALS.md if
   a mechanism it describes moves, DEVIATIONS.md's unconfirmed rules and
   Phase 166's Decision 19 resolved, CLAUDE.md and PLAN.md at the end.
   No `SYS$LIBRARY:EDTSYS.EDT` is shipped: the simh VAX has none (S01).
   (done 2026-12-12)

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

## The probe's run (2026-12-12)

### The first part: `edt171.capture`

The author ran `edt171.script` on the simh VAX. The capture is
`testdata/edt171/vax/edt171.capture`; its eleven failed waits are listed
in the probe's README (C03's and C14's are findings; M06's and M07's
were the script's faults, run again by `edt171d.script`, written after
this run; M08's is a finding, its `$STATUS` asked again). What it
settles:

- **The order** (C01 to C06). EDT opens the names `EDTSYS` and `EDTINI`,
  so a logical name of that name redirects the file:
  - `/COMMAND=file` takes type `.EDT` and the default directory (`B`,
    `B.EDT`, `[.SUB]C`, a full name with a version). A missing one ends
    EDT before the input is read: `Command file does not exist`,
    `File name:NOSUCH` (no blank after the colon), `%RMS-E-FNF, file not
    found`, `%EDT-F-EDITORABO, Editor aborted`. (The `$STATUS` the run
    showed, `%X00038090`, is DCL's `%CLI-W-IVVERB`, from the QUIT the
    script typed at DCL afterwards; edt171b's C17 asks again.) `/COMMAND`
    alone is the default
    search; `/COMMAND=B/NOCOMMAND` reads none.
  - EDTSYS: the logical name as `B` found nothing (its default is
    `SYS$LIBRARY:.EDT`, unconfirmed: no `[EDT171.LIB]B.EDT` was tried) and
    EDT went on to EDTINI.EDT; as a full name it was read, and EDTINI.EDT
    wasn't; as a missing full name EDT went on to EDTINI.EDT. So a
    missing EDTSYS file falls through.
  - `SYS$LIBRARY:EDTSYS.EDT` with SYS$LIBRARY a process logical name was
    read (shown as `EDTSYS`), and EDTINI.EDT wasn't, unless it ended with
    `SET COMMAND EDTINI.EDT`; then both, EDTINI.EDT under its name as
    the SET COMMAND gave it. With EDTINI defined, `SET COMMAND
    EDTINI.EDT` still read `EDTINI.EDT` (WRAP 60, not B's 61): the
    logical name `EDTINI` doesn't translate `EDTINI.EDT`, a name with a
    type.
  - EDTINI: the logical name as `B` read B.EDT in the default directory,
    as a full name that file; as a missing file, nothing, with EDTINI.EDT
    there: a missing EDTINI file is the end of the search.
  - No file at all: the defaults, and SHOW COMMAND at the prompt shows an
    empty line.
- **SHOW COMMAND** in a startup file writes the name as EDT opened it,
  at once: `EDTINI`, `EDTSYS`, `B`, `B.EDT`, `[.SUB]C`, the full name as
  typed, `EDTINI.EDT` (as SET COMMAND named it), `VER`. At the prompt,
  after a startup file, it shows an empty line; after SET COMMAND B at
  the prompt it shows `B` (SET COMMAND there stores the name and runs
  nothing: WRAP stayed `nowrap`).
- **SET COMMAND** (C08): a missing file is ignored silently; a found one
  is read, and the file that named it does *not* go on: CHAIN.EDT's
  SET WRAP 50 and SHOW WRAP after `SET COMMAND CHAIN2` never ran. So SET
  COMMAND is a transfer, as the manual's SHOW COMMAND example has it,
  not a call. A file naming itself (C14) loops with no limit, each pass
  a SHOW COMMAND, until Ctrl/Y.
- **SET VERIFY** (C07, C08, M06): each command is written as read, as it
  is in the file (lower case kept), comments too (`! a comment line`),
  before its output; SET VERIFY itself isn't written (it wasn't on
  yet), SET NOVERIFY is, and the commands after it aren't. A blank line
  isn't written but is run: it moved to line 2 and showed it, as RETURN
  at the prompt does (C16 asks again). *(Corrected in subtask 2: the
  empty line before line 2 is the blank line written, and the empty line
  before the start's line is the file's end; see the fourth part's
  C16.)* Verification stays on into the
  session (SHOW VERIFY `verify` after VER.EDT, which ended with SET
  VERIFY). A macro's lines are written as they run.
- **When the startup file runs**: after the input is opened (SHOW BUFFER
  in it gave `=MAIN   2*      lines`, TYPE 1 showed line 1), before the
  first line is shown. What the start shows comes after the file's
  output, and it is the line the file left current: line 1 after VER.EDT
  (its TYPE 1), line 3 after INS.EDT (its REPLACE 2), `[EOB]` after
  ERR.EDT (its TYPE 99); on a new file, "Input file does not exist" and
  `[EOB]`.
- **Errors in a startup file** (C09) are shown as at the prompt (the
  command upper-cased under its caret, the message) and the file goes
  on: `Unrecognized command`, `Numeric value illegal` (SET WRAP 999),
  `[EOB]` (TYPE 99), `Invalid string` (SET COMMAND with no file).
  `$STATUS` after QUIT is `%X00000001`.
- **INSERT and REPLACE** (C10): the one-line forms work, saying what
  they say at the prompt (`1 line deleted` for REPLACE; on a new file
  `No lines deleted`, and then the REPLACE's text read as a command:
  `Unrecognized command`). A bare INSERT takes the file's following
  lines as text to its end (SHOW WRAP became a line).
- **SET MODE CHANGE** (C11) starts the session in keypad mode on the
  screen, after the file; the startup's SET TAB after it still ran.
  CHANGE in a startup file says `Change mode can be entered only from a
  terminal` and goes on in line mode.
- **QUIT in a startup file** (C12) ends EDT after the first line is
  shown, and nothing after it runs. (C12's `$STATUS` was DCL's, as in
  C03; C12's LETTER.JOU may have been an earlier case's: edt171d's C15
  found `%X00000001` and no journal, and edt171b's C17 checks again.)
- **Macros** (C13, M01 to M05):
  - A macro's name is a command only in full (`SINC`, `SIN`
    "Unrecognized command"), in any case (`sincy`); a word after it
    `Unexpected characters after end of command`; `;` after it runs the
    next command. Running one says nothing; its commands' outputs show
    (none for INSERT;). It runs in the current buffer, at the current
    line.
  - DEFINE MACRO makes its buffer if there is none (`FORM   No
    lines`); an empty macro does nothing; defined again, nothing
    changes. Names: `9X` and `=NEW2` "Invalid buffer name" with the
    caret at the name, a word after "Unexpected characters after end of
    command"; MAIN, PASTE, and a 42-letter name are taken; `DEFINE MAC`
    is DEFINE MACRO.
  - A macro named TYPE takes TYPE's place in full: `TYPE` runs the
    macro; `TYPE 1` and `TYPE WHOLE` say "Unexpected characters after
    end of command"; `T 1` and `TY` are still TYPE. `CLEAR TYPE` deletes
    the buffer and the macro, and TYPE is TYPE again. CLEAR of a macro's
    buffer deletes the macro (BAD then "Unrecognized command"; FIND =BAD
    makes an empty buffer, no macro).
  - An error in a macro (M04) is shown as at the prompt and the macro
    goes on (the line after it ran).
  - A macro may change buffers (OUTER's FIND =MAIN) and go on reading
    its own lines, and call another macro. Its buffer is read as it runs:
    edited after DEFINE MACRO, the new text runs (M05); MNH run in its
    own buffer (M06, M07) ran the line its INSERT had just put there,
    as a command. A bare INSERT in a macro took the macro's following
    lines as text to its end (SET WRAP 55 became a line).
  - In a startup file (C13) the manual's MEMO example works as the
    manual has it, its `!` after a command a comment only outside an
    INSERT's text: `INSERT; INSERT;   !Blank line` inserts `!Blank
    line` into the macro, so MEMO's "blank lines" hold the comment.
  - From keypad mode's COMMAND (M07) a macro runs and the screen shows
    its insert; from nokeypad's EXT a failing line shows with
    "Press return to continue" (M10 again from MAIN).
  - A macro that calls itself (M08) ended EDT at once with no output,
    leaving the journal (M11 asks `$STATUS`).

### The fourth part: `edt171d.capture`

`edt171d.script`, run second. One failed wait (line 122), Ctrl/Z in
keypad mode answered by `<LF>*` with no CR (Phase 170's finding), lost
nothing. What it settles:

- **A macro from MAIN** (M09): INCLUDE's buffer was current in M06, not
  the macro's fault. Run from MAIN, MNH inserts its line above the
  current one and says nothing; under SET VERIFY its line `INSERT
  ;Merrimack, NH 03054` is written first.
- **From keypad mode's COMMAND** (M10) the macro runs and its insert
  shows on the screen; with SET VERIFY on, the verified line is written
  on row 23, the command row, and cleared with it. From nokeypad's EXT
  it runs with no "Press return to continue" (none is needed when there
  is no output), and the RETURN after it was a nokeypad empty command.
- **A startup file's QUIT** (C15) leaves `%X00000001`, and no journal.
  `%X00038090` is `%CLI-W-IVVERB`: the first part's status was DCL's.
- **Blank lines** (C16) in a startup file are RETURN: each moves to the
  next line and shows it, whether or not SET VERIFY is on, and are never
  verified. After the file the start shows the current line again (line
  3 shown twice). *(Corrected in subtask 2: under SET VERIFY each blank
  line is written, as an empty line, before the line it shows, and the
  file's end is written as one more, before the start's line: BLANK2's
  output is `SET WRAP 74`, an empty line, line 2, `TYPE .`, line 2, an
  empty line, line 3, an empty line, line 3; C07's empty lines are the
  same two.)*
- **A macro that calls itself** (M11) ends EDT with `%X1000043C`,
  `%SYSTEM-F-OPCDEC` (reserved opcode fault, its message inhibited):
  VMS's EDT overflows and faults. The journal (`LETTER.JOU;1`, 1 block)
  is left. govax will not fault: a depth limit with a message of its
  own, to be decided (unconfirmed by nature).

### The second part: `edt171b.capture`

`edt171b.script`, with C17. Its three failed waits (lines 89 to 93)
were the script's: J01's DIRECTORY and `@ATTR` after Ctrl/Y run an
image, which runs EDT down (edt166's C04), so its CONTINUE found no EDT
and its commands went to DCL. J01's question, the journal's size as a
session goes on, was lost; R06 answers most of it. Every `CONTINUE`
after such a command in R01 and J03 was the same, harmless. The run
settles:

- **The journal's file** is sequential, `RFM=VAR RAT=CR MRS=255`,
  created empty when the session starts (`0/3` blocks, `EOF=0`), before
  the startup file runs: C17's missing `/COMMAND` file left `J01.JOU`
  behind. Its status there is `%X008580A4` (`%EDT-F-NOMSG`: EDT's
  EDITORABO, facility 133, its text not in the system's messages).
- **Its records are the lines EDT read, as text**, one record each,
  exactly as typed (J05): `TYPE WHOLE`, `INSERT 2;inserted above line
  2`, the insert state's lines (`Yours truly,`), the Ctrl/Z that ended
  the insert state as the two characters `^Z`, an empty line for
  RETURN, `QUIT/SAVE` itself (R05). Ctrl/Z at the `*` prompt isn't
  written (three of them left only the INSERT before them), and nothing
  a startup file runs is (R07). In the screen modes the record is the
  keys' bytes, escape sequences raw (`ESC [B`, `ESC O q`), cut into
  records of 20 bytes, and a prompt's answer joins the record it falls
  in (R06's record 4, 37 bytes, holds the end of the typed text, KP0's
  keys, `ESC O P ESC O w`, `SET WRAP 59`, and ENTER's `ESC O M`). The
  last keys before the loss weren't written (R06's UP): VMS writes the
  screen's keys in 20-byte pieces and a line at once. Decision 8's
  text records are VMS's own form, so a user can edit a saved journal
  as the manual says.
- **Its name and place** (J03): the input's name and `.JOU` in the
  *default* directory, whatever the input's directory (`[.SUB]OTHER.TXT`
  gave `OTHER.JOU` in `[EDT171]`); `NOTYPE.` gave `NOTYPE.JOU`.
  `/JOURNAL=SAVE` gave `SAVE.JOU`, `=SAVE.XYZ` kept its type, `=[.SUB]`
  `[.SUB]J01.JOU`, `/JOURNAL` alone the default, `=.XJ` `OTHER.XJ` in the
  default directory. Each session makes a new version (J04: `;2` beside a
  lost `;1`).
- **Kept or deleted** (J02, J04, C17): EXIT and QUIT delete the
  session's own version only, older ones stay; EXIT/SAVE, QUIT/SAVE,
  three Ctrl/Z, a lost session (Ctrl/Y and an image), and a missing
  `/COMMAND` file keep it; a startup file's QUIT deletes it (C17, as
  edt171d's C15). `/NOJOURNAL` and `/READ_ONLY` make none; `/NOOUTPUT`
  does.
- **`/RECOVER`** (R01 to R08):
  - Before the replay the startup file runs again (R07: `EDTINI`, its
    one-line INSERT made again), unless `/NOCOMMAND`; nothing about the
    start (the first line) is shown yet.
  - Line mode: each record is written as it is replayed, as SET VERIFY
    writes a command, then its output (`4       It should reach you by
    Thursday.`, `1 line deleted`, `[EOB]`); the insert state's lines and
    `^Z` are written as read. Then the current line is shown, and the
    `*` prompt. A last record that ended the session (QUIT/SAVE) isn't
    run: R05's recovery stopped at the prompt.
  - The screen modes (R06): `CHANGE` is written, then the keys are
    replayed on the screen as typed (the screen drawn as it goes, the
    COMMAND prompt and its answer too); at the end EDT leaves the screen
    (`ESC >`, the full scrolling region, line 24) and enters it again,
    drawn whole, the cursor where the last journaled key left it, in
    keypad mode, the session going on there.
  - The session goes on into the same journal: no new version (R01);
    a recovered session lost again holds its old records and the new
    ones (R02, a second `/RECOVER` replaying both); EXIT or QUIT then
    deletes it (R02, R04's `MINE.XJ`).
  - No journal (R03, R04 without `/JOURNAL`): `%EDT-F-OPENIN, error
    opening SYS$SYSDEVICE:[EDT171]J01.JOU; as input` and `-RMS-E-FNF,
    file not found`, and EDT ends (its `$STATUS` hidden by the script's
    QUIT at DCL: unconfirmed, Phase 166's OPENIN `%X1085109C` taken).
    `/RECOVER/JOURNAL=MINE.XJ` reads that file.
  - `/RECOVER/NOJOURNAL` and `/RECOVER/READ_ONLY` replay the journal and
    write none after (the journal kept).
  - Nothing ties a journal to its file (R04: R01's journal copied to
    `J01.JOU` replayed into J01.TXT) or to the text it was made on (R08:
    replayed into a shorter file, the SUBSTITUTE on a missing line 4
    saying nothing, the INSERT 4 going in at `[EOB]`). `$STATUS` after
    a recovered session's QUIT is `%X00000001`.

### The third part: `edt171c.capture`

`edt171c.script`, no failed waits. HELP's text is VMS's and is read
here only for its topic names and layout (Phase 166's Decision 11).

- **EDTHELP.HLB** (S04, `LIBRARY/LIST/HELP`): 25 modules, CHANGE, CLEAR,
  COPY, DEFINE, DELETE, EXIT, FILL, FIND, HELP, INCLUDE, INSERT,
  JOURNAL, KEYPAD, MOVE, PRINT, QUIT, RANGE, REPLACE, RESEQUENCE, SET,
  SHOW, SUBSTITUTE, TAB, TYPE, WRITE. Their subtopics, as the run listed
  them (in the library's order, not sorted): CHANGE: ENTITIES,
  HARDCOPY, KEYPAD, NOKEYPAD, SUBCOMMANDS (SUBCOMMANDS: ADV, APPEND,
  ASC, BACK, BELL, CHGC, CHGL, CHGU, CLSS, CUT, D, DATE, DEFK, DESEL,
  DLWC, DMOV, DUPC, EX, EXT, FILL, HELP, I, KS, MOVE, PASTE, QUIT, R,
  REF, S, SEL, SHIFT, SSEL, SN, TAB, TADJ, TC, TD, TGSEL, TI, TOP,
  UNDELETE, XLATE, `()`, `^`); COPY /DUPLICATE /QUERY; DEFINE KEY (KEY-NAME,
  STRING, EXAMPLES, VT52, VT100, FUNCTION-KEYS) and MACRO; DELETE
  /QUERY; EXIT /SAVE /SEQUENCE; KEYPAD VT100, VT52; MOVE /QUERY; QUIT
  /SAVE; RANGE ALL, AND, BEGIN, BEFORE, BUFFER, DOT, END, FOR, LAST,
  MINUS, NUMBER, ORIGINAL, PLUS, REST, SELECT, STRING, THRU, WHOLE;
  RESEQUENCE /SEQUENCE; SET's and SHOW's settings, one each (SHOW adds
  BUFFER, FILES, KEY, VERSION); SUBSTITUTE `/BRIEF[:n]`, /NOTYPE, NEXT,
  /QUERY; TYPE
  /BRIEF /STAY; WRITE /SEQUENCE.
- **Line mode's HELP** (H01 to H05, H08) never prompts and never pauses:
  it writes the whole answer and the `*` prompt follows. The layout is
  the help librarian's, with nothing indented: after the echoed command
  an empty line, then each level's name on a line of its own with an
  empty line after it, then the text as the library has it, then, for
  a topic with subtopics, two empty lines, `Additional information
  available:`, an empty line, the names in columns of 11 (a longer name
  taking two), and an empty line. A request matching nothing gives
  `Sorry, no documentation on ZZZ` (the words matched so far shown as
  levels first: `CHANGE`, then `Sorry, no documentation on CHANGE
  ZZZ`), then the list where it stopped. Abbreviations match (`HELP JOU`,
  `HELP CH SUB TADJ`), case doesn't matter, an ambiguous word shows
  every match (`HELP S`: SET, SHOW, SUBSTITUTE), and `*` is a wildcard
  (`HELP SET W*`, `HELP *`). `HELP/JOURNAL` is a topic named
  `/JOURNAL`, and `;` ends HELP's words: `HELP JOURNAL;TYPE 1` shows the
  topic and then line 1.
- **SET HELP** (H05) to DCL's HELPLIB works, HELP then reading it (its
  own text, with VMS's indentation as stored); SET HELP alone and SET
  HELP EDTHELP go back to EDTHELP; a missing library says `Help file
  could not be opened` and `File name:` and the full name it tried
  (`SYS$COMMON:[SYSHLP]NOSUCH.HLB;`), the old library kept. SHOW HELP
  gives the full name with `;1`.
- **On the screen** (H06): HELP from keypad mode's COMMAND or nokeypad's
  EXT writes the same lines from row 24 upwards with the full scrolling
  region, then `Press return to continue` in reverse video; RETURN
  redraws the window and the session goes on.
- **The keypad's HELP key reads the library** (H07): with DCL's HELPLIB
  as SET HELP's, PF2 wrote `No help available for that key` on row 1
  (no diagram), and KP4 a page of that message and the three lines
  saying how to go on; the space bar left HELP. So the diagram and the
  keys' pages are EDTHELP.HLB's text (under KEYPAD, VT100 presumably),
  not EDT's code.
- **In a procedure** (H08) HELP writes the same lines, no prompt.

## Decisions

1. **The startup file's search** (C01 to C06, C03, C17). `/NOCOMMAND`:
   none. `/COMMAND=file`: that file, with `SYS$DISK:[].EDT` for what it
   leaves out; missing, `Command file does not exist`, `File
   name:` and the name as typed, the RMS error, and `%EDT-F-EDITORABO,
   Editor aborted`, EDT ending with `$STATUS` `%X008580A4` (the journal
   already made and left). Otherwise EDT opens the name `EDTSYS` with
   the default `SYS$LIBRARY:.EDT` (so `SYS$LIBRARY:EDTSYS.EDT`, or the
   file the logical name EDTSYS names); if there is none, the name
   `EDTINI` with the default `SYS$DISK:[].EDT`; if there is none,
   nothing. A missing EDTINI file ends the search. RMS's name rules do
   this, a logical name included, so govax opens the names as VMS does
   (the default for EDTSYS's name alone is unconfirmed: no file in
   `[EDT171.LIB]` named as EDTSYS was tried). govax ships no
   `SYS$LIBRARY:EDTSYS.EDT`.
2. **Reading a startup file** (C07 to C13, C16). After the input is
   opened and the journal made, before the start is shown, each line is
   a line-mode command, read as at the prompt with no prompt: errors are
   shown as there and the file goes on; a blank line is RETURN (moving
   to the next line and showing it); `!` lines are comments; a bare
   INSERT takes the rest of the file as its text; CHANGE says `Change
   mode can be entered only from a terminal`; SET MODE CHANGE starts the
   session in change mode once the file is done; QUIT (and EXIT,
   unconfirmed) ends EDT there, `$STATUS` success and the journal
   deleted. Then the start shows the current line the file left. Nothing
   a startup file runs is journaled; `/RECOVER` runs it again (Decision
   7).
3. **SET COMMAND** in a startup file is a transfer: the current file is
   closed and the named one read in its place (`SYS$DISK:[].EDT` for
   what it leaves out); a missing one is passed over silently and the
   current file goes on. A file naming itself loops as VMS's does, until
   Ctrl/Y (C14). *(Refined in subtask 2: govax's EDT runs in DCL's own
   process, where a loop that reads nothing would never see the Ctrl/Y,
   so a session's startup files stop after 64 transfers with govax's
   `%EDT-E-CMDLOOP, too many SET COMMAND transfers, the startup file
   ended`, and the session goes on; unconfirmed by nature.)* At the
   prompt SET COMMAND stores its name and reads nothing; with no file it
   is `Invalid string` (C09), there too (unconfirmed at the prompt). **SHOW COMMAND** in a startup file writes the name of the
   file being read, as it was opened (`EDTSYS`, `EDTINI`, `B`,
   `[.SUB]C`, `EDTINI.EDT`, a full name as typed); at the prompt, an
   empty line, or the name a SET COMMAND at the prompt stored.
4. **SET VERIFY** writes each command a startup file or a macro runs,
   as it is in the file (comments too, blank lines not), before its
   output; it stays on into the session. *(Refined in subtask 2 from C07
   and C16: a blank line is written too, as an empty line, and so is the
   file's end; every line read is written, a bare INSERT's text
   included, unconfirmed.)*
5. **Macros** (C13, M01 to M11). DEFINE MACRO name takes a buffer name
   (`Invalid buffer name` otherwise, MAIN and PASTE included, `DEFINE
   MAC` its abbreviation) and makes the buffer if there is none. A
   command word that is a macro's name in full, in any case, runs it,
   before the command table: a macro named TYPE takes TYPE's place, but
   `T` and `TY` are still TYPE. A word after the name is "Unexpected
   characters after end of command"; `;` runs the next command. The
   macro's lines are read one at a time from its buffer's first, as it
   runs (an edit to the buffer, even by the macro itself, is seen),
   each a line-mode command in the current buffer and line; an error is
   shown and the macro goes on; a bare INSERT takes the rest of its
   lines as text. CLEAR of its buffer ends the macro. VMS's EDT faults
   on a macro that calls itself (M11's `%SYSTEM-F-OPCDEC`); govax stops
   at a depth of 64 macros with govax's own message,
   `%EDT-E-MACRODEPTH, macros nested too deeply` (unconfirmed by
   nature), and goes on at the prompt (the author, 2026-12-12: a macro
   that calls itself fails gracefully rather than as VMS's does).
   *(Refined in subtask 3 from M06: a macro reads its buffer through the
   buffer's own current line, set to the first line when it starts and
   moved past each line as it is read. Run in its own buffer, MNH's
   INSERT went above the line it was to read next, so the first run read
   nothing more and the second read the line the first had put in. The
   limit stops every macro running and the rest of the line that ran
   them. Under SET VERIFY an error's line isn't shown again above the
   caret: M06's caret came under the verified line.)*
6. **The journal** (Phase 166's Decision 8 refined; J01 to J05, R05,
   R06, C17). VMS's own form: a sequential file, `RFM=VAR RAT=CR
   MRS=255`, its records the lines EDT read as text, exactly as typed
   (the insert state's lines, prompts' answers, an empty record for
   RETURN, `^Z` where Ctrl/Z ended the insert state; a Ctrl/Z at the `*`
   prompt not written); in the screen modes the keys' bytes, escape
   sequences raw, in records of at most 20 bytes. Where VMS holds keys
   back, govax writes what it has read and flushes it at each wait for
   input, so a lost session loses nothing; its screen records are cut
   there, so their lengths are govax's (unconfirmed by nature). The
   name is the input's name with `.JOU` in the default directory,
   `/JOURNAL=spec` taking what it leaves out from that; it is made when
   the session starts, a new version each time. EXIT and QUIT delete
   the session's own version; `/SAVE`, three Ctrl/Z, a missing
   `/COMMAND` file, and any other end (a hang-up, Ctrl/Y and an image,
   STOP) keep it; `/NOJOURNAL` and `/READ_ONLY` make none, `/NOOUTPUT`
   one. Being VMS's form, a VMS line-mode journal replays too, so
   Decision 8's refusal of VMS journals is dropped (the author,
   2026-12-12: govax's journal, more likely complete, is a welcome
   difference, and VMS's journals are accepted since the forms match).
   *(Refined in subtask 4: each key the screen reads is a record of its
   own, written as it is read, an escape sequence whole; a reader joins
   the records back into one stream of keys. A read Ctrl/C cancelled or
   Ctrl/Y interrupted is an empty record, as EDT takes it as an empty
   line. The nokeypad QUIT deletes the journal as line mode's QUIT does
   (edt168's runs, all ended by it, left none). A journal that can't be
   made is `%EDT-F-OPENOUT` and its RMS error, and EDT ends; a write that
   fails later is not said. Where the default directory is on the host,
   the journal is a host file there.)*
7. **`/RECOVER`** (R01 to R08). The journal (named as Decision 6 has
   it) is opened first; missing, `%EDT-F-OPENIN, error opening <full
   name> as input` and the RMS error, EDT ending (`$STATUS` Phase 166's
   OPENIN, `%X1085109C`, unconfirmed here). The startup file runs
   unless `/NOCOMMAND`. Then each record is replayed: in line mode
   written (as SET VERIFY writes) and run, its output shown; in the
   screen modes the keys run on the screen as typed. A record that
   would end the session (QUIT/SAVE, EXIT) is not run. After a screen
   replay EDT leaves the screen and enters it again, drawn whole. Then
   the start (the current line, or the screen) and the session goes on,
   journaling into the same file (records added); EXIT or QUIT deletes
   it. With `/NOJOURNAL` or `/READ_ONLY` the replay runs and nothing is
   written. No check ties a journal to its input or its text.
   *(Refined in subtask 5: a replay's commands are done as a startup
   file's are, quietly: no current line after INSERT, REPLACE, or DELETE,
   and no SUBSTITUTE count (R01, whose SUBSTITUTE showed its line and no
   "1 substitution", and R08, whose SUBSTITUTE on a line 4 no longer
   there, the range's next line [EOB], said nothing). The ending record
   is written with QUIT's empty line after it (R05's `QUIT/SAVE` and an
   empty line). No empty line ends the replay, as SET VERIFY's end has.
   A replay that ends on the screen gives back to line mode with no
   start shown (R06's Ctrl/Z, then `*`).)*
8. **EDTHELP.HLB** has VMS's 25 modules and the subtopic tree the run
   showed (names only), each topic's text written in govax's words from
   the manual (Phase 166's Decision 11), built as the other libraries
   are, and put on the system volume as `SYS$HELP:EDTHELP.HLB`.
   *(Refined in subtask 6: the sources are a file for each topic in
   `internal/bootdata/files/edthelp`, written to `docs/planning/
   STYLE-GUIDE.md`, built into `edthelp.hlb` by `go generate`, and
   installed with their sources in `[SYSTEM.SYSHLP.SOURCES.EDT]`, which
   BUILDHELP.COM rebuilds. A key line's text starts after an empty line,
   which HELP doesn't show. SUBSTITUTE's `/BRIEF[:n]` keeps the brackets
   as VMS's key does.)*
9. **Line mode's HELP** is `internal/help`'s Lookup and Render with
   EDT's layout (no indentation, no prompting; the empty lines and the
   lists as the run showed), the rest of the line its words up to `;`.
   On the screen its lines go through Phase 170's output path with
   "Press return to continue". SET HELP may name any help library.
   *(Refined in subtask 6: HELP's layout is `help.go`'s `helpText`
   over `help.Lookup`'s displays, its columns `help.Columns`. SET HELP
   with no file goes back to EDTHELP.HLB (H05). The FileSystem opens
   the library (`HelpReader`); dclcmd's falls back to the embedded copy
   for EDTHELP.HLB alone.)*
10. **The keypad's HELP** takes its diagram and pages from the library:
    Phase 170's texts in `keypadhelp.go` move into EDTHELP.HLB's
    KEYPAD VT100 topics (their names govax's, unconfirmed), drawn as
    Phase 170 draws them; a library without them gives `No help
    available for that key` as H07 showed. *(Refined in subtask 6:
    KEYPAD VT100's text holds the diagram in `+`, `-`, and `|`, which
    `boxRows` draws in the line drawing set; its subtopics are the keys'
    pages (PF1 to PF4, KP0 to KP9, MINUS, COMMA, PERIOD, ENTER, UP,
    DOWN, LEFT, RIGHT, DELETE, BACKSPACE, TAB, LINEFEED, RETURN, CTRL-A
    and the other control keys), a title being a line with no small
    letters. A GOLD letter's page is its control key's, `(CTRL/x)` in
    the title made `(GOLD x)`. KEYPAD VT52 holds the diagram that
    hardcopy change mode's HELP writes as it is, its pages laid out as
    Z06's: `FUNCTION  (KEY)`, dashes under the function, the text, the
    three lines at the foot. A digit or a minus sign is `That key is not
    definable` (Y06's 3), and a key with no page `No help available for
    that key`, on the screen as in hardcopy.)*

## Where things stand

Subtask 1 is done: the survey, the probe's four parts run on the simh
VAX and read (`vax/edt171.capture`, `edt171d.capture`,
`edt171b.capture`, `edt171c.capture`), Decisions 1 to 10, and subtasks 2
to 8 rewritten, the author's answers on Decisions 5 and 6 recorded.
Subtask 2, the startup files, is done (`internal/edt/startup.go`), held
to the capture's C01 to C13, C15, and C16 byte for byte by
`TestStartupProbe`. Subtask 3, the macros, is done (`macro.go`), held to
C13's MEMO, M01 to M06, and M09 the same way; M07 and M10 (from COMMAND
and EXT) are the oracle's (subtask 7). Subtask 4, the journal, is done
(`journal.go`, `rms.EDTJournal`, `edtFiles.CreateJournal`); multitest's
`TestEDTJournal` writes one through RMS and hangs the line up. Subtask 5,
`/RECOVER`, is done (`recover.go`, `edtFiles.OpenJournal`); multitest's
`TestEDTRecover` loses a session twice and replays it. Subtask 6, HELP,
is done (`internal/bootdata/files/edthelp`, `help.go`, `keypadhelp.go`,
`edtFiles.OpenHelp`): HELP's layout is held by `TestHelpLayout` to
H01 to H04's form, and `TestEDT167Oracle` now compares Z01's `H /ZZZ`
with VMS's byte for byte. Subtask 7, the oracle, is done:
multitest's `TestEDT171Oracle` replays the four scripts and holds every
case to VMS, the line-mode ones by their text, the screen's by their
pictures, and HELP's by their layout. Six cases differ for a reason
it gives (C11, C14, M08, M11, X01, R06). The oracle found six faults,
fixed in the subtask: EXT's output on the screen, SET VERIFY on the
screen, HELP's video on the screen, RENAME's relative output directory,
DIRECTORY's `/EXCLUDE` of an empty type, and DCL's IVVERB segment, as
well as EXIT's `$STATUS` and facility 133's name. Subtask 8, the
documents, is done, and with it the phase: USERS-GUIDE.md has EDT's
startup files, macros, journal files and recovery, and help, with
examples run on govax. Phase 172, the milestone and close-out, is next.

For Phase 172's documents (the author, 2026-12-12): USERS-GUIDE.md's
keypad section should say that RETURN at a prompt (`Command:`, `Search
for:`) goes into the answer as `^M`, and that only ENTER (or another
keypad key) ends it, as on VMS. Beside the PF1 to PF4 mappings for a
Mac, it should give ENTER's, `\033OM`, for a keyboard with no keypad.

Unconfirmed in subtask 2, and listed in DEVIATIONS.md:

- a `/COMMAND` file that is there but can't be read says `Command file
  could not be opened` (INCLUDE's word), then its name, RMS's reason,
  and EDITORABO;
- a missing input under `/NOCREATE` ends EDT before the startup file;
- EXIT in a startup file ends EDT as QUIT does, once the start is shown;
- a startup file's command whose error shows no caret (a string not
  found) still shows the current line, as at the prompt;
- SET MODE CHANGE in a procedure leaves EDT in line mode;
- the start after a startup file shows the current buffer's current
  line, whichever buffer the file left current;
- `!` begins a comment at the prompt and in EXT's commands as it does in
  a startup file.

Unconfirmed in subtask 3:

- CHANGE in a macro says `Change mode can be entered only from a
  terminal`, as in a startup file;
- CLEAR MAIN or CLEAR PASTE, which empty the buffer, delete a macro of
  that name too;
- a macro whose buffer is changed while it runs reads on from its
  current line, wherever the change left it (only M06's INSERT was
  seen).

Unconfirmed in subtask 4:

- the screen's keys are journaled one record a key, as read (VMS's
  records are 20 bytes, the last keys held back: unconfirmed by nature);
- a read Ctrl/C cancelled, or Ctrl/Y interrupted before CONTINUE, is an
  empty record;
- a journal that can't be made is `%EDT-F-OPENOUT, error opening ... as
  output` with RMS's reasons, and EDT ends with its status; a record that
  can't be written later is passed over in silence;
- a journal beside a default directory on the host is a host file of
  text lines.

Unconfirmed in subtask 5:

- a replayed EXIT is written, with an empty line, and not done, as R05's
  QUIT/SAVE;
- SUBSTITUTE's count isn't shown in a startup file or a macro either;
- at a screen replay's end EDT leaves the screen as EX does, then enters
  it again (R06's picture, not its bytes);
- `$STATUS` after a missing journal is the input's OPENIN, `%X1085109C`.

Unconfirmed in subtask 6:

- a character with no page, on the screen, is `No help available for
  that key` as in hardcopy change mode (Y06), and a typed digit or minus
  sign `That key is not definable`; RETURN with no diagram writes the
  message again;
- hardcopy change mode's HELP with a library that has no diagram writes
  the message in the diagram's place;
- a keypad key's two parts are laid out in hardcopy change mode with two
  empty lines between them, as on the screen (Z06 showed only GOLD A's
  one part);
- HELP's words with a comma in the first are `Sorry, no documentation
  on` them (DCL's HELP refuses them as LBR's INVKEY).

Unconfirmed in subtask 7:

- a verb DCL knows, followed by a semicolon (`SHOW;TIME`), is parsed as
  govax parsed it before: only IVVERB's segment stops at the semicolon;
- several lines that SET VERIFY writes while a macro runs on the screen
  each overwrite the command row, as M10's one line did;
- EXT's output in nokeypad mode leaves the window as it was until
  RETURN (M07), and so does a COMMAND's output in keypad mode.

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
- The author ran `edt171.script`: `vax/edt171.capture`, eleven failed
  waits (the README lists them). Read it and wrote "The first part": the
  search order (EDT opens the names EDTSYS and EDTINI; a missing EDTSYS
  file falls through, a missing EDTINI file ends the search, a missing
  `/COMMAND` file ends EDT), SHOW COMMAND's names, SET COMMAND as a
  transfer with no limit on a loop, SET VERIFY's echo, a blank line as
  RETURN, errors going on, INSERT and REPLACE, SET MODE CHANGE, QUIT,
  and the macros' rules (full names only, TYPE replaced, CLEAR, a
  buffer read as it runs, a self-calling macro ending EDT).
- Wrote `edt171d.script` (S05, M09, M10, C15, C16, M11; 169
  statements, parses): M06 and M07 again with MAIN current (INCLUDE
  =buffer makes the buffer current, so the macro had edited itself)
  and a RETURN after EXT's "Press return to continue"; `$STATUS`
  `%X00038090`'s message; blank lines in a startup file; M08 again with
  its `$STATUS`. It runs before `edt171b.script`.
- The author ran `edt171d.script`: `vax/edt171d.capture`, one failed
  wait that lost nothing. Read it and wrote "The fourth part": macros
  from MAIN, COMMAND, and EXT; a startup file's QUIT leaves success and
  no journal; blank lines as RETURN; a self-calling macro faults VMS's
  EDT (OPCDEC). The first part's `%X00038090` was DCL's IVVERB, from the
  script's own QUIT at DCL; corrected in "The first part", and
  `edt171b.script` gained C17 to ask `$STATUS` after a missing
  `/COMMAND` file again (550 statements, parses).
- The author ran `edt171b.script`: `vax/edt171b.capture`, three failed
  waits, all J01's (a DIRECTORY after Ctrl/Y runs EDT down, so
  CONTINUE had nothing to continue). Read it and wrote "The second
  part": the journal is VMS's text records of the lines read (the screen
  modes' keys raw, in 20-byte records), created empty at the start, in
  the default directory, a version per session, deleted only by its own
  EXIT or QUIT; `/RECOVER` runs the startup file, writes each record as
  it replays it, skips a last QUIT/SAVE, redraws the screen at the end
  of a keypad replay, and journals on into the same file.
- The author ran `edt171c.script`: `vax/edt171c.capture`, no failed
  waits. Read it and wrote "The third part": EDTHELP.HLB's 25 topics and
  their subtopics, HELP's unprompted layout, SET HELP to another
  library, HELP on the screen, and the keypad's HELP reading its
  diagram and pages from the library.
- Wrote Decisions 1 to 10 and rewrote subtasks 2 to 8. Subtask 1 done.
- The author's answers: Decision 5's depth limit and message stand (a
  macro that calls itself fails gracefully); Decision 6 stands (govax's
  journal flushed at each wait, and VMS journals accepted, the forms
  being the same). Phase 166's Decision 8 is refined accordingly.
- Subtask 2, the startup files.
  - `internal/edt/startup.go`: the search (Decision 1), `/COMMAND`'s
    file or EDTSYS (default `SYS$LIBRARY:.EDT`) then EDTINI (default
    `SYS$DISK:[].EDT`), a missing `/COMMAND` file's four lines and
    `StatusEditorAborted` (`%X008580A4`, beside `StatusInputMissing` in
    `internal/edt`, where EDT's VMS statuses are: `vmsdef` holds only
    what VMS's definition files gave, and VMS's have no EDT symbols). A
    startup file is a `lineSource` that `session.read` reads in place of
    the terminal, so a bare INSERT takes the rest of the file as its
    text; SET VERIFY writes each line read, and the file's end as an
    empty line. SET COMMAND in the file replaces the source (a transfer,
    stopped after 64: Decision 3 refined); SHOW COMMAND shows the
    source's name.
  - The session's start split (`files.go`): `openInput` before the
    startup file, `showStart` after it ("Input file does not exist" and
    the current line). A startup file's QUIT or EXIT writes its line end,
    then the start is shown, then the leaving sequence (C12). SET MODE
    CHANGE in the file starts the session with CHANGE (C11); CHANGE in
    the file says `Change mode can be entered only from a terminal`.
  - In a startup file INSERT, REPLACE, and DELETE show no current line
    (`showCurrent`; C10, C13, and the recovery replays of edt171b show
    the same), and an error with a caret shows the command first, after
    a blank, its words in capitals as the scanner read them (C09, C10:
    `REPLACE 2;LINE 2 replaced by INS.EDT`; `scanner.word` now makes
    them capitals in the line). `!` begins a comment (C07, C13).
  - `FileSystem.Command`, and dclcmd's `edtFiles.Command` over RMS,
    sharing INCLUDE's reading (`readLines`): RMS's name rules translate
    the logical names EDTSYS and EDTINI, and a process's SYS$LIBRARY.
  - Found and fixed: DCL's `CommandIO.WriteTerminal` made every LF a CR
    LF, so EDT's CR after a read and then an empty line (QUIT's, an empty
    SHOW) went out as CR CR LF, where VMS's driver sends CR LF: no
    capture of VMS's EDT has a CR alone before a line's end.
    `dclshell`'s `lineEnds` puts a CR before an LF only when a CR isn't
    the byte before it, across writes, as the driver does; the replay
    harness's terminal (`probeTerminal`) does the same. The oracles,
    which fold runs of CRs, didn't see it.
  - Tests: `TestStartupProbe` replays the capture's startup cases,
    session by session, through `Run` (the files from the scripts'
    CREATEs, the DCL commands between sessions done on them); C11's
    screen is checked for entering and leaving only (its bytes are
    Phase 169's, held by picture). `startup_test.go` has the search's
    order, the missing file, the transfer limit, and the forms the probe
    didn't try. multitest's `TestEDTStartupFiles` runs the search through
    DCL and RMS (logical names, a process's SYS$LIBRARY, `[.SUB]`,
    `$STATUS`), and `TestEDTStartupBytes` a driven terminal's bytes.
  - Subtask 2 done.
- Subtask 3, the macros (`internal/edt/macro.go`).
  - DEFINE MACRO takes a buffer name (MAIN and PASTE too: M04), makes
    the buffer if there is none, and makes the name a command. Line
    mode's dispatch looks a whole buffer name up among the macros before
    its command table, so a macro named TYPE is run by TYPE but not by T
    or TY (M03), and NEW3 is one word. CLEAR deletes the macro with its
    buffer.
  - A macro is a `lineSource` like a startup file, read through its
    buffer's current line (Decision 5 refined from M06). Sources now
    stack: a macro run from a startup file reads its buffer, then the
    file goes on; SHOW COMMAND names the startup file under the macros,
    SET COMMAND transfers it. INSERT, REPLACE, and DELETE show no current
    line in a macro (M01, M04), an error shows its command (M04) unless
    SET VERIFY wrote it already (M06, which settles one of subtask 2's
    unconfirmed rules), and the end is verified as an empty line (M06,
    M09).
  - The depth limit: 64 macros running one inside another, then
    `%EDT-E-MACRODEPTH, macros nested too deeply`; every macro running
    stops, and the rest of the line that ran them (`macroStop`).
  - Tests: `TestStartupProbe` now replays C13 whole, M01 to M06, and M09
    byte for byte (INCLUDE reads the scripts' MNH.MAC). `macro_test.go`
    has the depth limit and the forms the probe didn't reach.
    multitest's `TestEDTStartupBytes` turns verification off before its
    error, so that the echo it holds is still shown.
  - Subtask 3 done.
- Subtask 4, the journal (`internal/edt/journal.go`).
  - `Journaler`, an optional FileSystem interface, makes the journal
    (`CreateJournal(spec, input)`), a `Journal` it appends to, closes,
    or deletes. `Run` makes it after the input is read and before the
    startup file, and closes it as the session ends: deleted after EXIT
    or QUIT without /SAVE (`dropJournal`), and after the nokeypad QUIT,
    kept otherwise (three Ctrl/Z, a missing `/COMMAND` file, a lost
    session). `/NOJOURNAL` and `/READ_ONLY` make none.
  - What is written: `session.read`'s lines from the terminal (never a
    startup file's or a macro's), an empty record for a cancelled read;
    the insert state's Ctrl/Z as `^Z`; the screen's keys (`screenKey`,
    and the key reads of hardcopy change mode's DEFK and HELP) as their
    bytes, a record each.
  - `rms.EDTJournal` (`edtfile.go`): the file made by `OpenDCLFile` as
    VAR, CR, MRS=255 (`DCLAccess.MaxRecord`, new), shared for reading,
    each record put and flushed. `dclcmd`'s `CreateJournal` names it as
    J03 showed: the input's name with `.JOU`, in the default directory,
    `/JOURNAL=spec` taking what it leaves out from that; a host default
    directory gets a host file.
  - The earlier oracles: edt166's thirteen cases set aside for the
    journal now match VMS (its LETTER.JOU in DIRECTORY's listings and
    F$SEARCH's); Z01 and edt166c's C00 stay aside for reasons of their
    own (IDX.DAT's size; the VAX's spoiled B11's journal). edt168's
    sessions, ended by the nokeypad QUIT, leave none, as VMS's left none.
    `TestEDTKeysConsole`, whose console's default directory is the
    host's working directory, now runs in a temporary one, since its lost
    sessions leave journals.
  - Tests: `journal_test.go` (J05's records, the ends that keep or
    delete, the name asked for, a journal that can't be made, the
    screen's keys); multitest's `TestEDTJournal` (a session through RMS,
    the line hung up at the prompt, the journal's records and
    attributes, EXIT deleting its own version, `/JOURNAL=SAVE` with
    QUIT/SAVE, `/NOJOURNAL`).
  - Subtask 4 done.
- Subtask 5, `/RECOVER` (`internal/edt/recover.go`).
  - `Options.Recover`; dclcmd's NORECOVER refusal and its message
    (`vmserrors/codes_edt.go`) are gone, Phase 166's Decision 19 marked
    resolved. `Recoverer` (a `Journaler` with `OpenJournal(spec, input,
    write)`) reads the journal, its highest version, and opens it to
    append unless `/NOJOURNAL` or `/READ_ONLY`; a missing one is OPENIN
    with RMS's FNF, its name with ";" (R03). `rms.AppendEDTJournal`
    opens the version read with `/APPEND`'s access.
  - The replay (`replay`): line mode's reads take a record whole,
    written as read ("^Z" the insert state's end); the screen's take
    keys, the records one stream, an escape sequence cut between two
    joined. It runs after the startup file (R07), its lines through
    `commandLine`; an EXIT or QUIT record is written with an empty line
    and skipped (R05). `fromSource` now counts a replay (quiet current
    lines, no SUBSTITUTE count); CHANGE's refusal and an error's echo
    look at `s.src` alone, since a replay may enter the screen and has
    written its line. When the records run out on the screen
    (`endReplay`), EDT leaves the screen and enters it again, drawn
    whole, and reads the terminal; no start is shown after that.
  - Replayed records aren't journaled again; what is typed after is
    appended to the same file (R02).
  - Help: EDIT's `/COMMAND`, `/JOURNAL`, and `/RECOVER` say what they do
    now; USERS-GUIDE.md's sentence about NORECOVER replaced (its EDT
    sections are subtask 8's).
  - Tests: `recover_test.go` (R01's replay worked over the letter,
    QUIT/SAVE skipped, the journal appended and deleted by QUIT; no
    journal; `/NOJOURNAL` and `/READ_ONLY`; the startup file first; an
    empty journal; the keys' stream; R06's screen handing over to the
    terminal); multitest's `TestEDTRecover` (a session hung up, replayed,
    hung up again, replayed with both sessions' records, QUIT deleting
    it; OPENIN and its `$STATUS`; `/RECOVER/NOJOURNAL`);
    `TestEditChoosesEditor` now sees OPENIN for `/RECOVER` with no
    journal.
  - Subtask 5 done.
- Subtask 6, HELP.
  - EDTHELP.HLB: 25 topic files in `internal/bootdata/files/edthelp`,
    VMS's topic tree (edt171c's LIBRARY/LIST and H02 to H04) in govax's
    words from the EDT Reference Manual and govax's own code comments,
    written to `docs/planning/STYLE-GUIDE.md` (the author's reminder).
    Facts checked against the code changed several first drafts (CLEAR
    of the current buffer, a macro's errors, FILL's width, SET WORD's
    default, SET SEARCH BOUNDED kept but not used). `bootdata`'s
    `EDTHelpLibrary`, `sysvol`'s SysHlp entry and sources directory, and
    BUILDHELP.COM's line.
  - `help.Columns` exports the list's columns. `help.go`: HELP's words to
    a `;`, `help.Lookup` with the instructions, and EDT's layout
    (`helpText`), leading empty lines of a topic's text dropped;
    `HelpReader` on the FileSystem, `edtFiles.OpenHelp` falling back to
    the embedded copy for the standard library. SET HELP alone goes back
    to EDTHELP.HLB (H05), `helpStandard` tracking which library is EDT's.
  - `keypadhelp.go`: Phase 170's page tables moved into KEYPAD VT100's
    subtopics; `keypadHelpOf`, `diagramRows`, `boxRows`, and `page` read
    them; `helpNoDiagram` and `helpNote` are H07's message screens;
    `hardcopyHelp` and `hardcopyPage` replace hardcopy HELP's old
    message with Y06's and Z06's layout.
  - Tests: `help_test.go` (the layout over a small library, the missing
    library, the built-in library's topics and every key's page, the
    diagram's boxes against Phase 170's, H07's screens, H06's HELP from
    COMMAND); `change_test.go`'s hardcopy HELP; `keypadmode_test.go` over
    the library. The edt167 oracle's skips of SHOW HELP now say why (the
    VAX's SYS$COMMON), and Z01's HELP is compared; the edt168 oracle's
    and `probeSessionKnown`'s Y06 and Z06 reasons say the text is
    govax's.
  - Subtask 6 done.
- Subtask 7, the oracle.
  - `internal/multitest/edt171oracle_test.go`'s `TestEDT171Oracle` types
    the four scripts in the order they ran (edt171, edt171d, edt171b,
    edt171c), each key when the terminal reads, and holds each case to
    VMS's capture. Cases at DCL and line mode are held by their text, as
    `TestEDT167Oracle` holds edt167's. The screen's cases (C11, M07,
    M10, R06, H06, H07) are held by their pictures, as
    `TestEDT170Oracle` holds edt170's. R05 is compared as text: its
    pictures held DUMP's layout, which is skipped.
  - HELP's cases (H01 to H05, H08) are held by their layout
    (`edt171Layout`): a line that is a name (upper case, not indented,
    not a sentence), an empty line, a prompt, `Additional information
    available:`, or a `Sorry` is kept, and each run of other lines is
    one `<text>`. H06's pictures at "Press return to continue" keep
    their header, their last row, their name rows, and whether the help
    lines are in normal video (`edt171HelpScreen`). H05's HELP in DCL's
    HELPLIB is skipped, its topics each system's own. S04's
    LIBRARY/LIST is compared without its header, so the 25 modules'
    names are held to VMS's.
  - C14's 58,000 SELF lines are cut to three in VMS's capture and
    govax's (`edt171Cut`), the case's steps joined, since the run goes
    on through the keys typed during it.
  - The console's EXIT at command level 0 would end the session where
    the scripts type it after Ctrl/Y (J01, J03, C14, M08), so the
    oracle sets `vax.console.exit` false, as VMS's EXIT does nothing
    there.
  - Fixed, as the oracle found them:
    - **EXT's output on the screen** (M07): VMS writes line mode's output
      of more than a line over the window as it stood, and draws the
      window again only after RETURN; govax drew the macro's insert
      first. `screen.drawCommand` draws only the command and message
      rows before `showOutput`.
    - **SET VERIFY on the screen** (M10): VMS writes a macro's verified
      line on the command row with a CR, where the next drawing clears
      it, with no "Press return to continue"; govax kept it as output,
      so RETURN was taken by the pause and not inserted. `readSource`
      calls `screen.verifyLine` on the screen and writes no empty line
      at the macro's end there.
    - **HELP on the screen** (H06): VMS's HELP lines are in normal
      video, as TYPE's are (`ESC [m`), with the command alone in
      reverse; `helpCommand` writes `plainOutput` first on the screen.
    - **RENAME's relative output directory** (C06): `RENAME
      [.LIB]EDTSYS.EDT [.LIB]EDTSYS1.EDT` renamed into
      `[EDT171.LIB.LIB]` and failed (DNF). A relative directory in the
      output applies to the process default directory (Guide to OpenVMS
      File Applications, 6.3), not the old file's; `rms.renameTarget`
      now uses the default's directory then. `TestRenameRelativeOutput`.
    - **DIRECTORY's `/EXCLUDE` of an empty type** (J03): `NOTYPE.` left
      out NOTYPE.JOU; VMS's listed it. `rms.ParseNamePatternIn` keeps a
      type given as a period alone empty. `TestNamePattern`'s new cases.
    - **IVVERB's segment** (J01): `INSERT;A` at DCL was `\INSERT;A\`,
      VMS's `\INSERT\`; `dcl.CommandError` cuts the verb at a semicolon.
      `TestCommandErrorVerb`.
    - **EXIT's `$STATUS`** at command level 0 when it doesn't end govax
      (`vax.console.exit` false) was success; it keeps `$STATUS` now, as
      the DCL Dictionary has it (C14's `%X00000001`).
    - **Facility 133** is EDT: `F$MESSAGE(%X008580A4)` was
      `%NONAME-F-NOMSG`, VMS's `%EDT-F-NOMSG` (C17).
  - Expected differences (`edt171Theirs`, `edt171PicturesTheirs`): C11's
    prompt after Ctrl/Z without its CR (as edt170's); C14, M08, and M11,
    the loops govax ends itself (Decisions 3 and 5); X01's journals the
    VAX's lost sessions left; R06's cursor a row higher after the
    replay, govax's journal holding the last key, UP (Decision 6).
  - Subtask 7 done.
- Subtask 8, the documents.
  - USERS-GUIDE.md's EDT section: the command table's DEFINE KEY,
    DEFINE MACRO, and HELP rows (the last two had said "kept" and "not
    yet available"); the settings list's COMMAND and `[NO]VERIFY` (not a
    screen setting); and four new sections, "EDT startup files", "EDT
    macros", "EDT journal files and recovery", and "EDT help", written
    to `docs/planning/STYLE-GUIDE.md`. Their examples (an EDTINI.EDT
    that defines a macro, SET VERIFY, a session lost by Ctrl/Y and STOP
    and recovered, HELP SET WRAP) were run on govax at a driven console
    and copied from its output, the escape sequences left out.
  - `internal/edt/doc.go` describes `startup.go`, `macro.go`,
    `journal.go`, `recover.go`, `help.go`, and the oracle.
    VAX-VMS-INTERNALS.md describes nothing this phase moved. DEVIATIONS.md
    already had Phase 166's Decision 19 resolved (subtask 5) and the
    phase's unconfirmed rules (subtasks 2 to 7).
  - CLAUDE.md: Phase 171 done, Phase 172 next; `internal/edt`'s entry
    names the phase's files and `TestEDT171Oracle`. PLAN.md: 171 done.
  - Subtask 8 done, and the phase with it.
- The author's hands-on check of HELP from keypad mode's COMMAND, at a
  real terminal: GOLD 7, `HELP JOURNAL`, and ENTER scrolled the help up
  in normal video, `Press return to continue` in reverse video, and
  RETURN drew the screen again as it was before GOLD 7, as VMS's H06
  showed. RETURN at the `Command:` prompt goes into the command as `^M`,
  and the typed command is in reverse video, both as on VMS (edt170b's
  P01 and F01, edt171c's H06).
- The author's other hands-on checks at a real terminal, each as
  expected: a macro run from COMMAND under SET VERIFY (its line on the
  command row, cleared, no "Press return to continue"); a keypad session
  lost by Ctrl/Y and STOP and recovered with `/RECOVER`; and PF2 with
  `SET HELP SYS$HELP:HELPLIB`, `No help available for that key` on
  row 1.
