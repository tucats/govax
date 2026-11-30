# Phase 132 — PL/I compiler usability: listings, checks, and the debugger

**Status:** planned (2026-11-29). Needs Phase 128 (and runs after 131).
Part of the PL/I program laid out in `PHASE-119 - PLI support.md`
(Decisions 3, 17, 19).

## Goal

The PLI command's remaining qualifiers (the 1983 manual's 3.2 and Table
3-1) and the debugger on PL/I programs:

- **`/LIST` and `/SHOW`** (SOURCE, INCLUDE, MAP, EXPANSION, TRACE,
  STATISTICS, TERMINAL), with the preprocessor's listing controls and
  Table 3-2's notation characters; the storage map (external entries,
  variables' sizes and attributes, psects, the procedure definition map);
- **`/CROSS_REFERENCE`**, structure members listed with their structure;
- **`/CHECK`** (bounds of subscripts and SUBSTR's positions), raising
  ERROR with the manual's condition;
- **`/WARNINGS`** and **`/ERROR_LIMIT`**;
- **`/MACHINE_CODE`**: the listing shows the generated MACRO beside the
  source (our MACRO file's lines, interspersed);
- **`/OBJECT`**: runs MACRO on the file written (opt-in);
- **`/DEBUG`** and the debugger: a table of comments in the MACRO file
  (as FORTRAN's `dbgtable`) read by the debugger, so EXAMINE and DEPOSIT
  take PL/I names (structure members `A.B.C`, subscripts, based
  references through pointers, AUTOMATIC variables at a scope's frame),
  STEP goes by PL/I line, SET LANGUAGE PLI, SHOW SYMBOL;
- **traceback by PL/I line**: the module, routine (BEGIN$n as VAX-11
  PL/I shows it), and PL/I line in the dump.

## Non-goals

- Real DST records of the PL/I source (future work).

## What exists

- FORTRAN's listing package, `dbgtable`, `debugger/fortran.go`, the
  traceback line records (`internal/asm/fortranline.go`,
  `machine/traceline.go`) as models; the debugger's SET SCOPE.

## What must be created

- `internal/pli/listing`, the cross reference, `/CHECK`'s code,
  `/MACHINE_CODE`, the debugger's PL/I support (`debugger/pli.go`), the
  table's PL/I forms.

## What must be carried forward

- What the debugger reads is a format documented in PLI-INTERNALS.md;
  FORTRAN's and PL/I's tables share a reader where the forms agree.

## Design notes

- The listing's layout follows the User's Guide's Appendix A figures
  where they are legible, ours elsewhere (Decision 2).

## Open questions

- Whether `dbgtable` generalizes to both languages or PL/I gets its own
  (the survey decides, FORTRAN's debugger tests unchanged).

## Subtasks (provisional)

1. **Survey**: the qualifiers, the listing figures, the debugger's
   commands a PL/I programmer uses.
2. **`/LIST` and `/SHOW`**, the source listing and notations.
3. **The storage map and `/CROSS_REFERENCE`.**
4. **`/CHECK`.**
5. **`/WARNINGS`, `/ERROR_LIMIT`, `/MACHINE_CODE`, `/OBJECT`.**
6. **`/DEBUG`: the table and the debugger's names and scopes.**
7. **STEP by line and traceback by PL/I line.**
8. **Close-out**: PLI-INTERNALS.md's section; PLI.md's chapters on the
   listing and the debugger.

## Progress log

- **2026-11-29:** Planned with Phase 119.
