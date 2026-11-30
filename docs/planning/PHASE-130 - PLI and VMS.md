# Phase 130 — PL/I and VMS: definitions, services, handlers, and interoperation

**Status:** planned (2026-11-29). Needs Phases 126 and 129. Part of the
PL/I program laid out in `PHASE-119 - PLI support.md` (Decisions 10, 18).

## Goal

A PL/I program uses VMS as the User's Guide's Part III describes:

- **govax's definition modules** (`internal/pli/sysdef`), searched last
  by `%INCLUDE`: `$SSDEF`, `$RMSDEF`, `$IODEF`, `$JPIDEF`, `$DVIDEF`,
  `$SYIDEF`, `$LNMDEF`, `$PSLDEF`, `$STSDEF`, `$DSCDEF`, `$PLIDEF`, the
  `PLI_FILE_DISPLAY` structure, and a module per system service and
  common RTL routine (`SYS$ASSIGN`, `LIB$GET_INPUT`, ...) declaring it as
  an ENTRY with parameter descriptors, as the User's Guide's 15.3 and the
  1983 manual's Appendix B describe; built also as a `.TLB` on the system
  volume (`SYS$LIBRARY:PLIGSYSDEF.TLB`, a name of our own so VMS's
  PLISYSDEF never collides);
- **system services and RTL routines** called with their mechanisms
  (Appendix B's Tables B-1 and B-2), status values tested as the User's
  Guide's chapter 16 shows (`IF ^STATUS` on the low bit, `$VMS_STATUS`-
  style fields);
- **global symbols**: GLOBALREF VALUE constants (`SS$_NORMAL`) resolved by
  LINK from govax's symbol sources;
- **PL/I procedures as handlers, AST routines, exit handlers, and
  callbacks** (LIB$ESTABLISH's interaction with ON-units, as the User's
  Guide's chapter 17 allows), `$DCLAST`, `$SETIMR`, `$DCLEXH`;
- **interoperation**: PL/I calling FORTRAN and MACRO and being called by
  them, sharing EXTERNAL data with COMMON blocks, character and array
  arguments by descriptor both ways;
- **a VMS probe** where a definition needs one (a structure's layout, an
  argument mechanism): a MACRO probe on the simh VAX, as earlier phases
  ran.

## Non-goals

- SORT's callable interface (govax has no SORT utility).
- `%DICTIONARY`.

## What exists

- FORTRAN's `internal/fortran/sysdef` and `mkforsysdef` as the model;
  `vmsdef` with every definition; the services, LIB$, and STR$ in Go.

## What must be created

- `internal/pli/sysdef` and its `.TLB`, `mkpligsysdef`, the system
  volume's copy;
- whatever services or RTL routines a test program finds missing
  (Decision 22).

## What must be carried forward

- The definition modules' form is our own (from `vmsdef`), so a
  definition VMS adds is a regeneration, not a hand edit.

## Design notes

- A service's ENTRY declaration gives each argument's mechanism: VALUE
  for by-value, a descriptor (`CHARACTER(*)`) for strings, ANY with
  REFERENCE for buffers, and `OPTIONS(VARIABLE)` where trailing arguments
  may be omitted; RETURNS(FIXED BINARY(31)).

## Open questions

- Whether VAX-11 PL/I's PLISYSDEF declared services with names like
  `SYS$ASSIGN` as module names (the User's Guide says so for SORT's;
  the survey confirms for services).

## Subtasks (provisional)

1. **Survey**: User's Guide Part III (chapters 14 to 17), the 1983
   manual's Appendix B, and a list of modules.
2. **The definition modules** and the `.TLB`.
3. **Calling services and RTL routines**; status values.
4. **Global symbols**, GLOBALREF VALUE through LINK.
5. **Handlers, ASTs, exit handlers, callbacks** in PL/I.
6. **Interoperation with FORTRAN and MACRO.**
7. **A VMS probe** for whatever the survey can't settle.
8. **End to end**: a program using `$GETJPI`, `$TRNLNM`, timers and ASTs,
   LIB$ routines, and a FORTRAN library.
9. **Close-out**: PLI-INTERNALS.md's section on VMS; PLI.md's chapter.

## Progress log

- **2026-11-29:** Planned with Phase 119.
