# Phase 201 — BACKUP to and from tape

**Status:** drafted 2026-12-20 with the tape program's plan, to reserve
the number; not started. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). When this phase starts, its survey and decisions are written
here, and the subtasks below are revised from what the phases before it
found.

## Goal

BACKUP's save sets on tape as VMS 7.1's BACKUP writes them: its labels,
blocks, and XOR groups; the tape qualifiers doing what they say;
restore, list, and compare from tape; save sets that span reels (the
author's item 6).

## Survey

To be written when the phase starts, from the probe and the fixtures
the phases before it left.

## Decisions

The program's are Phase 197's Part B. This phase's own are written here
when it starts.

## Subtasks (draft)

1. The survey of VMS's BACKUP tapes (from tp197 and bck201): the labels
   BACKUP writes, its default block size, the record format, the end of
   a save set, the XOR blocks on tape.
2. A save to tape: BACKUP mounting the tape itself and writing its
   labels; /LABEL, /REWIND and /NOREWIND (a save set appended after the
   last), /INITIALIZE, /DENSITY, /TAPE_EXPIRATION, /PROTECTION and
   /OWNER on a tape, /BLOCK_SIZE's limits, /RELEASE_TAPE,
   /IGNORE=LABEL_PROCESSING; the label checks and prompts (NOTANSI, a
   wrong label's QUIT, NEW, OVERWRITE), /[NO]ASSIST.
3. Restore, /LIST, and /COMPARE from tape: a save set found by name,
   `MUA0:` alone and wildcards (every save set on the tape), /REWIND on
   input, /SELECT; a bad block (the error flag) repaired from its XOR
   group, as VMS repairs one.
4. Multivolume save sets: EOT, EOV labels, BACKUP's prompts
   (READYWRITE, the label asked for), the next label's rule, the
   operator's reel change, a set read across volumes and its checks.
5. The probe bck201 and `TestBCK201Oracle` (captures and tapes, with
   masks).
6. The documents.

## Probe

`bck201`, run on the author's simh VAX by `govax probe` (Phase 197,
subtask 6) before the code it settles; its captures and its `.tap` files
are committed in `testdata/bck201`, and its oracle compares both (Phase
197, Decision 11).

## Where things stand

Drafted; not started.

## Progress log

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
