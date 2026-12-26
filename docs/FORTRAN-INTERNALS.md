# Inside govax's FORTRAN

This document is a guided tour of the govax FORTRAN compiler and its
run-time library, FTNRTL. It is written for readers who want to know how
they work, or who want to write a compiler of their own for the VAX under
VMS. The tour was written alongside the compiler, one phase at a time, so a
later section sometimes describes what an earlier phase added.
`docs/planning/PHASE-74 - FORTRAN plan.md` lays out the program, and its
Part B holds the decisions that this tour refers to. For the user's side,
see the [govax FORTRAN User's Manual](FORTRAN-MANUAL.md).

The compiler parses every statement of the language, assigns every
declaration its meaning and its storage, and compiles the executable
statements. It supports the following:

- **Program units:** main programs, subroutines, and functions of every
  type, with ENTRY, alternate returns, adjustable arrays, procedures as
  arguments, the built-in functions, and statement functions.
- **Expressions:** every expression in every type (BYTE, LOGICAL and
  INTEGER of every length, REAL\*4, REAL\*8 in D or G format, REAL\*16,
  COMPLEX\*8 and COMPLEX\*16, and CHARACTER), with every intrinsic
  function.
- **Executable statements:** assignment, every form of IF, DO, and GO TO,
  and CALL, RETURN, STOP, and PAUSE.
- **Data transfer:** READ, WRITE, PRINT, TYPE, ACCEPT, ENCODE, and DECODE,
  in formatted, list-directed, namelist, and unformatted forms. They work
  at the terminal, on internal files, and on the files of units 0 to 119.
  Files may be sequential, relative, or indexed, and accessed
  sequentially, directly, or by key, with ERR=, END=, IOSTAT=, and ERRSNS.
- **File statements:** OPEN (with USEROPEN=), CLOSE, INQUIRE, REWIND,
  BACKSPACE, ENDFILE, DEFINE FILE, FIND, REWRITE, DELETE, and UNLOCK.
- **DEC data extensions:** structures and records, typeless constants,
  VOLATILE, AUTOMATIC, STATIC, the CDEC$ directives, and `/ALIGN`.
- **VMS interfaces:** definition modules, null arguments, condition
  handlers, ASTs, and the system subroutines.
- **Indexed files** by every key (section 22).
- **Recursive routines** that ASTs and handlers can also enter safely
  (section 23).

The compiler does not support the DICTIONARY statement.

Fortran 90 is compiled by the same compiler, beside VAX FORTRAN rather than
in place of it. The `/F90` qualifier, which is the default for free-form
source, settles only the points where the two languages read a program
differently. The Fortran 90 sections cover the following:

- free source form and the Fortran 90 spellings (section 24)
- declarations and kinds (section 25)
- control constructs (section 26)
- arrays as values (section 27)
- procedures with explicit interfaces (section 28)
- dynamic arrays: descriptors, allocatable, automatic, and assumed-shape
  arrays, and array-valued functions (section 29)
- derived types (section 30)
- modules and separate compilation (section 31)
- pointers (section 32)
- the intrinsic procedures (section 33)
- input and output (section 34)
- the compiler's tools (`/STANDARD`, warnings, listings, `/CHECK`, the
  debugger, and the optimizer), extended to the new language (section 35)

The Fortran 95 additions (FORALL, PURE and ELEMENTAL procedures, `NULL()`,
default initialization, and WHERE inside WHERE) are compiled under the same
`/F90` qualifier (section 37). The few features that the compiler omits are
each rejected by name; see ["Fortran 90 features not yet
supported"](FORTRAN-MANUAL.md#fortran-90-features-not-yet-supported) in the
FORTRAN manual.

A real program in each language builds and runs, and has also run on a real
VAX:

- DUNGEON, about 11,600 lines of VAX FORTRAN (section 20).
- fcalc, a scientific calculator of about 11,000 lines of Fortran 90 in
  sixteen modules, written for the purpose (section 36).

The tour follows one small program through every pass (section 1), and then
takes the passes in order. Further programs illustrate declarations and
storage (section 8), the types and how each chooses its instructions
(section 11), control flow and subprograms (section 12), and records
(section 13). Then come FTNRTL, what using VMS requires of the compiler and
the library, the optimizer, testing, the debugger, listings and checks, and
what a real program and a real VAX revealed. Sections 24 to 35 add Fortran
90 a part at a time, each one building on the passes as sections 1 to 23
leave them. Section 36 is a whole Fortran 90 program, and section 37 adds
Fortran 95. The contents below list every section.

Every dump and MACRO listing before section 16 shows the compiler's plain
code, compiled with `/NOOPTIMIZE`, because that is the code the earlier
sections explain. `/OPTIMIZE` is the default for the FORTRAN command.
Each pass's package also has a `doc.go` file that describes the package in
more detail; this tour tells the story across them.

## Contents

Each section stands mostly on its own, but the later sections assume the
passes described in sections 1 to 10. If you are interested only in Fortran
90, you can start at section 24 after reading section 1. Section 21 maps
each topic to the files that implement it.

**The compiler, pass by pass** (AVERAGE, a small program, followed through every pass)

- [1. The shape of the compiler](#1-the-shape-of-the-compiler)
- [2. The driver: `internal/fortran`](#2-the-driver-internalfortran)
- [3. Messages: `internal/fortran/diag`](#3-messages-internalfortrandiag)
- [4. The first pass: source forms (`internal/fortran/source`)](#4-the-first-pass-source-forms-internalfortransource)
- [5. The second pass: lexing (`internal/fortran/lex`)](#5-the-second-pass-lexing-internalfortranlex)
- [6. The third pass: the syntax tree and parsing (`ast`, `parse`)](#6-the-third-pass-the-syntax-tree-and-parsing-ast-parse)
- [7. The fourth pass: semantic analysis (`internal/fortran/sema`)](#7-the-fourth-pass-semantic-analysis-internalfortransema)
- [8. Declarations and storage](#8-declarations-and-storage)
- [9. The fifth pass: the IR and lowering (`internal/fortran/ir`)](#9-the-fifth-pass-the-ir-and-lowering-internalfortranir)
- [10. The last pass: code generation (`internal/fortran/codegen`)](#10-the-last-pass-code-generation-internalfortrancodegen)

**The language, compiled** (how each part of VAX FORTRAN becomes instructions)

- [11. Every type and its instructions](#11-every-type-and-its-instructions)
- [12. Control flow and subprograms](#12-control-flow-and-subprograms)
- [13. Records, typeless constants, and the frame](#13-records-typeless-constants-and-the-frame)

**The run-time library and VMS**

- [14. FTNRTL: the run-time library (`internal/ftnrtl`)](#14-ftnrtl-the-run-time-library-internalftnrtl)
- [15. FORTRAN and VMS](#15-fortran-and-vms)

**Quality: optimizing, testing, and debugging**

- [16. The optimizer (`internal/fortran/opt`)](#16-the-optimizer-internalfortranopt)
- [17. Testing a compiler](#17-testing-a-compiler)
- [18. Debugger support](#18-debugger-support)
- [19. Listings and run-time checks](#19-listings-and-run-time-checks)
- [20. A real program on a real VAX](#20-a-real-program-on-a-real-vax)
- [21. Source map and advice](#21-source-map-and-advice)

**Later additions to VAX FORTRAN**

- [22. Indexed files](#22-indexed-files-phase-88)
- [23. Recursion and reentrancy](#23-recursion-and-reentrancy-phase-89)

**Fortran 90** (one phase per section, each ending with what its test programs found)

- [24. Two source forms and a bigger alphabet](#24-fortran-90-two-source-forms-and-a-bigger-alphabet-phase-99)
- [25. Scopes, declarations, and kinds](#25-fortran-90-scopes-declarations-and-kinds-phase-100)
- [26. Control constructs](#26-fortran-90-control-constructs-phase-101)
- [27. Arrays as values](#27-fortran-90-arrays-as-values-phase-102)
- [28. Procedures and interfaces](#28-fortran-90-procedures-and-interfaces-phase-103)
- [29. Descriptors and dynamic storage](#29-fortran-90-descriptors-and-dynamic-storage-phase-104)
- [30. Derived types](#30-fortran-90-derived-types-phase-105)
- [31. Modules and separate compilation](#31-fortran-90-modules-and-separate-compilation-phase-106)
- [32. Pointers and aliasing](#32-fortran-90-pointers-and-aliasing-phase-107)
- [33. The intrinsic procedures](#33-fortran-90-the-intrinsic-procedures-phase-108)
- [34. I/O](#34-fortran-90-io-phase-109)
- [35. The compiler's usability](#35-fortran-90-the-compilers-usability-phase-110)

**A whole Fortran 90 program**

- [36. A whole program: fcalc](#36-a-whole-program-fcalc-phase-111)

**Fortran 95**

- [37. Fortran 95](#37-fortran-95-phase-112)

**A second look**

- [38. Errata: findings of a second review](#38-errata-findings-of-a-second-review-phase-113)
- [39. Foreign number formats: CONVERT=](#39-foreign-number-formats-convert-phase-114)
- [40. Writing the object directly](#40-writing-the-object-directly-phase-138)
- [41. Fewer memory references](#41-fewer-memory-references-phase-206)

## 1. The shape of the compiler

A compiler is a series of passes. Each pass reads what the pass before it
produced and hands on something a step closer to machine code:

```
 AVERAGE.FOR
     |
 source ---------- lines into statements: columns, continuations,
     |             comments, INCLUDE
 lex ------------- each statement's kind, and its tokens
 parse ----------- tokens into a syntax tree
 sema ------------ names, types, blocks, labels, storage
 ir -------------- the tree lowered to basic blocks
 opt ------------- improvements to the blocks, under /OPTIMIZE
 codegen --------- VAX instructions, as MACRO-32 text
 opt ------------- improvements to the instructions, under /OPTIMIZE
     |
 MACRO-32 --MACRO, in memory--> AVERAGE.OBJ --LINK (FTNRTL)--> AVERAGE.EXE
```

Each pass is a Go package under `internal/fortran`, with a `doc.go` file
that describes it. The compiler is plain Go, and it knows nothing of the
emulated machine, RMS, or the console. The FORTRAN command
(`internal/dclcmd/fortran.go`) performs the following steps:

1. It reads the source from the host or from a Files-11 volume.
2. It supplies the compiler with a way to read INCLUDE files.
3. It assembles the MACRO code that the compiler returns with the govax
   MACRO assembler, and writes the object file (and, under `/MACRO`, the
   MACRO file; see section 40).

Because of that split, every pass can be tested on sources held in memory.

Why does the compiler generate MACRO-32 rather than object modules
(Decision 3)? The govax MACRO assembler already writes object modules,
including traceback and debugger records, that match the output of VAX
MACRO byte for byte. A compiler that writes MACRO gets all of that at no
cost. Its output can also be read, assembled on a real VAX, and debugged
at the instruction level with the FORTRAN source beside it.

### The program this tour follows

```
      PROGRAM AVERAGE
      REAL V(4), MEAN
      DO 10 I = 1, 4
   10 V(I) = I * 1.5
      PRINT *, 'Mean:', MEAN(V, 4)
      END
C
      REAL FUNCTION MEAN(A, N)
      REAL A(*)
      MEAN = 0
      DO 10 I = 1, N
   10 MEAN = MEAN + A(I)
      MEAN = MEAN / N
      END
```

The program fills an array with 1.5, 3.0, 4.5, and 6.0 and prints their
mean, `Mean:   3.750000`. Small as it is, it gives every pass some work to
do. It contains the following:

- an implicitly typed variable (I)
- an INTEGER multiplied by a REAL
- a DO loop with a constant count, and one with a count that is known only
  at run time
- an array of the caller's passed to a function that does not know its
  size
- a function reference inside a PRINT list
- a function value returned

Each section below shows what its pass does with the program. The dumps
are the output of each pass's own `Dump` function.

## 2. The driver: `internal/fortran`

`fortran.Compile(Options, File) Result` runs the passes in order. Its
arguments and result are as follows:

- `Options` holds the command's qualifiers, plus the version, time, and
  command line for the header of the MACRO file.
- `File` holds the source file's specification, its name, and its lines.
- `Result` holds the lines of the MACRO file (nil after an error) and the
  messages.

Every pass reports to one `diag.List`, and the driver uses that list to
decide what runs next:

- Errors from the source pass stop everything, because the statements
  themselves may be wrong.
- The lexer, the parser, and semantic analysis then run together, even
  after the parser reports errors. A statement with an error stays in the
  tree, with its label, so that one compilation reports every mistake it
  can find without a cascade of messages caused by the first one.
- Lowering and code generation run only on a program that has no errors at
  all.

The MACRO module is named for the first program unit in the file
(`AVERAGE`), or for the file when it contains no named unit. An unnamed
main program is named `file$MAIN` (section 4.12 of the language manual).

## 3. Messages: `internal/fortran/diag`

A compiler's messages are its user interface. For that reason, every pass
reports through one package, and every message is an entry in one table
(`messages.go`) that holds an identifier, a severity, and a format. A pass
never writes message text of its own. Instead, it names an identifier and
supplies the arguments. This keeps the wording consistent, and it lets a
test check every message (for a VMS-style identifier, and for text that
starts in lowercase).

A message names the file and the line, quotes the line, and points at the
column. It copies the tabs of the line into the pointer, so that the caret
lines up regardless of how a terminal displays tabs:

```
%FORT-E-BADLABEL, statement label field holds "X", which is not a label of 1 to 5 digits
  at line 2 of DUA1:[WORK]BAD.FOR;1
    X   Y = 2
  --^
```

The compiler continues after an error, so that it can report as many
errors as possible in one run. A fatal error, such as an INCLUDE file that
cannot be read, stops it. After an error or a fatal error, the compiler
produces no MACRO file, just as MACRO writes no object file after an
error.

## 4. The first pass: source forms (`internal/fortran/source`)

Most languages treat a source file as a stream of characters in which a
line break is one more blank. FORTRAN was designed for punched cards, with
one statement to a card, and its lines still have fields in fixed columns:

```
columns  1-5    statement label
column   6      continuation indicator (not blank or 0: this line
                continues the statement before it)
columns  7-72   the statement (to 132 with /EXTEND_SOURCE)
columns 73-80   sequence number, ignored
```

So the question "where does a statement start and end?" is answered by
columns, not words, and it is answered before any tokenizing. `source.Read`
answers it and hands on a `Program`, which contains the statements and
every line that was read, in order. The lines include comments and the
lines of included files, because the code generator copies the lines that
are marked `Listed` into the MACRO file.

One qualifier reaches this pass from inside the source.
`OPTIONS /EXTEND_SOURCE` moves the end of the statement field for the
program unit that follows it. Every other qualifier on an OPTIONS statement
can wait for semantic analysis, but this one decides what the statements
are. So `source/options.go` knows just enough FORTRAN to follow it:

- what an OPTIONS statement looks like
- that any other statement starts a program unit
- that an initial line holding only END ends a program unit

The kind of a line does not depend on where the statement field ends, so
`readFile` classifies all the lines of a file first. It works out each
statement's fields when it reaches the statement, under the source form in
effect at that point.

### Classifying a line

The `split` function in `lines.go` examines the first columns of a line
and decides which of the following it is:

- a comment (C, `*`, or `!` in column 1, or a blank line)
- a debugging line (D in column 1). It is a comment, or, with `/D_LINES`, a
  statement in which the D reads as a blank.
- a compiler directive (`CDEC$` in columns 1 to 5)
- a line of a statement, either initial or continuation, with its label
  field and its statement field

Tab-format lines are the one complication. Nobody typing at a terminal
counts to column 7, so VAX FORTRAN lets a tab end the label field. The text
before the tab is the label. A digit 1 to 9 immediately after the tab is
the continuation indicator, and anything else starts the statement. The tab
stands for the columns up to column 7, so the statement field still ends at
column 72. (That last point is our own reading of the manual. It is
consistent with DUNGEON, whose tab-format lines run past 72 characters only
in comments.)

### Assembling a statement

`read.go` takes the classified lines of a file and groups them: an initial
line, then its continuation lines, with any comment lines among them. The
text of the statement is the statement fields joined end to end. Blanks
are kept. FORTRAN ignores blanks outside character constants, but deciding
which blanks those are is the lexer's job, and the lexer needs the text as
written to do it.

Each statement keeps a map from its text back to the source (`pieces`,
one entry per line that contributed text). `Statement.Position(offset)`
converts an offset in the text to a file, line, and column. Every later
pass reports problems through it, so a message about the 40th character of
a statement that is continued over three lines points at the right line
and column.

### End-of-line comments, and constants that hide them

A `!` starts a comment that runs to the end of the line, except inside a
character constant (`'WHAT!'`) or a Hollerith constant (`5HHELLO!`).
Either kind of constant may continue onto the next line, so the scanner in
`comment.go` follows constants through the statement a line at a time,
keeping its state between lines. A character constant is easy: each
apostrophe switches between inside and outside. (A doubled apostrophe
switches out and back in, which has the same effect.)

A Hollerith constant is a count, an H, and that many characters. It dates
from FORTRAN's early days, before character constants existed. Telling a
count from other digits followed by an H requires context, because blanks
are not significant and keywords are not reserved. In `REAL*8 HVAL` the 8
is a length, and in `DO 10 H = 1, 2` the 10 is a label. A Hollerith
constant can appear only where a value can, so the scanner treats digits
as a count only after `( , / = .`, or after a `*` that follows a digit (the
repeat count of a DATA statement, as in `2*4HABCD`). The lexer faces the
same question and uses the same rule.

VAX FORTRAN uses the apostrophe in one more way: `READ (1'10) X` reads
record 10 of unit 1. An apostrophe that follows a name or a number inside
parentheses is that separator, because a character constant never follows
a name there.

### INCLUDE

`INCLUDE 'file'` changes where lines come from, so this pass handles it,
not the parser. `include.go` recognizes the statement by its whole shape:
the word INCLUDE (ignoring blanks and case), then one character constant,
and nothing else. No other statement starts with a name followed by an
apostrophe. The pass asks the `Opener` for the file and reads its lines in
place of the statement, one include depth deeper. The `Opener` is an
interface. The FORTRAN command implements it by finding files relative to
the including file, as the MACRO `.INCLUDE` directive does, and tests
implement it with maps. This package never touches a file system.

`INCLUDE '(module)'` and `INCLUDE 'lib(module)'` go to the `Opener`'s
other method, `OpenModule`, because the choice of libraries to search
belongs to the command. The command searches its `/LIBRARY` files, the
`FORT$LIBRARY` logical name, `FORSYSDEF.TLB`, and finally the modules built
into govax. The compiler receives a `File` either way, and cannot tell a
module from a file. A parenthesis distinguishes the two forms, because no
file specification contains one.

Each line records whether it is `Listed`. Every line of the files being
compiled is listed. A line of an included file is listed only if each
INCLUDE statement above it specifies `/LIST`, because the language manual
makes `/NOLIST` the default. A library of definitions can hold thousands
of lines, of which a program uses only a few, and the MACRO file should
stay readable. The statements themselves do not depend on this flag. Only
the source comments that the code generator writes (and, eventually, a
listing) use it. That is why a program's code is generated with no source
beside it when the INCLUDE statement does not specify `/LIST`.

Each line also records whether it comes from a `Library` module, or from a
file that a module includes. Its statement carries that information on to
semantic analysis. A program is free to ignore definitions: VMS has
hundreds of system services, and a program that includes the module that
names them all should not make LINK look for every one. So a name that an
`EXTERNAL` statement declares in a module reaches the `.EXTRN` directive in
the MACRO file only if the program unit uses it (`Symbol.Linked`). An
`EXTERNAL` statement in the program's own source always reaches the MACRO
file, because naming a BLOCK DATA unit without using it is the whole point
of that statement.

**The built-in modules** are in `internal/fortran/sysdef`. They are
ordinary FORTRAN source, generated once from the `vmsdef` tables when a
compilation first requests them. A module is defined by a list of name
prefixes, and each name belongs to the module with the longest matching
prefix. So `LIB$_NORMAL` belongs to `$LIBDEF` and `LIB$K_DCFOPR_AB` belongs
to `$LIBDCFDEF`, and no name is in two modules. Because the modules are
text rather than symbol tables handed to `sema`, nothing about them is
special apart from the search. The lexer, the parser, and semantic
analysis read the 1,463 lines of `$SSDEF` just as they read a program. A
file of 3,000 such statements compiles in a few hundredths of a second, so
nothing here needs to be more clever than that. `mkforsysdef` writes the
same text as a `.TLB` file, made at the fixed `LibraryTime`; `go generate
./internal/sysdeflib` runs it to write the committed copy that the
system volume carries as `SYS$LIBRARY:FORSYSDEF.TLB`, which keeps the
govax version its librarian names until the modules change.

The command `FORTRAN A+B` calls `ReadAll`, which reads each file at depth 0
in turn into one `Program`. Nothing ends a program unit at the end of a
file, so a unit may continue into the next file.

## 5. The second pass: lexing (`internal/fortran/lex`)

In most languages the lexer runs first and knows no grammar. It reads
characters and hands the parser a token whenever a word ends. That works
because blanks separate words and keywords are reserved. FORTRAN has
neither rule. Blanks are not significant outside character constants
(`GO TO`, `GOTO`, and `G O T O` are the same statement), and a keyword is
an ordinary name everywhere else: a program may have variables named DO,
IF, and END. The classic example is the manual's own (section 5.3.1 of
the manual):

```
      DO 10 I = 1,5        a DO loop ending at label 10
      DO 10 I = 1.5        the assignment DO10I = 1.5
```

The two statements differ in one character, and that character comes
after everything that a conventional lexer would already have had to
decide. So the FORTRAN lexer works the other way round, in three steps
(Decision 5):

1. **Squeeze** (`squeeze.go`): remove every blank outside character and
   Hollerith constants, and convert letters to uppercase. `DO 10 I = 1, 4`
   becomes `DO10I=1,4`. Each character remembers its offset in the
   statement, so a message can still point at its column.
2. **Classify** (`lex.go`): decide the kind of the statement from the
   whole of its text, looking only at parenthesis level 0. The rules are
   as follows:
   - A statement that starts with `IF(` is an IF statement, unless `=`
     follows the closing parenthesis of the condition. In that case it
     assigns to an element of an array named IF.
   - An `=` at level 0 makes the statement an assignment, unless the
     statement starts with DO and a comma at level 0 follows the `=`.
     That comma is the whole difference between the two statements above.
   - Anything else is a keyword statement. Its keyword is the longest
     keyword that the text starts with (`ENDIF` before `END`).

   The table in `kinds.go` names every VAX FORTRAN statement, so a
   statement that the compiler does not compile, such as DICTIONARY, is
   still recognized by name.
3. **Tokenize** (`tokenize.go`): with the kind known, split the text after
   the keyword into names, numbers, constants, and operators. The kind
   helps here too. In `DO10E1=1,5` the tokenizer knows that a label comes
   first, so it takes `10` alone rather than the REAL constant `10E1`.

One case requires more than the text of a statement.
`REAL FUNCTION MEAN(A,N)` and `REAL FUNCTIONMEAN(A,N)` squeeze to the same
text, and the second one declares an array. A FUNCTION statement can only
begin a program unit, so the lexer treats such text as a FUNCTION
statement only there. It knows where units begin because END ends them.

The statements of AVERAGE come out like this (`lex.Dump` shows the label,
the kind, and the tokens):

```
PROGRAM: AVERAGE
REAL: V ( 4 ) , MEAN
DO: 10 I = 1 , 4
10 assignment: V ( I ) = I * 1.5
PRINT: * , 'Mean:' , MEAN ( V , 4 )
END:
FUNCTION (REAL): FUNCTION MEAN ( A , N )
REAL: A ( * )
assignment: MEAN = 0
DO: 10 I = 1 , N
10 assignment: MEAN = MEAN + A ( I )
assignment: MEAN = MEAN / N
END:
```

The lexer reports only what it can see in the characters: a character
constant that is never closed, a Hollerith constant that is truncated, a
character that FORTRAN does not use, and a statement that it cannot
classify.

## 6. The third pass: the syntax tree and parsing (`ast`, `parse`)

Once the kind of each statement is decided, parsing FORTRAN is ordinary.
The parser (Decision 6) uses **recursive descent**. A table (`parsers`, in
`parse.go`) maps each kind to a function that reads the tokens in the order
that the statement's grammar specifies. Each function reads like the
grammar rule that it implements, and an error can state exactly what was
expected and where (`expected '=', but found ','`).

Every kind has a function, so the parser builds a node for every statement
of VAX FORTRAN. Semantic analysis, not the parser, reports a statement that
the compiler cannot compile, by name, at the point where it reaches it:
`%FORT-E-NOTIMPL, the DICTIONARY statement is not implemented`. Keeping
that judgment out of the parser meant that the grammar was finished once,
in Phase 76, when the same message named READ and much else. Each later
phase only had to give statements their meaning.

The I/O statements share one grammar, the **control list**. It is a list of
specifiers in parentheses, each of the form `keyword=value`, with the
following exceptions:

- The first specifier (the unit) and the second (the format) may omit
  their keywords.
- A record number for direct access may follow the unit as `u'r`.

One function reads the control list of every statement. A table specifies
which keywords each statement accepts and what follows each one (an
expression, a label, or nothing). The function moves the unit, format, and
record into the statement's own fields, however they were written:
`WRITE (6, 10)` and `WRITE (FMT=10, UNIT=6)` produce the same node.

**Expressions** are parsed by **precedence climbing** (`expr.go`). One
function, `binary(min)`, reads an operand and then every operator that
binds at least as tightly as `min`, reading each right operand with a
higher minimum. The nine FORTRAN precedence levels, from `.EQV.` to `**`,
are then a table rather than nine functions. Two rules need care:

- `**` groups from right to left.
- VAX FORTRAN lets a sign follow an operator, so `A**-B*C` means
  `A**(-(B*C))`.

Parentheses stay in the tree, because in FORTRAN they mean more than
grouping: `CALL S((X))` passes a copy of X.

**The tree** (`internal/fortran/ast`) records what each statement says, not
what it means. A name has no type yet, and `MEAN(V, 4)` is an `Apply`
node, which may be either an array element or a function reference. Only
the declarations can decide, and reading them is the job of the next pass.

A file is a list of program units, and the statements of each unit are a
**flat list**. The parser does not match an IF with its END IF, or a DO
with its terminal statement. Keeping block structure out of the parser
keeps it to one function per statement, and puts every rule about blocks
and labels in one place, the next pass. The one exception is the structure
declaration (STRUCTURE ... END STRUCTURE, with UNION and MAP inside). Its
type statements declare the fields of a record, not variables, so the
parser puts them inside the declaration's node, where the next pass cannot
mistake them for declarations of the unit's names.

**Errors** are recovered at the statement level. A parsing function that
finds a mistake reports it and panics with a private value. The statement
loop recovers from the panic and leaves a `BadStmt` node that keeps the
statement's label. A FORTRAN statement never extends past its own tokens,
so one bad statement cannot confuse the parser about the next one.

This is the tree for AVERAGE, as `ast.Dump` writes it (expressions are
shown as prefix lists, with the operator first):

```
== main program AVERAGE
1           PROGRAM AVERAGE
2           REAL V(4), MEAN
3           DO 10 I = 1, 4
4     10    V(I) = (* I 1.5)
5           PRINT * 'Mean:' MEAN(V, 4)
6           END
== FUNCTION MEAN
8           REAL FUNCTION MEAN(A, N)
9           REAL A(*)
10          MEAN = 0
11          DO 10 I = 1, N
12    10    MEAN = (+ MEAN A(I))
13          MEAN = (/ MEAN N)
14          END
```

## 7. The fourth pass: semantic analysis (`internal/fortran/sema`)

Semantic analysis works out what the program means, and checks every rule
that the grammar cannot express (Decision 7). It processes each program
unit in two walks over its statements.

**The first walk reads the declarations** and builds the unit's symbol
table. Every name receives a `Symbol` that holds the following:

- its type, either declared or implied by its first letter (I to N are
  INTEGER and the rest are REAL; see section 2.2.2.2 of the manual)
- its dimensions, if it is an array
- its position, if it is a dummy argument

What a name *is* comes from how it is used, because FORTRAN declares little
of that. `REAL MEAN` supplies only a type. MEAN becomes an external
function because the unit uses `MEAN(...)` without dimensioning it.

**The second walk reads the executable statements**, and assigns every
expression a type by the rule in section 2.3.1.2 of the manual. An
operation on operands of two types is performed in the higher-ranked type
(LOGICAL, then INTEGER, then REAL), and the other operand is converted
first. Each conversion becomes an explicit node, so no later pass has to
work out where one belongs. An assignment converts its value to the type
of its target in the same way, so `MEAN = 0` stores the REAL constant 0.0.

Operations on constants are performed here (constant folding), through
package `vaxfloat`. That package rounds exactly as the VAX floating-point
instructions do, so a folded value is the same value that the program
would have computed.

The same walk builds the **blocks**. A stack of the constructs that are
open at each statement turns the parser's flat list into structured
statements (an `If` holding its arms, a `Do` holding its body). A DO
statement pushes a loop, and the statement with its label pops it, along
with any other loops that end there. Each statement records the constructs
that are open at it. Once every label is known, those records are used to
check the **label rules**: no jump into an IF block, none from one arm to
another, and so on (section 5.7.3.1 of the manual).

Finally, each variable and array receives its place in the unit's static
storage, the `$LOCAL` program section. A dummy argument has no place there,
because its storage belongs to the caller. This is AVERAGE after this pass
(`sema.Dump`):

```
== main program AVERAGE
  AVERAGE              program unit
  V         REAL       array(1:4)       $LOCAL+0
  MEAN      REAL       function
  I         INTEGER    variable         $LOCAL+16
  $LOCAL is 20 bytes
3           DO 10 I = 1, 4, 1
4     10      V[I] = (*:R (REAL I) 1.5)
5           PRINT * 'Mean:' MEAN(V[], 4)
6           END
== FUNCTION MEAN
  MEAN      REAL       result           $LOCAL+0
  A         REAL       array(1:*)       argument 1
  N         INTEGER    variable         argument 2
  I         INTEGER    variable         $LOCAL+4
  $LOCAL is 8 bytes
10          MEAN = 0.0
11          DO 10 I = 1, N, 1
12    10      MEAN = (+:R MEAN A[I])
13          MEAN = (/:R MEAN (REAL N))
14          END
```

The DO statements now have their step, and the bodies of the loops are
indented under them. `I * 1.5` is a REAL multiplication of a converted I.
`V(I)` is an element (`V[I]`), while `MEAN(V, 4)` is a call that passes the
whole array (`V[]`).

When the whole file has been read, the units are **checked against one
another**, for the type of a function where it is referenced and for the
number of arguments. VAX FORTRAN compiled each unit alone and could not do
this. If you omit `MEAN` from the REAL statement in AVERAGE, its first
letter makes it INTEGER in the main program:

```
%FORT-E-FUNCTYPE, the function MEAN is REAL (line 8), but is used here as INTEGER
  at line 5 of DUA2:[WORK]AVERAGE.FOR;1
        PRINT *, 'Mean:', MEAN(V, 4)
  ------------------------^
```

A mistake is reported once. An expression with an error has the `Invalid`
type, and nothing built on it reports another error.

The compiler's warnings show two different kinds of work:

- **Messages found in passing.** Most messages are found while a pass does
  something else, and `/WARNINGS=NOGENERAL` only has to stop displaying
  them. That is one filter, not a test in every pass. `CompileAll` drops
  them from the list after the passes run (`diag.Warnings.Held`,
  `List.Drop`), so the message count, `$STATUS`, and a listing all reflect
  only what is displayed.
- **Messages that require a search.** `DECLARATIONS` and `UNUSED` look for
  something, so they run at the end of each unit (`sema/warnings.go`).
  - `DECLARATIONS` asks the same question as IMPLICIT NONE (`needsType`),
    with a different result: a warning, where IMPLICIT NONE makes it an
    error.
  - `UNUSED` needed nothing new, because the cross-reference
    (`sema/crossref.go`) already records every mention. A name is unused if
    all of its mentions are definitions.

Most of the work in `UNUSED` is its exceptions, each of which is something
that a real program does on purpose:

- An `INCLUDE`d file is shared by units that each use part of it.
- A `COMMON` name holds a place in a layout.
- `EXTERNAL BLOCK` is how a BLOCK DATA unit is linked.
- `REAL X` may be present only to type a dummy argument of a statement
  function.

Running every program in `testdata/fortran` under `/WARNINGS=ALL`, and
reading the output, found the last of those exceptions. It also found that
`DO 10 WHILE` had never recorded its label.

`/STANDARD` is the other way to find something. It is a walk of its own
(`sema/standard.go`) over the syntax tree, with tables of what FORTRAN-77
contains. It runs after each unit and leaves the other passes unchanged. It
works from the tree rather than from the analyzed statements, because
extensions are mostly a matter of how something is written: an analyzed
`INTEGER*2 I` and an `I` of the same type would look alike. Two kinds of
information that the tree cannot supply come from elsewhere:

- Only analysis can tell `SIND(X)` from an array element, so the one place
  that records an intrinsic reference (`noteIntrinsic`) also informs the
  walk.
- The tabs, lowercase letters, and `!` comments of a line are gone by the
  time a statement exists, so the first pass records them as
  `source.Mark` values, which nothing reads unless asked.

The findings are sorted into source order before they are reported,
because the walk and those records each find theirs in a different order.

`/DEBUG` and `/OBJECT` show what writing MACRO saves. The compiler knows
nothing of debugger records. `/DEBUG` is a line or two at the start of the
MACRO file (`fortran.Debug`). The object file is produced by the govax
MACRO assembler, run on the compiler's lines in memory (`assembleFortran`,
section 40), as it would be if you had typed the MACRO command on the file.
What is left for this compiler to do is to choose names and comments that a
person can read; section 18 describes how far that goes.

## 8. Declarations and storage

AVERAGE declares very little. In a real FORTRAN program, declarations make
up half the text, and they make an awkward demand on a compiler: **a
declaration can come after a statement that depends on it.** The dimensions
of a name can come before its type or after it, and a DATA statement may
assign an array its values before the statement that specifies its length.
So semantic analysis lays nothing out as it reads. The first walk only
collects declarations. When every declaration has been read, `analyzeUnit`
(`analyze.go`) runs the following stages, among others, in the only order
that works:

```
layoutCommon    each common block's names get their places
equivalences    EQUIVALENCE's groups, and those in blocks placed
checkArrays     an adjustable array's bounds, now every name is known
dataStatements  each DATA list's values worked out, as bytes
layout          everything left gets its place in $LOCAL
placeInitials   each value gets its place, now its name has one
```

Here is a program that uses most of these features
(`testdata/fortran/store.for`):

```
      PROGRAM STORE
      PARAMETER (N = 3)
      COMMON /SHARED/ COUNT, TOTAL(N)
      INTEGER COUNT, TABLE(N)/1, 2*7/, BITS
      REAL X
      EQUIVALENCE (X, BITS)
      DATA X /1.0/
      COUNT = TABLE(2)
      PRINT *, COUNT, BITS, TOTAL
      END

      BLOCK DATA START
      COMMON /SHARED/ COUNT, TOTAL(3)
      INTEGER COUNT
      DATA TOTAL /3*2.5/
      END
```

This is what semantic analysis produces from it (`sema.Dump`):

```
== main program STORE
  STORE                   program unit
  N         INTEGER       constant         = 3
  COUNT     INTEGER       variable         SHARED+0
  TOTAL     REAL          array(1:3)       SHARED+4
  TABLE     INTEGER       array(1:3)       $LOCAL+0
  BITS      INTEGER       variable         $LOCAL+12
  X         REAL          variable         $LOCAL+12
  $LOCAL is 16 bytes
  /SHARED/ is 16 bytes
  initial $LOCAL+0 TABLE(1) INTEGER = 01 00 00 00
  initial $LOCAL+4 TABLE(2) INTEGER = 07 00 00 00
  initial $LOCAL+8 TABLE(3) INTEGER = 07 00 00 00
  initial $LOCAL+12 X REAL = 80 40 00 00
10          COUNT = TABLE[2]
11          PRINT * COUNT BITS TOTAL[]
12          END
== BLOCK DATA START
  START                   program unit
  COUNT     INTEGER       variable         SHARED+0
  TOTAL     REAL          array(1:3)       SHARED+4
  $LOCAL is 0 bytes
  /SHARED/ is 16 bytes
  initial SHARED+4 TOTAL(1) REAL = 20 41 00 00
  initial SHARED+8 TOTAL(2) REAL = 20 41 00 00
  initial SHARED+12 TOTAL(3) REAL = 20 41 00 00
18          END
```

### Types, IMPLICIT, and statement order

A `Type` is a kind and a size, so each line of Table 2-1 in the manual is a
type of its own, and BYTE is only another way to write LOGICAL\*1
(`types.go`). Every type has had its size and alignment from the start.
That let declarations and storage be finished in Phase 76, before most
types could appear in an expression. A name of such a type had its storage
and initial values, and caused a message only where a statement first used
it. As a result, Phase 78 had only expressions to add.

The IMPLICIT statements are read before anything else in the unit, because
they assign types to the names in the unit's own header (`implicit.go`).

The ordering rules of Figure 1-1 in the manual become numbers
(`order.go`). Each statement has a group that it moves the unit into, and a
last group in which it may appear. The unit's group only increases. A
statement is out of order when the unit is already past the statement's
last group, and the message names the statement that moved the unit there.

### Constant expressions

`PARAMETER (N = 3)` makes N a name for a value, not a variable. N has no
storage, and `TOTAL(N)` is an array of three elements. Constant expressions
are computed from the syntax tree by an evaluator of their own
(`constant.go`), not by analyzing them and folding the result. Analyzing an
expression enters its names in the symbol table as variables, and a bound
or a DATA subscript must not create any variables. The evaluator has the
following properties:

- It works in every type through `vaxfloat`, so a value computed at compile
  time is the same value that the VAX instructions would have computed.
- It keeps the exact value of a REAL literal until it knows which type is
  wanted, so `1D0 + 0.1` adds the D_floating value 0.1, not the F_floating
  value 0.1 extended to double precision.

### COMMON: sharing through the linker

Nothing in FORTRAN requires one unit's view of a common block to agree with
another's. STORE calls its two parts COUNT and TOTAL, and another unit may
call them something else, or stop at the first. All that a unit knows is
its own list, so the place of a name is simply the sum of the sizes before
it, with **nothing aligned** (`common.go`). Aligning would move one unit's
names away from another's. The VAX does not mind, because it can read
unaligned data.

The linker does the sharing. Each block is a program section with the
block's name (blank common is named `$BLANK`) and with the attributes that
Table 10-1 of the manual specifies:

- `GBL`, so that the sections of that name in every module are one section.
- `OVR`, so that each module's part starts at the section's base rather
  than following the previous part.

LINK makes the section as long as its longest part. So a compiler need only
write the following in each module:

```
; Common block /SHARED/, 16 bytes, the most any unit in this file declares
	.PSECT	SHARED,PIC,OVR,REL,GBL,SHR,NOEXE,RD,WRT,LONG
SHARED.$BASE:
	.BLKB	4
	.LONG	^X00004120[3]		; TOTAL(1) to TOTAL(3) = 2.5
```

There is one catch to know about if you write a compiler like this one.
`OVR` is an instruction to the *linker*, and it concerns modules. Inside
one module, MACRO continues from where a section was left, whether or not
the section is overlaid. If two units in one file each wrote their part of
a block, the second part would follow the first. For that reason, each
block is written **once per file**, at the top, with its longest length and
with the initial values of every unit merged. The names of each unit are
only direct assignments from the block's base, which is why they cost
nothing and why the debugger can name them:

```
STORE.COUNT = SHARED.$BASE		; COUNT, in /SHARED/
STORE.TOTAL = SHARED.$BASE+4		; TOTAL, REAL (3), in /SHARED/
```

### EQUIVALENCE: groups of names

An EQUIVALENCE list states that its items start at the same place. So what
the lists really describe are groups of names with fixed places relative to
each other (`equivalence.go`). Consider this example:

```
      DIMENSION A(4), B(6)
      EQUIVALENCE (A(2), B(1)), (B(3), C)
```

The first list puts B 4 bytes after A, because A(2) is 4 bytes into A and
B(1) is the start of B. In the group's own coordinates, A is at 0 and B is
at 4. The second list puts C 8 bytes into B, so C joins the group at 12.

Reading a list means merging two groups. Each name starts alone, at 0, and
merging moves every member of one group by the distance that makes the
places of the two items equal. This is the classic union-find algorithm
with an offset on every member. It is implemented the simple way, by moving
each member, because a group rarely has more than a few names. If both items
are already in the same group, nothing can move: either their places agree,
or the program has put a name in two places (`EQUIVCONFLICT`).

Then the group is placed:

- If a member is in a common block, the member's place there determines
  where the group's 0 is. That place may not fall before the start of the
  block (`EQUIVBEFORE`). The group may run past the end of the block, which
  lengthens the block.
- Any other group is placed in `$LOCAL` as one unit when `layout` reaches
  its first name, on the boundary required by its strictest member.

In the `.MAR` file, a group is one piece of storage under the label of its
lowest name, and the other names are assignments from that label, as with
BITS and X:

```
STORE.BITS:
	.LONG	^X00004080		; X = 1.0
STORE.X = STORE.BITS			; X
```

### DATA: initial values as bytes

An initial value generates no code, so every rule in section 4.3 of the
manual comes down to *which bytes an item receives* (`data.go`). Stated
that way, the rules are simple:

```
INTEGER*2 K / '12345'X /      a hexadecimal constant is cut on the left: 45 23
CHARACTER*6 STARS / '****' /  a character constant is padded with blanks
REAL X / 'AB' /               so is one given to a number: A, B, two blanks
CHARACTER BELL / 7 /          an integer is one character's code
REAL Y / 1 /                  a number becomes the type first: 80 40 00 00
```

(The last line is not a mistake. The bytes of an F_floating value begin
with the word that holds its sign and exponent.) In a type statement,
`TABLE(N)/1, 2*7/` is just a DATA list of one name.

A list of names and a list of values are walked together. An array name or
an implied-DO list produces items, and a repeat count holds a value's place.
As a result, a list with too many items is reported at the first item that
has no value, regardless of how many items its implied-DO lists would have
produced. The variable of an implied-DO list exists only in the evaluator,
and never enters the symbol table.

Each value is an `Initial`, which holds its bytes and, later, its place.
The code generator writes the values in order of place, as follows:

- Gaps become `.BLKB` directives.
- Floating values are written in hexadecimal, with the source spelling
  beside them, so nothing is left to the MACRO assembler's own conversion
  of a decimal number.
- Consecutive items with the same value become a repetition,
  `.LONG 0[1000]`, which keeps the file for a large table short.

### BLOCK DATA and EXTERNAL

A block data subprogram is a unit with storage and no code. Its routine in
the IR has no blocks, and the code generator writes no `.ENTRY` directive.
It still needs a symbol, because of libraries. If START is in an object
library, nothing makes LINK extract it, because nothing calls it. The
language's answer is to name it in an EXTERNAL statement (section 4.1 of
the manual). So the compiler writes a reference for every EXTERNAL name,
whether or not it is called, and the BLOCK DATA unit defines its name as a
global absolute symbol:

```
	.EXTRN	START			; named in an EXTERNAL statement
START == 0				; this block data subprogram's name, for EXTERNAL statements
```

As a result, a block data module that is omitted from the link causes the
LINK undefined-symbol message, rather than a program that silently runs
with zeros.

## 9. The fifth pass: the IR and lowering (`internal/fortran/ir`)

After semantic analysis, the program still reads like FORTRAN: a DO holds
its body, a PRINT holds its items, and an element holds its subscripts.
Lowering turns it into the **intermediate representation**, or IR
(Decision 8), in which every step is written down: where each value is,
which statements run in order, and where control goes next. The implicit
rules of FORTRAN become explicit here, so the code generator has only to
choose instructions.

The code of a routine is a list of **basic blocks**. A basic block is a run
of statements that always execute together, ended by a terminator (`jump`,
`branch`, `return`, or none after STOP). There are only two kinds of
statement, `assign` and `call`, and they operate on **expression trees**.

Why trees, and not the three-address code that many compilers use (one
operation per statement, with every intermediate value named)? The VAX
accepts any operand from memory in any addressing mode, so `I = J*K + L` is
two instructions with one register between them. A tree shows the code
generator which operands are leaves that it can name in place. The
exception is a function reference. Lowering moves every call out of its
expression and puts its value into a temporary, so no value is ever held in
a register across a `CALLS` instruction.

Lowering also adds the compiler's own storage:

- **cells** in `$LOCAL`, such as the count of a DO loop (`$C1`) and
  temporaries (`$T1`)
- read-only **data** in `$PDATA`: constants passed by reference (`$K1`),
  texts, descriptors (`$D1`), and I/O control blocks (`$IO1`)

This is AVERAGE after lowering (`ir.Dump`):

```
routine AVERAGE main
  cell  V       F  $LOCAL+0    array V, 16 bytes
  cell  I       L  $LOCAL+16   variable I
  cell  $C1     L  $LOCAL+20   DO 10's count
  cell  $T1     L  $LOCAL+24   temporary
  $LOCAL is 28 bytes
  datum $IO1    control
  datum $K1     text 'Mean:'
  datum $D1     descriptor T S 5 $K1
  datum $K2     L 4
  datum $D2     descriptor L S 4 $T1
B1:
  ; line 3
  assign $C1 = 4
  assign I = 1
  jump B2
B2: L10  ; DO 10's body
  ; line 4
  assign V-4[I] = mul.F(cvt.LF(I), 1.5)
  assign I = add.L(I, 1)
  assign $C1 = sub.L($C1, 1)
  branch gt.L($C1, 0) B2 B3
B3:
  ; line 5
  call FTN$WRITE_SL(ref $IO1, val -1)
  call FTN$IO_ITEM(ref $D1)
  call MEAN(ref V, ref $K2) -> $T1
  call FTN$IO_ITEM(ref $D2)
  call FTN$IO_END()
  ; line 6
  return 1
routine MEAN function F
  param A       F  argument 1
  param N       L  argument 2
  cell  MEAN    F  $LOCAL+0    result MEAN
  cell  I       L  $LOCAL+4    variable I
  cell  $C1     L  $LOCAL+8    DO 10's count
  $LOCAL is 12 bytes
B1:
  ; line 10
  assign MEAN = 0.0
  ; line 11
  assign $C1 = @N
  assign I = 1
  branch le.L($C1, 0) B3 B2
B2: L10  ; DO 10's body
  ; line 12
  assign MEAN = add.F(MEAN, @A-4[I])
  assign I = add.L(I, 1)
  assign $C1 = sub.L($C1, 1)
  branch gt.L($C1, 0) B2 B3
B3:
  ; line 13
  assign MEAN = div.F(MEAN, cvt.LF(@N))
  ; line 14
  return MEAN
```

Note the following points:

- **A DO loop** consists of its iteration count, `(limit - start +
  step)/step`, computed before the variable is set (section 5.3.1.1 of the
  manual); a test that skips the body when the count is zero or less; and,
  at the end, a step and a decrement of the count. Lowering folds constants
  as it builds, so the count of the main program's loop is the constant 4,
  and its test is omitted. The count of the loop in MEAN is just `@N`.
- **An array element** is an address: the address of the array, less the
  size of the elements below the lower bound, indexed by the subscript.
  `V-4[I]` is the address of V less 4, plus 4 times I, which is `V(I)`
  because the first element of V is `V(1)`. The VAX indexed addressing mode
  performs that multiplication.
- **A dummy argument** is reached through the argument list. `@N` is the
  variable that N's argument longword points at.
- **The PRINT statement** becomes calls to FTNRTL, with a descriptor for
  each item. The function's value goes into the temporary `$T1`, and the
  item's descriptor `$D2` points at it.
- **The main program returns 1** (SS$_NORMAL), and a function returns its
  value.
- Each statement keeps the FORTRAN statement that it came from
  (`; line n`), so the code generator can write each source line just
  before its code.

`ir.Check` verifies the structure of a routine: every block is terminated,
every jump stays within the routine, and the operand types agree. The tests
run it on everything that they lower.

## 10. The last pass: code generation (`internal/fortran/codegen`)

The code generator has two jobs: choosing instructions, and writing text
that another program reads.

### Choosing instructions

The VAX makes trees easy to compile. Nearly every instruction accepts any
operand directly from memory, and the arithmetic instructions have a
three-operand form. So the leaves of a tree (a variable, a constant, an
element) are operands in place, the last operation writes directly to the
target of the assignment, and only values inside a tree need registers
(`expr.go`). When the target is also an operand, the two-operand form is
enough (`ADDF2`), and `INCL` and `DECL` add and subtract 1.

- **Registers.** Interior values go in registers from R0 upward, in the
  order of Sethi and Ullman: of the two operands of an operation, compute
  first the one that needs more registers, so that as few as possible are
  held at once. Parts of an expression that needs more than a set budget
  are computed first into spill cells (`$X1`), so registers never run out.
  The calling standard lets a routine use R0 and R1 freely, but the routine
  must preserve R2 to R11. A routine that uses any of those registers names
  them in its entry mask, and `CALLS` saves them. (Section 11 describes
  values that occupy two or four registers.)
- **Places.** A variable is addressed by its symbol (`MEAN.I`), a dummy
  argument by `@n(AP)`, and an element by indexed mode. `@n(AP)` has no
  room for the offset of a dummy array, so the offset goes into the index
  instead: `SUBL3 #1,MEAN.I,R0` and then `@MEAN.A(AP)[R0]`.
- **Constants.** An integer is an immediate operand, `#n`. A REAL constant
  is stored as its bits in `$PDATA` (`$KF1`; a longword for F_floating,
  more for the other formats, as section 11 describes). MACRO reads `#n` in
  a floating-point instruction as a value to convert itself, and the bits
  that are wanted are the compiler's own, folded by `vaxfloat`
  (Decision 16). The exception is a value that a floating *short literal*
  can hold: one of the 64 values from 0.5 to 120 whose fraction is 3 bits
  (2.0, 0.5, 1.25). In an operand that the instruction reads as floating,
  such a value is written `S^#2.0`, a single byte. The literal is exact in
  every format, so it cannot be converted differently (Phase 113; see
  `constant` and `floatingOperand` in codegen).
- **Branches** (`cond.go`). The VAX conditional branches reach only 127
  bytes, and nothing here knows how long the code in between is. So a
  branch is always written as a byte branch on the opposite condition
  around a `BRW`, whose word displacement reaches 32K. A block that is
  reached by falling through needs no branch at all. The optimizer shortens
  what this pass writes (section 16); the point here is code that is always
  correct.

This is the code for MEAN, as it appears in `AVERAGE.MAR`:

```
;   10        MEAN = 0
	CLRF	MEAN.MEAN
;   11        DO 10 I = 1, N
	MOVL	@MEAN.N(AP),MEAN.$C1	; DO 10's count
	MOVL	#1,MEAN.I
	TSTL	MEAN.$C1
	BGTR	MEAN.$2
	BRW	MEAN.$1
MEAN.$2:
;   12     10 MEAN = MEAN + A(I)
MEAN.L10:				; DO 10's body
	SUBL3	#1,MEAN.I,R0
	ADDF2	@MEAN.A(AP)[R0],MEAN.MEAN
	INCL	MEAN.I
	DECL	MEAN.$C1		; one pass fewer
	BLEQ	MEAN.$3
	BRW	MEAN.L10
MEAN.$3:
MEAN.$1:
;   13        MEAN = MEAN / N
	CVTLF	@MEAN.N(AP),R0
	DIVF2	R0,MEAN.MEAN
;   14        END
	MOVF	MEAN.MEAN,R0		; the function's value
	RET
```

`DECL` sets the condition codes, so the loop's test needs no `TSTL` (the
one peephole optimization that this pass performs). In the main program,
`MEAN(V, 4)` is a call by the calling standard. The addresses of the
arguments are pushed from last to first, `CALLS #2,G^MEAN` makes the call,
and the value is taken from R0:

```
	PUSHAL	AVERAGE.$K2
	PUSHAL	AVERAGE.V
	CALLS	#2,G^MEAN
	MOVF	R0,AVERAGE.$T1
```

### Writing the file

`Writer` (in `internal/macgen`, which the PL/I compiler has shared since
its first working version) handles the following:

- It lays out each MACRO line in the columns that MACRO programmers use:
  the opcode at column 8, operands at 16, and the comment at 40.
- It keeps every line within the 132-character MACRO limit. A comment that
  does not fit moves to a line of its own, and a long one is split.
- It writes the FORTRAN source as comments. The prefix of a source line
  (`;`, the line number in five columns, and two blanks) is exactly 8
  characters, one tab stop, so tab-format source keeps its layout. An
  included line, when it is listed at all, has a prefix that starts with
  its include depth (`;1  12  `).

`Generate` writes the module. If the module has descriptors, it starts
with a call of the STARLET macro `$DSCDEF`, for their `DSC$K_` codes. Then,
for each routine, it writes a storage map, the routine's `$LOCAL` storage,
its `$PDATA` data, and its `$CODE`. The code of each routine is generated
before its storage is written, because generating the code creates cells
and constants of its own.

Names follow Decision 10. The entry of a routine is its FORTRAN name, a
global symbol, and everything that the routine owns is named for it, in
the form `routine.name`:

- `MEAN.I`, a variable
- `MEAN.L10`, the FORTRAN label 10
- `MEAN.$C1`, the count of a loop
- `MEAN.$2`, a label of the compiler's own

MACRO allows a period in a symbol and FORTRAN names cannot contain one, so
these names never collide, and the debugger can name every variable. A name
longer than the 31 characters that MACRO allows becomes a numbered name,
`.$Nn`, which is listed in the storage map.

[Section 5](FORTRAN-MANUAL.md#5-the-macro-file) of the FORTRAN manual shows
a whole MACRO file.

## 11. Every type and its instructions

The first compiled subset had two types, INTEGER and REAL, and Phase 78
added the rest to the code generator. That required less new code than one
might expect, because the VAX names its instructions by an operation and a
type: `ADDL3` adds longwords, `ADDW3` adds words, `ADDF3` adds F_floating
values, `ADDD3` D_floating, and `ADDH3` H_floating. A compiler that knows
the type of a value knows the last letters of its instruction. The work
went into two areas:

- the places where the VAX does not follow that pattern
- the three kinds of value that are not a single machine value at all:
  COMPLEX, CHARACTER, and the results of functions that are too wide for R0

This section follows a third program through them:

```
      SUBROUTINE AREA(R, C, S, A)
      REAL*8 R, A
      COMPLEX C
      CHARACTER*(*) S
      A = 4*DATAN(1D0)*R**2
      C = C*(0.0, 1.0) + R
      IF (S .LT. 'M') S = 'SMALL'
      END
```

### Types in the IR

Each IR type is a VAX data type, named by the letter of its instructions:

| FORTRAN | IR type | Bytes | Registers |
| --- | --- | ---: | ---: |
| BYTE, LOGICAL\*1 | `B` | 1 | 1 |
| INTEGER\*2, LOGICAL\*2 | `W` | 2 | 1 |
| INTEGER\*4, LOGICAL\*4 | `L` | 4 | 1 |
| REAL\*4 | `F` | 4 | 1 |
| REAL\*8 | `D`, or `G` under `/G_FLOATING` | 8 | 2 |
| REAL\*16 | `H` | 16 | 4 |
| COMPLEX\*8 | `Q`, two `F` parts | 8 | 2 |
| COMPLEX\*16 | `O`, two `D` or `G` parts | 16 | 4 |
| CHARACTER\*n | a `B` place and a length | n | none |

LOGICAL and INTEGER of the same length are one IR type. The ways in which
they differ (a LOGICAL is tested by bit 0, and its descriptor specifies LU,
not L) are settled in sema and lowering, so the code generator never needs
to ask. Whether a REAL\*8 is D or G is decided per unit (by `/G_FLOATING`,
or by an OPTIONS statement before the unit), and sema makes the decision.
A unit never has both formats. That is fortunate, because the VAX has no
instruction that converts one to the other.

### An instruction from its letter

`operate` (`codegen/expr.go`) writes every arithmetic operation as an
opcode stem followed by the letter of the type. The stems are `ADD`, `SUB`,
`MUL`, `DIV`, `MNEG`, `BIS` (`.OR.`), `XOR`, `MCOM` (`.NOT.`), and `BIC` for
`.AND.`. The VAX has `BIC` only in the form "clear the bits that the mask
has set", so `X .AND. Y` is `BICL3` of the complement of Y.

A conversion is `CVT` followed by the letters of both types:

- `CVTWL`, `CVTFD`
- `CVTDF`, which rounds
- `CVTFL`, which truncates, as an assignment of a REAL to an INTEGER must

NINT is `CVTRFL`, which rounds, and ZEXT is `MOVZWL`. Only the integer
types have `INC` and `DEC`.

Each place where the pattern breaks was found either by a program that
went wrong or by reading the architecture manual:

- **Indexed mode scales by the type of the instruction.** `A[R0]` is the
  address of A plus R0 times the size of the data that the *instruction*
  operates on. A `MOVAL` of a D_floating element would scale by 4, so the
  address of an element is taken with the element's own letter (`MOVAD`,
  `PUSHAD`, or `MOVAQ` for a COMPLEX\*8 element; see `addressOp`). An
  operand that an instruction reads as a type other than its own (a count
  for `ASHL`, or a word for the position of `EXTZV`) is first moved to a
  register if it is indexed (`unindexed`).
- **`BLBC` and `BLBS` read a longword.** Testing bit 0 of a LOGICAL\*1 in
  memory that way reads 3 bytes past it, which may not exist. So a byte or
  word in memory is tested with `BITB #1` or `BITW #1`, followed by a
  `BEQL` or `BNEQ` (`cond.go`).
- **Floating constants are data.** MACRO reads `#1.5` in a floating-point
  instruction as a number to convert itself. The compiler wants its own
  bits, folded by `vaxfloat` exactly as the CPU would round them
  (Decision 16). So a D, G, or H constant is a datum in `$PDATA`, and a
  stored F constant is a `MOVL #^X...` of its bits. A value that a short
  literal can hold, however, is written `S^#v` wherever the instruction
  reads it as floating (4D0 below is `S^#4.0`).
- **Character comparisons are unsigned.** `CMPC3` and `CMPC5` set the
  condition codes as an unsigned comparison of the bytes, so their branches
  are `BLSSU`, `BGTRU`, and the related unsigned branches. Every other
  comparison here is signed.

### Registers in runs

A D_floating value in registers occupies two of them, for example R0 and
R1, and an instruction names only the first: `MULD3 R0,R2,R4` multiplies
R0:R1 by R2:R3 into R4:R5. An H value occupies four. So the allocator works
as follows:

- Each value occupies a run of registers as wide as its type
  (`ir.Type.Width`).
- `alloc` finds the lowest free run.
- The Sethi-Ullman count (`need`) counts registers rather than values.
- The pool is R0 to R11. An expression may hold at most four registers
  (`budget`) before its largest parts are computed into spill cells of
  their own type (`fit`, `spill`).

The pool is much larger than the budget, so that a run of four can always
be found, however scattered the held registers are.

Some instructions use registers that the allocator never handed out.
`MOVC5` changes R0 to R5, `CMPC5` and `MATCHC` change R0 to R3, and an
`OTS$..._R3` routine returns its value in R0 to R3. None of these is ever
in the middle of an expression (the next sections explain how), so nothing
that the allocator holds can be lost. The caller's R2 to R5 would still be
lost unless the routine's entry mask saves them, so they are marked as
used. The entry mask in `.ENTRY AREA,^M<R2,R3,R4,R5>` is there for the
`MOVC5` in AREA.

### Mixed types

Sema converts by rank (section 2.3.1.2 of the language manual: integer
below real below complex, and the longer type above the shorter within each
class). By the time an expression reaches the IR, the operands of every
operation have the operation's type, and every conversion is an explicit
`cvt`. Two rules come from the text of the manual, not from its table:

- An integer constant from -32768 to 32767 beside an INTEGER\*2 is a word
  (section 2.2.1.1 of the manual). So `I2*1000` is a `MULW3`, and it wraps
  where a longword operation would not.
- A REAL\*4 literal in a REAL\*8 expression "retains additional
  precision". Sema's constants keep the exact value of a literal, so
  `D + 0.1` adds 0.1D0, not the F_floating value 0.1 widened.

### COMPLEX: two real expressions

A complex operation is not one instruction: a product is four
multiplications and two additions. Rather than teach the code generator
complex arithmetic, lowering splits each complex expression into a tree for
its real part and a tree for its imaginary part (`ir/lowercomplex.go`,
Decision 1), over F, D, or G operations. This is line 6 of AREA after
lowering:

```
  ; line 6
  assign $T2 = cvt.DF(add.D(cvt.FD(sub.F(mul.F(@C, 0.0), mul.F(@C+4, 1.0))), @R))
  assign @C+4 = cvt.DF(cvt.FD(add.F(mul.F(@C, 1.0), mul.F(@C+4, 0.0))))
  assign @C = $T2
```

`C*(0.0, 1.0)` is `(ac - bd, ad + bc)` written out, with `@C` as the real
part and `@C+4` as the imaginary part. Adding R, a REAL\*8, makes the sum a
COMPLEX\*16 (a REAL\*8 beside a COMPLEX\*8 is not rounded), so each part is
widened, summed, and rounded back to the F_floating format of the target.
The real part goes to a temporary first, because the tree for the
imaginary part still reads `@C`. Storing the real part directly into C
would change what the second tree computes. A complex value that is moved
or passed whole is one `MOVQ` or `MOVO`.

Two operations are not written out:

- A COMPLEX\*16 product calls `OTS$MULCD_R3` (or `OTS$MULCG_R3`).
- A quotient calls `OTS$DIVC` or its D and G forms.

Those routines work one instruction at a time, rounding each product
before it is summed, and they match the VMS 7.1 routines bit for bit
(Phase 135's probe). The divisor of a quotient is first scaled by a power
of two (`vaxfloat.ComplexMulSteps`, `ComplexDivScaled`). The compiler's
constant folding computes the same way, so a folded expression has the
value that the program would compute.

COMPLEX\*8 has no product routine, so its product is computed in line, in
the rounded steps of the F format, with the same arithmetic. A quotient by
a REAL or INTEGER (an imaginary part that is a constant 0.0 after
conversion) does not call a routine either. Each part is divided,
`(a / c, b / c)`, because the routine's formula would round twice more.
Such a routine receives its arguments by value, which the IR's `Arg.Value`
supports for any type (`MOVQ x,-(SP)`, two longwords of the argument list).
It returns a value in registers from R0 upward, as many as the value is
wide.

### CHARACTER: statements, not expressions

A character value is never held in registers at all. It is a place and a
length (`ir.Text`), and the instructions that operate on it (`MOVC3`,
`MOVC5`, `CMPC3`, `CMPC5`, and `MATCHC`) require both and use R0 to R5 for
their own work. So character operations are statements in the IR, not
expressions (Decision 2):

- `CharMove` is an assignment.
- `CharCmp` is a comparison that may only be the condition of a branch or
  the whole value of an assignment.

Every operand that they need is computed before the instruction runs. No
register is held across them, so none can be lost.

The text of a CHARACTER dummy argument is two steps from the argument list,
because a character argument is passed by descriptor. The longword at
`n(AP)` points at the descriptor. The first word of the descriptor is the
length, and its second longword is the address of the text. This is line 7
of AREA:

```
;    7        IF (S .LT. 'M') S = 'SMALL'
	MOVZWL	@AREA.S(AP),R0                  ; S's length
	MOVL	AREA.S(AP),R1                   ; its descriptor's address
	CMPC5	R0,@4(R1),#^A/ /,#1,AREA.$K2    ; S against 'M', blank-padded
	BLSSU	AREA.$2
	BRW	AREA.$1
AREA.$2:
	MOVZWL	@AREA.S(AP),R0
	MOVL	AREA.S(AP),R1
	MOVC5	#5,AREA.$K3,#^A/ /,R0,@4(R1)    ; 'SMALL', blank-filled
AREA.$1:
```

`@4(R1)` is deferred mode: the operand at the address held 4 bytes past R1,
which is the text. `CMPC5` and `MOVC5` implement the language's rules at no
cost:

- A comparison of strings of different lengths acts as though the shorter
  string were padded with blanks.
- An assignment is truncated or padded with blanks to the length of the
  target.

The instructions also move correctly when the source and target overlap,
so `S(2:) = S` needs no special handling.

A concatenation (`ir/lowerchars.go`, Decision 8) is always built part by
part in a temporary before it is used, because a dummy argument or an
EQUIVALENCE can hide an overlap with the target. The temporary is one of
the following:

- a cell as long as the value can be
- a dynamic string from the LIBRTL routine `LIB$SGET1_DD`, when one part is
  a passed-length dummy whose length is not known until the program runs.
  `LIB$SFREE1_DD` frees it at the end of the statement.

### Powers and the intrinsic functions

`X**N`, for an INTEGER or REAL X and a constant N from 1 to 8, is
multiplied out in line. Any other power calls an `OTS$POW` routine
(`ir/lowerpower.go`). The in-line products are computed in the same order
as the routine's (`vaxfloat.PowerBySquaring`: repeated squaring, with the
result multiplied by the squares that the bits of the exponent select). So
`X**7` has the same value whichever way it is computed, and the same value
when it is folded. The `R**2` in AREA is the single instruction
`MULD3 @AREA.R(AP),@AREA.R(AP),R2`.

The intrinsic functions are a table (`sema/intrinsics.go`), with one row
for each line of Table D-3 in the manual. Each row holds the generic name,
the specific name, the argument count, the types of the arguments and the
result, and how the function compiles. A reference selects its row by the
type of its arguments (for a generic name) or by its name (for a specific
name), and becomes one of three things:

- **An operator or a conversion,** when an instruction or two can do the
  work. IAND is `.AND.`, REAL is a `cvt`, NINT is a `round`, IBITS is an
  `EXTZV`, and INDEX is a `MATCHC`. The functions that choose between
  values (ABS, MAX, MIN, DIM, SIGN) need branches, so they are lowered the
  way calls are: before the statement, through blocks of their own, with
  their value in a temporary.
- **A call to MTHRTL,** for SQRT, EXP, SIN, and related functions. The
  routine is the specific name with the letter of the unit's format
  (`MTH$DATAN` for DATAN, `MTH$GATAN` under `/G_FLOATING`, `MTH$HATAN` for
  QATAN), and the arguments are passed by reference. The DATAN in AREA is
  the first three instructions below. A REAL\*16 or COMPLEX\*16 result is
  too wide for R0 to R3 as the calling standard uses them, so it is
  returned through a hidden first argument, the address of a temporary.
- **A call to FTNRTL,** for ISHFTC, which no instruction performs.

An intrinsic function name passed as an argument is the address of its
routine, `PUSHAB G^MTH$SIN`. FTNRTL has a routine for each name that MTHRTL
lacks (LEN, INDEX, the lexical comparisons, the bit functions, and
others), so that every name except SIZEOF can be passed.

### AREA, compiled

```
	.ENTRY	AREA,^M<R2,R3,R4,R5>
;    5        A = 4*DATAN(1D0)*R**2
	PUSHAD	AREA.$K1                ; 1D0, by reference
	CALLS	#1,G^MTH$DATAN
	MOVD	R0,AREA.$T1             ; the result, in R0:R1
	MULD3	S^#4.0,AREA.$T1,R0       ; 4D0 times it, into R0:R1
	MULD3	@AREA.R(AP),@AREA.R(AP),R2  ; R**2, into R2:R3
	MULD3	R0,R2,@AREA.A(AP)
;    6        C = C*(0.0, 1.0) + R
	MULF3	@AREA.C(AP),AREA.$KF1,R0     ; the real part's tree
	MOVL	#1,R1
	MULF3	@AREA.C(AP)[R1],S^#1.0,R1
	SUBF2	R1,R0
	CVTFD	R0,R0
	ADDD2	@AREA.R(AP),R0
	CVTDF	R0,AREA.$T2
	MULF3	@AREA.C(AP),S^#1.0,R0        ; the imaginary part's
	MOVL	#1,R1
	MULF3	@AREA.C(AP)[R1],AREA.$KF1,R1
	ADDF2	R1,R0
	CVTFD	R0,R0
	MOVL	#1,R2
	CVTDF	R0,@AREA.C(AP)[R2]
	MOVF	AREA.$T2,@AREA.C(AP)
```

(The comments here, and in the code for line 7 above, were added for this
tour; the file itself has the source lines.) The imaginary part of the
dummy C is `@AREA.C(AP)[R1]`, with R1 holding 1. `@n(AP)` has no room for
an offset, so the 4 bytes go in an index scaled by the size of F.
Multiplying by 0.0 and 1.0, and widening a value only to round it back,
are left as they are, both by lowering and by the optimizer, because
nothing measured has required otherwise. The point here is code that is
correct in every type.

## 12. Control flow and subprograms

Phase 79 added the rest of chapters 5 and 6 of the language manual: every
way of transferring control within a unit, and every way of transferring
it to another unit. Most of it needs only a small amount of machinery,
because two earlier decisions do most of the work:

- FORTRAN storage is static and the language has no recursion, so anything
  that a routine must remember between its statements can be kept in a
  cell of `$LOCAL`.
- The VAX has an instruction, or an addressing mode, for nearly everything
  that a jump or a call needs.

This section follows one routine through them:

```
      SUBROUTINE SCALE(F, A, N, K, *)
      EXTERNAL F
      INTEGER N, K, I
      REAL A(N), F, DBL, X
      DBL(X) = 2.0*X
      GO TO (10, 20), K
      RETURN 1
10    DO I = 1, N
        A(I) = F(A(I))
      END DO
      RETURN
20    DO WHILE (N .GT. 0)
        A(N) = DBL(A(N))
        N = N - 1
      END DO
      RETURN
      ENTRY RESET(A, N)
      A(N) = 0.0
      END
```

The routine has a dummy procedure, an alternate return, an adjustable
array, a statement function, a computed GO TO, both of the newer loop
forms, and a second entry point. The code below is the compiler's own
output, with lines omitted where the text says so.

### Jumps: block terminators

The basic blocks of section 9 end in a terminator. The jumps of chapter 5
of the manual add three more kinds of terminator beside `Jump`, `Branch`,
and `Return`:

| FORTRAN | The IR's terminator | The VAX |
|---|---|---|
| `GO TO (10, 20), K` | `Switch` | `CASEL` and a table of words |
| `IF (X) 10, 20, 30` | `Sign` | `TSTF` and branches on N and Z |
| `GO TO V` | `IndirectJump` | `JMP @V` |

CASEL is the rule of the computed GO TO expressed as an instruction. It
subtracts its second operand from its first, and compares the result,
unsigned, with its third operand. If the result is in range, CASEL adds
the word at that position in the table that follows it to the PC.
Otherwise, execution continues past the table. So the language's rule that
any other value continues with the next statement costs nothing:

```
;    6        GO TO (10, 20), K
	CASEL	@SCALE.$A4,#1,#1
SCALE.$1:
	.WORD	SCALE.L10-SCALE.$1
	.WORD	SCALE.L20-SCALE.$1
;    7        RETURN 1
```

A word reaches 32K bytes in either direction, as far as the `BRW` that
every long branch uses. An `IndirectJump` keeps the list of blocks that it
may reach (its label list, or every label that the unit ASSIGNs), although
the instruction does not use them. The optimizer's flow analysis
(section 16) needs to see the targets of a jump, and sema checks them as it
checks the targets of any jump. ASSIGN is `MOVAB L10,V`, which stores an
address; that is why V must be a longword. `LabelAddr` is the IR expression
for the address.

**A loop has two shapes.** The count of a DO loop is computed once, before
the variable is set, and the end of the loop decrements the count. A DO
WHILE loop tests at the top on every iteration, so it has a block for the
test:

```
;   12  20    DO WHILE (N .GT. 0)
SCALE.L20:
SCALE.$6:				; DO (line 12)'s test
	TSTL	@SCALE.$A3
	BGTR	SCALE.$8
	BRW	SCALE.$7
SCALE.$8:
```

The count and the step are also cells (`$C1`, `$S1`), not registers, and
that is the whole implementation of the "extended range". A jump out of a
loop and back into it finds them where they were. No message is possible
for an illegal jump into a loop, because only running the program can
detect it.

### Routines as VMS procedures

A FORTRAN routine is an ordinary procedure under the calling standard: an
entry mask that saves the registers from R2 upward that it uses, arguments
reached through AP, RET at the end, and a value in R0. Nothing else marks
it as a FORTRAN routine. So a routine can be a condition handler, an AST
routine, or a routine called by `LIB$CALLG`. `testdata/fortran/callback.for`
creates one of each:

- a handler, whose value in R0 tells VMS to continue
- an AST routine, which reads its parameter with `%LOC`, because the system
  passes the parameter by value

A value of up to 8 bytes is returned in R0, or in R0 and R1, and that
includes COMPLEX\*8. (The standard states that two 32-bit values cannot be
returned this way, but the MTHRTL F-format complex functions do it, and a
FORTRAN function and an MTHRTL function must be interchangeable as
arguments.) CHARACTER, REAL\*16, and COMPLEX\*16 values are returned
through a hidden first argument, which moves the other arguments along by
one. The hidden argument is the address of the caller's temporary, or, for
CHARACTER, a descriptor of it.

Inside such a function, the function's name is an `ir.Param`, argument 1,
so the name needs no new code: it is reached as a dummy argument is. This
is also how a `CHARACTER*(*)` function learns its length, because the
descriptor belongs to the caller. The caller never passes the target of
the assignment as the hidden argument. In `H = F(H)`, the function would
otherwise overwrite its own argument as it assigned to its name.

**Alternate returns** raise a question that the manuals leave to the
compiler: what do `*10` and `*20` put in the argument list? This compiler
puts nothing there. `CALL CHECK(A, B, *10, *20, C)` is `CALLS #3`. The
routine does not need the labels, only their position, so it leaves that
number in R0 and the caller chooses:

```
;    7        RETURN 1
	MOVL	#1,R0			; the alternate return's number
	RET
```

In the caller, after the CALLS, there is a `Switch` on `CallValue`, the IR
name for the R0 that a call has just set: `CASEL R0,#1,#1` over the labels.
It falls through for 0 or any value out of range, which is exactly what
section 5.9 of the manual requires. A plain RETURN, in a subroutine that
has a `*` in any of its argument lists, is `CLRL R0`.

**Dummy procedures** cost one addressing mode. On the VAX, the procedure
value of the calling standard is the address of the entry mask, and CALLS
accepts the address of the mask as an operand. So a procedure that is
argument 1 is called with `CALLS #1,@4(AP)`, because the argument longword
is the address. A name in an EXTERNAL statement is passed with
`PUSHAB G^F`. A CHARACTER function is passed by a descriptor (Table 6-1 of
the manual) that holds that address and the length that the passing unit
declares, so that a dummy declared `CHARACTER*(*)` can find the length.

**%VAL, %REF, and %DESCR** change only what goes in a longword of the
argument list. Sema sets `Arg.Mode`, Table 6-1 of the manual is implemented
as a function (`notAllowed`), and a "No" in that table is an error. `%LOC`
is a different kind of thing altogether: it is an INTEGER\*4 expression.

### ENTRY: one body, several entry points

An entry point can list its arguments in any order, so a dummy argument
cannot be reached at a fixed `n(AP)`. A is argument 2 of SCALE and argument
1 of RESET. Each dummy therefore goes through a cell, and each `.ENTRY`
copies the addresses it was given into the cells before it continues to
its statements:

```
	.ENTRY	SCALE,^M<R2>
	MOVL	4(AP),SCALE.$A1		; F is argument 1
	MOVL	8(AP),SCALE.$A2		; A is argument 2
	MOVL	12(AP),SCALE.$A3	; N is argument 3
	MOVL	16(AP),SCALE.$A4	; K is argument 4
```

```
	.ENTRY	RESET,^M<R2>
	MOVL	4(AP),SCALE.$A2		; A is argument 1
	MOVL	8(AP),SCALE.$A3		; N is argument 2
	BRW	SCALE.$10
```

From there on, `@SCALE.$A3` is N, whichever entry point was used, and the
body needs only `argumentPlace` to change. This is why static storage
matters: a recursive language could not keep these addresses in one static
place. (A recursive unit keeps them in its frame; see section 23.) A unit
with no ENTRY statement keeps using `@n(AP)`, so nothing is paid for a
feature that is not used. All the entry points share one entry mask,
because they share one body; the mask is computed after the whole routine
is generated.

In a function, the entry names share one result place, laid out as an
EQUIVALENCE would lay them out. If their machine types differ, the code
records which entry point was used (in a cell, `$E`, set at each entry),
and a return is a `Switch` on that cell.

### Adjustable arrays: a descriptor filled in on entry

The size of `REAL A(N)` is known only on entry to the routine, and the
manual states that a later change to N changes nothing. So the bounds are
computed once, into a class A descriptor in `$LOCAL`, `$B1`. The
descriptor holds everything that the address of an element needs, and a
whole array that is passed or printed needs a descriptor anyway:

```
	MOVAL	@SCALE.$A2,SCALE.$B1+4		; the address
	MOVL	@SCALE.$A3,SCALE.$B1+28		; the upper bound, N
	MOVL	SCALE.$B1+28,SCALE.$B1+20	; so the extent
	MOVL	#-1,R0
	MOVAL	@SCALE.$A2[R0],SCALE.$B1+16	; A0, where A(0) would be
	MULL3	#4,SCALE.$B1+20,SCALE.$B1+12	; the size in bytes
```

(The comments were added for this tour.) Line 14 of the routine really does
change N, and the descriptor is not affected. An element is at A0 plus the
subscripts multiplied by the extents, where A0 is a `Mem.Ptr`, an address
computed at run time:

```
	MOVL	SCALE.$B1+16,R0
	MOVL	@SCALE.$A3,R1
	MOVF	(R0)[R1],SCALE.$T1
```

Each entry point computes the arrays that its own argument list defines.
The array and every dummy in its bounds must be in that list (section
6.1.1.1 of the manual). RESET computes its array in a block after the
routine's statements, and that block then continues to the statements
after the ENTRY statement. Putting it there keeps code that falls through
into an ENTRY statement from running it, because falling through is not
the same as entering.

### Statement functions: expansion at each reference

`DBL(X) = 2.0*X` generates no routine. Each reference is expanded where it
appears, so the compiler only has to determine what X means while the
expression of the definition is lowered. The name of the dummy argument
belongs to the definition: X may be an array elsewhere in the unit, and
supplies this X only with its type. So sema makes X a symbol of its own,
in none of the unit's lists. The definition is a scope of its own
(`sema/scope.go`) whose only names are its dummy arguments, and whose host
is the unit's scope, so every other name in the expression belongs to the
unit (`sema/stmtfunc.go`).

Lowering (`ir/lowerstmtfunc.go`) then assigns each such symbol a place in
`lowerer.bound`, where `symbolMem` looks first, and lowers the same
expression once per reference. Every path that a variable can take
(arithmetic, CHARACTER, COMPLEX, or an argument) works unchanged, and no
tree is copied. The place is that of the actual argument itself if the
actual argument is a constant or a variable of the dummy's type and length.
Anything else, such as `A(N)` here, is first computed into a temporary of
the dummy's type, as an assignment to the dummy would be:

```
;   13          A(N) = DBL(A(N))
	MOVL	SCALE.$B1+16,R0
	MOVL	@SCALE.$A3,R1
	MOVF	(R0)[R1],SCALE.$T1
	MOVL	SCALE.$B1+16,R0
	MOVL	@SCALE.$A3,R1
	MULF3	S^#2.0,SCALE.$T1,(R0)[R1]
```

Because a reference is lowered like any other expression, its temporaries
live until the end of the statement, and the tree that it returns can read
them. Actual arguments are lowered before their dummies are bound, so
`DBL(DBL(X))` binds this X one reference at a time. A definition can use
only the statement functions defined before it, so nothing can be bound
twice at once.

Three cases need care, because the actual argument may be the very
variable that is being assigned or passed:

- `Z = SWAP(Z)`, for a COMPLEX Z, is computed into a temporary. Otherwise,
  its parts would be written while they are still being read.
- A CHARACTER value of a different length goes to a temporary of the
  function's length.
- An argument that is the value of a statement function is passed as a
  copy, because `F(X) = X` would otherwise pass the routine X itself.

## 13. Records, typeless constants, and the frame

Phase 82 added the DEC data extensions. None of them requires much new
machinery in the code generator, because each one comes down to a place in
memory: an offset, a length, and sometimes a register. This section follows
one routine, and then the same routine with a different layout:

```
      SUBROUTINE LOG(N, R)
      STRUCTURE /ENTRY/
        LOGICAL*1 FLAG /.TRUE./
        INTEGER*4 COUNT
        UNION
          MAP
            REAL*4 VALUE
          END MAP
          MAP
            CHARACTER*3 TAG
          END MAP
        END UNION
      END STRUCTURE
      RECORD /ENTRY/ TABLE(10), R
      TABLE(N).COUNT = TABLE(3).COUNT + 1
      TABLE(N) = R
      END
```

### Layouts as tables of offsets

`sema/structure.go` reads a declaration into a `Structure`, which holds its
`Field`s with their offsets, its size, and its initial values. Structures
have a name space of their own, so a structure, a field, and a variable may
all be named X. The V5.0 rule is that structures are *packed*: each field
starts where the previous one ended. The VAX allows this, because it can
reach a longword at any address, only more slowly. A map has no name, so
its fields belong to the structure, and every map starts at the offset of
its union. The storage map shows the result:

```
;   TABLE  /ENTRY/ (10)  $LOCAL+0    LOG.TABLE
;   Structure /ENTRY/, 9 bytes
;     +0     FLAG   LOGICAL*1
;     +1     COUNT  INTEGER
;     +5     VALUE  REAL, map 1 of the union at +5
;     +5     TAG    CHARACTER*3, map 2 of the union at +5
```

A record is an ordinary variable whose `Type` has the kind `Record` and the
length of the structure. So `$LOCAL`, COMMON, and argument lists needed
almost nothing new. The initial values of a record are repeated at the
place of each element:

```
LOG.TABLE:
	.BYTE	-1			; TABLE(1).FLAG = .TRUE.
	.BLKB	8
	.BYTE	-1			; TABLE(2).FLAG = .TRUE.
```

### Field references: arithmetic on offsets

`TABLE(3).COUNT` has constant subscripts, so `fieldMem`
(`ir/lowerfield.go`) folds it to one number: 2 × 9 + 1 is 19.
`TABLE(N).COUNT` has a variable part, and here the packing has a cost.
Indexed mode multiplies its register by the size of the operand, which is
4 for a longword, but the elements are 9 bytes apart, and 9 is not a
multiple of 4. So the code computes the address with `MOVAB`, whose operand
size is 1, and stores through it. The displacement is what remains of the
first element of the record and the offset of the field, -9 + 1:

```
;   15        TABLE(N).COUNT = TABLE(3).COUNT + 1
	MULL3	@LOG.N(AP),#9,R0
	MOVAB	LOG.TABLE-8[R0],R0
	ADDL3	LOG.TABLE+19,#1,(R0)
```

### Aggregates: byte moves

An aggregate cannot be a value. `value` rejects one, so every expression
context rejects it without a case of its own, and the three places that
accept one (an assignment, an argument, and an I/O list) request it
explicitly. An assignment is a `CharMove` of the length, the same IR
statement that a CHARACTER assignment uses, and it is written as MOVC3.
Beyond 65,535 bytes, the MOVC3 limit, it is written in pieces:

```
;   16        TABLE(N) = R
	MULL3	@LOG.N(AP),#9,R0
	MOVC3	#9,@LOG.R(AP),LOG.TABLE-9[R0]
```

An argument is the address of the record, as for any variable. Across the
units of one file, `recordArguments` compares `Structure.form`: the place,
type, and extents of each field, in order of place. As a result, the order
of the maps does not matter, as the manual states, and neither do the
names. A field of a dummy record goes through `ArgPointer`, because the
ordinary dummy place expresses its offset as a count of elements, and the
offset of a packed field need not be one.

### `/ALIGN`: the same routine with a different layout

V5.0 offers no choice of layout. A later VAX FORTRAN did, and
`sema/align.go` takes the rules from the HP manual: an `Alignment` setting,
which the command sets at the start of each unit and which `CDEC$ OPTIONS`
groups change. Wrapping the structure above in a group changes only the
table of offsets:

```
;   Structure /ENTRY/, 12 bytes
;     +0     FLAG   LOGICAL*1
;     +4     COUNT  INTEGER
;     +8     VALUE  REAL, map 1 of the union at +8
;     +8     TAG    CHARACTER*3, map 2 of the union at +8
```

The code improves with no change to the code generator, which only ever
saw offsets. The element length, 12, is now a multiple of 4, so the rule
from Phase 82's subtask 3 can use plain indexed mode, with a smaller
multiplier:

```
;   17        TABLE(N).COUNT = TABLE(3).COUNT + 1
	MULL3	@LOG.N(AP),#3,R0
	ADDL3	LOG.TABLE+28,#1,LOG.TABLE-8[R0]
```

Three things make alignment harder than it looks:

- **The place of a union** depends on its largest field, which is not known
  until its maps are read. So `unionStatement` reads them as if the union
  were at 0, and then moves everything in it to the union's place. The
  boundary of a field, measured from the start of the union, survives the
  move, because the place is a multiple of every boundary inside.
- **The alignment of an offset is the alignment of an address only if the
  section is aligned at least as strictly.** So the `.PSECT` of a common
  block receives the largest alignment that any unit's layout needs
  (`LayoutAlign`, `raiseCommonAlignments`), and so does `$LOCAL` for the
  natural record.
- **`$LOCAL` is one section across the routines of a module.** MACRO
  continues it from where it was left, and a second `.PSECT` with other
  attributes would conflict. So every routine in the module writes the same
  alignment (`localAlignment`), and a routine that needs the boundary starts
  with `.ALIGN`:

```
	.PSECT	$LOCAL,PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT,4
	.ALIGN	4			; the boundary of this routine's aligned records
```

### Typeless constants

A constant such as `'FF'X` or `5HHELLO` has no type until it is used
(`sema/typeless.go`). Beside a typed operand it takes that operand's type,
and in an assignment it takes the type of the target, by way of the bytes
that memory would hold. So far, that is ordinary folding. The surprise is
a REAL target. The bits of `X = '8000'X` are a *reserved operand*, on which
any floating-point instruction faults. So a `Const` keeps its `Raw` bytes,
the IR's `RawConst` is never folded, and the code generator moves the
bytes as an integer of the same width: `MOVL`, `MOVQ`, or `MOVO`. Nothing
but a move ever sees them, so nothing can fault.

RADIX-50 constants appear only in DATA statements, so they are just words
in `$LOCAL`. MACRO-32 has no `.RAD50` directive (that was MACRO-11's), so
they are written as `.WORD` directives.

### AUTOMATIC: storage on the stack

An AUTOMATIC name receives its `Symbol.Offset` in a frame area, just as a
name in `$LOCAL` receives one, and each entry point starts with
`SUBL2 #n,SP`. CALLS and CALLG leave SP at FP, on a longword boundary, so
the area is immediately below FP regardless of which registers the entry
mask saved. The symbol is then a displacement, `LOCALS.T = -12`, and the
operand is `LOCALS.T(FP)`, just as a dummy's operand is `SUB.A(AP)`.

Two things cannot be assembled ahead of time:

- A descriptor of a frame variable cannot be read-only data, so it is a
  cell that is filled in at run time.
- A variable format expression is called *by FTNRTL*, so FP there is not
  the routine's FP. FTNRTL records the FP of the routine that performs the
  I/O when the statement begins, and passes it to the expression. The
  expression's code reaches the variable as a displacement from that value
  in R11, which the routine reserves from its other uses
  (`LOCALS.T(R11)`).

Note what this does not do. The compiler's own temporaries are still in
`$LOCAL`, so a routine with AUTOMATIC variables is still not reentrant. A
RECURSIVE routine is (section 23).

### Directives

`CDEC$` lines reach sema as `DirectiveStmt` nodes, and are read where they
appear:

- IDENT becomes the `.IDENT` of the file, because a file is one module.
- PSECT changes the `Attrs` of a `CommonBlock`, which `commonAttributes`
  writes. `checkPsects` compares the attributes across the units of the
  file. Between files, LINK detects a conflict, and the VMS LINK uses the
  attributes from the first module (`testdata/link82`).

## 14. FTNRTL: the run-time library (`internal/ftnrtl`)

Compiled code performs arithmetic and branches itself. For I/O, STOP, and
similar operations, it calls FTNRTL. FTNRTL is written in MACRO-32
(Decision 13), not emulated in Go as LIBRTL is, for three reasons:

- It is part of the FORTRAN system being built.
- Its routines run as VAX code, and can be traced and debugged like those of
  any program.
- It shows how a run-time library is built on VMS.

### A shareable image and its transfer vector

FTNRTL is a shareable image: programs link against it rather than copying
it, and its pages are shared. A program refers to an FTNRTL routine by the
name of the image and the offset of the routine in the image. So those
offsets must never change, or every program linked earlier would call the
wrong code. The image therefore starts with a transfer vector
(`mar/ftn_vector.mar`), with an 8-byte entry for each routine:

```
	.TRANSFER FTN$STOP		; makes FTN$STOP universal, valued here
	.MASK	FTN$STOP		; the routine's entry mask (2 bytes)
	JMP	L^FTN$STOP+2		; jump past the routine's own mask
```

CALLS and CALLG read a register save mask at the address that they are
given. So each entry starts with the routine's mask, and then jumps past
the real routine's mask to its first instruction. New entries go at the
end. The `GSMATCH=LEQUAL,1,n` option in the options file (n is raised with
each new entry) lets a program linked against an older FTNRTL run with a
newer one.

The code of the image is position-independent, because the image activator
maps it wherever there is room. It reaches its own data PC-relative, and it
never stores an address. (For example, FTN$STOP builds the descriptor of
"FORTRAN STOP" on the stack rather than keeping one in the image.)

### Building FTNRTL with the govax tools

`internal/ftnrtl/build` assembles each module with `internal/asm` and links
the modules with `internal/link`, the code behind the MACRO and LINK
commands, as `LINK/SHAREABLE=FTNRTL/NOSYSLIB FTNRTL/OPTIONS` would. The
times are fixed, and the tools' names carry a govax version (`GOVAX MACRO
V1.3-1778` in each object, `GOVAX V1.3-1778` as the image's linker), so
the same sources and version always produce the same image, byte for
byte. `go generate ./internal/ftnrtl` writes `ftnrtl.exe`, which is
committed and embedded in govax, only when it changes: it first builds
the image with the version the committed image names, keeps the committed
image if the two match, and otherwise builds it with the version in
`cmd/govax/tools/buildver.txt` (`internal/buildver`). A test checks the
committed image against a fresh build with the version it names. `/NOSYSLIB` keeps all VMS libraries out:
the references that FTNRTL makes to LIBRTL and the system services are
resolved through the govax tables.

### Locating FTNRTL

The shareable image locator (`rms.ImageLocator`) searches for an image in
the following order:

1. as the VMS image activator does (a logical name, then `SYS$SHARE`)
2. on the host
3. among the images built into govax (`Builtin`), which include the
   embedded bytes of FTNRTL

The two loaders that RUN uses take an image from there just as they take
one from a file (the page source of the mapping loader is the bytes in
memory). The system symbol sources of LINK include the global symbol table
of FTNRTL, read from the image that the locator finds. LINK reads it only
when a link looks for an `FTN$` name, so a FORTRAN program links with no
options file, and a link that does not use FTNRTL is unchanged. If you
change FTNRTL, build your own copy with MACRO and LINK, and use
`DEFINE FTNRTL` to point to it: the locator finds it first.

### List-directed output

`PRINT *` and `WRITE (*,*)` are list-directed: each value is written in a
format that its type chooses (Table 7-1 of the language manual), not in the
format of a FORMAT statement. As section 9 showed, a compiled statement is
one call for each part:

- `FTN$WRITE_SL`, with the statement's control block and its unit (-1 for
  PRINT)
- `FTN$IO_ITEM`, with the descriptor of each item
- `FTN$IO_END`

Why one call per item, rather than one call with an argument list of every
item? An item list can contain implied-DO loops, whose number of items is
known only at run time. The compiled code runs the loop and makes a call
for each item. The parts of the mechanism are as follows:

- **The control block** is a few longwords in the program's `$PDATA`: a
  word holding the size, a word of flags (which of ERR=, END=, and IOSTAT=
  the statement has, and whether its format is a run-time format), and an
  unused longword. A new field would go after these and increase the size.
  FTNRTL reads only what the size says is present, so old programs would
  continue to work. The values that change from one execution of the
  statement to the next, the unit and the format, are the other arguments
  of the begin call.
- **The descriptors** are those of the VAX calling standard: the length of
  the item, its data type (`DSC$K_DTYPE_L`, `_LU`, `_F`, `_D`, `_FC`, `_T`,
  and others, one for each FORTRAN type), its class (S for a scalar, A for
  a whole array), and its address. The data type chooses the format, so
  FTNRTL needs nothing else to write a value.
- **The statement** (`ftn_statement.mar`) is a context on a stack: a block
  from `LIB$GET_VM` that the begin call pushes and `FTN$IO_END` pops. It
  holds the unit, the flags, the first error, and the record being built.
  A function called for one item may perform I/O of its own, which receives
  a context of its own. `FTN$IO_END` returns the status of the statement in
  R0. A statement with ERR=, END=, or IOSTAT= stores the status and branches
  on it; if the statement has none of them, `FTN$IO_END` signals the FOR
  condition.
- **The unit** (`ftn_units.mar`) is SYS$OUTPUT for PRINT, TYPE, and units
  -1, -2, and 6, and SYS$INPUT for units -3, -4, and 5. Each is opened at
  the first statement with the RMS `$CREATE` and `$CONNECT` services, with
  its FAB and RAB in a writable psect that belongs to FTNRTL. `RAT=FTN`
  requests FORTRAN carriage control from RMS: the first byte of each record
  is its carriage control, a blank for a new line. That is why every
  list-directed record starts with a blank. The blank is not printed, but
  becomes the start of the line. The field of a number begins with a blank
  anyway, and at the start of a record that blank serves the purpose; a
  text item receives a blank of its own. It looks odd in the source, but it
  is what the VMS library does, as the probe in `testdata/for80` showed.
- **The formats** (`ftn_listout.mar`) fill the record in the context, which
  is at most 81 bytes: the carriage control and 80 bytes of text.
  - LOGICAL is L2, from bit 0.
  - INTEGER is I5, I7, or I12, through the LIBRTL routine `OTS$CVT_L_TI`.
  - Text is copied.
  - REAL is `1PG15.7E2`, from the decimal digits that `OTS$$CVT_F_T_R8`
    returns (REAL\*8 is `1PG24.16E2`, from the digits of `OTS$$CVT_D_T_R8`,
    and so on). FTNRTL chooses the fixed or the exponent form by the
    magnitude of the rounded value.
  - COMPLEX is the fields of its parts without their blanks, in
    parentheses.

  A value that does not fit in the remainder of the record causes the
  record to be written (`$PUT`) and the next one started. The end call
  writes the last record.

FTNRTL calls LIBRTL for the conversions as any VAX program would, through
the LIBRTL transfer vector. A run-time library built on another one is the
normal arrangement on VMS.

### List-directed input

A list-directed READ has no format to specify what comes next, so the input
specifies it, and `ftn_listin.mar` is a small tokenizer. Two requirements
shape it:

- **Record boundaries do not matter, but only one record is read ahead.**
  The end of a record acts as a blank, so a value may be on any later
  record. However, a statement must not read a record that it does not need,
  or the input for the next statement is lost. So the separator after a
  value is not consumed when the value is read. The next item looks for it
  (`CTX_LI_AFTER` indicates that a comma that it finds belongs to the
  previous value, whereas any other comma is a null value), and the last
  item never reads further.
- **A value is converted per item, not per value.** `3*14.6` read into an
  INTEGER, a REAL, and a REAL\*8 yields 14, the nearest F_floating value to
  14.6, and the nearest D_floating value, which are not conversions of each
  other. So the text of the value is kept (in a buffer that grows, because a
  character constant may run across any number of records), and `STORE`
  converts it for each item into a place in its own frame. As a result, a
  value that fails to convert changes nothing: a failed list-directed item
  keeps its value, whereas a failed formatted item is set to zeros. An
  integer is also converted through D_floating (`OTS$CVT_T_D`, then
  `CVTDL`), which holds any longword exactly; this is why `1.5E3` is 1500.

The two conditions come from runs on VMS. A character that cannot start a
number is a syntax error, `FOR$_LISIO_SYN`, and anything that could start a
number but does not convert is `FOR$_INPCONERR`. `TestFor80InputOracle`
checks the module against 55 cases run on VMS.

### The format interpreter

A formatted statement, `WRITE (6,10) I, X`, makes the same calls with a
different begin call, `FTN$WRITE_SF`. Its third argument is the format,
which is one of the following:

- the block for the FORMAT statement, which the compiler puts in `$PDATA`.
  It holds the address and length of the text, the address of a longword
  cell in `$LOCAL`, and the routine for any variable format expressions.
- the descriptor of a run-time format

`ftn_format.mar` does the rest, in two steps that a compiler writer will
recognize:

- **Parsing, once.** Reading `(1X,I5,2(F8.2,A))` character by character for
  every item would be slow. So the text is first converted into a list of
  fixed-size operations, one for each edit descriptor, with its numbers
  already read. This is a small compiler of its own: a recursive-descent
  parser written as a loop, with the operations of the open groups on the
  stack. It implements the grammar of `internal/fortran/format`, the
  compiler's check of a FORMAT statement, written a second time in MACRO,
  and both are checked against the formats that the VMS run-time library
  accepted and rejected.

  The parsed list goes in a `LIB$GET_VM` block whose address is kept in the
  FORMAT statement's cell, so a FORMAT statement is parsed the first time
  it is used and never again. The text of a run-time format can change, so
  it is parsed for each statement and freed at the end of the statement.
  The cell is in `$LOCAL`, not `$PDATA`, because it is written.

  A CHARACTER constant used as a format, as in `WRITE (BUF, '(I6)') J`,
  cannot change. If it reads as a valid format, the compiler gives it a
  block of its own, as for a FORMAT statement (`compiledFormat` in `sema`;
  `$FK1`, with the cell `$FKC1`, one for each text in a routine), so it too
  is parsed once. A constant that does not read as a format stays a
  run-time format, for FTNRTL to reject when it runs, as VAX FORTRAN did.
  (Until Phase 113, every constant was a run-time format, and a loop of
  2,000 iterations parsed its formats 4,000 times.)
- **Walking, item by item.** The statement's context holds the position of
  the walk: the next operation, how many repeats the current data
  descriptor has left, and a stack of the groups in progress with their
  counts. Each `FTN$IO_ITEM` call walks forward to the next data descriptor,
  performing the other descriptors that it passes (text goes into the
  record, X and T move the position, and a slash ends the record), and then
  edits the item with the data descriptor. If the walk reaches the last
  parenthesis of the format while items remain, the record ends and the
  walk starts again at the last group at the outer level; this is called
  *reversion*. The end call walks on to the next data descriptor or colon
  and writes the last record. A format whose walk finds no data descriptor
  at all would loop forever, and is stopped with `FOR$_INFFORLOO`.

The record is built one byte per column, with a position separate from its
length, so that `T` and `TL` can go back over what was written, and `X` can
move forward without making the record longer. The VMS FORTRAN library was
the model for the points that the manual leaves open:

- the 133-column limit of a record
- a `T0` that loses what is written there
- a `$` that changes the first byte to `$` (a prompt) when the record is
  written

### Variable format expressions: callbacks from FTNRTL

`FORMAT (I<J+1>)` is the one place where a run-time library needs the
program's code in the middle of its own work. The width is not a number
that the compiler knows, and it is computed again each time the scan
reaches it, so it has to be code. J may also be a dummy argument, reached
through the AP of a routine that is now several frames up the stack. The
compiler turns each FORMAT statement that contains such expressions into a
text and a routine:

```
$K1:  .ASCII  /(I<1>)/           the text: <J+1> is now expression 1

VFE.$V10:                        FTNRTL calls F(n, ap, fp)
      .WORD   ^M<R2>             the routine's own mask
      MOVL    4(AP),R0           which expression
      MOVL    8(AP),AP           the AP of the routine doing the I/O
      CASEL   R0,#1,#0
VFE.$12:
      .WORD   VFE.$5-VFE.$12
      RET
VFE.$5:                          (among the routine's blocks)
      ADDL3   #1,@VFE.J(AP),R0
      RET
```

Loading AP is safe, because `RET` restores the caller's AP from the frame.
In a routine with static storage that is enough, because only a dummy
argument depends on which frame is running. In a routine with a frame
(AUTOMATIC or RECURSIVE), the code also loads the third argument,
`MOVL 12(AP),R11`, and a frame cell is addressed as a displacement from R11
in these blocks. FP must remain that of the expression's routine, for `RET`
and for the search of a signal. For exactly this purpose, each begin call
keeps the AP and FP of its caller in the statement's context (they are in
the begin call's own frame).

The code is lowered like any other statement, with one precaution. It runs
between the calls of an I/O statement, when that statement's temporaries,
implied-DO counts, and descriptors are all live, so its temporaries come
from a pool of their own (`ir/lowervfe.go`).

The FTNRTL format parser reads `<1>` where a number could appear, and
records in the operation which of its numbers is an expression. The walk
calls `RESOLVE` on such an operation, which copies the operation into the
statement's context and fills in the copy. The parsed form is left
unchanged, because a statement nested in this one may be using the same
FORMAT statement. The editing code receives the copy, and never knows the
difference.

### Editing a value

The walk passes each item to the module for its data descriptor. The
integer and logical descriptors, I, O, Z, and L, belong to `ftn_edit.mar`,
which receives the context, the operation, and the address, length, and
type of the item.

- **Output** needs no conversion routine. The decimal digits of an integer
  come from a loop of `EDIV` by ten, which leaves them on the stack, last
  digit first. The digits of an O or Z field are bit fields of the item,
  extracted with `EXTZV` 3 or 4 bits at a time from the most significant
  end. So an item of any length (a REAL, or a CHARACTER) is written as the
  unsigned number that its bytes form, as the VMS library writes it.
- **Input** reads a *field*: w characters, but fewer at the end of the
  record or before a comma. This is how a FORTRAN user can type `1,-2,,`
  for three values without counting columns. I accumulates the value with
  `EMUL`, whose quadword product reveals an overflow. O and Z shift each
  digit into the item from its low end, byte by byte, so they too work for
  any length.

Two kinds of error matter here. Both rules come from the VMS library, as
the probe found:

- A value too wide for its field is written as asterisks, and the statement
  continues. The condition, `OUTCONERR`, is kept separate from the error
  that stops a statement (`CTX_WARNING`), and is reported at the end of the
  statement.
- An item of the wrong type is edited by its bytes anyway, and the
  statement continues. It fails only at its end, after its records are
  written (`CTX_MISMATCH`).

The floating-point descriptors, F, E, D, and G, belong to `ftn_float.mar`.
Writing a real number correctly is the hard part of a run-time library, and
FTNRTL does not do it. The LIBRTL routine `OTS$$CVT_x_T_R8` returns the
exact decimal digits of the value in a buffer in the caller's frame,
rounded half up at the requested position. (The routine is undocumented,
and what it writes and changes had to be learned twice; see section 20.)

The module's own work is the layout, and one routine, `LAYOUT`, serves
every form. It is told four things:

- how many digits go before the decimal point
- how many digits go after it
- how far the first digit is from the point (`L_SHIFT`), so that the
  leading zeros of a negative scale factor or a small value need no special
  case
- how many columns the exponent, or the blanks of G, occupy at the end of
  the field

Each descriptor only computes those numbers:

    F8.2 of 25.0 with 2P    shift 4    4 digits . 2 digits    2500.00
    E12.3 of 270.139        shift 0    0 digits . 3 digits    0.270E+03
    1PE12.3                 shift 1    1 digit  . 3 digits    2.701E+02
    -1PE12.2                shift -1   0 digits . 2 digits    0.03E+04
    G13.6 of 12.3456789     shift 2    2 digits . 4 digits    12.3457, 4 blanks

G is the instructive case. Its form depends on the value *after* rounding
(999.6 under G13.3 rounds up to 1000, so it takes the E form). So G asks
for the digits first, examines the exponent, and, for the E form, asks
again, because E rounds at a different digit. Input is shorter still. The
field goes to `OTS$CVT_T_x` with d, the scale factor, and the BN flag, and
the rules of that routine, including an exponent overriding the scale
factor, are the FORTRAN rules.

### Internal files: the variable as the record

`WRITE (STR, 100) X` looks like the same statement as `WRITE (6, 100) X`,
and to the format interpreter and every editing routine it is the same. The
difference is where a record goes, so that is the only thing that changes.
Each routine reaches the record through a pointer in the statement's
context:

```
	MOVB	(R2),@CTX_RECP(R6)[R4]	; byte R4 of the record
```

`@CTX_RECP(R6)[R4]` reads as follows: the longword at `CTX_RECP(R6)` is an
address, and R4 indexes from it. For a unit, that address is the context's
own 256-byte buffer, which goes to RMS when the record ends. For an internal
file, it is the variable. Nothing is copied, so a record can be any length,
and a statement that fails leaves in the variable exactly what it had
written, which is also what the VMS library does.

What remains is the meaning of the end of a record (`ftn_internal.mar`):

- Output fills the rest of the record with blanks and advances by the
  length of the record. An array is simply those records one after another
  in memory.
- Running out of records differs by statement, following the VMS library.
  A READ receives an end-of-file condition, so END= works. A WRITE, ENCODE,
  or DECODE receives an error, and the record of an ENCODE is not filled
  first.

These rules cannot be derived; they are what a probe of the real library
shows, and `for80x.for` checks each one.

ENCODE and DECODE use the same machinery with a count: one record of that
many characters, at the address of a variable of any type. Their fourth
argument is the count as a longword rather than the length in a
descriptor, because the real library accepts counts that the word in a
descriptor cannot hold.

### NAMELIST: a statement with no items

`READ (5, PARAM)` names no items. The names of the group are in the input,
in any order and in any subset. So a namelist statement cannot be the
begin, item, and end calls that other statements are. `FTN$READ_SN` and
`FTN$WRITE_SN` perform the whole statement in the begin call, and
`FTN$IO_END` only ends it. The compiler passes them the group's block in
`$PDATA`: the name of the group, a count, and, for each entity, its name
and a descriptor (the same descriptor that an item call would have
received). Because the names are available at run time, input becomes a
lookup:

1. Read a name, and find its descriptor.
2. Read any subscripts or substring after it, and narrow the descriptor to
   the place that they name.
3. Read values into it, as list-directed input does.

`ftn_namelist.mar` mostly reuses existing code, which is the point of
building list-directed I/O in pieces:

- Input uses the routines that `ftn_listin.mar` exports, for the blanks
  between values, a character constant across records, and the text of a
  value kept for the conversion of each item.
- Output sends each value through the field routine of `ftn_listout.mar`,
  with a flag that captures the field rather than placing it in a record,
  so a namelist value is written exactly as a list-directed value is.

What is new is the grammar around them: where a group starts and ends,
what a word followed by `=` means, and the conditions that name what they
found. The VMS library settled each of those rules, through a probe of 786
cases (`testdata/nml80`). The Fortran 90 derived types later added one kind
of entity: a header for an object whose components follow (section 30).

### Units and the terminal

A unit (`ftn_units.mar`) is a block from `LIB$GET_VM`, whose address is
kept in a table with a longword for each unit number from -4 to 119. The
block holds a FAB, a RAB, a NAM, an XABFHC, and the attributes that INQUIRE
and the statements request (form, access, blank, and disposition). Each is
copied from a prototype when the unit is set up, because a shareable image
cannot store addresses at link time.

A unit is connected at its first use by `$CREATE` (or `$OPEN`, for a READ)
and `$CONNECT`, never at image startup, so a program that performs no I/O
opens nothing. The record being built or read is kept in the unit's buffer,
which is reached through `CTX_RECP` in the context. The buffer is as long as
the unit's record or the file's longest record.

Each unit has its own FAB, as in the VMS library, even units -1, -2, and 6,
which all use SYS$OUTPUT. So RMS, not FTNRTL, remembers a line that is left
open. A prompt written by `TYPE` with `$` leaves the line open, and the
`READ (5,...)` that follows reads the reply on the same line.

The files of the default units are process-permanent (`SYS$OUTPUT` and
`SYS$INPUT` exist before the image does), so `$CREATE` opens nothing new. It
gives the FAB indirect access to the process's own file, which is the
terminal or the data lines of a command procedure. That is why FTNRTL does
not need to know which one it has, with two exceptions, for which it checks
the device characteristics in the FAB:

- A namelist `?` is answered only at a terminal.
- An output unit may be read only at a terminal, as a program such as
  DUNGEON does. (Elsewhere the VMS library rejects the read with RMS$_FAC.)

`RAT=FTN` makes RMS, not FTNRTL, convert the first byte of a record into
what is sent to the terminal: a new line, a blank line first, a new page,
nothing for `+`, and, for `$`, no carriage return afterward, with the cursor
left at the end of the prompt. The govax terminal is written one line at a
time, so RMS keeps one fact: whether the last line is still open. It ends
that line before any record that starts its own line, when the terminal is
read, and at image rundown, so that the DCL prompt appears on a line of its
own.

### OPEN and CLOSE: single-call statements

A file statement has no items, so it is a single call. The arguments that
the compiler passes (`ir/lowerfile.go`) are pairs after the unit: the code
of a keyword and how its value is passed, followed by the value.

```text
OPEN (3, FILE=NAME, STATUS='OLD', RECL=N)

  call FTN$OPEN($IO1, 3, 1806, <descriptor of NAME>, 1039, 1, 1030, N, 1048, 2)
```

The codes are those of the VMS library, found by calling it, so one table
(`sema/fileio.go`) runs from the keyword in the source to the run-time
library. The pair `1048, 2` is a `BLANK='NULL'` that no one wrote, because
the VMS library leaves the defaults of the language reference manual to the
compiler.

- A choice whose value is a constant is passed as a number, and is checked
  at compile time.
- A choice that is known only at run time is passed as a descriptor.
  `ftn_open.mar` looks up its text in a table of the same numbers, and
  applies the same rules.

FTN$OPEN is still a statement like any other. It has a context, and ends by
calling FTN$IO_END, so its failures are signaled or returned just as every
other statement's are. The one difference is the user PC in the signal,
which is the PC that FTN$OPEN returns to rather than the one that
FTN$IO_END returns to. The context carries it (`CTX_USERPC`).

### INQUIRE: a statement that never fails

INQUIRE is also a single call, `FTN$INQUIRE` (`ftn_inquire.mar`), but it
has no unit argument, because it may inquire by file. Its unit is a
keyword, code 1. Its answers are also keywords, each followed by the place
to store the answer. The compiler knows the width of the place and the
run-time library does not, so the keyword's mechanism specifies it: a
byte, a word, or a longword for a number or a logical value, and a
descriptor for a text.

```text
INQUIRE (FILE=F, EXIST=L, NUMBER=N2, NAME=T)

  call FTN$INQUIRE($IO1, 1806, <descriptor of F>, 1310, L, 800, N2, 1058, <descriptor of T>)
```

The VMS INQUIRE statement never reports a failure. A unit that cannot
exist, or a name that cannot be a file name, is an answer like any other.
So this one statement needs no context and never signals. R0 is 0, and the
compiler's code for IOSTAT= stores it as usual. That also lets the routine
work in two steps, a design worth copying:

1. It computes every answer into a table with a longword for each code.
2. It walks the keywords and stores what was requested.

As a result, which specifiers a program wrote, and in what order, cannot
change any of the answers.

Inquiring by name is a small lesson in RMS:

1. `$PARSE` reports whether the string can be a file name (a wildcard
   cannot).
2. `$SEARCH` reports whether the file exists.
3. The resultant name, including the version, is compared with that of
   each connected unit.

Only a file that no unit has open is opened, shared, to read its
attributes. It is then closed again, and a final `$PARSE` with a bad
default name ends any search that the first one began. That is how the VMS
library does it, and it is why RMS must leave the answers in a NAM
unchanged when it cannot read a string.

### REWIND, BACKSPACE, and ENDFILE: positioning beyond RMS

The positioning statements (`ftn_position.mar`) are one call each, such as
`FTN$REWIND($IO1, u)`. They begin with the same `FTN$$STMT_FILE` as OPEN,
so they also end in FTN$IO_END.

- REWIND is the RMS `$REWIND` service.
- ENDFILE is a `$PUT` of one byte, `^Z`. The reading side
  (`FTN$$UNIT_GET`) converts a record that contains only that byte into an
  end of file, although RMS sees nothing unusual in it. So a READ after the
  end of file simply continues.

BACKSPACE is the instructive case. A file of variable-length records can be
read only forward: the length of each record precedes it, and nothing
records where the previous one began. So the run-time library counts the
records before the unit's position (the count that it already keeps for
the message of `FOR$_INVTEXREC`). BACKSPACE is then a `$REWIND` and a
`$GET` for each record except the last. That is exactly the manual's own
description, and what the VMS library does when run on govax. Two details
follow from it:

- A READ that reaches the end of the file must not add to the count.
- A file opened with `ACCESS='APPEND'` has no count until a REWIND gives it
  one, which is why VMS rejects BACKSPACE on such a file.

### Unformatted records and segments

The items of an unformatted WRITE go into the unit's buffer as their bytes,
one after another (`ftn_unformatted.mar`), and a READ takes them out the
same way. RMS variable-length records are at most 32,767 bytes long, and a
FORTRAN record has no limit. So the VMS library splits a long record into
segments. Each segment is an RMS record whose first word indicates where it
falls:

| Word | Segment |
|---|---|
| 1 | the first |
| 0 | a middle one |
| 2 | the last |
| 3 | the only one |

The run-time library writes a segment only when it is full and another
byte arrives, so a record that fills one segment exactly is still an only
segment. The READ side follows the words to the end of a record. The unit's
record count, on which BACKSPACE relies, counts these logical records, so
BACKSPACE reads the segments of a record back to its last segment.

### Records by number: direct access and relative files

The record number of a direct access statement is the last argument of the
begin call (`FTN$WRITE_DU($IO1, 3, R)`), and the unit's RAB reads and
writes by key: `RAB$B_RAC` is KEY, and `RAB$L_KBF` points into the unit's
block, where the number is stored before each `$GET` or `$PUT`. Two kinds of
file support this:

- **A sequential file of fixed-length records** is what DEFINE FILE
  creates, as the VMS library creates it, regardless of what the manual
  says. RMS finds record n at n-1 times the size of the record, padded to a
  word, and a `$PUT` past the end fills the gap with zeros, which read back
  as records.
- **A relative file** (`rms/relative.go`) is a set of numbered cells, each
  with a control byte that indicates whether a record is present. So a
  record that was never written, or that was deleted, is missing
  (`ATTACCNON`) rather than zeros, and a sequential READ skips the empty
  cells.

Each record that a statement moves takes the next number, so
`READ (3'NR)` with an associated variable reads a file in order, and FIND
moves the number without moving data.

### The current record: targets of REWRITE and DELETE

REWRITE and `DELETE (u)` act on the unit's current record, the one that its
last READ reached. RMS has a current record of its own, but the VMS library
does not simply ask RMS. Its runs show two different results:

- A unit with no READ since its last WRITE rejects the request with
  `NO_CURREC`, which is a FORRTL message.
- A unit whose READ failed at the end of the file passes the request to
  RMS, which rejects it (`DELERR`, `REWRITERR`).

So the unit keeps a flag (`UB_CURRENT`). A READ or FIND that reached RMS
sets it, regardless of what RMS returned. A WRITE, a DELETE by number, or a
statement that moves the unit's position clears it.

REWRITE is then an ordinary output statement with one difference, which
only the record routine sees: while `UB_REWRITE` is set, `FTN$$UNIT_PUT`
performs an `$UPDATE` instead of a `$PUT`. The formatting, the padding of a
fixed-length record, and the error model are all shared, and `FTN$IO_END`
only renames a failed write to `REWRITERR`.

Record locks come with relative files on a SHARED unit. RMS locks the
record that a `$GET` reads until the next operation on the stream, so a
READ of that record by another unit receives RMS$_RLK. The run-time library
reports it immediately as `SPERECLOC`, as the VMS library does. UNLOCK is a
`$FREE`.

### USEROPEN: handing the FAB to the program

`USEROPEN=name` passes the address of a routine where the value of a
keyword would go (code 21). FTN_OPEN builds the FAB and RAB exactly as it
would for itself, with its own names, sizes, and options. Where it would
call `$CREATE` or `$OPEN`, it calls the routine instead, with the FAB, the
RAB, and the unit number. The routine may change anything before it opens
the file, and the unit uses whatever the routine leaves. FTNRTL then reads
the record format and size from the FAB, as for any file.

If the routine did not connect the RAB, FTNRTL connects it, because the
VMS library accepted such an OPEN. So `FTN$$UNIT_READY` connects only a RAB
with no ISI. The test that checks this against VMS
(`TestFor81UserOpenOracle`) uses the probe's own routine, which prints what
it was given. That is how the options of the RAB (locate mode, `ROP LOC`,
so that `FTN$$UNIT_GET` copies a record that RMS left in its own buffer)
and the block sizes of the FAB came to match VMS.

### Errors: one status, three ways to handle it

An I/O error is detected deep inside a statement: in the conversion of an
item, in RMS, or in the walk of the format. FTNRTL does not act on it
there. The first error is stored in the statement's context, the remaining
item calls do nothing, and `FTN$IO_END` returns the error in R0. Compiled
code then does what the statement requested:

- With END= or ERR=, it branches on the status. An end of file is one
  value, `FOR$_ENDDURREA`, and anything else is another.
- With IOSTAT=, it stores the FOR error number, or -1 at an end of file.
- With neither, FTNRTL signals the condition itself before returning.

So the compiler's side of every I/O statement is the same few
instructions, regardless of what went wrong, and the run-time library alone
decides what an error is.

A signaled condition is laid out as the VMS library lays it out, because a
user sees its message. The signal array contains the following, in order:

1. the condition
2. the FAO arguments for its text: the unit, the file name (which RMS
   returned in the unit's NAM), and the user PC
3. for an error that came from RMS, the RMS status and status value, so
   that `$PUTMSG` adds `-RMS-E-EOF`
4. for a conversion error, the text that failed, `FOR$_INVTEXREC`

An error that is not severe is signaled with LIB$SIGNAL, and the program
continues. A severe error is signaled with LIB$STOP. Every failure is also
saved, whether or not it is handled, for `CALL ERRSNS`. The compiler turns
that call into a call of `FTN$ERRSNS`, or of `FTN$ERRSNS_W` for INTEGER\*2
arguments. A routine that receives its arguments by reference cannot see
their lengths, so the compiler, which can, chooses the routine.

## 15. FORTRAN and VMS

Almost nothing in this section is code generation. A compiler that follows
the VMS calling standard already has system services, RTL routines,
handlers, and AST routines. `CALL SYS$HIBER` is a CALLS through an external
name that the linker resolves, and a function passed to LIB$ESTABLISH is a
routine with an entry mask, like any other. VMS asks only a handful of
details of a compiler, and a good deal more of a run-time library.

### Definitions from the shared VMS tables

`INCLUDE '($SSDEF)'` is an INCLUDE statement like any other.
`source.Opener` has a method for modules, and the command's opener
(`fortranIncludes` in `dclcmd`) searches the named libraries,
FORT$LIBRARY, and FORSYSDEF.TLB, in the order given in
[section 4](FORTRAN-MANUAL.md#4-source-form-directives-and-include) of the
FORTRAN manual. The last place that it searches is
`internal/fortran/sysdef`, which generates FORTRAN text from `vmsdef`, the
table of VMS names that the assembler and LINK use. A module is a list of
prefixes, and a name belongs to the module with its longest matching
prefix, so that no name is in two modules. Each name is written as an
`INTEGER*4` declaration and a `PARAMETER` statement. So a module is
ordinary source, read by the same passes, and the compiler knows only two
facts about each of its lines, which `source` keeps:

- `Line.Listed`: an INCLUDE without `/LIST` omits its lines from the MACRO
  file. Otherwise, `$SSDEF` alone would add about 1,460 comment lines to
  each unit that includes it.
- `Line.Library`: the line came from a text library. In that case, the
  200 or so EXTERNAL names in `$SYSSRVNAM` do not each become a `.EXTRN`.
  Sema's `Symbol.Linked` marks only a name that is called or passed. A
  program's own `EXTERNAL BLKDAT` is always written, because that is how
  the program pulls a BLOCK DATA unit in from a library.

### Null arguments: a decision deferred to sema

`F(A,,B)` is a syntax error if F is an array, and a call with three
arguments if F is a routine, and the parser does not know which. So it
keeps the empty position as a nil, and lets sema reject it where the name
turns out not to be a routine. This is the usual solution in FORTRAN, whose
grammar does not depend on declarations until something forces it to.

### System subroutines: routines chosen by argument type

A routine that receives its arguments by reference cannot see their
lengths, and `CALL IDATE(M,D,Y)` must store either words or longwords. The
compiler can see the lengths, so `sema/system.go` has a table, and each
subroutine selects an FTNRTL routine by the types of its arguments:

| Call | Argument | FTNRTL routine |
|---|---|---|
| IDATE | INTEGER\*2 | `FTN$IDATE` |
| IDATE | INTEGER\*4 | `FTN$JDATE` |
| DATE | a place with no descriptor | `FTN$DATE` |
| DATE | CHARACTER | `FTN$DATE_T_DS` |

As with ERRSNS, a symbol that is in no unit's table stands for the routine,
so a unit's own `DATE`, or an `EXTERNAL DATE`, takes precedence without a
special case. `RAN` is just a call of `MTH$RANDOM`, typed REAL\*4
regardless of IMPLICIT.

### Requirements that handlers place on a run-time library

VMS calls a handler in the middle of whatever FTNRTL was doing, and the
handler may do one of three things to it: continue it, unwind it, or start
another statement. Each has a consequence.

**Continuing.** Whether a statement can continue after an error is the
library's decision, made by choosing which routine signals the error.
LIB$SIGNAL returns if a handler continues, and LIB$STOP does not.
`SIGNAL_FAILURE` uses LIB$SIGNAL for INPCONERR, OUTCONERR, and FORVARMIS,
and LIB$STOP for the rest. INPCONERR takes a different route, because
continuing has to mean continuing *at that item*. `FTN$$FMT_FAIL` signals
it immediately when the statement has no ERR= or IOSTAT=
(`FTN$$IO_SIGNAL`), whereas the other two wait for `FTN$IO_END`. Which
condition is which was found by running the VMS FORRTL under handlers
(part E of `testdata/for83`), not assumed.

**Being unwound.** FTNRTL keeps a stack of statement contexts, and a
handler's `$UNWIND` removes frames from the VAX stack without informing
FTNRTL. So a context records the FP and saved PC of its frame. A begin call
pops any context that the current call chain no longer reaches, and
`FTN$IO_ITEM` and `FTN$IO_END` pop those above their own statement. One case
cannot be distinguished: a routine called again from the same place has the
very frame of its abandoned statement (see DEVIATIONS.md).

**Starting another statement.** A statement on another unit is simply
pushed on that stack. A statement on the same unit is the error RECIO_OPE,
which keeps the unit's own state safe.

### ASTs: every instruction is a boundary

An AST routine can run between any two instructions, and if it performs
I/O, it uses the same stack and free list as the statement that it
interrupted. A timer-based test does not find what goes wrong: moving one
unrelated line pushed the first failure of `astrace.for` beyond its 2,000
iterations. So `TestFor83ASTEverywhere` makes a program trace itself
(`for83t.for`), with a trace handler that declares an AST at every
instruction, about 8,000 of them.

That test found a real bug. `FTN$IO_END` put its context on the free list
and only then read its status, so an AST between the two took the context,
and the status became that of the AST's statement. Now a context goes on the
free list only after it has been read, and `HOLD_ASTS` and `RELEASE_ASTS`
(`$SETAST`) surround changes to the stack and the list. That costs six more
service calls per statement, which is the price of a library that is safe
here.

### STR$ and other non-FTNRTL routines

Every routine that a FORTRAN program may call, and that is not specific to
FORTRAN, is written in Go in `internal/librtl`, beside the LIB$ routines,
and can be called from MACRO in the same way:

- `STR$COPY_DX` and the rest of the 26 string routines (`str.go`,
  `strparts.go`, `strsearch.go`)
- the condition routines (`condition.go`, `fixupflt.go`)

The test of the whole set is `testdata/fortran/vmstour.for`, and each piece
is checked against a run on VMS (`testdata/for83`, `testdata/str83`).

## 16. The optimizer (`internal/fortran/opt`)

Everything described so far produces code that is correct, and takes no
trouble over anything else. `/OPTIMIZE`, the default, makes the code fast.
The rule fits in one sentence: a correct program must print the same
output. Most of what follows describes what "correct" allows.

### Measure first

The plan listed the classic passes in the classic order, with constant
propagation first. Measuring first (`planning/PHASE-84 - FORTRAN
optimizer.md`, Part A) reversed the order:

- The programs in the corpus spend 95% of their time in FTNRTL, so they
  cannot measure a compiler. Five small kernels had to be written.
- In the code of DUNGEON itself, a fifth of the instructions were `BRW`,
  the far half of a branch around one (section 10).
- Constant propagation had almost nothing to do, because PARAMETER is a
  constant in `sema`, and `arith` folds as it lowers.

So the branch peephole optimizer came first, and registers came before
induction variables. Hand-optimizing the kernels and running them first
showed what each pass could gain, and what a real pass then had to reach.
The last column is the survey's hand-optimized version, which the survey
took as an upper estimate; the compiler surpassed three of them:

| Program | Plain | Peephole | CSE | Invariants | Registers | Loop forms | By hand |
|---|---:|---:|---:|---:|---:|---:|---:|
| `matmul` | 3,101,599 | 2,658,800 | 2,223,200 | 1,362,920 | 930,989 | 696,690 | 750,799 |
| `sieve` | 5,785,872 | 4,785,922 | 4,785,922 | 4,785,922 | 3,907,317 | 3,051,278 | 3,073,873 |
| `subs` | 6,876,884 | 6,671,464 | 6,669,464 | 3,866,184 | 2,259,946 | 1,856,936 | 2,463,514 |

### Two lists of passes

The optimizer has two lists of passes:

- `opt.Passes` operate on the IR, in order, with `ir.Check` run after each
  one, so that a pass that breaks a routine is identified immediately.
- `opt.CodePasses` operate on the instructions that the code generator
  chose. This is the only place to ask how far a branch goes.
  `macgen.Code` is a list of items that `Generate` hands to `Improve` before
  writing any text. `internal/macgen` holds it and the two instruction
  passes, which are shared with the PL/I compiler. What a pass knows about a
  variable arrives as a `macgen.Variable`, which `facts` in `codegen` fills
  in by the FORTRAN rules.

`/NOOPTIMIZE` runs neither list, and its output is byte for byte what it
was before the optimizer existed: the golden files in `codegen/testdata`
never changed.

The file for each pass describes its technique with a small FORTRAN
example. The passes, in the order in which they run:

| Pass | File | What it does |
|---|---|---|
| DoLimits | `dolimit.go` | A DO's count goes, its variable and limit ending the loop |
| OneCharacter | `onechar.go` | `MOVC3` and `CMPC3` of one character become byte operations |
| Forward | `forward.go` | Constants carried across blocks; settled branches become jumps |
| Unreachable | `unreachable.go` | What no block goes to goes |
| DeadCode | `deadcode.go` | Stores nothing reads, of the compiler's cells and a function's value |
| DeferredIndexes | `deferred.go` | `@S.$B1+16[R1]`, an A0 read by the addressing mode |
| LoopInvariants | `invariant.go` | Values no trip changes, before the loop |
| CommonSubexpressions | `cse.go` | A value computed twice in a block, once; `ADDF2 X,C[R1]` in place |
| Registers | `registers.go`, `induction.go` | R6 to R11, and indexes stepped |
| Rotate | `rotate.go` | A test at a loop's top, to its bottom |
| Peephole | `internal/macgen/peephole.go` | One instruction at a time: `MOVL #0` to `CLRL` |
| Branches | `internal/macgen/branches.go` | Short and inverted branches, `SOBGTR`, `AOBLEQ`, `ACBL` |

### Control flow and side effects

Every pass asks two questions.

**Where can control go?** `graph.go` builds the control flow graph, with
every entry (including those of ENTRY statements and of variable format
expressions), and its dominators. `loops.go` finds natural loops from back
edges, never from DO statements. A loop made with GO TO is as good as a DO
loop, and the extended range is just a block in the loop that happens to
lie elsewhere in the file. A cycle with a second way in is not a natural
loop. The graph lists it as `Irreducible`, and no pass touches it. One
finding here is worth repeating: the survey assumed that an assigned GO TO
goes only to the labels in its list, but section 5.6.3 of the manual states
that the list "does not affect statement execution".

**What can change this place?** `places.go` converts each `Mem` to a
`Place`, a region and a byte range, so that the overlaps of an EQUIVALENCE
and the fields of a union are just byte ranges that conflict (Decision 7).
`effects.go` reports what a statement reads and writes, and what a call may
change: a local whose address is taken, COMMON, or a dummy argument. Other
locals survive calls. That rests on a rule of the language: section 6.2 of
the manual forbids recursion, so a callee cannot reach them. (The static
locals of a RECURSIVE unit are the exception; see section 23.)

### What correctness allows

Each of the following rules is a choice that a compiler writer has to make
somewhere:

- **Variables keep their values** across calls (the note to SAVE, section
  4.14 of the manual). So a variable held in a register has its home
  location written on each exit from a loop. A compiler's cell can die, but
  a variable cannot.
- **Dummy arguments do not alias one another**, by the rule of the
  standard, which the author chose over safety. Being safe would force
  `B(K,J)` to be reloaded on every store to `C(I,J)`.
- **Faults are not moved onto paths that had none.** The rule in
  `invariant.go` ended up stricter than the plan's "blocks that run on
  every iteration". In `DO: IF (Z.EQ.0.0) GO TO 90; X(I)=Y/Z`, the division
  is on every iteration that goes round the loop, and the program never
  divides by zero. So code that can fault is moved only if the first
  iteration was certain to reach it, with no call before it.
- **ASTs and handlers are not visible.** VOLATILE (section 4.16 of the
  manual) is how the program says that they matter, and `optasts.for`
  checks what that means. The analysis cannot help, and does not pretend
  to.

### Registers without virtual registers

Most compilers assign every value a virtual register and color a graph at
the end. This one has two pools of registers by design (Decisions 2 and 3):

- R0 to R5, for Sethi-Ullman expression evaluation within a statement.
  MOVC and CMPC overwrite them anyway.
- R6 to R11, for values that last longer. Every entry mask saves these, so a
  value held there survives a CALLS.

The IR continues to name cells. A register is a `Cell.Register` that the
code generator prints as `R8`, so a dump stays readable and every other pass
continues to work on what it knows.

`registers.go` first lists every candidate, each with its gain (a use
counts ten times more for each loop that it is in), and rewrites only the
winners. So no earlier pass needs a fallback. If a temporary loses, it
simply stays in memory, and the cost models of the earlier passes account
for that cost. Five kinds of candidate compete:

- the compiler's cells, for the whole routine, by liveness
- a variable, for a loop. It is copied in before the loop and written back
  on each exit edge, in a block of its own, so that iterations pay nothing.
- the address of a dummy argument
- an address that does not change, such as A0 or the base of an array
- an index that increases with the loop's variable

The last kind is strength reduction, and it belongs here because it is a
loss without a register: in memory, it costs an `ADDL2` and a `MOVL`,
compared with one `MULL3`. The VAX index mode already scales, so down a
column `A(I,K)` is `(R7)[R6]`. Only a stride that is not the size of the
element requires it: `C(I,I)`, with 60 rows, advances 61 elements per
iteration.

### Loop rotation

`rotate.go` is the simplest pass, and it was a surprise. The terminators
name both destinations, so moving the header of a loop below its body does
not change when anything runs. Only the position of the code changes, so
the pass needs no analysis of what the test reads. It saves one branch per
iteration, at the cost of one jump on the way in. The layout can change in
this way because the IR never falls through implicitly.

### Results on AVERAGE

The loop in `MEAN`, in `AVERAGE`, starting at `MEAN.L10`:

```
MEAN.L10:				; DO 10's body
	SUBL3	#1,MEAN.I,R0
	ADDF2	@MEAN.A(AP)[R0],MEAN.MEAN
	INCL	MEAN.I
	DECL	MEAN.$C1		; one pass fewer
	BLEQ	MEAN.$3
	BRW	MEAN.L10
```

becomes:

```
MEAN.L10:				; DO 10's body
	ADDF2	-4(R8)[R6],R7
	AOBLEQ	R9,R6,MEAN.L10
```

The `SUBL3` disappeared because the constant in the subscript moved into
the displacement, which requires the address of the dummy argument in a
register (`-4(R8)`; `@n(AP)` has no room for one). Six instructions with
nine memory references became two instructions with one.

### Omitted optimizations

The optimizer does not perform the following:

- global common subexpression elimination and partial redundancy
  elimination. The survey found no case that needed them.
- autoincrement addressing. Using `(R7)+` instead of `(R7)[R6]` changes no
  instruction count, and would take a register for each array.
- copying the test of a rotated loop to the loop's entry, which would let
  `K = K + 1` GO TO loops close with `AOBLEQ`.

The phase doc's log records these, with what each subtask measured and
left undone.

### Tuning FTNRTL

A third of the time in DUNGEON's game was spent in FTNRTL, which no
compiler pass reaches. Its character loops processed a byte at a time
what the VAX does in one instruction. Hand-tuning them (`MOVC3`, `MOVC5`,
`SKPC`) cut a quarter off DUNGEON's startup time. A run-time library that is
written in one language's terms, and compiled by no compiler, still has to
be measured like the rest.

### Testing the optimizer

- Every program runs both ways and must print the same output
  (`optimizerModes`), and the test logs the gain. DUNGEON's game does too
  (`TestFortranDungeonBothWays`).
- The `opt*.for` programs each target the rules of one pass, with values
  worked out by hand.
- `TestBoundsHold` checks the size bound of each instruction against the
  distance in MACRO's symbol table. A branch is shortened only if the bound
  says that it fits, and MACRO does not lengthen one.
- Each subtask broke its rules on purpose, one at a time, and checked that a
  test failed. A guard that no test notices is a guard that nobody knows is
  there.

## 17. Testing a compiler

Each pass is tested on its own, on sources held in memory, and the whole
pipeline is tested end to end on govax.

- **Golden files.** The parser, semantic analysis, lowering, and the code
  generator each have a `testdata` directory of FORTRAN sources and the
  dump that each source should produce (`.ast`, `.sema`, `.ir`, `.mar`). A
  test runs the pass and compares the result. After an intended change,
  `go test -update` rewrites the files, and the diff is then reviewed like
  code. Dumps are plain text, so that a change to a pass appears as a
  readable change to its output.
- **Hard cases.** The lexer's tests are the classic FORTRAN puzzles
  (`DO 10 I = 1.5`, `IF(X) = 3`, `REAL*8D1`, `INTEGER FUNCTIONF(10)`), and
  each pass has tables of statements and the messages that they produce.
- **Assembling.** Every MACRO file that the code generator's tests write
  is assembled by the govax MACRO assembler, which must report nothing. So
  a change to the code generator cannot produce text that MACRO rejects.
- **Running.** In `internal/console`, `TestFortranCodeRuns` links a program
  that covers the subset with a small MACRO module that prints values, and
  checks every value. `TestFortranPrograms` is the end-to-end harness. Each
  `testdata/fortran/name.for` is compiled, assembled, linked against
  FTNRTL, and run, and its output is compared with `name.out`. The
  expected output is written by hand from the rules of the language,
  because there is no VAX FORTRAN to check against.
  - The values of the math functions were computed independently of govax,
    to 80 digits, and rounded to the bits of each format.
  - A program whose results depend on intermediate rounding (Newton's
    method and Simpson's rule in `numeric.for`) checks them against a
    tolerance, or prints them rounded, so that its output reflects only the
    mathematics.
  - The FTNRTL routines are tested from MACRO callers (`TestFTNRTL`,
    `TestFTNRTLListOutput`), in both of the paging modes of RUN.
- **A real run-time library as the requirement.** No VAX FORTRAN compiler
  was available, but the VMS FORRTL.EXE was, and MACRO programs can call
  its statement routines directly, with a format as text. So the behavior
  of FTNRTL is that of the VMS library, studied from outside, never from its
  code. `testdata/for80` and `testdata/nml80` ran thousands of cases on VMS
  (and on FORRTL running on govax). Generated FORTRAN twins of the same
  cases, `for80.for` among them, check FTNRTL against those records line for
  line (`TestFor80Oracle`, `TestFor80InputOracle`, `TestNML80Oracle`). A
  program in `testdata/fortran` that reads the terminal has a `name.in`
  file holding what is typed.
- **Programs of several files.** `TestFortranModules` compiles and
  assembles each file of a directory in `testdata/fortran/modules`
  separately, and links them once for each line of the directory's
  `links.txt`, in different orders. Whichever module's part of a common
  block comes first, is longest, or holds the values, the program must
  print the same output. That tests everything that the compiler leaves to
  the linker.
- **Another compiler, and the real machine.** `testdata/dungeon86/gfortran`
  and `testdata/ftn86` compare the output of a whole program with that of
  gfortran and with a run on VMS. Section 20 describes what they found, and
  section 36 describes what the same two witnesses found in a Fortran 90
  program.

## 18. Debugger support

A compiler has to tell a debugger what the names in a program mean. On VMS
the mechanism is the debug symbol table: records in the object module,
carried by LINK into the image, with a type for each variable. This
compiler writes MACRO, and MACRO writes records only for what it knows,
which is a label on a directive. To MACRO, `TOTAL.N` is the number 8, its
position in the argument list, and `TOTALS.X` is a longword. Writing the
FORTRAN records directly would have required a compiler that writes
objects, which Phase 74 decided against (Decision 3).

Instead, under `/DEBUG`, the compiler (`codegen/debugtable.go`) leaves a
note in a file that both ends can see:

```
;DBG$ E TOTAL TOTAL
;DBG$ V TOTAL A RF 4 A:1 1:? TOTAL.$B1
;DBG$ V TOTAL N I 4 A:2 - -
```

MACRO sees only comments. The debugger, which reads that file anyway to
display source lines, finds the type of a variable, how to reach it, and
its bounds there (`internal/fortran/dbgtable`, a leaf package that each
side imports, so that neither knows the other). The trade-offs are as
follows:

- The cost is that the file must be present, which is the same cost as
  seeing source at all.
- The gain is that MACRO and LINK needed no changes, and the bytes of a
  program depend on nothing beyond what was already requested.
- The alternative was the same table as data in the image. It would survive
  the loss of the file, but `/DEBUG` would then change the program.

Most of `debugger/fortran.go` is then the calling standard read backward:

- The address of a dummy argument is in its routine's argument list, so it
  requires that routine's frame. The debugger walks the saved FPs
  (`fortranFrames`), because a routine two calls up has arguments too. The
  saved AP of each frame is at `8(FP)`.
- The longword of a CHARACTER dummy is the address of a descriptor.
- In a unit with ENTRY statements, the address of a dummy is in a cell,
  because the entry points fill in those cells.
- The bounds of an adjustable array are in the class A descriptor that the
  entry point filled in, so what `EXAMINE A` displays reflects the current
  call.

Statements receive labels, such as `TOTAL.$LINE15`, written among the
comment lines of the source. Each is an item in the code list
(`codegen.Text`) that no optimizer pass examines. That matters: a debugging
qualifier that moved one instruction would make bugs vanish when someone
looked for them. `TestDebugChangesNoCode` compiles every program both ways,
and removes the directive, the table, and the labels from the result; what
remains must be the same file. That test proved its value immediately: the
first name tried, `$Ln`, was already the optimizer's name for the limit of
a loop.

## 19. Listings and run-time checks

**A listing is laid out, not generated.** `internal/fortran/listing` is not
a pass. It accepts an `Input` (the lines of the source, the messages, where
units start, the headings, and the text of the maps) and lays it out in
pages, and `listinginput.go` gathers that input from whichever passes ran.
That design follows from when a listing is wanted: after errors, when the
later passes never ran. So the listing cannot be something that the last
pass writes. A line that is read twice, through two INCLUDE statements,
needs its messages under the correct reading, which is why `source.Line`
has a `Serial`. The map is one piece of text (`codegen.StorageMap`) that
both files print.

**A cross-reference is recorded, not computed.** Only semantic analysis
knows what a name is, so it records each mention as it goes: `lookup` for a
use, `declare` for a definition, and `noteAssigned` for an assigned value
(`sema/crossref.go`). The difficulty is that analysis may examine one place
more than once, evaluating a constant expression twice or trying an input
item two ways. So a mention is keyed by its line and column, and the
strongest classification recorded for it wins. As section 7 explains,
`/WARNINGS=UNUSED` then needed nothing new.

**`/CHECK=BOUNDS` is one instruction.** The VAX has an instruction for it.
This program stores past the end of its array:

```
      PROGRAM CHK
      REAL V(10)
      I = 11
      V(I) = 2.5
```

The store becomes:

```
	INDEX	CHK.I,#1,#10,#1,#0,R0
	MOVL	#^X00004120,CHK.V-4[R0]	; 2.5
```

`INDEX` checks its subscript against the two limits and computes
`(subscript + index) * size`, here just the subscript. If the subscript is
outside the limits, it takes the subscript range trap, so the failure is
`%SYSTEM-F-SUBRNG`, with no run-time library involved. In the IR it is an
expression like any other, `InRange` (`ir/lowerchecks.go`), and that
matters. A check that ran before the statement, as a function call does,
would run in the following statement when I is 0, which is exactly what the
`.AND.` in the branch exists to prevent:

```
      IF (I .GE. 1 .AND. A(I) .GT. 0.0) ...
```

The check must run only when the subscript would have been used, so it
lives inside the expression that uses the subscript. A subscript of the
form `I+1` is checked as `I`, with both limits moved by one, which keeps the
address of the element in its usual form.

**The other checks are bits.**

- `OVERFLOW` sets the IV bit in each entry mask, `^M<IV>`, and the hardware
  does the rest. A left shift under this check must be a `ROTL` and a mask,
  because `ASHL` sets V for bits shifted out, which FORTRAN does not
  consider an overflow.
- `UNDERFLOW` is a `BISPSW #^X40` at each entry point.

An entry mask applies only to the routine that it belongs to, so each unit
keeps its own checks, even when it is called from a unit compiled with
different checks.

**The cost is in the optimizer.** A check is an exception that the program
can see, so `/CHECK` changes what the optimizer may do. Under `OVERFLOW`,
integer arithmetic may fault, so it is treated as division is:

- `mayFault` and `unsafeToMove` use the unit's setting.
- Folding goes through `ir.FoldFor`, which leaves an operation that
  overflows to trap when it runs.
- Stepped indexes are left alone, because one would run ahead of what the
  program computes.

A check is removed only when the facts from `Forward` show that its value
is in range. A check that will certainly fail stays, so that a program fails
in the same way however it is compiled.

**`/NOF77` is four small tests.**

- A one-trip `DO` loop is a flag in `countedLoop` in `ir`, which skips a
  test.
- The two defaults of OPEN are what `sema` passes when the statement does
  not specify them.
- `EXTERNAL SIN` referring to the library's function is handled by
  `libraryExternal` in `sema`.

The qualifier accepts per-unit settings like the others (`OPTIONS /NOF77`),
so each of these reads the unit's setting, not the command's.

## 20. A real program on a real VAX

Everything before this section was tested against rules: those of the
manual, as read when writing the expected output by hand, or those of the
VMS FORRTL, studied from outside. Neither shows whether the compiler's own
understanding of the program is right, or whether the machine it has been
running on behaves like the real one. Phase 86 used two ways to find out.

**DUNGEON against gfortran.** DUNGEON is about 11,600 lines of VAX
FORTRAN. It has built without messages on govax since Phase 84 first tried
it. The text of the game stays out of the repository, because of the notice
on its files, so `TestDungeonMilestone` holds only a digest. A digest proves
nothing by itself; it shows only that the output has not changed. What
makes this one worth having is `testdata/dungeon86/gfortran/compare.py`.
It builds the same source with gfortran, with each patch only expressing in
that dialect what VAX FORTRAN expresses in its own, and compares the two
outputs line by line.

- `RAN` there is the manual's generator, so combat and the thief follow the
  same numbers.
- `randgame.py` writes random games that use the game's own debugging
  commands to reach any room, any object, and every table.

No line differed, in 22 games and some 48,000 lines. If you are writing a
compiler, look for a second compiler: it is a witness that does not share
your reading of the manual.

**Everything on VMS.** There is no VAX FORTRAN on the simh VAX, and none is
needed; this is the decision of section 1 paying off again. The compiler's
output and the sources of FTNRTL are MACRO-32, so the VMS MACRO and LINK
can build them. `testdata/ftn86` uses them to build FTNRTL and every program
in the corpus, compiled both ways, and runs them all (212 sections of a
log). DUNGEON's game came out the same to the byte, 60,117 bytes, on the
third round. That round also settled a concern from section 16: the branch
shortening, which only `TestBoundsHold` had checked against the govax MACRO
assembler, assembled correctly on the real one.

The instructive round is the first one, in which only 109 of 206 runs
matched. In the findings of all three rounds, none came from an instruction
that the code generator chose. They all came from the surroundings:

| What VMS showed | Why govax had hidden it |
| --- | --- |
| `OTS$$CVT_x_T_R8` writes whole groups of nine digits, past the size it's given, over FTNRTL's frame and saved PC | govax's emulation of the undocumented routine stopped at the size |
| The same routine changes R0 and R2 to R8, where FTNRTL kept two values in R7 and R8 | The emulation changed only what its authors assumed |
| MACRO refuses `.EXTRN` of a routine the module defines, and LINK then makes no image (48 runs) | Our MACRO accepted it |
| A faulting `CLRL` leaves the condition codes alone | The CPU set Z before the store faulted |
| A virtual `$QIO` with no file accessed is refused, with no AST, and a program waited for ever | Ours accepted it and completed it with an error |
| `$EXIT` in an exit handler ends the image at once, with no more handlers | Ours went on to the next |

The pattern is the lesson. A compiler tested on an emulator inherits the
emulator's forgiveness. Every place where the emulation was more lenient
than the machine was a place where an FTNRTL bug could live unseen, and an
emulated routine called through an unwritten contract is the most lenient
of all. So the fix had two halves:

- FTNRTL was corrected.
- The emulation was made as strict as the real routine, so that the same
  mistake cannot hide again. It now signals `SS$_BUFFEROVF` for a size that
  the VMS routine would overrun. `go test` immediately found a second
  caller that way, and a REAL\*16 buffer that was 1 byte short.

The comparison had failures of its own. The text mode of a script hid a
`\r` that the VMS traceback heading contains, and `grep` skipped matches in
a log that it took for binary. The remaining differences are kept in one
list, `ftn86VMSDifferences`, each with its reason:

- a service that govax lacks
- a timing difference
- the last bits of negative powers and complex functions. Six candidate
  orders of operations were fitted to the 408 VMS values, and none
  explained them.

## 21. Source map and advice

| To see | Look in |
| --- | --- |
| How the command finds files, and runs MACRO | `internal/dclcmd/fortran.go` |
| The passes in order | `internal/fortran/compile.go` |
| A message's text and severity | `internal/fortran/diag/messages.go` |
| Lines into statements, INCLUDE | `internal/fortran/source` |
| Statement kinds, the IF and DO tests | `internal/fortran/lex` (`lex.go`, `kinds.go`) |
| A statement's grammar | `internal/fortran/parse` |
| A statement's meaning, its errors | `internal/fortran/sema` (`decl.go`, `stmt.go`, `io.go`, `fileio.go`) |
| Storage: arrays, COMMON, EQUIVALENCE, DATA, records | `sema/arrays.go`, `common.go`, `equivalence.go`, `data.go`, `structure.go` |
| Statements into blocks | `internal/fortran/ir` (`lowerstmt.go`, `lowerio.go`, and the other `lower*.go`) |
| Choosing instructions | `internal/fortran/codegen` (`expr.go`, `cond.go`, `routine.go`, `chars.go`) |
| The optimizer's list of passes | `internal/fortran/opt` |
| A FORMAT's grammar | `internal/fortran/format` |
| Definition modules | `internal/fortran/sysdef`; as modules to USE, `internal/dclcmd/fortranstarlet.go` |
| Listings; the debugger's table | `internal/fortran/listing`; `internal/fortran/dbgtable` |
| The run-time library | `internal/ftnrtl/mar/*.mar`, `ftnrtl.opt`, and `go generate ./internal/ftnrtl` |
| Math routines | `internal/mthrtl`, Go, not MACRO |
| Programs and expected output | `testdata/fortran`, `testdata/for80`, `testdata/for81`, `testdata/for88`, `testdata/ftn86` |
| Indexed files under FTNRTL | `ftn_open.mar`'s `KEYS`, `ftn_keyed.mar`, `ftn_units.mar`'s `UB_KEYED`; RMS's `internal/rms/indexed*.go`, `internal/isam` |
| Recursive storage: the rule; one constructor for cells | `sema/storage.go`'s `recursiveStorage`; `ir/lower.go`'s `Routine.NewCell` |
| Free form; Fortran 90's tokens and statements | `source/free.go`; `lex/tokenize.go`, `lex/f90stmt.go`, `parse/f90.go`, `sema/notimpl.go` |
| Scopes; attributes; kinds; the inquiry functions | `sema/scope.go`; `sema/attrtable.go`; `sema/kinds.go`; `sema/inquiry.go`, `sema/intrinsickeys.go`, `vaxfloat/model.go` |
| Construct names, EXIT and CYCLE, SELECT CASE | `sema/constructs.go`, `sema/selectcase.go`; `ir/lowerloops.go`, `ir/lowerselect.go` |
| Arrays as values: shapes, overlap, the scalarizer, WHERE | `sema/sections.go`, `shape.go`, `overlap.go`, `elements.go`, `where.go`; `ir/lowerarray.go`, `lowerwhere.go`, `lowerctor.go` |
| Internal procedures and the host's storage | `sema/internal.go`; `parse/units.go` |
| Interfaces, keyword and OPTIONAL arguments, INTENT, generics, operators | `sema/interface.go`, `optional.go`, `intent.go`, `generic.go`, `operators.go`; `ir/loweroptional.go` |
| Descriptors: allocatable, automatic, assumed-shape, sections to old dummies, array values | `sema/allocate.go`, `shaped.go`, `sequence.go`, `arrayvalue.go`, `transform.go`; `ir/lowerallocate.go`, `lowerautomatic.go`, `lowershaped.go`, `lowersequence.go`, `lowertemps.go`, `lowervalue.go`; FTNRTL's `ftn_alloc.mar` |
| Derived types: layouts, values, results, I/O | `sema/derived.go`, `structvalue.go`, `seqtypes.go`, `derivedio.go`; `ir/lowerstruct.go`, `lowerresult.go`, `lowerfield.go` |
| Modules: the text a module leaves, USE, access | `sema/module.go`, `modwrite.go`, `modread.go`, `use.go`, `access.go`; `dclcmd/fortranmodules.go` |
| Pointers and what may alias them | `sema/pointer.go`, `pointercomp.go`, `pointerresult.go`, `pointerclass.go`; `ir/lowerpointer.go`, `locate.go`; `opt/places.go`'s `PointerRegion` |
| The intrinsic procedures' table, and the forms a reference takes | `sema/intrinsics.go`, `constfuncs.go`, `charfuncs.go`, `model.go`, `transfer.go`, `intrinsicsub.go`; `ir/lowercharfuncs.go`, `lowermodel.go` |
| Fortran 90's I/O under FTNRTL | `ir.ControlF90`; `ftn_format.mar`, `ftn_edit.mar`, `ftn_float.mar`, `ftn_statement.mar`'s `ITEM_NCA`, `ftn_units.mar`'s `UB_OPENREC`, `ftn_namelist.mar` |
| `/STANDARD=F90`, obsolescent features, warnings, `/CHECK=POINTERS` | `sema/standard.go`, `sema/warnings.go`; `ir/lowerguard.go` |
| Fortran 90 programs and expected output | `testdata/fortran90` (and its `modules/`), `testdata/fortran/gfortran/compare.py`'s `PROGRAMS90`, `testdata/f90r` |
| A whole Fortran 90 program | `internal/fcalc/src` (fcalc's sources), `internal/fcalc/build`, `testdata/fcalc` (its scripts); section 36 |
| Fortran 95: prefixes, FORALL, PURE, ELEMENTAL, NULL(), default initialization, nested WHERE | `lex/f95stmt.go`, `parse/f95.go`; `sema/forall.go`, `forallorder.go`, `pure.go`, `elemental.go`, `null.go`, `defaults.go`, `where.go`; `ir/lowerforall.go`, `lowerdefaults.go`, `lowerwhere.go`; section 37 |
| Why something is as it is | `docs/planning/PHASE-74` to `PHASE-86`, `PHASE-88` for indexed files, `PHASE-89` for recursion, and `PHASE-99` to `PHASE-111` for Fortran 90, `PHASE-112` for Fortran 95, each with its decisions and log |

If you are writing a compiler for this machine, the history of this one
suggests the following advice:

- **Generate assembly language.** Everything that MACRO and LINK do
  correctly is something that you do not have to do. The output can be
  read, and it runs unchanged on the real system, which is what made
  section 20 possible.
- **Follow one small program through every pass first** (Phase 75), and add
  language features afterward. If each pass has a text `Dump`, every change
  shows up as a readable diff.
- **Name what is not implemented.** A message from one place that names
  the missing statement shows what remains to be done, and a list of what
  is rejected is more useful than a program that fails in odd ways.
- **Follow the calling standard exactly,** and the system comes for free:
  handlers, ASTs, services, and RTL routines needed almost no code
  generation (section 15).
- **Measure before optimizing.** The passes were chosen from counts on real
  programs, and some standard passes were omitted because nothing needed
  them (section 16).
- **Add a new language beside the old one, and keep the old one fixed.**
  `TestNoF90Unchanged` held the MACRO file of every fixed-form program to a
  digest through all twelve Fortran 90 phases. That worked because each new
  form reached an existing code path rather than a new one beside it
  (section 25).
- **Write a real program in the language** if none is available, and
  compile it every way that you can. A phase's tests check its features; a
  program checks their combinations (section 36).
- **Find a witness outside your own reading:** a real run-time library to
  call, another compiler, and in the end the real machine. Each of them
  found what the hand-written expected output could not, because the same
  person wrote both the compiler and the expected output.

## 22. Indexed files (Phase 88)

The FORTRAN program initially omitted one part of the language, the keyed
statements, because RMS had no indexed files. Phase 88 first gave RMS its
indexed organization: `internal/isam` implements the format in plain Go,
checked byte for byte against files created by VMS, and
`internal/rms/indexed.go` and `indexedrecords.go` implement the services.
Only then did the phase return to FORTRAN. Most of the work is in FTNRTL,
and little is in the compiler.

**The compiler** has two jobs:

- A keyed READ passes which of the eight key specifiers was written, as a
  number (`keyMatches` in `sema/io.go`; the FORRTL numbers, from 0 for KEY
  and KEYEQ to 6 for KEYLT). The value is passed by descriptor, and KEYID=
  by value, with -1 for none. Whether KEYGE suits the key cannot be known
  until the file is open, so FTNRTL performs that check.
- `KEY=` on OPEN is checked where its bounds are constants
  (`sema/keylist.go`), and lowered to a block that the statement fills in
  when it runs (`keyListBlock` in `ir/lowerfile.go`). The block holds a
  word, a count of longwords, and, for each key, its type, first byte, and
  last byte.

That layout is not the manual's. It is what the VMS FORRTL accepts, found
by calling `FOR$OPEN` in a loop over thousands of layouts until one created
an XABKEY (see the README in `testdata/for88`). FTNRTL could have had its
own form, but adopting the FORRTL form let one probe check both libraries.

**The OPEN in FTNRTL** (`KEYS` in `ftn_open.mar`) builds an XABSUM and one
XABKEY per key on its own stack, chains them to the unit's FAB, and breaks
the chain before it returns, because the stack space goes away. For an
existing file, `$OPEN` fills in the XABKEYs, and each key that KEY=
specified is compared with them.

**A keyed READ** (`FTN$$KEY_START` in `ftn_keyed.mar`) performs its checks
in the order that VMS did, each step identified from what it left in the
RAB:

1. the unit
2. its access mode
3. the key number, into KRF
4. the value, into KBF and KSZ
5. the direction

Determining the direction requires the key's descriptor, so the routine
performs a `$DISPLAY` through a copy of the FAB on the stack. `$DISPLAY`
writes to its FAB, and the VMS READ left the unit's FAB unchanged. Then it
performs a `$GET` by key, and the unit records that it read by key
(`UB_KEYED`), so that a READ with no key continues in that key's order. A
WRITE is a `$PUT` by key, and the RMS errors `RMS$_DUP` and `RMS$_CHG`
become `INCKEYCHG`.

**Testing.** `testdata/for88` ran 310 cases on the VMS FORRTL, and
`for88f.mar` makes the same calls to FTNRTL, so one program checks FTNRTL
against the answers from VMS, case by case and file by file. Then
`testdata/vms88` had VMS check the files that govax created, and that found
what nothing else had. govax put a record that was past the last record of
a bucket *after* the bucket's RRVs, where the VMS RMS, reading in sequence,
never looks.

- Every key except the primary key still found the record.
- The VMS ANALYZE/RMS_FILE/CHECK command passed the file.
- Only the VMS RMS walking the file in order, as `vms88w.mar` did, showed
  that 65 of 2,000 records were missing.

The lesson is that of section 20 again, one level down. A checker built from
your own reading of a format agrees with your own writer, and only the real
reader of the format can tell you what the format is.

## 23. Recursion and reentrancy (Phase 89)

Section 12 stated that FORTRAN storage is static and that the language has
no recursion, and much of the compiler relies on that. Anything that a
routine must remember between its statements (a temporary, a DO count, the
argument cells of ENTRY, a descriptor) can be a cell of `$LOCAL`, with its
address known when the code is assembled. Phase 89 took recursion from a
later DEC FORTRAN (sections 5.3 and 8.5.1.1 of the HP manual): `RECURSIVE`,
`RESULT`, and `/RECURSIVE`. This section describes what that cost, and the
one idea that kept the cost small: **a storage class is a property of a
routine, decided in one place, and every pass already asks where a cell is
rather than assuming.**

### Storage classes and where they are decided

A compiled routine has three kinds of storage:

- static storage (`$LOCAL`, the psects of COMMON, `$PDATA`)
- the argument list (`n(AP)`)
- the frame (`-n(FP)`)

Phase 82 put AUTOMATIC variables in the frame. Each entry point executes
`SUBL2 #n,SP`, and because CALLS leaves SP at FP, the area is immediately
below FP regardless of what the entry mask saved. So a frame variable is a
displacement from FP, just as a dummy is a displacement from AP. Recursion
needed no new mechanism, only two decisions about what goes in the frame.

**The program's variables** are placed by sema, and section 5.3 of the HP
manual supplies the rule: in a recursive unit, every local is automatic
unless it is SAVE'd, assigned an initial value, in COMMON, or STATIC.
`recursiveStorage` in `sema/storage.go` applies the rule after every
declaration has been read, because any statement of the unit may SAVE or
initialize a name. It marks the rest `Automatic`, so `layout` puts them in
the frame as it would the names in an AUTOMATIC statement. One case that the
manual does not settle is an EQUIVALENCE group with one SAVE'd member.
Storage cannot be in two places, so the whole group is static.

**The compiler's cells** belong to the IR, and they all come from one
constructor:

```go
func (r *Routine) NewCell(name string, kind CellKind, t Type, size int) *Cell {
	c := &Cell{Name: name, Kind: kind, T: t, Size: size}

	if r.Reentrant && kind != FormatCell {
		c.Frame, c.Offset = true, r.FrameSize
		r.FrameSize += (size + 3) &^ 3
	} else {
		c.Offset = r.LocalSize
		r.LocalSize += (size + 3) &^ 3
	}
	...
```

All of the following go through it:

- temporaries (`$T`)
- DO counts and steps (`$C`, `$S`)
- descriptors (`$D`)
- the argument cells and selector of ENTRY (`$A`, `$E`)
- the descriptors of adjustable arrays (`$B`)
- NAMELIST blocks
- the optimizer's temporaries (`$U`, `$H`)
- the code generator's spill cells (`$X`)

So making a routine reentrant takes `Routine.Reentrant = Unit.Recursive`
and nothing else in lowering. `ir.Check` rejects a reentrant routine that
has a compiler cell in `$LOCAL`. The code generator's spill cells are
created after lowering, so the code generator puts them in the frame
itself, and computes every FP displacement from the final size of the
frame. The one cell that remains static is the cache of a FORMAT
statement, `$FCn`. It holds the FTNRTL parsed form of a constant FORMAT,
which is the same for every activation, so sharing it is correct, provided
that two activations cannot both fill it (see below).

Section 12 stated, about the argument cells of ENTRY, that a recursive
language "could not keep these addresses in one static place". With a
frame, it can: `@SCALE.$A3(FP)` is N, whichever entry point was used, *in
this activation*. The technique needed one place per activation, not one
place overall.

### Frame descriptors: filled in at run time

A static descriptor is data, written by `.LONG` directives with its address
already in it. A frame descriptor is filled in at run time, and the
question is when. The obvious answer, writing every constant longword at
each entry point, wastes work in a routine that only sometimes performs
I/O. So a frame descriptor is written whole at each use
(`Descriptor.Fixed`, Decision 5): one `MOVL` of the length, type, and class
together, then the address:

```text
	MOVL	#17694720,COUNT.$D1(FP)	; the descriptor's length, 0, type, and class
	MOVW	@COUNT.PATH(AP),COUNT.$D1(FP)
	MOVL	COUNT.PATH(AP),R0
	MOVAB	@4(R0),COUNT.$D1+4(FP)
```

The same applies to everything that FTNRTL receives by address:

- The block of a NAMELIST group is built in the frame by each statement
  that uses it (`namelistCell` in `ir/lowerio.go`).
- An associated variable (`ASSOCIATEVARIABLE=`) in the frame causes a
  warning, ASSOCFRAME, because FTNRTL keeps the address beyond the
  statement, and possibly beyond the routine's return.

### Code that runs in another routine's frame

A variable format expression is a routine that FTNRTL calls in the middle
of a statement (section 14, "Variable format expressions: callbacks from
FTNRTL"), so FP there belongs to the expression's routine, not to the
activation that performs the I/O. FTNRTL records the FP of the routine that
began the statement and passes it as a third argument. The expression's code
loads it into R11, and reaches every frame cell as a displacement from R11
rather than from FP (`routineGen.frameBase`).

That was also a fix for AUTOMATIC. Its old `$FP` cell, a static copy of the
frame pointer, became wrong as soon as an AST performed I/O in the same
routine. The price is one register: a routine with format expressions and a
frame saves R11, and has one register cell fewer.

### Optimizer assumptions

`effects.go` (section 16) reports what a call may change: a local whose
address is taken, COMMON, or a dummy. Other locals survive calls, because
section 6.2 of the manual forbids recursion. A recursive unit breaks that
rule for its *static* locals only: a SAVE'd variable can be changed by the
recursive call. Its frame locals are safe in a way that an ordinary unit's
locals are not, because no other activation can name them.
`ChangedByCall` is the one place that answers the question, and every pass
that asks it uses that function.

Almost every pass, that is. The register allocator had repeated the
argument of section 6.2 by hand. It held a local in a register across a
loop that contained a call, unless the local was a dummy, in COMMON, or
address-taken. A recursive routine's SAVE'd counter, held in R6 while the
loop called the routine again, lost what the deeper activations added. The
lesson is that of section 16 again: an assumption about the language should
live in one function, so that a change to the language changes one answer.

The frame also gave the optimizer something. A frame variable is undefined
at each call (the rule of the standard, and what a stack does), so a store
to one that nothing reads before RETURN can be removed. A store to a static
variable cannot, because the next call might read it. That is why some
programs execute fewer instructions when compiled `/RECURSIVE`.

### FTNRTL changes

FTNRTL had kept its statements on a stack of contexts from the start
(section 14), so a statement inside a function inside a statement, to any
depth, needed no change. Two things did:

- **The format cache.** The first use of a FORMAT statement parsed it
  directly into its `$FCn` cell. An AST whose statement used the same
  FORMAT, arriving between the main line's test of the empty cell and its
  store, parsed it too, and one copy was lost. Now the parse goes to the
  statement's context, and moves to the cell, with ASTs held off, only if
  the cell is still empty. A timer cannot find a window two instructions
  wide, so `testdata/rtl89/fmtrace.for` traces itself and declares an AST at
  each instruction of the first use in turn (the method described in
  section 15, "ASTs: every instruction is a boundary").
- **Unwinding.** A handler may unwind out of a statement, leaving its
  context on the stack, and FTNRTL drops a context when its frame is gone.
  A recursive routine that is called again after the unwind may receive the
  very same frames, so a new statement from deeper than the abandoned one
  can look like it. Nothing in the frames distinguishes the two, so this
  remains a known difference. A test (`gone89.for`) records it, so that the
  change is noticed if the behavior changes.

### Debugger frame scoping

With one copy of each variable, a name was an address. With many copies, it
is an address in a frame, and the debugger needs to know which frame. SET
SCOPE, `n\NAME`, and `ROUTINE n\NAME` were taken from the VMS debugger
manual and from a probe on VMS 7.1 (`testdata/dbg89`). Their core is
`RegistersAt` in `machine/scope.go`:

- The PC, FP, and AP of level k are what the frame of level k-1 saved.
- R2 to R11 come from the nearest frame inside level k whose entry mask
  saved them, or otherwise from the live register.

The frame variables of FORTRAN are then displacements from that level's FP.

### Testing programs that cannot be compared

Every program in `testdata/fortran` is also compiled `/RECURSIVE`, in both
optimizer modes, and must print its `.out` (`recursiveModes`), as must
DUNGEON. Six programs cannot:

- two print addresses
- one is the activation of an AST working as it should
- three read a local or function value that the previous call left. That
  value is undefined, and what the stack holds differs between optimizer
  modes.

They are listed with their reasons (`recursiveDifferences`), and that list
is the honest form of the test. A program that reads an undefined value
cannot be held to "prints the right output", only to "is known to read
one".

The recursive programs themselves were worked out by hand before they ran,
and then given to two witnesses:

- gfortran agreed on every line except an IEEE `-0.0`. It rejected the
  name of a function used as a call without `RESULT`, which govax accepts by
  the author's choice.
- The VMS 7.1 MACRO and LINK built the MACRO file of every program and ran
  it (the fifth round of `testdata/ftn86`). That round also found a bug far
  from FORTRAN, in the growth of the index file in ods2: a volume with half
  again as many files was the first to need an index file extension header.

## 24. Fortran 90: two source forms and a bigger alphabet (Phase 99)

Fortran 90 is a large language, and govax added it one part at a time, one
phase per part, in sections 24 to 35 (`docs/planning/PHASE-99 - Fortran
90.md` lays out the program). The first part changes nothing that a program
can compute. It teaches the front of the compiler to *read* Fortran 90: a
second source form, new tokens, and about thirty new statements, each
recognized and then rejected by name. That is less modest than it sounds.
The two front passes, `source` and `lex`, are where the oddities of FORTRAN
live (sections 4 and 5), and Fortran 90 changes the oddest of them: blanks.

### One compiler and one qualifier

A Fortran 90 compiler could have been a second compiler. It is not, for the
reason that most of the language's users had: their programs were mixtures,
with old routines called from new ones and an `INCLUDE` file shared by
both. So Fortran 90 joins VAX FORTRAN in one grammar, and the question
becomes where the two languages read the same text differently. There are
only a few such places:

- `"17`, an octal integer in VAX FORTRAN, and a character constant in
  Fortran 90
- `TYPE name`, an output statement in VAX FORTRAN, and a derived type in
  Fortran 90
- the new intrinsic names, which an old program may use for its own
  routines

One qualifier, `/F90`, settles all of them, with a default that depends on
the source form. Everything else that Fortran 90 adds was a syntax error in
VAX FORTRAN, so it can always be read.

"Nothing old changes" is a promise that is easy to break by accident, so it
is a test. `TestNoF90Unchanged` (`internal/fortran/nof90_test.go`) compiles
every fixed-form source in the repository, and DUNGEON where it is present,
three ways, and checks each MACRO file and its messages against a SHA-256
digest taken before the work began. Every subtask runs it, and it takes a
second and a half.

### Free form in the source pass

The reader of section 4 answers the question "where does a statement start
and end?" by columns. Free form (section 3.3.1 of the standard) answers it
by characters:

- `!` starts a comment.
- `;` ends a statement.
- `&` at the end of a line continues the statement.

All three mean something else inside a character constant, so the reader
must know, at each character, whether it is inside one, across lines.
Fixed form already had that question, for `!` comments, and its answer was a
function that read a whole field at once. Free form needed the answer one
character at a time, so that function became a scanner, `commentScanner`,
with `feed` to move past one character and `outside` to ask where it is. The
old function is now a loop over them, and it gave the same answers.
`readFree` in `source/free.go` reads each line in segments ended by a
comment, a `;`, an `&`, or the end of the line, feeding the scanner as it
goes.

One rule for continuation decides what the next pass sees:

- If the next line starts with `&`, the statement continues immediately
  after it, so a token may be split (`INTE&` and then `&GER`).
- If not, the statement continues with the first character of the line,
  blanks included.

The reader joins the pieces into the statement's `Text` exactly so: blanks
where the lines had them, and none where an `&` joined two halves. So the
blanks in `Text` are the significant ones, and the lexer needs no separate
list of where they were. One case that the reader cannot judge is `AB&`
followed by `C` in column 1. The standard forbids splitting a token without
the second `&`, but nothing at this stage knows that `AB` and `C` were
meant as two tokens, and the text is `ABC`. gfortran, which has a tokenizer
at that point, rejects it.

### Significant blanks

Section 5 begins with FORTRAN's indifference to blanks: the lexer squeezes
them out before it classifies a statement, and `G O T O 10` is a GO TO.
Free form reverses that: a blank may not appear inside a name, and must
appear between two names. The tempting change, a second lexer for free
form, would have doubled the trickiest code in the compiler. Instead, the
lexer still squeezes, so classification is the same in both forms (`END DO`
and `ENDDO` squeeze to the same text), but it remembers where each blank
was (`squeezed.gap`). After tokenizing, `checkBlanks` compares those gaps
with the tokens:

- A gap inside a token is `BLANKINNAME`.
- Two words with no gap between them, such as `CALLSUB`, are `NEEDBLANK`.

The keyword of the statement is not a token, so `keywordBlanks` checks it
separately, against the standard's list of keywords that may be written as
two words (`GO TO`, `END DO`, `SELECT CASE`, and so on). Fixed form never
asks either question.

### New tokens

The new tokens of Fortran 90 are `::`, `=>`, `(/`, `/)`, `%`, and the
relational operators `==`, `/=`, `<`, `<=`, `>`, and `>=`. The
two-character tokens are entries in the tokenizer's table (`<`, `>`, and
`%` were single characters that it already knew):

```go
var operators = []string{
	"**", "//",
	"(/", "/)", "==", "/=", "<=", ">=", "::", "=>",
}
```

None of them means anything to VAX FORTRAN, so each one can be read
regardless of `/F90`. The parser reads `==` as `.EQ.`, and the rest as their
dotted equivalents, so a program using them compiled on the day they were
added. The tokens keep their own text, so a message shows what was written.
One smaller trap was in the `=` test that distinguishes an assignment from
everything else: an `=` inside `==` or `/=` does not make an assignment, or
`PRINT *, A == B` would be one.

Three additions needed more care, because VAX FORTRAN reads the same
characters:

- **Kind parameters**, `1.5_8` and `K_'TEXT'`, and **constants that start
  with a letter**, `Z'1F'`. Inside parentheses, an apostrophe after a name is
  the record separator of `READ (1'10)`. So `Z'1F'` there is a constant only
  if nothing but hexadecimal digits and an apostrophe follow. The source
  pass and the lexer share the one function that decides
  (`source.ApostropheStartsConstant`). Otherwise they could disagree about
  where a constant is, and therefore about where a `!` comment starts.
- **Defined operators**, such as `.CROSS.`, look like VAX FORTRAN record
  fields, `A.B.C`. Where no field can appear (at the start of an
  expression, or after an operator or a constant), the lexer makes the text
  an operator. After a name, it leaves the pieces separate, for the parser
  and the symbol table to settle once derived types arrive.
- **Quotation marks** start a character constant only under `/F90`.

### Statements recognized and rejected by name

Most of the new statements start with a keyword that no old statement
starts with, so they join the table of section 5 and are found in the same
way. A few need tests of their own (`lex/f90stmt.go`):

- A `::` at level 0 makes a statement a declaration, regardless of any `=`
  that it contains.
- `=>` with no comma before it is a pointer assignment.
- WHERE is distinguished in the same way as IF.
- `TYPE` has three readings.
- A name followed by a colon at the start is a construct name, which no VAX
  FORTRAN statement can begin with.

The parser reads each new statement only far enough to know what it is. It
hands sema an `ast.PendingStmt` that names the form (`What`: "the SELECT
CASE statement", "a kind parameter on a constant"), and `notimpl.go` in sema
reports it, once, where it appears. This is the advice of section 21, "name
what is not implemented", on a larger scale. The compiler's answer to every
Fortran 90 program is either code or a list of what is not compiled yet,
never a confusing error. Statements that contain others (CONTAINS, an
interface block, the definition of a derived type) gather what they contain
into the pending statement, so the procedures of a module are not mistaken
for the module's own declarations. One kind of statement compiles already,
because it needs nothing else: the named END, `END SUBROUTINE SHOW`, whose
name the parser checks against its unit.

### First programs, and the boundary with the run-time library

The Fortran 90 corpus, `testdata/fortran90`, starts with programs that are
FORTRAN-77 written in free form with Fortran 90 spellings. They run in every
mode that the old corpus runs (section 17), and gfortran is a witness again
(`PROGRAMS90` in `compare.py`, at `-std=f95`). Every expected output was
worked out by hand first. gfortran found one line in the corpus that was not
Fortran 90, a split token without its second `&`, which the reader described
above had accepted.

The first program found a gap at the edge of the compiler:
`FORMAT (1X, "N =", I3)`. The text of a FORMAT is not FORTRAN; it goes to
FTNRTL as written (section 14), and FTNRTL, like the VMS FORRTL, knows only
apostrophes. FTNRTL cannot be told about `/F90`, which is a property of the
source. So the compiler adjusts the text that it hands over:

- `format.Options.Quotes` reads the quotation marks for the compile-time
  check.
- `format.Apostrophes` rewrites each such constant between apostrophes,
  doubling its own apostrophes, before sema stores the text that FTNRTL
  receives.

FTNRTL is unchanged. A format supplied at run time, from a character
constant or a variable, cannot be adjusted at compile time, so it waited for
the I/O phase. The lesson: when a language has two halves compiled at
different times, each new rule has to be placed in one half, and sometimes
the compile-time half can translate the rule away.

## 25. Fortran 90: scopes, declarations, and kinds (Phase 100)

The second part of Fortran 90 is the way that it declares things: `::` and
attribute lists, values assigned with `=`, and a *kind* for every type. Most
of it restates, in new words, what VAX FORTRAN already expresses
(`REAL(KIND=8)` is `REAL*8`). So the work was mostly in sema, mapping new
forms onto old meanings, and in two new types that have no old meaning to
map onto.

### The scope chain, introduced early

The internal and module procedures of Fortran 90 see the names of their
host (host association, section 12.1.2.2.1 of the standard). They arrived
in Phase 103, but every name that sema reads goes through the table that
they change. So the table changed first, at a time when nothing else did and
every old test could show whether it had broken.

The per-unit map of section 7 became a `scope` (`sema/scope.go`), which
holds the following:

- its own names
- the list in which it keeps them (`Unit.Symbols`, whose order is the order
  of `$LOCAL`)
- its implicit rules
- a `host`

Three operations use it:

- `find` walks outward, and enters nothing.
- `enter` puts a new name in the nearest scope that keeps a list.
- `define` makes a name the scope's own, hiding the host's name.

A program unit's scope has no host yet. One thing did gain a host: a
statement function. Section 12 described how its dummy arguments were
swapped into the unit's table during its expression and out again. Now the
definition is a scope of its own whose host is the unit's scope, with each
dummy defined in it, and every other name found, or entered, in the unit.
The two halves of the swap were the kind of code that breaks when a third
thing touches the table; a scope has no such halves. COMMON blocks,
namelists, and structures stay with the unit: they are other classes of
names, and host association does not reach them.

### One table for attributes

A type statement with `::` may list attributes, as in
`REAL, DIMENSION(10), SAVE :: X`, and each attribute has an old statement
that did the same thing: `DIMENSION X(10)`, `SAVE X`. The parser reads the
list (`attrSpec` in `parse/f90.go`), and sema applies each attribute to each
entity *by running the code for its old statement* (`giveAttributes`).
DIMENSION goes through `dimension`, and SAVE, VOLATILE, AUTOMATIC, and STATIC
are read as one-name statements with the unit's other statements. So every
old check applies to the new form, and the meaning cannot drift: SAVE on a
dummy argument is SAVEDUMMY, however it is written.

What *is* new is the standard's list of which attributes may be combined
(the constraints in section 5.1 of the standard). It is a table,
`sema/attrtable.go`, with a row for each attribute, listing the set that it
excludes and its *fate* in this phase:

```go
attrSave:   {"SAVE", attrExternal | attrIntrinsic | attrIntent | attrOptional | attrAutomatic, attrCompiled},
attrIntent: {"INTENT", attrPointer, attrRecorded},
attrPointer: {"POINTER", attrAllocatable, attrNotYet},   // attrCompiled since Phase 107
attrPublic: {"PUBLIC", attrPrivate, attrModuleOnly},
```

A pair is excluded if either row names the other. The fate states whether
the attribute is:

- compiled
- recorded on the `Symbol` for a later phase (INTENT, OPTIONAL, and TARGET.
  A program written for Fortran 90 nearly always specifies INTENT, and
  rejecting it would reject nearly every program.)
- NOTIMPL
- allowed only in a module

The table still says "recorded" for those three attributes. Later phases
gave each one its meaning in code of its own (`sema/intent.go`,
`optional.go`, NOTTARGET in `pointer.go`, and `findTargets` in `opt`), which
reads what the table recorded. No row is NOTIMPL now. The attributes of a
name are gathered from wherever they were specified, old statements
included (`attrsOf`), but only a Fortran 90 form is checked against the
table, so a program written with old statements receives no new messages.

A value after `=` is handled by the DATA code, with two differences:

- One value fills a whole array (`broadcast`).
- It is checked as an assignment would be, not by the looser rules of DATA
  (INITTYPE).

Both differences are flags on the `dataSet` of section 8, not a second code
path. An initialized name receives the SAVE attribute (section 5.1 of the
standard), which matters only to the storage rule of section 23, and that
rule already kept initialized locals static.

### Kinds as byte counts

Fortran 90 leaves the numbering of kinds to the processor. govax adopts the
HP compiler's numbering: a kind is a size in bytes, so it names a `Type`
that the VAX FORTRAN lengths already name, `Type{Kind, Size}`, with the
kind as the size. The one complication is COMPLEX, whose kind is the size of
its *parts*, so `COMPLEX(8)` is `COMPLEX*16` (`Type.KindNumber` halves it).
`typeKinds` in `sema/kinds.go` lists the kinds that each keyword has, and
`kindType` converts a keyword and a kind into a type, or into the reason
that it cannot (NOSUCHKIND, or NOKIND for `DOUBLE PRECISION`, which already
names a size).

A kind is any constant integer expression, so it goes through the evaluator
of section 8, and a PARAMETER can name it:
`INTEGER, PARAMETER :: DP = SELECTED_REAL_KIND(12)`, followed by `REAL(DP)`
and `1.0_DP`. The parser had one ambiguity to settle. `IMPLICIT REAL (A-H)`
is VAX FORTRAN, with letters, and `IMPLICIT REAL(8) (A-H)` is Fortran 90,
with a kind and letters. `kindBeforeLetters` looks past the first
parenthesis: if another parenthesis follows the one that closes it, the
first one held a kind.

The kind of a constant changes how the constant is *read*, not only its
type. `1.1_8` is `1.1D0`, with the digits read at D precision (`realAs`,
separated from the reading of `1.1`), not `1.1` read as F and widened.
`kinds.f90` prints both, `1.100000023841858` and `1.100000000000000`, to
show the difference.

### Two types with no VAX FORTRAN equivalent

`INTEGER(1)` and `COMPLEX(16)` are the kinds that VAX FORTRAN lacks. They
taught opposite lessons.

**INTEGER(1)** needed almost nothing below sema. The IR already had a
`Byte` type (for `LOGICAL*1` and `BYTE`), and the suffix rule of codegen
(section 11) already wrote `ADDB3`, `CVTBW`, and `CMPB` for it. The work was
in the rules: where a byte ranks in a mixed expression (below `INTEGER*2`),
and what the intrinsic functions do with one. The intrinsic table (Table D-3,
section 11) has no byte rows, and adding a row to every generic function
would have been a large, error-prone edit. Instead, `selectForm` maps a byte
argument to the `INTEGER*2` row, and `byteResult` converts the result back
when every `INTEGER*2` row of that function returns an `INTEGER*2`. So `ABS`
and `MOD` of bytes are bytes, and `INT` of a byte is the default integer.
List-directed output in FTNRTL was the one place below sema that rejected
the type, and it now writes it as it writes a `BYTE`.

**COMPLEX(16)** needed a type that the IR had never had. Its parts are H
values, which the VAX handles, but the whole value is 32 bytes, and no
instruction moves 32 bytes. So the IR's `Hexa` is a type that is only
addressed:

- Lowering moves one as two octawords (`moveHexa`).
- `ir.Check` rejects a `Load` or an `Assign` of one, so a later change
  cannot create an instruction that does not exist.

Sums, products, and comparisons are performed on the parts, as section 11
does for COMPLEX\*16. The quotient is a new FTNRTL routine, `FTN$DIVCH`,
because neither the OTS$ routines nor MTHRTL have an H complex quotient. And
as with the F products of section 11, the constant folder must compute what
the code would: `vaxfloat.ComplexDivSteps` performs the steps of
`FTN$DIVCH` in the same order, each rounded to H, so a folded
`(1.0_16, 0.0) / 3` equals the value computed at run time, to the bit.

### Inquiry functions answered at compile time

`HUGE(X)`, `EPSILON(X)`, `DIGITS(X)`, and the rest of section 13.7.1 of the
standard ask about the *type* of `X`, never its value. So sema answers them
(`sema/inquiry.go`), and the code holds a constant. The answers come from
the models of the VAX formats, in `vaxfloat/model.go` beside the formats
themselves (24 bits and exponents from -127 to 127 for F, and so on). The
survey in the phase doc computed the table by hand first, and `TestModel`
checks the code against it. Because only the type matters, an argument is
analyzed for its type alone (`inquiryArgType`). `HUGE(N)` must not enter
`N` as a variable, or `$LOCAL` would gain a cell just because a program
asked a question.

`SELECTED_REAL_KIND(P, R)` is the one place where the VAX arithmetic shows
through. D_floating has 56 bits of precision but only the exponent range of
F, so a range above 38 needs H. The common idiom
`SELECTED_REAL_KIND(15, 307)`, which means "double" on an IEEE machine,
returns 16 here unless the program is compiled `/G_FLOATING`. That is
correct, because the program asked for a range that D cannot hold, but it
is slow, and the manual says so. gfortran disagrees, of course, and
`compare.py` lists the lines where it does.

`SELECTED_REAL_KIND(R=40)` brought keyword arguments. The intrinsic table
gained two optional columns: the class of a function and the names of its
dummy arguments (with `?` after an optional one). `intrinsicSlots` in
`sema/intrinsickeys.go` puts the arguments of a reference in the order of
the dummies, by section 12.4.1 of the standard, before a row is chosen.
`KIND=` is removed there too, and `resultKind` converts the result:
`INT(X, KIND=2)` is the row for `INT` followed by a conversion. Only the
functions whose rows named their dummies accepted keywords in this phase.
The rest waited for Phase 108 (section 33), and a program's own procedures
waited for the interfaces of Phase 103 (section 28).

### Findings from the test programs

The corpus gained a program for each part (`declare`, `kinds`, `bytes`,
`inquire`, `cplx16`), and two programs that use the whole phase:

- `forms.f90` writes every declaration form, Fortran 90 beside VAX FORTRAN,
  in one program: `REAL(8) :: X*4`, IMPLICIT with kinds, `/clist/` beside
  `=`, and COMMON and EQUIVALENCE of names declared with `::`.
- `precise.f90` is the other side: a program that names no size at all. It
  asks `SELECTED_REAL_KIND(P=12)` for its precision, and so prints the same
  lines with the VAX D_floating format and with the IEEE double of gfortran.
  That is what kinds are *for*, and the witness agrees, with no listed
  difference.

`TestNoF90Unchanged` (section 24) ran at every subtask, and held: every
fixed-form program in the repository compiles to the same bytes as before
the phase. That was easier than it sounds only because each new form
reached an old path (an attribute through its old statement, and a kind
through an old type) instead of a new path beside it.

## 26. Fortran 90: control constructs (Phase 101)

The third part of Fortran 90 is the way that a program specifies where
control goes: named constructs, a DO with no loop control, EXIT and CYCLE,
and SELECT CASE (section 8.1 of the standard). None of them needed anything
new below the IR. EXIT and CYCLE are jumps that a GO TO could already make,
and SELECT CASE is comparisons and branches, or the CASEL that section 12
wrote for the computed GO TO. The work was in sema, which has to know what
each statement belongs to, and in one lowering function, where SELECT CASE
chooses which code to write.

### Construct names on the stack

The stack of open constructs from section 12 (`construct` in
`sema/stmt.go`) held IF blocks and loops, and a closing statement found its
opening statement by searching down the stack. A construct name is one more
field on each entry, set when the construct is opened (`nameConstruct` in
`sema/constructs.go`), and every statement that may repeat the name checks
it there (`checkName`):

- An END DO that names nothing, when its DO was named, is MISSINGNAME.
- An END DO that names a different construct is WRONGNAME.

Each message describes one mistake. The survey had proposed one message for
both, which would have had to explain two mistakes at once.

The rule that a construct name cannot also be the name of a variable
(section 14.1.2 of the standard) is checked at the *end* of the unit, not
where the name appears (`checkConstructNames`). A name used later as a
variable, as in `OUTER = 1` after `OUTER: DO`, becomes a variable only once
that statement is read, so a check at the construct would miss it. By the
end of the unit, the symbol table holds every variable, PARAMETER, statement
function, and procedure that the unit mentions, and one walk over the
construct names finds every conflict.

SELECT CASE is a third kind of construct on the same stack, and the
matching code of section 12 became one function (`match`):

- ELSE IF, ELSE, and END IF look for the innermost IF construct.
- CASE and END SELECT look for the innermost CASE construct.
- Anything still open inside it is DONEST, and is closed.

A `sema.Case` embeds an `Arm`, the type that the blocks of an IF already
were. So everything that walks the blocks of an IF (adding a statement, or
giving a label its path for the jump checks of section 12) walks those of a
CASE without knowing the difference.

### EXIT and CYCLE: the target loop, decided once

The standard specifies which loop an EXIT belongs to: the innermost DO
around it, or the one that it names. That is a question about the stack at
the moment the statement is read, so sema answers it (`loopExit`) and records
the answer. A `sema.LoopExit` points at the `Do` or `DoWhile` that it exits
or continues.

- A name that is not open around the statement is NOLOOPNAME.
- A name that is open, but belongs to an IF or SELECT CASE construct, is
  NOTALOOP.

Nothing below sema examines the names again.

A DO with no loop control is a `sema.DoWhile` whose condition is nil. That
is not a shortcut: the standard *defines* DO WHILE as a DO with no control
whose body starts with `IF (.NOT. e) EXIT`. So the two are one construct in
sema, and `doWhile` in the IR writes the test only if there is one.

### Jump targets in the IR

The IR keeps a stack of the loops that it is lowering (`ir/lowerloops.go`),
each with two blocks:

- *exit*, the block after the loop
- *next*, where the next iteration begins

EXIT jumps to the first and CYCLE to the second, found by looking for the
loop of the `LoopExit` on the stack.

*Next* differs by kind of loop:

- For a DO WHILE, it is the test.
- For a DO with no control, it is the first block of the body.
- For a counted DO, it is the step code (the variable incremented, the count
  decremented, and the branch back). Section 12 put that code at the end of
  the last block of the body, so there is no block to jump to. A CYCLE
  creates one, and `endPass` lays it out when the body is complete, so that
  the step code lands in it.

The first two blocks exist anyway. A loop with no CYCLE is lowered exactly
as before, block for block; `TestNoF90Unchanged` and every golden IR dump
depend on that. If the loop ends at a labeled END DO, the block for that
statement already exists, because a GO TO to it means "continue with the
next iteration", and CYCLE uses it.

The count lives in a cell (the `$Cn` of section 12), not recomputed from the
variable, so a CYCLE can neither lose an iteration nor add one. And because
these are ordinary jumps, the optimizer needed no change. The survey listed
three shapes of concern, and `testdata/fortran90/loops.f90` tests each one:

- A named EXIT out of two counted loops, whose variables the allocator put
  in R6 and R9, leaves through a block of its own that stores both back
  (the loop exit edges of section 16):

```text
	CMPL	(R7)[R6],#43            ; if (grid(i, j) == 43) exit search
	BNEQ	LOOPS.$8
	BRW	LOOPS.$7
	...
LOOPS.$7:				; leaving the loop
	MOVL	R6,LOOPS.I
	MOVL	R9,LOOPS.J
	BRW	LOOPS.$11
```

- A CYCLE in a loop that `DoLimits` closes with AOBLEQ is a branch to the
  AOBLEQ.
- Example 7 of the standard, a CYCLE in a DO whose terminal statement is a
  CALL, skips the CALL as the standard requires, because the CALL is in the
  body and the step code comes after it.

### SELECT CASE in sema: the overlap check

The values of a CASE construct are constants, so sema can check the rule
that matters most: no value of the expression may match two cases. Each
range becomes a `caseSpan`:

- For an INTEGER expression, it is an interval of int64 values, with an open
  end set to the limit of the *expression's* kind. So `CASE (100:)` on an
  `INTEGER(1)` is `[100, 127]`.
- For CHARACTER, the span keeps the two constants, compared as a CHARACTER
  relation compares them (padded with blanks, in ASCII, which is the order
  that CMPC uses at run time).
- A LOGICAL value is its truth value.

Every range is checked against every range before it, and an overlap is
CASEOVERLAP, naming the line of the other case. That is quadratic, but a
construct has only a handful of cases, and an error should name *which*
earlier case it collides with.

The same clipping finds the ranges that can never match: `CASE (9:1)`, or
`CASE (300)` on an `INTEGER(1)`. These are legal Fortran, so they cause a
warning, CASENEVER, and overlap nothing.

Two of the type rules are choices that the author made (answers 1 and 2 in
the phase doc):

- INTEGER values of a kind other than the expression's are accepted and
  compared by value, as the 1991 standard and gfortran allow.
- A `BYTE` selector, which VAX FORTRAN uses as a small integer, is
  `LOGICAL*1`, and so LOGICAL by the standard's rule. Selecting it by
  number is CASEBYTE, whose text recommends declaring it `INTEGER(1)`, the
  type that section 25 added for exactly this purpose.

### SELECT CASE code: three forms, one decision

Because no two ranges overlap, the order in which the dispatch tests them
changes only how fast it finds the match, never which match it finds.
`ir/lowerselect.go` uses that freedom. The code for the SELECT CASE
statement is the whole dispatch, and the block of each case follows in the
order written, ending with a jump past END SELECT, as the blocks of an IF
end.

A LOGICAL construct is one Branch. An INTEGER construct first widens its
value to a longword, so that the comparisons are CMPL instructions
regardless of the kind. Then one function, `caseForm`, chooses among three
forms from two numbers: *tests*, the number of comparisons that a chain would
make (one per value, and one per end of a range), and *span*, the number of
values between the lowest and the highest bounded ends.

- **A table** when tests ≥ 4 and span ≤ 4 × tests. CASEL takes the same
  time for every value, and its table costs a word per value. A chain costs
  about 6 bytes per comparison, and on average runs through half of them.
  Four slots per test keeps the table about as small as the chain that it
  replaces. TABLE16 in `cases.f90` has four tests over 16 values:

  ```text
  ;  103    select case (i)
  	CASEL	@TABLE16.I(AP),#1,#15
  TABLE16.$1:
  	.WORD	TABLE16.$2-TABLE16.$1        ; 1
  	.WORD	TABLE16.$3-TABLE16.$1        ; 2: DEFAULT
  	.WORD	TABLE16.$3-TABLE16.$1        ; 3
  	.WORD	TABLE16.$4-TABLE16.$1        ; 4 and 5, the range
  	.WORD	TABLE16.$4-TABLE16.$1
  	...
  	.WORD	TABLE16.$5-TABLE16.$1        ; 16
  	BRW	TABLE16.$3                   ; out of the table: DEFAULT
  ```

  The second operand of CASEL is the lowest value in the table, which the
  computed GO TO of section 12 always had as 1; the IR's `Switch` gained a
  `Base` field for it. `CHAIN17`, the same cases over 17 values, is one
  value too sparse, and is a chain.
- **A binary search** when there are at least eight tests. The ranges are
  sorted, and the search splits on the low end of the middle range,
  carrying down what each comparison proved, so that a leaf tests only the
  ends that this knowledge has not settled. In SEARCH8 (100, 200, ... 800),
  every value takes four comparisons, where a chain takes up to eight:

  ```text
  	CMPL	@SEARCH8.I(AP),#500          ; below 500?
  	BLSS	SEARCH8.$2
  	...
  SEARCH8.$5:                         ; known: 200 <= I < 300
  	CMPL	@SEARCH8.I(AP),#200          ; so only I = 200 is left to test
  ```
- **A chain** otherwise, in the order in which the cases are written,
  because a programmer may well put the most common case first. A range
  with both ends is one Branch on an `.AND.`.

Open ranges (`:-10`, `50:`) lie entirely beyond the bounded ones, because
nothing overlaps. So they are tested before a table or a search, and the
out-of-range exit of the table goes to them. Clipping to the kind helps here
too: on an `INTEGER(2)`, `-32768:-1` is one comparison, because nothing is
below -32768.

CHARACTER has no table form (text has no index), so it is a chain or, from
eight tests up, a search of `CharCmp` statements. Section 11 stated that a
`CharCmp` may appear only as the condition of a branch, where no register is
held, and a dispatch is exactly that. The selector is compared in place when
its place is fixed (a variable, or a constant substring). Otherwise, its
address and length are stored in two temporaries once, and each comparison
reaches it through `Mem.Ptr`, as a passed-length dummy is reached.

One case needed more thought. A selector that is a dynamic string (the class
D of section 11, such as `S // 'x'` with `S` a passed-length dummy) must be
freed after the comparisons and before the block of any case runs, because
a block may jump anywhere. So each match stores the number of its case in a
temporary and goes to one block, which frees the string and continues with
a `Switch` on the number.

A constant selector (a PARAMETER, for example) is decided at compile time,
as a jump to its case.

### Findings from the test programs

Four programs in `testdata/fortran90` cover the phase. Each was worked out
by hand and run in all eight modes:

- `tokens.f90`, a tokenizer whose character classes are a twenty-test
  search
- `loops.f90`
- `cases.f90`, which tests each threshold of `caseForm` from both sides
- `examples.f90`, the standard's own examples from section 8.1, in its
  capitals, made to run

gfortran printed the same lines for all four.

The examples found the one bug, and it was not in a construct.
`WRITE (3, '("QED")')`, the standard's example of a named IF, specifies its
format as a character constant that contains `"…"`. Section 24 had made the
compiler pass the quoted strings of a FORMAT *statement* to FTNRTL between
apostrophes, because FTNRTL, like the VMS FORRTL, reads only apostrophes.
But a format in a character constant is just a value to the compiler,
passed to FTNRTL at run time, and FTNRTL rejected it. Under `/F90`, sema now
rewrites such a constant in the same way (`constantFormat` in `io.go`). A
format in a *variable* is still passed unchanged, and is for the run-time
library to read. Making FTNRTL accept `"` would also change what VAX FORTRAN
programs receive, and the rule since section 24 is that they receive nothing
new.

The END IF rule changed under both settings. VAX FORTRAN let a GO TO reach
an END IF only from the last block of the IF. Fortran 90 allows any block,
and outside the construct. Because the change only accepts programs that
were previously rejected, `/NOF90` adopts it too.

## 27. Fortran 90: arrays as values (Phase 102)

Fortran 90 lets a whole array, or a regular piece of one, appear wherever a
scalar could appear in an expression or an assignment: `A = B + 2.0 * C`,
`A(2:N) = A(1:N-1)`, `L = A > 0`. The standard defines such a statement
element by element, but *as if* the whole right side were computed before
any element of the target changed (section 7.5.1.5 of the standard). The VAX
has no vector instructions, so this part of the compiler is a translation:
every array statement becomes loops of scalar statements, which the passes
of the earlier sections already compile. That translation is called a
*scalarizer*. Nothing below the IR changed. The optimizer handled the loops
as it handles those of a DO, and FTNRTL gained one routine, a message for
`/CHECK`.

This section follows one statement through the passes:

```fortran
      SUBROUTINE SHIFT(N)
      COMMON /V/ A(100), B(100)
      A(2:N) = A(1:N-1) + B(2:N)
      END
```

### One form in the parser, two meanings in sema

`X(1:3)` is a *substring* if X is a CHARACTER scalar, and a *section* if X
is an array. The parser cannot tell which, because it does not know what X
is. So it reads every parenthesized list after a name as an `ast.Apply`
whose items may be `ast.Triplet` nodes (a lower bound, an upper bound, and a
stride, any of which may be omitted). Sema decides (`substringForm` in
`sections.go`):

- One triplet without a stride, after a name that is not an array, becomes
  the `ast.Substring` that the parser used to build, so every older pass
  still sees what it always saw.
- A second list after an element or section (`C(I)(1:3)`, `B(:, J)(2:3)`)
  is always a substring.

The digests of `TestNoF90Unchanged` show that old programs compile to the
same MACRO as before.

`(/ 1, 2, (I, I = 3, 10) /)`, an *array constructor*, is a primary of its
own (`ast.ArrayConstructor`). Its implied-DO lists use the node that I/O
lists and DATA already had.

### Shape as a property of the expression

Every expression now has a *shape*: its rank, and an extent for each
dimension. A scalar has no shape, and conforms with anything. Decision 5 of
the Fortran 90 plan had put the rank in the type. However, `sema.Type` is
compared with `==` in hundreds of places that care only about the element
type, such as comparing the type of a dummy with that of an actual argument,
or deciding whether a conversion is needed. It also becomes the IR type,
which is a map key. A REAL array and a REAL scalar would have stopped being
equal everywhere. So `Type()` stays the type of the element, and the shape
is a separate field beside it (`exprBase.S`, a `Shape`, in `shape.go`).

An extent is either `Known`, with its size, or `Of` some array or section
and one of its dimensions, to be computed when the statement runs. The
extent of a section is the trip count of a DO loop,
`MAX((u - l + s) / s, 0)`. Two shapes conform if their ranks are equal and
no two known extents differ (`conform`). Where both extents are known and
differ, the compiler reports an error, NOTCONFORM, that names both shapes,
in the form `(10, :)`. Where an extent is not known, the check waits for
`/CHECK=BOUNDS` at run time.

Arrays may appear only in some places, and sema keeps them out of the
others by having two ways to analyze an expression:

- `value` is the scalar context: a subscript, a DO bound, the condition of
  an IF, a unit number. An array there is NOTSCALAR ("an array where a
  scalar is required").
- `arrayValue` is the other context. It is used only where the standard
  allows an array: the sides of an assignment, the operands of an elemental
  operation, the arguments of an intrinsic function, the items of an I/O
  list, a WHERE mask, the values of a constructor, and a vector subscript.

The sema dump of our statement shows the section, the shape, and the result
of the overlap test that comes next:

```text
3           A[2:N:1] = (+:R A[1:(-:I N 1):1] B[2:N:1])  [down in 1]
```

### Overlap between the target and the value

A scalarizer that simply runs `A(k+1) = A(k) + B(k+1)` for k = 1, 2, ... is
wrong. Each iteration reads the element that the previous iteration just
wrote, so A(1) is copied all the way to A(N). The standard's "as if before"
rule means that the second iteration must read the *old* A(2).
`sema/overlap.go` decides how the target relates to each array that the
value reads and that might share its storage (`mayShare`). It compares them
one subscript at a time, as `slot` values: either a fixed subscript, or the
start and stride of a triplet. There are four possible answers:

- **Apart.** The two never meet, for one of the following reasons:
  - Their storage differs: different names that no COMMON or EQUIVALENCE
    joins, or two dummy arguments, by the rule that the optimizer already
    relies on.
  - A fixed subscript differs by a constant (`A(:, 1) = A(:, 2)`).
  - The starts differ by a constant that is not a multiple of the stride
    (`A(2:20:2) = A(1:19:2)`).
- **The same element** at every index: the same fixed subscripts, and the
  same triplet starts and strides (`A(1:N) = A(1:N) + 1`). Each iteration
  reads only what it is about to write itself.
- **Ordered.** The starts differ by a constant multiple of a constant
  stride. The element read at index k is the one written at k + q. If the
  loop over that dimension runs upward when q is positive and downward when
  it is negative, every element is read before it is written. Our statement
  reads `A(1:N-1)` while writing `A(2:N)`. `difference` sees `N-1` and `N`
  as one expression plus different constants, so q is -1, and the answer is
  **down in 1**.
- **Unknown**: anything else, such as a reversal (`A(10:1:-1) = A`), a row
  assigned to a column, an EQUIVALENCE that shifts one array along another,
  or two leaves that require opposite directions in one loop
  (`A(2:9) = A(1:8) + A(3:10)`). The value then goes into a temporary
  first.

Two fixed subscripts whose difference is *not* known, such as `A(I, K:N)`
against `A(K, K:N)`, were "unknown" until this phase's programs showed what
that costs (see below). Both subscripts are computed once, before the loops.
When the program runs, they are either equal, so that dimension is the same
element, or different, so the two never meet. Neither answer requires
anything of the loops, so `relate` treats them as equal and lets the other
dimensions decide. `TestArrayOrder` has a case for each answer.

The result is an `ArrayOrder` on the assignment: either a direction for each
loop, or `Temporary` and the extents of the temporary. One more case
matters. A scalar that the loops would compute at every element, if it reads
the target (`A = A / A(10)`), is instead computed once before them
(`ArrayOrder.Hoisted`). A(10) changes during the loops, and the standard
requires its old value throughout.

### The scalarizer

`ir/lowerarray.go` lowers an array assignment as a *nest* of counted loops,
one for each dimension of the target. The loop for the leftmost dimension is
innermost, so memory is walked in array element order. Each loop runs an
index k from 1 to the extent of its dimension by 1, or down from the extent
if the `ArrayOrder` requires it. Every array in the statement, called a
*leaf* (a whole array, a section, a constant, or a constructor), then answers
one question: "what is your element at the indexes k?"

The answer is built in sema's terms, not the IR's, and that choice is what
made the scalarizer small. The indexes of the loops are `sema.Symbol` values
that lowering creates itself (`sema.NewSymbol`), bound to IR cells in
`lowerer.bound`, the mechanism that statement functions already used
(section 12). The element of a section is then an ordinary `sema.Elem` whose
subscripts are expressions of those symbols. The element of an elemental
operation is the operation on the elements of its operands
(`sema.Scalarize`, which copies each node without its shape). As a result,
the element of an adjustable array, a CHARACTER element with its substring,
a COMPLEX product, or a comparison stored in a LOGICAL is lowered by the
same code that lowers it anywhere else. `countedLoop`, the DO of section 12,
needed no new form either.

Before the loops, `prepare` converts the subscripts of each leaf into a
*normalized* form. The subscript of dimension d at index k is
`k * stride + base`, where `base = lower - stride`, and every part that is
not a constant goes to a temporary once. The extents of the loops come from
the shape of the target where it knows them, otherwise from the shape of the
value, and otherwise they are computed: the trip count of a triplet, never
below 0 (`atLeastZero`). A scalar in the value that is not cheap to
recompute is also computed before the loops (`hoist`). (`sema.Inline`
defines cheap: a constant, a variable, or an element with constant
subscripts.) A function is then called once, and the standard's "before any
element is defined" rule holds for it as well. This is the IR for our
statement, with its loop counting down:

```text
  assign $T1 = @N
  assign $T2 = sub.L(@N, 1)
  assign $T3 = @N
  assign $T4 = sub.L($T1, 1)
  branch lt.L($T4, 0) B2 B3
B2:
  assign $T4 = 0
  jump B3
B3:
  assign $C1 = $T4
  assign $I1 = $T4
  branch le.L($C1, 0) B5 B4
B4:  ; array (line 3), dimension 1's body
  assign A[$I1] = add.F(A-4[$I1], B[$I1])
  assign $I1 = sub.L($I1, 1)
  assign $C1 = sub.L($C1, 1)
  branch gt.L($C1, 0) B4 B5
```

Note the following points:

- The extent of the loop is N - 1, at least 0, in `$T4`.
- `$I1` is the index (an `IndexCell`, `$In`, pooled per statement as
  temporaries are), and `$C1` is the iteration count, as a DO keeps it.
- The subscripts of the three leaves, k + 1, k, and k + 1, are each folded
  into a displacement on one index. `A[$I1]` is A(k+1), because the
  displacement of A already allows for its lower bound. `A-4[$I1]` is A(k),
  and `B[$I1]` is B(k+1).
- `$T2` and `$T3`, the upper bounds of the triplets, are computed but never
  read, because nothing needed them. Dead-code elimination removes them
  under `/OPTIMIZE`.

The MACRO produced under `/NOOPTIMIZE` is the IR, one instruction at a
time:

```text
SHIFT.$5:				; array (line 3), dimension 1's body
	MOVL	SHIFT.$I1,R0
	MOVL	SHIFT.$I1,R1
	MOVL	SHIFT.$I1,R2
	ADDF3	SHIFT.A-4[R0],SHIFT.B[R1],SHIFT.A[R2]
	DECL	SHIFT.$I1
	DECL	SHIFT.$C1		; one pass fewer
	BLEQ	SHIFT.$6
	BRW	SHIFT.$5
```

Because the loop is a `CountedLoop` with a longword index and a constant
step, everything that section 16 does to a DO applies. The index goes in a
register, the count and the index turn out to be the same value running
down to 1, and `DoLimits` closes the loop with SOBGTR. One instruction per
element remains:

```text
	MOVL	@SHIFT.N(AP),SHIFT.$T1
	SUBL3	#1,SHIFT.$T1,R6
	BGEQ	SHIFT.$1
	CLRL	R6
SHIFT.$1:
	CMPL	R6,#1
	BLSS	SHIFT.$3
SHIFT.$5:				; array (line 3), dimension 1's body
	ADDF3	SHIFT.A-4[R6],SHIFT.B[R6],SHIFT.A[R6]
	SOBGTR	R6,SHIFT.$5
```

### Temporaries

When the overlap test answers "unknown", `arrayTemp` creates an array cell
(`ArrayTempCell`, `$Wn`, a work array) of the shape of the assignment, and
the statement becomes two nests: the value into the temporary, and then the
temporary into the target. Each nest is an ordinary nest, with its own
`/CHECK` checks. `A(10:1:-1) = A(1:10)` becomes:

```text
B14:  ; array (line 6), dimension 1's body
  assign $A1-4[$I1] = A-4[$I1]
  ...
B16:  ; array (line 6), dimension 1's body
  assign A+40[mul.L($I2, -1)] = $A1-4[$I2]
```

A temporary follows the rule of `Routine.NewCell`, as every compiler cell
does. It is in `$LOCAL` in an ordinary routine, and in the frame in a
recursive one, where each activation needs its own copy. Its size must be
known at compile time. `X(1:N) = X(N:1:-1)` would need a temporary of N
elements, and was NOTIMPL, naming Phase 104, because this phase left
temporaries of run-time size and descriptors alone. That limit, the size of
a temporary and not of a shape, was the real boundary of the phase.
Adjustable arrays and sections whose extents are known only at run time
compile freely, as long as nothing has to be copied.

### Array functions: before the loops or at each element

Most of the Fortran 90 array functions fit the element question too, each in
its own way (`sema/arrayfuncs.go`, `ir/lowerarrayfunc.go`):

- **One element at a time.** An elemental intrinsic (`SQRT(A)`,
  `MAX(A, 0.0)`) is the function applied to the elements of its arguments.
  The rows of Table D-3 are now class E, except for LEN, SIZEOF, and
  NWORKERS. An MTHRTL routine is called once per element, and a scalar
  argument is hoisted. MERGE is a row too: FSOURCE goes in a temporary and
  is replaced by TSOURCE where MASK holds. TRANSPOSE is the element of its
  argument with two loops swapped, and copies nothing.
- **A small loop at each element.** A reduction with `DIM=`
  (`SUM(A, DIM=1)`) and an element of MATMUL are scalars. Each is computed
  by an inner nest of its own over the dimension being reduced, with the
  statement's indexes standing for the other dimensions (`ArrayFuncAt`). So
  `C = MATMUL(A, B)` is the textbook triple loop, with no temporary unless
  C is A or B.
- **Once, before the loops.** A reduction with no DIM= is a scalar, hoisted
  like any other. Its accumulator starts at the value for an empty array:

  | Function | Initial value |
  |---|---|
  | SUM | 0 |
  | PRODUCT | 1 |
  | MAXVAL | the most negative number (the VAX has no infinities) |
  | MINVAL | the most positive number |
  | ANY | false |
  | ALL | true |

  MAXLOC and MINLOC fill a small INTEGER temporary in one scan, counting
  each subscript from 1. The first extreme value wins, and the result is
  zeros when nothing is found. SHAPE, LBOUND, and UBOUND also fill a small
  temporary.

### Constant arrays and constructors

The constant evaluator (section 8) produced scalars, and now produces arrays
too: `sema.ArrayConst`, whose elements are `Const` values in array element
order (`constarray.go`). The following all fold: constructors of constants,
array PARAMETERs and their sections, elemental operations and intrinsics of
them, RESHAPE, and the inquiries of arrays with constant bounds. Each
element is computed by the scalar code, so a folded array has the bits that
the run-time code would have produced. RESHAPE is the only way to write a
PARAMETER of rank 2, so it was added in this phase for constants. An
`ArrayConst` that the loops read is a datum in `$PDATA`, written only if
something reads it.

A constructor whose values are not constant (`sema.Constructor`) is built
into a temporary before the loops, and the size of that temporary must
again be known. There is one exception (`ArrayOrder.Fill`). When the
constructor is the whole value of a rank-1 assignment and reads nothing of
the target, its values are stored directly into the target at a running
position, so its length may be anything:
`A(1:N) = (/ (I * I, I = 1, N) /)`. A constant vector subscript that
contains a value twice, in a target or an input list, is MANYONE. The
standard forbids assigning through it, and only a constant can be checked.

### WHERE

`WHERE (mask) A = expr` assigns only where the mask is true, and ELSEWHERE
assigns only where it is false. The standard computes the mask once, at the
WHERE, so an assignment in the construct that changes what the mask reads
must not change the mask. `sema/where.go` treats the construct as an IF
block (its arms, its labels, and INTOBLOCK for a jump into it). At END
WHERE, `maskInLoops` decides whether the loops of each assignment may
recompute the mask element by element. They may if both of the following
hold:

- No earlier assignment's target reads into the mask.
- The mask of each assignment relates to its target as its value does, by
  the overlap test.

The common `WHERE (A > 0) A = SQRT(A)` needs nothing more: the test of each
element is a compare and a branch in the assignment's own loop. Otherwise,
the mask is computed once into a temporary of its own type. A value that
must go through a temporary is masked in both of its nests, so `SQRT` is
never applied to an element that the mask excludes.

### I/O lists and run-time checks

The handling of arrays in I/O lists is as follows:

- An output item that is a section or an array expression becomes a loop
  of `FTN$IO_ITEM` calls in array element order (`ioItem`), with each value
  passed through a temporary, as for a scalar expression.
- An input section becomes a loop over the places of its elements.
- The values of a constructor become items in turn, and the constructor is
  never built.
- A whole array keeps its single class A descriptor (section 14), and since
  Phase 109 a section is one item with a class NCA descriptor (section 34).

The extents are computed when the list reaches the item, so
`READ *, N, A(1:N)` uses the N that was just read.

Under `/CHECK=BOUNDS`, the first and last subscripts of a section are
checked once, before the loops (`checkSubscripts`), not at every element.
The values of a vector subscript are checked where they are used. Every
extent that is not known at compile time is compared with the extents of the
loops (`checkShapes`), and a difference calls the new FTNRTL routine
`FTN$NOTCONFOR`, which signals `FOR$_NOTCONFOR`, "array shapes do not
conform". It is a govax condition of its own, FOR number 300, beyond the
numbers that VAX FORTRAN used.

### Findings from the test programs

Eleven programs in `testdata/fortran90` cover the phase. Each was worked
out by hand, run in all eight modes, and produces the same output on
gfortran. The last three are real programs:

- `matrix.f90`, Gaussian elimination with partial pivoting
- `stats.f90`, the reductions on a set of scores
- `smooth.f90`, image smoothing with WHERE

They found two bugs that the smaller programs, each written for one feature,
had not.

The first bug was in the CPU. The INTEGER MAXVAL in `stats.f90` printed
`***`. The accumulator starts at -2147483648, and `CMPL elem, acc` followed
by `BGTR` never branched. The govax CMP instruction had set N from the sign
of src1 - src2, which is the wrong answer whenever that subtraction
overflows: 3 - (-2147483648) is negative in a longword. The architecture
specifies N ← src1 LSS src2, a signed comparison. The C emulator had the
same rule, and no program had yet compared numbers that far apart.
`compareCodes` (`internal/cpu/condcodes.go`) now performs that comparison
itself for CMP, CMPV, and CMPC.

The second bug was in the overlap rule described above. The elimination in
`matrix.f90` works on rows of the same array in a subroutine,
`A(K, :) = A(P, :)` and `A(I, K:N) = A(I, K:N) - F * A(K, K:N)`, with N a
dummy argument. "Unknown" sent each statement to a temporary whose size is
not known at compile time, so both statements were NOTIMPL. Treating
unknown fixed subscripts as equal compiles them with no temporary. The inner
loop is now six instructions: three induction variables, one per leaf, each
incremented by the stride of the row, and an `AOBLEQ`.

Optimization gains less on these programs, 6% to 10%, than on the kernels of
the old corpus, because the nest of each statement is short and is the whole
of the work. Phase 110 measured what was left on kernels. Adjacent
assignments, and the arms of a WHERE construct, now share one nest, and the
address of an assumed-shape element is incremented (section 35). A
whole-array copy is still a loop rather than a MOVC3, which would be fewer
instructions without being clearly faster.

## 28. Fortran 90: procedures and interfaces (Phase 103)

FORTRAN-77 has one kind of procedure interface: the *implicit* one. A caller
knows the name of a routine and, from its first letter or a type statement,
the type of its result, and nothing else. It pushes what it was given and
hopes for the best. Fortran 90 adds *explicit* interfaces, in which the
caller knows the name, type, kind, rank, and INTENT of each dummy argument,
and whether the argument is OPTIONAL. Keyword arguments, optional
arguments, generic names, and defined operators all rest on that knowledge,
and it comes from two new places:

- *internal procedures*, which a unit holds after CONTAINS, and whose
  declarations the unit's own statements can see
- *interface blocks*, which describe procedures defined elsewhere

Most of this phase is semantic analysis, as in the earlier Fortran 90
sections. What reaches the IR is a call of a named routine with a list of
arguments, as in section 12. The new mechanisms below sema are two small
ones: how an internal procedure reaches the storage of its host, and how a
routine learns which of its OPTIONAL dummies it was given.

### Nested program units

The parser's units were flat: a header, a body, and an END. An internal
procedure is a whole unit inside another, and an interface body is the
header and declarations of a unit inside a statement. `parse/units.go`
keeps a stack of open units (`unitStack`). A FUNCTION or SUBROUTINE
statement starts a unit *inside* the innermost unit if that unit is past
its CONTAINS or has an interface block open. Otherwise, it ends the open
units (NOEND) and starts a new unit of the file, as it always did.

- `ast.Unit.Contains` holds the internal procedures.
- `ast.InterfaceBlock` is a statement of the body. It holds its `Bodies`
  (each an `ast.Unit`) and its generic specification: none, a name,
  `OPERATOR(op)`, or `ASSIGNMENT(=)`.

The rules that are syntax are checked here: CONTAINS with nothing after it,
an internal procedure with a CONTAINS or an ENTRY of its own, and an
executable statement in an interface body.

One question about expressions also has to be settled here. `A.B.C` is the
DEC reference to field C of field B of record A, but in Fortran 90 it can
also be A `.B.` C, a defined binary operator. The two readings produce
different trees. In `X + A.B.C * 2`, the fields are a primary, while the
operator binds more loosely than anything else, and splits the expression
as `(X + A) .B. (C * 2)`. Sema cannot turn one tree into the other, so the
parser decides (`recordScope`). A name is a record only if a RECORD
statement declared it, and the parser has read every declaration before the
first executable statement. `.B` after a record (or after one of its fields
or elements) is a field, and anywhere else `.B.` is an operator. Old
programs, which have no defined operators, parse exactly as before.

### Host association, in four steps

An internal procedure sees the names of its host (section 12.1.2.2.1 of the
standard). A name belongs to the procedure if one of its declarations
declares it. Any other name that it uses belongs to its host, if the host
has it. The catch is that this applies *wherever the host mentions the
name*, including its executable statements:

```fortran
      PROGRAM STEPS
      DO I = 1, 3
         CALL STEP
      END DO
      PRINT *, I
      CONTAINS
      SUBROUTINE STEP
         DO I = 1, 2
         END DO
      END SUBROUTINE STEP
      END PROGRAM STEPS
```

Neither unit declares I. The DO in the host makes I a variable of the host,
so the I in STEP is the host's I, and STEP changes the loop variable of its
host. That is the standard's meaning, and a classic mistake. A compiler that
analyzes the whole host and then its internal procedures would get this
right. But the statements of the host need to know about the internal
procedures too: the interface of STEP, to check `CALL STEP`, and the type of
a FUNCTION, to type a reference to it. So `analyzeUnit` works in four steps
(`sema/internal.go`):

1. the declarations of the host
2. the header and declarations of each internal procedure, that is, its
   interface. Each is analyzed by an analyzer of its own whose scope has the
   host's scope as its host (`innerAnalyzer`, the scope chain of
   section 25).
3. the executable statements of the host, which enter the names that the
   host first uses there (I)
4. the executable statements of each internal procedure, whose lookups now
   find all of those names

A name created in step 2 that the host then uses in step 3 would have had
to belong to the host all along. That can happen only through a bound or a
length (`REAL W(N)`, with N used only in the executable part of the host).
It is reported as NOTIMPL rather than guessed (`checkProvisional`). The
implicit rules are the host's, letter by letter, with the internal
procedure's own IMPLICIT statements changing letters on top of them
(`implicitRules.inherit`).

What STEP compiles to shows the rest of the story. The host's I is in
`$LOCAL`, so STEP names it as the host does:

```text
	.ENTRY	STEPS,^M<R6>
	MOVL	#3,R6			; DO (line 2)'s count
	MOVL	#1,STEPS.I
STEPS.$1:				; DO (line 2)'s body
	CALLS	#0,STEPS.STEP
	INCL	STEPS.I
	SOBGTR	R6,STEPS.$1		; one pass fewer
	...
STEPS.STEP:
	.WORD	^M<>			; internal procedure STEP of STEPS
	MOVL	#1,STEPS.I
STEPS.STEP.$1:				; DO (line 8)'s body
	INCL	STEPS.I
	CMPL	STEPS.I,#2
	BLEQ	STEPS.STEP.$1
	RET
```

The internal procedure is a routine written after its host in the same
module. It is entered at a local label with a register mask,
`STEPS.STEP: .WORD ^M<>`, rather than at a global `.ENTRY`, so no other
module can call it, and two hosts may each have a STEP. Its own symbols are
named `STEPS.STEP.X`, the path that the listing and the debugger show.

The iteration count of the loop is the host's own, in R6, so the host's
loop still runs three times. But I is 3 after each STEP and 4 after the
INCL, and the program prints 4. `/OPTIMIZE` kept the count in a register
and left I in memory, because I is `Reached` by an internal procedure: any
call in the host may read or change it (the rule of section 16 for a
"taken" local, in `opt/effects.go`). In the internal procedure, a cell of
the host is a region of its own, `HostRegion`, which any call may change, as
COMMON may.

### Access to host storage

A host's variable in `$LOCAL`, or in a common block, is a cell with a name,
and the internal procedure uses that name. Two other kinds of host storage
need more work.

A **dummy argument** of the host is reached through the host's AP, which
only the host's own code has. The ENTRY statements of section 12 already
solved that problem: each dummy receives a cell (`$A1`) into which the entry
copies its address, and the body reaches the dummy through the cell. A host
does that for each dummy that an internal procedure reaches
(`passHostArgs`), and the internal procedure uses `@HOST.$A1` as the host
does.

A host whose storage is in its **stack frame**, which is a RECURSIVE host
(section 23) or one with AUTOMATIC variables, may be active several times at
once. Its internal procedure must reach the activation that called it. So
every call of one of its internal procedures passes a hidden last argument:
the host's FP, or, in an internal procedure that calls a sibling or itself,
the FP that it was given (`Routine.HostFP`). The internal procedure loads it
into R10 and reaches each frame cell by the host's own displacement symbol:

```text
	.ENTRY	WALK,^M<>
	SUBL2	#12,SP			; this activation's own storage
	MOVL	4(AP),WALK.$A1(FP)	; N is argument 1
	...
	PUSHL	FP
	CALLS	#1,WALK.ADD
	RET
WALK.ADD.$HOST = 4			; WALK's FP is hidden argument 1
	...
WALK.ADD:
	.WORD	^M<R10>			; internal procedure ADD of WALK
	MOVL	WALK.ADD.$HOST(AP),R10	; the FP of WALK, for its frame
	ADDL2	@WALK.$A1(R10),WALK.MINE(R10)
```

The IR names the cell of the host, never its offset, because the optimizer
of the host may still compact its frame. The displacement is the host's
symbol, fixed when the host's code is written. An internal procedure is
never called after its host has returned (it cannot be an actual argument:
INTERNALARG), so the frame that the FP points at is always live.

### Checking explicit interfaces

The interface of an internal procedure is its own declarations (step 2). An
**interface body** is a header and declarations with nothing to run
(`sema/interface.go`). It is analyzed in a scope with *no* host: the
standard gives an interface body none of the names of the enclosing unit,
so a kind written with the host's PARAMETER is an error there. The unit of
the body is kept in the `Interfaces` of the unit that holds it, and is never
lowered. Its name becomes either a dummy procedure, if it is a dummy
argument, or an external procedure.

Every reference through an explicit interface goes to one function,
`checkInterface`. It checks the argument count (ARGCOUNT, as section 12
already checked within a file), and then, for each argument:

- its type and kind (ARGTYPE)
- its rank (ARGRANK). An element may be passed to an array dummy, by
  sequence association.
- a CHARACTER length, where both lengths are known (ARGLENGTH)
- for an INTENT(OUT) or INOUT dummy, that the argument is a variable
  (NOTDEFINABLE)

An interface body for a procedure that the same file defines is compared
with the definition, and the first difference is INTERFACEDIFF. A call
through an *implicit* interface to such a procedure is checked in the same
way only if `/WARNINGS=ARGUMENT_CHECKING` requests it, and only with
warnings, because old programs pass the first element of an array for a
scalar on purpose.

### Ordering a call's arguments

With an explicit interface, a call may name its arguments
(`CALL SOLVE(X, TOL=1.0E-6)`) and omit OPTIONAL ones. `argumentOrder` in
`sema/optional.go` puts them in the order of the dummies before anything
else examines them:

1. The arguments without keywords come first, and fill the dummies by
   position.
2. Each keyword fills the dummy that it names, which must not be filled
   twice.
3. Every dummy that is not OPTIONAL must end up with an argument.

The result is a plain positional list with a `nil` for each omitted dummy,
which is the old VAX FORTRAN null argument. Everything later (the analysis
of each argument, `checkInterface`, and the IR) sees an ordinary list as
long as the list of dummies. The IR passes a 0 for each `nil`, as it always
did for `CALL S(A,,B)`; that is the VMS convention for an absent argument.

VMS has a second convention: a caller may pass a *shorter* list, and the
routine treats the missing trailing arguments as absent. The LIB$ routines
work that way, and a MACRO or FORTRAN-77 caller of a Fortran 90 routine may
too. The longword at `4*n(AP)` then does not belong to the routine at all,
and only the count byte at `(AP)` indicates so. So every OPTIONAL dummy is
reached through a cell (the ENTRY mechanism once more), and the entry fills
the cell only if the count reaches it:

```text
	.ENTRY	SOLVE,^M<>
	CLRL	SOLVE.$A2		; TOL is argument 2, if the caller passed it
	CMPB	(AP),#2
	BLSSU	SOLVE.$3
	MOVL	8(AP),SOLVE.$A2
SOLVE.$3:
	MOVL	#^X37BD3686,SOLVE.T	; 1E-06
	TSTL	SOLVE.$A2
	BEQL	SOLVE.$1
	MOVF	@SOLVE.$A2,SOLVE.T
SOLVE.$1:
```

`PRESENT(TOL)` is then a test of the cell (`TSTL SOLVE.$A2`). Passing TOL
on to another routine's OPTIONAL dummy passes the contents of the cell, so
a 0 stays a 0, however the routine was called. An internal procedure that
asks about an OPTIONAL dummy of its host tests the host's cell.
`testdata/fortran90/modules/shortlist` is a FORTRAN-77 caller, in a file of
its own, that passes such a routine a shorter list.

INTENT changes no code. Sema checks what it can see (`sema/intent.go`):

- An INTENT(IN) dummy is INTENTIN if it is given a value anywhere that a
  value is given (an assignment, a DO variable, an input item, ASSIGN,
  IOSTAT=), or if it is passed to an INTENT(OUT) dummy.
- An INTENT(OUT) dummy that is used on a line before every line that may
  define it causes the warning INTENTOUTREF. "May define it" includes an
  actual argument passed as itself, because the callee might set it. The
  test concerns the order of the statements, not their flow, which is why
  it is only a warning.

### Resolving a generic reference

`INTERFACE SWAP`, with bodies for SWAPR and SWAPI, makes SWAP a *generic*
name (`sema/generic.go`). A reference by that name becomes a reference to
the specific procedure whose interface it fits, chosen at compile time.
`CALL SWAP(X, Y)` with REAL X and Y is `CALL SWAPR(X, Y)` in the IR, with
nothing done at run time.

`resolveGeneric` analyzes the arguments once, and then tries each specific
in turn:

- `argumentOrder` puts the arguments in the order of that specific, without
  reporting errors.
- `fits` requires each argument to have exactly the type, kind, and *rank*
  of its dummy. A scalar does not fit an array dummy here, although sequence
  association would allow it in a plain call, because rank is what
  distinguishes specifics.
- The unit's own specifics are tried first, and then its host's.
- If no specific fits and the name is that of an intrinsic function, the
  reference is to the intrinsic. So a block can *extend* SQRT to LOGICAL
  arguments without hiding SQRT of a REAL.

The standard makes "the one that fits" well defined by restricting the
blocks rather than the references (section 14.1.2.3 of the standard). Two
specifics of one name must both be functions or both be subroutines. One of
them must also have a non-OPTIONAL dummy that the other cannot accept in
its place, *both* by position *and* by keyword:

- At its position, the other has no dummy, or one of a different type,
  kind, or rank.
- The other's dummy of the same name is missing or differs in the same way.

`tellsApart` implements that sentence word for word. The standard's own
example is SWAP itself. The A of SWAPR and the I of SWAPI differ at
position 1, and SWAPI has no A, so the pair can be distinguished. If I is
made REAL, the keyword test still passes (SWAPI has no A), but the position
test does not, and `CALL SWAP(0.0, 1.0)` could mean either: GENERICAMBIG. A
specific that has the name of an intrinsic is checked against the rows of
the intrinsic's table "as if the intrinsic consisted of a collection of
specific procedures", with each row taking every argument count that it
allows (GENERICINTRINSIC).

### Operators and assignment

A defined operator is a generic name spelled differently
(`sema/operators.go`). `INTERFACE OPERATOR(.DIST.)` lists functions of one
or two INTENT(IN) operands. `A .DIST. B`, an `ast.DefinedOp` from the
parser, is a reference to the function that the operands fit, chosen by
position alone. A unary defined operator binds more tightly than anything
else, and a binary one more loosely; the parser's precedence table has done
this since the subtask of this phase that built the forms.

An intrinsic operator can also be extended, but only to operands for which
it has no meaning, such as `+` on two LOGICALs, or `//` on a CHARACTER and
an INTEGER. Sema analyzes the operands as before. Then, if
`intrinsicMeaning` reports that the standard gives the operation no
meaning, sema looks for a block that fits (`extendedOp`). A block function
for operands to which the standard does give a meaning, such as `+` of two
REALs, is rejected at the block (DEFOPINTR).

VAX FORTRAN gives some meanings that the standard does not: `.AND.` of
INTEGERs bit by bit, `.XOR.`, and a LOGICAL assigned an INTEGER. A block may
take those over (the author's choice). `12 .AND. 7` is 7 with a block that
computes the minimum, and 4 without one. One trap: the constant evaluator
folds `'N=' // 42` before anything else sees it, and it knows nothing of
blocks. So an operator that has a block is not folded first.

`INTERFACE ASSIGNMENT(=)` makes `X = Y`, for types that the standard does
not assign between, into `CALL S(X, (Y))`. The value is passed as a copy, as
the standard's parentheses indicate. `assignment` analyzes the target and
the value, offers them to `definedAssignment`, and only then converts the
value for an intrinsic assignment (`finishAssign`).

### Findings from the test programs

Nine programs in `testdata/fortran90` cover the phase. Each was worked out
by hand, run in all eight modes, and produces the same output on gfortran:

- `internal`, `hosts`, `recurhost`, `interfaces`, `optional`, `generics`,
  and `operators`
- `hostopt`, the optimizer's cases: a value that a loop would keep in a
  register, which an internal procedure that the loop calls changes, for
  each kind of host storage
- `numbers`, everything together

`autohost` and `modules/shortlist` use the DEC AUTOMATIC statement and null
arguments, which gfortran does not accept.

None of them found a fault in the code generator or the optimizer. That is
largely because the design put everything new where an older mechanism
already worked:

- A host's dummy uses the cells of ENTRY, and so does an OPTIONAL dummy.
- A host's frame cell is reached as the variable format expressions of
  section 23 reach theirs.
- A generic, an operator, or a defined assignment is an ordinary call by the
  time the IR sees it.

What the programs did catch was an error in the hand-worked expected
output. The recursive total in `hostopt.f90` was once worked out wrong, and
govax and gfortran agreed on the right answer.

## 29. Fortran 90: descriptors and dynamic storage (Phase 104)

Until this phase, every array had a place and a shape that the compiler
could write down. Its storage belonged to a variable, a COMMON block, or a
dummy, and its bounds were constants or, for an adjustable array, computed
once at entry from the dummies. Fortran 90 takes both of those away:

- An *allocatable* array has no storage until ALLOCATE supplies some, of a
  shape chosen at that time.
- An *automatic* array belongs to a subprogram, and its size is determined
  by the subprogram's arguments.
- An *assumed-shape* dummy is whatever its caller passed, including a
  section with any strides.
- A function may return an array whose shape only it can compute.
- The scalarizer of section 27, which used to give up when the size of a
  temporary was not a constant, now has to create one anyway.

All of this rests on one data structure, the *array descriptor*, and two
ways of finding memory while the program runs: the stack and the heap. This
section takes them in that order, and then shows what each new kind of array
does with them.

### The class NCA descriptor

The OpenVMS Calling Standard already describes an array: class A, the
descriptor that the compiler has passed for CHARACTER arrays, and kept for
adjustable arrays, since section 12. Its middle block holds the extent of
each dimension as a *multiplier*, in elements, and the elements must be
contiguous. Class NCA (10, "noncontiguous array") has the same layout to the
byte, but its middle block holds the *stride* of each dimension, in bytes:
the distance from one element to the next along that dimension. With
strides, any section is an array in its own right.

This is what the compiler writes to pass `A(2:10:2, J)` of `REAL A(10, 5)`
to an assumed-shape dummy:

```text
	MOVL	@PASS.J(AP),PASS.$T1
	MULL3	PASS.$T1,#10,R0
	SUBL2	#9,R0                       ; A(2,J) is element 10*J - 9 from A(1,1)
	MOVAL	@PASS.A(AP)[R0],PASS.$D1+4  ; POINTER: the section's first element
	MOVL	#8,PASS.$D1+20              ; S1: every other REAL, 8 bytes
	MOVL	#1,PASS.$D1+24              ; L1
	MOVL	#5,PASS.$D1+28              ; U1: five elements
	SUBL3	#8,PASS.$D1+4,PASS.$D1+16   ; A0 = POINTER - S1*L1
	MOVL	#20,PASS.$D1+12             ; ARSIZE
	PUSHAQ	PASS.$D1
	CALLS	#1,G^SHOW
```

This is the descriptor laid beside the array's memory, with A at 1000 and
J = 3:

```text
  descriptor $D1                     memory
   0  4         length, REAL*4       1000  A(1,1)
   2  10, 10    DTYPE_F, CLASS_NCA   ...
   4  1084      POINTER  ----------> 1084  A(2,3)   V(1) = A0 + 8*1
   8  0,0,0,1   flags, rank 1        1088  A(3,3)
  12  20        ARSIZE               1092  A(4,3)   V(2) = A0 + 8*2
  16  1076      A0 (V(0)'s place)    1096  A(5,3)
  20  8         S1                   1100  A(6,3)   V(3) = A0 + 8*3
  24  1, 5      L1, U1               ...
                                     1116  A(10,3)  V(5) = A0 + 8*5
```

A0 is where an element with all-zero subscripts would be. With A0, the
address of an element is one multiply-add per dimension and nothing else:
no lower bound to subtract, and no element size to multiply by. In the
callee, `V(3)` of `REAL V(:)` is:

```text
	MULL3	#3,THIRD.$B1+20,R0          ; 3 * S1
	ADDL2	THIRD.$B1+16,R0             ; + A0
	MOVF	(R0),R0
```

(See `ir.ClassNCA`, `Descriptor.StrideOffset`, and `stridedElement` in
`lowerallocate.go`.) The invariant motion of the optimizer (section 16)
moves A0 and the products of the outer dimensions out of an inner loop, so a
loop over a section costs about as much as a loop over a plain array.

### Assumed-shape dummies and explicit interfaces

The callee above reads the longword in its argument list as the address of
a descriptor. A FORTRAN-77 caller, which knows nothing about the callee,
pushes the address of the first element instead. Nothing in the call
indicates which one the callee received. So the standard requires the
caller to *know*: a procedure with an assumed-shape dummy may be referenced
only through an explicit interface (section 28), and govax reports
EXPLICITREQ for a call without one to a routine defined in the same file.
With the interface, the caller builds the descriptor (`sectionNCA` and
`arrayNCA` in `ir/lowershaped.go`). Without it, the caller does not, and the
callee would read an element of the array as a descriptor.

Two things make the callee robust anyway:

- Each entry point *copies* the caller's descriptor into a cell of its own
  (`$B1` above), with the dummy's own lower bounds. Everything in the
  routine then reads one descriptor in one known place, regardless of what
  the caller wrote (a MACRO caller included), and the optimizer can see that
  nothing else changes it.
- The copy is also where a check goes. Under `/CHECK=BOUNDS`, the class
  byte and the rank are tested first, and anything unexpected is the FTNRTL
  error BADARRDESC. A class A descriptor from a MACRO caller is always
  accepted, and its multipliers are converted to strides.

### Sections passed to FORTRAN-77 dummies

A FORTRAN-77 dummy, `REAL X(N)` or `X(*)`, expects the address of
contiguous elements (*sequence association*). A section may not be
contiguous. The compiler handles the cases as follows:

- Sema decides when it can (`Contiguous`: whole dimensions, or a step of 1
  in at most one dimension, followed by single subscripts). Such a section
  is passed as the address of its first element, as FORTRAN-77 always did.
- Anything else is copied into a temporary before the call, and back after
  it (`ir/lowersequence.go`).
- An assumed-shape array is tested at run time. If its strides are the
  contiguous ones (S1 is the element size, and each subsequent stride is the
  previous one times the extent), its POINTER is passed directly. Only
  otherwise is it copied.

The copy back runs immediately after the call returns, before the rest of
the statement, so a function reference in an expression sees the effect of
its own call.

### Run-time memory: the stack and the heap

The compiler has always placed storage at compile time: in `$LOCAL`, in a
COMMON block, or, since section 23, in a fixed frame area under FP. Sizes
known only at run time need run-time allocation, and there are two kinds,
chosen by how long the memory must live.

*The stack* is for memory that dies with the routine or the statement. The
IR has two new statements:

- `StackAllocate`: `SUBL2 size,SP`, with the size rounded to a longword,
  then `MOVL SP,cell`.
- `StackRelease`: `MOVL saved,SP`.

An automatic array is created at entry and never released, because RET
restores SP from FP, and so does an unwind. A temporary of a statement is
created inside the statement, after `StackMark` has saved SP, and released
at the end of the statement, so that a statement in a loop does not grow the
stack. The optimizer treats both statements as barriers: nothing moves
across them.

*The heap* is for memory that must outlive a frame, or that is too large
for the stack. The following all come from LIB$GET_VM, through FTNRTL
(`ftn_alloc.mar`: `FTN$ALLOCATE`, `FTN$GET_TEMP`, `FTN$DEALLOCATE`):

- the memory for ALLOCATE
- a temporary larger than 64 KB (the user stack is 2 MB with paging off)
- the value of a function whose shape is known only at run time

A statement releases its heap temporaries at its end (`endTemps` in
`ir/lowertemps.go`), on every exit path, including the branch of an IF, an
arithmetic IF, a computed GO TO, and a CALL with alternate returns.

### Allocatable arrays

The storage of an allocatable array *is* its class NCA descriptor, in the
variable's own place. Its prototype block (length, type, class, and rank) is
known at compile time, and its POINTER is 0 while the array is not
allocated:

```text
B:   .WORD   4                  ; REAL, ALLOCATABLE :: B(:, :)
     .BYTE   DSC$K_DTYPE_F,DSC$K_CLASS_NCA
     .LONG   0                  ; POINTER: not allocated
     .BYTE   0,0,0,2
     .LONG   0,0,0,0,0,0,0,0    ; ARSIZE, A0, strides, bounds
```

The operations compile as follows:

- `ALLOCATE (B(0:M, 3))` is one call,
  `FTN$ALLOCATE(B, flags, 0, M, 1, 3)`, which computes the extents,
  strides, ARSIZE, and A0, obtains the memory, and fills in the descriptor.
- `ALLOCATED(B)` is a `TSTL B+4` in line.
- DEALLOCATE is a call of `FTN$DEALLOCATE`.

Putting the work in FTNRTL keeps the error handling in one place. With
STAT=, the routine returns the FOR number (301 ALREADYALLOC, 302 NOTALLOC,
41 INSVIRMEM); without it, the routine signals. A zero-sized array still
receives an 8-byte block, so that POINTER is never 0 for an allocated array.

An allocatable local of a subprogram that is not SAVE'd is deallocated at
every return. Each entry point also *clears* its POINTER. That looks
redundant, and is, except when the routine was left by an unwind, which runs
none of the return code. In that case the next call would find the array
allocated, and its ALLOCATE would fail. Clearing the pointer at entry leaks
the block instead, and the program continues.

### Automatic objects

`REAL W(SIZE(A))` in a subprogram is an adjustable array with no dummy to
describe it. Its bounds are computed at entry, as the adjustable bounds of
section 12 are, into its own class A descriptor cell. Then `StackAllocate`
creates its storage and fills in POINTER and A0. From there on, every use
reads it exactly as it reads the descriptor of an adjustable dummy
(`ir/lowerautomatic.go`). The specification expressions that this requires
were extended with the Fortran 90 inquiry functions SIZE, LBOUND, UBOUND,
and LEN of a dummy, which are lowered at entry like any expression.
`CHARACTER(LEN=N) :: S` is the same, with a length and no bounds: a class S
descriptor of its text.

### Temporaries of run-time size

The scalarizer of section 27 created a temporary when the sides of an
assignment overlapped, for a constructor, for the mask of a WHERE, or for
`IV(IV) = 1`. When the size was not a constant, it gave up. Now
`runtimeTemp` creates a class A descriptor cell (`$R1`) among the adjustable
arrays, stores the extents that the statement computes, and obtains the
storage from the stack, up to 64 KB, or from `FTN$GET_TEMP` beyond that.
The rest of the scalarizer does not know the difference: the temporary is
just another adjustable array whose bounds are in a descriptor.

### Array-valued functions

A function whose value is an array always has an explicit interface at its
references, so the caller and the callee agree on how the value is
returned: through a hidden first argument, as a CHARACTER or REAL\*16 value
already was. The form of the argument depends on who can know the shape:

- **Known at compile time** (`REAL F(3)`): the caller passes a temporary of
  that shape, and the function's value is that temporary, a dummy array in
  all but name.
- **Known only at run time** (`REAL F(N)`): only the function can evaluate
  its own bounds, which may use its COMMON, its host's variables, or SIZE of
  its dummies. So the caller passes a class NCA descriptor with POINTER 0.
  At entry, the function computes its bounds, obtains the storage with
  `FTN$GET_TEMP`, and writes the whole of the caller's descriptor
  (`ir/lowervalue.go`). Inside the function, the value is an automatic array
  in a cell of its own. The caller reads the value as an allocatable array
  and frees it at the end of the statement. The caller's descriptor cell
  (`$G1`) has POINTER 0 whenever no statement holds a value, so a call that
  finds a block still there (from an unwind, or from an earlier iteration of
  an implied-DO loop in the same statement) frees it first.
- **A CHARACTER value of run-time length**: the dynamic text of the Calling
  Standard. The caller passes a class D descriptor, the function obtains a
  string with LIB$SGET1_DD, and the caller frees it with LIB$SFREE1_DD, as
  it frees the result of a concatenation.

Each reference is called once per statement, however many times lowering
needs its value (first for the extents of a temporary, then for its
elements). For that purpose, the statement keeps a map from each reference
to its result.

### The transformational functions

SPREAD, CSHIFT, EOSHIFT, PACK, UNPACK, RESHAPE of values, and a reduction
with a DIM= known only at run time are computed whole into a temporary
before the loops of the statement (`ir/lowertransform.go`). Each is computed
by loops of its own that walk the argument and put each element in place:

- CSHIFT puts an element at `MOD(j - 1 - SHIFT, n) + 1`.
- EOSHIFT fills its boundary first.
- PACK and UNPACK keep a running count.
- RESHAPE copies SOURCE and PAD to rank one, and walks the result in the
  order given by ORDER.
- A run-time DIM= is one arm per dimension, each of which is the
  constant-DIM code of Phase 102.

The plan had the simple functions computed where they are used, as
TRANSPOSE is. However, a computed subscript (the MOD of CSHIFT, or the reach
of EOSHIFT past the end) is something that the leaves of the scalarizer do
not support, and one mechanism for all of them is safe however the target of
the statement overlaps.

### Debugger support for descriptors

The `/DEBUG` table (section 18) gained one concept: a variable whose own
storage is a descriptor (`dbgtable.Described`). The debugger reads the
following from the descriptor:

- the address of the first element (POINTER)
- a CHARACTER length (the first word)
- the bounds
- for a class NCA descriptor whose strides are not the contiguous ones, the
  address of each element, computed from A0 and the strides

That covers allocatable, automatic, and assumed-shape arrays, and automatic
strings, with one code path.

### Findings from the test programs

Nineteen programs in `testdata/fortran90` cover the phase, from
`allocs.f90` to `sorter.f90`. Each runs in all eight modes and is witnessed
by gfortran where it is portable. The VMS-only programs (`allocvms`,
`seqvms`, `rampvms`) check what gfortran cannot: the FOR numbers returned by
STAT=, ENCODE into an assumed-shape buffer, and the LIB$STAT_VM count of
bytes, unchanged after thousands of heap blocks were released.

The faults that they found were all in how statements end, not in
descriptors:

- The loops of a copy end basic blocks, and the end of a block ran the
  pending frees of the statement. So a dynamic string that an earlier
  argument of the same call had created was freed before the call
  (`holdingAfter`, subtask 6).
- In an internal procedure, the optimizer's map of the host's storage was
  built once. So a temporary that a later pass added looked like the host's
  storage, which any call may change (`opt/effects.go`, subtask 7a).
- A CALL with alternate returns ended its block with its Switch, and the
  heap temporaries of its statement were never released (subtask 7b).
- The shape of a transformational function was a slice of its argument's
  shape, so marking the function's own extents rewrote the argument's
  (subtask 8).

One fault was in the tests themselves. The heap check of subtask 6 copied a
30,000-element section a thousand times, 690 million instructions in each of
eight modes, when twenty copies prove the same thing.

## 30. Fortran 90: derived types (Phase 105)

Section 13 showed the DEC STRUCTURE and RECORD statements: a layout is a
table of offsets, a field reference is arithmetic on an offset, and an
aggregate assignment is a byte move. Fortran 90 derived types are the same
idea with a different syntax and stricter rules, and the compiler treats
them as the same idea. This section shows where the two meet, and the few
places where Fortran 90 required something new:

- what makes two types the same type
- an array of components
- values of a type (constructors and function results)
- I/O, where FTNRTL knows nothing of types

This is the program that the section follows:

```fortran
program tour
  type point
    real :: x, y
  end type point
  type(point) :: p, path(6)
  namelist /where/ p
  path%y = 2.0 * path%x
  p = mid(path(1), path(6))
  write (*, '(2f6.2)') p
  write (*, where)
contains
  function mid(a, b)
    type(point), intent(in) :: a, b
    type(point) :: mid
    mid = point((a%x + b%x) / 2, (a%y + b%y) / 2)
  end function mid
end program tour
```

### TYPE and STRUCTURE: one mechanism

The parser reads `TYPE POINT ... END TYPE` into an `ast.TypeDefStmt`, and
sema (`sema/derived.go`) turns it into the same `Structure` that a
STRUCTURE declaration becomes, with two flags: `Derived`, and `Sequence` if
the definition has a SEQUENCE statement. From there on, the type is a table
of `Field` entries with offsets, and everything that section 13 built works
on it:

- `fieldMem` (`ir/lowerfield.go`) computes `P%X` exactly as it computes
  `R.X`.
- A record assignment is `moveBytes`.
- `/ALIGN` lays out a type with the same routine.

`%` and `.` are two spellings of one selector. The parser builds an
`ast.FieldRef` for both, and records which one was written only so that
messages can quote it.

The type itself is new: `sema.Type` gained `Struct`, the structure of which
a record or object is an instance. A RECORD and a TYPE(POINT) object with
the same layout are of different types (`sameType`). Two TYPE(POINT)
objects are of the same type only if they name the same definition, which
is where the standard's rules come in.

### Type identity

A derived type is a *name* for a definition, not a layout. Within one
scoping unit that is simple: one definition, one type. Across units it is
not. Two external subroutines that each declare
`TYPE POINT; REAL :: X, Y; END TYPE` have two types that happen to look
alike, and the standard states that an object of one may not be passed to a
dummy of the other. The exception is a SEQUENCE type: two SEQUENCE
definitions with the same name and the same components, in the same order,
are one type (section 4.4.2 of the standard).

That rule is why every interface body in `geometry.f90` repeats the
definition of VEC with SEQUENCE. An interface body has no host (section 28),
so it cannot see the program's definition. It must define the type again,
and only SEQUENCE makes the two definitions one type. The checks are made
in the following places:

- Sema checks the rule where a call meets a definition in another unit of
  the file (`recordArguments`, SEPARATEARG, SEPARATEFUNC).
- `sameType` checks it within a unit: in assignment, in INTERFACEDIFF, and
  in the values of an array constructor.
- COMMON and EQUIVALENCE accept only SEQUENCE objects, for the same reason
  (NOSEQUENCE). Another unit sees the storage through its own definition,
  and only SEQUENCE promises that the layouts agree.

### Ranked components as strides

`PATH%X` is the X of every element: an array of rank 1 and extent 6, whose
elements are 8 bytes apart, the size of a POINT. The scalarizer (section 27)
already walks arrays whose elements are any distance apart (a section with
a step of 2 is one example), so a ranked component needs no new loop
machinery. Sema gives the `FieldRef` a `Ranked` part, which holds the step
of the path that carries the rank and its section subscripts. The
scalarizer asks it for "your element at these indexes" (`FieldRef.At`), a
scalar FieldRef that `fieldMem` reaches like any other:

```text
	MOVL	#1,R7
	MULL3	R7,#2,R8
TOUR.$1:				; array (line 7), dimension 1's body
	MOVL	R8,R6
	MULF3	S^#2.0,TOUR.PATH-8[R6],TOUR.PATH-4[R6]
	ADDL2	#2,R8
	AOBLEQ	#6,R7,TOUR.$1
```

The index register is incremented by 2 longwords, the size of a POINT, and
the two operands differ only in their displacement, the offset of the
field. Passing `PATH%X` to an assumed-shape dummy is the same observation
once more: its class NCA descriptor (section 29) receives the size of the
type as its stride, and the callee works on the components in place.
Passing it to an old dummy, which expects contiguous elements, copies it.

### Values of a derived type

A *structure constructor*, `POINT(1.0, 2.0)`, is a value with no name:

- If all of its values are constants, it folds to a `Const` with `Parts`
  (its components) and `Raw` (its bytes). Such a constant can be a
  PARAMETER, an initial value, or a DATA value, and its components also
  fold (`ORIGIN%X`).
- Otherwise, it is a `StructValue`, which lowering builds one component at
  a time (`buildRecord`). It is built in the target of the assignment when
  no value reads the target, and otherwise in a temporary.

A function value of a derived type is returned the way the Calling Standard
returns any value: in R0, or in R0 and R1, when it fits in 8 bytes
(`ir/lowerresult.go`). `MID` keeps its value in a quadword cell and loads
it at its return, and the caller stores it directly into P:

```text
	MOVQ	TOUR.MID.MID,R0		; the function's value
	...
	CALLS	#2,TOUR.MID
	MOVQ	R0,TOUR.P
```

A value larger than 8 bytes goes through a hidden first argument, the
address of a place for it, as for a COMPLEX\*16. The 18-byte ACCOUNT in
`accounts.f90` is an example.

A derived type has no operators of its own:

- `P == Q` is an error unless an `INTERFACE OPERATOR(==)` block gives it a
  meaning, and then it is a function call (section 28).
- `P = Q` is a byte move unless an `INTERFACE ASSIGNMENT(=)` block takes it
  over.

### I/O: objects taken apart by the compiler

The I/O statements of FTNRTL accept items, each a descriptor of a scalar,
or of a contiguous array of an intrinsic type. A derived-type object is
neither, and FTNRTL was not changed to accept one. Instead, the compiler
passes the object's *ultimate components*: the components that remain when
every component of a derived type has been taken apart in turn (section
9.4.2 of the standard). `sema.Components` lists them as FieldRefs on the
object, and `objectItems` in `ir/lowerio.go` calls `FTN$IO_ITEM` once for
each:

```text
	CALLS	#3,G^FTN$WRITE_SF
	PUSHAQ	TOUR.$D2		; P%X
	CALLS	#1,G^FTN$IO_ITEM
	PUSHAQ	TOUR.$D3		; P%Y
	CALLS	#1,G^FTN$IO_ITEM
	CALLS	#0,G^FTN$IO_END
```

The cases are as follows:

- An array component is one item, the class A descriptor of a whole array
  field.
- An array of a type contributes the components of each element, element by
  element, through the scalarizer's `eachElement`.
- The values of a constructor are items as they are.
- A value with no place (that of a function) is put in one first.
- An unformatted statement is the other way round. Its form is for the
  processor to choose, and an object is transferred as its bytes, padding
  included, as a record always was.

NAMELIST is where FTNRTL had to learn something, because the block of a
group names its entities, and the program's input names them back. An
object becomes one entity for each ultimate component, named by its
designator, after a *header* entity for the object itself:

```text
TOUR.$D4:
	.WORD	2			; length
	.BYTE	DSC$K_DTYPE_Z,DSC$K_CLASS_Z
	.LONG	0			; a NAMELIST object's header: its entities follow
TOUR.$NWHERE:
	.ADDRESS TOUR.$K2		; NAMELIST /WHERE/'s block: its name
	.LONG	3			; its entities
	.ADDRESS TOUR.$K3,TOUR.$D4	; P
	.ADDRESS TOUR.$K4,TOUR.$D2	; P%X
	.ADDRESS TOUR.$K5,TOUR.$D3	; P%Y
```

The block keeps the VMS layout (section 14, "NAMELIST: a statement with no
items"). The descriptor of the header has class 0, which no real descriptor
uses, and its length specifies how many of the entities after it belong to
the object.

- Output skips headers, so `P%X` and `P%Y` are written as any two variables
  are.
- Input reads `%` as part of a name, so `P%X = 9.0` finds its entity.
- `P = 1.0, 2.0` finds the header, makes its first entity the current one,
  and moves on to the next entity where the values of an array would move
  on to its next element. When the header's count runs out, one more value
  is TOOMANVAL (`NEXT_PART` in `ftn_namelist.mar`).

### Findings from the test programs

Fourteen programs in `testdata/fortran90` cover the phase, from `types.f90`
to `accounts.f90`, in all eight modes. `recarrays.for` and `recdyn.for` in
`testdata/fortran` test the forms that STRUCTURE records share with derived
types. gfortran agrees with every portable program.

Most of what they found was a seam between the two entry points: places
where code written for records assumed something that a derived type does
not promise, or the reverse.

- A component of a constant was accepted as the target of an assignment,
  which would have stored into read-only data.
- A component of an array constant was taken for an error that had already
  been reported.
- Comparisons of RECORD against TYPE compared layouts, where the standard
  compares definitions.
- The last, in subtask 8, was in the parser. After a `)`, the lexer cannot
  tell `.ROT.` from the DEC field selector, so it leaves the periods
  separate, and only the binary operator was reassembled.
  `WRITE (*, F) .ROT. V` was a syntax error until the unary reading did the
  same.

## 31. Fortran 90: modules and separate compilation (Phase 106)

Every compiler described so far in this tour compiled one file and then
forgot it. A unit learned about another unit of the same file (an
interface, the type of a function), but nothing passed from one compilation
to the next except global names for LINK to match. A mistake there, such as
a subroutine called with the wrong arguments, was found, if at all, when the
program ran. A Fortran 90 *module* changes that. `USE SHAPES` requests
everything that SHAPES declared: its types, constants, variables,
interfaces, and procedures, with their exact types, kinds, and arguments.
It requests them whether SHAPES is earlier in this file or was compiled last
week. So a module compilation leaves something behind for the next
compilation to read. That is the subject of this section: what a module
leaves, how a user reads it, and how the result still links into an
ordinary VMS image.

This is the program that the section follows, split into two files that are
compiled one after the other:

```fortran
module shapes                        ! shapes.f90
  implicit none
  private
  public :: point, origin, moves, shift, dist
  type point
    real :: x, y
  end type point
  type(point), parameter :: origin = point(0.0, 0.0)
  integer :: moves = 0
  real :: scale = 1.0
  interface shift
    module procedure shift_both, shift_x
  end interface
contains
  function shift_both(p, dx, dy)
    type(point), intent(in) :: p
    real, intent(in) :: dx, dy
    type(point) :: shift_both
    moves = moves + 1
    shift_both = point(p%x + scale*dx, p%y + scale*dy)
  end function shift_both
  function shift_x(p, dx)
    type(point), intent(in) :: p
    real, intent(in) :: dx
    type(point) :: shift_x
    shift_x = shift_both(p, dx, 0.0)
  end function shift_x
  real function dist(p, q)
    type(point), intent(in) :: p, q
    dist = sqrt((p%x - q%x)**2 + (p%y - q%y)**2)
  end function dist
end module shapes
```

```fortran
program tour                         ! prog.f90
  use shapes, only: point, origin, shift, steps => moves, dist
  type(point) :: p
  p = shift(shift(origin, 3.0, 1.0), 1.0)
  print '(1x, 3f6.2, i3)', p, dist(p, origin), steps
end program tour
```

```text
$ govax fortran shapes.f90           ! writes shapes.mar and shapes.f90$mod
$ govax fortran prog.f90             ! reads shapes.f90$mod, writes prog.mar
$ govax macro shapes.mar
$ govax macro prog.mar
$ govax link prog.obj shapes.obj
$ govax run prog.exe
  4.00  1.00  4.12  2
```

### Modules as units with no code

Sema compiles a MODULE as it compiles a host with internal procedures
(section 28), in the same four steps (`analyzeContained`):

1. the declarations of the module
2. the declarations, and so the interface, of each module procedure
3. the statements of the host (a module has none)
4. the statements of each procedure

The module procedures see the names of the module by host association,
exactly as an internal procedure sees the names of its host; `SHIFT_BOTH`
reaches `MOVES` and `SCALE` that way. The differences are that a module has
no code of its own, and that its procedures are global.

The variables of a module have to be stored somewhere that every user can
reach, for the whole run. govax already had such a mechanism: a COMMON
block, a psect to which every unit that names it contributes, and which
LINK overlays (section 8). So the variables of a module *are* a common block
(`moduleBlock`), with a psect name that no FORTRAN name can take,
`$MOD$SHAPES`. The block is laid out by the COMMON code, and initialized
the way the DATA of a COMMON block is. The variables are static even under
`/RECURSIVE`: the standard lets a processor keep the variables of a module
for the whole run, and nothing else would make sense for a psect. The IR
makes the module a routine with no code (`ir.Module`, as for BLOCK DATA),
so codegen writes its section and nothing more:

```text
	.PSECT	$MOD$SHAPES,PIC,OVR,REL,GBL,SHR,NOEXE,RD,WRT,LONG
$MOD$SHAPES.$BASE:
	.LONG	0			; MOVES = 0
	.LONG	^X00004080		; SCALE = 1.0

SHAPES.MOVES = $MOD$SHAPES.$BASE	; MOVES, in module SHAPES's variables
SHAPES.SCALE = $MOD$SHAPES.$BASE+4	; SCALE, in module SHAPES's variables
```

Module procedures receive global names, such as `SHAPES.SHIFT_BOTH`, so
they never collide with an external `SHIFT_BOTH` in the program or in
another module (`Unit.LinkName`). A period cannot appear in a FORTRAN name,
which is what makes the form safe, and the VMS symbols use `$`, not `.`.

A name longer than the 31 characters that MACRO allows cannot be numbered
as local symbols are (`.$Nn`, counted within one MACRO file), because the
module and every user must arrive at the same name without seeing each
other's files. Instead, `LongName` builds it from the full name: its first
22 characters, `$`, and 8 hexadecimal digits of the SHA-256 of the full
name. The same rule shortens the psect name of a module with a long name.

A call of a module procedure is an ordinary external call,
`CALLS #3,G^SHAPES.SHIFT_BOTH`, with nothing hidden. A module has no stack
frame, so, unlike the call of an internal procedure (R10 in section 28),
there is no host frame to pass.

### The module file: Fortran text

When SHAPES compiles without an error, sema writes down what a user may
need of it (`sema/modwrite.go`), and the FORTRAN command puts that text in
`SHAPES.F90$MOD`, beside the MACRO file. This is the whole file:

```text
!GOVAX$ MODULE FILE 1
!GOVAX$ COMPILER GOVAX FORTRAN V0.0-0
!GOVAX$ SOURCE .../tour/shapes.f90 19-NOV-2026 08:30:53.79
!GOVAX$ FLOATING D
!GOVAX$ OBJECT
MODULE SHAPES
!GOVAX$ PSECT $MOD$SHAPES SIZE 8 ALIGN 0
!GOVAX$ TYPE POINT SIZE 8 BOUNDARY 4 NATURAL
  TYPE POINT
    REAL(KIND=4) :: X
    REAL(KIND=4) :: Y
  END TYPE POINT
  TYPE(POINT), PARAMETER :: ORIGIN = POINT(0E+00_4, 0E+00_4)
!GOVAX$ AT MOVES 0 4
  INTEGER(KIND=4) :: MOVES
!GOVAX$ AT SCALE 4 4
  REAL(KIND=4) :: SCALE
  INTERFACE SHIFT
    MODULE PROCEDURE SHIFT_BOTH, SHIFT_X
  END INTERFACE
  PRIVATE :: SCALE, SHIFT_BOTH, SHIFT_X
CONTAINS
!GOVAX$ LINK SHIFT_BOTH SHAPES.SHIFT_BOTH
  FUNCTION SHIFT_BOTH(P, DX, DY)
    TYPE(POINT), INTENT(IN) :: P
    REAL(KIND=4), INTENT(IN) :: DX
    REAL(KIND=4), INTENT(IN) :: DY
    TYPE(POINT) :: SHIFT_BOTH
  END FUNCTION SHIFT_BOTH
!GOVAX$ LINK SHIFT_X SHAPES.SHIFT_X
  FUNCTION SHIFT_X(P, DX)
  ...
END MODULE SHAPES
```

It is Fortran 90. If you omit the `!GOVAX$` lines, which any other reader
treats as comments, what remains is a module that a Fortran compiler could
compile:

- the specification part, written out so that nothing depends on the
  module's IMPLICIT rules, `/I4`, or default kinds (`REAL(KIND=4)`, never
  `REAL`)
- the value of each PARAMETER, folded (a floating-point value in as many
  digits as are needed to reproduce its exact bits)
- after CONTAINS, each module procedure as an *interface*: a header and the
  declarations of its dummies with no statements, which is what Fortran
  calls a procedure body with nothing in it

The code of the procedures is not there, because a user does not need it:
it is in the object file of the module.

The comments carry what Fortran cannot express:

| Comment | Meaning |
|---|---|
| `PSECT`, `AT` | the size of the section, and the offset of each variable |
| `TYPE` | the size and alignment of a type |
| `LINK` | the global name of a procedure |
| `FLOATING` | whether REAL\*8 meant D or G |
| `FROM` | (once modules use modules) where an entity came from |

The reader checks every one of them against what analysis computes from the
declarations, so a file that was edited by hand, or written by another
version of govax, is detected (`MODFILEBAD`, naming the line) rather than
trusted.

Why text, and why Fortran? The alternative was a record format of our own,
with a reader of its own, which would be one more grammar to keep in step
with the compiler. Fortran text is read by the compiler's own passes, which
already know every declaration. A person can also read it, which is why the
format can be explained with one listing.

### USE reads the module text

This is the central decision of the design. When a user specifies
`USE SHAPES`, sema does not look up SHAPES in a table of analyzed units,
even when SHAPES was compiled a moment ago in the same file. It reads the
text of SHAPES (`sema/modread.go`): the `!GOVAX$` lines go into
`moduleFacts`, and then the compiler's own source pass, lexer, parser, and
semantic analysis process that one unit, in a mode that generates no code
(`analyzer.reading`). The text comes from memory when the module is in this
compilation, and from its file when it is not (`fortranModules` in the
FORTRAN command, a `sema.ModuleFinder`). This has three consequences:

- A module in the same file and a module compiled last week follow one path.
- Every test of a one-file program is also a test of the writer and the
  reader.
- A stale module file on the disk can never stand in for a module that was
  just compiled.

The read produces a *module scope*: the names and entities of the module.
`USE` then enters what the user requested into the *user's own* scope
(`useModule` in `sema/use.go`). Each entry is a copy of the module's
symbol, marked `Symbol.Use` with its module and its remote name, under the
local name that the user specifies. Being in the user's own scope is what
the standard's rules require:

- A use-associated name hides a host's name with the same spelling (section
  12.1.2.2.1 of the standard).
- A later type statement or DIMENSION statement for the name finds it there
  and is `USEATTR`, because only the module may declare what it is.
- COMMON or EQUIVALENCE of the name is `USECOMMON`.

Each kind of entity is entered in its own way:

- A **variable** is reached through the user's own view of the module's
  section (`Unit.UsedBlocks`). The user's MACRO file contributes to
  `$MOD$SHAPES` as the user of any COMMON block does, with the size from the
  `PSECT` line, and names the variable at its offset from the `AT` line,
  under the user's local name:

  ```text
  	.PSECT	$MOD$SHAPES,PIC,OVR,REL,GBL,SHR,NOEXE,RD,WRT,LONG
  $MOD$SHAPES.$BASE:
  	.BLKB	8

  TOUR.STEPS = $MOD$SHAPES.$BASE		; STEPS, in module SHAPES's variables
  ```

  The rename `STEPS => MOVES` costs nothing at run time: it is the user's
  name for the same bytes.
- A **type** is the module's own `Structure`, one object however many paths
  reach it, because `sameType` (section 30) compares definitions by identity
  (`readType`; the compilation keeps one table of the types that its module
  texts supplied).
- A **module procedure** is a symbol with an explicit interface (the body in
  the text) and a link name (the `LINK` line). Every call is checked against
  the interface, as for an internal procedure.
- A **generic name or operator** brings its specifics with it, as the
  user's copies of them.

`SHIFT` shows why that last rule matters. `SHIFT_BOTH` and `SHIFT_X` are
PRIVATE, so the user may not name them. But the user may call them through
the public generic `SHIFT` (section 5.2.3 of the standard). So the module's
text carries them, the user's copies are *hidden* (`Unit.hidden`: in the
scope, but not under any name that the program can write), and resolution
(section 28) selects one as usual:

```text
	CALLS	#3,G^SHAPES.SHIFT_BOTH
	...
	CALLS	#2,G^SHAPES.SHIFT_X
```

`PRIVATE` stopped the user from writing the name; it never stopped the call.

### PUBLIC, PRIVATE, ONLY, and related rules

Access belongs to a *name in a module*, not to an entity
(`sema/access.go`). The default of a module is PUBLIC, unless a bare
`PRIVATE` statement specifies otherwise, as in SHAPES. Statements and
attributes then mark names one by one. `resolveAccess` settles them once the
module's procedures and generics are known, so `PRIVATE :: SHIFT_X` can
appear before `SHIFT_X` is defined. The checks are those of the standard:

- A public entity may not be of a private type (`ACCESSTYPE`).
- A public module procedure may not have an argument or value of a private
  type (`ACCESSPROC`).
- A public namelist group may not have a private item (`ACCESSNML`).
- A public type may not have a component of a private type, unless its
  components are PRIVATE (`ACCESSCOMPONENT`).
- A type with a PRIVATE statement in its definition is a type whose
  components and constructor only its module may use (`COMPPRIVATE`
  elsewhere).

A user's `ONLY` list and renames choose among the public names. Several
USE statements for one module in a unit are combined as section 11.3.2 of
the standard specifies (`useRequest`):

- If any USE has no ONLY, the unit receives everything, with all the
  renames together.
- If all of them have ONLY, the unit receives the union of the lists.

When two USE statements supply the same local name, there are two cases:

- If both reach the same entity through different paths (module M
  re-exports the `X` of J, and the unit uses both J and M), it is one name.
  Every copy carries the *origin* of its entity, the module that defined it
  and its name there (`entityOrigin`), and two copies with the same origin
  are one.
- If they reach different entities, the standard makes it an error only
  when the program uses the name (section 11.3.2 of the standard). So sema
  marks the name ambiguous, and reports nothing until `lookup` finds a
  reference:

```text
%FORT-E-USEAMBIG, N can't be referenced here: the modules A and B each give an entity of that name
  at line 10 of AMB.F90
    print *, n
  -----------^
```

Generic names are the exception that the standard makes. Generics with the
same name from several modules are combined into one, and `checkGenerics`
(section 28) holds the combined list to the rules of section 14.1.2.3 of the
standard in the user. So the SWAPs of two modules that cannot be
distinguished are reported at the second USE.

### Modules that use other modules

The text of a module is *self-contained*. It carries everything that its
users can reach, including what it obtained from other modules, with a
`FROM` line naming the origin of each such entity. A user of M needs the
file of M and no other, even when M re-exports the types of J. If the user
also uses J, the file of J is read too, and its `POINT` and the one that M
passed on are the same `Structure`, matched by origin. If the two files
disagree about it (J was recompiled with a changed POINT, and M was not),
the user receives `MODSTALE`, naming both. That is the one error that can
explain all the others that such a mixture would cause.

A module cannot use itself, directly or through others (`MODCYCLE`). In one
file, a module must come before its users (`MODLATER`, naming the line where
it is), because the compiler reads a file once, from the top, as the
standard expects of a processor.

### Separate compilation and consistency checks

`MODNOTFOUND` is the error that a user compiled before its module receives.
It lists every place that `fortranModules` searched:

1. the module directory of this compilation (`/MODULE`, or else the default
   directory where the MACRO file goes)
2. the directory of the source
3. the directories of `/MODULE_PATH`, or the translations of
   `FORT$MODULES`

In each case, each name is also tried on the host:

```text
%FORT-E-MODNOTFOUND, no module file for SHAPES found in .../nf/shapes.f90$mod,
    .../nf/SHAPES.F90$MOD, shapes.f90$mod, SHAPES.F90$MOD
```

Before reporting the error, the search checks one more place (Phase 113):
the govax definition modules, each of which is also a module that can be
used as `STARLET_` followed by its name without the `$`. `starletModule`
wraps the `sysdef` text for `$SSDEF` in `MODULE STARLET_SSDEF` and
`END MODULE` and compiles it, so the text of the module is the compiler's
own, as if a file had been written. It holds constants, structures, and
external procedures, but no object, so a user's object refers to no stamp
of it. Adding it revealed a gap that every module had: an external
procedure declared only by an EXTERNAL statement or attribute, as the
services in `$SYSSRVNAM` are, was neither written in the module's text nor
reached by a USE (`externals` in `modwrite.go`, and `useEntity`).

Two rules make separate compilation behave correctly. First, a module file
is written only when its contents change (`writeModuleFiles`, which compares
`sema.ModuleDigest`, a SHA-256 of the text without its COMPILER and SOURCE
lines). So an edit to the body of a module procedure, which changes nothing
that a user can see, leaves the date of the file (or its version on a
volume) unchanged, and a procedure that rebuilds whatever is older than its
inputs rebuilds only the module. A compilation with an error writes no
module file.

Second, the objects must agree. A user's code contains offsets and sizes
taken from the text. Linked with the object of a module that has since
changed (a variable added before `MOVES`, for example), it would silently
read the wrong bytes. VMS shareable images have GSMATCH for this; modules
receive a *stamp*. Each module with an object (one with variables or
procedures, indicated by the `OBJECT` line) defines a global symbol named
for the digest of its text (`sema.StampName`, `writeStamps` in codegen), and
each user's object refers to it:

```text
$MOD$SHAPES.2018EFBA == 0		; this module's stamp, which its users' objects refer to
...
	.EXTRN	$MOD$SHAPES.2018EFBA	; the stamps of the modules used
```

If you change the module's interface, compile and assemble it, and link it
with the user's old object, LINK cannot find the symbol that the user
requested:

```text
%LINK-W-NUDFSYMS, 1 undefined symbol:
%LINK-I-UDFSYM, 	$MOD$SHAPES.2018EFBA
```

That costs nothing at run time (the symbol is an absolute 0 that nothing
reads), and required no change to LINK. A module of only types, constants,
and interfaces has no object, so its text has no `OBJECT` line, and its
users refer to no stamp.

One of a unit's options does matter to its users: `/G_FLOATING`.
`sema.Type` records REAL\*8, not D or G, which is a choice made per unit
(section 11). A module compiled `/G_FLOATING` and used by a
`/NOG_FLOATING` unit would pass it G values to read as D. So a USE across
the two is `MODFORMAT` when the module has a REAL\*8 or COMPLEX\*16 entity
anywhere (`formatMatters`). Every other option is written into the text as
the sizes and offsets that it produced, and so cannot disagree.

### Use association compared with host association

The host association of section 28 and the use association of this section
both make the names of another unit visible. It is worth seeing why the
compiler implements them so differently:

- A host and its internal procedures are compiled together, in one pass
  over one file, and an internal procedure may reach the *frame* of its host
  (R10). So host association is a scope chain, with `find` walking outward,
  and nothing is copied.
- A module may have been compiled anywhere, by another run of the compiler.
  It has no frame, only static storage and global names, and its user must
  be able to rename, restrict, and combine what it takes. So use association
  copies: the entities of the module become the user's own names, read from
  a text, placed by its comments, and checked against other copies by
  origin.

The scope chain then works exactly as before, because a use-associated name
is simply local.

### Findings from the test programs

The test programs are as follows:

- `moddata.f90`, `modprocs.f90`, and `modaccess.f90` in
  `testdata/fortran90`, each a module and its users in one file
- `testdata/fortran90/modules/standard`, the standard's own examples
  (sections 11.3.3 and 12.1.2.2.2 of the standard) made to run
- `modules/polys`, a library of three modules in a chain, a re-exporting
  module, a user with ONLY and a rename, and a fixed-form `/NOF90` user

Each multi-file program is compiled in every order that its `compiles.txt`
allows, and linked in every order that its `links.txt` lists, in every mode,
and gfortran produces the same output.

Building them up found the seams that you might expect between the module
machinery and what existed before:

- A SAVE of a module variable was rejected as if it were a COMMON member
  (`SAVECOMMON`).
- An allocatable array of a module had no descriptor in its section.
- Interface bodies in the text of a module that named the module's own types
  had no host in which to find them.
- Unrelated to modules, two code generator names collided (`$Fn` was used
  for both the block of a FORMAT and a floating constant, which is now
  `$KFn`).
- The lexer read the period in `.AT. 2.0` as part of a number.

Each is covered by a test of its own (`internal/fortran/modprograms_test.go`).

## 32. Fortran 90: pointers and aliasing (Phase 107)

A FORTRAN-77 variable *is* its storage: a name and a place in `$LOCAL`, a
common block, or a frame, and every reference to the name reaches that
place. A dummy argument was already a little different (section 12: its
place is wherever the caller's argument list specifies), but the
association was fixed for the whole call. A Fortran 90 *pointer* is a
variable whose place can change while the program runs: `P => T` makes P
stand for T, a later `P => U` makes it stand for U, and `NULLIFY (P)` makes
it stand for nothing. That one idea places a demand on every pass:

- Sema must decide, at each mention of P, whether the program means the
  pointer or the object that it points at.
- The IR must reach a target through an address that it loads.
- FTNRTL must allocate memory that belongs to no variable.
- The optimizer, which until now could see every place that a store might
  change, must reason about a store through an address that it cannot see.
  The TARGET attribute exists for this purpose.

The program that this section follows builds a linked list and walks it:

```fortran
program tour
  type node
    integer :: value
    type(node), pointer :: next
  end type node
  type(node), pointer :: head, p
  integer, target :: t
  integer, pointer :: q
  integer :: i, k, total
  nullify (head)
  do i = 1, 3
    allocate (p)
    p = node(i * 10, head)
    head => p
  end do
  total = 0
  p => head
  do while (associated (p))
    total = total + p%value
    p => p%next
  end do
  t = 1
  k = 2
  q => t
  do i = 1, 3
    q = q + k
  end do
  print *, total, head%next%value, t
end program tour
```

It prints `60 20 7`. Every listing in this section is the govax
`/OPTIMIZE` output.

### Three pointer representations

The storage of a pointer holds the location of its target, in the smallest
form that can express it (Decision 12 of the plan):

- A pointer to a scalar of any type except CHARACTER is a **longword**: the
  address of the target, or 0 when it points at nothing (*disassociated*).
- A CHARACTER pointer is a **class S descriptor**, 8 bytes: the length and
  address of the target, exactly what a CHARACTER dummy argument receives
  (section 12). So a pointer passed to such a dummy passes its own
  descriptor.
- An array pointer is a **class NCA descriptor** (section 29), with POINTER
  0 when it is disassociated. It is the same size that an allocatable array
  has: 20 bytes plus 12 for each dimension.

`sema.Symbol.Pointer` marks a pointer, `ArrayPointer` marks an array
pointer, and `PointerSize` is the size of its storage. The storage map shows
what each one is:

```text
; Storage map for TOUR, the main program
;   HEAD   TYPE(NODE), POINTER  $LOCAL+0   TOUR.HEAD
;   P      TYPE(NODE), POINTER  $LOCAL+4   TOUR.P
;   T      INTEGER              $LOCAL+8   TOUR.T
;   Q      INTEGER, POINTER     $LOCAL+12  TOUR.Q
...
;   Type NODE, 8 bytes
;     +0     VALUE  INTEGER
;     +4     NEXT   TYPE(NODE), POINTER
```

A NODE is 8 bytes because NEXT is an address, not a NODE. That is why a type
may refer to itself only through POINTER (TYPESELF otherwise). Every walk
over the fields of a structure that would follow the type of a field
(laying it out, comparing two types, or writing the text of a module) stops
at a pointer component, which may lead back to the structure being walked.

Fortran 90 calls the status of a pointer *undefined* until something sets
it. All govax pointers start disassociated, which is the Fortran 95 rule:

- Static storage starts at zero.
- A pointer in a stack frame (in a RECURSIVE or AUTOMATIC unit, or the
  pointer value of a function) is cleared at every entry point
  (`clearPointers` in `ir/lowerpointer.go`, called where
  `clearAllocatables` fills in descriptors).
- The pointer components of records in a frame are cleared too
  (`Structure.PointerOffsets`, at any depth; `clearRecords` loops over an
  array of such records).
- The memory that ALLOCATE creates for a type that contains pointers is
  cleared by the clear flag of FTNRTL, described below.

The price is a few CLRL instructions per entry. The gain is that
`ASSOCIATED` gives a meaningful answer from the first statement.

### Pointer or target: interpreting a mention

`P = 5` changes the target of P, and `P => T` changes P. The parser cannot
tell which one a mention means (it reads `P` in either case), so sema
decides by where the mention appears, just as it decides whether `X(1:3)` is
a substring or a section (section 27):

- In `=>`, NULLIFY, ASSOCIATED, ALLOCATE, and DEALLOCATE, and as the actual
  argument to a pointer dummy, a mention means the pointer.
- Everywhere else (an expression, the left side of `=`, an I/O list, an
  internal file, or an actual argument to any other dummy) it means the
  target.

Sema keeps the mention as a `Var` of the pointer's symbol in both cases. The
IR sees the `Pointer` flag of the symbol, and sends the second kind to
`pointerTargetMem`: a `Mem` whose `Ptr` is the longword of the pointer (or,
for a CHARACTER pointer, the POINTER of its descriptor). VAX deferred
addressing does the rest:

```text
;   19      total = total + p%value
	ADDL2	@TOUR.P,R6
```

`@TOUR.P` is the longword at P, used as an address: the target. The IR's
`Mem` already had a run-time address form for dummies and descriptors, so
nothing downstream of `symbolMem` had to learn anything new. Every
expression, assignment, I/O item, and actual argument that worked on a
variable works on the target of a pointer. Passing a pointer to an ordinary
dummy is `PUSHAL @P`, the address of the target, at no cost.

The elements of an array pointer are reached as those of an assumed-shape
dummy are (section 29), through every stride, because its target may be a
section. `Symbol.Strided` indicates this for both. Every place that once
asked "is this array assumed-shape?" to decide how to reach an element, or
whether the array is known to be contiguous, now asks `Strided`. The
descriptor *is* the storage of the pointer, so, unlike an assumed-shape
dummy, there is no copy at entry.

### Pointer assignment

`sema.PointerAssign` checks the rules of section 7.5.2 of the standard:

- The left side is a pointer (NOTPOINTER).
- The right side is a variable whose base is a TARGET or a pointer
  (NOTTARGET), and not a section with a vector subscript (VECTORTARGET).
- The two sides have the same type, kind, and rank, and the same length
  when both lengths are constants (POINTERTYPE).

Lowering then does one of three things:

- For a scalar, it stores the address. `q => t` is `MOVAL TOUR.T,TOUR.Q`,
  and `head => p` copies the longword of one pointer into another,
  `MOVL TOUR.P,TOUR.HEAD`.
- A CHARACTER pointer receives its header and then its address.
- The descriptor of an array pointer is filled in (`arrayPointerAssign`),
  either from that of another pointer (`copyDescriptor`) or by describing
  the target (`describeTarget`, using `fillNCA`, the same routine that
  builds the descriptor passed to an assumed-shape dummy):

```fortran
  integer, target :: m(3, 4)
  integer, pointer :: row(:)
  row => m(2, :)
```

```text
;    6    row => m(2, :)
	MOVAL	ROWS.M+4,ROWS.ROW+4	; POINTER: M(2,1)
	MOVL	#12,ROWS.ROW+20		; the stride: a column, 12 bytes
	MOVL	#1,ROWS.ROW+24		; bounds 1 to 4
	MOVL	#4,ROWS.ROW+28
	SUBL3	#12,ROWS.ROW+4,ROWS.ROW+16	; A0, element 0
	MOVL	#16,ROWS.ROW+12		; the size in bytes
```

(The comments were added for this tour; the compiler's own comments are
those of the storage map.) The elements of ROW are now M(2,1), M(2,2), ...,
12 bytes apart, and `ROW = ROW * 10` changes the second row of M without
copying a byte. The remaining rules are as follows:

- A pointer to a whole array keeps the bounds of the array. A pointer to a
  section counts from 1, as the standard specifies.
- `P => P(9:1:-1)` describes its target from P itself, so the description is
  built in a temporary first and then copied in.
- `NULLIFY` stores 0 in the address, or in the POINTER of the descriptor.
- `ASSOCIATED(P)` tests that value. `ASSOCIATED(P, T)` compares addresses,
  and, for arrays, the whole description: POINTER, each stride, and each
  extent. A target with no elements is never associated (answer 4 from the
  author, which is also the choice of gfortran).

### Allocated pointer targets

`ALLOCATE (P)` gives a pointer a target of its own. An array pointer goes
through the `FTN$ALLOCATE` routine of Phase 104 with a new flag. A scalar
pointer goes through a new routine, because there is no descriptor to fill
in, only a longword:

```text
;   12      allocate (p)
	PUSHL	#8			; a NODE's size
	PUSHL	#6			; flags: a pointer's (2), cleared (4)
	PUSHAL	TOUR.P			; where the address goes
	CALLS	#3,G^FTN$ALLOC_SCALAR
```

Flag 2 indicates that the block belongs to a pointer, and flag 4 indicates
that the type contains pointers, so the block is cleared and the NEXT of the
new node starts disassociated.

The memory of an allocatable array has one owner, the array, and DEALLOCATE
always frees the whole of it. The memory of a pointer has no owner. `P => A`
makes P point at an allocatable array, at a TARGET local, or into the middle
of another pointer's block, and `DEALLOCATE (P)` of any of those would hand
LIB$FREE_VM memory that it never allocated. The standard calls that
undefined, and most compilers damage the heap. FTNRTL detects it (open
question 1 in the plan, answer 1 from the author). A block created for a
pointer has an 8-byte header before its first byte, which holds:

- a mark: the address of the header itself, XORed with `PTR_MARK`, so that a
  copied header does not pass
- the size that was requested

`FTN$DEALLOC_SCALAR`, and `FTN$DEALLOCATE` with the pointer flag, check the
following in `CHECK_BLOCK` (in `ftn_alloc.mar`), and signal the new
`%FOR-F-BADDEALLOC`, FOR number 304, if any check fails:

- that the header can be read (PROBER: a TARGET may be the first thing in a
  program's storage)
- that the mark is correct
- that the target is the whole block (and, for an array, contiguous and in
  order)

The blocks of allocatable arrays have no header, so a pointer to one is
also detected.

### Pointer components and located cells

`HEAD%NEXT%VALUE` goes through two pointers on its way. The lowering
function `fieldPlace` (the `fieldMem` of section 30, renamed) walks the
path. At each pointer component, the place so far is the longword of a
pointer, which it loads, and the walk continues from offset 0 there:

```text
;   20      p => p%next
	MOVL	TOUR.P,R0
	MOVL	4(R0),TOUR.P
```

The scalar case was that simple because a scalar pointer component is a
longword at an offset. An *array* pointer component is a descriptor at an
offset, and here the design of Phase 104 pushed back. The IR reached every
descriptor, in some 90 places (elements, sections, bounds, the extents of
the scalarizer, `=>`, ALLOCATE, ASSOCIATED), as a *cell*,
`Mem{Cell: c, Offset: n}`. Rather than teach each of those places a second
way, Phase 107 made the following changes:

- In sema, a reference to such a component is a symbol of its own
  (`componentPointer` in `sema/pointercomp.go`: `H%V` is read as a named
  array pointer would be).
- In the IR, it is a **located cell**: a cell with no storage, only a
  statement of where its storage is. `Cell.At` is the place of a record,
  `Cell.Base` is an address in a temporary, and `Cell.Arg` is the address of
  an argument.

Every descriptor routine works on a located cell unchanged.
`resolveLocated` in `ir/locate.go`, run once a routine has been lowered,
rewrites each place that names a located cell into its real place, so
neither the optimizer nor the code generator ever sees one. The same
technique later supported pointer dummies and pointer results.

### Pointer dummies and results

A pointer dummy receives **the address of the caller's own pointer** (answer
5 from the author), either its longword or its descriptor. So the callee's
`=>`, NULLIFY, ALLOCATE, and DEALLOCATE change the caller's pointer, with
nothing to copy back:

```fortran
  subroutine push (head, v)
    type(node), pointer :: head
    integer, intent(in) :: v
    type(node), pointer :: new
    allocate (new)
    new%value = v
    new%next => head
    head => new
  end subroutine push
```

```text
;   13      new%next => head
	MOVL	LISTS.PUSH.NEW,R0
	MOVL	@LISTS.PUSH.HEAD(AP),4(R0)
;   14      head => new
	MOVL	LISTS.PUSH.NEW,@LISTS.PUSH.HEAD(AP)
```

`@HEAD(AP)` is the caller's pointer. `CALL PUSH (LIST%NEXT, 6)` passes the
address of a component in a node, `PUSHAL 4(R0)`, so the new node goes in
the middle of the list. An array pointer dummy is the third kind of located
cell, `Cell.Arg`. Such a call needs an explicit interface (EXPLICITREQ),
because the caller must know to pass the pointer and not its target. The
module text, which had recorded the type of a dummy but not its POINTER
attribute, was extended to record it (a user passed PUSH the target until it
did).

A pointer *result* returns an association, not a value:

- A scalar pointer result returns its address in R0.
- A CHARACTER pointer result returns its descriptor in R0 and R1.
- An array pointer result returns its descriptor through a hidden first
  argument that the caller provides, and the function fills it in.
  `clearPointerResult` clears it at entry, so a function that sets nothing
  returns a disassociated pointer.

In the caller, each reference becomes a pointer that belongs to the
statement (`pointerValue`), a temporary longword or descriptor. After that,
it is a pointer like any other: a target in an expression, and, in
`P => F(X)`, the copy of one pointer into another.

### Overlap with pointers

The overlap analysis of section 27 decides whether the loops of an array
assignment may read what they have already written. A pointer makes the
answer "maybe" more often: in `A = P + 1`, P may point into A. `mayShare` in
`sema/overlap.go` now knows that a pointer may share storage only with the
following, when they are of a type that it may meet:

- another pointer
- a TARGET (including a dummy)
- anything in COMMON

So `A = P` receives a temporary when A is a TARGET, and does not when A is
not a TARGET. A run-time test of the two address ranges, which would be
cheaper than a temporary when they do not overlap, was considered in Phase
110 and left for later (section 35).

### The purpose of TARGET

The optimizer of section 16 keeps a value in a register across a statement
only if nothing that the statement does can change the value's storage. A
store to `$LOCAL+8` cannot change `$LOCAL+20`. The places analysis
(`opt/places.go`) knows both places, compares them, and concludes so. A
store through a pointer, however, is a store to an address that the
compiler does not know. Until the seventh subtask of the phase, the
analysis called such a place `UnknownRegion`, which conflicts with
everything: after `Q = Q + K`, every variable in the routine had to be read
from memory again. That is correct, but slow, and in a loop that walks a
list it is most of the loop.

The standard's answer is the TARGET attribute. A pointer may point only at a
TARGET (or a part of one), at memory created by ALLOCATE, or at another
pointer's target, and only at a value of its own type. So a variable
without TARGET can never be changed through a pointer, and the optimizer may
rely on that. Subtask 7 made that the rule:

- The lowerer marks each place that it reaches through a pointer with the
  type that the pointer points at (`ir.Mem.Pointee`, shown in the IR dump as
  `@(P){=>INTEGER}`), so the optimizer does not need to recognize the form of
  the address, which its own passes rewrite.
- `places.go` makes a marked place a `PointerRegion` of that *class*.
  `PointersMayMeet` in `sema/pointerclass.go` defines the classes: an
  intrinsic type by kind, every CHARACTER length as one class, and a derived
  type by `sameType`. A record meets any class to which one of its
  components belongs, at any depth.
- A `PointerRegion` place conflicts with the following, and with nothing
  else:
  - another `PointerRegion` of a class that may meet it
  - any TARGET of such a class, and anything that shares its storage by
    EQUIVALENCE (`Place.Targets`, from `findTargets`)
  - all of COMMON except the block of a module. Another unit may declare a
    TARGET in a common block, but the variables of a module are judged by
    their own attributes, which every user sees.
  - an unknown place
- Any call may change a `PointerRegion`.

This is the difference that it makes:

```fortran
program alias
  integer, target :: t
  integer, pointer :: q
  integer :: i, k, n, total
  read (*, *) n, k, t
  q => t
  total = 0
  do i = 1, n
    q = q + k
    total = total + t
  end do
  print *, total, t
end program alias
```

```text
	MOVL	ALIAS.Q,R6		; Q's target's address, once
	MOVL	ALIAS.I,R7
	MOVL	ALIAS.TOTAL,R8
	MOVL	ALIAS.K,R10		; K, once
ALIAS.$3:				; DO (line 8)'s body
;    9      q = q + k
	ADDL2	R10,(R6)
;   10      total = total + t
	ADDL2	ALIAS.T,R8
;   11    end do
	AOBLEQ	R9,R7,ALIAS.$3
```

K, which has no TARGET attribute, stays in R10 for the whole loop, although
every iteration stores through Q. T is a TARGET of the type of Q, so the
store may have changed it, and it is read from memory each time. That is
correct: Q points at T, and given `3 2 1`, the program prints `15 7`. Had T
been declared without TARGET, `q => t` would be NOTTARGET, and the compiler
would have been free to hold T in a register too.

That is the whole bargain. The programmer states, with TARGET, which
variables a pointer may reach, and the compiler keeps every other variable
fast. A program that points where the standard does not allow (for example,
through EQUIVALENCE to a non-TARGET in another unit, or by passing the
address of a non-TARGET to MACRO code that keeps it) gets what it asked for.
[Section 9](FORTRAN-MANUAL.md#9-the-optimizer-optimize) of the FORTRAN
manual lists this among the rules that `/OPTIMIZE` takes at their word.

Two smaller choices are worth knowing:

- A TARGET is judged by its type whether or not the unit ever points at it,
  rather than only once a `=>` names it. A TARGET exists to be pointed at,
  and the bolder rule would have saved little.
- The forward and dead-code passes needed no change. They keep facts only
  about places with no address, so two pointers with places that look equal
  are never mistaken for one.

### Findings from the test programs

`testdata/fortran90` has a program for each subtask. Each was worked out by
hand, run in every mode and with both loaders, and produces the same output
on gfortran (`compare.py`):

- `pointers.f90`, `ptrarrays.f90`, `ptrcomps.f90`, `ptrcarr.f90`,
  `ptrdum.f90`, `ptrres.f90`, and `ptralias.f90`
- `ptralloc.f90`, with `ptrallocvms.f90`, the VMS-specific version, which
  checks the FOR numbers and the LIB$STAT_VM byte count
- the govax-specific `ptrclear.f90` (stale pointers counted, with the
  clearing switched off) and `ptrequiv.f90` (EQUIVALENCE with a TARGET,
  which Fortran 95 forbids and gfortran rejects)

`ptralias.f90` was also run against rules made too bold on purpose. When
TARGETs and COMMON were ignored, six of its cases printed wrong results
under `/OPTIMIZE`, and without the record half of the class rule, the
component case did.

The end-to-end programs are:

- `ptrstd.f90`, the standard's own examples of pointers, made to run
- `sparse.f90`, a sparse matrix of linked rows with defined operators
- `modules/concord`, a concordance over four files, with a queue module and a
  tree module whose recursive procedures take pointer dummies, compiled in
  four orders

Along the way, the pointer work found older seams:

- The lexer read the two colons of `A(::2)` as `::`.
- The places analysis mistook the descriptor of an array pointer for that of
  an allocatable array, so a store through the pointer was assumed to leave
  every named variable unchanged.
- FTNRTL contained `XORL3 #PTR_MARK,R3,(R3)+`, which reads R3 in the same
  instruction that autoincrements it (UNPREDICTABLE, according to the
  architecture).
- INTENT(IN) rejected a store *through* a pointer component of a dummy,
  which changes only the target.
- In `sparse.f90`: a bound read from a component of a dummy (`Y(A%N)`), an
  array operand of a defined operator, an array value of a defined
  assignment, and ASSOCIATED of the value of a pointer function.

Each is covered by a test of its own.

Not yet supported: a CHARACTER pointer whose length is known only at run
time. (`NULL()` and default initialization came with Fortran 95, in
section 37.)

## 33. Fortran 90: the intrinsic procedures (Phase 108)

VAX FORTRAN had about 160 intrinsic function names, nearly all of them one
idea in several types. SQRT of a REAL\*4 is `MTH$SQRT`, and SQRT of a
REAL\*8 is `MTH$DSQRT`, and a reference selects its row by the type of its
argument (section 11). Fortran 90 adds about sixty more names of a
different kind:

- Some are trivial (`ACHAR` is `CHAR`).
- Some are a loop (`LEN_TRIM`).
- Some produce a value of a length that nobody knows until the program runs
  (`TRIM`, `REPEAT`).
- Some concern the bits of a number rather than its value (`EXPONENT`,
  `NEAREST`, `TRANSFER`).
- Four are subroutines that read the clock and generate random numbers.

Every one of them may receive its arguments by keyword, and every elemental
one works on arrays. The compiler's question for each reference is the same
as before, *how should this be computed?*, but the answers now range from
"it is a constant" to "it is a call that allocates memory for the program",
and choosing well is most of the work.

The section follows a short program:

```fortran
program tour
  character(len=12) :: name = 'Ada   '
  character(len=12) :: right
  integer :: n, k
  real :: x
  n = len_trim(name)
  print *, '[', trim(name), ']', n
  right = adjustr(name)
  print *, '[', right, ']'
  x = 6.5
  k = ceiling(x) + exponent(x)
  print *, k, transfer(x, 0)
end program tour
```

```text
[Ada]           3
[         Ada]
         10       16848
```

6.5 is 0.8125 × 2\*\*3, so its EXPONENT is 3 and its CEILING is 7. 16848 is
^X41D0, the F_floating value 6.5 read as an integer. Every compiled listing
below is the govax `/OPTIMIZE` output.

### One table, three uses

The table of section 11 (`sema/intrinsics.go`) is still the whole story: the
Fortran 90 names are more rows, in `fortran90Table`, not more code paths. A
row now has eight columns:

```text
-      INDEX    2,3 CH  I4  INDEX  E STRING,SUBSTRING,BACK?
ISHFTC JISHFTC  2,3 I4  I4  SHIFTC E I,SHIFT,SIZE?
TRIM               -  1   CH  CH  TRIM T STRING
SCALE              -  2   *   *   MODEL E X,I
TRANSFER           -  2,3 *   *   TRANSFER T SOURCE[*],MOLD[*],SIZE?
```

The generic and specific names, the argument count, the types, and *how*
are the columns from section 11. The seventh column is the standard's class
(E for elemental, I for inquiry, T for transformational). The eighth column
lists the names of the dummy arguments, taken from section 13.13 of the
standard for its functions, and from the HP Fortran manual for the DEC
functions (`SIND (X)`, `ZEXT (X)`). In that column:

- `?` marks an optional dummy.
- `...` after the `A2` of MAX indicates that more arguments follow, by
  position only.
- A rank in brackets states what the dummy of a transformational function
  accepts (`MATRIX[2]`; `ARRAY[]`, any array; `SOURCE[*]`, anything).

The table is read in three ways:

- **To type a reference**: the types of the arguments select a row, as
  before.
- **To order keyword arguments**: `keywordSlots` (`intrinsickeys.go`) puts
  `IAND (J = 3, I = 5)` into the order of the dummies, with a gap for an
  omitted optional dummy. Phase 103 wrote the same logic for a program's own
  procedures with an explicit interface; the interface of an intrinsic is
  its row. A specific name uses the dummies of its generic name
  (`dummiesOf`).
- **To resolve a generic name that extends an intrinsic** (section 28): the
  ranks in the eighth column tell `takenByIntrinsic` whether a program's
  specific `SUM` of a scalar can be distinguished from the intrinsic `SUM`
  of an array.

The four intrinsic subroutines and MVBITS have a small table of their own
(`intrinsicsub.go`), read by the same `keywordSlots`.
`CALL DATE_AND_TIME (VALUES = V)` becomes a call with three null arguments
and V fourth, and no explicit interface is required, because the table
serves as one.

Names that exist only in Fortran 90 are intrinsic under `/F90`. Under
`/NOF90`, they are intrinsic only when an INTRINSIC statement names them, so
an old program with its own function called `TRIM` keeps it
(`TestNoF90Unchanged`). Where VAX FORTRAN and the standard disagree on a
result, the setting decides. IBITS, IBCLR, and ISHFTC of an INTEGER\*2
return INTEGER\*4 according to the 1988 manual, and the kind of I according
to the standard. So, under `/F90` only, `iKindFunctions` converts the other
arguments to the kind of I before a row is chosen.

### Four ways to compute an intrinsic

The *how* column of each row names one of four forms, and a reference may
use a cheaper form than its row specifies when its arguments allow:

1. **A constant.** When every argument is constant, the reference is
   folded, by the same Go code that the constant evaluator uses
   (`constfuncs.go`). So a PARAMETER, the initial value in a type statement,
   a DATA value, or a declared length may call it:
   `PARAMETER (N = LEN_TRIM (TITLE))`,
   `CHARACTER (LEN = 3) :: RULE = REPEAT ('-', 3)`. Section 7.1.6.1 of the
   standard specifies which functions an initialization expression may
   call. The folding uses the same code in an executable statement, so
   `LEN_TRIM ('AB  ')` there is the constant 2.
2. **In line**, when a few instructions can do the work. `LEN_TRIM` is a
   backward loop (the VAX has no SKPC that runs from the end), `CEILING` is
   a truncation and a correction, and `EXPONENT` is an EXTZV.
3. **A call to FTNRTL**, when the work is a real loop, needs memory, or
   must signal: `ADJUSTL`, `REPEAT`, `SCAN` of a set, `NEAREST`,
   `DATE_AND_TIME`. The new FTNRTL routines are written in MACRO, like the
   rest of it (section 14), and its transfer vector grew from GSMATCH 1,25
   to 1,30.
4. **A call to MTHRTL**, for a numeric function that MTHRTL already has: a
   REAL `MODULO` is `MTH$AMOD` (or the routine for its kind) and a
   correction. The MTHRTL vector is that of VMS, so a function that it
   lacks (SQRT of COMPLEX(16), or the model functions) belongs to FTNRTL,
   built on the MTHRTL H_floating routines: `FTN$CHEXP` uses `MTH$HEXP` and
   `MTH$HSINCOS`.

`LEN_TRIM`, compiled in line, is line 6 of the program. The address of the
string is in `$T1`, and the length counts down in R6 until it reaches 0 or a
character that is not a blank:

```text
;    6    n = len_trim(name)
	MOVAB	TOUR.NAME,TOUR.$T1
	MOVL	#12,R6
	BRB	TOUR.$1
TOUR.$2:
	SUBL3	#1,R6,R0
	CMPB	@TOUR.$T1[R0],#32
	BNEQ	TOUR.$3
	DECL	R6
TOUR.$1:
	TSTL	R6			; from line 6
	BNEQ	TOUR.$2
TOUR.$3:
	MOVL	R6,TOUR.N
```

The loop is `search` in `ir/lowercharfuncs.go`, one routine for LEN_TRIM,
and for SCAN and VERIFY of a one-character constant SET, in either
direction. They differ only in the character compared, in whether a match
or a mismatch stops the loop, and in which end the loop starts from.

Line 11 shows something about forms that matters to the optimizer. CEILING
is written as ordinary IR (a conversion to a longword, a comparison, and an
add), and EXPONENT reads the bytes of X from memory. In the main program,
where forwarding (section 16) knows that X is 6.5, the first is folded and
the second is not:

```text
;   11    k = ceiling(x) + exponent(x)
	MOVL	#7,TOUR.$T3
	MOVL	#^X000041D0,TOUR.$T5	; 6.5
	EXTZV	#7,#8,TOUR.$T5,R0
	MOVL	R0,TOUR.$T1
	BEQL	TOUR.$11
	SUBL2	#128,TOUR.$T1
TOUR.$11:
	ADDL3	TOUR.$T1,#7,TOUR.K
```

In a subroutine, where X is a dummy, both are code:

```text
;    4    k = ceiling(x) + exponent(x)
	CVTFL	@WHOLE.X(AP),R6
	CVTLF	R6,R0
	CMPF	@WHOLE.X(AP),R0
	BLEQ	WHOLE.$1
	INCL	R6
WHOLE.$1:
	MOVF	@WHOLE.X(AP),WHOLE.$T2
	EXTZV	#7,#8,WHOLE.$T2,R0
	MOVL	R0,R7
	BEQL	WHOLE.$3
	SUBL2	#128,R7
WHOLE.$3:
	ADDL3	R6,R7,@WHOLE.K(AP)
```

`CVTFL` truncates toward zero. If the result, converted back to a REAL, is
below X, then X had a fraction and was positive, so 1 is added. (A value too
large to have a fraction converts back exactly, so the test is safe at every
magnitude that a longword can hold.) EXPONENT is the exponent field, bits 7
to 14 of the first word of an F_floating value, less the bias of 128, with 0
left unchanged: the VAX 0 is the one value whose field is 0.

An operation that the optimizer can see through can be folded, moved out of
a loop, and shared. An operation that goes through memory, or calls a
routine, usually cannot. That is a reason to prefer IR operations when an
intrinsic is cheap enough to express in them.

### TRIM without storage

`TRIM (S)` is a value whose length is known only when the program runs.
Phase 104 already had such values (section 29): a concatenation of them
produces a class D dynamic string, with memory from LIB$SGET1_DD that is
freed at the end of the statement. TRIM could be implemented that way, but
it does not need to be. `TRIM (S)` *is* `S (1 : LEN_TRIM (S))`, a
substring, and everything that accepts a CHARACTER value already accepts a
substring of run-time length: assignment, concatenation, comparison, an I/O
item, and an actual argument passed by descriptor. So lowering makes TRIM
the argument's own text with the length from LEN_TRIM, and no bytes move.
The I/O item on line 7 is the descriptor `$D2`, filled in from the count of
the loop and the address of NAME:

```text
	CVTLW	TOUR.$T3,TOUR.$D2
	MOVAB	(R6),TOUR.$D2+4
	PUSHAQ	TOUR.$D2
	CALLS	#1,G^FTN$IO_ITEM
```

ADJUSTL and ADJUSTR cannot be done in place, because they move the blanks.
However, their result has the length of the argument, so lowering gives them
a `$Tn` temporary of that length when it is known (`madeByRoutine`), and
FTNRTL writes into it:

```text
;    8    right = adjustr(name)
	PUSHAQ	TOUR.$D6
	PUSHAQ	TOUR.$D5
	CALLS	#2,G^FTN$ADJUSTR
	MOVC3	#12,TOUR.$T4,TOUR.RIGHT
```

The length of REPEAT is `LEN (S) × N`, which is known at compile time only
if both are constants. When it is not, the caller passes an empty class D
descriptor, and `FTN$REPEAT` obtains the storage itself, after checking N. A
negative count, or a length beyond the 65,535 characters that a descriptor
can hold, is a govax condition of its own, `%FOR-F-BADREPEAT`, FOR number
305. The descriptor is freed at the end of the statement, as for a
concatenation.

### Zero-length strings

Fortran 90 allows `CHARACTER (LEN = 0)`, and TRIM of blanks and
`REPEAT (S, 0)` produce zero lengths at run time. The run-time case needed
no work: MOVC3, CMPC5, descriptors, LIB$SGET1_DD, and the I/O of FTNRTL all
accept a length of 0. The declared case needed a decision, because inside
sema a CHARACTER type of size 0 already meant "a length not known at compile
time" (a passed-length dummy, or a substring with variable bounds). Rather
than add a third state beside "known" and "not yet known", a declared length
of zero is a length *known only at run time* whose expression happens to be
the constant 0 (`Symbol.ZeroLength`, using the `LengthExpr` of Phase 104).
Every path that handles run-time lengths handles it, and it has no storage.

A substring whose upper bound is below its lower bound is empty under `/F90`
(`emptySubstring`), and `/CHECK=BOUNDS` checks the bounds of a substring
only when it is not empty, as the standard specifies. Under `/NOF90`, both
are still errors, as in VAX FORTRAN.

### Model functions and bit manipulation

The standard describes a real number by a model,
`s × 0.f1f2...fp × b**e`. The formats of most processors only approximate
it (the IEEE denormals and infinities do not fit). The VAX formats fit it
exactly (`vaxfloat/model.go`):

- b is 2, and the hidden bit is f1.
- e is the exponent field less the bias (128 for F and D, 1024 for G, and
  16384 for H).
- p is 24, 56, 53, or 113.
- There is nothing below TINY and nothing above HUGE.

So every model function is an exact change to the fields of a value:

- EXPONENT reads the exponent field.
- FRACTION replaces it with the bias.
- SCALE adds to it.
- NEAREST adds 1 to, or subtracts 1 from, the bits below the sign, treated
  as one whole number.

EXPONENT and FRACTION are short enough to compile in line. The other five
are FTNRTL routines, with one entry per format (`FTN$SCALE_F`, `_D`, `_G`,
`_H`, and so on: twenty entries). The four entries of a function share its
code: each points R11 at the parameters of its format and branches to the
shared code.

```text
	.ENTRY	FTN$NEAREST_D,^M<R2,R3,R4,R5,R6,R7,R8,R9,R10,R11>
	MOVAB	FORMAT_D,R11
	BRW	NEAREST
	...
FORMAT_F:
	.LONG	7,8,128,255,24,1	; field position, size, bias, largest field,
FORMAT_D:				; digits, longwords
	.LONG	7,8,128,255,56,2
FORMAT_G:
	.LONG	4,11,1024,2047,53,2
FORMAT_H:
	.LONG	0,15,16384,32767,113,4
```

The code works on the longwords of X copied as integers, never with a
floating-point instruction, so a reserved operand cannot fault inside the
routine. A result beyond HUGE has to be an overflow that the program can
see, and the simplest honest way to produce one is to perform arithmetic
that overflows. The routine builds the largest exponent with the sign of X,
and doubles it with a MULx instruction, so a handler sees `SS$_FLTOVF_F`
exactly as it would from any instruction. A result below TINY is 0, as the
VAX underflow is with FU clear.

One more point about VAX words: the longwords of a floating-point value have
their halves swapped (the sign and exponent are in the first *word*), so the
carry of NEAREST runs from word to word, most significant first, with INCW
and DECW, rather than as a longword add.

Because a REAL\*8 is D or G depending on the unit (`/G_FLOATING`), the D
answers have 56 digits where those of an IEEE machine have 53:
`SPACING (3D0)` is 2\*\*-54 under D, and 2\*\*-51 under G. gfortran is the
witness only for REAL\*4 and G.

### TRANSFER: bytes, not values

`TRANSFER (SOURCE, MOLD)` is the bytes of SOURCE interpreted as the type of
MOLD. The compiler's job is never to interpret the bytes *as* anything. The
value is a temporary of the size of the result. The leading bytes of SOURCE
are moved in and the rest is cleared (`moveFilled`: MOVC3 and a CLRx when
the lengths are small constants, or the LIBRTL routine `OTS$MOVE5` with a
fill of 0 when they are not). The temporary is then read as the type of
MOLD. The standard leaves the tail undefined; govax makes it zero. In the
tour program, `TRANSFER (X, 0)` is two MOVL instructions:

```text
	MOVL	TOUR.X,TOUR.$T5
	MOVL	TOUR.$T5,TOUR.$T1
```

A REAL is moved with MOVL, not MOVF, so bits that form a reserved operand in
the format of MOLD pass through TRANSFER, and through an assignment of the
result to a REAL variable (`rawMove`), without a fault. A later computation
with them faults, as on any VAX. TRANSFER of constants is folded from the
bits that vaxfloat produces (`transferValue`), so it may supply the value of
a PARAMETER.

### The clock and random numbers

The four subroutines are calls to FTNRTL, each with a `_W` form for
INTEGER\*2 arguments:

- **DATE_AND_TIME** writes the date and time from `$NUMTIM` (milliseconds
  are hundredths × 10), and takes the time zone from the logical name
  `SYS$TIMEZONE_DIFFERENTIAL`, as VMS V6 and later define it: a signed count
  of seconds east of UTC, such as `"-18000"` for US Eastern Standard Time
  (checked by the author on VMS 7.1). govax defines it in the system table
  when the logical name database is created, from the host's offset
  (`lnm/timezone.go`), and FTNRTL translates it through LNM$FILE_DEV, so a
  process may define its own. Without a number there, ZONE is blanks and
  VALUES(4) is -HUGE.
- **SYSTEM_CLOCK** counts the hundredths of the system time (rate 100). The
  64-bit count of 100 ns units from `$GETTIM` is divided by 100,000 in two
  EDIV instructions, the high half first, so that the quotient fits in a
  longword.
- **RANDOM_NUMBER** generates values with the MTHRTL routine `MTH$RANDOM`,
  on a longword seed that FTNRTL keeps, so the sequence is the same on every
  host, and `vax.runtime.random` reaches it as it reaches RAN. One draw has
  24 bits, which is enough for F. D and G combine three draws, and H five,
  by Horner's rule from the last, with the last truncated to the bits that
  the format has left. Each step is exact, so no number rounds up to 1.0,
  which the standard forbids.
- **RANDOM_SEED** uses that one longword as the seed, so N = 1 (or 2 for
  INTEGER\*2, its two words). Every image starts at 1234567, a govax choice:
  the manuals suggest no value, and the RAN of the 1988 manual asks only for
  "a large, odd integer value". `CALL RANDOM_SEED ()` resets it.

MVBITS, which VAX FORTRAN already had, became the standard's version:
FROM may be any integer expression, and the subroutine is *elemental*. So
`CALL MVBITS (A, 0, 4, B, 4)` with arrays is a loop nest that calls
`FTN$JMVBITS` once per element, in array element order (`elementalCall`, the
scalarizer's loops around a CALL).

### Findings from the test programs

`testdata/fortran90` has a program for each subtask. Each was worked out by
hand, run in every mode, and produces the same output on gfortran
(`compare.py`):

- `keywords.f90`, `charfns.f90`, `numfns.f90`, `model.f90`, and
  `transfer.f90`
- `clockrand.f90`, which prints only what any processor must print: the size
  of the seed, a sequence repeated after PUT, and a count that does not go
  backward

The govax-specific answers are in three more programs:

- `modelvms.f90`: TINY and HUGE in each format, and every overflow caught
- `transfervms.f90`: the VAX bits, the zero tail, and a reserved operand
  passed through and back
- `clockvms.f90`: the numbers of the generator, worked out from its formula,
  and a time zone set by LIB$SET_LOGICAL

The end-to-end programs are `textfmt.f90`, a text formatter built from
INDEX, VERIFY, SCAN, ADJUSTR, REPEAT, and ACHAR, and `calendar.f90`, which
computes day numbers with MODULO and weeks with CEILING, packs dates with
MVBITS, and rotates them with ISHFTC. Over the whole Fortran 90 corpus,
gfortran and govax print the same output for all 93 programs.

The 45 new FTNRTL entries are also called directly from MACRO by
`TestFTNRTLIntrinsics` (`internal/console`), at the edges that the compiler
never reaches: zero lengths, ±TINY and ±HUGE in every format, (0, 0)\*\*0,
and a seed put as two words. Each expected value was worked out by hand
from the formats. Two of those hand values were wrong (SPACING and RRSPACING
of 1.0 in H: the bias is 16,384, so the field of 1.0 is 16,385), and the
routines were right. Checking an answer against the formats from first
principles, rather than against a run of the code, is what makes such a
test worth having.

Along the way, the work found older seams:

- ISHFT of an INTEGER(1) sign-extended where it should have zero-extended to
  the word in which it is shifted.
- The key of the constant pool omitted the imaginary half of a COMPLEX\*32,
  so `(0.0_16, 0.5_16)` and `(0.0_16, 1.0_16)` shared one datum.
- A substring of a constant (`MONTHS(11)(1:8)`), which the standard allows,
  was rejected by sema.

Each is covered by a test of its own.

Later phases completed the remaining items. The Fortran 95 additions (the
KIND= argument of CEILING and FLOOR, NULL, and CPU_TIME) came with Fortran
95 (section 37). Three more came with the errata of Phase 113:

- A BACK= argument that is an array is one more elemental argument.
- A TRANSFER to a CHARACTER MOLD of zero or run-time length reads the length
  from the MOLD itself. The value is a dynamic string (`transferText` in
  `ir/lowertransfer.go`) or a run-time temporary.
- A component or function value of length zero is handled as follows. A
  component of length zero is `Field.Empty`, and a reference to it is an
  empty substring, (1:0), of its place taken as CHARACTER\*1
  (`emptyComponent` in sema), so nothing is ever read or written there.

## 34. Fortran 90: I/O (Phase 109)

Chapters 9 and 10 of the Fortran 90 standard change less than its other
chapters do. The statements are those of FORTRAN-77, and most of what is new
is more of the same: a few edit descriptors, a few OPEN specifiers, and a
NAMELIST that VAX FORTRAN already had in another spelling. Two things are new
in kind:

- A statement may end *without ending its record*, so that the next
  statement continues where it stopped. This changes how FTNRTL manages the
  life of a record.
- The same text may mean two different things. A quotation mark, `3/` in a
  format, and G editing of an integer are each an error to the VMS run-time
  library and a valid value to the Fortran 90 library. This changes how
  FTNRTL knows which language it is serving.

Both changes had to leave every VAX FORTRAN program exactly as it was,
because the runs on VMS itself (`testdata/for80`, `nml80`, `for88`) are what
FTNRTL is checked against.

The section follows a short program:

```fortran
program ask
  character(len=20) :: reply
  integer :: n, ios
  write (*, '(1x, a)', advance='no') 'Name? '
  read (*, '(a)', advance='no', size=n, iostat=ios) reply
  if (ios == -2) print '(1x, a, i2, 3a)', 'got', n, ' [', reply(1:n), ']'
  write (*, '(1x, es10.3, en12.3, b8.8)') 12345.6, 12345.6, 37
end program ask
```

At a terminal, typing `Ada` produces:

```text
Name? Ada
got 3 [Ada]
 1.235E+04  12.346E+0300100101
```

Note the following points:

- The question stays on the line where the answer is typed.
- The READ asks for 20 characters, and finds 3 before the record ends. That
  is not an error, but a condition that the program asked to be told about
  (`IOSTAT=` is -2).
- SIZE= reports how many characters the READ took.
- ES is scientific notation, with one digit before the decimal point. EN is
  engineering notation, with an exponent that is a multiple of 3. B is
  binary.

### A flag for the language of a statement

FTNRTL cannot see the program's source. Whatever it must know about a
statement comes through the arguments of the begin call, and the first of
those is the statement's control block: a word holding the size and a word
of flags (section 14). Phase 109 added a flag: bit 4 indicates that *this
statement belongs to a unit compiled `/F90`*. The compiler sets it for every
data transfer statement of such a unit (`ir.ControlF90`, `ir/lowerio.go`),
and the comment in the MACRO file says so:

```text
ASK.$IO2:
	.WORD	8			; an I/O statement's control block: its size
	.WORD	^X003C			; flags: IOSTAT= run-time format F90 nonadvancing
	.LONG	0			; (not used yet)
```

Why a flag per statement, rather than a different FTNRTL, or a different set
of entries? The reasons are as follows:

- The survey found that the VMS library *rejects* things that Fortran 90
  accepts: `3/` in a format (case 375 of the Phase 80 run), G of an INTEGER
  item (case 169), and `"ABC"` read by a list-directed READ (case 806).
  FTNRTL is checked against those rejections, so it cannot always use the
  Fortran 90 reading.
- A second set of begin entries would have doubled the size of the transfer
  vector for one bit of information.
- The choice has to be made per statement, not per image, because one image
  may link a `/F90` unit with an old one, each expecting its own reading.

The flag costs one bit in a word that the compiler already writes.

Under the flag, FTNRTL reads the following differently:

- **Formats**: B, EN, ES, `r/`, and `"…"` (also in a format held in a
  variable, which the compiler cannot rewrite with apostrophes as it does a
  constant format), and G of an INTEGER, LOGICAL, or CHARACTER item as I, L,
  or A (`ftn_format.mar`; the fifth argument of PARSE, and `GENERAL` in
  EDIT).
- **Blanks in numbers**: they are ignored (BLANK='NULL') for an internal
  file, and for a unit that no OPEN statement described, where the VAX
  FORTRAN default was ZERO. The `UB_BLANK` field of a unit has a third
  value, 3, meaning "not specified", which each statement treats as ZERO or
  NULL according to its flag. So one unit serves both kinds of statement
  correctly.
- **A field truncated** by the end of the record: it is padded with blanks
  to its width (PAD='YES', the standard's rule), so `123` read by `(BZ, I5)`
  is 12300. VAX FORTRAN ended the field at the end of the record, giving
  123, and still does without the flag.
- **List-directed input**: quotation marks and undelimited text; and
  **namelist**: `&GRP` … `/` in both directions (described below).

Not everything new needs the flag. A specifier that the old language did not
have (ADVANCE=, DELIM=, ACTION=) cannot appear in an old program, so FTNRTL
honors it whenever it is supplied. The flag is only for texts that both
languages read.

### New edit descriptors built from old code

The FTNRTL format interpreter converts a format into a list of operations,
each with a code (section 14). The three new data descriptors of Fortran 90
received codes 10 to 12, after Q. That required renumbering the control edit
descriptors after them, in `ftn_format.mar` and in the compiler's
`internal/fortran/format` together (the two parse the same grammar, and are
checked against the same cases). The codes of the editing routines were left
alone, so FTN_EDIT and FTN_FLOAT did not change.

Each new descriptor is mostly an old one:

- **B** is the code for O and Z with a digit of one bit instead of three or
  four.
- **ES** is E with a scale factor of 1, which E already handled (`1PE10.3`
  and `ES10.3` print the same digits).
- **EN** is the only real newcomer. The exponent must be a multiple of 3, so
  the number has one to three digits before the decimal point. `OUT_EN` asks
  `OTS$$CVT_x_T_R8` for d+3 digits to find the exponent, and then rounds to
  the digits that it will display. A carry from that rounding (999.96 to
  1000.0) can add a digit before the point, and so change the exponent,
  which is why the rounding is done twice.
- **G** of an INTEGER, LOGICAL, or CHARACTER item makes a copy of its
  operation as I, L, or A, with w alone, and edits with that.

The compiler's `format` package learned the same grammar under
`format.Options.F90`, and the `/STANDARD` walk reports each of them as an
extension to FORTRAN-77.

### Records that outlive their statement

In FORTRAN-77, a statement owns its records. The begin call starts one, the
end call writes the last one (or, when reading, skips the rest of it), and
the next statement starts afresh. The statement context of section 14,
pushed by the begin call and popped by FTN$IO_END, holds the record being
built, one byte per column. `ADVANCE='NO'` breaks that model: the record
must outlive the context.

So the record moves to the unit. The block of a unit (`ftn_units.mar`)
already had a buffer in which each record was built or read (`CTX_RECP`
points there), so leaving a record open requires only three fields to
describe what is there:

```text
UB_OPENREC	byte: 0 none, 1 an output record, 2 an input record
UB_RECLEN	long: the record's length
UB_RECPOS	long: the position the next statement goes on from
UB_DOLLAR	byte: 1 if a $ edit descriptor marked it
```

Three places decide what happens to the record:

1. **FTN$$FMT_END**, at the end of a nonadvancing statement with no error,
   does not write the record (or skip the rest of an input record). Instead,
   it copies the length and position of the record into the unit, and sets
   `UB_OPENREC`.
2. **The begin call** of the next statement on the unit checks first. A
   formatted sequential statement in the same direction, advancing or not,
   continues with the record. Anything else (a list-directed statement, an
   unformatted statement, a READ after a WRITE, or a direct access
   statement) must not see the record, so `FTN$$UNIT_FLUSH` ends it first:
   an output record is written, and an input record is discarded (the unit
   is already past it). CLOSE, REWIND, BACKSPACE, and ENDFILE end it in the
   same way, and so does the exit handler that closes every unit at image
   exit. So an image whose last statement was nonadvancing still writes its
   line.
3. **FTN$$FMT_START** of a statement that continues the record reads no
   record. It takes the length and position from the unit, and clears
   `UB_OPENREC`. The position is also the statement's *left tab limit*
   (`CTX_LEFT`, section 10.6.1.1 of the standard). `T5` counts five columns
   from where this statement started, not from the start of the record, and
   `TL` goes back no further than that. Without that rule, a statement could
   not know what columns its own format referred to.

An open question in the design note was whether this mechanism should share
code with the VAX FORTRAN `$` edit descriptor, the old way of leaving the
cursor at the end of a prompt. It does, in one place. `$` never kept a
record open in FTNRTL: it writes the record immediately, with `$` as its
carriage control, which tells RMS not to end the line (section 14, "Units
and the terminal"). When a READ is about to read a terminal,
`FTN$$UNIT_PROMPT` examines every unit at a terminal that has an output
record open, and writes it as `$` would, so that the question appears before
the answer is typed:

```text
	.ENTRY	FTN$$UNIT_PROMPT,^M<R2,R3>
	...
10$:	MOVL	(R3)+,R0		; each unit's block in turn
	BEQL	20$
	BLBC	UB_OPEN(R0),20$
	CMPB	UB_OPENREC(R0),#1
	BNEQ	20$
	BBC	#DEV$V_TRM,UB_FAB+FAB$L_DEV(R0),20$
	PUSHL	#1			; written as a prompt
	PUSHL	R0
	CALLS	#2,FTN$$UNIT_FLUSH
20$:	SOBGTR	R2,10$
```

The strict reading of the standard would keep the record whole until an
output statement ended it, so that `Name?` would appear only after the
answer. DEC terminals and gfortran both display it first, and the author
chose that behavior. The rest of the program's record after the READ is a
new record. Why every terminal unit, and not only the one being read?
Because units 6 and `*` are different units on one terminal (section 14),
and a program may ask on one and read on another.

### End of record: a condition, not an error

A nonadvancing READ that asks for more than the record holds has not failed.
It has found the end of the record, which is how a program reads a line of
unknown length. The standard calls this the *end-of-record condition*, and
gives it EOR= and an IOSTAT= value of its own (-2, the author's choice,
which is also that of gfortran; -1 is still an end of file).

The item whose field runs past the end of the record (with no comma ending
it first) is edited from what was there, padded with blanks, so `reply`
receives `Ada` and 17 blanks. Then FTN$$FMT_ITEM stops the statement with
the new condition `FOR$_EORDURREA`. FTN$IO_END converts that into -2 for
EOR= or IOSTAT=, and if neither is present, signals it. The input record is
then finished, because an end of record ends it.

SIZE= is the number of characters that the data edit descriptors of the
statement took from the record, not counting padding. It is kept in the
context (`CTX_COUNTED`) as FIELD and A consume characters. The context is
gone by the time the compiled code could ask, so for a nonadvancing READ
with SIZE=, FTN$IO_END accepts one argument: the address of a longword in
which it stores the count:

```text
;    5    read (*, '(a)', advance='no', size=n, iostat=ios) reply
	PUSHAQ	ASK.$D1
	PUSHL	#-4
	PUSHAB	ASK.$IO2
	CALLS	#3,G^FTN$READ_SF
	PUSHAQ	ASK.$D3
	CALLS	#1,G^FTN$IO_ITEM
	PUSHAL	ASK.$T1
	CALLS	#1,G^FTN$IO_END
	MOVL	R0,R6
	MOVL	ASK.$T1,ASK.N
	MOVL	R6,ASK.IOS
```

The count goes through a longword temporary, not directly into N, because
the variable of SIZE= may be of any INTEGER kind. FTNRTL always stores a
longword, and the compiled code converts it; for an INTEGER\*2, the store is
a CVTLW.

The new Fortran 90 conditions take FOR numbers beyond those of VMS, with
govax wording (Decision 15):

| Number | Condition | Meaning |
|---:|---|---|
| 306 | `REAWRIFIL` | a READ of a unit opened ACTION='WRITE' |
| 307 | `EORDURREA` | end of record during a READ |
| 308 | `BADADVANCE` | an ADVANCE= value that is neither YES nor NO |
| 309 | `NONADVUNIT` | a nonadvancing statement on a keyed unit |
| 310 | `RECTOOSHO` | a short field on a PAD='NO' unit |

Their texts are in `vmsdef/formessages.go` with those of VMS, so `$GETMSG`
and ERRSNS see them as they see any other.

### ADVANCE= values known only at run time

`ADVANCE='NO'` written as a constant is settled at compile time, as bit 5 of
the control block. However, the value of ADVANCE= may be any CHARACTER
expression, and the begin call needs the answer before the first item of the
statement. Rather than give every begin call another argument, the compiler
first asks FTNRTL, with a small routine that only reads the text
(`FTN$ADVANCE` returns 0 for YES, 1 for NO, and 2 for anything else,
ignoring blanks and case). It then makes one of three begin calls, each with
its own control block. Here is a subroutine that writes a row of a matrix,
and may or may not end the line:

```fortran
subroutine row(a, how)
  real :: a(10, 10)
  character(len=*) :: how
  write (*, '(1x, 5f6.1)', advance=how) a(2, 1:9:2)
end subroutine row
```

```text
	PUSHAQ	ROW.$D1
	CALLS	#1,G^FTN$ADVANCE
	MOVL	R0,ROW.$T1
	CASEL	ROW.$T1,#0,#1
ROW.$1:
	.WORD	ROW.$2-ROW.$1
	.WORD	ROW.$3-ROW.$1
	BRB	ROW.$4
ROW.$2:
	PUSHAQ	ROW.$D2
	PUSHL	#-1
	PUSHAB	ROW.$IO1		; F90
	CALLS	#3,G^FTN$WRITE_SF
	BRB	ROW.$5
ROW.$3:
	...
	PUSHAB	ROW.$IO2		; F90 nonadvancing
	...
ROW.$4:
	...
	PUSHAB	ROW.$IO3		; F90 bad ADVANCE=
	CALLS	#3,G^FTN$WRITE_SF
ROW.$5:
```

Bit 7 of the third block makes the statement fail immediately with
BADADVANCE, through the same ERR=/IOSTAT= path as any other failure. So a
bad value is reported at the statement, and nothing is written. The items
and FTN$IO_END follow the three calls only once, because only the begin call
differs, so the switch is short. It is an IR `Switch`, the computed GO TO of
section 12.

### Sections as single I/O items

Section 27 made an array section in an I/O list into a loop of FTN$IO_ITEM
calls, one element at a time. That is correct, but it makes the compiled
code as long as the loops. Phase 104 gave sections class NCA descriptors
(section 29), so the item can be described once. The listing above passes
`A(2, 1:9:2)` as one item, with its descriptor filled in where the item
appears:

```text
	MOVL	#1,R0
	MOVAL	@ROW.A(AP)[R0],ROW.$D3+4	; the first element, A(2,1)
	MOVL	#80,ROW.$D3+20			; its stride: two columns of 40 bytes
	MOVL	#1,ROW.$D3+24			; bounds 1 to 5
	MOVL	#5,ROW.$D3+28
	SUBL3	#80,ROW.$D3+4,ROW.$D3+16	; A0, one stride before element 1
	MOVL	#20,ROW.$D3+12			; 5 elements of 4 bytes
	PUSHAQ	ROW.$D3
	CALLS	#1,G^FTN$IO_ITEM
```

FTN$IO_ITEM hands a class NCA item to `ITEM_NCA` (`ftn_statement.mar`),
which walks the descriptor, with the first dimension varying fastest, and
passes each element to the module for the kind of statement, by a class S
descriptor in its own frame. So nothing downstream changed: the format
interpreter, list-directed and namelist output, and unformatted records see
exactly the element calls that they saw before. The walk stops at the first
failure of the statement, so an end of file partway through a section leaves
the rest of the section unchanged, as the element calls did.

`ITEM_NCA` is a routine of its own, rather than a loop inside FTN$IO_ITEM,
for a reason worth knowing. A first attempt put the loop in FTN$IO_ITEM and
saved R3 to R7 there. The frame of FTN$IO_ITEM grew by 20 bytes, and an old
program in the corpus that reads an undefined local (`optforward.for` under
`/RECURSIVE`, where locals are in the stack frame) read a different leftover
value from the stack, and no longer printed the 0 that VMS printed
(`TestFTN86Oracle`). The program is wrong, but the run on VMS printed 0, and
govax must too. Keeping the frame of FTN$IO_ITEM unchanged for every other
item kept the stack unchanged.

The compiler passes a descriptor only where one helps:

- a whole assumed-shape array or array pointer (whose own descriptor it
  already has)
- a section
- a ranked component
- a substring of a section

In each case, the item must be of an intrinsic type. Other items are
handled as before:

- A contiguous whole array keeps its class A descriptor (section 14).
- An object of a derived type is still passed one component at a time
  (section 30).
- A vector subscript, an expression, or a constructor is still passed one
  element at a time, because there is no place to describe.

The descriptor is built when the list reaches the item, so
`READ *, N, A(1:N)` uses the N that was just read.

A section used as an internal file, or as the buffer of ENCODE or DECODE,
presents the same problem as a section passed to an old dummy (section 29):
FTNRTL expects one record per element of contiguous storage. It goes through
the `sequence` function of Phase 104. It is described in place if it is
contiguous, and tested at run time if it belongs to an assumed-shape array.
Otherwise it is copied to a temporary and, after a WRITE or ENCODE, copied
back.

### OPEN, INQUIRE, and IOLENGTH=

The new OPEN specifiers are new keyword codes after those of VMS (49 to 52,
and 5 for STATUS='REPLACE'), and the new INQUIRE answers are codes 53 to 59
(section 14, "OPEN and CLOSE"). The table in FTN_OPEN grew, and the unit
block gained `UB_ACTION`, `UB_DELIM`, `UB_PAD`, and `UB_POSITION`. Each maps
onto RMS:

- ACTION= sets the FAC of the FAB (READ is FAC GET, as READONLY always was).
- POSITION='APPEND' uses RAB$V_EOF, as ACCESS='APPEND' does.
- STATUS='REPLACE' is a `$ERASE` of the FAB (ignoring RMS$_FNF), followed by
  the `$CREATE` of STATUS='NEW'.

The DELIM= setting of a unit starts at 0, meaning "not specified", which
INQUIRE reports as NONE. So list-directed output can tell the DEC default
(no delimiters) from a program that requested none.

`INQUIRE (IOLENGTH = L) list` asks how long an unformatted record of the
list would be, without performing any I/O. The plan considered a call to
FTNRTL for each item. However, the length depends only on the types and
counts of the items, which the compiler knows or can compute without
touching the values. So `ioLength` (`ir/lowerfile.go`) adds the bytes of each
item into a temporary (the size of a scalar, the element count of an array
times its element size, and, for an implied-DO list, a counted loop over its
body), and then stores `(n+3)/4` (on VMS, RECL= counts longwords for
unformatted files). The optimizer folds a list of constant sizes to one
constant. gfortran answers in bytes, a processor-dependent choice that the
standard allows. The programs use the answer only as a RECL= value, so both
compilers agree on what matters.

### List-directed and namelist I/O

Under the flag, list-directed input works as follows:

- It accepts a constant between quotation marks as it accepts one between
  apostrophes (READ_TEXT takes its delimiter from the record).
- It accepts a word that is not a number as undelimited text for a
  CHARACTER item.

DELIM= on a unit delimits the text of list-directed and namelist output,
with the delimiter doubled inside the text. A delimited constant longer than
the remainder of the record starts the next record, and one longer than a
record continues in the first column of the next record, so a READ \* reads
it back whole.

Namelist under the flag uses the Fortran 90 form:

- On output, the group is written as ` &GRP` … ` /`, with text undelimited
  unless DELIM= requests delimiters. So such output cannot be read back by a
  NAMELIST READ, as the HP manual warns; the author chose the standard's
  rule.
- On input, `&GRP` starts in column 1, and a slash ends the group wherever
  the DEC `$END` would.

A name may be a designator with sections and components, such as
`PTS(1:3:2)%X` or `BOOK(2:3)%CLEARED`. The FTNRTL routine `DESIGNATOR` reads
the name one part at a time. It looks up each part as a prefix among the
entities of the group, and the subscripts of the part fix an element or open
a section. The whole name becomes a walk over up to 15 dimensions, the
slowest first. An object of a derived type is filled level by level, with the
components of one element in order before the next element. The compiler's
side is that of section 30: an array of a derived type is one entity per
component, each a class NCA descriptor with constant strides, under a class Z
header that points at the shape of the array.

### Findings from the test programs

`testdata/fortran90` has a program for each subtask. Each was worked out by
hand from the standard, and run in every mode with paging off and on:

- `edits.f90`, `cplx16io.f90`, `openings.f90`, `listnml.f90`,
  `nmlsect.f90`, and `ioitems.f90`
- `advance.f90`, with input from a terminal
- the govax-specific `ioitemsvms.f90`, which tests ENCODE and DECODE on
  sections

The end-to-end programs are:

- `journal.f90`: an array of a derived type, written by one reverting format
  with B, ES, and G. Each record is read back by nonadvancing READs whose
  SIZE= at EOR= gives its length, so the records are compared byte for byte
  where the standard fixes them, trailing blanks included.
- `wordcount.f90`: the terminal read one character at a time, with the end
  of each line detected by EOR=.
- `gradebook.f90`: files created by STATUS='REPLACE' and appended to by
  POSITION='APPEND', with the column of a test passed as one ranked
  component.

These three print the same output on gfortran. The earlier programs differ
only where the standard leaves the layout to the processor (list-directed and
namelist records, and the unit of IOLENGTH=), and those differences are listed
in the KNOWN list of `compare.py`. The VMS oracles and `TestNoF90Unchanged`
were unchanged throughout, because the flag is clear for every statement that
they run.

The three wrong answers found along the way turned out to be errors in the
programs, not in the compiler:

- `MAXLOC (A, DIM=1)` is Fortran 95, and the Fortran 90 MAXLOC has no DIM=,
  so the BADARG error from govax was correct.
- A hand-worked `A10` of a shorter constant had been written flush left,
  where the standard pads on the left.
- gfortran rejects a repeat count on a section of a component in namelist
  input (`BOOK(2:3)%CLEARED = 2*T`), which the standard allows.

Writing the answers from the standard before running either compiler is what
made each of these a question, rather than a silent agreement. The phase also
found that the BLANK= default of an internal file was wrong for Fortran 90
(the VAX ZERO, where the standard specifies NULL), and that twelve programs
from earlier phases had never been run with paging on.

Not yet supported:

- the I/O of Fortran 2003 (DECIMAL=, ROUND=, stream access), which no phase
  plans. (The zero widths of Fortran 95, `I0` and `F0.d`, and namelist
  comments came later, under the same F90 flag. In a VAX FORTRAN statement,
  a zero width is still a field too narrow for any value, OUTCONERR.)
- NAMELIST objects beyond the FTNRTL limit of 15 dimensions and 8 levels,
  for which the compiler reports NOTIMPL

## 35. Fortran 90: the compiler's usability (Phase 110)

Sections 24 to 34 taught the compiler the Fortran 90 language. A compiler
is more than its language, though. It is also:

- what it tells you about your program (the warnings and `/STANDARD` of
  section 7, and the listings of section 19)
- what the compiled code checks for (`/CHECK`)
- what it leaves for the debugger (section 18)
- how fast the code is (section 16)

Phase 110 reviewed each of these for the new language, and found that the
earlier phases had done less than they appeared to:

- `/STANDARD` judged a Fortran 90 program by the FORTRAN-77 tables, and
  missed most of it.
- The private variables of a module were never reported as unused.
- The temporary for a WHERE mask was listed among the program's names.
- The debugger could not display a derived type or follow a pointer.
- A loop over an assumed-shape dummy cost three times as much as a loop
  over an explicit-shape dummy.

None of this changes what a program computes, which is why it could wait;
all of it changes what working on a program is like.

The section follows one program through the tools:

```fortran
module store
  implicit none
  type item
     character(len=8) :: name
     real :: price
  end type item
  integer, private :: lookups = 0
contains
  subroutine raise (v, w, f)
    real, intent(inout) :: v(:)
    real, intent(in) :: w(:)
    real, intent(in) :: f
    v = v + f * w
  end subroutine raise
end module store

program tour
  use store
  implicit none
  real, allocatable, target :: a(:), b(:)
  real, pointer :: p
  type(item) :: best
  real*8 :: total
  integer :: i, n, last
  n = 6
  allocate (a(n), b(n))
  a = (/ (real (i), i = 1, n) /)
  b = a + 1.0
  a = b * 2.0
  call raise (a(1:n:2), b(1:n:2), 0.5)
  last = n
  total = sum (a)
  best = item ('PEAR', a(2))
  p => a(3)
  call show (n)
  nullify (p)
  print *, p
contains
  subroutine show (i)
    integer, intent(in) :: i
    print '(1x, 6f6.1, f8.1, 1x, a, f6.2)', a(1:i), total, best%name, p
  end subroutine show
end program tour
```

It prints `5.0 6.0 10.0 10.0 15.0 14.0 60.0 PEAR 10.00`. The last PRINT
then uses a pointer that points nowhere, a bug left in on purpose.

### `/STANDARD`: one walk, two standards

`/STANDARD` (section 7) is one walk over the syntax tree,
`sema/standard.go`, with tables of what FORTRAN-77 contains: each statement
kind, each declaration form, each intrinsic, each specifier, and each edit
descriptor. A row that the table marked "not FORTRAN-77" became
`%FORT-I-EXTENSION`. Fortran 90 needed a second reading of the same tree,
and the question was whether that should be a second walk. It should not:
almost every finding is the same kind of fact ("this program uses the
CONTAINS statement"), and what differs between the two readings is only
*which standards include it*. So each row gained a column,
`source.Standards`, with a bit for each standard that includes the feature:

```go
lex.Contains:          {"the CONTAINS statement", f90},
lex.Accept:            {"the ACCEPT statement", 0},
```

CONTAINS is in Fortran 90 and not in FORTRAN-77, and ACCEPT, a DEC
statement, is in neither. The walk records every row that it meets, and
`extensions.add` keeps the record only when the standard being applied is
not among the row's bits. The same program under the two readings:

```text
$ FORTRAN/STANDARD=F77/NOMACRO TOUR.F90          50 findings, among them
%FORT-I-EXTENSION, extension to FORTRAN-77: the CONTAINS statement
%FORT-I-EXTENSION, extension to FORTRAN-77: a declaration with ::
%FORT-I-EXTENSION, extension to FORTRAN-77: free source form

$ FORTRAN/STANDARD=F90/NOMACRO TOUR.F90          one
%FORT-I-EXTENSION, extension to Fortran 90: a length after REAL
  at line 23 of TOUR.F90
    real*8 :: total
  --^
```

`REAL*8` is a DEC extension to both standards: Fortran 90 spells it
`REAL(8)`. The message names the standard, because the same text now means
two things. With no `F77` or `F90` keyword, each unit is judged by its own
`/F90` setting, so in one compilation a free-form file is held to Fortran 90
and an old fixed-form file to FORTRAN-77.

The walk also had to learn the Fortran 90 tree. Before Phase 110, it only
*descended through* the new statements (an interface body, or the arms of a
WHERE) to judge what was inside them by the old tables, which is why it
missed nearly everything. Now it records the following, among others:

- `::`, each attribute, kind selectors, and deferred and assumed shapes
- `==` and the related operators. The parser records that the operator was
  written symbolically (`ast.Binary.Symbolic`), because otherwise `==` and
  `.EQ.` are the same node.
- a character constant between quotation marks
- `%`, keyword arguments, constructors, defined operators, and construct
  names

Two facts only semantic analysis can determine:

- whether `A(2:5)` is a section or a substring (`sectionList`, which decides
  it, records it)
- the intrinsic names added by chapter 13 of the standard (`noteIntrinsic`,
  which does the same for the FORTRAN-77 names, as section 7 describes)

Both report to the walk's own list, so their findings come out in source
order with the rest.

The source form is the responsibility of the first pass
(`source/standard.go`): the marks of a line carry their standards, as the
rows do. Under Fortran 90, a tab, a `$` in a name, a line longer than 132
characters, and more than 39 continuation lines in free form are flagged,
and lowercase letters and `!` are not. Under FORTRAN-77, a free-form file is
one finding, "free source form", at its first line, not one finding per
line.

The tables are easy to get wrong in the quiet direction, by flagging too
little. A witness keeps them honest. Every Fortran 90 program in the corpus
that is also built with gfortran `-std=f95` (`compare.py`, section 34) must
produce no EXTENSION message under `/STANDARD=F90`. `TestStandardF90Witness`
compiles them all. The same programs under `F77` produce about 9,000
findings, which checks the other direction.

### Obsolescent and deleted features

Fortran 90 deletes nothing from FORTRAN-77, but its appendix B.2 lists nine
features that a later standard may delete. Fortran 95 deleted six of them
(its appendix B.1), and named others obsolescent in their place. Because the
govax Fortran 90 includes Fortran 95 (Phase 112), `/STANDARD=F90` reports
both lists from Fortran 95: the deleted features as `%FORT-I-DELETED`, and
the rest as `%FORT-I-OBSOLESCENT`. Both are under the `OBSOLESCENT` keyword,
which is enabled with `SYNTAX` unless it is named explicitly:

```fortran
subroutine old (x, n)
  real :: x, t
  do 10 t = 1.0, 3.0
     do 10 k = 1, n
        if (x) 20, 10, 10
10 x = x + t
20 pause
end subroutine old
```

```text
%FORT-I-DELETED, deleted in Fortran 95: a DO variable of type REAL
%FORT-I-OBSOLESCENT, obsolescent in Fortran 95: the arithmetic IF statement
%FORT-I-OBSOLESCENT, obsolescent in Fortran 95: a terminal statement shared by DO loops
%FORT-I-OBSOLESCENT, obsolescent in Fortran 95: a DO loop ending at an assignment
%FORT-I-DELETED, deleted in Fortran 95: the PAUSE statement
```

The arithmetic IF and PAUSE are visible in the tree, and the walk reports
them as it reports any statement. The other three are not visible there. The
tree records `DO 10 T = ...`, but whether T is REAL, whether two loops end at
label 10, and what statement label 10 is are facts that semantic analysis
works out (`endDo` in section 12, and `labels.go`). So the checks live where
those facts are decided (`doVariable`, `endLoops`, and, for a jump to END IF
from outside its block, `checkLabels`), and report to the same list. That
bends the rule of section 7 that `/STANDARD` is one walk, as `noteIntrinsic`
already had. The alternative, recomputing in the walk what sema already
knows, would produce two answers to one question, which is worse.

The features that Fortran 95 made obsolescent follow the same rule:

- The computed GO TO and `CHARACTER*n` are reported by the walk.
- A statement function (`defineStmtFunction`), DATA among the executable
  statements (`order`, which knows the unit's group), and a
  `CHARACTER*(*)` function (`assumedLengthFunction`) are reported by sema.
- Fixed source form belongs to the lines, so `ReportSourceExtensions` flags
  it, once per file, at its first statement.

The same is true of constant expressions. Fortran 90 lets an initialization
expression call an elemental intrinsic only with INTEGER or CHARACTER
arguments (section 7.1.6.1 of the standard). The govax constant evaluator
(section 25) computes far more than that, which is useful, and is an
extension that should be reported. The evaluator records each intrinsic
that it computes while evaluating a declaration (`initRule`), but not while
folding an expression in an executable statement, which the standard does
not restrict.

Writing the obsolescent checks found a lexer bug. `ASSIGN 10 TO LAB` in
free form produced `%FORT-E-BLANKINNAME`: the lexer read `TOLAB` as one
squeezed token, and then, quite correctly for a name, rejected the blank
inside it. The fix splits the `TO` of ASSIGN off as a keyword after the
digits of the label, so the blank rules of free form apply to it as to any
keyword.

### Warnings by scope

`/WARNINGS` (section 7) works from the mentions in the cross-reference:
each name's list of where it was declared, assigned, and used. Fortran 90
adds scopes, and two warnings concern them:

```text
$ FORTRAN/WARNINGS=ALL/NOMACRO TOUR.F90
%FORT-W-UNUSEDNAME, LOOKUPS is declared but never used
  at line 7 of TOUR.F90
    integer, private :: lookups = 0
  ----------------------^
%FORT-W-HOSTHIDDEN, I is declared here, hiding the I of TOUR
  at line 39 of TOUR.F90
    subroutine show (i)
  -------------------^
%FORT-W-UNREAD, LAST is given a value here but never used
  at line 31 of TOUR.F90
    last = n
  --^
```

**A private module variable** is the only kind of module entity that the
compiler can report as unused. A public entity is for the users of the
module, which the compiler cannot see. The code was meant to report such
names all along, and never did, for a reason worth knowing. UNUSEDNAME is
never reported for a name in COMMON (another unit may use it), and section
31 gave the variables of a module a common block of their own,
`$MOD$STORE`. The exemption was right for COMMON and wrong for this block.
The fix exempts a block only if it does not belong to a module
(`CommonBlock.Module`).

**HOSTHIDDEN**: an internal procedure that declares a name that its host
also has (here, the dummy I of SHOW) cannot reach the host's name. That is
legal, and usually intended (a loop index of its own), so it is a warning
under `DECLARATIONS`, disabled by default. It is not reported for a generic
interface, which, by section 14.1.2.3 of the standard, extends the host's
interface of the same name rather than hiding it.

**UNREAD** reports a variable that is assigned a value that nothing reads.
"Nothing" is judged by the order of the statements, not by their flow: the
warning has the mentions, not a flow graph. So `M = M + 1` reads M, and a
name passed as an argument counts as read. The warning omits anything that
something other than the unit's own statements may read:

- a dummy argument or the value of a function
- COMMON and module variables
- an EQUIVALENCE, or a NAMELIST group
- VOLATILE variables, pointers, and TARGETs
- DO variables (`DO I = 1, 3` with a body that never mentions I is an idiom,
  not a mistake)

UNREAD needed the mentions to be correct, and two were wrong:

- A name that one mention both reads and writes (the seed of
  RANDOM_NUMBER, or the TO argument of MVBITS) had been recorded as written
  only, so the seed was reported as "never used".
- An internal-file READ from an element, `READ (DIGITS(K), ...)`, recorded
  no mention at all.

Both are fixed where mentions are recorded (`noteReadsToo`, `notePlace`), so
the cross-reference is correct too.

A third error was found while writing this section. The I in the tour
program appears only as the variable of the implied-DO list in
`(/ (REAL (I), I = 1, N) /)`, and it was reported as "declared but never
used". By the standard, that variable is a *statement entity*, not the
unit's I. However, it takes the type of I, and under IMPLICIT NONE the
declaration is the only way to give it one, so deleting the declaration as
the warning suggested would cause an error. The dummy argument of a
statement function has always been treated this way (section 7), and now
the variable of an implied-DO list in DATA or a constructor is too
(`Symbol.typesEntity`).

### Scope-aware listings

Phases 103 and 106 already gave each contained unit its own page, map, and
cross-reference. Phase 110 completed the rest:

```text
Storage map for TOUR, the main program
  A      REAL, ALLOCATABLE, TARGET (:)  descriptor at $LOCAL+0   TOUR.A
  B      REAL, ALLOCATABLE, TARGET (:)  descriptor at $LOCAL+32  TOUR.B
  P      REAL, POINTER                  $LOCAL+64                TOUR.P
  BEST   TYPE(ITEM)                     $LOCAL+68                TOUR.BEST
  ...
Cross reference for TOUR.SHOW               (D defined, A assigned, a blank is used)
  A       REAL array, ALLOCATABLE, TARGET from TOUR  41
  BEST    TYPE(ITEM) from TOUR                       41
  I       INTEGER, INTENT(IN)                        39D  40D  41
  P       REAL, POINTER from TOUR                    41
  TOTAL   REAL*8 from TOUR                           41
```

The changes are as follows:

- Attributes (ALLOCATABLE, POINTER, TARGET, INTENT, OPTIONAL, PRIVATE)
  follow the type in both the map and the cross-reference
  (`Symbol.Attributes`).
- The place of an allocatable array is that of its *descriptor*
  (section 29), and the map says so. `$LOCAL+0` alone would suggest that the
  elements are there.
- The cross-reference of an internal procedure lists the host names that it
  uses as `from TOUR`, just as the names from a USE are listed as
  `from STORE`. Previously, the page for SHOW did not mention A at all, and
  the host's row was the only record that SHOW reached it.
- Generic names, `OPERATOR(.op.)`, and `ASSIGNMENT(=)` have rows, used at
  each operation that calls one of their procedures. A module procedure has
  a row in the cross-reference of its module.
- A symbol whose name starts with `$`, a compiler temporary such as the
  `$W` of a WHERE mask, is never listed. The survey had found one in the map
  of a program.

### `/CHECK=POINTERS`: a test inside the expression

The last PRINT of the tour program uses P after NULLIFY. A pointer is the
address of its target (section 32), and the address of a disassociated
pointer is 0. So, without a check, the program reads address 0, which causes
an access violation far from the mistake. `/CHECK=POINTERS` tests the
address where it is used:

```text
;   37    print *, p
	...
	TSTL	TOUR.P
	BNEQ	TOUR.$37
	CALLS	#0,G^FTN$NOTASSOC
TOUR.$37:
	MOVAL	@TOUR.P,TOUR.$D3+4
```

```text
%FOR-F-NOTASSOC, pointer is not associated
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

                                                           00001CB9  00001CB9
STORE           TOUR                               37      00000304  00000A44
```

The same keyword covers allocatable arrays (an element of an array that is
not allocated is `%FOR-F-UNALLOCATED`). Both are a descriptor or cell whose
address may be 0, and two keywords for one test would only be two things to
remember. The conditions are govax conditions of its own, FOR numbers 311
and 312, signaled by FTNRTL routines that never return, as the NOTCONFOR of
section 29 is.

The interesting part is where the test goes. `/CHECK=BOUNDS` (section 19)
puts its test, the IR `InRange`, *inside* the expression that computes the
subscript, not in a statement before it. The pointer check does the same,
as a new IR expression, `ir.Guard`, meaning "X, once the test has found that
it is not 0". Putting it before the statement would have been simpler, and
wrong:

```fortran
if (associated (p) .and. p%key > 0) ...
do while (associated (q%next) .and. q%next%key < k)
```

These are correct programs only because `.AND.` does not evaluate its right
side when the left side is false, which is the reason section 19 gives for
putting InRange where it is. A check hoisted to the start of the statement
would test P before ASSOCIATED had, and would stop a correct program. Inside
the expression, the guard runs only where the reference does. The cost is
that every pass that walks expressions had to learn the new node. The
optimizer treats a guard as something that can fault, as it does InRange.
So it may drop a guard that it can prove passes (the guard of an address,
or of a nonzero constant), but it never moves one ahead of the branch that
protects it.

The survey had also found that `SUM(A)` after `DEALLOCATE(A)` ran and
printed a value read from the freed block. DEALLOCATE clears the POINTER of
the descriptor, but an element is reached from A0 and the bounds, which
remain. Under the check, POINTER is tested first. Without the check, using a
deallocated array is still undefined, as the standard says.

### Debugger information for Fortran 90

The `/DEBUG` table of section 18 is a set of comment lines in the MACRO
file, which the debugger reads; the debug records of MACRO itself know only
MACRO labels. Phase 110 added three kinds of line:

```text
;DBG$ V TOUR P ^RF 4 S:TOUR.P - -
;DBG$ V TOUR BEST REC:ITEM 12 S:TOUR.BEST - -
;DBG$ B TOUR TOUR 25
;DBG$ S TOUR ITEM 12 D
;DBG$ C TOUR ITEM NAME 0 CH 8 -
;DBG$ C TOUR ITEM PRICE 8 RF 4 -
```

- An **S** line describes a structure: its size, and D for a derived type
  (displayed with `%`) or R for a DEC record (displayed with `.`).
- A **C** line describes each component: its offset, type, size, and bounds.
  A V line for a record names its structure, `REC:ITEM`. The type of a
  pointer has `^` before it, and its place is the pointer's own storage.
- A **B** line specifies which FORTRAN line the code of each entry point
  reaches first.

With those, the following session, which the survey could not have run,
works:

```text
DBG> SET BREAK TOUR.SHOW
DBG> GO
break at routine STORE\TOUR.SHOW
FORTRAN line 41: print '(1x, 6f6.1, f8.1, 1x, a, f6.2)', a(1:i), total, best%name, p
DBG> EXAMINE BEST
STORE\TOUR.BEST%NAME:   'PEAR    '
STORE\TOUR.BEST%PRICE:  6.000000
DBG> EXAMINE A(1:5:2)
STORE\TOUR.A(1):        5.000000
STORE\TOUR.A(3):        10.00000
STORE\TOUR.A(5):        15.00000
DBG> EXAMINE P
STORE\TOUR.P:   10.00000
DBG> EXAMINE TOTAL
STORE\TOUR.TOTAL:       60.00000000000000
```

Four changes made it work:

- **The location reader** (`debugger/fortranref.go`) used to be a regular
  expression for a name and at most two groups. It is now a small scanner
  that splits a location into names, `%` characters, periods, and balanced
  parentheses, followed by a walk that takes each step in turn. A group is
  treated as subscripts, a section, or a substring, depending on what it
  follows. A section is just a list of elements, so `A(1:5:2)` came almost
  for free once the walk could carry a list.
- **A pointer is followed.** Its cell holds an address (or, for a CHARACTER
  or array pointer, a descriptor), and an address of 0 produces
  `%DEBUG-W-NOTASSOC`. In a record displayed whole, a pointer component is
  shown as an address and not followed, because the NEXT of a list can lead
  round forever.
- **A bare name** is looked for in the unit, and then in its hosts in turn.
  SHOW has no A, so A belongs to TOUR; the name of the host is the name of
  SHOW without its last part.
- **The B line moves a breakpoint.** `SET BREAK TOUR.SHOW` used to stop at
  the first instruction of SHOW, before the entry code that copies the
  descriptor of an assumed-shape dummy into its cell (section 29). So the
  dummy appeared to be not allocated until a STEP. Now a breakpoint at a
  FORTRAN routine stops at the statement given by the B line, after that
  code.

A module variable is `STORE.LOOKUPS`, the same dotted path as for any unit:
the module is a unit in the table like any other.

### Traceback lines

The traceback above reports line 37. Before Phase 110, that column was empty
for a FORTRAN routine. The line numbers of a traceback come from the debug
symbol table of the image, which LINK fills from the traceback records of
the object, and MACRO, assembling the compiler's MACRO file, had no FORTRAN
lines to supply. VAX FORTRAN, which wrote objects itself, supplied the
FORTRAN line.

Three approaches were considered:

- a table of lines as data in a psect of the compiler's own, read at
  traceback time
- line records from the govax MACRO assembler
- line records only when `/OBJECT` makes the FORTRAN command run MACRO itself

The second approach was chosen. The compiler writes a marker after
`.IDENT`:

```text
	.IDENT	/01/
; TBT$ FORTRAN: a traceback's line numbers are the FORTRAN lines below
```

When the govax MACRO assembler sees the marker, it numbers each line of code
by the last FORTRAN source comment before it, and writes those numbers as
line records among the traceback records (`internal/asm/compilerline.go`).
LINK and the traceback (`TraceName` in `dbgsym`) needed no change: they
already read line records, which the VMS compilers wrote. Without the marker,
MACRO does exactly what it did before. So a MACRO file assembled by the VMS
MACRO, which does not recognize the comment, still produces the VMS object,
and the stored objects from the VMS rounds (section 20) are unchanged.

`/DEBUG` complicates this. An object has one line table, and under `/DEBUG`
it must be the table of the MACRO file, because the debugger steps by MACRO
lines and maps them to FORTRAN lines through the comments. So under `/DEBUG`
MACRO writes no FORTRAN table. A traceback in such an image (`RUN/NODEBUG`)
does at traceback time what the debugger does: it maps the MACRO line to its
FORTRAN line through the comments of the file
(`internal/machine/traceline.go`).

Phase 113 took the same map one step further. When the machine loads an
image with a debug symbol table, it reads the source of each module. A module
whose source is the compiler's MACRO file receives a second numbering of its
line table (`dbgsym.Module.Renumber`). Each row is numbered by the FORTRAN
line whose comment comes last before it, and consecutive rows of one FORTRAN
line are merged. The table as the object supplied it is kept beside it
(`Module.Listing`), because a stop still shows the line of the MACRO
instruction, which only that table can find. Everything else that asks about
lines uses the new numbering, and so counts FORTRAN lines without knowing
it: `%LINE n`, `SET BREAK/LINE`, the line column of SHOW CALLS, and the name
of a location. TYPE and EXAMINE/SOURCE display the FORTRAN file, which the
header of the MACRO file names (`; from ...`), or the comments if the file
cannot be found (`Machine.FortranLines`).

### Two measured loop improvements

The assumed-shape dummies of Phase 104 reach an element as A0 plus the
subscript times the stride (section 29). The survey compiled small kernels
and read their inner loops. An explicit-shape `A = B` is two instructions
per element, but `V = V + W` on two assumed-shape dummies was six: a
multiply and an add per operand, recomputing each address on every
iteration. The induction pass of section 16 already turns "index times a
constant" into "an index incremented by the constant", but it treated a
computed address (`ir.Mem.Ptr`) as untouchable. It now accepts an address as
a candidate too, so the register holds the address of the element and is
incremented by the stride. This is RAISE, in the tour program, compiled
`/OPTIMIZE`:

```text
STORE.RAISE.$15:			; array (line 13), dimension 1's body
	MULF3	R10,(R8),R0
	ADDF2	R0,(R7)
	ADDL2	STORE.RAISE.$B1+20,R7
	ADDL2	STORE.RAISE.$B2+20,R8
	AOBLEQ	R9,R6,STORE.RAISE.$15
```

F is loaded into R10 before the loop (the invariant motion of section 16),
and the address of each operand is a register incremented by the stride in
its descriptor. The strides stay memory operands: in registers, they would
save a read, but not an instruction. One subtlety: the alias analysis of
section 32 must still know that `(R7)` is an element of V, or a store through
it could be moved past a read of V. So the cell of the incremented register
records the place that it addresses (`Cell.Points`).

The second improvement is **fusion**: adjacent array assignments of the same
shape become one loop nest, and the arms of a WHERE construct become one nest
that tests the mask once:

```text
;    3    b = a + 1.0
	...
FUSE.$1:				; array (line 3), dimension 1's body
	ADDF3	-4(R8)[R6],S^#1.0,-4(R7)[R6]
;    4    c = b * 2.0
	MULF3	-4(R7)[R6],S^#2.0,-4(R9)[R6]
	AOBLEQ	#1000,R6,FUSE.$1
```

Fusion is safe when each array that one statement reads and another writes
is read only at the same element, or not at all. That is the overlap
analysis of section 27, applied across statements instead of within one
(`Fusable` in `sema/fusion.go`). The shapes must be the same *as far as the
compiler can tell*: an extent of the same constant, the same text for the
bounds, or the same array. That is a stronger condition than the shapes
being equal, and deliberately so. The tour's `B = A + 1.0` and `A = B * 2.0`
do not fuse, although A and B are both N long, because they are allocatable:
their bounds are whatever the program last allocated, and the compiler cannot
prove that they agree.

Lowering performs the fusion (`ir/lowerfuse.go`), not the optimizer, because
only lowering knows that the nests are nests. Each part keeps its own
statement, so its source line and the debugger's line labels come out where
they belong. Fusion is skipped under `/CHECK=BOUNDS`, whose checks belong
before the loops of each statement.

Two kernels in `testdata/fortran90`, `optfuse.f90` and `optstride.f90`,
measure the improvements. Under `/OPTIMIZE`, the first executed 28.5% fewer
instructions with fusion, and the second 26.1% fewer with incremented
addresses. Two other ideas were measured and not implemented:

- choosing the loop direction of an overlapping assignment at run time,
  rather than copying through a temporary
- computing `A = F(X)` directly into A, rather than through the temporary
  of F

Each would save about half of the loop of its statement, but both cases are
rare in the corpus, and each needs machinery of its own (a loop chosen by a
test, or proof that F cannot reach A).

### Findings from the test programs

The programs of this phase are tests more than corpus programs:

- the witness in `standard90_test.go`
- `obsolescent_test.go`, `warnings90_test.go`, and `listing90_test.go`
- `pointercheck_test.go`, and `TestFortranCheckPointers` in the console (13
  programs, each run with and without the check, with both optimizer
  settings, and in both paging modes)
- `fortran90_test.go` in the debugger, and `TestFortranTracebackLines`
- the two kernels

What they found was mostly in the earlier phases: the ASSIGN lexer bug, the
module block that exempted private variables, the two missed mentions, the
variable of the implied-DO list, a `$W` in the map, and SUM over a freed
block. Each of them was the kind of problem that a program's output never
shows, which is why the programs of sections 24 to 34, which check output,
did not find them.

Not yet implemented:

- the run-time overlap test, and computing `A = F(X)` directly into A,
  described above
- a FORTRAN language for the debugger, which stays MACRO, because the module
  that it reads is a MACRO module (section 18)

## 36. A whole program: fcalc (Phase 111)

Sections 24 to 35 each ended with what their programs found, and those
programs were small, each written to exercise its own phase. A harder test
of a compiler is a program written to *do* something, which uses whatever it
needs, in whatever combination. For VAX FORTRAN, that program was DUNGEON
(section 20), written by other people long ago. No Fortran 90 program of
that kind was available, so Phase 111 wrote one: **fcalc**, a scientific
calculator at a prompt, with complex values, vectors and matrices,
user-defined functions, equation solving and integration, ASCII plots, and
saved sessions.

- Section 6.6 of the [user's guide](USERS-GUIDE.md#fcalc-a-calculator)
  describes how to use it.
- [Section 13](FORTRAN-MANUAL.md#fcalc-a-complete-program) of the FORTRAN
  manual has a table of its sixteen files, and of what each one shows of
  Fortran 90.

This section uses fcalc the way section 1 used AVERAGE, but the other way
round: not one small program through every pass, but one large program
through the parts of the compiler that only a large program reaches.

### Sixteen files and their compilation order

fcalc is 11,017 lines of Fortran 90 (about a fifth of them comments, for a
reader learning the language and the numerical methods), in fifteen modules
and a main program, with each file one unit. Compiled
`/G_FLOATING /OPTIMIZE`, they are 64,560 lines of MACRO and 336 routines.
The image, linked against FTNRTL, MTHRTL, LIBRTL, and LBRSHR, is 528 blocks.

The files must be compiled in the order given in
`internal/fcalc/src/compiles.txt`:

```text
FCPLATFORM FCKINDS FCMESSAGES FCVALUES FCARRAYS FCLEXER FCTREE FCSYMBOLS
FCFUNCS FCPOLY FCMATRIX FCEVAL FCNUMERIC FCPLOT FCSTATE FCALC
```

The order matters because each compilation of a module writes
`NAME.F90$MOD`, the text of the module (section 31), and a USE reads it.
FCVALUES uses FCKINDS and FCMESSAGES, and FCEVAL, near the end, uses nearly
everything. That is the only coupling at compile time. Each MACRO file is
assembled alone, and LINK joins them by resolving names such as
`G^FCVALUES.V_ADD`; the name of a module procedure combines the name of its
module and its own (`Unit.LinkName`, section 31). A change to the private
code of a module changes nothing that its users see. Because
`writeModuleFiles` rewrites a module file only when `sema.ModuleDigest`
changes, a build tool that watches file times would rebuild only that
module.

fcalc ships with govax (`SYS$SYSTEM:FCALC.EXE` on the system volume), and
its image is built the way the FTNRTL image is (section 14).
`internal/fcalc/build` compiles, assembles, and links in Go. It keeps the
text of each module in memory for the next USE (with a `sema.ModuleFinder`
of its own) instead of in files, fixes the times, and names the compiler
(`GOVAX FORTRAN V…`, as the FORTRAN command does) and the linker with the
version the image records, so that `TestCommittedImage` can check the
committed image against the sources, byte for byte.

### One line: `a + (-b)`

This is the whole of the subtraction in FCVALUES:

```fortran
  type value
    complex(rk) :: z
    integer :: err
  end type value

  interface operator(+)
    module procedure v_add, v_plus
  end interface

  interface operator(-)
    module procedure v_sub, v_neg
  end interface
  ...
  function v_sub(a, b) result(v)
    type(value), intent(in) :: a, b
    type(value) :: v

    v = a + (-b)
  end function v_sub
```

A VALUE is a complex number and an error code, so that an error travels
with the result of every operation instead of stopping the program (the
reason is explained below). The compiler produces the following from it:

```text
; Storage map for FCVALUES.V_SUB, a TYPE(VALUE) function
;   V     TYPE(VALUE)              hidden argument 1  @FCVALUES.V_SUB.V(AP)
;   A     TYPE(VALUE), INTENT(IN)  argument 2         @FCVALUES.V_SUB.A(AP)
;   B     TYPE(VALUE), INTENT(IN)  argument 3         @FCVALUES.V_SUB.B(AP)
...
FCVALUES.V_SUB.$T1:
	.BLKL	8			; characters, for one statement
FCVALUES.V_SUB.$T2:
	.BLKL	8			; characters, for one statement
...
	.ENTRY	FCVALUES.V_SUB,^M<R2,R3,R4,R5>
;  392      v = a + (-b)
	PUSHAB	@FCVALUES.V_SUB.B(AP)
	PUSHAB	FCVALUES.V_SUB.$T2
	CALLS	#2,G^FCVALUES.V_NEG
	PUSHAB	FCVALUES.V_SUB.$T2
	PUSHAB	@FCVALUES.V_SUB.A(AP)
	PUSHAB	FCVALUES.V_SUB.$T1
	CALLS	#3,G^FCVALUES.V_ADD
	MOVC3	#32,FCVALUES.V_SUB.$T1,@FCVALUES.V_SUB.V(AP)
;  393    end function v_sub
	RET
```

The decisions of four phases are in those eleven instructions.

**The type is 32 bytes, not 20.** The storage map of the module shows this:

```text
;   Type VALUE, 32 bytes
;     +0     Z     COMPLEX*16
;     +16    ERR   INTEGER
```

VALUE is not a SEQUENCE type, so it is laid out with natural alignment
(section 30). Each component is on a boundary of its own size, here 16 for
the COMPLEX\*16, and the whole type is a multiple of its largest boundary, so
that in an array of VALUEs every Z is aligned too. `SEQUENCE` would have made
it 20 bytes, at the cost of misaligned Zs. The VAX does not fault on a
misaligned operand, as some machines do; it is only slower. The choice
follows the rule of the language, not of this machine.

**The operators are chosen at compile time.** Neither `-` nor `+` has a
meaning for a derived type, so sema looks among the functions that the
interface of each operator names (`resolveOperator` in
`sema/operators.go`, by the rules of section 28). `-b` has one operand,
which fits V_NEG and not V_SUB, and `a + ...` has two, which fit V_ADD. From
then on, each is an ordinary function reference. There is no dispatch when
the program runs, and nothing in the MACRO shows that there was an operator.

**A value larger than 8 bytes goes through a hidden argument** (section 30).
A function value of up to 8 bytes is returned in R0 and R1. A larger value is
written where the caller specifies, through an argument that the source does
not show, the first one. So each call here receives a temporary from the
statement's pool:

- V_NEG writes −B into `$T2`, which is then the second argument of V_ADD.
- V_ADD writes the sum into `$T1`.

(The pool began with CHARACTER temporaries, hence the comment; every
temporary of a given number of bytes now shares it, through `textTemp` in
`ir`.) The V of V_SUB itself is also a hidden argument, so the result is
moved there whole, by `MOVC3`.

**What the compiler does not do.** The last move could be avoided: V_ADD
could be passed the place of V itself, `@V_SUB.V(AP)`, because the standard
prevents the result of a function from being associated with its arguments.
The compiler instead always passes a temporary, and never the target of the
assignment, which is safe for every function without asking whether the
target could reach the arguments. For fcalc, that costs one 32-byte move per
operation, beside two or three calls. It is the scalar equivalent of
computing `A = F(X)` directly into A, which section 35 measured and left
undone.

### A tree walked by pointers

fcalc parses each line into a tree of NODEs (FCTREE), and evaluates the
tree recursively (FCEVAL). The operands of a NODE are a list: KID points to
the first, and the NEXT of each one points to the one after it:

```text
;   Type NODE, 96 bytes
;     +0     KIND    INTEGER
;     +4     OP      INTEGER
;     +8     COLUMN  INTEGER
;     +12    NAME    CHARACTER*31
;     +48    NUMBER  TYPE(VALUE)
;     +80    KID     TYPE(NODE), POINTER
;     +84    NEXT    TYPE(NODE), POINTER
```

A scalar pointer is just an address, a longword (section 32), which is how a
type can contain a pointer to itself: its size does not depend on its own
size. This is the `if(c, a, b)` of FCEVAL, which evaluates only the arm that
it chooses, so that a user's recursive function can stop:

```fortran
  recursive function choose(p, f) result(v)
    type(node), pointer :: p
    type(frame), intent(in), optional :: f
    type(quantity) :: v
    type(node), pointer :: arm
    logical :: chosen
    ...
    if (chosen) then
      arm => p%kid%next
    else
      arm => p%kid%next%next
    end if
    v = evaluate(arm, f)
  end function choose
```

This is its storage map, and the code for the two pointer assignments:

```text
; Storage map for FCEVAL.CHOOSE, a RECURSIVE TYPE(QUANTITY) function
;   V       TYPE(QUANTITY)                     hidden argument 1  @FCEVAL.CHOOSE.V(AP)
;   P       TYPE(NODE), POINTER                argument 2         @FCEVAL.CHOOSE.P(AP)
;   F       TYPE(FRAME), INTENT(IN), OPTIONAL  an argument        @FCEVAL.CHOOSE.$A3(FP)
;   ARM     TYPE(NODE), POINTER                FP-112             FCEVAL.CHOOSE.ARM(FP)
;   CHOSEN  LOGICAL                            FP-108             FCEVAL.CHOOSE.CHOSEN(FP)
...
;  622        arm => p%kid%next
	MOVL	@FCEVAL.CHOOSE.P(AP),R0
	MOVL	80(R0),R0
	MOVL	84(R0),FCEVAL.CHOOSE.ARM(FP)
...
;  624        arm => p%kid%next%next
	MOVL	@FCEVAL.CHOOSE.P(AP),R0
	MOVL	80(R0),R0
	MOVL	84(R0),R0
	MOVL	84(R0),FCEVAL.CHOOSE.ARM(FP)
```

P is a pointer dummy, so its argument is the address of the caller's pointer
(section 32), and `@P(AP)` loads the pointer itself: the address of the node.
Each `%KID` or `%NEXT` through a pointer is then one `MOVL` from the offset
of the component (`fieldPlace` and `pointerOf` in `ir`), and `=>` stores the
address that the walk ends with. Nothing is copied, and that is what makes a
tree cheap to walk. The map shows the work of three more phases:

- CHOOSE is RECURSIVE, so ARM and CHOSEN live in its frame, at negative
  offsets from FP (section 23), and a call of CHOOSE from inside an
  evaluation that CHOOSE started receives its own copies.
- F is OPTIONAL, so it is reached through a cell, `$A3`, which the entry
  code fills only if the argument count of the call reaches it
  (section 28). FCEVAL passes F, the frame of parameter values for a user
  function, only inside a user's function.
- Under `/CHECK=POINTERS`, each of those loads receives a test first
  (section 35), and an unassociated KID would stop the program with the
  FTNRTL error NOTASSOC, rather than read address 80.

### Designing for agreement across machines

fcalc was required to print the same lines on govax, under gfortran on an
IEEE host, and on a real VAX. Most of that depends on the design of the
program, not on the compiler. It is worth explaining why, because a compiler
writer meets the same differences:

- **Range.** The kind used by fcalc is `SELECTED_REAL_KIND(15, 300)`, the
  precision and range of IEEE double. Compiled `/G_FLOATING`, that is
  REAL\*8 in G_floating, with the same 53 bits. Under the default,
  D_floating, whose REAL\*8 reaches only 1E38, the same request is answered
  with REAL\*16, H_floating. The program still compiles and runs, which is
  the purpose of requesting a kind by need rather than by size (section 25),
  but it is twice the size and slower, so fcalc is built `/G_FLOATING`.
- **Nothing traps.** A VAX faults on floating overflow, division by zero,
  and a reserved operand, where an IEEE machine produces an infinity or a
  NaN and continues. So every operation in FCVALUES checks its operands
  before computing (`|x*y| > LIMIT` is tested as `|y| > LIMIT/|x|`, which
  cannot overflow), and returns a VALUE with an error code instead. That is
  the purpose of the ERR component of VALUE.
- **Underflow** produces zero on both machines only if the program never
  creates a denormal, which the VAX does not have. fcalc itself treats a
  value below TINY as zero.
- **Digits.** Twelve significant digits are displayed by default, so the
  last bits, where MTHRTL and the host's library may differ, do not reach
  the output.

The compiler's part is to compute what the source specifies. No pass of the
optimizer reassociates arithmetic (it swaps only the operands of a
commutative operation, which is exact), so every build computes the same
bits, and fcalc printed the same lines in every build. The checking builds
proved their worth on the *program*: `/CHECK=UNDERFLOW` found that the
formatting code of fcalc multiplied a value near 1E-300 by 1E-12, which an
IEEE machine silently turns into a denormal, and on which a VAX faults under
the check.

### Findings from fcalc

fcalc was written one subtask at a time. The scripts of each part were
worked out by hand from the mathematics and then run in every build, and the
compiler bugs that fcalc found were fixed in subtasks of their own, each
with a corpus program or test that covers it:

| What failed | Why | Fixed in |
| --- | --- | --- |
| `REAL(Z)` of a COMPLEX(8) was REAL\*4 under `/F90`, and `CMPLX(X, Y, 8)` of constants lost all but 24 bits | VAX FORTRAN's Table D-3 read where Fortran 90 reads differently; the constant computed in COMPLEX\*8 and converted | `sema`'s `fortran90Readings`, `evaluator.complexType` |
| An INTENT(IN) dummy as a READ's internal file was INTENTIN | A READ's internal file is read, not given a value | `sema`'s `sourcePlace` |
| A section of a scalar record's array component under `/CHECK=BOUNDS` crashed the compiler | The bounds were asked of the record, which has none, before the field | `ir`'s `checkSubscripts` |
| `/OPTIMIZE/CHECK=ALL` made a byte branch MACRO couldn't reach | `@(Rn)` is assembled `@0(Rn)`, two bytes, and was counted as one | `codegen`'s `operandBound` (now `macgen`'s) |
| An internal procedure of a module procedure with a long name was called by a name nothing defined | The call divided `M.HOST.INNER` at the first period, the definition at the last; past 31 characters each was shortened from a different prefix | `ir`'s call naming |
| `N = SIZE(Z)` of an INTENT(OUT) dummy was INTENTOUTREF | An inquiry asks about the dummy's shape, not its value | `sema`'s `noteInquired` |
| `rand()` stopped `/CHECK=ALL`'s build with ADJARRDIM | Under Fortran 90 an adjustable array may have no elements | `ir`'s `checkArrayBounds` |
| `'0123456789'(K:K)` was a syntax error | A substring of a literal constant, which Fortran 90 allows | `parse`'s `isCharLiteral` |
| VMS's MACRO refused six modules with DIRSYNX | The compiler wrote a bare `.ASCII` for a text of no characters, and govax's MACRO had accepted it | `codegen`'s `asciiPieces`; govax's MACRO refuses it as VMS's does |
| VMS's objects of fcalc's MACRO differed from govax's | govax's MACRO stored a repetition factor (`.LONG 0[2]`) as bytes, where VMS's stacks the value and count; govax's LINK couldn't run those commands | `asm`'s `emitRepeated`, `link`'s `storeRepeated` |

Three things stand out.

**Each bug was two features meeting.** None was in a construct that a phase
had set out to compile, and the programs of each phase had passed. The pairs
were a bounds check and the section of a component, a long name and an
internal procedure, an inquiry and INTENT(OUT), and a substring and a
literal. The programs of a phase test its features; a real program tests
their combinations, which no one writes on purpose.

**A build mode must be compared as a whole.** Three of the bugs showed up in
only one build. One of them, the empty adjustable array, stopped the
`/CHECK=ALL` build in the middle of a script, and the rest of that script's
input was read as the start of the next run, which still appeared to pass.
Since then, the whole output of each build is checked against the expected
output of every script (`TestFcalcMilestone`, ten builds), not just checked
for having run.

**The real machine was again less forgiving** (the lesson of section 20).
The empty `.ASCII` had assembled on govax ever since the code generator
first wrote one, and only the VMS MACRO reported it as wrong. Getting there
found one more leniency, below the compiler. The index file of the exchange
volume had an extension header created by the govax disk library, and the
VMS file system crashed the VAX when reading it. The round worked around it
(by creating the volume with room for its headers, `/HEADERS=`), and why VMS
rejects the header is still an open question (see DEVIATIONS.md). The
comparison of objects found the repetition factor, and also one place where
the VMS MACRO packs records by a rule that no probe has explained.
`testdata/tir111` reproduces it, and the bytes that it stores are the same.

fcalc found bugs in itself in the same way. The rehearsal of the VMS round on
govax, with input from a file, showed that the record of its prompt stays
open after the read. Under the Fortran 90 nonadvancing rules, FTNRTL ends
the record of a prompt only at a READ from a terminal, as the VMS library
would, and fcalc had assumed a terminal. What it did not find is worth as
much. gfortran, building fcalc plainly, optimized, and with every run-time
check it has and floating-point traps enabled, printed every line the same,
so the design described in the previous part held. The one disagreement is
a matter of interpretation. govax rejects a public type with a component of
a type that is private in the using module (ACCESSCOMPONENT, the Phase 106
reading of sections 4.4.1 and 5.2.3 of the standard), where gfortran accepts
it, so the modules of fcalc declare such types PUBLIC.

### Testing a whole program

fcalc, and through it the compiler, is tested as follows:

- **Scripts worked by hand.** Each of the eleven scripts in `testdata/fcalc`
  (`basics` to `errors`) has its output worked out from the mathematics
  (with Python for the arithmetic). Plots and long tables were also checked
  against the output of gfortran, and each difference was resolved by hand.
- **Every build.** `TestFcalcMilestone` (`internal/console`) builds fcalc in
  ten ways (`/OPTIMIZE` both ways and `/RECURSIVE` both ways, each with
  paging off and on; `/CHECK=ALL`; and `/DEBUG`). It runs every script in
  each build, and checks the files that SAVE and LOG write, and the foreign
  command.
- **The tools.** `TestFcalcTools` (`internal/dclcmd`) runs
  `/LIST/CROSS_REFERENCE`, `/STANDARD=F90`, and `/WARNINGS=ALL` on every
  module, and each remaining message is listed with its reason
  (`fcalcToolMessages`). `TestFcalcDebugger` checks a debugger session
  against a log: a breakpoint in the evaluator at each level of recursion of
  a user function, and EXAMINE through the pointers of a tree
  (`FN%BODY%KID%OP`).
- **gfortran**: `testdata/fortran/gfortran/compare.py` builds fcalc in three
  ways, and compares every line of every script and file.
- **VMS**: `testdata/f90r` has the VMS 7.1 MACRO and LINK build FTNRTL and
  fcalc from the govax MACRO files (four builds) and run every script.
  `TestF90ROracle` checks the govax run of the same procedure against the
  VMS log, and `TestF90RObjects` checks the output of the govax MACRO
  assembler against the VMS objects.

If you are writing a compiler and no real program in its language is
available, write one: not a test, but a tool that you would use, large enough
that you stop thinking about the compiler while you write it. That is when
you write the combinations that a test writer would not. The first part of
fcalc, the expressions and the prompt, found two compiler bugs.

## 37. Fortran 95 (Phase 112)

Fortran 95 is a small revision of Fortran 90, and most of it is not new
machinery but new *rules* over the machinery that sections 24 to 35 built:

- FORALL assigns over an index set, which the scalarizer of section 27
  already knew how to do for a section.
- ELEMENTAL procedures are called element by element, which section 33
  already did for the elemental intrinsics.
- Default initialization is an initial value, which section 8 already
  placed, except that it must sometimes be placed at every call.

What Fortran 95 changes is *when* those things happen, and *what a program
may rely on*, and those are what a compiler gets wrong. This section is
about the decisions more than about the code.

govax compiles Fortran 95 under the same `/F90` qualifier as Fortran 90
(Decision 2 of Phase 112); there is no Fortran 95 mode. A new form to which
VAX FORTRAN gave no meaning (FORALL, PURE, ELEMENTAL, or a WHERE inside a
WHERE) is compiled under `/NOF90` too. The three forms that change the
meaning of an old text (`A(5:1)`, `I0`, and a `!` in namelist input) apply
only under `/F90`, so VAX FORTRAN programs receive the answers that they
always received.

The section follows a short program, a rod heated at one end:

```fortran
module heat
  implicit none
  type cell
    real :: t = 20.0
    logical :: fixed = .false.
  end type cell
contains
  pure real function mean(a, b)
    real, intent(in) :: a, b
    mean = (a + b) / 2.0
  end function mean

  elemental real function clamp(x, lo, hi)
    real, intent(in) :: x, lo, hi
    clamp = min(max(x, lo), hi)
  end function clamp
end module heat

program rod
  use heat
  implicit none
  integer, parameter :: n = 8
  type(cell) :: bar(n)
  real :: t(n)
  integer :: i, step

  bar(1)%t = 100.0
  bar(1)%fixed = .true.
  do step = 1, 3
    forall (i = 2:n-1, .not. bar(i)%fixed)
      bar(i)%t = mean(bar(i-1)%t, bar(i+1)%t)
    end forall
  end do
  forall (i = 1:n) t(i) = bar(i)%t
  print '(1x, 8(1x, f0.1))', t

  where (t > 20.0)
    where (t > 60.0)
      t = clamp(t, 0.0, 60.0)
    elsewhere
      t = t - 1.0
    end where
  elsewhere (t < 20.0)
    t = 20.0
  end where
  print '(1x, 8(1x, f0.1))', t
  print '(1x, a, i0)', 'hottest free cell: ', maxloc(t(2:), dim=1) + 1
end program rod
```

It prints:

```text
 100.0 70.0 40.0 30.0 20.0 20.0 20.0 20.0
 60.0 60.0 39.0 29.0 20.0 20.0 20.0 20.0
hottest free cell: 2
```

Every cell starts at 20 degrees because the type specifies that. Each step
sets every free cell to the mean of its neighbors *as they were before the
step*. In the first step, cell 2 becomes 60, and cell 3 stays 20, because the
new value of cell 2 is not seen until the next step. A DO loop over I would
have produced 60, 40, 30, 25, ... in one step, with each cell reading the new
value of its neighbor. That difference is the whole meaning of FORALL, and
the first thing that its code has to get right.

### Procedure prefixes and recovery from unknown words

A Fortran 95 procedure may start with PURE or ELEMENTAL, beside the
RECURSIVE of Fortran 90, in any order, before or after the type:
`ELEMENTAL REAL FUNCTION`, `REAL PURE FUNCTION`,
`RECURSIVE PURE SUBROUTINE`. The lexer reads these as it reads RECURSIVE
(`headerPrefixes` in `lex/f95stmt.go`), each as a flag on the statement.
That was the easy part.

The survey found the hard part by accident. Before Phase 112, the header of
a PURE function was an unrecognized statement, and an unrecognized first
statement meant that the unit had no header. Its statements then joined the
previous unit, whose END consequently came too early and whose CONTAINS was
in the wrong place, and a dozen messages followed, none of them mentioning
PURE. A compiler that will encounter the words of later standards (Fortran
2008's IMPURE, for example) should recover from a prefix that it does not
know. `lostHeader` does so. If the first statement of a unit would be
unrecognized, but has words before a known prefix, FUNCTION, or SUBROUTINE,
the compiler reports it once and reads the statement from the known word
onward:

```text
%FORT-E-UNRECPREFIX, IMPURE is not a prefix FORTRAN knows, and the rest is read as a SUBROUTINE statement
  at line 16 of ERRS.F90
  impure elemental subroutine twice(x)
  ^
```

The unit keeps its header, its ELEMENTAL, and its END, and the only message
is the one that matters. The same idea runs through the parser: a statement
with an error keeps its place in the tree (section 6), and now so does a
header with an error.

### Empty arrays as (1:0)

Fortran 90 allows an array with no elements, `REAL A(5:1)`, and VAX FORTRAN
reported it as an error, BOUNDORDER. Under `/F90`, govax now keeps such a
dimension. The question was how. Keeping the declared bounds, 5 and 1, with
an extent clamped to zero, would have meant teaching every pass that reads
bounds that the bounds no longer determine the extent. Those passes include
LBOUND and UBOUND (which the standard says are 1 and 0 for an empty
dimension of a whole array), descriptors, and the debugger's table. Instead,
`emptyDimension` in `sema/arrays.go` replaces the bounds with **(1:0)**, and
every later pass sees an ordinary array whose extent is 0. The price is that
the storage map and the module files show `(1:0)` rather than what was
written.

The bug that this found is worth knowing about if you write a compiler. In
three places, `Elements() == 0` had meant *the shape is not known yet* (for
an assumed-size array, for example), but an empty array is a known shape
with no elements. `Symbol.Empty` now distinguishes the two, so DATASIZE and
the size check no longer divide by zero, or refuse an initial value to an
empty array. When "nothing" is a legitimate value, it cannot also be the
signal for "unknown".

### NULL(): a function with no type of its own

Every other intrinsic function has a row in the sema table (section 33):
arguments in, a type out. `NULL()` has no type; it takes the type, kind, and
rank of the pointer to which it is given. So it has no row. Each place where
a pointer value goes asks for it by name (`nullReference` in
`sema/null.go`), and analyzes it against the pointer that it is for
(`nullValue`):

- after `=>`
- in the `=> NULL()` of a declaration
- in DATA
- for a pointer component in a structure constructor
- as the argument for a pointer dummy

Anywhere else, it is NULLPLACE:

```text
%FORT-E-NULLPLACE, a reference to NULL() is a disassociated pointer, so it can stand only where the value of a pointer goes: after =>, in DATA for a pointer, for a pointer component in a structure constructor, or as the argument of a pointer dummy
```

`NULL()` compiles to almost nothing. `P => NULL()` is a NULLIFY. The
`=> NULL()` of a declaration generates no bytes, because the storage of a
static pointer already starts at zero (the choice made in section 32), which
is disassociated. The one place where it costs code is the argument for a
pointer dummy, which must be the address of a pointer. `nullPointer` creates
a cleared pointer that belongs to the statement, and passes that.

A generic name is where `NULL()` becomes interesting. The specific is chosen
by the types of the arguments, and `NULL()` has none, so it fits any pointer
dummy. If that lets two specifics fit, the reference is ambiguous
(NULLMOLD), and the program must specify `NULL(MOLD=P)`, whose type then
decides. Writing this found a bug from Phase 107: the pointer dummy of a
generic was given the address of the *target* rather than that of the
pointer, because `resolveGeneric` passed every actual argument the ordinary
way. No earlier program had a generic with a pointer dummy.

### Default initialization: an initial value, sometimes at every call

A component may specify the value with which every object of its type
starts:

```fortran
  type cell
    real :: t = 20.0
    logical :: fixed = .false.
  end type cell
```

`sema/derived.go` keeps each default as `Field.Default`, and keeps the bytes
of the record with them, as the `Initials` of the structure: the same bytes
that the initial values of a STRUCTURE were (section 13). For the `BAR` of
ROD, an array in a main program, they are initial values, and the dump shows
the values for eight cells:

```text
  initial $LOCAL+0 BAR(1).T REAL = A0 42 00 00
  initial $LOCAL+4 BAR(1).FIXED LOGICAL = 00 00 00 00
  initial $LOCAL+8 BAR(2).T REAL = A0 42 00 00
  ...
```

(`A0 42 00 00` is 20.0 in F_floating, with the words swapped as the VAX
stores them.)

That is correct for the objects of a main program or a module, and for the
SAVE'd objects of a subprogram, which exist once. However, the other locals
of a subprogram do not keep their values between calls, and the manual and
gfortran agree that default initialization does not imply SAVE. So the
following start with their defaults *at every call*:

- such a local
- an INTENT(OUT) dummy (whatever the caller's object held is discarded)
- the value of a function

Here is a module procedure with both kinds:

```fortran
  subroutine start(c, n)
    type(counter), intent(out) :: c
    integer, intent(in) :: n
    type(counter) :: scratch
    ...
```

Its MACRO begins:

```text
	.ENTRY	TALLY.START,^M<R2,R3,R4,R5>
	MOVC3	#12,TALLY.START.$K1,@TALLY.START.C(AP)
	MOVC3	#12,TALLY.START.$K1,TALLY.START.SCRATCH
```

`sema/defaults.go` decides, object by object, which of the two forms each
object takes:

- initial values
- `Unit.Defaults`: assignments of the default bytes of the record (a
  constant in `$PDATA`, `$K1`), which `ir/lowerdefaults.go` performs at each
  entry point, after the allocatable arrays are cleared

The assignments follow these rules:

- An array is set by the scalarizer's loop.
- An OPTIONAL dummy is set only if it is present.
- A dummy is set only at an entry point whose argument list includes it.
- ALLOCATE sets what it creates after each successful allocation.

Two consequences are easy to miss:

- In a RECURSIVE unit, where an initial value makes a local static
  (section 23), a local with defaults stays in the frame. It is set at entry,
  not given a value once, so each level of the recursion receives its own
  copy.
- SAVE of an object of a derived type had been rejected since Phase 105, by
  the VAX FORTRAN rule for records, applied to derived types too. Fortran 90
  allows it, and with default initialization, SAVE is what decides which way
  the defaults go, so the old rejection was found and removed.

### PURE: checks in the existing analysis

A PURE procedure has no side effects:

- It changes nothing except its own locals and its value (and, for a
  subroutine, its INTENT(OUT) and INOUT dummies).
- It performs no I/O except to internal files.
- It calls only PURE procedures.

Fortran 95 needs that promise for FORALL and ELEMENTAL, whose order of
evaluation is up to the processor. If a function referenced in a FORALL
could change a global, the answer could depend on the order in which the
tuples were processed.

There are a dozen rules, and the tempting design is a pass of its own that
walks the statements of every PURE procedure looking for violations. govax
does not do that, because each rule concerns something that the analysis
already finds for another reason. An assignment to a dummy already went
through `checkIntentIn`, which rejects an INTENT(IN) dummy. It now also asks
`pureDefines` whether the thing being defined is a *global* (a variable of a
module or of a host, or one in COMMON) in a PURE unit. Every place where
INTENTIN was checked (assignment, a DO variable, an input item, a specifier,
ALLOCATE of a component) is now also checked for globals, at no extra cost,
and no place can be forgotten that INTENT(IN) did not already forget. The
message states which rule was broken, and why:

```text
%FORT-E-NOTPURE, CALLS, a variable of the module STATS, can't be given a value in a PURE procedure
  at line 7 of ERRS.F90
      calls = calls + 1
  ----^
```

The other rules are checked where their subject is seen:

- `checkPure`, at the end of the unit, examines the INTENTs of the dummies,
  the SAVE attributes and initial values of the locals, and `unit.calls`,
  the list of every procedure that the unit references. Each of those must
  reach a PURE procedure through an explicit interface.
- `pureStatement` rejects STOP, PAUSE, and I/O other than to internal files.
- A PURE interface body for a procedure that is not PURE is INTERFACEDIFF.
- A procedure not declared PURE, passed to a dummy procedure whose interface
  specifies PURE, is PUREACTUAL.

PURE also lets a function compute the bounds of a declaration, as a
*specification function*: `CHARACTER (LEN=WIDTH(N)) :: LINE`, where WIDTH is
a PURE module function. `boundFunction`, which already accepted the
intrinsic inquiries in bounds (section 29), accepts such a function too.
Lowering needed nothing, because the bounds are already computed at entry.
One of the standard's rules was left out on purpose: a specification function
may not be recursive. Under `/RECURSIVE` every unit is recursive, and the
text of a module records that, so the rule would have made a program legal or
not depending on a compiler option. The corpus found exactly that: the same
program failed only in its `/RECURSIVE` run.

### ELEMENTAL: calls inside the scalarizer's loops

`CLAMP` is written for scalars and called with arrays:

```fortran
      t = clamp(t, 0.0, 60.0)
```

This means `T(K) = CLAMP(T(K), 0.0, 60.0)` for every K. The obvious lowering
uses a temporary: call CLAMP once per element into an array of results, and
then assign. govax does not create one. The scalarizer of section 27 already
turns an array expression into a loop nest with the elements of the
expression at its leaves, and the elemental *intrinsics* (`SQRT(A)`) are not
leaves: the scalarizer reaches into their arguments, so `SQRT(A(K))` is
computed at each element. An elemental reference is handled the same way.
`funcRef` creates a `FuncRef` with `Elemental` set and the shape of the
arrays (`CLAMP(T[], 0.0, 60.0)(8)` in the dump), and `Scalarize` reaches into
it as it reaches into SQRT. The call is inside the loop:

```text
ROD.$25:
	PUSHAL	ROD.$K3
	PUSHAL	ROD.$K2
	MOVL	ROD.$I3,R0
	PUSHAL	ROD.T-4[R0]
	CALLS	#3,G^HEAT.CLAMP
	MOVL	ROD.$I3,R1
	MOVF	R0,ROD.T-4[R1]
```

The fact that the target is also an argument is not a problem. The overlap
analysis (section 27) sees the arrays that the call reads through its
arguments (`Leaves`), and here T(K) is read and written at the same element,
so the loop is safe in any order. `R(2:5) = CLIP(R(1:4), ...)` would run
downward instead. The CALL of an elemental subroutine also receives a shape,
`Call.Shape`, and the `elementalCall` of lowering (the one used for MVBITS in
section 33) calls the subroutine once per element, in array element order.

Two parts of the language had to choose between an elemental procedure and
a specific one:

- A generic name may have both a specific for vectors and an elemental
  specific for scalars. The standard prefers an exact fit, so
  `resolveGeneric` tries every specific for an exact fit first, and only then
  tries elemental specifics element by element. A vector selects the vector
  specific, and a scalar or a matrix selects the elemental one.
- An elemental *defined assignment*, such as `CELLS = 'X'` through an
  elemental subroutine, is a call per element whose value is, by the
  standard's rule, computed in full before the target changes.
  `elementalAssignment` gives the call the order of the array assignment
  (`Call.Order`), so `maskedCall` either runs it in a safe direction or
  first computes the value into a temporary. Inside a WHERE, the same call
  is masked.

### FORALL: an index set, not a loop

A FORALL looks like a DO loop and is not one.
`FORALL (I = 2:N-1) V(I) = (V(I-1) + V(I+1)) / 2` means: compute the right
side for every I, *then* assign them all. The standard says that the values
may be computed in any order, even simultaneously. What it guarantees is
that no evaluation sees any of the assignments. A DO loop guarantees the
opposite.

So the first question about each FORALL is whether it can be executed as a
loop anyway. It can if nothing that the value or the mask reads is in the
target's storage, except at the target's own element; then processing the
tuples in turn gives the same answer. That is the case for the second FORALL
in ROD, `forall (i = 1:n) t(i) = bar(i)%t`, which reads BAR and writes T,
and its code is one loop:

```text
ROD.$11:				; FORALL (line 34), index I's body
	MULL3	ROD.$I2,#2,R0
	MOVL	ROD.$I2,R1
	MOVF	ROD.BAR-8[R0],ROD.T-4[R1]
	INCL	ROD.$I2
	DECL	ROD.$C4			; one pass fewer
	BLEQ	ROD.$12
	BRW	ROD.$11
```

The first FORALL reads `BAR(I-1)%T` and `BAR(I+1)%T`, and writes
`BAR(I)%T`, so it cannot be a loop, and the dump says so:

```text
30            FORALL (I = 2:7, (.NOT.:L BAR[I].FIXED:+4))
31              BAR[I].T:+0 = MEAN(BAR[(-:I I 1)].T:+0, BAR[(+:I I 1)].T:+0)  [in temporaries]
32            END FORALL
```

`forallOrder` in `sema/forall.go` decides with `readsElsewhere`:

- A reference with the same text as the target (by `DumpExpr`) is the
  target's own element, and is skipped.
- Any other reference to the target's storage is a conflict.
- The arguments of a function are examined by the same rule, unless the
  function could reach the target in some other way.

Section 27 asked a finer question, whether the elements of a section run up
or down, so that a loop in the right direction would do. The subscripts of a
FORALL are arbitrary expressions of the indexes, so govax asks only the
coarse question, and a FORALL that fails it goes through temporaries.

When it uses temporaries, lowering (`ir/lowerforall.go`) creates two loop
nests:

1. The first computes the mask for every tuple into a LOGICAL temporary and,
   where the mask holds, the value into a temporary of the target's type
   (`$W2` and `$W1`, six elements each, because I runs from 2 to 7).
2. The second stores each kept value where its mask held.

```text
B3:  ; FORALL (line 30), index I's body
  assign $I1 = add.L($I2, 1)
  assign $W2-4[$I2] = not.L(BAR-4[mul.L($I1, 2)])
  branch $W2-4[$I2] B4 B5
B4:
  call HEAT.MEAN(ref BAR-16[mul.L($I1, 2)], ref BAR[mul.L($I1, 2)]) -> $W1-4[$I2]
  jump B5
  ...
B7:  ; FORALL (line 30), index I's body
  assign $I1 = add.L($I2, 1)
  branch $W2-4[$I2] B8 B9
B8:
  assign BAR-8[mul.L($I1, 2)] = $W1-4[$I2]
```

Each nest counts from 1 (`$I2`), and computes the index from the count
(`$I1`, the I of the FORALL), because the temporaries are indexed by
position in the index set, whatever the bounds and stride. Note that MEAN is
called only where the mask holds. The standard evaluates the value only for
the active tuples, which matters if the evaluation would fault elsewhere.

The FORALL index I is not the variable I of ROD. It is a symbol in the
statement's own scope (`newInnerScope`, as for the dummies of a statement
function), which takes only its type from the unit's I. ROD's I is left
alone, and its `$LOCAL` cell is never touched. The bounds are also read in
the statement's scope, so a bound that uses an index finds it, and is
rejected (FORALLBOUND). And MEAN must be PURE, or the statement is
FORALLPURE:

```text
%FORT-E-FORALLPURE, CUBE isn't declared PURE, so it can't be referenced in a FORALL
```

**The construct** holds several statements, which are executed one after
another, each for every tuple before the next starts. Each statement is
judged on its own, as a step: it is executed in turn if possible, and
otherwise through temporaries (`finishForall` in `sema/forallorder.go`,
which judges the outermost FORALL once, with the indexes of every level).
The rules are as follows:

- A nested FORALL adds indexes, and its bounds may use an outer index, so
  `FORALL (J = 1:I)` inside `FORALL (I = 1:N)` walks a triangle. Lowering
  makes it a level inside the loops of the outer level (`forallLevel`).
- A mask that a later statement of the construct may change is computed for
  the whole index set first (`MaskTemp`), because the standard evaluates the
  mask once, at the start of the construct.

In Phase 112, the cases that did not fit these rules were NOTIMPL by name.
They are rare, and each needed a temporary of a shape that the code did not
yet build. Phase 113 added them; they are the subject of the next part.

### Recording the stores (Phase 113)

Temporaries with the shape of the index set suit a scalar assignment over a
rectangle of tuples: one value per tuple, at a position that the counters
name. Many statements are not like that:

- The tuples of an array assignment each store a whole section, possibly of
  a different length each time.
- The length of a CHARACTER target may be known only at run time.
- The "value" of a pointer assignment is a descriptor.
- The store of a defined assignment is a call.
- A triangle of tuples has no rectangle to index.
- In `V(V(I)) = 0`, the *address* must be computed before anything is
  stored.

What all of these share is the standard's rule: compute everything, then
store.

So the compiler stops trying to shape a temporary, and records the stores
instead (`ir/lowerrecord.go`; `Forall.Recorded` in sema). The statement is
lowered three times over the same walk of the tuples, where the walk is the
statement's own lowering: the scalarizer's loops, the masks of a WHERE, and
the loops of an elemental call. Each time, a store to the program's storage
is intercepted where it would happen (`assignScalar`, `moveRecord`, `call`,
`pointerAssign`, and `nullify`, each of which asks `recordsStore`):

1. **Sizing**: each store adds the size of its entry to a counter, and
   nothing is written.
2. **Recording**: a buffer of that size is obtained as a run-time temporary
   of the statement, and each store writes an entry there: the address of
   the target, its length, the length of the value, and the value, converted
   to the type of the target (a CHARACTER value is padded to the length of
   the target).
3. **Playing back**: a counted loop over the entries performs each store, at
   its address.

A store "to the program's storage" is one whose target's symbol does not
belong to the compiler (that is, not bound for the statement, and not named
with `$`). So the walk's own temporaries (those of a mask, or of an
overlapping array assignment) are written as usual. Two kinds of entry need
more explanation:

- The entry of a pointer assignment holds the pointer's own storage as the
  assignment would leave it: an address, the descriptor of a CHARACTER
  pointer, or the descriptor of an array pointer, described in a cell of the
  statement. Playing back moves its bytes.
- The entry of a defined assignment holds the value, with its own length.
  Playing back calls the subroutine with the target, reached through the
  recorded address, and with the value in the buffer. Each of those is a
  symbol of the statement, bound to a place computed at run time
  (`slotSymbol`), so `l.assign` and `l.call` lower them like any other names.

A WHERE in a FORALL executes each assignment for every tuple before the
next, so it is one recording per assignment, lowered with the other
assignments left out (`sema.WhereOnly`). Each pass tests the masks again,
which is correct only if the assignments of the WHERE do not change what the
masks read. A WHERE of more than one assignment that does change them is
still NOTIMPL. The same recording serves an elemental defined assignment,
outside any FORALL, whose CHARACTER value of run-time length overlaps its
target (`ArrayOrder.Recorded`); a temporary for the value would need the
length of its elements.

The header has a list of its own. The bounds of a nested FORALL are computed
once, when it is reached, and its mask is computed once for the tuples. If
its statements change what they read, recomputing them in the walk of each
statement would be wrong. Where the index set is a rectangle, a mask goes
into a temporary (`MaskTemp`). Otherwise, the tuples of the FORALL are listed
when it is reached (`Forall.List`, `forallList`):

1. One walk counts the tuples.
2. A second walk puts the indexes of each tuple in a column of an INTEGER
   temporary.
3. Every statement under the FORALL walks the list (`walkList`) instead of
   the loops.

The FORALL's own mask, and those around it, are tested while listing, so the
list holds only the active tuples.

Two old bugs surfaced on the way:

- `forallVaries`, which reports whether the bounds of a nested FORALL use an
  outer index, looked only for a bare name. So `FORALL (J = 1:I-1)` counted
  as a rectangle, and lowering computed its bounds before I had a value.
- The test of a mask in the loops of a FORALL released every run-time
  temporary of the statement, including the list and the buffer, at the
  first tuple. (`forallMasked` now keeps the statement's own temporaries
  separate.)

`testdata/fortran90/forallrec.f90` runs each case. gfortran agrees, except
on the pointer and defined assignments, which it performs tuple by tuple.

### WHERE inside WHERE: a chain of masks

The WHERE of Fortran 90 has one mask and its complement. In Fortran 95, a
WHERE may be nested, and its ELSEWHERE may have a mask of its own, so a
statement deep inside is controlled by several masks together. In ROD,
`t = t - 1.0` runs where `T > 20.0` held and `T > 60.0` did not. The
standard is precise about *when* each mask is computed:

- A nested mask is evaluated only where the masks around it hold.
- The mask of a masked ELSEWHERE is evaluated only after the block before it
  has run, so it sees what that block assigned.

That rules out computing every mask at the start.

`generalWhere` in `ir/lowerwhere.go` gives each statement its control mask
as a *chain*: a list of mask temporaries, each tested in turn, and possibly
negated. Each mask is computed into its temporary when its WHERE or
ELSEWHERE is reached, under the chain that controls it:

```text
B16:  ; array (line 38), dimension 1's body
  branch $W3-4[$I1] B17 B18
B17:
  assign $W4-4[$I1] = gt.F(T-4[$I1], 60.0)
  ...
B26:  ; array (line 41), dimension 1's body
  branch $W3-4[$I4] B27 B30
B27:
  branch $W4-4[$I4] B29 B28
B28:
  assign T-4[$I4] = sub.F(T-4[$I4], 1.0)
```

- `$W3` is `T > 20.0`.
- `$W4` is `T > 60.0`, computed only where `$W3` holds. Line 41 runs where
  `$W3` holds and `$W4` does not.
- The `$W5` of the masked ELSEWHERE, `T < 20.0`, is computed after the
  nested WHERE has run, where `$W3` does not hold.

The program could have divided by a value that the outer mask tested for
zero, and nothing would fault. A WHERE with one mask, the Fortran 90 form,
is lowered as before, and the fusion of the optimizer (section 35) still
applies only to that form.

### Intrinsics and FTNRTL

The changes to the intrinsics are small, and each went where its kind
already lived:

- MAXLOC and MINLOC with DIM= are reductions like MAXVAL (section 27). So
  `maxloc(t(2:), dim=1)` is one loop with two accumulators, the position
  found so far and the value there:

```text
B42:  ; array (line 47), dimension 1's body
  assign $T3 = T[$I6]
  branch eq.L($T1, 0) B44 B43
B43:
  branch gt.F($T3, $T2) B44 B45
B44:
  assign $T2 = $T3
  assign $T1 = $I6
```

  `$T1` starts at 0, meaning "nothing seen", and a later element replaces
  the best one only if it is strictly greater, so the first of several equal
  values wins, as the standard specifies.
- The KIND= arguments of CEILING and FLOOR use the existing KIND= machinery
  of INT and NINT (section 25).
- CPU_TIME is an intrinsic subroutine like DATE_AND_TIME. It calls the
  FTNRTL routine `FTN$CPU_TIME_F` (or `_D`, `_G`, or `_H`, depending on the
  format of the argument), which asks `$GETJPIW` for the CPU time of the
  process in 10 ms ticks.

The two changes to FTNRTL are both under the F90 flag of section 34, because
VAX FORTRAN gave their texts other meanings:

- **A zero width**, `I0` or `F0.1` (the PRINT statements of ROD use
  `F0.1`), writes a value in the fewest columns that can hold it. The output
  paths already counted the columns of a value before comparing them with
  the width, so `I0` takes that count as the width (`ZERO_WIDTH` in
  `ftn_edit.mar`). `F0.d` lays out the number as if the width were the room
  left in the record (`L_ZERO` in `ftn_float.mar`), and then writes only its
  own columns.
- **A `!` in namelist input** starts a comment. The one routine that skips
  blanks for list-directed and namelist input, `FTN$$LI_SKIP`, skips the
  rest of the record after a `!`, in a namelist READ with the flag.

Without the flag, `I0` is still a field too narrow for anything
(OUTCONERR), and `!` is still SYNERRNAM; `testdata/fortran/zerovax.for`
checks that they stay so.

### Tool support

`/STANDARD=F90` judges by Fortran 90 with the Fortran 95 additions (there is
no F95 keyword), so it flags none of them, and `/STANDARD=F77` flags each as
an extension. Its obsolescent list is now that of Fortran 95, and the
features that Fortran 95 deleted receive a message of their own, which is
still only informational, because govax compiles them:

```text
%FORT-I-DELETED, deleted in Fortran 95: the PAUSE statement
```

Section 35 described both messages. A cross-reference shows PURE or
ELEMENTAL after the type of a procedure, and gives each FORALL index a row of
its own (`I  INTEGER FORALL index`), so a reader can tell the I of the FORALL
from the I of the unit. The debugger needed no change. A FORALL index has no
storage of its own (it lives in a pooled `$In` cell, which is absent from the
`/DEBUG` table), so EXAMINE of I shows the variable of ROD, which the FORALL
leaves unchanged. That is what the program means, although not always what
its reader expects.

### Findings from the test programs

Each subtask added a program to `testdata/fortran90`, with its output worked
out by hand from the standard and the HP manual, and gfortran `-std=f95`
printed the same output:

- `zerosize`, `nulls`, `defaults`, `pures`, `elementals`, `foralls`,
  `forallc`, `wheres`, and `intrins`
- `zerowid`, with `zerowidvms` (the govax-specific choices) and the VAX side,
  `testdata/fortran/zerovax.for`

Then `modules/colony`, Conway's Life in three files, used all of them
together: cells with default values, an elemental defined assignment, an
ELEMENTAL function of the whole board, PURE functions in FORALL, a WHERE in a
WHERE, MAXLOC with DIM=, and a NAMELIST with comments. It ran correctly the
first time in every mode, which says more about the programs of the subtasks
than about COLONY.

The bugs were in the old code, found by the new rules:

- the pointer dummy of a generic (Phase 107)
- SAVE of a derived type rejected (Phase 105)
- `Elements() == 0` meaning two things (Phase 102)
- the debugger showing one element of an empty array (it stepped before
  testing the bounds)
- `/WARNINGS=NOGENERAL` holding back messages that `/STANDARD` requested
  (Phase 110)
- the CALL of an intrinsic subroutine never judged by `/STANDARD` at all
- NULL mentioned nowhere in a cross-reference

Each is covered by a test of its own. The pattern is a familiar one: a new
feature is a new way of reaching old code, and the assumptions of the old
code ("a shape with no elements is unknown", "the arguments of a generic are
passed the ordinary way") were true only of the ways in which it had been
reached before.

Phase 113 took up what Phase 112 left:

- FORALL statements whose temporaries would need a shape not yet built, and
  a target whose subscripts read its own storage, `V(V(I)) = 0`, are now
  compiled ("Recording the stores", above). The exception is a WHERE of more
  than one assignment whose assignments change what its masks read.
- The remaining rules of PURE (a global reached through a pointer component,
  a pointer component of a constructor given a global, and an internal
  procedure of a PURE procedure) and the ELEMENTAL rule on dummies in
  specification expressions are checked.
- The initial values of a STRUCTURE are written in the text of a module.
- VMS 7.1 built and ran the new programs (the third round of
  `testdata/f90r`), and printed what govax prints.

What later standards added, including IMPURE, is not planned.

## 38. Errata: findings of a second review (Phase 113)

Every phase ends with a list of what it left:

- a NOTIMPL
- a choice that no manual settled
- a difference from VMS that an oracle test lists and explains

After two Fortran programs and forty phases, those lists were long, and
scattered across phase docs, DEVIATIONS.md, and the manual. Phase 113
gathered them into one to-do list. It sorted each item into one of these
places:

- done in this phase
- a phase of its own
- a question for a VMS run
- measured and left
- not planned

It then did the part that the author chose. Most of the work is described
where it belongs:

| Change | Where it is described |
|---|---|
| Recorded FORALL stores | section 37 |
| Compiled constant formats | section 14 |
| Floating short literals | section 11 |
| FORTRAN line numbers for the debugger | section 35 |
| `USE STARLET_SSDEF` | section 15, definition modules |

This section is about what the method of the phase showed, which applies to
any compiler built against a system that you can only observe.

### Two oracles, and how to tell them apart

The probe round of the phase ran VMS's own FORTRAN library (FORRTL.EXE) in
two ways:

- on a real VAX (VMS 7.1 on simh)
- on govax, as a black box over govax's RMS (the rule of section 14: its
  behavior is studied, and its code is neither copied nor disassembled)

The difference between the two runs is the useful part:

- **What FORRTL decides by itself**, such as the next value of the
  associated variable, or which call a user PC names, comes out the same in
  both runs. So the run over govax answers it the same day, and the VAX only
  confirms it.
- **What FORRTL asks RMS**, such as the current record after a REWIND, the
  status of a keyed `$GET`, or how a relative file grows, only the VAX can
  answer. When the two runs differ, the difference is in govax's RMS, not in
  FTNRTL.

Round 3 of `testdata/for81` was planned that way. Its rehearsal over govax
sorted its 64 cases into "FORRTL already answers" and "for the VAX". The run
on the VAX was then compared case by case with FTNRTL
(`TestFor81GOnFTNRTL`) and with FORRTL over govax (`TestFor81GProcedure`),
each test holding the other honest.

That is how an RMS bug that no FORTRAN test had shown was found. Over govax,
a REWRITE of a sequential fixed-length record was lost under both libraries,
but not on the VAX. `$UPDATE` wrote the record, and then `$CLOSE` flushed,
over it, the copy of the last block of the file that the record writer held
for appends. Neither library was wrong; the block cache under both was.

### The user PC: the call during which the error was found

A signaled I/O error names a *user PC*, the place in the program to which the
message points. The FTNRTL of section 14 gave, for nearly everything, the PC
to which `FTN$IO_END` returns, because that is where it signals. The rule of
VMS, read from rounds 3 and 3b, is different, and simple once seen: the PC is
the return address of the call *during which the library found the error*.
For example:

- An unformatted READ reads its record at the call for its first item, so an
  end of file there names that call.
- A formatted statement, after each item, walks its format on to the next
  data descriptor. So an end of file met at a `/` on the way belongs to the
  item *before*.
- The failure of an open is found at the begin call.

FTNRTL still signals at `FTN$IO_END`, after every item has been called (its
first error is kept in the context of the statement, and later calls do
nothing). So it cannot use the return address on the stack. Instead:

- Each item call records the address to which it will return
  (`CTX_ITEMPC`).
- A failure records, in a byte of the context (`CTX_PCMOVE`), the call to
  which it belongs: this one, the one before (`PC_PREVIOUS`,
  `ftn_format.mar`), or the next one (`PC_NEXT`, `ftn_unformatted.mar`).
- `FTN$IO_END` builds the signal from them.

One case remains different, and is listed: where FORRTL signals *during* the
call of an item, and FTNRTL signals only after the next one, the PC is
correct, but the call of the next item has already happened.

### State that a library keeps and the manual omits

The associated variable of a direct-access unit holds the number of the next
record. The manual says that DELETE by number leaves it at r+1, and round 3
found a case in which VMS left it at r+2. Round 3c found the reason: FORRTL
remembers whether the last direct statement of the unit was a READ of that
very record, and only then moves past it. FTNRTL now keeps the same fact, in
one byte of the unit's block (`UB_LASTREAD`, set by a direct READ and cleared
by any other positioning).

The current record on which REWRITE and `DELETE (u)` act turned out to have
three such states, not two:

- present
- never there
- *taken away* by a REWIND or BACKSPACE after a READ reached it, which FORRTL
  reports with RMS's `RMS$_CUR` beside its own `NO_CURREC`

The lesson for a library writer is that "what the manual says" and "what
programs observe" diverge exactly where a library keeps state between
statements. Each such state is a case to probe, in each order in which the
state can be reached.

### Terminal lines of 133 characters

A FORTRAN READ at a terminal asks RMS for the record size of the unit, which
is 133 by default. The VMS run showed what happens to a longer line:

- RMS fills the buffer and returns `RMS$_TNS`, FORRTL reports `ERRDURREA`,
  and the rest of the line belongs to the next READ.
- A line of exactly 133 characters ends when the buffer fills, with no
  Return, and the Return typed after it is the empty line of the next READ.

govax's terminal now hands out lines that way (`rms/terminal.go`), and
FTNRTL asks again for the size of the unit before each `$GET`. One program
was affected: fcalc read lines of 199 characters, and at a terminal it now
refuses a line longer than 132 characters, with a message of its own, as a
VMS-built fcalc would.

### Image initialization, from the manual alone

`LIB$INITIALIZE` is the one mechanism in this phase that is neither the
compiler nor the library, but both together with the linker. Chapter 7 of
the VMS 5.0 LIB$ manual describes all three parts:

- A program puts routine addresses in a program section named
  `LIB$INITIALIZE`, and refers to the routine of that name.
- LINK puts the address of that routine in the image's list of transfer
  addresses, between that of the debugger (or SYS$IMGSTA) and that of the
  main program.
- The routine calls each address in turn, and then calls the rest of the list
  as a coroutine, which runs the main program and returns its status.

govax's routine is its own MACRO (`bootdata/files/libinit.mar`), offered to
LINK after STARLET.OLB. LINK sorts the sections `LIB$INITIALIZD`,
`LIB$INITIALIZE`, and `LIB$INITIALIZE$` by name, so that the first and last
bracket the list.

The probe round settled what the chapter leaves open: the routines of a
shareable image run first, with one argument, and those of the main image,
and the main program itself, receive six. It also explained an old fault.
Running VMS's own LIBRTL.EXE on govax had always crashed at a strange offset:

- govax called the first transfer address of a shareable image at
  activation.
- The first transfer address of LIBRTL is a leftover `.END` address, that of
  LIB$EMODD, which nothing should call.
- VMS calls the initialization of a shareable image through a header flag and
  a separate address (`IHD$V_INISHR`, `IHA$L_INISHR`), never through its
  transfer addresses.

govax now does the same, and VMS's LIBRTL runs.

### Findings outside FORTRAN

A probe round tests more than its subject. The sections of ERR113, on a full
volume and on a volume of 3,000 files, found these differences in govax:

- govax's file system grew its index file 16 blocks at a time, where VMS
  grows it by 15% of the files that it may still hold.
- govax's file system grew a file past the room in its header into an
  *extension header*, where VMS stops with `HEADERFULL` (and VMS 7.1's file
  system failed on govax's).
- DCL's utilities reported a full disk as a bad file name.

Round 2 found that VMS extends sequential files two blocks at a time, all or
nothing, as the auto-extend rule of the File Applications guide specifies for
the one-block writes of DCL. That is why VMS left one block free where govax
had filled the disk.

Each of these now behaves as on VMS. None of them was a FORTRAN bug, but each
would eventually have appeared as a FORTRAN program that failed on a VAX
after running on govax.

### Remaining work

The "Where things stand" of the phase doc is the list. In short:

- `CONVERT=` other than NATIVE was assigned to Phase 114 (*resolved in Phase
  114*, section 39).
- The remaining NOTIMPLs of the compiler were assigned to Phase 115.
- Real FORTRAN debugger records are not planned.
- The lists of differences in the oracle tests hold only what is explained (a
  stack address, an undefined value, a timing).

## 39. Foreign number formats: CONVERT= (Phase 114)

An unformatted file is the memory of the program, written out: the four
bytes of an INTEGER with the low byte first, and the F_floating bits of a
REAL with its two words swapped. Another machine reads neither.

The `CONVERT=` specifier of OPEN names the form of the file, and the library
converts each item on its way in and out. It comes from the HP Fortran
manual; the VAX FORTRAN V5.0 manual does not have it, but VMS 7.1's FORTRAN
library does. There are nine names:

| Name | File form |
|---|---|
| `NATIVE` | the VAX forms, unconverted |
| `LITTLE_ENDIAN` | IEEE, low byte first |
| `BIG_ENDIAN` | IEEE, high byte first |
| `CRAY` | CRAY |
| `IBM` | IBM |
| `VAXD`, `VAXG`, `FDX`, `FGX` | VAX formats, which differ in what a REAL\*8 or REAL\*16 is in the file |

### Finding out what the library does

The manual gives a table of formats and little else. It does not say:

- what an infinity read into an F variable becomes
- whether a failure is a warning
- how a logical name for the unit and its OPEN combine

The answers came from running VMS's FORRTL.EXE over govax, as the rule of
section 14 allows, with a deliberately unfinished govax underneath. The first
thing that FORRTL asked for, and that govax could not give, was LIBRTL's
`CVT$CONVERT_FLOAT`. This is a documented routine (the VSI LIB$ manual has
it) that converts one floating value between any two of ten formats. So
FORRTL does no floating conversion itself:

- It calls the routine once per value (a COMPLEX takes one call per part),
  with the format of the program, the format of the file, and an options
  longword.
- It reverses the bytes of integers in its own code.

A stand-in routine that only logged its arguments revealed the whole table
(A.2 of the phase doc): which pairs each conversion uses, and which formats it
leaves alone. For example, a REAL\*4 under `CRAY`, which the manual leaves
blank, is written as the VAX holds it, without a message.

That turned one question into two, each with its own oracle:

- Part C of `testdata/for114` calls `CVT$CONVERT_FLOAT` 1,321 times on a real
  VAX, on the limits, ties, denormals, infinities, and NaNs of each format,
  and with each option. govax's routine is held to part C row by row
  (`TestCVTConvertFloatAsVMS`).
- Part F is 80 FORRTL cases. VMS's FORRTL, running over govax's routine, is
  held to part F (`TestFor114Oracle`).

When both agree, what remains is the responsibility of FTNRTL.

### The routine CVT$CONVERT_FLOAT

`internal/librtl/cvt.go` is `CVT$CONVERT_FLOAT`, built on the exact values
of `vaxfloat`:

- Each foreign format (`vaxfloat/foreign.go`) is unpacked to a `Value` and
  packed from one, with its bytes in order of significance, so that the byte
  order is a separate, last step.
- The exponent of IBM is a power of 16, so a normalized IBM number may start
  with three zero bits. The fraction of CRAY has an explicit leading bit.
- `vaxfloat/grid.go` sees every format as one shape, a grid of
  0.ddd×radix^E, with the denormals of IEEE as the grid continuing below its
  least exponent. So one rounding routine serves all ten formats in any of
  the modes of the routine.

The defaults of VMS are not one rule. They round to nearest, with ties to
even for an IEEE, IBM, or CRAY result, and with ties away from zero for a VAX
result, as the VAX's own instructions round. A.8 of the phase doc records
what part C settled beyond the manual, for example:

- An IEEE infinity returns `CVT$_POSINF`, and writes the "invalid" form of
  the output: a VAX reserved operand for a VAX output, and a particular
  signaling NaN for an IEEE one.
- A value that is too small becomes a quiet zero, unless `ERR_UNDERFLOW` is
  set.

### FTNRTL

The block of the unit keeps its conversion, `UB_CONVERT`, which is the code
that OPEN uses for the name. It is set when the unit is opened: by OPEN, by
the implicit open of a statement, or by the first direct statement of a
DEFINE FILE unit. `FTN$$OPEN_CONVERT` (`ftn_open.mar`) first translates
`FOR$CONVERTnnn` (where nnn is the unit number), which takes precedence over
the keyword of OPEN, so a program can be given a conversion without being
recompiled. A value that is not one of the nine fails the OPEN with
`KEYVALERR`, even if the value of the OPEN is valid. INQUIRE returns the name
of the code.

Every unformatted item (sequential, direct, keyed, or REWRITE) already went
through one routine, `FTN$$UNF_ITEM` (`ftn_unformatted.mar`), with the
descriptor of the item. On a unit with a conversion, the item goes to
`CONVERT_ITEM` instead, which consists of two tables:

- `KINDS` sorts the type of the descriptor into one of these:
  - bytes, text, and any other type, left as they are
  - a word or longword integer or logical, to be reversed under the three
    big-endian conversions
  - a floating format (16 more for a complex)
- `FLOATS` is the table of A.2, with a row per program format and a column
  per conversion. Each entry is the `CVT$` type of the file, or -1 for "as it
  is".

The two directions differ:

- A WRITE converts a copy of each part before it goes into the record.
- A READ moves each part into the variable and converts it there, as FORRTL
  does (the input and output of its call are the same address). That is why a
  failing READ leaves the earlier items converted, the failing part as the
  routine wrote it, and the later items untouched.

An array, described by a class A or NCA descriptor, is converted one element
at a time.

A failure is `FLOCONFAI` with severity F, although `$FORDEF` gives its value
as an error. VMS's library signals ^X1882FC, and the statement ends; a WRITE
writes no record. The status of the routine is passed as the second condition
of the signal, so the message reads `%FOR-F-FLOCONFAI` followed by
`-CVT-E-POSINF`. A RECORD or an object of a derived type is converted as its
bytes, as FORRTL writes a RECORD, because neither library can know the types
of its fields from a descriptor.

### The key of a keyed READ

The one surprise in direct and keyed I/O was the key. Records written under
`BIG_ENDIAN` hold their integer keys reversed, so RMS sorts them by the
reversed bytes. However, the value of a keyed READ goes to RMS as the program
holds it, unconverted. A record written with key 256 is found by
`KEY=65536`, whose bytes are those of 256 in reverse order, and `KEY=256`
finds nothing. The survey had read the log of the rehearsal the other way;
only the run on the VAX showed the behavior, and FTNRTL does as VMS does
(`testdata/fortran/convert.for` ends with the case).

### Findings from the test programs

The test programs are as follows:

- `testdata/fortran/convert.for` writes the bytes of every conversion and
  reads them back.
- `testdata/fortran90/convert.f90` does the same with kinds and a direct file
  whose RECL= is that of INQUIRE (IOLENGTH=). It prints what gfortran prints,
  because the `BIG_ENDIAN` and `LITTLE_ENDIAN` of gfortran write the same IEEE
  bytes for the same numbers.

Writing the second program found a bug of Phase 105, not of this phase. A
structure constructor as an unformatted output item, such as
`WRITE (2) PAIR(3, 4.5D0)`, was described as a 12-byte item over a constant
that held only its first component, because the item code treated every
constant as a number. The constant of a record is now described by its bytes,
and the value of a constructor by the temporary in which it is built, as an
assignment of either always was (`item` in `ir`).

### On a real VAX

The phase ended as the FORTRAN rounds always have. VMS 7.1's MACRO and LINK
built FTNRTL from these sources, and both programs from the MACRO of the
compiler, in every build (round 7 of `testdata/ftn86`, round 4 of
`testdata/f90r`). They printed what govax prints, byte for byte.

The same round solved a puzzle that had nothing to do with conversion.
`testdata/fortran/recurast.for` had printed `WAITED F` on the VAX in some
builds and `T` in others, round after round, and lengthening its timer had
not helped. The cause was in the program:

- One routine named a COMMON variable, `SPINS`, without declaring it, so
  IMPLICIT made it REAL there, while the main program declared it INTEGER.
- The routine counted in F_floating, and the main program tested those bits
  as a longword. The sign of that longword is the top bit of the low word of
  the fraction, so the result was true or false depending on where the count
  stopped, which on a VAX depends on the clock.
- govax's clock counts instructions, so the count always stopped at the same
  value.

Nothing checks that two units agree about the types of a COMMON block. That
is FORTRAN's rule, and a reason to give every unit the same declarations, as
the program now does.

## 40. Writing the object directly (Phase 138)

Until Phase 138, the FORTRAN command wrote a MACRO file and stopped, and the
`MACRO` command made the object: one command more than VMS needs. `/OBJECT`
ran the MACRO command on the file just written.

The PL/I compiler, built later, showed a better way (`PLI-INTERNALS.md`). Its
command passes the lines of the compiler to govax's assembler in memory (the
same `asm.Assembler` and object writer that the MACRO command uses), and
writes the result. FORTRAN now does the same, through the code that both
commands share (`internal/dclcmd/compiledobject.go`):

- `assembleCompiled` assembles.
- `writeCompiledObject` writes.

The object is identical, byte for byte, to the object that MACRO makes, except
for two headers:

- The language processor header names the compiler (`GOVAX FORTRAN V1.0-n`).
- The source header holds the command.

The order of the work keeps the old promise that a failed compilation writes
nothing:

1. The compiler reports no errors.
2. The name of the object is settled, and the MACRO is assembled.
3. The module files, the MACRO file, and the object are written, in that
   order.

The MACRO file comes before the object because, under `.ENABLE DEBUG`, the
debugger records of the object name it as their source (`sourceFile`): its
lines are what their line numbers count. The MACRO of the compiler always
assembles without a message, and every test holds it to that. So a message
here is a mistake of the compiler itself, `%FORT-F-COMPILERBUG`, and nothing
is written.

The MACRO file is now written only when it is wanted:

- with `/MACRO`
- with `/DEBUG` that includes SYMBOLS, because the debugger reads the file
  (`machine.numberFortranLines` renumbers the lines of a module through its
  comments, and the names of the debugger come from its table)

A traceback needs no file: the `; TBT$ FORTRAN` marker puts the FORTRAN lines
in the traceback records of the object itself (section 35). `/NOOBJECT`
writes no object, and without `/MACRO`, the command only compiles, which the
tests that check only messages use.

## 41. Fewer memory references (Phase 206)

Phase 84 built the optimizer (section 16) and measured it in instructions.
Phase 205 then taught the PL/I compiler to count something else: a memory
reference, one read or write of data. A register operand costs none,
`@4(AP)` costs two, and a `MOVC3` of 96 bytes costs 192. Phase 206 applied
the same measure to FORTRAN (`planning/PHASE-206 - FORTRAN performance.md`).
The rule of section 16 still holds: a correct program must print the same
output.

### Measuring first, again

The kernels of Phase 84 are loops over arrays, and they had little left to
give. FCALC (section 36) is the realistic program: 11,000 lines in sixteen
modules, with values of derived types that small functions return. Its
profile decided the order of the work:

- 57% of its 330 million references were `MOVC3`, copying records of 96
  and 32 bytes one byte at a time.
- 20% were `CALLS` and `RET`. A call costs twelve references, and two more
  for each register that the entry mask saves.

Ten more kernels were written for the shapes that FCALC has and the old
kernels lack (`testdata/opt206/kernels`): derived types, small procedures,
chains of calls, character work, and recursion. Their expected output came
from an independent model in Python, not from a run.

Each step was measured against the same baseline:

| Step | FCALC instructions | FCALC references |
|---|---:|---:|
| Baseline | 73,353,651 | 329,686,472 |
| Block moves | 74,106,547 | 132,668,520 |
| Variables without a home | 73,318,798 | 130,943,625 |
| Call values and temporaries | 72,764,890 | 129,890,564 |
| The table of VERIFY in FTNRTL | 73,240,900 | 126,272,888 |
| Calls expanded in line | 68,611,093 | 108,013,845 |
| Records built in place through an expansion | 64,587,280 | 99,500,515 |

The fifteen kernels together went from 17,516,690 references to
11,172,093, and the corpora, which spend their time in FTNRTL, changed by
less than 1%.

### Random programs

The corpus cannot cover the interactions of this many passes, so the first
subtask after the survey was a generator
(`internal/console/fortranrandom_test.go`, `TestFortranOptimizerRandom`).
It writes a module and a main program with module procedures, internal
procedures, a recursive function, derived types, arrays, CHARACTER values,
pointers, and EQUIVALENCE. Each program is compiled with and without
`/OPTIMIZE`, and the two must print the same output. A program is its
number, so a failure can be written again (`GOVAX_FTN_SEED`).

The generator earned its place more than once. It found a compiler bug
that was older than the phase (a variable named `L40` and a statement
labeled 40 both became the symbol `UNIT.L40`), and it found an ordering
mistake within minutes of its being made (below).

It also showed its own limit. Every generated program printed every
record, which takes the address of every record, and the optimizer leaves
such a variable alone. A mistake in liveness that needed a record whose
address is never taken went unnoticed until a kernel printed a wrong
total. The generator now has such a record, and every program stores to it
in the pattern that failed. A random test covers only what its programs
can express.

### Block moves

Three changes removed most of the copying:

- **Results** (`opt/results.go`). A function whose value is longer than a
  quadword receives a hidden first argument, the address of a place for
  the value. Lowering always passed a temporary and copied it afterwards.
  The pass passes the address of the variable itself, when the function
  cannot see the variable by any other route: the variable is a local or a
  dummy argument, it is not VOLATILE or a TARGET, no internal procedure
  reaches it, and no argument of the call overlaps it.
- **Moves** (`opt/moves.go`). A record assigned to another of its type is
  the same record or shares no storage with it, unless EQUIVALENCE or a
  union says otherwise. Lowering marks such a move (`ir.CharMove.Whole`),
  and the pass asks for it to be done a quadword at a time, up to 128
  bytes (`ir.MaxPieces`). Past that, the instructions cost more than the
  references that they save.
- **Entry masks.** A routine with no `MOVC` left no longer saves R2 to R5.

### Variables without a home

Phase 84 kept every variable up to date in memory, because VAX FORTRAN
keeps variables in static storage and a program can read a value that an
earlier call left. That promise costs a store for every assignment.
Phase 206 keeps it only where a program can observe it (Decision 2 of the
phase): a variable that is live when its routine is entered, because some
path reads it before assigning it, keeps its home. So does a variable with
SAVE, STATIC, or an initial value. Any other static scalar can die at
RETURN, as a temporary of the compiler does (`findDying` in
`opt/deadcode.go`).

A variable that can die is a candidate for a register for the whole
routine. That turned out worse than the loop registers of Phase 84 for
two kernels, because one register then held a variable through code that
never used it. The fix is the `webs` pass (`opt/webs.go`). It finds the
separate lives of a variable, by reaching definitions and a union of the
definitions that reach a common use, and gives each life a cell of its
own. The allocator then colors each one separately.

A register is no longer free. Each of R6 to R11 that a routine uses costs
two references at every call, so `earnSaves` (`opt/registers.go`) adds up
the gain of the candidates in each register and gives back a register
that saves no more than it costs.

### Calls expanded in line

`opt/inline.go` copies a small procedure into its caller. It is the only
step that looks at more than one routine, so it runs before the list of
passes, on all the routines of a file (`opt.Optimize`). The file opens
with a long comment for a reader who is new to the idea. In outline:

- The block that holds the call is split. A copy of each block of the
  callee goes between the halves, and each RETURN becomes a jump to the
  second half.
- A cell of the callee becomes a new cell of the caller (`$Xn.NAME`), and a
  variable in COMMON or in a module becomes the cell of the caller for the
  same bytes.
- A dummy argument becomes the argument itself when the argument is at a
  fixed address. Otherwise its address is computed once, into a temporary,
  as the call would have computed it.

Three points deserve a note, because each was a mistake first or nearly
one:

- **The values that a callee keeps.** A copy of a variable is a different
  cell in each caller. So a callee is expanded only if every variable is
  assigned, whole, before any other use on every path
  (`usedUnassigned`, a must-analysis over the blocks). A counter that
  relies on its value from the last call stays a call.
- **Common blocks.** Each unit has its own record of a common block, and
  the optimizer distinguishes blocks by the record. A copied cell takes
  the record that the caller already uses for that block. Without that
  rule, the caller would see one block as two and carry a stale value
  across a store.
- **The order of the passes.** Results recognizes a function by its call,
  so it must run before the calls are expanded as well as after
  (`opt.BeforeInline`). Running the `temporaries` pass early too looked
  natural and was wrong: that pass renames cells that the record of a DO
  loop still names, so it must follow `do limits`. The random programs
  failed at once.

The size limit came from measurement. The references of FCALC fall as the
limit rises to 48 statements and blocks, and no further, while its image
grows all the way. The compiler has the code of one file only, so the
calls of FCALC from one module to another stay calls. They are most of
what remains.

### Tracebacks through expanded code

A traceback has a row for each call, and expanded code has no call.
Phase 205 solved this for PL/I, and FORTRAN uses the same mechanism:

- Each copied block names its expansion (`ir.Block.Inline`).
- The code generator brackets each stretch with `; TBT$ INLINE` comments
  (`internal/dbgtable`), and writes a repeat mark, `;   12=`, where a
  statement of the callee begins. The source lines of the callee are
  elsewhere in the file, so they cannot be written again.
- The govax MACRO assembler turns the comments into records of the
  traceback table (`internal/asm/compilerline.go`), and `dbgsym` turns the
  records into the missing rows.

`/DEBUG` posed a choice. The compiler has held from the start of its
debugger support that `/DEBUG` changes no instruction (section 18).
Expanding calls under `/DEBUG` kept that rule,
and a test of the debugger then ran past its breakpoint, because the only
call of the routine was gone. The phase followed the PL/I precedent
instead: with `/DEBUG`, no call is expanded, and `TestDebugChangesNoCode`
compares against a compilation that expands none.

### A mistake that the phase made and found

Since variables without a home can be whole records, liveness
(`opt/deadcode.go`) must know when a store overwrites a variable. It asked
whether the place of the store covers the place of the variable. But the
place of `Q%MARK(I) = 0` is "somewhere in Q", which is all the bytes of Q
(`opt/places.go`), although the store changes one element. A store to
another field of Q before that statement appeared to have no reader, and
dead code removed it.

An effect now lists separately the writes that are certain to store every
byte of their place (`Effects.Overwrites` in `opt/effects.go`), and only
those end a life. The general lesson is that a place answers "what might
this touch?", which is the right question for a conflict and the wrong
one for an overwrite.

### Ranges of integers

MOD has no instruction on a VAX, so lowering writes its definition: a
division, a multiplication, and a subtraction. For a value that is not
negative, MOD by a power of two is one `BICL3`. The difficulty is in
knowing that the value is not negative.

`opt/ranges.go` finds, for each longword variable at each block, an
interval that holds its value. The analysis is the textbook one, and the
file explains it for a reader who has not met it:

- An assignment gives its variable the interval of the value assigned,
  computed from the intervals of the operands.
- A test narrows the interval of what it tested on each exit.
- Where two paths meet, a variable has the smallest interval that holds
  both.
- A loop is solved by iteration. A bound that keeps moving is widened to
  the end of the range of a longword, and two more passes without
  widening then narrow it again by the tests of the loop.

Three points took care:

- **Overflow.** VAX FORTRAN does not trap integer overflow, and programs
  depend on the wrap. So an interval that can pass either end of a
  longword is no interval at all. The one exception is the statement that
  increments a DO variable, which lowering marks (`ir.Assign.Steps`):
  without that exception, a loop to a limit N would reveal nothing about
  I, because I + 1 can wrap when N is the largest longword.
- **Where to widen.** The first version widened at any block whose
  intervals kept growing. A block inside a loop holds what the test of
  the loop left of the widened interval, and widening it again discarded
  the work of the test. Widening now happens only at the blocks that a
  path returns to.
- **The second run.** The passes must find nothing to do when they run a
  second time (`TestPassesOnCorpus`). The pass reads the constants that
  `forward` found, and it leaves `forward` and `dead code` new work when
  it settles a test. Neither position in the list satisfies the rule, so
  the pass runs those passes again itself after a round that changed
  something, and then runs again.

The pass saves instructions and no memory references, so FCALC hardly
changed. The `intmix` kernel, which is integer arithmetic throughout,
executes 27% fewer instructions.

### Array elements held through loops

Phase 84's allocator keeps a variable in a register for the length of a
loop. It takes whole scalar variables only. The inner loop of a matrix
product with K innermost, `C(I,J) = C(I,J) + A(I,K)*B(K,J)`, adds into
one element on every iteration, and that element stayed in memory.

`opt/elements.go` (`LoopElements`) treats such an element as a scalar for
the length of the loop. It loads the element into a temporary, `$E1`, in
the block before the loop. It replaces every use in the loop with the
temporary. It stores the temporary back in a new block on each edge out
of the loop. The allocator then gives the temporary a register, as it
does for any temporary that a loop uses. The same is done for an element
with a constant subscript and for a field of a record, which the
allocator does not take either.

The pass holds an element only if all of these are true:

- **The address is fixed.** Nothing that the loop writes, and nothing
  that a call in the loop can change, is read to compute the address.
- **Nothing else in the loop can be the element.** This is the question
  that `Conflict` answers for every pass (section 16). To `Conflict`, a
  subscripted place is "somewhere in the array", so `A(J)` and `A(K)`
  conflict, and a loop that uses both holds neither. One refinement is
  the pass's own: lowering writes `A(J)` and `A(J+1)` with one index and
  two offsets, and two such places are never the same storage. The two
  halves of a COMPLEX element are the same case.
- **No call can reach it.** A local array whose address was never given
  to a routine is held through a call. An array in COMMON or a dummy
  argument is not.
- **The first iteration is certain to use it.** The load happens before
  the loop, so it must be a load that the program was going to make.
  A floating element is loaded with a floating move, which faults on
  storage that holds no floating number, so the certain use must be a
  read. Storage that may be read-only (a dummy argument, the target of a
  pointer) must be certain to be stored into, because the store on the
  way out is unconditional.

Two decisions took thought:

- **A pass, not a kind of candidate in the allocator.** A candidate in
  the allocator costs nothing if it loses. A temporary that this pass
  makes stays in memory if it gets no register, and the loop then pays a
  read and a write each time it starts. But inside the allocator, an
  element candidate would compete for the same places with the array
  bases and stepped indexes, and the rewrites would have to be ordered
  with theirs. A temporary used on every iteration is the first choice
  of the allocator, and no program of the corpora got slower.
- **The position in the list.** The pass runs after `dead code` and runs
  `forward` and `dead code` again itself, as the ranges pass does. An
  element in a temporary is a value that those passes can follow, and a
  second run of the list must find nothing to do. One useful result:
  `dead code` removes the load of an element that the loop stores before
  it reads.

The pass counts the uses of an element with the same walker that
rewrites them. `TestElementsAgreeWithEffects` checks, for every element
that a loop of the corpus can hold, that this count equals the number of
times that `effects.go` says the statements of the loop touch the
storage. If the two ever differ, some statement reaches the element in a
way that the pass would not rewrite.

Whetstone is the kernel that gains: `E1(1)` to `E1(4)` are in R6 to R9
through its loops, and the kernel makes 72% fewer memory references than
it did before the pass. FCALC does not change at all. The elements that
its loops update are records of 32 and 96 bytes, and calls change them.

### What the phase left

The phase doc lists what was planned and not done, with the reason for
each. Treating a local that is passed to a procedure of the same file as
touched only during the call was not started. Sharing a value that two
blocks compute (common values across blocks) was built and measured, and
was not adopted. A shared value needs a register for its temporary. The
allocator has six registers for a loop, and the loop's own variables and
array addresses usually take them. A temporary that gets no register is
read from memory at every use, which costs more than computing the value
again from operands that are in registers. Where the pass was made safe,
it saved 0.03% of the instructions of FCALC and changed no kernel. The
phase doc has the four forms that were measured, and
`testdata/opt206/measure/commonvalues.go.txt` is the pass. For FCALC, the next large gain is expansion across files, which
needs a module file that carries the code of small procedures.

