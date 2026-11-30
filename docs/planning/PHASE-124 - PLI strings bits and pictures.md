# Phase 124 — PL/I strings, bits, and pictures

**Status:** planned (2026-11-29). Needs Phase 123. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 7, 8, 12).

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

## Subtasks (provisional)

1. **Survey**: chapter 8.2.4, 8.3, 8.4, 12.5, Appendix A's string rows,
   chapter 19's string and conversion functions.
2. **CHARACTER and VARYING**: assignment, comparison, concatenation,
   SUBSTR, run-time-length temporaries.
3. **BIT strings**: storage, the operators, BIT(1) as truth values.
4. **Conversions between arithmetic and character** (GOVAX$PLIRTL's routines,
   held to Appendix A's examples).
5. **Conversions involving bit strings.**
6. **PICTURE**: `EDITPC` patterns, assignment both ways, VALID.
7. **The string built-ins.**
8. **The conversion built-ins and pseudovariables.**
9. **End to end**: text processing, bit maps, report formatting with
   pictures.
10. **Close-out**: PLI-INTERNALS.md's section on strings and pictures;
    PLI.md's chapter.

## Progress log

- **2026-11-29:** Planned with Phase 119.
