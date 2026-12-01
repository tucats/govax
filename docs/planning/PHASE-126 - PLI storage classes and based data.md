# Phase 126 — PL/I storage classes and based data

**Status:** planned (2026-11-29). Needs Phase 125. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 9, 13).

## Goal

The storage classes beyond AUTOMATIC and STATIC, and PL/I's pointer
world, as the 1983 manual's chapter 9 and the User's Guide's chapters 15
and 18 describe them:

- **BASED** variables, with and without a default pointer, `P->X`
  references, chained `P->Q->X`; **POINTER** values, ADDR, NULL;
- **ALLOCATE** and **FREE** of based variables (with `SET`), in the heap
  or `IN` an **AREA**; **OFFSET** values relative to an area, the OFFSET
  and POINTER built-ins, AREA assignment, the AREA condition's behavior
  as the manual gives it (an ERROR when an area is full);
- **CONTROLLED** variables: ALLOCATE pushes a generation, FREE pops it,
  ALLOCATION counts them;
- **DEFINED** variables (simple and overlay defining, POSITION), and the
  manual's matching rules for based references (9.5.7);
- **REFER** in based structures (self-defining structures);
- **UNION**;
- **EXTERNAL** variables shared between compilations and with FORTRAN
  COMMON and MACRO psects; **GLOBALDEF** (with a psect name),
  **GLOBALREF**, **READONLY**, **VALUE**;
- the storage built-ins INT, POSINT, SIZE, STRING of aggregates, UNSPEC
  of any variable. *(STRING of aggregates, built-in and pseudovariable,
  and UNSPEC of the computational types moved to Phase 124 by its
  review; UNSPEC of pointers, offsets, areas, and the rest stays here.)*

## Non-goals

- AREA's full-PL/I features the manual doesn't name.

## What exists

- Phase 121's declarations and layouts of these classes; LIBRTL's
  LIB$GET_VM, LIB$FREE_VM, and zones; FORTRAN's COMMON psects and
  Fortran 90's pointer machinery as models.

## What must be created

- GOVAX$PLIRTL's storage module (`plig_storage.mar`): heap allocation through
  LIB$GET_VM, AREA management (an area's header and free list inside the
  area itself, so areas can be moved and written to files, as PL/I
  requires), CONTROLLED generation stacks;
- the compiler's based references, REFER's run-time member offsets,
  DEFINED's address arithmetic, GLOBALDEF/GLOBALREF symbol definitions.

## What must be carried forward

- An AREA's layout is GOVAX$PLIRTL's and documented in PLI.md, since programs
  may write areas to files and read them back.

## Design notes

- **AREAs**: an area is a contiguous block with a header (size, free
  list head as offsets) and blocks addressed by OFFSET, so an area keeps
  meaning after it's copied; ALLOCATE IN finds a block first fit.
- **REFER**: a based structure's member extents are read from the
  structure itself at each reference; the compiler computes offsets of
  later members at run time and comments the arithmetic.
- **GLOBALREF VALUE** names a link-time constant (as `SS$_NORMAL` is),
  so `IF STATUS = SS$_NORMAL` compiles to a compare with `#SS$_NORMAL`.

## Open questions

- The heap: LIB$GET_VM's default zone or a zone of GOVAX$PLIRTL's own.
- How ALLOCATE of a CONTROLLED array with run-time bounds records them.

## Subtasks (provisional)

1. **Survey**: chapter 9, User's Guide 15 and 18.2.
2. **BASED, POINTER, ADDR, NULL**, references through pointers.
3. **ALLOCATE and FREE** in the heap.
4. **AREA and OFFSET**, ALLOCATE IN, the area functions.
5. **CONTROLLED** and ALLOCATION.
6. **DEFINED and POSITION**; UNION.
7. **REFER.**
8. **EXTERNAL, GLOBALDEF, GLOBALREF, READONLY, VALUE**; sharing with
   FORTRAN and MACRO.
9. **The storage built-ins.**
10. **End to end**: linked lists and trees in the heap and in areas, a
    program sharing data with a FORTRAN routine.
11. **Close-out**: PLI-INTERNALS.md's section on storage; PLI.md's
    chapter.

## Progress log

- **2026-11-29:** Planned with Phase 119.
