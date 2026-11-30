# Phase 122 — the PL/I preprocessor

**Status:** planned (2026-11-29). Needs Phase 121. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 5, 17, 18).

## Goal

VAX-11 PL/I's compile-time facilities, as the 1983 manual's chapter 20
describes them, run as a pass between the source text and the lexer:

- preprocessor variables (`%DECLARE` with FIXED, CHARACTER, BIT) and
  `%assignment`, with the preprocessor's expressions;
- `%IF ... %THEN ... %ELSE`, `%DO ... %END`, `%GOTO` and preprocessor
  labels, the null `%;`;
- `%PROCEDURE ... %RETURN ... %END` (recursive), invoked in the program
  text;
- replacement: `%REPLACE`, `%ACTIVATE` and `%DEACTIVATE`, and rescanning
  of replaced text;
- `%INCLUDE` of text library modules: `/LIBRARY` libraries, `PLI$LIBRARY`,
  `SYS$LIBRARY:PLISYSDEF.TLB`, then govax's own modules (Decision 18; the
  modules themselves are Phase 130's);
- the diagnostics statements `%ERROR`, `%WARN`, `%INFORM`, `%FATAL`, and
  their counts;
- the listing controls (`%[NO]LIST_ALL`, `_INCLUDE`, `_SOURCE`,
  `_MACHINE`, `_DICTIONARY`, `%PAGE`, `%TITLE`, `%SBTTL`), recorded for
  Phase 132's listing;
- the preprocessor built-ins of Table 20-2, with `VARIANT()` and the
  `/VARIANT` qualifier, `LINE()`, `DATE()`, and `TIME()` of the
  compilation.

## Non-goals

- `%DICTIONARY` (the CDD): an error that says it isn't available.
- The listing itself (Phase 132): this phase records what the controls
  ask for.

## What exists

- Phase 119's `%INCLUDE` of files and Phase 121's `%REPLACE` in the
  source pass, which move into the new `internal/pli/prep`.
- `internal/lbr` reads text libraries; FORTRAN's `fortranIncludes` is the
  model for the library search.

## What must be created

- `internal/pli/prep`: a token stream in, a token stream out, each token
  with its origin (file, line, column, and the replacement or
  preprocessor procedure that made it), an interpreter for preprocessor
  statements, and the replacement scanner.
- The PLI command's `/VARIANT`; the library search in `dclcmd`.

## What must be carried forward

- Every token's origin, so messages point at the source a user wrote and
  the listing (Phase 132) can mark preprocessor lines (`P`, `*`, `E`,
  `T`) as the manual's Table 3-2 does.
- The preprocessor's own messages are `%PLIG-` messages like the
  compiler's.

## Design notes

- **Where it runs**: after the source pass has made a character stream
  with positions; the preprocessor tokenizes with the lexer's own rules
  (so `%` statements and program text agree on what a token is), runs
  the `%` statements, and hands the surviving and replaced tokens on.
- **Replacement** is by identifier token, never inside strings or
  comments; replaced text is rescanned while active (chapter 20's rules),
  with a depth limit against runaway recursion.
- **Preprocessor procedures** are interpreted from their tokens; their
  parameters are character strings, as the manual describes.

## Open questions

- The exact rescanning rules where chapter 20 is brief; the IBM manual's
  preprocessor chapter may settle them (cited where used).
- Whether a `%INCLUDE` inside a preprocessor `%IF` that isn't taken is
  read at all (it shouldn't be).

## Subtasks (provisional)

1. **Survey**: chapter 20 statement by statement, Tables 20-1 and 20-2,
   the PLI command's `/VARIANT` and `/SHOW` options for the preprocessor.
2. **`internal/pli/prep`'s framework**: tokens with origins, `%INCLUDE`
   and `%REPLACE` moved in, nothing else changed.
3. **Preprocessor variables, expressions, and assignment.**
4. **`%IF`, `%DO`, `%GOTO`, labels.**
5. **Replacement**: `%ACTIVATE`, `%DEACTIVATE`, rescanning.
6. **Preprocessor procedures** and `%RETURN`.
7. **Text library modules** for `%INCLUDE`: the search order.
8. **Diagnostics statements, listing controls, the built-ins**,
   `/VARIANT`.
9. **End to end**: conditional compilation in the corpus, a program
   built in variants.
10. **Close-out**: PLI-INTERNALS.md's section on the preprocessor;
    PLI.md's chapter.

## Progress log

- **2026-11-29:** Planned with Phase 119.
