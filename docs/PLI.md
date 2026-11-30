# govax PL/I User's Manual

This is the user's manual for PL/I on govax: the PLI command, the
language it compiles (DIGITAL's VAX-11 PL/I), GOVAX$PLIRTL, the run-time
library, and how to build, run, and debug what it compiles. It is a
companion to the [govax User's Manual](MANUAL.md), which describes the
rest of the system (DCL, files and volumes, MACRO-32, LINK, LIBRARY, RUN,
and the debugger), and to [Inside govax's PL/I](PLI-INTERNALS.md), which
describes how the compiler and GOVAX$PLIRTL work.

> **Status (2026-11-30).** The PL/I compiler is being built
> (`docs/planning/PHASE-119 - PLI support.md` lays out the program, Phases
> 119 to 134): so far the PLI command, the source text and `%INCLUDE` of
> files (chapters 3 and 4), and GOVAX$PLIRTL's first routines (chapter
> 14). The compiler compiles a small subset (Phase 120: FIXED BINARY and
> CHARACTER variables, assignment, IF, DO, PUT LIST; chapter 2) into the
> MACRO file chapter 13 describes, reporting the rest as not implemented
> yet. This manual grows with it: each chapter below is filled in
> by the phase that builds what it describes, and until then says only
> what is planned. Every example in a finished chapter is run on govax,
> and its output is what govax printed.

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
14. [GOVAX$PLIRTL, the run-time library](#14-govaxplirtl-the-run-time-library)
15. [What /OPTIMIZE does](#15-what-optimize-does)
16. [Listings and debugging](#16-listings-and-debugging)
17. [Differences from VAX-11 PL/I](#17-differences-from-vax-11-pli)
18. [PCALC, a whole program](#18-pcalc-a-whole-program)

## 1. What PL/I on govax is

govax's PL/I compiler reads programs written in VAX-11 PL/I, DIGITAL's
PL/I for VMS: the ANSI PL/I General-Purpose Subset ("Subset G") with
DIGITAL's extensions, as *Programming in VAX-11 PL/I* (1983) and the
*VAX-11 PL/I User's Guide* (1980) describe it. It doesn't write object
code. It writes a MACRO-32 source file, with your PL/I source in it as
comments, which govax's MACRO assembles and LINK links against
**GOVAX$PLIRTL.EXE**, the PL/I run-time library, written in MACRO-32 and
built into govax:

```text
$ PLI METRIC               ! METRIC.PLI -> METRIC.MAR
$ MACRO METRIC             ! METRIC.MAR -> METRIC.OBJ
$ LINK METRIC              ! METRIC.OBJ + GOVAX$PLIRTL.EXE -> METRIC.EXE
$ RUN METRIC
```

GOVAX$PLIRTL is govax's own library, as its `GOVAX$` prefix says. It does
what VMS's PLIRTL.EXE does for DIGITAL's compiler, but it is not
PLIRTL.EXE, and its entry points have names of their own (`PLIG$...`), so
a govax system can hold both. Its MACRO sources are on the system volume,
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

Four commands make it an image and run it. The PLI command compiles it
into a MACRO-32 file, MACRO assembles that, LINK links the object with
GOVAX$PLIRTL, the PL/I run-time library, and RUN runs the image:

```text
$ PLI SQUARES
$ MACRO SQUARES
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
blank past the item before. [Chapter 14](#14-govaxplirtl-the-run-time-library)
has the whole layout.

SQUARES.MAR is meant to be read: it holds the program's source as
comments, each line before the instructions made from it.
[Chapter 13](#13-the-macro-file) shows it whole.

A program that uses more of PL/I than the compiler handles yet is
refused with a message naming what it found, and no MACRO file is
written. The compiler also warns about a variable used without a
declaration, which PL/I makes FIXED BINARY(31):

```text
$ TYPE CUBES.PLI
CUBES: PROCEDURE OPTIONS(MAIN);
    DECLARE X FLOAT;
    DO I = 1 TO 3;
        PUT SKIP LIST(I, I*I*I);
    END;
END CUBES;
$ PLI CUBES
%PLIG-E-NOTIMPL, the FLOAT attribute is not implemented yet
  at line 2 of DUA1:[WORK]CUBES.PLI;1
      DECLARE X FLOAT;
                ^
%PLIG-W-IMPLICIT, I is used but never declared, and is FIXED BINARY(31) AUTOMATIC
  at line 3 of DUA1:[WORK]CUBES.PLI;1
      DO I = 1 TO 3;
         ^
%PLIG-I-SUMMARY, Completed with 1 error(s), 1 warning(s), 0 informational message(s)
%DCL-E-PLIERRORS, 1 error(s) compiling DUA1:[WORK]CUBES.PLI;1; no MACRO file written
```

What the compiler handles so far (Phase 120): one external procedure
with `OPTIONS(MAIN)`; `FIXED BINARY(p)` (p up to 31) and `CHARACTER(n)`
variables, AUTOMATIC, with `INITIAL`; integer constants and character
strings; assignment; `+`, `-`, `*`, and `/`, the comparisons, and `&`,
`|`, and `^`; `IF ... THEN ... ELSE`, `DO; ... END;`, `DO WHILE`, and
`DO i = m TO n BY k`; `PUT LIST` and `PUT SKIP[(n)] LIST` to SYSPRINT;
`RETURN`, `STOP`, and `%INCLUDE 'file';`. Phase 121 adds, so far,
arrays and structures of those types, `INITIAL` lists (iteration
factors, `*`, arrays and members), `%REPLACE`, and every storage class
but BASED, CONTROLLED, and DEFINED: STATIC (its INITIAL values written
into the object module), READONLY, EXTERNAL, GLOBALDEF, GLOBALREF, and
VALUE, and declarations outside the procedure. The programs in govax's
`testdata/pli` directory use all of it.

## 3. The PLI command

```text
PLI source[{,|+}...] [/MACRO[=file] | /NOMACRO]
```

`PLI` compiles each source program into a MACRO-32 source file, which
the `MACRO` command assembles. A source named without a type is `.PLI`.
The source and the MACRO file can each be a file on a mounted volume or a
host file, found as MACRO finds its files (quote a host path to keep its
case); the MACRO file is by default the source's name with the type
`MAR`, in the default directory, where MACRO's `/OBJECT` would write its
object.

- **A list.** Sources separated by commas are separate compilations, each
  to its own MACRO file. If one fails, its message is shown and the
  others are still compiled; `$STATUS` is the last failure's.
- **Joined files.** Sources joined by `+` are one compilation: the
  compiler reads them as one text, each after the one before, and writes
  one MACRO file, named for the first. A name's missing parts (device,
  directory, type) come from the name before it.
- **Text libraries.** An element followed by `/LIBRARY` is a text library
  (`.TLB` by default) for that compilation's `%INCLUDE module;`
  statements. It must be a text library; `PLI PROG+DEFS/LIBRARY` compiles
  `PROG.PLI` with `DEFS.TLB`. (The search itself comes with `%INCLUDE`,
  [chapter 4](#4-source-text-and-the-preprocessor).)
- **`/MACRO=file`** names the MACRO file (a VMS name without a type gets
  `MAR`), and **`/NOMACRO`** compiles and reports without writing one. A
  host source whose type is already `MAR` is refused unless `/MACRO`
  names another file, since its MACRO file would replace it.

The compiler reports each problem with the line it is on, and ends a
compilation that reported anything with a summary:

```text
%PLIG-E-NOTIMPL, the GET statement is not implemented yet
  at line 14 of DUA1:[WORK]METRIC.PLI;1
        GET LIST(N);
        ^
%PLIG-I-SUMMARY, Completed with 1 error(s), 0 warning(s), 0 informational message(s)
```

A compilation with nothing to report says nothing. After an error (E)
or a fatal error (F) no MACRO file is written, so a failed compilation
never replaces a good one, and the command ends with `DCL-E-PLIERRORS`;
after warnings (W) the file is written and `$STATUS` is a warning.

The MACRO file is the program's code, each source line a comment with
its number before the code of the first statement on it, after a storage
map of the procedure's stack frame and its constant data (Phase 120):

```text
$ PLI METRIC
$ TYPE METRIC.MAR
        .TITLE  METRIC
        .IDENT  /01/
;
; Compiled by govax PL/I V1.0-... on 30-NOV-2026 12:19:38.12
; from DUA1:[WORK]METRIC.PLI;1
; by the command PLI METRIC
;
; Each line of the PL/I source appears as a comment, with its line number, before
; the code of the first statement on it; a line of a %INCLUDE file has the depth
; it is included at before its number.
;
        $DSCDEF                         ; descriptor codes, DSC$K_

; Storage map for METRIC, the main procedure: no frame

        .PSECT  $PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG
METRIC.$K1:                             ; a PUT statement's control block
        .LONG   1                       ; SKIP's count, 0 for none
METRIC.$K3:                             ; a descriptor
        .WORD   5                       ; length
        .BYTE   DSC$K_DTYPE_T,DSC$K_CLASS_S
        .ADDRESS METRIC.$K2
METRIC.$K2:                             ; 'Hello'
        .ASCII  /Hello/

        .PSECT  $CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;    1  METRIC: PROCEDURE OPTIONS(MAIN);
        .ENTRY  METRIC,^M<IV,DV>
;    2      PUT SKIP LIST('Hello');
        PUSHAB  METRIC.$K1
        CALLS   #1,G^PLIG$PUT_BEGIN
        PUSHAB  METRIC.$K3
        CALLS   #1,G^PLIG$PUT_ITEM
        CALLS   #0,G^PLIG$PUT_END
;    3  END METRIC;
        MOVL    #1,R0
        RET

        .END    METRIC
$ MACRO METRIC
```

LINK finds `PLIG$PUT_BEGIN` and the other stream routines in
GOVAX$PLIRTL (section 14), so the program runs:

```text
$ LINK METRIC
$ RUN METRIC
Hello
```

From the host shell, `govax pli source...` runs the command, with
`--macro file` or `--no-macro`; `govax pli a+b+defs/library` joins files
as `+` does. `HELP PLI` describes the command.

The qualifiers still to come, with the phase that adds each: `/VARIANT`
(122); `/G_FLOAT` (123); `/OPTIMIZE` (131); `/LIST`, `/SHOW`,
`/CROSS_REFERENCE`, `/CHECK`, `/WARNINGS`, `/ERROR_LIMIT`, `/DEBUG`,
`/MACHINE_CODE`, and `/OBJECT` (132).

## 4. Source text and the preprocessor

*(Phases 119, 121, and 122.)* The compile-time facilities (`%DECLARE`,
`%IF`, `%DO`, `%PROCEDURE`, `%ACTIVATE`, and the rest) and `%INCLUDE` of
text library modules come with Phase 122; until then each is reported as
`NOTIMPL`. `%REPLACE` works now (the 1983 manual's 20.2.3.19):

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

**Free form.** A PL/I program is free-form: a statement ends with a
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

**Comments** run from `/*` to the next `*/`, may span lines, and may stand
anywhere a blank may (`DECLARE/*COUNTER*/A FIXED;` declares `A`). They
don't nest: the first `*/` ends a comment, whichever `/*` began it. A
`/*` inside a string is part of the string. A comment or a string still
open at the end of a file is an error reported at its start; it doesn't
run on into a file joined by `+`.

**`%INCLUDE 'file';`** reads another file into the compilation where the
statement stands, between statements or in the middle of one. A name
without a type is `.PLI`, and one without a device or directory is in the
including file's, whatever the default directory is; a host file's name is
relative to the including file's directory. Included files may include
others, at most four deep. A file that can't be read is fatal: the
compiler stops with no MACRO file.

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

`%INCLUDE module;`, a name without apostrophes, reads a module of a text
library instead; that comes with Phase 122.

## 5. Declarations, scope, and storage

*(Phase 121.)* Blocks and scope, the DECLARE statement and its
attributes, the defaults, arrays and structures, INITIAL, and how storage
is laid out.

## 6. Data types and expressions

*(Phases 123 and 124.)* FIXED and FLOAT, BINARY and DECIMAL, CHARACTER and
VARYING, BIT, PICTURE; expressions, conversions, and the built-in
functions.

## 7. Control flow and procedures

*(Phase 125.)* DO, SELECT, IF, GOTO, LEAVE; BEGIN blocks, internal and
external procedures, recursion, arguments and parameters, functions,
ENTRY, and calls to procedures in other languages.

## 8. Based data, areas, and pointers

*(Phase 126.)* BASED, CONTROLLED, and DEFINED variables, ALLOCATE and
FREE, AREA and OFFSET, REFER, EXTERNAL, GLOBALDEF, and GLOBALREF.

## 9. Conditions and ON-units

*(Phase 127.)* ON, REVERT, SIGNAL, every condition, what an ON-unit may
do, ONCODE and its companions, and how PL/I's conditions relate to VMS's
condition handling.

## 10. Stream input and output

*(Phase 128.)* Files, OPEN and CLOSE, GET and PUT with LIST and EDIT, the
format items, print files, and STRING.

## 11. Record input and output, and files

*(Phase 129.)* READ, WRITE, REWRITE, and DELETE on sequential, relative,
and indexed files, the ENVIRONMENT options, and the file-handling
built-in subroutines.

## 12. Calling VMS from PL/I

*(Phase 130.)* govax's definition modules, system services and run-time
library routines, status values, global symbols, handlers and ASTs, and
working with FORTRAN and MACRO.

## 13. The MACRO file

The PLI command writes a MACRO-32 source file, which MACRO assembles. It
is written to be read: you can see in it what each PL/I statement became.
SQUARES.MAR, from [chapter 2](#2-a-first-program)'s program, is:

```text
        .TITLE  SQUARES
        .IDENT  /01/
;
; Compiled by govax PL/I V1.0-... on 30-NOV-2026 12:39:48.02
; from DUA1:[WORK]SQUARES.PLI;1
; by the command PLI SQUARES
;
; Each line of the PL/I source appears as a comment, with its line number, before
; the code of the first statement on it; a line of a %INCLUDE file has the depth
; it is included at before its number.
;
        $DSCDEF                         ; descriptor codes, DSC$K_

; Storage map for SQUARES, the main procedure: a frame of 20 bytes below FP
;   I    FIXED BINARY(31)          -4(FP)   SQUARES.I
;   $D1  a LIST item's descriptor  -16(FP)  SQUARES.$D1
;   $T1  a value for a statement   -20(FP)  SQUARES.$T1
;
SQUARES.I = -4                          ; I, FIXED BINARY(31)
SQUARES.$D1 = -16                       ; $D1, a LIST item's descriptor
SQUARES.$T1 = -20                       ; $T1, a value for a statement

        .PSECT  $PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG
SQUARES.$K1:                            ; a PUT statement's control block
        .LONG   1                       ; SKIP's count, 0 for none
SQUARES.$K2:                            ; a descriptor's prototype
        .WORD   4                       ; length
        .BYTE   DSC$K_DTYPE_L,DSC$K_CLASS_SD
        .LONG   0                       ; address: set at each use
        .BYTE   0,31,0,0                ; scale, digits

        .PSECT  $CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;    1  SQUARES: PROCEDURE OPTIONS(MAIN);
        .ENTRY  SQUARES,^M<IV,DV>
        SUBL2   #20,SP                  ; the frame
;    2      DECLARE I FIXED BINARY(31);
;    3      DO I = 1 TO 5;
        MOVL    #1,SQUARES.I(FP)
SQUARES.$2:                             ; DO's test
        CMPL    SQUARES.I(FP),#5
        BLEQ    SQUARES.$3
        BRW     SQUARES.$1
SQUARES.$3:
;    4          PUT SKIP LIST(I, I*I);
        PUSHAB  SQUARES.$K1
        CALLS   #1,G^PLIG$PUT_BEGIN
        MOVQ    SQUARES.$K2,SQUARES.$D1(FP)
        MOVL    SQUARES.$K2+8,SQUARES.$D1+8(FP)
        MOVAB   SQUARES.I(FP),SQUARES.$D1+4(FP)
        PUSHAB  SQUARES.$D1(FP)
        CALLS   #1,G^PLIG$PUT_ITEM
        MULL3   SQUARES.I(FP),SQUARES.I(FP),SQUARES.$T1(FP)
        MOVQ    SQUARES.$K2,SQUARES.$D1(FP)
        MOVL    SQUARES.$K2+8,SQUARES.$D1+8(FP)
        MOVAB   SQUARES.$T1(FP),SQUARES.$D1+4(FP)
        PUSHAB  SQUARES.$D1(FP)
        CALLS   #1,G^PLIG$PUT_ITEM
        CALLS   #0,G^PLIG$PUT_END
;    5      END;
        ADDL2   #1,SQUARES.I(FP)
        BRW     SQUARES.$2
SQUARES.$1:                             ; after the DO
;    6  END SQUARES;
        MOVL    #1,R0
        RET

        .END    SQUARES
```

Its parts, in order:

- **The header** says what compiled the file, from which source, and by
  what command. The module's name (`.TITLE`) is the first source's.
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
  block of the name would; a GLOBALDEF variable is in `$DATA` (or the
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
  PUT item, `$Tn` a value held for one statement, `$Kn` a constant, `$n`
  a label, `$Xn` a value set aside when an expression needs more than
  six registers.
- **`$PDATA`**, the constant data, read-only: PUT's control blocks,
  descriptors, packed decimal constants (`.PACKED`), and strings
  (`.ASCII`).
- **`$CODE`**, the instructions. `.ENTRY` makes the procedure callable,
  its entry mask saving the registers the code changes and enabling
  integer and decimal overflow traps (IV, DV); `SUBL2` makes the frame.
  Then each statement's code, its source lines as comments before it.
- **`.END`** names the main procedure, where RUN starts.

The code is straightforward and correct rather than short. A
conditional branch always jumps round a `BRW` (`BLEQ`, then `BRW`),
which reaches any distance; a descriptor for a variable is copied and
completed at every use; a value is computed where the PL/I says. The
optimizer, `/OPTIMIZE` (Phase 131), will improve it.

Arithmetic on FIXED BINARY values is done in longwords. A
FIXED BINARY(15) variable (a word) is converted as it is read (`CVTWL`)
and the result converted back as it is stored (`CVTLW`), and with IV set
a result that doesn't fit traps. Until PL/I's conditions come (Phase
127), that FIXEDOVERFLOW reaches VMS's own handler, which reports it and
ends the image:

```text
%SYSTEM-F-INTOVF, arithmetic trap, integer overflow at PC=..., PSL=...
```

with a traceback, as for any VAX program.

## 14. GOVAX$PLIRTL, the run-time library

A compiled PL/I program calls **GOVAX$PLIRTL**, govax's PL/I run-time
library, for the work its own instructions don't do: input and output,
conditions and ON-units, storage, and stopping the program. It is a
shareable image written in MACRO-32, and it is built into govax, so a
program links and runs with no options file and nothing to install:

```text
$ LINK METRIC              ! finds PLIG$ routines in GOVAX$PLIRTL
$ RUN METRIC               ! maps GOVAX$PLIRTL.EXE beside METRIC.EXE
```

**Where it is found.** LINK and RUN look for the image where VMS looks for
any shareable image, and take the built-in copy only if they find none:

1. a logical name `GOVAX$PLIRTL`, naming an image of your own;
2. `SYS$SHARE:GOVAX$PLIRTL.EXE`, on the system volume;
3. `GOVAX$PLIRTL.EXE` in the host library directory (`vax.library`);
4. the copy built into govax.

**Building your own.** The system volume holds the library's MACRO
sources, `PLIRTL_VECTOR.MAR`, `PLIRTL_CONTROL.MAR`, and
`PLIRTL_STREAM.MAR`, with the options
file `GOVAX$PLIRTL.OPT`, in `SYS$SOURCES`. `@SYS$SOURCES:BUILDPLIRTL`
assembles and links them into a new version of
`SYS$SHARE:GOVAX$PLIRTL.EXE`, which LINK and RUN then use. To try a
changed library without replacing the system's, build it elsewhere and
point the logical name at it:

```text
$ MACRO PLIRTL_VECTOR
$ MACRO PLIRTL_CONTROL
$ MACRO PLIRTL_STREAM
$ LINK/SHAREABLE=GOVAX$PLIRTL/NOSYSLIB GOVAX$PLIRTL/OPTIONS
$ DEFINE GOVAX$PLIRTL DUA1:[WORK]GOVAX$PLIRTL.EXE
```

The first module, the transfer vector, gives every routine an entry at
an offset that never changes, and the options file's `GSMATCH=LEQUAL`
lets a program linked against one version run with any later one. A new
routine gets a new entry at the vector's end, and the minor version goes
up by one.

**Its routines** are named `PLIG$...`. VMS's PLIRTL.EXE, which programs
compiled by DIGITAL's compiler use, names its routines `PLI$...`, so a
system can hold both. The condition values GOVAX$PLIRTL signals will be
VMS's own `PLI$_` values, so a program that tests for one reads the same
under both. Each routine is called by the VAX calling standard (CALLS or
CALLG), so MACRO programs can call them too. So far:

| Routine | Offset | What it does |
|---|---|---|
| `PLIG$VERSION([text])` | 0 | Returns the library's version in R0, the major number in the high word and the minor in the low (^X00010000 for V1.0). Given a string descriptor, it also writes the text `GOVAX$PLIRTL V1.0` there, padded with blanks or cut short to the string's length. |
| `PLIG$STOP` | 8 | PL/I's STOP statement: ends the image with `$EXIT` and the status SS$_NORMAL, running its exit handlers and closing its files. It writes nothing, unlike FORTRAN's STOP, and never returns. |
| `PLIG$PUT_BEGIN(block)` | 16 | Begins a PUT statement to SYSPRINT: block is a longword, the SKIP count (0 for none). Opens SYSPRINT at its first use and does the SKIP, which comes before any item wherever it was written. |
| `PLIG$PUT_ITEM(descriptor)` | 24 | One LIST item: a class S text descriptor (a CHARACTER string, every character), or a class SD descriptor of a FIXED value, a byte, word, or longword with its binary precision in DSC$B_DIGITS, or packed decimal with its digits in DSC$W_LENGTH. |
| `PLIG$PUT_END()` | 32 | Ends a PUT statement. |

**SYSPRINT** is SYS$OUTPUT, its records written with FORTRAN carriage
control, as FTNRTL writes its terminal units; it is opened at the first
PUT and closed by an exit handler at image exit, which writes the last
line, however the program ends (RETURN, END, or STOP). A LIST item is
written as PL/I converts it to a character string (the 1983 manual's
A.3.1.1): a FIXED DECIMAL(p) value as p+3 characters (two blanks, the
digits right-justified with a minus sign just before the first, leading
zeros blank but the last), a FIXED BINARY(p) value as FIXED
DECIMAL(1+CEIL(p/3.32)) (a FIXED BINARY(31) value is 14 characters, a
FIXED BINARY(15) one 9), and a string as it is. The first item of a line
starts in column 1, each later one at the next tab stop (columns 1, 9,
17, ...) at least one blank past the item before it. The line size is a
terminal's width, or 132 when SYS$OUTPUT is a file; an item that doesn't
fit in the rest of a line starts the next one, and one longer than a line
is split across lines. A line is written when it ends: at a SKIP, when an
item doesn't fit, or at image exit, where a line a SKIP began and nothing
was put in isn't written. govax's choices where the manuals are silent:
the at-least-one-blank rule, the file's first output beginning line 1
with no blank line before it (with SKIP or without), and a FIXED BINARY
value with more digits than its precision's width (a FIXED BINARY(3)
variable holding 100) written whole, the item that much wider.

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

The routines the compiler's code calls come with the phases that need
them: stream I/O (Phase 128), record I/O (129), conditions (127),
storage (126), and conversions (123 and 124).

## 15. What /OPTIMIZE does

*(Phase 131.)*

## 16. Listings and debugging

*(Phase 132.)* `/LIST` and its map and cross reference, `/CHECK`, and the
debugger on PL/I programs.

## 17. Differences from VAX-11 PL/I

*(Every phase.)* The choices the compiler and GOVAX$PLIRTL make where the
manuals are silent, and what VAX-11 PL/I has that govax's doesn't.

The choices so far:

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
- **STOP's status.** `PLIG$STOP` ends the image with SS$_NORMAL; the
  manuals give no status. Signaling the FINISH condition before the end,
  as the manual says STOP does, comes with ON-units (Phase 127).
- **Derived precision.** The VAX manuals don't say how precise the result
  of an operation on FIXED BINARY values is. govax uses the ANSI rule
  IBM's PL/I documents: 1+max(p₁,p₂) for `+` and `-`, 1+p₁+p₂ for `*`,
  31 for `/`, never more than 31, a decimal constant counting as the
  binary precision it converts to, 1+⌈3.32·p⌉. So with `I` FIXED
  BINARY(15), `I+1` is FIXED BINARY(16). It shows in PUT LIST's widths.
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

Left out for good: `%DICTIONARY` (the Common Data Dictionary), SORT's
callable interface, DECnet task-to-task files, and magnetic tape.

## 18. PCALC, a whole program

*(Phase 133.)* PCALC, the scientific calculator rewritten from govax's
Fortran 90 FCALC in PL/I, as an example of a large PL/I program.
