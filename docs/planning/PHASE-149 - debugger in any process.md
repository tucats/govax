# Phase 149 — Multiuser: the debugger in any process

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 149 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, classes every debugger command, settles the open questions, and
rewrites the requirements and subtasks as the phase's decisions before any
other work starts.

This phase needs the multiuser mode of Phase 145. It does not depend on
Phases 148 or 150.

## Goal

DEBUG works for any user, in any process, on that user's own image, as
the VMS debugger does: its own session, eventpoints, and modes; EXAMINE
and DEPOSIT with the process's own access; STEP, GO, and breakpoints that
stop only that process while the others run. What works the machine as a
whole moves to a separate command, `SYSDEBUG`, which needs CMKRNL and is
given at the console. In single-user govax, no debugger script breaks.

## Starting point

- **One debugger, the machine's** (`internal/debugger`), reaching the
  machine through `machine/export.go`. DEBUG, ASM, GO, CALL, STEP, and
  breakpoints are process 1's (`processOneCommands`, `VAX_NOTSUBPROC`).
  EXAMINE and DEPOSIT reach any memory, including the kernel's (finding
  10).
- **Breakpoints, tracepoints, and watchpoints act only while process 1
  runs** (`Machine.RunningProcessOne`).
- **The debugger's output is held to VMS's logs** by
  `TestDebuggerSessionOracle`.
- **In multiuser mode, DEBUG is refused** (Phase 145).

## Governing decisions (Phase 141)

- **Decision 12, the debugger split in two.** DEBUG (and RUN/DEBUG, and
  an image linked /DEBUG) debugs the image in the process that asked, in
  any process: its own session, eventpoints, and modes; EXAMINE and
  DEPOSIT with the process's own access, in user mode; STEP, GO, and
  breakpoints its own, the other processes running meanwhile. Physical
  and system memory, page table entries, the PSL and the privileged
  registers, another process's context, the interactive assembler writing
  into the kernel, INITIALIZE, GO and CALL of bare addresses, SET QUANTUM,
  and freezing the scheduler move to `SYSDEBUG`, which needs CMKRNL and is
  given at the console (the review, question 3).
- **The review, question 10**: SSH (Phase 147) comes before this phase.

## Requirements (proposed; subtask 1 settles them)

1. **A classification** of every debugger command as the program's or the
   machine's.
2. **A debugger session per process**, in that process's DCL, its state
   moved off the one `Debugger`.
3. **Running under the debugger** by the process's own trace and
   breakpoint faults, with the scheduler not frozen.
4. **Memory access with the process's protection**: an EXAMINE of memory
   that the image cannot read fails as it would in the image.
5. **`SYSDEBUG`**: the machine's commands, CMKRNL, the console only, and
   a stated effect on the other processes while it holds the machine.
6. **Compatibility**: `TestDebuggerSessionOracle` holds throughout, and
   single-user DEBUG keeps the machine's commands, through an alias or a
   mode that subtask 1 chooses.

## Subtasks

1. **Survey.** Read `internal/debugger`, `debug.dcl`, and
   `machine/export.go`. Class every command and qualifier in a table in
   this doc. Choose how single-user DEBUG keeps the machine's commands.
   Settle the open questions. The author reviews the result.
2. **A session per process**, with the existing single-user behavior
   kept.
3. **Running under the debugger** with the scheduler running.
4. **Memory access with the process's protection.**
5. **`SYSDEBUG`**: the verb, the privilege check, the commands moved, and
   the effect on other processes.
6. **Multiuser tests**: two users debugging two images at once on
   virtual lines; a third user unaffected.
7. **Documents.** USERS-GUIDE.md (DEBUG in multiuser mode, SYSDEBUG), HELP for
   both, and the debugger's section in VAX-VMS-INTERNALS.md. Each follows
   `docs/planning/STYLE-GUIDE.md`.

## Tests

- `TestDebuggerSessionOracle` and every debugger test unchanged.
- An ordinary user's EXAMINE of system space fails; the operator's
  SYSDEBUG EXAMINE of the same address succeeds.
- A breakpoint in one user's image stops only that process.

## Open questions for the survey

1. In single-user govax, is the machine's half reached through DEBUG as
   today, through SYSDEBUG as an alias, or both? Proposed: both, so that
   no script breaks and the new verb works everywhere.
2. What does SYSDEBUG do to the other processes while it holds the
   machine: freeze them, or let them run between its commands?
3. Does the interactive assembler (ASM) belong wholly to SYSDEBUG?

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- DEBUG in an SSH session on a program of the user's own, with another session running meanwhile; SYSDEBUG at the console.

## Out of scope

- A debugger for another user's process (VMS's SET PROCESS in the
  debugger), unless the survey finds it small.

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
