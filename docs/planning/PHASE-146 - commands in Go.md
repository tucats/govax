# Phase 146 — Multiuser: commands in Go

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 146 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, including the system loop of Phase 145, checks each requirement
below against it, settles the open questions, and rewrites the
requirements and subtasks as the phase's decisions before any other work
starts.

## Goal

A long DCL command does not stop the other users. Commands that loop over
files or blocks give the machine up between operations; commands whose
work is pure computation run it with the machine given up; and the time
that any command holds the machine is measured and bounded. Every command
that reads or changes the machine or the host is classed and gated, so
that an ordinary user cannot reach what only the operator should.

## Starting point

- **A DCL command is Go**, run on its process's interpreter goroutine
  while the engine is stopped in that process's shim. Nothing else runs
  until it returns (Phase 141, section A.5).
- **Between commands, DCL yields**, so a procedure of short commands
  shares the machine well.
- **The system loop** (Phase 145) runs the machine whatever a session is
  doing, and takes a wake-up from offloaded work.
- **The compilers reach files only through an opener** that the command
  supplies (for example `fortranIncludes`), and the PL/I compiler knows
  nothing of the machine.
- **The host gate** (`vax.host.sysprv`, `corevms/hostaccess.go`), and the
  host programs, EDIT and SPAWN/HOST (`dclcmd/edit.go`,
  `dclshell/spawnhost.go`).
- **Settings** are the govax process's: SET PROMPT and SET EDITOR write
  the configuration for everyone (finding 12).

## Governing decisions (Phase 141)

- **Decision 7, commands in Go.** Nothing shared gains a lock. Instead:
  yield points between whole RMS operations (`Context.Yield`);
  offloading of pure computation, the process waiting as for I/O while a
  goroutine computes, with file access through an opener that takes the
  baton for each RMS call; and waits in the scheduler for reads and full
  output queues. Offloading is off on the instruction-count clock.
- **Decision 11, the host.** In multiuser mode, host files need SYSPRV
  whatever `vax.host.sysprv` specifies; SPAWN/HOST is refused on a remote
  terminal; EDIT on a remote terminal is for accounts with SYSPRV (Phase
  147 provides it); writing govax's configuration is the operator's.

## Requirements (proposed; subtask 1 settles them)

1. **Measurements.** Each command in the first two rows of A.5's table,
   on large inputs, with the time that it holds the machine; the list of
   those over a threshold (proposed: 50 ms).
2. **Yield points** in the file commands (COPY, BACKUP, DIRECTORY,
   DELETE, PURGE, SEARCH, DUMP, TYPE, and the others that the
   measurements name), each between two whole RMS operations.
3. **Offloading** for the compilers and LINK, as the measurements
   choose: a new yield kind, the process's wait, and the opener that
   takes the baton back for each file.
4. **Session I/O for commands** (finding 13): `Context.ReadReply`, the
   pager's screen size, and echo control through the session's Terminal,
   not the host's.
5. **The audit** (finding 11): every verb and qualifier in `console.dcl`
   that reads or changes the machine, classed as the operator's,
   privileged, or open, and gated to match.
6. **Decision 11's refusals** and the forced host gate.
7. **Settings**: which SET commands write govax's configuration, and that
   only the operator's session may; the prompt and the recall buffer per
   session (finding 17).
8. **SPAWN/HOST/NOWAIT** noticed by the system loop (finding 22).
9. **Fairness**: one user's long compile and another's short commands,
   with the second user's delay bounded.

## Subtasks

1. **Survey.** Read the command dispatch (`console/dispatch.go`,
   `console/cmdcontext.go`), the yields of `subcli.go`, and the system
   loop. Settle the open questions. Rewrite the requirements as decisions.
   The author reviews the result.
2. **Measure**, and record the table in this doc.
3. **`Context.Yield`** and the yield points.
4. **Offloading**, for one compiler first, then the others that the
   measurements name.
5. **Session I/O for commands.**
6. **The audit**, as a table in this doc, and the gates.
7. **The host refusals and the forced gate.**
8. **Settings per session**, and the operator's configuration.
9. **SPAWN/HOST/NOWAIT in the system loop.**
10. **The fairness test.**
11. **Documents.** USERS-GUIDE.md (which commands an ordinary user may give in
    multiuser mode, and why), VAX-VMS-INTERNALS.md (yields and
    offloading), and DEVIATIONS.md. Each follows
    `docs/planning/STYLE-GUIDE.md`.

## Tests

- A yield point taken in the middle of a large COPY, with another user's
  command completing meanwhile.
- An offloaded compile that INCLUDEs a file, with the file read through
  the opener while another process runs.
- Each gate of the audit, for the operator and for an ordinary user.
- Every existing oracle unchanged on the instruction-count clock.
- `go test -race` on every package that offloads.

## Open questions for the survey

1. What threshold makes a command long enough to need a yield or an
   offload?
2. Can an offloaded compile be interrupted by Ctrl/Y, and how does the
   computation stop?
3. Which of the console's machine commands are harmless for an ordinary
   user (SHOW of the machine's state, say), and which reveal another
   user's data?
4. Should the yield points also apply in single-user mode, where they
   would let `SPAWN/NOWAIT` processes run during a long command? Proposed:
   yes, if no oracle moves.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- Responsiveness as a person sees it: typing commands in one session while another runs a long compile or COPY.

## Out of scope

- Locks on shared structures (rejected by Decision 7).
- EDIT through a pseudo-terminal (Phase 147).
- The debugger's commands (Phase 149).

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
