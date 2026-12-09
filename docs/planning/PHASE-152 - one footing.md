# Phase 152 — One footing for both modes

**Status:** done 2026-12-07. Planned 2026-12-07, from Phase 151's
subtask 8; the plan reviewed by the author the same day ("The review").

This phase follows the multiuser program (Phases 141 and 143–151). It
settles the program's question 7 ([Phase 141](PHASE-141%20-%20multiuser.md),
"Questions for the review"): whether the single-user console moves onto
the terminal driver and `ttline` that a multiuser system's terminals
use. The author's decision ([Phase 151](PHASE-151%20-%20multiuser%20close-out.md),
subtask 8, 2026-12-07):

> I would like the single-user mode to use the same command line editing
> mechanisms as multi-user; single-user shouldn't feel different from
> multi-user except in the ways directly related to the added multi-user
> functionality.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks the first look below, and rewrites the decisions and
subtasks before any other work starts.

## Goal

At an interactive single-user govax, every read of the console terminal
is edited and echoed by govax's terminal driver, as at a multiuser
system's console and at an SSH user's terminal: DCL's `$` prompt and its
continuation lines, the debugger's `DBG>`, the interactive assembler's
`ASM>`, INQUIRE and READ, a program's `$QIO` and RMS reads, and the
no-echo reads of SET PASSWORD. The editing keys, recall, Ctrl/U, Ctrl/R,
insert and overstrike, Ctrl/C, Ctrl/Y, Ctrl/O, Ctrl/T, a broadcast in
the middle of a line, SET TERMINAL's characteristics, and the messages
around them are the same in both modes. readline leaves govax.

What stays different is what belongs to multiuser itself: the listener,
logins over SSH, other users, process 1 as the job controller, and
shutdown.

## Starting point (a first look, 2026-12-07)

These are the mechanisms each mode uses today.

| | Single-user (interactive) | Multiuser console |
|---|---|---|
| Host terminal | cooked, raw only while readline reads a line (macOS, Linux); raw throughout, with `linediscipline` (Windows) | raw throughout, every host (`hostKeyLine`) |
| DCL's prompt | readline (`ergochat/readline`), in `cmd/govax/main.go`, `readCommandLine` | the driver's read, edited by `ttline`, with the session's recall buffer |
| A program's read | the host's cooked mode on Unix; `linediscipline` (ttline, one-line recall) on Windows | the driver's read |
| Recall | readline's, per prompt mode ($, DBG>, ASM>), kept between runs in files (`history.go`; `historyvol.go` with `vax.console.history`) | the session's buffer, in memory; RECALL |
| Control keys | `attentionStdin`'s pump: Ctrl/C, Ctrl/Y as attentions; readline's ErrInterrupt at the prompt | the driver: echo, AST, Ctrl/Y level, Ctrl/O, Ctrl/T, Ctrl/S and Ctrl/Q |
| Output during typing | `promptOutput` redraws the line | the driver's breakthrough and redisplay (Phase 150) |
| Process | process 1 is the console's DCL, lending the CPU between lines | process 1 is JOB_CONTROL; the console is a session |

The files involved in single-user's terminal handling, by size:
`attention.go` (812 lines), `main.go`'s reading loop (about 300 of its
799), `terminal_unix.go` (301), `linediscipline.go` (289), `history.go`
(201), `consolekeys.go` (175), `promptout.go` (97), `hostline.go` (61),
plus `historyvol.go`, the Windows terminal files, and their tests.
`hostKeyLine` (282 lines) is already the multiuser console's, on every
host.

The console's test suite (`internal/console`) drives DCL through
`Dispatch`, not through `main.go`'s reading loop, so its oracle tests are
untouched by a change at the terminal. `cmd/govax`'s tests that type at a
console (`scripted_test.go`, `attention_test.go`, `consolekeys_test.go`,
`linediscipline_test.go`, `promptout_test.go`, the terminal tests) are
what changes.

## Survey (subtask 1, 2026-12-07)

### S.1 Who reads the single-user console

| Read | How today | Through the driver |
|---|---|---|
| `$`, `_$`, `DBG>`, `ASM>`, and the end's "End them and exit?" | readline, on a goroutine of its own, while process 1 lends the CPU (`main.go`'s `readCommandLine`, `LendWhileReading`) | an armed read of `OPA0:` with the mode's recall buffer |
| INQUIRE and READ SYS$COMMAND in process 1's DCL; the console's own commands (TYPE SYS$INPUT) | `Environment.ReadLine`, `readTerminalLine` on `c.In`, the `attentionStdin`: the host's cooked mode | the same read as a session's DCL makes (`ReadCommandLineWith`) |
| A program's reads (`$QIO`, RMS `$GET`, LIB$GET_INPUT, EXE$INPUT) | `readTerminalInput` on the console Terminal's stream line (`dclshell`'s `consoleLine`, over `c.In`) | `readTerminalInput`'s driven branch, already there: prompt, recall, starting text, no echo |
| SET PASSWORD's no-echo reads | the host's echo switched off (`TerminalEcho` on Windows) | the driver's `NoEcho` read, as in a session |
| A host program (EDIT) | `LendTerminal` from `lendTerminal(attn, keys, hostMode)` | `hostKeyTerminal`'s lend, as the multiuser console's |

### S.2 What the driver path already has

- **A driven terminal from a line.** `corevms.NewTerminalOn` makes a
  terminal driven when its line pushes its keys (`KeyLine`).
  `hostKeyLine` is one on every host, Windows included, and serves the
  multiuser console today (`hostKeyTerminal`). The single-user console's
  terminal is `dclshell`'s `consoleLine` over `c.In`. Making it
  `hostKeyLine` makes every read in S.1's right column the driver's.
- **Interrupts.** A driven terminal's Ctrl/C and Ctrl/Y go through
  `Terminal.Interrupt`, `offerInterrupts`, and, untaken, the CLI's
  `TakeInterrupt`, as a session's DCL takes them. Single-user's go
  through `attentionStdin` to the engine (`cpu.Engine.AttentionKey`).
  Process 1's DCL must take them from the terminal instead.
- **Echo while the machine runs.** The driver edits and echoes on the
  line's pump goroutine, under the terminal's lock, so typing echoes at
  once while other processes run. That is what `promptOutput` does for
  readline today, and the driver's breakthrough already redraws a line
  that output interrupts (Phase 150).
- **Ctrl/T, Ctrl/O, Ctrl/S, and Ctrl/Q** work at a driven terminal.
  Single-user's console has none of them today (the guide says Ctrl/T
  does nothing there).

### S.3 Process 1's wait for a line

Today process 1 reads on a goroutine and lends the CPU until the line
comes (`LendWhileReading`). Through the driver, a read is armed (the
prompt written), and `readTerminalInput` returns `ErrWait` until the
line is finished. Process 1 can lend the CPU until the terminal has a
finished line or an interrupt (`LendUntil` with that test), then read
again. A session's DCL waits the same way in the scheduler. No
goroutine is needed. With no other process, the lending returns at
once, so the wait must be the System's idle wait, which the terminal's
wake-up ends (`System.IdleWait`), not a busy loop.

### S.4 What a user sees change

These follow from using the multiuser console's driver as it is:

- **Ctrl/C and Ctrl/Y at the prompt** echo `Interrupt` and give a new
  prompt (VMS's A22), where readline dropped the line silently.
- **Ctrl/Z at the `$` prompt** displays `Exit` and prompts again, as at
  the multiuser console, where single-user displays `*Exit*`.
- **Ctrl/T** shows the status line after SET CONTROL=T.
- **A program's read** on macOS and Linux gets VMS's editing keys, recall
  of the last line, insert and overstrike, where the host's cooked mode
  gave Delete and Ctrl/U only.
- **Home, End, and other keys that VMS's editing doesn't have.** The
  guide says Home, End, and Delete "work as in other command-line
  programs" at the `$` prompt. Those were readline's. At a driven
  terminal an escape sequence that isn't an editing key ends the line,
  as on VMS. So Home at the `$` prompt would enter the line typed so far.
  This is what the multiuser console does today. *(Corrected in subtask
  6: at DCL's prompt such a sequence doesn't enter the line. DCL writes
  the prompt again on a new line, the line typed so far with it, as VMS
  7.1's did, testdata/tt143's case A17, which `TestDCLOnDrivenTerminal`
  replays. Only a program's read is ended by one.)*
- **SET TERMINAL** takes effect: /WIDTH wraps, /NOLINE_EDITING,
  /INSERT, /NOECHO.
- **No second Ctrl/Y exit.** In single-user, a second Ctrl/Y "exits govax
  immediately if the first one has had no effect" (the guide's Control
  keys), a way out of a Go command that never returns. The driver has no
  such rule; the multiuser console relies on host signals instead.

### S.5 Code that goes

- From `main.go`'s reading loop: readline, `rlConfig`, `promptKeys`,
  `keys.eofPending` and `endOfFile`'s `*Exit*`, `readCommandLine`, and
  `confirmEnd`'s readline prompt.
- `promptout.go` (`promptOutput`), `linediscipline.go`, and the readline
  parts of `attention.go` (`promptReader`, `rawMode`, `lineRead`).
  `attentionStdin` itself goes if nothing else needs it.
- `hostline.go` (`hostLine`), replaced by `hostKeyLine`.
- `history.go`'s readline glue (`recaller`, `use`). The history files
  (`historyStore`, `historyvol.go`) stay; they seed the driver's recall
  buffers.
- The module's `ergochat/readline` dependency.
- The references: USERS-GUIDE.md's Line editing and Control keys,
  HELP KEYS, VAX-VMS-INTERNALS.md's readline section (around line
  4724), DEVIATIONS.md's readline note (around line 473).

The input that isn't a terminal (D.4) keeps a plain line reader. The
`attentionStdin` path for it is checked in subtask 3.

### S.6 Tests that change

In `cmd/govax`: `attention_test.go`, `consolekeys_test.go`,
`linediscipline_test.go`, `promptout_test.go`, the terminal tests, and
the tests of `historyvol.go` and `history.go` that drive readline. The
scripted tests (`scripted_test.go`) read a pipe (D.4) and shouldn't
change. `internal/console`'s suite uses `Dispatch` and doesn't change.

## Questions from the survey

5. **Home and End** (S.4). Accept that they end the line, as on VMS and
   at the multiuser console today? Or should the driver drop an escape
   sequence it doesn't know at DCL's prompt (`ttline`'s `DropSequences`,
   which the Windows line discipline uses), in both modes? Proposed:
   drop them at DCL's prompt in both modes, so that a stray key never
   enters a half-typed command. This would be a govax difference, logged
   in DEVIATIONS.md.
6. **The second Ctrl/Y** (S.4). Keep single-user's way out of a hung
   command, on the driver's key path, in both modes? Proposed: yes. At a
   multiuser console it would shut the system down at once, so there
   proposed: no, signals stay the way out.
7. **Ctrl/Z at the `$` prompt** (S.4): settled by the survey. VMS 7.1
   displayed `Exit` in reverse video, the driver's echo
   (`testdata/tt143/vax/tt143.raw`), as the multiuser console does.
   Single-user's `*Exit*` goes.

## The review of the survey (2026-12-07)

5. **Home, End, and other unknown escape sequences** are dropped at
   DCL's prompt, in both modes (`ttline`'s `DropSequences` for DCL's
   command reads), so that a stray key never enters a half-typed
   command. A govax difference, for DEVIATIONS.md. A program's read
   keeps VMS's rule (the sequence ends the line).
   *(Reversed 2026-12-07, after subtask 6: the answer rested on S.4's
   premise that Home enters the line typed so far, which subtask 6
   found wrong. VMS's DCL writes the prompt and the line again on a new
   line (tt143's A17), so a stray key never enters a half-typed command
   already. The author's decision: keep VMS's behavior. No sequence is
   dropped, and nothing goes to DEVIATIONS.md.)*
6. **The second Ctrl/Y** exits govax at once in single-user only, as
   now, when the first hasn't been taken. A multiuser console has no
   such key; signals stay the way out there.

## Decisions after the survey

- **D.8 The console's keys in single-user** go to the engine at once
  (`cpu.Engine.AttentionKey`), as they do today, so that the machine and
  DCL's own commands (TYPE, WAIT, DIRECTORY) see a Ctrl/C or Ctrl/Y the
  moment it is typed, and the machine offers it (Hooks.HandleAttention)
  as it does now. The driver does the rest of what a driven terminal
  does with the key: the echo, and the end of the reads it ends. A
  multiuser terminal's keys keep their path (`Terminal.Interrupt`,
  `offerInterrupts`).
- **D.9 The reading loop moves into `internal/console`** from
  `cmd/govax/main.go`, so that tests drive it on a driven virtual line
  (corevms's `DrivenVirtualLine`) without a host terminal.

- **D.10 A one-shot command at a terminal** (subtask 5) is driven, as an
  interactive console is, when its output is the terminal too: a
  program's read then has VMS's editing. With its output sent to a file
  or a pipe, where the driver's carriage returns and echoes don't belong,
  it is read as input that isn't a terminal (D.4), by `attentionStdin`
  in the host's ordinary mode with VMS's control keys (`cookedVMSMode`).
  On Windows that is the console's own line mode, not govax's raw mode:
  the line discipline that did the cooked mode's work there (Phase 118)
  is gone with readline.
- **D.11 XFC$CONSOLE_READ** at a driven console reads nothing (0), as
  with no input: its keys go to the driver, and nothing in govax reads
  it there (the microkernel's CHMK 2 alone). It is retired there, not
  given a driver read.

## Proposed decisions

- **D.1 The console terminal is a driven line in both modes.** An
  interactive single-user govax puts the host terminal in raw mode for
  the session and makes it `OPA0:`'s line through `hostKeyLine`, as
  multiuser does. Every read of `OPA0:` goes through the driver.
  `attentionStdin`, `promptKeys`, `promptOutput`, `linediscipline`, and
  readline are removed.
- **D.2 Process 1 stays the console's DCL in single-user.** Making the
  single-user console a session (process 1 as JOB_CONTROL, the system
  loop, no listener) is the deeper "one kind of DCL process" of Phase
  141's question 7, but it would change what `Dispatch`, scripts, one-shot
  commands, `--headless`, and the whole console suite rest on. It is left
  as future work. Process 1's reads of `OPA0:` go through the same driver
  read a session's DCL uses, and the machine runs other processes (batch
  jobs, subprocesses) while it waits, as it does now.
- **D.3 Recall.** DCL's recall buffer is the driver's, as in a session.
  The debugger's `DBG>` and the assembler's `ASM>` have buffers of their
  own, so that each prompt recalls its own lines, as now. The files that
  keep the histories between runs (the host's `~/.govax`, or the
  account's volume with `vax.console.history`) seed the buffers at
  startup and take each line read. Proposed: the multiuser console gets
  the same files, for the operator's account, so that the two consoles
  are alike here too. VMS keeps no recall between logins: this is a
  govax extension, which a remote session doesn't get.
- **D.4 Input that isn't a terminal** (a pipe, a file, a test's script)
  is read line by line, without editing or echo, as now. One footing is
  for a terminal. Proposed: unchanged, so that scripts and `cmd/govax`'s
  scripted tests keep their transcripts.
- **D.5 The keys at the `$` prompt are VMS's.** Ctrl/C and Ctrl/Y at the
  prompt echo `Interrupt` and give a new prompt, the line dropped (VMS's
  A22, held by the driver). Ctrl/Z at the prompt is `*Exit*` and DCL's
  EOF, which ends single-user govax through its confirmation, as now.
  The keys readline gave that VMS doesn't (Ctrl/K kill, Ctrl/W word
  erase, Ctrl/R reverse search, Tab completion) go. Proposed: the
  survey lists each readline key the user's guide documents, and the
  guide is rewritten to the driver's keys.
- **D.6 Windows.** `hostKeyLine` already serves the multiuser console on
  Windows, so the Windows console's own path (`linediscipline`, Phase
  118) goes with D.1. The author's hands-on check covers Windows.
- **D.7 Single-user's terminal is VMS's terminal.** SET TERMINAL's
  characteristics (width, wrap, page, insert or overstrike, line editing
  on or off, echo) take effect at the single-user console as they do at
  a session's terminal.

## Questions for the review

1. **D.2's scope.** Is the terminal alone (process 1 stays the console's
   DCL) enough for "shouldn't feel different", with the console as a
   session left as future work? Or should this phase also make the
   single-user console a session?
2. **D.3's persistent histories** for the multiuser console too? And
   should an SSH session's recall be kept between logins as well (a
   govax extension, off by default)?
3. **D.5: readline's extra keys.** VMS has none of Ctrl/K, Ctrl/W,
   Ctrl/R search, or Tab completion (Ctrl/R is VMS's redisplay). Dropping
   them is the proposal. Keep any as govax extensions?
4. **Order.** Phase 151's documents (its subtasks 9 to 11) describe
   single-user as it stands, and this phase updates them. Or should this
   phase come before them, so that the documents are written once?

## The review (2026-12-07)

1. **D.2's scope**: the terminal alone. Process 1's relationship to
   process management doesn't change in single-user.
2. **D.3's histories**: no answer given; the proposal stands (the files
   seed the console's buffers in both modes; an SSH session's recall
   stays in memory, as VMS's).
3. **D.5: readline's extra keys** are removed, and every reference to
   them with them: govax's console has VMS's keys alone.
4. **Order**: Phases 152 and 153 come before Phase 151's documents
   (its subtasks 9 to 11), so that the documents are written once.

## Subtasks (as now seen)

1. **Survey.** Check the first look against the code: every reader of
   the console terminal in single-user, the readline keys the user's
   guide documents, the tests that type at a console, the Windows path,
   and what process 1's wait at the prompt must keep (batch jobs and
   subprocesses running, the Ctrl/Y level, SYSDEBUG). Settle the
   questions. The author reviews the result. (done 2026-12-07)
2. **Process 1 reads `OPA0:` through the driver.** A driver read for
   process 1's DCL in single-user, during which the machine runs the
   other processes; `$`, `_$`, `DBG>`, `ASM>`, INQUIRE, and READ use it. (done 2026-12-07)
3. **The host terminal as a driven line in single-user** (D.1, D.6).
   `hostKeyLine` at an interactive single-user console; raw mode for the
   session; the pump's keys to the driver. (done 2026-12-07)
4. **Recall and the history files** (D.3). (done 2026-12-07)
5. **Removing readline** and the code only it needed: `attentionStdin`'s
   prompt parts, `promptKeys`, `promptOutput`, `linediscipline`, the
   module's dependency. `go mod tidy`. (done 2026-12-07)
6. **Tests**: `cmd/govax`'s console tests rewritten to the driver's
   echo; an end-to-end test of single-user at a pseudo-terminal
   (`internal/hostpty`), typing the editing keys, recall across the three
   prompts, Ctrl/C and Ctrl/Y at the prompt and in an image, a
   broadcast while a line is typed, and SET TERMINAL/WIDTH. (done
   2026-12-07)
7. **Documents**: USERS-GUIDE.md's chapters on the console and its keys
   (one description for both modes), HELP's keys, VAX-VMS-INTERNALS.md,
   DEVIATIONS.md, PLAN.md. (done 2026-12-07)

## Hands-on checks by the author

At a single-user govax on macOS, and on Windows: the editing keys,
recall at each prompt and across a restart, Ctrl/C and Ctrl/Y at the
prompt and in a running image, a program's read, SET PASSWORD's no-echo
reads, SET TERMINAL/WIDTH=40, and a batch job's notice while a line is
being typed. Then the same at a multiuser console, to compare.

## Out of scope

- The single-user console as a session (D.2), unless the review
  decides otherwise.
- Password expiration: [Phase 153](PHASE-153%20-%20password%20expiration.md).

## Where things stand

Done 2026-12-07: subtasks 1 to 7, and the author's hands-on checks on
macOS and Windows. The single-user console at a terminal is a driven
line, as the multiuser console is, on every host, and readline is gone.

Open:

- **The single-user console as a session** (D.2), the deeper "one kind
  of DCL process" of Phase 141's question 7: future work.
- **Phase 151's documents** (its subtasks 9 to 11) follow Phase 153.
  VAX-VMS-INTERNALS.md's 8.5 and 8.8 now describe the console as
  driven in both modes, but the rest of its multiuser description is
  theirs.

## Progress log

- 2026-12-07: planned, from Phase 151's subtask 8 and the author's
  decision there. The first look is a reading of `cmd/govax`'s terminal
  code against the multiuser console's.
- 2026-12-07: the author's review ("The review"): the terminal alone,
  readline's extra keys removed with every reference to them, and this
  phase and 153 before Phase 151's documents.

- 2026-12-07: subtask 1, the survey ("Survey"). The driver path is
  already there for every read but process 1's prompts and its own
  INQUIRE; the change is the console terminal's line (`hostKeyLine` in
  place of `consoleLine` over `attentionStdin`), process 1's wait for a
  driven read (lend until the line or an interrupt is there), and its
  interrupts from the terminal in place of the engine. Two questions
  for the author (5 and 6): Home and End, and the second Ctrl/Y; the
  third, Ctrl/Z's echo, settled by tt143's log (VMS's `Exit`).
- 2026-12-07: the author's review of the survey: unknown escape
  sequences dropped at DCL's prompt in both modes; the second Ctrl/Y in
  single-user only. D.8 and D.9 added: the console's keys keep the
  engine's path in single-user, and the reading loop moves into
  `internal/console`, for tests.
- 2026-12-07: subtask 2, process 1 reads a driven console. A host line
  that pushes its keys (`corevms.KeyLine`) given as the Interpreter's
  `HostLine` makes process 1's terminal driven (`newProcessOne`).
  `dclshell`'s `drivenread.go` has process 1's driven read: the read
  begun as any process's (`ReadCommandLineWith`), and, while it waits,
  the CPU lent to the other processes, or the host's idle wait for the
  System's wake-up, the System polled each time round
  (`corevms.Environment.TerminalReadReady`, `ClearPendingWait`).
  `ReadPrompt` is the prompts' read; INQUIRE, READ SYS$COMMAND, SET
  PASSWORD's no-echo reads, and the pager's reply (`ReplyPrompter`,
  `SessionScreen`) read the same way. The console's keys (D.8) go
  through a route on the terminal (`Terminal.SetInterruptRoute`,
  `consoleKeyRoute`): at the prompt, its read armed, the driver alone
  acts (Interrupt, the line started again); otherwise the engine gets
  the key at once (`AttentionKey`), and the driver echoes it as it is
  typed, ending the read armed then; the System's next look completes
  the `$QIO` reads it ends. Whether a read was armed is decided when the
  key is typed (`Terminal.KeyAtRead`), under the driver's lock: a test
  run twelve at a time found a Ctrl/Y typed just after RUN's Return
  forgotten by a loop that cleared the engine's key after reading the
  line, and the image never stopped. A key left from the last command is
  forgotten when the prompt's read is armed instead. The reading loop is
  `console.RunDriven` (D.9), with `PromptHistory` for DBG> and ASM>, and
  the console's output `console.TerminalOutput`, which writes through
  the terminal's driver once process 1 has one. `multitest`'s
  `Options.DrivenConsole` and `RunConsole` type at it from the line's
  goroutine; `TestDrivenConsole` and `TestDrivenConsoleKeys` hold
  recall, INQUIRE, Ctrl/Y at the prompt and in an image, STOP's
  `$STATUS`, Ctrl/C in WAIT, and Ctrl/Z's Exit. `cmd/govax` doesn't use
  any of it yet (subtask 3).
- 2026-12-07: subtask 3, the host terminal as a driven line. At an
  interactive single-user console (a terminal, no command, not
  `--multiuser`: `interactiveTerminal`), `cmd/govax`'s `drivenconsole.go`
  makes the host terminal raw for the session through `hostKeyTerminal`,
  as the multiuser console does, and gives its line to process 1
  (`HostLine`), its lend to host programs, and the second Ctrl/Y's exit
  (`SetForceExit`). The console's output and govax's own go through
  `console.TerminalOutput`, so each line ends as a raw terminal needs.
  The reading loop is `RunDriven`, and `confirmEnd` asks its question
  through `AskDriven` (it takes a question function now, readline's or
  the driver's). SIGTERM and SIGHUP stop the image as a Ctrl/Y would and
  end the line's input (`drivenConsole.terminate`), which ends the loop;
  the batch jobs are then ended without asking. Input that isn't a
  terminal, and a one-shot command, are read as before. Checked at a
  pseudo-terminal: editing and recall at the prompt, INQUIRE, DCL's
  prompt for a missing parameter, Ctrl/C and Ctrl/Y at the prompt and in
  WAIT, Ctrl/Z's Exit, SET TERMINAL/WIDTH=20 wrapping, Ctrl/T, and a
  FORTRAN program's reads (overstrike by default, recall of the last
  line, Ctrl/Z's END=, Ctrl/Y then CONTINUE, Ctrl/C). Four things the
  check found, fixed: DCL asked for a missing parameter, and /CONFIRM's
  question, only with a console `In`, which a driven console leaves nil
  (`hasTerminalInput`); SET CONTROL=T reached only a session's terminal,
  not process 1's (`noteSessionControlT`, and a new process 1 keeps it);
  process 1's WAIT never had the System look at its terminals, so a
  Ctrl/T waited for the next prompt (`waitCommand` polls); and a Ctrl/Y
  typed while an image waited in LIB$GET_INPUT left the image's read in
  the terminal's queue once the image stopped, so DCL's `$` read waited
  on it, the image's prompt and all. Process 1's driven read now drops a
  read of its own it finds queued (`readDriven`), and a routed key the
  engine still holds leaves the line read at the head unarmed
  (`drivenInterruptRouted`), so that the image's prompt isn't written
  again before DCL's; an image whose AST takes the key arms it again when
  it tries its read again (`awaitTerminal`). `TestDrivenConsoleReadKeys`
  holds it.
- 2026-12-07: the author's hands-on check of subtask 3: EDIT of a host
  file from the single-user console (the terminal lent to a host
  program and taken back), and commands at the Windows console, worked
  as expected.
- 2026-12-07: subtask 4, recall and the history files (D.3). The
  histories (`cmd/govax`'s `history.go`) no longer need readline: at a
  driven single-user console they are process 1's DCL recall buffer
  (`historyRecall`, given by `SetCommandRecall`) and `RunDriven`'s
  `PromptHistory` for `DBG>` and `ASM>` (`promptHistories`), each prompt
  its own file, read at first use and added to as lines are read, in
  the host's files or, with `vax.console.history`, on the account's
  volume, as before (`consoleHistoryStore`, shared with the readline
  loop until subtask 5). At a multiuser system's console the operator's
  session gets the same files for its DCL recall
  (`Interpreter.SetSessionRecall`), the store chosen at the first prompt
  (`lazyHistory`), since the session's SYS$LOGIN, where a volume's files
  are, is defined only when its DCL logs in. An SSH user's recall stays
  in memory, as VMS's does; so does the debugger's in a session, which
  starts empty with each debug session, as before. Checked at a
  pseudo-terminal with a scratch home: two single-user runs, the second
  recalling the first's lines at `$`, `SYSDBG>`, and `ASM>`, with
  RECALL/ALL numbering both runs' commands; and two `--multiuser 0` runs,
  the operator recalling the first's. `TestHistoryRecall` and
  `TestLazyHistory` hold the pieces.
- 2026-12-07: subtask 5, readline removed. Input that isn't a terminal
  (a pipe, a file, a test's script) is read by `console.RunLines`, a
  line at a time as it stands, with no prompt and no echo, as readline
  read it when it found no terminal: a Ctrl/C byte drops the line, a
  Ctrl/Z ends it or is the end of file, and a command RECALL put back is
  the next line's start. DCL's recall there is the history files'
  (`historyRecall`), as at a driven console, and the prompt and its mode
  come from one place (`Console.PromptMode`) for both loops. A one-shot
  command at a terminal is driven when its output is the terminal too
  (D.10, `drivenTerminal`); otherwise it keeps `attentionStdin`, in the
  host's ordinary mode, on Windows the console's own (`cookedVMSMode`).
  XFC$CONSOLE_READ is retired at a driven console (D.11). Gone:
  readline's loop in `main.go` (`readCommandLine`, `readlineAsk`,
  `endOfFile`), `promptKeys`, `attentionStdin`'s prompt parts
  (`promptReader`, `rawMode`, `atPrompt`, `lineRead`, `onPrompt`,
  `keysAsBytes`), `promptout.go`, `linediscipline.go`, the Windows
  reader's wake, `consoleInput`, `history.go`'s readline glue
  (`recaller`, `use`, `consoleRecall`), VAX_READLINE (its slot kept, so
  the later codes keep their numbers), and the module's
  `ergochat/readline`. `hostLine` stays, over a plain writer, for input
  that isn't a terminal. Checked at a pseudo-terminal: a one-shot
  INQUIRE edited by the driver, a one-shot SHOW TIME, and an interactive
  session's recall, Ctrl/C, and LOGOUT. `TestLineReader` holds the plain
  loop's keys. In the full suite `TestSSHIdleAndKeepAlive` failed once
  and passed three runs alone, a full-suite flake.
- 2026-12-07: subtask 6, the tests. `console_e2e_test.go` runs govax at
  a pseudo-terminal, its terminal raw and driven as an operator's:
  `TestConsoleTerminalKeys` types Left and overstrike, Ctrl/U, DEL, Up
  and Ctrl/B at `$`, recall at `SYSDBG>` and `ASM>`, Ctrl/C and Ctrl/Y at
  the prompt and in a looping image (DCL's Ctrl/Y level, STOP), a
  program's read (LIB$GET_INPUT: recall of its last line, Ctrl/Z's Exit),
  SPAWN/NOWAIT/NOTIFY's notice while a line is typed (the prompt and the
  line written again after it, the line then finished), and SET
  TERMINAL/WIDTH=20's wrap of the echo and of the output;
  `TestConsoleRecallAcrossRuns` is two runs with one home, the second
  recalling the first's lines at each prompt and listing them with
  RECALL/ALL; `TestConsoleOneShotAtTerminal` is D.10's driven one-shot
  INQUIRE. `cmd/govax`'s other console tests were rewritten with
  subtask 5 (the readline tests removed, the pipe's kept). Two test
  fixes on the way: the pseudo-terminal harness's `expect` gave up when
  govax ended before its last output had been read (`drained`), and
  `TestMultiuserKeys` passed only after the audit tests had registered
  the keys' validators (`reserveConfigKeys`). The survey's S.4 was wrong
  about Home at DCL's prompt (A17), which reopens the review's question
  5 ("Where things stand").
- 2026-12-07: the author's decision on the review's question 5, put
  back after subtask 6: VMS's behavior stays. An escape sequence that is
  no editing key makes DCL write its prompt and the line again (A17); no
  sequence is dropped at DCL's prompt.
- 2026-12-07: subtask 7, the documents, and the phase closed.
  USERS-GUIDE.md's Control keys, Ctrl/T, and Line editing describe one
  terminal for both modes: the keys' echoes (`Interrupt`, `Exit`),
  Ctrl/Z at `$`, the second Ctrl/Y in single-user only, recall at each
  prompt and in a program's read, Home and End as VMS's DCL takes them
  (A17), SET TERMINAL's characteristics, and input that isn't a terminal
  and the one-shot command (D.10); the first session's histories, SET
  TERMINAL's section, and RECALL's subprocess note (a subprocess's
  recalled command is editable now, checked at a pseudo-terminal) with
  them. HELP KEYS and HELP SET CONTROL and SET TERMINAL likewise, the
  help library rebuilt. VAX-VMS-INTERNALS.md's 8.5, 8.8, and 8.9: the
  console driven, process 1's driven reads, the input that isn't a
  terminal, the output through the driver. DEVIATIONS.md's key items
  marked resolved in place where the driver did them. PLAN.md's index,
  a note on Phase 118's summary, and a summary of this phase.
- 2026-12-07: the author's hands-on checks ("Hands-on checks by the
  author", with subtask 5's one-shot command at a terminal, the same with
  its output redirected, and `govax < script`) ran as expected on macOS
  and Windows.
- 2026-12-09: a bug found after the phase. At a terminal, single-user
  govax's SHOW DEVICE listed TTA0: twice, one record owned by [SYSTEM]
  and one by [0,0]. Subtask 3's driven console entered its Terminal
  before STARTUP.COM ran, and the Terminal's characteristics made a
  device record for TTA0 (`Terminal.record`). STARTUP.COM's
  DEFINE/DEVICE then added a second record that hid the first. Input
  that isn't a terminal makes no driven console, which is why no test
  saw it. DEFINE/DEVICE of a device already in the table now changes
  it in place (`DeviceTable.Redefine`, which now gives a well-known
  device its geometry as `Define` does), so the table has one record
  per name (`TestDefineDeviceAgainIsOneRecord`,
  `TestRedefineKnownDevice`). Checked at a pseudo-terminal: one TTA0:,
  owner [SYSTEM], its width the window's.
