# Phase 123 — PL/I arithmetic: binary, decimal, and floating point

**Status:** planned (2026-11-29). Needs Phase 121. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 7, 8, 15).

## Goal

Every computational arithmetic type of VAX-11 PL/I, in every expression
and assignment, with PL/I's rules for results:

- **FIXED BINARY(p,q)**, p ≤ 31, with a scale factor q (fractional
  bits), as a byte, word, or longword by p;
- **FIXED DECIMAL(p,q)**, p ≤ 31, as packed decimal, with the VAX's
  packed instructions (`ADDP4`/`ADDP6`, `SUBP`, `MULP`, `DIVP`, `CMPP`,
  `ASHP` for scaling and rounding, `CVTLP`/`CVTPL`);
- **FLOAT BINARY(p)** and **FLOAT DECIMAL(p)** in F, D, G (`/G_FLOAT`),
  and H by precision (the manual's Tables 8-2 and 8-3);
- **derived precision and scale** for `+ - * / **` and prefix operators
  on every pair of types (the 1983 manual's 12.4.1), and the conversions
  between arithmetic types (Appendix A), each made explicit in the IR;
- **the arithmetic built-ins**: ABS, ADD, CEIL, DIVIDE, FLOOR, MAX, MIN,
  MOD, MULTIPLY, ROUND, SIGN, TRUNC, and the arithmetic conversion
  built-ins BINARY, DECIMAL, FIXED, FLOAT;
- **the mathematical built-ins**: ACOS to TANH, radians and degrees,
  through MTHRTL's routines in the argument's format;
- **constants** of every arithmetic form (`1.5E3`, `101B`, `3.25`),
  typed by the manual's rules and folded exactly;
- FIXEDOVERFLOW, OVERFLOW, UNDERFLOW, and ZERODIVIDE arising where the
  hardware or MTHRTL raises them (handled by ON-units from Phase 127).

## Non-goals

- Conversions to and from strings and pictures (Phase 124).
- ON-units (Phase 127): until then a condition reaches VMS's catch-all.
- COMPLEX data: not in VAX-11 PL/I.

## What exists

- `internal/vaxfloat` (every floating format, exact arithmetic), MTHRTL
  (every MTH$ function), the CPU's packed decimal instructions and
  `cpu`'s exported decimal code; OTS$'s powers (`OTS$POWxx`).

## What must be created

- sema's arithmetic type rules (a table of each operation's result base,
  scale, mode, and precision), exact decimal constant folding, `/G_FLOAT`;
- the IR's decimal operations (precision and scale on every node) and
  the generator's packed decimal code, with scratch decimal temporaries
  in the frame;
- FIXED BINARY scaling (shifts, `EMUL`/`EDIV` for exact products and
  quotients);
- GOVAX$PLIRTL routines only where the VAX has no instruction (a decimal `**`
  by an integer, decimal FLOOR and CEIL of negative values if not done in
  line).

## What must be carried forward

- The result-type table is the one place the rules live; Phase 124's
  string conversions extend it, never duplicate it.
- Decisions on rounding and truncation where the manual is terse (FIXED
  division's scale, ROUND of FLOAT values) recorded, unconfirmed where
  they are.

## Design notes

- **Derived precision**: for FIXED `x+y`, precision is
  `1 + max(p1-q1, p2-q2) + max(q1, q2)` and scale `max(q1, q2)`, capped at
  31 (the manual's rules, with the binary and decimal forms of each); the
  doc comment works examples through, including when the cap means
  FIXEDOVERFLOW.
- **Mixed bases**: decimal with binary converts to binary; fixed with
  float to float; each conversion's precision follows Appendix A's
  formulas (`ceil(p*3.32)` and back).
- **Floating precision → format** is one function quoting Table 8-3.
- **Division** of FIXED values by DIVIDE and `/`: PL/I's `/` on FIXED
  values has a scale that can surprise (the manual's examples); tests use
  them.

## Open questions

- The format of FLOAT DECIMAL(16) to (33) under `/G_FLOAT`.
- Whether FIXED BINARY(p) with p ≤ 7 is a byte in VAX-11 PL/I (the manual
  says how many bits; the survey confirms the storage).

## Subtasks (provisional)

1. **Survey**: chapter 8.2, 12.3–12.4, Appendix A's arithmetic part,
   chapter 19's arithmetic and mathematical functions; a table of every
   operation's result type, accepted before code.
2. **Constants and the result-type table** in sema, folded exactly.
3. **FIXED BINARY with scale**: every operator, assignment, comparison.
4. **FIXED DECIMAL**: storage, the packed instructions, scaling and
   rounding, comparisons.
5. **FLOAT** in every format, `/G_FLOAT`, conversions among formats.
6. **Mixed expressions and conversions** between all arithmetic types.
7. **Exponentiation** in every type (OTS$ powers, decimal by repeated
   multiplication).
8. **Arithmetic built-ins** and the arithmetic conversion built-ins.
9. **Mathematical built-ins** through MTHRTL.
10. **End to end**: financial arithmetic in decimal, numeric programs in
    floating point, both paging modes.
11. **Close-out**: PLI-INTERNALS.md's section on arithmetic and packed
    decimal; PLI.md's chapter on data types.

## Progress log

- **2026-11-29:** Planned with Phase 119.
