# Phase 129 — PL/I record I/O and files

**Status:** planned (2026-11-29). Needs Phase 128. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 12, 22).

## Goal

PL/I's record I/O on every RMS organization govax has, as the 1983
manual's chapter 18 and the User's Guide's chapters 5 to 13 describe it:

- **READ** (INTO, SET, KEY, KEYTO, and by record ID), **WRITE** (FROM,
  KEYFROM), **REWRITE**, **DELETE**, with SEQUENTIAL, DIRECT, and KEYED
  access and UPDATE (Table 18-1);
- **sequential, relative, and indexed files**: record numbers as keys,
  indexed files by primary and alternate keys with the key data types of
  Table 18-2, INDEX_NUMBER, duplicate keys;
- **the ENVIRONMENT options** (the User's Guide's chapter 6, the 1983
  manual's Table 16-4), each mapped to its FAB, RAB, or XAB field as the
  User's Guide's Appendix C gives, applied at OPEN, with
  CURRENT_POSITION, RECORD_ID_ACCESS, and BLOCK_IO;
- **the file-handling built-in subroutines** (Table 16-5): DISPLAY (into
  `PLI_FILE_DISPLAY`, Tables 16-6 to 16-8), EXTEND, FLUSH, REWIND,
  SPACEBLOCK; NEXT_VOLUME refused cleanly (no tapes);
- **the KEY condition** with ONKEY, and ONCODE's RMS values (`RMS$_RNF`,
  `RMS$_DUP`, ...);
- **sharing and locking**: SHARED_READ, SHARED_WRITE, NO_SHARE, record
  locks, `RMS$_RLK` and the User's Guide's 13.2.

## Non-goals

- Magnetic tape (NEXT_VOLUME, tape positioning): govax has no tapes.
- DECnet task-to-task files: a node in TITLE fails as RMS fails.

## What exists

- RMS's sequential, relative, and indexed files, XABs, `$DISPLAY`, record
  locks and sharing (Phases 47, 49, 81, 88); Phase 128's FCB.

## What must be created

- GOVAX$PLIRTL's record module (`plig_record.mar`) and ENVIRONMENT module
  (`plig_env.mar`, a table of options with their FAB, RAB, and XAB
  fields), the file-handling subroutines;
- the compiler's record statements, ENVIRONMENT's option list as data
  with run-time expressions, `$PLIDEF`'s `PLI_FILE_DISPLAY`;
- RMS fixes as found (Decision 22).

## What must be carried forward

- The ENVIRONMENT table, which PLI.md prints as a reference.

## Design notes

- **ENVIRONMENT options** are evaluated in the OPEN (or the first
  implicit open) and set in the FAB, RAB, and XABs before `$CREATE` or
  `$OPEN`; options that only make sense for one organization are checked
  as the User's Guide's 6.1.5 says.
- **Keys** of the file's key types convert from the program's key
  expression by Appendix A.

## Open questions

- Which ENVIRONMENT options VAX-11 PL/I accepted on stream files.
- DISPLAY's structure's exact layout (the User's Guide's chapter 8 and
  the 1983 manual's tables; Phase 130's definition module uses it).

## Subtasks (provisional)

1. **Survey**: chapter 18, Tables 16-4 to 16-8 and 18-1 to 18-2, User's
   Guide chapters 5 to 13 and Appendix C.
2. **Sequential record files**: READ, WRITE, REWRITE, INTO, FROM, SET.
3. **Relative files**: KEYED by record number, DELETE.
4. **Indexed files**: keys, alternate keys, KEYTO, duplicates.
5. **ENVIRONMENT options** and their RMS fields.
6. **The KEY condition**, ONKEY, ONCODE's RMS values.
7. **Sharing and record locking.**
8. **DISPLAY, EXTEND, FLUSH, REWIND, SPACEBLOCK**; record IDs and block
   I/O.
9. **End to end**: an indexed inventory, a relative file of records,
   files shared with a FORTRAN program.
10. **Close-out**: PLI-INTERNALS.md's section on record I/O; PLI.md's
    chapter and its ENVIRONMENT table.

## Progress log

- **2026-11-29:** Planned with Phase 119.
