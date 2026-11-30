# Phase 120 — PL/I first light: every pass for a small subset

**Status:** planned (2026-11-29). Needs Phase 119 (the PLI command, the
source pass, GOVAX$PLIRTL's pipeline). Part of the PL/I program laid out in
`PHASE-119 - PLI support.md` (Decisions 3, 4, 6–10, 12, 19, 20).

## Goal

A small PL/I program compiles, assembles, links, runs, and prints, with
every pass of the compiler in place for a subset, so later phases widen
a working pipeline rather than build one. The subset:

- an external procedure with `OPTIONS(MAIN)`, ending with `END name;`;
- `DECLARE` of scalar `FIXED BINARY(p)` (p ≤ 31, no scale) and
  `CHARACTER(n)` variables, AUTOMATIC, with `INITIAL` of constants;
- assignment; `+ - * /` on FIXED BINARY with PL/I's result precision
  (and FIXEDOVERFLOW left to the hardware trap, reported by the default
  VMS handler until Phase 127); comparisons; `&`, `|`, `^` on the
  comparison results (BIT(1) values);
- `IF ... THEN ... ELSE`, `DO; ... END;`, `DO WHILE`, `DO i = m TO n [BY k]`;
- `PUT SKIP LIST(...)` and `PUT LIST(...)` of FIXED BINARY values and
  character constants and variables to SYSPRINT (the terminal), in VAX-11
  PL/I's LIST layout as far as the manual shows it;
- `RETURN;` and `STOP;`, `%INCLUDE` of declarations from a file.

## Non-goals

- Any other type, storage class, or statement: each is `%PLIG-E-NOTIMPL`
  naming it, from sema, with the line and column.
- Conditions (Phase 127): an overflow reaches VMS's catch-all.
- Optimization (Phase 131): the code is straightforward and correct.

## What exists

- **Phase 119**: the PLI command and the driver, `diag`, the source pass
  with `%INCLUDE`, GOVAX$PLIRTL's empty pipeline found by RUN and LINK.
- **FORTRAN's codegen** with its MACRO writer and instruction list, which
  this phase moves to `internal/macgen` (subtask 2).

## What must be created

- `internal/macgen` (shared with FORTRAN), `internal/pli/lex`, `ast`,
  `parse`, `sema`, `ir`, and `codegen` for the subset, each with its
  `doc.go`;
- GOVAX$PLIRTL's first real modules: `plig_stream.mar` (a SYSPRINT stream on
  SYS$OUTPUT, LIST output of FIXED BINARY and CHARACTER items, SKIP),
  `plig_control.mar` (`PLIG$MAIN_RETURN`, `PLIG$STOP`);
- the corpus `testdata/pli/` and its runner `TestPLIPrograms`
  (`internal/console/pliprograms_test.go`), sharded with
  `testproc.Parallel` so no subtest passes 30 seconds;
- PLI-INTERNALS.md's section following one program through every pass.

## What must be carried forward

- The invariants every later phase keeps: each `.MAR` assembles with no
  message; each corpus program's output is checked; NOTIMPL, never wrong
  code; FORTRAN's golden files unchanged by `macgen`.
- LIST output's exact layout (tab positions, how numbers are edited) is
  settled here only for FIXED BINARY and character values; Phase 128
  finishes it for every type.

## Design notes

- **Statement classification** (Decision 6): a statement is a label
  prefix list, then either a keyword statement or an assignment; the
  parser tries assignment when the first token is a reference followed
  by `=` or `,` at parenthesis level 0. Its doc comment works
  `IF IF = THEN THEN THEN = ELSE;` through.
- **Block structure from the start**: even with one procedure, the IR has
  a routine per block and a frame for AUTOMATIC variables, so Phase 125
  adds nesting without reshaping the IR.
- **LIST output**: VAX-11 PL/I's PUT LIST writes each item as its
  converted character value followed by a blank (1983 manual, 17.1.2.4;
  the survey settles tab stops and the edit of FIXED BINARY: a value of
  precision p is converted as by the manual's Appendix A, to a string
  of p's decimal length plus sign). Choices the manual doesn't settle
  are recorded as unconfirmed.

## Open questions

- Does PUT LIST to the terminal start a new line before its first item
  without SKIP? (The 1983 manual's 17.2.2; the survey reads it.)
- The exact width of a FIXED BINARY(31) value in LIST output.

## Subtasks (provisional)

1. **Survey**: the subset's rules in the 1983 manual (chapters 7, 8.2.1,
   12, 14.1, 14.4, 17.1.2.4), the LIST layout, and the IR and code
   shapes, written as this doc's Part A.
2. **`internal/macgen`**: FORTRAN's `Writer`, `Code`, and the peephole
   and branch passes moved out of `internal/fortran`, FORTRAN using them
   from there; every FORTRAN golden file and corpus output unchanged.
3. **The lexer** (`internal/pli/lex`): identifiers, keywords as
   identifiers, numbers of every PL/I form (recognized now, typed later),
   character and bit constants with replication factors, operators
   (including `^=`, `<=`, `||`, `->`), each token's origin.
4. **The AST and parser** for the subset, with golden dumps; every other
   statement a `PendingStmt` that sema reports as NOTIMPL.
5. **Semantic analysis** for the subset: one block, its symbol table,
   FIXED BINARY and CHARACTER attribute sets, INITIAL, result types.
6. **The IR and lowering**: routines, frames, blocks, assignments, the
   loops by the manual's DO rules (14.1.4: the limit and increment
   evaluated once), PUT as GOVAX$PLIRTL calls.
7. **The code generator**: the MACRO file's layout, the storage map,
   source lines as comments, Sethi–Ullman registers, branches through
   `macgen`.
8. **GOVAX$PLIRTL's stream output** and the main procedure's return.
9. **End to end**: `testdata/pli/` and `TestPLIPrograms`, both paging
   modes for a subset, `tools/testtimes` run on it.
10. **Close-out**: PLI-INTERNALS.md's walk through every pass, PLI.md's
    first program, HELP PLI's example.

## Progress log

- **2026-11-29:** Planned with Phase 119.
