# Inside govax's PL/I

This is a guided tour of govax's PL/I compiler and its run-time library,
GOVAX$PLIRTL, for someone who wants to know how they work, or to write a
compiler of their own for the VAX under VMS. No knowledge of compiler
writing is assumed: each section explains the idea first, then shows how
govax does it, with a small PL/I example followed through. It is written
with the compiler, a phase at a time
(`docs/planning/PHASE-119 - PLI support.md` lays out the program; its
Part B holds the decisions this tour refers to). The user's side is the
[govax PL/I User's Manual](PLI.md). The FORTRAN compiler has a tour of its
own, [Inside govax's FORTRAN](FORTRAN-INTERNALS.md); the two compilers
share their shape, and this tour points to the FORTRAN one where a
mechanism is the same.

> **Status (2026-11-30).** Phase 119, the groundwork, is done: the PLI
> command, the compiler's driver and messages, the source pass, and
> GOVAX$PLIRTL's build. Sections 1 and 2 describe the whole design and
> what of it exists; section 3 is the source pass. Each later section is
> written by the phase that builds what it describes.

## Contents

1. [What a compiler does](#1-what-a-compiler-does)
2. [The shape of govax's PL/I](#2-the-shape-of-govaxs-pli)
3. [Source text and `%INCLUDE`](#3-source-text-and-include)
4. One program through every pass (Phase 120)
5. Declarations, scope, and storage (Phase 121)
6. The preprocessor (Phase 122)
7. Arithmetic and packed decimal (Phase 123)
8. Strings, bits, and pictures (Phase 124)
9. Blocks, frames, and calls (Phase 125)
10. Based storage and areas (Phase 126)
11. Conditions and ON-units (Phase 127)
12. Stream I/O and GOVAX$PLIRTL's files (Phase 128)
13. Record I/O and ENVIRONMENT (Phase 129)
14. PL/I and VMS (Phase 130)
15. The optimizer (Phase 131)
16. Listings and the debugger (Phase 132)
17. A whole program: PCALC (Phase 133)
18. A map of the source (Phase 134)

## 1. What a compiler does

A compiler turns a program written for people into one written for a
machine. It doesn't do it in one step: it works in **passes**, each
reading what the one before it made and handing on something a little
closer to the machine. govax's PL/I compiler has these:

```text
 METRIC.PLI
     |
     v
 source text ----- the file's lines become one stream of characters,
     |             each remembering its file, line, and column; comments
     |             are removed; %INCLUDE pulls in other files
     v
 preprocessor ---- PL/I's compile-time language runs: %DECLARE, %IF,
     |             %DO, %PROCEDURE, %REPLACE rewrite the program's text
     v
 lexer ----------- characters become tokens: names, numbers, strings,
     |             operators, punctuation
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
(`internal/dclcmd/pli.go`) reads the source and writes the MACRO file, so
each pass is tested on programs held in memory.

The MACRO writer and the instruction list the code generator fills are
shared with the FORTRAN compiler, in `internal/macgen`, because they know
nothing of either language: MACRO's column layout and line length, and
the work of choosing short or long branches, which MACRO checks but won't
do for you.

GOVAX$PLIRTL, the run-time library, is MACRO-32 source in `internal/plirtl`,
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
  handlers: a block with ON statements has GOVAX$PLIRTL's handler in its
  frame, which finds and runs the right ON-unit when VMS signals a
  condition.

### What exists so far

Phase 119 built the pieces every later phase stands on:

- **The driver**, `internal/pli` (`compile.go`): `Compile(Options,
  []File) Result` runs one compilation, of one file or of several the
  command joined with `+`, and returns the MACRO file's text and the
  messages. Phase 119's driver ran only the source pass and wrote every
  line read as a numbered comment, a module MACRO assembled to nothing;
  since Phase 120 it runs every pass but the preprocessor and the
  optimizer, and the MACRO file holds the program's code with each line
  as a comment before it. The MACRO file is laid out by
  `internal/macgen`'s `Writer` and `Code` (since Phase 120), which
  FORTRAN's code generator uses too; `macgen` also holds the branch passes
  the PL/I optimizer will share.
- **The messages**, `internal/pli/diag`: one table of identifiers,
  severities, and texts (`messages.go`); a `Message` prints as
  `%PLIG-E-NOTIMPL, ...` with the line quoted and a caret under the
  column; a `List` collects a compilation's messages, says whether it
  failed (an E or F message), and makes the closing `%PLIG-I-SUMMARY`,
  written only when there was something to report.
- **The source pass**, `internal/pli/source` (section 3).
- **The command**, `internal/dclcmd/pli.go`: it reads the sources from a
  volume or the host, gives the compiler an `Opener` that finds
  `%INCLUDE` files (`pliIncludes`), and writes the MACRO file. The
  compiler never touches a file itself.

### How GOVAX$PLIRTL is built and found

GOVAX$PLIRTL is built the way a VMS programmer would build a shareable
image, but by Go code, so the build is part of `go generate` and the
result is the same on every machine:

```text
 mar/plirtl_vector.mar --MACRO--> PLIRTL_VECTOR.OBJ --+
 mar/plirtl_control.mar --MACRO--> PLIRTL_CONTROL.OBJ --+
  mar/plirtl_stream.mar --MACRO--> PLIRTL_STREAM.OBJ  --+--LINK/SHAREABLE--> plirtl.exe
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
later library. The vector holds five entries so far: `PLIG$VERSION`
(offset 0), `PLIG$STOP` (8), and the stream output a compiled PUT LIST
calls, `PLIG$PUT_BEGIN` (16), `PLIG$PUT_ITEM` (24), and `PLIG$PUT_END`
(32), in `plirtl_stream.mar`.

When RUN activates a program, or LINK resolves its symbols, the library
is looked for where VMS would look: a logical name `GOVAX$PLIRTL`, then
`SYS$SHARE:GOVAX$PLIRTL.EXE`, then the host library directory. Only if
none of those has it is the built-in image used. That last step is a
table, `internal/builtinimage`'s `Images`: each row an image's name, the
symbol prefix LINK asks it about (`PLIG$`), and its bytes. FTNRTL is the
table's first row and GOVAX$PLIRTL its second. Because the built-in copy
comes last, anyone can change the MACRO sources on the system volume,
run `SYS$SOURCES:BUILDPLIRTL.COM`, and their own build is used from then
on.

## 3. Source text and `%INCLUDE`

The first pass, `internal/pli/source`, turns the files a compilation
reads into one sequence of characters for the passes after it. It does
three jobs: it takes out comments, it settles what a line end means, and
it brings in the files `%INCLUDE` names. The rules are the 1983 manual's
7.2 and 7.4.

**Why a pass of its own?** A lexer wants to look at characters and say
"this is a name, this is a number." It doesn't want to know that the
characters came from three files, that a comment ran across two lines,
or which column a character was in. But the messages a compiler writes
must know exactly that, to quote the line the programmer wrote and point
at the right column. So the source pass hands on a `Text` with two
parallel slices: `Chars`, the characters, and `Pos`, where each one came
from (its `Line`, which knows its file and number, and its column). Any
later pass that has the index of a character can say where it was
written.

**Reading a file as cells.** `newFrame` turns a file into one long slice
of cells, each a character and its position, every line's characters
followed by a newline cell. A comment, a string, or a `%INCLUDE`
statement can then be scanned across lines as simply as within one: the
scanner just walks the slice. The main loop (`readFile`) looks at each
cell and does one of four things: `/*` starts a comment, an apostrophe
starts a string, `%` starts a preprocessor statement, and anything else
is copied to the `Text` as it is.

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

**`%INCLUDE 'file';`** is read where it stands, between statements or in
the middle of one. The pass reads the statement's name, asks its
`Opener` for the file (the command's Opener finds a name without a type
as `.PLI`, in the including file's directory), and reads that file's
cells right there, with a depth one more than the file that included it.
At most four levels are allowed (`MaxIncludeDepth`, the manual's limit).
A file that can't be read, or a fifth level, is a fatal message
(`INCLOPEN`, `INCLDEPTH`), and the pass stops reading.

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

The `Text`'s characters, as a Go string, are:

```text
"SIEVE: PROCEDURE OPTIONS(MAIN);    \n DECLARE LIMIT FIXED BINARY(31) STATIC INITIAL(100);\n\n    PUT SKIP LIST('DONE');\nEND SIEVE;\n"
```

The comment is one blank, and line 1's line end went with it, since it
was inside the comment. The `%INCLUDE` statement is one blank followed by
LIMITS.PLI's text and its newline, then the newline that ended line 3.
The positions say where each character came from: the `P` of `PROCEDURE`
is SIEVE.PLI line 1, column 8; the `D` of `DECLARE` is LIMITS.PLI line 1,
column 1; the `P` of `PUT` is SIEVE.PLI line 4, column 5.

The pass also keeps `Text.Lines`, every line in the order it was read,
an included file's lines after the line that included them, each knowing
how deep its file is included. The driver writes them into the MACRO
file as comments (`;1   1  DECLARE LIMIT ...` for a line included one
deep), and Phase 132's listing will be made from the same lines.

**The preprocessor's place.** PL/I's other `%` statements (`%DECLARE`,
`%IF`, `%DO`, `%REPLACE`, ...) are a small programming language that runs
at compile time and rewrites the program's text. That is the
preprocessor's work, a pass of its own between this one and the lexer
(Decision 5), built in Phase 122. It will read this pass's `Text` and
split it into tokens by the lexer's own rules, so that `%` statements and
program text agree on what a token is. It will then run the `%`
statements and hand the remaining and replaced tokens on, each with its
origin. Until then the source pass reports every `%` statement but
`%INCLUDE 'file';` as `NOTIMPL` and leaves its text in the stream.
`%INCLUDE` itself moves into the preprocessor in Phase 122, because a
`%INCLUDE` inside a `%IF` branch that isn't taken shouldn't be read at
all, and only the preprocessor knows which branches are taken.
