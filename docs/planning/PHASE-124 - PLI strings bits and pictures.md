# Phase 124 — PL/I strings, bits, and pictures

**Status:** done 2026-11-30. Subtask 1, the survey (Part A), accepted by
the author 2026-11-30 ("The review"); subtasks 2 to 10 done 2026-11-30.
Needs Phase 123. Part of the PL/I program laid out in `PHASE-119 - PLI
support.md` (Decisions 7, 8, 12). "Where things stand", at the end, is the
follow-up list.

## Goal

The non-arithmetic computational types and every conversion that
involves them:

- **CHARACTER(n)** and **CHARACTER(n) VARYING** (a length word and the
  text): assignment with padding and truncation, comparison with
  blank padding, concatenation `||`, substrings;
- **BIT(n)** and **BIT(n) ALIGNED**, unaligned bit strings of any length
  at any bit offset, through `EXTV`/`EXTZV`/`INSV` and byte moves; the
  bit operators `^ & |` on strings of any length, comparison, `||`;
  BIT(1) as PL/I's truth value in IF and WHILE;
- **PICTURE** (the manual's Table 8-4: `9 Z * Y V S + - $ , . / B CR DB`
  and the encoded-sign digits of Table 8-5), stored as characters,
  assigned from and converted to arithmetic values through `EDITPC` and
  `CVTTP`/`CVTPT`, and the VALID built-in;
- **conversions between strings and numbers** (Appendix A): arithmetic to
  character and back (with ERROR and `PLI$_CNVERR` for a bad character
  value from Phase 127 on), arithmetic to bit and back, bit to character
  and back;
- **the string built-ins**: BOOL, COLLATE, COPY, HIGH, INDEX, LENGTH,
  LOW, SEARCH, STRING, SUBSTR, TRANSLATE, TRIM, VERIFY; the conversion
  built-ins BIT, BYTE, CHARACTER, RANK, UNSPEC;
- **pseudovariables**: SUBSTR, UNSPEC, STRING (as targets), the manual's
  12.5;
- string temporaries for expressions whose length is known only at run
  time.

## Non-goals

- Stream I/O's edit conversions (Phase 128), which reuse this phase's
  conversion routines.

## What exists

- Phase 123's arithmetic and result-type table; the CPU's character,
  bit-field, and `EDITPC` instructions; FORTRAN's character code
  (`MOVC3`/`MOVC5`, `CMPC5`) as a model.

## What must be created

- sema's string and bit rules (result lengths, VARYING results), the
  conversion table's string rows;
- the IR's string and bit operations, run-time-length temporaries (on the
  stack, freed at the statement's end);
- GOVAX$PLIRTL's conversion routines (`plig_convert.mar`): arithmetic to
  character in PL/I's formats, character to arithmetic (a parser of
  PL/I's constant syntax), bit strings to and from both; the compiler
  calls them, and stream I/O will too.

## What must be carried forward

- The conversion routines are GOVAX$PLIRTL's single implementation, used by
  assignment, the built-ins, and GET and PUT.
- How a FIXED value converts to CHARACTER (its length, its blanks) is
  what PUT LIST will print (Phase 128): one rule.

## Design notes

- **Converting a number to a string** follows Appendix A: a FIXED value
  of precision p and scale q becomes a string of a length computed from p
  and q, right-justified; a FLOAT value an E-form of the precision's
  digits. The doc comment shows each case's length formula.
- **Unaligned bit strings** are addressed by byte and bit offset; short
  ones (≤ 32 bits) through `EXTZV`/`INSV`, long ones by a GOVAX$PLIRTL move
  routine.
- **Pictures** become an `EDITPC` pattern at compile time (the picture's
  characters mapped to the pattern operators), with GOVAX$PLIRTL only for what
  `EDITPC` can't express.

## Open questions

- Characters of a picture not expressible in `EDITPC` (the survey lists
  them); a drifting `$` in mid-picture.
- TRIM's and TRANSLATE's details where the manual's examples are the only
  rule.

## Subtasks

Revised by the survey (A.15, question 10) and accepted at its review.

1. **Survey** (done 2026-11-30; accepted by the author, "The review"):
   8.2.4, 8.3, 8.4, 12.5, Appendix A's string rows, chapter 19's string
   and conversion functions.
2. **CHARACTER and VARYING** (done 2026-11-30): VARYING's storage and INITIAL; assignment,
   comparison, `||`, SUBSTR (built-in and pseudovariable), LENGTH; frame
   and stack temporaries (A.8); PUT LIST of VARYING; the `strfn` package
   and folding.
3. **BIT strings** (done 2026-11-30): constants, storage aligned and unaligned (the
   structures' bit members compiled), assignment, `^ & |` and `||` of any
   length, comparison, SUBSTR of bits, BIT(n) tests and stored BIT(1)
   values, NOTBIT, PUT LIST of bits, the long-string routines.
4. **Arithmetic and character conversions** (done 2026-11-30): `PLIG$CVT_TEXT` cut from PUT
   LIST, `PLIG$CVT_FROM_TEXT`, `arith.go`'s string rows, ASSIGNCVT,
   INITCVT, NOTARITH, BADCOMPARE, CHARACTER(), the interim ERROR.
5. **Conversions involving bits** (done 2026-11-30): numbers to and from bits (IBM's
   lengths, the reversal), characters to and from bits, BIT().
6. **PICTURE** (done 2026-11-30): the `picture` package (rules, p and q, patterns, the Go
   model), storage and INITIAL, assignment both ways, a picture in
   expressions and comparisons, VALID, ROUND of a picture, PUT LIST of a
   picture.
7. **The string built-ins** (done 2026-11-30): BOOL, COLLATE, COPY, HIGH, INDEX, LOW,
   SEARCH, TRANSLATE, TRIM, VERIFY; the stack temporaries of A.8, and
   with them CHARACTER(x,n) with a computed n (from subtask 4).
8. **The conversion built-ins and pseudovariables** (done 2026-11-30): BYTE, RANK, UNSPEC
   and STRING (built-ins and pseudovariables), BINARY, DECIMAL, FIXED, and
   FLOAT of strings.
9. **End to end** (done 2026-11-30): text processing, bit maps, report formatting with
   pictures (the manual's examples among them), both paging modes.
10. **Close-out** (done 2026-11-30): PLI-INTERNALS.md's section on strings and pictures,
    PLI-MANUAL.md's chapter and section 17's choices, HELP PLI's topic.

# Part A — the survey (2026-11-30)

What strings, bits, and pictures must do, from the 1983 manual
(*Programming in VAX-11 PL/I*, cited by section: 8.2.4 pictures, 8.3
character strings, 8.4 bit strings, 12.1–12.5 assignment, operators,
conversion, and pseudovariables, 14.4's tests, 17.1.2.4's PUT LIST,
chapter 19's built-ins, Appendix A's A.1.2–A.4), with the 1980 User's
Guide beside it (**UG**: its 2.2's `/CHECK` and its Appendix B messages),
and IBM's *Enterprise PL/I for z/OS Language Reference* only where
DIGITAL's is silent (PHASE-119's Decision 1; each such use is marked
**IBM**). Two passages the OCR mangled were read from the PDF (page
numbers the manual's; the PDF's are 17 more): Table 8-4 (page 106) and
Table 8-5 (page 109), whose +0 and −0 are `{` and `}`, and the PRICE
example (page 107). The VAX Architecture's EDITPC (its Table 9-2, as
`internal/cpu/editpc.go` has it, held to VMS by Phase 35's probe) is
read for what a picture can be made of. Choices the manuals leave to
govax are marked *unconfirmed*; there is no VAX-11 PL/I to ask.

A.1 is where earlier phases left strings; A.2 the types and their
storage; A.3 constants; A.4 the operators; A.5 conversions; A.6 pictures;
A.7 bit strings at run time; A.8 character strings and temporaries at run
time; A.9 the built-ins; A.10 the pseudovariables; A.11 GOVAX$PLIRTL's new
routines and PUT LIST; A.12 the conditions until Phase 127; A.13 new
messages; A.14 where the manuals disagree; A.15 the questions for the
review.

## A.1 Where earlier phases left strings

- **The front end reads everything**: the lexer makes character and bit
  constants (`'EF8'B4`, replication factors `(3)'AB'`, MaxBitText's 1000
  characters); the parser reads PICTURE's string, `CHARACTER(n) VARYING`,
  `BIT(n) ALIGNED`, and the `||`, `^`, `&`, `|` operators; Phase 121's
  `complete.go` checks VARYING needs CHARACTER and ALIGNED needs BIT, and
  `structures.go` lays out every member (VARYING's word, unaligned bits
  at the next bit, a picture's characters by `pictureLength`). Nothing
  reads a picture's characters beyond counting them: no rule of 8.2.4.4
  is checked.
- **CHARACTER(n), fixed and constant-length**, compiles (Phase 120):
  storage, INITIAL, assignment by `MOVC3`/`MOVC5` with a blank fill,
  comparison by `CMPC3`/`CMPC5` and an unsigned branch, constants folded
  and compared padded (`padded`), PUT LIST.
- **BIT** is only BIT(1) as a comparison's result, tested by IF and DO
  WHILE, with `&`, `|`, `^` short-circuiting on BIT(1) operands (Phase
  120). Storing a bit value, a bit constant, comparing bits, PUT LIST of
  a bit string, a test of a non-BIT value, and every unaligned member of
  a structure are NOTIMPL.
- **NOTIMPL until this phase**: `||`, VARYING, PICTURE, a CHARACTER length
  that isn't a constant, every string and conversion built-in but those
  Phase 123 did, conversions between arithmetic and string values
  (`convertTo`), a string argument of an arithmetic built-in.
- **What it can use**: Phase 123's PUT LIST, which already makes FIXED and
  FLOAT values into A.3.1's characters (`PLIG$PUT_ITEM`, `EDITPC` with a
  31-digit pattern, `SCALED_PATTERN`, `FLOAT_ITEM`) and is the routine
  this phase's conversion to CHARACTER is cut from; `sema/arith.go`, the
  one result-type table; the preprocessor's string built-ins
  (`prep/builtins.go`, Phase 122), which already follow chapter 19's rules
  at compile time; the CPU's character instructions (`MOVC3`, `MOVC5`,
  `CMPC3`, `CMPC5`, `LOCC`, `SKPC`, `MATCHC`, `SCANC`, `SPANC`, `MOVTC`),
  bit-field instructions (`EXTV`, `EXTZV`, `INSV`, `FFS`, `FFC`, `BBS`),
  and decimal string ones (`EDITPC`, `CVTPT`, `CVTTP`, `CVTPS`, `CVTSP`),
  all held to VMS; LIBRTL's `OTS$CVT_T_x`; VMS's descriptor classes and
  types for every string (A.2).

## A.2 The types and their storage

| Type | Length | Storage | Descriptor (the calling standard) |
|---|---|---|---|
| CHARACTER(n) | 0–32767, default 1 (8.3.2) | n bytes, byte-aligned | class S, dtype T |
| CHARACTER(n) VARYING | the same, the maximum | a word, the current length, then n bytes; word-aligned (Phase 121's A.8) | class VS, dtype VT (the pointer to the word, DSC$W_MAXSTRLEN n) |
| BIT(n) ALIGNED | 0–32767, default 1 (8.4.2) | ⌈n/8⌉ bytes from a byte | class S, dtype V |
| BIT(n) | the same | n bits from any bit in a structure or array; a scalar starts a byte | class UBS, dtype VU (DSC$L_POS the bit offset) |
| PICTURE 'p' | its characters, V none, CR and DB two | that many bytes | class S, dtype T for its characters; for its value, the picture's block (A.6.5) |

- **A bit string's first bit is the lowest** (8.4: "the leftmost bit (as
  represented by PUT LIST) in the lowest memory location"). Bit *i* of
  BIT(n), counted from 1 as PUT LIST writes it, is bit (*i*−1) mod 8 of
  byte ⌊(*i*−1)/8⌋. That is the VAX's own order for a bit field, so a
  string of 32 bits or fewer is `EXTZV`'s value with its first bit in bit
  0 and padding (zeros on the right, A.2) in the high bits for nothing;
  and `UNSPEC` of FIXED BINARY(15) 2 is `'0100000000000000'B` (19.2), the
  low bit first.
- **A VARYING value's current length** is undefined until it is assigned
  or initialized (8.3.2.2). SIZE counts the word (19.2: CHAR(5) VARYING
  is 7 bytes).
- **The derived arithmetic types** (12.4.2): a bit string is FIXED
  BINARY(31,0), a character string FIXED DECIMAL(31,0); a picture has the
  attributes FIXED DECIMAL(p,q) (8.2.4.1, A.1.2). These are `arith.go`'s
  new rows (Phase 123's carry-forward).
- **A picture's p and q** (A.1.2, A.4): p counts the characters that
  specify digits (9, Z, *, Y, T, I, R, and all but the first of a
  drifting string), q those of them right of V; p ≤ 31, as any FIXED
  DECIMAL.

## A.3 Constants

- **Character** (8.3.1): apostrophes, `''` for one; up to 1000 characters
  (UG's STRGTOOBIG); a replication factor `(r)'s'` repeats it (8.4.5).
  Typed CHARACTER(n), n its length (a null string `''` is CHARACTER(0)).
- **Bit** (8.4.1): `'...'B` or `B1` to `B4`, each character 1 to 4 bits
  (`'EF8'B4` is twelve bits), replication allowed; BIT(n), n the bits. The
  lexer already gives one copy's bits as 0s and 1s.
- **In the MACRO file**: character constants as `.ASCII` (Phase 120); bit
  constants as `.BYTE` data, the first bit low, with the source's
  spelling in a comment; a string operation on constants is folded (A.9)
  into one.

## A.4 The operators

From 12.2.1–12.3 (Table 12-1 and 12-2's priorities, which the parser
already has):

| Operation | Operands | Result | Notes |
|---|---|---|---|
| `x \|\| y` | both CHARACTER or both BIT (12.2.2) | CHARACTER(l1+l2) or BIT(l1+l2); VARYING if either is, its length known only at run time (A.8) | a picture counts as CHARACTER (its characters, A.3.2), *unconfirmed* |
| `^x` | BIT (12.2.1) | BIT(l), every bit complemented | |
| `x & y`, `x \| y` | BIT (12.2.2) | BIT(max(l1,l2)), the shorter padded with zeros on the right (**IBM**) | |
| `= ^= < > <= >= ^< ^>` | two of the same type (12.2.2) | BIT(1) | the rules below |

**Comparison.** 12.2.2: "Relational operators must have two operands of
the same type", and UG's BADCOMPARE: "The operands of relational
operators must both be arithmetic values, string values or compatible
noncomputational items." So:

- **arithmetic with arithmetic**: Phase 123's derived type; a picture is
  its FIXED DECIMAL(p,q) value;
- **character with character**: the shorter padded with blanks on the
  right (**IBM**; Phase 120's rule, `CMPC5`), characters compared as
  unsigned bytes (ASCII order, COLLATE()); a VARYING operand by its
  current length;
- **bit with bit**: the shorter padded with zeros on the right, compared
  left to right, the first differing bit deciding (`1` > `0`) (**IBM**);
- **character with bit**: both "string values"; the bit string becomes
  `0`s and `1`s (A.3.3) and the comparison is of characters (**IBM**);
- **a picture with a character string** is of characters (its own,
  A.3.2), with an arithmetic value or another picture arithmetic
  (*unconfirmed*: IBM's rule for numeric character data);
- **arithmetic with a string**: BADCOMPARE, an error, naming the
  conversion built-ins. IBM would convert the string to arithmetic;
  12.2.2 and the UG say no (A.15, question 3).

**Truth values** (14.4's IF, 14.1.2's DO WHILE, 14.1.4's UNTIL): "If any bit of the
value is 1, then the test expression is true." A BIT(n) value of any
length is tested so (`TSTL` of a short one, `LOCC`-like scanning by a
routine for a long one, A.7). A test of a value that isn't BIT is
converted to bit first (A.5), with a warning NOTBIT (A.13); so is an `&`,
`|`, or `^` operand that isn't BIT (A.15, question 3).

**Short-circuiting** (12.3: "evaluation ... may be terminated as soon as
its result is known") is right only for BIT(1) operands: `'10'B &
'01'B` is `'00'B`, false, though each operand is true. So `&` and `|`
stay Phase 120's branches when both operands are BIT(1), and compute the
value otherwise, testing it after.

## A.5 Conversions (Appendix A, 12.4)

Each conversion makes an *intermediate* value of the source, then fits it
to the target (A.2: a bit target padded with zeros or cut on the right;
A.3: a fixed character target padded with blanks or cut on the right, a
VARYING one given the intermediate cut to its maximum; A.1: an arithmetic
target by A.1.1):

| From → to | Intermediate | Length when nothing gives one |
|---|---|---|
| FIXED DECIMAL(p,q) → CHARACTER | A.3.1.1: right-justified digits, a point before q of them, `0.` with no integral digits, a minus just before the first digit, leading zeros blank but the last | p+3 (every example of A.3.1.1 is; PUT LIST's already) |
| FIXED BINARY(p,q) → CHARACTER | the value made FIXED DECIMAL(1+⌈p/3.32⌉, ⌈q/3.32⌉) first (Phase 123's A.5), then as above | that p′+3 |
| FLOAT → CHARACTER | A.3.1.2: sign or blank, a digit, a point, p−1 digits, E, the exponent's sign and digits; a binary value as FLOAT DECIMAL(⌈p/3.32⌉) | p+6 (F, D), p+7 (G), p+8 (H) |
| picture → CHARACTER | its characters, as they are (A.3.2) | its length |
| BIT(n) → CHARACTER | a `0` or `1` per bit (A.3.3) | n |
| CHARACTER → arithmetic | the string read as an arithmetic constant (A.1.4); null or all blanks is 0; any other character ERROR; then A.1.1 to the target: excess fraction digits truncated, FIXEDOVERFLOW for too many integral digits | FIXED DECIMAL(31,0) (12.4.2), so `'1.5' + 1` is 2 |
| BIT(n) → arithmetic | a nonnegative FIXED BINARY, the first bit the most significant (A.1.3); FIXEDOVERFLOW at 2³¹ or more; null is 0 | FIXED BINARY(31,0) |
| picture → arithmetic | its FIXED DECIMAL(p,q) value, extracted (A.1.2, A.6.4) | (p,q) |
| arithmetic or picture → BIT | the absolute value's integral part as a FIXED BINARY integer, its binary digits (A.2.1); FIXEDOVERFLOW past 31 bits | FIXED BINARY(p,q): p−q; FIXED DECIMAL(p,q): ⌈3.32·(p−q)⌉; FLOAT BINARY(p): p; FLOAT DECIMAL(p): ⌈3.32·p⌉; each at least 0 and at most 31 (**IBM**) |
| CHARACTER → BIT | a bit per character, `0` or `1`; any other, blanks included, ERROR (A.2.2) | n |
| anything → picture | made FIXED DECIMAL(p,q) by the rules above, then edited (A.4, A.6.3) | |

- **The bit length of a number follows IBM**, which the 1983 manual's
  own example requires (8.4.4: the constant 1, FIXED DECIMAL(1), "is
  converted to a FIXED BINARY(4) value", then the bit string `'0001'B`,
  so BIT(10) = 1 is `'0001000000'B`). ⌈3.32·1⌉ is 4; Phase 123's
  `BinaryFromDecimal`, 1+⌈3.32p⌉, counts a sign bit a bit string doesn't
  have, so the conversion to bit has its own formula (A.15, question 5).
  `0.2312`, FIXED DECIMAL(4,4), has p−q = 0 bits (A.2.1: "an all-zero bit
  string" once padded).
- **What a character string may hold** to become a number (A.1.4: "any
  series of characters that describes a valid arithmetic constant"):
  blanks at either end, an optional sign, then a fixed-point or
  floating-point decimal constant (8.2.2.1, 8.2.3.1); no binary constant,
  as the language has none (Phase 120's review). Blanks inside, or a sign
  after blanks after the sign, are ERROR, *unconfirmed* (IBM allows
  blanks only at the ends too). The value is exact until its one
  truncation or rounding to the target, as a constant's is (Phase 123's
  A.3): a FLOAT target gets the checked text through `OTS$CVT_T_x`, a
  FIXED one the digits and exponent as packed decimal shifted by `ASHP`.
- **A FIXED BINARY value with more digits than its converted precision**
  (a FIXED BINARY(3) holding 100, which its byte allows, A.1.1) has no
  room in p′+3 characters. PUT LIST widens the item (Phase 123's choice);
  an assignment's or CHARACTER()'s length is fixed when compiling. The
  survey proposes FIXEDOVERFLOW there, A.1.1's rule for the step to
  FIXED DECIMAL(p′), and leaves PUT LIST as it is (A.15, question 6).
- **Implicit conversions warn** (12.4.3: "the compiler issues a warning
  message that an implicit conversion is taking place"; its example is a
  character constant given to FIXED DECIMAL; UG's ASSIGNCVT, NOTARITH,
  INITCVT). govax warns when an assignment, an INITIAL value, or an
  operand crosses between arithmetic (a picture counting as arithmetic),
  character, and bit; not between two arithmetic types, which Phase 123
  converts silently and A.1 says only "may" warn of (A.15, question 4).
  A conversion built-in (BINARY, BIT, CHARACTER, DECIMAL, FIXED, FLOAT)
  is the way not to be warned.
- **Every conversion is one GOVAX$PLIRTL routine or an instruction**,
  never two copies (the carry-forward): arithmetic to character is
  PUT LIST's code made a routine that both call; character to arithmetic
  the routine Phase 128's GET LIST will call.

## A.6 Pictures

### A.6.1 The rules (8.2.4.4, Table 8-4)

A picture's characters, upper or lower case alike, each optionally
preceded by an iteration factor `(n)`, a positive integer constant:

| Characters | Meaning | Rules |
|---|---|---|
| `9` | a digit, always shown | |
| `Z` | a digit, a leading zero blank | not with `*`; not right of `9 T I R` or a drifting string; right of V only if every digit right of V is Z, and then fractional zeros blank only when the whole value is zero |
| `*` | as Z, with `*` for a blank | as Z |
| `Y` | a digit, every zero blank, significant or not | |
| `T` `I` `R` | a digit with the sign encoded (Table 8-5): T either sign, I `+` only, R `−` only | at most one in a picture; not with `S + - CR DB` |
| `V` | the assumed point; no character | at most one; none means at the right end |
| `. , / B` | inserted characters; B always a blank | inserted only after significance (a digit, or V with significant fraction digits, to its left); otherwise blank (or `*`) |
| `$ + - S` | drifting or single: `$` a dollar; `+` plus if ≥ 0; `-` minus if < 0; `S` either | one alone is an insertion, before or after all the digits; a series of n is a drifting string, its rightmost n−1 digit positions; one drifting string at most; no digit position left of it; it may hold V (then every digit right of V is in it) and insertion characters |
| `CR` `DB` | two characters if the value is < 0, two blanks otherwise, in the case written (`Cr` gives `Cr`) | not both; not with `S + -`; right of every digit |

Table 8-5, from the PDF: +0 to +9 are `{ A B C D E F G H I`, −0 to −9 are
`} J K L M N O P Q R`, the VAX's own overpunch (`CVTPT`'s and
`internal/cpu/decimalconvert.go`'s).

The skeletal doc's open question, a drifting `$` in mid-picture, the rules
settle: a single `$` must stand before or after all the digits, and no
digit can be left of a drifting string, so `'99$99'` is an error
(BADPICTURE, A.13), not a case to make work.

### A.6.2 Worked from the manual

| Picture | p,q | Value | Characters | Source |
|---|---|---|---|---|
| `'$99999V.99DB'` | 7,2 | 12003.00 | `$12003.00  ` | 8.2.4.1 (CREDIT) |
| | | −12003.00 | `$12003.00DB` | |
| `'$$9V.99'` | 4,2 (the survey had 3,2: corrected in subtask 6) | .98 | ` $0.98` | 8.2.4.4 (PRICE) |
| | | 98 | `$98.00` | |
| `'$$9.99'` | 4,0 | .98 | ` $0.00` | (BAD_PRICE: V at the end) |
| | | 98 | ` $0.98` | |
| `'ZZZV.ZZ'` | 5,2 | 0.02 | `   .02` | (NUM) |
| `'ZZZ.VZZ'` | 5,2 | 0.02 | `    02` | (BAD_NUM: the point before V needs an integral digit) |
| `'$$$$$$V.$$'` | 7,2 | 15000.50 | `$15000.50` | 19.2 (VALP: valid) |
| | | the text `50000.50 ` | — | (not one the picture can make: VALID is `'0'B`) |

The manual's comments drop the leading blank (`$0.98` for ` $0.98`); the
pictures' lengths say it is there.

### A.6.3 Editing: EDITPC

Assignment to a picture is "converted to fixed decimal, with precision
and scale as specified by the picture" and then "edited" (8.2.4.2): the
first step is A.5's conversion to FIXED DECIMAL(p,q), which signals
FIXEDOVERFLOW for too many integral digits (the `ASHP` or the
conversion's own trap) and truncates excess fraction digits; the second
is one `EDITPC` of those p digits by a pattern the compiler makes from
the picture, one operator or two per picture character (the VAX
Architecture's Table 9-2):

| Picture | EDITPC |
|---|---|
| `9` | `EO$MOVE` after `EO$SET_SIGNIF` (where the first 9 or T I R comes) |
| `Z` | `EO$MOVE` with the fill a blank |
| `*` | `EO$LOAD_FILL '*'` at the start, then `EO$MOVE` |
| `V` | nothing, but `EO$SET_SIGNIF` there when fraction digits follow, so `V.` shows the point; and `EO$BLANK_ZERO` over the whole field at the end when they are Z or `*`, or in a drifting string |
| `. , / B` | `EO$INSERT c` (a blank or `*` before significance, as 8.2.4.4 asks) |
| a drifting string of n | `EO$LOAD_SIGN` (`$`), or `LOAD_PLUS`/`LOAD_MINUS` (`+ - S`), then `EO$FLOAT n−1` (insertions inside as `EO$INSERT`), then `EO$END_FLOAT`: the symbol lands just left of the first significant digit, or in the last position, exactly 8.2.4.4's rule; an insertion character takes the symbol when the digit right of it is the first significant one |
| a single `$ + - S` | `LOAD_SIGN`/`LOAD_PLUS`/`LOAD_MINUS`, then `EO$STORE_SIGN` |
| `CR` (`DB`) | `EO$LOAD_SIGN ' '`, `EO$LOAD_MINUS 'C'`, `EO$STORE_SIGN`, `EO$LOAD_MINUS 'R'`, `EO$STORE_SIGN`, in the case written |

Two picture characters have no EDITPC operator, the skeletal doc's
open question: **Y** (a zero shown blank even once significant) and
**T, I, R** (a digit and a sign in one character). Each is a fix-up after
the `EDITPC`, at a place known when compiling: a Y position's `0` made a
blank; a T, I, or R position's digit made Table 8-5's letter when the
sign asks for it. The rest of A.6.2's examples come out of EDITPC exactly
(each row is a case of the corpus).

**A negative value** into a picture without `S + - T I R CR DB`: A.4 says
ERROR, 8.2.4.2 says FIXEDOVERFLOW ("because the sign would be lost").
The survey proposes A.4's (A.14, A.15 question 2): `EDITPC` leaves N set
for a negative value (cleared for −0), and a branch on it signals.

### A.6.4 Extracting a value, and VALID

A picture used as a number is its FIXED DECIMAL(p,q) value (A.1.2),
"extracted" from the characters by the picture (8.2.4.3): each digit
position's digit (a blank, `*`, or drifting symbol for a suppressed
zero; Table 8-5's letter for T, I, R), the sign from whichever character
carries it. A character the picture couldn't have put there is an error
(8.2.4.3: "If the contents ... do not conform to the picture, an error
occurs"), ERROR. This is GOVAX$PLIRTL's (`PLIG$PIC_VALUE`), given the
picture's block (A.6.5); the packed digits then go on as any FIXED
DECIMAL.

**VALID(x)** (19.2) is `'1'B` when x's characters are "any of the
character strings that can be created by the picture specification".
That is exactly: extraction succeeds and editing the value again gives
the same characters. govax computes it so (`PLIG$PIC_VALID`), with the
picture's own pattern, which makes VALID agree with assignment by
construction (A.15, question 1).

### A.6.5 One picture, one Go model

A picture is read once, by a leaf package (`internal/pli/picture`,
*proposed*): its rules (BADPICTURE, DUPSIGN), p and q, its length, the
EDITPC pattern and fix-ups, and a Go editor and extractor that sema uses
to fold a constant into a picture (INITIAL, a constant assigned) and the
tests use as the model the run time is held to, as `mthfn` is MTHRTL's.
The compiler writes each distinct picture's block into `$PDATA` (p, q,
length, the pattern, the fix-ups, the expanded picture for extraction),
which assignment, extraction, VALID, and Phase 128's P format item share.

## A.7 Bit strings at run time

- **Up to 32 bits** a bit string is a longword in a register, its first
  bit bit 0: `EXTZV pos,size,base` reads one from any bit of any byte
  (unaligned members, array elements at a bit stride), `INSV` writes one,
  which pads and cuts for nothing (A.2's right is the high end). `&` is
  `MCOML` and `BICL3`; `|` `BISL3`; `^` `MCOML` masked to the length;
  `||` an `INSV` of the right operand at the left's length. Equality is
  `CMPL`; order is `XORL3` then `FFS`, which finds the first differing bit
  (the lowest, PL/I's leftmost), and `BBS` on the left operand there.
  A test is `TSTL`. BIT(1) results of comparisons are branches until
  stored, then a bit.
- **Longer strings** go to GOVAX$PLIRTL routines by descriptor (class UBS
  for an unaligned one): a move with padding or cutting, the logical
  operations (one routine with an operation code, which BOOL shares), a
  comparison, a test for any 1, INDEX on bits; temporaries for them are
  bytes in the frame or on the stack (A.8).
- **Converting between bits and numbers** reverses the bit order (8.4.4:
  "extra execution time is required to reverse the order of bits"): a
  GOVAX$PLIRTL routine each way, through a 256-byte bit-reversal table.

## A.8 Character strings and temporaries at run time

- **Assignment** is Phase 120's `MOVC3`/`MOVC5`; to a VARYING target
  `MOVC3` of min(length, maximum) characters and a `MOVW` of the length;
  from a VARYING source its current length. `MOVC3` and `MOVC5` are
  correct for overlapping strings (the VAX Architecture), so `S =
  SUBSTR(S,2)` works though 12.1 says overlap isn't allowed.
- **SUBSTR** of a character string is an address and a length, no move
  (`base+i−1`, j); of a bit string, a bit position and a length.
- **Concatenation** is two moves into a temporary.
- **Temporaries**: a string whose length is known when compiling is a
  frame slot, as Phase 123's packed temporaries (`$Tn`); one whose length
  is known only at run time (a VARYING operand's `||`, TRIM, COPY,
  SUBSTR with computed arguments, CHARACTER(x,l) with a computed l) is
  made on the stack (`SUBL2` and a descriptor), SP saved at the
  statement's start in a frame slot and restored at its end, so a loop
  doesn't grow the stack (the skeletal doc's "on the stack, freed at the
  statement's end"). A result longer than 32767 characters (two VARYING
  maxima summed) is cut there, *unconfirmed*.
- **The run-time extents of AUTOMATIC strings** (8.3.2: `CHARACTER(N)`
  with N an expression, evaluated at block entry) use the same stack
  allocation but depend on parameters to be useful; the survey leaves them
  with Phase 125's `*` extents (A.15, question 8).

## A.9 The built-ins

String-handling, from 19.2 (each formula quoted from it, or **IBM**, or
*unconfirmed*):

| Built-in | Result | Rule | Computed by |
|---|---|---|---|
| BOOL(x,y,z) | BIT(max(lx,ly)) | z made BIT(4); bit k of z is the result for the pair (x,y) = (0,0), (0,1), (1,0), (1,1); the shorter padded with zeros | a constant z: the matching instruction(s) (`'0110'B` is XOR); else a routine |
| COLLATE() | CHARACTER(256) | the 256 codes in order | a constant |
| COPY(s,c) | s's kind, c·ls | c ≥ 0; 0 a null string | `MOVC3` in a loop; a constant folded |
| HIGH(l), LOW(l) | CHARACTER(l) | 255 or 0, l ≤ 32767 | `MOVC5` with that fill |
| INDEX(s,c) | FIXED BINARY(31), *unconfirmed* (19.2: "fixed-point binary integer") | the leftmost occurrence; 0 if none or either is null; bit or character, both alike | `MATCHC`; bits by a routine |
| LENGTH(s) | FIXED BINARY(31), *unconfirmed* | current length of a VARYING | a constant, or the word |
| SEARCH(s1,s2) | FIXED BINARY(31) | the position in s1 of its first character that is in s2 (A.14), 0 if none | `SCANC` with a 256-byte table (made when compiling for a constant s2) |
| STRING(r) | CHARACTER or BIT, the total length | the elements of an array (row-major) or a structure's members, concatenated; r suitable for overlay defining (9.5.7.1; UG's STRINGBIF: all bit or all character, not VARYING, not ALIGNED, connected) | the storage itself, no move |
| SUBSTR(s,i[,j]) | s's kind, length j | 1 ≤ i ≤ LENGTH(s)+1, 0 ≤ j ≤ LENGTH(s)−i+1; j omitted is LENGTH(s)−i+1; outside, undefined unless `/CHECK` (Phase 132); constants outside are SUBRANGE | A.8 |
| TRANSLATE(s,c[,d]) | CHARACTER(ls) | d defaults to COLLATE(); c padded with blanks to d's length or cut; each character of s found in d (leftmost occurrence) becomes c's at that place | `MOVTC` with a 256-byte table, made when compiling if c and d are constants, else by a routine (d read right to left so the leftmost wins) |
| TRIM(s[,e,f]) | CHARACTER, run-time length | one argument or three (19.2), not two; e's characters removed from the left, f's from the right; a null e or f removes none | `SKPC`/`SPANC` from the left; a routine for the right (no instruction scans backward) |
| VERIFY(s,c) | FIXED BINARY(31) | the first character of s not in c, 0 if every one is | `SPANC` with c's table |

Conversion (19.2, 12.4.2's Table 12-3):

| Built-in | Result | Rule |
|---|---|---|
| BIT(x[,l]) | BIT(l), or A.5's length | x arithmetic, picture, or string (character of `0`s and `1`s); l ≥ 0 |
| CHARACTER(x[,l]) | CHARACTER(l), or A.5's length | `CHARACTER(EXPRES)`, FIXED DECIMAL(7,5) 12.34567, is `  12.34567`; with l = 4, `  12` (19.2) |
| BYTE(x) | CHARACTER(1) | x ≥ 0; the character of x mod 128 (19.2, A.14) |
| RANK(c) | FIXED BINARY(15) | c one character; its code, 0–255 |
| UNSPEC(r) | BIT(n), n the bits of r's storage | r a scalar variable or an element (UG's BADUNSPREF: not a constant, not a structure); the storage's bits, first bit first; a VARYING's includes its word, *unconfirmed*; FIXED BINARY(15) 2 is `'0100000000000000'B` |
| BINARY, DECIMAL, FIXED, FLOAT | Phase 123's, with string arguments now: a bit string FIXED BINARY(31,0), a character string FIXED DECIMAL(31,0), FLOAT(char,p) FLOAT DECIMAL(p), FLOAT(bit,p) FLOAT BINARY(p) (19.2) | DECIMAL(char) and BINARY(char) need no p (12.4.2) |
| VALID(x) | BIT(1) | x a reference to a picture (A.6.4) |

- **Constants fold** for every one (two constants compared, a SUBSTR or
  TRIM of a constant, TRANSLATE of constants), by the same rules as the
  preprocessor's: the survey proposes one leaf package of the string
  built-ins' Go definitions (`internal/pli/strfn`, *proposed*) that
  `prep/builtins.go` and sema both call, as `mthfn` serves MTHRTL and the
  compiler (A.15, question 9).
- ROUND of a picture (Phase 123's carry-forward) is ROUND of its FIXED
  DECIMAL(p,q).
- INT and POSINT, built-ins and pseudovariables (12.5, 19.2), are storage
  functions, Phase 126's; DATE and TIME, Phase 128's or wherever the
  corpus first wants them.

## A.10 The pseudovariables (12.5)

- **SUBSTR(r,i[,j]) = e**: r a character or bit variable; for a VARYING
  r the substring must lie in the current value, and the length doesn't
  change. e is converted to CHARACTER(j) or BIT(j) (padded or cut) and
  stored in place. `SUBSTR(NEWNAME,4) = 'AC NEWTON'` on `ISAK DINESEN` is
  `ISAAC NEWTON` (12.5's example).
- **UNSPEC(r) = e**: e converted to bit, cut or padded with zeros to r's
  storage bits, copied in. `UNSPEC(X) = '110'B`, X FIXED BINARY(15), makes
  X 3 (12.5).
- **STRING(r) = e**: r as STRING()'s argument; e converted to its kind and
  length. `STRING(NAME) = 'FRANKLIN D. ROOSEVELT'` fills a structure of
  CHARACTER(10), (3), (10) members (12.5); `STRING(FLAGS) = '0'B` clears
  three BIT(1) members.
- A pseudovariable is a target only: of an assignment here, of GET in
  Phase 128; in an argument list it is the built-in (12.5).

## A.11 GOVAX$PLIRTL's new routines, and PUT LIST

In `plirtl_convert.mar` and a new `plirtl_string.mar` (names
*proposed*, settled by the subtasks):

| Routine | Does |
|---|---|
| `PLIG$CVT_TEXT(source, target)` | arithmetic (any descriptor PUT LIST takes) to A.3.1's characters, into a fixed or varying target; `PLIG$PUT_ITEM` calls it |
| `PLIG$CVT_FROM_TEXT(source, target)` | characters (A.5's syntax) to a packed, binary, or floating target; ERROR for a bad character |
| `PLIG$CVT_BITS_TO_L`, `PLIG$CVT_L_TO_BITS` | bit strings and integers, the order reversed |
| `PLIG$CVT_BITS_TEXT`, `PLIG$CVT_TEXT_BITS` | bits and `0`/`1` characters (only for strings past 32 bits; shorter ones in line) |
| `PLIG$PIC_EDIT`, `PLIG$PIC_VALUE`, `PLIG$PIC_VALID` | a picture by its block: editing where the fix-ups make it long, extraction, VALID |
| `PLIG$BIT_MOVE`, `PLIG$BIT_OP`, `PLIG$BIT_CMP`, `PLIG$BIT_ANY`, `PLIG$BIT_INDEX` | bit strings past 32 bits (A.7) |
| `PLIG$TRIM`, `PLIG$TABLE`, `PLIG$COPY` | TRIM's right end; a SCANC/SPANC/MOVTC table from a run-time string; COPY |

GSMATCH's minor id rises with each new entry (CLAUDE.md).

**PUT LIST** (17.1.2.4) writes the new types too: a VARYING item its
current characters; a picture its characters (A.3.2); a bit string "with
enclosing apostrophes, followed by the letter B" (`'0101'B`) in a print
file as in any; this makes the subset's PUT LIST of every computational
type whole.

## A.12 The conditions, until Phase 127

ON-units are Phase 127's; until then a condition reaches VMS's
catch-all, as Phase 123's do:

- **FIXEDOVERFLOW**: the hardware's (`SS$_DECOVF` from `ASHP`, `CVTLP`,
  `EDITPC`; `SS$_INTOVF`), and a bit string of 2³¹ or more converted to a
  number (the routine's `SS$_INTOVF`).
- **ERROR** for a character that isn't part of a number or isn't `0` or
  `1`, and for a negative value given an unsigned picture: no VMS value
  is PL/I's yet (`PLI$_CNVERR` and `PLI$_ERROR` come with Phase 127's
  PLIMSG probe). The routines signal LIBRTL's `OTS$_INPCONERR` (input
  conversion error) and `OTS$_OUTCONERR` (output conversion error), both
  severe, so a program stops with a message and traceback; Phase 127
  makes them ERROR with `PLI$_CNVERR` (A.15, question 7).

## A.13 New messages

| Ident | Severity | When |
|---|---|---|
| ASSIGNCVT | W | an assignment converts between arithmetic, character, and bit (UG's; A.5) |
| INITCVT | W | an INITIAL value does the same (UG's) |
| NOTARITH | W | a character or bit operand where an arithmetic value is required, converted (UG's) |
| NOTBIT | W | a nonbit value tested by IF, WHILE, or UNTIL, or an operand of `& \| ^`, converted to bit (govax's; A.4) |
| BADCOMPARE | E | a comparison of an arithmetic value with a string (UG's; A.4) |
| BADCONCAT | E | `\|\|` of operands that aren't both character or both bit (govax's; 12.2.2) |
| BADPICTURE | E | a picture against a rule of 8.2.4.4, naming the rule (govax's) |
| DUPSIGN | E | a picture with more than one sign character (UG's) |
| BADCONARG | E | a conversion built-in given a noncomputational argument (UG's) |
| BADUNSPREF | E | UNSPEC of a constant, an expression, or a structure (UG's) |
| STRINGBIF | E | STRING of a reference not suitable for overlay defining (UG's) |
| CONSTCONV | W | a constant that can't be converted ('ABC' to FIXED), compiled to fail when it runs, as Phase 123's constant conditions (govax's) |
| STRLONG | E | a string whose length, known when compiling, passes 32767 (govax's) |

SUBRANGE (a constant SUBSTR position or length outside a fixed-length
string), BUILTINARGS, BUILTINTYPE, and NOTINT (a string where an integer
is required) are as they are.

## A.14 Where the manuals disagree, or say less than it seems

- **A negative value into a picture without a sign**: A.4 ERROR,
  8.2.4.2 FIXEDOVERFLOW. A.4 is the conversion rules' own appendix, and
  more specific: ERROR (A.15, question 2).
- **SEARCH**'s first sentence says it "returns the second string position
  of the first appearance", but its parameter text ("the position in
  string-1 of the first character in string-1 that was found in
  string-2") and all three examples (`SEARCH(ST2,STR)` is 4 for STR =
  `'FIND'`) are of the first string. The preprocessor already reads it
  so.
- **BYTE** is modulo 128 though COLLATE() is 256 characters and HIGH's is
  255: BYTE(200) is `H`, as written (the preprocessor's choice too).
- **The bit length of a converted number**: 8.4.4's example implies
  ⌈3.32p⌉ bits, A.2.1 says only "a maximum precision of 31", and the
  arithmetic conversion's 1+⌈3.32p⌉ would give five (A.5).
- **Comparisons**: 12.2.2 requires operands of one type, 12.4.3 converts
  between any computational types in assignment, IBM compares anything
  computational; the UG's BADCOMPARE decides it (A.4).
- **Pseudovariables**: 12.5's first sentence names PAGENO, STRING, SUBSTR,
  and UNSPEC; its body adds INT and POSINT.
- **TRIM**: the syntax line reads `TRIM(input-string,[beginning-chars,
  end-chars])`, the text "either one or three arguments"; two is
  BUILTINARGS.
- **A drifting string "can contain ... one of the insertion characters"**:
  read as "any of them", since `'$$,$$$,$$9'` is a picture's
  commonest use, *unconfirmed*.
- **Character comparison and logical operators on unequal lengths**:
  neither VAX manual gives the padding; IBM's (blanks, zeros, on the
  right) is the only rule, and Phase 120's comparison already used it.

## A.15 Questions for the review

1. **Pictures** (A.6): validated by 8.2.4.4's rules (BADPICTURE, DUPSIGN)
   in a Go package of their own that is also the model the run time is
   held to; edited by one `EDITPC` with fix-ups for Y and T, I, R;
   extracted and VALID by GOVAX$PLIRTL, VALID being "extracts, and edits
   back the same"?
2. **A negative value into an unsigned picture is ERROR** (A.4), not
   FIXEDOVERFLOW (8.2.4.2)?
3. **Operators by 12.2.2** (A.4): comparing an arithmetic value with a
   string is BADCOMPARE; character with bit compares characters; a
   picture is arithmetic against numbers and characters against strings;
   `||` needs two character (a picture counting) or two bit operands
   (BADCONCAT); a test or a logical operand that isn't BIT is converted
   with NOTBIT?
4. **Implicit-conversion warnings** (A.5): ASSIGNCVT, INITCVT, NOTARITH
   when a value crosses between arithmetic, character, and bit; none
   between arithmetic types or between a picture and a number?
5. **IBM's bit lengths for numbers** (A.5): p−q, ⌈3.32(p−q)⌉, p,
   ⌈3.32p⌉, from 0 to 31, as 8.4.4's example needs?
6. **A FIXED BINARY value past its converted precision** (A.5): FIXEDOVERFLOW
   when converted to CHARACTER, PUT LIST still widening its item (Phase
   123's choice), the one place the two differ?
7. **ERROR, until Phase 127, signals `OTS$_INPCONERR` and
   `OTS$_OUTCONERR`** (A.12)?
8. **Scope**: STRING of arrays and structures, built-in and
   pseudovariable, moves here from Phase 126 (its examples are this
   chapter's, and structures already compile); UNSPEC of the
   computational types is here, Phase 126 keeping UNSPEC of pointers,
   areas, and the rest; PUT LIST of BIT, VARYING, and PICTURE is here; run-time
   extents of AUTOMATIC strings go to Phase 125 with `*` extents?
9. **One Go definition of the string built-ins** (A.9), a leaf package
   the preprocessor and sema's folding share, and the reference the
   RTL's tests use?
10. **The subtasks**, revised by this survey:
    1. the survey (this);
    2. **CHARACTER and VARYING**: VARYING's storage and INITIAL;
       assignment, comparison, `||`, SUBSTR (built-in and pseudovariable),
       LENGTH; frame and stack temporaries (A.8); PUT LIST of VARYING;
       the `strfn` package and folding;
    3. **BIT strings** (done 2026-11-30): constants, storage aligned and unaligned (the
       structures' bit members compiled), assignment, `^ & |` and `||` of
       any length, comparison, SUBSTR of bits, BIT(n) tests and stored
       BIT(1) values, NOTBIT, PUT LIST of bits, the long-string routines;
    4. **arithmetic and character conversions**: `PLIG$CVT_TEXT` cut
       from PUT LIST, `PLIG$CVT_FROM_TEXT`, `arith.go`'s string rows,
       ASSIGNCVT, INITCVT, NOTARITH, BADCOMPARE, CHARACTER(), the
       interim ERROR;
    5. **conversions involving bits**: numbers to and from bits (IBM's
       lengths, the reversal), characters to and from bits, BIT();
    6. **PICTURE**: the `picture` package (rules, p and q, patterns,
       the Go model), storage and INITIAL, assignment both ways, a picture
       in expressions and comparisons, VALID, ROUND of a picture, PUT LIST
       of a picture;
    7. **the string built-ins**: BOOL, COLLATE, COPY, HIGH, INDEX, LOW,
       SEARCH, TRANSLATE, TRIM, VERIFY;
    8. **the conversion built-ins and pseudovariables**: BYTE, RANK,
       UNSPEC and STRING (built-ins and pseudovariables), BINARY,
       DECIMAL, FIXED, and FLOAT of strings;
    9. **end to end**: text processing, bit maps, report formatting with
       pictures (the manual's examples among them), both paging modes;
    10. **close-out**: PLI-INTERNALS.md's section on strings and pictures,
        PLI-MANUAL.md's chapter and section 17's choices, HELP PLI's topic.

    Agreed?

## The review (2026-11-30)

The author accepted the survey's recommendation on each of A.15's ten
questions:

1. **Pictures** checked by 8.2.4.4's rules in a Go `picture` package that
   is also the run time's model; one `EDITPC` with fix-ups for Y and T, I,
   R; extraction and VALID by GOVAX$PLIRTL, VALID being "extracts, and
   edits back the same".
2. **A negative value into an unsigned picture is ERROR** (A.4).
3. **Operators by 12.2.2**: BADCOMPARE for a number with a string;
   character with bit compares characters; a picture arithmetic against
   numbers, characters against strings; BADCONCAT; NOTBIT for a nonbit
   test or logical operand, converted.
4. **ASSIGNCVT, INITCVT, NOTARITH** only across arithmetic, character,
   and bit.
5. **IBM's bit lengths** for numbers.
6. **FIXEDOVERFLOW** converting to CHARACTER a FIXED BINARY value past its
   converted precision; PUT LIST keeps widening.
7. **Interim ERROR**: `OTS$_INPCONERR` and `OTS$_OUTCONERR` until Phase
   127.
8. **Scope**: STRING of aggregates (built-in and pseudovariable) moves
   here from Phase 126; UNSPEC of the computational types here; PUT LIST
   of BIT, VARYING, and PICTURE here; run-time extents of AUTOMATIC
   strings to Phase 125 with `*` extents.
9. **One Go definition of the string built-ins** (`strfn`), shared by the
   preprocessor and sema's folding.
10. **The subtasks** as revised (the list above).

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-11-30:** Subtask 1, the survey, written as Part A for the
  author's review. Read the 1983 manual's 8.2.4 (Tables 8-4 and 8-5 and
  the PRICE example from the PDF; Table 8-5's ±0 are `{` and `}`), 8.3,
  8.4, 12.1–12.5, the DO WHILE's and IF's tests, 17.1.2.4's PUT LIST,
  chapter 19's string, conversion, and VALID entries, and Appendix A's
  A.1.2–A.4; the UG's `/CHECK` and its messages (ASSIGNCVT, INITCVT,
  NOTARITH, BADCOMPARE, BADCONARG, BADUNSPREF, STRINGBIF, DUPSIGN,
  SUBRANGE); IBM's padding rules for comparisons and logical operators
  and its bit lengths for numbers. Found that 8.4.4's example needs a
  bit length of ⌈3.32p⌉, not the arithmetic conversion's 1+⌈3.32p⌉; that
  A.4 and 8.2.4.2 disagree on a negative value into an unsigned picture;
  that SEARCH's first sentence contradicts its examples; that 12.2.2 and
  the UG's BADCOMPARE forbid comparing numbers with strings; and that only
  Y and T, I, R of a picture lie outside EDITPC, every other character
  mapping to an operator (the manual's examples worked through the
  pattern). Checked what the front end and Phase 120 and 123 already have
  (A.1), the CPU's string, bit-field, and decimal string instructions,
  and the descriptor classes and types for VARYING and unaligned bit
  strings in `vmsdef`.
- **2026-11-30:** The survey's review: the author accepted every
  recommendation (above); the subtask list revised; Phase 126's STRING of
  aggregates and Phase 125's run-time extents marked.
- **2026-11-30:** Subtask 2, CHARACTER and VARYING. `internal/pli/strfn`
  is the string built-ins' one Go definition (SUBSTR's limits, INDEX,
  SEARCH, VERIFY, TRANSLATE, TRIM, COPY, COLLATE, padding and comparison),
  `prep/builtins.go` now calling it and sema folding with it; held to
  19.2's and 12.5's examples by `TestManualExamples`. sema: `Type.Varying`
  (`VaryingChar`; SIZE's two more bytes, a word's alignment), VARYING in
  declarations; `strings.go` types `||` (`Concat`: CHARACTER(l1+l2),
  VARYING if either is, BADCONCAT otherwise, STRLONG past 32767 for a
  fixed result), SUBSTR as a function and a pseudovariable (`Substr`,
  CHARACTER(j) for a constant j, else VARYING of the string's maximum;
  SUBSTRRANGE and SUBSTRLENGTH for constants outside the string;
  NOTVARIABLE for a target that isn't a variable), and LENGTH (a constant
  for a fixed string, `StringLength` for VARYING); a character value
  given a character target is `convertText` (a constant padded, or cut to
  a VARYING maximum). The IR's `Text` has `Len`, a length read when the
  program runs from a place without an index (a VARYING word, or a
  temporary longword), `SameLength` deciding MOVC3 and CMPC3; `TextCmp`
  has `Before`; `lowerstring.go` lowers VARYING variables, `||` into a
  temporary (the second operand at an index of the first's length),
  SUBSTR as an offset or index into its string (no move), LENGTH, and
  stores to VARYING targets (min(length, maximum) characters, then the
  word); PUT LIST writes a VARYING item's current characters, a whole
  array's or structure's too; STATIC INITIAL writes the length word. The
  code generator takes a length operand from memory. Every temporary's
  longest is known when compiling, so all are frame slots: the stack
  temporaries of A.8 wait for a string whose longest isn't (COPY with a
  computed count, subtask 7). New messages BADCONCAT, STRLONG,
  SUBSTRRANGE, SUBSTRLENGTH. Corpus: `varying.pli` (both paging modes);
  goldens `sema/testdata/strings`, `ir/testdata/strings`,
  `codegen/testdata/strings`. Choices, unconfirmed: a VARYING target
  given a fixed string keeps its blanks (A.3's "without trailing spaces"
  read as "not padded", IBM's rule too); a `||` longer than 32767 is cut
  there; LENGTH is FIXED BINARY(31).
- **2026-11-30:** Subtask 3, BIT strings. sema: BIT(n) [ALIGNED]
  declarations, an unaligned bit string's array packed at a bit stride
  (`Array.Bits`, its strides and origin in bits), a structure's unaligned
  members at their bits (no longer left broken), and a structure of
  nothing but unaligned bits, or an array of them, packed too; bit
  constants (`Const.Text` of 0s and 1s, `'EF8'B4` and replication
  factors), `^` of any length (`Unary`, its operand's type), `&` and `|`
  (`Logical` now has a type, BIT(max(l1,l2)), the shorter padded with
  zeros; `strfn.CombineBits` and `ComplementBits` fold), `||` of bits,
  comparisons of bits padded with zeros (folded as characters with `'0'`
  padding), SUBSTR and LENGTH of bits, a bit value stored and in PUT
  LIST, tests of a bit string of any length; NOTBIT for a value that
  isn't one, the conversion itself NOTIMPL until subtask 5. The
  messages STRINGLONG, STRLONG, SUBSTRRANGE, and SUBSTRLENGTH name their
  unit, characters or bits. The IR: a place's `Mem.Bit`, a bit offset
  from its byte (a member's, a packed element's subscripts times strides
  in bits, so no index); `Field` (EXTZV), `Insert` (INSV), `BitOrder`,
  and the operations `BitAnd`, `BitOr`, `BitXor` on strings of 32 bits
  or fewer held in longwords; longer ones by class UBS descriptors
  (`ClassUBS`, `DtypeVU`, `Descriptor.Pos`) to GOVAX$PLIRTL's new
  `plirtl_bits.mar`: `PLIG$BIT_MOVE` (copying from the end back when the
  target starts after the source), `PLIG$BIT_OP` (a truth table in BOOL's
  form, which subtask 7's BOOL will share), `PLIG$BIT_CMP`, and
  `PLIG$BIT_ANY`, each 32 bits at a time; a `Call` may store its value
  (`Result`). A comparison, and `&`, `|`, `^` of BIT(1) values, stay
  branches; stored, they are made 1 or 0 by a `When`. A whole aggregate of
  unaligned bits inside a structure is copied bit by bit; the aggregate
  walk (PUT LIST, a scalar given to a structure) and the INITIAL paths
  carry bit places; STATIC INITIAL merges bit strings' bits into the bytes
  they share. PUT LIST writes `'0101'B`, the text made on the stack
  (`BIT_ITEM`), which keeps the image at 8K. GSMATCH 1,4. Corpus:
  `bits.pli` (both paging modes); goldens `sema/testdata/bits`,
  `ir/testdata/bits`, `codegen/testdata/bits`. Choices, unconfirmed: an
  array of structures of nothing but unaligned bit strings is packed at
  its structure's bits (8.4.3 names arrays and structures, IBM makes such
  a structure unaligned); a bit-string comparison with a character string,
  and a test or logical operand that isn't a bit string, wait for subtask
  5's conversions.
- **2026-11-30:** Subtask 4, arithmetic and character conversions.
  sema's `convert.go`: `TextLength` (A.5's lengths: p+3; a FIXED
  BINARY(p,q)'s 1+⌈p/3.32⌉+3, or 1+⌈(p−q)/3.32⌉+3 for a negative q; a
  FLOAT's decimal precision and 6, 7, or 8 by format), `TextForm` (a
  constant's characters, the same as PUT LIST's), `ParseNumber` (A.1.4's
  syntax, exact digits and scale), `toText` and `fromText` (a constant
  folded, any other value a `Convert` to CHARACTER(TextLength) or to the
  arithmetic target), `arithOperand` (a character operand of `+ - * / **`,
  prefix `+ -`, or an arithmetic built-in made FIXED DECIMAL(31,0), with
  NOTARITH), and CHARACTER(x[,n]) (a constant n; a computed one NOTIMPL
  until the stack temporaries of subtask 7). `convertTo` takes the
  warning to give: ASSIGNCVT for assignments (once for a structure given
  a scalar) and a DO's start, INITCVT for INITIAL. A comparison of a
  number with a string is BADCOMPARE; a character constant that isn't a
  number CONSTCONV, compiled to fail when it runs; a noncomputational
  argument of CHARACTER BADCONARG. The conversion built-ins BINARY,
  DECIMAL, FIXED, and FLOAT of a string stay NOTIMPL until subtask 8,
  whose rules differ. The IR: `textOf` of a Convert (`convertText`: a
  temporary of the target's length, `PLIG$CVT_TEXT` given the value's
  PUT LIST descriptor, or a character value moved, for CHARACTER(s,n));
  `convertPacked`, `convertFloat`, and `convertLong` of a string by
  `PLIG$CVT_FROM_TEXT` (a FIXED BINARY(p,q) target through FIXED
  DECIMAL(31, max(q,0)), whose truncation is the binary one's too, since
  every multiple of 2⁻ᵠ has q decimal places); `held` keeps its type, and
  `storeHeld` converts across for several targets (`storeCrossing`).
  GOVAX$PLIRTL: PUT LIST's number editing moved to `plirtl_convert.mar`
  as `PLIG$$EDIT_NUMBER` (global, not in the vector), which PUT_ITEM and
  the new `PLIG$CVT_TEXT` (a class S or VS target; an ASHP into the
  converted precision, DV enabled, makes a too-wide FIXED BINARY value
  FIXEDOVERFLOW, the review's question 6) both call;
  `PLIG$CVT_FROM_TEXT` (the same syntax as `ParseNumber`; to packed,
  CVTSP of the first min(n,k) significant digits and an ASHP by the rest,
  a k past 31 forced to overflow; to FLOAT, the checked text to
  OTS$CVT_T_x; OTS$_INPCONERR by LIB$STOP for anything else, the interim
  ERROR). GSMATCH 1,5. Found while testing: CVTSP clears R0 to R3, so the
  shift count lives in R8. The corpus harness takes `name.msg`, the
  warnings PLI must give a program that converts implicitly. Corpus:
  `strcvt.pli` (both paging modes), `cnverr.pli`, `chrovf.pli`; goldens
  `sema/testdata/strcvt`, `ir/testdata/strcvt`, `codegen/testdata/strcvt`;
  `TestTextForm`, `TestParseNumber`. Choices, unconfirmed: a string too
  large for a FLOAT target is OTS$CVT_T_x's OTS$_INPCONERR, not OVERFLOW,
  until Phase 127; a VARYING target of a converted number gets the
  intermediate string, leading blanks and all, cut to its maximum (A.3's
  rule for any character value).
- **2026-11-30:** Subtask 5, conversions involving bits. sema:
  `BitLength` (IBM's lengths, 0 to 31), `toBits` (a number's constant
  folded to its integral part's digits, CONSTRANGE at 2³¹; any other a
  Convert of a FIXED BINARY(31) integer, `integral`, to BIT(BitLength); a
  character constant of 0s and 1s folded, another CONSTCONV), `fromBits`
  (a Convert to FIXED BINARY(31), then the arithmetic conversion; a
  constant folded), `bitsToText`, BIT(x[,l]) and CHARACTER of bits (the
  length argument shared, `resultLength`); `convertTo` crosses every way
  between arithmetic, character, and bit; `bitOperand` converts a test's
  or a logical operand that isn't a bit string (NOTBIT, no longer
  NOTIMPL); `arithOperand` a bit string (NOTARITH, FIXED BINARY(31));
  a comparison of a character string with a bit string compares
  characters. CONSTCONV's text is now general. The IR: `convertBits` (a
  Convert to BIT as a temporary place, which `bitsOf` and `bitValue`
  take), bits to a longword (`bitsToLong`), to text (`convertText`), and
  `storeCrossing`'s bit cases. GOVAX$PLIRTL's `PLIG$CVT_BITS_TO_L`
  (doubling with IV enabled, so 2³¹ traps), `PLIG$CVT_L_TO_BITS` (the
  absolute value's low bits, most significant first; MNEGL of -2³¹ traps
  too), `PLIG$CVT_BITS_TEXT`, and `PLIG$CVT_TEXT_BITS` (every character
  checked, those cut too), in `plirtl_convert.mar`, every length done a
  bit at a time (no fast path for a longword yet). GSMATCH 1,6. Corpus:
  `bitcvt.pli` (both paging modes; it passed its first run), `bitovf.pli`,
  `biterr.pli`; goldens `sema/testdata/bitcvt`, `ir/testdata/bitcvt`,
  `codegen/testdata/bitcvt`. Choices, unconfirmed: no warning for the
  conversion a comparison of a character string with a bit string makes
  (12.4.3 names assignment); BIT(x) of a number whose integral part needs
  more bits than its BitLength (FIXED BINARY(3) holding 100, which its
  byte allows) keeps the low bits.
- **2026-11-30:** Subtask 6, PICTURE. The leaf package
  `internal/pli/picture`: `Parse` (iteration factors, CR and DB, the
  drifting string, and 8.2.4.4's rules as BADPICTURE naming the rule or
  DUPSIGN), p and q, the length, `Signed`, a role per character (none, a
  digit, Y, T, I, R), and the EDITPC pattern (LOAD_FILL for `*`; a single
  `$ + - S` loaded and stored; a drifting string's sign loaded, FLOAT for
  its digit positions, INSERT inside, END_FLOAT at its end or at a V in
  it; SET_SIGNIF at the first 9 Y T I R or at V with digits after it; CR
  and DB as two LOAD_MINUS and STORE_SIGN; BLANK_ZERO over the field when
  no digit position is always shown); `Edit` runs the pattern as EDITPC
  does, then the Y and T I R fix-ups; `Extract` reads each digit
  position's digit and accepts the value, + then − for a signed picture,
  only if it edits back to the same characters, which is VALID. Held to
  A.6.2's examples (the survey's p,q for `'$$9V.99'` was 3,2, but 98.00
  needs 4,2: corrected there) and Table 8-4's rules worked by hand. sema:
  `Kind Picture` (`Type.Picture` the expanded picture; `PictureOf`,
  `PictureValue`, `Pic`), PICTURE in the subset, its layout's length by
  the package; a picture is its value (`picValue`) as an arithmetic
  operand, a built-in's argument, against a number, in a test (NOTBIT),
  or given a number or bit target, and its characters (`picText`)
  against a character string, in `||`, CHARACTER(), SUBSTR, and given a
  character target (ASSIGNCVT: a picture counts as arithmetic); any value
  given a picture is made FIXED DECIMAL(p,q) and edited (`toPicture`, a
  constant folded by `Edit`, a negative one given an unsigned picture
  CONSTCONV); VALID(x) of a picture reference (`FnValid`; IsMath bounded
  now). The IR: `PictureDatum`, each picture's block once per routine;
  `storePicture` edits straight into the target, a value first shifted to
  FIXED DECIMAL(p,q) (`pictureDec`); a picture's value by PLIG$PIC_VALUE,
  its characters its place; VALID a bit value; `storeHeldPicture` for
  several targets. GOVAX$PLIRTL's new `plirtl_picture.mar`:
  `PLIG$PIC_EDIT`, `PLIG$PIC_VALUE`, `PLIG$PIC_VALID` over EDIT (EDITPC,
  then the fix-ups) and EXTRACT; GSMATCH 1,7. One departure from A.6.3,
  for one routine that PUT LIST and Phase 128's P format can share: the
  EDITPC runs in GOVAX$PLIRTL, not in line (the pattern is still made
  when compiling). Found while testing: EDIT read EDITPC's N after a
  CLRL, which sets the condition codes itself; and a FIXED DECIMAL source
  of another precision must be shifted to p digits before EDITPC. Corpus:
  `pictures.pli` (both paging modes), `picerr.pli`; goldens
  `sema/testdata/pictures`, `ir/testdata/pictures`,
  `codegen/testdata/pictures`; `picture`'s `TestManualExamples`,
  `TestRules`, `TestValid`. Left for subtask 8: characters a picture
  couldn't have made reaching a picture variable (STRING and UNSPEC as
  pseudovariables are the only way), so ERROR from PLIG$PIC_VALUE and a
  VALID of '0'B are tested in the package and not yet end to end.
  Choices, unconfirmed: BLANK_ZERO's rule (A.6.3 said it for Z or `*` right
  of V; IBM blanks a zero in any picture with no digit always shown); a
  picture's length at most 255; Z may follow Y (Table 8-4 names 9 T I R).
- **2026-11-30:** Subtask 7, the string built-ins. sema's `stringfns.go`:
  COLLATE, HIGH, LOW, COPY, INDEX, SEARCH, VERIFY, TRANSLATE, TRIM (one
  argument or three; two is BUILTINARGS), and BOOL, each folded by
  `strfn` (`strfn.Bool` new) when its arguments are constants and
  otherwise a BuiltinCall (new Fn values); SEARCH, VERIFY, TRANSLATE, and
  TRIM take character strings, a bit string made its 0s and 1s, and
  INDEX of mixed kinds compares characters. The stack temporaries of A.8:
  `Mem.Deferred` (a place reached through a slot holding its address,
  `@slot(FP)`, its offset an index), and the IR's `SaveSP`, `StackAlloc`,
  and `RestoreSP`; `withStack` gives an assignment's or PUT's stack room
  back at its end, so a loop doesn't grow the stack, and sema allows a
  string of a computed length (`needStack`) only there for now: COPY of a
  computed count, HIGH and LOW of a computed length, CHARACTER(x, n) and
  BIT(x, n) of a computed n (`FnCharacter`, `FnBit`), and `||` or another
  result whose longest passes 4096 bytes (`room`). The IR's
  `lowerstringfns.go` calls GOVAX$PLIRTL's new `plirtl_string.mar`:
  `PLIG$INDEX` (MATCHC; bits a place at a time), `PLIG$SEARCH` and
  `PLIG$VERIFY` (a 256-byte table of c's characters, then SCANC or
  SPANC), `PLIG$COPY` (MOVC3 or PLIG$BIT_MOVE per copy), `PLIG$TRANSLATE`
  (a table built from d back to front, then MOVTC), `PLIG$TRIM` (SKPC or
  SPANC from the left, a table from the right; the result is the part of
  s, no move); BOOL is PLIG$BIT_OP with z's bits as its table; HIGH and
  LOW are COPY of one character. GSMATCH 1,8. Unlike A.9's table, every
  table is built when the program runs, even for a constant c: one
  routine each, which subtask 9's end-to-end programs can time. The sema
  dump writes a constant with characters a terminal can't show as Go
  quotes them. Corpus: `strfns.pli` (both paging modes); goldens
  `sema/testdata/strfns`, `ir/testdata/strfns`, `codegen/testdata/strfns`.
  Choices, unconfirmed: a negative count or length is 0; a computed
  length past 32767 is 32767; a result over 4096 bytes goes on the stack
  where it can.
- **2026-11-30:** Subtask 8, the conversion built-ins and
  pseudovariables. sema's `overlay.go`: BYTE (folded, else `FnByte`, x
  AND 127 into a byte), RANK (a string of one character, else
  BUILTINTYPE; `FnRank`, EXTZV of its byte), UNSPEC (`Unspec`, BIT(n) of a
  scalar's or element's storage, a bit string's own bits; BADUNSPREF for a
  constant, an expression, a structure, or a VALUE variable), and STRING
  (`StringOf`: every scalar a fixed character string or picture, or every
  one an unaligned bit string, and connected, else STRINGBIF; the length
  the bytes of packed characters, or the bits summed, a structure of bit
  strings with arrays in it NOTIMPL). Both are targets (12.5), checked by
  `overlayTarget`; their arguments are analyzed as aggregates. The IR sees
  each as its argument's place: STRING's text or bits, UNSPEC's bits, and
  a store into either a move padded or cut. BINARY, DECIMAL, FIXED, and
  FLOAT of a string: the result type found as if the string were FIXED
  DECIMAL(31,0) (characters) or FIXED BINARY(31,0) (bits), 12.4.2, and the
  string converted straight to it (`fromText`, `fromBits`) without a
  warning, so DECIMAL('12.75', 5, 2) is 12.75, not 12.00 through
  DECIMAL(31,0). STRING as a pseudovariable is how a picture can hold
  characters it couldn't have made, so `picbad.pli` now tests
  PLIG$PIC_VALUE's ERROR and `convfns.pli` a VALID of '0'B (left over from
  subtask 6). Corpus: `convfns.pli` (both paging modes), `picbad.pli`;
  goldens `sema/testdata/convfns`, `ir/testdata/convfns`,
  `codegen/testdata/convfns`. Choices, unconfirmed: BYTE of a negative
  value is its code mod 128 made 0 to 127; UNSPEC of a VARYING string
  counts its length word; STRING of a character structure includes its
  pictures' characters (IBM counts pictures as character data).
- **2026-11-30:** Subtask 9, end to end. Three corpus programs, each in
  both paging modes, whose expected output was worked by an independent
  Python model of the program (the text and the sieve) or by hand (the
  pictures), and which all passed their first run: `textproc.pli` (words
  by VERIFY, INDEX, and SUBSTR of a VARYING string in a loop, a sentence
  reversed word by word, TRANSLATE, a letter counted, a palindrome built
  and reversed, a line centered by COPY of a computed count),
  `bitsets.pli` (the primes to 1000 in a BIT(1000) sieve read and written
  by SUBSTR at computed places, 168 of them; sets of 1 to 30 as BIT(30)
  strings with `& | ^` and BOOL), and `report.pli` (an invoice as a
  structure of strings and pictures written whole by STRING, ZZZ9, a
  drifting `$` with a comma, CR, a date picture, a total with two commas,
  and typed amounts checked with VALID through a picture STRING fills).
  The manual's own picture examples are `pictures.pli`'s. The sieve's
  program is BITSETS: a program named BITMAP collides with the volume's
  [000000]BITMAP.SYS when the harness deletes its files.
- **2026-11-30:** Subtask 10, the close-out. PLI-INTERNALS.md's section 8
  (strings as places and lengths, bit strings as fields, conversions as
  nodes, pictures by EDITPC and a model of it, the built-ins, testing,
  what is left); PLI-MANUAL.md's section 6.10 finished (its phase markers gone)
  and its chapter 17's choices; HELP PLI's new Strings topic, and the
  GOVAX$PLIRTL topic's routines; PLAN.md's summary.

## Where things stand

The phase is done. Left for later, each where it belongs:

- **ERROR** is `OTS$_INPCONERR` (input) or `OTS$_OUTCONERR` (output)
  until Phase 127 gives PL/I's conditions ON-units and its own `PLI$_`
  values (A.12); a string too large for a FLOAT target is INPCONERR, not
  OVERFLOW, until then. *(Resolved in Phase 127: PLI$_ERROR with
  PLI$_CNVERR, or PLI$_CVTPICERR for a picture's edit; a string too
  large for a FLOAT target is CNVERR too.)*
- **A string of a computed length** (COPY of a computed count, HIGH and
  LOW, CHARACTER and BIT of a computed length) is made on the stack only
  in assignments and PUT statements; a test that needs one is NOTIMPL
  until the room can be given back on each of a branch's edges.
  *(Resolved in Phase 135, subtask 7, for arguments and the tests of IF,
  WHEN, and DO's WHILE and UNTIL; a declaration's extents and a DO's
  limits stay NOTIMPL.)*
- **Run-time extents of AUTOMATIC strings** (A.8) go with Phase 125's `*`
  extents.
- **STRING of a structure of bit strings with arrays in it** is NOTIMPL.
  *(Resolved in Phase 135, subtask 7.)*
- **Tables made when compiling** for SEARCH, VERIFY, and TRANSLATE of
  constant strings (A.9's plan) are left to the optimizer (Phase 131):
  every table is built when the program runs.
- **Stream I/O** (Phase 128) will use PLIG$CVT_TEXT and
  PLIG$CVT_FROM_TEXT for GET and PUT EDIT, and the picture blocks for the
  P format item. *(Resolved in Phase 128: GET's fields are converted by the
  compiled code as a string is assigned, PLIG$CVT_FROM_TEXT among its
  routines; the P item edits and extracts through the picture blocks.)*
