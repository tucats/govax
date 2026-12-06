# Phase 151 — Multiuser: the milestone and close-out

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 151 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It gathers what Phases 141 and 143 to 150 left,
checks the milestone against the system as it stands, settles the open
questions, and rewrites the requirements and subtasks as the phase's
decisions before any other work starts.

## Goal

The multiuser program ends with its milestone met, its VMS probes run,
its behavior under load measured, and its documents finished.

The milestone (Phase 141, "Goal"): four scripted users log in over SSH at
once, as different accounts. Each compiles, links, and runs a program;
two exchange messages through a mailbox; all append to one shared file
under record locks; one runs a CPU-bound image while another types
commands, and the typing user's commands come back promptly; one mounts a
private volume, which is gone when they log out; the operator broadcasts a
message, lists the users, and shuts down. The output of each session, the
files, and the volume's structure all check.

## Starting point

Each phase of the program, 143 to 150, and its "Where things stand"
follow-up list. The probes that each phase ran, or deferred to one round
here. The rules that each phase logged as unconfirmed, listed in
DEVIATIONS.md.

## Governing decisions (Phase 141)

- **The review, question 7, one footing for both modes**: whether the
  single-user console moves onto sessions and `ttline` too is decided
  here, when the cost is known.
- **Every decision of Part B**, which the milestone exercises.

## Requirements (proposed; subtask 1 settles them)

1. **The milestone as a test**, over SSH on the loopback and on virtual
   lines.
2. **The VMS probe round**: every probe of Phase 141's list that one
   console session can run and that an earlier phase did not, with oracle
   tests from their output. The author's simh VAX permits one login, so
   the rules that need several logins are not probed. They stay "from the
   manuals' examples" unless a licensed system becomes available.
3. **Load**: eight users, the response time of a short command while
   others compute, and what PERFORMANCE.md should say.
4. **Documents**: USERS-GUIDE.md (the multiuser system as a whole),
   VAX-VMS-INTERNALS.md (a section on terminals, sessions, and the system
   loop), and HELP, each following `docs/planning/STYLE-GUIDE.md`.
5. **DEVIATIONS.md**: the program's entry, with every unconfirmed rule
   either confirmed by the probes or kept with its reason. The rules from
   the manuals' examples are listed together, so that a later round on a
   licensed system can check them all.
6. **The follow-up list**: each phase's "Where things stand" gathered into
   one list in this doc.
7. **One footing for both modes**: the decision, and if it is yes, a
   phase planned for it.

## Subtasks

1. **Survey.** Read each phase's "Where things stand" and DEVIATIONS.md's
   entries for the program. Check that the milestone can be scripted as
   it stands. Settle the open questions. The author reviews the result.
2. **The milestone test** on virtual lines.
3. **The milestone over SSH** on the loopback.
4. **The VMS probe round** and its oracle tests.
5. **Load measurements** and PERFORMANCE.md.
6. **One footing for both modes**: the cost, the author's decision, and
   its record here and in PLAN.md.
7. **Documents**: USERS-GUIDE.md, VAX-VMS-INTERNALS.md, and HELP. Also,
   update README.md to explain single- vs multi-user modes.
8. **DEVIATIONS.md** and the follow-up list.
9. **PLAN.md's section on the program**, finished.

## Open questions for the survey

1. Can the milestone's SSH test run in the normal test suite, given that
   only `internal/sshline`'s tests may listen (Phase 141, Part C)?
   Proposed: the SSH half lives in `internal/sshline`, the rest in the
   multiuser harness.
2. What response time for a short command counts as prompt under load?
3. Which probes are still outstanding when this phase begins?

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- The milestone, run by hand over SSH: the scripted sessions repeated interactively where the author can, and the manual's multiuser section followed step by step from a fresh install.

## Out of scope

- The items in Phase 141's "Future work", unless subtask 6 plans one.

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that gathers the program's
  state and settles the close-out's requirements.
- **2026-12-05** — The probe round limited to one console session, since
  the author's simh VAX has no VMS license and permits one login; the
  rules that need several logins are gathered in DEVIATIONS.md for a later
  round on a licensed system.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
