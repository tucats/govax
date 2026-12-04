# Phase 121 — PL/I's whole front end: every statement, every declaration

**Status:** done (2026-11-30); "Where things stand", before the progress
log, is the follow-up list. Subtask 1, the survey (Part A, at the end of
this doc, before "Where things stand"), done 2026-11-30: the author
accepted every recommendation of A.10 ("The review", after it). Subtasks 2
to 11 done 2026-11-30. Needs Phase 120. Part of the PL/I program laid out
in `PHASE-119 - PLI support.md` (Decisions 5–7, 9, 19).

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

- Code for types beyond Phase 120's subset (later phases). Variables of
  the subset's types (FIXED BINARY, CHARACTER) compile in every
  constant-extent storage class this phase lays out, as array elements,
  structure members, and whole aggregates (A.9; "The review").
- Code for run-time extents (Phase 125, with `*` parameters), and STATIC
  INITIAL of FLOAT and PICTURE values (Phases 123 and 124).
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
  whose OCR is poor: the PDF may need reading). *Answered by the survey
  (A.8): the UG's Table 18-2, read from the PDF's page 18-3.*
- The alignment of members in an unaligned structure. *Answered (A.8):
  packed, unaligned BIT members at the next bit, from the UG's
  `$STSDEF` and the manual's REFER figure (unconfirmed).*
- Part A's own questions for the review are A.10.

## Subtasks (provisional)

Revised by the survey (A.10, question 9) and accepted at its review.

1. **Survey** (done 2026-11-30; accepted by the author, "The review"): a
   table of every statement and attribute with its phase; the
   declaration and scope rules (chapters 7, 9, 10, 11); storage and
   psects (User's Guide 18).
2. **The parser** (done 2026-11-30): every statement of A.2 a node of its own (`Pending`
   gone), A.3's parameter and returns descriptors, nested PROCEDURE and
   BEGIN blocks as `Block`s, format lists, label subscripts, and the forms
   left out for good read and reported; golden dumps.
3. **Attribute sets and factored declarations** (done 2026-11-30): A.5's struct, every
   attribute merged, repetitions reported.
4. **Blocks and scope** (done 2026-11-30; A.4): nested blocks, the file block and
   declarations outside procedures, INTERNAL/EXTERNAL and the
   compilation-wide external table, the 1983 manual's contextual
   declarations only, implicit declarations; qualified member names
   moved to subtask 7, which makes the structures they name.
5. **Attribute completion and conflicts** (done 2026-11-30; A.5, Table
   8-1), and EXTERNAL declarations' agreement in full (from subtask 4);
   structures' rules moved to subtask 7.
6. **Arrays** (done 2026-11-30; A.6): bounds of every kind, `*` bounds for parameters,
   strides and virtual origins, element addresses compiled; run-time
   extents marked for Phase 125.
7. **Structures** (done 2026-11-30; A.7): levels, LIKE, UNION, packed member layout,
   qualified member names (from subtask 4), structures' attribute rules
   (from subtask 5), members and whole aggregates compiled.
8. **INITIAL and `%REPLACE`** (done 2026-11-30): values folded, AUTOMATIC INITIAL of arrays
   and members as entry code; `%REPLACE` in the new `internal/pli/prep`.
9. **Storage of every class** (done 2026-11-30; A.8): psects, STATIC data
   in the `.MAR` file, names, and the storage map.
10. **End to end** (done 2026-11-30): programs with nested declarations, structures, and
    initialized tables, and `testdata/pli/modules` for EXTERNAL variables
    shared between compilations.
11. **Close-out** (done 2026-11-30): PLI-INTERNALS.md's section on declarations and scope;
    PLI-MANUAL.md's declarations chapter and its "Differences" entries (packed
    members, the psect choices).

# Part A — the survey (2026-11-30)

What the whole front end must read and decide, from the 1983 manual
(*Programming in VAX-11 PL/I*, cited by section) with the 1980 User's
Guide beside it (cited as **UG**), and IBM's manual only where both are
silent (PHASE-119's Decision 1; each such use is marked **IBM**). A.1 is
where Phase 120 left things; A.2 and A.3 are every statement and every
attribute with the phase that gives it code; A.4 to A.8 are the rules
this phase implements (scope, attribute sets, arrays, structures,
INITIAL and `%REPLACE`, storage and psects); A.9 is what the phase
compiles and what stays NOTIMPL; A.10 is the questions for the review.
Choices the manuals leave to govax are marked *unconfirmed*.

## A.1 Where Phase 120 left the front end

- **The source pass** reads `%INCLUDE`; every other `%` statement,
  `%REPLACE` among them, is NOTIMPL there.
- **The parser** already reads a DECLARE statement's whole syntax: levels,
  factored lists nested to any depth, bounds (`[lower:]upper` or `*`), and
  attributes in any order, those whose parentheses hold expressions read
  as expressions (`expressionAttributes`), INITIAL's items with iteration
  factors and `*`, PICTURE's string, LIKE's and DEFINED's references; the
  parentheses of any other attribute (ENTRY's descriptors, ENVIRONMENT's
  options, RETURNS') are kept only as text (`Attr.Raw`). Of the
  statements, assignment, IF, every DO form, PUT (its format lists as
  text), RETURN, STOP, and null are parsed; ALLOCATE to WRITE are
  `ast.Pending`, skipped to their semicolon; BEGIN and SELECT are pending
  groups with their bodies, ON and WHEN/OTHERWISE pending statements
  holding their action, and an internal procedure a pending PROCEDURE
  holding its body. Declarations outside every procedure are kept in
  `File.Outside`.
- **Sema** makes one `Block` per external procedure, its `Symbol`s
  variables and labels; it completes only the subset's attributes
  (FIXED, BINARY, CHARACTER, AUTOMATIC, INITIAL), and every other
  attribute, a structure level, a dimension, a pending statement, and a
  condition prefix is NOTIMPL naming it.

So this phase replaces the parser's text-only parts (`Raw`, `Pending`)
with nodes, and sema's NOTIMPLs for declarations with the rules below.

## A.2 Every statement (Table 7-2)

Each statement as the 1983 manual gives its form, the node subtask 2
parses it into, and the phase that compiles it. "Sema here" means this
phase checks what can be checked without code (names, classes, the
statement's place) before reporting NOTIMPL naming the phase.

| Statement | Form (section) | Node | Code in |
|---|---|---|---|
| assignment | `ref[, ref]... = expr;` (12.1) | `Assign` (exists) | 120; aggregate targets 121 (A.9), others with their types |
| null | `;` (14.9) | `Null` (exists) | 120 |
| ALLOCATE, ALLOC | `ALLOCATE ref [SET(ptr-ref)];` (9.5.3): **one** reference, no IN option (checked on the PDF's page 130) | `Allocate` | 126 |
| BEGIN | `BEGIN;` ... `END;` (14.2) | a nested `Block` (kind `Begin`) | 125 |
| CALL | `CALL entry-ref [(args)];` (13.1.4) | `Call` | 125 |
| CLOSE | `CLOSE FILE(ref) [ENVIRONMENT(opts)];` (16.1.3) | `Close` | 128 |
| DECLARE, DCL | (11.1; A.3) | `Declare` (exists, widened) | 121 |
| DELETE | `DELETE FILE(ref) [KEY(e)] [OPTIONS(...)];` (18.1.4) | `RecordIO` | 129 |
| DO | every form (14.1) | `Do` (exists) | 120; UNTIL, REPEAT, lists 125 |
| END | `END [label];` (14.3) | `End` (exists) | 120 |
| ENTRY | `name: ENTRY [(params)] [RETURNS(desc)];` (13.1.3) | `Entry` | 125 |
| FORMAT | `label: FORMAT (format-list);` (17.1.3) | `Format` | 128 |
| FREE | `FREE ref;` (9.5.4) | `Free` | 126 |
| GET | LIST, EDIT, SKIP forms (17.1.1, Figure 17-1) | `Get` | 128 |
| GOTO, GO TO | `GOTO label-ref;` (14.6) | `Goto` | 125 |
| IF | (14.4) | `If` (exists) | 120 |
| LEAVE | `LEAVE [label-ref];` (14.7) | `Leave` | 125 |
| ON | `ON condition on-unit;` (15.1) | `On` | 127 |
| OPEN | `OPEN FILE(ref) [attributes and options];` (16.1.2) | `Open` | 128 |
| PROCEDURE, PROC | (13.1.2) | a `Block` (exists), nested ones now `Block`s too | 120; nested and parameters 125 |
| PUT | EDIT, LINE, LIST, PAGE, SKIP forms (17.1.2, Figure 17-2) | `Put` (exists, format lists parsed) | 120 LIST and SKIP; the rest 128 |
| READ | `READ FILE(ref) INTO(ref)\|SET(ptr) [KEY(e)\|KEYTO(ref)] [OPTIONS(...)];` (18.1.1) | `RecordIO` | 129 |
| RETURN | `RETURN [(expr)];` (13.1.6) | `Return` (exists) | 120; a value 125 |
| REVERT | `REVERT condition;` (15.2) | `Revert` | 127 |
| REWRITE | `REWRITE FILE(ref) [FROM(ref) [KEY(e)]] [OPTIONS(...)];` (18.1.3) | `RecordIO` | 129 |
| SELECT | `SELECT;` `WHEN (e, ...) action;` ... `[OTHERWISE action;]` `END;` (14.5) | `Select` with `When` arms | 125 |
| SIGNAL | `SIGNAL condition;` (15.3) | `Signal` | 127 |
| STOP | `STOP;` (14.8) | `Stop` (exists) | 120; FINISH 127 |
| WRITE | `WRITE FILE(ref) FROM(ref) [KEYFROM(e)] [OPTIONS(...)];` (18.1.2) | `RecordIO` | 129 |
| `%REPLACE` | `%REPLACE name BY constant;` (20.2.3.19) | none: replaced before the parser (A.7) | 121 |

Notes for the parser (subtask 2):

- **Record I/O's four statements share one node**, `RecordIO`, with the
  keyword and its options in order (`FILE`, `INTO`, `SET`, `FROM`, `KEY`,
  `KEYTO`, `KEYFROM`, `OPTIONS`), as Phase 120's `Put` keeps its options;
  sema checks which options each statement takes and that none is given
  twice. OPTIONS' names are 18.1.5's (FAST_DELETE,
  FIXED_CONTROL_FROM(e), FIXED_CONTROL_TO(ref), INDEX_NUMBER(e),
  MATCH_GREATER, MATCH_GREATER_EQUAL, RECORD_ID(ref), RECORD_ID_TO(ref)),
  read as `keyword[(expr)]` and checked against a table here; their
  meaning is Phase 129's.
- **OPEN and CLOSE** take `FILE(ref)` and, for OPEN, Table 16-1's
  attributes (DIRECT, INPUT, KEYED, OUTPUT, PRINT, RECORD, SEQUENTIAL,
  STREAM, UPDATE) and the options LINESIZE(e), PAGESIZE(e), TITLE(e), and
  ENVIRONMENT(...). ENVIRONMENT's options (Table 16-4, the UG's chapter
  6) are read as `keyword[(expr[, expr])]` and checked by name against a
  table in sema; CLOSE's only BATCH, DELETE, REWIND_ON_CLOSE, SPOOL,
  TRUNCATE (16.1.3). Their meaning is Phases 128 and 129's.
- **GET and PUT**: FILE(ref), STRING(e), SKIP[(e)], PAGE, LINE(e),
  OPTIONS(...) (GET's NO_ECHO, NO_FILTER, PROMPT(e), PURGE_TYPE_AHEAD),
  and LIST(...) or EDIT(...)(format-list) [(...)(format-list)]...; data
  list items an expression or a repetitive item `(item, ... DO
  ref = spec)` with DO's specification forms (17.1.1.1). Phase 120 kept
  a repetitive item as text (`DataDo`); it becomes a node with its items
  and a `DoSpec`.
- **Format lists** (Table 17-1, 17.3.1): items A[(w)], B[1-4][(w)],
  COLUMN(n), E(w[,d]), F(w[,d[,s]]), LINE(n), P'picture', PAGE, R(label),
  SKIP[(n)], TAB[(n)], X(n), each with an optional iteration factor, and
  a factored group `(n)(item, ...)`. A node `FormatItem` (name, factor,
  arguments as expressions, picture, group). A FORMAT statement needs a
  label (17.1.3); sema reports one without.
- **ON** (15.1): a condition name of Table 15-1, ENDFILE, ENDPAGE, KEY,
  and UNDEFINEDFILE with `(file-ref)`, VAXCONDITION with `(expr)`; then
  the on-unit: one unlabeled statement other than DECLARE, DO, END,
  ENTRY, FORMAT, IF, ON, PROCEDURE, RETURN, SELECT, or an unlabeled
  BEGIN block. REVERT and SIGNAL take the same condition forms. Sema
  checks the condition's name and the on-unit's kind.
- **SELECT** has no selector in VAX-11 PL/I: `SELECT;` only (14.5). A
  WHEN's list is one or more expressions in parentheses; its action and
  OTHERWISE's any statement but END, ENTRY, DECLARE, FORMAT, PROCEDURE,
  or a group or block. The parser reads `SELECT (e);` and sema reports it
  as left out (A.10, question 2).
- **ENTRY** may stand in a procedure, and in a DO group only a simple DO;
  never in a BEGIN block, an on-unit, or a SELECT group (13.1.3). Sema
  checks the place.
- **GOTO** takes a label reference, which may be subscripted
  (`GOTO PART(I);`, 14.6.1); `GO TO` is two words. **LEAVE**'s label may
  be subscripted only by a constant (14.7).
- **Labels**: one per statement (7.2.1, as Phase 120); a label may carry
  one constant subscript, `PART(1):` (14.6.1), which makes PART a label
  array constant of the block. The parser reads the subscript; sema
  enters the array (A.4). A PROCEDURE's or FORMAT's label may not be
  subscripted.
- **Blocks**: an internal PROCEDURE and a BEGIN become nested `ast.Block`s
  where they stand in their parent's body (the statement list keeps a
  `BlockStmt` marking the place, since a BEGIN is executed where it
  stands and a PROCEDURE is skipped over), so sema walks one tree of
  blocks. With every statement given a node, `ast.Pending` goes.
- **Left out for good** (Decision 1: an error that says so, citing the
  manual): forms the parser meets that the VAX manuals don't have, each
  read so the statement's end is found: `SELECT (e)`, PUT and GET DATA,
  ON's SNAP and SYSTEM, `OTHER` for OTHERWISE, the attribute keywords
  DIMENSION and PRECISION, and condition prefixes `(SIZE):` (neither
  manual has condition prefixes or SUBSCRIPTRANGE; A.10, question 2).

## A.3 Every attribute (Table 7-3)

The attributes, their abbreviations, what they belong to, and the phase
that gives a variable with them code. Every one is read, completed,
checked, and laid out in this phase (A.5 to A.8).

| Attribute | Abbr. | Kind | Notes | Code in |
|---|---|---|---|---|
| FIXED, FLOAT | | arithmetic scale | precision `(p[,q])` after FIXED, FLOAT, BINARY, or DECIMAL (8.2.5) | FIXED BINARY 120; the rest 123 |
| BINARY, DECIMAL | BIN, DEC | arithmetic base | | 123 |
| precision, scale | | | FIXED BIN 1–31, q −31–31; FIXED DEC 1–31, 0 ≤ q ≤ p; FLOAT BIN 1–113; FLOAT DEC 1–34 (8.2.5, 8.2.6) | 123 |
| PICTURE | PIC | pictured | `'picture'` (8.2.4, Table 8-4) | 124 |
| CHARACTER | CHAR | string | `(n)`, 0–32767, default 1 (8.3.2) | 120 fixed; VARYING 124 |
| VARYING | VAR | string | CHARACTER only | 124 |
| BIT | | string | `(n)`, 0–32767, default 1 (8.4.2) | 124 |
| ALIGNED | | string | BIT only (8.4.3) | 124 |
| POINTER | PTR | locator | conflicts with every other data type (9.5.1.1) | 126 |
| OFFSET | | locator | `[(area-ref)]`; no area in a descriptor or parameter (9.5.1.2) | 126 |
| AREA | | | `(extent)`, 0 to 500,000,000 bytes (9.5.1.2) | 126 |
| LABEL | | | implies VARIABLE (14.6.2) | 125 |
| ENTRY | | | `[(descriptor, ...)]`, with RETURNS and OPTIONS(VARIABLE) (13.2.1.1) | 125 |
| RETURNS | | | `(returns-descriptor)`: a scalar, no area; a string's extent a constant or `*` (13.1.7) | 125 |
| FILE | | | with Table 16-1's description attributes and ENVIRONMENT (16.1.1) | 128 |
| INPUT, OUTPUT, UPDATE, STREAM, RECORD, PRINT, SEQUENTIAL, DIRECT, KEYED | SEQ | file description | FILE only | 128, 129 |
| ENVIRONMENT | ENV | file | `(option, ...)`, Table 16-4 | 128, 129 |
| VARIABLE | | | with ENTRY, FILE, or LABEL | 125, 128 |
| BUILTIN | | | the name is a built-in function or subroutine (13.1.5) | with each built-in |
| AUTOMATIC | AUTO | storage class | the default (9.1) | 120 |
| STATIC | | storage class | constant extents only (9.2) | **121** |
| BASED | | storage class | `[(locator-ref)]` (9.5.2) | 126 |
| CONTROLLED | CTL | storage class | (9.6) | 126 |
| DEFINED | DEF | storage class | `(ref)`, with POSITION (9.7) | 126 |
| POSITION | POS | | `(expr)`, DEFINED only (9.7) | 126 |
| parameter | | storage class | contextual: a name in a PROCEDURE's or ENTRY's list (13.1.8.1) | 125 |
| INTERNAL, EXTERNAL | INT, EXT | scope | (9.3, 9.4) | **121** |
| GLOBALDEF | | scope | `[(psect-name)]` (UG Table 18-2) | **121** |
| GLOBALREF | | scope | | **121** |
| READONLY | | | a static variable's value never changes (Table 7-3) | **121** |
| VALUE | | | with GLOBALREF, the symbol's value; in a descriptor, by immediate value (Table 7-3) | 121 (GLOBALREF VALUE of a constant); 130 |
| ANY | | | a parameter descriptor's any type (Table 7-3) | 130 |
| OPTIONS | | | `(VARIABLE)` on ENTRY (13.2.1.1) | 130 |
| INITIAL | INIT | | (11.1.5; A.7) | 120 AUTOMATIC scalars; **121** the rest |
| dimension | | | `(bound-pair, ...)` after the name (10.1.1; A.6) | **121** |
| LIKE | | member | `LIKE ref` (10.2.2.1; A.7) | **121** |
| UNION | | member | (10.2.2.3; A.7) | **121** (layout) |
| REFER | | member | in an extent, `e REFER(ref)` (10.2.2.2) | 126 |

Notes:

- **Where precision goes**: after the base or scale keyword, `FIXED
  BINARY(15)` or `BINARY(15) FIXED` or `DECIMAL(7,2)` (8.2.5). A
  parenthesized list after the *name* is always a dimension (11.1). There
  is no PRECISION or DIMENSION keyword in VAX-11 PL/I (IBM's; A.2's left
  out list).
- **Parameter and returns descriptors** (ENTRY's list, RETURNS) are
  attribute sets with no name: a descriptor is a list of attributes,
  separated by blanks, descriptors by commas, and a structure's
  descriptor is level numbers with attributes (`ENTRY (1, 2 FIXED
  BINARY(31), 2 CHARACTER(40) VARYING)`, 13.1.8.1); a dimension in a
  descriptor is written first, `ENTRY ((*) FIXED BINARY)`. The parser
  reads them into `Descriptor`s (an optional level, optional bounds,
  attributes), replacing `Raw`; sema completes them as it completes a
  declaration (A.5).
- **`*` extents** are allowed only in parameters, parameter descriptors,
  and a returns descriptor's CHARACTER length (8.3.2, 8.4.2, 9.5.1.2,
  10.1.1, 13.1.7); if one bound of an array is `*`, every bound must be.

## A.4 Blocks and scope

- **Blocks** (7.1, 11.2): each PROCEDURE and BEGIN block is a scope;
  DO groups and SELECT groups aren't (14.2: "Variables declared within
  DO-groups are not localized to the group"). Declarations apply to their
  whole block wherever they stand in it (11.2; Phase 120's rule, A.1 of
  its survey), so sema reads a block's declarations, and its nested
  blocks' names, before any statement.
- **Lookup** walks from the innermost containing block outward; a name
  declared in a block hides the outer one in it and in its contained
  blocks (11.2, Figure 11-1).
- **Duplicates**: two declarations of one name in one block are an
  error, but structure members (11.2); a label and a variable of one
  name in one block likewise (UG Appendix B's DUPLABL).
- **Declarations outside procedures** (11.1.4, Figure 11-1's Z): visible
  in every procedure of the compilation; any storage class but
  AUTOMATIC, STATIC if none is given; internal unless EXTERNAL is given.
  Sema keeps them in a **file block** enclosing the external procedures,
  so lookup needs no special case. Phase 120 reported them NOTIMPL.
- **EXTERNAL names** (9.4, 11.2): every declaration of an EXTERNAL name
  in the compilation denotes one object, and all must agree: the same
  data type attributes, dimensions, and extents (and for an EXTERNAL
  STATIC INITIAL, the same initial values, 9.4). A compilation-wide table
  keyed by name holds the first declaration; each later one is compared
  with it (A.5's equality of completed sets). Agreement between separate
  compilations is the linker's (overlaid psects) and isn't checked.
- **Entry constants** (13.2.1.1): an external procedure's name (and each
  ENTRY label in it) is an EXTERNAL entry constant in the file block; an
  internal procedure's name is an INTERNAL entry constant of the block
  containing it, and may not also be declared there (13.1.8.1: "An
  internal entry ... must not be declared explicitly in the containing
  procedure"). An external entry a procedure calls must be declared with
  ENTRY (13.2: "its name must be declared within the procedure that
  invokes it").
- **Label constants** (14.6): a statement's label is a label constant of
  the block holding the statement, never declared (14.6: "Label constants
  may not be explicitly declared"); `PART(1):` and `PART(2):` declare the
  label array constant PART, its bounds the subscripts written (14.6.1).
- **Files**: "Except for the default file constants SYSIN and SYSPRINT,
  all files must be declared" (16.1.1); SYSIN and SYSPRINT, used without
  a declaration where a file is wanted, are EXTERNAL file constants of
  the file block. A file constant is EXTERNAL by default (16.1.1).
- **Built-ins** (13.1.5): an undeclared name followed by an argument
  list, empty or not, that is a built-in's name is that built-in; one
  declared BUILTIN is the built-in with or without the list.
- **Implicit declarations** (11.1.1): any other undeclared name is
  FIXED BINARY(31) AUTOMATIC with `%PLIG-W-IMPLICIT`, declared in the
  external procedure's block (Phase 120's rule; IBM's "as if declared
  immediately following the PROCEDURE statement of the external
  procedure").
- **Contextual declarations** beyond those above: PHASE-119's Decision 7
  names a BASED variable's pointer and entries among them; IBM gives a
  name in BASED(...) or SET(...) POINTER, and a name in CALL or followed
  by arguments ENTRY EXTERNAL. The 1983 manual gives neither, and its
  13.2 requires an external entry to be declared. A.10, question 3.
- **Structure members** are found by qualified names (10.2.3): a
  reference's names left to right, each a member of the one before, with
  intermediate names left out if the reference stays unambiguous; a
  member name alone if unique in its scope. An ambiguous reference is an
  error naming the candidates. A member name is in its structure's
  namespace, not the block's, so it never clashes with a variable.

## A.5 Attribute sets: completion and conflicts

PHASE-121's design note holds: an attribute set is a struct, not a
list. Its fields, by group:

- **Data type**, one of: arithmetic (base, scale, precision, scale
  factor), PICTURE (the picture), CHARACTER (length, VARYING), BIT (length,
  ALIGNED), POINTER, OFFSET (area), AREA (extent), LABEL, ENTRY
  (descriptors, returns, OPTIONS(VARIABLE)), FILE (description attributes,
  ENVIRONMENT), structure (members, UNION), or none yet.
- **Storage class**, one of: AUTOMATIC, STATIC, BASED (locator), CONTROLLED,
  DEFINED (base, POSITION), parameter, member (no class of its own), or
  constant (labels, entries, files without VARIABLE).
- **Scope**: INTERNAL or EXTERNAL; GLOBALDEF (psect), GLOBALREF.
- **Others**: READONLY, VALUE, VARIABLE, BUILTIN, INITIAL (items),
  dimension (bounds), LIKE (reference, expanded and cleared), the extents'
  REFERs.

**Merging** a declaration's words: each word sets its field; a second
word for a field already set is a conflict reported at the second word
(`%PLIG-E-ATTRCONFLICT`, naming both), or a repetition (`ATTRTWICE`); a
factored list's outer attributes are merged after the inner ones (11.1.3),
so `DECLARE (A FIXED, B) BINARY;` gives A FIXED BINARY and B BINARY.

**Completion**, one function whose comment is Table 8-1 and these rules:

- Table 8-1: FIXED → BINARY(31,0); FLOAT → BINARY(24); BINARY →
  FIXED(31,0); DECIMAL → FIXED(10,0); FIXED DECIMAL(p) → (p,0); FLOAT
  DECIMAL → (7). CHARACTER and BIT → length 1. A precision given with no
  scale keyword (`BINARY(15)`) is FIXED's.
- No data type and no other attribute that implies one → FIXED
  BINARY(31) with `%PLIG-W-DEFAULTED` (11.1.1; Phase 120's warning). A
  name with only a storage class or scope (`DECLARE X STATIC;`) is
  defaulted the same way (unconfirmed: 11.1.1 says "not given specific
  attributes", which the survey reads as no data type).
- Storage class: EXTERNAL, GLOBALDEF, and GLOBALREF imply STATIC for a
  variable (9.2, 9.4); outside procedures STATIC (11.1.4); otherwise
  AUTOMATIC (9.1).
- Scope: INTERNAL, but EXTERNAL for file and entry constants (16.1.1,
  13.2.1.1) and for GLOBALDEF and GLOBALREF (9.4); ENTRY VARIABLE is
  INTERNAL unless given (13.2.1.2).
- LABEL implies VARIABLE (14.6.2); ENTRY and FILE are constants without
  it.
- A file's description attributes are its *permanent* attributes: their
  completion (Table 16-2, the steps after it) happens at each opening, at
  run time (16.1.2.2, Phase 128); here only their conflicts are checked.

**Conflicts**, from the chapters, as one table of pairs and lists in
sema, each row citing its section:

- two data types; FIXED and FLOAT; BINARY and DECIMAL; a scale factor
  with FLOAT; VARYING without CHARACTER; ALIGNED without BIT; POINTER with
  any other data type (9.5.1.1);
- two storage classes; INTERNAL and EXTERNAL; EXTERNAL with AUTOMATIC,
  BASED, CONTROLLED, DEFINED (9.4); BASED with AUTOMATIC, CONTROLLED,
  DEFINED, EXTERNAL, GLOBALDEF, GLOBALREF, INITIAL, parameter, READONLY,
  STATIC, VALUE (9.5.2); CONTROLLED and DEFINED likewise (9.6, 9.7);
- a parameter with AUTOMATIC, CONTROLLED, DEFINED, EXTERNAL, GLOBALDEF,
  GLOBALREF, INITIAL, READONLY, STATIC, VALUE, or as a structure member
  (13.1.8.1);
- INITIAL on a structure name, or on a variable with BASED, CONTROLLED,
  DEFINED, ENTRY, FILE, LABEL, or parameter, or on a member of a structure
  neither STATIC nor AUTOMATIC (11.1.5);
- a major structure with anything but AUTOMATIC, BASED, CONTROLLED,
  DEFINED, EXTERNAL, INTERNAL, STATIC (and a dimension); a member with
  AUTOMATIC, BASED, CONTROLLED, DEFINED, EXTERNAL, GLOBALDEF, GLOBALREF,
  READONLY, STATIC, VALUE (10.2.1); a data type on a structure name
  (10.2.1: only the lowest members have data types);
- file description pairs: INPUT, OUTPUT, UPDATE one at most; STREAM and
  RECORD; SEQUENTIAL and DIRECT; PRINT with RECORD, INPUT, or UPDATE;
  KEYED, DIRECT, SEQUENTIAL, UPDATE with STREAM (each implies RECORD,
  Table 16-2); a file description attribute without FILE;
- READONLY without STATIC (after completion; Table 7-3 "a static
  variable's"); VALUE without GLOBALREF outside a descriptor; GLOBALDEF
  and GLOBALREF with each other or INTERNAL;
- RETURNS with anything but ENTRY, a returns descriptor with an aggregate
  or AREA (13.1.7); OPTIONS(VARIABLE) without ENTRY.

**Equality** of two completed sets (EXTERNAL agreement, LIKE's copies,
later the matching of arguments to parameters) compares the data type
fields, dimensions, and extents, never the storage class.

## A.6 Arrays (10.1)

- **Bounds**: `[lower:]upper` per dimension, lower 1 by default; at most
  8 dimensions, counting those a member inherits from its structures
  (10.1.1, 10.2.4.1); lower < upper ("must be less than", 10.1.1, read as
  ≤, since `(5:5)` has one element; unconfirmed).
- **What a bound may be**, by storage class (10.1.1): STATIC, a
  *restricted integer expression* (integer constants with `+ - *` and
  DIVIDE; `%REPLACE` names count as constants, 20.2.3.19); AUTOMATIC and
  DEFINED, any integer expression not using a variable or function of the
  same block but its parameters; BASED and CONTROLLED, any integer
  expression; a parameter, constants or all `*`. A structure member's
  bounds follow its major structure's class (10.2.1: a STATIC
  structure's members' extents are constants).
- **Order**: row-major, the rightmost subscript fastest (10.1.5), for
  INITIAL, assignment, and I/O.
- **Element offset**: for constant bounds, element (s₁,…,sₙ) is at
  Σ (sᵢ − lᵢ) × strideᵢ, the strides from the element size inward;
  sema computes each array's strides (in bits for an unaligned BIT
  element, A.8) and its *virtual origin* (the offset of element (0,…,0),
  so an element is origin + Σ sᵢ × strideᵢ, one multiply-add per
  subscript). A member of an array of structures (an unconnected array,
  10.2.4.2) has the structure's size as its stride in the inherited
  dimensions and its own element size in its own.
- **Expression bounds** (AUTOMATIC, DEFINED): the block's frame is then
  sized at entry; sema marks such an array (and a string with an
  expression length) `RunTimeExtent`, and lowering reports it NOTIMPL
  until Phase 125, whose `*` parameters and descriptors share the code
  (A.10, question 4).

## A.7 Structures, LIKE, UNION; INITIAL and `%REPLACE`

**Structures** (10.2):

- Level numbers form the tree: level 1 the major structure; each later
  name a member of the nearest preceding name with a lower level (levels
  needn't be consecutive or equal across branches, "logically equivalent",
  10.2.1); at most 15 logical levels and level numbers up to 32767; only
  one level 1 per structure. A level number after level 1 that isn't
  higher than 1 begins nothing: an error. Factored lists may hold levels,
  `2 (LAST, FIRST) CHARACTER(80) VARYING`.
- A structure ends where a declaration without a level, or with level 1,
  begins.
- Members inherit their containing structures' dimensions (10.2.4).
- Assignment of whole structures (`RES_DATA = NEW_RESER;`) needs equal
  structures (10.2.3: "identical in size and structure ... the same data
  types"); A.9 says whether it compiles here.

**LIKE** (10.2.2.1): `level name [storage class] [dimension] LIKE ref`
copies the members (with their dimensions) of the structure `ref`, a
major or minor structure known in the block, under `name`, not ref's
storage class or own dimension. A structure containing REFER can't be
LIKE's target (10.2.2.2). Rules the manual leaves open, chosen here
(unconfirmed): LIKE is expanded after the block's declarations are read,
so the referenced structure may be declared later in the block; a
structure that itself uses LIKE is expanded first; a cycle is an error;
the name with LIKE may have no members of its own (IBM's rule).

**UNION** (10.2.2.3): every immediate member of a union starts where
the union starts; the union's size is its largest member's; every member
must have a constant size. UNION is a member attribute, allowed on a
major or minor structure (10.2.2: "applied to major or minor members").

**INITIAL** (11.1.5, 10.1.3, 8.4.5):

- Items: a string constant; `(factor)(string)`; `[(factor)]` an
  arithmetic constant, a scalar reference, `(expression)`, or `*`; a
  string constant with a replication factor `(2)'ABC'` (8.4.5:
  `INITIAL((10)((2)'ABC'))`). Factors are nonnegative integer
  expressions; more items than elements is an error, fewer leave the rest
  uninitialized.
- STATIC: only constants and NULL() (with constant factors, perhaps in
  parentheses); sema folds each to the element's type (Appendix A's
  conversions for constants) and the code generator writes them as data
  (A.8). EXTERNAL STATIC INITIAL must agree across the compilation (A.4).
- AUTOMATIC: any of the forms, the values assigned at block activation by
  the rules of assignment (11.1.5), elements in row-major order; a
  variable or function of the same block other than a parameter may not
  be used (11.1.5).
- A factored declaration's INITIAL applies to each name (11.1.5); a
  structure's INITIAL is its members' (10.2.1).
- Phase 120's reading of a leading parenthesis as a factor when an item
  can follow it stays (govax's, unconfirmed).

**`%REPLACE`** (20.2.3.19): `%REPLACE identifier BY constant-value;`
anywhere in the source, in effect from that point to the end of the
compilation, across procedures and included files; it may be repeated to
redefine the name; the value is a character-string, bit-string, or
arithmetic constant, and an integer value counts as a constant in
constant expressions (`CHARACTER(80 + PREFIX)`, a restricted expression
for STATIC bounds). The identifier may not be a keyword or a declared
variable's name. Where it runs (PHASE-119's Decision 5; PHASE-122's
design note, "the preprocessor tokenizes with the lexer's own rules"): the
source pass passes `%REPLACE` through as text, the lexer gives `%` a
token, and a new package `internal/pli/prep` (Phase 122's home) does only
this between the lexer and the parser: it takes each `%REPLACE`
statement out of the token stream and replaces each later identifier
token of that name by the constant's token(s), the token keeping its
use's position and recording the `%REPLACE` it came from. Choices
(unconfirmed): a value may have a sign (`%REPLACE LOW BY -5;`, two tokens,
since a sign is an operator in PL/I); "keywords" are the statement and
attribute keywords of Tables 7-2 and 7-3 and the statements' option
words (THEN, ELSE, TO, BY, WHILE, UNTIL, REPEAT, ...), refused with
`%PLIG-E-REPLKEYWORD`; a name replaced and also declared is caught by the
parser or sema (the declaration's name is replaced too, so it no longer
reads as a declaration). Every other `%` statement stays the source
pass's NOTIMPL until Phase 122.

## A.8 Storage of every class, psects, and the map

**Sizes** (8.2.1 to 8.4, 9.5.1, Table 8-3), with govax's choices marked:

| Type | Size | Alone, aligned to |
|---|---|---|
| FIXED BINARY(p) | byte p ≤ 7, word p ≤ 15, longword p ≤ 31 | its size |
| FIXED DECIMAL(p,q) | ⌊p/2⌋+1 bytes, packed | byte |
| FLOAT BINARY/DECIMAL | F 4, D or G 8, H 16 bytes, by Table 8-3 and `/G_FLOAT` | longword |
| PICTURE | its characters (the picture's positions, V counting none, CR and DB two) | byte |
| CHARACTER(n) | n bytes | byte |
| CHARACTER(n) VARYING | a word, the current length, then n bytes | word |
| BIT(n) | n bits; ALIGNED, ⌈n/8⌉ bytes on a byte (8.4.3) | byte |
| POINTER, OFFSET | a longword | longword |
| AREA(n) | n bytes, the first longword reserved (9.5.1.2) | longword |
| LABEL variable | two longwords: the address and the frame (*govax*, Phase 125) | longword |
| ENTRY variable | two longwords: the address and the static link (*govax*, Phase 125) | longword |
| FILE variable | a longword, the file control block's address (*govax*, Phase 128) | longword |

A variable that stands alone (not a member) is aligned as the last
column says (*govax*, unconfirmed; the manuals never say, and an
alignment is invisible to a correct program), as Phase 120 already does
in the frame.

**Members are packed** (*unconfirmed*, but supported by the manuals):
each member starts at the next free byte, an unaligned BIT member at the
next free *bit*; no other padding; a non-BIT member after unaligned bits
starts at the next byte. The evidence: the UG's `$STSDEF` (16.1) lays a
longword out as BIT members of 1, 2, 12, 1, 11, 1, 1, and 3 bits at
"bits 1 through 2", "bits 3 through 15", "bits 16 – 27", crossing byte
boundaries, and the manual's REFER figure (10.2.2.2) shows two FIXED
BINARY(15) members then a string at offset 4 with no gap; the
connected-arrays figure (10-1) shows members "allocated consecutive
storage locations". `$STSDEF`'s closing `CHARACTER(0)` "for byte
alignment" is then what makes the structure not consist entirely of
unaligned bits, so that it is addressable (9: "it does not consist
entirely of unaligned bit data"). A structure's size is the sum by that
rule, rounded up to a byte unless the structure is all unaligned bits; an
array of unaligned BIT elements, or of structures of only unaligned bits,
has a stride in bits, any other a whole number of bytes (8.4.3's "packed
as tightly as possible, for example, in arrays and in structures";
*govax* for the structure case). A major structure alone is aligned to a
longword (*govax*).

**Psects** (UG Table 18-2, read from the PDF's page 18-3, since the OCR
is mangled; this answers the doc's first open question):

| Storage | Psect | Attributes |
|---|---|---|
| EXTERNAL STATIC | the variable's name | PIC, OVR, REL, GBL, SHR, NOEXE, RD, WRT |
| EXTERNAL READONLY | the variable's name | PIC, OVR, REL, GBL, SHR, NOEXE, RD, NOWRT |
| INTERNAL STATIC | `$DATA` | PIC, CON, REL, LCL, NOSHR, NOEXE, RD, WRT |
| INTERNAL READONLY | `$CODE` | PIC, CON, REL, LCL, SHR, EXE, RD, NOWRT |
| GLOBALDEF | `$DATA` | PIC, CON, REL, GBL, SHR, NOEXE, RD, WRT |
| GLOBALDEF (psect-name) | psect-name | PIC, CON, REL, GBL, SHR, NOEXE, RD, WRT |
| GLOBALDEF READONLY | `$CODE` or psect-name | PIC, CON, REL, GBL, SHR, NOEXE, RD, NOWRT |

Footnote 2: a file constant is a psect like an EXTERNAL STATIC variable's
but NOSHR. What the survey proposes (PHASE-119's Decision 9: VAX-11
PL/I's names "where they matter to a program", ours elsewhere):

- **EXTERNAL STATIC** exactly as the table, the psect named for the
  variable, so a FORTRAN COMMON block of the name shares it (UG 18.1.3);
  aligned LONG (*govax*; FORTRAN's COMMON psects are, and LINK takes the
  largest alignment, Phase 82's `testdata/link82`). An EXTERNAL READONLY
  one NOWRT.
- **INTERNAL STATIC** in `$DATA` as the table. **INTERNAL READONLY** in
  `$PDATA` beside the compiler's constants (Decision 9), not `$CODE`: no
  other module can see it, so the name doesn't matter, and `$PDATA` is
  NOEXE.
- **GLOBALDEF** in `$DATA` (its own psect if named), with a global symbol
  of the variable's name (`name::`). The table's GBL and SHR for `$DATA`
  contradict its own INTERNAL STATIC row in one module (MACRO would
  report `$DATA` declared twice with different attributes), so govax's
  `$DATA` keeps the INTERNAL STATIC row's attributes and only a named
  psect takes the GLOBALDEF rows' (*unconfirmed*). GLOBALDEF READONLY:
  `$PDATA`, or the named psect with NOWRT.
- **GLOBALREF**: no storage; a `.EXTERNAL` reference. With VALUE, the
  symbol's value is the variable's value (a link-time constant, as
  `SS$_NORMAL`): read as an immediate `#name`, never stored to.
- **File constants**: their psects are Phase 128's (the file control
  block's layout); this phase only declares them.
- **AUTOMATIC**: the block's frame, as Phase 120's. **BASED,
  CONTROLLED, DEFINED, parameter**: no storage of their own; their
  layouts (a BASED structure's offsets) are computed here, their uses
  Phase 125's and 126's.

**Names** (Decision 9): a STATIC INTERNAL variable is `block.name` in its
psect; EXTERNAL and GLOBALDEF ones their own name; members have no
symbols of their own, their offsets written in the code as
`P.S+12` with the member named in the comment (*govax*); a block's frame
slots stay `P.I = -4`.

**The storage map** comment (Phase 120's, before each routine) grows a
line per variable of every class: its storage (frame offset, psect, or
"based", "controlled", "defined on X", "parameter"), size, and
completed attributes; a structure's members indented by level with
their offsets (bit offsets as `+12.3`, byte 12 bit 3), and arrays their
bounds and strides. The UG's Figure A-2 storage map (identifier, storage,
size, line, attributes) is the model for the columns.

**STATIC INITIAL data** (8): each STATIC variable's bytes are written in
its psect: `.LONG`/`.WORD`/`.BYTE` for FIXED BINARY, `.PACKED` for FIXED
DECIMAL, `.ASCII` (by `macgen.ASCII`) for CHARACTER, a word and the text
for VARYING, bytes for BIT (bits packed low first, 8.4), `.LONG 0` for
NULL() (*govax*: the null pointer is 0, to be confirmed by Phase 126);
uninitialized ones `.BLKB`; members and elements in order, a run of equal
elements as `.BLKB` or a repeated `.REPEAT` block. FLOAT and PICTURE
INITIAL values need Phase 123's and 124's conversions: NOTIMPL until
then (A.10, question 5).

## A.9 What compiles after this phase

Phase 121 gives every declaration its storage, so where the code Phase
120 has can reach a variable, it should (the survey's recommendation;
A.10, question 1):

- **Compiles**: FIXED BINARY and CHARACTER (fixed length) variables of
  every class this phase lays out (AUTOMATIC, STATIC INTERNAL and
  EXTERNAL, GLOBALDEF, GLOBALREF, READONLY), scalars, array elements with
  any subscripts (an address computed from the virtual origin and
  strides, at run time for subscripts that aren't constant), and
  structure members (constant offsets); whole arrays and structures
  assigned from a scalar or an identical aggregate (10.1.4, 10.2.3) and
  in PUT LIST (row-major and declaration order, 10.1.5, 17.1.2.1); STATIC
  INITIAL data of A.8's types; AUTOMATIC INITIAL of arrays and members as
  entry code (iteration factors computed at entry); declarations outside
  procedures; `%REPLACE`.
- **Stays NOTIMPL**, naming its phase: every other type in an
  expression (123, 124, 126), run-time extents (A.6; 125), nested blocks
  and every statement of A.2 whose code is a later phase's, BASED,
  CONTROLLED, DEFINED, parameters, and their uses (125, 126), FLOAT and
  PICTURE INITIAL (123, 124), subscript checking (Phase 132's
  `/CHECK`).

The corpus programs of subtask 10 then run: tables in STATIC arrays,
structures of counts and names, `%REPLACE` limits, declarations outside
the procedure, and EXTERNAL variables shared between two compilations
linked together (a second corpus form, `testdata/pli/modules`, as
FORTRAN's `testdata/fortran/modules`).

**Subscripts**: integer-valued (10.1.2: "values that can be expressed as
fixed binary or fixed decimal with a zero scale factor"), so in this
phase a FIXED BINARY expression or an integer constant, converted to a
longword; the address computed with `INDEX` or `MULL`/`ADDL` (no range
check until `/CHECK`).

## A.10 Questions for the review

1. **What compiles** (A.9): widen Phase 121 to compile the subset's types
   (FIXED BINARY, CHARACTER) in every constant-extent storage class it
   lays out, with array elements, structure members, whole-aggregate
   assignment and PUT LIST, and INITIAL of arrays and members, so the end
   to end subtask runs programs rather than reading MACRO? (The phase
   doc's non-goal "code beyond Phase 120's subset" would read "types
   beyond".)
2. **Left out for good** (A.2): `SELECT (e)`, PUT and GET DATA, ON's SNAP
   and SYSTEM, `OTHER`, DIMENSION and PRECISION as keywords, and condition
   prefixes, none of which either VAX manual has, as errors citing the
   manual rather than NOTIMPL? Phase 120 made condition prefixes NOTIMPL
   for Phase 127; this would take them off Phase 127's list.
3. **Contextual declarations** (A.4): only those the 1983 manual gives
   (labels, label arrays, entry constants from PROCEDURE and ENTRY,
   SYSIN and SYSPRINT, built-in names before arguments), every other
   undeclared name 11.1.1's FIXED BINARY(31) with the warning (so `CALL
   X;` with X undeclared is an error asking for an ENTRY declaration, as
   13.2 requires, and `BASED(P)` with P undeclared an error asking for
   POINTER)? Or IBM's further ones (POINTER from BASED and SET, ENTRY
   from CALL and arguments), as PHASE-119's Decision 7 sketched?
4. **Run-time extents** (A.6): AUTOMATIC and DEFINED arrays and strings
   with expression extents declared and checked here, their code (a frame
   sized at entry) left to Phase 125 with `*` parameters?
5. **STATIC INITIAL of FLOAT and PICTURE** (A.8) NOTIMPL until Phases
   123 and 124, which own those conversions? (FLOAT constants could be
   folded with `vaxfloat` now, but the decimal-to-float rules are 123's.)
6. **Psects** (A.8): Table 18-2's EXTERNAL psects exactly (with LONG
   alignment), `$DATA` for INTERNAL STATIC, but INTERNAL READONLY in
   `$PDATA` rather than `$CODE`, and GLOBALDEF in a `$DATA` with the
   INTERNAL STATIC attributes since the table's two `$DATA` rows
   disagree?
7. **Packed members** (A.8): no padding in structures, unaligned BIT
   members at the next bit, from `$STSDEF` and the REFER figure, recorded
   as unconfirmed in PLI-MANUAL.md's "Differences"?
8. **`%REPLACE` in a new `internal/pli/prep`** (A.7) between the lexer
   and the parser, which Phase 122 grows into the preprocessor, rather
   than in the source pass?
9. **The subtasks**, revised by this survey: 2 the parser (A.2, A.3's
   descriptors, nested blocks as `Block`s, format lists); 3 attribute
   sets and factored declarations (A.5's struct and merge); 4 blocks and
   scope (A.4, the file block, EXTERNAL agreement); 5 completion and
   conflicts (A.5); 6 arrays (A.6, element addresses compiled); 7
   structures, LIKE, UNION (A.7, members compiled); 8 INITIAL and
   `%REPLACE` (`prep`); 9 storage of every class, psects, STATIC data, and
   the map (A.8); 10 end to end (with `testdata/pli/modules`); 11
   close-out. Agreed?

## The review (2026-11-30)

The author accepted the survey's recommendation on each of A.10's nine
questions:

1. **What compiles**: the subset's types in every constant-extent
   storage class this phase lays out, with array elements, structure
   members, whole-aggregate assignment and PUT LIST, and INITIAL of
   arrays and members (A.9); the non-goal now reads "types beyond".
2. **Left out for good**: `SELECT (e)`, PUT and GET DATA, ON's SNAP and
   SYSTEM, `OTHER`, DIMENSION and PRECISION as keywords, and condition
   prefixes are errors saying they aren't part of VAX-11 PL/I, not
   NOTIMPL; to be revisited only if a program needs one. Condition
   prefixes leave Phase 127's list.
3. **Contextual declarations**: only the 1983 manual's (labels, label
   arrays, entry constants from PROCEDURE and ENTRY, SYSIN and SYSPRINT,
   built-in names before arguments); every other undeclared name is
   11.1.1's FIXED BINARY(31) with the warning. This narrows PHASE-119's
   Decision 7 sketch (a BASED pointer and entries from use are no longer
   contextual).
4. **Run-time extents** declared and checked here, their code Phase
   125's.
5. **STATIC INITIAL of FLOAT and PICTURE** NOTIMPL until Phases 123 and
   124.
6. **Psects** as A.8 proposes: Table 18-2's EXTERNAL psects (LONG),
   `$DATA` for INTERNAL STATIC, `$PDATA` for INTERNAL READONLY, GLOBALDEF
   in `$DATA` with the INTERNAL STATIC attributes unless a psect is named.
7. **Structures packed**, recorded as unconfirmed in PLI-MANUAL.md's
   "Differences".
8. **`%REPLACE` in a new `internal/pli/prep`** between the lexer and the
   parser, which Phase 122 grows into the preprocessor.
9. **The subtasks** as revised (the list above).

## Where things stand

Phase 121 is done (2026-11-30). Every statement of VAX-11 PL/I parses to
a node of its own; every declaration's words become an attribute set,
completed by Table 8-1 after the manual's conflicts, so later phases never
apply a default; blocks nest to any depth, each name found outward, with
the file block around the external procedures; EXTERNAL declarations are
held to agree. Arrays (virtual origins, strides, indexed operands),
structures (levels, LIKE, UNION, packed layout, qualified references,
inherited dimensions), INITIAL (entry code for AUTOMATIC, data for
STATIC), `%REPLACE` (`internal/pli/prep`), and every constant-extent
storage class (frame, `$DATA`, `$PDATA`, EXTERNAL sections, GLOBALDEF,
GLOBALREF, VALUE) compile for the subset's types. The corpus has
`arrays`, `structs`, `initial`, `statics`, `stock`, and `calendar`, and
`testdata/pli/modules` (`TestPLIModules`) links separate compilations.
PLI-MANUAL.md's chapter 5 and section 17's entries, PLI-INTERNALS.md's section
5, and HELP PLI describe it.

Left for later phases, each `NOTIMPL` naming it until then:

- **Phase 122**: the preprocessor's other statements; `%INCLUDE` of text
  library modules (prep is where they go).
- **Phase 123**: FIXED DECIMAL and FLOAT variables, subscripts, factors,
  and INITIAL values of types other than FIXED BINARY (conversions);
  STATIC INITIAL of FLOAT; DIVIDE folded in a STATIC bound.
- **Phase 124**: BIT (unaligned bit members and arrays, `+1.3` places
  already laid out), VARYING, PICTURE, and their STATIC INITIAL data.
- **Phase 125**: nested procedures and BEGIN blocks (analyzed and
  resolved now), parameters (`PARAMIMPLICIT`'s default unconfirmed), `*`
  extents and bounds, AUTOMATIC run-time extents and bounds, ENTRYPLACE in
  begin blocks, on-units, and SELECT groups, an element as a DO's control
  variable, INITIAL factors using an outer block's variables.
- **Phase 126**: BASED, CONTROLLED, and DEFINED storage, REFER, AREA
  without a constant size, POSITION, INITIAL on a member of a BASED,
  CONTROLLED, or DEFINED structure (11.1.5's third rule, unchecked),
  `NULL()` as STATIC data.
- **Phases 128 and 129**: file constants' program sections (UG Table 18-2's
  footnote 2), ENVIRONMENT's and the record statements' OPTIONS names
  (Table 16-4, read but unchecked). *(Resolved in Phase 128 for the file
  constants' sections, NOSHR by the footnote; ENVIRONMENT's and OPTIONS'
  names are Phase 129's.)*
- **Phase 132**: `/CHECK`'s subscript checking (a computed subscript is
  unchecked now; a constant one out of range is `SUBRANGE`); the storage
  map in a listing.
- **Phase 137**: the VMS round should settle what is unconfirmed here:
  packed members and a structure's longword alignment, `(5:5)` bounds
  (BOUNDORDER), SUBRANGE as an error, DUPMEMBER, LIKEMEMBERS, LIKE not
  copying UNION, a level-1 name with no members, the `$DATA` attributes
  for GLOBALDEF and READONLY in `$PDATA`, the VALUE rules (VALUEFORM,
  VALUEINIT), EXTINITIAL compared as text, a signed `%REPLACE` value in
  parentheses, a computed INITIAL factor stopping quietly, overlapping
  INITIAL in a STATIC union, and a descriptor with no data type taking
  FIXED BINARY(31) without a warning. PLI-MANUAL.md's section 17 lists those a
  program can see.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-11-30:** Subtask 1, the survey, written as Part A for the
  author's review. Read the 1983 manual's Tables 7-2 and 7-3, chapters 8
  (storage of each type), 9, 10, and 11, the statement forms of 13 to 18,
  and 20.2.3.19 (`%REPLACE`); the UG's chapter 18 (Table 18-2 read from
  the PDF's page 18-3, the OCR being mangled), 16.1's `$STSDEF`, and
  Appendix A's storage map; IBM's contextual declarations (7, "Implicit
  declaration") for comparison only. Two answers the skeletal doc's open
  questions: VAX-11 PL/I's psects (A.8) and packed members (A.8, from
  `$STSDEF`). The manuals have no condition prefixes, no `SELECT (e)`,
  and no PUT DATA (A.2), and ALLOCATE takes one reference (checked on the
  1983 PDF's page 130).
- **2026-11-30:** The review: the author accepted every recommendation
  of A.10 ("The review"). The non-goals and the subtask list follow the
  answers; subtask 1 is done.
- **2026-11-30:** Subtask 2, the parser. Every statement of Table 7-2 has
  a node (`ast.Allocate`, `Call`, `Entry`, `Format`, `Free`, `Get`, `Goto`,
  `Leave`, `On`, `Open`, `Close`, `RecordIO`, `Revert`, `Select` with
  `When`s, `Signal`), and `ast.Pending` is gone; internal procedures and
  begin blocks are `ast.Block`s standing in their parent's statements as
  `BlockStmt`s (`ast.Begin` the new kind), so the parser reads one tree of
  blocks (`parse/stmt.go`). The I/O statements share `ast.Option`, a
  keyword with its arguments, a data list and format list (LIST, EDIT), or
  an option list (ENVIRONMENT, OPTIONS), read by one function
  (`parse/io.go`'s `ioOptions`); repetitive data list items are
  `ast.DataDo` nodes with their items and specifications; format lists are
  `ast.FormatItem`s, a parenthesis at an item's start a factor if an item
  or parenthesis follows it, else a group. Declarations: ENTRY's and
  RETURNS' descriptors are `ast.Descriptor`s (a level, bounds, attributes),
  ENVIRONMENT's and OPTIONS' contents `ast.Option`s, every other
  attribute's parentheses expressions, an extent perhaps `ast.Refer`
  (`e REFER(ref)`, in attributes and bounds); bounds after a factored list
  too (`(A, B)(5) FLOAT`); `Attr.Raw` is gone. Labels may carry a constant
  subscript, `PART(1):` (`StmtBase.LabelSubscript`). The forms left out
  for good are the new `%PLIG-E-LEFTOUT`, reported by the parser and
  dropped: condition prefixes (so `StmtBase.Prefixes` is gone), `SELECT
  (e)`, PUT and GET DATA, ON's SNAP and SYSTEM, OTHER, DIMENSION and
  PRECISION. Sema: each new statement NOTIMPL by name (a BEGIN block, an
  internal procedure, a label array); the I/O statements' options checked
  against a table per statement (`sema/statements.go`'s `ioOptions`: each
  option's form, none, one expression, optional, or a list; BADOPTION,
  NOARG, ONEARG, DUPOPTION with ENV and ENVIRONMENT, SEQ and SEQUENTIAL one
  option, NOFILE for OPEN, CLOSE, and the record statements); an ON unit
  that is a DO, IF, ON, RETURN, or SELECT (15.1); FORMATLABEL; ENTRYPLACE
  in a DO that repeats (an ENTRY in a BEGIN block, an on-unit, or a SELECT
  group waits for Phase 125, when sema walks those). One refinement of
  A.2: the names inside ENVIRONMENT and a record statement's OPTIONS are
  read but not yet checked; their table (Table 16-4, whose OCR is poor)
  comes with Phases 128 and 129, which give them meaning. `diag.Article`
  gives BADACTION "an IF". Goldens: `parse/testdata`'s `statements.pli`
  (every statement form, replacing `pending.pli`), `leftout.pli`,
  `errors2.pli`; `sema/testdata/statements.pli`.
- **2026-11-30:** Subtask 3, attribute sets and factored declarations.
  `sema/attrs.go`'s `Attributes` is A.5's struct: a level and bounds; the
  data type (`DataType`, with an arithmetic one's `Scale`, `Base`, and
  `Precision` as written), its extent, VARYING, ALIGNED, the picture,
  OFFSET's area, ENTRY's parameter descriptors and RETURNS' descriptor
  (each an `Attributes` of its own), OPTIONS; a file's `Direction`,
  `Transmission`, `Access`, PRINT, KEYED, and ENVIRONMENT; the `Storage`
  class with BASED's locator, DEFINED's base, and POSITION; the `Scope`
  and `Global` (GLOBALDEF's psect); READONLY, VALUE, VARIABLE, BUILTIN,
  UNION, INITIAL, LIKE. One table, `attributeWords`, has a row per
  attribute of Table 7-3 with every spelling the table gives (60 in all,
  held to the table by `TestEveryAttributeWord`): the field it fills, what
  may follow it (`form`), the data type it gives, and how it records its
  value. The merge (`mergeAttributes`) fills each field from a word; the
  four arithmetic words share the data type with each other and each has
  a field of its own besides (FIXED FLOAT is a conflict in the scale); a
  field filled twice is `ATTRTWICE` (the same word, or "a precision", "a
  dimension") or `ATTRCONFLICT` naming both words, at the second, and the
  set is `Broken`. A word Table 7-3 lacks is the new `NOTATTR` (it was
  NOTIMPL), and one followed by what it doesn't take `ATTRFORM`
  (POINTER(3), RETURNS without its descriptor, PICTURE without a string,
  GLOBALDEF(1)); DEFINED takes its reference in parentheses or after it.
  `DUPATTR` and `CONFLICT` are gone. A second precision is reported but
  the word still fills its own field. Factored declarations are expanded
  by sema (`decl.go`'s `expand`), not the parser as the design note had
  it, so the parser's dump keeps them as written; each name gets its own
  words, then each list's outward (11.1.3), and the bounds after a list
  (`(F, G)(4) FIXED`) as a dimension each name may already have
  (ATTRTWICE). A level inside a factored list and another outside it are
  left to subtask 7 (the inner one wins). Each `Symbol` keeps its set
  (`Symbol.Attributes`); the subset's variables still take their `Type`
  from it as before, any word beyond the subset NOTIMPL unless the set was
  reported wrong. `Attributes.String` writes a set in one order and full
  spelling, with nothing it wasn't given; `TestAttributeSets`
  (`sema/attrs_test.go`) holds the sets and messages of every word,
  factoring, descriptors, and each kind of error. A structure's NOTIMPL
  now stands at its name.
- **2026-11-30:** Subtask 4, blocks and scope (`sema/scope.go`). Sema
  builds the whole tree of blocks before any statement (`buildBlock`): the
  file block (`Program.File`, `FileBlock`) around the external procedures,
  each a `Block` with `Kind`, `Parent`, and `Blocks`, around its internal
  procedures and begin blocks; every block's declarations are read first
  (`declarations`, over `walkStatements`, which descends into DO, IF's
  actions, SELECT's arms, ON's unit, and statements the parser couldn't
  read, but not into nested blocks), then INITIALs and BASED pointers for
  the whole tree, then each external procedure's statements. A name is
  found by `Block.Find`, the nearest block outward; one never declared is
  declared in its external procedure's block (`analyzer.outer`) with
  IMPLICIT. Internal procedures and begin blocks stay NOTIMPL, but their
  statements are now analyzed (`nested`), so their names resolve (a begin
  block's I hides the procedure's) and an ENTRY in a begin block is
  ENTRYPLACE (13.1.1.1, whose rule the message now cites, with where).
  Symbols have new classes, `Entry`, `File`, `Builtin`, beside `Variable`
  and `Label`, their owning `Block`, and `External`, `Contextual`,
  `Parameter`, and a label array's `Subscripts`. Contextual declarations
  as the review settled them: labels, label arrays (PART(1):, an integer
  constant subscript, BADLABELSUB, DUPLABELELEM, LABELSUB on a PROCEDURE or
  FORMAT statement; the "label array" NOTIMPL is gone), entry constants
  (a procedure's name and its ENTRY labels in the block around it,
  EXTERNAL for an external procedure's, `entryConstants`; a DECLARE of an
  internal procedure's name is ENTRYDECL and gives way to the procedure;
  `DECLARE P ENTRY` outside the procedures is the external procedure P
  again), SYSIN and SYSPRINT in a FILE option (`fileOption`; FILEUNDECL,
  NOTFILE; `PUT FILE(SYSPRINT)` now compiles, the default file named), and
  built-ins before arguments (`builtins.go`, the 1983 manual's Table 19-1
  and 19.2's names and Table 16-5's and RESIGNAL's subroutines; declared in
  the external procedure's block, so a later bare `DATE` is the built-in
  too, as IBM's rule has it). `DECLARE X BUILTIN` must name a built-in
  (NOTBUILTIN) and take no other attribute (ATTRCONFLICT). A name called
  or given arguments without a declaration is an error (UNDECLCALL,
  UNDECLAPPLY: 13.2), as are calling what isn't an entry (NOTENTRY), a
  built-in function by CALL (BUILTINFUNC), a built-in subroutine in an
  expression (BUILTINCALL), and a scalar with subscripts (NOTARRAY); an
  undeclared BASED pointer is NOPOINTER. Declarations outside every
  procedure are the file block's: AUTOMATIC there is OUTSIDEAUTO (11.1.4),
  any other variable NOTIMPL until subtask 9 lays out STATIC storage.
  The EXTERNAL table (`analyzer.externals`) holds each EXTERNAL name's
  first declaration (written EXTERNAL, or an entry or file constant without
  INTERNAL, `isExternal`); a later one of another kind is EXTDIFFER. Their
  agreement in full needs completed sets: moved to subtask 5. A parameter
  is entered in its procedure's block (`parameters`); one never declared is
  FIXED BINARY(31) with PARAMIMPLICIT (11.1.1's default, unconfirmed for
  parameters), and a parameter that is a label or entry NOTPARAM.
  Qualified member names wait for the structures of subtask 7. The dump
  shows the file block, each block nested in its parent, and each name's
  class and marks; `sema/testdata/scope.pli` holds every rule.
- **2026-11-30:** Subtask 5, completion and conflicts (`sema/complete.go`).
  A block's declared names are settled once the whole tree is built and
  each procedure's parameters are marked (`settleTree`, outer blocks before
  inner, so an EXTERNAL name's first declaration is the first written):
  `Symbol.Declared` is the set as merged, `Symbol.Attributes` its completed
  copy. Completing a set is two steps. First the conflict table,
  `attrRules`, a row per rule the manual states, each citing its section,
  of two kinds: `conflicts` (EXTERNAL with AUTOMATIC, BASED, CONTROLLED,
  DEFINED; BASED, CONTROLLED, and DEFINED each with EXTERNAL, GLOBALDEF,
  GLOBALREF, INITIAL, READONLY, VALUE; INITIAL with ENTRY, FILE, LABEL;
  INTERNAL with GLOBALDEF or GLOBALREF; PRINT with RECORD, INPUT, UPDATE;
  STREAM with KEYED, DIRECT, SEQUENTIAL, UPDATE) and `needs` (VARYING
  CHARACTER, ALIGNED BIT, RETURNS and OPTIONS ENTRY, VARIABLE ENTRY, FILE,
  or LABEL, ANY a parameter or a descriptor, POSITION DEFINED, VALUE
  GLOBALREF outside descriptors, each file description word FILE, READONLY
  STATIC after completion), with the pseudo-words `parameter` (13.1.8.1's
  list) and `descriptor` (no storage class, scope, INITIAL, READONLY, or
  BUILTIN). Two words are `ATTRCONFLICT` at the later; a word a parameter or
  descriptor can't have the new `ATTRNOTHERE`, a word without its
  companion `ATTRNEEDS`. A returns descriptor can't be an array, a
  structure, or AREA (13.1.7). Then `complete`, whose comment is Table 8-1:
  FIXED and BINARY filled in, the precision defaulted (31, 24, 10, 7) or
  checked against 8.2.5's ranges (FLOAT BINARY to 113, FLOAT DECIMAL to
  34; a scale factor from -31 to p for binary, 0 to p for decimal, none for
  FLOAT: `BADSCALE`, `FLOATSCALE`), into `Digits` and `Factor`; a string's
  length 1 by default, a constant expression folded (`integerConstant`: +,
  -, * of integer constants, so `CHAR(2*5)` now compiles), `*` only for a
  parameter or a descriptor (`STAREXTENT`), any other expression a
  `RunTimeExtent` (Phase 125's), refused for STATIC and for parameters and
  descriptors (`EXTENTCONST`); no data type is FIXED BINARY(31) with
  `DEFAULTED`, whose text now says "no data type" (`DECLARE X STATIC;` is
  one, as A.5 read 11.1.1); LABEL implies VARIABLE; the storage class
  `ParameterStorage` for a parameter, `ConstantStorage` for ENTRY and FILE
  without VARIABLE, STATIC for EXTERNAL, GLOBALDEF, GLOBALREF, and outside
  every procedure, else AUTOMATIC; the scope EXTERNAL for constants and
  GLOBALDEF and GLOBALREF, else INTERNAL. A set found wrong at either step
  comes back as written, `Broken`, never half completed. `agreeExternals`
  compares each later declaration of an EXTERNAL name with the first that
  has a completed set, by `dataKey` (dimensions with a lower bound of 1
  written out, the data type, extents, VARYING, ALIGNED, RETURNS, OPTIONS;
  never the storage class), `EXTDISAGREE`, and its INITIAL items as text,
  `EXTINITIAL` (9.4's rule for EXTERNAL STATIC INITIAL, applied to any
  declaration with INITIAL; comparing the text, not the values, is a
  simplification). Unconfirmed choices: a descriptor with no data type is
  FIXED BINARY(31) without a warning; GLOBALDEF and EXTERNAL declarations
  of one name are held to agree like any other. Structures' rules (a data
  type on a structure name, a member's storage class, INITIAL on a
  structure) wait for subtask 7. The dump shows each declared name the
  subset doesn't compile with its completed set in brackets;
  `sema/testdata/complete.pli` holds every default, range, rule, and the
  agreement.
- **2026-11-30:** Subtask 6, arrays (`sema/arrays.go`, `ir/lowerarray.go`).
  A set's dimensions are completed with it (`completeBounds`, after the
  storage class): at most 8 (`TOOMANYDIMS`); `*` only for a parameter or a
  descriptor (`STARBOUNDS`), and then in every dimension (`STARALL`, also
  for `*` inside a bound pair); each bound an integer (`BADBOUND` for a
  string or a fraction), the lower 1 if not written and no greater than the
  upper (`BOUNDORDER`: A.6's reading of "less than", unconfirmed), a
  constant expression folded by `integerConstant`; a bound the program
  computes marks the set `RunTimeBounds`, refused for STATIC (`BOUNDCONST`;
  DIVIDE in a STATIC bound is NOTIMPL, since this phase doesn't fold it),
  for parameters and descriptors (`BOUNDCONST`, "integer constants or *"),
  and for AUTOMATIC and DEFINED when it uses a variable or entry of the
  array's own block other than a parameter (`BOUNDLOCAL`); an AUTOMATIC
  one is then NOTIMPL for Phase 125, a BASED, CONTROLLED, or DEFINED one
  NOTIMPL by its storage class. `Attributes.Bounds` is the completed
  dimensions (`Bound`: constants, or the expressions, or `Star`), and a
  completed set prints them with every lower bound, `(1:10)`. A variable
  with constant bounds gets `Symbol.Array` (`newArray`): `Strides`,
  row-major, the rightmost the element's size; `Origin`, the virtual
  origin, −Σ lᵢ·strideᵢ; `Count`; a variable past 2³¹−1 bytes is
  `ARRAYBIG`. `Symbol.Type` is the elements' type and `Symbol.Size()` the
  whole; the frame lays an array out by its elements' alignment. INITIAL of
  an array is NOTIMPL until subtask 8.
  References: `A(I, J)` is the new `sema.Elem` (`element`): as many
  subscripts as dimensions (`SUBSCRIPTS`), each FIXED made binary (another
  type NOTIMPL until Phase 124's conversions), a constant one checked
  against its bounds (`SUBRANGE`, an error: *govax*, unconfirmed; with no
  `/CHECK` a VAX-11 PL/I program's out-of-range subscript is undefined),
  `*` `LEFTOUT` (IBM's cross section). A whole array is a `Ref` only where
  `aggregate` reads one, an assignment's value and a PUT LIST item, and as
  a target; anywhere else `ARRAYSCALAR` (10.1.4: "the arithmetic
  operators ... cannot have arrays as operands"), as a DO's control
  variable too. `Assign.Targets` are now expressions, `Ref`s and `Elem`s;
  an array given an array must have its type and bounds (`ARRAYASSIGN`);
  an element as a DO's control variable is NOTIMPL. Lowering: `ir.Mem`
  has an `Index` (a longword counting elements from the virtual origin)
  and a `Scale` (the element's size); `elemMem` folds constant subscripts
  into the offset and sums the others times their strides in elements
  into the index, or, when the origin's displacement wouldn't fit a
  longword, subtracts each lower bound first. A whole array given a scalar
  or written by PUT LIST is a loop over its elements (`eachElement`, a
  Control slot counting them, `$E`); a scalar value for several targets or
  a whole array is computed once (`holdValue`: a constant or a scalar
  variable as it is, an element or a computed value into a temporary,
  12.1); an array from another of its type and bounds is one `Move` of its
  storage. `Check` checks an indexed place's index rather than its offset.
  The code generator (`place`): the index computed into a register and the
  VAX's indexed mode, `MOVW #5,ARRAYS.A-2(FP)[R0]`, when the element is the
  operand's size; otherwise the index made bytes (`MULL2 #3,R0`) for a
  byte operand (MOVC3, CMPC3), or the address taken (`MOVAB ...[R0],R0`,
  then `(R0)`); an element's address by MOVAW, MOVAL, or MOVAQ (and PUSHAx)
  for an element of 2, 4, or 8 bytes. An indexed `Load` needs a register
  in Sethi–Ullman's count, a value stored into an element is fitted to one
  register fewer (`fitIn`, `fitMem`), and a short move of an element goes
  through its address in a register. A whole array's copy past 65,535
  bytes is MOVC3s of 65,535 (`longMove`). Goldens: `sema/testdata/arrays.pli`
  (every rule), `ir` and `codegen`'s `arrays.pli`; `testdata/pli/arrays.pli`
  runs in both loaders (`pliPagingPrograms`), its output worked from
  Phase 120's LIST layout rules.
- **2026-11-30:** Subtask 7, structures (`sema/structures.go`,
  `sema/refs.go`, `ir/lowerstruct.go`). A DECLARE statement is read a name
  at a time once its factored lists are expanded (`declareStmt`, `declOne`),
  the level numbers making a tree: level 1 a major structure, each later
  name with a higher level a member of the nearest one before it with a
  lower level (`NOLEVELONE` with none open, `LEVELBIG` past 32767); a name
  without a level, or with level 1, ends the structure. Every name of a
  structure is a `Symbol` with a `Member` (its major structure, parent,
  members, level and logical depth, how many of its dimensions are its own,
  and once laid out its offset and size in bits, `Unaligned`, `Union`); the
  major structure is a name of its block, members are kept apart in
  `Block.members`, a list per name. Two members of one structure with the
  same name are `DUPMEMBER` (*govax*: they could never be told apart).
  LIKE is expanded once every block's declarations are read
  (`expandLikes`), so it may name a structure declared later; a structure
  with LIKE of its own is expanded first; the copies are new symbols with
  copies of the original sets, their levels relative to the LIKE name's.
  Its errors: `LIKEREF` (subscripts), `LIKEUNDECL`, `LIKENOTSTRUCT`,
  `LIKECYCLE` (through other LIKEs or to a structure around the name),
  `LIKEMEMBERS` (*govax*, IBM's rule: no members of its own), `LIKEREFER`
  (10.2.2.2); LIKE or UNION on a name without a level is `LIKELEVEL` or
  `UNIONSCALAR`. LIKE copies the members, not the named structure's own
  UNION (*unconfirmed*: 10.2.2.1 says only "member declarations").
  Completing (`settleStructure`, `settleNode`): 10.2.1's attribute rules
  first, a table each (`structureWords`, `majorOnly`, `memberBarred`):
  a structure has no data type or INITIAL, a minor structure no storage
  class or scope (`STRUCTATTR`), a member none of 10.2.1's list plus
  INTERNAL (*govax*) (`MEMBERATTR`), UNION only on a structure
  (`UNIONSCALAR`), at most 15 logical levels (`DEEPSTRUCT`). Then each set
  is completed, a member's with its major structure's storage class and
  scope (so a STATIC structure's members must have constant extents), then
  taken out again; `Attributes.Structure` keeps Table 8-1's data type off a
  structure's name (a level-2 base member with no data type is DEFAULTED,
  as any name is); a member's ENTRY or FILE is VARIABLE (IBM's rule). A
  level-1 name with no members is a plain variable (IBM's reading;
  *unconfirmed*). Of a major structure's words only AUTOMATIC, LIKE, and
  UNION compile; the rest are NOTIMPL (STATIC is subtask 9's).
  Layout (`layoutStructure`): sizes in bits for every type (`storageBits`,
  A.8's table; `pictureLength` counts a picture's characters; an AREA
  without a constant size, a run-time extent, or a set reported wrong
  leaves the structure without a layout, quietly), members packed (A.8):
  each at the next byte, an unaligned BIT member at the next bit, a union's
  each at its start and its size its largest member's; a structure that
  isn't all unaligned bits takes whole bytes. Offsets count from the major
  structure's (element's) start. Each name with dimensions, its own or
  inherited, gets an `Array` whose inherited dimensions come first with
  their structures' element strides (10.2.4; `TOOMANYDIMS` past 8 in all),
  its origin counted from the name's first element; a name whose places
  aren't whole bytes is an unaligned bit string (its BIT attribute already
  NOTIMPL) and stays broken. A structure's `Type` is the new `Structure`
  kind, its length the element's bytes, aligned to a longword in the frame
  (A.8), whose layout now rounds each place to its alignment. INITIAL on a
  scalar member is read as any variable's and assigned at entry; on a
  member that is an array it is NOTIMPL until subtask 8.
  References (`refs.go`): `flatten` lays out a reference of names, periods,
  and subscripts; `Block.Resolve` finds the nearest block declaring a name
  it may mean (its names in order, intermediate ones left out), a complete
  qualification winning over partial ones, a block's own name over its
  members for a single name; two left is `AMBIGUOUS`, none `NOMEMBER` (or,
  for one name, the implicit declaration as before). `find` and `lookup`
  go through it, so an unqualified member name works everywhere a variable
  does. Subscripts are taken in order wherever written (10.2.4), as many as
  the member's dimensions, inherited first (`SUBSCRIPTS`; `SUBLISTS` for
  `A(1)(2)`). A whole structure, like a whole array, stands only as an
  assignment's target or value and as a PUT LIST item (`STRUCTSCALAR`
  elsewhere, as a DO's control variable too). A structure, or an element of
  an array of them, is assigned one identical to it (10.2.3: `shapeKey`,
  each member's own dimensions and type, a union marked, names not
  compared; `STRUCTASSIGN`), or a scalar, converted to every base member's
  type (A.9); a whole member of an array of structures is an unconnected
  array (10.2.4.2) and can't be assigned (`UNCONNECTED`), only written.
  EXTERNAL structures agree by their members too (`symbolKey`). Repeated
  messages at one place are reported once (`analyzer.reported`), so a
  member copied by LIKE doesn't repeat its original's.
  Lowering: a member's place is its major structure's slot at its offset
  (`varMem`); `elemMem` counts its index in bytes (Scale 1) when a stride
  isn't a whole number of elements, as a member of an array of structures'
  isn't. A structure from an identical one is one `Move`; given a scalar or
  written by PUT LIST it is walked (`eachScalar`, `walk`): a loop per
  dimension, its index a count of bytes, then each member at its offset
  with its own dimensions; PUT LIST writes an array of structures a
  structure at a time, member by member (*govax*'s reading of 17.1.2.1).
  A plain array (and a member array in one block of storage) keeps
  subtask 6's loops. Goldens: `sema/testdata/structures.pli` (the manual's
  examples, layout, LIKE, UNION, every reference form) and
  `structerrors.pli` (every rule), `ir` and `codegen`'s `structs.pli`;
  `testdata/pli/structs.pli` runs in both loaders, its output worked from
  Phase 120's LIST layout and right the first time.
- **2026-11-30:** Subtask 8, INITIAL and `%REPLACE`.
  **`%REPLACE`** is the new `internal/pli/prep` (`Process`), between the
  lexer and the parser, as A.7 and the review placed it: the source pass
  now lets `%REPLACE` through (its NOTIMPL gone; every other `%` statement
  still NOTIMPL there), the lexer gives `%` its token, and prep takes each
  `%REPLACE name BY constant;` out of the stream and, from there to the
  compilation's end, puts the constant's token in place of each identifier
  token spelled `name` (a qualified name's parts and a declaration's name
  too; a later `%REPLACE` of the name replaces it from there on). The
  token keeps the use's `Pos`, `Start`, and `End` and records its
  `%REPLACE`'s place in the new `lex.Token.From` (the token dump shows
  it). The value is a number, a float, a string (a replicated one is one
  token), or a bit string; a signed number is put in parentheses, `( - 5
  )`, so it stays one operand (*govax*, unconfirmed: A.7 said only "two
  tokens"; without the parentheses `LOW ** 2` would be -25). Its messages
  are the new `REPLFORM` (any other form, at the `%`; the statement is
  dropped through its semicolon) and `REPLKEYWORD` (prep's `keywords`:
  Table 7-2's statement words, Table 7-3's attribute words in every
  spelling, held to sema's `attributeWords` by `TestReplaceKeywords`, and
  the statements' option words). A `%` followed by another keyword, which
  the source pass reported, is dropped through its semicolon, so the
  parser no longer reports it again; a `%` with no keyword is left for
  the parser. The driver and the sema, ir, and codegen tests run prep.
  Goldens: `prep/testdata/replace.pli`; `TestReplace` and
  `TestReplacedPlace`.
  **INITIAL** (`sema/initial.go`): `Symbol.Initial` is now a list of
  `InitItem`s, each item's iteration factors multiplied out (`(2)(3)0` is
  six elements; constants into `Count`, any other kept in `Factors`, a
  FIXED value made binary, negative `INITFACTOR`, another type NOTIMPL as a
  subscript's is), its value converted to the variable's type, or `*`
  (`Value` nil). Arrays and members that are arrays (by their own
  dimensions or inherited ones) now take lists, their elements in
  row-major order (10.1.3); the "INITIAL of an array" NOTIMPL is gone. A
  list of constant counts giving more values than there are elements is
  `TOOMANYINIT` for a scalar, the new `INITCOUNT` for an array; one with a
  computed factor stops at the last element (10.1.3 says VAX-11 PL/I
  checks only at run time; govax stops quietly, unconfirmed). A STATIC
  variable's values and factors must be constants (`INITSTATIC`; checked
  now, reached once subtask 9 compiles STATIC). The old NOTIMPLs for a
  factor and a value that isn't a constant are gone: an item may be any
  scalar expression, but may not use a variable or function of the
  variable's own block other than a parameter (`INITLOCAL`, 11.1.5),
  checked for every name an INITIAL list resolves (`initialUse`, from
  `resolve` and from `lookup`'s implicit declaration, so an undeclared
  name in a list is IMPLICIT and INITLOCAL). The analyzer's `constant`
  flag is `initialOf`, the variable being read; the list is read in its
  block with `outer` its external procedure's (`externalOf`), which
  `lookup` needed. Unchecked here: INITIAL on a member of a BASED,
  CONTROLLED, or DEFINED structure (11.1.5's third rule), since such
  structures are NOTIMPL until Phase 126.
  Lowering (`ir/lowerinitial.go`): the list at entry, in declaration
  order as before. While every count so far is a constant the elements
  are known: an item of one element a store at its place
  (`elementNumbered`), a run a loop (`eachElement`) over its elements,
  the value computed once (`holdValue`). An item with a computed factor
  makes the element number a Control slot from there on, and each item
  then a loop while its count lasts and elements remain (`computedRun`).
  `elementAt` places an element by number: in one block of storage the
  run's first element folded into the offset and the number an element
  index; in a member of an array of structures, not one after another,
  the number taken apart by DIVL into subscripts (`modulo`) and the index
  in bytes. Computed factors can't be reached from a program yet (an
  item may use only another block's variables, which come with subtask
  9's file-block STATIC variables and Phase 125's nested blocks), so
  `TestComputedFactors` makes analyzed factors computed and holds the code
  to `ir/testdata/computed.ir`; it found a scalar's element placed
  through its missing Array, fixed. Subtask 9 should run a program that
  reaches it. Goldens: `sema/testdata/initial.pli` (every rule; its
  NOTIMPL cases moved out of `notimpl.pli`), `ir` and `codegen`'s
  `initial.pli`; `testdata/pli/initial.pli` runs in both loaders, its
  output worked from PLI-MANUAL.md's LIST layout (by a small script, checked
  against `arrays.out`) and right the first time. Docs: PLI-MANUAL.md's section
  4 (`%REPLACE`) and section 2's list, PLI-INTERNALS.md's "The
  preprocessor's place", the corpus README.
- **2026-11-30:** Subtask 9, storage of every class (`sema/storage.go`,
  `ir/statics.go`, `codegen/statics.go`). Every variable has a home,
  `Symbol.Home` from its completed set (a member's from its major
  structure's): the frame (AUTOMATIC), `StaticHome` (INTERNAL STATIC,
  `$DATA`), `ReadOnlyHome` (INTERNAL STATIC READONLY, `$PDATA`),
  `ExternalHome` (a section of the variable's name), `GlobalDefHome`
  (`$DATA`, `$PDATA` if READONLY, or GLOBALDEF's section), `GlobalRefHome`,
  and `ValueHome` (VALUE: no storage); `Symbol.Psect` names the section,
  and the dump shows the home in place of a frame offset. STATIC,
  INTERNAL, EXTERNAL, GLOBALDEF, GLOBALREF, READONLY, and VALUE now
  compile (`subsetWords`), and a major structure's STATIC, INTERNAL, and
  EXTERNAL (10.2.1 allows a structure no other: GLOBALDEF, GLOBALREF,
  READONLY, and VALUE stay STRUCTATTR); declarations outside every
  procedure are STATIC variables (their NOTIMPL gone), AUTOMATIC there
  still OUTSIDEAUTO. Only frame variables are in the frame (`layout`).
  The User's Guide settled three rules the subtask needed (its chapter 15,
  read in the OCR; the PDF has only the odd pages, so 15-2 and 15-4 are
  lost): GLOBALREF conflicts with INITIAL (15.1.1, a new row of
  `attrRules`); VALUE goes with GLOBALDEF too, not only GLOBALREF
  (15.2.2's example, `TEMP GLOBALDEF FIXED VALUE INITIAL(10)`; the row
  now "needs GLOBALREF or GLOBALDEF"), and every declaration of the name
  must have it (15.2.2's item 4: VALUE joins `dataKey`, so EXTDISAGREE);
  and a VALUE variable may initialize a STATIC one of its own type
  (15.2.2: `ABC FIXED STATIC INIT(TEMP)`; `sameValueSymbol`, written
  `.LONG TEMP`). govax's rules where the manuals give none
  (*unconfirmed*): a VALUE variable must be a FIXED BINARY scalar
  (`VALUEFORM`; its value is a global symbol's), a GLOBALDEF VALUE one
  must have one constant INITIAL value, the symbol's (`VALUEINIT`, not
  reported again after the list's own error), assigning to a VALUE or
  READONLY variable is `NOTWRITABLE` (in `target`, so a DO's control
  variable too), and two GLOBALDEF declarations of one name in a
  compilation are `GLOBALTWICE` (15.1.1 says one in a program). A member
  of a STATIC structure is STATIC for INITIAL's rules (`initial` asked
  the member's own set, which has no storage class: fixed).
  Lowering (`ir/statics.go`): `newStatics` makes a `Static` per STATIC
  variable of the file block and each procedure, an INTERNAL one per
  declaration and an EXTERNAL, GLOBALDEF, or GLOBALREF one per name
  (later declarations share the first's); a GLOBALDEF VALUE variable is a
  `GlobalValue`, and each GLOBALREF name (VALUE or not) one of
  `Program.Externals`. A Static's INITIAL values are `Piece`s at their
  offsets (`initialPieces`: a variable's list, or each member's, element
  by element in row-major order by `elementOffset`, `*` leaving a gap): a
  number of the element's size, a text, or a VALUE symbol. `Mem.Static`
  is a place in one; `varMem` finds it, so arrays, members, and every
  statement reach statics as they reach slots (`elemMem`'s check of a
  displacement's range is now the frame's only). A VALUE variable's
  reference is `ir.Symbolic`, the symbol as an immediate (`symbolic`, in
  `long`, `valueAt`, `holdValue`, and PUT's `item`, which computes it into
  a temporary). `Routine.Statics` are a block's own, for its map. STATIC
  INITIAL is data, never entry code; the file block's STATIC variables
  now let an AUTOMATIC INITIAL list use a computed factor, so the code
  `TestComputedFactors` checks is reached by a program
  (`testdata/pli/statics.pli`).
  The code generator (`codegen/statics.go`): `writeStatics` writes the
  GLOBALDEF VALUE symbols (`LIMIT == 1000`), a `.EXTRN` per GLOBALREF
  name, then each section in the order first used, its variables in
  declaration order each on its boundary (`.ALIGN`), labeled, its pieces
  written (`.LONG 1[3]` for a run of one value, `.ASCII`, `.LONG TEMP`,
  `.BLKB` for the gaps and the rest). Sections as A.8 and the review
  settled: `$DATA` PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT; `$PDATA` as
  before; an EXTERNAL one NAME,PIC,OVR,REL,GBL,SHR,NOEXE,RD,WRT (NOWRT if
  READONLY); a named GLOBALDEF one CON rather than OVR; all LONG. Symbols:
  INTERNAL `BLOCK.NAME` (`$$FILE.NAME` outside every procedure, *govax*'s
  prefix, `ir.FilePrefix`), EXTERNAL `NAME.$BASE` at its section's start
  (local: the section is what modules share, as FORTRAN's COMMON
  `$BASE`), GLOBALDEF `NAME::`, GLOBALREF `G^NAME` (`staticPlace`);
  `#NAME` for a `Symbolic`. Its `$PDATA` comes first, the routines' data
  after it, still aligned. Pieces that overlap (INITIAL on two members of
  a union) are settled by bytes, the later winning as the entry code of
  an AUTOMATIC one would leave them (`settled`; *govax*). The storage
  map: a map of the variables outside every procedure
  (`writeOutsideMap`), and in each routine's, after its slots, a row per
  STATIC variable with its home and symbol; a structure's members under
  it, indented by depth, with their places (`memberRows`, `+5`, `+1.3`),
  for frame structures too, which changed `initial.mar` and
  `structs.mar`. govax's MACRO took every form first (`#SS$_NORMAL`,
  `G^X+4`, `G^X[R0]`, `.EXTRN`, `X::`, `==`, `.LONG X`, `.LONG 5[3]`).
  Goldens: `sema/testdata/storage.pli` (every home and rule; the homes
  changed `complete`, `scope`, `notimpl`, and `structerrors`), `ir` and
  `codegen`'s `statics.pli`; `testdata/pli/statics.pli` runs in both
  loaders, LINK finding `SS$_NORMAL` in the system's symbols, its output
  worked from PLI-MANUAL.md's LIST layout (one line of the hand-worked file was
  wrong, FIXED BINARY(15)'s width, 9: fixed in the expected file, not the
  compiler). EXTERNAL variables shared between two compilations are
  subtask 10's `testdata/pli/modules`. Docs: PLI-MANUAL.md's section 2 list,
  section 13's STATIC sections and map, and section 17's sections and
  VALUE entries; the corpus README.
- **2026-11-30:** Subtask 10, end to end. Two programs join
  `testdata/pli`, both run in both loaders: `stock.pli`, a report on a
  STATIC table of parts declared outside the procedure (an array of
  structures three levels deep, its INITIAL values in the image), sorted by
  exchanging whole structures, with a factored declaration nested in another
  and a substructure given a scalar; and `calendar.pli`, calendar
  arithmetic on READONLY and STATIC tables (day names with a lower bound of
  0, months as structures, Gauss's rule for the weekday a year begins on,
  leap years, a tally, a day of the year). The new corpus form
  `testdata/pli/modules` (`TestPLIModules`, `internal/console/
  pliprograms_test.go`, as FORTRAN's `TestFortranModules`: each `.pli` file
  of a directory a compilation of its own, linked once per line of
  `links.txt`) has `shared`: a main program and two modules of data alone,
  sharing an EXTERNAL structure whose INITIAL values one module gives, an
  EXTERNAL variable another gives and one only the main program declares, a
  GLOBALDEF VALUE symbol, a GLOBALDEF variable, and a READONLY GLOBALDEF one,
  linked in three orders (the overlaid sections' empty contributions never
  hide the values, whichever comes first). Each expected output was worked
  by a small script of A.5's LIST layout, and all three programs ran right
  the first time they compiled.
  Writing them found two things. LIKE copies a member's INITIAL list with
  its other attributes (10.2.2.1, "copies the member declarations"; IBM's
  manual says the same of every member attribute), so a structure LIKE an
  initialized array of structures gets lists too long for its undimensioned
  members, TOOMANYINIT: the compiler is right, and `stock.pli` declares its
  spare structure by hand (worth a line in PLI-MANUAL.md's declarations chapter,
  subtask 11). And a major structure whose name clashed (ENTRYDECL, DUPDECL)
  left each of its members a NOLEVELONE of its own; `declOne` now leaves the
  structure being declared empty but not nil, so its members are passed over
  (`sema/structures.go`; `sema/testdata/structerrors.pli`'s new first
  declaration, a structure named for the procedure). Unchanged by choice: in
  one compilation an EXTERNAL name's declarations must all have the same
  INITIAL values (EXTINITIAL, 9.4), so `A+B` with the values only in B is an
  error; separate compilations are the way to give them in one module.
- **2026-11-30:** Subtask 11, the close-out. PLI-MANUAL.md's chapter 5 written
  (an example, GRADES.PLI, run on govax; DECLARE and its abbreviations,
  factoring, Table 8-1's defaults, conflicts with a compilation's
  messages; blocks and scope; arrays; structures, LIKE and its INITIAL
  lists, UNION, layout; INITIAL; storage classes, sizes, and sharing
  between compilations), with section 17's new entries (packed
  structures, bounds, SUBRANGE, structures' names, LIKE, INITIAL, EXTERNAL
  agreement, undeclared parameters, contextual declarations) and chapter
  2's list pointing to it. At the author's direction PLI-MANUAL.md's prose cites
  no phase numbers (the placeholder chapters keep theirs as reminders):
  what isn't compiled is "not yet compiled (`NOTIMPL`)". PLI-INTERNALS.md's
  section 5 follows GRADES.PLI through `%REPLACE`, attribute sets,
  completion, blocks, arrays (virtual origins and indexed mode),
  structures (layout and inherited dimensions), INITIAL, and homes; its
  status note and contents updated. HELP PLI's description of what
  compiles, and `helplib.hlb` rebuilt. Writing the chapter found one
  thing, not a bug: `INITIAL((6) 'XX')` is a replication factor, one
  string of twelve X's, as the 1983 manual's 8.4.5 says, so a string with
  an iteration factor needs its own parentheses, `(6)('XX')`; the chapter
  says so. Phase 121 done.
