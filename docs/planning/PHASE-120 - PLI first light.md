# Phase 120 — PL/I first light: every pass for a small subset

**Status:** done (2026-11-30); "Where things stand", before the progress
log, is the follow-up list. Subtask 1, the survey (Part A, at the end of
this doc, before the progress log), done 2026-11-30: the author accepted
every recommendation of A.9 ("The review", after it). Subtask 2,
`internal/macgen`, done 2026-11-30. Subtask 3, the lexer, done
2026-11-30. Subtask 4, the AST and parser, done 2026-11-30. Subtask 5,
semantic analysis, done 2026-11-30. Subtask 6, the IR and lowering,
done 2026-11-30. Subtask 7, the code generator, done 2026-11-30. Subtask 8,
GOVAX$PLIRTL's stream output, done 2026-11-30. Subtask 9, end to end,
done 2026-11-30. Subtask 10, the close-out, done 2026-11-30. Needs Phase 119 (the PLI command, the
source pass, GOVAX$PLIRTL's pipeline). Part of the PL/I program laid out in
`PHASE-119 - PLI support.md` (Decisions 3, 4, 6–10, 12, 19, 20).

## Goal

A small PL/I program compiles, assembles, links, runs, and prints, with
every pass of the compiler in place for a subset, so later phases widen
a working pipeline rather than build one. The subset:

- an external procedure with `OPTIONS(MAIN)`, ending with `END name;`;
- `DECLARE` of scalar `FIXED BINARY(p)` (p ≤ 31, no scale) and
  `CHARACTER(n)` variables, AUTOMATIC, with `INITIAL` of constants;
- assignment; `+ - * /` on FIXED BINARY with PL/I's result precision
  (and FIXEDOVERFLOW left to the hardware trap, reported by the default
  VMS handler until Phase 127); comparisons; `&`, `|`, `^` on the
  comparison results (BIT(1) values);
- `IF ... THEN ... ELSE`, `DO; ... END;`, `DO WHILE`, `DO i = m TO n [BY k]`;
- `PUT SKIP LIST(...)` and `PUT LIST(...)` of FIXED BINARY values and
  character constants and variables to SYSPRINT (the terminal), in VAX-11
  PL/I's LIST layout as far as the manual shows it;
- `RETURN;` and `STOP;`, `%INCLUDE` of declarations from a file.

## Non-goals

- Any other type, storage class, or statement: each is `%PLIG-E-NOTIMPL`
  naming it, from sema, with the line and column.
- Conditions (Phase 127): an overflow reaches VMS's catch-all.
- Optimization (Phase 131): the code is straightforward and correct.

## What exists

- **Phase 119**: the PLI command and the driver, `diag`, the source pass
  with `%INCLUDE`, GOVAX$PLIRTL's empty pipeline found by RUN and LINK.
- **FORTRAN's codegen** with its MACRO writer and instruction list, which
  this phase moves to `internal/macgen` (subtask 2).

## What must be created

- `internal/macgen` (shared with FORTRAN), `internal/pli/lex`, `ast`,
  `parse`, `sema`, `ir`, and `codegen` for the subset, each with its
  `doc.go`;
- GOVAX$PLIRTL's first real module, `plirtl_stream.mar` (a SYSPRINT
  stream on SYS$OUTPUT, LIST output of FIXED BINARY, FIXED DECIMAL
  constants, and CHARACTER items, SKIP, the exit handler; Part A's A.7),
  beside Phase 119's `plirtl_control.mar` (`PLIG$STOP`; `PLIG$MAIN_RETURN`
  is Phase 127's, "The review");
- the corpus `testdata/pli/` and its runner `TestPLIPrograms`
  (`internal/console/pliprograms_test.go`), sharded with
  `testproc.Parallel` so no subtest passes 30 seconds;
- PLI-INTERNALS.md's section following one program through every pass.

## What must be carried forward

- The invariants every later phase keeps: each `.MAR` assembles with no
  message; each corpus program's output is checked; NOTIMPL, never wrong
  code; FORTRAN's golden files unchanged by `macgen`.
- LIST output's exact layout (tab positions, how numbers are edited) is
  settled here only for FIXED BINARY and character values; Phase 128
  finishes it for every type.

## Design notes

- **Statement classification** (Decision 6): a statement is a label
  prefix list, then either a keyword statement or an assignment; the
  parser tries assignment when the first token is a reference followed
  by `=` or `,` at parenthesis level 0. Its doc comment works
  `IF IF = THEN THEN THEN = ELSE;` through.
- **Block structure from the start**: even with one procedure, the IR has
  a routine per block and a frame for AUTOMATIC variables, so Phase 125
  adds nesting without reshaping the IR.
- **LIST output**: VAX-11 PL/I's PUT LIST writes each item as its
  converted character value followed by a blank (1983 manual, 17.1.2.4;
  the survey settles tab stops and the edit of FIXED BINARY: a value of
  precision p is converted as by the manual's Appendix A, to a string
  of p's decimal length plus sign). Choices the manual doesn't settle
  are recorded as unconfirmed.

## Open questions

- Does PUT LIST to the terminal start a new line before its first item
  without SKIP? *Answered by the survey (A.5.4): no; output goes on at the
  current position, and the file starts with no current line, so the
  first PUT, with SKIP or without, begins line 1 (govax's choice,
  unconfirmed).*
- The exact width of a FIXED BINARY(31) value in LIST output. *Answered
  (A.5.2): 14 characters, its last digit in column 14, from the 1983
  manual's PUTL example measured on the page.*
- Part A's own questions for the review are A.9.

## Subtasks (provisional)

1. **Survey** (done 2026-11-30; accepted by the author, "The review"): the subset's rules in the
   1983 manual (chapters 7, 8.2.1, 12, 14.1, 14.4, 17.1.2.4), the LIST
   layout, and the IR and code shapes, written as this doc's Part A.
2. **`internal/macgen`** (done 2026-11-30): FORTRAN's `Writer`, `Code`, and the peephole
   and branch passes moved out of `internal/fortran`, FORTRAN using them
   from there; every FORTRAN golden file and corpus output unchanged.
3. **The lexer** (`internal/pli/lex`; done 2026-11-30): identifiers, keywords as
   identifiers, numbers of every PL/I form (recognized now, typed later),
   character and bit constants with replication factors, operators
   (including `^=`, `<=`, `||`, `->`), each token's origin.
4. **The AST and parser** (done 2026-11-30) for the subset, with golden dumps; every other
   statement a `PendingStmt` that sema reports as NOTIMPL.
5. **Semantic analysis** (`internal/pli/sema`; done 2026-11-30) for the subset: one block, its symbol table,
   FIXED BINARY and CHARACTER attribute sets, INITIAL, result types.
6. **The IR and lowering** (`internal/pli/ir`; done 2026-11-30): routines, frames, blocks, assignments, the
   loops by the manual's DO rules (14.1.4: the limit and increment
   evaluated once), PUT as GOVAX$PLIRTL calls.
7. **The code generator** (`internal/pli/codegen`; done 2026-11-30): the MACRO file's layout, the storage map,
   source lines as comments, Sethi–Ullman registers, branches through
   `macgen`.
8. **GOVAX$PLIRTL's stream output** and the main procedure's return (done 2026-11-30).
9. **End to end** (done 2026-11-30): `testdata/pli/` and `TestPLIPrograms`, both paging
   modes for a subset, `tools/testtimes` run on it.
10. **Close-out** (done 2026-11-30): PLI-INTERNALS.md's walk through every pass, PLI-MANUAL.md's
    first program, HELP PLI's example.

# Part A — the survey (2026-11-30)

What the subset means, read from the 1983 manual (*Programming in VAX-11
PL/I*, cited by section) with the 1980 User's Guide beside it, and IBM's
manual only where both are silent (PHASE-119's Decision 1; each such use
is marked **IBM**). Then the shapes of the passes, `internal/macgen`'s
boundary, GOVAX$PLIRTL's first entries, and the choices the manuals leave
to govax, each marked *unconfirmed*. A.9 is the questions for the review.

## A.1 Program and statement form

- **The program** (7.1, 7.1.2, 5.1): one external procedure,
  `name: PROCEDURE OPTIONS(MAIN);` (or `PROC`) ... `END [name];`. RUN gives
  control to the procedure with OPTIONS(MAIN). An external procedure without
  it, RETURNS, parameters, and anything before the PROCEDURE statement
  (11.1.4's declarations outside procedures) are NOTIMPL here (Phases 121
  and 125).
- **A statement** (7.2) is an optional label, the body, and `;`. **No
  statement has more than one label** (7.2.1: "No statement can have more
  than one label"), so `A: B: X = 1;` is an error, not two labels. A label
  on a statement other than PROCEDURE and DO is recorded and used by
  nothing yet (GOTO is Phase 125); `END name` checks DO's.
- **END** (14.3): `END [identifier];` ends the most recent unmatched DO or
  PROCEDURE (and BEGIN and SELECT later). The identifier, if given, must be
  that statement's label: VAX-11 PL/I has **no multiple closure**, so a
  mismatch is an error (`%PLIG-E-ENDNAME`), not a way to close several
  groups. The procedure's END ends the program (5.1.1).
- **Declarations aren't executed**: DECLARE may stand anywhere in its block
  and applies to the whole block (11.2), so sema reads every DECLARE before
  it types any statement, as FORTRAN's sema reads its declarations first.
- **Classification by shape** (PHASE-119's Decision 6). After the label,
  a statement is an assignment if it starts with a reference (an
  identifier, in this subset) followed at parenthesis level 0 by `=` or
  `,`; else a keyword statement by its first identifier (`DECLARE`/`DCL`,
  `DO`, `END`, `IF`, `PUT`, `RETURN`, `STOP`, `PROCEDURE`/`PROC`); else a
  `PendingStmt` (every other keyword of Table 7-2, so sema says NOTIMPL with
  the statement's name) or a syntax error. The doc comment works through
  `IF IF = THEN THEN THEN = ELSE; ELSE ELSE = IF;`:
  - `IF IF = ...`: `IF` followed by `IF`, not `=` or `,`, so an IF
    statement; its expression `IF = THEN` stops at the second `THEN`,
    which can't continue an expression, and is the keyword.
  - `THEN = ELSE;` (the THEN action) is an assignment by shape.
  - After an IF's action, `ELSE` is the ELSE clause **unless it is
    followed by `=` or `,`**, when it is an assignment to a variable named
    ELSE, the next statement. `ELSE ELSE = IF;` is the clause, then the
    assignment.
  - After `DO`, `WHILE (` starts a DO WHILE unless the matching `)` is
    followed by `=` (a controlled DO of an element of an array named
    WHILE, Phase 121's); `DO WHILE = 1 TO 5;` is a controlled DO.
  - Inside a DO specification, `TO` and `BY` end an expression in the same
    way: an identifier after a complete operand can't continue it.

## A.2 Declarations in the subset

- **Forms** (11.1.1 to 11.1.3): simple, multiple (`DECLARE A ..., B ...;`),
  and factored (`DECLARE (A, B) FIXED BINARY(15);`, nested, with
  attributes inside and outside the parentheses). All three are cheap in
  the parser and sema and are in the subset; a factored INITIAL applies to
  every name (11.1.5).
- **Attributes**: `FIXED`, `BINARY`/`BIN` (in either order or alone, by
  Table 8-1's defaults: FIXED alone and BINARY alone are FIXED BINARY),
  an optional precision `(p)` with 1 ≤ p ≤ 31 (8.2.1); `CHARACTER`/`CHAR`
  `(n)`, n a constant, 0 ≤ n ≤ 32767 (`CHAR` alone is CHARACTER(1), Table
  8-1); `AUTOMATIC`/`AUTO` (the default); `INITIAL`/`INIT`. A scale factor
  other than 0, DECIMAL, FLOAT, VARYING, BIT, any other storage class, a
  dimension, and every other attribute are NOTIMPL naming the attribute.
- **Storage** (8.2.1): FIXED BINARY(p) is a byte for p ≤ 7, a word for
  p ≤ 15, a longword for p ≤ 31; CHARACTER(n) is n bytes. Both AUTOMATIC,
  in the block's frame (A.6), aligned to their size (characters to a byte).
- **INITIAL** (11.1.5): for an AUTOMATIC scalar "the initial values are
  assigned at block activation", so the entry code assigns them, by the
  rules of assignment (A.3.4). The subset takes one element, a constant,
  a signed constant, a parenthesized constant expression, or a string
  constant with or without a replication factor; references and
  expressions that aren't constant are NOTIMPL (Phase 121).
- **Names with no declaration, or declared with no attributes**
  (11.1.1): "given the default attributes BINARY FIXED (31) AUTOMATIC", and
  "the compiler issues a warning message" (`%PLIG-W-IMPLICIT`, naming the
  name; `%PLIG-W-DEFAULTED` for a DECLARE with no attributes). An
  undeclared name is declared in the external procedure's block. Phase
  121's contextual declaration (labels, files, entries) builds on this.

## A.3 Types and expressions

### A.3.1 The types the subset computes with

| Type | Where it comes from | Representation |
|---|---|---|
| FIXED BINARY(p,0), 1 ≤ p ≤ 31 | variables; every arithmetic result with a binary operand | byte, word, or longword; computed in longwords (A.3.3) |
| FIXED DECIMAL(p,0) | **integer constants** | folded at compile time, never computed at run time |
| CHARACTER(n) | variables, string constants | n bytes |
| BIT(1) | comparisons and `&`, `\|`, `^` of them | a condition, never a stored value |

**Integer constants are FIXED DECIMAL**, not BINARY (8.2.1: "There is no
representation in VAX-11 PL/I for a fixed-point binary constant ...
integer constants are represented as fixed decimal"), of precision their
digit count (8.2.2.1: `5` is FIXED DECIMAL(1,0), `007` is (3,0)). So the
subset has FIXED DECIMAL values even with no DECIMAL variables: `PUT
LIST(5)` writes a FIXED DECIMAL(1) value, four characters wide (A.5.2),
and `2+3` is FIXED DECIMAL(2). Such an expression has only constants, so
sema folds it exactly (`math/big`); a decimal value reaches run time only
as a packed constant in `$PDATA` (A.7), passed to PUT LIST. A constant
with a decimal point or an exponent is lexed (subtask 3) and NOTIMPL in
sema (Phase 123).

### A.3.2 Operators and precedence

Table 12-1 and Table 12-2 (its priorities, low numbers first):

| Priority | Operators | Associativity |
|---|---|---|
| 1 | `**`, prefix `+` `-` `^` | right to left (12.3: "A\*\*B\*\*C ... from right to left") |
| 2 | `*` `/` | left |
| 3 | infix `+` `-` | left |
| 4 | `\|\|` (also `!!`) | left |
| 5 | `>` `<` `=` `^>` `^<` `^=` `>=` `<=` | left |
| 6 | `&` | left |
| 7 | `\|` (also `!`) | left |

Table 7-1 spells OR `|` or `!`, and concatenation `||` or `!!`; the lexer
takes both. `**` and `||` are parsed and NOTIMPL in sema (Phases 123 and
124). 12.3 allows evaluation of a logical expression to stop once its
result is known, so `&` and `|` in a test are short-circuit branches.

### A.3.3 Derived types and precision

12.4.1 gives the **derived type** of mixed operands: BINARY if either is
BINARY, FIXED unless either is FLOAT. So FIXED BINARY with an integer
constant is FIXED BINARY, and two constants are FIXED DECIMAL. **Neither
VAX manual gives the derived precision** of `+ - * /`: the 1983 manual
gives it only for the built-ins (MAX's
`min(31, max(px-qx, py-qy) + max(qx, qy))`, ADD's, DIVIDE's), and the 1980
User's Guide not at all. **IBM** settles it (Decision 1), from its Table
26, "two unscaled FIXED operands under RULES(ANS)" (the ANSI rules, the
standard Subset G is a subset of), with M = 31 the maximum FIXED BINARY
precision and N = 31 the maximum FIXED DECIMAL:

| Operands | `+` `-` | `*` | `/` |
|---|---|---|---|
| FIXED BIN(p1), FIXED BIN(p2) | BIN(min(M, 1+max(p1,p2))) | BIN(min(M, 1+p1+p2)) | BIN(M) |
| FIXED DEC(p1), FIXED BIN(p2) | BIN(min(M, 1+max(r,p2))), r = 1+⌈3.32·p1⌉ | BIN(min(M, 1+r+p2)) | BIN(M) |
| FIXED DEC(p1), FIXED DEC(p2) | DEC(min(N, 1+max(p1,p2))) | DEC(min(N, 1+p1+p2)) | DEC(N, N−p1): **scaled** |

and prefix `-` and `+` keep the operand's type. So `I+1` with I FIXED
BINARY(15) is FIXED BINARY(16) (r = 5), `I*I` is (31), and any operation
with a FIXED BINARY(31) operand is (31). Under RULES(ANS) binary division
of integers is an integer, truncated toward zero, DIVL's rule; a
DEC/DEC division's scaled result is NOTIMPL (Phase 123), even folded.

Precision matters to a program in two places: LIST output's width (A.5.2),
which is the derived precision's, and FIXEDOVERFLOW (A.3.5).

### A.3.4 Assignment and conversion

12.1 and A.1.1: the expression is evaluated, then converted to the
target's type. In the subset:

- FIXED to FIXED BINARY: a value that "exceeds the storage allocated for
  the target" signals FIXEDOVERFLOW (A.1.1's second sentence for binary
  targets: storage, not precision). So a FIXED BINARY(10) variable holds
  1000 without a condition; CVTLW traps on 40000.
- CHARACTER to CHARACTER: "truncated on the right or padded with trailing
  spaces" (12.1), MOVC5 with a blank fill.
- Every conversion between arithmetic and character (A.3.1.1 is
  arithmetic to character; A.1.4 the reverse) is NOTIMPL here, with its
  warning (12.4.3's), until Phase 124. A.3.1.1's rule is still the subset's
  LIST rule, carried out by GOVAX$PLIRTL (A.5.2).
- **Multiple targets** (`A, B = 0;`, 12.1's form, which classification
  must recognize anyway): the expression is evaluated once and assigned to
  each target with its own conversion. Cheap, so in the subset.

### A.3.5 Comparisons and tests

- **Comparisons** (12.2.2) need operands of one family: FIXED with FIXED
  (in the derived type: a constant converted to binary at compile time),
  CHARACTER with CHARACTER (the shorter padded with blanks, CMPC5's fill).
  The result is BIT(1).
- `&`, `|`, `^` take bit strings; in the subset, BIT(1) values from
  comparisons. A BIT(1) value stored or written (`PUT LIST(A<B)`) is
  NOTIMPL until BIT values (Phase 124).
- **A test** (IF, DO WHILE; 14.4, 14.1.2) is true "if any bit of the value
  is 1". The subset's tests are comparisons and their logical
  combinations; an arithmetic or character test needs A.2's conversion to
  bit and is NOTIMPL.

### A.3.6 FIXEDOVERFLOW and division by zero

The entry mask sets IV (PHASE-119's Decision 10), so integer overflow
traps. govax computes every FIXED BINARY expression in longwords
(a byte or word operand sign-extended by CVTBL or CVTWL), which is
exactly right because every derived precision is capped at 31: a result
that leaves 32 bits has more integral digits than the derived type allows
(the overflow a 31-bit precision means), and the hardware traps. A store
into a byte or word target converts with CVTLB/CVTLW, which trap when the
value exceeds the target's storage, A.1.1's rule. Division by zero (DIVL)
traps always. Until Phase 127 both reach VMS's catch-all
(`SS$_INTOVF`, `SS$_INTDIV`), with traceback if the image has it.
*Unconfirmed*: an intermediate result beyond its derived precision but
within 32 bits (BIN(15)+BIN(15) whose sum needs 17 bits) isn't a condition,
since VAX-11 PL/I lacks SIZE and A.1.1 judges binary targets by storage.

## A.4 Control

- **IF** (14.4): `IF test THEN action [ELSE action];`, the action any
  unlabeled statement but DECLARE, FORMAT, PROCEDURE, END, ENTRY, or an
  unlabeled DO-group; an ELSE matches the nearest unmatched IF (the null
  statement, `ELSE;`, settles the rest).
- **Simple DO** (14.1.1): `DO; ... END;`, once.
- **DO WHILE** (14.1.2): the test before each pass.
- **Controlled DO** (14.1.4): `DO v = start TO end [BY step];`, also
  `BY step TO end`, and `DO v = start;` alone (one pass, 14.1.4). The BY
  value is "evaluated once when control first reaches the DO statement";
  the manual says less of TO, so **IBM**'s expansion settles the order
  and the test, with E1, E2, E3 compiler variables of their expressions'
  types:

  ```
       E1 = start;  E2 = end;  E3 = step (1 if no BY);
       v = E1;
  top: if (E3 >= 0 & v > E2) | (E3 < 0 & v < E2) then go to next;
       ... the group ...
       v = v + E3;           /* converted to v's type: FIXEDOVERFLOW */
       go to top;
  next:
  ```

  So the limit and step are evaluated once, the start first; after the
  loop v holds the first value out of range; BY 0 loops while v ≤ E2. A
  constant step's sign is known, and the test is one comparison. The
  control variable is FIXED BINARY in the subset; WHILE and UNTIL clauses
  in a controlled DO, DO UNTIL, REPEAT, and lists of specifications are
  NOTIMPL (Phase 125).
- **RETURN;** (13.1.6) in the main procedure ends the program;
  `RETURN (value)` is NOTIMPL (it needs RETURNS, Phase 125). 5.2: "If the
  main procedure is not declared with the RETURNS option, a value of 1 is
  always returned": R0 = SS$_NORMAL at RET, and the image startup's
  `$EXIT` runs GOVAX$PLIRTL's exit handler (A.7). END of the procedure is
  RETURN.
- **STOP;** (14.8) "terminates the program regardless of the current block
  activation, signals the FINISH condition, and closes all open files":
  a call of `PLIG$STOP` (Phase 119's; FINISH is Phase 127's). 5.2: no
  message after STOP, which SS$_NORMAL gives.

## A.5 PUT LIST to SYSPRINT

### A.5.1 The statement

17.1.2 and 17.1.2.4: `PUT [SKIP[(n)]] LIST (item, ...);` with no FILE or
STRING writes to SYSPRINT, "associated with the default system output file
SYS$OUTPUT". The options may come in any order, but **"the PAGE, LINE, and
SKIP options are always executed, in that order, before any other
output"**, so `PUT LIST(A) SKIP;` skips first. The subset takes SKIP and
SKIP(n) for a constant n ≥ 1 (SKIP(0)'s overprinting, an expression's n,
PAGE, LINE, FILE, STRING, OPTIONS, and `(item DO ...)` are NOTIMPL until
Phase 128), and `PUT SKIP;` with no list (17.1.2.6). An item is a FIXED
BINARY or FIXED DECIMAL expression, or a CHARACTER one.

SYSPRINT's title: 16.2.3 says PL/I first translates the logical name
SYSPRINT, and uses SYS$OUTPUT if there is none (12.1's `$ DEFINE SYSPRINT
TEST.OUT`). The subset opens SYS$OUTPUT always; DEFINE SYSPRINT, with
the print file format (PRN records) on a disk file, is Phase 128's. On
SYS$OUTPUT the records are written as FTNRTL writes its terminal units,
indirect access with FORTRAN carriage control (`rms/ftncc.go`), the path
govax already shows correctly at a terminal and in a procedure's log;
PRN through an indirect stream is less well trodden (only DCL's /OUTPUT
files have it).

### A.5.2 Each item's characters: A.3.1.1

PUT LIST converts each item "to character strings" by the assignment rules
(12.4.3), A.3.1.1 for FIXED values: "If the source value is of type FIXED
BINARY, PL/I first converts it to type FIXED DECIMAL", then a FIXED
DECIMAL(p,0) value becomes a string with "the first two characters ...
spaces", then the sign's place (a minus or a blank), then p digits with
leading zeros blanked but the last. So **a FIXED DECIMAL(p,0) value is
p+3 characters**: `PUT LIST(5)` writes three blanks and `5`.

The binary-to-decimal precision isn't in the VAX manuals ("converted
precision" is used, never defined). **IBM**: n binary digits are
⌈n/3.32⌉ decimal digits, and FIXED BINARY(p) converts to FIXED
DECIMAL(1+⌈p/3.32⌉). **The 1983 manual's own example confirms it**: PUTL
(17.1.2.4, page 291) writes a FIXED BINARY(31) value 2 to a print file,
and measured on the page image (character pitch 21.7 pixels at 300 dpi,
the same for every item on the line) its `2` stands in **column 14**:
FIXED DECIMAL(1+⌈31/3.32⌉) = (11), 11+3 = 14 characters. The widths:

| Item | Converted to | Characters |
|---|---|---|
| FIXED BINARY(1–3) | FIXED DECIMAL(2) | 5 |
| FIXED BINARY(4–6) | (3) | 6 |
| FIXED BINARY(7–9) | (4) | 7 |
| FIXED BINARY(10–13) | (5) | 8 |
| FIXED BINARY(14–16) | (6) | 9 |
| FIXED BINARY(17–19) | (7) | 10 |
| FIXED BINARY(20–23) | (8) | 11 |
| FIXED BINARY(24–26) | (9) | 12 |
| FIXED BINARY(27–29) | (10) | 13 |
| FIXED BINARY(30–31) | (11) | 14 |
| FIXED DECIMAL(p) | itself | p+3 |
| CHARACTER(n) | itself | n (print file: no apostrophes) |

An item's width is its type's, the derived precision of an expression
(A.3.3), never its value's: `PUT LIST(I+1)` with I FIXED BINARY(15) is 9
characters, `PUT LIST(I*I)` 14. A CHARACTER(n) item is all n characters,
trailing blanks too (PUTL's nonprint line shows `'A string  '` for a
CHARACTER(10)).

### A.5.3 Tab stops and line size

17.2.2: SYSPRINT is a print file, whose list items "are separated by tabs
instead of spaces. Tab stops occur at 8-column increments beginning with
column 1" (columns 1, 9, 17, 25, ...), and 17.1.2.4: "separated by enough
spaces to start the new string at a tab boundary". PUTL's print line
confirms it on the page: `2` in column 14 (item 1, columns 1–14), the
FLOAT item's blank in column 17, the picture's `22.33` at column 33, the
string at 41. So an item starts at column 1 of an empty line, or at the
next tab stop.

- *Unconfirmed*: when the line already ends just before a tab stop (an
  item ending in column 16), whether the next starts at 17 or at 25. "Enough
  spaces" reads as at least one; govax's choice is **at least one blank**,
  so 25. Nothing in the manual shows the case.
- **Line size** (17.2.1, 16's LINESIZE): a terminal's width, or 132 for a
  print file elsewhere ("the default line size is 132"). "On output, data
  items may be split across lines." *Unconfirmed* rule: an item that
  doesn't fit in the rest of the line, on a line that isn't empty, starts
  the next line; an item longer than a whole line is split at the line
  size. The terminal's width comes from `$GETDVI` (DVI$_DEVBUFSIZ) on
  SYS$OUTPUT, 132 when it isn't a terminal.

### A.5.4 Lines, SKIP, and when records are written

- **SKIP(n)** (17.1.2.6, 17.2.2): ends the current line and begins a new
  one n lines on, n−1 of them blank.
- **The file's start** (the review's open question): *govax's choice,
  unconfirmed*, the file opens with no current line, so whatever comes
  first, a SKIP or an item, begins line 1, and `PUT SKIP LIST('A');` as a
  program's first output writes `A` with no blank line before it, as a
  user sees VMS's PL/I programs and FORTRAN's begin. A PUT LIST without SKIP
  goes on in the current line (17.2.1: "the exact character position ...
  at which the next output item is written"), so two `PUT LIST`s share a
  line.
- **Records**: a line is a record, written when it ends (at a SKIP, or a
  full line) and at image exit (the exit handler, A.7). 17.2.2's "If the
  print file is a terminal, the output is written to it at the conclusion
  of each PUT statement" (a line left open shown, prompt style) matters
  only to a program that reads the terminal between PUTs, and GET is Phase
  128's; it is deferred there, with FTNRTL's `$` prompt as its model
  (`FTN$$UNIT_PROMPT`).

## A.6 Shapes of the passes

Each a package with a `doc.go` and golden tests (`-update` rewrites them),
as FORTRAN's:

- **`lex`**: a token's kind (identifier, number, string, bit string,
  operator, punctuation), text, value, and source position (a range in
  `source.Text`, so a message points at the line and column). Keywords are
  identifiers (Decision 6). Numbers of every form (8.2.2.1's fixed decimal
  with a point, 8.2.3.1's floating `E` constants, precision kept as the
  digit count); strings with `''` collapsed and a replication factor
  `(3)'AB'` as an attribute of the token; bit strings with `B`, `B1` to
  `B4` (8.4: B2 digits 0–3, B3 octal, B4 hex); operators including `^=`,
  `^<`, `^>`, `<=`, `>=`, `**`, `||`, `!!`, `!`, `->`.
- **`ast`**: a `File` of external procedures, each a `Block` (kind,
  label, options, its statements, nested blocks later) so Phase 125 adds
  nesting without reshaping; statements `Assign` (targets, value),
  `Declare` (declarations, factored ones kept as written), `If`, `Do` (kind:
  simple, while, controlled; its spec; its statements, the END matched by
  the parser), `Put` (options in source order, items), `Return`, `Stop`,
  `Null`, `Pending` (keyword, position); expressions `Name`, `Number`,
  `String`, `BitString`, `Prefix`, `Infix`, and `Call`-shaped `Apply`
  (`X(...)`, sema's to decide later). `Dump` for goldens.
- **`parse`**: recursive descent, A.1's classification, precedence
  climbing by A.3.2's table; an error reports and skips to the statement's
  `;`.
- **`sema`**: a block's symbol table (declared, implicit), each name's
  attribute set completed (A.2), each expression typed (A.3), constants
  folded, statements checked, NOTIMPL with the feature's name at its line
  and column, and the frame laid out. Output: a typed tree.
- **`ir`**: PL/I's own (Decision 8). A `Routine` per block (`Parent` nil
  for an external procedure: the static link has its field from the
  start), its `Frame` of slots (variables, E2/E3 temporaries, descriptor
  and value temporaries) with offsets from FP, `Data` (`$PDATA`: string and
  packed constants, descriptors, PUT control blocks), and basic `Blocks` of
  statements: `Assign` (a place, a value tree, a width), `Move` (text to
  text, with fill), `Call` (a GOVAX$PLIRTL routine and arguments), with
  terminators `Jump`, `Branch` (a condition tree, two targets), and
  `Return`. Value trees: `Const`, `Load`, `Addr`, `Op` (add, sub, mul, div,
  neg), `Convert` (widths), `Cmp`. Conversions explicit; `Check` verifies a
  routine.
- **`codegen`**: a routine's `.ENTRY name,^M<IV,DV,...>` (the registers it
  uses), `SUBL2 #frame,SP`, the INITIAL assignments, then blocks; Sethi–
  Ullman registers in R0–R5 (a call or MOVC5 between saves what it needs),
  every conditional branch a byte branch around a `BRW` as FORTRAN's first
  code was (MACRO doesn't lengthen a branch: correct at any distance;
  `macgen`'s branch pass shortens them under Phase 131's `/OPTIMIZE`).
  Names (PHASE-119's Decision 9): the entry is the procedure's name; an
  AUTOMATIC variable's frame offset is a symbol, `SQUARES.I = -4`, so the
  code reads `MOVL #1,SQUARES.I(FP)`, as FORTRAN's frame cells do; labels
  `SQUARES.$n`; `$PDATA` items `SQUARES.$Kn`. The storage map comment
  before each routine; each source line as a comment before the first
  statement it starts (a statement over several lines: all of them; a
  line already written: not again), from `source.Text.Lines`, depth marks
  for included lines as Phase 119 writes them.

The MACRO for PHASE-119's SQUARES would read, in the subset's shape:

```
        .PSECT  $PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG
SQUARES.$K1:                            ; PUT SKIP LIST's control block
        .LONG   1                       ;  SKIP(1)
SQUARES.$K2:                            ; a FIXED BINARY(31) item's descriptor
        .WORD   4                       ;  length
        .BYTE   DSC$K_DTYPE_L,DSC$K_CLASS_SD
        .LONG   0                       ;  address: set at each use
        .BYTE   31,0                    ;  digits (the precision), scale
        ...
        .PSECT  $CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
SQUARES.I = -4                          ; I        FIXED BINARY(31)
SQUARES.$T1 = -8                        ; I*I      FIXED BINARY(31)
SQUARES.$D1 = -20                       ; an item's descriptor
;      1  SQUARES: PROCEDURE OPTIONS(MAIN);
        .ENTRY  SQUARES,^M<IV,DV>
        SUBL2   #20,SP                  ; the frame
;      3      DO I = 1 TO 5;
        MOVL    #1,SQUARES.I(FP)        ; I = 1
SQUARES.$1:
        CMPL    SQUARES.I(FP),#5        ; past 5?
        BLEQ    SQUARES.$2
        BRW     SQUARES.$3
SQUARES.$2:
;      4          PUT SKIP LIST(I, I*I);
        PUSHAB  SQUARES.$K1
        CALLS   #1,G^PLIG$PUT_BEGIN
        MOVC3   #12,SQUARES.$K2,SQUARES.$D1(FP)
        MOVAB   SQUARES.I(FP),SQUARES.$D1+4(FP)
        PUSHAB  SQUARES.$D1(FP)
        CALLS   #1,G^PLIG$PUT_ITEM
        MULL3   SQUARES.I(FP),SQUARES.I(FP),SQUARES.$T1(FP)
        ...                             ; the same for $T1
        CALLS   #0,G^PLIG$PUT_END
;      5      END;
        ADDL2   #1,SQUARES.I(FP)        ; I = I + 1 (traps on overflow)
        BRW     SQUARES.$1
SQUARES.$3:
;      6  END SQUARES;
        MOVL    #1,R0                   ; SS$_NORMAL (5.2)
        RET
        .END    SQUARES
```

(A frame descriptor is written whole at each use, so a recursive block
can't see another activation's; FORTRAN's Phase 89 rule. MOVC3 clobbers R0
to R5, which the generator knows.)

## A.7 GOVAX$PLIRTL's first entries

Phase 119's names hold: modules `mar/plirtl_*.mar` (not the skeletal
doc's `plig_*`): **`plirtl_stream.mar`** (new) and the existing
`plirtl_control.mar`. The entries, at the next vector offsets, GSMATCH
raised to 1,2:

- **`PLIG$PUT_BEGIN(block)`**: the control block's flags and SKIP count;
  SYSPRINT opened at first use (a FAB and RAB copied from prototypes, as
  FTNRTL's units are, `SYS$OUTPUT` with indirect access and RAT=FTN), an
  exit handler declared then; the SKIP done.
- **`PLIG$PUT_ITEM(descriptor)`**: one LIST item, by its descriptor:
  class SD with dtype B, W, or L and DSC$B_DIGITS the binary precision (a
  FIXED BINARY value), class SD with dtype P and its digits (a packed FIXED
  DECIMAL constant), class S dtype T (CHARACTER). A binary value becomes
  packed by CVTLP at the converted precision (a 32-byte table of A.5.2's
  digits), then one EDITPC pattern makes A.3.1.1's p+3 characters from
  either; then the tab and line rules (A.5.3). Class SD is VMS's
  descriptor for a scaled number with its digits and scale (the calling
  standard's), so Phase 123's scaled values and FIXED DECIMAL variables
  need no new form.
- **`PLIG$PUT_END()`**: nothing to write in the subset (A.5.4); the hook
  for 17.2.2's terminal output in Phase 128.
- **The exit handler** writes a line still open and closes SYSPRINT, at
  RETURN's `$EXIT` and at STOP's alike.

**`PLIG$MAIN_RETURN` isn't needed yet**: with the exit handler, the main
procedure's RETURN is a RET with R0 = 1, and FINISH (the reason for a
return routine) is Phase 127's, which adds it. The skeletal doc listed
it; the survey drops it from this phase (A.9, question 4). No handler at
`0(FP)` either (PHASE-119's sketch's `PLIG$MAIN_HANDLER`): also Phase 127.

The file's state (the line buffer, its length, the column, the line size,
whether a line is open) is GOVAX$PLIRTL's static data, one SYSPRINT; Phase
128 makes it a file control block (Decision 12). No statement context
stack: unlike FTNRTL's, a PUT's state is the file's, so an AST's PUT
between items interleaves only on the same line (Phase 130 revisits).

## A.8 `internal/macgen`'s boundary

What moves out of `internal/fortran` and what stays (subtask 2):

- **Moves**: `codegen/writer.go` whole (`Writer`, `MaxLine`, the columns,
  `SourceLine`/`SourceLineAt`, `printable`, splitting); `codegen/code.go`'s
  `Item`, `ItemKind`, `Code`, `IsConditional`, `Bound` and its operand
  sizes, `Check`, with exported builders for what `routineGen` now calls
  unexported (`instruction`, `label`, `text`); `opt/peephole.go` and
  `opt/branches.go` (the code passes, `Peephole`, `Branches`), with their
  tests (`branches_test.go`, `bounds_test.go`); and the long-name rule of
  `codegen/names.go` (a module's numbered `.$Nn` forms past 31
  characters), which PHASE-119's Decision 9 says PL/I shares.
- **The one coupling to cut**: `Code.Cells` and `Code.Params` are FORTRAN's
  `ir.Cell` and `ir.Param`, read by the branch pass's loop closing
  (`plainVariable`: is it VOLATILE; `overlap`: do two variables share
  bytes, a dummy argument overlapping nothing, the FORTRAN standard's
  rule). In `macgen` they become **language-neutral facts**, a
  `Variable` per operand (volatile; its region, offset, and size; or
  "unknown", overlapping everything), which FORTRAN's `facts()` fills from
  its cells and dummies exactly as the passes read them now. PL/I's
  parameters (Phase 125) will be "unknown": PL/I has no rule that an
  argument overlaps nothing.
- **Stays FORTRAN's**: `facts()`, the namer's common-block bases and host
  names, everything that knows `ir`; `opt.CodePasses` lists the moved
  passes from their new home. `internal/pli/macro.go` gives way to
  `macgen.Writer`, its `SourceLineAt` format being Phase 119's already.
- **The test**: every FORTRAN golden `.mar` (124 files in
  `codegen/testdata`, and the optimizer's) byte for byte unchanged, and
  FORTRAN's corpus and modules run (Decision 4's note).

## A.9 Questions for the review

1. **Derived precision from IBM's RULES(ANS)** (A.3.3): the VAX manuals
   don't give `+ - * /`'s result precision, and LIST output's width
   depends on it. Take IBM's Table 26 (ANSI rules: binary division an
   integer)?
2. **LIST layout choices** (A.5.3, A.5.4): at least one blank before an
   item at a tab stop; an item that doesn't fit starts a new line (split
   only if longer than a line); the file's first output begins line 1 with
   no blank line before it; records written as lines end and at image
   exit, the end-of-PUT terminal flush deferred to Phase 128. Agreed?
3. **SYSPRINT is SYS$OUTPUT with FORTRAN carriage control** for this
   phase (A.5.1), the logical name SYSPRINT and PRN print-file records
   Phase 128's?
4. **`PLIG$MAIN_RETURN` deferred to Phase 127** (A.7): an exit handler
   flushes SYSPRINT, and the main procedure's RETURN is `MOVL #1,R0` and
   RET. Drop it from this phase's deliverables?
5. **Small widenings of the subset**, each cheap and each a form the
   parser must recognize anyway: multiple and factored declarations,
   multiple-target assignment, `PUT SKIP;` alone, SKIP(n) for a constant,
   `DO v = start;` (one pass), and character constants with a replication
   factor. And kept out (NOTIMPL): DO UNTIL, WHILE/UNTIL in a controlled
   DO, `**`, `||`, BIT values stored or written. Agreed?
6. **Implicit declaration** (A.2): an undeclared name is FIXED BINARY(31)
   AUTOMATIC with a warning, as 11.1.1 says, rather than an error?

## The review (2026-11-30)

The author accepted the survey's recommendation on each of A.9's six
questions: IBM's RULES(ANS) precision; the LIST layout choices; SYSPRINT
as SYS$OUTPUT with FORTRAN carriage control; `PLIG$MAIN_RETURN` deferred
to Phase 127 (so it leaves this phase's deliverables); the widened
subset; implicit declaration with a warning.

The author also brought a note on VAX-11 PL/I's constants, checked against
the survey:

- Integer literals FIXED DECIMAL(p,0), packed in ⌊p/2⌋+1 bytes: as A.3.1.
- Decimal constants converted to FIXED BINARY at compile time where they
  meet binary operands, comparisons, and assignments: as planned (an
  immediate operand), the result's precision still the decimal rule's
  (A.3.3: `I+1`, I FIXED BINARY(15), is FIXED BINARY(16)).
- DUMMYARG for a constant passed to a FIXED BINARY parameter: Decision
  10's dummy argument, Phase 125's.
- **`101B` a FIXED BINARY(3) constant**: contrary to the 1983 manual's
  8.2.1 ("There is no representation in VAX-11 PL/I for a fixed-point
  binary constant"), where B follows only a quoted bit string (`'101'B`,
  8.4). The note came from Micro Focus's documentation of its own PL/I
  compiler, not DIGITAL's (the author, 2026-11-30), so it is no VAX-11
  PL/I feature: the lexer reads `101B` as a binary number, so the message
  can name it, and sema reports it as left out for good (Decision 1), an
  error citing 8.2.1, not NOTIMPL.

## Where things stand

Phase 120 is done (2026-11-30). Every pass of the compiler but the
preprocessor and the optimizer is in place for the subset of the Goal: a
main procedure with FIXED BINARY and CHARACTER variables, assignment,
arithmetic and comparisons, IF, the DO forms, PUT LIST and PUT SKIP LIST,
RETURN, STOP, and `%INCLUDE`, compiled to MACRO that assembles with no
message, linked against GOVAX$PLIRTL (`PLIG$PUT_BEGIN`, `PLIG$PUT_ITEM`,
`PLIG$PUT_END`), and run; `internal/macgen` is shared with FORTRAN, whose
output didn't change; the corpus `testdata/pli` runs in both loaders.
PLI-MANUAL.md's chapters 2, 13, and 17 and PLI-INTERNALS.md's section 4 describe
it, and HELP PLI's first example runs SQUARES.

Left for later phases, each named where it belongs (every form past the
subset is `%PLIG-E-NOTIMPL` naming it until then):

- **Phase 121**: declarations outside a procedure (OUTSIDE), INITIAL's
  iteration factors and values that aren't constants, extents that aren't
  constants, every storage class and attribute but AUTOMATIC, arrays and
  structures, `%REPLACE`; INITIAL's leading parenthesis read as a factor
  when an item can follow it (govax's reading, unconfirmed).
- **Phase 122**: the preprocessor, `%INCLUDE` of text library modules.
- **Phase 123**: scale factors, FIXED DECIMAL variables and run-time
  decimal arithmetic, FLOAT, `**`, conversions between arithmetic and
  character values.
- **Phase 124**: `||`, VARYING, BIT values stored or written, PICTURE.
- **Phase 125**: procedures without OPTIONS(MAIN) or with parameters, more
  than one procedure, nested blocks (the IR's `Routine.Parent`), RETURN
  with a value, references with arguments, DO UNTIL, REPEAT, WHILE and
  UNTIL in a controlled DO, lists of specifications, SELECT, LEAVE, GOTO.
- **Phase 127**: PL/I's conditions: FIXEDOVERFLOW, ZERODIVIDE, and the
  rest reach VMS's catch-all until then; `PLIG$MAIN_RETURN` and STOP's
  FINISH ("The review"); condition prefixes. *(Condition prefixes aren't
  part of VAX-11 PL/I: Phase 121's review made them an error, not
  NOTIMPL.)* *(Resolved in Phase 127: the conditions have ON-units; the
  main procedure's END calls PLIG$FINISH, which does what
  PLIG$MAIN_RETURN was to; STOP signals FINISH.)*
- **Phase 128**: every PUT option but SKIP and LIST, SKIP(0) and a count
  that isn't constant, LIST of every type, `PLIG$PUT_END`'s terminal
  flush (17.2.2), files other than SYSPRINT. The layout choices A.5 made
  (at least one blank, the first output on line 1, a too-wide FIXED
  BINARY value written whole, a begun empty line not written at exit) stay
  unconfirmed. *(Resolved in Phase 128: every PUT option, LIST of every
  type, the terminal flush at a PUT's end, and files of every kind; the
  layout choices are still unconfirmed.)*
- **Phase 131**: `/OPTIMIZE`, `macgen`'s branch pass on PL/I's code (one
  branch where one reaches, not round a BRW), and an `/OPTIMIZE` mode in
  `TestPLIPrograms`.
- **Phase 132**: `/DEBUG` and the debugger on PL/I, listings.
- **Phase 137**: the VMS round: the corpus's MACRO files built by VMS's
  MACRO and LINK.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-11-30:** Subtask 1, the survey, written as Part A for the
  author's review. Read the 1983 manual's chapters 7, 8.2, 11.1, 12,
  13.1.6, 14.1 to 14.8, 17.1.2 and 17.2, Appendix A.1 and A.3, and 5.2;
  the 1980 User's Guide has no derived-precision rules either, so IBM's
  Table 26 (RULES(ANS)), its DO expansion, and its 3.32 factor settle
  those (A.3.3, A.4, A.5.2). The LIST width of a FIXED BINARY(31) value,
  the skeletal doc's open question, was measured on the 1983 manual's page
  291 (PUTL's output, rendered at 300 dpi): 14 characters, which IBM's
  conversion predicts, with tab stops at 1, 9, 17, 25, 33, 41 on the same
  line. Integer constants are FIXED DECIMAL (8.2.1), so the subset folds
  decimal constant expressions and passes them to PUT LIST packed (A.3.1,
  A.7). `internal/macgen`'s one coupling to FORTRAN's IR is the branch
  pass's `Code.Cells`/`Params`, to become neutral `Variable` facts (A.8).
  GOVAX$PLIRTL's modules keep Phase 119's `plirtl_` names; the survey
  proposes deferring `PLIG$MAIN_RETURN` to Phase 127 (A.7).
- **2026-11-30:** The author accepted every recommendation of A.9 ("The
  review"), and a note on constants was checked against the survey: all
  agrees but unquoted `101B`, which the 1983 manual says VAX-11 PL/I
  lacks; the note was Micro Focus's PL/I, so `101B` is lexed and refused
  as no part of VAX-11 PL/I (Decision 1), not NOTIMPL. Subtask 1 done.
- **2026-11-30:** Subtask 2, `internal/macgen`, done as A.8 laid out.
  `writer.go` moved whole, with `AddLines` for lines laid out elsewhere
  (FORTRAN's debug table, a routine's source lines for a `Text` item);
  `code.go`'s list with exported builders (`AddInstruction`, `AddLabel`,
  `AddText`); `peephole.go` and `branches.go` with `branches_test.go`,
  `writer_test.go`, and `code_test.go` (the operand bounds). The one
  coupling is cut as A.8 proposed: `Code.Cells` and `Code.Params` are now
  `Code.Variables`, a `macgen.Variable` per operand (`Volatile`, and an
  `Overlap` of `InStorage` with a `Region`, `Offset`, and `Size`, `Apart`,
  or `Unknown`), which FORTRAN's `facts` (still in `codegen/code.go`)
  fills in: a cell `InStorage` in its common block (nil for `$LOCAL`), a
  dummy argument `Apart`, the standard's rule; the branch pass's
  `plainVariable` and `overlap` read only that, and two new cases test an
  `Unknown` limit (no AOBLEQ) and one in another region (AOBLEQ). The
  long-name rule is `macgen.Names`/`RoutineNames` (`Symbol`, `Prefix`,
  `Long`), which FORTRAN's `namer` embeds, keeping the common blocks'
  bases and internal procedures' names. `opt.CodePasses` lists
  `macgen.Peephole` and `macgen.Branches`. One test stayed:
  `opt/bounds_test.go`'s `TestBoundsHold` compiles FORTRAN's corpus to
  hold `Bound` to MACRO, so it is FORTRAN's (macgen's `code_test.go` holds
  the operand forms alone). `internal/pli/macro.go` gave way to
  `macgen.Writer`; PL/I's MACRO files are unchanged but for a comment too
  long for a line, now split at a blank as FORTRAN's are. Every FORTRAN
  golden file is unchanged, and `go test ./...` passes (FORTRAN's corpus,
  modules, DUNGEON's and fcalc's builds, FTNRTL's and fcalc's committed
  images among it).
- **2026-11-30:** Subtask 3, the lexer, `internal/pli/lex`. `Lex` turns the
  source pass's `Text` into `Token`s ending with `EOF`: each a `Kind`, its
  `Text` as written, a `Value` (a name in capitals; a number's text in
  capitals with its `Precision` and `Scale`; a string's characters, doubled
  apostrophes made one; a bit string's bits as 0s and 1s, whatever its
  base), `Start`/`End` in the text, and the `Pos` of its first character.
  Keywords are identifiers (`Token.Is`, `IsAny`). Numbers: fixed decimal
  (`5`, `3.14`, `.5`, `7.`), floating (`2E10`, `32E-8`), and `BinaryNumber`
  for `101B`, which "The review" says sema refuses by name; a sign is never
  part of a number. A number run into a name (`1TO`, `1ELSE`, `2E`) is one
  `Bad` token, reported once (BADNUMBER), which the parser is to take as an
  operand silently. Bit strings: `B` or `B1` to `B4` straight after the
  closing apostrophe; a longer name (`'A'BY`) is a name of its own; the
  first bad digit of a constant is reported (BITDIGIT), past 1,000
  characters BITLONG. A replication factor is part of its string's token
  (`Repeat`, `Replicated`) whenever `(`digits`)` comes just before a string,
  blanks allowed, as 8.4.5's note on INITIAL's iteration factor implies;
  a factor past 32,767 is REPEATBIG (govax's limit, unconfirmed: the
  longest string). Operators longest first (Table 7-1), `!` and `!!` the
  same kinds as `|` and `||`; `%` a token, since the source pass leaves the
  preprocessor statements it reports as NOTIMPL in the text; any other
  character BADCHAR. Identifiers past 31 characters are NAMELONG. `Dump`
  is the golden form (`testdata/*.pli` and `.tokens`, `-update`). The
  driver doesn't run the lexer yet: subtask 4 joins it and the parser to
  `Compile` together, when the compile tests' deliberately odd sources
  (a 200-character name, an escape character) become real programs.
- **2026-11-30:** Subtask 4, the AST and parser, `internal/pli/ast` and
  `internal/pli/parse`, joined with the lexer to `Compile` (a fatal message
  from the source pass skips both, since the text isn't all there; any
  error stops the MACRO file). `ast` is A.6's shapes: a `File` of
  procedures (`Block`, with its label, `Params`, `Options`, `Returns`,
  `Others`, `Body`, `End`) and `Outside`, the statements found outside every
  procedure, for sema to judge (11.1.4's declarations are Phase 121's); a
  `StmtBase` with one label and condition prefixes; `Assign`, `Declare`
  (`DeclItem`: level, name, bounds, factored lists, `Attr`s with their
  arguments, INITIAL's `InitItem`s, raw text for attributes such as ENTRY
  whose arguments aren't expressions), `If`, `Do` (`DoGroup`, `DoWhile`,
  `DoControlled` with `DoSpec`s: TO and BY in either order, REPEAT, WHILE
  and UNTIL), `Put` (options in source order; EDIT's formats and repetitive
  data items, `DataDo`, kept as text for Phase 128), `Return`, `Stop`,
  `Null`, `Pending` (every other statement of Table 7-2 by keyword, `GO TO`
  as GOTO; BEGIN, SELECT, an internal procedure, WHEN, OTHERWISE, and ON
  hold their statements, so their ENDs aren't taken for another's), and
  `Bad`; expressions `Name`, `Number`, `String`, `BitString`, `Prefix`,
  `Infix`, `Apply`, `Qualified`, `Locate`, `Star`, `BadExpr`. `Dump` and
  `Expression` are the golden form, every operation parenthesized.
  `parse` is recursive descent: A.1's classification (`assignmentAhead`:
  a reference followed by `=` or a comma at level 0; the doc comment works
  `IF IF = THEN THEN THEN = ELSE; ELSE ELSE = IF;` through), Table 12-2's
  priorities by precedence climbing with `**` and the prefix operators
  right to left, `group` matching each END to its DO or procedure with no
  multiple closure (ENDNAME, ENDNOLABEL, NOEND, STRAYEND), at most one label
  (MULTILABEL), IF's actions as 14.4 limits them (BADACTION, ACTIONLABEL),
  STRAYELSE, UNKNOWNSTMT, NOPROCNAME, and EXPECTED for the rest; an error
  skips to the statement's semicolon, a bad DO still parses its group, and
  a statement holding a lexer's `Bad` token gets no parser message. An
  INITIAL item's leading parenthesis is an iteration factor when what
  follows can begin an item (`(3) 0`, `(2)-1`), else part of the value
  (`(2+3)*4`): govax's reading, unconfirmed. Golden sources in
  `parse/testdata` (`squares`, `subset`, `keywords`, `pending`, `errors`;
  `-update`); `TestCompileAwkwardLines` now keeps its odd characters in
  comments, and `TestCompileSyntaxError` checks that a syntax error writes
  no MACRO file. Nothing is NOTIMPL yet: `Pending` statements are sema's to
  report (subtask 5).
- **2026-11-30:** Subtask 5, semantic analysis, `internal/pli/sema`, joined
  to `Compile` after the parser (run even after its errors). `Analyze`
  makes a `Program` of `Block`s: each procedure's `Symbol`s (variables and
  labels, every DECLARE and label read first in one walk, INITIAL values
  after them all), its `FrameSize` (`layout`: longwords, then words, then
  bytes and strings, each kind in declaration order, so no padding), and
  its typed statements (`Assign`, `If`, `Do`, `Put`, `Return`, `Stop`,
  `Null`). Types are A.3.1's (`Type`: FIXED BINARY, FIXED DECIMAL for
  integer constants, CHARACTER, BIT(1)); `arithmeticType` is IBM's
  RULES(ANS) precision, a decimal operand counting as its binary
  conversion's (`BinaryFromDecimal`, 1+⌈3.32·p⌉ in hundredths), and
  `DecimalFromBinary` A.5.2's table. Constants fold exactly in `math/big`
  (CONSTOVERFLOW past the result's precision); a decimal constant meeting a
  binary operand, target, or DO expression becomes binary when compiling
  (`toBinary`), so a decimal value reaches later passes only as a PUT LIST
  item; constant comparisons fold to BIT(1) constants, and `&`/`|` with a
  constant side is settled or left to the other (govax's own, harmless with
  no side effects in the subset). An assignment checks each target and the
  value's conversion (`convertTo`: a constant beyond the target's storage
  is CONSTRANGE, A.1.1's rule; a character constant padded or cut);
  arithmetic-character conversions, BIT values stored or written, a test
  that isn't BIT(1), DO UNTIL, WHILE/UNTIL/REPEAT and lists in a controlled
  DO, SKIP(0) and a count that isn't constant, every PUT option but SKIP and
  LIST, RETURN with a value, condition prefixes, `**`, `||`, references with
  arguments, every attribute but FIXED, BINARY, CHARACTER, AUTOMATIC, and
  INITIAL, scale factors, extents that aren't constants, INITIAL factors and
  non-constant values, procedures without OPTIONS(MAIN), with parameters, or
  a second one, and declarations outside a procedure are NOTIMPL, naming
  the feature. Undeclared names are IMPLICIT and attribute-less ones
  DEFAULTED (warnings, FIXED BINARY(31) AUTOMATIC, 11.1.1); `101B` is
  NOBINCONST ("The review"). Errors: DUPDECL, DUPLABEL, DUPATTR, CONFLICT,
  BADPRECISION, BADLENGTH, TOOMANYINIT, OUTSIDE (reported after the
  procedures), NOTVARIABLE, DUPOPTION, BADSKIP, STARVALUE, CONSTBIG,
  STRINGLONG. One message per mistake: anything reported becomes a broken
  expression of type `Invalid`, which every rule passes through silently, and
  a variable whose declaration failed is broken the same way. Golden dumps in
  `sema/testdata` (`squares`, `subset`, `types`, `implicit`, `errors`,
  `notimpl`; `-update`). The compile tests and `internal/dclcmd`'s PLI tests
  now give their programs OPTIONS(MAIN) and keep declarations inside them,
  since sema reports the rest.
- **2026-11-30:** Subtask 6, the IR and lowering, `internal/pli/ir`,
  joined to `Compile` after sema on a program with no errors
  (`lowerProgram`; the MACRO file is still the source as comments until
  subtask 7). A.6's shapes: a `Routine` per block (`Parent` nil for an
  external procedure), its frame's `Slot`s (the variables at sema's
  offsets, then `$Tn` temporaries, `$En` controlled-DO values, and `$Dn`
  descriptors beneath them, `FrameSize` grown to cover them), its
  `$PDATA` `Datum`s (text, packed, longword, descriptor, and PUT control
  data, each made once by its contents, `$Kn`), and basic `Block`s of
  `Line`, `Assign`, `Move`, and `Call`, ended by `Jump`, `Branch`,
  `Return`, or `NoReturn`; values `Const`, `Load`, `Addr`, `Op` (longword
  add, sub, mul, div, neg), `Convert` (between widths, the narrowing ones
  trapping: A.1.1); conditions `Cmp`, `TextCmp`, `And`, `Or`, `Not`. Every
  FIXED BINARY operation is in longwords (A.3.6). INITIAL values are
  assignments at the routine's start. A temporary serves one statement and
  is given back (a PUT item's as soon as its call is made); a controlled
  DO's held values stay taken until the loop ends. The controlled DO is
  A.4's expansion: the start held in an `$E` slot only when it isn't a
  constant and a limit or step that isn't constant follows it (DO I = I+1
  TO I*2 must see the old I), the limit and step in the order written,
  each held unless constant; a constant step's sign makes the test one
  comparison, a variable step the four-way condition; no TO and no BY one
  pass, BY without TO no test at all (14.1.4: only TO ends the loop). An
  assignment with several targets holds a computed value in a temporary;
  a constant or variable needs none, and a variable assigned to itself is
  left out. PUT is A.7's three calls; an item's descriptor is in `$PDATA`
  for a constant, else built in the frame from a `$PDATA` prototype at
  each use, a binary expression computed into a temporary first. A
  correction to A.6's sketch: a class SD descriptor's DSC$B_SCALE is byte
  8 and DSC$B_DIGITS byte 9 (`vmsdef`), not digits first. `Check` verifies a
  routine (terminators, targets in the layout, slots inside the frame and
  apart, places big enough, operand widths, constants that fit), and
  `Compile` reports a panic in lowering or a Check failure as a new fatal
  message, COMPILERBUG, rather than crashing or writing wrong code
  (`TestCompilerBug`). Golden dumps in `ir/testdata` (`squares`,
  `subset`, `types`, `loops`, `stores`; `-update`), each checked;
  `TestCheckRefuses` spoils a good routine each way Check looks for. Also
  fixed: `sema/testdata/types.sema` was stale at subtask 5's commit (its
  procedure at column 2), so sema's golden test failed; regenerated.
- **2026-11-30:** Subtask 7, the code generator, `internal/pli/codegen`,
  joined to `Compile` after lowering (`generate`: a panic in it, or a
  routine's `macgen.Code` failing `Check`, is COMPILERBUG, as lowering's
  faults are). The driver's `writeSource` is gone: `sourceLines`
  (`source.go`) writes each line once, before the code of the first
  statement on it, a statement over several lines whole (its end found by
  the first semicolon outside a string after its start), with the file and
  `%INCLUDE` marks as before; the lines before the PROCEDURE statement go
  before `.ENTRY`, and those after the last END before `.END`, which now
  names the main procedure. A.6's shapes, with these choices: the storage
  map is a comment table of the frame's slots, then each slot's symbol
  defined as its displacement (`SQUARES.I = -4`); `$PDATA` has its longword
  items first (control blocks, descriptors, binary constants), then
  `.PACKED` constants zero-padded to their precision (`.PACKED` counts the
  digits written) and `.ASCII` strings (FORTRAN's `asciiPieces` moved to
  `macgen.ASCII` for both); a complete descriptor's address is `.ADDRESS`,
  a prototype's 0. Values (`expr.go`): Sethi–Ullman in R0–R5, a constant
  or variable an operand in place, an operation's operands giving their
  registers back before its result takes one; past six registers a part
  goes to a frame spill slot, `$Xn` (`fit`), which the map lists and the
  `SUBL2` covers (written once the code is, `frameItem`); the two-operand
  form when the result's place is the changed operand (`ADDL2
  #1,SQUARES.I(FP)`), SUBL3/DIVL3 with the subtrahend and divisor first; 0
  stored by CLR. Strings (`routine.go`): a whole move of up to 16 bytes by
  MOVQ/MOVL/MOVW/MOVB, which changes no register (a refinement of A.6's
  `MOVC3 #12` for a descriptor's prototype), else MOVC3, or MOVC5 with a
  blank fill; CMPC3 or CMPC5 and unsigned branches. Branches: jumping code
  (`jumpIf`), & and | tested only as far as they must be, every conditional
  branch round a BRW as A.6 says, nothing written to go on to the next
  block, and a label only on a block something goes to. The entry mask is
  `^M<IV,DV>` and the registers from R2 up the routine changes, MOVC's and
  CMPC's included. A PL/I name starting with `$` gets another (`$T1` is
  `SQUARES.$$T1`), since names like `$T1` are the compiler's (govax's
  choice). INITIAL's code comes right after the entry, before the DECLARE
  lines' comments, which come with the next statement's. Golden files in
  `codegen/testdata` (IR's five programs; `-update`), each assembled by
  govax's MACRO with its system macros and nothing said; `TestSpills` (a
  sum of 128 products needs `$X1`, one of 64 uses R5 and no spill) and
  `TestDollarNames`. `internal/console`'s `TestPLICodeRuns` compiles,
  assembles, links, and runs a program that checks itself (precedence,
  truncating division, byte and word conversions, the four DO forms,
  strings padded, cut, and compared, short-circuit tests, the 128-leaf
  expression), any wrong answer dividing by zero, in both paging modes; it
  needs no GOVAX$PLIRTL entry, having no PUT. Also fixed: `TestDispatch_pli`
  joined two whole programs with `+`, which sema has refused since subtask 5
  (a second procedure); it joins a file holding only a comment now. The
  driver's tests, PLI-MANUAL.md's first program, and HELP PLI's description show
  the code now.
- **2026-11-30:** Subtask 8, GOVAX$PLIRTL's stream output,
  `internal/plirtl/mar/plirtl_stream.mar`, three new vector entries
  (`PLIG$PUT_BEGIN` 16, `PLIG$PUT_ITEM` 24, `PLIG$PUT_END` 32), GSMATCH
  1,2, the image rebuilt, BUILDPLIRTL.COM and the system volume's sources
  with the new module. As A.7 laid out: SYSPRINT is a `$CREATE` of
  SYS$OUTPUT with RAT=FTN (indirect access to the process-permanent file),
  its FAB and RAB in the library's writable data given their addresses at
  the first PUT (the library being PIC), an exit handler declared then.
  `PLIG$PUT_ITEM` takes the IR's descriptors: class S text whole; class SD
  binary (B, W, L, DSC$B_DIGITS the precision, its converted precision from
  a table of A.5.2's) or packed (DSC$W_LENGTH the digits). One EDITPC
  pattern serves every precision: the value is made 31 packed digits
  (CVTLP, or ASHP to widen a packed constant), edited to 34 characters (two
  blanks, a floating sign, 30 digits suppressed, the last moved), and the
  item is the field's last p+3, or more when the value has more digits
  than p (SKPC finds them): a FIXED BINARY(3) byte holding 100 is written
  whole (govax's choice, unconfirmed; the alternative, cutting digits, would
  print a wrong number). The tab rule is at least one blank, the next
  multiple of 8 past the line's end (A.5.3); an item that doesn't fit
  starts the next line, one longer than a line is split. The line size is
  `$GETDVIW`'s DVI$_DEVBUFSIZ when DVI$_DEVCLASS is a terminal (66, a local
  constant: govax's `$DCDEF` has no DC$ codes), else 132, at most 1,000.
  SKIP(n) writes the current line, if one has begun, and n-1 empty ones,
  and begins a line; the file starts with none, so the first output begins
  line 1 (A.5.4). A line is written when it ends and at image exit, by the
  handler, which also closes SYSPRINT; a line a SKIP began and nothing was
  put in isn't written there, so `PUT LIST(X); PUT SKIP;` at a program's end
  leaves no blank line (govax's choice, unconfirmed). The main procedure's
  return needs nothing more: its RET's image exit runs the handler, as
  STOP's `$EXIT` does. `PLIG$PUT_END` does nothing yet (17.2.2's terminal
  flush is Phase 128's). Held by `internal/console`'s `TestPLIStream`
  (`plistream_test.go`): LAYOUT (every kind of item, lines continued
  without SKIP, SKIP(3), a too-wide FIXED BINARY(3), items not fitting and
  split) at the terminal, 80 columns, and with SYS$OUTPUT a file, 132 and
  FORTRAN carriage control; SQUARES, PLI-MANUAL.md's new example; STOPS, the last
  line written as STOP ends the image; both paging modes. `TestImage` knows
  the new offsets. PLI-MANUAL.md's sections 3 and 14, PLI-INTERNALS.md's build
  picture, and HELP PLI GOVAX$PLIRTL describe them.
- **2026-11-30:** Subtask 9, end to end. The corpus, `testdata/pli/`
  (README.md, a row per program): `squares`, `arith` (derived precisions
  and so LIST widths, bytes and words, folded FIXED DECIMAL constants),
  `loops` (every DO of the subset, a limit and step evaluated once, the
  control variable afterwards, a line filled until an item doesn't fit),
  `chars` (truncation, padding, comparisons, multiple targets), `logic`
  (ELSE IF chains, the dangling ELSE, every comparison operator, the
  short-circuit tests round a division by zero), `euclid` (gcd, Collatz,
  primes by trial division), `incl` (`%INCLUDE` of `incl.inc`, which
  includes `incltwo.inc`), `stops`, `early` (RETURN mid-loop), `layout`
  (A.5.3's edges at 80 columns), and `overflow` (FIXEDOVERFLOW reaching
  VMS's catch-all, then the begun line written by the exit handler).
  Each `.out` was worked by hand from A.3 and A.5; every one matched the
  first run. The runner, `internal/console/pliprograms_test.go`'s
  `TestPLIPrograms`: shards of `corpusShardSize` programs, each in a
  process of its own (`testproc.Isolate`), each in both loaders
  (`eachLoader`; with paging on only `pliPagingPrograms`, seven of the
  eleven) on a console of its own; PLI, MACRO, and LINK must say nothing;
  any other file of the directory (`.inc`) is copied to the volume first;
  code addresses are masked (`maskCodeAddresses`), since a trap's message
  and traceback show them. `overflow.out`'s traceback header ends with a
  carriage return, as VMS's does (`testdata/tb70`). `tools/testtimes -fail`
  on every PL/I test, the README's command: 0 of 91 over 30 seconds, the
  slowest `TestSystemPLIRTL` at 0.63s, the corpus's shard 0.09s. One
  /OPTIMIZE mode waits for Phase 131, when the runner gains modes as
  FORTRAN's did.
- **2026-11-30:** Subtask 10, the close-out. PLI-INTERNALS.md's section 4
  follows SQUARES through every pass, each picture the pass's golden file
  for `squares.pli` (tokens, the syntax tree, sema's dump, the IR, the
  MACRO file), then MACRO, LINK, and GOVAX$PLIRTL's layout of the run.
  PLI-MANUAL.md's chapter 2 is the first program, compiled, linked, and run on a
  volume, with a NOTIMPL and an IMPLICIT message; chapter 13 is the MACRO
  file, SQUARES.MAR whole with its parts explained; chapter 17 lists this
  phase's choices (the derived precision, short-circuit tests, LIST's
  layout, the replication factor's limit, implicit declaration, `101B`).
  Every example was run on govax. HELP PLI's first example compiles,
  links, and runs SQUARES (`helplib.hlb` regenerated). PLAN.md and
  PHASE-119's "Where things stand" updated. Phase 120 done.
