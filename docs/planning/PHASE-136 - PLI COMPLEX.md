# Phase 136 — COMPLEX data, a govax extension to VAX-11 PL/I

**Status:** planned 2026-12-02, split from the errata (Phase 135, A.10 C1) at
its review: the author asked for COMPLEX as a phase of its own before the
close-out (now Phase 137), with **FIXED as well as FLOAT** and **H_floating**.
Needs Phase 135. Part of the PL/I program laid out in
`PHASE-119 - PLI support.md`. Subtask 1, the survey, begins the phase.

## Goal

Complex arithmetic data, from IBM's PL/I (*Enterprise PL/I for z/OS Language
Reference*, "REAL and COMPLEX attributes", the arithmetic operations, the
conversions, the C format item, and the built-ins COMPLEX, CONJG, IMAG, REAL),
fitted to VAX-11 PL/I as GET and PUT DATA were: accepted without remark, listed
in PLI.md's chapter 19, each fitting to VAX-11 PL/I marked **govax**.

- **Declarations**: the COMPLEX attribute (CPLX) on FIXED BINARY, FIXED
  DECIMAL, FLOAT BINARY, and FLOAT DECIMAL, with REAL its default; COMPLEX
  pictures if the survey finds them worth it. Storage is two parts of the
  same type side by side, real first, as FORTRAN's COMPLEX: F, D, G, and H
  floats, longwords and words for FIXED BINARY, packed decimal for FIXED
  DECIMAL.
- **Constants**: imaginary constants (`27I`, `3.968E10I`, `1011BI`), and
  `38+27I` as an expression the compiler folds.
- **Arithmetic**: `+`, `-`, prefix `-`, `*`, `/`, `**`, and `=`, `^=` only;
  a real operand converted to complex; IBM's derived precisions for complex
  FIXED results; complex FLOAT `*` and `/` by OTS$MULC*/OTS$DIVC* (MTHRTL's
  rules, as VMS FORTRAN computes them), FIXED by IBM's formulas in line;
  `**` by OTS$POWC* and IBM's special cases (the ERROR condition for `0**y`
  with y's real part not positive).
- **Built-ins and pseudovariables**: COMPLEX (CPLX), REAL and IMAG (also as
  pseudovariables), CONJG, ABS; the mathematical built-ins that IBM allows a
  complex argument (SQRT, EXP, LOG, and the trigonometric and hyperbolic ones
  the survey confirms), by MTHRTL's MTH$C*, MTH$CD*, MTH$CG* routines.
- **H_floating**: MTHRTL has no complex H routines; the run-time library
  (PLIGRTL after Phase 135's rename) gets its own, in MACRO, for multiply,
  divide, ABS, SQRT, EXP, LOG, and whatever else complex H needs, held to the
  same accuracy as their G counterparts by an exact model in the tests.
- **Conversions**: complex to real (the imaginary part dropped), real to
  complex, complex to and from character strings (IBM's `real+imagI` form),
  and from bit strings as IBM says.
- **Stream I/O**: PUT and GET LIST (`1.5+2.0I`), the C format item for PUT and
  GET EDIT, PUT and GET DATA (Phase 134).
- **The debugger**: EXAMINE and DEPOSIT of complex variables in PL/I's form.

## Non-goals

- PCALC: it stays pure VAX-11 PL/I (the author, 2026-12-02), and keeps its
  structures of two FLOATs.
- Complex comparisons other than `=` and `^=`, which IBM forbids.
- IBM's built-ins beyond those named, and anything Phase 135 declined.

## What exists

- MTHRTL's and OTS$'s complex routines for F, D, and G (`internal/mthrtl`,
  `internal/librtl`): MTH$CABS to MTH$CGSQRT, OTS$MULCD_R3, OTS$MULCG_R3,
  OTS$DIVC, OTS$DIVCD_R3, OTS$DIVCG_R3, OTS$POWCC, OTS$POWCJ, OTS$POWCDCD_R3,
  OTS$POWCDJ_R3, OTS$POWCGCG_R3, OTS$POWCGJ_R3; `internal/mthrtl/mthfn` for
  folding.
- FORTRAN's COMPLEX in `internal/fortran` (sema, IR, and codegen), whose
  calls and in-line forms are the pattern to follow.
- Phase 135's probe P2 (complex products and quotients on VMS 7.1) as the
  oracle for `*` and `/`; P4, the complex math routines on VMS, belongs here.
- `sema/arith.go`'s one table of result types, the conversions of
  `ir/lowerconvert.go`, GET and PUT's item routines.

## What must be created

- The attribute, constants, and type in `sema`; the result-type rules in
  `arith.go`'s table; conversions; built-ins and pseudovariables.
- The IR's complex forms (a complex value as a pair of temporaries, or a
  pair-sized temporary; the survey decides) and their codegen.
- The run-time library's complex H routines, its complex LIST, EDIT (C), and
  DATA items, and conversions to and from text.
- Corpus programs, each output worked by hand or an independent model:
  arithmetic in every base, scale, and precision, the built-ins, I/O, and a
  numerical program (polynomial roots, an FFT) as complex's showcase.
- P4, if Phase 135's round didn't take it.

## What must be carried forward

- PLI.md's chapter 19 entry and a section of its own; PLI-INTERNALS.md's
  section; HELP PLI.

## Open questions (for the survey)

1. Complex pictures: IBM allows a COMPLEX numeric picture; worth it?
2. Complex FIXED `/`: IBM's formula divides by `C**2 + D**2`, which can
   overflow where the quotient wouldn't; follow IBM exactly?
3. Which mathematical built-ins take a complex argument in IBM's Enterprise
   PL/I, and which only in its older compilers?
4. The C format item's input rules where IBM's text is unclear.
5. Complex FLOAT `*` and `/`: always OTS$MULC*/OTS$DIVC* (VMS FORTRAN's
   rounding, Phase 135's P2), or in line when `/OPTIMIZE`?

## Subtasks (provisional)

1. **Survey** (Part A): IBM's rules cited by page, fitted to VAX-11 PL/I;
   the representation; the routines; the questions answered.
2. **Declarations, constants, and storage**, every base, scale, and format.
3. **Arithmetic and comparisons**, FLOAT then FIXED.
4. **Built-ins and pseudovariables**, and the mathematical built-ins.
5. **Complex H_floating routines** in the run-time library.
6. **Conversions**, strings included.
7. **Stream I/O**: LIST, EDIT's C item, DATA.
8. **The debugger.**
9. **Close-out**: documents, corpus, P4's oracle if run.

## Progress log

- **2026-12-02:** Planned at the errata's review (Phase 135's "The author's
  answers"): FIXED and FLOAT, F to H; PCALC untouched.
