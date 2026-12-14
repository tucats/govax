# Phase 184 — The web terminal: the milestone and close-out

**Status:** planned 2026-12-14; not started.

This phase is part of the web terminal program (Phases 179 to 184).
The program's plan, survey, and decisions are in
[Phase 179](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md);
this doc refines that plan's entry for Phase 184. Where the two differ,
this doc wins, and its progress log says why. The program's "Rules for
every commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, gathers the earlier phases' follow-ups, and rewrites the
subtasks before any other work starts.

## Goal

The program's milestone (Phase 179's "The milestone") passes: VMS's
login dialog in the browser; the EDT milestone session typed into the
browser giving VMS's screens at 24 × 80 and the hand-worked ones at
other sizes; the core and vtscreen agreeing over every stream; the
console, SSH, and browsers working at once; a security review of the
whole; and the author's hands-on check. The documents describe the web
terminal for its users and for the next developer.

## Subtasks (as now seen)

1. **The survey of what remains**: the earlier phases' "Where things
   stand", DEVIATIONS.md's entries for the program. Rewrite subtasks
   2 to 8.
2. **Scripts through the browser** (Decision 17; the review wants
   them): a connection whose transport is the harness's browser, so a
   terminal script's keys are key events and its screen is the
   emulator's picture, its capture the bytes the page received; the
   EDT probes, `testdata/edt172`, and the script corpus run that way,
   and SCRIPTING.md's connections section says how.
3. **The milestone**: items 1 to 3 as tests (multitest and the
   harness), at 24 × 80, 132 × 50, and 100 × 30.
4. **The multiuser mix**: the console, an SSH session, and two
   browsers at once; SHOW USERS, SHOW TERMINAL, WHAT; a tab closed
   mid-command; a shutdown with browsers connected.
5. **The security review** of the whole (as Phase 147's): the server,
   the dialog, the page (its CSP, no inline script, no third-party
   origin, nothing kept but settings), what an unprivileged web user
   reaches (as SSH's list), and the resources a browser can take.
   Recorded in this doc; gaps fixed or logged.
6. **USERS-GUIDE.md and VAX-VMS-INTERNALS.md**: the chapter on the web
   terminal (starting it, the keys, the keypad, sizes, HTTPS and the
   certificate, running behind a proxy, what a browser keeps), HELP's
   configuration keys, and the internals' section on a terminal line
   reached by a browser.
7. **The author's hands-on check**: the milestone's item 6, with a
   checklist; results logged.
8. **The close-out**: PLAN.md's summary, CLAUDE.md, DEVIATIONS.md, the
   follow-up list ("Where things stand"), and candidate phases (VMS's
   virtual terminals, if the review left them for later).

## Where things stand

Not started.

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc).
