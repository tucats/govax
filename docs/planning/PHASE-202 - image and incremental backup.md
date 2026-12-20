# Phase 202 — Image and incremental backup

**Status:** drafted 2026-12-20 with the tape program's plan, to reserve
the number; not started. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). When this phase starts, its survey and decisions are written
here, and the subtasks below are revised from what the phases before it
found.

## Goal

BACKUP complete for a volume and its schedule: BACKUP/IMAGE save and
restore, /SINCE=BACKUP with /RECORD, BACKUP/INCREMENTAL restore, and the
other qualifiers the manual's incremental examples use (/DELETE, /FAST,
/JOURNAL), to tape and to disk save sets (the author's item 6; Phase
197, Decision 12).

## Survey

To be written when the phase starts, from the probe and the fixtures
the phases before it left.

## Decisions

The program's are Phase 197's Part B. This phase's own are written here
when it starts.

## Subtasks (draft)

1. `/SINCE=BACKUP` (each file's revision date against its own backup
   date), with /RECORD as it is.
2. BACKUP/IMAGE save of a volume, to tape or a disk save set, with
   /RECORD.
3. BACKUP/IMAGE restore to an attached container: the volume
   initialized from the save set (and /NOINITIALIZE), its files and
   directories as saved.
4. BACKUP/INCREMENTAL restore: an image save set and its incrementals,
   newest first, files deleted since the image left out, as VMS does.
5. The qualifiers the manual's incremental examples use and govax lacks:
   /DELETE after a save, /FAST, /JOURNAL (and BACKUP/LIST of a
   journal), and any other qualifier of VMS 7.1's BACKUP that a tape or
   a volume set touches (the review: "let's try to be complete").
6. The probe inc202 (an image, two incrementals, a restore) and its
   oracle.
7. The documents.

## Probe

`inc202`, run on the author's simh VAX by `govax probe` (Phase 197,
subtask 6) before the code it settles; its captures and its `.tap` files
are committed in `testdata/inc202`, and its oracle compares both (Phase
197, Decision 11).

## Where things stand

Drafted; not started.

## Progress log

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
