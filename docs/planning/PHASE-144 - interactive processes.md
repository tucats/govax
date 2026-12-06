# Phase 144 — Multiuser: interactive processes

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 144 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, including what Phase 143 delivered, checks each requirement below
against it and against the manuals, settles the open questions, and
rewrites the requirements and subtasks as the phase's decisions before any
other work starts.

## Goal

A user logs in on a terminal and receives an interactive process of their
own, as VMS's job controller and LOGINOUT provide one. The process has
the account's identity, privileges, quotas, and home directory; it runs
SYS$SYLOGIN and the account's login procedure; and its DCL reads commands
from its terminal, edited by the line editor of Phase 143. LOGOUT ends the
process and frees the terminal. A lost line deletes the process and its
subprocesses. SHOW USERS lists the users.

All of it is tested on virtual lines. At this phase's end, the classic
console is still process 1 and still lends the CPU between its commands;
Phase 145 replaces that arrangement with the system loop.

## Starting point

- **Batch jobs are interactive logins with a file for a terminal.** The
  job controller creates a detached LOGINOUT process for a batch job
  (`corevms/batch.go`, `dclshell/dclbatch.go`), logged in by `BeginLogin`
  and `LogIn` (`corevms/login.go`), with SYS$LOGIN, the default
  directory, the login procedures, and LOGOUT's report.
- **A whole DCL runs in any process** (`dclshell/subcli.go`), on a
  goroutine of its own that takes turns with the engine.
- **Terminals** (Phase 141): a Terminal per device on a Line, its own
  read queue, an owner job (`Terminal.Attached`), interrupt keys noted on
  it, and a key that no AST takes left pending for the session's command
  interpreter (`Terminal.TakeInterrupt`).
- **Line editing** (Phase 143): `internal/ttline`, the active read, the
  output queue, and DCL's recall buffer.
- **Accounts** (`internal/uaf`): MAXJOBS, MAXACCTJOBS, PRCLM, LGICMD, the
  flags, and Argon2id password checks.

## Governing decisions (Phase 141)

- **Decision 4**, in part: interactive processes are created by the job
  controller, process 1, which already creates batch jobs.
- **Decision 5**: terminals are `TTcu:`, eight units to a controller,
  made at boot for the configured number of users, and a login takes the
  lowest free unit.
- **Decision 6**: authentication happens before the process exists. This
  phase starts from a `Login` that is already begun; Phase 147 does the
  checking at the connection.
- **Decision 14**: a lost connection deletes its process tree, with
  SS$_HANGUP as the final status. STOP/ID of a session's process hangs up
  its line.
- **Decision 16**: a remote login is interactive and remote
  (`PRC$M_INTER`, `JPI$_MODE`, the INTERACTIVE and REMOTE identifiers).
  Its process name is the username, or the terminal's name when that name
  is taken in the group. Both are unconfirmed, and no probe can settle
  them: the author's simh VAX permits one login, so they rest on the
  manuals' examples.

## Sources

- *VAX/VMS Internals and Data Structures*, chapter 23: unsolicited input
  and the job controller (23.1), LOGINOUT for interactive jobs (23.2.1),
  logout (23.2.3); chapter 22 for process deletion.
- The *Guide to System Security*: login classes and the identifiers.
- The *DCL Dictionary*: LOGOUT, SHOW USERS, `F$MODE`, `F$GETJPI`.
- The probes of Phase 141 ("Probes"), for the texts of a login and a
  logout at the console. A login at another terminal is settled from the
  manuals' examples, since the author's simh VAX permits one login.

## Requirements (proposed; subtask 1 settles them)

1. **Starting a session.** `System.StartInteractive` takes a Terminal and
   a begun `Login`, and the job controller creates a detached process
   running LOGINOUT on that terminal. The batch job's path and this one
   share one function for what they have in common.
2. **The CLI's interactive start.** The welcome and last-login lines,
   SYS$LOGIN and the default directory, SYS$SYLOGIN and the account's
   login procedure, then commands from the terminal. The prompt belongs to
   the session (SET PROMPT changes it for that Shell only).
3. **Interrupt keys.** A Ctrl/Y or Ctrl/C that no AST accepts reaches the
   session's DCL, which acts on it as process 1's DCL does today.
4. **Limits.** A login is refused, with a message, when the user limit,
   the account's MAXJOBS or MAXACCTJOBS, the process table, or the S0
   pool (finding 19) is full.
5. **Logout.** LOGOUT's report, the process deleted, and the Terminal
   freed for the next login.
6. **Hang-up.** The line's end deletes the process tree with SS$_HANGUP.
   Reads and output on the terminal end.
7. **Attributes.** `PRC$M_INTER`, `JPI$_MODE`, `F$MODE()`, the rights
   identifiers, `JPI$_TERMINAL`, and the process name come from the
   process's own login and terminal (finding 23).
8. **SHOW USERS**, in the form VMS 7.1 and 7.3 display it.
9. **The test harness**, `internal/multitest`: a booted system with N
   virtual lines and a script for each, each line fed when the machine is
   idle, so that runs are deterministic.

## Subtasks

1. **Survey.** Read the batch job's path, `login.go`, `subcli.go`, and
   what Phases 141 and 143 left. Decide where terminal units are made
   (at boot, or on demand) and where the user limit lives until Phase
   145's configuration keys exist. Settle the open questions. Rewrite the
   requirements as decisions, with unconfirmed rules marked. The author
   reviews the result.
2. **The test harness.** `internal/multitest`, first, so that every later
   subtask is tested through it: N virtual lines, scripts, the machine
   stepped while any process is computable, and a transcript per line.
3. **`StartInteractive`.** The detached LOGINOUT process on a Terminal,
   the terminal units, and the path shared with batch jobs.
4. **The CLI's interactive start.** The login lines, the login
   procedures, commands from the terminal through the line editor, and
   the session's prompt.
5. **Interrupt keys in the session.** The pending key of Phase 141,
   subtask 6, taken by the session's DCL: the Ctrl/Y level, Ctrl/C, and
   SET NOCONTROL.
6. **Limits**, each with its message and a test.
7. **Logout**, and the Terminal freed.
8. **Hang-up**, and STOP/ID hanging up the line.
9. **The process's interactive attributes**, and the process name.
10. **SHOW USERS.**
11. **Documents.** VAX-VMS-INTERNALS.md (interactive jobs), USERS-GUIDE.md
    (SHOW USERS, LOGOUT at a remote terminal), HELP, and DEVIATIONS.md for
    each unconfirmed rule. Each follows `docs/planning/STYLE-GUIDE.md`.

## Tests

- Two users on virtual lines, with the classic console still process 1:
  each logs in, runs commands, and logs out, in interleaved order.
- A user who computes while another types: the typing user's prompt
  comes back within a bounded number of instructions.
- Each refusal of requirement 4.
- A hang-up in the middle of a command, and in the middle of an image's
  `$QIO` read; the process tree is gone afterward.
- `go test -race` on the harness.

## Probes

The author's simh VAX permits one login at a time (Phase 141, "Probes"),
so this phase's rules come from two places.

**From one console session on VMS:** the text from a login to the first
prompt, and LOGOUT's text; SHOW USERS with one user; `F$MODE()` and
`F$GETJPI` of TERMINAL, MODE, and the rights at the console.

**From the manuals' examples only:** a login at a terminal that is not the
console; a second login of the same account and its process name
(Decision 16); a login refused by MAXJOBS or MAXACCTJOBS; `F$MODE()`,
`F$GETJPI`, and the identifiers of a remote, interactive login; what a
process receives when its terminal hangs up. The survey (subtask 1) finds
each example, cites it in this doc, and marks the rule "from the manuals'
examples". Where no example settles a rule, govax makes a reasonable
choice and logs it as unconfirmed. Each such rule is listed in
DEVIATIONS.md.

## Open questions for the survey

1. Is a terminal unit made when a user logs in, or are all units made at
   boot (Decision 5 says at boot)? What does SHOW DEVICE list for an
   unused unit?
2. How is the welcome text chosen (SYS$WELCOME, if defined, and the
   system's version line otherwise)?
3. Which part of `LogIn` is LOGINOUT's and which is DCL's, now that a
   process other than process 1 logs in interactively?
4. What does the session's DCL do with the classic console's commands
   that only process 1 may give (`processOneCommands`) until Phase 146's
   audit? Proposed: refuse them, as a subprocess already does.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- The look of a login and LOGOUT on a virtual line's transcript, compared with what the author remembers of VMS, where the manuals' examples leave doubt.

## Out of scope

- The SSH connection and the password check (Phase 147).
- The system loop and the console as a session (Phase 145).
- SHOW USERS/FULL and broadcasts to a user's terminal (Phase 150).

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements. The test harness moved to subtask 2,
  so that the later subtasks are tested through it.
- **2026-12-05** — The author's simh VAX has no VMS license and permits
  one login at a time. The probes are split into what one console session
  can settle and what rests on the manuals' examples (Phase 141,
  "Probes").
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
