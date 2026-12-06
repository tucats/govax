# Phase 145 — Multiuser: the system loop

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 145 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, including what Phases 143 and 144 delivered, checks each
requirement below against it, settles the open questions, and rewrites the
requirements and subtasks as the phase's decisions before any other work
starts.

## Goal

`govax --multiuser` starts a system that runs on its own. Once the system
has booted, the main goroutine runs a loop that steps the engine while any
process is computable and otherwise waits for a wake-up or the next timer.
No session drives the machine, so no session's waiting can stop it.
Process 1 becomes the job controller, `JOB_CONTROL`. The operator's
session is an interactive process on `OPA0:`, the host terminal, like any
other user's. Logging out at the console shuts the system down after a
question. There is no network listener yet (Phase 147).

## Starting point

- **The wake-up** (Phase 141): `System.Wake` is a one-slot channel. Lines
  call it when keys arrive, and so does an interrupt key. The idle wait
  for a key (`waitForTerminalInput`) selects on it beside its 1 ms poll.
- **The console's name** (Phase 141): `Machine.SetConsoleDevice` names
  the console's Terminal and process-permanent names. STARTUP.COM still
  defines the device record as `tta0` (carried forward from Phase 141).
- **The host terminal as a line** (Phase 141): `hostLine` in cmd/govax,
  over `attentionStdin` and `promptOutput`; the console's Terminal uses it
  for its size, type, hang-up, and wake-up.
- **The line editor** (Phase 143) and **interactive processes** (Phase
  144), with `StartInteractive` and the multiuser test harness.
- **Today's turn-taking.** Process 1's DCL lends the CPU between its
  commands and while its prompt waits (`dclshell/dcllend.go`,
  `readCommandLine` in `cmd/govax/main.go`). In the debugger's prompt,
  INQUIRE, the pager, and EDIT, nobody runs (finding 1).

## Governing decisions (Phase 141)

- **Decision 3, the system loop.** The main goroutine steps the engine
  while any process is computable, and otherwise waits on one wake-up
  channel and the next timer, as the null process's time. Connections'
  goroutines raise the wake-up; they never touch the machine. The baton
  (one of the loop and the interpreters' goroutines runs at a time)
  stays.
- **Decision 4, process 1 and the console.** Process 1 boots the system
  as today, then becomes `JOB_CONTROL`: it creates interactive processes,
  owns what is the system's, never logs out, and hibernates. The
  operator's session is an interactive process on `OPA0:`, logged in as
  `--user`'s account.
- **Decision 9**: the scheduling rules do not change; the host's clock is
  always on in multiuser mode.
- **Decision 13, shutting down**: LOGOUT or the end of input at the
  console asks "This will shut down the system and log out *n* users.
  Shut down? (Y or N) [N]", then the existing question about batch jobs.
  SIGTERM and SIGHUP shut down without asking. Ctrl/Y at the console is
  an interrupt for the operator's process.
- **Decision 15, configuration**: `--multiuser [address:]port`, and the
  keys `vax.multiuser.maxusers` (default 8), `vax.multiuser.address`
  (default the loopback), `vax.multiuser.hostkey`, and
  `vax.multiuser.idle`.

## Requirements (proposed; subtask 1 settles them)

1. **Wake-ups.** The idle loop waits on the wake-up and the next timer
   instead of polling. Host programs' ends and offloaded commands' ends
   (Phase 146) raise it. On the instruction-count clock, behavior is
   unchanged.
2. **`Machine.RunSystem`**, the loop of Decision 3, with the job
   controller's and the queue manager's polls in it.
3. **Process 1's role.** After boot it is named `JOB_CONTROL`,
   hibernates, and owns the system's resources. Its DCL no longer reads
   the host terminal.
4. **The console session.** An interactive process on `OPA0:`, created
   as soon as the system is up, logged in as `--user`'s account, its
   password asked at the terminal as today. The host terminal is its
   Line, edited by the line editor. STARTUP.COM defines the console's
   device record by mode (TTA0 or OPA0).
5. **The command line and configuration.** `--multiuser` is parsed, the
   keys of Decision 15 are added to `cmd/govax/audit.go`'s `configKeys`
   with validators and documented under HELP CONFIGURATION KEYS, the
   host clock is forced, run limits and one-shot commands are refused,
   and the user limit is checked against what fits at boot (finding 19).
6. **Refusals.** Once the system is up, INITIALIZE/VAX, INITIALIZE/MEMORY,
   VMINIT, DEBUG, and the machine's commands are refused with a message
   that says why (DEBUG returns in Phase 149).
7. **Shutdown**, as Decision 13 describes, by LOGOUT, by end of input,
   and by signal, with batch jobs executing.
8. **Reports.** `--stats` and SHOW SYSTEM with many sessions.

## Subtasks

1. **Survey.** Read the idle loop (`corevms/idle.go`), lending
   (`dcllend.go`), `readCommandLine`, the boot sequence, and what Phases
   143 and 144 left. Decide how the loop and the existing single-user
   paths share code, so that single-user govax is unchanged. Settle the
   open questions. Rewrite the requirements as decisions. The author
   reviews the result.
2. **Wake-ups and the idle wait.** One wait on the wake-up and the next
   timer; the sources of requirement 1; a test on the instruction-count
   clock showing that nothing moves.
3. **`Machine.RunSystem`.** The loop, the baton, and the polls, first
   driven by the test harness with no console.
4. **Process 1 as `JOB_CONTROL`.**
5. **The console session on `OPA0:`**, and STARTUP.COM's device record by
   mode.
6. **`--multiuser` and the configuration keys.**
7. **What is refused once the system is up.**
8. **Shutdown.**
9. **`--stats` and SHOW SYSTEM** with many sessions.
10. **Documents.** VAX-VMS-INTERNALS.md (the system loop, process 1's
    role), USERS-GUIDE.md (`--multiuser` and its keys, the console in
    multiuser mode, shutting down), HELP CONFIGURATION KEYS. Each follows
    `docs/planning/STYLE-GUIDE.md`.

## Tests

- The harness logs users in on virtual lines with no classic console,
  under `RunSystem`.
- `govax --multiuser` with the console alone: boot, a command, LOGOUT,
  the shutdown question, and the exit.
- A signal during a command; a shutdown with a batch job executing.
- Every existing oracle test unchanged.

## Open questions for the survey

1. How does the operator's password prompt work when the console session
   starts after boot rather than before it?
2. What does the operator's session do with the commands that only
   process 1 may give today, before Phase 146's audit? Proposed: the
   operator's session may give them; other sessions may not.
3. Does `--multiuser` with no port (a console-only system) make sense as
   a supported mode, or only as this phase's test configuration?
   Proposed: supported, for testing a multiuser setup locally.
4. What is the exit status of a shutdown by signal?

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- `govax --multiuser` at a real terminal: the operator's login, commands, and the shutdown question at LOGOUT.
- Shutdown by SIGTERM and SIGHUP (closing the terminal window), and Ctrl/Y at the console.
- The console's responsiveness while a batch job computes.

## Out of scope

- The SSH listener (Phase 147).
- Fairness for long commands in Go (Phase 146).
- The debugger in multiuser mode (Phase 149).

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements. Phase 141 carried forward the
  STARTUP.COM device record and the remaining wake-up sources.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
