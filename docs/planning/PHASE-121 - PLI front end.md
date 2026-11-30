# Phase 121 — PL/I's whole front end: every statement, every declaration

**Status:** planned (2026-11-29). Needs Phase 120. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 5–7, 9, 19).

## Goal

Parse the whole of VAX-11 PL/I, and give every declaration its complete
attribute set, its scope, and its storage, so later phases add only code
generation and run-time support:

- **every statement** of the 1983 manual's Table 7-2 parses to the AST,
  with every option (GET and PUT's lists and format lists, OPEN's
  attributes, READ and WRITE's options, ON's units, SELECT's arms, DO's
  specifications). A statement that parses but has no code yet is NOTIMPL
  where sema reaches it;
- **blocks and scope**: PROCEDURE and BEGIN blocks nested to any depth;
  each name resolved to its declaration in the innermost containing
  block; INTERNAL and EXTERNAL; contextual declarations (labels, entries,
  files, a BASED variable's pointer) and implicit declarations with
  Subset G's warning;
- **declarations**: every attribute of Table 7-3 recognized, in any
  order, with abbreviations; factored declarations (`DECLARE (A, B)
  FIXED, (C, D) CHARACTER(10);`); Table 8-1's defaults; conflicts
  diagnosed; arrays with constant, expression, and `*` bounds and lower
  bounds; structures with level numbers, member attributes, LIKE, and
  UNION; INITIAL with repetition factors and `*`; `%REPLACE`;
- **storage layout** of every class: each block's frame, STATIC INTERNAL
  in `$DATA`, STATIC EXTERNAL psects, structure members' offsets and
  alignment by VAX-11 PL/I's rules (unaligned BIT strings, ALIGNED,
  VARYING's length word), with the storage map comment; INITIAL values
  of STATIC data written into the `.MAR` file.

## Non-goals

- Code for anything beyond Phase 120's subset (later phases).
- The preprocessor beyond `%INCLUDE` and `%REPLACE` (Phase 122).
- BASED, CONTROLLED, and DEFINED storage's run-time behavior (Phase 126);
  their declarations are read and checked here.

## What exists

- Phase 120's passes for the subset, the corpus and its runner.

## What must be created

- The parser's remaining statements and attribute lists; sema's block
  tree, scope rules, attribute completion, structure and array layout,
  INITIAL, and the storage map; `%REPLACE` in the source pass.
- Golden dumps for each statement form in the 1983 manual's examples.

## What must be carried forward

- Every attribute set is complete after sema: later phases never apply a
  default themselves.
- Layout rules the manual doesn't settle (a structure's alignment with
  mixed members, an unaligned bit string's start) are recorded as
  unconfirmed, with the IBM manual's rule cited where it settled one.
- The psect names adopted from the User's Guide's 18.1.2.

## Design notes

- **Attribute sets** are a struct of fields, not a list of words: sema
  merges a declaration's words into it, rejects conflicts (FIXED with
  FLOAT, two storage classes), and applies the defaults in one function
  whose comment is Table 8-1.
- **Factored declarations** are expanded by the parser into one
  declaration per name, each keeping the source positions of its words.
- **Structures**: level numbers form a tree; LIKE copies a structure's
  members (not its dimension or storage class); UNION overlays members;
  a member's offset follows the rules of the 1983 manual's 10.2, with
  REFER's run-time sizes (Phase 126) marked here.
- **Scope**: each block's table holds its declarations; lookup walks
  outward; EXTERNAL names are also entered in a compilation-wide table
  so two declarations of one EXTERNAL name must agree.

## Open questions

- VAX-11 PL/I's own psect names and attributes (User's Guide 18.1.2,
  whose OCR is poor: the PDF may need reading).
- The alignment of members in an unaligned structure.

## Subtasks (provisional)

1. **Survey**: a table of every statement and attribute with its phase;
   the declaration and scope rules (chapters 7, 9, 10, 11); storage and
   psects (User's Guide 18).
2. **The parser's remaining statements**, with golden dumps.
3. **Attribute lists and factored declarations**, every attribute.
4. **Blocks and scope**: nested blocks, INTERNAL/EXTERNAL, contextual and
   implicit declarations, the compilation-wide external table.
5. **Attribute completion and conflicts** (Table 8-1).
6. **Arrays**: bounds of every kind, element offsets, `*` bounds for
   parameters.
7. **Structures**: levels, LIKE, UNION, member layout and alignment.
8. **INITIAL and `%REPLACE`**: values folded, STATIC data in the `.MAR`
   file, AUTOMATIC INITIAL as entry code.
9. **Storage layout of every class** and the storage map.
10. **End to end**: programs with nested declarations, structures, and
    initialized tables.
11. **Close-out**: PLI-INTERNALS.md's section on declarations and scope;
    PLI.md's declarations chapter.

## Progress log

- **2026-11-29:** Planned with Phase 119.
