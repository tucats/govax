# Phase 143 — Multiuser: the terminal driver's line editing

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 143 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and against the manuals,
settles the open questions, and rewrites the requirements and subtasks as
the phase's decisions before any other work starts.

## Goal

govax becomes its own terminal driver for every terminal that is not the
single-user console. A read of such a terminal, whether DCL's prompt, an
image's `$QIO`, an RMS `$GET`, or LIB$GET_INPUT, is edited as VMS edits it:
echo, the line-editing keys, insert and overstrike, and command recall.
What is written to the terminal goes through an output queue that never
blocks the machine, with Ctrl/S, Ctrl/Q, and Ctrl/O obeyed. All of it is
tested on virtual lines, key by key.

Without `--multiuser`, nothing an oracle sees moves: the single-user
console keeps readline (Phase 141, Question 7). The Windows console's
program reads are the first real user of the new editor.

## Starting point

What Phase 141 left, and what this phase builds on:

- **Terminals on lines.** `corevms.Terminal` (`termobj.go`) talks to a
  `corevms.Line` (`line.go`): keys, output, size, type, hang-up, and a
  wake-up. `VirtualLine` is the scripted line for tests. Each Terminal has
  its own input buffer and read queue (`terminal.go`).
- **Output is still a direct write.** `Terminal.write` writes to the line
  at once. A slow or held line would hold the machine (Phase 141, A.3
  finding 5).
- **Nothing reads a line's size or type yet.**
- **SET TERMINAL exists** (`internal/dclcmd/terminal.go`,
  `corevms/ttsettings.go`), with qualifiers for `/ECHO`, `/WIDTH`,
  `/PAGE`, `/LINE_EDITING`, `/INSERT`, and the rest of the
  characteristics, kept in the device record. Nothing obeys them when a
  line is read.
- **There is no RECALL command.** The console's recall is readline's,
  saved per account in a history file (`cmd/govax/history.go`; finding
  17).
- **A partial line discipline exists** for the Windows console
  (`cmd/govax/linediscipline.go`): echo, DEL, Ctrl/U, Ctrl/Z, Ctrl/C, and
  Ctrl/Y.

## Governing decisions (Phase 141)

- **Decision 8, govax's own line editor, `internal/ttline`.** A leaf
  package: a state machine from keys to an edited line and the bytes to
  echo, with no goroutines and no I/O. The Terminal runs it under its own
  lock, on the connection's goroutine, only while a read is active. Keys
  typed with no read wait in the type-ahead unechoed and are edited when a
  read takes them. Ctrl/C, Ctrl/Y, Ctrl/O, Ctrl/S, Ctrl/Q, and Ctrl/T act
  at once, read or no read. DCL's recall buffer is the session's own, in
  memory.
- **Decision 2, the mode.** Groundwork is tested on virtual lines, on the
  instruction-count clock.
- **The rule for connection goroutines** (Part C): a connection's
  goroutine touches a Terminal's queues, under its lock, and raises the
  wake-up. It calls nothing else. `go test -race` runs on every package
  that has such goroutines.

## Sources

- The *OpenVMS User's Manual* (`OVMS_731_USERS.pdf`): the line-editing
  keys and command recall.
- The OpenVMS 7.3-1 *DCL Dictionary*: RECALL, SET TERMINAL, SHOW
  TERMINAL.
- The *OpenVMS I/O User's Reference Manual*, the terminal driver chapter:
  read function modifiers, terminator masks, type-ahead, and output
  flow control.
- *VAX/VMS Internals and Data Structures*, for the terminal driver's
  structure where it bears on order and waiting.
- Phase 141, section A.6, for the list of keys that this plan starts from.

## Requirements (proposed; subtask 1 settles them)

1. **The editor.** `internal/ttline` turns each key into a change to the
   line and the bytes to echo. It handles the keys of A.6: DEL; Ctrl/A
   (insert and overstrike); Ctrl/B and the up arrow, and the down arrow
   (recall); Ctrl/D and the left arrow, Ctrl/F and the right arrow;
   Ctrl/H and Ctrl/E (start and end of line); Ctrl/J (erase word);
   Ctrl/U (erase to start); Ctrl/X (discard type-ahead and line); Ctrl/R
   (redisplay). Arrow keys arrive as escape sequences; both the CSI and
   the SS3 forms are accepted.
2. **The read.** A read on a Terminal has a prompt, a maximum length, a
   terminator set, an echo setting, and a recall buffer (DCL's reads
   only). Type-ahead is taken first. The read ends at a terminator, at
   the maximum length, at Ctrl/Z, or at a hang-up.
3. **`$QIO` modifiers.** `IO$M_NOECHO`, `IO$M_NOFILTR`, `IO$M_PURGE`,
   `IO$M_TIMED`, and terminator masks map onto the read. The survey lists
   any other modifier that the terminal driver already accepts and
   decides whether it bears on editing.
4. **Output.** Each Terminal has an output queue that its line drains.
   Above a high-water mark the writer waits in the scheduler, as a
   subprocess's DCL already waits for a full mailbox. Carriage control
   stays as it is now. Ctrl/S holds the queue, Ctrl/Q releases it, and
   Ctrl/O discards output until it is typed again.
5. **SET TERMINAL is obeyed** for `/ECHO`, `/WIDTH` and line wrapping,
   `/LINE_EDITING`, `/INSERT` or `/OVERSTRIKE`, and `/TYPE_AHEAD`. A
   Terminal's width and page length start from its line's size when the
   line reports one.
6. **Recall and RECALL.** Each DCL session keeps its recall buffer in
   memory. RECALL supports `/ALL`, `/ERASE`, a number, and a string
   prefix, as the DCL Dictionary describes.
7. **The Windows console.** `lineDiscipline` is replaced by `ttline` for
   program reads, with no visible change other than the keys gained.

## Subtasks

1. **Survey.** Read the terminal code as it stands (`terminal.go`,
   `ttdriver.go`, `termobj.go`, `line.go`, `ttsettings.go`,
   `linediscipline.go`). Check each key and its echo against the User's
   Manual, and each `$QIO` modifier against the I/O User's Reference
   Manual. Settle the open questions below. Rewrite the requirements as
   this phase's decisions, with the rules that no manual settles marked
   unconfirmed. The author reviews the result.
2. **`internal/ttline`, the editor.** The state machine, insert and
   overstrike, cursor motion, erasing, and redisplay, with a table-driven
   test for each key: the line before, the key, the line after, and the
   echo. No goroutines, no I/O.
3. **Recall.** The editor's recall, over a buffer that its caller
   supplies. DCL's per-session buffer, and the RECALL command with its
   qualifiers, in the grammar and in HELP.
4. **The active read on a Terminal.** The Terminal gains its lock and its
   type-ahead. The line's keys are edited on the line's goroutine while a
   read is active. Each of the read paths (DCL, `$QIO`, RMS `$GET`,
   LIB$GET_INPUT) goes through it, with the `$QIO` modifiers mapped. The
   interrupt keys keep the behavior of Phase 141, subtask 6.
5. **The output queue and flow control.** The queue, its high and low
   water marks, the writer's wait in the scheduler, Ctrl/S and Ctrl/Q,
   and Ctrl/O. The echo of a read is never held behind the queue.
6. **SET TERMINAL obeyed**, and the width and page from the line's size.
   SHOW TERMINAL, if it lands here, or noted for Phase 150.
7. **The Windows console.** `lineDiscipline` replaced by `ttline`. Its
   tests stay; the Windows build is checked by cross-compiling.
8. **Probe.** A session captured on VMS at the console, with the echo of
   each key in insert and overstrike mode, at the end and in the middle of
   a line, with recall, Ctrl/O, Ctrl/T, and Ctrl/X. Its output is replayed
   on a virtual line as an oracle test. One console session is enough for
   this probe, so it can run on the author's unlicensed simh VAX, which
   permits one login (Phase 141, "Probes"). The capture must record the
   bytes that the terminal receives, not the screen that they produce.
9. **Documents.** VAX-VMS-INTERNALS.md (the terminal driver's editing and
   output queue), MANUAL.md (the line-editing keys, RECALL, the SET
   TERMINAL qualifiers that now take effect), and HELP. Each follows
   `docs/planning/STYLE-GUIDE.md`.

## Tests

- Every key, in both modes, by table (subtask 2).
- Reads on virtual lines: type-ahead taken first, a terminator mask, a
  timed read, a no-echo read, a purge, a hang-up in the middle of a line.
- Two terminals at once: an edited read on one while the other's output
  is held by Ctrl/S, the machine running meanwhile.
- `go test -race` on corevms and on every package that feeds a line.

## Open questions for the survey

1. How many lines does DCL's recall buffer keep on VMS 7.1 and 7.3? The
   DCL Dictionary's RECALL entry should say.
2. What are the type-ahead buffer's size and its behavior when it is full
   (the SYSGEN parameters TTY_TYPAHDSZ and TTY_ALTYPAHD)?
3. What are the output queue's water marks? Proposed: values that keep a
   writer from running far ahead of a slow line, chosen by measurement and
   logged as govax's choice.
4. Does the editor run for the single-user console's program reads on
   Unix too, or only on Windows? Proposed: only on Windows, where a
   partial discipline already runs, so that the Unix console's behavior
   stays as it is until the close-out decides Question 7.
5. Where does Ctrl/T's status line come from? Proposed: Phase 150 writes
   it; this phase only makes the key act at once and calls a hook.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- Line editing at a real terminal emulator (macOS Terminal, iTerm2, or xterm): each key's effect on screen in insert and overstrike mode, the arrow keys, and recall.
- Ctrl/S and Ctrl/Q holding and releasing a long TYPE, and Ctrl/O discarding it.
- The Windows console's program reads after `lineDiscipline` is replaced (subtask 7), which this machine cannot run.

## Out of scope

- Broadcast messages arriving in the middle of a line (Phase 150), beyond
  leaving the editor able to redisplay the line after one.
- The single-user console's prompt, which keeps readline.
- An editor for files (future work, Phase 141).

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements.
- **2026-12-05** — The probe (subtask 8) needs only the console, so the
  one-login limit of the author's simh VAX (Phase 141, "Probes") does not
  affect it.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
