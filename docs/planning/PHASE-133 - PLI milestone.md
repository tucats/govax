# Phase 133 — the PL/I milestone: PCALC, the calculator in PL/I

**Status:** planned (2026-11-29). Needs Phases 120 to 132. Part of the
PL/I program laid out in `PHASE-119 - PLI support.md` (Decision 21).

## Goal

fcalc, the Fortran 90 milestone's scientific calculator (Phase 111:
16 modules, about 11,000 lines, `internal/fcalc`), rewritten in VAX-11
PL/I as **PCALC**, compiled by govax's PL/I compiler, and shipped as
fcalc is:

- **the same commands and output**: every command of fcalc's language,
  its expression syntax, functions, matrices, polynomials, numeric
  methods, plots, state files, and messages, so that
  `testdata/fcalc`'s scripts drive both;
- **the same scripts** (the author's answer 6 to PHASE-119's review):
  fcalc's tests are input files typed at the prompt
  (`testdata/fcalc/name.in`) and DCL procedures that name the image
  through a symbol; the harness runs each with PCALC in FCALC's place, and
  the procedures (`oneshot.com`, `fcalcd.com`, and the rest) take the
  image from a logical name, `CALC$IMAGE` (FCALC.EXE when undefined), so a
  user can swap PCALC in too. Expected output that names the program
  (`fcalc>`, `%FCALC-E-`, HELP's topic) is compared with the name mapped;
  only a script that still can't be shared gets a PCALC clone, in
  `testdata/pcalc`;
- **held to fcalc**: `TestPcalcMilestone` runs every script of
  `testdata/fcalc` on PCALC and compares with FCALC's output, line for
  line, or by value within a stated tolerance for lines whose numbers come
  from differently ordered arithmetic (complex values by procedures
  rather than intrinsic arithmetic), with every exception listed and
  explained (`pcalcDifferences`);
- **every build mode**: `/OPTIMIZE` and `/NOOPTIMIZE`, paging on and off,
  each a subtest within the 30-second rule (the scripts sharded);
- **shipped**: `internal/pcalc` (sources, `buildpcalc.com`, the committed
  image, `mkpcalc`, `TestCommittedImage`), `SYS$SYSTEM:PCALC.EXE`, its
  sources in `[SYSTEM.SYSHLP.EXAMPLES.PCALC]`, SYLOGIN's `PCALC`, `HELP
  PCALC`;
- **commented for readers learning PL/I**, as fcalc's is for Fortran 90.

## Non-goals

- New calculator features: PCALC is fcalc's twin, not its successor.

## What exists

- fcalc's sources and scripts, its design (lexer, tree, evaluator,
  symbol table, values), and its build and shipping machinery.
- The whole compiler and GOVAX$PLIRTL.

## What must be created

- PCALC's sources: fcalc's modules become external procedures and
  `%INCLUDE` files of declarations (VAX-11 PL/I has no modules), derived
  types become structures, allocatable arrays become BASED or CONTROLLED
  storage, Fortran 90 pointers become POINTERs, COMPLEX becomes a
  structure of two FLOAT BINARY(53) members with procedures, and
  fcalc's I/O becomes stream I/O on SYSIN, SYSPRINT, and files;
- the bugs the port finds in the compiler and GOVAX$PLIRTL, fixed in the
  subtask that found them (Decision 22).

## What must be carried forward

- PHASE-135's VMS round builds PCALC on the simh VAX from its `.MAR`
  files.

## Design notes

- **Port order** follows fcalc's `compiles.txt` dependency order
  (FCPLATFORM, FCKINDS, FCMESSAGES, FCVALUES, FCARRAYS, FCLEXER, FCTREE,
  FCSYMBOLS, FCFUNCS, FCPOLY, FCMATRIX, FCEVAL, FCNUMERIC, FCPLOT,
  FCSTATE, FCALC), each module ported with the scripts that exercise it.
- **Floating format**: fcalc is built `/G_FLOATING`; PCALC is compiled
  `/G_FLOAT` so its FLOAT BINARY(53) is the same G_floating, and results
  agree in the last bit where the arithmetic's order is the same.

## Open questions

- PCALC's prompt and message prefix: `pcalc>` and `%PCALC-` (mapped in
  the comparison), or fcalc's own, so the outputs compare unmapped.
- Whether fcalc's HELP text is shared, with a PCALC topic pointing to it.

## Subtasks (provisional)

1. **Survey**: fcalc's modules mapped to PL/I's constructs, the order,
   what PL/I lacks (and how each is written instead), the comparison
   harness.
2. **The harness**: `CALC$IMAGE` in fcalc's procedures (FCALC's tests
   unchanged), `TestPcalcMilestone` running fcalc's scripts on PCALC with
   the program's name mapped, the differences list, shards.
3. **Platform, kinds, messages, values.**
4. **Arrays, lexer, tree.**
5. **Symbols and functions.**
6. **Polynomials and matrices.**
7. **The evaluator.**
8. **Numeric methods.**
9. **Plots and state files.**
10. **The main program**: every script passing.
11. **Every build mode**; the compiler's tools (`/LIST`, `/DEBUG`) on
    PCALC.
12. **Shipping**: `internal/pcalc`, the system volume, SYLOGIN, HELP
    PCALC; PLI.md's PCALC section.

## Progress log

- **2026-11-29:** Planned with Phase 119.
