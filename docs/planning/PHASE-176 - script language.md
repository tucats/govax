# Phase 176 — the script language

**Status:** done 2026-12-13 (subtasks 1–12; the author's check went
well). Planned 2026-12-13, from the author's request below. Part A
(the survey), Part B (decisions), and Part C (subtasks) written
2026-12-13; the author confirmed Part B the same day, Decisions 7, 8,
and 9 as recommended (the progress log).
This doc plans a program of three phases: Phase 176, the language;
Phase 177, connections (how a script reaches a VMS and leaves it,
logging in and out with credentials held only in memory); and Phase
178, running probes (`govax probe`, files to and from VMS, runs one
after another, ttprobe.py retired). Phases 177 and 178 are outlined
here (Part D), each to get its own doc when it starts.
"Where things stand", after the progress log, is the follow-up list.

The author's request (2026-12-13): review what govax's terminal scripts
(Phase 165's `termscript`, in Go tests and through `govax --script` and
`govax script --command`) and the older Python driver,
`testdata/tt143/ttprobe.py`, are used for. Explore how to make the
toolset more robust and useful for future testing: conditionals and
other flow control, better error handling (including declaring how to
recover from a given error state in a logical block of a script), and
tools for shutting a test environment down cleanly. Today a script run
against simh ends by killing simh, where a clean VMS shutdown would make
sure everything has been written to the container disks. The aim is
*a standardized testing infrastructure for govax from now on*: one that
meets every present testing need and can grow to meet future ones.

The author added (2026-12-13): review the existing scripts of both kinds
to find where a more procedural language, as opposed to simple
declarative actions, would make scripts more concise, or easier to read
and change. And, for the form EDT's idioms take (Decision 5): the choice
is mine, *with the guidance that whatever is chosen should be clearly
documented so that someone other than me could build future scripts
effectively*. That guidance applies to the whole program: every
construct, and the built-in library, is documented for a person
writing their first script, not only for the next phase.

The author added (2026-12-13), on reaching VMS: in this development
environment VMS probes run on simh, which means booting VMS and shutting
it down for each run, since its VMS isn't licensed for more than one
login. A future developer may have a licensed VMS that allows logins,
or a real VAX to reach by telnet. The design should not hard-code
solutions that presume simh: *how you connect to VMS* and *how you
disconnect from VMS* should be configurable, or left to the person at
the start and end of a run. A developer should be able to configure
this once so that automated scripts can run one after another. A
mechanism where the script engine asks for a credential is acceptable,
with the promise that it is held only in memory (ideally encrypted),
only for as long as the engine runs, so that a script can log out and
log in again as SYSTEM, or as another account, as it needs. Decision 17
and Part D are written from this.

## Goal

A script can say what it means once and use it everywhere. A probe's
DCL step is one line, `DCL "TYPE D01.TXT"`, defined once in a library
that ships with govax, and not three lines repeated 869 times or written
by a Python generator. A script is made of named **cases**. When a case
fails, the script says what happens next: a recovery block gets the
session back to a known state, the run goes on with the next case, and a
person is handed the keyboard only when the recovery itself fails. A
later run can run only the cases that failed. **Procedures**, **includes**,
**`FOR`** over a list, and **`REPEAT`** are expanded when the script is
loaded, so the whole script is still checked before anything boots, and
`govax script --check --expand` shows exactly what will be typed. A wait
can say what to do if its text doesn't come (`WAIT … ELSE …`), or branch
on which of several texts came first (`WAIT FIRST`). A **`SYNC`**
statement means "the output of the keys just typed is complete" on any
terminal: `WAIT INPUT` on govax, and the prompt's text on a real VMS, however it is reached. A probe
script written for VMS can then run on govax unchanged, and the oracles
no longer need to rewrite it (`edt166Convert`).

A script never says how VMS is reached. Phase 177 adds **connections**:
a developer's own description, written once, of how to reach a VMS and
how to leave it. On the author's machine that means simh booted and VMS
shut down; elsewhere it might be `telnet` to a real VAX and a LOGOUT, or
it might be left to the person at both ends. A script says `LOGIN
SYSTEM` and `LOGOUT`. The engine asks for each account's password once,
at the start of a run, holds it encrypted in memory until it exits, and
never writes it anywhere. A `CLEANUP` block runs even after a failure or
Ctrl/C, and the connection's way of leaving runs last. Phase 178 then
adds `govax probe DIR …`, which runs whole probes one after another
through the configured connection: files sent to VMS and brought back
by whatever means the connection has, the script, and the
disconnection. With those, ttprobe.py is retired, and one tool drives
govax and any VMS.

## Part A — the survey (2026-12-13)

### A.1 What was read

- Phase 165's doc (the engine's design and its "Where things stand"),
  `internal/termscript` (about 3,600 lines, its statement table in
  `script.go`), `internal/vtscreen`, `cmd/govax/script.go` and
  `hostscript.go`, `internal/multitest/script.go`, and
  `internal/corevms/scriptterm.go`.
- Every phase doc that ran a probe through either driver since Phase
  143: the multiuser phases' probes, Phases 157 to 164, the EDT phases
  166 to 172, and Phases 174 and 175. Their progress logs record each
  run's failures and why they happened.
- VAX-VMS-INTERNALS.md's 12.4, "Asking VMS: probes and their drivers",
  which compares the two drivers, and PLAN.md's candidate "Terminal
  scripts as a probe driver" (from Phase 175).
- Every script in `testdata` (59 files), every generator that writes
  one (11 Python files, about 2,900 lines), and the Go oracles that read
  or rewrite scripts and captures (`internal/multitest`'s `edt16x`
  oracles and `edt172` tests, `internal/termscript/tt143_test.go`).

The counts below were made by three short Python scripts over
`testdata/**/*.script`, a statement being a line that isn't blank or a
comment.

### A.2 The two drivers today

| | ttprobe.py | termscript |
| --- | --- | --- |
| Scripts | 30 files, 8,688 statements | 29 files, 15,136 statements |
| Used by | the probes of Phases 143 and 150 to 164, 174, and 175 | the EDT probes (166 to 172), Phase 165's examples |
| How scripts are written | 11 of 30 by a Python generator (5,512 of the 8,688 statements) | all by hand |
| Statements | `CASE`, `SEND`, `WAIT`, `WAITOR`, `WAITRE`, `SENDF`, `SLEEP` | 32 statements (Phase 165's table, `INTERACT`, `SET SIZE`, `SET KEYNAMES`) |
| A failed wait | the run stops at that case; the person has the keyboard, puts things right, and Ctrl/\ goes on with the next case; `--start id` | `SET FAILURE STOP` ends the run; `SET FAILURE CONTINUE` notes it and goes on |
| At the end | passes keys through until simh ends | hangs simh up (SIGHUP, then SIGKILL after 5 seconds) |

Phases 174 and 175 went back to ttprobe.py although termscript existed,
each with a `genscript.py`. VAX-VMS-INTERNALS.md's 12.4 gives the
reasons: termscript has no way out of a failed wait but to stop or go
on regardless, no way to start at a case, and it ends by killing simh.

### A.3 Two-thirds of every script is five idioms

In both drivers, 64% of the statements fall inside one of five patterns
of two or three lines (counted without overlap):

| Idiom | Times | Lines | Where |
| --- | ---: | ---: | --- |
| `TYPE x` / `WAIT "<CR>*"`: an EDT line-mode command | 1,841 | 2 | EDT probes |
| `KEY …` (or `SEND`, `TYPE`) / `WAIT QUIET n` / `SCREEN`: a screen step | 1,321 | 3 | EDT probes |
| `TYPE x` / `WAIT "<NUL>$ "`: a DCL command | 621 | 2 | EDT probes |
| `SEND x` / `WAIT "$ "` | 1,455 | 2 | ttprobe |
| `SEND x` / `SEND "MK\r"` / `WAIT "ENDMARK" 60` | 869 | 3 | ttprobe, generated |

The waits are almost all prompts: `"<CR>*"` (1,892 waits), `"<CR>C*"`
(1,220, hardcopy change mode's prompt), `"<NUL>$ "` (693), `"$ "` (1,787
across both), `"ENDMARK"` (898), `"SYSMAN> "` (175). Folding each idiom
into one line would make the corpus about 35 to 40% shorter. The
greater gain is that the way a step is synchronized is written once. The
first run of `edt166.script` went out of step because `WAIT "*"` was met
by SHOW BUFFER's `*`, and the fix was to rewrite every wait in the
script to `<CR>*` (Phase 166's log). With the idiom defined once, the
fix is one line.

### A.4 What the generators do that the scripts can't

About 2,900 lines of Python exist only to write ttprobe scripts. What
they use:

- **Procedures with parameters and defaults**, in every generator:
  `do(cmd, secs=60)`, `status(cmd)`, `sm(cmd, nudge=False)`,
  `text_file(name, body)`, `fdl(name, blocks)`. `dq164/probelib.py` is a
  library of 15 of them that five generators import.
- **Loops over lists.** msg157's `three("TYPE {p}NOSUCH.TXT")` runs 34
  commands each against a missing file, directory, and device; rtl175
  loops over the libraries, ana163 over the qualifiers, exit175 over a
  table of cases.
- **Counted repetition.** dq164c nests `range(12)` around `range(10)`:
  120 lines of `SEND "WRITE F X\r"` and `SLEEP 1`. Across the corpus,
  440 statements are loops unrolled (a unit of one to six statements
  repeated four or more times); `edt168.script`, written by hand, has
  `TYPE "W"` / `WAIT "<CR>C*"` 26 times in a row.
- **Case templates with optional parts.** ana163's `damaged(n, title,
  confirm_no=8, repair_answers=...)` makes the cases `V{n}A`, `V{n}B`,
  and (when `confirm_no` is given) `V{n}C`.
- **An answer to a prompt that may come**, ttprobe's `WAITOR` (85 uses):
  msg157 types Ctrl/Z if `$ ` hasn't come in 15 seconds; dq164's
  `sm(..., nudge=True)` types Return if SYSMAN's prompt hasn't.
- **simh's own commands mid-run.** `probelib.simh("attach rq1 ...")`
  types Ctrl/E, the commands at `sim>`, and `continue`; such cases are
  marked `NEEDS ctrl-e` (17 of them).
- **A file typed line by line**, with checks: `io162/genscript.py` types
  `brk162.mar` into CREATE, refusing a line that holds `$ ` (a wait
  would meet its echo) or is over 78 columns (it would wrap).
- **Text blocks**: CREATE's lines and Ctrl/Z (`text_file`).

### A.5 Copying the language can't remove

- **Rerun scripts.** The runs of eight statements that appear in more
  than one file are almost all scripts written to run again what an
  earlier run lost: `edt170d` repeats part of `edt170c` (428 windows of
  eight), `dq164b` repeats `dq164` (256), and likewise `pwd153r2`,
  `edt166c`, `edt169c`. Each was written because a run went wrong
  partway (A.6). Running chosen cases, not procedures, removes them.
- **Go rewriting scripts.** `edt166Convert`
  (`multitest/edt166oracle_test.go`) turns each EDT probe script into a
  govax script: it drops the probe's waits, pacing, and INTERACT, and
  puts `WAIT INPUT` before every key. `edt166Recover` holds, in Go, the
  keys a script needs first to reach the state VMS was in. Both exist
  because a wait for VMS's prompt text and govax's deterministic `WAIT
  INPUT` are different statements. `TestTT143Script` likewise converts
  a ttprobe script.

### A.6 What went wrong in the runs

From the progress logs, each a case for Part B:

1. **One stop, a cascade.** `edt170c.script`: 184 failed waits, all from
   one key. K03 typed Ctrl/E at a prompt; Ctrl/E is simh's WRU
   character, simh stopped the VAX, the keys after went to `sim>`, a QUIT
   ended simh, and the Mac's terminal was left in EDT's keypad modes
   (Phase 170's log). `edt170d.script` ran the rest again.
2. **Out of step.** `edt166.script` went one prompt behind (A.3);
   `edt166b.script` went out of step at B10, where Ctrl/C didn't end the
   insert state, and spoiled B11 (Phase 166's log).
3. **The state wasn't what the cases assumed.** `edt168b.script`'s first
   try found no files: VMS had booted again, and nothing set the default
   directory (Phase 168's log).
4. **VMS crashed.** `run174`'s first run bug-checked VMS 7.1 at R07
   (`RUN/DETACHED/PRIORITY=32`, INVEXCEPTN); the waits after it timed
   out one by one until the person stopped it (Phase 174).
5. **A race.** tt143's D01 and D02 depend on whether VMS's prompt comes
   before or after the second Ctrl/O; the wait that suits one order
   fails the other, and the script ended up with `WAIT QUIET` (Phase 165's
   log). ttprobe's own lesson, a wait met by the echo of the command
   just typed, recurs in its README and in io162's generator.
6. **Script mistakes found only on the VAX.** `edt171`'s M06 and M07
   (the script's faults), `edt168`'s first `<LF>C*` (EDT ends a line LF
   then CR), each costing a run.
7. **Ending.** Every termscript run against simh ends with the hang-up;
   the docs tell the person to end with an INTERACT and shut down by
   hand (12.4).

### A.7 What the evidence doesn't ask for

- **Branching at run time is rare.** Every `if` in the generators is
  decided when the script is generated. At run time the only branches
  are WAITOR's 85 and the races of A.6, 5.
- **Variables are scarcely used.** WAITRE and SENDF, five times (an
  OPCOM request number); termscript's `<$1>`, a few. Where a probe
  needed to keep a value it kept it on the VMS side: ana163 saves the
  terminal's width in DCL's `W0` and sets it back with `'W0'`.
- **No arithmetic and no loop with a test.** Nothing counts, compares
  numbers, or loops until something happens.
- **Much of the EDT probes is their keys.** Each keypad case is a
  sequence of its own; a procedure shortens the frame around it, not
  the keys themselves.

So most of what a procedural language would add is **abstraction
applied as the script is loaded**: procedures, includes, `FOR` over a
list, `REPEAT`, and choices on a procedure's parameters. At run time
only a few things are needed: a wait with an alternative, a wait for
whichever text comes first, and a declared recovery.

### A.8 What govax has to build on

- termscript's `Parse` produces a flat list of `Statement`s, each with
  its line; `Script.Run` calls each one's method on the `Session`.
  Expansion when loading (Decision 2) keeps that shape: the expander
  produces the same flat list, each statement with where it came from.
- The notation already has `<$1>` to `<$9>` for WAIT MATCH's groups;
  `<$name>` extends it naturally.
- The Terminal interface already says whether a terminal can know that
  the session waits for input (`InputKnower`). `SYNC` (Decision 7)
  rests on it.
- multitest's `RunScript`, `Line.RunScript`, and `Drive`, and cmd/govax's
  `--script` and `script --command`, all call `Parse` and `Run`; a new
  `Load` (files and includes) sits beside `Parse` (source text).

## Part B — decisions

**1. Three phases.** Phase 176 is the language: blocks, cases,
procedures, includes, expansion, the run-time constructs, case
selection, `SYNC`, the lint, the built-in library, the documentation,
and a corpus of scripts as tests. Phase 177 is connections: how a script
reaches a VMS and leaves it, `LOGIN` and `LOGOUT` with credentials held
in memory, `CLEANUP` at every end (Part D). Phase 178 is running probes:
`govax probe`, files to and from VMS, runs one after another, and
ttprobe.py's retirement (Part D). Phase 176 is useful alone: the EDT
style of probe and every govax test gain from it before anything about
reaching VMS changes.

**2. Two times: loading and running.** A construct either shapes the
script before it runs or acts while it runs, and the documentation says
which for each.

- **When loading:** `INCLUDE`, `PROCEDURE` and its calls, `FOR`, `REPEAT`,
  `IF` on parameters and the target, and substituting parameters and
  `FOR` variables. These are expanded into the flat list of statements
  before anything boots, as Phase 165 checks a script whole before
  running it. A syntax error anywhere, in an included file or in a
  procedure's body at one of its calls, stops the run before the boot,
  with the chain of lines that led to it ("line 3 of DCL in dcl.inc,
  called from line 40").
- **When running:** cases and their outcomes, `WAIT … ELSE`, `WAIT
  FIRST`, `RECOVER`, `WATCH`, `SYNC`, and WAIT MATCH's captures.

Expansion when loading keeps the engine a loop over statements, the
run as repeatable as today, and lets `govax script --check --expand`
print the script as it will run: the plainest answer to "what does this
script type?" for a person new to it.

**3. Blocks.** A block opens with its keyword and closes with `END` and
the same keyword: `CASE … END CASE`, `PROCEDURE … END PROCEDURE`, `FOR …
END FOR`, `REPEAT … END REPEAT`, `IF … ELSE … END IF`, `WAIT FIRST … END
WAIT`, `SETUP … END SETUP`, `RECOVER … END RECOVER`. The keyword after
`END` is required: the closing line says what it closes, and a missing
`END` is reported at the block it belongs to, not at the end of the
file. Indentation is free and conventional (four spaces), as in a DCL
procedure.

**4. Procedures.** `PROCEDURE name parameter … [qualifier=default …]`
declares one; a call is the procedure's name used as a statement, with
its arguments, positional then qualifiers, as the built-in statements
take them:

```
PROCEDURE DCL command TIMEOUT=60
    TYPE "<$command>"
    SYNC "<NUL>$ " TIMEOUT <$TIMEOUT>
END PROCEDURE

DCL "SHOW DEFAULT"
DCL "ANALYZE/DISK_STRUCTURE DUA1:" TIMEOUT 120
```

- A name is letters, digits, `_`, and `$`, and may not be a statement's
  keyword (an error when loading). A call looks like a statement on
  purpose: the idioms read as what they do. `--check --procedures`
  lists every procedure a script can call, built-in library included,
  with its parameters and the first line of its comment.
- A last parameter written `name...` takes the rest of the line's
  words, for key names: `PROCEDURE EDT_KEYS keys...` called as
  `EDT_KEYS PF1 KP7`.
- Arguments are substituted as text where `<$name>` appears in the body.
  Within a string the value is quoted to fit (a quote in it doubled), so
  `DCL "WRITE SYS$OUTPUT ""X"""` types `WRITE SYS$OUTPUT "X"`. Outside a
  string the value stands as words.
- Procedures may call procedures; a call that leads back to itself is
  an error when loading (expansion must end).

**5. EDT's idioms, and the other idioms, are procedures in a built-in
library, not scoped settings.** The alternative was a setting such as
`SET PROMPT "<CR>*"`, after which every `TYPE` waits for that prompt.
It makes scripts shorter still, but a line's meaning then depends on a
setting that may be hundreds of lines above, and a reader looking at
`TYPE "QUIT"` can't tell what it waits for. A procedure's name says what
the step is (`EDT_LINE "QUIT"`), its definition is one lookup away and
in the library's reference, and the same mechanism serves every idiom
and every generator, so there is one thing to learn. The library ships
with govax (Decision 10). Its first procedures, from A.3 and A.4:

| Procedure | For | What it does |
| --- | --- | --- |
| `DCL command [TIMEOUT]` | a DCL command | TYPE, then SYNC on DCL's prompt |
| `DCL_STATUS command [TIMEOUT]` | a command whose status matters | DCL, then the status shown |
| `DCL_FILE name lines...` | CREATE from the terminal | CREATE, the lines, Ctrl/Z, SYNC |
| `EDT_LINE command` | an EDT line-mode command | TYPE, then SYNC on `<CR>*` |
| `EDT_CHANGE keys` | hardcopy change mode | TYPE, then SYNC on `<CR>C*` |
| `EDT_KEYS keys... [QUIET]` | a step on EDT's screen | KEY, WAIT QUIET (1 second), SCREEN |
| `UTILITY command prompt [TIMEOUT]` | a utility's prompt (SYSMAN, AUTHORIZE, DISKQ) | TYPE, then SYNC on the prompt given |

Subtask 7 settles each one against the scripts it replaces; each
procedure's definition has a comment saying what it is for, what it
waits for and why (for example, why `<NUL>$ ` and not `$ `), and an
example.

**6. Cases.** `CASE id "title" … END CASE` replaces `NOTE "CASE …"`.

- A case's outcome is **passed**, **failed** (a wait or check failed),
  **recovered** (it failed and the recovery brought the session back),
  or **skipped** (not selected). The capture marks the start of each
  case and its end with its outcome; `Result` lists the cases with
  their outcomes; SCRIPTEND counts them.
- **A failure inside a case** ends the case, by default, and the
  script's `RECOVER` block runs (Decision 8), then the next case. Within
  a case, `SET FAILURE CONTINUE` keeps the EDT probes' way: a failed wait
  is noted and the case goes on, since on VMS a wait that fails is often
  the finding itself. A failure outside a case follows `SET FAILURE`
  as today.
- **`SETUP … END SETUP`** runs once, before the first case that runs,
  whichever cases are selected. It is where a probe's state is made
  sure (A.6, 3): the terminal set, the directory set.
- **Selecting cases** on the command line: `--case R01,R07,P01-P03`,
  `--from H01`, and `--rerun FILE`, which reads an earlier capture and
  runs the cases that didn't pass. Statements outside cases run in
  every run, in order. multitest's API takes the same selection.
- The existing oracles split captures at `NOTE "CASE`; they accept both
  forms, so old VMS captures keep working.

**7. `SYNC`: a step's end, on any terminal.** `SYNC "text"
[TIMEOUT secs]` means "the output of the keys just typed is complete,
and the session is waiting at its prompt". On a terminal that knows
when the session waits for input (govax's), it is `WAIT INPUT` and the
text isn't looked for; on one that doesn't (any VMS reached through a
host program, Decision 17), it is `WAIT
"text"`. `SYNC QUIET secs` is the same with `WAIT QUIET` for the second
kind. The library's procedures synchronize with `SYNC`, so a script
written against VMS runs on govax unchanged and makes a repeatable
capture there, and `edt166Convert` is no longer needed for scripts in
the new style. The text isn't checked on govax because the capture is
the check: the oracle compares the bytes. *(Confirmed by the author
2026-12-13.)*

**8. Errors and recovery, when running.**

- **`WAIT "text" … ELSE statement`**: if the wait fails, the statement
  runs (a key, a procedure call) and the wait counts as met. This
  replaces WAITOR: `WAIT "$ " TIMEOUT 15 ELSE KEY CTRL/Z`.
- **`WAIT FIRST [TIMEOUT secs]`** with `WHEN "text"` arms, each with its
  statements, and an optional `WHEN TIMEOUT` arm: waits for whichever
  text comes first and runs that arm. This handles the race of A.6, 5:

  ```
  WAIT FIRST TIMEOUT 60
      WHEN "<NUL>$ "
      WHEN "Output off"
          SYNC "<NUL>$ "
  END WAIT
  ```
- **`RECOVER … END RECOVER`** declares how to get back to the state the
  cases expect after one fails: for DCL, a Ctrl/Y and a SYNC at the
  prompt; for EDT, a Ctrl/Z, a QUIT, and the prompt. A script has at
  most one; a procedure library offers common ones as procedures to
  call from it. If the recovery itself fails, or the script has none,
  the next step is the person's keyboard when there is a person (an
  `INTERACT`: put things right, Ctrl/\ goes on with the next case, as
  ttprobe did), and otherwise the script stops. *(Confirmed by the
  author 2026-12-13.)*
- **`WATCH "text" FAIL|STOP`** watches all output from that point for a
  text that means something has gone badly wrong (`"FATAL BUG CHECK"`, an
  unexpected `sim>`). FAIL fails the case at once (and so recovers);
  STOP ends the script (with the keyboard handed over first, if there
  is a person). It is checked as output arrives, so a crash isn't found
  only after a wait's timeout (A.6, 4).

**9. Variables, and how far flow control goes.** Names come from three
places only: a procedure's parameters, a `FOR`'s variable (both when
loading), and `WAIT MATCH "re" INTO name` (when running, the groups as
`<$name>`, `<$name.2>`, …; `<$1>` to `<$9>` stay). A name used but
never set is an error when loading. `IF` tests, when loading, a
parameter or a variable against a string (`IF "<$confirm>" NE ""`), or
the target, which is `GOVAX` or `VMS` and nothing finer (`IF TARGET
GOVAX`; a script can't ask how VMS was reached, Decision 17). `REPEAT n` and `FOR v IN
"a" "b" …` take literal counts and lists. There is no arithmetic, no
`WHILE`, and no `IF` at run time beyond `WAIT FIRST` and `ELSE`: A.7
found no need for them, and a test that needs them is a Go test using
the same engine (Phase 165's Decision 2 still holds). *(Confirmed by
the author 2026-12-13, who was undecided but agreed that the door stays
open: any of these is added when a real script needs it, not one
imagined. A script that has to work around the lack is the evidence;
note it in the phase doc that meets it.)*

**10. Includes and the built-in library.** `INCLUDE "name.inc"` reads a
file of procedures (and only procedures, so an include changes nothing
by being read). It is looked for in the including file's directory,
then in govax's built-in library, embedded in termscript: `dcl.inc`,
`edt.inc`, and `utility.inc` in Phase 176, `vms.inc` (LOGIN and
LOGOUT's dialogs) and the example connections in Phase 177. Its
files are listed by `govax script --check --library`, and each can be
copied out to read or adapt. The library follows the repository's
embedding rule (`embed_files.go`, `embed_zip.go`, an entry in
embedzip/gen's targets).

**11. Typing a file.** `TYPE FILE "path"` types each line of a host
file as `TYPE` types a line, the path from the script's directory. The
file is read when loading, and its lines checked: none may be longer
than the screen's width less two (it would wrap), as io162's generator
checked. The lint (Decision 13) warns about a line that holds the text
of the SYNC after it.

**12. The capture.** Each statement that runs is noted as today. A
statement from a procedure is noted with its call's line and its own:
`# 40.3 TYPE "SHOW DEFAULT"`, line 3 of the procedure called at line 40;
the call itself is noted `# 40 DCL "SHOW DEFAULT"`. `SET TRACE CALLS`
notes only the calls, for a shorter capture to read; the default
(`SET TRACE STATEMENTS`) keeps every key a capture holds today, which the
EDT oracles split on. A case's start and end are `#` lines with its id,
title, and outcome. The capture format is otherwise unchanged, and
`DecodeCapture` still gives back the exact bytes.

**13. The lint.** `govax script --check FILE` loads the script and
reports, with lines, besides syntax errors:

- a `WAIT` or `SYNC` whose text is in the keys typed just before it,
  which the echo can meet (A.6, 5; ttprobe's README);
- a line `TYPE` or `TYPE FILE` types that would wrap at the screen's
  size;
- a procedure defined and never called, a case id used twice;
- in Phase 177, a key the connection forbids (simh's Ctrl/E, in the
  connection the author uses), and a password-bearing name used where
  it could be shown (Part D, Phase 177's item 3).

`--expand` prints the expanded script, `--procedures` and `--library`
list what can be called. A warning doesn't stop a run; a syntax error
does.

**14. Scripts as tests.** `testdata/scripts/` holds scripts with their
expected captures (`NAME.script` and `NAME.capture`), each a regression
test run by multitest's `TestScriptCorpus`, one isolated subtest per
script, in shards as the compiler corpora are. Adding a test is adding
two files and no Go. An expected capture follows the repository's rule:
worked out or checked by hand, never copied from a run unchecked; its
README says how each was checked.

**15. The existing scripts stay as they are.** They are the record of
what VMS was asked, and their captures are what it answered. One
family, `testdata/edt172`, is rewritten in the new style as the worked
example, and the rewrite is checked by expanding it and comparing the
keys it types with the old script's, statement by statement: the same
keys in the same order, only the synchronization differing. Its oracle
then runs the new script without `edt166Convert`. Other probes move to
the new style only when a later phase touches them.

**16. Documentation, for the next script writer** (the author's
guidance). USERS-GUIDE.md's "Scripted sessions" grows into a chapter of
its own, "Terminal scripts", with:

- a tutorial: a first script, a first case, a first procedure, a probe
  script with SETUP and RECOVER, written so a person who has never seen
  a script can follow it;
- the language reference: every statement and block, marked "when
  loading" or "when running";
- the built-in library's reference: each procedure, its parameters,
  what it waits for and why, an example;
- "Writing a good script": the rules the runs of A.6 taught (wait for
  something only the output holds, put state in SETUP, give each case a
  RECOVER path, use the library's procedures instead of raw waits,
  check with `--check` before a run on the VAX);
- the capture's format and the oracles' use of it.

Moving the section to a chapter renumbers the chapters after it. Phase
165's subtask 11 avoided that; this program does it, with every link
updated, since the material has outgrown a section. termscript's doc.go
gains the expander, the run-time control flow, and how to add a
statement, a block, or a library procedure. VAX-VMS-INTERNALS.md's 12.4
is rewritten at the end of Phase 178, when there is one driver.

**17. A script doesn't know how VMS is reached** (the author's note,
2026-12-13). Nothing in the language presumes simh. A script talks to
"the session" and may say `LOGIN account` and `LOGOUT` (Phase 177); how
the session is opened and closed, what keys must never be typed at it,
and how files reach it belong to a *connection* that each developer
configures for their own machine (Part D). Phase 176 keeps the words
`LOGIN`, `LOGOUT`, `CONNECTION`, `CONNECT`, `DISCONNECT`, and `CLEANUP`
out of the procedure namespace for that, and its built-in library holds
nothing specific to simh. A probe that needs something only some
connections have, such as two logins at once, says so (`REQUIRES LOGINS
2`, Phase 177), and a run through a connection that lacks it is refused
before it starts, not failed partway.

## Part C — Phase 176's subtasks

1. **The survey and plan** (this doc; done 2026-12-13).
2. **Blocks and the expander** (`termscript/expand.go`; done 2026-12-13). The parser
   reads blocks (Decision 3); the expander turns `INCLUDE`, `PROCEDURE`
   and calls, `FOR`, `REPEAT`, and `IF` into the flat list, each
   statement carrying its chain of lines (Decision 2), with
   substitution and quoting (Decision 4). `Load(path, options)` beside
   `Parse(name, src)`, an include resolver the tests can give, and the
   errors with their chains. Tests: expansion worked by hand for each
   construct, nesting, recursion refused, every error with its chain.
3. **Cases and selection** (`termscript/cases.go`; done 2026-12-13). `CASE`, `SETUP`, outcomes, `Result`'s cases,
   SCRIPTEND's counts, the capture's lines for a case (Decision 12),
   `--case`, `--from`, `--rerun` (reading a capture's outcomes), and
   multitest's selection. The EDT oracles' splitting taught both forms.
   Tests on the fake Terminal.
4. **Run-time control flow** (`termscript/flow.go`; done 2026-12-13). `WAIT … ELSE`, `WAIT FIRST` and its arms,
   `RECOVER` and the default order after it, `WATCH`, `WAIT MATCH …
   INTO`. The engine gains jumps within the flat list. Tests on the fake
   Terminal, including a recovery that fails, a watch met mid-wait, and
   a race played both ways.
5. **`SYNC` and `TYPE FILE`** (Decisions 7 and 11; `termscript/typefile.go`; done 2026-12-13), on govax's
   ScriptTerminal and HostTerminal both. A multitest test runs one script
   at govax and checks its capture is the same over repeated runs; a
   HostTerminal test runs it against a small host program.
6. **The command line and the lint** (`termscript/lint.go`, `cmd/govax/scriptcheck.go`; done 2026-12-13; `--library` moved to subtask 7). `govax script --check` with
   `--expand`, `--procedures`, and `--library`; the warnings of Decision
   13; the selection options on `--script` and `script --command`; the
   new reasons for SCRIPTSYNTAX and the case counts in SCRIPTEND (the
   style guide's "Message texts"). Tests in cmd/govax.
7. **The built-in library** (Decision 10; `termscript/library.go`, `library/*.inc`; done 2026-12-13): `dcl.inc`, `edt.inc`,
   `utility.inc`, embedded, each procedure commented as Decision 5
   says. Each procedure is checked against the scripts whose idiom it
   replaces (A.3, A.4); in particular, whether `<NUL>$ ` is as good as
   MK and ENDMARK for a DCL step whose output holds `$ ` lines on VMS,
   from the existing VMS captures (unconfirmed until a probe in Phase
   177 if the captures don't settle it).
8. **Scripts as tests** (Decision 14; `multitest/scriptcorpus_test.go`; done 2026-12-13): `testdata/scripts/`,
   `TestScriptCorpus`, and the first scripts: one per construct, each
   with a capture checked by hand.
9. **The worked example** (Decision 15; `testdata/edt172/milestone.script`, `probe.script`, `formfeed.script`; done 2026-12-13): `testdata/edt172` in the new
   style, the comparison of keys with the old scripts, its oracle
   without `edt166Convert`.
10. **Documentation** (Decision 16; USERS-GUIDE.md's chapter 14, `testdata/script176`; done 2026-12-13): USERS-GUIDE.md's chapter, doc.go,
    CLAUDE.md's map, PLAN.md's summary.
11. **The author's hands-on check** (done 2026-12-13). A checklist: write a short script
    from the tutorial alone, with a case that fails and a RECOVER;
    `--check` it; run it with `--case` and `--rerun`; read the capture
    and `--expand`'s output. The tutorial's gaps found there are fixed
    in the subtask.
12. **The close-out** (done 2026-12-13).

## Part D — Phases 177 and 178, outlined

Each phase's own doc will survey and plan in full. The outlines follow
Decision 17: the language and the probes are the same everywhere, and
what differs between one developer's VMS and another's is in a
connection.

### Phase 177 — connections

1. **A connection** is a file in the script language: a `CONNECTION
   name … END CONNECTION` block that says how to reach one VMS. It
   holds:
   - **the transport**: govax itself, or a host program on a
     pseudo-terminal (`COMMAND "vax /path/vax.ini"`, `COMMAND "telnet
     vax.example.com"`, a serial line through `cu`). Phase 165's
     HostTerminal already carries any of these; a telnet client inside
     govax is a candidate, not planned;
   - **`CONNECT … END CONNECT`**: the statements from the transport's
     start to a `Username:` prompt (for simh, at `sim>`, boot, and wait
     for the login prompt; for telnet, wait for it);
   - **`DISCONNECT … END DISCONNECT`**: the statements that leave VMS
     cleanly, from wherever the session stands (for the author's simh:
     DISMOUNT what the run mounted, VMS's SHUTDOWN.COM with its
     questions answered, its completion waited for, Ctrl/E, `EXIT` at
     `sim>`, simh's end waited for; for a real VAX by telnet: LOGOUT and
     the transport's end). Only after DISCONNECT fails, or times out,
     is the transport hung up;
   - **what it permits and forbids**: keys never to be typed (simh's WRU
     character, Ctrl/E, which only the connection's own statements may
     type), how many logins at once (`LOGINS 1` on an unlicensed VMS),
     and the file exchanges it has (Phase 178);
   - **its accounts**: the account names a run may log in as (`ACCOUNT
     SYSTEM`, `ACCOUNT TESTER`), never their passwords.

   A connection that leaves either end to the person is a connection
   too: `CONNECT` or `DISCONNECT` holding an `INTERACT` ("connect as you
   like, then press Ctrl/\ at `Username:`"). The built-in `manual`
   connection is both, and is what a run uses when nothing is
   configured.
2. **Configured once, by each developer.** A developer's connections
   are their own files, outside the repository (they name host paths,
   hosts, and accounts), in a directory beside the profile's other host
   files (`connections` in the profile's root, Phase 173). A
   configuration key names the default connection, and `--connection
   NAME` chooses another for one run; both keys go in `configKeys` and
   `HELP CONFIGURATION KEYS`. The built-in library has commented
   examples to copy: `simh` (the author's way, every step explained),
   `telnet`, and `manual`.
3. **Credentials, held only in memory.** Before a run starts, the
   engine reads which accounts the run's scripts log in to (`LOGIN`
   statements, after expansion) and asks the person, once each, for
   their passwords, with echo off. So a run of several scripts, or of
   several probes (Phase 178), asks everything at its start and then
   runs unattended. Each password is:
   - held encrypted in memory, under a key made at random when govax
     starts (AES-GCM from Go's `crypto/rand`), decrypted only while it
     is typed, and the plain bytes cleared after (as far as Go allows:
     the doc says plainly that a garbage-collected language can't promise
     no copy is ever left);
   - never written: not to the capture (which notes the statement and
     its account, and holds only VMS's output, in which a password isn't
     echoed), not to `--expand`'s output, the operator's view, a failure
     message, or a WAIT MATCH capture. The lint refuses a script that
     could show it (a password used in SAY, NOTE, or a string);
   - forgotten when govax exits. Nothing is kept between runs: no file,
     no environment variable. A store in the operating system's keychain,
     for runs with no one present, is a candidate, not planned.

   On govax as the target, the accounts' passwords are the test
   system's, given by the test's options; nothing is asked.
4. **`LOGIN account` and `LOGOUT`** are statements, so a script can log
   out and in again as SYSTEM or as another account as it needs. Their
   dialogs (a Return to wake the line, `Username:`, `Password:`, the
   prompt; LOGOUT's message) are procedures in the built-in `vms.inc`,
   which a connection may replace where its VMS differs (a console that
   needs a Return before `Username:`, a site's login banner). A script
   that logs in while the connection permits one login at a time logs
   out first.
5. **`REQUIRES`.** A script says what it needs that only some
   connections have (`REQUIRES LOGINS 2`, `REQUIRES EXCHANGE CONTAINER`),
   and a run through a connection without it is refused before it
   starts, with a message naming the need. A licensed VMS can then run
   the multiuser probes that the author's simh can't.
6. **`CLEANUP … END CLEANUP`** in a script runs at every end: a normal
   end, a failure that stops the script, `WATCH … STOP`, Ctrl/C,
   SIGTERM, and SIGHUP. Then the connection's DISCONNECT runs. The host
   terminal is reset at the very end (keypad and cursor modes, the
   scrolling region) whatever the session left (A.6, 1).
7. **The survey's probe.** The author's `simh` connection rests on
   VMS 7.1's SHUTDOWN.COM dialog, how simh ends at `sim>` EXIT, and what
   it does on SIGHUP. The phase doc settles these from the manuals and
   a short probe, run through the `manual` connection.
8. **Several terminals in one script** (`TERMINAL name`, a second
   session through the same connection, for multiuser probes on a
   connection with `LOGINS` above 1, and for govax's multiuser tests
   from the command line) is planned in the phase doc if it fits, and
   otherwise stays a candidate.

### Phase 178 — running probes

1. **`govax probe DIR …`** runs each probe in turn through the
   configured connection: connect, send the probe's files, log in, run
   its script, bring its files back, log out, disconnect. A probe's
   manifest in its directory (a small file, its form to be chosen) names
   its files, its script, and what to bring back. It names no host, no
   simulator, and no account's password. One prompt for passwords at
   the start serves every probe in the run (Phase 177's item 3).
   `--keep-connected` runs several probes in one connection where the
   connection allows it (a licensed VMS doesn't need booting each
   time); the author's simh connection boots and shuts down for each.
2. **File exchanges**, a connection's choice, behind one interface:
   - **container**: govax builds a container volume with the files, and
     the connection's own statements attach it (simh's `attach`,
     through `sim>`), mount it, and afterwards detach it, for govax to
     copy the results out. This is today's way, automated;
   - **typed**: each text file typed into VMS through the terminal (CREATE
     and its lines, Ctrl/Z) and each result brought back by TYPE from
     the capture. It works over any terminal, a real VAX by telnet
     included, but only for text; binaries (an image, a map) need
     another way, so a probe that brings back binaries says `REQUIRES
     EXCHANGE CONTAINER` until there is one;
   - **FTP or Kermit** to a networked VAX: candidates, not planned.
3. **ttprobe's records.** A reader for ttprobe's `.raw` logs that gives
   them as cases, so the oracles that read them (`TestRUN174Oracle`,
   `TestRTL175Oracle`, ...) move to one form; and a converter from a
   ttprobe script to the new style, as `TestTT143Script` converted
   tt143.
4. **The milestone.** A ttprobe probe (rtl175 or exit175, each about 200
   statements) rewritten in the new style and run by `govax probe`
   through the author's simh connection, booted, run, shut down
   cleanly, and its files brought back with no step by hand but the
   password prompt; its oracle replaying the same script on govax; and
   the same probe run through the `manual` connection, to show the
   connection is the only difference. msg157's table of cases rewritten
   with `FOR` as the data-driven example. ttprobe.py is then retired:
   kept for the records it made, used for no new probe.
5. **Documentation and close-out**: VAX-VMS-INTERNALS.md's 12.4
   rewritten for one driver and connections; the user's guide's chapter
   on probes, connections, and credentials, with how to write a
   connection for one's own VMS; the author's check through their simh
   connection.

## Progress log

### 2026-12-13

- Planned from the author's request. The survey (Part A) counted every
  script in `testdata` and read every generator, the oracles that
  rewrite scripts, and the probe runs' logs since Phase 143. Its finding:
  most of what a procedural language would add is abstraction applied
  when the script is loaded (procedures, includes, `FOR`, `REPEAT`), plus
  a little at run time (a wait's alternative, the first of several
  texts, a declared recovery), not general flow control.
- Decision 5 (EDT's idioms as library procedures rather than scoped
  settings) is mine, as the author asked, under the author's guidance
  that it be documented for the next person to write scripts; that
  guidance is Decision 16.
- The author's note on reaching VMS (the request's last paragraph):
  nothing is to presume simh; connecting and disconnecting are
  configured by each developer or left to the person; runs one after
  another once configured; a credential asked for and held only in
  memory, encrypted, so a script can log out and in again. Written as
  Decision 17 and a new Part D. The program became three phases: 177,
  connections (a connection's transport, CONNECT and DISCONNECT, what it
  permits and forbids, its accounts; credentials; LOGIN and LOGOUT;
  REQUIRES; CLEANUP), and 178, running probes (`govax probe`, file
  exchanges, ttprobe's records, the milestone). Decisions 1, 7, 9, 10,
  and 13 lost their mentions of simh. Part D's old item 5 (the password
  only at an INTERACT) is settled by the note: asked at the start of a
  run, held encrypted in memory until govax exits (Phase 177's item 3).
  Its old item 4 (a full VMS shutdown at every simh run's end) became a
  property of the author's `simh` connection, not of the tool.
- The author confirmed Decisions 7, 8, and 9 as recommended, after a
  restatement of each with its premise: SYNC on govax is `WAIT INPUT`
  alone, its text not looked for; after a failed case the script's
  RECOVER runs first, then the keyboard if there is a person, otherwise
  the script stops; flow control stays as Decision 9 limits it, more to
  be added only on a real need. Part B is settled; Phase 176's
  implementation can start with subtask 2.

- **Subtask 2, blocks and the expander** (`termscript/expand.go`,
  `include.go`).
  - `ParseWith(name, src, LoadOptions)` loads a script; `Parse` is
    `ParseWith` with the default options. `LoadOptions` has the
    `Includer` (by default `HostIncluder`, a file found from the
    including file's directory) and the `Target` IF TARGET tests. The
    plan's `Load(path, options)` became this: the main script's own file
    is still read by its callers (cmd/govax, multitest), and only
    includes are read here. `HostIncluder` is listed in corevms's
    `hostAccessReasons` (files the person running govax names, read
    before anything boots).
  - Two passes, as Decision 2 says: `collect` reads the script and its
    includes, checks every block's END (`checkBlocks`), and records the
    procedures; `expandLines` carries out FOR, REPEAT, IF, and calls,
    and gives every other line to `parseLine`. A call is noted as a
    statement of its own (`callDef`), then its body's statements.
    Statements keep `Line` (the main script's line, the outermost call's
    for a procedure's statement) and gain `Label` (Decision 12: `40`,
    `40.3`, `40.3.2`). The capture's statement lines and failures use the
    label; `Failure` gains `Label`, set only where it differs from the
    line, so the existing tests' Failures are unchanged.
  - Choices the decisions left open:
    1. A procedure may be called before the file defines it (pass 1
       collects every procedure first).
    2. A file is read once however often it is included; a second
       INCLUDE of it does nothing, so libraries may include each other.
    3. An included file holds only PROCEDURE blocks and INCLUDEs; INCLUDE
       and PROCEDURE stand outside every block.
    4. A label's second number counts from the PROCEDURE line, so the
       first line of the body is `.1`, whatever file or line the
       procedure is at.
    5. A procedure is called by its name alone (no CALL); CALL is
       reserved. A name is letters, digits, `_`, and `$`, not starting
       with a digit; parameters, qualifiers, and variables are
       case-blind. A qualifier's default is a word or a string
       (`PROMPT="<CR>*"`): the PROCEDURE line has its own splitter
       (`headerWords`), since the statement lexer refuses a quote inside
       a word. A qualifier is recognized at a call only after the
       positional parameters are filled.
    6. FOR's values are strings or words, at least one; its variable may
       not take a name already in use (a parameter, an outer FOR's), to
       keep a reader from guessing which is meant.
    7. IF compares exactly (case counts) with EQ or NE. IF TARGET with no
       target given is an error when loading. `govax --script` and
       multitest give GOVAX; `govax script --command` gives VMS for now,
       until Phase 177's connections say how VMS is reached.
    8. A `<$name>` that isn't a parameter or a FOR variable in scope is an
       error when loading; `<$1>` to `<$9>` stay for the run. (Subtask 4's
       `WAIT MATCH … INTO` adds names set when running.) A value is put in
       once and not read again for names.
    9. A script may expand to at most 200,000 statements.
    10. A procedure's body is checked for its blocks when loading, but its
        statements only at a call (they depend on the arguments). A
        procedure never called is therefore not checked statement by
        statement; subtask 6's lint warns of it.
    11. `reservedWords` keeps CASE, SETUP, RECOVER, CLEANUP, WATCH, SYNC,
        LOGIN, LOGOUT, CONNECTION, CONNECT, DISCONNECT, REQUIRES, TARGET,
        and CALL from naming a procedure (Decision 17).
    SET TRACE CALLS (Decision 12) waits for subtask 3, with the capture's
    other changes.
  - Tests (`expand_test.go`, 10 functions): a plain script unchanged;
    a procedure with a positional parameter and a qualifier, given and
    defaulted, and a string argument holding quotes; a rest... parameter
    of key names; procedures from an include, called before they are
    defined, one calling another, a self-include; FOR, REPEAT, and IF on
    the target and on values; ana163's optional part and nested FORs in
    a procedure; WAIT MATCH's groups left alone; 38 errors, each with
    its file, line, and reason (with the included-from and called-from
    context) worked out by hand; HostIncluder on files in a temporary
    directory; and a run on the fake Terminal, its capture noting each
    call and its body by label and a failure as line 7.2. The expected
    listings and messages were worked out before the first run. One
    expected capture was wrong (the opening prompt is taken by the first
    statement, so it comes before `# 1`, as TestRunDialog shows) and was
    corrected. Two deliberate breaks (no quote doubling in a string; the
    labels counted one off) each failed the tests expected. The package
    passes under the race detector; the whole suite passes (110
    packages), the EDT oracles and milestone among them.

- **Subtask 3, cases and selection** (`termscript/cases.go`).
  - `CASE id ["title"] … END CASE` and `SETUP … END SETUP` are blocks the
    expander keeps: each is a statement for its first line and one for
    its END, sharing a `span`, in the flat list Run takes. Run's loop is
    now `runner` (cases.go): it passes over SETUP where it stands and
    runs it before the first case that runs, notes a case not selected
    as skipped, and decides what follows a failure in a case.
  - `Script.Select(Selection)` chooses the cases: `Cases` ("R01,R07,
    P01-P03"), `From`, and `Passed` (the cases an earlier run passed,
    which `PassedCases` reads from its capture: `--rerun`). multitest's
    `RunScriptWith`, on System and Line, takes a Selection. `Result.Cases`
    lists every case with its outcome; the capture ends with
    `CaseCounts`' line after the usual end.
  - `SET TRACE CALLS` and `SET TRACE STATEMENTS` (Decision 12, left from
    subtask 2).
  - The EDT oracles' splitting (`edt166Split`, `edt169Shots`) reads a
    case's start in both forms through `caseStart`, and their statement
    patterns take a label with dots (`40.3`), for subtask 9's rewrite.
  - Choices the decisions left open:
    1. A case's id is letters, digits, `_`, and `$`, any of them first
       (`V3A`, `01`); `-` and `,` are kept for selecting. It is
       case-blind and written in capitals in the capture. The title is
       optional.
    2. A case id used twice is an error when loading, not a lint warning
       as Decision 13 listed it: `--case` and `--rerun` name cases by id,
       so two cases of one id would make either ambiguous.
    3. A CASE may come from a procedure, FOR, REPEAT, or IF, so one
       procedure makes a family of cases (A.4's templates: `CASE
       V<$n>A`). A case can't hold another, nor stand in SETUP, checked
       in the text (checkBlocks) and again as calls are expanded.
    4. SETUP is at most one, in the main script outside every block, and
       before the first CASE, so a reader meets it first. Its statements
       may call procedures that make no case. It runs just before the
       first case that runs (after any skipped cases' lines), once, and
       not at all when no case runs. A failure in it is a failure outside
       a case: under SET FAILURE STOP the script ends.
    5. Besides Decision 6's four outcomes, a case the run never reached
       (the script stopped, or EXIT ended it, first) is **not run**.
       `--rerun` runs it, since it didn't pass.
    6. A failure in a case under SET FAILURE STOP ends the case; its END
       is noted with the outcome, then the keyboard is handed to the
       operator (an INTERACT's, Ctrl/\ handing it back), and with no one
       at a keyboard the script stops: Decision 8's order without
       RECOVER, which subtask 4 puts first. Under SET FAILURE CONTINUE
       the case goes on to its end, failed, with no hand-over. EXIT in a
       case ends it with its outcome so far; the operator's stop fails
       it. SET FAILURE stays one setting for the whole script, as before.
    7. A Selection's parts each narrow it (a case runs when it meets them
       all). A range runs in the script's order; an id that isn't in the
       script, a range that runs backwards, or an empty item is an error,
       and the last selection stands. A passed id the script doesn't have
       is ignored.
    8. The capture's lines: `# 12 CASE R01 "title"`, `# 20 END CASE R01
       passed` (the END line's label, whatever line ended the case), `#
       12 CASE R01 "title" skipped`, and for a hand-over `# case R01
       failed: the keyboard is handed to the operator` or `# case R01
       failed with no operator at a keyboard to put things right, so the
       script stops`. The counts (`# 5 cases: 3 passed, 1 failed, 1
       skipped`, only the outcomes some case had) follow the end line,
       and only in a script with cases, so every existing capture is
       unchanged.
    9. Under SET TRACE CALLS a statement from a procedure (its label has
       a dot) isn't noted; a call inside a procedure is one of its
       statements, so it isn't either. Its failures and the cases' lines
       are noted as ever.
    10. A NOTE that isn't `NOTE "CASE …"` no longer starts a case in the
        EDT oracles' splitting (before, any NOTE did). None of the EDT
        probes' scripts has another kind.
    11. The command line's options (`--case`, `--from`, `--rerun`) and
        SCRIPTEND's counts are left to subtask 6, whose text lists the
        selection options with the rest of the command line; this
        subtask gives them `Select`, `PassedCases`, and `CaseCounts`.
  - Tests (`cases_test.go`, 12 functions, on the fake Terminal and an
    echoing fake DCL): the listing of SETUP, a case, and two cases a
    procedure in a FOR makes, and `Cases`; 14 errors with their files,
    lines, and reasons; a whole run's capture; a selected case (SETUP
    after the skipped case's line) and none selected (no SETUP); a
    failure with no operator (the script stops, the next case not run)
    and with one at a keyboard (the hand-over, then the next case); SET
    FAILURE CONTINUE in a case; a failure in SETUP; EXIT and the
    operator's stop in a case; SET TRACE CALLS; Select's parts and
    errors; `PassedCases` and a rerun that runs only the failed case;
    and `CaseCounts`. multitest's `TestRunScriptCases` runs a chosen case
    at the console, SETUP's symbol found by it and the other case's
    command never typed. Every expected listing and capture was worked
    out before the first run; two were wrong (each lacked the last
    case's END CASE line, which the engine writes for every case that
    runs) and were corrected. Deliberate breaks (selection ignored;
    SETUP run where it stands; in multitest, the other case chosen) each
    failed the tests expected. The EDT oracles and the milestone pass.

- **Subtask 4, run-time control flow** (`termscript/flow.go`).
  - A wait with `ELSE` is one statement, noted with its whole line, and
    the ELSE's statements follow it in the flat list (its `orElse` span),
    so `--expand` will show them. When the wait isn't met, the capture
    says `# not met at line 12: "$ " not seen within 15 seconds, so its
    ELSE runs`, no failure is recorded, and the ELSE's statements run.
  - `WAIT FIRST … END WAIT` is a statement with its arms (a `choice`),
    each `WHEN` a statement followed by its arm's, and END WAIT. The
    chosen arm's WHEN is noted, then its statements; END WAIT isn't
    noted. `Session.WaitFirst` is the Go form.
  - `RECOVER … END RECOVER` stands like SETUP and runs, when a failure
    ends a case, before the case's END is noted: `# 1 RECOVER` … `# 4
    END RECOVER`, `# 8 END CASE B01 recovered`. If it fails, `# 8 END
    CASE B01 failed` and the keyboard, as before, with "case B01 failed,
    and so did the recovery" in the hand-over's lines.
  - `WATCH "text" FAIL|STOP` (`Session.Watch`): the output is looked at
    in every wait's loop, in SLEEP (which now takes the output while a
    watch holds), and after each statement. A text seen is a failure of
    the WATCH statement, `# FAILED at line 3: the watched text "FATAL BUG
    CHECK" was seen`, noted where the text ended.
  - `WAIT MATCH "re" INTO name`: the run's values (`values` in
    notation.go) and the expander's `runVars`.
  - The runner is now one loop, `run(lo, hi, mode)`, in flow.go; cases.go
    keeps `runCase`, `runSetup`, and `afterFailure`. A mode (top, case,
    recovery) says what a failure ends.
  - Choices the decisions left open:
    1. ELSE is taken by every WAIT (`WAIT`, `MATCH`, `SCREEN`, `INPUT`,
       `QUIET`, `END`; SYNC in subtask 5), not by EXPECT, which doesn't
       wait. Its statement is one statement or a procedure's call, not a
       block; it may be another wait with its own ELSE. A word ELSE
       outside a string, on any line not starting with it, is taken as
       the ELSE, so any other statement with one is an error.
    2. A wait isn't met at its timeout or when the session ends first;
       either runs the ELSE (or WHEN TIMEOUT). A failure that isn't the
       wait's own (a bad `<$n>`, the operator's stop, a watch) is a
       failure as ever, and the ELSE doesn't run. A failure in the
       ELSE's statements is a failure.
    3. WAIT FIRST's text is the one that *begins* first in the output
       after the mark; of two that begin together, the arm written
       first. The mark moves past it, as WAIT's does. An arm is `WHEN
       "text"` only (no `WHEN MATCH`; added when a script needs it).
       At least one text arm, at most one `WHEN TIMEOUT` (anywhere), no
       text twice, no empty text; the block starts with a WHEN; WHEN
       stands only directly in a WAIT FIRST. With no WHEN TIMEOUT a
       timeout is a failure; under SET FAILURE CONTINUE no arm runs and
       the script goes on after END WAIT. A CASE can't be in a WAIT
       FIRST (in the text or by a call). `WHEN` is reserved.
    4. RECOVER is at most one, in the main script outside every block,
       before the first CASE (as SETUP), and holds no CASE. It runs only
       after a failure that ended a case (SET FAILURE STOP, or a watch's
       FAIL); a case under SET FAILURE CONTINUE goes on to its end and
       isn't recovered, and a failure outside a case follows SET FAILURE.
       Any failure in it ends it, whatever SET FAILURE says. The failure
       that ended the case still counts among the script's failures; a
       recovered case didn't pass, so `--rerun` runs it.
    5. A watch's text seen is a failure of the WATCH statement (its line
       and label), not of the statement in progress, so the capture is
       the same whether the text comes during one statement or the next.
       It is noted where the text ended. A watch looks only at output
       after the WATCH; the same text watched again replaces the first
       (to change FAIL to STOP); a watch holds to the script's end (no
       `WATCH OFF` until a script needs one). Checked before a wait's
       own test, so a watched text in the same output as the awaited one
       fails the wait. FAIL ends a case at once even under SET FAILURE
       CONTINUE (the text means something has gone badly wrong); outside
       a case it follows SET FAILURE. STOP ends the script wherever it
       is, after noting the case's END as failed, with the keyboard handed
       over first (`# the keyboard is handed to the operator before the
       script stops`) and then `# the script stops, as the WATCH at line
       1 says`. Output that comes while the operator has the keyboard
       isn't watched.
    6. `<$name>` is the match's first group, or the whole match when the
       expression has no groups; `<$name.n>` is group n (1 to 9). Every
       WAIT MATCH still sets `<$1>` to `<$9>`. An INTO name is the
       script's, set at the run; the expander allows `<$name>` only on
       a line after a WAIT MATCH with that INTO (in the expanded order),
       and not when the name is a parameter or FOR variable there. A name
       whose WAIT MATCH wasn't met (skipped, or an ELSE ran) is a failure
       where it is used: `<$N> has no value: the WAIT MATCH whose INTO
       names it has not been met`.
  - Tests (`flow_test.go`, 10 functions, on the fake Terminal and the
    echoing fake DCL): ELSE's listing (a statement, a call, a nested
    ELSE, ELSE in a string) and its spans, and six errors; a met wait
    and an unmet one with their capture, and a failure in an ELSE; the
    race played both ways, each capture worked out; WHEN TIMEOUT, a
    timeout with no arm under SET FAILURE CONTINUE; a recovery that
    works, one that fails with no operator and with one, and `--rerun`
    after a recovered case; 19 errors of WAIT FIRST, WHEN, and RECOVER;
    a watch met mid-wait (the 10-second wait ends at once), recovered,
    and FAIL under CONTINUE; STOP with and without an operator; a watch
    outside a case under CONTINUE cutting a SLEEP short, and one found
    after a statement under STOP; INTO's values, its run-time failures,
    and nine errors (INTO and WATCH); and the operator's stop under a
    watch. Every expected listing and capture was worked out before the
    first run; two were wrong and were corrected: `WAIT ELSE KEY A`'s
    error is the WAIT's alone (the line is split at ELSE first), and in
    the STOP test the fake answers TYPE at once, so the check after TYPE
    finds the text before the WAIT begins. Deliberate breaks (an ELSE
    never run, RECOVER never run, no watch check in the wait loop) each
    failed the tests expected. Five runs under `-race` pass; multitest
    (the EDT oracles and the milestone) and cmd/govax pass.

- **Subtask 5, `SYNC` and `TYPE FILE`.**
  - `SYNC "text" [TIMEOUT n]` and `SYNC QUIET n [TIMEOUT n]` are rows of
    the table (`Session.Sync`, `Session.SyncQuiet`), and take ELSE. A
    Terminal that knows (not an InputKnower, or one answering true) makes
    them WAIT INPUT; HostTerminal makes them WAIT "text" and WAIT QUIET.
    The capture notes them as written.
  - `TYPE FILE "path"` is expanded when loading (`typefile.go`): the file
    read through `LoadOptions.ReadFile` (`HostFile` by default), its lines
    checked, and laid out as the TYPE FILE statement and a TYPE for each
    line, labelled `12.1`, `12.2`, … (line n of the file typed at line
    12; `40.3.2` from a procedure), each line in the notation (`<` as
    `<LT>`, a tab as `<HT>`). `LoadOptions.Columns` gives the width.
  - Choices the decisions left open:
    1. On govax, SYNC moves the mark to the end of the output once the
       session waits, so a WAIT after it looks where it would on VMS,
       past the prompt the SYNC there waited for.
    2. On a Terminal that knows, TYPE FILE's statement and each of its
       lines are typed once the session reads (WAIT INPUT first, noted
       once, where it was met). The first try typed the lines at once, as
       Decision 11's "as TYPE types a line" reads: multitest's two runs
       then differed, each line's note falling before or after the echo
       of the keys before it as the machine's goroutines ran. On a
       Terminal that can't know, the lines go one after another, with
       SET KEYDELAY between keys, as io162's generator typed them. A
       script still needs a SYNC QUIET after a TYPE FILE before the key
       that ends the input (CREATE has no prompt to wait for).
    3. The width a line may have is the screen's less two, the screen's
       width being `LoadOptions.Columns` (80 by default) as the SET SIZE
       statements before the TYPE FILE, in the expanded order, leave it.
       A tab counts to the next multiple of 8. A file with no lines (empty,
       or one line end) is an error; a CR LF file reads as LF; a last line
       without a line end is typed.
    4. The path is from the main script's directory, wherever the TYPE
       FILE stands (a procedure in an included file too), since the
       person running the script names the file. The path is a string in
       the notation, but `<$name>` (a parameter) is its only use.
  - Tests: `sync_test.go` (6 functions): SYNC and SYNC QUIET on a
    Terminal that knows (the text not looked for, the mark moved) and on
    one that doesn't (`blindTerm`), each capture worked out; TYPE FILE's
    listing, in a procedure and with CR LF, and what it types; its five
    errors and SET SIZE's effect; HostFile from the script's directory.
    `TestHostSync` runs SYNC, SYNC QUIET, and TYPE FILE against a small
    `/bin/sh` program on a pseudo-terminal. multitest's
    `TestSyncTypeFile` types a host file into CREATE at the console twice,
    each on a fresh system, and checks the captures are the same (ten
    runs pass) and hold the lines typed and typed back. The termscript
    tests' captures were worked out before the first run and passed as
    written; multitest's comparison found the race of choice 2. The test
    also left CREATE's file in the package directory at first; it now
    runs from a temporary directory (`t.Chdir`).

- **Subtask 6, the command line and the lint.**
  - The lint (`termscript/lint.go`) runs as ParseWith loads a script:
    `Script.Warnings` has a label and a reason for each wait (WAIT,
    SYNC, WAIT MATCH, a WAIT FIRST's WHEN) whose text the echo of the
    keys typed since the last wait holds, each TYPE whose line is too
    wide for the screen, and each procedure the main script defines and
    never calls. `Script.Procedures` lists every procedure, an included
    file's too, with its PROCEDURE line's words and the first line of
    the comment just above it.
  - `govax script --check FILE` (`cmd/govax/scriptcheck.go`) loads the
    script and shows the warnings as `%GOVAX-W-SCRIPTWARN, possible
    error in script !S at line !S` with a REASON line, then
    `%GOVAX-I-SCRIPTCHECKED, script !S checked, !UL statements, !S`
    ("2 warnings"). `--expand` writes each statement as it will run,
    its label in a column; `--procedures` writes each procedure and the
    first line of its comment. A syntax error is SCRIPTSYNTAX, as for a
    run, with status 1; warnings leave the status 0.
  - Cases chosen on the command line: the script subcommand's `--case`,
    `--from`, and `--rerun FILE`, and `--script`'s `--script-case`,
    `--script-from`, and `--script-rerun`, over `Script.Select` and
    `PassedCases`. A choice the script can't meet is
    `%GOVAX-F-SCRIPTSEL, cases can't be chosen from script !S` with
    Select's reason; an unreadable `--rerun` capture is `govax: the
    capture "…" can't be read`. SCRIPTEND is followed, for a script with
    cases, by `-GOVAX-I-SCRIPTCASES, 5 cases: 3 passed, 1 failed, 1
    skipped`.
  - Choices the plan left open:
    1. `--script`'s options are `--script-case` and the like, as
       `--script-output` is, since govax's global options are many and a
       bare `--case` would say nothing of what it is for; the subcommand's
       are `--case`, `--from`, `--rerun`, as Decision 6 wrote them.
    2. `--check` is the script subcommand's; it needs no `--command`.
       `--target GOVAX` checks a script as `--script` would load it;
       VMS is the default, as for `--command`. `--expand`,
       `--procedures`, and `--target` without `--check` are refused.
       `--case` and the like given with `--check` are checked against
       the script's cases.
    3. A warning names a statement by its label (`40.3`), and SCRIPTWARN
       gives the label as text. The procedure check is the main
       script's own procedures only: a library is not all called.
    4. The echo check takes TYPE's line and SEND's keys, a Return as CR
       LF, as the echo shows them, and a `<$...>` as nothing; a wait
       whose text holds a `<$...>` isn't judged. KEY's keys add nothing
       (their echo can't be known). Any wait clears the keys.
    5. The width check of a TYPE line is a warning, not an error (TYPE
       FILE's is an error, as Decision 11 says), since a TYPE may be
       meant to wrap; the screen is 80 columns for `--check` and for
       both runs (the virtual VT100 and the pseudo-terminal are 80 × 24).
    6. SCRIPTCASES's text is CaseCounts' whole line, the capture's last.
       SCRIPTSYNTAX's new reasons are the expander's, which name a
       procedure's calls; some are longer than 80 columns with their
       prefix, which the style guide's width rule allows for a message
       shown at the host's terminal, not VMS's.
    7. `--library` is subtask 7's, which makes the library it lists.
  - Tests: termscript's `TestLint` (six warnings, one of which, line 6's
    width, I had missed when working out the list, and the lint found)
    and `TestProcedures`; cmd/govax's `TestScriptCheck` (the whole
    output of `--check --expand --procedures`, checked by hand against
    the rules after a run at a scratch directory, since the column
    layout was settled then), `TestScriptCheck_refusals` (a syntax error,
    a case not in the script, `--target`, `--expand` alone),
    `TestHostScript_cases` (`--case`, SCRIPTCASES, and `--rerun` of a
    first run's capture), `TestScript_cases` (`--script-case` at govax's
    console), and the refusal of `--script-from` without `--script`.
    Deliberate breaks (the choice ignored, the echo check silenced)
    failed the tests expected.
- Subtask 7, the built-in library (done 2026-12-13):
  - `internal/termscript/library/dcl.inc` (DCL, DCL_STATUS, DCL_FILE,
    DCL_INTERRUPT), `edt.inc` (EDT_LINE, EDT_CHANGE, EDT_KEYS), and
    `utility.inc` (UTILITY), embedded by the repository's rule
    (`embed_files.go`, `embed_zip.go`, embedzip/gen's target
    `termscript.Library`). Each procedure's comment opens with its name
    and what it does (the line `--procedures` shows), then what it waits
    for and why, its parameters, and an example.
  - An INCLUDE looks with the Includer first, then in the library
    (`readInclude`), so a copy beside a script wins; a library file is
    named `library:dcl.inc` in labels' chains and messages, and an
    INCLUDE inside one looks only in the library. A library name is
    matched without regard to case (`INCLUDE "DCL.INC"`).
  - `govax script --check --library` lists each file's first line and
    its procedures as `--procedures` does (the files read from the
    library even when the current directory has one of the same name);
    `--check --library dcl.inc` writes the file out to read or adapt.
    `--library` without `--check`, with another of `--check`'s options,
    or with more than one file named is refused.
  - **`<NUL>$ ` against MK and ENDMARK**, from the VMS records
    (`testdata/*/vax/*.raw`): VMS writes DCL's prompt as `\r\0$ ` after
    the CR LF ending the line before. 4,188 `$ ` follow a NUL, all
    prompts; every `$ ` without one is output or an echo (ttprobe's
    notes aside): a CREATE's typed lines, a procedure TYPEd, a batch log,
    a program's output. All 855 of the records' ENDMARK lines are
    followed by the prompt with its NUL. So `"<NUL>$ "` ends a
    DCL step where MK and ENDMARK did, without the extra command, and
    `"$ "` alone would not: `TestLibraryDCLBlind` plays a TYPE of a
    procedure on a blind Terminal both ways. Settled by the records;
    unconfirmed: whether a prompt SET PROMPT gave, or the one after
    Ctrl/Y's `*INTERRUPT*`, has the NUL (no record holds either), both
    noted in dcl.inc for Phase 177's probe.
  - **govax's prompt has no NUL** (found by running the library at
    govax's console): govax writes `$ ` with no CR or NUL, and an output
    line with no leading CR, where VMS's lines begin with CR. Nothing
    depends on it while SYNC waits for the read, but a blind terminal
    reaching govax (SSH, Phase 177) would never meet `"<NUL>$ "`. Logged
    in DEVIATIONS.md ("[Phase 176] DCL's prompt and an output line's
    carriage return"), deferred: the fix changes every console oracle's
    bytes. Phase 177 must settle it before a script reaches govax blind.
  - Checked against the idioms (A.3, A.4): DCL is `TYPE x` / `WAIT
    "<NUL>$ "` and ttprobe's `do()`; DCL_STATUS is `status()` (SHOW
    SYMBOL $STATUS, as probelib had it); DCL_FILE is `text_file()`, a
    line typed each time CREATE reads (SYNC QUIET 1, so a second a line
    on VMS, where text_file slept 2 seconds in all; TYPE FILE is the way
    for a long file); EDT_LINE and EDT_CHANGE are the `<CR>*` and
    `<CR>C*` idioms, with Phase 166's reason for the CR; EDT_KEYS is KEY,
    WAIT QUIET 1, SCREEN, with QUIET given for a slow step; UTILITY is
    `sm()` without its nudge, which a script writes out with `WAIT …
    ELSE KEY RETURN`. DCL_INTERRUPT (Ctrl/Y and the prompt) is
    Decision 8's DCL recovery, not in Decision 5's table.
  - Choices: PROMPT is a qualifier on each dcl.inc procedure, for a
    script that ran SET PROMPT (whose own echo would meet the new
    prompt, which the lint caught in my first example). EDT has no
    start or exit procedure: `EDT_LINE "EDIT/EDT X"` starts it, and
    `DCL "EXIT"` leaves it, since what follows is each one's prompt.
  - Tests: termscript's `TestLibraryFiles`, `TestLibraryProcedures`
    (each file's procedures, comments, examples, and no warnings),
    `TestLibraryExpansion` (every procedure's call, worked by hand),
    `TestLibraryOverride`, `TestLibraryDCLBlind`, `TestLibraryDCLKnowing`
    (the same capture on both kinds of Terminal), `TestLibraryDCLFile`;
    cmd/govax's `TestScriptCheck_library`. Deliberate breaks (no
    fallback to the library; DCL's prompt `"$ "`) failed the tests
    expected. A script of four cases using dcl.inc and edt.inc ran at
    govax's console with every case passed (a scratch HOME), and a
    `govax_zip` build lists the library from its archive.
- Subtask 8, scripts as tests (done 2026-12-13):
  - `testdata/scripts/`: `basics`, `procedures` (with `procs.inc`,
    which includes the built-in dcl.inc), `loops`, `cases`, `flow`, and
    `typefile` (with `lines.txt`), each a `.script` and its `.capture`,
    and a README saying what each covers, how the captures were checked,
    and how to write a script whose capture is the same on every run.
  - multitest's `TestScriptCorpus` runs each at a fresh govax's driven
    console, in shards of eight (each shard isolated, each script in an
    empty directory of its own), and compares the capture with
    `CompareCapture`. A script's own failures aren't the test's.
  - multitest gains `System.RunScriptFile(path, selection)`: the script
    is loaded under its path, so INCLUDE and TYPE FILE find files beside
    it, and the capture names it by its file's name alone, not the
    test's (which would change with the shard it lands in).
  - Every capture was written by hand before the first run, from
    termscript's event texts and placements and DCL's behaviour; all six
    matched at once, which I distrusted and checked: `-v` shows each
    subtest run, and a capture changed on purpose fails at that line.
    Ten runs over and two under the race detector gave no difference.
  - What determinism asks of a corpus script, found while writing them
    (the README's "Writing a script for the corpus"): begin with a SYNC
    (a first statement that doesn't wait would be noted before the
    console's first output on some runs); after a text wait, either the
    text is the last output before a read (an INQUIRE's prompt) or a
    SYNC follows at once, since a note written just after the wait
    falls before or after the rest of the output by timing; wait for
    text the echo doesn't hold. WATCH is left out of the corpus: where
    its failure is noted depends on whether the output came before the
    check after the typing statement or during the wait after it. The
    fake-terminal tests cover it. That is a limit of WATCH on govax worth
    stating in the chapter (subtask 10), not a defect: a WATCH is for a
    probe's disaster, not for a capture compared byte for byte.
- Subtask 9, the worked example (done 2026-12-13):
  - `testdata/edt172`'s three VMS scripts in the new style:
    `milestone.script` (edt172.script), `probe.script` (edt172p.script),
    and `formfeed.script` (edt172f.script), with `edt172.inc` (the
    family's `EDT172_DIRECTORY`, over the built-in dcl.inc) and the
    procedures typed into CREATE as host files, `mksrc.com` and
    `mkbig.com`, typed with TYPE FILE. `edt172s.script`, govax's alone
    and written with WAIT INPUT from the start, never went through a
    conversion and stays as it is. The old scripts stay too, as the
    record of what VMS was asked (Decision 15).
  - The rewrite: a converter (in the scratchpad, not kept) turned each
    idiom into its procedure (`TYPE`/`WAIT "<NUL>$ "` to `DCL`,
    `TYPE`/`WAIT "<CR>*"` to `EDT_LINE`, `KEY`/`WAIT QUIET n`/`SCREEN` to
    `EDT_KEYS … [QUIET n]`, other waits to SYNC, `NOTE "CASE …"` to CASE
    blocks), leaving anything else as it was; the headers, S01 (the
    family procedure), and the CREATEs (TYPE FILE, DCL_FILE for
    SHORT.TXT's six lines) were written by hand. The milestone went from
    412 statements to 184, the probe from 565 to 408 (its many SET PROMPT
    steps stay TYPE and SYNC QUIET, since the prompt is the question),
    the form feed probe from 56 to 37.
  - The check of keys, `TestEDT172NewStyle`: each pair expanded, for
    VMS and for govax, and the statements that type (TYPE, KEY, SEND,
    TYPE FILE's lines) or take a picture (SCREEN) compared in order:
    261, 309, and 25, the same. A key changed on purpose is reported
    at its statement with both labels.
  - The oracles run the new scripts as they are, with
    `System.RunScriptFile`: `TestEDT172Milestone`, `TestEDT172Probe`,
    and `TestEDT172FormFeeds` no longer call `edt169Convert` (the
    EDT 166–171 oracles still do; their scripts move when a phase
    touches them). They hold govax to the same VAX captures, with the
    same differences listed as before, and the milestone with none; a
    key changed on purpose fails the milestone at picture 3.
  - Found on the way: `edt169Convert` had been dropping every SET line,
    so govax never typed at the probes' SET KEYDELAY 50. Run as written,
    the milestone typed at 50 ms a key, passed multitest's 60-second
    budget in S02, and was hung up. The key delay is simh's need (its
    console drops keys typed faster), so the new scripts set it inside
    `IF TARGET VMS`, with the INTERACT and a `WATCH "sim> " STOP`; at
    govax the three oracles take 0.6 seconds each. Whether a knowing
    terminal should ignore SET KEYDELAY altogether is a choice for the
    chapter to state, not made here: a script that wants pacing at
    govax (to watch it) can still have it.
  - Found while writing subtask 10's examples: a new-style script typed
    its first command at govax before the boot had reached DCL's prompt
    (`edt169Convert`'s WAIT INPUT before every key had hidden it; the
    oracles passed only because S01's first step is one they skip). So
    each script begins `IF TARGET VMS` (INTERACT, WATCH) `ELSE` `SYNC
    "<NUL>$ " TIMEOUT 60`: at the VAX the INTERACT hands back at a
    prompt already seen, so a SYNC there would wait for another. This
    is a script working around a lack (Decision 9's rule): Phase 177's
    LOGIN should be the one statement that ends at DCL's first prompt
    on either target, and these scripts' opening becomes it.
  - The full suite found that subtask 5's commit had left corevms's
    `TestNoUncheckedHostAccess` failing: TYPE FILE's `HostFile` reads a
    host file and wasn't in `hostAccessReasons`. It is now, as
    HostIncluder is (a host file the person running govax names, read
    before anything boots), with multitest's `RunScriptFile`.
  - The milestone keeps SET FAILURE CONTINUE, as the EDT probes did (a
    failed wait at the VAX is often the finding), and so has no RECOVER;
    its header says why. The tutorial (subtask 10) shows RECOVER.

- Subtask 10, documentation (done 2026-12-13):
  - USERS-GUIDE.md's chapter 14, "Terminal scripts", in place of chapter
    3's "Scripted sessions" (which keeps a paragraph pointing to it, so
    old links still land). Internals became chapter 15 and Appendices
    16, with the Contents, the eight "section 14" references, and the
    two command-line tables' links changed; every anchor link in the
    guide was checked to resolve. The chapter: a tutorial (14.1 a first
    script, 14.2 a first case, 14.3 a first procedure and the library,
    14.4 a probe for VMS and govax with SETUP and RECOVER), 14.5 running
    and checking (options, messages, the lint), 14.6 the language (each
    statement and block, "when loading" and "when running" said
    once, in its own list), 14.7 the library (each procedure, what it
    waits for and why, examples), 14.8 the notation and key names, 14.9
    the capture and the rules for a capture that repeats, 14.10
    "Writing a good script", 14.11 a host program, 14.12 scripts as
    tests. Phase 165's examples (session.script's recall,
    fullscreen.script's picture) moved into 14.9.
  - The tutorial's scripts are `testdata/script176` (first, cases,
    procedures, probe, warn), with a README. Each run quoted was made on
    govax; multitest's `TestScriptTutorial` holds each script to the
    chapter's failures, case counts, and quoted capture lines, and
    `TestScriptTutorialCheck` holds the `--check` examples. The
    expected values were worked from the rules before the run, and one
    was wrong: `SHOW SYMBOL COUNT` shows `COUNT = 3   Hex = 00000003
    Octal = 00000000003`, as VMS shows an integer symbol; the test and
    the chapter take DCL's line.
  - Appendix C gains the prompt difference subtask 7 found (no CR and
    NUL before DCL's prompt, no CR starting an output line), pointing to
    14.7.
  - Found while writing: SCRIPTCHECKED said "1 statements"; it now
    counts both nouns as the warnings were counted (`counted` in
    scriptcheck.go, `TestScriptCheck_singular`). And `--check` accepts
    `KEY GOLD` with no `SET KEYNAMES EDT` before it, the name failing
    only at the run, since the key names in force are a run's setting;
    a lint warning for an EDT name with no SET KEYNAMES EDT on the way
    to it is a candidate (below), not done. The chapter's example says
    "after SET KEYNAMES EDT".
  - doc.go: the pointer to the manual is the chapter, and a paragraph on
    adding a library procedure (its comment, SYNC, a test on the fake as
    a knowing and a blind Terminal, 14.7, TestLibraryFiles for a new
    file). CLAUDE.md's map names the chapter, the tutorial's test, and
    the corpus; VAX-VMS-INTERNALS.md's mention of "Scripted sessions"
    names the chapter. PLAN.md's summary waits for the close-out.

- Subtask 11, the author's hands-on check (done 2026-12-13): the author
  wrote and ran a script from chapter 14's tutorial, by the checklist
  (a failing case and a RECOVER, `--check`, `--script-case` and
  `--script-rerun`, the capture and `--expand`). "The tutorial went
  well"; no gaps to fix. The author's caveat: knowing what to expect may
  have helped, since the first run that failed (how a case recovers and
  the script goes on) was familiar. So the tutorial is checked by a
  reader who knew the design; a reader new to scripts hasn't tried it,
  and what such a reader finds is for a later phase to fix (Phase 177's
  LOGIN changes the tutorial's opening anyway).

- Subtask 12, the close-out (done 2026-12-13):
  - **The whole suite** (`go test ./...`) passed but for one test,
    cmd/govax's `TestScript_runs`, from Phase 165: it held the capture to
    SAY's note coming before govax's banner, but its script begins with
    SAY, not a SYNC, so the banner may come first (the race 14.9 warns
    of), and under the suite's load it did. The test now checks that the
    capture starts with the script's start and that both come before the
    first WAIT, in either order; five runs, and cmd/govax whole, pass.
  - **PLAN.md**: the phase's summary ("The script language"), its row,
    and the candidate note marked done. **CLAUDE.md**: Phase 176 done,
    Phase 177 next.
  - **Ignored test data**: none of the phase's (`testdata/scripts`,
    `script176`, `edt172`); the one ignored file nearby,
    `script165/fullscreen.out`, is a run's leftover.
  - Subtask 9 left open whether a terminal that knows when the session
    reads should ignore SET KEYDELAY. The chapter keeps it as written:
    the key delay holds wherever it is set, and a script for both
    targets sets it inside `IF TARGET VMS` (14.6, 14.10).

## Where things stand

Phase 176 is done (2026-12-13), all twelve subtasks. Phase 177,
connections, is next; Part D outlines it and 178. What Phase 176 leaves:

- **For Phase 177:**
  - The deviation subtask 7 found: govax's DCL prompt has no CR and NUL
    before it, and an output line no leading CR (DEVIATIONS.md's Phase
    176 entry; USERS-GUIDE.md's Appendix C). It must be fixed before a
    script reaches govax blind, over SSH or a connection, since
    dcl.inc's `"<NUL>$ "` is never met there.
  - Two prompts for its probe to confirm: DCL's after SET PROMPT and
    after Ctrl/Y (dcl.inc's comments say they are unconfirmed).
  - LOGIN as the one statement that ends at DCL's first prompt on either
    target, replacing the opening every script for both now has (IF
    TARGET VMS: SET KEYDELAY, INTERACT, WATCH; ELSE SYNC), in
    `testdata/edt172`'s scripts, `testdata/script176/probe.script`, and
    USERS-GUIDE.md's 14.4.
  - The author's own simh connection shuts VMS down fully at each run's
    end unless the author would rather it didn't.
- **Smaller follow-ups:**
  - The EDT 166–171 oracles still convert their scripts with
    `edt169Convert` (which drops every SET line); each moves to the new
    style, as edt172's did, when a phase touches it.
  - The tutorial was checked by its author's reader, who knew the
    design (subtask 11); a reader new to scripts is the test still to
    come.
- **Candidates noted, not planned:** a telnet client inside govax (a
  host `telnet` serves meanwhile); the operating system's keychain for
  passwords in runs with no one present; FTP or Kermit as file
  exchanges; scripting a multiuser system's logins from the command line
  (Phase 165's candidate); a lint warning for KEY with an EDT key name
  and no SET KEYNAMES EDT before it (subtask 10). Several terminals in
  one script is Phase 177's item 8, planned there if it fits.
