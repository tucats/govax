# govax PL/I User's Manual

This is the user's manual for PL/I on govax. It describes the PLI
command, the language that the command compiles (DIGITAL's VAX-11 PL/I),
PLIGRTL (the PL/I run-time library), and how to build, run, and debug
compiled programs. It is a companion to the [govax User's
Manual](USERS-GUIDE.md), which describes the rest of the system (DCL, files
and volumes, MACRO-32, LINK, LIBRARY, RUN, and the debugger), to the
[govax MACRO-32 User's Manual](MACRO32-MANUAL.md), which describes the
assembly language that the compiler writes, and to [Inside govax's
PL/I](PLI-INTERNALS.md), which describes how the compiler and PLIGRTL
work.

> **Status (2026-12-02).** The compiler accepts the VAX-11 PL/I language
> described in DIGITAL's 1983 manual, *Programming in VAX-11 PL/I*,
> except for the few forms that [section 17](#17-differences-from-vax-11-pli)
> lists as not yet supported. It also accepts the extensions from IBM
> PL/I that [section 19](#19-extensions-to-vax-11-pli) describes.
> PLIGRTL, the run-time library, performs all of a program's run-time
> work. Every example in this manual was run on govax, and the output
> shown is the output govax printed.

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
15. [The optimizer (/OPTIMIZE)](#15-the-optimizer-optimize)
16. [Listings and debugging](#16-listings-and-debugging)
17. [Differences from VAX-11 PL/I](#17-differences-from-vax-11-pli)
18. [PCALC: a complete program](#18-pcalc-a-complete-program)
19. [Extensions to VAX-11 PL/I](#19-extensions-to-vax-11-pli)

## 1. What PL/I on govax is

The govax PL/I compiler accepts programs written in VAX-11 PL/I,
DIGITAL's PL/I for VMS. VAX-11 PL/I is the ANSI PL/I General-Purpose
Subset ("Subset G") with DIGITAL's extensions, as described in
*Programming in VAX-11 PL/I* (1983) and the *VAX-11 PL/I User's Guide*
(1980). The compiler generates MACRO-32 and assembles it with the govax
MACRO assembler as it goes, so `PLI` writes an object module, as the
VAX-11 PL/I command does. LINK links the object module against
**PLIGRTL.EXE**, the PL/I run-time library, which is written in MACRO-32
and built into govax. `PLI/MACRO` also writes the MACRO-32 source, with
your PL/I source included as comments, so that you can read it or
assemble it yourself:

```text
$ PLI METRIC               ! METRIC.PLI -> METRIC.OBJ
$ LINK METRIC              ! METRIC.OBJ + PLIGRTL.EXE -> METRIC.EXE
$ RUN METRIC
```

PLIGRTL is a library written for govax. Its name, like the names of its
entry points (`PLIG$...`), includes a G for govax. It does for the govax
compiler what the VMS library PLIRTL.EXE does for DIGITAL's compiler, but
it is a different library: neither its name nor its entry points match
those of PLIRTL (`PLI$...`), so a govax system can hold both. The MACRO
sources for PLIGRTL are on the system volume, so you can read them,
change them, and build your own version if you wish. The same sources
build PLIGRTL on a real VAX. A compiled program needs that library to
run there, because VMS doesn't have PLIGRTL
([section 14](#14-pligrtl-the-run-time-library)).

The compiler is faithful to the language as the manuals
describe it, to the run-time behavior that they document, and to the
VAX calling standard. PL/I programs can therefore call VMS services and
routines written in other languages, and can be called by them. The
compiler does not attempt to reproduce the code that DIGITAL's compiler
generated. Where the manuals leave a rule undefined, the compiler makes
a choice; [section 17](#17-differences-from-vax-11-pli) lists those
choices.

## 2. A first program

The following program, SQUARES.PLI, prints the numbers 1 to 5 and their
squares:

```pli
SQUARES: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31);
    DO I = 1 TO 5;
        PUT SKIP LIST(I, I*I);
    END;
END SQUARES;
```

Every PL/I program consists of one or more procedures. `OPTIONS(MAIN)`
identifies SQUARES as the procedure that RUN starts. `DECLARE` gives the
variable `I` its type, a binary integer of up to 31 bits. The DO loop
executes its body for each value of `I` from 1 to 5, and `PUT SKIP LIST`
starts a new line and writes the items in the list on it. The `END`
statement of the procedure returns, which ends the program.

Three commands turn the program into an image and run it. The PLI
command compiles the source into an object module, LINK links the object
module with PLIGRTL, and RUN runs the image:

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

The PLI and LINK commands display nothing when they succeed. PUT LIST
writes each item as PL/I converts it to a character string. A FIXED
BINARY(31) value occupies 14 characters, right-justified, whatever its
value, and each item after the first starts at the next tab stop (tab
stops are every 8 columns) that is at least one blank past the end of
the previous item. [Section 14](#14-pligrtl-the-run-time-library)
describes the complete layout.

`PLI/MACRO SQUARES` also writes SQUARES.MAR, the MACRO-32 source from
which the object module was assembled. The file is designed to be read:
it contains the program's source lines as comments, each line placed
before the instructions generated from it.
[Section 13](#13-the-macro-file) shows a complete example.

If a program uses a feature of PL/I that the compiler does not yet
support, the compiler rejects it with a message that names the feature,
and writes no files. The compiler also displays a warning for a
variable that is used without being declared; PL/I gives such a
variable the attributes FIXED BINARY(31):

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
%PLIG-E-NOTIMPL, a pseudovariable as the target of a GET is not implemented
  at line 3 of DUA1:[WORK]CUBES.PLI;1
      GET LIST(SUBSTR(NAME, 1, 3));
               ^
%PLIG-W-IMPLICIT, I is used but never declared, and is FIXED BINARY(31) AUTOMATIC
  at line 4 of DUA1:[WORK]CUBES.PLI;1
      DO I = 1 TO 3;
         ^
%PLIG-I-SUMMARY, Completed with 1 error(s), 1 warning(s), 0 informational message(s)
```

That is the complete cycle: PLI, LINK, and RUN, and the messages that
appear when something is wrong. The sections that follow describe the
language that the compiler accepts, from declarations
([section 5](#5-declarations-scope-and-storage)) to record files
([section 11](#11-record-input-and-output-and-files)) and the VMS
services ([section 12](#12-calling-vms-from-pli)). The programs in the
govax `testdata/pli` directory, each with the output it must print,
exercise all of these features.

## 3. The PLI command

```text
PLI source[{,|+}...] [/[NO]OBJECT[=file]] [/[NO]MACRO[=file]]
    [/[NO]LIST[=file]] [/SHOW[=(option,...)]] [/[NO]CROSS_REFERENCE]
    [/[NO]CHECK[=(option,...)]] [/[NO]WARNINGS] [/[NO]ERROR_LIMIT[=n]]
    [/[NO]MACHINE_CODE[=option]] [/[NO]DEBUG[=(option,...)]]
    [/VARIANT[=string]] [/[NO]G_FLOAT] [/[NO]OPTIMIZE]
```

`PLI` compiles each source program into an object module for LINK to
link. The compiler generates MACRO-32, and the command assembles it in
memory with the govax MACRO assembler. `/MACRO` also writes the MACRO-32
to a file. A source file specified without a file type is assumed to be
`.PLI`. The source file and each output file can be a file on a mounted
volume or a host file; the command locates them as MACRO locates its
files (enclose a host path in quotation marks to preserve its case). By
default, the object module has the source file's name with the type
`OBJ`, and the MACRO file has the type `MAR`. Both are written to the
default directory.

- **A list.** Source files separated by commas are compiled separately,
  each to its own object module. If one compilation fails, its messages
  are displayed and the remaining files are still compiled. `$STATUS` is
  the status of the last compilation that failed.
- **Concatenated files.** Source files joined by `+` form a single
  compilation. The compiler reads them as one text, in order, and writes
  one object module, named for the first file. Any part of a file name
  that is omitted (device, directory, type) is taken from the preceding
  name.
- **Text libraries.** An element followed by `/LIBRARY` is a text
  library (default type `.TLB`) that supplies modules for that
  compilation's `%INCLUDE module;` statements. The file must be a text
  library. For example, `PLI PROG+DEFS/LIBRARY` compiles `PROG.PLI` with
  `DEFS.TLB`, which is searched before the libraries named by
  `PLI$LIBRARY` and before `SYS$LIBRARY:PLISYSDEF.TLB` ([section
  4](#4-source-text-and-the-preprocessor)).
- **`/OBJECT=file`** names the object module (a VMS file name without a
  type receives the type `OBJ`). **`/NOOBJECT`** suppresses the object
  module.
- **`/MACRO`** also writes the MACRO-32 source file. MACRO assembles that
  file into the same object module, apart from its headers.
  **`/MACRO=file`** names the file (a VMS file name without a type
  receives the type `MAR`). **`/NOMACRO`**, the default, writes no MACRO
  file. With `/NOOBJECT` and without `/MACRO`, `PLI` compiles the
  program and reports any messages, but writes no files. If the source
  is a host file whose type is already `MAR`, the command rejects
  `/MACRO` unless it names a different file, because the MACRO file
  would replace the source.
- **`/LIST`** writes a listing. By default the listing has the source
  file's name with the type `LIS`; **`/LIST=file`** names it. The listing
  is written even when the compilation has errors. If neither `/LIST`
  nor `/NOLIST` is specified, a batch job writes a listing and an
  interactive process does not, as with the VAX-11 PL/I command
  ([section 16](#16-listings-and-debugging)).
- **`/SHOW=(option,...)`** controls the contents of the listing. The
  defaults are `SOURCE` and `TERMINAL`. The other options are `INCLUDE`,
  `MAP`, `STATISTICS`, `TRACE`, `EXPANSION`, and `DICTIONARY`; each has a
  `NO` form, and `ALL` and `NONE` are also accepted. Specifying one
  option leaves the others unchanged. `/SHOW=NOTERMINAL` sends the
  compiler's messages to the listing only, not to the terminal.
- **`/CROSS_REFERENCE`** adds a cross reference for each block to the
  storage map in the listing. It implies `/LIST` and `/SHOW=MAP`.
- **`/CHECK`** (or `/CHECK=BOUNDS`, `/CHECK=ALL`) makes the program check
  each subscript that it computes against the bounds of its dimension,
  and the start and length of each SUBSTR against its string. The
  program raises ERROR when a value is out of range
  ([section 16.3](#163-check)). `/NOCHECK`, the default, and
  `/CHECK=NONE` disable all checks.
- **`/NOWARNINGS`** suppresses the display of warnings at the terminal.
  Informational messages and the summary are still displayed, and the
  warnings are still counted in the summary and in `$STATUS` and still
  appear in the listing. `/WARNINGS` is the default.
- **`/ERROR_LIMIT=n`** stops the compilation with `%PLIG-F-ERRLIMIT`
  after n errors and warnings have been reported. A fatal error always
  stops the compilation immediately. The default is 100,
  `/NOERROR_LIMIT` sets the limit to 1000, and n can be from 1 to 32767.
- **`/MACHINE_CODE`** includes the generated code in the listing
  ([section 16.4](#164-machine_code)) and implies `/LIST`. The value
  `INTERSPERSED` (the default), `BEFORE`, or `AFTER` specifies where the
  code appears.
- **`/DEBUG`** (`=ALL` or `=SYMBOLS`) prepares the program for the
  debugger. The object module contains debugger records, and the
  command also writes the MACRO file, with the compiler's table of the
  program's blocks and variables, because the debugger reads both.
  `/DEBUG=NOTRACEBACK` omits even the traceback records, and
  `/DEBUG=NONE` omits all records. The default (`/NODEBUG`, or
  `/DEBUG=TRACEBACK`) writes traceback records only. To debug the image,
  link it with `LINK/DEBUG`.
- **`/VARIANT=string`** sets the value that the preprocessor function
  `VARIANT()` returns, so that one source can be compiled in several
  variants ([section 4](#4-source-text-and-the-preprocessor)). An
  unquoted value is converted to uppercase; a quoted value is used as
  typed (`/VARIANT="special"`). Without the qualifier, or without a
  value, `VARIANT()` returns `''`.
- **`/G_FLOAT`** selects the floating-point formats (Table 8-3 of the
  1983 manual). Without the qualifier, FLOAT BINARY of 1 to 24 bits and
  FLOAT DECIMAL of 1 to 7 digits use F_floating, and FLOAT BINARY of 25
  to 53 bits and FLOAT DECIMAL of 8 to 15 digits use D_floating. A larger
  precision is reduced to 53 bits or 15 digits, with the warning
  `FLOATPREC`. With the qualifier, the second range uses G_floating, and
  54 to 113 bits or 16 to 34 digits use H_floating.
- **`/OPTIMIZE`** (the default) runs the optimizer's passes, which
  produce code that does what the program specifies in fewer
  instructions. The header of the MACRO file names the passes ([section
  15](#15-the-optimizer-optimize)). **`/NOOPTIMIZE`** generates the code
  as the compiler first selects it, one statement at a time, which is
  easier to follow in the MACRO file and in the debugger.

The compiler reports each problem with the line on which it occurs, and
ends any compilation that reported a message with a summary:

```text
%PLIG-E-NOTIMPL, a pseudovariable as the target of a GET is not implemented
  at line 14 of DUA1:[WORK]METRIC.PLI;1
        GET LIST(SUBSTR(LINE, 1, 4));
                 ^
%PLIG-I-SUMMARY, Completed with 1 error(s), 0 warning(s), 0 informational message(s)
```

A compilation with nothing to report displays nothing. After an error
(E) or a fatal error (F), no files are written, so a failed compilation
never replaces the output of a successful one. `$STATUS` is then
`PLIG-E-ENDNOOBJ` (`PLIG-E-ENDDIAGS` with `/NOOBJECT`), which is not
displayed, because the summary has already reported the errors. After
warnings (W), the files are written and `$STATUS` is
`PLIG-W-ENDDIAGS`, a warning. The MACRO-32 that the compiler generates
always assembles without messages. If it did not, the cause would be an
error in the compiler, which reports it as `%PLIG-F-COMPILERBUG` and
writes no files.

The MACRO file contains the program's code. It begins with a storage
map of the procedure's stack frame and its constant data. Each source
line appears as a comment, with its line number, before the code of the
first statement on that line:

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

LINK finds `PLIG$IO_BEGIN` and the other stream I/O routines in
PLIGRTL ([section 14](#14-pligrtl-the-run-time-library)), so the
program runs:

```text
$ LINK METRIC
$ RUN METRIC
Hello
```

From the host shell, `govax pli source...` runs the command. It accepts
the options `--object file` or `--no-object`, `--macro file` (equivalent
to `/MACRO=file`; the option always requires a file name) or
`--no-macro`, `--variant string` (the value is used as typed),
`--g-float` (`/G_FLOAT`), and `--optimize` or `--no-optimize`.
`govax pli a+b+defs/library` concatenates files as `+` does.
`HELP PLI` describes the command.

`govax pli` also accepts `--list` or `--list-file FILE`, `--show KEYS`,
`--cross-reference`, `--check KEYS`, `--no-warnings`, `--error-limit N`,
`--machine-code PLACE`, and `--debug KEYS`, each equivalent to the
qualifier of the same name.

## 4. Source text and the preprocessor

A PL/I program is read in two steps before it is compiled. First, its
text is read as free-form source (section 4.1). Then the
**preprocessor** executes the program's `%` statements, which form a
small programming language of their own that runs during compilation.
Preprocessor statements can include other files (section 4.2), give
names constant values (section 4.3), maintain the preprocessor's own
variables (section 4.4), substitute those variables' values into the
program's text (section 4.5), select which parts of the program are
compiled (section 4.6), and run procedures that generate program text
(section 4.7). The compiler proper sees only the text that the
preprocessor produces. The rules are those of chapter 20 of the 1983
manual. Section 4.10 summarizes the rules that most often cause
surprises, and section 17 lists the places where govax had to choose a
behavior.

A preprocessor statement starts with `%` and ends with a semicolon, as
in `%DECLARE N FIXED;`. A label follows the `%`, as in `%DONE: ;`. The
compiler proper never sees these statements, only the text that they
produce.

### 4.1 Free-form source and comments

PL/I source is free-form. A statement ends with a semicolon, can begin
in any column, can continue onto following lines, and can share a line
with other statements. Every column of a line is read; there are no
margins. Blanks, tabs, line ends, and form feeds all separate tokens.
A name or a number must be on one line. A character-string constant is
the only token that can continue onto the next line. The line end is
discarded and the string continues from the first column of the next
line, so any blanks at the start of that line are part of the string:

```pli
A = 'THIS IS A VERY LONG STRING THAT MUST BE CONTI
NUED ON MORE THAN ONE LINE';
```

Two consecutive apostrophes inside a string represent one apostrophe:
`'IT''S'`.

A comment runs from `/*` to the next `*/`. Comments can span lines and
can appear anywhere a blank can appear (`DECLARE/*COUNTER*/A FIXED;`
declares `A`). Comments do not nest: the first `*/` ends a comment,
regardless of which `/*` began it. A `/*` inside a string is part of the
string. A comment or a string that is still open at the end of a file
is an error, reported at the point where it began; it does not continue
into the next file of a `+` list.

### 4.2 `%INCLUDE`

`%INCLUDE 'file';` reads another file into the compilation at the point
where the statement appears, either between statements or in the middle
of one. A file name without a type is assumed to be `.PLI`. A file name
without a device or directory refers to the directory of the including
file, regardless of the default directory, and a host file name is
relative to the directory of the including file. Included files can
include other files, to a maximum depth of four. A file that cannot be
read is a fatal error: the compiler stops and writes no files. An
`%INCLUDE` in text that the preprocessor skips (section 4.6) is never
executed, so its file does not need to exist.

```text
$ TYPE [SRC]LIMITS.PLI
DECLARE LIMIT FIXED BINARY(31) STATIC INITIAL(100);
$ TYPE [SRC]SIEVE.PLI
SIEVE: PROCEDURE OPTIONS(MAIN);
%INCLUDE 'LIMITS';
...
```

In the MACRO file, the lines of an included file follow the line that
includes them, and each is marked with its include depth:

```text
;    2  %INCLUDE 'LIMITS';
; %INCLUDE file 1 deep: DUA1:[SRC]LIMITS.PLI;1
;1   1  DECLARE LIMIT FIXED BINARY(31) STATIC INITIAL(100);
; Continuing DUA1:[SRC]SIEVE.PLI;1
```

**`%INCLUDE module;`**, with a name that is not enclosed in apostrophes,
reads a module from a text library instead. The module is taken from the
first library that contains it, in the following search order:

1. The libraries that the compilation names with `/LIBRARY`, in the
   order given, wherever they appear in the `+` list.
2. The libraries that the logical name `PLI$LIBRARY` names (a search
   list can name several), taken from the first of the process, job,
   group, and system tables that defines it.
3. `SYS$LIBRARY:PLISYSDEF.TLB`, if it exists.
4. The modules built into govax (the system volume has a readable copy,
   `SYS$LIBRARY:PLIGSYSDEF.TLB`). These include the VMS definitions as
   `%REPLACE` statements (`$SSDEF`, `$IODEF`, `$JPIDEF`, ...), the
   structures of `$STSDEF` and `$CHFDEF`, a module for each system
   service that declares it as an external entry (`%INCLUDE
   SYS$ASSIGN;`), as Appendix B of the manual describes, and a module for
   each LIB$ routine (`%INCLUDE LIB$GET_INPUT;`).

```text
$ LIBRARY/CREATE/TEXT DEFS LIMITS.PLI
$ DEFINE PLI$LIBRARY DEFS
$ PLI SIEVE
```

A module that none of these libraries contains is a fatal error
(`%PLIG-F-INCLMODULE`). So is a library in the search list that cannot
be read or is not a text library (`%PLIG-F-INCLLIBRARY`). A module counts
toward the maximum include depth of four as a file does, and an
`%INCLUDE 'file';` in a module reads a file from the library's
directory. In the MACRO file, the lines of a module are marked as the
lines of a file are, with the module named after its library:
`; %INCLUDE file 1 deep: DUA1:[SRC]DEFS.TLB;1(LIMITS)`.

### 4.3 `%REPLACE`

`%REPLACE name BY constant;` makes a name represent a constant (section
20.2.3.19 of the 1983 manual):

```pli
%REPLACE TABLE_SIZE BY 100;
DECLARE TABLE(TABLE_SIZE) FIXED BINARY(31);
```

From the statement to the end of the compilation (across procedures and
`%INCLUDE` files), each later use of the name is replaced by the
constant, which can be a number, a floating-point constant, a character
string, or a bit string. An integer value can be used wherever a
constant is required, such as the bounds of an array or the length of a
string. A later `%REPLACE` of the same name replaces the value from that
point on. Where the manual does not specify a rule, govax makes the
following choices:

- The value can have a sign, and a signed value is treated as one
  operand (after `%REPLACE LOW BY -5;`, `LOW ** 2` is 25, not -25).
- A PL/I keyword (a statement or attribute keyword, or an option keyword
  of a statement, such as `THEN` or `FILE`) cannot be replaced
  (`%PLIG-E-REPLKEYWORD`).
- A name that is both replaced and declared is also replaced in its
  declaration, and the parser then reports the resulting error.

A `%REPLACE` name can also appear in a preprocessor expression (section
4.4), where it represents its constant: `%IF TABLE_SIZE > 50 %THEN ...`.

### 4.4 Preprocessor variables and expressions

`%DECLARE` (or `%DCL`) declares the preprocessor's own variables. There
are three types, each with a fixed precision and initial value:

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
its declaration, including `%INCLUDE` files. It can have the same name
as one of the program's variables. The two remain separate; section 4.5
describes when the preprocessor variable replaces the program's
variable in the text. A second `%DECLARE` of the same name is an error.

`%target = expression;` assigns a value to a preprocessor variable. The
expression can be any PL/I expression that the preprocessor can
evaluate: constants, preprocessor variables, `%REPLACE` names, the
operators (`+ - * / **`, the comparison operators, `& | ^`, and `||`),
and the built-in functions listed below. Arithmetic is performed in
FIXED DECIMAL(10,0). A fraction is discarded (`7/2` is 3). A value of
more than ten digits raises FIXEDOVERFLOW, and division by zero raises
ZERODIVIDE; both are errors. Values are converted between the three
types by the PL/I rules. A FIXED value converted to CHARACTER is 13
characters, right-justified, so `TRIM` is often needed. A CHARACTER
value converted to FIXED must be a number. A shorter bit string assigned
to a BIT variable is padded on the right with `0`s. A value that is
truncated to fit (beyond 255 characters or 31 bits) produces the warning
`PREPTRUNC`.

The built-in functions are those of Table 20-2 of the manual. Each
function is written with parentheses, even when it has no arguments
(`DATE()`):

| Kind | Functions |
| ---- | --------- |
| Arithmetic | `ABS(x)`, `MAX(x,y)`, `MIN(x,y)`, `MOD(x,y)`, `SIGN(x)` |
| Strings | `COPY(s,n)`, `INDEX(s,c)`, `LENGTH(s)`, `SEARCH(s,c)`, `SUBSTR(s,i[,j])`, `TRANSLATE(s,c[,d])`, `TRIM(s[,e,f])`, `VERIFY(s,c)` |
| Conversion | `BYTE(n)`, the ASCII character with code n; `RANK(c)`, the code of character c |
| Time | `DATE()`, as `YYMMDD`; `TIME()`, as `HHMMSSXX`; both give the time of the compilation |
| The compilation | `ERROR()`, `WARN()`, `INFORM()` (section 4.8); `LINE()`, the line on which the statement ends; `VARIANT()`, the value of the PLI command's `/VARIANT` qualifier |

### 4.5 Replacement: `%ACTIVATE` and `%DEACTIVATE`

While a preprocessor variable is **active**, each occurrence of its name
in the program's text (outside strings and `%` statements) is replaced
by its value. A CHARACTER value is replaced by its characters, which are
read as program text (so `'''YES'''`, whose value is `'YES'`, becomes a
string constant). A FIXED value is replaced by its number, and a BIT
value by a bit-string constant. `%DECLARE` makes a variable active,
`%DEACTIVATE` makes it inactive, and `%ACTIVATE` makes it active again.
The following program, ACTIVATE.PLI, is the manual's example (section
20.2.3.3). Its preprocessor variables A and B have the same names as
program variables:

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

The first `C = A + B;` is compiled as `C = 1 + 2;` and prints 3. After
`%DEACTIVATE B`, the second is compiled as `C = 1 + B;`, which uses the
program's variable B, and prints 901. The complete program is
`testdata/pli/activate.pli` in the govax sources:

```text
$ RUN ACTIVATE
             3
           901
          1102
          2000
            12
```

A replacement value is **rescanned**: any active names in it are
replaced in turn. `%ACTIVATE name NORESCAN;` inserts the value without
rescanning it. `%ACTIVATE` of a name that is not a preprocessor variable
declares it as FIXED and produces a warning. A value that would merge
with the adjacent text (an unclosed string or comment, or a `%`) is an
error, `PREPVALUE`. A replacement value is always a separate piece of
program text and is never joined to the text around it.

### 4.6 Conditional compilation: `%IF`, `%DO`, and `%GOTO`

```pli
%IF test %THEN action [%ELSE action]
```

evaluates the test. If any bit of the result is 1, the preprocessor
performs the `%THEN` action; otherwise it performs the `%ELSE` action,
if there is one. An action is one preprocessor statement, the null
statement `%;`, or a group, `%DO; ... %END;`, which can contain program
text as well as preprocessor statements. The text of the action that is
not performed is **skipped**: none of its statements is executed, its
program text is not compiled (it does not even have to be valid PL/I),
and its `%INCLUDE` statements are not executed. `%DO` only forms a
group; it is never a loop.

`%GOTO label;` skips the text up to the preprocessor statement that has
that label, which must come later in the source. The preprocessor moves
only forward. A label on a null statement, as in `%DONE: ;`, provides a
target.

The `/VARIANT` qualifier and the `VARIANT()` function select between
builds of one program. GREETING.PLI is the manual's example (sections
20.2.1 and 20.2.4.4); the preprocessor generates its greeting:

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

The value of T has two levels of quotation marks. The preprocessor
string `'''Compiled for ...'''` has the value `'Compiled for ...'`, which
in the program's text is a string constant. Here is the program built
each way:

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

The SPECIAL build prints `Compiled for "SPECIAL"` followed by the line
that SPECIAL.SRC adds. The NONE build compiles without messages and
prints `Compiled for "NONE"`. The `"Test"` build prints `"Test" is an
unknown variant`. The program and its builds are in
`testdata/pli/variants` in the govax sources.

### 4.7 Preprocessor procedures

A preprocessor procedure is a function that runs during compilation:

```pli
%name: PROCEDURE [(parameter, ...)] [STATEMENT] RETURNS(type);
    statements
END;
```

The statements in the body do not need a `%`. `RETURN (expression);`
ends the procedure and converts the value to the RETURNS type
(CHARACTER, FIXED, or BIT). A parameter that the body declares
(`DECLARE X FIXED;`) has the declared type; any other parameter is
CHARACTER. A procedure can access only its parameters and its own
variables, never a variable declared outside it. A procedure can call
itself.

A `%` statement calls a procedure as a function whose arguments are
expressions: `%Y = F(10);`. In the program's text, a procedure's name
and arguments are replaced by its value, which is read as program text
and rescanned. In program text, the arguments are the text between the
commas and parentheses (`F(Q(E,D), XYZ)` has two arguments, `Q(E,D)` and
`XYZ`), and each is converted to the type of its parameter. The
manual's example (section 20.2.3.18), PPFIB.PLI, computes Fibonacci
numbers during compilation:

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
until Y is deactivated and the program's variable Y is used.

A procedure with the **STATEMENT** option can be used as a statement.
Its arguments can be given by keyword, in the form `NAME(text)`, in any
order, and the statement ends with a semicolon. Given the following
procedure:

```pli
%SHOW: PROCEDURE(WHAT, VALUE) STATEMENT RETURNS(CHARACTER);
    RETURN('PUT SKIP LIST(''' || WHAT || ''', ' || VALUE || ');');
END;
```

each of these statements becomes `PUT SKIP LIST('Count', N);`:

```pli
SHOW WHAT(Count) VALUE(N);
SHOW VALUE(N) WHAT(Count);
SHOW (Count, N);
```

A procedure is active as soon as it is defined; `%DEACTIVATE` and
`%ACTIVATE` also accept procedure names. Calls can be nested to a depth
of 200, and the procedures of one compilation can execute a total of
one million statements. If either limit is exceeded, the compilation
reports it and the calls end.

### 4.8 User-defined messages

`%INFORM`, `%WARN`, `%ERROR`, and `%FATAL` each issue a message with the
severity of the statement, in the same form as the compiler's own
messages. The text of the message is the value of a preprocessor
expression, truncated to 64 characters:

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

These messages are counted in the summary in the same way as the
compiler's own messages. An `%ERROR` prevents the object module (and any
MACRO file) from being written, and a `%FATAL` ends the compilation
after its message. The built-in functions `ERROR()`, `WARN()`, and
`INFORM()` return the number of user-defined messages of each severity
issued so far. `LINE()` returns the number of the line on which the
calling statement ends, and `VARIANT()` returns the value of the
command's `/VARIANT` qualifier. `%DICTIONARY`, which reads VAX-11 Common
Data Dictionary definitions, is an error, because govax has no CDD.

### 4.9 Listing controls

`%LIST_ALL`, `%LIST_INCLUDE`, `%LIST_MACHINE`, `%LIST_SOURCE`,
`%LIST_DICTIONARY` and their `%NOLIST_` forms, `%PAGE`,
`%TITLE expression;`, and `%SBTTL expression;` control the listing
([section 16](#16-listings-and-debugging)). Each takes effect on the
line after the one on which the statement ends. A `%NOLIST_x` statement
suppresses that part of the listing until a `%LIST_x` statement
restores it. These statements do not nest, and they can only reduce
what `/SHOW` requests. `%PAGE` starts a new page. `%TITLE` and `%SBTTL`
(truncated to 30 characters) set the heading of the pages that follow;
if they appear before the program's first statement, they also set the
heading of the first page.

### 4.10 Common pitfalls

- **A BIT variable is 31 bits long.** `%FLAG = '1'B;` sets it to `1`
  followed by thirty `0`s, so `^FLAG` contains thirty `1`s and is true.
  Test `FLAG = '0'B` instead.
- **`%GOTO` moves only forward**, and `%DO` does not loop, so a
  preprocessor loop must be written as a recursive procedure, as PPFIB's
  F is, or as in this procedure, which generates assignments for a
  table:

  ```pli
  %ASSIGNMENTS: PROCEDURE(N, P, COUNT) STATEMENT RETURNS(CHARACTER);
      DECLARE (N, P, COUNT) FIXED;
      IF N >= COUNT THEN RETURN('');
      RETURN('POWERS(' || TRIM(N) || ') = ' || TRIM(P) || ';'
          || ASSIGNMENTS(N + 1, P + P, COUNT));
  END;
  ASSIGNMENTS(0, 1, 8);
  ```

- **An argument in program text is text.** In
  `ASSIGNMENTS(0, 1, SIZE-1)`, where SIZE is a `%REPLACE` name for 8,
  the parameter receives the text `8-1`, which is not a number, so a
  CONVERSION error occurs.
- **Quotation marks are removed one level at a time.** A string in a `%`
  statement loses its outer quotation marks. For the program's text to
  contain a string constant, the value must have quotation marks of its
  own, as in `'''text'''`.

## 5. Declarations, scope, and storage

A declaration gives a name its attributes: its data type, its
dimensions or members, where it is stored, and where else it is known.
This section describes how govax interprets declarations and lays out
storage. Every declaration form in the 1983 manual is accepted and
checked. Where a program uses an attribute whose code generation is not
yet implemented, the compiler reports `NOTIMPL` and names the
attribute.

### 5.1 An example

GRADES.PLI keeps the test scores for a class in a table declared
outside the procedure. The table is an array of structures, each of
which contains an array:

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

The declarations use most of the features this section describes:

- `%REPLACE` names for the dimensions of the table
  ([section 4](#4-source-text-and-the-preprocessor)).
- A structure, CLASS, of three elements, each a name and three scores
  numbered from 0.
- INITIAL lists with an iteration factor, `(3) 60`.
- A factored declaration, `(I, J) FIXED BINARY(31)`.
- A STATIC variable inside the procedure.
- BEST, declared LIKE TOTALS.

`SCORE(I, J)` is the Jth score of the Ith element of CLASS: a member of
an array of structures takes the structure's dimensions before its own.

### 5.2 The DECLARE statement

```pli
DECLARE name attributes [, name attributes] ... ;
```

`DCL` is the abbreviation of DECLARE. A name's attributes can appear in
any order, and most have a short form: `BIN` for BINARY, `DEC` for
DECIMAL, `CHAR` for CHARACTER, `PIC` for PICTURE, `VAR` for VARYING,
`PTR` for POINTER, `AUTO` for AUTOMATIC, `CTL` for CONTROLLED, `DEF` for
DEFINED, `POS` for POSITION, `INT` and `EXT` for INTERNAL and EXTERNAL,
`SEQ` for SEQUENTIAL, `ENV` for ENVIRONMENT, and `INIT` for INITIAL.
Every attribute in Table 7-3 of the manual is accepted in every spelling
that the table gives. A word that is not an attribute produces
`%PLIG-E-NOTATTR`.

**Factored declarations.** Names in parentheses share the attributes
written after the parentheses, and lists can be nested:

```pli
DECLARE (A, B) FIXED BINARY(15), (C, D) CHARACTER(10);
DECLARE ((I, J) FIXED BINARY(31), (LOW, HIGH) FIXED BINARY(15)) STATIC;
DECLARE (X, Y)(4) FIXED;                 /* two arrays of 4 */
```

Each name receives its own attributes first, then the attributes of
each enclosing list, from the innermost outward (section 11.1.3 of the
manual). An attribute given twice to the same name, once directly and
once by a list, produces `%PLIG-E-ATTRTWICE`.

**Defaults.** Any attribute that a declaration omits is supplied by
Table 8-1 of the manual, so every name has a complete set of
attributes:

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

A precision is checked against the range for its type (FIXED BINARY 1
to 31, FIXED DECIMAL 1 to 31, FLOAT BINARY 1 to 113, FLOAT DECIMAL 1 to
34), and a scale factor against its own range. A length or a bound can
be a constant expression (`CHARACTER(2*5)`). A length or bound that the
program computes is a *run-time extent*. It is evaluated when the
variable's block starts (AUTOMATIC), when the variable is allocated
(BASED and CONTROLLED), or from the argument (a parameter declared with
`*`). STATIC variables cannot have run-time extents. Sections 5.4 and
5.5 describe where run-time extents are allowed.

**Conflicts.** Attributes that cannot be combined, under the rules in
chapters 8 to 16 of the manual, are reported at the later of the two
keywords:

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
```

A keyword that requires another (VARYING without CHARACTER, RETURNS
without ENTRY) produces `%PLIG-E-ATTRNEEDS`, and an attribute that a
parameter cannot have (INITIAL, STATIC, ...) produces
`%PLIG-E-ATTRNOTHERE`. Messages that cite a section of the 1983 manual
give its number in parentheses.

### 5.3 Blocks and scope

A program is a tree of **blocks**: each external procedure, the
procedures and BEGIN blocks inside it, and so on to any depth. A name
declared in a block is known in that block and in every block nested
inside it, unless an inner block declares the same name again, which
hides the outer declaration within the inner block. A reference to a
name resolves to the declaration in the innermost enclosing block that
declares it.

Declarations can also appear **outside every procedure**, before or
between procedures, as CLASS does in GRADES.PLI. Such names are known in
every procedure of the compilation, and their variables are STATIC
(section 11.1.4 of the manual); AUTOMATIC is not allowed there
(`%PLIG-E-OUTSIDEAUTO`). A BASED variable declared outside every
procedure can have bounds or extents that are expressions of STATIC
variables also declared there. Every procedure in the file then shares
one array, whose size depends on the values of those variables when the
array is allocated and used:

```pli
DECLARE ROWS(N) FLOAT BINARY(53) BASED(ROWS_AT),
        N FIXED BINARY(31) STATIC INITIAL(0), ROWS_AT POINTER STATIC;
```

Some names are declared by the way they are used. These are the
**contextual declarations** that the manual lists:

- A statement label is a label constant of its block, and `PART(1):` is
  an element of a label array.
- A procedure's name and its ENTRY labels are entry constants of the
  enclosing block; for an external procedure, they are EXTERNAL.
- `SYSIN` and `SYSPRINT` are the standard files when a `FILE(...)`
  option names them.
- The name of a built-in function used with arguments (`LENGTH(S)`)
  refers to the built-in function, and so does any later use of the name
  without arguments.

Any other name that is used without a declaration is FIXED BINARY(31)
AUTOMATIC in its external procedure, and produces `%PLIG-W-IMPLICIT`. A
name that is called, or given arguments, without a declaration is an
error, `UNDECLCALL` or `UNDECLAPPLY`, because it would otherwise be an
undeclared function.

**INTERNAL and EXTERNAL.** An INTERNAL name is known only as the scope
rules above allow. An EXTERNAL name refers to the same object wherever
it is declared: in every block of the compilation, and in every module
linked with it. Two declarations of the same EXTERNAL name in one
compilation must agree in data type, dimensions, extents, and members
(`%PLIG-E-EXTDISAGREE`). If both have INITIAL, their values must also
agree (`%PLIG-E-EXTINITIAL`). To initialize an EXTERNAL variable in one
module and use it in others, declare it with INITIAL in that module and
without INITIAL in the others, and compile the modules separately
([section 5.7](#57-storage-classes)).

### 5.4 Arrays

```pli
DECLARE TABLE(100) FIXED BINARY(31);          /* TABLE(1) to TABLE(100) */
DECLARE DAYS(0:6) CHARACTER(9);               /* DAYS(0) to DAYS(6) */
DECLARE GRID(-5:5, 10) FIXED BINARY(15);      /* 11 rows of 10 */
```

A dimension is written `[lower:]upper`; the lower bound is 1 if it is
omitted. An array can have at most 8 dimensions. Each bound is an
integer, given as a literal or as a constant expression (a `%REPLACE`
name is allowed), and the lower bound cannot be greater than the upper
bound (`(5:5)` is one element). Elements are stored in row-major order:
the rightmost subscript varies fastest.

`A(I, J)` refers to an element; it must have as many subscripts as the
array has dimensions (`%PLIG-E-SUBSCRIPTS`). A subscript can be any
FIXED BINARY expression or integer constant. A constant subscript is
checked against its bounds during compilation (`%PLIG-E-SUBRANGE`). A
computed subscript is checked only when the program is compiled with
`/CHECK=BOUNDS` (section 16.3); otherwise, an out-of-range subscript
refers to some other storage.

A whole array, named without subscripts, can be assigned and written:

```pli
TABLE = 0;                 /* every element */
COPY = TABLE;              /* another array of the same type and bounds */
PUT LIST(TABLE);           /* every element, in row-major order */
```

An array assigned to another array must have the same type and bounds
(`%PLIG-E-ARRAYASSIGN`). VAX-11 PL/I has no array expressions (section
10.1.4 of the manual); govax accepts the IBM form, `TABLE = COPY * 2 +
1`, as an extension ([section 19](#19-extensions-to-vax-11-pli)). A
whole array used anywhere else is an error (`%PLIG-E-ARRAYSCALAR`).

Three built-in functions describe the shape of an array. Each returns
FIXED BINARY(31). The argument d is a dimension number, an integer
constant from 1 to the number of dimensions of the array
(`%PLIG-E-BOUNDDIM`), and the first argument must be a whole array
(`%PLIG-E-BOUNDARRAY`):

| Built-in | Value |
|---|---|
| `DIMENSION(a, d)` (or `DIM`) | the number of elements in dimension d |
| `HBOUND(a, d)`, `LBOUND(a, d)` | the upper and lower bounds of dimension d |

With `GRID` declared as above, `DIM(GRID, 1)` is 11 and
`LBOUND(GRID, 1)` is -5.

**Bounds computed at block entry.** The bounds of an AUTOMATIC array
can be expressions, which are evaluated each time its procedure or
begin block starts (section 10.1.1 of the manual). The array keeps those
bounds until the block ends, even if the variables in the expressions
change later:

```pli
SOLVE: PROCEDURE(N);
    DECLARE N FIXED BINARY(31);
    DECLARE A(N, N) FLOAT BINARY(53), PIVOT(N) FIXED BINARY(31);
    DECLARE 1 ROW(0:N), 2 KEY FIXED BINARY(31), 2 VALUE(3) FLOAT;
    ...
```

When the size is not known until partway through a procedure, a begin
block at that point can declare the array:

```pli
COUNT = ...;
BEGIN;
    DECLARE WORK(COUNT) FLOAT BINARY(53);
    ...
END;
```

A bound can use parameters and the variables of outer blocks, but not
another variable of the array's own block, which has no value yet when
the block starts (`%PLIG-E-BOUNDLOCAL`). If an upper bound is below its
lower bound, that dimension, and therefore the array, has no elements.
Each activation of the block has its own array, so a recursive
procedure gets an array of the size that each call computes. The
elements, the bound built-in functions, `/CHECK=BOUNDS`, and the
debugger all use the bounds computed when the block started.

An array of scalars with computed bounds can be used as a whole, like
any other array. It can be assigned a scalar (`A = 0`), assigned to or
from another array (`A = B`), read and written by GET and PUT, and
passed to a parameter with `*` bounds (section 7.6), to an ANY
parameter, or by `DESCRIPTOR`. `ADDR` returns the address of its first
element, and `SIZE` returns the current size of its elements in bytes.
An array of structures with computed bounds can also be used as a
whole. It can be assigned a scalar, which is assigned to every base
member of every element; it can be assigned another array of structures
of the same shape and number of dimensions; and it can be read and
written by GET and PUT. A member of such an array, `ROW.KEY`, can be
read and written as a whole but, as with constant bounds, cannot be
assigned (`%PLIG-E-UNCONNECTED`).

An array can be assigned to another array of the same element type and
number of dimensions whenever their bounds agree. Where both bounds of a
dimension are constants, they must be the same
(`%PLIG-E-ARRAYASSIGN`). Where either bound is computed, the compiler
cannot check, and the elements are copied in order using the target's
bounds. Under `/CHECK=BOUNDS`, the bounds of each dimension are compared
first, and a difference raises the ERROR condition, with ONCODE
`PLI$_SUBRANGE1` for the first dimension, `PLI$_SUBRANGE2` for the
second, and so on.

INITIAL assigns values to the elements of such an array at each block
entry, as many as the array has. Excess values in a longer list are
discarded, a shorter list leaves the remaining elements unchanged, and
an iteration factor can also be computed:

```pli
DECLARE ROW(N) FLOAT INITIAL((N) 0), TOP(2:N+1) FIXED INITIAL(1, 2, 3);
```

For an AUTOMATIC array of strings whose length is computed,
`S(N) CHARACTER(L)`, the length is also computed at block entry,
whether the bounds are constants or not. Every element is a string of
that length, padded or truncated on assignment as a CHARACTER(L) scalar
is, and the whole array can be used as any array with computed bounds
can. The computed bounds of a CONTROLLED array are evaluated at each
ALLOCATE (section 8.4), those of a DEFINED array at block entry (section
8.5), and those of a BASED array at ALLOCATE and at each reference
(section 8.6).

A member of a structure can have computed bounds of its own when the
structure is AUTOMATIC (section 5.5). The following are not yet
supported: computed bounds on unaligned bit strings and areas, a BASED
or CONTROLLED array of strings whose length is computed, and a member
with computed bounds in a CONTROLLED or DEFINED structure. The bounds of
a STATIC array must be constants (`%PLIG-E-BOUNDCONST`).

### 5.5 Structures

A structure is declared with level numbers. Level 1 names the
structure, and each later name with a higher level number is a member of
the nearest preceding name with a lower level number. Only the
lowest-level members, the *base members*, have data types.

```pli
DECLARE 1 PAYROLL,
          2 NAME,
            3 LAST CHARACTER(20),
            3 FIRST CHARACTER(15),
          2 HOURS(7) FIXED BINARY(15),
          2 RATE FIXED BINARY(31);
```

A member can be referred to by its own name if no other name that it
could refer to is in scope (`RATE`), or it can be **qualified** by the
names of its enclosing structures, separated by periods:
`PAYROLL.RATE`, `NAME.LAST`, `PAYROLL.NAME.LAST`. Intermediate names can
be omitted (`PAYROLL.LAST`). A complete qualification takes precedence
over partial ones. If two names are still possible, the reference
produces `%PLIG-E-AMBIGUOUS`. The attributes allowed on a structure are
limited by section 10.2.1 of the manual: only the major structure can
have a storage class or scope, and no member can be STATIC, EXTERNAL,
READONLY, or similar (`%PLIG-E-STRUCTATTR`, `MEMBERATTR`).

**Arrays of structures.** A dimension on a structure is inherited by
its members, ahead of their own dimensions. In GRADES.PLI, CLASS has 3
elements and SCORE has 3 of its own, so `SCORE` takes two subscripts,
`SCORE(I, J)`. The subscripts can be written wherever the names appear,
in order, so `CLASS(I).SCORE(J)` refers to the same element. Every
subscript must be given, because VAX-11 PL/I has no cross sections. The
govax IBM extension accepts cross sections in array expressions
([section 19](#19-extensions-to-vax-11-pli)).

**LIKE** copies the members of another structure:

```pli
DECLARE 1 BEST LIKE TOTALS;
```

BEST receives copies of the members of TOTALS, with all their
attributes, but not the dimension or storage class of TOTALS. The named
structure can be declared after the LIKE, but a structure declared with
LIKE cannot have members of its own. Because every attribute is copied,
**INITIAL lists are also copied**. A structure declared LIKE an
initialized *array* of structures therefore receives lists that are too
long for its own members (`%PLIG-E-TOOMANYINIT`). Declare such a
structure in full instead.

**UNION** on a structure (`DECLARE 1 WORD UNION, 2 L FIXED BINARY(31),
2 B(4) CHARACTER(1);`) places all its members at the same location, so
that they overlay one another. The size of a union is the size of its
largest member.

**Whole structures**, like whole arrays, can be assigned and written. A
structure can be assigned another structure of the same shape (the same
member types and dimensions, in order, regardless of their names;
otherwise `%PLIG-E-STRUCTASSIGN`), or a scalar, which is assigned to
every base member (`TOTALS = 0;`). PUT LIST writes every base member in
order, and writes an array of structures one structure at a time.

**Layout.** Members are *packed*: each starts at the next free byte,
with no padding for alignment, and an unaligned BIT member starts at the
next free bit. All members of a union start at the union's location. A
structure that is not part of another structure is placed on a longword
boundary.

**Members with computed extents.** The members of an AUTOMATIC
structure can have extents computed when the block starts, as an
AUTOMATIC variable can (section 5.4). Such a member can be an array with
bounds that are expressions, or a `CHARACTER(n)` or `AREA(n)` where n is
an expression. The members that follow such a member are offset by its
size, which is computed again for each activation:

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

`SIZE(S)` is then 2 + 8N·2 + L + 4N + 3 bytes, and `SIZE(S.T)` is
L + 4N. Such a structure can be used as any other structure can:
through its members, the elements and bounds of its member arrays, PUT
and GET of the structure or its parts, assignment of a scalar to it,
`ADDR`, passing its members to parameters, access from a nested
procedure, and INITIAL on its members other than the arrays with
computed bounds. It can be assigned to or from a structure of the same
shape with different sizes. The members are then copied one at a time,
strings are padded or truncated, and array bounds are compared under
`/CHECK=BOUNDS`. A structure declared LIKE it receives the same extents,
computed separately.

The following are not yet supported (`%PLIG-E-NOTIMPL`):

- Such a member in an array of structures, in a union, inside a member
  array with computed bounds, or as an array of strings or areas.
- INITIAL on a member array with computed bounds.
- Assignment of such a structure when it has an AREA member of computed
  size.
- These forms in BASED, CONTROLLED, and DEFINED structures. (The sizes
  in a BASED structure come from REFER; see section 8.6.)

The extents of a STATIC structure must be constants
(`%PLIG-E-EXTENTCONST`).

### 5.6 The INITIAL attribute

`INITIAL` (`INIT`) gives a variable its initial values, in a list:

```pli
DECLARE LIMIT FIXED BINARY(31) INITIAL(100);
DECLARE CODES(8) CHARACTER(2) INITIAL('AA', (6)('XX'), 'ZZ');
DECLARE GRID(3, 3) FIXED INITIAL((3) 1, (6) 0);     /* row 1 all 1s */
DECLARE FLAGS(10) FIXED INITIAL(1, *, 3);
```

The values for an array are assigned to its elements in row-major
order, and the values for a member of an array of structures are
assigned to that member's elements in the same order. An **iteration
factor**, `(n)` before an item, repeats the item n times, and factors can
be nested (`(2)(3)0` is six zeros). A string that follows an iteration
factor must be enclosed in parentheses, as in `(6)('XX')`. Without the
parentheses, `(6)'XX'` is a *replication factor*, which produces one
string of twelve X's (sections 11.1.5 and 8.4.5 of the manual). `*`
leaves an element uninitialized, as does running out of values before
the last element. More values than elements is an error (`TOOMANYINIT`
for a scalar, `INITCOUNT` for an array).

When the values are assigned depends on the storage class:

- **AUTOMATIC** variables receive their values each time the block is
  entered, from code at the start of the block, in the order in which
  they are declared. An item can be any expression, and a factor any
  FIXED BINARY expression. However, neither can use a variable or
  function of the variable's own block other than a parameter
  (`%PLIG-E-INITLOCAL`, section 11.1.5 of the manual), because those
  values are not yet set.
- **STATIC** variables have their values in the image itself. The MACRO
  file writes them as data ([section 13](#13-the-macro-file)), and no
  work is done at run time. Every item and factor must be a constant
  (`%PLIG-E-INITSTATIC`).

### 5.7 Storage classes

| Declared | Stored | One per |
|---|---|---|
| AUTOMATIC (the default in a procedure) | the block's stack frame | call |
| STATIC, INTERNAL | `$DATA` | declaration |
| STATIC READONLY | `$PDATA`, read-only | declaration |
| EXTERNAL (STATIC implied) | a shared program section with the variable's name | program |
| GLOBALDEF [(section)] | `$DATA`, `$PDATA` if READONLY, or the named section, with a global symbol of the variable's name | program |
| GLOBALREF | another module's GLOBALDEF | program |
| GLOBALDEF VALUE | no storage: a global symbol whose value is the variable's value | program |
| GLOBALREF VALUE | another module's VALUE symbol, such as `SS$_NORMAL` | program |
| BASED, CONTROLLED, DEFINED | the heap, or another variable's storage ([section 8](#8-based-data-areas-and-pointers)) | ALLOCATE, or none |
| a parameter | the argument's storage ([section 7.6](#76-parameters-and-arguments)) | call |

An **EXTERNAL** variable is an overlaid program section with the
variable's name, so every module that declares the variable shares one
copy, as with a FORTRAN COMMON block of that name. Its INITIAL values
can be given in one module while the other modules declare it without
them; LINK places the values in the image regardless of the order in
which the modules are linked. The govax directory `testdata/pli/modules`
contains an example: a main program and two data modules that share an
EXTERNAL structure, a GLOBALDEF variable, a READONLY GLOBALDEF variable,
and a GLOBALDEF VALUE limit:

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

A **VALUE** variable is a FIXED BINARY scalar whose value is the value
of a global symbol, resolved when the image is linked. A GLOBALDEF VALUE
variable must have one constant INITIAL value, which becomes the
symbol's value. A GLOBALREF VALUE variable reads that symbol (`DECLARE
SS$_NORMAL GLOBALREF FIXED BINARY(31) VALUE;`). A VALUE or READONLY
variable cannot be assigned to (`%PLIG-E-NOTWRITABLE`).

**Sizes.** Each variable is stored as the VAX stores its type:

| Type | Size | Alignment when not in a structure |
|---|---|---|
| FIXED BINARY(p) | a byte for p ≤ 7, a word for p ≤ 15, a longword for p ≤ 31 | its size |
| FIXED DECIMAL(p,q) | ⌊p/2⌋+1 bytes of packed decimal | a byte |
| FLOAT | 4 bytes (F), 8 (D or G), 16 (H) | a longword |
| CHARACTER(n) | n bytes | a byte |
| CHARACTER(n) VARYING | a word containing the current length, then n bytes | a word |
| BIT(n) | n bits; ALIGNED, whole bytes | a byte |
| PICTURE | a byte for each character that the picture represents | a byte |
| POINTER, OFFSET | a longword | a longword |
| a structure | its members, packed (section 5.5) | a longword |

The storage maps in the MACRO file ([section 13](#13-the-macro-file))
show where each variable is stored, including the offsets of a
structure's members.

## 6. Data types and expressions

PL/I has four kinds of number. The type of an expression's result is
derived from the types of its operands, by rules that the compiler
applies before the program runs. This section covers arithmetic: the
types, constants, the result type of each operation, the conversions
between types, and the built-in functions. CHARACTER is described with
declarations ([section 5](#5-declarations-scope-and-storage)). VARYING
strings, BIT strings, pictures, and the conversions between strings and
numbers are described in [section 6.10](#610-strings-bits-and-pictures),
and complex data, an IBM feature that govax supports as an extension,
in [section 6.11](#611-complex-data).

### 6.1 An example

INTEREST.PLI compounds a balance at 4.75% a year in three ways: in FIXED
DECIMAL, rounded to the cent each year as a bank would round it; exactly,
as one FIXED DECIMAL expression; and in floating point:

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

`BALANCE * RATE` is FIXED DECIMAL(15,6), which keeps every digit of the
product, and `ROUND(..., 2)` rounds it to the cent. `(1 + RATE) ** 3` is
computed as three exact multiplications, FIXED DECIMAL(20,12), so the
EXACT line shows every digit of 1000 × 1.0475³. The first FLOAT line is
accurate to only seven digits, even though GROWTH is D_floating. The
reason is that `1 + RATE` is FIXED DECIMAL(6,4), so LOG is computed in
FLOAT DECIMAL(6), which is F_floating, and so are `3 *`, EXP, and
`1000 *`, before the result is stored in GROWTH.
`FLOAT(1 + RATE, 15)` converts the argument to FLOAT DECIMAL(15), which
is D_floating, so the second line has all its digits. Every result in
PL/I has the type that the rules below give it; the target of an
assignment has no effect on that type.

### 6.2 The arithmetic types

A number is FIXED or FLOAT, and BINARY or DECIMAL:

| Declaration | Holds | Stored as |
|---|---|---|
| `FIXED BINARY(p,q)` | an integer of p bits and a sign, q of them after the binary point; p up to 31, q from -31 to p (8.2.1) | a byte (p ≤ 7), a word (p ≤ 15), or a longword |
| `FIXED DECIMAL(p,q)` | p decimal digits and a sign, q of them after the decimal point; p up to 31, q from 0 to p | packed decimal, ⌊p/2⌋+1 bytes |
| `FLOAT BINARY(p)` | a floating-point number with p bits of precision | F_, D_, G_, or H_floating, depending on p |
| `FLOAT DECIMAL(p)` | a floating-point number with p decimal digits of precision | the same, depending on p |

`BINARY` and `DECIMAL` can be abbreviated `BIN` and `DEC`. A missing
scale factor q is 0. A missing precision is 31 for FIXED BINARY, 10 for
FIXED DECIMAL, 24 for FLOAT BINARY, and 7 for FLOAT DECIMAL. A
declaration that gives only some of the four keywords receives the rest
from the defaults in [section 5](#5-declarations-scope-and-storage)
(`DECLARE X FIXED;` is FIXED BINARY(31)).

A FIXED value with a scale factor, such as FIXED DECIMAL(7,2) for money
or FIXED BINARY(15,4) for sixteenths, is exact: 0.10 in FIXED
DECIMAL(7,2) is exactly ten hundredths. A FLOAT value is the nearest
value that the VAX format can represent: 0.1 in FLOAT is close to one
tenth but never exactly one tenth. A scaled FIXED BINARY value is the
stored integer multiplied by 2⁻ᵠ, so FIXED BINARY(15,4) holds 1.6875
(27/16) exactly, but cannot hold 0.1: assigned 0.1, it holds 1/16 (see
the warning in section 8.2.6 of the manual).

The format of a FLOAT value depends on its precision (Table 8-3 of the
1983 manual) and on the PLI command's `/G_FLOAT` qualifier
([section 3](#3-the-pli-command)):

| Precision | Without `/G_FLOAT` | With `/G_FLOAT` |
|---|---|---|
| FLOAT BINARY(1–24), FLOAT DECIMAL(1–7) | F_floating, 4 bytes | F_floating |
| FLOAT BINARY(25–53), FLOAT DECIMAL(8–15) | D_floating, 8 bytes | G_floating, 8 bytes |
| FLOAT BINARY(54–113), FLOAT DECIMAL(16–34) | reduced to 53 or 15, D_floating, with the warning `FLOATPREC` | H_floating, 16 bytes |

D_floating keeps 56 bits of a value, so FLOAT BINARY(53) in D_floating
is slightly more precise than its declaration states. G_floating keeps
53 bits and has a much larger range (up to about 10³⁰⁷, whereas F_ and
D_floating stop near 10³⁸).

### 6.3 Constants

The type of a constant is determined by the way it is written (sections
8.2.2.1 and 8.2.3.1 of the manual):

- `3.25` is FIXED DECIMAL(3,2): its precision is the number of digits
  written, and its scale is the number of digits written after the
  point. `7` is FIXED DECIMAL(1), and `0.05` is FIXED DECIMAL(3,2) (a
  leading zero counts).
- `1.5E3` is FLOAT DECIMAL(2), its precision being the number of digits
  in its mantissa: `60E0` is FLOAT DECIMAL(2), and `1E0` is FLOAT
  DECIMAL(1). The exponent has one to five digits.
- There are no binary constants. `101B`, which some PL/I compilers
  accept, is an error in VAX-11 PL/I, `NOBINCONST`.

The compiler computes with constants exactly. An expression that
contains only constants is folded to its value during compilation, with
the type that the rules below give it. A FIXED result is exact; a FLOAT
result is computed as the VAX would compute it, in its format. A
constant used with a variable is converted to the type in which the
operation is performed, rounded once from its exact value. For example,
in `X = 0.1E0` with X declared FLOAT BINARY(53), X receives the
D_floating value nearest one tenth, not the F_floating value.

A constant expression whose value cannot be represented in its type is
an error (`CONSTOVERFLOW`). A constant expression that divides by zero
produces `CONSTZERODIV`. A FLOAT constant expression that is too small
for its format becomes zero, with the warning `CONSTUNDERFLOW`.

### 6.4 Result types

Every operation is performed in the **derived type** of its two
operands (section 12.4.1 of the manual): BINARY if either operand is
BINARY, otherwise DECIMAL; FLOAT if either is FLOAT, otherwise FIXED.
The result has that type, with a precision given by the rule for the
operation:

| Operands | `+` and `-` | `*` | `/` |
|---|---|---|---|
| FIXED DECIMAL(p₁,q₁), (p₂,q₂) | (1+max(p₁-q₁, p₂-q₂)+q, q), q = max(q₁,q₂) | (1+p₁+p₂, q₁+q₂) | (31, 31-p₁+q₁-q₂) |
| FIXED BINARY(p₁), (p₂) | (1+max(p₁,p₂)) | (1+p₁+p₂) | (31), an integer |
| FIXED BINARY(p₁,q₁), (p₂,q₂), either scaled | as decimal | as decimal | (31, 31-p₁+q₁-q₂) |
| either FLOAT | FLOAT of the derived base, the larger precision | | |

No FIXED precision exceeds 31. A value that needs more raises
FIXEDOVERFLOW ([section 6.9](#69-arithmetic-errors)). A FIXED
DECIMAL(p) operand combined with a FIXED BINARY operand is treated as
FIXED BINARY(1+⌈3.32p⌉), so with I declared FIXED BINARY(15), `I + 1` is
FIXED BINARY(16) (the 1 counts as 5 bits). Prefix `-` and `+` keep the
type of their operand. A comparison compares its operands in their
derived type, so `A < B`, with A FIXED DECIMAL(5,2) and B FIXED
DECIMAL(3,1), compares hundredths.

The VAX manuals give these rules for the built-in functions but not
for the operators. govax uses the IBM rules, the only ones that are
documented, and [section 17](#17-differences-from-vax-11-pli) lists this
choice with the others. Three of the rules require care:

- **FIXED division keeps as many digits as it can.** `A / B` of FIXED
  DECIMAL values is FIXED DECIMAL(31, 31-p₁+q₁-q₂), which provides as
  many fractional digits as remain from 31 after the integral digits of
  the dividend. So `1 / D`, with D declared FIXED DECIMAL(1), is FIXED
  DECIMAL(31,30), 0.333... to thirty places, and `25 + 1 / D` is also
  FIXED DECIMAL(31,30), which has room for only one integral digit. The
  value 25 does not fit, and the program ends with FIXEDOVERFLOW.
  Specify the number of places you want with DIVIDE, or perform the
  division last:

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

  FIXED BINARY division of two integers produces an integer, truncated
  toward zero: `7 / 2` of FIXED BINARY values is 3.
- **A scaled FIXED DECIMAL value cannot be combined with FIXED BINARY**
  (section 8.2.2.3 of the manual). `PRICE * COUNT`, with PRICE declared
  FIXED DECIMAL(7,2) and COUNT FIXED BINARY(31), is the error
  `MIXEDSCALE`. Write `PRICE * DECIMAL(COUNT)`, or declare COUNT as FIXED
  DECIMAL. An unscaled decimal value can be combined with a binary
  value.
- **The precision of a FLOAT result is the larger of the operands'
  precisions**, where a FIXED operand counts its own precision. FIXED
  BINARY(31) + FLOAT BINARY(24) is FLOAT BINARY(31), which is D_floating
  (section 8.2.3 of the manual), and a FIXED DECIMAL(6,4) argument to LOG
  makes the result FLOAT DECIMAL(6), which is F_floating, as the first
  FLOAT line of INTEREST shows. Constants also count: `1E0 / N`, with N
  declared FIXED BINARY(15), is FLOAT BINARY(15), which is F_floating,
  regardless of where the result is stored.

### 6.5 Conversions

A value that is used where another type is required, as an operand, a
subscript, or the value of an assignment, is converted (Appendix A of
the manual):

- **To FIXED**, excess fractional digits are **truncated** toward zero,
  and no condition is raised: 2.99 assigned to FIXED DECIMAL(5) is 2,
  and -1.6875 assigned to FIXED BINARY(31) is -1. A value too large for
  the target raises FIXEDOVERFLOW. For FIXED DECIMAL, too large means
  more integral digits than the precision allows. For FIXED BINARY, it
  means a value too large for the byte, word, or longword in which the
  value is stored (so FIXED BINARY(10), which is stored in a word, can
  hold 1000).
- **To FLOAT**, a value is **rounded** once to the target format: 2²⁴+1
  in F_floating is 2²⁴+2. A value that is too large raises OVERFLOW. A
  value that is too small becomes zero, or raises UNDERFLOW in a
  procedure with `OPTIONS(UNDERFLOW)`.
- An assignment converts its value directly to the type of the target.

Where PL/I requires an integer (a subscript, an iteration factor in an
INITIAL list, the count for SKIP), a value that might not be an integer
is truncated to FIXED BINARY(31), with the warning `NOTINT`:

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
%PLIG-E-CONSTOVERFLOW, the value of this constant expression, 25.333333333333333333333333333333, is too large for FIXED DECIMAL(31,30)
  at line 7 of DUA1:[WORK]MIXED.PLI;1
      PUT SKIP LIST(TABLE(X * 20), 25 + 1/3);
                                      ^
%PLIG-I-SUMMARY, Completed with 2 error(s), 1 warning(s), 0 informational message(s)
```

The control variable of a DO loop can be of any arithmetic type, and
its start, limit, and step values are converted by the same rules.
`DO X = 0 TO 1 BY 0.25`, with X declared FIXED DECIMAL(3,2), executes
five times.

### 6.6 Exponentiation

`x ** y` follows the IBM special cases (the VAX manual specifies none):

- A FIXED x raised to an unsigned positive integer constant n is FIXED
  if the result fits, that is, if (p+1)·n-1 is at most 31 digits. It is
  computed as exact products, so with D declared FIXED DECIMAL(5,2),
  `D ** 3` is FIXED DECIMAL(17,6), with every digit kept.
- Every other case is FLOAT. A FLOAT x raised to a FIXED integer y keeps
  the type of x and is computed by OTS$POWxJ. An integer y with a FIXED x
  converts x to FLOAT, so `I ** J` of two FIXED BINARY(31) values is
  FLOAT BINARY(31), which is D_floating. A y that is not an integer
  converts both operands to FLOAT, and the power is computed by
  OTS$POWxx.
- `**` is evaluated from right to left (`2 ** 3 ** 2` is 2⁹, 512), and
  before prefix minus (`-X ** 2` is -(X²)).

`0 ** 0`, and 0 raised to a negative power, are errors that MTHRTL
signals (MTH$_UNDEXP).

### 6.7 The arithmetic and conversion built-ins

| Function | Result |
|---|---|
| `ABS(x)` | the magnitude of x, of the type of x |
| `SIGN(x)` | -1, 0, or 1, FIXED BINARY(31) |
| `MAX(x,y)`, `MIN(x,y)` | the larger or smaller, of the derived type, FIXED (min(31, max(p₁-q₁, p₂-q₂)+q), q = max(q₁,q₂)) |
| `MOD(x,y)` | x - y·FLOOR(x/y), with the sign of y: `MOD(-7,3)` is 2; `MOD(x,0)` is x |
| `FLOOR(x)`, `CEIL(x)`, `TRUNC(x)` | the integer below, above, or toward zero; a FIXED x gives FIXED (min(31, p-q+1)) |
| `ROUND(x,k)` | a scaled FIXED DECIMAL x rounded to k places, half away from zero: `ROUND(2.45,1)` is 2.5, `ROUND(-0.05,1)` is -0.1 |
| `ADD(x,y,p[,q])`, `MULTIPLY(x,y,p[,q])`, `DIVIDE(x,y,p[,q])` | the operation, with a result of the derived base and scale and the precision (p,q); q defaults to 0 for FIXED and is not used for FLOAT |
| `BINARY(x[,p[,q]])` (or `BIN`), `DECIMAL(x[,p[,q]])` (or `DEC`) | x in the other base, FIXED or FLOAT as x is |
| `FIXED(x,p[,q])`, `FLOAT(x,p)` | x as FIXED or FLOAT, in the base of x |

p and q must be integer constants (a `%REPLACE` name is allowed;
otherwise `CONPREC`). ROUND accepts only a scaled FIXED DECIMAL value or
a picture ([section 6.10](#610-strings-bits-and-pictures)).

### 6.8 The mathematical built-ins

`ACOS`, `ASIN`, `ATAN`, `ATAND`, `ATANH`, `COS`, `COSD`, `COSH`, `EXP`,
`LOG`, `LOG10`, `LOG2`, `SIN`, `SIND`, `SINH`, `SQRT`, `TAN`, `TAND`, and
`TANH` are computed in floating point by MTHRTL, the VMS mathematics
library, using the routine for the argument's format: `MTH$SQRT`,
`MTH$DSQRT`, `MTH$GSQRT`, or `MTH$HSQRT`, for example. The functions
whose names end in D work in degrees. A FIXED argument is first
converted to FLOAT of its own base and precision, so `SQRT(N)` with N
declared FIXED BINARY(31) is FLOAT BINARY(31), which is D_floating, and
`SQRT(2)` is FLOAT DECIMAL(1). `ATAN(y,x)` and `ATAND(y,x)` return the
angle of the point (x,y), from -π to π, in the derived FLOAT type of
their arguments: `ATAND(-1E0,-1E0)` is -135. A function of constants is
computed during compilation, with the same bits that the routine would
return. An argument outside a function's domain is an error that MTHRTL
signals: `SQRT(-1E0)` signals MTH$_SQUROONEG.

### 6.9 Arithmetic errors

PL/I defines four arithmetic conditions. Each corresponds to a VAX trap
or fault, or to an MTHRTL error. An ON-unit can handle each of them
([section 9](#9-conditions-and-on-units)). Without an ON-unit, the VMS
last-chance handler reports the condition and the program ends:

| Condition | When | VMS reports |
|---|---|---|
| FIXEDOVERFLOW | a FIXED result or conversion too large | `%SYSTEM-F-DECOVF` (decimal) or `%SYSTEM-F-INTOVF` (binary) |
| OVERFLOW | a FLOAT result too large for its format | `%SYSTEM-F-FLTOVF_F` |
| UNDERFLOW | a FLOAT result too small, only with `OPTIONS(UNDERFLOW)`; otherwise the result is zero | `%SYSTEM-F-FLTUND_F` |
| ZERODIVIDE | a division by zero | `%SYSTEM-F-INTDIV`, `-FLTDIV` (decimal), or `-FLTDIV_F` |

Any line that a PUT LIST had started is still written when the image
exits.

### 6.10 Strings, bits, and pictures

A CHARACTER(n) VARYING string has a current length, which is set by
each assignment; a longer value is truncated to the maximum length.
LENGTH returns the current length. `||` concatenates two character
strings. SUBSTR extracts part of a string and, as a pseudovariable,
stores into part of a variable without changing its length:

```pli
DECLARE NAME CHARACTER(20) VARYING;
NAME = 'ISAK DINESEN';
SUBSTR(NAME, 4) = 'AC NEWTON';   /* NAME is 'ISAAC NEWTON', 12 long */
NAME = NAME || '!';              /* 13 long */
```

A SUBSTR whose position or length is a constant outside the string is
an error during compilation (SUBSTRRANGE, SUBSTRLENGTH); a computed
position or length is not checked. `||` with operands other than two
character strings or two bit strings produces BADCONCAT.

**Bit strings.** `BIT(n)` is a string of n bits, where n is from 0 to
32767; BIT alone is one bit. A bit-string constant is written in
apostrophes followed by `B`, or by `B1` to `B4` for one to four bits per
character (`'EF8'B4` is `'111011111000'B`), and can have a replication
factor (`(3)'01'B`). A bit string is stored with its first bit (the
leftmost bit, as PUT LIST writes it) in the lowest bit of its lowest
byte. An unaligned bit string occupies only the bits it needs: the
elements of an array of bit strings are packed one after another, and
the unaligned members of a structure start at the next free bit, so a
structure of eight BIT(1) flags occupies one byte. `ALIGNED` places a
bit string at the start of a byte, in whole bytes, which is faster to
access.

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

Assignment of a bit string pads it with zeros on the right, or
truncates it on the right, to the length of the target (section 8.4.2 of
the manual). `^` complements every bit. `&` and `|` operate bit by bit,
padding the shorter operand with zeros on the right, and produce a
string as long as the longer operand. `||` concatenates two bit strings.
A comparison of two bit strings pads the shorter with zeros on the
right and compares them bit by bit from the left; the first difference
decides, with 1 greater than 0, so `'10'B = '1'B` is true. A comparison
produces a BIT(1) value, which can be stored and tested later. IF, DO
WHILE, and the other tests accept a bit string of any length, which is
true if any of its bits is 1. With two BIT(1) operands, `&` and `|` stop
evaluating as soon as the result is known, as comparisons do. With
longer operands, the value is computed first and then tested, because
`'10'B & '01'B` is false even though each operand is true. SUBSTR and
LENGTH also accept bit strings, and SUBSTR as a pseudovariable stores
into part of a bit string. PUT LIST writes a bit string in apostrophes
followed by B: `'1010'B`.

A bit string of 32 bits or fewer is processed in a register by the VAX
bit-field instructions; a longer bit string is processed by PLIGRTL
routines. A value that is not a bit string, where one is required (a
test of a number, or `^` applied to a character string), is converted to
a bit string and reported with `%PLIG-W-NOTBIT`. A number tests true if
its integral part is not 0; a character string of 0s and 1s tests true
if any of its characters is a 1.

**Strings and numbers.** A number assigned to a character string
becomes the characters that PUT LIST would write for it, then padded
with blanks or truncated, as any character value is (Appendix A of the
manual):

- FIXED DECIMAL(p,q) becomes p+3 characters, with the digits
  right-justified, a decimal point before the last q digits, at least
  one digit before the point, and a minus sign immediately before the
  first digit. FIXED DECIMAL(7,5) 12.34567 becomes `  12.34567`, and
  FIXED DECIMAL(6,6) -0.003344 becomes `-0.003344`.
- FIXED BINARY(p,q) is first converted to FIXED
  DECIMAL(1+⌈p/3.32⌉, ⌈q/3.32⌉), and any extra fractional digits are
  discarded. FIXED BINARY(15) -42 becomes `      -42`, and FIXED
  BINARY(15,4) 1.6875 becomes `     1.68`.
- FLOAT becomes a sign or blank, one digit, a decimal point, the
  remaining digits of its decimal precision, and an exponent. FLOAT
  DECIMAL(2) 25E25 becomes ` 2.5E+26`, and FLOAT BINARY(24) -0.15625
  becomes `-1.5625000E-01`.

A character string assigned to a number is read as an arithmetic
constant: optional blanks at either end, an optional sign, digits with
at most one decimal point, and optionally `E`, a sign, and digits. A
null or blank string is 0. The value is exact until it is fitted to the
target, where it is truncated for FIXED and rounded for FLOAT, so
`' -1.5E1 '` assigned to FIXED DECIMAL(5,2) is -15.00. When a character
string is an operand of an arithmetic operator or built-in function, it
is read as FIXED DECIMAL(31,0) (section 12.4.2 of the manual), so
`S + 1`, with S equal to `'1.5'`, is 2.

```pli
DECLARE C CHARACTER(12), S CHARACTER(4), F FIXED DECIMAL(5,2);
F = -5;
C = F;                      /* '   -5.00    ' */
S = CHARACTER(F, 4);        /* '   -' */
F = ' 3.14159';             /* 3.14 */
```

The compiler reports each such conversion that a program performs
without a conversion built-in function, as a warning, because it is easy
to write one by mistake (section 12.4.3 of the manual): `ASSIGNCVT` for
an assignment, `INITCVT` for an INITIAL value, and `NOTARITH` for an
operand. `CHARACTER(x)` and `CHARACTER(x, n)` convert without a
warning. A comparison of a number with a string is an error,
`BADCOMPARE` (section 12.2.2 of the manual); convert one of the operands
first. A character constant that is not a number produces the warning
`CONSTCONV`, and the conversion fails when the program runs.

```text
$ PLI PRICES
%PLIG-W-ASSIGNCVT, this CHARACTER(4) value is converted to FIXED DECIMAL(5,2) by the assignment
  at line 4 of DUA1:[WORK]PRICES.PLI;1
      PRICE = '12.5';
              ^
%PLIG-I-SUMMARY, Completed with 0 error(s), 1 warning(s), 0 informational message(s)
```

**Bit strings and other types.** A number assigned to a bit string
becomes the binary digits of the integral part of its absolute value,
using as many bits as its type provides: p-q bits for FIXED
BINARY(p,q), ⌈3.32·(p-q)⌉ for FIXED DECIMAL(p,q), p for FLOAT BINARY(p),
and ⌈3.32·p⌉ for FLOAT DECIMAL(p), to a maximum of 31. The result is
then padded with zeros or truncated on the right, as any bit string is.
So `BIT(10)` assigned 1, a FIXED DECIMAL(1) value, is `'0001000000'B`
(section 8.4.4 of the manual). A bit string assigned to a number
becomes the FIXED BINARY(31) integer that its bits represent, with the
first bit most significant: `'1010'B` is 10, and a value of 2³¹ or more
raises FIXEDOVERFLOW. A bit string assigned to a character string
becomes a `0` or `1` for each bit. A character string assigned to a bit
string must contain only `0`s and `1`s. A bit string compared with a
character string is compared as characters. `BIT(x)` and `BIT(x, n)`
convert without a warning, as `CHARACTER` does, and `CHARACTER(b)`
returns the characters of a bit string.

```pli
DECLARE FLAGS BIT(8), K FIXED BINARY(15), C CHARACTER(8);
K = 5;
FLAGS = BIT(K, 8);             /* '00000000'B: K's 15 bits, cut to 8 */
FLAGS = BIT(K) || '0'B;        /* '0000000000001010'B cut to '00000000'B */
FLAGS = '0'B || SUBSTR(BIT(K), 9);   /* '00000101'B */
C = FLAGS;                     /* '00000101' (ASSIGNCVT) */
K = FLAGS;                     /* 5 (ASSIGNCVT) */
```

At run time, a string that is not a number, or a character other than 0
or 1 assigned to a bit string, raises the PL/I ERROR condition, with the
cause `PLI$_CNVERR` (the ONCODE in an ERROR ON-unit). If there is no
ON-unit, the program stops with `%PLI-F-ERROR, PL/I ERROR condition` and
`-PLI-I-CNVERR, conversion error`
([section 9.6](#96-unhandled-conditions-the-main-procedures-default)).
A FIXED BINARY value with more digits than its converted precision (a
FIXED BINARY(3) variable holding 100, which its byte can store) has no
room in its character form, so its conversion to CHARACTER raises
FIXEDOVERFLOW, even though PUT LIST writes it in a wider field.

**Pictures.** `PICTURE 'p'` (or `PIC`) declares a number stored as the
characters to which a picture edits it (section 8.2.4 of the manual).
The picture characters are listed below; each can be preceded by an
iteration factor (`(5)9` for `99999`):

| Characters | Meaning |
|---|---|
| `9` | a digit, always shown |
| `Z` `*` | a digit, with a leading zero shown as a blank (or an asterisk) |
| `Y` | a digit, with every zero shown as a blank |
| `T` `I` `R` | a digit that includes the sign (`{` `A`–`I` for +0 to +9, `}` `J`–`R` for -0 to -9): T for either sign, I for + only, R for - only |
| `V` | the assumed decimal point; occupies no character |
| `.` `,` `/` `B` | inserted (B inserts a blank), once a digit to their left is significant |
| `$` `+` `-` `S` | alone: a dollar sign, a + for zero or more, a - for less than zero, or either sign, before or after the digits; two or more: a drifting string, with the symbol immediately to the left of the first significant digit |
| `CR` `DB` | two characters for a negative value, two blanks otherwise, in the case written |

The value that a picture holds is FIXED DECIMAL(p,q), where p is the
number of digit positions (every `9 Z * Y T I R`, and every character of
a drifting string except the first) and q is the number of digit
positions to the right of V. A value assigned to a picture is converted
to that type and then edited. A picture used as a number has the value
read back from its characters. A picture that is compared with a
character string, concatenated with `||`, or assigned to a character
string is treated as its characters. `VALID(x)` returns `'1'B` when the
characters of x are characters that its picture can produce. PUT LIST
writes the characters of a picture.

```pli
DECLARE PRICE PICTURE '$$$,$$9V.99', CODE PICTURE '99T';
PRICE = 1234.5;                 /* ' $1,234.50' */
PRICE = 7;                      /* '     $7.00' */
CODE = -123;                    /* '12L' */
IF VALID(PRICE) THEN PUT LIST(PRICE, PRICE + 1);   /*      $7.00   8.00 */
```

A picture that violates the rules of the manual (a `$` among the
digits, Z to the right of 9, two V's, a digit to the left of a drifting
string) produces `%PLIG-E-BADPICTURE`, which names the rule. A picture
with two signs produces `%PLIG-E-DUPSIGN`. A negative value assigned to
a picture that cannot show a sign raises the ERROR condition, with the
cause `PLI$_CVTPICERR`. So do characters that the picture could not have
produced, when the value is needed, with the cause `PLI$_CNVERR`.

**The string built-in functions** (section 19.2 of the manual):

| Function | Value |
|---|---|
| `COLLATE()` | the 256 character codes in order, CHARACTER(256) |
| `HIGH(l)`, `LOW(l)` | l characters of code 255, or of code 0 |
| `COPY(s, n)` | n copies of s, a character or bit string |
| `INDEX(s, c)` | the position of the first occurrence of c in s; 0 if there is none or if either string is null |
| `SEARCH(s, c)` | the position of the first character of s that is in c; 0 if there is none |
| `VERIFY(s, c)` | the position of the first character of s that is not in c; 0 if every character is in c |
| `TRANSLATE(s, c, d)` | s, with each character found in d replaced by the character of c at the same position (c padded with blanks); without d, d is `COLLATE()`, so every character beyond the length of c becomes a blank |
| `TRIM(s)`, `TRIM(s, e, f)` | s without its leading and trailing blanks, or without the characters of e on the left and of f on the right |
| `BOOL(x, y, z)` | for each pair of bits of x and y, the first bit of z for (0,0), the second for (0,1), the third for (1,0), the fourth for (1,1): `'0110'B` is exclusive OR |

```pli
S = 'HELLO WORLD';
K = INDEX(S, 'WOR');                   /* 7 */
K = VERIFY(S, 'HEL');                  /* 5, the O */
V = TRANSLATE(S, 'hel', 'HEL');        /* 'hellO WORlD' */
V = TRIM('  XY  ');                    /* 'XY' */
V = COPY('-=', N);                     /* N = 4: '-=-=-=-=' */
```

**Conversion and storage built-ins.** `BYTE(x)` returns the character
whose code is x mod 128, and `RANK(c)` returns the code of a
one-character string, from 0 to 255, as FIXED BINARY(15). `UNSPEC(r)`
returns the storage of a scalar variable or element as a bit string,
lowest bit first, so FIXED BINARY(15) 2 is `'0100000000000000'B`.
`STRING(r)` returns the characters (or bits) of a whole array or
structure whose parts are all fixed-length character strings and
pictures (or all unaligned bit strings), concatenated. Both can be
assigned to, as pseudovariables. `UNSPEC(I) = '110'B` sets I to 3, and:

```pli
DECLARE 1 NAME, 2 FIRST CHARACTER(10), 2 MIDDLE CHARACTER(3), 2 LAST CHARACTER(10);
STRING(NAME) = 'FRANKLIN D. ROOSEVELT';    /* 'FRANKLIN D', '. R', 'OOSEVELT  ' */
```

`BINARY`, `DECIMAL`, `FIXED`, and `FLOAT` also accept strings. To
determine the type of the result, a character string counts as FIXED
DECIMAL(31,0) and a bit string as FIXED BINARY(31,0). The string is then
converted directly to that type, so `DECIMAL('12.75', 5, 2)` is 12.75
and `FLOAT('0.1', 6)` is FLOAT DECIMAL(6), without a warning.

Each of these functions is computed during compilation when its
arguments are constants. A string whose length is known only at run
time, such as `COPY(s, n)` with a computed n, `HIGH(n)`, or
`CHARACTER(x, n)`, is built on the stack and released at the end of the
statement. Such a string can be used in the expressions of any
statement: an assignment, a GET or PUT, the arguments of a CALL, a
RETURN, and the test of an IF, a WHEN, or the WHILE or UNTIL of a DO,
where the value is computed and the space released before the branch.
In the extents of a declaration or the limits of a DO, it produces
`NOTIMPL`.

**DATE and TIME** (section 19.2 of the manual) read the clock at run
time. `DATE()` returns the date as CHARACTER(6), in the form `yymmdd`,
and `TIME()` returns the time of day as CHARACTER(8), in the form
`hhmmssxx`, where `xx` is hundredths of a second. Each is written with
an empty argument list or, if declared `BUILTIN`, without one. (The
preprocessor functions `DATE()` and `TIME()`, described in
[section 4.4](#44-preprocessor-variables-and-expressions), return the
time of the compilation instead.)

```pli
DECLARE (DATE, TIME) BUILTIN;
PUT SKIP EDIT('Run on 20', SUBSTR(DATE, 1, 2), '-', SUBSTR(DATE, 3, 2),
    '-', SUBSTR(DATE, 5, 2), ' at ', SUBSTR(TIME, 1, 4)) (A);
```

### 6.11 Complex data

IBM PL/I supports complex numbers, and govax PL/I accepts them as an
extension ([section 19](#19-extensions-to-vax-11-pli)). **COMPLEX** (or
**CPLX**) in any arithmetic declaration makes the variable complex: two
values of its type side by side in storage, the real part first.
**REAL**, the default, declares a variable that is not complex:

```pli
DECLARE Z COMPLEX FLOAT BINARY(53),     /* two D_ (or G_) floating values */
        K CPLX FIXED BINARY(15),         /* two words */
        D COMPLEX FIXED DECIMAL(7,2),    /* two packed fields */
        A(10) COMPLEX FLOAT;             /* FLOAT BINARY(24): two F values each */
```

A complex variable occupies twice the storage of its part type and has
the alignment of its part type, as FORTRAN COMPLEX does. A COMPLEX FLOAT
BINARY(24) value is a COMPLEX*8, a COMPLEX FLOAT BINARY(53) value is a
COMPLEX*16, and a COMPLEX FLOAT BINARY(113) value under `/G_FLOAT` is two
H_floating octawords. COMPLEX alone is COMPLEX FIXED BINARY(31), by the
same default rule as FIXED alone. A complex variable can be an array
element, a structure member, BASED, CONTROLLED, STATIC with INITIAL, a
parameter, or a function's RETURNS type. It cannot be VALUE, and it
cannot be combined with PICTURE.

**Constants.** A number followed by I is an imaginary constant, with a
real part of 0: `27I`, `2.5I`, `3.968E10I`. A complex value with both
parts is written as an expression, `38+27I`, which the compiler folds to
a constant.

**Arithmetic.** `+`, `-`, `*`, `/`, `**`, and prefix `-` accept complex
operands; a real operand is treated as complex with an imaginary part of
0. The base, scale, and precision of the parts follow the rules for real
values ([section 6.4](#64-result-types)), so `Z * K` is COMPLEX FLOAT
BINARY(53). With y = (a, b) and z = (c, d):

| Operation | Value |
|---|---|
| `y + z`, `y - z` | (a + c, b + d), (a - c, b - d) |
| `y * z` | (ac - bd, bc + ad) |
| `y / z` | ((ac + bd) / (c² + d²), (bc - ad) / (c² + d²)) |

Each part is computed in the types of the operands. A FIXED quotient
uses that formula in FIXED arithmetic, so its denominator can overflow
(FIXEDOVERFLOW) even where the quotient would not. A FLOAT quotient is
computed by the MTHRTL routine OTS$DIVC (OTS$DIVCD_R3 for D_floating,
OTS$DIVCG_R3 for G_floating), which scales the denominator first. A
FLOAT product is computed inline as four products and two sums, which
produces the same value, bit for bit, as OTS$MULCG_R3. When one operand
is real, its zero imaginary part drops out: `Z * 2` is (2a, 2b), and
`Z / 2` is (a/2, b/2).

`x ** n`, where x is complex FIXED and n is a small unsigned integer
constant, is computed as products and is FIXED. Any other power is
FLOAT. A power with an integer exponent is computed by OTS$POWCJ
(OTS$POWCDJ_R3, OTS$POWCGJ_R3), and any other power as
`EXP(y * LOG(x))`. Zero follows the IBM rules: `0 ** y` is 0 when the
real part of y is greater than 0 and its imaginary part is 0, and
otherwise raises the ERROR condition (MTH$_UNDEXP). Any nonzero x raised
to the power (0, 0) is 1.

**Comparison** of complex values is limited to `=` and `^=`; two values
are equal when both of their parts are equal. `<` and the other
relational operators are errors, as is a complex DO control variable,
subscript, or other value that must be an integer
(`%PLIG-E-COMPLEXUSE`).

**Built-ins.**

| Built-in | Value |
|---|---|
| `COMPLEX(x, y)`, `CPLX` | x + y·i, x and y real, of their common base and scale |
| `REAL(x)`, `IMAG(x)` | the real or imaginary part of x, a real value; for a real x, x and 0 |
| `REAL(z) = v`, `IMAG(z) = v` | as pseudovariables: assigns one part of a complex variable |
| `CONJG(x)` | x with the sign of its imaginary part reversed |
| `ABS(x)` | the modulus, a real value; for a complex FIXED x, computed in FLOAT and truncated to FIXED(p+1,q) |
| `SQRT`, `EXP`, `LOG`, `SIN`, `COS` | the MTHRTL routine MTH$CSQRT and its related routines; the principal values (the imaginary part of `LOG` from -π to π, the real part of `SQRT` not negative) |
| `TAN`, `SINH`, `COSH`, `TANH`, `ATAN`, `ATANH` | built from real functions: `TAN(a,b)` is `(SIN 2a, SINH 2b) / (COS 2a + COSH 2b)`, `ATANH(z)` is `LOG((1+z)/(1-z))/2`, and `ATAN(z)` is `-i·ATANH(i·z)` |

A complex FIXED argument of a mathematical built-in function is first
converted to FLOAT. All other built-in functions, and ATAN with two
arguments, accept only real values. MTHRTL has no H_floating complex
routines, so PLIGRTL provides its own (PLIG$DIVCH, PLIG$CHSQRT, ...),
built from the MTHRTL H_floating functions; each is accurate to within a
few units in the last place of H_floating.

**Conversions.** A complex value assigned to a real target gives its
real part. A real value assigned to a complex target gives the real
part, with an imaginary part of 0. A BIT or PICTURE target receives the
real part. Converted to CHARACTER, a complex value becomes the
characters of its real part, formed as for a real value ([section
6.5](#65-conversions)), followed by the characters of its imaginary
part, always signed, followed by I, with no blanks between them. The
result is right-justified in a field one character wider than twice the
width of the real part. FIXED DECIMAL(2,1) 1.2+0.3I becomes
`'   1.2+0.3I'`, and FLOAT DECIMAL(5) 17.3+1.5I becomes
`' 1.7300E+01+1.5000E+00I'`. Converted from CHARACTER, the string is read
as a complex value: a real number, an imaginary number (ending in I), or
both, with the sign of the imaginary part immediately after the real
part and no blank between (`'2.5-1.25I'`, `'-6I'`, `'42'`). A real
target assigned such a string receives its real part.

**Input and output.** PUT LIST and PUT DATA write the characters of a
complex value as described above, and GET LIST and GET DATA read them.
EDIT assigns the real part and the imaginary part of a complex item to
the next two data format items, which the IBM **C** format item names:
`C(F(8,3))` uses `F(8,3)` for both parts, and `C(F(7,2), E(12,4))` uses
one item for each. A C item can contain only F, E, and P items. PUT EDIT
writes no I, and writes the sign of the imaginary part only if it is
negative. To write the I, add it as a separate item:

```pli
PUT SKIP LIST(Z);                          /*  1.5000E+00+2.0000E+00I */
PUT SKIP EDIT(Z, 'I') (C(F(8,3)), A);      /*    1.500   2.000I       */
GET STRING('2.5-1.25I 7I') LIST(Z, W);
```

**Debugging.** EXAMINE displays a complex variable in the same form,
with each part shown as its part type is shown (`K: 7-3I`). DEPOSIT
accepts `a+bI`, `bI`, or `a` ([section 16.5](#165-debugging)).

## 7. Control flow and procedures

This section describes the PL/I statements that select and repeat, its
blocks and procedures, and calls to procedures written in other
languages.

### 7.1 DO groups

A DO group is the set of statements between `DO` and `END`, executed as
the DO statement specifies (section 14.1 of the manual):

| DO | Executes the group |
|---|---|
| `DO;` | once |
| `DO WHILE (t);` | while t is true, tested before each iteration |
| `DO UNTIL (u);` | until u is true, tested after each iteration, so at least once |
| `DO WHILE (t) UNTIL (u);` | both |
| `DO v = s TO e BY b;` | for v from s, incremented by b while it has not passed e (b is 1 if omitted; e and b are evaluated once, before the first iteration) |
| `DO v = s BY b;` | indefinitely, with v incremented each time |
| `DO v = s;` | once, with v set to s |
| `DO v = s REPEAT (r);` | with v set to s, then to r before each later iteration, indefinitely unless WHILE or UNTIL ends the loop |

A test is true if any bit of its value is 1. A controlled DO can also
specify `WHILE (t)`, which is tested after v is set and before each
iteration, and `UNTIL (u)`, which is tested after each iteration and
before v is incremented. For example:

```pli
DO I = 1 TO 10 UNTIL (I = 3);  END;     /* I is 3 after it, not 4 */
DO I = 1 TO 10 WHILE (I*I < 30);  END;  /* I is 6 after it */
```

A controlled DO can also list several specifications, which are
executed in turn with the same group. This is an extension that the
VAX-11 PL/I manual does not show; IBM PL/I supports it:

```pli
DO I = 1 TO 3, 10 TO 12, 20;   /* I is 1, 2, 3, 10, 11, 12, 20 */
```

The control variable can be of any arithmetic type or, with REPEAT, of
any type to which a value can be assigned. It can be an array element,
whose subscripts are evaluated each time the element is used.

`LEAVE;` transfers control to the statement after the END of the
innermost enclosing DO group. `LEAVE label;` transfers control to the
statement after the END of the DO group with that label, which must
enclose the LEAVE in the same block (otherwise `%PLIG-E-BADLEAVE`):

```pli
OUTER: DO I = 1 TO 5;
           DO J = 1 TO 5;
               IF J > I THEN LEAVE;          /* to the next I */
               IF I*J > 6 THEN LEAVE OUTER;  /* out of both */
           END;
       END;
```

### 7.2 SELECT

A SELECT group executes the action of the first WHEN clause whose test
is true (section 14.5 of the manual):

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

The tests of a WHEN clause are evaluated in order, and evaluation stops
when one is true. If no WHEN clause is true, the OTHERWISE action is
executed. If there is no OTHERWISE clause, the PL/I ERROR condition is
raised, with the cause `PLI$_NOSELECT`. If there is no ON-unit, the
program stops with `%PLI-F-ERROR, PL/I ERROR condition` and
`-PLI-F-NOSELECT, no WHEN clause of a SELECT was true, and it has no
OTHERWISE`. `OTHERWISE;` does nothing. The VAX-11 PL/I SELECT statement
takes no expression of its own; the IBM form `SELECT (X);` is one of the
govax extensions ([section 19](#19-extensions-to-vax-11-pli)).

### 7.3 GOTO and labels

A label is a name followed by a colon before a statement; `GOTO name`
transfers control to that statement (section 14.6 of the manual). A
label can have one constant subscript, as in `CASE(1):`, which makes the
name a label array. `GOTO CASE(I)` transfers control to the element that
I selects at run time (an element that labels no statement raises
ERROR):

```pli
DO I = 1 TO 3;
    GOTO CASE(I);
CASE(1):  ...;  GOTO NEXT;
CASE(2):  ...;  GOTO NEXT;
CASE(3):  ...;
NEXT:     ;
END;
```

A LABEL variable holds a label value, which identifies a statement and
the block activation that contains it. A label variable can be assigned
a label (`L = HERE;`), used as the target of a GOTO (`GOTO L;`), and
compared with `=` and `^=`; two label values are equal when they refer
to the same statement in the same activation.
`DECLARE PROCESS(5) LABEL;` declares an array of label variables. An
element of a label array is also a label value; if its subscript is
computed, the element is selected at run time: `L = CASE(I);` (ERROR if
no statement has that subscript).

A GOTO can transfer control to a label in any block that encloses the
block containing the GOTO, and a LABEL value can hold such a label. This
is a *non-local GOTO*. It ends every activation between the GOTO's
activation and the label's, as if each had returned, and continues at
the label in its activation ([section 9.5](#95-leaving-an-on-unit-with-goto)).
An element of an outer block's label array can also be the target of a
GOTO, or used as a value, with a computed subscript.

### 7.4 Begin blocks

`BEGIN; ... END;` is a block that executes where it appears. Its
statements run at that point, and the variables that it declares belong
to it: they are created when the block starts and released when it ends
(section 14.2 of the manual). A name that the block declares hides the
same name outside the block. Any other name refers to the enclosing
block's declaration, however deep the nesting:

```pli
DECLARE (I, N) FIXED BINARY(31);
BEGIN;
    DECLARE I FIXED BINARY(31), T CHARACTER(5);   /* a new I */
    I = 10;
    N = N + I;                                    /* the outer N */
END;
```

A begin block in a loop starts afresh each time, and its AUTOMATIC
variables receive their INITIAL values again. `RETURN` in a begin block
returns from the procedure that contains the block, not only from the
block (section 13.1.6 of the manual). A GOTO from a begin block to a
label outside it ends the block and releases its AUTOMATIC storage.

### 7.5 Internal procedures

A procedure written inside another procedure is an internal procedure.
It is invoked by `CALL name;` from the block that contains it or from
any block inside that block (section 13.1 of the manual), and it is
skipped where it appears in the source. Like a begin block, it can
access the variables of the blocks around it, at any depth, and its own
AUTOMATIC variables are created afresh at each call, so every procedure
can call itself:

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

`RETURN;` or the procedure's END returns control to the statement after
the CALL. (The VAX-11 PL/I RECURSIVE option declares what every
procedure can do anyway; govax accepts and ignores it.) A procedure with
RETURNS is a function instead ([section 7.7](#77-functions)). Other
entry points and external procedures are described in
[section 7.8](#78-entry-points-entry-values-and-external-procedures).

### 7.6 Parameters and arguments

A procedure's parameters are named in its PROCEDURE statement and
declared in the procedure. A CALL gives one argument for each parameter
(section 13.1.8 of the manual):

```pli
CALL TWICE(I);

TWICE: PROCEDURE(N);
    DECLARE N FIXED BINARY(31);
    N = N * 2;               /* I is doubled */
END TWICE;
```

An argument that is a variable of exactly the parameter's type is
passed **by reference**: the parameter is that variable, and changing
the parameter changes the variable. Any other argument is passed as a
**dummy argument**, a copy converted to the parameter's type, which the
procedure can change without affecting the caller. Constants,
expressions, and variables of other types are all passed this way. For
a variable, PLI issues a warning (`%PLIG-W-DUMMYARG`). Enclosing the
variable in its own parentheses, as in `CALL TWICE((I))`, indicates that
the copy is intended, and suppresses the warning. An array or a
structure must have the same shape as its parameter
(`%PLIG-E-TOPOLOGY`) and is always passed by reference. The number of
arguments must equal the number of parameters (`%PLIG-E-ARGCOUNT`,
`%PLIG-E-EMPTYARG`).

A `CHARACTER(*)` parameter accepts a character string of any length,
which `LENGTH` returns; an assignment to the parameter pads or truncates
the value to that length. An AUTOMATIC `CHARACTER(n)` variable whose n
is an expression, such as one involving a parameter, receives its
length when its block starts:

```pli
SHOUT: PROCEDURE(T);
    DECLARE T CHARACTER(*), COPY CHARACTER(LENGTH(T));
    ...
```

An array parameter with `*` bounds, `X(*)` or `M(*,*)`, accepts an array
of any bounds that has the same number of dimensions and the same
element type. `DIMENSION` (`DIM`), `LBOUND`, and `HBOUND` return its
bounds, and its elements are used as any array's elements are:

```pli
SQUARES: PROCEDURE(ARRAY);
    DECLARE ARRAY(*) FIXED BINARY(31), I FIXED BINARY(31);
    DO I = LBOUND(ARRAY, 1) TO HBOUND(ARRAY, 1);
        ARRAY(I) = I * I;
    END;
END SQUARES;
```

The caller passes the array with a class A descriptor (the array
descriptor of the VAX calling standard). A FORTRAN routine can pass one
with `%DESCR(A)`, and a MACRO routine can build one by hand (with its
coefficients and bounds). A FORTRAN array, which is stored by columns,
indicates its order in its descriptor, and `M(I,J)` still refers to the
FORTRAN element `A(I,J)`. When the array is passed on to another such
parameter, the descriptor is passed unchanged. When it is passed to an
ANY parameter, the array is passed by reference, as the address of its
first element, which is the form a FORTRAN routine expects (the
FTNARRAY example in the User's Guide passes `X` and `DIM(X,1)` to the
FORTRAN routine SUM). The array can be used as a whole, as an array with
computed bounds can (section 5.4): it can be assigned a scalar, assigned
to or from another array, read and written by GET and PUT, and passed on
by `DESCRIPTOR`. Its elements are processed in PL/I row-major order,
regardless of the order in which the caller stored them, so
`PUT LIST(M)` of the FORTRAN array `IA(2:3,4)` writes `IA(2,1)`,
`IA(2,2)`, ..., and then the row for 3.

`X(*) CHARACTER(*)` accepts an array of fixed-length character strings
of any length; the length of each element is the descriptor's
`DSC$W_LENGTH`. The argument can be an array of CHARACTER(5), an array
of CHARACTER(N) with N computed (section 5.4), or an array that was
itself passed in. `LENGTH(X(1))` returns the length. Arrays of
unaligned bit strings, of VARYING strings, or of `BIT(*)` with `*`
bounds are not yet supported.

An array of unaligned bit strings (packed, as a BIT array is unless it
is ALIGNED) that is passed to a parameter `X(*) BIT(n) ALIGNED` is
copied to an aligned array, which is a dummy argument. Changes that the
procedure makes are not visible to the caller.

An array of structures can also have `*` bounds. The bounds and
locations of its members are taken from the argument's descriptor,
whose element is the whole structure, and the argument must have the
shape of the structure. (The members of a structure parameter that is
not an array can have `*` extents and bounds of their own, as described
below.)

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

`1 Z(*, *) LIKE CNUM` declares the same parameter using the members of a
template. An array of structures that is created in a begin block once
its bounds are known (`DECLARE 1 W(N, N) LIKE CNUM;`) can be passed to
it.

A `CHARACTER(*) VARYING` parameter accepts a VARYING string of any
maximum length by reference. Its maximum length is that of the argument,
so an assignment to the parameter truncates any part of the value that
does not fit and changes the caller's variable. `SIZE` returns the size
of the length word plus that maximum. Any other character value, a
fixed-length string or an expression, is passed as a VARYING dummy
argument whose maximum length is its own length (with
`%PLIG-W-DUMMYARG` for a fixed-length string variable). The string is
passed with a class VS descriptor, which a MACRO routine can build.

A `BIT(*)` parameter accepts a bit string of any length by reference,
wherever in a byte the string starts. The argument can be a structure
member or an element of a packed array as well as a bit-string variable,
and is passed with a class UBS descriptor (which gives the length in
bits and the first bit). An assignment to the parameter pads or
truncates the value to that length and changes the argument in place,
without changing adjacent bits. Any other bit-string value is passed as
a dummy argument.

A **structure parameter** is declared as any structure is, with level
numbers, or LIKE a structure that the procedure can access. That
structure is often a BASED structure declared only to describe the
parameter. (LIKE requires the level number here, as everywhere.)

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

The argument must be a structure of the same shape: the same levels,
and members of the same types and sizes in the same order. The level
numbers need only nest in the same way, and the names do not matter, so
a minor structure, `BOOK.REC`, can be the argument for a level-1
parameter. Because a function returns only a scalar, a procedure that
produces a structure takes it as a parameter, and the caller passes the
variable to be filled in: `CALL V_ADD(A, B, C)`, or
`CALL V_ADD(A, A, A)`.

The members of a structure parameter can have `*` extents and bounds. A
`CHARACTER(*)` or `AREA(*)` member takes the length of the corresponding
member of the argument, and a member array with `*` bounds takes its
bounds, so one procedure can accept structures of different sizes. The
argument must have the shape of the parameter, where a `*` member
matches a member of the same kind and any size. The argument can be a
structure whose members have computed extents (section 5.5), or such a
parameter itself, passed on:

```pli
SHOWX: PROCEDURE(E);
    DECLARE 1 E, 2 K FIXED BINARY(31), 2 V(*) FIXED BINARY(15), 2 W CHARACTER(*);
    PUT SKIP EDIT(E.K, LBOUND(E.V, 1), E.V) (F(4));
    PUT EDIT(' ', E.W, '|') (A);
END SHOWX;
```

The caller declares `DECLARE SHOWX ENTRY(1, 2 FIXED BINARY(31), 2 (*)
FIXED BINARY(15), 2 CHARACTER(*));`. The parameter is laid out over its
argument when the procedure starts, and is used as a structure whose
extents are computed at that time (section 5.5). The extents are passed
in a *dope vector* whose address is the argument. The dope vector
contains the address of the structure, followed by the length of each
`*` member, or the lower and upper bounds of each of its dimensions, one
longword each, in the order declared. The VAX-11 PL/I manuals do not
describe the dope vector that VAX-11 PL/I uses. This format was defined
for govax, so that a MACRO routine can call such a procedure. `*`
members in a parameter that is an array of structures, and `BIT(*)` and
`CHARACTER(*) VARYING` members, are not yet supported.

### 7.7 Functions

A procedure with the RETURNS option is a function. It is invoked in an
expression by a function reference, and each RETURN statement in it
returns a value, converted to the RETURNS type (sections 13.1.5 to
13.1.7 of the manual):

```pli
PUT LIST(FACT(10));                    /*  3628800 */

FACT: PROCEDURE(N) RETURNS(FIXED BINARY(31));
    DECLARE N FIXED BINARY(31);
    IF N <= 1 THEN RETURN(1);
    RETURN(N * FACT(N - 1));
END FACT;
```

A function can be invoked only by a reference, which always has
parentheses (`F()` when the function has no parameters). A function
named in a CALL produces `%PLIG-E-NOTSUBROUT`, and a procedure without
RETURNS used in an expression produces `%PLIG-E-SUBROUT`. Every RETURN
in a function must have a value (`%PLIG-E-NORETVAL`), and no RETURN in a
subroutine can have one (`%PLIG-E-RETVAL`). A value of a different kind
from the RETURNS type, such as a number returned as CHARACTER, is
converted with a warning (`%PLIG-W-RETVALCVT`), as it would be in an
assignment. A value that cannot be converted, such as a LABEL value
returned as a number, produces `%PLIG-E-BADRETVAL`. A RETURN in a begin
block inside a function returns from the function, with its value. A
function that reaches its END without executing a RETURN raises the
ERROR condition, with the cause `PLI$_INCRETURN`:

```
%PLI-F-ERROR, PL/I ERROR condition
-PLI-F-INCRETURN, a function ended without returning a value
```

RETURNS accepts one scalar type of any kind: an arithmetic type, a
character or bit string, a PICTURE, or LABEL (`%PLIG-E-RETLENGTH` for an
array, a structure, or an AREA; `%PLIG-E-RETANY` for ANY). The only `*`
extent allowed is `RETURNS(CHARACTER(*))`, a string whose length the
function's RETURN determines (`%PLIG-E-RETSTAR` for any other):

```pli
S = REPEAT('ab', 3);                   /* 'ababab' */

REPEAT: PROCEDURE(T, N) RETURNS(CHARACTER(*));
    DECLARE T CHARACTER(*), N FIXED BINARY(31);
    RETURN(COPY(T, N));
END REPEAT;
```

A reference to a `CHARACTER(*)` function can appear in an expression, a
comparison, the test of an IF, a WHEN, or a DO WHILE, or as an argument,
in the same places as the string built-in functions with computed
lengths. It cannot yet appear in the extents of a declaration or the
limits of a DO (`%PLIG-E-NOTIMPL`).

A function's value is returned as the VAX calling standard specifies.
A FIXED BINARY, F, D, or G FLOAT, ALIGNED BIT(n) of 32 bits or fewer, or
LABEL value is returned in R0 (and R1, for eight bytes). Any other value
is returned through a hidden first argument, the address of storage that
the caller provides (for CHARACTER VARYING, a class VS descriptor of
that storage). A `RETURNS(CHARACTER(*))` value is returned through an
empty class D descriptor, which the function fills in with the LIBRTL
routine STR$COPY_DX, and which the caller releases with STR$FREE1_DX
once it has the string. A function's value can be the base of a power:
`F(X)**3` calls F once.

The main procedure can also have RETURNS, of a type that is returned in
R0. The value of its RETURN statement is the image's exit status, which
the DCL symbol `$STATUS` shows.

```pli
FUNCS: PROCEDURE OPTIONS(MAIN) RETURNS(FIXED BINARY(31));
    ...
    RETURN(268435459);                 /* $STATUS == "%X10000003" */
```

### 7.8 Entry points, entry values, and external procedures

A procedure can be entered at an ENTRY statement as well as at its
PROCEDURE statement (section 13.1.3 of the manual). Each entry point has
its own parameters, declared in the procedure like those of the
PROCEDURE statement, and is called by its label. When entered at an
entry point, the procedure starts as it would at its beginning, with its
AUTOMATIC variables created afresh, and continues at the statement after
the ENTRY statement. When reached in sequence, an ENTRY statement does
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

A parameter that does not belong to the entry point through which the
call entered has no argument, and its use is undefined. An ENTRY
statement cannot appear in a begin block or in a DO group that repeats
(`%PLIG-E-ENTRYPLACE`). The entry points of a function return the
function's RETURNS type. In a function whose value is returned in R0 (a
FIXED BINARY, a FLOAT, a POINTER, an OFFSET, ...), an entry point can
instead be a subroutine, with no RETURNS and with RETURN statements that
have no value, as INITIALIZE_AREA and FREE_IN_AREA are in Sample Program
18-1 of the User's Guide. An entry point that returns a different type
is not yet supported.

**Entry values.** An ENTRY variable holds an entry point (section 13.2.1
of the manual). It is assigned an entry point by naming the entry
without an argument list, and it is called as the entry would be called,
with the arguments that the descriptors in its declaration specify. An
ENTRY variable declared with RETURNS is a function:

```pli
DECLARE E ENTRY(FIXED BINARY(31)) VARIABLE,
        F ENTRY(FIXED BINARY(31)) RETURNS(FIXED BINARY(31)) VARIABLE;
E = SUB;
CALL E(1);
F = SQUARE;
PUT LIST(F(7));
IF E = SUB THEN ...
```

An entry value carries the activation in which it was obtained. An
internal procedure called through an entry value can access that
activation's variables, even when the call comes from elsewhere. A
parameter declared ENTRY is an entry variable, and its argument is an
entry constant or another entry variable, so a procedure can be passed
to another procedure and called there. Entry values can be compared
only with `=` and `^=`, and assigned only to ENTRY variables
(`%PLIG-E-ENTRYUSE`). PUT cannot write an entry value
(`%PLIG-E-NOTOUTPUT`).

An **array of ENTRY variables** is a table of routines. The first
parenthesized list after an element's name gives its subscripts, and the
second gives its arguments. `CALL E(I)` calls element I with no
arguments, `CALL E(I)(X)` passes it X, and a function element is
invoked as `F(I)()` or `F(I)(X, Y)`. `F(I)` alone is the element's entry
value, as `F` alone is the entry value of a scalar variable:

```pli
DECLARE OP(3) ENTRY(FIXED BINARY(31), FIXED BINARY(31))
            RETURNS(FIXED BINARY(31)) VARIABLE;
OP(1) = ADD; OP(2) = SUB; OP(3) = MUL;
PUT LIST(OP(K)(7, 3));
```

An ENTRY VARIABLE member of a structure is called by its qualified
name, as in `CALL S.E(X)`. In an array of structures, a parenthesized
list that supplies subscripts the member still requires is treated as
its subscripts: `CALL T(2).G` and `CALL T.G(2)` call the same element.

**External procedures.** A compilation can contain several external
procedures, of which at most one can have OPTIONS(MAIN). A procedure in
the same compilation or in another one is declared with ENTRY, the
descriptors of its parameters, and its RETURNS type (section 13.2 of the
manual), and is called by name. The labels of its ENTRY statements are
separate entry points, declared in the same way:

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

The descriptor for a structure parameter is a level-1 descriptor with
no type, followed by a descriptor for each member, each with its level
number and attributes but no name (section 13.1.8.1 of the manual). The
next descriptor at level 1, or one with no level number, starts the next
parameter. The dimensions of a structure follow its level number, so
`1 (4),` describes an array of four structures, and `1 (*),` an array of
structures of any bound, passed with its descriptor:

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

A call is checked against the descriptors in the same way as a call of
an internal procedure is checked against its parameters: the argument
must have the same shape (`%PLIG-E-TOPOLOGY`) and is passed by
reference. The same descriptors can be used for an ENTRY variable or an
ENTRY parameter. A descriptor that starts with a level number greater
than 1 is an error (`%PLIG-E-DESCLEVEL`), a structure cannot be given
VALUE (`%PLIG-E-STRUCTATTR`), and a level-1 descriptor with no members
after it describes a scalar, as a level-1 name with no members declares
one. The compiler does not check that the descriptors agree with the
procedure in the other compilation. As with any external procedure, the
program is responsible for keeping them consistent; the usual practice
is an include file of ENTRY declarations kept with the procedures. A
descriptor cannot use LIKE (the 1983 manual allows LIKE only in a
declaration), but a preprocessor variable that holds the text of the
descriptors avoids writing them out each time.

### 7.9 Calling procedures in other languages

A procedure written in MACRO, FORTRAN, or any other language, or a VMS
routine, is declared with ENTRY like any external procedure, with
descriptors that specify how each argument is passed (section 13.2.2 of
the manual):

- **By reference**, the default: the address of the argument (or of a
  dummy argument) is passed. **ANY** without a type accepts any variable
  by reference, whatever its type, such as an array or a structure. A
  bit-string variable must be ALIGNED (`%PLIG-E-BADANYARG`). A constant
  or an expression is passed as a dummy argument: FIXED BINARY(31) for a
  FIXED BINARY or FIXED DECIMAL(p,0) value, BIT ALIGNED for a bit
  string, a fixed-length string of the same length for a VARYING string,
  and otherwise its own type.
- **By immediate value**, `VALUE`: the argument is converted to the
  descriptor's type, which must fit in a longword: FIXED BINARY(31),
  BIT(32) ALIGNED, ENTRY, POINTER, or OFFSET (`%PLIG-E-VALUEDESC` for any
  other type). `ANY VALUE` accepts FIXED BINARY or FIXED DECIMAL(p,0)
  values as FIXED BINARY(31), bit strings as BIT(32) ALIGNED, and ENTRY,
  POINTER, and OFFSET values, so `ADDR(BUFFER)` is passed to the P1
  argument of `$QIO` as an address. Anything else produces
  `%PLIG-E-BADANYARG`. An ENTRY value passed by value is the address of
  its routine, which is what VMS and other languages expect to call.
- **By descriptor**: the argument for a `CHARACTER(*)` parameter and,
  for an ANY parameter, an argument written as `DESCRIPTOR(x)`. The
  descriptor is class S for a CHARACTER value, class VS for a VARYING
  variable, class SD for a FIXED DECIMAL or FIXED BINARY value, class S
  for FLOAT, class UBS for a bit string, and class A for a whole array of
  scalars of any bounds (the descriptor that a parameter with `*` bounds
  receives; see section 7.6). DESCRIPTOR cannot be used anywhere else
  (`%PLIG-E-DESCUSE`).

`OPTIONS(VARIABLE)` on the declaration allows a call to pass fewer
arguments than there are descriptors, or more, in which case the last
descriptor applies to each extra argument (`%PLIG-E-OPTVARIABLE` if
there are no descriptors). It also allows an argument to be omitted, by
writing nothing between its commas or after the last comma. A zero
longword is passed in its place, which a VMS service or LIB$ routine
interprets as an omitted argument. So `SYS$ASCTIM(, TEXT, WHEN, )`
passes four arguments, the first and last omitted, and
`SYS$TRNLOG(NAME, LEN, RESULT,,,,)` passes seven. Omitting an argument
in a call to anything else is an error (`%PLIG-E-OMITTEDARG`), as is an
empty argument of a built-in function or an empty subscript
(`%PLIG-E-OMITTED`). A function's value is returned as section 7.7
describes; a FORTRAN INTEGER or REAL function returns its value in R0:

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

A procedure that another language calls back should preferably be an
external procedure. An internal procedure can be passed by value only
if it uses nothing from the blocks around it, because the routine to
which it is passed cannot supply the static link that it would need to
reach them (`%PLIG-E-NOLINK`).

## 8. Based data, areas, and pointers

This section describes PL/I pointers and the storage classes other than
AUTOMATIC and STATIC. (Section 5 describes AUTOMATIC and STATIC, as well
as EXTERNAL, GLOBALDEF, GLOBALREF, READONLY, and VALUE.)

### 8.1 Pointers and based variables

A POINTER holds an address (section 9.5.1.1 of the manual). ADDR(x)
returns the address of a variable, and NULL() returns the null pointer,
which points to nothing. Pointers can be assigned and compared with `=`
and `^=`, and can be used in no other operations
(`%PLIG-E-POINTERUSE`). A function can return a pointer, and a
parameter can be a pointer.

A BASED variable has no storage of its own: it describes storage that a
pointer locates (section 9.5 of the manual). Its declaration can name
the pointer, which is then read at each reference. Any reference can
name a different pointer with `->`:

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

A based variable can be a scalar, an array, or a structure. `P->S.M(2)`
refers to an element of a member of the structure at P, and `P->Q->X`
refers to the X located by the pointer Q found at P. A based variable
that has no pointer of its own must be qualified (`%PLIG-E-LOCNEED`). A
variable that is not based cannot be qualified (`%PLIG-E-NOLOCNEED`),
and the qualifier must be a pointer (`%PLIG-E-NOTLOCATOR`). ADDR accepts
a variable that starts on a byte boundary. It does not accept a
constant, an expression, a VALUE variable, an unconnected array, or a
bit string that starts in the middle of a byte (`%PLIG-E-ADDRARG`).

As in VAX-11 PL/I, a based reference can describe its storage in any
way (section 9.5.7.3 of the manual), so a FLOAT value can be read as its
bits:

```pli
DECLARE F FLOAT BINARY(24), H POINTER,
        1 BITS BASED(H), 2 FRAC1 BIT(7), 2 EXP BIT(8), 2 SIGN BIT(1), 2 FRAC2 BIT(16);
F = 1.5E0;
H = ADDR(F);
PUT LIST(EXP, SIGN);                          /* '10000001'B '0'B */
```

Pointers are not checked for validity. A based reference through a null
or stale pointer reads or writes whatever is at that address, or ends
the program with an access violation.

### 8.2 ALLOCATE and FREE

`ALLOCATE X` obtains new storage for a based variable and stores its
address in the pointer that the variable's declaration names.
`ALLOCATE X SET(P)` stores the address in P instead (section 9.5.3 of
the manual). `FREE X` releases the storage that X's pointer locates, and
`FREE P->X` releases the storage at P (section 9.5.4 of the manual):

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

A based CHARACTER(N) variable, where N is an expression, receives N
characters at ALLOCATE, and its length at each reference is the current
value of N. The target of ALLOCATE must be the name of a based variable
(`%PLIG-E-NOTBASED`), and a variable whose declaration names no pointer
variable requires SET (`%PLIG-E-ALLOCSET`). The locator that SET names
can be an OFFSET. The storage still comes from the heap (VAX-11 PL/I has
no `ALLOCATE ... IN`), and the offset is set as an assignment of a
pointer to an offset sets it: to the address minus the address of the
offset's area ([section 8.3](#83-areas-and-offsets)), so that the offset
locates the storage relative to that area.

The storage is obtained from the LIBRTL routine LIB$GET_VM. Each block
has a hidden 8-byte header in front of it that records its size, so FREE
releases exactly what ALLOCATE obtained, regardless of any later
changes. Storage that is never freed is released when the image ends.
An ALLOCATE that cannot obtain storage raises the ERROR condition, with
the cause `PLI$_NOVIRMEM`. FREE of a null pointer also raises ERROR,
with the govax cause `GOVAX-I-FREENULL` (the VMS PLI facility has no
message for it):

```
%PLI-F-ERROR, PL/I ERROR condition
-GOVAX-I-FREENULL, FREE was given a null pointer
```

### 8.3 Areas and offsets

An `AREA(n)` is a block of n bytes (up to 500,000,000) that a program
manages itself. VAX-11 PL/I has no `ALLOCATE ... IN`, and leaves the
placement of variables in an area to the program (section 18.2 of the
User's Guide). The first longword of an area is reserved and must
remain zero; govax sets it to zero whenever it creates an area of four
bytes or more. An area can be assigned only another area of the same
extent, which copies it completely, and cannot appear in any other
expression (`%PLIG-E-AREAASSIGN`, `%PLIG-E-AREAUSE`). `AREA` alone is
1,000 bytes. The extent of a BASED area can be an expression, evaluated
at ALLOCATE, and so can the extent of an AUTOMATIC area, evaluated at
block entry. (An area of three bytes or fewer has no first longword to
clear.)

An `AREA(*)` parameter accepts an area of any extent, which `SIZE(X)`
returns. The area is passed with a descriptor laid out as the
ALLOCATE_IN_AREA procedure in the User's Guide reads it: the extent in
its first word (`DSC$W_LENGTH`), followed by the area's address. A
procedure can therefore declare the descriptor itself, as that sample
does, and access the area through a BASED `AREA(AREA_SIZE)`:

```pli
DECLARE 1 REQUEST_AREA,
          2 AREA_SIZE FIXED BINARY(15),    /* the descriptor's length */
          2 FILLER FIXED BINARY(15),
          2 AREA_POINTER POINTER,          /* the area's address */
        TARGET_AREA AREA(AREA_SIZE) BASED(AREA_POINTER);
```

The word holds an extent of at most 65,535 bytes; a larger area passed
to an `AREA(*)` parameter produces `%PLIG-E-AREADESC`. An `AREA(*)`
parameter can be assigned only an area (`%PLIG-E-AREAASSIGN`) and,
because its extent is not known until run time, it cannot be assigned
any other area.

An `OFFSET(A)` holds a byte offset from the start of area A, so it keeps
its meaning when the area is copied: the same offset locates the
corresponding data in the copy. A based variable can be located by an
offset, which then represents the pointer formed by adding the offset to
the address of A. The null offset is 0, which is never a variable's
offset, because the first longword is reserved.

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

`testdata/pli/arealloc.pli` is Sample Program 18-1 from the User's
Guide, a complete example of an allocator for an area (first fit on a
free list of offsets, with freed blocks merged with their neighbors).

Pointers and offsets are converted to each other by assignment and by
the built-in functions `OFFSET(p, a)` and `POINTER(o, a)`. A pointer
assigned the value of an offset variable is computed using the offset's
area, and an offset variable assigned a pointer is computed using its
own area. A null value remains null. A conversion with no area to use
produces `%PLIG-E-OFFSETAREA`. An offset assigned to another offset is
copied unchanged, regardless of the areas they name. Offsets can be
compared with `=` and `^=`, with each other and with `NULL()`.

### 8.4 Controlled variables

A CONTROLLED variable has no storage until `ALLOCATE` creates a
generation of it. Each ALLOCATE creates another generation, which hides
the previous one, and `FREE` releases the newest generation, which
exposes the previous one (section 9.6 of the manual). A reference always
refers to the newest generation, and `ALLOCATION(x)` returns the number
of generations, so a controlled variable behaves as a stack:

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

The generations of a controlled variable belong to the program, not to
a block activation, so the ALLOCATE statements of a recursive procedure
all add to one stack. ALLOCATE accepts no SET for a controlled variable
(`%PLIG-E-CTLSET`), and a controlled variable cannot have a `->`
qualifier. `ADDR(x)` returns the address of the newest generation, or
null if there is none, so a based variable can continue to refer to a
generation after later generations hide it. A CHARACTER(N) CONTROLLED
variable receives the value of N at each ALLOCATE and keeps that length
for the generation. The same is true of an array whose bounds are
expressions. For example, `DECLARE A(N, 2) FLOAT CONTROLLED`, allocated
with N = 3 and then with N = 2, has two generations of different sizes.
The newest is the one that `A`, `HBOUND(A, 1)`, and `PUT LIST(A)` refer
to, and FREE exposes the larger generation again. Using or freeing a
controlled variable that has no generation raises the ERROR condition,
with a govax cause:

```
%PLI-F-ERROR, PL/I ERROR condition
-GOVAX-I-NOGENERATION, a CONTROLLED variable was used or freed with no generation allocated
```

### 8.5 Defined variables

A DEFINED variable has no storage of its own: it is another view of the
storage of another variable, its base (section 9.7 of the manual). The
base reference, including any subscripts, is evaluated at each
reference, so a variable defined on `A(I)` follows the value of I. With
POSITION, the view starts the specified number of characters (or bits)
into the base:

```pli
DECLARE ZIP CHARACTER(20), ZONE CHARACTER(10) DEFINED(ZIP) POSITION(4),
        A(10) CHARACTER(5), B(5) CHARACTER(10) DEFINED(A),
        V(10) FIXED BINARY(31), S FIXED BINARY(31) DEFINED(V(I));

DO I = 1 TO 10;
    S = I * I;                     /* V(I) = I * I */
END;
```

The rules of the manual are that the two variables must have identical
types, or both must be suitable for character-string overlay defining
(every part a fixed-length character string or a picture, packed
together), or both must be suitable for bit-string overlay defining
(every part an unaligned bit string). POSITION requires the second or
third case (`%PLIG-E-DEFPOSITION`). As VAX-11 PL/I did (Sample Program
18-1 in the User's Guide defines a FIXED BINARY(31) variable on an
OFFSET), govax also accepts a variable that matches by none of these
rules, as a view of its base's storage. It issues a warning
(`%PLIG-W-DEFMATCH`) unless both are scalars of four bytes or fewer. A
defined variable cannot extend past the end of its base
(`%PLIG-E-DEFSIZE`). Its base must have storage of its own; it cannot be
based, defined, controlled, or VALUE (`%PLIG-E-DEFBASE`).

The bounds of a defined array can be expressions. As the manual
specifies, they are evaluated at block activation, while the base is
still located at each reference: `DECLARE D(N, 0:M-1) FIXED BINARY(31)
DEFINED(B)` views B as N rows of M. The array matches a base of the same
element type (or the same structure shape, or the same kind of overlay
defining). Because its size is not known until its block starts, the
program is responsible for ensuring that it fits in its base. The length
of a defined string must be a constant.

A structure declared UNION (section 5) is the other way to view storage
in two ways: its members share the same storage.

### 8.6 REFER: self-defining structures

In a BASED structure, a member's extent written as `e REFER(I)` is the
value of e when the structure is allocated. That value is stored in I,
an earlier member, and from then on the extent is the value of I
(section 10.2.2.2 of the manual), so each allocation carries its own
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

The members after a member with REFER are offset by its length, which
govax reads from the REFER object at each reference; assigning a new
value to the object changes the structure's layout from that point on.
The expression e cannot refer to the structure itself, because it is
evaluated before the storage exists. govax accepts REFER for a CHARACTER
string or an AREA that is a member of a BASED structure (not an array of
structures, and not a union), where the object is an earlier FIXED
BINARY scalar member (`%PLIG-E-REFERUSE`). REFER for a bit string or a
VARYING string, and assignment or output of such a structure as a whole,
are not yet supported (`%PLIG-E-NOTIMPL`).

**Arrays with REFER.** The upper bounds of a member array can also use
REFER, so that a structure records how many elements it has. The
elements can be scalars or structures:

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

The lower bound of each dimension must be a constant, and each upper
bound must be a constant or `e REFER(object)` (otherwise
`%PLIG-E-NOTIMPL`). A matrix uses two, as in
`E(R REFER(ROWS), C REFER(COLS))`. The array can be in a minor
structure, and the members after it are offset by its size, but it
cannot be inside an array, and nothing in it can have its own REFER.
Its elements, the bound built-in functions, and `/CHECK=BOUNDS` all read
the objects at each reference. A scalar or another array of the same
shape can be assigned to the array as a whole, and GET and PUT accept it
as a whole, whether its elements are scalars or structures. The
enclosing structure cannot be used as a whole (`%PLIG-E-NOTIMPL`), nor
can a structure with a REFER string.

**BASED arrays with computed bounds.** Without REFER, the bounds of a
BASED array can be expressions, as in `DECLARE X(N) FLOAT BINARY(53)
BASED(Q)`, or `DECLARE 1 POINTS(0:N) BASED, ...` for an array of
structures. Such bounds are not stored anywhere. They are evaluated when
the array is allocated, to determine the size of its storage, and again
at every reference, as the length of a BASED `CHARACTER(N)` is (section
9.5.3 of the manual). Changing N after the ALLOCATE changes how the same
storage is interpreted, so a program normally keeps the variables in the
bounds unchanged, or uses REFER, whose bounds are stored with the data.
Such an array of scalars can be used as a whole, as an AUTOMATIC array
with computed bounds can (section 5.4), and can be passed to a parameter
with `*` bounds, with a descriptor built at the call from its current
bounds. INITIAL is not yet supported on such an array.

### 8.7 Sharing storage with other languages

An EXTERNAL variable is an overlaid, global program section with the
variable's name (PIC, OVR, REL, GBL, SHR, NOEXE, RD, WRT, as Table 18-2
of the User's Guide specifies). That is exactly what a FORTRAN COMMON
block of the same name is. A PL/I `DECLARE 1 STATS EXTERNAL, 2 COUNT
FIXED BINARY(31), 2 TOTAL FIXED BINARY(31)` and a FORTRAN
`COMMON /STATS/ ICOUNT, ITOTAL` share the same eight bytes, and a MACRO
module can also declare the program section and give it initial values.
A `GLOBALDEF(psect)` variable is placed in the named program section,
and its name is a global symbol that MACRO can reference (`G^GVAL`). A
`GLOBALREF ... VALUE` declaration names a global constant defined in
another module (as `SS$_NORMAL` is), which a comparison uses as an
immediate operand.

### 8.8 The storage built-ins

| Built-in | Value |
|---|---|
| `ADDR(x)` | the address of x; for a controlled variable, the address of the newest generation, or null |
| `NULL()` | the null pointer (and, assigned to an offset, the null offset) |
| `OFFSET(p, a)`, `POINTER(o, a)` (or `PTR`) | p as an offset in area a; o as a pointer |
| `ALLOCATION(x)` (or `ALLOCN`) | the number of generations of the controlled variable x |
| `SIZE(x)` | the size of x in bytes: for an element, the size of the whole array; for a VARYING string, including its 2-byte length; for a bit string, rounded up; for a string whose length the program computes, that length |
| `INT(x[,p[,l]])` | the l bits of the storage of x starting at bit p (1 is the first bit), as a signed FIXED BINARY(31) value |
| `POSINT(x[,p[,l]])` | the same, unsigned |

INT and POSINT perform no conversion: they read the storage as it is,
so `INT('0000000000001101'B)` is -20480, the 16 bits interpreted as a
signed integer, low bit first. Without l, the field extends from p to
the end of the storage, and its length is determined at run time if p
is computed. Without p and l, the storage of x must be 32 bits or
fewer. A field that extends past the storage or is longer than 32 bits
is an error when p and l are constants (`%PLIG-E-BUILTINARGS`), and is
not checked when they are not. As pseudovariables, `INT(x, p, l) = v`
and `POSINT(...) = v` store the low l bits of v in the field and
discard the rest without an error (section 12.5 of the manual). UNSPEC
of a pointer, an offset, or an area returns the bits of its storage.

## 9. Conditions and ON-units

A *condition* is an event that interrupts a program: a division by zero,
an overflow, the end of a file, an error that the run-time library
detects, or a condition that the program signals itself. An *ON-unit*
is the program's response to a condition, established by an ON
statement (chapter 15 of the 1983 manual and chapter 17 of the User's
Guide).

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

`ON condition on-unit;` is an executable statement. From the time it
executes until its block ends, the ON-unit runs whenever the condition
occurs in that block or in any procedure or block that the block calls,
at any depth. (Section 15.1.2 of the manual: the search proceeds from
the block in which the condition occurs to the block that called it,
and so on.) An ON statement in a block that is called later hides the
outer ON-unit while that block is active. A second ON statement for the
same condition in the same block replaces the first. `REVERT
condition;` cancels the block's own ON-unit, so that the outer ON-unit
(or the default handling) applies again.

An ON-unit is a single statement or a begin block. It cannot have a
label. A single-statement ON-unit cannot be a DECLARE, DO, END, ENTRY,
FORMAT, IF, ON, PROCEDURE, RETURN, or SELECT statement
(`%PLIG-E-BADACTION`). A begin block can contain any statement except
RETURN (`%PLIG-E-RETURNON`). The ON-unit has access to the variables of
the block whose ON statement established it, as of that block's
activation; the ON-unit of a recursive procedure accesses the variables
of its own activation. When the ON-unit ends, the program continues at
the point where it was interrupted.

`SIGNAL condition;` signals the condition as if it had occurred, and the
statement after the SIGNAL executes when the ON-unit ends.

### 9.2 The conditions

| Condition | Occurs when |
|---|---|
| ANYCONDITION | any condition for which no more specific ON-unit is established in the same block |
| ENDFILE(*file*) | a GET or READ reaches the end of the file |
| ENDPAGE(*file*) | a PUT goes past the end of a print file's page |
| ERROR | the run-time library detects an error that has no condition of its own, or on SIGNAL ERROR |
| FINISH | the program ends: STOP, or the RETURN or END of the main procedure |
| FIXEDOVERFLOW | a FIXED result or conversion is too large (`SS$_INTOVF`, `SS$_DECOVF`) |
| KEY(*file*) | the key of a keyed I/O statement is invalid |
| NAME(*file*) | a GET DATA finds an assignment that it cannot perform ([section 10.10](#1010-data-directed-input-and-output-get-data-and-put-data); a govax extension) |
| OVERFLOW | a FLOAT result is too large (`SS$_FLTOVF_F`) |
| UNDEFINEDFILE(*file*) | a file cannot be opened |
| UNDERFLOW | a FLOAT result is too small, with `OPTIONS(UNDERFLOW)` (`SS$_FLTUND_F`) |
| VAXCONDITION(*value*) | the VMS condition with that value is signaled |
| ZERODIVIDE | a division by zero (`SS$_INTDIV`, `SS$_FLTDIV`, `SS$_FLTDIV_F`) |

The five file conditions name the file in parentheses, and their
ON-units apply to that file only: `ON ENDFILE(SYSIN)` does not handle
the end of file on SYSPRINT. The name is that of a file constant (SYSIN
and SYSPRINT need no declaration) or of a FILE VARIABLE, in which case
the file is the one that the variable holds when the ON, REVERT, or
SIGNAL statement executes. Any other name in parentheses produces
`%PLIG-E-CNDNAMEVAL`, and a condition name that is not in the table
produces `%PLIG-E-CONDNAME` (the CONVERSION, SIZE, and similar
conditions of full PL/I are not part of VAX-11 PL/I).

`VAXCONDITION(value)` accepts any VMS condition value, as a FIXED
BINARY(31) expression that is evaluated when the ON statement executes
(section 15.1.4 of the manual). The value can be a system service
status, an RMS status code, or a value that you define, declared
GLOBALREF VALUE or written as a number:

```pli
DECLARE SS$_INTDIV GLOBALREF FIXED BINARY(31) VALUE;
ON VAXCONDITION(SS$_INTDIV) PUT SKIP LIST('integer division by zero');
SIGNAL VAXCONDITION(134250505);       /* a condition of your own */
```

When a condition occurs, a block's ON-units are tried in the order that
section 17.4.2 of the User's Guide specifies: first a VAXCONDITION
ON-unit for exactly that value, then the ON-unit for the PL/I
condition, then the ANYCONDITION ON-unit. So when both
`ON VAXCONDITION(SS$_INTDIV)` and `ON ZERODIVIDE` are established, an
integer division by zero runs the first. The severity and control bits
of a condition value are ignored in the match.

SIGNAL of a PL/I condition signals that condition's own value, `PLI$_`
followed by the message name (`PLI$_ZERODIV`, `PLI$_ENDFILE`, ...),
whose values are the VMS values. OVERFLOW and UNDERFLOW, which have no
such values, signal `SS$_FLTOVF` and `SS$_FLTUND`.

### 9.3 Condition information: ONCODE and related built-ins

| Built-in | Returns |
|---|---|
| `ONCODE()` | the condition value, FIXED BINARY(31): `SS$_INTDIV`, `SS$_INTOVF`, `PLI$_ENDFILE`, the value of a VAXCONDITION, ...; for UNDEFINEDFILE and KEY, and for an ERROR from RMS, the RMS status |
| `ONARGSLIST()` | a POINTER to the argument list that VMS passed to the condition handler (see below) |
| `ONFILE()` | the name of the file for a file condition, CHARACTER(31) VARYING |
| `ONKEY()` | the key that caused a KEY condition, CHARACTER(255) VARYING |
| `DATAFIELD()` | the assignment that caused a NAME condition, CHARACTER(255) VARYING (a govax extension; see [section 10.10](#1010-data-directed-input-and-output-get-data-and-put-data)) |

These functions are meaningful in an ON-unit and in the begin blocks
inside it. Anywhere else, including a procedure that an ON-unit calls,
ONCODE returns 0, ONARGSLIST returns a null pointer, and ONFILE, ONKEY,
and DATAFIELD return the null string. ONFILE, ONKEY, and DATAFIELD also
return the null string in an ON-unit started by a SIGNAL statement, and
for a condition that is not a file condition (or, for DATAFIELD, that
is not NAME).

```pli
DECLARE SS$_INTDIV GLOBALREF FIXED BINARY(31) VALUE;
ON ZERODIVIDE BEGIN;
    IF ONCODE() = SS$_INTDIV THEN PUT SKIP LIST('integer division');
END;
```

The argument list that ONARGSLIST returns is the one shown in Figure
17-2 of the User's Guide. It contains its argument count, 2; the
address of the signal array; and the address of the mechanism array.
The signal array contains its count of longwords after the first, the
condition value, the condition's own arguments, and the PC and PSL at
which the condition occurred. The mechanism array contains its count, 4;
the frame of the block that established the ON-unit; the depth (the
number of calls below that block at which the condition occurred); and
the saved values of R0 and R1. Based structures can read these arrays:

```pli
DECLARE P POINTER;
DECLARE 1 ARGS BASED(P), 2 COUNT FIXED BINARY(31),
                         2 SIG POINTER, 2 MECH POINTER;
DECLARE 1 SIGNAL_ARRAY BASED, 2 ARGS FIXED BINARY(31),
                              2 NAME FIXED BINARY(31);
P = ONARGSLIST();
IF SIG->SIGNAL_ARRAY.NAME = ONCODE() THEN ...
```

A program that declares a procedure or variable named ONCODE (as a
main procedure with that name does) hides the built-in function within
its scope.

### 9.4 Ending an ON-unit

An ON-unit that runs to its END has *handled* the condition, and the
program continues at the point where it was interrupted (section 15.1.3
of the manual): after the SIGNAL statement, the I/O statement, or the
operation that failed. The result of the failed operation is undefined.
An integer division by zero leaves the dividend as the quotient (the
VAX rule), and a floating-point division by zero stores no result. The
VAX reports floating-point overflow, underflow, and division by zero as
*faults*, before the instruction completes, so continuing would execute
the instruction again and fail repeatedly. PLIGRTL instead continues
after the instruction, as it does after the integer *traps*. So a loop
whose ON-unit only counts its failures runs to completion:

```pli
ON ZERODIVIDE ZEROS = ZEROS + 1;
DO I = 1 TO N;
    R(I) = 10 / B(I);                 /* a B(I) of 0 leaves R(I) undefined */
END;
```

An ON-unit can also end by transferring control with GOTO (section
9.5), by stopping the program with STOP, or by passing the condition on
with RESIGNAL (section 9.8).

A condition raised while an ON-unit is running is handled by a search
that starts at the ON-unit and proceeds outward through the blocks in
which the first condition occurred (Figure 17-7 of the User's Guide).
For example, an ERROR ON-unit in B that overflows can be handled by a
FIXEDOVERFLOW ON-unit in C, the procedure that B called, in which the
ERROR was signaled. If the second condition is the same as the first,
the same ON-unit is found again, so an ON-unit that raises its own
condition recurses until the stack is exhausted, as the User's Guide
warns.

If no ON-unit handles it, ENDPAGE, FINISH, and NAME receive their
default handling inside an ON-unit as they do elsewhere: an ON-unit that
fills the page of a print file starts a new page, a SIGNAL FINISH in it
continues, and NAME issues its message and continues. VMS reports other
conditions, with a traceback.

### 9.5 Leaving an ON-unit with GOTO

An ON-unit can end by transferring control to a label outside itself,
in the block that established it or in any enclosing block. The
activations in between, including the procedures in which the condition
occurred, end as if each had returned, and the program continues at the
label (section 17.3.3 and Figure 17-5 of the User's Guide):

```pli
A: PROCEDURE OPTIONS(MAIN);
    ON ERROR GOTO PRINT_MSG;
    CALL B;                     /* B calls C, which signals ERROR */
    ...
PRINT_MSG:
    PUT SKIP LIST('error');
```

The same is true of a GOTO from a begin block or a procedure to a label
in an enclosing block, or through a LABEL value of another activation,
so a recursive search can stop from its deepest call. Each activation
that ends in this way and that has a VAXCONDITION(SS$_UNWIND) or
ANYCONDITION ON-unit runs that ON-unit first, with ONCODE equal to
`SS$_UNWIND`, so that it can clean up:

```pli
DECLARE SS$_UNWIND GLOBALREF FIXED BINARY(31) VALUE;
ON VAXCONDITION(SS$_UNWIND) PUT SKIP LIST('B is being left');
```

This includes the ON-unit's own block. An ANYCONDITION ON-unit that
leaves with a GOTO is entered again by its own unwinding, so it must
test for that case (the "special coding" that the User's Guide
describes):

```pli
ON ANYCONDITION BEGIN;
    IF ONCODE() ^= SS$_UNWIND THEN GOTO RECOVER;
END;
```

govax implements this as the VMS languages do. The PLIGRTL routine
`PLIG$GOTO` signals a condition of its own, and the handler for its
frame calls the VMS `$UNWIND` service to remove the frames down to the
label's frame and resume execution at the label.

### 9.6 Unhandled conditions: the main procedure's default

A program whose main procedure has OPTIONS(MAIN) has the PL/I default
handling for a condition that no ON-unit handles (chapter 15 of the
manual; section 17.4.1 of the User's Guide):

| Condition | Default |
|---|---|
| ENDPAGE | starts a new page, and the program continues |
| FINISH | the program continues (after SIGNAL FINISH) |
| NAME | issues its message as a warning, with the file and the assignment, and the GET DATA continues with the next assignment |
| UNDERFLOW | issues its message as a warning, and the program continues with zero as the result |
| ERROR, severe | FINISH is signaled, then VMS reports the condition with a traceback, and the program ends |
| ERROR, not severe | VMS reports the condition, and the program continues |
| any other | ERROR is raised: an ERROR ON-unit in any active block handles it, innermost first, with ONCODE set to the original condition; if there is none, the condition is reported in PL/I terms and then by VMS, and the program ends if the condition is severe |

An ERROR ON-unit is therefore the catch-all handler for any condition
that has no ON-unit of its own. If there is no ERROR ON-unit, a division
by zero produces:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-F-ZERODIV, PL/I ZERODIVIDE condition
%SYSTEM-F-INTDIV, arithmetic trap, integer divide by zero at PC=00000430, PSL=03C000A2
%TRACE-F-TRACEBACK, symbolic stack dump follows
...
```

The first line shows the severity of the condition (`%PLI-W-ERROR` for a
warning). The second line names the PL/I condition (FIXEDOVERFLOW,
ZERODIVIDE, or a file condition with the name of the file) or, for a VMS
condition that has no PL/I name, VAXCOND with its value. OVERFLOW and
UNDERFLOW have no second line. Without OPTIONS(MAIN) there is no
default handling: a condition that no ON-unit handles is passed to VMS
unchanged.

**FINISH** marks the end of the program. It is signaled once: by STOP,
by the RETURN or END of the main procedure, or when the image exits for
any other reason (a severe condition, or an `$EXIT`). The innermost
FINISH ON-unit established in any active block runs, to close files or
write a summary, for example:

```pli
ON FINISH PUT SKIP LIST(COUNT, 'records read');
```

A FINISH ON-unit that transfers control to a label continues the
program there; otherwise, the program ends when the ON-unit ends.
`SIGNAL FINISH` also runs the ON-unit, and the program then continues
after the SIGNAL; the ON-unit can run again when the program ends.

### 9.7 Causes of the ERROR condition

PLIGRTL signals the errors it detects as `PLI$_ERROR`, a fatal
condition, with the cause as a second message, as the VAX-11 PL/I
run-time library does (section 16.5.3 of the User's Guide). In an ERROR
ON-unit, ONCODE returns the cause:

| ONCODE | When |
|---|---|
| `PLI$_NOSELECT` | no WHEN clause of a SELECT was true, and it has no OTHERWISE |
| `PLI$_LABELRANGE` | a GOTO to an element of a label array that labels no statement |
| `PLI$_INCRETURN` | a function reached its END without a RETURN |
| `PLI$_NOVIRMEM` | ALLOCATE could not obtain storage |
| `PLI$_CNVERR` | conversion of a string that is not a number, or of a character that is not a bit; characters that a picture could not have produced |
| `PLI$_CVTPICERR` | a value that a picture cannot represent |
| `PLI$_SUBRANGE1` to `8` | under `/CHECK`, the first to eighth subscript is outside the bounds of its dimension (`PLI$_SUBRANGE` beyond the eighth) |
| `PLI$_SUBSTR2`, `PLI$_SUBSTR3` | under `/CHECK`, the start, or the length, of a SUBSTR is outside its string |
| `GOVAX-I-NOGENERATION` (`%X0FFF8013`) | a CONTROLLED variable used or freed with no generation |
| `GOVAX-I-FREENULL` (`%X0FFF801B`) | FREE of a null pointer |

The last two are defined by govax, in its GOVAX facility, because the
VMS PLI facility has no suitable messages. None of these conditions can
be continued: an ERROR ON-unit that handles one should transfer control
to a label or execute STOP. If such an ON-unit ends normally, the image
exits with `PLI$_ERROR` as its status.

```pli
DECLARE PLI$_CNVERR GLOBALREF FIXED BINARY(31) VALUE;
ON ERROR BEGIN;
    IF ONCODE() = PLI$_CNVERR THEN PUT SKIP LIST('not a number:', TEXT);
    GOTO NEXT_RECORD;
END;
```

### 9.8 Resignaling a condition: RESIGNAL

`CALL RESIGNAL();` in an ON-unit declines to handle the condition. When
the ON-unit ends, the search continues outward from the block that
established it, as if the ON-unit did not exist (section 15.4 of the
manual). RESIGNAL takes effect only when the ON-unit ends; the
statements after it still execute.

### 9.9 VMS condition handlers: LIB$ESTABLISH

A PL/I function can be a VMS condition handler, established with
LIB$ESTABLISH, which places it in the frame of the calling block. VMS
calls the handler with the signal array and the mechanism array, each
passed by reference; the based structures of `$CHFDEF` can read them.
The handler returns SS$_CONTINUE to continue after the signal, or
SS$_RESIGNAL to pass the condition outward:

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

A block's ON-units are located by a PLIGRTL handler in the same frame
location, and the main procedure's default handling (section 9.6) by
another PLIGRTL handler. A block with ON statements, or the main
procedure, that calls LIB$ESTABLISH or LIB$REVERT therefore replaces the
PL/I handler, or has its own handler replaced at the next ON statement
(`%PLIG-W-ESTABLISH`). Establish a handler in a separate begin block or
procedure, as in the example above; a condition that the handler
resignals then passes to the ON-units of the enclosing blocks.

## 10. Stream input and output

A **stream file** consists of lines of text that GET reads and PUT
writes. Each statement transmits as many items as it names, and each
line holds as many items as fit (chapters 16 and 17 of *Programming in
VAX-11 PL/I*). This section covers files, OPEN and CLOSE, GET and PUT
with LIST and EDIT, the pages of print files, STRING, and the terminal.

### 10.1 Files

A file is either a **file constant**, declared FILE with any of the
file description attributes, or one of the two files that every program
has and that need no declaration: **SYSIN** (which a GET without a FILE
option reads) and **SYSPRINT** (which a PUT without a FILE option
writes):

```pli
DECLARE REPORT FILE PRINT;              /* a print file */
DECLARE LOG FILE STREAM OUTPUT;         /* a stream file that isn't */
DECLARE IN FILE INPUT ENV(IGNORE_LINE_MARKS);
DECLARE (F, G) FILE VARIABLE;
F = REPORT;
PUT FILE(F) LIST('to REPORT');
```

A file constant is EXTERNAL unless it is declared INTERNAL, so every
module that declares it shares it; its control block is a program
section with the file's name. A **FILE VARIABLE** holds a file
constant. It can be assigned, passed as an argument, and compared with
`=` and `^=`, and a statement that names it operates on the file it
holds. The file description attributes are those of Table 16-1 of the
1983 manual: STREAM and RECORD; INPUT, OUTPUT, and UPDATE; PRINT;
SEQUENTIAL, DIRECT, and KEYED; and ENVIRONMENT. The ENVIRONMENT options
([section 11.7](#117-environment)) apply to stream files as they do to
record files, except for the options that only a record file uses,
which a stream file ignores.

A file's **specification** is its TITLE or, if it has none, the name of
the file constant, completed by `DEFAULT_FILE_NAME` and then by `.DAT`.
So `DECLARE INFILE FILE INPUT;` reads `INFILE.DAT`, or whatever file the
logical name INFILE specifies. SYSIN and SYSPRINT refer to the logical
names SYSIN and SYSPRINT if they are defined, and otherwise to
SYS$INPUT and SYS$OUTPUT:

```text
$ DEFINE SYSPRINT REPORT.LIS
$ RUN PROGRAM            ! its PUTs go to REPORT.LIS
```

A specification can name a file on a labeled magnetic tape
(`TITLE('MUA0:RESULTS.DAT')`), which govax's USERS-GUIDE.md describes
under "Files on a tape". Such a file is sequential. It is read and
written as a disk file is, and OUTPUT with `ENV(APPEND)` adds to it. A
new file goes after the last file on the tape, and the tape options of
ENVIRONMENT ([section 11.7](#117-environment)) and NEXT_VOLUME
([section 11.9](#119-the-file-handling-built-in-subroutines)) apply to
it.

### 10.2 OPEN and CLOSE

```pli
OPEN FILE(REPORT) TITLE('PAYROLL.LIS') PAGESIZE(8) LINESIZE(40);
OPEN FILE(IN) TITLE(NAME) INPUT;
CLOSE FILE(REPORT);
```

OPEN gives a file the attributes written in the statement, merged with
the attributes of its declaration; the attributes they imply (PRINT
implies STREAM and OUTPUT; KEYED, SEQUENTIAL, DIRECT, and UPDATE imply
RECORD); and the defaults: STREAM, INPUT, and, for SYSPRINT opened as a
stream file, PRINT. Conflicting attributes (INPUT with OUTPUT, PRINT
with INPUT, ...) in a single OPEN statement produce
`%PLIG-E-OPENCONFLICT`; a conflict that arises from the merge raises the
UNDEFINEDFILE condition at run time. An OPEN of a file that is already
open has no effect. A GET or PUT opens a closed file itself, with STREAM
INPUT or STREAM OUTPUT. CLOSE writes the file's last line and closes the
file; LINENO still returns the last line number after the file is
closed.

An INPUT file must exist. An OUTPUT file is created, as a new version
if it is on a volume. A print file on a volume has variable-length
records with two bytes of carriage control (the VMS print-file format,
PRN), so blank lines occupy no space and TYPE displays its pages. On a
terminal or SYS$OUTPUT, a print file is written with FORTRAN carriage
control. Any other stream file has one record per line. **LINESIZE** is
from 1 to 32767. Without it, the line size is the width of the terminal
for a terminal, 132 for a print file elsewhere, and 510 for any other
stream file. **PAGESIZE**, for print files only, is from 1 to 32767, and
60 if not specified.

A file that cannot be opened raises the **UNDEFINEDFILE** condition.
ONFILE returns the name of the file, and ONCODE returns the RMS status.
If the ON-unit ends normally, the program continues after the OPEN:

```pli
DECLARE RMS$_FNF GLOBALREF FIXED BINARY(31) VALUE;
ON UNDEFINEDFILE(MISSING) PUT SKIP LIST('No file', ONFILE(), ONCODE() = RMS$_FNF);
OPEN FILE(MISSING) TITLE('NOSUCH.DAT');
```

Without an ON-unit, the program ends with the file specification and
the cause:

```text
%PLI-F-UNDFILE, PL/I UNDEFINEDFILE condition, file OUT
-PLI-I-FILENAME, file name OUT
-PLI-I-CONATTR, the file's attributes conflict
```

### 10.3 PUT LIST

`PUT [FILE(f)] [PAGE] [LINE(n)] [SKIP[(n)]] LIST(item, ...);` writes each
item as PL/I converts it to characters ([section 6.5](#65-conversions)).
PAGE, LINE, and SKIP are performed first, in that order, wherever they
are written in the statement. In a **print file**, each item starts at
the next tab stop (columns 1, 9, 17, ...) that is at least one blank
past the previous item, and strings are written without apostrophes. In
**any other** stream file, items are separated by one blank, a
character string is enclosed in apostrophes with any apostrophe in it
doubled, and the characters of a picture are written unchanged. A bit
string is written as `'101'B` in both kinds of file. An item that does
not fit in the remainder of a line starts on the next line. An array is
written as its elements in order, a structure as its members, and a
repetitive item writes its items once for each iteration:

```pli
PUT FILE(PLAIN) LIST(S, V, P, B, F, D);
PUT FILE(PLAIN) SKIP LIST((A(I), -A(I) DO I = 1 TO 3));
```

```text
'It''s  ' 'vary' 12.34 '101'B  3.5000000E+00    -1.25
        1        -1         2        -2         3        -3
```

An item must be computational. A pointer, offset, area, label, entry,
or file value cannot be converted to characters, and produces
`%PLIG-E-NOTOUTPUT`, in PUT EDIT as well, as does a structure with such
a member. (The corresponding GET message is `%PLIG-E-NOTINPUT`.)

SKIP(n) starts the line n lines further on, so n−1 lines are left
blank. In a print file, SKIP(0) returns to the start of the current
line, so that the next output overprints it. The first output to a
file starts its first line, with no blank line before it, whether that
output is a SKIP or an item.

### 10.4 GET LIST

`GET [FILE(f)] [SKIP[(n)]] LIST(target, ...);` reads a field for each
target and assigns it as a CHARACTER value would be assigned, converted
to the target's type. Fields are separated by a blank or by one comma;
blanks around a comma are ignored, and the end of a line ends a field. A
field in apostrophes can contain blanks and commas (two consecutive
apostrophes represent one) and can continue onto the next line. A
quoted field followed by B, B2, B3, or B4 is a bit string whose digits
are in base 2, 4, 8, or 16; assigned to an arithmetic target, it gives
its value. A comma at the start of a line, or two commas with only
blanks between them, form a null field, and the target keeps its value.
An empty line assigns its target a null string, or zero. With
`ENVIRONMENT(IGNORE_LINE_MARKS)`, the end of a line separates nothing,
and a field can continue across it.

The GETS example from the 1983 manual, with its data in a file:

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

SKIP(n) skips the rest of the current line and n−1 more lines (or the
first n lines, if no line has been read). A GET at the end of the file
raises the **ENDFILE** condition, which ends the GET. The targets after
the point where the end was reached keep their values; if an ON-unit
ends normally, the program continues after the GET. ENDFILE is raised
again by every GET until the file is closed. At a terminal, Ctrl/Z
signals the end of file.

### 10.5 Print files: lines and pages

A print file counts its **lines** and **pages**. LINENO(f) and
PAGENO(f) return them (as FIXED BINARY(15)), and `PAGENO(f) = n;` sets
the page number. PAGE starts a new page. LINE(n) moves down to line n of
the page, or to a new page if the file is already past that line. When
output would go past the last line of the page, the file moves to the
following line and the **ENDPAGE** condition is signaled, once per page.
An ON-unit typically writes a footing and the headings of the next page;
the statement then continues where the ON-unit left the file, without
the rest of its SKIP. Without an ON-unit, the main procedure's default
handling starts a new page.

```pli
ON ENDPAGE(R) BEGIN;
    PUT FILE(R) SKIP LIST('-- foot', PAGENO(R));
    PUT FILE(R) PAGE LIST('Report page', PAGENO(R));
    PUT FILE(R) SKIP;
END;
OPEN FILE(R) TITLE('PAGES.R') PAGESIZE(6);
```

### 10.6 GET EDIT and PUT EDIT

EDIT assigns each data item a format item, from a list that follows the
data list:

```pli
PUT SKIP EDIT('American: ', SOURCE) (A, P'ZZ,ZZZV.ZZ');
PUT FILE(REPORT) SKIP EDIT(NAME, DEPT, HOURS, RATE, PAY)
    (A(12), A(5), F(6,1), F(7,2), F(10,2));
GET FILE(EMP) EDIT(NAME, DEPT, HOURS, RATE) (A(12), A(4), F(5,1), F(6,2));
```

| Item | PUT | GET |
|---|---|---|
| `A[(w)]` | the value as characters, padded or truncated to w (with no w, its own length) | w characters |
| `B[(w)]`, `B1` to `B4` | the bits of the value, one digit for each 1 to 4 bits (0-1, 0-3, 0-7, 0-F) | w digits; surrounding blanks are ignored |
| `F(w[,d])` | the value with d fractional digits, rounded half away from zero; with no d, no decimal point | a number in w characters; if it has no decimal point, the last d digits are the fraction |
| `E(w[,d])` | one digit, a decimal point, d more digits (with no d, as many as the value's precision provides), E, and the exponent | a number, as for F |
| `P'picture'` | the value edited by the picture | the picture's characters, from which the value is extracted |
| `X[(n)]` | n blanks | skips n characters |
| `COLUMN(n)` | blanks up to column n (on the next line if already past it) | moves to column n |
| `SKIP[(n)]` | as the SKIP option | as the SKIP option |
| `LINE(n)`, `PAGE`, `TAB[(n)]` | print files only: as the options; TAB moves to the nth tab stop | — |
| `R(label)` | the items of the FORMAT statement | the same |
| `C(item[, item])` | the parts of a complex item, using the F, E, or P item (one item for both parts, or one for each); an IBM feature, [section 6.11](#611-complex-data) | the same |

When its field is too narrow, a string is written left-justified and
truncated on the right, and a number is written right-justified and
truncated on the left. Every argument except those of P and R items can
be an expression, which is evaluated once, before the first item of the
statement is processed. In a GET, a field ends at the end of its line
(padded with blanks), and the next field starts on the next line.

An item, or a parenthesized list of items, can have an **iteration
factor**: `2 F(5,2)`, `(N) F(5,2)`, `2(F(7,2), E(8))`. A factor of 0 or
less skips the item. Data items are matched with format items in order,
and control items are executed as they are reached. When the end of the
format list is reached, it starts again from the beginning. The
statement ends after its last data item, and any format items after
that point are not used. A **FORMAT statement** holds a format list for
R items to name, in the same block:

```pli
HEAD: FORMAT (A(6), COLUMN(10), A);
      PUT SKIP EDIT('Name', 'Value') (R(HEAD));
```

### 10.7 STRING

`PUT STRING(v)` writes into a CHARACTER variable instead of a file,
starting at its beginning. The length of a VARYING variable becomes the
number of characters written; a fixed-length variable is padded with
blanks. v can be a `CHARACTER(*)` parameter, VARYING or not; a
pseudovariable (`SUBSTR(C, 3, 5)`) is not yet supported (`NOTIMPL`).
`GET STRING(e)` reads from a character expression. Both accept LIST and
EDIT; with EDIT, X is the only control item allowed. Going past the end
of the string, or reaching the end inside a quoted string, raises ERROR
with ONCODE `PLI$_ENDSTRING`. The last field of a GET can end at the end
of the string (the GSTR example in the 1983 manual):

```pli
STREXP = '1,2,3,4,5';
GET STRING(STREXP) LIST(A, B, C, D, E);
```

### 10.8 The terminal

A PUT to a print file on a terminal (SYSPRINT, or a file declared PRINT)
is written at the end of the PUT, with the line left open. A GET or READ
that follows therefore reads on the same line, and the Return that ends
the reply ends the line, so the next output starts on a new line. An
ordinary STREAM OUTPUT file writes a line only when the line ends (at
the next SKIP, or when the file is closed), so a prompt written to such
a file is not displayed until after the reply. A program that prompts
on a file of its own should declare that file PRINT. The GET option
`OPTIONS(PROMPT(s))` displays a prompt at the terminal. NO_ECHO,
NO_FILTER, PURGE_TYPE_AHEAD, and the PUT option CANCEL_CONTROL_O are
accepted, but the govax terminal does not yet act on them.

```pli
ON ENDFILE(SYSIN) BEGIN; PUT SKIP LIST('Total', TOTAL); STOP; END;
PUT LIST('Name?');
GET LIST(NAME);
DO WHILE ('1'B);
    GET SKIP LIST(N) OPTIONS(PROMPT('Number: '));
    TOTAL = TOTAL + N;
END;
```

### 10.9 Stream I/O errors

A GET field that cannot be converted raises ERROR with ONCODE
`PLI$_CNVERR`, and is reported with the file:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-I-CNVERR, conversion error
-PLI-I-CONVFILE, conversion error on file IN
-PLI-I-FILENAME, file name CNVGET.DAT
```

Other errors raise ERROR, reported with IOERROR, FILENAME, and the
cause:

- a PUT to an INPUT file (`NOTOUT`);
- a GET from an OUTPUT file (`NOTINPUT`);
- either one on a RECORD file (`NOTSTREAM`);
- PAGE, LINE, or TAB on a file that is not a print file (`NOTPRINT`);
- a SKIP count out of range (`INVSKIP`);
- a format list with no data item (`INVFORMAT`);
- an RMS failure on a record (`RMSR`, with the RMS message);
- I/O on a file from within a statement that is already transmitting to
  it, such as a function called by an item that writes to the same file
  (`RECURSIO`).

ONCODE returns the cause. An ERROR ON-unit can leave with GOTO; if it
ends normally, the program ends.

### 10.10 Data-directed input and output: GET DATA and PUT DATA

*This is a govax extension, from IBM PL/I ([section
19](#19-extensions-to-vax-11-pli)). VAX-11 PL/I has neither statement,
and a program that uses them compiles only on govax.*

In data-directed transmission, each value is transmitted with the name
of its variable, in the form of an assignment. PUT DATA writes the
assignments, and GET DATA reads them back, in any order, up to a
semicolon:

```pli
DECLARE I FIXED BINARY(31) INITIAL(22), C CHARACTER(6) VARYING
        INITIAL('it''s'), A(3) FIXED DECIMAL(3) INITIAL(3, 5, 4);
DECLARE 1 S, 2 X FIXED DECIMAL(2) INITIAL(2),
              2 T, 3 Y CHARACTER(2) INITIAL('ab');
PUT DATA(I, C);
PUT SKIP DATA(A, S);
```

These statements write the following to SYSPRINT:

```text
I=            22        C='it''s';
A(1)=     3     A(2)=     5     A(3)=     4     S.X=    2       S.T.Y='ab';
```

`GET FILE(IN) DATA(A, S)`, reading the following input:

```text
A(2)= 7  s.t.y = 'zz',
   A(3)=-1;
```

sets A(2), A(3), and S.T.Y, and leaves A(1) and S.X unchanged.

**The data list.** Each item names a variable, in any form that a
reference can take: a scalar, an array, or a structure, qualified or not
(`DATA(RETAIL)`, `DATA(PRICE.RETAIL)`, and `DATA(IN)` all include
`IN.PRICE.RETAIL`), but never through a pointer (`P->X`). An item in a
PUT can also be one element of an array of scalars, `A(I)`, which is
written with the value of I as its subscript, or a repetitive item,
`((A(I) DO I = 1 TO N))`. An item in a GET can be neither, because the
input specifies which elements it sets. Only computational values are
transmitted: arithmetic, CHARACTER, BIT, and PICTURE. A structure's
other members (a POINTER, for example) are omitted, and an item with no
computational values produces `%PLIG-E-DATATYPE`. A BASED variable is
accessed through its declared pointer, which must be a POINTER variable
that is not itself DEFINED. A DEFINED variable must be a character
string or picture defined on a whole variable, at a constant POSITION if
it has one.

**With no data list**, `GET DATA;` and `PUT DATA;` transmit every
variable that the statement can access and that a data list could
name. The variables of the outermost block come first, then those of
each nested block down to the statement's own block, each in the order
declared; a name redeclared in an inner block hides the outer one. A
READONLY variable is written but not read. A CONTROLLED variable is
skipped while it has no generation (and naming it in the input to a GET
raises NAME). A parameter of a procedure with ENTRY statements is
omitted, because the entry point that was used might not have that
parameter.

**What PUT DATA writes.** Each element is written as `name=value`. The
name is fully qualified, followed by the values of an element's
subscripts in parentheses (with the inherited subscripts of an array of
structures first: `R.V(2,1)`). The value is written as PUT LIST would
write it: a number with the blanks its conversion produces, a character
string always in apostrophes (in a print file too), a bit string as
`'101'B`, and a picture as its characters. Arrays are written in
row-major order, a structure member by member, and an array of
structures one structure at a time. Each assignment is one item, placed
as PUT LIST places its items (at the next tab stop in a print file, and
after one blank elsewhere). The last assignment is followed by the
statement's semicolon, which never appears alone at the start of a
line. A PUT DATA with nothing to write writes `;`.

**What GET DATA reads.** An assignment consists of a name, optionally
qualified (blanks can appear around the periods) and optionally followed
by subscripts after the complete name, each an integer with an optional
sign; an equals sign; and a value, which is a GET LIST field ([section
10.4](#104-get-list)): a quoted string, a bit string, or any text up to
a blank, a comma, or a semicolon. Names are matched without regard to
case and must be fully qualified. Assignments are separated by blanks
or commas, and line ends and empty lines count only as blanks, so an
assignment can be split across lines. The semicolon ends the statement.
The end of the input also ends the statement, once at least one name has
been read (ENDFILE is then raised at the next GET). ENDFILE is raised
only when the input ends before any name has been read. GET STRING reads
its string as one line of a file.

**The NAME condition.** An assignment that GET DATA cannot perform
raises NAME(*f*). The causes are a name that is not in the data list, a
name with the wrong number of subscripts, a subscript outside the bounds
of its dimension, a CONTROLLED variable with no generation, and text
that is not an assignment. The invalid assignment and its value are
skipped. In an `ON NAME(f)` ON-unit, `DATAFIELD()` returns its text,
ONFILE returns the file, and ONCODE returns `PLI$_NAME`. When the
ON-unit ends, the GET continues with the next assignment. If there is no
ON-unit, the main procedure's handler writes a warning and the GET
continues:

```text
%PLI-W-NAME, PL/I NAME condition
-PLI-I-FILENAME, file name IN
-PLI-I-ONSOURCE, the source string was Z= 'ABC'
```

A GET STRING has no file to name in a NAME condition, so an invalid
assignment raises ERROR, with ONCODE `PLI$_NAME` and with DATAFIELD
returning its text.

```pli
DECLARE PLI$_NAME GLOBALREF FIXED BINARY(31) VALUE;
ON NAME(IN) PUT SKIP LIST('ignored:', DATAFIELD());
GET FILE(IN) DATA(B, A, C, D);    /* A= 2.5, B= .0047, D= 125, Z= 'ABC'; */
```

## 11. Record input and output, and files

A **record file** is read and written one record at a time with READ,
WRITE, REWRITE, and DELETE. Each record contains the bytes of one
variable, transmitted without conversion (chapter 18 of *Programming in
VAX-11 PL/I*, and chapters 5 to 13 of the User's Guide). The records can
be stored in order (a **sequential** file), in numbered cells (a
**relative** file), or located by keys in the record (an **indexed**
file); these are the three RMS file organizations. This section covers
the statements, keys, the KEY condition, the ENVIRONMENT options,
sharing, and the file-handling built-in subroutines.

### 11.1 An example

`PARTFILE.PLI` creates a relative file, changes a record in it by
record number, attempts to read a record that does not exist, and lists
the file in order:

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

The file is `PARTS.DAT`, named after the file constant. A KEYED file
opened for OUTPUT is created as a relative file, and KEYFROM places each
record in the cell whose number it specifies. The READ of cell 5, which
is empty, raises the KEY condition; when its ON-unit ends normally, the
program continues after the READ. When a relative file is read in
order, its empty cells are skipped, and KEYTO returns the number of each
record.

### 11.2 Record files

A file is a record file when it is declared or opened with RECORD, or
with an attribute that implies RECORD: KEYED, SEQUENTIAL, DIRECT, or
UPDATE ([section 10.2](#102-open-and-close)). Its **access** is
SEQUENTIAL (in order, the default), DIRECT (by key; DIRECT implies
KEYED), or KEYED SEQUENTIAL (both). Its **direction** is INPUT, OUTPUT,
or UPDATE (both read and written). Table 18-1 of the 1983 manual
specifies what each combination allows:

| Attributes | Statements |
|---|---|
| SEQUENTIAL INPUT | READ, in order |
| SEQUENTIAL OUTPUT | WRITE, at the end |
| SEQUENTIAL UPDATE | READ; REWRITE the record just read (in a sequential file, at its original length); DELETE it (relative and indexed files) |
| DIRECT INPUT | READ by key |
| DIRECT OUTPUT, KEYED SEQUENTIAL OUTPUT | WRITE by key |
| DIRECT UPDATE | READ, WRITE, REWRITE, and DELETE by key |
| KEYED SEQUENTIAL INPUT | READ by key or in order |
| KEYED SEQUENTIAL UPDATE | any |

**Opening.** OPEN merges its attributes with those of the declaration,
as for a stream file. INPUT and UPDATE open an existing file. OUTPUT
creates a new file (a new version), unless ENVIRONMENT specifies
otherwise (APPEND, SUPERSEDE). A new file is created as follows:

- With ENVIRONMENT options, as the options specify (section 11.7).
- Otherwise, if the file is KEYED, as a **relative** file with records
  of up to 480 bytes.
- Otherwise, as a **sequential** file of variable-length records of up
  to 510 bytes, with carriage-return carriage control, so that TYPE
  displays one record per line.

OPEN cannot create an indexed file, because its keys must be described
and PL/I has no way to describe them. Create the file with CREATE/FDL,
or with a program in another language, and open it for INPUT or UPDATE.
The organization, record format, and keys of an existing file are those
that RMS records, and are read when the file is opened. A KEYED open of
a sequential file of variable-length records, which has no keys, raises
UNDEFINEDFILE with `PLI$_INVFORGKEY`.

**Implicit opening.** A READ, WRITE, REWRITE, or DELETE on a file that
is not open opens it, adding RECORD and the attributes that the
statement implies: INPUT for READ; OUTPUT and SEQUENTIAL for WRITE;
UPDATE for REWRITE and DELETE; and KEYED for a statement with KEY or
KEYFROM. An attribute is added only if the declaration has no attribute
of the same kind, so a WRITE on a file declared UPDATE opens it for
UPDATE, and a file declared DIRECT remains DIRECT.

### 11.3 READ, WRITE, REWRITE, and DELETE

```pli
READ FILE(f) INTO(v) [KEY(e) | KEYTO(k)] [OPTIONS(...)];
READ FILE(f) SET(p) [KEY(e) | KEYTO(k)] [OPTIONS(...)];
WRITE FILE(f) FROM(v) [KEYFROM(e)] [OPTIONS(...)];
REWRITE FILE(f) [FROM(v) [KEY(e)]] [OPTIONS(...)];
DELETE FILE(f) [KEY(e)] [OPTIONS(...)];
```

An open record file has a **next record**, which a sequential READ
reads, and a **current record**, on which REWRITE and DELETE without KEY
operate. A READ makes the record it reads the current record and the
following record the next record. A keyed WRITE, REWRITE, or DELETE of a
record makes the following record the next record (DELETE leaves no
current record). At the end of the file, a sequential READ raises the
ENDFILE condition.

**INTO and FROM.** The variable must be a scalar, array, or structure
with storage of its own: it must be connected, and it cannot be an
unaligned bit string. A scalar CHARACTER VARYING variable is transmitted
as its string: READ sets its length to the length of the record, and
WRITE writes its current value. Any other variable is transmitted as
the bytes of its storage: READ copies the record into it, and WRITE
writes all of it. A record that does not fit the variable, or a variable
that does not fit the file's record size, raises ERROR (`PLI$_RECORD`).
The bytes that fit are transferred, and if an ERROR ON-unit ends
normally, the program continues after the statement.

**SET** reads the record into a buffer that belongs to the file and
sets the pointer to the buffer, so that a BASED variable can access the
record in place. The buffer remains valid until the next statement on
the file. A REWRITE without FROM writes the buffer back, so a record can
be read with SET, changed in place, and rewritten:

```pli
READ FILE(F) SET(P);
P->COUNT = P->COUNT + 1;
REWRITE FILE(F);
```

**REWRITE** with FROM writes the variable as the current record or,
with KEY, as the record that the key identifies. A record in a
sequential file keeps its length. REWRITE and DELETE on a DIRECT file
require KEY (`PLI$_NOKEY`); on a SEQUENTIAL file, they operate on the
current record without a key. **DELETE** works on relative and indexed
files. Records in a sequential file cannot be deleted (the RMS status is
`RMS$_IOP`).

### 11.4 Keys

**The key of a relative file** is the record number, starting from 1:
the value of KEY or KEYFROM converted to FIXED BINARY(31) (with any
fraction discarded, and a string read as a number). The same applies to
a sequential file whose records all have the same length (a file
created with `ENV(FIXED_LENGTH_RECORDS)`). Its records can be read and
rewritten by number but cannot be deleted.

**The key of an indexed file** is a field in the record, or several
fields (a segmented key). The file has a primary key, index 0, and can
have alternate keys, numbered 1, 2, and so on. The value of KEY is
converted to the type of the key, and the record's key is converted to
the type of the KEYTO variable:

| The key's type (FDL) | As PL/I sees it |
|---|---|
| STRING *n* | CHARACTER(*n*): the value of KEY is assigned, padded with blanks or truncated |
| INT2, INT4 | FIXED BINARY(15), FIXED BINARY(31); a value out of range raises KEY |
| BIN2, BIN4 | FIXED BINARY(15), (31), unsigned |
| DECIMAL *n* | FIXED DECIMAL(2*n*−1) |

A file with a key of any other type (8-byte or collated keys) raises
UNDEFINEDFILE with `PLI$_INVDATYP`. A segmented string key consists of
the characters of its segments in order, and the string given in KEY is
laid over the segments in the same way.

**The current index.** Sequential READs follow the file's current
index, which is initially the primary index, or the index that the
ENVIRONMENT option `INDEX_NUMBER(n)` specifies. The statement option
`OPTIONS(INDEX_NUMBER(n))` (with KEY) reads by index *n* and makes it
the current index for subsequent statements. A WRITE makes the primary
index current again. So the following statements read the first state
with a given bird, then the remaining states in the order of the bird
index:

```pli
READ FILE(STATE_FILE) INTO(STATE) KEY('mockingbird') OPTIONS(INDEX_NUMBER(2));
READ FILE(STATE_FILE) INTO(STATE);      /* the next by bird */
```

**KEYFROM on WRITE** to an indexed file specifies the value of the
primary key: PL/I places it in the record's key field before writing
(the FROM variable is not changed). WRITE to a KEYED file requires
KEYFROM (`PLI$_NOKEY`), and KEYFROM on a file that is not KEYED raises
`PLI$_NOTKEYD`.

**OPTIONS** on a keyed statement:

| Option | Statements | Effect |
|---|---|---|
| `MATCH_GREATER` | READ, REWRITE, DELETE with KEY | selects the first record whose key is greater than the value of KEY |
| `MATCH_GREATER_EQUAL` | the same | selects the first record whose key is equal or greater |
| `INDEX_NUMBER(n)` | the same | uses index *n*, which becomes current |
| `FAST_DELETE` | DELETE | does not update the alternate indexes of an indexed file now (see the RMS FDL documentation) |

The MATCH options apply only to the statement on which they appear. A
duplicate key in an index that allows no duplicates, and a REWRITE that
changes a key that cannot change, raise KEY (with the RMS status
`RMS$_DUP` or `RMS$_CHG`).

### 11.5 The KEY condition

`KEY(file)` occurs when the key of a keyed statement is invalid:

- no such record exists (`RMS$_RNF`);
- a WRITE specifies a record that already exists (`RMS$_REX` in a
  relative file, `RMS$_DUP` in an indexed file);
- a record number exceeds the file's maximum (`RMS$_MRN`) or the end of
  a fixed-length sequential file (`RMS$_EOF`);
- a key cannot be converted (`RMS$_KEY`);
- a key was changed (`RMS$_CHG`).

In the ON-unit, ONCODE returns the RMS status, and ONKEY returns the key
as characters (a number without its leading blanks). When the ON-unit
ends normally, the program continues after the statement, which had no
effect. A FILE VARIABLE can name the file in ON, REVERT, and SIGNAL; the
file is the one that the variable holds when the statement executes.

If there is no ON-unit for KEY, the ERROR condition is raised; if there
is no ON-unit for ERROR either, the program ends with both conditions
and the file:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-F-KEY, PL/I KEY condition, file K
%PLI-F-KEY, PL/I KEY condition, file K
-PLI-I-FILENAME, file name KEYERR.DAT
-RMS-E-RNF, record not found
```

### 11.6 Record IDs, fixed control, and block I/O

**Record IDs.** A file opened with `ENV(RECORD_ID_ACCESS)` can locate a
record again by its RMS record file address.
`OPTIONS(RECORD_ID_TO(r))` on a READ, WRITE, or REWRITE stores the
record's address, and `OPTIONS(RECORD_ID(r))` on a READ, REWRITE, or
DELETE locates the record at that address. `r` is a
`(2) FIXED BINARY(31)` array containing the block number and the byte
offset. RECORD_ID and KEY cannot be used together; on an indexed file,
RECORD_ID makes the primary index current. Without RECORD_ID_ACCESS,
either option raises ERROR (`PLI$_RECID`).

**Fixed control.** A file created with `ENV(FIXED_CONTROL_SIZE(n))` has
variable-length records preceded by *n* bytes of control information
(the RMS VFC format). `OPTIONS(FIXED_CONTROL_FROM(v))` on a WRITE or
REWRITE writes the *n* bytes of `v` as the control information (zeros if
the option is omitted). `OPTIONS(FIXED_CONTROL_TO(v))` on a READ stores
them in `v`. `PRINTER_FORMAT` makes the control information VMS
print-file carriage control (2 bytes), which TYPE then follows.

**SCALARVARYING.** In a file with `ENV(SCALARVARYING)`, a CHARACTER
VARYING variable is transmitted as its whole storage, length word first,
in both directions, so records store strings with their lengths.

**Block I/O.** A file with `ENV(BLOCK_IO)` is read and written one disk
block (512 bytes) at a time. READ reads the next block, WRITE writes the
bytes of the variable as blocks, REWRITE writes the last block read
again, and SPACEBLOCK (section 11.9) moves forward or backward. Each
block is a record. The last block of a file contains only the bytes
before the end of the file, so a READ of a 20-byte file into a
`CHARACTER(512)` variable raises ERROR, as for any record of the wrong
size, while a `CHARACTER(512) VARYING` variable receives the 20 bytes.

### 11.7 ENVIRONMENT

The ENVIRONMENT options describe a file to RMS: how to create it, how to
open it, and what to do when it is closed. They are written in the
file's declaration, in its OPEN statement, or (for the close options) in
its CLOSE statement:

```pli
DECLARE LOG FILE RECORD OUTPUT ENV(FIXED_LENGTH_RECORDS,
    MAXIMUM_RECORD_SIZE(80), OWNER_PROTECTION('RWED'), WORLD_PROTECTION(''));
OPEN FILE(IX) TITLE('PARTS.IDX') ENV(INDEX_NUMBER(1), SHARED_READ);
CLOSE FILE(LOG) ENV(BATCH, DELETE);
```

An option without a value is enabled (`APPEND` is equivalent to
`APPEND('1'B)`). The values in a declaration must be constants, or whole
STATIC or EXTERNAL variables, which are read when the file is opened.
The values in an OPEN or CLOSE can be any expression, except that the
value of a Boolean option must be a constant. An option that returns a
value (`FILE_ID_TO`, `FIXED_CONTROL_SIZE_TO`) or specifies a date names
a variable. The compiler checks each option list and reports an unknown
option (`ENVOPTION`), an option given twice (`ENVTWICE`), an option that
CLOSE does not accept (`ENVCLOSE`), a constant out of range
(`ENVRANGE`), a protection value that contains letters other than R, W,
E, and D (`ENVPROT`), and conflicting options (`ENVCONFLICT`).

When the file is opened, the options of the declaration and of the OPEN
statement are merged. An option given in both with different values, a
value out of range, conflicting options, and an option that the file's
attributes exclude all raise UNDEFINEDFILE, with ONCODE indicating the
cause (`PLI$_CONENVOPT`, `PLI$_INVMAXREC`, `PLI$_CONBLOKIO`, ...).
Options for creating a file are ignored when an existing file is
opened, and options that only a record file uses are ignored on a stream
file.

| Option | Use | Effect |
|---|---|---|
| `APPEND` | create, open | OUTPUT adds records at the end of an existing file (creating it if it does not exist) |
| `BATCH` | create, open, close | at CLOSE, the file is submitted to SYS$BATCH as a command procedure |
| `BLOCK_BOUNDARY_FORMAT` | create | records do not cross block boundaries |
| `BLOCK_IO` | create, open | block I/O (section 11.6) |
| `BLOCK_SIZE(n)` | create | the block size of a file on a magnetic tape, rounded up to an even number and at least 20 (the mount's block size by default); a block must hold the longest record, or the create fails; ignored on a disk |
| `BUCKET_SIZE(n)` | create | the bucket size of a relative or indexed file, 0 to 32 blocks |
| `CARRIAGE_RETURN_FORMAT` | create | carriage-return carriage control (enabled by default) |
| `CONTIGUOUS`, `CONTIGUOUS_BEST_TRY` | create | the file's blocks are contiguous, or as nearly contiguous as possible |
| `CREATION_DATE(v)`, `EXPIRATION_DATE(v)` | create | the dates, from a BIT(64) ALIGNED variable holding a VMS time |
| `CURRENT_POSITION` | create, open | on a magnetic tape, the file is created where the tape is, not after the last file, and the files after it are lost |
| `DEFAULT_FILE_NAME(s)` | create, open | the default file specification ([section 10.1](#101-files)) |
| `DEFERRED_WRITE` | create, open | accepted; the govax RMS writes immediately |
| `DELETE` | create, open, close | the file is deleted when it is closed |
| `EXTENSION_SIZE(n)` | create, open | the number of blocks RMS adds when the file grows |
| `FILE_ID(v)`, `FILE_ID_TO(v)` | open; create, open | opens the file by a file identifier from a `(6) FIXED BINARY(31)` array, or stores the file's identifier there |
| `FILE_SIZE(n)` | create | the number of blocks initially allocated |
| `FIXED_CONTROL_SIZE(n)`, `FIXED_CONTROL_SIZE_TO(v)` | create; open | fixed control (section 11.6), 0 to 255 bytes; or stores the file's fixed-control size |
| `FIXED_LENGTH_RECORDS` | create | every record has the maximum record size |
| `IGNORE_LINE_MARKS` | create, open | the lines of a stream file run together (section 10) |
| `INDEX_NUMBER(n)` | create, open | the initial current index |
| `INDEXED` | create, open | the file must be indexed (creating one raises UNDEFINEDFILE, `PLI$_CREINDEX`) |
| `INITIAL_FILL` | open | the RMS load option for writing records in key order |
| `MAXIMUM_RECORD_NUMBER(n)` | create | the largest record number in a relative file |
| `MAXIMUM_RECORD_SIZE(n)` | create | the longest record: 510 by default, 512 for fixed-length records, 480 in a relative file |
| `MULTIBLOCK_COUNT(n)`, `MULTIBUFFER_COUNT(n)` | create, open | RMS buffering; accepted |
| `NO_SHARE`, `SHARED_READ`, `SHARED_WRITE` | create, open | sharing (section 11.8) |
| `OWNER_GROUP(n)`, `OWNER_MEMBER(n)` | create | the file's owner UIC, each 0 to 255 |
| `SYSTEM_PROTECTION(s)`, `OWNER_PROTECTION(s)`, `GROUP_PROTECTION(s)`, `WORLD_PROTECTION(s)` | create | the file's protection, each a combination of R, W, E, and D; categories not given have no access |
| `PRINTER_FORMAT` | create | print-file carriage control in 2 bytes of fixed control |
| `READ_AHEAD`, `READ_CHECK`, `WRITE_BEHIND`, `WRITE_CHECK` | create, open | accepted |
| `RECORD_ID_ACCESS` | create, open | record IDs (section 11.6) |
| `RETRIEVAL_POINTERS(n)` | create, open | −1 to 127; accepted |
| `REWIND_ON_CLOSE` | create, open, close | on a magnetic tape, the volume is rewound when the file is closed |
| `REWIND_ON_OPEN` | create, open | on a magnetic tape, the tape is rewound before the file is created, so that the file is the first on the volume and every file after it is lost |
| `SCALARVARYING` | create, open | section 11.6 |
| `SPOOL` | create, open, close | the file is printed on SYS$PRINT when it is closed |
| `SUPERSEDE` | create | OUTPUT replaces the version named |
| `TEMPORARY` | create | the file has no directory entry; store its FILE_ID_TO value to open it again with FILE_ID |
| `TRUNCATE` | create, open, close | at CLOSE, the file is truncated after the last record written |

DELETE and SPOOL, once enabled, remain enabled, regardless of the CLOSE
options. Of the rules that govern combinations of options, these are the
ones a program is most likely to encounter: INDEXED, FIXED_CONTROL_SIZE,
and PRINTER_FORMAT cannot be combined with BLOCK_IO; PRINTER_FORMAT
cannot be combined with CARRIAGE_RETURN_FORMAT or FIXED_LENGTH_RECORDS;
APPEND cannot be combined with SUPERSEDE; NO_SHARE cannot be combined
with either sharing option; and neither FILE_ID nor TEMPORARY can be
combined with TITLE.

### 11.8 Sharing and record locks

Without sharing options, a file opened for INPUT allows other programs
to read it (`SHARED_READ`), and a file opened for OUTPUT or UPDATE
allows no other access (`NO_SHARE`). `SHARED_WRITE` allows other
programs to read and write the file as well. An open that the sharing
options of the file's other users refuse raises UNDEFINEDFILE with
ONCODE `RMS$_FLK`.

In a file that more than one program has opened for writing, a READ
locks the record it reads until the program's next statement on the
file, a REWIND, or a CLOSE. A WRITE, REWRITE, or DELETE locks its record
for the duration of the statement. A statement that reaches a record
that another program has locked does not wait: it raises ERROR, with
ONCODE `RMS$_RLK`, so that the program can try again:

```pli
DECLARE RMS$_RLK GLOBALREF FIXED BINARY(31) VALUE;
ON ERROR BEGIN;
    IF ONCODE() = RMS$_RLK THEN GOTO TRY_AGAIN;
END;
```

Files are shared with programs in other languages without any special
handling. A PL/I structure of FIXED BINARY(31) and CHARACTER(8) members
corresponds to a FORTRAN record of an INTEGER and a CHARACTER*8, and
each language can read the other's indexed and relative files.

### 11.9 The file-handling built-in subroutines

| CALL | Effect |
|---|---|
| `DISPLAY(f, s)` | fills the structure `s` (a PLI_FILE_DISPLAY) with information about the file, opening the file first if it is not open |
| `EXTEND(f, n)` | extends the file by *n* blocks (0: its extension size); opens it for OUTPUT if it is not open |
| `FLUSH(f)` | writes the data that RMS holds for the file to the disk |
| `NEXT_VOLUME(f)` | goes on with the file on the next volume of a tape volume set, which RMS asks the operator to load; a file being written ends its volume. In the file's last section, it raises ERROR with ONCODE `RMS$_EOF`; for a file not on a tape, with `RMS$_IOP` |
| `REWIND(f)` | returns to the first record of the file (for an indexed file, the first in the current index) and clears the current record; a stream file starts over and can be read again after its ENDFILE |
| `SPACEBLOCK(f, n)` | moves a BLOCK_IO file *n* blocks forward (backward if n is negative); opens a file that is not open with BLOCK_IO; a file that is open without BLOCK_IO raises ERROR, `PLI$_CONBLOKIO` |

**The DISPLAY structure** is PLI_FILE_DISPLAY, from the module of that
name, which `%INCLUDE` finds among the modules built into govax:

```pli
%INCLUDE PLI_FILE_DISPLAY;
DECLARE P POINTER;
ALLOCATE PLI_FILE_DISPLAY SET(P);
CALL DISPLAY(IX, P->PLI_FILE_DISPLAY);
PUT SKIP LIST(P->FILE_ORGANIZATION, P->NUMBER_OF_KEYS, P->EXPANDED_TITLE);
```

Its members are those of Tables 16-6 to 16-8 of the 1983 manual. First
come a member named for each ENVIRONMENT option (holding its value, or
its default), the dates (BIT(64) ALIGNED), FILE_ID, and the protections
as letters (CHARACTER(4) VARYING). Next come the file's attributes as
bits (INPUT, KEYED, PRINT, ...), its positions (LINE_NUMBER,
PAGE_NUMBER, COLUMN_NUMBER), LINESIZE, PAGESIZE, EXPANDED_TITLE (the
file's full specification), FILE_ORGANIZATION (`SEQ`, `REL`, or `IDX`),
and NUMBER_OF_KEYS. Last come DEVICE and SPOOLING_DEVICE, and the
device's characteristics as bits (FOD, DIR, RND, TRM, ...). Every bit is
BIT(1) ALIGNED. The order of the members and the size of the structure
(363 bytes) were defined for govax.

### 11.10 Record I/O errors

A statement that the file does not allow raises ERROR, reported with
IOERROR, the file's name and specification, and the cause, which ONCODE
returns:

| Cause | When |
|---|---|
| `PLI$_NOTREC` | a record statement on a stream file |
| `PLI$_READOUT`, `PLI$_WRITEIN` | READ on an OUTPUT file, WRITE on an INPUT file |
| `PLI$_NOTUPDATE` | REWRITE or DELETE on a file not opened for UPDATE |
| `PLI$_NOTKEYD` | KEY, KEYFROM, or KEYTO on a file that is not KEYED |
| `PLI$_NOTSQL` | KEYTO on a file that is not SEQUENTIAL |
| `PLI$_NOKEY` | a statement on a DIRECT file without KEY, or a KEYED WRITE without KEYFROM |
| `PLI$_NOFROM` | REWRITE without FROM when no READ SET preceded it |
| `PLI$_NOCURREC` | REWRITE or DELETE without KEY when there is no current record |
| `PLI$_NOTINDEXED`, `PLI$_INVINDNUM` | INDEX_NUMBER or FAST_DELETE on a file that is not indexed; an index that the file does not have |
| `PLI$_RECID` | a record ID without RECORD_ID_ACCESS |
| `PLI$_RECORD` | a record and a variable of different sizes |
| `PLI$_RMSR` | any other RMS failure; ONCODE is the RMS status, and the message is the RMS message |

The compiler reports the errors it can detect: READ without INTO or SET
(`RECORDNEEDS`), INTO with SET or KEY with KEYTO (`RECORDCOMBO`), a
target that is not a variable with storage of its own (`RECORDTARGET`),
a record statement on a file declared STREAM or PRINT
(`RECORDSTREAM`), a statement that the declared attributes of the file
exclude (`RECORDACCESS`), and an option that a statement does not accept
(`BADOPTION`).

## 12. Calling VMS from PL/I

A PL/I program calls the VMS system services and run-time library
routines as it calls any procedure written in another language (section
7.9), using declarations from modules that govax provides. A program can
also give VMS procedures of its own to call back: AST routines,
condition handlers, and exit handlers.

### 12.1 The govax definition modules

`%INCLUDE name;` (section 4.2) searches the modules built into govax
last, after any libraries of your own. These modules are in the text
library `SYS$LIBRARY:PLIGSYSDEF.TLB`; `LIBRARY/LIST` lists them, and
`LIBRARY/EXTRACT` copies them out
(`LIBRARY/EXTRACT=SYS$QIO/OUTPUT=QIO.TXT SYS$LIBRARY:PLIGSYSDEF/TEXT`).
There are three kinds of module:

- **Constants**: one module for each family of VMS values: `$SSDEF`
  (the `SS$_` status codes), `$RMSDEF`, `$IODEF` (the `IO$_` function
  codes and `IO$M_` modifiers), `$JPIDEF`, `$DVIDEF`, `$SYIDEF`,
  `$LNMDEF`, `$PSLDEF`, `$PRVDEF`, `$SECDEF`, `$LIBDEF`, `$MNTDEF` and
  `$DMTDEF` (`$MOUNT`'s items and flags, `$DISMOU`'s flags), ..., and
  `$PLIDEF`, the PL/I condition values. Each name is defined by a
  `%REPLACE` as a constant, so it can be used wherever only a constant is
  allowed, including in the INITIAL attribute of a STATIC variable:

  ```pli
  %INCLUDE $JPIDEF;
  DECLARE CODES(2) FIXED BINARY(15) STATIC INITIAL(JPI$_BUFIO, JPI$_CPUTIM);
  ```

  A program that includes a module cannot also declare one of the
  module's names (as `GLOBALREF`, for example), because the name in the
  declaration would be replaced by a number. Use one method or the
  other. `DECLARE SS$_WASSET GLOBALREF FIXED BINARY(31) VALUE;` works
  without any module; LINK supplies the value.
- **Structures**: `$STSDEF` declares a status value, `STS$VALUE`, and
  its fields (`STS$SUCCESS`, the low bit; `STS$SEVERITY`, `STS$MSG_NO`,
  `STS$FAC_NO`, `STS$INHIB_MSG`, ...), and `$CHFDEF` declares the
  arguments of a condition handler as based structures (section 9.9).
- **Entries**: one module for each system service (`SYS$ASSIGN` for
  `$ASSIGN`) and for each LIB$ routine (`LIB$GET_INPUT`), each of which
  declares that routine.

### 12.2 System services

```pli
%INCLUDE SYS$ASCTIM;
%INCLUDE $STSDEF;
DECLARE TEXT CHARACTER(23);
STS$VALUE = SYS$ASCTIM(, TEXT, , );
IF ^STS$SUCCESS THEN RETURN(STS$VALUE);
```

The module for a service declares it as an external entry that returns
FIXED BINARY(31), its condition value. There is a parameter descriptor
for each argument, with a comment that gives the argument's name as the
VMS documentation gives it, in brackets if the argument is optional:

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

The descriptors follow Tables B-1 and B-2 of the 1983 manual:

- an input number, an event flag, a channel, or an access mode:
  `FIXED BINARY(31) VALUE`;
- a bit mask: `BIT(32) ALIGNED VALUE`;
- a name or any other character string: `CHARACTER(*)`;
- a returned length or channel: `FIXED BINARY(15)`;
- a time or a quadword mask: `BIT(64) ALIGNED`;
- an AST routine: `ENTRY VALUE`;
- an AST parameter: `ANY VALUE`;
- an address range: `(2) FIXED BINARY(31)`;
- an item list, an I/O status block, or any other buffer: `ANY`.

`SYS$QIO` and `SYS$QIOW` have six descriptors; the last, `ANY VALUE`
(the descriptor for the AST parameter), is used for P1 to P6, so
`ADDR(BUFFER), LENGTH(BUFFER)` are passed as values. The fourth
descriptor of `SYS$FAO`, `ANY VALUE`, accepts the arguments of its
directives. The module for a service also includes the modules that
define the codes its arguments accept: `SYS$GETJPI` includes `$JPIDEF`;
`SYS$CREPRC` includes `$PQLDEF` and `$PRVDEF`; `SYS$SETPRV` includes
`$PRVDEF`; `SYS$CRMPSC`, `SYS$MGBLSC`, and `SYS$DGBLSC` include
`$SECDEF`; and `SYS$SNDOPR` includes `$OPCDEF`.

A service with optional arguments is declared `OPTIONS(VARIABLE)`. To
omit an argument, leave it empty between commas, and a zero is passed in
its place (section 7.9), as in `SYS$TRNLOG(NAME, LEN, RESULT,,,,)`. The
argument list must still contain all of its commas; with too few
arguments, the service returns `SS$_INSFARG`. A service with no optional
arguments (`SYS$BINTIM`, `SYS$WAITFR`) is not declared
`OPTIONS(VARIABLE)`, and a call with too few arguments is an error
during compilation. The RMS services, `SYS$OPEN`, `SYS$GET`, and the
rest, accept a FAB or RAB (`ANY`) and the error and success routines
(`ENTRY VALUE`).

### 12.3 Run-time library routines

`%INCLUDE LIB$GET_INPUT;` declares that routine, and there is a
corresponding module for every LIB$ routine in the govax LIBRTL. Each
routine is declared as a function that returns its condition value as
FIXED BINARY(31). Most arguments are passed by reference (a constant is
passed as a dummy argument), and optional arguments are omitted as they
are for a system service:

```pli
%INCLUDE LIB$GET_INPUT;
%INCLUDE LIB$PUT_OUTPUT;
DECLARE LINE CHARACTER(80), LEN FIXED BINARY(15), S FIXED BINARY(31);
S = LIB$GET_INPUT(LINE, 'Name: ', LEN);
S = LIB$PUT_OUTPUT('Hello, ' || SUBSTR(LINE, 1, LEN));
```

A routine that returns no value, such as `LIB$SIGNAL` or `LIB$STOP`, is
a subroutine and is invoked with CALL: `CALL LIB$SIGNAL(SS$_ABORT);`.

A program can define conditions of its own, each with a message that
the system displays in the same form as its own messages. The Message
utility, the `MESSAGE` command, compiles a message source file into an
object module, which defines a global symbol for each message and holds
the text. The [MESSAGE](USERS-GUIDE.md#message) section of the user's
guide describes the source language and the command. Its example,
`WIDGET.MSG`, defines `WIDGET_SHIPPED` and `WIDGET_BADCOUNT`, each with
one `$FAO` argument.

A message symbol is a global symbol whose value is the status value, so
declare it GLOBALREF VALUE. The arguments that follow the status value
in a call of `LIB$SIGNAL` or `LIB$STOP` are the number of `$FAO`
arguments and the arguments themselves, which the text of the message
formats:

```pli
ORDERP: PROCEDURE OPTIONS(MAIN);
    /* Report two widget conditions.  The message symbols are global
       symbols that the message object module defines. */
    %INCLUDE LIB$SIGNAL;
    DECLARE WIDGET_SHIPPED GLOBALREF FIXED BINARY(31) VALUE;
    DECLARE WIDGET_BADCOUNT GLOBALREF FIXED BINARY(31) VALUE;

    CALL LIB$SIGNAL(WIDGET_SHIPPED, 1, 3);
    CALL LIB$SIGNAL(WIDGET_BADCOUNT, 1, -5);
END ORDERP;
```

Link the program with the message object module:

```text
$ MESSAGE WIDGET
$ PLI ORDERP
$ LINK ORDERP,WIDGET
$ RUN ORDERP
%PLI-I-ERROR, PL/I ERROR condition
-PLI-W-VAXCOND, PL/I VAXCONDITION condition, value 0801801B
%WIDGET-I-SHIPPED, 3 widgets shipped
%PLI-E-ERROR, PL/I ERROR condition
-PLI-W-VAXCOND, PL/I VAXCONDITION condition, value 08018012
%WIDGET-E-BADCOUNT, the count -5 is not valid
%TRACE-E-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

ORDERP          ORDERP                             14      00000035  00000235
```

Neither condition is severe, so the program continues after each one.
The default handling of the main procedure reports each condition as
the ERROR condition, with the message of the condition after it
([section 9.6](#96-unhandled-conditions-the-main-procedures-default)). An ON-unit for the value
handles the condition instead: `ON VAXCONDITION(WIDGET_BADCOUNT) ...`.

govax's host file routines, HFSRTL's `HFS$` routines, which open, read,
and write the host's files, are declared in the same way:
`%INCLUDE HFS$OPEN;` declares that routine, and `%INCLUDE $HFSDEF;`
declares their constants (`HFS$K_READ`, `HFS$M_HOST`, ...) and
conditions. The user's manual describes the routines and has an
example. A program that calls them runs only on govax.

The routines of JSONRTL, the govax JSON library, which parse a JSON
text and return the values of the parsed document, are also declared in
this way: `%INCLUDE JSON$PARSE;` declares that routine, and
`%INCLUDE $JSONDEF;` declares the type codes (`JSON$K_STRING`, ...) and
the conditions (`JSON$_SYNTAX`, ...). A string that a routine returns is
declared `CHARACTER(*) VARYING`, so pass a VARYING variable for it.
[The JSON library](JSON-LIBRARY.md) describes the routines and has PL/I
examples.
`LIB$ESTABLISH` and `LIB$REVERT` return the previous handler as a
POINTER. An argument that is an address (such as the one `LIB$GET_VM`
returns) is a POINTER, and an F_floating argument (such as the seconds
for `LIB$WAIT`) is FLOAT BINARY(24).

### 12.4 Procedures that VMS calls

**AST routines.** A PL/I procedure passed to `SYS$DCLAST`, `SYS$SETIMR`,
`SYS$QIO`, or another service as an AST routine is called with the AST
parameter as its first argument, passed by value. A PL/I parameter is
passed by reference, so pass `ADDR(X)` as the AST parameter, and the
procedure's parameter is then X:

```pli
S = SYS$DCLAST(BUMP, ADDR(COUNT), );
...
BUMP: PROCEDURE(N);
    DECLARE N FIXED BINARY(31);
    N = N + 10;                     /* COUNT is 10 more */
END BUMP;
```

An AST routine must be an external procedure, or an internal procedure
that uses nothing from the blocks around it (section 7.9). A condition
that it signals is handled by the ON-units of the program it
interrupted, at AST level, as in the CTRL/C example in the User's Guide.
An ON-unit that leaves such a condition with a GOTO unwinds out of the
AST, which ends the AST; the next AST is delivered as soon as it is due,
as on VMS. An AST routine that performs stream I/O on a file that the
interrupted program is in the middle of using fails with a recursive
I/O error (`%PLI-I-RECURSIO`), as any I/O within I/O does.

**Exit handlers.** `SYS$DCLEXH` accepts an exit handler control block
whose second longword is the address of the routine. A PL/I ENTRY value
is two longwords, the address of the routine and a frame, so the
address is the first longword:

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

VMS runs exit handlers in the reverse order of their declaration, so an
exit handler declared after the program's first I/O runs before the
PLIGRTL exit handler closes the program's files, and any output that it
PUTs is written.

**Condition handlers** established with LIB$ESTABLISH are described in
section 9.9.

### 12.5 Working with FORTRAN and MACRO

Section 7.9 describes calls in each direction, and callbacks. Section
8.7 describes EXTERNAL data shared with FORTRAN COMMON blocks and MACRO
program sections. Section 7.6 describes parameters with `*` extents,
which accept FORTRAN arrays passed by `%DESCR` (stored by columns, with
`M(I,J)` still referring to the FORTRAN element `A(I,J)`) and
descriptors built in MACRO, and explains how to pass a PL/I array to
FORTRAN by reference:

```pli
FTNARRAY: PROCEDURE(X);
DECLARE SUM ENTRY (ANY, FIXED BINARY(31)) RETURNS (FLOAT);
DECLARE (S, X(*)) FLOAT;
S = SUM(X, DIM(X,1));               /* FORTRAN's SUM, by reference */
END FTNARRAY;
```

The FORTRAN run-time library on govax is FTNRTL, whose entry points are
named `FTN$` instead of the `FOR$` names of the VMS library FORRTL.
Where a VMS manual names a FORRTL routine, the govax routine has the same
name with the `FTN$` prefix, the same arguments, and the same results.
The `FOR$SECNDS` routine in the User's Guide is `FTN$SECNDS` on govax.
The FORTRAN system routines that a PL/I program is most likely to call
are:

| VMS FORRTL | govax FTNRTL | Function |
|---|---|---|
| `FOR$SECNDS(x)` | `FTN$SECNDS(x)` | seconds since midnight minus x, a REAL*4 (FLOAT BINARY(24)) value |
| `FOR$DATE(buf)` | `FTN$DATE(buf)` | `dd-mmm-yy` in the 9 bytes at the address of buf |
| `FOR$DATE_T_DS(s)` | `FTN$DATE_T_DS(s)` | the same, into a string passed by descriptor, truncated or padded |
| `FOR$TIME(buf)` | `FTN$TIME(buf)` | `hh:mm:ss` in the 8 bytes at the address of buf |
| `FOR$TIME_T_DS(s)` | `FTN$TIME_T_DS(s)` | the same, into a string passed by descriptor |
| `FOR$IDATE(m, d, y)` | `FTN$IDATE(m, d, y)` | month, day, and year, as words (FIXED BINARY(15)) |
| `FOR$JDATE(m, d, y)` | `FTN$JDATE(m, d, y)` | the same, as longwords (FIXED BINARY(31)) |
| `FOR$ERRSNS(...)` | `FTN$ERRSNS(...)`, `FTN$ERRSNS_W` | the numbers for the last FORTRAN I/O failure, as longwords or words |
| `FOR$EXIT([status])` | `FTN$EXIT([status])`, `FTN$EXIT_W` | ends the image with the status, given as the address of a longword or a word |
| `FOR$JMVBITS(...)` | `FTN$JMVBITS(...)`, `FTN$IMVBITS` | MVBITS, for longwords or words |

The FORTRAN RAN function is the MTHRTL routine `MTH$RANDOM`, which has
the same name on both systems. Each of these routines accepts its
arguments by reference, as FORTRAN passes them, so a PL/I declaration
specifies them without VALUE.

### 12.6 DCL command routines: CLI$PRESENT and related routines

A program can use the DCL command parser, as VMS programs do, in two
ways (HELP SET COMMAND describes the command definition files that both
start from):

- **A new DCL command.** `SET COMMAND file` adds the verbs that a
  command definition file (`.CLD`) defines to the process. DCL parses
  such a command, rejecting any form that the file does not allow, and
  runs the image for the verb, which then queries the command that
  invoked it.
- **Commands within the program.** `SET COMMAND/OBJECT file` produces an
  object module that contains a command table, which is linked with the
  program. The program parses each line it reads using the table, and
  calls the routine that the line's verb names.

Four routines provide this support. Each has a module that declares it,
and `$CLIMSGDEF` defines the statuses they return:

```pli
%INCLUDE CLI$PRESENT;       /* (entity) */
%INCLUDE CLI$GET_VALUE;     /* (entity, value [,length]) */
%INCLUDE CLI$DCL_PARSE;     /* ([line], table [,param_routine] [,prompt_routine] [,prompt]) */
%INCLUDE CLI$DISPATCH;      /* ([userarg]) */
%INCLUDE $CLIMSGDEF;
```

`CLI$PRESENT` reports whether the command specified an entity (a
parameter, qualifier, or keyword), identified by its LABEL or, if it has
none, by its name (`P1` for the first parameter). It returns one of the
following:

- `CLI$_PRESENT`;
- `CLI$_NEGATED` (as for `/NOEDIT`);
- `CLI$_DEFAULTED`, if the entity is present only because of the DEFAULT
  in its definition;
- `CLI$_ABSENT`;
- for a qualifier given after a parameter's value, `CLI$_LOCPRES` or
  `CLI$_LOCNEG`, describing the value that `CLI$GET_VALUE` returned most
  recently.

A keyword is identified by its path from its entity, as in
`OUTPUT.WIDTH`. `CLI$GET_VALUE` returns the value of an entity as text
and, for a list, returns one value on each call. It returns
`CLI$_COMMA` while more values follow (`CLI$_CONCAT` after a "+"),
`SS$_NORMAL` for the last value, and then `CLI$_ABSENT`. `$VERB` is the
verb (its first four letters), and `$LINE` is the whole command. An
entity that the command's definition does not contain is signaled as
`%CLI-F-SYNTAX, error parsing 'NAME'`.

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

A program with its own commands declares its command table `GLOBALREF`,
by the name that the MODULE statement in the definition file gives it,
and passes the table to `CLI$DCL_PARSE`. It also passes `LIB$GET_INPUT`
both to read the line (with the first argument omitted) and to prompt
for any parameter that the line omits. `CLI$DISPATCH` then calls the
routine that the verb's ROUTINE clause names, which must be an external
procedure, and returns its status. `CLI$DCL_PARSE` returns `RMS$_EOF`
at Ctrl/Z:

```pli
DECLARE TABLE GLOBALREF FIXED BINARY(31);     /* MODULE TABLE */
S = CLI$DCL_PARSE(, TABLE, LIB$GET_INPUT, LIB$GET_INPUT, 'MINE> ');
DO WHILE (S ^= RMS$_EOF);
    IF MOD(S, 2) = 1 THEN S = CLI$DISPATCH();
    S = CLI$DCL_PARSE(, TABLE, LIB$GET_INPUT, LIB$GET_INPUT, 'MINE> ');
END;
```

A command that `CLI$DCL_PARSE` rejects is signaled as a warning and
returned. If there is no ON-unit, PL/I reports it as an ERROR condition
with a traceback, and the program continues. An `ON ANYCONDITION` unit
that displays the message with `SYS$PUTMSG` (using the signal array from
`ONARGSLIST`, without its PC and PSL) displays it as DCL would, with the
part of the line to which it refers.

`SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]` contains a complete example, LEDGER:
a PL/I program, its LEDGER command for the process, its own commands for
SET COMMAND/OBJECT, and a README.TXT file that explains how to build and
run it.

### 12.7 A DCL command written in PL/I: TYPE and DCLSHR

The DCL command TYPE is a PL/I program, `SYS$SYSTEM:TYPE.EXE`. The
system's command definition names the image for the verb, so DCL parses
a TYPE command and runs the program, which reads the command with
`CLI$PRESENT` and `CLI$GET_VALUE`, as section 12.6 describes. The work
that every command on files shares (reading the file parameter's list,
finding each file with `$PARSE` and `$SEARCH`, and applying the file
selection qualifiers `/SINCE`, `/BEFORE`, `/CREATED`, `/MODIFIED`,
`/EXPIRED`, `/BACKUP`, `/BY_OWNER`, `/EXCLUDE`, and `/CONFIRM`) is in
a shareable image, `SYS$SHARE:DCLSHR.EXE`, also written in PL/I. The
sources are on the system volume in
`SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]`, with `BUILDDCLSHR.COM`, which
builds both images, and a `README.TXT`. They are commented for a reader
who is learning PL/I and the VMS services that a command uses. Section
"Changing TYPE" in the user's manual shows how to build and try a
changed TYPE without replacing the system's.

A program calls DCLSHR's routines through the declarations in
`DCLSHR.INC`:

```pli
%INCLUDE 'DCLSHR.INC';
DECLARE LIST POINTER, NAME CHARACTER(255) VARYING,
        FLAGS FIXED BINARY(31), STATUS FIXED BINARY(31);

STATUS = DCL$FILE_LIST('SPEC', 'TYPE', 149, '.LIS', LIST);
IF MOD(STATUS, 2) = 1 THEN DO;
    STATUS = DCL$NEXT_FILE(LIST, NAME, FLAGS);
    DO WHILE (STATUS ^= RMS$_NMF);
        IF MOD(STATUS, 2) = 1 THEN
            ...                          /* the file NAME */
        STATUS = DCL$NEXT_FILE(LIST, NAME, FLAGS);
    END;
    STATUS = DCL$END_FILE_LIST(LIST);
END;
```

`DCL$FILE_LIST` takes the label of the file parameter, the verb (for the
question that `/CONFIRM` asks), the command's facility number (149 for
TYPE), and a default file specification. `DCL$NEXT_FILE` returns one
file at a time, its full name, and flags that say whether it came from a
wildcard or a list (TYPE then displays a heading), or that it is a host
file (`DCL$M_HOST`), which RMS can't open: TYPE reads such a file with
`HFS$OPEN` and `HFS$GET_RECORD`. It returns `RMS$_NMF` at the end. A routine that fails displays its own message, in the
caller's facility (`%TYPE-W-SEARCHFAIL`), and returns the condition
value with the bit set that says the message has been displayed.
`DCL$FILE_MESSAGE` displays the same kind of message for the caller
(`%TYPE-W-OPENIN`, followed by the RMS status).

| File | Contents | Features illustrated |
| --- | --- | --- |
| `DCLSHR_VECTOR.MAR` | The transfer vector: one entry for each routine, at offsets that never change | A shareable image's interface; why it is written in MACRO |
| `DCLSHR.INC` | What a caller includes: the routines' ENTRY declarations and constants | How arguments are passed: strings by descriptor, everything else by reference |
| `RMSBLOCKS.INC` | The FAB, NAM, RAB, XABDAT, and XABPRO as PL/I structures | Structures laid out at RMS's offsets; `POSINT` for unsigned fields and single bits; BIT(64) ALIGNED times |
| `FILELIST.INC` | What a file list holds between calls | A BASED structure reached through the caller's POINTER |
| `DCLFILES.PLI` | `DCL$FILE_LIST`, `DCL$NEXT_FILE`, `DCL$END_FILE_LIST`, `DCL$FILE_MESSAGE` | `$PARSE` and `$SEARCH` with related names, so that each element of a list takes the previous element's directory; a host file found with `HFS$IS_HOST_FILE` and `HFS$PARSE`, its date read with `HFS$GET_ATTRIBUTES`; `$PUTMSG` with a message vector built by hand |
| `DCLSELECT.PLI` | The selection qualifiers | `SYS$BINTIM`, `SYS$ASCTOID`, `SYS$SETDDIR`; `$OPEN` with XABs for a file's dates and owner; wildcard matching with `STR$MATCH_WILD`; `/CONFIRM`'s question with `LIB$GET_COMMAND` |
| `TYPE.PLI` | The TYPE command | Records read with `$GET`, each displayed by its carriage control (FORTRAN, print file, or none); a host file read with the `HFS$` routines; `/PAGE` with `LIB$GETDVI`; a logical name translated with `SYS$TRNLNM` |
| `TYPEOUT.INC` | TYPE's output: the line being built, and the screen | A structure allocated once and passed by POINTER |

The program exits with its status, as DCL expects of a command: `$STATUS`
after TYPE is the last failure, or `%X10000001`.

### 12.8 Asking about processes: $GETJPI and WHAT

The WHAT command, which shows what each user on the system is running
(see [WHAT](USERS-GUIDE.md#what-who-is-running-what) in the user's
manual), is a PL/I program, `SYS$SYSTEM:WHAT.EXE`. Its
source is `SYS$EXAMPLES:WHAT.PLI`, a single file commented for a reader
who is new to PL/I and to VMS. It shows how a PL/I program asks VMS about
processes with `$GETJPIW` and `LIB$GETJPI`, and how it works with VMS's
64-bit times.

**An item list.** `$GETJPIW` takes a list of items, each of which names
something to return and where to put it: a word for the buffer's length,
a word for the item code, the buffer's address, and the address of a word
that receives the length returned. A longword of 0 ends the list. In PL/I
the list is a structure, its codes from `$JPIDEF`:

```pli
%INCLUDE $JPIDEF;
%INCLUDE SYS$GETJPIW;

DECLARE JPI_PID      FIXED BINARY(31),
        JPI_USER     CHARACTER(12),
        JPI_USER_LEN FIXED BINARY(15);

DECLARE 1 ITEMS STATIC,
          2 PID_ITEM,
            3 LEN  FIXED BINARY(15) INITIAL(4),
            3 CODE FIXED BINARY(15) INITIAL(JPI$_PID),
            3 BUF  POINTER INITIAL(NULL()),
            3 RET  POINTER INITIAL(NULL()),
          2 USER_ITEM,
            3 LEN  FIXED BINARY(15) INITIAL(12),
            3 CODE FIXED BINARY(15) INITIAL(JPI$_USERNAME),
            3 BUF  POINTER INITIAL(NULL()),
            3 RET  POINTER INITIAL(NULL()),
          2 END_OF_LIST FIXED BINARY(31) INITIAL(0);

ITEMS.PID_ITEM.BUF = ADDR(JPI_PID);
ITEMS.USER_ITEM.BUF = ADDR(JPI_USER);
ITEMS.USER_ITEM.RET = ADDR(JPI_USER_LEN);
```

The buffers' addresses are assigned when the program starts, because
the INITIAL attribute of a STATIC variable takes only constants
([section 5.6](#56-the-initial-attribute)). WHAT's
list has eight items: the PID, user name, terminal, image name, CPU
time, login time, mode, and master PID.

**Every process in turn.** A context of -1, passed by reference as the
PID argument, makes `$GETJPIW` a scan of the system's processes: each
call answers for the next process and keeps its place in the context.
The scan ends with `SS$_NOMOREPROC`. The service's own status says
whether the request was accepted, and the I/O status block says how it
ended, so a program checks both:

```pli
DECLARE CONTEXT FIXED BINARY(31),
        STATUS  FIXED BINARY(31),
        1 IOSB,
          2 IO_STATUS FIXED BINARY(31),
          2 RESERVED  FIXED BINARY(31);

CONTEXT = -1;
DO WHILE ('1'B);
    STATUS = SYS$GETJPIW(, CONTEXT, , ITEMS, IOSB, , );
    IF MOD(STATUS, 2) = 1 THEN
        STATUS = IOSB.IO_STATUS;
    IF STATUS = SS$_NOMOREPROC THEN
        LEAVE;
    IF MOD(STATUS, 2) = 1 THEN
        CALL ADD_PROCESS;          /* JPI_PID, JPI_USER, ... are this process's */
    ELSE IF STATUS ^= SS$_NOPRIV & STATUS ^= SS$_NONEXPR &
            STATUS ^= SS$_SUSPENDED THEN
        CALL FAIL(STATUS);
END;
```

A process that the program may not see answers `SS$_NOPRIV`, and the
scan goes on to the next one. A process may see every process with its
own UIC, those of its UIC group with the GROUP privilege, and every
process with WORLD. WHAT is installed with WORLD (`INSTALL ADD /PRIVILEGED=(WORLD)`),
which it has only while it runs. `SS$_NONEXPR` is a process that ended
after the scan found it, and `SS$_SUSPENDED` one whose answers can't be
had while it is suspended.

**One item about one process.** `LIB$GETJPI` asks for a single item,
and converts a number to text if you give it a string. Its PID argument
is the process's PID, or omitted for your own process:

```pli
%INCLUDE LIB$GETJPI;
DECLARE OWN_PID FIXED BINARY(31), MASTER FIXED BINARY(31),
        TERM CHARACTER(16), TERM_LEN FIXED BINARY(15);

STATUS = LIB$GETJPI(JPI$_PID, , , OWN_PID, , );
STATUS = LIB$GETJPI(JPI$_TERMINAL, MASTER, , , TERM, TERM_LEN);
```

WHAT uses the second form to show a subprocess's terminal: a subprocess
has none of its own, so WHAT asks the job's master process for its
terminal.

**Times.** A VMS time is a quadword. In PL/I it is a `BIT(64) ALIGNED`
variable, which the services fill in and read as they would any
quadword. `SYS$GETTIM` gives the time now, `LIB$SUB_TIMES` the
difference between two times (a delta time), and `SYS$ASCTIM` writes
either kind as text:

```pli
%INCLUDE SYS$GETTIM;
%INCLUDE SYS$ASCTIM;
%INCLUDE LIB$SUB_TIMES;
DECLARE (NOW, LOGIN, DELTA) BIT(64) ALIGNED,
        TEXT CHARACTER(16), LEN FIXED BINARY(15);

STATUS = SYS$GETTIM(NOW);
STATUS = LIB$SUB_TIMES(NOW, LOGIN, DELTA);
STATUS = SYS$ASCTIM(LEN, TEXT, DELTA, 0);   /* "   0 01:23:45.67" */
```

`JPI$_CPUTIM` is not a quadword but a longword count of 10-millisecond
ticks, which WHAT converts with `DIVIDE` and `MOD`.

WHAT.PLI also shows the following:

| Feature | Where in WHAT.PLI |
| --- | --- |
| Qualifiers read with `CLI$PRESENT`, and `$LINE` from `CLI$GET_VALUE` to tell which of two qualifiers was typed last | The main procedure, and `LAST_INDEX` |
| A routine with no `%INCLUDE` module, declared by the program: `LIB$GET_HOSTNAME`, its string passed by descriptor as a `CHARACTER(*)` parameter, with `OPTIONS(VARIABLE)` for its optional third argument | The declarations, and `HOST_NAME` |
| A list of BASED structures, each allocated as a process is found and linked in at its place in the order: an insertion sort that needs no array of a fixed size | `ADD_PROCESS`, `INSERT_ROW`, `COMES_BEFORE` |
| A labeled `LEAVE` to leave a loop from inside a `DO;` group (an unlabeled `LEAVE` leaves the innermost group, which is the `DO;`, not the loop) | `IMAGE_NAME` |
| Fixed-width columns built with `SUBSTR`, `TRIM`, and `CHARACTER` | `SHOW_ROWS`, `DIGITS`, `RIGHT_IN` |
| A failure displayed with `$PUTMSG`, and the program ended with `$EXIT` and the status, its message bit set so that DCL doesn't display it again | `FAIL` |

WHAT is linked `/NOTRACEBACK`, because INSTALL refuses to give
privileges to an image linked with traceback. An image installed with
privileges also finds its shareable images, such as PLIGRTL, only if they
are installed, and only through executive-mode logical names or in
`SYS$SHARE`. govax's startup procedure installs PLIGRTL for this reason.

WHAT uses only what VMS 7.1 gives a program, so the same source runs on
a VAX. The image does not: govax's LINK gives an image govax's own
`CLI$` routines, which only govax can run. `PLI/MACRO` writes the MACRO
that a VAX can assemble and link with its own MACRO and LINK, together
with PLIGRTL's sources. `SYS$EXAMPLES:WHAT.TXT` gives the steps.

## 13. The MACRO file

The compiler generates MACRO-32, which the PLI command assembles into
the object module; `/MACRO` saves it in a file. The file is designed to
be read: it shows what each PL/I statement became. SQUARES.MAR, which
`PLI/MACRO SQUARES` writes from the program in
[section 2](#2-a-first-program), is:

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

The file contains the following parts, in order:

- **The header** identifies the compiler, the source file, and the
  command. The module's name (`.TITLE`) is the name of the first source
  file. The `TBT$ PLI` line is a marker for the govax MACRO assembler,
  which then gives the object module's traceback records the PL/I line
  numbers and the VAX-11 PL/I names for the routines (see below). Any
  other MACRO assembler treats it as a comment.
- **`$DSCDEF`**, a system macro that defines the descriptor codes
  (`DSC$K_DTYPE_L` and the others), when the program passes descriptors.
- **The STATIC variables**, if there are any. First comes a storage map
  of the variables declared outside every procedure; then any GLOBALDEF
  VALUE symbols (`LIMIT == 1000`) and a `.EXTRN` for each GLOBALREF name;
  then each program section with its variables, each on its own
  alignment boundary, with its initial values written out (`.LONG 1[3]`
  for three elements of 1, `.ASCII`, and `.BLKB` for storage that
  INITIAL does not set, which is zero when the image runs). INTERNAL
  STATIC variables are in `$DATA`, and READONLY ones in `$PDATA`. An
  EXTERNAL variable is an overlaid program section with its own name, so
  every module that declares it shares it, as with a FORTRAN COMMON block
  of that name. The control block of a file constant is placed the same
  way (SYSPRINT's, in any program that writes output; see
  [section 10](#10-stream-input-and-output)). A GLOBALDEF variable is in
  `$DATA` (or the program section it names) with a global label,
  `TOTAL::`.
- **A storage map** for each procedure. The map shows the procedure's
  stack frame: the slots below FP that hold its AUTOMATIC variables and
  the compiler's temporaries, followed by its STATIC variables and their
  locations, with each structure's members listed under it with their
  offsets (`+4`, or `+1.3` for a bit string that starts at bit 3 of byte
  1). The map appears first as a table, and then each slot is defined as
  a symbol. Each symbol is the procedure's name, a period, and the
  variable's name (`SQUARES.I`), so in the debugger `EXAMINE
  SQUARES.I(FP)` displays `I`. A STATIC variable is `SQUARES.TABLE` in
  its program section (without `(FP)`), `$$FILE.N` if it is declared
  outside every procedure, `N.$BASE` if it is EXTERNAL, and its own name
  if it is GLOBALDEF or GLOBALREF (referenced as `G^N`). The compiler's
  own names start with `$`:
  - `$Dn`: a descriptor built for a GET or PUT item;
  - `$Tn`: a value held for one statement (or the state of a GET or PUT
    statement, which PLIGRTL maintains while the statement runs);
  - `$Pn` and `$Fn`: a FIXED DECIMAL and a FLOAT value held for one
    statement;
  - `$Q`: the quadword for a scaled FIXED BINARY product or quotient;
  - `$Kn`: a constant;
  - `$n`: a label;
  - `$Xn`: a value saved when an expression needs more than six
    registers.
- **The debugger's table**, with `/DEBUG`. After each storage map,
  comment lines that start with `;DBG$ PLI` describe the block to the
  debugger (its PL/I name, its enclosing block, and the location of its
  static link), together with the type and location of each variable,
  including the offsets of a structure's members
  ([section 16](#16-listings-and-debugging)). Any other MACRO assembler
  treats them as comments.
- **`$PDATA`**, the read-only constant data: the format lists for EDIT,
  descriptors, packed decimal constants (`.PACKED`), and strings
  (`.ASCII`).
- **`$CODE`**, the instructions. `.ENTRY` makes the procedure callable.
  Its entry mask saves the registers that the code changes and enables
  integer and decimal overflow traps (IV, DV), and `SUBL2` allocates the
  frame. A main procedure, and any block with ON statements, then places
  its condition handler in the first longword of the frame (`MOVAB
  G^PLIG$MAIN_HANDLER,(FP)`) and initializes its ON-unit table, at the
  top of the frame ([section 9](#9-conditions-and-on-units)). The END or
  RETURN of a main procedure calls `PLIG$FINISH` first. The code for
  each statement follows, preceded by its source lines as comments.
- **`.END`** names the main procedure, where RUN starts execution.

**The source lines.** Each line of the source is written once, as a
comment, in the routine where its code begins. The statements and
declarations of a begin block appear in the block's routine, after the
procedure that contains it, and the `BEGIN;` line appears with the
procedure, where the call to the block is. Lines are numbered as the
VAX-11 PL/I listing numbers them, counting every line read, including
the lines of included files. So the line after a two-line `%INCLUDE` file
is numbered three more than the `%INCLUDE` line. Where code for a line
that was already shown resumes, a short comment containing the line
number and `=` (`;   12=`) marks it. This happens at the first
instruction of a block (whose line is shown with the call), for a
statement that spans several lines (marking its first line), and for
the test of an IF after the lines of its THEN. As a result, the last
line comment before any instruction always identifies the line that the
instruction came from.

A traceback shows the same information. With the marker, the govax
MACRO assembler gives the object module a table of those lines, and
names each routine as the VAX-11 PL/I traceback does: an internal
procedure by its own name (`B`, not `DEEPTRACE.B`), and a begin block or
an ON-unit as `BEGIN%n`, where n is the line on which it starts (for an
ON-unit, the line of the ON statement). For example, a division by zero
in a begin block of an internal procedure OUTER produces:

```text
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

BLKTRACE        BEGIN%12                           13      00000028  0000027B
BLKTRACE        OUTER                              12      00000013  0000023E
BLKTRACE        BLKTRACE                           10      00000020  00000220
```

The MACRO symbols keep the long names (`BLKTRACE.OUTER.BEGIN$12`),
because a symbol cannot contain `%`, and two blocks might contain
internal procedures with the same name; the debugger uses these
symbols. When the MACRO file is assembled with `/DEBUG` and linked with
`/DEBUG`, the object module's line table refers to the MACRO file
instead, and the traceback finds the PL/I line number and name through
the comments in the MACRO file, so the file must be in the location that
the object module records.

The code is straightforward and correct rather than compact. A
conditional branch always branches around a `BRW` (`BLEQ`, then `BRW`),
which can reach any distance. A descriptor for a variable is copied and
completed at every use, and each value is computed where the PL/I source
computes it. That is the code that `/NOOPTIMIZE` generates; `/OPTIMIZE`,
the default, improves it ([section 15](#15-the-optimizer-optimize)).

Arithmetic on FIXED BINARY values is performed in longwords. A FIXED
BINARY(15) variable (a word) is converted when it is read (`CVTWL`), and
the result is converted back when it is stored (`CVTLW`). With IV set, a
result that does not fit causes a trap: the FIXEDOVERFLOW condition,
which an ON-unit can handle ([section 9](#9-conditions-and-on-units)).
If there is no ON-unit, the main procedure's default handling reports
the condition and the image ends:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-F-FIXOVF, PL/I FIXEDOVERFLOW condition
%SYSTEM-F-INTOVF, arithmetic trap, integer overflow at PC=..., PSL=...
```

followed by a traceback, as for any VAX program.

FIXED DECIMAL values are computed by the VAX packed decimal
instructions, with a statement's operands first aligned to the result's
scale by `ASHP`. Scaled FIXED BINARY values are integers aligned by
shifts and by divisions by powers of two. FLOAT values are computed by
the instructions for their format (`ADDF3`, `MULD2`, `CVTFD`). A
floating-point constant is written as a hexadecimal longword with its
value in a comment. With A declared FIXED DECIMAL(5,2), B FIXED
DECIMAL(3,1), C FIXED DECIMAL(7,2), H FIXED BINARY(15,4), and X FLOAT
BINARY(24):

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

The value of B, 12.3, is shifted one digit into a temporary, giving
1230, so that ADDP6 adds hundredths. H holds 1.6875 as 27 sixteenths, so
`H + 1` adds 16 sixteenths. X is that integer converted to F_floating and
multiplied by `TOUR.$K3`, `.LONG ^X00003E80`, which is 1/16 in
F_floating. A conversion for which the VAX has no instruction, FIXED
DECIMAL to or from FLOAT, is performed by a call to PLIGRTL
([section 14](#14-pligrtl-the-run-time-library)), and a power or a
mathematical function by a call to an OTS$ or MTHRTL routine.

## 14. PLIGRTL, the run-time library

A compiled PL/I program calls **PLIGRTL**, the govax PL/I run-time
library, for the work that its own instructions do not perform: input
and output, conditions and ON-units, storage, and ending the program.
PLIGRTL is a shareable image written in MACRO-32 and built into govax,
so a program links and runs with no options file and nothing to
install:

```text
$ LINK METRIC              ! finds PLIG$ routines in PLIGRTL
$ RUN METRIC               ! maps PLIGRTL.EXE beside METRIC.EXE
```

**Search order.** LINK and RUN look for the image where VMS looks for
any shareable image, and use the built-in copy only if they find no
other:

1. A logical name `PLIGRTL` that names an image of your own.
2. `SYS$SHARE:PLIGRTL.EXE`, on the system volume.
3. `PLIGRTL.EXE` in the host library directory (`vax.library`).
4. The copy built into govax.

**Building your own copy.** The system volume holds the library's MACRO
sources, `PLIRTL_VECTOR.MAR`, `PLIRTL_CONTROL.MAR`,
`PLIRTL_STREAM.MAR`, `PLIRTL_CONVERT.MAR`, `PLIRTL_BITS.MAR`,
`PLIRTL_PICTURE.MAR`, `PLIRTL_STRING.MAR`, `PLIRTL_STORAGE.MAR`,
`PLIRTL_CONDITION.MAR`, `PLIRTL_GOTO.MAR`, `PLIRTL_FILE.MAR`,
`PLIRTL_PRINT.MAR`, `PLIRTL_GETLIST.MAR`, `PLIRTL_EDIT.MAR`,
`PLIRTL_RECORD.MAR`, `PLIRTL_ENV.MAR`, `PLIRTL_FILEBIF.MAR`,
`PLIRTL_DATA.MAR`, and `PLIRTL_COMPLEX.MAR`, together with the options
file `PLIGRTL.OPT`, in `SYS$SOURCES`. `@SYS$SOURCES:BUILDPLIGRTL`
assembles and links them into a new version of `SYS$SHARE:PLIGRTL.EXE`,
which LINK and RUN then use. To test a modified library without
replacing the system copy, build it in another directory and point the
logical name to it:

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
an offset that never changes, and `GSMATCH=LEQUAL` in the options file
allows a program linked against one version to run with any later
version. A new routine receives a new entry at the end of the vector,
and the minor version number is increased by one.

**Running on VMS.** A compiled program calls PLIGRTL, and PLIGRTL is
unique to govax: no VMS system has it. The program therefore runs on a
real VAX only if you build PLIGRTL there too. Because the compiler
generates MACRO-32, and the sources of PLIGRTL are also MACRO-32, the
VAX needs no PL/I compiler for either. Follow these steps:

1. Take the `.MAR` files of the program (which `PLI/MACRO` writes), the
   `PLIRTL_*.MAR` files, and `PLIGRTL.OPT` from `SYS$SOURCES` to the
   VAX.
2. On the VAX, assemble the PLIGRTL modules as shown above, and link
   them without `/NOSYSLIB`, because the VMS LINK finds LIBRTL and
   MTHRTL in IMAGELIB. Make sure that no logical name `PLIGRTL` is
   defined at that point. Otherwise, the VMS LINK takes the logical
   name for the name of the options file.
3. Define the logical name `PLIGRTL` to point to the new image.
4. Assemble the program, and link it with an options file (here
   `METRIC.OPT`) that holds the line `PLIGRTL/SHAREABLE`. The govax
   LINK command finds PLIGRTL without help, but the VMS LINK command
   must be told about it.

For the program METRIC, with the PLIGRTL modules already assembled, the
commands on the VAX are the following:

```text
$ LINK/SHAREABLE=PLIGRTL PLIGRTL/OPTIONS
$ DEFINE PLIGRTL DUA1:[WORK]PLIGRTL.EXE
$ MACRO METRIC
$ LINK METRIC,METRIC/OPTIONS
$ RUN METRIC
```

You build PLIGRTL once. For each later program, take its `.MAR` files
to the VAX and repeat step 4, with the logical name defined. Instead of the `.MAR` files of the program, you can take the
object modules that the PLI command writes and skip the `MACRO`
command. The govax MACRO assembler writes them in the layout of the
VMS MACRO assembler. Link the program on the VAX rather than copying
the image that govax linked, so that the image records the libraries
that the VAX has. A program that also calls FTNRTL, through FORTRAN
routines compiled by govax, needs FTNRTL built on the VAX as well
(section 11 of the [FORTRAN manual](FORTRAN-MANUAL.md#11-a-large-program-and-running-on-vms)).
[Running govax programs on
VMS](USERS-GUIDE.md#running-govax-programs-on-vms) in the user's manual
describes the procedure for both compilers, and
[section 17](#17-differences-from-vax-11-pli) describes what was
checked on VMS 7.1.

**The routines** are named `PLIG$...`. The VMS library PLIRTL.EXE, which
programs compiled by DIGITAL's compiler use, names its routines
`PLI$...`, so a system can hold both libraries. The condition values
that PLIGRTL signals are the VMS `PLI$_` values, so a program that tests
for one of them behaves the same with either library. Each routine is
called according to the VAX calling standard (CALLS or CALLG), so MACRO
programs can also call them. The following table lists every entry, by
its offset in the vector:

| Routine | Offset | Function |
|---|---|---|
| `PLIG$VERSION([text])` | 0 | Returns the library's version in R0, with the major number in the high word and the minor number in the low word (^X00010000 for V1.0). If a string descriptor is passed, it also writes the text `PLIGRTL V1.0` there, padded with blanks or truncated to the length of the string. |
| `PLIG$STOP` | 8 | The PL/I STOP statement: ends the image with `$EXIT` and the status SS$_NORMAL, running its exit handlers and closing its files. Unlike the FORTRAN STOP statement, it writes nothing. It never returns. |
| `PLIG$PUT_BEGIN(block)` | 16 | PUT LIST to SYSPRINT, as performed by programs compiled before GET was implemented: block is a longword, the SKIP count (0 for none). Retained so that such programs still run; the compiler now calls `PLIG$IO_BEGIN`. |
| `PLIG$PUT_ITEM(descriptor)` | 24 | A LIST item in such a program (as for `PLIG$IO_PUT`). |
| `PLIG$PUT_END()` | 32 | The end of a PUT in such a program. |
| `PLIG$CVT_PF(source, target)` | 40 | Converts a FIXED DECIMAL value to FLOAT, rounded once to the target format. Both arguments are class SD descriptors: the source is packed decimal (with its digits in DSC$W_LENGTH and the negative of its fractional digits in DSC$B_SCALE), and the target has data type F, D, G, or H. The VAX has no instruction that converts between packed decimal and floating point, so a compiled program calls this routine; it converts through text (CVTPS, then the LIBRTL routine OTS$CVT_T_x). |
| `PLIG$CVT_FP(source, target)` | 48 | Converts a FLOAT value to FIXED DECIMAL, truncating excess fractional digits; the descriptors are in the opposite order. A value with more integral digits than the target allows causes a decimal overflow trap, SS$_DECOVF (FIXEDOVERFLOW). The digits are the exact digits of the value, from the LIBRTL routine OTS$$CVT_x_T_R8. |
| `PLIG$BIT_MOVE(source, target)` | 56 | Bit-string assignment: copies as many bits of the source as the target can hold, then fills the rest of the target with zeros. The two strings can overlap (`S = SUBSTR(S, 2)`); each is a class UBS descriptor. |
| `PLIG$BIT_OP(table, x, y, result)` | 64 | `^`, `&`, and `\|` of bit strings, and BOOL: x and y are padded with zeros to the length of the result. The table argument, passed by value, specifies the result for each pair of bits, as the third argument of BOOL does (`&` is 8, `\|` is 14, and `^x`, with x passed twice, is 3). |
| `PLIG$BIT_CMP(x, y)` | 72 | Compares bit strings, padding the shorter with zeros: returns -1, 0, or 1 in R0. |
| `PLIG$BIT_ANY(x)` | 80 | Tests a bit string for IF, DO WHILE, or DO UNTIL: returns 1 in R0 if any bit is 1. |
| `PLIG$CVT_TEXT(source, target)` | 88 | Converts a number (or a complex value, by the descriptor described below) to characters, as described in [section 6.5](#65-conversions); the target is class S or VS. A FIXED BINARY value too large for its converted precision raises FIXEDOVERFLOW. |
| `PLIG$CVT_FROM_TEXT(source, target)` | 96 | Converts characters to a number: the string is read as an arithmetic constant, with blanks allowed at either end, and a null or blank string is 0. Anything else raises the CONVERSION condition or, if there is no ON-unit for it, ERROR with ONCODE `PLI$_CNVERR`. |
| `PLIG$CVT_BITS_TO_L(bits)` | 104 | Converts a bit string to the FIXED BINARY(31) value that it represents, in R0; 2\*\*31 or more raises FIXEDOVERFLOW. |
| `PLIG$CVT_L_TO_BITS(value, bits)` | 112 | Converts an integer (passed by value) to a bit string: the binary digits of its absolute value. |
| `PLIG$CVT_BITS_TEXT(bits, text)` | 120 | Converts a bit string to characters, a `0` or `1` for each bit. |
| `PLIG$CVT_TEXT_BITS(text, bits)` | 128 | Converts characters to a bit string; any character other than `0` and `1` raises ERROR (`PLI$_CNVERR`). |
| `PLIG$PIC_EDIT(value, block, target)` | 136 | Edits a packed decimal value into the characters of a picture; block is the compiled picture. A value that the picture cannot represent raises ERROR (`PLI$_CVTPICERR`). |
| `PLIG$PIC_VALUE(block, text, target)` | 144 | Converts the characters of a picture back to their packed decimal value; characters that the picture could not have produced raise ERROR. |
| `PLIG$PIC_VALID(block, text)` | 152 | VALID: returns 1 in R0 if the characters are ones that the picture can produce. |
| `PLIG$INDEX(s, c)`, `PLIG$SEARCH(s, c)`, `PLIG$VERIFY(s, c)` | 160, 168, 176 | INDEX (of character or bit strings), SEARCH, and VERIFY: return the position in R0. |
| `PLIG$COPY(s, n, result)` | 184 | COPY: n (passed by value) copies of s, a character or bit string. |
| `PLIG$TRANSLATE(s, c, d, result)` | 192 | TRANSLATE; d is 0 for `TRANSLATE(s, c)`. |
| `PLIG$TRIM(s, e, f, length)` | 200 | TRIM: returns in R0 the number of characters removed from the left, and stores at length the number remaining; e and f are 0 for `TRIM(s)`. |
| `PLIG$ERROR(code)` | 208 | Raises the ERROR condition where the language requires it beyond the hardware conditions: signals `PLI$_ERROR` with the cause. The code, passed by value, is 1 for a SELECT with no true WHEN and no OTHERWISE; 3 for an element of a label array that labels no statement; 4 for reaching the END of a function; 5 for a CONTROLLED variable with no generation; 6 for no storage for ALLOCATE; 7 for FREE of a null pointer; 8 for an invalid character in a conversion; 9 for a value that a picture cannot represent; 10 to 17 and 20 for a subscript out of range under `/CHECK`; and 18 and 19 for a SUBSTR out of range under `/CHECK`. Code 2 is unused. Never returns. |
| `PLIG$ALLOCATE(size)` | 216 | Obtains size bytes (passed by value) of new storage from LIB$GET_VM, and returns the address in R0. |
| `PLIG$FREE(address)` | 224 | FREE: releases storage that `PLIG$ALLOCATE` returned. A null pointer raises ERROR. |
| `PLIG$ON(cell, condition, qualifier, on-unit)` | 232 | The ON statement: fills a cell of the calling block's ON-unit table ([section 13](#13-the-macro-file)); each argument is passed by value. |
| `PLIG$REVERT(condition, qualifier)` | 240 | The REVERT statement. |
| `PLIG$HANDLER(signal, mechanism)` | 248 | The condition handler for a PL/I block, which VMS calls: it finds and calls the block's ON-unit for the condition, or resignals. |
| `PLIG$RESIGNAL` | 256 | `CALL RESIGNAL()`: the running ON-unit passes the condition on when it ends. |
| `PLIG$ONCODE(argument list)` | 264 | ONCODE() in an ON-unit: the condition value, or the cause of an ERROR. |
| `PLIG$ONFILE(argument list, string, length)`, `PLIG$ONKEY(...)` | 272, 280 | ONFILE() and ONKEY(): copies the characters to string and stores their count at length. |
| `PLIG$GOTO(address, frame)` | 288 | A GOTO out of the block, using the two longwords of a LABEL value: the intervening activations are ended (`$UNWIND`). Never returns. |
| `PLIG$MAIN_HANDLER(signal, mechanism)` | 296 | The main procedure's handler: its ON-units, then the PL/I default handling ([section 9.6](#96-unhandled-conditions-the-main-procedures-default)). |
| `PLIG$FINISH` | 304 | Signals the FINISH condition at the end of the program, once: at STOP, at the RETURN or END of the main procedure, at a fatal ERROR, or at image exit. |
| `PLIG$IO_BEGIN(state, control, file, skip, line, prompt, format, arguments)` | 312 | Begins a GET or PUT statement ([section 10](#10-stream-input-and-output)). state is 96 bytes of the caller's frame in which the library records the statement's progress; control is the statement's bits (PUT, LIST, EDIT, STRING, SKIP, LINE, PAGE, and the OPTIONS choices); file is the file's control block (or, for STRING, the string's descriptor); skip, line, and prompt are the values of those options (prompt is a descriptor, or 0); format and arguments are the compiled format list for EDIT and the vector of its computed arguments. The routine opens the file if it is not open, checks that the statement can use it, and performs PAGE, LINE, and SKIP. |
| `PLIG$IO_PUT(state, descriptor)` | 320 | One item of a PUT, for LIST or EDIT (with its format item). |
| `PLIG$IO_END(state)` | 328 | Ends a GET or PUT: the output of a PUT to a terminal is written, and the file is released. |
| `PLIG$OPEN(file, attributes, title, line size, page size, environment, default name, [options])` | 336 | The OPEN statement; options is the address of its ENVIRONMENT list, if it has one. |
| `PLIG$CLOSE(file, [options])` | 344 | The CLOSE statement, with its ENVIRONMENT list. |
| `PLIG$IO_GET(state, field, kind)` | 352 | One item of a GET: finds the next field, stores the address and length of its characters in field (two longwords), and returns 1 in R0; or returns 0 in R0 for a null field or after ENDFILE. A kind of 1 indicates that the target is arithmetic (a bit-string field then gives its value in decimal). The compiled code assigns the characters to the target. |
| `PLIG$LINENO(file)`, `PLIG$PAGENO(file)` | 360, 368 | LINENO and PAGENO, returned in R0. |
| `PLIG$SET_PAGENO(file, n)` | 376 | `PAGENO(f) = n`. |
| `PLIG$READ(file, control, data, key, keyto, options)` | 384 | The READ statement ([section 11](#11-record-input-and-output-and-files)). control is the statement's bits (INTO or SET, KEY, KEYTO, and its OPTIONS); data is the INTO variable, by descriptor, or the address of the SET pointer; key and keyto are descriptors; options is the address of a block of OPTIONS values (INDEX_NUMBER, the FIXED_CONTROL descriptor, the record ID arrays). Each is 0 when not given. |
| `PLIG$WRITE(file, control, data, keyfrom, 0, options)` | 392 | WRITE. |
| `PLIG$REWRITE(file, control, data, key, 0, options)` | 400 | REWRITE. |
| `PLIG$DELETE(file, control, 0, key, 0, options)` | 408 | DELETE. |
| `PLIG$DISPLAY(file, structure)` | 416 | CALL DISPLAY; the structure is passed by descriptor. |
| `PLIG$EXTEND(file, blocks)` | 424 | CALL EXTEND. |
| `PLIG$FLUSH(file)` | 432 | CALL FLUSH. |
| `PLIG$NEXT_VOLUME(file)` | 440 | CALL NEXT_VOLUME. |
| `PLIG$REWIND(file)` | 448 | CALL REWIND. |
| `PLIG$SPACEBLOCK(file, blocks)` | 456 | CALL SPACEBLOCK. |
| `PLIG$IO_PUT_NAME(state, name, n, s1, ..., sn)` | 464 | The name of a PUT DATA item, before its `PLIG$IO_PUT`: name is a descriptor of its fully qualified name, n is the number of its subscripts, followed by their values. |
| `PLIG$IO_GET_NAME(state, table, subscripts)` | 472 | Reads the name of the next assignment in a GET DATA, up to its equals sign, and looks it up in the statement's name table (a descriptor of `0A 2X 0IN.PRICE.RETAIL`, in which each entry is its number of subscripts followed by its name); writes its subscripts to eight longwords. Returns the entry's number, or 0 at the statement's semicolon or the end of its input. |
| `PLIG$IO_DATA_NAME(state)` | 480 | A subscript outside the bounds of its dimension in a GET DATA: skips the assignment's value and raises the NAME condition. |
| `PLIG$DATAFIELD(argument list, string, length)` | 488 | DATAFIELD() in an ON-unit: the invalid assignment that raised NAME (or the ERROR from a GET STRING whose cause is `PLI$_NAME`), returned as for ONKEY. |
| `PLIG$DATE(string)`, `PLIG$TIME(string)` | 496, 504 | DATE() and TIME(): writes `yymmdd` or `hhmmssxx` to the 6 or 8 bytes at the address of string (not a descriptor), using `$NUMTIM`. |
| `PLIG$REVERSE(s, result)` | 512 | REVERSE (an IBM function): the characters of s in reverse order. |
| `PLIG$INDEXR(s, c, n)`, `PLIG$SEARCHR(s, c, n)`, `PLIG$VERIFYR(s, c, n)` | 520, 528, 536 | INDEXR, SEARCHR, and VERIFYR (IBM functions): the position that INDEX, SEARCH, or VERIFY would return, searching backward from position n (a longword passed by value); 0 if n is outside the range 0 to the length of s. |
| `PLIG$TALLY(s, c)` | 544 | TALLY (an IBM function): the number of positions in s at which c starts, including overlapping occurrences. |
| `PLIG$DATETIME(string)` | 552 | DATETIME() (an IBM function): writes `yyyymmddhhmmssttt` to 17 bytes, as for DATE. |
| `PLIG$ONSOURCE(argument list, string, length)`, `PLIG$ONCHAR(...)` | 560, 568 | ONSOURCE() and ONCHAR() (IBM functions) in a CONVERSION ON-unit, returned as for ONKEY. |
| `PLIG$SET_ONSOURCE(argument list, value)`, `PLIG$SET_ONCHAR(...)` | 576, 584 | `ONSOURCE() =` and `ONCHAR() =`: corrects the text of the CONVERSION condition, so that the conversion can be attempted again. |
| `PLIG$CPOWF(x, y)`, `PLIG$CPOWD(r, x, y)`, `PLIG$CPOWG(r, x, y)`, `PLIG$CPOWH(r, x, y)` | 592, 600, 608, 616 | `x ** y` of complex values (an IBM feature, [section 6.11](#611-complex-data)), each argument by reference. 0 raised to a power whose real part is greater than 0 and whose imaginary part is 0 is 0; any other power of 0 signals MTH$_UNDEXP. Otherwise the result is computed as by OTS$POWCC (for H_floating, by `PLIG$CHPOW`). An F_floating result is returned in R0:R1; a D, G, or H result is written to r. |
| `PLIG$DIVCH(r, x, y)` | 624 | `x / y` of complex H_floating values. |
| `PLIG$CHABS(r, z)`, `PLIG$CHSQRT`, `PLIG$CHEXP`, `PLIG$CHLOG`, `PLIG$CHSIN`, `PLIG$CHCOS` | 632 to 672 | ABS, SQRT, EXP, LOG, SIN, and COS of a complex H_floating value, which MTHRTL does not provide, built from the MTHRTL H_floating real functions. |
| `PLIG$CHPOWJ(r, x, n)`, `PLIG$CHPOW(r, x, y)` | 680, 688 | A complex H_floating value raised to an integer (a longword passed by reference) and to a complex value. |
| `PLIG$TRANSLATE_T(s, table, result)`, `PLIG$SEARCH_T(s, table)`, `PLIG$VERIFY_T(s, table)` | 696, 704, 712 | TRANSLATE, SEARCH, and VERIFY for a program compiled with `/OPTIMIZE`, where the arguments that decide the function's table of 256 bytes are constants: the compiler builds the table and passes its address. TRANSLATE's table holds the replacement of each character code; SEARCH's and VERIFY's holds 1 for each character of the second argument. |

The conversions of a complex value, and complex LIST and DATA items, use
a descriptor of a class defined by govax, 192 (a class that the calling
standard reserves for users). The descriptor is a longword containing a
length of 0, a data type of 0, and the class, followed by a class SD
descriptor for the real part and another for the imaginary part.
`PLIG$CVT_TEXT`, `PLIG$CVT_FROM_TEXT`, and `PLIG$IO_PUT` accept it.

**Files** are represented by PLIGRTL file control blocks, one for each
file, created when the file is first opened and then retained.
[Section 10](#10-stream-input-and-output) describes the parts that a
program sees: SYSPRINT and SYSIN, OPEN and CLOSE, the records and pages
of print files, the layout of LIST output, and the format items. A LIST
item is written as PL/I converts it to a character string (section A.3.1
of the 1983 manual): a FIXED DECIMAL(p) value as p+3 characters, a FIXED
BINARY(p) value as FIXED DECIMAL(1+CEIL(p/3.32)), and a FLOAT value with
one digit before the decimal point followed by its exponent, as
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

## 15. The optimizer (/OPTIMIZE)

`/OPTIMIZE`, the default for the PLI command, makes a program execute
fewer instructions and make fewer memory references, without changing
its output. `/NOOPTIMIZE` disables it. The header of the MACRO file
names the passes that ran:

```text
; Optimized by /OPTIMIZE's passes: rotate, flatten, constant sets, inline, words, forward, simplify, forward, linkage, forward,
; simplify, forward, moves, common subexpressions, common values, loop invariants, forward, loop invariants, forward, strength
; reduction, loop elements, registers, peephole, tests, branches
```

### 15.1 Optimizations performed

Consider a matrix product of 40-by-40 FIXED BINARY(31) arrays:

```pli
DO I = 1 TO 40;
    DO J = 1 TO 40;
        DO K = 1 TO 40;
            C(I, J) = C(I, J) + A(I, K) * B(K, J);
        END;
    END;
END;
```

Without `/OPTIMIZE`, each iteration of the inner loop executes 14
instructions: four subscripts computed from I, J, and K in memory, plus
the loop's own test, branch, increment, and jump. With `/OPTIMIZE`, the
inner loop is five instructions, with its variables in registers and a
single `AOBLEQ` to close it. C(I, J), which is the same element on
every iteration, is loaded into R11 before the loop and stored after it,
and B's subscript, K*40 + J, is kept in R10 and stepped by 40.
The program executes 63% fewer instructions and makes 86% fewer
references to memory:

```text
        MOVL    MATMUL.C-164(FP)[R1],R11 ; C(I, J), held in R11
MATMUL.$3:
        ADDL3   R8,R9,R0                ; I*40 + K, I*40 kept in R8
        MULL3   MATMUL.A-164(FP)[R0],MATMUL.B-164(FP)[R10],R0
        ADDL2   R0,R11
        ADDL2   #40,R10                 ; K*40 + J, stepped with K
        AOBLEQ  #40,R9,MATMUL.$3
        MOVL    R11,MATMUL.C-164(FP)[R1]
```

The optimizer performs the following optimizations:

- **Loops test at the bottom.** The test of a DO loop moves below its
  body, with a copy of the test on entry, and the increment and test
  become `AOBLEQ`, `SOBGTR`, or `ACBL` (the last for a `BY` with a
  variable step).
- **Values are propagated forward.** A constant or a copy stored into a
  variable is used directly instead of being read back from the
  variable. A branch whose outcome is then known becomes an unconditional
  jump, and unreachable code is removed.
- **Constants are gathered.** `1 + X + 2` is computed as `X + 3`, where
  doing so cannot change whether the expression overflows. The constant
  part of a subscript becomes part of the element's address, so `A(I + 1)`
  costs no more than `A(I)`. A test whose result follows from what is
  known of its operands (the sign of a loop's variable, say, in `ABS` or
  `MOD`) is not made. What is known includes what the program's own
  tests show: inside `DO I = 1 TO 500`, I is from 1 to 500, and inside
  `IF N > 0 THEN`, N is positive.
- **FIXED BINARY(15) and FIXED BINARY(7) variables are kept as
  longwords.** A word or byte variable that the routine only reads and
  assigns as a whole is given a longword, which can be kept in a
  register and used as a subscript without conversion. An assignment to
  it still checks that the value fits the declared precision, and raises
  FIXEDOVERFLOW if it does not, except where the value is known to fit,
  as the counter of a loop to a constant limit is. The variable keeps
  its declared size if its address is passed to a procedure or to GET,
  if an ON-unit or a nested procedure refers to it, or if some path
  through the routine reads it before assigning it.
- **Small procedures are expanded in line.** A call of a small procedure
  or begin block is replaced by the procedure's own statements, with no
  call (section 15.4).
- **Procedure calls are cheaper.** A parameter is read through the
  argument list (`@4(AP)`), the static link is saved and passed only
  where something uses it, and the value of a function is placed
  directly in R0 (and R1).
- **Common subexpressions are computed once**, and a value that is the
  same on every iteration of a loop is computed before the loop. A value
  is reused from one statement to another, and across an IF or a loop,
  wherever every path to the second computation made the first and
  changed none of its operands. A value in the right-hand operand of `&`
  or `|` in a test is still computed only if the left operand did not
  settle the test.
- **Subscripts are stepped with their loops.** A subscript that
  multiplies the loop's variable, as `B(K, J)` does in a loop on K, is
  kept in a register and incremented with the loop instead of being
  computed by multiplication on every iteration. The byte offset of a
  packed decimal or character element is treated the same way. A
  subscript that does not change in a loop is computed before the loop,
  even where it is used in only one branch of an IF.
- **An array element used throughout a loop is held in a register.** An
  element whose subscripts do not change in a loop, and that the loop
  reads or stores on every iteration, is loaded before the loop and
  stored after it, provided nothing else in the loop can reach the
  array (no call that could, no second element of the same array, and
  the array's address not taken).
- **Values are kept in registers, R0 to R11.** Each separate use of a
  variable (from an assignment to the last reference to that value) is
  given a register of its own where that saves more than it costs, so
  one register serves several variables in turn and a variable can be in
  different registers at different places. Longword values, FLOAT
  values (a FLOAT BINARY(53) value in two adjacent registers), word
  and byte integers, the addresses of parameters, and the static link
  are all kept this way.
  A register from R2 to R11 must be saved at the routine's entry, and is
  used only where the saving is worth that.
- **A variable that is printed or converted stays in a register
  elsewhere.** A variable given to PUT, or converted to a character
  string, is stored in memory for that statement only. Other calls of
  the run-time library, and other PUT and GET statements that do not
  name it, do not force it to memory. This applies to FLOAT variables as
  well as to integers: a sum accumulated in a loop and printed after it
  is in a register throughout the loop.
- **A variable passed to a procedure of the same compilation can still
  be kept in a register.** Where the compiler can see that the procedure
  only reads and assigns its parameter (or passes it on to procedures
  that do the same), the variable, integer or FLOAT, is stored in memory
  just before the call and read back just after it, and is in a register
  the rest of the time.
- **Short strings and structures are copied without `MOVC3`.** An
  assignment of one structure, array element, or character variable to
  another of up to 64 bytes is made with `MOVQ` and `MOVL`, which change
  no register.
- **The tables of TRANSLATE, SEARCH, and VERIFY are made when
  compiling** where the set of characters is a constant, or a STATIC
  variable with an INITIAL value that nothing in the source file can
  change: no statement assigns to it or to a part of it, and it is not
  passed to a procedure, named in ADDR, or declared EXTERNAL. A set
  declared this way costs no more than a literal:

  ```pli
  DECLARE UPPER CHARACTER(26) STATIC INITIAL('ABCDEFGHIJKLMNOPQRSTUVWXYZ');
  ```

- **PL/I-specific forms are shortened:**
  - a whole bit array assigned `'1'B` is filled a byte at a time;
  - a `BIT(1)` test is a single `BBS` or `BBC`;
  - a one-character comparison is a `CMPB`;
  - `S = S || C` appends to S in place.
- **Branches use short forms where they reach**, single instructions are
  given their short forms, and a test of what the condition codes
  already show is removed.

### 15.2 What the optimizer preserves

The optimizer follows the PL/I rules, so a correct program produces the
same output either way, including its conditions. In particular:

- **A parameter can share storage with anything the caller can name.**
  A PL/I argument is the caller's own storage, so the optimizer never
  assumes that two names refer to different variables, or that a call
  leaves a parameter unchanged.
- **An ON-unit sees current values.** A variable that an ON-unit can
  read is in memory whenever a condition can be raised, and no operation
  that can raise a condition is moved past an assignment to such a
  variable. An ON-unit therefore sees the same values that it would see
  without `/OPTIMIZE`.
- **No operation that can fail is moved onto a path where it would not
  have executed.** A division in a loop that executes no iterations, or
  in a branch that is not taken, is still not performed. A computation
  that the program requests twice might be performed once, and therefore
  raise its condition once.
- **The target of an assignment that raises FIXEDOVERFLOW is
  undefined**, as PL/I says. If the ON-unit returns, the target holds
  the low-order bits of the value either way. If the ON-unit leaves with
  a GOTO, a variable kept in a register might still hold the value it had
  before the assignment, where the same program compiled with
  `/NOOPTIMIZE` holds the low-order bits.
- **Storage that something else can access stays in memory.** This
  includes a variable whose address the program takes (by passing it by
  reference to an external procedure or a system service, by passing it
  to a procedure of the compilation that does anything with its
  parameter's address but read and assign through it, or by naming it in
  ADDR), STATIC and EXTERNAL data, and based storage. Such storage is
  never kept in a register or read once for a whole loop, so a change
  that an AST routine makes to it is seen. The one case that requires
  care is a variable that only an AST changes and that the program never
  passes or names in ADDR. Pass its address where the AST is set up, as
  the AST parameter of a $QIO does, and it is safe. (A variable passed
  only to a procedure that was expanded in line is not passed by
  reference to anything, and a variable passed only to procedures of the
  compilation that cannot keep its address is in memory only while they
  run. Either can be kept in a register.)
- **A traceback shows the same routines and lines.** A procedure that
  was expanded in line still has its row in a traceback, at its own line,
  followed by the row of the routine that called it, at the line of the
  call.

### 15.3 Debugging optimized code

A variable kept in a register appears in the routine's storage map with
its register and the note `kept in a register`, and its frame slot
might not hold its value. A variable can be listed more than once, in
different registers, because each separate use of it has a register of
its own. The code for a statement might have been moved into a loop's
preheader, or into the routine that called its procedure.

Compiled with `/DEBUG` as well, a program is easier for the debugger to
follow: each declared variable that is kept in a register has that one
register for the whole of its routine, which is where the debugger looks
for it; FLOAT variables stay in the frame; a FIXED BINARY(15) or (7)
variable keeps its declared size; no array element is held in a
register through a loop; and no procedure is expanded in line. The debugger can still show a value that the program has not
yet stored, or step through statements in an unexpected order. To follow
a program one statement at a time, compile it with `/NOOPTIMIZE`.

### 15.4 Procedures expanded in line

A call costs far more than the few instructions of a small procedure:
the arguments' addresses are pushed, `CALLS` builds a frame, the
procedure reads each parameter through its address, and `RET` removes
the frame. With `/OPTIMIZE`, the compiler replaces the call of a small
procedure with the procedure's own statements:

```pli
    DO I = 1 TO 10;
        S = S + SQ(I);
    END;
    ...
SQ: PROCEDURE(N) RETURNS(FIXED BINARY(31));
    DECLARE N FIXED BINARY(31);
    RETURN(N * N);
END SQ;
```

The loop is compiled as if it read `S = S + I * I`: no call is made,
N is I itself, and I and S stay in registers. A procedure's variables
are given places in the frame of the routine that it is expanded in.

The compiler expands the following calls:

- a call of a procedure or begin block of up to 64 statements (as the
  compiler counts them, after its own expansion of each PL/I statement),
  wherever it is called;
- the one call of a larger internal procedure or begin block, of up to
  600 statements, that is called from a single place.

An internal procedure whose every call was expanded is left out of the
program. An external procedure is kept, because another module can call
it, and it is expanded only where the same source file calls it.

A call is not expanded if the procedure:

- is the main procedure or an ON-unit, or has ENTRY statements;
- has ON statements of its own;
- contains a procedure or begin block that was not itself expanded;
- declares a variable whose size is known only when the program runs
  (a string or an array with computed extents). A string expression
  whose length has no fixed limit, as with a `CHARACTER(*)` parameter,
  does not prevent expansion: the storage it uses is released at the
  end of its statement;
- assigns a label to a LABEL variable, uses GOTO with one, or leaves by
  a GOTO to a label of an outer block;
- has `OPTIONS(UNDERFLOW)` where its caller does not, or the reverse;
- is called through an ENTRY variable;
- calls itself, directly or through other procedures (its first call
  from outside can be expanded; the calls it makes of itself are calls).

A program compiled with `/DEBUG` has no calls expanded.

**Conditions.** A condition raised in a procedure that was expanded in
line is raised in the block that called it. ON-units are found exactly
as before, and a traceback shows the same rows. One thing differs: the
depth that VMS reports to a condition handler, the number of calls
between the handler's block and the condition, is one less for each
expanded call. A program can see that number only through ONARGSLIST
(the mechanism array) or in a handler it establishes with LIB$ESTABLISH,
so a source file that uses ONARGSLIST, or that calls LIB$ESTABLISH or
LIB$REVERT, is compiled with no calls expanded. A handler in another
module (a MACRO or FORTRAN routine that calls the PL/I program inside its
own handler) that examines the depth can see the difference. Compile
such a program with `/NOOPTIMIZE`.

## 16. Listings and debugging

### 16.1 The listing

`PLI/LIST` writes a listing of the compilation. A page has 60 lines,
57 of them below its heading: the printer page's length, which the
logical name `SYS$LP_LINES` gives (66 when it is not defined), less six
lines for the top and bottom margins, so each page prints on one sheet.
Each page has a two-line heading. The first line gives the name of the external procedure (and
any `%TITLE`), the time of the compilation, the compiler, and the page
number. The second gives the procedure's IDENT (`V001` if it has none)
and any `%SBTTL`, the date and name of the source file, and the source
page, counted by the form feeds in the file. Then comes each line read,
including the lines of `%INCLUDE` files (with `/SHOW=INCLUDE`), with its
number in the compilation (the number that messages, the traceback, and
the debugger use), its nesting level, a notation, and its text. Each
message appears below the line to which it refers, pointing at the
column:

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

- **The level** is 1 in the external procedure, and one more inside
  each internal procedure, begin block (including an ON-unit), and DO
  group. The first statement and the `END` of a block or group are shown
  at the level of the statements they contain. A line on which no
  statement starts (a comment, the second line of a statement, a
  preprocessor statement) shows no level.
- **The notation** is `|` for a line that contains only a comment, `*`
  for text that the preprocessor skipped (the other branch of a `%IF`),
  `P` for a line of a preprocessor procedure, and `I` for a line of a
  `%INCLUDE` file. A line to which several apply shows the first of `*`,
  `P`, `I`, `|`.
- **`/SHOW=STATISTICS`** ends the listing with the time each pass took
  and what it produced (tokens, statements, IR blocks, instructions),
  the number of lines compiled, and the compilation rate.
- **`/SHOW=NOSOURCE`** or `%NOLIST_SOURCE` omits lines, but never omits
  a line to which a message refers.
- **`/SHOW=TRACE`** and **`/SHOW=EXPANSION`** show the preprocessor's
  replacements below each line that has any. A `T` line shows one
  replacement, outermost first: the name and the text it became. A name
  within that text that was itself replaced is shown by its name (and
  has a `T` line of its own). The `E` line shows the line as the parser
  reads it, with every replacement made and its tokens separated by
  blanks. With `W` a preprocessor variable whose value is `'MAX - 1'`,
  and `%REPLACE MAX BY 6;`:

  ```text
      5   2        DO I = 1 TO W;
            T  W -> MAX - 1
            T  MAX -> 6
            E  DO I = 1 TO 6 - 1;
  ```

### 16.2 The storage map and the cross reference

`/SHOW=MAP` ends the listing with the storage map, on a separate page.
The map covers each block: first the declarations outside every
procedure, if there are any, and then each procedure and the blocks in
it, in the order written. For each block, it lists each name that the
block declares, with its storage class, its size (in bytes, `by`, or,
for a member that is an unaligned bit string, in bits, `bi`; no size is
shown when only the running program can determine it), the line on
which it is declared, and its other attributes, in lowercase. The
members of a structure are indented under it, and each member's
attributes start with its offset in the major structure. In a structure
whose members' sizes are determined when its block starts (section 5.5),
a member that follows one of those members is placed relative to the
end of that member (`offset 0 by after MID`). A map is produced only for
a compilation without errors. For `SHAPES.PLI`:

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

the first block of the map is:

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

A begin block (or an ON-unit) is named `BEGIN%n`, where n is the line on
which it starts, as in a traceback. After the blocks come the **psect
synopsis** (the object module's program sections, with their sizes and
attributes; omitted with `/NOOBJECT`), the **procedure definition map**
(the line and name of each block, indented by nesting level), and the
**command line**.

`/CROSS_REFERENCE` places a cross reference for each block after its
map. The cross reference lists each name that the block declares,
including labels, in alphabetical order, with a structure's members
after the structure. For each name it gives the line on which the name
is declared (`D`), each line that assigns it (`A`: as the target of an
assignment, the control variable of a DO, the target of a GET, ...), and
each line that uses it. A qualified reference, `POINT.X`, also counts as
a use of `POINT`. A block that declares no names has no cross
reference. The cross reference is produced even after errors, as far as
the compiler progressed.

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

Without `/CHECK`, a subscript outside the bounds of its array, or a
SUBSTR outside its string, accesses whatever storage is at that
location, as the manual allows. When a program is compiled with
`/CHECK`, it checks each subscript and SUBSTR that it computes at run
time (a constant subscript out of range is always a compilation error),
and raises ERROR with an ONCODE that identifies the problem:

- **`PLI$_SUBRANGEn`**, where n is the dimension (1 to 8): a subscript
  is outside its bounds. An array with `*` bounds is checked against
  the bounds of its argument.
- **`PLI$_SUBSTR2`**: the i of SUBSTR(s, i, j) is not between 1 and
  LENGTH(s)+1 (an i immediately past the end gives an empty string).
- **`PLI$_SUBSTR3`**: j is negative, or extends past the end of s (it is
  greater than LENGTH(s)-i+1).

An ERROR ON-unit can identify the cause and continue (section 9.7).
Without one, the program ends with the condition's messages and a
traceback that identifies the line. Each check costs a few instructions,
so use `/CHECK` to find a fault, and build the program normally without
it. The header of the MACRO file indicates when the checks are
included.

```pli
DECLARE PLI$_SUBRANGE1 GLOBALREF FIXED BINARY(31) VALUE;
ON ERROR BEGIN;
    IF ONCODE() = PLI$_SUBRANGE1 THEN PUT SKIP LIST('no such entry:', I);
    GOTO NEXT;
END;
```

### 16.4 /MACHINE_CODE

`/MACHINE_CODE` lists the code that the compiler generated: the offset
of each instruction in its program section, the bytes it assembled to,
and its MACRO text, as it appears in the MACRO file. In the
interspersed format (the default), the code for a line appears below
the line, wherever the code is located in the object module. The code
for a begin block is a separate routine, placed after its parent's
routine, but it is listed below the block's own lines. `=BEFORE` and
`=AFTER` place all the code, in the order of the object module, before
or after the source, with each run of code for a line listed under that
line's number. `%NOLIST_MACHINE` omits the code for the lines that
follow it, until a `%LIST_MACHINE` statement.

```text
   10   2            POINT.X = I;
             00000036  32 AD D6 56                      CVTWL   SHAPES.I(FP),R6
             0000003A  D0 56 EF 00 00 00 00             MOVL    R6,SHAPES.POINT
```

A reference that another module or program section resolves
(`SHAPES.POINT` here) is shown as zeros, as in a MACRO listing; LINK
fills in the value. With `/NOOBJECT`, the code is still assembled for
the listing, but no object module is written.

### 16.5 Debugging

A program compiled with `/DEBUG` and linked with `/DEBUG` runs under the
debugger (with `RUN`, for an image linked that way, or with
`RUN/DEBUG`). The debugger knows the program's PL/I lines, its blocks,
and its variables by their names and types. The session's language is
initially MACRO, as the module's is, with hexadecimal radix. `SET
LANGUAGE PLI` sets the radix to decimal and makes a period in a name
denote a structure member, as in PL/I. A breakpoint can be set on a
routine by its PL/I name (`SET BREAK SHOW`, or `BEGIN%16` for a begin
block), by a path of its enclosing blocks (`SHAPES\SHOW`, or, under `SET
LANGUAGE PLI`, `SHAPES.SHOW`), by its MACRO name (`SHAPES.SHOW`, before
`SET LANGUAGE PLI`), or by its line (`SET BREAK %LINE 14`). A name that
two blocks declare (each of two procedures with its own `X`) refers to
the declaration that the PL/I scope rules find from the point where the
program is stopped, or otherwise to the first in the program. Using
`SHAPES.PLI`, the program from section 16.2:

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

- **Names.** A simple name refers to the variable of the block in which
  the program is stopped, or of an enclosing block, by the PL/I scope
  rules, and is reached through the block's static link. `SHOW\S` names
  the block explicitly (a procedure by its name, a begin block or an
  ON-unit as `BEGIN%n`, where n is its line). `POINT.X` is a member, or
  `X` alone when it identifies only one member. `A(2,3)` is an element
  (the subscripts can appear anywhere, so `A(2).B` is the same as
  `A.B(2)`), `A(1:3)` is a range, and `A` is every element in storage
  order. `P->B` is a based variable at the address in `P`, and a BASED
  variable used alone is located through its declared pointer. A pointer
  can itself be reached through a pointer:
  `P->NODE.KID->NODE.KIND` is the NODE at the address in the KID member
  of the NODE that `P` points to. A BASED template with no pointer of
  its own can be examined only through `P->`. Names declared outside
  every procedure, such as those in an include file, are known in every
  procedure in the file unless a procedure declares the same name again,
  including as a structure member name: `E` is the procedure's own
  `PS.E`, not the file's `FS.E`.
- **Values** are displayed in PL/I form: FIXED DECIMAL with its decimal
  point; a string or a PICTURE in quotation marks (a VARYING string at
  its current length); a bit string as `'1010'B`; a POINTER as an
  address; a structure member by member; and a complex value as its real
  part, its signed imaginary part, and I (`7-3I`; [section
  6.11](#611-complex-data)). `DEPOSIT` reads a value as the variable's
  type. A whole array or structure, or a LABEL, ENTRY, FILE, or AREA
  value, cannot be deposited or examined. A PICTURE accepts a number,
  which is edited by the picture as an assignment would edit it
  (`DEPOSIT PIC9 = 7.5` sets the characters of a `'999V99'` picture to
  `'00750'`), or characters in quotation marks that the picture could
  have produced. A value that the picture cannot represent produces
  `%DEBUG-E-IVALOUTBNDS`. A complex variable accepts `a+bI`, `bI`, or
  `a`, with each part read as its type (the command line does not accept
  an exponent in a part). `EVALUATE` displays the value of a variable,
  and a name inside an expression (`A(I-1)`) stands for its value.
- **Lines.** When the program stops, the PL/I line is shown above the
  MACRO line. `STEP` advances one PL/I line at a time, past the rest of
  a line's code wherever it is located, and `STEP/INTO` enters a begin
  block or a procedure at its first statement. A breakpoint on a routine
  stops at its first statement, after the code that sets up its
  parameters. `%LINE n`, `SET BREAK/LINE`, `SHOW CALLS`, `TYPE`, and
  `EXAMINE/SOURCE` use PL/I line numbers, as the listing numbers them.
- **Scopes.** The variables of a recursive procedure belong to an
  activation: `SET SCOPE` selects the call level to which a simple name
  refers.
- **`SHOW SYMBOL/TYPE`**, under `SET LANGUAGE PLI`, lists PL/I names
  with their attributes; `/ADDRESS` also shows where each is stored.
- **Extents known only at run time.** An array whose bounds are computed
  when its block starts is located through the descriptor that the block
  built, using its own bounds; this applies to `EXAMINE A(2,3)`,
  `EXAMINE A`, `DEPOSIT`, and the elements and members of an array of
  structures. The same is true of an array of strings whose length is
  computed (`DECLARE SA(2) CHARACTER(N)`), and of a parameter with `*`
  bounds, which is located through its argument's descriptor, in FORTRAN
  column order when the argument is a FORTRAN array. A string whose
  length is computed is shown with that length, and a structure whose
  members' sizes are computed (section 5.5) shows each member at the
  location that block entry assigned to it.
- **CONTROLLED** variables refer to their newest generation (`EXAMINE C`
  after two ALLOCATEs shows the second). A controlled variable with no
  generation produces `%DEBUG-W-NOTALLOC`. **DEFINED** variables are
  located at their base, offset by a constant POSITION.
- **Not supported** by the debugger: a BASED array with computed bounds,
  a structure that contains an array with REFER, and a DEFINED variable
  whose base is reached through a pointer, has computed subscripts
  (including an iSUB), or is a member of an array of structures, or
  whose POSITION is computed. Compile with `/NOOPTIMIZE` to follow the
  code most easily. Under `/OPTIMIZE`, a value can be kept in a register
  (which EXAMINE reads; for an outer block or an outer call level, from
  where the call saved it), and the code for a statement can be moved.

## 17. Differences from VAX-11 PL/I

This section lists the choices that the compiler and PLIGRTL make where
the manuals do not specify a rule, and the features of VAX-11 PL/I that
govax PL/I lacks. No VAX-11 PL/I compiler was available for comparison,
so each choice below is the govax interpretation of the manuals
(DIGITAL's, and IBM's where DIGITAL's are silent), not a copy of what
DIGITAL's compiler did.

Everything that a real VAX *could* verify was verified. Every program in
the govax test corpus, and PCALC, was compiled to MACRO by the govax PLI
command, then assembled and linked by the VMS 7.1 MACRO and LINK
commands against a PLIGRTL built on VMS from its sources, and run on
VMS, producing the same output as on govax.
[Section 14](#14-pligrtl-the-run-time-library) describes the
procedure. The remaining differences
are listed with `TestPLI137Oracle` (`internal/console`). The only one
visible to a program is the text of a run-time message. The message's
identification (`%PLI-F-ENDFILE`) and its condition value are those of
VMS, but its text is written by govax, whereas VMS takes the text from
PLIMSG.EXE (`PL/I ENDFILE condition on file 'B'.`).

The choices are:

- **A successful compilation displays nothing.** The closing
  `%PLIG-I-SUMMARY` is written only when the compiler reported a message,
  just as MACRO and LINK display nothing when they succeed. The manuals
  show only compilations that had messages.
- **A comment or string still open at the end of a file** is an error
  reported at its start (`UNCLOSEDCOMMENT`, `UNCLOSEDSTRING`) and ends at
  the end of that file. It never continues into a file joined to it with
  `+`.
- **`% INCLUDE`**, with blanks between the `%` and the keyword, is
  accepted, as IBM PL/I accepts it.
- **Two apostrophes separated by a line end** are the end of one string
  and the start of another, not an apostrophe inside one string.
- **Calls to other languages.** An internal procedure passed by value
  (an AST routine, a FORTRAN callback) must use nothing from the blocks
  around it (`NOLINK`), because the routine that calls it cannot supply
  the static link, and govax generates no run-time code to carry one. A
  bit-string variable passed to ANY must be ALIGNED, as the manual
  requires of every bit string passed by reference; the BIT(n)
  parameters of PL/I procedures accept a bit string on a byte boundary by
  reference. `OPTIONS(VARIABLE)` allows fewer arguments than descriptors
  as well as more, and allows an argument to be omitted anywhere in the
  list (a zero longword is passed). Without it, omitting an argument is
  an error (`OMITTEDARG`); section 14.5.2 of the User's Guide states that
  "there can be no optional parameters to a PL/I procedure".
- **The status of STOP.** `PLIG$STOP` ends the image with SS$_NORMAL;
  the manuals specify no status. A main procedure with RETURNS, of a
  type returned in R0, ends with the value of its RETURN statement. A
  main procedure that returns a type through a hidden argument is not
  accepted, because there would be no caller to receive the value. STOP
  signals FINISH first, as the manual specifies.
- **Derived precision.** The VAX manuals do not specify the precision of
  an operator's result (they specify it only for the built-in
  functions). govax uses the IBM PL/I tables
  ([section 6.4](#64-result-types)): the ANSI rules for unscaled FIXED
  BINARY and for FIXED DECIMAL, and the IBM rules for scaled FIXED
  BINARY, which the ANSI rules do not allow. So with `I` declared FIXED
  BINARY(15), `I+1` is FIXED BINARY(16), which affects the field widths
  of PUT LIST. FIXED division keeps as many fractional digits as 31
  allows, which makes `25 + 1/3` raise FIXEDOVERFLOW. The operands of a
  comparison are aligned as they would be for `+`.
- **Limits of FIXED arithmetic.** A product whose precision the 31-digit
  limit reduced is computed exactly and then keeps the digits that the
  limit allows. A product whose exact value needs more than 31 digits
  (or 31 bits) raises FIXEDOVERFLOW, even if the truncated result would
  fit. A decimal division whose scale would be negative (FIXED
  DECIMAL(31) / (5,5)) is given a scale of 0, so its quotient can raise
  FIXEDOVERFLOW. The scale of a scaled FIXED BINARY product is at most
  its precision, and every FIXED BINARY scale is at least -31. A
  comparison whose shifted operand does not fit in a longword raises
  FIXEDOVERFLOW, even though the result of the comparison is obvious.
- **No H_floating without `/G_FLOAT`.** Table 8-3 allows H_floating only
  with the qualifier. Without it, FLOAT BINARY above 53 and FLOAT
  DECIMAL above 15 are reduced to 53 and 15, D_floating, with the
  warning `FLOATPREC`. The decimal precision of FLOAT BINARY(113), 35 by
  the formula in Appendix A, is reduced to 34, the limit for FLOAT
  DECIMAL.
- **Constants are converted from their text.** A constant used in an
  operation is rounded once, from its exact value, to the format of the
  operation, not first to its own type: `X + 0.1E0`, with X D_floating,
  adds the D_floating value of one tenth. The precision of a
  floating-point constant counts a leading zero in its mantissa (`0.1E0`
  is FLOAT DECIMAL(2)), as the precision of a FIXED constant does.
- **A scaled decimal value combined with FIXED BINARY** is an error,
  `MIXEDSCALE`, in every context, including the test of a DO loop
  (`DO I = 1 TO 2.5` with I declared FIXED BINARY), as section 8.2.2.3
  of the manual specifies. IBM PL/I would convert the value.
- **Conversions.** An assignment converts its value directly to the type
  of the target, not through the intermediate precision of Appendix A,
  which is used only for a value that has no target. A FLOAT value
  converted to scaled FIXED BINARY is first multiplied by 2^q in floating
  point, so a value that is far too large raises OVERFLOW rather than
  FIXEDOVERFLOW. A FLOAT value that truncates to zero in FIXED DECIMAL
  becomes +0. A FIXED BINARY value given a smaller binary precision by
  BINARY or FIXED is not narrowed until it is stored, and the size of its
  storage, not p, determines whether it fits.
- **The start, limit, and step of a DO loop** can be of any arithmetic
  type and are not integer contexts. An integer variable with a FLOAT
  limit is compared in the derived type, so `DO I = -5 TO -2.5E0` stops
  after -3.
- **Exponentiation** follows the IBM special cases ([section
  6.6](#66-exponentiation)), because the VAX manual specifies none.
  `x ** 0` and a power of more than 31 digits are FLOAT, and a signed
  exponent (`X ** -1`) is not an unsigned constant. A power or function
  of constants that MTHRTL would reject (`0E0 ** -1`, `SQRT(-1E0)`)
  compiles, and fails at run time. A FLOAT ** FLOAT power of constants
  is not computed during compilation.
- **Built-in functions.** ROUND accepts only a scaled FIXED DECIMAL
  value or a picture, as section 19.2 of the manual describes it. The
  precision argument of FIXED is required (section 19.2 requires both
  arguments). MAX and MIN accept two arguments, as Table 19-1 shows them.
  SIGN returns FIXED BINARY(31). ADD and MULTIPLY compute in the derived
  type first, then convert to (p,q). A decimal DIVIDE whose shifted
  dividend needs more than 31 digits raises FIXEDOVERFLOW, as `/` does;
  whether the result of a binary DIVIDE fits is determined by the size of
  its storage. `MOD(x,0)` is x converted to the type of MOD, which can
  raise FIXEDOVERFLOW. DECIMAL of FLOAT BINARY(24) is FLOAT DECIMAL(8),
  D_floating, by the formula in Appendix A. A mathematical function of a
  FIXED argument is FLOAT of the argument's precision, so `SQRT(2)` is
  FLOAT DECIMAL(1) and is written with one digit.
- **PUT LIST of FLOAT DECIMAL(1)** writes a decimal point with no digit
  after it (` 2.E+10`), reading the manual's "a decimal point, p-1
  fractional digits" literally. A scaled FIXED BINARY value is written as
  Appendix A converts it to FIXED DECIMAL: the FIXED BINARY(15,4) value
  1.6875 is written as `1.68`.
- **The scale in a descriptor.** The class SD descriptors that the
  compiler passes to PLIGRTL give the scale of a FIXED DECIMAL value as
  the calling standard's power of ten, -q, and the scale of a scaled
  FIXED BINARY value as -q with the binary-scale flag
  (DSC$V_FL_BINSCALE).
- **`&` and `|` in a test** stop evaluating as soon as the result is
  known: in `IF B ^= 0 & A/B > 2`, `A/B` is not computed when `B` is 0.
  The manual (section 12.3) allows either behavior.
- **The layout of PUT LIST** where the manual is silent: there is at
  least one blank between items, and the next item starts at the next tab
  stop after that blank. The first output of a run begins on line 1,
  with no blank line before it. A FIXED BINARY value with more digits
  than the width for its precision is written in full, with the item
  correspondingly wider. A line that a SKIP started and that received no
  output is not written at image exit.
- **A replication factor** (`(3)'AB'`) is at most 32,767.
- **The string built-in functions.** COPY with a negative count, and
  HIGH, LOW, CHARACTER, and BIT with a negative length, return a null
  string (section 19.2 requires 0 or more). A string of computed length
  (the result of a `CHARACTER(*)` function, or of COPY with a computed
  count) can appear in an expression, a test, or an argument, but not
  yet in the extents of a declaration or the limits of a DO ([section
  7.7](#77-functions)). INDEX of a bit string and a character string
  compares characters, with the bits converted to 0s and 1s, as a
  comparison does.
- **Pictures.** A picture is edited by the VAX EDITPC instruction, with
  a pattern built from the picture during compilation, followed by two
  corrections (for the zeros of Y, and for the letters of T, I, and R),
  all in PLIGRTL so that assignment and PUT LIST share them. In a picture
  with no digit position that is always shown (only Z, `*`, and a
  drifting string), a value of zero is all blanks (or asterisks). A value
  is read back from a picture by reading the digit in each digit
  position and requiring that the value edit back to the same
  characters. That is the rule VALID uses, so the two never disagree. A
  picture can edit to at most 255 characters. A negative constant
  assigned to a picture that cannot show a sign produces a warning
  (CONSTCONV) and fails at run time.
- **Bit strings and numbers.** The bit string for a number has the IBM
  lengths (p-q, ⌈3.32·(p-q)⌉, p, ⌈3.32·p⌉, at most 31), which the 1983
  manual's own example requires, although its Appendix A says only "a
  maximum precision of 31". The conversion of a number to bits starts
  from FIXED BINARY(31), so a value of 2³¹ or more raises FIXEDOVERFLOW.
  Every character of a string assigned to a bit string is checked,
  including characters that the target truncates.
- **Strings and numbers.** A number converts to the characters that PUT
  LIST writes for it, so the two never disagree, except that a FIXED
  BINARY value too wide for its converted precision raises FIXEDOVERFLOW
  in a conversion but is written as a wider item by PUT LIST. A string
  read as a number can have blanks only at its ends, as IBM PL/I allows.
  A string too large for a FLOAT target raises the ERROR condition with
  `PLI$_CNVERR`, as a string that is not a number does. Implicit
  conversions between numbers, characters, and bits produce warnings
  (ASSIGNCVT, INITCVT, NOTARITH); conversions between two arithmetic
  types do not. A comparison of a number with a string is an error
  (BADCOMPARE), where IBM PL/I would convert the string.
- **An undeclared name** is FIXED BINARY(31) AUTOMATIC, and a name
  declared with no data type (`DECLARE X STATIC;`) is FIXED BINARY(31),
  as the manual's defaults specify, with a warning (`IMPLICIT`,
  `DEFAULTED`).
- **`101B`**, a binary constant that some PL/I compilers accept, is not
  part of VAX-11 PL/I (section 8.2.1 of the 1983 manual); it is an
  error, `NOBINCONST`.
- **Program sections.** STATIC variables are placed in the program
  sections that Table 18-2 of the User's Guide specifies, with two
  exceptions. INTERNAL READONLY variables are in `$PDATA`, with the
  compiler's constants, not in `$CODE`. A GLOBALDEF variable without a
  program section of its own is in `$DATA`, with the attributes of
  INTERNAL STATIC `$DATA` (the table gives `$DATA` two sets of
  attributes, which one module cannot have). The program section of an
  EXTERNAL variable is longword-aligned.
- **VALUE.** A VALUE variable must be a FIXED BINARY scalar (its value
  is that of a global symbol, a longword). With GLOBALDEF, it must have
  one INITIAL value, a constant, which becomes the symbol's value
  (`VALUEINIT`). Section 15.2.2 of the User's Guide shows `GLOBALDEF ...
  VALUE INITIAL(10)`, but its page of rules is missing. Assigning to a
  VALUE or READONLY variable is an error, `NOTWRITABLE`, and two
  GLOBALDEF declarations of the same name in one compilation produce
  `GLOBALTWICE`.
- **Structures are packed.** A member starts at the next free byte, and
  an unaligned BIT member at the next free bit, with no padding for
  alignment. The size of a union is the size of its largest member. A
  structure that does not consist entirely of unaligned bits is a whole
  number of bytes. The manuals never state the rule, but the `$STSDEF`
  structure in the User's Guide (section 16.1) and the REFER figure in
  the 1983 manual (section 10.2.2.2) lay out structures this way. A
  structure that is not part of another structure, and the program
  section of an EXTERNAL variable, are longword-aligned. Any other
  variable is aligned on its type's own boundary (a word for FIXED
  BINARY(15), a byte for CHARACTER).
- **Bounds.** A lower bound equal to the upper bound is allowed
  (`(5:5)`, one element), although section 10.1.1 of the manual says
  "less than". A lower bound greater than the upper bound produces
  `BOUNDORDER`.
- **A constant subscript out of range** is an error during compilation,
  `SUBRANGE`. VAX-11 PL/I leaves it undefined without `/CHECK`.
- **Structure member names.** Two members with the same name directly
  under one structure are an error, `DUPMEMBER`, because they could never
  be distinguished. (The same name under two different substructures is
  allowed.) A level-1 name with no members is an ordinary variable. A
  member cannot be declared INTERNAL (`MEMBERATTR`), just as it cannot be
  declared EXTERNAL.
- **LIKE** follows IBM PL/I where the 1983 manual is silent: the name
  declared with LIKE cannot have members of its own (`LIKEMEMBERS`), and
  LIKE copies the members but not a UNION attribute on the named
  structure. It copies every member attribute, including INITIAL lists
  (section 10.2.2.1 of the manual).
- **INITIAL.** A list whose iteration factor is computed stops at the
  last element, without a message (the manual says only that VAX-11 PL/I
  checks at run time). INITIAL on two members of a STATIC union is
  resolved as the entry code for an AUTOMATIC union would resolve it: the
  bytes of the later member take precedence.
- **Agreement of EXTERNAL declarations.** Two declarations of an EXTERNAL
  name in one compilation must have the same INITIAL list, compared as
  written, or one of them must have none (`EXTINITIAL`; section 9.4 of
  the manual). A GLOBALDEF declaration and an EXTERNAL declaration of the
  same name must agree like any two declarations.
- **An undeclared parameter** is FIXED BINARY(31), with `PARAMIMPLICIT`,
  as an undeclared variable is.
- **Contextual declarations** are only those that the 1983 manual lists
  (labels, entry constants, SYSIN and SYSPRINT in a FILE option, and
  built-in functions used with arguments). The other contextual
  declarations of IBM PL/I (a name in a FILE option, the pointer of a
  BASED variable) must be declared explicitly.

- **The preprocessor works on tokens.** The value of a variable or
  procedure is read as a separate piece of program text and put in place
  of the name; it is never joined to the adjacent text (the IBM PL/I
  `A%;C` form has no counterpart). A value with an unclosed string or
  comment, or a `%`, is an error, `PREPVALUE`.
- **`%ELSE` keeps its `%`** in program text, because a bare `ELSE` belongs
  to the program. Within the `%IF` statement, `THEN` and the first
  keyword of the action can omit theirs (`%IF A %THEN DO;`).
- **A preprocessor procedure sees only its own names**: its parameters
  and the variables it declares, as section 20.2.3.18 of the manual
  specifies; a variable declared outside it produces `PREPUNDECL` there.
  A procedure is active, with RESCAN, as soon as it is defined (the
  APPEND example in the manual requires this), and a parameter that its
  body does not declare is CHARACTER.
- **An active BIT variable** in program text is replaced by a bit-string
  constant, `'1010...'B`, as a FIXED variable is replaced by its number.
- **A `%REPLACE` name** also represents its constant in preprocessor
  expressions.
- **`PREPTRUNC`** issues a warning when a value is truncated to fit a
  variable or a procedure's RETURNS type, where the PL/I assignment
  itself issues none.
- **`ERROR()`, `WARN()`, and `INFORM()`** count only user-defined
  messages (from `%ERROR` and the related statements), as Table 20-2
  specifies; sections 20.2.4.1 and 20.2.4.2 of the manual, which say
  "warning", contain an error.
- **Limits.** The replacements for one occurrence stop at a depth of 50
  (for a value that contains its own name), calls stop at a depth of
  200, and the procedures of a compilation stop after one million
  statements, each with a message.
- **`LINE()` in the test of a `%IF`** returns the line of its `%THEN`; in
  program text, it returns the line of the call's `)` (or, for a
  STATEMENT procedure, its semicolon).
- **The value of `/VARIANT`** is converted to uppercase unless quoted, as
  DCL treats any value; a quoted value is used as typed.
- **The `%DEACTIVATE` example in the manual** (section 20.2.3.4) is
  incorrect as printed: it assigns to B while B is still an active
  preprocessor variable, which produces `2 = 900;`. Deactivate B first,
  as ACTIVATE.PLI (section 4.5) does.
- **Stream I/O layouts.** LIST items in a print file start at a tab stop
  at least one blank past the previous item. F and E round half away
  from zero (the IBM rule). E(w,d) has d+1 significant digits and writes
  its exponent as LIST does. A field that is too narrow is truncated, as
  section 17.3.1 of the manual specifies, without raising a condition.
  The computed arguments of an EDIT list are evaluated once, before the
  first item of the statement (IBM evaluates them at each use). In a GET
  EDIT, the end of a line ends a field, which is padded with blanks;
  COLUMN past the end of the line moves to the next line (the IBM rule).
  A print file on a volume uses the VMS PRN format; on a terminal, it
  uses FORTRAN carriage control.
- **Files.** The default line size is the width of the terminal for a
  terminal, 132 for a print file elsewhere, and 510 for any other stream
  file. The default page size is 60. On VMS it is the logical name
  SYS$LP_LINES's value less six; govax's run-time library doesn't read it
  yet, though the compiler's listing does. An
  empty line read by GET LIST assigns the null bit string to a BIT
  target. A field can be as long as a string (32767). PAGENO of a closed
  file returns its last page, as LINENO returns its last line.
- **ENDPAGE.** The 1983 manual says both that the line number becomes 1
  after an ON-unit and that it "can increase indefinitely". govax
  continues counting past the end of the page unless the ON-unit starts
  a new page, as IBM PL/I does, and discards the rest of the statement's
  SKIP or LINE.
- **Record I/O.** Where the manuals disagree, govax follows the 1983
  manual. MATCH_GREATER and MATCH_GREATER_EQUAL apply only to the
  statement on which they appear (the User's Guide says until
  overridden). REWRITE and DELETE on a DIRECT file require KEY, and on a
  SEQUENTIAL file they operate on the current record without it (so the
  ORDER_PARTS example in the manual, a DIRECT REWRITE without KEY, is an
  error). `RECORD_ID` is accepted, and so is the User's Guide's
  `RECORD_ID_FROM`. A keyed READ past the end of a fixed-length
  sequential file raises KEY, with ONCODE `RMS$_EOF`. KEY with no ON-unit
  becomes ERROR, which is reported with the KEY condition, the file, and
  the RMS message, and ends the program. The array for a record ID
  contains the block number, then the offset. The order and size of
  PLI_FILE_DISPLAY were defined for govax, as were the layout of
  FILE_ID (the three words of the file identifier, then those of the
  directory) and the use of BIT(1) ALIGNED for every bit.
- **ENVIRONMENT.** The option values in a declaration must be constants
  or whole STATIC or EXTERNAL variables, and a Boolean option in an OPEN
  must be a constant. OWNER_GROUP is from 0 to 255, MULTIBUFFER_COUNT
  from 0 to 127, and EXTENSION_SIZE from 0 to 65,535. A stream file
  ignores the options that only record files use. The buffering and
  checking options set fields in the RMS blocks, which the govax RMS
  does not use. SPOOL prints the file on
  SYS$PRINT when it is closed, if that queue exists. OPEN cannot
  create an indexed file.
- **I/O errors end the program** when an ERROR ON-unit ends normally.
  This includes a conversion error in a GET, with two exceptions: an
  error in a record's size, after which the program continues, and a
  CONVERSION ON-unit (an IBM feature) that corrects the field
  ([section 19](#19-extensions-to-vax-11-pli)). An ON-unit that leaves
  with GOTO continues the program, and the file's next statement is not
  treated as recursive I/O. A PUT STRING or GET STRING that is left in
  this way keeps its working storage for the string until the next
  STRING statement in the same procedure, or in a procedure that called
  it, releases it.
- **Extents computed at run time.** An array assigned to another array
  whose bounds are not both constants is copied using the bounds of the
  target. Under `/CHECK=BOUNDS`, a difference raises `PLI$_SUBRANGEn`,
  where n is the dimension (section 10.1.4 of the manual requires equal
  bounds but names no condition; see [section 5.4](#54-arrays)). A
  DEFINED variable with computed extents is not checked to fit in its
  base (section 9.7 of the manual names no check). A structure parameter
  with `*` members receives a dope vector in a format defined by govax
  ([section 7.6](#76-parameters-and-arguments)), and an `AREA(*)`
  parameter receives a class S descriptor with data type Z and an extent
  of at most 65,535 bytes (`%PLIG-E-AREADESC`;
  [section 8.3](#83-areas-and-offsets)).
- **DATE and TIME** read the clock with `$NUMTIM`. DATE returns
  `yymmdd`, with no century, as Table 19-1 shows; TIME returns
  `hhmmssxx`, where xx is hundredths of a second.
- **The debugger** accepts a PL/I routine by its PL/I name. A name that
  two blocks declare refers to the one that the PL/I scope rules find
  from the point where the program is stopped, or otherwise to the first
  in the program ([section 16.5](#165-debugging)).
- **Traceback line numbers and names** ([section 13](#13-the-macro-file)).
  The manuals show begin blocks as `BEGIN%n` and say nothing about
  ON-units. govax shows an ON-unit as the block that it is, `BEGIN%n` at
  the line of the ON statement. A statement's line is the line on which
  it starts, including any label before it (`TOP:` on line 16 and
  `I = 1;` on line 17 give line 16). A SELECT with no true WHEN and no
  OTHERWISE raises ERROR at the line of the SELECT statement.

**Not yet supported.** The compiler parses and checks these VAX-11 PL/I
forms, then reports them with `%PLIG-E-NOTIMPL`, naming the feature
that is not supported:

- BASED and CONTROLLED arrays of strings whose length is computed at run
  time, and arrays of unaligned bit strings with computed or `*` bounds.
- A member whose size is computed at run time in an array of structures,
  in a union, or in an array whose size is computed; such a member in a
  BASED structure (except through REFER), a CONTROLLED structure, or a
  DEFINED structure; and `BIT(*)` and `CHARACTER(*) VARYING` members.
- INITIAL on a BASED array with computed bounds, or on a member array of
  a structure with computed bounds.
- REFER for the length of a bit string or a VARYING string, REFER in an
  array of structures or a union, strings with REFER in an array with
  REFER, and SIZE of a structure with REFER.
- A string length computed at run time in the extents of a declaration
  or the limits of a DO (it is allowed in an expression, an assignment,
  a test, and an argument).
- An ENTRY statement whose RETURNS differs from that of its procedure,
  and a function entry point in a procedure that is not a function.
- A pseudovariable (`SUBSTR(C, 3, 5)`) as the target of PUT STRING or of
  a GET, and PUT STRING to a whole array with computed bounds.
- In record I/O: a computed Boolean in the ENVIRONMENT list of an OPEN or
  CLOSE; DEFAULT_FILE_NAME or IGNORE_LINE_MARKS computed in a
  declaration; a `CHARACTER(*)` or `BIT(*)` variable or a REFER
  structure as the INTO or FROM variable; and a BIT or picture KEYTO
  variable.
- An array parameter of `CHARACTER(*) VARYING` or `BIT(*)` strings with
  `*` bounds.
- An INITIAL iteration factor that is not an integer.

Permanently omitted: `%DICTIONARY` (the Common Data Dictionary), the SORT
callable interface, and DECnet task-to-task files.

- **GET DATA and PUT DATA** (a govax extension, [section
  10.10](#1010-data-directed-input-and-output-get-data-and-put-data)),
  where the IBM manual is silent or shows only typeset examples. PUT DATA
  writes the value immediately after its `=`, with the blanks that its
  conversion produces (a FIXED BINARY(31) value of 22 is written as
  `I=            22`), and writes a string in apostrophes with nothing
  before it (the typeset IBM examples show `Z= 'ABC'`). The semicolon
  follows the last item with no blank, in a column reserved for it, so an
  item that would end exactly at the end of a line starts on the next
  line. The leaf member of an array of structures is written with all
  its subscripts after the complete name. GET DATA treats the end of its
  input after a name as the end of the statement (with ENDFILE at the
  next GET), treats empty lines as blanks, accepts a value on the line
  after its `=`, and treats `A=,` as a null field (A is unchanged).
  DATAFIELD returns the whole invalid assignment, up to 255 characters,
  with any line end in it replaced by a blank (the part of a value
  before a line end is omitted when the value continues on the next
  line). The default message for NAME is a warning that names the file,
  as ONFILE does. A name with more than eight subscripts is a syntax
  error.

## 18. PCALC: a complete program

PCALC is fcalc, the calculator described in
[section 6.6](USERS-GUIDE.md#fcalc-a-calculator) of the user's manual,
rewritten in VAX-11 PL/I. It has the same commands, expressions,
functions, matrices, numerical methods, tables and graphs, and saved
files, and prints the same output lines, with its own prompt
(`pcalc> `) and messages (`%PCALC-`). It is the govax example of a
complete PL/I program: about 15,000 lines in 15 files of procedures and
14 files of declarations, commented for a reader who is learning PL/I.
The supplied SYLOGIN.COM defines PCALC as a foreign command for
`SYS$SYSTEM:PCALC.EXE` (`PCALC 2^10 + 1` prints 1025). HELP PCALC refers
to HELP FCALC, which the PCALC HELP command also displays. The sources
are on the system volume in `SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]`, with
the procedure that builds the program, `BUILDPCALC.COM`.

PL/I has no modules, so each fcalc module becomes two files.
`PCxxxx.PLI` contains its procedures, each an external procedure.
`PCxxxx.INC` contains what other files need from it, which they include
with `%INCLUDE`: its constants (`%REPLACE`), the templates of its
structures (BASED, copied with LIKE), the ENTRY declarations of its
procedures (with the descriptors of their structure parameters kept in
preprocessor variables, `%VALUE_D`, so that each is written only once),
and its state, an EXTERNAL structure that every file that includes it
shares.

| File | Contents | PL/I features illustrated |
| --- | --- | --- |
| `PCKINDS.INC` | The limits and constants that every file shares | `%REPLACE`; floating-point constants in STATIC variables, each converted once from its exact value; the introductory notes on files, procedures, and include files |
| `PCPLATFORM.PLI` | The text of the foreign command, HELP, and whether a READ ends a prompt's line | Calling LIBRTL and LBRSHR; an ENTRY parameter, the routine that LBR$OUTPUT_HELP calls with each line |
| `PCMESSAGES.PLI` | Output to a separate print file, and the messages | PUT EDIT with and without SKIP, with a prompt's line left open and displayed at the terminal; a null ENDPAGE ON-unit; an EXTERNAL structure for state |
| `PCVALUES.PLI` | A VALUE (a complex number and an error) and its guarded arithmetic | Structures declared LIKE a template as parameters; a function's structure result as the last parameter, so that `CALL V_ADD(A, A, A)` is safe; PUT STRING with E and F formats |
| `PCARRAYS.PLI` | Scalars, vectors, and matrices, with an array's elements in a separate block | A BASED structure whose array bound is a count with REFER; ALLOCATE and FREE |
| `PCLEXER.PLI` | The lexical analyzer | The string built-in functions; GET STRING ... LIST to read a number |
| `PCTREE.PLI` | Expressions as trees, and the recursive descent parser | POINTERs and `P->NODE.KID`; recursion |
| `PCSYMBOLS.PLI` | Variables and functions in binary search trees | POINTER parameters that are a caller's link; internal procedures; ENTRY parameters as callbacks |
| `PCFUNCS.PLI` | The built-in functions | MTHRTL through the built-in functions; arrays with `*` bounds; begin blocks whose array bounds are computed when they start |
| `PCPOLY.PLI` | Polynomial roots, `poly`, and `polyval` | Arrays of structures with `*` bounds |
| `PCMATRIX.PLI` | The matrix functions: products, LU solve, inverse, determinant, rank, norms, eigenvalues | Two-dimensional arrays of structures created in begin blocks and passed as a whole; FLOAT BINARY(113) for an exact product; MTH$CGABS and MTH$CGSQRT |
| `PCEVAL.PLI` | The evaluator | A recursive walk, with each call's frame an AUTOMATIC structure accessed through a POINTER (NULL() where a Fortran OPTIONAL argument is absent) |
| `PCNUMERIC.PLI` | SOLVE, INTEGRATE, DIFF, ROOTS | Labeled DO groups exited by LEAVE; internal procedures that share their host's variables |
| `PCPLOT.PLI` | TABLE and PLOT | BASED arrays declared outside every procedure, with bounds that are STATIC variables declared there; TRIM with three arguments |
| `PCSTATE.PLI` | SAVE, LOAD, `@`, LOG | FILE VARIABLEs, including an array of them for files open at the same time; ON ENDFILE, ON UNDEFINEDFILE, and ON ERROR; ENVIRONMENT(APPEND); `%INCLUDE LIB$FIND_FILE;` and SYS$NUMTIM |
| `PCALC.PLI` | The main program: the prompt and the command words | OPTIONS(MAIN); internal procedures that share the session's variables; record READ from SYS$INPUT |

The build consists of a PLI command for each file, in the order above
(each file after the files whose include files it reads), followed by
one LINK command:

```text
$ PLI/G_FLOAT PCPLATFORM
$ ...                              ! and so on, PCMESSAGES through PCALC
$ LINK/EXECUTABLE=PCALC PCALC,PCPLATFORM,PCMESSAGES,PCVALUES,PCARRAYS,-
_$ PCLEXER,PCTREE,PCSYMBOLS,PCFUNCS,PCPOLY,PCMATRIX,PCEVAL,PCNUMERIC,-
_$ PCPLOT,PCSTATE
```

`/G_FLOAT` is required: with it, the FLOAT BINARY(53) values in PCALC
are G_floating, equivalent to REAL(8) in fcalc, whose range extends past
1E300; with D_floating, the range would end near 1E38. PCALC performs
the arithmetic of fcalc in the same order. Where fcalc relies on the
Fortran COMPLEX type (a product as the VMS routine OTS$MULCG_R3 computes
it, with each product rounded before the sum, and the MTHRTL complex
magnitude and square root), PCALC does the same, so every number it
prints matches fcalc to the last digit. PCALC was built in every mode
the compiler supports (`/OPTIMIZE` and `/NOOPTIMIZE`, both paging
modes, `/CHECK=ALL`, and `/DEBUG`), and each build printed the same
lines as fcalc for each of the eleven fcalc test scripts.
`/LIST/CROSS_REFERENCE/SHOW=ALL/MACHINE_CODE` compiles every file
without a message. Under the debugger, a breakpoint in the evaluator
stops at each level of a user function's recursion, and an expression
tree can be followed through its pointers
(`EXAMINE FN->FUNCTION_ENTRY.BODY->NODE.KID->NODE.OP`).

## 19. Extensions to VAX-11 PL/I

govax PL/I is VAX-11 PL/I: where the two would differ, the VAX manuals
take precedence ([section 17](#17-differences-from-vax-11-pli) lists the
choices made where the manuals are silent). A few features come from
other sources, chosen because a VAX-11 PL/I program loses nothing by
their presence. A program that uses one of them compiles only on govax.
The compiler accepts them without comment. PCALC
([section 18](#18-pcalc-a-complete-program)) uses none of them, so it
remains a VAX-11 PL/I program.

- **Complex data**, from IBM PL/I: the COMPLEX (CPLX) attribute on FIXED
  and FLOAT data of every base and precision, including H_floating;
  imaginary constants (`2.5I`); `+ - * / **`, `=`, and `^=`; the built-in
  functions COMPLEX, REAL and IMAG (also as pseudovariables), CONJG, ABS,
  and the mathematical functions of a complex argument; conversion to and
  from characters (`1.5+2.0I`); LIST, DATA, and the C format item of
  EDIT; and EXAMINE and DEPOSIT ([section 6.11](#611-complex-data)). Not
  supported: complex pictures, and complex arguments to the other
  built-in functions. Where the IBM documentation leaves a choice open,
  govax makes the following choices. TAN, TANH, SINH, and COSH of a
  complex value overflow where COSH or SINH of twice a part overflows.
  ATAN and ATANH fail at ±1 and ±i, through LOG of 0. A FIXED quotient
  overflows where its denominator, C\*\*2 + D\*\*2, overflows. The
  debugger's command line accepts `2-10I` but not a part with an
  exponent (`2-1E1I`).
- **Data-directed input and output**, from IBM PL/I: `GET DATA` and
  `PUT DATA`, with or without a data list, in which each value is
  written and read as an assignment with its variable's name; the NAME
  condition, with the VMS value `PLI$_NAME`, for an assignment that GET
  DATA cannot perform; and the DATAFIELD built-in function, which returns
  the assignment that raised the condition ([section
  10.10](#1010-data-directed-input-and-output-get-data-and-put-data)).

The remaining extensions also come from IBM PL/I. They are common forms
in IBM PL/I programs, each adapted to VAX-11 PL/I where the two
languages overlap:

- **ITERATE** `[label]`: continues with the next iteration of the
  innermost enclosing iterative DO group, or of the group that the label
  names, as if its END had been reached: its UNTIL is tested and its
  control variable is incremented. Within a noniterative `DO;`, it
  continues with the enclosing loop.
- **DO UPTHRU and DOWNTHRU**: `DO I = 1 UPTHRU N;` executes with I = 1,
  2, ..., and compares I with N *after* each iteration, incrementing it
  by 1 only if it has not reached N. So `DO I = 2147483645 UPTHRU
  2147483647;` ends with I at the largest FIXED BINARY(31) value without
  FIXEDOVERFLOW, and `DO H = 2 DOWNTHRU 0;` steps down to 0. The body
  executes at least once. WHILE and UNTIL can follow, as with TO.
- **DO LOOP** and **DO FOREVER**: a loop with no test, exited by LEAVE,
  GOTO, RETURN, or STOP.
- **Compound assignments** `+=` `-=` `*=` `/=` `**=` `||=` `&=` `|=`,
  with the operator written immediately before the `=`: `X *= Y + Z` is
  equivalent to `X = X * (Y + Z)`. Only one target is allowed. IBM
  evaluates the subscripts of a target once, whereas govax would
  evaluate them twice, which a function reference in a subscript could
  detect, so that form produces `NOTIMPL`.
- **SELECT (e)**: e is evaluated once, before the first WHEN, and each
  of the expressions of a WHEN clause, of which there can be any number,
  is compared with it by the rules of `=`; `WHEN (1, 3)` is true if
  either is equal. e must be computational, with a length known during
  compilation. **OTHER** is a synonym for OTHERWISE.
- **UNALIGNED** and **NONVARYING**: the IBM names for the VAX-11 PL/I
  defaults. UNALIGNED can be specified on a structure, which the VAX-11
  PL/I ALIGNED attribute cannot; NONVARYING is used with CHARACTER or
  BIT.
- **ALLOCATE and FREE of a list**: `ALLOCATE A SET(P), B, C;` and `FREE
  P->A, B, C;` process each item in turn, as separate statements would.
- **Array expressions**: an assignment to a whole array can compute any
  expression of arrays of the same shape, element by element in
  row-major order: `A = B + C * 2`, `A = -B`, `A = SQRT(B)`,
  `T = S || 'X'`, a scalar as any operand, and `A += 1`. Every array in
  the expression must have the dimensions of the target, and its bounds
  where both are constants (`%PLIG-E-ARRAYSHAPE`, `ARRAYBOUNDS`); bounds
  known only at run time are not compared. A **cross section**, `M(2,*)`,
  consists of the elements with that subscript, a one-dimensional array
  in this example. It can appear wherever an array can appear in such an
  expression or as its target: `M(1,*) = M(2,*) * 10`. A member of an
  array of structures is also an array: `S.Y = S.X * S.X`. A cross
  section cannot yet be an argument (`%PLIG-E-CROSSSECT`).
- **Array built-in functions**: `SUM(x)` and `PROD(x)` of an arithmetic
  array expression (for FIXED, the result is FIXED with 31 digits, a sum
  keeps the scale of x, and a product of non-integers is FLOAT; for
  FLOAT, the result has the type of x); `ANY(x)` and `ALL(x)`, which
  combine the bits of the elements with OR and AND, so that `ANY(B > 3)`
  is true if any element is greater than 3; and `POLY(x, y)`, which is
  `x(m) + x(m+1)*y + ... + x(n)*y**(n-m)` for a one-dimensional FLOAT
  array. Each can be part of an array expression or a test, which
  computes it again each time it is reached.
- **String built-in functions**: `UPPERCASE(x)` and `LOWERCASE(x)`
  (TRANSLATE of the letters); `REPEAT(x, y)`, which is x followed by y
  more copies of x (the COPY count plus one; x alone for a y of 0 or
  less); `LEFT(x, n[, z])`, `RIGHT(x, n[, z])`, and `CENTER(x, n[, z])`
  (also `CENTRE`, the IBM CENTERLEFT), which place x in n characters
  padded with z or with blanks (CENTER places an odd pad character on
  the right, and truncates a longer x equally at both ends);
  `REVERSE(x)`; `INDEXR`, `SEARCHR`, and `VERIFYR(s, c[, n])`, which are
  INDEX, SEARCH, and VERIFY from the right, starting at position n (by
  default, the length of s), and return 0 if n is outside the range 0 to
  the length of s; `TALLY(s, c)`, the number of positions in s at which c
  starts, including overlapping occurrences; and `MAXLENGTH(x)`, the
  maximum length of a string (for a `CHARACTER(*) VARYING` parameter,
  taken from its descriptor). These functions accept character strings.
- **DATETIME()**: the date and time at run time, as CHARACTER(17), in the
  form `yyyymmddhhmmssttt`, where ttt is milliseconds (hundredths
  followed by a 0). The IBM functions DAYS, DAYSTODATE, SECS, and
  SECSTODATE, with their date patterns, are not supported.
- **Integer and arithmetic built-in functions**: `REM(x, y)`, the
  remainder with the sign of x (MOD returns the sign of y); `IAND`,
  `IOR`, `IEOR(x, y, ...)`, and `INOT(x)`, which operate on the bits of
  FIXED BINARY(31) values; `ISLL(x, n)` and `ISRL(x, n)`, which shift the
  32 bits of x logically, shifting in zeros, returning 0 for an n of 32
  or more and treating a negative n as 0; `RAISE2(x, n)`, which is x
  times 2 to the power n, computed for an integer by a shift;
  `PRECISION(x, p[, q])` (`PREC`), which is x at precision p, with scale
  q for a FIXED value; and `SUBTRACT(x, y, p[, q])`, which is
  `ADD(x, -y, p, q)`. The integer functions accept and return FIXED
  BINARY(31), because VAX-11 PL/I has neither UNSIGNED nor FIXED
  BINARY(63).
- **Programmer-named conditions**: `DECLARE C CONDITION;` (or no
  declaration: a name that ON, SIGNAL, or REVERT `CONDITION(C)` uses
  without a declaration is declared implicitly as a CONDITION, EXTERNAL),
  followed by `ON CONDITION(C) ...`, `SIGNAL CONDITION(C);`, and
  `REVERT CONDITION(C);`. Each is a VAXCONDITION whose value is the
  address of a datum, which is the same in every module of the program.
  A named condition that is signaled with no ON-unit becomes the PL/I
  ERROR condition, with the VAXCONDITION message as a warning, and the
  program continues. (The IBM default is only a message; here an ERROR
  ON-unit sees the condition.)
- **CONVERSION, ONSOURCE, and ONCHAR**: a character that a conversion
  cannot accept (in a conversion of a character string to a number or
  to a bit string) raises `CONVERSION` before the ERROR that VAX-11 PL/I
  raises. In the ON-unit, `ONSOURCE()` returns the text being converted
  (up to 255 characters), and `ONCHAR()` returns the invalid character:
  the first character that cannot appear in such a string, or the first
  nonblank character (a govax rule). Assigning to either,
  `ONSOURCE() = '99';` or `ONCHAR() = '0';`, corrects the text, and when
  the ON-unit returns, the conversion starts again with the corrected
  text. This also applies to an item of a GET, which then continues with
  the next item. If the ON-unit returns without correcting the text, or
  if there is no ON-unit, ERROR is raised with `PLI$_CNVERR`, as before.
  The ANYCONDITION ON-unit of a VAX-11 PL/I program does not receive
  CONVERSION, so it behaves as it always has. Invalid characters in a
  picture or an edit, and a number that is too large, still raise
  ERROR.
- **SUBSCRIPTRANGE and STRINGRANGE** (`SUBRG`, `STRG`): under
  `/CHECK=BOUNDS`, a subscript outside its bounds, or a SUBSTR position
  or length outside its string, raises the condition first and then, if
  its ON-unit returns, the ERROR that VAX-11 PL/I raises. (That is the
  IBM rule for SUBSCRIPTRANGE; for STRINGRANGE, IBM continues with a
  revised SUBSTR, which govax does not.) ANYCONDITION does not handle
  these conditions. Condition prefixes, such as `(SUBRG):`, are not
  supported: `/CHECK` enables the checks. The IBM SIZE condition is not
  supported either (FIXEDOVERFLOW is the VAX-11 PL/I equivalent).
- **Hexadecimal constants**: `'414243'X` is the characters `ABC`, two
  hexadecimal digits for each character, and `'FF'XN` is a FIXED
  BINARY(31) value of 1 to 8 digits, taken as the bits of a longword, so
  `'FFFFFFFF'XN` is -1. An underscore between digits is ignored. Only a
  string of hexadecimal digits accepts the suffix: `'Total'X` is still a
  string followed by the name X.
