# Phase 152 — One footing for both modes

**Status:** planned 2026-12-07, from Phase 151's subtask 8; the plan
reviewed by the author the same day ("The review").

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
   questions. The author reviews the result.
2. **Process 1 reads `OPA0:` through the driver.** A driver read for
   process 1's DCL in single-user, during which the machine runs the
   other processes; `$`, `_$`, `DBG>`, `ASM>`, INQUIRE, and READ use it.
3. **The host terminal as a driven line in single-user** (D.1, D.6).
   `hostKeyLine` at an interactive single-user console; raw mode for the
   session; the pump's keys to the driver.
4. **Recall and the history files** (D.3).
5. **Removing readline** and the code only it needed: `attentionStdin`'s
   prompt parts, `promptKeys`, `promptOutput`, `linediscipline`, the
   module's dependency. `go mod tidy`.
6. **Tests**: `cmd/govax`'s console tests rewritten to the driver's
   echo; an end-to-end test of single-user at a pseudo-terminal
   (`internal/hostpty`), typing the editing keys, recall across the three
   prompts, Ctrl/C and Ctrl/Y at the prompt and in an image, a
   broadcast while a line is typed, and SET TERMINAL/WIDTH.
7. **Documents**: USERS-GUIDE.md's chapters on the console and its keys
   (one description for both modes), HELP's keys, VAX-VMS-INTERNALS.md,
   DEVIATIONS.md, PLAN.md.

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

Planned and reviewed 2026-12-07. Next: the survey.

## Progress log

- 2026-12-07: planned, from Phase 151's subtask 8 and the author's
  decision there. The first look is a reading of `cmd/govax`'s terminal
  code against the multiuser console's.
- 2026-12-07: the author's review ("The review"): the terminal alone,
  readline's extra keys removed with every reference to them, and this
  phase and 153 before Phase 151's documents.
