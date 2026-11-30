# Phase 131 — the PL/I optimizer

**Status:** planned (2026-11-29). Needs Phase 130. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 8, 20).

## Goal

`/OPTIMIZE`, with the passes FORTRAN's optimizer (PHASE-84) showed to pay
off, adapted to PL/I's IR and to what PL/I programs do most:

- constant forwarding and dead code, unreachable blocks;
- local common subexpressions, loop-invariant motion (with PL/I's
  aliasing: BASED and DEFINED variables, parameters by reference,
  EXTERNAL data, and ON-units that may read any variable of their
  establishing block);
- register allocation for loop variables, frame addresses, and static
  links (an outer frame's FP loaded once per routine);
- loop forms (`AOBLEQ`, `SOBGTR`, `ACBL`) and rotated loops;
- packed decimal temporaries reused, string moves of known short length
  as moves of a longword or quadword;
- `macgen`'s peephole and branch passes, shared with FORTRAN.

## Non-goals

- Inter-procedural optimization.

## What exists

- `internal/fortran/opt` as the model (its analyses: graphs, dominators,
  loops, places and conflicts, liveness); `internal/macgen`'s code
  passes.

## What must be created

- `internal/pli/opt`: the analyses for PL/I's IR and the passes; every
  corpus program run both ways (`optimizerModes`), its gains logged.

## What must be carried forward

- Every corpus program prints the same both ways; `/OPTIMIZE` the
  default once that holds (the review's question 7).

## Design notes

- **ON-units constrain motion**: a variable an ON-unit of the block may
  read (any variable of the establishing block and its parents) must be
  in memory at any point a condition can be raised; the optimizer treats
  a statement that can raise one as a use of those variables.

## Open questions

- Which of FORTRAN's analyses move to a shared package and which are
  copied (decided in the survey, with FORTRAN's output unchanged).

## Subtasks (provisional)

1. **Survey**: what the corpus spends its instructions on (the same
   measuring method as PHASE-84's), and the aliasing rules.
2. **The pass framework**, `/[NO]OPTIMIZE`, the corpus both ways.
3. **Analyses**: graph, loops, places, effects (ON-units and pointers).
4. **Forwarding and dead code.**
5. **Common subexpressions and loop invariants.**
6. **Register allocation.**
7. **Loop forms and decimal and string strength reduction.**
8. **Close-out**: `/OPTIMIZE` the default, PLI-INTERNALS.md's section,
   PLI.md's.

## Progress log

- **2026-11-29:** Planned with Phase 119.
