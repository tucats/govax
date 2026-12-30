# govax FORTRAN User's Manual

This is the user's manual for FORTRAN on govax. It describes the FORTRAN
command, the languages that the command compiles (VAX FORTRAN V5.0, and
Fortran 90 and 95), FTNRTL (the FORTRAN run-time library), and how to
optimize, debug, and run the programs that you build. It is a companion to
the [govax User's Manual](USERS-GUIDE.md), which describes the rest of the
system (DCL, files and volumes, MACRO-32, LINK, LIBRARY, RUN, and the
debugger), to the [govax MACRO-32 User's Manual](MACRO32-MANUAL.md),
which describes the assembly language that the compiler writes, and to
[Inside govax's FORTRAN](FORTRAN-INTERNALS.md), which describes how the
compiler and FTNRTL work.

The examples in this manual were run on govax, and the output shown is the
output that govax printed. Where an example was shortened, `...` marks the
omission.

## Contents

1. [A first program](#1-a-first-program)
2. [Language summary](#2-language-summary)
3. [The FORTRAN command](#3-the-fortran-command)
4. [Source form, directives, and INCLUDE](#4-source-form-directives-and-include)
5. [The MACRO file](#5-the-macro-file)
6. [FTNRTL, the run-time library](#6-ftnrtl-the-run-time-library)
7. [Differences from VAX FORTRAN](#7-differences-from-vax-fortran)
8. [Calling VMS from FORTRAN](#8-calling-vms-from-fortran)
9. [The optimizer (/OPTIMIZE)](#9-the-optimizer-optimize)
10. [Debugging a compiled program](#10-debugging-a-compiled-program)
11. [A large program, and running on VMS](#11-a-large-program-and-running-on-vms)
12. [Recursive and reentrant routines](#12-recursive-and-reentrant-routines)
13. [Fortran 90](#13-fortran-90)
    - [Source form and spellings](#source-form-and-spellings)
    - [Declarations and kinds](#declarations-and-kinds)
    - [The intrinsic procedures](#the-intrinsic-procedures)
    - [Portable programs](#portable-programs)
    - [Control constructs](#control-constructs)
    - [Arrays as values](#arrays-as-values)
    - [Procedures and interfaces](#procedures-and-interfaces)
    - [Derived types](#derived-types)
    - [Input and output](#input-and-output)
    - [Dynamic arrays](#dynamic-arrays)
    - [Modules](#modules)
    - [Pointers](#pointers)
    - [Fortran 95](#fortran-95)
    - [fcalc: a complete program](#fcalc-a-complete-program)
    - [Compatibility with gfortran and VMS](#compatibility-with-gfortran-and-vms)
    - [Fortran 90 features not yet supported](#fortran-90-features-not-yet-supported)

---

govax has a FORTRAN compiler. It accepts VAX FORTRAN V5.0, which is
FORTRAN-77 with DIGITAL's extensions, as the 1988 *VAX FORTRAN Language
Reference Manual* describes it. This document calls that book *the
language manual*. Like VAX FORTRAN, the compiler writes an object module,
which LINK links against FTNRTL, the govax FORTRAN run-time library:

```text
$ FORTRAN SQUARES          ! SQUARES.FOR -> SQUARES.OBJ
$ LINK SQUARES             ! SQUARES.OBJ + FTNRTL.EXE -> SQUARES.EXE
$ RUN SQUARES
```

The compiler generates MACRO-32, which the FORTRAN command assembles with
the govax MACRO assembler as it goes. The `/MACRO` qualifier keeps that
MACRO-32 source as a file, `SQUARES.MAR`, so that you can read it beside
the program ([section 5](#5-the-macro-file)) or assemble it yourself.

The goal is programs that compile and run correctly, as the language manual
defines the language and its run-time behavior. Matching the object code,
messages, or listings of DIGITAL's compiler is not a goal.

**What the compiler does.** The compiler accepts every statement of the
language and gives every declaration its meaning and its storage. It
compiles every expression, in every type, with every intrinsic function; all
of the control statements and subprograms; and every I/O and file
statement. It checks each FORMAT statement as it compiles it. FTNRTL
performs the input and output of the program:

- formatted input and output, with every edit descriptor and with variable
  format expressions;
- list-directed, namelist, and unformatted input and output;
- sequential, direct, and keyed access, on sequential, relative, and
  indexed files, through OPEN (including USEROPEN=), CLOSE, INQUIRE,
  REWIND, BACKSPACE, ENDFILE, DEFINE FILE, FIND, REWRITE, DELETE, and
  UNLOCK ([section 2](#2-language-summary)).

DIGITAL's data extensions also compile, including structures and records.
A program can use VMS as VMS programmers did: definition modules, system
services and RTL routines, condition handlers, ASTs, exit handlers, and the
system subroutines ([section 8](#8-calling-vms-from-fortran)). By default the
compiler optimizes the code that it generates
([section 9](#9-the-optimizer-optimize)). It produces listings, cross
references, and run-time checks ([section 3](#3-the-fortran-command)), and
supports the debugger ([section 10](#10-debugging-a-compiled-program)). From
a later DEC FORTRAN it adds recursive routines, which ASTs and condition
handlers can also enter while they are running
([section 12](#12-recursive-and-reentrant-routines)). The largest omission
from the language is the DICTIONARY statement
([section 7](#7-differences-from-vax-fortran)).

The same compiler also compiles Fortran 90: free source form, kinds, array
expressions, dynamic arrays, derived types, modules, pointers, interfaces,
and the intrinsic procedures and I/O of Fortran 90. A program can mix both
languages ([section 13](#13-fortran-90)).

**How it was verified.** A real program, DUNGEON, compiles and plays on
govax. The same game, built with another compiler and on VMS itself, printed
the same lines ([section 11](#11-a-large-program-and-running-on-vms)).
fcalc, the calculator that govax ships, is a Fortran 90 program of 11,000
lines. It prints the same lines on govax, under gfortran, and on VMS 7.1
([section 13](#13-fortran-90)). [Inside govax's FORTRAN](FORTRAN-INTERNALS.md)
is a tour of how the compiler works.

| To learn about | See |
| --- | --- |
| Compiling and running a program | [1](#1-a-first-program) |
| The language that the compiler accepts | [2](#2-language-summary) |
| The qualifiers of the FORTRAN command | [3](#3-the-fortran-command) |
| Source forms, INCLUDE, directives, and definition modules | [4](#4-source-form-directives-and-include) |
| Reading the MACRO file | [5](#5-the-macro-file) |
| The run-time library | [6](#6-ftnrtl-the-run-time-library) |
| Omissions, and the choices that govax makes | [7](#7-differences-from-vax-fortran) |
| System services, RTL routines, handlers, and ASTs | [8](#8-calling-vms-from-fortran) |
| The optimizer | [9](#9-the-optimizer-optimize) |
| The debugger | [10](#10-debugging-a-compiled-program) |
| A large program, and running programs on VMS | [11](#11-a-large-program-and-running-on-vms) |
| Recursive routines, and routines that ASTs can enter | [12](#12-recursive-and-reentrant-routines) |
| Fortran 90: the language, unsupported features, and fcalc, a complete program | [13](#13-fortran-90) |

## 1. A first program

This program fills an array and prints the mean of its values, which a
function computes:

```text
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

Compile, link, and run the program as follows. FORTRAN and LINK display
nothing when there are no errors:

```text
$ FORTRAN AVERAGE
$ LINK AVERAGE
$ RUN AVERAGE
Mean:   3.750000
```

The compiler checks the program units of a file against each other. If you
omit `MEAN` from the REAL statement of the main program, the first letter
of the name makes `MEAN` an INTEGER function there, and the compiler
reports the conflict:

```text
$ FORTRAN AVERAGE
%FORT-E-FUNCTYPE, the function MEAN is REAL (line 8), but is used here as INTEGER
  at line 5 of DUA1:[WORK]AVERAGE.FOR;1
        PRINT *, 'Mean:', MEAN(V, 4)
  ------------------------^
%FORT-E-ENDNOOBJ, DUA1:[WORK]AVERAGE.FOR;1 completed with 1 diagnostic - object deleted
```

A program can consist of several files, each compiled separately. The files
share data through common blocks. A common block of a given name is the
same storage in every unit that declares it, regardless of the names that
each unit gives to its parts. The initial values of a block can come from a
BLOCK DATA unit in a file of its own. An EXTERNAL statement that names the
BLOCK DATA unit tells LINK that the program needs that unit, which no code
calls. With these three files:

```text
      PROGRAM STORE                   ! STORE.FOR
      EXTERNAL START
      COMMON /SHARED/ COUNT, TOTAL(3)
      INTEGER COUNT
      COUNT = 7
      CALL SHOW
      END

      SUBROUTINE SHOW                 ! SHOW.FOR
      COMMON /SHARED/ N, T(3)
      PRINT *, N, T
      END

      BLOCK DATA START                ! START.FOR
      COMMON /SHARED/ COUNT, TOTAL(3)
      INTEGER COUNT
      DATA TOTAL /3*2.5/
      END
```

compile, link, and run the program as follows:

```text
$ FORTRAN STORE,SHOW,START
$ LINK STORE,SHOW,START
$ RUN STORE
          7   2.500000       2.500000       2.500000
```

The govax `testdata/fortran` directory holds more programs, each with the
output that it prints. Programs that consist of several files are in its
`modules` subdirectory.

## 2. Language summary

This section summarizes the language that the compiler accepts. A section
number that is not a link refers to the language manual.

- **Program units:**
  - A main program, with or without a PROGRAM statement.
  - SUBROUTINE.
  - FUNCTION of any type. The type is given in the FUNCTION statement, by a
    type statement, or by the first letter of the name. A CHARACTER
    function has a fixed length, or is `CHARACTER*(*)` and takes its length
    from the unit that references it.
  - ENTRY in a SUBROUTINE or FUNCTION. Each entry point has a dummy
    argument list of its own. The entry points of a function can be of any
    types that can share a value (section 6.2.4.1 of the language manual).
  - `*` alternate returns in the dummy argument list of a SUBROUTINE or
    ENTRY statement.
  - BLOCK DATA, named or unnamed, which holds declarations and initial
    values for named common blocks.
  - END.

  A file can hold several units.
- **Declarations:**
  - Type statements of every type and length: BYTE; LOGICAL `*1`, `*2`,
    `*4`; INTEGER `*2`, `*4`; REAL `*4`, `*8`, `*16`; DOUBLE PRECISION;
    COMPLEX `*8`, `*16`; DOUBLE COMPLEX; and CHARACTER`*n` and `*(expr)`.
    `CHARACTER*(*)` declares a dummy argument, the name of the function
    itself, or a PARAMETER constant.
  - DIMENSION and VIRTUAL, which declare variables and arrays of up to 7
    dimensions with constant bounds. A lower bound is given with a colon,
    as in `V(0:9)`. A bound can be a constant expression, and a REAL bound
    is truncated. The last upper bound of a dummy array can be `*`, as in
    `A(3,*)`.
  - Adjustable dummy arrays, such as `A(M,N)` or `X(-I/2:I/2,J)`, whose
    bounds come from dummy arguments or from variables in common blocks.
    The bounds are computed once each time the subprogram is entered. An
    adjustable array can also have an assumed size (`A(1:N,1:*)`) and a
    passed length (`CHARACTER*(*) A(N)`). An entry point computes the
    bounds of the arrays that its own argument list defines: the arrays in
    its list whose bounds use only its other dummy arguments and common
    variables.
  - COMMON, blank and named. Units that declare a block of the same name
    share its storage, each unit with names of its own. The names are laid
    out in order with no gaps, and the block is as long as its longest
    declaration.
  - EQUIVALENCE, with arrays, elements, and substrings. An element of a
    multidimensional array can also be given by one subscript, its element
    number. EQUIVALENCE can extend a common block at its end, but never
    before its start.
  - SAVE, which is accepted and checked. It changes nothing, since every
    variable keeps its value from call to call.
  - EXTERNAL, which declares that a name is a routine outside the unit,
    even one that has the name of an intrinsic function. Naming a BLOCK
    DATA unit in an EXTERNAL statement makes LINK find it in a library.
    INTRINSIC declares that a name is a FORTRAN intrinsic function. A name
    in either statement, used as an argument, passes the routine (see
    **Arguments**, below).

  Every variable receives storage, and names of every type can be used in
  statements. Undeclared names have the implicit types: names that begin
  with I to N are INTEGER, and the rest are REAL, unless an IMPLICIT
  statement specifies otherwise. With IMPLICIT NONE, every name must be
  declared. The statements must come in the order that the language sets:
  IMPLICIT, then the other declarations, then statement function
  definitions, then the executable statements.
- **Initial values:** DATA statements, with implied-DO lists and repeat
  counts (`DATA (B(I), I=1,10,2) /5*1/`), and values between slashes in a
  type statement (`INTEGER M(3)/1, 2*7/`). The compiler converts each value
  as follows:
  - A number is converted to the type of the item.
  - An octal or hexadecimal constant is extended or truncated on the left.
  - A character or Hollerith constant, even for a numeric item, is padded
    with blanks or truncated on the right.
  - An integer from 0 to 255 is the character code of a CHARACTER\*1 item.

  Any named common block can be initialized from any unit. Blank common,
  dummy arguments, and a byte that the same file already initializes
  cannot be. If two separately compiled modules initialize the same byte of
  a block, the byte receives the value that LINK leaves, which is the value
  of the last module.
- **Arguments:** A CALL or a function reference passes a number by
  reference and a CHARACTER value by descriptor.
  - An argument can be omitted, as in `CALL S(A, , B)` or
    `STATUS = SYS$GETSYIW(,,,LIST,IOSB,,)`. An omitted argument passes a
    longword 0. `F(,)` has two null arguments, and `F()` has none. A
    subscript, an argument of an intrinsic function, and an argument of a
    statement function cannot be omitted.
  - A name in an EXTERNAL or INTRINSIC statement passes the routine. The
    routine that receives it calls it through its dummy argument, as
    `CALL P(X)` or `Y = F(X)`. The passed routine can be of any type and
    can have alternate returns. The receiving routine can pass it on, if
    it names the dummy argument in an EXTERNAL statement or has already
    called it. A CHARACTER function is passed with the length that the
    passing unit declares, so a dummy argument declared `CHARACTER*(*) F`
    has that length.
  - A Hollerith constant, `4HABCD`, passes its bytes by reference, for a
    numeric dummy argument.
  - `%VAL(X)` passes a value as a longword. The value can be an integer or
    logical value, which is sign-extended if it is shorter than a
    longword, or a REAL\*4 value. `%REF(X)` passes an argument by
    reference (for a CHARACTER value, the address of its text), and
    `%DESCR(X)` passes it by descriptor, as Table 6-1 of the language
    manual allows. These functions are for routines that are not written
    in FORTRAN.
  - `%LOC(X)` returns the INTEGER\*4 address of a variable, array, element,
    substring, or procedure, in any expression. It returns 0 for a null
    argument.

  A FORTRAN routine is an ordinary procedure of the VAX calling standard,
  so it can also be a condition handler, an AST routine, or a routine that
  `LIB$CALLG` calls.
- **Constants:** PARAMETER, in both forms. In `PARAMETER (N=10)`, N has its
  declared or implicit type, and the value is converted to that type. In
  `PARAMETER N=10`, N has the type of its value. A value is a constant
  expression of any type. It can use `+ - * /`, `**` with an INTEGER
  exponent, `//`, the relational and logical operators, and the functions
  MIN, MAX, ABS, MOD, ICHAR, NINT, DIM, DPROD, CMPLX, CONJG, IMAG, IAND,
  IOR, IEOR, NOT, ISHFT, LGE, LGT, LLE, LLT, and CHAR of constants. The name
  of a constant can be used in declarations and statements.
- **Expressions:**
  - INTEGER, REAL, COMPLEX, LOGICAL, and character constants.
  - `+ - * /` and unary minus, on INTEGER, REAL, and COMPLEX values of every
    length. REAL\*4 is F_floating. REAL\*8 is D_floating, or G_floating
    with `/G_FLOATING`. REAL\*16 is H_floating. COMPLEX\*8 is a pair of
    F_floating values, and COMPLEX\*16 is a pair of D_floating or
    G_floating values.
  - Mixed operations, with the usual conversions. INTEGER division
    truncates. Two INTEGER\*2 values are computed in a word, and a word
    that overflows wraps. A REAL\*4 value beside a REAL\*8 value is widened
    exactly, and a REAL\*8 value assigned to a REAL\*4 variable is rounded.
    A number beside a COMPLEX value is the real part of a complex value
    whose imaginary part is 0.0. A COMPLEX value assigned to a numeric
    variable assigns its real part. A COMPLEX\*8 value beside a REAL\*8
    value becomes a COMPLEX\*16 value.
  - The relational operators (`.EQ.` and related operators). Only `.EQ.`
    and `.NE.` apply to COMPLEX values, which are equal if both parts are
    equal.
  - `.NOT.`, `.AND.`, `.OR.`, `.EQV.`, `.NEQV.`, and `.XOR.`, on LOGICAL
    values of every length, or bit by bit on INTEGER values.
  - Array elements and function references.
  - CHARACTER variables, array elements, and substrings, such as `S(2:5)`,
    `S(I:)`, and `NAMES(K)(:J)`. The bounds of a substring can be
    expressions. A constant bound must be within the variable.
  - Comparison of character values, in ASCII order. The codes compare as
    unsigned bytes, so code 200 comes after `Z`. The shorter value is
    compared as though it were padded with blanks.
  - Concatenation (`//`). The value is built in a temporary before it is
    used, so `S = S(2:) // S(1:1)` gives the correct result. The temporary
    is as long as the value can be. When that length is not known at
    compile time, as with a passed-length dummy argument, the temporary is
    a dynamic string from LIB$SGET1_DD, which LIB$SFREE1_DD frees at the
    end of the statement.
  - `**` on every numeric type: an INTEGER, REAL, or COMPLEX base, with an
    INTEGER, REAL, or COMPLEX exponent.
- **Intrinsic functions:** All of the functions in Table D-3 of the
  language manual, by their generic or their specific names. A generic
  name is resolved by the types of the arguments; a small constant beside
  an INTEGER\*2 argument counts as an INTEGER\*2.
  - Generated in line: ABS, IABS, MAX, MIN, MAX0, MIN0, MAX1, MIN1, AMAX0,
    AMIN0, DIM, IDIM, SIGN, ISIGN, and MOD of INTEGER values (each of every
    length); INT, IFIX, NINT, IDNINT, IQNINT, ZEXT, REAL, FLOAT, SNGL, DBLE,
    DFLOAT, QEXT, QFLOAT, and their specific names, which return the
    default integer (INTEGER\*2 under `/NOI4`) where footnote 10 of
    Table D-3 specifies it; CMPLX, DCMPLX, AIMAG, DIMAG, DREAL, CONJG,
    DCONJG, and DPROD; IAND, IOR, IEOR, NOT, ISHFT by a constant count,
    IBITS, IBSET, IBCLR, and BTEST; LEN, INDEX, ICHAR, CHAR, LLT, LLE, LGT,
    and LGE; and NWORKERS (which returns 1) and SIZEOF. ISHFTC calls the
    FTNRTL routine `FTN$IISHFTC` or `FTN$JISHFTC`.
  - Called in MTHRTL, with the arguments passed by reference: SQRT, EXP,
    LOG, LOG10, the trigonometric functions in radians and in degrees,
    their inverses, and the hyperbolic functions, of every REAL type and
    (where Table D-3 lists them) every COMPLEX type; AINT, ANINT, and MOD
    of REAL values; CABS and CDABS; and ISHFT by a count that is not
    constant (`MTH$JISHFT`, `MTH$IISHFT`).

  The MTHRTL routine is named for the specific name, with the letter of
  the floating format where that differs from the name: `MTH$SQRT`,
  `MTH$DSQRT` (`MTH$GSQRT` under `/G_FLOATING`), `MTH$HSQRT` for QSQRT,
  and `MTH$ATAND2` for ATAN2D. A REAL\*16 or COMPLEX\*16 value is returned
  through a hidden first argument, the address of the place for the value.
- **Intrinsic function names as arguments:** A name in an INTRINSIC
  statement that is given as an actual argument passes the address of its
  routine, which the called routine can call with CALLS. For most names
  the routine is in MTHRTL (`MTH$SIN`, `MTH$JIABS`). For the 28 names that
  MTHRTL lacks, the routine is in FTNRTL (see the table in
  [section 6](#6-ftnrtl-the-run-time-library)): LEN, INDEX, ICHAR, CHAR,
  the lexical comparisons, BTEST, IBITS, IBSET, IBCLR, ISHFTC, ZEXT, SNGLQ,
  DBLEQ, QEXT, QEXTD, QFLOAT, NWORKERS, and the G_floating forms of DBLEQ
  and QEXTD. A generic name passes the specific name for the default
  types: IABS passes JIABS (IIABS under `/NOI4`), MAX passes JMAX0, and LOG
  passes ALOG. SIZEOF has no routine, and passing it as an argument is an
  error (`%FORT-E-NOTPASSABLE`).
- **Statement functions:** A statement function, such as
  `AREA(R) = 3.14*R*R`, can be of any type, including CHARACTER. It is
  defined after the declarations and before the executable statements, and
  is expanded in line at each reference. The name of a dummy argument
  gives the argument only its type, regardless of what else the unit calls
  that name. Each actual argument must have the type of its dummy argument
  (`%FORT-E-STMTFUNCARG`), except that the length of a CHARACTER value can
  differ, and a constant can fit a shorter INTEGER type. A definition can
  use only the statement functions defined before it
  (`%FORT-E-STMTFUNCLATE`). Statement functions cannot be called, passed,
  or assigned.
- **Statements:**
  - Assignment. A character value assigned to a character variable is
    truncated or padded with blanks on the right to the length of the
    variable. The assignment is correct even when the two overlap:
    `S(2:) = S` moves S one place to the right.
  - Logical IF, and block IF with ELSE IF and ELSE.
  - DO with a label, ending at CONTINUE or at another statement, with any
    step, and with a REAL control variable.
  - DO without a label, ended by END DO (`DO I = 1, N` ... `END DO`). A
    labeled END DO can be the terminal statement of a labeled loop
    (`20 END DO`), but nested loops cannot share it
    (`%FORT-E-SHAREDENDDO`).
  - DO WHILE (`DO WHILE (K .LT. 100)` or `DO 10 WHILE (...)`), which tests
    its condition before every iteration.
  - A jump out of a loop and back into it (the extended range).
  - GO TO in every form. The unconditional GO TO. The computed GO TO
    (`GO TO (10, 20, 30), K`), which continues with the next statement when
    K is out of range; a REAL index is truncated. The assigned GO TO
    (`GO TO K` or `GO TO K, (10, 20)`, where the list names the possible
    targets), after `ASSIGN 10 TO K`. ASSIGN stores the address of the
    statement, so K must be INTEGER\*4; an INTEGER\*2 variable cannot hold
    an address (`%FORT-E-ASSIGNVAR`).
  - The arithmetic IF (`IF (X - Y) 10, 20, 30`), of an INTEGER or REAL
    value of any length.
  - CALL, with alternate return specifiers
    (`CALL CHECK(A, B, *10, &20, C)`). RETURN i transfers control to the
    i-th specifier, or to the statement after the CALL if there is no i-th
    specifier.
  - STOP, with or without a display.
  - PAUSE, with or without a display. PAUSE writes the display (or
    `FORTRAN PAUSE`) and suspends the program at the DCL prompt. The DCL
    command `CONTINUE` resumes the program at the next statement, and
    `EXIT` or `STOP` ends it. In a batch job, or in a process with no CLI,
    the program continues without pausing.
- **Input and output** (chapters 7 and 8 of the language manual): READ,
  WRITE, PRINT, TYPE, ACCEPT, ENCODE, and DECODE, in these forms:
  - formatted, with the label of a FORMAT statement, an INTEGER variable
    that an ASSIGN statement gave a label, or a run-time format in a
    CHARACTER value or an array;
  - list-directed (`*`);
  - namelist (NAMELIST groups, `NML=`).

  The unit can be a unit number, `*`, or an internal file (a CHARACTER
  variable, element, substring, or array). ERR=, END=, and IOSTAT= are
  supported, as are nested implied-DO lists. The compiler checks each
  FORMAT statement as it compiles it, by the rules that the VMS FORTRAN
  run-time library applies; `%FORT-E-FMTSYNTAX` points at the character in
  error. FTNRTL performs formatted, list-directed, namelist, and
  unformatted sequential input and output to the default units, to units 0
  to 119, and to internal files. Internal files, like the default unit
  `*`, accept only formatted I/O (`%FORT-E-UNFUNIT`).
- **OPEN and CLOSE** (chapter 9 of the language manual) work on sequential,
  relative, and indexed files on a mounted volume. To use a host file, copy
  it to a volume with COPY.
  - A value that is known at compile time is checked then
    (`%FORT-E-KEYCHOICE`, `%FORT-E-OPENCONFLICT`, `%FORT-E-NEEDRECL`).
    FTNRTL applies the same rules to a value known only at run time, with
    the same FOR error numbers as VMS.
  - A unit with no OPEN is connected to `FORnnn.DAT`, or to the file that
    the logical name `FORnnn` specifies. Units 5 and 6 and the default
    units are SYS$INPUT and SYS$OUTPUT unless `FOR005`, `FOR006`,
    `FOR$PRINT`, `FOR$TYPE`, `FOR$ACCEPT`, or `FOR$READ` is defined.
  - Each unit has its own connection. So with `DEFINE SYS$OUTPUT file`,
    PRINT and unit 6 each create a version of the file, as on VMS.
    `@procedure/OUTPUT=file` shares one version.
  - Image exit closes every unit according to its disposition.
    `DISPOSE='PRINT'` and `'SUBMIT'` keep the file, as VMS does when no
    queue is running.
  - `USEROPEN=name` (section 9.1.28 of the language manual) names a
    function of the program that opens the file itself. The name must be
    declared EXTERNAL (`%FORT-E-USEROPENNAME` otherwise). FTNRTL passes the
    function the FAB, the RAB, and the unit number, each by reference, as
    FTNRTL would have passed them to RMS. The function calls `SYS$CREATE`
    or `SYS$OPEN`, and `SYS$CONNECT`, and returns the RMS status. A failure
    is `OPEFAI` (30). If the function leaves the RAB unconnected, FTNRTL
    connects it.
  - `CONVERT=` (from a later DEC FORTRAN manual; the VMS run-time library
    supports it) specifies how the numbers of an unformatted unit are
    stored in its file: `'NATIVE'`, the formats of the VAX itself, or
    `'LITTLE_ENDIAN'`, `'BIG_ENDIAN'`, `'CRAY'`, `'IBM'`, `'VAXD'`,
    `'VAXG'`, `'FDX'`, or `'FGX'`. Each item is converted as the VMS
    library converts it, and floating values are converted through the
    LIBRTL routine `CVT$CONVERT_FLOAT`. A value that the conversion cannot
    represent ends the statement with `FLOCONFAI` (95). The logical name
    `FOR$CONVERTnnn`, where nnn is the unit number in three digits,
    overrides CONVERT= when the unit is opened. A name other than these
    nine is `KEYVALERR` (45).
- **INQUIRE** (section 9.3 of the language manual), by unit or by file,
  with every specifier in the manual. INQUIRE does not fail:
  - A unit that cannot exist (any number outside 0 to 119) returns EXIST
    false, as does a file that does not exist, and IOSTAT= returns 0.
  - A name that cannot be parsed, or that has a wildcard, returns NAMED
    false and is returned as written. A name that parses but does not
    exist returns NAMED true, with its expanded name in NAME=.
  - The default file type is `.DAT`, or the type that DEFAULTFILE=
    specifies.
  - A unit with no file yet exists, and returns no other information. So
    units 5 and 6 return OPENED false until their first use.
  - Each variable that receives an answer can be of any width.
  - Asking by both unit and file is `%FORT-E-INQUIREBOTH`. The VMS library
    answers for the file instead.
  - To examine a closed file, INQUIRE opens it, shared, and closes it
    again. A file that another program holds without sharing therefore
    returns only EXIST.
  - CONVERT= returns the conversion of an unformatted unit (`NATIVE` if it
    has none), and `UNKNOWN` for any other unit.
- **REWIND, BACKSPACE, and ENDFILE** (sections 9.4 to 9.6 of the language
  manual) on sequential units:
  - REWIND and BACKSPACE of a unit that is not yet connected do nothing.
    ENDFILE connects the unit, and the next statement then sets the form
    of the file.
  - BACKSPACE reads the file again from its start, as the language manual
    describes, so it costs a pass over the preceding records.
  - ENDFILE writes a record of one character, `^Z`, which a READ treats as
    an end of file (END= or `IOSTAT=-1`). A READ after that record
    continues with the records beyond it.
  - On a direct-access unit, each of the three statements is an error
    (`REWERR` 20, `BACERR` 23, `ENDFILERR` 33). ENDFILE is also an error on
    fixed-length records, on an unformatted file that is not segmented, and
    on a READONLY unit. BACKSPACE is also an error where there is no file
    to read again: a terminal, the data lines of a procedure, or a file
    opened with `ACCESS='APPEND'` before a REWIND.
  - REWIND of the terminal or of a procedure does nothing.

  The VMS BACKSPACE errors carry a second condition whose text govax does
  not have. govax shows that condition as `-NONAME-F-NOMSG`.
- **Files on a tape.** OPEN can name a file on a labeled magnetic tape
  (`FILE='MUA0:RESULTS.DAT'`), which USERS-GUIDE.md describes under
  "Files on a tape". Such a file is sequential. It is read and written
  as a file on a disk is, and `ACCESS='APPEND'` adds to it. A new file
  goes after the last file on the tape.
- **Terminal I/O, internal files, and format editing.** At a terminal, a
  program can also write unit 5 and read unit 6, as an interactive program
  does. Where SYS$OUTPUT is not a terminal, a READ of unit 6 is
  `%FOR-F-ERRDURREA`, as on VMS. A prompt written with `$` leaves the
  cursor after it for the reply. If the program ends with a prompt still
  open, the line is ended, so that the next DCL line starts on a line of
  its own. The govax terminal is written a line at a time, so a `+` record
  after a completed line starts a new line, where a VMS terminal would
  overprint the old one. After a `$` record, a `+` record continues that
  line, as on VMS.

  `WRITE (STR, '(F10.2)') VAL` and `ENCODE (20, '(F10.2)', STR) VAL` both
  write to memory, and `READ` and `DECODE` both read from it. An array is
  one record per element. A record is limited to its own length. Output
  that does not fit is `%FOR-F-OUTSTAOVE`, and the output written before
  the error remains. A record is padded with blanks at its end, and records
  that are not reached keep their previous contents. Past the last record,
  a READ takes the END= branch, and a WRITE is `%FOR-F-MORONEREC`. ENCODE
  and DECODE, which have one record, report the same error, and the rest of
  the ENCODE record is then not filled.

  The following work as section 8 of the language manual describes, for
  both input and output, and each was checked against the VMS library:
  text in a format, H constants, X, T, TL, TR, slashes, groups, reversion,
  the colon, and the dollar sign; the edit descriptors I, O, Z, F, E, D,
  G, L, A, and Q; P, S, SP, SS, BN, and BZ; a comma that ends an input
  field early; and the default widths in Table 8-4. govax adds these rules
  to the manual:
  - F shows no minus sign on a value that rounds to zeros.
  - E and D require `-d < n < d+2` for a scale factor n. Outside that
    range, or with d and n both 0, the field is filled with asterisks.
  - An exponent above 99 with no `Ee` drops its letter (`0.1000+101`), and
    an exponent above 999 is shown as asterisks.
  - G writes zero in E form.

  Editing reports errors as follows:
  - A value too wide for its field is written as asterisks and reports
    `OUTCONERR` (63). The statement then continues.
  - An input field that the item cannot hold is `INPCONERR` (64), and the
    item is set to 0.
  - I or L applied to an item that is not an integer or logical value, or
    F, E, D, or G applied to an item that is not a floating value, edits
    the bytes of the item as if they were of the right type, and the
    statement continues. The statement then fails at its end with
    `FORVARMIS` (61), its records written, as the VMS library does.

  A unit with no OPEN reads blanks in a number as zeros, so `1 2` read by
  I3 is 102. This is the rule of the language manual; BN reads the same
  field as 12. A run-time format is checked when it is used, and a format
  that the VMS FORTRAN run-time library would refuse is `SYNERRFOR` (62). A
  CHARACTER constant used as a format, as in `PRINT '(1X,I5)', N`, is
  compiled as a FORMAT statement is when it reads as one, and is parsed
  once. The following limits apply:
  - A format that runs out of data edit descriptors while items remain is
    `INFFORLOO` (60).
  - An output record past column 133 is `OUTSTAOVE` (66).
  - An input record longer than 199 characters is `INPRECTOO` (22).
  - At a terminal, a READ accepts at most the record length of the unit,
    133 characters by default. A longer line is `ERRDURREA` (39), with the
    RMS status `RMS-W-TNS`, and the rest of the line goes to the next READ.
- **Unformatted sequential I/O** (sections 7.2.1.4 and 7.3.1.4 of the
  language manual): `WRITE (1) N, X, ARRAY` writes the bytes of its items,
  one after another, as one record. `READ (1) N, X, ARRAY` reads from one
  record as many bytes as each item holds. The rest of the record is
  skipped, and `READ (1)` skips a whole record. Items past the end of the
  record are `INPSTAREQ` (67).

  A unit opened with `FORM='UNFORMATTED'`, or a unit with no OPEN whose
  first statement is unformatted, has segmented records, as on VMS. A
  logical record is one or more variable-length records of the file, each
  up to 2,044 bytes (`4*RECL+2` with RECL=). Each segment starts with a
  word that indicates whether it is the first, last, only, or a middle
  segment of the logical record, so a logical record can be of any length.
  Reading a file that has no segments as segmented is `SEGRECFOR` (35).

  Records of `RECORDTYPE='VARIABLE'`, `'FIXED'` (padded with zeros), and
  `'STREAM'` have no segments. For these, a record longer than RECL is
  `OUTSTAOVE` (66), and nothing is written. BACKSPACE moves back over a
  whole record, including all of its segments. A formatted statement on an
  unformatted unit, or an unformatted statement on a formatted unit, is
  `MIXFILACC` (31). The records match, byte for byte, the records that the
  VMS library writes.
- **Direct access** (sections 7.2.2 and 7.3.2 of the language manual):
  `READ (1'5) X` or `READ (1, REC=5) X`, formatted or unformatted, but
  never list-directed or namelist (`%FORT-E-DIRECTFORM`). The unit must be
  opened with `ACCESS='DIRECT'`. Its file has fixed-length records, which
  are read and written by number, as the VMS library does.
  - Records can be written in any order. When a record is written past the
    end of the file, the records between are filled with zeros, and they
    can be read as records.
  - A formatted record is padded with blanks, and an unformatted record
    with zeros. A format of several records writes or reads the record and
    then the next.
  - The record number can be any numeric expression, which is converted to
    INTEGER.

  The errors are these:
  - a record past the end of the file: `ATTACCNON` (36);
  - record 0, or a record past MAXREC=: `RECNUMOUT` (25);
  - an unformatted record that is too long: `OUTSTAOVE` (66), with as much
    of the record written as fits (a formatted record writes nothing);
  - a direct-access statement on a unit not opened for direct access:
    `OPEDEFREQ` (26);
  - a sequential statement on a direct-access unit: `MIXFILACC` (31).

  A direct-access READ has no END=. `ASSOCIATEVARIABLE=NR` in the OPEN
  names an INTEGER variable (not a dummy argument) that each statement sets
  to the number of the next record, the value that INQUIRE returns for
  NEXTREC=. `READ (1'NR)` therefore reads the file in order.
- **FIND** `(u'r)` or `(u, REC=r)` (section A.3 of the language manual)
  positions a direct-access unit at record r without reading it. The
  associated variable and NEXTREC= then return r (not r+1, as after a
  READ). A FIND past the end of the file is `ATTACCNON`.
- **DEFINE FILE** `u(m,n,U,v)` (section A.2 of the language manual)
  describes unit u as m records of n 16-bit words, unformatted, with v as
  its associated variable. DEFINE FILE opens nothing. The first
  direct-access statement on the unit opens the file: a WRITE creates the
  file (`FORnnn.DAT`, unless the logical name of the unit specifies another
  name), and a READ or FIND opens an existing one. As in the VMS library,
  the file is a sequential file of fixed-length records, not the relative
  file that the manual describes. A DEFINE FILE of a connected unit is
  `UNIALROPE`. A second DEFINE FILE, or an OPEN of a unit that DEFINE FILE
  described, is `DUPFILSPE`. DEFINE FILE has no ERR= or IOSTAT=, so these
  errors are signaled. CLOSE discards the description.
- **Relative files** (section 9.1.19 of the language manual):
  `OPEN (1, FILE='PARTS.DAT', ORGANIZATION='RELATIVE', RECL=12, ...)`
  creates or opens a file of numbered cells, each of which holds a record
  or is empty. RECL is required for a new file. Its records are
  fixed-length unless `RECORDTYPE='VARIABLE'` is given. An OPEN with no
  ORGANIZATION= of an existing relative file opens it as a relative file;
  asking for another organization is `INCFILORG` (51).
  - With `ACCESS='DIRECT'`, records are read and written by number, as
    above. A WRITE over a record replaces it, and a READ of an empty cell
    is `ATTACCNON` (36).
  - With sequential access, a READ skips empty cells, and a WRITE goes
    after the last record reached. If a record already occupies that cell,
    RMS returns `REX`, and the WRITE fails with `ERRDURWRI`.
  - REWIND, BACKSPACE, and ENDFILE are refused on a relative unit
    (`REWERR`, `BACERR`, `ENDFILERR`), as the VMS library refuses them.
- **REWRITE** `(u, fmt)` or `(u)` (section 7.4 of the language manual)
  writes over the current record, which is the record that the last READ
  or FIND of the unit reached. It can be formatted or unformatted, and the
  record is padded as a WRITE would pad it. **DELETE** `(u)` deletes the
  current record. `DELETE (u'r)` or `DELETE (u, REC=r)` (section 9.7)
  deletes record r of a relative file, after which the associated variable
  is r+1. **UNLOCK** `(u)` or `UNLOCK u` (section 9.8) releases the record
  that the last READ of the unit locked on a file opened SHARED. While the
  record is locked, a READ of it from another unit is `SPERECLOC` (52), at
  once. The following rules are those of the VMS library:
  - A READ that reached the file gives the unit a current record even if
    the READ failed, so that RMS refuses a REWRITE (`REWRITERR`, 54) or a
    DELETE (`DELERR`, 55).
  - A WRITE, a DELETE by number, or a REWIND, BACKSPACE, or ENDFILE leaves
    no current record. A REWRITE or DELETE is then `NO_CURREC` (53).
  - On a sequential file, DELETE is `DELERR`. REWRITE works where the
    record keeps its length, or where the records of the file are
    fixed-length.
  - On a unit that is not open, DELETE is `DELERR`, UNLOCK is `UNLERR`
    (56), and REWRITE is `NO_CURREC`.
- **Indexed files** (sections 7.1.1.7, 7.4, and 9.1.15 of the language
  manual) work as the VMS FORTRAN run-time library implements them, and are
  checked against its runs (`testdata/for88`):

  ```fortran
        OPEN (1, FILE='PARTS.IDX', STATUS='NEW', ORGANIZATION='INDEXED',
       1 ACCESS='KEYED', FORM='UNFORMATTED', RECORDTYPE='FIXED', RECL=4,
       2 KEY=(1:4:INTEGER, 5:10:CHARACTER, 11:14:INTEGER:DESCENDING))
        WRITE (1) 1042, 'WIDGET', 120, 'A1'
        READ (1, KEY='BOLT  ', KEYID=1) NUM, NAME, QTY, BIN
        READ (1, END=11) NUM, NAME, QTY, BIN
  ```

  - `KEY=` defines the keys of the file. The first key is the primary key.
    An OPEN of an existing file can give fewer keys, or none, but each key
    that it gives must match the position, length, and direction of the
    key in the file (`INVKEYSPE`, 49).
  - A keyed READ accepts any of KEY, KEYEQ, KEYGE, KEYGT, KEYNXT, KEYNXTNE,
    KEYLE, and KEYLT, with KEYID= selecting the key. The default key is the
    last one that the unit used, or initially the primary key. KEYGE and
    KEYGT are for ascending keys, and KEYLE and KEYLT for descending keys;
    a specifier for the other direction is `INVMATKEY` (94). KEYNXT and
    KEYNXTNE follow the direction of the key.
  - A CHARACTER value shorter than the key finds the first record that
    begins with that value; a longer value is `INVKEYSPE`. An INTEGER value
    of either length on an integer key is converted to the size of the
    key.
  - A READ with no key continues in the order of the key last read, and
    takes the END= branch at the end.
  - A WRITE inserts a record according to its keys. A duplicate value of
    the primary key, or of a key that does not allow duplicates, is
    `INCKEYCHG` (50), as is a REWRITE that changes the primary key. REWRITE
    and `DELETE (u)` act on the record that the last READ reached, and leave
    no current record (`NO_CURREC`, 53).
  - Each failure returns the IOSTAT value that VMS returns: no such record
    is `ATTACCNON` (36), and a record that another unit holds is
    `SPERECLOC` (52).
  - Units opened with SHARED each have their own position and key. A record
    that one unit has read is `SPERECLOC` to the other until an UNLOCK or
    the next statement of the first unit. What one unit writes, the other
    sees at once.
  - Without RECORDTYPE, the records of an indexed file are fixed-length,
    and RECL= is required to create one.
  - A unit opened with `USEROPEN=` can reach its RAB with `FTN$RAB(unit)`,
    the unit passed by reference. This function is the equivalent of the
    VMS `FOR$RAB`, and returns 0 if the unit has no file.

  `testdata/fortran/parts.for` and `shared.for` use all of these features.
- **Namelist I/O** (sections 4.10, 7.2.1.3, and 7.3.1.3 of the language
  manual) follows the VMS FORTRAN run-time library where the manual does
  not specify a rule.
  - `READ (5, PARAM)` skips records until one has `$PARAM` or `&PARAM`
    starting in column 2. Column 1 is always carriage control, even in a
    character constant that spans records. The READ then reads
    `name = values` assignments, including names with constant subscripts
    and substrings (`NAME(2)(10:)='HEISENBERG'`), until a `$` or `&`.
  - Values are written as for list-directed input, with `r*c`, `r*`, and
    nulls. The words `T` and `F`, `.TRUE.`, and similar values assign -1
    and 0 to a numeric item.
  - Bad syntax is `SYNERRNAM` (17). More values than the entity holds is
    `TOOMANVAL` (18). A name not in the group, or a reference out of
    bounds, is `INVREFVAR` (19). Each message names what it found, and the
    values stored before the error remain.
  - At a terminal, `?` lists the names of the group, and `=?` lists their
    values.

  `WRITE (6, PARAM)` writes the example of the language manual as follows:

      $PARAM
      NAME    = '                   ', '         HEISENBERG',
      PITCH   =   5.000000    ,
      ROLL    =   5.000000    ,
      YAW     =  0.0000000E+00,
      POSITION        = 3*0.0000000E+00,
      DIAGNOSTICS     = T,
      ITERATIONS      =          10
      $END

  Each name is padded to the next multiple of 8 past its length. Values
  are written in the fields of list-directed output, equal neighbors are
  written as `r*value`, and records are 80 characters long.
- **Variable format expressions:** `FORMAT (<N>F10.<N-1>)` computes a
  number from the values of the program when the format scan reaches it.
  Any number in a FORMAT statement can be a variable format expression,
  except the count of an H edit descriptor. The expression can be any
  numeric expression, including function calls and dummy arguments, and a
  REAL value is truncated. A CHARACTER or LOGICAL expression is
  `%FORT-E-BADVFE`. A repeat count is computed when the scan reaches it,
  and a width, m, d, and e are computed for each item, so an item read
  earlier in a list can control how later items are read:
  `FORMAT (I2,<K>I3)`. A value that is invalid in its position is
  `VFEVALERR` (68). A run-time format cannot contain a variable format
  expression (`SYNERRFOR`, 62).
- **I/O errors:** A statement with ERR=, END=, or IOSTAT= receives the
  FTNRTL status:
  - The IOSTAT variable is set to 0, to -1 at an end of file, or to the FOR
    error number of the error (for example, 32 for an invalid unit, or 40
    for an I/O statement started in an item of another statement on the
    same unit).
  - The END= branch is taken at an end of file (or the ERR= branch, if
    END= is not given), and the ERR= branch at an error.

  A statement with none of these specifiers stops the program, as on VMS.
  The message shows the unit, the file name, and the place that the
  statement was called from. No file name appears for an internal file, or
  when the error occurs before the file is reached. An input conversion
  error shows the text that could not be converted, and an end of file
  shows the RMS message:

  ```text
  %FOR-F-INPCONERR, input conversion error
    unit 5  file SYS$INPUT:.;
    user PC 00000832
  -FOR-F-INVTEXREC, invalid text is "ABC" in record number 1
  %TRACE-F-TRACEBACK, symbolic stack dump follows
  ...
  ```

  An error that is not severe (`OUTCONERR`) displays its message, and the
  program continues. `CALL ERRSNS(fnum, rmssts, rmsstv, iunit, condval)`
  returns the FOR error number of the last error (24 at an end of file),
  the RMS status and status value when RMS reported the error, the unit
  (-5 for an internal file), and the condition value. ERRSNS then clears
  these values, so a second call returns zeros. Each argument is an INTEGER
  variable or array element, or null. The arguments are all INTEGER\*4 or
  all INTEGER\*2 (which receive the low 16 bits), as section D.4.3 of the
  language manual specifies.
- **Structures and records** (sections 2.2.5, 3.4, 4.13, and 4.15 of the
  language manual): A structure declaration describes the layout of a
  record, and a RECORD statement declares records of that layout:

  ```fortran
        STRUCTURE /ITEM/
          INTEGER*2 BUFLEN, CODE
          INTEGER*4 BUFADR /0/
          UNION
            MAP
              INTEGER*4 RETADR
            END MAP
            MAP
              BYTE RAW(4)
            END MAP
          END UNION
        END STRUCTURE
        RECORD /ITEM/ LIST(3), ONE
        LIST(2).CODE = 5
        LIST(2) = ONE
  ```

  - Fields are packed, each starting where the previous one ends, unless
    `/ALIGN` specifies otherwise ([section 3](#3-the-fortran-command)).
  - A union is as long as its longest map. The fields of its maps are named
    as fields of the structure itself (`ONE.RAW(2)`).
  - A field can be a nested STRUCTURE (with a field list), a RECORD of a
    structure declared earlier, or `%FILL`, which only reserves space. A
    PARAMETER statement inside a structure defines a constant of the unit.
  - Every record starts with the initial values of its fields, even in
    COMMON. The initial values of a later map replace the bytes of an
    earlier one.
  - A field reference can be used wherever a variable or array element can
    be used, except as a DO variable, or in DATA, EQUIVALENCE, COMMON,
    NAMELIST, or SAVE. A record cannot be in DATA, EQUIVALENCE, NAMELIST,
    or SAVE.
  - A whole record or substructure, an *aggregate*, can be used in only
    three ways. It can be assigned to an aggregate of the same structure
    declaration. It can be passed as an argument, by reference (or by
    `%LOC` or `%REF`, never by `%VAL` or `%DESCR`), to a dummy record of
    the same layout. It can be an item in an unformatted I/O list.
  - Dummy records can be adjustable arrays.
- **Typeless constants** (sections 2.2.1.4, 2.2.1.6, and 2.2.1.7 of the
  language manual): Octal constants (`'777'O`), hexadecimal constants
  (`'FF'X`), and Hollerith constants (`5HHELLO`) have no type. They take
  the type of the other operand, or of the target of the assignment. Where
  there is neither, as with two typeless constants, they take the type of
  the default integer. A REAL or COMPLEX target receives their bits, moved
  as an integer, so `X = '8000'X` does not fault. A constant shorter than
  the type is padded with zeros on the left, or, for a Hollerith constant,
  with blanks on the right. A longer constant is an error unless the
  truncated part is zero digits or blanks. A character constant in a
  numeric context is a Hollerith constant. As an argument, an octal or
  hexadecimal constant is 4 bytes long, and a Hollerith constant has its
  own length. `"177` is an INTEGER constant, in octal.
- **RADIX-50 constants** (appendix B.3 of the language manual): `6RABCDEF`,
  in DATA statements and initial values only. Each 3 characters form a
  word. Blanks pad the last word, and lowercase letters are read as
  uppercase.
- **VOLATILE, AUTOMATIC, and STATIC:** VOLATILE (section 4.16 of the
  language manual) applies to variables, arrays, records, dummy arguments,
  and `/blocks/`, and extends through EQUIVALENCE. Every reference to a
  VOLATILE name goes to memory, and the optimizer never moves, merges, or
  removes one ([section 9](#9-the-optimizer-optimize)). AUTOMATIC and
  STATIC come from a later VAX FORTRAN, through section 5.3 of the HP
  Fortran manual; only their statement forms are supported.
  `AUTOMATIC T, K(20)` places a variable in the stack frame of the
  routine, new at each call and undefined until it is assigned. STATIC,
  the default, places it in static storage. An AUTOMATIC name cannot have
  an initial value, or be in COMMON or SAVE. It can be in a NAMELIST
  group; each statement that uses the group then fills in the control
  block of the group. A routine with AUTOMATIC variables is not reentrant,
  because its temporaries are still static. RECURSIVE makes a routine
  reentrant.
- **RECURSIVE and RESULT** also come from a later DEC FORTRAN, through
  sections 8.5.1.1 and 8.5.2.1 of the HP Fortran manual. `RECURSIVE` goes
  on a FUNCTION or SUBROUTINE statement, before or after the type of a
  function. `RESULT(name)` goes after the argument list of a FUNCTION or
  ENTRY statement. `/RECURSIVE` and `OPTIONS /RECURSIVE` make every
  subprogram that they cover recursive. A recursive routine can call
  itself, and each activation has storage of its own
  ([section 12](#12-recursive-and-reentrant-routines)).
- **Argument passing:** Arguments are passed by reference, so a routine
  that assigns to its dummy argument changes the variable of the caller.
  An expression, or a variable in parentheses (`(K)`), passes a copy. A
  CHARACTER value (a variable, element, substring, constant, or
  expression) is passed by a class S descriptor, as the VAX calling
  standard specifies. A whole CHARACTER array is passed by a class A
  descriptor, but an assumed-size array is passed by the descriptor of its
  first element. A dummy argument declared `CHARACTER*(*)` has the length
  of its actual argument at each call, and is passed on with the
  descriptor that it received. A dummy argument declared with a length has
  that length, which must not exceed the length of the actual argument.
  The elements of a passed-length array have the length of the elements of
  the actual argument.

## 3. The FORTRAN command

[Section 6.5](USERS-GUIDE.md#fortran) of the user's manual describes the syntax
of the command and these qualifiers: the source files, joined by `+` and
with `/LIBRARY` ([section 4](#4-source-form-directives-and-include)),
`/[NO]OBJECT` and `/[NO]MACRO`, `/EXTEND_SOURCE`, `/D_LINES`,
`/CONTINUATIONS=n`, `/[NO]I4`, `/[NO]G_FLOATING`, and `/[NO]OPTIMIZE`
(`/OPTIMIZE` by default; see [section 9](#9-the-optimizer-optimize)).
[Section 13](#13-fortran-90) describes `/[NO]F90`, `/SOURCE_FORM`,
`/MODULE`, and `/MODULE_PATH`. This section describes the other
qualifiers.

An `OPTIONS` statement before a unit can give any of these qualifiers for
that unit alone: `/I4`, `/NOI4`, `/G_FLOATING`, `/NOG_FLOATING`, `/CHECK`,
`/NOCHECK`, `/EXTEND_SOURCE`, `/NOEXTEND_SOURCE`, `/F77`, `/NOF77`, `/F90`,
`/NOF90`, `/RECURSIVE`, and `/NORECURSIVE`. You can abbreviate each one to
any prefix that it alone begins with. The exceptions are `/F90` and
`/NOF90`, which you must spell in full: `/F` and `/NOF` still mean `/F77`
and `/NOF77`, as they did before `/F90` existed. The qualifier takes effect
on the lines after the statement. An `OPTIONS` statement must come before
the first statement of its unit.

From the host shell, `govax fortran` runs the compiler. Its options
correspond to the qualifiers as follows:

| Option | Qualifier |
| --- | --- |
| `--optimize`, `--no-optimize` | `/OPTIMIZE`, `/NOOPTIMIZE` |
| `--align value`, `--no-align` | `/ALIGN=value`, `/NOALIGN` |
| `--list`, `--list-file file` | `/LIST`, `/LIST=file` |
| `--show keywords` | `/SHOW=(keywords)` |
| `--cross-reference` | `/CROSS_REFERENCE` |
| `--check keywords` | `/CHECK=(keywords)` |
| `--warnings keywords` | `/WARNINGS=(keywords)` |
| `--standard keywords` | `/STANDARD=(keywords)` |
| `--debug keywords` | `/DEBUG=(keywords)` |
| `--object`, `--object-file file`, `--no-object` | `/OBJECT`, `/OBJECT=file`, `/NOOBJECT` |
| `--macro file`, `--no-macro` | `/MACRO=file`, `/NOMACRO` |
| `--recursive` | `/RECURSIVE` |
| `--f90`, `--no-f90` | `/F90`, `/NOF90` |
| `--source-form form` | `/SOURCE_FORM=form` |
| `--module dir` | `/MODULE=dir` |
| `--module-path dir,...` | `/MODULE_PATH=(dir,...)` |

An argument with `+`, such as `a.for+lib.tlb/library`, joins its files as
the `+` of the FORTRAN command does.

**The listing.** `/LIST` writes a listing. By default the listing has the
name of the source with the type `.LIS`, in the default directory;
`/LIST=file` specifies another file. The listing is written even when the
compilation has errors, without the storage maps, since that is when you
need it most. Its layout follows the listings of VMS MACRO: 132 columns
and 60 lines to a page, with a two-line heading and a blank line. A page
is the printer page's length, which the logical name `SYS$LP_LINES`
gives (66 when it is not defined, as `LIB$LP_LINES` reads it), less six
lines for the top and bottom margins, so each page prints on one sheet
([Printing](USERS-GUIDE.md#612-printing)). Each line of the source
shows its line number, and a line from an `INCLUDE` file shows its include
depth before the number. A message about a line appears under the line,
with a caret under the column. Each program unit starts a new page. After
the source come the storage maps of the units, in the same words as those
of the MACRO file.

```text
SQUARES                                  2-NOV-2026 14:42:20  GOVAX FORTRAN V1.0-115        Page 1
                                         DUA1:[WORK]SQUARES.FOR;1

    1        PROGRAM SQUARES
    2        INTEGER I, N
    3        INCLUDE 'LIMITS.FOR/LIST'
  1 1        PARAMETER (MAX = 10)
    4        DO 20 I = 1, MAX
    5        GO TO 30
                   ^
%FORT-E-UNDEFLBL, statement label 30 is never defined
    6  20    N = I * I
    7        END
```

`/SHOW` specifies what a listing contains: `ALL`, `NONE`, `[NO]INCLUDE`,
and `[NO]MAP`, which you can abbreviate. `/SHOW` alone is `ALL`, and
`/NOSHOW` is `NONE`. Without `/SHOW`, a listing has the maps, and the
lines of only those `INCLUDE` files whose string specifies `/LIST`
(section 1.4.2 of the language manual). `/SHOW=INCLUDE` lists every
included line. A line that has a message about it is listed regardless of
`/SHOW`. `/SHOW` without `/LIST` produces only the message
`%FORT-I-NOLISTING`.

`/CROSS_REFERENCE` follows the storage map of each unit with a list of the
places where its names and labels are mentioned. Each mention is a line
number. The number is marked `D` if the line declares the name (any
specification statement, or a label on the line), and `A` if the line
assigns the name a value (an assignment, `DATA`, a `DO` variable, an input
item, or `ASSIGN`). A line that only uses the name has neither mark. A
line that does both, as `N = N + 1` does, shows both. The cross reference
is written even when the compilation has errors, for the names that the
analysis reached.

```text
Cross reference for SQUARES                 (D defined, A assigned, a blank is used)
  I     INTEGER   2D    4A    5
  N     INTEGER   2D    5A
  MAX   constant  1:1D  4
  20    label     4     6D
```

The rows are in this order: variables, constants, routines, common blocks,
namelists, and structures, each group in alphabetical order, and then
labels in numeric order. A mention on a line of an `INCLUDE` file shows its
include depth first, so `1:1D` is line 1 of that file, included at depth 1,
as the source lines above show it. The mentions are in the order of the
source. A name from a module of a text library has a row only if the
program uses it. A dummy argument of a statement function, the name of a
program unit itself, and a field of a record have no row.
`/CROSS_REFERENCE` without `/LIST` produces only `%FORT-I-NOLISTING`.

`CDEC$ TITLE 'string'` and `CDEC$ SUBTITLE 'string'` set the first field of
the heading and the second line of the heading, as section 10.3.3 of the
language manual specifies. A directive takes effect on the page *after*
the page that it is on. If a page has several directives of one kind, the
last one counts. A directive without a string changes nothing. So a
directive on the first line of a program does not set the heading of
page 1. Without a `TITLE` directive, the title of a page is the name of
its program unit.

**Run-time checks.** `/CHECK` makes the compiled code check for errors as
it runs:

| Keyword | What's checked | What happens |
| --- | --- | --- |
| `BOUNDS` | Each subscript against its dimension, and `1 <= first <= last <= length` for each substring | The `INDEX` instruction's trap, `%SYSTEM-F-SUBRNG` |
| | An adjustable array's bounds at each entry point defining it, an upper below its lower being wrong | `%FOR-F-ADJARRDIM` |
| | A Fortran 90 array section's first and last subscripts, once before its assignment's loops, and each of a vector subscript's values | `%SYSTEM-F-SUBRNG` |
| | Two arrays' extents in one Fortran 90 array assignment, where they weren't known to be equal when compiling, and an array constructor's values against the section it is stored in | `%FOR-F-NOTCONFOR` (FORTRAN error number 300) |
| | An assumed-shape dummy's argument, at each entry point: a class NCA or class A descriptor of the dummy's rank, nothing else | `%FOR-F-BADARRDESC` (FORTRAN error number 303) |
| `OVERFLOW` | Integer arithmetic, each unit's entry masks setting the IV bit | `%SYSTEM-F-INTOVF` |
| `POINTERS` | A Fortran 90 pointer's target, where it is used: the pointer must be associated (a pointer nullified, deallocated, or never assigned isn't) | `%FOR-F-NOTASSOC`, "pointer is not associated" (FORTRAN error number 311) |
| | An allocatable array's element, the whole array (an argument, an output list's item), or its bounds (`SIZE`, `LBOUND`, `UBOUND`), where it is used: the array must be allocated | `%FOR-F-UNALLOCATED`, "allocatable array is not allocated" (FORTRAN error number 312) |
| `UNDERFLOW` | Floating arithmetic, each entry point setting the PSW's FU bit | `%SYSTEM-F-FLTUND_F`, not a quiet zero |

The keywords also have negative forms (`NOBOUNDS` and so on), and there
are `ALL` and `NONE`. You can abbreviate them, and they apply in order, as
in `/CHECK=(ALL,NOBOUNDS)`. `/CHECK` alone is `ALL`, and `/NOCHECK`, the
default, is `NONE`. Each unit keeps its own checks, so a routine compiled
without `OVERFLOW` does not trap, even when a routine compiled with it
calls it.

An array has no upper bound to check in an assumed-size last dimension,
or in a last dimension of `(1)` in a dummy argument, which is how
FORTRAN-66 wrote `(*)`. Only the lower bound is checked there. The checks
run where the subscript is computed, so the second operand of a `.AND.`
that is not evaluated is not checked. `/OPTIMIZE` removes a check only if
it can prove that the value is in range. A value that will fail is still
checked, even one that is never used, so a program fails in the same way
whether or not it is optimized. The optimizer can check a value once where
the source asks for two checks, or check it before a loop whose first
iteration would certainly check it. Under `OVERFLOW`, the optimizer treats
integer arithmetic as it treats division, so the code can run a little
slower, both for that reason and for the checks themselves. A `DO`
variable that passes the integer limit when it is incremented after the
last iteration overflows like any other value. A shift or a bit function
never overflows.

A constant subscript outside the bounds of its array is
`%FORT-W-SUBSCRIPTRANGE`, with or without `/CHECK`, since the program is
certainly wrong even if it never reaches the statement.

`POINTERS` tests the longword that holds the address of the target (the
pointer itself, or the POINTER field of the descriptor of an array pointer
or allocatable array) at the point where the target is reached. So, as
for `BOUNDS`, `IF (ASSOCIATED (P) .AND. P%KEY .GT. 0)` and
`DO WHILE (ASSOCIATED (Q))` work as they read. Without the check, the
target of a disassociated pointer is at address 0, which is an access
violation, and an array can be read after `DEALLOCATE` from the memory
that it returned. The check cannot detect a pointer whose target is gone
for another reason: deallocated through another pointer, or a local
variable of a routine that has returned. A pointer itself (in `=>`,
`NULLIFY`, `ALLOCATE`, `DEALLOCATE`, or `ASSOCIATED`, or passed to a
pointer dummy argument) is not tested. Neither is an assumed-shape dummy
argument, since its actual argument was tested.

**Warnings.** `/WARNINGS` specifies which messages the compiler reports in
addition to errors, which it always reports:

| Keyword | Default | What's said |
| --- | --- | --- |
| `GENERAL` | on | Its warnings and informational messages that no keyword below asks for |
| `DECLARATIONS` | off | `%FORT-W-UNDECLARED` for each name with no type of its own, the ones `IMPLICIT NONE` would refuse, and `HOSTHIDDEN` for each name an internal procedure declares (a dummy argument among them) that its host has too, which the procedure then can't reach |
| `UNUSED` | off | `%FORT-W-UNUSEDNAME` for a name only declared, `UNUSEDDUMMY` for a dummy argument never mentioned, `UNREAD` for a variable given a value that nothing reads, and `UNUSEDLABEL` for a label nothing refers to |
| `ALIGNMENT` | off | `%FORT-I-ALIGNFIELD` and `ALIGNCOMMON`, as `CDEC$ OPTIONS /WARN=ALIGNMENT` does from each unit's start |
| `ARGUMENT_CHECKING` | off | `%FORT-W-ARGTYPEW` and `ARGRANKW` for an argument, of a reference without an explicit interface to a routine of the same file, whose type, kind, or rank isn't its dummy argument's (the HP Fortran compiler's keyword; through an explicit interface these are errors) |

The keywords also have negative forms (`NOGENERAL` and so on), and there
are `ALL` and `NONE`. You can abbreviate them, and they apply in order to
the default: `/WARNINGS=UNUSED` adds to the default, and
`/WARNINGS=(NONE,UNUSED)` shows only those messages. `/WARNINGS` alone is
`ALL`, and `/NOWARNINGS` is `NONE`. A message that is not shown does not
count. A compilation whose only warnings were suppressed ends with a
successful `$STATUS`, and the listing omits those warnings too.

`UNUSEDNAME` means that a name is only declared. It is not reported for:

- a name in a common block or an `EQUIVALENCE` list (the private variables
  of a module are reported, since no user of the module can reach them);
- a name that an `INCLUDE` file declares;
- an `EXTERNAL` name that is not a dummy argument (naming a `BLOCK DATA`
  unit in this way makes LINK include it);
- a name declared only to give a type to a dummy argument of a statement
  function, or to the variable of an implied DO in `DATA` or in an array
  constructor (under `IMPLICIT NONE`, that declaration is the type of the
  variable).

`UNREAD` follows the order of the statements, not the order in which they
run, so a value read on any line of the unit, or passed as an argument,
counts as read. It is not reported for a dummy argument, the value of a
function, a `DO` variable, or a name in a common block, an `EQUIVALENCE`
list, or a `NAMELIST` group. Nor is it reported for a name that is
`VOLATILE`, a pointer, a `TARGET`, or from a `USE`, since something other
than the statements of the unit can read those names. `HOSTHIDDEN` is not
reported for a generic interface, which extends the generic name of the
host. After an error, nothing is reported as unused, since the statement in
error might have been the use. `DECLARATIONS` also reports every name in an
`INCLUDE` file, used or not, in each unit that includes the file, because
`IMPLICIT NONE` would refuse those names. A program that relies on
implicit typing and shares its common blocks through `INCLUDE` files
therefore receives a great many of these messages.

**Conformance to a standard.** `/STANDARD` flags the features of a program
that a standard does not have, for a program that you intend to move to
another compiler. `F77` judges by FORTRAN-77, and `F90` by Fortran 90.
With neither keyword, each unit is judged by its `/F90` setting: Fortran
90 for free form and `/F90`, and FORTRAN-77 for `/NOF90`. Here Fortran 90
includes Fortran 95, as `/F90` does. So `FORALL`, `PURE`, `ELEMENTAL`,
`NULL`, `CPU_TIME`, a masked `ELSEWHERE`, and the edit descriptors `I0`,
`B0`, `O0`, `Z0`, and `F0.d` are flagged only under FORTRAN-77, and the
obsolescent and deleted features are those of Fortran 95. Each finding is
`%FORT-I-EXTENSION`, an informational message that names the standard
(`extension to Fortran 90: the BYTE statement`). A flagged program
therefore still compiles with a successful `$STATUS`, and its code is
unchanged:

| Keyword | What's flagged |
| --- | --- |
| `SYNTAX` | DEC's statements (`TYPE`, `STRUCTURE`, `BYTE`, ...), `*n` lengths on types other than `CHARACTER`, initial values in slashes in a type statement, Hollerith, DEC's octal and hexadecimal, and RADIX-50 constants, `Q` exponents, `.XOR.`, a sign straight after an operator, `%LOC` and its kin, record fields with `.`, null arguments, control list specifiers and word values the standard lacks, `READ (u'r)`, the `Q` and `$` edit descriptors, a descriptor with no width, a width of 0 on `E`, `D`, `G`, `L`, `A`, `EN`, or `ES`, variable format expressions, names with `$`, and DEC's intrinsic functions and subroutines. Under FORTRAN-77, also everything Fortran 90 added (`::` and attributes, kinds, modules, `USE`, derived types and `%`, `ALLOCATE`, pointers, `WHERE`, `SELECT CASE`, `EXIT`, `CYCLE`, construct names, sections, constructors, keyword arguments, defined operators, `==` and its kin, `"…"` constants, the `B`, `O`, `Z`, `EN`, and `ES` edit descriptors, its specifiers and intrinsics, and Fortran 95's `FORALL`, `PURE`, `ELEMENTAL`, `NULL`, `CPU_TIME`, and zero widths) and what it adopted from DEC (`DO WHILE`, `END DO`, a `DO` without a label, `IMPLICIT NONE`, `INCLUDE`, `NAMELIST`, `RECURSIVE`, names over six characters or with `_`) |
| `SOURCE_FORM` | Under FORTRAN-77: tabs in the first six columns, small letters outside constants and comments, `!` comments, debugging lines, a statement past column 72 (under `/EXTEND_SOURCE`), more than 19 continuation lines, and free source form, once per file. Under Fortran 90: a tab anywhere, debugging lines, past column 72, more than 19 continuation lines in fixed form or 39 in free form, and a free-form comment line over 132 characters |
| `OBSOLESCENT` | Under Fortran 90 only (on with `SYNTAX` unless named), Fortran 95's obsolescent features (its B.2), each `%FORT-I-OBSOLESCENT`: the arithmetic `IF`, the computed `GO TO`, an alternate return (a `*` dummy, `*label` in a `CALL`, `RETURN i`), loops sharing a terminal statement, a loop ending anywhere but at `END DO` or `CONTINUE`, a statement function, `DATA` among the executable statements, a `CHARACTER*(*)` function, the `CHARACTER*n` form of a length (not `CHARACTER*(*)`, nor `C*n` after a name), and fixed source form, once per file at its first statement; and the features Fortran 95 deleted (its B.1), each `%FORT-I-DELETED`, which govax still compiles: `ASSIGN`, the assigned `GO TO`, an assigned format (`PRINT K, X`), `PAUSE`, the `H` edit descriptor, a `REAL` or `DOUBLE PRECISION` `DO` variable, and a jump to `END IF` from outside its `IF` block |

The keywords also have negative forms (`NOSYNTAX`, `NOSOURCE_FORM`, and
`NOOBSOLESCENT`), and there are `ALL` and `NONE`. You can abbreviate them.
`/STANDARD` alone, or with only `F77`, `F90`, and `NO` keywords, starts
from `ALL`. The default is `/NOSTANDARD`. `/STANDARD=(NOSYNTAX,OBSOLESCENT)`
looks for the obsolescent features alone. `/WARNINGS=NOGENERAL` does not
suppress these messages, since you asked for them.

Under `SYNTAX`, an intrinsic function in a constant expression (the value
of a `PARAMETER`, an initial value, a bound, a kind, or a `CASE` value) is
also judged, even though govax computes every function that it can there,
as VAX FORTRAN did. FORTRAN-77 allows no function in a constant
expression. Fortran 90 allows only an elemental function whose arguments
and value are `INTEGER` or `CHARACTER`, and also `REPEAT`, `TRIM`, and the
inquiry and `SELECTED_` functions. So `PARAMETER (N = CEILING(2.5))`
reports `extension to Fortran 90: a REAL argument to CEILING in a constant
expression`. Beyond that, the meaning of a program is not examined. A
non-integer subscript, `.AND.` of integers, and a character variable
beside a number in a common block are not flagged, and neither is
anything in a module of a text library. These short spellings of VAX
FORTRAN are flagged: `FUNCTION F` for `FUNCTION F()`, `&s` for the `*s` of
an alternate return, and a bare `X` for `1X` in a format.

**The object and MACRO files.** `FORTRAN` writes the object module, as VAX
FORTRAN does, so that the sequence `FORTRAN`, `LINK`, `RUN` works as it
does on VMS. The compiler generates MACRO-32, and the command assembles it
with the govax MACRO assembler as it goes. The object module is the one
that MACRO would produce from that source, except for its headers, which
name the compiler (`GOVAX FORTRAN V1.0-n`) and the command. The object file
has the name of the source with the type `OBJ`, in the default directory,
unless `/OBJECT=file` specifies another file. `/NOOBJECT` writes no object
file.

`/MACRO` also writes the MACRO-32 source as a file, which you can read
([section 5](#5-the-macro-file)) or assemble yourself. The file has the
name of the source with the type `MAR`, in the default directory, or the
name that `/MACRO=file` specifies, regardless of the name of the object
file. `/NOMACRO` is the default, except with `/DEBUG` and the debugger
symbols. In that case the MACRO file is always written, since the debugger
reads it. `/NOOBJECT/MACRO` writes the MACRO file alone, and `/NOOBJECT`
alone only compiles and reports errors. A compilation with errors writes
neither file. The MACRO source that the compiler generates always
assembles without a message. If it ever does not, the error is in the
compiler (`%FORT-F-COMPILERBUG`), and nothing is written.

**Debugging.** `/DEBUG` specifies what the object module holds for the
debugger. The compiler does this by writing `.ENABLE DEBUG` or
`.DISABLE TRACEBACK` in the MACRO source that it generates, so a plain
`MACRO` command on the MACRO file does the same. The debugger records come
with the MACRO file, whose lines they number:

| Form | Debugger records | Traceback records | MACRO file |
| --- | --- | --- | --- |
| `/NODEBUG`, the default | no | yes | with `/MACRO` |
| `/DEBUG`, `/DEBUG=ALL` | yes | yes | yes |
| `/DEBUG=TRACEBACK` | no | yes | with `/MACRO` |
| `/DEBUG=SYMBOLS` | yes | no | yes |
| `/DEBUG=NONE`, `/DEBUG=NOTRACEBACK` | no | no | with `/MACRO` |

A list of keywords means only what it names, as with the `/DEBUG`
qualifier of MACRO, and `NOSYMBOLS` or `NOTRACEBACK` alone removes that
item from the default. `/DEBUG` does not turn off the optimizer, so under
`/OPTIMIZE`, the default, it issues `%FORT-I-DEBUGOPTIMIZE`: a variable can
be held in a register, and its location in memory can be out of date.
`/DEBUG` does prevent the optimizer from expanding calls in line, so that
a breakpoint at a routine stops every call of the routine. To
debug, specify both `/DEBUG` and `/NOOPTIMIZE`, as the examples in the DCL
Dictionary do, and link with `/DEBUG` too, as
[section 10](#10-debugging-a-compiled-program) shows.

**Traceback lines.** A traceback names the FORTRAN line of each routine:
the line of the statement that was running, or, for a routine that called
another, the line of the call. VAX FORTRAN tracebacks did the same:

```text
%SYSTEM-F-ABORT, abort
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

TRACED          INNER                              14      00000047  0000067B
TRACED          OUTER                               9      00000015  00000617
TRACED          TRACED                              3      00000017  00000617
```

In this example, `/OPTIMIZE` expanded the call of OUTER in line
([section 9](#9-the-optimizer-optimize)), so the code of OUTER is part of
TRACED and both rows show the same PC. The traceback still has a row for
OUTER, at its own line.

The traceback records of MACRO carry no line numbers, so the compiler marks
its MACRO file with a comment, `; TBT$ FORTRAN`. When the govax MACRO
assembler sees the comment, it writes a table of the FORTRAN lines into the
traceback records of the object module. Any other MACRO assembler treats
the comment as a comment. Two more comments mark the code of a call that
was expanded in line: `; TBT$ INLINE` begins and ends the code, and a
repeat mark, a line number followed by an equal sign (`;   12=`), names the
line that the following instructions came from. Under `/DEBUG`, the table
in the object module is the table of the MACRO file, for the debugger, and
a traceback (`RUN/NODEBUG`) finds the FORTRAN line through the comments in
the MACRO file. An object module compiled with `/DEBUG` and linked without it has no
line numbers. `/DEBUG=NOTRACEBACK` writes no traceback records at all.

**FORTRAN-66.** `/NOF77` reads a program as FORTRAN-66 did where
FORTRAN-77 changed the meaning. The default is `/F77`:

| What | `/F77` | `/NOF77` |
| --- | --- | --- |
| A `DO` whose limits give no passes | Runs no times | Runs once |
| OPEN's default `STATUS=` | `'UNKNOWN'` | `'NEW'` |
| OPEN's default `BLANK=` | `'NULL'` | `'ZERO'` |
| `EXTERNAL SIN` | A routine of your own called `SIN` | The library's function; `EXTERNAL *SIN` is your own |

**Recursion.** `/RECURSIVE` makes every FUNCTION and SUBROUTINE of the
compilation recursive, as if each one specified `RECURSIVE`. It never
applies to a main program or a BLOCK DATA unit. `/NORECURSIVE`, the
default, leaves recursive only the routines that specify `RECURSIVE`. An
`OPTIONS /RECURSIVE` or `OPTIONS /NORECURSIVE` statement before a unit
changes the setting for that unit. The program means the same either way,
unless it reads a local variable that it did not set in the same call,
which FORTRAN-77 leaves undefined.
[Section 12](#12-recursive-and-reentrant-routines) describes the rules and
their costs.

**Layout.** `/[NO]ALIGN` is not in VAX FORTRAN V5.0, whose structures and
common blocks are always packed. Packing is also the default here. The
qualifier comes from a later VAX FORTRAN, through the OPTIONS directive of
the HP Fortran manual:

| Form | Meaning |
| --- | --- |
| `/NOALIGN`, `/ALIGN=NONE`, `/ALIGN=PACKED` | PACKED for both classes: any byte |
| `/ALIGN`, `/ALIGN=ALL`, `/ALIGN=NATURAL` | NATURAL for both classes |
| `/ALIGN=class=rule`, `/ALIGN=(class=rule,...)` | The rule for that class, packed for a class not named |

The classes are `RECORDS` (or `STRUCTURES`) and `COMMONS`. The rules are
`PACKED`, `NATURAL`, and, for `COMMONS` only, `STANDARD`. You can
abbreviate the keywords, as in `/ALIGN=RECO=NATU`. The **natural boundary**
of a value is as follows:

- for an INTEGER, LOGICAL, or REAL value, its length, at most 8;
- for any COMPLEX value, 16;
- for a CHARACTER value, 1;
- for a substructure or a union, the largest boundary of its fields;
- for an array, the boundary of its element.

`STANDARD` is the same, but at most 4. A structure laid out by `NATURAL`
has a length that is a multiple of its boundary, so that the elements of a
record array stay aligned. A record of such a structure in static storage
is on that boundary. An AUTOMATIC record is aligned only on a longword,
which is all that the address of a stack frame guarantees. The program
section of a common block is aligned as strictly as its names require. The
setting in effect where a `STRUCTURE` or `COMMON` statement stands is the
setting that lays it out, so a program can mix layouts with `CDEC$ OPTIONS`
groups ([section 4](#4-source-form-directives-and-include)). Units that
exchange records or share a block must agree. A record argument of another
layout is `RECORDARG`, and a block declared alike but laid out differently
draws the warning `COMMONLAYOUT`.

## 4. Source form, directives, and INCLUDE

A FORTRAN source file is laid out in columns, a legacy of punched cards
(section 1.3 of the language manual). This layout is *fixed form*. Every
file uses it except a `.F90` file, whose free form
[section 13](#13-fortran-90) describes:

| Columns | Field |
| --- | --- |
| 1-5 | the statement label, 1 to 5 digits (blanks and leading zeros don't count) |
| 6 | the continuation indicator: anything but a blank or 0 makes the line part of the statement before it |
| 7-72 | the statement (to 132 with `/EXTEND_SOURCE`) |
| 73-80 | a sequence number, ignored (none with `/EXTEND_SOURCE`) |

A tab within the first six columns ends the label field (*tab-format*
lines). After the tab, a digit from 1 to 9 is the continuation indicator,
and any other character starts the statement. A C, `*`, or `!` in column 1,
or a blank line, is a comment. A `!` elsewhere starts a comment that runs
to the end of the line, unless the `!` is in a character or Hollerith
constant. A D in column 1 marks a debugging line, which is compiled with
`/D_LINES` and is a comment otherwise. A statement can have 19 continuation
lines, or as many as `/CONTINUATIONS=n` specifies (up to 99).

`CDEC$` lines are compiler directives: `CDEC$` in columns 1 to 5, a blank
or tab in column 6, and no continuation lines. A directive can stand
anywhere, before a unit or among its statements:

| Directive | What it does |
|---|---|
| `CDEC$ IDENT 'string'` | The object module's identification. A file is one module, so the file's first IDENT counts, and later ones are ignored. |
| `CDEC$ PSECT /block/ attr[,attr]...` | Changes a common block's program section (`//` for blank common): `LCL` or `GBL`, `[NO]WRT`, `[NO]SHR`, and `ALIGN=n`, a power of two from 0 (a byte) to 9 (a page). |
| `CDEC$ TITLE ['string']`, `CDEC$ SUBTITLE ['string']` | The listing's page headings ([section 3](#3-the-fortran-command)). |
| `CDEC$ OPTIONS /option[/option]...` ... `CDEC$ END OPTIONS` | A group of declarations with their own alignment (nesting to 100 levels). An option is `/[NO]ALIGN[=value]`, as on the command ([section 3](#3-the-fortran-command)), or `/WARN=[NO]ALIGNMENT`, an informational message for each field or common name not on its natural boundary, off unless asked for. A group changes only the classes it names, must be in one unit, after a `SUBROUTINE`, `FUNCTION`, or `BLOCK DATA` statement and before the executable statements, and can't begin or end inside a structure declaration. |

A string is at most 31 printable characters. Every unit of a file that
names a block must give it the same attributes (`%FORT-E-PSECTDIFFER`). A
store to a `NOWRT` block is an access violation when the program runs. The
FORTRAN command sees only one file at a time, so for separately compiled
files that disagree, it is LINK that warns, as the VMS LINK does. The block
takes its attributes from the first module that defines it, so the order of
the LINK input can decide whether the block is writable. Alignment is the
exception: the largest alignment counts, and alignments never conflict.

```text
%LINK-W-MULPSC, conflicting attributes for psect BLK
	in module VNOWRT file DUA2:[000000]VNOWRT.OBJ;1
```

To keep the attributes consistent, put such a directive in an `INCLUDE`
file with the COMMON statement of the block.

`INCLUDE 'file'` reads a file (of type `.FOR` unless you give another
type) in place of the statement. The file is found relative to the file
that includes it: on the host, in the directory of that file; on a volume,
on its device and in its directory. Included files can include others, up
to 10 levels deep.

`INCLUDE '(module)'` reads a module of a text library.
[Section 6.5](USERS-GUIDE.md#fortran) of the user's manual describes how to
create one. The module is found in the first of these places that has it:

1. the libraries given with the source, in order, as in
   `FORTRAN PROG+MYDEFS/LIBRARY` (the default type of a library is
   `.TLB`);
2. the library or search list that the logical name `FORT$LIBRARY` names;
3. `SYS$LIBRARY:FORSYSDEF.TLB`, if it exists. On the system volume, this
   text library holds the govax modules described below, and you can add
   modules to it with `LIBRARY/TEXT`;
4. the built-in definition modules of govax.

`INCLUDE 'lib(module)'` reads only that library, which is found as an
INCLUDE file is found.

The built-in modules let a program use the names that VMS defines without
FORSYSDEF.TLB, the VAX FORTRAN definition library. Each module holds the
names of the VMS definition file of the same name, with their values, as
`INTEGER*4` and `PARAMETER` statements:

```fortran
      INCLUDE '($SSDEF)'
      INCLUDE '($SYSSRVNAM)'
      INTEGER*4 STATUS, NOW(2)
      STATUS = SYS$GETTIM(NOW)
      IF (STATUS .NE. SS$_NORMAL) CALL LIB$SIGNAL(%VAL(STATUS))
```

| Modules | What they define |
|---|---|
| `$SSDEF`, `$RMSDEF`, `$LIBDEF`, `$FORDEF`, `$MTHDEF`, `$OTSDEF`, `$STRDEF`, `$SHRDEF`, `$CLIDEF` | Condition values |
| `$FORIOSDEF` | `FOR$IOS_name`: the number `IOSTAT=` returns for each FORTRAN error (for an end of file, -1 instead) |
| `$SYSSRVNAM` | Every system service as an `INTEGER*4` function named in `EXTERNAL` |
| `$CHFDEF` | A handler's arrays: offsets, and the structures `CHFDEF`, `CHFDEF1`, and `CHFDEF2` |
| `$JPIDEF`, `$SYIDEF`, `$DVIDEF`, `$LNMDEF`, `$LKIDEF` | Item codes |
| `$QUIDEF`, `$SJCDEF`, `$JBCMSGDEF` | The batch queues: `$GETQUI`'s and `$SNDJBC`'s functions, items, and flags, and the job controller's condition values |
| `$IODEF`, `$TTDEF`, `$TT2DEF`, `$DCDEF`, `$DEVDEF`, `$MSGDEF`, `$FIBDEF`, `$ATRDEF` | I/O functions, devices, and the disk ACP |
| `$FABDEF`, `$RABDEF`, `$NAMDEF`, `$XABDEF` | RMS's blocks, as constants |
| `$DSCDEF`, `$STSDEF`, `$PSLDEF`, `$PRVDEF`, `$PRTDEF`, `$STATEDEF` | Descriptors, condition fields, the PSL, privileges, protections, process states |
| `$MNTDEF`, `$DMTDEF` | `$MOUNT`'s item codes and flags, and `$DISMOU`'s flags |
| `$SECDEF`, `$PRCDEF`, `$PQLDEF`, `$LCKDEF`, `$ACCDEF`, `$BRKDEF`, `$OPCDEF` | Other services' flags and blocks |
| `$LIBCLIDEF`, `$LIBDCFDEF`, `$LIBDTDEF`, `$LIBVMDEF`, `$SMGDEF` | The run-time library's other constants |

A module costs a program only the time to read it. A constant generates no
code or storage, and the lines of a module do not appear in the MACRO file
without `/LIST`. An `EXTERNAL` statement in a module of a text library (any
library, not only these) reaches the object module only if the unit uses
the name. An `EXTERNAL` statement in the files of the program itself always
reaches the object module, whether or not the name is used, since that is
how a BLOCK DATA unit is linked.

To read the modules, extract them from `SYS$LIBRARY:FORSYSDEF.TLB` on the
system volume (`LIBRARY/TEXT/EXTRACT=module`), or create the text library
with `go run ./internal/fortran/sysdef/mkforsysdef` in the govax source
directory. `FORT$LIBRARY` or `/LIBRARY` can name a modified copy.

The lines of an INCLUDE file appear in the MACRO file only with `/LIST`,
as in `INCLUDE 'limits/LIST'` or `INCLUDE '(TIMES)/LIST'`. With `/NOLIST`,
the default, only comments that name the file appear
([section 5](#5-the-macro-file)). A file must itself be listed for an
INCLUDE statement in it to list anything.

`FORTRAN A+B` compiles the files as one source, one after the other, into
one object module (and, with `/MACRO`, one MACRO file) named for `A`. A
program unit can even continue from one file into the next.

A problem with the layout of a line is reported with the line and column.
After an error, no object or MACRO file is written. A fatal error, such as
an INCLUDE file that cannot be read, stops the compilation:

```text
$ FORTRAN BAD
%FORT-E-BADLABEL, statement label field holds "X", which is not a label of 1 to 5 digits
  at line 2 of DUA1:[WORK]BAD.FOR;1
    X   Y = 2
  --^
%FORT-F-INCLOPEN, can't read the INCLUDE file 'NOWHERE': error opening DUA1:[WORK]NOWHERE.FOR; as input
-RMS-E-FNF, file not found
  at line 5 of DUA1:[WORK]BAD.FOR;1
        INCLUDE 'NOWHERE'
  --------------^
%FORT-E-ENDNOOBJ, DUA1:[WORK]BAD.FOR;1 completed with 2 diagnostics - object deleted
```

## 5. The MACRO file

`FORTRAN/MACRO` writes the MACRO-32 source that the compiler generates as a
file. Without `/MACRO`, the command assembles the source without keeping
it. `/DEBUG` also writes the file, for the debugger
([section 3](#3-the-fortran-command)). The MACRO file is meant to be read
beside the program that it came from. It starts with a description of how
it was produced. It holds every line of the source as a comment, with its
line number, just before the instructions that the line became, so
comments and declarations appear where they are in the source. Comments
mark where each INCLUDE file starts and ends. With `/LIST` on the INCLUDE
statement, the lines of the file appear too, each with its include depth
before the number. Consider this program and its INCLUDE file,
`LIMITS.FOR`, which holds `INTEGER N`:

```text
      PROGRAM SQUARES
C     Squares of the first N integers
      INCLUDE 'limits/LIST'
      DO 10 I = 1, N
	PRINT *, I,
	1  I*I
10    CONTINUE
      END
```

`FORTRAN/NOOPTIMIZE/MACRO` writes this `SQUARES.MAR`, the unoptimized code
of the compiler, which the output of the optimizer
([section 9](#9-the-optimizer-optimize)) improves on:

```text
	.TITLE	SQUARES
	.IDENT	/01/
;
; Compiled by GOVAX FORTRAN V1.0-712 on  2-NOV-2026 09:14:22.05
; from DUA1:[WORK]SQUARES.FOR;1
; by the command FORTRAN/NOOPTIMIZE SQUARES
;
; Each line of the FORTRAN source appears as a comment, with its line number, before
; the instructions it became. An INCLUDE file's lines appear only with INCLUDE's
; /LIST, their include depth before the number; a comment names the file either way.
; Each routine's storage map says where its variables are.
;
	$DSCDEF				; descriptor codes, DSC$K_

; Storage map for SQUARES, the main program
;   N     INTEGER  $LOCAL+0  SQUARES.N
;   I     INTEGER  $LOCAL+4  SQUARES.I
;

	.PSECT	$LOCAL,PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT,LONG
SQUARES.N:
	.BLKL	1			; N
SQUARES.I:
	.BLKL	1			; I
SQUARES.$C1:
	.BLKL	1			; DO 10's count
SQUARES.$T1:
	.BLKL	1			; temporary

	.PSECT	$PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG
SQUARES.$IO1:
	.WORD	8			; an I/O statement's control block: its size
	.WORD	^X0000			; flags: none
	.LONG	0			; (not used yet)
SQUARES.$D1:
	.WORD	4			; length
	.BYTE	DSC$K_DTYPE_L,DSC$K_CLASS_S
	.ADDRESS SQUARES.I
SQUARES.$D2:
	.WORD	4			; length
	.BYTE	DSC$K_DTYPE_L,DSC$K_CLASS_S
	.ADDRESS SQUARES.$T1

	.PSECT	$CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;    1        PROGRAM SQUARES
	.ENTRY	SQUARES,^M<>
;    2  C     Squares of the first N integers
;    3        INCLUDE 'limits/LIST'
; INCLUDE file DUA1:[WORK]LIMITS.FOR;1:
;1   1        INTEGER N
; end of DUA1:[WORK]LIMITS.FOR;1
;    4        DO 10 I = 1, N
	MOVL	SQUARES.N,SQUARES.$C1	; DO 10's count
	MOVL	#1,SQUARES.I
	TSTL	SQUARES.$C1
	BGTR	SQUARES.$2
	BRW	SQUARES.$1
SQUARES.$2:
SQUARES.$3:				; DO 10's body
;    5  	PRINT *, I,
;    6  	1  I*I
	PUSHL	#-1
	PUSHAB	SQUARES.$IO1
	CALLS	#2,G^FTN$WRITE_SL
	PUSHAQ	SQUARES.$D1
	CALLS	#1,G^FTN$IO_ITEM
	MULL3	SQUARES.I,SQUARES.I,SQUARES.$T1
	PUSHAQ	SQUARES.$D2
	CALLS	#1,G^FTN$IO_ITEM
	CALLS	#0,G^FTN$IO_END
;    7  10    CONTINUE
SQUARES.L10:
	INCL	SQUARES.I
	DECL	SQUARES.$C1		; one pass fewer
	BLEQ	SQUARES.$4
	BRW	SQUARES.$3
SQUARES.$4:
SQUARES.$1:
;    8        END
	MOVL	#1,R0			; SS$_NORMAL
	RET

	.END	SQUARES
```

The prefix of each source line is one tab stop wide, so tab-format lines
keep their layout. Look for the following in the code:

- **The module** is named for the first program unit of the file (here,
  the name in the PROGRAM statement). A main program without a PROGRAM
  statement is named `file$MAIN`, as section 4.12 of the language manual
  specifies. `.END` names the main program, which is the transfer address
  of the image. Each program unit is a routine: a `.ENTRY` with its
  register save mask, called by `CALLS` under the VAX calling standard.
- **Storage is static.** The variables and arrays of each routine, and the
  cells that the compiler uses, are in the `$LOCAL` program section. They
  are named `routine.name` (`SQUARES.I`), so that the debugger can name
  them ([section 10](#10-debugging-a-compiled-program)). Constants,
  descriptors, and I/O control blocks are in `$PDATA`, which is read-only.
  The code is in `$CODE`. The names that the compiler creates contain a
  `$`:
  - `$Cn`: the iteration count of a DO loop;
  - `$Sn`: the step of a DO loop;
  - `$Tn`: a temporary;
  - `$Kn` and `$Fn`: constants;
  - `$Dn`: descriptors;
  - `$IOn`: I/O control blocks;
  - `$Xn`: part of an expression, set aside;
  - `$n`: a label.

  The FORTRAN label 10 is `SQUARES.L10`. A name longer than the 31
  characters that MACRO allows becomes a numbered name, `.$Nn`, which the
  storage map lists.
- **Common blocks** come first in the file, each once. Each block is as
  long as its longest declaration in the file, and holds the initial values
  of every unit. A common block is a program section named for the block
  (blank common is `$BLANK`), overlaid, so that LINK starts the part of
  every module at the same place. The names that a unit gives to the parts
  of a block are assignments, such as `STORE.TOTAL = SHARED.$BASE+4`, as
  are the names that EQUIVALENCE overlays, and they occupy no storage.
- **Initial values** are in the storage itself: `.LONG`, `.WORD`, `.BYTE`,
  and `.ASCII`, with `.BLKB` for the gaps. A floating value is written in
  hexadecimal, with its source spelling in the comment. A run of items with
  the same value is a repetition, such as `.LONG 0[1000]`.
- **Dummy arguments** are reached through the argument list: `ISQ.N = 4`
  defines the offset of N, and `@ISQ.N(AP)` is N.
- **A DO loop** computes its iteration count first, skips the body if the
  count is zero or less, and counts down at the end (section 5.3.1.1 of the
  language manual). The variable ends one step past its last value.
- **Every branch reaches its target**, however far away the target is: a
  conditional branch is a byte branch on the opposite condition around a
  `BRW`.

## 6. FTNRTL, the run-time library

FTNRTL.EXE holds the routines that compiled programs call, for I/O, STOP,
and similar operations. It is a shareable image written in MACRO-32. Its
sources are in `internal/ftnrtl` (`mar/*.mar` and the options file
`ftnrtl.opt`), and it is built into govax, so it is always available. The
system volume has a copy in `SYS$SHARE` and its sources in `SYS$SOURCES`.
RUN and LINK look for FTNRTL as they look for any shareable image (the
logical name `FTNRTL`, then `SYS$SHARE:FTNRTL.EXE`, then the host library
directory), and use the built-in copy last, so `LINK` resolves its routines
with no options file. The routines are named `FTN$...`. The transfer vector
keeps each routine at a fixed offset, so a program linked against one
version of FTNRTL runs with any later version. FTNRTL is unique to govax,
and VMS doesn't have it. To run a compiled program on a real VAX, build
FTNRTL there from the same sources
([section 11](#11-a-large-program-and-running-on-vms)).

FTNRTL has the following routines, which MACRO programs can also call:

| Routine | What it does |
| --- | --- |
| `FTN$VERSION([text])` | Returns FTNRTL's version in R0 (`^X00010000` for V1.0) and, given a string descriptor, writes `FTNRTL V1.0` there, blank-padded or cut short |
| `FTN$STOP([display])` | FORTRAN's `STOP`: writes the display (or `FORTRAN STOP` without one) to `SYS$OUTPUT` and ends the image with `SS$_NORMAL` |
| `FTN$PAUSE([display])` | FORTRAN's `PAUSE`: writes the display (or `FORTRAN PAUSE` without one) to `SYS$OUTPUT`, then calls `LIB$PAUSE`, and returns when the program is to go on |
| `FTN$ADJARRDIM()` | Signals `%FOR-F-ADJARRDIM`, severe: `/CHECK=BOUNDS` found an adjustable array's upper bound below its lower |
| `FTN$NOTCONFOR()` | Signals `%FOR-F-NOTCONFOR`, severe, "array shapes do not conform": `/CHECK=BOUNDS` found two arrays of different shapes in a Fortran 90 array assignment. VAX FORTRAN had no such condition; it is govax's, FOR number 300 |
| `FTN$ALLOCATE(desc, flags, l1, u1, ...)` | Fortran 90's ALLOCATE of one allocatable array or array pointer: `desc` is its class NCA descriptor (its element size and rank filled in, POINTER 0 for an allocatable array), `flags` a longword (bit 0: STAT= given; bit 1: a pointer's, which is never already allocated, and whose block has an 8-byte header before it, a mark and the size, for DEALLOCATE to check; bit 2: the block cleared), and each dimension's bounds follow by value. Fills in the strides, bounds, size, A0, and last POINTER, with memory from `LIB$GET_VM` (8 bytes at least). Returns 0 in R0; on a failure, with flag bit 0 the condition's FOR number, else it signals `%FOR-F-ALREADYALLOC` (FOR number 301), or `%FOR-F-INSVIRMEM` |
| `FTN$BADARRDESC()` | Signals `%FOR-F-BADARRDESC`, severe, "argument is not an array descriptor of the dummy argument's rank": `/CHECK=BOUNDS` found an assumed-shape dummy given something other than a class NCA or class A descriptor of its rank (a call without the routine's interface, or a MACRO caller's mistake). (FORTRAN error number 303) |
| `FTN$NOTASSOC()` | Signals `%FOR-F-NOTASSOC`, severe, "pointer is not associated": `/CHECK=POINTERS` found a pointer's target about to be used while the pointer is disassociated. (FORTRAN error number 311) The compiled code calls it in the middle of an expression, keeping nothing in R0 and R1 |
| `FTN$UNALLOCATED()` | Signals `%FOR-F-UNALLOCATED`, severe, "allocatable array is not allocated": the same for an allocatable array. govax's own, FOR number 312 (`NOTALLOC`, FORTRAN error number 302, is `DEALLOCATE`'s) |
| `FTN$GET_TEMP(desc)` | The storage of an array the compiler makes when the program runs, on the heap: a statement's temporary past 64 KB, or the value of a function whose value's shape is known only when it runs. `desc` is a class A descriptor with its size (ARSIZE) filled in; takes that many bytes (8 at least) from `LIB$GET_VM` into its POINTER, or signals `%FOR-F-INSVIRMEM`. `FTN$DEALLOCATE` gives it back |
| `FTN$DEALLOCATE(desc, flags)` | Fortran 90's DEALLOCATE of one allocatable array or array pointer: gives its memory to `LIB$FREE_VM` and clears POINTER. With flag bit 1, a pointer's, the descriptor must describe the whole of a block `FTN$ALLOCATE` or `FTN$ALLOC_SCALAR` made for a pointer, in order. Returns 0 in R0; for an array not allocated, with flag bit 0 the FOR number 302, else it signals `%FOR-F-NOTALLOC`; for a pointer's target that isn't such a block, 304, or `%FOR-F-BADDEALLOC` (govax's own) |
| `FTN$ALLOC_SCALAR(cell, flags, size)` | Fortran 90's ALLOCATE of a scalar pointer: `cell` is the longword that holds its target's address (a CHARACTER pointer's descriptor's POINTER), `flags` `FTN$ALLOCATE`'s (bit 1 always set), `size` the target's size in bytes, by value. Takes the memory as `FTN$ALLOCATE` does for a pointer, and stores its address in `cell`. Returns 0 in R0, or 41 or `%FOR-F-INSVIRMEM` |
| `FTN$DEALLOC_SCALAR(cell, flags, size)` | Fortran 90's DEALLOCATE of a scalar pointer: the target at the address in `cell` must be a block made for a pointer, of `size` bytes; gives it back and clears `cell`. Returns 0 in R0; otherwise as `FTN$DEALLOCATE` for a pointer (302, `%FOR-F-NOTALLOC`; 304, `%FOR-F-BADDEALLOC`) |
| `FTN$READ_SL(icb, unit)`, `FTN$WRITE_SL(icb, unit)` | Start a list-directed READ or ACCEPT, or WRITE, PRINT, or TYPE statement: `icb` is its control block (a word of size, 8; a word of flags, bit 0 ERR=, bit 1 END=, bit 2 IOSTAT=, bit 3 a run-time format, bit 4 a statement of a unit compiled `/F90` (Fortran 90's reading of formats, blanks, padding, and list-directed and namelist text), bit 5 nonadvancing (`ADVANCE='NO'`), bit 6 EOR=, bit 7 an ADVANCE= neither YES nor NO, which fails the statement with `BADADVANCE`; a longword, 0), `unit` the unit by value (-1 for PRINT and `WRITE (*,...)`, -2 for TYPE, -3 for ACCEPT, -4 for `READ f` and `READ (*,...)`) |
| `FTN$READ_SF(icb, unit, format)`, `FTN$WRITE_SF(icb, unit, format)` | Start a formatted READ, or WRITE, PRINT, or TYPE: `format` is a FORMAT statement's block (the address of a longword where FTNRTL keeps the parsed format, a word of the text's length, a word of flags, the text's address, and with flag bit 0 the routine for its variable format expressions, called with the expression's number and the caller's AP and FP) or, with the control block's bit 3, a run-time format's descriptor |
| `FTN$READ_IF(icb, desc, format)`, `FTN$WRITE_IF(icb, desc, format)`, `FTN$READ_IL(icb, desc)`, `FTN$WRITE_IL(icb, desc)` | Start a formatted or list-directed statement on an internal file: `desc` is a CHARACTER place's descriptor, class S one record, class A a record per element |
| `FTN$ENCODE(icb, buffer, format, count)`, `FTN$DECODE(icb, buffer, format, count)` | Start ENCODE or DECODE: one record of `count` characters (a longword, by value; negative is 0) at the address `buffer` |
| `FTN$READ_SN(icb, unit, group)`, `FTN$WRITE_SN(icb, unit, group)` | A whole namelist READ or WRITE (it has no items; `FTN$IO_END` ends it): `group` is the group's block, the address of its name (a counted string, in capitals), a longword of how many entities, and for each the addresses of its name and of its descriptor (class S, or class A for an array; for an object of a derived type a class Z header whose length is how many entities follow and whose pointer is 0 or its shape, then its components', class NCA under an array of a type) |
| `FTN$PRINT_LIST(icb)`, `FTN$WRITE_LIST(icb)` | Start `PRINT *` and `WRITE (*,*)` as the compiler once called them, kept for programs linked then |
| `FTN$ADVANCE(text)` | ADVANCE='s value when only the program knows it: 0 in R0 for YES, 1 for NO, 2 for anything else, its case and trailing blanks ignored. The compiler then makes one of three begin calls, the last with bit 7 of its control block |
| `FTN$IO_ITEM(desc)` | Reads or writes one value, described by a descriptor: a scalar (class S), a whole array (class A), or a section or strided array (class NCA, its elements in array element order) of `BYTE` (`DSC$K_DTYPE_BU`), `LOGICAL*2` and `*4` (`WU`, `LU`), `INTEGER*2` and `*4` (`W`, `L`), `REAL*4` (`F`), `REAL*8` (`D` or `G`), `REAL*16` (`H`), `COMPLEX*8` (`FC`), `COMPLEX*16` (`DC` or `GC`), `COMPLEX*32` (`HC`), or text (`T`) |
| `FTN$IO_END([size])` | Ends the statement, writing its last record (a nonadvancing statement's is left open in the unit), and returns its status in R0: 0, -1 at an end of file, -2 at an end of record, or the error's FOR number; signals the error if the control block names none of ERR=, END=, EOR=, and IOSTAT=. A nonadvancing READ with SIZE= passes the address of a longword, where the count of characters taken from the record is stored |
| `FTN$READ_SU(icb, unit)`, `FTN$WRITE_SU(icb, unit)` | Start an unformatted sequential READ or WRITE |
| `FTN$READ_DF(icb, unit, format, rec)`, `FTN$WRITE_DF`, `FTN$READ_DU(icb, unit, rec)`, `FTN$WRITE_DU` | Start a direct access READ or WRITE of record `rec` (by value), formatted or unformatted |
| `FTN$RAB(unit)` | The address of a connected unit's RAB in R0, or 0: `unit` by reference |
| `FTN$REWRITE_SF(icb, unit, format)`, `FTN$REWRITE_SU(icb, unit)` | Start a REWRITE of the unit's current record, formatted or unformatted |
| `FTN$READ_KF(icb, unit, format, key, keyid, match)`, `FTN$READ_KU(icb, unit, key, keyid, match)` | Start a keyed READ (`key` a descriptor, `keyid` by value, -1 with no KEYID=, when the unit goes on with its last; `match` by value: 0 KEY= or KEYEQ=, 1 KEYGE=, 2 KEYGT=, 3 KEYNXT=, 4 KEYNXTNE=, 5 KEYLE=, 6 KEYLT=) |
| `FTN$OPEN(icb, unit, keyword, value, ...)`, `FTN$CLOSE(...)` | OPEN and CLOSE: after the unit (by value), each keyword a longword of its code (bits 0 to 7, VMS's library's codes) and how its value comes (bits 8 to 15: 4 the value itself, 7 a descriptor's address, 3 or 5 a word's or longword's address), then the value (KEY=, code 23, the address of a block: a word, a word counting the longwords after it, then for each key three longwords, its type, 14 CHARACTER or 8 INTEGER with 512 added for DESCENDING, its first byte, and its last byte); returns the status as `FTN$IO_END` does |
| `FTN$INQUIRE(icb, keyword, value, ...)` | INQUIRE: the unit (code 1) or file (code 14) a keyword too, and each answer a keyword followed by where to store it; never fails |
| `FTN$REWIND(icb, unit)`, `FTN$BACKSPACE`, `FTN$ENDFILE`, `FTN$UNLOCK`, `FTN$DELETE` | REWIND, BACKSPACE, ENDFILE, UNLOCK, and DELETE of the current record |
| `FTN$DELETE_D(icb, unit, rec)`, `FTN$FIND(icb, unit, rec)` | DELETE of record `rec`, and FIND |
| `FTN$DEF_FILE(icb, unit, m, n, v)`, `FTN$DEF_FILE_W(...)` | DEFINE FILE `u(m,n,U,v)`, `v` a longword's or a word's address |
| `FTN$ERRSNS([fnum], [rmssts], [rmsstv], [iunit], [condval])`, `FTN$ERRSNS_W(...)` | The system subroutine ERRSNS: the last I/O error's FOR number, RMS status and status value, unit, and condition value, stored as longwords (or words, for `_W`) where the arguments point, a missing or zero argument passed over; then cleared |
| `FTN$DATE(buf)`, `FTN$DATE_T_DS(string)` | The system subroutine DATE, `dd-mmm-yy`: 9 bytes at an address, or into a descriptor's string, filled with blanks or cut short |
| `FTN$TIME(buf)`, `FTN$TIME_T_DS(string)` | TIME, `hh:mm:ss`: 8 bytes, or as `FTN$DATE_T_DS` does |
| `FTN$IDATE(i, j, k)`, `FTN$JDATE(i, j, k)` | IDATE: the month, the day, and the year's last two digits, as words or as longwords |
| `FTN$SECNDS(x)` | SECNDS, a REAL\*4 in R0: the seconds since midnight less `x`, plus a day once if that is negative |
| `FTN$EXIT([status])`, `FTN$EXIT_W([status])` | EXIT: `$EXIT` with a longword's or a word's status, SS$_NORMAL without one |
| `FTN$IMVBITS(m, i, len, n, j)`, `FTN$JMVBITS(...)`, `FTN$BMVBITS(...)` | MVBITS: EXTZV and INSV, every argument a word's address, a longword's, or (for an `INTEGER(1)` TO) a byte's |
| `FTN$DATE_AND_TIME(date, time, zone, values)`, `FTN$DATE_AND_TIME_W(...)` | Fortran 90's DATE_AND_TIME: `CCYYMMDD`, `hhmmss.sss`, and `+hhmm` into the strings the descriptors describe, and eight longwords (or words) at `values`; the zone from SYS$TIMEZONE_DIFFERENTIAL (blanks and -HUGE without it); an argument 0, or past the count, is absent |
| `FTN$SYSTEM_CLOCK(count, rate, max)`, `FTN$SYSTEM_CLOCK_W(...)` | SYSTEM_CLOCK: the system time's hundredths modulo HUGE+1, 100, and HUGE, as longwords or words |
| `FTN$RANDOM_F(x)`, `_D`, `_G`, `_H` | RANDOM_NUMBER of one element of that format: MTH$RANDOM's draws on FTNRTL's seed (one for F, three for D and G, five for H) |
| `FTN$RANDOM_SEED(size, put, get)`, `FTN$RANDOM_SEED_W(...)` | RANDOM_SEED: the seed's size (1, or 2 words), set from `put`, given to `get`; with none of them the first seed, 1234567 |
| `FTN$CPU_TIME_F(t)`, `_D`, `_G`, `_H` | Fortran 95's CPU_TIME of that format: the process's CPU time, `$GETJPIW`'s JPI$_CPUTIM in 10 ms ticks, divided by 100; -1 if `$GETJPIW` fails |
| `FTN$JISHFTC(i, shift, size)` | The intrinsic function ISHFTC of INTEGER\*4s (by reference): the low `size` bits of `i` shifted `shift` places to the left (`-shift` to the right), circularly, the other bits as they were, in R0 |
| `FTN$IISHFTC(i, shift, size)` | The same of INTEGER\*2s, its word sign-extended to an INTEGER\*4 in R0, as Table D-3 gives IISHFTC's result |
| `FTN$LEN(s)`, `FTN$INDEX(s, t)`, `FTN$ICHAR(s)` | LEN, INDEX, and ICHAR of strings by descriptor, an INTEGER\*4 in R0 |
| `FTN$ADJUSTL(r, s)`, `FTN$ADJUSTR(r, s)` | Fortran 90's ADJUSTL and ADJUSTR: `s` with its leading blanks moved to its end, or its trailing blanks to its start, into the string `r` describes, both by descriptor |
| `FTN$REPEAT(r, s, n)` | REPEAT: `n` (an INTEGER\*4 by reference) copies of `s` into `r`, an empty dynamic string (class D) given its storage here, or a string of the value's length; BADREPEAT (FOR number 305) for an `n` below 0 or a value past 65,535 characters |
| `FTN$SCAN(s, set, back)`, `FTN$VERIFY(s, set, back)` | SCAN and VERIFY: the position in `s` of the first (with `back` true, the last) character in `set`, or not in it, or 0, in R0; `back` a LOGICAL by reference |
| `FTN$INDEX_BACK(s, t, back)` | INDEX with BACK: where `t` last starts in `s` (with `back` false, first), or 0 |
| `FTN$CHABS(r, z)` | ABS of a `COMPLEX(16)` `z` (by reference): its modulus, a REAL\*16 at `r` |
| `FTN$CHSQRT(r, z)`, `FTN$CHEXP`, `FTN$CHLOG`, `FTN$CHSIN`, `FTN$CHCOS` | SQRT (the root whose real part isn't negative), EXP, LOG (the principal value), SIN, and COS of a `COMPLEX(16)` `z`, the value at `r`, which may be `z` |
| `FTN$CHPOWJ(r, z, n)`, `FTN$CHPOW(r, z, y)` | `z ** n` for an INTEGER\*4 `n`, by squaring (MTH$_UNDEXP for (0, 0) to a power of 0 or less), and `z ** y` for a `COMPLEX(16)` `y`, `EXP(y * LOG(z))`, at `r` |
| `FTN$SCALE_F(x, i)`, `_D`, `_G`; `FTN$SCALE_H(r, x, i)` | SCALE of a REAL `x` of that format and an INTEGER\*4 `i`: `x` times 2 to the `i`, in R0 (and R1), an H value at `r`; 0 below the format's range, and past it a floating overflow (SS$_FLTOVF_F) made by doubling the largest exponent |
| `FTN$SET_EXPONENT_F(x, i)`, and its kinds | SET_EXPONENT: `x`'s fraction times 2 to the `i`, its range as SCALE's |
| `FTN$SPACING_F(x)`, `FTN$RRSPACING_F(x)`, and their kinds | SPACING, a unit in the last place of `x` (TINY for 0, or below the range), and RRSPACING, `x`'s fraction's bits as a whole number (0 for 0) |
| `FTN$NEAREST_F(x, s)`, and its kinds | NEAREST: the value next to `x` toward `s`'s sign (`s` a REAL of any kind, its sign bit read): ±TINY from 0, 0 toward 0 from ±TINY, an overflow past HUGE |
| `FTN$CHAR(result, i)` | CHAR: the character whose code is `i`'s low byte, into the string `result`'s descriptor describes |
| `FTN$LLT(s, t)`, `FTN$LLE`, `FTN$LGT`, `FTN$LGE` | The lexical comparisons, the shorter string padded with blanks: -1 (.TRUE.) or 0 in R0 |
| `FTN$BITEST(i, pos)`, `FTN$BJTEST(i, pos)` | BTEST of an INTEGER\*2 or \*4: -1 or 0 in R0 |
| `FTN$IIBITS(i, pos, len)`, `FTN$JIBITS` | IBITS, an INTEGER\*4 in R0 (IIBITS's word sign-extended) |
| `FTN$IIBSET(i, pos)`, `FTN$JIBSET`, `FTN$IIBCLR`, `FTN$JIBCLR` | IBSET and IBCLR in R0 (IIBCLR's word sign-extended to an INTEGER\*4) |
| `FTN$IZEXT(i)`, `FTN$JZEXT(i)` | ZEXT of the word at `i`, in R0 |
| `FTN$SNGLQ(q)`, `FTN$DBLEQ(q)`, `FTN$GBLEQ(q)` | A REAL\*16 rounded to a REAL\*4 in R0, or a REAL\*8 in D_floating or G_floating in R0 and R1 |
| `FTN$QEXT(result, x)`, `FTN$QEXTD`, `FTN$QEXTG`, `FTN$QFLOAT` | A REAL\*4, a REAL\*8 in D_floating or G_floating, or an INTEGER\*4 made a REAL\*16 at `result` |
| `FTN$NWORKERS()` | 1 in R0 |

The routines from `FTN$LEN` on are those of intrinsic functions that MTHRTL
does not have. A program uses them when it passes the name of such a
function as an argument; a reference to the function itself is generated
in line.

A list-directed statement writes to `SYS$OUTPUT`, with FORTRAN carriage
control. Each record begins with a blank (a new line at the terminal), and
holds at most 80 bytes after it. The field of a number begins with a blank
of its own, which at the start of a record serves as the carriage control.
A text value has no such blank, so a text value that starts a record is
preceded by a blank. These layouts are those of the VMS FORTRAN run-time
library, and were checked against it. Each value is written in the format
for its type (Table 7-1 of the language manual):

- a LOGICAL\*2 or \*4 value as ` T` or ` F` (L2);
- a LOGICAL\*1 or BYTE value as an integer in 5 columns (I5);
- an INTEGER\*2 value in 7 columns (I7), and an INTEGER\*4 value in 12
  (I12);
- a REAL value as `1PG15.7E2`, a REAL\*8 value as `1PG24.16E2`
  (`1PG24.15E3` in G_floating), and a REAL\*16 value as `1PG43.33E4`;
- a COMPLEX value as its two parts in `1PG14.7E2` (`1PG23.16E2` for
  COMPLEX\*16, `1PG23.15E3` in G_floating, and `1PG42.33E4` for the
  Fortran 90 type `COMPLEX(16)`), between `(`, `,`, and `)`;
- text as itself.

`1PG15.7E2` shows 7 significant digits. It writes a magnitude from 0.1 up
to 10\*\*7 in fixed-point form, followed by 4 blanks, and any other
magnitude, including zero, with an exponent. The wider formats work the
same way, with their own number of digits and an exponent of 2, 3, or 4
digits:

```text
      PRINT *, 42, .TRUE., 'IT''S', 3.4, 0.25, 1234567.0, 1.0E-5, 0.0
         42 TIT'S   3.400000      0.2500000       1234567.      9.9999997E-06
 0.0000000E+00
```

1.0E-5 is shown as `9.9999997E-06` because the nearest F_floating value is
just below it. The same values at REAL\*8:

```text
      PRINT *, 1D0/3D0, 1D16, 0D0
 0.3333333333333333      1.0000000000000000E+16  0.0000000000000000E+00
```

A value that does not fit in the rest of the record starts the next record.
The first record above, at 78 bytes, had no room for the last REAL value.
Only a text value longer than a record is split, filling as many records as
it needs. When `SYS$OUTPUT` is a print file, such as the `/OUTPUT=` log of
a command procedure, the carriage control of each record becomes the print
control of the record (a line, a blank line first, a new page,
overprinting, or a prompt), as a terminal shows it, rather than a character
of the record.

A COMPLEX value has no blanks inside it (section 7.3.1.2 of the language
manual). Each part is therefore written without the blanks of its field,
and the value is preceded by one blank, as the field of every other number
begins with one:

```text
      PRINT *, (1.0, -1.5), (0.0, 0.08)
(1.000000,-1.500000) (0.0000000E+00,7.9999998E-02)
```

A list-directed READ or ACCEPT reads values separated by blanks, tabs, and
record ends, with at most one comma between two values:

- A comma with no value before it is a null value, which leaves its item
  unchanged.
- A slash ends the statement, and leaves the remaining items unchanged.
- `3*5` is three values of 5, and `3*` is three null values.
- A number can go to any numeric item. For an integer item it is truncated
  (14.6 is 14).
- `T`, `F`, `.T`, or `.F`, in either case and followed by any characters,
  goes to a logical item, as does a number.
- `(re,im)` goes to a COMPLEX item, as does a number alone, which becomes
  the real part.
- `'text'` goes to a CHARACTER item, truncated or padded with blanks, and
  can span records.

Text that cannot begin a value (`ABC`) is `%FOR-F-LISIO_SYN`. A value of
the wrong kind for its item, or a number too large for it, is
`%FOR-F-INPCONERR`. In either case, the item keeps its value.

A MACRO program can call FTNRTL directly. This one calls `FTN$STOP`:

```text
$ TYPE STOPPER.MAR
	.TITLE	STOPPER
	.PSECT	DATA,NOWRT,NOEXE,LONG
TEXT:	.ASCID	/ALL DONE/
	.PSECT	CODE,NOWRT,EXE,LONG
	.ENTRY	START,^M<>
	PUSHAQ	TEXT
	CALLS	#1,G^FTN$STOP	; STOP 'ALL DONE'
	.END	START
$ MACRO STOPPER
$ LINK STOPPER
$ RUN STOPPER
ALL DONE
$ SHOW SYMBOL $STATUS
  $STATUS == "%X00000001"
```

To change FTNRTL, edit its sources in `SYS$SOURCES` and run
`@SYS$SOURCES:BUILDFTN`, which builds FTNRTL and installs it in `SYS$SHARE`
as a new version (see [Rebuilding FTNRTL, PLIGRTL, and the macro
library](USERS-GUIDE.md#rebuilding-ftnrtl-pligrtl-and-the-macro-library)
in the user's manual). You can also build your own copy elsewhere and
point the logical name `FTNRTL` at it. With the 21 `.MAR` files and `ftnrtl.opt` on your
volume:

```text
$ MACRO FTN_VECTOR,FTN_CONTROL,FTN_UNITS,FTN_STATEMENT,FTN_FORMAT,FTN_EDIT
$ MACRO FTN_FLOAT,FTN_LISTOUT,FTN_LISTIN,FTN_NAMELIST,FTN_INTERNAL,FTN_OPEN
$ MACRO FTN_INQUIRE,FTN_POSITION,FTN_UNFORMATTED,FTN_DIRECT,FTN_RECORD
$ MACRO FTN_KEYED,FTN_INTRINSICS,FTN_SYSTEM,FTN_ALLOC
$ LINK/SHAREABLE=FTNRTL/NOSYSLIB FTNRTL/OPTIONS
$ DEFINE FTNRTL DUA1:[WORK]FTNRTL.EXE
```

## 7. Differences from VAX FORTRAN

**Omissions.** govax omits these parts of VAX FORTRAN V5.0 and of its
compiler:

| What | What happens |
| --- | --- |
| `DICTIONARY` | `%FORT-E-NOTIMPL`: there is no Common Data Dictionary |
| Files on the host, for a running program | A program's RMS reaches only mounted volumes; the compiler itself reads and writes either |
| Object modules from the compiler | The command assembles the compiler's MACRO-32 with govax's MACRO; the object is MACRO's but for its headers |
| The debugger's FORTRAN language | It reads compiled names from the MACRO file, and its language stays MACRO ([section 10](#10-debugging-a-compiled-program)) |
| Parallel directives | `CPAR$` lines are comments, and `NWORKERS` is 1 |
| Threads, HP Fortran's `/REENTRANCY` and `NON_RECURSIVE` | A RECURSIVE routine is safe under ASTs and handlers; there are no threads to be safe under, and `OPTIONS /NORECURSIVE` exempts a unit from `/RECURSIVE` |
| Output identical to VAX FORTRAN's | Object code, messages, and listings are govax's own, by design |
| HP Fortran's `/CONVERT` qualifier and `OPTIONS /CONVERT` | VAX FORTRAN had neither; OPEN's `CONVERT=` and the logical name `FOR$CONVERTnnn` give a unit its conversion ([section 2](#2-language-summary)), the name without recompiling |
| A few corners of Fortran 90 | `%FORT-E-NOTIMPL` where each stands; [Fortran 90 features not yet supported](#fortran-90-features-not-yet-supported) lists them |

[Section 9](#9-the-optimizer-optimize) describes what a program can observe
of the optimizer.

**Choices.** Where the manuals at hand do not settle a rule, govax makes a
choice. No VAX FORTRAN compiler was available to check these choices,
though many of them rest on the VMS FORTRAN run-time library, which could
be run. govax makes the following choices:

- `/CONTINUATIONS` accepts 0 to 99. Without it the limit is 19 (39 in free
  form; see [section 13](#13-fortran-90)).
- `/NOCHECK` is the default. The manuals at hand do not state the default
  of VAX FORTRAN, which may have had `OVERFLOW` on; a program that depends
  on it should specify `/CHECK=OVERFLOW`. These are also govax choices: what
  a check does when it fails, the treatment of `(1)` in a dummy argument as
  open-ended, and the treatment of `/CHECK=UNDERFLOW` as a severe
  condition. So are `POINTERS`, the single keyword for pointers and
  allocatable arrays, and its conditions, FOR numbers 311 (`NOTASSOC`) and
  312 (`UNALLOCATED`), with their texts.
- `/WARNINGS`: of its keywords, only `DECLARATIONS` is in the manuals at
  hand (`ARGUMENT_CHECKING` is a keyword of the HP Fortran compiler). These
  are govax choices: `UNUSED` and `ALIGNMENT`, the default, the meaning of
  `/WARNINGS` alone, the text of each message, and `HOSTHIDDEN` and
  `UNREAD`, with the names that each one excludes. `/WARNINGS=NONE` leaves
  only the settings that each unit starts with, so a
  `CDEC$ OPTIONS /WARN=ALIGNMENT` directive in a source still produces its
  messages.
- `/STANDARD`: the manuals at hand give `SYNTAX` and `SOURCE_FORM` and
  nothing more. What is flagged comes from the blue print in the language
  manual, from the rules of FORTRAN-77 itself, and, for `F90`, from the
  Fortran 90 standard (its numbered syntax rules, section 3 on source form,
  chapter 13 on intrinsic procedures, and section B.2 on obsolescent
  features), with the additions of Fortran 95 and its obsolescent and
  deleted lists as the HP Fortran manual gives them. These are govax
  choices: `F77`, `F90`, `OBSOLESCENT`, the standard that each unit is
  judged by by default, and the messages. No keyword examines what a
  program means, except in the few cases that `OBSOLESCENT` and the
  intrinsic functions of a constant expression require, and no OPTIONS
  statement accepts the qualifier.
- The debugger: its language stays MACRO, unlike that of VAX FORTRAN, which
  wrote debugger records for its own language. The debugger reads what it
  knows of a variable from the MACRO file, so it needs that file, as it
  does for source lines. These are govax choices: `$LINEn`, the layouts,
  the messages about subscripts and pointers (`NOTALLOC`, `NOTASSOC`), and
  a break at a routine that stops after the entry code of the routine.
- The line numbers of a traceback come from a table that the govax MACRO
  assembler writes when the MACRO file indicates that the FORTRAN compiler
  generated it (a `; TBT$ FORTRAN` comment after `.IDENT`). The VMS MACRO
  assembler, given the same file, writes no table, so its traceback shows
  no lines ([section 3](#3-the-fortran-command)).
- `/NOF77`: the four rules are those of the language manual. The rule that
  a dummy argument named in EXTERNAL stays a dummy argument is a govax
  choice.
- `/DEBUG`: the keywords follow what is remembered of the VAX FORTRAN
  qualifier and the MACRO qualifier, since the manuals at hand give none.
  Writing the MACRO file under `/DEBUG` with the debugger symbols, even
  with `/NOMACRO`, is a govax choice, because the govax debugger reads that
  file.
- In a tab-format line, the tab stands for the columns before column 7, so
  the statement still ends at column 72 (or 132).
- A line whose first nonblank character is `!` is a comment line, and does
  not end a statement whose continuation lines follow it.
- Lines are not padded with blanks to column 72, so a character constant
  continued from a short line continues directly on the next line.
- `CPAR$` lines (parallel directives) are comments.
- INCLUDE files are found relative to the including file, up to 10 levels
  deep, and modules are found in the order that
  [section 4](#4-source-form-directives-and-include) gives. The language
  manual gives the forms of INCLUDE and its `/NOLIST` default. The rest is
  in a User Manual that is not at hand, as is the rule for which file names
  the output of `A+B`.
- `FTN$STOP` and `FTN$PAUSE` write to `SYS$OUTPUT`.
- Where the values are constants, the compiler also checks at compile time
  the rules of the file statements that the VMS run-time library applies
  when the program runs: the text of a keyword, the combinations of OPEN
  specifiers, and when RECL is required (`%FORT-E-KEYCHOICE`,
  `OPENCONFLICT`, `NEEDRECL`, `RECORDUNIT`, `RECORDFORM`, `KEYEDREC`,
  `USEROPENNAME`). INQUIRE by both a unit and a file is an error, where the
  VMS library answers for the file.
- `CONVERT=` follows the VMS 7.1 FORTRAN run-time library, which a probe
  ran: the pairs of each conversion, what a failure does, the rules of
  `FOR$CONVERTnnn`, and a keyed READ whose key value goes to RMS
  unconverted, so that its bytes are those of the program and not those of
  the file. These are govax choices:
  - An object of a RECORD or derived type is its bytes, unconverted, as the
    VMS library writes a RECORD (gfortran converts each component).
  - The user PC of FLOCONFAI is always the call of the failing item, where
    the VMS library sometimes gave 0.
  - `FOR$CONVERTnnn` is read, and a bad value refused, for a formatted unit
    too. The VMS runs showed this only with a good value.
- REWIND, BACKSPACE, and ENDFILE leave a unit with no current record for
  REWRITE or DELETE, as the language manual says any statement does. The
  VMS runs showed this only after a WRITE and after a DELETE by number.
- The statements without a unit, and the unit `*`, use the VMS default
  units -1 to -4: -1 for PRINT and `WRITE (*,...)`, -2 for TYPE, -3 for
  ACCEPT, and -4 for `READ f` and `READ (*,...)`. Which statement uses which
  unit is not known from VMS.
- An I/O error is signaled when its statement ends, after the items of the
  statement (and any function that they call) have run. The VMS run-time
  library may signal it sooner.
- The groups of a FORMAT can nest 8 deep inside its own parentheses (VMS
  accepts 8 and refuses 16). A comma is optional around an H constant, as
  it is around a character constant.
- At a `PAUSE`, the DCL command `DEBUG` runs the govax console `DEBUG` (as
  at any `LIB$PAUSE`), not the VMS debugger attached to the program.
- Where one file holds both a routine and a reference to it, the compiler
  checks them against each other: the type of a FUNCTION, that a SUBROUTINE
  is called and not referenced as a function, the number of arguments, and
  that the alternate return specifiers are in the positions of the `*`
  dummy arguments of the routine. VAX FORTRAN compiled each unit alone and
  could not perform these checks.
- An alternate return specifier has no longword in the argument list
  (`CALL CHECK(A, B, *10, *20, C)` is `CALLS #3`). The number that RETURN i
  chooses is returned in R0, which is 0 after a plain RETURN. A MACRO
  routine that a FORTRAN program calls with specifiers must do the same.
  The language manual does not describe how VAX FORTRAN laid these out.
- An actual argument of a statement function is assigned to a temporary of
  the type and length of its dummy argument, as an assignment would assign
  it, unless the argument is a constant or a variable of exactly that type
  and length, which is used in place. So a CHARACTER argument is truncated
  or padded to the length of the dummy argument, and the value to the
  length of the function. The language manual does not specify this rule.
  Naming a dummy argument after a `CHARACTER*(*)` name is an error
  (`%FORT-E-STMTFUNCLEN`), by the rule of FORTRAN-77.
- Changing the control variable of a DO loop inside the loop is an error.
  The language manual forbids it, and govax checks the statements of the
  loop itself.
- `.TRUE.` is the longword -1, and `.FALSE.` is 0 (only bit 0 counts). On
  LOGICAL values, `.AND.`, `.OR.`, and `.NOT.` work bit by bit, as they do
  on INTEGER values.
- A name that is only declared, and never used, is a variable, and receives
  storage.
- The name of a program unit names nothing else in its file. With a main
  program called TEXT, TEXT cannot be a variable or dummy argument of
  another unit in the file (`%FORT-E-BADUSE`). FORTRAN-77 seems to allow
  that in a unit that does not refer to the program.
- A COMPLEX\*8 product is computed in line, as `(ac - bd, ad + bc)`, with
  each product and sum rounded to F_floating, since MTHRTL has no routine
  for it. A COMPLEX\*16 product calls `OTS$MULCD_R3` (or `OTS$MULCG_R3`),
  and a COMPLEX quotient calls `OTS$DIVC`, `OTS$DIVCD_R3`, or
  `OTS$DIVCG_R3`. The routines work the same way, an instruction at a time.
  A product is `(ac - bd, ad + bc)`. A quotient computes `c*c + d*d`, then
  divides `(ac + bd)` and `(bc - ad)` by it, after first scaling c and d by
  a power of two so that the sum of squares cannot overflow or underflow.
  On VMS 7.1, `OTS$MULCG_R3` and `OTS$DIVCG_R3` give the same bits. So a
  part can differ from the exactly rounded value in its last bit. A
  quotient by a REAL or INTEGER value, whose imaginary part is a constant
  0.0, divides each part instead, as a REAL quotient is rounded. A product
  or quotient in a constant expression is computed the same way, so it has
  the value that the program would compute.
- A power is computed by the MTHRTL `OTS$` routines (`OTS$POWJJ`,
  `OTS$POWRJ`, `OTS$POWDD`, `OTS$POWCJ`, and related routines), except that
  an INTEGER or REAL base with a constant exponent from 1 to 8 is
  multiplied out in line: `X**2` is `X*X`. Either way, and in a constant
  expression too, a power with an INTEGER exponent is computed by repeated
  squaring, rounded at each product. For a negative exponent, it is the
  product of the reciprocals of the squares. So `X**7` is
  `(X * X**2) * X**4`, each product rounded, and `2.0 ** (-127)` is in
  range although `2.0 ** 127` is not.
  - A positive power has exactly the bits that VMS computes. A negative
    power can differ from the VMS routine in its last bit (70 of 192 values
    tried), since the method of that routine could not be determined.
  - A COMPLEX power always calls a routine, and its products and quotients
    are computed as the routines above compute them.
  - An INTEGER\*2 base to an INTEGER\*2 power (or to a small constant) is
    an INTEGER\*2 value, so with `I2` equal to 10, `I2**5` wraps to -31072.
    An INTEGER power computed in line wraps when it overflows, where the
    routine signals `SS$_INTOVF`.
  - A power of a REAL\*4 and a REAL\*8 value is computed by `OTS$POWRD` or
    `OTS$POWDR` in D_floating. Under `/G_FLOATING`, for which no such
    routine exists, both values are computed in G_floating.
  - Zero to a power of zero or less is an error in a constant expression,
    and `MTH$_UNDEXP` when the program runs.

  MIN, MAX, MOD, DIM, IAND, IOR, and IEOR require arguments of one kind.
- The arguments of an intrinsic function must be of one kind (except the
  two arguments of CMPLX), and a generic name selects by the highest of
  their types, as in a mixed operation. `MAX(I2, 5)` is IMAX0, an
  INTEGER\*2 value, since the constant fits a word, and `MAX(I2, J)`, with
  J an INTEGER\*4 variable, is JMAX0. A specific name for INTEGER\*2
  arguments accepts an INTEGER constant that fits a word (`IIABS(5)`), but
  no other argument of another type. LOGICAL arguments are accepted only
  where Table D-3 lists them (ZEXT, CHAR).
- IIBITS, IIBCLR, and IISHFTC return an INTEGER\*4 value, as Table D-3
  shows them, computing in a word and sign-extending the result. With `I2`
  equal to -1, `IBCLR(I2, 0)` is the INTEGER\*4 value -2. IIBSET returns an
  INTEGER\*2 value, and BITEST a LOGICAL\*2 value.
- The intrinsic functions that choose a value (ABS, MAX, MIN, DIM, SIGN)
  are computed before the statement that uses them, as a function call is.
  So in `IF (I .NE. 0 .AND. MAX(10/I, 1) .GT. 2)`, the quotient is computed
  even when `I` is 0. MOD of INTEGER values is `X - (X/Y)*Y`, which a zero Y
  ends with the divide-by-zero trap. ISHFT by a constant count is generated
  in line, and a count equal to or greater than the width of the integer
  gives 0.
- The name of a generic intrinsic function, passed as an argument, passes
  its specific name for the default integer, or otherwise for a REAL\*4
  argument (`IABS` is JIABS, and `INT` is JINT), according to `/[NO]I4`.
  JZEXT and IZEXT, when passed, read a word regardless of their argument,
  so a passed JZEXT given an INTEGER\*4 value loses the high word. A passed
  CHAR reads a byte. SIZEOF cannot be passed (`%FORT-E-NOTPASSABLE`).
- Variables are placed in `$LOCAL` at their natural alignment, at most a
  longword: a `LOGICAL*1` or CHARACTER variable anywhere, an `INTEGER*2`
  variable on a word, and the rest on a longword.
- An integer constant from -32768 to 32767 beside an INTEGER\*2 value or a
  shorter logical value is a word, as section 2.2.1.1 of the language
  manual specifies. So with `I2` equal to 100, `J = I2*1000` wraps to
  -31072. Two constants are computed in the default integer, so
  `30000+30000` is 60000. Two LOGICAL\*1 or BYTE values in arithmetic
  produce an INTEGER\*2 value. A LOGICAL value beside an INTEGER value
  takes the length of that INTEGER.
- A constant assigned to a short variable can also use the unsigned range
  of the variable (`B = 255` in a BYTE is -1). A value outside that range
  is an error.
- A letter given a type by two IMPLICIT rules is an error.
- The names in a common block have no gaps between them, regardless of
  their types. In `$LOCAL`, an EQUIVALENCE group goes on the boundary of
  its strictest member, and the other members go where the lists put them.
- The rules of the standard that the language manual does not state are
  errors: a dummy argument or function result in COMMON or EQUIVALENCE, a
  name in two blocks, two blocks associated, and DATA for a dummy argument,
  a function result, or blank common.
- DATA can initialize a named common block in any unit, not only in BLOCK
  DATA, though a BLOCK DATA unit can initialize only names in common
  blocks.
- The program section of blank common is `$BLANK`, and an unnamed BLOCK
  DATA unit is named `file$DATA`, so a file can hold at most one such unit.
- An EXTERNAL name is a reference in the object module whether or not code
  uses it, so LINK reports one that nothing defines. A name that the same
  file defines is omitted, since MACRO refuses a `.EXTRN` of its own
  routine.
- A character or Hollerith constant can initialize a LOGICAL item, as it
  can a number, and INTEGER and LOGICAL constants initialize each other's
  items, as assignment converts them. A REAL literal for a `REAL*8` item is
  rounded from its exact value: `DATA D /0.1/` is 0.1 in D_floating.
- A REAL literal in a REAL\*8 expression, or assigned to a REAL\*8
  variable, keeps its exact value, as section 2.3.1.2 of the language
  manual says of a literal in a higher-precision expression: `D = 0.1` is
  0.1D0, not the REAL\*4 value widened.
- `FUNCTION F*8(X)`, a length with no type keyword, applies the length to
  the type that F has from its first letter (here, `REAL*8`).
- Without `/CHECK=OVERFLOW`, integer overflow is not detected, and the
  result wraps. An integer division by zero always ends the program with
  the divide-by-zero trap of the VAX.
- A constant passed as an argument is read-only, so a routine that assigns
  to its dummy argument receives an access violation.
- Without `/CHECK=BOUNDS`, substring bounds that are not constants are not
  checked when the program runs. A substring past the end of its variable
  reaches the bytes after it. A substring whose last position is before its
  first moves or compares the number of characters that its length, taken
  as an unsigned word, gives: `S(5:4)` is empty, but `S(5:3)` is 65535
  characters long. Nor is a substring of a passed-length dummy argument
  checked against its length at compile time, except for a constant bound
  less than 1, or a first position after the last.
- A character constant passed as an argument is passed by descriptor. The
  VAX FORTRAN compiler and linker together pass a character constant given
  to a numeric dummy argument as a Hollerith constant, wherever the routine
  is. The govax LINK cannot do this, so it happens only when the file holds
  the routine. Otherwise a routine with a numeric dummy argument receives
  the descriptor (`%REF('ABCD')` specifies which is meant). The routine in
  the file is also checked: a Hollerith constant cannot go to its
  CHARACTER dummy argument (`%FORT-E-HOLLCHAR`).
- The `%DESCR` of a procedure, and a CHARACTER function passed by default,
  is a class S descriptor of data type `DSC$K_DTYPE_ZEM`. Its length is the
  length of the function, or 0 for any other procedure; the manuals do not
  specify these values. An EXTERNAL name that a type statement or IMPLICIT
  makes CHARACTER is taken to be a CHARACTER function, even if it is a
  subroutine, by caller and dummy argument alike.
- `%DESCR` of an assumed-size array describes its first element, as
  passing a CHARACTER assumed-size array does.
- A CHARACTER array passed whole is described by a class A descriptor, and
  an assumed-size array by the class S descriptor of its first element (a
  routine reads only the length and the address of either). A
  concatenation longer than 65535 characters is not reported.
- List-directed output records hold 80 bytes after their carriage control.
  Values follow one another with no blanks between them other than the
  blanks of their own fields. A text value that does not fit begins a new
  record. Zero is written with an exponent (`0.0000000E+00`). `PRINT *` and
  `WRITE (*,*)` both write to `SYS$OUTPUT`. All of this follows the VMS
  library.
- List-directed input accepts what the language manual refuses, as the VMS
  library does: a number alone for a COMPLEX item, and a number for a
  LOGICAL item (`1` stores 1). `0*7` stores the 7, and then reports
  `%FOR-F-LISIO_SYN`.
- A formatted record written to a unit holds 133 bytes, including its
  carriage control, and a record read holds 199 (`%FOR-F-OUTSTAOVE`,
  `%FOR-F-INPRECTOO`). These are the limits that the VMS library showed
  when it wrote a file and read the data of a procedure. At a terminal, a
  READ accepts as much of a line as the record of the unit holds, 133
  characters by default, as the VMS library did. A longer line is
  `%FOR-F-ERRDURREA` with `-RMS-W-TNS`, and the rest of the line goes to
  the next READ.
- Without OPEN, a blank in a numeric input field is a zero (BLANK='ZERO',
  the default of the language manual with no OPEN), so `1 2` under I3 is
  102. BN and BZ in the FORMAT change this.
- Units 5 and 6 at a terminal can each be read and written. Elsewhere, a
  READ of unit 6 is `%FOR-F-ERRDURREA`, as the VMS library reported, and a
  WRITE of unit 5 succeeds or fails as RMS allows on SYS$INPUT. Reading
  unit 6 at a terminal was not checked on VMS.
- A `+` record after a completed line starts a new line at the govax
  terminal, where a VMS terminal would overprint the previous line
  ([section 2](#2-language-summary)).
- Namelist input to an array follows the language manual. The VMS library
  could not be made to read such input from MACRO, so this rule is
  unconfirmed.
- ERRSNS reports every I/O error since its last call, including the errors
  that ERR=, END=, or IOSTAT= handled. Whether the VMS library saves those
  errors was not checked.
- Structures: "the same structure" for an aggregate assignment means the
  same declaration, even if another structure is declared alike. The field
  names of a map are at the level of their structure, so they must differ
  from the field names of the other maps and of the structure. A union can
  have one map, and a map can have no fields; a structure must declare
  something. A field named like an operator (`EQ`, `TRUE`) draws a warning.
- Records: a record in `$LOCAL` is on the boundary that its length gives
  it, at most a longword (under `NATURAL`, the boundary of its structure).
  A record can be passed only to a dummy record of its layout, not even to
  a byte array, and a dummy record accepts only such a record. An argument
  passed by `%VAL` or `%DESCR`, as in `%VAL(%LOC(R))`, is not compared.
  Layouts are compared across the units of one file only. `(R)` in
  parentheses is an error, not a copy. A record longer than 65,535 bytes
  cannot be an I/O item (`RECORDIOSIZE`), and a record that overlaps
  itself through a union is moved in no defined order. Other units of a
  file can repeat identical initial values (otherwise the error is
  `DATATWICE`).
- Typeless constants: bits that form a reserved operand are an error
  (`BADTYPELESS`) in an expression, where only a move would keep them. An
  octal or hexadecimal constant cannot be a CHARACTER value
  (`NOCHARVALUE`). A PARAMETER constant with nonzero digits beyond the size
  of its type is an error, where DATA truncates the value as section 4.3 of
  the language manual specifies.
- AUTOMATIC: the EQUIVALENCE group of an AUTOMATIC name is entirely in the
  frame, and cannot have a member in a block, in SAVE or STATIC, or with an
  initial value. A SAVE with no list leaves AUTOMATIC names in the frame.
  Both AUTOMATIC and STATIC are allowed in a main program. A variable given
  to `ASSOCIATEVARIABLE=` must be kept alive by the program, and one in the
  frame draws the warning `ASSOCFRAME` (a govax message). A frame too large
  for the stack ends the image with `SS$_ACCVIO` and no message when paging
  is off. With paging on, the stack grows.
- Recursion ([section 12](#12-recursive-and-reentrant-routines)): none of
  it is in VAX FORTRAN V5.0, and all of it comes from the HP Fortran
  manual, read for its DEC dialect.
  - Section 5.17 of that manual says that the local variables of recursive
    subprograms are saved by default, and section 5.3 says that they are
    automatic. govax follows section 5.3.
  - The name of a recursive function itself, used with an argument list, is
    a call, with or without `RESULT`, as Fortran 90 has it for a scalar
    result. gfortran refuses that without `RESULT` ("refers to the result
    variable"), so a program meant for both compilers should use `RESULT`.
  - An EQUIVALENCE group is static if any member must be static, and
    otherwise is entirely in the frame.
  - A frame variable is aligned on a longword at most, regardless of what
    `/ALIGN` asks for. CALLS leaves SP on a longword, and the VAX does not
    fault on unaligned data.
  - Frame variables are not cleared at entry, and `/CHECK` does not look
    for one that is read before it is set.
  - `ASSOCFRAME`, the warning for an associated variable in the frame, is a
    govax message.
  - A run-time library statement unwound by a handler
    ([section 8](#8-calling-vms-from-fortran)) is distinguished from a new
    statement on the same unit by its frame. A recursive routine called
    again after the unwind receives the same frames. So a statement on that
    unit from deeper than the unwound one, before any statement at its
    depth or above, is `RECIO_OPE`. Nothing in the frames distinguishes the
    two activations.
  - In the debugger, a DEPOSIT to a register of an outer call level goes to
    the place from which the RET will restore it (the VMS run did not
    settle this rule). The SP and PSL of an outer level cannot be changed.
- Fortran 90 ([section 13](#13-fortran-90)): there was never a VAX Fortran
  90 to compare with. So where the standard leaves a choice to the
  processor, govax made the choice, and the run-time side of every choice
  is that of FTNRTL:
  - Kinds are sizes in bytes (`REAL(8)`, `INTEGER(2)`), as the later DEC
    compilers numbered them. INTEGER(1) and COMPLEX(16) are added types.
    REAL(8) is D_floating or G_floating according to `/G_FLOATING`.
  - Arrays at run time are VMS class NCA descriptors. A module file is
    Fortran text in a format of govax's own (`NAME.F90$MOD`), with the
    search order, and with the stamp that ties the users of a module to the
    version of the module that they were compiled against. The variables of
    a module are static regardless of SAVE.
  - Every pointer starts disassociated, and storage that ALLOCATE creates
    with pointers in it is cleared, as Fortran 95 specifies (Fortran 90
    leaves them undefined). Any pointer can point into COMMON. ASSOCIATED
    of a zero-sized target is false.
  - ALLOCATE and DEALLOCATE with STAT= stop at their first failing object.
    A zero-sized allocation takes a block of 8 bytes. An unwind past a
    routine leaves its heap blocks allocated until its next entry.
  - FOR numbers 301 to 312 and their condition names (`ALREADYALLOC`,
    `NOTALLOC`, `BADARRDESC`, `BADDEALLOC`, `BADREPEAT`, the I/O statement
    conditions 306 to 310, `NOTASSOC`, and `UNALLOCATED`) are govax's own,
    as is `%DEBUG-W-NOTALLOC`.
  - A null argument (`CALL S(A,,B)`) through an explicit interface passes
    0, as an absent OPTIONAL argument does.
  - The first seed of RANDOM_NUMBER is 1234567. The zone of DATE_AND_TIME
    comes from the logical name `SYS$TIMEZONE_DIFFERENTIAL`, and is written
    without a `+` when it is positive.
  - In I/O: BLANK= is 'NULL' under `/F90` for an internal file and for a
    unit that no OPEN described, although INQUIRE returns 'ZERO' for such a
    unit. STATUS='REPLACE' gives the new file the version of the erased
    file when that version was the highest. Units 6 and `*` are distinct,
    so a record left open on one is not continued by the other. A record
    left open on a unit other than a terminal stays open across a terminal
    READ.
  - `/STANDARD=F90`, OBSOLESCENT, the `/WARNINGS` keywords HOSTHIDDEN and
    UNREAD, and `/CHECK=POINTERS` are govax's own, with the text of every
    message.
- Directives: a file is one module, so the first IDENT is that of the file,
  where VAX FORTRAN created a module for each unit. `ALIGN=` accepts a
  number as written, not the name of a PARAMETER. Choosing a PSECT
  attribute two ways for one block is an error, though the language manual
  forbids only LCL with GBL.
- `/ALIGN` is not in V5.0. Its grammar is that of the HP Fortran manual,
  and govax decides what that manual leaves to its *User Manual*:
  - every boundary except those that the manual states, including COMPLEX
    on an octaword (beyond the "up to 64-bit" of the manual);
  - the length of a union is not rounded up, only the length of a
    structure;
  - a packed structure as a field of a natural structure goes on the
    boundary of its largest field;
  - an AUTOMATIC record is only on a longword;
  - a `CDEC$ PSECT ALIGN=` smaller than the layout of a block requires is an
    error;
  - `/WARN=ALIGNMENT` is off by default, where the HP compiler turns it on;
  - a group cannot begin or end inside a structure declaration, and can
    come before the first statement of a main program.

## 8. Calling VMS from FORTRAN

A FORTRAN routine follows the VMS calling standard, so a program calls a
system service or an RTL routine as it calls any other routine: as a
function, for its status, or with CALL if the status does not matter.
`testdata/fortran/vmstour.for` is a single program that does everything
that this section describes, and the excerpts here come from it.

**Definitions.** `INCLUDE '($SSDEF)'` and the related modules
([section 4](#4-source-form-directives-and-include)) give the VMS names
their values, and `INCLUDE '($SYSSRVNAM)'` declares each service as an
INTEGER\*4 function. The modules do not declare RTL routines, so declare
those yourself. You must do so under `IMPLICIT NONE`, or when the first
letter of the name would make it REAL. A name that begins with `L`, such as
a `LIB$` routine, is INTEGER by default, but a name that begins with `S` is
not.

`INCLUDE '($HFSDEF)'` is govax's own: it declares the routines of HFSRTL,
govax's host file library (`HFS$OPEN`, `HFS$GET_RECORD`, ...), as
INTEGER\*4 functions, with their constants (`HFS$K_READ`, `HFS$M_HOST`,
...) and conditions. The routines open, read, and write the host's files,
which VMS doesn't have, so a program that calls them runs only on govax.
The user's manual describes them.

`INCLUDE '($JSONDEF)'` declares the routines of JSONRTL, the govax JSON
library (`JSON$PARSE`, `JSON$MEMBER`, `JSON$STRING`, ...), as INTEGER\*4
functions, with their type codes (`JSON$K_STRING`, ...) and conditions
(`JSON$_SYNTAX`, ...). The routines parse a JSON text and return the
values of the parsed document. [The JSON library](JSON-LIBRARY.md)
describes them and has FORTRAN examples.

**Arguments.** A numeric argument is passed by reference, and a CHARACTER
argument by descriptor, which is what most services expect. `%VAL` passes a
value, `%REF` passes the address of a CHARACTER value, `%DESCR` passes a
descriptor, and `%LOC` returns an address as a number. An omitted argument
is a longword of 0, in a function reference as in a CALL. The low bit of a
status indicates whether the call succeeded, and that bit is all that
`.NOT.` tests in an INTEGER value:

```fortran
      SUBROUTINE CHECK(STATUS)
      INTEGER*4 STATUS
      IF (.NOT. STATUS) CALL LIB$STOP(%VAL(STATUS))
      END
```

An item list is an array of records:

```fortran
      STRUCTURE /ITEM/
          INTEGER*2 BUFLEN, CODE
          INTEGER*4 BUFADR, RETADR
      END STRUCTURE
      RECORD /ITEM/ LIST(3)
      ...
      LIST(1).BUFLEN = 4
      LIST(1).CODE = JPI$_PID
      LIST(1).BUFADR = %LOC(PID)
      LIST(1).RETADR = 0
      ...
      CALL CHECK(SYS$GETJPIW(, , , LIST, IOSB, , ))
      CALL CHECK(IOSB(1))
      CALL CHECK(LIB$GETJPI(JPI$_PID, , , PID2))
```

A service that govax does not implement is still available to link
against. Calling it signals `SS$_UNSUPPORTED` and `%GOVAX-E-NOTIMPL` with
its name, as calling a missing RTL routine does. `$SNDJBC(W)` and
`$GETQUI(W)` work with the batch queues (see
[6.7 Batch queues](USERS-GUIDE.md#67-batch-queues) in the user's manual), with
`$QUIDEF`, `$SJCDEF`, and `$JBCMSGDEF` for their codes and statuses.

**Strings.** The `STR$` routines write to descriptors of any class. A
CHARACTER variable is a fixed-length string, padded with blanks or
truncated, and truncating it returns the warning `STR$_TRU`. The routines
that give a string a new length, `STR$APPEND` and `STR$PREFIX`, cannot use
a fixed-length string at all, and signal `STR$_ILLSTRCLA`. A position
outside the string is not a failure: the routine uses the nearest position
that makes sense, and returns the success status `STR$_ILLSTRPOS` or
`STR$_ILLSTRSPE`. Pass a character to `STR$DUPL_CHAR` by `%REF`.

The arithmetic routines `STR$ADD`, `STR$MUL`, `STR$DIVIDE`, `STR$RECIP`,
and `STR$ROUND` work on decimal numbers of any length. Each number is
passed as three arguments: a sign (0 or 1; only its low bit counts), the
power of ten by which its digits are multiplied, and the digits, a string
read up to its first character that is not a digit. A result is returned
in the same way.

- `STR$ADD`, `STR$MUL`, and `STR$RECIP` return their digits without leading
  zeros, with trailing zeros moved into the exponent. -1000 plus .0002 is
  sign 1, exponent -4, and digits `9999998`, and 999 plus 1 is digits `1`
  and exponent 3.
- The seventh argument of `STR$DIVIDE` is the number of digits wanted after
  the decimal point, and its eighth argument is 1 to round or 0 to
  truncate.
- `STR$ROUND` keeps a given number of significant digits.
- The second number of `STR$RECIP` is a precision limit: the last place of
  the quotient is the first power of ten below that limit.

A CHARACTER variable receives a shorter result right-justified, with zeros
before it. A zero divisor signals `STR$_DIVBY_ZER`:

```fortran
      CHARACTER*20 C
      INTEGER CSIGN, CEXP, STATUS, STR$DIVIDE
C     22 / 7 to six places, rounded: 3142857 times 10**-6,
C     C '00000000000003142857'.
      STATUS = STR$DIVIDE(0, 0, '22', 0, 0, '7', 6, 1, CSIGN, CEXP, C)
```

Each rule is that of VMS 7.1, from a probe of its routines
(`testdata/str113`), with one exception: a precision limit of zero, for
which the VMS `STR$RECIP` never returns, is `LIB$_INVARG`.

**Messages of your own.** A program can define conditions of its own,
each with a message that the system displays in the same form as its own
messages. The Message utility, the `MESSAGE` command, compiles a message
source file into an object module, which defines a global symbol for each
message and holds the text. The [MESSAGE](USERS-GUIDE.md#message) section
of the user's guide describes the source language and the command. Its
example, `WIDGET.MSG`, defines `WIDGET_SHIPPED` and `WIDGET_NOSTOCK`, each
with one `$FAO` argument.

A message symbol is a global symbol whose value is the status value. To
use one, name it in an EXTERNAL statement. `%LOC` of the name then returns
the value, and `%VAL(%LOC(name))` passes the value to a routine. The
arguments that follow the status value in a call of `LIB$SIGNAL` or
`LIB$STOP` are the number of `$FAO` arguments and the arguments
themselves, which the text of the message formats:

```fortran
      PROGRAM ORDERF
C     Report two widget conditions.  The message symbols are global
C     symbols that the message object module defines.
      EXTERNAL WIDGET_SHIPPED, WIDGET_NOSTOCK
      CALL LIB$SIGNAL(%VAL(%LOC(WIDGET_SHIPPED)), %VAL(1), %VAL(3))
      CALL LIB$SIGNAL(%VAL(%LOC(WIDGET_NOSTOCK)), %VAL(1), 'SPROCKET')
      CALL EXIT(%LOC(WIDGET_NOSTOCK))
      END
```

Link the program with the message object module:

```text
$ MESSAGE WIDGET
$ FORTRAN ORDERF
$ LINK ORDERF,WIDGET
$ RUN ORDERF
%WIDGET-I-SHIPPED, 3 widgets shipped
%WIDGET-E-NOSTOCK, no widgets of type SPROCKET are in stock
%TRACE-E-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

ORDERF          ORDERF                              6      0000002E  0000062E
%WIDGET-E-NOSTOCK, no widgets of type !AS are in stock
```

The first two messages are the signals. The program continues after each
one, because neither condition is severe. The last line is the report by
DCL of the status that the program passed to `EXIT`. DCL has only the
status value, so it displays the text with its `$FAO` directive as it is
written. A status value can also be compared with the status that a
routine returns: `IF (STATUS .EQ. %LOC(WIDGET_NOSTOCK))`.

**Condition handlers.** A handler is an INTEGER\*4 function of the signal
array and the mechanism array. Establish it with
`CALL LIB$ESTABLISH(name)`, and declare `EXTERNAL name`. The handler
handles conditions in the routine that established it and in the routines
that the establisher calls. The value that it returns, `SS$_CONTINUE` or
`SS$_RESIGNAL`, determines what happens next, unless the handler unwinds:

```fortran
      INTEGER*4 FUNCTION OPENED(NAME)
      CHARACTER*(*) NAME
      INTEGER*4 RECOVER
      EXTERNAL RECOVER
      CALL LIB$ESTABLISH(RECOVER)
      OPEN (UNIT=12, FILE=NAME, STATUS='OLD')
      OPENED = 1
      CLOSE (UNIT=12)
      END

      INTEGER*4 FUNCTION RECOVER(SIGARGS, MECHARGS)
      IMPLICIT NONE
      INCLUDE '($SSDEF)'
      INCLUDE '($FORDEF)'
      INCLUDE '($CHFDEF)'
      INTEGER*4 SIGARGS(*), LIB$MATCH_COND, DEPTH
      RECORD /CHFDEF2/ MECHARGS
      RECOVER = SS$_RESIGNAL
      IF (LIB$MATCH_COND(SIGARGS(2), FOR$_FILNOTFOU) .NE. 0) THEN
          PRINT *, 'Handler: no such file'
          MECHARGS.CHF$L_MCH_SAVR0 = 0
          DEPTH = MECHARGS.CHF$L_MCH_DEPTH + 1
          CALL SYS$UNWIND(DEPTH, )
      END IF
      END
```

`$UNWIND` to the depth in the mechanism array continues in the establisher
just after the call that failed, here at `OPENED = 1`. One level more
continues in the caller of the establisher, so `OPENED` returns, and its
value is the R0 that the handler left. The handler is called again, with
`SS$_UNWIND`, for each frame that the unwind removes. `LIB$SIG_TO_RET` as
a handler does the same without any of this code, and the routine returns
the condition as its status.

For FTNRTL errors in a statement with no `ERR=` or `IOSTAT=`, a handler can
continue from these:

- `INPCONERR`, which is signaled at its item, so that the statement
  continues, with the item set to 0 or left unchanged, according to its
  edit descriptor;
- `OUTCONERR` and `FORVARMIS`, which are signaled when the statement ends.

FTNRTL stops for the other errors, as the VMS library does. A handler can
unwind, but if it continues, the image ends with the message and status of
the condition. A statement that a handler unwinds from is abandoned: a
record that it began is not written, and the unit is free again. During a
statement, a statement in a handler or an AST routine on the same unit is
`RECIO_OPE`, which stops the program. This includes a function, in the list
of a PRINT statement, that itself executes a PRINT. On another unit or an
internal file, such a statement works.

`LIB$FIXUP_FLT` replaces a reserved floating operand and restarts the
instruction. `LIB$INT_OVER`, `LIB$DEC_OVER`, and `LIB$FLT_UNDER` enable or
disable their traps for the calling routine alone, from then on.
`LIB$SIG_TO_STOP` converts a condition to one that cannot be continued.

**AST routines.** An AST routine is a SUBROUTINE. Its one argument is the
AST parameter, passed **by value**, where a dummy argument expects an
address, so use `%LOC(PARAM)` to read it. A routine cannot name itself in
an EXTERNAL statement, so a routine that sets its own timer again obtains
its own address elsewhere, and passes it with `%VAL`:

```fortran
      SUBROUTINE TICK(PARAM)
      IMPLICIT NONE
      INCLUDE '($SYSSRVNAM)'
      COMMON /TIMER/ TICKS, DELAY, AGAIN
      INTEGER*4 TICKS, DELAY(2), AGAIN, PARAM
      VOLATILE TICKS
      IF (%LOC(PARAM) .EQ. 7) TICKS = TICKS + 1
      IF (TICKS .LT. 3) THEN
          CALL SYS$SETIMR(, DELAY, %VAL(AGAIN), %VAL(7), )
      ELSE
          CALL SYS$WAKE(, )
      END IF
      END
```

An AST can arrive between any two instructions, so a variable that both
the AST routine and the interrupted code use should be `VOLATILE`, as
`TICKS` is here. **FORTRAN variables are static.** If an AST routine calls
a routine that the interrupted code was in the middle of, the two calls
share the variables of that routine and the temporaries of the compiler,
and overwrite each other. Declaring the routine `RECURSIVE` gives each call
its own copy of both ([section 12](#12-recursive-and-reentrant-routines)).
`AUTOMATIC` alone gives each call its own variables, but not its own
temporaries. FTNRTL itself is safe to call from an AST, since it holds off
ASTs while its own lists change.

**Exit handlers.** `$DCLEXH` requires a block of four longwords or more: a
0 reserved for VMS, the address of the routine, the number of arguments
that the routine receives, and the address where VMS stores the exit
status, which is the first of those arguments, followed by any other
arguments of your own. The routine is called as the image ends, with that
status passed by reference. The handler declared last is called first:

```fortran
      EXITBLOCK(1) = 0
      EXITBLOCK(2) = %LOC(ATEXIT)
      EXITBLOCK(3) = 1
      EXITBLOCK(4) = %LOC(EXITVALUE)
      CALL CHECK(SYS$DCLEXH(EXITBLOCK))
```

FTNRTL closes units with an exit handler of its own, which it declares when
a program first uses a unit. So a handler declared before that point runs
after the units are closed, and a handler declared after it finds them
open.

**System subroutines.** Appendix D of the language manual describes these
subroutines, and `ERRSNS` ([section 2](#2-language-summary)):

| Name | What it does |
| --- | --- |
| `CALL DATE(buf)` | 9 bytes, ` 1-NOV-26`, the day with a leading blank; `buf` a variable, array, element, or substring of any type |
| `CALL TIME(buf)` | 8 bytes, `hh:mm:ss` |
| `CALL IDATE(m, d, y)` | Month, day, and the year's last two digits, all INTEGER\*2 or all INTEGER\*4 |
| `CALL EXIT[(status)]` | Ends the program, closing units; SS\$_NORMAL without a status |
| `y = SECNDS(x)` | REAL\*4: the seconds since midnight less x, plus a day if that's negative |
| `y = RAN(seed)` | REAL\*4, from an INTEGER\*4 seed it changes; `MTH$RANDOM` |
| `CALL MVBITS(m, i, len, n, j)` | Moves `len` bits from position `i` of `m` to position `j` of `n`; other bits stay. Under Fortran 90 it is an intrinsic subroutine: `m` any integer expression of `n`'s kind, the arguments by keyword too (`FROM`, `FROMPOS`, `LEN`, `TO`, `TOPOS`), and on arrays an element at a time |

A routine of your own with one of these names takes precedence, as does an
`EXTERNAL` statement that names it.

**DCL command routines.** `CLI$PRESENT`, `CLI$GET_VALUE`, `CLI$DCL_PARSE`,
and `CLI$DISPATCH` let a program ask about the command that ran it (a verb
that `SET COMMAND` added to the process), or parse commands of its own with
a table that `SET COMMAND/OBJECT` created, as the *OpenVMS Utility Routines
Manual* describes. `INCLUDE '($CLIMSGDEF)'` defines the statuses that they
return (`CLI$_PRESENT`, `CLI$_ABSENT`, `CLI$_COMMA`, ...). Declare the
routines `INTEGER` and the table `EXTERNAL`, as Example 4-1 of that manual
does. The example runs on govax as printed:

```fortran
      INTEGER STATUS, CLI$DCL_PARSE, CLI$DISPATCH
      INCLUDE '($RMSDEF)'
      EXTERNAL INCOME_SUBCOMMANDS, LIB$GET_INPUT
      STATUS = CLI$DCL_PARSE (%VAL (0), INCOME_SUBCOMMANDS,
     2                        LIB$GET_INPUT, LIB$GET_INPUT, 'INCOME> ')
      DO WHILE (STATUS .NE. RMS$_EOF)
        IF (STATUS) STATUS = CLI$DISPATCH ()
        STATUS = CLI$DCL_PARSE (%VAL (0), INCOME_SUBCOMMANDS,
     2                          LIB$GET_INPUT, LIB$GET_INPUT, 'INCOME> ')
      END DO
```

`CLI$DISPATCH` calls the function that the verb of the command names (its
`ROUTINE` clause), which asks about the command with `CLI$PRESENT` and
`CLI$GET_VALUE`. A command that `CLI$DCL_PARSE` refuses is signaled as a
warning, its message is displayed, and the status is returned. HELP SET
COMMAND describes SET COMMAND, and `SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]` has
a complete example, in PL/I.

Where no VAX FORTRAN was available to check a rule for calling VMS, govax
made its own choice. These are the choices that you are most likely to
meet:

- A second declaration of a name that a module declares is `DUPDECL` or
  `DUPATTR`, so do not declare a service that you also obtain from
  `$SYSSRVNAM`.
- A name used both as a function and in a CALL in one unit is `BADUSE`.
- The arguments of the system subroutines are checked at compile time
  (`SYSARG`, `SYSCOUNT`), against the types in the language manual.

## 9. The optimizer (/OPTIMIZE)

`/OPTIMIZE` is the default. An optimized program prints what it would have
printed without optimization, but it executes fewer instructions and makes
fewer references to memory. Its image is usually smaller. A program with
many small procedures can grow instead, because the calls of those
procedures are expanded in line:

| Program | `/NOOPTIMIZE` | `/OPTIMIZE` | Instructions | Data reads, before and after |
|---|---:|---:|---:|---|
| Matrix multiply, 60 by 60 | 3,101,670 | 696,635 | −77.5% | 2,860,141 to 447,727 |
| Sieve, ten times | 5,785,941 | 3,051,303 | −47.3% | 3,428,764 to 201,120 |
| Sort and dot product on dummy arguments | 6,876,958 | 1,842,988 | −73.2% | 5,871,618 to 1,210,542 |
| Small procedures called in loops | 2,272,426 | 1,329,607 | −41.5% | 2,216,185 to 537,831 |
| Records built, copied, and returned by functions | 719,708 | 366,819 | −49.0% | 1,751,288 to 243,102 |
| Sums into one array element in inner loops | 3,345,309 | 1,337,604 | −60.0% | 3,033,501 to 500,122 |
| A game of DUNGEON | 6,575,149 | 4,164,427 | −36.7% | 5,179,940 to 2,672,781 |

The data reads are the reads that the instructions of the program make
of their operands. They do not include the fetching of the instructions.
A program that spends its time in input and output gains less, since that
time is spent in FTNRTL. Except for DUNGEON, these programs are in
`testdata/opt84/kernels` and `testdata/opt206/kernels`.

`MEAN`, from [section 1](#1-a-first-program), compiled with `/NOOPTIMIZE`,
executes six instructions in each iteration of its loop:

```text
	.ENTRY	MEAN,^M<>
;    9        REAL A(*)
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

By default, it executes two:

```text
	.ENTRY	MEAN,^M<R6,R7,R8,R9>
;    9        REAL A(*)
;   10        MEAN = 0
	CLRF	R7
;   11        DO 10 I = 1, N
	MOVL	@MEAN.N(AP),R9		; DO 10's limit
	MOVL	#1,R6
	CMPL	#1,R9
	BGTR	MEAN.$1
	MOVL	MEAN.A(AP),R8
;   12     10 MEAN = MEAN + A(I)
MEAN.L10:				; DO 10's body
	ADDF2	-4(R8)[R6],R7
	AOBLEQ	R9,R6,MEAN.L10
MEAN.$1:
;   13        MEAN = MEAN / N
;   14        END
	CVTLF	@MEAN.N(AP),R0		; the function's value
	DIVF3	R0,R7,R0
	RET
```

The header of the MACRO file names each optimization pass. The passes did
the following:

- **The storage map shows where each value is.** `MEAN` is in R7 and I is
  in R6 throughout, and neither has a place in memory. The address of A is
  in R8 during the loop. The map says so:

  ```text
  ; Storage map for MEAN, a REAL function
  ;   A     REAL (*)  argument 1  @MEAN.A(AP)
  ;   N     INTEGER   argument 2  @MEAN.N(AP)
  ;   MEAN  REAL      R7          R7
  ;   I     INTEGER   R6          R6
  ;   R9 is $L1: DO 10's limit
  ;   R8 is $R1: A's address
  ;
  ```

  The compiler adds these names: `$Ln`, the limit of a DO loop; `$Hn`, a
  value computed before a loop; `$Un`, a value that a block uses twice;
  `$Rn`, the contents of a register; `$Wn`, one of the separate uses of a
  variable; and `$Xn.NAME`, a variable of a procedure whose call was
  expanded in line.
- **A variable has a place in memory only if it needs one.** VAX FORTRAN
  keeps every variable in static storage, so a variable keeps its value
  from one call of a routine to the next, and some programs depend on
  that. The optimizer preserves that behavior wherever a program can
  observe it. A variable keeps its place in memory if any of the following
  is true:
  - The variable is named in SAVE or STATIC, or the routine has a SAVE
    statement with no list.
  - The variable has an initial value.
  - The variable is in COMMON, is VOLATILE, or shares storage through
    EQUIVALENCE.
  - The address of the variable is passed to a routine or to an I/O
    statement.
  - Some path through the routine can read the variable before assigning
    it, so a later call can read the value that an earlier call left.

  Any other variable is held in registers only, and the storage map shows
  the register in place of an address. When such a variable is assigned in
  several places that have nothing to do with one another, each use can
  have a register of its own. The map then lists the others as `$Wn`, with
  the name of the variable.
- **A variable can be held in a register during a loop.** A variable that
  keeps its place in memory is then out of date in memory until the loop
  ends, when it is written back on each exit path. This matters in the
  debugger. During the loop, `EXAMINE` of the variable shows the value
  that it had before the loop, and the register that the storage map names
  (`R7 is $R1: S, during a loop`) holds its current value. The source lines
  stay in order in the file, so an instruction that was moved before a
  loop or to its bottom says where it came from: `; from line 17`. To
  debug a routine by its variables, compile it with `/NOOPTIMIZE`.
- **An array element can be held in a register during a loop.** In the
  following loop, `C(I,J)` is the same element in every iteration, because
  the loop changes neither I nor J:

  ```
        DO 30 K = 1, N
           C(I,J) = C(I,J) + A(I,K)*B(K,J)
     30 CONTINUE
  ```

  The optimizer reads the element into a register before the loop, uses
  the register in the loop, and stores the register in the element on each
  exit path. The storage map lists the register as
  `R8 is $E1: an element held through a loop`. An element with a constant
  subscript and a field of a record are held in the same way. The
  optimizer holds an element only when all of the following are true:
  - The loop does not change the subscripts of the element.
  - The loop refers to no other element of the same array that might be
    the same element. `A(J)` and `A(K)` might be the same element. `A(J)`
    and `A(J+1)` are never the same element, so a loop can hold both of
    them.
  - No call in the loop can read or change the element. An element of a
    local array that is never passed to a routine can be held in a loop
    that contains a call. An element of an array in COMMON or of a dummy
    argument cannot.
  - The first iteration is certain to refer to the element. A REAL or
    REAL\*8 element must be read in the first iteration, because the
    optimizer loads the element with a floating-point move.

  As with a variable, `EXAMINE` of the element during the loop shows the
  value that the element had before the loop.
- **A routine saves only the registers that are worth saving.** CALLS
  saves each of R6 to R11 that the entry mask names, and RET restores it,
  which costs two memory references at every call. A routine uses a
  register only if the values in it save more than that. A small routine
  often uses none, and its entry mask is `^M<>`.
- **Records are moved in quadwords.** An assignment of one record to
  another of up to 128 bytes is a series of `MOVQ` instructions, not a
  `MOVC3`, which moves one byte at a time. A function that returns a
  record or a COMPLEX\*16 value builds the value in the variable that the
  value is assigned to, with no temporary and no copy, where no other name
  can reach that variable during the call.
- **The value of a function is used where the call leaves it.** In
  `IF (ODD(I)) N = N + 1`, the branch tests R0 directly after the call.
  `K = TWICE(I) + 1` adds to R0 and stores the sum.
- **The range of each integer is followed.** The optimizer works out, for
  each INTEGER\*4 variable at each statement, the lowest and the highest
  value that the variable can have there. A DO variable that starts at 1
  is never negative. A value that `IAND` masks has an upper limit. A test
  narrows the range on each of its exits, so K is at most 100 in the body
  of a loop that begins `IF (K .GT. 100) GO TO 20`. The optimizer uses the
  ranges as follows:
  - `MOD(I, 8)` is one instruction that keeps the low three bits
    (`BICL3 #-8`), in place of a division, a multiplication, and a
    subtraction, when I cannot be negative and the divisor is a power of
    two. When the value is already smaller than the divisor, MOD
    disappears.
  - `MOD(N, 2) .EQ. 0` is a test of the low bit (`BLBS` or `BLBC`),
    whatever the sign of N. So is a test of `MOD(N, 8)` against 0.
  - A test that can have only one outcome is removed, with the statements
    that can then never run. `IABS` of a value that is not negative costs
    nothing.
  - Under `/CHECK=BOUNDS`, the check of a subscript that is certain to be
    within its dimension is omitted.
  - Constants that are multiplied in turn are multiplied once: `2*T*4` is
    `T*8`.

  An integer sum or product that can pass the largest or smallest
  INTEGER\*4 value wraps, with or without `/OPTIMIZE`, unless
  `/CHECK=OVERFLOW` is specified. The optimizer therefore assumes nothing
  about the result of such an operation. A variable that is in COMMON, is
  VOLATILE, shares storage through EQUIVALENCE, or has its address passed
  to a routine has no known range.
- **Calls of small procedures are expanded in line.** The code of the
  procedure is written where the call was, with the arguments of the call
  in place of its dummy arguments, and no call is made. In AVERAGE, from
  [section 1](#1-a-first-program), the call of MEAN becomes the following:

  ```text
  ; MEAN's code, in place of the call on line 5:
  ; TBT$ INLINE MEAN 5
  ;   10=
  	CLRF	R7
  ;   11=
  	MOVL	#1,R6
  AVERAGE.$2:				; DO 10's body
  ;   12=
  	ADDF2	AVERAGE.V-4[R6],R7
  	AOBLEQ	#4,R6,AVERAGE.$2
  ;   13=
  	CVTLF	#4,R0
  	DIVF3	R0,R7,AVERAGE.$T1
  ;   14=
  ; TBT$ INLINE END
  ;    5=
  ```

  A is the array V itself, and N is the constant 4. A comment that ends
  with an equal sign names the line that the following instructions came
  from, because the lines of MEAN are elsewhere in the file. The
  `; TBT$ INLINE` comments let a traceback show a row for MEAN
  ([section 3](#3-the-fortran-command)). MEAN itself is still compiled,
  so a routine in another file can call it.

  A call is expanded only if the procedure is in the same source file and
  is small. A module procedure qualifies only in the file of its module.
  A procedure is never expanded if any of the following is true:
  - It has an ENTRY statement, an alternate return, or an internal
    procedure.
  - It has an I/O statement, or another statement that passes a descriptor
    to FTNRTL.
  - It is RECURSIVE, or it has an AUTOMATIC variable.
  - One of its dummy arguments is CHARACTER, an assumed-shape or
    adjustable array, OPTIONAL, a POINTER, a TARGET, VOLATILE, or a
    procedure.
  - One of its variables must keep its value from one call to the next:
    a variable with SAVE, STATIC, or an initial value, or a variable that
    some path can read before assigning it.
  - It is compiled with `/CHECK` options that differ from those of the
    caller.

  No call is expanded in a file that calls `LIB$ESTABLISH` or
  `LIB$REVERT`, because a condition handler belongs to the frame of one
  routine. No call is expanded under `/DEBUG`
  ([section 10](#10-debugging-a-compiled-program)).
- **DO loops close with `AOBLEQ`**, `ACBL`, or `SOBGTR` on the variable. A
  test at the top of a loop moves to its bottom, and an index that a
  multiplication computes is kept in a register and incremented. So is the
  address of an element of an assumed-shape dummy argument or an array
  pointer: A0 plus the subscript times the stride. In `V = V + W` of two
  such dummy arguments, each iteration is four instructions, not six:

  ```text
  S.$15:					; array (line 4), dimension 1's body
  	ADDF2	(R8),(R7)
  	ADDL2	S.$B1+20,R7
  	ADDL2	S.$B2+20,R8
  	AOBLEQ	R9,R6,S.$15
  ```

- **Fortran 90 array statements share loops.** Consecutive array
  assignments of the same shape become one nest of loops when each one
  reads the arrays that the others write only at the same element, or not
  at all. So `A = B + 1.0` followed by `C = A * 2.0` is one loop of three
  instructions an iteration, not two loops of two. The assignments of a
  WHERE construct become one nest that tests the mask once at each element,
  when none of the assignments changes what the mask reads. Loops are not
  shared under `/CHECK=BOUNDS`, whose checks come before the loops of each
  statement. "The same shape" means the same shape as the compiler sees
  it: extents of the same constant, of the same text of bounds, or of the
  same array. Two allocatable arrays have bounds that only the program
  knows, so `B = A + 1.0` followed by `A = B * 2.0` on them keeps two
  loops. `optfuse.f90` and `optstride.f90` in `testdata/fortran90` measure
  these optimizations. Two related optimizations are not yet supported:
  - An assignment whose two sides may overlap in a way that only the
    program can determine (`A(I:I+999) = A(J:J+999) + 1.0`) goes through a
    temporary, rather than choosing the direction of its loop at run time.
  - `A = F(X)`, where F is an array-valued function, goes through the
    temporary of the function and a copy, rather than directly into A.

**Assumptions that the optimizer makes.** The optimizer relies on the rules
of the language, so a correct program prints the same output either way. A
program that breaks these rules can print something different with
`/OPTIMIZE`, or something different from one version of govax to the next:

- **A dummy argument changed through another name**, which the standard
  forbids: two dummy arguments given the same variable, or a dummy argument
  and the COMMON variable passed to it.
- **A subscript outside its array.** `A(I)` is assumed to be somewhere in
  A, not in the array that follows it in COMMON. The location of a constant
  subscript is exact.
- **A Fortran 90 pointer that points only where the standard allows:** at a
  TARGET or a part of one, at memory that ALLOCATE created, or at the
  target of another pointer, of its own type. A store through a pointer is
  assumed to leave alone every variable without TARGET (except a variable
  in COMMON), and every TARGET of a type that the pointer cannot point into
  (see [Pointers](#pointers) in section 13).
- **The control variable changed in the range of its DO**, which section
  5.3.1 of the language manual forbids. Where a call or another name could
  change the variable, the loop keeps its count and behaves as it always
  did.
- **A DO limit equal to the largest integer and known only at run time.**
  One step past the limit wraps, so `DO I = N-2, N`, with N equal to
  2147483647, never ends under `/OPTIMIZE`, though it ends under
  `/NOOPTIMIZE`. A constant limit of that value is safe. A range too wide
  for a count, such as `DO I = -2000000000, 2000000000`, fails the other
  way: `/OPTIMIZE` runs the loop as the formula of the language manual
  specifies, but the count of `/NOOPTIMIZE` overflows, so the loop does not
  run.
- **A DO variable that does not overflow.** The optimizer assumes that
  incrementing the control variable of a DO loop never wraps, although any
  other sum can. In the loop of the previous item that never ends, I
  wraps to a negative value, and the optimizer still computes an
  expression such as `MOD(I, 8)` as it would for a value that is not
  negative.

**Changes that only VOLATILE can declare.** The optimizer cannot anticipate
an AST routine or a condition handler. A variable that an AST routine
changes needs VOLATILE, or must be in COMMON and be read across a call. The
same applies to a variable or an array element that a condition handler
reads after a fault in a loop, and to a variable read after an unwind from
a call in a loop. A
loop with no call in it that waits for an AST to change a variable never
ends without VOLATILE (section 4.16 of the language manual).

Faults are not moved onto paths that had none. A division or a reserved
floating operand moves out of a loop only if the first iteration was
certain to reach it. So a fault can only occur sooner, before a store in
that first iteration. Two identical operations in a statement can become
one, so a handler can be called once where it would have been called
twice. A store whose value can fault stays, even if nothing reads it. A
function that builds a record in the variable that receives its value
stores the fields as it computes them. If a condition handler unwinds the
function before it returns, the variable holds the fields that the
function had stored, not its previous value.

Real VAX MACRO does not lengthen a branch that does not reach its target,
and the optimizer holds its branch lengths to those of the govax MACRO
assembler. The test programs assembled without a message on VMS 7.1
([section 11](#11-a-large-program-and-running-on-vms)), but this is not
confirmed for every program.

## 10. Debugging a compiled program

Compile with `/DEBUG` and `/NOOPTIMIZE`, link with `/DEBUG`, and `RUN`
starts the program in the debugger. [Section 12](USERS-GUIDE.md#12-the-debugger)
of the user's manual describes the debugger itself. Here is a small
program:

```fortran
      PROGRAM TOTALS
      REAL PRICES(3), SUM
      CHARACTER*8 NAME
      INTEGER M(2,2)
      DATA PRICES /1.5, 2.5, 3.0/
      NAME = 'WIDGETS'
      M(2,1) = 21
      SUM = TOTAL(PRICES, 3)
      PRINT *, NAME, SUM
      END
      REAL FUNCTION TOTAL(A, N)
      REAL A(N)
      TOTAL = 0.0
      DO 10 I = 1, N
         TOTAL = TOTAL + A(I)
 10   CONTINUE
      RETURN
      END
```

A session with it:

```
$ FORTRAN/DEBUG/NOOPTIMIZE TOTALS
$ LINK/DEBUG TOTALS
$ RUN TOTALS

         GOVAX DEBUG

%DEBUG-I-INITIAL, Language: MACRO, Module: TOTALS
DBG> SET RADIX DECIMAL
DBG> EXAMINE PRICES
TOTALS\TOTALS.PRICES(1):        1.500000
TOTALS\TOTALS.PRICES(2):        2.500000
TOTALS\TOTALS.PRICES(3):        3.000000
DBG> SET BREAK TOTAL.$LINE15
DBG> GO
break at TOTALS\TOTAL\TOTAL.$2
FORTRAN line 15: TOTAL = TOTAL + A(I)
   155:         MOVL    TOTAL.$B1+16,R0
DBG> EXAMINE N
TOTALS\TOTAL.N: 3
DBG> EXAMINE A(3)
TOTALS\TOTAL.A(3):      3.000000
DBG> EXAMINE TOTALS.M(2,1)
TOTALS\TOTALS.M(2,1):   21
DBG> STEP
stepped to TOTALS\TOTAL\TOTAL.$LINE16
FORTRAN line 16: 10   CONTINUE
   161:         INCL    TOTAL.I
DBG> DEPOSIT A(3) = 10.5
DBG> CANCEL BREAK/ALL
DBG> GO
WIDGETS    14.50000
%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'
```

- **Recursion.** In a recursive unit, a bare name refers to the innermost
  activation, and `SET SCOPE n` (or `SET SCOPE/CURRENT n`, or `n\NAME`)
  reaches the activation at call level `n`. Here the program is stopped in
  the fourth call of the recursive function `FACT` in `testdata/dbg89`,
  where `K` is ten times `N`:

  ```
  DBG> EXAMINE K
  DBG89F\FACT.K:  10
  DBG> SET SCOPE 3
  DBG> EXAMINE N
  DBG89F\FACT.N:  4
  DBG> EXAMINE 2\K
  DBG89F\FACT.K:  30
  ```

- **Names.** A bare name is a variable of the routine that the program is
  in, and `UNIT.NAME` names a variable of any unit from anywhere. In an
  internal procedure, a name that the procedure does not declare refers to
  the variable of its host, even one in the frame of a recursive host. In
  a module procedure, such a name refers to the variable of its module. A
  variable of a module is `MODULE.NAME`, or a bare name where the program
  uses the module. After `SET SCOPE n`, a bare name is a name of the
  routine at call level `n`, so a name that the routine lacks is
  `%DEBUG-E-NOSYMBOL`. A dummy argument is found through the active call of
  its routine, so from a routine with no active call it is
  `%DEBUG-W-NOTACTIVE`. A register name means the register, so
  `EXAMINE R1` does not show your variable `R1`; `EXAMINE U.R1` does.
- **Types.** Each value is shown according to its type: a REAL value as a
  number, a LOGICAL value as `.TRUE.` or `.FALSE.`, a COMPLEX value as
  `(re,im)`, and a CHARACTER value as text. A qualifier still takes
  precedence, as in `EXAMINE/HEXADECIMAL/LONGWORD X`.
- **Records.** An object of a derived type, or a DEC record, is shown a
  component at a time, each component by its own type. A component is
  named as FORTRAN names it: `PT%X` for a derived type (or `PT.X`), and
  `D.TIME.H` for a DEC record, with subscripts anywhere along the way, as
  in `S%P(2)%Y`. A component of an array of records is that component of
  every element, as in `PTS%Y`. `DEPOSIT PT%X = 9.5` reads the value as the
  type of the component. A whole record cannot be the target of a
  `DEPOSIT`. Here the program is stopped in a subroutine `WALK` of a
  program `GEO` that uses a module `SHAPES` (the MACRO module is named for
  the first unit of the file), with its dummy argument `Q(:)` given
  `PTS(1:5:2)`:

  ```
  DBG> EXAMINE GEO.PT
  SHAPES\GEO.PT%X:        1.500000
  SHAPES\GEO.PT%Y:        2.500000
  DBG> EXAMINE GEO.S%P(2:3)%X
  SHAPES\GEO.S%P(2)%X:    1.500000
  SHAPES\GEO.S%P(3)%X:    0.0000000
  DBG> EXAMINE Q%X
  SHAPES\WALK.Q(1)%X:     1.000000
  SHAPES\WALK.Q(2)%X:     3.000000
  SHAPES\WALK.Q(3)%X:     5.000000
  ```

- **Pointers.** A pointer is shown as the value that it points to.
  `EXAMINE P` shows the target. An array pointer shows the elements of its
  target (including the elements of a section, by the strides of its
  descriptor). `DEPOSIT P = 1.5` changes the target. A pointer that is not
  associated is `%DEBUG-W-NOTASSOC`. A pointer component is followed when
  it is named (`HEAD%NEXT%KEY`). In a record shown whole, a pointer
  component is shown as `pointer to` an address, or as
  `pointer, not associated`, since a record can point to itself. A pointer
  dummy argument is the pointer of the caller.
- **Subscripts.** `M(2,1)` uses the bounds and order of FORTRAN. An array
  named alone shows all of its elements, except that an assumed-size array
  shows only its first. The bounds of an adjustable array are its current
  ones, and so are those of the Fortran 90 allocatable, automatic, and
  assumed-shape arrays, which are read from their descriptors. An
  assumed-shape dummy argument given a section shows the elements of the
  section, by the strides of the descriptor. An allocatable array that is
  not allocated is `%DEBUG-W-NOTALLOC`. A section shows its elements with
  the first subscript varying fastest: `V(2:5)`, `M(1:2,1)`, `V(1:9:2)`,
  and `V(:3)` or `M(2,:)`, where an omitted bound is the bound of the array
  (you must give the last upper bound of an assumed-size array). `S(2:4)`
  of a CHARACTER scalar is a substring, and `NAMES(1:2)(1:3)` is a
  substring of each element. A subscript is read in the input radix. Under
  the default radix, hexadecimal, `V(10)` is `V(16)`, which is why the
  session above starts with `SET RADIX DECIMAL`. `V[1]` keeps its MACRO
  meaning, a zero-based element of the label.
- **Breaks at routines.** `SET BREAK SUB` stops at the first statement of
  `SUB`, after the code that starts the routine (copying the descriptor of
  an assumed-shape dummy argument, or filling in the dummy arguments of an
  ENTRY), so the dummy arguments can be read at once. A break at an ENTRY
  point stops at the statement after its ENTRY statement. The debugger
  still reports the break as `at routine SUB`. A break at a MACRO routine
  stops past its entry mask, as always.
- **Statements.** `UNIT.$LINEn` is the first instruction of FORTRAN line
  `n`, and `$LINEn` is the same in the current routine. The lines of an
  included file have no such label. A stop shows the FORTRAN line above
  the MACRO line, and `break at` may name another label at the same
  address, as in the session above. `STEP` goes to the next FORTRAN line,
  and `STEP/INSTRUCTION` to the next instruction. Lines are FORTRAN lines
  everywhere else too:
  - `%LINE 40` is the first instruction of line 40 (`SET BREAK %LINE 40`);
  - `SET BREAK/LINE` stops at each FORTRAN line;
  - the line column of SHOW CALLS shows the FORTRAN line;
  - `TYPE 33:35` and `EXAMINE/SOURCE` show the FORTRAN source. They read it
    from the file that the MACRO file names as its source, or from the
    comments in the MACRO file if that file cannot be found.

  Only the MACRO line under a stop keeps its line number in the MACRO
  file.
- **Expressions.** Within an expression, a name stands as a MACRO label
  does: under `EVALUATE` for its value (`EVALUATE I + 1`), and elsewhere
  for its address. A component or an element can also stand in an
  expression (`EVALUATE D.TIME.H + 1`, `EVALUATE M(2,3) + 1`, `S%P(2)%X`).
  The arithmetic is on the longword that the name holds, as for the data of
  a MACRO label, so a REAL value contributes its bits. `SET WATCH V(2)`
  watches that element.
- **Requirements.** All of this information comes from a table that the
  compiler writes in the MACRO file, as comments, under `/DEBUG`. Keep the
  file where the object module says it is, as you must to see source
  lines. Without the file, or without `/DEBUG`, the debugger knows only
  what the MACRO records provide: `EXAMINE SQUARES.I` shows a longword, and
  the symbol of a dummy argument is its position in the argument list.
- **The optimizer.** `/DEBUG` changes no instruction, so a bug does not
  disappear when you debug it. There is one exception: under `/OPTIMIZE`,
  `/DEBUG` leaves every call a call, where the optimizer would otherwise
  expand the calls of small procedures in line
  ([section 9](#9-the-optimizer-optimize)). Under `/OPTIMIZE`, a variable
  can also be in a register. A variable that is in a register throughout is read
  from the register. For a variable that is in a register only during a
  loop, the debugger shows an extra line that names the register and its
  contents, since the debugger cannot tell whether the program is in that
  loop.

## 11. A large program, and running on VMS

**DUNGEON.** R. M. Supnik's FORTRAN version of the game, V3.2A, is about
11,600 lines of VAX FORTRAN: tab-format source, some 490 PARAMETER
statements, COMMON and EQUIVALENCE, octal constants and edit descriptors,
and direct-access and unformatted files. It is not part of govax, since its
files prohibit commercial use. If you have the kit, it builds with the
commands in its own documentation, with one addition. VAX FORTRAN has no
ITIME, and the file `VMSSUBR.FOR` of the kit, which supplied one, may be
missing; the govax file `testdata/dungeon86/vmssubr.for` serves instead.
The data file `dtext` of the kit is binary, so copy it as fixed-length
records (see [COPY](USERS-GUIDE.md#copy) in the user's manual):

```text
$ COPY "dindx"/HOST DINDX.DAT
$ COPY "dtext"/HOST DTEXT.DAT/BINARY/RECORD_FORMAT=FIXED/RECORD_SIZE=80
$ FORT/NOCHECK/CONT=40 DUNGEON.F,GAME.F,GDT.F,PARSER.F,SUBR.F
$ FORT/NOCHECK/CONT=40 ROOMS.F,VERBS.F,OBJECTS.F,TIMEFNC.F,VMSSUBR.FOR
$ LINK DUNGEON,GAME,GDT,PARSER,SUBR,-
_$ ROOMS,VERBS,OBJECTS,TIMEFNC,VMSSUBR
$ RUN DUNGEON
```

Here the sources and `DPARAM.FOR` were also copied to the default
directory on a volume. Alternatively, the sources, the object modules, and
the image can all be on the host, with the data on a volume, named by the
logical names `DINDX` and `DTEXT`. The SAVE command of the game then
reports that it cannot reach its file, since the files of a running program
must be on volumes ([section 7](#7-differences-from-vax-fortran)).

`/CONT=40` is required, because three statements of the program have more
than 19 continuation lines. Scripted games printed the same lines as a
gfortran build of the same source, some 48,000 lines over 22 games. One
game prints the same bytes in every mode of govax: paging on and off, with
and without the optimizer, and from a volume and from the host.

**Running on VMS.** A program that govax compiled calls FTNRTL, and FTNRTL
is unique to govax: no VMS system has it. The program therefore runs on a
real VAX only if you build FTNRTL there too. Because the compiler generates
MACRO-32, and the sources of FTNRTL are also MACRO-32, the VAX needs no
FORTRAN compiler for either. Follow these steps:

1. Take the `.MAR` files of the program (which `FORTRAN/MACRO` writes),
   the `.MAR` files of FTNRTL, and `ftnrtl.opt` (`SYS$SOURCES:FTNRTL.OPT`)
   to the VAX.
2. On the VAX, assemble the FTNRTL modules as
   [section 6](#6-ftnrtl-the-run-time-library) shows, and link them
   without `/NOSYSLIB`, because the VMS LINK finds LIBRTL and MTHRTL in
   IMAGELIB. Make sure that no logical name `FTNRTL` is defined at that
   point. Otherwise, the VMS LINK takes the logical name for the name of
   the options file.
3. Define the logical name `FTNRTL` to point to the new image.
4. Assemble the program, and link it with an options file (here
   `PROG.OPT`) that holds the line `FTNRTL/SHAREABLE`. The govax LINK
   command finds FTNRTL without help, but the VMS LINK command must be
   told about it.

You build FTNRTL once. For each later program, take its `.MAR` files to
the VAX and repeat step 4, with the logical name defined. Instead of the `.MAR` files of the program, you can take the object
modules that the `FORTRAN` command writes and skip the `MACRO` command.
The govax MACRO assembler writes them in the layout of the VMS MACRO
assembler. Link the program on the VAX rather than copying the image that
govax linked, so that the image records the libraries that the VAX has.
[Running govax programs on
VMS](USERS-GUIDE.md#running-govax-programs-on-vms) in the user's manual
describes the procedure for both compilers.

For a program `PROG`, with the FTNRTL modules already assembled, the
commands on the VAX are the following:

```text
$ LINK/SHAREABLE=FTNRTL FTNRTL/OPTIONS
$ DEFINE FTNRTL DEV:[DIR]FTNRTL.EXE
$ MACRO PROG
$ LINK PROG,PROG/OPTIONS
$ RUN PROG
```

VMS 7.1 did this for every program in the govax `testdata/fortran`
directory, including the programs that use indexed files and the recursive
programs, compiled with and without the optimizer and `/RECURSIVE`, with no
message from its MACRO or LINK. It did the same for DUNGEON, built normally
and with `/RECURSIVE`. In both builds, the log of a game, a save, and a
restore matched the govax log byte for byte. The programs print on VMS what
they print on govax, with these exceptions:

- SECNDS within a second of its argument, and whether the AST of a timer
  arrived before a loop began, which depend on timing;
- the last bits of negative powers from `OTS$` routines and of the MTHRTL
  complex functions;
- when compiled with `/RECURSIVE`, two programs that read what a local
  variable held at an earlier call, or where the stack placed a record,
  which FORTRAN-77 leaves undefined.

`testdata/ftn86/README.md` describes the procedure, and the tests hold the
output to the VMS log.

## 12. Recursive and reentrant routines

The subprograms of VAX FORTRAN V5.0 cannot refer to themselves, directly or
through other routines (section 6.2 of the language manual). Each has one
copy of its variables, which a second call during the first would share.
govax adds what a later DEC FORTRAN added, from the HP Fortran manual
(sections 5.3, 8.5.1.1, 8.5.2.1, and 13.3): a routine that can be active
more than once at a time, with storage of its own for each activation. The
routine can be entered again by calling itself, directly or through other
routines, or by an AST routine or condition handler that calls it while the
main program is in it.

**Declaring a recursive routine.** `RECURSIVE` goes on the FUNCTION or
SUBROUTINE statement, before or after the type of a function:

```fortran
      RECURSIVE INTEGER FUNCTION FACT(N) RESULT(F)
      INTEGER N
      IF (N .LE. 1) THEN
          F = 1
      ELSE
          F = N * FACT(N - 1)
      END IF
      END

      RECURSIVE SUBROUTINE COUNT(N, PATH)
      INTEGER N, I
      CHARACTER*(*) PATH
      COMMON /STATS/ CALLS
      INTEGER CALLS
      CALLS = CALLS + 1
      IF (N .EQ. 0) THEN
          PRINT *, PATH
          RETURN
      END IF
      DO I = 1, 2
          CALL COUNT(N - 1, PATH // CHAR(ICHAR('0') + I))
      END DO
      END
```

With a main program that prints `FACT(10)`, calls `COUNT(3, ' ')`, and
prints `CALLS`:

```text
$ FORTRAN TREE
$ LINK TREE
$ RUN TREE
FACT(10) =     3628800
 111
 112
 121
 122
 211
 212
 221
 222
CALLS =          15
```

Each activation of COUNT has its own N, its own I, and its own copy of the
concatenation that it passes down. CALLS is in COMMON, so there is one
CALLS for all activations. `INTEGER RECURSIVE FUNCTION` is the same as
`RECURSIVE INTEGER FUNCTION`. `/RECURSIVE` on the FORTRAN command makes
every FUNCTION and SUBROUTINE of the compilation recursive, and
`OPTIONS /RECURSIVE` or `/NORECURSIVE` does the same for one unit. A main
program and a BLOCK DATA unit are never recursive.

**Calls and RESULT.** In a recursive routine, its own name, or one of its
ENTRY names, used with an argument list is a call. A CALL of the name of
the subroutine itself is also a call. Without `RESULT`, the name of a
function used without an argument list is its value, as in any function.
`RESULT(F)` after the argument list, as in FACT above, names another
variable for the value, which takes the type that the header gives. The
name of the function is then only a call, and a type statement for it is
an error (`RESULTDECL`). An ENTRY statement can have a `RESULT` of its own.
In a routine that is not recursive, a reference to itself is still
`%FORT-E-RECURSIVE`.

**Storage of each activation.** The storage of a recursive routine is in
its stack frame, new at each call, except for the items in the left column
of this table, which every activation shares:

| Static, one copy for every activation | In the frame, one per activation |
| --- | --- |
| A variable named in SAVE, or every variable after a SAVE with no list | Every other variable and array of the routine |
| A variable with an initial value (DATA, a type statement, a structure's) | A function's value or RESULT variable, unless it goes through a hidden argument |
| A variable in COMMON | The compiler's temporaries, DO counts, descriptors, ENTRY's argument cells, and adjustable arrays' bounds |
| A variable named STATIC | A NAMELIST group's block, when the group has a frame variable |
| An EQUIVALENCE group with any member above | The rest of an EQUIVALENCE group |
| A FORMAT's parsed form, which FTNRTL keeps | |

A variable in the frame has no value at the start of each call, and keeps
none from the previous call. A routine that reads such a variable before
setting it receives whatever the stack held, which can differ between
`/OPTIMIZE` and `/NOOPTIMIZE`. FORTRAN-77 already called that value
undefined, unless the variable was saved, but a static variable kept its
value anyway, and some old programs depend on that. Give such a variable
the SAVE attribute. The storage map shows where each name was placed:

```text
; Storage map for COUNT, a RECURSIVE subroutine
;   N      INTEGER        argument 1  @COUNT.N(AP)
;   PATH   CHARACTER*(*)  argument 2  @COUNT.PATH(AP)
;   I      INTEGER        R7          R7
;   CALLS  INTEGER        STATS+0     COUNT.CALLS
```

The entry point of the routine reserves the frame with one instruction,
`SUBL2 #28,SP ; this activation's own storage`, and a frame variable is a
displacement from FP (`COUNT.$D1(FP)`). Under `/OPTIMIZE`, as here, the
variable of a loop can be in a register. The entry mask saves the value
that the caller had in each register that the routine uses, so each
activation also has its own registers.

**ASTs and handlers.** A recursive routine is reentrant as a whole. An AST
routine or a condition handler can call it while the code that it
interrupted is in the middle of the routine, even in the middle of an
expression or an I/O statement, and neither activation changes the storage
of the other (`testdata/fortran/recurast.for` does this). `AUTOMATIC` alone
is not enough. It places the variables that it names in the frame, but
leaves the temporaries of the compiler static
([section 8](#8-calling-vms-from-fortran)). What the activations share
(SAVE, COMMON) is still shared, so a variable that both use should be
VOLATILE.

**I/O in recursion.** A recursive routine can perform any I/O. A function
called from the list of an I/O statement can itself perform I/O on another
unit or an internal file, to any depth. It cannot perform I/O on the unit
whose statement is in progress, which is `RECIO_OPE` at any depth. A
variable format expression is computed in the frame of the activation that
performs the I/O. An associated variable of a file (`ASSOCIATEVARIABLE=`,
or that of DEFINE FILE) in the frame draws the warning
`%FORT-W-ASSOCFRAME`, since FTNRTL continues to store in the variable until
the file is closed, which can be after the routine has returned. Give the
variable SAVE, or close the file before the routine returns.

**Recursion depth.** A recursion can go as deep as the user stack has room
for (see [The user stack](USERS-GUIDE.md#the-user-stack) in the user's manual):
about 10 MB with paging on, and 2 MB with paging off. Each level takes 24
bytes or more for the call frame, plus the registers that the entry mask
saves and the frame storage of the routine. A routine with a local
`REAL*8 A(100000)` takes 800,000 bytes a level, so 12 levels fit with
paging on, and 2 with paging off. A call beyond the available room, or a
runaway recursion, ends the image with no message and `$STATUS`
`%X1000000C`.

**Cost.** The code of a recursive routine is much like that of a static
routine. Its entry point has the one `SUBL2`, and a descriptor in the frame
is written whole each time a statement uses it, where the descriptor of a
static routine is built at assembly time. A routine with variable format
expressions and a frame reserves R11 for them, and so has one register
fewer. On the test programs of the optimizer (`testdata/opt84`), compiled
with `/RECURSIVE` and in the usual way, the number of instructions executed
differed by at most 0.6%. Some programs executed fewer instructions, since
a value stored in the frame that nothing reads before the routine returns
can be omitted.

**The debugger.** A bare name in a recursive routine refers to the
innermost activation. `SET SCOPE n`, `SET SCOPE/CURRENT n`, and `n\NAME`
reach the activation `n` call levels down, with its variables, arguments,
and registers ([section 10](#10-debugging-a-compiled-program)).

**On VMS.** The MACRO files of recursive routines assemble, link, and run
on VMS 7.1 as they do on govax
([section 11](#11-a-large-program-and-running-on-vms)). Two govax test
programs compiled with `/RECURSIVE` print different output there, because
they read values that FORTRAN-77 leaves undefined.

## 13. Fortran 90

The compiler that compiles VAX FORTRAN also compiles Fortran 90 (ISO/IEC
1539:1991). Fortran 90 joins VAX FORTRAN rather than replacing it. A
Fortran 90 program can call VAX FORTRAN routines, and the other way round.
The DEC extensions work in either language, and an old program compiles as
it always has, to the same MACRO file. A program can use:

- free source form and the Fortran 90 spellings;
- `::` declarations and kinds;
- the control constructs;
- arrays as values: sections, array expressions and assignment,
  constructors, and WHERE;
- internal procedures, interface blocks, keyword, optional, and generic
  arguments, and defined operators;
- derived types;
- the new forms of the I/O statements: nonadvancing records, the new
  specifiers and edit descriptors, and the Fortran 90 NAMELIST;
- allocatable, automatic, and assumed-shape arrays, and array-valued
  functions;
- modules, compiled together or separately;
- pointers;
- the intrinsic procedures of the standard.

The compiler also accepts Fortran 95 (ISO/IEC 1539-1:1997), a small
revision. Its additions (FORALL, PURE and ELEMENTAL procedures, `NULL()`,
default initialization, WHERE inside WHERE, zero-sized arrays, and a few
intrinsics and edit descriptors) are compiled wherever the features of
Fortran 90 are. [Fortran 95](#fortran-95) lists them and where each is
described. The tools of the compiler support all of them:

- `/STANDARD=F90` judges a program by Fortran 90 and its obsolescent
  features;
- `/WARNINGS` reports a host name that a local name hides, and a value
  that is never read;
- listings and cross references are organized by scope;
- `/CHECK=POINTERS` looks for a pointer that is not associated and an
  array that is not allocated ([section 3](#3-the-fortran-command));
- the debugger reads derived types, sections, and pointers
  ([section 10](#10-debugging-a-compiled-program));
- `/OPTIMIZE` steps through assumed-shape arrays and fuses array
  assignments ([section 9](#9-the-optimizer-optimize)).

The behavior of programs compiled here is checked in three ways:

- by programs whose output was worked out by hand from the standard (the
  govax `testdata/fortran90` directory: 128 programs, and 6 programs of
  several files, each run in every mode that the compiler has);
- by gfortran, which builds the same sources and prints the same lines;
- by VMS 7.1, which assembles and links the MACRO files of the compiler and
  the sources of FTNRTL on a real VAX, and runs them.

The largest program, fcalc, the calculator that govax ships, is described
below as an example of a complete Fortran 90 program. A few corners of the
language are not yet supported; the last part of this section lists them.
[Section 7](#7-differences-from-vax-fortran) lists the choices that govax
made where the standard leaves a choice to the processor.

| To learn about | See |
| --- | --- |
| Free form, `/F90`, and the Fortran 90 spellings | [Source form and spellings](#source-form-and-spellings) |
| `::`, attributes, kinds, INTEGER(1), and COMPLEX(16) | [Declarations and kinds](#declarations-and-kinds) |
| The new intrinsic functions and subroutines | [The intrinsic procedures](#the-intrinsic-procedures) |
| Programs that print the same output everywhere | [Portable programs](#portable-programs) |
| Construct names, EXIT, CYCLE, and SELECT CASE | [Control constructs](#control-constructs) |
| Sections, array expressions, constructors, WHERE, and FORALL | [Arrays as values](#arrays-as-values) |
| Internal procedures, interfaces, generic names, and operators | [Procedures and interfaces](#procedures-and-interfaces) |
| TYPE, components, and constructors | [Derived types](#derived-types) |
| Edit descriptors, OPEN specifiers, ADVANCE=, and NAMELIST | [Input and output](#input-and-output) |
| ALLOCATE, and automatic and assumed-shape arrays | [Dynamic arrays](#dynamic-arrays) |
| MODULE, USE, and module files | [Modules](#modules) |
| POINTER, TARGET, and `=>` | [Pointers](#pointers) |
| FORALL, PURE, ELEMENTAL, `NULL()`, and the other additions of Fortran 95 | [Fortran 95](#fortran-95) |
| A complete program in modules | [fcalc: a complete program](#fcalc-a-complete-program) |
| gfortran and a real VMS | [Compatibility with gfortran and VMS](#compatibility-with-gfortran-and-vms) |
| Features that are not yet supported | [Fortran 90 features not yet supported](#fortran-90-features-not-yet-supported) |

### Source form and spellings

**Source form.** A file of type `.F90` is in *free form*, and any other file
is in fixed form ([section 4](#4-source-form-directives-and-include)).
`/SOURCE_FORM=FREE` or `FIXED` sets the form for the files named on the
command, regardless of their types. A file that an `INCLUDE` statement
names always has the form of its own type, so a free-form program can
include an old `.FOR` file, and the other way round. A module of a text
library is in fixed form. A name given without a type is looked for as
`.FOR`, then as `.F90`.

**`/F90`.** A few texts mean one thing to VAX FORTRAN and another to
Fortran 90. `/F90` selects the Fortran 90 reading of them:

- `"..."` is a character constant, where VAX FORTRAN reads `"17` as an
  octal integer.
- `TYPE name` alone starts the definition of a derived type, where VAX
  FORTRAN reads it as an output statement.
- `REAL(Z)` and `AIMAG(Z)` of a `COMPLEX(8)` value are `REAL(8)` values. In
  VAX FORTRAN, `REAL` of a `COMPLEX*16` value is a `REAL*4` value, and
  `AIMAG` accepts only a `COMPLEX*8` value.

Everything else that Fortran 90 adds needs no qualifier, since VAX FORTRAN
gives it no meaning. `/F90` is the default for a free-form source, and
`/NOF90` for a fixed-form source, so an old `.FOR` file means what it always
meant. `OPTIONS /F90` or `OPTIONS /NOF90` before a unit changes the setting
for that unit. From the host shell, `govax fortran --f90`, `--no-f90`, and
`--source-form free|fixed` do the same.

**Free form** (section 3.3 of the standard) gives the columns no meaning:

```fortran
! squares.f90: the squares of 1 to 3
program squares
  implicit none
  integer i
  do i = 1, 3; write (*, 10) i, i*i; end do     ! ; between statements
10 format (1x, "square of", i2, " is", i3)
  if (i == 4 .and. i /= 5) print *, "done, &
                                    &it's ", i
end program squares
```

```text
$ FORTRAN SQUARES
$ LINK SQUARES
$ RUN SQUARES
square of 1 is  1
square of 2 is  4
square of 3 is  9
done, it's            4
```

- A line holds up to 132 characters, and a statement can start anywhere on
  it.
- `!` starts a comment, anywhere outside a character constant. A line that
  is blank, or that holds only a comment, is a comment line, and can stand
  among the continuation lines of a statement.
- `;` separates two statements on one line. A `;` at the end of a line is
  ignored.
- `&` as the last character of a line (before any comment) continues the
  statement on the next line. If that line also starts with `&`, the
  statement continues just after it, so a name, a number, or a character
  constant can be split. Otherwise the statement continues with the first
  character of the line. A character constant split in this way must have
  both `&` characters, and the blanks after the second are part of the
  constant (`"two&` followed by `&  blanks"` is `two  blanks`).
- A statement can have 39 continuation lines, or as many as
  `/CONTINUATIONS=n` specifies.
- A label is the first token of the statement, 1 to 5 digits, followed by a
  blank.
- A blank cannot stand inside a name, a keyword, a constant, or an
  operator, and must stand between two names or keywords: `CALL SUB`, not
  `CALLSUB`. The keywords that the standard writes as two words can have
  their blank or not: `GO TO` or `GOTO`, `END DO` or `ENDDO`, `ELSE IF`,
  `END IF`, `DOUBLE PRECISION`, `BLOCK DATA`, and so on.
- DEC directives are written `!DEC$` at the start of a line (after any
  blanks), where fixed form has `CDEC$`.

The compiler reports a violation of these rules where it occurs:

```text
%FORT-E-BLANKINNAME, a blank may not stand inside a name in free source form
  at line 3 of DUA1:[WORK]BAD.F90;1
    to tal = 1
  -----^
%FORT-E-NEEDBLANK, a blank must separate CALL from SUB in free source form
  at line 4 of DUA1:[WORK]BAD.F90;1
    callsub
  ------^
```

The other messages are these:

- `MISSINGAMP`: a continued character constant without its second `&`;
- `LONEAMP`: a line that holds only an `&`;
- `NOINITIAL`: an `&` that starts a line but continues nothing;
- `CONTNOLINE`: an `&` on the last line of a file;
- `EMPTYSEMI`: a `;` with no statement before it;
- `LABELBLANK` and `ZEROLABEL`;
- `LINETOOLONG`: anything but blanks past column 132, which is a fatal
  error.

One thing that the standard forbids is accepted rather than reported: a
name split by an `&` with no `&` on the next line (`X = AB&` followed by
`C`) is read as `ABC`, since the compiler cannot tell that two names were
meant.

**Fortran 90 spellings**, in either form:

| Written | Means |
| --- | --- |
| `==`, `/=`, `<`, `<=`, `>`, `>=` | `.EQ.`, `.NE.`, `.LT.`, `.LE.`, `.GT.`, `.GE.` |
| `"it's"`, `'say "hi"'`, `"say ""hi"""` | Character constants between either mark (`"` under `/F90`), each doubled inside its own kind; in FORMAT statements too |
| `B'101'`, `O'17'`, `Z'1F'` | Binary, octal, and hexadecimal constants, typeless as DEC's `'17'O` and `'1F'X` are, anywhere a typeless constant may be (the standard has them only in DATA) |
| `END PROGRAM name`, `END SUBROUTINE name`, `END FUNCTION name`, `END BLOCK DATA name` | END, the kind and name optional, but each the unit's own (`ENDKIND`, `ENDNAME`, `ENDNONAME`) |

A program can mix both forms, each file compiled separately and linked
together, as any FORTRAN program of several files is
([section 2](#2-language-summary)).

### Declarations and kinds

**Declarations with `::`** (sections 5.1 and 5.2 of the standard), in
either form. A type statement can list attributes before a `::`, and give
each name a value after `=`:

```fortran
integer, parameter :: n = 4, m = n * 3      ! constants
character*(*), parameter :: title = "tallies"
real, dimension(n), save :: weights = 0.25   ! one value for every element
integer :: counts(n) = 0, total
real, external :: sum4
```

The attributes are these:

- PARAMETER, DIMENSION, SAVE, EXTERNAL, INTRINSIC, and the DEC attributes
  VOLATILE, AUTOMATIC, and STATIC, each of which does what its statement
  does;
- INTENT and OPTIONAL, which state what a routine does with a dummy
  argument, and whether a call can omit it (described below, with internal
  procedures and interface blocks);
- TARGET and POINTER (described below, with pointers);
- ALLOCATABLE (described below, with allocatable arrays).

PUBLIC and PRIVATE belong in a module (`NOTINMODULE`). Each attribute also
has its statement, with or without `::`: `DIMENSION :: Z(3)`,
`SAVE :: TOTAL`, `INTENT(IN) :: A, B`, `OPTIONAL :: Q`, `TARGET :: T(4)`,
and `POINTER :: P`.

A value given with `=` is a constant expression, stored as an assignment
would store it (so `REAL :: X = 'AB'` is `INITTYPE`, where DATA would
accept it). A scalar value fills a whole array, and the value gives the
name the SAVE attribute. The DEC form of values between slashes stays
legal without `::`, and is `SLASHINIT` with it. These are errors: two
attributes that cannot go together (`ATTRPAIR`, `ATTRCONFLICT`), an
attribute given twice (`ATTRTWICE`), and INTENT or OPTIONAL on a name that
is not a dummy argument (`ATTRDUMMY`).

**Kinds** (sections 4.3 and 5.1.1 of the standard). A type can be given a
*kind* in parentheses after its keyword, where VAX FORTRAN writes a length
after a `*`. A kind is a number of bytes, so each kind except `INTEGER(1)`
and `COMPLEX(16)` is a type that VAX FORTRAN already has:

| Written | Is |
| --- | --- |
| `INTEGER(1)` | `INTEGER*1`, a byte integer from -128 to 127 (new: VAX FORTRAN has none) |
| `INTEGER(2)`, `INTEGER(KIND=4)` | `INTEGER*2`, `INTEGER*4` |
| `LOGICAL(1)`, `LOGICAL(2)`, `LOGICAL(4)` | `LOGICAL*1`, `LOGICAL*2`, `LOGICAL*4` |
| `REAL(4)`, `REAL(8)`, `REAL(16)` | `REAL*4`, `REAL*8` (D or G by `/G_FLOATING`), `REAL*16` |
| `COMPLEX(4)`, `COMPLEX(8)` | `COMPLEX*8`, `COMPLEX*16`: a COMPLEX's kind is its parts' |
| `COMPLEX(16)` | `COMPLEX*32`, two H_floating parts (new: VAX FORTRAN has none) |
| `CHARACTER(10)`, `CHARACTER(LEN=10)`, `CHARACTER(10, KIND=1)`, `CHARACTER(KIND=1, LEN=10)` | `CHARACTER*10` |
| `CHARACTER(*)`, `CHARACTER(LEN=*)` | `CHARACTER*(*)` |

A kind is any constant integer expression, so a PARAMETER can name it. A
constant can have a kind after an underscore, as digits or as the name of a
constant:

```fortran
integer, parameter :: dp = 8, short = 2
integer(short) :: small = 30000_short
real(kind=dp) :: y = 1.1_dp        ! read as 1.1D0, not 1.1 widened
logical(2) :: flag = .true._2
character(kind=1, len=*), parameter :: title = 1_'kinded'
real(kind=dp) function area(r)    ! and in IMPLICIT: implicit real(8) (a-h, o-z)
```

A real constant with a kind is read at the precision of that kind, so
`1.1_8` is `1.1D0`. A constant with a `D` or `Q` exponent already has its
type, and cannot have a kind (`KINDEXPONENT`). A kind that the type does
not have is `NOSUCHKIND` (`REAL(3)`), and `DOUBLE PRECISION` and the other
types that name one length accept no kind (`NOKIND`). The DEC lengths
continue to work beside kinds, and a length after the name of an entity
replaces the kind or length of the statement (`REAL(8) :: X*4`).

A `CHARACTER` length of zero (`CHARACTER(LEN=0)`, `CHARACTER*0`, or any
length less than 1) is a string with no characters and no storage.
Assigning to it does nothing, and it prints, concatenates, and compares as
`''`. A `PARAMETER` of length zero takes none of its value. A component of
a derived type can also have length zero, taking no room in the record, and
so can the value of a function, by its FUNCTION statement or by a type
statement, and the names that IMPLICIT `CHARACTER*0` covers. Under `/NOF90`
such a length is still `BADCHARLEN`, as in VAX FORTRAN. A length that is not
constant (`CHARACTER(LEN=N)` with `N` a dummy argument) is described in
[Dynamic arrays](#dynamic-arrays), under "CHARACTER lengths that are not
constant".

**INTEGER(1).** `INTEGER(1)`, which can also be written `INTEGER*1`, is a
signed byte. An operation on two such values is done in a byte (`ADDB3`,
`MULB3`, `CMPB`, ...). Beside a wider integer or a real value, as in any
mixed operation, the byte is converted to the type of the other operand. An
integer constant without a kind is a default `INTEGER`, so `I + 5` is an
`INTEGER` value. The generic functions of `INTEGER(1)` arguments (`ABS`,
`MOD`, `MAX`, `IAND`, `ISHFT`, ...) are computed in `INTEGER*2` and return
an `INTEGER(1)` value. `INT` returns the default integer, and a specific
name (`IIABS`) returns its own type. `BYTE` is still `LOGICAL*1`, as in VAX
FORTRAN, and a `LOGICAL*1` value in arithmetic is still an `INTEGER*2`
value. List-directed output writes an `INTEGER(1)` value as `I5`, as it
writes a `BYTE` value.

**COMPLEX(16).** `COMPLEX(16)`, which can also be written `COMPLEX*32`, is
a complex value of two `REAL(16)` parts, H_floating, 32 bytes long.

- Its sums, differences, products, negations, comparisons (`==`, `/=`),
  and conversions to and from the other numeric types are generated in line
  with the H instructions. Its quotient calls the FTNRTL routine
  `FTN$DIVCH`, which applies the formula of the language manual an
  instruction at a time. A constant expression is folded in the same way,
  so it has the value that the code would compute.
- A complex constant is `COMPLEX(16)` if a part has the kind 16, as in
  `(1.0_16, 0.0)`. A part written `1.0Q0` still produces a `COMPLEX*16`
  value, as in VAX FORTRAN, and so does a `REAL(16)` value beside a
  `COMPLEX(4)` or `COMPLEX(8)` value in an operation, where the standard
  would give `COMPLEX(16)`. To obtain `COMPLEX(16)`, write
  `CMPLX(X, KIND=16)`.
- Of the intrinsic functions, `INT`, `REAL` (whose result is a `REAL(16)`
  value, the real part, as the standard specifies), `DBLE`, `QEXT`, `CMPLX`
  (with `KIND=16` to create a `COMPLEX(16)` value), `DCMPLX`, `AIMAG`, and
  `CONJG` accept a `COMPLEX(16)` value. So do `ABS`, `SQRT`, `EXP`, `LOG`,
  `SIN`, and `COS`, which call the FTNRTL routines `FTN$CHABS` to
  `FTN$CHCOS`. These routines are built on the MTHRTL H_floating routines,
  since MTHRTL has no H_floating complex routines.
- A power `Z**N`, with `N` a constant from 1 to 8, is generated in line as
  the products of the squares of `Z`. Any other `INTEGER` power calls
  `FTN$CHPOWJ`, which multiplies in the same way, so the two methods give
  the same value. A power with a `COMPLEX` (or `REAL`) exponent calls
  `FTN$CHPOW`, which computes `EXP(Y * LOG(Z))`.
- `MERGE`, `SUM`, `PRODUCT`, `DOT_PRODUCT`, and `MATMUL` also accept
  `COMPLEX(16)` values.
- In I/O lists of every kind, a `COMPLEX(16)` value works as the other
  complex types do. In a format, each part takes an edit descriptor of its
  own (`'(2F10.4)'`). In list-directed output, each part is written as
  `1PG42.33E4` without its blanks. The result is a field of up to 86 bytes,
  which a record of its own holds whole, although that is longer than the
  usual 81 bytes; VMS FORTRAN had no `COMPLEX*32`, so this is a govax
  choice. A `COMPLEX(16)` value can be in a NAMELIST group, and unformatted
  I/O transfers its 32 bytes.

Every generic intrinsic function that accepts a `COMPLEX` value accepts a
`COMPLEX(16)` value. A specific name of another complex type, such as
`CSIN` or `DREAL`, given a `COMPLEX(16)` value is `%FORT-E-BADARG`, as any
other wrong type is.

### The intrinsic procedures

**Kind and inquiry functions** (sections 13.7.1 and 13.13 of the
standard). `KIND(X)` returns the kind of the type of `X`.
`SELECTED_INT_KIND(R)` and `SELECTED_REAL_KIND(P, R)` return the kind of
least range or precision that holds `R` decimal digits of range and `P` of
precision. If there is no such kind, they return -1 (no such precision), -2
(no such range), or -3 (neither). With arguments that are not constant,
they are computed when the program runs. The inquiries of the numeric model
ask about a type, never a value: `HUGE`, `TINY`, `EPSILON`, `DIGITS`,
`PRECISION`, `RANGE`, `RADIX`, `MINEXPONENT`, `MAXEXPONENT`, and
`BIT_SIZE`. Each is answered at compile time, so it can give a kind in a
declaration, or give a PARAMETER its value. The answers are those of the
VAX formats, not of the IEEE formats:

| Kind | `DIGITS` | `MINEXPONENT`, `MAXEXPONENT` | `HUGE` | `TINY` | `EPSILON` | `PRECISION` | `RANGE` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `INTEGER(1)` | 7 | | 127 | | | | 2 |
| `INTEGER(2)` | 15 | | 32767 | | | | 4 |
| `INTEGER(4)` | 31 | | 2147483647 | | | | 9 |
| `REAL(4)`, F | 24 | -127, 127 | 1.70141173E38 | 2.93873588E-39 | 1.19209290E-7 | 6 | 38 |
| `REAL(8)`, D | 56 | -127, 127 | 1.70141183E38 | 2.93873588E-39 | 2.77555756E-17 | 16 | 38 |
| `REAL(8)`, G | 53 | -1023, 1023 | 8.98846567E307 | 5.56268465E-309 | 2.22044605E-16 | 15 | 307 |
| `REAL(16)`, H | 113 | -16383, 16383 | 5.94865748E4931 | 8.40525786E-4933 | 1.92592994E-34 | 33 | 4931 |

`RADIX` is 2, and `BIT_SIZE` is 8, 16, or 32, of the kind of the argument.
An integer or logical constant without a kind is of the default kind, so
`KIND(0)` is 2 under `/NOI4`. The range of D_floating is that of
F_floating, so without `/G_FLOATING`, a request for more than 38 digits of
range is kind 16, H_floating. The common `SELECTED_REAL_KIND(15, 307)`,
which means "double precision" on an IEEE machine, is therefore `REAL(16)`
here, which is correct but slower. Compile such a program with
`/G_FLOATING`, where it is `REAL(8)`.

`INT`, `NINT`, `REAL`, `CMPLX`, `AINT`, `ANINT`, and the new `LOGICAL`
accept a `KIND`, the kind of their result: `INT(X, KIND=2)`, `REAL(N, 8)`,
`CMPLX(X, Y, KIND=8)`, `LOGICAL(L, 1)`. These functions, and the kind and
inquiry functions, also accept their arguments by keyword, by the names in
the standard: `SELECTED_REAL_KIND(R=40)`, `INT(A=X, KIND=1)`. An argument
without a keyword cannot follow an argument with one (`KEYWORDORDER`). An
unknown keyword is `KEYWORDNAME`, a keyword given twice is `KEYWORDTWICE`,
and an omitted required argument is `MISSINGARG`. Every other intrinsic
function also accepts keywords, by the names in the standard
(`IAND(I=5, J=3)`, `INDEX(STRING=S, SUBSTRING='A')`), and the procedures of
a program accept them through an explicit interface. Under `/NOF90`, these
new names are functions of the program, as in VAX FORTRAN, unless an
`INTRINSIC` statement names them.

**Character functions** (section 13.13 of the standard):

- `LEN_TRIM(S)` returns the length of `S` without its trailing blanks, and
  `TRIM(S)` returns `S` without them. The value of `TRIM` has a length that
  is known only when the program runs. It can be assigned, concatenated,
  printed, compared, or passed to a `CHARACTER*(*)` dummy argument.
- `ADJUSTL(S)` and `ADJUSTR(S)` move the leading blanks of `S` to its end,
  or its trailing blanks to its start.
- `REPEAT(S, N)` is `N` copies of `S`, one after another. An `N` below 0, or
  a value longer than 65,535 characters, is `%FOR-F-BADREPEAT`.
- `SCAN(S, SET)` returns the position in `S` of the first character that is
  in `SET`, `VERIFY(S, SET)` returns the position of the first character
  that is not in it, and `INDEX(S, T)` returns the position where `T` first
  starts. Each accepts `BACK=` to search from the end instead, and returns
  0 if there is no such position.

With constant arguments, these functions are computed at compile time, so
they can give a `PARAMETER` its value. `LEN_TRIM`, `TRIM`, and `SCAN` and
`VERIFY` of one constant character are a few instructions generated in
line, and the rest call FTNRTL. All except `TRIM` and `REPEAT` work on
arrays an element at a time. `ACHAR` and `IACHAR` are `CHAR` and `ICHAR`,
since the characters of the VAX are ASCII.

**Numeric functions** (section 13.13 of the standard). `CEILING(A)` is the
least integer not less than a `REAL` value `A`, and `FLOOR(A)` is the
greatest integer not greater than it. They are of the default `INTEGER`
kind, or, with the Fortran 95 `KIND=` argument, of that kind
(`CEILING(X, KIND=2)` is an `INTEGER*2` value; this also works under
`/NOF90`). They are generated in line: a truncation, then 1 added or
subtracted when the truncation moved the value the wrong way.
`MODULO(A, P)` is `A - FLOOR(A/P)*P`, the remainder with the sign of `P`,
where the remainder of `MOD` has the sign of `A`: `MODULO(-8, 5)` is 2,
and `MOD(-8, 5)` is -3. It is the remainder of `MOD` with `P` added when
the signs differ. It is generated in line for `INTEGER` values, and calls
the MTHRTL routine `MTH$AMOD`, or its equivalent for the kind, for `REAL`
values. A `P` of 0 divides by zero, as it does with `MOD`. With constant
arguments, all three functions are computed at compile time, in a
`PARAMETER` too. This includes `REAL` arguments, since VAX FORTRAN allows
`NINT` there, though the initialization expressions of the standard
accept only `INTEGER` arguments. All three functions work on arrays.

**Model functions** (section 13.7.1 of the standard). Each VAX format is
exactly the standard model of a real number, `0.1f × 2**e`, with the hidden
bit as the first digit of the model. So `EXPONENT(X)` (the exponent, of the
default `INTEGER` kind, and 0 for 0), `FRACTION(X)`, `SCALE(X, I)`,
`SET_EXPONENT(X, I)`, `SPACING(X)`, `RRSPACING(X)`, and `NEAREST(X, S)` are
exact changes to the fields of a value. `EXPONENT` and `FRACTION` are
generated in line, and the others call the FTNRTL routine for the format of
`X`, `FTN$SCALE_F` to `FTN$NEAREST_H`. A `REAL(8)` value is D_floating (56
digits, with the range of F_floating), or, under `/G_FLOATING`, G_floating
(53 digits, with exponents from -1023 to 1023), so `SPACING(3D0)` is
2\*\*-54 or 2\*\*-51. `TINY` is the least value, since the VAX has no
denormalized numbers: `NEAREST(0.0, 1.0)` is `TINY(1.0)`, `SPACING(0.0)` is
`TINY(1.0)`, and `NEAREST(TINY(1.0), -1.0)` is 0. A `SCALE` or
`SET_EXPONENT` below the range is 0. A result past the range, or
`NEAREST(HUGE(X), 1.0)`, is a floating overflow, `SS$_FLTOVF_F`, which a
handler sees as it would see one from any instruction. With constant
arguments, all seven functions are computed at compile time.

**TRANSFER** (section 13.13.108 of the standard). `TRANSFER(SOURCE, MOLD)`
is the bytes of `SOURCE`, as memory holds them, taken as a value of the
type of `MOLD`. The result is a scalar if `MOLD` is a scalar. Otherwise it
is an array of rank one, with as few elements as hold all of `SOURCE`, or
with `SIZE=` elements. Only the type and rank of `MOLD` matter, never its
value. Where the result is longer than `SOURCE`, the rest of it (which the
standard leaves undefined) is zero. The bytes are those of the VAX, so
`TRANSFER(1.0, 0)` is 16512 (^X4080, the F_floating value 1.0),
`TRANSFER('ABCD', 0)` is ^X44434241, and `TRANSFER(1.0D0, (/ 0 /))` is
`(/ 16512, 0 /)`. The bytes are moved as bytes, never as the floating type
of `MOLD`. So bits that form a reserved operand pass through `TRANSFER`,
and through an assignment of its result to a `REAL` variable, without a
fault; a later computation with them faults, as on any VAX. With constant
arguments, `TRANSFER` is computed at compile time, so it can give a
`PARAMETER` its value. Otherwise the bytes are moved by MOVC3, or by the
LIBRTL routine `OTS$MOVE5` when a length is known only when the program
runs or is longer than 65,535 bytes. A `MOLD` of `CHARACTER` length zero,
or of a length known only when the program runs, is not yet supported.

**The clock and random numbers** (sections 13.13.27, 13.13.83, 13.13.84,
and 13.13.105 of the standard). Four intrinsic subroutines are available
under `/F90`. Each argument is optional except the argument of
`RANDOM_NUMBER`, and each subroutine accepts keywords.

`CALL DATE_AND_TIME(DATE, TIME, ZONE, VALUES)` returns the following. Each
character value is stored as an assignment would store it (truncated, or
padded with blanks):

- `DATE`: the local date as `CCYYMMDD`;
- `TIME`: the time as `hhmmss.sss`;
- `ZONE`: the difference from UTC as `+hhmm` or `-hhmm`;
- `VALUES`: eight integers, which are the year, month, day, difference in
  minutes, hour, minute, second, and millisecond. The VAX clock counts
  hundredths of a second, so the milliseconds are a multiple of 10.

The difference comes from the logical name `SYS$TIMEZONE_DIFFERENTIAL`.
govax defines this name in the system table at startup, from the time zone
of the host, as signed seconds east of UTC, as VMS writes it (`-18000` for
five hours west). A process can define its own. If the value is not a
number, `ZONE` is blanks, and `VALUES(4)` is `-HUGE(0)`.

`CALL SYSTEM_CLOCK(COUNT, COUNT_RATE, COUNT_MAX)` counts the hundredths of
a second of the system time. The rate is 100, the maximum is `HUGE` of the
kind of the arguments, and the count is the hundredths modulo the maximum
plus 1. With the quantum clock (`vax.hardware.clock` false), the system
time is the emulated time, so the counts follow the instructions executed.

`CALL RANDOM_NUMBER(HARVEST)` returns a number from 0 up to, but not
including, 1 in a `REAL` value of any kind, or in each element of an array
of such values, in array element order. The number is drawn by the MTHRTL
routine `MTH$RANDOM` (the generator that `RAN` uses) on a seed that FTNRTL
keeps, so a seed gives the same sequence on every host.
`vax.runtime.random` makes the sequence unpredictable, as it does for
`RAN`. A `REAL` value uses the 24 bits of one draw. A `REAL(8)` value
combines three draws, and a `REAL(16)` value five, truncated to the digits
of the format, so no number rounds up to 1. `CALL RANDOM_SEED(SIZE=N)`
returns the size of the seed, which is 1 integer (2 for `INTEGER*2`: the
two words of the seed, low word first). `PUT=` sets the seed from an array,
and `GET=` copies it to one. `CALL RANDOM_SEED()` resets it to the seed that
every image starts with, 1234567. The standard allows at most one argument.

By the standard, the integer arguments of all four subroutines are of the
default kind. govax accepts `INTEGER*2` or `INTEGER*4`, all of one length
in a call. The FTNRTL routines are `FTN$DATE_AND_TIME`,
`FTN$SYSTEM_CLOCK`, and `FTN$RANDOM_SEED` (each with a `_W` form for
`INTEGER*2`), and `FTN$RANDOM_F` to `FTN$RANDOM_H`.

`CALL CPU_TIME(TIME)` (section 13.14.33 of the Fortran 95 standard; a fifth
subroutine under `/F90`) returns the CPU time of the process in seconds, in
a `REAL` scalar of any kind. The value is the VMS JPI$\_CPUTIM, which counts
in steps of 10 ms from the start of the process, not of the image, so only
the difference between two calls is meaningful, as the standard says. The
FTNRTL routines are `FTN$CPU_TIME_F` to `FTN$CPU_TIME_H`, according to the
format of `TIME`.

A substring whose upper bound is below its lower bound, `S(I:I-1)`, has no
characters, regardless of its bounds, and `/CHECK=BOUNDS` checks the bounds
of a substring only when the substring is not empty. Under `/NOF90`, such a
substring is an error when its bounds are constants, as in VAX FORTRAN. A
constant can also have a substring, of a named constant or of an element of
an array constant (`C(2:4)`, `MONTHS(M)(1:3)`). With constant bounds, such
a substring is itself a constant, usable where a constant is. It is never a
variable, so it cannot be assigned, or given to an `INTENT(OUT)` dummy
argument. Under `/NOF90`, a constant cannot have a substring, as in VAX
FORTRAN.

### Portable programs

A program that names its kinds by what it needs, rather than by a size,
prints the same output on govax and on an IEEE machine. Give each unit its
kinds as PARAMETER constants, put the kind on every constant, and specify
`KIND=` on every conversion:

```fortran
integer, parameter :: wp = selected_real_kind(p=12)   ! REAL(8) here and on IEEE
integer, parameter :: ik = selected_int_kind(9)
real(wp) :: pi
integer(ik) :: n
pi = 4 * atan(1.0_wp)
n = nint(pi * 1.0e8_wp, kind=ik)
```

Ask only for precision, as here, unless the program needs a range. A range
above 38 is `REAL(16)` without `/G_FLOATING` (see
[The intrinsic procedures](#the-intrinsic-procedures)).
`testdata/fortran90/precise.f90` is such a program, with Newton's method,
Simpson's rule, and complex roots. It prints the same lines under
gfortran.

### Control constructs

**Control constructs** (section 8.1 of the standard): construct names, DO
with no loop control, EXIT and CYCLE, and SELECT CASE, in either source
form and under either `/F90` setting.

*Construct names.* A DO loop, a block IF, or a SELECT CASE construct can
be named, with a name and a colon before its first statement, and the same
name after its END (`END DO OUTER`, `END IF TEST`, `END SELECT PICK`). ELSE
IF, ELSE, and CASE can repeat the name after their own text
(`ELSE IF (X > 0) THEN TEST`, `CASE (1) PICK`, `CASE DEFAULT PICK`). A
construct named at its start must be named at its end (`MISSINGNAME`), and
no statement in it can give another name (`WRONGNAME`). A name can name
only one construct in a unit (`DUPCONSTRUCT`), and nothing else there: not
a variable, a constant, a procedure, a statement function, a namelist
group, or the unit (`NAMECLASH`). A COMMON block can share the name. A
named DO with a label must end at an END DO that names it (`NAMEDEND`). The
cross reference lists construct names with the lines that name them.

*DO with no loop control*, `DO` alone or `DO 10`, runs until something
leaves it: EXIT, a GO TO out of it, RETURN, or STOP. *EXIT* leaves a loop,
and continues after its END DO. *CYCLE* continues with the next iteration:
for a counted DO, the variable is incremented and the count tested; for a
DO WHILE, the condition is tested; for a DO with no control, the first
statement runs. Each statement belongs to the innermost loop around it, or
to the loop that it names, which can be any enclosing loop. `EXIT OUTER`
also leaves every loop inside OUTER, and `CYCLE OUTER` abandons them. The
variable of a loop keeps the value that it had when EXIT left the loop. In
a DO that ends at a labeled statement other than END DO, CYCLE skips that
statement, as the standard specifies. `IF (X < 0) EXIT` and
`IF (X < 0) CYCLE` are each a single branch. These are errors: EXIT or
CYCLE outside every loop (`NOTINLOOP`); a name that is not the name of an
enclosing loop (`NOLOOPNAME`, or `NOTALOOP` if it names an IF or SELECT
CASE construct); and EXIT or CYCLE as the terminal statement of a labeled
DO (`DOTERM`).

```fortran
outer: do i = 1, n
   do j = 1, m
      if (a(i, j) < 0) cycle outer          ! the next I
      if (a(i, j) == target) exit outer     ! I and J say where
   end do
end do outer

do                                          ! read until the input ends
   read (*, '(a)', iostat=ios) line
   if (ios /= 0) exit
   ...
end do
```

*SELECT CASE* chooses one block by the value of an INTEGER, CHARACTER, or
LOGICAL expression, which is computed once:

```fortran
select case (ch)
case ('a', 'e', 'i', 'o', 'u')
   vowels = vowels + 1
case ('b':'d', 'f':'h', 'j':'n', 'p':'t', 'v':'z')
   consonants = consonants + 1
case (' ')
   blanks = blanks + 1
case default
   others = others + 1
end select
```

Each CASE lists values and ranges: `v`, `low:high`, `low:` (every value
from low up), and `:high`. A value is a constant expression of the type of
the selector. A CHARACTER value can be of any length, and is compared as a
CHARACTER relation compares (the shorter value padded with blanks, in ASCII
order). An INTEGER value can be of any kind, and is compared by value. A
LOGICAL selector is chosen by `.TRUE.` and `.FALSE.` alone. `CASE DEFAULT`,
which can stand anywhere among the CASE statements, accepts every value
that no other CASE accepts. With no match and no DEFAULT, nothing runs, and
the program continues after END SELECT. A GO TO can jump to a labeled END
SELECT from inside its construct, but never into the construct from outside
(`INTOBLOCK`), and a CASE statement cannot be a target.

The compiler checks what the standard requires:

- a selector of another type (`CASEEXPR`);
- a value that is not a constant expression (`CASEVALUE`), or that is of
  another type (`CASETYPE`);
- a range of LOGICAL values (`CASERANGE`);
- a second DEFAULT (`TWODEFAULT`);
- a statement between SELECT CASE and the first CASE (`CASEFIRST`);
- a CASE outside any SELECT CASE (`NOSELECT`);
- a construct with no END SELECT (`NOENDSELECT`);
- above all, two ranges that one value could match (`CASEOVERLAP`).

A range that can never match, because it is empty or outside the range of
the kind of the selector, draws a warning (`CASENEVER`). A `BYTE`
(`LOGICAL*1`) selector is LOGICAL, as the standard specifies, so a number
cannot select it (`CASEBYTE`); declare the selector `INTEGER(1)` instead.

```text
%FORT-E-CASEOVERLAP, this case value overlaps one at line 5: a value of the SELECT CASE expression would match both
  at line 7 of DUA1:[WORK]BAD.F90;1
    case (5, 20)
  --------^
%FORT-W-CASENEVER, this case value can never match, since its low end is above its high end
  at line 9 of DUA1:[WORK]BAD.F90;1
    case (9:1)
  --------^
%FORT-E-NOLOOPNAME, this EXIT statement names INNER, but it isn't in a DO loop of that name
  at line 13 of DUA1:[WORK]BAD.F90;1
       if (i == 2) exit inner
  ----------------------^
```

The code generated for the construct depends on its values. Only its speed
depends on them, since no two ranges overlap. A LOGICAL construct is one
branch. An INTEGER construct is a `CASEL` table when it has at least four
tests (a test for each value, and two for each range with both ends),
packed densely enough (no more slots than four times the tests). It is a
binary search when it has eight tests or more, and otherwise a chain of
comparisons in the order in which the cases are written, so put the most
common case first. A CHARACTER construct is a chain, or a binary search
from eight tests. Under `/DEBUG`, the dispatch is the code of the SELECT
CASE line; a CASE line has none.

*Jumps to END IF.* As Fortran 90 allows, a GO TO can jump to an END IF from
any block of its IF construct, and from outside the construct. VAX FORTRAN
allowed a jump only from the last block. The rule also holds under
`/NOF90`: it accepts programs that were refused, and changes none that
compiled.

### Arrays as values

**Arrays as values** (sections 6.2, 7.1.4, 7.5.1.5, and 7.5.3 of the
standard). A whole array, or a *section* of one, can stand in an expression
or an assignment wherever a scalar can, and the operation applies to each
element:

```fortran
program curve
  implicit none
  integer, parameter :: n = 6
  real :: score(n) = (/ 72.0, 85.0, 52.0, 91.0, 49.0, 77.0 /)
  real :: curved(n)
  integer :: best(1)

  curved = min(score * 1.1, 100.0)
  where (curved < 60.0) curved = 60.0
  best = maxloc(score)
  print '(1x, a, 6f6.1)', 'curved: ', curved
  print '(1x, a, f6.2, a, i2)', 'mean:', sum(score) / n, ', best is number', best(1)
  print '(1x, a, i2)', 'above 70:', count(score > 70.0)
  print '(1x, a, 3f6.1)', 'every other, backward:', score(n:1:-2)
  score(2:n) = score(1:n-1)
  print '(1x, a, 6f6.1)', 'shifted:', score
end program curve
```

```text
$ RUN CURVE
curved:   79.2  93.5  60.0 100.0  60.0  84.7
mean: 71.00, best is number 4
above 70: 4
every other, backward:  77.0  91.0  85.0
shifted:  72.0  72.0  85.0  52.0  91.0  49.0
```

- *Sections*: A subscript can be a triplet, `low:high:stride`, with any
  part omitted (`A(:, J)` is column J, `A(N:1:-1)` is A backward, and
  `A(1:N:2)` is every other element). It can also be a *vector subscript*,
  an INTEGER array whose values are the subscripts (`A(IV)`,
  `A(2, (/ 1, 5, 3 /))`). A section of a CHARACTER array can end in a
  substring, `C(:)(2:4)`. Only the subscripts that a section uses need be
  within the bounds of the array.
- *Expressions and assignment*: Two arrays in one operation must have the
  same shape (the number of dimensions and the extent of each). The shapes
  are checked at compile time where the extents are constants
  (`NOTCONFORM`). A scalar goes with any array, as if it were an array of
  the shape of the other operand. A comparison of arrays is a LOGICAL
  array. An assignment to an array takes the right side element by element,
  and a scalar right side is assigned to every element. The right side acts
  as if it were computed whole before any element changes, so
  `score(2:n) = score(1:n-1)` shifts the array, as above. The compiler
  achieves this by running the loop in the right direction (here,
  backward). Where no direction works, it first computes the right side
  into a temporary array of whatever size the statement needs
  (`A(1:N) = A(N:1:-1)` with N a variable). A temporary of up to 64 KB is
  on the user stack, and is released at the end of the statement. A larger
  temporary comes from the heap (`LIB$GET_VM`, through the FTNRTL routine
  `FTN$GET_TEMP`), and is released in the same way. A vector subscript in
  the target that reads the array of the target itself (`IV(IV) = 0`) is
  copied first, as the standard requires. A whole array, a section, or an
  array expression can also be an actual argument (see
  [Dynamic arrays](#dynamic-arrays)).
- *Constructors and constants*: `(/ 1, 2, 3 /)` and
  `(/ (I * I, I = 1, N) /)` are arrays of rank one. Their values must all
  be of one type and length (`CONSTRUCTTYPE`, `CONSTRUCTLEN`). A CHARACTER
  constructor whose first value has a length known only when the program
  runs (the length of a variable, an array, or a concatenation of them) has
  that length, and each later value is converted to that length as an
  assignment would convert it. A constructor whose size is known only when
  the program runs is counted, then built, wherever it stands. A PARAMETER
  can be an array (`INTEGER, PARAMETER :: P(3) = (/ 2, 3, 5 /)`), of rank 2
  or more by `RESHAPE` (`RESHAPE((/ 1, 2, 3, 4 /), (/ 2, 2 /))`), and an
  initial value given with `=` can be an array of the shape of the
  variable. A vector subscript with a repeated value cannot be assigned
  to; if the subscript is a constant, the assignment is `MANYONE`.
- *Zero-sized arrays*: Under `/F90`, a dimension declared with its upper
  bound below its lower bound, as in `REAL A(0)` or `B(5:1)`, is empty
  (section 5.1.2.4.1 of the standard), and so is its array:
  - SIZE is 0, and LBOUND and UBOUND of the empty dimension are 1 and 0.
    The compiler keeps the dimension as `(1:0)`, as its storage map and
    module files show.
  - The array takes no storage in `$LOCAL`, COMMON, or a record.
  - An assignment, output list, or implied DO over it does nothing, and no
    subscript is within its bounds.
  - It can be a PARAMETER or a component, or have an initial value.

  Without `/F90`, such a dimension is the VAX FORTRAN error
  `%FORT-E-BOUNDORDER`. An automatic, adjustable, or allocatable array can
  have no elements under either setting.
- *Intrinsic functions*: Every elemental function (all those of
  FORTRAN-77, such as `SQRT(A)`, `MAX(A, 0.0)`, and `ABS(A - B)`, and also
  `MERGE(T, F, MASK)`) accepts arrays, and computes each element in turn.

  SUM, PRODUCT, MAXVAL, MINVAL, ALL, ANY, and COUNT reduce an array, with
  `MASK=` and `DIM=`. A `DIM=` known only at run time, on an array of rank
  2 or more, chooses among the dimensions at run time, and under
  `/CHECK=BOUNDS` a `DIM=` out of range is `%FOR-F-NOTCONFOR`. The SUM of
  an empty array is 0, its PRODUCT is 1, its MAXVAL is the most negative
  number, and its MINVAL is the most positive number.

  MAXLOC and MINLOC return the subscripts of the first extreme value, each
  counted from 1, or zeros if there is none. With the Fortran 95 `DIM=`
  (also under `/NOF90`), each is a reduction along that dimension, of rank
  one less than the array. `MAXLOC(M, DIM=1)` of `M(2, 3)` is three values,
  the row of the greatest value in each column (a scalar, for an array of
  rank 1). A `DIM=` known only at run time chooses among the dimensions
  then. Without a keyword, a second argument that is `LOGICAL` is the
  `MASK`, as in Fortran 90 (`MAXLOC(M, M < 8)`).

  DOT_PRODUCT, MATMUL (matrix by matrix, vector by matrix, and matrix by
  vector), and TRANSPOSE are generated in line. SIZE, SHAPE, LBOUND, and
  UBOUND accept any array. The transformational functions SPREAD, CSHIFT,
  EOSHIFT (with `BOUNDARY=`, or by default 0, `.FALSE.`, or blanks), PACK
  (with `VECTOR=`, and with a scalar `MASK`), UNPACK, and RESHAPE (of any
  values, with `PAD=` and `ORDER=`) are computed into a temporary before
  the loops of the statement, of a size known only at run time if
  necessary:

  ```fortran
  program shifts
    integer :: v(5) = (/ 1, 2, 3, 4, 5 /), n
    n = 2
    print '(1x, 5i3)', cshift(v, n), eoshift(v, -n, 9)
    print '(1x, 5i3)', pack(v, mod(v, 2) == 1), spread(v(1:2), 1, n)
  end program shifts
  ```

  prints

  ```text
    3  4  5  1  2
    9  9  1  2  3
    1  3  5  1  1
    2  2
  ```

  SHIFT and BOUNDARY can be arrays of rank one less than ARRAY, one value
  for each line. The `DIM=` argument of SPREAD, CSHIFT, and EOSHIFT must be
  a constant, as must the `ORDER=` argument of RESHAPE (otherwise the
  compiler reports `NOTIMPL`). The SHAPE argument of RESHAPE must have a
  size known at compile time (`BADRESHAPE`). Under `/NOF90`, these names
  are functions of the program unless an INTRINSIC statement names them.
- *WHERE*: `WHERE (mask) A = expr` assigns only the elements where the mask
  is true. So does a construct of WHERE, assignments, an optional
  ELSEWHERE and its assignments, and END WHERE; after ELSEWHERE, the
  elements where the mask is false are assigned. The mask is computed once,
  at the WHERE, and nothing is computed for an element that is not
  assigned. Only assignments of the shape of the mask, and WHERE
  statements, can stand inside (`WHEREBODY`, `WHERETARGET`). The Fortran 95
  forms (also under `/NOF90`) are these:
  - a WHERE statement or construct inside the block of a WHERE or
    ELSEWHERE;
  - any number of `ELSEWHERE (mask)` blocks before the plain ELSEWHERE
    (`ELSEWHEREORDER` after it);
  - a construct name, `NAME: WHERE (mask)`, which ELSEWHERE can repeat and
    END WHERE must repeat.

  Each statement is executed in turn where its control mask holds: where
  the mask of each block around it is true, and every mask before its
  block in the same construct is false. Each mask is computed once, when
  its statement is reached (for a masked ELSEWHERE, after the block before
  it has run), and only where its own control mask holds. So a nested mask
  can divide by what the outer mask tested:

  ```fortran
  where (x /= 0.0)
    where (1.0 / x > 0.4) y = 1.0 / x     ! 1/X only where X isn't 0
  elsewhere (x < -1.0)
    y = -1.0
  elsewhere
    y = 0.0
  end where
  ```
- *FORALL* (section 7.5.4 of the Fortran 95 standard; also under
  `/NOF90`): `FORALL (I = 1:N, J = 1:N, mask) target = expr` assigns the
  target for every tuple of index values for which the mask, if there is
  one, is true. Each index range is `lower:upper` or `lower:upper:stride`,
  and a stride is never zero (`FORALLSTRIDE`). FORALL keeps the rule of an
  array assignment: every bound and stride is computed first, then the mask
  for every tuple, then every value, and only then is anything stored. So
  `FORALL (I = 2:N) V(I) = V(I-1)` shifts V by one place.

  The indexes belong to the statement. They are scalar INTEGER names
  (`FORALLINDEX`, `FORALLTWICE`) that leave the variables of the unit with
  those names unchanged. A bound or stride cannot use an index
  (`FORALLBOUND`), and the assignment cannot change one (`FORALLSET`). The
  mask is a scalar LOGICAL value (`FORALLMASK`), and a function referenced
  anywhere in the statement must be declared PURE (`FORALLPURE`). The
  target can be an array at each tuple (`FORALL (I = 1:N) A(I,:) = B(:,I)`).

  Where nothing that the value or the mask reads can be what another tuple
  writes (or only the very element that the target names), the tuples are
  executed one after another, as nested DO loops. Otherwise the mask and
  the values first go into temporaries of the shape of the index set. The
  statement can be a pointer assignment (`FORALL (I = 1:N) R(I)%P => T(I)`,
  or `=> NULL()`) or a defined assignment by a PURE subroutine. For every
  kind of statement, every value and the subscripts of every target are
  computed for all tuples before anything is stored, as for an assignment.
  `FORALL (I = 1:3) R(I+1)%P => R(I)%P` gives each pointer the target that
  its neighbor had, and `FORALL (I = 1:5) IV(IV(I)) = 10*I` finds every
  target from IV as it was.

  The FORALL construct, `FORALL (header)` ... `END FORALL`, optionally
  named as a DO is, executes its statements one after another, each for
  every tuple before the next statement begins. The statements can be
  assignments, pointer assignments, WHERE statements and constructs, and
  nested FORALL statements and constructs (`FORALLBODY` for anything else;
  `NOFORALL`, `NOENDFORALL`). A nested FORALL adds indexes of its own,
  which cannot repeat an outer index (`FORALLOUTER`). Its bounds and mask
  can use the outer indexes, so `FORALL (J = 1:I)` inside
  `FORALL (I = 1:N)` walks a triangle. The header is computed once. A mask
  that a later statement of the construct can change is first computed for
  the whole index set into a temporary, so in

  ```fortran
  forall (i = 1:n, a(i) > 0)
    a(i) = -a(i)
    b(i) = a(i)                ! where A(I) was positive, not where it is now
  end forall
  ```

  B is set where A was positive when the FORALL began. The bounds of a
  nested FORALL are computed when it is reached, for each outer tuple, and
  kept, even if its statements change what the bounds read. A WHERE in a
  FORALL executes each of its assignments for every tuple before the next
  assignment. A jump into the construct is `INTOBLOCK`. One form is not yet
  supported (`NOTIMPL`): a WHERE of more than one assignment whose
  assignments change what its masks read and overlap what they assign.

  ```fortran
  forall (i = 1:n, j = 1:n, a(i,j) /= 0.0) b(i,j) = 1.0 / a(i,j)
  forall (i = 1:3, j = 1:3) m(i,j) = m(j,i)          ! a transpose in place
  forall (i = 1:4)
    forall (j = 1:n, j > i) r(i,j) = 10.0*i + j
    where (r(i,:) == 0.0) r(i,:) = -1.0
  end forall
  ```

  A cross reference gives each FORALL index a row of its own,
  `I  INTEGER FORALL index`, after the row of the variable of the same name
  in the unit, if there is one, with the mentions of every FORALL whose
  index has that name. An index has no storage that the debugger can name,
  so `EXAMINE I` shows the variable I of the unit, which the FORALL leaves
  unchanged. A STEP executes one statement of a construct at a time, each
  for every tuple. A header whose bounds are constants has no code of its
  own, so the first stop is at the statement after it.
- *I/O lists*: A section, an array expression, or a constructor in an
  output list is written, and a section in an input list is read, in array
  element order. A section of a variable (with no vector subscript), an
  assumed-shape array, and the target of an array pointer go to FTNRTL as
  one item, by a class NCA descriptor that FTNRTL walks. Anything else goes
  an element at a time, with the same records. `READ *, N, A(1:N)` uses the
  value of N that it has just read. A section can be an internal file, or
  the buffer of ENCODE or DECODE, its elements being its records in order.
  The section is used in place if its elements are contiguous, and
  otherwise through a copy, which is copied back after a WRITE or ENCODE. A
  section with a vector subscript cannot be used in this way
  (`VECTORFILE`).
- *Checks*: Under `/CHECK=BOUNDS`, the first and last subscripts of a
  section, and each value of a vector subscript, are checked as subscripts
  are. Two shapes that were not known at compile time are compared when the
  program runs, and a difference is `%FOR-F-NOTCONFOR`, "array shapes do
  not conform".

Section 27 of [Inside govax's FORTRAN](FORTRAN-INTERNALS.md) shows what the
compiled loops look like. Each statement is its own loop, with the
leftmost subscript varying fastest, unless the optimizer fuses it with its
neighbors ([section 9](#9-the-optimizer-optimize)). `/OPTIMIZE` gives the
loop registers and closes it with `SOBGTR` or `AOBLEQ`, as it does a DO
loop.

### Procedures and interfaces

**Internal procedures** (section 12.1.2.2 of the standard). A main program
or a subprogram can end with CONTAINS and one or more FUNCTION or
SUBROUTINE subprograms, its *internal procedures*, each ending with
`END FUNCTION` or `END SUBROUTINE`. An internal procedure uses the
variables, arrays, constants, NAMELIST groups, and structures of its host
by their names (*host association*), unless its own declarations declare
the name. A name that the host uses anywhere, including its executable
statements, belongs to the host. If neither declares I and both have a
`DO I`, there is one I, and the internal procedure changes the loop
variable of its host. The implicit typing rules are those of the host, as
changed by any IMPLICIT statements of the internal procedure. An internal
procedure can be called only by its host and by the other internal
procedures of the host, and cannot be an actual argument (`INTERNALARG`).
Its name can be the name of an external procedure of the same file, which
it hides in its host. In the MACRO file it is `HOST.NAME`, entered at a
local label. The internal procedures of a RECURSIVE host, or of a host with
AUTOMATIC variables, reach the activation that called them.

**Interface blocks** (section 12.3 of the standard).
`INTERFACE ... END INTERFACE` describes procedures defined elsewhere, each
by an *interface body*: its FUNCTION or SUBROUTINE statement, its
declarations, and its END. If the name of a body is a dummy argument of the
unit, the body makes it a dummy procedure. Otherwise the name is an
external procedure, which can then be passed without an EXTERNAL statement.
A body sees nothing of the unit around it: its names, and the kinds and
bounds in its declarations, are its own. A procedure has one explicit
interface in a unit, so a type statement or EXTERNAL statement for the name
of a body is `INTERFACEDECL`. A body for a procedure that the same file
defines must agree with the definition (`INTERFACEDIFF` names the first
difference).

**Explicit interfaces.** A reference to an internal procedure, or to a
procedure with an interface body, is checked against its interface:

- the number of arguments (`ARGCOUNT`);
- the type and kind of each argument (`ARGTYPE`);
- the rank of each argument (`ARGRANK`; an array element can go to an
  array dummy argument);
- a CHARACTER length, where both lengths are known (`ARGLENGTH`);
- a variable for an INTENT(OUT) or INTENT(INOUT) dummy argument
  (`NOTDEFINABLE`).

The type of a FUNCTION is the type in its interface, regardless of the
IMPLICIT rules of the caller. A call through an implicit interface to a
procedure of the same file is checked for its argument count, as it always
was, and `/WARNINGS=ARGUMENT_CHECKING` also warns about its types and
ranks.

**Keyword and OPTIONAL arguments** (sections 12.4.1 and 5.1.2.6 of the
standard). Through an explicit interface, a call can give arguments by the
names of their dummy arguments, after the arguments given by position, in
any order: `CALL REPORT(VALUE=Y, LABEL='distance')`. A dummy argument
declared OPTIONAL can be omitted, and `PRESENT(A)` asks whether it was
given, in the procedure or in its internal procedures. Each mistake has its
own message:

- `KEYWORDNAME`, `KEYWORDTWICE`, and `KEYWORDORDER`;
- `MISSINGARG`, for an omitted dummy argument that is not OPTIONAL;
- `KEYWORDNOINTERFACE`, for a keyword with no explicit interface;
- `NOTOPTIONAL`, for PRESENT of anything else;
- `EXPLICITREQ`, for a call through an implicit interface to a procedure of
  the file that has an OPTIONAL dummy argument.

An omitted argument is passed as VMS passes one, as a 0 in the argument
list, and an OPTIONAL dummy argument passed on while absent is absent in
its turn. A routine also accepts a list shorter than its dummy arguments,
as the VMS convention allows: a MACRO or FORTRAN-77 caller can omit its
last OPTIONAL arguments, and PRESENT reports them absent.

**INTENT** (section 5.1.2.3 of the standard). INTENT(IN), INTENT(OUT), and
INTENT(INOUT) state what a procedure does with a dummy argument, and change
no code. An INTENT(IN) dummy argument is `INTENTIN` if it is given a value
(by an assignment, a DO, a READ, ASSIGN, or a specifier such as IOSTAT=),
or is passed through an explicit interface to an INTENT(OUT) or
INTENT(INOUT) dummy argument. An INTENT(OUT) dummy argument used on a line
before any line that can give it a value draws the warning
`INTENTOUTREF`; passing it as an actual argument counts as giving it a
value.

**Generic names** (sections 12.3.2.1 and 14.1.2.4 of the standard).
`INTERFACE name` with several bodies makes the name stand for all of them.
A reference by the generic name is to the specific procedure whose dummy
arguments its arguments fit exactly in type, kind, and rank, chosen at
compile time, also when arguments are given by keyword. The specific
procedures keep their own names, by which they can also be called. Two
specific procedures must both be functions or both be subroutines
(`GENERICMIX`), and the rule of the standard must tell them apart
(`GENERICAMBIG`): one must have a dummy argument, not OPTIONAL, for which
the other has nothing in the same position and nothing of the same name. A
generic name can be the name of an intrinsic function, which it extends. A
reference that no specific procedure fits then goes to the intrinsic
function, but a specific procedure that accepts what the intrinsic function
accepts is `GENERICINTRINSIC`. For any other generic name, a reference that
no specific procedure fits is `GENERICNONE`:

```text
%FORT-E-GENERICNONE, no specific procedure of the generic name SWAP takes a REAL and an INTEGER
  at line 23 of DUA1:[WORK]BAD.F90;1
    call swap(x, n)
  -------^
```

A generic name in a host is generic in its internal procedures, and an
interface block in an internal procedure adds specific procedures of its
own, which are tried first.

**Defined operators and assignment** (sections 7.1.3 and 7.5.1.3 of the
standard). `INTERFACE OPERATOR(.DIST.)` lists functions of one or two
INTENT(IN) operands, none of them OPTIONAL. `A .DIST. B` calls the function
that its operands fit. A unary defined operator binds more tightly than any
other operator, and a binary one more loosely, so
`1.0 + X .DIST. Y - 2.0` is `(1.0 + X) .DIST. (Y - 2.0)`. With a RECORD
named A, `A.B.C` is still the field reference. It is also the component
reference when A is an object of a derived type and B is a component of a
type defined there. Otherwise it is A `.B.` C. An interface can extend an
intrinsic operator (`OPERATOR(+)`, `OPERATOR(//)`, or `OPERATOR(<=)`,
which is `.LE.`) only to operands for which Fortran gives it no meaning
(`DEFOPINTR` otherwise). An interface block can take over a meaning that
only VAX FORTRAN gives, such as `.AND.` of INTEGER values, or `.XOR.`: the
function of the block is called when it fits, and the VAX FORTRAN meaning
applies when none fits.

`INTERFACE ASSIGNMENT(=)` lists subroutines of two dummy arguments, the
first INTENT(OUT) or INTENT(INOUT) and the second INTENT(IN), for
assignments that Fortran does not define. With such a subroutine for a
CHARACTER variable and a LOGICAL value, `W = .TRUE.` is
`CALL S(W, (.TRUE.))`. The values and operands are scalars of FORTRAN types
or of derived types. A derived type has no operators of its own:
`P == Q` for two of its objects means what an `INTERFACE OPERATOR(==)`
block specifies, and is an error (`NODERIVEDOP`) without one. An
`INTERFACE ASSIGNMENT(=)` for a derived type handles every assignment of
that type, including `P = POINT(1.0, 2.0)`. An interface body has no host,
so it defines the type again. Only the two definitions of a SEQUENCE type,
with the same name and components, are one type.

**PURE procedures** (section 12.6 of the Fortran 95 standard; also under
`/NOF90`). `PURE` before FUNCTION or SUBROUTINE, beside RECURSIVE and a
type in any order, declares that the procedure has no side effects that a
caller could see, and the compiler enforces that. Every dummy argument must
state its INTENT, and every dummy argument of a function must state IN; a
pointer or a dummy procedure need not (`PUREINTENT`). An action that a PURE
procedure cannot perform is `NOTPURE`, which states what the action is and
why it is forbidden:

```text
%FORT-E-NOTPURE, TOTAL, a variable of the module STATS, can't be given a value in a PURE procedure
  at line 11 of DUA1:[WORK]STATS.F90;1
        total = total + x
  ------^
```

The rules for a PURE procedure are these:

- It saves no local variable, and gives none an initial value (by `=`,
  `=> NULL()`, or DATA). It has no SAVE without a list.
- It never gives a value to, allocates, nullifies, or points at a variable
  of a common block, a module, or its host, and never passes such a
  variable to an INTENT(OUT), INTENT(INOUT), or pointer dummy argument.
- It never changes such a variable, or an INTENT(IN) dummy argument (any
  dummy argument, for a PURE function), through a pointer component
  (`X%P = 1`). It never makes one the target of a pointer (including a
  pointer component of a structure constructor), and never assigns one
  whole to a variable of a type with a pointer component, which would copy
  its pointers. A variable EQUIVALENCEd with a variable in a common block
  is in the block, so it is global too.
- Its internal procedures are PURE themselves.
- It has no STOP, PAUSE, or external I/O (READ or WRITE of a unit, PRINT,
  TYPE, ACCEPT, OPEN, CLOSE, INQUIRE, and the positioning statements). An
  internal file, ENCODE, and DECODE are allowed.
- It references only procedures that an explicit interface declares PURE:
  a procedure of its module or of a module that it uses, an internal
  procedure, an interface body, or itself.

Every intrinsic function is PURE, and so is the intrinsic subroutine
MVBITS. The system routines (DATE, RAN, SECNDS, ...) are not. An interface
body that declares PURE for a procedure that the file defines without it is
`INTERFACEDIFF`. A procedure not declared PURE, given to a dummy procedure
whose interface declares PURE, is `PUREACTUAL`. A module file records PURE,
and a cross reference shows it after the type of the procedure
(`SQ  INTEGER function, PURE from OPS`), as it shows ELEMENTAL for an
elemental procedure.

A PURE function can give the bound of an automatic array or a CHARACTER
length, as a *specification function*, if it is neither internal nor a
dummy procedure, and the declarations have already given its explicit
interface (a module procedure, or an interface body before the
declaration). It is called at each entry, as other such bounds are
computed. The standard also forbids a specification function that is
recursive. govax allows one, since `/RECURSIVE` makes every procedure
recursive:

```fortran
subroutine show(n)
  use sizes                          ! PURE INTEGER FUNCTION WIDTH(N)
  integer, intent(in) :: n
  character(len=width(n)) :: s
  integer :: w(width(n) - 1)
```

**ELEMENTAL procedures** (section 12.7 of the Fortran 95 standard; also
under `/NOF90`). `ELEMENTAL` before FUNCTION or SUBROUTINE declares that
the procedure is written for scalars and can be referenced with arrays, as
the elemental intrinsic functions are. An elemental procedure is also
PURE, and follows the rules of PURE. Its dummy arguments are scalars, not
pointers or dummy procedures, with no alternate return, and the value of a
function is a scalar, not a pointer (`ELEMDUMMY`, `ELEMRESULT`,
`ELEMRETURN`). It cannot also be RECURSIVE (`ELEMRECURSIVE`). A dummy
argument can appear in a bound or CHARACTER length of a local variable only
as the argument of an inquiry function (`LEN(C)`, `BIT_SIZE(N)`), since the
procedure runs once per element (`ELEMBOUND`). A reference requires an
explicit interface (`EXPLICITELEMENTAL` without one). Through one, any
argument can be an array, a section, or an array expression. The arrays
must conform, and the procedure is referenced once for each element, with
the element of each array argument and the value of each scalar argument:

```fortran
module limits
contains
  elemental real function clip(x, lo, hi)
    real, intent(in) :: x, lo, hi
    clip = max(lo, min(hi, x))
  end function clip
end module limits
...
  r(2:5) = clip(r(1:4), -1.0, 2.0)     ! an array of R(1:4)'s shape
  print *, sum(clip(r, 0.0, 1.0))
```

A function reference with array arguments is an array value of their
shape, usable anywhere an array expression can be. With no array arguments,
it is an ordinary reference. A CALL of a subroutine with array arguments is
a call for each element, in array element order. An actual argument given
to an INTENT(OUT) or INTENT(INOUT) dummy argument must then be an array
(`ELEMOUT`). A generic name or operator chooses an elemental specific
procedure for arrays only when no specific procedure fits them exactly. An
elemental subroutine of an `INTERFACE ASSIGNMENT(=)` block assigns arrays
element by element, in an array assignment or in a WHERE (where any other
defined assignment is `WHEREDEFINED`), and its value is computed whole
before the target changes. An elemental function of an
`INTERFACE OPERATOR` block creates an elemental operator. A module file
records ELEMENTAL.

### Derived types

**Definitions, components, and constructors** (section 4.4 of the
standard). A *derived type* is a type that the program defines: a list of
named components, each of any type, including other derived types.
`TYPE name ... END TYPE` defines the type, and `TYPE(name)` declares its
objects. `%` selects a component. The name of the type, used as a
function, is a *structure constructor*: it makes a value from one value
for each component, in order:

```fortran
program shapes
  implicit none
  type point
    real :: x, y
  end type point
  type circle
    character(len=8) :: name
    type(point) :: centre
    real :: radius
  end type circle
  type(circle) :: c, rings(3)
  integer :: i

  c = circle('UNIT', point(0.0, 0.0), 1.0)
  c%centre%x = 2.5
  rings = c
  do i = 1, 3
    rings(i)%radius = i * c%radius
  end do
  print '(1x, a, 2f6.2, f6.2)', c%name, c%centre, c%radius
  print '(1x, 3f6.2)', rings%radius
end program shapes
```

prints

```text
 UNIT      2.50  0.00  1.00
  1.00  2.00  3.00
```

An assignment copies a whole object. In a formatted list, an object is its
components in turn (`c%centre` is two REALs). A derived type is laid out
in the same way as a DEC STRUCTURE ([section 2](#2-language-summary)), with
one difference: its components are naturally aligned by default
([section 3](#3-the-fortran-command), "Layout"). They are packed only when
you give `/NOALIGN` or `/ALIGN=RECORDS=PACKED`. A `SEQUENCE` type is laid
out as a STRUCTURE is, packed by default, as COMMON and EQUIVALENCE
require. Two definitions of one SEQUENCE type with the same components, in
two units, are one type. `PRIVATE` in a type of a module hides its
components outside the module (see [Modules](#modules)). The name of a type
shares the namespace of the other names of the unit, so a variable cannot
have the same name (`TYPECLASH`). Under `/NOF90`, `TYPE name` alone is
still the old output statement, and `A.B` is a field of a RECORD; `%` works
under both settings.

**Derived types as arguments and values** (sections 4.4.2 and 12.5.2.2 of
the standard). An object of a derived type is passed by reference to a
dummy argument of its own type, and nowhere else. Passing it to another
type or to a number, or passing a RECORD of the same layout to it, is
`TYPEARG`. The same rule holds between two units of one file, each with its
own definition. Two definitions of the name of a type are one type only if
both have SEQUENCE and the same components. Otherwise the call is
`SEPARATEARG` (or `SEPARATEFUNC`, for the value of a function), and the
message names the lines of the two definitions.

A function can be of a derived type, declared by
`TYPE(POINT) FUNCTION F`, a type statement, RESULT, or IMPLICIT. Its header
can name a type that its own body defines. A value of up to 8 bytes is
returned in R0, or in R0 and R1, as the Calling Standard returns any value
of that size, so a MACRO routine can also return one. A longer value is
returned through a hidden first argument, the address of a place for the
value, as for a COMPLEX\*16 value. An entry point of such a function has
the type of the function (`ENTRYDERIVED`). A statement function and its
dummy arguments can be of a derived type:
`MID(P, Q) = POINT((P%X + Q%X) / 2, (P%Y + Q%Y) / 2)`.

**Arrays of derived types and components with rank** (sections 6.1.2 and
7.5.1.5 of the standard). With `PATH` an array of POINTs, `PATH%X` is the
X of every element, an array of the shape of PATH, and `PATH(2:9:2)%Y`
takes the Y of each element of a section. `T%COORD(1:2)` is a section of
an array component, and `B%C%X` takes its rank from the array component C.
Only one part of a reference can be an array (`MULTIRANK`, for example
`PATH%XS` with XS an array component). Each such reference is an array like
any other, in assignments, WHERE, expressions, intrinsic functions, and
I/O lists, with its elements the size of the type apart.

The records of a STRUCTURE take the same forms. `RA.A` is the A of every
record, and `R.B(2:4)` is a section of the array field B. (VAX FORTRAN
read `R.B(2:4)` as a substring, and refused it unless B was a CHARACTER
field that was not an array.) Arrays of a type, and arrays of records, can
be assigned whole, as sections, and from one object (`Q = P` assigns P to
every element). An array constructor can hold objects of a type, as in
`(/ POINT(1.0, 2.0), P /)`. MERGE, SPREAD, CSHIFT, EOSHIFT (given a
BOUNDARY, since a derived type has no default boundary), PACK, UNPACK,
RESHAPE, TRANSPOSE, and the inquiry functions accept arrays of any type.
The following are also supported: an array PARAMETER of a type, the initial
value of such an array, and an array component of a structure constructor
(`POLY(3, V * 2.0)`, or one value for every element).

**Arrays of derived types as arguments, and dynamic ones.** `PATH%X`,
`PATH(2:6:2)%Y`, or a whole array component `T%COORD` given to an
assumed-shape dummy argument (`REAL :: V(:)`) is passed by a descriptor
whose stride is the size of the type. The procedure then works on the
components where they are, without a copy. Given to an explicit-shape or
assumed-size dummy argument (`REAL :: V(N)`), which needs its elements one
after another, such an array is first copied into a temporary. The
temporary is copied back after the call, unless the dummy argument is
INTENT(IN). A component taken through a vector subscript (`PATH(IV)%X`),
or a component of a constant, is a value: it is passed in a temporary and
never copied back.

Arrays of a type are passed in the same ways. A whole array or a section
goes to an assumed-shape dummy argument of the type by descriptor. It goes
to an explicit-shape or assumed-size dummy argument in place when the
section is contiguous, and otherwise through a copy. Allocatable arrays,
automatic arrays, assumed-shape dummy arguments, and array-valued
functions can all be of a derived type. The same holds for the records of
a STRUCTURE (`RECORD /ITEM/ RB(:)` with RB ALLOCATABLE).

**Derived types in COMMON, EQUIVALENCE, and DATA.** An object of a
SEQUENCE type can be in a common block or an EQUIVALENCE list, and the
units see its components in the order written. An object of any other type
cannot (`%FORT-E-NOSEQUENCE`), and a component alone cannot be
equivalenced (`EQUIVCOMPONENT`). An object of a type whose components are
all INTEGER, LOGICAL, REAL, DOUBLE PRECISION, COMPLEX, or CHARACTER of the
default kinds can share storage with any such object, numbers and
characters together, as VAX FORTRAN allows. An object of any other
SEQUENCE type (one with an INTEGER\*2 component, for example) can share
storage only with objects of its own type (`EQUIVTYPE`). DATA gives a whole
object the value of a structure constructor of constants, and gives a
component a value of its type:

```fortran
type(pair) :: origin, corners(2), edge
data origin / pair(0, 0) /, corners / 2*pair(1, 2) /
data edge%first, edge%second / 4, 5 /
```

A record of a STRUCTURE still cannot be in DATA or EQUIVALENCE.

**Default initialization** (Fortran 95; sections 3.3.1 and 3.3.2 of the HP
Fortran manual). A component can specify the value that every object of
its type starts with: `= constant` (an array component takes one value for
every element, or an array of its shape), and `=> NULL()` for a pointer
component. A component of a type with defaults takes the defaults of its
type, unless it specifies its own. When an object receives its defaults
depends on where the object is:

- The objects of a main program and of a module, and the SAVEd objects of a
  subprogram, receive them once, as initial values.
- The other objects of a subprogram, its INTENT(OUT) dummy arguments, and
  its function value receive them at **every call**, so a local variable
  does not keep what the last call left (default initialization does not
  imply SAVE).
- An object that ALLOCATE creates receives them when it is created.

An initial value given in the declaration, as in
`TYPE(COUNTER) :: C = COUNTER('tally', 5)`, replaces the defaults. So

```fortran
program tally
  implicit none
  type counter
    character(len=5) :: name = 'count'
    integer :: n = 0
  end type counter
  type(counter) :: total
  integer :: i

  do i = 1, 3
    call bump(total)
  end do
  print '(1x, a, i3)', total%name, total%n

contains
  subroutine bump(c)
    type(counter), intent(inout) :: c
    type(counter) :: calls
    type(counter), save :: kept
    calls%n = calls%n + 1
    kept%n = kept%n + 1
    c%n = c%n + calls%n + kept%n
  end subroutine bump
end program tally
```

prints ` count  9`: CALLS is 1 at every call, and KEPT counts to 3. An
object of such a type cannot be in a common block, be named in DATA, or be
an assumed-size INTENT(OUT) dummy argument (`%FORT-E-DEFAULTINIT`). A value
for a component between slashes, the form used by a STRUCTURE, is
`COMPSLASH`. The file of a module records the defaults, so a unit compiled
separately gets the same defaults. Default initialization is also compiled
under `/NOF90`. (An object of a derived type can be named in SAVE, but a
record of a STRUCTURE cannot.)

**Derived types in I/O lists and NAMELIST groups** (sections 9.4.2 and 9.8
of the standard). In a formatted, list-directed, or internal file
statement, an object of a derived type is its components in order, each an
item of its own. A component of a derived type is taken apart in turn, an
array component is every element of it, and an array of a type is the
components of each element, element by element. For example, with `T` a
TAG made of a CHARACTER\*4 NAME, a POINT AT, and INTEGER MARKS(3),
`WRITE (*, '(1X, A, 2F5.1, 3I3)') T` prints ` ABCD  3.0  4.0  1  2  3`,
and a READ fills the components in the same way. A constructor or the value
of a function can be an output item. In an unformatted statement, an object
is its bytes, padding included, however long. A record of a STRUCTURE still
cannot be in a formatted list (`AGGREGATEIO`).

A NAMELIST group can hold a scalar object of a derived type. Output writes
each component on a line of its own, named by its designator:

```text
 &GRP
 P%X     =   1.500000    ,
 P%Y     =  -2.000000    ,
 T%NAME  = ABCD,
 T%AT%X  =   3.000000    ,
 T%AT%Y  =   4.000000    ,
 T%MARKS =           1,           2,           3
 /
```

(This is the Fortran 90 form, described in
[Input and output](#input-and-output). A statement in a VAX FORTRAN unit
writes ` $GRP`, `'ABCD'`, and ` $END`.)

Input can name any of these:

- a component (`P%X = 9.0`, `T%AT%Y = 5.5`, `T%MARKS(2) = 7`);
- a whole object or component of a derived type, whose values go to its
  components in order (`P = 1.25, 2.5`, `T%AT = , 9.0`). A null value
  leaves a component as it was, and a value past the last component is
  `FOR-F-TOOMANVAL`.

An array of a derived type, or an array component of one, is an entity
for each component, holding that component of every element: `PTS%X` is
the X of each element, written on one line in array element order. Input
can name the component of one element (`PTS(2)%X = 5.0`), a component of
every element or of a section (`PTS%Y = 3*0.5`, `PTS(1:3:2)%X = 2*9.0`), or
the whole objects, element by element (`PTS = 1.0, 2.0, 3.0`). Sections in
names are described under "List-directed and namelist I/O" in
[Input and output](#input-and-output).

This example puts it all together:

```fortran
program tour
  interface swap
    subroutine swapr(a, b)
      real, intent(inout) :: a, b
    end subroutine swapr
    subroutine swapi(i, j)
      integer, intent(inout) :: i, j
    end subroutine swapi
  end interface
  interface operator(.dist.)
    real function dist(x, y)
      real, intent(in) :: x, y
    end function dist
  end interface
  real x, y
  integer m, n

  x = 1.0
  y = 4.0
  m = 1
  n = 2
  call swap(x, y)
  call swap(m, n)
  call report('swapped', x)
  call report(value=y .dist. x, label='distance', places=1)

contains
  subroutine report(label, value, places)
    character*(*), intent(in) :: label
    real, intent(in) :: value
    integer, intent(in), optional :: places

    if (present(places)) then
      write (*, '(1x, a, f6.1, 2i3)') label, value, m, n
    else
      write (*, '(1x, a, f8.3, 2i3)') label, value, m, n
    end if
  end subroutine report
end program tour
```

With SWAPR, SWAPI, and DIST as external procedures in the same file, the
program prints:

```text
swapped   4.000  2  1
distance   3.0  2  1
```

Section 28 of [Inside govax's FORTRAN](FORTRAN-INTERNALS.md) describes how
a host is reached, how OPTIONAL arguments are passed, and how a generic
reference is resolved.

### Input and output

**Edit descriptors** (section 10.5 of the standard). A format can use the
Fortran 90 descriptors B, EN, and ES:

- `Bw` and `Bw.m` edit an integer in binary, as O and Z do in octal and
  hexadecimal.
- `ESw.d[Ee]` is scientific notation, with one digit before the point.
- `ENw.d[Ee]` is engineering notation, with an exponent that is a multiple
  of 3 and one to three digits before the point.

ES and EN both ignore the scale factor, and read as F does. G edits an
INTEGER, LOGICAL, or CHARACTER item as Iw, Lw, or Aw (without using `d`),
as well as a REAL item. `r/` ends `r` records. So

```fortran
write (*, '(1x, es10.3, en12.3, b8.8)') 12345.6, 12345.6, 37
write (*, '(1x, "|", g6.1, "|", g3.1, "|", g8.1, "|")') 42, .true., 'ABC'
```

prints

```text
 1.235E+04  12.346E+0300100101
|    42|  T|     ABC|
```

The Fortran 95 zero widths, `I0`, `B0`, `O0`, `Z0`, and `F0.d` (and the
`I0.m` forms), write a value in the fewest columns that hold it, with no
blanks and never asterisks. `F0.d` omits the 0 before the point unless it
is the only digit, as gfortran does:

```fortran
print '(1x, "[", i0, "] [", z0, "] [", i0.4, "] [", f0.3, "] [", f0.2, "]")', -7, 255, 5, -0.5, 3.14159
```

prints

```text
[-7] [FF] [0005] [-.500] [3.14]
```

`I0.0` of zero is one blank. A value too long for the room left in the
record makes the record too long, `%FOR-F-OUTSTAOVE`, as any field past its
end does. There is one difference from gfortran: a negative value that
shows only zeros has no minus sign (`F0.2` of -0.001 is `.00`, where
gfortran writes `-.00`). Every F field keeps this rule, as the VMS FORRTL
does. In a VAX FORTRAN unit, a zero width is still a field of no columns,
which no value fits. Nothing is written there, and the statement fails with
`%FOR-E-OUTCONERR` after its record, as the VMS FORRTL does.

These descriptors, and quotation marks around the text of a format, are
accepted in the FORMAT statements of a `/F90` unit and in the formats of
its statements, whether constant or held in a variable (which FTNRTL reads
when the program runs). A run-time format in a VAX FORTRAN unit refuses
them, as the VMS FORRTL does, and the FORMAT statements of an old program
are read as before.

The statements of a `/F90` unit also take the standard BLANK='NULL' for an
internal file and for a unit that no OPEN described, so a blank in a number
read there is ignored (`'12 3'` read by I5 is 123, and 12030 after BZ). The
VAX FORTRAN default, which the statements of a VAX FORTRAN unit keep, is
ZERO. Section 34 of [Inside govax's FORTRAN](FORTRAN-INTERNALS.md)
describes how FTNRTL tells the two kinds of statement apart, and how a
nonadvancing record (see below) is kept.

**New specifiers for OPEN and INQUIRE** (sections 9.3.4 and 9.6 of the
standard). OPEN takes these specifiers:

- `ACTION=`: `'READ'`, `'WRITE'`, or `'READWRITE'` (the default).
- `POSITION=`: `'ASIS'` (the default), `'REWIND'`, or `'APPEND'`.
- `DELIM=`: `'APOSTROPHE'`, `'QUOTE'`, or `'NONE'` (the default).
- `PAD=`: `'YES'` (the default) or `'NO'`.
- `STATUS='REPLACE'`.

Each is either a constant, checked at compile time, or a value that FTNRTL
checks when the program runs.

- `ACTION='READ'` gives the access of READONLY, but CLOSE can still delete
  the file. A WRITE to such a unit is `FOR-F-WRIREAFIL` (47). A READ from an
  `ACTION='WRITE'` unit is `FOR-F-REAWRIFIL`, "read from a file opened
  ACTION='WRITE'", FOR number 306, which is specific to govax.
- `POSITION='APPEND'` is the DEC `ACCESS='APPEND'` for a sequential unit,
  and is only for sequential access.
- `DELIM=` and `PAD=` are only for a formatted file.
- A unit opened for reading only cannot create a file or append to one.
  Each of these conflicts is `%FORT-E-OPENCONFLICT` at compile time, or
  `FOR-F-INCOPECLO` when the program runs.
- `STATUS='REPLACE'` requires `FILE=` (`%FORT-E-NEEDFILE`). The highest
  version of the file, if there is one, is deleted, and a new file is
  created with its name. The new file takes the version number of the
  deleted file when that was the highest.

An OPEN of the file already connected to a unit can change `DELIM=` and
`PAD=`, as it can change `BLANK=`. `PAD=` applies to formatted input, and
`DELIM=` to list-directed and namelist output (both are described below).

INQUIRE answers `ACTION=`, `POSITION=`, `READ=`, `WRITE=`, `READWRITE=`,
`DELIM=`, and `PAD=` as section 12.5 of the HP Fortran manual specifies:

- For a unit with no file, `ACTION=`, `POSITION=`, and `DELIM=` are
  `'UNDEFINED'`; `READ=`, `WRITE=`, and `READWRITE=` are `'UNKNOWN'`; and
  `PAD=` is `'YES'`.
- `DELIM=` is `'UNDEFINED'` for an unformatted unit, and `POSITION=` is
  `'UNDEFINED'` for a direct or keyed one.
- `POSITION=` is where the OPEN put the file, or `'REWIND'` after a REWIND
  statement.

`INQUIRE (IOLENGTH=N) list` gives `N` the length that an unformatted record
of the items of the list would have, in the units of RECL= for an
unformatted file (longwords), rounded up. For example, with `X` a REAL and
`C` an array of 20 CHARACTER\*8 elements, `INQUIRE (IOLENGTH=N) X, C` gives
41, a RECL= for `OPEN (..., ACCESS='DIRECT', FORM='UNFORMATTED', RECL=N)`.
The compiler adds up the bytes of the items without a call. For a section,
an allocatable array, or a passed-length dummy argument, it adds them when
the program runs. Nothing in the list is evaluated except what determines
its length.

**Nonadvancing I/O** (sections 9.2.1.3, 9.4.1.7 to 9.4.1.9, and 10.6.1.1
of the standard). A formatted sequential READ or WRITE with an explicit
format, on a unit rather than an internal file, can specify
`ADVANCE='NO'`. The statement then ends without ending its record. The
next formatted statement on the unit in the same direction, advancing or
not, continues the record. No other statement can specify `ADVANCE=`
(`%FORT-E-ADVANCEFORM`). The value of `ADVANCE=` can be any CHARACTER
value, `'YES'` or `'NO'` in either case. A constant is checked at compile
time, and any other value when the program runs, where anything else is
`FOR-F-BADADVANCE`, "ADVANCE= value is neither YES nor NO", FOR number
308. The position where a statement starts in a record is its left tab
limit: T counts columns from it, and TL goes no further back than it. So

```fortran
write (*, '(A)', advance='NO') ' abc'
write (*, '(A)', advance='no') 'def'
write (*, '(A)') 'ghi'
write (*, '(1X, A)', advance='NO') 'abc'
write (*, '(T2, A)') 'X'
```

prints

```text
abcdefghi
abc X
```

A record left open is ended by any other statement on its unit (including
a list-directed one), and by CLOSE, REWIND, BACKSPACE, ENDFILE, and the end
of the image. A record being written is then written, and a record being
read is passed. A READ at the terminal first writes, as a prompt, each
record left open at the terminal, as the `$` edit descriptor does. So

```fortran
write (*, '(A)', advance='NO') ' Your name? '
read (*, '(A)') name
```

asks before it waits, and what the program writes after the READ starts a
new record.

On input, `SIZE=n` gives `n` the number of characters that the data edit
descriptors of the statement took from the record. A field that runs past
the end of the record, with no comma ending it first, is the end of
record: the item is edited from the field padded with blanks, the
statement ends, and the record is done. `EOR=label` then goes to the label,
and `IOSTAT=` is `-2` (an end of file is `-1`). With neither, the image
ends with `FOR-F-EORDURREA`, "end-of-record during read", FOR number 307.
`SIZE=` and `EOR=` are only for a READ with `ADVANCE=`
(`%FORT-E-ADVANCENEEDED`). A WRITE cannot specify them, or `END=`. A
nonadvancing statement on a unit with keyed access is `FOR-F-NONADVUNIT`
(309).

The padding of `PAD=` follows Fortran 90 for the statements of a `/F90`
unit. A field that an advancing READ of a `/F90` unit finds truncated by
the end of the record is padded with blanks to its width, which BZ makes
zeros. So `'123'` read by `(BZ, I5)` is 12300, where a VAX FORTRAN
statement reads 123, as VMS does. On a `PAD='NO'` unit, such a field is an
error, `FOR-F-RECTOOSHO` (310), and the end of record of a nonadvancing
READ pads nothing except what A always pads.

**List-directed and namelist I/O** (sections 10.8 and 10.9 of the
standard). A list-directed READ in a `/F90` unit takes a character value
between quotation marks as well as between apostrophes
(`"say ""hi"""`). It also takes an undelimited value, ended by a blank, a
comma, a slash, or the end of the record, with any apostrophes it contains
(`ISN'T_BOB'S`). A list-directed READ in a VAX FORTRAN unit still takes
only apostrophes, as VMS does. List-directed output to a unit opened with
`DELIM='APOSTROPHE'` or `DELIM='QUOTE'` delimits its character values, and
doubles the delimiter inside them, so that a READ \* can read them back:

```fortran
open (10, file='LIST.DAT', delim='APOSTROPHE')
write (10, *) 'it''s', 7, 'ab'
```

writes ` 'it''s'           7 'ab'`. A delimited value longer than what is
left of a record continues in the first column of the next record, without
the blank that starts the other records. Without `DELIM=`, with
`DELIM='NONE'`, and on an internal file, character values are written as
they are.

The namelist output of a `/F90` unit follows Fortran 90: ` &GRP`, each name
and its values, and ` /`. Its character values are undelimited unless the
unit specifies `DELIM=`. (A NAMELIST READ cannot read such a value back, as
the HP Fortran manual warns.) The namelist input of a `/F90` unit works as
follows:

- It reads every column, with no carriage control.
- It finds the group at the first character of a record that is not a
  blank (`&` or `$` and the name of the group, so `&GRP` in column 1, as
  other compilers write it).
- It ends at a slash, as well as at `$` or `&`.
- It takes character values between quotation marks too.
- A `!` outside a character value starts a comment (a Fortran 95 feature),
  which runs to the end of the record:

```text
! the options
&GRP I=5, NM="a/b", ! the name
 X=2.5 /
```

The namelist statements of a VAX FORTRAN unit read and write the VMS form,
` $GRP` ... ` $END`, with apostrophes around text as before, except for
`DELIM='QUOTE'` (quotation marks) and `DELIM='NONE'` (no delimiters).

The namelist input of a `/F90` unit accepts sections in names, with or
without a stride, their elements in array element order: `X(3:4) = 2*1.5`,
`K(2:6:2) = 7, 8, 9`, `K(5:1:-2) = 1, 2, 3`, `M(2,:) = 3*6`, and
`C(1:3:2)(2:3) = 'XY', 'ZW'` (a substring of each element). A name of one
element, with every subscript given, keeps the VMS rule: its values go to
that element and the ones after it in its array. So `K(5) = 1, 2` sets
K(5) and K(6), and `VS(1)%V(2) = 2*4` sets V(2) and V(3) of VS(1). But
`VS%V(1) = 5, 6` is a section, the V(1) of every element. A section out of
bounds or with a stride of 0 is `FOR-F-INVREFVAR`, and an empty section
takes no value. A name in a VAX FORTRAN unit cannot have a section, as on
VMS.

### Dynamic arrays

**Allocatable arrays** (sections 5.1.2.4.3, 5.2.6, and 6.3 of the
standard). An array declared ALLOCATABLE, with a colon for each of its
dimensions, has a rank and nothing more until ALLOCATE gives it bounds.
The bounds can be any INTEGER values that the program computes.
DEALLOCATE releases its memory, and ALLOCATED reports whether it is
allocated. An allocated array is an array like any other, used by
elements, whole, or in sections, and SIZE, LBOUND, UBOUND, and SHAPE
return the bounds that it was given:

```fortran
program grid
  real, allocatable :: g(:, :)
  integer :: rows, cols, i
  rows = 3
  cols = 4
  allocate (g(rows, 0:cols-1))
  do i = 1, rows
    g(i, :) = i * 10.0
  end do
  g(:, 0) = 0.0
  print '(1x, 4f6.1)', (g(i, :), i = 1, rows)
  print *, allocated(g), shape(g), lbound(g, 2)
  deallocate (g)
  print *, allocated(g)
end program grid
```

prints

```text
   0.0  10.0  10.0  10.0
   0.0  20.0  20.0  20.0
   0.0  30.0  30.0  30.0
T           3           4           0
F
```

An upper bound below its lower bound gives a dimension no elements, and
the array is still allocated. The ALLOCATABLE statement also gives the
attribute (`ALLOCATABLE :: G(:, :)`), and the colons can come from
DIMENSION. An allocatable array cannot be a dummy argument or the value of
a function (`ALLOCDUMMY`), and cannot be in COMMON, EQUIVALENCE, DATA, or a
NAMELIST group (`ALLOCATTR`). Colons on any other array are
`DEFERREDNOTALLOC`. A bound in ALLOCATE cannot use an array that the same
statement allocates (`ALLOCSELF`).

The array is its descriptor, of class NCA, which the FTNRTL routine
`FTN$ALLOCATE` fills in with memory from LIB$GET_VM (section 29 of
[Inside govax's FORTRAN](FORTRAN-INTERNALS.md) describes it). These errors
are severe, and end the program:

- Allocating an array that is already allocated is `%FOR-F-ALREADYALLOC`
  (FOR number 301, a govax condition).
- Deallocating an array that is not allocated is `%FOR-F-NOTALLOC` (FOR
  number 302, a govax condition).
- Running out of memory, or allocating an array of more than
  2,147,483,647 bytes, is the VAX FORTRAN error `%FOR-F-INSVIRMEM`.

With `STAT=`, naming an INTEGER variable or array element, the statement
continues instead. It stores 0 when every object succeeded, and otherwise
the FOR number of the first failure (301, 302, or 41), leaving that object
and those after it unchanged:

```fortran
  allocate (a(n), b(n), stat=ist)
  if (ist /= 0) then
    print *, 'no room:', ist, allocated(a), allocated(b)
  end if
```

The allocatable arrays of a subprogram that are not saved (by SAVE, with
or without their names, or by STATIC) are deallocated, if allocated, at
each of its returns: RETURN, END, or an alternate return (with its number
computed first), whichever entry point it was called by. So each call
finds them unallocated, and each level of a recursive procedure has its
own. The allocatable arrays of a main program last as long as it does, and
a SAVEd array keeps its elements from call to call. An array of a host
that an internal procedure allocates belongs to the host, and is freed at
the return of the host. A routine left by an unwind (`SYS$UNWIND` in a
condition handler, or `LIB$SIG_TO_RET`) runs none of that code, so each
entry point also marks the arrays unallocated. The memory of the unwound
call is lost, but the next call allocates the arrays again without
`%FOR-F-ALREADYALLOC`.

**Automatic arrays** (sections 5.1.2.4.1 and 7.1.6.2 of the standard). An
array local to a subprogram can have bounds that are not constants. The
bounds are computed each time the subprogram is entered, from its dummy
arguments, variables in common blocks, variables of a host, and the
inquiry functions SIZE, LBOUND, UBOUND, and LEN of those, combined with
MAX, MIN, MOD, ABS, INT, NINT, DIM, and SIGN. The elements are created on
the stack at entry and released at the return, so each call, and each
level of a recursion, has its own:

```fortran
program smooth3
  real :: x(5) = (/ 1.0, 4.0, 9.0, 16.0, 25.0 /)
  call smooth(x, 5)
  print '(1x, 5f6.2)', x
end program smooth3

subroutine smooth(a, n)
  integer :: n
  real :: a(n)
  real :: w(0:size(a) + 1)
  w(1:n) = a
  w(0) = a(1)
  w(n + 1) = a(n)
  a = (w(0:n-1) + w(1:n) + w(2:n+1)) / 3.0
end subroutine smooth
```

prints

```text
  2.00  4.67  9.67 16.67 22.00
```

An upper bound below the lower bound gives a dimension no elements. The
inquiry functions can also be used in the bounds of an adjustable array
(`REAL B(SIZE(A))` for a dummy argument `B`). An automatic array cannot be
in COMMON, EQUIVALENCE, DATA, or a NAMELIST group, and cannot be named by
SAVE or STATIC (`AUTOATTR`); a SAVE with no list ignores it. Its bounds
cannot inquire about another automatic or allocatable array (`BOUNDREF`),
and the arrays of a main program must still have constant bounds
(`ADJNOTDUMMY`). Under ENTRY, each entry point creates the automatic arrays
whose bounds use only its own dummy arguments. The storage is on the user
stack (2 MB with paging off), and an array too large for it ends the
program with no message, as a runaway recursion does.

**CHARACTER lengths that are not constant** (section 5.1.1.5 of the
standard). A length, written `CHARACTER(LEN=N)` or `CHARACTER*(N)`, can be
made of anything that the bounds of an automatic array can be made of. It
is computed in the same way, each time the subprogram is entered. It does
not change if `N` changes later, and a length less than 0 is 0. A dummy
argument with such a length is the first `N` characters of its actual
argument (which must have at least that many), and its `LEN` is `N`. The
local names of the subprogram with such a length are automatic objects,
created on the stack as automatic arrays are, either as scalars or as
arrays with either kind of bounds:

```fortran
subroutine frame(title, n)
  character(len=*) :: title
  integer :: n
  character(len=len(title) + 2*n) :: line
  character(len=n) :: pads(2)
  pads = '*'
  line = pads(1) // title // pads(2)
  print '(1x, 3a)', '[', line, ']'
end subroutine frame
```

prints `[*  RESULTS*  ]` for `call frame('RESULTS', 3)`: each pad is three
characters, the first an asterisk. Such a name is passed to another
routine by a descriptor of its length, so a passed-length dummy argument
(`CHARACTER*(*)`) gets `N`. It cannot be in COMMON, EQUIVALENCE, DATA, or a
NAMELIST group, and cannot be named by SAVE or STATIC (`AUTOLENATTR`). The
names of a main program must have constant lengths (`LENNOTDUMMY`). The
`LEN` of a whole array or a section is the length of its elements. Such
names stand in array expressions as any CHARACTER array does: in an
assignment through a temporary, in `MERGE`, in a concatenation (the
concatenation for each element is built in a dynamic string, freed
immediately), and as the value of a CHARACTER function (called once,
before the loops of the statement). The value of a function can also have
such a length (see "Array-valued functions" below).

**Assumed-shape dummy arguments** (sections 5.1.2.4.2 and 12.4.1.1 of the
standard). A dummy array declared with a colon for each dimension,
`A(:, :)`, takes its shape from its actual argument. The actual argument
can be a whole array of any kind, or a section with any strides, including
backward ones. The lower bounds of the dummy argument are its own: 1, or as
declared (`A(0:, :)`, with a constant or a specification expression of the
dummy arguments of the routine), never those of the actual argument. Its
upper bounds follow from the extents of the actual argument. Changing an
element changes the array of the caller:

```fortran
program scale
  real :: x(3, 4)
  integer :: i, j
  do j = 1, 4
    do i = 1, 3
      x(i, j) = 10 * i + j
    end do
  end do
  call halve(x(1:3:2, 4:1:-2))
  print '(1x, 4f6.1)', (x(i, :), i = 1, 3)
contains
  subroutine halve(a)
    real :: a(0:, :)
    print '(1x, a, 4i3)', 'bounds:', lbound(a), ubound(a)
    a = a / 2.0
  end subroutine halve
end program scale
```

prints

```text
bounds:  0  1  1  2
  11.0   6.0  13.0   7.0
  21.0  22.0  23.0  24.0
  31.0  16.0  33.0  17.0
```

The actual argument is passed by a class NCA descriptor (section 5.7 of
the OpenVMS Calling Standard), whose strides in bytes locate each element.
The caller must therefore know that the dummy argument is assumed-shape. A
procedure with such a dummy argument can be referenced only through an
explicit interface: its own, as an internal procedure, that of an
interface block, or its own, for a recursive procedure that references
itself (`EXPLICITREQ` for a procedure of the same file without one). The
actual argument must be an array of the rank of the dummy argument
(`ARGRANK`; an element is not accepted), cannot be an assumed-size array
(`NOSHAPE`), and must have the CHARACTER length of the dummy argument where
both are known (`ARGLENGTH`). A `CHARACTER(LEN=*)` dummy argument takes the
length of the actual argument. A substring of each element,
`C(2:4)(2:3)`, is also described where it is.

Any other array value is computed into a temporary owned by the calling
statement (on the stack, or past 64 KB on the heap), and the temporary is
passed. Such values are an expression (`A * 2.0`, `SQRT(A)`, a
constructor), a section with a vector subscript (`A(IV)`), and an array in
parentheses (`(A)`). Nothing is copied back, so such a dummy argument must
not be changed (INTENT(OUT) or INTENT(INOUT) draws `NOTDEFINABLE`). A
generic name chooses a specific procedure with an assumed-shape dummy
argument for any of these.

A MACRO caller builds the descriptor itself, either of class NCA or of
class A (whose multipliers the entry code converts to strides). Each entry
point copies the descriptor, with the bounds of the dummy argument, into a
descriptor of the routine. Under `/CHECK=BOUNDS`, it refuses any other
class, or a descriptor of another rank, with `%FOR-F-BADARRDESC`.

Inside the procedure, an assumed-shape array is used as any other array:
by element, whole, by section, with SIZE, LBOUND, UBOUND, SHAPE, and the
reductions. It can be passed on to another assumed-shape dummy argument,
whole or as a section, and an I/O list takes it as one item, by its
descriptor. An OPTIONAL assumed-shape array can be omitted, and if it is
passed on to another OPTIONAL dummy argument, it is omitted there too (as
is an OPTIONAL explicit-shape array). An ENTRY can have an assumed-shape
dummy argument. One form is not yet supported as such an argument: a
CHARACTER array expression whose length is known only when the program
runs, and that is not made of variables, arrays, and concatenations of
them. Under `/DEBUG`, the debugger reads such a dummy argument through its
descriptor ([section 10](#10-debugging-a-compiled-program)).

**Sections and expressions passed to other dummy arguments.** A dummy
argument that is not assumed-shape (an explicit-shape or assumed-size
array, or any dummy argument of a routine with no interface) takes the
address of the first element of its actual argument, and finds the rest
one after another (*sequence association*), as every FORTRAN-77 array
dummy argument does. A section or an array expression can be passed to
one:

```fortran
      CALL TOTAL(A(:, J), N, T)       ! a column: passed where it is
      CALL TOTAL(A(J, :), M, T)       ! a row: through a temporary
      CALL TOTAL(A(:, 1) * 2.0, N, T) ! an expression: through a temporary
```

A section whose elements are already one after another is passed where it
is. Such a section takes the whole of each dimension up to one taken with
a stride of 1, and then single subscripts (`A(:, J)`, `A(2:5, J)`). Any
other section is copied into a temporary owned by the calling statement
(on the stack, or past 64 KB on the heap). The temporary is passed, and is
copied back when the call returns, unless the dummy argument is
`INTENT(IN)`. For a function reference, the copy back is done before the
rest of its statement. An expression, a section with a vector subscript,
or an array in parentheses is copied in only, as for an assumed-shape
dummy argument.

An assumed-shape array, or a section of one, is tested when the program
runs. If its strides show that its elements are one after another, it is
passed where it is, and otherwise through a temporary. A CHARACTER array is
passed by a class A descriptor of whichever is passed. An assumed-shape
array can be a run-time format, an internal file, or the buffer of ENCODE
or DECODE in the same way, and is copied back after a WRITE or ENCODE. One
use is not yet supported: a section, an expression, or an assumed-shape
array given to `%REF`, `%DESCR`, `%LOC`, or a system subroutine (DATE,
IDATE, ...).

**Array-valued functions** (sections 12.5.2.2 and 12.3.1.1 of the
standard). The value of a function can be an array: its name (or its
`RESULT` variable) is given dimensions in its type statement, in a
`DIMENSION` statement, or with `DIMENSION=`. Inside the function, the
value is an array like any other, assigned whole or one element at a time.
A function whose value has no `RESULT` variable cannot name itself to
recurse, since `F(N - 1)` is then an element:

```fortran
function cross(a, b)
  real :: a(3), b(3), cross(3)
  cross(1) = a(2) * b(3) - a(3) * b(2)
  cross(2) = a(3) * b(1) - a(1) * b(3)
  cross(3) = a(1) * b(2) - a(2) * b(1)
end function
```

A caller must know that the value is an array, so a reference requires an
explicit interface. The interface can be an interface body, as for `CROSS`
here, or the function can be internal, or the reference can be a recursive
function referencing itself. A function of the file referenced without an
explicit interface is `EXPLICITVALUE`, and an interface body that gives its
value another rank or extent is `INTERFACEDIFF`. The value is then an array
expression of that shape. It can be assigned (even to the argument of the
function, `Z = UNIT(Z)`), or used in an elemental operation, a reduction,
`MATMUL`, a WHERE mask, an output list, or as an actual argument for any
kind of dummy argument. Each reference is called once, before the loops of
its statement. The value goes into a temporary owned by the calling
statement, whose address the call passes as a hidden first argument, as
the place for the value of a `REAL*16` function is passed (for a CHARACTER
value, a class A descriptor of the temporary is passed). The length of a
CHARACTER value must be known (`STARARRAY` for `CHARACTER*(*)`).

The bounds of the value can be specification expressions, as the bounds of
an automatic array can (see "Automatic arrays" above): the dummy arguments
of the function, `SIZE` of an assumed-shape dummy argument, its common
blocks, and the variables of its host. Only the function can compute them,
so it creates the value itself:

```fortran
program ramps
  interface
    function ramp(n)
      integer :: n
      real :: ramp(n)
    end function
  end interface
  print '(1x, 5f5.1)', ramp(3), sum(ramp(4))
  print '(1x, i3)', size(ramp(0))
end program ramps

function ramp(n)
  integer :: n, i
  real :: ramp(n)
  ramp = (/ (real(i), i = 1, n) /)
end function
```

prints

```text
  1.0  2.0  3.0 10.0
  0
```

The hidden first argument is then a class NCA descriptor owned by the
caller, with its `POINTER` 0. As it is entered, the function computes the
bounds, takes the storage from the heap (the FTNRTL routine
`FTN$GET_TEMP`, at least 8 bytes, so that a value of no elements also has
an address), and fills in the descriptor: `POINTER`, `ARSIZE`, `A0`, the
strides, and the bounds, with the elements one after another. The caller
reads the value through the descriptor, and releases the storage with
`FTN$DEALLOCATE` at the end of the statement, which calls the function
once however the value is used. A value passed to an assumed-shape dummy
argument is passed by that descriptor, and a value passed to any other
dummy argument by its `POINTER`, with no copy. A MACRO program can call
such a function in the same way, and release the block with `LIB$FREE_VM`
of `ARSIZE` bytes (8 if less). A statement left by an unwind leaves its
block allocated, and the next statement to use the cell of the descriptor
releases it.

The length of a CHARACTER value can also be a specification expression,
as in `CHARACTER(LEN=N*LEN(C)) REP`, for a scalar or an array, and the
function creates that value in the same way. The element length of an
array is the first word of its class NCA descriptor. A scalar is the
dynamic text of the Calling Standard: the caller passes a class D
descriptor, the function gets the string with `LIB$SGET1_DD`, and the
caller releases it with `LIB$SFREE1_DD` at the end of the statement. The
`LEN` of such a reference calls the function.

A function whose value is an array, or whose value it creates, can have
ENTRY statements. The value of every entry point is then the variable of
the function, so each must be declared in the same way: the same rank,
extents, bounds as written, and length (`ENTRYVALUE` otherwise). An entry
point must also have every dummy argument that the bounds or length of the
value use, or it cannot create the value (`ENTRYMAKE`):

```fortran
function up(n, k)
  integer :: n, k, i
  real :: up(n), down(n)
  entry down(k, n)
  do i = 1, n
    up(i) = k * i
  end do
end function
```

### Modules

**Modules** (section 11.3 of the standard). A `MODULE` holds data, types,
constants, interfaces, and procedures for the units that `USE` it. Its
specification part can hold declarations, types, interface blocks,
PARAMETERs, COMMON, EQUIVALENCE, DATA, NAMELIST, SAVE, IMPLICIT, USE, and
PUBLIC and PRIVATE. It cannot hold an executable statement, a statement
function, ENTRY, FORMAT, or an automatic object (`%FORT-E-MODSTMT` for a
statement, and a message of its own for each of the others). After
`CONTAINS` come its *module procedures*. A module procedure sees the names
of the module as an internal procedure sees those of its host, and can
have internal procedures of its own:

```fortran
module shapes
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

program tour
  use shapes, only: point, origin, shift, steps => moves, dist
  type(point) :: p
  p = shift(shift(origin, 3.0, 1.0), 1.0)
  print '(1x, 3f6.2, i3)', p, dist(p, origin), steps
end program tour
```

prints

```text
  4.00  1.00  4.12  2
```

The variables of a module keep their values for the whole run, with or
without SAVE, and also under `/RECURSIVE`. They are a program section of
their own, `$MOD$SHAPES`, laid out and initialized as a common block is,
to which the object of every user contributes. A module procedure is a
global routine named `MODULE.PROCEDURE` (`SHAPES.DIST`), so it never
conflicts with an external routine, or with a procedure of another module,
of the same name. A MACRO program can call it by that name. A name longer
than the 31 characters that MACRO allows is shortened to its first 22
characters, a `$`, and 8 hexadecimal digits computed from the whole name.
The shortened name is the same in the module and in every user, and the
listing gives both names.

**USE.** A USE statement has these forms:

- `USE SHAPES` gives a unit every public entity of the module.
- `USE SHAPES, R => RADIUS` gives them all, with RADIUS called R in the
  unit.
- `USE SHAPES, ONLY: POINT, STEPS => MOVES` gives only the entities
  listed, each by a name, a rename, a generic name, `OPERATOR(op)`, or
  `ASSIGNMENT(=)`.

Several USE statements for one module in a unit are combined, and one
without ONLY gives everything. USE statements come first in a unit, before
IMPLICIT, and the IMPLICIT rules of a module are not passed to its users.
A name that a USE gives belongs to the unit. It hides a name of the host
with the same spelling, and the unit cannot declare it again (no type
statement, DIMENSION, DATA, or SAVE for it, `%FORT-E-USEATTR`; no COMMON or
EQUIVALENCE, `%FORT-E-USECOMMON`), though it can put it in a NAMELIST
group. A module can use other modules, and pass on what they give it. A
module can be used in a main program, a subprogram, a module procedure, an
internal procedure, or an interface body, which is how an interface body
reaches the types of a module. A module cannot use itself, directly or
through others (`%FORT-E-MODCYCLE`), and in one file a module must come
before its users (`%FORT-E-MODLATER`).

**One name from two modules.** Two USE statements can give the same local
name. If both reach the same entity (module M passes on the X of module J,
and the unit uses both J and M), it is one name. If they reach different
entities, the unit still compiles, as long as it never uses the name:

```text
%FORT-E-USEAMBIG, N can't be referenced here: the modules A and B each give an entity of that name
  at line 10 of DUA1:[WORK]AMB.F90;1
    print *, n
  -----------^
```

A rename or an ONLY list resolves the conflict. Generic names are
different. Generic names (or operators) with the same name from several
modules become one generic name, whose specific procedures must all be
distinguishable by their arguments in the unit that combines them
(`%FORT-E-GENERICAMBIG` at the USE).

**PUBLIC and PRIVATE** (sections 5.1.2.2, 5.2.3, and 4.4.1 of the
standard), only in a module. Every name of a module is public unless the
module specifies `PRIVATE` alone, which makes the default private. Then
`PUBLIC :: list` and `PRIVATE :: list` (or the attributes, as in
`REAL, PRIVATE :: SCALE`) set the access of names one by one. The names
can include a generic name, `OPERATOR(op)`, and a name that the module
itself has from another module, which it then passes on or keeps to
itself. A private name belongs to the module and its procedures alone
(`%FORT-E-ONLYPUBLIC` for one in the ONLY list of a user). A private
specific procedure of a public generic name can still be called through
the generic name, as `SHIFT_BOTH` is above. A public entity cannot be of a
private type, and a public module procedure cannot have an argument or a
value of one (`ACCESSTYPE`, `ACCESSPROC`). `TYPE, PRIVATE :: T` makes a
type private. A `PRIVATE` statement inside the definition of a public type
makes its components private: users can declare, assign, and pass its
objects, but cannot name a component or use its constructor
(`%FORT-E-COMPPRIVATE`).

**Generic names and operators from modules.** An `INTERFACE name`,
`INTERFACE OPERATOR(op)`, or `INTERFACE ASSIGNMENT(=)` block in a module
names its module procedures with `MODULE PROCEDURE`. A user can do the same
for module procedures that it uses, to make generic names of its own.
Interface bodies in a module describe external procedures, as anywhere
else.

**Module files and separate compilation.** Compiling a module writes its
*module file*, `NAME.F90$MOD`, a Fortran text of what its users can reach.
The file is written in the default directory (where the object goes), or
in the directory that `/MODULE=directory` names. A module file that would
be unchanged is left as it is, so its date (or, on a volume, its version)
shows when the module last changed for its users. A compilation with an
error writes no module file, but a compilation with `/NOOBJECT` does write
one.

A `USE` finds a module earlier in the same compilation, or else its module
file. It looks in these places, in order:

1. the `/MODULE` directory (or the default directory);
2. the directory of the first source file;
3. each directory of `/MODULE_PATH=(directory,...)`, or, without it, each
   translation of the logical name `FORT$MODULES`;
4. the govax definition modules (see below).

On the host, the name of a file is tried first in the case of the file
type of the source, then in the other case. A module must be compiled
before its users, and `%FORT-E-MODNOTFOUND` names every file that the
compiler looked for:

```text
$ FORTRAN SHAPES
$ FORTRAN/MODULE_PATH=([LIB]) PROG
$ LINK PROG,SHAPES
```

**Definition modules to USE.** Each govax definition module (in the table
in [section 4](#4-source-form-directives-and-include)) is also a module,
named `STARLET_` followed by the name of the definition module without its
`$`. `USE STARLET_SSDEF` gives what `INCLUDE '($SSDEF)'` gives, and ONLY
and renames work as for any module. No file holds these modules: when no
directory has a module file of the name, the compiler generates the text
of the module from the definition module. They have no object to link.

```fortran
program now
  use starlet_ssdef
  use starlet_syssrvnam, only: sys$gettim
  integer :: status, time(2)
  status = sys$gettim(time)
  if (status /= ss$_normal) call lib$signal(%val(status))
end program now
```

What the users of a module can reach includes its external procedures:
those with only an `EXTERNAL` statement or attribute
(`INTEGER, EXTERNAL :: TWICE`), as well as those with interface bodies.

The object of a user refers to the *stamp* of the module, a global symbol
`$MOD$NAME.nnnnnnnn` made from the digest of its module file. The object of
the module defines the stamp when the module has variables or procedures.
If an old object of a user is linked with the object of a module that was
since compiled from a changed source, LINK reports the stamp as an
undefined symbol; compile the user again. A module and its users must
agree on `/G_FLOATING` when the module has a REAL\*8 or COMPLEX\*16 entity
(`%FORT-E-MODFORMAT`).

In a listing, a module has a storage map of its variables, each in the
section `$MOD$NAME` of the module, as for a common block. The map and cross
reference of a module procedure are headed `MODULE.PROCEDURE`, with a line
naming its global name if that had to be shortened (MACRO names have at
most 31 characters). The map and cross reference of a user show where each
use-associated name came from, and its cross reference has a row for each
module that its `USE` statements name. A name that a `USE` of a whole
module gave, and that the unit never mentions, has no row, as for a name
from a text library. A name that an `ONLY` list or a rename names has a
row:

```text
module shapes
  integer :: radius = 2
  real :: areas(3), spare
end module shapes
program prog
  use shapes, r => radius
  integer :: i
  do i = 1, 3
    areas(i) = 3.14159 * r * i
  end do
  print *, areas
end program prog
```

```text
Storage map for PROG, the main program
  R      INTEGER   $MOD$SHAPES+0  PROG.R      from SHAPES as RADIUS
  AREAS  REAL (3)  $MOD$SHAPES+4  PROG.AREAS  from SHAPES
  I      INTEGER   $LOCAL+0       PROG.I
  R7 is $H1: a value computed before a loop
  R6 is $R1: I, during a loop

Cross reference for PROG                    (D defined, A assigned, a blank is used)
  AREAS    REAL array from SHAPES         6D  9A  11
  I        INTEGER                        7D  8A  9
  R        INTEGER from SHAPES as RADIUS  6D  9
  SHAPES   module                         6
```

`SPARE` has no row, because `PROG` never mentions it.

A name that a module passes on from another module shows that too
(`from SHAPES, defined in GEOM`). `/WARNINGS=UNUSED` does not report the
public names of a module, which belong to its users, or the names that a
`USE` of a whole module gave. It does report a name that an `ONLY` list or
rename asked for and that nothing uses.

The other Fortran 90 procedure features are also in the listing:

- A generic name is `generic`, and `OPERATOR(.PLUS.)` and `ASSIGNMENT(=)`
  are rows of their own (`operator`, `assignment`). They are defined by
  their `INTERFACE` statements or by a `USE` (`from SHAPES`), and used
  wherever an operation or an assignment calls one of their procedures.
  That call counts as a use of the operator, not of the procedure: a
  specific procedure that a unit reaches only through a generic name or an
  operator has no row there.
- A module procedure, like an internal procedure, is defined in the cross
  reference of its host, on its `FUNCTION` or `SUBROUTINE` line.
- The attributes of each name follow its type, in the map and in the cross
  reference (`REAL, ALLOCATABLE (:)`, `REAL array, INTENT(IN), OPTIONAL`).
  The map gives the address of an allocatable array, an automatic array,
  or an array pointer as `descriptor at $LOCAL+24`, since what is stored
  there is the descriptor and not the elements.
- The cross reference of an internal or module procedure lists the names
  that it uses from its host, marked `from PROBE`, in the same way that the
  names from a `USE` are marked `from SHAPES`:

```text
Cross reference for PROBE.SHOW              (D defined, A assigned, a blank is used)
  I      INTEGER from PROBE                64A
  LINE   INTEGER from PROBE                65A  65   67
  W      REAL array, INTENT(IN), OPTIONAL  62D  63D  64   67
  SIZE   intrinsic                         63
```

The cross reference of the host also includes those lines, because they
mention its names.

### Pointers

**Pointers** (sections 5.1.2.7, 5.1.2.8, 6.3.2, 7.5.2, and 13.13.13 of the
standard). A variable with the POINTER attribute holds not a value but the
location of one: it *points at* a variable, its *target*. Wherever a value
or a variable is expected (in an expression, on the left of `=`, in an I/O
list, as an internal file, or as an actual argument), the pointer stands
for its target.

- `P => T` makes T the target of P.
- `NULLIFY (P)` makes P point at nothing (*disassociated*).
- `ASSOCIATED(P)` reports whether P points at anything, `ASSOCIATED(P, T)`
  whether it points at T, and `ASSOCIATED(P, Q)` whether P and the pointer
  Q point at the same thing.

```fortran
program aim
  integer, target :: n = 1, m = 2
  integer, pointer :: p, q
  p => n
  p = 5                      ! N is 5
  q => p                     ! Q points at N too
  p => m
  q = q + p                  ! N is 7
  print *, n, m, associated (q, n), associated (q, p)
end program aim
```

prints `7 2 T F`. A target must be one of these (`NOTTARGET` otherwise):

- a variable with the TARGET attribute, or an element, a substring, or a
  component of one;
- another pointer, whose target is taken.

The target must have the type, kind, and rank of the pointer, and for
CHARACTER, its length when both lengths are constants (`POINTERTYPE`). An
expression or the value of a function is not a target (`NOTTARGET`,
`POINTERFUNC`). `=>`, NULLIFY, and ASSOCIATED take a pointer itself
(`NOTPOINTER` for anything else). A pointer can be in a module or in
COMMON, can be AUTOMATIC, VOLATILE, or SAVEd, and can point at a record of
a derived type, whose components are then reached through it (`PP%X`). Its
only initial value is `NULL()`, by `=>` or DATA (see below). It cannot be
in a NAMELIST group or EQUIVALENCE (`POINTERATTR`). TARGET excludes
POINTER, and POINTER excludes ALLOCATABLE.

A pointer is the address of its target, a longword, or, for CHARACTER, a
descriptor of the length and address of its target. So `P => N` is a
`MOVAL`, `P = 5` is a `MOVL #5,@P`, and a pointer passed to an ordinary
dummy argument passes its target, at no cost. **Every pointer starts
disassociated**: the storage of a static pointer starts at zero, and a
pointer in a stack frame (in a RECURSIVE or AUTOMATIC unit) is cleared each
time its routine is entered. Fortran 90 leaves the status of a pointer
undefined until something sets it. govax follows the Fortran 95 rule by
choice, and a program that relies on it can behave differently with other
compilers. A pointer whose target was a local variable of a routine
becomes meaningless when that routine returns, as the standard specifies,
and nothing detects its use. In the storage map, the row of a pointer
shows `INTEGER, POINTER`.

An **array pointer** is declared with a colon for each dimension, as in
`REAL, POINTER :: V(:)` and `INTEGER, POINTER :: Q(:, :)` (`POINTERSHAPE`
for any other bound). Its shape, bounds, and elements are those of its
target, which can be a whole array, a section, or another array pointer:

```fortran
program rows
  integer, target :: m(3, 4)
  integer, pointer :: row(:), every(:, :)
  integer i
  m = reshape ((/ (i, i = 1, 12) /), (/ 3, 4 /))
  row => m(2, :)             ! the second row: 2 5 8 11
  every => m(:, ::2)         ! columns 1 and 3
  row = row * 10
  print *, lbound (row), ubound (row), sum (every)
  print *, m(2, :)
end program rows
```

prints `1 4 120`, then `20 50 80 110`. A pointer to a whole array, or to a
whole array component (`T%COORD`), has the bounds of that array. A pointer
to a section, or to a component of an array of records (`PATH%X`), has
bounds from 1 and the extents of the section (section 5.1.2.4.3 of the
standard). The rank of the target must be the rank of the pointer
(`POINTERTYPE`), and a section with a vector subscript is not a target
(`VECTORTARGET`). `P => P(N:1:-1)` is allowed, and reverses P.
`ASSOCIATED(P, T)` is true when P points at exactly the elements of T, in
the order of T (`P => A(:N)` is associated with A when N is the upper bound
of A), and never for a target with no elements.

Everywhere else, an array pointer is an array:

- its elements, sections, and whole value can be used in expressions,
  assignments, WHERE, and I/O lists;
- it can be the argument of LBOUND, UBOUND, SIZE, and SHAPE;
- it can be an actual argument to an assumed-shape dummy argument, which
  gets its descriptor, or to an explicit-shape one, which gets its elements
  one after another (copied there and back when they are not).

An array assignment whose two sides might overlap through a pointer
(`A = P`, with P perhaps pointing into A) is first computed into a
temporary.

An array pointer is a class NCA descriptor of its target, as an allocatable
array is (see [Dynamic arrays](#dynamic-arrays)), and `=>` fills it in;
nothing is copied. Its target can be a section, so its elements are found
through the stride of every dimension, as the elements of an assumed-shape
dummy argument are.

ALLOCATE of a pointer gives it a new target of its own, either a scalar
(`ALLOCATE (P)`, with no bounds) or an array with the bounds given
(`ALLOCATE (V(0:N))`). Whatever the pointer pointed at before is left
unchanged, so ALLOCATE of a pointer that is already associated is not an
error. (Keep the old target through another pointer, or it is lost.)
DEALLOCATE of a pointer releases its target and leaves the pointer
disassociated. The target must have been created by ALLOCATE, and must be
the whole of what ALLOCATE created.

- DEALLOCATE of a disassociated pointer is `%FOR-F-NOTALLOC` (FOR number
  302).
- DEALLOCATE of a pointer to anything else (a TARGET variable, an
  allocatable array, part of an allocated target, or a target already
  released through another pointer) is `%FOR-F-BADDEALLOC`, "the
  pointer's target was not made by ALLOCATE, or is not the whole of it"
  (FOR number 304, a govax condition). The standard leaves this case
  undefined, and most compilers do not check it.

STAT= works as for allocatable arrays. You can grow an array with
pointers:

```fortran
allocate (bigger(2 * n))
bigger(1:n) = v
deallocate (v)
v => bigger
```

A derived type can have **pointer components**, such as
`INTEGER, POINTER :: P` or `TYPE(NODE), POINTER :: NEXT` in its
definition, of any type in scope, including the type being defined. This is
how you build a linked list or a tree:

```fortran
program chain
  type node
    integer :: value
    type(node), pointer :: next
  end type node
  type(node), pointer :: head, new
  integer i
  nullify (head)
  do i = 1, 3
    allocate (new)
    new = node(i * 10, head)  ! the new node points at the old head
    head => new
  end do
  print *, head%value, head%next%value, head%next%next%value, &
           associated (head%next%next%next)
end program chain
```

prints `30 20 10 F`. A reference goes through each pointer component on
its way, so `HEAD%NEXT%VALUE` is the VALUE of the node that the NEXT of
HEAD points at. Such a component is a pointer like any other in `=>`,
NULLIFY, ASSOCIATED, ALLOCATE, and DEALLOCATE (`ALLOCATE (HEAD%NEXT)`).
Everywhere else it stands for its target, including as an actual argument
to an ordinary dummy argument (a recursive routine that walks a tree takes
`T%LEFT` as its node).

A structure constructor gives a pointer component a target (a TARGET
variable or a part of one, or a pointer), never a value. So a constructor
of such a type is never a constant, and intrinsic assignment of a record
copies its pointers, not their targets. No pointer component can follow a
part of a reference that has a rank: `NODES(:)%NEXT` names no array
(`POINTERRANKED`). An object of a type with a pointer component, at any
depth, cannot be an item of an I/O list, be in a NAMELIST group or
EQUIVALENCE, or be given an initial value (`POINTERPART`). Its components
that are not pointers can. A pointer component is laid out as a pointer
variable is, on a longword boundary in a naturally aligned type, and the
storage map shows it as `TYPE(NODE), POINTER`.

Pointer components also start disassociated. Storage that ALLOCATE creates
for a type with pointers in it (the target of a pointer, or the elements of
an allocatable array) is cleared. So are the pointers of records in a stack
frame, and of the elements of an automatic array, at each entry. Fortran 90
and 95 leave them undefined, and gfortran does not clear them. A program
that relies on this behavior, which is specific to govax, might not be
portable.

A pointer component can be an **array pointer**, with its shape deferred,
such as `INTEGER, POINTER :: V(:)` or `TYPE(NODE), POINTER :: KIDS(:)` (a
tree whose nodes point at an array of their children). It is an array
pointer in every way that a named one is: `H%V => A(2:9:3)`, `H%V(I)`,
`H%V(1:3)`, `SUM (H%V)`, `SIZE (H%V)` and the other inquiry functions,
`ALLOCATE (H%V(0:N))` (with the bounds in the list of the reference),
DEALLOCATE, NULLIFY, ASSOCIATED, and `H%V` as an actual argument to an
assumed-shape or an explicit-shape dummy argument. `T%KIDS(2)%KEY` is a
field of one record that it points at, and `T%KIDS%KEY` is the array of
that field of every record. Its storage in the record is its descriptor,
as for a named array pointer (20 bytes, plus 12 for each dimension), which
intrinsic assignment of the record copies. The storage map shows it as
`INTEGER, POINTER (:)`.

```fortran
program shelf
  type holder
    integer :: n
    integer, pointer :: v(:)
  end type holder
  type(holder) :: h
  integer, target :: data(6) = (/ 1, 2, 3, 4, 5, 6 /)
  h%v => data(2:6:2)
  h%v(2) = 0
  print *, size (h%v), h%v, data(4)
end program shelf
```

prints `3 2 0 6 0`.

A dummy argument can be a pointer, as in `REAL, POINTER :: A(:)`: a
**pointer dummy argument**. Its actual argument must then be a pointer of
the same type, kind, and rank, and of the same length when both are
constants (`POINTERARG`). The routine is given that pointer itself, so what
it does to its dummy argument (`=>`, NULLIFY, ALLOCATE, or DEALLOCATE), it
does to the pointer of the caller. That is how a routine grows an array of
its caller, or adds a node to a list of its caller:

```fortran
module lists
  type node
    integer :: value
    type(node), pointer :: next
  end type node
contains
  subroutine push (head, v)
    type(node), pointer :: head
    integer, intent(in) :: v
    type(node), pointer :: new
    allocate (new)
    new%value = v
    new%next => head
    head => new
  end subroutine push
end module lists
```

`CALL PUSH (LIST, 5)` puts a node at the front of LIST, and
`CALL PUSH (LIST%NEXT, 7)` puts one after its first node. A pointer dummy
argument can be OPTIONAL, but has no INTENT. A `CHARACTER(LEN=*)` pointer
dummy argument has the declared length of its actual argument. A routine
with a pointer or TARGET dummy argument can be called only through an
explicit interface: that of a module, an internal procedure, or an
interface block (`EXPLICITREQ`). An interface block must specify POINTER
and TARGET where the routine does (`INTERFACEDIFF`). The routine is given
the address of the pointer of the caller (its longword or its descriptor),
so nothing is copied in or back.

The value of a function can be a pointer, as with
`REAL, POINTER :: LARGEST` in the function: a **pointer result**. Inside
the function, it is a pointer like any other, given its association by
`=>`, ALLOCATE, or NULLIFY. It starts each call disassociated, so a
function that gives it no association returns a pointer to nothing. The
caller receives the association, not a value. Where a reference stands in
an expression, an argument, or an output list, it stands for the target,
and `P => F(X)` makes P point where the value of the function points.

```fortran
module picks
  real, target :: table(5) = (/ 3.0, 9.0, 4.0, 1.0, 7.0 /)
contains
  function largest ()
    real, pointer :: largest
    integer :: i
    largest => table(1)
    do i = 2, size (table)
      if (table(i) > largest) largest => table(i)
    end do
  end function largest

  function odds ()
    real, pointer :: odds(:)
    odds => table(1::2)
  end function odds
end module picks

program pick
  use picks
  real, pointer :: big
  big => largest ()
  big = 0.0
  print *, largest (), sum (odds ())
end program pick
```

prints `7.000000       14.00000`: BIG pointed at the 9.0, which became
0.0. A function whose value is a pointer can be called only through an
explicit interface (`EXPLICITPOINTER`), and an interface block must specify
POINTER where the function does (`INTERFACEDIFF`). An ENTRY in such a
function is a pointer of the same type (`ENTRYVALUE`). ASSOCIATED accepts
such a reference as either argument: `ASSOCIATED (LARGEST ())` reports
whether it points anywhere. The address of a scalar pointer is returned in
R0, and the descriptor of a CHARACTER pointer in R0 and R1. The descriptor
of an array pointer is returned through a hidden first argument, the
address of a class NCA descriptor owned by the caller, which the function
fills in. An array assignment whose value is reached through a pointer
function, as in `X(4:6) = EVENS(X)`, goes through a temporary, since the
value of the function might be part of X.

**NULL()**, from Fortran 95, is a disassociated pointer of the type, kind,
and rank of the pointer that it is given to. It can therefore stand only
where the value of a pointer is expected (`NULLPLACE` anywhere else).

- `P => NULL()` is the same as `NULLIFY (P)`.
- `INTEGER, POINTER :: P => NULL()` and `DATA P /NULL()/` give P that
  initial value. (Anything else after `=>` in a declaration is
  `POINTERINIT`, and anything else in DATA for a pointer is
  `POINTERATTR`.) Like any initial value, it gives P the SAVE attribute,
  so P is static even in a RECURSIVE unit.
- `NULL()` in a structure constructor leaves its pointer component
  disassociated, as in `NODE(5, NULL())`.
- A pointer dummy argument given `NULL()` gets a disassociated pointer of
  its own kind, which the routine can change; the caller keeps none of the
  changes.

```fortran
type(node), pointer :: head => null()
...
head = node(1, null())
call walk(null(), count)    ! COUNT is 0
```

The one argument of NULL, MOLD, is a pointer of any association status,
and specifies which kind of pointer is meant. Where the context also
specifies it, the two must agree (`POINTERTYPE`). MOLD is needed in a
reference by a generic name, as in `CALL DESCRIBE (NULL (Q))`, when the
specific procedures of the generic name differ only in their pointer dummy
arguments. Without MOLD, `NULL()` fits each of them (`NULLMOLD`). Under
`/NOF90`, NULL is the intrinsic function only where the value of a pointer
is expected, and elsewhere a name of the program, as in VAX FORTRAN. Every
pointer already starts disassociated in govax (see above), so `=> NULL()`
costs nothing. It states the intent of the program in Fortran 95 terms,
and other compilers require it.

**What TARGET is for.** A pointer can point only at a TARGET, a part of
one, memory that ALLOCATE created, or the target of another pointer, and
only at a value of its own type. So under `/OPTIMIZE`, a store through a
pointer is assumed to change only these:

- a TARGET of the type of the pointer (or a record holding a component of
  that type, or the other way round);
- anything that shares the storage of a TARGET by EQUIVALENCE;
- the target of another pointer of such a type;
- anything in COMMON, which another unit might have declared a TARGET.

The variables of a module are judged by their own attributes. Every other
variable, and every dummy argument without TARGET (which the standard
forbids changing through a pointer while it is the dummy argument), can
stay in a register across the store:

```fortran
integer, pointer :: p
integer :: k
...
do i = 1, n
  p = p + k        ! K stays in a register; were it a TARGET, it couldn't
end do
```

A CHARACTER pointer can point at text of any length, so every CHARACTER
TARGET can be reached by one. Any call can change the target of any
pointer.

### Fortran 95

Fortran 95 (ISO/IEC 1539-1:1997) is a small revision of Fortran 90. It
adds a few new statements and procedures, makes some rules explicit, and
declares some old features obsolescent or deleted. govax compiles its
additions in the same compiler and under the same `/F90` setting, and
nothing about a Fortran 90 or VAX FORTRAN program changes. Each addition is
described with the part of the language that it belongs to:

| Fortran 95 adds | Described under |
| --- | --- |
| The FORALL statement and construct | [Arrays as values](#arrays-as-values) |
| WHERE inside WHERE, `ELSEWHERE (mask)`, named WHERE constructs | [Arrays as values](#arrays-as-values) |
| Zero-sized explicit-shape arrays, `REAL A(5:1)` | [Arrays as values](#arrays-as-values) |
| MAXLOC and MINLOC with `DIM=` | [Arrays as values](#arrays-as-values) |
| PURE procedures, and PURE functions in a declaration's bounds and lengths | [Procedures and interfaces](#procedures-and-interfaces) |
| ELEMENTAL procedures, elemental defined operators and assignment | [Procedures and interfaces](#procedures-and-interfaces) |
| `END INTERFACE` naming its generic specification | [Procedures and interfaces](#procedures-and-interfaces) |
| Default initialization of a derived type's components | [Derived types](#derived-types) |
| `NULL()`, and `=> NULL()` in a declaration | [Pointers](#pointers) |
| CEILING's and FLOOR's `KIND=`, `CALL CPU_TIME` | [The intrinsic procedures](#the-intrinsic-procedures) |
| The zero widths `I0`, `B0`, `O0`, `Z0`, `F0.d`; `!` comments in namelist input | [Input and output](#input-and-output) |
| Its obsolescent and deleted features under `/STANDARD=F90` | [section 3](#3-the-fortran-command) |

FORALL, PURE, ELEMENTAL, the new forms of WHERE, the name on
`END INTERFACE`, default initialization, the new keywords of the intrinsic
functions, and `NULL()` where the value of a pointer is expected are also
compiled under `/NOF90`, so a fixed-form VAX FORTRAN unit can use them.
VAX FORTRAN gave none of those texts a meaning. Zero-sized arrays, zero
widths, and namelist comments are supported only under `/F90`. To VAX
FORTRAN, `A(5:1)` is `BOUNDORDER`, `I0` is a field too narrow for any value
(`OUTCONERR`), and a `!` in namelist input is `SYNERRNAM`, and a program
compiled with `/NOF90` still gets those results. `CPU_TIME`, like the other
Fortran 90 intrinsic subroutines, is intrinsic under `/F90` or by an
`INTRINSIC` statement. `/STANDARD=F90` judges a program by Fortran 90 with
the Fortran 95 additions, so it flags none of them. `/STANDARD=F77` flags
each one as an extension.

A word that the compiler does not recognize before `FUNCTION` or
`SUBROUTINE`, as in the Fortran 2008 `IMPURE ELEMENTAL SUBROUTINE S(X)`, is
`%FORT-E-UNRECPREFIX`. The rest of the line is still read as the header,
so the unit and its other prefixes are kept, and only that line is in
error.

`testdata/fortran90/modules/colony` uses the Fortran 95 additions
together. It is Conway's Life on a torus:

- its cells are a type with default values, set from a letter by an
  elemental defined assignment;
- it is stepped by an ELEMENTAL function of the whole board;
- it is counted by PURE functions inside FORALL;
- it is reported through a WHERE in a WHERE, MAXLOC with `DIM=`, `I0`, and
  `F0.2`;
- each colony is read as a NAMELIST group with comments.

gfortran `-std=f95` prints what govax prints.

### fcalc: a complete program

fcalc, the calculator described in
[FCALC, a calculator](USERS-GUIDE.md#fcalc-a-calculator) (section 6.6 of the
user's manual), is the govax example of a complete Fortran 90 program. It
has about 11,000 lines in 15 modules and a main program, each file one
unit. It is written for a reader learning Fortran 90 and numerical
programming, and is commented for that reader. Its sources are on the
system volume in `SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]`, with the procedure
that builds it, `BUILDFCALC.COM` (see
[Appendix E](USERS-GUIDE.md#appendix-e-customizing-the-system-from-source) of
the user's manual). Each module is compiled before the modules that USE
it, since compiling a module writes the module file, `NAME.F90$MOD`, that
a later compilation reads:

| File | What it holds | What it shows of Fortran 90 |
| --- | --- | --- |
| `FCPLATFORM.F90` | What differs between systems: the foreign command's text, whether input is a terminal, carriage control, HELP | Calling LIBRTL and LBRSHR from Fortran 90; a module procedure passed as a dummy procedure |
| `FCKINDS.F90` | The kinds and limits every module shares | `SELECTED_REAL_KIND`, `HUGE`, `TINY`, `EPSILON`; the note on modules and IMPLICIT NONE that starts the tour |
| `FCMESSAGES.F90` | Output and the messages, in VMS's form | Module data, PRIVATE, CHARACTER constants, internal files |
| `FCVALUES.F90` | A VALUE (a complex number and an error), its arithmetic, guarded so nothing traps | A derived type past 8 bytes, generic names, defined operators |
| `FCARRAYS.F90` | Scalars, vectors, and matrices, an array through a POINTER component | Pointer components, ALLOCATE and DEALLOCATE, and a rule of ownership where Fortran 90 has no destructors |
| `FCLEXER.F90` | The lexer: a line into tokens | The character intrinsics, SELECT CASE |
| `FCTREE.F90` | Expressions as trees, and the recursive descent parser | Recursive types, RECURSIVE functions, pointer results |
| `FCSYMBOLS.F90` | Variables and functions in binary search trees | Pointer dummies, USE ONLY and renames, LLT and LGT |
| `FCFUNCS.F90` | The built-in functions: elementary, special (gamma, erf, Bessel), and of lists | MTHRTL through the intrinsics, array constructors, assumed-shape arrays, SUM, PACK |
| `FCPOLY.F90` | Polynomials' roots (by the Durand-Kerner method), `poly`, `polyval` | RESULT variables, pointer arrays a callee allocates and its caller deallocates |
| `FCMATRIX.F90` | The matrix functions: products, LU solve, inverse, determinant, eigenvalues | MATMUL, TRANSPOSE, sections with strides, CSHIFT, RESHAPE |
| `FCEVAL.F90` | The evaluator, walking a tree to its value | RECURSIVE, automatic arrays, OPTIONAL and keyword arguments, INTENT |
| `FCNUMERIC.F90` | SOLVE, INTEGRATE, DIFF, ROOTS | Allocatable arrays, internal procedures, construct names with EXIT and CYCLE |
| `FCPLOT.F90` | TABLE and PLOT | Run-time CHARACTER lengths, REPEAT, MINVAL and MAXVAL with MASK= |
| `FCSTATE.F90` | SAVE, LOAD, `@`, LOG | OPEN's STATUS='REPLACE', ACTION=, POSITION='APPEND', INQUIRE, IOSTAT=, DATE_AND_TIME |
| `FCALC.F90` | The main program: the prompt, the command words | ADVANCE='NO', SIZE=, EOR= |

The build is three commands for each file, then one LINK:

```text
$ FORTRAN/G_FLOATING FCPLATFORM
$ ...                              ! and so on, FCKINDS through FCALC
$ LINK/EXECUTABLE=FCALC FCALC,FCPLATFORM,FCKINDS,FCMESSAGES,FCVALUES,-
_$ FCARRAYS,FCLEXER,FCTREE,FCSYMBOLS,FCFUNCS,FCPOLY,FCMATRIX,FCEVAL,-
_$ FCNUMERIC,FCPLOT,FCSTATE
```

`/G_FLOATING` matters. The fcalc kind, `SELECTED_REAL_KIND(15, 300)`, is
REAL\*8 in G_floating, the counterpart of IEEE double precision. Under
D_floating, whose REAL\*8 reaches only 1E38, the same request is REAL\*16,
H_floating, which is twice the size and slower. Every operation and
function checks its operands before the machine could overflow, divide by
zero, or encounter a reserved operand, and treats a value below the
smallest as zero. So the VAX, which traps where an IEEE machine gives an
infinity, and gfortran on an IEEE host compute the same values, shown to
12 digits by default.

fcalc was built in every mode that the govax compiler has (`/OPTIMIZE`
both ways, `/RECURSIVE` both ways, both paging modes, `/CHECK=ALL`, and
`/DEBUG`), and each build printed the same output for each of its eleven
test scripts. `/LIST/CROSS_REFERENCE`, `/STANDARD=F90`, and
`/WARNINGS=ALL` were run on every module. Each of the few messages that
remain is deliberate:

- VMS extensions in `FCPLATFORM`;
- internal procedures that declare local variables of their own, hiding a
  name of the host;
- a variable that is read only to discard the rest of a line that is too
  long.

A debugger session breaks in the fcalc evaluator at each level of the
recursion of a user function, and examines expression trees through their
pointers (`FN%BODY%KID%OP`).

### Compatibility with gfortran and VMS

**gfortran.** A Fortran 90 program that keeps to the standard and names
its kinds by what it needs ([Portable programs](#portable-programs)) also
compiles under gfortran with `-std=f95`. It prints the same lines, except
where the standard leaves a choice to the processor. Every program of
`testdata/fortran90` was built in this way, except those unique to govax
(those that call VMS, or that test choices that only govax makes). So was
fcalc, with only `FCPLATFORM.F90` changed: gfortran has no
LIB$GET_FOREIGN, and the gfortran version of the file is
`internal/fcalc/src/gfortran/fcplatform.f90`. Every line of every script,
and every file that it writes, is the same, whether built plainly,
optimized, or with every run-time check that gfortran has and its traps
on.

**VMS.** You move a Fortran 90 program to a real VMS system as you move a
FORTRAN-77 one ([section 11](#11-a-large-program-and-running-on-vms)):
take its `.MAR` files and the FTNRTL sources, and build FTNRTL and the
program with the VMS MACRO and LINK. No Fortran 90 compiler is needed
there, and none existed for the VAX. Module files are not needed, since
they matter only to the compiler. On VMS 7.1, this was done for every
program of `testdata/fortran90`, compiled with and without the optimizer
and `/RECURSIVE`, and for fcalc in four builds, under the VMS LIBRTL,
MTHRTL, and RMS. Every program built with no message, and every run
printed what the govax run prints, including the eleven fcalc scripts and
the files they wrote. fcalc was the first program to run all of the
Fortran 90 code in FTNRTL (ALLOCATE, pointers, nonadvancing and namelist
I/O, the new intrinsic functions) on a real VAX. `testdata/f90r/README.md`
describes the procedure.

### Fortran 90 features not yet supported

A Fortran 90 feature that the compiler does not yet support draws
`%FORT-E-NOTIMPL` where it appears, naming the feature:

```text
%FORT-E-NOTIMPL, a CHARACTER pointer whose length isn't constant is not implemented
  at line 3 of DUA1:[WORK]BAD.F90;1
    character(len=n), pointer :: p
  -------------------------------^
```

| What | Instead |
| --- | --- |
| A CHARACTER pointer whose length is known only when the program runs | A `CHARACTER(LEN=*)` pointer dummy is there, or a constant length |
| ENTRY in a module procedure | An internal or external procedure's ENTRY, or two module procedures |
| A module whose module file would give one type two names, an external procedure that is a specific of two of its generic names, or a COMMON block both it and a module it uses declare | `%FORT-E-NOTIMPL` when the module compiles |
| A module's defined operators in a fixed-form `/NOF90` unit | VAX FORTRAN reads `A.B.C` as a field; compile the unit `/F90` |
| A CHARACTER array constructor whose first value's length is known only when the program runs and isn't a variable's, an array's, or a concatenation of them | Put the value in a variable first |
| A CHARACTER array expression of a length known only when the program runs, not made of names, as an actual argument | The same |
| A name an internal procedure's declarations use that its host uses only in its executable statements | Declare the name in the host |
| An assumed-shape array as `%LOC`'s, `%REF`'s, or a system subroutine's argument | Pass an element, or an explicit-shape copy |
| TRANSFER to a `MOLD` that is a CHARACTER array expression of a length known only when the program runs, not a name, a section, a substring, or a constructor | A MOLD of constant length, or a name |
| A NAMELIST object deeper than 8 levels of arrays and derived types, or with more than 15 dimensions in all | FTNRTL's limits; `%FORT-E-NOTIMPL` |
| In a FORALL, a WHERE of more than one assignment whose assignments change what its masks read and overlap what they assign | Split the WHERE, its mask computed into an array of its own first |

Without `/CHECK=POINTERS` ([section 3](#3-the-fortran-command)), the target
of a disassociated pointer is at address 0, and using it is an access
violation. All of the Fortran 95 additions are supported
([Fortran 95](#fortran-95)). The additions of later standards are not,
among them procedure pointers, bounds remapping (`P(1:N) => A`), and
IMPURE (`%FORT-E-UNRECPREFIX`).
