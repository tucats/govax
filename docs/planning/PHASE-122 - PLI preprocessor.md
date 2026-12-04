# Phase 122 — the PL/I preprocessor

**Status:** done (2026-11-30); "Where things stand", before the progress
log, is the follow-up list. Subtask 1, the survey (Part A, at the end of
this doc, before "Where things stand"), done 2026-11-30: the author
accepted every recommendation of A.13 ("The review", after it). Subtasks
2 to 10 done 2026-11-30: the framework; variables, expressions, and
assignment; `%IF`, `%DO`, `%GOTO`, labels, and the null statement;
replacement; preprocessor procedures; text library modules; the
diagnostics statements, `LINE()`, `VARIANT()` and `/VARIANT`, the listing
record, and `%DICTIONARY`; end to end; and the close-out. Needs Phase 121.
Part of the PL/I program laid out in `PHASE-119 - PLI support.md`
(Decisions 5, 17, 18).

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
  preprocessor chapter may settle them (cited where used). *Answered by
  the survey (A.6, A.7): IBM's rules where DIGITAL is silent, DIGITAL's
  where it speaks (keyword arguments are scanned).*
- Whether a `%INCLUDE` inside a preprocessor `%IF` that isn't taken is
  read at all (it shouldn't be). *Answered (A.2): it isn't, once
  `%INCLUDE` moves into the preprocessor (A.13, question 1).*
- Part A's own questions for the review are A.13.

## Subtasks (provisional)

Revised by the survey (A.13, question 12) and accepted at its review.

1. **Survey** (done 2026-11-30; accepted by the author, "The review"):
   chapter 20 statement by statement, Tables 20-1 and 20-2, the PLI
   command's `/VARIANT` and `/SHOW` options for the preprocessor.
2. **The framework** (done 2026-11-30) (A.2): `source.Read` making a `Text` per file and
   the lexer lexing each; tokens naming their `Text`, with the origin
   chain in place of `Token.From`; `%INCLUDE` of files and `%REPLACE` in
   `prep`, which reads included files only where it obeys a `%INCLUDE`;
   the record of lines in the order read, for the MACRO file's comments;
   nothing else changed.
3. **Variables, expressions, and assignment** (done 2026-11-30) (A.4): `%DECLARE`, scope,
   the conversions, `%target = expr;`, `%REPLACE` names in expressions,
   PREPTRUNC, and the built-ins needing no listing or command (Table
   20-2's arithmetic, string, conversion, and time rows).
4. **`%IF`, `%DO`, `%GOTO`, labels, the null statement** (done 2026-11-30) (A.5).
5. **Replacement** (done 2026-11-30) (A.6): `%ACTIVATE`, `%DEACTIVATE`, each type's value as
   tokens (a `BIT` value a bit-string constant), rescanning and its limit,
   `%REPLACE` beside them.
6. **Preprocessor procedures** (done 2026-11-30) (A.7): definition, active once defined,
   invocation from statements and from program text, `STATEMENT`'s
   keyword arguments, `%RETURN`, recursion and the limits.
7. **Text library modules** for `%INCLUDE` (done 2026-11-30) (A.8): `/LIBRARY`,
   `PLI$LIBRARY`, `SYS$LIBRARY:PLISYSDEF.TLB`, govax's own (none yet).
8. **The diagnostics statements and their counts, `LINE()`,
   `VARIANT()` and `/VARIANT`, the listing record, `%DICTIONARY`**
   (done 2026-11-30) (A.9, A.10).
9. **End to end** (done 2026-11-30): conditional compilation in the corpus, a program
   built in variants, the manual's working examples.
10. **Close-out** (done 2026-11-30): PLI-INTERNALS.md's section 6,
    PLI-MANUAL.md's chapter 4, HELP PLI.

# Part A — the survey (2026-11-30)

What the preprocessor must do, from the 1983 manual (*Programming in
VAX-11 PL/I*, cited by section; chapter 20 is the preprocessor, 3.2's
`/SHOW` and `/VARIANT` and 3.3's text libraries are the command's side),
with the 1980 User's Guide beside it (cited as **UG**; it predates the
embedded preprocessor and adds only text libraries, its 2.4), and IBM's
manual (*Enterprise PL/I for z/OS Language Reference*, chapter 20) only
where DIGITAL's is silent (PHASE-119's Decision 1; each such use is marked
**IBM**). Two passages the OCR mangled were read from the PDF: 20.2.3.11's
rule for `%GOTO` (page 389) and Table 3-2's first row (page 51). Choices
the manuals leave to govax are marked *unconfirmed*; there is no VAX-11
PL/I to ask, so none can be settled by a probe.

A.1 is where earlier phases left things; A.2 is where the pass runs and
what it hands on; A.3 is every statement of Table 20-1; A.4 to A.8 are the
rules (data and expressions, control, replacement, procedures, text
libraries); A.9 is the diagnostics and Table 20-2's built-ins; A.10 the
listing controls, `/SHOW`, and `/VARIANT`; A.11 the messages; A.12 where
the manual's own examples disagree with its rules; A.13 the questions for
the review.

## A.1 Where earlier phases left the preprocessor

- **The source pass** (Phase 119, `internal/pli/source`) obeys `%INCLUDE
  'file';` at the character level, before the lexer, and reports every
  other `%` statement but `%REPLACE` as NOTIMPL, leaving its text in the
  stream. `%INCLUDE module;` is NOTIMPL there too.
- **The lexer** makes `%` a `Percent` token.
- **`internal/pli/prep`** (Phase 121, subtask 8) runs on the lexer's
  tokens before the parser: it obeys `%REPLACE` (a signed value put in
  parentheses, keywords refused, each replacing token keeping its use's
  position and its `%REPLACE`'s in `Token.From`) and drops every other
  `%` statement through its semicolon, since the source pass reported it.
- **The PLI command** (`internal/dclcmd/pli.go`) reads `/LIBRARY` files
  positionally and passes their specifications to the compiler, which only
  names them in the MACRO file's header. `fortranIncludes` (FORTRAN's)
  already reads text libraries, searches a logical name's equivalences and
  a `SYS$LIBRARY` default, and falls back on govax's built-in modules.

So `%INCLUDE` is in the wrong place for this phase: a `%INCLUDE` in a
`%IF`'s branch not taken must not be read (the skeletal doc's second open
question), and only the preprocessor knows which branch is taken.

## A.2 Where the pass runs, and what it hands on

Decision 5 puts the preprocessor between the source and the parser,
working on tokens. The survey keeps that and settles the details:

- **The source pass reads one file at a time.** `source.Read` makes a
  `Text` of one file (comments one blank, line ends newlines, strings
  across lines, as now) and no longer obeys `%INCLUDE`. The lexer lexes
  each `Text`. The preprocessor drives both: it starts with the first file
  named, and asks for an included file or module (through the command's
  `Opener`) when it obeys a `%INCLUDE`, which it does only where control
  reaches. That answers the skeletal doc's open question: a `%INCLUDE`
  that isn't reached is never read, and its file needn't exist. Files
  joined by `+` are read in turn as one text: the preprocessor's
  variables, activations, and `%REPLACE` names carry from one into the
  next (they are one compilation, 3.2).
- **Every token has an origin.** Today a token's `Start` and `End` index
  the compilation's one `Text`; with a `Text` per file the token must also
  name its `Text`. A token the preprocessor made (a replacement value, a
  procedure's returned text, a `%REPLACE` constant) has an origin chain:
  what made it (a variable, a procedure, `%REPLACE`), where that happened
  (the use it replaced), and the origin of the text it was made from, so
  a rescan's tokens point back through each step. Messages quote the line
  the programmer wrote (the outermost use), as `%REPLACE`'s do now; Phase
  132's listing walks the chain for `/SHOW=TRACE` and `EXPANSION` (A.10).
  `Token.From` becomes this chain.
- **What it hands on**: the program text's tokens, with every `%`
  statement taken out and every replacement made, ending with `EOF`, as
  `prep.Process` returns now; and a record of what happened, for the
  listing (A.10) and for the MACRO file's source comments: the lines in
  the order read (so `Text.Lines`' role moves to the preprocessor), each
  marked used, not used (skipped by `%IF` or `%GOTO`), in a preprocessor
  procedure, or included.
- **Tokens, not characters.** The value of a `CHARACTER` variable or a
  procedure's returned text is lexed, by the lexer's own rules, into
  tokens that take the reference's place; nothing is pasted to the tokens
  beside it. IBM's preprocessor works on characters, so that `A%;C` can
  run a value into the text after it (IBM, "Execution of input text");
  DIGITAL's manual never says so, and Decision 5 chose tokens. A value
  with a comment in it is read by the source pass's rules first (the
  comment a blank); a value with an unclosed string or comment, or a `%`,
  is an error (20.2.3.20: "The value returned ... may not itself contain
  preprocessor statements"; IBM: "Replacement values must not contain %
  symbols, unmatched quotation marks, or unmatched comment delimiters").

## A.3 Every statement (Table 20-1)

Each statement, the manual's section, what it does here, and the subtask
(A.13, question 12) that makes it work. "In a procedure" says whether it
may stand in a preprocessor procedure's body, where no statement needs its
`%` (20.2.3, 20.2.3.18).

| Statement | 20.2.3. | What it does | In a procedure | Subtask |
|---|---|---|---|---|
| `%target = expr;` | 1 | evaluates, converts to the target's type, assigns | yes | 3 |
| `%;` | 2 | nothing; the null action of `%THEN` and `%ELSE` | yes | 4 |
| `%ACTIVATE` / `%ACT` | 3 | makes names eligible for replacement, `RESCAN` (default) or `NORESCAN` | yes | 5 |
| `%DEACTIVATE` / `%DEACT` | 4 | makes names ineligible | yes | 5 |
| `%DECLARE` / `%DCL` | 5 | declares `FIXED` (the default), `CHARACTER`, or `BIT` variables, factored lists, and activates them with `RESCAN` | yes (a local) | 3 |
| `%DICTIONARY` | 6 | the CDD: an error, NOCDD (non-goal) | no | 8 |
| `%DO;` ... `%END;` | 7, 8 | a group, not a loop: one unit for `%IF`; may hold program text | yes | 4 |
| `%ERROR`, `%WARN`, `%INFORM`, `%FATAL` | 9, 10, 14, 23 | a message of the user's, `%PLIG-s-USERDIAG, text` | yes | 8 |
| `%GOTO` | 11 | forward only, to a preprocessor label | yes (inside it) | 4 |
| `%IF ... %THEN ... [%ELSE ...]` | 12 | one statement or `%DO` group per branch | yes | 4 |
| `%INCLUDE` | 13 | a file (moved in) or a text library's module | no | 2, 7 |
| `%[NO]LIST_ALL`, `_DICTIONARY`, `_INCLUDE`, `_MACHINE`, `_SOURCE` | 15, 16 | recorded for the listing | no | 8 |
| `%PAGE` | 17 | recorded for the listing | no | 8 |
| `%label: PROCEDURE` ... `%END;` | 18 | a preprocessor procedure: stored, not run | (no nesting) | 6 |
| `%REPLACE` | 19 | as now (Phase 121) | no | 2 |
| `%RETURN (expr);` | 20 | a procedure's value | only there | 6 |
| `%SBTTL expr;`, `%TITLE expr;` | 21, 22 | recorded for the listing, 30 characters | no | 8 |

The manual's syntax for `%SBTTL` and `%TITLE` shows no semicolon; every
preprocessor statement ends with one (20.2.3: "All statements are preceded
by a percent sign (%) and are terminated by a semicolon"), so these do too.

**Classifying a statement.** After `%` (or at a statement's start in a
procedure), by shape first, as Decision 6 does for program text: a name
then `:` is a label (`%L: stmt`); a name then `=` an assignment (so
`%DO = 1;` assigns a variable named DO); then the keyword, with the
abbreviations `ACT`, `DEACT`, `DCL`, and `PROC` (the last not in chapter
20's syntax, but every other PL/I has it and the language's `PROCEDURE`
statement does, *unconfirmed*). Anything else is PREPSTMT.

**Labels** (20.2.3): `%label: statement;`, unsubscripted, on any
preprocessor statement; a label of the program (`L: X = 1;`) is the
program's. A procedure's label is its name.

**`%INCLUDE`'s place** is anywhere (7.4.3), including the middle of a
program statement (Figure 7-1), but not in a procedure's body, whose
statements are all preprocessor statements and which chapter 20 doesn't
list it among (PREPINPROC). Nesting is at most four deep, a module counting
as a file (7.4.3); INCLOPEN and INCLDEPTH stay fatal.

## A.4 Preprocessor data, expressions, and scope

**Variables** (20.2.3.5). `%DECLARE name [FIXED | CHARACTER | BIT]`, with
neither precision nor length (PREPATTR otherwise), `FIXED` if no type is
given, factored as program declarations are (`%DECLARE (A,B) CHARACTER,
C BIT;`). Their attributes are fixed:

| Declared | Attributes | Initial value |
|---|---|---|
| `FIXED` | `FIXED DECIMAL(10,0)` | 0 |
| `CHARACTER` | `CHARACTER(255) VARYING` | `''` |
| `BIT` | `BIT(31)` | `(31)'0'B` |

(Note the manual's own warning: `FIXED` is `DECIMAL` here, `BINARY` in
program declarations.) A declaration activates the name with `RESCAN`.
Declaring a name twice in one scope is PREPDUP (*unconfirmed*: the manual
is silent; IBM forbids repeated attributes, not redeclaration, but a
second declaration of a global could only reset it, which is what an
assignment is for).

**Scope** (20.2.3.5, 20.2.3.18): a variable declared outside procedures is
known in all the text after its declaration; one declared in a procedure
(and a procedure's parameters) is local to it. 20.2.3.18 says more: "The
scope of a preprocessor procedure is the procedure itself; that is,
variables, labels, and any %GOTO statements used inside of the procedure
must be local." Read as written, a procedure can't read or assign a
variable declared outside it (IBM's can). Question 4.

**Undeclared names.** A name in a preprocessor expression that is no
preprocessor variable, parameter, procedure, `%REPLACE` name, or built-in
is PREPUNDECL (*unconfirmed*; IBM declares it CHARACTER with a message).
`%ACTIVATE` of an undeclared name is the manual's rule: a warning,
PREPIMPLICIT, and the name declared `FIXED` (20.2.3.3). An assignment to
an undeclared name is PREPUNDECL too.

**Constants.** Numbers (a fraction truncated, 20.2.3.1), character
strings, and bit strings, with replication factors (the manual's own
`(31)'0'B`). A floating-point constant is converted to `FIXED DECIMAL(10,0)`
like any operand. A `%REPLACE` name stands for its constant in a
preprocessor expression too (question 7).

**Expressions** (20.2.3.1: "Any valid PL/I expression"). Every operator of
Table 12-2 at its precedence: prefix `+`, `-`, `^`; `**`, `*`, `/`, `+`,
`-`; `||`; the comparisons; `&`; `|`. The arithmetic is "only decimal
integer arithmetic of precision (10,0)": every operand and result is
converted to `FIXED DECIMAL(10,0)`, fractions truncated, so `7/2` is 3. A
result past ten digits is FIXEDOVERFLOW, division by zero ZERODIVIDE, each
an error message at the statement (*govax*'s identifiers, A.11). `**` with
a negative exponent is PREPPOWER (*unconfirmed*: IBM forbids `**`
outright; DIGITAL allows "any valid PL/I expression", and an integer power
is well defined). Comparisons follow 12.4's rules: two strings compare as
strings (the shorter padded, with blanks or zeros), a string with a number
as numbers (a character string converted to arithmetic, A.1.4), and yield
`BIT(1)`. `&`, `|`, and `^` take bit strings (others converted). `||`
takes strings (numbers converted to character, A.3.1.1).

**Conversions** are Appendix A's, at the preprocessor's precisions:

- `FIXED` to `CHARACTER` (A.3.1.1): a `FIXED DECIMAL(10,0)` value is a
  13-character string, right-justified, its sign before its first digit:
  `5` becomes `'            5'`. A `CHARACTER VARYING` target keeps the
  leading blanks (A.3: only trailing spaces are dropped), so `'X'||5` is
  `'X            5'`, as in a program; TRIM removes them.
- `CHARACTER` to `FIXED` (A.1.4): the string read as a constant, blanks or
  the empty string 0; anything else CONVERSION, an error (the run-time
  ERROR condition, 20.2.1's `HOUR = SUBSTR(TIME(),1,2)` depends on this).
- `FIXED` to `BIT` (A.2.1): the absolute value as a 31-bit binary
  integer; `BIT` to `FIXED` (A.1.3): the bits as a nonnegative integer.
- `CHARACTER` to `BIT` (A.2.2): `'0'`s and `'1'`s, anything else
  CONVERSION; `BIT` to `CHARACTER` (A.3.3): the digits.
- A string longer than its target is cut: 255 characters, 31 bits. PL/I
  does that silently; a cut `CHARACTER` value here is likely a returned
  statement that will no longer parse, so govax warns, PREPTRUNC
  (*govax*'s; question 8).

**`%IF`'s test** (20.2.3.12) is converted to a bit string: true if any bit
is 1 (so a nonzero `FIXED` is true, `''` false).

## A.5 `%IF`, `%DO`, `%GOTO`, and labels

**`%IF test %THEN action [%ELSE action]`** (20.2.3.12). An action is one
unlabeled preprocessor statement, a `%DO` group, a `%GOTO`, or the null
statement, never `%END`. The examples write an action with and without its
`%` (`%THEN %FATAL '...';`, `%THEN DO;`, `%THEN ;`, `%THEN %;`), and
20.2.3 says all text up to the statement's semicolon is preprocessor text,
so: within the `%IF` statement (its `THEN` and the action's first word)
the `%` is optional. `%ELSE` comes after that semicolon, among program
text, so in program text it needs its `%`: a bare `ELSE` there is the
program's (`%IF A %THEN %DO; IF X THEN Y=1; %END; ELSE ...` keeps its
`ELSE`). In a procedure's body nothing needs a `%`. A branch not taken is
skipped whole: its program text is not output, its preprocessor statements
not run, its `%INCLUDE`s not read, though they are still marked `*` in
the listing (A.10).

**`%DO;` ... `%END;`** (20.2.3.7): no loop control (PREPDOLOOP for `%DO
WHILE` or `%DO I = ...`); the group holds program text and preprocessor
statements. A `%END` with no open `%DO` or procedure is PREPEND; a file or
the compilation ending inside a group is PREPOPEN at the `%DO`
(*unconfirmed*: whether a group may span an `%INCLUDE` file's end; govax
allows it, the text being one stream).

**`%GOTO label;`** (20.2.3.11, from the PDF: "only forward transfers are
allowed"). The preprocessor skips the text after the statement, running
nothing, reading no `%INCLUDE`, until it meets the label as a statement
label. Inside a procedure the label must be in the procedure (and is found
by the same forward search through its body); outside one, the search
passes over procedures' bodies (a `%GOTO` "may not transfer control into
another preprocessor procedure"). A label behind the `%GOTO`, or none
before the end, is PREPGOTO. The skip leaves `%DO` groups it passes the
end of (they close); it may not enter one, which would leave a `%END`
without its `%DO` (PREPGOTO; IBM forbids it too). With forward transfers
only and `%DO` not iterating, the preprocessor can loop only by recursion
(A.7).

**Order.** Statements run as the text is read (20.2.1): a variable's value
at each replaced use is the one it had there.

## A.6 Replacement

**Activation** (20.2.3.3, 20.2.3.4): `%DECLARE` and `%ACTIVATE` make a
variable or procedure name active, with `RESCAN` (the default) or
`NORESCAN`; `%DEACTIVATE` stops it. A procedure name may be activated and
deactivated but not declared. Whether a procedure is active once defined
is question 5.

**What is replaced.** An active name that is an identifier token of the
program text, outside strings (comments are gone already), wherever it
stands: a declaration's name, an assignment's target, a keyword. Names in
preprocessor statements aren't replaced: there a variable is read as a
variable, whether or not active (20.2.3.3's example reads deactivated A),
and `%ACTIVATE`'s names, a `%GOTO`'s label, and `%INCLUDE`'s module are
names. The preprocessor's built-ins are never replaced in program text:
`DATE()` in a program is the run-time DATE (20.2.3: built-ins "are
contained within preprocessor statements").

**What a value becomes.** The variable's or procedure's value, as text,
lexed into tokens (A.2):

- `CHARACTER`: its characters, as program text. 20.2.1: "during
  preprocessing, single quotes are stripped off of string constants", so
  to put a string constant in the program the value must hold its
  apostrophes (`%T = '''Compiled on ''' || DATE() ...`).
- `FIXED`: its conversion to `CHARACTER` (A.4), blanks and sign and
  digits, so `-5` becomes the tokens `-` and `5`. Unlike `%REPLACE`'s
  signed constant (Phase 121, put in parentheses), nothing is
  parenthesized: this is text replacement, as in every PL/I preprocessor.
- `BIT`: question 6.

**Rescanning** (20.2.3.3; IBM, "Execution of input text"): a value
replaced under `RESCAN` is scanned again, its active names replaced in
turn, until none is left; under `NORESCAN` it goes into the output as it
is. The NORESCAN-ness is the replaced name's: a `RESCAN` value holding a
`NORESCAN` name gets that name's value unscanned. A name whose value holds
itself would rescan forever (IBM has no guard); govax stops at a depth of
50 replacements within one use, PREPDEPTH (*govax*'s limit).

**`%REPLACE` beside the rest** (20.2.3.19): "you may not use the same
identifier as both a %REPLACE identifier and a declared preprocessor
identifier" (PREPREPLACE, either order). A `%REPLACE` constant is never
rescanned (it is a constant).

## A.7 Preprocessor procedures

**Definition** (20.2.2, 20.2.3.18): `%label: PROCEDURE [(param, ...)]
[STATEMENT] RETURNS(CHARACTER | FIXED | BIT);`, then preprocessor
statements, none needing its `%`, to the matching `[%]END;`. `RETURNS` is
required (the syntax shows no brackets; PREPRETURNS). Procedures don't
nest (PREPNEST). Reading a definition stores its tokens and runs nothing;
the text goes on after its `END`. A procedure must be defined before it is
referenced (20.2.1: "must be declared and activated before replacement
occurs"); IBM lets an active name stand before its definition, which a
token stream read once can't do.

**Parameters** are declared in the body (`DECLARE (STRING, TO)
CHARACTER;` in the APPEND example; `DECLARE X FIXED;` in the Fibonacci
one). A parameter the body doesn't declare is question 9.

**Invocation from a preprocessor statement** (20.2.3.18): a function
reference, its arguments expressions, converted to the parameters' types.
`F(X-1) + F(X-2)` recurses (the Fibonacci example).

**Invocation from program text** (20.2.2, 20.2.3.18), only while the name
is active:

- *Positional*: `NAME(arg, ...)`. Each argument is the text up to a comma
  or right parenthesis outside balanced parentheses (`(Q(E,D), XYZ)` is
  `'Q(E,D)'` and `'XYZ'`), a character string, converted to the
  parameter's type. IBM adds what DIGITAL leaves out, taken here: the text
  is scanned for replacement before it is passed (commas the replacement
  brings aren't delimiters); a string or comment inside an argument
  doesn't end it; too many arguments are ignored, too few leave the
  parameters 0, `''`, or `''B`. The text is the source's characters
  between the delimiters, a comment one blank and a line end one blank,
  leading and trailing blanks kept (IBM); text a replacement made is its
  tokens' texts joined by single blanks.
- *A name with no list*: invoked with no arguments (IBM; *unconfirmed*).
- *`STATEMENT`*: `NAME [(positional, ...)] KEY(arg) ... ;` — keyword
  arguments, in any order, each a parameter's name and its argument in
  parentheses, the reference ending at the semicolon, which is dropped
  ("the semicolon that delimits the invocation is not retained"). A
  keyword argument names no parameter: PREPKEYWORD; a parameter given
  twice (by position and keyword): PREPKEYWORD too, the first kept (IBM).
  The manual's warning ("if you have a preprocessor procedure (A) with a
  label that is the same as the name of a keyword argument in another
  preprocessor procedure (B) ... the keyword argument is treated as a
  call to procedure A") means the keywords are scanned for replacement
  with the rest; IBM says the opposite, and DIGITAL's explicit sentence
  wins.

**The value** (20.2.3.20): `[%]RETURN (expr);`, converted to the
`RETURNS` type (`CHARACTER(255)`, `FIXED(10)`, `BIT(31)`), replaces the
reference (in program text, as A.6 says, rescanned if the name is active
with `RESCAN`). Several `RETURN`s may stand in a procedure; reaching its
`END` without one is PREPNORETURN, and the value `''`, 0, or `''B`.

**Recursion** is allowed (20.2.2). govax limits the depth to 200 calls
and the statements one compilation's preprocessor runs to 1,000,000,
PREPDEPTH and PREPSTEPS (*govax*'s), so a runaway recursion is a message,
not a hung compiler.

**Inside the body**: assignment, `DECLARE` (locals), `IF`, `DO` groups,
`GOTO` (forward, within it), `RETURN`, the null statement, `ACTIVATE` and
`DEACTIVATE`, and the diagnostics statements (A.3's table). No program
text: every statement in it is a preprocessor statement.

## A.8 `%INCLUDE` of text library modules

`%INCLUDE name;` (7.4.3, 20.2.3.13; 3.3; UG 2.4) reads a module, 1 to 31
characters, from the first of these that has it:

1. the libraries `/LIBRARY` names in the compilation's `+` list, in their
   order, wherever they stand in the list (3.3.1: "The order of appearance
   of the library file specification within a concatenated list of files is
   irrelevant"); default type `.TLB`;
2. `PLI$LIBRARY`'s libraries (3.3.2), from the first table that defines it
   (the manual says process, group, system; govax searches FORTRAN's four,
   with the job table, as `LNM$FILE_DEV` does), each equivalence of a
   search list in turn;
3. `SYS$LIBRARY:PLISYSDEF.TLB`, if there is one (3.3.2);
4. govax's own modules, Phase 130's (`internal/pli/sysdef`), none yet.

A module found nowhere is fatal (UG 2.4.1: "If PL/I cannot locate a
specified file or module, it issues a fatal error message"): INCLMODULE.
`fortranIncludes`' code does all four for FORTRAN with `FORT$LIBRARY` and
`FORSYSDEF.TLB`; subtask 7 makes its default search a table of two rows
(the logical name and default library each language uses) and gives the
PLI command the same `OpenModule`. The `%INCLUDE` statement itself takes
only a string or a name: no expression (7.4.3), so nothing is evaluated.

## A.9 Diagnostics and the built-ins

**`%INFORM`, `%WARN`, `%ERROR`, `%FATAL`** (20.2.3.9, 10, 14, 23; 3.5):
the expression's value, converted to `CHARACTER`, cut to 64 characters,
is a message at the statement: `%PLIG-I-USERDIAG, text`, `-W-`, `-E-`,
`-F-`. VAX-11 PL/I's facility name was PLIG (3.5's example prints
`%PLIG-F-USERDIAG`), so these read exactly as on VMS. An error stops the
MACRO file being written (the manual: "inhibit production of an object
file"), as any error does; a fatal one ends the compilation there, after
the message (20.2.3.10). 20.2.3.9 says `%ERROR` increments "the
informational diagnostic count", plainly copied from `%INFORM`'s section;
it counts as an error.

**Table 20-2's built-ins**, each by Chapter 19's rules at the
preprocessor's types (20.2.4: "they have the same effect as run-time PL/I
built-in functions with the same name"):

| Category | Functions | Notes |
|---|---|---|
| Arithmetic | `ABS(x)`, `MAX(x1,x2)`, `MIN(x1,x2)`, `MOD(x,y)`, `SIGN(x)` | `FIXED(10)`; MAX and MIN take two arguments, as the table gives them |
| String | `COPY(s,c)`, `INDEX(s,c)`, `LENGTH(s)`, `SEARCH(s,c)`, `SUBSTR(s,i[,j])`, `TRANSLATE(s,c[,d])`, `TRIM(s[,e,f])`, `VERIFY(s,c)` | on `CHARACTER` or `BIT`; SUBSTR out of range is PREPSUBSTR |
| Conversion | `BYTE(x)`, `RANK(c)` | ASCII |
| Time | `DATE()`, `TIME()` | of the compilation: `YYMMDD` and `HHMMSSXX` (hundredths), from `Options.Compiled`, so tests fix them |
| Miscellaneous | `ERROR()`, `WARN()`, `INFORM()` | counts so far (question 10) |
| | `LINE()` | the line number holding the end (`;`) of the statement that calls it, in that statement's file; in a procedure, the procedure's statement's line (*unconfirmed*) |
| | `VARIANT()` | `/VARIANT`'s value, `''` without it (A.10) |

A preprocessor variable or parameter of a built-in's name hides it in its
scope (*unconfirmed*; the table's names aren't reserved, as no PL/I name
is). A built-in with the wrong number of arguments is PREPARGS.

## A.10 The listing, `/SHOW`, and `/VARIANT`

The listing is Phase 132's; this phase records what it needs, kept with
the compilation's result:

- **Each line's marks** (Table 3-2, read from the PDF): `|` a comment
  only (the source pass knows), `*` text "not used at compile time"
  (skipped by `%IF`, `%GOTO`, or a procedure's definition — *unconfirmed*:
  whether a definition's lines are `*` as well as `P`), `P` a line in a
  preprocessor procedure, `I` a line included by `%INCLUDE`, `D` CDD text
  (never, with no CDD). `|`, `*`, and `P` show with `/LIST`; `I` needs
  `/SHOW=INCLUDE`.
- **Replacement steps**: for `/SHOW=TRACE` (`T`: "each step of
  preprocessor replacement and rescanning") and `/SHOW=EXPANSION` (`E`:
  "the final replacement values"), each replaced use with its chain of
  values (A.2's origins hold it).
- **The listing controls**, each at its line: `%[NO]LIST_x` (effective
  "starting with the listing line following" them, and "only ... when you
  give the appropriate value to the /SHOW qualifier"), `%PAGE`, `%TITLE`
  and `%SBTTL` (their text, 30 characters). "%LIST statements may not be
  nested" is taken as: they set switches, with no stack.

`/SHOW` itself stays Phase 132's (Decision 17), with `/LIST`.

**`/VARIANT[=string]`** (3.2, 20.2.4.4) is this phase's: `/VARIANT=SPECIAL`
or `/VARIANT="special"`, its value what `VARIANT()` returns; without the
qualifier or without a value, `''`. DCL uppercases an unquoted value and
keeps a quoted one's case, as VMS's does. The grammar gets the qualifier
(`$string`, default empty), `HELP PLI` a qualifier line (the Phase 90 tests
require one), and `pli.Options` a `Variant` field.

## A.11 New messages

All `%PLIG-`, the user's diagnostics VAX-11 PL/I's own (USERDIAG), the
rest govax's identifiers and texts, each with the statement's position
(the line quoted, the caret at the `%` or the token concerned):

| Identifier | Severity | For |
|---|---|---|
| USERDIAG | I, W, E, F | `%INFORM`, `%WARN`, `%ERROR`, `%FATAL` |
| PREPSTMT | E | a `%` followed by no statement |
| PREPATTR | E | `%DECLARE` with an attribute other than the three, or a precision or length |
| PREPDUP | E | a second declaration in one scope |
| PREPUNDECL | E | an undeclared name in a preprocessor statement |
| PREPIMPLICIT | W | `%ACTIVATE` of an undeclared name, declared `FIXED` |
| PREPREPLACE | E | one name both `%REPLACE`d and declared |
| PREPEND, PREPOPEN | E | a `%END` without its group; a group or procedure never ended |
| PREPDOLOOP | E | `%DO` with loop control |
| PREPGOTO | E | a label behind, missing, or inside a group |
| PREPINPROC | E | a statement a procedure's body can't hold (`%INCLUDE`, `%PROCEDURE`, a listing control) |
| PREPNEST, PREPRETURNS, PREPNORETURN | E | procedures nested; no `RETURNS`; `END` reached without `RETURN` |
| PREPKEYWORD | E | a keyword argument naming no parameter, or a parameter given twice |
| PREPARGS | E | a built-in with the wrong arguments |
| PREPVALUE | E | a value with `%`, or an unclosed string or comment |
| PREPDEPTH, PREPSTEPS | E | rescanning or recursion too deep; too many statements run |
| PREPTRUNC | W | a value cut to 255 characters or 31 bits |
| FIXEDOVERFLOW, ZERODIVIDE, CONVERSION, PREPPOWER, PREPSUBSTR | E | the run-time conditions' cases, at compile time |
| INCLMODULE | F | a module in no library (VAX-11 PL/I's LIBLOOKUP) |
| INCLLIBRARY | F | a library in the search that can't be read (its LIBERROR; added at subtask 7) |
| NOCDD | E | `%DICTIONARY` |

Each `NOTIMPL` the source pass and `prep` give today for `%` statements
goes as its statement arrives.

## A.12 Where the manual's examples disagree with its rules

The prose is the rule; the examples are shown in PLI-MANUAL.md only where they
work. Three are wrong as printed:

- **20.2.3.4's `%DEACTIVATE` example** sets preprocessor `A = 1` and `B =
  (A + A)`, deactivates A, then has the program assign `B = 900`, and says
  C is "1100 + (A + A)" and B "2200". By the prose B is a `FIXED` variable
  holding 2, still active, so `B = 900;` becomes `2 = 900;`, which doesn't
  parse; and a `FIXED` variable can't hold the text `(A + A)`. 20.2.3.3's
  example of the same code says C is `1+2`, by the prose.
- **20.2.4.1 and 20.2.4.2** say `ERROR()` and `INFORM()` count "warning
  messages", copied from 20.2.4.5; Table 20-2 says each counts its own
  severity, which govax follows.
- **20.2.3.11's example** has `%ELSE; %GOTO INSERT_TEXT;`, a null `%ELSE`
  followed by a `%GOTO` that always runs, though its text says the
  `%GOTO` is the `%ELSE`'s. govax reads it as written (it parses either
  way); the corpus won't copy it.

## A.13 Questions for the review

1. **`%INCLUDE` moves into the preprocessor** (A.2): the source pass reads
   one file at a time and the preprocessor reads each `%INCLUDE`d file or
   module only where control reaches it, so a `%INCLUDE` in a branch not
   taken is never read?
2. **Tokens, not characters** (A.2): values and returned text are lexed
   into tokens and never pasted to the text beside them (IBM's `A%;C` has
   no counterpart), a value with `%` or an unclosed string an error?
3. **`%ELSE` keeps its `%`** in program text (A.5), while `THEN` and the
   action's first word may drop theirs inside the `%IF` statement, and
   nothing needs one inside a procedure?
4. **Globals in procedures** (A.4): read 20.2.3.18 literally, so a
   procedure may use only its own parameters and locals (and call other
   procedures and the built-ins), a global variable inside one being
   PREPUNDECL? Or IBM's rule, globals visible where no local hides them?
   The survey recommends DIGITAL's sentence, which is plain; IBM's is the
   more useful, and nothing a VAX-11 PL/I program did would break under it.
5. **Procedures active once defined**, with `RESCAN`? The manual never
   shows an `%ACTIVATE` of one, and its APPEND example is invoked from
   program text right after its definition, which works only if so; IBM
   requires an activation. The survey recommends active on definition.
6. **An active `BIT` variable in program text** becomes what? (a) a
   bit-string constant, `'0...0101'B` (the survey's recommendation: the
   program sees the value it has, as a `FIXED` gives a number); or (b) its
   conversion to `CHARACTER`, 31 digits, lexed as one decimal number (the
   strict reading of "replaced by its value" through A.3.3, and IBM has no
   `BIT` variables to compare).
7. **`%REPLACE` names in preprocessor expressions** stand for their
   constants (`%REPLACE MAX BY 10; %IF MAX > 5 ...`)? The manual says
   `%REPLACE` replaces "all occurrences" from its statement on.
8. **PREPTRUNC**: warn when a value is cut to 255 characters or 31 bits,
   where PL/I itself would say nothing?
9. **A parameter the body doesn't declare** is `CHARACTER` (what text
   passes; the survey's recommendation), or `FIXED` as an undeclared
   `%DECLARE` default would make it, or an error?
10. **`ERROR()`, `WARN()`, `INFORM()`** count only the user's own messages
    (`%ERROR` and the rest), as Table 20-2 says ("Count of user-generated
    diagnostic ... messages"), or every message of that severity so far?
    The survey recommends the user's only: at the preprocessor's time the
    compiler proper hasn't run, so "every message" would mean only the
    source pass's, the lexer's, and the preprocessor's, which differs from
    VAX-11 PL/I in a way no one could predict.
11. **govax's limits** (A.6, A.7): 50 replacements within one use, 200
    nested procedure calls, 1,000,000 statements per compilation?
12. **The subtasks**, revised by this survey: 2 the framework (a `Text`
    and tokens per file, the origin chain, `%INCLUDE` of files and
    `%REPLACE` moved into `prep` with nothing else changed, the line
    record); 3 variables, `%DECLARE`, expressions, conversions, and
    assignment (A.4), with the built-ins that need no listing or command
    (A.9's first four rows) so tests can compute; 4 `%IF`, `%DO`, `%GOTO`,
    labels, the null statement (A.5); 5 replacement, `%ACTIVATE`,
    `%DEACTIVATE`, rescanning, `%REPLACE` beside them (A.6); 6 procedures,
    both invocations, `STATEMENT`, `%RETURN`, recursion (A.7); 7 text
    library modules (A.8); 8 the diagnostics statements and their counts,
    `LINE()`, `VARIANT()` and `/VARIANT`, the listing record (A.10),
    `%DICTIONARY`; 9 end to end (the corpus's conditional compilation, a
    program built in variants, the manual's working examples); 10 the
    close-out (PLI-INTERNALS.md's section 6, PLI-MANUAL.md's chapter 4, HELP PLI).
    Agreed?

## The review (2026-11-30)

The author accepted the survey's recommendation on each of A.13's twelve
questions:

1. **`%INCLUDE` moves into the preprocessor**: the source pass reads one
   file at a time, and a `%INCLUDE` control doesn't reach is never read.
2. **Tokens, not characters**: values and returned text are lexed into
   tokens, never pasted to the text beside them; a value with `%` or an
   unclosed string or comment is PREPVALUE.
3. **`%ELSE` keeps its `%`** in program text; `THEN` and the action's
   first word may drop theirs inside the `%IF` statement; nothing in a
   procedure needs one.
4. **No globals in procedures**: 20.2.3.18 read literally, a procedure
   using only its parameters and locals (and calling procedures and
   built-ins); a global variable inside one is PREPUNDECL.
5. **Procedures are active once defined**, with `RESCAN`.
6. **An active `BIT` variable** becomes a bit-string constant in program
   text.
7. **`%REPLACE` names** stand for their constants in preprocessor
   expressions.
8. **PREPTRUNC** warns when a value is cut to 255 characters or 31 bits.
9. **A parameter the body doesn't declare** is `CHARACTER`.
10. **`ERROR()`, `WARN()`, `INFORM()`** count only the user's own
    messages (Table 20-2).
11. **govax's limits**: 50 replacements within one use, 200 nested
    procedure calls, 1,000,000 statements per compilation.
12. **The subtasks** as revised (the list above).

## Where things stand

Phase 122 is done (2026-11-30). The preprocessor (`internal/pli/prep`)
runs between the lexer and the parser on tokens, and drives the reading:
each file, and each `%INCLUDE`d file or text library module, is read only
when control reaches it. Every statement of Table 20-1 is obeyed:
`%DECLARE`, assignment, `%REPLACE`, `%ACTIVATE` and `%DEACTIVATE` with
RESCAN and NORESCAN, `%IF`/`%THEN`/`%ELSE`, `%DO` groups, forward
`%GOTO`, labels and the null statement, `%INCLUDE` of files and modules
(`/LIBRARY`, `PLI$LIBRARY`, `SYS$LIBRARY:PLISYSDEF.TLB`), procedures
(positional and STATEMENT keyword arguments, from `%` statements and from
program text, recursion, the limits), the user's diagnostics, the listing
controls (recorded), and `%DICTIONARY` (NOCDD). Every function of Table
20-2 is computed, `VARIANT()` from the PLI command's `/VARIANT`. Each
token made carries its origin chain. The corpus has `ppfib`, `activate`,
and `prepgen`, and `testdata/pli/variants` (`TestPLIVariants`) builds a
program in six variants. PLI-MANUAL.md's chapter 4 and section 17,
PLI-INTERNALS.md's section 6, and HELP PLI (and its Preprocessor topic)
describe it.

Left for later phases:

- **Phase 124**: the manual's APPEND example (20.2.2) as a running
  program, once VARYING, LENGTH, SIZE, and `||` compile (with SIGNAL
  FINISH, Phase 127); it is in `prep`'s golden `procedures.pli` now.
- **Phase 130**: govax's own `PLISYSDEF.TLB` modules for `%INCLUDE
  module;` (`pliModuleSearch` has no built-ins yet).
- **Phase 132**: the listing from `Output.Lines`, `Output.Marks`, and
  `Output.Controls` (`/LIST`, `/SHOW`), which the preprocessor already
  records; `pli.Result.Preprocessed` hands them on.
- **Phase 137**: no VAX-11 PL/I can settle govax's choices, so the VMS
  round can't either; they are listed in PLI-MANUAL.md's section 17 (tokens, not
  characters; `%ELSE`'s `%`; procedures' scope and activation; a BIT
  value's form; `%REPLACE` names in expressions; PREPTRUNC; the counts;
  the limits; `LINE()`'s line; `/VARIANT`'s case) and in Part A, each
  marked *unconfirmed* or *govax*'s.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-11-30:** Subtask 1, the survey, written as Part A for the
  author's review. Read the 1983 manual's chapter 20 whole (20.2.3.11's
  `%GOTO` rule, "only forward transfers are allowed", and Table 3-2's
  first mark, `|`, from the PDF, the OCR being mangled there), 3.2's
  `/SHOW` and `/VARIANT`, 3.3 and 3.5, Appendix A's conversions, the UG's
  2.4 on text libraries, and IBM's chapter 20 for what DIGITAL leaves out
  (arguments from program text, rescanning). VAX-11 PL/I's own facility
  was PLIG (3.5 prints `%PLIG-F-USERDIAG`), so the user's diagnostics
  match VMS's exactly. Three of the manual's examples contradict its rules
  (A.12). The skeletal doc's open questions are answered (A.2, A.6);
  twelve questions for the review are A.13.
- **2026-11-30:** The review: the author accepted every recommendation
  of A.13 ("The review"). The subtask list follows question 12; subtask 1
  is done.
- **2026-11-30:** Subtask 2, the framework. `source.Read` now reads one
  file into a `Text` (`Text.File`, and `File.Text` back to it; `Lines`
  the file's own) and obeys no `%` statement: `include.go` is gone from
  `source`, which keeps the `Opener` interface and `MaxIncludeDepth`.
  `prep.Process(files, opener, messages)` drives the reading
  (`prep/input.go`): a stack of frames, the command's files read in turn
  as one stream and each file read through the source pass and the lexer
  only when reached; `next` hands out one token at a time and `unread`
  puts tokens back; as it hands out a file's tokens it records their
  lines, so `Output.Lines` is every line in the order read (an included
  file's after the line its `%INCLUDE` ends on, a file's trailing comment
  lines at its end, every open file's lines after a fatal message), which
  the code generator's `sourceLines` now takes in place of the joined
  `Text` (`endOf` scans the statement's own file, passing over a `%`
  statement's semicolon, so a statement with an `%INCLUDE` in its middle
  still ends at its own semicolon). `prep/include.go` obeys `%INCLUDE
  'file';` on tokens (BADINCLUDE skipping, as before, past the first
  semicolon on the `%`'s line or to its end, `skipBadStatement`; a
  replicated string or a bit string is BADINCLUDE too), the file's depth
  and `From` set, INCLDEPTH and INCLOPEN fatal and reading stopped
  (`input.stop`); `%INCLUDE module;` stays NOTIMPL for subtask 7. Every
  other `%` statement is reported NOTIMPL by `prep` once, at its `%`, and
  dropped through its semicolon (the source pass used to report it, and
  a `%THEN` inside a `%IF` statement too). A token names its `Text`
  (`lex.Token.Source`), and `Token.From` is replaced by the origin chain,
  `lex.Origin` (its `Maker`, `Replace` so far; the name replaced; `At`,
  where the maker stands; `Use`; `Outer`, the origin of the name it
  replaced), one per use; `lex.Dump` prints each link, so the golden
  dumps are unchanged but for the dropped `%THEN` message. Messages now
  come in the order text is read: a file's source-pass and lexer messages
  before an included file's. Every test helper of the passes after `prep`
  calls `prep.Process` on a file; the include tests moved from `source`
  to `prep` (`include_test.go`: Figure 7-1, nesting, the problems, files
  joined with a `%REPLACE` carried across, and that nothing is opened
  after a fatal message). PLI-INTERNALS.md's section 3 describes the new
  arrangement; its whole account of the preprocessor is the close-out's.
- **2026-11-30:** Subtask 3, variables, expressions, and assignment.
  `%DECLARE`/`%DCL` (`prep/declare.go`): elements factored to any depth,
  `FIXED` the default, `CHAR` accepted for `CHARACTER` as the program's
  declarations take it (*unconfirmed*); a precision or length, another
  word, two attributes, or an inner list's type differing from its outer
  one is PREPATTR; a second declaration (or a name twice in one statement)
  PREPDUP, naming the first's line; a `%REPLACE` name PREPREPLACE, and
  `%REPLACE` of a declared name too. A statement with any mistake declares
  none of its names. Variables live in a `scope`, the compilation's
  (`preprocessor.globals`) for now; subtask 6 gives each procedure its own.
  `%target = expr;` (`assignment`): the target must be a variable in scope
  (PREPUNDECL), the value converted to its type and cut by `cut`
  (PREPTRUNC, a warning: 255 characters, 31 bits; a shorter BIT value is
  padded with zeros on the right, as PL/I assigns to a fixed-length bit
  string). A failing statement assigns nothing. Statements are classified
  by shape (A.3): a name then `=` an assignment, a name then `:` a label
  (NOTIMPL, subtask 4), then the keyword: Table 20-1's words (and `ACT`,
  `DEACT`, `DCL`, `PROC`, `GO`, `THEN`, `ELSE`) not yet obeyed are NOTIMPL
  naming their subtask, any other word PREPSTMT; a `%` before no word is
  still left for the parser (the null statement is subtask 4's).
  Expressions are read by the parser's own grammar, `parse.Expression` (a
  new export, with `parse.Describe`), and computed by `prep/eval.go` on
  `value`s (`prep/value.go`: FIXED in an `int64` checked against
  9,999,999,999, strings and bit strings as Go strings), each failure a
  message that stops the statement (`failed`, recovered by `guarded`).
  The rules of A.4, with these choices (*govax*'s): a FIXED value as BIT is
  its magnitude in 31 bits, or more if it needs them (only an assignment
  cuts); `||` of two bit strings is a bit string, else both are made
  CHARACTER; `**` with a negative exponent or `0 ** 0` is PREPPOWER, and a
  power far past ten digits is FIXEDOVERFLOW without computing it; a
  string past 32,767 characters, PL/I's longest, is PREPLONG (so `COPY('A',
  9999999999)` is a message, not a hung compiler); a `BinaryNumber` is
  NOBINCONST, as in program text; structure, pointer, and `*` operands are
  PREPEXPR. A `%REPLACE` name stands for its constant (the review's
  question 7). Table 20-2's arithmetic, string, conversion, and time rows
  are `prep/builtins.go`'s table, each by Chapter 19's rule (MOD's `u -
  w*floor(u/w)`, `u` when `w` is 0; SEARCH and VERIFY on characters, a bit
  argument converted; the string functions on bit strings when every
  argument is one; TRANSLATE's `oldchars` COLLATE() when not given; TRIM of
  one or three arguments; BYTE modulo 128); ERROR, WARN, INFORM, LINE, and
  VARIANT are NOTIMPL until subtask 8. A built-in named without its
  parentheses is PREPBARE, with the wrong count PREPARGS, a bad argument
  PREPARGVALUE, SUBSTR outside its string PREPSUBSTR; a variable of a
  built-in's name hides it (PREPNOTFUNC if given arguments). DATE() and
  TIME() are `prep.Options.Compiled`'s: `prep.Process` now takes an
  `Options` (the opener and the time), which `pli.Compile` fills from its
  own. An active variable met in program text is NOTIMPL, once a name, and
  left as it is, until subtask 5 replaces it. New messages: PREPSTMT,
  PREPATTR, PREPDUP, PREPUNDECL, PREPREPLACE, PREPNOTFUNC, PREPBARE,
  PREPARGS, PREPARGVALUE, PREPEXPR, PREPLONG, PREPSUBSTR, PREPPOWER,
  PREPTRUNC, FIXEDOVERFLOW, ZERODIVIDE, CONVERSION. Tests:
  `prep/eval_test.go` (`TestDeclare`, `TestAssignment`, `TestTruncation`,
  `TestBuiltins` with the manual's examples, `TestStatements`,
  `TestMessagesPoint`).
- **2026-11-30:** Subtask 4, `%IF`, `%DO`, `%GOTO`, labels, and the null
  statement (`prep/control.go`). `statement` reads `%;` as the null
  statement and gives any other statement to `obey`, which tells it by
  shape and keyword and returns an `outcome`: inline, a `%DO` group opened,
  or a `%GOTO` taken. `%IF` reads its test to `THEN` or `%THEN`, computes it
  under `guarded`, converts it to BIT (true if any bit is 1), and runs one
  action (`action`: `%` optional, `;` the null statement, a labeled
  statement or `%END` PREPACTION); a test that fails takes neither branch.
  An `%ELSE` (`elseFollows`, only with its `%`, as A.5 says) belongs to the
  nearest `%IF`: after a taken THEN action that is a statement it is passed
  over at once; after one that opened a group the group counts it
  (`group.elses`, more than one when `%IF`s nest onto one group) and its
  `%END` passes it over; after a `%GOTO` it is text the jump passes. `%DO;`
  pushes a `group` (loop control PREPDOLOOP, the group opened anyway), `%END;`
  pops it (PREPEND with none), and the groups open at the end of the text are
  PREPOPEN at their `%DO`. Text control doesn't reach is passed over by a
  `passer`, which follows only the structure: a group whole (counting nested
  ones, an `%IF ... THEN DO;` among them; one the text ends in PREPOPEN), an
  `%IF` with its actions and its own `%ELSE`, labels; nothing in it is obeyed,
  its `%INCLUDE`s not read, its lines still recorded. `%GOTO label;` and `%GO
  TO label;` pass over the text with a passer looking for the label at the
  top level of the passed text, closing each real group whose `%END` they
  pass, and obey the statement after the label (`afterLabel`); a label met
  inside a group the search entered is PREPGOTO there (the search going on,
  so text after it may still be reached), one only behind or nowhere
  PREPGOTO at the `%GOTO`'s label, all the rest of the text passed over.
  Labels are recorded where first met, obeyed or passed (`labels`), only to
  word that message; a label met twice is no error (*govax*'s: the forward
  search finds the next). A stray `%THEN` or `%ELSE` is PREPTHEN or PREPELSE,
  its action passed over. Passing over a preprocessor procedure's body, whose
  statements need no `%`, is subtask 6's: until then a `%name: PROCEDURE` in
  passed text is one statement. New messages: PREPACTION, PREPTHEN, PREPELSE,
  PREPDOLOOP, PREPEND, PREPOPEN, PREPGOTO. Tests: `prep/control_test.go`
  (`TestIf`, `TestPassedOver`, `TestDo`, `TestGoto`,
  `TestControlMessagesPoint`); `testdata/replace.pli`'s `%IF` is now obeyed.
- **2026-11-30:** Subtask 5, replacement. `%ACTIVATE`/`%ACT` and
  `%DEACTIVATE`/`%DEACT` (`prep/activate.go`): elements as `%DECLARE`'s
  (a name or a parenthesized list, nested), `RESCAN` or `NORESCAN` after
  any element of `%ACTIVATE`, going to each name inside not given one; a
  name given both (inside and outside, or twice) is PREPRESCAN (*govax*'s).
  `%ACTIVATE` of a name that is no variable declares it `FIXED` with
  PREPIMPLICIT, once however often it is named; `%DEACTIVATE` of one is
  PREPUNDECL; a `%REPLACE` name is PREPREPLACE in either. A statement with
  any mistake changes nothing (but PREPIMPLICIT, a warning). Procedure names
  are subtask 6's. Replacement (`prep/replace.go`): `run` hands each
  replaceable identifier of program text (a `%REPLACE` name, or an active
  variable's) to `expand`. A variable's value becomes text (a `CHARACTER`
  value's characters, a `FIXED` value's 13-character conversion, a `BIT`
  value `'...'B`, the review's question 6), read by `source.Read` and
  `lex.Lex` as a file of its own whose messages go to a scratch list: any
  message (an unclosed string or comment, a number run into a name, ...) or
  a `%` token is PREPVALUE at the use, and the name stands for nothing. Each
  token made is placed at the use (`placed`, shared with `%REPLACE`'s
  `replaced`, moved here) with a new `lex.Origin` maker, `lex.Variable`, at
  the variable's declaration, its `Outer` the use's origin. A RESCAN value's
  replaceable tokens are expanded in turn, each by its own rule; a NORESCAN
  value goes in as it is, its `%REPLACE` names too (*govax*'s reading of "the
  resulting text is not rescanned", 20.2.3.3); a `%REPLACE` constant is never
  rescanned. Past `maxDepth` (50) replacements deep PREPDEPTH is reported
  once at the programmer's name, and nothing more in that use is replaced
  (so `'S + S'`, which doubles at every level, stops after 51 names, not
  2**50). The manual's 20.2.3.3 example gives `C = 1 + 2;` and, with B
  deactivated, `C = 1 + B;`. `lex.Dump` now prints each origin's name,
  `(variable T at 11:10)`, so `testdata/replace.tokens` changed with it.
  New messages: PREPIMPLICIT, PREPRESCAN, PREPVALUE, PREPDEPTH. Tests:
  `prep/replace_test.go` (`TestActivate`, `TestReplacement`,
  `TestReplacedVariablePlace`, `TestReplacementMessagesPoint`) and the
  golden `testdata/values.pli` (20.2.3.3's, 20.2.3.4's, and 20.2.1's
  examples, a rescan chain, a BIT value).
- **2026-11-30:** Subtask 6, preprocessor procedures (`prep/procedure.go`,
  `prep/invoke.go`). A definition, `%label: PROCEDURE [(params)]
  [STATEMENT] RETURNS(type);` (`PROC` too; STATEMENT and RETURNS in either
  order, *govax*'s), is read by `procedureStatement` from `afterLabel`, so
  the label is its name (a bare `%PROCEDURE` is PREPPROCNAME): its header
  (parameters once each, PREPDUP; RETURNS required, PREPRETURNS; a name
  already a procedure's or a global variable's PREPDUP, a `%REPLACE`
  name's PREPREPLACE), then its body a statement at a time through the
  `END` that ends no `DO` group or procedure inside it (`procedureBody`,
  `statementHead` looking past `%`, labels, `IF ... THEN`, and `ELSE`),
  nothing in it obeyed; a body the text ends in is PREPOPEN (whose text
  now names what is open, as PREPDUP's names what was declared), the
  statements it can't hold PREPINPROC (`refusedInProcedure`: `%INCLUDE`,
  `%REPLACE`, the listing controls, `%DICTIONARY`) and a definition inside
  it PREPNEST, both reported when it is defined and passed over when it
  runs. Each parameter's type is its body's first `DECLARE` of it
  (`parameterTypes`, read at definition), else CHARACTER (the review's
  question 9); that `DECLARE` is no second declaration (`variable.param`,
  `declared`). A procedure is active, RESCAN, once defined; `%ACTIVATE` and
  `%DEACTIVATE` take its name, `%DECLARE` and `%REPLACE` of it are PREPDUP
  and PREPREPLACE. Passed-over text (the `passer`) skips a definition whole,
  so a `%GOTO` from outside reaches no label in a body, though it may reach
  the definition's own label, which then defines it. A call (`call`) runs the
  body with the preprocessor's own machinery: `p.in` is a `tokenInput` over
  the body's tokens (an `input` recording no lines), the scope the
  parameters and locals only (a global is PREPUNDECL, its text saying why,
  `undeclared`), its own groups and labels; in a body every statement's `%`
  is optional (`runBody`; the passer and `elseFollows`, a bare `ELSE`
  taken, follow `inProcedure`). `RETURN (expr);` panics with `returned`,
  its value converted to RETURNS's type and cut (PREPTRUNC, now worded by
  its caller, `fitted`); a failing `RETURN` fails the calling statement;
  reaching the `END` is PREPNORETURN, the type's initial value; `RETURN`
  outside a procedure is PREPRETURN. From a preprocessor expression a
  procedure is a function reference (`apply`; a bare name, `name`, is a call
  with no arguments), its arguments expressions converted to the parameters'
  types, too many ignored. From program text (`invoke.go`) an active
  procedure's name is replaced by its value, lexed as a variable's
  (`valueTokens`, now of a value, a name, and a `lex.Origin` maker, the new
  `lex.Procedure`) and rescanned under RESCAN: positional arguments are the
  text between delimiters outside balanced parentheses (a `;` or the end
  before the `)` is EXPECTED, the call standing for nothing), each scanned
  for replacement first, its text the source's characters (`gap`: between
  tokens in one file in order the characters there, a line end a blank;
  otherwise one blank between tokens, nothing beside a delimiter; a
  procedure's value's tokens span the whole invocation, so the text passes
  over it); `()` is no arguments; a STATEMENT procedure then takes keyword
  arguments, each `NAME(text)` one argument, through the semicolon, which
  is dropped (PREPKEYWORD for a keyword naming no parameter or one given
  already, the first kept); an active name in keyword position is replaced
  and its value read as keyword arguments (20.2.2's warning). A name a
  replacement made takes its arguments only from that value (*govax*'s):
  `expand` and the new `rescan` read from a `tokenSource`, the input or a
  `sliceSource`. Limits: 200 calls deep, PREPDEPTH (its text now general),
  and 1,000,000 statements, PREPSTEPS (`stepLimit`, lowered by a test); past
  either, every call in progress ends quietly (`runaway`), and after
  PREPSTEPS none runs again (`exhausted`). New messages: PREPPROCNAME,
  PREPRETURNS, PREPNEST, PREPINPROC, PREPRETURN, PREPNORETURN, PREPKEYWORD,
  PREPSTEPS. Tests: `prep/procedure_test.go` (`TestProcedureCalls`,
  `TestProcedureDefinitions`, `TestProcedureInvocation`,
  `TestStatementOption` with the manual's APPEND invoked its three ways,
  `TestProcedureLimits`, `TestProcedureOrigin`,
  `TestProcedureMessagesPoint`) and the golden `testdata/procedures.pli`
  (20.2.3.18's Fibonacci and A1, 20.2.2's APPEND).
- **2026-11-30:** Subtask 7, text library modules. `%INCLUDE module;`
  (`prep/include.go`) now asks the Opener, which gains `OpenModule(module,
  from)` (`source.Opener`), for the module, named in capitals as the lexer
  gives it; a module counts toward the four levels as a file does (the
  User's Guide's INCDEPTH: "INCLUDE files and/or modules"), and one in a
  `%IF` not taken is never asked for. An error wrapping the new
  `source.ErrNoModule` is INCLMODULE, any other INCLLIBRARY (new: a library
  in the search that can't be read or isn't a text library), both fatal,
  reading stopped, as the User's Guide's LIBLOOKUP and LIBERROR are; with
  no Opener a module is INCLLIBRARY. The search is shared with FORTRAN's
  INCLUDE '(module)' (`dclcmd/includelib.go`, out of `fortran.go`):
  `textLibraries.find` searches the `/LIBRARY` libraries in order, the
  logical name's (process, job, group, system tables, the first defining
  it, each equivalence in turn), the SYS$LIBRARY library, then the built-in
  modules, by `moduleSearch`, a row per language (`fortranModuleSearch`:
  FORT$LIBRARY, FORSYSDEF.TLB, `sysdef.Module`; `pliModuleSearch`:
  PLI$LIBRARY, PLISYSDEF.TLB, no built-ins until Phase 130); the 1983
  manual's 3.3 gives PL/I's search, its order of `/LIBRARY` elements in
  the `+` list irrelevant to where they are searched. `readTextLibrary`
  is now a `Context` method. The PLI command keeps each `/LIBRARY` library
  it reads and checks (`pliIncludes.libraries`); a module's file is named
  `LIB.TLB;1(NAME)`, and a `%INCLUDE 'file';` inside it is in the
  library's directory, as FORTRAN's. Tests: `prep`'s `TestIncludeModules`
  and `TestIncludeProblems`' module cases, `dclcmd`'s
  `TestPLIIncludeModules` (the whole search, a module from the first
  library having it, INCLMODULE, a bad PLI$LIBRARY); FORTRAN's library
  tests unchanged. PLI-MANUAL.md's chapter 4 and HELP PLI describe the search.
- **2026-11-30:** Subtask 8, the diagnostics statements, `LINE()`,
  `VARIANT()` and `/VARIANT`, the listing record, and `%DICTIONARY`
  (`prep/diagnostics.go`, `prep/listing.go`). `%INFORM`, `%WARN`,
  `%ERROR`, and `%FATAL` (`userDiagnostic`): the expression's value as
  CHARACTER, cut silently to 64 characters, is `%PLIG-s-USERDIAG, text` at
  the statement's `%`, its severity the statement's through the new
  `diag.List.ReportAs` (the table's USERDIAG is informational); counted in
  `preprocessor.users` for `ERROR()`, `WARN()`, and `INFORM()` (the user's
  own only, the review's question 10), and in the summary as any message;
  a failing expression gives only its failure's message. After a `%FATAL`'s
  message `fatal` stops the compilation's own input (`preprocessor.files`,
  which `in` is but while a procedure runs) and, in a procedure, ends every
  call in progress as PREPSTEPS does; nothing open at the end is then
  reported (`unclosed`), the same after INCLOPEN, INCLDEPTH, and the rest.
  `LINE()` is the line the compilation's text has been read to
  (`input.last`, the file input's, so a procedure's call sees its caller's):
  an assignment's or a diagnostic statement's semicolon, as Table 20-2 says,
  but an `%IF`'s test is computed at its THEN (*govax*'s; A.9 left it
  *unconfirmed*), and a program-text invocation at its `)` or, under
  STATEMENT, its semicolon. `VARIANT()` is `prep.Options.Variant`, from
  `pli.Options.Variant`, from the PLI command's `/VARIANT[=string]`
  (`console.dcl`'s qualifier 3405, `$string`, empty default: an unquoted
  value in capitals, a quoted one as typed; `dclcmd.PLIOptions.Variant`;
  `govax pli --variant`, passed quoted, so as typed); HELP PLI has its
  qualifier line and example 7. The built-in table's `later` field and its
  NOTIMPL are gone: every row of Table 20-2 is computed. The listing
  controls (`listingControl`) are recorded in `Output.Controls`: each
  `Control` its keyword, `%TITLE`'s or `%SBTTL`'s text (an expression, cut
  silently to 30), where its `%` stands, and the line its semicolon is on;
  `%[NO]LIST_x` and `%PAGE` take nothing before the semicolon (EXPECTED);
  those passed over aren't obeyed so aren't recorded; none are refused
  but in a procedure's body (PREPINPROC, as before). `%DICTIONARY` is NOCDD
  (an error, its statement passed over). With every statement of Table
  20-1 obeyed, `statementKeywords` is gone; an unknown word is PREPSTMT.
  Each line's marks (`Output.Marks`, parallel to `Lines`; a `Mark` is a
  set, the listing choosing what to print): the input notes how each line's
  tokens were read (`input.note`, `touched`): used, passed over (while a
  passer reads: `passer.next` and `peek`, the `%GOTO` search's own reads,
  and `passElse`, the new way an `%ELSE` after a taken THEN action is read
  and passed, so its line is passed over too), or defined (while
  `procedureBody` reads). `*` is a line passed over and not used, `P` one
  read by a definition (with `*` too when the definition is passed over,
  A.10's *unconfirmed* question settled that way), `I` an included line,
  `|` a line with no tokens whose file text isn't blank but whose
  characters in the `Text` are (a comment; a string's continuation line has
  characters there, so isn't). A line with a used token and a passed one
  (`%THEN %ERROR ...;` with the action not taken) is used, unmarked.
  `pli.Result.Preprocessed` hands the whole `prep.Output` on for the
  listing (Phase 132). New messages: USERDIAG, NOCDD. Tests:
  `prep/diagnostics_test.go` (`TestUserDiagnostics`, `TestFatal` with
  3.5's prime-time example, `TestLine`, `TestVariant` with 20.2.4.4's
  example, `TestListingControls`, `TestMarks`), `TestBuiltins`' LINE and
  VARIANT rows, `diag`'s `TestReportAs`, `pli`'s
  `TestCompileUserDiagnostics` (PLI-MANUAL.md's chapter 4 example),
  `TestDispatch_pli`'s `/VARIANT` forms, and `cmd/govax`'s
  `TestPLICommand`. PLI-MANUAL.md's chapter 3 (`/VARIANT`) and chapter 4 (the
  user's messages, the built-ins, the listing controls, `%DICTIONARY`)
  describe them.
- **2026-11-30:** Subtask 9, end to end. Three programs join
  `testdata/pli`: `ppfib.pli`, 20.2.3.18's working example as the manual
  prints it (OCR corrected), printing 89, 144, 233, and `Fibonacci Test` as
  the manual says; `activate.pli`, 20.2.3.3's `%ACTIVATE` example (C is
  `1+2`, then `1+B`), 20.2.3.4's `%DEACTIVATE` example corrected as A.12
  says (B deactivated before the program assigns to it), and 20.2.3.18's
  A1 invoked bare from program text (12); and `prepgen.pli` (with
  `prepdefs.inc`), conditional compilation and generated code: declarations
  chosen by a `%REPLACE` name used in `%IF`, an include file guarded so a
  second `%INCLUDE` of it reads nothing, a table's eight assignments made
  by a recursive STATEMENT procedure, a STATEMENT procedure invoked with
  keyword arguments in either order and with positional ones, program text
  from COPY, SUBSTR, TRANSLATE, TRIM, and LENGTH, a `BIT` variable tested,
  and text passed over by `%IF` and by a forward `%GOTO` to a labeled null
  statement. Writing it showed three rules a program must mind, each as
  the manual has it and none a govax bug: a guard tested as `^FLAG` is
  always true once `'1'B` is assigned (a `BIT` variable is `BIT(31)`, so
  the `^` has thirty 1 bits; the guard is `FLAG = '0'B`); `%GOTO` goes only
  forward, so a preprocessor loop is recursion; and an argument from
  program text is text converted to the parameter's type, so
  `TABLESIZE-1` there is CONVERSION while `TABLESIZE` (a `%REPLACE` name
  replaced first) is 8. `testdata/pli/variants` is programs built in
  variants (`TestPLIVariants`, `internal/console/pliprograms_test.go`): each
  line of `builds.txt` a build (program, expected file, PLI's qualifiers),
  its file what PLI says followed by what RUN prints, MACRO and LINK
  silent; `copyPLIIncludes` now takes its directory. `greeting.pli` is
  20.2.1's compilation control and 20.2.4.4's `SPECIAL.SRC`, the prime-time
  `%FATAL` and DATE() left out so every build prints the same, and the
  run-time `||` (not yet compiled) built by the preprocessor instead; six
  builds: no `/VARIANT`, an empty one, NORMAL, `special` unquoted (SPECIAL,
  its `%INFORM` and the included file), `"NONE"` (the null `%THEN`, no
  messages), and `"Test"` quoted (as typed: the `%WARN`, its summary, and
  the unknown variant's greeting). The manual's APPEND example (20.2.2)
  stays in `prep`'s golden `procedures.pli`: its text needs VARYING,
  LENGTH, SIZE, `||`, and SIGNAL, which the compiler doesn't have yet.
- **2026-11-30:** Subtask 10, the close-out. PLI-MANUAL.md's chapter 4 is now
  the preprocessor's whole chapter, in sections: 4.1 free form and
  comments, 4.2 `%INCLUDE`, 4.3 `%REPLACE`, 4.4 variables and expressions
  (the three types, the operators, Table 20-2 as a table), 4.5
  replacement (ACTIVATE.PLI and its run), 4.6 `%IF`, `%DO`, and `%GOTO`
  (GREETING.PLI built three ways, each compilation's messages as govax
  printed them), 4.7 procedures (PPFIB.PLI and its run; the STATEMENT
  option), 4.8 the user's messages, 4.9 the listing controls, and 4.10
  the things to watch (the BIT guard, forward `%GOTO`, arguments as text,
  quotes); section 17 gains the preprocessor's choices, and the status
  note at the top is brought up to date. PLI-INTERNALS.md's section 6 is
  the preprocessor as an interpreter: working on tokens, the input's stack
  of frames, a statement at a time with `failed` and `guarded`, values and
  `parse.Expression`, replacement and the origin chain (PPFIB's golden
  tokens), the passer, procedures as an interpreter inside the
  interpreter (`tokenInput`, `returned`), and what is left; its status,
  section 2's driver, section 3's last paragraph, and 5.1 point to it.
  HELP PLI's description no longer calls the preprocessor future, and a
  new topic, PLI Preprocessor, lists the statements, the built-ins, an
  example, and the things to watch (`helplib.hlb` rebuilt). `prep`'s
  `doc.go` lost its last "later". PLAN.md and CLAUDE.md summarize the
  phase.
