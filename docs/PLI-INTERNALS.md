# Inside govax's PL/I

This is a guided tour of govax's PL/I compiler and its run-time library,
PLIGRTL, for someone who wants to know how they work, or to write a
compiler of their own for the VAX under VMS. No knowledge of compiler
writing is assumed: each section explains the idea first, then shows how
govax does it, with a small PL/I example followed through. It is written
with the compiler, a phase at a time
(`docs/planning/PHASE-119 - PLI support.md` lays out the program; its
Part B holds the decisions this tour refers to). The user's side is the
[govax PL/I User's Manual](PLI-MANUAL.md). The FORTRAN compiler has a tour of its
own, [Inside govax's FORTRAN](FORTRAN-INTERNALS.md); the two compilers
share their shape, and this tour points to the FORTRAN one where a
mechanism is the same.

> **Status (2026-12-02).** The program is done (Phases 119 to 137): the
> whole compiler, PLIGRTL, PCALC, and the extensions from IBM's PL/I.
> Sections 1 and 2 describe the design; section 3 is the source pass,
> section 4 follows one program through every pass, sections 5 to 20 each
> describe one phase's part of the language and its library, section 21
> the round that ran the corpus on a real VAX, and section 22 is a map of
> the source.

## Contents

1. [What a compiler does](#1-what-a-compiler-does)
2. [The shape of govax's PL/I](#2-the-shape-of-govaxs-pli)
3. [Source text and `%INCLUDE`](#3-source-text-and-include)
4. [One program through every pass](#4-one-program-through-every-pass)
5. [Declarations, scope, and storage](#5-declarations-scope-and-storage)
6. [The preprocessor](#6-the-preprocessor)
7. [Arithmetic and packed decimal](#7-arithmetic-and-packed-decimal)
8. [Strings, bits, and pictures](#8-strings-bits-and-pictures)
9. [Blocks, frames, and calls](#9-blocks-frames-and-calls)
10. [Storage classes and based data](#10-storage-classes-and-based-data)
11. [Conditions and ON-units](#11-conditions-and-on-units)
12. [Stream I/O and PLIGRTL's files](#12-stream-io-and-pligrtls-files)
13. [Record I/O and ENVIRONMENT](#13-record-io-and-environment)
14. [VMS: modules, services, and `*` extents](#14-vms-modules-services-and--extents)
15. [The optimizer](#15-the-optimizer)
16. [Listings and the debugger](#16-listings-and-the-debugger)
17. [A whole program: PCALC](#17-a-whole-program-pcalc)
18. [Data-directed I/O: GET and PUT DATA](#18-data-directed-io-get-and-put-data)
19. [The errata](#19-the-errata)
20. [Complex data](#20-complex-data)
21. [On a real VAX](#21-on-a-real-vax)
22. [A map of the source](#22-a-map-of-the-source)

## 1. What a compiler does

A compiler turns a program written for people into one written for a
machine. It doesn't do it in one step: it works in **passes**, each
reading what the one before it made and handing on something a little
closer to the machine. govax's PL/I compiler has these:

```text
 METRIC.PLI
     |
     v
 source text ----- each file's lines become one stream of characters,
     |             each remembering its file, line, and column; comments
     |             are removed
     v
 lexer ----------- characters become tokens: names, numbers, strings,
     |             operators, punctuation
     v
 preprocessor ---- PL/I's compile-time language runs: %DECLARE, %IF,
     |             %DO, %PROCEDURE, %REPLACE rewrite the program's tokens;
     |             %INCLUDE pulls in other files (read by the two passes
     |             above when the preprocessor reaches them)
     v
 parser ---------- tokens become a tree of statements and expressions
     |             (the "syntax tree"), following PL/I's grammar
     v
 semantic analysis  every name is found in its block, every declaration
     |             is completed by PL/I's defaults, every operation is
     |             given its type, and storage is laid out
     v
 lowering -------- the tree becomes simple steps in "basic blocks"
     |             (the IR): conversions, string moves, and run-time
     |             library calls made explicit
     v
 optimizer ------- (optional) the steps are improved
     v
 code generator -- the steps become VAX instructions, written as
     |             MACRO-32 source text
     v
 METRIC.MAR  --MACRO-->  METRIC.OBJ  --LINK-->  METRIC.EXE
```

The passes up to semantic analysis are the **front end**: they know PL/I
but not the VAX. Lowering and code generation are the **back end**: they
know the VAX, and not PL/I's syntax. The IR (intermediate
representation) between them is their contract.

## 2. The shape of govax's PL/I

Each pass is a Go package under `internal/pli`, with a `doc.go` that
explains it with an example: `source`, `prep`, `lex`, `ast`, `parse`,
`sema`, `ir`, `opt`, and `codegen`, with `diag` for messages and
`internal/pli` itself the driver that runs them in order. The compiler
knows nothing of govax's machine or files; the PLI command
(`internal/dclcmd/pli.go`) reads the source, assembles the MACRO the
compiler returns, and writes the object (and with `/MACRO` the MACRO
file), so each pass is tested on programs held in memory.

The MACRO writer and the instruction list the code generator fills are
shared with the FORTRAN compiler, in `internal/macgen`, because they know
nothing of either language: MACRO's column layout and line length, and
the work of choosing short or long branches, which MACRO checks but won't
do for you.

PLIGRTL, the run-time library, is MACRO-32 source in `internal/plirtl`,
assembled and linked by govax's own MACRO and LINK into a shareable image
that is built into govax and copied to the system volume, as FORTRAN's
FTNRTL is. The compiled program calls it for the work too large to write
in line each time: stream I/O, files, conversions between strings and
numbers, ON-unit dispatch, and storage areas.

Three things make PL/I's back end different from FORTRAN's, and later
sections explain each:

- **Blocks and frames.** Every PL/I procedure is recursive, and its
  variables are AUTOMATIC by default: a new set for each call, in the
  call's stack frame. A procedure inside another reaches its parent's
  variables through a **static link**, the parent frame's address.
- **The VAX's business instructions.** PL/I's FIXED DECIMAL is the VAX's
  packed decimal, computed by instructions like `ADDP4` and `MULP`, and
  PL/I's pictures are formatted by `EDITPC`, an instruction designed for
  exactly that.
- **ON-units.** PL/I's `ON ZERODIVIDE ...` is built on VMS's condition
  handlers: a block with ON statements has PLIGRTL's handler in its
  frame, which finds and runs the right ON-unit when VMS signals a
  condition.

### What exists so far

Phase 119 built the pieces every later phase stands on:

- **The driver**, `internal/pli` (`compile.go`): `Compile(Options,
  []File) Result` runs one compilation, of one file or of several the
  command joined with `+`, and returns the MACRO file's text and the
  messages. Phase 119's driver ran only the source pass and wrote every
  line read as a numbered comment, a module MACRO assembled to nothing;
  since Phase 120 it runs every pass but the optimizer (the
  preprocessor since Phases 121 and 122), and the MACRO file holds the program's code with each line
  as a comment before it (since Phase 132, in the routine whose code it
  starts, numbered as the listing numbers it, with repeat marks;
  `codegen/source.go`). The MACRO file is laid out by
  `internal/macgen`'s `Writer` and `Code` (since Phase 120), which
  FORTRAN's code generator uses too; `macgen` also holds the branch passes
  the PL/I optimizer shares (section 15).
- **The messages**, `internal/pli/diag`: one table of identifiers,
  severities, and texts (`messages.go`); a `Message` prints as
  `%PLIG-E-NOTIMPL, ...` with the line quoted and a caret under the
  column; a `List` collects a compilation's messages, says whether it
  failed (an E or F message), and makes the closing `%PLIG-I-SUMMARY`,
  written only when there was something to report.
- **The source pass**, `internal/pli/source` (section 3).
- **The command**, `internal/dclcmd/pli.go`: it reads the sources from a
  volume or the host, gives the compiler an `Opener` that finds
  `%INCLUDE` files (`pliIncludes`), and writes the outputs. Since Phase
  132 that is the object by default, as VAX-11 PL/I's: `pliobject.go`
  hands the compiler's lines to govax's MACRO (`internal/asm`) in memory
  (`compiledobject.go`, which the FORTRAN command shares since Phase 138),
  with the system macro library, and writes the object with the MACRO
  command's own writer (`writeObjectModule`), its language processor
  header `GOVAX PL/I`. Any message from that assembly is a COMPILERBUG,
  reported before anything is written. `/MACRO` writes the MACRO file
  too. An object writer of the compiler's own would be an assembler
  again: the code generator's operands are MACRO text. The compiler
  never touches a file itself.

### How PLIGRTL is built and found

PLIGRTL is built the way a VMS programmer would build a shareable
image, but by Go code, so the build is part of `go generate` and the
result is the same on every machine:

```text
  mar/plirtl_vector.mar --MACRO--> PLIRTL_VECTOR.OBJ    --+
 mar/plirtl_control.mar --MACRO--> PLIRTL_CONTROL.OBJ   --+
    mar/plirtl_file.mar --MACRO--> PLIRTL_FILE.OBJ      --+
  mar/plirtl_stream.mar --MACRO--> PLIRTL_STREAM.OBJ    --+
   mar/plirtl_print.mar --MACRO--> PLIRTL_PRINT.OBJ     --+
 mar/plirtl_getlist.mar --MACRO--> PLIRTL_GETLIST.OBJ   --+--LINK/SHAREABLE--> plirtl.exe
    mar/plirtl_edit.mar --MACRO--> PLIRTL_EDIT.OBJ      --+
 mar/plirtl_convert.mar --MACRO--> PLIRTL_CONVERT.OBJ   --+
         ... bits, picture, string, storage, condition, goto,
             record, env, filebif, data, complex
                         plirtl.opt (clusters, GSMATCH) --+
```

`internal/rtlbuild` does this for both run-time libraries: given a
`Library` (its name, options file, sources, and a fixed link time), it
assembles each module with `internal/asm` and links them with
`internal/link`, as `LINK/SHAREABLE/NOSYSLIB` would. `go generate
./internal/plirtl` (the `mkplirtl` command) writes the result to
`plirtl.exe`, which is committed and embedded in govax; a test,
`TestCommittedImage`, builds it again and checks that nothing changed, so
the committed image can't drift from its sources.

The first module in the image is the **transfer vector**
(`plirtl_vector.mar`): one small entry per routine, each an entry mask
and a jump to the routine. A program linked against the library calls
the entry, never the routine, so the routines can move as the library
grows while every entry stays where it was. That, with `GSMATCH=LEQUAL`
in the options file, is what lets a program linked today run with a
later library. The vector holds 87 entries, at offsets 0 to 688 (PLI-MANUAL.md's
chapter 14 lists every one with its arguments): `PLIG$VERSION`
(offset 0), `PLIG$STOP` (8), the first PUT LIST's calls, `PLIG$PUT_BEGIN`
(16), `PLIG$PUT_ITEM` (24), and `PLIG$PUT_END` (32), which a program
compiled before files were written calls for PUT LIST to SYSPRINT, in
`plirtl_stream.mar` (section 12); the conversions between packed decimal
and floating point the VAX has no instruction for, `PLIG$CVT_PF` (40)
and `PLIG$CVT_FP` (48), in `plirtl_convert.mar`; the operations on
bit strings longer than a longword, `PLIG$BIT_MOVE` (56), `PLIG$BIT_OP`
(64), `PLIG$BIT_CMP` (72), and `PLIG$BIT_ANY` (80), in
`plirtl_bits.mar`; and the conversions between numbers, characters, and
bits, `PLIG$CVT_TEXT` (88), `PLIG$CVT_FROM_TEXT` (96),
`PLIG$CVT_BITS_TO_L` (104), `PLIG$CVT_L_TO_BITS` (112),
`PLIG$CVT_BITS_TEXT` (120), and `PLIG$CVT_TEXT_BITS` (128), in
`plirtl_convert.mar`; and the pictures', `PLIG$PIC_EDIT` (136),
`PLIG$PIC_VALUE` (144), and `PLIG$PIC_VALID` (152), in
`plirtl_picture.mar`; and the string built-ins', `PLIG$INDEX` (160),
`PLIG$SEARCH` (168), `PLIG$VERIFY` (176), `PLIG$COPY` (184),
`PLIG$TRANSLATE` (192), and `PLIG$TRIM` (200), in `plirtl_string.mar`;
`PLIG$ERROR` (208), in `plirtl_control.mar`; ALLOCATE's and FREE's,
`PLIG$ALLOCATE` (216) and `PLIG$FREE` (224), in `plirtl_storage.mar`; and
the conditions', `PLIG$ON` (232), `PLIG$REVERT` (240), `PLIG$HANDLER`
(248), `PLIG$RESIGNAL` (256), `PLIG$ONCODE` (264), `PLIG$ONFILE` (272),
`PLIG$ONKEY` (280), `PLIG$MAIN_HANDLER` (296), and `PLIG$FINISH` (304), in
`plirtl_condition.mar`, and the non-local GOTO's, `PLIG$GOTO` (288), in
`plirtl_goto.mar` (section 11); and stream I/O's (section 12),
`PLIG$IO_BEGIN` (312), `PLIG$IO_PUT` (320), `PLIG$IO_END` (328), and
`PLIG$IO_GET` (352), in `plirtl_stream.mar`, `PLIG$OPEN` (336) and
`PLIG$CLOSE` (344), in `plirtl_file.mar`, and `PLIG$LINENO` (360),
`PLIG$PAGENO` (368), and `PLIG$SET_PAGENO` (376), in `plirtl_print.mar`;
record I/O's (section 13), READ, WRITE, REWRITE, and DELETE (384 to 408)
in `plirtl_record.mar` and the file-handling built-in subroutines (416 to
456) in `plirtl_filebif.mar`; GET and PUT DATA's (464 to 488, section 18)
in `plirtl_data.mar`; DATE and TIME (496, 504) and IBM's string,
DATETIME, and CONVERSION built-ins (512 to 584, section 19); and complex
arithmetic's (592 to 688, section 20) in `plirtl_complex.mar`.
A routine one module calls in another without its
being part of the interface, as PUT LIST calls `PLIG$$EDIT_NUMBER`, has
a global name with two dollar signs and no vector entry.

When RUN activates a program, or LINK resolves its symbols, the library
is looked for where VMS would look: a logical name `PLIGRTL`, then
`SYS$SHARE:PLIGRTL.EXE`, then the host library directory. Only if
none of those has it is the built-in image used. That last step is a
table, `internal/builtinimage`'s `Images`: each row an image's name, the
symbol prefix LINK asks it about (`PLIG$`), and its bytes. FTNRTL is the
table's first row and PLIGRTL its second. Because the built-in copy
comes last, anyone can change the MACRO sources on the system volume,
run `SYS$SOURCES:BUILDPLIGRTL.COM`, and their own build is used from then
on.

## 3. Source text and `%INCLUDE`

The first pass, `internal/pli/source`, turns a source file into one
sequence of characters for the passes after it. It does two jobs: it
takes out comments, and it settles what a line end means. The rules are
the 1983 manual's 7.2 and 7.4. The files `%INCLUDE` names are the
preprocessor's to bring in (the end of this section).

**Why a pass of its own?** A lexer wants to look at characters and say
"this is a name, this is a number." It doesn't want to know that the
characters came from a file included by another, that a comment ran
across two lines, or which column a character was in. But the messages a compiler writes
must know exactly that, to quote the line the programmer wrote and point
at the right column. So the source pass hands on a `Text` with two
parallel slices: `Chars`, the characters, and `Pos`, where each one came
from (its `Line`, which knows its file and number, and its column). Any
later pass that has the index of a character can say where it was
written.

**Reading a file as cells.** `newFrame` turns a file into one long slice
of cells, each a character and its position, every line's characters
followed by a newline cell. A comment or a string can then be scanned
across lines as simply as within one: the scanner just walks the slice.
The main loop (`readFile`) looks at each cell and does one of three
things: `/*` starts a comment, an apostrophe starts a string, and
anything else is copied to the `Text` as it is, `%` statements included.

**Comments** become one blank, at the position of their `/*`, because a
comment separates tokens (`DECLARE/*COUNTER*/A` declares `A`). The
scanner finds the first `*/` after the `/*`, which is why PL/I's
comments don't nest. A comment that runs to the end of the file is
reported there, `UNCLOSEDCOMMENT`, rather than swallowing a file joined
to it with `+`.

**Line ends** become newline characters, which the lexer will treat as
blanks: PL/I is free-form, and a statement may span lines. The one
exception is inside a string constant, the only token that may span
lines: the source pass drops the line end, and the string goes on with
the next line's first column. To do that it has to know where strings
start and end, so it scans them, an apostrophe to the next lone
apostrophe (two together are one apostrophe inside the string). It
leaves the doubled apostrophes for the lexer to turn into one.

**`%INCLUDE 'file';`** may stand anywhere, between statements or in the
middle of one, and brings another file's text in where it stands. It is
the preprocessor's to obey (`internal/pli/prep`, `include.go`), because
a `%INCLUDE` in a branch of `%IF` that isn't taken mustn't be read at
all, and only the preprocessor knows which branches are taken. So the
preprocessor drives the reading (`input.go`): it reads the first file
the command named, through this pass and the lexer, and hands out its
tokens; at an `%INCLUDE` it asks its `Opener` for the file (the command's
Opener finds a name without a type as `.PLI`, in the including file's
directory), reads it the same way, with a depth one more than the file
that included it, and hands out its tokens before going on with the rest
of the including file. At the end of a file the command named, it reads
the next one joined to it by `+`. At most four levels of `%INCLUDE` are
allowed (`MaxIncludeDepth`, the manual's limit). A file that can't be
read, or a fifth level, is a fatal message (`INCLOPEN`, `INCLDEPTH`), and
reading stops.

Here it is on a small program. SIEVE.PLI:

```pli
SIEVE: PROCEDURE OPTIONS(MAIN);   /* primes
                                     below LIMIT */
%INCLUDE 'LIMITS';
    PUT SKIP LIST('DONE');
END SIEVE;
```

and LIMITS.PLI:

```pli
DECLARE LIMIT FIXED BINARY(31) STATIC INITIAL(100);
```

SIEVE.PLI's `Text`, as a Go string, is:

```text
"SIEVE: PROCEDURE OPTIONS(MAIN);    \n%INCLUDE 'LIMITS';\n    PUT SKIP LIST('DONE');\nEND SIEVE;\n"
```

The comment is one blank, and line 1's line end went with it, since it
was inside the comment. The `%INCLUDE` statement is still there, for the
preprocessor; LIMITS.PLI is a `Text` of its own, read only when the
preprocessor obeys the statement. Each token remembers its `Text`
(`lex.Token.Source`) and where its first character came from: the `P` of
`PROCEDURE` is SIEVE.PLI line 1, column 8; the `D` of `DECLARE` is
LIMITS.PLI line 1, column 1; the `P` of `PUT` is SIEVE.PLI line 4, column
5. The parser sees `SIEVE : PROCEDURE ... ; DECLARE LIMIT ... ; PUT ...`,
the `%INCLUDE` gone and LIMITS.PLI's tokens in its place.

As it hands out each file's tokens, the preprocessor records the lines
they came from (`prep.Output.Lines`): every line in the order it was
read, an included file's lines after the line that included them, each
knowing how deep its file is included. The driver writes them into the
MACRO file as comments (`;1   1  DECLARE LIMIT ...` for a line included
one deep), and the listing (section 16) is made from the same lines.

**The preprocessor's place.** PL/I's other `%` statements (`%DECLARE`,
`%IF`, `%DO`, `%REPLACE`, ...) are a small programming language that
runs at compile time and rewrites the program's text. That is the
preprocessor's work, a pass of its own between the lexer and the parser
(Decision 5), which section 6 describes.

## 4. One program through every pass

This section follows one small program from its text to the lines it
prints, a pass at a time, showing what each pass makes of it. The
program is the one the user's manual starts with, SQUARES.PLI:

```pli
SQUARES: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31);
    DO I = 1 TO 5;
        PUT SKIP LIST(I, I*I);
    END;
END SQUARES;
```

Every picture below is real: each pass's package has the program in its
`testdata` directory as `squares.pli`, beside the pass's output for it,
and the pass's tests compare the two (`go test ./internal/pli/lex
-update` and the like rewrite them after a deliberate change). Each pass
has a `doc.go` that explains it at more length.

The compiler as it stands compiles a subset of the language, chosen so
that every pass has something to do: one external procedure with
`OPTIONS(MAIN)`; `FIXED BINARY(p)` and `CHARACTER(n)` variables in the
frame, with `INITIAL`; assignment; `+ - * /`, comparisons, and `& | ^`;
`IF`, `DO;`, `DO WHILE`, and `DO i = m TO n BY k`; `PUT [SKIP] LIST`;
`RETURN`, `STOP`, and `%INCLUDE`. Anything else the parser recognizes
and semantic analysis reports as not implemented yet, by name
(`%PLIG-E-NOTIMPL, the FLOAT attribute is not implemented yet`), so the
compiler never writes wrong code for something it doesn't know.

### 4.1 Source text

The source pass (section 3) has little to do here: no comments, no
`%` statements. It makes the file one `Text`, its line ends newline
characters, each character remembering its line and column.

### 4.2 The lexer: characters into tokens

`internal/pli/lex` reads the `Text` a character at a time and groups the
characters into **tokens**. The first lines of its output for SQUARES,
each token's line and column, kind, and value:

```text
1:1    identifier   SQUARES
1:8    :
1:10   identifier   PROCEDURE
1:20   identifier   OPTIONS
1:27   (
1:28   identifier   MAIN
1:32   )
1:33   ;
2:5    identifier   DECLARE
2:13   identifier   I
2:15   identifier   FIXED
2:21   identifier   BINARY
2:27   (
2:28   number       31  p=2 q=0
2:30   )
2:31   ;
```

Two things stand out. First, `PROCEDURE`, `DECLARE`, and `FIXED` are
plain identifiers. PL/I reserves no words: a variable may be named `IF`
or `END`, and `IF IF = THEN THEN THEN = ELSE;` is a legal statement. So
the lexer can't know whether a word is a keyword; it leaves that to the
parser, which asks `Token.Is("DECLARE")` only where a keyword may stand.
Second, a number keeps its **precision** and **scale**, its count of
digits and the count after a decimal point (`p=2 q=0` for 31), because
in PL/I a constant's type comes from how it was written: `31` is FIXED
DECIMAL(2,0), and `31.0` would be FIXED DECIMAL(3,1).

### 4.3 The parser: tokens into a tree

`internal/pli/parse` is a **recursive-descent** parser: a Go function per
construct, each calling the others for the parts it holds. `do` parses a
DO statement by calling `expression` for its start and limit and `group`
for the statements up to its END. It makes a **syntax tree**
(`internal/pli/ast`), whose dump for SQUARES is:

```text
1:1    PROCEDURE SQUARES OPTIONS(MAIN)
2:5      DECLARE
2:13       I FIXED BINARY(31)
3:5      DO I = 1 TO 5
4:9        PUT SKIP LIST(I, (I * I))
5:5      END
6:1    END SQUARES
```

The indentation is the tree's shape: the DO statement owns the PUT, the
procedure owns the DO. The parentheses round `I * I` are the dump's way
of showing a node of the tree, an Infix node holding the operator and
two Name nodes; the program had none.

Since no word is reserved, the parser decides what a statement is by its
shape. A statement that begins with a reference followed by `=` or a
comma is an assignment (`assignmentAhead`); otherwise its first word
names it. `DO I = 1 TO 5;` begins with `DO`, followed by `I`, not by
`=`, so it is a DO statement; `DO = 1;` would assign to a variable named
DO. Inside the DO, the expression `1` ends at `TO`, because an
identifier can't follow an operand in an expression. The same fact
settles `IF (A) = B THEN ...`, which begins like an assignment to an
array named IF: a THEN after an operand, at parenthesis level 0, can't
be in an assignment's expression, so the statement is an IF
(`thenAfterOperand`); `IF(1) = 2;` and `IF(1) = THEN;` stay
assignments.

The tree says only what was written, never what it means. `I` is a
Name; whether it is a variable, and of what type, is the next pass's
question. `FIXED BINARY(31)` is kept as two words with an argument, not
yet a type.

### 4.4 Semantic analysis: names and types

`internal/pli/sema` gives the tree its meaning. Its dump of SQUARES:

```text
1:1    PROCEDURE SQUARES OPTIONS(MAIN) frame 4
2:13     I  FIXED BINARY(31)  at -4
3:5      DO I = 1:BIN(5) TO 5:BIN(5)
4:9        PUT SKIP(1) LIST(I, (I * I):BIN(31))
5:5      END
6:1    END SQUARES
```

Each line of it is a rule of the language applied:

- **The symbol table.** The procedure is a **block**, and a block has a
  table of the names declared in it. A DECLARE applies to its whole
  block wherever it stands, so sema reads every DECLARE first, then the
  statements. `I` is a `Symbol` of type FIXED BINARY(31), AUTOMATIC
  (the default), and so it lives in the procedure's stack frame: at -4,
  four bytes below the frame pointer FP. The frame is 4 bytes so far.
  Had the program used a name it never declared, sema would have
  declared it FIXED BINARY(31) where it was first used, with a warning
  (`%PLIG-W-IMPLICIT`), as the manual's default rule says.
- **Constants converted.** The integer constants `1` and `5` are FIXED
  DECIMAL(1), as the lexer saw them. Where a decimal constant meets
  binary (here, a controlled DO's start and limit for a binary
  variable), sema converts it now, while compiling, so the later passes
  see only binary arithmetic. A decimal precision p converts to binary
  precision 1+⌈3.32·p⌉, so DECIMAL(1) is BINARY(5), and the dump shows
  `1:BIN(5)`.
- **Derived precision.** `I*I` is an operation, and its type is
  derived from its operands': BINARY, since they are, with a precision
  of 1+p₁+p₂ for a product, never more than 31. That is 1+31+31, so 31:
  `(I * I):BIN(31)`. The VAX manuals don't give the rule; it is IBM's
  RULES(ANS) rule, chosen by the Phase 120 survey. It matters to what
  the program prints: PUT LIST writes a value in a width set by its
  type's precision, not by its value.
- **SKIP's count.** `SKIP` alone is `SKIP(1)`.

When something is wrong, sema reports it once, where it stands, and
makes the expression a "broken" one, which every rule passes over
silently; so one mistake deep in an expression gives one message, not
one for every operation round it.

### 4.5 Lowering: the IR

After sema the program still reads like PL/I: a DO owns its statements,
a PUT holds a list. `internal/pli/ir` turns it into a form that writes
every step down, the **intermediate representation**:

```text
static SYSPRINT  external SYSPRINT  44 bytes  the file SYSPRINT's block: its control block's address, then its description
  +4  0.L
  +8  0.L
  +12  8.B
  +13  'SYSPRINT'
routine SQUARES main frame 120
  slot  I      -8    4   FIXED BINARY(31)
  slot  $ONTABLE -4    4   the ON-unit table: its cells, then their count
  slot  $T1    -104  96  a GET or PUT statement's state
  slot  $D1    -116  12  a LIST item's descriptor
  slot  $T2    -120  4   a value for a statement
  datum $K1    descriptor SD L length 4 digits 31 scale 0 (prototype)
B1:
  ; line 1
  sethandler PLIG$MAIN_HANDLER
  assign $ONTABLE = 0.L
  ; line 3
  assign I = 1.L
  jump B2
B2:  ; DO's test
  branch le(I.L, 5.L) B3 B4
B3:  ; DO's body
  ; line 4
  call PLIG$IO_BEGIN(addr($T1), 19.L, addr(SYSPRINT), 1.L, 0.L, 0.L, 0.L, 0.L)
  move $D1(12) = $K1(12)
  assign $D1+4 = addr(I)
  call PLIG$IO_PUT(addr($T1), addr($D1))
  assign $T2 = mul(I.L, I.L)
  move $D1(12) = $K1(12)
  assign $D1+4 = addr($T2)
  call PLIG$IO_PUT(addr($T1), addr($D1))
  call PLIG$IO_END(addr($T1))
  ; line 5
  assign I = add(I.L, 1.L)
  jump B2
B4:  ; after the DO
  ; line 6
  return 1.L
```

A **static** is storage outside every frame: here SYSPRINT's **file
block**, which the program names but doesn't declare (section 12), a
section of its own named for the file, with the file's name in it.

A **routine** is a block of the program, here the only one. Its frame
holds **slots**: `I`, where sema put it; `$ONTABLE`, the ON-unit table
every main procedure has (section 11); and three temporaries lowering
added beneath them. Its constant data are **datums**, which will go in
read-only storage, each made once however many statements use it.

The code is **basic blocks**, B1 to B4: runs of statements with no
jumps into their middle, each ended by a **terminator** that says where
control goes next (`jump`, `branch`, `return`). This is where PL/I's
rules become explicit:

- **The DO loop.** The manual (14.1.4) defines a controlled DO by an
  expansion: evaluate the start, limit, and step once; set the variable;
  test it before each pass; add the step after it. Lowering writes that
  expansion: B1 sets `I` to 1, B2 tests it against 5, B3 is the body
  ending with `I = I + 1`, and B4 comes after. A limit that isn't a
  constant would be computed once into a slot of its own, held until
  the loop ends, so that changing the variables it was computed from
  doesn't change it.
- **PUT LIST.** PUT is PLIGRTL's work, so it becomes calls:
  `PLIG$IO_BEGIN` with the statement's **state** ($T1, 96 bytes of the
  frame the library keeps its place in), its control bits (19: PUT,
  LIST, SKIP), the file's block, and the SKIP count; `PLIG$IO_PUT` once
  per item; then `PLIG$IO_END`. Each item goes by a **descriptor**, the
  VAX calling standard's way of passing a value with its type: here
  class SD (scaled decimal), data type L (longword), 31 digits. The
  digits are the precision, which is how the library learns how wide to
  make the item. `I` lives in the frame, and so has no fixed address, so
  its descriptor is built in the frame ($D1) at each use: a prototype
  ($K1) copied in, then `I`'s address stored in it. `I*I` is computed
  into a temporary ($T2) first and described the same way.
- **The handler.** `sethandler` puts the main procedure's condition
  handler in the frame, and the ON-unit table is set empty (section 11).
- **The procedure's end** returns 1, SS$_NORMAL, to whoever called the
  main procedure, which ends the image successfully.

The `; line n` entries say where each PL/I statement's code begins; the
code generator writes the source lines there. Values are trees
(`mul(I.L, I.L)`), not one operation per line, because the VAX's
instructions take their operands straight from memory, and the code
generator wants to see which operands it can name in place. `.L` says a
value is a longword: every FIXED BINARY operation is done in longwords,
a byte or word variable converted as it is read and the result
converted back as it is stored.

`ir.Check` verifies every routine lowering makes (every block ended,
every slot inside the frame, every operand of the right width); a
failure stops the compilation with `COMPILERBUG` rather than writing
wrong code.

### 4.6 The code generator: MACRO-32

`internal/pli/codegen` chooses the VAX instructions and lays them out as
a MACRO-32 file through `internal/macgen`, which the FORTRAN compiler
uses too. After the header the driver writes, SQUARES.MAR is:

```text
        $DSCDEF                         ; descriptor codes, DSC$K_

; Storage map for the variables declared outside every procedure
;   SYSPRINT  the file SYSPRINT's block: its control block's address, then its description  EXTERNAL, section SYSPRINT
; SYSPRINT.$BASE

        .PSECT  SYSPRINT,PIC,OVR,REL,GBL,NOSHR,NOEXE,RD,WRT,LONG
; SYSPRINT, the file SYSPRINT's block: its control block's address, then its description, EXTERNAL, section SYSPRINT
SYSPRINT.$BASE:
        .BLKB   4
        .LONG   0[2]
        .BYTE   8
        .ASCII  /SYSPRINT/
        .BLKB   23

; Storage map for SQUARES, the main procedure: a frame of 120 bytes below FP
;   I         FIXED BINARY(31)                                -8(FP)    SQUARES.I
;   $ONTABLE  the ON-unit table: its cells, then their count  -4(FP)    SQUARES.$ONTABLE
;   $T1       a GET or PUT statement's state                  -104(FP)  SQUARES.$T1
;   $D1       a LIST item's descriptor                        -116(FP)  SQUARES.$D1
;   $T2       a value for a statement                         -120(FP)  SQUARES.$T2
;
SQUARES.I = -8                          ; I, FIXED BINARY(31)
SQUARES.$ONTABLE = -4                   ; $ONTABLE, the ON-unit table: its cells, then their count
SQUARES.$T1 = -104                      ; $T1, a GET or PUT statement's state
SQUARES.$D1 = -116                      ; $D1, a LIST item's descriptor
SQUARES.$T2 = -120                      ; $T2, a value for a statement

        .PSECT  $PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG
SQUARES.$K1:                            ; a descriptor's prototype
        .WORD   4                       ; length
        .BYTE   DSC$K_DTYPE_L,DSC$K_CLASS_SD
        .LONG   0                       ; address: set at each use
        .BYTE   0,31,0,0                ; scale, digits

        .PSECT  $CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;    1  SQUARES: PROCEDURE OPTIONS(MAIN);
        .ENTRY  SQUARES,^M<IV,DV>
        SUBL2   #120,SP                 ; the frame
        MOVAB   G^PLIG$MAIN_HANDLER,(FP) ; the frame's condition handler
        CLRL    SQUARES.$ONTABLE(FP)
;    2      DECLARE I FIXED BINARY(31);
;    3      DO I = 1 TO 5;
        MOVL    #1,SQUARES.I(FP)
SQUARES.$2:                             ; DO's test
        CMPL    SQUARES.I(FP),#5
        BLEQ    SQUARES.$3
        BRW     SQUARES.$1
SQUARES.$3:
;    4          PUT SKIP LIST(I, I*I);
        PUSHL   #0
        PUSHL   #0
        PUSHL   #0
        PUSHL   #0
        PUSHL   #1
        PUSHAB  SYSPRINT.$BASE
        PUSHL   #19
        PUSHAB  SQUARES.$T1(FP)
        CALLS   #8,G^PLIG$IO_BEGIN
        MOVQ    SQUARES.$K1,SQUARES.$D1(FP)
        MOVL    SQUARES.$K1+8,SQUARES.$D1+8(FP)
        MOVAB   SQUARES.I(FP),SQUARES.$D1+4(FP)
        PUSHAB  SQUARES.$D1(FP)
        PUSHAB  SQUARES.$T1(FP)
        CALLS   #2,G^PLIG$IO_PUT
        MULL3   SQUARES.I(FP),SQUARES.I(FP),SQUARES.$T2(FP)
        MOVQ    SQUARES.$K1,SQUARES.$D1(FP)
        MOVL    SQUARES.$K1+8,SQUARES.$D1+8(FP)
        MOVAB   SQUARES.$T2(FP),SQUARES.$D1+4(FP)
        PUSHAB  SQUARES.$D1(FP)
        PUSHAB  SQUARES.$T1(FP)
        CALLS   #2,G^PLIG$IO_PUT
        PUSHAB  SQUARES.$T1(FP)
        CALLS   #1,G^PLIG$IO_END
;    5      END;
        ADDL2   #1,SQUARES.I(FP)
        BRW     SQUARES.$2
SQUARES.$1:                             ; after the DO
;    6  END SQUARES;
        CALLS   #0,G^PLIG$FINISH        ; FINISH, at the main procedure's end
        MOVL    #1,R0
        RET

        .END    SQUARES
```

Reading it from the top:

- **The storage map** is a comment table of the frame, then each slot
  defined as a symbol, its displacement from FP. The code can then say
  `SQUARES.I(FP)`, which reads better than `-8(FP)`, and a person in the
  debugger can examine `SQUARES.I`. Every name the routine owns is the
  routine's name, a period, and the thing's name, so two procedures'
  `I`s never clash.
- **The file's block** is a program section of its own, named
  SYSPRINT, overlaid (OVR) and global (GBL), so that every module that
  names SYSPRINT shares one block, as FORTRAN's COMMON blocks are
  shared: the control block's address (0 until the file is opened), the
  file's attributes and ENVIRONMENT options (none declared), and its
  name, for messages and for opening it (section 12).
- **The constant data** go in `$PDATA`, a read-only psect. The
  descriptor's prototype has address 0, filled in at each use.
- **The entry.** `.ENTRY` makes SQUARES a procedure CALLS can call, with
  an **entry mask**: the registers the procedure changes that its caller
  expects kept (none here), and the IV and DV bits, which make integer
  and decimal overflow trap. The VAX's `CALLS` builds the frame's top
  (saving FP, AP, and the PC to return to); the compiler's `SUBL2
  #120,SP` makes room below it for the 120 bytes of slots. A main
  procedure then puts its condition handler, `PLIG$MAIN_HANDLER`, in
  the frame's first longword, where VMS looks for one, and sets its
  ON-unit table's count, at -4(FP), to 0 (section 11); at its END it
  calls `PLIG$FINISH` before it returns.
- **Each basic block** becomes its instructions, with a label only where
  something jumps to it. B2's `branch le(I.L, 5.L) B3 B4` becomes a CMPL
  and a branch. A conditional branch on the VAX reaches only 127 bytes,
  and MACRO doesn't lengthen one that doesn't reach, so the compiler
  always branches round a BRW, which reaches anywhere: `BLEQ` to the body
  when `I` ≤ 5, else `BRW` past the loop. That is correct at any
  distance; Phase 131's optimizer will make it one branch where one
  reaches.
- **Operands in place.** The VAX takes an operand straight from memory,
  so `I*I` into $T2 is one instruction, `MULL3 I,I,$T2`, and `I = I + 1`
  is `ADDL2 #1,I`. Registers hold only what an operation computes when
  its result isn't stored at once. For a larger expression, the code
  generator picks registers R0 to R5 by Sethi and Ullman's rule:
  compute first the operand that needs more registers, so that its
  value, one register, is held while the other is computed.
- **Calls.** The arguments are pushed last first (`PUSHL` a value,
  `PUSHAB` an address: the state's, the file block's, the descriptor's),
  then `CALLS #n` with the count. `G^`
  says the routine is in another image, PLIGRTL, whose address LINK
  and the image activator fill in.
- **The source lines** are comments, each with its number, before the
  code of the first statement on it, so the code and the PL/I it came
  from are side by side.
- **`.END SQUARES`** names the main procedure, where RUN starts the
  image.

The instructions are first made as a `macgen.Code` list, which is
checked (a label defined twice, a branch to a label that isn't there)
before it is written; a fault is again a `COMPILERBUG`.

### 4.7 MACRO, LINK, and the run

From here the program is a MACRO program like any other. MACRO
assembles SQUARES.MAR into SQUARES.OBJ with no message. LINK finds
`PLIG$IO_BEGIN`, `PLIG$IO_PUT`, and `PLIG$IO_END` among
PLIGRTL's universal symbols (section 2) and makes SQUARES.EXE, which
names PLIGRTL as a shareable image it needs. RUN maps both and calls
SQUARES:

```text
$ RUN SQUARES
             1               1
             2               4
             3               9
             4              16
             5              25
```

The output's layout is PLIGRTL's work, in `plirtl_file.mar` and
`plirtl_stream.mar` (section 12 has the whole of it):

- **SYSPRINT.** The first `PLIG$IO_BEGIN` finds SYSPRINT's block's
  control block address still 0, and so opens the file, as PL/I opens a
  file a PUT names that isn't open: STREAM OUTPUT PRINT, by `$CREATE` of
  SYSPRINT's logical name, or SYS$OUTPUT, its records written with
  FORTRAN carriage control because SYS$OUTPUT is a terminal. It also
  declares an exit handler, which writes the last line and closes every
  file whenever and however the image ends.
- **SKIP.** `PLIG$IO_BEGIN` writes the line begun so far, if any, and
  begins a new one. The first PUT's SKIP finds no line begun, so the
  output starts on line 1 with no blank line before it.
- **Each item.** `PLIG$IO_PUT` reads the descriptor. For a FIXED
  BINARY(31) value it converts the longword to 31 packed decimal digits
  (`CVTLP`), then lets `EDITPC`, the VAX's instruction for formatting
  numbers, write them as 34 characters: leading zeros blank, a minus
  sign floated against the first digit. PL/I's rule (the 1983 manual's
  A.3.1.1) makes a FIXED BINARY(31) value a FIXED DECIMAL(11) one, and
  that one p+3 characters, so the item is the field's last 14
  characters. `I` and `I*I` are both 14 characters wide, whatever their
  values.
- **Tab stops.** The first item of a line starts in column 1; each
  later one starts at the next tab stop (columns 1, 9, 17, ...) at least
  one blank past the item before. The first item ends in column 14, so
  the second starts in column 17 and ends in column 30.
- **The end.** The procedure's RET returns SS$_NORMAL to the image's
  caller, which ends the image, and the exit handler writes the fifth
  line.

Each of these rules, and the choices made where the manuals are silent,
is in the user's manual's chapter 14, and Part A of
`docs/planning/PHASE-120 - PLI first light.md` gives the reasoning. The
programs in `testdata/pli` (`TestPLIPrograms`) run the whole pipeline
on every form of the subset, and check what each prints.

## 5. Declarations, scope, and storage

Phase 120's compiler knew two types and one storage class, so a
declaration was a type and a frame slot. A real PL/I declaration says far
more: a type with a precision or a length, dimensions, members, where the
variable lives, who else may see it, its first values. This section is
how Phase 121 turns declarations into storage, in the order sema does
it. The program followed is the user's manual's GRADES.PLI
([PLI-MANUAL.md, 5.1](PLI-MANUAL.md#51-an-example)):

```pli
%REPLACE STUDENTS BY 3;
%REPLACE TESTS BY 3;
DECLARE 1 CLASS(STUDENTS) STATIC,
          2 NAME CHARACTER(5) INITIAL('ADAMS', 'BAKER', 'CLARK'),
          2 SCORE(0:TESTS-1) FIXED BINARY(15)
              INITIAL(90, 85, 77, (3) 60, 100, 95, 98);
GRADES: PROCEDURE OPTIONS(MAIN);
    DECLARE (I, J) FIXED BINARY(31), (SUM, RUNS STATIC) FIXED INITIAL(0);
    DECLARE 1 TOTALS,
              2 POINTS FIXED BINARY(31),
              2 COUNT FIXED BINARY(15);
    DECLARE 1 BEST LIKE TOTALS;
    ...
            SUM = SUM + SCORE(I, J);
```

### 5.1 `%REPLACE`: before the parser sees it

`%REPLACE STUDENTS BY 3;` is a preprocessor statement, but a simple one:
from here on, the identifier `STUDENTS` is the constant 3. govax does it
on tokens, in the pass `internal/pli/prep` (`Process`), between the
lexer and the parser. It takes the statement out of the token stream and
puts a copy of the constant's token wherever the name's identifier token
appears later. The copy keeps the place of the *use*, so a message about
it points at `STUDENTS` in the DECLARE, not at the `%REPLACE`; and it
records where its value came from (`lex.Token.Origin`), which the token
dump shows. A signed value is put in parentheses, so `%REPLACE LOW BY -5;`
makes `LOW ** 2` the square of -5. Doing it on tokens, not text, is why a
replaced name inside a string or a comment stays as it is, with no rule
needed. The rest of the preprocessor, `%IF`, `%DO`, and compile-time
procedures, sits in the same place (section 6).

### 5.2 An attribute set is a struct

The parser keeps a declaration as written: the name, its level and
bounds, and its attribute words in order (`FIXED`, `BINARY`, `(15)`,
`INITIAL`, `(...)`). Sema's first job is to turn the words into one
answer per question: what is the data type, the precision, the storage
class, the scope? That answer is an `Attributes` struct
(`sema/attrs.go`), a field per question, not a list of words. A list
would leave every later pass asking "is STATIC in here anywhere?"; a
struct asks once, while reading, and can notice when two words answer the
same question differently.

The words come from one table, `attributeWords`, a row per attribute of
the 1983 manual's Table 7-3 with every spelling it gives (`BINARY`,
`BIN`): which field the word fills, what may follow it (a precision in
parentheses, a reference, nothing), and how it records its value.
`mergeAttributes` walks the words and fills fields from the table. A
field filled twice is `ATTRTWICE` if by the same word, or `ATTRCONFLICT`
naming both words if by different ones (`FIXED FLOAT`: both answer
"fixed or floating?"). A test, `TestEveryAttributeWord`, holds the table to
Table 7-3, so a word can't be forgotten.

**Factored declarations**, `(SUM, RUNS STATIC) FIXED INITIAL(0)`, are
expanded by sema, not the parser (`decl.go`'s `expand`): each name gets its
own words first (`RUNS` gets `STATIC`), then each enclosing list's, from
the inside out, as the manual's 11.1.3 orders it. After that, nothing
downstream knows the declaration was factored; the parser's dump still
shows it as written.

### 5.3 Completing a set: the defaults and the conflicts

`FIXED` alone is a whole data type: Table 8-1 says it means FIXED
BINARY(31,0). Every later pass needs the complete answer, and if each
applied the defaults itself they would drift apart. So a set is
**completed** once, in sema (`sema/complete.go`), and the completed copy
is what everything after reads (`Symbol.Attributes`; the set as merged
stays in `Symbol.Declared`). Completion is two steps:

1. **Conflicts.** `attrRules` is a table of the manual's rules, each row
   citing its section, of two kinds: words that can't go together
   (EXTERNAL with AUTOMATIC, INITIAL with ENTRY, ...) and words that need
   another (VARYING needs CHARACTER, RETURNS needs ENTRY). A parameter and
   a parameter's descriptor are pseudo-words in the table, so "a parameter
   can't be STATIC" is a row like any other. A rule broken is
   `ATTRCONFLICT`, `ATTRNEEDS`, or `ATTRNOTHERE`.
2. **Defaults.** `complete`, whose comment is Table 8-1: the scale and
   base filled in, the precision defaulted or checked against its range,
   a string's length 1, no data type at all FIXED BINARY(31) with a
   warning, the storage class (AUTOMATIC, or STATIC for EXTERNAL,
   GLOBALDEF, GLOBALREF, and outside every procedure), and the scope.

A set found wrong at either step comes back as written, marked `Broken`,
never half completed; the name's later uses say nothing more about it.
Extents and bounds are folded here too: `CHARACTER(2*5)` is 10, and
`SCORE(0:TESTS-1)`, once prep has made it `(0:3-1)`, is `(0:2)`. A bound
the program computes is kept as an expression and marked as a run-time
extent, which only AUTOMATIC variables may have, and whose code is Phase
125's.

### 5.4 Blocks and finding a name

A PL/I program is a tree of blocks: the procedures and BEGIN blocks, each
inside another. Sema builds the whole tree first (`buildBlock`), and reads
every block's declarations before any statement, because PL/I lets a name
be used before the DECLARE that declares it. Around the external
procedures is one more block, the **file block** (`Program.File`), which
holds the declarations written outside every procedure, as CLASS is.

Finding a name is `Block.Find` (`sema/tree.go`): look in the block where
the name is used, then in its parent, and so on outward; the first
declaration found wins. That one loop is the whole of PL/I's scope rule:
an inner declaration hides an outer one because the inner block is
searched first. A name found nowhere is declared on the spot, FIXED
BINARY(31), in its external procedure's block, with a warning; and some
names are declared by their use (a label, a procedure's name, `SYSPRINT`
in a FILE option, a built-in function given arguments).

EXTERNAL names are also kept in a compilation-wide table
(`analyzer.externals`), since an EXTERNAL name is one object however many
blocks declare it. Once the sets are complete, `agreeExternals` compares
each later declaration with the first by a key of what must agree (data
type, dimensions, extents, members; never the storage class).

### 5.5 Arrays: strides and a virtual origin

An array's elements are stored one after another, the rightmost
subscript varying fastest (row-major order). For `A(l₁:u₁, l₂:u₂)` of
elements s bytes long, the **strides** say how far apart neighbors are:
s for the last subscript, s·(u₂−l₂+1) for the first. The element
`A(i, j)` is then at

    base + (i − l₁)·stride₁ + (j − l₂)·stride₂

which rearranges to

    (base − l₁·stride₁ − l₂·stride₂) + i·stride₁ + j·stride₂

The part in parentheses doesn't depend on the subscripts. It is the
address where `A(0, 0)` would be, whether or not the array has such an
element: the **virtual origin**. `newArray` (`sema/arrays.go`) computes
the strides, the origin's offset from the array's start, and the element
count once, into `Symbol.Array`, and every element address is then the
origin plus a sum of products, with no subtractions at run time.

The VAX makes the last step one operand. Its **indexed mode**,
`base[Rn]`, adds Rn times the operand's size to base. So for an array of
words, the compiler computes the element number (counted from the
origin) into R0 and writes

```text
        MOVW    #5,ARRAYS.A-2(FP)[R0]
```

where `-2` is the origin's offset (A's lower bound is 1, so the origin is
one word before the first element) and `[R0]` multiplies by 2 for a word.
The IR says this with a `Mem` that has an `Index` (the element number)
and a `Scale` (the element's size); constant subscripts are folded into
the offset at compile time (`elemMem`).

### 5.6 Structures: a tree, then a layout

Level numbers describe a tree in a flat list: in CLASS, `1 CLASS`, `2
NAME`, `2 SCORE` mean NAME and SCORE are CLASS's children. Sema reads a
DECLARE a name at a time (`declOne`) with a stack of open structures: each
name with a higher level becomes a member of the nearest open name with a
lower one. Every name in a structure is a `Symbol` with a `Member`
(`sema/structures.go`): its major structure, its parent, its children,
and, once laid out, its offset.

**LIKE** waits until every block's declarations are read (`expandLikes`),
since `DECLARE 1 BEST LIKE TOTALS` may come before TOTALS. Then BEST gets
new symbols, copies of TOTALS's members with copies of their attribute
sets, and is completed like any structure. Copying the sets copies the
INITIAL lists too, as the manual says (it copies "the member
declarations").

**Layout** (`layoutStructure`) is done in *bits*, because a BIT member
packs at the next free bit. Each member starts where the last ended, with
no padding (govax's reading of the manuals, PLI-MANUAL.md section 17); a union's
members all start at the union's start; the structure's size is where the
last member ended, rounded to a byte. CLASS's element is NAME's 5 bytes
then SCORE's 3 words, 11 bytes, and the storage map shows it:

```text
;   CLASS     (1:3) structure of 11 bytes  STATIC in $DATA  $$FILE.CLASS
;     .NAME   CHARACTER(5)                 +0
;     .SCORE  (0:2) FIXED BINARY(15)       +5
```

**Inherited dimensions.** CLASS has 3 elements, so SCORE, inside it, is
a 3-by-3 array: the structure's dimension first, with the structure's
stride (11 bytes), then SCORE's own (2 bytes). SCORE's `Array` holds both,
and an element is found by the same arithmetic as any array's. But its
elements aren't evenly spaced in whole words (the stride 11 isn't a
multiple of 2), so the element number can't use a word's indexed mode;
the index counts bytes instead (`Scale` 1), and `SCORE(I, J)` becomes

```text
        MULL3   GRADES.I(FP),#11,R0
        MULL3   GRADES.J(FP),#2,R1
        ADDL2   R1,R0
        MOVAB   $$FILE.CLASS-6[R0],R0
        CVTWL   (R0),R0
```

the address of `SCORE(0, 0)`'s virtual place, `CLASS+5−11`, plus 11·I +
2·J, then the word read and widened to a longword for the addition.

**References.** `TOTALS.POINTS`, `POINTS`, and `CLASS(I).SCORE(J)` are all
member references. `flatten` (`sema/refs.go`) turns one into its list of
names and the subscripts wherever they were written; `Block.Resolve` then
looks outward, block by block, for the names that could mean it: names in
that order, possibly with intermediate ones left out. A complete
qualification wins over partial ones, and two candidates left are
`AMBIGUOUS`. Subscripts are gathered in order across the names, so
`CLASS(I).SCORE(J)` and `SCORE(I, J)` are the same element.

A **whole structure** given a scalar (`TOTALS = 0;`) or written by PUT
LIST is walked member by member (`eachScalar`): a loop for each
dimension, then each base member at its offset. Given another structure
of the same shape it is one move of its bytes.

### 5.7 INITIAL: entry code or data

Each INITIAL list is read into `InitItem`s (`sema/initial.go`), its
iteration factors multiplied out when they are constants, each value
converted to the variable's type. What happens to them depends on where
the variable lives.

An **AUTOMATIC** variable is new at each call, so its values must be
stored at each call: lowering writes them as code at the block's entry
(`ir/lowerinitial.go`), a store for one element and a loop for a run.
`SUM ... INITIAL(0)` is the `CLRL GRADES.SUM(FP)` after the `.ENTRY`.

A **STATIC** variable exists once, for the whole run, so its values are
simply bytes in the image, written as data in the MACRO file. Lowering
makes each STATIC variable a `Static` (`ir/statics.go`) with its values
as `Piece`s at their offsets (`initialPieces`), element by element in
row-major order, member by member; the code generator writes them
(`codegen/statics.go`), a run of equal values as one directive:

```text
        .PSECT  $DATA,PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT,LONG
$$FILE.CLASS:                           ; CLASS, (1:3) structure of 11 bytes, STATIC in $DATA
        .ASCII  /ADAMS/
        .WORD   90
        .WORD   85
        .WORD   77
        .ASCII  /BAKER/
        .WORD   60[3]
        ...
GRADES.RUNS:                            ; RUNS, FIXED BINARY(31), STATIC in $DATA
        .LONG   0
```

That is why a STATIC variable's values must be constants: they are
computed by the compiler, not the program.

### 5.8 Where each variable lives

The last thing sema decides is each variable's **home** (`Symbol.Home`,
`sema/storage.go`), from its completed storage class and scope, and the
code generator turns each home into a place an operand can name:

| Home | Where | The MACRO operand |
|---|---|---|
| the frame (AUTOMATIC) | below FP, in the block's frame | `GRADES.SUM(FP)` |
| STATIC INTERNAL | `$DATA` | `GRADES.RUNS` |
| STATIC READONLY | `$PDATA` | `GRADES.NAME` |
| outside every procedure | `$DATA` | `$$FILE.CLASS` |
| EXTERNAL | an overlaid section of its own name | `TABLE.$BASE` |
| GLOBALDEF | `$DATA`, `$PDATA`, or a named section, with `NAME::` | `G^NAME` |
| GLOBALREF | another module | `G^NAME` |
| VALUE | no storage: a symbol's value | `#NAME` |

The program sections follow the User's Guide's Table 18-2, because a
program sees them: an EXTERNAL variable's section is named for it and
overlaid (OVR, GBL), so every module that declares it shares one copy,
the way a FORTRAN COMMON block is shared, and a FORTRAN COMMON block of
the same name is the same storage. Its symbol, `TABLE.$BASE`, is local:
what modules share is the section, not a symbol. A GLOBALDEF variable is
a global symbol, which LINK resolves for the modules that declare it
GLOBALREF. A VALUE variable has no storage at all: its value *is* a
global symbol's value, fixed at link time, so reading it is the
immediate operand `#LIMIT`, and `SS$_NORMAL` can be declared GLOBALREF
VALUE and read the same way.

Members never have symbols of their own: a member is its structure's
place plus its offset (`GRADES.TOTALS+4(FP)` for TOTALS.COUNT), and the
storage map lists the offsets.

### 5.9 What the phase leaves for later

Every declaration of the 1983 manual is now read, completed, and checked,
and every variable of the subset's types (FIXED BINARY and CHARACTER) has
storage in every constant-extent class. What stays `NOTIMPL` waits for
the phase that gives it code: the other data types (Phases 123, 124,
126), nested procedures and BEGIN blocks, parameters, and run-time
extents (125), and BASED, CONTROLLED, and DEFINED storage (126). Their
declarations already have complete sets, so those phases add code, never
defaults. `docs/planning/PHASE-121 - PLI front end.md`'s Part A has the
survey behind each rule, and its progress log what each subtask found.

## 6. The preprocessor

PL/I has a second language inside it. Statements that start with `%`
run while the program compiles, not when it runs: they declare
variables of their own, compute with them, test them, loop by calling
procedures, and write program text. The compiler proper never sees
them; it sees what they leave. This section is how govax runs that
language, in `internal/pli/prep` (the user's side is PLI-MANUAL.md's chapter 4,
and the package's `doc.go` has the rules statement by statement).

A preprocessor is an **interpreter**: a program that runs another
program by reading it, rather than by translating it to machine code.
Ours is a small one, about the size of the parser, and most of its ideas
are the ones any interpreter needs: a way to read the program, values
and expressions, statements that change what runs next, procedures with
their own variables, and errors that stop one statement without stopping
everything. Two things make it unusual. Its "program" is threaded
through another program's text, so it must know at every token whether
it is reading its own statements or the text it passes on. And it can
write text, so the text it reads may be text it wrote.

### 6.1 Working on tokens

The 1983 manual describes the preprocessor as rewriting the program's
*text*, and some PL/I compilers do work on characters: a value is pasted
into the line, and the line is read again. govax works on **tokens**
(PHASE-119's Decision 5): the lexer has already cut the text into names,
numbers, strings, and punctuation, and the preprocessor reads those, runs
the `%` statements, and hands the rest to the parser.

Tokens make three things simple. A name inside a string or a comment is
never replaced, with no rule needed: a string is one token, and a comment
is gone. A `%` statement and the program agree on what a token is,
because one lexer made both. And a message can point at the right place:
every token knows where it was written. The price is that a value can't
be glued to its neighbors (IBM's `A%;C`, making `AB C` from `A` and a
value `B`), which no VAX-11 PL/I program needed.

When the preprocessor puts a value in the program's text, it turns the
value into tokens the same way a file becomes tokens: it hands the
value's characters to the source pass and the lexer as a small file of
its own (`valueTokens`). Anything that file can't be on its own (an
unclosed string or comment, a `%`) is an error, `PREPVALUE`, rather than
something that runs into the text beside it.

### 6.2 Reading: the input and its stack of files

The preprocessor reads the compilation itself (`input.go`), a token at a
time through `next`. The `input` is a stack of **frames**, one per file
being read: the files the PLI command named, in turn, and on top of them
each file an `%INCLUDE` opened. A file is read, through the source pass
and the lexer, only when the preprocessor reaches it, so an `%INCLUDE` in
a branch of `%IF` not taken never opens its file. When the top file runs
out its frame is popped and the file that included it goes on.

Sometimes the preprocessor reads a token it doesn't want yet (to see
whether `%ELSE` follows an action, say). `unread` puts tokens back, and
`next` hands them out again first. This is the usual way a hand-written
reader looks ahead; the parser has the same thing.

As tokens are handed out, the input records the lines they came from, in
the order read (`Output.Lines`), and how each line's tokens were used
(`Output.Marks`: used, passed over, part of a procedure's definition,
included). The code generator writes the lines into the MACRO file as
comments, and the listing (section 16) prints the marks the manual's
Table 3-2 describes.

### 6.3 A statement at a time

The main loop, `run`, takes a token. If it isn't `%`, it is program text:
it goes to `expand` (6.5), which replaces it if it is an active name, and
then on to the parser. If it is `%`, the statement after it is
**obeyed**: `statement` reads its first words and `obey` decides what it
is. It decides by shape first (a name then `=` is an assignment, a name
then `:` a label, whatever the name) and then by keyword, from Table
20-1. Each kind has a function: `declareStatement`, `assignment`,
`ifStatement`, `doStatement`, `gotoStatement`, `activateStatement`,
`includeStatement`, `procedureStatement`, `userDiagnostic`,
`listingControl`.

A statement can fail in its middle: a variable never declared, a
division by zero, a string where a number was needed. The message is
written, and the statement does nothing at all, but the compilation goes
on with the next. In Go this is a panic of a private type, `failed`,
raised by `fail` wherever the problem is found and recovered by
`guarded` around the statement. The functions in between need no error
returns, which keeps the expression evaluator, eight levels deep at
times, readable. (FORTRAN's parser does the same with its `bailout`.)

### 6.4 Values and expressions

A preprocessor value is one of three types: FIXED (FIXED DECIMAL(10,0)),
CHARACTER (up to 255 characters), and BIT (up to 31 bits). `value.go`
keeps one as a small struct, its kind and either an `int64` or a Go
string (a bit string is a string of `0` and `1`), and has Appendix A's
conversions between them: FIXED to CHARACTER is 13 characters,
right-justified; CHARACTER to FIXED must read as a number, or it is the
CONVERSION condition; BIT to FIXED is the bits' binary value.

An expression is "any valid PL/I expression", so the preprocessor doesn't
parse it itself: it hands the tokens to the parser's own expression
grammar (`parse.Expression`) and gets back the same tree the compiler
would make. `eval.go` walks that tree, computing values where the
compiler would generate code: a `Name` is a variable's value (or a
`%REPLACE` name's constant), an `Infix` applies its operator, an `Apply`
calls a built-in function (`builtins.go`, one table row per function of
Table 20-2) or a preprocessor procedure. Arithmetic is in decimal, ten
digits, checked: past 9,999,999,999 is FIXEDOVERFLOW.

Assignment converts the value to the variable's type and cuts it to fit,
with a warning (`PREPTRUNC`). Variables live in a `scope`, a map from
name to `variable` (its type, its value, whether it is active, RESCAN or
not, where it was declared). There is one scope for the compilation and
one for each procedure call.

### 6.5 Replacement and where a token came from

`expand` is what makes the preprocessor more than a calculator. Given an
identifier from the program's text, it asks: is it a `%REPLACE` name, or
an active variable or procedure? If so, the token is replaced by the
value's tokens. A RESCAN value's tokens go through `expand` again (a
value may name another active variable), so replacement is a recursion,
stopped at 50 levels with `PREPDEPTH` (a value naming its own variable
would otherwise never end).

A replaced token needs a place, for messages. Every token the
preprocessor makes is put at the place of the name it replaced
(`placed`), so a message about it quotes the line the programmer wrote.
And it records how it was made, in a chain of `lex.Origin`s: what made
it (a `%REPLACE`, a variable, a procedure), which name, where that
maker was declared, and the origin of the name it replaced, back to the
programmer's. Here are PPFIB's tokens as the parser receives them (the
golden `testdata/procedures.tokens`; line:column, kind, text, origin):

```text
12:1   identifier   PUT
12:5   identifier   SKIP
12:10  identifier   LIST
12:14  (
12:15  number       89  p=2 q=0  (variable Y at 4:10)
12:16  )
12:17  ;
```

The program wrote `PUT SKIP LIST(Y);`; the parser gets the number 89
where `Y` was, with a note that the variable `Y` declared at line 4,
column 10 put it there. The `%Y = F(10);` above it, and the whole of the
procedure F, are gone.

### 6.6 Control: passing over text

`%IF test %THEN action %ELSE action` must run one action and not the
other, and `%GOTO` must skip text. "Skip" is harder than it sounds,
because the text skipped is a mix of the program's text and `%`
statements, and its structure still matters: a skipped `%DO` group's
`%END` must not end the group the skip is inside, and a skipped `%IF`'s
`%ELSE` belongs to it, not to an outer one.

So skipping is done by a **passer** (`control.go`), a reader that follows
only the structure: it reads `%DO` to its `%END` (counting nested
groups), an `%IF` with its actions and its own `%ELSE`, a procedure's
definition whole, and labels. It obeys nothing, hands no text on, and
reads no `%INCLUDE`. Its lines are still recorded, marked as passed over.

The `%ELSE` problem comes up once more, after a taken `%THEN` action
that is a group: its `%ELSE` comes after the group's `%END`, which may be
a long way on, past program text. The open group remembers how many
`%ELSE`s it owes (`group.elses`), and its `%END` passes them over when it
arrives.

`%GOTO` goes only forward (the manual's 20.2.3.11), and is a passer
looking for its label. That makes the preprocessor simple: it never has
to go back, so it never keeps text it has handed on. The cost falls on
the programmer: a loop must be written as recursion (6.7).

### 6.7 Procedures: an interpreter inside the interpreter

A `%PROCEDURE` definition runs nothing. `procedureStatement` reads its
header and stores its body's tokens, up to the `END` that ends no group
inside it. A call (`call`) then runs those tokens with the same machinery
as the file: the preprocessor's input is swapped for a `tokenInput` over
the body, a new `scope` holds the parameters and the body's own
variables, and the statement loop runs until `RETURN`. `RETURN` is
another panic, `returned`, carrying the value up to `call`, which
restores the input and scope it saved. Recursion comes free: a call in
the body is just another `call`, saving and restoring in turn, as the
Go stack keeps each call's saved state.

A procedure called from the program's text (`invoke.go`) is harder,
because its arguments are text, not expressions: `F(Q(E,D), XYZ)` has the
two arguments `Q(E,D)` and `XYZ`, split at commas outside parentheses.
The argument's text is the characters between its delimiters in the
source (`gap`), each argument scanned for replacement first. A STATEMENT
procedure may then take keyword arguments, `NAME(text)`, up to a
semicolon. The value is put in the text as a variable's is.

Two limits keep a mistaken procedure from hanging the compiler: calls 200
deep (`PREPDEPTH`) and a million statements in a compilation
(`PREPSTEPS`). Past either, every call in progress ends.

### 6.8 What the phase leaves for later

The preprocessor is whole: every statement of Table 20-1 and every
function of Table 20-2. What it hands on that later phases use is
`Output.Controls` and `Output.Marks`, the listing's (section 16), and
`PLISYSDEF.TLB`'s modules for `%INCLUDE` (Phase 130). `%DICTIONARY` is an
error for good: govax has no Common Data Dictionary. There is no VAX-11
PL/I to check govax's choices against; `docs/planning/PHASE-122 - PLI
preprocessor.md`'s Part A has the survey behind each rule and what was
chosen where the manual is silent, and its progress log what each
subtask found.

## 7. Arithmetic and packed decimal

A FORTRAN compiler has a handful of numeric types, and an expression's
type is usually its operands'. PL/I has four kinds of number (FIXED or
FLOAT, BINARY or DECIMAL), each with a precision, and the FIXED ones with
a scale factor, digits after the point; and every operation's result has
a type of its own, worked out from its operands' by rules. So `A + B`,
with A FIXED DECIMAL(5,2) and B FIXED DECIMAL(3,1), is FIXED
DECIMAL(6,2): a new precision the compiler must know before the program
runs, because it decides how many digits the sum is computed in, how
wide PUT LIST writes it, and whether it can overflow. This section is
how govax does arithmetic, from the type rules in sema to the VAX's
packed decimal instructions (the user's side is PLI-MANUAL.md's chapter 6;
`docs/planning/PHASE-123 - PLI arithmetic.md`'s Part A has the survey
behind every rule).

The design in one sentence: **sema decides every type and makes every
conversion a node of its own; lowering turns each operation into
instructions that work on integers, lining up scales first; and nothing
is rounded or truncated except where PL/I says so, once.**

### 7.1 A type is a kind, a precision, a scale, and a format

`sema.Type` (`types.go`) holds a value's `Kind` (`FixedBinary`,
`FixedDecimal`, `FloatBinary`, `FloatDecimal`, `Character`, ...), its
`Precision` and `Scale`, and, for FLOAT, its `Format`: F, D, G, or H, as
`vaxfloat` names them. The format is chosen once, when the type is made,
by `FloatFormat`, the one function that quotes the manual's Table 8-3
(F to 24 bits or 7 digits; D, or G under `/G_FLOAT`, to 53 or 15; H to
113 or 34 only under `/G_FLOAT`). Everything that needs a format, the
storage size, the instruction's letter, the MTHRTL routine's name, PUT
LIST's exponent digits, asks the type, never the precision.

Each kind has its own machine form:

| Type | In memory | Computed with |
|---|---|---|
| FIXED BINARY(p,q) | a two's complement byte, word, or longword holding an integer a; the value is a·2⁻ᵠ | longword instructions, `ASHL`, `EMUL`/`EDIV` |
| FIXED DECIMAL(p,q) | VAX packed decimal, p digits, ⌊p/2⌋+1 bytes; the value is the digits ·10⁻ᵠ | `ADDP4`/`ADDP6`, `SUBP`, `MULP`, `DIVP`, `ASHP`, `CMPP` |
| FLOAT BINARY/DECIMAL(p) | F, D, G, or H floating | `ADDF3`, `MULD2`, `CVTFD`, ... |

Notice what the VAX doesn't know: the scale. `ADDP6` adds integers of
digits, and `ADDL3` integers of bits. A scale is something only the
compiler knows, so the compiler must line scales up before each
instruction, as a person adding 123.45 and 12.3 by hand writes 12.30
first.

### 7.2 The result-type table

`sema/arith.go` is the one place the rules for an operation's type live
(PHASE-119's Decision 7). `arithResult(op, left, right, gFloat)` returns
the result's type, or the message saying why there is none:

```text
operands                         +  -                         *                /
DEC(p1,q1), DEC(p2,q2)           1+max(p1-q1,p2-q2)+q, max q  1+p1+p2, q1+q2   31, 31-p1+q1-q2
BIN(p1), BIN(p2), unscaled       1+max(p1,p2)                 1+p1+p2          31, an integer
BIN(p1,q1), BIN(p2,q2), scaled   as decimal                   as decimal       31, 31-p1+q1-q2
FLOAT, either                    FLOAT of the derived base, the larger precision
```

The base is BINARY if either operand is, the mode FLOAT if either is
(the manual's 12.4.1); the precisions are IBM's tables, since neither VAX
manual has any. Every FIXED precision is capped at 31, which is where
FIXEDOVERFLOW comes from: IBM's famous `25 + 1/3` is DEC(31,30) plus
DEC(2), and DEC(31,30) has one integral digit. `TestArithResult` holds
the table to the survey's worked examples, and the corpus's programs
show its consequences in PUT LIST's widths.

Two other functions use the same table rather than a copy:
`compareType`, a comparison's operands lined up as `+` would line them
up, and the built-ins' rules (`builtinarith.go`), which call
`arithResult` for ADD, MULTIPLY, and DIVIDE before converting to the
precision the program gave. Phase 124's strings will add rows to it.

### 7.3 Constants are exact

A constant is computed while compiling as exactly as PL/I defines it
(`sema/consts.go`). A FIXED constant is a scaled integer, a `big.Int`
with the type's scale: 3.25 is FIXED DECIMAL(3,2) holding 325, as its
packed form will. A FLOAT constant is a `vaxfloat.Value`, held exactly
as its decimal text says (to 1,024 bits) and marked `Exact`; it is
rounded only when it is used, to the format of the operation it is
used in, once. So in `X = X + 0.1E0`, X D_floating, the constant becomes
the D_floating value nearest a tenth, though its own type, FLOAT
DECIMAL(1), is F. Rounding it to F first and then widening it would
give a different, worse number.

`fold` computes an operation of two constants: exactly, with `big.Int`s,
for FIXED, truncating a division to its derived scale as the run time
would; for FLOAT, with `vaxfloat`'s operations in the result's format,
which round as the VAX's instructions do, so the folded value is the
one the program would have computed. A value its type can't hold is
`CONSTOVERFLOW` (where the program would have trapped); a FLOAT one too
small is zero, with `CONSTUNDERFLOW`. Powers and the mathematical
built-ins of constants fold too (7.7), as long as the routine that would
compute them wouldn't fail.

### 7.4 Every conversion is a node

When a value meets a type of another kind, sema writes a `Convert` node
(`tree.go`) around it, so the later passes never have to work out that a
conversion is needed: they see it. `toBinary` makes an unscaled decimal
operand FIXED BINARY(1+⌈3.32p⌉) where it meets binary; `toFloat` makes a
FIXED operand FLOAT, straight to the operation's type; `convertTo` makes
an assignment's value the target's type; `integer` makes a value that
isn't an integer FIXED BINARY(31) where one is needed, with `NOTINT`. A
constant is converted in place instead, from its exact value.

A value of the same kind but another scale or format is *not* wrapped:
`A + B` of FIXED DECIMAL(5,2) and (3,1) has no Convert, because lining
the scales up is part of computing the sum, and lowering does it. A
Convert is for a change of kind (and, since the built-ins, a change of
precision or scale within a kind that the program asked for).

### 7.5 Packed decimal: three-address code

Lowering turns a FIXED DECIMAL expression into a run of small statements
(`ir/lowerdecimal.go`), each one VAX instruction: `Decimal` (an add,
subtract, multiply, or divide of two `Packed` operands into a third) and
`Shift` (an `ASHP`, moving a value some digits left or right). Each
`Packed` operand is a place and its count of digits; each result goes
into a **packed temporary**, a `$Pn` slot in the frame of the derived
precision's size, or into the assignment's target when the target has
the result's scale. This is **three-address code**: every operation
names its two operands and its result, with no registers involved,
because the VAX's packed instructions work memory to memory.

The scale is lined up by the rules the file's comment works through:

```text
+ -   each operand shifted to the result's scale q (ASHP), then ADDP6/SUBP6
*     MULP of the operands as they are (the product's scale is q1+q2), then
      shifted right if the 31-digit cap made the result's scale smaller
/     the dividend shifted left 31-p1 digits, so that DIVP's integer
      quotient has the result's scale exactly
-x    SUBP6 of x from a packed zero
```

So `C = A + B` with A FIXED DECIMAL(5,2), B (3,1), and C (7,2) is two
instructions: `ASHP #1` moves B's 123 (12.3) to 1230 in a 4-digit
temporary, and `ADDP6` adds A's 12345 and 1230 into C, which has the
sum's scale, so no temporary is needed. A shift left that loses a digit,
or a result too large for its digits, traps with the decimal overflow
the procedure's entry mask enabled (DV), which is FIXEDOVERFLOW. A shift
right truncates (ASHP's round operand 0), as every conversion to FIXED
must.

A comparison is `DecimalCmp`, a condition with **Before** statements:
the shifts that line its operands up, run only when the test is reached.
That keeps `&` and `|` short-circuit: in `IF B ^= 0 & A/B > 2` the
division's statements are the second test's, and never run when B is 0.

### 7.6 Scaled FIXED BINARY: integers and shifts

A FIXED BINARY(p,q) value is computed as its integer a, in a longword
(`ir/lowerbinary.go`); its scale exists only in sema's types. Moving a
value to a larger scale is `Ash`, an `ASHL` left, which traps (IV) when
a significant bit falls off the top. Moving to a smaller scale must
truncate toward zero, which an arithmetic shift right can't do for a
negative value (`ASHL` rounds toward minus infinity: -3 shifted right one
is -2, not -1), so it is a `DIVL` by 2ᵏ.

Products and quotients need more than 32 bits on the way. When the
31-digit cap makes a product's scale smaller than q1+q2, the product is
made in a quadword with `EMUL` and divided back by 2ᵏ with `EDIV`; a
scaled quotient's dividend is shifted left in a quadword (`EMUL #1`,
then `ASHQ`) before the `EDIV`. These are the IR's `Wide` statements;
the code generator gives a routine one 12-byte slot, `$Q`, for them,
live only from the EMUL to its EDIV.

### 7.7 Floating point

FLOAT is three-address code too (`ir/lowerfloat.go`): `Float` (add,
subtract, multiply, divide, negate) of `Floating` operands, each a place
and a format, `FloatMove` (a copy or a conversion between formats), and
`FloatCmp`, with `$Fn` temporaries. An operation is done in its derived
type's format, a shorter operand converted first (`CVTFD`, `CVTDH`).
The VAX has no instruction between D_ and G_floating; lowering never
needs one, since a compilation's double-precision format is one or the
other, and `ir.Check` refuses one.

The code generator (`codegen/float.go`) writes each as one instruction,
using the two-operand form (`ADDF2`) when the result is an operand.
Floating constants are written as hexadecimal longwords with the value
in a comment, `.LONG ^X00003E80 ; F_floating 6.2500000E-02`, so the
MACRO file holds exactly the bits the compiler computed (Decision 15),
never a decimal text MACRO might round differently. A procedure with
`OPTIONS(UNDERFLOW)` sets the PSW's FU bit after its `.ENTRY`, `BISPSW
#^X40`, since CALLS clears it.

### 7.8 Conversions: exact until the one rounding

A Convert is lowered by its pair of kinds (`ir/lowerconvert.go`):

```text
from \ to      FIXED BINARY            FIXED DECIMAL            FLOAT
FIXED BINARY   shifts (7.6)            CVTLP, then exact MULP    CVTLx, then exact MULx
FIXED DECIMAL  exact MULP/DIVP, CVTPL  ASHP                      PLIG$CVT_PF
FLOAT          exact MULx, CVTxL       PLIG$CVT_FP               CVTxy
```

The rule every row follows is that the steps are exact until the one
truncation (to FIXED) or rounding (to FLOAT) PL/I asks for. A FIXED
BINARY(p,q) value a·2⁻ᵠ is a·5ᵠ·10⁻ᵠ, so `CVTLP` of a and a `MULP` by the
packed constant 5ᵠ give its value with q decimal places with nothing
lost (a·5ᵠ < 2³¹·5³¹ = 10³¹, so it fits 31 digits), and only the final
`ASHP` to the target's scale truncates. The other way, dividing by
powers of 5 and of 2 in turn truncates twice, but truncating toward zero
by two positive divisors in turn is the same as truncating once by their
product, so the answer is still exact. Binary to FLOAT is `CVTLx` (one
rounding) and a multiplication by 2⁻ᵠ, exact in any format.

Packed decimal and floating point have no instruction between them, so
PLIGRTL converts (`plirtl_convert.mar`), each routine given the
source's and target's descriptors: `PLIG$CVT_PF` turns the digits into
text with `CVTPS` and has LIBRTL's `OTS$CVT_T_x` read it, which rounds
once; `PLIG$CVT_FP` gets the value's exact decimal digits from LIBRTL's
`OTS$$CVT_x_T_R8` and keeps those before the target's scale, with `CVTSP`
and an `ASHP` that traps (DV) when the value is too large.

### 7.9 Powers and built-ins

`x ** n`, a FIXED x and a small unsigned integer constant n, is FIXED in
IBM's rules, so sema writes it as multiplications (`sema/power.go`'s
`products`), in the order `vaxfloat.PowerBySquaring` uses: `D**3` is
`D*(D*D)`, and the multiplication rule then types each product exactly,
DEC(17,6) for D FIXED DECIMAL(5,2). Every other power is a `Power` node,
FLOAT, lowered to a call of the OTS$ routine of its format and exponent
(`OTS$POWRJ`, `OTS$POWDD`, `OTS$POWHJ_R3`, ...), the arguments pushed by
value.

The arithmetic built-ins are mostly not instructions (`ir/lowerbuiltin.go`
has each one's code). ABS, SIGN, MAX, MIN, MOD, FLOOR, and CEIL each need
a test inside the value's computation, which the IR's `When` statement
holds: a test and the statements it runs, all one statement, so a
built-in can stand in a condition's Before statements without a branch
of its own. ROUND is an `ASHP` whose round operand is 5, which rounds half
away from zero, exactly as PL/I's ROUND does. TRUNC, ADD, MULTIPLY,
DIVIDE, and the conversion built-ins are Converts and Ariths that sema
built. FLOAT's FLOOR, CEIL, TRUNC, and MOD, and the mathematical functions
ACOS to TANH, call MTHRTL through `MathCall` (`MTH$DSQRT`, `MTH$GMOD`,
...), arguments by reference, an H_floating result through a hidden
first argument. `TestMathRoutinesExist` checks that every name lowering
can make is in govax's MTHRTL.

Folding a function of constants must give the routine's answer to the
bit, so sema uses MTHRTL's own arithmetic: `internal/mthrtl/mthfn`, a
package that knows the functions but nothing of the machine, which both
MTHRTL's shims and the compiler import.

### 7.10 Writing numbers: PUT LIST in PLIGRTL

PUT LIST passes each item to `PLIG$IO_PUT` with a class SD descriptor
saying what it is: the data type (packed, a binary integer, F, D, G, H),
the precision in DSC$B_DIGITS (or the length, for packed), and the scale
in DSC$B_SCALE, as the negative power of ten the calling standard
defines, or of two with DSC$V_FL_BINSCALE set. `PLIG$$EDIT_NUMBER`, in
`plirtl_convert.mar`, then lays the value out, for PUT LIST and for a
conversion to CHARACTER (`PLIG$CVT_TEXT`) alike:

- **FIXED DECIMAL(p,q)**: `SCALED_PATTERN` builds an `EDITPC` pattern
  from the scale, so one instruction writes the digits, the point, and
  the sign in p+3 characters.
- **Scaled FIXED BINARY**: `BINARY_SCALE` turns a·2⁻ᵠ into a decimal
  value exactly (a·5ᵠ, by `POWER`'s packed powers of 5), truncates it to
  ⌈q/3.32⌉ places, and writes it as FIXED DECIMAL.
- **FLOAT**: `FLOAT_ITEM` gets the value's digits from LIBRTL's
  `OTS$$CVT_x_T_R8`, rounds them half up to the precision, and writes
  `±d.ddd...E±xx` with two, three, or four exponent digits by format.

### 7.11 How it is tested

Each pass has golden files: the program, and what the pass makes of it,
compared line by line, so any change to a type rule or an instruction
sequence shows in a diff. Sema's (`arith.pli`, `power.pli`,
`builtins.pli`, `math.pli`) hold every type and every error message;
`ir`'s and `codegen`'s (`decimal.pli`, `scaled.pli`, `float.pli`,
`convert.pli`, `power.pli`, `builtins.pli`, `math.pli`) the statements
and the MACRO. `TestArithResult`, `TestFloatFormat`, and `TestConstants`
hold the table, Table 8-3, and the constants' types and values to the
survey's examples.

The corpus (`testdata/pli`) runs whole programs. Their expected output
can't come from a real VAX-11 PL/I, and mustn't be copied from govax's
own run, so it was worked before each run by an independent model: a
Python program that applies the type table, rounds every floating-point
operation as the VAX does (to the format's bits, ties away from zero),
computes the mathematical functions with Python's `decimal` module at
90 digits, and lays the items out by PUT LIST's rules. Where the run and
the model disagreed, the cause was found before either was changed
(twice it was the model). The programs `formats`, `cvtfmts`, `powfmts`,
`bifmts`, `mathfmts`, and `numfmts` in `testdata/pli/variants` are built
without and with `/G_FLOAT`, so every floating format runs.

### 7.12 What the phase leaves for later

Conversions between numbers and strings, and PICTURE (section 8), use
the result-type table and the conversion lowering this section
describes. The conditions (FIXEDOVERFLOW, OVERFLOW, UNDERFLOW,
ZERODIVIDE) are the hardware's traps and faults and MTHRTL's errors,
which ON-units take (section 11). The base of a
power written as products is evaluated once per factor, which is
invisible until a function reference (Phase 125) can be a base.

## 8. Strings, bits, and pictures

PL/I's other computational types are strings: CHARACTER(n), which may be
VARYING; BIT(n), which may sit at any bit of a byte; and PICTURE, a
number kept as the characters a picture edits it to. Every conversion
among them and the numbers is defined (the 1983 manual's Appendix A), and
a dozen built-in functions work on them. This section is how govax
compiles them (the user's side is PLI-MANUAL.md's section 6.10;
`docs/planning/PHASE-124 - PLI strings bits and pictures.md`'s Part A
has the survey).

The design in one sentence: **a string is a place and a length, the
length a constant or a value the program computes; sema makes every
conversion a node, as for numbers; and what the VAX's string
instructions can't do in a line or two is one PLIGRTL routine, which
assignment, the built-ins, and stream I/O all share.**

### 8.1 Character strings are places and lengths

The IR's `Text` (`ir.go`) is a character string: `At`, where its
characters are, `Length`, the most it can be, and `Len`, its length when
the program computes it (nil when `Length` is it). So a CHARACTER(10)
variable is its slot and 10; a VARYING one its slot two bytes in, at most
its maximum, `Len` the word at its slot; `SUBSTR(S, I, J)` is S's place
moved I-1 bytes on (`after`), J long, with no move at all; `X || Y` a
temporary with X's characters and then Y's at X's length; `TRIM(S)` the
part of S that is left. A `Move` between two `Text`s is `MOVC3` when
their lengths agree and `MOVC5` with a blank fill when they don't, which
is assignment's padding and cutting (12.1) for nothing; a comparison is
`CMPC3` or `CMPC5`, the shorter padded with blanks.

Every temporary has the most bytes its string can take, which sema knows
when compiling. When that is too many for the frame (more than 4,096) or
isn't known at all (`COPY(S, N)` with N computed, `HIGH(N)`,
`CHARACTER(X, N)`), the string is made on the stack: a `StackAlloc`
subtracts the bytes it needs from SP and keeps the address in a slot, the
place is reached through it (`Mem.Deferred`, `@slot(FP)`), and the
statement's first one saves SP (`SaveSP`) so that its end can give the
room back (`RestoreSP`), and a loop doesn't grow the stack. Sema allows
such strings only in assignments and PUT statements, whose code runs
straight through (`needStack`).

### 8.2 Bit strings are fields

A bit string's first bit is the lowest bit of its lowest byte, which is
the VAX's own order for a bit field, so a bit string of 32 bits or fewer
is just a longword: `EXTZV` reads one from any bit (`Field`), `INSV`
stores one (`Insert`), and padding with zeros or cutting on the right
comes free, since the field's other bits are zeros. `^` is `XORL3` with
the length's mask, `&` and `|` `BICL3` and `BISL3`, `=` a `CMPL`; the
order of two strings, first bit first, is an `XORL3` to find where they
differ and `FFS` to find the first such bit (`BitOrder`). A place (`Mem`)
carries a bit offset (`Mem.Bit`), so an unaligned member of a structure,
or an element of a packed array of BIT(3), is its byte and its bit. A
longer string goes to PLIRTL_BITS's routines by class UBS descriptors,
which carry a bit position: a move (from the end back when the strings
overlap that way), the logical operations by a truth table, a
comparison, and a test for any 1.

### 8.3 Conversions are nodes too

As for numbers (section 7.4), sema writes a `Convert` wherever a value
meets a type of another family, and lowering turns it into calls:

| From → to | How |
|---|---|
| number → character | `PLIG$CVT_TEXT`, given the number's PUT LIST descriptor: the same editing (`PLIG$$EDIT_NUMBER`) PUT LIST writes with, so the two are one rule |
| character → number | `PLIG$CVT_FROM_TEXT`, a reader of PL/I's constant syntax: to packed, the first significant digits by `CVTSP` and an `ASHP` by the rest; to FLOAT, the checked text to LIBRTL's `OTS$CVT_T_x`; a FIXED BINARY target through FIXED DECIMAL(31,q) |
| number → bits | the integral part as FIXED BINARY(31), then `PLIG$CVT_L_TO_BITS`: its low bits, as many as IBM's length rule gives (p-q, ⌈3.32(p-q)⌉, ...), most significant first |
| bits → number | `PLIG$CVT_BITS_TO_L`: the bits doubled in one at a time, with IV enabled so that 2³¹ traps |
| bits ↔ characters | `PLIG$CVT_BITS_TEXT` and `PLIG$CVT_TEXT_BITS` |
| anything → picture, picture → number | section 8.4 |

A constant is converted when compiling instead, by Go functions that
follow the same rules (`sema/convert.go`'s `TextForm` and `ParseNumber`),
so `C = 5` stores `'   5'` and `'1.5' + 1` is 2 without a call. A
conversion between families that a program writes without a conversion
built-in is reported (ASSIGNCVT, INITCVT, NOTARITH, NOTBIT), a warning,
since 12.4.3 asks for one; a comparison of a number with a string is an
error (BADCOMPARE). The run-time conversions signal PL/I's ERROR
condition, `PLI$_ERROR` with the cause `PLI$_CNVERR` (or `PLI$_CVTPICERR`
for a picture's edit), through `PLIG$ERROR` (section 11).

### 8.4 Pictures: EDITPC and a model of it

A picture is read once, by the leaf package `internal/pli/picture`,
which checks 8.2.4.4's rules (BADPICTURE, naming the rule, and DUPSIGN)
and makes three things from it: p and q, the FIXED DECIMAL(p,q) value it
holds; a role for each character it edits to (none, a digit, a Y digit,
a T, I, or R digit); and a pattern for the VAX's `EDITPC`, the
instruction built for COBOL's PICTURE clause. Nearly every picture
character is an EDITPC operator or two: a 9 is `EO$MOVE` after
`EO$SET_SIGNIF`, a Z a plain `EO$MOVE` (a leading zero becomes the fill),
an insertion character `EO$INSERT`, a drifting `$` string `EO$LOAD_SIGN`,
`EO$FLOAT` for its digits, and `EO$END_FLOAT`, which puts the `$` just
left of the first significant digit, exactly the manual's rule; CR is two
`EO$LOAD_MINUS` and `EO$STORE_SIGN`. Two characters have no operator, Y
(a zero always blank) and T, I, R (a digit and a sign in one letter),
and are fixed up after the EDITPC by their roles.

The compiler writes each picture's block (its length, p, q, whether it
is signed, the roles, and the pattern) once in the routine's constant
data, and PLIRTL_PICTURE's three routines work by it: `PLIG$PIC_EDIT`
(EDITPC, the fix-ups, and ERROR for a negative value given a picture
that can't show a sign), `PLIG$PIC_VALUE`, and `PLIG$PIC_VALID`. Reading
a value back from a picture's characters is the clever part, and the
simple one: read each digit position's digit (anything else counts as
0), then edit that value back, positive and then negative, and accept the
characters only if one of them comes out the same. That is VALID's own
definition (19.2: "any of the character strings that can be created by
the picture"), so extraction and VALID can never disagree with editing.

The package's `Edit` runs the same pattern the same way in Go, and sema
folds a constant given a picture with it, so `CODE = -123` with CODE
`PICTURE '99T'` stores `'12L'` when compiling. The package's tests hold it
to the manual's examples (CREDIT, PRICE, BAD_PRICE, NUM, BAD_NUM, VALP)
worked by hand.

In sema a picture is its own `Kind`, its value where a number is needed
(`picValue`, a `Convert` to FIXED DECIMAL(p,q)) and its characters where
a string is (`picText`); in the IR its characters are its place.

### 8.5 The string built-ins

Sema's `stringfns.go` types COLLATE, HIGH, LOW, COPY, INDEX, SEARCH,
VERIFY, TRANSLATE, TRIM, and BOOL, and folds any whose arguments are
constants with `internal/pli/strfn`, the Go definitions the preprocessor
uses too, so `%IF INDEX(...)` and `INDEX(...)` can't disagree. The rest
become `BuiltinCall`s, which PLIRTL_STRING's routines compute: INDEX by
`MATCHC`; SEARCH and VERIFY by a 256-byte table of the second string's
characters and `SCANC` or `SPANC`, which look each character of a string
up in such a table; TRANSLATE by a table built from d back to front (so a
character's first place in d wins) and `MOVTC`; TRIM by `SKPC` or `SPANC`
from the left and the table from the right, its result the part of the
string left; COPY by `MOVC3` or `PLIG$BIT_MOVE` per copy; BOOL by
`PLIG$BIT_OP`, whose truth table is BOOL's third argument's own layout.
BYTE, RANK, UNSPEC, and STRING (`overlay.go`) need no routine: UNSPEC
and STRING are their argument's place seen as bits or characters, which
is also why they work as pseudovariables, a store into them a move into
that place.

### 8.6 How it is tested

Each pass's golden files (`strings`, `bits`, `strcvt`, `bitcvt`,
`pictures`, `strfns`, `convfns`) hold the types, messages, statements,
and MACRO. `strfn`'s `TestManualExamples`, `picture`'s
`TestManualExamples`, `TestRules`, and `TestValid`, and sema's
`TestTextForm` and `TestParseNumber` hold the Go definitions to the
manual. The corpus runs `varying`, `bits`, `strcvt`, `bitcvt`,
`pictures`, `strfns`, `convfns`, `textproc`, `bitsets`, and `report`,
and the failure programs `chrovf`, `cnverr`, `bitovf`, `biterr`,
`picerr`, and `picbad`, whose output ends in VMS's catch-all message;
a program that converts implicitly has its expected warnings in a
`.msg` file beside its expected output.

### 8.7 What the phase leaves for later

The ERROR condition was `OTS$_INPCONERR` or `OTS$_OUTCONERR` until Phase
127 made it PL/I's (section 11). A string of a computed length may be made only in an assignment or
a PUT statement; an IF's or DO's test that needs one is NOTIMPL until a
later phase lets a test's room go back on each of its edges. The run-time
extents of AUTOMATIC strings (`CHARACTER(N)` with N computed at block
entry) are Phase 125's, with parameters' `*` extents. GET and PUT EDIT
use the same conversion routines, and the P format item the picture
blocks (section 12).

## 9. Blocks, frames, and calls

PL/I's control flow is DO in every form, SELECT, GOTO with label values,
and LEAVE; its blocks are procedures and begin blocks, nested as deep as
the program likes, each seeing the variables of the blocks around it,
each procedure callable recursively, with parameters, a RETURNS type,
ENTRY statements, and entry values that can be stored and called later.
This section is how govax compiles them (the user's side is PLI-MANUAL.md's
chapter 7; `docs/planning/PHASE-125 - PLI control flow and procedures.md`'s
Part A has the survey).

The design in one sentence: **every block is a VAX routine with a frame
of its own, called by CALLS, finding the frames of the blocks around it
through a static link its caller puts in R1; a call is matched to a
signature, and its value comes back the way the VAX calling standard
says for its type.**

### 9.1 Statements that choose and repeat

A DO group is lowered to blocks of the IR joined by branches
(`ir/lowerstmt.go`): a WHILE's test before the body, an UNTIL's after
it, a controlled DO's start, limit, and step each computed once into
held temporaries (sema's `Held`), its test chosen by the step's sign when
the step isn't a constant (14.1.4). Several specifications
(`DO I = 1 TO 3, 10, 20 BY 5`) share one body: a hidden index says which
specification's next step the loop's end takes. LEAVE jumps to the
group's exit block, found in a map by the group sema matched it to.

SELECT is a chain of tests in the order written, the first true WHEN's
action run, then a jump out; with no OTHERWISE, falling off the end calls
`PLIG$ERROR(1)`. GOTO a label constant is a branch to its statement's
block. A LABEL value is two longwords, the statement's address and the
frame of the activation it belongs to (`SetLabel`: `MOVAB label`, `MOVL
FP`); a GOTO through one compares the frame with FP and jumps
(`JumpVia`), and a frame of another activation is a non-local GOTO,
`PLIG$GOTO` (section 11). A GOTO to an element of a label array with a
computed subscript is `CASEL` (`Switch`).

`PLIG$ERROR(code)` (PLIRTL_CONTROL) is the ERROR condition where the
compiled code finds it: `PLI$_ERROR` signaled with the code's cause
(section 11).

### 9.2 Every block is a routine

A begin block or an internal procedure is a routine of its own, named
for the blocks around it (`OUTER.INNER`, `OUTER.BEGIN$14` for a begin
block on line 14, which VAX-11 PL/I's traceback shows as `BEGIN%14`; since
Phase 132 govax's MACRO names the traceback's routines that way,
`internal/dbgtable`'s `PLIRoutine`), with its own
`.ENTRY`, its own frame, and its own AUTOMATIC variables, made afresh at
each call; that is all recursion needs. A begin block is called where it
stands (`CALLS #0`), and returns 0 at its END or 1 for a RETURN in it
(which returns from the procedure around it, 13.1.6): its caller tests R0
and returns too.

A block reaches its own variables from FP. To reach an outer block's, it
needs that block's frame, and the frame it was called from may be
anything (a recursive call's, a sibling's). So the caller passes the
**static link**, the frame of the block the callee is declared in, in
R1, which the callee's first instruction saves in its frame (`$LINK`). A
reference n blocks out walks the chain n times (`frameOf`: one load of
`$LINK` per block between), and the IR's place carries that frame
(`Mem.Frame`) so the code generator writes `@` or loads it into a
register as it needs. The caller knows which frame to pass: its own FP
when the callee is declared in the calling block, else the link walked
out to the block that declares it.

### 9.3 Parameters and arguments

A parameter's slot holds its argument's address, copied from the
argument list at entry (`Arg n` is `n*4(AP)`); the variable is reached
through it (`Slot.Indirect`, so a `Mem` is `Deferred`). A
`CHARACTER(*)` parameter's argument is a class S descriptor, whose
pointer and length the slot keeps, eight bytes; an AUTOMATIC
`CHARACTER(N)` with N an expression is made on the stack at block entry
and kept the same way (`Type.Star`).

Sema's `arguments` matches a call's written arguments to the callee's
parameters (`args.go`): a variable of exactly the parameter's type goes
by reference, its address; anything else is a **dummy argument**, the
value converted into a temporary of the parameter's type whose address
goes instead (DUMMYARG warns of a variable so converted, unless written
in parentheses of its own). Arrays and structures must have their
parameter's shape (TOPOLOGY) and always go by reference.

### 9.4 Functions and their values

A procedure with RETURNS is a function. Sema gives it a `$RESULT`
symbol, the value's place inside it: RETURN(e) is the assignment of e,
converted to the RETURNS type, to `$RESULT`, then the return, so a
RETURN in a begin block reaches it through the link like any outer
variable. Where the value goes is the calling standard's choice by type
(`sema/functions.go`'s `ResultMechanism`):

| RETURNS type | How the value comes back |
|---|---|
| FIXED BINARY, F/D/G FLOAT, ALIGNED BIT(≤32), LABEL, ENTRY | R0, or R0:R1: the function's eight-byte `$RESULT` slot loaded by `MOVQ` at its RET; the caller `MOVQ`s them to a temporary |
| FIXED DECIMAL, H FLOAT, CHARACTER(n), BIT, PICTURE | a hidden first argument, the address of the caller's temporary; `$RESULT` is a parameter reached through it |
| CHARACTER(n) VARYING | the same, by a class VS descriptor of the caller's temporary |
| CHARACTER(*) | an empty class D descriptor the caller makes; RETURN fills it with LIBRTL's `STR$COPY_DX`, and the caller copies the string to the stack and gives the descriptor's storage back with `STR$FREE1_DX` |

In the caller a function reference (`FuncCall`) is a place, like a
variable: the IR's `funcCall` makes the call and gives back the value's
temporary, so every path that reads a variable (a binary value, a
string, a packed or floating operand) reads a function's value the same
way. One subtlety: sema writes a small FIXED power as its products
(`X**3` is `X*(X*X)`), the base's expression in each factor, so for
`F(X)**3` the base is wrapped in a `Shared` node, computed once into a
temporary at its first place and read at the others.

A main procedure with RETURNS gives back a value in R0, which is the
image's exit status. A function that reaches its END calls
`PLIG$ERROR(4)`.

### 9.5 Entry points and entry values

An ENTRY statement is another way into its procedure, with its own
parameters (`sema/entries.go`'s `EntryPoint`; every entry point's
`Signature` is its parameters and RETURNS). The IR lowers the body once
and gives each entry point a prologue after it (`entryPrologue`): it
does what the routine's start does (saves the link, takes its result's
and parameters' addresses from its own argument list, makes the
run-time extents and AUTOMATIC INITIAL) and jumps to the ENTRY
statement's place in the body, which reached in sequence does nothing.
The code generator writes each prologue's `.ENTRY` with the routine's own
entry mask and frame, since they share the frame and the registers.

An ENTRY value is two longwords like a LABEL value: the routine's address
and the static link its call needs (0 for an external procedure).
`SetEntry` makes one from an entry constant, with the link the caller
would have passed; a call through one (`Call.Via`) puts the routine's
address in a register, the second longword in R1, and does `CALLS
#n,(Rn)`. So an internal procedure stored in a variable, passed to
another procedure, and called from there still finds the variables of
the activation it was taken in.

A call's `Callee` says which of three things is called: an internal
procedure (its routine's name follows from its parent's, and the link
from where the call stands), an external procedure (its global name, no
link), or an entry value.

### 9.6 Calling other languages

A declared entry's descriptors say how each argument goes (13.2.2):
`VALUE` puts a longword in the list, the argument converted to FIXED
BINARY(31), BIT(32) ALIGNED, or an ENTRY value's routine address; `ANY`
takes any variable by reference and makes dummies of the User's Guide's
types; the `DESCRIPTOR` built-in passes a descriptor (the same class S,
VS, SD, and UBS descriptors PUT LIST uses); `OPTIONS(VARIABLE)` lets a
call give more arguments or fewer. A routine VMS or another language
calls knows nothing of R1, so an internal procedure passed by value must
need no static link: sema marks each block that reaches a variable,
label, or procedure of a block around it (`upLevel`, at every name it
resolves), and NOLINK refuses such a procedure once the whole program is
analyzed. The modules corpus's `mixed` program links PL/I with MACRO and
with govax's own FORTRAN, each calling back into PL/I.

### 9.7 How it is tested

Each pass's golden files (`doforms`, `gotos`, `begins`, `procs`, `args`,
`functions`, `entries`, `foreign`) hold the statements, routines, and
MACRO; sema's hold every message of the phase. The corpus runs
`doforms`, `gotos`, `selerr` (SELECT's ERROR), `begins`, `procs`, `args`,
`funcs` (every way a value comes back, and `$STATUS`), `entries`, and
`recurse` (a tree, Ackermann, Hanoi, permutations), and the modules
corpus `mixed`.

### 9.8 What the phase leaves for later

Non-local GOTO and the ERROR condition came with Phase 127 (section 11). Arrays with `*` bounds, `CHARACTER(*) VARYING` and `BIT(*)`
parameters, structures with `*` extents, and structure descriptors in an
ENTRY declaration are NOTIMPL, as is an ENTRY statement whose RETURNS
differs from its procedure's. A computed-length string, a
`CHARACTER(*)` function's value among them, may be made only in an
assignment, a PUT, or a RETURN. Omitted arguments in the middle of a list
aren't read. Up-level references walk the link at every use until
Phase 131's /OPTIMIZE.

## 10. Storage classes and based data

Beyond AUTOMATIC and STATIC (section 5), PL/I has variables with no
storage of their own (BASED, DEFINED), storage the program makes and
gives back (ALLOCATE, FREE, CONTROLLED), pointers and offsets to reach
it, and areas to put it in. This section is how govax compiles them (the
user's side is PLI-MANUAL.md's chapter 8; `docs/planning/PHASE-126 - PLI
storage classes and based data.md`'s Part A has the survey).

The design in one sentence: **a reference carries where its storage is
(a locator, a base, a generation), and the IR turns each reference into
a place reached through a temporary holding that address, computed at
the reference, so every path that reads or writes a variable works
unchanged.**

### 10.1 Locators

POINTER and OFFSET are longwords (`PointerValue`, `OffsetValue`, sema's
`IsLocator`); with LABEL and ENTRY values they are `Noncomputational`:
`=` and `^=` only, assigned only from their own kind. In the IR a
locator is just a longword value: stores, compares, arguments, and R0
need nothing new. An offset converts to a pointer by its area's address
(`Relocate`: the value, if not null, plus or minus `ADDR(area)` in a
`When`), made by assignment (the value's area, or the target's through
`areaHint`), when an offset locates a based variable, and by the OFFSET
and POINTER built-ins. NULL() is 0, and so is the null offset, which an
area's reserved first longword keeps from being any block's.

### 10.2 Based references

Sema gives every reference to a BASED variable (or a member or element
of one) a `Locator`: the one written with `->`, or the declaration's,
analyzed once in the declaring block and marked for the static link of
the block using it (`locate`, `declaredLocator`, `usesLocator`; P->Q->X
is X at the Q found at P). Every reference goes through `ref`, which
does this. The IR's `symMem` loads the locator into a temporary and
returns a deferred place through it, a member's offset and bit added;
`placeOf`, `elemMem`, and the aggregate walks all ask it, so a based
array's element or a based structure's member costs nothing more than
the load. A based CHARACTER(N) whose N is an expression is a `Star`
string, its place a temporary holding its address and N's current value,
as a CHARACTER(*) parameter's slot does.

### 10.3 The heap and controlled generations

ALLOCATE and FREE of a based variable call PLIGRTL's PLIRTL_STORAGE
(`PLIG$ALLOCATE`, `PLIG$FREE`), over LIB$GET_VM and LIB$FREE_VM, each
block with an 8-byte header holding its size so that FREE gives back what
ALLOCATE got whatever has changed since. A CONTROLLED variable has an
anchor longword in `$DATA`, its newest generation's address; a generation
is a heap block with a 16-byte header (the previous generation, the
count, the extent, reserved), linked and counted in line at ALLOCATE and
unlinked at FREE; a reference loads the anchor and is the ERROR condition
(`PLIG$ERROR` 5) with none; ALLOCATION reads the count, ADDR the newest's
storage or null.

### 10.4 Areas

An AREA is storage the program manages (VAX-11 PL/I has no ALLOCATE IN):
its first longword is made zero when an area is made, it is assigned
whole from an area of its extent (a `Move`), and it is in no expression.
The User's Guide's Sample Program 18-1, an allocator in PL/I itself, is
the corpus's `arealloc.pli`.

### 10.5 Defined variables and REFER

A DEFINED variable's place is its base reference's, lowered at each
reference so the base's subscripts follow their variables
(`definedMem`), moved on by POSITION (bytes, or bits for a bit overlay).
Sema's rules are 9.7's, plus VAX-11 PL/I's looser view of a base's
storage when no rule matches (DEFMATCH).

In a BASED structure, a CHARACTER or AREA member with REFER is laid out
with no size; each member after it carries the REFER'd members before it
(`ReferAfter`), and its place adds their lengths, read from their objects
through the same locator, to its constant offset (`referSizes`). ALLOCATE
computes the REFER elements, gets the constant part plus their sum, and
stores each in its object in order.

### 10.6 The storage built-ins

SIZE is a constant except for a string of a run-time length; INT and
POSINT are a `Field` (signed, EXTV, for INT; zero-extended, EXTZV, for
POSINT) at the storage's place moved on by the position, and as
pseudovariables an `Insert` (INSV).

### 10.7 How it is tested

Each pass's golden files (`pointers`, `allocate`, `areas`, `controlled`,
`defined`, `refer`, `storfns`) hold the types, every message, the
statements, and the MACRO. The corpus runs `pointers`, `heap`, `areas`,
`control`, `ctlerr` (no generation), `defined`, `refer`, `storfns`,
`arealloc`, and `treeheap`; the modules corpus `common` shares storage
with govax's FORTRAN COMMON blocks and a MACRO psect.

### 10.8 What the phase leaves for later

The ERROR condition is PL/I's since Phase 127 (section 11). READ SET is Phase
129's. A REFER'd array, bit string, or VARYING string, REFER in an array
of structures or a union, and such a structure used whole; AREA(*)
parameters and AUTOMATIC areas of computed extent; arrays with computed
bounds in BASED and CONTROLLED structures (with the AUTOMATIC ones); and
a defined variable of computed extents are NOTIMPL. Abbreviations other
than ALLOCN and PTR (BIN, DEC, CHAR, ...) aren't recognized.

## 11. Conditions and ON-units

PL/I's conditions are its exceptions: a division by zero, an overflow, the
end of a file, an error the run-time library finds, or one the program
signals. An ON statement establishes an ON-unit, a block of code to run
when one happens in the block or anything it calls; REVERT cancels it;
SIGNAL raises one; an ON-unit may end normally, go to a label outside
itself, stop the program, or pass the condition on. This section is how
govax builds them on VMS's own condition handling (the user's side is
PLI-MANUAL.md's chapter 9; `docs/planning/PHASE-127 - PLI conditions.md`'s Part
A has the survey).

The design in one sentence: **a block with ON statements puts PLIGRTL's
condition handler in its frame, where VMS looks for one, and keeps a small
table of its ON-units at the top of its frame, which the handler reads;
everything else, from ONCODE to non-local GOTO, follows from VMS's
signal and mechanism arrays and its `$UNWIND`.**

### 11.1 VMS's side, briefly

When the VAX raises an exception (an integer overflow, a floating
fault) or a program calls LIB$SIGNAL, VMS makes a *condition*: a 32-bit
condition value and a *signal array* (its count, the value, the
condition's arguments, the PC and PSL). It then walks the call frames
outward from the one the condition happened in, following each frame's
saved FP, and calls the routine whose address a frame holds in its first
longword, `0(FP)`: that frame's *condition handler*. The handler gets the
signal array and a *mechanism array* (whose second longword is the frame
the handler belongs to, its *establisher*, and third the *depth*, how
many frames below it the condition happened). It answers SS$_CONTINUE
(the program goes on where it was), SS$_RESIGNAL (VMS tries the next
frame out), or calls `$UNWIND` to have frames removed when it returns.
With no handler taking it, VMS's catch-all writes the message and a
traceback, and ends the image for a severe condition. govax's
`internal/corevms` does all of this as VMS does (Phase 70 and earlier).

### 11.2 The ON-unit table and the handlers

sema (`sema/conditions.go`) gives each condition PLIGRTL's number
(`CondCode`: ANYCONDITION 1, ENDFILE 2, ..., ZERODIVIDE 12), each ON
statement of a block a cell of its table (`On.Cell`, counted in
`Block.OnCells`), and makes every ON-unit a nested block: a begin block
as written, or one sema builds around a single statement while the
declarations are read (`wrapOnUnit`), so the ON-unit is a routine of its
own (`OUTER.ON$n`) with the establishing block's frame as its static
link. The table is at the top of the frame, where sema's layout leaves
room before the variables (`Block.OnTableSize`):

```text
 -4(FP)           n, the number of cells
 -4-16n(FP)+16k   cell k: the condition's number (0, empty)
                          its file's cell, or VAXCONDITION's value
                          the ON-unit routine's address
                          a longword reserved
```

The IR (`ir/lowercondition.go`) writes the entry code: `SetHandler` puts
`PLIG$HANDLER` (for a main procedure, `PLIG$MAIN_HANDLER`) at `0(FP)` by
`MOVAB G^...,(FP)`, the count goes in, and each cell's first longword is
cleared. An ON statement makes its ON-unit's routine and calls
`PLIG$ON(cell, condition, qualifier, routine)`, which empties any other
cell of the block for the same condition and qualifier and fills its
own; REVERT calls `PLIG$REVERT(condition, qualifier)`. The frame's end
ends them all. A block with no ON statements has no handler, so VMS
passes over it, which is PL/I's dynamic rule: the search goes from the
block the condition happened in to the block that called it.

`PLIG$HANDLER` (`plirtl_condition.mar`) classifies the condition
(`CLASSIFY`: the value's identity, without its severity and control bits;
its PL/I condition, from a table of the values each stands for, the
hardware's traps and faults, the `PLI$_` values SIGNAL uses, MTHRTL's
floating overflow and underflow; and a file condition's file, from its
signal array), then searches the frame's cells (`SEARCH_FRAME`) in the
User's Guide's order: a VAXCONDITION ON-unit for exactly that value, the
PL/I condition's own (the same file's, for a file's condition), then
ANYCONDITION's. It calls the ON-unit through `CALL_UNIT`, with `CALLG` of
the handler's own argument list and R1 the establisher's FP, so the
ON-unit sees its block's variables and its AP is what ONARGSLIST
returns.

### 11.3 What an ON-unit knows

Every ON-unit's entry code saves its AP (`$ARGLIST`). ONCODE, ONARGSLIST,
ONFILE, and ONKEY in the ON-unit, or in a begin block inside it, reach
that slot through the static links (`onArgs`); anywhere else sema makes
them constants, 0, a null pointer, and the null string. ONCODE is
`PLIG$ONCODE`: the signal array's value, or, for the ERROR condition as
PLIGRTL signals it (below), its cause. ONFILE and ONKEY copy a file
condition's name or key from its signal array (`PLIG$ONFILE`,
`PLIG$ONKEY`). A file's condition carries four arguments after its value:
the file's name by descriptor (for the message, and ONFILE), the file's
*cell* (an external longword in a section named for the file, its
identity, which holds its control block's address, section 12), flags (1
for a SIGNAL statement, whose ONFILE is the null string), and the key.

### 11.4 How an ON-unit ends

- **Normally.** `CALL_UNIT` returns SS$_CONTINUE, and the program goes on
  where it was. For a floating fault (overflow, underflow, division by
  zero), whose instruction hasn't completed, going on would run it again
  and fault again for ever; so `CALL_UNIT` moves the signal array's PC
  past it (`SKIP`, which knows the length of each instruction that can
  fault: a table of their opcodes and operand sizes, and the operand
  specifiers by the VAX's addressing modes), as after a trap.
- **RESIGNAL.** `PLIG$RESIGNAL` finds the ON-unit's frame by its saved PC
  (`UNIT_RETURN`, the instruction after CALL_UNIT's CALLG) and sets a flag
  in CALL_UNIT's frame, which then answers SS$_RESIGNAL.
- **GOTO.** A GOTO to a label of an outer block (from an ON-unit, a begin
  block, a procedure, or through a LABEL value of another activation) is a
  *non-local GOTO*. The IR exports the label's block from the outer
  routine (`Block.Exported`, labeled `ROUTINE.$Gn`, so the nested
  routine can name it, `CodeAddr`) and calls `PLIG$GOTO(address, frame)`,
  the frame being the outer block's activation, the static link walked.
  `$UNWIND` only works while a condition is handled, so `PLIG$GOTO`
  (`plirtl_goto.mar`) puts a handler in its own frame and signals; that
  handler, the first VMS calls, counts the frames from `PLIG$GOTO`'s out
  to the target and calls `$UNWIND` with the label's address as the new
  PC. Each frame removed has its handler called with SS$_UNWIND first,
  so an ON-unit for VAXCONDITION(SS$_UNWIND) or ANYCONDITION can tidy up.
- **A second condition inside an ON-unit.** VMS's search skips the frames
  the first condition's search looked at; PL/I's doesn't (the User's
  Guide's Figure 17-7). `CALL_UNIT`'s frame has a handler of its own,
  `NESTED_HANDLER`, which VMS calls before it skips, and which searches
  those frames itself (`WALK_FRAMES`: from the first condition's frame,
  found from its mechanism array's establisher and depth, out to the
  establisher). When none takes it and that establisher is the main
  procedure, VMS's search, skipping the main procedure's frame, would
  never reach `PLIG$MAIN_HANDLER`'s defaults (11.5), and its last-chance
  handler would report the condition instead (VMS 7.1 did, for an ERROR
  ON-unit that filled SYSPRINT's page), so `NESTED_HANDLER` does the
  defaults that go on itself: ENDPAGE's new page, FINISH, NAME's message.
  An inner block's ON-unit needs nothing: VMS goes on to the frames
  outside it, the main procedure's among them.

### 11.5 The main procedure's default, and FINISH

A main procedure always has `PLIG$MAIN_HANDLER` and a table. After its
own ON-units, it applies PL/I's default to a condition no ON-unit took:
ENDPAGE and FINISH go on; UNDERFLOW writes the condition's message as a
warning and clears the PSW's FU bit in the signal array's PSL, so the
instruction runs again and the VAX gives zero; a fatal ERROR runs FINISH
and goes to VMS; anything else is ERROR, searched for in every frame
from the condition's out (`WALK_FRAMES`, with the original signal array,
so ONCODE is the original value), and with none reported in PL/I's terms
(`PLI_MESSAGE`: `%PLI-F-ERROR` with the condition's severity and the PL/I
condition's line) before VMS's catch-all writes its own and the
traceback.

FINISH is `PLIG$FINISH`, once: STOP calls it before `$EXIT`, a main
procedure's END and RETURN call it before they put the value in R0, the
main handler calls it for a fatal ERROR, and an exit handler calls it at
any other image exit (declared by `PLIG$ON` with the first FINISH
ON-unit, and called by SYSPRINT's own exit handler first, so the
ON-unit's output is written). It walks every active frame with a
PLI$_FINISH signal array of its own; the innermost FINISH ON-unit takes
it.

The ERROR condition the compiled code or PLIGRTL finds (an
unmatched SELECT, a function's END reached, a conversion of a string that
isn't a number, ...) is `PLIG$ERROR(code)`: LIB$SIGNAL of `PLI$_ERROR`
with the code's cause as a second message (`PLI$_NOSELECT`,
`PLI$_CNVERR`, and two of govax's own), the chain VAX-11 PL/I's run-time
library signals. If an ERROR ON-unit ends normally, the image exits with
`PLI$_ERROR`.

### 11.6 How it is tested

The condition values are VMS's (`testdata/pli127`, a probe of PLIMSG.EXE
on the simh VAX; `vmsdef/plimessages.go` has them with govax's texts).
Sema's `conditions` golden holds every message; the IR's and codegen's
`conditions` and `nonlocal` the tables, handlers, and calls. The corpus
runs `conds` (the search, REVERT, VAXCONDITION, ANYCONDITION, RESIGNAL,
SIGNAL), `oncode` (the built-ins and Figure 17-2's argument list),
`nonlocal` (every kind of non-local GOTO, SS$_UNWIND), `onfaults`
(floating faults and Figure 17-7), `finish` and `finerr` (the default and
FINISH), `errcodes` (ERROR's causes), `evaluate` (a recursive evaluator
recovering from each failure), and `deeptrace` (a traceback three deep);
the programs that end in an unhandled condition show the PL/I report.

### 11.7 What the phase leaves for later

The I/O conditions' sources are stream I/O's (section 12: ENDFILE,
ENDPAGE, UNDEFINEDFILE) and record I/O's (Phase 129: KEY), which signal
them through the file convention above. The shape of
the PL/I report, UNDERFLOW's default message, an ERROR ON-unit's normal
end, and FINISH run once where the User's Guide describes loops are
govax's choices, unconfirmed.

## 12. Stream I/O and PLIGRTL's files

Phase 128 (`planning/PHASE-128 - PLI stream IO.md`) gave PL/I its
files and stream I/O: FILE constants and variables, OPEN and CLOSE,
GET and PUT with LIST, EDIT, and STRING, print files' lines and pages,
and the conditions ENDFILE, ENDPAGE, UNDEFINEDFILE, and a conversion's
ERROR. The compiler's part is small: it describes each file, evaluates
what a statement names, and calls PLIGRTL, which does the rest.
The library's part is four new MACRO modules: `plirtl_file.mar` (files,
records), `plirtl_stream.mar` (the statements, LIST), `plirtl_getlist.mar`
(LIST's input fields), `plirtl_edit.mar` (format lists), and
`plirtl_print.mar` (lines and pages).

### 12.1 A file's block and its FCB

A file constant (`DECLARE REPORT FILE PRINT OUTPUT`, or SYSPRINT, which
a program uses without declaring) is a **file block**: a program section
named for the file, overlaid and global like a FORTRAN COMMON block, so
that every module naming REPORT shares one (an INTERNAL file's is in
`$DATA`). sema works out the file's description (`sema/files.go`:
`Description`, the attributes of Table 16-1 as bits PLIGRTL uses
too), and lowering fills the block (`ir/lowercondition.go`'s
`fileCell`):

```text
  +0   the FCB's address, 0 until the file is first opened
  +4   the declared attributes (STREAM 1, RECORD 2, INPUT 4, OUTPUT 8, ...)
  +8   ENVIRONMENT's options applied in this phase (IGNORE_LINE_MARKS,
       DEFAULT_FILE_NAME)
  +12  the file's name, a counted string (32 bytes)
  +44  DEFAULT_FILE_NAME's text, a counted string, if there is one
```

The block's address is the file's identity. It is what a FILE value
holds (`FileValue`, a longword: a FILE VARIABLE, a FILE parameter, a
function returning FILE), what an ON-unit for `ENDFILE(IN)` is keyed on
(section 11.2), and what ONFILE finds the name in. A file value must be
able to name a file not yet opened, so it can't be the FCB's address,
which doesn't exist until then. FILE values may only be assigned,
passed, and compared with `=` and `^=` (FILEUSE otherwise).

The **file control block** (FCB) is the library's: made with
LIB$GET_VM at the file's first opening, linked on a list, and kept for
the image's life, so that LINENO still answers after a CLOSE and a file
opened again reuses it. It holds what the opening settled (the merged
attributes, the line size and page size, flags such as PRINT, INPUT,
TERMINAL, EOF), the place in the file (line, page, column), the line's
buffer, GET's field buffer, the last RMS status, and the RMS blocks
themselves: a FAB, a RAB, a NAM, the expanded name, the title, and the
default name. `plirtl_file.mar`'s header lists every field; R11 holds
the FCB's address throughout the stream modules.

### 12.2 Opening, closing, and records

`PLIG$OPEN(file, attributes, title, linesize, pagesize, env, dfn)`
merges the OPEN statement's attributes with the declaration's, adds
the implied ones (Table 16-2: PRINT implies OUTPUT and STREAM; no
INPUT or OUTPUT means INPUT; ...), checks for conflicts, and opens:
`$OPEN` for input, `$CREATE` for output. The name is TITLE's, else the
file's own name; SYSIN and SYSPRINT are first looked for as logical
names and fall back to SYS$INPUT and SYS$OUTPUT (Table 16-3); the
default type is `.DAT`, after DEFAULT_FILE_NAME. A GET or PUT that
finds the file unopened opens it the same way (`PLIG$$IMPLICIT_OPEN`),
with STREAM and INPUT or OUTPUT. A failure signals UNDEFINEDFILE with
the file; if an ON-unit for it returns normally having opened the file,
the statement goes on, else ERROR. The first opening also declares an
exit handler, which ends each open file's line and closes it however
the image ends; `PLIG$CLOSE` does the same for one file.

A stream file's lines are records, kept in the FCB's buffer until the
line ends and then written with the carriage control that places them
(`PLIG$$WRITE_LINE`). The FCB keeps the advance owed before the next
record: 1 for the next line, n after SKIP(n), 0 to print over a line,
and a pending form feed. How that is written depends on the file:

- **A print file on a volume** is VFC records with two bytes of fixed
  control, PRN (as VMS's own print files are): the first byte the line
  feeds before the record, or a form feed; the second a carriage return
  after. The library points `RAB$L_RHB` at the two bytes. govax's RMS
  took this phase to write and read a sequential VFC record's control
  from `RAB$L_RHB` when a program gives one (`internal/rms`'s `put.go`
  and `get.go`); TYPE renders such a file as a terminal would, and
  CONVERT carries the control over.
- **A print file on a terminal or process-permanent file** (SYSPRINT,
  usually) is written with FORTRAN carriage control, as FTNRTL writes
  it: ' ' for a new line, '1' for a new page, '+' to print over.
- **Any other stream file** is plain records, one a line, a blank line
  an empty record.

### 12.3 A statement's calls and its state

A GET or PUT is three kinds of call, which `ir/lowerstream.go` makes:

```text
  PLIG$IO_BEGIN(state, control, file, skip, line, prompt, format, args)
  PLIG$IO_PUT(state, descriptor)      once per data item, PUT
  PLIG$IO_GET(state, field, kind)     once per data item, GET
  PLIG$IO_END(state)
```

`control` is the statement's bits: PUT (else GET), LIST, EDIT, STRING,
SKIP, LINE, PAGE, and above them the OPTIONS (NO_ECHO, NO_FILTER,
PURGE_TYPE_AHEAD, CANCEL_CONTROL_O). `file` is the file block's address,
or for STRING the string's descriptor; `skip` and `line` the options'
values, evaluated before the call. `PLIG$IO_BEGIN` finds the FCB
(opening the file if it must), checks the statement may use it (a PUT
an output stream file, NOTOUT, NOTSTREAM; SKIP's count in range,
INVSKIP), and does PAGE, LINE, and SKIP, in that order, wherever they
were written (17.1.2.1).

`state` is 96 bytes of the calling routine's frame (`StateSize`; the
slot is "a GET or PUT statement's state"), where the library keeps the
statement's place: the FCB, the control bits, STRING's string and
position, EDIT's format list, its arguments, its place in the list and
its groups' counters, and GET's PROMPT. It lives in the caller's frame,
not the FCB, because a statement can begin while another on the same
file is under way: a PUT in an ENDPAGE ON-unit writes the file whose PUT
signaled it, and each needs its own place. The FCB notes which
statement is running (`F_BUSY`, `FCB_BUSYSTATE`). A new statement on a
busy file is RECURSIO only if the busy one's state is in a frame still
active above the new one's caller (a function an item calls writing to
the file); if it is in the caller's own frame or a frame gone, a GOTO
left that statement, and the new one takes the file over.

### 12.4 LIST, out and in

**PUT LIST** passes each item by descriptor, as section 7.10 describes,
and `PLIG$IO_PUT` converts it to characters as PL/I converts a value to
CHARACTER. In a print file an item goes at the next tab stop (columns 1,
9, 17, ...), at least a blank past the item before; in any other file,
after one blank, a CHARACTER item in apostrophes with each apostrophe
doubled (so GET LIST can read it back). An item that doesn't fit in what
is left of the line starts the next. A repetitive item, `(A(I) DO I = 1
TO N)`, is a DO loop round the item's calls, which sema makes a
`DataDo` and lowering lowers as any DO, with the statement's state at
hand.

**GET LIST** splits the work the other way. PLIGRTL only finds the
next field (`plirtl_getlist.mar`: blanks and a comma separate fields; a
quoted string, which may cross lines, its apostrophes undoubled; `'1010'B`
and its B2, B3, B4 forms; a null field between two commas; ENDFILE at the
file's end) and gives back its address and length in a slot (`$T2`, "a
GET's field"), with R0 1, or 0 for a null field, which leaves the target
as it was. The compiled code then assigns the field to the target as a
CHARACTER value of run-time length (`getTargets`, through `storeHeld`),
so every target type, arrays and structures included, converts exactly
as an assignment from a string would, with the same CONVERSION and
ERROR. The one thing the library must know of the target is `kind`:
whether it is arithmetic, since a bit-string field read into a number
is its value (`'101'B` gives 5), into anything else its bits as 0s and
1s.

From `files.ir`, `GET FILE(IN) SKIP(2) LIST(T, ...)`, T a
`CHARACTER(20) VARYING`:

```text
  call PLIG$IO_BEGIN(addr($T1), 274.L, addr(IN), 2.L, 0.L, addr($K6), 0.L, 0.L)
  call $T3 = PLIG$IO_GET(addr($T1), addr($T2), 0.L)
  branch ne($T3.L, 0.L) B8 B9
B8:  ; a GET's field assigned
  assign $T4 = $T2+4.L
  when gt($T4.L, 20.L) {assign $T4 = 20.L}
  move T+2($T4.L<=20) = @$T2($T4.L<=32767)
  assign T = cvt.W($T4.L)
  jump B9
```

A conversion error in that assignment is reported with the file
(16.5.3's form): `PLIG$ERROR` asks `PLIG$$FIELD_FILE` for the FCB of the
field `PLIG$IO_GET` gave last, and adds CONVFILE and FILENAME to the
message.

### 12.5 EDIT: format lists as tables

A format list is analyzed by sema (`sema/format.go`: a `FormatItem` per
item, its arguments FIXED BINARY(31), a P item's picture, an iteration
factor, a group's items; checked for the statement using it, since LINE,
PAGE, and TAB can't be used in a GET, nor any control item but X with
STRING). An R item is replaced by its FORMAT statement's items as a
group, the FORMAT statement analyzed once and each use checked again;
an R that leads back to its own FORMAT statement is FORMATCYCLE.

Lowering compiles the list into a table in `$PDATA` (`FormatDatum`), 16
bytes an entry: the kind, flags, a B item's bits per digit, two
arguments, and a P item's picture block (section 8) or, for a group's
start, the number of entries to its end. An argument that is a constant
is in the table; one that is computed (`X(N)`, `A(N+1)`, a factor `(N)`)
is evaluated once, in order, before the statement's first item, into a
vector in the frame, and the table holds its index. In the IR dump,
`$n` is such an index and `<2>` a factor:

```text
  datum $K10   format (<2> F<5,1> ) X<$0> (<$1> A<$2> ) (<1> B4<8> E<10,2> P<$K9> TAB<2> LINE<3> PAGE ) end
```

`plirtl_edit.mar`'s NEXT_ITEM walks the table for each data item: it
runs the control items it meets (X, COLUMN, SKIP, LINE, PAGE, TAB),
enters and repeats groups (a factor of 0 or less passes a group over),
and at the end starts the list again, so `PUT EDIT(A, B, C) (F(5))`
uses F(5) three times. A list with no data item at all is ERROR,
INVFORMAT. The data items' output: A and B cut a string on the right; F
rounds half away from zero and E writes d+1 digits; P goes through
`PLIG$PIC_EDIT`; a number too wide for its field is cut on the left
(17.3.1). Input reads the field's width of characters (a short line's
field padded with blanks) and hands them over as GET LIST's fields are,
F and E with blanks dropped and the point placed d digits from the end
when the field has none.

### 12.6 Print files: lines, pages, and ENDPAGE

A print file counts its lines and pages (`plirtl_print.mar`; LINENO,
PAGENO, and the PAGENO pseudovariable are `PLIG$LINENO`, `PLIG$PAGENO`,
and `PLIG$SET_PAGENO`). Every move down the page goes through
`PLIG$$NEW_LINE`, so ENDPAGE has one source: the first move past the
page's last line (SKIP, LINE, a full line, an EDIT item) goes to the
line after it and signals ENDPAGE for the file; the rest of that move
is dropped (IBM's rule, which the VAX-11 manual's text, contradicting
itself, doesn't settle), so the interrupted statement goes on wherever
the ON-unit left the file. No ENDPAGE comes again until a new page. With
no ON-unit, the main procedure's handler (section 11.5) begins a new
page (`PLIG$$DEFAULT_PAGE`); a SIGNAL statement's ENDPAGE has no
default action.

### 12.7 PUT STRING and GET STRING

STRING passes the string's descriptor in the file's place (class VS for
a VARYING target). `PLIG$IO_BEGIN` gives the string an FCB of its own
for the statement (LIB$GET_VM, the FCB's fields without RMS's blocks),
its buffer the string itself and its line size the string's length, so
every LIST and EDIT routine works on it unchanged. A new line on it,
writing past its end or reading past it, is ERROR, ENDSTRING
(`STRING_ERROR`). `PLIG$IO_END` sets a VARYING target's length, or pads
a fixed one with blanks, and frees the FCB.

### 12.8 The terminal

Two rules make SYSPRINT and SYSIN on a terminal behave as a person at
it expects (`PLIG$$FLUSH_LINE`, `PLIG$$MARK_REPLIED`). At each PUT's end,
a print file's line on a terminal (FTN carriage control, so SYSPRINT or
any file declared PRINT; a plain STREAM file waits for its line's end)
is shown as far as it goes, though not yet ended, with '$' carriage
control the first time (no carriage return after it) and NUL control
for later parts; so `PUT SKIP LIST('Name?'); GET LIST(NAME);` shows the
question before the GET reads, and a PUT's line comes before an error's
messages, not after them. A line read at the terminal, by a GET or a
record READ, ends such a line on the screen, so its rest goes on a new
line ('$'), and its end needs no record; so does a message the main
procedure's default handling lets out (UNDERFLOW's warning, or a
condition it resignals for VMS to report). A line shown whole that
nothing ended (a SKIP after a prompt, with no reply) is ended by an
empty '+' record,
the carriage return its '$' left off (`PLIG$$WRITE_LINE`; unconfirmed).
GET's PROMPT option is the RAB's prompt (`RAB$L_PBF`), and the
other OPTIONS set the RAB's terminal bits, which govax's terminal
doesn't honor yet.

### 12.9 How it is tested

- **sema and IR goldens:** `files.pli` in `internal/pli/sema/testdata`
  and `internal/pli/ir/testdata`: file blocks, OPEN and CLOSE, every
  statement form, repetitive items, format tables, and the messages.
- **The corpus** (`testdata/pli`, run by `TestPLIPrograms`): `files`,
  `undeff`, `putlist`, `getlist`, `getmarks`, `asking`, `putedit`,
  `getedit`, `pages`, `strio`, `cnvget`, `putl`, and `payroll`. A
  program's `name.dat` is its input file, `name.in` is typed at its
  terminal, and `name.type` lists files it writes, which the runner
  TYPEs into the output, so a print file's PRN control is checked as
  the terminal shows it. The manual's examples with output (PUTE, GETS,
  GSTR, PUTL) are all here, their expected output the manual's.
- **RMS:** `internal/rms`'s tests of VFC records with `RAB$L_RHB`, and
  TYPE's rendering of PRN records.

### 12.10 What the phase leaves for later

Record I/O, ENVIRONMENT's other options, and the KEY condition are
Phase 129's *(done: section 13)*. NO_ECHO, NO_FILTER, PURGE_TYPE_AHEAD, and CANCEL_CONTROL_O
reach RMS but govax's terminal ignores them. An ERROR ON-unit's normal
return from a GET's conversion error ends the image, as every ERROR the
library raises does, where 16.5.3 suggests going on with the next item.
A GOTO out of an ON-unit during a STRING statement leaves its FCB
allocated *(resolved in Phase 135: the next STRING statement gives it
back, 19.12)*. LIST's layout where the manual shows none, ENDPAGE's moves,
and the terminal's flush are govax's choices, unconfirmed.

## 13. Record I/O and ENVIRONMENT

Phase 129 (`planning/PHASE-129 - PLI record IO and files.md`) gave PL/I
its record files: READ, WRITE, REWRITE, and DELETE on RMS's sequential,
relative, and indexed files, keys, the KEY condition, ENVIRONMENT's
options, sharing, and the file-handling built-in subroutines. As with
stream I/O, the compiler's part is small, a call per statement, and
PLIGRTL does the work, in three new modules: `plirtl_record.mar`
(the statements and keys), `plirtl_env.mar` (ENVIRONMENT), and
`plirtl_filebif.mar` (the built-in subroutines); `plirtl_file.mar`'s
opening grew to make and open record files.

### 13.1 A statement is one call

A stream statement is several calls, because its items are converted
one at a time (section 12.3). A record statement moves one record, with
no conversion of its data, so it is one call, the same shape for all
four (`ir/lowerrecord.go`):

```text
  PLIG$READ(file, control, data, key, keyto, options)
  PLIG$WRITE(file, control, data, keyfrom, 0, options)
  PLIG$REWRITE(file, control, data, key, 0, options)
  PLIG$DELETE(file, control, 0, key, 0, options)
```

`control` says which arguments are there and what the OPTIONS are:
bit 0 INTO or FROM, bit 1 SET, bit 2 KEY or KEYFROM, bit 3 KEYTO; the
Boolean options from bit 4 (MATCH_GREATER, MATCH_GREATER_EQUAL,
FAST_DELETE); and from bit 16 the options with values, whose values are
in an **options block** of 16 bytes in the frame (INDEX_NUMBER's value,
FIXED_CONTROL's descriptor's address, the two record ID arrays'
addresses), `options` its address. The data is INTO's or FROM's variable
by descriptor: a scalar CHARACTER VARYING one's class VS, whose length
word the library reads or sets; any other variable's storage as a fixed
string of its bytes, class S, so a structure is copied whole. SET passes
the pointer variable's address, where the library stores its buffer's.

KEY's value and KEYTO's variable go by descriptor, of whatever type the
program wrote, because what they convert to or from is the key's type,
which only the open file knows: a relative file's record number, or the
type an indexed file's XABKEY gives. From `records.ir`, `DELETE FILE(F)
KEY(N) OPTIONS(INDEX_NUMBER(N + 1), FAST_DELETE)`:

```text
  move $D2(12) = $K4(12)
  assign $D2+4 = addr(N)
  assign $T1 = add(N.L, 1.L)
  call PLIG$DELETE(addr(F), 65604.L, 0.L, addr($D2), 0.L, addr($T1))
```

65604 is ^X10044: KEY (4), FAST_DELETE (^X40), and INDEX_NUMBER in the
block (^X10000). sema (`sema/record.go`) checks beforehand what it can
see: each statement's options and their combinations, INTO's variable
writable and in storage of its own, the OPTIONS a statement takes
(18.1.5's lists), and what a file constant's declared attributes rule
out.

### 13.2 Positions are RMS's

18.1 gives an open record file a next record and a current record, and
rules for how each statement moves them. They are exactly RMS's record
stream context after `$GET`, `$PUT`, `$FIND`, `$UPDATE`, and `$DELETE`,
so the library keeps no position of its own: only two FCB flags, whether
there is a current record (for REWRITE and DELETE without KEY,
NOCURREC) and whether a SET buffer is out (for REWRITE without FROM,
NOFROM). A keyed statement sets the RAB's RAC to KEY and points KBF at
the converted key in the FCB's key buffer: a READ is a `$GET`, a WRITE a
`$PUT`, a REWRITE or DELETE a `$FIND` then `$UPDATE` or `$DELETE`. The
MATCH options are ROP's KGT and KGE for that statement. After a WRITE,
REWRITE, or DELETE the library `$FREE`s the stream, so a record's lock
lasts the statement, as the User's Guide's 13.2.3 says, not until RMS's
next operation.

A record is read into the FCB's record buffer, then copied to INTO's
variable or handed out by SET. A size that doesn't match is ERROR
(`PLI$_RECORD`), signaled so that an ON-unit's normal return goes on
after the statement: the one run-time ERROR that is continuable, since
15's ERROR names "a READ statement whose target is too small" as a case
where the program goes on.

### 13.3 Keys

`plirtl_record.mar` converts keys itself, without the compiler's help,
since it alone knows the key's type:

- **A record number** (`KEY_LONG`): a binary, packed, or floating value
  (a fraction dropped), a bit string, or a character string read as a
  number; anything else, or zero or less, is KEY with ONCODE `RMS$_KEY`.
  KEYTO gives RAB$L_BKT, which RMS sets to a relative file's record
  number; a fixed-length sequential file's number is its RFA's byte
  offset over the word-padded record size.
- **An indexed file's key** (`KEY_INDEXED`): at the open,
  `PLIG$$INDEX_OPEN` counts the keys (a XABSUM by `$DISPLAY`), checks
  each is a type of Table 18-2 (INVDATYP otherwise), and loads the
  current index's XABKEY into the FCB (`LOAD_KEY`). A string key is the
  value assigned to CHARACTER of the key's size; an integer key the value
  converted and range-checked; a packed key FIXED DECIMAL(2n−1). A
  segmented key's segments are filled from the string in order; KEYTO
  gathers them back (`KEY_SEGMENTS`) and converts them to the variable's
  type.
- **WRITE's KEYFROM on an indexed file** (`PUT_INDEXED`): PL/I puts the
  key in the record (18.1.2), so the library copies FROM's variable to
  its buffer, lays the key over the primary key's segments there, and
  writes the copy; the program's variable is left as it was.

The statuses that mean the key is wrong (RNF, REX, DUP, MRN, KEY, KSZ,
CHG, RFA, and EOF on a keyed read) are the KEY condition, signaled as
the other file conditions are (section 11), with the key as text for
ONKEY and RMS's status, which ONCODE returns.

### 13.4 ENVIRONMENT as data

ENVIRONMENT has 53 options, and most of them only set a field or a bit
in one of RMS's blocks. So they are data at both ends. sema numbers them
in one table (`sema/environment.go`'s `envOptions`, in the order of the
survey's A.7), with each one's kind (a Boolean, an integer, a
protection, a date or file ID variable, a variable to store into) and
when it applies, and checks every list against it. `plirtl_env.mar`'s
`OPTIONS` table has a row per option in the same order: its kind, the
block it sets (FAB, RAB, XABPRO, XABDAT, NAM, or none), the field's
offset and size or its bit, and flags (a close option, one with code of
its own, on by default, record files only). The User's Guide's Appendix
C, which maps options to RMS fields, is that table.

A list is longwords, an option's number then its value, ended by 0. An
OPEN's or a CLOSE's list is built in the frame when the statement runs,
since its values may be any expression, and passed as PLIG$OPEN's
eighth argument or PLIG$CLOSE's second (optional, so a program compiled
before still runs). A declaration's list can't run anything, because
any module's statement may open the file, so it is data in the file's
block, after the name and DEFAULT_FILE_NAME, and its values are
constants or static variables' addresses (`ir/lowercondition.go`'s
`fileCell`). From `environ.ir`, with notes added on the right:

```text
static LOG  external LOG  92 bytes  the file LOG's block: ...
  +4  10.L                  RECORD, OUTPUT
  +8  6.L                   DEFAULT_FILE_NAME given, and a list (E_LIST)
  +12  3.B
  +13  'LOG'
  +44  4.B
  +45  '.LOG'
  +52  29.L                 MAXIMUM_RECORD_SIZE
  +56  80.L
  +60  22.L                 FIXED_LENGTH_RECORDS
  +64  1.L
  +68  307.L                WORLD_PROTECTION (51), inline (^X100)
  +72  2.L
  +76  'RE'
  +80  18.L                 FILE_ID_TO
  +84  addr(FID)+0
  +88  0.L
```

The address of a static is a new kind of piece in a static's initial
value (`AddrPiece`), which the code generator writes as `.ADDRESS`.

At an opening, PLIRTL_FILE's OPEN_FILE calls four steps:
`PLIG$$ENV_MERGE` merges the declaration's list and the OPEN's into the
FCB (a bit per option given, a longword per value; an option given both
ways differently is CONENVOPT) and checks the ranges (`RANGES`) and the
conflicts (`CONFLICTS`, pairs of options); `PLIG$$ENV_PREPARE`, before
`$OPEN` or `$CREATE`, walks `OPTIONS` setting fields and bits, then does
the options with code of their own (sharing's defaults, the record
format's rules, APPEND, the protections and owner in a XABPRO, the dates
in a XABDAT, FILE_ID through the NAM); `PLIG$$ENV_AFTER`, once the file
is open, checks INDEXED, makes INDEX_NUMBER's index current, and stores
the `_TO` variables; and at CLOSE, `PLIG$$ENV_CLOSE` merges CLOSE's list
and sets FOP's SCF, DLT, SPL, and TEF. A failure at any step is a
`PLI$_` cause or RMS's status, signaled as UNDEFINEDFILE. The other
modules ask for an option's value with `PLIG$$ENV_VALUE` (SCALARVARYING,
RECORD_ID_ACCESS). Because the FCB keeps every option's merged value,
DISPLAY can report them.

Three of the options needed govax's RMS to do more (Decision 22): a
program's `$CLOSE` with FOP TEF truncates the file, and with SCF
submits it to SYS$BATCH (`Context.SubmitBatch`); and a relative file's
keyed `$GET` and `$FIND` honor KGE and KGT.

### 13.5 Record IDs, fixed control, and blocks

RECORD_ID reads by RFA (RAC RFA, the array's two elements RFA0 and
RFA4); RECORD_ID_TO stores the RFA RMS leaves in the RAB. FIXED_CONTROL
is RAB$L_RHB, set by every statement: the program's variable, or with
none a WRITE's zeros and a READ's control put aside in an FCB area,
since govax's RMS hands a VFC record's control over as the record's
first bytes when RHB is 0 (DCL's TYPE relies on that). BLOCK_IO opens
the file with FAC BIO, and READ, WRITE, and REWRITE become `$READ` and
`$WRITE` of blocks, with no record size checked.

### 13.6 The built-in subroutines and PLI_FILE_DISPLAY

CALL DISPLAY, EXTEND, FLUSH, NEXT_VOLUME, REWIND, and SPACEBLOCK are
sema's `FileBuiltin`, lowered to a call of `PLIG$` and the name with the
file's block and the argument (`ir/lowerrecord.go`'s `fileBuiltin`).
DISPLAY's structure goes by descriptor as a fixed string of its bytes,
and `plirtl_filebif.mar` fills a buffer from the FCB, the FAB, RAB, and
NAM after a `$DISPLAY`, a XABPRO, and a XABDAT, by a table
(`DISPLAY_TABLE`: each member's offset and where it comes from) and code
for the members that need it (protections as letters, the organization
as SEQ, REL, or IDX, the device's bits), then copies as much as the
structure holds.

The structure's declaration is govax's PL/I module PLI_FILE_DISPLAY,
which `%INCLUDE PLI_FILE_DISPLAY;` finds last, after `/LIBRARY`,
PLI$LIBRARY, and PLISYSDEF.TLB: `internal/pli/sysdef` embeds govax's
own modules (`modules/*.pli`), and dclcmd's `pliModuleSearch` reads
them. The manuals name the members but not their order, so the layout
is govax's, and `plirtl_filebif.mar`'s `D_` offsets must match it;
sema's `TestDisplayOffsets` lays the module out as the compiler does and
holds every offset to the MACRO source's.

SPACEBLOCK needed RMS's `$SPACE`, which govax lacked: `internal/rms`'s
`SysSpace` moves a block stream's next block forward or back, its STV
the blocks moved.

### 13.7 How it is tested

- **sema and IR goldens:** sema's `record.pli` and `environ.pli`, the
  IR's `records.pli` (every statement and option), `environ.pli` (the
  lists), and `filecells.pli` (an INTERNAL and an EXTERNAL file of one
  name, each with a block of its own).
- **The corpus** (`testdata/pli`): `records`, `recerr`, `relfile`,
  `keyerr`, `indexed`, `envopt`, `recid`, `share`, `bifs`, and the
  manual's examples, `manseq`, `manrel`, `manpart`, and `manidx`, and
  `partfile` (PLI-MANUAL.md's chapter 11 example). A program's `name.fdl` makes
  an indexed file by CREATE/FDL before it runs.
- **Other languages:** `TestPLIFortranShare` (`internal/console`)
  passes indexed and relative files between FORTRAN and PL/I programs.
- **RMS:** `TestFOPSubmitBatch`, `TestFOPTruncate`, and `TestSpace`.

### 13.8 What the phase leaves for later

The tape options are accepted and ignored, and MULTIBLOCK_COUNT,
MULTIBUFFER_COUNT, READ_AHEAD, WRITE_BEHIND, and the check options are
set in RMS's blocks that govax's RMS doesn't use; SPOOL has no print
queue. A computed Boolean in an OPEN's ENVIRONMENT, and BIT and picture
KEYTO variables, are NOTIMPL. Several rules are govax's where the
User's Guide's lost pages would have said: OWNER_GROUP's range, a
declaration's variables, the record ID array's layout, and
PLI_FILE_DISPLAY's.

## 14. VMS: modules, services, and `*` extents

Phase 130 (`planning/PHASE-130 - PLI and VMS.md`) gave PL/I what the
User's Guide's Part III shows a program using VMS with: govax's
definition modules (constants, structures, and a declaration for each
system service and LIB$ routine), omitted arguments, parameters with `*`
extents passed by the calling standard's descriptors, and the handlers,
ASTs, and exit handlers that are PL/I procedures VMS calls.

### 14.1 The modules come from tables

`internal/pli/sysdef` makes every module the first time one is asked
for (`sync.OnceValue`): most compilations include none. None is
DIGITAL's text, which govax doesn't have and doesn't copy; each is made
from govax's own tables or written from what the manuals say a module
holds.

- **Constants.** `vmsdef.DefinitionFamilies` maps a module to the name
  prefixes it holds (`$SSDEF` `SS$`, `$IODEF` `IO$`, ...), a name going
  to its longest matching prefix, and `vmsdef.DefinitionConstants`
  gathers their values; FORTRAN's modules (`INCLUDE '($SSDEF)'`, as
  PARAMETERs) read the same table, so a family added reaches both. A
  PL/I module is `%REPLACE NAME BY value;` a line, the value signed
  decimal, so a mask with bit 31 set converts to FIXED BINARY(31)
  unchanged. A `%REPLACE`d name is a constant, which is why a STATIC
  INITIAL can use `JPI$_BUFIO` (the User's Guide's 19-9).
- **Structures**, written by hand in `modules/`: `$STSDEF` and
  `$CHFDEF`'s three based structures, after their families' constants
  less any name a structure uses for a member.
- **Entries**, from `services_generated.go` and `routines_generated.go`.

`Library` lays the modules out as a text library, which the system
volume carries as `SYS$LIBRARY:PLIGSYSDEF.TLB` and `mkpligsysdef`
writes to a host file.

### 14.2 A service's declaration, from VSI's text

`internal/pli/sysdef/gen`, run by hand, reads VSI's System Services
Reference Manual and RTL Library (LIB$) Manual as text: each service's
or routine's Format line (its arguments, in brackets if optional,
nested or not, `[p1]...[pn]` one repeated argument) and its argument
blocks (OpenVMS usage, type, access, mechanism), and for LIB$ the
Returns block. The texts are untidy in ways the reader has to bear: a
format may name several services (`SYS$FAO` and `SYS$FAOL`) or carry a
JSB entry point's name; an argument's own prose may have a table headed
"Description"; a block may lack a label or leave a value blank; a W
service's arguments are its base's. The services are cut to the
arguments of govax's `$name_S` macros, so that what VSI added after VMS
7.3 isn't declared. Only five things per argument are kept, nothing of
the prose.

`services.go`'s `descriptorFor` turns an argument into a descriptor by
the 1983 manual's Tables B-1 and B-2 (by value: `FIXED BINARY(31)
VALUE`, a mask `BIT(32) ALIGNED VALUE`, an AST parameter `ANY VALUE`, an
address `POINTER VALUE`; by descriptor `CHARACTER(*)`; a procedure
`ENTRY VALUE`; by reference by the type: word, byte, longword, quadword
time, address range, address, floating, anything else `ANY`), and
`serviceLines` writes the module: lowercase as the manuals print theirs,
a comment per descriptor, `options(variable)` only when an argument may
be omitted, and Table 19-3's `%include`s after. Trailing P1 to Pn
collapse into one `ANY VALUE` (none for `$QIO`, whose AST parameter's
already is). Overrides supply what VSI doesn't document (`$TRNLOG`,
`$CRELOG`, `$DELLOG`, `$CANWAK`, RMS's services) and what the manuals
print otherwise; tests hold the table to govax's macros and to the ten
modules the manuals print.

### 14.3 Omitted arguments

The parser reads an empty argument, before a comma or after one, as
`ast.Omitted`; sema allows it only in a call of an OPTIONS(VARIABLE)
entry (OMITTEDARG), and the IR puts `$0` in the argument list. A
service or LIB$ routine reads a zero address as an argument not given.

### 14.4 `*` extents: descriptors at entry

A parameter with a `*` extent takes its argument's extent from a
descriptor, which its procedure reads once, at entry, into its frame
(`ir/lowerstar.go`, `ir/lower.go`'s `parameters`):

- **`X(*)`, class A.** The slot holds DSC$A_POINTER, the first element,
  so the whole array by reference is FORTRAN's array; beside it the
  descriptor's address, A0 (element (0, ...)'s address), and a stride per
  dimension in elements, made from the multipliers by rows, or by
  columns when DSC$V_FL_COLUMN is set, as FORTRAN's `%DESCR` sets it.
  An element is `@A0(FP)[index]`; DIMENSION, LBOUND, and HBOUND read the
  descriptor where they're used. A caller's descriptor is a prototype in
  `$PDATA` (FL_COEFF and FL_BOUNDS, the multipliers and bounds) copied to
  the frame, its pointer and A0 set at the call.
- **`CHARACTER(*) VARYING`, class VS.** The type has its own flag,
  `MaxStar`, since `Star` means "no length word": the slot holds the
  string's address and DSC$W_MAXSTRLEN, and everything that needs a
  VARYING string's maximum (assignment, the VS descriptors made for
  DESCRIPTOR, READ INTO, KEYTO, PUT STRING) asks `maxLength`.
- **`BIT(*)`, class UBS.** The slot holds the address, the length in
  bits, and DSC$L_POS, which becomes the parameter's place's Bit, so a
  bit string inside a byte passes by reference.

Arrays of structures, of unaligned bits, or of strings of `*` length
with `*` bounds, structures with `*` extents, and whole-array use of a
`*` array other than as an argument stay NOTIMPL.

### 14.5 Procedures VMS calls

Nothing new was needed for AST routines, exit handlers, or LIB$ESTABLISH
handlers: an external procedure's ENTRY value's first longword is its
address, VMS's handler search crosses an AST's frame into the
interrupted program's, where PLIG$HANDLER finds its ON-units. What sema
adds is the ESTABLISH warning (`checkEstablish`): LIB$ESTABLISH or
LIB$REVERT in a block whose frame already has a handler at 0(FP), a
block with ON statements or the main procedure (PLIG$MAIN_HANDLER,
always there). The probe `testdata/pli130` asked VMS what happens around
an AST: an unwind out of one ends it, and the next AST is delivered at
once (Phase 135 made govax's `finishUnwind` do so).

### 14.6 How it is tested

- **sysdef:** every module compiles alone and all together through the
  real compiler; the service table against govax's macros, the printed
  modules, Table 19-3's includes, the manuals' calls; five LIB$ modules
  whole; a STATIC INITIAL from `$JPIDEF`.
- **sema and codegen goldens:** `foreign` (omitted arguments, POINTER
  VALUE), `bounds`, `establish`, `stararrays`, `starvarying`, `starbits`.
- **The corpus:** `omitted`, `orion`, `settimer`, `mailbox`, `argpass`,
  `libcalls`, `handlers`, `starvary`, `starbits`, and the module programs
  `starargs` (PL/I, FORTRAN, and MACRO passing descriptors each way) and
  `vmsinfo` (the end-to-end program, with a FORTRAN object library).
- **The probe:** `TestPLI130Probe`, held to VMS's run once there is one.

### 14.7 What the phase leaves for later

The probe's VAX run, and with it whether govax's handling of an unwind
out of an AST is VMS's. Whether FTNRTL should answer to VMS's `FOR$`
names (the User's Guide's `FOR$SECNDS`). STR$, OTS$, and MTH$ modules.
The services only the VMS 5.0 manual documents, whose scanned text is too
noisy to read. The `*` extents above that stay NOTIMPL, and the
operation temporaries a BIT(*) value takes (4 KB, its most).

## 15. The optimizer

Phase 131 (`planning/PHASE-131 - PLI optimizer.md`) gave PL/I
`/OPTIMIZE`, now the PLI command's default. Its Part A, a survey, measured
where five kernels (`testdata/opt131/kernels`) spend their instructions
and rewrote their MACRO by hand to see what the passes could gain. The
corpus itself spends most of its time in PLIGRTL, so it is the
correctness test, not the measure. Each pass is a file of
`internal/pli/opt` whose comment works a PL/I example through it.

### 15.1 Where it runs

The optimizer has two halves. `opt.Passes` work on the IR between
lowering and the code generator, each followed by `ir.Check`, a failure a
COMPILERBUG naming the pass. `opt.CodePasses` are `macgen`'s Peephole
and Branches, shared with FORTRAN; they work on a routine's instruction
list (`macgen.Code`), which the code generator hands them through
`codegen.Options.Improve`, each followed by `Code.Check`. Some forms are
lowering's and the code generator's own, written only under `/OPTIMIZE`
(`ir.Options.Optimize`, `codegen.Options.Optimize`), so that
`/NOOPTIMIZE`'s output and every golden file stay as they were.

### 15.2 The analyses

- **The graph** (`graph.go`) is `internal/flow`'s, which FORTRAN's
  optimizer now shares: dominators by Cooper, Harvey, and Kennedy, and
  natural loops. PL/I's ways in are the first block, each ENTRY
  statement's prologue, each exported block (a nonlocal GOTO's target),
  and LABEL-valued blocks nothing else reaches. A GOTO through a LABEL
  variable may go to any LABEL-valued block.
- **Places** (`places.go`) are a frame slot or a STATIC variable and a
  range of its bytes, constant data, or *Anywhere*, through an address. A
  DEFINED variable or a UNION member is its base's slot at its offset, so
  overlap is a matter of bytes. An Anywhere place reaches only what an
  address can: taken slots, STATIC and EXTERNAL data, other addresses.
  Types never separate places, since VAX PL/I lets a based variable of any
  type lie over any storage.
- **Effects and the Summary** (`effects.go`) say what a statement reads,
  writes, and calls, and whether it can raise a condition. The Summary is
  for the whole compilation:
  - the outer slots each routine reaches, through what it calls and the
    ON-units it establishes;
  - which slots ON-units can see;
  - which slots' addresses are taken;
  - which addresses go only to PLIGRTL, which touches them only
    during its calls;
  - which routines need their static link.

### 15.3 The passes

In the order they run:

1. **rotate** (`rotate.go`). A loop's test moves to its bottom, with a
   copy of it on the way in (`ir.CloneCond`). The test is then joined to
   the step's block, so the branch pass can make `AOBLEQ` and the code
   generator `ACBL`.
2. **forward** (`forward.go`, `deadcode.go`). This pass:
   - carries constants and copies forward in a block;
   - carries a slot stored once with a constant across blocks;
   - settles constant branches and drops unreachable blocks;
   - gives a temporary read once its value;
   - removes dead stores into temporaries.
   The static link, an ON-unit's argument list, and the ON-unit table are
   never temporaries: the condition handler reads them from the frame.
3. **linkage** (`linkage.go`). A parameter whose slot holds only a copy
   becomes `ir.Slot.Arg`, read as `@4(AP)`. The static link is saved and
   passed only where needed. A longword function's value is returned in
   R0.
4. **common subexpressions** and **loop invariants** (`cse.go`,
   `invariant.go`). Both work on longword computations of the routine's
   own slots. Invariants go into a preheader. A computation that can
   raise moves only from a block run on every trip of a loop with no
   calls or ON-visible stores. Forward runs between rounds, to clear the
   copies hoisting leaves.
5. **strength reduction** (`strength.go`). A packed or character
   element's index, an induction variable times the element's size,
   becomes a byte offset stepped with the loop.
6. **registers** (`registers.go`). The routine's own longword slots used
   most in loops become register cells (`ir.Slot.Register`, R6 to R11)
   for the routine's whole run; the code generator keeps R0 to R5. A slot
   whose address goes only to PLIGRTL keeps its frame slot as a
   home, written before PLIG$ calls and read back after any that may
   write it.

The code generator's own `/OPTIMIZE` forms (`optforms.go`):

- `BBS`/`BBC` for a bit test, and `BISB2`/`BICB2` for a constant bit;
- `CMPB` and an indexed `MOVB` for one character;
- `4(Rn)` for a based member;
- comparisons of constants settled;
- `ACBL` for a BY loop of a variable step.

Lowering's: a whole bit array filled by `MOVC5` (`fillBits`), and
`S = S || x` appended in place (`appendInPlace`).

### 15.4 How it is tested

- **Both ways.** Every corpus program, module program, and kernel runs
  both ways, and each must print its `.out` and the same thing both ways.
  `go test -v` logs the gain per program. `optforms`, `optloops`, and
  `optby` are there to catch the passes' mistakes at their edges.
- **Unit tests.** Each pass has its own, in `internal/pli/opt`.
  `TestBoundsHold` holds `macgen`'s byte bounds to what MACRO assembles of
  every program, both ways. `TestAnalysesOnCorpus` runs the analyses on
  every program.
- **The corpus found most of the bugs.** It caught a runaway program, a
  dead store that wasn't, a word given a longword temporary, and an
  ON-unit's variable kept in a register. Each was fixed with a test.

### 15.5 What it gains

| Kernel | Without | With | Change | The survey's hand version |
|---|---:|---:|---:|---:|
| `matmul` | 931,817 | 400,088 | −57.1% | −68.8% |
| `sieve` | 2,657,575 | 678,323 | −74.5% | −76.5% |
| `interest` | 82,669 | 37,767 | −54.3% | −51.4% |
| `textk` | 485,581 | 328,382 | −32.4% | −38.3% |
| `nested` | 406,204 | 237,839 | −41.4% | −57.1% |
| `recurse` (corpus) | 418,761 | 267,767 | −36.1% | −31.3% (FIB alone) |

`matmul` and `nested` stop short of the hand versions. `matmul` would
need B's column walked by a stepped address (`(R3)` plus 160 a trip),
which strength reduction leaves to the indexed mode. `nested` would need
two things the allocator doesn't do. FILL reloads its static link from
the frame for each reference to its parent's J and TABLE (the link isn't
a register candidate, since nested routines walk it from the frame), and
a caller takes a function's value through a temporary (`MOVQ R0,$T1`)
before using it. PLIGRTL's OPEN, CLOSE, and number editing were
tuned by hand in the same phase. That made the corpus 4% faster without
`/OPTIMIZE` and with it.

## 16. Listings and the debugger

Phase 132 (`planning/PHASE-132 - PLI compiler usability.md`) gave the PLI
command the rest of the 1983 manual's qualifiers and the debugger PL/I's
names. Its Part A, a survey, read the manual's 3.2 and the User's Guide's
Appendix A figures (what survives of the scan) and found that the MACRO
file wrote each line where its parent routine reached it, not in the
routine holding its code: the first subtask moved each line into its
routine, with repeat marks, since everything after counts lines by them.

### 16.1 The listing

`internal/pli/listing` lays out a listing from plain data: the
preprocessor's record of every line read (`prep.Output`'s `Lines`,
`Marks`, `Controls`, and `Tokens`), the messages, each line's nesting
level (`Levels`, a walk of the parser's tree), the storage maps and cross
references, the statistics, and what the in-process assembly found. It
knows nothing of how they were made. The driver gathers them
(`listinginput.go`, `mapinput.go`) into `Result`, and the command calls
`Result.MakeListing` once it has assembled the MACRO, so that the psect
synopsis and `/MACHINE_CODE` have the assembler's sizes, offsets, and
bytes (`asm.Assembler.Psects` and `LineCode`, the second from the records
the assembler keeps for its own listings).

- **Pages.** A two-line heading (the procedure and `%TITLE`, the time,
  the compiler, the page; the IDENT and `%SBTTL`, the file's date and
  name, and its source page, counted by form feeds), then each line with
  its number in the compilation, its level, one notation letter, and its
  text, each message's first line under it with a caret. A message knows
  its line's number in the compilation (`diag.Position.Listing`), so it
  lands under the right copy of a file included twice.
- **The listing controls** are switches the preprocessor recorded with
  the line each ends on; each takes effect on the next line and only
  narrows what `/SHOW` asks for.
- **`T` and `E` lines** come from each token's `lex.Origin` chain: the
  origins at each depth, outermost first, each step's text being the
  tokens it made itself and, for a run made by a replacement inside it,
  that name (`replacements.go`).
- **The storage map** is sema's, not the code generator's: the listing
  shows a name's class, size, line, and attributes, the MACRO file its
  place, and sema has all the listing needs. **The cross reference** is
  sema's too: `resolve` notes each reference on its symbol
  (`Symbol.Mentions`), an assignment's target marked while `target`
  resolves its first name.
- **`/MACHINE_CODE`** groups the MACRO file's code lines by the PL/I line
  whose comment (or repeat mark) comes last before them, so a begin
  block's code lands under the block's own lines.

### 16.2 `/CHECK`

A checked subscript is lowered once into a temporary, compared with its
bounds (`When` an `Or` of two `Cmp`s), and used; a failure calls
`PLIG$ERROR` with a code whose cause is ONCODE, `PLI$_SUBRANGEn` for the
n-th subscript, `PLI$_SUBSTR2` or `SUBSTR3` for SUBSTR (`ir/lowercheck.go`).
An array with `*` bounds is checked against its descriptor's bounds.
SUBSTR's arguments are lowered once by `substrArgs`, shared by character
and bit strings. Without `/CHECK` the IR is as before.

### 16.3 The debugger's table

`/DEBUG` with SYMBOLS has the code generator write, after each routine's
storage map, comment lines the debugger reads from the MACRO file
(`codegen/debugtable.go`; the format is `internal/dbgtable`'s
`plitable.go`): an R line for the block (its PL/I name, the routine around
it, its static link's slot), a V line per variable (a type word, its
element size, where it is, its bounds and row-major strides), and M lines
for a structure's members (their bit offsets). The leaf `internal/dbgtable`
holds the grammar FORTRAN's table shares (places, bounds, the prefix) and
both commands' `/DEBUG` keywords; FORTRAN's package names them by alias,
its output unchanged. `/OPTIMIZE`'s linkage pass keeps the parameters it
moves to the argument list (`ir.Routine.Params`), so the table can still
place them, and a register cell is placed in its register.

### 16.4 The debugger

`internal/debugger/pli.go` resolves a name as PL/I does: in the block the
program is in (from SET SCOPE's call level), then each block around it,
an outer block's frame found through the static link the table locates.
Members are matched by any names along their path; subscripts may stand
anywhere; `P->X` and a BASED variable's declared pointer give an address;
a parameter of `*` length takes its length from the frame's copy of its
descriptor. Each type has its own way to show and to deposit. Every place
FORTRAN's variables enter a command (EXAMINE, DEPOSIT, EVALUATE, an
address in an expression, a condition's operand) tries PL/I's first.

Lines come from the machine: a module whose MACRO file has the
`TBT$ PLI` marker is renumbered by its PL/I lines as a FORTRAN one is by
FORTRAN's (`machine/traceline.go`), so the debugger's line commands count
PL/I lines with no change of their own. STEP goes on while the PL/I line
is the one it started on, and a break at a routine stops at its first code
not on its PROCEDURE or BEGIN line (`plilines.go`).

### 16.5 How it is tested

- **The listing**: `internal/pli/listing`'s tests compile small programs
  and hold the pages, columns, controls, `T` and `E` lines, map, cross
  reference, and machine code to what they should be.
- **`/CHECK`**: the variants corpus's `checks`, built `/CHECK` and
  `/CHECK=BOUNDS/NOOPTIMIZE`, raises every failure and names it by ONCODE.
- **The table**: `TestPLITable` reads back what each line writes;
  `TestDebugTable` compiles a program both ways and reads its table.
- **The debugger**: `TestPLIVariables` (both ways), `TestPLILinesAndSteps`,
  and `TestPLIBreakAtLine` build a program with `PLI/DEBUG` and `LINK/DEBUG`
  and drive a session.
- **The command**: `internal/dclcmd`'s `TestPLIListing`,
  `TestPLIMessagesQualifiers`, `TestPLIDebug`; the console's
  `TestDispatch_pli` and `TestPLITracebackLines`.

### 16.6 What the phase leaves for later

The debugger doesn't yet reach CONTROLLED or DEFINED variables, a string
whose extent is computed at block entry (an array's is reached since
Phase 133, 17.2), or an array parameter with `*` bounds; nor a register value in an outer call level's frame, nor
SET BREAK by a PL/I routine's name under SET LANGUAGE PLI. *(All
resolved in Phase 135, 19.11 and 19.12.)* The optimizer
keeps every `/CHECK` check. Real DST records of the PL/I source, and an
object writer that doesn't go through MACRO, are future work.

## 17. A whole program: PCALC

Phase 133 rewrites fcalc, the Fortran 90 calculator, in PL/I. Before the
port, three gaps the survey found that PCALC's design leans on are
closed, each its own subtask; this section grows with them.

### 17.1 Structures between compilations

PCALC is sixteen compilations passing complex numbers, structures of two
FLOAT BINARY(53) members, from one to another. A procedure in another
compilation is known only by its ENTRY declaration, so the declaration
must describe a structure parameter: a level-1 descriptor and one for
each member, with level numbers and no names (the 1983 manual's
13.1.8.1):

```pli
DECLARE V_ADD ENTRY(1, 2 FLOAT BINARY(53), 2 FLOAT BINARY(53), ...);
```

The parser already read a descriptor's level number. Sema turns each
declared entry's descriptors into its `Signature`'s parameters
(`declaredSig`, `sema/entries.go`), one symbol each, and that symbol is
what a call's arguments are matched against (`argument`, `sema/args.go`).
For a structure, `structureParameter` builds the symbol the way a
DECLARE statement builds a structure from its level numbers: a level-1
symbol whose `Member` lists its members, each a symbol named for its
place (`member 1`, ...), since a descriptor names nothing, and not
entered among the block's names, since no reference can reach them. It
then settles and lays the structure out with `settleStructure`, as it
would an internal procedure's structure parameter. From there nothing is
new: an internal procedure's structure parameter and a declared entry's
are the same kind of symbol, so `argument` holds the argument to the
parameter's shape (`shapeKey`: the members' types and dimensions, in
order, the names and level numbers aside) and passes it by reference,
and the code generator, which only ever sees an argument's address, has
nothing to learn. ENTRY variables and ENTRY parameters share the path,
their descriptors read the same way.

Which descriptors belong to which parameter is decided by level number
alone: a descriptor at level 1 takes every following one whose level is
greater (`structureDescriptors`). A level-1 descriptor with nothing after
it is a scalar, as a level-1 name with no members is; one that starts
above level 1 is `DESCLEVEL`. A structure with a `*` extent in it would
need a descriptor of its own to pass its extents, which is still
NOTIMPL here as for an internal procedure.

The other half of the gap was a diagnostic: a parameter declared `P
LIKE VALUE`, without the level number LIKE needs, reached the
attribute check that reports words the compiler lacks and was called
NOTIMPL. `settle` now reports `LIKELEVEL` for a parameter as for any
name; `1 P LIKE VALUE` was always accepted.

How it is tested: `sema/testdata/structparams.pli` (descriptors with
mixed scalars, arrays of structures, logically equivalent levels, each
error), and the modules corpus's `structargs`, three compilations
passing complex values, a nested record, a minor structure, and an
array of structures, through ENTRY constants, an ENTRY variable, and an
ENTRY parameter, in both optimizer modes and paging modes.

### 17.2 Arrays whose bounds are computed at block entry

PCALC's work arrays (the numeric methods' pieces, a plot's samples, a
matrix's LU factors) have sizes known only when the work starts. In
PL/I that is an AUTOMATIC array whose bounds are expressions, `DECLARE
LU(N, N) FLOAT BINARY(53)`, evaluated each time its block starts (the
1983 manual's 10.1.1). A frame's size is fixed when the program is
compiled, so such an array can't live in the frame; its storage comes
from the stack, as an AUTOMATIC `CHARACTER(N)` string's already did.

**Sema** gives the array an `Array` with `Dynamic` set
(`sema/arrays.go`): its bounds stay expressions, analyzed once the
block's declarations are read (`dynamicBounds`, each made FIXED
BINARY(31)), and the variable's frame slot is a longword, the address of
its first element. `BOUNDLOCAL`, the rule that a bound may not use a
variable of the array's own block, was already there. An array of
structures is the same, the major structure's dimensions computed and
its members' own dimensions constant: `arrayNode` leaves the computed
dimensions' strides for run time and keeps a member's own, and each
member's `Array` says how many of its dimensions, the first, are the
major's (`Computed`). `Array.ConstantDim(i)` is what the constant
subscript check and the bound built-ins ask, so `HBOUND(T.W, 2)` of a
member's own dimension is still folded, and `HBOUND(T, 1)` is a
`BuiltinCall` read when the program runs. A whole such array is
accepted only where the code that walks it can take a count found at
run time: a scalar assigned to it, a GET or PUT item, an argument (to
`X(*)` or ANY), and the bound built-ins; elsewhere it is NOTIMPL, as a
`*` array's whole use is.

**The entry code** (`ir/lowerdynamic.go`) does for the block's own array
what a caller does for a `*` parameter: the bounds are computed and
stored in a class A descriptor in the frame (14.4 has its layout), each
dimension's extent made (upper - lower + 1, not below 0), the strides by
rows counted in elements, the count and DSC$L_ARSIZE worked out, that
many bytes taken from the stack (`StackAlloc`), and DSC$A_POINTER and A0
set. The block's RET gives the stack back, so a begin block in a loop
leaves it as it found it. From there the array is a `*` parameter whose
descriptor is in its own frame: `starInfo` holds the descriptor itself
(`own`) in place of a descriptor's address, and `descField` gives a
field either way, so `starElem`'s element places, `starBound`'s
built-ins, and the `/CHECK` range tests serve both, and passing the
array to an `X(*)` parameter passes the address of its own descriptor.
A member of an array of structures has a place of its own
(`dynamicElem`): A0 plus the computed subscripts times their strides in
structures, times the structure's size, plus the member's offset and its
own constant dimensions' share. A whole array's loops (`eachElement`)
take their count as a value now, the count slot's for these arrays.

**The debugger** finds the array by its descriptor: the table's V line
gives the place `G:n`, the descriptor n bytes from FP (the kind FORTRAN's
Fortran 90 dynamic arrays use), and its computed bounds as `?:?`. The
PL/I side reads the descriptor's bounds and multipliers, makes the
strides by rows from the element's size, and walks the elements as any
array's (`pliDescribed`). Under `/OPTIMIZE` the first element's address
may live in a register, but the descriptor is always in the frame, so
the table never points at the register.

Not yet: an array of strings whose length is computed too, unaligned bit
strings, areas, INITIAL, whole-array assignment between arrays, whole
arrays of structures, a member with computed bounds of its own, and
CONTROLLED or DEFINED arrays with computed bounds (BASED ones are
17.3's). The last were broken silently before: the declaration
was marked wrong with no message, so every statement using the array
was dropped and the program compiled clean. They are NOTIMPL now.

How it is tested: `sema/testdata/dynarrays.pli` (layouts and every
refusal); the corpus's `dynarray` (a parameter's bounds held at entry,
whole-array GET, PUT, and assignment, a `*` parameter, two dimensions, an
array of structures read from a nested procedure, recursion, a begin
block in a loop, empty arrays), in both optimizer modes and both paging
modes; the `/CHECK` variants' `checks`, three subscripts out of a
computed array's bounds; and the debugger's `TestPLIDynamicArrays`.

### 17.3 REFER'd arrays and BASED arrays with computed bounds

A QUANTITY's elements, in PCALC, are a block of complex numbers that
says how many it holds, reached through any pointer:

```pli
DECLARE 1 BLOCK BASED,
          2 COUNT FIXED BINARY(31),
          2 CELL(N REFER(COUNT)),
            3 RE FLOAT BINARY(53),
            3 IM FLOAT BINARY(53);
```

A based variable has no storage of its own, so its bounds can't be kept
the way 17.2's are; they are worked out each time they're needed (the
1983 manual's 9.5.3 says so of a based variable's extents, and govax
already did it for a BASED `CHARACTER(N)`). A REFER'd bound is its
object's value, read through the same locator as the element, so the
storage carries its own bounds; a bound that is an expression is
evaluated again at each reference.

**Sema.** `Array` gains `Owner`, the name whose own dimensions are the
computed ones, and `AtReference`. 17.2's arrays have owners too (the
array, or its major structure); here the owner can also be a member, a
REFER'd array (`referArray`): `arrayNode` gives its dimensions no
strides and passes the owner down, so its members' arrays start with
the owner's dimensions, as an array of structures' members start with
the major's. `sizeNode` gives a REFER'd array no size in its structure,
as a REFER'd string has none; its element's size is its `Bits`.
`referLayout` treats it as a REFER'd member: its objects are found
(`referArrayObjects`; each REFER'd upper bound's, the rest constants),
the members after it carry it in `ReferAfter`, and the names inside it,
which are in its first element, carry only the REFER'd members before
it. ALLOCATE's REFER elements (`ReferInit`) name the dimension a value is
for. A level-1 BASED array, or BASED array of structures, with
expression bounds is a `Dynamic` array whose bounds are analyzed once,
as 17.2's are, and lowered anew at each reference; a nested block using
it is given the static link those expressions' names need
(`boundsReached`).

**The code** (`ir/lowerdynamic.go`'s second half). `basedShapeOf`
evaluates an owner's bounds at one reference, its REFER'd ones through
the reference's locator, and makes the extents and row-major strides,
each held in a temporary. An element (`basedElem`) is the name's place
in the first element, which `symMem` already gives (the locator's
address, the constant offset, and the sizes of the REFER'd members
before it), then each computed subscript less its lower bound, times its
stride, times the owner's element size, plus the name's own constant
dimensions' share. The bound built-ins read the shape (`basedBound`), as
does `/CHECK`. `referLength`, which the members after a REFER'd member
use to find themselves, gives a REFER'd array's count times its element
size. ALLOCATE adds a REFER'd array's bytes, from the values just
computed for its REFER'd bounds, then stores each value in its object;
a BASED array with expression bounds is allocated its count times its
element size.

**Found on the way.** (1) A member of a minor structure was completed
with the minor's storage class, which had already been taken out, so it
defaulted to AUTOMATIC: harmless until a member's storage class mattered,
as a REFER'd array's (BASED) does. `settleNode` passes the major's set
down. (2) `layoutStructure` broke a structure whose size `sizeNode`
couldn't work out without saying so, which made a REFER'd array of
scalars (whose element `storageBits` refused, its bounds being computed)
vanish with its every use. The element is now sized without its bounds,
and a structure whose size can't be found is NOTIMPL with a message if
nothing in it was reported already.

The debugger can't place these yet: a BASED array with computed bounds,
or a structure with a REFER'd array in it, is marked unplaced in the
table.

How it is tested: `sema/testdata/basedarrays.pli` (layouts, sizes, and
every refusal); `refer.pli`'s REFER'd array, once its NOTIMPL; the
corpus's `referarr` (a block of complex cells read through a pointer
alone, a matrix with two REFER'd bounds and a member after it,
whole-array PUT, GET, and assignment, a BASED array read with N changed,
in a nested procedure too, a BASED array of structures), in both
optimizer and paging modes; and the `/CHECK` variants' `checks`, a BASED
array's and a REFER'd array's subscripts out of range.

### 17.4 Arrays of structures with `*` bounds, and two fixes

PCMATRIX works its matrices as arrays of complex numbers, `1 W(N, N) LIKE
CNUM` in a begin block, and passes them whole to procedures whose
parameters are `1 Z(*, *) LIKE CNUM`. An array of structures with `*`
bounds was NOTIMPL; it is now taken as an array of scalars with `*`
bounds is (14's descriptors), the descriptor's element the whole
structure.

**Sema.** `settleStructure` refuses only a `*` inside a member (a member
of `*` extent or with `*` bounds would need a descriptor of its own),
and marks the major `starArray`. `arrayNode` then gives the major's
dimensions to its members as 17.2 does an AUTOMATIC array of structures'
computed ones: the major owns them, and each member's `Array` has the
major as `Owner` and the same count of `Computed` dimensions, marked
`Star` rather than `Dynamic`, so its bounds come from the argument.
`ConstantDim` asks the owner's count first: a member's own dimensions
stay constant. A call's argument must be an array of structures of the
parameter's shape (`shapeKey`), else TOPOLOGY.

**The code.** A member's element (`elemMem`) is `dynamicElem`'s: the
descriptor's address (A0), each subscript less its lower bound times the
descriptor's stride, which counts whole structures, then the member's
offset and its own dimensions' share. The bound built-ins and `/CHECK`
read the descriptor as for any `*` array.

**Found on the way.** (1) The result of an MTHRTL routine or an OTS$
power comes back in R0 (and R1); stored in a variable of an enclosing
block, reached through the block's link, the link was loaded into R0
first, over the result (`XNORM = SQRT(S)` in HESSENBERG's begin block
stored garbage). `storeResult` holds the result's registers while the
place is made. (2) The `RECURSIVE` option, which PLI-MANUAL.md said was read and
ignored, was NOTIMPL; it is now ignored, every procedure being able to
call itself.

How it is tested: `sema/testdata/stararrays.pli` and `structparams.pli`
(layouts, refusals); the corpus's `starstructs` (a constant-bound array
given, changed, and passed on, two dimensions with a lower bound of 0,
an AUTOMATIC array of computed bounds passed, an array of structures to
an external procedure through `1 (*),` descriptors), `uplevelmath` (results
stored from a begin block and an internal procedure, each format) and
`recurse` (RECURSIVE); and the matrix twins.

### 17.5 What the rest of the port found

Each later subtask's twin drivers found more, each fixed where it was
found, with a corpus program:

- **IF (A) = B THEN.** The parser's rule (section 4: a reference
  followed by `=` is an assignment) took `IF (FA > 0) = (FB > 0) THEN`
  for an assignment to an array named IF. A THEN right after an operand,
  at parenthesis level 0, can't be in an assignment's expression, so
  `thenAfterOperand` settles it; corpus `ifparen`.
- **BASED arrays declared outside every procedure** whose bounds are
  expressions (PCPLOT keeps a table's cells and a graph's points so) had
  their bounds analyzed in a procedure's `extents`, never in the file's
  block, and lowering an ALLOCATE of one indexed an empty list of bounds.
  `AnalyzeWith` runs `dynamicBounds` on the file's block before the
  procedures' statements; corpus `filebased`.
- **A `||` of two `CHARACTER(*) VARYING` values written by PUT.** Its
  length is cut at 32767 when the program runs, but the `Text` lowering
  made of it kept the sum of the operands' rooms, 65,535 or more, which a
  PUT item's descriptor took as its length word, and MACRO refused the
  `.WORD` (subtask 8 fixed the same sum for a dummy argument). `concat`
  now gives the room it reports, though not the room it allocates, the
  same cap; corpus `longnames`.

### 17.6 The tools on PCALC

PCALC is built in fcalc's six ways: /OPTIMIZE and /NOOPTIMIZE with
paging off and on, /CHECK=ALL, and /NOOPTIMIZE/DEBUG=ALL, each running
every script (`TestPcalcMilestone`); each file compiles
/LIST/CROSS_REFERENCE/SHOW=ALL/MACHINE_CODE=AFTER without a message
(`TestPcalcTools`); and `testdata/pcalc/pcalcd.com` runs it under the
debugger (`TestPcalcDebugger`), breaking at each level of a user's
function's recursion and walking the expression trees. That session found
three gaps in 16.4's debugger, all in how PCALC's files hold their data:

- **Names declared outside every procedure** weren't in the table: it
  has a part per routine, and they belong to the file's block. An
  external procedure's part now starts with them (`writeTable`: the
  program's statics whose block is the file's, and its BASED names), so
  a procedure's own names, written after, hide them as PL/I's scope does
  (the reader keeps a name's last line). PCEVAL's CALLS, and PCTREE.INC's
  NODE, are found from any procedure of the file. *(Since Phase 135 the
  file's names are a block of their own, so a procedure's member hides
  a file-level member of the same name too: 19.12.)*
- **A BASED template with no pointer** (NODE, FUNCTION_ENTRY) had no line
  at all, so `P->NODE.KIND` fell through to MACRO's expressions. It now
  has one with no place: `P->` gives the address, and alone it is
  NOSYMBOL.
- **A chain of pointers**, `FN->FUNCTION_ENTRY.BODY->NODE.KIND`: the
  reference is divided at its last arrow outside parentheses
  (`lastArrow`), so the left part, itself perhaps reached through a
  pointer, is resolved first and must be one.

How it is tested: `internal/debugger`'s `TestPLIOutsideAndChains` (a
list of BASED cells declared outside the procedures, examined from an
internal procedure through a chain), and the PCALC session.

### 17.7 Shipping PCALC

`internal/pcalc` is shipped as `internal/fcalc` is: the sources and
include files, `buildpcalc.com`, and the image, `pcalc.exe`, embedded;
`internal/pcalc/build` builds the image from them with the compiler, the
assembler, and the linker in memory (each include file read from the same
tree, each `%INCLUDE` module from `internal/pli/sysdef`, as
`SYS$LIBRARY:PLISYSDEF.TLB` has it), every time and name fixed, and
`TestCommittedImage` holds the committed image to what the sources build
(`go generate ./internal/pcalc`). `internal/sysvol` puts the image in
`SYS$SYSTEM` and the sources in `[SYSHLP.EXAMPLES.PCALC]`; SYLOGIN.COM
defines the `PCALC` symbol; `HELP PCALC` is a topic of its own.

That check found the compiler not reproducible: one build in five made a
different image. `opt/cse.go`'s `commonOnce` chooses which repeated
computation to give a temporary first, the largest, then the first used;
two as large as each other first used in one statement tied, and the tie
fell to the order a Go map's keys came out in, which changes from run to
run. The key text breaks the tie now (`TestCommonSubexpressionsSameEveryTime`
compiles such a statement twenty times). The optimizer's other maps only
gather sets, whose order doesn't matter.

## 18. Data-directed I/O: GET and PUT DATA

Phase 134 (`planning/PHASE-134 - PLI GET and PUT DATA.md`) took one
feature from IBM's PL/I into govax's VAX-11 PL/I, as an extension:
data-directed transmission, in which each value travels with its
variable's name (`A= 3 S.X='ab';`). It is a good study of a question
every compiler with a run-time library meets: who knows what? The
library reads characters and doesn't know the program's variables; the
compiled code knows the variables' types, places, and bounds, but not
what the input will say. Data-directed input needs both at once, since
the input names the variable. The answer is a table the compiler writes
and a protocol the two follow.

### 18.1 Sema: the items and the name table

The parser keeps `DATA` and `DATA(list)` as an `ast.Option` like LIST's,
its `Items` nil for `DATA` alone. Sema (`sema/datadirected.go`) checks
each item: a reference to a variable, never through `->` (the name the
stream carried would be the variable's, not how the program reached
it), subscripted only in a PUT (`DATASUBSCRIPT`), with a computational
type somewhere in it (`DATATYPE`), and IBM's restrictions on BASED and
DEFINED storage (`DATABASED`, `DATADEFINED`). Then it builds the
statement's **name table**, `Stream.Names`: one `DataName` per element
variable the statement may move, a scalar, an array, or a structure's
leaf, with its fully qualified name in capitals (`IN.PRICE.RETAIL`), how
many subscripts one element takes (an inherited dimension counted), and
the locator a BASED variable is reached through. A structure item brings
its computational leaves, in declaration order; each variable is in the
table once.

With no list, `defaultData` makes one: it walks out from the statement's
block, taking each name once (so an inner declaration hides an outer
one), and for each variable it finds, analyzes a made-up reference to it
exactly as if the list had named it, with `quietly`, which swaps the
analyzer's message list (and its record of what has been reported) for
scratch ones and throws the variable out if that reported an error.
Reusing the item check this way means the default list obeys every rule
a written list does, a READONLY variable failing GET's target check and
a constant failing both, without a second set of rules to keep in step.

NAME is a file condition like ENDFILE (`CondName`), so `ON NAME(F)`,
`REVERT`, and `SIGNAL` need nothing new; DATAFIELD is a built-in with
ONFILE's mechanism (`FnDatafield`).

### 18.2 PUT DATA: a name before each value

PUT DATA is PUT LIST with one more call before each scalar
(`ir/lowerdata.go`):

```text
PLIG$IO_PUT_NAME(state, name, n, s1, ..., sn)
PLIG$IO_PUT(state, descriptor)
```

`name` is a descriptor of the fully qualified name, a constant in
`$PDATA`; `s1` to `sn` are the element's subscripts' values. For a whole
array the IR makes one loop over the elements' numbers, in storage
order, and works each subscript out of the number by division by the
later dimensions' extents; for a structure it walks the members as PUT
LIST does, keeping each loop's counter so that a leaf of an array of
structures is written `R.V(2,1)`. A subscripted item's subscripts are
each computed once (`sema.Shared`), for the name and the address both,
so `PUT DATA(A(NEXT()))` calls NEXT once. A CONTROLLED variable is
written only if ALLOCATION says it has a generation.

PLIGRTL's side (`plirtl_data.mar`) keeps the name and subscripts in
the statement's state, the part EDIT's group counters use in an EDIT
statement. `PLIRTL_STREAM`'s PLACE then puts `name(s1,...)=` and the
value's characters into the line as one item, built on the stack, and
`PLIG$IO_END` writes the semicolon in a column PLACE kept free after the
last item. The control bit `CTL_DATA` also makes a character string
quoted on a print file, where PUT LIST wouldn't quote it.

### 18.3 GET DATA: a table and a dispatch

GET DATA keeps GET LIST's division of labor, in which the library finds
a field and the compiled code converts and stores it. Its new problem is
that the input chooses the variable. So the compiler writes the name
table into the program as a string, each entry its subscript count, a
digit, then its name, blanks between (`0I 1A 0S.C`), and the statement
becomes a loop:

```text
loop:   k = PLIG$IO_GET_NAME(state, table, subscripts)
        CASEL k: entry 1, entry 2, ...      ; 0, or any other: done
entry:  each subscript within its bounds, else
            PLIG$IO_DATA_NAME(state); go to loop
        PLIG$IO_GET(state, field, kind); the field converted and stored
        go to loop
done:   PLIG$IO_END(state)
```

`PLIG$IO_GET_NAME` reads past blanks, commas, and line ends to the next
assignment, scans its name (identifiers joined by periods, made
capitals), its subscripts into an eight-longword vector in the frame,
and its `=`, finds the name in the table, and returns the entry's number;
0 at the semicolon or the end of the input. A name it can't find, or one
with the wrong number of subscripts, it deals with itself (NAME, below)
and reads on. Only the compiled code knows the bounds, so it checks the
subscripts, against constants or against LBOUND and HBOUND read now. The
element's place is then an ordinary subscripted reference whose
subscripts are the vector's slots: the IR builds a `sema.Elem` whose
subscripts are `sema.Held` values (`HeldSubscript`+n) that `placeOf`
finds in those slots, so the whole of `elemMem`'s addressing, dynamic
and `*` arrays included, serves unchanged. The field is read and stored
by `getScalar`, the same code GET LIST uses. A table with no entries
(a default list with nothing in it) gets no CASEL, only the loop.

The value's field is GET LIST's (`plirtl_getlist.mar`'s LIST_FIELD), told
three things by `CTL_DATA`: a semicolon ends an unquoted field, a
semicolon where a field would start is a null one, and an empty line is
white space, not a null field.

The input's end needs care: ENDFILE before the statement has read a
name, but after one only the statement's end. `LINE` reads the next line
with `PLIG$$READ_RECORD`'s quiet option once a name has been seen; the
end is then only noted (the FCB's F_EOF), and the next GET's read
signals ENDFILE.

### 18.4 NAME and DATAFIELD

A bad assignment is passed over, its value too, and NAME is signaled.
The text DATAFIELD gives is collected as it is scanned: while a name is
being read, each character STEP passes is added (a line end as a
blank); `SKIP_FIELD` adds the value's characters from the line once
`PLIG$IO_GET` has found the value's end. The text lives at the far end
of the file's field buffer rather than on the stack, because a subscript
out of bounds is found by the compiled code after `PLIG$IO_GET_NAME` has
returned; `PLIG$IO_DATA_NAME` then adds the value and signals.

The signal is a file condition's (`PLIG$$SIGNAL_FILE`): the file's name,
its cell for the ON-unit's match, and, in the place a KEY condition puts
its key, the text's descriptor, which `PLIG$DATAFIELD` reads as
`PLIG$ONKEY` reads a key. With no ON-unit, `PLIG$MAIN_HANDLER` writes
NAME's message, as a warning, with the file and the text
(`NAME_MESSAGE`), and returns `SS$_CONTINUE`, so `LIB$SIGNAL` returns
and the scanner reads on: IBM's implicit action. A GET STRING has no
file to name, so its bad assignment is ERROR with `PLI$_NAME` as its
cause and the text as `PLI$_ONSOURCE`'s argument, which ONCODE and
DATAFIELD both know how to find.

### 18.5 The optimizer

A.9 of the phase's survey worried that a GET DATA could store any
variable in its table and a PUT DATA read any, and planned to tell the
optimizer so. It needed nothing: every read and store is an ordinary
load or store of that variable in the IR, in the dispatch's arms, which
the optimizer sees as it sees any other. The corpus programs run the
same with `/OPTIMIZE` and without.

## 19. The errata

Phase 135 (`planning/PHASE-135 - Errata.md`) surveyed what the PL/I
program left behind (every NOTIMPL the compiler can report, every
phase's deferred items) and is working through the list. Each piece is
small; together they show where a compiler's gaps tend to hide: in the
corners between features, each of which works alone.

### 19.1 DATE and TIME, and four defects

**DATE and TIME** were named among the built-ins from the start, so a
program using them got NOTIMPL rather than "undeclared". They are the
simplest kind of built-in with a run-time value: no arguments, a string
of known length. Sema types them (`clockBuiltin`, CHARACTER(6) and (8));
the IR gives each a frame temporary and calls `PLIG$DATE` or `PLIG$TIME`
with its address, as it calls `PLIG$ONKEY` for ONKEY; and the library
(PLIRTL_CONTROL) asks `$NUMTIM` for the seven words of the time and
writes two digits for each field it wants, the year's last two. The
compiler passes an address, not a descriptor, because the length is
the routine's own business: DATE is always six characters.

**An array of ENTRY variables** has two kinds of parenthesized list
after its name, and the compiler had read the first as arguments:
`CALL E(1)` said "E takes no arguments". The fix is in where the
reference is taken apart. `F(I)(X)` parses as an `Apply` whose `Fn` is
another `Apply`; sema now recognizes that shape when the inner name is
an array of entries (`isEntryArray`), analyzes the inner one as an
ordinary element reference, and makes it the callee's `Value`, the same
field a scalar ENTRY variable's call uses. The IR needed nothing new:
`callee` already took the routine's address and link from wherever
`placeOf` finds the value, and an element is just another place.

**PUT of a noncomputational value** (a pointer, label, entry, file, or
area) went to the IR as if it were FIXED BINARY, so a pointer printed
as an integer and an entry constant, which has no storage, crashed the
compiler. PUT converts its items to characters, and these have none, so
sema now refuses them (NOTOUTPUT), in the LIST and EDIT paths only: PUT
DATA has its own message for the same rule.

**AREA(\*)'s message** came from a catch-all for `*` extents that
assumed only strings had them; AREA(\*) now has its own case.
**An empty `Switch`** (a CASEL with no targets) is a branch to its
default: CASEL reads its limit unsigned, so a count of zero, a limit
of -1, would have covered all of memory. Nothing makes one now; the
code generator is safe if something does.


### 19.2 Whole arrays whose bounds come when the program runs

An array of constant bounds used whole is easy for a compiler: its
element count is a constant, its elements lie one after another in
row-major order, and two arrays of the same declaration can be copied
as one block. Arrays of computed bounds (AUTOMATIC, at block entry;
BASED, at each reference) and parameters with `*` bounds lose some of
that, and Phase 135 had refused them whole except in a few uses. Two
facts decide what's needed. A computed-bounds array is still row-major
and contiguous; only its count is a run-time value (its entry
descriptor's, or its BASED bounds evaluated now). A `*` parameter has
its argument's layout, and FORTRAN's `%DESCR` hands PL/I a column-major
array, so its storage order isn't PL/I's.

So the IR has one walker, `eachArrayElement` (`ir/lowerwhole.go`), for
any number of whole arrays of one shape. When none is a `*` parameter
of two or more dimensions, it is one counted loop, the n'th element of
each array n elements from its first, as the constant-bounds code always
did. Otherwise it is a loop per dimension, the first outermost so that
the order is still row-major, and each array's element is found from
the subscripts' distances from their lower bounds times that array's
own strides: the `*` parameter's from its entry code (row or column, as
the descriptor's FL_COLUMN said), any other's worked out from its
extents. Giving a scalar, PUT and GET, PUT DATA, and the new array copy
(`copyArray`) all go through it.

Sema's side is a question of what can be checked when compiling
(`sameRunTimeArray`): the element type, the number of dimensions, and a
dimension's bounds only when both arrays have them as constants. The
rest is checked at run time under `/CHECK=BOUNDS`: before the copy,
each dimension's bounds are compared, and a difference is the
subscript-range ERROR for that dimension.

INITIAL of a computed-bounds array reuses the path an INITIAL list with
a computed iteration factor already had: a Control slot counts elements,
and each item stores while its count lasts and elements remain. For a
computed-bounds array that path starts at the first item, and "elements
remain" compares with the count its block's entry found.

Two kinds of argument needed a class A descriptor made at the call. A
BASED array of computed bounds has none kept anywhere, so `basedDescArg`
builds one from the bounds evaluated now, with the same fields
`dynamicEntry` fills at block entry. A packed array of bit strings can't
be described by a class A descriptor at all (its elements share bytes),
so `alignedCopy` copies it into an aligned temporary first: a dummy
argument, so the callee's changes go nowhere, as with any dummy. And
`DESCRIPTOR(A)` of a whole array, which had been NOTIMPL for every array,
became the same descriptor a `*` parameter receives.

### 19.3 Computed extents in strings, areas, and the other storage classes

The class A descriptor that a block keeps for an AUTOMATIC array of
computed bounds turned out to carry everything three more forms need.

**Arrays of strings of a computed length.** `DECLARE A(N) CHARACTER(L)`
has elements whose size nobody knows when compiling, and that is true
even when its bounds are constants: its stride, size, and A0 all depend
on L. So sema makes any AUTOMATIC array of CHARACTER(L), L an
expression, an array of computed bounds (`Array.Dynamic`; constant
bounds are simply computed as themselves), and the entry code
(`fillDescriptor`, `ir/lowerdynamic.go`) computes L into the
descriptor's `DSC$W_LENGTH` before anything that needs an element's
size. Every place that counted in a constant element size now asks
`elementLength`, which loads that word. A parameter `X(*) CHARACTER(*)`
is the same with its argument's descriptor, and so takes any array of
fixed strings. Before this, `DECLARE A(4) CHARACTER(N)` wasn't refused:
its elements were laid out as eight-byte CHARACTER(*) slots, and the
compiler failed on the first assignment to one (COMPILERBUG).

The element itself is a CHARACTER(*) string, sema's `Star` type, and a
Star string's place has always been a slot holding its address and its
length, the form a CHARACTER(*) parameter's slot has. So
`stringElement` (`ir/lowerstrarray.go`) computes the element's address
into an eight-byte temporary with the length after it, and from there
every reader and writer of a CHARACTER(*) string works unchanged. One
didn't: `itemAt`, which makes a stream item's descriptor, tested
`Varying` before `Star` (a Star type is Varying too, for the rules that
need only a run-time length), so `PUT LIST` of a whole array read a
length word that isn't there.

**DEFINED arrays.** The manual (9.7) says a defined variable's extent is
determined at block activation while its base is interpreted at each
reference. That is the AUTOMATIC array's entry code without the
storage: the descriptor is filled at entry, and the A0 slot keeps A0's
distance from the first element instead of an address. A reference adds
the base's address, found now (`definedA0`), and passing the array to a
`*` parameter fills the descriptor's pointer and A0 first. A whole-array
walk over an array defined on an element, `DEFINED(B(I))`, found a
latent defect: `nthElement` set the place's index to the element number,
replacing B(I)'s own index. An indexed place is now turned into an
address held in a temporary first.

**CONTROLLED arrays.** Each ALLOCATE evaluates the bounds (10.1.1) and
each generation keeps its own, so the descriptor lives in the
generation, between its header and its elements
(`ir/lowerctlarray.go`): ALLOCATE fills a descriptor in a temporary,
pushes a generation big enough for it and the elements, and copies it
in. A reference loads the newest generation's descriptor address into a
temporary and then behaves exactly as a `*` parameter does, strides
worked out by rows on the spot. `arrayInfo` chooses between that and the
frame's own slots (`starInfo`), which can't be used for a controlled
array: its references may be in procedures that aren't nested in the
one whose frame would hold them.

**Areas.** An `AREA(*)` parameter is a Star area (`Type{AreaValue,
Star}`), whose slot already had BASED `AREA(N)`'s form, address and
extent. What was missing was the descriptor, and the User's Manual's
own ALLOCATE_IN_AREA says what it is: it declares the parameter as a
structure of a `FIXED BINARY(15)` size, a filler word, and a pointer. So
`areaDesc` builds an eight-byte descriptor with the extent in
`DSC$W_LENGTH` (class S and type Z are govax's guesses: the sample reads
neither), and the entry code reads the word zero-extended (`Field`, an
EXTZV), since an area may be up to 65,535 bytes there. An AUTOMATIC
`AREA(N)` joined the run-time extent strings' entry code, its first
longword cleared when it has one. A Star area's `Size` became 8, its
slot's, as a Star string's always was.

### 19.4 Structures whose members' sizes come when the program runs

Everything in a structure had, until now, a constant offset: sema's
`layoutStructure` gives each member an `Offset` in bits from the major
structure's start, and the IR's `varMem` adds it to the structure's
place. A member whose size is computed at block entry, `2 X(N) FLOAT`
or `2 NAME CHARACTER(L)`, breaks that for every member after it. Three
things were needed: whole arrays of structures with run-time bounds
(left from 19.2), AUTOMATIC structures with such members, and structure
parameters with `*` members.

**Walking a run-time array of structures.** `walk` (`ir/lowerstruct.go`),
which visits every scalar of an aggregate for PUT, GET, and a scalar
assigned to it, took its dimensions as constants. Its `dim` now holds
values: `allDims` gives the dimensions an array of structures' owner
(`Array.Owner`) has from its descriptor or its BASED bounds, each
stride its stride in structures (`elementStrides`) times the
structure's size, and constants for the rest. The same walk then
serves AUTOMATIC, BASED, REFER'd, CONTROLLED, DEFINED, and `*` arrays
of structures, and their members whole, and `walkData` (PUT DATA)
shares it. An assignment of two such arrays is `copyArray`, which
already moved one element at a time.

**Sized members.** Sema's `sized.go` calls a member whose size is found
at entry *sized*, and lays it out with no size at all, just as a REFER'd
member is laid out (`refer.go`). Every member's
`Offset` is then what it would be were each sized member before it
empty, and `Member.After` names the last sized member before it. The
IR's entry code (`sizedEntry`, `ir/lowersized.go`) computes each sized
member's size, keeps the running sum in a *past* slot per sized member,
makes the structure's storage on the stack (its constant part plus the
sum), and adds the structure's address to every past slot. Now each
past slot holds an address such that every member whose `After` is that
member is at a constant offset from it: `@past(FP) + Offset`, the same
shape as `@slot(FP) + Offset` for any structure whose storage is
elsewhere. Indexing still works because the place has no index of its
own yet, which is why an address per sized member was chosen over a
running sum added at each reference. A sized array is given a class A
descriptor filled at entry (`fillDescriptorFrom`, split from
`fillDescriptor`), and owns its dimensions, as an array of computed
bounds does: `dynamicElem` and `starBound` now look up `Array.Owner`
rather than assuming the major structure owns them. A sized string's
place is a slot holding its address and length, the form every
CHARACTER(*) reader expects.

A sized structure has one instance, so a walk over one places each
member by its own `varMem` rather than at an offset from the
structure's (`memberAt`), and SIZE is the address past its last sized
member plus the constant bytes after it, less its own address
(`sizedSize`). Assigning two of them copies member by member
(`copySized`), since their sizes may differ and a MOVC3 moves at most
65,535 bytes.

**Structure parameters with `*` members.** The parameter's side is the
same layout, with lengths and bounds from the argument rather than from
expressions: `sizedEntry` takes a function that gives each sized
member's extents, and doesn't make storage for a parameter. The
caller's side needs a way to send them. The User's Guide only names a
*dope vector* (its CMPLXDOPE message), so govax's is its own: the
structure's address, then each `*` member's length, or its lower and
upper bound per dimension, a longword each, in the order declared
(`dopeArg`). `sema.Counterpart` finds the argument's member at a
parameter member's place, and `dopeMatch` checks the shapes: the same
tree, a `*` member matched by one of its kind of any size.

Two defects turned up on the way. PUT LIST of a structure with a
POINTER or AREA member wrote it as a number (19.1 had refused only a
noncomputational scalar), and a whole structure with REFER in it, which
PLI-MANUAL.md said wasn't accepted, wasn't refused: it failed in the
compiler. Both are now reported in sema.

### 19.5 Strings of computed length anywhere, and the small forms

**A string made on the stack, in a test.** Phase 124's strings whose
length comes only when the program runs (`COPY(s, n)`, a
`RETURNS(CHARACTER(*))` function's value) are made on the stack, and the
statement's end gives the room back (`withStack`: a `SaveSP` before the
first, a `RestoreSP` at the end). That needs code that runs straight
through to the end, so sema allowed them only in an assignment or a PUT.
A CALL runs straight through as well: sema now allows them in its
arguments and the IR wraps it in `withStack`. A test doesn't: an IF's
branch leaves by two edges, and a DO WHILE's test is run again each
pass. So sema counts the strings it allows (`stackUsed`), and `test`
reports whether one was made in the test (`If.TestStacked`, `Do`'s and
`DoSpec`'s `WhileStacked` and `UntilStacked`, `When.Stacked`). For such a
test the IR computes its value first, as a BIT(1) value in a temporary
(`condValue`), inside `withStack`, so the room is given back before the
branch, which then tests the temporary (`branchStacked`). A test that
makes none branches as before, its comparison feeding the branch
directly.

**A label array's element as a value.** `L = M(I)` with I computed is a
`sema.LabelElement`; the IR compares the subscript with each element's
in turn and stores the matching element's label value
(`storeLabelElement`), the ERROR condition if none matches, as GOTO's
computed element does.

**CALL of a qualified reference.** `CALL S.E(X)` evaluates the reference,
an ENTRY VARIABLE member, and takes its parameters from the member's
declaration (`callReference`). In `CALL T.G(2)`, the parenthesized list
is subscripts when the reference has fewer written than the member's
dimensions, its own and its parents' (`subscriptsLeft`), as with an
array of entries.

**The rest.** PUT STRING takes a `CHARACTER(*)` parameter, whose
length follows its address (`textAt`), or a VARYING one's class VS
descriptor. STRING of a structure of unaligned bit strings with arrays
in it is one run of bits from the structure's start, each member's
length times its elements within the structure. DIVIDE of integer
constants folds in a bound (`integerConstant`), so a STATIC array may
use it. INT and POSINT with a computed position and no length compute
the length, the storage's bits less the position plus one. A main
procedure with a RETURNS type not returned in R0 is now an error,
MAINRETURNS (the check had stood before OPTIONS(MAIN) was read, so it
never fired), and a noncomputational value converted or compared
otherwise than with its own kind is NOCONVERT or NOCOMPARE rather than
NOTIMPL.

### 19.6 IBM's everyday forms

Group A of the survey's extensions, each a small change in the pass it
belongs to.

**ITERATE** is LEAVE with a flag (`ast.Leave.Iterate`, `sema.Leave`),
so every pass that knew LEAVE knows it. Without a label it finds the
innermost iterative DO in `dos`. The IR keeps, beside each DO's exit, a
*continuation*: a block placed right after the body's statements, where
an ITERATE jumps (`doBody`, `continues`). It is placed only if an
ITERATE went to it (`iterated`), so a DO without one compiles to the
same code as before, and every DO kind gets it from the one helper,
since all five lowerings call it where they lowered the body.

**UPTHRU and DOWNTHRU** are a DO specification with a limit held as TO's
is (`HeldLimit`) but no test before a pass: `DoSpec.Thru` is the
comparison `V >= limit` (or `<=`), branched on after UNTIL's test and
before the step, which is `V + 1` (or `- 1`) (`thruDo`; the IR's
`generalDo`). That is IBM's expansion of the DO, and why the variable
never steps past the limit. **DO LOOP** and **DO FOREVER** are the
parser's: a DoWhile with neither test.

**Compound assignments** are the parser's and sema's alone. The lexer
gives `+=` as `+` then `=`; `compoundAt` takes an operator with `=`
right after it (their offsets touching) as one, in `assignmentAhead`
too. Sema builds the value `target op (e)` as an `ast.Infix` and
analyzes the assignment as any other (`assignTo`). The target is then
evaluated twice, so a function reference in its subscripts or locator
(`targetCalls`) is NOTIMPL rather than called twice.

**SELECT (e)** holds e in a `Held` value of a new part, `HeldSelect`,
which the IR stores before the first WHEN. Each WHEN expression becomes
`held = value` by sema's own comparison rules (`whenTest`), so strings,
numbers, and bit strings compare as `=` would. A SELECT in an action
holds its own subject, so `selectStmt` puts the outer one's map entry
back after the group: an outer WHEN's tests are lowered after an inner
group's code. The string and bit lowering learned to read a Held value
(`textOf`, `bitsOf`).

**UNALIGNED** and **NONVARYING** are attribute words for the fields
ALIGNED and VARYING already have, setting the defaults. **ALLOCATE and
FREE lists** keep their further items in `Also`, each analyzed as a
statement of its own and lowered in turn. **Hex constants** are the
lexer's: `'..'X` is a String token of the decoded characters, and
`'..'XN` a HexNumber token carrying its value, which sema types FIXED
BINARY(31). Either suffix is taken only after a string of hex digits, so
the text a preprocessor value may make, `'Compiled on 'X`, is still a
string and a name.

### 19.7 Array expressions and the array built-ins

IBM's array expressions (`sema/arrayexpr.go`, `ir/lowerarrayexpr.go`) are
written once, for one element. In an array expression, sema's `scalar`,
which refuses a whole array anywhere else, makes it an element subscripted
by the loop's indices, Held values of the `HeldIndex` parts; a cross
section's `*` subscripts become the next indices (`crossSection`). The
first array met sets the shape (`ArrayLoop`: its symbol and the
dimensions looped), and every other must match it (`shaped`). Since the
rewriting happens where any reference is analyzed, everything that takes
a scalar takes an element: SQRT, `||`, conversions, comparisons.

An assignment is an array assignment when its value has a whole array
inside an operation (`arrayOperands`; `A = B` alone stays the manual's
copy) or its target is a cross section. It becomes `ArrayAssign`, and the
IR loops over the target's bounds (`arrayLoop`, built on `arrayShape` and
`eachElement`, so computed and `*` bounds are read when the program
runs), storing one element at a time in a stack scope of its own.

A reduction is an `ArrayReduce`: its own loop, with parts of its own
(each loop takes `arrayParts` of them, so SUM inside an array assignment
doesn't share the assignment's indices), accumulators given first values
(`Inits`) and updated at each position (`Steps`), all ordinary sema
expressions, and the result an accumulator, read like any Held value. One
difficulty was the IR's tests: a comparison's parts are built as
straight-line code (`collect`), and a reduction is a loop. So `cond`
computes the reductions in a test first (`hoistReduces`, found by
`sema.Reduces`), where the test runs, and they read the results from
`reduced`; a DO WHILE's test is lowered in its own block, so its SUM is
computed on each pass.

### 19.8 IBM's string built-ins and DATETIME

The string built-ins IBM's PL/I defines in terms of others are built of
VAX-11 PL/I's by sema alone (`sema/ibmstrings.go`): UPPERCASE is
TRANSLATE with the letters, REPEAT is COPY with a count of `MAX(y, 0) +
1`, and LEFT, RIGHT, and CENTER are SUBSTR of COPY and `||`. They call
the existing analyzers directly (`with`), handing them arguments already
analyzed in an `ast.Analyzed` node, so a program's own MAX or SUBSTR
can't capture the rewrite, and each folds when its arguments are
constants because the analyzers it is made of do. An argument read twice
(x in RIGHT's `LENGTH(x)`) is `Shared` when it calls a function.

The rest are PLIGRTL's, in `plirtl_string.mar`: REVERSE (MOVB from the
first to the last), INDEXR (CMPC3 at each place from the last back),
SEARCHR and VERIFYR (SEARCH's 256-byte table, `TABLE_OF`, looked up a
character at a time from n back), TALLY (CMPC3 at every place,
overlapping ones counted), and DATETIME in `plirtl_control.mar`, its
four-digit year by EDIV. They take vector offsets 512 to 552, and
GSMATCH went to 1,40. One trap is recorded where it was found:
PLIG$TIME doesn't return, it runs on into CLOCK_FIELDS, so a routine
placed between them broke TIME (the corpus's `datetime` caught it).

### 19.9 Integer built-ins and programmer-named conditions

IBM's integer built-ins (`sema/ibmints.go`) are FIXED BINARY(31)
`BuiltinCall`s the IR makes `Op`s of: IAND, IOR, and IEOR are BitAnd,
BitOr, and BitXor (INOT is IEOR with -1), and RAISE2 of an integer is
Ash. ISLL and ISRL are not: ASHL traps on the bits it shifts out, and a
logical shift mustn't, so they are the VAX's field instructions
(`logicalShift`): ISRL is EXTZV of x's bits from n, ISLL INSV of x's low
32 - n bits at bit n of a cleared longword, n clamped to 0 to 32 first.
The IR's checker had refused an Ash by a computed count; ASHL takes one,
reading its low byte, so the check went. REM, PRECISION, and SUBTRACT are
built of other analyzers, as 19.8's are; PRECISION is the conversion
built-in of x's kind, whose conversion stands where a plain one would be
merged with the next (DECIMAL(D, 5, 1) assigned to a FIXED DECIMAL(9,3)
still loses D's second decimal place).

A programmer-named condition is VAXCONDITION with a constant value
(`CondConst`): the address of a quadword in a psect of its own, `CND$`
and the name, overlaid by name across modules (`conditionCell`). The
address's low three bits, a condition value's severity, are 0, a
warning, so an unhandled one is reported and the program goes on. A
`CONDITION` attribute declares a name of a class of its own
(`ConditionName`), with no storage; a name ON, SIGNAL, or REVERT
`CONDITION(c)` meets undeclared is declared so in the outermost block.

### 19.10 CONVERSION, SUBSCRIPTRANGE, and STRINGRANGE

IBM's CONVERSION is signaled where VAX-11 PL/I raised ERROR with
PLI$_CNVERR: PLIG$CVT_FROM_TEXT's and PLIG$CVT_TEXT_BITS's failures call
PLIG$$CONVERSION (`plirtl_condition.mar`). It copies the text into a block
of virtual memory with the bad character's position and a "fixed" flag,
and signals PLI$_CNVERR with the block's address. COND_MAP makes that
CONVERSION, number 14, and SEARCH_FRAME gives it only to an ON CONVERSION
unit (or a VAXCONDITION for that value), never to ANYCONDITION, so a
VAX-11 program's handlers see what they always have. PLIG$MAIN_HANDLER lets
an untaken one return. When the signal returns, PLIG$$CONVERSION looks at
the flag: set (ONSOURCE() = or ONCHAR() = ran, PLIG$SET_ONSOURCE or
SET_ONCHAR), it returns the copy's descriptor, which the routine puts in
its argument list and begins again with; clear, it calls PLIG$ERROR(8)
itself, outside the handler. Raising ERROR inside the main handler was
the first try, and wrong: a nested signal skips the frames being handled,
so the main procedure's ERROR ON-unit was never found. A GET's field goes
through the same routine, so a fixed field is converted and the GET goes
on with its next item (A.4.1).

SUBSCRIPTRANGE and STRINGRANGE take the same road with less: PLIG$ERROR,
given one of `/CHECK`'s codes (10 to 20), first signals the cause itself,
PLI$_SUBRANGEn or PLI$_SUBSTR2 or 3, which COND_MAP makes condition 15 or
16 and only their own ON-units take; when that returns, ERROR follows as
before.

### 19.11 The debugger's reach

Phase 132's table marked a name unplaced (`-`) whenever the program
works out its place as it runs. The errata's dynamic forms made that
most names worth looking at, so the table learned three new kinds of
place (`internal/dbgtable`'s `table.go`) and one new field:

- **`H:n`**, a parameter with `*` bounds: argument n holds its class A
  descriptor's address. The argument list, not the frame slot the entry
  code copies it to, because `/OPTIMIZE` may keep that slot in a
  register; AP is the one place it always is. (A procedure whose ENTRY
  statements have the parameter in different places leaves it unplaced.)
- **`C:sym`**, a CONTROLLED variable: sym is its STATIC anchor, holding
  the newest generation's header address. The variable is 16 bytes on;
  an array of computed bounds has its descriptor there; a `CHARACTER(N)`'s
  length is the header's third longword. No generation is
  `%DEBUG-W-NOTALLOC`. (The table used to write the anchor's STATIC line
  and then an unplaced line, the reader keeping the last.)
- **`E:bits:desc:base`**, a DEFINED variable: base is its base reference
  as the debugger reads a name (`NUMS`, `S.X`, `A(2,3)`), resolved in
  the variable's block when it is examined, then moved on by a constant
  POSITION (bits, or characters times 8); desc is the frame descriptor
  an array of computed bounds has, or `-`. A base the table can't write
  (through a pointer, with computed subscripts, an iSUB's among them, a
  member of an array of structures) or a computed POSITION leaves it
  unplaced.
- **An M line's tenth field**, for a member of a structure whose
  members' sizes are found at block entry (19.4): `P:n` (or `I:n` in a
  register cell) a "past" slot the member's constant offset counts from,
  `P:n` with offset 0 for a sized string's address-and-length slot, `G:n`
  for a sized array's descriptor.

The IR records the slots behind these in `Program.Debug`
(`ir.DebugSlots`, by symbol): a DEFINED or sized array's descriptor, a
sized member's past and place slots, a `*` parameter's argument. A slot
the register allocator moved now points at its cell (`Slot.Cell`), so the
table follows a past slot into its register. Strings of computed length
needed nothing new: their frame slot already held address and length,
the `P:` form a `CHARACTER(*)` parameter has; only the "unplaced" rule
changed (`reachable` in `codegen/debugtable.go`).

On the debugger's side (`pli.go`), `pliStorage` returns a `pliWhere`,
which can carry a descriptor's address beside the storage's and a bit
offset (a DEFINED bit string's). `pliDescribed` now takes the element
size from DSC$W_LENGTH when the table has none (`CHARACTER(*)`
elements), and walks the strides by columns when DSC$B_AFLAGS has
FL_COLUMN: a FORTRAN array given to `M(*,*)` shows `M(I,J)` as
`IA(I,J)`. A sized structure's members with bases are found when the
structure is (`pliMemberBases`) and used both for `EXAMINE S.X` and for
`EXAMINE S` member by member.

Two smaller gaps closed with them. A register value of an outer block,
or of a routine at an outer call level, was read from the CPU, which by
then held the inner routine's own; `frameRegisters` finds the call level
whose frame the name is in and reads what that call saved. And DEPOSIT
to a PICTURE edits the value through `internal/pli/picture`, the leaf
sema and the tests already use, so the debugger's edit is the
compiler's.

How it is tested: `TestDebugTable` (the new places, both modes);
`TestPLIReach` in `internal/debugger`, a program with every form,
examined and deposited in both modes, under `/OPTIMIZE` an outer
routine's register cells reused by the inner one; and
`TestPLIColumnMajorArgument`, FORTRAN's `%DESCR` of `IA(2:3,4)` given
to PL/I.

Still unplaced: a BASED array of computed bounds and a structure with a
REFER'd array (their bounds are the object's), and the DEFINED forms
above.

### 19.12 Routine names, the file's block, and two loose ends

**SET BREAK by a PL/I name.** A PL/I routine's MACRO name is its path
of PL/I names joined by periods (`DBGP.INNER`, `DBGP.INNER.BEGIN$16`),
which MACRO's expressions know, but under `SET LANGUAGE PLI` a period
is a member's, and `INNER` or `BEGIN%16` alone is no MACRO symbol. So
the debugger's `evalWhole` (`examine.go`), when an expression fails,
tries `pliRoutineAddress` (`plilines.go`): the R lines' PL/I names,
the last part of the text the routine's and the parts before it the
blocks around it, innermost last, the module's name first if given
(`MODULE\OUTER\INNER`; under PLI, `OUTER.INNER` too). The answer is the
routine's entry, so SET BREAK, SET TRACE, CANCEL BREAK, /RETURN, and
EXAMINE/SOURCE all take PL/I's names with no change of their own, and
the break stops past the prologue as any PL/I routine's does. Two
blocks may share a name (A's internal X and B's); the one chosen is
the one PL/I's scope rule finds from where the program is (the current
block, a block around it, or one either contains), else one in the
same module, else the first in sorted order: govax's rule, VMS's
unconfirmed.

**The file's block.** Phase 133 wrote the declarations outside every
procedure into each external procedure's part of the table (17.6), the
reader keeping a name's last line, so a procedure's own `X` hid the
file's. A member name was another matter: the lookup searched every
major structure of the block for it, and a file-level `FS.E` beside a
procedure's `PS.E` made `E` ambiguous where PL/I takes the procedure's.
The file's declarations are now a block of their own, `$FILE.`
(`dbgtable.PLIFileBlock`, a name no compiled routine can have, since
none ends with a period), written once after the statics
(`writeFileTable`) when the file declares a variable, and named as the
parent of each external procedure; the ordinary walk from block to
block does the rest. It has no frame, so only STATIC, BASED,
CONTROLLED, and DEFINED names are there, which is all a file can
declare. SHOW SYMBOL names its variables `MODULE\NAME`. A BASED
variable's pointer and a DEFINED variable's base are now looked up from
the block's MACRO name with the module's in front
(`MODULE\DBGP.INNER\P`), not its PL/I name, which two blocks may share.

**STRING's FCB after a GOTO.** A PUT STRING or GET STRING gets an FCB of
its own from LIB$GET_VM (12.7), given back by `STRING_END`; a GOTO out
of an ON-unit in the middle of the statement never got there, and the
FCB (and a GET's field buffer) stayed allocated: 2,856 bytes per
abandoned statement, as `strgoto` measured. Each string FCB in use is
now on a list (`STRING_LIST`, linked through a longword past the file
fields, `STRING_LINK`), holding its statement's state address in
`FCB_BUSYSTATE`, which a string's FCB had no use for. `STRING_BEGIN`,
given the starting statement's frame, first gives back every FCB whose
state is at or below that frame: in the same frame (a statement in a
frame runs one at a time, so it was left) or in a frame gone. It is
PLIG$IO_BEGIN's RECURSIO rule for files (12.3), and as there the
reclaiming waits for the next STRING statement; abandoned FCBs never
pile up past one per frame. Corpus `strgoto` leaves 50 PUT STRINGs by a
local GOTO and 50 GET STRINGs by a GOTO out of their procedure, and
LIB$STAT_VM's bytes in use are unchanged after one more PUT STRING.

**A flaky test.** `TestLinkAgainstGovaxShareableImages` compares
MAIN2.EXE's header with VMS's, the link time and linker ID masked; once
it found a difference at 0xA8. Two console tests,
`TestLink_imageHeaderNames` and `TestMacro_headers`, set
`dclcmd.BuildVersion`, which every LINK in the process reads, while
running in parallel with the rest; MAIN2 linked in that window got the
linker ID `GOVAX V1.0-118`, past the 8 bytes of it the mask covered (it
began the IHI block at 0x58, not 0x60). Both tests now run in a process
of their own (`testproc.Isolate`, as `TestFortran_header` already did),
and the mask covers the whole linker ID.

How it is tested: `TestPLIBreakAtRoutineName` (B, BEGIN%14,
`TWIN\A\X`, `A.X`, CANCEL BREAK, and the twin X chosen from inside B);
`TestPLIFileLevelScope` (both modes: `E` the procedure's member, the
file's `FS.E`, `FONLY`, and a BASED variable through a file-level
pointer, SHOW SYMBOL's form, a DEPOSIT that leaves the file's member
alone); `TestDebugTableFileBlock` (one file block, two procedures'
parent); corpus `strgoto`.

### 19.13 What the errata leave

Each item is in `planning/PHASE-135 - Errata.md`'s survey, marked where
it was written. Still `%PLIG-E-NOTIMPL`:

- **Computed extents** (A.1): a BASED or CONTROLLED array of strings of
  computed length; in a structure, a sized member in an array of
  structures, a union, or a sized array, BASED (without REFER),
  CONTROLLED, and DEFINED structures' computed members, and `BIT(*)` and
  `CHARACTER(*) VARYING` members; INITIAL of a BASED array of computed
  bounds or of a sized structure; arrays of unaligned bit strings of
  computed or `*` bounds, and REFER's rarer forms (a REFER'd bit or
  VARYING string, REFER in an array of structures or a union, SIZE of a
  REFER structure).
- **Strings of computed length** in a declaration's extents and a DO's
  limits (A.2.1).
- **Other forms** (A.2): an ENTRY statement whose RETURNS differs from
  its procedure's; a pseudovariable as PUT STRING's or GET's target, and
  PUT STRING to a whole array of computed bounds (each needs a compiler
  temporary sema can't make without its showing in the map and the
  table); record I/O's computed ENVIRONMENT Booleans, computed
  DEFAULT_FILE_NAME and IGNORE_LINE_MARKS in a declaration, `*` and REFER
  variables as INTO and FROM, and BIT or picture KEYTO targets; a
  non-integer computed iteration factor.
- **Extensions**: a cross section as an argument (it needs a descriptor
  with a stride); IBM's DAYS, DAYSTODATE, SECS, and SECSTODATE; condition
  prefixes and SIZE; a compound assignment whose target has a function
  reference in it.

Measured and left: a `BIT(*)` value's 4 KB temporaries (A.1.9), the PUT
path's call per item (A.4.3), `/CHECK`'s checks the optimizer could
prove (A.6.4), and the optimizer's own list (A.6.5). Not planned: the
terminal's RAB bits and ENVIRONMENT's unused options (A.4.4, A.4.5),
real DST records and a direct object writer (A.6.6), VMS PLIRTL's
conventions and FOR$ aliases in FTNRTL (A.7.1, A.7.2: PLI-MANUAL.md's 12.5
gives the FTN$ names instead). The debugger still can't place a BASED
array of computed bounds, a REFER'd structure, or the DEFINED forms of
19.11. COMPLEX, IBM's C1, is Phase 136's. *(Resolved in Phase 136:
section 20.)*


## 20. Complex data

Phase 136 (`planning/PHASE-136 - PLI COMPLEX.md`) took IBM's COMPLEX
mode into govax's PL/I, FIXED and FLOAT, F to H. The VAX has no complex
instructions, and govax's FORTRAN already does complex arithmetic by
splitting each expression into a tree for its real part and one for its
imaginary part. The PL/I compiler does the same, but one pass earlier,
for a reason worth seeing.

### 20.1 A kind of its own

A complex type is `sema.Complex`, its part's kind in `Type.Part` and the
part's precision, scale, and format in the usual fields; `Real()` is the
part's type, `ComplexOf(t)` the complex type of a real one. It could
have been a flag on the real kinds, and every existing rule would then
have taken a complex value as arithmetic. Making it a kind of its own
turns that around: `IsArithmetic` is false for it, so every rule written
before complex values existed refuses one (`%PLIG-E-COMPLEXUSE`: a
subscript, a DO's control variable, `<`, MAX's argument) until it is
taught them, and nothing silently treats a complex value as its real
part. The rules that are taught use `IsNumeric` (real or complex):
`numericOperand`, a GET's target, data-directed I/O, the computational
types. `Size` is twice the part's, `Align` the part's; a structure's
member is laid out by `storageBits`, which doubles a COMPLEX set's.

### 20.2 Sema splits

FIXED arithmetic is where the work is in this compiler: derived
precisions, scale factors lined up, constants folded exactly, overflow
checked. All of it lives in sema's `arithmetic` (the result-type table,
`arith.go`) and the IR's FIXED lowering. Splitting complex values in the
IR would have meant doing all of that again for the parts. So sema's
`complex.go` splits them, with its own `arithmetic`: a complex
expression is one of

- a **place**, a variable, element, or function's value, whose parts are
  `Part` nodes (the place, and the place moved one part along);
- a **`Pair`**, two real expressions, each exactly the part type;
- a **`ComplexOp`**, a FLOAT quotient, a power, or a function MTHRTL
  computes, which the IR calls into a temporary.

`parts(e)` gives any arithmetic value's two parts (a real one's being it
and a 0 of its type), and `complexArith` builds the formulas of IBM's
24th page from them: `(a*c - b*d, b*c + a*d)` is two calls of
`arithmetic` on two of `arithmetic`, each typed, converted, and folded as
any real product is. A part used twice is `reusable`: a constant or a
variable's part as it is, anything else `Shared`, computed once
(`Shared` was the power's, Phase 123). So `38+27I` folds to a `Pair` of
two constants without a line of complex folding code, and `K * L` of two
COMPLEX FIXED BINARY(15) values types its parts BIN(31) by the real
rule. Only a FLOAT quotient (`foldComplexDiv`, OTS$DIVCx's step form) and
a constant integer power (`foldComplexPower`, `PowerBySquaring` of the
step forms) need folding code of their own.

The built-ins (`complexfns.go`) are small for the same reason: REAL and
IMAG are `parts`; CONJG a `Pair` with one part negated; COMPLEX a `Pair`
of two converted arguments; ABS a `BuiltinCall` of FnAbs whose argument
is complex. SINH, COSH, TAN, TANH, ATANH, and ATAN, which MTHRTL has for
no format, are trees of real built-ins and complex operations
(`complexFunction`), so they work in F, D, G, and H at once.

`REAL(Z) = 1` is a `Part` as an assignment's target; sema's target
analysis takes a `Part` of a writable variable or element
(`partTarget`).

### 20.3 The IR: places and calls

The IR has no complex statements. A complex value's place is a `Mem` of
the whole; `partPlace` moves it one part along, and the code generator's
indexed mode multiplies an element's index by the element's size, so an
element's imaginary part needs nothing new. `storeComplex` stores a
`Pair` part by part through `Placed`, an IR-made node that names a place
already worked out (an element's index computed once, `steady`): when
neither part is a constant, the real part goes into a temporary first,
then the imaginary part into the target, then the temporary, so
`Z = Z * W` reads Z's old real part; a constant part is stored last,
since it reads nothing. A place of the same type is copied whole (MOVC3),
of another type part by part, each converted (`convertedTo`).
`forgetShared` drops the `Shared` values a complex store computed, so a
tree lowered twice computes them twice.

The calls reuse two statements. `ir.Floating` has a `Complex` flag, which
doubles its `Size`; a complex `Power` is an OTS$ routine of complex
values by value (OTS$DIVC, OTS$POWCJ and their kind, the parts pushed
with MOVQ or MOVO, the result from R0 and up), and a complex `MathCall`
one by reference (MTH$CSQRT returns R0:R1, MTH$CGSQRT and PLIGRTL's H
routines through a hidden first argument: a result over 8 bytes). The
optimizer sizes a floating operand by `Size` too (`floatPlace`), so a
store of a complex value's imaginary part isn't taken for dead.
`MathCall.Long` passes PLIG$CHPOWJ's integer exponent by reference.

### 20.4 PLIGRTL's part

`PLIRTL_COMPLEX.MAR` has what MTHRTL lacks: the H_floating routines
(PLIG$DIVCH, CHABS, CHSQRT, CHEXP, CHLOG, CHSIN, CHCOS, CHPOWJ, CHPOW),
FTNRTL's FTN$CH routines' instructions in the same order, and
PLIG$CPOWF, D, G, and H, which settle IBM's rules for a base of 0 before
calling OTS$POWCC's kind. `TestPLIComplexHAccuracy` runs each H routine
beside MTHRTL's G one and measures both against a 400-bit model
(`mthfn`'s big-number functions).

Conversions and stream items take a descriptor of govax's own class 192:
a header longword, then each part's class SD descriptor (`complexItem`
builds it in the frame from the parts' prototypes). `PLIG$CVT_TEXT` and
`PLIG$IO_PUT` call `PLIG$$COMPLEX_TEXT` for IBM's text, the real part's
characters, the imaginary part's signed, and I, right-justified in twice
the real part's width and one; `PLIG$CVT_FROM_TEXT` splits a string at
its central sign (`COMPLEX_FROM_TEXT`) and reads each part, and given a
real target keeps only the real part (`REAL_ONLY`). sema's
`ComplexTextForm` and `SplitComplex` are the same rules for constants. A
complex FIXED BINARY target is read through a complex FIXED DECIMAL(31)
temporary, as a real FIXED BINARY one is through packed decimal.

### 20.5 EDIT's C item, and the debugger

EDIT needed no library change. IBM's `C(x)` or `C(x,y)` is parsed as a
format item holding its items, and sema makes it a group of two, the one
item twice or the two in order (`complexFormat`); the IR gives a complex
item's parts to the next two data items as two real items (`ioEdit`,
`putParts`, `getScalar`'s split). LIST and DATA go through the class 192
descriptor, so their text is the conversion's.

The debug table's type word is X and the part's (`XFLG`, `XFD7,2`); the
debugger reads such a variable as its part's type twice (`pliPart`) and
shows `re+imI`, and DEPOSIT splits its text by `SplitComplex`'s rule.

### 20.6 What is left

Complex pictures (IBM allows a COMPLEX picture; VAX-11 PL/I's pictures
are FIXED DECIMAL only); complex arguments of the built-ins A.5 of the
phase doc doesn't list (ADD, MAX, PRECISION, ...); folding the
mathematical functions of complex constants (`mthfn` has no complex
model). TAN, TANH and their kin of a complex value overflow where their
COSH or SINH of twice the imaginary part does, even though the value
tends to ±i; IBM's FIXED quotient overflows where its denominator does.

## 21. On a real VAX

govax had no VAX-11 PL/I to compare its compiler with, so the corpus's
expected output was worked by hand from the manuals. What *can* be
checked against a real VAX is everything after the compiler: whether the
MACRO it writes means, to VMS's own MACRO and LINK, what it means to
govax's; whether PLIGRTL, assembled and linked there, works on VMS's RMS,
condition handling, LIBRTL, MTHRTL, and OTS$; and whether govax's CPU
runs it all as a VAX does. That is `testdata/pli137`, built as FORTRAN's
rounds were (`testdata/ftn86`, `testdata/f90r`).

**The volume.** `gen.go` writes `exchange.cmd`, a console script that
makes an RD54-sized volume with govax: PLIGRTL's 19 MACRO sources; the
corpus's sources in `[PLI]`; each of its programs and the optimizer's
kernels compiled by govax's PLI with `/MACRO/NOOBJECT` into a directory
of its own, once with `/OPTIMIZE` (`[NAME]`) and once without
(`[NAMEN]`), with the files the program reads; the programs of several
modules (their FORTRAN modules compiled by govax's FORTRAN) and the
variants' builds likewise; and PCALC, both ways, with fcalc's scripts.
Only `.MAR` files go to the VAX: no govax object or image runs there.

**The procedure.** `PLI137.COM` builds PLIGRTL with VMS's MACRO and LINK
(LINK without `/NOSYSLIB`, VMS's IMAGELIB giving LIBRTL's symbols),
defines the logical name `PLIGRTL` for it, then builds and runs PCALC and
every program against it, a section of the log for each, `==== NAME` at
its head: the assembly's and link's messages (there should be none), the
program's output, and `$STATUS`. `copyout.cmd` brings back the log, and
PLIGRTL's and PCALC's objects for a byte-for-byte look at what VMS's
MACRO made of the same sources.

**The rehearsal.** `TestPLI137Procedure` (`internal/console`) runs the
same volume and procedure on govax: it builds in under 3 seconds, the
procedure runs in about 16. Each program's section is held to its
`name.out`. A log file isn't a terminal, and 87 of the 364 runs differ
for that alone, in three ways that `pli137FileDifferences` names, each
with a check of what must still hold: SYSPRINT is 132 columns writing a
file, not the test terminal's 80 (the same text, its blanks and line
ends aside); a PUT's line goes to a file when it ends, so the line a
condition interrupts is written at image exit, after the condition's
messages (the same lines, in another order); and a prompt isn't written
to a file.

**What it found.** The round ran three times on VMS 7.1 (a simh VAX
8600), Phase 137's log has each, and `TestPLI137Oracle` holds govax's log
to the last (`vax/round3`). PLIGRTL assembled and linked with no message
each time, and every program built. The compiler's MACRO meant the same
to VMS's MACRO as to govax's; what the rounds found was in PLIGRTL and
in govax's VMS:

- **A GOTO out of an ON-unit** unwound too far. VMS's `$UNWIND` doesn't
  count the frames between a handler and its establisher while a second
  condition is active (the Internals book, 4.4.5), and no depth can stop
  in the establisher itself (4.4.6). govax's `$UNWIND` now counts as VMS's,
  and PLIG$$UNWIND_TO unwinds in two steps: the ON-unit's frames back to
  CALL_UNIT, then from inside the first handler out to the label.
- **A file's name in a message** is `!AD` in PLIMSG's texts, a length
  and an address: a file condition's signal now carries both.
- **ALLOCATE with an OFFSET to set** stored the address unconverted,
  which govax's memory forgave and VMS's didn't.
- **A condition raised in an ON-unit the main procedure established**
  skips the main procedure's frame in VMS's search (4.3.3), and with it
  PLIG$MAIN_HANDLER's defaults: an ENDPAGE there was a warning and a
  traceback. NESTED_HANDLER now does the defaults that go on (ENDPAGE,
  FINISH, NAME) itself.
- **RMS's block reads** stop RAB$W_RSZ at the end of file's byte, though
  the transfer is whole blocks: a short last block is a short record, so
  READ of it into a `CHARACTER(512)` is ERROR. govax's RMS had given 512;
  `testdata/pli137/blk137.mar` is the probe.

What still differs is `pli137VMSDifferences`'s, each with its reason:
govax's own names VMS hasn't (FTN$SECNDS, GOVAX-I-NOGENERATION), the
traceback's routine names (govax's MACRO takes the compiler's, VMS's the
MACRO labels), a PC inside PLIGRTL, TYPE of a print file into a batch log
(DEVIATIONS.md), and two last bits of H_floating within Phase 77's
limits. A PL/I message is compared by its identification alone: VMS's
texts are PLIMSG's, govax's its own.

## 22. A map of the source

Where each part of the PL/I program lives, for a reader who wants to find
the code a section describes.

**The compiler**, `internal/pli`, a package per pass, each with a
`doc.go`:

| Package | What it holds |
| --- | --- |
| `pli` | The driver (`compile.go`: `Compile`), the listing's inputs (`listinginput.go`, `mapinput.go`, `machinecode.go`), and the compiler's own checks (`check.go`) |
| `pli/source` | The source pass: reading text, lines, and `%INCLUDE` (section 3) |
| `pli/prep` | The preprocessor: its declarations, expressions, procedures, `%ACTIVATE`, `%IF`, `%DO`, and listings controls (section 6) |
| `pli/lex` | Tokens |
| `pli/ast`, `pli/parse` | The syntax tree, and the parser: declarations, statements, expressions, and I/O statements |
| `pli/sema` | Names and types: scope (`scope.go`), declarations and attributes (`decl.go`, `attrs.go`, `structures.go`, `arrays.go`), storage (`storage.go`, `pointers.go`, `areas.go`, `defined.go`, `refer.go`, `sized.go`), arithmetic and conversion (`arith.go`, `convert.go`, `power.go`, `complex.go`), the built-ins (`builtins.go` and its kin), conditions, stream and record I/O (`stream.go`, `format.go`, `record.go`, `files.go`, `environment.go`, `datadirected.go`), and IBM's extensions (`arrayexpr.go`, `ibmstrings.go`, `ibmints.go`) |
| `pli/strfn` | The string built-ins' one definition, which the preprocessor and sema's folding share |
| `pli/picture` | Pictures: their rules, what one edits, and a value extracted from its characters, for sema's folding and the block PLIGRTL edits by |
| `pli/ir` | The lowering to the IR, a `lower*.go` for each part of the language: statements, expressions, decimal and floating arithmetic, strings and bits, arrays (whole, sized, `*`, array expressions), structures, calls, conditions, stream, record, and data-directed I/O, pictures, complex values, and `/CHECK` |
| `pli/opt` | `/OPTIMIZE`'s passes over the IR: forwarding, common subexpressions, invariant code, strength reduction, dead code, registers (section 15) |
| `pli/codegen` | MACRO from the IR: routines and frames, statics, expressions, decimal and floating code, powers, conversions, the source as comments, and the debugger's table (`debugtable.go`) |
| `pli/listing` | The listing: source, levels, replacements, the storage map, the cross reference, and machine code |
| `pli/diag` | The messages, one table |
| `pli/sysdef` | The definition modules (`$SSDEF` and the rest), and the system services' and routines' declarations, generated from govax's tables |

**Shared with FORTRAN**: `internal/macgen` (the MACRO writer, the
instruction list, and the branch passes), `internal/flow` (the control
flow graph, dominators, and loops), `internal/mthrtl/mthfn` (the
mathematical functions' arithmetic, which constant folding uses),
`internal/rtlbuild` (the run-time libraries' build), and
`internal/builtinimage` (the images built into govax).

**PLIGRTL**, `internal/plirtl`: `mar/plirtl_*.mar`, the library's
modules (vector, control, stream, convert, bits, picture, string,
storage, condition, goto, file, print, getlist, edit, record, env,
filebif, data, complex); `plirtl.opt`, the options file; `build` and
`mkplirtl`, the build `go generate` runs; `plirtl.exe`, the committed
image. Its messages are VMS's `PLI$_` values with govax's texts
(`internal/vmsdef/plimessages.go`).

**The command and the tools around it**: `internal/dclcmd/pli.go` (the
PLI command: sources, `%INCLUDE`'s files, outputs) and `pliobject.go`
(the object, by govax's MACRO in memory); `cmd/govax/grammar.go`'s
`pliCmd` (`govax pli`); the debugger's PL/I language,
`internal/debugger/pli.go` and `plilines.go`; HELP PLI,
`internal/bootdata/files/help/pli.hlp`.

**PCALC**, `internal/pcalc`: `src/`, its sources and include files in
`compiles.txt`'s order; `build` and `mkpcalc`, its build; `pcalc.exe`,
the committed image; `buildpcalc.com`, the procedure on the system
volume.

**The tests.** Each pass's package has its own; the end-to-end ones are
in `internal/console`: `pliprograms_test.go` (the corpus,
`testdata/pli`, its `modules` and `variants`, and the kernels,
`testdata/opt131/kernels`), `pcalc_test.go` and its kin (PCALC on fcalc's
scripts, `testdata/fcalc`, and its own, `testdata/pcalc`), `plirtl_test.go`
(PLIGRTL's routines), and the probes' oracles: `pli130_test.go`,
`pli135_test.go`, and `pli137_test.go` (the VMS round), their probes in
`testdata/pli130`, `pli135`, and `pli137`; `testdata/pli127` is the probe
that gave the `PLI$_` values. `tools/testtimes`
holds every PL/I subtest under 30 seconds.
