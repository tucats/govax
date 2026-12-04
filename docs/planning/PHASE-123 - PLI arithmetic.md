# Phase 123 — PL/I arithmetic: binary, decimal, and floating point

**Status:** done (2026-11-30); "Where things stand", before the progress
log, is the follow-up list. Subtask 1, the survey (Part A), accepted by
the author 2026-11-30 ("The review"). Subtasks 2 to 11 done 2026-11-30:
types and constants; FIXED DECIMAL; scaled FIXED BINARY; FLOAT; mixed
expressions and conversions; exponentiation; the arithmetic and
conversion built-ins; the mathematical built-ins; end to end; and the
close-out. Needs Phase 121. Part of the PL/I program laid out in
`PHASE-119 - PLI support.md` (Decisions 7, 8, 15).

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

## Subtasks

Revised by the survey (A.14, question 9) and accepted at its review.

1. **Survey** (done 2026-11-30; accepted by the author, "The review"):
   8.2, 12.3–12.4, Appendix A's arithmetic part, chapter 19's arithmetic,
   conversion, and mathematical functions; the result-type table (A.4).
2. **Types and constants** (done 2026-11-30): `Type` with base, scale, and FLOAT's format;
   every arithmetic declaration typed (`floatFormat`, `/G_FLOAT` in the
   command and the compiler's options, FLOATPREC); constants of every
   form, folded exactly; the result-type table (`sema/arith.go`, A.4) and
   its golden dumps; MIXEDSCALE.
3. **FIXED DECIMAL at run time** (done 2026-11-30; A.8): storage, INITIAL, the IR's decimal
   nodes and packed temporaries, the packed instructions, assignment and
   comparison, PUT LIST of FIXED DECIMAL(p,q).
4. **FIXED BINARY with scale** (done 2026-11-30): every operator, assignment, and
   comparison; PUT LIST through decimal.
5. **FLOAT** in every format (done 2026-11-30): storage, INITIAL, the instructions,
   conversions among formats, PUT LIST of FLOAT (A.11), `OPTIONS
   (UNDERFLOW)`'s FU.
6. **Mixed expressions and conversions** (done 2026-11-30) between all arithmetic types
   (A.5, A.8's decimal–FLOAT routines), a DO's control variable of any
   arithmetic type, NOTINT in integer contexts.
7. **Exponentiation** (done 2026-11-30; A.6).
8. **The arithmetic and conversion built-ins** (done 2026-11-30; A.9).
9. **The mathematical built-ins** through MTHRTL (done 2026-11-30; A.10).
10. **End to end** (done 2026-11-30): financial arithmetic in decimal (IBM's 25+1/3 among
    it), numeric programs in floating point, every format and `/G_FLOAT`,
    both paging modes.
11. **Close-out** (done 2026-11-30): PLI-INTERNALS.md's section on arithmetic and packed
    decimal, PLI-MANUAL.md's chapter on data types and section 17's choices,
    HELP PLI's `/G_FLOAT`.

# Part A — the survey (2026-11-30)

What arithmetic must do, from the 1983 manual (*Programming in VAX-11
PL/I*, cited by section: 8.2 the arithmetic types, 12.3–12.4 expressions
and conversion, 15.1.4 the conditions, chapter 19's built-ins, Appendix A's
A.1.1 and A.3.1), with the 1980 User's Guide beside it (**UG**: its 2.2's
`/G_FLOAT` and its Appendix B messages), and IBM's *Enterprise PL/I for
z/OS Language Reference* only where DIGITAL's is silent (PHASE-119's
Decision 1; each such use is marked **IBM**). Three passages the OCR
mangled were read from the PDF: 8.2.1's scale range (page 97: `-31 ≤ q ≤
p`), Table 8-2, and Table 8-3 with its notes (page 102). Choices the
manuals leave to govax are marked *unconfirmed*; there is no VAX-11 PL/I
to ask.

A.1 is where earlier phases left arithmetic; A.2 the types and their
storage; A.3 constants; A.4 the result-type table, the heart of the phase;
A.5 conversions; A.6 exponentiation; A.7 the conditions; A.8 how each type
is computed; A.9 the arithmetic and conversion built-ins; A.10 the
mathematical built-ins; A.11 what a program can see (PUT LIST); A.12 new
messages; A.13 where the manuals disagree; A.14 the questions for the
review.

## A.1 Where earlier phases left arithmetic

- **Declarations** (Phase 121): every arithmetic attribute is read and
  completed by Table 8-1 (`sema/complete.go`'s `completeArithmetic`), with
  8.2.5's ranges checked (`BADPRECISION`, `BADSCALE`, `FLOATSCALE`), into
  `Attributes.Digits` and `Factor`. But `sema.attributes` gives a variable
  a type only for FIXED BINARY(p,0) and CHARACTER: DECIMAL, FLOAT, and a
  scale factor are NOTIMPL.
- **Types** (`sema/types.go`): `Type` is a kind and a precision; the kinds
  are FIXED BINARY and FIXED DECIMAL, both unscaled. `arithmeticType` is
  Phase 120's A.3.3 table (IBM's Table 26, RULES(ANS)) for `+ - * /` on
  unscaled FIXED operands; `BinaryFromDecimal` (1+⌈3.32p⌉) and
  `DecimalFromBinary` (1+⌈p/3.32⌉) are IBM's precision conversions.
- **Constants**: the lexer reads every arithmetic form (`Number` with
  precision and scale, `Float` with the mantissa's digits, `BinaryNumber`
  refused, NOBINCONST); sema folds integer constants exactly
  (`math/big`, CONSTOVERFLOW), converts a decimal constant to binary where
  it meets binary (`toBinary`), and calls a scaled constant, a `Float`, a
  decimal division, and `**` NOTIMPL.
- **Run time**: only FIXED BINARY, computed in longwords; the entry mask
  sets IV and DV (PHASE-119's Decision 10); a decimal value reaches run
  time only as a packed constant passed to PUT LIST.
- **PUT LIST** (`plirtl_stream.mar`) writes FIXED BINARY, FIXED
  DECIMAL(p,0), and CHARACTER items (Phase 120's A.5.2).
- **Not yet anywhere**: the `/G_FLOAT` qualifier (the PLI command's
  grammar has only `/HOST`, `/LIBRARY`, `/MACRO`, `/VARIANT`), and every
  arithmetic built-in (`sema/builtins.go` knows their names; each is
  NOTIMPL).
- **What it can use**: `internal/vaxfloat` (every format, exact values,
  one rounding), MTHRTL (every `MTH$` routine in F, D, G, and H, and the
  `OTS$POW` routines, all present), LIBRTL's `OTS$CVT_T_x` (text to F, D,
  G, H, with a scale argument) and `OTS$$CVT_x_T_R8` (floating values to
  digits, FTNRTL's), and the CPU's packed decimal instructions, all of
  them implemented and held to VMS.

## A.2 The types and their storage

| Type | Precision | Scale | Storage | Alignment (Phase 121's A.8) |
|---|---|---|---|---|
| FIXED BINARY(p,q) | 1–31 (8.2.1) | −31 ≤ q ≤ p (8.2.1, from the PDF) | byte to p = 7, word to 15, longword to 31 | its own size |
| FIXED DECIMAL(p,q) | 1–31 (8.2.2.2) | 0 ≤ q ≤ p | packed, ⌊p/2⌋+1 bytes | byte |
| FLOAT BINARY(p) | 1–113 (8.2.3.2) | none (FLOATSCALE) | F 4, D or G 8, H 16 bytes, by Table 8-3 | longword |
| FLOAT DECIMAL(p) | 1–34 | none | the same | longword |

- **A FIXED BINARY(p,q) value** is a two's complement integer *a* in its
  storage, meaning *a*·2⁻ᵠ (8.2.6: "the scale factor q specifies that all
  values ... are scaled by the factor 2⁻ᵠ"). A negative q means the stored
  integer counts units of 2^|q|. The storage is by p alone, so a
  BINARY(7,−3) value is a byte holding multiples of 8.
- **A FIXED DECIMAL(p,q) value** is VAX packed decimal of p digits with
  the decimal point q digits from the right. An even p leaves the first
  byte's high nibble zero, which the packed instructions require.
- **Table 8-3, from the PDF**, settles the floating formats and the
  skeletal doc's first open question:

  | FLOAT DECIMAL(p) | FLOAT BINARY(p) | Format |
  |---|---|---|
  | 1 ≤ p ≤ 7 | 1 ≤ p ≤ 24 | F |
  | 8 ≤ p ≤ 15 | 25 ≤ p ≤ 53 | D, or G under `/G_FLOAT` (note 1) |
  | 16 ≤ p ≤ 34 | 54 ≤ p ≤ 113 | H, "possible only if /G_FLOAT is requested at compile time" (note 2) |

  So FLOAT DECIMAL(16) to (34) is H, under `/G_FLOAT`. **Without
  `/G_FLOAT`, a precision past 53 (or 15) has no format** in the table:
  8.2.3.4 tells a program that needs it to compile with `/G_FLOAT`, and
  UG's FLTBPREC and FLTDPREC are warnings that "the maximum precision ...
  has been supplied". The survey reads them together: without `/G_FLOAT`
  the limits are 53 and 15, a larger precision a warning that makes it 53
  or 15, D (A.14, question 1). PHASE-119's Decision 15 had H at 113 with
  or without the qualifier; the table, read from the PDF, overrules it.
- **The skeletal doc's second open question** (is FIXED BINARY(7) a
  byte?) is settled by 8.2.1's table, as Phase 121 already lays it out:
  yes.
- **One function quotes Table 8-3** (`sema`'s `floatFormat(base, p,
  gFloat)`), and everything else asks it: storage, the IR's format, the
  MTHRTL routine's letter, PUT LIST's layout.

## A.3 Constants

- **Fixed-point decimal** (8.2.2.1): 1 to 31 digits with an optional
  point; precision the digit count, leading zeros included (Phase 120:
  `007` is (3,0)), scale the digits after the point. `3.25` is FIXED
  DECIMAL(3,2), `.0004` is (4,4), `12345.54` is (7,2). More than 31 digits
  is an error (CONSTBIG, as now).
- **Floating-point** (8.2.3.1): a mantissa (digits and an optional point),
  `E`, and 1 to 5 exponent digits, optionally signed; FLOAT DECIMAL(p),
  p the mantissa's digits ("the decimal precision of each of these values
  is the number of digits in the mantissa"). `2E10` is FLOAT DECIMAL(1),
  `32E-8` (2); a mantissa past 34 digits is an error (a new message, FLOATDIGITS, A.12). A value outside its
  format's range is CONSTOVERFLOW at compile time, and one too small is
  zero with a warning (CONSTUNDERFLOW; UG's CONSTCOND is the VAX
  compiler's single message for both).
- **No binary constants** (8.2.1): `101B` stays NOBINCONST (Phase 120's
  review).
- **A constant's value is exact, its type its attributes.** 8.2.3.3: "An
  arithmetic constant is always converted to the appropriate internal
  representation for use in a floating-point operation. The target type
  for the conversion depends on the context." So `X = X + 0.1E0`, X FLOAT
  BINARY(53), converts the decimal text 0.1 straight to D, one rounding,
  though the constant's own type is FLOAT DECIMAL(1) (F). The constant's
  type still decides the derived type and precision (A.4: here FLOAT
  BINARY(53), from X); only its value skips the rounding to its own
  format (A.14, question 2). Where a constant stands alone (`PUT
  LIST(2.5E25)`), it is its own type's value: F.
- **Folding**: an operation on constants is done exactly (`math/big`'s
  rationals) for FIXED, with the result's derived precision and scale
  checked (CONSTOVERFLOW); for FLOAT, each operation is done in the result
  format by `vaxfloat`, rounding once, bit for bit what the CPU computes
  (Decision 7). A folded FIXED division truncates to its derived scale
  (A.4), as the run time would.
- **In the MACRO file** (Decision 15): packed constants by `.PACKED` (as
  now), floating ones as hexadecimal longwords with the source's spelling
  in a comment.

## A.4 The result-type table

12.4.1 gives the derived **base and scale** of mixed operands: BINARY if
either is, else DECIMAL; FLOAT if either is, else FIXED. "All arithmetic
operations except exponentiation are performed in the derived type of the
two operands. ... All operations ... have results of the same type as that
in which they are performed." **Neither VAX manual gives the derived
precision** of an operator; chapter 19 gives it only for built-ins (MAX's
`min(31, max(px−qx, py−qy) + max(qx, qy))`, MOD's, CEIL's, ROUND's).
Phase 120's review took IBM's RULES(ANS) for unscaled FIXED operands; the
survey extends it with the rest of IBM's tables, the only rules there are:

**Unscaled FIXED** (IBM's Table 26, RULES(ANS); Phase 120's, unchanged;
M = N = 31; r = 1+⌈3.32·p1⌉, t = 1+⌈3.32·p2⌉ for a decimal operand
meeting a binary one):

| Operands | `+` `-` | `*` | `/` |
|---|---|---|---|
| BIN(p1), BIN(p2) | BIN(1+max(p1,p2)) | BIN(1+p1+p2) | BIN(M) integer |
| DEC(p1), BIN(p2) | BIN(1+max(r,p2)) | BIN(1+r+p2) | BIN(M) integer |
| DEC(p1), DEC(p2) | DEC(1+max(p1,p2)) | DEC(1+p1+p2) | DEC(N, N−p1) |

**Scaled FIXED DECIMAL** (IBM's Table 27, RULES(ANS)):

| Operands | `+` `-` | `*` | `/` |
|---|---|---|---|
| DEC(p1,q1), DEC(p2,q2) | DEC(1+max(p1−q1,p2−q2)+q, q = max(q1,q2)) | DEC(1+p1+p2, q1+q2) | DEC(N, N−p1+q1−q2) |

**Scaled FIXED BINARY** (RULES(ANS) forbids it, so IBM's Table 28,
RULES(IBM), the full language's; s = ⌈3.32·|q1|⌉·sign(q1) for a decimal
operand's scale):

| Operands | `+` `-` | `*` | `/` |
|---|---|---|---|
| BIN(p1,q1), BIN(p2,q2), either scaled | BIN(1+max(p1−q1,p2−q2)+q, q = max(q1,q2)) | BIN(1+p1+p2, q1+q2) | BIN(M, M−p1+q1−q2) |
| DEC(p1,0), BIN(p2,q2) scaled | the row above, the decimal operand BIN(r, 0) | | |

**FLOAT** (IBM's Table 25): the result is FLOAT of the derived base,
precision the larger of the operands' after each is put in that base: a
FIXED or FLOAT DECIMAL(p) operand meeting a binary one counts ⌈3.32·p⌉
bits, a FIXED BINARY(p,q) operand p bits, a FIXED DECIMAL(p,q) operand
meeting FLOAT DECIMAL p digits. So FIXED BINARY(31) + FLOAT BINARY(24) is
FLOAT BINARY(31), D: 8.2.3's "the precision of the result is determined
by the maximum precision of any operands", which a reader may not expect.
`2 + X`, X FLOAT BINARY(24), stays F (⌈3.32⌉ = 4).

**Every precision is capped**: at 31 for FIXED (FIXEDOVERFLOW then
possible, A.7), at the format's limit for FLOAT (113, or 53 without
`/G_FLOAT`; A.2).

**Prefix `-` and `+`** keep the operand's type (Phase 120). **Comparisons**
convert both operands to their derived type, with these rules' scale
alignment, and give BIT(1).

Three rows need govax's choices:

1. **Unscaled FIXED BINARY division stays an integer** (Phase 120's
   choice, RULES(ANS)), truncated toward zero. UG's DIVIDE warning says
   the 1980 compiler did the same ("VAX-11 PL/I does not support scaled
   binary data. The compiler treated the division ... as integer
   division"), with that warning; the 1983 manual dropped both the
   restriction and, as far as the survey finds, the message. govax gives
   no warning (A.14, question 3).
2. **A scaled decimal meeting FIXED BINARY is an error.** 8.2.2.3: "You
   cannot use fixed-point decimal data with a nonzero scale factor in
   calculations with binary integer variables. If you must combine the
   two ..., use the DECIMAL built-in function." 8.2.1 calls FIXED BINARY
   "integer variables", so the survey reads "binary integer variables" as
   any FIXED BINARY value, scaled or not, and a scaled decimal constant
   too (`I * 1.5`). The message, MIXEDSCALE (A.12), names DECIMAL(). IBM's
   Table 27 would instead convert the binary operand to decimal; that adds
   what the manual forbids (A.14, question 4).
3. **A decimal division's scale may come out negative**, N−p1+q1−q2 < 0
   (DEC(31,0)/DEC(5,5)), which FIXED DECIMAL can't have (0 ≤ q). govax
   makes it 0, *unconfirmed*; the quotient may then need more than 31
   digits, FIXEDOVERFLOW.

The table is one Go file (`sema/arith.go`, Decision 7, "the one place the
rules live"), each row a line naming its source; Phase 124 adds the
string and picture rows (character as FIXED DECIMAL(31,0), bit as FIXED
BINARY(31,0), 12.4.2; a picture as its FIXED DECIMAL(p,q), A.1.2) to the
same table.

**The skeletal doc's examples, worked**: FIXED DECIMAL(5,2) + (3,1) is
DEC(1+max(3,2)+2, 2) = DEC(6,2). FIXED DECIMAL(5,2) / (3,1) is DEC(31,
31−5+2−1) = DEC(31,27): 4 integral digits, so `1/3` (DEC(1)/DEC(1)) is
DEC(31,30), 0.333... with 30 digits, and `25 + 1/3` is DEC(31,30) + DEC(2)
= DEC(min(31, 1+max(1,2)+30), 30) = DEC(31,30), whose one integral digit
can't hold 25: FIXEDOVERFLOW, IBM's famous example, which the corpus
will show (folded, CONSTOVERFLOW; at run time, the condition).

## A.5 Conversions between arithmetic types (A.1.1)

| From → to | Rule | Precision when the result has no target's (IBM) |
|---|---|---|
| FIXED → FIXED BINARY | FIXEDOVERFLOW if the value exceeds the target's storage; fraction bits truncated | DEC(p,q) → BIN(min(31, 1+⌈3.32p⌉), ⌈3.32q⌉) |
| FIXED → FIXED DECIMAL | FIXEDOVERFLOW if integral digits exceed the target's p−q; excess fraction digits truncated, no condition; fewer padded with zeros | BIN(p,q) → DEC(1+⌈p/3.32⌉, ⌈q/3.32⌉) |
| FIXED → FLOAT | rounded to the format | DEC(p,q) → FLOAT DEC(p); BIN(p,q) → FLOAT BIN(p) |
| FLOAT → FIXED | truncated toward zero; FIXEDOVERFLOW past the target | (only to a target or by FIXED()) |
| FLOAT → FLOAT | rounded; OVERFLOW if too large; too small is zero, UNDERFLOW if enabled | |

- **Truncation, not rounding**, for every fixed target (A.1.1: "the
  excess fractional digits of the source are truncated, and no condition
  is signaled"). Toward zero, as the VAX's `ASHP` with round 0, `DIVL`,
  and `CVTxL` all truncate.
- **A binary target is judged by storage, a decimal one by precision**
  (A.1.1's two sentences), as Phase 120's A.3.4 already does for binary:
  FIXED BINARY(10) holds 1000.
- **A negative binary scale meeting decimal** (BIN(p,q), q < 0) is an
  integer: DEC(min(31, 1+⌈(p−q)/3.32⌉), 0), so every value it can hold
  fits, *unconfirmed* (IBM would give the decimal a negative scale).
- **8.2.6's warning** (a decimal value assigned to scaled binary is
  multiplied by 2^q and truncated) is a property of these rules, not a
  separate one: 0.1 into FIXED BINARY(15,4) is 1/16.

## A.6 Exponentiation

12.4.1: "Exponential operations are performed in a data type that is
based on the derived type of the operands." Nothing more in either VAX
manual, so IBM's rules (Table 30's special cases, and "Using
exponentiation"):

| `x ** y` | Result | Computed by |
|---|---|---|
| FIXED DEC(p1,q1) ** unsigned integer constant n ≥ 1, p = (p1+1)·n−1 ≤ 31 (case A) | DEC(p, q1·n) | `MULP`s in line, by squaring |
| FIXED BIN(p1,q1) ** the same, p ≤ 31 (case B) | BIN(p, q1·n) | `MULL3` (or `EMUL` and a shift when scaled), by squaring |
| FLOAT(p1) ** FIXED(p2,0) (case C) | FLOAT(p1), the first operand's base | `OTS$POWRJ`, `POWDJ`, `POWGJ`, `POWHJ_R3` |
| any other | FLOAT of the derived base and precision max(p1,p2) (Table 25) | `OTS$POWRR`, `POWDD`, `POWGG`, `POWHH_R3`, after converting both |

- **A FIXED ** FIXED that isn't case A or B is FLOAT**: `I**J` with I and
  J FIXED BINARY(31) is FLOAT BINARY(31), D, by `OTS$POWDJ` (case C after
  the conversion), not `OTS$POWJJ`.
- `x ** 0` (n = 0 as a constant) falls outside A and B (n ≥ 1) and is
  FLOAT; *unconfirmed*.
- `A**B**C` is `A**(B**C)` (12.3), as the parser already reads it.
- 0 ** y with y ≤ 0, and a negative x ** a non-integer y: MTHRTL signals
  `MTH$_UNDEXP` and the rest; IBM makes them ERROR. Mapping them is Phase
  127's; until then the condition reaches VMS's catch-all.
- Folded powers of constants use `vaxfloat.PowerBySquaring` (FORTRAN's,
  VMS 7.1's order) for FLOAT and exact arithmetic for FIXED, with the
  same derived types.

## A.7 The conditions

15.1.4's rules, met by the VAX's hardware (Decision 10's entry mask, IV
and DV set) until Phase 127 maps them to PL/I's conditions:

- **FIXEDOVERFLOW**: "when the result of an arithmetic operation ...
  exceeds the maximum precision of the VAX-11 hardware" (31 digits), and
  in assignment and conversion. Integer overflow (`SS$_INTOVF`) and
  decimal overflow (`SS$_DECOVF`) both. Because the derived precisions of
  A.4 always fit their results unless capped at 31, computing each
  decimal intermediate at its derived precision traps exactly when the
  31-digit cap is passed, and binary intermediates are longwords (Phase
  120's A.3.6); a scaled binary product or quotient is computed in a
  quadword (`EMUL`, `EDIV`) and checked into a longword.
- **ZERODIVIDE**: `DIVL`, `DIVP`, and floating division trap by
  themselves; `EDIV` too.
- **OVERFLOW**: floating overflow faults (`SS$_FLTOVF_F`).
- **UNDERFLOW**: signaled "only in procedures in which the UNDERFLOW
  option is enabled" (15.1.4), `OPTIONS(UNDERFLOW)` on the PROCEDURE
  statement; otherwise the result is zero. That is the entry mask's FU
  bit: set only for such a procedure, so the hardware does the rest. If
  the parser doesn't yet take UNDERFLOW in OPTIONS, this phase adds it.
- **MTHRTL's conditions** (`MTH$_LOGZERNEG`, `MTH$_SQUROONEG`, ...) are
  signaled by the routines, and Phase 127 decides what PL/I calls them.

## A.8 How each type is computed

- **FIXED BINARY, scaled**: operands aligned to the result's scale by
  `ASHL` (which traps on overflow under IV); products by `EMUL` into a
  quadword, shifted by the scale and checked into a longword; quotients by
  `EDIV` of a dividend shifted left M−p1 bits (A.4's scale makes the
  shift a constant); unscaled values stay Phase 120's longword code.
- **FIXED DECIMAL**: the IR's decimal nodes carry precision and scale;
  `ADDP4`/`ADDP6`, `SUBP4`/`SUBP6`, `MULP`, `DIVP`, `CMPP3`/`CMPP4`,
  `ASHP` (alignment and truncation; round 5 for ROUND), `MOVP`; each
  intermediate a packed temporary in the frame (`$Pn`), of its derived
  precision. The division's shift is N−p1 digits for every case (A.4's
  scale is built for it), so the shifted dividend is exactly 31 digits,
  `DIVP`'s limit.
- **Decimal and binary**: `CVTLP` and `CVTPL` for integers. A scaled
  binary value *a*·2⁻ᵠ is exactly *a*·5ᵠ·10⁻ᵠ, so `CVTLP` then `MULP` by
  5ᵠ gives its decimal value exactly; the other way, `MULP` by 2ˢ, `ASHP`
  right (truncating), then `CVTPL`.
- **FLOAT**: the VAX's instructions in each format (`ADDF3` ... `DIVH3`,
  `CVTxy` between formats, `CVTLx` from FIXED BINARY, then a multiplication
  by 2⁻ᵠ when scaled, `CVTxL` truncating to FIXED BINARY); H values in
  memory temporaries (four registers each).
- **Decimal and FLOAT**: no VAX instruction. Packed to floating goes
  through text, `CVTPS` then LIBRTL's `OTS$CVT_T_x` with the scale (one
  rounding, as a constant's conversion); floating to packed by
  GOVAX$PLIRTL's `PLIG$CVT_x_P` (digits from `OTS$$CVT_x_T_R8`, as
  FTNRTL's F editing gets them), truncated. *Subtask 6 settles the
  routines' shape*; they are the only new GOVAX$PLIRTL entries the
  arithmetic needs, beyond PUT LIST's (A.11).

## A.9 The arithmetic and conversion built-ins

From chapter 19 (each formula quoted from it; (p,q) the argument's
precision and scale after conversion):

| Built-in | Arguments | Result | Notes |
|---|---|---|---|
| ABS(x) | arithmetic | x's type | |
| ADD(x,y,p[,q]) | p, q constants (CONPREC) | the derived base and scale, (p,q) | q: −31..p binary, 0..p decimal, none for FLOAT |
| MULTIPLY(x,y,p[,q]) | the same | the same | |
| DIVIDE(x,y,p[,q]) | the same | the same | q from −31 to 31 if either is binary, ≥ 0 if both decimal, 0 if either is FLOAT; ZERODIVIDE |
| CEIL(x), FLOOR(x), TRUNC(x) | arithmetic | FLOAT: x's type; FIXED: x's base, (min(31, p−q+1), 0) | in line (decimal FLOOR of a negative: truncate, then subtract 1 if anything was cut) |
| MAX(x,y), MIN(x,y) | exactly two (A.13) | FLOAT: the derived type, larger precision; FIXED: (min(31, max(px−qx, py−qy) + max(qx,qy)), max(qx,qy)) | |
| MOD(x,y) | arithmetic | FIXED: (min(31, pw−qw+max(qu,qw)), max(qu,qw)); FLOAT: larger precision | u − w·floor(u/w); MOD(x,0) is x converted |
| ROUND(x,k) | x FIXED DECIMAL with q > 0 (or a picture, Phase 124); k a nonnegative constant | (max(1, min(p−q+k+1, 31)), k) | half away from zero, `ASHP`'s round; any other x an error (A.14, question 5) |
| SIGN(x) | arithmetic | FIXED BINARY: −1, 0, 1 | the precision isn't given: (31), *unconfirmed* |
| BINARY(x[,p[,q]]) | | FIXED or FLOAT BINARY by x; (p,q), or x's converted precision | p required for a scaled decimal x |
| DECIMAL(x[,p[,q]]) | q only with p | FIXED or FLOAT DECIMAL by x | q omitted is 0 (a scaled x loses its fraction); both omitted, x's converted (p,q) |
| FIXED(x,p[,q]) | p required | FIXED of x's base, (p, q or 0) | |
| FLOAT(x,p) | p required | FLOAT of x's base, (p) | |

String arguments of the conversion built-ins (Table 12-3's rows) are
Phase 124's; so is BIT, CHARACTER, and everything in Table 19-1's other
categories. The precision arguments must be integer constants (UG's
CONPREC), a `%REPLACE` name allowed, its value already a constant.

## A.10 The mathematical built-ins

ACOS, ASIN, ATAN(y[,x]), ATAND(y[,x]), ATANH, COS, COSD, COSH, EXP, LOG,
LOG10, LOG2, SIN, SIND, SINH, SQRT, TAN, TAND, TANH: "computed in floating
point". The argument is converted to FLOAT of its own base and converted
precision (A.5: FIXED BINARY(31) becomes FLOAT BINARY(31), D; an integer
constant FLOAT DECIMAL(p), F); the result is that type (IBM); two
arguments (ATAN, ATAND) are converted to their derived type first. Each
is the MTHRTL routine of the format, `MTH$xxx`, `MTH$Dxxx`, `MTH$Gxxx`,
`MTH$Hxxx` (an H result through a hidden first argument, as FORTRAN's):
ATAN(y,x) is `MTH$ATAN2`, ATAND(y,x) `MTH$ATAND2`, LOG `MTH$ALOG` (F's
names have the A), LOG2 `MTH$ALOG2`. All 19 names in all four formats are
in govax's MTHRTL. Constant arguments are folded with MTHRTL's own engine
(`internal/mthrtl`'s functions, exported for it), so a folded value is the
routine's to the bit.

## A.11 What a program can see: PUT LIST of every arithmetic type

Every test of this phase prints numbers, so PUT LIST must write FIXED
DECIMAL(p,q), scaled FIXED BINARY, and FLOAT values, in A.3.1's layouts
(Phase 120's A.5.2 is the rule PUT LIST follows):

- **FIXED** (A.3.1.1): a binary value converted to decimal first (A.5's
  precision); then right-justified digits, a point before the q fraction
  digits, a leading `0.` when there are no integral digits, a minus sign
  before the first digit, the width the manual's three cases give.
- **FLOAT** (A.3.1.2): a binary value as FLOAT DECIMAL(⌈p/3.32⌉) (IBM's
  v; FLOAT BINARY(24) has 8 digits, (53) 16); then a sign or blank, one
  digit, a point, p−1 digits, `E`, the exponent's sign, and two exponent
  digits for F and D, three for G, four for H: p+6, p+7, or p+8
  characters. CONCH's example (`2.5E+26` from `25E25`) is a corpus case.

This is the PUT LIST side of the conversion to CHARACTER that Phase 124
owns for assignment; doing it here (GOVAX$PLIRTL's `PLIG$PUT_ITEM` given a
descriptor of each type, `DSC$K_DTYPE_P`, `F`, `D`, `G`, `H`, and a scaled
binary one) lets this phase's tests see values, and Phase 124 then calls
the same routine for a CHARACTER target (A.14, question 6).

## A.12 New messages

| Ident | Severity | When |
|---|---|---|
| MIXEDSCALE | E | a scaled decimal operand meets FIXED BINARY (A.4, 8.2.2.3), naming DECIMAL() |
| FLOATPREC | W | FLOAT BINARY past 53 or DECIMAL past 15 without `/G_FLOAT` (A.2), made 53 or 15 (UG's FLTBPREC, FLTDPREC) |
| FLOATDIGITS | E | a floating constant's mantissa has more than 34 digits |
| CONSTUNDERFLOW | W | a constant or folded value too small for its format, made zero |
| CONPREC | E | a precision or scale argument of ADD, DIVIDE, MULTIPLY, BINARY, DECIMAL, FIXED, FLOAT, or ROUND that isn't an integer constant (UG's) |
| BUILTINARGS | E | a built-in given the wrong number of arguments (MAX with three) |
| BUILTINTYPE | E | a built-in given an argument of a type it doesn't take (ROUND of FLOAT) |
| NOTINT | W | a noninteger arithmetic value where an integer is required (a subscript, a bound, SKIP's count), converted (UG's) |

CONSTOVERFLOW and FIXEDOVERFLOW (folding) stay as they are, for every
type.

## A.13 Where the manuals disagree, or say less than it seems

- **The derived precision** of `+ - * / **` is in neither VAX manual
  (A.4); the skeletal doc's "the 1983 manual's 12.4.1" gives only the
  base and scale.
- **Scaled binary**: the 1980 UG says VAX-11 PL/I doesn't support it (its
  DIVIDE message); the 1983 manual supports it (8.2.1, 8.2.6, and the
  built-ins' scale ranges). 1983 wins (Decision 1).
- **Table 8-3 against PHASE-119's Decision 15**: H only under `/G_FLOAT`
  (A.2).
- **FIXED()**: 19.2 says p is required ("FIXED(x,p[,q])") and then "If q
  is omitted, the returned value has the converted precision of x". govax
  reads the first sentence as the rule and the second as about q: p
  required, q omitted is 0.
- **MAX and MIN** take two arguments in VAX-11 PL/I (Table 19-1's
  `MAX(x1,x2)`); IBM's take any number. Two, since Decision 1 adds no
  feature.
- **MAX's precision** has no `1+`, unlike `+`'s; the manual's formula is
  used as written.
- **MOD's text** says "the result precision is the precision of the second
  operand" for unscaled operands, which its formula gives too
  (pw−0+max(0,0) = pw).

## A.14 Questions for the review

1. **No H without `/G_FLOAT`** (A.2): Table 8-3's note 2 read with UG's
   FLTBPREC: without the qualifier, FLOAT BINARY past 53 and DECIMAL past
   15 are a warning, FLOATPREC, and become 53 or 15 (D); with it, G for
   25–53 and H for 54–113. This changes PHASE-119's Decision 15.
2. **Constants convert from their text** (A.3): a constant's value is
   rounded once, to the format the context needs, while its precision
   still counts in the derived type; standing alone it is its own type's
   value. So `X = 0.1E0` gives X's D value of 0.1, not F's widened.
3. **IBM's tables for the derived precision** (A.4): Table 26 as now,
   Table 27 for scaled decimal, Table 28 (RULES(IBM)) for scaled binary,
   Table 25 for FLOAT; unscaled binary division an integer with no
   warning; a negative decimal division scale made 0?
4. **A scaled decimal meeting FIXED BINARY is an error** (MIXEDSCALE),
   8.2.2.3 read literally for every FIXED BINARY operand and every scaled
   decimal one, constants included? (The alternative is IBM's Table 27,
   converting the binary operand to decimal.)
5. **ROUND takes only scaled FIXED DECIMAL** (and pictures, Phase 124),
   anything else BUILTINTYPE, as 19.2 says; and SIGN is FIXED
   BINARY(31)?
6. **PUT LIST of every arithmetic type is this phase's** (A.11), moving
   that much of Phase 128's "LIST of every type" here, with the routine
   Phase 124 reuses for conversions to CHARACTER?
7. **Exponentiation by IBM's special cases** (A.6): FIXED ** an unsigned
   constant n ≥ 1 stays FIXED when (p1+1)·n−1 ≤ 31, multiplied out; FLOAT
   ** FIXED(p,0) by the `OTS$POWxJ` routines; everything else FLOAT by
   `OTS$POWxx`?
8. **Decimal and FLOAT through text** (A.8): `CVTPS` and `OTS$CVT_T_x`
   one way, a GOVAX$PLIRTL routine over `OTS$$CVT_x_T_R8` the other,
   rather than arithmetic on chunks of digits?
9. **The subtasks**, revised by this survey:
   1. the survey (this);
   2. **types and constants**: `Type` with base, scale, and FLOAT's
      format; every arithmetic declaration typed (`floatFormat`,
      `/G_FLOAT` in the command and the compiler's options, FLOATPREC);
      constants of every form, folded exactly; the result-type table
      (`sema/arith.go`, A.4) and its golden dumps; MIXEDSCALE;
   3. **FIXED DECIMAL at run time** (A.8): storage, INITIAL, the IR's
      decimal nodes and packed temporaries, the packed instructions,
      assignment and comparison, PUT LIST of FIXED DECIMAL(p,q);
   4. **FIXED BINARY with scale**: every operator, assignment, and
      comparison; PUT LIST through decimal;
   5. **FLOAT** in every format: storage, INITIAL, the instructions,
      conversions among formats, PUT LIST of FLOAT (A.11), `OPTIONS
      (UNDERFLOW)`'s FU;
   6. **mixed expressions and conversions** between all arithmetic types
      (A.5, A.8's decimal–FLOAT routines), a DO's control variable of any
      arithmetic type, NOTINT in integer contexts;
   7. **exponentiation** (A.6);
   8. **the arithmetic and conversion built-ins** (A.9);
   9. **the mathematical built-ins** through MTHRTL (A.10);
   10. **end to end**: financial arithmetic in decimal (IBM's 25+1/3
       among it), numeric programs in floating point, every format and
       `/G_FLOAT`, both paging modes;
   11. **close-out**: PLI-INTERNALS.md's section on arithmetic and packed
       decimal, PLI-MANUAL.md's chapter on data types and section 17's choices,
       HELP PLI's `/G_FLOAT`.

   Agreed?

## The review (2026-11-30)

The author accepted the survey's recommendation on each of A.14's nine
questions:

1. **No H without `/G_FLOAT`**: without the qualifier FLOAT BINARY past 53
   and FLOAT DECIMAL past 15 are FLOATPREC, made 53 or 15 (D); with it, G
   for 25–53 and H for 54–113. PHASE-119's Decision 15 is changed so.
2. **Constants convert from their text**, rounded once to the format the
   context needs, their precision still counting in the derived type;
   standing alone, their own type's value.
3. **IBM's tables for the derived precision**: Table 26 as now, 27 for
   scaled decimal, 28 (RULES(IBM)) for scaled binary, 25 for FLOAT;
   unscaled binary division an integer with no warning; a negative decimal
   division scale made 0.
4. **A scaled decimal meeting FIXED BINARY is MIXEDSCALE**, for every
   FIXED BINARY operand and every scaled decimal one, constants included.
5. **ROUND takes only scaled FIXED DECIMAL** (and pictures, Phase 124),
   anything else BUILTINTYPE; **SIGN is FIXED BINARY(31)**.
6. **PUT LIST of every arithmetic type is this phase's**, with the routine
   Phase 124 reuses for conversions to CHARACTER.
7. **Exponentiation by IBM's special cases** (A.6).
8. **Decimal and FLOAT through text**: `CVTPS` and `OTS$CVT_T_x` one way,
   a GOVAX$PLIRTL routine over `OTS$$CVT_x_T_R8` the other.
9. **The subtasks** as revised (the list above).

## Where things stand

Phase 123 is done (2026-11-30). Every arithmetic type of VAX-11 PL/I
compiles and runs: FIXED BINARY(p,q) with any scale, FIXED DECIMAL(p,q)
on the VAX's packed instructions, and FLOAT BINARY and DECIMAL in F, D,
G, and H by Table 8-3 and `/G_FLOAT`. Sema's result-type table
(`sema/arith.go`) is the one place an operation's type is decided;
constants are exact and fold as the machine would compute; every change
of kind is a `Convert` node; the IR lines scales up and computes FIXED
DECIMAL and FLOAT as three-address code, scaled binary as integers and
shifts, conversions exact until their one truncation or rounding (two
GOVAX$PLIRTL routines where the VAX has no instruction); `**` follows
IBM's special cases, by exact products or OTS$POW; the arithmetic and
conversion built-ins are computed in line or by MTHRTL, and the 19
mathematical ones by MTHRTL in the argument's format, folded by
`internal/mthrtl/mthfn`. PUT LIST writes every arithmetic type. The
corpus has eighteen programs of this phase (`ledger`, `numeric`, and
`onethird` among them) and seven variants, six of them built without and with
`/G_FLOAT`, two of them in both paging modes. PLI-MANUAL.md's chapter 6 and
section 17, chapter 13's paragraph on the code, PLI-INTERNALS.md's
section 7, and HELP PLI (its Arithmetic topic) describe it.

Left for later phases:

- **Phase 124**: conversions between arithmetic values and strings, and
  PICTURE, extending `sema/arith.go`'s table (character as FIXED
  DECIMAL(31,0), bit as FIXED BINARY(31,0), a picture as its FIXED
  DECIMAL(p,q)) and `ir/lowerconvert.go`'s pairs, never copying them;
  ROUND of a picture; PUT LIST's conversion routine called for a
  CHARACTER target.
- **Phase 125**: a power written as products (A and B of A.6) evaluates
  its base once per factor; once a function reference can be a base, the
  products must read one held value.
- **Phase 127**: FIXEDOVERFLOW, OVERFLOW, UNDERFLOW, and ZERODIVIDE are the
  hardware's traps (SS$_DECOVF, SS$_INTOVF, SS$_FLTOVF_F, SS$_FLTUND_F,
  SS$_INTDIV, SS$_FLTDIV, SS$_FLTDIV_F) and MTHRTL's errors, which reach
  VMS's catch-all; ON-units will map them to PL/I's conditions (and
  ONCODE). A constant expression the routine would fail on compiles and
  fails at run time, which is when an ON-unit can see it. *(Resolved in
  Phase 127: each maps to its PL/I condition; MTHRTL's FLOOVEMAT and
  FLOUNDMAT to OVERFLOW and UNDERFLOW, its others to ERROR by default.)*
- **Phase 128**: PUT EDIT's F, E, and P format items reuse
  `plirtl_stream.mar`'s layouts (`SCALED_PATTERN`, `BINARY_SCALE`,
  `FLOAT_ITEM`); GET LIST reads numbers through the same conversions.
  *(Resolved in Phase 128: F and P use the same layouts and E
  `PLIG$$EDIT_NUMBER`'s FLOAT one; GET LIST's fields convert as an
  assignment from a string does.)*
- **Phase 131**: the code is one instruction per IR statement; shifts by
  zero, a packed temporary a following store could replace, and
  conversions of a value already converted are the optimizer's.
- **Phase 137**: there is no VAX-11 PL/I to settle govax's choices; they
  are listed in PLI-MANUAL.md's section 17 and, each marked *unconfirmed*, in
  the progress log below.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-11-30:** Subtask 1, the survey, written as Part A for the
  author's review. Read the 1983 manual's 8.1, 8.2 (8.2.1's scale range,
  Tables 8-2 and 8-3 from the PDF), 8.4.4, 12.1–12.4, 15.1.4's arithmetic
  conditions, chapter 19's arithmetic, conversion, and mathematical
  functions, and Appendix A's A.1 and A.3.1; the UG's `/G_FLOAT` (2.2) and
  its messages (DIVIDE, CONPREC, CONSTCOND, FLTBPREC, FLTDPREC, NOTINT,
  NOTARITH); IBM's Tables 25 to 28 and 30 and its conversion rules, for
  the derived precisions neither VAX manual gives. Found that the 1983
  manual's 12.4.1 has no precision rules (the skeletal doc assumed it
  did), that Table 8-3 allows H only under `/G_FLOAT` (contrary to
  PHASE-119's Decision 15), and that 8.2.2.3 forbids a scaled decimal
  operand with FIXED BINARY. Checked govax's MTHRTL (all 19 functions in
  four formats, the `OTS$POW` routines) and LIBRTL (`OTS$CVT_T_x`,
  `OTS$$CVT_x_T_R8`) for what the phase can call.
- **2026-11-30:** The survey's review: the author accepted every
  recommendation (above); the subtask list revised, and PHASE-119's
  Decision 15 marked changed.
- **2026-11-30:** Subtask 2, types and constants. `sema.Type` has a
  `Scale` and a `Format`, the kinds `FloatBinary` and `FloatDecimal`
  (`types.go`; `FloatFormat` is Table 8-3, `Fixed`, `Float`, `IsInteger`);
  every arithmetic declaration is typed (`decl.go`'s `arithmeticType`),
  FLOATPREC made in `completeArithmetic`, and storage follows (FIXED
  DECIMAL packed, FLOAT 4, 8, or 16 bytes on a longword). The result-type
  table is `sema/arith.go` (`arithResult`, `compareType`; held to A.4 by
  `TestArithResult`). Constants are `sema/consts.go`: a FIXED one a scaled
  integer, a FLOAT one an exact `vaxfloat.Value` (`Const.Float`,
  `Const.Exact`) rounded once where used; `fold` exact for FIXED and in the
  result's format for FLOAT; `convertConst` for a constant given to a FIXED
  BINARY target; `integer` with NOTINT where an integer is needed
  (subscripts, factors, a DO's parts, SKIP's count); held by
  `TestConstants` and `testdata/arith.pli`. The messages FLOATPREC,
  FLOATDIGITS, FLOATEXP (an exponent past five digits, 8.2.3.1),
  CONSTUNDERFLOW, CONSTZERODIV, NOTINT, and MIXEDSCALE (`diag`). `/G_FLOAT`
  is the PLI command's (`console.dcl`, `PLIOptions.GFloat`,
  `pli.Options.GFloat`, `sema.AnalyzeWith`'s `Options`; HELP PLI and
  PLI-MANUAL.md's chapter 3; `TestPLIGFloat`). The code generator still computes
  only FIXED BINARY(p,0), so a value of another arithmetic type that would
  reach run time is NOTIMPL where it stands (`compiled`, `awaitsCode`, PUT
  LIST's items); constant expressions of every type fold, and a constant
  of any type may be assigned to FIXED BINARY. Choices made here,
  unconfirmed: a capped product's scale is made at most its precision, and
  a binary scale at least -31 (`fixedResult`); a comparison's type is the
  derived type of `+`.
- **2026-11-30:** Subtask 3, FIXED DECIMAL at run time. sema's `compiled`
  takes FIXED DECIMAL of every scale; a decimal value the program computes
  meeting a binary operand, target, subscript, factor, or DO part, and a
  binary value given to a decimal target, are NOTIMPL until subtask 6
  (`toBinary`, `convertTo`; `testdata/arith.pli`'s cases). The IR has
  packed decimal as three-address code (`ir/lowerdecimal.go`): `Packed`
  operands (a place and its digits), `Decimal` (Add, Sub, Mul, Div),
  `Shift` (a count of digits, truncating), and the condition `DecimalCmp`,
  whose `Before` statements line its operands up only when the test is
  reached, so `&` and `|` still stop early; packed temporaries are `$Pn`
  slots. Lowering lines scales up by A.8's rules (the file's comment works
  A+B and A/B through): `+ -` each operand shifted to the result's scale,
  `*` MULP at q1+q2 then shifted right where the cap made the scale
  smaller, `/` the dividend shifted 31-p1 digits, `-x` a subtraction from
  a packed zero; a constant operand is a datum already shifted. A result
  goes straight into the target when the scales agree and the target isn't
  an operand of the last operation, or is the left operand of `+` or `-`
  (ADDP4, SUBP4). Stores, multiple targets, aggregates given a scalar,
  AUTOMATIC INITIAL (`held` now keeps a constant, converted per target:
  this also fixes `I, J = 2.5;`, which stored 25), STATIC INITIAL
  (`PackedPiece`, `.PACKED`; `ir.PackedBytes` for a union's overlaps), and
  PUT LIST items of every form. The code generator writes one instruction
  per statement (`codegen/decimal.go`: ADDP4/ADDP6, SUBP4/SUBP6, MULP,
  DIVP, ASHP, MOVP, CMPP3/CMPP4 and signed branches), an element's index
  in a register only while its operands are read. GOVAX$PLIRTL's
  PLIG$PUT_ITEM lays out a scaled value by A.3.1.1 (`SCALED_PATTERN`
  builds an EDITPC pattern from DSC$B_SCALE: `  283.472`, `-0.003344`, p+3
  characters). Golden `decimal.pli` in `ir/testdata` and
  `codegen/testdata`; the corpus's `decimal.pli` (also with paging on) and
  `decovf.pli` (SS$_DECOVF from an ADDP4 into three digits). PLI-MANUAL.md's
  chapter 2 example, stale since subtask 2 (a FLOAT declaration alone is
  no longer refused), now uses its FLOAT variable. Choices, unconfirmed: a
  descriptor's DSC$B_SCALE is -q, the calling standard's power of ten; a
  product whose scale the cap reduced is computed in 31 digits, so one
  whose exact value needs more traps (FIXEDOVERFLOW) though its truncated
  result would fit; a division whose scale was made 0 (A.4's third choice)
  shifts its dividend past 31 digits and traps unless the dividend's
  leading digits are zeros.
- **2026-11-30:** Subtask 4, FIXED BINARY with scale. sema's `compiled`
  takes FIXED BINARY of every scale; a constant given to a scaled binary
  target is converted by `convertConst` (`0.1` into FIXED BINARY(15,4) is
  1/16); a scaled value the program computes where an integer is needed
  (`integer`), and a scaled DO control variable, are NOTIMPL until subtask
  6. The IR keeps a scaled value as its integer a, the scale sema's
  (`ir/lowerbinary.go`, whose comment works A+B, A*B, and A/B through):
  `align` moves a value to a larger scale by the new `Ash` (ASHL, which
  traps when a significant bit is lost) and to a smaller one by DIVL by
  2^k, truncating toward zero as A.1.1 says (an arithmetic shift right
  would round a negative value down; 2^31, no longword, is a division by
  -2^31 negated); a constant is shifted when compiling. `+ -` shift both
  operands to the result's scale; `*` is MULL at q1+q2, or, when the cap
  made the scale smaller, the new `Wide` (`WideMul`: EMUL into a quadword,
  EDIV by 2^k); `/` is DIVL when both are unscaled, else `WideDiv` (EMUL #1,
  ASHQ by s = q-(q1-q2), which is A.8's 31-p1 wherever A.4's scale isn't
  clamped, then EDIV); comparisons at max(q1,q2); stores, held values for
  several targets and arrays, and INITIAL at the target's scale. The code
  generator's `$Q` is a 12-byte slot made at a routine's first Wide and
  shared by all, live only from an EMUL to its EDIV (`codegen`'s `wideOp`).
  PUT LIST passes a scaled binary item's scale as -q with
  DSC$V_FL_BINSCALE (bit 3 of DSC$B_AFLAGS; `ir.Descriptor.BinaryScale`),
  and GOVAX$PLIRTL's PLIG$PUT_ITEM converts it as A.5 does
  (`plirtl_stream.mar`'s `BINARY_SCALE` and `POWER`): a·5^q is the value
  with q fractional digits exactly (fitting 31 digits, since a < 2^31 and q
  ≤ 31), an ASHP leaves ⌈q/3.32⌉ of them, and it is laid out as FIXED
  DECIMAL(1+⌈p/3.32⌉, ⌈q/3.32⌉); a negative q is the integer a·2^-q in
  1+⌈(p-q)/3.32⌉ digits. Golden `scaled.pli` in `ir/testdata` and
  `codegen/testdata`, `testdata/arith.pli`'s scaled cases in sema; the
  corpus's `scaled.pli` (also with paging on), whose output was worked by
  an independent model of A.4's and A.5's rules and the tab stops, and
  `binovf.pli` (SS$_INTOVF from a capped product's EDIV). Choices,
  unconfirmed: a comparison lines both operands up at the larger scale, so
  one whose shifted operand doesn't fit a longword traps (FIXEDOVERFLOW)
  though the comparison's answer is plain; a capped product whose exact
  value at the result's scale needs more than 31 bits traps, as the
  decimal one does; a value too small for a scale 32 bits below its own
  is 0 when moved there.
- **2026-11-30:** Subtask 5, FLOAT in every format. sema computes FLOAT
  values (`compiled` and `awaitsCode` are gone, every arithmetic type now
  compiling): every operand of a FLOAT operation or comparison is made FLOAT
  by `toFloat`, a constant converted to the operation's type, rounded once
  from its exact value (A.3), a FIXED value the program computes NOTIMPL
  until subtask 6, as is a FLOAT value the program computes given to a FIXED
  target (`convertTo`). `OPTIONS(UNDERFLOW)` is read (`Block.Underflow`).
  The IR has FLOAT as three-address code, as packed decimal
  (`ir/lowerfloat.go`, whose comment works X*Y+1 through): `Floating`
  operands (a place and a format), `Float` (Add, Sub, Mul, Div, Neg) and
  `FloatMove` (a copy or a conversion between formats), and `FloatCmp` with
  its own statements; results in `$Fn` floating temporaries or the target
  itself; an operation done in its derived type's format, a shorter operand
  converted first; constants `FloatDatum`s of the format they are used in;
  held values for several targets and arrays, AUTOMATIC INITIAL, STATIC
  INITIAL (`FloatPiece`, `ir.FloatBytes`), and PUT LIST items of every form
  (class SD, DSC$K_DTYPE_F, D, G, or H, DSC$B_DIGITS the decimal precision,
  `sema.Type.DecimalPrecision`). `ir.Check` refuses a conversion between D
  and G, which the VAX lacks and lowering never asks for. The code generator
  writes one instruction per statement (`codegen/float.go`: ADDx3 to DIVx3,
  the two-operand forms when the result is an operand, MNEGx, MOVx, CVTxy,
  CMPx and signed branches), floating constants as hexadecimal longwords
  with the value in a comment (Decision 15), and for OPTIONS(UNDERFLOW)
  `BISPSW #^X40` after the .ENTRY, CALLS having cleared FU. GOVAX$PLIRTL's
  PLIG$PUT_ITEM lays a FLOAT value out by A.3.1.2 (`plirtl_stream.mar`'s
  `FLOAT_ITEM`, over LIBRTL's `OTS$$CVT_x_T_R8`, the digits rounded half up
  to p significant): ` 3.3333334E-01`, three exponent digits for G, four
  for H. Golden `float.pli` in `ir/testdata` and `codegen/testdata`,
  `testdata/arith.pli`'s FLOAT cases in sema; the corpus's `floats.pli`
  (also with paging on), whose output was worked by an independent model
  of VAX rounding and the layout, `floovf.pli` (SS$_FLTOVF_F), `flound.pli`
  (SS$_FLTUND_F under OPTIONS(UNDERFLOW)), and `variants/formats.pli`, built
  without and with `/G_FLOAT` (D, then G and H). PLI-MANUAL.md's chapter 2 example
  (CUBES) now stops only at its FIXED-to-FLOAT conversion. Choices,
  unconfirmed: FLOAT DECIMAL(1) is written with a point and no digit after
  it (` 2.E+10`), A.3.1.2's "a decimal point, p-1 fractional digits" read
  literally; FLOAT BINARY(113)'s decimal precision, 35 by ⌈p/3.32⌉, is made
  34, FLOAT DECIMAL's limit; a floating constant's precision counts its
  mantissa's leading zero (`0.1E0` is FLOAT DECIMAL(2)), as a FIXED
  constant's does.
- **2026-11-30:** Subtask 6, mixed expressions and conversions. sema has
  a `Convert` node (`tree.go`), written wherever a value the program
  computes meets a type of another kind: `toBinary` (an unscaled decimal
  meeting binary, FIXED BINARY(1+⌈3.32p⌉)), `toFloat` (any FIXED value
  meeting FLOAT, straight to the operation's type, one rounding),
  `convertTo` (an assignment's value, straight to the target's type), and
  `integer` (any non-integer value where an integer is needed, with NOTINT,
  "this FLOAT BINARY(24) value isn't an integer"); a value of the same
  kind and another scale or format is left for the IR to line up, as
  before. `arithmetic` and `compare` take an operator's position rather
  than an `ast.Infix`, so other code can build them. A controlled DO's
  variable may be of any arithmetic type (`controlled`): a FIXED BINARY(p)
  variable with integer parts keeps the longword loop; any other is
  `generalDo`'s, the start converted to the variable's type, the limit and
  step kept in their own types and read as `Held` values, `Do.Test` the
  comparison in the derived type (by the step's sign, tested each pass when
  it isn't a constant) and `Do.Next` the variable plus the step converted
  back. The IR (`ir/lowerconvert.go`, whose comment has the table) lowers a
  Convert by its pair of kinds, exact until one truncation or rounding:
  binary to decimal by the new `LongToPacked` (CVTLP), then a MULP by 5^q
  (or 2^-q) and an ASHP to the target's scale; decimal to binary by ASHP,
  MULP by a power of 2, and DIVP by a power of 5, then the new
  `PackedToLong` (CVTPL) into a temporary, then a DIVL by 2^-q' for a
  negative scale; binary to FLOAT by `LongToFloat` (CVTLx) and a MULx by
  2^-q; FLOAT to binary by a MULx by 2^q' and `FloatToLong` (CVTxL,
  truncating); decimal and FLOAT by GOVAX$PLIRTL. A held value of
  several targets is converted per target (`storeConverted`). `Cmp` has
  `Before` statements, as DecimalCmp and FloatCmp do, for a converted
  operand's. `generalDo` holds the limit and step (and the start, by the
  longword loop's rule) in slots of their types, the places of sema's
  `Held` values (`lowerer.helds`). The code generator writes each new
  statement as its instruction (`codegen/convert.go`). GOVAX$PLIRTL's
  routines (A.8's shape settled here): `PLIG$CVT_PF` (offset 40) and
  `PLIG$CVT_FP` (48), each given the source's and the target's class SD
  descriptors, in the new module `plirtl_convert.mar` (GSMATCH 1,3; the
  options file, BUILDPLIRTL.COM, and the system volume's sources list
  it): CVTPS and LIBRTL's `OTS$CVT_T_x` with the fraction's digits one
  way; the other, `OTS$$CVT_x_T_R8`'s exact unrounded digits (its G kind),
  the first e+q read by CVTSP with the sign written in the guard digit's
  place, an ASHP into the target finding a value too large (the entry
  mask's DV: SS$_DECOVF). Golden `convert.pli` in `ir/testdata` and
  `codegen/testdata`, `testdata/arith.pli`'s new cases in sema; the
  corpus's `convert.pli` and `doarith.pli` (both also with paging on) and
  `cvtovf.pli`, and the variants `cvtfmts.pli` (without and with
  `/G_FLOAT`, D, then G and H through both routines) and `notint.pli`,
  every output worked by an independent model of A.5's layout and VAX
  rounding before the run, which matched it but for one line of mine laid
  out by hand without the model. PLI-MANUAL.md's chapter 2 example (CUBES) now
  stops at `**` (subtask 7), and chapter 14 lists the two routines.
  Choices, unconfirmed: a DO's start, limit, and step are no longer an
  integer context (no NOTINT): an integer variable with a FLOAT or scaled
  limit is compared in the derived type, so `DO I = -5 TO -2.5E0` stops
  after -3, and MIXEDSCALE applies to the DO's test as to any expression
  (`DO I = 1 TO 2.5` is refused); an assignment converts straight to the
  target's type, not through IBM's intermediate precision (A.5's last
  column is only for a value with no target); a FLOAT value made scaled
  FIXED BINARY is multiplied by 2^q' in its own format first, so one far
  too large may be OVERFLOW rather than FIXEDOVERFLOW; a FLOAT value
  converted to FIXED DECIMAL that truncates to zero is +0.
- **2026-11-30:** Subtask 7, exponentiation. sema's `power.go` types
  `x ** y` by A.6's table: a FIXED DECIMAL or FIXED BINARY base to an
  unsigned integer constant n ≥ 1 with (p1+1)·n−1 ≤ 31 (cases A and B) is
  written as its products by squaring, in `vaxfloat.PowerBySquaring`'s
  order (`products`), which the multiplication rule types exactly: each
  product of X**i and X**j has (p1+1)·(i+j)−1 digits and the scales' sum,
  so the last is case A's or B's type and nothing on the way passes 31
  (D**3, D FIXED DECIMAL(5,2), is DEC(17,6)), and two constants fold
  exactly as products do. Anything else is the new `Power` node
  (`tree.go`), of FLOAT type: the base's own when it is FLOAT and the
  exponent FIXED(p,0) (case C), else `floatResult`'s, the base converted
  (`toFloat`); an integer exponent stays one, made FIXED BINARY if decimal
  (`toBinary`), so I**J of two FIXED BINARY(31) values is FLOAT BINARY(31),
  D, by OTS$POWDJ; any other is made FLOAT of the power's type. A power of
  two constants with an integer exponent is folded as OTS$POWxJ computes it
  (`foldPower`: PowerBySquaring with vaxfloat's operations in the format),
  only when no step overflows, underflows, or divides by zero and the base
  isn't 0 to a power of 0 or less. The IR's `Power` statement
  (`ir/lowerpower.go`) names the routine by format and exponent, OTS$POWRJ,
  POWDJ, POWGJ, POWHJ_R3 or OTS$POWRR, POWDD, POWGG, POWHH_R3, its result
  in a floating temporary or straight in the target unless the target has
  an index (the call changes the registers it would be in). The code
  generator (`codegen/power.go`) pushes the exponent (PUSHL) and the base
  by value (PUSHL, `MOVQ x,-(SP)`, `MOVO x,-(SP)`), CALLS with the count
  of longwords, and copies the result from R0 by MOVL, MOVQ, or MOVO; an H
  routine's R2 and R3 join the entry mask. The `**` NOTIMPL is gone (the
  `notimpl.pli` case is now a CHARACTER operand of `**`). Golden
  `power.pli` in `sema/testdata`, `ir/testdata`, and `codegen/testdata`;
  the corpus's `powers.pli` (also with paging on) and `powund.pli`
  (MTH$_UNDEXP of 0**-1 through VMS's catch-all), and the variant
  `powfmts.pli`, built without and with `/G_FLOAT` (D, then G and H through
  all four OTS$POWG and OTS$POWH routines), every value worked by an
  independent model of VAX rounding and PowerBySquaring before the run,
  which matched it. PLI-MANUAL.md's chapter 2 example (CUBES) now stops at PUT
  EDIT (Phase 128), and its list of what the compiler handles has `**`.
  Choices, unconfirmed: `x ** 0` and a power past 31 digits' room are
  FLOAT (A.6's n ≥ 1); an exponent written with a sign (`X**-1`, `X**+2`
  is `X**2`, the prefix + dropping out) isn't an unsigned constant; a
  constant FLOAT ** FLOAT power isn't folded, nor one that would fail, so
  both behave at run time as variables would; the base of cases A and B is
  evaluated once per factor, which nothing PL/I has yet can tell apart,
  but a function reference (Phase 125) will be called once per factor
  until the products read one held value (carried forward); `2E0**-2`,
  FLOAT DECIMAL(1), is written `3.E-01`, its one digit rounded, as
  A.3.1.2 makes any FLOAT DECIMAL(1) value.
- **2026-11-30:** Subtask 8, the arithmetic and conversion built-ins.
  sema's `builtinarith.go` types ABS, SIGN, MAX, MIN, MOD, FLOOR, CEIL,
  TRUNC, ROUND, ADD, MULTIPLY, DIVIDE, BINARY, DECIMAL, FIXED, and FLOAT by
  A.9's rules, a table by name reached from a reference with arguments or
  without (`apply`, `name`), each written as simply as the IR computes it:
  the conversion built-ins, TRUNC of a FIXED value, FLOOR and CEIL of an
  integer, and ROUND to as many digits as its argument has are a
  `Convert` (which now also changes a value's precision or scale within
  its kind); ADD and MULTIPLY the operation in its derived type converted
  to (p,q); DIVIDE an `Arith` done at (p,q), whose scale sets the IR's
  shift of the dividend (a decimal one below the natural scale q1-q2 done
  there and truncated, a binary one past a quadword's 63 bits done 63 bits
  from the dividend's scale and shifted); the rest the new `BuiltinCall`
  node (`tree.go`, `Fn`), its arguments made the kind it is computed in.
  Constant arguments fold, exactly for FIXED and from the arguments rounded
  to the result's format for FLOAT. New messages CONPREC, BUILTINARGS, and
  BUILTINTYPE; precision arguments are checked as a declaration's are
  (BADPRECISION, BADSCALE, FLOATSCALE, FLOATPREC). The IR computes a
  `BuiltinCall` into a temporary of its type (`ir/lowerbuiltin.go`, whose
  comment has each one's code) with the new `When` statement, a test and
  the statements it runs inside one statement, so a built-in can stand in
  a condition's `Before` statements: ABS and SIGN by comparisons with
  zero; MAX and MIN by one comparison at the result's scale or format; MOD
  as u - w·trunc(u/w) (DIVL, or DIVP then MULP and SUBP6) plus w when the
  remainder and w have opposite signs, u when w is 0; FLOOR of scaled
  binary as ASHL right (CEIL as -FLOOR(-x)), of decimal as ASHP truncating
  then corrected by one after comparing x with the result shifted back;
  ROUND as ASHP with the round operand 5 (`Shift.Round`). FLOAT's FLOOR,
  CEIL, TRUNC, and MOD call MTHRTL's MTH$xINT and MTH$xMOD through the new
  `MathCall` statement, the arguments by reference and an H result through
  a hidden first argument (`codegen/power.go`'s `mathCall`; `When` is
  `routine.go`'s). Golden `builtins.pli` in `sema/testdata` (with every
  error), `ir/testdata`, and `codegen/testdata`; the corpus's `builtin.pli`
  (also with paging on) and the variant `bifmts.pli`, built without and
  with `/G_FLOAT` (MTH$DINT and MTH$DMOD, then the G and H routines), every
  output worked by a model of A.9's types, VAX rounding, and the LIST
  layouts written in Python before the run, which matched it. The
  `notimpl.pli` case of MOD is now INDEX (Phase 124). PLI-MANUAL.md's list of what
  the compiler handles names the built-ins. Choices, unconfirmed: ADD and
  MULTIPLY compute in the derived type first, so a product whose scale the
  31-digit cap cut has lost those digits before the conversion to (p,q),
  and one whose exact value needs more than 31 digits traps; a decimal
  DIVIDE whose shifted dividend needs more than 31 digits traps
  (FIXEDOVERFLOW), as a `/` would; a binary DIVIDE's result is judged by its
  storage, a longword, not by p; MOD(x,0) is x converted to MOD's type,
  whose integral digits are w's, so it may be FIXEDOVERFLOW; MOD of FIXED
  BINARY -2^31 by -1 traps in DIVL; a FLOAT MOD whose quotient overflows
  its format is MTH$xMOD's 0, then corrected by w; DECIMAL of FLOAT
  BINARY(24) is FLOAT DECIMAL(8), D_floating, by A.5's ⌈p/3.32⌉; BINARY or
  FIXED to a smaller binary precision doesn't narrow the value, a target
  judging it by its storage when it is stored; a FLOAT constant argument
  is rounded to the result's format before it is folded.
- **2026-11-30:** Subtask 9, the mathematical built-ins. MTHRTL's
  functions' arithmetic (the big-float engine and the function families,
  `engine.go` to `hyperbolic.go` and their tests) moved to a leaf package,
  `internal/mthrtl/mthfn`, which the PL/I compiler imports to fold
  constants without the machine; `internal/mthrtl` names its functions,
  errors, and engine primitives through aliases (`function.go`), and the
  reference functions both packages' tests use are `mthfn/mthtest`'s.
  sema's `builtinmath.go` types the 19 functions by A.10: the argument
  made FLOAT of its own base and converted precision (`floatResult` of it
  with itself), the result that type, ATAN and ATAND of two arguments
  their derived FLOAT type; a `BuiltinCall` of the new Fn values FnAcos to
  FnTanh (`Fn.IsMath`). Constant arguments fold with `mthfn`'s function of
  the routine's family, so a folded value is the routine's to the bit,
  except where the routine would signal (SQRT(-1E0), LOG(0), ATAN(0,0), an
  EXP out of range, an underflow), which are left to run time. The IR's
  `mathBuiltin` is one `MathCall` of `mathRoutine`'s name (MTH$ and the
  format's letter, A for F's logarithms, ATAN2 and ATAND2 for two
  arguments), its arguments made the result's format, its result straight
  into an unindexed target (`storeFloat` now passes any `BuiltinCall` its
  target). `TestMathRoutinesExist` holds every name the IR can call, in
  every format, to `mthrtl.Routines`. Golden `math.pli` in `sema/testdata`
  (with the errors; `scope.pli`'s bare `SQRT` is now BUILTINARGS rather
  than NOTIMPL), `ir/testdata`, and `codegen/testdata`; the corpus's
  `mathfns.pli` (also with paging on), `mathneg.pli` (MTH$_SQUROONEG,
  severe, through VMS's catch-all), and the variant `mathfmts.pli`, built
  without and with `/G_FLOAT` (D, then G and H through MTH$Gxxx and
  MTH$Hxxx); every value worked before the run by an independent model
  (Python's decimal module at 90 digits, VAX rounding, the LIST layouts).
  The model's first answers were wrong twice, and the run right: `60E0`
  is FLOAT DECIMAL(2), and MTH$_SQUROONEG is a severe error (VMS's
  definition, %X1682A4), not a warning. The PL/I programs test's address
  mask now also covers an MTH$ condition's `user PC` line, which `powund`
  matched only by chance. PLI-MANUAL.md's list of what the compiler handles names
  the functions. Choices, unconfirmed: a function of constants the
  routine would fail on compiles without a message and fails at run time,
  as a power's does; a FIXED argument's FLOAT precision follows A.5, so
  SQRT(2) is FLOAT DECIMAL(1) and is written in one digit, as IBM's rule
  gives.
- **2026-11-30:** Subtask 10, end to end. Three corpus programs and a
  variant, each run first by the host's `govax pli`, `macro`, `link`, and
  `run` and held to output worked before the run by the models the
  earlier subtasks used (A.4's and A.9's types, VAX rounding of every
  operation, Python's decimal module for MTHRTL's functions, the LIST
  layouts), which every one matched. `ledger.pli` (also with paging on):
  a loan paid off month by month with ROUND to the cent and the last
  payment cut to what is owed, savings compounded at a rate DIVIDE
  truncates to eight places, an invoice rounded and taxed, a refund
  rounded half away from zero, a bill split three ways, and 25+1/3 made to
  work by DIVIDE's precision and by whole numbers first. `onethird.pli`:
  25+1/3 at run time, the ADDP6 into FIXED DECIMAL(31,30) trapping
  (SS$_DECOVF, PSL's V set and N and Z clear, the truncated 5.33... being
  positive); folded, it is CONSTOVERFLOW, already held by
  `TestArithResult`. `numeric.pli` (also with paging on): Newton's square
  root, Simpson's rule for pi, and e as a series in F_ and D_floating
  against SQRT, ATAN, and EXP, and 1E0/N, FLOAT DECIMAL(1) over FIXED
  BINARY(15), computed in F_floating though stored in D_floating.
  `variants/numfmts.pli`, built without `/G_FLOAT` (four FLOATPREC
  warnings) and with it (G and H, MTH$GSQRT, MTH$HSQRT, MTH$HEXP).
  `TestPLIVariants` now runs every build with paging off and those of
  `pliPagingVariants` (`formats`, `numfmts`) with paging on too, so every
  format is computed in both paging modes. Found and fixed: the host's
  `govax pli` had no way to ask for `/G_FLOAT`; it has `--g-float` now
  (`cmd/govax/grammar.go`, `TestPLICommand`, PLI-MANUAL.md's chapter 3), and
  MANUAL.md's list of subcommands, which lacked `govax pli`, has it.
- **2026-11-30:** Subtask 11, the close-out. PLI-MANUAL.md's chapter 6 is
  arithmetic's whole chapter (INTEREST, a balance grown three ways, with
  the F_floating surprise of LOG of a FIXED DECIMAL(6,4) argument; the
  types and Table 8-3; constants; the result-type table with THIRD's
  25+1/3 and MIXEDSCALE; conversions and NOTINT; exponentiation; the
  built-ins; the conditions and the messages each gives), every example
  run on govax; section 17 has the phase's choices; chapter 13 has a
  paragraph on packed and floating code; chapter 14's PUT_ITEM has the
  scaled binary descriptor and layout; the status note counts chapter 6.
  PLI-INTERNALS.md's section 7 tours the design, type to instruction.
  HELP PLI gains an Arithmetic topic, the host's `--variant` and
  `--g-float`, and GOVAX$PLIRTL's conversions (helplib.hlb rebuilt).
  PLAN.md summarizes the phase.
