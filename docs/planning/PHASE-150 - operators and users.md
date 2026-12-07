# Phase 150 — Multiuser: operators and users

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 150 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and against the DCL
Dictionary and the System Services manual, settles the open questions,
and rewrites the requirements and subtasks as the phase's decisions before
any other work starts.

This phase needs the multiuser mode of Phase 145. It does not depend on
Phases 148 or 149.

## Goal

The operator and the users can reach each other. Broadcast messages reach
each user's terminal, including in the middle of a line that is being
typed. REPLY sends messages to users and terminals, and enables terminals
as operator terminals. OPCOM's messages appear on `OPA0:` and on the
terminals that REPLY enables. SET LOGINS limits interactive logins. SHOW
TERMINAL and SHOW USERS/FULL describe any terminal and user. Ctrl/T shows
a status line, and batch jobs' `/NOTIFY` reaches the user's terminal.

## Starting point

- **`$BRKTHRU` writes its message once, to the console**, and the
  operator terminal is the console, enabled for every class
  (`corevms/operator.go`; finding 16). Its permission rules were probed in
  Phase 94.
- **There is no REPLY, SET LOGINS, SET BROADCAST, or SHOW TERMINAL.** SET
  TERMINAL has `/BROADCAST` among its characteristics.
- **SHOW USERS** exists from Phase 144, without `/FULL`. *(Resolved in Phase 144: SHOW USERS has `/FULL`, held to VMS 7.1's output.)*
- **OPCOM's terminal** follows the console's name (Phase 141).
- **The line editor** (Phase 143) can redisplay the line being typed.
- **SET DEBUG's trace reaches `OPA0:` through its driver** (fixed
  2026-12-06, before this phase began: the raw host terminal showed its
  lines with no carriage return, written over a program's output).
  `System.ConsoleMessages` and `drivenState.message`
  (`corevms/consolemsg.go`) put a message on a row of its own, ahead of
  whatever holds the output, and redisplay a line being typed below it;
  `drivenState.onMessage` keeps the next write from writing over it.
  The author checked it at a real terminal (2026-12-06): a FORTRAN
  program's RMS trace readable, its output between the trace lines, and a
  command line partly typed at the console shown again below a burst of
  trace lines, the cursor where typing left off.
  `$BRKTHRU` and OPCOM's messages still go through `writeConsole`, an
  ordinary (forced) write to the writer's own terminal, held while a line
  is being typed; subtasks 2 and 4 may build on this path.
- **Ctrl/T** acts at once and calls a hook (Phase 143), with no status
  line yet.

## Governing decisions (Phase 141)

- **Decision 5**: the console is `OPA0:`, where OPCOM's messages go.
- **Decision 8**: Ctrl/T acts at once, read or no read.
- **Decision 13**: the shutdown notice is a broadcast; this phase makes
  broadcasts reach every terminal.

## Sources

- The OpenVMS 7.3-1 *DCL Dictionary*: REPLY, SET BROADCAST, SET LOGINS,
  SHOW TERMINAL, SHOW USERS, SUBMIT/NOTIFY.
- The VMS *System Services Reference Manual* and VSI's system services
  pages: `$BRKTHRU`.
- The *OpenVMS User's Manual*: Ctrl/T.

## Requirements (proposed; subtask 1 settles them)

1. **`$BRKTHRU`** to one terminal, to a user's terminals, to all users,
   and to every terminal, obeying each terminal's broadcast setting and
   SET BROADCAST's classes. A message arriving in the middle of a line
   being typed is written above the line, and the line is redisplayed.
2. **REPLY**, with `/ALL`, `/USER`, `/TERMINAL`, `/BELL`, `/ENABLE`,
   `/DISABLE`, and `/TO`.
3. **OPCOM's messages** on `OPA0:` and on terminals that REPLY/ENABLE
   names.
4. **SET LOGINS/INTERACTIVE**, and the message for a refused login.
5. **SHOW TERMINAL** of any terminal, and **SHOW USERS/FULL**. *(SHOW USERS/FULL resolved in Phase 144.)*
6. **Ctrl/T's status line.**
7. **`/NOTIFY`** for batch jobs, to the submitting user's terminal.

## Subtasks

1. **Survey.** Read `operator.go`, the Phase 94 probes of `$BRKTHRU`,
   and what Phases 143 to 145 left. Settle the open questions. Rewrite
   the requirements as decisions. The author reviews the result.
2. **`$BRKTHRU` to each kind of target**, and SET BROADCAST.
3. **REPLY.**
4. **OPCOM on `OPA0:` and on enabled terminals.**
5. **SET LOGINS/INTERACTIVE.**
6. **SHOW TERMINAL and SHOW USERS/FULL.** *(SHOW USERS/FULL resolved in Phase 144.)*
7. **Ctrl/T's status line.**
8. **Batch jobs' `/NOTIFY`.**
9. **Probe**, by one user at the console (the author's simh VAX permits
   one login; Phase 141, "Probes"): REPLY to the console's own user and
   terminal, REPLY/ENABLE at the console, a broadcast to oneself sent by a
   subprocess and arriving in the middle of a line being typed, SHOW
   TERMINAL, SHOW USERS/FULL with one user, and Ctrl/T. Its output becomes
   an oracle test. REPLY's messages as another user's terminal displays
   them, and SHOW USERS with several users, rest on the manuals' examples,
   marked so and listed as unconfirmed in DEVIATIONS.md.
10. **Documents.** USERS-GUIDE.md (REPLY, SET BROADCAST, SET LOGINS, SHOW
    TERMINAL, SHOW USERS/FULL, Ctrl/T), HELP, and DEVIATIONS.md. Each
    follows `docs/planning/STYLE-GUIDE.md`.

## Tests

- A broadcast to all users on virtual lines, one of them in the middle of
  typing a line, the line redisplayed intact.
- REPLY/ENABLE on a user's terminal, and an OPCOM message that reaches
  it.
- SET LOGINS/INTERACTIVE=0 refusing a new login, and the operator's
  session unaffected.
- Single-user `$BRKTHRU` unchanged.

## Open questions for the survey

1. What does Ctrl/T's status line contain on VMS 7.1 and 7.3?
2. Does a broadcast to a terminal whose output is held by Ctrl/S wait, or
   is it written anyway?
3. Which privileges does REPLY require for each qualifier?

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- A broadcast or REPLY arriving while the user is typing a line in a real terminal: the message above the line, the line redisplayed.
- Ctrl/T's status line at a real terminal.

## Out of scope

- MAIL and PHONE (Phase 141, Future work).

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements. SET BROADCAST was added to
  requirement 1, since `$BRKTHRU` obeys its classes.
- **2026-12-05** — The probe (subtask 9) limited to what one console
  session can do, since the author's simh VAX permits one login; messages
  between users rest on the manuals' examples.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
