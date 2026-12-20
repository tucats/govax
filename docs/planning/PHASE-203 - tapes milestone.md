# Phase 203 — The milestone, USING-TAPES.md, close-out

**Status:** drafted 2026-12-20 with the tape program's plan, to reserve
the number; not started. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). When this phase starts, its survey and decisions are written
here, and the subtasks below are revised from what the phases before it
found.

## Goal

The tape program's milestone (Phase 197's Goal): one script run against
govax and VMS on simh, its captures and tapes held together;
`docs/USING-TAPES.md`, the user's manual for tapes with a user's account
of the `.tap` format; `govax tape` finished; the security review; the
program's close-out (the author's item 7).

## Survey

To be written when the phase starts, from the probe and the fixtures
the phases before it left.

## Decisions

The program's are Phase 197's Part B. This phase's own are written here
when it starts.

## Subtasks (draft)

1. `docs/USING-TAPES.md`: tapes from a user's view, every part (drives
   and reels, INITIALIZE and MOUNT, files on tape, BACKUP and an
   incremental schedule, programming tapes with `$QIO`, exchanging tapes
   with simh), and the format told for a user.
2. USERS-GUIDE.md's chapters pointed at it, HELP, VAX-VMS-INTERNALS.md's
   tape section finished, MACRO32-MANUAL.md's tape example.
3. `govax tape` finished: the labels and files on a tape listed, its
   files extracted to the host, and a labeled tape built from host
   files (Decision 13); the reel-stepping convenience (Decision 9) if
   no phase before has needed it.
4. The milestone script and its oracle (above).
5. The security review, an appendix of SECURITY.md: tapes at a remote
   terminal under the host lock, `containers.json`, the decoders'
   fuzzing.
6. Close-out: PLAN.md's summary, the follow-up list.

## Probe

The milestone script (Phase 197's Goal), run on govax and on simh; its
captures and tapes are held together by a multitest oracle.

## Where things stand

Drafted; not started.

## Progress log

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
