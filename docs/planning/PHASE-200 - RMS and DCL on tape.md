# Phase 200 — RMS and DCL on tape

**Status:** drafted 2026-12-20 with the tape program's plan, to reserve
the number; not started. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). When this phase starts, its survey and decisions are written
here, and the subtasks below are revised from what the phases before it
found.

## Goal

RMS's sequential files on a labeled tape, blocked as VMS blocks them,
and the DCL commands over them: COPY to and from a tape, DIRECTORY of a
tape, TYPE, and the refusals of what a tape can't do, as on VMS 7.1 on
simh; volume sets for RMS files (the author's item 5).

## Survey

To be written when the phase starts, from the probe and the fixtures
the phases before it left.

## Decisions

The program's are Phase 197's Part B. This phase's own are written here
when it starts.

## Subtasks (draft)

1. `Session.Locate`'s tape branch; `$CREATE`, `$OPEN`, `$CLOSE` of a
   tape file through the ACP; the FAB's tape options (FOP's POS, RWO,
   RWC, NEF; BLS), XABDAT's dates in HDR1, the XABs a tape file has;
   `$DISPLAY`.
2. Records in blocks: F (padded as VMS pads), D for variable records
   (the ASCII record control word, `^` padding), and what VMS writes for
   VFC, stream, and undefined records (HDR3); `$PUT`, `$GET`, `$READ`,
   `$WRITE`, `$REWIND`; spanning as the probe shows.
3. `$SEARCH` and `$PARSE` on a tape (wildcards, the tape's order,
   versions), and the refusals of what a tape can't do (`$ERASE`,
   `$RENAME`, `$EXTEND`, ...), with VMS's statuses.
4. DCL: COPY to and from a tape (host files too), DIRECTORY (brief,
   /SIZE, /DATE, /FULL, /TOTAL as VMS shows a tape), TYPE (TYPE.EXE and
   the Go fallback), CREATE, APPEND, DELETE, RENAME, PURGE refused as
   VMS refuses them, OPEN/READ/WRITE, `F$SEARCH`, `F$FILE_ATTRIBUTES`.
5. Volume sets for RMS files: EOT, EOV labels, the next volume asked for
   (OPCOM's request, MOUNT/ASSIST), the next reel's checks, a file read
   across volumes.
6. FORTRAN and PL/I programs opening tape files (FTNRTL and PLIGRTL over
   RMS): a check of each.
7. The probe rms200 and `TestRMS200Oracle` (captures and tapes).
8. The documents.

## Probe

`rms200`, run on the author's simh VAX by `govax probe` (Phase 197,
subtask 6) before the code it settles; its captures and its `.tap` files
are committed in `testdata/rms200`, and its oracle compares both (Phase
197, Decision 11).

## Where things stand

Drafted; not started.

## Progress log

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
