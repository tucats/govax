# Phase 136 — COMPLEX data, a govax extension to VAX-11 PL/I

**Status:** done 2026-12-02 ("Where things stand" is the follow-up list);
planned 2026-12-02, split from the errata (Phase 135, A.10 C1) at its
review: the author asked for COMPLEX as a phase of its own before the
close-out (now Phase 137), with **FIXED as well as FLOAT** and **H_floating**.
Needs Phase 135. Part of the PL/I program laid out in
`PHASE-119 - PLI support.md`. The author asked for the whole phase to be
run with the survey's recommendations as its decisions (Part A's A.11).

## Goal

Complex arithmetic data, from IBM's PL/I (*Enterprise PL/I for z/OS Language
Reference*, "REAL and COMPLEX attributes", the arithmetic operations, the
conversions, the C format item, and the built-ins COMPLEX, CONJG, IMAG, REAL),
fitted to VAX-11 PL/I as GET and PUT DATA were: accepted without remark, listed
in PLI-MANUAL.md's chapter 19, each fitting to VAX-11 PL/I marked **govax**.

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

- PLI-MANUAL.md's chapter 19 entry and a section of its own; PLI-INTERNALS.md's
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
   the representation; the routines; the questions answered. (done
   2026-12-02)
2. **Declarations, constants, and storage**, every base, scale, and format.
   (done 2026-12-02)
3. **Arithmetic and comparisons**, FLOAT then FIXED. (done 2026-12-02)
4. **Built-ins and pseudovariables**, and the mathematical built-ins.
   (done 2026-12-02)
5. **Complex H_floating routines** in the run-time library. (done
   2026-12-02)
6. **Conversions**, strings included. (done 2026-12-02)
7. **Stream I/O**: LIST, EDIT's C item, DATA. (done 2026-12-02)
8. **The debugger.** (done 2026-12-02)
9. **Close-out**: documents, corpus, P4's oracle if run. (done 2026-12-02)

## Progress log

- **2026-12-02:** Planned at the errata's review (Phase 135's "The author's
  answers"): FIXED and FLOAT, F to H; PCALC untouched.
- **2026-12-02:** Subtask 1, the survey, Part A below. The author asked for
  the whole phase to be run with the survey's recommendations as its
  decisions (A.11), so there is no review stop. The questions are answered
  in A.10; complex pictures declined; P4 not written (mth77 already holds
  MTHRTL's complex routines against VMS: A.9).
- **2026-12-02:** Subtask 2, declarations, constants, and storage.
  `sema.Complex` is a kind of its own, the part's kind in `Type.Part`
  (`ComplexOf`, `Real`, `IsComplex`, `IsNumeric`): twice the part's size,
  the part's alignment, `COMPLEX FLOAT BINARY(24)` in messages and the
  storage map. The attributes COMPLEX (CPLX) and REAL fill a mode field,
  an arithmetic word as FIXED is, so COMPLEX with PICTURE or CHARACTER is
  ATTRCONFLICT and COMPLEX alone is COMPLEX FIXED BINARY(31). The lexer
  reads IBM's I after a number (`Token.Imaginary`); `1011BI` is NOBINCONST.
  Sema's `complex.go` has the three forms of A.11's decision 2 (`Pair`,
  `Part`, `ComplexOp`) and `Placed`, the IR's already-computed place; an
  imaginary constant is a `Pair` with a 0 real part, and conversions
  (`convertComplex`) go part by part, a real value's imaginary part 0, a
  complex value's real part to a real target. The IR's `lowercomplex.go`
  stores a `Pair` part by part (the real part through a temporary when
  neither part is a constant), copies a place whole, holds a complex value
  for several targets, and lays a structure's complex member out at twice
  its part (`storageBits`); STATIC INITIAL writes both parts. COMPLEXUSE,
  a new message, refuses a complex DO control variable, subscript, or
  ordered comparison. `ir.Floating` has a `Complex` flag, its `Size` doubled,
  for the calls subtasks 3 and 4 make. Tests: lex `TestImaginary`, sema
  golden `complexdcl`, corpus `cplxdcl`.
- **2026-12-02:** Subtask 3, arithmetic and comparisons. `complexArith`
  types `+ - * /` with a complex operand by A.4 (the operands' parts in the
  analyzer's own `arithmetic`, each result part converted to the derived
  part type), a real operand's zero part dropping out; a FIXED quotient is
  IBM's formula in FIXED, its denominator `Shared`; a FLOAT one a
  `ComplexOp` the IR lowers to a complex `Power` (OTS$DIVC, OTS$DIVCD_R3,
  OTS$DIVCG_R3, by value) or, for H, a `MathCall` of PLIG$DIVCH; two
  constants fold as OTS$DIVCx computes (`ComplexDivScaled`). `=` and `^=`
  compare the parts, `&` or `|`, folded where a part is constant; any
  other comparison is COMPLEXUSE. `**` (`complexPower`): a complex FIXED
  base to a small unsigned constant is its products (cases A and B), an
  integer exponent a `ComplexPowInt` (OTS$POWCJ, OTS$POWCDJ_R3,
  OTS$POWCGJ_R3, PLIG$CHPOWJ for H), folded for constants by
  `PowerBySquaring` of the step forms, and any other a `ComplexPow` of
  PLIGRTL's new PLIG$CPOWF, CPOWD, and CPOWG (PLIRTL_COMPLEX.MAR, vector
  592 to 608, GSMATCH 1,42), which settle IBM's special cases (0 to a
  power whose real part is above 0 and imaginary part 0 is 0; any other
  power of 0 signals MTH$_UNDEXP, ERROR) before OTS$POWCC's kind. The code
  generator's `Power` and `MathCall` take a complex `Floating`, its size
  doubled (a D or G complex result through a hidden first argument).
  BUILDPLIGRTL.COM assembles the new module; PCALC.EXE rebuilt for the
  GSMATCH. Tests: sema golden `complexarith`, corpus `cplxarith`.
- **2026-12-02:** Subtask 4, the built-ins (sema's `complexfns.go`).
  COMPLEX and CPLX (two real arguments, their common base and scale, IBM's
  FIXED precision: the sum's without its carry digit), REAL and IMAG (a
  real argument's parts itself and 0), both pseudovariables of a complex
  variable or element (a `Part` as the target), CONJG, and ABS: complex
  FLOAT by a `BuiltinCall` of FnAbs that the IR lowers to MTH$CABS's kind
  (PLIG$CHABS for H), complex FIXED in FLOAT of its base and precision,
  truncated to FIXED(min(31,p+1),q). SQRT, EXP, LOG, SIN, and COS are a
  `ComplexOp` of MTH$Cx (`ir.ComplexFunction` names the routine); TAN,
  SINH, COSH, TANH, ATANH, and ATAN are written from real functions and
  complex operations as A.11's decision 4 has them, so they work in every
  format at once. Any other built-in given a complex argument, and ATAN
  with two arguments, is COMPLEXUSE (worded now "a complex value isn't
  allowed %s"). The functions of complex constants aren't folded (no
  complex model in `mthfn`). Tests: sema golden `complexfns`, corpus
  `cplxfns` (D_floating, six decimals, checked against Python's cmath).
- **2026-12-02:** Subtask 5, the complex H_floating routines. PLIRTL_COMPLEX
  has PLIG$DIVCH, PLIG$CHABS, CHSQRT, CHEXP, CHLOG, CHSIN, CHCOS, CHPOWJ,
  CHPOW, and CPOWH (IBM's special cases, then CHPOW), vector 616 to 688,
  GSMATCH 1,43: FTNRTL's FTN$CH routines' instructions in the same order
  (so PL/I and FORTRAN agree), composed from MTHRTL's real H routines.
  `MathCall` gained `Long`, a longword by reference after the floating
  arguments (CHPOWJ's exponent), which the optimizer reads as such; the
  optimizer's `floatPlace` now sizes a complex operand as both parts (it
  had taken the format's size, half a complex value: a store of the
  imaginary part could have been thought dead). ABS of a complex value
  now honours the place its caller asks it computed into (`X = ABS(Z)` had
  stored nothing). `TestPLIComplexHAccuracy` (internal/console) runs every
  routine on six arguments under /G_FLOAT, with MTHRTL's G routines beside
  them, reads each result's bits (UNSPEC through B4), and measures it
  against a 400-bit model (`mthfn`'s big functions): G within 1 unit of
  the last place at the value's modulus, H within 8 (measured: every
  function within 1 but the complex power, 5.8, its EXP magnifying LOG's
  last-place error). Variant `cplxfmts`, with and without /G_FLOAT.
  PCALC.EXE rebuilt.
- **2026-12-02:** Subtask 6, conversions to and from text. A complex value
  becomes IBM's text (A.6), the real part as a real one's, then the
  imaginary part always signed and I, no blanks between, right-justified
  in twice the real part's width and 1 (IBM's 2p+7 for FIXED DECIMAL,
  2p+17 for FLOAT DECIMAL; `TextLength`): a constant now
  (`ComplexTextForm`), anything else by PLIG$CVT_TEXT, which takes A.11's
  class 192 descriptor (`ir.ClassComplex`, built in the frame by
  `complexItem` from the parts' class SD prototypes) and calls the new
  PLIG$$COMPLEX_TEXT (global, not in the vector). A string becomes a
  complex value split at its central sign (`SplitComplex`, PLIGRTL's
  COMPLEX_FROM_TEXT the same rule), each part read as a real number: a
  constant now, anything else by PLIG$CVT_FROM_TEXT with a class 192
  target. BIT and PICTURE take the real part. PUT LIST of a complex value
  already writes its text (PLIG$IO_PUT's class 192 branch), each part whole
  as a real item's. A bug in the first PLIG$$COMPLEX_TEXT: the FIXEDOVERFLOW
  check's ASHP changed the registers R0 and R1 were saved in, so FIXED
  BINARY parts lost their text; they are saved on the stack. A real target
  given complex text still reads the whole as a real number (CONVERSION),
  where IBM reads the real part only: left for the close-out's list.
  Tests: sema golden `complextext`, corpus `cplxtext` (with `.msg`).
- **2026-12-02:** Subtask 7, stream I/O. PUT LIST and PUT DATA write a
  complex item's text through its class 192 descriptor (subtask 6); GET
  LIST and GET DATA read a field and convert it as a string to a complex
  target (GET's `kind` 1, as for a real number; the sema check of a GET's
  target takes complex types). A complex FIXED BINARY target is read into
  a complex FIXED DECIMAL(31, max(q,0)) first, PLIG$CVT_FROM_TEXT reading
  packed and floating parts only (as a real FIXED BINARY one is). EDIT
  gives a complex item's parts to the next two data format items, real
  then imaginary, each a real item (`ioEdit`, `putParts`, and
  `getScalar`'s split), with no change to PLIGRTL. IBM's C item is parsed
  as a format item holding its items, `C(x)` or `C(x,y)`, which sema makes
  a group of two, the one item twice or the two in order (A.10's question
  4); an item that isn't F, E, or P, or has a factor, is FORMATCPLX, a new
  message. Tests: sema golden `complexio`, corpus `cplxio`.
- **2026-12-02:** Subtask 8, the debugger. The PL/I table's type word for a
  complex variable is X and its part's (`XFLG`, `XFD7,2`, `XFB2`;
  dbgtable's list of words says so); the debugger reads it as the part's
  type twice. EXAMINE and EVALUATE show PL/I's form, the real part as its
  type shows it, the imaginary part signed, then I (`1.500000000000000+
  2.000000000000000I`, `7-3I`); DEPOSIT reads that form, an imaginary part
  alone, or a real part alone (`splitComplex`, sema's rule), each part as
  its type reads it. The debugger's command line takes a value such as
  `2-10I`, not one with an exponent before the I. Test:
  `TestPLIComplexVariables` (internal/debugger), both ways of /OPTIMIZE.
- **2026-12-02:** Subtask 9, the close-out. A real target given a complex
  value's text now takes its real part, IBM's rule, the gap subtask 6 left:
  PLIG$CVT_FROM_TEXT's REAL_ONLY, and sema's constant folding by
  `SplitComplex` (corpus `cplxtext` extended). The showcase, corpus
  `cplxdemo`: the roots of x**4 - 6x**3 + 23x**2 - 34x + 26 by the
  Durand-Kerner method, a RETURNS(COMPLEX ...) function evaluating it, and
  a radix-2 FFT of eight samples and its inverse, the twiddles
  COMPLEX(COS, SIN), each value in thousandths (worked by Python: the roots
  1±i and 2±3i, the DFT by its sums). Documents: PLI-MANUAL.md's new 6.11
  (declarations, constants, arithmetic, comparison, the built-ins,
  conversions, I/O, debugging), chapter 19's entry, 10.6's C item, 14's
  PLIRTL_COMPLEX routines and the class 192 descriptor, 16.5's EXAMINE and
  DEPOSIT; PLI-INTERNALS.md's section 20; HELP PLI EXTENSIONS COMPLEX;
  PLAN.md's index and summary; the errata's C1 marked resolved where it
  was written. P4 wasn't run (A.9).

## Where things stand

- **Complex pictures** are declined (A.10's question 1): COMPLEX with
  PICTURE is ATTRCONFLICT. VAX-11 PL/I's pictures are FIXED DECIMAL only.
- **Built-ins beyond A.5's list** take real arguments only (COMPLEXUSE):
  ADD, SUBTRACT, MULTIPLY, DIVIDE, PRECISION, the conversion built-ins
  (BINARY, DECIMAL, FIXED, FLOAT), MAX, MIN, and the rest, where IBM gives
  some of them complex results. ATAN with two arguments is real only, as
  IBM's is.
- **Constant folding**: the mathematical functions of complex constants,
  and ABS of one, are left to the program (`mthfn` has no complex model);
  quotients, integer powers, and everything FIXED fold.
- **Accuracy at the edges**: TAN, TANH, SINH, COSH of a complex value
  overflow where COSH or SINH of twice the imaginary (or real) part does,
  though TAN tends to ±i; ATANH and ATAN fail at ±1 and ±i through LOG's
  0 (IBM: "ABS(x) < 1"). A FIXED quotient overflows where its denominator
  C**2 + D**2 does (IBM's formula, A.10's question 2).
- **The debugger's command line** takes `2-10I` but not a part written
  with an exponent (`2-1E1I`), which its grammar splits.
- **Unconfirmed** (no VAX-11 PL/I has COMPLEX to compare with, and IBM's
  text leaves them open): the text of a complex FIXED BINARY value (its
  real part's converted precision's width), LIST's placing of a complex
  item as one item, EDIT's C item met by a real item (the real item takes
  its first format item, the next data item its second), DATA's form `Z=1.5+2I`, and IBM's older C(x,y) taken beside
  Enterprise PL/I's C(x).
- **Phase 137's VMS round** can't build the `cplx*` programs with VAX-11
  PL/I; they are govax-only, as the `data*` programs are.

# Part A — the survey (2026-12-02)

What complex data must do, from IBM's *Enterprise PL/I for z/OS Language
Reference*, V5.3 (2019; `IBM_PL1_Language_Standard.pdf` and its OCR text),
cited by its book page. Neither VAX manual has it: *Programming in VAX-11
PL/I* (1983) has no COMPLEX attribute, no imaginary constant, and none of
the built-ins (19.2), so every rule here is IBM's, fitted to VAX-11 PL/I
where the two meet, each fitting marked **govax**. Nothing on VMS can be
probed but MTHRTL, which Phase 77's mth77 already holds (A.9).

## A.1 Where govax stands

- **FORTRAN's COMPLEX** (Phase 78, `internal/fortran/ir/lowercomplex.go`)
  splits a complex expression into a real part's tree and an imaginary
  part's: `+` and `-` part by part, a COMPLEX*8 or COMPLEX*32 product in
  line, D and G products by OTS$MULCD_R3/OTS$MULCG_R3, quotients by
  OTS$DIVC/DIVCD_R3/DIVCG_R3 and FTNRTL's FTN$DIVCH, a quotient by a REAL
  part by part, powers by OTS$POWC*.
- **Phase 135's P2** showed VMS 7.1's OTS$MULCG_R3 and OTS$DIVCG_R3 compute
  an instruction at a time, each product rounded (`vaxfloat.ComplexMulSteps`,
  `ComplexDivScaled`): an in-line product of MULx3, MULx3, SUBx3 (and
  MULx3, MULx3, ADDx3) is the routine's value bit for bit.
- **FTNRTL** has the complex H routines MTHRTL lacks, in MACRO, written
  for Fortran 90's COMPLEX(16) and tested there: FTN$DIVCH, FTN$CHABS,
  CHSQRT, CHEXP, CHLOG, CHSIN, CHCOS, CHPOWJ, CHPOW.
- **The PL/I compiler** has no mode: `sema.Type` is a kind (FIXED BINARY,
  FIXED DECIMAL, FLOAT BINARY, FLOAT DECIMAL, ...) and a precision; the IR
  is three-address over memory places (`Floating`, `Packed`, longwords),
  each operation's operands lined up to its derived type.

## A.2 Declarations and storage (24, 158)

- **REAL and COMPLEX** (abbreviation CPLX) are the mode attributes of
  arithmetic data; REAL is the default (24). "For a variable representing
  complex data items, the base, scale, and precision of the two parts are
  identical."
- **Storage**: "Complex data requires twice as much storage as its real
  counterpart, but the alignment requirements are the same" (158). So a
  COMPLEX FLOAT BINARY(24) is two F_floating longwords, real part first,
  FORTRAN's COMPLEX*8; COMPLEX FIXED BINARY(15) two words; COMPLEX FIXED
  DECIMAL(7,2) two 4-byte packed fields side by side.
- **Defaults** (**govax**): VAX-11 PL/I completes an arithmetic set by
  Table 8-1 (FIXED BINARY(31) for a set with no scale and no base); COMPLEX
  is one more arithmetic word, so `DCL Z COMPLEX;` is COMPLEX FIXED
  BINARY(31), `DCL Z COMPLEX FLOAT;` COMPLEX FLOAT BINARY(24).
- **Pictures** (24): IBM allows COMPLEX with "a single picture
  specification" for both parts. VAX-11 PL/I's pictures are FIXED DECIMAL
  only, and a complex picture is rare: **declined** (question 1), COMPLEX
  with PICTURE an error.
- Arrays, structures' members, BASED, CONTROLLED, DEFINED (on a complex
  base of the same type), parameters, and RETURNS may be complex; VALUE
  and GLOBALDEF VALUE may not (no longword holds one).

## A.3 Constants (24)

"An imaginary constant is written as a real constant of any type
immediately followed by the letter I": `27I`, `3.968E10I`, `11011.01BI`.
Its real part is zero. A complex value with a real part is the expression
`38+27I`, which the compiler folds. **govax**: `27I` is COMPLEX FIXED
DECIMAL(2,0) (27's type, the mode complex), `3.968E10I` COMPLEX FLOAT
DECIMAL(4); `1011BI` is reported as `1011B` is (NOBINCONST: VAX-11 PL/I
has no binary constants). The I is one letter, upper or lower case, and
the lexer reads it as part of the number (`27I` can't run into a name
any more than `27E1` can).

## A.4 Arithmetic (24, 54–61, 63)

- **Mode** (54): "If the modes of the two operands differ, the real
  operand is converted to complex mode by acquiring an imaginary part of
  zero with the same base, scale, and precision as the real part", except
  for an exponent that is real FIXED with scale 0. Base, scale, and
  precision follow the real rules, so **a complex result's type is the
  real derived type of the operands' parts, complex** (`arith.go`'s
  table, unchanged).
- **The formulas** (24): with y = complex(A,B), z = complex(C,D),
  `y*z = (A*C - B*D, B*C + A*D)` and
  `y/z = ((A*C + B*D)/(C**2 + D**2), (B*C - A*D)/(C**2 + D**2))`;
  "Computational conditions can be raised during these calculations."
  `+`, `-`, and prefix `-` work part by part.
- **Powers** (59–61): Table 30's cases A and B (a FIXED base to an
  integer n: FIXED, p = (p1+1)*n-1) and C (a FLOAT base to a FIXED(p,0)
  exponent: FLOAT) hold for complex bases; the special cases in complex
  mode: x = 0 with Re(y) > 0 and Im(y) = 0 is 0; x = 0 with Re(y) <= 0
  or Im(y) ^= 0 is the ERROR condition; x ^= 0 with y = 0 is 1.
- **Comparison** (63): "Only the operators =, ^=, and <> are valid for
  comparison of operands that are complex numbers."

## A.5 Built-ins and pseudovariables (394–536)

| Built-in | IBM's rule | page |
| -------- | ---------- | ---- |
| COMPLEX(x,y), CPLX | x, y real; the common base and scale; FIXED precision `(min(N,max(p1-q1,p2-q2)+max(q1,q2)),max(q1,q2))`; FLOAT the longer | 416 |
| REAL(x), IMAG(x) | the part, real, with x's base, scale, precision; a real x is converted to complex (IMAG 0) | 444, 514 |
| REAL(x) =, IMAG(x) = | pseudovariables of a complex reference: "assigns a real value or the real part of a complex value" | 444, 515 |
| CONJG(x) | the imaginary part's sign reversed; x's type, complex | 417 |
| ABS(x) | REAL; x's base, scale, precision, except COMPLEX FIXED(p,q): REAL FIXED(min(n,p+1),q) | 394 |
| SQRT, EXP, LOG, SIN, COS, TAN, SINH, COSH, TANH, ATANH | "the base, mode, and precision of x" | 399–536 |
| ATAN(x) | "the base and precision of x" (mode unsaid; IBM's older compilers took a complex x); ATAN(x,y) real only | 398 |
| ACOS, ASIN, LOG2, LOG10, the D functions, ATAN(x,y) | real expressions only | 394–536 |

## A.6 Conversions (75–87)

- Complex to real: "the imaginary part is ignored"; real to complex: "the
  imaginary part is zero" (75).
- **To CHARACTER** (82–83): the real part is converted as a real source;
  then the imaginary part, "always signed", with I appended, "no blanks
  between its elements": FIXED DECIMAL(2,1) `1.2+0.3I` is `'bbb1.2+0.3I'`,
  FLOAT DECIMAL(5) `17.3+1.5I` is `'b1.7300E+0001+1.5000E+0000I'`.
- **From CHARACTER** (78): "a valid arithmetic constant or complex
  expression", no blank "between the end of the real part and the sign
  preceding the imaginary part"; to a real target only the real part is
  read (and the imaginary part not checked).
- **To BIT** (83): the real part, "the imaginary part is also ignored";
  from BIT, real, an imaginary part of 0.

## A.7 Stream I/O (298, 307–308, 313)

- "If a data-list item is of complex mode, the real part is transmitted
  before the imaginary part" (298).
- **LIST** (307–308): output is the item converted to characters (A.6);
  input is "an arithmetic constant or complex expression", no blank before
  or after its central sign.
- **The C format item** (313): `C(real-format-item)`, an F, E, or P item
  describing both parts (IBM's older compilers took `C(item1, item2)`, one
  for each part, and the text still says "if a second real format item is
  specified"). On input an I in the field is CONVERSION; on output no I
  is written, and an F or E item writes the imaginary part's sign only
  when it is negative.
- **DATA** (Phase 134): `Z=1.5+2.0I`, the LIST form.

## A.8 The run-time routines

| Format | `*` | `/` | `**` integer | `**` complex | ABS, SQRT, EXP, LOG, SIN, COS |
| ------ | --- | --- | ------------ | ------------ | ------------------------------ |
| F | in line | OTS$DIVC | OTS$POWCJ | OTS$POWCC | MTH$CABS, CSQRT, CEXP, CLOG, CSIN, CCOS |
| D | in line | OTS$DIVCD_R3 | OTS$POWCDJ_R3 | OTS$POWCDCD_R3 | MTH$CDABS ... CDCOS |
| G | in line | OTS$DIVCG_R3 | OTS$POWCGJ_R3 | OTS$POWCGCG_R3 | MTH$CGABS ... CGCOS |
| H | in line | PLIG$DIVCH | PLIG$CHPOWJ | PLIG$CHPOW | PLIG$CHABS ... CHCOS |

MTHRTL's conventions: OTS$DIVC* and OTS$POWC* take the parts by value and
return them in R0 to R3 (F in R0:R1); MTH$Cx (F) takes z's address and
returns R0:R1, MTH$CDx and CGx take the result's address first, as an H
routine takes it; MTH$CABS and its kind take z's address and return a
real in R0 (R0:R1). The H routines are FTNRTL's, which PLIGRTL gets its
own copies of, named PLIG$ (A.12's 4).

## A.9 P4

**Not written.** Phase 77's mth77 already calls every complex routine of
A.8's F, D, and G rows on VMS 7.1 (MTH$CSQRT to MTH$CGCOS, OTS$DIVC*,
OTS$MULC*, OTS$POWC*), at the formats' limits, on the negative real axis
(`MTH$CGSQRT(RES,(-1.0,0.0))`), and in a sweep of 8 arguments each, and
`TestMTH77Oracle` holds govax's MTHRTL to it. The H routines aren't VMS's
to probe.

## A.10 The questions answered

1. **Complex pictures**: declined (A.2), an error.
2. **Complex FIXED `/`**: IBM's formula exactly, the denominator
   `C**2 + D**2` computed in FIXED, so a quotient whose divisor's squares
   overflow is FIXEDOVERFLOW where the quotient itself would fit: "the
   computational conditions can be raised". PLI-MANUAL.md says so.
3. **The mathematical built-ins**: A.5's table. Complex SQRT, EXP, LOG,
   SIN, COS, TAN, SINH, COSH, TANH, ATAN (one argument), and ATANH; the
   rest real only.
4. **C on input**: each part is read by its format item from its own
   field, as two real items; an I in either is CONVERSION (the F and E
   items' own rule).
5. **FLOAT `*` and `/`**: `*` in line for every format, since P2 shows
   OTS$MULCx's value is the in-line steps' bit for bit, and F and H have
   no routine anyway; `/` always by the routine (A.8), whose scaling of
   the divisor an in-line form would have to repeat. A product or quotient
   by a **real** operand works part by part, as govax's FORTRAN does: for
   FIXED that is IBM's formula's value exactly (the zero part drops out
   of every product and sum), and for FLOAT it is the more exact.

## A.11 Decisions (the author's leave to decide, 2026-12-02)

1. **A complex type is a kind of its own**, `sema.Complex`, its part's
   kind in `Type.Part` and the part's precision, scale, and format in the
   usual fields. Every path that takes an arithmetic value (`IsArithmetic`)
   refuses a complex one until it is taught it, so nothing treats a
   complex value as its real part by accident. `Real()` is the part's
   type, `ComplexOf(t)` the complex type of a real one.
2. **Sema splits**, not the IR. A complex expression is one of three
   forms: a **place** (a variable, element, function's value), whose parts
   are `Part` nodes (the place, offset to its imaginary half); a
   **`Pair`** of two real expressions, its parts, which sema builds with
   its own `arithmetic` (so derived types, conversions, FIXED's scales,
   and constant folding are the real ones); or a **`ComplexOp`**, a value
   the IR computes into a temporary by a routine (A.8's calls). An
   operand whose part is used twice (a product's, a quotient's) is
   `Shared`, computed once. A constant `38+27I` folds to a `Pair` of two
   constants.
3. **The IR** stores a `Pair` part by part, the real part into a
   temporary first when the target might be an operand (`Z = Z*W`), and
   computes a `ComplexOp` by a `MathCall` (complex form) or a new
   `ComplexCall` (the by-value OTS$ routines).
4. **H_floating**: PLIGRTL gets FTNRTL's nine routines as PLIG$DIVCH,
   PLIG$CHABS, CHSQRT, CHEXP, CHLOG, CHSIN, CHCOS, CHPOWJ, CHPOW, and
   PLIG$CPOW, IBM's special cases (A.4) before the OTS$POWC* or CHPOW
   call. TAN, SINH, COSH, TANH, ATAN, and ATANH of a complex x, which
   MTHRTL has for no format, sema writes from real functions and complex
   operations, the same for every format:
   SINH(a,b) = (SINH a·COS b, COSH a·SIN b);
   COSH(a,b) = (COSH a·COS b, SINH a·SIN b);
   TAN(a,b) = (SIN 2a, SINH 2b) / (COS 2a + COSH 2b);
   TANH(a,b) = (SINH 2a, SIN 2b) / (COSH 2a + COS 2b);
   ATANH(z) = LOG((1+z)/(1-z))/2 (IBM's own formula, 399);
   ATAN(z) = -i·ATANH(i·z).
5. **FIXED**: `*` and `/` by IBM's formulas in line, in FIXED; ABS of a
   complex FIXED value is computed in FLOAT (its parts' digits, as a real
   FIXED's mathematical built-ins are) and truncated to IBM's
   FIXED(min(n,p+1),q); the mathematical built-ins take it converted to
   FLOAT; a power to a small unsigned integer constant is its products
   (`power.go`), any other converted to FLOAT.
6. **Stream I/O and text**: one govax descriptor for a complex value,
   class 192 (the calling standard leaves 192 to 255 to users): a
   longword (length 0, dtype 0, class 192), then the real part's class SD
   descriptor and the imaginary part's, 28 bytes. PLIG$IO_PUT,
   PLIG$IO_GET, PLIG$CVT_TEXT, PLIG$CVT_FROM_TEXT, and EDIT's items take
   it beside the others, so LIST, DATA, EDIT, and assignment to and from
   CHARACTER share one text form (A.6). The C item compiles to its
   format item twice (or its two items), and EDIT gives a complex item's
   parts to the next two items.
7. **The debugger**: the table's type code is `X` and the part's (`XFLG`,
   `XFD7,2`, `XFB2`); EXAMINE shows A.6's form; DEPOSIT takes `a+bI`,
   `bI`, or `a`.
8. **What a complex value may not do** (each `%PLIG-E-COMPLEXUSE`, a new
   message naming the use): be compared by `<`, `>`, and the rest; be a
   DO's control variable or its TO, BY, or start; be a subscript, an
   iteration factor, a length, or any other integer; be an argument of a
   built-in that A.5 doesn't list; be a BIT or CHARACTER operator's
   operand (it converts, as a real number does, by A.6).

## A.12 Subtasks, refined

1. Survey (this part).
2. **Declarations, constants, and storage**: `sema.Complex`, the
   attributes, the lexer's I, `Pair` constants, sizes and the storage map,
   INITIAL, parameters and RETURNS; assignment of a complex place or
   constant.
3. **Arithmetic and comparisons**: `Pair`, `Part`, `Shared`; `+ - *`,
   prefix `-`, `/` (FIXED by IBM, FLOAT by OTS$DIVC*), `=` and `^=`,
   conversions between complex types and from real; then `**`.
4. **Built-ins and pseudovariables**: COMPLEX, REAL, IMAG (both ways),
   CONJG, ABS, and the mathematical ones.
5. **Complex H_floating routines** in PLIGRTL, with the exact-model test.
6. **Conversions** to and from CHARACTER and BIT, and PLIG$CVT_TEXT's and
   PLIG$CVT_FROM_TEXT's complex forms.
7. **Stream I/O**: LIST, EDIT's C item, DATA. (done 2026-12-02)
8. **The debugger.** (done 2026-12-02)
9. **Close-out**: PLI-MANUAL.md (chapter 19 and a section of its own),
   PLI-INTERNALS.md, HELP PLI, the corpus and its showcase.
