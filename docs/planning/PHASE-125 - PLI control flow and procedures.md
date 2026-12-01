# Phase 125 — PL/I control flow and procedures

**Status:** planned (2026-11-29). Needs Phase 124. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 9, 10).

## Goal

Every control statement and the whole of PL/I's procedure model:

- **DO** in every form (the 1983 manual's 14.1): simple, WHILE, UNTIL,
  controlled with TO, BY, and REPEAT, WHILE and UNTIL together, and lists
  of specifications (`DO I = 1 TO 5, 10 TO 20 BY 2;`), the control
  variable of any arithmetic type; **LEAVE** (with a label);
- **SELECT** with and without an expression, WHEN lists, OTHERWISE;
- **GOTO** to label constants, label arrays (`GOTO L(K);`), and label
  variables, within a block;
- **BEGIN blocks** as routines (`outer.BEGIN$n`) with their own frames;
- **internal procedures** nested to any depth, reaching outer blocks'
  AUTOMATIC variables through the static link (Decision 10);
- **recursion**, every procedure;
- **parameters and arguments**: by reference, dummy arguments for
  mismatched types and expressions, `*` extents through descriptors
  (and, from Phase 124's review, AUTOMATIC CHARACTER and BIT lengths that
  are expressions, on the stack at block entry),
  structures and arrays as arguments, ENTRY declarations with parameter
  descriptors checked against calls;
- **functions**: RETURNS of every type, values in R0/R1 or through a
  hidden argument; **RETURN** with and without a value;
- **ENTRY statements** (alternate entry points), **entry constants and
  variables**, ENTRY values of nested procedures (address and frame);
- **calls to non-PL/I procedures**: VALUE, REFERENCE, the DESCRIPTOR
  built-in, ANY, OPTIONS(VARIABLE), omitted trailing arguments;
- **STOP**, and a main procedure's RETURN of a status.

## Non-goals

- GOTO out of a block (non-local GOTO): Phase 127, with unwinding.
- Calls to VMS services through govax's definition modules (Phase 130);
  hand-written ENTRY declarations work from this phase.

## What exists

- Phase 120's routine-per-block IR and frames; FORTRAN's descriptor and
  hidden-result code as models; Fortran 90's host association through a
  frame pointer (PHASE-103) as a model of the static link.

## What must be created

- sema's procedure model (parameters, argument matching, dummy argument
  rules, ENTRY and RETURNS checking), label and entry values;
- the IR's static links and up-level references, calls with R1 set,
  descriptor building for `*` parameters;
- the generator's CASEL tables for label arrays and SELECT on integers.

## What must be carried forward

- LABEL and ENTRY values are two longwords (address, frame) everywhere,
  so Phase 127's non-local GOTO and ON-units use them unchanged.
- The answer to an internal procedure passed to non-PL/I code (a thunk
  or a refusal), settled in the survey.
- A FIXED power of a small constant (PHASE-123's A.6, cases A and B) is
  written by sema as its products, the base's expression once per factor
  (`sema/power.go`'s `products`). Once a function reference can be an
  operand, `F(X)**3` must call F once: the products read one value held
  in a temporary.

## Design notes

- **The static link**: a nested block's caller puts the parent frame's
  FP in R1; the callee's entry code stores R1 in a frame cell; a
  reference `n` levels out loads the chain `n` times (or, under
  `/OPTIMIZE`, once per routine into a register).
- **Dummy arguments** are made when an argument is an expression, a
  constant, or of a type not identical to the parameter's descriptor; the
  manual's 13.1.8.2 lists when, and the compiler says so in a comment.
- **DO's iteration** follows 14.1.4: the TO and BY values are evaluated
  once, the test made by the sign of BY.

## Open questions

- An internal procedure as an AST or handler argument to a VMS service
  (needs a static link VMS can't supply).
- The precision of a DO's control variable increments when it is FIXED
  DECIMAL with a FLOAT BY.

## Subtasks (provisional)

1. **Survey**: chapters 13 and 14, User's Guide chapter 14, and the
   calling decisions written as Part A.
2. **Every DO form and LEAVE.**
3. **SELECT and GOTO** with label constants, arrays, and variables.
4. **BEGIN blocks** as routines.
5. **Internal procedures and static links.**
6. **Parameters, arguments, and dummy arguments**; `*` extents; run-time
   extents of AUTOMATIC strings (Phase 124's review).
7. **Functions and RETURNS** of every type.
8. **ENTRY statements, entry constants and variables.**
9. **Non-PL/I calls**: VALUE, REFERENCE, DESCRIPTOR, ANY,
   OPTIONS(VARIABLE), a MACRO and a FORTRAN routine called and calling
   back. Calling FORTRAN is a test the author asked for along the way
   (PHASE-119's review, answer 5): a corpus program links a FORTRAN
   routine compiled by govax's FORTRAN, passing numbers, CHARACTER
   arguments by descriptor, and arrays.
10. **End to end**: recursive algorithms (a tree walk, the Ackermann
    function, Towers of Hanoi), nested procedures sharing variables.
11. **Close-out**: PLI-INTERNALS.md's section on blocks, frames, and
    calls; PLI.md's chapter on procedures.

## Progress log

- **2026-11-29:** Planned with Phase 119.
