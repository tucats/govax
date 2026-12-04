# govax PL/I User's Manual

This is the user's manual for PL/I on govax: the PLI command, the
language it compiles (DIGITAL's VAX-11 PL/I), PLIGRTL, the run-time
library, and how to build, run, and debug what it compiles. It is a
companion to the [govax User's Manual](MANUAL.md), which describes the
rest of the system (DCL, files and volumes, MACRO-32, LINK, LIBRARY, RUN,
and the debugger), and to [Inside govax's PL/I](PLI-INTERNALS.md), which
describes how the compiler and PLIGRTL work.

> **Status (2026-12-02).** The compiler compiles the VAX-11 PL/I of
> DIGITAL's 1983 manual, *Programming in VAX-11 PL/I*, but for the few
> forms [chapter 17](#17-differences-from-vax-11-pli) lists as not yet
> compiled, and the extensions from IBM's PL/I that
> [chapter 19](#19-what-govax-pli-has-that-vax-11-pli-doesnt) describes;
> PLIGRTL, its run-time library, does all of a program's run-time work.
> Every example in this manual was run on govax, and its output is what
> govax printed.

## Contents

1. [What PL/I on govax is](#1-what-pli-on-govax-is)
2. [A first program](#2-a-first-program)
3. [The PLI command](#3-the-pli-command)
4. [Source text and the preprocessor](#4-source-text-and-the-preprocessor)
5. [Declarations, scope, and storage](#5-declarations-scope-and-storage)
6. [Data types and expressions](#6-data-types-and-expressions)
7. [Control flow and procedures](#7-control-flow-and-procedures)
8. [Based data, areas, and pointers](#8-based-data-areas-and-pointers)
9. [Conditions and ON-units](#9-conditions-and-on-units)
10. [Stream input and output](#10-stream-input-and-output)
11. [Record input and output, and files](#11-record-input-and-output-and-files)
12. [Calling VMS from PL/I](#12-calling-vms-from-pli)
13. [The MACRO file](#13-the-macro-file)
14. [PLIGRTL, the run-time library](#14-pligrtl-the-run-time-library)
15. [What /OPTIMIZE does](#15-what-optimize-does)
16. [Listings and debugging](#16-listings-and-debugging)
17. [Differences from VAX-11 PL/I](#17-differences-from-vax-11-pli)
18. [PCALC, a whole program](#18-pcalc-a-whole-program)
19. [What govax PL/I has that VAX-11 PL/I doesn't](#19-what-govax-pli-has-that-vax-11-pli-doesnt)

## 1. What PL/I on govax is

govax's PL/I compiler reads programs written in VAX-11 PL/I, DIGITAL's
PL/I for VMS: the ANSI PL/I General-Purpose Subset ("Subset G") with
DIGITAL's extensions, as *Programming in VAX-11 PL/I* (1983) and the
*VAX-11 PL/I User's Guide* (1980) describe it. It compiles to MACRO-32,
which it assembles with govax's MACRO as it goes, so `PLI` writes an
object module, as VAX-11 PL/I's does, and LINK links it against
**PLIGRTL.EXE**, the PL/I run-time library, written in MACRO-32 and
built into govax. `PLI/MACRO` also writes the MACRO-32 source, with your
PL/I source in it as comments, to read or to assemble yourself:

```text
$ PLI METRIC               ! METRIC.PLI -> METRIC.OBJ
$ LINK METRIC              ! METRIC.OBJ + PLIGRTL.EXE -> METRIC.EXE
$ RUN METRIC
```

PLIGRTL is govax's own library, named, as its entry points are
(`PLIG$...`), with a G for govax. It does what VMS's PLIRTL.EXE does for
DIGITAL's compiler, but it is not PLIRTL.EXE, and neither its name nor its
entry points are PLIRTL's (`PLI$...`), so a govax system can hold both.
(Until December 2026 it was named GOVAX$PLIRTL; a program linked against
that name must be linked again.) Its MACRO sources are on the system volume,
so you can read them, change them, and build your own.

There was no VAX-11 PL/I compiler to compare with while this one was
written. It is faithful to the language as the manuals describe it, to
the run-time behavior they document, and to the VAX calling standard,
so PL/I programs call VMS services and routines in other languages, and
are called by them. It doesn't try to produce the code DIGITAL's
compiler produced. Where the manuals leave a rule open, the compiler
makes a choice, and [section 17](#17-differences-from-vax-11-pli) lists
them.

## 2. A first program

Here is a first program, SQUARES.PLI, which prints the numbers 1 to 5
and their squares:

```pli
SQUARES: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31);
    DO I = 1 TO 5;
        PUT SKIP LIST(I, I*I);
    END;
END SQUARES;
```

Every PL/I program is one or more procedures; `OPTIONS(MAIN)` makes
SQUARES the one RUN starts. `DECLARE` gives the variable `I` its type, a
binary integer of up to 31 bits. The DO loop runs its body for `I` from 1
to 5, and `PUT SKIP LIST` starts a new line and writes the items in the
list on it. The procedure's `END` returns, which ends the program.

Three commands make it an image and run it. The PLI command compiles it
into an object module, LINK links the object with PLIGRTL, the PL/I
run-time library, and RUN runs the image:

```text
$ PLI SQUARES
$ LINK SQUARES
$ RUN SQUARES
             1               1
             2               4
             3               9
             4              16
             5              25
$ DIRECTORY

Directory DUA1:[WORK]

SQUARES.EXE;1       SQUARES.MAR;1       SQUARES.OBJ;1       SQUARES.PLI;1

Total of 4 files.
```

The first three say nothing when all is well. PUT LIST writes each item
as PL/I converts it to a character string: a FIXED BINARY(31) value is
14 characters, right-justified, whatever its value, and each item after
the first starts at the next tab stop (every 8 columns) at least one
blank past the item before. [Chapter 14](#14-pligrtl-the-run-time-library)
has the whole layout.

`PLI/MACRO SQUARES` writes SQUARES.MAR too, the MACRO-32 the object was
assembled from. It is meant to be read: it holds the program's source as
comments, each line before the instructions made from it.
[Chapter 13](#13-the-macro-file) shows it whole.

A program that uses more of PL/I than the compiler handles yet is
refused with a message naming what it found, and no file is written. The compiler also warns about a variable used without a
declaration, which PL/I makes FIXED BINARY(31):

```text
$ TYPE CUBES.PLI
CUBES: PROCEDURE OPTIONS(MAIN);
    DECLARE X FLOAT, NAME CHARACTER(10);
    GET LIST(SUBSTR(NAME, 1, 3));
    DO I = 1 TO 3;
        X = I**3;
        PUT SKIP EDIT(NAME, I, X) (A(4), F(3), E(14,6));
    END;
END CUBES;
$ PLI CUBES
%PLIG-E-NOTIMPL, a pseudovariable as a GET's target is not implemented yet
  at line 3 of DUA1:[WORK]CUBES.PLI;1
      GET LIST(SUBSTR(NAME, 1, 3));
               ^
%PLIG-W-IMPLICIT, I is used but never declared, and is FIXED BINARY(31) AUTOMATIC
  at line 4 of DUA1:[WORK]CUBES.PLI;1
      DO I = 1 TO 3;
         ^
%PLIG-I-SUMMARY, Completed with 1 error(s), 1 warning(s), 0 informational message(s)
%DCL-E-PLIERRORS, 1 error(s) compiling DUA1:[WORK]CUBES.PLI;1; no object or MACRO file written
```

That is the whole cycle: PLI, LINK, and RUN, and the messages when
something is wrong. The chapters that follow describe the language as the
compiler takes it, from declarations
([chapter 5](#5-declarations-scope-and-storage)) to record files
([chapter 11](#11-record-input-and-output-and-files)) and VMS's own
services ([chapter 12](#12-calling-vms-from-pli)); the programs in govax's
`testdata/pli` directory, each with the output it must print, use all of
it.

## 3. The PLI command

```text
PLI source[{,|+}...] [/[NO]OBJECT[=file]] [/[NO]MACRO[=file]]
    [/[NO]LIST[=file]] [/SHOW[=(option,...)]] [/[NO]CROSS_REFERENCE]
    [/[NO]CHECK[=(option,...)]] [/[NO]WARNINGS] [/[NO]ERROR_LIMIT[=n]]
    [/[NO]MACHINE_CODE[=option]] [/[NO]DEBUG[=(option,...)]]
    [/VARIANT[=string]] [/[NO]G_FLOAT] [/[NO]OPTIMIZE]
```

`PLI` compiles each source program into an object module, which LINK
links. The compiler writes MACRO-32, and the command assembles it with
govax's MACRO in memory; `/MACRO` writes that MACRO-32 to a file too. A
source named without a type is `.PLI`. The source and the output files
can each be a file on a mounted volume or a host file, found as MACRO
finds its files (quote a host path to keep its case); the object is by
default the source's name with the type `OBJ`, and the MACRO file with
the type `MAR`, in the default directory.

- **A list.** Sources separated by commas are separate compilations, each
  to its own object. If one fails, its message is shown and the
  others are still compiled; `$STATUS` is the last failure's.
- **Joined files.** Sources joined by `+` are one compilation: the
  compiler reads them as one text, each after the one before, and writes
  one object, named for the first. A name's missing parts (device,
  directory, type) come from the name before it.
- **Text libraries.** An element followed by `/LIBRARY` is a text library
  (`.TLB` by default) for that compilation's `%INCLUDE module;`
  statements. It must be a text library; `PLI PROG+DEFS/LIBRARY` compiles
  `PROG.PLI` with `DEFS.TLB`, searched before `PLI$LIBRARY`'s libraries
  and `SYS$LIBRARY:PLISYSDEF.TLB` ([chapter
  4](#4-source-text-and-the-preprocessor)).
- **`/OBJECT=file`** names the object (a VMS name without a type gets
  `OBJ`), and **`/NOOBJECT`** writes none.
- **`/MACRO`** writes the MACRO-32 source file too, which MACRO
  assembles to the same object (its headers aside); **`/MACRO=file`**
  names it (a VMS name without a type gets `MAR`). **`/NOMACRO`**, the
  default, writes none. With `/NOOBJECT` and without `/MACRO`, `PLI`
  compiles and reports, writing nothing. A host source whose type is
  already `MAR` is refused with `/MACRO` unless it names another file,
  since the MACRO file would replace it.
- **`/LIST`** writes a listing, the source's name with the type `LIS`
  by default, or **`/LIST=file`**'s; it is written after errors too.
  Without `/LIST` or `/NOLIST`, a batch job writes one and an interactive
  process doesn't, as VAX-11 PL/I's command does ([chapter
  16](#16-listings-and-debugging)).
- **`/SHOW=(option,...)`** says what the listing holds: `SOURCE` and
  `TERMINAL` by default, and `INCLUDE`, `MAP`, `STATISTICS`, `TRACE`,
  `EXPANSION`, and `DICTIONARY`, each with a `NO` form, and `ALL` and
  `NONE`; naming one leaves the others alone. `/SHOW=NOTERMINAL` keeps the
  compiler's messages off the terminal, leaving them to the listing.
- **`/CROSS_REFERENCE`** adds each block's cross reference to the
  listing's storage map; it implies `/LIST` and `/SHOW=MAP`.
- **`/CHECK`** (or `/CHECK=BOUNDS`, `/CHECK=ALL`) has the program check
  each subscript it computes against its dimension's bounds, and each
  SUBSTR's start and length against its string, raising ERROR when one
  is outside ([16.3](#163-check)). `/NOCHECK`, the default, checks
  nothing, `/CHECK=NONE` too.
- **`/NOWARNINGS`** keeps warnings off the terminal; informational
  messages and the summary are still shown, the warnings still count in
  it and in `$STATUS`, and the listing still has them. `/WARNINGS` is the
  default.
- **`/ERROR_LIMIT=n`** stops the compilation once n errors and warnings
  have been reported, with `%PLIG-F-ERRLIMIT`; a fatal error stops it at
  once anyway. The default is 100, `/NOERROR_LIMIT` is 1000, and n may be
  1 to 32767.
- **`/MACHINE_CODE`** puts the generated code in the listing
  ([16.4](#164-machine_code)), and implies `/LIST`; `=INTERSPERSED` (the
  default), `=BEFORE`, or `=AFTER` says where.
- **`/DEBUG`** (`=ALL`, or `=SYMBOLS`) prepares the program for the
  debugger: the object has debugger records, and the MACRO file is
  written too, with the compiler's table of the program's blocks and
  variables, since the debugger reads both. `/DEBUG=NOTRACEBACK` leaves
  out even the traceback records, `/DEBUG=NONE` everything; the default
  (`/NODEBUG`, `/DEBUG=TRACEBACK`) is traceback records alone. Link with
  `LINK/DEBUG` to debug the image.
- **`/VARIANT=string`** is the value the preprocessor's `VARIANT()`
  returns, so one source can be compiled in variants ([chapter
  4](#4-source-text-and-the-preprocessor)). An unquoted value is in
  capitals, a quoted one as typed (`/VARIANT="special"`); without the
  qualifier, or without a value, `VARIANT()` is `''`.
- **`/G_FLOAT`** chooses the floating-point formats (the 1983 manual's
  Table 8-3). Without it, FLOAT BINARY of 1 to 24 bits and FLOAT DECIMAL
  of 1 to 7 digits are F_floating, 25 to 53 bits and 8 to 15 digits
  D_floating, and a larger precision is made 53 or 15 with the warning
  `FLOATPREC`. With it, the second range is G_floating, and 54 to 113
  bits or 16 to 34 digits are H_floating.
- **`/OPTIMIZE`** (the default) runs the optimizer's passes, for code
  that does what the program says in fewer instructions; the MACRO
  file's header names the passes ([chapter 15](#15-what-optimize-does)).
  **`/NOOPTIMIZE`** writes the code as the compiler first chooses it, a
  statement at a time, which is easier to follow in the MACRO file and
  the debugger.

The compiler reports each problem with the line it is on, and ends a
compilation that reported anything with a summary:

```text
%PLIG-E-NOTIMPL, a pseudovariable as a GET's target is not implemented yet
  at line 14 of DUA1:[WORK]METRIC.PLI;1
        GET LIST(SUBSTR(LINE, 1, 4));
                 ^
%PLIG-I-SUMMARY, Completed with 1 error(s), 0 warning(s), 0 informational message(s)
```

A compilation with nothing to report says nothing. After an error (E)
or a fatal error (F) no file is written, so a failed compilation
never replaces a good one, and the command ends with `DCL-E-PLIERRORS`;
after warnings (W) the files are written and `$STATUS` is a warning. The
MACRO-32 the compiler writes always assembles without a message; if it
didn't, that would be the compiler's mistake, which it reports as
`%PLIG-F-COMPILERBUG`, writing nothing.

The MACRO file is the program's code, each source line a comment with
its number before the code of the first statement on it, after a storage
map of the procedure's stack frame and its constant data:

```text
$ PLI/MACRO METRIC
$ TYPE METRIC.MAR
        .TITLE  METRIC
        .IDENT  /01/
; TBT$ PLI: a traceback's lines and routines are the PL/I program's below
;
; Compiled by govax PL/I V1.0-... on 30-NOV-2026 12:19:38.12
; from DUA1:[WORK]METRIC.PLI;1
; by the command PLI/MACRO METRIC
;
; Each line of the PL/I source appears once, as a comment, before the code of the
; first statement on it, in the routine that code is in. Lines are numbered as the
; listing numbers them, every line read counted; a line of a %INCLUDE file has the
; depth it is included at before its number. A number and = mark more code of a
; line shown before.
;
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

; Storage map for METRIC, the main procedure: a frame of 100 bytes below FP
;   $ONTABLE  the ON-unit table: its cells, then their count  -4(FP)    METRIC.$ONTABLE
;   $T1       a GET or PUT statement's state                  -100(FP)  METRIC.$T1
;
METRIC.$ONTABLE = -4                    ; $ONTABLE, the ON-unit table: its cells, then their count
METRIC.$T1 = -100                       ; $T1, a GET or PUT statement's state

        .PSECT  $PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG
METRIC.$K2:                             ; a descriptor
        .WORD   5                       ; length
        .BYTE   DSC$K_DTYPE_T,DSC$K_CLASS_S
        .ADDRESS METRIC.$K1
METRIC.$K1:                             ; 'Hello'
        .ASCII  /Hello/

        .PSECT  $CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;    1  METRIC: PROCEDURE OPTIONS(MAIN);
        .ENTRY  METRIC,^M<IV,DV>
        SUBL2   #100,SP                 ; the frame
        MOVAB   G^PLIG$MAIN_HANDLER,(FP) ; the frame's condition handler
        CLRL    METRIC.$ONTABLE(FP)
;    2          PUT SKIP LIST('Hello');
        PUSHL   #0
        PUSHL   #0
        PUSHL   #0
        PUSHL   #0
        PUSHL   #1
        PUSHAB  SYSPRINT.$BASE
        PUSHL   #19
        PUSHAB  METRIC.$T1(FP)
        CALLS   #8,G^PLIG$IO_BEGIN
        PUSHAB  METRIC.$K2
        PUSHAB  METRIC.$T1(FP)
        CALLS   #2,G^PLIG$IO_PUT
        PUSHAB  METRIC.$T1(FP)
        CALLS   #1,G^PLIG$IO_END
;    3  END METRIC;
        CALLS   #0,G^PLIG$FINISH        ; FINISH, at the main procedure's end
        MOVL    #1,R0
        RET

        .END    METRIC
```

LINK finds `PLIG$IO_BEGIN` and the other stream routines in
PLIGRTL (section 14), so the program runs:

```text
$ LINK METRIC
$ RUN METRIC
Hello
```

From the host shell, `govax pli source...` runs the command, with
`--object file` or `--no-object`, `--macro file` (`/MACRO=file`; the
option always takes a name) or `--no-macro`, `--variant string` (its
value kept as typed), `--g-float` (`/G_FLOAT`), or `--optimize` and
`--no-optimize`; `govax pli a+b+defs/library` joins files as `+` does.
`HELP PLI` describes the command.

`govax pli` also takes `--list` or `--list-file FILE`, `--show KEYS`,
`--cross-reference`, `--check KEYS`, `--no-warnings`, `--error-limit N`,
`--machine-code PLACE`, and `--debug KEYS`, each the qualifier of its name.

## 4. Source text and the preprocessor

A PL/I program is read in two steps before it is compiled. First its
text is read as free-form source (4.1). Then the **preprocessor** runs
its `%` statements, which are a small programming language of their own,
run while the program compiles: they bring in other files (4.2), give
names constant values (4.3), keep variables of their own (4.4) whose
values can stand in the program's text (4.5), choose which parts of the
program are compiled (4.6), and run procedures that write program text
(4.7). What the compiler proper sees is the text the preprocessor leaves.
The rules are the 1983 manual's chapter 20; 4.10 gathers what most often
surprises, and chapter 17 lists where govax had to choose.

A preprocessor statement starts with `%` and ends with a semicolon:
`%DECLARE N FIXED;`. A label goes after the `%`: `%DONE: ;`. The
compiler proper never sees the statements, only the text they make.

### 4.1 Free form and comments

A PL/I program is free-form: a statement ends with a
semicolon, may begin in any column, may spill over onto other lines, and
may share a line with others. Every column of a line is read; there are
no margins. Blanks, tabs, line ends, and form feeds all separate tokens.
A name or a number must be on one line. A character-string constant is the
one token that may go on to the next line: the line end is dropped, and
the string goes on with the next line's first column, so blanks at the
start of that line are part of the string:

```pli
A = 'THIS IS A VERY LONG STRING THAT MUST BE CONTI
NUED ON MORE THAN ONE LINE';
```

Two apostrophes together inside a string are one apostrophe: `'IT''S'`.

Comments run from `/*` to the next `*/`, may span lines, and may stand
anywhere a blank may (`DECLARE/*COUNTER*/A FIXED;` declares `A`). They
don't nest: the first `*/` ends a comment, whichever `/*` began it. A
`/*` inside a string is part of the string. A comment or a string still
open at the end of a file is an error reported at its start; it doesn't
run on into a file joined by `+`.

### 4.2 `%INCLUDE`

`%INCLUDE 'file';` reads another file into the compilation where the
statement stands, between statements or in the middle of one. A name
without a type is `.PLI`, and one without a device or directory is in the
including file's, whatever the default directory is; a host file's name is
relative to the including file's directory. Included files may include
others, at most four deep. A file that can't be read is fatal: the
compiler stops, writing nothing. An `%INCLUDE` in text the
preprocessor passes over (4.6) is never read, so its file needn't exist.

```text
$ TYPE [SRC]LIMITS.PLI
DECLARE LIMIT FIXED BINARY(31) STATIC INITIAL(100);
$ TYPE [SRC]SIEVE.PLI
SIEVE: PROCEDURE OPTIONS(MAIN);
%INCLUDE 'LIMITS';
...
```

In the MACRO file an included file's lines follow the line that includes
them, each marked with how deeply it is included:

```text
;    2  %INCLUDE 'LIMITS';
; %INCLUDE file 1 deep: DUA1:[SRC]LIMITS.PLI;1
;1   1  DECLARE LIMIT FIXED BINARY(31) STATIC INITIAL(100);
; Continuing DUA1:[SRC]SIEVE.PLI;1
```

**`%INCLUDE module;`**, a name without apostrophes, reads a module of a
text library instead, from the first library that has it, searched in this
order:

1. the libraries the compilation names with `/LIBRARY`, in the order
   given, wherever they stand in the `+` list;
2. the libraries the logical name `PLI$LIBRARY` names (a search list names
   several), from the first of the process, job, group, and system tables
   that defines it;
3. `SYS$LIBRARY:PLISYSDEF.TLB`, if there is one;
4. govax's own modules, built in (the system volume has a copy to read,
   `SYS$LIBRARY:PLIGSYSDEF.TLB`): VMS's definitions as `%REPLACE`s
   (`$SSDEF`, `$IODEF`, `$JPIDEF`, ...), `$STSDEF` and `$CHFDEF`'s
   structures, a module per system service declaring it an external
   entry (`%INCLUDE SYS$ASSIGN;`), as the manual's Appendix B describes,
   and one per LIB$ routine (`%INCLUDE LIB$GET_INPUT;`).

```text
$ LIBRARY/CREATE/TEXT DEFS LIMITS.PLI
$ DEFINE PLI$LIBRARY DEFS
$ PLI SIEVE
```

A module in none of them is fatal (`%PLIG-F-INCLMODULE`), and so is a
library in the search that can't be read or isn't a text library
(`%PLIG-F-INCLLIBRARY`). A module counts toward the four levels of nesting
as a file does, and a `%INCLUDE 'file';` in a module reads a file in the
library's directory. In the MACRO file a module's lines are marked as a
file's, the module named after its library: `; %INCLUDE file 1 deep:
DUA1:[SRC]DEFS.TLB;1(LIMITS)`.

### 4.3 `%REPLACE`

`%REPLACE name BY constant;` makes a name stand for a constant (the 1983
manual's 20.2.3.19):

```pli
%REPLACE TABLE_SIZE BY 100;
DECLARE TABLE(TABLE_SIZE) FIXED BINARY(31);
```

From the statement to the end of the compilation (across procedures and
`%INCLUDE` files), each later use of the name is the constant: a number,
a floating-point constant, a character string, or a bit string. An
integer value is a constant wherever one is needed, as an array's bounds
or a string's length. A later `%REPLACE` of the same name replaces
it from there on. govax's choices where the manual is silent: the value
may have a sign, and a signed value is one operand (`%REPLACE LOW BY -5;`
makes `LOW ** 2` 25, not -25); a keyword of PL/I (a statement or
attribute word, or a word of a statement's options, as `THEN` or `FILE`)
can't be replaced (`%PLIG-E-REPLKEYWORD`); and a name both replaced and
declared is replaced in its declaration too, which the parser then
reports.

A `%REPLACE` name may stand in a preprocessor expression too (4.4),
where it is its constant: `%IF TABLE_SIZE > 50 %THEN ...`.

### 4.4 Preprocessor variables and expressions

`%DECLARE` (or `%DCL`) declares the preprocessor's own variables, of
three types, each with its precision fixed and its initial value given:

| Declared | Is | Initially |
| -------- | -- | --------- |
| `FIXED` (the default) | FIXED DECIMAL(10,0) | 0 |
| `CHARACTER` (or `CHAR`) | CHARACTER(255) VARYING | `''` |
| `BIT` | BIT(31) | thirty-one `0`s |

```pli
%DECLARE HOUR FIXED;
%DECLARE (A, B) CHARACTER, C BIT;
```

A variable declared outside a procedure is known in all the text after
its declaration, across `%INCLUDE` files. It may share its name with one
of the program's: the two are kept apart, the program's being the
program's (4.5 says when the preprocessor's stands in its place). A
second `%DECLARE` of a name is an error.

`%target = expression;` assigns one. The expression is any PL/I
expression the preprocessor can compute: constants, its variables,
`%REPLACE` names, the operators (`+ - * / **`, the comparisons, `& | ^`,
and `||`), and the built-in functions below. Arithmetic is FIXED
DECIMAL(10,0): a fraction is dropped (`7/2` is 3), and a value past ten
digits is FIXEDOVERFLOW, dividing by zero ZERODIVIDE, both errors. Values
are converted between the three types by PL/I's rules: a FIXED value as
CHARACTER is 13 characters, right-justified (so `TRIM` is often wanted),
a CHARACTER value as FIXED must be a number, and a shorter bit string
assigned to a BIT variable is padded with `0`s on the right. A value cut
to fit (past 255 characters or 31 bits) gives a warning, `PREPTRUNC`.

The built-in functions are the manual's Table 20-2. Each is written with
its parentheses, even with no arguments (`DATE()`):

| Kind | Functions |
| ---- | --------- |
| Arithmetic | `ABS(x)`, `MAX(x,y)`, `MIN(x,y)`, `MOD(x,y)`, `SIGN(x)` |
| Strings | `COPY(s,n)`, `INDEX(s,c)`, `LENGTH(s)`, `SEARCH(s,c)`, `SUBSTR(s,i[,j])`, `TRANSLATE(s,c[,d])`, `TRIM(s[,e,f])`, `VERIFY(s,c)` |
| Conversion | `BYTE(n)`, the ASCII character; `RANK(c)`, its code |
| Time | `DATE()`, `YYMMDD`; `TIME()`, `HHMMSSXX`, both of the compilation |
| The compilation | `ERROR()`, `WARN()`, `INFORM()` (4.8), `LINE()`, the line the statement ends on, `VARIANT()`, the PLI command's `/VARIANT` |

### 4.5 Replacement: `%ACTIVATE` and `%DEACTIVATE`

While a preprocessor variable is **active**, each time its name appears
in the program's text (not in a string, and not in a `%` statement) it
is replaced by its value: a CHARACTER value by its characters, read as
program text (so `'''YES'''`, whose value is `'YES'`, becomes a string
constant), a FIXED value by its number, a BIT value by a bit-string
constant. `%DECLARE` makes a variable active; `%DEACTIVATE` stops it, and
`%ACTIVATE` starts it again. This is the manual's example (20.2.3.3) as
a program, ACTIVATE.PLI, whose preprocessor A and B share their names
with the program's:

```pli
ACTIVATE: PROCEDURE OPTIONS(MAIN);
    DECLARE (A, B, C) FIXED;
    %DECLARE (A, B) FIXED;
    %ACTIVATE (A, B);
    %A = 1;
    %B = (A + A);
    C = A + B;
    PUT SKIP LIST(C);
    %DEACTIVATE B;
    B = 900;
    C = A + B;
    PUT SKIP LIST(C);
```

The first `C = A + B;` is compiled as `C = 1 + 2;`, and prints 3; after
`%DEACTIVATE B` the second is `C = 1 + B;`, the program's B, and prints
901. The whole program is `testdata/pli/activate.pli` in govax's
sources:

```text
$ RUN ACTIVATE
             3
           901
          1102
          2000
            12
```

A replaced value is **rescanned**: names in it that are active are
replaced in turn. `%ACTIVATE name NORESCAN;` puts the value in as it is.
`%ACTIVATE` of a name that isn't a preprocessor variable declares it
FIXED, with a warning. A value that would run into the text beside it (an
unclosed string or comment, or a `%`) is an error, `PREPVALUE`: a value is
a piece of program text of its own, never pasted to its neighbors.

### 4.6 Compiling conditionally: `%IF`, `%DO`, and `%GOTO`

```pli
%IF test %THEN action [%ELSE action]
```

computes the test and, if any bit of it is 1, does the `%THEN` action,
else the `%ELSE` action, if any. An action is one preprocessor statement,
the null statement `%;`, or a group, `%DO; ... %END;`, which may hold
program text as well as preprocessor statements. The text of the action
not done is **passed over**: none of its statements is obeyed, its
program text isn't compiled (it needn't even be PL/I), and its
`%INCLUDE`s aren't read. `%DO` is only a group, never a loop.

`%GOTO label;` passes over the text up to the preprocessor statement with
that label, which must come after it: the preprocessor goes only forward.
A label on a null statement, `%DONE: ;`, makes a place to go to.

The `/VARIANT` qualifier and `VARIANT()` choose between builds of one
program. GREETING.PLI is the manual's example (20.2.1 and 20.2.4.4), its
greeting made by the preprocessor:

```pli
GREETING: PROCEDURE OPTIONS(MAIN);
    %DECLARE T CHARACTER;
    %ACTIVATE T NORESCAN;
    %T = '''Compiled for "' || VARIANT() || '"''';
    DECLARE INIT_MESSAGE CHARACTER(40) INITIAL(T);
    %IF VARIANT() = '' | VARIANT() = 'NORMAL'
    %THEN
        %INFORM 'NORMAL';
    %ELSE
    %IF VARIANT() = 'SPECIAL'
    %THEN
        %INFORM 'SPECIAL';
    %ELSE
    %IF VARIANT() = 'NONE'
    %THEN %;
    %ELSE
    %DO;
        %T = '''"' || VARIANT() || '" is an unknown variant''';
        %WARN 'unknown variant ' || VARIANT();
        INIT_MESSAGE = T;
    %END;
    PUT LIST(INIT_MESSAGE);
    %IF VARIANT() = 'SPECIAL'
    %THEN
        %INCLUDE 'SPECIAL.SRC';
END GREETING;
```

T's value has two levels of quotes: the preprocessor's string
`'''Compiled for ...'''` has the value `'Compiled for ...'`, which in the
program's text is a string constant. Built each way:

```text
$ PLI/VARIANT=SPECIAL GREETING
%PLIG-I-USERDIAG, SPECIAL
  at line 21 of DUA1:[WORK]GREETING.PLI;1
          %INFORM 'SPECIAL';
          ^
%PLIG-I-SUMMARY, Completed with 0 error(s), 0 warning(s), 1 informational message(s)
$ PLI/VARIANT="Test" GREETING
%PLIG-W-USERDIAG, unknown variant Test
  at line 28 of DUA1:[WORK]GREETING.PLI;1
          %WARN 'unknown variant ' || VARIANT();
          ^
%PLIG-I-SUMMARY, Completed with 0 error(s), 1 warning(s), 0 informational message(s)
$ PLI/VARIANT=NONE GREETING
$
```

The SPECIAL build prints `Compiled for "SPECIAL"` and the line
SPECIAL.SRC adds; the NONE build compiles silently and prints `Compiled
for "NONE"`; the `"Test"` build prints `"Test" is an unknown variant`.
(The program and its builds are `testdata/pli/variants` in govax's
sources.)

### 4.7 Preprocessor procedures

A preprocessor procedure is a function run while the program compiles:

```pli
%name: PROCEDURE [(parameter, ...)] [STATEMENT] RETURNS(type);
    statements
END;
```

Its statements need no `%`. `RETURN (expression);` ends it, the value
converted to the RETURNS type (CHARACTER, FIXED, or BIT). A parameter
the body declares (`DECLARE X FIXED;`) has that type, any other is
CHARACTER. A procedure sees only its parameters and its own variables,
never one declared outside it. It may call itself.

A `%` statement calls a procedure as a function, its arguments
expressions: `%Y = F(10);`. In the program's text a procedure's name and
arguments are replaced by its value, read as program text, and rescanned;
there the arguments are the text between the commas and parentheses
(`F(Q(E,D), XYZ)` has two, `Q(E,D)` and `XYZ`), each converted to its
parameter's type. The manual's own example (20.2.3.18), PPFIB.PLI,
computes Fibonacci numbers while it compiles:

```pli
PPFIB: PROCEDURE OPTIONS(MAIN);
    DECLARE Y CHAR(14) INITIAL('Fibonacci Test');
    %DECLARE Y FIXED;
    %F: PROCEDURE(X) RETURNS(FIXED);
        DECLARE X FIXED;
        IF (X <= 1)
            THEN RETURN(1);
            ELSE RETURN(F(X-1)+F(X-2));
    END;
    %Y = F(10);
    PUT SKIP LIST(Y);
    %Y = F(11);
    PUT SKIP LIST(Y);
    %Y = F(12);
    PUT SKIP LIST(Y);
    %DEACTIVATE Y;
    PUT SKIP LIST(Y);
END;
```

```text
$ RUN PPFIB
   89
   144
   233
Fibonacci Test
```

Each `PUT SKIP LIST(Y)` is compiled as `PUT SKIP LIST(89)` and so on,
until Y is deactivated and the program's Y is seen.

A procedure with the **STATEMENT** option can be used as a statement of
its own: its arguments may be given by keyword, `NAME(text)`, in any
order, through a semicolon, which goes with them. With

```pli
%SHOW: PROCEDURE(WHAT, VALUE) STATEMENT RETURNS(CHARACTER);
    RETURN('PUT SKIP LIST(''' || WHAT || ''', ' || VALUE || ');');
END;
```

each of these is `PUT SKIP LIST('Count', N);`:

```pli
SHOW WHAT(Count) VALUE(N);
SHOW VALUE(N) WHAT(Count);
SHOW (Count, N);
```

A procedure is active once defined; `%DEACTIVATE` and `%ACTIVATE` take its
name too. Calls may go 200 deep, and the procedures of one compilation may
run a million statements; past either the compilation reports it and the
calls end.

### 4.8 Messages of your own

`%INFORM`, `%WARN`, `%ERROR`, and `%FATAL`
each give a message whose text is a preprocessor expression's value, cut
to 64 characters, of the statement's severity, in the compiler's own
form:

```pli
%IF VARIANT() = ''
%THEN %ERROR 'compile with /VARIANT=TEST or /VARIANT=FIELD';
```

```text
%PLIG-E-USERDIAG, compile with /VARIANT=TEST or /VARIANT=FIELD
  at line 2 of DUA1:[WORK]PROBE.PLI;1
  %THEN %ERROR 'compile with /VARIANT=TEST or /VARIANT=FIELD';
        ^
```

They count in the summary as the compiler's own do: an `%ERROR` keeps
the object (and any MACRO file) from being written, and after a `%FATAL`'s message the
compilation ends. The built-in functions `ERROR()`, `WARN()`, and
`INFORM()` count the messages of your own given so far, `LINE()` is the
number of the line the statement calling it ends on, and `VARIANT()` is
the command's `/VARIANT`. `%DICTIONARY`, which reads VAX-11 Common Data
Dictionary definitions, is an error: govax has no CDD.

### 4.9 Listing controls

`%LIST_ALL`, `%LIST_INCLUDE`, `%LIST_MACHINE`,
`%LIST_SOURCE`, `%LIST_DICTIONARY` and their `%NOLIST_` forms, `%PAGE`,
`%TITLE expression;`, and `%SBTTL expression;` control the listing
([chapter 16](#16-listings-and-debugging)), from the line after the one
each ends on. A `%NOLIST_x` hides that part of the listing until a
`%LIST_x` shows it again (they don't nest, and they only narrow what
`/SHOW` asks for); `%PAGE` starts a page; `%TITLE` and `%SBTTL` (cut to
30 characters) head the pages that follow, or, written before the
program's first statement, the first page too.

### 4.10 Things to watch

- **A BIT variable is 31 bits.** `%FLAG = '1'B;` makes it `1` and thirty
  `0`s, so `^FLAG` has thirty `1`s and is true. Test `FLAG = '0'B`
  instead.
- **`%GOTO` goes only forward**, and `%DO` doesn't loop, so a preprocessor
  loop is a procedure calling itself, as PPFIB's F does, or as this one
  writing a table's assignments does:

  ```pli
  %ASSIGNMENTS: PROCEDURE(N, P, COUNT) STATEMENT RETURNS(CHARACTER);
      DECLARE (N, P, COUNT) FIXED;
      IF N >= COUNT THEN RETURN('');
      RETURN('POWERS(' || TRIM(N) || ') = ' || TRIM(P) || ';'
          || ASSIGNMENTS(N + 1, P + P, COUNT));
  END;
  ASSIGNMENTS(0, 1, 8);
  ```

- **An argument in program text is text.** `ASSIGNMENTS(0, 1, SIZE-1)`,
  with SIZE a `%REPLACE` name for 8, gives the parameter the text `8-1`,
  which isn't a number: a CONVERSION error.
- **Quotes go one level at a time.** A string in a `%` statement loses its
  outer quotes; for the program's text to have a string constant, the
  value must have quotes of its own, `'''text'''`.

## 5. Declarations, scope, and storage

A declaration gives a name its attributes: its data type,
its dimensions or members, where it is stored, and who else can see it.
This chapter is how govax reads declarations and lays out storage. Every
declaration of the 1983 manual is read and checked; the attributes whose
*code* isn't written yet (POINTER, BASED,
and the rest) are reported as `NOTIMPL`, naming them, where a program
uses them.

### 5.1 An example

GRADES.PLI keeps a class's test scores in a table outside the procedure,
an array of structures with an array in each:

```pli
/* Scores for a class, in a table outside the procedure. */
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

    TOTALS = 0;
    BEST = 0;
    DO I = 1 TO STUDENTS;
        SUM = 0;
        DO J = 0 TO TESTS-1;
            SUM = SUM + SCORE(I, J);
        END;
        PUT SKIP LIST(NAME(I), SUM);
        TOTALS.POINTS = TOTALS.POINTS + SUM;
        TOTALS.COUNT = TOTALS.COUNT + 1;
        IF SUM > BEST.POINTS THEN DO;
            BEST.POINTS = SUM;
            BEST.COUNT = I;
        END;
    END;
    PUT SKIP LIST('CLASS', TOTALS);
    PUT SKIP LIST('BEST', NAME(BEST.COUNT), BEST.POINTS);
END GRADES;
```

```text
$ PLI GRADES
$ LINK GRADES
$ RUN GRADES
ADAMS              252
BAKER              180
CLARK              293
CLASS              725          3
BEST    CLARK              293
```

Its declarations use most of what this chapter describes: `%REPLACE`
names for the table's sizes ([chapter 4](#4-source-text-and-the-preprocessor));
a structure, CLASS, of three elements, each a name and three scores
numbered from 0; INITIAL lists with an iteration factor, `(3) 60`; a
factored declaration, `(I, J) FIXED BINARY(31)`; a STATIC variable inside
the procedure; and BEST declared LIKE TOTALS. `SCORE(I, J)` is the J'th
score of the I'th element of CLASS: a member of an array of structures
has the structure's dimensions before its own.

### 5.2 The DECLARE statement

```pli
DECLARE name attributes [, name attributes] ... ;
```

`DCL` is DECLARE's abbreviation. A name's attributes may come in any
order, and most have a short form: `BIN` for BINARY, `DEC` for DECIMAL,
`CHAR` for CHARACTER, `PIC` for PICTURE, `VAR` for VARYING, `PTR` for
POINTER, `AUTO` for AUTOMATIC, `CTL` for CONTROLLED, `DEF` for DEFINED,
`POS` for POSITION, `INT` and `EXT` for INTERNAL and EXTERNAL, `SEQ` for
SEQUENTIAL, `ENV` for ENVIRONMENT, and `INIT` for INITIAL. Every
attribute of the manual's Table 7-3 is known by every spelling the table
gives; a word that isn't one is `%PLIG-E-NOTATTR`.

**Factored declarations.** Names in parentheses share the attributes
written after the parentheses, and lists may nest:

```pli
DECLARE (A, B) FIXED BINARY(15), (C, D) CHARACTER(10);
DECLARE ((I, J) FIXED BINARY(31), (LOW, HIGH) FIXED BINARY(15)) STATIC;
DECLARE (X, Y)(4) FIXED;                 /* two arrays of 4 */
```

Each name gets its own attributes first, then each enclosing list's,
from the inside out (the manual's 11.1.3). An attribute given twice to
one name, by its own words and a list's, is `%PLIG-E-ATTRTWICE`.

**Defaults.** What a declaration leaves out is filled in by the
manual's Table 8-1, so every name ends with a complete set of attributes:

| Written | Becomes |
|---|---|
| `FIXED` | `FIXED BINARY(31,0)` |
| `BINARY` | `FIXED BINARY(31,0)` |
| `DECIMAL` | `FIXED DECIMAL(10,0)` |
| `FLOAT` | `FLOAT BINARY(24)` |
| `FLOAT DECIMAL` | `FLOAT DECIMAL(7)` |
| `FIXED DECIMAL(p)`, `BINARY(p)` | the scale factor 0 |
| `CHARACTER`, `BIT` | a length of 1 |
| no data type at all | `FIXED BINARY(31)`, with `%PLIG-W-DEFAULTED` |
| no storage class | AUTOMATIC in a procedure; STATIC for EXTERNAL, GLOBALDEF, GLOBALREF, and outside every procedure |
| no scope | INTERNAL, but EXTERNAL for entry and file constants, GLOBALDEF, and GLOBALREF |

A precision is checked against the type's range (FIXED BINARY 1 to 31,
FIXED DECIMAL 1 to 31, FLOAT BINARY 1 to 113, FLOAT DECIMAL 1 to 34), and
a scale factor against its own. A length or a bound may be a constant
expression (`CHARACTER(2*5)`); one the program computes is a *run-time
extent*, worked out when the variable's block starts (AUTOMATIC), when it
is allocated (BASED and CONTROLLED), or from the argument (a parameter's
`*`), and never allowed for STATIC variables. Sections 5.4 and 5.5 say
where one may stand.

**Conflicts.** Attributes that can't go together, by the manual's rules
in chapters 8 to 16, are reported at the later of the two words:

```text
$ TYPE BAD.PLI
BAD: PROCEDURE OPTIONS(MAIN);
    DECLARE A FIXED FLOAT, B STATIC, C(5:1) FIXED BINARY(31);
    DECLARE 1 S, 2 X CHARACTER(2), 2 Y FIXED BINARY(15);
    DECLARE N FIXED BINARY(31) INITIAL(1, 2);
    X = 'AB';
    PUT LIST(S.Z);
END BAD;
$ PLI BAD
%PLIG-E-ATTRCONFLICT, A can't be both FIXED and FLOAT
  at line 2 of DUA1:[WORK]BAD.PLI;1
      DECLARE A FIXED FLOAT, B STATIC, C(5:1) FIXED BINARY(31);
                      ^
%PLIG-W-DEFAULTED, B is declared with no data type, and is FIXED BINARY(31)
  at line 2 of DUA1:[WORK]BAD.PLI;1
      DECLARE A FIXED FLOAT, B STATIC, C(5:1) FIXED BINARY(31);
                             ^
%PLIG-E-BOUNDORDER, dimension 1 of C has the lower bound 5, greater than its upper bound, 1 (10.1.1)
  at line 2 of DUA1:[WORK]BAD.PLI;1
      DECLARE A FIXED FLOAT, B STATIC, C(5:1) FIXED BINARY(31);
                                       ^
%PLIG-E-TOOMANYINIT, N is a scalar, which takes one INITIAL value, not 2
  at line 4 of DUA1:[WORK]BAD.PLI;1
      DECLARE N FIXED BINARY(31) INITIAL(1, 2);
                                 ^
%PLIG-E-NOMEMBER, no structure member S.Z is declared
  at line 6 of DUA1:[WORK]BAD.PLI;1
      PUT LIST(S.Z);
               ^
%PLIG-I-SUMMARY, Completed with 4 error(s), 1 warning(s), 0 informational message(s)
%DCL-E-PLIERRORS, 4 error(s) compiling DUA1:[WORK]BAD.PLI;1; no object or MACRO file written
```

A word that needs another (VARYING without CHARACTER, RETURNS without
ENTRY) is `%PLIG-E-ATTRNEEDS`, and one a parameter can't have (INITIAL,
STATIC, ...) `%PLIG-E-ATTRNOTHERE`. Messages that cite a section of the
1983 manual give its number in parentheses.

### 5.3 Blocks and scope

A program is a tree of **blocks**: each external procedure, the
procedures and BEGIN blocks inside it, and so on to any depth. A name
declared in a block is known there and in every block inside it, unless
an inner block declares the name again, which hides the outer one there.
A name is found in the innermost block around its use that declares it.

Declarations may also stand **outside every procedure**, before or
between them, as CLASS does in GRADES.PLI. Their names are known in every
procedure of the compilation, and their variables are STATIC (the
manual's 11.1.4): AUTOMATIC there is `%PLIG-E-OUTSIDEAUTO`. A BASED
variable declared there may have bounds or extents that are expressions
of STATIC variables declared there too, so every procedure of the file
sees one array, its size whatever they hold when it is allocated and used:

```pli
DECLARE ROWS(N) FLOAT BINARY(53) BASED(ROWS_AT),
        N FIXED BINARY(31) STATIC INITIAL(0), ROWS_AT POINTER STATIC;
```

Some names are declared by how they are used (**contextual
declarations**, the manual's list): a statement's label is a label
constant of its block, and `PART(1):` an element of a label array; a
procedure's name and its ENTRY labels are entry constants of the block
around it, EXTERNAL for an external procedure; `SYSIN` and `SYSPRINT`
are the standard files when a `FILE(...)` option names them; and a
built-in function's name used with arguments (`LENGTH(S)`) is the
built-in, and so is a later use of it without arguments.

Any other name used without a declaration is FIXED BINARY(31) AUTOMATIC
in its external procedure, with `%PLIG-W-IMPLICIT`. A name called, or
given arguments, without a declaration is an error, `UNDECLCALL` or
`UNDECLAPPLY`: it would otherwise be a function nobody declared.

**INTERNAL and EXTERNAL.** An INTERNAL name is known only by the scope
rules above. An EXTERNAL name is one object wherever it is declared: in
every block of the compilation, and in every module linked with it. Two
declarations of one EXTERNAL name in a compilation must agree, in data
type, dimensions, extents, and members (`%PLIG-E-EXTDISAGREE`), and, if
both have INITIAL, in their values (`%PLIG-E-EXTINITIAL`). To give an
EXTERNAL variable its values in one module and use it in others, declare
it with INITIAL in the one and without it in the rest, and compile them
separately ([section 5.7](#57-storage-classes)).

### 5.4 Arrays

```pli
DECLARE TABLE(100) FIXED BINARY(31);          /* TABLE(1) to TABLE(100) */
DECLARE DAYS(0:6) CHARACTER(9);               /* DAYS(0) to DAYS(6) */
DECLARE GRID(-5:5, 10) FIXED BINARY(15);      /* 11 rows of 10 */
```

A dimension is `[lower:]upper`, the lower bound 1 when not written; an
array has at most 8 dimensions. Each bound is an integer, written or a
constant expression (a `%REPLACE` name works), and the lower may not be
greater than the upper (`(5:5)` is one element). The elements are stored
in row-major order: the rightmost subscript varies fastest.

`A(I, J)` is an element, with as many subscripts as dimensions
(`%PLIG-E-SUBSCRIPTS`). A subscript is any FIXED BINARY expression or
integer constant; one
that is a constant is checked against its bounds when compiling
(`%PLIG-E-SUBRANGE`), and one that isn't is checked only when the
program is compiled `/CHECK=BOUNDS` (16.3): otherwise an element out of
range is some other storage.

A whole array, the name without subscripts, may be assigned and
written:

```pli
TABLE = 0;                 /* every element */
COPY = TABLE;              /* another array of the same type and bounds */
PUT LIST(TABLE);           /* every element, in row-major order */
```

The array given another must have its type and bounds
(`%PLIG-E-ARRAYASSIGN`). VAX-11 PL/I has no array expressions (the
manual's 10.1.4); govax takes IBM's, `TABLE = COPY * 2 + 1`, as an
extension ([chapter 19](#19-what-govax-pli-has-that-vax-11-pli-doesnt)).
Anywhere else, a whole array is an error (`%PLIG-E-ARRAYSCALAR`).

Three built-ins tell an array's shape, each FIXED BINARY(31), d being a
dimension, an integer constant from 1 to the array's count of dimensions
(`%PLIG-E-BOUNDDIM`; the first argument must be a whole array,
`%PLIG-E-BOUNDARRAY`):

| Built-in | Value |
|---|---|
| `DIMENSION(a, d)` (or `DIM`) | the number of elements in dimension d |
| `HBOUND(a, d)`, `LBOUND(a, d)` | dimension d's upper and lower bounds |

With `GRID` as above, `DIM(GRID, 1)` is 11 and `LBOUND(GRID, 1)` is -5.

**Bounds computed when the block starts.** An AUTOMATIC array's bounds
may be expressions, which are evaluated each time its procedure or begin
block starts (the manual's 10.1.1); the array keeps those bounds until
the block ends, whatever happens to the expressions' variables after:

```pli
SOLVE: PROCEDURE(N);
    DECLARE N FIXED BINARY(31);
    DECLARE A(N, N) FLOAT BINARY(53), PIVOT(N) FIXED BINARY(31);
    DECLARE 1 ROW(0:N), 2 KEY FIXED BINARY(31), 2 VALUE(3) FLOAT;
    ...
```

Where the size is known only partway through a procedure, a begin block
there makes the array:

```pli
COUNT = ...;
BEGIN;
    DECLARE WORK(COUNT) FLOAT BINARY(53);
    ...
END;
```

A bound may use parameters and variables of outer blocks, but not
another variable of the array's own block, which has no value yet when
the block starts (`%PLIG-E-BOUNDLOCAL`). An upper bound below its lower
gives a dimension, and so the array, no elements. Each activation has
its own: a procedure that calls itself gets an array of each call's
size. The elements, the bound built-ins, `/CHECK=BOUNDS`, and the
debugger all use the bounds the block started with. Such an array of
scalars is used whole as any array is: given a scalar (`A = 0`),
assigned another array or to one (`A = B`), read and written by GET and
PUT, and passed to a parameter with `*` bounds (7.6), to an ANY
parameter, or by `DESCRIPTOR`; `ADDR` is its first element's address and
`SIZE` its elements' bytes now. An array of structures is used whole
too: given a scalar, which goes to every base member of every element,
assigned another array of structures of its shape and number of
dimensions, and read and written by GET and PUT; a member of one,
`ROW.KEY`, is written and read whole, but, as with constant bounds,
not assigned (`%PLIG-E-UNCONNECTED`).

One array may be assigned to another of the same element type and
number of dimensions whenever their bounds agree. Where both of a
dimension's bounds are constants, they must be the same
(`%PLIG-E-ARRAYASSIGN`); where either is computed, the compiler can't
tell, and the elements are copied in order by the target's bounds.
Under `/CHECK=BOUNDS` each dimension's bounds are compared first, and a
difference is the ERROR condition, ONCODE `PLI$_SUBRANGE1` for the
first dimension, `PLI$_SUBRANGE2` for the second, and so on.

INITIAL gives such an array's elements their values at each block
entry, as many as it has: a list longer than the array has its excess
dropped, a shorter one leaves the rest as they were, and an iteration
factor may be computed too:

```pli
DECLARE ROW(N) FLOAT INITIAL((N) 0), TOP(2:N+1) FIXED INITIAL(1, 2, 3);
```

An AUTOMATIC array of strings whose length is computed, `S(N)
CHARACTER(L)`, has its length computed at block entry too, whether its
bounds are constants or not: every element is a string of that length,
padded and cut on assignment as a CHARACTER(L) scalar is, and the whole
array is used as any array of computed bounds is. A CONTROLLED array's
computed bounds are evaluated at each ALLOCATE (8.4), a DEFINED one's at
block entry (8.5), and a BASED one's at ALLOCATE and each reference
(8.6).

A structure's member may have computed bounds of its own when its
structure is AUTOMATIC (5.5). Not yet accepted: computed bounds on
unaligned bit strings and areas, a BASED or CONTROLLED array of strings
whose length is computed, and a member of a CONTROLLED or DEFINED
structure with computed bounds. A STATIC array's bounds must be
constants (`%PLIG-E-BOUNDCONST`).

### 5.5 Structures

A structure is declared with level numbers: level 1 names the structure,
and each later name with a higher level is a member of the nearest name
before it with a lower one. Only the lowest members, the *base members*,
have data types.

```pli
DECLARE 1 PAYROLL,
          2 NAME,
            3 LAST CHARACTER(20),
            3 FIRST CHARACTER(15),
          2 HOURS(7) FIXED BINARY(15),
          2 RATE FIXED BINARY(31);
```

A member is named by its own name if no other name it could mean is in
scope (`RATE`), or **qualified** by the structures around it, with
periods: `PAYROLL.RATE`, `NAME.LAST`, `PAYROLL.NAME.LAST`. Names in
between may be left out (`PAYROLL.LAST`). A complete qualification wins
over partial ones; if two names are still possible the reference is
`%PLIG-E-AMBIGUOUS`. A structure's own words are limited by the manual's
10.2.1: only the major structure has a storage class or scope, and no
member is STATIC, EXTERNAL, READONLY, or the like (`%PLIG-E-STRUCTATTR`,
`MEMBERATTR`).

**Arrays of structures.** A dimension on a structure is inherited by its
members, before their own: in GRADES.PLI, CLASS has 3 elements and
SCORE 3 of its own, so `SCORE` has two subscripts, `SCORE(I, J)`. The
subscripts may be written wherever the names are, in order, so
`CLASS(I).SCORE(J)` is the same element. Every subscript must be given;
VAX-11 PL/I has no cross sections (govax's IBM extension takes them in
array expressions, [chapter 19](#19-what-govax-pli-has-that-vax-11-pli-doesnt)).

**LIKE** copies another structure's members:

```pli
DECLARE 1 BEST LIKE TOTALS;
```

BEST gets copies of TOTALS's members with all their attributes, but not
TOTALS's dimension or storage class. The structure named may be declared
after the LIKE, but a LIKE name may have no members of its own. Since
every attribute is copied, **INITIAL lists are copied too**: a structure
LIKE an initialized *array* of structures gets lists too long for its
own members (`%PLIG-E-TOOMANYINIT`). Declare such a structure in full
instead.

**UNION** on a structure (`DECLARE 1 WORD UNION, 2 L FIXED BINARY(31),
2 B(4) CHARACTER(1);`) places its members at the same place, so they
overlay one another; its size is its largest member's.

**Whole structures**, like whole arrays, may be assigned and written. A
structure may be given another of the same shape (the same members'
types and dimensions, in order, whatever their names;
`%PLIG-E-STRUCTASSIGN` otherwise) or a scalar, which is assigned to every
base member (`TOTALS = 0;`). PUT LIST writes every base member in order,
an array of structures a structure at a time.

**Layout.** Members are *packed*: each starts at the next free byte, with
no padding for alignment, and an unaligned BIT member at the next free
bit. A union's members all start at the union's place. A structure
standing alone is placed on a longword boundary.

**Members whose extents are computed.** An AUTOMATIC structure's members
may have extents computed when the block starts, as an AUTOMATIC
variable's may (5.4): a member array with bounds that are expressions,
a `CHARACTER(n)` or `AREA(n)` whose n is one. The members after such a
member move with its size, which each activation finds anew:

```pli
REPORT: PROCEDURE(N, L);
    DECLARE (N, L) FIXED BINARY(31);
    DECLARE 1 S,
              2 HEAD FIXED BINARY(15) INITIAL(77),
              2 X(N, 2:3) FIXED BINARY(31),
              2 T,
                3 NAME CHARACTER(L),
                3 PAIRS(N),
                  4 A FIXED BINARY(15),
                  4 B CHARACTER(2),
              2 TAIL FIXED DECIMAL(5,2);
```

`SIZE(S)` is then 2 + 8N·2 + L + 4N + 3 bytes, and `SIZE(S.T)` L + 4N.
Such a structure is used as any other: its members, its member arrays'
elements and bounds, PUT and GET of it or its parts, a scalar given to
it, `ADDR`, its members given to parameters, a nested procedure reaching
it, INITIAL on its members other than the arrays of computed bounds. It
may be assigned to or from a structure of the same shape whose sizes
differ: the members are copied one at a time, strings padded or cut, and
arrays' bounds compared under `/CHECK=BOUNDS`. A structure LIKE it gets
the same extents, computed for it.

Not yet accepted (`%PLIG-E-NOTIMPL`): such a member in an array of
structures, in a union, inside a member array of computed bounds, or as
an array of strings or areas; INITIAL on a member array of computed
bounds; assigning such a structure with an AREA member of computed
size; and the forms in BASED, CONTROLLED, and DEFINED structures (a
BASED structure's sizes come from REFER, 8.6). A STATIC structure's
extents must be constants (`%PLIG-E-EXTENTCONST`).

### 5.6 INITIAL

`INITIAL` (`INIT`) gives a variable its first values, in a list:

```pli
DECLARE LIMIT FIXED BINARY(31) INITIAL(100);
DECLARE CODES(8) CHARACTER(2) INITIAL('AA', (6)('XX'), 'ZZ');
DECLARE GRID(3, 3) FIXED INITIAL((3) 1, (6) 0);     /* row 1 all 1s */
DECLARE FLAGS(10) FIXED INITIAL(1, *, 3);
```

An array's values go to its elements in row-major order, and a member's
of an array of structures to its own elements in the same order. `(n)`
before an item, an **iteration factor**, repeats it n times, and factors
may be nested (`(2)(3)0` is six zeros). A string after an iteration
factor must be in parentheses, `(6)('XX')`: without them, `(6)'XX'` is a
*replication factor*, one string of twelve X's (the manual's 11.1.5 and
8.4.5). `*` leaves an element without a
value, and so does running out of values before the elements. More
values than elements is an error (`TOOMANYINIT` for a scalar, `INITCOUNT`
for an array).

When the values are given depends on the storage:

- **AUTOMATIC** variables are given their values each time the block is
  entered, by code at its start, in the order they are declared. An item
  may be any expression, and a factor any FIXED BINARY expression, but it
  may not use a variable or function of the variable's own block other
  than a parameter (`%PLIG-E-INITLOCAL`, the manual's 11.1.5), whose
  values aren't set yet.
- **STATIC** variables have their values in the image itself: the MACRO
  file writes them as data ([chapter 13](#13-the-macro-file)), and nothing
  is done at run time. Every item and factor must be a constant
  (`%PLIG-E-INITSTATIC`).

### 5.7 Storage classes

| Declared | Stored | One per |
|---|---|---|
| AUTOMATIC (the default in a procedure) | the block's stack frame | call |
| STATIC, INTERNAL | `$DATA` | declaration |
| STATIC READONLY | `$PDATA`, read-only | declaration |
| EXTERNAL (STATIC implied) | a program section of the variable's name, shared | program |
| GLOBALDEF [(section)] | `$DATA`, `$PDATA` if READONLY, or the section named, with a global symbol of the variable's name | program |
| GLOBALREF | another module's GLOBALDEF | program |
| GLOBALDEF VALUE | no storage: a global symbol whose value is the variable's | program |
| GLOBALREF VALUE | another module's VALUE symbol, such as `SS$_NORMAL` | program |
| BASED, CONTROLLED, DEFINED | the heap, or another variable's storage ([chapter 8](#8-based-data-areas-and-pointers)) | ALLOCATE, or none |
| a parameter | the argument's storage ([7.6](#76-parameters-and-arguments)) | call |

An **EXTERNAL** variable is a program section named for it, overlaid, so
every module that declares it shares one copy, as a FORTRAN COMMON block
of that name would. Its INITIAL values may be given in one module and
the others declare it without them; LINK puts the values in the image
whichever order the modules are linked in. govax's `testdata/pli/modules`
has an example: a main program and two modules of data, sharing an
EXTERNAL structure, a GLOBALDEF variable, a READONLY GLOBALDEF one, and a
GLOBALDEF VALUE limit:

```pli
/* TABLES.PLI: a module of data alone */
DECLARE 1 TABLE EXTERNAL,
          2 COUNT FIXED BINARY(15) INITIAL(3),
          2 ROW(4),
            3 KEY CHARACTER(3) INITIAL('ADA', 'BOB', 'CY'),
            3 SCORE FIXED BINARY(31) INITIAL(720, 480, 615);
DECLARE LIMIT GLOBALDEF FIXED BINARY(31) VALUE INITIAL(500);
DECLARE TITLE GLOBALDEF CHARACTER(12) READONLY INITIAL('HIGH SCORES');

/* in the main program, compiled separately */
DECLARE 1 TABLE EXTERNAL,
          2 COUNT FIXED BINARY(15),
          2 ROW(4),
            3 KEY CHARACTER(3),
            3 SCORE FIXED BINARY(31);
DECLARE LIMIT GLOBALREF FIXED BINARY(31) VALUE;
DECLARE TITLE GLOBALREF CHARACTER(12);
```

```text
$ PLI SHARED
$ PLI TABLES
$ LINK SHARED,TABLES
```

A **VALUE** variable is a FIXED BINARY scalar whose value is a global
symbol's, known when the image is linked: a GLOBALDEF VALUE variable
must have one constant INITIAL value, which becomes the symbol's, and a
GLOBALREF VALUE one is read as that symbol (`DECLARE SS$_NORMAL GLOBALREF
FIXED BINARY(31) VALUE;`). A VALUE or READONLY variable can't be
assigned to (`%PLIG-E-NOTWRITABLE`).

**Sizes.** Each variable is stored as the VAX stores its type:

| Type | Size | Alone, on a boundary of |
|---|---|---|
| FIXED BINARY(p) | a byte for p ≤ 7, a word for p ≤ 15, a longword for p ≤ 31 | its size |
| FIXED DECIMAL(p,q) | ⌊p/2⌋+1 bytes of packed decimal | a byte |
| FLOAT | 4 bytes (F), 8 (D or G), 16 (H) | a longword |
| CHARACTER(n) | n bytes | a byte |
| CHARACTER(n) VARYING | a word, the current length, then n bytes | a word |
| BIT(n) | n bits; ALIGNED, whole bytes | a byte |
| PICTURE | a byte per character the picture stands for | a byte |
| POINTER, OFFSET | a longword | a longword |
| a structure | its members, packed (section 5.5) | a longword |

The MACRO file's storage maps ([chapter 13](#13-the-macro-file)) show
where each variable went, a structure's members with their offsets.

## 6. Data types and expressions

PL/I has four kinds of number, and an expression's result has a type
worked out from its operands' types by rules the compiler applies before
the program runs. This chapter is the arithmetic: the types, constants,
what type each operation's result has, the conversions between types,
and the built-in functions. CHARACTER is described with declarations
([chapter 5](#5-declarations-scope-and-storage)); VARYING strings, BIT
strings, pictures, and the conversions between strings and numbers are
in [section 6.10](#610-strings-bits-and-pictures), and IBM's complex
data, a govax extension, in [section 6.11](#611-complex-data).

### 6.1 An example

INTEREST.PLI grows a balance at 4.75% a year three ways: in FIXED
DECIMAL, rounded to the cent each year as a bank would; exactly, as one
FIXED DECIMAL expression; and in floating point:

```pli
INTEREST: PROCEDURE OPTIONS(MAIN);
    DECLARE BALANCE FIXED DECIMAL(9,2) INITIAL(1000.00);
    DECLARE RATE FIXED DECIMAL(5,4) INITIAL(0.0475);
    DECLARE YEAR FIXED BINARY(15);
    DECLARE GROWTH FLOAT BINARY(53);

    DO YEAR = 1 TO 3;
        BALANCE = BALANCE + ROUND(BALANCE * RATE, 2);
        PUT SKIP LIST(YEAR, BALANCE);
    END;
    PUT SKIP LIST('EXACT', 1000 * (1 + RATE) ** 3);
    GROWTH = 1000 * EXP(3 * LOG(1 + RATE));
    PUT SKIP LIST('FLOAT', GROWTH);
    GROWTH = 1000 * EXP(3 * LOG(FLOAT(1 + RATE, 15)));
    PUT SKIP LIST('FLOAT', GROWTH);
END INTEREST;
```

```text
$ PLI INTEREST
$ LINK INTEREST
$ RUN INTEREST
        1            1047.50
        2            1097.26
        3            1149.38
EXACT              1149.375921875000
FLOAT    1.149375976562500E+03
FLOAT    1.149375921875000E+03
```

`BALANCE * RATE` is FIXED DECIMAL(15,6), every digit of the product
kept, and `ROUND(..., 2)` rounds it to the cent. `(1 + RATE) ** 3` is
three exact multiplications, FIXED DECIMAL(20,12), so the EXACT line has
every digit of 1000 × 1.0475³. The first FLOAT line is right to only
seven digits, though GROWTH is D_floating: `1 + RATE` is FIXED
DECIMAL(6,4), so LOG works in FLOAT DECIMAL(6), which is F_floating, and
so do `3 *`, EXP, and `1000 *`, before the result is stored in GROWTH.
`FLOAT(1 + RATE, 15)` makes the argument FLOAT DECIMAL(15), D_floating,
and the second line has all its digits. Every result in PL/I has a type
the rules below give it, and the target of an assignment plays no part
in it.

### 6.2 The arithmetic types

A number is FIXED or FLOAT, and BINARY or DECIMAL:

| Declaration | Holds | Stored as |
|---|---|---|
| `FIXED BINARY(p,q)` | an integer of p bits and a sign, q of them after the binary point; p up to 31, q from -31 to p (8.2.1) | a byte (p ≤ 7), a word (p ≤ 15), or a longword |
| `FIXED DECIMAL(p,q)` | p decimal digits and a sign, q after the point; p up to 31, q from 0 to p | packed decimal, ⌊p/2⌋+1 bytes |
| `FLOAT BINARY(p)` | a floating-point number of p bits of precision | F_, D_, G_, or H_floating, by p |
| `FLOAT DECIMAL(p)` | a floating-point number of p decimal digits of precision | the same, by p |

`BINARY` and `DECIMAL` are `BIN` and `DEC`; a missing scale factor q is
0; a missing precision is FIXED BINARY's 31, FIXED DECIMAL's 10, FLOAT
BINARY's 24, or FLOAT DECIMAL's 7; and a declaration with only some of
the four words gets the rest from [chapter 5](#5-declarations-scope-and-storage)'s
defaults (`DECLARE X FIXED;` is FIXED BINARY(31)).

A FIXED value with a scale factor, FIXED DECIMAL(7,2) for money,
FIXED BINARY(15,4) for sixteenths, is exact: 0.10 in FIXED DECIMAL(7,2) is
ten hundredths. A FLOAT value is the nearest one the VAX's format has:
0.1 in FLOAT is near a tenth, never exactly one. A FIXED BINARY value
with a scale is the integer stored times 2⁻ᵠ, so FIXED BINARY(15,4)
holds 1.6875, 27/16, exactly, but not 0.1: given 0.1 it holds 1/16
(8.2.6's warning).

FLOAT's format follows its precision (the 1983 manual's Table 8-3) and
the PLI command's `/G_FLOAT` ([chapter 3](#3-the-pli-command)):

| Precision | Without `/G_FLOAT` | With `/G_FLOAT` |
|---|---|---|
| FLOAT BINARY(1–24), FLOAT DECIMAL(1–7) | F_floating, 4 bytes | F_floating |
| FLOAT BINARY(25–53), FLOAT DECIMAL(8–15) | D_floating, 8 bytes | G_floating, 8 bytes |
| FLOAT BINARY(54–113), FLOAT DECIMAL(16–34) | made 53 or 15, D_floating, with the warning `FLOATPREC` | H_floating, 16 bytes |

D_floating keeps 56 bits of a value, so FLOAT BINARY(53) in D_floating
is a little more precise than it says. G_floating keeps 53 and has a
much larger range (to about 10³⁰⁷, where F_ and D_floating stop near
10³⁸).

### 6.3 Constants

A constant's type is how it is written (8.2.2.1, 8.2.3.1):

- `3.25` is FIXED DECIMAL(3,2), its digits and as many after the point
  as were written; `7` is FIXED DECIMAL(1), and `0.05` FIXED DECIMAL(3,2)
  (a leading zero counts).
- `1.5E3` is FLOAT DECIMAL(2), the digits of its mantissa: `60E0` is
  FLOAT DECIMAL(2), and `1E0` FLOAT DECIMAL(1). The exponent has one to
  five digits.
- There is no binary constant: `101B`, which some PL/I compilers have, is
  an error, `NOBINCONST`, in VAX-11 PL/I.

The compiler computes with constants exactly: an expression of
constants alone is folded to its value while compiling, with the type
the rules below give it. A FIXED one is exact; a FLOAT one is computed
as the VAX would compute it, in its format. A constant used with a
variable is converted to the type the operation is done in, rounded
once from its exact value: in `X = 0.1E0` with X FLOAT BINARY(53), X is
the D_floating value nearest a tenth, not F_floating's.

A constant expression whose value its type can't hold is an error
(`CONSTOVERFLOW`); one that divides by zero is `CONSTZERODIV`, and a
FLOAT one too small for its format is zero, with the warning
`CONSTUNDERFLOW`.

### 6.4 The type of a result

Every operation is done in the **derived type** of its two operands
(12.4.1): BINARY if either is BINARY, else DECIMAL; FLOAT if either is
FLOAT, else FIXED. Its result has that type, and a precision the
operation's rule gives:

| Operands | `+` and `-` | `*` | `/` |
|---|---|---|---|
| FIXED DECIMAL(p₁,q₁), (p₂,q₂) | (1+max(p₁-q₁, p₂-q₂)+q, q), q = max(q₁,q₂) | (1+p₁+p₂, q₁+q₂) | (31, 31-p₁+q₁-q₂) |
| FIXED BINARY(p₁), (p₂) | (1+max(p₁,p₂)) | (1+p₁+p₂) | (31), an integer |
| FIXED BINARY(p₁,q₁), (p₂,q₂), either scaled | as decimal | as decimal | (31, 31-p₁+q₁-q₂) |
| either FLOAT | FLOAT of the derived base, the larger precision | | |

Every FIXED precision is at most 31; a value that needs more is
FIXEDOVERFLOW ([section 6.9](#69-when-arithmetic-fails)). A FIXED
DECIMAL(p) operand meeting a FIXED BINARY one counts as FIXED
BINARY(1+⌈3.32p⌉), so with I FIXED BINARY(15), `I + 1` is FIXED
BINARY(16) (the 1 counts as 5 bits). Prefix `-` and `+` keep their
operand's type. A comparison compares its operands in their derived
type, so `A < B` of FIXED DECIMAL(5,2) and (3,1) compares hundredths.

The VAX manuals give these rules for the built-in functions but not for
the operators; govax takes IBM's, the only ones written down, and
[section 17](#17-differences-from-vax-11-pli) lists that choice with the
others. Three of them need care:

- **FIXED division keeps every digit it can.** `A / B` of FIXED DECIMAL
  values is FIXED DECIMAL(31, 31-p₁+q₁-q₂): as many fractional digits as
  31 leave after the dividend's integral ones. So `1 / D`, with D FIXED
  DECIMAL(1), is FIXED DECIMAL(31,30), 0.333... in thirty places, and
  `25 + 1 / D` is FIXED DECIMAL(31,30) too, which has room for one
  integral digit: 25 doesn't fit, and the program ends with
  FIXEDOVERFLOW. Say how many places you want with DIVIDE, or divide
  last:

  ```pli
  THIRD: PROCEDURE OPTIONS(MAIN);
      DECLARE (N, D) FIXED DECIMAL(5);
      N = 25; D = 3;
      PUT LIST(1 / D, DIVIDE(1, D, 5, 4));
      PUT SKIP LIST(N + DIVIDE(1, D, 5, 4), (N * D + 1) / D);
      PUT SKIP LIST(N + 1 / D);
  END THIRD;
  ```

  ```text
  $ RUN THIRD
    0.333333333333333333333333333333        0.3333
        25.3333               25.3333333333333333333
  %SYSTEM-F-DECOVF, arithmetic trap, decimal overflow at PC=00000539, PSL=03C000A2
  %TRACE-F-TRACEBACK, symbolic stack dump follows
  module name     routine name                     line       rel PC    abs PC

  THIRD           THIRD                                      00000139  00000539
  ```

  FIXED BINARY division of two integers stays an integer, truncated
  toward zero: `7 / 2` of FIXED BINARY values is 3.
- **A scaled FIXED DECIMAL value can't meet FIXED BINARY** (8.2.2.3):
  `PRICE * COUNT`, PRICE FIXED DECIMAL(7,2) and COUNT FIXED BINARY(31),
  is the error `MIXEDSCALE`. Write `PRICE * DECIMAL(COUNT)`, or declare
  COUNT FIXED DECIMAL. An unscaled decimal value with a binary one is
  fine.
- **FLOAT's precision is the larger operand's**, a FIXED one counting
  its own precision: FIXED BINARY(31) + FLOAT BINARY(24) is FLOAT
  BINARY(31), D_floating (8.2.3), and a FIXED DECIMAL(6,4) argument of LOG
  makes it FLOAT DECIMAL(6), F_floating, as INTEREST's first FLOAT line
  shows. A constant counts too: `1E0 / N`, N FIXED BINARY(15), is FLOAT
  BINARY(15), F_floating, wherever it is stored.

### 6.5 Conversions

A value meeting another type, as an operand, a subscript, or the value
of an assignment, is converted (Appendix A):

- **To FIXED**, excess fractional digits are **truncated**, toward zero,
  with no condition: 2.99 given to FIXED DECIMAL(5) is 2, and -1.6875
  given to FIXED BINARY(31) is -1. A value too large for the target is
  FIXEDOVERFLOW: for FIXED DECIMAL, more integral digits than the
  precision has; for FIXED BINARY, a value too large for its byte, word,
  or longword (so FIXED BINARY(10), a word, holds 1000).
- **To FLOAT**, a value is **rounded** once to the target's format: 2²⁴+1
  in F_floating is 2²⁴+2. One too large is OVERFLOW; one too small is
  zero, or UNDERFLOW in a procedure with `OPTIONS(UNDERFLOW)`.
- An assignment converts its value straight to the target's type.

Where PL/I needs an integer (a subscript, an INITIAL list's iteration
factor, SKIP's count) a value that may not be one is truncated to FIXED
BINARY(31), with the warning `NOTINT`:

```text
$ PLI MIXED
%PLIG-E-MIXEDSCALE, * combines a scaled FIXED DECIMAL value with a FIXED BINARY one, which VAX-11 PL/I doesn't allow: convert the binary value with DECIMAL() first (8.2.2.3)
  at line 5 of DUA1:[WORK]MIXED.PLI;1
      PUT LIST(PRICE * COUNT);
                     ^
%PLIG-W-NOTINT, this FLOAT BINARY(53) value isn't an integer, and is converted to one here, its fraction dropped
  at line 7 of DUA1:[WORK]MIXED.PLI;1
      PUT SKIP LIST(TABLE(X * 20), 25 + 1/3);
                          ^
%PLIG-E-CONSTOVERFLOW, this constant expression's value, 25.333333333333333333333333333333, is too large for FIXED DECIMAL(31,30)
  at line 7 of DUA1:[WORK]MIXED.PLI;1
      PUT SKIP LIST(TABLE(X * 20), 25 + 1/3);
                                      ^
%PLIG-I-SUMMARY, Completed with 2 error(s), 1 warning(s), 0 informational message(s)
%DCL-E-PLIERRORS, 2 error(s) compiling DUA1:[WORK]MIXED.PLI;1; no object or MACRO file written
```

A DO loop's control variable may be of any arithmetic type, its start,
limit, and step converted as the rules say: `DO X = 0 TO 1 BY 0.25` with
X FIXED DECIMAL(3,2) runs five times.

### 6.6 Exponentiation

`x ** y` follows IBM's special cases (the VAX manual gives none):

- A FIXED x to a positive integer constant n, unsigned, is FIXED when
  the result has room, (p+1)·n-1 digits at most 31: it is computed as
  exact products, so with D FIXED DECIMAL(5,2), `D ** 3` is FIXED
  DECIMAL(17,6), every digit kept.
- Anything else is FLOAT. A FLOAT x to a FIXED integer y keeps x's type,
  by OTS$POWxJ; an integer y with a FIXED x makes x FLOAT, so `I ** J`
  of two FIXED BINARY(31) values is FLOAT BINARY(31), D_floating; and a
  y that isn't an integer makes both FLOAT, by OTS$POWxx.
- `**` is done right to left: `2 ** 3 ** 2` is 2⁹, 512; and before
  prefix minus: `-X ** 2` is -(X²).

`0 ** 0`, and 0 to a negative power, is an error MTHRTL signals
(MTH$_UNDEXP).

### 6.7 The arithmetic and conversion built-ins

| Function | Result |
|---|---|
| `ABS(x)` | x's magnitude, of x's type |
| `SIGN(x)` | -1, 0, or 1, FIXED BINARY(31) |
| `MAX(x,y)`, `MIN(x,y)` | the larger or smaller, of the derived type, FIXED (min(31, max(p₁-q₁, p₂-q₂)+q), q = max(q₁,q₂)) |
| `MOD(x,y)` | x - y·FLOOR(x/y), with y's sign: `MOD(-7,3)` is 2; `MOD(x,0)` is x |
| `FLOOR(x)`, `CEIL(x)`, `TRUNC(x)` | the integer below, above, or toward zero; a FIXED x gives FIXED (min(31, p-q+1)) |
| `ROUND(x,k)` | a scaled FIXED DECIMAL x rounded to k places, half away from zero: `ROUND(2.45,1)` is 2.5, `ROUND(-0.05,1)` is -0.1 |
| `ADD(x,y,p[,q])`, `MULTIPLY(x,y,p[,q])`, `DIVIDE(x,y,p[,q])` | the operation, its result of the derived base and scale with precision (p,q), q being 0 for FIXED when omitted and none for FLOAT |
| `BINARY(x[,p[,q]])` (or `BIN`), `DECIMAL(x[,p[,q]])` (or `DEC`) | x in the other base, FIXED or FLOAT as x is |
| `FIXED(x,p[,q])`, `FLOAT(x,p)` | x as FIXED or FLOAT of x's base |

p and q must be integer constants (a `%REPLACE` name will do;
`CONPREC`). ROUND takes only a scaled FIXED DECIMAL value or a picture
([section 6.10](#610-strings-bits-and-pictures)).

### 6.8 The mathematical built-ins

`ACOS`, `ASIN`, `ATAN`, `ATAND`, `ATANH`, `COS`, `COSD`, `COSH`, `EXP`,
`LOG`, `LOG10`, `LOG2`, `SIN`, `SIND`, `SINH`, `SQRT`, `TAN`, `TAND`, and
`TANH` are computed in floating point by MTHRTL, VMS's mathematics
library: the routine of the argument's format, `MTH$SQRT`, `MTH$DSQRT`,
`MTH$GSQRT`, or `MTH$HSQRT`. The functions ending in D work in degrees.
A FIXED argument is first made FLOAT of its own base and precision, so
`SQRT(N)` with N FIXED BINARY(31) is FLOAT BINARY(31), D_floating, and
`SQRT(2)` FLOAT DECIMAL(1). `ATAN(y,x)` and `ATAND(y,x)` are the angle
of the point (x,y), -π to π, in their arguments' derived FLOAT type:
`ATAND(-1E0,-1E0)` is -135. A function of constants is computed while
compiling, to the same bits the routine would give. An argument outside
a function's range is an error MTHRTL signals: `SQRT(-1E0)` is
MTH$_SQUROONEG.

### 6.9 When arithmetic fails

PL/I names four arithmetic conditions, each the VAX's trap or fault or
MTHRTL's error. An ON-unit can take each
([chapter 9](#9-conditions-and-on-units)); without one, VMS's catch-all
handler reports it and the program ends:

| Condition | When | VMS reports |
|---|---|---|
| FIXEDOVERFLOW | a FIXED result or conversion too large | `%SYSTEM-F-DECOVF` (decimal) or `%SYSTEM-F-INTOVF` (binary) |
| OVERFLOW | a FLOAT result too large for its format | `%SYSTEM-F-FLTOVF_F` |
| UNDERFLOW | a FLOAT result too small, only with `OPTIONS(UNDERFLOW)`; otherwise it is zero | `%SYSTEM-F-FLTUND_F` |
| ZERODIVIDE | a division by zero | `%SYSTEM-F-INTDIV`, `-FLTDIV` (decimal), or `-FLTDIV_F` |

The line a PUT LIST had begun is still written, as the image exits.

### 6.10 Strings, bits, and pictures

A CHARACTER(n) VARYING string has a current length, which follows each
assignment, a longer value cut to the maximum, and
LENGTH gives it. `||` joins two character strings; SUBSTR takes part of
one and, as a pseudovariable, stores into part of a variable, its length
unchanged:

```pli
DECLARE NAME CHARACTER(20) VARYING;
NAME = 'ISAK DINESEN';
SUBSTR(NAME, 4) = 'AC NEWTON';   /* NAME is 'ISAAC NEWTON', 12 long */
NAME = NAME || '!';              /* 13 long */
```

A SUBSTR whose constant position or length lies outside a string is an
error when compiling (SUBSTRRANGE, SUBSTRLENGTH); one the program
computes is not checked. `||` of anything but two character strings or
two bit strings is BADCONCAT.

**Bit strings.** `BIT(n)` is n bits, from 0 to 32767, BIT alone one bit.
A bit-string constant is written in apostrophes followed by `B`, or `B1`
to `B4` for two to four bits a character (`'EF8'B4` is
`'111011111000'B`), and may have a replication factor (`(3)'01'B`). A
bit string is stored with its first bit, the leftmost as PUT LIST writes
it, in the lowest bit of its lowest byte. An unaligned bit string takes
only the bits it needs: the elements of an array of them are packed one
after another, and a structure's unaligned members start at the next free
bit, so a structure of eight BIT(1) flags is a byte. `ALIGNED` puts a bit
string on a byte of its own, in whole bytes, which is quicker to reach.

```pli
DECLARE FLAGS(8) BIT(1) INITIAL((8)('0'B)),   /* one byte */
        MASK BIT(12) ALIGNED INITIAL('EF8'B4),
        1 STATUS,
          2 READY BIT(1),
          2 LEVEL BIT(3),
          2 NAME CHARACTER(8);
FLAGS(3) = '1'B;
STATUS.LEVEL = MASK;                          /* '111'B: cut on the right */
IF FLAGS(3) & ^STATUS.READY THEN ...
```

Assigning a bit string pads it with zeros on the right, or cuts it there,
to the target's length (8.4.2). `^` complements every bit; `&` and `|`
work bit by bit, the shorter operand padded with zeros on the right, and
give a string as long as the longer; `||` joins two bit strings.
Comparing two bit strings pads the shorter with zeros on the right and
compares them bit by bit from the left, the first difference deciding, a
1 above a 0: `'10'B = '1'B` is true. A comparison's value is BIT(1), and
may be stored and tested later. IF, DO WHILE, and the other tests take a
bit string of any length, true if any of its bits is 1. On two BIT(1)
operands `&` and `|` stop as soon as the result is known, as with
comparisons; on longer ones the value is computed first and then tested,
since `'10'B & '01'B` is false though each operand is true. SUBSTR and
LENGTH take bit strings too, and SUBSTR as a pseudovariable stores into
part of a bit string. PUT LIST writes a bit string in apostrophes followed
by B: `'1010'B`.

A bit string of 32 bits or fewer is worked on in a register, by the VAX's
bit-field instructions; a longer one by PLIGRTL's routines. A value
that isn't a bit string, where one is needed (a test of a number, `^` of
a character string), is converted to one and reported as
`%PLIG-W-NOTBIT`: a number tests true if its integral part isn't 0, a
character string of 0s and 1s if any is a 1.

**Strings and numbers.** A number given to a character string becomes
the characters PUT LIST would write for it, then padded with blanks or
cut, as any character value is (Appendix A):

- FIXED DECIMAL(p,q) is p+3 characters, the digits at the right, a point
  before the last q of them and at least one digit before the point, a
  minus sign just before the first digit: FIXED DECIMAL(7,5) 12.34567 is
  `  12.34567`, FIXED DECIMAL(6,6) -0.003344 is `-0.003344`.
- FIXED BINARY(p,q) is first made FIXED DECIMAL(1+⌈p/3.32⌉, ⌈q/3.32⌉),
  its extra fractional digits dropped: FIXED BINARY(15) -42 is
  `      -42`, FIXED BINARY(15,4) 1.6875 is `     1.68`.
- FLOAT is a sign or blank, one digit, a point, the rest of its decimal
  precision's digits, and an exponent: FLOAT DECIMAL(2) 25E25 is
  ` 2.5E+26`, FLOAT BINARY(24) -0.15625 is `-1.5625000E-01`.

A character string given to a number is read as an arithmetic constant:
blanks at either end, an optional sign, digits with at most one point,
and optionally `E`, a sign, and digits. A null or blank string is 0.
The value is exact until it is fitted to the target, truncated for FIXED
and rounded for FLOAT, so `' -1.5E1 '` given to FIXED DECIMAL(5,2) is
-15.00. Where a character string is an operand of an arithmetic operator
or built-in function, it is read as FIXED DECIMAL(31,0) (12.4.2), so
`S + 1` with S `'1.5'` is 2.

```pli
DECLARE C CHARACTER(12), S CHARACTER(4), F FIXED DECIMAL(5,2);
F = -5;
C = F;                      /* '   -5.00    ' */
S = CHARACTER(F, 4);        /* '   -' */
F = ' 3.14159';             /* 3.14 */
```

Each such conversion that a program writes without a conversion built-in
is reported, a warning, since it is easy to make by mistake (12.4.3):
`ASSIGNCVT` for an assignment, `INITCVT` for an INITIAL value, `NOTARITH`
for an operand. `CHARACTER(x)` and `CHARACTER(x, n)` convert without a
warning. A comparison of a number with a
string is an error, `BADCOMPARE` (12.2.2): convert one of them first. A
character constant that isn't a number is `CONSTCONV`, a warning, and the
conversion fails when the program runs.

```text
$ PLI PRICES
%PLIG-W-ASSIGNCVT, this CHARACTER(4) value is converted to FIXED DECIMAL(5,2) by the assignment
  at line 4 of DUA1:[WORK]PRICES.PLI;1
      PRICE = '12.5';
              ^
%PLIG-I-SUMMARY, Completed with 0 error(s), 1 warning(s), 0 informational message(s)
```

**Bits and the rest.** A number given to a bit string becomes the binary
digits of its absolute value's integral part, as many as its type has
room for: p-q bits for FIXED BINARY(p,q), ⌈3.32·(p-q)⌉ for FIXED
DECIMAL(p,q), p for FLOAT BINARY(p), ⌈3.32·p⌉ for FLOAT DECIMAL(p), at
most 31; the result is then padded with zeros or cut on the right, as
any bit string is. So `BIT(10)` given 1, FIXED DECIMAL(1), is
`'0001000000'B` (the manual's 8.4.4). A bit string given to a number is
the integer its bits spell, the first the most significant, FIXED
BINARY(31): `'1010'B` is 10, and a value of 2³¹ or more is
FIXEDOVERFLOW. A bit string given to a character string is a `0` or `1`
per bit; a character string given to a bit string must be nothing but
`0`s and `1`s. A bit string compared with a character string is
compared as characters. `BIT(x)` and `BIT(x, n)` convert without a
warning, as `CHARACTER` does, and `CHARACTER(b)` makes a bit string's
characters.

```pli
DECLARE FLAGS BIT(8), K FIXED BINARY(15), C CHARACTER(8);
K = 5;
FLAGS = BIT(K, 8);             /* '00000000'B: K's 15 bits, cut to 8 */
FLAGS = BIT(K) || '0'B;        /* '0000000000001010'B cut to '00000000'B */
FLAGS = '0'B || SUBSTR(BIT(K), 9);   /* '00000101'B */
C = FLAGS;                     /* '00000101' (ASSIGNCVT) */
K = FLAGS;                     /* 5 (ASSIGNCVT) */
```

A string that isn't a number, or a character other than 0 and 1 given to
a bit string, read when the program runs, is PL/I's ERROR condition, its
cause `PLI$_CNVERR` (ONCODE in an ERROR ON-unit); with no ON-unit, the
program stops with `%PLI-F-ERROR, PL/I ERROR condition` and `-PLI-I-CNVERR,
conversion error` ([9.6](#96-when-no-on-unit-takes-it-the-main-procedures-default)). A FIXED BINARY value with
more digits than its converted precision (a FIXED BINARY(3) variable
holding 100, which its byte can) has no room in its characters, and is
FIXEDOVERFLOW when converted to CHARACTER, though PUT LIST writes it in a
wider item.

**Pictures.** `PICTURE 'p'` (or `PIC`) declares a number kept as the
characters a picture edits it to (8.2.4). Its characters are
(each may be preceded by an iteration factor, `(5)9` for `99999`):

| Characters | Meaning |
|---|---|
| `9` | a digit, always shown |
| `Z` `*` | a digit, a leading zero shown as a blank (or an asterisk) |
| `Y` | a digit, every zero shown as a blank |
| `T` `I` `R` | a digit with the sign in it (`{` `A`–`I` for +0 to +9, `}` `J`–`R` for -0 to -9): T either sign, I only +, R only - |
| `V` | the assumed decimal point; no character |
| `.` `,` `/` `B` | inserted (B a blank), once a digit to their left is significant |
| `$` `+` `-` `S` | alone: a dollar, a + for 0 or more, a - for less, or either sign, before or after the digits; two or more: a drifting string, the symbol just left of the first significant digit |
| `CR` `DB` | two characters for a negative value, two blanks otherwise, in the case written |

The value a picture holds is FIXED DECIMAL(p,q): p its digit positions
(every `9 Z * Y T I R`, and all but the first character of a drifting
string), q those right of V. A value given a picture is converted to that
and then edited; a picture used as a number is its value, read back from
its characters; compared with a character string, joined by `||`, or given
to a character string, a picture is its characters. `VALID(x)` is `'1'B`
when x's characters are ones its picture can make. PUT LIST writes a
picture's characters.

```pli
DECLARE PRICE PICTURE '$$$,$$9V.99', CODE PICTURE '99T';
PRICE = 1234.5;                 /* ' $1,234.50' */
PRICE = 7;                      /* '     $7.00' */
CODE = -123;                    /* '12L' */
IF VALID(PRICE) THEN PUT LIST(PRICE, PRICE + 1);   /*      $7.00   8.00 */
```

A picture against the manual's rules (a `$` among the digits, Z right of
9, two V's, a digit left of a drifting string) is `%PLIG-E-BADPICTURE`,
naming the rule; one with two signs, `%PLIG-E-DUPSIGN`. A negative value
given a picture that can't show a sign is the ERROR condition, and so are
characters a picture couldn't have made when its value is needed, their
causes `PLI$_CVTPICERR` and `PLI$_CNVERR`.

**The string built-in functions** (19.2):

| Function | Value |
|---|---|
| `COLLATE()` | the 256 character codes in order, CHARACTER(256) |
| `HIGH(l)`, `LOW(l)` | l characters of code 255, or of code 0 |
| `COPY(s, n)` | n copies of s, a character or bit string |
| `INDEX(s, c)` | where c first stands in s, 0 if nowhere or either is null |
| `SEARCH(s, c)` | where s's first character that is in c stands, 0 if none |
| `VERIFY(s, c)` | where s's first character that isn't in c stands, 0 if every one is |
| `TRANSLATE(s, c, d)` | s, each character found in d replaced by c's at the same place (c padded with blanks); without d, d is `COLLATE()`, so every character past c's length becomes a blank |
| `TRIM(s)`, `TRIM(s, e, f)` | s without its leading and trailing blanks, or without e's characters on the left and f's on the right |
| `BOOL(x, y, z)` | for each pair of bits of x and y, z's first bit for (0,0), its second for (0,1), its third for (1,0), its fourth for (1,1): `'0110'B` is exclusive or |

```pli
S = 'HELLO WORLD';
K = INDEX(S, 'WOR');                   /* 7 */
K = VERIFY(S, 'HEL');                  /* 5, the O */
V = TRANSLATE(S, 'hel', 'HEL');        /* 'hellO WORlD' */
V = TRIM('  XY  ');                    /* 'XY' */
V = COPY('-=', N);                     /* N = 4: '-=-=-=-=' */
```

**Conversion and storage built-ins.** `BYTE(x)` is the character of code
x mod 128, and `RANK(c)` a one-character string's code, 0 to 255, FIXED
BINARY(15). `UNSPEC(r)` is the storage of a scalar variable or element as
a bit string, its lowest bit first, so FIXED BINARY(15) 2 is
`'0100000000000000'B`. `STRING(r)` is the characters (or bits) of a whole
array or structure whose parts are all fixed character strings and
pictures (or all unaligned bit strings), one after another. Both may be
assigned to, as pseudovariables: `UNSPEC(I) = '110'B` makes I 3, and

```pli
DECLARE 1 NAME, 2 FIRST CHARACTER(10), 2 MIDDLE CHARACTER(3), 2 LAST CHARACTER(10);
STRING(NAME) = 'FRANKLIN D. ROOSEVELT';    /* 'FRANKLIN D', '. R', 'OOSEVELT  ' */
```

`BINARY`, `DECIMAL`, `FIXED`, and `FLOAT` take strings too: a character
string counts as FIXED DECIMAL(31,0) and a bit string as FIXED
BINARY(31,0) in choosing the result's type, and is then converted
straight to it, so `DECIMAL('12.75', 5, 2)` is 12.75 and `FLOAT('0.1',
6)` is FLOAT DECIMAL(6), without a warning.

With constant arguments each is computed when compiling. A string whose
length is known only when the program runs, such as `COPY(s, n)` with a
computed n, `HIGH(n)`, or `CHARACTER(x, n)`, is made on the stack and
given back at the statement's end. It may be used in any statement's
expressions: an assignment, a GET or PUT, a CALL's arguments, a RETURN,
and the test of an IF, a WHEN, or a DO's WHILE or UNTIL, whose value is
found, and the room given back, before the branch. In a declaration's
extents or a DO's limits it is `NOTIMPL`.

**DATE and TIME** (19.2) read the clock when the program runs: `DATE()`
is the date as CHARACTER(6), `yymmdd`, and `TIME()` the time of day as
CHARACTER(8), `hhmmssxx`, `xx` the hundredths of a second. Each is
written with its empty argument list, or, declared `BUILTIN`, without
it. (The preprocessor's `DATE()` and `TIME()`, in
[section 4.4](#44-preprocessor-variables-and-expressions), are the
compilation's instead.)

```pli
DECLARE (DATE, TIME) BUILTIN;
PUT SKIP EDIT('Run on 20', SUBSTR(DATE, 1, 2), '-', SUBSTR(DATE, 3, 2),
    '-', SUBSTR(DATE, 5, 2), ' at ', SUBSTR(TIME, 1, 4)) (A);
```

### 6.11 Complex data

IBM's PL/I has complex numbers, and govax's takes them (a govax
extension, [chapter 19](#19-what-govax-pli-has-that-vax-11-pli-doesnt)).
**COMPLEX** (or **CPLX**) on any arithmetic declaration makes it complex,
two values of its type side by side in storage, the real part first;
**REAL**, the default, says it isn't:

```pli
DECLARE Z COMPLEX FLOAT BINARY(53),     /* two D_ (or G_) floating values */
        K CPLX FIXED BINARY(15),         /* two words */
        D COMPLEX FIXED DECIMAL(7,2),    /* two packed fields */
        A(10) COMPLEX FLOAT;             /* FLOAT BINARY(24): two F values each */
```

A complex variable takes twice its part's storage and the part's
alignment, as FORTRAN's COMPLEX does: a COMPLEX FLOAT BINARY(24) is a
COMPLEX*8, a COMPLEX FLOAT BINARY(53) a COMPLEX*16, a COMPLEX FLOAT
BINARY(113) under `/G_FLOAT` two H_floating octawords. COMPLEX alone is
COMPLEX FIXED BINARY(31), as FIXED alone completes. It may be an array's
element, a structure's member, BASED, CONTROLLED, STATIC with INITIAL, a
parameter, or a function's RETURNS; not VALUE, and not with PICTURE.

**Constants.** A number followed by I is an imaginary constant, its real
part 0: `27I`, `2.5I`, `3.968E10I`. A complex value with both parts is an
expression, `38+27I`, which the compiler folds to a constant.

**Arithmetic.** `+`, `-`, `*`, `/`, `**`, and prefix `-` take complex
operands, a real operand being complex with an imaginary part of 0. The
parts' base, scale, and precision are the real rules'
([section 6.4](#64-the-type-of-a-result)), so `Z * K` is COMPLEX FLOAT
BINARY(53). With y = (a, b) and z = (c, d):

| Operation | Value |
|---|---|
| `y + z`, `y - z` | (a + c, b + d), (a - c, b - d) |
| `y * z` | (ac - bd, bc + ad) |
| `y / z` | ((ac + bd) / (c² + d²), (bc - ad) / (c² + d²)) |

each part computed in the operands' types. A FIXED quotient is that
formula in FIXED, so its denominator can overflow where the quotient
wouldn't (FIXEDOVERFLOW); a FLOAT one is MTHRTL's OTS$DIVC (D: OTS$DIVCD_R3,
G: OTS$DIVCG_R3), which scales the denominator first. A FLOAT product is
the four products and two sums written in line, which is the value
OTS$MULCG_R3 computes, bit for bit. When one operand is real its zero
part drops out: `Z * 2` is (2a, 2b) and `Z / 2` (a/2, b/2).

`x ** n` of a complex FIXED x and a small unsigned integer constant n is
its products, FIXED; any other power is FLOAT: to an integer exponent by
OTS$POWCJ (OTS$POWCDJ_R3, OTS$POWCGJ_R3), to any other `EXP(y *
LOG(x))`, with IBM's rules for 0: `0 ** y` is 0 when y's real part is
above 0 and its imaginary part 0, and otherwise the ERROR condition
(MTH$_UNDEXP); any x but 0 to the power (0, 0) is 1.

**Comparison** of complex values is `=` and `^=` only: equal when both
parts are. `<` and the rest are an error, as are a complex DO control
variable, subscript, or other integer (`%PLIG-E-COMPLEXUSE`).

**Built-ins.**

| Built-in | Value |
|---|---|
| `COMPLEX(x, y)`, `CPLX` | x + y·i, x and y real, of their common base and scale |
| `REAL(x)`, `IMAG(x)` | x's real or imaginary part, real; a real x's are x and 0 |
| `REAL(z) = v`, `IMAG(z) = v` | as pseudovariables: one part of a complex variable assigned |
| `CONJG(x)` | x with its imaginary part's sign reversed |
| `ABS(x)` | the modulus, real; a complex FIXED x's computed in FLOAT and truncated to FIXED(p+1,q) |
| `SQRT`, `EXP`, `LOG`, `SIN`, `COS` | MTHRTL's MTH$CSQRT and its kind; the principal values (`LOG`'s imaginary part from -π to π, `SQRT`'s real part not negative) |
| `TAN`, `SINH`, `COSH`, `TANH`, `ATAN`, `ATANH` | written from real functions: `TAN(a,b)` is `(SIN 2a, SINH 2b) / (COS 2a + COSH 2b)`, `ATANH(z)` `LOG((1+z)/(1-z))/2`, `ATAN(z)` `-i·ATANH(i·z)` |

A complex FIXED argument of a mathematical built-in is made FLOAT first.
Any other built-in, and ATAN with two arguments, takes real values only.
MTHRTL has no H_floating complex routines; PLIGRTL has its own
(PLIG$DIVCH, PLIG$CHSQRT, ...), composed from MTHRTL's H_floating
functions, each within a few units of H's last place.

**Conversions.** A complex value given a real target is its real part;
a real value given a complex target is its real part, the imaginary part
0; a BIT or PICTURE target takes the real part. To CHARACTER, a complex
value is the real part's characters as a real value's
([section 6.5](#65-conversions)), then the imaginary part's, always
signed, then I, no blanks between, right-justified in twice the real
part's width and one: FIXED DECIMAL(2,1) 1.2+0.3I is `'   1.2+0.3I'`,
FLOAT DECIMAL(5) 17.3+1.5I `' 1.7300E+01+1.5000E+00I'`. From CHARACTER,
the string is read as a complex value: a real number, an imaginary one
(ending in I), or both, the imaginary part's sign right after the real
part with no blank between (`'2.5-1.25I'`, `'-6I'`, `'42'`); a real
target given such a string takes its real part.

**Input and output.** PUT LIST and PUT DATA write a complex value's
characters as above; GET LIST and GET DATA read them. EDIT gives a
complex item's real part and imaginary part to the next two data format
items, which IBM's **C** item names: `C(F(8,3))` uses `F(8,3)` for both,
`C(F(7,2), E(12,4))` one for each. Only F, E, and P items may be in a C
item. PUT EDIT writes no I, and an imaginary part's sign only if it is
negative; write the I as an item of its own if you want it:

```pli
PUT SKIP LIST(Z);                          /*  1.5000E+00+2.0000E+00I */
PUT SKIP EDIT(Z, 'I') (C(F(8,3)), A);      /*    1.500   2.000I       */
GET STRING('2.5-1.25I 7I') LIST(Z, W);
```

**Debugging.** EXAMINE shows a complex variable in the same form, its
parts as its part's type shows them (`K: 7-3I`); DEPOSIT takes
`a+bI`, `bI`, or `a` ([section 16.5](#165-debugging)).

## 7. Control flow and procedures

This chapter is PL/I's statements that choose and repeat, its blocks and
procedures, and calls to procedures in other languages.

### 7.1 DO groups

A DO group is statements between `DO` and `END`, run as the DO says
(14.1):

| DO | Runs the group |
|---|---|
| `DO;` | once |
| `DO WHILE (t);` | while t is true, tested before each pass |
| `DO UNTIL (u);` | until u is true, tested after each pass, so at least once |
| `DO WHILE (t) UNTIL (u);` | both |
| `DO v = s TO e BY b;` | for v from s, stepped by b while it hasn't passed e (b 1 if not given; e and b evaluated once, before the first pass) |
| `DO v = s BY b;` | for ever, v stepped each time |
| `DO v = s;` | once, with v set to s |
| `DO v = s REPEAT (r);` | with v set to s, then to r before each later pass, for ever unless WHILE or UNTIL ends it |

A test is true if any bit of its value is 1. A controlled DO may add
`WHILE (t)`, tested after v is set and before each pass, and `UNTIL (u)`,
tested after each pass and before v is stepped, so

```pli
DO I = 1 TO 10 UNTIL (I = 3);  END;     /* I is 3 after it, not 4 */
DO I = 1 TO 10 WHILE (I*I < 30);  END;  /* I is 6 after it */
```

A controlled DO may also list several specifications, run one after
another with the one group (an extension VAX-11 PL/I's manual doesn't
show; IBM's PL/I has it):

```pli
DO I = 1 TO 3, 10 TO 12, 20;   /* I is 1, 2, 3, 10, 11, 12, 20 */
```

The control variable may be of any arithmetic type, or with REPEAT of any
type a value can be assigned to, and may be an array element, whose
subscripts are evaluated each time it is used.

`LEAVE;` goes to the statement after the END of the innermost DO group
around it, and `LEAVE label;` to the one after the END of the DO group
with that label, which must be around the LEAVE in the same block
(`%PLIG-E-BADLEAVE` otherwise):

```pli
OUTER: DO I = 1 TO 5;
           DO J = 1 TO 5;
               IF J > I THEN LEAVE;          /* to the next I */
               IF I*J > 6 THEN LEAVE OUTER;  /* out of both */
           END;
       END;
```

### 7.2 SELECT

A SELECT group runs the action of its first WHEN clause with a true test
(14.5):

```pli
SELECT;
    WHEN (I = 1)         PUT LIST('one');
    WHEN (I = 2, I = 3)  PUT LIST('two or three');   /* either */
    WHEN (MOD(I,2) = 0)  DO;
                             PUT LIST('even');
                         END;
    OTHERWISE            PUT LIST('other');
END;
```

A WHEN's tests are tried in order, and no more of them once one is true.
With no WHEN true, OTHERWISE's action runs; with no OTHERWISE that is
PL/I's ERROR condition, its cause `PLI$_NOSELECT`: with no ON-unit, the
program stops with `%PLI-F-ERROR, PL/I ERROR condition` and
`-PLI-F-NOSELECT, no WHEN clause of a SELECT was true, and it has no
OTHERWISE`. `OTHERWISE;` does nothing. VAX-11 PL/I's SELECT takes no
expression of its own; IBM's `SELECT (X);` is one of govax's extensions
([chapter 19](#19-what-govax-pli-has-that-vax-11-pli-doesnt)).

### 7.3 GOTO and labels

A label is a name and a colon before a statement; `GOTO name` goes there
(14.6). A label may have one constant subscript, `CASE(1):`, which makes
the name a label array; `GOTO CASE(I)` goes to the element I chooses when
the program runs (an element that labels no statement is ERROR):

```pli
DO I = 1 TO 3;
    GOTO CASE(I);
CASE(1):  ...;  GOTO NEXT;
CASE(2):  ...;  GOTO NEXT;
CASE(3):  ...;
NEXT:     ;
END;
```

A LABEL variable holds a label value, a statement and the block
activation it is in: it is given a label (`L = HERE;`), gone to (`GOTO
L;`), and compared with `=` and `^=`, equal when it is the same statement
in the same activation. `DECLARE PROCESS(5) LABEL;` is an array of them.
An element of a label array is a label value too, chosen when the program
runs if its subscript is computed: `L = CASE(I);` (ERROR if no statement
has that subscript).

A GOTO may go to a label of any block around the one it is in, and a
LABEL value may hold one: a *non-local GOTO*, which ends every activation
between the GOTO's and the label's, as if each had returned, and goes on
at the label in its activation ([9.5](#95-leaving-by-goto)). An element of
an outer block's label array may be gone to, or taken as a value, by a
computed subscript too.

### 7.4 Begin blocks

`BEGIN; ... END;` is a block where it stands: its statements run there,
and the variables it declares are its own, made when it starts and gone
when it ends (14.2). A name it declares hides the same name outside it;
any other name is the enclosing block's, however deep the nesting:

```pli
DECLARE (I, N) FIXED BINARY(31);
BEGIN;
    DECLARE I FIXED BINARY(31), T CHARACTER(5);   /* a new I */
    I = 10;
    N = N + I;                                    /* the outer N */
END;
```

A begin block in a loop starts afresh each time, its AUTOMATIC variables
given their INITIAL values again. `RETURN` in a begin block returns from
the procedure the block is in, not only from the block (13.1.6). A GOTO
out of a begin block, to a label outside it, ends the block, its
AUTOMATIC storage given back.

### 7.5 Internal procedures

A procedure written inside another is an internal procedure, run by
`CALL name;` from the block it is in or any block inside that one (13.1).
It is skipped where it stands. Like a begin block, it sees the variables
of the blocks around it, however deep, and its own AUTOMATIC variables
are made afresh at each call, so every procedure may call itself:

```pli
LEVEL = 0;
CALL DEPTH;

DEPTH: PROCEDURE;
    DECLARE MINE FIXED BINARY(31);   /* each call has its own */
    MINE = LEVEL;
    LEVEL = LEVEL + 1;
    IF LEVEL < 4 THEN CALL DEPTH;
    PUT LIST(MINE);                  /* 3, 2, 1, 0 */
END DEPTH;
```

`RETURN;` or the procedure's END goes back to the statement after the
CALL. (VAX-11 PL/I's RECURSIVE option says what every procedure may do
anyway; govax reads and ignores it.) A procedure with RETURNS is a
function instead ([section 7.7](#77-functions)); other entry points and
external procedures are [section 7.8](#78-entry-points-entry-values-and-external-procedures)'s.

### 7.6 Parameters and arguments

A procedure's parameters are named in its PROCEDURE statement and
declared in it; a CALL gives one argument for each (13.1.8):

```pli
CALL TWICE(I);

TWICE: PROCEDURE(N);
    DECLARE N FIXED BINARY(31);
    N = N * 2;               /* I is doubled */
END TWICE;
```

An argument that is a variable of exactly its parameter's type is passed
**by reference**: the parameter is that variable, and changing it changes
the variable. Anything else is passed as a **dummy argument**, a copy
converted to the parameter's type, which the procedure may change without
the caller seeing it: a constant, an expression, or a variable of another
type. For a variable, PLI warns that this happened
(`%PLIG-W-DUMMYARG`); writing it in parentheses of its own, `CALL
TWICE((I))`, says the copy is meant, and there is no warning. An array or
a structure must have its parameter's shape (`%PLIG-E-TOPOLOGY`) and is
always passed by reference. The number of arguments must be the number of
parameters (`%PLIG-E-ARGCOUNT`, `%PLIG-E-EMPTYARG`).

A `CHARACTER(*)` parameter takes a character string of any length, which
`LENGTH` tells; assigning to it pads or cuts to that length. An AUTOMATIC
`CHARACTER(n)` whose n is an expression, a parameter for instance, gets
its length when its block starts:

```pli
SHOUT: PROCEDURE(T);
    DECLARE T CHARACTER(*), COPY CHARACTER(LENGTH(T));
    ...
```

An array parameter with `*` bounds, `X(*)` or `M(*,*)`, takes an array
of any bounds with its number of dimensions and its elements' type.
`DIMENSION` (`DIM`), `LBOUND`, and `HBOUND` tell its bounds, and its
elements are used as any array's:

```pli
SQUARES: PROCEDURE(ARRAY);
    DECLARE ARRAY(*) FIXED BINARY(31), I FIXED BINARY(31);
    DO I = LBOUND(ARRAY, 1) TO HBOUND(ARRAY, 1);
        ARRAY(I) = I * I;
    END;
END SQUARES;
```

The array comes with a class A descriptor (the VAX calling standard's
array descriptor), which the caller makes, so a FORTRAN routine may pass
one with `%DESCR(A)` and MACRO one built by hand (with its coefficients
and bounds); a FORTRAN array, stored by columns, says so in its
descriptor, and `M(I,J)` is still FORTRAN's `A(I,J)`. Passed on, to
another such parameter, the descriptor goes as it came; to an ANY
parameter, the array goes by reference, its first element's address, as
a FORTRAN routine wants it (the User's Guide's FTNARRAY passes `X` and
`DIM(X,1)` to FORTRAN's SUM). The array may be used whole, as an array
of computed bounds is (5.4): given a scalar, assigned to or from another
array, read and written by GET and PUT, and passed on by `DESCRIPTOR`.
Its elements are taken in PL/I's row-major order whatever order its
caller stored them in, so `PUT LIST(M)` of FORTRAN's `IA(2:3,4)` writes
`IA(2,1)`, `IA(2,2)`, ... and then the row of 3.

`X(*) CHARACTER(*)` takes an array of fixed character strings of any
length, each element's length the descriptor's `DSC$W_LENGTH`: an array
of CHARACTER(5), or of CHARACTER(N) with N computed (5.4), or one passed
on. `LENGTH(X(1))` tells it. Not yet accepted: arrays of unaligned bit
strings, of VARYING strings, or of `BIT(*)` with `*` bounds.

An array of unaligned bit strings (packed, as a BIT array is unless
ALIGNED) given to a parameter `X(*) BIT(n) ALIGNED` is copied to an
aligned array, a dummy argument: what the procedure changes, the
caller doesn't see.

An array of structures may have `*` bounds too, its members' bounds and
places taken from the argument's descriptor, whose element is the whole
structure; the argument must have the structure's shape. (The members
of a structure parameter that isn't an array may have `*` extents and
bounds of their own, below.)

```pli
TOTAL: PROCEDURE(Z) RETURNS(FLOAT BINARY(53));
    DECLARE 1 Z(*, *), 2 RE FLOAT BINARY(53), 2 IM FLOAT BINARY(53);
    DECLARE (I, J) FIXED BINARY(31), T FLOAT BINARY(53);
    T = 0;
    DO J = 1 TO HBOUND(Z, 2);
        DO I = 1 TO HBOUND(Z, 1);
            T = T + Z(I, J).RE;
        END;
    END;
    RETURN(T);
END TOTAL;
```

`1 Z(*, *) LIKE CNUM` says the same with a template's members, and an
array of structures made in a begin block once its bounds are known
(`DECLARE 1 W(N, N) LIKE CNUM;`) may be passed to it.

A `CHARACTER(*) VARYING` parameter takes a VARYING string of any
maximum by reference, its maximum the argument's, so assigning to it
cuts what doesn't fit and changes the caller's variable; `SIZE` is its
length word and that maximum. Any other character value, a fixed string
or an expression, is passed as a VARYING dummy whose maximum is its own
length (a fixed string variable with `%PLIG-W-DUMMYARG`). The string
comes with a class VS descriptor, which a MACRO routine can build.

A `BIT(*)` parameter takes a bit string of any length by reference,
wherever in a byte it starts: a structure's member or a packed array's
element as well as a bit-string variable, by a class UBS descriptor
(length in bits and first bit). Assigning to it pads or cuts to that
length and changes the argument in place, its neighbors untouched; any
other bit-string value is passed as a dummy.

A **structure parameter** is declared as any structure, with its level
numbers, or LIKE a structure the procedure can see, often a BASED one
declared only to describe it (LIKE needs the level number, as anywhere):

```pli
V_ADD: PROCEDURE(X, Y, R);
    DECLARE 1 VALUE BASED,
              2 RE FLOAT BINARY(53),
              2 IM FLOAT BINARY(53);
    DECLARE 1 X LIKE VALUE, 1 Y LIKE VALUE, 1 R LIKE VALUE;
    R.RE = X.RE + Y.RE;
    R.IM = X.IM + Y.IM;
END V_ADD;
```

Its argument must be a structure of the same shape: the same levels,
and members of the same types and sizes in the same order. The level
numbers need only nest the same way, and the names don't matter, so a
minor structure, `BOOK.REC`, may be the argument of a level-1
parameter. Since a function returns only a scalar, a procedure that
makes a structure takes it as a parameter, and the caller passes the
variable to fill: `CALL V_ADD(A, B, C)`, or `CALL V_ADD(A, A, A)`.

A structure parameter's members may have `*` extents and bounds: a
`CHARACTER(*)` or `AREA(*)` member takes its argument's member's length,
and a member array with `*` bounds its bounds, so one procedure takes
structures whose sizes differ. The argument must have the parameter's
shape, a `*` member matched by one of its kind of any size, and may be
a structure whose members' extents are computed (5.5), or such a
parameter itself, passed on:

```pli
SHOWX: PROCEDURE(E);
    DECLARE 1 E, 2 K FIXED BINARY(31), 2 V(*) FIXED BINARY(15), 2 W CHARACTER(*);
    PUT SKIP EDIT(E.K, LBOUND(E.V, 1), E.V) (F(4));
    PUT EDIT(' ', E.W, '|') (A);
END SHOWX;
```

with `DECLARE SHOWX ENTRY(1, 2 FIXED BINARY(31), 2 (*) FIXED
BINARY(15), 2 CHARACTER(*));` where it is called. The parameter is laid
out over its argument when the procedure starts, and used as a
structure whose extents are computed then (5.5). The extents come in a
*dope vector* whose address is the argument: the structure's address,
then each `*` member's length, or each of its dimensions' lower and
upper bounds, a longword each, in the order declared. VAX-11 PL/I's own
dope vector isn't described in its manuals; this one is govax's, so a
MACRO routine can call such a procedure. Not yet accepted: `*` members
in an array of structures parameter, and `BIT(*)` and `CHARACTER(*)
VARYING` members.

### 7.7 Functions

A procedure with the RETURNS option is a function: it is used in an
expression, by a function reference, and each RETURN statement in it
gives back a value, converted to the RETURNS type (13.1.5–13.1.7):

```pli
PUT LIST(FACT(10));                    /*  3628800 */

FACT: PROCEDURE(N) RETURNS(FIXED BINARY(31));
    DECLARE N FIXED BINARY(31);
    IF N <= 1 THEN RETURN(1);
    RETURN(N * FACT(N - 1));
END FACT;
```

A function is invoked only by a reference, always with parentheses,
`F()` when it has no parameters; one named in a CALL is
`%PLIG-E-NOTSUBROUT`, and a procedure without RETURNS used in an
expression is `%PLIG-E-SUBROUT`. Every RETURN in a function needs a value
(`%PLIG-E-NORETVAL`), and none in a subroutine may have one
(`%PLIG-E-RETVAL`). A value of another kind than the RETURNS type, a
number returned as CHARACTER for instance, is converted with a warning
(`%PLIG-W-RETVALCVT`), as an assignment's would be; one that can't be
converted, a LABEL value for a number, is `%PLIG-E-BADRETVAL`. A RETURN
in a begin block inside a function returns from the function, with its
value. A function that reaches its END without a RETURN is the ERROR
condition, its cause `PLI$_INCRETURN`:

```
%PLI-F-ERROR, PL/I ERROR condition
-PLI-F-INCRETURN, a function ended without returning a value
```

RETURNS takes one scalar type of any kind: an arithmetic type, a
character or bit string, a PICTURE, or LABEL (`%PLIG-E-RETLENGTH` for an
array, a structure, or an AREA; `%PLIG-E-RETANY` for ANY). Its only `*`
extent is `RETURNS(CHARACTER(*))`, a string whose length the function's
RETURN decides (`%PLIG-E-RETSTAR` for any other):

```pli
S = REPEAT('ab', 3);                   /* 'ababab' */

REPEAT: PROCEDURE(T, N) RETURNS(CHARACTER(*));
    DECLARE T CHARACTER(*), N FIXED BINARY(31);
    RETURN(COPY(T, N));
END REPEAT;
```

A reference to a `CHARACTER(*)` function may stand in an expression, a
comparison, an IF's or a WHEN's or a DO WHILE's test, or as an
argument, as the string built-ins whose lengths are computed may; not
yet in a declaration's extents or a DO's limits (`%PLIG-E-NOTIMPL`).

A function's value comes back as the VAX calling standard has it: a
FIXED BINARY, F, D, or G FLOAT, ALIGNED BIT(n) of 32 bits or fewer, or
LABEL value in R0 (and R1, for eight bytes); any other through a hidden
first argument, the address of a place the caller makes for it (a class
VS descriptor of it, for CHARACTER VARYING); and `RETURNS(CHARACTER(*))`'s
through an empty class D descriptor, which the function fills with
LIBRTL's STR$COPY_DX and the caller gives back with STR$FREE1_DX once it
has the string. A function's value can be a power's base: `F(X)**3` calls
F once.

The main procedure may have RETURNS too, of a type returned in R0: its
RETURN's value is the image's exit status, which DCL's `$STATUS` shows.

```pli
FUNCS: PROCEDURE OPTIONS(MAIN) RETURNS(FIXED BINARY(31));
    ...
    RETURN(268435459);                 /* $STATUS == "%X10000003" */
```

### 7.8 Entry points, entry values, and external procedures

A procedure may be entered at an ENTRY statement as well as at its
PROCEDURE statement (13.1.3). Each entry point has its own parameters,
declared in the procedure like the PROCEDURE statement's, and is called
by its label. Entered there, the procedure starts as it would at its
top, with its AUTOMATIC variables made afresh, and goes on at the
statement after the ENTRY; reached in sequence, an ENTRY statement does
nothing:

```pli
CALL ADD(5);                    /* TOTAL + 5 */
CALL SUB(2);                    /* TOTAL - 2 */

ADD: PROCEDURE(N);
    DECLARE (N, M) FIXED BINARY(31);
    M = N;
    GOTO COMMON;
SUB: ENTRY(K);
    DECLARE K FIXED BINARY(31);
    M = -K;
COMMON:
    TOTAL = TOTAL + M;
END ADD;
```

A parameter that isn't on the entry point a call came in by has no
argument, and using it is undefined. An ENTRY statement can't stand in a
begin block or a DO group that repeats (`%PLIG-E-ENTRYPLACE`). A
function's entry points return its own RETURNS type; in a function whose
value comes back in R0 (a FIXED BINARY, a FLOAT, a POINTER, an OFFSET,
...), an entry point may instead be a subroutine, with no RETURNS, its
RETURN statements without a value, as the User's Guide's Sample Program
18-1's INITIALIZE_AREA and FREE_IN_AREA are. An entry point returning
another type is not yet accepted.

**Entry values.** An ENTRY variable holds an entry point (13.2.1). It is
given one by naming the entry with no argument list, and is called as the
entry would be, with the arguments its declaration's descriptors give;
with RETURNS, it is a function:

```pli
DECLARE E ENTRY(FIXED BINARY(31)) VARIABLE,
        F ENTRY(FIXED BINARY(31)) RETURNS(FIXED BINARY(31)) VARIABLE;
E = SUB;
CALL E(1);
F = SQUARE;
PUT LIST(F(7));
IF E = SUB THEN ...
```

An entry value carries the activation it was taken in: an internal
procedure called through it sees that activation's variables, even when
the call comes from somewhere else. A parameter declared ENTRY is an
entry variable, its argument an entry constant or another variable, so
a procedure may be passed to another and called there. Entry values may
be compared only with `=` and `^=`, and given only to ENTRY variables
(`%PLIG-E-ENTRYUSE`); nor can PUT write one (`%PLIG-E-NOTOUTPUT`).

An **array of ENTRY variables** is a table of routines. An element's
first parenthesized list is its subscripts, and a second, its arguments:
`CALL E(I)` calls element I with none, `CALL E(I)(X)` passes it X, and a
function element is invoked as `F(I)()` or `F(I)(X, Y)`. `F(I)` alone
is the element's entry value, as `F` alone is a scalar variable's:

```pli
DECLARE OP(3) ENTRY(FIXED BINARY(31), FIXED BINARY(31))
            RETURNS(FIXED BINARY(31)) VARIABLE;
OP(1) = ADD; OP(2) = SUB; OP(3) = MUL;
PUT LIST(OP(K)(7, 3));
```

A structure's ENTRY VARIABLE member is called by its qualified name,
`CALL S.E(X)`. In an array of structures, a parenthesized list that the
member's subscripts still need is its subscripts: `CALL T(2).G` and
`CALL T.G(2)` call the same element.

**External procedures.** A compilation may hold several external
procedures, at most one of them OPTIONS(MAIN). Another procedure, in the
same compilation or another, is declared with ENTRY, its parameters'
descriptors, and its RETURNS (13.2), and called by its name; its ENTRY
statements' labels are entry points of their own, declared the same way:

```pli
DECLARE SCALE ENTRY(FIXED BINARY(31), FIXED BINARY(31)) RETURNS(FIXED BINARY(31)),
        (SHOW, LOUD) ENTRY(CHARACTER(*));
PUT LIST(SCALE(6, 7));
CALL LOUD('x');
...
END ENTRIES;

SCALE: PROCEDURE(A, B) RETURNS(FIXED BINARY(31));
    ...
```

A structure parameter's descriptor is a level-1 descriptor, with no
type, followed by one for each member, each with its level number and
attributes but no name (13.1.8.1); the next descriptor at level 1, or
one with no level number, starts the next parameter. Its dimensions go
after its level number, so `1 (4),` describes an array of four
structures, and `1 (*),` an array of structures of any bound, passed with
its descriptor:

```pli
DECLARE V_ADD ENTRY(1, 2 FLOAT BINARY(53), 2 FLOAT BINARY(53),
                    1, 2 FLOAT BINARY(53), 2 FLOAT BINARY(53),
                    1, 2 FLOAT BINARY(53), 2 FLOAT BINARY(53)),
        FILL ENTRY(FIXED BINARY(31),
                   1, 2 FIXED BINARY(31),
                      2 CHARACTER(12) VARYING,
                      2, 3 FIXED BINARY(15), 3 (3) FIXED BINARY(31),
                   CHARACTER(*)),
        V_SUM ENTRY(1 (4), 2 FLOAT BINARY(53), 2 FLOAT BINARY(53),
                    1, 2 FLOAT BINARY(53), 2 FLOAT BINARY(53));
```

A call is held to the descriptors as a call of an internal procedure is
held to its parameters: the argument must have the same shape
(`%PLIG-E-TOPOLOGY`), and goes by reference. The same descriptors serve
an ENTRY variable or an ENTRY parameter. A descriptor that starts with a
level number above 1 is an error (`%PLIG-E-DESCLEVEL`); a structure
can't be given VALUE (`%PLIG-E-STRUCTATTR`); and a level-1 descriptor
with no members after it describes a scalar, as a level-1 name with no
members declares one. Nothing checks that the descriptors agree with the
procedure in the other compilation: as with any external procedure,
that is the program's to keep, and an include file of the ENTRY
declarations, beside the procedures, is the usual way. A descriptor
can't say LIKE (the 1983 manual allows it only in a declaration); a
preprocessor variable holding the descriptors' text saves writing them
out each time.

### 7.9 Calling procedures in other languages

A procedure written in MACRO, FORTRAN, or any other language, or a VMS
routine, is declared ENTRY like any external procedure, with descriptors
that say how each argument goes (13.2.2):

- **By reference**, the default: the address of the argument (or of a
  dummy). **ANY** without a type takes any variable by reference, whatever
  its type: an array or a structure, for instance. A bit-string variable
  must be ALIGNED (`%PLIG-E-BADANYARG`). A constant or an expression is a
  dummy: FIXED BINARY(31) for a FIXED BINARY or FIXED DECIMAL(p,0) value,
  BIT ALIGNED for a bit string, a fixed string of its length for a VARYING
  one, else its own type.
- **By immediate value**, `VALUE`: the argument converted to the
  descriptor's type, which must fit in a longword: FIXED BINARY(31),
  BIT(32) ALIGNED, ENTRY, POINTER, or OFFSET (`%PLIG-E-VALUEDESC` for
  another). `ANY VALUE` takes FIXED BINARY or FIXED DECIMAL(p,0) values
  as FIXED BINARY(31), bit strings as BIT(32) ALIGNED, and ENTRY,
  POINTER, and OFFSET values, so `ADDR(BUFFER)` goes to `$QIO`'s P1 as
  an address; anything else is `%PLIG-E-BADANYARG`. An ENTRY value passed this way is its
  routine's address, which is what VMS and other languages call.
- **By descriptor**: a `CHARACTER(*)` parameter's argument, and, for an
  ANY parameter, an argument written `DESCRIPTOR(x)`: a class S
  descriptor for a CHARACTER value, class VS for a VARYING variable,
  class SD for a FIXED DECIMAL or FIXED BINARY one, class S for FLOAT,
  class UBS for a bit string, and class A for a whole array of scalars of
  any bounds (the descriptor a parameter with `*` bounds gets, 7.6).
  DESCRIPTOR can stand nowhere else (`%PLIG-E-DESCUSE`).

`OPTIONS(VARIABLE)` on the declaration lets a call give fewer arguments
than there are descriptors, or more, the last descriptor serving for each
extra one (`%PLIG-E-OPTVARIABLE` if there are none). It also lets an
argument be left out, nothing written between its commas or after the
last: a zero longword goes in its place, which a VMS service or LIB$
routine reads as the argument not given. So
`SYS$ASCTIM(, TEXT, WHEN, )` passes four arguments, the first and last
omitted, and `SYS$TRNLOG(NAME, LEN, RESULT,,,,)` seven. Leaving one out
of a call of anything else is an error (`%PLIG-E-OMITTEDARG`), as is an
empty argument of a built-in or a subscript (`%PLIG-E-OMITTED`). A function's value
comes back as section 7.7 says, a FORTRAN INTEGER or REAL function's in
R0:

```pli
DECLARE SUMLONGS ENTRY(FIXED BINARY(31) VALUE, ANY) RETURNS(FIXED BINARY(31)),
        DESCINFO ENTRY(ANY) RETURNS(FIXED BINARY(31)),
        AVG ENTRY(ANY, FIXED BINARY(31)) RETURNS(FLOAT BINARY(24)),
        FCALL ENTRY(ENTRY VALUE, FIXED BINARY(31));
DECLARE A(5) FIXED BINARY(31), R(4) FLOAT BINARY(24), S CHARACTER(7);

PUT LIST(SUMLONGS(5, A), AVG(R, 4));   /* MACRO, then FORTRAN */
PUT LIST(DESCINFO(DESCRIPTOR(S)));
CALL FCALL(SHOW, 41);                   /* FORTRAN calls SHOW back */
```

A procedure another language calls back is best an external one. An
internal procedure may be passed by value only if it uses nothing of the
blocks around it, since the routine it is passed to can't give it the
static link it would need to reach them (`%PLIG-E-NOLINK`).

## 8. Based data, areas, and pointers

PL/I's pointers and the storage classes beyond AUTOMATIC and STATIC
(chapter 5 has those, and EXTERNAL, GLOBALDEF, GLOBALREF, READONLY, and
VALUE).

### 8.1 Pointers and based variables

A POINTER holds an address (9.5.1.1). ADDR(x) gives a variable's, and
NULL() the null pointer, which points at nothing; pointers are assigned
and compared with `=` and `^=`, and nothing else (`%PLIG-E-POINTERUSE`).
A function may return one, and a parameter may be one.

A BASED variable has no storage of its own: it describes storage a
pointer locates (9.5). Its declaration may name the pointer, which is
then read at each reference; any reference may name another with `->`:

```pli
DECLARE P POINTER, I FIXED BINARY(31),
        J FIXED BINARY(31) BASED(P),          /* J is wherever P points */
        S CHARACTER(5) BASED,                 /* S needs a qualifier */
        T CHARACTER(5);

P = ADDR(I);
J = J + 1;                                    /* I + 1 */
Q = ADDR(T);
Q->S = 'world';                               /* T = 'world' */
```

A based variable may be a scalar, an array, or a structure; `P->S.M(2)`
reaches a member's element of the structure at P, and `P->Q->X` the X at
the pointer Q found at P. A based variable with no pointer of its own
must be qualified (`%PLIG-E-LOCNEED`); a variable that isn't based can't
be (`%PLIG-E-NOLOCNEED`); the qualifier must be a pointer
(`%PLIG-E-NOTLOCATOR`). ADDR takes a variable that starts on a byte: not
a constant or an expression, a VALUE variable, an unconnected array, or
a bit string in the middle of a byte (`%PLIG-E-ADDRARG`).

As in VAX-11 PL/I, a based reference may describe its storage any way it
likes (9.5.7.3), so a FLOAT can be read as its bits:

```pli
DECLARE F FLOAT BINARY(24), H POINTER,
        1 BITS BASED(H), 2 FRAC1 BIT(7), 2 EXP BIT(8), 2 SIGN BIT(1), 2 FRAC2 BIT(16);
F = 1.5E0;
H = ADDR(F);
PUT LIST(EXP, SIGN);                          /* '10000001'B '0'B */
```

Nothing checks that a pointer is valid: a based reference through a null
or stale pointer reads or writes whatever is there, or ends the program
with an access violation.

### 8.2 ALLOCATE and FREE

`ALLOCATE X` gets new storage for a based variable and stores its
address in the pointer its declaration names; `ALLOCATE X SET(P)` in P
instead (9.5.3). `FREE X` gives back the storage at X's pointer, and
`FREE P->X` the storage at P (9.5.4):

```pli
DECLARE 1 NODE BASED(P), 2 KEY FIXED BINARY(31), 2 NEXT POINTER,
        (P, HEAD) POINTER;

HEAD = NULL();
DO I = 1 TO 5;
    ALLOCATE NODE;                  /* P is the new node */
    KEY = I * I;
    NEXT = HEAD;
    HEAD = P;
END;
...
FREE HEAD->NODE;
```

A based CHARACTER(N) whose N is an expression gets N characters at
ALLOCATE, and has N's current value as its length at each reference. The
target must be a based variable's own name (`%PLIG-E-NOTBASED`), and a
variable whose declaration names no pointer variable needs SET
(`%PLIG-E-ALLOCSET`). The locator set may be an OFFSET: the storage still
comes from the heap (VAX-11 PL/I has no `ALLOCATE ... IN`), and the
offset is given its address as an assignment gives an offset a pointer,
less the address of the offset's area ([section 8.3](#83-areas-and-offsets)),
so the offset finds it again from that area.

The storage comes from LIBRTL's LIB$GET_VM, each block with a hidden
header of 8 bytes before it holding its size, so FREE gives back what
ALLOCATE got whatever has changed since. Storage never freed is given
back when the image ends. An ALLOCATE that finds no storage is the ERROR
condition, its cause `PLI$_NOVIRMEM`; FREE of a null pointer too, its
cause govax's `GOVAX-I-FREENULL` (VMS's PLI facility has no message for
it):

```
%PLI-F-ERROR, PL/I ERROR condition
-GOVAX-I-FREENULL, FREE was given a null pointer
```

### 8.3 Areas and offsets

An `AREA(n)` is n bytes (to 500,000,000) that a program manages itself:
VAX-11 PL/I has no `ALLOCATE ... IN`, and leaves placing variables in an
area to the program (the User's Guide's 18.2). Its first longword is
reserved and must stay zero, and govax makes it zero whenever an area of
four bytes or more is made. An area may be assigned only an area of the
same extent, which copies it whole, and stands in no other expression
(`%PLIG-E-AREAASSIGN`, `%PLIG-E-AREAUSE`). `AREA` alone is 1,000 bytes;
a BASED area's extent may be an expression, evaluated at ALLOCATE, and
an AUTOMATIC one's, evaluated at block entry (an area of no more than
three bytes has no first longword to clear).

An `AREA(*)` parameter takes an area of any extent, which `SIZE(X)`
tells, by a descriptor laid out as the User's Manual's ALLOCATE_IN_AREA
reads it: the extent in its first word (`DSC$W_LENGTH`), then the
area's address. So a procedure may declare the descriptor itself, as
that sample does, and reach the area through a BASED `AREA(AREA_SIZE)`:

```pli
DECLARE 1 REQUEST_AREA,
          2 AREA_SIZE FIXED BINARY(15),    /* the descriptor's length */
          2 FILLER FIXED BINARY(15),
          2 AREA_POINTER POINTER,          /* the area's address */
        TARGET_AREA AREA(AREA_SIZE) BASED(AREA_POINTER);
```

The word holds an extent of at most 65,535 bytes: a larger area given
to an `AREA(*)` parameter is `%PLIG-E-AREADESC`. An `AREA(*)` parameter
is given only an area (`%PLIG-E-AREAASSIGN`), and, its extent being
known only when the program runs, is assigned no other area.

An `OFFSET(A)` holds a byte offset from area A's start, so it keeps its
meaning when the area is copied: the same offset finds the copy's data in
the copy. A based variable may be located by an offset, which then
stands for the pointer A's address plus it. The null offset is 0, which
is never a variable's offset since the first longword is reserved.

```pli
DECLARE A AREA(400),
        1 MAP BASED(H), 2 RESERVED FIXED BINARY(31), 2 COUNT FIXED BINARY(31),
          2 SLOT(49), 3 SKEY FIXED BINARY(31), 3 SLINK OFFSET(A),
        (O, HEAD) OFFSET(A),
        1 CELL BASED(O), 2 KEY FIXED BINARY(31), 2 LINK OFFSET(A),
        H POINTER;

H = ADDR(A);
COUNT = COUNT + 1;
O = OFFSET(ADDR(SLOT(COUNT)), A);   /* the next cell, as an offset */
KEY = 10;                           /* CELL at O */
LINK = HEAD;
HEAD = O;
```

`testdata/pli/arealloc.pli` is the User's Guide's Sample Program 18-1,
an allocator for an area (first fit on a free list of offsets, freed
blocks joined to their neighbors), as a whole example.

Pointers and offsets convert to each other by assignment, a pointer
given an offset variable's value by the offset's area, an offset
variable given a pointer by its own, and by the built-ins `OFFSET(p, a)`
and `POINTER(o, a)`; a null one stays null. A conversion with no area to
go by is `%PLIG-E-OFFSETAREA`. An offset assigned to an offset is copied
as it is, whatever areas they name. Offsets compare with `=` and `^=`,
with each other and with `NULL()`.

### 8.4 Controlled variables

A CONTROLLED variable has no storage until `ALLOCATE` makes a
generation of it; each ALLOCATE makes another, hiding the one before,
and `FREE` gives back the newest, uncovering the one before (9.6). A
reference is always to the newest, and `ALLOCATION(x)` says how many
there are, so a controlled variable is a stack:

```pli
DECLARE NEXT_MOVE CHARACTER(5) CONTROLLED;
DO D = 1 TO 4;
    ALLOCATE NEXT_MOVE;
    NEXT_MOVE = DIRECTIONS(D);
END;
DO WHILE (ALLOCATION(NEXT_MOVE) ^= 0);   /* West, South, East, North */
    PUT SKIP LIST('Go ' || TRIM(NEXT_MOVE));
    FREE NEXT_MOVE;
END;
```

A controlled variable's generations are the program's, not a block
activation's: a recursive procedure's ALLOCATEs pile up on one stack.
ALLOCATE takes no SET (`%PLIG-E-CTLSET`), and a controlled variable no
`->` qualifier. `ADDR(x)` is the newest generation's address, or null if
there is none, so a based variable can keep reaching a generation that
later ones hide. A CHARACTER(N) CONTROLLED gets N's value at each
ALLOCATE and keeps it with that generation, and so does an array whose
bounds are expressions: `DECLARE A(N, 2) FLOAT CONTROLLED` allocated
with N = 3 and then with N = 2 has two generations of different sizes,
the newest the one `A`, `HBOUND(A, 1)`, and `PUT LIST(A)` see, and
FREE uncovers the larger again. Using a controlled variable
(or freeing it) when it has no generation is the ERROR condition, its
cause govax's:

```
%PLI-F-ERROR, PL/I ERROR condition
-GOVAX-I-NOGENERATION, a CONTROLLED variable was used or freed with no generation allocated
```

### 8.5 Defined variables

A DEFINED variable has no storage of its own: it is another view of
another variable's, its base (9.7). The base reference, subscripts and
all, is evaluated at each reference, so a variable defined on `A(I)`
follows I; with POSITION, the view starts that many characters (or
bits) into the base:

```pli
DECLARE ZIP CHARACTER(20), ZONE CHARACTER(10) DEFINED(ZIP) POSITION(4),
        A(10) CHARACTER(5), B(5) CHARACTER(10) DEFINED(A),
        V(10) FIXED BINARY(31), S FIXED BINARY(31) DEFINED(V(I));

DO I = 1 TO 10;
    S = I * I;                     /* V(I) = I * I */
END;
```

The manual's rules: the two must have identical types, or both be
suitable for character string overlay defining (every part a fixed
character string or a picture, packed together), or both for bit string
overlay defining (every part an unaligned bit string); POSITION needs
the second or third (`%PLIG-E-DEFPOSITION`). As VAX-11 PL/I did (the
User's Guide's Sample Program 18-1 defines a FIXED BINARY(31) on an
OFFSET), govax also takes a variable that matches by none of them as a
view of its base's storage, warning (`%PLIG-W-DEFMATCH`) unless both are
scalars of four bytes or fewer. A defined variable can't reach past its
base's end (`%PLIG-E-DEFSIZE`), and its base must have storage of its
own, not be based, defined, controlled, or VALUE (`%PLIG-E-DEFBASE`).

A defined array's bounds may be expressions, evaluated, as the manual
says, at block activation, while its base is still found at each
reference: `DECLARE D(N, 0:M-1) FIXED BINARY(31) DEFINED(B)` views B as
N rows of M. It matches a base of its elements' type (or its
structure's shape, or of its kind of overlay defining), and, its size
not being known until its block starts, whether it fits in its base is
the program's to see to. A defined string's length must be a
constant.

A structure declared UNION (chapter 5) is the other way to see storage
two ways: its members share it.

### 8.6 REFER: self-defining structures

In a BASED structure, a member's extent written `e REFER(I)` is e when
the structure is allocated, stored then in I, an earlier member, and I's
value from then on (10.2.2.2), so each allocation carries its own
lengths:

```pli
DECLARE 1 S BASED(P),
          2 I FIXED BINARY(15),
          2 J FIXED BINARY(15),
          2 A CHARACTER(X * 2 + 2 REFER(I)),
          2 K FIXED BINARY(31),
          2 B CHARACTER(Y REFER(J));

X = 5;
Y = 10;
ALLOCATE S;                        /* I = 12, J = 10 */
A = 'ABCDEFGHIJKL';
```

The members after a REFER'd one move with its length, which govax reads
from its object at each reference; assigning the object changes the
structure's layout from then on. The element may not use the structure
itself, since it is evaluated before the storage exists. govax takes
REFER for a CHARACTER string or an AREA that is a member of a BASED
structure (no array of structures, no union), its object an earlier
FIXED BINARY scalar member (`%PLIG-E-REFERUSE`); a REFER'd bit string or
VARYING string is not yet accepted, nor is such a structure assigned or
written whole (`%PLIG-E-NOTIMPL`).

**REFER'd arrays.** A member array's upper bounds may be REFER'd too, so
a structure can say how many elements it has. Its elements may be
scalars or structures:

```pli
DECLARE 1 BLOCK BASED,
          2 COUNT FIXED BINARY(31),
          2 CELL(N REFER(COUNT)),
            3 RE FLOAT BINARY(53),
            3 IM FLOAT BINARY(53);

N = 100;
ALLOCATE BLOCK SET(P);             /* 4 + 100 * 16 bytes, COUNT = 100 */
P->CELL(7).IM = 0.5;
DO I = 1 TO P->COUNT; ... END;     /* or HBOUND(P->CELL, 1) */
```

Each dimension's lower bound must be a constant, and each upper bound a
constant or `e REFER(object)` (`%PLIG-E-NOTIMPL` otherwise); a matrix
takes two, `E(R REFER(ROWS), C REFER(COLS))`. The array may stand in a
minor structure, and members after it move with its size, but it may
not be inside an array, and nothing in it may have REFER of its own.
Its elements, the bound built-ins, and `/CHECK=BOUNDS` all read the
objects at each reference; a scalar may be assigned to the array whole,
or another array of its shape, and GET and PUT take it whole, of
scalars or of structures. The structure around it is not used whole
(`%PLIG-E-NOTIMPL`), nor is one with a REFER'd string.

**BASED arrays whose bounds are computed.** Without REFER, a BASED
array's bounds may be expressions, `DECLARE X(N) FLOAT BINARY(53)
BASED(Q)`, or `DECLARE 1 POINTS(0:N) BASED, ...` for an array of
structures. Nothing keeps such bounds: they are evaluated when the
array is allocated, to size its storage, and again at every reference,
as a BASED `CHARACTER(N)`'s length is (9.5.3). Changing N after the
ALLOCATE changes how the same storage is read, so a program usually
keeps the bounds' variables as they were, or uses REFER, whose bounds
travel with the storage. Such an array, of scalars, may be used whole as
an AUTOMATIC one with computed bounds is (5.4), and passed to a
parameter with `*` bounds, its descriptor made at the call from its
bounds then. INITIAL is not yet accepted on it.

### 8.7 Sharing storage with other languages

An EXTERNAL variable is a program section of its name, overlaid and
global (PIC, OVR, REL, GBL, SHR, NOEXE, RD, WRT, as the User's Guide's
Table 18-2 has it), which is just what a FORTRAN COMMON block of that
name is: a PL/I `DECLARE 1 STATS EXTERNAL, 2 COUNT FIXED BINARY(31), 2
TOTAL FIXED BINARY(31)` and a FORTRAN `COMMON /STATS/ ICOUNT, ITOTAL`
share their eight bytes, and a MACRO module may declare the psect too
and give it initial values. A `GLOBALDEF(psect)` variable is in the
psect named, its name a global symbol MACRO can reach (`G^GVAL`); a
`GLOBALREF ... VALUE` names another module's global constant (as
`SS$_NORMAL` is), which a comparison uses as an immediate operand.

### 8.8 The storage built-ins

| Built-in | Value |
|---|---|
| `ADDR(x)` | x's address; a controlled variable's newest generation's, or null |
| `NULL()` | the null pointer (and, given to an offset, the null offset) |
| `OFFSET(p, a)`, `POINTER(o, a)` (or `PTR`) | p as an offset in area a; o as a pointer |
| `ALLOCATION(x)` (or `ALLOCN`) | how many generations controlled x has |
| `SIZE(x)` | x's bytes: a whole array's for an element, a VARYING string's with its 2-byte length, a bit string's rounded up; a string whose length the program computes, that length |
| `INT(x[,p[,l]])` | the l bits of x's storage from bit p (1 the first) as a signed FIXED BINARY(31) |
| `POSINT(x[,p[,l]])` | the same, unsigned |

INT and POSINT perform no conversion: they read the storage as it is, so
`INT('0000000000001101'B)` is -20480, the 16 bits as a signed integer
low bit first. Without l, the field runs from p to the storage's end,
its length found when the program runs if p is computed. Without p and l,
x's storage must be 32 bits or fewer; a
field past the storage or longer than 32 bits is an error when p and l
are constants (`%PLIG-E-BUILTINARGS`) and not checked when they aren't.
As pseudovariables, `INT(x, p, l) = v` and `POSINT(...) = v` put v's low
l bits in the field, dropping the rest without an error (12.5). UNSPEC of
a pointer, an offset, or an area is its storage's bits.

## 9. Conditions and ON-units

A *condition* is something that interrupts a program: a division by zero,
an overflow, the end of a file, an error the run-time library finds, or
one the program signals itself. An *ON-unit* is the program's answer to
one, established by an ON statement (the 1983 manual's chapter 15, the
User's Guide's chapter 17).

### 9.1 ON, REVERT, and SIGNAL

```pli
COUNT = 0;
ON ZERODIVIDE BEGIN;                  /* the ON-unit */
    COUNT = COUNT + 1;
    PUT SKIP LIST('division by zero');
END;
I = 7 / N;                            /* N is 0: the ON-unit runs, */
...                                   /* then the program goes on */
REVERT ZERODIVIDE;                    /* cancelled */
SIGNAL ZERODIVIDE;                    /* as if it had happened */
```

`ON condition on-unit;` is a statement the program executes: from then
on, until the block it is in ends, the ON-unit runs when the condition
happens in that block or in any procedure or block it calls, however
deeply (15.1.2: the search goes from the block the condition happens in
to the block that called it, and so on). An ON statement in a block that
is called later hides the outer one while that block is active; a second
ON for the same condition in the same block replaces the first; `REVERT
condition;` cancels the block's own, so the outer one (or the default)
applies again.

An ON-unit is a single statement or a begin block. It may not be labeled,
and a single statement may not be DECLARE, DO, END, ENTRY, FORMAT, IF,
ON, PROCEDURE, RETURN, or SELECT (`%PLIG-E-BADACTION`); a begin block may
hold anything but RETURN (`%PLIG-E-RETURNON`). The ON-unit sees the
variables of the block whose ON statement established it, as of that
block's activation: a recursive procedure's ON-unit sees its own
activation's. When it ends, the program goes on where it was
interrupted.

`SIGNAL condition;` signals the condition as if it had happened, and the
statement after it runs when the ON-unit ends.

### 9.2 The conditions

| Condition | Happens when |
|---|---|
| ANYCONDITION | any condition for which no more specific ON-unit is established in the same block |
| ENDFILE(*file*) | a GET or READ finds the end of the file |
| ENDPAGE(*file*) | a PUT goes past a print file's page |
| ERROR | the run-time library finds an error with no condition of its own, or SIGNAL ERROR |
| FINISH | the program ends: STOP, the main procedure's RETURN or END |
| FIXEDOVERFLOW | a FIXED result or conversion too large (`SS$_INTOVF`, `SS$_DECOVF`) |
| KEY(*file*) | a keyed I/O statement's key is wrong |
| NAME(*file*) | a GET DATA finds an assignment it can't make ([section 10.10](#1010-data-directed-input-and-output-get-data-and-put-data); govax's extension) |
| OVERFLOW | a FLOAT result too large (`SS$_FLTOVF_F`) |
| UNDEFINEDFILE(*file*) | a file can't be opened |
| UNDERFLOW | a FLOAT result too small, with `OPTIONS(UNDERFLOW)` (`SS$_FLTUND_F`) |
| VAXCONDITION(*value*) | the VMS condition with that value |
| ZERODIVIDE | a division by zero (`SS$_INTDIV`, `SS$_FLTDIV`, `SS$_FLTDIV_F`) |

The five file conditions name the file in parentheses, and their
ON-units are the file's own: `ON ENDFILE(SYSIN)` doesn't take SYSPRINT's
end of file. The name is a file constant's (SYSIN and SYSPRINT need no
declaration), or a FILE VARIABLE's, the file it holds when the ON,
REVERT, or SIGNAL statement runs. Any other name in parentheses is
`%PLIG-E-CNDNAMEVAL`, and a name not in the table is `%PLIG-E-CONDNAME`
(full PL/I's CONVERSION, SIZE, and the like aren't VAX-11 PL/I's).

`VAXCONDITION(value)` takes any VMS condition value, a FIXED BINARY(31)
expression evaluated when the ON statement runs (15.1.4): a system
service's status, an RMS code, or a value of your own, declared GLOBALREF
VALUE or written as a number:

```pli
DECLARE SS$_INTDIV GLOBALREF FIXED BINARY(31) VALUE;
ON VAXCONDITION(SS$_INTDIV) PUT SKIP LIST('integer division by zero');
SIGNAL VAXCONDITION(134250505);       /* a condition of your own */
```

When a condition happens, a block's ON-units are tried in the User's
Guide's order (17.4.2): a VAXCONDITION ON-unit for exactly that value,
then the PL/I condition's, then ANYCONDITION's. So with both
`ON VAXCONDITION(SS$_INTDIV)` and `ON ZERODIVIDE` established, an integer
division by zero runs the first. A condition value's severity and
control bits don't matter to the match.

SIGNAL of a PL/I condition signals its own condition value, `PLI$_`
followed by the message's name (`PLI$_ZERODIV`, `PLI$_ENDFILE`, ...),
whose values are VMS's; OVERFLOW and UNDERFLOW, which have none, signal
`SS$_FLTOVF` and `SS$_FLTUND`.

### 9.3 What an ON-unit knows: ONCODE and its companions

| Built-in | Returns |
|---|---|
| `ONCODE()` | the condition value, FIXED BINARY(31): `SS$_INTDIV`, `SS$_INTOVF`, `PLI$_ENDFILE`, a VAXCONDITION's value, ...; for UNDEFINEDFILE and KEY, and an ERROR from RMS, RMS's status |
| `ONARGSLIST()` | a POINTER to the argument list VMS gave the condition handler (below) |
| `ONFILE()` | the name of the file of a file's condition, CHARACTER(31) VARYING |
| `ONKEY()` | the key that caused a KEY condition, CHARACTER(255) VARYING |
| `DATAFIELD()` | the assignment that caused a NAME condition, CHARACTER(255) VARYING (govax's extension, [section 10.10](#1010-data-directed-input-and-output-get-data-and-put-data)) |

They mean something in an ON-unit and in the begin blocks inside it.
Anywhere else (in a procedure, even one an ON-unit calls) ONCODE is 0,
ONARGSLIST a null pointer, and ONFILE, ONKEY, and DATAFIELD the null
string; so are ONFILE, ONKEY, and DATAFIELD in an ON-unit a SIGNAL
statement started, and for a condition that isn't a file's (or, for
DATAFIELD, isn't NAME).

```pli
DECLARE SS$_INTDIV GLOBALREF FIXED BINARY(31) VALUE;
ON ZERODIVIDE BEGIN;
    IF ONCODE() = SS$_INTDIV THEN PUT SKIP LIST('integer division');
END;
```

ONARGSLIST's argument list is the User's Guide's Figure 17-2: its count,
2; the signal array's address; and the mechanism array's. The signal
array holds its count of longwords after the first, the condition value,
the condition's own arguments, and the PC and PSL where it happened; the
mechanism array holds its count, 4, the frame of the block that
established the ON-unit, the depth (how many calls the condition happened
below that block), and R0 and R1 as they were. Based structures read
them:

```pli
DECLARE P POINTER;
DECLARE 1 ARGS BASED(P), 2 COUNT FIXED BINARY(31),
                         2 SIG POINTER, 2 MECH POINTER;
DECLARE 1 SIGNAL_ARRAY BASED, 2 ARGS FIXED BINARY(31),
                              2 NAME FIXED BINARY(31);
P = ONARGSLIST();
IF SIG->SIGNAL_ARRAY.NAME = ONCODE() THEN ...
```

A program that declares a procedure or variable named ONCODE (as a main
procedure of that name does) hides the built-in in its scope.

### 9.4 How an ON-unit ends

An ON-unit that runs to its END has *handled* the condition, and the
program goes on where it was interrupted (15.1.3): after the SIGNAL, the
I/O statement, or the operation that failed. What the failed operation
left is undefined: an integer division by zero leaves its dividend as the
quotient (the VAX's rule), a floating one nothing. The VAX reports
floating overflow, underflow, and division by zero as *faults*, before
the instruction has finished, where going on would run it again and fail
again for ever; PLIGRTL goes on after it instead, as after the
integer *traps*. So a loop whose ON-unit just counts its failures runs to
its end:

```pli
ON ZERODIVIDE ZEROS = ZEROS + 1;
DO I = 1 TO N;
    R(I) = 10 / B(I);                 /* a B(I) of 0 leaves R(I) undefined */
END;
```

An ON-unit may also leave by GOTO (9.5), stop the program with STOP, or
pass the condition on with RESIGNAL (9.8).

A condition raised while an ON-unit runs is searched for from the ON-unit
outward, through the blocks the first condition happened in (the User's
Guide's Figure 17-7): an ERROR ON-unit of B that overflows can be taken
by a FIXEDOVERFLOW ON-unit of C, the procedure B called, where the ERROR
was signaled. The same ON-unit is found again if the second condition is
the same as the first, so an ON-unit that raises its own condition runs
until the stack is used up, as the Guide warns.

If no ON-unit takes it, ENDPAGE, FINISH, and NAME have their defaults
there as anywhere else: an ON-unit that fills a print file's page starts
a new one, a SIGNAL FINISH in it goes on, and NAME gives its message and
goes on. Other conditions are reported by VMS, with a traceback.

### 9.5 Leaving by GOTO

An ON-unit may end by going to a label outside itself, in the block that
established it or any block around that: the activations between, the
procedures the condition happened in among them, end as if each had
returned, and the program goes on at the label (the User's Guide's
17.3.3, its Figure 17-5):

```pli
A: PROCEDURE OPTIONS(MAIN);
    ON ERROR GOTO PRINT_MSG;
    CALL B;                     /* B calls C, which signals ERROR */
    ...
PRINT_MSG:
    PUT SKIP LIST('error');
```

The same is true of a GOTO from a begin block or a procedure to a label
of a block around it, or through a LABEL value of another activation, so
a recursive search can stop from its deepest call. Each activation that
ends this way and has a VAXCONDITION(SS$_UNWIND) or ANYCONDITION ON-unit
runs it first, with ONCODE `SS$_UNWIND`, so it can tidy up:

```pli
DECLARE SS$_UNWIND GLOBALREF FIXED BINARY(31) VALUE;
ON VAXCONDITION(SS$_UNWIND) PUT SKIP LIST('B is being left');
```

That includes the ON-unit's own block: an ANYCONDITION ON-unit that
leaves by GOTO is entered again by its own unwinding, so it must test for
it (the User's Guide's "special coding"):

```pli
ON ANYCONDITION BEGIN;
    IF ONCODE() ^= SS$_UNWIND THEN GOTO RECOVER;
END;
```

govax does it as VMS's languages do: PLIGRTL's `PLIG$GOTO` signals a
condition of its own, and its frame's handler asks VMS's `$UNWIND` to
remove the frames down to the label's and resume at the label.

### 9.6 When no ON-unit takes it: the main procedure's default

A program whose main procedure has OPTIONS(MAIN) has PL/I's default
handling for a condition no ON-unit takes (chapter 15; the User's Guide's
17.4.1):

| Condition | Default |
|---|---|
| ENDPAGE | a new page, and the program goes on |
| FINISH | the program goes on (after SIGNAL FINISH) |
| NAME | its message, as a warning, with the file and the assignment, and the GET DATA goes on with the next assignment |
| UNDERFLOW | its message, as a warning, and the program goes on with zero as the result |
| ERROR, severe | FINISH, then VMS reports it, with a traceback, and the program ends |
| ERROR, not severe | VMS reports it, and the program goes on |
| any other | ERROR: an ERROR ON-unit in any active block takes it, innermost first, with ONCODE the original condition's; with none, it is reported in PL/I's terms and then by VMS, and the program ends if it is severe |

So an ERROR ON-unit is the catch-all for whatever has no ON-unit of its
own, and with none a division by zero reads:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-F-ZERODIV, PL/I ZERODIVIDE condition
%SYSTEM-F-INTDIV, arithmetic trap, integer divide by zero at PC=00000430, PSL=03C000A2
%TRACE-F-TRACEBACK, symbolic stack dump follows
...
```

The first line has the condition's severity (`%PLI-W-ERROR` for a
warning). The second is the PL/I condition's (FIXEDOVERFLOW, ZERODIVIDE,
a file's condition with its file's name), or for a VMS condition PL/I has
no name for, VAXCOND with its value; OVERFLOW and UNDERFLOW have none.
Without OPTIONS(MAIN) there is no default: a condition no ON-unit takes
goes to VMS as it is.

**FINISH** is the program's end. It is signaled by STOP, by the main
procedure's RETURN or END, and as the image exits for any other reason (a
severe condition, an `$EXIT`), once: a FINISH ON-unit established in any
active block runs, the innermost, to close files or write a summary:

```pli
ON FINISH PUT SKIP LIST(COUNT, 'records read');
```

An ON-unit for FINISH that goes to a label continues the program there;
otherwise the program ends when it does. `SIGNAL FINISH` runs it too,
and the program goes on after the SIGNAL; it may run again at the end.

### 9.7 The ERROR condition's causes

The errors PLIGRTL finds are signaled as `PLI$_ERROR`, fatal, with
the cause as a second message, as VAX-11 PL/I's run-time library does
(the User's Guide's 16.5.3). In an ERROR ON-unit, ONCODE is the cause:

| ONCODE | When |
|---|---|
| `PLI$_NOSELECT` | no WHEN of a SELECT was true, and it has no OTHERWISE |
| `PLI$_LABELRANGE` | a GOTO to a label array's element that labels nothing |
| `PLI$_INCRETURN` | a function reached its END without a RETURN |
| `PLI$_NOVIRMEM` | ALLOCATE found no storage |
| `PLI$_CNVERR` | a string that isn't a number, or a character that isn't a bit, converted; characters a picture couldn't have made |
| `PLI$_CVTPICERR` | a value a picture can't show |
| `PLI$_SUBRANGE1` to `8` | under `/CHECK`, the first to eighth subscript is outside its dimension's bounds (`PLI$_SUBRANGE` past the eighth) |
| `PLI$_SUBSTR2`, `PLI$_SUBSTR3` | under `/CHECK`, SUBSTR's start, or its length, is outside its string |
| `GOVAX-I-NOGENERATION` (`%X0FFF8013`) | a CONTROLLED variable used or freed with no generation |
| `GOVAX-I-FREENULL` (`%X0FFF801B`) | FREE of a null pointer |

The last two are govax's own, in its GOVAX facility, since VMS's PLI
facility has nothing that fits. None of these can be continued: an
ERROR ON-unit for one should go to a label or STOP. One that ends
normally has the image exit with `PLI$_ERROR` as its status.

```pli
DECLARE PLI$_CNVERR GLOBALREF FIXED BINARY(31) VALUE;
ON ERROR BEGIN;
    IF ONCODE() = PLI$_CNVERR THEN PUT SKIP LIST('not a number:', TEXT);
    GOTO NEXT_RECORD;
END;
```

### 9.8 Passing a condition on: RESIGNAL

`CALL RESIGNAL();` in an ON-unit says it doesn't handle the condition
after all: when the ON-unit ends, the search goes on outward from the
block that established it, as if it hadn't been there (15.4). It takes
effect only when the ON-unit ends; the statements after it still run.

### 9.9 VMS's condition handlers: LIB$ESTABLISH

A PL/I function may be a VMS condition handler, given to LIB$ESTABLISH,
which puts it in the calling block's frame. VMS calls it with the signal
array and the mechanism array, each by reference; `$CHFDEF`'s based
structures read them, and it returns SS$_CONTINUE to go on after the
signal or SS$_RESIGNAL to pass the condition outward:

```pli
BEGIN;
    OLD = LIB$ESTABLISH(H);
    CALL LIB$SIGNAL(SS$_ACCVIO);       /* H continues it */
END;
...
H: PROCEDURE(SIGNAL, MECHANISM) RETURNS(FIXED BINARY(31));
    %INCLUDE $CHFDEF;
    DECLARE (SIGNAL, MECHANISM) FIXED BINARY(31);
    IF ADDR(SIGNAL)->CHFDEF1.CHF$L_SIG_NAME = SS$_ACCVIO THEN
        RETURN(SS$_CONTINUE);
    RETURN(SS$_RESIGNAL);
END H;
```

A block's ON-units are found by a handler of PLIGRTL's in the same
place, and the main procedure's default handling (9.6) by another, so a
block with ON statements, or the main procedure, that calls LIB$ESTABLISH
or LIB$REVERT replaces PL/I's handler, or has its own replaced at the
next ON statement (`%PLIG-W-ESTABLISH`). Establish a handler in a begin
block or a procedure of its own, as above; a condition it resignals goes
on to the ON-units of the blocks around it.

## 10. Stream input and output

A **stream file** is lines of text that GET reads and PUT writes, as many
items to a statement as it names, a line holding as many as fit
(chapters 16 and 17 of *Programming in VAX-11 PL/I*). This chapter covers
files, OPEN and CLOSE, GET and PUT with LIST and EDIT, print files'
pages, STRING, and the terminal.

### 10.1 Files

A file is a **file constant**, declared FILE with any of the description
attributes, or one of the two files every program has, **SYSIN** (where a
GET with no FILE option reads) and **SYSPRINT** (where a PUT with none
writes), which need no declaration:

```pli
DECLARE REPORT FILE PRINT;              /* a print file */
DECLARE LOG FILE STREAM OUTPUT;         /* a stream file that isn't */
DECLARE IN FILE INPUT ENV(IGNORE_LINE_MARKS);
DECLARE (F, G) FILE VARIABLE;
F = REPORT;
PUT FILE(F) LIST('to REPORT');
```

A file constant is EXTERNAL unless declared INTERNAL, so every module that
declares one shares it; its block is a program section of its name. A
**FILE VARIABLE** holds a file constant; it can be assigned, passed, and
compared with `=` and `^=`, and a statement on it acts on the file it
holds. The attributes are those of the 1983 manual's Table 16-1: STREAM
and RECORD, INPUT, OUTPUT, and UPDATE, PRINT, SEQUENTIAL, DIRECT, KEYED,
and ENVIRONMENT, whose options ([section 11.7](#117-environment))
apply to stream files as to record files, but for those only a record
file takes, which a stream file ignores.

A file's **specification** is its TITLE, or with none the file
constant's name, completed by `DEFAULT_FILE_NAME` and then `.DAT`; so
`DECLARE INFILE FILE INPUT;` reads `INFILE.DAT`, or whatever the logical
name INFILE says. SYSIN and SYSPRINT are the logical names SYSIN and
SYSPRINT if they are defined, else SYS$INPUT and SYS$OUTPUT:

```text
$ DEFINE SYSPRINT REPORT.LIS
$ RUN PROGRAM            ! its PUTs go to REPORT.LIS
```

### 10.2 OPEN and CLOSE

```pli
OPEN FILE(REPORT) TITLE('PAYROLL.LIS') PAGESIZE(8) LINESIZE(40);
OPEN FILE(IN) TITLE(NAME) INPUT;
CLOSE FILE(REPORT);
```

OPEN gives a file the attributes written, merged with its declaration's;
those implied (PRINT implies STREAM and OUTPUT; KEYED, SEQUENTIAL,
DIRECT, and UPDATE imply RECORD); and the defaults: STREAM, INPUT, and
for SYSPRINT written as a stream, PRINT. Attributes that conflict (INPUT
with OUTPUT, PRINT with INPUT, ...) are `%PLIG-E-OPENCONFLICT` in one
OPEN, and the UNDEFINEDFILE condition when the merge makes them. An open
file is left alone. A GET or PUT opens a closed file itself, with STREAM
INPUT or STREAM OUTPUT. CLOSE writes the file's last line and closes it;
LINENO afterwards still gives its last line.

An INPUT file must be there; an OUTPUT file is made, a new version on a
volume. A print file on a volume has variable-length records with two
bytes of carriage control (VMS's print-file format, PRN), so blank lines
cost nothing and TYPE shows its pages; on a terminal or SYS$OUTPUT it is
written with FORTRAN carriage control. Another stream file has a record
per line. **LINESIZE** is 1 to 32767; without it a terminal's width, 132
for a print file elsewhere, 510 for another stream file. **PAGESIZE**,
for print files only, is 1 to 32767, 60 without it.

A file that can't be opened is the **UNDEFINEDFILE** condition: ONFILE
names the file, ONCODE gives RMS's status, and an ON-unit's normal end
goes on after the OPEN:

```pli
DECLARE RMS$_FNF GLOBALREF FIXED BINARY(31) VALUE;
ON UNDEFINEDFILE(MISSING) PUT SKIP LIST('No file', ONFILE(), ONCODE() = RMS$_FNF);
OPEN FILE(MISSING) TITLE('NOSUCH.DAT');
```

Without an ON-unit the program ends with the file's specification and
the cause:

```text
%PLI-F-UNDFILE, PL/I UNDEFINEDFILE condition, file OUT
-PLI-I-FILENAME, file name OUT
-PLI-I-CONATTR, the file's attributes conflict
```

### 10.3 PUT LIST

`PUT [FILE(f)] [PAGE] [LINE(n)] [SKIP[(n)]] LIST(item, ...);` writes each
item as PL/I converts it to characters ([section 6.5](#65-conversions)).
PAGE, LINE, and SKIP are done first, in that order, wherever they are
written. In a **print file** each item starts at the next tab stop
(columns 1, 9, 17, ...), at least one blank past the last, and a string
has no apostrophes; in **any other** the items are one blank apart, a
character string is in apostrophes with any apostrophe in it doubled,
and a picture's characters are as they are. A bit string is
`'101'B` in both. An item that doesn't fit in the rest of a line starts
the next one. An array is its elements in order, a structure its
members, and a repetitive item writes its items once each time round:

```pli
PUT FILE(PLAIN) LIST(S, V, P, B, F, D);
PUT FILE(PLAIN) SKIP LIST((A(I), -A(I) DO I = 1 TO 3));
```

```text
'It''s  ' 'vary' 12.34 '101'B  3.5000000E+00    -1.25
        1        -1         2        -2         3        -3
```

An item must be computational: a pointer, offset, area, label, entry,
or file value has no characters to be converted to, and is
`%PLIG-E-NOTOUTPUT`, in PUT EDIT too, as is a structure with such a
member (GET's is `%PLIG-E-NOTINPUT`).

SKIP(n) starts the line n lines on, n−1 of them blank; in a print file
SKIP(0) goes back to the line's start, to print over it. The file's
first output starts its first line, with no blank line before it,
whether it is a SKIP or an item.

### 10.4 GET LIST

`GET [FILE(f)] [SKIP[(n)]] LIST(target, ...);` reads a field for each
target and assigns it as a CHARACTER value would be assigned, converted
to the target's type. Fields are separated by a blank or one comma;
blanks around a comma don't count, and a line's end ends a field. A field
in apostrophes may hold blanks and commas (two apostrophes are one) and
run on to the next line; one followed by B, B2, B3, or B4 is a bit
string, its digits base 2, 4, 8, or 16, given an arithmetic target as its
value. A comma at a line's start, or two with only blanks between, is a
null field: the target keeps its value. An empty line gives its target
a null string, or zero. With `ENVIRONMENT(IGNORE_LINE_MARKS)` a line's
end separates nothing, and a field runs on across it.

The 1983 manual's GETS example, its data in a file:

```text
'Thomas R. Dooley',33,150.60,5.87,15000.50,5E-6,
```

```pli
GET FILE(IN) LIST(NAME, AGE, WEIGHT, HEIGHT, SALARY, DOSAGE);
PUT SKIP LIST(NAME, AGE, WEIGHT, HEIGHT, SALARY, DOSAGE);
```

```text
Thomas R. Dooley                    33    150.60            5.87
$15000.50        4.9999999E-06
```

SKIP(n) passes over the rest of the line and n−1 more (the first n lines
if none has been read). A GET at the file's end is the **ENDFILE**
condition, which ends the GET (the targets after it keep their values;
an ON-unit's normal end goes on after the GET) and comes again at every
GET until the file is closed. At a terminal, Ctrl/Z is the end of file.

### 10.5 Print files: lines and pages

A print file counts its **lines** and **pages**: LINENO(f) and PAGENO(f)
give them (FIXED BINARY(15)), and `PAGENO(f) = n;` sets the page's
number. PAGE starts a new page; LINE(n) moves down to line n of the page,
or to a new page if the file is past it. When output would go past the
page's last line, the file goes to the line after it and the
**ENDPAGE** condition is signaled, once a page: an ON-unit typically
writes a footing and the next page's headings, and the statement then
goes on where it left the file, without the rest of its SKIP. Without an
ON-unit, the main procedure's default starts a new page.

```pli
ON ENDPAGE(R) BEGIN;
    PUT FILE(R) SKIP LIST('-- foot', PAGENO(R));
    PUT FILE(R) PAGE LIST('Report page', PAGENO(R));
    PUT FILE(R) SKIP;
END;
OPEN FILE(R) TITLE('PAGES.R') PAGESIZE(6);
```

### 10.6 GET EDIT and PUT EDIT

EDIT gives each item a format item, from a list after the data:

```pli
PUT SKIP EDIT('American: ', SOURCE) (A, P'ZZ,ZZZV.ZZ');
PUT FILE(REPORT) SKIP EDIT(NAME, DEPT, HOURS, RATE, PAY)
    (A(12), A(5), F(6,1), F(7,2), F(10,2));
GET FILE(EMP) EDIT(NAME, DEPT, HOURS, RATE) (A(12), A(4), F(5,1), F(6,2));
```

| Item | PUT | GET |
|---|---|---|
| `A[(w)]` | the value as characters, padded or cut to w (with no w, its own length) | w characters |
| `B[(w)]`, `B1` to `B4` | the value's bits, a digit for each 1 to 4 of them (0-1, 0-3, 0-7, 0-F) | w digits, blanks around them ignored |
| `F(w[,d])` | the value with d fraction digits, rounded half away from zero; with no d, no point | a number in w characters; with no point in it, the last d digits are the fraction |
| `E(w[,d])` | one digit, a point, d more (with no d, all the value's precision's), E, the exponent | a number, as F |
| `P'picture'` | the value edited by the picture | the picture's characters, their value extracted |
| `X[(n)]` | n blanks | n characters passed over |
| `COLUMN(n)` | blanks to column n (on the next line if past it) | to column n |
| `SKIP[(n)]` | as the SKIP option | as the SKIP option |
| `LINE(n)`, `PAGE`, `TAB[(n)]` | print files only: as the options; TAB to the nth tab stop | — |
| `R(label)` | the FORMAT statement's items | the same |
| `C(item[, item])` | a complex item's parts, by the F, E, or P item (the one twice, or one each): IBM's, [section 6.11](#611-complex-data) | the same |

A string is put left-justified and cut on the right, a number
right-justified and cut on the left, when its field is too narrow. Every
argument but P's and R's may be an expression, evaluated once, before
the statement's first item. In a GET a field ends at its line's end
(padded with blanks), and the next starts the next line.

An item, or a parenthesized list, may have an **iteration factor**:
`2 F(5,2)`, `(N) F(5,2)`, `2(F(7,2), E(8))`; a factor of 0 or less passes
it over. Data items take format items in order; control items run as
they are reached; at the list's end it starts again; the statement ends
at its last data item, leaving the items after it. A **FORMAT
statement** holds a list for R items to name, in the same block:

```pli
HEAD: FORMAT (A(6), COLUMN(10), A);
      PUT SKIP EDIT('Name', 'Value') (R(HEAD));
```

### 10.7 STRING

`PUT STRING(v)` writes into a CHARACTER variable instead of a file, from
its start: a VARYING one's length is what was written, a fixed one is
padded with blanks. v may be a `CHARACTER(*)` parameter, VARYING or not;
a pseudovariable (`SUBSTR(C, 3, 5)`) is not yet accepted (`NOTIMPL`). `GET STRING(e)` reads from a character expression.
Both take LIST and EDIT; with EDIT, X is the only control item. Going past
the string's end, or reaching it inside a quoted string, is ERROR with
ONCODE `PLI$_ENDSTRING`; a GET's last field may end at the string's end
(the 1983 manual's GSTR):

```pli
STREXP = '1,2,3,4,5';
GET STRING(STREXP) LIST(A, B, C, D, E);
```

### 10.8 The terminal

A PUT to a print file on a terminal (SYSPRINT, or a file declared
PRINT) is written at the PUT's end, the line left open, so a GET or READ
that follows reads on the same line, and the reply's Return ends it: the
rest of the line goes on a new one. A plain STREAM OUTPUT file writes a
line only when it ends (at the next SKIP, or the file's closing), so a
prompt PUT to one isn't seen until after the reply; a program that
prompts on a file of its own declares it PRINT. GET's `OPTIONS(PROMPT(s))`
shows a prompt at the terminal; NO_ECHO, NO_FILTER, PURGE_TYPE_AHEAD,
and PUT's CANCEL_CONTROL_O are accepted, and govax's terminal does
nothing with them yet.

```pli
ON ENDFILE(SYSIN) BEGIN; PUT SKIP LIST('Total', TOTAL); STOP; END;
PUT LIST('Name?');
GET LIST(NAME);
DO WHILE ('1'B);
    GET SKIP LIST(N) OPTIONS(PROMPT('Number: '));
    TOTAL = TOTAL + N;
END;
```

### 10.9 When I/O fails

A GET's field that can't be converted is ERROR with ONCODE `PLI$_CNVERR`,
reported with the file:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-I-CNVERR, conversion error
-PLI-I-CONVFILE, conversion error on file IN
-PLI-I-FILENAME, file name CNVGET.DAT
```

Other errors are ERROR with IOERROR and FILENAME and the cause: a PUT to
an INPUT file (`NOTOUT`), a GET from an OUTPUT one (`NOTINPUT`), either on
a RECORD file (`NOTSTREAM`), PAGE, LINE, or TAB on a file that isn't a
print file (`NOTPRINT`), a SKIP count out of range (`INVSKIP`), a format
list with no data item (`INVFORMAT`), RMS's failure on a record (`RMSR`,
with RMS's message), and I/O on a file from inside its own statement, a
function an item calls writing to it (`RECURSIO`). ONCODE gives the cause.
An ERROR ON-unit can leave by GOTO; its normal end ends the program.

### 10.10 Data-directed input and output: GET DATA and PUT DATA

*govax's extension, from IBM's PL/I ([chapter
19](#19-what-govax-pli-has-that-vax-11-pli-doesnt)): VAX-11 PL/I has
neither statement, and a program that uses them compiles only on govax.*

In data-directed transmission each value travels with its variable's
name, as an assignment. PUT DATA writes them; GET DATA reads them back,
in any order, up to a semicolon:

```pli
DECLARE I FIXED BINARY(31) INITIAL(22), C CHARACTER(6) VARYING
        INITIAL('it''s'), A(3) FIXED DECIMAL(3) INITIAL(3, 5, 4);
DECLARE 1 S, 2 X FIXED DECIMAL(2) INITIAL(2),
              2 T, 3 Y CHARACTER(2) INITIAL('ab');
PUT DATA(I, C);
PUT SKIP DATA(A, S);
```

writes, to SYSPRINT:

```text
I=            22        C='it''s';
A(1)=     3     A(2)=     5     A(3)=     4     S.X=    2       S.T.Y='ab';
```

and `GET FILE(IN) DATA(A, S)` reading

```text
A(2)= 7  s.t.y = 'zz',
   A(3)=-1;
```

sets A(2), A(3), and S.T.Y, leaving A(1) and S.X as they were.

**The data list.** Each item names a variable, as a reference may: a
scalar, an array, or a structure, qualified or not (`DATA(RETAIL)`,
`DATA(PRICE.RETAIL)`, and `DATA(IN)` all admit `IN.PRICE.RETAIL`), but
never through a pointer (`P->X`). A PUT's item may also be one element of
an array of scalars, `A(I)`, written with I's value as its subscript, or
a repetitive item, `((A(I) DO I = 1 TO N))`; a GET's may be neither,
since the input says which elements it sets. Only computational values
move: arithmetic, CHARACTER, BIT, and PICTURE; a structure's other
members (a POINTER, say) are left out of it, and an item with none is
`%PLIG-E-DATATYPE`. A BASED variable is reached through its declared
pointer, which must be a POINTER variable that isn't itself DEFINED; a
DEFINED variable must be a character string or picture defined on a
whole variable, at a constant POSITION if it has one.

**With no list**, `GET DATA;` and `PUT DATA;` take every variable whose
name the statement can see, that a list could name: the outermost
block's first, then each block inside it to the statement's own, each in
the order declared, a name an inner block declares again hiding the
outer one. A READONLY variable is written but not read; a CONTROLLED one
is skipped while it has no generation (and naming it in GET's input is
NAME); a parameter of a procedure with ENTRY statements is left out,
since the entry used may not have it.

**What PUT DATA writes.** Each element is `name=value`: the name fully
qualified, an element's subscripts' values in parentheses (an array of
structures' inherited ones first: `R.V(2,1)`), then the value as PUT
LIST would write it, a number with its conversion's blanks, a character
string always in apostrophes (on a print file too), a bit string
`'101'B`, a picture its characters. Arrays are written in row-major
order; a structure member by member; an array of structures one
structure at a time. Each assignment is one item, placed as PUT LIST's
are (at the next tab stop on a print file, after one blank elsewhere),
and the last is followed by the statement's semicolon, never alone at a
line's start. A PUT DATA with nothing to write writes `;`.

**What GET DATA reads.** An assignment is a name, perhaps qualified
(blanks may stand around the periods), perhaps with subscripts after the
whole name, each an integer with an optional sign; an equals sign; and a
value, a GET LIST field ([section 10.4](#104-get-list)): a quoted string,
a bit string, or anything up to a blank, a comma, or a semicolon. Names
are matched without regard to case and must be fully qualified.
Assignments are separated by blanks or commas, and line ends and empty
lines are only blanks, so an assignment may be broken across lines. The
semicolon ends the statement; so does the end of the input, after at
least one name has been read (ENDFILE then comes at the next GET).
ENDFILE is raised only by an end before any name. GET STRING reads its
string as a file's one line.

**The NAME condition.** An assignment GET DATA can't make is NAME(*f*):
a name not in the list, one with the wrong number of subscripts, a
subscript outside its dimension's bounds, a CONTROLLED variable with no
generation, or text that isn't an assignment. The bad assignment and its
value are passed over; in an `ON NAME(f)` ON-unit, `DATAFIELD()` is its
text, ONFILE the file, and ONCODE `PLI$_NAME`; when the ON-unit ends,
the GET goes on with the next assignment. With no ON-unit, the main
procedure's handler writes a warning and the GET goes on:

```text
%PLI-W-NAME, PL/I NAME condition
-PLI-I-FILENAME, file name IN
-PLI-I-ONSOURCE, the source string was Z= 'ABC'
```

A GET STRING has no file for NAME: its bad assignment is ERROR, ONCODE
`PLI$_NAME`, with DATAFIELD its text.

```pli
DECLARE PLI$_NAME GLOBALREF FIXED BINARY(31) VALUE;
ON NAME(IN) PUT SKIP LIST('ignored:', DATAFIELD());
GET FILE(IN) DATA(B, A, C, D);    /* A= 2.5, B= .0047, D= 125, Z= 'ABC'; */
```

## 11. Record input and output, and files

A **record file** is read and written a record at a time, each record
the bytes of one variable, with no conversion: READ, WRITE, REWRITE, and
DELETE (chapter 18 of *Programming in VAX-11 PL/I*, and the User's
Guide's chapters 5 to 13). Its records may be in order (a **sequential**
file), in numbered cells (a **relative** file), or found by keys in the
record (an **indexed** file), RMS's three organizations. This chapter
covers the statements, keys, the KEY condition, ENVIRONMENT's options,
sharing, and the file-handling built-in subroutines.

### 11.1 An example

`PARTFILE.PLI` makes a relative file, changes a record in it by its
number, tries to read a record that isn't there, and lists the file in
order:

```pli
PARTFILE: PROCEDURE OPTIONS(MAIN);
    DECLARE PARTS FILE RECORD KEYED;
    DECLARE 1 PART,
              2 NAME CHARACTER(12),
              2 COUNT FIXED BINARY(31);
    DECLARE N FIXED BINARY(31), DONE BIT(1) INITIAL('0'B);
    DECLARE RMS$_RNF GLOBALREF FIXED BINARY(31) VALUE;

    OPEN FILE(PARTS) DIRECT OUTPUT;
    PART.NAME = 'BOLT';    PART.COUNT = 250;
    WRITE FILE(PARTS) FROM(PART) KEYFROM(7);
    PART.NAME = 'WASHER';  PART.COUNT = 1200;
    WRITE FILE(PARTS) FROM(PART) KEYFROM(3);
    CLOSE FILE(PARTS);

    ON KEY(PARTS) PUT SKIP LIST('No part', ONKEY(), ONCODE() = RMS$_RNF);
    OPEN FILE(PARTS) DIRECT UPDATE;
    READ FILE(PARTS) INTO(PART) KEY(7);
    PART.COUNT = PART.COUNT - 50;
    REWRITE FILE(PARTS) FROM(PART) KEY(7);
    READ FILE(PARTS) INTO(PART) KEY(5);
    CLOSE FILE(PARTS);

    ON ENDFILE(PARTS) DONE = '1'B;
    OPEN FILE(PARTS) SEQUENTIAL INPUT;
    READ FILE(PARTS) INTO(PART) KEYTO(N);
    DO WHILE(^DONE);
        PUT SKIP LIST(N, PART.NAME, PART.COUNT);
        READ FILE(PARTS) INTO(PART) KEYTO(N);
    END;
    CLOSE FILE(PARTS);
END PARTFILE;
```

```text
$ PLI PARTFILE
$ LINK PARTFILE
$ RUN PARTFILE
No part 5       '1'B
             3  WASHER                    1200
             7  BOLT                       200
```

The file is `PARTS.DAT`, its name the file constant's. A KEYED file
opened OUTPUT is made a relative file, and KEYFROM puts each record in
the cell its number names. The READ of cell 5, which is empty, is the
KEY condition; its ON-unit's normal end goes on after the READ. Read in
order, a relative file passes over its empty cells, and KEYTO gives each
record's number.

### 11.2 Record files

A file is a record file when it is declared or opened RECORD, or with an
attribute that implies RECORD: KEYED, SEQUENTIAL, DIRECT, or UPDATE
([section 10.2](#102-open-and-close)). Its **access** is SEQUENTIAL (in
order, the default), DIRECT (by key; DIRECT implies KEYED), or KEYED
SEQUENTIAL (both); its **direction** INPUT, OUTPUT, or UPDATE (read and
written). The 1983 manual's Table 18-1 says what each combination
allows:

| Attributes | Statements |
|---|---|
| SEQUENTIAL INPUT | READ, in order |
| SEQUENTIAL OUTPUT | WRITE, at the end |
| SEQUENTIAL UPDATE | READ; REWRITE the record just read (in a sequential file, at its length); DELETE it (relative and indexed files) |
| DIRECT INPUT | READ by key |
| DIRECT OUTPUT, KEYED SEQUENTIAL OUTPUT | WRITE by key |
| DIRECT UPDATE | READ, WRITE, REWRITE, and DELETE by key |
| KEYED SEQUENTIAL INPUT | READ by key or in order |
| KEYED SEQUENTIAL UPDATE | any |

**Opening.** OPEN merges its attributes with the declaration's as for a
stream file. INPUT and UPDATE open a file that is there; OUTPUT makes a
new one (a new version), unless ENVIRONMENT says otherwise (APPEND,
SUPERSEDE). A new file is:

- with ENVIRONMENT's options, what they say (section 11.7);
- else, KEYED, a **relative** file, its records up to 480 bytes;
- else a **sequential** file of variable-length records up to 510 bytes,
  with carriage-return carriage control, so TYPE shows its records a
  line each.

An indexed file can't be made by OPEN (its keys need describing, which
PL/I can't): make it with CREATE/FDL, or a program in another language,
and open it INPUT or UPDATE. An existing file's organization, record
format, and keys are RMS's, read when the file is opened; a KEYED open
of a sequential file of variable-length records, which has no keys, is
UNDEFINEDFILE with `PLI$_INVFORGKEY`.

**Opening by a statement.** A READ, WRITE, REWRITE, or DELETE on a file
not open opens it, adding RECORD and the statement's own attributes:
READ, INPUT; WRITE, OUTPUT and SEQUENTIAL; REWRITE and DELETE, UPDATE;
a statement with KEY or KEYFROM, KEYED. An attribute is added only if
the declaration has none of its kind, so WRITE on a file declared UPDATE
opens it UPDATE, and one declared DIRECT stays DIRECT.

### 11.3 READ, WRITE, REWRITE, and DELETE

```pli
READ FILE(f) INTO(v) [KEY(e) | KEYTO(k)] [OPTIONS(...)];
READ FILE(f) SET(p) [KEY(e) | KEYTO(k)] [OPTIONS(...)];
WRITE FILE(f) FROM(v) [KEYFROM(e)] [OPTIONS(...)];
REWRITE FILE(f) [FROM(v) [KEY(e)]] [OPTIONS(...)];
DELETE FILE(f) [KEY(e)] [OPTIONS(...)];
```

An open record file has a **next record**, which a READ in order reads,
and a **current record**, which REWRITE and DELETE without KEY act on. A
READ makes the record it reads current and the one after it next; a
keyed WRITE, REWRITE, or DELETE of a record makes the record after it
next (DELETE leaves no current record). At the end of the file a READ in
order is the ENDFILE condition.

**INTO and FROM.** The variable is a scalar, array, or structure in
storage of its own: connected, not an unaligned bit string. A scalar
CHARACTER VARYING variable is its string: READ sets its length to the
record's, WRITE writes its current value. Any other variable is its
storage's bytes: READ copies the record into it, WRITE writes it whole.
A record that doesn't fit the variable, or a variable that doesn't fit
the file's record size, is ERROR (`PLI$_RECORD`); the bytes that fit are
moved, and an ERROR ON-unit's normal end goes on after the statement.

**SET** reads the record into a buffer of the file's and sets the
pointer to it; a BASED variable then reads the record where it is. The
buffer lasts until the file's next statement. A REWRITE without FROM
writes the buffer back, so a record can be read with SET, changed in
place, and rewritten:

```pli
READ FILE(F) SET(P);
P->COUNT = P->COUNT + 1;
REWRITE FILE(F);
```

**REWRITE** with FROM writes the variable as the current record, or with
KEY as the record the key names. A sequential file's record keeps its
length. A DIRECT file's REWRITE and DELETE need KEY (`PLI$_NOKEY`); a
SEQUENTIAL file's act on the current record without one. **DELETE**
works on relative and indexed files; a sequential file's records can't
be deleted (RMS's `RMS$_IOP`).

### 11.4 Keys

**A relative file's key** is the record's number, from 1: KEY's and
KEYFROM's value converted to FIXED BINARY(31) (a fraction dropped, a
string read as a number). So is a sequential file's whose records are
all one length (a file made with `ENV(FIXED_LENGTH_RECORDS)`), whose
records can be read and rewritten by number but not deleted.

**An indexed file's key** is a field in the record, or several (a
segmented key). The file has a primary key, index 0, and may have
alternate keys, 1, 2, and on. KEY's value is converted to the key's
type, and the record's key to KEYTO's variable's type:

| The key's type (FDL) | As PL/I sees it |
|---|---|
| STRING *n* | CHARACTER(*n*): KEY's value assigned, padded with blanks or cut |
| INT2, INT4 | FIXED BINARY(15), FIXED BINARY(31); a value out of range is KEY |
| BIN2, BIN4 | FIXED BINARY(15), (31), unsigned |
| DECIMAL *n* | FIXED DECIMAL(2*n*−1) |

A file with a key of another type (8-byte or collated keys) is
UNDEFINEDFILE with `PLI$_INVDATYP`. A segmented string key is the
segments' characters in order, and KEY's string is laid over them so.

**The current index.** READs in order follow the file's current index,
the primary one at first, or ENVIRONMENT's `INDEX_NUMBER(n)`. A
statement's `OPTIONS(INDEX_NUMBER(n))` (with KEY) reads by index *n* and
makes it current for the statements after; a WRITE makes the primary
index current again. So this reads the first state with a given bird,
then the others in the bird index's order:

```pli
READ FILE(STATE_FILE) INTO(STATE) KEY('mockingbird') OPTIONS(INDEX_NUMBER(2));
READ FILE(STATE_FILE) INTO(STATE);      /* the next by bird */
```

**WRITE's KEYFROM** on an indexed file is the primary key's value: PL/I
puts it in the record's key field before writing (FROM's variable is
left as it was). WRITE on a KEYED file needs KEYFROM (`PLI$_NOKEY`), and
KEYFROM on one not KEYED is `PLI$_NOTKEYD`.

**OPTIONS** on a keyed statement:

| Option | Statements | Does |
|---|---|---|
| `MATCH_GREATER` | READ, REWRITE, DELETE with KEY | the first record whose key is greater than KEY's value |
| `MATCH_GREATER_EQUAL` | the same | the first whose key is equal or greater |
| `INDEX_NUMBER(n)` | the same | by index *n*, which becomes current |
| `FAST_DELETE` | DELETE | an indexed file's alternate indexes aren't tidied now (RMS's FDL) |

The MATCH options last for their statement only. A duplicate key where
the index allows none, and a REWRITE changing a key that may not
change, are KEY (RMS's `RMS$_DUP` and `RMS$_CHG`).

### 11.5 The KEY condition

`KEY(file)` happens when a keyed statement's key is wrong: no such
record (`RMS$_RNF`), a WRITE to a record that is there (`RMS$_REX` in a
relative file, `RMS$_DUP` in an indexed one), a record number past the
file's maximum (`RMS$_MRN`) or past a fixed-length sequential file's end
(`RMS$_EOF`), a key that won't convert (`RMS$_KEY`), a changed key
(`RMS$_CHG`). In its ON-unit ONCODE is RMS's status and ONKEY the key as
characters (a number without its leading blanks); its normal end goes
on after the statement, which did nothing. A FILE VARIABLE may name the
file in ON, REVERT, and SIGNAL; the file is the one it holds when the
statement runs.

With no ON-unit for it, KEY is the ERROR condition; and with none for
that, the program ends with both and the file:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-F-KEY, PL/I KEY condition, file K
%PLI-F-KEY, PL/I KEY condition, file K
-PLI-I-FILENAME, file name KEYERR.DAT
-RMS-E-RNF, record not found
```

### 11.6 Record IDs, fixed control, and block I/O

**Record IDs.** A file opened with `ENV(RECORD_ID_ACCESS)` can find a
record again by its RMS record file address: `OPTIONS(RECORD_ID_TO(r))`
on a READ, WRITE, or REWRITE stores the record's, and
`OPTIONS(RECORD_ID(r))` on a READ, REWRITE, or DELETE goes to it. `r` is
a `(2) FIXED BINARY(31)` array: the block number, then the byte offset.
RECORD_ID and KEY can't be used together; on an indexed file RECORD_ID
makes the primary index current. Without RECORD_ID_ACCESS either option
is ERROR (`PLI$_RECID`).

**Fixed control.** A file made with `ENV(FIXED_CONTROL_SIZE(n))` has
variable-length records with *n* bytes of control before each (RMS's
VFC format). `OPTIONS(FIXED_CONTROL_FROM(v))` on a WRITE or REWRITE
writes `v`'s *n* bytes as the control, zeros without it;
`OPTIONS(FIXED_CONTROL_TO(v))` on a READ stores them. `PRINTER_FORMAT`
makes the control VMS's print-file carriage control (2 bytes), which
TYPE then follows.

**SCALARVARYING.** In a file with `ENV(SCALARVARYING)` a CHARACTER
VARYING variable is its whole storage, the length word first, in both
directions, so records keep strings with their lengths.

**Block I/O.** A file with `ENV(BLOCK_IO)` is read and written a disk
block (512 bytes) at a time: READ reads the next block, WRITE writes the
variable's bytes as blocks, REWRITE writes the last block read again,
and SPACEBLOCK (section 11.9) moves on or back. A block is a record: the
last block of a file holds only the bytes before its end, so a READ of
a file of 20 bytes into a `CHARACTER(512)` is ERROR, as for any record
of the wrong size, and a `CHARACTER(512) VARYING` gets the 20 bytes.

### 11.7 ENVIRONMENT

ENVIRONMENT's options describe a file to RMS: how to make it, how to
open it, and what to do when it is closed. They are written in the
file's declaration, its OPEN, or (the close options) its CLOSE:

```pli
DECLARE LOG FILE RECORD OUTPUT ENV(FIXED_LENGTH_RECORDS,
    MAXIMUM_RECORD_SIZE(80), OWNER_PROTECTION('RWED'), WORLD_PROTECTION(''));
OPEN FILE(IX) TITLE('PARTS.IDX') ENV(INDEX_NUMBER(1), SHARED_READ);
CLOSE FILE(LOG) ENV(BATCH, DELETE);
```

An option without a value is on (`APPEND` is `APPEND('1'B)`). A
declaration's values are constants, or whole STATIC or EXTERNAL
variables, read when the file is opened; an OPEN's and a CLOSE's are any
expression, but a Boolean's is a constant. An option that returns a
value (`FILE_ID_TO`, `FIXED_CONTROL_SIZE_TO`) or gives a date names a
variable. The compiler checks each list: an option it doesn't know
(`ENVOPTION`), one given twice (`ENVTWICE`), one CLOSE doesn't take
(`ENVCLOSE`), a constant out of range (`ENVRANGE`), a protection that
isn't R, W, E, and D (`ENVPROT`), and two that conflict (`ENVCONFLICT`).

When the file is opened, its declaration's and OPEN's options are
merged; one given both ways with different values, a value out of
range, options that conflict, and an option the file's attributes rule
out are UNDEFINEDFILE, ONCODE the cause (`PLI$_CONENVOPT`,
`PLI$_INVMAXREC`, `PLI$_CONBLOKIO`, ...). Options for making a file are
ignored when it is opened instead; options that only a record file takes
are ignored on a stream file.

| Option | Use | Does |
|---|---|---|
| `APPEND` | make, open | OUTPUT adds records at an existing file's end (made if there is none) |
| `BATCH` | make, open, close | at CLOSE, the file is submitted to SYS$BATCH as a command procedure |
| `BLOCK_BOUNDARY_FORMAT` | make | records don't cross block boundaries |
| `BLOCK_IO` | make, open | block I/O (section 11.6) |
| `BLOCK_SIZE(n)` | make | magnetic tape's: ignored |
| `BUCKET_SIZE(n)` | make | a relative or indexed file's bucket, 0 to 32 blocks |
| `CARRIAGE_RETURN_FORMAT` | make | carriage-return carriage control (on by default) |
| `CONTIGUOUS`, `CONTIGUOUS_BEST_TRY` | make | the file's blocks contiguous, or as near as can be |
| `CREATION_DATE(v)`, `EXPIRATION_DATE(v)` | make | the dates, from a BIT(64) ALIGNED variable holding a VMS time |
| `CURRENT_POSITION` | make, open | magnetic tape's: ignored |
| `DEFAULT_FILE_NAME(s)` | make, open | the default specification ([section 10.1](#101-files)) |
| `DEFERRED_WRITE` | make, open | accepted; govax's RMS writes at once |
| `DELETE` | make, open, close | the file is deleted when it is closed |
| `EXTENSION_SIZE(n)` | make, open | the blocks RMS adds when the file grows |
| `FILE_ID(v)`, `FILE_ID_TO(v)` | open; make, open | open by a file identifier from a `(6) FIXED BINARY(31)` array, or store the file's there |
| `FILE_SIZE(n)` | make | the blocks first allocated |
| `FIXED_CONTROL_SIZE(n)`, `FIXED_CONTROL_SIZE_TO(v)` | make; open | fixed control (section 11.6), 0 to 255 bytes; or store a file's size of it |
| `FIXED_LENGTH_RECORDS` | make | every record the maximum record size |
| `IGNORE_LINE_MARKS` | make, open | a stream file's lines run together (chapter 10) |
| `INDEX_NUMBER(n)` | make, open | the first current index |
| `INDEXED` | make, open | the file must be indexed (making one is UNDEFINEDFILE, `PLI$_CREINDEX`) |
| `INITIAL_FILL` | open | RMS's load option for writing records in key order |
| `MAXIMUM_RECORD_NUMBER(n)` | make | a relative file's largest record number |
| `MAXIMUM_RECORD_SIZE(n)` | make | the longest record: 510 by default, 512 for fixed-length records, 480 in a relative file |
| `MULTIBLOCK_COUNT(n)`, `MULTIBUFFER_COUNT(n)` | make, open | RMS's buffering; accepted |
| `NO_SHARE`, `SHARED_READ`, `SHARED_WRITE` | make, open | sharing (section 11.8) |
| `OWNER_GROUP(n)`, `OWNER_MEMBER(n)` | make | the file's owner UIC, each 0 to 255 |
| `SYSTEM_PROTECTION(s)`, `OWNER_PROTECTION(s)`, `GROUP_PROTECTION(s)`, `WORLD_PROTECTION(s)` | make | the file's protection, each some of R, W, E, and D; categories not given have no access |
| `PRINTER_FORMAT` | make | print-file carriage control in 2 bytes of fixed control |
| `READ_AHEAD`, `READ_CHECK`, `WRITE_BEHIND`, `WRITE_CHECK` | make, open | accepted |
| `RECORD_ID_ACCESS` | make, open | record IDs (section 11.6) |
| `RETRIEVAL_POINTERS(n)` | make, open | −1 to 127; accepted |
| `REWIND_ON_CLOSE`, `REWIND_ON_OPEN` | | magnetic tape's: ignored |
| `SCALARVARYING` | make, open | section 11.6 |
| `SPOOL` | make, open, close | accepted; govax has no print queues |
| `SUPERSEDE` | make | OUTPUT replaces the version named |
| `TEMPORARY` | make | the file has no directory entry: store its FILE_ID_TO to open it again by FILE_ID |
| `TRUNCATE` | make, open, close | at CLOSE, the file ends at the last record written |

DELETE and SPOOL, once on, stay on, whatever the CLOSE says. Of the
rules between options, these are the ones a program meets: INDEXED,
FIXED_CONTROL_SIZE, and PRINTER_FORMAT don't go with BLOCK_IO, nor
PRINTER_FORMAT with CARRIAGE_RETURN_FORMAT or FIXED_LENGTH_RECORDS;
APPEND doesn't go with SUPERSEDE, NO_SHARE with either sharing option,
FILE_ID with TITLE, nor TEMPORARY with TITLE.

### 11.8 Sharing and record locks

Without sharing options a file opened INPUT lets other programs read it
(`SHARED_READ`) and one opened OUTPUT or UPDATE lets no one else open it
(`NO_SHARE`). `SHARED_WRITE` lets others read and write it too. An open
that the file's other users' sharing refuses is UNDEFINEDFILE with
ONCODE `RMS$_FLK`.

In a file opened for writing by more than one program, a READ locks the
record it reads until the program's next statement on the file, a
REWIND, or a CLOSE; a WRITE, REWRITE, or DELETE locks its record for the
statement. A statement reaching a record another program has locked
doesn't wait: it is ERROR, ONCODE `RMS$_RLK`, so the program can try
again:

```pli
DECLARE RMS$_RLK GLOBALREF FIXED BINARY(31) VALUE;
ON ERROR BEGIN;
    IF ONCODE() = RMS$_RLK THEN GOTO TRY_AGAIN;
END;
```

Files are shared with programs in other languages as they are: a PL/I
structure of FIXED BINARY(31) and CHARACTER(8) members is a FORTRAN
record of an INTEGER and a CHARACTER*8, and either can read the other's
indexed or relative files.

### 11.9 The file-handling built-in subroutines

| CALL | Does |
|---|---|
| `DISPLAY(f, s)` | fills the structure `s` (a PLI_FILE_DISPLAY) with what is known of the file, opening it first if it isn't open |
| `EXTEND(f, n)` | gives the file *n* more blocks (0: its extension size); opens it OUTPUT if it isn't open |
| `FLUSH(f)` | writes what RMS holds of the file to the disk |
| `NEXT_VOLUME(f)` | a tape's next volume: govax has none, so ERROR, ONCODE `RMS$_IOP` |
| `REWIND(f)` | back to the file's first record (an indexed file's first in the current index), the current record gone; a stream file starts over and can be read again after its ENDFILE |
| `SPACEBLOCK(f, n)` | moves a BLOCK_IO file *n* blocks on (back if negative); opens a file that isn't open with BLOCK_IO; a file open without it is ERROR, `PLI$_CONBLOKIO` |

**DISPLAY's structure** is PLI_FILE_DISPLAY, from the module of that name,
which `%INCLUDE` finds among govax's own modules:

```pli
%INCLUDE PLI_FILE_DISPLAY;
DECLARE P POINTER;
ALLOCATE PLI_FILE_DISPLAY SET(P);
CALL DISPLAY(IX, P->PLI_FILE_DISPLAY);
PUT SKIP LIST(P->FILE_ORGANIZATION, P->NUMBER_OF_KEYS, P->EXPANDED_TITLE);
```

Its members are the 1983 manual's Tables 16-6 to 16-8: an option's name
for each ENVIRONMENT option (its value, or its default), the dates
(BIT(64) ALIGNED), FILE_ID, and the protections as letters
(CHARACTER(4) VARYING); then the file's attributes as bits (INPUT,
KEYED, PRINT, ...), its positions (LINE_NUMBER, PAGE_NUMBER,
COLUMN_NUMBER), LINESIZE, PAGESIZE, EXPANDED_TITLE (the file's full
specification), FILE_ORGANIZATION (`SEQ`, `REL`, or `IDX`), and
NUMBER_OF_KEYS; then DEVICE and SPOOLING_DEVICE, the device's
characteristics as bits (FOD, DIR, RND, TRM, ...). Every bit is BIT(1)
ALIGNED. The members' order and the structure's size (363 bytes) are
govax's.

### 11.10 When record I/O fails

A statement the file doesn't allow is ERROR, reported with IOERROR, the
file's name and specification, and the cause, which is ONCODE:

| Cause | When |
|---|---|
| `PLI$_NOTREC` | a record statement on a stream file |
| `PLI$_READOUT`, `PLI$_WRITEIN` | READ on an OUTPUT file, WRITE on an INPUT one |
| `PLI$_NOTUPDATE` | REWRITE or DELETE on a file not UPDATE |
| `PLI$_NOTKEYD` | KEY, KEYFROM, or KEYTO on a file not KEYED |
| `PLI$_NOTSQL` | KEYTO on a file not SEQUENTIAL |
| `PLI$_NOKEY` | a DIRECT file's statement without KEY, a KEYED WRITE without KEYFROM |
| `PLI$_NOFROM` | REWRITE without FROM when there was no READ SET |
| `PLI$_NOCURREC` | REWRITE or DELETE without KEY when there is no current record |
| `PLI$_NOTINDEXED`, `PLI$_INVINDNUM` | INDEX_NUMBER or FAST_DELETE on a file not indexed; an index the file hasn't |
| `PLI$_RECID` | a record ID without RECORD_ID_ACCESS |
| `PLI$_RECORD` | a record and a variable of different sizes |
| `PLI$_RMSR` | RMS failed otherwise; ONCODE is RMS's status, and the message RMS's |

The compiler reports what it can see: READ without INTO or SET
(`RECORDNEEDS`), INTO with SET or KEY with KEYTO (`RECORDCOMBO`), a
target that isn't a variable in storage of its own (`RECORDTARGET`), a
record statement on a file declared STREAM or PRINT (`RECORDSTREAM`), a
statement its declared attributes rule out (`RECORDACCESS`), and an
option a statement doesn't take (`BADOPTION`).

## 12. Calling VMS from PL/I

A PL/I program calls VMS's system services and run-time library routines
as it calls any procedure in another language (section 7.9), declared
by modules govax provides, and gives VMS procedures of its own to call
back: AST routines, condition handlers, exit handlers.

### 12.1 govax's definition modules

`%INCLUDE name;` (section 4.2) finds govax's own modules last, after any
library of yours: they are the text library `SYS$LIBRARY:PLIGSYSDEF.TLB`,
which `LIBRARY/LIST` lists and `LIBRARY/EXTRACT` copies out
(`LIBRARY/EXTRACT=SYS$QIO/OUTPUT=QIO.TXT SYS$LIBRARY:PLIGSYSDEF/TEXT`).
They are of three kinds:

- **Constants**, a module per family of VMS's values: `$SSDEF` (the
  `SS$_` status codes), `$RMSDEF`, `$IODEF` (`IO$_` function codes and
  `IO$M_` modifiers), `$JPIDEF`, `$DVIDEF`, `$SYIDEF`, `$LNMDEF`,
  `$PSLDEF`, `$PRVDEF`, `$SECDEF`, `$LIBDEF`, ..., and `$PLIDEF`, PL/I's
  own condition values. Each name is a `%REPLACE`, a constant, so it may
  stand where only constants may, a STATIC variable's INITIAL among them:

  ```pli
  %INCLUDE $JPIDEF;
  DECLARE CODES(2) FIXED BINARY(15) STATIC INITIAL(JPI$_BUFIO, JPI$_CPUTIM);
  ```

  A program that includes a module can't also declare one of its names
  (as `GLOBALREF`, say): the declaration's name would become a number.
  Do one or the other; `DECLARE SS$_WASSET GLOBALREF FIXED BINARY(31)
  VALUE;` works without any module, LINK finding the value.
- **Structures**: `$STSDEF`, a status value `STS$VALUE` and its fields
  (`STS$SUCCESS`, the low bit; `STS$SEVERITY`, `STS$MSG_NO`,
  `STS$FAC_NO`, `STS$INHIB_MSG`, ...), and `$CHFDEF`, a condition
  handler's arguments as based structures (section 9.9).
- **Entries**: a module per system service, `SYS$ASSIGN` for `$ASSIGN`,
  and per LIB$ routine, `LIB$GET_INPUT`, each declaring it.

### 12.2 System services

```pli
%INCLUDE SYS$ASCTIM;
%INCLUDE $STSDEF;
DECLARE TEXT CHARACTER(23);
STS$VALUE = SYS$ASCTIM(, TEXT, , );
IF ^STS$SUCCESS THEN RETURN(STS$VALUE);
```

A service's module declares it an external entry returning FIXED
BINARY(31), its condition value, with a parameter descriptor for each
argument, a comment naming it as VMS's documentation does, in brackets
if it may be omitted:

```text
/* SYS$ASSIGN: govax's declaration of the system service */
declare sys$assign external entry (
    char(*),                /* devnam */
    fixed bin(15),          /* chan */
    fixed bin(31) value,    /* [acmode] */
    char(*),                /* [mbxnam] */
    bit(32) aligned value)  /* [flags] */
    options(variable) returns(fixed bin(31));
```

The descriptors follow the 1983 manual's Tables B-1 and B-2: an input
number, an event flag, a channel, or an access mode is `FIXED BINARY(31)
VALUE`; a bit mask `BIT(32) ALIGNED VALUE`; a name or any other
character string `CHARACTER(*)`; a returned length or channel `FIXED
BINARY(15)`; a time or a quadword mask `BIT(64) ALIGNED`; an AST routine
`ENTRY VALUE`; an AST parameter `ANY VALUE`; an address range `(2) FIXED
BINARY(31)`; an item list, an I/O status block, or any other buffer
`ANY`. `SYS$QIO` and `SYS$QIOW` have six descriptors, the last, the AST
parameter's `ANY VALUE`, passing P1 to P6, so `ADDR(BUFFER),
LENGTH(BUFFER)` go as values; `SYS$FAO`'s fourth, `ANY VALUE`, takes its
directives' arguments. A service whose module includes others has the
codes its arguments take: `SYS$GETJPI` includes `$JPIDEF`, `SYS$CREPRC`
`$PQLDEF` and `$PRVDEF`, `SYS$SETPRV` `$PRVDEF`, `SYS$CRMPSC`,
`SYS$MGBLSC`, and `SYS$DGBLSC` `$SECDEF`, `SYS$SNDOPR` `$OPCDEF`.

A service with an argument that may be omitted is `OPTIONS(VARIABLE)`:
leave it out between commas, and a zero goes in its place (section 7.9),
`SYS$TRNLOG(NAME, LEN, RESULT,,,,)`. The list must still have its
commas; with too few arguments the service returns `SS$_INSFARG`. A
service with none to omit (`SYS$BINTIM`, `SYS$WAITFR`) isn't, and too few
arguments to it is an error when compiling. RMS's services, `SYS$OPEN`,
`SYS$GET`, and the rest, take a FAB or RAB (`ANY`) and the error and
success routines (`ENTRY VALUE`).

### 12.3 Run-time library routines

`%INCLUDE LIB$GET_INPUT;` declares that routine, and so for every LIB$
routine govax's LIBRTL has: a function returning its condition value as
FIXED BINARY(31), its arguments mostly by reference (a constant goes as
a dummy), optional ones omitted as a service's are:

```pli
%INCLUDE LIB$GET_INPUT;
%INCLUDE LIB$PUT_OUTPUT;
DECLARE LINE CHARACTER(80), LEN FIXED BINARY(15), S FIXED BINARY(31);
S = LIB$GET_INPUT(LINE, 'Name: ', LEN);
S = LIB$PUT_OUTPUT('Hello, ' || SUBSTR(LINE, 1, LEN));
```

A routine that returns nothing, `LIB$SIGNAL` or `LIB$STOP`, is a
subroutine, CALLed: `CALL LIB$SIGNAL(SS$_ABORT);`. `LIB$ESTABLISH` and
`LIB$REVERT` return the handler that was there as a POINTER. An address
an argument takes (`LIB$GET_VM`'s) is a POINTER, an F_floating one
(`LIB$WAIT`'s seconds) FLOAT BINARY(24).

### 12.4 Procedures VMS calls

**AST routines.** A PL/I procedure given to `SYS$DCLAST`, `SYS$SETIMR`,
`SYS$QIO`, or another service as its AST routine is called with the AST
parameter as its first argument, by value. A PL/I parameter is by
reference, so pass `ADDR(X)` as the AST parameter and the procedure's
parameter is X:

```pli
S = SYS$DCLAST(BUMP, ADDR(COUNT), );
...
BUMP: PROCEDURE(N);
    DECLARE N FIXED BINARY(31);
    N = N + 10;                     /* COUNT is 10 more */
END BUMP;
```

An AST routine must be an external procedure, or an internal one that
uses nothing of the blocks around it (section 7.9). A condition it
signals is taken by the ON-units of the program it interrupted, as the
User's Guide's CTRL/C example has it, at AST level. An ON-unit that
leaves such a condition by GOTO unwinds out of the AST, which ends it:
the next AST is delivered as soon as it is due, as on VMS. An AST routine that does stream I/O on a
file the interrupted program is in the middle of using fails as recursive
I/O (`%PLI-I-RECURSIO`), as any I/O within I/O does.

**Exit handlers.** `SYS$DCLEXH` takes an exit handler block whose second
longword is the routine's address. A PL/I ENTRY value is two longwords,
the routine's address and a frame, so the address is its first:

```pli
DECLARE 1 DESBLK STATIC, 2 FLINK POINTER, 2 HANDLER POINTER,
          2 ARGCOUNT FIXED BINARY(31) INITIAL(1), 2 STATUSP POINTER,
        EXIT_STATUS FIXED BINARY(31) STATIC,
        EV ENTRY VARIABLE,
        1 E BASED(ADDR(EV)), 2 ADDRESS POINTER, 2 FRAME POINTER,
        ON_EXIT ENTRY(FIXED BINARY(31));
EV = ON_EXIT;
DESBLK.HANDLER = E.ADDRESS;
DESBLK.STATUSP = ADDR(EXIT_STATUS);
S = SYS$DCLEXH(DESBLK);
```

VMS runs exit handlers last declared first, so one declared after the
program's first I/O runs before PLIGRTL's own closes its files,
and its PUTs are written.

**Condition handlers** given to LIB$ESTABLISH are section 9.9's.

### 12.5 Working with FORTRAN and MACRO

Section 7.9 has calls each way and callbacks; section 8.7 EXTERNAL data
shared with FORTRAN's COMMON blocks and MACRO's psects; section 7.6
parameters with `*` extents, which take FORTRAN's arrays by `%DESCR`
(stored by columns, `M(I,J)` still FORTRAN's `A(I,J)`) and MACRO's
descriptors, and pass a PL/I array to FORTRAN by reference:

```pli
FTNARRAY: PROCEDURE(X);
DECLARE SUM ENTRY (ANY, FIXED BINARY(31)) RETURNS (FLOAT);
DECLARE (S, X(*)) FLOAT;
S = SUM(X, DIM(X,1));               /* FORTRAN's SUM, by reference */
END FTNARRAY;
```

FORTRAN's run-time library is govax's FTNRTL, whose entries are named
`FTN$`, not VMS's FORRTL's `FOR$`: where a VMS manual names a FORRTL
routine, govax's has the same name after `FTN$`, the same arguments, and
the same results. The User's Guide's `FOR$SECNDS` is `FTN$SECNDS` here.
The FORTRAN system routines a PL/I program is likely to call:

| VMS's FORRTL | govax's FTNRTL | What it does |
|---|---|---|
| `FOR$SECNDS(x)` | `FTN$SECNDS(x)` | seconds since midnight less x, a REAL*4 (FLOAT BINARY(24)) value |
| `FOR$DATE(buf)` | `FTN$DATE(buf)` | `dd-mmm-yy` in the 9 bytes at buf's address |
| `FOR$DATE_T_DS(s)` | `FTN$DATE_T_DS(s)` | the same into a string by descriptor, cut or padded |
| `FOR$TIME(buf)` | `FTN$TIME(buf)` | `hh:mm:ss` in the 8 bytes at buf's address |
| `FOR$TIME_T_DS(s)` | `FTN$TIME_T_DS(s)` | the same into a string by descriptor |
| `FOR$IDATE(m, d, y)` | `FTN$IDATE(m, d, y)` | month, day, and year, words (FIXED BINARY(15)) |
| `FOR$JDATE(m, d, y)` | `FTN$JDATE(m, d, y)` | the same in longwords (FIXED BINARY(31)) |
| `FOR$ERRSNS(...)` | `FTN$ERRSNS(...)`, `FTN$ERRSNS_W` | the last FORTRAN I/O failure's numbers, longwords or words |
| `FOR$EXIT([status])` | `FTN$EXIT([status])`, `FTN$EXIT_W` | ends the image with the status, a longword's or a word's address |
| `FOR$JMVBITS(...)` | `FTN$JMVBITS(...)`, `FTN$IMVBITS` | MVBITS, longwords or words |

FORTRAN's RAN is MTHRTL's `MTH$RANDOM`, the same name on both. Each
takes its arguments by reference, as FORTRAN passes them, so a PL/I
declaration gives them without VALUE.

### 12.6 DCL's command routines: CLI$PRESENT and the rest

A program can use DCL's command parser, as VMS programs do, in two ways
(HELP SET COMMAND has the command definition files both start from):

- **A command of your own.** `SET COMMAND file` adds the verbs a command
  definition file (`.CLD`) defines to the process; DCL parses such a
  command, refusing one the file doesn't allow, and runs the verb's
  image, which asks about the command it was run by.
- **Commands of the program's own.** `SET COMMAND/OBJECT file` makes the
  file an object module holding a command table, linked with the
  program, which parses each line it reads by the table and calls the
  routine the line's verb names.

Four routines do it, each with a module that declares it, and
`$CLIMSGDEF` the statuses they return:

```pli
%INCLUDE CLI$PRESENT;       /* (entity) */
%INCLUDE CLI$GET_VALUE;     /* (entity, value [,length]) */
%INCLUDE CLI$DCL_PARSE;     /* ([line], table [,param_routine] [,prompt_routine] [,prompt]) */
%INCLUDE CLI$DISPATCH;      /* ([userarg]) */
%INCLUDE $CLIMSGDEF;
```

`CLI$PRESENT` says whether the command gave an entity, a parameter,
qualifier, or keyword, named by its LABEL or, without one, its name (`P1`
for the first parameter): `CLI$_PRESENT`; `CLI$_NEGATED` (`/NOEDIT`);
`CLI$_DEFAULTED`, present only by its definition's DEFAULT; `CLI$_ABSENT`;
and for a qualifier given after a parameter's value, `CLI$_LOCPRES` or
`CLI$_LOCNEG`, answering for the value `CLI$GET_VALUE` gave last. A
keyword is named by its path from its entity, `OUTPUT.WIDTH`.
`CLI$GET_VALUE` gives an entity's value as text, and for a list one value
each call: `CLI$_COMMA` while more follow (`CLI$_CONCAT` after a "+"),
`SS$_NORMAL` for the last, then `CLI$_ABSENT`. `$VERB` is the verb, its
first four letters, and `$LINE` the whole command. An entity the command's
definition doesn't have is signaled, `%CLI-F-SYNTAX, error parsing
'NAME'`.

```pli
DECLARE TEXT CHARACTER(80), LEN FIXED BINARY(15), S FIXED BINARY(31),
        AMOUNT FIXED BINARY(31);
IF CLI$PRESENT('EDIT') = CLI$_PRESENT THEN ...;
S = CLI$GET_VALUE('AMOUNT', TEXT, LEN);
DO WHILE (MOD(S, 2) = 1);           /* COMMA, then NORMAL; ABSENT ends it */
    AMOUNT = BINARY(SUBSTR(TEXT, 1, LEN), 31);
    S = CLI$GET_VALUE('AMOUNT', TEXT, LEN);
END;
```

A program with commands of its own declares its table `GLOBALREF`, by the
name the file's MODULE statement gives it, and passes it to
`CLI$DCL_PARSE` with `LIB$GET_INPUT` to read the line (the first argument
left out) and to ask for a parameter it leaves out; `CLI$DISPATCH` then
calls the routine the verb's ROUTINE clause names, an external procedure,
and returns its status. `CLI$DCL_PARSE` returns `RMS$_EOF` at Ctrl/Z:

```pli
DECLARE TABLE GLOBALREF FIXED BINARY(31);     /* MODULE TABLE */
S = CLI$DCL_PARSE(, TABLE, LIB$GET_INPUT, LIB$GET_INPUT, 'MINE> ');
DO WHILE (S ^= RMS$_EOF);
    IF MOD(S, 2) = 1 THEN S = CLI$DISPATCH();
    S = CLI$DCL_PARSE(, TABLE, LIB$GET_INPUT, LIB$GET_INPUT, 'MINE> ');
END;
```

A command `CLI$DCL_PARSE` refuses is signaled as a warning and returned.
With no ON-unit, PL/I reports it as an ERROR condition with a traceback,
and the program goes on; an `ON ANYCONDITION` unit that shows the message
with `SYS$PUTMSG` (the signal array from `ONARGSLIST`, less its PC and
PSL) shows it as DCL would, with the part of the line it is about.

`SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]` has a complete example, LEDGER: a
program in PL/I, its LEDGER command for the process, its own commands
for SET COMMAND/OBJECT, and a README.TXT that builds and runs it.

## 13. The MACRO file

The compiler writes MACRO-32, which the PLI command assembles into the
object; `/MACRO` keeps it in a file. It is written to be read: you can
see in it what each PL/I statement became. SQUARES.MAR, which `PLI/MACRO
SQUARES` writes from [chapter 2](#2-a-first-program)'s program, is:

```text
        .TITLE  SQUARES
        .IDENT  /01/
; TBT$ PLI: a traceback's lines and routines are the PL/I program's below
;
; Compiled by govax PL/I V1.0-... on 30-NOV-2026 12:39:48.02
; from DUA1:[WORK]SQUARES.PLI;1
; by the command PLI/MACRO SQUARES
;
; Each line of the PL/I source appears once, as a comment, before the code of the
; first statement on it, in the routine that code is in. Lines are numbered as the
; listing numbers them, every line read counted; a line of a %INCLUDE file has the
; depth it is included at before its number. A number and = mark more code of a
; line shown before.
;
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

Its parts, in order:

- **The header** says what compiled the file, from which source, and by
  what command. The module's name (`.TITLE`) is the first source's. Its
  `TBT$ PLI` line is a marker for govax's MACRO, which then gives the
  object's traceback records the PL/I lines and VAX-11 PL/I's names for
  the routines (below); any other MACRO reads it as a comment.
- **`$DSCDEF`**, a system macro defining the descriptor codes
  (`DSC$K_DTYPE_L` and the rest), when the program passes descriptors.
- **The STATIC variables**, if there are any: first a storage map of
  those declared outside every procedure; then any GLOBALDEF VALUE
  symbol (`LIMIT == 1000`) and a `.EXTRN` for each GLOBALREF name; then
  each program section with its variables, each on its own boundary,
  its initial values written out (`.LONG 1[3]` for three elements of 1,
  `.ASCII`, `.BLKB` for what INITIAL doesn't give, which is zero when
  the image runs). INTERNAL STATIC variables are in `$DATA`, READONLY
  ones in `$PDATA`; an EXTERNAL variable is a section of its own name,
  overlaid, so every module declaring it shares it, as a FORTRAN COMMON
  block of the name would; so is a file constant's block (SYSPRINT's
  in any program that writes; [chapter 10](#10-stream-input-and-output));
  a GLOBALDEF variable is in `$DATA` (or the
  section it names) with a global label, `TOTAL::`.
- **A storage map** for each procedure: its stack frame, the slots below
  FP that hold its AUTOMATIC variables and the compiler's temporaries,
  then its STATIC variables with where each is, a structure's members
  under it with their places (`+4`, or `+1.3` for a bit string starting
  at bit 3 of byte 1); first as a table, then each slot defined as a
  symbol. A name is the procedure's, a period, and the variable's
  (`SQUARES.I`), so in the debugger `EXAMINE SQUARES.I(FP)` shows `I`. A
  STATIC variable is `SQUARES.TABLE` in its section (no `(FP)`),
  `$$FILE.N` if declared outside every procedure, `N.$BASE` if EXTERNAL,
  and its own name if GLOBALDEF or GLOBALREF (reached as `G^N`). The
  compiler's own names start with `$`: `$Dn` a descriptor built for a
  GET or PUT item, `$Tn` a value held for one statement (or a GET or PUT
  statement's state, which PLIGRTL keeps while it runs), `$Pn` and `$Fn` a
  FIXED DECIMAL and a FLOAT value held for one, `$Q` the quadword of a
  scaled FIXED BINARY product or quotient, `$Kn` a constant, `$n` a
  label, `$Xn` a value set aside when an expression needs more than six
  registers.
- **The debugger's table**, with `/DEBUG`: after each storage map,
  comment lines starting `;DBG$ PLI` that tell the debugger the block
  (its PL/I name, the block around it, where its static link is) and each
  variable's type and place, a structure's members with their offsets
  ([chapter 16](#16-listings-and-debugging)). Any other MACRO reads them
  as comments.
- **`$PDATA`**, the constant data, read-only: EDIT's format lists,
  descriptors, packed decimal constants (`.PACKED`), and strings
  (`.ASCII`).
- **`$CODE`**, the instructions. `.ENTRY` makes the procedure callable,
  its entry mask saving the registers the code changes and enabling
  integer and decimal overflow traps (IV, DV); `SUBL2` makes the frame.
  A main procedure, and any block with ON statements, then puts its
  condition handler in the frame's first longword (`MOVAB
  G^PLIG$MAIN_HANDLER,(FP)`) and sets up its ON-unit table, at the top
  of the frame ([chapter 9](#9-conditions-and-on-units)); a main
  procedure's END or RETURN calls `PLIG$FINISH` first.
  Then each statement's code, its source lines as comments before it.
- **`.END`** names the main procedure, where RUN starts.

**The source lines.** Each line of the source is written once, as a
comment, in the routine whose code it starts: a begin block's statements
and declarations are in the block's routine, after the procedure that
holds it, and the `BEGIN;` line with the procedure, whose call is there.
Lines are numbered as VAX-11 PL/I's listing numbers them, counting every
line read, an included file's too, so the line after a two-line
`%INCLUDE` file's is three more than the `%INCLUDE` line. Where code of a
line shown before starts again, a short comment, the number and `=`
(`;   12=`), says so: a block's first instruction (its line is shown with
the call), a statement over several lines (its first line), an IF's test
after the lines of its THEN. So the last line comment before any
instruction is the line it came from.

That is what a traceback shows. With the marker, govax's MACRO gives the
object a table of those lines, and names each routine as VAX-11 PL/I's
traceback does: an internal procedure by its own name (`B`, not
`DEEPTRACE.B`), and a begin block or an ON-unit `BEGIN%n`, n the line it
starts on (an ON-unit's, the ON statement's). A division by zero in a
begin block of an internal procedure OUTER:

```text
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

BLKTRACE        BEGIN%12                           13      00000028  0000027B
BLKTRACE        OUTER                              12      00000013  0000023E
BLKTRACE        BLKTRACE                           10      00000020  00000220
```

The MACRO symbols keep the long names (`BLKTRACE.OUTER.BEGIN$12`), since
`%` can't be in one and two blocks may have internal procedures of one
name; the debugger uses them. Assembled with MACRO's `/DEBUG` and linked
`/DEBUG`, the object's line table is the MACRO file's instead, and the
traceback finds the PL/I line and name through the MACRO file's comments,
so the file must be where the object says it is.

The code is straightforward and correct rather than short. A
conditional branch always jumps round a `BRW` (`BLEQ`, then `BRW`),
which reaches any distance; a descriptor for a variable is copied and
completed at every use; a value is computed where the PL/I says. That is the code
`/NOOPTIMIZE` writes; `/OPTIMIZE`, the default, improves it ([chapter
15](#15-what-optimize-does)).

Arithmetic on FIXED BINARY values is done in longwords. A
FIXED BINARY(15) variable (a word) is converted as it is read (`CVTWL`)
and the result converted back as it is stored (`CVTLW`), and with IV set
a result that doesn't fit traps: the FIXEDOVERFLOW condition, which an
ON-unit can take ([chapter 9](#9-conditions-and-on-units)); with none, the
main procedure's default reports it and the image ends:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-F-FIXOVF, PL/I FIXEDOVERFLOW condition
%SYSTEM-F-INTOVF, arithmetic trap, integer overflow at PC=..., PSL=...
```

with a traceback, as for any VAX program.

FIXED DECIMAL values are computed by the VAX's packed decimal
instructions, a statement's operands first lined up at the result's
scale by `ASHP`; scaled FIXED BINARY values are integers lined up by
shifts and divisions by powers of two; FLOAT values by the instructions
of their format (`ADDF3`, `MULD2`, `CVTFD`). A floating constant is a
hexadecimal longword with its value in a comment. With A FIXED
DECIMAL(5,2), B FIXED DECIMAL(3,1), C FIXED DECIMAL(7,2), H FIXED
BINARY(15,4), and X FLOAT BINARY(24):

```text
;    5      C = A + B;
	ASHP	#1,#3,TOUR.B(FP),#0,#4,TOUR.$P1(FP)
	ADDP6	#5,TOUR.A(FP),#4,TOUR.$P1(FP),#7,TOUR.C(FP)
;    6      H = 1.6875;
	MOVW	#27,TOUR.H(FP)
;    7      H = H * 2;
	CVTWL	TOUR.H(FP),R0
	MULL2	#2,R0
	CVTLW	R0,TOUR.H(FP)
;    8      X = H + 1;
	CVTWL	TOUR.H(FP),R0
	ADDL2	#16,R0
	CVTLF	R0,TOUR.X(FP)
	MULF2	TOUR.$K3,TOUR.X(FP)
```

B's 12.3 is shifted one digit into a temporary, 1230, so ADDP6 adds
hundredths. H holds 1.6875 as 27 sixteenths; `H + 1` adds 16 sixteenths,
and X is that integer made F_floating and multiplied by `TOUR.$K3`,
`.LONG ^X00003E80`, F_floating's 1/16. A conversion the VAX has no
instruction for, FIXED DECIMAL to or from FLOAT, is a call of PLIGRTL
([chapter 14](#14-pligrtl-the-run-time-library)), and a power or a
mathematical function a call of OTS$ or MTHRTL.

## 14. PLIGRTL, the run-time library

A compiled PL/I program calls **PLIGRTL**, govax's PL/I run-time
library, for the work its own instructions don't do: input and output,
conditions and ON-units, storage, and stopping the program. It is a
shareable image written in MACRO-32, and it is built into govax, so a
program links and runs with no options file and nothing to install:

```text
$ LINK METRIC              ! finds PLIG$ routines in PLIGRTL
$ RUN METRIC               ! maps PLIGRTL.EXE beside METRIC.EXE
```

**Where it is found.** LINK and RUN look for the image where VMS looks for
any shareable image, and take the built-in copy only if they find none:

1. a logical name `PLIGRTL`, naming an image of your own;
2. `SYS$SHARE:PLIGRTL.EXE`, on the system volume;
3. `PLIGRTL.EXE` in the host library directory (`vax.library`);
4. the copy built into govax.

**Building your own.** The system volume holds the library's MACRO
sources, `PLIRTL_VECTOR.MAR`, `PLIRTL_CONTROL.MAR`,
`PLIRTL_STREAM.MAR`, `PLIRTL_CONVERT.MAR`, `PLIRTL_BITS.MAR`,
`PLIRTL_PICTURE.MAR`, `PLIRTL_STRING.MAR`, `PLIRTL_STORAGE.MAR`,
`PLIRTL_CONDITION.MAR`, `PLIRTL_GOTO.MAR`, `PLIRTL_FILE.MAR`,
`PLIRTL_PRINT.MAR`, `PLIRTL_GETLIST.MAR`, `PLIRTL_EDIT.MAR`,
`PLIRTL_RECORD.MAR`, `PLIRTL_ENV.MAR`, `PLIRTL_FILEBIF.MAR`,
`PLIRTL_DATA.MAR`, and `PLIRTL_COMPLEX.MAR`, with the options
file `PLIGRTL.OPT`, in `SYS$SOURCES`. `@SYS$SOURCES:BUILDPLIGRTL`
assembles and links them into a new version of
`SYS$SHARE:PLIGRTL.EXE`, which LINK and RUN then use. To try a
changed library without replacing the system's, build it elsewhere and
point the logical name at it:

```text
$ MACRO PLIRTL_VECTOR
$ MACRO PLIRTL_CONTROL
$ MACRO PLIRTL_STREAM
$ MACRO PLIRTL_CONVERT
$ MACRO PLIRTL_BITS
$ MACRO PLIRTL_PICTURE
$ MACRO PLIRTL_STRING
$ MACRO PLIRTL_STORAGE
$ MACRO PLIRTL_CONDITION
$ MACRO PLIRTL_GOTO
$ MACRO PLIRTL_FILE
$ MACRO PLIRTL_PRINT
$ MACRO PLIRTL_GETLIST
$ MACRO PLIRTL_EDIT
$ MACRO PLIRTL_RECORD
$ MACRO PLIRTL_ENV
$ MACRO PLIRTL_FILEBIF
$ MACRO PLIRTL_DATA
$ MACRO PLIRTL_COMPLEX
$ LINK/SHAREABLE=PLIGRTL/NOSYSLIB PLIGRTL/OPTIONS
$ DEFINE PLIGRTL DUA1:[WORK]PLIGRTL.EXE
```

The first module, the transfer vector, gives every routine an entry at
an offset that never changes, and the options file's `GSMATCH=LEQUAL`
lets a program linked against one version run with any later one. A new
routine gets a new entry at the vector's end, and the minor version goes
up by one.

**Its routines** are named `PLIG$...`. VMS's PLIRTL.EXE, which programs
compiled by DIGITAL's compiler use, names its routines `PLI$...`, so a
system can hold both. The condition values PLIGRTL signals are VMS's
own `PLI$_` values, so a program that tests for one reads the same under
both. Each routine is called by the VAX calling standard (CALLS or
CALLG), so MACRO programs can call them too. Every entry, by its offset
in the vector:

| Routine | Offset | What it does |
|---|---|---|
| `PLIG$VERSION([text])` | 0 | Returns the library's version in R0, the major number in the high word and the minor in the low (^X00010000 for V1.0). Given a string descriptor, it also writes the text `PLIGRTL V1.0` there, padded with blanks or cut short to the string's length. |
| `PLIG$STOP` | 8 | PL/I's STOP statement: ends the image with `$EXIT` and the status SS$_NORMAL, running its exit handlers and closing its files. It writes nothing, unlike FORTRAN's STOP, and never returns. |
| `PLIG$PUT_BEGIN(block)` | 16 | PUT LIST to SYSPRINT as programs compiled before GET did it: block is a longword, the SKIP count (0 for none). Kept so that such a program still runs; the compiler now calls `PLIG$IO_BEGIN`. |
| `PLIG$PUT_ITEM(descriptor)` | 24 | Such a program's LIST item (as `PLIG$IO_PUT`'s). |
| `PLIG$PUT_END()` | 32 | Such a program's PUT's end. |
| `PLIG$CVT_PF(source, target)` | 40 | Converts a FIXED DECIMAL value to FLOAT, rounded once to the target's format: both arguments class SD descriptors, the source's packed (its digits in DSC$W_LENGTH, the negative of its fractional digits in DSC$B_SCALE), the target's of data type F, D, G, or H. The VAX has no instruction between packed decimal and floating, so a compiled program calls this one; it goes through the digits as text (CVTPS, then LIBRTL's OTS$CVT_T_x). |
| `PLIG$CVT_FP(source, target)` | 48 | Converts a FLOAT value to FIXED DECIMAL, its excess fractional digits truncated: the descriptors the other way round. A value with more integral digits than the target has is a decimal overflow trap, SS$_DECOVF (FIXEDOVERFLOW). The digits are the value's exact ones, from LIBRTL's OTS$$CVT_x_T_R8. |
| `PLIG$BIT_MOVE(source, target)` | 56 | A bit string assigned: the source's bits, as many as the target has room for, then zeros to its end. The two may overlap (`S = SUBSTR(S, 2)`); each is a class UBS descriptor. |
| `PLIG$BIT_OP(table, x, y, result)` | 64 | `^`, `&`, and `\|` of bit strings, and BOOL: x and y padded with zeros to the result's length; table, a value, gives the result for each pair of bits as BOOL's third argument does (`&` is 8, `\|` 14, and `^x`, x passed twice, 3). |
| `PLIG$BIT_CMP(x, y)` | 72 | Bit strings compared, the shorter padded with zeros: -1, 0, or 1 in R0. |
| `PLIG$BIT_ANY(x)` | 80 | A bit string tested by IF, DO WHILE, or DO UNTIL: 1 in R0 if any bit is 1. |
| `PLIG$CVT_TEXT(source, target)` | 88 | A number (or a complex value, by the descriptor below) to characters, as [section 6.5](#65-conversions) says; the target class S or VS. A FIXED BINARY value too large for its converted precision is FIXEDOVERFLOW. |
| `PLIG$CVT_FROM_TEXT(source, target)` | 96 | Characters to a number: the string read as an arithmetic constant, blanks allowed at either end, a null or blank string 0; anything else the CONVERSION condition, or with no ON-unit for it ERROR with ONCODE `PLI$_CNVERR`. |
| `PLIG$CVT_BITS_TO_L(bits)` | 104 | A bit string to the FIXED BINARY(31) value it spells, in R0; 2\*\*31 or more is FIXEDOVERFLOW. |
| `PLIG$CVT_L_TO_BITS(value, bits)` | 112 | An integer (a value) to a bit string: its absolute value's binary digits. |
| `PLIG$CVT_BITS_TEXT(bits, text)` | 120 | A bit string to characters, a `0` or `1` for each bit. |
| `PLIG$CVT_TEXT_BITS(text, bits)` | 128 | Characters to a bit string; any character but `0` and `1` is ERROR (`PLI$_CNVERR`). |
| `PLIG$PIC_EDIT(value, block, target)` | 136 | A packed decimal value edited into a picture's characters; block is the compiled picture. A value the picture can't show is ERROR (`PLI$_CVTPICERR`). |
| `PLIG$PIC_VALUE(block, text, target)` | 144 | A picture's characters back to their packed decimal value; characters the picture couldn't have made are ERROR. |
| `PLIG$PIC_VALID(block, text)` | 152 | VALID: 1 in R0 if the characters are ones the picture can make. |
| `PLIG$INDEX(s, c)`, `PLIG$SEARCH(s, c)`, `PLIG$VERIFY(s, c)` | 160, 168, 176 | INDEX (of character or bit strings), SEARCH, and VERIFY: the position in R0. |
| `PLIG$COPY(s, n, result)` | 184 | COPY: n (a value) copies of s, character or bit. |
| `PLIG$TRANSLATE(s, c, d, result)` | 192 | TRANSLATE; d 0 for `TRANSLATE(s, c)`. |
| `PLIG$TRIM(s, e, f, length)` | 200 | TRIM: in R0 how many characters go from the left, and at length how many are left; e and f 0 for `TRIM(s)`. |
| `PLIG$ERROR(code)` | 208 | The ERROR condition where the language raises it beyond the hardware's conditions: `PLI$_ERROR` signaled with the cause (a value: 1 a SELECT with no WHEN true and no OTHERWISE, 3 a label array's element that labels nothing, 4 a function's END reached, 5 a CONTROLLED variable with no generation, 6 no storage for ALLOCATE, 7 FREE of a null pointer, 8 a conversion's bad character, 9 a value a picture can't show, 10 to 17 and 20 a subscript out of range under `/CHECK`, 18 and 19 SUBSTR's under `/CHECK`; 2 is unused). Never returns. |
| `PLIG$ALLOCATE(size)` | 216 | size bytes (a value) of new storage, their address in R0, from LIB$GET_VM. |
| `PLIG$FREE(address)` | 224 | FREE: gives back what `PLIG$ALLOCATE` returned. A null pointer is ERROR. |
| `PLIG$ON(cell, condition, qualifier, on-unit)` | 232 | The ON statement: fills a cell of the calling block's ON-unit table ([chapter 13](#13-the-macro-file)), each argument a value. |
| `PLIG$REVERT(condition, qualifier)` | 240 | The REVERT statement. |
| `PLIG$HANDLER(signal, mechanism)` | 248 | A PL/I block's condition handler, which VMS calls: it finds and calls the block's ON-unit for the condition, or resignals. |
| `PLIG$RESIGNAL` | 256 | `CALL RESIGNAL()`: the ON-unit being run passes the condition on when it ends. |
| `PLIG$ONCODE(argument list)` | 264 | ONCODE() in an ON-unit: the condition's value, or ERROR's cause. |
| `PLIG$ONFILE(argument list, string, length)`, `PLIG$ONKEY(...)` | 272, 280 | ONFILE() and ONKEY(): the characters copied to string, their count stored at length. |
| `PLIG$GOTO(address, frame)` | 288 | A GOTO out of the block, a LABEL value's two longwords: the activations between are ended (`$UNWIND`). Never returns. |
| `PLIG$MAIN_HANDLER(signal, mechanism)` | 296 | The main procedure's handler: its ON-units, then PL/I's default handling ([section 9.6](#96-when-no-on-unit-takes-it-the-main-procedures-default)). |
| `PLIG$FINISH` | 304 | The FINISH condition at the program's end, once: at STOP, the main procedure's RETURN or END, a fatal ERROR, or image exit. |
| `PLIG$IO_BEGIN(state, control, file, skip, line, prompt, format, arguments)` | 312 | Begins a GET or PUT statement ([chapter 10](#10-stream-input-and-output)): state is 96 bytes of the caller's frame the library keeps the statement's progress in; control the statement's bits (PUT, LIST, EDIT, STRING, SKIP, LINE, PAGE, and OPTIONS' choices); file the file's block (or for STRING the string's descriptor); skip, line, and prompt the options' values (prompt a descriptor, or 0); format and arguments EDIT's compiled format list and the vector of its computed arguments. Opens the file if it isn't open, checks the statement may use it, and does PAGE, LINE, and SKIP. |
| `PLIG$IO_PUT(state, descriptor)` | 320 | One item of a PUT: LIST's or EDIT's (with its format item). |
| `PLIG$IO_END(state)` | 328 | Ends a GET or PUT: a PUT to a terminal is written so far, the file is free. |
| `PLIG$OPEN(file, attributes, title, line size, page size, environment, default name, [options])` | 336 | The OPEN statement; options the address of its ENVIRONMENT list, if it has one. |
| `PLIG$CLOSE(file, [options])` | 344 | The CLOSE statement, and its ENVIRONMENT list. |
| `PLIG$IO_GET(state, field, kind)` | 352 | One item of a GET: finds the next field and gives the compiled code its characters' address and length in field (two longwords), R0 1; or R0 0 for a null field or after ENDFILE. kind 1 says the target is arithmetic (a bit string field is then its value in decimal). The compiled code assigns the characters to the target. |
| `PLIG$LINENO(file)`, `PLIG$PAGENO(file)` | 360, 368 | LINENO and PAGENO, in R0. |
| `PLIG$SET_PAGENO(file, n)` | 376 | `PAGENO(f) = n`. |
| `PLIG$READ(file, control, data, key, keyto, options)` | 384 | The READ statement ([chapter 11](#11-record-input-and-output-and-files)): control the statement's bits (INTO or SET, KEY, KEYTO, and its OPTIONS'), data INTO's variable by descriptor or SET's pointer's address, key and keyto descriptors, options the address of a block of the OPTIONS' values (INDEX_NUMBER, FIXED_CONTROL's descriptor, the record ID arrays), each 0 when not given. |
| `PLIG$WRITE(file, control, data, keyfrom, 0, options)` | 392 | WRITE. |
| `PLIG$REWRITE(file, control, data, key, 0, options)` | 400 | REWRITE. |
| `PLIG$DELETE(file, control, 0, key, 0, options)` | 408 | DELETE. |
| `PLIG$DISPLAY(file, structure)` | 416 | CALL DISPLAY: the structure by descriptor. |
| `PLIG$EXTEND(file, blocks)` | 424 | CALL EXTEND. |
| `PLIG$FLUSH(file)` | 432 | CALL FLUSH. |
| `PLIG$NEXT_VOLUME(file)` | 440 | CALL NEXT_VOLUME. |
| `PLIG$REWIND(file)` | 448 | CALL REWIND. |
| `PLIG$SPACEBLOCK(file, blocks)` | 456 | CALL SPACEBLOCK. |
| `PLIG$IO_PUT_NAME(state, name, n, s1, ..., sn)` | 464 | A PUT DATA item's name, before its `PLIG$IO_PUT`: name a descriptor of its fully qualified name, n its subscripts' count, and their values. |
| `PLIG$IO_GET_NAME(state, table, subscripts)` | 472 | A GET DATA's next assignment's name, up to its equals sign, found in the statement's name table (a descriptor of `0A 2X 0IN.PRICE.RETAIL`: each entry its subscripts' count and its name); its subscripts written to eight longwords. Returns the entry's number, or 0 at the statement's semicolon or its input's end. |
| `PLIG$IO_DATA_NAME(state)` | 480 | A GET DATA's subscript outside its dimension's bounds: the assignment's value passed over, and the NAME condition. |
| `PLIG$DATAFIELD(argument list, string, length)` | 488 | DATAFIELD() in an ON-unit: the bad assignment that raised NAME (or a GET STRING's ERROR whose cause is `PLI$_NAME`), as ONKEY's. |
| `PLIG$DATE(string)`, `PLIG$TIME(string)` | 496, 504 | DATE() and TIME(): `yymmdd` or `hhmmssxx` written to the 6 or 8 bytes at string's address (not a descriptor), from `$NUMTIM`. |
| `PLIG$REVERSE(s, result)` | 512 | REVERSE (IBM's): s's characters in reverse order. |
| `PLIG$INDEXR(s, c, n)`, `PLIG$SEARCHR(s, c, n)`, `PLIG$VERIFYR(s, c, n)` | 520, 528, 536 | INDEXR, SEARCHR, VERIFYR (IBM's): INDEX's, SEARCH's, and VERIFY's position searching back from position n, a longword by value; 0 if n is outside 0 to s's length. |
| `PLIG$TALLY(s, c)` | 544 | TALLY (IBM's): how many places in s c starts at, overlapping ones too. |
| `PLIG$DATETIME(string)` | 552 | DATETIME() (IBM's): `yyyymmddhhmmssttt` written to 17 bytes, as DATE's. |
| `PLIG$ONSOURCE(argument list, string, length)`, `PLIG$ONCHAR(...)` | 560, 568 | ONSOURCE() and ONCHAR() (IBM's) in a CONVERSION ON-unit, as ONKEY's. |
| `PLIG$SET_ONSOURCE(argument list, value)`, `PLIG$SET_ONCHAR(...)` | 576, 584 | `ONSOURCE() =` and `ONCHAR() =`: the CONVERSION's text fixed, for the conversion to begin again. |
| `PLIG$CPOWF(x, y)`, `PLIG$CPOWD(r, x, y)`, `PLIG$CPOWG(r, x, y)`, `PLIG$CPOWH(r, x, y)` | 592, 600, 608, 616 | `x ** y` of complex values (IBM's, [section 6.11](#611-complex-data)), each by reference: 0 to a power whose real part is above 0 and imaginary part 0 is 0, any other power of 0 MTH$_UNDEXP; else OTS$POWCC's kind (H: `PLIG$CHPOW`). An F result is in R0:R1, a D, G, or H one written to r. |
| `PLIG$DIVCH(r, x, y)` | 624 | `x / y` of complex H_floating values. |
| `PLIG$CHABS(r, z)`, `PLIG$CHSQRT`, `PLIG$CHEXP`, `PLIG$CHLOG`, `PLIG$CHSIN`, `PLIG$CHCOS` | 632 to 672 | ABS, SQRT, EXP, LOG, SIN, and COS of a complex H_floating value, which MTHRTL hasn't, from its H_floating real functions. |
| `PLIG$CHPOWJ(r, x, n)`, `PLIG$CHPOW(r, x, y)` | 680, 688 | A complex H_floating value to an integer (a longword by reference) and to a complex value. |

A complex value's conversions and LIST and DATA items are by a descriptor
of govax's own class, 192 (one the calling standard leaves to users): a
longword of length 0, data type 0, and the class, then the real part's
class SD descriptor and the imaginary part's. `PLIG$CVT_TEXT`,
`PLIG$CVT_FROM_TEXT`, and `PLIG$IO_PUT` take it.

**Files** are PLIGRTL's file control blocks, one per file, made at
its first opening and kept; [chapter 10](#10-stream-input-and-output)
describes what a program sees of them: SYSPRINT and SYSIN, OPEN and
CLOSE, print files' records and pages, LIST's layout, and the format
items. A LIST item is written as PL/I converts it to a character string
(the 1983 manual's A.3.1): a FIXED DECIMAL(p) value as p+3 characters, a
FIXED BINARY(p) one as FIXED DECIMAL(1+CEIL(p/3.32)), a FLOAT one with
one digit before the point and its exponent, as
[section 6.5](#65-conversions) shows.

```text
$ TYPE SQUARES.PLI
SQUARES: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31);
    DO I = 1 TO 3;
        PUT SKIP LIST(I, I*I, 'squared');
    END;
END SQUARES;
$ RUN SQUARES
             1               1  squared
             2               4  squared
             3               9  squared
```


## 15. What /OPTIMIZE does

`/OPTIMIZE`, the PLI command's default, makes a program run in fewer
instructions and touch memory less, without changing what it prints.
`/NOOPTIMIZE` turns it off. The MACRO file's header names the passes
that ran:

```text
; Optimized by /OPTIMIZE's passes: rotate, forward, linkage, forward, common subexpressions, loop invariants, forward, loop
; invariants, forward, strength reduction, registers, peephole, branches
```

### 15.1 What it does

Take a matrix product of 40-by-40 FIXED BINARY(31) arrays:

```pli
DO I = 1 TO 40;
    DO J = 1 TO 40;
        DO K = 1 TO 40;
            C(I, J) = C(I, J) + A(I, K) * B(K, J);
        END;
    END;
END;
```

Without `/OPTIMIZE`, the inner loop is 14 instructions a trip: four
subscripts computed from I, J, and K in memory, and the loop's own test,
branch, step, and jump. With it, the inner loop is six, its variables in
registers and closed by one `AOBLEQ`, and the program runs 57% fewer
instructions:

```text
MATMUL.$3:
        ADDL3   R9,R6,R0                ; I*40 + K, I*40 kept in R9
        MULL3   R6,#40,R1               ; K*40 + J
        ADDL2   R7,R1
        MULL3   MATMUL.A-164(FP)[R0],MATMUL.B-164(FP)[R1],R0
        ADDL2   R0,MATMUL.C-164(FP)[R8] ; C(I, J), its subscript in R8
        AOBLEQ  #40,R6,MATMUL.$3
``` What the optimizer does:

- **Loops test at the bottom.** A DO's test moves below its body, a copy
  goes on the way in, and the step and test become `AOBLEQ`, `SOBGTR`, or
  `ACBL` (the last for a `BY` of a variable step).
- **Values are carried forward.** A constant or a copy stored into a
  variable is used in place of reading it back. A branch it settles
  becomes a jump, and code nothing reaches goes.
- **Procedure calls cost less.** A parameter is read through the argument
  list (`@4(AP)`), the static link is saved and passed only where
  something uses it, and a longword function's value goes straight to R0.
- **Values computed twice are computed once**, and what every trip of a
  loop computes the same is computed before the loop.
- **Element offsets step with their loops.** A packed decimal or
  character element's byte offset is stepped with the loop rather than
  multiplied on every reference.
- **The variables loops use most are kept in registers**, R6 to R11.
- **PL/I's own forms are shorter:**
  - a whole bit array given `'1'B` is filled a byte at a time;
  - a `BIT(1)` test is one `BBS` or `BBC`;
  - a one-character comparison is `CMPB`;
  - `S = S || C` appends to S in place.
- **Branches are made short where they reach**, and single instructions
  are given their short forms.

### 15.2 What it doesn't change

The optimizer follows PL/I's rules, so a correct program prints the same
either way, conditions included. In particular:

- **A parameter may share storage with anything the caller can name.**
  PL/I's argument is the caller's own storage, so the optimizer never
  assumes that two names reach different variables, or that a call
  leaves a parameter alone.
- **An ON-unit sees the latest values.** A variable an ON-unit can read
  is in memory whenever a condition can be raised, and nothing that can
  raise a condition moves past an assignment to one. So an ON-unit sees
  what it would have without `/OPTIMIZE`.
- **Nothing that can fail moves onto a path where it wouldn't have run.**
  A division in a loop that makes no trips, or in a branch not taken,
  still isn't done. A computation the program asks for twice may be done
  once, and so raise its condition once.
- **Storage something else can reach stays in memory.** That covers a
  variable whose address the program takes (passes by reference to
  another procedure or a system service, or names in ADDR), STATIC and
  EXTERNAL data, and based storage. Such storage is never kept in a
  register or read once for a whole loop, so an AST routine that changes
  it is seen. A variable changed only by an AST, which the program never
  passes or names in ADDR, is the one case to watch: pass its address
  where the AST is set up, as a $QIO's AST parameter does, and it is
  safe.

### 15.3 Debugging optimized code

A variable kept in a register is in the routine's storage map with its
register, `kept in a register`, and its frame slot may not hold its
value. A statement's code may have moved into a loop's preheader. To
follow a program a statement at a time, compile it `/NOOPTIMIZE`.

## 16. Listings and debugging

### 16.1 The listing

`PLI/LIST` writes a listing of the compilation. Each page has a two-line
heading: the external procedure's name (and a `%TITLE`), the time of the
compilation, the compiler, and the page; the procedure's IDENT (`V001`
without one) and a `%SBTTL`, the source file's date and name, and its
source page, counted by the form feeds in the file. Then each line read,
those of `%INCLUDE` files too (with `/SHOW=INCLUDE`), with its number in
the compilation (the number messages, the traceback, and the debugger
give), its nesting level, a notation, and its text; each message is under
the line it is about, pointing at its column:

```text
SQUARES                                                         1-DEC-2026 19:48:12  GOVAX PL/I V1.0-...           Page 1
V001                                                            1-DEC-2026 19:48:09  DUA1:[WORK]SQUARES.PLI;1 (1)

    1     |  /* Squares of the first few numbers. */
    2   1    SQUARES: PROCEDURE OPTIONS(MAIN);
    3            %REPLACE LIMIT BY 5;
    4   1        DECLARE (I, TOTAL) FIXED BINARY(31);
    5
    6   1        TOTAL = 0;
    7   2        DO I = 1 TO LIMIT;
    8   2            PUT SKIP LIST(I, I*I);
    9   2            TOTAL = TOTAL + I*I;
   10   2        END;
   11   1        PUT SKIP LIST('Total', TOTL);
                                        ^
%PLIG-W-IMPLICIT, TOTL is used but never declared, and is FIXED BINARY(31) AUTOMATIC
   12   1    END SQUARES;

%PLIG-I-SUMMARY, Completed with 0 error(s), 1 warning(s), 0 informational message(s)
```

- **The level** is 1 in the external procedure and one more inside each
  internal procedure, begin block (an ON-unit's too), and DO group; a
  block's or group's first statement and its `END` are at the level of
  what they hold. A line where no statement starts (a comment, a
  statement's second line, a preprocessor statement) shows none.
- **The notation** is `|` for a line holding only a comment, `*` for text
  the preprocessor passed over (`%IF`'s other branch), `P` for a line of
  a preprocessor procedure, and `I` for a line of a `%INCLUDE` file. A
  line with several shows the first of `*`, `P`, `I`, `|`.
- **`/SHOW=STATISTICS`** ends the listing with each pass's time and what
  it made (tokens, statements, IR blocks, instructions), the lines
  compiled, and the rate.
- **`/SHOW=NOSOURCE`** or `%NOLIST_SOURCE` leaves lines out, but never a
  line a message is about.
- **`/SHOW=TRACE`** and **`/SHOW=EXPANSION`** show the preprocessor's
  replacements under each line that has one. A `T` line is one
  replacement, outermost first: the name, and the text it became, a name
  in that text replaced in turn shown by its name (and given a `T` line
  of its own). The `E` line is the line as the parser reads it, every
  replacement made, its tokens separated by blanks. With `W` a
  preprocessor variable whose value is `'MAX - 1'` and `%REPLACE MAX BY
  6;`:

  ```text
      5   2        DO I = 1 TO W;
            T  W -> MAX - 1
            T  MAX -> 6
            E  DO I = 1 TO 6 - 1;
  ```

### 16.2 The storage map and the cross reference

`/SHOW=MAP` ends the listing with the storage map, on a page of its own:
for each block (the declarations outside every procedure first, if
there are any, then each procedure and the blocks in it, in the order
written), each name it declares with its storage class, its size (in
bytes, `by`, or for an unaligned bit string's member in bits, `bi`; none
when only the running program knows it), the line it's declared on, and
its other attributes, in lower case. A structure's members are indented
under it, each one's attributes starting with its offset in the major
structure; in a structure whose members' sizes are found when its block
starts (5.5), a member after one of those is placed from that member's
end (`offset 0 by after MID`). A map is made only of a compilation
without errors. For
`SHAPES.PLI`:

```pli
SHAPES: PROCEDURE OPTIONS(MAIN);
    DECLARE 1 POINT STATIC,
              2 X FIXED BINARY(31),
              2 Y FIXED BINARY(31),
              2 FLAGS BIT(3);
    DECLARE NAMES(3) CHARACTER(10) VARYING INITIAL('A', 'B', 'C');
    DECLARE I FIXED BINARY(15);

    DO I = 1 TO 3;
        POINT.X = I;
        CALL SHOW(NAMES(I));
    END;

SHOW: PROCEDURE(S);
    DECLARE S CHARACTER(*) VARYING;
    BEGIN;
        PUT SKIP LIST(S, X);
    END;
END SHOW;
END SHAPES;
```

the map's first block is:

```text
Procedure SHAPES, on line 1

  Identifier Name                  Storage         Size  Line  Attributes
  ---------------                  -------         ----  ----  ----------
  POINT                            static          9 by     2  structure
    X                                              4 by     3  offset 0 by, fixed binary(31)
    Y                                              4 by     4  offset 4 by, fixed binary(31)
    FLAGS                                          3 bi     5  offset 8 by, bit(3) unaligned
  NAMES                            automatic      36 by     6  dimension(1:3), character(10) varying, initial
  I                                automatic       2 by     7  fixed binary(15)
  SHOW                             constant                14  entry
```

A begin block (and an ON-unit) is named `BEGIN%n`, n the line it starts
on, as the traceback names it. After the blocks come the **psect
synopsis** (the object's program sections, their sizes, and their
attributes; none with `/NOOBJECT`), the **procedure definition map**
(each block's line and name, indented by its nesting), and the
**command line**.

`/CROSS_REFERENCE` puts each block's cross reference after its map: each
name it declares, labels too, in alphabetical order, a structure's
members after it, with the line it's declared on (`D`), each line that
assigns it (`A`: an assignment's target, a DO's control variable, a
GET's target, ...), and each line that uses it; a qualified reference,
`POINT.X`, uses `POINT` too. A block with no names has none. The cross
reference is made after errors too, as far as the compiler got.

```text
Cross reference for Procedure SHAPES, on line 1  (D declared, A assigned, a blank is used)

  I       variable         7D   9A   10   11
  NAMES   variable         6D   11
  POINT   variable         2D   10
  X       member of POINT  3D   10A  17
  Y       member of POINT  4D
  FLAGS   member of POINT  5D
  SHOW    entry            14D  11
```

### 16.3 /CHECK

Without `/CHECK`, a subscript outside its array's bounds, or a SUBSTR
outside its string, reaches whatever storage is there, as the manual
allows. Compiled with `/CHECK`, the program checks each one it computes
when it runs (a constant subscript out of range is a compile-time
error anyway), and raises ERROR with ONCODE saying which:

- **`PLI$_SUBRANGEn`**, n the dimension (1 to 8): a subscript outside
  its bounds, an array with `*` bounds checked against its argument's.
- **`PLI$_SUBSTR2`**: SUBSTR(s, i, j)'s i isn't between 1 and LENGTH(s)+1
  (i just past the end gives an empty string).
- **`PLI$_SUBSTR3`**: j is negative, or runs past s's end (more than
  LENGTH(s)-i+1).

An ERROR ON-unit can name the cause and go on (9.7); without one the
program ends with the condition's messages and a traceback naming the
line. The checks cost a few instructions each, so `/CHECK` is for
finding a fault, the usual build left without it. The MACRO file's
header says when they are in.

```pli
DECLARE PLI$_SUBRANGE1 GLOBALREF FIXED BINARY(31) VALUE;
ON ERROR BEGIN;
    IF ONCODE() = PLI$_SUBRANGE1 THEN PUT SKIP LIST('no such entry:', I);
    GOTO NEXT;
END;
```

### 16.4 /MACHINE_CODE

`/MACHINE_CODE` lists the code the compiler made: each instruction's
offset in its psect, the bytes it assembled to, and its MACRO text, as
the MACRO file has it. Interspersed (the default), a line's code is under
it, wherever the code is in the object: a begin block's code is a
routine of its own, after its parent's, but is listed under the block's
own lines. `=BEFORE` and `=AFTER` put all the code, in the object's order,
before or after the source, each run of a line's code under that line's
number. `%NOLIST_MACHINE` leaves out the code of the lines after it, until
`%LIST_MACHINE`.

```text
   10   2            POINT.X = I;
             00000036  32 AD D6 56                      CVTWL   SHAPES.I(FP),R6
             0000003A  D0 56 EF 00 00 00 00             MOVL    R6,SHAPES.POINT
```

A reference another module or psect settles (`SHAPES.POINT` here) shows
zeros, as MACRO's listing does: LINK fills it in. With `/NOOBJECT`, the
code is still assembled for the listing, and no object is written.

### 16.5 Debugging

A program compiled with `/DEBUG` and linked with `/DEBUG` runs under the
debugger (`RUN` with the image linked so, or `RUN/DEBUG`), which knows its
PL/I lines, its blocks, and its variables by their names and types. The
session's language is MACRO, as the module's is, in hexadecimal; `SET
LANGUAGE PLI` makes the radix decimal and a period in a name a structure's
member, as PL/I's are. A routine is broken at by its PL/I name (`SET
BREAK SHOW`, a begin block's `BEGIN%16`), by a path of the blocks around
it (`SHAPES\SHOW`, or under `SET LANGUAGE PLI` `SHAPES.SHOW`), by its
MACRO name (`SHAPES.SHOW`, before `SET LANGUAGE PLI`), or by its line
(`SET BREAK %LINE 14`). A name two blocks have (two procedures' own `X`)
is the one PL/I's scope finds from where the program is stopped, else
the first in the program. With `SHAPES.PLI` the program of 16.2:

```text
$ PLI/DEBUG SHAPES
$ LINK/DEBUG SHAPES
$ RUN SHAPES

         GOVAX DEBUG

%DEBUG-I-INITIAL, Language: MACRO, Module: SHAPES
DBG> SET BREAK SHAPES.SHOW
DBG> SET LANGUAGE PLI
DBG> GO
break at routine SHAPES\SHAPES.SHOW
PL/I line 16: BEGIN;
   148:         MOVL    FP,R1
DBG> EXAMINE S
S:      'A'
DBG> EXAMINE POINT
POINT.X:        1
POINT.Y:        0
POINT.FLAGS:    '000'B
DBG> EXAMINE NAMES(2)
NAMES(2):       'B'
DBG> DEPOSIT X = 5
DBG> STEP/INTO
stepped to SHAPES\SHAPES.SHOW.BEGIN$16\%LINE 17
PL/I line 17: PUT SKIP LIST(S, X);
   192:         PUSHL   #0
DBG> EXAMINE X
X:      5
```

- **Names.** A bare name is the variable of the block the program is in,
  or of the block around that, by PL/I's scope, reached through the
  block's static link; `SHOW\S` names the block (a procedure by its name,
  a begin block or an ON-unit as `BEGIN%n`, n its line). `POINT.X` is a
  member, or `X` alone when it names one member; `A(2,3)` an element (the
  subscripts may stand anywhere, `A(2).B` being `A.B(2)`), `A(1:3)` a
  range, `A` every element in storage order; `P->B` a based variable at
  the address in `P`, and a BASED variable alone is found through its
  declared pointer. A pointer may itself be reached through one:
  `P->NODE.KID->NODE.KIND` is NODE at the address in the KID of the NODE
  `P` points to. A BASED template with no pointer of its own is examined
  only through `P->`. Names declared outside every procedure, as an
  include file's are, are known in every procedure of the file, unless a
  procedure declares the name again, a structure's member name too:
  `E` is the procedure's own `PS.E`, not the file's `FS.E`.
- **Values** are shown as PL/I's: FIXED DECIMAL with its point, a string
  and a PICTURE in quotation marks (a VARYING string at its current
  length), a bit string as `'1010'B`, a POINTER as an address, a
  structure member by member, a complex value as its real part, its
  imaginary part signed, and I (`7-3I`; [section
  6.11](#611-complex-data)). `DEPOSIT` reads a value as the variable's
  type; a whole array or structure, a LABEL, ENTRY, FILE, or AREA can't
  be deposited into or examined. A PICTURE takes a number, edited by the
  picture as an assignment edits it (`DEPOSIT PIC9 = 7.5` makes a
  `'999V99'` picture's characters `'00750'`), or characters in quotation
  marks the picture could have made; a value it can't show is
  `%DEBUG-E-IVALOUTBNDS`. A complex variable takes `a+bI`, `bI`, or `a`,
  each part read as its type (an exponent in a part isn't taken by the
  command line). `EVALUATE` shows what a variable holds, and a
  name inside an expression (`A(I-1)`) is its value.
- **Lines.** A stop shows the PL/I line above the MACRO line. `STEP` goes
  a PL/I line at a time, past the rest of a line's code wherever it is,
  `STEP/INTO` into a begin block or a procedure at its first statement,
  and a break at a routine stops at its first statement, after the code
  that sets up its parameters. `%LINE n`, `SET BREAK/LINE`, `SHOW CALLS`,
  `TYPE`, and `EXAMINE/SOURCE` count PL/I lines, as the listing numbers
  them.
- **Scopes.** A recursive procedure's variables are its activation's:
  `SET SCOPE` picks the call level a bare name means.
- **`SHOW SYMBOL/TYPE`**, under `SET LANGUAGE PLI`, lists PL/I names with
  their attributes, `/ADDRESS` where each is kept.
- **Extents known only when the program runs.** An array whose bounds
  are computed when its block starts is found by the descriptor the
  block made, its bounds its own: `EXAMINE A(2,3)`, `EXAMINE A`,
  `DEPOSIT`, and an array of structures' elements and members. So is an
  array of strings whose length is computed (`DECLARE SA(2)
  CHARACTER(N)`), and a parameter with `*` bounds by its argument's
  descriptor, in FORTRAN's column order when the argument is a FORTRAN
  array. A string whose length is computed has that length, and a
  structure whose members' sizes are computed (5.5) shows each member
  where the block's entry put it.
- **CONTROLLED** variables are their newest generation (`EXAMINE C`
  after two ALLOCATEs shows the second); one with no generation is
  `%DEBUG-W-NOTALLOC`. **DEFINED** variables are found at their base,
  moved on by a constant POSITION.
- **Not known** to the debugger: a BASED array of computed bounds, a
  structure with a REFER'd array in it, and a DEFINED variable whose
  base is through a pointer, has computed subscripts (an iSUB's among
  them), or is a member of an array of structures, or whose POSITION is
  computed. Compile with `/NOOPTIMIZE` to follow the code most easily:
  under `/OPTIMIZE` a value may be kept in a register (which EXAMINE
  reads, an outer block's or an outer call level's from where the call
  saved it), and a statement's code moved.

## 17. Differences from VAX-11 PL/I

The choices the compiler and PLIGRTL make where the manuals are silent,
and what VAX-11 PL/I has that govax's doesn't. No VAX-11 PL/I compiler
was at hand to compare with, so each choice below is govax's reading of
the manuals (DIGITAL's, and IBM's where DIGITAL's say nothing), not a
copy of what DIGITAL's compiler did.

What a real VAX *could* check, it did: every program in govax's test
corpus, and PCALC, compiled by govax's PLI to MACRO, then assembled and
linked by VMS 7.1's own MACRO and LINK against a PLIGRTL built there from
its sources, ran on VMS with the output govax's run gives. What still
differs is listed with `TestPLI137Oracle` (`internal/console`); the one a
program sees is the text of a run-time message: the message's
identification (`%PLI-F-ENDFILE`) and its condition value are VMS's, but
its text is govax's own, where VMS's comes from PLIMSG.EXE
(`PL/I ENDFILE condition on file 'B'.`).

The choices:

- **A clean compilation says nothing.** The closing `%PLIG-I-SUMMARY` is
  written only when the compiler reported something, as MACRO and LINK
  are silent when all is well. The manuals show only compilations that
  had messages.
- **A comment or string still open at a file's end** is an error at its
  start (`UNCLOSEDCOMMENT`, `UNCLOSEDSTRING`) and stops at that file's
  end. It never runs on into a file joined to it with `+`.
- **`% INCLUDE`**, with blanks between the `%` and the keyword, is
  accepted, as IBM's PL/I accepts it.
- **Two apostrophes split by a line end** are one string's end and
  another's start, not an apostrophe inside one string.
- **Calls to other languages.** An internal procedure passed by value
  (an AST routine, a FORTRAN callback) must use nothing of the blocks
  around it (`NOLINK`): the routine that calls it can't supply the static
  link, and govax makes no run-time code to carry one. A bit-string
  variable passed to ANY must be ALIGNED, as the manual says of every
  by-reference bit string; PL/I procedures' own BIT(n) parameters take a
  bit string on a byte boundary by reference. `OPTIONS(VARIABLE)` allows
  fewer arguments than descriptors as well as more, and an argument left
  out anywhere in the list (a zero longword); without it, leaving one out
  is an error (`OMITTEDARG`), the User's Guide's 14.5.2 saying "there can
  be no optional parameters to a PL/I procedure".
- **STOP's status.** `PLIG$STOP` ends the image with SS$_NORMAL; the
  manuals give no status. A main procedure with RETURNS, of a type
  returned in R0, ends with its RETURN's value; one returning a type
  through a hidden argument isn't accepted (it would have nobody to give
  the value to). STOP signals FINISH first, as the manual says.
- **Derived precision.** The VAX manuals don't say how precise the
  result of an operator is (they give it only for the built-ins). govax
  uses IBM's PL/I's tables ([section 6.4](#64-the-type-of-a-result)):
  the ANSI rules for unscaled FIXED BINARY and for FIXED DECIMAL, IBM's
  own for scaled FIXED BINARY, which ANSI's rules forbid. So with `I`
  FIXED BINARY(15), `I+1` is FIXED BINARY(16), which shows in PUT LIST's
  widths; and FIXED division keeps as many fractional digits as 31 leave
  room for, which makes `25 + 1/3` FIXEDOVERFLOW. A comparison's operands
  are lined up as `+` would line them up.
- **FIXED arithmetic's edges.** A product whose precision the 31-digit
  cap reduced keeps the digits the cap leaves, after it is computed
  exactly; one whose exact value needs more than 31 digits (or 31 bits)
  is FIXEDOVERFLOW, though the truncated result would fit. A decimal
  division whose scale would be negative (FIXED DECIMAL(31) / (5,5)) is
  given scale 0, so its quotient may be FIXEDOVERFLOW. A scaled FIXED
  BINARY product's scale is at most its precision, and any FIXED BINARY
  scale at least -31. A comparison whose shifted operand doesn't fit a
  longword is FIXEDOVERFLOW, though its answer is plain.
- **No H_floating without `/G_FLOAT`.** Table 8-3 allows H_floating only
  under the qualifier; without it FLOAT BINARY past 53 and FLOAT DECIMAL
  past 15 are made 53 and 15, D_floating, with the warning `FLOATPREC`.
  FLOAT BINARY(113)'s decimal precision, 35 by Appendix A's formula, is
  made 34, FLOAT DECIMAL's limit.
- **Constants convert from their text.** A constant used in an operation
  is rounded once, from its exact value, to the operation's format, not
  first to its own type's: `X + 0.1E0` with X D_floating adds the
  D_floating tenth. A floating constant's precision counts a leading zero
  of its mantissa (`0.1E0` is FLOAT DECIMAL(2)), as a FIXED one's does.
- **A scaled decimal value meeting FIXED BINARY** is an error,
  `MIXEDSCALE`, everywhere, a DO loop's test included (`DO I = 1 TO 2.5`
  with I FIXED BINARY), as 8.2.2.3 says; IBM's PL/I would convert.
- **Conversions.** An assignment converts its value straight to the
  target's type, not through Appendix A's intermediate precision, which
  is used only for a value with no target. A FLOAT value made scaled
  FIXED BINARY is multiplied by 2^q in floating point first, so a far too
  large one is OVERFLOW rather than FIXEDOVERFLOW. A FLOAT value that
  truncates to zero in FIXED DECIMAL is +0. A FIXED BINARY value given a
  smaller binary precision by BINARY or FIXED isn't narrowed until it is
  stored, and its storage, not p, judges it.
- **A DO loop's start, limit, and step** may be of any arithmetic type and
  aren't integer contexts: an integer variable with a FLOAT limit is
  compared in the derived type, so `DO I = -5 TO -2.5E0` stops after -3.
- **Exponentiation** follows IBM's special cases ([section
  6.6](#66-exponentiation)), as the VAX manual gives none: `x ** 0` and a
  power past 31 digits are FLOAT, and a signed exponent (`X ** -1`) isn't
  an unsigned constant. A power or function of constants that MTHRTL
  would fail on (`0E0 ** -1`, `SQRT(-1E0)`) compiles and fails when it
  runs; a FLOAT ** FLOAT power of constants isn't computed while
  compiling.
- **Built-ins.** ROUND takes only a scaled FIXED DECIMAL value or a
  picture, as 19.2 describes it. FIXED's precision is
  required (19.2 says both). MAX and MIN take two arguments, as Table
  19-1 has them. SIGN is FIXED BINARY(31). ADD and MULTIPLY compute in
  the derived type first, then convert to (p,q). A decimal DIVIDE whose
  shifted dividend needs more than 31 digits is FIXEDOVERFLOW, as `/`
  is; a binary DIVIDE's result is judged by its storage. `MOD(x,0)` is x
  converted to MOD's type, which may be FIXEDOVERFLOW. DECIMAL of FLOAT
  BINARY(24) is FLOAT DECIMAL(8), D_floating, by Appendix A's formula. A
  mathematical function of a FIXED argument is FLOAT of the argument's
  precision, so `SQRT(2)` is FLOAT DECIMAL(1) and is written in one
  digit.
- **PUT LIST of FLOAT DECIMAL(1)** has a point and no digit after it
  (` 2.E+10`), the manual's "a decimal point, p-1 fractional digits" read
  as written. A scaled FIXED BINARY value is written as Appendix A
  converts it to FIXED DECIMAL: FIXED BINARY(15,4)'s 1.6875 as `1.68`.
- **A descriptor's scale.** The class SD descriptors the compiler passes
  PLIGRTL give a FIXED DECIMAL value's scale as the calling
  standard's power of ten, -q, and a scaled FIXED BINARY value's as -q
  with the binary-scale flag (DSC$V_FL_BINSCALE).
- **`&` and `|` in a test** stop as soon as the answer is known: in
  `IF B ^= 0 & A/B > 2`, `A/B` isn't computed when `B` is 0. The manual
  (12.3) allows either way.
- **PUT LIST's layout** where the manual is silent: at least one blank
  between items, the next item at the next tab stop past it; the first
  output of a run beginning line 1, with no blank line before it; a
  FIXED BINARY value with more digits than its precision's width written
  whole, the item that much wider; a line a SKIP began and nothing was
  put in not written at image exit.
- **A replication factor** (`(3)'AB'`) is at most 32,767.
- **The string built-ins.** COPY of a negative count, and HIGH, LOW,
  CHARACTER, and BIT of a negative length, give a null string (19.2 asks
  for 0 or more). A string of a computed length (a `CHARACTER(*)`
  function's, COPY's of a computed count) may stand in an expression, a
  test, or an argument, but not yet in a declaration's extents or a DO's
  limits ([section 7.7](#77-functions)). INDEX of a bit string
  and a character string compares characters, the bits made 0s and 1s,
  as a comparison does.
- **Pictures.** A picture is edited by the VAX's EDITPC with a pattern
  made from it when compiling, then two fix-ups (Y's zeros, and T, I, and
  R's letters), all in PLIGRTL so that assignment and PUT LIST share
  them. With no digit position that is always shown (only Z, `*`, and a
  drifting string), a value of zero is all blanks (or asterisks). A value
  is read back from a picture by reading each digit position's digit and
  requiring that the value edit back to the same characters, which is
  VALID's own rule, so the two never disagree. A picture may edit to at
  most 255 characters. A negative constant given a picture that can't
  show a sign is a warning (CONSTCONV) and fails when the program runs.
- **Bits and numbers.** A number's bit string has IBM's lengths (p-q,
  ⌈3.32·(p-q)⌉, p, ⌈3.32·p⌉, at most 31), which the 1983 manual's own
  example needs, though its Appendix A says only "a maximum precision of
  31". A number's conversion to bits starts from FIXED BINARY(31), so a
  value of 2³¹ or more is FIXEDOVERFLOW. Every character of a string given
  to a bit string is checked, those the target cuts too.
- **Strings and numbers.** A number converts to the characters PUT LIST
  writes for it, so the two never disagree, except that a FIXED BINARY
  value too wide for its converted precision is FIXEDOVERFLOW in a
  conversion and a wider item in PUT LIST. A string read as a number may
  have blanks only at its ends, as IBM's PL/I allows; a string too large
  for a FLOAT target is the ERROR condition with `PLI$_CNVERR`, as a
  string that isn't a number is. Implicit conversions between
  numbers, characters, and bits are warned of (ASSIGNCVT, INITCVT,
  NOTARITH), those between two arithmetic types are not; a comparison of a
  number with a string is an error (BADCOMPARE), where IBM's PL/I would
  convert the string.
- **An undeclared name** is FIXED BINARY(31) AUTOMATIC, and one declared
  with no data type (`DECLARE X STATIC;`) FIXED BINARY(31), as the
  manual's defaults make them, with a warning (`IMPLICIT`, `DEFAULTED`).
- **`101B`**, a binary constant some PL/I compilers have, isn't VAX-11
  PL/I's (the 1983 manual's 8.2.1); it is an error, `NOBINCONST`.
- **Program sections.** STATIC variables are in the User's Guide's
  sections (its Table 18-2) but two: INTERNAL READONLY variables are in
  `$PDATA`, beside the compiler's constants, not `$CODE`; and a GLOBALDEF
  variable without a section of its own is in `$DATA` with `$DATA`'s
  INTERNAL STATIC attributes (the table gives `$DATA` two sets, which one
  module can't have). An EXTERNAL variable's section is on a longword.
- **VALUE.** A VALUE variable must be a FIXED BINARY scalar (its value is
  a global symbol's, a longword). With GLOBALDEF it must have one
  INITIAL value, a constant, which becomes the symbol's
  (`VALUEINIT`); the User's Guide's 15.2.2 shows `GLOBALDEF ... VALUE
  INITIAL(10)` but its page of rules is lost. Assigning to a VALUE or
  READONLY variable is an error, `NOTWRITABLE`, and two GLOBALDEF
  declarations of one name in a compilation are `GLOBALTWICE`.
- **Structures are packed.** A member starts at the next free byte, an
  unaligned BIT member at the next free bit, with no padding for
  alignment; a union's size is its largest member's; a structure that
  isn't all unaligned bits is a whole number of bytes. The manuals never
  state the rule, but the User's Guide's `$STSDEF` (16.1) and the 1983
  manual's REFER figure (10.2.2.2) lay structures out this way. A
  structure standing alone, and an EXTERNAL variable's section, is on a
  longword; any other variable on its type's own boundary (a word for
  FIXED BINARY(15), a byte for CHARACTER).
- **Bounds.** A lower bound equal to the upper is allowed (`(5:5)`, one
  element; the manual's 10.1.1 says "less than"); one greater is
  `BOUNDORDER`.
- **A constant subscript out of range** is an error when compiling,
  `SUBRANGE`. VAX-11 PL/I leaves it undefined without `/CHECK`.
- **Structures' names.** Two members with the same name directly under one
  structure are an error, `DUPMEMBER`: they could never be told apart.
  (The same name under two different substructures is fine.) A level-1 name with no members is a plain
  variable. A member can't be declared INTERNAL (`MEMBERATTR`), as it
  can't be EXTERNAL.
- **LIKE** follows IBM's PL/I where the 1983 manual is silent: the name
  given LIKE may have no members of its own (`LIKEMEMBERS`), and LIKE
  copies the members but not a UNION on the structure named. It copies
  every member attribute, INITIAL lists included (10.2.2.1).
- **INITIAL.** A list whose iteration factor is computed stops at the last
  element, quietly (the manual says only that VAX-11 PL/I checks at run
  time). INITIAL on two members of a STATIC union is written as entry
  code for an AUTOMATIC one would leave it: the later member's bytes win.
- **EXTERNAL agreement.** Two declarations of an EXTERNAL name in one
  compilation must both have the same INITIAL list, compared as written,
  or one may have none (`EXTINITIAL`; 9.4); a GLOBALDEF and an EXTERNAL
  declaration of a name are held to agree like any two.
- **An undeclared parameter** is FIXED BINARY(31), with `PARAMIMPLICIT`,
  as an undeclared variable is.
- **Contextual declarations** are only those the 1983 manual gives
  (labels, entry constants, SYSIN and SYSPRINT in a FILE option, built-in
  functions used with arguments); IBM PL/I's others (a name in a FILE
  option, a BASED variable's pointer) must be declared.

- **The preprocessor works on tokens.** A variable's or procedure's
  value is read as program text of its own and put in place of the name,
  never pasted to the text beside it (IBM PL/I's `A%;C` has no
  counterpart); a value with an unclosed string or comment, or a `%`, is
  an error, `PREPVALUE`.
- **`%ELSE` keeps its `%`** in program text, a bare `ELSE` being the
  program's; within the `%IF` statement `THEN` and the action's first
  word may drop theirs (`%IF A %THEN DO;`).
- **A procedure sees only its own names**: its parameters and the
  variables it declares, as the manual's 20.2.3.18 says; a variable
  declared outside it is `PREPUNDECL` there. It is active, with RESCAN,
  once defined (the manual's APPEND example needs that), and a parameter
  its body doesn't declare is CHARACTER.
- **An active BIT variable** in program text is a bit-string constant,
  `'1010...'B`, as a FIXED one is its number.
- **A `%REPLACE` name** stands for its constant in preprocessor
  expressions too.
- **`PREPTRUNC`** warns when a value is cut to fit a variable or a
  procedure's RETURNS type, where PL/I's own assignment says nothing.
- **`ERROR()`, `WARN()`, and `INFORM()`** count only messages of your own
  (`%ERROR` and the rest), as Table 20-2 says; the manual's 20.2.4.1 and
  20.2.4.2, which say "warning", are its own slip.
- **Limits.** A use's replacements stop 50 deep (a value holding its own
  name), calls 200 deep, and a compilation's procedures after a million
  statements, each with a message.
- **`LINE()` in an `%IF`'s test** is the line of its `%THEN`; in program
  text, the line of the call's `)` (or, for a STATEMENT procedure, its
  semicolon).
- **`/VARIANT`'s value** is in capitals unless quoted, as DCL takes any
  value; quoted, it is as typed.
- **The manual's `%DEACTIVATE` example** (20.2.3.4) is wrong as printed:
  it assigns to B while B is still an active preprocessor variable, which
  makes `2 = 900;`. Deactivate B first, as ACTIVATE.PLI (4.5) does.
- **Stream I/O's layouts.** LIST items in a print file start at a tab
  stop at least one blank past the last item. F and E round half away
  from zero (IBM's rule); E(w,d) has d+1 significant digits and its
  exponent as LIST writes one; a field too narrow is cut, as 17.3.1 says,
  with no condition. An EDIT list's computed arguments are evaluated
  once, before the statement's first item (IBM evaluates one at each
  use). In a GET EDIT a line's end ends a field, padded with blanks; COLUMN
  past the line goes to the next (IBM). A print file on a volume is VMS's
  PRN format; on a terminal, FORTRAN carriage control.
- **Files.** The default line size is a terminal's width, 132 for a print
  file elsewhere, 510 for another stream file; the page size 60 (govax
  has no SYS$LP_LINES). An empty line read by GET LIST gives a BIT target
  the null bit string. A field may be as long as a string (32767). A
  closed file's PAGENO is its last page, as LINENO's is its last line.
- **ENDPAGE.** The 1983 manual says both that the line becomes 1 after an
  ON-unit and that it "can increase indefinitely"; govax counts on past
  the page unless the ON-unit starts a page, as IBM's PL/I does, and drops
  the rest of the statement's SKIP or LINE.
- **Record I/O.** The manuals disagree in places, and govax takes the
  1983 manual's side: MATCH_GREATER and MATCH_GREATER_EQUAL last for
  their statement only (the User's Guide says until overridden); a
  DIRECT file's REWRITE and DELETE need KEY, a SEQUENTIAL file's act on
  the current record without it (the manual's ORDER_PARTS example, a
  DIRECT REWRITE without KEY, is an error); `RECORD_ID`, the User's
  Guide's `RECORD_ID_FROM` accepted too. A keyed READ past a
  fixed-length sequential file's end is KEY, ONCODE `RMS$_EOF`. KEY with
  no ON-unit becomes ERROR, reported with the KEY condition, file, and
  RMS's message, and ends the program. A record ID's array is the block
  number, then the offset. PLI_FILE_DISPLAY's order and size are govax's,
  as are FILE_ID's layout (the file identifier's three words, then the
  directory's) and every bit BIT(1) ALIGNED.
- **ENVIRONMENT.** A declaration's option values are constants or whole
  STATIC or EXTERNAL variables; an OPEN's Boolean option a constant.
  OWNER_GROUP is 0 to 255, MULTIBUFFER_COUNT 0 to 127, EXTENSION_SIZE 0
  to 65,535. A stream file ignores the options only record files take.
  The tape options are ignored, the buffering and checking options set
  in RMS's blocks, which govax's RMS doesn't need, and SPOOL accepted
  with no print queue to go to. An indexed file can't be made by OPEN.
- **I/O errors end the program** when an ERROR ON-unit ends normally, a
  conversion error in a GET among them (but for a record's size, after
  which the program goes on; and a CONVERSION ON-unit, IBM's, that fixes
  the field, [chapter 19](#19-what-govax-pli-has-that-vax-11-pli-doesnt));
  an ON-unit that leaves by GOTO goes on, and the file's next statement
  isn't recursive I/O. A PUT STRING or GET STRING left so keeps its
  string's working storage until the next STRING statement in the same
  procedure, or in one that called it, gives it back.
- **Extents computed when the program runs.** An array assigned to
  another whose bounds aren't both constants is copied by the target's
  bounds; under `/CHECK=BOUNDS` a difference is `PLI$_SUBRANGEn`, n the
  dimension (10.1.4 asks for equal bounds and names no condition;
  [section 5.4](#54-arrays)). A DEFINED variable of computed extents isn't
  checked to fit in its base (9.7 names no check). A parameter structure
  with `*` members takes govax's own dope vector ([section
  7.6](#76-parameters-and-arguments)), and an `AREA(*)` parameter a
  descriptor of class S, data type Z, its extent at most 65,535 bytes
  (`%PLIG-E-AREADESC`; [section 8.3](#83-areas-and-offsets)).
- **DATE and TIME** read the clock with `$NUMTIM`: DATE is `yymmdd`, with
  no century, as Table 19-1 has it; TIME `hhmmssxx`, xx hundredths.
- **The debugger** takes a PL/I routine by its PL/I name; one that two
  blocks have is the one PL/I's scope finds from where the program is
  stopped, else the first in the program ([section 16.5](#165-debugging)).
- **A traceback's lines and names** ([chapter 13](#13-the-macro-file)).
  The manuals show begin blocks as `BEGIN%n` and say nothing of
  ON-units; govax shows an ON-unit as the block it is, `BEGIN%n` at the
  ON statement's line. A statement's line is the one it starts on, a
  label before it included (`TOP:` on line 16 and `I = 1;` on 17 make
  line 16). A SELECT with no WHEN true and no OTHERWISE raises ERROR at
  the SELECT statement's line.

**Not yet compiled.** These forms of VAX-11 PL/I are read and checked,
then reported as `%PLIG-E-NOTIMPL`, naming what isn't compiled:

- BASED and CONTROLLED arrays of strings whose length is computed when
  the program runs, and arrays of unaligned bit strings with computed or
  `*` bounds.
- A member sized when the program runs in an array of structures, in a
  union, or in an array sized so; such a member of a BASED structure
  (but through REFER), a CONTROLLED one, or a DEFINED one; `BIT(*)` and
  `CHARACTER(*) VARYING` members.
- INITIAL on a BASED array of computed bounds, or on a structure's member
  array of computed bounds.
- REFER for a bit string's or a VARYING string's length, REFER in an
  array of structures or a union, REFER'd strings in a REFER'd array,
  and SIZE of a structure with REFER.
- A string's length computed when the program runs in a declaration's
  extents or a DO's limits (it is allowed in an expression, an
  assignment, a test, and an argument).
- An ENTRY statement whose RETURNS differs from its procedure's, and a
  function's entry in a procedure that isn't one.
- A pseudovariable (`SUBSTR(C, 3, 5)`) as PUT STRING's or a GET's target,
  and PUT STRING to a whole array of computed bounds.
- In record I/O: a computed Boolean in OPEN's or CLOSE's ENVIRONMENT
  list; DEFAULT_FILE_NAME or IGNORE_LINE_MARKS computed in a declaration;
  a `CHARACTER(*)` or `BIT(*)` variable or a REFER structure as INTO or
  FROM; a BIT or picture KEYTO variable.
- An array parameter of `CHARACTER(*) VARYING` or `BIT(*)` strings with
  `*` bounds.
- An INITIAL iteration factor that isn't an integer.

Left out for good: `%DICTIONARY` (the Common Data Dictionary), SORT's
callable interface, DECnet task-to-task files, and magnetic tape.

- **GET DATA and PUT DATA** (govax's extension, [section
  10.10](#1010-data-directed-input-and-output-get-data-and-put-data)),
  where IBM's manual is silent or only typeset: PUT DATA writes the value
  right after its `=`, with its conversion's own blanks (a FIXED
  BINARY(31) 22 is `I=            22`), a string in apostrophes with
  nothing before it (IBM's typeset examples show `Z= 'ABC'`); the semicolon follows the last item with no blank, in a column kept
  for it, so an item that would end exactly at a line's end starts the
  next; an array of structures' leaf is written with every subscript after
  the whole name. GET DATA takes the end of its input after a name as the
  statement's end (ENDFILE at the next GET), empty lines as blanks, a
  value on the line after its `=`, and `A=,` as a null field (A kept).
  DATAFIELD is the whole bad assignment, at most 255 characters, a line
  end in it a blank (the part of a value before a line's end left out when
  the value goes on to the next line); NAME's default message is a
  warning naming the file as ONFILE does. A name with more than eight
  subscripts is bad syntax.

## 18. PCALC, a whole program

PCALC is fcalc, the calculator in the user's manual's
[section 6.6](MANUAL.md#fcalc-a-calculator), written again in VAX-11 PL/I:
the same commands, expressions, functions, matrices, numerical methods,
tables and graphs, and saved files, printing the same lines, with its own
prompt (`pcalc> `) and messages (`%PCALC-`). It is govax's example of a
whole PL/I program: about 15,000 lines in 15 files of procedures and 14 of
declarations, commented for a reader learning PL/I. The supplied
SYLOGIN.COM defines PCALC as a foreign command for `SYS$SYSTEM:PCALC.EXE`
(`PCALC 2^10 + 1` prints 1025); HELP PCALC points to HELP FCALC, which
PCALC's own HELP shows. Its sources are on the system volume in
`SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]`, with the procedure that builds it,
`BUILDPCALC.COM`.

PL/I has no modules. Each of fcalc's modules is two files: `PCxxxx.PLI`,
its procedures, each an external procedure, and `PCxxxx.INC`, what other
files need from it, which they name with `%INCLUDE`: its constants
(`%REPLACE`), its structures' templates (BASED, copied by LIKE), the ENTRY
declarations of its procedures (their structure parameters' descriptors
kept in preprocessor variables, `%VALUE_D`, so each is written once), and
its state, an EXTERNAL structure every file that includes it shares.

| File | What it holds | What it shows of PL/I |
| --- | --- | --- |
| `PCKINDS.INC` | The limits and constants every file shares | `%REPLACE`; floating constants in STATIC variables, each converted once from its exact value; the note on files, procedures, and include files that starts the tour |
| `PCPLATFORM.PLI` | The foreign command's text, HELP, whether a READ ends a prompt's line | Calling LIBRTL and LBRSHR; an ENTRY parameter, the routine LBR$OUTPUT_HELP calls with each line |
| `PCMESSAGES.PLI` | Output on a print file of its own, and the messages | PUT EDIT with and without SKIP, a prompt's line left open and shown at the terminal; a null ENDPAGE ON-unit; an EXTERNAL structure of state |
| `PCVALUES.PLI` | A VALUE (a complex number and an error) and its guarded arithmetic | Structures LIKE a template as parameters; a function's structure result as a last parameter, so `CALL V_ADD(A, A, A)` is safe; PUT STRING with E and F formats |
| `PCARRAYS.PLI` | Scalars, vectors, and matrices, an array's elements in a block of their own | A BASED structure whose array's bound is its REFER'd count; ALLOCATE and FREE |
| `PCLEXER.PLI` | The lexer | The string built-ins; GET STRING ... LIST to read a number |
| `PCTREE.PLI` | Expressions as trees, and the recursive descent parser | POINTERs and `P->NODE.KID`; recursion |
| `PCSYMBOLS.PLI` | Variables and functions in binary search trees | POINTER parameters that are a caller's link; internal procedures; ENTRY parameters as callbacks |
| `PCFUNCS.PLI` | The built-in functions | MTHRTL through the built-ins; arrays with `*` bounds; begin blocks whose arrays' bounds are computed when they start |
| `PCPOLY.PLI` | Polynomials' roots, `poly`, `polyval` | Arrays of structures with `*` bounds |
| `PCMATRIX.PLI` | The matrix functions: products, LU solve, inverse, determinant, rank, norms, eigenvalues | Two-dimensional arrays of structures made in begin blocks and passed whole; FLOAT BINARY(113) for an exact product; MTH$CGABS and MTH$CGSQRT |
| `PCEVAL.PLI` | The evaluator | A recursive walk, each call's frame an AUTOMATIC structure reached through a POINTER (NULL() where Fortran's OPTIONAL argument is absent) |
| `PCNUMERIC.PLI` | SOLVE, INTEGRATE, DIFF, ROOTS | Labeled DO groups left by LEAVE; internal procedures sharing their host's variables |
| `PCPLOT.PLI` | TABLE and PLOT | BASED arrays declared outside every procedure, their bounds STATIC variables there; TRIM with three arguments |
| `PCSTATE.PLI` | SAVE, LOAD, `@`, LOG | FILE VARIABLEs, an array of them for files open at once; ON ENDFILE, ON UNDEFINEDFILE, and ON ERROR; ENVIRONMENT(APPEND); `%INCLUDE LIB$FIND_FILE;` and SYS$NUMTIM |
| `PCALC.PLI` | The main program: the prompt, the command words | OPTIONS(MAIN); internal procedures sharing the session's variables; record READ from SYS$INPUT |

The build is a PLI command for each file, in the order above (each file
after those whose include files it reads), then one LINK:

```text
$ PLI/G_FLOAT PCPLATFORM
$ ...                              ! and so on, PCMESSAGES through PCALC
$ LINK/EXECUTABLE=PCALC PCALC,PCPLATFORM,PCMESSAGES,PCVALUES,PCARRAYS,-
_$ PCLEXER,PCTREE,PCSYMBOLS,PCFUNCS,PCPOLY,PCMATRIX,PCEVAL,PCNUMERIC,-
_$ PCPLOT,PCSTATE
```

`/G_FLOAT` matters: PCALC's FLOAT BINARY(53) is then G_floating, fcalc's
REAL(8), whose range reaches past 1E300; under D_floating it would end
near 1E38. PCALC does fcalc's arithmetic in fcalc's order, and where fcalc
leans on Fortran's COMPLEX type (a product as VMS's OTS$MULCG_R3 computes
it, each product rounded before the sum, and MTHRTL's complex magnitude and
square root) it does the same: so
every number it prints is fcalc's, to the last digit. It was built in
every mode the compiler has (`/OPTIMIZE` both ways, both paging modes,
`/CHECK=ALL`, and `/DEBUG`), and each build printed fcalc's lines for each
of fcalc's eleven test scripts. `/LIST/CROSS_REFERENCE/SHOW=ALL/MACHINE_CODE`
compiles every file without a message. Under the debugger, a break in the
evaluator stops at each level of a user function's recursion, and an
expression's tree is followed through its pointers
(`EXAMINE FN->FUNCTION_ENTRY.BODY->NODE.KID->NODE.OP`).

## 19. What govax PL/I has that VAX-11 PL/I doesn't

govax's PL/I is VAX-11 PL/I: where the two would differ, the VAX
manuals win ([chapter 17](#17-differences-from-vax-11-pli) lists the
choices made where they are silent). A few features come from elsewhere,
chosen because a VAX-11 PL/I program loses nothing by them; a program
that uses one compiles only on govax. The compiler accepts them without
remark. PCALC ([chapter 18](#18-pcalc-a-whole-program)) uses none of
them, so it stays a VAX-11 PL/I program.

- **Complex data**, from IBM's PL/I: the COMPLEX (CPLX) attribute on
  FIXED and FLOAT data of every base and precision, H_floating included;
  imaginary constants (`2.5I`); `+ - * / **`, `=` and `^=`; the
  built-ins COMPLEX, REAL and IMAG (also as pseudovariables), CONJG, ABS,
  and the mathematical ones of a complex argument; conversion to and from
  characters (`1.5+2.0I`); LIST, DATA, and EDIT's C item; EXAMINE and
  DEPOSIT ([section 6.11](#611-complex-data)). Not here: complex
  pictures, and complex arguments of the other built-ins. Where IBM's
  text leaves a choice open, govax's: TAN, TANH, SINH, and COSH of a
  complex value overflow where COSH or SINH of twice a part does; ATAN
  and ATANH fail at ±1 and ±i, through LOG of 0; a FIXED quotient
  overflows where its denominator, C\*\*2 + D\*\*2, does; and the
  debugger's command line takes `2-10I` but not a part with an exponent
  (`2-1E1I`).
- **Data-directed input and output**, from IBM's PL/I: `GET DATA` and
  `PUT DATA`, with or without a data list, each value written and read as
  an assignment with its variable's name; the NAME condition, VMS's own
  `PLI$_NAME`, for an assignment GET DATA can't make; and the DATAFIELD
  built-in, the assignment that raised it ([section
  10.10](#1010-data-directed-input-and-output-get-data-and-put-data)).

The rest come from IBM's PL/I too, everyday forms its programs are
written with, each fitted to VAX-11 PL/I where the two meet:

- **ITERATE** `[label]`: on to the next pass of the innermost iterative
  DO group around it, or of the one its label names, as if its END had
  been reached: its UNTIL is tested and its variable stepped. Within a
  noniterative `DO;`, it goes on with the loop around it.
- **DO UPTHRU and DOWNTHRU**: `DO I = 1 UPTHRU N;` runs with I = 1, 2, ...,
  and compares I with N *after* each pass, stepping it by 1 only when it
  hasn't reached N, so `DO I = 2147483645 UPTHRU 2147483647;` ends with I
  at FIXED BINARY(31)'s largest value and no FIXEDOVERFLOW, and `DO H = 2
  DOWNTHRU 0;` steps down to 0. The body runs at least once. WHILE and
  UNTIL may follow, as with TO.
- **DO LOOP** and **DO FOREVER**: a loop with no test, left by LEAVE,
  GOTO, RETURN, or STOP.
- **Compound assignments** `+=` `-=` `*=` `/=` `**=` `||=` `&=` `|=`,
  the operator written against its `=`: `X *= Y + Z` is `X = X * (Y + Z)`.
  One target. IBM evaluates a target's subscripts once; govax evaluates
  them twice, which a function reference in them could tell, so that form
  is `NOTIMPL`.
- **SELECT (e)**: e is evaluated once, before the first WHEN, and a
  WHEN's expressions, any number of them, are each compared with it by
  `=`'s rules, `WHEN (1, 3)` true if either is equal. e must be
  computational, with a length known when compiling. **OTHER** is
  OTHERWISE.
- **UNALIGNED** and **NONVARYING**: VAX-11 PL/I's defaults, by IBM's
  names. UNALIGNED may be on a structure, which VAX-11 PL/I's ALIGNED may
  not; NONVARYING goes with CHARACTER or BIT.
- **ALLOCATE and FREE of a list**: `ALLOCATE A SET(P), B, C;` and `FREE
  P->A, B, C;`, each item in turn, as separate statements would.
- **Array expressions**: an assignment to a whole array may compute any
  expression of arrays of its shape, element by element in row-major
  order: `A = B + C * 2`, `A = -B`, `A = SQRT(B)`, `T = S || 'X'`, a scalar
  as any operand, and `A += 1`. Every array in it must have the target's
  dimensions, and its bounds where both are constants
  (`%PLIG-E-ARRAYSHAPE`, `ARRAYBOUNDS`); bounds known only when the
  program runs aren't compared. A **cross section**, `M(2,*)`, is the
  elements with that subscript, a one-dimensional array here, wherever an
  array may stand in such an expression or as its target: `M(1,*) =
  M(2,*) * 10`. An array of structures' member is an array too: `S.Y =
  S.X * S.X`. A cross section isn't yet an argument
  (`%PLIG-E-CROSSSECT`).
- **Array built-ins**: `SUM(x)` and `PROD(x)` of an arithmetic array
  expression (FIXED: the result FIXED of 31 digits, a sum keeping x's
  scale, a product of non-integers FLOAT; FLOAT: x's type); `ANY(x)` and
  `ALL(x)`, the bits of its elements or'd and and'ed, `ANY(B > 3)` true if
  any element is; `POLY(x, y)`, `x(m) + x(m+1)*y + ... + x(n)*y**(n-m)`
  of a FLOAT array of one dimension. Each may be part of an array
  expression or a test, which computes it again each time it is reached.
- **String built-ins**: `UPPERCASE(x)` and `LOWERCASE(x)` (TRANSLATE of
  the letters); `REPEAT(x, y)`, x and y more copies of it (COPY's count
  plus one, x alone for y of 0 or less); `LEFT(x, n[, z])`,
  `RIGHT(x, n[, z])`, and `CENTER(x, n[, z])` (also `CENTRE`, IBM's
  CENTERLEFT), x placed in n characters padded with z or blanks, CENTER's
  odd pad character on the right and a longer x cut equally at both ends;
  `REVERSE(x)`; `INDEXR`, `SEARCHR`, and `VERIFYR(s, c[, n])`, INDEX's,
  SEARCH's, and VERIFY's from the right, starting at position n (s's
  length by default), 0 if n is outside 0 to s's length; `TALLY(s, c)`,
  how many places in s c starts at, overlapping ones counted;
  `MAXLENGTH(x)`, a string's most characters (a `CHARACTER(*) VARYING`
  parameter's from its descriptor). These take character strings.
- **DATETIME()**: the date and time when the program runs, CHARACTER(17),
  `yyyymmddhhmmssttt`, ttt milliseconds (hundredths and a 0). IBM's DAYS,
  DAYSTODATE, SECS, and SECSTODATE, with their date patterns, aren't
  here.
- **Integer and arithmetic built-ins**: `REM(x, y)`, the remainder with
  x's sign (MOD's has y's); `IAND`, `IOR`, `IEOR(x, y, ...)` and
  `INOT(x)`, the bits of FIXED BINARY(31) values; `ISLL(x, n)` and
  `ISRL(x, n)`, x's 32 bits shifted logically, zeros in, 0 for n of 32 or
  more and a negative n taken as 0; `RAISE2(x, n)`, x times 2 to the n,
  an integer by a shift; `PRECISION(x, p[, q])` (`PREC`), x at precision
  p, a FIXED value's scale q; `SUBTRACT(x, y, p[, q])`, `ADD(x, -y, p,
  q)`. The integer ones take and give FIXED BINARY(31): VAX-11 PL/I has
  no UNSIGNED, nor FIXED BINARY(63).
- **Programmer-named conditions**: `DECLARE C CONDITION;` (or none: a
  name ON, SIGNAL, or REVERT `CONDITION(C)` uses undeclared is declared
  so, EXTERNAL), then `ON CONDITION(C) ...`, `SIGNAL CONDITION(C);`, and
  `REVERT CONDITION(C);`. Each is a VAXCONDITION whose value is a
  datum's address, the same in every module of the program. One SIGNALed
  with no ON-unit for it is PL/I's ERROR with the VAXCONDITION message, a
  warning, and the program goes on (IBM's default is only a message: an
  ERROR ON-unit sees it here).
- **CONVERSION, ONSOURCE, and ONCHAR**: a character a conversion can't
  take (a character string to a number, or to a bit string) is
  `CONVERSION` before the ERROR VAX-11 PL/I raises. In its ON-unit,
  `ONSOURCE()` is the text being converted (at most 255 characters) and
  `ONCHAR()` its bad character: the first that can't stand in such a
  string, or the first nonblank (govax's rule). Assigning to either,
  `ONSOURCE() = '99';` or `ONCHAR() = '0';`, fixes the text, and when the
  ON-unit returns the conversion begins again with it, a GET's item too,
  the GET going on with the next. An ON-unit that returns without fixing
  it, or none at all, is ERROR with `PLI$_CNVERR`, as before; a VAX-11
  program's ANYCONDITION ON-unit isn't given CONVERSION, so it sees what it
  always has. A picture's or an edit's bad characters, and a number too
  large, are still ERROR.
- **SUBSCRIPTRANGE and STRINGRANGE** (`SUBRG`, `STRG`): under
  `/CHECK=BOUNDS`, a subscript outside its bounds, or SUBSTR's position or
  length outside its string, is the condition first, then, if its ON-unit
  returns, the ERROR VAX-11 PL/I raises (IBM's rule for SUBSCRIPTRANGE;
  for STRINGRANGE IBM goes on with a revised SUBSTR, which govax doesn't).
  ANYCONDITION doesn't take them. Condition prefixes, `(SUBRG):`, aren't
  here: `/CHECK` turns the checks on, and IBM's SIZE condition isn't
  either (FIXEDOVERFLOW is VAX-11 PL/I's).
- **Hexadecimal constants**: `'414243'X` is the characters `ABC`, two hex
  digits each, and `'FF'XN` a FIXED BINARY(31) value, 1 to 8 digits as a
  longword's bits, so `'FFFFFFFF'XN` is -1. An underscore between digits
  is skipped. Only a string of hex digits takes the suffix: `'Total'X` is
  still a string followed by the name X.
