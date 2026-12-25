# Inside govax's PL/I

This document is a guided tour of the govax PL/I compiler and its run-time
library, PLIGRTL. It is written for readers who want to know how they
work, or who want to write a compiler of their own for the VAX under VMS.
It assumes no knowledge of compiler writing. Each section explains an idea
first, and then shows how govax implements it, following a small PL/I
example through.

The tour was written alongside the compiler, one phase at a time.
`docs/planning/PHASE-119 - PLI support.md` lays out the program, and its
Part B holds the decisions that this tour refers to. For the user's side,
see the [govax PL/I User's Manual](PLI-MANUAL.md). The FORTRAN compiler
has a tour of its own, [Inside govax's FORTRAN](FORTRAN-INTERNALS.md). The
two compilers have the same structure, and this tour points to the FORTRAN
tour wherever a mechanism is the same.

> **Status (2026-12-25).** The PL/I program is complete (Phases 119 to
> 137). It includes the whole compiler, PLIGRTL, PCALC, and the extensions
> taken from IBM PL/I. Phase 205 then returned to the optimizer. The tour
> is organized as follows:
>
> - Sections 1 and 2 describe the design.
> - Section 3 describes the source pass.
> - Section 4 follows one program through every pass.
> - Sections 5 to 20 each describe the part of the language and of the
>   run-time library that one phase added. Section 15.6 describes the
>   second round of work on the optimizer (Phase 205).
> - Section 21 describes the round that ran the test corpus on a real VAX.
> - Section 22 is a map of the source.

## Contents

1. [Compiler passes](#1-compiler-passes)
2. [The structure of the compiler](#2-the-structure-of-the-compiler)
3. [Source text and `%INCLUDE`](#3-source-text-and-include)
4. [One program through every pass](#4-one-program-through-every-pass)
5. [Declarations, scope, and storage](#5-declarations-scope-and-storage)
6. [The preprocessor](#6-the-preprocessor)
7. [Arithmetic and packed decimal](#7-arithmetic-and-packed-decimal)
8. [Strings, bits, and pictures](#8-strings-bits-and-pictures)
9. [Blocks, frames, and calls](#9-blocks-frames-and-calls)
10. [Storage classes and based data](#10-storage-classes-and-based-data)
11. [Conditions and ON-units](#11-conditions-and-on-units)
12. [Stream I/O and PLIGRTL files](#12-stream-io-and-pligrtl-files)
13. [Record I/O and ENVIRONMENT](#13-record-io-and-environment)
14. [VMS: modules, services, and `*` extents](#14-vms-modules-services-and--extents)
15. [The optimizer](#15-the-optimizer)
16. [Listings and the debugger](#16-listings-and-the-debugger)
17. [A whole program: PCALC](#17-a-whole-program-pcalc)
18. [Data-directed I/O: GET and PUT DATA](#18-data-directed-io-get-and-put-data)
19. [Errata](#19-errata)
20. [Complex data](#20-complex-data)
21. [Validation on a real VAX](#21-validation-on-a-real-vax)
22. [A map of the source](#22-a-map-of-the-source)

## 1. Compiler passes

A compiler translates a program written for people into one written for a
machine. It does not do this in one step. Instead, it works in
**passes**: each pass reads what the pass before it produced, and hands
on something a little closer to the machine. The govax PL/I compiler has
the following passes:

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

The passes up to and including semantic analysis are the **front end**.
They know PL/I but not the VAX. Lowering and code generation are the
**back end**. They know the VAX, but not the syntax of PL/I. The IR
(intermediate representation) between them is the contract between the
two halves.

## 2. The structure of the compiler

Each pass is a Go package under `internal/pli`, with a `doc.go` file that
explains the pass with an example. The packages are `source`, `prep`,
`lex`, `ast`, `parse`, `sema`, `ir`, `opt`, and `codegen`. The `diag`
package holds the messages, and `internal/pli` itself is the driver that
runs the passes in order.

The compiler knows nothing of the govax machine or its files. The PLI
command (`internal/dclcmd/pli.go`) reads the source, assembles the MACRO
code that the compiler returns, and writes the object file (and, with
`/MACRO`, the MACRO file). As a result, each pass can be tested on
programs held in memory.

The MACRO writer, and the instruction list that the code generator fills
in, are shared with the FORTRAN compiler in `internal/macgen`, because
they know nothing of either language. They handle the column layout and
line length of MACRO source, and the choice between short and long
branches. The MACRO assembler checks branch lengths, but it does not
choose them for you.

PLIGRTL, the run-time library, is MACRO-32 source in `internal/plirtl`.
The govax MACRO assembler and linker build it into a shareable image,
which is built into govax and copied to the system volume, as FTNRTL is
for FORTRAN. A compiled program calls PLIGRTL for work that is too large
to generate in line each time:

- stream I/O
- files
- conversions between strings and numbers
- ON-unit dispatch
- storage areas

Three things make the PL/I back end different from the FORTRAN back end.
Later sections explain each of them:

- **Blocks and frames.** Every PL/I procedure is recursive, and its
  variables are AUTOMATIC by default. Each call has a new set of
  variables, in the stack frame of the call. A procedure nested inside
  another reaches the variables of its parent through a **static link**,
  which is the address of the parent's frame.
- **The VAX business instructions.** PL/I FIXED DECIMAL data is VAX
  packed decimal, computed by instructions such as `ADDP4` and `MULP`.
  PL/I pictures are formatted by `EDITPC`, an instruction designed for
  exactly that purpose.
- **ON-units.** A PL/I statement such as `ON ZERODIVIDE ...` is built on
  VMS condition handlers. A block that contains ON statements has the
  PLIGRTL handler in its frame. When VMS signals a condition, that
  handler finds and runs the right ON-unit.

### Foundations

Phase 119 built the pieces that every later phase depends on:

- **The driver**, `internal/pli` (`compile.go`). `Compile(Options,
  []File) Result` runs one compilation, either of one file or of several
  files that the command joined with `+`. It returns the text of the
  MACRO file and the messages. The history of the driver is as follows:
  - In Phase 119, the driver ran only the source pass. It wrote every
    line that it read as a numbered comment, producing a module that
    MACRO assembled to nothing.
  - Since Phase 120, it runs every pass except the optimizer (the
    preprocessor since Phases 121 and 122). The MACRO file holds the
    code of the program, with each source line as a comment before its
    code.
  - Since Phase 132, each source line comment is placed in the routine
    whose code the line starts, numbered as the listing numbers it, with
    repeat marks (`codegen/source.go`).

  The MACRO file is laid out by the `Writer` and `Code` types of
  `internal/macgen` (since Phase 120), which the FORTRAN code generator
  uses too. The `macgen` package also holds the branch passes that the
  PL/I optimizer shares (section 15).
- **The messages**, `internal/pli/diag`. One table holds the identifier,
  severity, and text of every message (`messages.go`). A `Message`
  prints as `%PLIG-E-NOTIMPL, ...`, with the source line quoted and a
  caret under the column. A `List` collects the messages of a
  compilation and reports whether the compilation failed (that is,
  whether there was an E or F message). It also produces the closing
  `%PLIG-I-SUMMARY` message, which is written only when there was
  something to report.
- **The source pass**, `internal/pli/source` (section 3).
- **The command**, `internal/dclcmd/pli.go`. The command does the
  following:
  - It reads the sources from a volume or from the host.
  - It supplies the compiler with an `Opener` that finds `%INCLUDE`
    files (`pliIncludes`).
  - It writes the outputs. Since Phase 132, the default output is the
    object file, as with the VAX-11 PL/I command. `pliobject.go` hands
    the lines of the compiled program to the govax MACRO assembler
    (`internal/asm`) in memory, with the system macro library
    (`compiledobject.go`, which the FORTRAN command has also shared
    since Phase 138). It then writes the object file with the writer
    that the MACRO command uses (`writeObjectModule`), with the language
    processor header `GOVAX PL/I`.

  Any message from that assembly is a COMPILERBUG, reported before
  anything is written. The `/MACRO` qualifier writes the MACRO file as
  well. An object writer belonging to the compiler would amount to a
  second assembler, because the operands of the code generator are MACRO
  text. The compiler itself never touches a file.

### Building and locating PLIGRTL

PLIGRTL is built the way a VMS programmer would build a shareable image,
but by Go code. As a result, the build is part of `go generate`, and the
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

The `internal/rtlbuild` package performs this build for both run-time
libraries. It receives a `Library` (its name, options file, sources, and
a fixed link time), assembles each module with `internal/asm`, and links
the modules with `internal/link`, as `LINK/SHAREABLE/NOSYSLIB` would. The
image records the govax version of the assembler and the linker that
built it.

The command `go generate ./internal/plirtl` (the `mkplirtl` command)
writes the result to `plirtl.exe`, which is committed and embedded in
govax. The generator first rebuilds the image with the version that the
committed image records. If the result is identical, the committed image
is kept. Otherwise, the new image is stamped with the version in
`cmd/govax/tools/buildver.txt` (`internal/buildver`). A test,
`TestCommittedImage`, builds the image again with the version that it
records and checks that nothing changed, so that the committed image
cannot drift from its sources.

The first module in the image is the **transfer vector**
(`plirtl_vector.mar`). It holds one small entry for each routine, made
up of an entry mask and a jump to the routine. A program linked against
the library calls the entry, never the routine itself. As a result, the
routines can move as the library grows, while every entry stays where it
was. This, together with `GSMATCH=LEQUAL` in the options file, is what
lets a program linked today run with a later version of the library.

The vector holds 90 entries, at offsets 0 to 712. Chapter 14 of
PLI-MANUAL.md lists every entry with its arguments. The entries are
grouped as follows:

| Offsets | Entries | Module | Purpose |
| --- | --- | --- | --- |
| 0, 8 | `PLIG$VERSION`, `PLIG$STOP` | `plirtl_control.mar` | Version; STOP |
| 16 to 32 | `PLIG$PUT_BEGIN` (16), `PLIG$PUT_ITEM` (24), `PLIG$PUT_END` (32) | `plirtl_stream.mar` | The first PUT LIST calls, which a program compiled before files were implemented calls for PUT LIST to SYSPRINT (section 12) |
| 40, 48 | `PLIG$CVT_PF`, `PLIG$CVT_FP` | `plirtl_convert.mar` | Conversions between packed decimal and floating point, for which the VAX has no instruction |
| 56 to 80 | `PLIG$BIT_MOVE` (56), `PLIG$BIT_OP` (64), `PLIG$BIT_CMP` (72), `PLIG$BIT_ANY` (80) | `plirtl_bits.mar` | Operations on bit strings longer than a longword |
| 88 to 128 | `PLIG$CVT_TEXT` (88), `PLIG$CVT_FROM_TEXT` (96), `PLIG$CVT_BITS_TO_L` (104), `PLIG$CVT_L_TO_BITS` (112), `PLIG$CVT_BITS_TEXT` (120), `PLIG$CVT_TEXT_BITS` (128) | `plirtl_convert.mar` | Conversions between numbers, characters, and bits |
| 136 to 152 | `PLIG$PIC_EDIT` (136), `PLIG$PIC_VALUE` (144), `PLIG$PIC_VALID` (152) | `plirtl_picture.mar` | Pictures |
| 160 to 200 | `PLIG$INDEX` (160), `PLIG$SEARCH` (168), `PLIG$VERIFY` (176), `PLIG$COPY` (184), `PLIG$TRANSLATE` (192), `PLIG$TRIM` (200) | `plirtl_string.mar` | String built-in functions |
| 208 | `PLIG$ERROR` | `plirtl_control.mar` | |
| 216, 224 | `PLIG$ALLOCATE`, `PLIG$FREE` | `plirtl_storage.mar` | ALLOCATE and FREE |
| 232 to 280, 296, 304 | `PLIG$ON` (232), `PLIG$REVERT` (240), `PLIG$HANDLER` (248), `PLIG$RESIGNAL` (256), `PLIG$ONCODE` (264), `PLIG$ONFILE` (272), `PLIG$ONKEY` (280), `PLIG$MAIN_HANDLER` (296), `PLIG$FINISH` (304) | `plirtl_condition.mar` | Conditions (section 11) |
| 288 | `PLIG$GOTO` | `plirtl_goto.mar` | Non-local GOTO (section 11) |
| 312 to 328, 352 | `PLIG$IO_BEGIN` (312), `PLIG$IO_PUT` (320), `PLIG$IO_END` (328), `PLIG$IO_GET` (352) | `plirtl_stream.mar` | Stream I/O (section 12) |
| 336, 344 | `PLIG$OPEN`, `PLIG$CLOSE` | `plirtl_file.mar` | Stream I/O (section 12) |
| 360 to 376 | `PLIG$LINENO` (360), `PLIG$PAGENO` (368), `PLIG$SET_PAGENO` (376) | `plirtl_print.mar` | Stream I/O (section 12) |
| 384 to 408 | READ, WRITE, REWRITE, and DELETE | `plirtl_record.mar` | Record I/O (section 13) |
| 416 to 456 | The file-handling built-in subroutines | `plirtl_filebif.mar` | Record I/O (section 13) |
| 464 to 488 | GET DATA and PUT DATA | `plirtl_data.mar`, `plirtl_condition.mar` | Data-directed I/O (section 18) |
| 496, 504 | DATE and TIME | `plirtl_control.mar` | Errata (section 19) |
| 512 to 584 | The IBM string, DATETIME, and CONVERSION built-in functions | `plirtl_string.mar`, `plirtl_control.mar`, `plirtl_condition.mar` | Errata (section 19) |
| 592 to 688 | Complex arithmetic | `plirtl_complex.mar` | Complex data (section 20) |
| 696 to 712 | `PLIG$TRANSLATE_T` (696), `PLIG$SEARCH_T` (704), `PLIG$VERIFY_T` (712) | `plirtl_string.mar` | TRANSLATE, SEARCH, and VERIFY with a table that the compiler built (section 15.6) |

Some routines in one module are called from another module without being
part of the interface; for example, PUT LIST calls `PLIG$$EDIT_NUMBER`.
Such a routine has a global name with two dollar signs, and no vector
entry.

When RUN activates a program, or LINK resolves its symbols, govax looks
for the library where VMS would look, in the following order:

1. the logical name `PLIGRTL`
2. `SYS$SHARE:PLIGRTL.EXE`
3. the host library directory
4. the built-in image

The built-in image is used only if none of the other locations has the
library. That last step is a table, `Images` in `internal/builtinimage`.
Each row holds the name of an image, the symbol prefix that LINK asks
the image about (`PLIG$`), and the bytes of the image. FTNRTL is the
first row of the table, and PLIGRTL is the second. Because the built-in
copy comes last, anyone can change the MACRO sources on the system
volume and run `SYS$SOURCES:BUILDPLIGRTL.COM`, and their own build is
used from then on.

## 3. Source text and `%INCLUDE`

The first pass, `internal/pli/source`, converts a source file into a
single sequence of characters for the passes that follow. It has two
jobs: it removes comments, and it decides what each line end means. The
rules are those of sections 7.2 and 7.4 of the 1983 manual. The
preprocessor, not this pass, brings in the files that `%INCLUDE` names
(see the end of this section).

**Why a separate pass?** A lexer needs to look at characters and decide
"this is a name, this is a number." It does not need to know that the
characters came from a file included by another file, that a comment ran
across two lines, or which column a character was in. The messages that
a compiler writes, however, need exactly that information, to quote the
line that the programmer wrote and to point at the right column. The
source pass therefore hands on a `Text` with two parallel slices:

- `Chars`, the characters.
- `Pos`, the origin of each character: its `Line` (which knows its file
  and line number) and its column.

Any later pass that has the index of a character can report where that
character was written.

**Reading a file as cells.** `newFrame` converts a file into one long
slice of cells. Each cell holds a character and its position, and the
characters of every line are followed by a newline cell. The scanner can
then scan a comment or a string across lines as simply as within one
line, by walking the slice. The main loop (`readFile`) examines each
cell and takes one of three actions:

- `/*` starts a comment.
- An apostrophe starts a string.
- Anything else, including `%` statements, is copied to the `Text`
  unchanged.

**Comments** become one blank, at the position of their `/*`, because a
comment separates tokens (`DECLARE/*COUNTER*/A` declares `A`). The
scanner finds the first `*/` after the `/*`, which is why PL/I comments
do not nest. A comment that runs to the end of the file is reported
there, as `UNCLOSEDCOMMENT`, rather than absorbing a file that is joined
to it with `+`.

**Line ends** become newline characters, which the lexer treats as
blanks. PL/I is free-form, and a statement may span lines. The one
exception is a string constant, which is the only token that may span
lines. Inside a string, the source pass drops the line end, and the
string continues in the first column of the next line. To do that, the
pass has to know where strings start and end, so it scans each one from
an apostrophe to the next lone apostrophe. (Two apostrophes together are
one apostrophe inside the string.) The pass leaves the doubled
apostrophes for the lexer to convert to one.

**`%INCLUDE 'file';`** may appear anywhere, between statements or in the
middle of one, and brings in the text of another file at that point. The
preprocessor carries it out (`internal/pli/prep`, `include.go`), because
an `%INCLUDE` in a branch of `%IF` that is not taken must not be read at
all, and only the preprocessor knows which branches are taken. The
preprocessor therefore drives the reading (`input.go`), as follows:

1. It reads the first file that the command named, through this pass and
   the lexer, and hands out the tokens of that file.
2. At an `%INCLUDE`, it asks its `Opener` for the file. The `Opener`
   that the command supplies looks for a name without a file type as a
   `.PLI` file, in the directory of the including file.
3. It reads the included file the same way, with a depth one greater
   than that of the file that included it, and hands out its tokens.
   It then continues with the rest of the including file.
4. At the end of a file that the command named, it reads the next file
   joined to it by `+`.

At most four levels of `%INCLUDE` are allowed (`MaxIncludeDepth`, the
limit in the manual). A file that cannot be read, or a fifth level,
produces a fatal message (`INCLOPEN`, `INCLDEPTH`), and reading stops.

The following example shows the pass on a small program, SIEVE.PLI:

```pli
SIEVE: PROCEDURE OPTIONS(MAIN);   /* primes
                                     below LIMIT */
%INCLUDE 'LIMITS';
    PUT SKIP LIST('DONE');
END SIEVE;
```

The included file is LIMITS.PLI:

```pli
DECLARE LIMIT FIXED BINARY(31) STATIC INITIAL(100);
```

The `Text` for SIEVE.PLI, written as a Go string, is:

```text
"SIEVE: PROCEDURE OPTIONS(MAIN);    \n%INCLUDE 'LIMITS';\n    PUT SKIP LIST('DONE');\nEND SIEVE;\n"
```

The comment is now one blank. The line end of line 1 went with it,
because it was inside the comment. The `%INCLUDE` statement is still
present, for the preprocessor. LIMITS.PLI is a separate `Text`, read only
when the preprocessor carries out the statement.

Each token remembers its `Text` (`lex.Token.Source`) and the origin of
its first character:

- The `P` of `PROCEDURE` is SIEVE.PLI line 1, column 8.
- The `D` of `DECLARE` is LIMITS.PLI line 1, column 1.
- The `P` of `PUT` is SIEVE.PLI line 4, column 5.

The parser sees `SIEVE : PROCEDURE ... ; DECLARE LIMIT ... ; PUT ...`,
with the `%INCLUDE` removed and the tokens of LIMITS.PLI in its place.

As it hands out the tokens of each file, the preprocessor records the
lines that they came from (`prep.Output.Lines`). Every line is recorded
in the order in which it was read, with the lines of an included file
after the line that included them. Each line knows how deeply its file
is included. The driver writes these lines into the MACRO file as
comments (`;1   1  DECLARE LIMIT ...` for a line included one level
deep), and the listing (section 16) is produced from the same lines.

**The role of the preprocessor.** The other PL/I `%` statements
(`%DECLARE`, `%IF`, `%DO`, `%REPLACE`, and so on) form a small
programming language that runs at compile time and rewrites the text of
the program. That work belongs to the preprocessor, a separate pass
between the lexer and the parser (Decision 5), which section 6
describes.

## 4. One program through every pass

This section follows one small program from its source text to the lines
that it prints, one pass at a time, and shows what each pass produces
from it. The program is the first one in the user's manual, SQUARES.PLI:

```pli
SQUARES: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31);
    DO I = 1 TO 5;
        PUT SKIP LIST(I, I*I);
    END;
END SQUARES;
```

Every display below is real output. The package of each pass holds the
program in its `testdata` directory as `squares.pli`, beside the output
of the pass for it, and the tests of the pass compare the two. After a
deliberate change, `go test ./internal/pli/lex -update` (and the
equivalent command for each pass) rewrites the expected output. Each
pass has a `doc.go` file that explains it at greater length.

When this section was written, the compiler compiled a subset of the
language, chosen so that every pass had something to do:

- one external procedure with `OPTIONS(MAIN)`
- `FIXED BINARY(p)` and `CHARACTER(n)` variables in the frame, with
  `INITIAL`
- assignment
- `+ - * /`, comparisons, and `& | ^`
- `IF`, `DO;`, `DO WHILE`, and `DO i = m TO n BY k`
- `PUT [SKIP] LIST`
- `RETURN`, `STOP`, and `%INCLUDE`

The parser recognized anything else, and semantic analysis reported it
by name as not yet implemented (`%PLIG-E-NOTIMPL, the FLOAT attribute is
not implemented yet`). In this way, the compiler never generates wrong
code for something that it does not know.

### 4.1 Source text

The source pass (section 3) has little to do here, because the program
has no comments and no `%` statements. The pass converts the file into
one `Text`, with its line ends as newline characters, and each character
remembering its line and column.

### 4.2 The lexer: characters into tokens

`internal/pli/lex` reads the `Text` one character at a time and groups
the characters into **tokens**. The first lines of its output for
SQUARES show the line and column, kind, and value of each token:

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

Two things stand out:

- `PROCEDURE`, `DECLARE`, and `FIXED` are plain identifiers. PL/I
  reserves no words. A variable may be named `IF` or `END`, and
  `IF IF = THEN THEN THEN = ELSE;` is a legal statement. The lexer
  therefore cannot know whether a word is a keyword. It leaves that
  decision to the parser, which calls `Token.Is("DECLARE")` only where a
  keyword may appear.
- A number keeps its **precision** and **scale**: its count of digits,
  and the count of digits after the decimal point (`p=2 q=0` for 31). In
  PL/I, the type of a constant comes from how it was written: `31` is
  FIXED DECIMAL(2,0), and `31.0` would be FIXED DECIMAL(3,1).

### 4.3 The parser: tokens into a tree

`internal/pli/parse` is a **recursive-descent** parser. It has one Go
function for each construct, and each function calls the others for the
parts that the construct contains. For example, `do` parses a DO
statement by calling `expression` for its start and limit, and `group`
for the statements up to its END. The parser produces a **syntax tree**
(`internal/pli/ast`). Its dump for SQUARES is:

```text
1:1    PROCEDURE SQUARES OPTIONS(MAIN)
2:5      DECLARE
2:13       I FIXED BINARY(31)
3:5      DO I = 1 TO 5
4:9        PUT SKIP LIST(I, (I * I))
5:5      END
6:1    END SQUARES
```

The indentation shows the shape of the tree: the DO statement owns the
PUT, and the procedure owns the DO. The parentheses around `I * I` are
how the dump shows a node of the tree, an Infix node that holds the
operator and two Name nodes. The program itself had no parentheses.

Because no word is reserved, the parser decides what a statement is from
its shape:

- A statement that begins with a reference followed by `=` or a comma is
  an assignment (`assignmentAhead`).
- Otherwise, the first word of the statement names it.

`DO I = 1 TO 5;` begins with `DO`, followed by `I` rather than `=`, so it
is a DO statement. `DO = 1;` would assign to a variable named DO. Inside
the DO, the expression `1` ends at `TO`, because an identifier cannot
follow an operand in an expression.

The same fact settles `IF (A) = B THEN ...`, which begins like an
assignment to an array named IF. A THEN after an operand, at parenthesis
level 0, cannot be part of the expression of an assignment, so the
statement is an IF (`thenAfterOperand`). `IF(1) = 2;` and
`IF(1) = THEN;` remain assignments.

The tree records only what was written, never what it means. `I` is a
Name. Whether it is a variable, and of what type, is a question for the
next pass. `FIXED BINARY(31)` is kept as two words with an argument; it
is not yet a type.

### 4.4 Semantic analysis: names and types

`internal/pli/sema` assigns the tree its meaning. Its dump of SQUARES
is:

```text
1:1    PROCEDURE SQUARES OPTIONS(MAIN) frame 4
2:13     I  FIXED BINARY(31)  at -4
3:5      DO I = 1:BIN(5) TO 5:BIN(5)
4:9        PUT SKIP(1) LIST(I, (I * I):BIN(31))
5:5      END
6:1    END SQUARES
```

Each line of the dump shows a rule of the language being applied:

- **The symbol table.** The procedure is a **block**, and a block has a
  table of the names declared in it. A DECLARE statement applies to its
  whole block, wherever it appears, so sema reads every DECLARE first and
  then the other statements. `I` is a `Symbol` of type FIXED BINARY(31),
  AUTOMATIC (the default), so it lives in the stack frame of the
  procedure: at -4, four bytes below the frame pointer FP. The frame is
  4 bytes so far. If the program had used a name that it never declared,
  sema would have declared it FIXED BINARY(31) where it was first used,
  with a warning (`%PLIG-W-IMPLICIT`), as the default rule in the manual
  specifies.
- **Converted constants.** The integer constants `1` and `5` are FIXED
  DECIMAL(1), as the lexer saw them. Where a decimal constant meets a
  binary value (here, the start and limit of a controlled DO for a binary
  variable), sema converts the constant at compile time, so that the
  later passes see only binary arithmetic. A decimal precision p converts
  to the binary precision 1+⌈3.32·p⌉, so DECIMAL(1) becomes BINARY(5),
  and the dump shows `1:BIN(5)`.
- **Derived precision.** `I*I` is an operation, and its type is derived
  from the types of its operands. It is BINARY, because they are, with a
  precision of 1+p₁+p₂ for a product, never more than 31. That is
  1+31+31, so the result is 31: `(I * I):BIN(31)`. The VAX manuals do not
  state this rule. It is the IBM RULES(ANS) rule, chosen by the Phase 120
  survey. It affects what the program prints, because PUT LIST writes a
  value in a width set by the precision of its type, not by the value
  itself.
- **The SKIP count.** `SKIP` alone is `SKIP(1)`.

When something is wrong, sema reports it once, where it occurs, and marks
the expression as "broken". Every rule skips a broken expression
silently, so one mistake deep in an expression produces one message, not
one for every operation around it.

### 4.5 Lowering: the IR

After sema, the program still reads like PL/I: a DO owns its statements,
and a PUT holds a list. `internal/pli/ir` converts it into a form that
writes down every step, the **intermediate representation**:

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

A **static** is storage outside every frame. Here it is the **file
block** for SYSPRINT, which the program names but does not declare
(section 12). The file block is a program section of its own, named for
the file, and it contains the name of the file.

A **routine** is a block of the program; here there is only one. Its
frame holds the following **slots**:

- `I`, where sema placed it.
- `$ONTABLE`, the ON-unit table that every main procedure has
  (section 11).
- Three temporaries that lowering added beneath them.

The constant data of the routine are **datums**, which go in read-only
storage. Each datum is generated once, regardless of how many statements
use it.

The code consists of **basic blocks**, B1 to B4. A basic block is a run
of statements with no jumps into its middle, and each one ends with a
**terminator** that specifies where control goes next (`jump`, `branch`,
`return`). This is where the rules of PL/I become explicit:

- **The DO loop.** The manual (section 14.1.4) defines a controlled DO
  by an expansion: evaluate the start, limit, and step once; set the
  variable; test it before each iteration; and add the step after each
  iteration. Lowering writes out that expansion. B1 sets `I` to 1, B2
  tests it against 5, B3 is the body ending with `I = I + 1`, and B4
  follows the loop. A limit that is not a constant would be computed
  once into a slot of its own and held until the loop ends, so that
  changing the variables that it was computed from does not change it.
- **PUT LIST.** PLIGRTL does the work of PUT, so the statement becomes
  a series of calls:
  1. `PLIG$IO_BEGIN`, with the **state** of the statement ($T1, 96
     bytes of the frame in which the library keeps its place), its
     control bits (19: PUT, LIST, SKIP), the file block, and the SKIP
     count.
  2. `PLIG$IO_PUT`, once for each item.
  3. `PLIG$IO_END`.

  Each item is passed by a **descriptor**, which is how the VAX calling
  standard passes a value together with its type. Here the descriptor
  is class SD (scaled decimal), data type L (longword), 31 digits. The
  digits are the precision, which tells the library how wide to make the
  item. `I` lives in the frame and so has no fixed address. Its
  descriptor is therefore built in the frame ($D1) at each use: a
  prototype ($K1) is copied in, and then the address of `I` is stored in
  it. `I*I` is first computed into a temporary ($T2) and then described
  the same way.
- **The handler.** `sethandler` places the condition handler of the main
  procedure in the frame, and the ON-unit table is set to empty
  (section 11).
- **The end of the procedure** returns 1, SS$_NORMAL, to the caller of
  the main procedure, which ends the image successfully.

The `; line n` entries mark where the code of each PL/I statement
begins, and the code generator writes the source lines there. Values are
trees (`mul(I.L, I.L)`), not one operation per line, because VAX
instructions take their operands directly from memory, and the code
generator needs to see which operands it can name in place. The `.L`
suffix marks a value as a longword. Every FIXED BINARY operation is done
in longwords: a byte or word variable is converted as it is read, and the
result is converted back as it is stored.

`ir.Check` verifies every routine that lowering produces: every block
ends with a terminator, every slot is inside the frame, and every operand
has the right width. A failure stops the compilation with `COMPILERBUG`
rather than generating wrong code.

### 4.6 The code generator: MACRO-32

`internal/pli/codegen` chooses the VAX instructions and lays them out as
a MACRO-32 file through `internal/macgen`, which the FORTRAN compiler
also uses. After the header that the driver writes, SQUARES.MAR is:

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

The file reads as follows, from the top:

- **The storage map** is a comment table of the frame, followed by a
  definition of each slot as a symbol whose value is its displacement
  from FP. The code can then refer to `SQUARES.I(FP)`, which reads better
  than `-8(FP)`, and a person using the debugger can examine `SQUARES.I`.
  Every name that the routine owns is the name of the routine, a period,
  and the name of the item, so the variables named `I` in two procedures
  never clash.
- **The file block** is a program section of its own, named SYSPRINT.
  It is overlaid (OVR) and global (GBL), so that every module that names
  SYSPRINT shares one block, in the same way that FORTRAN COMMON blocks
  are shared. The block holds the following:
  - the address of the control block (0 until the file is opened)
  - the attributes and ENVIRONMENT options of the file (none declared)
  - the name of the file, for messages and for opening it (section 12)
- **The constant data** go in `$PDATA`, a read-only psect. The prototype
  descriptor has address 0, which is filled in at each use.
- **The entry.** `.ENTRY` makes SQUARES a procedure that CALLS can call.
  The entry has an **entry mask**, which lists the registers that the
  procedure changes and that its caller expects to be preserved (none
  here). The mask also sets the IV and DV bits, which make integer and
  decimal overflow trap. The VAX `CALLS` instruction builds the top of
  the frame, saving FP, AP, and the return PC. The compiler's
  `SUBL2 #120,SP` then makes room below it for the 120 bytes of slots.
  A main procedure next places its condition handler,
  `PLIG$MAIN_HANDLER`, in the first longword of the frame, where VMS
  looks for one, and sets the count of its ON-unit table, at -4(FP), to
  0 (section 11). At its END, it calls `PLIG$FINISH` before it returns.
- **Each basic block** becomes its instructions, with a label only where
  something jumps to it. In B2, `branch le(I.L, 5.L) B3 B4` becomes a
  CMPL instruction and a branch. A conditional branch on the VAX reaches
  only 127 bytes, and MACRO does not lengthen a branch that is out of
  range. The compiler therefore always branches around a BRW, which
  reaches anywhere: `BLEQ` to the body when `I` ≤ 5, and otherwise `BRW`
  past the loop. This is correct at any distance. The Phase 131
  optimizer replaces it with a single branch where one is in range.
- **Operands in place.** The VAX takes operands directly from memory, so
  computing `I*I` into $T2 is one instruction, `MULL3 I,I,$T2`, and
  `I = I + 1` is `ADDL2 #1,I`. Registers hold only the results of
  operations whose results are not stored immediately. For a larger
  expression, the code generator chooses among registers R0 to R5 by the
  Sethi-Ullman rule: compute first the operand that needs more
  registers, so that its value, in one register, is held while the other
  operand is computed.
- **Calls.** The arguments are pushed in reverse order (`PUSHL` for a
  value, and `PUSHAB` for an address: that of the state, the file block,
  or the descriptor), followed by `CALLS #n` with the argument count.
  `G^` indicates that the routine is in another image, PLIGRTL, whose
  address LINK and the image activator fill in.
- **The source lines** are comments, each with its line number, placed
  before the code of the first statement on that line. The code and the
  PL/I source that it came from are therefore side by side.
- **`.END SQUARES`** names the main procedure, where RUN starts the
  image.

The instructions are first generated as a `macgen.Code` list, which is
checked for errors (such as a label defined twice, or a branch to a label
that does not exist) before it is written. A fault is again reported as
a `COMPILERBUG`.

### 4.7 Assembling, linking, and running

From this point on, the program is a MACRO program like any other. MACRO
assembles SQUARES.MAR into SQUARES.OBJ with no messages. LINK finds
`PLIG$IO_BEGIN`, `PLIG$IO_PUT`, and `PLIG$IO_END` among the universal
symbols of PLIGRTL (section 2), and creates SQUARES.EXE, which names
PLIGRTL as a shareable image that it needs. RUN maps both images and
calls SQUARES:

```text
$ RUN SQUARES
             1               1
             2               4
             3               9
             4              16
             5              25
```

PLIGRTL produces the layout of the output, in `plirtl_file.mar` and
`plirtl_stream.mar` (section 12 describes it in full):

- **SYSPRINT.** The first call to `PLIG$IO_BEGIN` finds that the
  control block address in the SYSPRINT file block is still 0, so it
  opens the file, as PL/I opens any file that a PUT names when the file
  is not open. It opens the file as STREAM OUTPUT PRINT, by `$CREATE` of
  the logical name SYSPRINT, or of SYS$OUTPUT. Its records are written
  with FORTRAN carriage control, because SYS$OUTPUT is a terminal. The
  call also declares an exit handler, which writes the last line and
  closes every file whenever and however the image ends.
- **SKIP.** `PLIG$IO_BEGIN` writes the line begun so far, if any, and
  begins a new one. The SKIP of the first PUT finds no line begun, so
  the output starts on line 1 with no blank line before it.
- **Each item.** `PLIG$IO_PUT` reads the descriptor. For a FIXED
  BINARY(31) value, it converts the longword to 31 packed decimal digits
  (`CVTLP`). It then uses `EDITPC`, the VAX instruction for formatting
  numbers, to write them as 34 characters, with leading zeros blank and
  a minus sign floated against the first digit. The PL/I rule (section
  A.3.1.1 of the 1983 manual) converts a FIXED BINARY(31) value to a
  FIXED DECIMAL(11) value, which occupies p+3 characters, so the item is
  the last 14 characters of the field. `I` and `I*I` are both 14
  characters wide, regardless of their values.
- **Tab stops.** The first item of a line starts in column 1. Each later
  item starts at the next tab stop (columns 1, 9, 17, ...) that is at
  least one blank past the previous item. The first item ends in column
  14, so the second starts in column 17 and ends in column 30.
- **The end.** The RET of the procedure returns SS$_NORMAL to the caller
  of the image, which ends the image, and the exit handler writes the
  fifth line.

Chapter 14 of the user's manual describes each of these rules, and the
choices made where the VAX manuals are silent. Part A of
`docs/planning/PHASE-120 - PLI first light.md` explains the reasoning. The
programs in `testdata/pli` (`TestPLIPrograms`) run the whole pipeline on
every form of the subset, and check what each program prints.

## 5. Declarations, scope, and storage

The Phase 120 compiler knew two types and one storage class, so a
declaration was simply a type and a frame slot. A real PL/I declaration
specifies far more:

- a type, with a precision or a length
- dimensions
- members
- where the variable lives
- which other blocks may see it
- its initial values

This section describes how Phase 121 converts declarations into storage,
in the order in which sema does the work. The example program is
GRADES.PLI, from the user's manual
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

### 5.1 `%REPLACE`: substitution before parsing

`%REPLACE STUDENTS BY 3;` is a preprocessor statement, but a simple one.
From that point on, the identifier `STUDENTS` is the constant 3. govax
performs the replacement on tokens, in the pass `internal/pli/prep`
(`Process`), between the lexer and the parser. The pass removes the
statement from the token stream, and puts a copy of the constant's token
wherever the identifier token for the name appears later. The copy has
the following properties:

- It keeps the position of the *use*, so a message about it points at
  `STUDENTS` in the DECLARE, not at the `%REPLACE`.
- It records where its value came from (`lex.Token.Origin`), which the
  token dump shows.
- A signed value is put in parentheses, so that after
  `%REPLACE LOW BY -5;`, `LOW ** 2` is the square of -5.

Because replacement works on tokens rather than text, a replaced name
inside a string or a comment stays as it is, without any special rule.
The rest of the preprocessor (`%IF`, `%DO`, and compile-time procedures)
runs at the same point (section 6).

### 5.2 Attribute sets as structs

The parser keeps a declaration as written: the name, its level and
bounds, and its attribute words in order (`FIXED`, `BINARY`, `(15)`,
`INITIAL`, `(...)`). The first job of sema is to convert the words into
one answer for each question: what are the data type, the precision, the
storage class, and the scope? That answer is an `Attributes` struct
(`sema/attrs.go`), with a field for each question, rather than a list of
words. A list would leave every later pass asking "is STATIC in here
anywhere?". A struct asks once, while reading, and can detect when two
words answer the same question differently.

The words come from one table, `attributeWords`, with a row for each
attribute in Table 7-3 of the 1983 manual and every spelling that the
table lists (`BINARY`, `BIN`). Each row specifies the following:

- which field the word fills
- what may follow it (a precision in parentheses, a reference, or
  nothing)
- how it records its value

`mergeAttributes` walks the words and fills in fields from the table. A
field filled twice is reported as `ATTRTWICE` if the same word filled it
both times, or as `ATTRCONFLICT`, naming both words, if different words
filled it (`FIXED FLOAT`: both answer "fixed or floating?"). A test,
`TestEveryAttributeWord`, checks the table against Table 7-3, so that no
word can be forgotten.

**Factored declarations**, such as `(SUM, RUNS STATIC) FIXED
INITIAL(0)`, are expanded by sema, not by the parser (`expand` in
`decl.go`). Each name receives its own words first (`RUNS` receives
`STATIC`), and then the words of each enclosing list, from the inside
out, in the order that section 11.1.3 of the manual specifies. After
that, nothing downstream knows that the declaration was factored. The
dump from the parser still shows it as written.

### 5.3 Completing an attribute set: defaults and conflicts

`FIXED` alone is a whole data type: Table 8-1 specifies that it means
FIXED BINARY(31,0). Every later pass needs the complete answer, and if
each pass applied the defaults itself, the passes would drift apart. A
set is therefore **completed** once, in sema (`sema/complete.go`), and
every later pass reads the completed copy (`Symbol.Attributes`). The set
as merged stays in `Symbol.Declared`. Completion has two steps:

1. **Conflicts.** `attrRules` is a table of the rules in the manual, and
   each row cites its section. The rules are of two kinds:
   - words that cannot go together (EXTERNAL with AUTOMATIC, INITIAL
     with ENTRY, and so on)
   - words that require another word (VARYING requires CHARACTER, and
     RETURNS requires ENTRY)

   A parameter, and the descriptor of a parameter, are pseudo-words in
   the table, so "a parameter cannot be STATIC" is a row like any other.
   A broken rule is reported as `ATTRCONFLICT`, `ATTRNEEDS`, or
   `ATTRNOTHERE`.
2. **Defaults.** The `complete` function, whose comment is Table 8-1,
   applies the following defaults:
   - It fills in the scale and the base.
   - It defaults the precision, or checks it against its range.
   - It assigns a string a length of 1.
   - It completes a declaration that has no data type as FIXED
     BINARY(31), with a warning.
   - It assigns the storage class: AUTOMATIC, or STATIC for EXTERNAL,
     GLOBALDEF, GLOBALREF, and for declarations outside every procedure.
   - It assigns the scope.

A set found to be wrong at either step is returned as written, marked
`Broken`, and never half completed. Later uses of the name report
nothing more about it. Extents and bounds are folded at this point too:
`CHARACTER(2*5)` becomes 10, and `SCORE(0:TESTS-1)`, once prep has
converted it to `(0:3-1)`, becomes `(0:2)`. A bound that the program
computes is kept as an expression and marked as a run-time extent. Only
AUTOMATIC variables may have run-time extents, and Phase 125 generates
the code for them.

### 5.4 Blocks and name lookup

A PL/I program is a tree of blocks: the procedures and BEGIN blocks, each
inside another. Sema builds the whole tree first (`buildBlock`), and
reads the declarations of every block before any statement, because PL/I
allows a name to be used before the DECLARE that declares it. Around the
external procedures is one more block, the **file block**
(`Program.File`), which holds the declarations written outside every
procedure, such as CLASS.

`Block.Find` (`sema/tree.go`) looks up a name. It searches the block
where the name is used, then its parent, and so on outward, and the first
declaration found wins. That one loop is the whole of the PL/I scope
rule: an inner declaration hides an outer one because the inner block is
searched first. A name found nowhere is declared on the spot as FIXED
BINARY(31), in the block of its external procedure, with a warning. Some
names are declared by their use:

- a label
- the name of a procedure
- `SYSPRINT` in a FILE option
- a built-in function given arguments

EXTERNAL names are also kept in a table for the whole compilation
(`analyzer.externals`), because an EXTERNAL name is one object, however
many blocks declare it. Once the sets are complete, `agreeExternals`
compares each later declaration with the first, using a key made from
what must agree: the data type, dimensions, extents, and members, but
never the storage class.

### 5.5 Arrays: strides and a virtual origin

The elements of an array are stored one after another, with the
rightmost subscript varying fastest (row-major order). For
`A(l₁:u₁, l₂:u₂)`, with elements s bytes long, the **strides** specify
how far apart neighboring elements are: s for the last subscript, and
s·(u₂−l₂+1) for the first. The element `A(i, j)` is then at

    base + (i − l₁)·stride₁ + (j − l₂)·stride₂

which rearranges to

    (base − l₁·stride₁ − l₂·stride₂) + i·stride₁ + j·stride₂

The part in parentheses does not depend on the subscripts. It is the
address where `A(0, 0)` would be, whether or not the array has such an
element, and it is called the **virtual origin**. `newArray`
(`sema/arrays.go`) computes the strides, the offset of the origin from
the start of the array, and the element count, once, into
`Symbol.Array`. Every element address is then the origin plus a sum of
products, with no subtractions at run time.

The VAX performs the last step in a single operand. Its **indexed
mode**, `base[Rn]`, adds Rn times the size of the operand to the base.
For an array of words, therefore, the compiler computes the element
number (counted from the origin) into R0 and writes:

```text
        MOVW    #5,ARRAYS.A-2(FP)[R0]
```

Here, `-2` is the offset of the origin (the lower bound of A is 1, so the
origin is one word before the first element), and `[R0]` multiplies by 2
for a word. The IR expresses this with a `Mem` that has an `Index` (the
element number) and a `Scale` (the size of the element). Constant
subscripts are folded into the offset at compile time (`elemMem`).

### 5.6 Structures: a tree, then a layout

Level numbers describe a tree in a flat list. In CLASS, `1 CLASS`,
`2 NAME`, and `2 SCORE` mean that NAME and SCORE are children of CLASS.
Sema reads a DECLARE one name at a time (`declOne`), with a stack of open
structures. Each name with a higher level number becomes a member of the
nearest open name with a lower one. Every name in a structure is a
`Symbol` with a `Member` (`sema/structures.go`), which records the
following:

- its major structure
- its parent
- its children
- once the structure is laid out, its offset

**LIKE** waits until the declarations of every block have been read
(`expandLikes`), because `DECLARE 1 BEST LIKE TOTALS` may come before
TOTALS. BEST then receives new symbols, which are copies of the members
of TOTALS with copies of their attribute sets, and it is completed like
any other structure. Copying the sets also copies the INITIAL lists, as
the manual specifies (LIKE copies "the member declarations").

**Layout** (`layoutStructure`) is done in *bits*, because a BIT member
is packed at the next free bit. The layout follows these rules:

- Each member starts where the previous one ended, with no padding. This
  is the govax reading of the manuals (PLI-MANUAL.md section 17).
- The members of a union all start at the start of the union.
- The size of the structure is the point where the last member ended,
  rounded up to a byte.

An element of CLASS is the 5 bytes of NAME followed by the 3 words of
SCORE, 11 bytes in all, and the storage map shows it:

```text
;   CLASS     (1:3) structure of 11 bytes  STATIC in $DATA  $$FILE.CLASS
;     .NAME   CHARACTER(5)                 +0
;     .SCORE  (0:2) FIXED BINARY(15)       +5
```

**Inherited dimensions.** CLASS has 3 elements, so SCORE, inside it, is
a 3-by-3 array. The dimension of the structure comes first, with the
stride of the structure (11 bytes), and then the dimension of SCORE
itself (2 bytes). The `Array` of SCORE holds both, and an element is
found by the same arithmetic as for any array. Its elements, however,
are not evenly spaced in whole words (the stride 11 is not a multiple
of 2), so the element number cannot use the indexed mode for a word.
Instead, the index counts bytes (`Scale` 1), and `SCORE(I, J)` becomes:

```text
        MULL3   GRADES.I(FP),#11,R0
        MULL3   GRADES.J(FP),#2,R1
        ADDL2   R1,R0
        MOVAB   $$FILE.CLASS-6[R0],R0
        CVTWL   (R0),R0
```

This code computes the address of the virtual position of
`SCORE(0, 0)`, which is `CLASS+5−11`, plus 11·I + 2·J. It then reads the
word and widens it to a longword for the addition.

**References.** `TOTALS.POINTS`, `POINTS`, and `CLASS(I).SCORE(J)` are
all member references. `flatten` (`sema/refs.go`) converts a reference
into its list of names, with the subscripts wherever they were written.
`Block.Resolve` then searches outward, block by block, for the names that
could match it: names in that order, possibly with intermediate names
omitted. A complete qualification wins over partial ones, and if two
candidates remain, the reference is reported as `AMBIGUOUS`. Subscripts
are gathered in order across the names, so `CLASS(I).SCORE(J)` and
`SCORE(I, J)` are the same element.

A **whole structure** that is assigned a scalar (`TOTALS = 0;`) or
written by PUT LIST is walked member by member (`eachScalar`): a loop for
each dimension, and then each base member at its offset. When it is
assigned another structure of the same shape, the assignment is a single
move of its bytes.

### 5.7 INITIAL: entry code or data

Each INITIAL list is read into `InitItem` values (`sema/initial.go`).
Its iteration factors are multiplied out when they are constants, and
each value is converted to the type of the variable. What happens next
depends on where the variable lives.

An **AUTOMATIC** variable is new at each call, so its values must be
stored at each call. Lowering writes them as code at the entry of the
block (`ir/lowerinitial.go`): a store for one element, and a loop for a
run of elements. `SUM ... INITIAL(0)` is the `CLRL GRADES.SUM(FP)` after
the `.ENTRY`.

A **STATIC** variable exists once, for the whole run, so its values are
simply bytes in the image, written as data in the MACRO file. Lowering
converts each STATIC variable into a `Static` (`ir/statics.go`), with its
values as `Piece` values at their offsets (`initialPieces`), element by
element in row-major order and member by member. The code generator
writes them (`codegen/statics.go`), with a run of equal values as one
directive:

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

This is why the values of a STATIC variable must be constants: the
compiler computes them, not the program.

### 5.8 Storage locations of variables

The last thing that sema decides is the **home** of each variable
(`Symbol.Home`, `sema/storage.go`), based on its completed storage class
and scope. The code generator converts each home into a location that an
operand can name:

| Home | Where | The MACRO operand |
| --- | --- | --- |
| the frame (AUTOMATIC) | below FP, in the block's frame | `GRADES.SUM(FP)` |
| STATIC INTERNAL | `$DATA` | `GRADES.RUNS` |
| STATIC READONLY | `$PDATA` | `GRADES.NAME` |
| outside every procedure | `$DATA` | `$$FILE.CLASS` |
| EXTERNAL | an overlaid section of its own name | `TABLE.$BASE` |
| GLOBALDEF | `$DATA`, `$PDATA`, or a named section, with `NAME::` | `G^NAME` |
| GLOBALREF | another module | `G^NAME` |
| VALUE | no storage: a symbol's value | `#NAME` |

The program sections follow Table 18-2 of the User's Guide, because a
program can see them:

- **EXTERNAL.** The section of an EXTERNAL variable is named for it and
  overlaid (OVR, GBL), so every module that declares the variable shares
  one copy, in the same way that a FORTRAN COMMON block is shared. A
  FORTRAN COMMON block of the same name is the same storage. Its symbol,
  `TABLE.$BASE`, is local, because what the modules share is the
  section, not a symbol.
- **GLOBALDEF.** A GLOBALDEF variable is a global symbol, which LINK
  resolves for the modules that declare it GLOBALREF.
- **VALUE.** A VALUE variable has no storage at all. Its value *is* the
  value of a global symbol, fixed at link time, so reading it is the
  immediate operand `#LIMIT`. `SS$_NORMAL` can be declared GLOBALREF
  VALUE and read the same way.

Members never have symbols of their own. A member is the location of its
structure plus its offset (`GRADES.TOTALS+4(FP)` for TOTALS.COUNT), and
the storage map lists the offsets.

### 5.9 Status at the end of the phase

At the end of Phase 121, every declaration in the 1983 manual was read,
completed, and checked, and every variable of the subset types (FIXED
BINARY and CHARACTER) had storage in every storage class with constant
extents. Whatever remained `NOTIMPL` waited for the phase that generated
code for it:

- the other data types (Phases 123, 124, and 126)
- nested procedures and BEGIN blocks, parameters, and run-time extents
  (Phase 125)
- BASED, CONTROLLED, and DEFINED storage (Phase 126)

Their declarations already had complete attribute sets, so those phases
added code, never defaults. Part A of
`docs/planning/PHASE-121 - PLI front end.md` has the survey behind each
rule, and its progress log records what each subtask found.

## 6. The preprocessor

PL/I contains a second language. Statements that start with `%` run
while the program compiles, not when it runs. They declare variables of
their own, compute with them, test them, loop by calling procedures, and
write program text. The compiler proper never sees these statements; it
sees only what they leave behind. This section describes how govax runs
that language, in `internal/pli/prep`. Chapter 4 of PLI-MANUAL.md covers
the user's side, and the `doc.go` file of the package states the rules
statement by statement.

A preprocessor is an **interpreter**: a program that runs another
program by reading it, rather than by translating it to machine code.
The govax preprocessor is a small one, about the size of the parser, and
most of its ideas are the ones that any interpreter needs:

- a way to read the program
- values and expressions
- statements that change what runs next
- procedures with their own variables
- errors that stop one statement without stopping everything

Two things make it unusual:

- Its "program" is threaded through the text of another program, so it
  must know at every token whether it is reading its own statements or
  text that it passes on.
- It can write text, so the text that it reads may be text that it
  wrote.

### 6.1 Tokens rather than text

The 1983 manual describes the preprocessor as rewriting the *text* of
the program, and some PL/I compilers do work on characters: a value is
pasted into the line, and the line is read again. govax works on
**tokens** (Decision 5 of PHASE-119). The lexer has already divided the
text into names, numbers, strings, and punctuation. The preprocessor
reads those tokens, runs the `%` statements, and hands the rest to the
parser.

Tokens make three things simple:

- A name inside a string or a comment is never replaced, without any
  special rule, because a string is one token and a comment is gone.
- A `%` statement and the program agree on what a token is, because one
  lexer produced both.
- A message can point at the right place, because every token knows
  where it was written.

The cost is that a value cannot be joined to its neighbors (as in the
IBM form `A%;C`, which produces `AB C` from `A` and a value `B`). No
VAX-11 PL/I program needed this.

When the preprocessor puts a value into the text of the program, it
converts the value into tokens in the same way that a file becomes
tokens. It hands the characters of the value to the source pass and the
lexer as a small file of its own (`valueTokens`). Anything that cannot
stand alone in that file (an unclosed string or comment, or a `%`) is an
error, `PREPVALUE`, rather than something that runs into the surrounding
text.

### 6.2 Input and the stack of files

The preprocessor reads the compilation itself (`input.go`), one token at
a time, through `next`. The `input` is a stack of **frames**, one for
each file being read. At the bottom are the files that the PLI command
named, in turn, and on top of them is each file that an `%INCLUDE`
opened. A file is read, through the source pass and the lexer, only
when the preprocessor reaches it, so an `%INCLUDE` in a branch of `%IF`
that is not taken never opens its file. When the top file runs out, its
frame is popped, and reading continues in the file that included it.

Sometimes the preprocessor reads a token that it does not want yet (for
example, to see whether `%ELSE` follows an action). `unread` puts tokens
back, and `next` hands them out again first. This is the usual way for a
hand-written reader to look ahead, and the parser does the same.

As tokens are handed out, the input records the lines that they came
from, in the order read (`Output.Lines`). It also records how the tokens
of each line were used (`Output.Marks`): used, skipped, part of the
definition of a procedure, or included. The code generator writes the
lines into the MACRO file as comments, and the listing (section 16)
prints the marks that Table 3-2 of the manual describes.

### 6.3 Statement execution

The main loop, `run`, reads a token and handles it as follows:

- If the token is not `%`, it is program text. It goes to `expand`
  (section 6.5), which replaces it if it is an active name, and then on
  to the parser.
- If the token is `%`, the statement after it is **executed**.
  `statement` reads its first words, and `obey` decides what kind of
  statement it is. It decides by shape first (a name followed by `=` is
  an assignment, and a name followed by `:` is a label, regardless of
  the name), and then by keyword, from Table 20-1.

Each kind of statement has a function: `declareStatement`, `assignment`,
`ifStatement`, `doStatement`, `gotoStatement`, `activateStatement`,
`includeStatement`, `procedureStatement`, `userDiagnostic`, and
`listingControl`.

A statement can fail partway through, for example because of a variable
that was never declared, a division by zero, or a string where a number
was needed. The message is written and the statement does nothing at
all, but the compilation continues with the next statement. In Go, this
is a panic of a private type, `failed`. The `fail` function raises it
wherever the problem is found, and `guarded` recovers it around the
statement. The functions in between need no error returns, which keeps
the expression evaluator readable, even at eight levels deep. (The
FORTRAN parser does the same with its `bailout`.)

### 6.4 Values and expressions

A preprocessor value has one of three types:

- FIXED (FIXED DECIMAL(10,0))
- CHARACTER (up to 255 characters)
- BIT (up to 31 bits)

`value.go` keeps a value as a small struct, holding its kind and either
an `int64` or a Go string (a bit string is a string of `0` and `1`). It
also implements the conversions between the types from Appendix A:

- FIXED to CHARACTER produces 13 characters, right-justified.
- CHARACTER to FIXED must read as a number, or it raises the CONVERSION
  condition.
- BIT to FIXED produces the binary value of the bits.

An expression is "any valid PL/I expression", so the preprocessor does
not parse expressions itself. It hands the tokens to the expression
grammar of the parser (`parse.Expression`), and receives the same tree
that the compiler would build. `eval.go` walks that tree, computing
values where the compiler would generate code:

- A `Name` is the value of a variable (or the constant of a `%REPLACE`
  name).
- An `Infix` applies its operator.
- An `Apply` calls a built-in function (`builtins.go`, one table row for
  each function in Table 20-2) or a preprocessor procedure.

Arithmetic is decimal, with ten digits, and checked: a value past
9,999,999,999 raises FIXEDOVERFLOW.

Assignment converts the value to the type of the variable and truncates
it to fit, with a warning (`PREPTRUNC`). Variables live in a `scope`, a
map from name to `variable`. A `variable` records its type, its value,
whether it is active, whether it is RESCAN, and where it was declared.
There is one scope for the compilation, and one for each procedure call.

### 6.5 Replacement and token origins

`expand` is what makes the preprocessor more than a calculator. Given an
identifier from the program text, it asks whether the identifier is a
`%REPLACE` name, or an active variable or procedure. If so, the token is
replaced by the tokens of the value. The tokens of a RESCAN value go
through `expand` again (a value may name another active variable), so
replacement is recursive. The recursion stops at 50 levels with
`PREPDEPTH`, because a value that names its own variable would otherwise
never end.

A replaced token needs a position, for messages. Every token that the
preprocessor generates is placed at the position of the name that it
replaced (`placed`), so a message about it quotes the line that the
programmer wrote. The token also records how it was generated, in a
chain of `lex.Origin` values:

- what generated it (a `%REPLACE`, a variable, or a procedure)
- which name
- where that generator was declared
- the origin of the name that it replaced, back to the programmer's
  original

The following are the tokens of PPFIB as the parser receives them (the
golden file `testdata/procedures.tokens`, showing line:column, kind,
text, and origin):

```text
12:1   identifier   PUT
12:5   identifier   SKIP
12:10  identifier   LIST
12:14  (
12:15  number       89  p=2 q=0  (variable Y at 4:10)
12:16  )
12:17  ;
```

The program contained `PUT SKIP LIST(Y);`. The parser receives the
number 89 where `Y` was, with a note that the variable `Y`, declared at
line 4, column 10, put it there. The `%Y = F(10);` statement above it,
and the whole of the procedure F, are gone.

### 6.6 Control flow: skipping text

`%IF test %THEN action %ELSE action` must run one action and not the
other, and `%GOTO` must skip text. Skipping is harder than it sounds,
because the skipped text is a mixture of program text and `%`
statements, and its structure still matters:

- The `%END` of a skipped `%DO` group must not end the group that
  contains the skip.
- The `%ELSE` of a skipped `%IF` belongs to that `%IF`, not to an outer
  one.

Skipping is therefore done by a **passer** (`control.go`), a reader that
follows only the structure. It reads the following constructs:

- a `%DO` group to its `%END`, counting nested groups
- an `%IF` with its actions and its own `%ELSE`
- the whole definition of a procedure
- labels

The passer executes nothing, hands no text on, and reads no `%INCLUDE`.
Its lines are still recorded, marked as skipped.

The `%ELSE` problem arises once more, after a `%THEN` action that is
taken and is a group. Its `%ELSE` comes after the `%END` of the group,
which may be far ahead, past program text. The open group remembers how
many `%ELSE` clauses it owes (`group.elses`), and its `%END` skips them
when it arrives.

`%GOTO` goes only forward (section 20.2.3.11 of the manual), and is a
passer looking for its label. This keeps the preprocessor simple: it
never has to go back, so it never keeps text that it has handed on. The
cost falls on the programmer, who must write a loop as recursion
(section 6.7).

### 6.7 Procedures: an interpreter inside the interpreter

A `%PROCEDURE` definition runs nothing. `procedureStatement` reads the
header and stores the tokens of the body, up to the `END` that ends no
group inside it. A call (`call`) then runs those tokens with the same
machinery as the file:

1. The input of the preprocessor is swapped for a `tokenInput` over the
   body.
2. A new `scope` holds the parameters and the variables of the body.
3. The statement loop runs until `RETURN`.

`RETURN` is another panic, `returned`, which carries the value up to
`call`. `call` then restores the input and scope that it saved.
Recursion comes free: a call in the body is simply another `call`, which
saves and restores in turn, while the Go stack keeps the saved state of
each call.

A procedure called from the program text (`invoke.go`) is harder,
because its arguments are text, not expressions. `F(Q(E,D), XYZ)` has
the two arguments `Q(E,D)` and `XYZ`, divided at commas outside
parentheses. The text of an argument is the characters between its
delimiters in the source (`gap`), and each argument is first scanned for
replacement. A STATEMENT procedure may then accept keyword arguments,
`NAME(text)`, up to a semicolon. The value is put into the text in the
same way as the value of a variable.

Two limits keep a mistaken procedure from hanging the compiler:

- calls 200 levels deep (`PREPDEPTH`)
- a million statements in one compilation (`PREPSTEPS`)

Past either limit, every call in progress ends.

### 6.8 Status at the end of the phase

The preprocessor is complete: it implements every statement in Table
20-1 and every function in Table 20-2. Later phases use the following
parts of it:

- `Output.Controls` and `Output.Marks`, for the listing (section 16)
- `%INCLUDE`, for the definition modules of Phase 130 (section 14)

`%DICTIONARY` is permanently an error, because govax has no Common Data
Dictionary. No VAX-11 PL/I compiler was available to check the govax
choices against. Part A of `docs/planning/PHASE-122 - PLI
preprocessor.md` has the survey behind each rule, and the choices made
where the manual is silent. Its progress log records what each subtask
found.

## 7. Arithmetic and packed decimal

A FORTRAN compiler has a handful of numeric types, and the type of an
expression is usually the type of its operands. PL/I is different:

- It has four kinds of number: FIXED or FLOAT, and BINARY or DECIMAL.
- Each has a precision, and the FIXED kinds also have a scale factor,
  the number of digits after the point.
- The result of every operation has a type of its own, derived from the
  types of its operands by rules.

For example, `A + B`, with A FIXED DECIMAL(5,2) and B FIXED
DECIMAL(3,1), is FIXED DECIMAL(6,2). The compiler must know this new
precision before the program runs, because it determines how many digits
the sum is computed in, how wide PUT LIST writes it, and whether it can
overflow.

This section describes how govax performs arithmetic, from the type
rules in sema to the VAX packed decimal instructions. Chapter 6 of
PLI-MANUAL.md covers the user's side, and Part A of
`docs/planning/PHASE-123 - PLI arithmetic.md` has the survey behind every
rule.

The design can be summarized as follows:

- **Sema decides every type, and makes every conversion a node of its
  own.**
- **Lowering converts each operation into instructions that work on
  integers, lining up the scales first.**
- **Nothing is rounded or truncated except where PL/I requires it, and
  then only once.**

### 7.1 Types: kind, precision, scale, and format

`sema.Type` (`types.go`) holds the following properties of a value:

- its `Kind` (`FixedBinary`, `FixedDecimal`, `FloatBinary`,
  `FloatDecimal`, `Character`, ...)
- its `Precision` and `Scale`
- for FLOAT, its `Format`: F, D, G, or H, as `vaxfloat` names them

The format is chosen once, when the type is created, by `FloatFormat`.
This is the one function that implements Table 8-3 of the manual:

- F, up to 24 bits or 7 digits
- D (or G under `/G_FLOAT`), up to 53 bits or 15 digits
- H, up to 113 bits or 34 digits, only under `/G_FLOAT`

Everything that needs a format (the storage size, the letter of the
instruction, the name of the MTHRTL routine, the exponent digits for PUT
LIST) asks the type, never the precision.

Each kind has its own machine form:

| Type | In memory | Computed with |
| --- | --- | --- |
| FIXED BINARY(p,q) | a two's complement byte, word, or longword holding an integer a; the value is a·2⁻ᵠ | longword instructions, `ASHL`, `EMUL`/`EDIV` |
| FIXED DECIMAL(p,q) | VAX packed decimal, p digits, ⌊p/2⌋+1 bytes; the value is the digits ·10⁻ᵠ | `ADDP4`/`ADDP6`, `SUBP`, `MULP`, `DIVP`, `ASHP`, `CMPP` |
| FLOAT BINARY/DECIMAL(p) | F, D, G, or H floating | `ADDF3`, `MULD2`, `CVTFD`, ... |

Notice what the VAX does not know: the scale. `ADDP6` adds integers made
of digits, and `ADDL3` adds integers made of bits. Only the compiler
knows the scale, so the compiler must line up the scales before each
instruction, just as a person adding 123.45 and 12.3 by hand first
writes 12.30.

### 7.2 The result-type table

`sema/arith.go` is the one place where the rules for the type of an
operation live (Decision 7 of PHASE-119). `arithResult(op, left, right,
gFloat)` returns the type of the result, or the message that explains
why there is none:

```text
operands                         +  -                         *                /
DEC(p1,q1), DEC(p2,q2)           1+max(p1-q1,p2-q2)+q, max q  1+p1+p2, q1+q2   31, 31-p1+q1-q2
BIN(p1), BIN(p2), unscaled       1+max(p1,p2)                 1+p1+p2          31, an integer
BIN(p1,q1), BIN(p2,q2), scaled   as decimal                   as decimal       31, 31-p1+q1-q2
FLOAT, either                    FLOAT of the derived base, the larger precision
```

The base is BINARY if either operand is BINARY, and the mode is FLOAT if
either operand is FLOAT (section 12.4.1 of the manual). The precisions
come from the IBM tables, because neither VAX manual has any. Every FIXED
precision is capped at 31, and this cap is where FIXEDOVERFLOW comes
from. The famous IBM example `25 + 1/3` is DEC(31,30) plus DEC(2), and
DEC(31,30) has only one integral digit. `TestArithResult` checks the
table against the worked examples of the survey, and the corpus programs
show its consequences in the widths that PUT LIST writes.

Two other functions use the same table rather than a copy of it:

- `compareType`, which lines up the operands of a comparison as `+`
  would line them up.
- The rules for the built-in functions (`builtinarith.go`), which call
  `arithResult` for ADD, MULTIPLY, and DIVIDE before converting to the
  precision that the program specified.

The string types of Phase 124 add rows to the table.

### 7.3 Exact constants

The compiler computes a constant as exactly as PL/I defines it
(`sema/consts.go`):

- A FIXED constant is a scaled integer, a `big.Int` with the scale of
  the type. For example, 3.25 is FIXED DECIMAL(3,2) holding 325, as its
  packed form does.
- A FLOAT constant is a `vaxfloat.Value`, held exactly as its decimal
  text specifies (to 1,024 bits) and marked `Exact`. It is rounded only
  when it is used, to the format of the operation that uses it, and only
  once.

So in `X = X + 0.1E0`, with X D_floating, the constant becomes the
D_floating value nearest to one tenth, even though its own type, FLOAT
DECIMAL(1), is F. Rounding it to F first and then widening it would
produce a different, less accurate number.

`fold` computes an operation on two constants:

- For FIXED, it computes exactly, with `big.Int` values, truncating a
  division to its derived scale as the run-time code would.
- For FLOAT, it uses the `vaxfloat` operations in the format of the
  result. These round as VAX instructions do, so the folded value is the
  value that the program would have computed.

A value that its type cannot hold is reported as `CONSTOVERFLOW` (where
the program would have trapped). A FLOAT value that is too small becomes
zero, with `CONSTUNDERFLOW`. Powers and mathematical built-in functions
of constants are folded too (section 7.7), as long as the routine that
would compute them would not fail.

### 7.4 Conversions as explicit nodes

When a value meets a type of another kind, sema writes a `Convert` node
(`tree.go`) around it. The later passes therefore never have to work out
that a conversion is needed; they see it. The following functions create
these nodes:

- `toBinary` converts an unscaled decimal operand to FIXED
  BINARY(1+⌈3.32p⌉) where it meets a binary value.
- `toFloat` converts a FIXED operand to FLOAT, directly to the type of
  the operation.
- `convertTo` converts the value of an assignment to the type of the
  target.
- `integer` converts a value that is not an integer to FIXED BINARY(31)
  where an integer is needed, with `NOTINT`.

A constant is instead converted in place, from its exact value.

A value of the same kind but a different scale or format is *not*
wrapped. `A + B`, with FIXED DECIMAL(5,2) and (3,1) operands, has no
Convert node, because lining up the scales is part of computing the sum,
and lowering does it. A Convert node represents a change of kind (and,
since the built-in functions were added, a change of precision or scale
within a kind, when the program requests it).

### 7.5 Packed decimal: three-address code

Lowering converts a FIXED DECIMAL expression into a sequence of small
statements (`ir/lowerdecimal.go`), each of which is one VAX instruction:

- `Decimal`: an add, subtract, multiply, or divide of two `Packed`
  operands into a third.
- `Shift`: an `ASHP`, which moves a value some digits left or right.

Each `Packed` operand is a location and its count of digits. Each result
goes into a **packed temporary**, a `$Pn` slot in the frame with the size
of the derived precision, or into the target of the assignment when the
target has the scale of the result. This is **three-address code**: every
operation names its two operands and its result, with no registers
involved, because the VAX packed instructions work from memory to memory.

The scale is lined up by the rules that the comment in the file works
through:

```text
+ -   each operand shifted to the result's scale q (ASHP), then ADDP6/SUBP6
*     MULP of the operands as they are (the product's scale is q1+q2), then
      shifted right if the 31-digit cap made the result's scale smaller
/     the dividend shifted left 31-p1 digits, so that DIVP's integer
      quotient has the result's scale exactly
-x    SUBP6 of x from a packed zero
```

So `C = A + B`, with A FIXED DECIMAL(5,2), B (3,1), and C (7,2), requires
two instructions:

1. `ASHP #1` moves the 123 (12.3) of B to 1230 in a 4-digit temporary.
2. `ADDP6` adds the 12345 of A and 1230 into C. C has the scale of the
   sum, so no temporary is needed.

A shift left that loses a digit, or a result too large for its digits,
traps with the decimal overflow that the entry mask of the procedure
enabled (DV), which is FIXEDOVERFLOW. A shift right truncates (the round
operand of ASHP is 0), as every conversion to FIXED must.

A comparison is a `DecimalCmp`, a condition with **Before** statements:
the shifts that line up its operands, which run only when the test is
reached. This keeps `&` and `|` short-circuit. In `IF B ^= 0 & A/B > 2`,
the statements for the division belong to the second test, and never run
when B is 0.

### 7.6 Scaled FIXED BINARY: integers and shifts

A FIXED BINARY(p,q) value is computed as its integer a, in a longword
(`ir/lowerbinary.go`). Its scale exists only in the types of sema.

- Moving a value to a larger scale is an `Ash`, an `ASHL` left, which
  traps (IV) when a significant bit falls off the top.
- Moving a value to a smaller scale must truncate toward zero. An
  arithmetic shift right cannot do that for a negative value (`ASHL`
  rounds toward minus infinity: -3 shifted right by one is -2, not -1),
  so it is a `DIVL` by 2ᵏ.

Products and quotients need more than 32 bits along the way:

- When the 31-digit cap makes the scale of a product smaller than q1+q2,
  the product is formed in a quadword with `EMUL`, and divided back by
  2ᵏ with `EDIV`.
- The dividend of a scaled quotient is shifted left in a quadword
  (`EMUL #1`, then `ASHQ`) before the `EDIV`.

These are the `Wide` statements of the IR. The code generator allocates
one 12-byte slot, `$Q`, in a routine for them. The slot is live only
from the EMUL to its EDIV.

### 7.7 Floating point

FLOAT arithmetic is also three-address code (`ir/lowerfloat.go`), made
up of the following statements, with `$Fn` temporaries:

- `Float`: add, subtract, multiply, divide, or negate, of `Floating`
  operands, each of which is a location and a format.
- `FloatMove`: a copy, or a conversion between formats.
- `FloatCmp`: a comparison.

An operation is done in the format of its derived type, and a shorter
operand is converted first (`CVTFD`, `CVTDH`). The VAX has no
instruction that converts between D_floating and G_floating. Lowering
never needs one, because the double-precision format of a compilation is
one or the other, and `ir.Check` rejects such a conversion.

The code generator (`codegen/float.go`) writes each statement as one
instruction, using the two-operand form (`ADDF2`) when the result is
also an operand. Floating constants are written as hexadecimal longwords
with the value in a comment, `.LONG ^X00003E80 ; F_floating
6.2500000E-02`. The MACRO file therefore holds exactly the bits that the
compiler computed (Decision 15), never a decimal text that MACRO might
round differently. A procedure with `OPTIONS(UNDERFLOW)` sets the FU bit
of the PSW after its `.ENTRY`, with `BISPSW #^X40`, because CALLS clears
it.

### 7.8 Conversions: exact until a single rounding

A Convert node is lowered according to its pair of kinds
(`ir/lowerconvert.go`):

```text
from \ to      FIXED BINARY            FIXED DECIMAL            FLOAT
FIXED BINARY   shifts (7.6)            CVTLP, then exact MULP    CVTLx, then exact MULx
FIXED DECIMAL  exact MULP/DIVP, CVTPL  ASHP                      PLIG$CVT_PF
FLOAT          exact MULx, CVTxL       PLIG$CVT_FP               CVTxy
```

Every row follows the same rule: the steps are exact until the single
truncation (to FIXED) or rounding (to FLOAT) that PL/I requires.

- **Binary to decimal.** A FIXED BINARY(p,q) value a·2⁻ᵠ equals
  a·5ᵠ·10⁻ᵠ. So `CVTLP` of a, followed by a `MULP` by the packed
  constant 5ᵠ, produces its value with q decimal places and nothing lost
  (a·5ᵠ < 2³¹·5³¹ = 10³¹, so it fits in 31 digits). Only the final `ASHP`
  to the scale of the target truncates.
- **Decimal to binary.** Dividing by powers of 5 and then of 2
  truncates twice. However, truncating toward zero by two positive
  divisors in turn is the same as truncating once by their product, so
  the answer is still exact.
- **Binary to FLOAT.** A `CVTLx` (one rounding), followed by a
  multiplication by 2⁻ᵠ, which is exact in any format.

The VAX has no instruction that converts between packed decimal and
floating point, so PLIGRTL performs these conversions
(`plirtl_convert.mar`). Each routine receives the descriptors of the
source and the target:

- `PLIG$CVT_PF` converts the digits into text with `CVTPS`, and has the
  LIBRTL routine `OTS$CVT_T_x` read the text, which rounds once.
- `PLIG$CVT_FP` obtains the exact decimal digits of the value from the
  LIBRTL routine `OTS$$CVT_x_T_R8`, and keeps the digits before the
  scale of the target, using `CVTSP` and an `ASHP` that traps (DV) when
  the value is too large.

### 7.9 Exponentiation and built-in functions

Under the IBM rules, `x ** n`, with a FIXED x and a small unsigned
integer constant n, is FIXED. Sema therefore writes it as
multiplications (`products` in `sema/power.go`), in the order that
`vaxfloat.PowerBySquaring` uses. `D**3` is `D*(D*D)`, and the
multiplication rule then assigns each product its exact type: DEC(17,6)
for D FIXED DECIMAL(5,2). Every other power is a FLOAT `Power` node,
lowered to a call of the `OTS$` routine for its format and exponent
(`OTS$POWRJ`, `OTS$POWDD`, `OTS$POWHJ_R3`, ...), with the arguments
pushed by value.

Most of the arithmetic built-in functions are not single instructions
(`ir/lowerbuiltin.go` has the code for each one):

- **ABS, SIGN, MAX, MIN, MOD, FLOOR, and CEIL** each need a test inside
  the computation of the value. The `When` statement of the IR holds
  such a test and the statements that it runs, all as one statement, so
  a built-in function can appear in the Before statements of a condition
  without a branch of its own.
- **ROUND** is an `ASHP` whose round operand is 5, which rounds half away
  from zero, exactly as the PL/I ROUND function does.
- **TRUNC, ADD, MULTIPLY, DIVIDE, and the conversion built-in functions**
  are Convert and Arith nodes that sema built.
- **FLOOR, CEIL, TRUNC, and MOD for FLOAT values, and the mathematical
  functions ACOS to TANH,** call MTHRTL through `MathCall` (`MTH$DSQRT`,
  `MTH$GMOD`, ...). The arguments are passed by reference, and an
  H_floating result is returned through a hidden first argument.

`TestMathRoutinesExist` checks that every name that lowering can generate
exists in the govax MTHRTL.

Folding a function of constants must produce the answer of the routine
to the bit, so sema uses the arithmetic of MTHRTL itself. That
arithmetic is `internal/mthrtl/mthfn`, a package that knows the
functions but nothing of the machine, which both the MTHRTL shims and
the compiler import.

### 7.10 Number output: PUT LIST in PLIGRTL

PUT LIST passes each item to `PLIG$IO_PUT` with a class SD descriptor
that describes it:

- the data type (packed, a binary integer, F, D, G, or H)
- the precision, in DSC$B_DIGITS (or the length, for packed data)
- the scale, in DSC$B_SCALE, as the negative power of ten that the
  calling standard defines, or as a power of two when DSC$V_FL_BINSCALE
  is set

`PLIG$$EDIT_NUMBER`, in `plirtl_convert.mar`, then lays out the value,
for PUT LIST and for a conversion to CHARACTER (`PLIG$CVT_TEXT`) alike:

- **FIXED DECIMAL(p,q)**: `SCALED_PATTERN` builds an `EDITPC` pattern
  from the scale, so that one instruction writes the digits, the point,
  and the sign in p+3 characters.
- **Scaled FIXED BINARY**: `BINARY_SCALE` converts a·2⁻ᵠ into a decimal
  value exactly (a·5ᵠ, using the packed powers of 5 in `POWER`),
  truncates it to ⌈q/3.32⌉ places, and writes it as FIXED DECIMAL.
- **FLOAT**: `FLOAT_ITEM` obtains the digits of the value from the
  LIBRTL routine `OTS$$CVT_x_T_R8`, rounds them half up to the
  precision, and writes `±d.ddd...E±xx` with two, three, or four exponent
  digits, according to the format.

### 7.11 Testing

Each pass has golden files: the program, and the output of the pass for
it, compared line by line, so any change to a type rule or an instruction
sequence shows up in a diff.

- The sema golden files (`arith.pli`, `power.pli`, `builtins.pli`,
  `math.pli`) hold every type and every error message.
- The `ir` and `codegen` golden files (`decimal.pli`, `scaled.pli`,
  `float.pli`, `convert.pli`, `power.pli`, `builtins.pli`, `math.pli`)
  hold the statements and the MACRO code.
- `TestArithResult`, `TestFloatFormat`, and `TestConstants` check the
  result-type table, Table 8-3, and the types and values of constants
  against the examples of the survey.

The corpus (`testdata/pli`) runs whole programs. Their expected output
cannot come from a real VAX-11 PL/I compiler, and must not be copied
from a govax run. It was therefore worked out before each run by an
independent model: a Python program that does the following:

- It applies the result-type table.
- It rounds every floating-point operation as the VAX does (to the bits
  of the format, with ties away from zero).
- It computes the mathematical functions with the Python `decimal`
  module, at 90 digits.
- It lays out the items according to the rules of PUT LIST.

Where the run and the model disagreed, the cause was found before
either one was changed. (Twice, the model was wrong.) The programs
`formats`, `cvtfmts`, `powfmts`, `bifmts`, `mathfmts`, and `numfmts` in
`testdata/pli/variants` are built both without and with `/G_FLOAT`, so
that every floating format is exercised.

### 7.12 Status at the end of the phase

Conversions between numbers and strings, and PICTURE (section 8), use
the result-type table and the conversion lowering that this section
describes. The conditions (FIXEDOVERFLOW, OVERFLOW, UNDERFLOW, and
ZERODIVIDE) are the traps and faults of the hardware and the errors of
MTHRTL, which ON-units handle (section 11). The base of a power written
as products is evaluated once for each factor. This makes no difference
until a function reference (Phase 125) can be a base.

## 8. Strings, bits, and pictures

The other computational types of PL/I are strings:

- CHARACTER(n), which may be VARYING.
- BIT(n), which may start at any bit of a byte.
- PICTURE, a number kept as the characters that a picture edits it to.

Every conversion among these types and the numbers is defined (Appendix
A of the 1983 manual), and a dozen built-in functions work on them. This
section describes how govax compiles them. Section 6.10 of PLI-MANUAL.md
covers the user's side, and Part A of
`docs/planning/PHASE-124 - PLI strings bits and pictures.md` has the
survey.

The design can be summarized as follows:

- **A string is a location and a length. The length is either a
  constant or a value that the program computes.**
- **Sema makes every conversion a node, as for numbers.**
- **Whatever the VAX string instructions cannot do in a line or two is
  done by one PLIGRTL routine, which assignment, the built-in functions,
  and stream I/O all share.**

### 8.1 Character strings: locations and lengths

The `Text` type of the IR (`ir.go`) is a character string, with three
fields:

- `At`: where its characters are.
- `Length`: the greatest length that it can have.
- `Len`: its length, when the program computes it (nil when the length
  is `Length`).

Some examples follow:

- A CHARACTER(10) variable is its slot and 10.
- A VARYING variable is its slot two bytes in, with at most its maximum
  length, and `Len` is the word at its slot.
- `SUBSTR(S, I, J)` is the location of S moved I-1 bytes on (`after`),
  J bytes long, with no move at all.
- `X || Y` is a temporary with the characters of X, followed by those of
  Y at the length of X.
- `TRIM(S)` is the part of S that remains.

A `Move` between two `Text` values is `MOVC3` when their lengths agree,
and `MOVC5` with a blank fill when they do not, which provides the
padding and truncation of assignment (section 12.1 of the manual) at no
extra cost. A comparison is `CMPC3` or `CMPC5`, with the shorter string
padded with blanks.

Every temporary has the greatest number of bytes that its string can
hold, which sema knows at compile time. Sometimes that number is too
large for the frame (more than 4,096 bytes), or is not known at all
(`COPY(S, N)` with N computed, `HIGH(N)`, `CHARACTER(X, N)`). In that
case, the string is created on the stack, as follows:

- A `StackAlloc` subtracts the bytes that it needs from SP, and keeps
  the address in a slot.
- The string is reached through that slot (`Mem.Deferred`, `@slot(FP)`).
- The first such allocation in a statement saves SP (`SaveSP`), so that
  the end of the statement can release the space (`RestoreSP`), and a
  loop does not grow the stack.

Sema allows such strings only in assignments and PUT statements, whose
code runs straight through (`needStack`).

### 8.2 Bit strings as fields

The first bit of a bit string is the lowest bit of its lowest byte,
which is the VAX order for a bit field. A bit string of 32 bits or fewer
is therefore just a longword:

- `EXTZV` reads one from any bit position (`Field`), and `INSV` stores
  one (`Insert`).
- Padding with zeros or truncating on the right comes free, because the
  other bits of the field are zeros.
- `^` is `XORL3` with the mask for the length, `&` and `|` are `BICL3`
  and `BISL3`, and `=` is a `CMPL`.
- The order of two strings, first bit first, is computed by an `XORL3`
  to find where they differ, and an `FFS` to find the first such bit
  (`BitOrder`).

A location (`Mem`) carries a bit offset (`Mem.Bit`), so an unaligned
member of a structure, or an element of a packed array of BIT(3), is its
byte and its bit. A longer string is handled by the routines of
PLIRTL_BITS, through class UBS descriptors, which carry a bit position.
The routines provide the following:

- a move (from the end backward when the strings overlap that way)
- the logical operations, by a truth table
- a comparison
- a test for any 1 bit

### 8.3 Conversions as nodes

As for numbers (section 7.4), sema writes a `Convert` node wherever a
value meets a type of another family, and lowering converts it into
calls:

| From → to | How |
| --- | --- |
| number → character | `PLIG$CVT_TEXT`, given the number's PUT LIST descriptor: the same editing (`PLIG$$EDIT_NUMBER`) PUT LIST writes with, so the two are one rule |
| character → number | `PLIG$CVT_FROM_TEXT`, a reader of PL/I's constant syntax: to packed, the first significant digits by `CVTSP` and an `ASHP` by the rest; to FLOAT, the checked text to LIBRTL's `OTS$CVT_T_x`; a FIXED BINARY target through FIXED DECIMAL(31,q) |
| number → bits | the integral part as FIXED BINARY(31), then `PLIG$CVT_L_TO_BITS`: its low bits, as many as IBM's length rule gives (p-q, ⌈3.32(p-q)⌉, ...), most significant first |
| bits → number | `PLIG$CVT_BITS_TO_L`: the bits doubled in one at a time, with IV enabled so that 2³¹ traps |
| bits ↔ characters | `PLIG$CVT_BITS_TEXT` and `PLIG$CVT_TEXT_BITS` |
| anything → picture, picture → number | section 8.4 |

A constant is instead converted at compile time, by Go functions that
follow the same rules (`TextForm` and `ParseNumber` in
`sema/convert.go`). So `C = 5` stores `'   5'`, and `'1.5' + 1` is 2,
without a call.

- A conversion between families that a program writes without a
  conversion built-in function is reported as a warning (ASSIGNCVT,
  INITCVT, NOTARITH, NOTBIT), because section 12.4.3 of the manual asks
  for one.
- A comparison of a number with a string is an error (BADCOMPARE).

The run-time conversions signal the PL/I ERROR condition, `PLI$_ERROR`,
with the cause `PLI$_CNVERR` (or `PLI$_CVTPICERR` for a picture edit),
through `PLIG$ERROR` (section 11).

### 8.4 Pictures: EDITPC and a model of EDITPC

A picture is read once, by the leaf package `internal/pli/picture`,
which checks the rules of section 8.2.4.4 of the manual (BADPICTURE,
naming the rule, and DUPSIGN). The package produces three things from
the picture:

- p and q, for the FIXED DECIMAL(p,q) value that the picture holds.
- A role for each character that it edits to: none, a digit, a Y digit,
  or a T, I, or R digit.
- A pattern for the VAX `EDITPC` instruction, which was built for the
  COBOL PICTURE clause.

Nearly every picture character is one or two EDITPC operators:

- A 9 is `EO$MOVE` after `EO$SET_SIGNIF`.
- A Z is a plain `EO$MOVE` (a leading zero becomes the fill character).
- An insertion character is `EO$INSERT`.
- A drifting `$` string is `EO$LOAD_SIGN`, then `EO$FLOAT` for its
  digits, then `EO$END_FLOAT`, which puts the `$` just left of the first
  significant digit, exactly as the manual's rule requires.
- CR is the two operators `EO$LOAD_MINUS` and `EO$STORE_SIGN`.

Two kinds of character have no operator: Y (a zero that is always
blank), and T, I, and R (a digit and a sign in one letter). These are
fixed up after the EDITPC, according to their roles.

The compiler writes the block for each picture (its length, p, q,
whether it is signed, the roles, and the pattern) once, in the constant
data of the routine. The three routines of PLIRTL_PICTURE work from
that block:

- `PLIG$PIC_EDIT`: EDITPC, the fix-ups, and ERROR for a negative value
  assigned to a picture that cannot show a sign.
- `PLIG$PIC_VALUE`.
- `PLIG$PIC_VALID`.

Reading a value back from the characters of a picture is both the clever
part and the simple one. The routine reads the digit at each digit
position (anything else counts as 0), then edits that value back,
positive and then negative, and accepts the characters only if one of
the results matches. That is the definition of VALID itself (section
19.2 of the manual: "any of the character strings that can be created by
the picture"), so extraction and VALID can never disagree with editing.

The `Edit` function of the package runs the same pattern in the same way
in Go, and sema uses it to fold a constant assigned to a picture. So
`CODE = -123`, with CODE declared `PICTURE '99T'`, stores `'12L'` at
compile time. The tests of the package check it against the examples in
the manual (CREDIT, PRICE, BAD_PRICE, NUM, BAD_NUM, VALP), worked by
hand.

In sema, a picture is a `Kind` of its own. It supplies its value where a
number is needed (`picValue`, a `Convert` to FIXED DECIMAL(p,q)), and its
characters where a string is needed (`picText`). In the IR, its
characters are its location.

### 8.5 The string built-in functions

`stringfns.go` in sema assigns types to COLLATE, HIGH, LOW, COPY, INDEX,
SEARCH, VERIFY, TRANSLATE, TRIM, and BOOL. It folds any call whose
arguments are constants with `internal/pli/strfn`, the Go definitions
that the preprocessor also uses, so `%IF INDEX(...)` and `INDEX(...)`
cannot disagree. The rest become `BuiltinCall` statements, which the
routines of PLIRTL_STRING compute:

| Function | Implementation |
| --- | --- |
| INDEX | `MATCHC` |
| SEARCH, VERIFY | a 256-byte table of the characters of the second string, and `SCANC` or `SPANC`, which look up each character of a string in such a table |
| TRANSLATE | a table built from d, back to front (so that the first position of a character in d wins), and `MOVTC` |
| TRIM | `SKPC` or `SPANC` from the left, and the table from the right; the result is the part of the string that remains |
| COPY | `MOVC3` or `PLIG$BIT_MOVE` for each copy |
| BOOL | `PLIG$BIT_OP`, whose truth table has the same layout as the third argument of BOOL |

BYTE, RANK, UNSPEC, and STRING (`overlay.go`) need no routine. UNSPEC
and STRING are the location of their argument, seen as bits or as
characters. This is also why they work as pseudovariables: a store into
them is a move into that location.

### 8.6 Testing

The golden files of each pass (`strings`, `bits`, `strcvt`, `bitcvt`,
`pictures`, `strfns`, `convfns`) hold the types, messages, statements,
and MACRO code. The following tests check the Go definitions against the
manual:

- `TestManualExamples` in `strfn`
- `TestManualExamples`, `TestRules`, and `TestValid` in `picture`
- `TestTextForm` and `TestParseNumber` in sema

The corpus runs the following programs:

- `varying`, `bits`, `strcvt`, `bitcvt`, `pictures`, `strfns`,
  `convfns`, `textproc`, `bitsets`, and `report`
- the failure programs `chrovf`, `cnverr`, `bitovf`, `biterr`, `picerr`,
  and `picbad`, whose output ends in the VMS catch-all message

A program that converts implicitly has its expected warnings in a
`.msg` file beside its expected output.

### 8.7 Status at the end of the phase

- The ERROR condition was `OTS$_INPCONERR` or `OTS$_OUTCONERR` until
  Phase 127 made it the PL/I condition (section 11).
- A string of computed length may be created only in an assignment or a
  PUT statement. A test in an IF or DO statement that needs one is
  NOTIMPL until a later phase releases the space for a test on each of
  its edges.
- The run-time extents of AUTOMATIC strings (`CHARACTER(N)`, with N
  computed at block entry) belong to Phase 125, together with the `*`
  extents of parameters.
- GET EDIT and PUT EDIT use the same conversion routines, and the P
  format item uses the picture blocks (section 12).

## 9. Blocks, frames, and calls

The control flow of PL/I and its blocks have the following features:

- **Control flow:** DO in every form, SELECT, GOTO with label values,
  and LEAVE.
- **Blocks:** procedures and begin blocks, nested as deeply as the
  program needs, each seeing the variables of the blocks around it.
- **Procedures:** each one callable recursively, with parameters, a
  RETURNS type, ENTRY statements, and entry values that can be stored
  and called later.

This section describes how govax compiles them. Chapter 7 of
PLI-MANUAL.md covers the user's side, and Part A of
`docs/planning/PHASE-125 - PLI control flow and procedures.md` has the
survey.

The design can be summarized as follows:

- **Every block is a VAX routine with a frame of its own, called by
  CALLS.**
- **A block finds the frames of the blocks around it through a static
  link, which its caller puts in R1.**
- **A call is matched to a signature, and its value is returned in the
  way that the VAX calling standard specifies for its type.**

### 9.1 Selection and iteration statements

A DO group is lowered to IR blocks joined by branches
(`ir/lowerstmt.go`):

- The test of a WHILE comes before the body, and the test of an UNTIL
  comes after it.
- The start, limit, and step of a controlled DO are each computed once
  into held temporaries (`Held` in sema). When the step is not a
  constant, its sign chooses the test (section 14.1.4 of the manual).
- Several specifications (`DO I = 1 TO 3, 10, 20 BY 5`) share one body.
  A hidden index records which specification supplies the next step at
  the end of the loop.
- LEAVE jumps to the exit block of the group, found in a map by the
  group that sema matched it to.

SELECT is a chain of tests in the order written. The action of the first
true WHEN is run, followed by a jump out. With no OTHERWISE, falling off
the end calls `PLIG$ERROR(1)`.

GOTO statements are compiled as follows:

- A GOTO to a label constant is a branch to the block of its statement.
- A LABEL value is two longwords: the address of the statement, and the
  frame of the activation that it belongs to (`SetLabel`:
  `MOVAB label`, `MOVL FP`). A GOTO through a LABEL value compares the
  frame with FP and jumps (`JumpVia`). A frame of another activation
  makes it a non-local GOTO, `PLIG$GOTO` (section 11).
- A GOTO to an element of a label array with a computed subscript is a
  `CASEL` (`Switch`).

`PLIG$ERROR(code)` (PLIRTL_CONTROL) raises the ERROR condition wherever
the compiled code detects it, by signaling `PLI$_ERROR` with the cause
for the code (section 11).

### 9.2 Blocks as routines

A begin block or an internal procedure is a routine of its own. It has
the following properties:

- It is named for the blocks around it: `OUTER.INNER`, or
  `OUTER.BEGIN$14` for a begin block on line 14. The VAX-11 PL/I
  traceback shows the latter as `BEGIN%14`, and since Phase 132 the
  govax MACRO assembler names the routines in the traceback the same way
  (`PLIRoutine` in `internal/dbgtable`).
- It has its own `.ENTRY`, its own frame, and its own AUTOMATIC
  variables, created afresh at each call. That is all that recursion
  needs.

A begin block is called where it appears (`CALLS #0`). It returns 0 at
its END, or 1 for a RETURN inside it (which returns from the procedure
around it, as section 13.1.6 of the manual specifies). Its caller tests
R0 and returns too.

A block reaches its own variables from FP. To reach the variables of an
outer block, it needs the frame of that block, and the frame that it was
called from may be any frame (that of a recursive call, or of a
sibling). The caller therefore passes the **static link**, the frame of
the block in which the callee is declared, in R1. The first instruction
of the callee saves it in its frame (`$LINK`).

A reference n blocks out walks the chain n times (`frameOf`: one load of
`$LINK` for each block in between). The location in the IR carries that
frame (`Mem.Frame`), so that the code generator can write `@` or load
the frame into a register as needed. The caller knows which frame to
pass:

- its own FP, when the callee is declared in the calling block
- otherwise, the link walked out to the block that declares the callee

### 9.3 Parameters and arguments

The slot of a parameter holds the address of its argument, copied from
the argument list at entry (`Arg n` is `n*4(AP)`). The variable is
reached through that address (`Slot.Indirect`, so its `Mem` is
`Deferred`).

- The argument for a `CHARACTER(*)` parameter is a class S descriptor.
  The slot keeps its pointer and length, in eight bytes.
- An AUTOMATIC `CHARACTER(N)` variable, with N an expression, is created
  on the stack at block entry and kept the same way (`Type.Star`).

`arguments` in sema (`args.go`) matches the arguments written in a call
to the parameters of the callee:

- A variable of exactly the type of the parameter is passed by
  reference, as its address. A bit string is passed by reference only
  when its storage starts on a byte boundary (`byReference`). A member
  of a structure starts on a byte boundary unless it is UNALIGNED
  (section 8.4.3 of the 1983 manual), so an ALIGNED `BIT(64)` member is
  passed to `SYS$BINTIM` as its own address (section 13.1.8.2). An
  element of a packed bit-string array may start inside a byte, so it is
  never passed by reference. Phase 154 corrected this rule. Before that
  phase, an ALIGNED bit-string member was passed as a dummy argument.
- Anything else is a **dummy argument**: the value is converted into a
  temporary of the type of the parameter, and the address of the
  temporary is passed instead. DUMMYARG warns of a variable converted in
  this way, unless it is written in parentheses of its own.
- Arrays and structures must have the shape of their parameter
  (TOPOLOGY), and are always passed by reference.

### 9.4 Functions and return values

A procedure with RETURNS is a function. Sema creates a `$RESULT`
symbol for it, the location of the value inside it. RETURN(e) is the
assignment of e, converted to the RETURNS type, to `$RESULT`, followed
by the return. A RETURN in a begin block therefore reaches `$RESULT`
through the link, like any outer variable. The calling standard chooses
where the value goes, according to its type (`ResultMechanism` in
`sema/functions.go`):

| RETURNS type | How the value comes back |
| --- | --- |
| FIXED BINARY, F/D/G FLOAT, ALIGNED BIT(≤32), LABEL, ENTRY | R0, or R0:R1: the function's eight-byte `$RESULT` slot loaded by `MOVQ` at its RET; the caller `MOVQ`s them to a temporary |
| FIXED DECIMAL, H FLOAT, CHARACTER(n), BIT, PICTURE | a hidden first argument, the address of the caller's temporary; `$RESULT` is a parameter reached through it |
| CHARACTER(n) VARYING | the same, by a class VS descriptor of the caller's temporary |
| CHARACTER(*) | an empty class D descriptor the caller makes; RETURN fills it with LIBRTL's `STR$COPY_DX`, and the caller copies the string to the stack and gives the descriptor's storage back with `STR$FREE1_DX` |

In the caller, a function reference (`FuncCall`) is a location, like a
variable. The `funcCall` function of the IR makes the call and returns
the temporary that holds the value. Every path that reads a variable (a
binary value, a string, a packed or floating operand) therefore reads
the value of a function in the same way.

There is one subtlety. Sema writes a small FIXED power as its products
(`X**3` is `X*(X*X)`), with the expression for the base in each factor.
For `F(X)**3`, the base is therefore wrapped in a `Shared` node, which is
computed once into a temporary at its first position and read at the
others.

A main procedure with RETURNS returns a value in R0, which is the exit
status of the image. A function that reaches its END calls
`PLIG$ERROR(4)`.

### 9.5 Entry points and entry values

An ENTRY statement is another way into its procedure, with its own
parameters (`EntryPoint` in `sema/entries.go`). The `Signature` of every
entry point is its parameters and RETURNS type. The IR lowers the body
once, and generates a prologue for each entry point after it
(`entryPrologue`).
The prologue does the following:

1. It does what the start of the routine does: it saves the link, obtains
   the addresses of its result and parameters from its own argument
   list, and creates the run-time extents and AUTOMATIC INITIAL values.
2. It jumps to the position of the ENTRY statement in the body. Reached
   in sequence, the ENTRY statement does nothing.

The code generator writes the `.ENTRY` of each prologue with the entry
mask and frame of the routine itself, because they share the frame and
the registers.

An ENTRY value is two longwords, like a LABEL value: the address of the
routine, and the static link that its call needs (0 for an external
procedure). `SetEntry` creates one from an entry constant, with the link
that the caller would have passed. A call through an ENTRY value
(`Call.Via`) puts the address of the routine in a register and the
second longword in R1, and executes `CALLS #n,(Rn)`. An internal
procedure that is stored in a variable, passed to another procedure, and
called from there therefore still finds the variables of the activation
that it was taken from.

The `Callee` of a call specifies which of three things is called:

- an internal procedure (the name of its routine follows from that of
  its parent, and the link follows from where the call appears)
- an external procedure (its global name, with no link)
- an entry value

### 9.6 Calls to other languages

The descriptors of a declared entry specify how each argument is passed
(section 13.2.2 of the manual):

- `VALUE` puts a longword in the argument list: the argument converted
  to FIXED BINARY(31) or BIT(32) ALIGNED, or the routine address of an
  ENTRY value.
- `ANY` accepts any variable by reference, and creates dummy arguments
  of the types that the User's Guide lists.
- The `DESCRIPTOR` built-in function passes a descriptor (the same class
  S, VS, SD, and UBS descriptors that PUT LIST uses).
- `OPTIONS(VARIABLE)` allows a call to supply more or fewer arguments.

A routine that VMS or another language calls knows nothing of R1, so an
internal procedure passed by value must need no static link. Sema marks
each block that reaches a variable, label, or procedure of a block
around it (`upLevel`, at every name that it resolves). Once the whole
program is analyzed, NOLINK rejects such a procedure. The `mixed`
program of the modules corpus links PL/I with MACRO and with FORTRAN
compiled by govax, each calling back into PL/I.

### 9.7 Testing

The golden files of each pass (`doforms`, `gotos`, `begins`, `procs`,
`args`, `functions`, `entries`, `foreign`) hold the statements, routines,
and MACRO code. The golden files of sema hold every message of the
phase. The corpus runs the following programs:

- `doforms`, `gotos`, and `selerr` (the ERROR condition for SELECT)
- `begins`, `procs`, and `args`
- `funcs` (every way that a value is returned, and `$STATUS`)
- `entries`
- `recurse` (a tree, Ackermann, Hanoi, and permutations)
- `mixed`, from the modules corpus

### 9.8 Status at the end of the phase

Non-local GOTO and the ERROR condition came with Phase 127 (section 11).
At the end of this phase, the following limits remained:

- The following are NOTIMPL: arrays with `*` bounds,
  `CHARACTER(*) VARYING` and `BIT(*)` parameters, structures with `*` extents,
  structure descriptors in an ENTRY declaration, and an ENTRY statement
  whose RETURNS type differs from that of its procedure.
- A string of computed length, including the value of a `CHARACTER(*)`
  function, may be created only in an assignment, a PUT, or a RETURN.
- Omitted arguments in the middle of a list are not read.
- Up-level references walk the link at every use, until the Phase 131
  `/OPTIMIZE`.

## 10. Storage classes and based data

Beyond AUTOMATIC and STATIC (section 5), PL/I has the following kinds of
storage:

- variables with no storage of their own (BASED, DEFINED)
- storage that the program allocates and frees (ALLOCATE, FREE,
  CONTROLLED)
- pointers and offsets to reach that storage
- areas to put it in

This section describes how govax compiles them. Chapter 8 of
PLI-MANUAL.md covers the user's side, and Part A of
`docs/planning/PHASE-126 - PLI storage classes and based data.md` has
the survey.

The design can be summarized as follows: **a reference carries the
location of its storage (a locator, a base, or a generation). The IR
converts each reference into a location reached through a temporary
that holds that address, computed at the reference, so that every path
that reads or writes a variable works unchanged.**

### 10.1 Locators

POINTER and OFFSET values are longwords (`PointerValue`, `OffsetValue`,
and `IsLocator` in sema). Together with LABEL and ENTRY values, they are
`Noncomputational`: they allow only `=` and `^=`, and can be assigned
only from their own kind. In the IR, a locator is simply a longword
value, so stores, comparisons, arguments, and R0 need nothing new.

An offset is converted to a pointer by the address of its area
(`Relocate`: the value, if not null, plus or minus `ADDR(area)` in a
`When`). The conversion happens in the following cases:

- in an assignment (using the area of the value, or that of the target
  through `areaHint`)
- when an offset locates a based variable
- in the OFFSET and POINTER built-in functions

NULL() is 0, and so is the null offset. The reserved first longword of
an area keeps 0 from being the offset of any block.

### 10.2 Based references

Sema assigns every reference to a BASED variable (or to a member or
element of one) a `Locator`. This is either the locator written with
`->`, or the locator from the declaration, analyzed once in the
declaring block and marked for the static link of the block that uses it
(`locate`, `declaredLocator`, `usesLocator`). For example, P->Q->X is X
at the Q found at P. Every reference goes through `ref`, which does this.

The `symMem` function of the IR loads the locator into a temporary, and
returns a deferred location through it, with the offset and bit of a
member added. `placeOf`, `elemMem`, and the aggregate walks all call it,
so an element of a based array or a member of a based structure costs
nothing more than the load. A based CHARACTER(N) whose N is an
expression is a `Star` string. Its location is a temporary that holds
its address and the current value of N, in the same way as the slot of a
CHARACTER(*) parameter.

### 10.3 The heap and controlled generations

ALLOCATE and FREE of a based variable call PLIRTL_STORAGE in PLIGRTL
(`PLIG$ALLOCATE`, `PLIG$FREE`), which is built on LIB$GET_VM and
LIB$FREE_VM. Each block has an 8-byte header holding its size, so that
FREE releases what ALLOCATE obtained, regardless of what has changed
since.

A CONTROLLED variable works as follows:

- It has an anchor longword in `$DATA`, which holds the address of its
  newest generation.
- A generation is a heap block with a 16-byte header (the previous
  generation, the count, the extent, and a reserved longword). It is
  linked and counted in line at ALLOCATE, and unlinked at FREE.
- A reference loads the anchor, and raises the ERROR condition
  (`PLIG$ERROR` 5) if there is no generation.
- ALLOCATION reads the count, and ADDR returns the storage of the newest
  generation, or null.

### 10.4 Areas

An AREA is storage that the program manages (VAX-11 PL/I has no
ALLOCATE IN):

- Its first longword is set to zero when the area is created.
- It is assigned whole from an area of its extent (a `Move`).
- It appears in no expression.

Sample Program 18-1 of the User's Guide, an allocator written in PL/I
itself, is `arealloc.pli` in the corpus.

### 10.5 Defined variables and REFER

The location of a DEFINED variable is that of its base reference,
lowered at each reference so that the subscripts of the base follow
their variables (`definedMem`), and moved on by POSITION (in bytes, or
in bits for a bit overlay). The rules in sema are those of section 9.7
of the manual, plus the looser VAX-11 PL/I view of the storage of a base
when no rule matches (DEFMATCH).

In a BASED structure, a CHARACTER or AREA member with REFER is laid out
with no size. Each member after it carries the REFER members before it
(`ReferAfter`), and its location adds their lengths, read from their
objects through the same locator, to its constant offset
(`referSizes`). ALLOCATE computes the REFER elements, obtains the
constant part plus their sum, and stores each one in its object, in
order.

### 10.6 The storage built-in functions

SIZE is a constant, except for a string of run-time length. INT and
POSINT are a `Field` at the location of the storage, moved on by the
position: signed (EXTV) for INT, and zero-extended (EXTZV) for POSINT.
As pseudovariables, they are an `Insert` (INSV).

### 10.7 Testing

The golden files of each pass (`pointers`, `allocate`, `areas`,
`controlled`, `defined`, `refer`, `storfns`) hold the types, every
message, the statements, and the MACRO code. The corpus runs `pointers`,
`heap`, `areas`, `control`, `ctlerr` (no generation), `defined`, `refer`,
`storfns`, `arealloc`, and `treeheap`. The `common` program of the
modules corpus shares storage with FORTRAN COMMON blocks compiled by
govax and with a MACRO psect.

### 10.8 Status at the end of the phase

The ERROR condition has been the PL/I condition since Phase 127
(section 11). READ SET belongs to Phase 129. The following were NOTIMPL:

- a REFER array, bit string, or VARYING string; REFER in an array of
  structures or in a union; and such a structure used whole
- AREA(*) parameters, and AUTOMATIC areas of computed extent
- arrays with computed bounds in BASED and CONTROLLED structures (and in
  AUTOMATIC ones)
- a defined variable with computed extents

Abbreviations other than ALLOCN and PTR (BIN, DEC, CHAR, ...) were not
recognized.

## 11. Conditions and ON-units

Conditions are the exceptions of PL/I: a division by zero, an overflow,
the end of a file, an error that the run-time library finds, or a
condition that the program signals. The statements work as follows:

- An ON statement establishes an ON-unit, a block of code that runs when
  the condition occurs in the block or in anything that the block calls.
- REVERT cancels an ON-unit.
- SIGNAL raises a condition.

An ON-unit may end normally, go to a label outside itself, stop the
program, or pass the condition on. This section describes how govax
builds conditions on the VMS condition handling mechanism. Chapter 9 of
PLI-MANUAL.md covers the user's side, and Part A of
`docs/planning/PHASE-127 - PLI conditions.md` has the survey.

The design can be summarized as follows:

- **A block with ON statements puts the PLIGRTL condition handler in its
  frame, where VMS looks for one.**
- **The block keeps a small table of its ON-units at the top of its
  frame, which the handler reads.**
- **Everything else, from ONCODE to non-local GOTO, follows from the VMS
  signal and mechanism arrays and from `$UNWIND`.**

### 11.1 VMS condition handling in brief

When the VAX raises an exception (an integer overflow, or a floating
fault), or a program calls LIB$SIGNAL, VMS creates a *condition*. This
consists of a 32-bit condition value and a *signal array* (its count, the
value, the arguments of the condition, and the PC and PSL). VMS then
walks the call frames outward from the one in which the condition
occurred, following the saved FP of each frame. It calls the routine
whose address a frame holds in its first longword, `0(FP)`, which is the
*condition handler* of that frame.

The handler receives the signal array and a *mechanism array*. The second
longword of the mechanism array is the frame to which the handler
belongs, its *establisher*, and the third is the *depth*, the number of
frames below the establisher at which the condition occurred. The handler
responds in one of three ways:

- It returns SS$_CONTINUE: the program continues where it was.
- It returns SS$_RESIGNAL: VMS tries the next frame out.
- It calls `$UNWIND`, to have frames removed when it returns.

If no handler accepts the condition, the VMS catch-all handler writes the
message and a traceback, and ends the image for a severe condition. The
govax `internal/corevms` package does all of this as VMS does (Phase 70
and earlier).

### 11.2 The ON-unit table and the handlers

Sema (`sema/conditions.go`) does the following:

- It assigns each condition its PLIGRTL number (`CondCode`:
  ANYCONDITION 1, ENDFILE 2, ..., ZERODIVIDE 12).
- It assigns each ON statement of a block a cell of the table of the
  block (`On.Cell`, counted in `Block.OnCells`).
- It makes every ON-unit a nested block: either a begin block as
  written, or one that sema builds around a single statement while the
  declarations are read (`wrapOnUnit`). The ON-unit is therefore a
  routine of its own (`OUTER.ON$n`), with the frame of the establishing
  block as its static link.

The table is at the top of the frame, where the layout from sema leaves
room before the variables (`Block.OnTableSize`):

```text
 -4(FP)           n, the number of cells
 -4-16n(FP)+16k   cell k: the condition's number (0, empty)
                          its file's cell, or VAXCONDITION's value
                          the ON-unit routine's address
                          a longword reserved
```

The IR (`ir/lowercondition.go`) writes the entry code:

1. `SetHandler` puts `PLIG$HANDLER` (or, for a main procedure,
   `PLIG$MAIN_HANDLER`) at `0(FP)`, with `MOVAB G^...,(FP)`.
2. The count is stored.
3. The first longword of each cell is cleared.

An ON statement generates the routine for its ON-unit, and calls
`PLIG$ON(cell, condition, qualifier, routine)`. That routine empties any
other cell of the block for the same condition and qualifier, and fills
in its own. REVERT calls `PLIG$REVERT(condition, qualifier)`. The end of
the frame ends all of them. A block with no ON statements has no
handler, so VMS skips it. This implements the PL/I dynamic rule: the
search goes from the block in which the condition occurred to the block
that called it.

`PLIG$HANDLER` (`plirtl_condition.mar`) first classifies the condition
(`CLASSIFY`), determining the following:

- the identity of the value, without its severity and control bits
- its PL/I condition, from a table of the values that each condition
  stands for: the hardware traps and faults, the `PLI$_` values that
  SIGNAL uses, and the MTHRTL floating overflow and underflow
- for a file condition, the file, from its signal array

It then searches the cells of the frame (`SEARCH_FRAME`) in the order
that the User's Guide specifies:

1. a VAXCONDITION ON-unit for exactly that value
2. the ON-unit for the PL/I condition itself (for a file condition, the
   one for the same file)
3. the ANYCONDITION ON-unit

It calls the ON-unit through `CALL_UNIT`, using `CALLG` with the
argument list of the handler itself, and with R1 set to the FP of the
establisher. The ON-unit therefore sees the variables of its block, and
its AP is the value that ONARGSLIST returns.

### 11.3 Condition information in an ON-unit

The entry code of every ON-unit saves its AP (`$ARGLIST`). ONCODE,
ONARGSLIST, ONFILE, and ONKEY in the ON-unit, or in a begin block inside
it, reach that slot through the static links (`onArgs`). Anywhere else,
sema replaces them with constants: 0, a null pointer, and the null
string.

- ONCODE is `PLIG$ONCODE`: the value from the signal array or, for the
  ERROR condition as PLIGRTL signals it (see below), its cause.
- ONFILE and ONKEY copy the name or the key of a file condition from its
  signal array (`PLIG$ONFILE`, `PLIG$ONKEY`).

A file condition carries four arguments after its value:

- the name of the file, by descriptor (for the message, and for ONFILE)
- the *cell* of the file: an external longword in a section named for
  the file, which identifies it and holds the address of its control
  block (section 12)
- flags (1 for a SIGNAL statement, whose ONFILE is the null string)
- the key

### 11.4 Leaving an ON-unit

An ON-unit can end in the following ways:

- **Normally.** `CALL_UNIT` returns SS$_CONTINUE, and the program
  continues where it was. A floating fault (overflow, underflow, or
  division by zero) leaves its instruction incomplete, so continuing
  would run the instruction again and fault again forever. `CALL_UNIT`
  therefore moves the PC in the signal array past the instruction, as
  after a trap. It uses `SKIP`, which knows the length of each
  instruction that can fault, from a table of their opcodes and operand
  sizes, and the operand specifiers decoded by the VAX addressing modes.
- **RESIGNAL.** `PLIG$RESIGNAL` finds the frame of the ON-unit by its
  saved PC (`UNIT_RETURN`, the instruction after the CALLG in
  CALL_UNIT), and sets a flag in the frame of CALL_UNIT, which then
  returns SS$_RESIGNAL.
- **GOTO.** A GOTO to a label of an outer block (from an ON-unit, a
  begin block, or a procedure, or through a LABEL value of another
  activation) is a *non-local GOTO*. The IR exports the block of the
  label from the outer routine (`Block.Exported`, labeled
  `ROUTINE.$Gn`, so that the nested routine can name it, `CodeAddr`).
  It then calls `PLIG$GOTO(address, frame)`, where the frame is the
  activation of the outer block, found by walking the static link.
  `$UNWIND` works only while a condition is being handled, so
  `PLIG$GOTO` (`plirtl_goto.mar`) puts a handler in its own frame and
  signals. That handler, the first one that VMS calls, counts the frames
  from the frame of `PLIG$GOTO` out to the target, and calls `$UNWIND`
  with the address of the label as the new PC. The handler of each frame
  removed is first called with SS$_UNWIND, so an ON-unit for
  VAXCONDITION(SS$_UNWIND) or ANYCONDITION can clean up.
- **A second condition inside an ON-unit.** The VMS search skips the
  frames that the search for the first condition examined. The PL/I
  search does not (Figure 17-7 of the User's Guide). The frame of
  `CALL_UNIT` therefore has a handler of its own, `NESTED_HANDLER`,
  which VMS calls before it skips those frames, and which searches them
  itself (`WALK_FRAMES`, from the frame of the first condition, found
  from the establisher and depth in its mechanism array, out to the
  establisher).

  Suppose that no ON-unit accepts the condition, and the establisher is
  the main procedure. The VMS search, skipping the frame of the main
  procedure, would never reach the defaults of `PLIG$MAIN_HANDLER`
  (section 11.5), and its last-chance handler would report the condition
  instead. (VMS 7.1 did so, for an ERROR ON-unit that filled the
  SYSPRINT page.) `NESTED_HANDLER` therefore applies itself the defaults
  that continue: the new page for ENDPAGE, FINISH, and the message for
  NAME. The ON-unit of an inner block needs nothing, because VMS
  continues to the frames outside it, including that of the main
  procedure.

### 11.5 Main procedure default handling and FINISH

A main procedure always has `PLIG$MAIN_HANDLER` and a table. After
searching its own ON-units, the handler applies the PL/I default action
to a condition that no ON-unit accepted:

- ENDPAGE and FINISH continue.
- UNDERFLOW writes the message for the condition as a warning, and
  clears the FU bit of the PSW in the PSL of the signal array, so that
  the instruction runs again and the VAX produces zero.
- A fatal ERROR runs FINISH and passes the condition to VMS.
- Any other condition raises ERROR, which is searched for in every frame
  from that of the condition outward (`WALK_FRAMES`, with the original
  signal array, so that ONCODE is the original value). If no ON-unit
  accepts it, it is reported in PL/I terms (`PLI_MESSAGE`:
  `%PLI-F-ERROR`, with the severity of the condition and the line of the
  PL/I condition) before the VMS catch-all handler writes its own
  message and the traceback.

FINISH is `PLIG$FINISH`, and it runs only once. It is called in the
following cases:

- STOP calls it before `$EXIT`.
- The END and RETURN of a main procedure call it before they put the
  value in R0.
- The main handler calls it for a fatal ERROR.
- An exit handler calls it at any other image exit. `PLIG$ON` declares
  this exit handler with the first FINISH ON-unit, and the SYSPRINT exit
  handler calls it first, so that the output of the ON-unit is written.

It walks every active frame with a PLI$_FINISH signal array of its own,
and the innermost FINISH ON-unit accepts it.

The compiled code or PLIGRTL raises the ERROR condition when it finds an
error (an unmatched SELECT, the END of a function reached, a conversion
of a string that is not a number, and so on) by calling
`PLIG$ERROR(code)`. This calls `LIB$SIGNAL` for `PLI$_ERROR`, with the
cause for the code as a second message (`PLI$_NOSELECT`, `PLI$_CNVERR`,
and two causes defined by govax). This is the chain that the VAX-11 PL/I
run-time library signals. If an ERROR ON-unit ends normally, the image
exits with `PLI$_ERROR`.

### 11.6 Testing

The condition values are the VMS values (`testdata/pli127`, a probe of
PLIMSG.EXE on the simh VAX). `vmsdef/plimessages.go` holds them, with
the govax message texts. The `conditions` golden file of sema holds every
message, and the `conditions` and `nonlocal` golden files of the IR and
codegen hold the tables, handlers, and calls. The corpus runs the
following programs:

- `conds`: the search, REVERT, VAXCONDITION, ANYCONDITION, RESIGNAL, and
  SIGNAL
- `oncode`: the built-in functions, and the argument list of Figure 17-2
- `nonlocal`: every kind of non-local GOTO, and SS$_UNWIND
- `onfaults`: floating faults, and Figure 17-7
- `finish` and `finerr`: the default action, and FINISH
- `errcodes`: the causes of ERROR
- `evaluate`: a recursive evaluator that recovers from each failure
- `deeptrace`: a traceback three levels deep

The programs that end in an unhandled condition show the PL/I report.

### 11.7 Status at the end of the phase

The I/O conditions come from stream I/O (section 12: ENDFILE, ENDPAGE,
UNDEFINEDFILE) and from record I/O (Phase 129: KEY), which signal them
through the file convention described above. The following are govax
choices, not confirmed against VAX-11 PL/I:

- the shape of the PL/I report
- the default message for UNDERFLOW
- the result of the normal end of an ERROR ON-unit
- running FINISH once, where the User's Guide describes loops

## 12. Stream I/O and PLIGRTL files

Phase 128 (`planning/PHASE-128 - PLI stream IO.md`) gave PL/I its files
and stream I/O:

- FILE constants and variables
- OPEN and CLOSE
- GET and PUT, with LIST, EDIT, and STRING
- the lines and pages of print files
- the conditions ENDFILE, ENDPAGE, and UNDEFINEDFILE, and the ERROR
  condition for a conversion

The part played by the compiler is small. It describes each file,
evaluates what a statement names, and calls PLIGRTL, which does the
rest. The library part is the following MACRO modules, which are new in
this phase:

- `plirtl_file.mar`: files and records
- `plirtl_stream.mar`: the statements, and LIST
- `plirtl_getlist.mar`: the input fields for LIST
- `plirtl_edit.mar`: format lists
- `plirtl_print.mar`: lines and pages

### 12.1 File blocks and the FCB

A file constant (`DECLARE REPORT FILE PRINT OUTPUT`, or SYSPRINT, which
a program uses without declaring) is a **file block**. This is a program
section named for the file, overlaid and global like a FORTRAN COMMON
block, so that every module that names REPORT shares one block. (The
block for an INTERNAL file is in `$DATA`.) Sema works out the
description of the file (`Description` in `sema/files.go`: the
attributes of Table 16-1, as bits that PLIGRTL also uses), and lowering
fills in the block (`fileCell` in `ir/lowercondition.go`):

```text
  +0   the FCB's address, 0 until the file is first opened
  +4   the declared attributes (STREAM 1, RECORD 2, INPUT 4, OUTPUT 8, ...)
  +8   ENVIRONMENT's options applied in this phase (IGNORE_LINE_MARKS,
       DEFAULT_FILE_NAME)
  +12  the file's name, a counted string (32 bytes)
  +44  DEFAULT_FILE_NAME's text, a counted string, if there is one
```

The address of the block is the identity of the file. It is used in the
following ways:

- It is what a FILE value holds (`FileValue`, a longword: a FILE
  VARIABLE, a FILE parameter, or a function returning FILE).
- It is the key for an ON-unit for `ENDFILE(IN)` (section 11.2).
- It is where ONFILE finds the name.

A file value must be able to name a file that is not yet open, so it
cannot be the address of the FCB, which does not exist until then. FILE
values may only be assigned, passed, and compared with `=` and `^=`
(otherwise, FILEUSE is reported).

The **file control block** (FCB) belongs to the library. It is
allocated with LIB$GET_VM when the file is first opened, linked on a
list, and kept for the life of the image, so that LINENO still answers
after a CLOSE, and a file opened again reuses it. It holds the
following:

- what the opening settled: the merged attributes, the line size and
  page size, and flags such as PRINT, INPUT, TERMINAL, and EOF
- the position in the file (line, page, and column)
- the line buffer, and the field buffer for GET
- the last RMS status
- the RMS blocks themselves: a FAB, a RAB, a NAM, the expanded name, the
  title, and the default name

The header of `plirtl_file.mar` lists every field. R11 holds the address
of the FCB throughout the stream modules.

### 12.2 Opening, closing, and records

`PLIG$OPEN(file, attributes, title, linesize, pagesize, env, dfn)` does
the following:

1. It merges the attributes of the OPEN statement with those of the
   declaration.
2. It adds the implied attributes (Table 16-2: PRINT implies OUTPUT and
   STREAM; no INPUT or OUTPUT means INPUT; and so on).
3. It checks for conflicts.
4. It opens the file: `$OPEN` for input, and `$CREATE` for output.

The name of the file is the TITLE value, or otherwise the name of the
file itself. SYSIN and SYSPRINT are first looked up as logical names,
and fall back to SYS$INPUT and SYS$OUTPUT (Table 16-3). The default
file type is `.DAT`, after DEFAULT_FILE_NAME.

A GET or PUT that finds the file unopened opens it in the same way
(`PLIG$$IMPLICIT_OPEN`), with STREAM and INPUT or OUTPUT. A failure
signals UNDEFINEDFILE for the file. If an ON-unit for the condition
returns normally after opening the file, the statement continues;
otherwise, ERROR is raised. The first opening also declares an exit
handler, which ends the line of each open file and closes it, however
the image ends. `PLIG$CLOSE` does the same for one file.

The lines of a stream file are records. Each line is kept in the buffer
of the FCB until it ends, and is then written with the carriage control
that positions it (`PLIG$$WRITE_LINE`). The FCB keeps the advance owed
before the next record: 1 for the next line, n after SKIP(n), 0 to print
over a line, and a pending form feed. How the advance is written depends
on the file:

- **A print file on a volume** consists of VFC records with two bytes of
  fixed control, PRN (as VMS print files have). The first byte is the
  number of line feeds before the record, or a form feed, and the second
  is a carriage return after it. The library points `RAB$L_RHB` at the
  two bytes. In this phase, the govax RMS was extended to write and read
  the control bytes of a sequential VFC record from `RAB$L_RHB` when a
  program supplies one (`put.go` and `get.go` in `internal/rms`). TYPE
  displays such a file as a terminal would, and CONVERT carries the
  control bytes over.
- **A print file on a terminal or a process-permanent file** (usually
  SYSPRINT) is written with FORTRAN carriage control, as FTNRTL writes
  it: ' ' for a new line, '1' for a new page, and '+' to print over a
  line.
- **Any other stream file** consists of plain records, one for each
  line, with a blank line written as an empty record.

### 12.3 Statement calls and state

A GET or PUT statement becomes three kinds of call, which
`ir/lowerstream.go` generates:

```text
  PLIG$IO_BEGIN(state, control, file, skip, line, prompt, format, args)
  PLIG$IO_PUT(state, descriptor)      once per data item, PUT
  PLIG$IO_GET(state, field, kind)     once per data item, GET
  PLIG$IO_END(state)
```

The arguments are as follows:

- `control` holds the bits of the statement: PUT (otherwise GET), LIST,
  EDIT, STRING, SKIP, LINE, PAGE, and above them the OPTIONS (NO_ECHO,
  NO_FILTER, PURGE_TYPE_AHEAD, CANCEL_CONTROL_O).
- `file` is the address of the file block or, for STRING, the
  descriptor of the string.
- `skip` and `line` are the values of those options, evaluated before
  the call.

`PLIG$IO_BEGIN` does the following:

1. It finds the FCB, opening the file if it must.
2. It checks that the statement may use the file (a PUT requires an
   output stream file, reported as NOTOUT or NOTSTREAM; the SKIP count
   must be in range, reported as INVSKIP).
3. It performs PAGE, LINE, and SKIP, in that order, wherever they were
   written (section 17.1.2.1 of the manual).

`state` is 96 bytes of the frame of the calling routine (`StateSize`;
the slot is "a GET or PUT statement's state"). The library keeps the
position of the statement there:

- the FCB and the control bits
- the string and position, for STRING
- the format list for EDIT, its arguments, the position in the list, and
  the counters of its groups
- the PROMPT for GET

The state lives in the frame of the caller rather than in the FCB,
because a statement can begin while another statement on the same file
is under way. For example, a PUT in an ENDPAGE ON-unit writes to the
file whose PUT signaled the condition, and each statement needs its own
position. The FCB records which statement is running (`F_BUSY`,
`FCB_BUSYSTATE`). A new statement on a busy file is reported as
RECURSIO only if the state of the busy statement is in a frame that is
still active above the caller of the new one (for example, a function
called by an item, which writes to the file). If the state is in the
frame of the caller itself, or in a frame that no longer exists, a GOTO
left that statement, and the new statement takes over the file.

### 12.4 LIST output and input

**PUT LIST** passes each item by descriptor, as section 7.10 describes,
and `PLIG$IO_PUT` converts it to characters as PL/I converts a value to
CHARACTER. The item is placed as follows:

- In a print file, an item goes at the next tab stop (columns 1, 9, 17,
  ...) that is at least one blank past the previous item.
- In any other file, an item follows one blank, and a CHARACTER item is
  written in apostrophes, with each apostrophe doubled (so that GET LIST
  can read it back).
- An item that does not fit in the rest of the line starts the next
  line.

A repetitive item, `(A(I) DO I = 1 TO N)`, is a DO loop around the calls
for the item. Sema represents it as a `DataDo`, and lowering lowers it like
any DO, with the state of the statement at hand.

**GET LIST** divides the work the other way. PLIGRTL only finds the next
field (`plirtl_getlist.mar`), according to the following rules:

- Blanks and a comma separate fields.
- A quoted string may cross lines, and its apostrophes are undoubled.
- `'1010'B` and its B2, B3, and B4 forms are recognized.
- Two commas enclose a null field.
- The end of the file raises ENDFILE.

The library returns the address and length of the field in a slot
(`$T2`, "a GET's field"), with R0 set to 1, or to 0 for a null field,
which leaves the target unchanged. The compiled code then assigns the
field to the target as a CHARACTER value of run-time length
(`getTargets`, through `storeHeld`). Every type of target, including
arrays and structures, is therefore converted exactly as an assignment
from a string would convert it, with the same CONVERSION and ERROR
conditions.

The one thing that the library must know about the target is `kind`:
whether the target is arithmetic. A bit-string field read into a number
supplies its value (`'101'B` is 5), and read into anything else
supplies its bits as 0s and 1s.

The following is from `files.ir`, for
`GET FILE(IN) SKIP(2) LIST(T, ...)`, with T a `CHARACTER(20) VARYING`
variable:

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

A conversion error in that assignment is reported with the file (in the
form that section 16.5.3 of the manual describes). `PLIG$ERROR` asks
`PLIG$$FIELD_FILE` for the FCB of the field that `PLIG$IO_GET` returned
last, and adds CONVFILE and FILENAME to the message.

### 12.5 EDIT: format lists as tables

Sema analyzes a format list (`sema/format.go`), creating a `FormatItem`
for each item. A `FormatItem` holds the following:

- its arguments, as FIXED BINARY(31)
- the picture, for a P item
- an iteration factor
- the items, for a group

The list is checked for the statement that uses it, because LINE, PAGE,
and TAB cannot be used in a GET, and no control item except X can be
used with STRING. An R item is replaced by the items of its FORMAT
statement, as a group. The FORMAT statement is analyzed once, and each
use is checked again. An R item that leads back to its own FORMAT
statement is reported as FORMATCYCLE.

Lowering compiles the list into a table in `$PDATA` (`FormatDatum`),
with 16 bytes for each entry:

- the kind
- flags
- the bits per digit, for a B item
- two arguments
- the picture block of a P item (section 8) or, at the start of a group,
  the number of entries to its end

An argument that is a constant is stored in the table. An argument that
is computed (`X(N)`, `A(N+1)`, or a factor `(N)`) is evaluated once, in
order, before the first item of the statement, into a vector in the
frame, and the table holds its index. In the IR dump, `$n` is such an
index, and `<2>` is a factor:

```text
  datum $K10   format (<2> F<5,1> ) X<$0> (<$1> A<$2> ) (<1> B4<8> E<10,2> P<$K9> TAB<2> LINE<3> PAGE ) end
```

NEXT_ITEM in `plirtl_edit.mar` walks the table for each data item:

- It runs the control items that it meets (X, COLUMN, SKIP, LINE, PAGE,
  TAB).
- It enters and repeats groups (a factor of 0 or less skips a group).
- At the end of the list, it starts the list again, so
  `PUT EDIT(A, B, C) (F(5))` uses F(5) three times.

A list with no data item at all raises ERROR, with INVFORMAT. The data
items produce output as follows:

- A and B truncate a string on the right.
- F rounds half away from zero, and E writes d+1 digits.
- P goes through `PLIG$PIC_EDIT`.
- A number too wide for its field is truncated on the left (section
  17.3.1 of the manual).

On input, an item reads the width of the field in characters (on a
short line, the field is padded with blanks), and hands the characters
over as GET LIST fields are handed over. For F and E, blanks are dropped,
and the point is placed d digits from the end when the field has none.

### 12.6 Print files: lines, pages, and ENDPAGE

A print file counts its lines and pages (`plirtl_print.mar`). LINENO,
PAGENO, and the PAGENO pseudovariable are `PLIG$LINENO`, `PLIG$PAGENO`,
and `PLIG$SET_PAGENO`. Every move down the page goes through
`PLIG$$NEW_LINE`, so ENDPAGE has a single source:

- The first move past the last line of the page (SKIP, LINE, a full
  line, or an EDIT item) goes to the line after it, and signals ENDPAGE
  for the file.
- The rest of that move is dropped. This is the IBM rule; the text of
  the VAX-11 manual contradicts itself and does not settle the question.
  The interrupted statement therefore continues wherever the ON-unit
  left the file.
- No ENDPAGE is signaled again until a new page begins.

With no ON-unit, the handler of the main procedure (section 11.5) begins
a new page (`PLIG$$DEFAULT_PAGE`). An ENDPAGE raised by a SIGNAL
statement has no default action.

### 12.7 PUT STRING and GET STRING

STRING passes the descriptor of the string in place of the file (class
VS for a VARYING target). `PLIG$IO_BEGIN` creates an FCB for the string,
for the duration of the statement (allocated with LIB$GET_VM, with the
fields of an FCB but without the RMS blocks). The buffer of this FCB is
the string itself, and its line size is the length of the string, so
every LIST and EDIT routine works on it unchanged. A new line on the string,
writing past its end, or reading past its end raises ERROR, with
ENDSTRING (`STRING_ERROR`). `PLIG$IO_END` sets the length of a VARYING
target, or pads a fixed-length one with blanks, and frees the FCB.

### 12.8 The terminal

Two rules make SYSPRINT and SYSIN on a terminal behave as a person at
the terminal expects (`PLIG$$FLUSH_LINE`, `PLIG$$MARK_REPLIED`):

- **Partial lines are shown at the end of each PUT.** This applies to a
  print file on a terminal (FTN carriage control, so SYSPRINT or any
  file declared PRINT); a plain STREAM file waits for the end of its
  line. The line is shown as far as it goes, although it has not yet
  ended, with '$' carriage control the first time (no carriage return
  after it), and NUL control for later parts. So
  `PUT SKIP LIST('Name?'); GET LIST(NAME);` shows the question before
  the GET reads, and the line of a PUT appears before the messages of an
  error, not after them.
- **Input ends a partial line.** A line read at the terminal, by a GET
  or a record READ, ends such a line on the screen. The rest of the line
  is therefore written on a new line ('$'), and its end needs no record. A
  message that the default handling of the main procedure lets through
  (the UNDERFLOW warning, or a condition that it resignals for VMS to
  report) has the same effect.

A line shown whole that nothing ended (a SKIP after a prompt, with no
reply) is ended by an empty '+' record, which supplies the carriage
return that its '$' omitted (`PLIG$$WRITE_LINE`; unconfirmed). The
PROMPT option of GET is the prompt of the RAB (`RAB$L_PBF`), and the
other OPTIONS set the terminal bits of the RAB, which the govax terminal
does not yet honor.

### 12.9 Testing

- **Sema and IR golden files:** `files.pli` in
  `internal/pli/sema/testdata` and `internal/pli/ir/testdata`: file
  blocks, OPEN and CLOSE, every statement form, repetitive items, format
  tables, and the messages.
- **The corpus** (`testdata/pli`, run by `TestPLIPrograms`): `files`,
  `undeff`, `putlist`, `getlist`, `getmarks`, `asking`, `putedit`,
  `getedit`, `pages`, `strio`, `cnvget`, `putl`, and `payroll`. The
  runner uses the following files for a program:
  - `name.dat` is its input file.
  - `name.in` is typed at its terminal.
  - `name.type` lists files that it writes, which the runner TYPEs into
    the output, so that the PRN control of a print file is checked as
    the terminal shows it.

  The examples in the manual that show output (PUTE, GETS, GSTR, PUTL)
  are all included, with the output from the manual as their expected
  output.
- **RMS:** the tests in `internal/rms` of VFC records with `RAB$L_RHB`,
  and of how TYPE displays PRN records.

### 12.10 Status at the end of the phase

- Record I/O, the other ENVIRONMENT options, and the KEY condition
  belong to Phase 129 *(done: section 13)*.
- NO_ECHO, NO_FILTER, PURGE_TYPE_AHEAD, and CANCEL_CONTROL_O reach RMS,
  but the govax terminal ignores them.
- The normal return of an ERROR ON-unit from a conversion error in a GET
  ends the image, as every ERROR that the library raises does, whereas
  section 16.5.3 of the manual suggests continuing with the next item.
- A GOTO out of an ON-unit during a STRING statement leaves its FCB
  allocated *(resolved in Phase 135: the next STRING statement releases
  it; see section 19.12)*.
- The following are govax choices, unconfirmed: the layout of LIST
  output where the manual shows none, the movements for ENDPAGE, and
  the flushing of terminal output.

## 13. Record I/O and ENVIRONMENT

Phase 129 (`planning/PHASE-129 - PLI record IO and files.md`) gave PL/I
its record files:

- READ, WRITE, REWRITE, and DELETE on RMS sequential, relative, and
  indexed files
- keys, and the KEY condition
- the ENVIRONMENT options
- sharing
- the file-handling built-in subroutines

As with stream I/O, the part played by the compiler is small, one call
for each statement, and PLIGRTL does the work, in three new modules:

- `plirtl_record.mar`: the statements and keys
- `plirtl_env.mar`: ENVIRONMENT
- `plirtl_filebif.mar`: the built-in subroutines

The opening code in `plirtl_file.mar` was extended to create and open
record files.

### 13.1 One call per statement

A stream statement makes several calls, because its items are converted
one at a time (section 12.3). A record statement moves one record, with
no conversion of its data, so it makes one call, with the same shape for
all four statements (`ir/lowerrecord.go`):

```text
  PLIG$READ(file, control, data, key, keyto, options)
  PLIG$WRITE(file, control, data, keyfrom, 0, options)
  PLIG$REWRITE(file, control, data, key, 0, options)
  PLIG$DELETE(file, control, 0, key, 0, options)
```

`control` specifies which arguments are present and what the OPTIONS
are:

| Bits | Meaning |
| --- | --- |
| 0 | INTO or FROM |
| 1 | SET |
| 2 | KEY or KEYFROM |
| 3 | KEYTO |
| 4 and up | the Boolean options (MATCH_GREATER, MATCH_GREATER_EQUAL, FAST_DELETE) |
| 16 and up | the options with values |

The values of the options with values are in an **options block** of 16
bytes in the frame: the value of INDEX_NUMBER, the address of the
descriptor for FIXED_CONTROL, and the addresses of the two record ID
arrays. The `options` argument is its address.

The data is the INTO or FROM variable, passed by descriptor:

- A scalar CHARACTER VARYING variable has a class VS descriptor, whose
  length word the library reads or sets.
- The storage of any other variable is described as a fixed string of
  its bytes, class S, so that a structure is copied whole.

SET passes the address of the pointer variable, where the library stores
the address of its buffer.

The KEY value and the KEYTO variable are passed by descriptor, in
the type that the program wrote, because they are converted to or from
the type of the key, which only the open file knows: a record number for
a relative file, or the type that the XABKEY of an indexed file
specifies. The following is from `records.ir`, for
`DELETE FILE(F) KEY(N) OPTIONS(INDEX_NUMBER(N + 1), FAST_DELETE)`:

```text
  move $D2(12) = $K4(12)
  assign $D2+4 = addr(N)
  assign $T1 = add(N.L, 1.L)
  call PLIG$DELETE(addr(F), 65604.L, 0.L, addr($D2), 0.L, addr($T1))
```

65604 is ^X10044: KEY (4), FAST_DELETE (^X40), and INDEX_NUMBER in the
options block (^X10000). Sema (`sema/record.go`) checks in advance
everything that it can see:

- the options of each statement, and their combinations
- that the INTO variable is writable, and in storage of its own
- the OPTIONS that a statement accepts (the lists in section 18.1.5 of
  the manual)
- what the declared attributes of a file constant rule out

### 13.2 Positions kept by RMS

Section 18.1 of the manual defines a next record and a current record
for an open record file, with rules for how each statement moves them.
These are exactly the RMS record stream context after `$GET`, `$PUT`,
`$FIND`, `$UPDATE`, and `$DELETE`, so the library keeps no position of
its own.
It keeps only two FCB flags:

- whether there is a current record (for REWRITE and DELETE without KEY;
  otherwise NOCURREC)
- whether a SET buffer is outstanding (for REWRITE without FROM;
  otherwise NOFROM)

A keyed statement sets the RAC field of the RAB to KEY, and points KBF
at the converted key in the key buffer of the FCB. The statements map to
RMS services as follows:

| Statement | RMS services |
| --- | --- |
| READ | `$GET` |
| WRITE | `$PUT` |
| REWRITE | `$FIND`, then `$UPDATE` |
| DELETE | `$FIND`, then `$DELETE` |

The MATCH options set KGT and KGE in ROP for that statement. After a
WRITE, REWRITE, or DELETE, the library calls `$FREE` on the stream, so
that the lock on a record lasts for the statement, as section 13.2.3 of
the User's Guide specifies, not until the next RMS operation.

A record is read into the record buffer of the FCB, and then copied to
the INTO variable, or handed out by SET. A size that does not match
raises ERROR (`PLI$_RECORD`). The condition is signaled so that a normal
return from an ON-unit continues after the statement. This is the one
run-time ERROR that can be continued, because the description of ERROR
in chapter 15 of *Programming in VAX-11 PL/I* names "a READ statement
whose target is too small" as a case in which the program continues.

### 13.3 Keys

`plirtl_record.mar` converts keys itself, without help from the
compiler, because only the library knows the type of the key:

- **A record number** (`KEY_LONG`). The key may be a binary, packed, or
  floating value (with any fraction dropped), a bit string, or a
  character string read as a number. Anything else, or a value of zero
  or less, raises KEY with ONCODE `RMS$_KEY`. KEYTO returns RAB$L_BKT,
  which RMS sets to the record number of a relative file. For a
  fixed-length sequential file, the number is the byte offset of its RFA
  divided by the word-padded record size.
- **The key of an indexed file** (`KEY_INDEXED`). At the open,
  `PLIG$$INDEX_OPEN` counts the keys (a XABSUM, by `$DISPLAY`), checks
  that each one is a type listed in Table 18-2 (otherwise INVDATYP), and
  loads the XABKEY of the current index into the FCB (`LOAD_KEY`). The
  key is then formed as follows:
  - A string key is the value assigned to a CHARACTER string of the size
    of the key.
  - An integer key is the value, converted and range-checked.
  - A packed key is FIXED DECIMAL(2n−1).
  - The segments of a segmented key are filled from the string, in
    order. KEYTO gathers them back (`KEY_SEGMENTS`), and converts them
    to the type of the variable.
- **KEYFROM in a WRITE to an indexed file** (`PUT_INDEXED`). PL/I puts
  the key in the record (section 18.1.2 of the manual), so the library
  copies the FROM variable to its buffer, lays the key over the segments
  of the primary key there, and writes the copy. The variable of the
  program is left unchanged.

The statuses that mean that the key is wrong (RNF, REX, DUP, MRN, KEY,
KSZ, CHG, RFA, and EOF on a keyed read) raise the KEY condition, which
is signaled as the other file conditions are (section 11), with the key
as text for ONKEY, and the RMS status, which ONCODE returns.

### 13.4 ENVIRONMENT as data

ENVIRONMENT has 53 options, and most of them only set a field or a bit
in one of the RMS blocks. They are therefore data at both ends:

- **In sema**, one table numbers them (`envOptions` in
  `sema/environment.go`, in the order of section A.7 of the survey). The
  table records the kind of each option (a Boolean, an integer, a
  protection, a date or file ID variable, or a variable to store into)
  and when it applies, and sema checks every list against it.
- **In PLIGRTL**, the `OPTIONS` table of `plirtl_env.mar` has a row for
  each option, in the same order. Each row holds its kind, the block
  that it sets (FAB, RAB, XABPRO, XABDAT, NAM, or none), the offset and
  size of the field or its bit, and flags (a close option, an option
  with code of its own, on by default, or record files only). That table
  is Appendix C of the User's Guide, which maps options to RMS fields.

A list consists of longwords: the number of an option, then its value,
ended by 0.

- The list of an OPEN or CLOSE statement is built in the frame when the
  statement runs, because its values may be any expression. It is passed
  as the eighth argument of PLIG$OPEN, or the second argument of
  PLIG$CLOSE. The argument is optional, so a program compiled earlier
  still runs.
- The list of a declaration cannot run anything, because a statement in
  any module may open the file. It is therefore data in the file block,
  after the name and DEFAULT_FILE_NAME, and its values are constants or
  the addresses of static variables (`fileCell` in
  `ir/lowercondition.go`).

The following is from `environ.ir`, with notes added on the right:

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

The address of a static is a new kind of piece in the initial value of
a static (`AddrPiece`), which the code generator writes as `.ADDRESS`.

At an opening, OPEN_FILE in PLIRTL_FILE calls the following steps:

1. `PLIG$$ENV_MERGE` merges the list of the declaration and the list of
   the OPEN statement into the FCB (a bit for each option given, and a
   longword for each value). An option given in both lists with
   different values is reported as CONENVOPT. The step also checks the
   ranges (`RANGES`) and the conflicts (`CONFLICTS`, pairs of options).
2. `PLIG$$ENV_PREPARE`, before `$OPEN` or `$CREATE`, walks `OPTIONS`,
   setting fields and bits. It then handles the options with code of
   their own: the sharing defaults, the rules of the record format,
   APPEND, the protections and owner in a XABPRO, the dates in a XABDAT,
   and FILE_ID through the NAM.
3. `PLIG$$ENV_AFTER`, once the file is open, checks INDEXED, makes the
   index named by INDEX_NUMBER current, and stores the `_TO` variables.
4. At CLOSE, `PLIG$$ENV_CLOSE` merges the list of the CLOSE statement,
   and sets SCF, DLT, SPL, and TEF in FOP.

A failure at any step produces a `PLI$_` cause or an RMS status,
signaled as UNDEFINEDFILE. The other modules ask for the value of an
option with `PLIG$$ENV_VALUE` (SCALARVARYING, RECORD_ID_ACCESS). Because
the FCB keeps the merged value of every option, DISPLAY can report them.

Three of the options required the govax RMS to do more (Decision 22):

- A `$CLOSE` from a program with TEF set in FOP truncates the file.
- A `$CLOSE` with SCF set submits the file to SYS$BATCH
  (`Context.SubmitBatch`).
- A keyed `$GET` or `$FIND` on a relative file honors KGE and KGT.

### 13.5 Record IDs, fixed control, and blocks

- **RECORD_ID** reads by RFA (RAC RFA, with the two elements of the
  array as RFA0 and RFA4). RECORD_ID_TO stores the RFA that RMS leaves
  in the RAB.
- **FIXED_CONTROL** is RAB$L_RHB, set by every statement. It points to
  the variable of the program or, with none, to zeros for a WRITE, or to
  an area in the FCB where the control bytes of a READ are put aside.
  This is necessary because the govax RMS hands over the control bytes
  of a VFC record as the first bytes of the record when RHB is 0 (the
  DCL TYPE command relies on that).
- **BLOCK_IO** opens the file with FAC BIO. READ, WRITE, and REWRITE
  become `$READ` and `$WRITE` of blocks, with no record size checked.

### 13.6 The built-in subroutines and PLI_FILE_DISPLAY

CALL DISPLAY, EXTEND, FLUSH, NEXT_VOLUME, REWIND, and SPACEBLOCK are
`FileBuiltin` statements in sema. Each is lowered to a call of `PLIG$`
followed by the name, with the file block and the argument
(`fileBuiltin` in `ir/lowerrecord.go`).

The structure for DISPLAY is passed by descriptor, as a fixed string of
its bytes. `plirtl_filebif.mar` fills a buffer from the FCB, from the
FAB, RAB, and NAM after a `$DISPLAY`, and from a XABPRO and a XABDAT. It
uses a table (`DISPLAY_TABLE`: the offset of each member and where its
value comes from), plus code for the members that need it (protections
as letters, the organization as SEQ, REL, or IDX, and the device bits).
It then copies as much as the structure can hold.

The declaration of the structure is the govax PL/I module
PLI_FILE_DISPLAY, which `%INCLUDE PLI_FILE_DISPLAY;` finds last, after
`/LIBRARY`, PLI$LIBRARY, and PLISYSDEF.TLB. `internal/pli/sysdef`
embeds the modules that govax supplies (`modules/*.pli`), and
`pliModuleSearch` in dclcmd reads them. The manuals name the members but
not their order, so the layout is a govax choice, and the `D_` offsets
in `plirtl_filebif.mar` must match it. `TestDisplayOffsets` in sema lays
out the module as the compiler does, and checks every offset against the
MACRO source.

SPACEBLOCK needed the RMS `$SPACE` service, which govax lacked. `SysSpace`
in `internal/rms` moves the next block of a block stream forward or
back, and returns the number of blocks moved in STV.

### 13.7 Testing

- **Sema and IR golden files:** `record.pli` and `environ.pli` in sema,
  and in the IR, `records.pli` (every statement and option),
  `environ.pli` (the lists), and `filecells.pli` (an INTERNAL and an
  EXTERNAL file with the same name, each with a block of its own).
- **The corpus** (`testdata/pli`): `records`, `recerr`, `relfile`,
  `keyerr`, `indexed`, `envopt`, `recid`, `share`, and `bifs`; the
  examples from the manual, `manseq`, `manrel`, `manpart`, and `manidx`;
  and `partfile` (the example in chapter 11 of PLI-MANUAL.md). For a
  program with a `name.fdl` file, the runner creates an indexed file by
  CREATE/FDL before the program runs.
- **Other languages:** `TestPLIFortranShare` (`internal/console`)
  passes indexed and relative files between FORTRAN and PL/I programs.
- **RMS:** `TestFOPSubmitBatch`, `TestFOPTruncate`, and `TestSpace`.

### 13.8 Status at the end of the phase

- The tape options are accepted and ignored. *(Resolved in Phase 200.
  BLOCK_SIZE sets FAB$W_BLS. CURRENT_POSITION, REWIND_ON_OPEN, and
  REWIND_ON_CLOSE set the POS, RWO, and RWC bits of FAB$L_FOP. CALL
  NEXT_VOLUME calls `$NXTVOL`.)*
- MULTIBLOCK_COUNT, MULTIBUFFER_COUNT, READ_AHEAD, WRITE_BEHIND, and the
  check options are set in RMS blocks that the govax RMS does not use.
- SPOOL had no print queue. *(Resolved in Phase 161: the RMS `$CLOSE`
  service prints the file of a SPOOL option on SYS$PRINT, if that queue
  exists.)*
- A computed Boolean in the ENVIRONMENT of an OPEN statement, and BIT
  and picture KEYTO variables, are NOTIMPL.
- Several rules are govax choices, where the lost pages of the User's
  Guide would have specified them: the range of OWNER_GROUP, the
  variables of a declaration, the layout of the record ID array, and the
  layout of PLI_FILE_DISPLAY.

## 14. VMS: modules, services, and `*` extents

Phase 130 (`planning/PHASE-130 - PLI and VMS.md`) gave PL/I what Part
III of the User's Guide shows a program using to work with VMS:

- the govax definition modules: constants, structures, and a
  declaration for each system service and LIB$ routine
- omitted arguments
- parameters with `*` extents, passed by the descriptors of the calling
  standard
- the handlers, ASTs, and exit handlers that are PL/I procedures that
  VMS calls

### 14.1 Modules generated from tables

`internal/pli/sysdef` generates every module the first time any module
is requested (`sync.OnceValue`), because most compilations include none.
No module is DIGITAL's text, which govax neither has nor copies. Each
one is generated from govax tables, or written from the description in
the manuals of what a module holds.

- **Constants.** `vmsdef.DefinitionFamilies` maps a module to the name
  prefixes that it holds (`$SSDEF` `SS$`, `$IODEF` `IO$`, ...), with
  each name assigned to its longest matching prefix, and
  `vmsdef.DefinitionConstants` gathers their values. The FORTRAN modules
  (`INCLUDE '($SSDEF)'`, as PARAMETERs) read the same table, so a family
  added there reaches both languages. A PL/I module has one
  `%REPLACE NAME BY value;` statement on each line, with the value as a
  signed decimal number, so a mask with bit 31 set converts to FIXED
  BINARY(31) unchanged. A name defined by `%REPLACE` is a constant, which
  is why a STATIC INITIAL can use `JPI$_BUFIO` (19-9 in the User's
  Guide).
- **Structures**, written by hand in `modules/`: `$STSDEF`, and the
  three based structures of `$CHFDEF`, after the constants of their
  families, less any name that a structure uses for a member.
- **Entries**, from `services_generated.go` and `routines_generated.go`.

`Library` lays out the modules as a text library, with every time in it
set to the fixed `LibraryTime`, and `mkpligsysdef` writes the library to
a host file. The command `go generate ./internal/sysdeflib` runs
`mkpligsysdef` to write the committed copy, which the system volume
carries as `SYS$LIBRARY:PLIGSYSDEF.TLB`. The library records the govax
version of the librarian that built it, and keeps that version until
the modules change.

### 14.2 Service declarations from the VSI text

`internal/pli/sysdef/gen`, run by hand, reads the VSI System Services
Reference Manual and RTL Library (LIB$) Manual as text. For each
service or routine, it reads the following:

- the Format line: the arguments, in brackets if optional, nested or
  not, with `[p1]...[pn]` as one repeated argument
- the argument blocks: OpenVMS usage, type, access, and mechanism
- for LIB$ routines, the Returns block

The texts are untidy in ways that the reader must tolerate:

- A format may name several services (`SYS$FAO` and `SYS$FAOL`), or
  carry the name of a JSB entry point.
- The prose for an argument may contain a table headed "Description".
- A block may lack a label, or leave a value blank.
- The arguments of a W service are those of its base service.

The services are trimmed to the arguments of the govax `$name_S` macros,
so that nothing that VSI added after VMS 7.3 is declared. Only five
items for each argument are kept, and none of the prose.

`descriptorFor` in `services.go` converts an argument into a descriptor,
by Tables B-1 and B-2 of the 1983 manual:

- **By value:** `FIXED BINARY(31) VALUE`; for a mask,
  `BIT(32) ALIGNED VALUE`; for an AST parameter, `ANY VALUE`; for an
  address, `POINTER VALUE`.
- **By descriptor:** `CHARACTER(*)`.
- **A procedure:** `ENTRY VALUE`.
- **By reference,** according to the type: word, byte, longword,
  quadword time, address range, address, floating, and `ANY` for
  anything else.

`serviceLines` then writes the module, with the following conventions:

- lowercase, as the manuals print their modules
- a comment for each descriptor
- `options(variable)` only when an argument may be omitted
- the `%include` statements of Table 19-3 after the declarations

Trailing P1 to Pn arguments collapse into one `ANY VALUE` (none for
`$QIO`, whose AST parameter already is one). Overrides supply what VSI
does not document (`$TRNLOG`, `$CRELOG`, `$DELLOG`, `$CANWAK`, and the
RMS services) and what the manuals print differently. Tests check the
table against the govax macros, and against the ten modules that the
manuals print.

### 14.3 Omitted arguments

The parser reads an empty argument, before or after a comma, as
`ast.Omitted`. Sema allows it only in a call of an OPTIONS(VARIABLE)
entry (otherwise OMITTEDARG), and the IR puts `$0` in the argument list.
A system service or LIB$ routine reads a zero address as an argument
that was not supplied.

### 14.4 `*` extents: descriptors at entry

A parameter with a `*` extent obtains the extent of its argument from a
descriptor, which its procedure reads once, at entry, into its frame
(`ir/lowerstar.go`, and `parameters` in `ir/lower.go`):

- **`X(*)`, class A.** The slot holds DSC$A_POINTER, the address of the
  first element, so the whole array passed by reference is a FORTRAN
  array. Beside it are the address of the descriptor, A0 (the address
  of element (0, ...)), and a stride for each dimension in elements.
  The strides are computed from the multipliers by rows, or by columns
  when DSC$V_FL_COLUMN is set, as the FORTRAN `%DESCR` sets it. An
  element is `@A0(FP)[index]`. DIMENSION, LBOUND, and HBOUND read the
  descriptor where they are used. The descriptor of a caller is a
  prototype in `$PDATA` (FL_COEFF and FL_BOUNDS, with the multipliers
  and bounds), copied to the frame, with its pointer and A0 set at the
  call.
- **`CHARACTER(*) VARYING`, class VS.** The type has its own flag,
  `MaxStar`, because `Star` means "no length word". The slot holds the
  address of the string and DSC$W_MAXSTRLEN. Everything that needs the
  maximum length of a VARYING string (assignment, the VS descriptors
  created for DESCRIPTOR, READ INTO, KEYTO, PUT STRING) calls
  `maxLength`.
- **`BIT(*)`, class UBS.** The slot holds the address, the length in
  bits, and DSC$L_POS, which becomes the Bit of the location of the
  parameter, so a bit string inside a byte is passed by reference.

The following remain NOTIMPL:

- arrays of structures, of unaligned bits, or of strings of `*` length,
  with `*` bounds
- structures with `*` extents
- use of a whole `*` array other than as an argument

### 14.5 Procedures that VMS calls

Nothing new was needed for AST routines, exit handlers, or
LIB$ESTABLISH handlers. The first longword of the ENTRY value of an
external procedure is its address. The VMS handler search crosses the
frame of an AST into that of the interrupted program, where
PLIG$HANDLER finds its ON-units.

Sema adds the ESTABLISH warning (`checkEstablish`), for LIB$ESTABLISH or
LIB$REVERT in a block whose frame already has a handler at 0(FP): a
block with ON statements, or the main procedure (where PLIG$MAIN_HANDLER
is always present). The probe `testdata/pli130` asked VMS what happens
around an AST. An unwind out of an AST ends it, and the next AST is
delivered at once (Phase 135 made `finishUnwind` in govax do the same).

### 14.6 Testing

- **sysdef:** Every module compiles, alone and all together, through
  the real compiler. Tests check the service table against the govax
  macros, the printed modules, the includes of Table 19-3, and the calls
  in the manuals. Five LIB$ modules are checked whole, and a STATIC
  INITIAL from `$JPIDEF` is tested.
- **Sema and codegen golden files:** `foreign` (omitted arguments,
  POINTER VALUE), `bounds`, `establish`, `stararrays`, `starvarying`,
  and `starbits`.
- **The corpus:** `omitted`, `orion`, `settimer`, `mailbox`, `argpass`,
  `libcalls`, `handlers`, `starvary`, and `starbits`, and the module
  programs `starargs` (PL/I, FORTRAN, and MACRO passing descriptors in
  each direction) and `vmsinfo` (the end-to-end program, with a FORTRAN
  object library).
- **The probe:** `TestPLI130Probe`, to be checked against the VMS run
  once there is one.

### 14.7 Status at the end of the phase

The following remained open:

- the VAX run of the probe, and with it, whether the govax handling of
  an unwind out of an AST matches that of VMS
- whether FTNRTL should answer to the VMS `FOR$` names (`FOR$SECNDS` in
  the User's Guide)
- STR$, OTS$, and MTH$ modules
- the services that only the VMS 5.0 manual documents, whose scanned
  text is too noisy to read
- the `*` extents listed above that remain NOTIMPL, and the operation
  temporaries that a BIT(*) value requires (4 KB, its maximum)

## 15. The optimizer

Phase 131 (`planning/PHASE-131 - PLI optimizer.md`) gave PL/I the
`/OPTIMIZE` qualifier, which is now the default for the PLI command. Part
A of the phase doc, a survey, measured where five kernels
(`testdata/opt131/kernels`) spend their instructions, and rewrote their
MACRO code by hand to see what the passes could gain. The corpus itself
spends most of its time in PLIGRTL, so it serves as the correctness
test, not as the measure. Each pass is a file of `internal/pli/opt`
whose comment works a PL/I example through it.

Sections 15.1 to 15.5 describe the optimizer as Phase 131 left it. Phase
205 then added passes, rewrote the register allocator, and added
inlining. Section 15.6 describes those changes. Where it differs from
the earlier sections (the order of the passes, the instruction passes,
and the registers), section 15.6 describes the present compiler.

### 15.1 Position in the compiler

The optimizer has two halves:

- **`opt.Passes`** work on the IR between lowering and the code
  generator. Each is followed by `ir.Check`, and a failure is a
  COMPILERBUG that names the pass.
- **`opt.CodePasses`** are the Peephole and Branches passes of `macgen`,
  shared with FORTRAN. They work on the instruction list of a routine
  (`macgen.Code`), which the code generator hands them through
  `codegen.Options.Improve`. Each is followed by `Code.Check`.

Some forms belong to lowering and to the code generator themselves, and
are written only under `/OPTIMIZE` (`ir.Options.Optimize`,
`codegen.Options.Optimize`), so that the `/NOOPTIMIZE` output and every
golden file remain unchanged.

### 15.2 The analyses

- **The graph** (`graph.go`) comes from `internal/flow`, which the
  FORTRAN optimizer now shares. It provides dominators, by the method of
  Cooper, Harvey, and Kennedy, and natural loops. The entry points of a
  PL/I routine are the first block, the prologue of each ENTRY
  statement, each exported block (the target of a non-local GOTO), and
  LABEL-valued blocks that nothing else reaches. A GOTO through a LABEL
  variable may go to any LABEL-valued block.
- **Places** (`places.go`) are a frame slot or a STATIC variable with a
  range of its bytes, constant data, or *Anywhere* (reached through an
  address). A DEFINED variable or a UNION member is the slot of its base
  at its offset, so overlap is a matter of bytes. An Anywhere place
  reaches only what an address can: slots whose addresses are taken,
  STATIC and EXTERNAL data, and other addresses. Types never separate
  places, because VAX PL/I allows a based variable of any type to
  overlay any storage.
- **Effects and the Summary** (`effects.go`) record what a statement
  reads, writes, and calls, and whether it can raise a condition. The
  Summary covers the whole compilation:
  - the outer slots that each routine reaches, through what it calls and
    the ON-units that it establishes
  - which slots ON-units can see
  - which slots have their addresses taken
  - which addresses go only to PLIGRTL, which touches them only during
    its calls
  - which routines need their static link

### 15.3 The passes

The passes run in the following order:

1. **rotate** (`rotate.go`). The test of a loop moves to its bottom,
   with a copy of the test on the way in (`ir.CloneCond`). The test is
   then joined to the block of the step, so that the branch pass can
   generate `AOBLEQ`, and the code generator can generate `ACBL`.
2. **forward** (`forward.go`, `deadcode.go`). This pass does the
   following:
   - It carries constants and copies forward within a block.
   - It carries a slot stored once with a constant across blocks.
   - It settles constant branches, and drops unreachable blocks.
   - It replaces a temporary that is read once with its value.
   - It removes dead stores into temporaries.

   The static link, the argument list of an ON-unit, and the ON-unit
   table are never treated as temporaries, because the condition handler
   reads them from the frame.
3. **linkage** (`linkage.go`). A parameter whose slot holds only a copy
   becomes `ir.Slot.Arg`, read as `@4(AP)`. The static link is saved and
   passed only where it is needed. The value of a longword function is
   returned in R0.
4. **common subexpressions** and **loop invariants** (`cse.go`,
   `invariant.go`). Both work on longword computations of the slots of
   the routine itself. Invariants go into a preheader. A computation
   that can raise a condition moves only from a block that runs on every
   iteration of a loop with no calls or ON-visible stores. The forward
   pass runs between rounds, to clear the copies that hoisting leaves.
5. **strength reduction** (`strength.go`). The index of a packed or
   character element, an induction variable times the size of the
   element, becomes a byte offset incremented with the loop.
6. **registers** (`registers.go`). The longword slots of the routine
   that are used most in loops become register cells (`ir.Slot.Register`,
   R6 to R11) for the whole run of the routine. The code generator keeps
   R0 to R5. A slot whose address goes only to PLIGRTL keeps its frame
   slot as a home, which is written before PLIG$ calls, and read back
   after any call that may write it.

The code generator has its own `/OPTIMIZE` forms (`optforms.go`):

- `BBS`/`BBC` for a bit test, and `BISB2`/`BICB2` for a constant bit
- `CMPB` and an indexed `MOVB` for one character
- `4(Rn)` for a based member
- comparisons of constants, settled at compile time
- `ACBL` for a BY loop with a variable step

Lowering has two of its own: a whole bit array filled by `MOVC5`
(`fillBits`), and `S = S || x` appended in place (`appendInPlace`).

### 15.4 Testing

- **Both ways.** Every corpus program, module program, and kernel runs
  both with and without optimization. Each must print its `.out` file,
  and the same output both ways. `go test -v` logs the gain for each
  program. `optforms`, `optloops`, and `optby` exist to catch mistakes
  that the passes make at their edges.
- **Unit tests.** Each pass has its own tests, in `internal/pli/opt`.
  `TestBoundsHold` checks the byte bounds of `macgen` against what MACRO
  assembles for every program, both ways. `TestAnalysesOnCorpus` runs
  the analyses on every program.
- **The corpus found most of the bugs.** It caught a runaway program, a
  dead store that was not dead, a word given a longword temporary, and a
  variable of an ON-unit kept in a register. Each was fixed with a test.

### 15.5 Results

| Kernel | Without | With | Change | The survey's hand version |
| --- | ---: | ---: | ---: | ---: |
| `matmul` | 931,817 | 400,088 | −57.1% | −68.8% |
| `sieve` | 2,657,575 | 678,323 | −74.5% | −76.5% |
| `interest` | 82,669 | 37,767 | −54.3% | −51.4% |
| `textk` | 485,581 | 328,382 | −32.4% | −38.3% |
| `nested` | 406,204 | 237,839 | −41.4% | −57.1% |
| `recurse` (corpus) | 418,761 | 267,767 | −36.1% | −31.3% (FIB alone) |

`matmul` and `nested` stop short of the hand versions:

- `matmul` would need the column of B walked by an incremented address
  (`(R3)` plus 160 on each iteration), which strength reduction leaves to
  the indexed mode.
- `nested` would need two things that the allocator does not do. FILL
  reloads its static link from the frame for each reference to J and
  TABLE in its parent (the link is not a register candidate, because
  nested routines walk it from the frame). A caller also receives the
  value of a function through a temporary (`MOVQ R0,$T1`) before using
  it.

The OPEN, CLOSE, and number editing routines of PLIGRTL were tuned by
hand in the same phase. That made the corpus 4% faster, both with and
without `/OPTIMIZE`.

### 15.6 The second round: fewer memory references

Phase 205 (`planning/PHASE-205 - PLI performance.md`) returned to the
optimizer. Its first measure was the number of memory references that a
program makes, and its second was the number of instructions. A memory
reference is one read or write of data, of any size. An operand in a
register, or a constant in the instruction itself, costs none.

Sections 15.1 to 15.5 describe the optimizer as Phase 131 left it, and
this section describes what changed. The passes now run in the order
shown below. `opt.Passes` lists the passes that work on one routine at a
time. `opt.Optimize` runs two steps that work on the whole program,
`constant sets` and `inline`, after `flatten`:

```text
rotate, flatten, constant sets, inline, words, forward, simplify, forward,
linkage, forward, simplify, forward, moves, common subexpressions, common
values, loop invariants, forward, loop invariants, forward, strength
reduction, loop elements, registers
```

The instruction passes `peephole`, `tests`, and `branches` follow
(`opt.CodePasses`). The file of each pass opens with an account in plain
language, written for a reader who has not studied compilers. The
account covers the following:

- what the pass is for
- a PL/I example, with its code before and after
- why the change is safe
- what the pass refuses to do

**Unshared value trees** (`unshare.go`). Lowering uses one `ir.Value`
node in several statements where that is convenient. For example, the
operand of ABS is one node in the test, the negation, and the use. The
passes change nodes in place, which is wrong whenever a change is right
for one statement and not for another. Each statement therefore receives
a copy of its trees before the passes run, and again before the register
allocator runs.

**New and changed passes.**

- **flatten** (`flatten.go`). Lowering hides tests inside statements
  (`ir.When`, for ABS, MAX, MIN, and MOD; section 7.9) and inside
  comparisons (a `Before` list; section 7.5). This pass converts each
  one into an ordinary block and branch, so that every later pass sees
  all the paths of a routine. No later pass encounters a `When` or a
  `Before`.
- **words** (`words.go`). A FIXED BINARY(15) or FIXED BINARY(7) variable
  that is touched only by whole reads and stores receives a longword
  slot, which always holds the value sign-extended. A read becomes a
  read of the longword. A store keeps its conversion to the declared
  width, so that FIXEDOVERFLOW is still raised, and then widens the
  result again (`cvt.L(cvt.W(x))`). Every later pass then treats the
  variable as a longword. The pass refuses the following variables:
  - a variable that PLIGRTL stores through
  - a variable that an ON-unit or a nested routine reaches
  - a variable that some path reads before assigning it (`unassigned`).
    Two bytes of storage that were never assigned still hold the value
    of some word, but four bytes do not necessarily hold a sign-extended
    word.
- **forward** (`forward.go`, `direct.go`). The pass now carries
  constants and copies across blocks, by a data-flow analysis over the
  graph (`forwardFacts`). A fact crosses from one block to the next only
  for a slot that no address reaches. The pass also stores the result of
  a conversion from packed decimal or floating point directly in its
  variable (`direct.go`). Lowering converts into a temporary and then
  copies the temporary, as it does for each item of a GET LIST.
- **simplify** (`simplify.go`, `ranges.go`, `flowranges.go`). This pass
  does the following:
  - It computes arithmetic on constants at compile time.
  - It gathers the constants of a sum where that cannot change an
    overflow. For example, `(X + 1) + 2` becomes `X + 3`, which
    overflows for exactly the same values of X. `(X + 5) - 3` becomes
    `X + 2` only if the range of X shows that neither form can overflow.
  - It moves the constant part of a subscript into the displacement of
    the element.
  - It settles a test where the ranges of its operands decide the
    result.

  A *range* is an interval that holds every value that a variable can
  have. A range is now known by place as well as by web (the register
  allocator, described below, defines a web). Each block has a range for
  each variable at its top, an assignment changes the range, and each
  way out of a test narrows the range by what the test established. In
  the body of `DO I = 1 TO 500`, for example, the range of I is 1 to
  500. The ranges are found by rounds that widen them, followed by two
  rounds that narrow them. In a widening round, a bound that keeps
  moving jumps to the next value that its variable is compared with.

  The ranges have three further effects:
  - `cvt.L(cvt.W(x))` is `x` where the range of x fits in a word. This
    is how the counter of a word loop to a constant limit is incremented
    by `AOBLEQ`.
  - A `/CHECK` test that can never fail is removed.
  - A MOD whose operand cannot be negative loses its correction for a
    negative remainder. (Lowering itself makes MOD by a power of two a
    mask, one `BICL3`.)
- **linkage** (`linkage.go`). The value of an ALIGNED bit-string
  function of 32 bits or fewer is now returned directly in R0, as the
  value of a longword function is.
- **moves** (`moves.go`). A string or structure of up to 64 bytes whose
  source and target cannot overlap is marked to be copied with `MOVQ`
  and `MOVL` instructions, which change no register. (`MOVC3` changes R0
  to R5, so a routine that uses it saves R2 to R5 on every call.) An
  assignment of one whole variable to another is marked in lowering
  (`ir.Move.Whole`), because the language forbids such variables to
  overlap.
- **common values** (`commonvalues.go`). The `common subexpressions`
  pass works inside one block. This pass finds a value that is
  *available* where it is computed again: every path to that point
  computed it, and nothing that it reads has changed since. (These are
  the available expressions of the textbooks, found block by block until
  nothing changes.) Such a value receives a temporary, `$Gn`. Each
  computation reads the temporary where the value is available, and
  elsewhere computes the value into the temporary first. No computation
  is added to a path or moved. The same pass handles storage that is
  reached through an address, under a stricter rule. Such a value is
  never carried from one statement or block to the next, and it is
  shared only where a statement reads it three times or more.
- **Guarded values** (`guardedValues` in `cse.go`). The right-hand
  operand of `&` or `|` in a test is evaluated only if the left operand
  did not settle the test, but the whole test is one terminator. A pass
  that computes a value "before the statement" must therefore never
  treat a right-hand operand as the place where the value is first
  computed. Three passes ask `guardedValues`: `common subexpressions`,
  `common values`, and `loop invariants`. Before this change,
  `IF N ^= 0 & 100 / N > 3 & 100 / N < 9` divided by zero under
  `/OPTIMIZE`. The defect dated from Phase 131.
- **strength reduction** (`strength.go`) and **loop invariants**
  (`invariant.go`) do more for subscripts:
  - Strength reduction selects the largest part of a subscript that is a
    constant times the variable of the loop, plus values that the loop
    does not change. If that part contains a multiplication, it becomes
    a temporary that is incremented beside the increment of the variable
    itself. For `B(K, J)` in a loop over K, `K*40 + J` is set before the
    loop and incremented by 40 on each iteration.
  - The additions and multiplications of a subscript now leave a loop
    from any block, as Decision 6 of Phase 131 allows, and not only from
    a block that runs on every iteration.
- **loop elements** (`elements.go`). An array element whose subscripts
  are fixed in a loop, and that the loop uses on every iteration, is
  held in a new temporary for the loop. The temporary is loaded in a
  preheader, and stored back on each edge that leaves the loop. The
  allocator then assigns the temporary a register. The pass refuses a slot
  with a second element in the loop, a slot whose address is taken, and
  a routine that a non-local GOTO can enter.
- **inline** (`inline.go`) is described below.
- **tests** (`tests.go`) is an instruction pass that belongs to PL/I
  alone, and runs between the two `macgen` passes. It removes a test of
  what the condition codes already show, and chooses a few shorter
  forms, such as `BLBS` and `BLBC` for a test of bit 0.

**The register allocator** (`registers.go`, `webs.go`) was rewritten. A
slot is no longer one candidate for the whole routine. Its stores and
loads are divided into *webs*. A web is a set of stores and loads that
can reach one another, and each web is a candidate of its own:

- Webs are colored by an interference graph (the method of Chaitin and
  Briggs) over R0 to R11, with conservative coalescing of copies. A
  FLOAT BINARY(53) web occupies two adjacent registers. The candidates
  are longwords, floating values, the addresses of parameters (loaded
  once at entry), and the static link.
- A register from R2 to R11 costs a save and a restore on every call, so
  a web receives one only if what it saves exceeds that cost.
- The scratch registers R0 to R5 are shared with the code generator. The
  allocator asks the code generator what each statement needs
  (`codegen.Survey`, a dry run), and tells it which scratch registers
  hold webs at each statement (`ir.Routine.Held`). The code generator
  counts its own needs exactly (`codegen/fit.go`), and computes part of
  an expression into the frame when too few registers are free.
- The survey is taken with the likely webs assumed to be in registers.
  After coloring, `settle` finds the statements for which that
  assumption was wrong, and reclaims a scratch register wherever fewer
  than two would be free.
- A slot whose address is passed to a run-time routine keeps its frame
  slot as a *home*. The home is written before the call, and read back
  after it.
- The value of a function stays in R0 (and R1, for a floating value)
  when nothing else needs the register before the value is used. A
  longword value is received as a longword, where the caller used to
  store R0 and R1 in the frame as a quadword (`ir/lowercall.go`).

**`/DEBUG`.** The debugger's table can name only one place for a
variable, so with `/DEBUG` the optimizer does less:

- Each declared variable is one web that is live everywhere, in one
  register for the whole routine.
- Declared floating variables stay in the frame.
- The `words` pass widens only the temporaries of the compiler.
- No element is held through a loop, and no call is expanded in line.

**Inlining** (`inline.go`) replaces a call with a copy of the blocks of
the callee:

- It runs on the whole program, callees first, after `flatten`.
- A routine of 64 statements or fewer is expanded at every call. An
  internal routine of up to 600 statements is expanded at its only
  call. An internal routine whose every call was expanded is removed.
- Every slot of the callee becomes a new slot in the frame of the
  caller. The copy is made by reflection (`copier`), so that no field of
  any statement type can be missed.
- A read of the static link becomes the link that the call passed. A
  parameter becomes its argument where the argument is a place that
  cannot move during the call. Otherwise, the address of the argument is
  stored in the new slot of the parameter, as a call would compute it.
- A callee that allocates space on the stack is expanded only if every
  return finds the space released (`stackBalanced`). A statement
  releases the space for its own strings of run-time length, so a callee
  that allocates only those qualifies. The space for an array with
  computed bounds is released only by the RET of its block, so a callee
  with such an array does not.
- Each expansion is checked with `ir.Check`, and undone if the check
  fails.
- The following are never expanded (`examine`, `refusal`):
  - the main procedure, and an ON-unit
  - a procedure with ENTRY or ON statements
  - a procedure that still has blocks or procedures of its own
  - a procedure that creates or uses LABEL values, or leaves by a GOTO
  - a procedure whose OPTIONS(UNDERFLOW) differs from that of its caller
  - a call through an ENTRY variable
  - a call of a routine from inside itself, directly or through another
    routine
- Nothing is expanded under `/DEBUG`, or in a program that uses
  ONARGSLIST or calls LIB$ESTABLISH or LIB$REVERT. Such a program can
  see how many frames lie between a condition and its handler.

A traceback must still show a row for the procedure. Each copied block
records whose code it is (`ir.Block.Inline`), and the record travels
through four layers:

1. The code generator brackets each stretch of copied code with two
   comments (`dbgtable.InlineBegin`, `InlineEnd`).
2. The govax MACRO assembler writes each comment as a routine begin
   record of the no-call kind, named `NAME%INLINE%line` or `%ENDINLINE`
   (`asm/compilerline.go`).
3. The debug symbol reader removes those records from the routines and
   keeps the stretches of addresses (`dbgsym/inline.go`).
4. The traceback shows a PC inside a stretch as the row of the callee,
   followed by a row for each expanded call (`TraceName.Callers`).

**String functions with constant tables.** PLIGRTL performs TRANSLATE,
SEARCH, and VERIFY with `MOVTC`, `SCANC`, and `SPANC`, which look up
each character in a table of 256 bytes (section 8.5). The routines build
that table at every call. Where the arguments that determine the table
are constants, lowering now builds the table at compile time
(`ir/lowerstringfns.go`, using the definitions in `internal/pli/strfn`)
and calls a `_T` entry, which receives the address of the table. The
table building in the routines themselves also became cheaper, because
it now moves a quadword at a time instead of a byte.

A program usually names its sets (`UPPER`, `DIGITS`) in STATIC variables
with INITIAL values, which lowering cannot treat as constants. A step
that works on the whole program, `constant sets` (`constsets.go`), finds
the INTERNAL STATIC character variables that meet two conditions:

- No statement stores into the variable.
- The address of the variable goes only to PLIGRTL arguments that the
  routine cannot store through.

A call of `PLIG$TRANSLATE`, `PLIG$SEARCH`, or `PLIG$VERIFY` whose set is
such a variable is rewritten to the `_T` form, with the table that
lowering would have built for a constant.

**Confined slots** (`confined.go`). A slot passed by reference used to
be *taken*, which means that it stayed in memory for its whole routine.
The Summary now reads each procedure of the compilation to see what the
procedure does with the address of each argument. An argument is
*confined* if the procedure only loads and stores through the address,
or passes it on to PLIGRTL or to a procedure that also confines it. When
such a call returns, nothing still holds the address. A slot that is
passed only to such procedures is not taken:

- The allocator keeps its frame slot as a home. The home is written
  before a call that is passed the address, and read back after a call
  that may store through it, exactly as for a slot passed to PLIGRTL.
- A web of such a slot receives no register if it is live at a label
  that a non-local GOTO reaches, because a call that leaves in that way
  skips the read back.
- The passes that treat a slot stored once as a constant (`forward`
  across blocks, and the induction variables of `strength reduction`)
  omit any slot that a call may store through (`Summary.givenWritten`).

**The slots that a run-time call touches** (`descriptors.go`,
`allocator.rtlTouches`). A slot whose address is passed to PLIGRTL keeps
a home in the frame, and every PLIGRTL call used to be assumed to read
every such slot. The allocator now applies the following rules:

- Lowering builds each descriptor just before the call that receives
  it, and reuses the descriptor slot for the next statement.
  `descriptorsHeld` therefore reads, from the statements of a block,
  which addresses a descriptor holds at each call.
- A call other than a stream I/O call touches only what it is passed.
- The stream I/O calls of a statement share its state block. That block
  is the only place where PLIGRTL keeps an address of the program
  between calls, and `PLIG$IO_BEGIN` clears it. A stream I/O call is
  therefore assumed to touch what the calls of its own statement were
  passed, up to and including itself (`allocator.ioGivenAt`). The
  allocator reads this from the block, because every such call names the
  state block as its first argument.
- The calls of a statement may be spread over several blocks, when an
  item contains a loop or a test. The calls outside the first block fall
  back on the old rule, and are assumed to touch everything that any
  stream I/O call of the routine is passed.
- `storesThrough` reports which arguments a routine may store through.
- When the allocator weighs a register, a run of calls that read one
  home costs one store, as it does in the generated code (`current` in
  `weigh`).

**Floating values whose addresses are passed** (`floatCandidates`). A
floating slot used to be refused a register if its address was an
operand anywhere, so a single `PUT LIST(TOTAL)` kept TOTAL in the frame
through every loop of its routine. A floating slot is now a candidate,
like a longword, if its address goes only to PLIGRTL or to procedures
that confine it (`Summary.given`). The allocator keeps a home for either
kind of slot in the same way. It copies a floating home as bits (`MOVQ`,
`MOVL`), so that a value that is not a valid floating number moves
without a fault.

**The stream statements of PLIGRTL.** Every GET and PUT statement begins
with `PLIG$IO_BEGIN` and ends with `PLIG$IO_END`. `PLIG$IO_BEGIN`
cleared its 96-byte state block with `MOVC5`, which also put R2 to R5 in
its entry mask, and both routines called `PLIG$$FIELD_FILE` to clear one
longword. The block is now cleared with 12 `CLRQ` instructions, and the
longword is cleared directly. Each statement makes about 100 fewer
references.

**Operands in the code generator.** Under `/OPTIMIZE`, the base of a
place may be a displacement from any register, with an index
(`placeOptimized` in `codegen/optforms.go`). An element of an array
parameter, or of an array of an outer block, is therefore one operand.
A floating zero needs no constant in memory, and a floating constant
that has a VAX short literal is written as an immediate operand
(`floatLiteral` in `codegen/float.go`). Every short literal is a small
multiple of 1/32, which decimal text represents exactly, so MACRO cannot
round it differently, and the rule of section 7.7 still holds.

**Long routines** (`macgen/far.go`). The random programs produced a
routine longer than 32,767 bytes, the reach of a `BRW`. Such a routine
did not assemble, in PL/I or in FORTRAN, with or without `/OPTIMIZE`.
`macgen.Far` now runs on the code of every routine, for both compilers,
before the instruction passes. A routine that is short enough is left
unchanged. In a longer routine, the pass makes two changes:

- A `BRW` that might not reach its target becomes a `JMP`.
- An entry of a `CASEL` table (section 9.1) whose target is too far for
  a word names a `JMP` instead. The `JMP` is placed after the table,
  under a local label.

**The storage analysis** (`effects.go`) gained one rule for inlined
code. A descriptor that the statements of a routine read, or whose
address the routine keeps, exposes the addresses stored in it, as a
descriptor passed to a call does.

**Testing.** Phase 205 added the following to the tests of section
15.4:

- **Random programs.** `TestPLIOptimizerRandom`
  (`internal/console/plirandom_test.go`) generates programs of the
  shapes that the passes work on, and runs each with and without
  `/OPTIMIZE`. The two outputs must match.
- **A check of the allocator by the code generator.** With
  `codegen.VerifyRegisters` set, as the tests set it, the code of every
  statement is checked against what the allocator required it to leave
  unchanged.
- **Saved registers.** A check in the measuring build confirms at every
  `RET` that R2 to R11 are restored (`testdata/opt205/measure`).
- **Kernels.** Ten new kernels (`testdata/opt205/kernels`) cover what
  the five kernels of Phase 131 do not. Their expected output comes from
  an independent model (`testdata/opt205/model.py`).
- **Corpus programs.** `inlined`, `held`, `words`, `confined`,
  `guarded`, `namedsets`, `floatgiven`, `unwindreg`, and `ongoto` each
  hold the cases in which one of the changes above could go wrong.

The random programs found faults that the corpus could not. One was in
PLIGRTL, and predated the optimizer. A GOTO out of an ON-unit to a label
of the block in which the condition was raised was lost, because
`$UNWIND` does nothing for a depth of 0. In that case, PLIGRTL now
continues the condition at the label. `testdata/pli/ongoto.pli` tests the
case.

**Results.** References are data reads and writes, counted by a
measuring build (`testdata/opt205/README.md`). The baseline is the
compiler as Phase 131 left it, with `/OPTIMIZE`:

| | Instructions | References |
| --- | ---: | ---: |
| The 17 kernels | −15.3% | −19.4% |
| The corpus (159 programs) | −3.0% | −9.9% |
| PCALC's test session | −18.1% | −54.8% |

The corpus changes least, because its programs spend most of their time
in PLIGRTL. Most of its gain in references comes from PLIGRTL itself
(the stream statements, described above). PCALC changes most, because it
consists of small procedures that pass structures by reference.

**What was not done.** Section 15.5 lists three things that the Phase
131 optimizer lacked. Two of them are now done: the static link is a
register candidate, and the value of a function is used from R0. The
third, an array walked by an incremented address, was examined and left,
because an indexed operand with its subscript in a register costs one
reference and no additional instruction. The following also remain:

- Calls between modules are not expanded, because the compiler sees one
  module at a time.
- A string or an array that is passed by descriptor to a procedure that
  confines it is still treated as reachable from anywhere.
- The passes before the allocator still decide what a PLIGRTL call
  touches from the name of the routine alone (`Storage.CallTouches`).
  Only the allocator applies the rule for the stream I/O calls of one
  statement.
- No qualifier turns off inlining alone. `/NOOPTIMIZE` turns off every
  pass.
- The VMS MACRO assembler has not assembled the forms that this phase
  added. Since this phase, `TestPLI137Oracle` (section 21) compares the
  `/OPTIMIZE` builds without their code addresses.

## 16. Listings and the debugger

Phase 132 (`planning/PHASE-132 - PLI compiler usability.md`) gave the
PLI command the remaining qualifiers of the 1983 manual, and gave the
debugger the PL/I names. Part A of the phase doc, a survey, read section
3.2 of the manual and the figures in Appendix A of the User's Guide
(what survives of the scan). It found that the MACRO file wrote each
source line where its parent routine reached it, not in the routine that
held its code. The first subtask moved each line into its routine, with
repeat marks, because everything after it counts lines by those marks.

### 16.1 The listing

`internal/pli/listing` lays out a listing from plain data:

- the record that the preprocessor keeps of every line read (`Lines`,
  `Marks`, `Controls`, and `Tokens` in `prep.Output`)
- the messages
- the nesting level of each line (`Levels`, a walk of the parser's tree)
- the storage maps and cross references
- the statistics
- what the in-process assembly found

The package knows nothing of how this data was produced. The driver
gathers it (`listinginput.go`, `mapinput.go`) into `Result`, and the
command calls `Result.MakeListing` once it has assembled the MACRO code.
The psect synopsis and `/MACHINE_CODE` therefore have the sizes,
offsets, and bytes from the assembler (`asm.Assembler.Psects`, and
`LineCode`, which comes from the records that the assembler keeps for
its own listings).

- **Pages.** Each page has a two-line heading. The first line holds the
  procedure and `%TITLE`, the time, the compiler, and the page number.
  The second holds the IDENT and `%SBTTL`, the date and name of the
  file, and its source page, counted by form feeds. Each line follows,
  with its number in the compilation, its level, one notation letter,
  and its text. The first line of each message appears under its line,
  with a caret. A message knows the number of its line in the
  compilation (`diag.Position.Listing`), so it appears under the right
  copy of a file that is included twice.
- **The listing controls** are switches that the preprocessor recorded
  with the line on which each one ends. Each takes effect on the next
  line, and only narrows what `/SHOW` requests.
- **`T` and `E` lines** come from the `lex.Origin` chain of each token:
  the origins at each depth, outermost first. The text of each step is
  the tokens that it generated itself, and, for a run of tokens generated
  by a replacement inside it, the replaced name (`replacements.go`).
- **The storage map** comes from sema, not from the code generator. The
  listing shows the class, size, line, and attributes of a name, while
  the MACRO file shows its location, and sema has everything that the
  listing needs. **The cross reference** also comes from sema: `resolve`
  records each reference on its symbol (`Symbol.Mentions`), and the
  target of an assignment is marked while `target` resolves its first
  name.
- **`/MACHINE_CODE`** groups the code lines of the MACRO file by the
  PL/I line whose comment (or repeat mark) comes last before them, so
  the code of a begin block appears under the lines of the block itself.

### 16.2 `/CHECK`

A checked subscript is lowered once into a temporary, compared with its
bounds (a `When` with an `Or` of two `Cmp` conditions), and then used. A
failure calls `PLIG$ERROR` with a code whose cause becomes the ONCODE:
`PLI$_SUBRANGEn` for the nth subscript, or `PLI$_SUBSTR2` or `SUBSTR3`
for SUBSTR (`ir/lowercheck.go`). An array with `*` bounds is checked
against the bounds in its descriptor. The arguments of SUBSTR are
lowered once by `substrArgs`, which character and bit strings share.
Without `/CHECK`, the IR is unchanged.

### 16.3 The debug symbol table

With `/DEBUG` including SYMBOLS, the code generator writes comment lines
after the storage map of each routine, which the debugger reads from the
MACRO file (`codegen/debugtable.go`; the format is defined in
`plitable.go` in `internal/dbgtable`):

- an R line for the block: its PL/I name, the routine around it, and
  the slot of its static link
- a V line for each variable: a type word, its element size, its
  location, and its bounds and row-major strides
- M lines for the members of a structure: their bit offsets

The leaf package `internal/dbgtable` holds the grammar that the FORTRAN
table shares (locations, bounds, and the prefix), and the `/DEBUG`
keywords of both commands. The FORTRAN package refers to them by alias,
with its output unchanged. The linkage pass of `/OPTIMIZE` keeps the
parameters that it moves to the argument list (`ir.Routine.Params`), so
that the table can still locate them, and a register cell is located in
its register.

### 16.4 The debugger

`internal/debugger/pli.go` resolves a name as PL/I does. It searches
the block that the program is in (from the call level of SET SCOPE),
then each block around it, finding the frame of an outer block through
the static link that the table locates.

- Members are matched by any of the names along their path.
- Subscripts may appear anywhere in the reference.
- `P->X`, and the declared pointer of a BASED variable, supply an
  address.
- A parameter of `*` length obtains its length from the copy of its
  descriptor in the frame.

Each type has its own way of being displayed and deposited. Every place
where a FORTRAN variable can appear in a command (EXAMINE, DEPOSIT,
EVALUATE, an address in an expression, or the operand of a condition)
tries the PL/I lookup first.

Line numbers come from the machine. A module whose MACRO file has the
`TBT$ PLI` marker is renumbered by its PL/I lines, in the same way that
a FORTRAN module is renumbered by its FORTRAN lines
(`machine/traceline.go`). The line commands of the debugger therefore
count PL/I lines with no change of their own. STEP continues while the
PL/I line is the one on which it started, and a breakpoint at a routine
stops at the first code of the routine that is not on its PROCEDURE or
BEGIN line (`plilines.go`).

### 16.5 Testing

- **The listing**: the tests in `internal/pli/listing` compile small
  programs and check the pages, columns, controls, `T` and `E` lines,
  map, cross reference, and machine code.
- **`/CHECK`**: `checks`, in the variants corpus, is built with `/CHECK`
  and with `/CHECK=BOUNDS/NOOPTIMIZE`. It raises every failure and names
  each one by ONCODE.
- **The table**: `TestPLITable` reads back what each line writes, and
  `TestDebugTable` compiles a program both ways and reads its table.
- **The debugger**: `TestPLIVariables` (both ways),
  `TestPLILinesAndSteps`, and `TestPLIBreakAtLine` build a program with
  `PLI/DEBUG` and `LINK/DEBUG`, and drive a session.
- **The command**: `TestPLIListing`, `TestPLIMessagesQualifiers`, and
  `TestPLIDebug` in `internal/dclcmd`, and `TestDispatch_pli` and
  `TestPLITracebackLines` in the console.

### 16.6 Status at the end of the phase

At the end of this phase, the debugger could not yet reach the
following *(all resolved in Phase 135; see sections 19.11 and 19.12)*:

- CONTROLLED or DEFINED variables
- a string whose extent is computed at block entry (the extent of an
  array has been reached since Phase 133; see section 17.2)
- an array parameter with `*` bounds
- a register value in the frame of an outer call level
- SET BREAK by the name of a PL/I routine under SET LANGUAGE PLI

The optimizer kept every `/CHECK` check. *(Since Phase 205, the
`simplify` pass removes a check that the range of the subscript proves
can never fail; see section 15.6.)* Real DST records of the PL/I source,
and an object writer that does not go through MACRO, are future work.

## 17. A whole program: PCALC

Phase 133 rewrote fcalc, the Fortran 90 calculator, in PL/I. Before the
port, the phase closed three gaps that the survey found and that the
design of PCALC depends on, each in a subtask of its own. This section
follows those subtasks.

### 17.1 Structures shared between compilations

PCALC consists of 15 compilations that pass complex numbers
(structures of two FLOAT BINARY(53) members) from one to another. A
procedure in another compilation is known only by its ENTRY
declaration, so the declaration must describe a structure parameter: a
level-1 descriptor and one descriptor for each member, with level
numbers and no names (section 13.1.8.1 of the 1983 manual):

```pli
DECLARE V_ADD ENTRY(1, 2 FLOAT BINARY(53), 2 FLOAT BINARY(53), ...);
```

The parser already read the level number of a descriptor. Sema converts
the descriptors of each declared entry into the parameters of its
`Signature` (`declaredSig`, `sema/entries.go`), one symbol for each, and
matches the arguments of a call against those symbols (`argument`,
`sema/args.go`).

For a structure, `structureParameter` builds the symbol in the same way
that a DECLARE statement builds a structure from its level numbers:

- It creates a level-1 symbol whose `Member` lists its members.
- It names each member symbol for its position (`member 1`, ...),
  because a descriptor names nothing.
- It does not enter the members among the names of the block, because
  no reference can reach them.

It then settles and lays out the structure with `settleStructure`, as
it would a structure parameter of an internal procedure. From there,
nothing is new. A structure parameter of an internal procedure and one
of a declared entry are the same kind of symbol. `argument` therefore
checks the argument against the shape of the parameter (`shapeKey`: the
types and dimensions of the members, in order, ignoring names and level
numbers), and passes it by reference. The code generator, which only
ever sees the address of an argument, has nothing new to learn. ENTRY
variables and ENTRY parameters share the same path, and their
descriptors are read the same way.

Level numbers alone decide which descriptors belong to which parameter.
A descriptor at level 1 owns every following descriptor whose level is
greater (`structureDescriptors`).

- A level-1 descriptor with nothing after it is a scalar, just as a
  level-1 name with no members is.
- A descriptor that starts above level 1 is reported as `DESCLEVEL`.
- A structure with a `*` extent in it would need a descriptor of its own
  to pass its extents. This is still NOTIMPL, as it is for an internal
  procedure.

The other half of the gap was a diagnostic. A parameter declared
`P LIKE VALUE`, without the level number that LIKE needs, reached the
attribute check that reports words the compiler does not support, and
was reported as NOTIMPL. `settle` now reports `LIKELEVEL` for a
parameter, as for any name. `1 P LIKE VALUE` was always accepted.

**Testing.**

- `sema/testdata/structparams.pli`: descriptors with mixed scalars,
  arrays of structures, logically equivalent levels, and each error.
- `structargs`, in the modules corpus: three compilations that pass
  complex values, a nested record, a minor structure, and an array of
  structures, through ENTRY constants, an ENTRY variable, and an ENTRY
  parameter, in both optimizer modes and both paging modes.

### 17.2 Arrays with bounds computed at block entry

The work arrays of PCALC (the pieces of the numeric methods, the samples
of a plot, the LU factors of a matrix) have sizes that are known only
when the work starts. In PL/I, such an array is an AUTOMATIC array whose
bounds are expressions, such as `DECLARE LU(N, N) FLOAT BINARY(53)`,
evaluated each time its block starts (section 10.1.1 of the 1983
manual). The size of a frame is fixed when the program is compiled, so
such an array cannot live in the frame. Its storage comes from the
stack, as the storage of an AUTOMATIC `CHARACTER(N)` string already did.

**Sema** creates an `Array` with `Dynamic` set for the array
(`sema/arrays.go`):

- Its bounds remain expressions, analyzed once the declarations of the
  block are read (`dynamicBounds`, each converted to FIXED BINARY(31)).
- The frame slot of the variable is a longword, holding the address of
  its first element.
- `BOUNDLOCAL`, the rule that a bound may not use a variable of the
  block of the array itself, already existed.

An array of structures works the same way, with the dimensions of the
major structure computed and the dimensions of its members constant.
`arrayNode` leaves the strides of the computed dimensions for run time
and keeps those of each member, and the `Array` of each member records
how many of its dimensions (the first ones) belong to the major
structure (`Computed`). The constant subscript check and the bound
built-in functions call `Array.ConstantDim(i)`, so `HBOUND(T.W, 2)` on a
dimension of the member itself is still folded, while `HBOUND(T, 1)` is
a `BuiltinCall`, read when the program runs.

A whole array of this kind is accepted only where the code that walks it
can use a count found at run time:

- a scalar assigned to it
- a GET or PUT item
- an argument (to `X(*)` or ANY)
- the bound built-in functions

Elsewhere, it is NOTIMPL, as the whole use of a `*` array is.

**The entry code** (`ir/lowerdynamic.go`) does for the array of the
block what a caller does for a `*` parameter:

1. The bounds are computed and stored in a class A descriptor in the
   frame (section 14.4 shows its layout).
2. The extent of each dimension is computed (upper - lower + 1, not
   below 0), and the strides by rows are counted in elements.
3. The count and DSC$L_ARSIZE are computed, and that many bytes are
   taken from the stack (`StackAlloc`).
4. DSC$A_POINTER and A0 are set.

The RET of the block releases the stack space, so a begin block in a
loop leaves the stack as it found it. From there on, the array is a `*`
parameter whose descriptor is in its own frame. `starInfo` holds the
descriptor itself (`own`) in place of the address of a descriptor, and
`descField` returns a field either way. The element locations of
`starElem`, the built-in functions of `starBound`, and the `/CHECK`
range tests therefore serve both, and passing the array to an `X(*)`
parameter passes the address of its own descriptor.

A member of an array of structures has a location of its own
(`dynamicElem`): A0, plus the computed subscripts times their strides in
structures, times the size of the structure, plus the offset of the
member and the share of its own constant dimensions. The loops over a
whole array (`eachElement`) now receive their count as a value, which
for these arrays comes from the count slot.

**The debugger** finds the array by its descriptor. The V line in the
table specifies the location `G:n`, meaning the descriptor n bytes from
FP (the kind that FORTRAN uses for Fortran 90 dynamic arrays), and shows
its computed bounds as `?:?`. The PL/I code in the debugger reads the bounds
and multipliers of the descriptor, computes the strides by rows from the
size of the element, and walks the elements as it would for any array
(`pliDescribed`). Under `/OPTIMIZE`, the address of the first element
may live in a register, but the descriptor is always in the frame, so
the table never points at the register.

The following are not yet supported:

- an array of strings whose length is also computed
- unaligned bit strings
- areas
- INITIAL
- whole-array assignment between arrays
- whole arrays of structures
- a member with computed bounds of its own
- CONTROLLED or DEFINED arrays with computed bounds (BASED ones are
  covered in section 17.3)

The last of these previously failed silently. The declaration was marked
wrong with no message, so every statement that used the array was
dropped and the program compiled cleanly. They are now NOTIMPL.

**Testing.**

- `sema/testdata/dynarrays.pli`: layouts and every rejection.
- `dynarray`, in the corpus: the bounds of a parameter held at entry;
  whole-array GET, PUT, and assignment; a `*` parameter; two dimensions;
  an array of structures read from a nested procedure; recursion; a
  begin block in a loop; and empty arrays. It runs in both optimizer
  modes and both paging modes.
- `checks`, in the `/CHECK` variants: three subscripts out of the bounds
  of a computed array.
- `TestPLIDynamicArrays`, in the debugger.

### 17.3 REFER arrays and BASED arrays with computed bounds

In PCALC, the elements of a QUANTITY are a block of complex numbers
that records how many it holds, reached through any pointer:

```pli
DECLARE 1 BLOCK BASED,
          2 COUNT FIXED BINARY(31),
          2 CELL(N REFER(COUNT)),
            3 RE FLOAT BINARY(53),
            3 IM FLOAT BINARY(53);
```

A based variable has no storage of its own, so its bounds cannot be
kept the way that the bounds of section 17.2 are. Instead, they are
computed each time that they are needed. (Section 9.5.3 of the 1983
manual states this of the extents of a based variable, and govax already
did it for a BASED `CHARACTER(N)`.)

- A REFER bound is the value of its object, read through the same
  locator as the element, so the storage carries its own bounds.
- A bound that is an expression is evaluated again at each reference.

**Sema.** `Array` gains `Owner`, the name whose own dimensions are the
computed ones, and `AtReference`. The arrays of section 17.2 have owners
too (the array, or its major structure). Here, the owner can also be a
member that is a REFER array (`referArray`):

- `arrayNode` assigns its dimensions no strides and passes the owner down,
  so the arrays of its members start with the dimensions of the owner,
  just as the members of an array of structures start with the
  dimensions of the major structure.
- `sizeNode` assigns a REFER array no size in its structure, just as a
  REFER string has none. The size of its element is its `Bits`.
- `referLayout` treats it as a REFER member. Its objects are found
  (`referArrayObjects`: the object of each REFER upper bound, and
  constants for the rest). The members after it carry it in
  `ReferAfter`, and the names inside it, which are in its first element,
  carry only the REFER members before it.
- The REFER elements of ALLOCATE (`ReferInit`) name the dimension that
  each value is for.

A level-1 BASED array, or BASED array of structures, with expression
bounds is a `Dynamic` array. Its bounds are analyzed once, as in section
17.2, and lowered anew at each reference. A nested block that uses it
is given the static link that the names in those expressions need
(`boundsReached`).

**The code** (the second half of `ir/lowerdynamic.go`):

- `basedShapeOf` evaluates the bounds of an owner at one reference, with
  its REFER bounds read through the locator of the reference. It
  computes the extents and the row-major strides, each held in a
  temporary.
- An element (`basedElem`) is the location of the name in the first
  element, which `symMem` already supplies (the address from the
  locator, the constant offset, and the sizes of the REFER members before
  it). To this are added each computed subscript, less its lower bound,
  times its stride, times the element size of the owner, plus the share
  of the constant dimensions of the name itself.
- The bound built-in functions read the shape (`basedBound`), and so
  does `/CHECK`.
- `referLength`, which the members after a REFER member use to find
  themselves, returns the count of a REFER array times its element size.
- ALLOCATE adds the bytes of a REFER array, from the values just
  computed for its REFER bounds, and then stores each value in its
  object. A BASED array with expression bounds is allocated its count
  times its element size.

**Found along the way.**

1. A member of a minor structure was completed with the storage class of
   the minor structure, which had already been removed, so the member
   defaulted to AUTOMATIC. This was harmless until the storage class of
   a member mattered, as it does for a REFER array (BASED). `settleNode`
   now passes the attribute set of the major structure down.
2. `layoutStructure` silently failed on a structure whose size
   `sizeNode` could not compute. This made a REFER array of scalars
   (whose element `storageBits` rejected, because its bounds are
   computed) disappear, together with every use of it. The element is
   now sized without its bounds, and a structure whose size cannot be
   found is NOTIMPL, with a message, if nothing in it was already
   reported.

The debugger cannot yet locate these arrays. A BASED array with computed
bounds, or a structure with a REFER array in it, is marked unplaced in
the table.

**Testing.**

- `sema/testdata/basedarrays.pli`: layouts, sizes, and every rejection.
- The REFER array in `refer.pli`, which was NOTIMPL before.
- `referarr`, in the corpus: a block of complex cells read through a
  pointer alone; a matrix with two REFER bounds and a member after it;
  whole-array PUT, GET, and assignment; a BASED array read with N
  changed, also in a nested procedure; and a BASED array of structures.
  It runs in both optimizer modes and both paging modes.
- `checks`, in the `/CHECK` variants: subscripts of a BASED array and a
  REFER array out of range.

### 17.4 Arrays of structures with `*` bounds, and two fixes

PCMATRIX handles its matrices as arrays of complex numbers,
`1 W(N, N) LIKE CNUM` in a begin block, and passes them whole to
procedures whose parameters are `1 Z(*, *) LIKE CNUM`. An array of
structures with `*` bounds was NOTIMPL. It is now handled in the same
way as an array of scalars with `*` bounds (with the descriptors of
section 14), with the whole structure as the element of the descriptor.

**Sema.** `settleStructure` rejects only a `*` inside a member (a
member with a `*` extent or `*` bounds would need a descriptor of its
own), and marks the major structure `starArray`. `arrayNode` then passes
the dimensions of the major structure to its members, as section 17.2
does with the computed dimensions of an AUTOMATIC array of structures.
The major structure owns the dimensions, and the `Array` of each member
has the major structure as its `Owner` and the same count of `Computed`
dimensions. These are marked `Star` rather than `Dynamic`, so their
bounds come from the argument. `ConstantDim` asks for the count of the
owner first, so the dimensions of a member itself stay constant. The
argument of a call must be an array of structures with the shape of the
parameter (`shapeKey`); otherwise TOPOLOGY is reported.

**The code.** The element of a member (`elemMem`) is computed as in
`dynamicElem`: the address in the descriptor (A0), plus each subscript,
less its lower bound, times the stride of the descriptor (which counts
whole structures), plus the offset of the member and the share of its
own dimensions. The bound built-in functions and `/CHECK` read the
descriptor as for any `*` array.

**Found along the way.**

1. The result of an MTHRTL routine or an OTS$ power is returned in R0
   (and R1). When the result was stored in a variable of an enclosing
   block, reached through the link of the block, the link was loaded
   into R0 first, overwriting the result. (`XNORM = SQRT(S)` in the
   begin block of HESSENBERG stored garbage.) `storeResult` now holds
   the result registers while the location is computed.
2. The `RECURSIVE` option, which PLI-MANUAL.md described as read and
   ignored, was NOTIMPL. It is now ignored, because every procedure can
   call itself.

**Testing.**

- `sema/testdata/stararrays.pli` and `structparams.pli`: layouts and
  rejections.
- `starstructs`, in the corpus: a constant-bound array passed, changed,
  and passed on; two dimensions with a lower bound of 0; an AUTOMATIC
  array with computed bounds passed; and an array of structures passed
  to an external procedure through `1 (*),` descriptors.
- `uplevelmath`: results stored from a begin block and from an internal
  procedure, in each format.
- `recurse`: RECURSIVE.
- The matrix twins.

### 17.5 Other findings from the port

The twin drivers of each later subtask found more problems. Each was
fixed where it was found, with a corpus program:

- **IF (A) = B THEN.** The rule of the parser (section 4: a reference
  followed by `=` is an assignment) took `IF (FA > 0) = (FB > 0) THEN`
  for an assignment to an array named IF. A THEN directly after an
  operand, at parenthesis level 0, cannot be in the expression of an
  assignment, so `thenAfterOperand` settles the question. (Corpus
  program `ifparen`.)
- **BASED arrays declared outside every procedure, with expression
  bounds.** PCPLOT keeps the cells of a table and the points of a graph
  this way. Their bounds were analyzed in the `extents` of a procedure,
  never in the file block, and lowering an ALLOCATE of one indexed an
  empty list of bounds. `AnalyzeWith` now runs `dynamicBounds` on the
  file block before the statements of the procedures. (Corpus program
  `filebased`.)
- **A `||` of two `CHARACTER(*) VARYING` values written by PUT.** Its
  length is truncated at 32767 when the program runs, but the `Text`
  that lowering produced for it kept the sum of the sizes of the
  operands, 65,535 or more. The descriptor of the PUT item took that sum
  as its length word, and MACRO rejected the `.WORD`. (Subtask 8 fixed
  the same sum for a dummy argument.) `concat` now applies the same cap
  to the size that it reports, though not to the size that it allocates.
  (Corpus program `longnames`.)

### 17.6 The tools applied to PCALC

PCALC is tested with the tools as follows:

- It is built in the same six ways as fcalc: /OPTIMIZE and /NOOPTIMIZE,
  with paging off and on, /CHECK=ALL, and /NOOPTIMIZE/DEBUG=ALL. Each
  build runs every script (`TestPcalcMilestone`).
- Each file compiles /LIST/CROSS_REFERENCE/SHOW=ALL/MACHINE_CODE=AFTER
  without a message (`TestPcalcTools`).
- `testdata/pcalc/pcalcd.com` runs it under the debugger
  (`TestPcalcDebugger`), breaking at each level of the recursion of a
  user function, and walking the expression trees.

That debugger session found three gaps in the debugger of section 16.4,
all in how the files of PCALC hold their data:

- **Names declared outside every procedure** were not in the table. The
  table has a part for each routine, and these names belong to the file
  block. The part for an external procedure now starts with them
  (`writeTable`: the statics of the program whose block is the file
  block, and its BASED names). The names of a procedure itself, written
  after them, therefore hide them, as the PL/I scope rules require (the
  reader keeps the last line for a name). CALLS in PCEVAL, and NODE in
  PCTREE.INC, are found from any procedure of the file. *(Since Phase
  135, the names of the file are a block of their own, so a member of a
  procedure also hides a file-level member of the same name; see
  section 19.12.)*
- **A BASED template with no pointer** (NODE, FUNCTION_ENTRY) had no
  line at all, so `P->NODE.KIND` fell through to MACRO expressions. It
  now has a line with no location: `P->` supplies the address, and the
  name alone is reported as NOSYMBOL.
- **A chain of pointers**, such as
  `FN->FUNCTION_ENTRY.BODY->NODE.KIND`. The reference is divided at its
  last arrow outside parentheses (`lastArrow`), so that the left part,
  which may itself be reached through a pointer, is resolved first, and
  must be a pointer.

**Testing.** `TestPLIOutsideAndChains` in `internal/debugger` (a list
of BASED cells declared outside the procedures, examined from an
internal procedure through a chain), and the PCALC session.

### 17.7 Shipping PCALC

`internal/pcalc` is shipped in the same way as `internal/fcalc`:

- The sources, include files, `buildpcalc.com`, and the image,
  `pcalc.exe`, are embedded.
- `internal/pcalc/build` builds the image from them with the compiler,
  the assembler, and the linker in memory. Each include file is read
  from the same tree, and each `%INCLUDE` module from
  `internal/pli/sysdef`, as `SYS$LIBRARY:PLIGSYSDEF.TLB` has it. Every
  time and name is fixed.
- `TestCommittedImage` checks the committed image against what the
  sources build (`go generate ./internal/pcalc`).
- `internal/sysvol` puts the image in `SYS$SYSTEM` and the sources in
  `[SYSHLP.EXAMPLES.PCALC]`. SYLOGIN.COM defines the `PCALC` symbol, and
  `HELP PCALC` is a topic of its own.

That check found that the compiler was not reproducible: one build in
five produced a different image. `commonOnce` in `opt/cse.go` chooses
which repeated computation receives a temporary first: the largest, and
then the first used. Two computations of the same size, first used in
the same statement, tied, and the tie was decided by the order in which
the keys of a Go map came out, which changes from run to run. The key
text now breaks the tie (`TestCommonSubexpressionsSameEveryTime`
compiles such a statement twenty times). The other maps of the optimizer
only gather sets, whose order does not matter. *(Phase 205 found a
second cause. The key text named a slot by its address in the memory of
the compiler, which also changes from run to run. A key now names a slot
by its place.)*

## 18. Data-directed I/O: GET and PUT DATA

Phase 134 (`planning/PHASE-134 - PLI GET and PUT DATA.md`) took one
feature from IBM PL/I into the govax VAX-11 PL/I, as an extension:
data-directed transmission, in which each value travels with the name of
its variable (`A= 3 S.X='ab';`). It is a good study of a question that
every compiler with a run-time library faces: which part knows what?

- The library reads characters, and does not know the variables of the
  program.
- The compiled code knows the types, locations, and bounds of the
  variables, but not what the input will contain.

Data-directed input needs both at once, because the input names the
variable. The solution is a table that the compiler writes, and a
protocol that the two parts follow.

### 18.1 Sema: the items and the name table

The parser keeps `DATA` and `DATA(list)` as an `ast.Option`, like the
option for LIST, with `Items` nil for `DATA` alone. Sema
(`sema/datadirected.go`) checks that each item meets the following
rules:

- It is a reference to a variable, never through `->` (the name that
  the stream carries would be the name of the variable, not how the
  program reached it).
- It is subscripted only in a PUT (`DATASUBSCRIPT`).
- It has a computational type somewhere in it (`DATATYPE`).
- It meets the IBM restrictions on BASED and DEFINED storage
  (`DATABASED`, `DATADEFINED`).

Sema then builds the **name table** of the statement, `Stream.Names`.
It holds one `DataName` for each element variable that the statement
may transmit (a scalar, an array, or a leaf of a structure), with the
following information:

- its fully qualified name, in uppercase (`IN.PRICE.RETAIL`)
- how many subscripts one element requires (counting an inherited
  dimension)
- the locator through which a BASED variable is reached

A structure item brings in its computational leaves, in declaration
order. Each variable appears in the table once.

With no list, `defaultData` builds one. It walks outward from the block
of the statement, taking each name once (so that an inner declaration
hides an outer one). For each variable that it finds, it analyzes a
synthetic reference to the variable, exactly as if the list had named
it, using `quietly`. `quietly` swaps the message list of the analyzer
(and its record of what has been reported) for temporary ones, and
discards the variable if the analysis reported an error. Reusing the
item check in this way means that the default list obeys every rule
that a written list obeys (a READONLY variable fails the target check of
GET, and a constant fails both), without a second set of rules to keep
in step.

NAME is a file condition like ENDFILE (`CondName`), so `ON NAME(F)`,
`REVERT`, and `SIGNAL` need nothing new. DATAFIELD is a built-in
function with the same mechanism as ONFILE (`FnDatafield`).

### 18.2 PUT DATA: a name before each value

PUT DATA is PUT LIST with one more call before each scalar
(`ir/lowerdata.go`):

```text
PLIG$IO_PUT_NAME(state, name, n, s1, ..., sn)
PLIG$IO_PUT(state, descriptor)
```

`name` is a descriptor of the fully qualified name, a constant in
`$PDATA`, and `s1` to `sn` are the values of the subscripts of the
element.

- For a whole array, the IR generates one loop over the element
  numbers, in storage order, and computes each subscript from the number
  by dividing by the extents of the later dimensions.
- For a structure, it walks the members as PUT LIST does, keeping the
  counter of each loop, so that a leaf of an array of structures is
  written as `R.V(2,1)`.
- The subscripts of a subscripted item are each computed once
  (`sema.Shared`), for both the name and the address, so
  `PUT DATA(A(NEXT()))` calls NEXT once.
- A CONTROLLED variable is written only if ALLOCATION reports that it
  has a generation.

On the PLIGRTL side (`plirtl_data.mar`), the name and subscripts are
kept in the state of the statement, in the part that the group counters
use in an EDIT statement. PLACE in `PLIRTL_STREAM` then puts
`name(s1,...)=` and the characters of the value into the line as one
item, built on the stack. `PLIG$IO_END` writes the semicolon in a column
that PLACE kept free after the last item. The control bit `CTL_DATA`
also causes a character string to be quoted in a print file, where PUT
LIST would not quote it.

### 18.3 GET DATA: a table and a dispatch

GET DATA keeps the division of labor of GET LIST, in which the library
finds a field, and the compiled code converts and stores it. The new
problem is that the input chooses the variable. The compiler therefore
writes the name table into the program as a string. Each entry is its
subscript count as a digit, followed by its name, with blanks between
entries (`0I 1A 0S.C`). The statement becomes a loop:

```text
loop:   k = PLIG$IO_GET_NAME(state, table, subscripts)
        CASEL k: entry 1, entry 2, ...      ; 0, or any other: done
entry:  each subscript within its bounds, else
            PLIG$IO_DATA_NAME(state); go to loop
        PLIG$IO_GET(state, field, kind); the field converted and stored
        go to loop
done:   PLIG$IO_END(state)
```

`PLIG$IO_GET_NAME` does the following:

1. It reads past blanks, commas, and line ends to the next assignment.
2. It scans the name (identifiers joined by periods, converted to
   uppercase), the subscripts (into an eight-longword vector in the
   frame), and the `=`.
3. It finds the name in the table, and returns the number of the entry,
   or 0 at the semicolon or the end of the input.

A name that it cannot find, or one with the wrong number of subscripts,
it handles itself (see NAME, below), and then continues reading.

Only the compiled code knows the bounds, so the compiled code checks the
subscripts, against constants or against LBOUND and HBOUND read at that
point. The location of the element is then an ordinary subscripted
reference whose subscripts are the slots of the vector. The IR builds a
`sema.Elem` whose subscripts are `sema.Held` values (`HeldSubscript`+n),
which `placeOf` finds in those slots, so the whole of the addressing in
`elemMem`, including dynamic and `*` arrays, works unchanged. The field
is read and stored by `getScalar`, the same code that GET LIST uses. A
table with no entries (a default list with nothing in it) has no CASEL,
only the loop.

The field for the value is the GET LIST field (LIST_FIELD in
`plirtl_getlist.mar`), with three changes that `CTL_DATA` selects:

- A semicolon ends an unquoted field.
- A semicolon where a field would start produces a null field.
- An empty line is white space, not a null field.

The end of the input needs care. Before the statement has read a name,
the end of the input raises ENDFILE. After a name, it means only the end
of the statement. Once a name has been seen, `LINE` reads the next line
with the quiet option of `PLIG$$READ_RECORD`. The end is then only
recorded (F_EOF in the FCB), and the read of the next GET signals
ENDFILE.

### 18.4 NAME and DATAFIELD

A bad assignment is skipped, together with its value, and NAME is
signaled. The text that DATAFIELD returns is collected as it is
scanned:

- While a name is being read, each character that STEP passes is added
  (with a line end added as a blank).
- `SKIP_FIELD` adds the characters of the value from the line, once
  `PLIG$IO_GET` has found the end of the value.

The text lives at the far end of the field buffer of the file rather
than on the stack, because the compiled code finds a subscript out of
bounds after `PLIG$IO_GET_NAME` has returned. `PLIG$IO_DATA_NAME` then
adds the value and signals.

The signal is that of a file condition (`PLIG$$SIGNAL_FILE`). It carries
the name of the file, its cell (for matching the ON-unit), and, in the
position where a KEY condition puts its key, the descriptor of the text.
`PLIG$DATAFIELD` reads that descriptor as `PLIG$ONKEY` reads a key.

- With no ON-unit, `PLIG$MAIN_HANDLER` writes the NAME message, as a
  warning, with the file and the text (`NAME_MESSAGE`), and returns
  `SS$_CONTINUE`. `LIB$SIGNAL` therefore returns, and the scanner
  continues reading. This is the IBM implicit action.
- A GET STRING has no file to name, so a bad assignment raises ERROR,
  with `PLI$_NAME` as its cause and the text as the argument of
  `PLI$_ONSOURCE`, which ONCODE and DATAFIELD both know how to find.

### 18.5 The optimizer

Section A.9 of the survey for the phase was concerned that a GET DATA
could store any variable in its table, and a PUT DATA read any, and
planned to inform the optimizer of this. The optimizer needed nothing.
Every read and store is an ordinary load or store of that variable in
the IR, in the arms of the dispatch, which the optimizer sees as it
sees any other. The corpus programs produce the same output with and
without `/OPTIMIZE`.

## 19. Errata

Phase 135 (`planning/PHASE-135 - Errata.md`) surveyed what the PL/I
program left behind (every NOTIMPL that the compiler can report, and the
deferred items of every phase), and worked through the list. Each piece
is small. Together, they show where the gaps in a compiler tend to hide:
in the corners between features that each work alone.

### 19.1 DATE and TIME, and four defects

**DATE and TIME** were listed among the built-in functions from the
start, so a program that used them received NOTIMPL rather than
"undeclared". They are the simplest kind of built-in function with a
run-time value: no arguments, and a string of known length.

- Sema assigns their types (`clockBuiltin`: CHARACTER(6) and
  CHARACTER(8)).
- The IR allocates a frame temporary for each, and calls `PLIG$DATE` or
  `PLIG$TIME` with its address, as it calls `PLIG$ONKEY` for ONKEY.
- The library (PLIRTL_CONTROL) asks `$NUMTIM` for the seven words of the
  time, and writes two digits for each field that it needs (the last two
  digits, for the year).

The compiler passes an address, not a descriptor, because the length is
a matter for the routine: DATE is always six characters.

**An array of ENTRY variables** has two kinds of parenthesized list
after its name, and the compiler had read the first list as arguments:
`CALL E(1)` reported "E takes no arguments". The fix is in where the
reference is taken apart. `F(I)(X)` parses as an `Apply` whose `Fn` is
another `Apply`. Sema now recognizes that shape when the inner name is
an array of entries (`isEntryArray`), analyzes the inner `Apply` as an
ordinary element reference, and makes it the `Value` of the callee, the
same field that a call through a scalar ENTRY variable uses. The IR
needed nothing new: `callee` already took the address and link of the
routine from wherever `placeOf` finds the value, and an element is just
another location.

**PUT of a noncomputational value** (a pointer, label, entry, file, or
area) reached the IR as if it were FIXED BINARY. As a result, a pointer
printed as an integer, and an entry constant, which has no storage,
crashed the compiler. PUT converts its items to characters, and these
values have no character form, so sema now rejects them (NOTOUTPUT), in
the LIST and EDIT paths only. PUT DATA has its own message for the same
rule.

**The message for AREA(\*)** came from a catch-all for `*` extents that
assumed that only strings had them. AREA(\*) now has its own case.

**An empty `Switch`** (a CASEL with no targets) is now a branch to its
default. CASEL reads its limit as unsigned, so a count of zero, which is
a limit of -1, would have covered all of memory. Nothing generates an
empty `Switch` now, but the code generator is safe if something does.

### 19.2 Whole arrays with run-time bounds

An array with constant bounds is easy for a compiler to use whole:

- Its element count is a constant.
- Its elements lie one after another in row-major order.
- Two arrays of the same declaration can be copied as one block.

Arrays with computed bounds (AUTOMATIC, computed at block entry, and
BASED, computed at each reference) and parameters with `*` bounds lose
some of these properties, and the compiler had rejected their whole use
except in a few cases. Two facts determine what is needed:

- An array with computed bounds is still row-major and contiguous. Only
  its count is a run-time value (from its entry descriptor, or from its
  BASED bounds, evaluated at the reference).
- A `*` parameter has the layout of its argument, and the FORTRAN
  `%DESCR` hands PL/I a column-major array, so its storage order is not
  that of PL/I.

The IR therefore has one walker, `eachArrayElement`
(`ir/lowerwhole.go`), for any number of whole arrays of one shape:

- When none of the arrays is a `*` parameter of two or more dimensions,
  the walker is one counted loop, with the nth element of each array n
  elements from its first, as the code for constant bounds always did.
- Otherwise, the walker is a loop for each dimension, with the first
  outermost, so that the order is still row-major. The element of each
  array is found from the distances of the subscripts from their lower
  bounds, times the strides of that array. The strides of a `*`
  parameter come from its entry code (by row or by column, as FL_COLUMN
  in the descriptor specified), and those of any other array are
  computed from its extents.

Assignment of a scalar, PUT and GET, PUT DATA, and the new array copy
(`copyArray`) all go through this walker.

On the sema side, the question is what can be checked at compile time
(`sameRunTimeArray`): the element type, the number of dimensions, and
the bounds of a dimension only when both arrays have them as constants.
The rest is checked at run time under `/CHECK=BOUNDS`. Before the copy,
the bounds of each dimension are compared, and a difference raises the
subscript-range ERROR for that dimension.

INITIAL of an array with computed bounds reuses the path that an INITIAL
list with a computed iteration factor already had. A Control slot counts
elements, and each item stores values while its count lasts and elements
remain. For an array with computed bounds, that path starts at the
first item, and "elements remain" compares with the count that the entry
code of its block found.

Two kinds of argument needed a class A descriptor created at the call:

- A BASED array with computed bounds has no descriptor kept anywhere,
  so `basedDescArg` builds one from the bounds evaluated at the call,
  with the same fields that `dynamicEntry` fills in at block entry.
- A packed array of bit strings cannot be described by a class A
  descriptor at all (its elements share bytes), so `alignedCopy` first
  copies it into an aligned temporary. This is a dummy argument, so
  changes that the callee makes are lost, as with any dummy argument.

`DESCRIPTOR(A)` of a whole array, which had been NOTIMPL for every
array, became the same descriptor that a `*` parameter receives.

### 19.3 Computed extents in strings, areas, and other storage classes

The class A descriptor that a block keeps for an AUTOMATIC array with
computed bounds turned out to carry everything that three more forms
need.

**Arrays of strings of computed length.** The elements of
`DECLARE A(N) CHARACTER(L)` have a size that is unknown at compile time,
even when the bounds of the array are constants: its stride, size, and
A0 all depend on L. Sema therefore treats any AUTOMATIC array of
CHARACTER(L), where L is an expression, as an array with computed bounds
(`Array.Dynamic`; constant bounds are simply computed as themselves).
The entry code (`fillDescriptor`, `ir/lowerdynamic.go`) computes L into
the `DSC$W_LENGTH` of the descriptor before anything that needs the size
of an element. Every place that used a constant element size now calls
`elementLength`, which loads that word. A parameter
`X(*) CHARACTER(*)` works the same way with the descriptor of its
argument, and so accepts any array of fixed-length strings. Before this
change, `DECLARE A(4) CHARACTER(N)` was not rejected. Its elements were
laid out as eight-byte CHARACTER(*) slots, and the compiler failed on
the first assignment to one (COMPILERBUG).

The element itself is a CHARACTER(*) string, the `Star` type of sema.
The location of a Star string has always been a slot holding its
address and its length, which is the form of the slot of a
CHARACTER(*) parameter. `stringElement` (`ir/lowerstrarray.go`)
therefore computes the address of the element into an eight-byte
temporary, with the length after it, and from there every reader and
writer of a CHARACTER(*) string works unchanged. One did not: `itemAt`,
which creates the descriptor of a stream item, tested `Varying` before
`Star`. (A Star type is also Varying, for the rules that need only a
run-time length.) As a result, `PUT LIST` of a whole array read a length
word that does not exist.

**DEFINED arrays.** The manual (section 9.7) states that the extent of a
defined variable is determined at block activation, while its base is
interpreted at each reference. That is the entry code of an AUTOMATIC
array, without the storage. The descriptor is filled in at entry, and
the A0 slot keeps the distance of A0 from the first element instead of
an address. A reference adds the address of the base, found at that
point (`definedA0`), and passing the array to a `*` parameter first
fills in the pointer and A0 of the descriptor.

A whole-array walk over an array defined on an element, `DEFINED(B(I))`,
revealed a latent defect. `nthElement` set the index of the location to
the element number, replacing the index of B(I) itself. An indexed
location is now first converted into an address held in a temporary.

**CONTROLLED arrays.** Each ALLOCATE evaluates the bounds (section
10.1.1 of the manual), and each generation keeps its own bounds, so the
descriptor lives in the generation, between its header and its elements
(`ir/lowerctlarray.go`). ALLOCATE fills in a descriptor in a temporary,
pushes a generation large enough for the descriptor and the elements,
and copies the descriptor in. A reference loads the address of the
descriptor of the newest generation into a temporary, and then behaves
exactly as a `*` parameter does, with the strides computed by rows on
the spot. `arrayInfo` chooses between that and the slots of the frame
itself (`starInfo`). The frame slots cannot be used for a controlled
array, because its references may be in procedures that are not nested
in the procedure whose frame would hold them.

**Areas.** An `AREA(*)` parameter is a Star area
(`Type{AreaValue, Star}`), whose slot already had the form of a BASED
`AREA(N)`: an address and an extent. What was missing was the
descriptor, and the sample ALLOCATE_IN_AREA in the User's Manual shows
what it is: it declares the parameter as a structure of a
`FIXED BINARY(15)` size, a filler word, and a pointer.

- `areaDesc` builds an eight-byte descriptor, with the extent in
  `DSC$W_LENGTH`. Class S and type Z are govax guesses, because the
  sample reads neither.
- The entry code reads the word zero-extended (`Field`, an EXTZV),
  because an area may be up to 65,535 bytes long there.
- An AUTOMATIC `AREA(N)` joined the entry code for strings with run-time
  extents, with its first longword cleared when it has one.
- The `Size` of a Star area became 8, the size of its slot, as the size
  of a Star string always was.

### 19.4 Structures with run-time member sizes

Until this point, everything in a structure had a constant offset. The
`layoutStructure` function of sema assigns each member an `Offset` in bits
from the start of the major structure, and `varMem` in the IR adds it to
the location of the structure. A member whose size is computed at block
entry, such as `2 X(N) FLOAT` or `2 NAME CHARACTER(L)`, breaks that for
every member after it. Three things were needed:

- whole arrays of structures with run-time bounds (left over from
  section 19.2)
- AUTOMATIC structures with such members
- structure parameters with `*` members

**Walking a run-time array of structures.** `walk`
(`ir/lowerstruct.go`), which visits every scalar of an aggregate for
PUT, GET, and assignment of a scalar, took its dimensions as constants.
Its `dim` now holds values. `allDims` supplies the dimensions that the
owner of an array of structures (`Array.Owner`) has, from its descriptor
or its BASED bounds, with each stride being its stride in structures
(`elementStrides`) times the size of the structure, and constants for
the rest. The same walk then serves AUTOMATIC, BASED, REFER, CONTROLLED,
DEFINED, and `*` arrays of structures, and their members used whole, and
`walkData` (PUT DATA) shares it. An assignment of two such arrays uses
`copyArray`, which already moved one element at a time.

**Sized members.** `sized.go` in sema calls a member whose size is found
at entry *sized*, and lays it out with no size at all, in the same way
that a REFER member is laid out (`refer.go`). The `Offset` of every
member is then what it would be if each sized member before it were
empty, and `Member.After` names the last sized member before it.

The entry code in the IR (`sizedEntry`, `ir/lowersized.go`) does the
following:

1. It computes the size of each sized member.
2. It keeps the running sum in a *past* slot for each sized member.
3. It allocates the storage of the structure on the stack (its constant
   part plus the sum).
4. It adds the address of the structure to every past slot.

Each past slot now holds an address such that every member whose `After`
is that member is at a constant offset from it: `@past(FP) + Offset`,
the same shape as `@slot(FP) + Offset` for any structure whose storage
is elsewhere. Indexing still works because the location has no index of
its own yet. This is why an address for each sized member was chosen
over a running sum added at each reference.

- A sized array is given a class A descriptor, filled in at entry
  (`fillDescriptorFrom`, split from `fillDescriptor`), and owns its
  dimensions, as an array with computed bounds does. `dynamicElem` and
  `starBound` now look up `Array.Owner`, rather than assuming that the
  major structure owns them.
- The location of a sized string is a slot holding its address and
  length, the form that every reader of CHARACTER(*) expects.

A sized structure has one instance, so a walk over one places each
member by its own `varMem`, rather than at an offset from the structure
(`memberAt`). SIZE is the address past its last sized member, plus the
constant bytes after it, less its own address (`sizedSize`). Assigning
one such structure to another copies member by member (`copySized`),
because their sizes may differ, and a MOVC3 moves at most 65,535 bytes.

**Structure parameters with `*` members.** On the parameter side, the
layout is the same, with lengths and bounds from the argument rather
than from expressions. `sizedEntry` accepts a function that returns the
extents of each sized member, and does not allocate storage for a
parameter. The caller side needs a way to send the extents. The User's
Guide only names a *dope vector* (in its CMPLXDOPE message), so govax
defines its own:

- the address of the structure
- then, for each `*` member in the order declared, its length, or its
  lower and upper bound for each dimension, each in a longword
  (`dopeArg`)

`sema.Counterpart` finds the member of the argument at the position of
a parameter member, and `dopeMatch` checks the shapes: the same tree,
with a `*` member matched by a member of its kind, of any size.

Two defects turned up along the way, and both are now reported in sema:

- PUT LIST of a structure with a POINTER or AREA member wrote the member
  as a number. (Section 19.1 had rejected only a noncomputational
  scalar.)
- A whole structure with REFER in it, which PLI-MANUAL.md said was not
  accepted, was not rejected; it failed in the compiler.

### 19.5 Strings of computed length anywhere, and the small forms

**A string allocated on the stack, in a test.** The strings of Phase 124
whose length is known only when the program runs (`COPY(s, n)`, or the
value of a `RETURNS(CHARACTER(*))` function) are allocated on the stack,
and the end of the statement releases the space (`withStack`: a
`SaveSP` before the first one, and a `RestoreSP` at the end). That needs
code that runs straight through to the end, so sema allowed such strings
only in an assignment or a PUT.

- A CALL also runs straight through. Sema now allows such strings in its
  arguments, and the IR wraps the CALL in `withStack`.
- A test does not run straight through. The branch of an IF leaves by
  two edges, and the test of a DO WHILE runs again on each iteration.

Sema therefore counts the strings that it allows (`stackUsed`), and
`test` reports whether one was allocated in the test (`If.TestStacked`,
`WhileStacked` and `UntilStacked` in `Do` and `DoSpec`, and
`When.Stacked`). For such a test, the IR computes the value of the test
first, as a BIT(1) value in a temporary (`condValue`), inside
`withStack`, so that the space is released before the branch, which then
tests the temporary (`branchStacked`). A test that allocates no string
branches as before, with its comparison feeding the branch directly.

**An element of a label array as a value.** `L = M(I)`, with I computed,
is a `sema.LabelElement`. The IR compares the subscript with that of
each element in turn, and stores the label value of the matching element
(`storeLabelElement`). If none matches, it raises the ERROR condition, as
GOTO to a computed element does.

**CALL of a qualified reference.** `CALL S.E(X)` evaluates the
reference, an ENTRY VARIABLE member, and obtains its parameters from the
declaration of the member (`callReference`). In `CALL T.G(2)`, the
parenthesized list is a list of subscripts when the reference has fewer
subscripts written than the member has dimensions, counting its own and
those of its parents (`subscriptsLeft`), as with an array of entries.

**Other forms.**

- PUT STRING accepts a `CHARACTER(*)` parameter, whose length follows
  its address (`textAt`), or the class VS descriptor of a VARYING
  parameter.
- STRING of a structure of unaligned bit strings with arrays in it is
  one run of bits from the start of the structure, with the length of
  each member multiplied by its number of elements within the structure.
- DIVIDE of integer constants is folded in a bound (`integerConstant`),
  so that a STATIC array may use it.
- INT and POSINT with a computed position and no length compute the
  length: the bits of the storage, less the position, plus one.
- A main procedure with a RETURNS type that is not returned in R0 is now
  an error, MAINRETURNS. (The check had come before OPTIONS(MAIN) was
  read, so it never fired.)
- A noncomputational value converted, or compared with anything other
  than its own kind, is now reported as NOCONVERT or NOCOMPARE rather
  than NOTIMPL.

### 19.6 Common IBM PL/I forms

These are Group A of the extensions in the survey, each a small change
in the pass that it belongs to.

**ITERATE** is LEAVE with a flag (`ast.Leave.Iterate`, `sema.Leave`), so
every pass that knew LEAVE knows ITERATE. Without a label, it finds the
innermost iterative DO in `dos`. Beside the exit of each DO, the IR
keeps a *continuation*: a block placed directly after the statements of
the body, to which an ITERATE jumps (`doBody`, `continues`). The block is
placed only if an ITERATE jumped to it (`iterated`), so a DO without an
ITERATE compiles to the same code as before. Every kind of DO receives the
continuation from the same helper, because all five lowerings call it
where they lower the body.

**UPTHRU and DOWNTHRU** are a DO specification with a limit held in the
same way as the limit of TO (`HeldLimit`), but with no test before each
iteration. `DoSpec.Thru` is the comparison `V >= limit` (or `<=`), which
is branched on after the UNTIL test and before the step, which is `V + 1`
(or `- 1`) (`thruDo`, and `generalDo` in the IR). This is the IBM
expansion of the DO, and the reason that the variable never steps past
the limit. **DO LOOP** and **DO FOREVER** belong to the parser: each is
a DoWhile with neither test.

**Compound assignments** belong to the parser and sema alone. The lexer
returns `+=` as `+` followed by `=`. `compoundAt` treats an operator
with `=` directly after it (with touching offsets) as one operator, in
`assignmentAhead` too. Sema builds the value `target op (e)` as an
`ast.Infix`, and analyzes the assignment as any other (`assignTo`). The
target is therefore evaluated twice, so a function reference in its
subscripts or locator (`targetCalls`) is NOTIMPL rather than called
twice.

**SELECT (e)** holds e in a `Held` value of a new part, `HeldSelect`,
which the IR stores before the first WHEN. Each WHEN expression becomes
`held = value`, by the comparison rules of sema (`whenTest`), so strings,
numbers, and bit strings compare as `=` would compare them. A SELECT in
an action holds its own subject, so `selectStmt` restores the map entry
of the outer SELECT after the group, because the tests of an outer WHEN
are lowered after the code of an inner group. The string and bit
lowering learned to read a Held value (`textOf`, `bitsOf`).

**Other forms.**

- **UNALIGNED** and **NONVARYING** are attribute words for fields that
  ALIGNED and VARYING already have, and set the defaults.
- **ALLOCATE and FREE lists** keep their further items in `Also`. Each
  item is analyzed as a statement of its own, and lowered in turn.
- **Hex constants** belong to the lexer. `'..'X` is a String token of
  the decoded characters, and `'..'XN` is a HexNumber token carrying its
  value, which sema types as FIXED BINARY(31). Either suffix is accepted
  only after a string of hex digits, so text that a preprocessor value
  may produce, such as `'Compiled on 'X`, is still a string followed by
  a name.

### 19.7 Array expressions and the array built-ins

IBM array expressions (`sema/arrayexpr.go`, `ir/lowerarrayexpr.go`) are
written once, for one element:

- In an array expression, the `scalar` function of sema, which rejects a
  whole array anywhere else, converts the array into an element
  subscripted by the indices of the loop, which are Held values of the
  `HeldIndex` parts.
- The `*` subscripts of a cross section become the next indices
  (`crossSection`).
- The first array encountered sets the shape (`ArrayLoop`: its symbol
  and the dimensions looped over), and every other array must match it
  (`shaped`).

Because the rewriting happens wherever any reference is analyzed,
everything that accepts a scalar accepts an element: SQRT, `||`,
conversions, and comparisons.

An assignment is an array assignment when its value has a whole array
inside an operation (`arrayOperands`; `A = B` alone remains the copy that
the manual defines), or when its target is a cross section. It becomes
an `ArrayAssign`, and the IR loops over the bounds of the target
(`arrayLoop`, built on `arrayShape` and `eachElement`, so computed and
`*` bounds are read when the program runs), storing one element at a
time, in a stack scope of its own.

A reduction is an `ArrayReduce`, which has the following parts:

- its own loop, with parts of its own (each loop uses `arrayParts` of
  them, so a SUM inside an array assignment does not share the indices
  of the assignment)
- accumulators, given initial values (`Inits`) and updated at each
  position (`Steps`), all ordinary sema expressions
- the result, an accumulator, read like any Held value

One difficulty was the tests in the IR. The parts of a comparison are
built as straight-line code (`collect`), and a reduction is a loop.
`cond` therefore computes the reductions in a test first
(`hoistReduces`, found by `sema.Reduces`), where the test runs, and the
reductions read their results from `reduced`. The test of a DO WHILE is
lowered in its own block, so its SUM is computed on each iteration.

### 19.8 IBM string built-in functions and DATETIME

The string built-in functions that IBM PL/I defines in terms of other
functions are built from the VAX-11 PL/I functions by sema alone
(`sema/ibmstrings.go`):

- UPPERCASE is TRANSLATE with the letters.
- REPEAT is COPY with a count of `MAX(y, 0) + 1`.
- LEFT, RIGHT, and CENTER are SUBSTR of COPY and `||`.

They call the existing analyzers directly (`with`), handing them
arguments already analyzed in an `ast.Analyzed` node, so that a MAX or
SUBSTR declared by the program cannot capture the rewrite. Each one folds
when its arguments are constants, because the analyzers that it is built
from do. An argument read twice (x in `LENGTH(x)` for RIGHT) is
`Shared` when it calls a function.

The rest belong to PLIGRTL:

| Function | Module | Method |
| --- | --- | --- |
| REVERSE | `plirtl_string.mar` | MOVB from the first character to the last |
| INDEXR | `plirtl_string.mar` | CMPC3 at each position, from the last back |
| SEARCHR, VERIFYR | `plirtl_string.mar` | the 256-byte table of SEARCH (`TABLE_OF`), looked up one character at a time from n back |
| TALLY | `plirtl_string.mar` | CMPC3 at every position, counting overlapping matches |
| DATETIME | `plirtl_control.mar` | its four-digit year computed by EDIV |

They occupy vector offsets 512 to 552, and GSMATCH went to 1,40. One trap
is recorded where it was found: PLIG$TIME does not return, but runs on
into CLOCK_FIELDS, so a routine placed between them broke TIME. (The
corpus program `datetime` caught it.)

### 19.9 Integer built-in functions and programmer-named conditions

The IBM integer built-in functions (`sema/ibmints.go`) are FIXED
BINARY(31) `BuiltinCall` statements, which the IR converts into `Op`
nodes:

- IAND, IOR, and IEOR are BitAnd, BitOr, and BitXor. INOT is IEOR with
  -1.
- RAISE2 of an integer is Ash.
- ISLL and ISRL are not Ash, because ASHL traps on the bits that it
  shifts out, and a logical shift must not. They use the VAX field
  instructions instead (`logicalShift`). ISRL is EXTZV of the bits of x
  from n. ISLL is INSV of the low 32 - n bits of x at bit n of a cleared
  longword. In both, n is first clamped to the range 0 to 32.

The IR checker had rejected an Ash by a computed count. ASHL accepts
one, reading its low byte, so the check was removed. REM, PRECISION, and
SUBTRACT are built from other analyzers, as the functions of section
19.8 are. PRECISION is the conversion built-in function for the kind of
x, whose conversion stands where a plain conversion would be merged with
the next one. (DECIMAL(D, 5, 1) assigned to a FIXED DECIMAL(9,3) still
loses the second decimal place of D.)

A programmer-named condition is a VAXCONDITION with a constant value
(`CondConst`). The value is the address of a quadword in a psect of its
own, named `CND$` followed by the name, and overlaid by name across
modules (`conditionCell`). The low three bits of the address, which are
the severity of a condition value, are 0, a warning, so an unhandled
condition of this kind is reported and the program continues. A
`CONDITION` attribute declares a name of a class of its own
(`ConditionName`), with no storage. A name that ON, SIGNAL, or REVERT
`CONDITION(c)` finds undeclared is declared in this way in the outermost
block.

### 19.10 CONVERSION, SUBSCRIPTRANGE, and STRINGRANGE

The IBM CONVERSION condition is signaled where VAX-11 PL/I raised ERROR
with PLI$_CNVERR. The failures of PLIG$CVT_FROM_TEXT and
PLIG$CVT_TEXT_BITS call PLIG$$CONVERSION (`plirtl_condition.mar`), which
works as follows:

1. It copies the text into a block of virtual memory, with the position
   of the bad character and a "fixed" flag, and signals PLI$_CNVERR with
   the address of the block.
2. COND_MAP maps that to CONVERSION, number 14. SEARCH_FRAME passes it
   only to an ON CONVERSION unit (or to a VAXCONDITION for that value),
   never to ANYCONDITION, so the handlers of a VAX-11 program see what
   they always have. PLIG$MAIN_HANDLER lets an unhandled one return.
3. When the signal returns, PLIG$$CONVERSION examines the flag:
   - If the flag is set (because ONSOURCE() = or ONCHAR() = ran, through
     PLIG$SET_ONSOURCE or SET_ONCHAR), it returns the descriptor of the
     copy, which the calling routine puts in its argument list before
     starting again.
   - If the flag is clear, it calls PLIG$ERROR(8) itself, outside the
     handler.

Raising ERROR inside the main handler was the first attempt, and it was
wrong: a nested signal skips the frames being handled, so the ERROR
ON-unit of the main procedure was never found. A field of a GET goes
through the same routine, so a fixed field is converted, and the GET
continues with its next item (section A.4.1 of the survey).

SUBSCRIPTRANGE and STRINGRANGE follow the same path, with less to do.
PLIG$ERROR, given one of the `/CHECK` codes (10 to 20), first signals
the cause itself: PLI$_SUBRANGEn, or PLI$_SUBSTR2 or 3. COND_MAP maps
these to condition 15 or 16, which only their own ON-units accept. When
that signal returns, ERROR follows as before.

### 19.11 Debugger coverage

The Phase 132 table marked a name unplaced (`-`) whenever the program
computes its location at run time. The dynamic forms of the errata made
that true of most names worth examining, so the table learned three new
kinds of location (`table.go` in `internal/dbgtable`) and one new field:

- **`H:n`**, a parameter with `*` bounds. Argument n holds the address
  of its class A descriptor. The table uses the argument list, not the
  frame slot that the entry code copies the address to, because
  `/OPTIMIZE` may keep that slot in a register, and AP is the one place
  where the address always is. (A procedure whose ENTRY statements have
  the parameter in different positions leaves it unplaced.)
- **`C:sym`**, a CONTROLLED variable. sym is its STATIC anchor, which
  holds the address of the header of the newest generation. The
  variable is 16 bytes further on. An array with computed bounds has its
  descriptor there, and the length of a `CHARACTER(N)` is the third
  longword of the header. With no generation, the debugger reports
  `%DEBUG-W-NOTALLOC`. (The table used to write the STATIC line of the
  anchor and then an unplaced line, and the reader kept the last.)
- **`E:bits:desc:base`**, a DEFINED variable. base is its base
  reference, as the debugger reads a name (`NUMS`, `S.X`, `A(2,3)`),
  resolved in the block of the variable when it is examined, then moved
  on by a constant POSITION (in bits, or characters times 8). desc is
  the frame descriptor of an array with computed bounds, or `-`. The
  variable is left unplaced if the table cannot write its base (through
  a pointer, with computed subscripts including those of an iSUB, or a
  member of an array of structures), or if its POSITION is computed.
- **The tenth field of an M line**, for a member of a structure whose
  member sizes are found at block entry (section 19.4):
  - `P:n` (or `I:n`, in a register cell): a "past" slot from which the
    constant offset of the member counts
  - `P:n` with offset 0: the address-and-length slot of a sized string
  - `G:n`: the descriptor of a sized array

The IR records the slots behind these in `Program.Debug`
(`ir.DebugSlots`, by symbol): the descriptor of a DEFINED or sized
array, the past and location slots of a sized member, and the argument
of a `*` parameter. A slot that the register allocator moved now points
at its cell (`Slot.Cell`), so the table follows a past slot into its
register. Strings of computed length needed nothing new. Their frame
slot already held the address and length, the `P:` form that a
`CHARACTER(*)` parameter has, and only the "unplaced" rule changed
(`reachable` in `codegen/debugtable.go`).

On the debugger side (`pli.go`), the changes are as follows:

- `pliStorage` returns a `pliWhere`, which can carry the address of a
  descriptor beside that of the storage, and a bit offset (for a
  DEFINED bit string).
- `pliDescribed` now reads the element size from DSC$W_LENGTH when the
  table has none (for `CHARACTER(*)` elements), and walks the strides by
  columns when DSC$B_AFLAGS has FL_COLUMN. A FORTRAN array passed to
  `M(*,*)` therefore shows `M(I,J)` as `IA(I,J)`.
- The members of a sized structure that have bases are found when the
  structure is found (`pliMemberBases`), and are used both for
  `EXAMINE S.X` and for `EXAMINE S`, member by member.

Two smaller gaps closed at the same time:

- A register value of an outer block, or of a routine at an outer call
  level, was read from the CPU, which by then held the value of the
  inner routine. `frameRegisters` now finds the call level whose frame
  holds the name, and reads what that call saved.
- DEPOSIT to a PICTURE edits the value through `internal/pli/picture`,
  the leaf package that sema and the tests already use, so the edit of
  the debugger is that of the compiler.

**Testing.**

- `TestDebugTable`: the new locations, in both modes.
- `TestPLIReach` in `internal/debugger`: a program with every form,
  examined and deposited in both modes, including, under `/OPTIMIZE`,
  register cells of an outer routine reused by the inner one.
- `TestPLIColumnMajorArgument`: a FORTRAN `%DESCR` of `IA(2:3,4)` passed
  to PL/I.

The following remain unplaced: a BASED array with computed bounds and a
structure with a REFER array (their bounds belong to the object), and
the DEFINED forms listed above.

### 19.12 Routine names, the file block, and two remaining defects

**SET BREAK by a PL/I name.** The MACRO name of a PL/I routine is its
path of PL/I names joined by periods (`DBGP.INNER`,
`DBGP.INNER.BEGIN$16`), which MACRO expressions recognize. Under
`SET LANGUAGE PLI`, however, a period introduces a member, and `INNER`
or `BEGIN%16` alone is not a MACRO symbol. When an expression fails,
`evalWhole` in the debugger (`examine.go`) therefore tries
`pliRoutineAddress` (`plilines.go`), which matches against the PL/I
names of the R lines:

- The last part of the text is the name of the routine, and the parts
  before it are the blocks around it, innermost last.
- The name of the module comes first, if given (`MODULE\OUTER\INNER`;
  under PLI, `OUTER.INNER` also works).

The result is the entry of the routine, so SET BREAK, SET TRACE, CANCEL
BREAK, /RETURN, and EXAMINE/SOURCE all accept PL/I names with no change
of their own, and the break stops past the prologue, as for any PL/I
routine. Two blocks may share a name (an internal X in A and another in
B). The debugger chooses, in order:

1. the one that the PL/I scope rule finds from where the program is (the
   current block, a block around it, or a block that either contains)
2. otherwise, one in the same module
3. otherwise, the first in sorted order

This is a govax rule; the VMS behavior is unconfirmed.

**The file block.** Phase 133 wrote the declarations outside every
procedure into the part of the table for each external procedure
(section 17.6), and the reader kept the last line for a name, so the
`X` of a procedure itself hid the `X` of the file. A member name was a
different matter. The lookup searched every major structure of the block
for it, so a file-level `FS.E` beside `PS.E` in a procedure made `E`
ambiguous, where PL/I selects the member of the procedure.

The declarations of the file are now a block of their own, `$FILE.`
(`dbgtable.PLIFileBlock`, a name that no compiled routine can have,
because no routine name ends with a period). It is written once, after
the statics (`writeFileTable`), when the file declares a variable, and
is named as the parent of each external procedure. The ordinary walk
from block to block does the rest. The block has no frame, so it holds
only STATIC, BASED, CONTROLLED, and DEFINED names, which is all that a
file can declare. SHOW SYMBOL names its variables `MODULE\NAME`. The
pointer of a BASED variable and the base of a DEFINED variable are now
looked up from the MACRO name of the block, with the name of the module
in front (`MODULE\DBGP.INNER\P`), not from its PL/I name, which two
blocks may share.

**The STRING FCB after a GOTO.** A PUT STRING or GET STRING obtains an
FCB of its own from LIB$GET_VM (section 12.7), which `STRING_END`
releases. A GOTO out of an ON-unit in the middle of the statement never
reached `STRING_END`, so the FCB (and the field buffer of a GET) stayed
allocated: 2,856 bytes for each abandoned statement, as `strgoto`
measured. The fix works as follows:

- Each string FCB in use is now on a list (`STRING_LIST`, linked through
  a longword past the file fields, `STRING_LINK`).
- Each one holds the address of the state of its statement in
  `FCB_BUSYSTATE`, which a string FCB had no other use for.
- `STRING_BEGIN`, given the frame of the starting statement, first
  releases every FCB whose state is at or below that frame: either in
  the same frame (statements in one frame run one at a time, so the
  earlier one was abandoned), or in a frame that no longer exists.

This is the RECURSIO rule of PLIG$IO_BEGIN for files (section 12.3).
As there, the reclaiming waits for the next STRING statement, so
abandoned FCBs never accumulate beyond one for each frame. The corpus
program `strgoto` abandons 50 PUT STRING statements by a local GOTO, and
50 GET STRING statements by a GOTO out of their procedure, and the bytes
in use reported by LIB$STAT_VM are unchanged after one more PUT STRING.

**A flaky test.** `TestLinkAgainstGovaxShareableImages` compares the
header of MAIN2.EXE with that from VMS, with the link time and linker ID
masked. Once, it found a difference at 0xA8. The cause was as follows:

- Two console tests, `TestLink_imageHeaderNames` and
  `TestMacro_headers`, set `dclcmd.BuildVersion`, which every LINK in
  the process reads, while running in parallel with the other tests.
- MAIN2, linked in that window, received the linker ID
  `GOVAX V1.0-118`, which extended past the 8 bytes that the mask
  covered (the mask began the IHI block at 0x58, not 0x60).

Both tests now run in a process of their own (`testproc.Isolate`, as
`TestFortran_header` already did), and the mask covers the whole linker
ID.

**Testing.**

- `TestPLIBreakAtRoutineName`: B, BEGIN%14, `TWIN\A\X`, `A.X`, CANCEL
  BREAK, and the twin X chosen from inside B.
- `TestPLIFileLevelScope`, in both modes: `E` as the member of the
  procedure, `FS.E` of the file, `FONLY`, a BASED variable through a
  file-level pointer, the form of SHOW SYMBOL, and a DEPOSIT that leaves
  the member of the file unchanged.
- `TestDebugTableFileBlock`: one file block, as the parent of two
  procedures.
- The corpus program `strgoto`.

### 19.13 Remaining work

Each item is in the survey of `planning/PHASE-135 - Errata.md`, marked
where it was written. The following are still `%PLIG-E-NOTIMPL`:

- **Computed extents** (A.1):
  - a BASED or CONTROLLED array of strings of computed length
  - in a structure: a sized member in an array of structures, a union,
    or a sized array; the computed members of BASED (without REFER),
    CONTROLLED, and DEFINED structures; and `BIT(*)` and
    `CHARACTER(*) VARYING` members
  - INITIAL of a BASED array with computed bounds, or of a sized
    structure
  - arrays of unaligned bit strings with computed or `*` bounds
  - the rarer forms of REFER: a REFER bit or VARYING string, REFER in an
    array of structures or a union, and SIZE of a REFER structure
- **Strings of computed length** in the extents of a declaration and in
  the limits of a DO (A.2.1).
- **Other forms** (A.2):
  - an ENTRY statement whose RETURNS type differs from that of its
    procedure
  - a pseudovariable as the target of PUT STRING or GET, and PUT STRING
    to a whole array with computed bounds (each needs a compiler
    temporary that sema cannot create without its appearing in the map
    and the table)
  - in record I/O: computed ENVIRONMENT Booleans, a computed
    DEFAULT_FILE_NAME or IGNORE_LINE_MARKS in a declaration, `*` and
    REFER variables as INTO and FROM, and BIT or picture KEYTO targets
  - a non-integer computed iteration factor
- **Extensions**:
  - a cross section as an argument (it needs a descriptor with a stride)
  - the IBM DAYS, DAYSTODATE, SECS, and SECSTODATE functions
  - condition prefixes, and SIZE
  - a compound assignment whose target contains a function reference

The following were measured and left as they are: the 4 KB temporaries
of a `BIT(*)` value (A.1.9), the call for each item in the PUT path
(A.4.3), the `/CHECK` checks that the optimizer could prove (A.6.4), and
the list of the optimizer itself (A.6.5). *(Phase 205 took up the last
two. Its ranges remove the checks that they prove, and it did everything
on the list of the optimizer except the incremented address; see
section 15.6.)*

The following are not planned:

- the RAB bits of the terminal, and the unused ENVIRONMENT options
  (A.4.4, A.4.5)
- real DST records, and a direct object writer (A.6.6)
- the conventions of the VMS PLIRTL, and FOR$ aliases in FTNRTL (A.7.1,
  A.7.2; section 12.5 of PLI-MANUAL.md lists the FTN$ names instead)

The debugger still cannot locate a BASED array with computed bounds, a
REFER structure, or the DEFINED forms of section 19.11. COMPLEX, the IBM
C1 extension, belongs to Phase 136. *(Resolved in Phase 136: section
20.)*

## 20. Complex data

Phase 136 (`planning/PHASE-136 - PLI COMPLEX.md`) took the IBM COMPLEX
mode into the govax PL/I, for FIXED and FLOAT, in formats F to H. The
VAX has no complex instructions. The govax FORTRAN compiler already
performs complex arithmetic by splitting each expression into a tree for
its real part and a tree for its imaginary part. The PL/I compiler does
the same, but one pass earlier, for a reason worth examining.

### 20.1 A separate kind

A complex type is `sema.Complex`. The kind of its parts is in
`Type.Part`, and the precision, scale, and format of the parts are in
the usual fields. `Real()` returns the type of the parts, and
`ComplexOf(t)` returns the complex type for a real type.

Complex could have been a flag on the real kinds, but then every
existing rule would have treated a complex value as arithmetic. Making
it a separate kind reverses that:

- `IsArithmetic` is false for it, so every rule written before complex
  values existed rejects one (`%PLIG-E-COMPLEXUSE`: for a subscript, the
  control variable of a DO, `<`, or an argument of MAX) until the rule
  is extended. Nothing silently treats a complex value as its real part.
- The rules that are extended use `IsNumeric` (real or complex):
  `numericOperand`, the target of a GET, data-directed I/O, and the
  computational types.
- `Size` is twice the size of the part, and `Align` is that of the part.
  A member of a structure is laid out by `storageBits`, which doubles
  the size for a COMPLEX attribute set.

### 20.2 Splitting in sema

FIXED arithmetic is where the work lies in this compiler: derived
precisions, scale factors lined up, constants folded exactly, and
overflow checked. All of it lives in the `arithmetic` function of sema
(the result-type table, `arith.go`) and in the FIXED lowering of the IR.
Splitting complex values in the IR would have meant doing all of that
again for the parts. `complex.go` in sema therefore splits them, with
its own `arithmetic`. A complex expression is one of the following:

- a **place**: a variable, an element, or the value of a function, whose
  parts are `Part` nodes (the location, and the location moved one part
  along)
- a **`Pair`**: two real expressions, each exactly of the part type
- a **`ComplexOp`**: a FLOAT quotient, a power, or a function that
  MTHRTL computes, which the IR calls into a temporary

`parts(e)` returns the two parts of any arithmetic value (for a real
value, the value itself and a 0 of its type). `complexArith` builds the
formulas on page 24 of the IBM manual from them. For example,
`(a*c - b*d, b*c + a*d)` is two calls of `arithmetic` on two calls of
`arithmetic`, each typed, converted, and folded as any real product is.
A part that is used twice must be `reusable`: a constant, or a part of
a variable, is used as it is, and anything else is `Shared`, computed
once (`Shared` was introduced for powers, in Phase 123).

As a result, `38+27I` folds to a `Pair` of two constants without a line
of complex folding code, and `K * L`, for two COMPLEX FIXED BINARY(15)
values, types its parts as BIN(31) by the real rule. Only a FLOAT
quotient (`foldComplexDiv`, the step form of OTS$DIVCx) and a constant
integer power (`foldComplexPower`, `PowerBySquaring` of the step forms)
need folding code of their own.

The built-in functions (`complexfns.go`) are small for the same reason:

- REAL and IMAG are `parts`.
- CONJG is a `Pair` with one part negated.
- COMPLEX is a `Pair` of two converted arguments.
- ABS is a `BuiltinCall` of FnAbs whose argument is complex.
- SINH, COSH, TAN, TANH, ATANH, and ATAN, which MTHRTL does not provide
  in any format, are trees of real built-in functions and complex
  operations (`complexFunction`), so they work in F, D, G, and H at
  once.

`REAL(Z) = 1` has a `Part` as the target of an assignment. The target
analysis of sema accepts a `Part` of a writable variable or element
(`partTarget`).

### 20.3 The IR: places and calls

The IR has no complex statements. The location of a complex value is a
`Mem` for the whole value, and `partPlace` moves it one part along. The
indexed mode of the code generator multiplies the index of an element by
the size of the element, so the imaginary part of an element needs
nothing new.

`storeComplex` stores a `Pair` part by part, through `Placed`, a node
that the IR creates to name a location already computed (with the index
of an element computed once, `steady`):

- When neither part is a constant, the real part goes into a temporary
  first, then the imaginary part goes into the target, and then the
  temporary does, so that `Z = Z * W` reads the old real part of Z.
- A constant part is stored last, because it reads nothing.
- A location of the same type is copied whole (MOVC3), and one of
  another type is copied part by part, with each part converted
  (`convertedTo`).

`forgetShared` drops the `Shared` values that a complex store computed,
so a tree lowered twice computes them twice.

The calls reuse two statements. `ir.Floating` has a `Complex` flag,
which doubles its `Size`.

- A complex `Power` calls an OTS$ routine with complex values passed by
  value (OTS$DIVC, OTS$POWCJ, and related routines), with the parts
  pushed by MOVQ or MOVO, and the result returned in R0 and up.
- A complex `MathCall` calls a routine with arguments by reference.
  MTH$CSQRT returns its result in R0:R1, while MTH$CGSQRT and the H
  routines of PLIGRTL return it through a hidden first argument (for a
  result over 8 bytes).

The optimizer also sizes a floating operand by `Size` (`floatPlace`), so
a store of the imaginary part of a complex value is not mistaken for a
dead store. `MathCall.Long` passes the integer exponent of PLIG$CHPOWJ by
reference.

### 20.4 PLIGRTL support

`PLIRTL_COMPLEX.MAR` provides what MTHRTL lacks:

- the H_floating routines (PLIG$DIVCH, CHABS, CHSQRT, CHEXP, CHLOG,
  CHSIN, CHCOS, CHPOWJ, CHPOW), with the same instructions, in the same
  order, as the FTN$CH routines of FTNRTL
- PLIG$CPOWF, D, G, and H, which apply the IBM rules for a base of 0
  before calling the corresponding OTS$POWCC routine

`TestPLIComplexHAccuracy` runs each H routine beside the corresponding G
routine of MTHRTL, and measures both against a 400-bit model (the
big-number functions of `mthfn`).

Conversions and stream items use a descriptor of a govax class, 192: a
header longword, followed by the class SD descriptor of each part
(`complexItem` builds it in the frame from the prototypes of the parts).

- `PLIG$CVT_TEXT` and `PLIG$IO_PUT` call `PLIG$$COMPLEX_TEXT` for the
  IBM text form: the characters of the real part, the signed characters
  of the imaginary part, and I, right-justified in a width of twice the
  width of the real part, plus one.
- `PLIG$CVT_FROM_TEXT` splits a string at its central sign
  (`COMPLEX_FROM_TEXT`) and reads each part. Given a real target, it
  keeps only the real part (`REAL_ONLY`).
- `ComplexTextForm` and `SplitComplex` in sema apply the same rules to
  constants.

A complex FIXED BINARY target is read through a complex FIXED
DECIMAL(31) temporary, as a real FIXED BINARY target is read through
packed decimal.

### 20.5 The EDIT C format item, and the debugger

EDIT needed no change to the library. The IBM `C(x)` or `C(x,y)` item
is parsed as a format item that holds its items, and sema converts it
into a group of two: the one item twice, or the two items in order
(`complexFormat`). The IR passes the parts of a complex item to the next
two data items as two real items (`ioEdit`, `putParts`, and the split in
`getScalar`). LIST and DATA go through the class 192 descriptor, so
their text is that of the conversion.

The type word in the debug table is X followed by the type of the part
(`XFLG`, `XFD7,2`). The debugger reads such a variable as two values of
the type of its part (`pliPart`) and displays `re+imI`, and DEPOSIT
splits its text by the rule of `SplitComplex`.

### 20.6 Remaining work

- Complex pictures. (IBM allows a COMPLEX picture; VAX-11 PL/I pictures
  are FIXED DECIMAL only.)
- Complex arguments of the built-in functions that section A.5 of the
  phase doc does not list (ADD, MAX, PRECISION, ...).
- Folding the mathematical functions of complex constants (`mthfn` has
  no complex model).

Two known limits remain. TAN, TANH, and related functions of a complex
value overflow where their COSH or SINH of twice the imaginary part
overflows, even though the value tends to ±i. The IBM FIXED quotient
overflows where its denominator does.

## 21. Validation on a real VAX

govax had no VAX-11 PL/I to compare its compiler with, so the expected
output of the corpus was worked out by hand from the manuals. What *can*
be checked against a real VAX is everything after the compiler:

- whether the MACRO that the compiler writes means the same thing to the
  VMS MACRO assembler and linker as it does to those of govax
- whether PLIGRTL, assembled and linked there, works with the VMS RMS,
  condition handling, LIBRTL, MTHRTL, and OTS$
- whether the govax CPU runs it all as a VAX does

`testdata/pli137` performs that check. It is built in the same way as
the FORTRAN rounds (`testdata/ftn86`, `testdata/f90r`).

**The volume.** `gen.go` writes `exchange.cmd`, a console script that
creates an RD54-sized volume with govax. The volume holds:

- the 19 MACRO sources of PLIGRTL
- the sources of the corpus, in `[PLI]`
- each corpus program and each optimizer kernel, compiled by the govax
  PLI command with `/MACRO/NOOBJECT` into a directory of its own, once
  with `/OPTIMIZE` (`[NAME]`) and once without (`[NAMEN]`), together
  with the files that the program reads
- the programs of several modules (with their FORTRAN modules compiled
  by the govax FORTRAN compiler), and the builds of the variants, in the
  same way
- PCALC, compiled both ways, with the fcalc scripts

Only `.MAR` files go to the VAX; no govax object or image runs there.

**The procedure.** `PLI137.COM` does the following:

1. builds PLIGRTL with the VMS MACRO assembler and linker (LINK without
   `/NOSYSLIB`, so that the VMS IMAGELIB supplies the LIBRTL symbols)
2. defines the logical name `PLIGRTL` for it
3. builds and runs PCALC and every program against it

Each program has a section of the log, headed `==== NAME`, with the
messages from the assembly and the link (there should be none), the
output of the program, and `$STATUS`. `copyout.cmd` copies back the log,
and the objects of PLIGRTL and PCALC, for a byte-for-byte comparison
with what the VMS MACRO assembler generated from the same sources.

**The rehearsal.** `TestPLI137Procedure` (`internal/console`) runs the
same volume and procedure on govax. The volume builds in under 3
seconds, and the procedure runs in about 16. The section for each
program is checked against its `name.out`. A log file is not a
terminal, and 87 of the 364 runs differ for that reason alone, in three
ways that `pli137FileDifferences` names. Each comes with a check of what
must still hold:

| Difference | Reason | What must still hold |
| --- | --- | --- |
| Line width | SYSPRINT is 132 columns when writing a file, not the 80 of the test terminal | The same text, apart from blanks and line ends |
| Line order | A PUT writes its line to a file when the line ends, so a line that a condition interrupts is written at image exit, after the messages of the condition | The same lines, in another order |
| Prompts | A prompt is not written to a file | — |

**Findings.** The round ran three times on VMS 7.1 (a simh VAX 8600).
The log of Phase 137 records each run, and `TestPLI137Oracle` checks the
govax log against the last (`vax/round3`). The code that `/OPTIMIZE`
generates has changed since that round (section 15.6), so the test now
compares the `/OPTIMIZE` builds without their code addresses. The
`/NOOPTIMIZE` builds still match to the last address. PLIGRTL assembled
and linked with no message each time, and every program built. The MACRO
from the compiler meant the same to the VMS MACRO assembler as to that
of govax. What the rounds found was in PLIGRTL and in the govax VMS:

- **A GOTO out of an ON-unit** unwound too far. The VMS `$UNWIND` does
  not count the frames between a handler and its establisher while a
  second condition is active (the Internals book, 4.4.5), and no depth
  can stop in the establisher itself (4.4.6). The govax `$UNWIND` now
  counts as VMS does, and PLIG$$UNWIND_TO unwinds in two steps: first
  the frames of the ON-unit, back to CALL_UNIT, and then from inside the
  first handler out to the label.
- **The name of a file in a message** is `!AD` in the PLIMSG texts, a
  length and an address. The signal of a file condition now carries
  both.
- **ALLOCATE with an OFFSET to set** stored the address unconverted,
  which the govax memory tolerated and the VMS memory did not.
- **A condition raised in an ON-unit that the main procedure
  established** skips the frame of the main procedure in the VMS search
  (4.3.3), and with it the defaults of PLIG$MAIN_HANDLER: an ENDPAGE
  there produced a warning and a traceback. NESTED_HANDLER now applies
  the defaults that continue execution (ENDPAGE, FINISH, NAME) itself.
- **RMS block reads** set RAB$W_RSZ to stop at the end-of-file byte,
  although the transfer is whole blocks. A short last block is a short
  record, so a READ of it into a `CHARACTER(512)` raises ERROR. The govax
  RMS had returned 512. The probe is `testdata/pli137/blk137.mar`.

What still differs is listed in `pli137VMSDifferences`, each with its
reason:

- names that govax has and VMS does not (FTN$SECNDS,
  GOVAX-I-NOGENERATION)
- the routine names in a traceback (the govax MACRO assembler uses
  the names from the compiler; the VMS assembler uses the MACRO labels)
- a PC inside PLIGRTL
- TYPE of a print file into a batch log (DEVIATIONS.md)
- the last two bits of H_floating results, within the limits of Phase 77

A PL/I message is compared by its identification alone: the VMS texts
come from PLIMSG, and the govax texts are its own.

## 22. A map of the source

This section lists where each part of the PL/I program lives, so that
you can find the code that a section describes.

**The compiler** is `internal/pli`, with a package for each pass, and a
`doc.go` in each package:

| Package | What it holds |
| --- | --- |
| `pli` | The driver (`compile.go`: `Compile`), the inputs to the listing (`listinginput.go`, `mapinput.go`, `machinecode.go`), and the checks of the compiler itself (`check.go`) |
| `pli/source` | The source pass: reading text, lines, and `%INCLUDE` (section 3) |
| `pli/prep` | The preprocessor: its declarations, expressions, procedures, `%ACTIVATE`, `%IF`, `%DO`, and listing controls (section 6) |
| `pli/lex` | Tokens |
| `pli/ast`, `pli/parse` | The syntax tree, and the parser: declarations, statements, expressions, and I/O statements |
| `pli/sema` | Names and types: scope (`scope.go`), declarations and attributes (`decl.go`, `attrs.go`, `structures.go`, `arrays.go`), storage (`storage.go`, `pointers.go`, `areas.go`, `defined.go`, `refer.go`, `sized.go`), arithmetic and conversion (`arith.go`, `convert.go`, `power.go`, `complex.go`), the built-in functions (`builtins.go` and related files), conditions, stream and record I/O (`stream.go`, `format.go`, `record.go`, `files.go`, `environment.go`, `datadirected.go`), and the IBM extensions (`arrayexpr.go`, `ibmstrings.go`, `ibmints.go`) |
| `pli/strfn` | The single definition of the string built-in functions, which the preprocessor and constant folding in sema share |
| `pli/picture` | Pictures: their rules, what a picture edits, and a value extracted from its characters, for constant folding in sema and for the block that PLIGRTL edits by |
| `pli/ir` | The lowering to the IR, a `lower*.go` for each part of the language: statements, expressions, decimal and floating arithmetic, strings and bits, arrays (whole, sized, `*`, array expressions), structures, calls, conditions, stream, record, and data-directed I/O, pictures, complex values, and `/CHECK` |
| `pli/opt` | The `/OPTIMIZE` passes over the IR, in the order of `opt.go`: the analyses (`graph.go`, `places.go`, `effects.go`, `confined.go`, `descriptors.go`, `ranges.go`, `flowranges.go`, `webs.go`), a file for each pass, inlining (`inline.go`), the register allocator (`registers.go`), and the instruction pass `tests.go` (section 15) |
| `pli/codegen` | MACRO from the IR: routines and frames, statics, expressions, decimal and floating code, powers, conversions, the `/OPTIMIZE` forms (`optforms.go`), the register count and the scratch registers shared with the allocator (`fit.go`, `scratch.go`), the source as comments, and the debugger table (`debugtable.go`) |
| `pli/listing` | The listing: source, levels, replacements, the storage map, the cross reference, and machine code |
| `pli/diag` | The messages, in one table |
| `pli/sysdef` | The definition modules (`$SSDEF` and the rest), and the declarations of the system services and routines, generated from the govax tables |

**Shared with FORTRAN**:

| Package | What it holds |
| --- | --- |
| `internal/macgen` | The MACRO writer, the instruction list, and the instruction passes: `peephole.go`, `branches.go`, and `far.go` (long routines) |
| `internal/flow` | The control flow graph, dominators, and loops |
| `internal/mthrtl/mthfn` | The arithmetic of the mathematical functions, which constant folding uses |
| `internal/rtlbuild` | The build of the run-time libraries |
| `internal/builtinimage` | The images built into govax |

**PLIGRTL** is `internal/plirtl`:

- `mar/plirtl_*.mar`: the modules of the library (vector, control,
  stream, convert, bits, picture, string, storage, condition, goto,
  file, print, getlist, edit, record, env, filebif, data, complex)
- `plirtl.opt`: the options file
- `build` and `mkplirtl`: the build that `go generate` runs
- `plirtl.exe`: the committed image

Its messages are the VMS `PLI$_` values with govax texts
(`internal/vmsdef/plimessages.go`).

**The command and the tools around it**:

- `internal/dclcmd/pli.go`: the PLI command (sources, `%INCLUDE` files,
  and outputs)
- `internal/dclcmd/pliobject.go`: the object, assembled by the govax
  MACRO assembler in memory
- `pliCmd` in `cmd/govax/grammar.go`: the `govax pli` subcommand
- `internal/debugger/pli.go` and `plilines.go`: the PL/I language of the
  debugger
- `internal/bootdata/files/help/pli.hlp`: HELP PLI

**PCALC** is `internal/pcalc`:

- `src/`: its sources and include files, in the order of `src/compiles.txt`
- `build` and `mkpcalc`: its build
- `pcalc.exe`: the committed image
- `buildpcalc.com`: the build procedure on the system volume

**Other images written in PL/I** are also committed, and are built by
the compiler: `internal/dclshr` (TYPE.EXE and DCLSHR.EXE),
`internal/what` (WHAT.EXE), and `internal/mountcmd` (VMOUNT.EXE and
DISMOUNT.EXE). A change to the code that the compiler generates changes
these images and PCALC, so run `go generate` for each of them after such
a change.

**The tests.** The package for each pass has its own tests. The
end-to-end tests are in `internal/console`:

- `pliprograms_test.go`: the corpus (`testdata/pli`, with its `modules`
  and `variants`) and the kernels (`testdata/opt131/kernels`,
  `testdata/opt205/kernels`)
- `plirandom_test.go`: random programs, compiled with and without
  `/OPTIMIZE` (section 15.6)
- `pcalc_test.go` and related files: PCALC on the fcalc scripts
  (`testdata/fcalc`) and on its own (`testdata/pcalc`)
- `plirtl_test.go`: the PLIGRTL routines
- the probe oracles `pli130_test.go`, `pli135_test.go`, and
  `pli137_test.go` (the VMS round), with their probes in
  `testdata/pli130`, `pli135`, and `pli137`

`testdata/pli127` is the probe that supplied the `PLI$_` values.
`tools/testtimes` keeps every PL/I subtest under 30 seconds.
