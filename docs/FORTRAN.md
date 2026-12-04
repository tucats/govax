# govax FORTRAN User's Manual

This is the user's manual for FORTRAN on govax: the FORTRAN command, the
language it compiles (VAX FORTRAN V5.0, and Fortran 90 and 95), FTNRTL,
the run-time library, and how to optimize, debug, and run what it builds.
It is a companion to the [govax User's Manual](MANUAL.md), which describes
the rest of the system (DCL, files and volumes, MACRO-32, LINK, LIBRARY,
RUN, and the debugger), and to [Inside govax's FORTRAN](FORTRAN-INTERNALS.md),
which describes how the compiler and FTNRTL work.

The examples in this manual were run on govax, and the output shown is
what govax printed (sometimes shortened, where `...` shows).

## Contents

1. [A first program](#1-a-first-program)
2. [What the compiler accepts](#2-what-the-compiler-accepts)
3. [The FORTRAN command](#3-the-fortran-command)
4. [Source lines](#4-source-lines)
5. [The MACRO file](#5-the-macro-file)
6. [FTNRTL, the run-time library](#6-ftnrtl-the-run-time-library)
7. [Differences from VAX FORTRAN](#7-differences-from-vax-fortran)
8. [Calling VMS from FORTRAN](#8-calling-vms-from-fortran)
9. [What /OPTIMIZE does](#9-what-optimize-does)
10. [Debugging a compiled program](#10-debugging-a-compiled-program)
11. [A large program, and a real VMS](#11-a-large-program-and-a-real-vms)
12. [Recursive and reentrant routines](#12-recursive-and-reentrant-routines)
13. [Fortran 90](#13-fortran-90)
    - [Source form and spellings](#source-form-and-spellings)
    - [Declarations and kinds](#declarations-and-kinds)
    - [The intrinsic procedures](#the-intrinsic-procedures)
    - [Writing for any processor](#writing-for-any-processor)
    - [Control constructs](#control-constructs)
    - [Arrays as values](#arrays-as-values)
    - [Procedures and interfaces](#procedures-and-interfaces)
    - [Derived types](#derived-types)
    - [Input and output](#input-and-output)
    - [Dynamic arrays](#dynamic-arrays)
    - [Modules](#modules)
    - [Pointers](#pointers)
    - [Fortran 95](#fortran-95)
    - [fcalc, a whole program](#fcalc-a-whole-program)
    - [On gfortran and on VMS](#on-gfortran-and-on-vms)
    - [What Fortran 90 isn't here](#what-fortran-90-isnt-here)

---

govax has a FORTRAN compiler. It accepts VAX FORTRAN V5.0, FORTRAN-77 with
DEC's extensions, as the 1988 *VAX FORTRAN Language Reference Manual*
describes it. It writes an object module, as VAX FORTRAN does, which
`LINK` links against FTNRTL, govax's FORTRAN run-time library:

```text
$ FORTRAN SQUARES          ! SQUARES.FOR -> SQUARES.OBJ
$ LINK SQUARES             ! SQUARES.OBJ + FTNRTL.EXE -> SQUARES.EXE
$ RUN SQUARES
```

The compiler's own output is MACRO-32, which the FORTRAN command
assembles with govax's MACRO as it goes. `/MACRO` keeps that MACRO-32
as a file, `SQUARES.MAR`, to read beside the program
([section 5](#5-the-macro-file)) or to assemble by hand.

The goal is programs that compile and run correctly, as the manual
defines the language and its run-time behavior. Matching DIGITAL's
compiler's object code, messages, or listings is not a goal.

**What it does.** The compiler reads every statement of the language and
gives every declaration its meaning and its storage. It compiles every
expression in every type with every intrinsic function, all of the language's
control statements and subprograms, and every I/O and file statement, with
FORMAT checked as it compiles. FTNRTL runs formatted input and output, with
every edit descriptor and variable format expressions, list-directed, namelist,
and unformatted input and output, sequential, direct, and keyed access, on
sequential, relative, and indexed files through OPEN (USEROPEN= too), CLOSE,
INQUIRE, REWIND, BACKSPACE, ENDFILE, DEFINE FILE, FIND, REWRITE, DELETE, and
UNLOCK ([section 2](#2-what-the-compiler-accepts)). DEC's data extensions compile too, structures and records among them, and
a program can use VMS as VMS programmers did: definition modules, system services
and RTL routines, condition handlers, ASTs, exit handlers, and the system
subroutines ([section 8](#8-calling-vms-from-fortran)). The compiler optimizes what it writes by default
([section 9](#9-what-optimize-does)), and has listings, cross references, run-time checks ([section
3](#3-the-fortran-command)), and the debugger ([section 10](#10-debugging-a-compiled-program)). From a later DEC FORTRAN it adds
recursive routines, which ASTs and handlers may also enter while they run ([section
12](#12-recursive-and-reentrant-routines)). The language's largest omission is DICTIONARY ([section 7](#7-differences-from-vax-fortran)). The same compiler
also compiles Fortran 90: free source form, kinds, array expressions, dynamic arrays,
derived types, modules, pointers, interfaces, and Fortran 90's intrinsic procedures and
I/O, in programs that may mix both languages ([section 13](#13-fortran-90)).

**How far it can be trusted.** A real program, DUNGEON, compiles and plays on
govax, and the same game on another compiler and on VMS itself printed the
same lines ([section 11](#11-a-large-program-and-a-real-vms)). A Fortran 90 program of 11,000 lines, fcalc, the
calculator govax ships, prints the same lines on govax, under gfortran, and
on VMS 7.1 ([section 13](#13-fortran-90)). [Inside govax's FORTRAN](FORTRAN-INTERNALS.md) is a tour of how the
compiler works.

| To learn about | See |
| --- | --- |
| Compiling and running a program | [1](#1-a-first-program) |
| The language as compiled | [2](#2-what-the-compiler-accepts) |
| The command's qualifiers | [3](#3-the-fortran-command) |
| Source forms, INCLUDE, directives, definition modules | [4](#4-source-lines) |
| Reading the MACRO file | [5](#5-the-macro-file) |
| The run-time library | [6](#6-ftnrtl-the-run-time-library) |
| What's missing, and where govax chose | [7](#7-differences-from-vax-fortran) |
| System services, RTL routines, handlers, ASTs | [8](#8-calling-vms-from-fortran) |
| The optimizer | [9](#9-what-optimize-does) |
| The debugger | [10](#10-debugging-a-compiled-program) |
| A large program, and a program on VMS | [11](#11-a-large-program-and-a-real-vms) |
| Recursive routines, and routines ASTs can enter | [12](#12-recursive-and-reentrant-routines) |
| Fortran 90: the language, what isn't there, and fcalc, a whole program | [13](#13-fortran-90) |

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

Compiled, linked, and run (FORTRAN and LINK say nothing when all is
well):

```text
$ FORTRAN AVERAGE
$ LINK AVERAGE
$ RUN AVERAGE
Mean:   3.750000
```

The compiler checks the units of one file against each other. Without
`MEAN` in the main program's REAL statement, its first letter would make
it an INTEGER function there:

```text
$ FORTRAN AVERAGE
%FORT-E-FUNCTYPE, the function MEAN is REAL (line 8), but is used here as INTEGER
  at line 5 of DUA1:[WORK]AVERAGE.FOR;1
        PRINT *, 'Mean:', MEAN(V, 4)
  ------------------------^
%DCL-E-FORERRORS, 1 error(s) compiling DUA1:[WORK]AVERAGE.FOR;1; no object or MACRO file written
```

A program may be several files, each compiled on its own.
They share data through common blocks: a block of one name is the same
storage in every unit that declares it, whatever names each gives its parts,
and a block's initial values may come from a BLOCK DATA in a file of its own.
EXTERNAL says the program needs that unit, which no code calls. With these
three files,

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

```text
$ FORTRAN STORE,SHOW,START
$ LINK STORE,SHOW,START
$ RUN STORE
          7   2.500000       2.500000       2.500000
```

More programs are in govax's `testdata/fortran` directory, each with the
output it prints, and programs of several files in its `modules` directory.

## 2. What the compiler accepts

- **Program units:** a main program, with or without a PROGRAM statement;
  SUBROUTINE; FUNCTION of any type, typed in its statement, by a type
  statement, or by its name's first letter, a CHARACTER one of a fixed
  length or `CHARACTER*(*)`, taking its length from the unit that references
  it; ENTRY in a SUBROUTINE or FUNCTION, each entry point with a dummy
  argument list of its own (a function's of any types that can share a
  value, section 6.2.4.1 of the language manual); `*` alternate returns in
  a SUBROUTINE's or ENTRY's dummy list; BLOCK DATA, named or not, which holds declarations
  and initial values for named common blocks; END. A file may hold several
  units.
- **Declarations:** type statements of every type and length (BYTE;
  LOGICAL `*1`, `*2`, `*4`; INTEGER `*2`, `*4`; REAL `*4`, `*8`, `*16`;
  DOUBLE PRECISION; COMPLEX `*8`, `*16`; DOUBLE COMPLEX; CHARACTER`*n`,
  `*(expr)`, and `*(*)` for a dummy argument, a function's own name, or a
  PARAMETER constant), and
  DIMENSION and VIRTUAL, of variables and arrays of up to seven dimensions
  with constant bounds (a lower bound with a colon, `V(0:9)`; a bound may
  be a constant expression, and a REAL one is truncated); a dummy array's
  last upper bound may be `*`, as in `A(3,*)`. A dummy array may be
  adjustable, `A(M,N)` or `X(-I/2:I/2,J)`, with bounds from dummy arguments
  or variables in common blocks, computed once each time the subprogram is
  entered, and may have an assumed size too, `A(1:N,1:*)`, and a passed
  length, `CHARACTER*(*) A(N)`. An entry point computes the bounds of the
  arrays its own list defines: those in its list whose bounds use only its
  other dummy arguments and common variables.
  COMMON, blank and named: units that declare a block of one name share its
  storage, each with names of its own, laid out in order with no gaps, and
  the block is as long as the longest declaration. EQUIVALENCE, with arrays,
  elements (a multidimensional array's by one subscript, its element number,
  too), and substrings: it may lengthen a common block at its end, never
  before its start. SAVE is accepted and checked; it changes nothing, since
  every variable keeps its value from call to call. EXTERNAL says a name is
  a routine outside the unit, even one with an intrinsic function's name
  (and naming a BLOCK DATA makes LINK find it in a library); INTRINSIC says
  it is FORTRAN's own. Either name as an argument passes the routine (below).
  Every variable gets its storage, and names of every type can be used in
  statements. Undeclared names have the implicit
  types: I to N INTEGER, the rest REAL, unless IMPLICIT says otherwise;
  with IMPLICIT NONE every name must be declared. The statements must
  come in the order the language sets (IMPLICIT, then the other
  declarations, then statement function definitions, then the executable
  statements).
- **Initial values:** DATA, with implied-DO lists and repeat counts
  (`DATA (B(I), I=1,10,2) /5*1/`), and values in slashes in a type statement
  (`INTEGER M(3)/1, 2*7/`). Numbers are converted to the item's type; octal
  and hexadecimal constants are extended or cut on the left; character and
  Hollerith constants, for a number too, are padded with blanks or cut on the
  right; an integer from 0 to 255 is a CHARACTER\*1 item's code. Any named
  common block may be initialized from any unit, but not blank common, dummy
  arguments, or a byte twice in one file. Two separately compiled modules
  initializing one byte of a block get whatever LINK leaves, the last one's.
- **Arguments:** a CALL or a function reference passes a number by reference
  and a CHARACTER value by descriptor. An argument may be left out, `CALL
  S(A, , B)` or `STATUS = SYS$GETSYIW(,,,LIST,IOSB,,)`, which passes a longword 0
  (`F(,)` has two null arguments, `F()` none); a subscript, an intrinsic function's
  argument, or a statement function's may not. A name in an EXTERNAL or INTRINSIC
  statement passes the routine, which the routine given it calls through its
  dummy argument, `CALL P(X)` or `Y = F(X)`, of any type, with alternate returns,
  and passes on, in an EXTERNAL statement or after a call of it; a CHARACTER
  function goes with the length the passing unit declares, so a dummy declared
  `CHARACTER*(*) F` is that long. A Hollerith constant, `4HABCD`, passes its bytes
  by reference, for a numeric dummy argument. `%VAL(X)` passes a value as a
  longword (an integer or logical one shorter than that sign-extended, or a
  REAL\*4), `%REF(X)` by reference (a CHARACTER value's text), `%DESCR(X)` by
  descriptor, as Table 6-1 of the language manual allows, for routines not written
  in FORTRAN; `%LOC(X)` is the INTEGER\*4 address of a variable, array, element,
  substring, or procedure, in any expression, and 0 for a null argument. A FORTRAN
  routine is an ordinary procedure of the VAX calling standard, so it can also be
  a condition handler, an AST routine, or what `LIB$CALLG` calls.
- **Constants:** PARAMETER in both forms: `PARAMETER (N=10)`, where N has
  its declared or implicit type and the value is converted to it, and
  `PARAMETER N=10`, where N has its value's type. A value is a constant
  expression of any type, using `+ - * /`, `**` with an INTEGER exponent,
  `//`, the relational and logical operators, and MIN, MAX, ABS, MOD,
  ICHAR, NINT, DIM, DPROD, CMPLX, CONJG, IMAG, IAND, IOR, IEOR, NOT,
  ISHFT, LGE, LGT, LLE, LLT, and CHAR of constants. A constant's name may
  be used in declarations and statements.
- **Expressions:** INTEGER, REAL, COMPLEX, LOGICAL, and character constants;
  `+ - * /` and unary minus, on INTEGER, REAL, and COMPLEX of every length
  (REAL\*4 F_floating, REAL\*8 D_floating or with `/G_FLOATING` G_floating,
  REAL\*16 H_floating; COMPLEX\*8 a pair of F_floating values, COMPLEX\*16 of
  D_floating or G_floating ones), mixed by the usual conversions (INTEGER
  division truncates; two INTEGER\*2s are computed in a word, and a word that
  overflows wraps; a REAL\*4 beside a REAL\*8 is widened exactly, and a
  REAL\*8 assigned to a REAL\*4 rounded; a number beside a COMPLEX is its real
  part, with an imaginary part of 0.0, and a COMPLEX assigned to a number gives
  its real part; a COMPLEX\*8 beside a REAL\*8 is a COMPLEX\*16); the
  relational operators (`.EQ.` and the rest, and only `.EQ.` and `.NE.` on
  COMPLEX values, which are equal if both parts are); `.NOT.`, `.AND.`, `.OR.`, `.EQV.`, `.NEQV.`,
  `.XOR.`, on LOGICALs of every length or bit by bit on INTEGERs; array
  elements and
  function references. CHARACTER variables, array elements, and substrings,
  `S(2:5)`, `S(I:)`, `NAMES(K)(:J)`, whose bounds may be expressions (a
  constant bound must be within the variable); a character value compared
  with another, in ASCII's order (the codes as unsigned bytes, so 200 is
  after `Z`), the shorter as though filled with blanks; concatenation, `//`,
  whose value is built in a temporary before it is used, so `S = S(2:) //
  S(1:1)` is right (a temporary as long as the value can be, or, when that
  isn't known when compiling, as with a passed-length dummy argument, a
  dynamic string from LIB$SGET1_DD, freed by LIB$SFREE1_DD at the statement's
  end). `**` on every numeric type: an INTEGER, REAL, or COMPLEX base, an
  INTEGER, REAL, or COMPLEX exponent.
- **Intrinsic functions,** all of Table D-3's, by their generic names (chosen
  by the arguments' type, a small constant beside an INTEGER\*2 being one) or
  their specific ones. Written in line: ABS, IABS, MAX, MIN, MAX0, MIN0, MAX1, MIN1, AMAX0,
  AMIN0, DIM, IDIM, SIGN, ISIGN, and MOD of INTEGERs (each of every length);
  INT, IFIX, NINT, IDNINT, IQNINT, ZEXT, REAL, FLOAT, SNGL, DBLE, DFLOAT,
  QEXT, QFLOAT and their specific names, which return the default integer
  (INTEGER\*2 under `/NOI4`) where Table D-3's footnote 10 says so; CMPLX,
  DCMPLX, AIMAG, DIMAG, DREAL, CONJG, DCONJG, DPROD; IAND, IOR, IEOR, NOT,
  ISHFT by a constant count, IBITS, IBSET, IBCLR, BTEST, and ISHFTC (by FTNRTL's
  `FTN$IISHFTC` and `FTN$JISHFTC`); LEN, INDEX, ICHAR, CHAR, LLT, LLE, LGT,
  LGE; NWORKERS (1) and SIZEOF. Called in MTHRTL, with the arguments by
  reference: SQRT, EXP, LOG, LOG10, the trigonometric functions in radians
  and in degrees, their inverses, and the hyperbolic functions, of every REAL
  and (where Table D-3 has them) COMPLEX type; AINT, ANINT, and MOD of REALs;
  CABS and CDABS; and ISHFT by a count that isn't constant (`MTH$JISHFT`,
  `MTH$IISHFT`). The routine is the specific name's, with the format's letter
  where the name's differs: `MTH$SQRT`, `MTH$DSQRT` (`MTH$GSQRT` under
  `/G_FLOATING`), `MTH$HSQRT` for QSQRT, `MTH$ATAND2` for ATAN2D. A REAL\*16
  or COMPLEX\*16 value comes back through a hidden first argument, the
  address of the place for it.
- **Intrinsic functions' names as arguments:** a name in an INTRINSIC
  statement given as an actual argument passes the address of its routine,
  which the routine called may call with CALLS: MTHRTL's for most names
  (`MTH$SIN`, `MTH$JIABS`), and FTNRTL's for the 28 MTHRTL lacks (LEN, INDEX,
  ICHAR, CHAR, the lexical comparisons, BTEST, IBITS, IBSET, IBCLR, ISHFTC,
  ZEXT, SNGLQ, DBLEQ, QEXT, QEXTD, QFLOAT, NWORKERS, and the G_floating forms
  of DBLEQ and QEXTD; the FTNRTL table below). A generic name passed is its
  specific name of the default types: IABS is JIABS (IIABS under `/NOI4`), MAX
  JMAX0, LOG ALOG. SIZEOF has no routine, and is an error as an argument
  (`%FORT-E-NOTPASSABLE`).
- **Statement functions:** `AREA(R) = 3.14*R*R`, of any type, CHARACTER too,
  defined after the declarations and before the executable statements, and
  expanded in line at each reference. A dummy argument's name gives it only its
  type, whatever else the unit calls that name. Each actual argument must have
  its dummy's type (`%FORT-E-STMTFUNCARG`), but for a CHARACTER value's length
  and a constant that fits a shorter INTEGER. A definition may use only the
  statement functions before it (`%FORT-E-STMTFUNCLATE`), and they can't be
  called, passed, or assigned.
- **Statements:** assignment, of a character value to a character place cut
  or filled with blanks on the right to the place's length, and right even
  when the two overlap (`S(2:) = S` moves S one place on); logical IF; block IF with ELSE IF and
  ELSE; DO with a label, ending at CONTINUE or another statement, with
  any step, and a REAL control variable too; DO without a label, ended by
  END DO (`DO I = 1, N` ... `END DO`), and a labeled END DO as a labeled
  loop's terminal statement (`20 END DO`), which nested loops may not
  share (`%FORT-E-SHAREDENDDO`); DO WHILE (`DO WHILE (K .LT. 100)` or
  `DO 10 WHILE (...)`), its condition tested before every pass; a jump out
  of a loop and back into it (the extended range); GO TO in every form: the
  unconditional GO TO, the computed GO TO (`GO TO (10, 20, 30), K`, which
  goes on to the next statement when K is out of range; a REAL index is
  truncated), and the assigned GO TO (`GO TO K` or `GO TO K, (10, 20)`,
  the list naming where it may go) after `ASSIGN 10 TO K`, which stores the
  statement's address, so K must be INTEGER\*4 (an INTEGER\*2 can't hold
  one: `%FORT-E-ASSIGNVAR`); the arithmetic IF (`IF (X - Y) 10, 20, 30`) of
  an INTEGER or REAL value of any length; CALL, with alternate return
  specifiers (`CALL CHECK(A, B, *10, &20, C)`); RETURN, and RETURN i, which
  goes to the i-th specifier, or to the statement after the CALL if there is
  no i-th; STOP, with or
  without a display; PAUSE, with or without one, which writes the display
  (or `FORTRAN PAUSE`) and suspends the program at DCL's prompt: `CONTINUE`
  goes on at the next statement, `EXIT` or `STOP` end the program, and in
  a batch job or a process with no CLI the program just goes on.
- **Input and output** (chapters 7 and 8 of the language manual): READ,
  WRITE, PRINT, TYPE, ACCEPT, ENCODE, and DECODE, formatted (a FORMAT
  statement's label, an INTEGER variable ASSIGNed one, or a run-time format
  in a CHARACTER value or an array), list-directed (`*`), and namelist
  (NAMELIST groups, `NML=`); a unit number, `*`, or an internal file (a
  CHARACTER variable, element, substring, or array); ERR=, END=, and
  IOSTAT=; implied-DO lists, nested. FORMAT statements are checked as they
  compile, by the rules VMS's FORTRAN run-time library applies
  (`%FORT-E-FMTSYNTAX` points at the character in error). FTNRTL
  runs formatted, list-directed, namelist, and unformatted sequential input
  and output, to the default units, units 0 to 119, and internal files (which,
  like the default unit `*`, take only formatted I/O: `%FORT-E-UNFUNIT`).
- **OPEN and CLOSE** (chapter 9) on sequential, relative, and indexed files on a mounted volume: a host file
  is brought in with COPY. A value known at compile time is checked then
  (`%FORT-E-KEYCHOICE`, `%FORT-E-OPENCONFLICT`, `%FORT-E-NEEDRECL`), and one known only
  when the program runs gets the same rules from FTNRTL, as VMS's FOR numbers. A unit
  with no OPEN is `FORnnn.DAT`, or what the logical name `FORnnn` says; units 5 and 6
  and the default units are SYS$INPUT and SYS$OUTPUT unless `FOR005`, `FOR006`,
  `FOR$PRINT`, `FOR$TYPE`, `FOR$ACCEPT`, or `FOR$READ` is defined. Each unit has its own
  connection, so with `DEFINE SYS$OUTPUT file`, PRINT and unit 6 make a version of the
  file each, as on VMS; `@procedure/OUTPUT=file` shares one. Image exit closes every
  unit by its disposition. `DISPOSE='PRINT'` and `'SUBMIT'` keep the file, as VMS does
  with no queue running. `USEROPEN=name` (section 9.1.28; the name declared EXTERNAL,
  else `%FORT-E-USEROPENNAME`) is a function of the program's that opens the file
  itself: it is given the FAB, the RAB, and the unit's number, each by reference, as
  FTNRTL would have given them to RMS, calls `SYS$CREATE` or `SYS$OPEN` and
  `SYS$CONNECT`, and returns RMS's status; a failure is `OPEFAI` (30), and a RAB it
  leaves unconnected FTNRTL connects. `CONVERT=` (the later manual's, which VMS's
  library has) says how an unformatted unit's numbers lie in its file: `'NATIVE'`, the
  VAX's own, or `'LITTLE_ENDIAN'`, `'BIG_ENDIAN'`, `'CRAY'`, `'IBM'`, `'VAXD'`,
  `'VAXG'`, `'FDX'`, or `'FGX'`, each item converted as VMS's library converts it, its
  floating values through LIBRTL's `CVT$CONVERT_FLOAT`; a value no conversion can hold
  ends the statement with `FLOCONFAI` (95). The logical name `FOR$CONVERTnnn` (nnn the
  unit in three digits) wins over CONVERT= when the unit is opened. A name that isn't
  one of the nine is `KEYVALERR` (45).
- **INQUIRE** (section 9.3), by a unit or by a file, every specifier in the manual. It
  doesn't fail: a unit that can't exist (anything but 0 to 119) has EXIST false, as does a
  file that isn't there, and IOSTAT= is 0. A name that can't be parsed, or has a wildcard,
  is NAMED false and comes back as written; one that parses and isn't there is NAMED true,
  with its expanded name in NAME=. A file's default type here is `.DAT`, or what
  DEFAULTFILE= says. A unit with no file yet exists and has no other answers, so units 5
  and 6 say OPENED false until their first use. Each answer's place may be of any width,
  and asking by both unit and file is `%FORT-E-INQUIREBOTH`, where VMS's library answers for
  the file. A closed file is opened and closed again to look at it, shared, so that a file
  another program holds without sharing answers only EXIST. CONVERT= is the conversion of
  an unformatted unit (`NATIVE` if none) and `UNKNOWN` otherwise.
- **REWIND, BACKSPACE, and ENDFILE** (sections 9.4 to 9.6) on sequential units. REWIND and
  BACKSPACE of a unit not yet connected do nothing; ENDFILE connects it, and the file's form is
  then its next statement's. BACKSPACE reads the file again from its start, as the manual
  describes it, so it costs a pass over the records before. ENDFILE writes a record of one
  character, `^Z`, which a READ takes for an end of file (END= or `IOSTAT=-1`), and a READ after
  it goes on to the records beyond. On a direct unit each is an error (`REWERR` 20, `BACERR` 23,
  `ENDFILERR` 33), and so are ENDFILE on fixed-length records, on an unformatted file that isn't
  segmented, or READONLY, and BACKSPACE where there is no file to read again: a terminal, a
  procedure's data lines, or a file opened with `ACCESS='APPEND'` before a REWIND. REWIND of the
  terminal or a procedure does nothing. VMS's BACKSPACE errors carry a second condition whose
  text govax doesn't have, shown as `-NONAME-F-NOMSG`.

  At a terminal a program may also write unit 5 and read unit 6, as an
  interactive program does; where SYS$OUTPUT isn't a terminal, a READ of unit 6
  is `%FOR-F-ERRDURREA`, as on VMS. A prompt written with `$` leaves the cursor
  after it for the reply, and a prompt the program leaves open when it ends is
  ended, so DCL's next line starts a line of its own. govax's terminal is written
  a line at a time, so a `+` record after a line that ended starts a new line
  where VMS's terminal would overprint the old one; after a `$` record it
  continues that line, as on VMS.
  `WRITE (STR, '(F10.2)') VAL` and `ENCODE (20, '(F10.2)', STR) VAL` both write to
  memory, as `READ` and `DECODE` both read from it. An array is a record per
  element. A record's limit is its own length; what doesn't fit is
  `%FOR-F-OUTSTAOVE`, and what was written before it stays. A record ends filled
  with blanks, and records not reached keep what they held. Past the last record, a
  READ takes END=, a WRITE is `%FOR-F-MORONEREC`, and ENCODE and DECODE, which have
  one record, are too; the rest of ENCODE's record then isn't filled. A format's
  text, H constants, X, T, TL, TR, slashes, groups, reversion, the colon,
  and the dollar sign work as section 8 of the language manual says, as do
  I, O, Z, F, E, D, G, L, A, and Q, both ways, with P, S, SP, SS, BN, and
  BZ, a comma ending an input field early, and Table 8-4's default widths,
  checked against VMS's library. Where it adds to the manual: F shows no
  minus sign on a value that rounds to zeros; E and D keep `-d < n < d+2`
  for a scale factor n, and past that, or with d 0 and n 0, are asterisks;
  an exponent past 99 with no `Ee` drops its letter (`0.1000+101`), and past
  999 is asterisks; and G writes zero in E form. A value too wide for its
  field is asterisks and `OUTCONERR` (63), after which the statement goes
  on; an input field the item can't hold is `INPCONERR` (64), the item set
  to 0; and I or L of an item that isn't an integer or a logical, or F, E,
  D, or G of one that isn't floating, edits its bytes as one and goes on,
  and the statement fails at its end with `FORVARMIS` (61), its records
  written, as VMS's library does. A unit with no OPEN takes blanks in a number as zeros, so `1 2`
  read by I3 is 102 (the manual's rule; BN reads it as 12). A run-time format is checked when it is used: one VMS's FORTRAN
  run-time library would refuse is `SYNERRFOR` (62). A CHARACTER constant used as a format, `PRINT '(1X,I5)', N`,
  is compiled as a FORMAT statement is when it reads as one, and parsed once. A format that runs
  out of data edit descriptors with items left is `INFFORLOO` (60), and a
  record past column 133 `OUTSTAOVE` (66); reading, a record longer than
  199 characters is `INPRECTOO` (22). At a terminal a READ takes at most the
  unit's record, 133 characters by default: a longer line is `ERRDURREA` (39),
  RMS's `RMS-W-TNS`, and the rest of the line is the next READ's.
- **Unformatted sequential I/O** (sections 7.2.1.4 and 7.3.1.4): `WRITE (1) N, X, ARRAY`
  writes its items' bytes one after another as one record, and `READ (1) N, X, ARRAY`
  gives each item as many bytes as it holds, from one record; what the items leave of
  the record is passed over, and `READ (1)` passes a whole record over. Items past the
  record's end are `INPSTAREQ` (67). A unit opened `FORM='UNFORMATTED'`, or with no OPEN
  whose first statement is unformatted, has segmented records, as VMS's do: a record is
  one or more variable-length records of the file, each up to 2,044 bytes (`4*RECL+2`
  with RECL=) and starting with a word that says whether it is the record's first, last,
  only, or a middle segment, so a record may be as long as the program likes. Such a
  file read as segmented, if its records have no segments, is `SEGRECFOR` (35).
  `RECORDTYPE='VARIABLE'`, `'FIXED'` (filled out with zeros), and `'STREAM'` records have
  no segments, and a record longer than RECL is `OUTSTAOVE` (66), with nothing written.
  BACKSPACE steps over a whole record, its segments and all. A formatted statement on an
  unformatted unit, or an unformatted one on a formatted unit, is `MIXFILACC` (31). The
  records match those VMS's library writes, byte for byte.
- **Direct access** (sections 7.2.2 and 7.3.2): `READ (1'5) X` or `READ (1, REC=5) X`,
  formatted or unformatted (never list-directed or namelist: `%FORT-E-DIRECTFORM`), on a
  unit opened `ACCESS='DIRECT'`, whose file has fixed-length records, read and written
  by number as VMS's library does. Records may be written in any order; those between
  the end of the file and a record written past it are zeros, and read as records. A
  formatted record is filled out with blanks, an unformatted one with zeros; a format
  of several records writes or reads the record, then the next. The record number may
  be any numeric expression, converted to INTEGER. A record past the end of the file is
  `ATTACCNON` (36), record 0 or one past MAXREC= `RECNUMOUT` (25), an unformatted record
  too long `OUTSTAOVE` (66), with as much of it written as fits (a formatted one writes
  nothing), a direct statement on a unit not opened for it `OPEDEFREQ` (26), and a
  sequential one on a direct unit `MIXFILACC` (31). A direct READ has no END=.
  `ASSOCIATEVARIABLE=NR` in the OPEN names an INTEGER variable (not a dummy argument)
  that each statement sets to the next record's number, as INQUIRE's NEXTREC= says, so
  `READ (1'NR)` reads the file in order.
- **FIND** `(u'r)` or `(u, REC=r)` (A.3) positions a direct unit at record r without
  reading it: r is then the associated variable's value and NEXTREC's (not r+1, as
  after a READ). Past the end of the file it is `ATTACCNON`.
- **DEFINE FILE** `u(m,n,U,v)` (A.2) describes unit u as m records of n 16-bit words,
  unformatted, with v its associated variable, and opens nothing: the unit's first
  direct statement does, a WRITE making the file (`FORnnn.DAT` unless the unit's
  logical name says otherwise) and a READ or FIND finding it. As VMS's library has it,
  the file is a sequential file of fixed-length records, not the relative file the
  manual says. A DEFINE FILE of a connected unit is `UNIALROPE`, and a second one, or an
  OPEN of a unit DEFINE FILE described, `DUPFILSPE`; DEFINE FILE has no ERR= or IOSTAT=,
  so these are signaled. CLOSE forgets the description.
- **Relative files** (section 9.1.19): `OPEN (1, FILE='PARTS.DAT', ORGANIZATION='RELATIVE',
  RECL=12, ...)` makes or opens a file of numbered cells, each holding a record or none;
  RECL is mandatory for a new one, its records are fixed-length unless
  `RECORDTYPE='VARIABLE'`, and an OPEN with no ORGANIZATION= of a relative file that is
  there opens it as one (another organization asked for is `INCFILORG`, 51). With
  `ACCESS='DIRECT'` its records are read and written by number, as above, a WRITE over a
  record replacing it and a READ of a cell with no record `ATTACCNON` (36); in sequence, a
  READ passes over the empty cells and a WRITE goes after the last record reached
  (`REX`, so `ERRDURWRI`, if one is there). REWIND, BACKSPACE, and ENDFILE are refused on a
  relative unit (`REWERR`, `BACERR`, `ENDFILERR`), as VMS's library refuses them.
- **REWRITE** `(u, fmt)` or `(u)` (section 7.4) writes over the current record, the one
  the unit's last READ or FIND reached, formatted or unformatted, filled out as a WRITE's
  would be; **DELETE** `(u)` deletes the current record, and `(u'r)` or `(u, REC=r)`
  (section 9.7) record r of a relative file, after which the associated variable is r+1;
  **UNLOCK** `(u)` or `UNLOCK u` (section 9.8) frees the record the unit's last READ
  locked on a file opened SHARED, where another unit's READ of it is `SPERECLOC` (52),
  at once. As VMS's library has it, a READ that reached the file gives the unit a
  current record even if it failed, so that RMS refuses the REWRITE (`REWRITERR`, 54) or
  DELETE (`DELERR`, 55); a WRITE, a DELETE by number, or a REWIND, BACKSPACE, or ENDFILE
  leaves none, and then REWRITE and DELETE are `NO_CURREC` (53). On a sequential file
  DELETE is `DELERR`, and REWRITE works where the record keeps its length (or the file's
  records are fixed-length); on a unit not open DELETE is `DELERR`, UNLOCK `UNLERR`
  (56), and REWRITE `NO_CURREC`.
- **Indexed files** (sections 7.1.1.7, 7.4, 9.1.15) work as VMS's FORTRAN run-time library
  has them, held to its runs (`testdata/for88`):

  ```fortran
        OPEN (1, FILE='PARTS.IDX', STATUS='NEW', ORGANIZATION='INDEXED',
       1 ACCESS='KEYED', FORM='UNFORMATTED', RECORDTYPE='FIXED', RECL=4,
       2 KEY=(1:4:INTEGER, 5:10:CHARACTER, 11:14:INTEGER:DESCENDING))
        WRITE (1) 1042, 'WIDGET', 120, 'A1'
        READ (1, KEY='BOLT  ', KEYID=1) NUM, NAME, QTY, BIN
        READ (1, END=11) NUM, NAME, QTY, BIN
  ```

  `KEY=` makes the file's keys, the first the primary key; an OPEN of a file that's there may
  give fewer keys, or none, but each it gives must have the file's place, length, and
  direction (`INVKEYSPE`, 49). A keyed READ takes any of KEY, KEYEQ, KEYGE, KEYGT, KEYNXT,
  KEYNXTNE, KEYLE, and KEYLT, with KEYID= the key (by default the unit's last, then the
  primary). KEYGE and KEYGT are for ascending keys and KEYLE and KEYLT for descending ones,
  the other direction `INVMATKEY` (94); KEYNXT and KEYNXTNE go by the key's own direction.
  A CHARACTER value shorter than the key finds the first record it begins; longer is
  `INVKEYSPE`. An INTEGER value of either length on an integer key is taken at the key's
  size. A READ with no key goes on in the order of the key last read, `END=` at the end. A
  WRITE puts a record where its keys say; a primary key or a no-duplicates key already
  there is `INCKEYCHG` (50), as is a REWRITE that changes the primary key. REWRITE and
  `DELETE (u)` take the record the last READ reached, and leave none (`NO_CURREC`, 53).
  Each failure's IOSTAT is VMS's: no such record `ATTACCNON` (36), a record another unit
  holds `SPERECLOC` (52). Units opened with SHARED each have their own place and key: a
  record one has read is the other's `SPERECLOC` until UNLOCK or the first unit's next
  statement, and what one writes the other sees at once. Without RECORDTYPE an indexed
  file's records are fixed-length, and RECL= is needed to make one. A unit opened with
  `USEROPEN=` may reach its RAB by `FTN$RAB(unit)`, the unit by reference, as VMS's
  `FOR$RAB`: 0 if it has no file. `testdata/fortran/parts.for` and `shared.for` use all of this.
- **Namelist I/O** (sections 4.10, 7.2.1.3, and 7.3.1.3 of the language
  manual) follows VMS's FORTRAN run-time library where the manual is silent.
  `READ (5, PARAM)` passes over records until one has `$PARAM` or `&PARAM`
  in columns 2 on (column 1 is always carriage control, in a character
  constant across records too), then takes `name = values` assignments,
  names with constant subscripts and substrings (`NAME(2)(10:)='HEISENBERG'`),
  until a `$` or `&`. Values are as list-directed input's, with `r*c`, `r*`,
  and nulls; `T` and `F` words, `.TRUE.`, and the like are -1 and 0 to any
  numeric item. Bad syntax is `SYNERRNAM` (17), more values than the
  entity holds `TOOMANVAL` (18), a name not in the group or a reference out
  of bounds `INVREFVAR` (19); each message names what it found, and what
  was stored before the error stays. At a terminal, `?` lists the group's
  names and `=?` its values. `WRITE (6, PARAM)` writes the manual's
  example as

      $PARAM
      NAME    = '                   ', '         HEISENBERG',
      PITCH   =   5.000000    ,
      ROLL    =   5.000000    ,
      YAW     =  0.0000000E+00,
      POSITION        = 3*0.0000000E+00,
      DIAGNOSTICS     = T,
      ITERATIONS      =          10
      $END

  each name padded to the next multiple of 8 past its length, values in
  list-directed output's fields, equal neighbors as `r*value`, and records
  of 80 characters.
- **Variable format expressions:** `FORMAT (<N>F10.<N-1>)` computes a
  number from the program's values when the format's scan reaches it. Any
  number in a FORMAT statement may be one, but H's count; it may be any
  expression that gives a number, function calls and dummy arguments
  included, a REAL's value truncated; a CHARACTER or LOGICAL one is
  `%FORT-E-BADVFE`. A repeat count is computed when the scan reaches it, a
  width, m, d, and e for each item, so an item read earlier in a list can say
  how later ones are read: `FORMAT (I2,<K>I3)`. A value a number there
  couldn't have is `VFEVALERR` (68). A run-time format can't have one:
  `SYNERRFOR` (62).
- **I/O errors:** a statement with ERR=, END=, or IOSTAT= gets FTNRTL's
  status: IOSTAT's variable is set to 0, -1 at an end of file, or the
  error's FOR number (32 for an invalid unit, 40 for an I/O statement
  started in an item of another on the same unit); END= is taken at an end
  of file (ERR= without it), ERR= at an error. A statement with none of
  them stops the program, as on VMS, with the unit, the file's name (none
  for an internal file, or when the error comes before the file is reached),
  and the place the statement was called from; an input conversion error
  shows the text it couldn't convert, and an end of file RMS's own message:

  ```text
  %FOR-F-INPCONERR, input conversion error
    unit 5  file SYS$INPUT:.;
    user PC 00000832
  -FOR-F-INVTEXREC, invalid text is "ABC" in record number 1
  %TRACE-F-TRACEBACK, symbolic stack dump follows
  ...
  ```

  An error, not severe (`OUTCONERR`), shows its message and the program goes
  on. `CALL ERRSNS(fnum, rmssts, rmsstv, iunit, condval)` returns the last
  error's FOR number (24 at an end of file), RMS's status and status value
  when RMS reported it, the unit (-5 for an internal file), and the condition
  value, then clears them, so a second call returns zeros. Each argument is
  an INTEGER variable or array element, or null, all INTEGER\*4 or all
  INTEGER\*2 (which get the low 16 bits), as the manual's D.4.3 says.
- **Structures and records** (sections 2.2.5, 3.4, 4.13, and 4.15 of the
  language manual). A structure declaration describes a record's form; a RECORD
  statement makes records of it:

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

  Fields are packed, each where the one before it ends, unless `/ALIGN` says
  otherwise ([section 3](#3-the-fortran-command)). A union is as long as its longest map, and its maps'
  fields are named as the structure's own (`ONE.RAW(2)`). A field may be
  a nested STRUCTURE (with a field list), a RECORD of a structure declared
  before, or `%FILL`, which only takes space; PARAMETER inside a structure defines
  the unit's constant. Every record starts with its fields' initial values,
  in COMMON too, and a later map's replace an earlier one's bytes. A field
  reference may be used wherever a variable or array element may, but as a DO
  variable, or in DATA, EQUIVALENCE, COMMON, NAMELIST, or SAVE; a record can't be
  in DATA, EQUIVALENCE, NAMELIST, or SAVE. A whole record or substructure, an
  *aggregate*, can do only three things: be assigned to one of the same structure
  declaration, be an argument, by reference (or `%LOC`, `%REF`, never `%VAL` or
  `%DESCR`), to a dummy record of the same form, and be an item of an unformatted
  I/O list. Dummy records may be adjustable arrays.
- **Typeless constants** (2.2.1.4, 2.2.1.6, 2.2.1.7): octal `'777'O` and
  hexadecimal `'FF'X` constants, and Hollerith constants `5HHELLO`, have no type:
  they take the other operand's, or the assignment's target's; where none is
  given, as with two of them, the default integer's. A REAL or COMPLEX target gets
  their bits, moved as an integer, so `X = '8000'X` doesn't fault. Shorter than the
  type they are filled with zeros on the left, or a Hollerith constant with blanks
  on the right; longer is an error if what is cut isn't a zero digit or a blank. A
  character constant in a numeric context is a Hollerith constant. As an argument
  an octal or hexadecimal constant is four bytes, and a Hollerith constant its own
  length. `"177` is an INTEGER, in octal.
- **RADIX-50 constants** (appendix B.3): `6RABCDEF`, in DATA and initial values
  only. Three characters make a word, blanks pad the last, and lowercase is taken
  as uppercase.
- **VOLATILE, AUTOMATIC, and STATIC.** VOLATILE (4.16) names variables, arrays,
  records, dummy arguments, and `/blocks/`, and reaches through EQUIVALENCE; every
  reference goes to memory, and the optimizer never moves, merges, or removes one
  ([section 9](#9-what-optimize-does)). AUTOMATIC
  and STATIC come from a later VAX FORTRAN, by way of the HP Fortran manual's 5.3,
  statement forms only: `AUTOMATIC T, K(20)` puts a variable in the routine's stack
  frame, new at each call, with no value until assigned; STATIC, the default, says
  it is in static storage. An AUTOMATIC name can't have an initial value, or be in
  COMMON or SAVE. It may be in a NAMELIST group, whose block each statement using the
  group then fills in. A routine with AUTOMATIC variables isn't reentrant: its
  temporaries are still static (RECURSIVE makes a routine reentrant).
- **RECURSIVE and RESULT** come from a later DEC FORTRAN too, by way of the HP
  Fortran manual's 8.5.1.1 and 8.5.2.1: `RECURSIVE` on a FUNCTION or SUBROUTINE
  statement, before or after a function's type, and `RESULT(name)` after a
  FUNCTION's or ENTRY's argument list. `/RECURSIVE` and `OPTIONS /RECURSIVE` make
  every subprogram they cover recursive. A recursive routine may call itself, and
  each activation has storage of its own
  ([section 12](#12-recursive-and-reentrant-routines)).
- **How arguments are passed:** by reference: a routine that assigns to its
  dummy argument changes the caller's variable. An expression, or a
  variable in parentheses `(K)`, passes a copy. A CHARACTER value (a
  variable, element, substring, constant, or expression) is passed by
  descriptor, class S, as the VAX calling standard says; a whole CHARACTER
  array by a class A descriptor, but an assumed-size one by its first
  element's. A CHARACTER dummy argument declared `CHARACTER*(*)` has its
  actual argument's length, each time the routine is called, and is passed on
  with the descriptor it came with; one declared with a length has that
  length, which must be no more than the actual argument's. A passed-length
  array's elements have the length of the actual argument's.

## 3. The FORTRAN command

The command's syntax and qualifiers are in
[section 6.5](MANUAL.md#fortran) of the user's manual: the source files, joined by `+` and with
`/LIBRARY` ([section 4](#4-source-lines)), `/[NO]OBJECT` and `/[NO]MACRO`,
`/EXTEND_SOURCE`, `/D_LINES`, `/CONTINUATIONS=n`, `/[NO]I4`,
`/[NO]G_FLOATING`, and `/[NO]OPTIMIZE` (`/OPTIMIZE` by default, [section 9](#9-what-optimize-does)); `/[NO]F90`, `/SOURCE_FORM`, `/MODULE`, and `/MODULE_PATH` are in [section 13](#13-fortran-90), and the others are described below. An `OPTIONS` statement before a unit may give `/I4`,
`/NOI4`, `/G_FLOATING`, `/NOG_FLOATING`, `/CHECK`, `/NOCHECK`, `/EXTEND_SOURCE`, `/NOEXTEND_SOURCE`, `/F77`, `/NOF77`, `/F90`, `/NOF90`, `/RECURSIVE`, or `/NORECURSIVE` for that unit alone, each name cut short if it stands for only one of them (but `/F90` and `/NOF90` written in full: `/F` and `/NOF` are still `/F77` and `/NOF77`, as they were before there was a `/F90`); the qualifier takes effect on the lines after the statement, and an `OPTIONS` statement must come before its unit's first statement. From the
host shell, `govax fortran` runs it (`--optimize` and `--no-optimize` are `/[NO]OPTIMIZE`, and `--align value` and `--no-align` are
`/ALIGN=value` and `/NOALIGN`, `--list`, `--list-file file`, `--show keywords`, `--cross-reference`, `--check keywords`, `--warnings keywords`, `--standard keywords`, `--debug keywords`, `--object`, `--object-file file`, `--no-object`, `--macro file`, `--no-macro`, and `--recursive` are `/LIST`, `/LIST=file`, `/SHOW=(keywords)`, `/CROSS_REFERENCE`, `/CHECK=(keywords)`, `/WARNINGS=(keywords)`, `/STANDARD=(keywords)`, `/DEBUG=(keywords)`, `/OBJECT`, `/OBJECT=file`, `/NOOBJECT`, `/MACRO=file`, `/NOMACRO`, and `/RECURSIVE`, `--f90`, `--no-f90`, and `--source-form form` are `/F90`, `/NOF90`, and `/SOURCE_FORM=form`, `--module dir` and `--module-path dir,...` are `/MODULE=dir` and `/MODULE_PATH=(dir,...)`, and `a.for+lib.tlb/library` an argument with `+`).

**The listing.** `/LIST` writes a listing, by default the source's name with the
type `.LIS`, in the default directory; `/LIST=file` names another. It is written after
errors too, without maps, since that's when it's wanted. Its layout emulates VMS
MACRO's listings: 132 columns and 66 lines to a page, with a two-line heading. Each
line of the source has its number, one from an `INCLUDE` file its include depth before
that, and a message about a line comes under it, with a caret under the column. Each
program unit starts a page. After the whole source come the units' storage maps, in
the same words as the MACRO file's.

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

`/SHOW` says what a listing holds: `ALL`, `NONE`, `[NO]INCLUDE`, and `[NO]MAP`, cut
short if you like, `/SHOW` alone being `ALL` and `/NOSHOW` `NONE`. With no `/SHOW` a
listing has the maps, and the lines of only those `INCLUDE` files whose string says
`/LIST` (section 1.4.2 of the manual); `/SHOW=INCLUDE` has every included line. A line
with a message about it shows whatever was asked for. `/SHOW` without `/LIST` is only
the message `%FORT-I-NOLISTING`.

`/CROSS_REFERENCE` follows each unit's map with where its names and labels are
mentioned. Each mention is a line number, with `D` if the line says what the name is
(any specification statement, or a label on the line) and `A` if it gives the name a
value (an assignment, `DATA`, a `DO` variable, an input item, `ASSIGN`); a line that
only uses the name has neither. A line that does both, as `N = N + 1` does, shows both.
It is written after errors too, for the names the analysis reached.

```text
Cross reference for SQUARES                 (D defined, A assigned, a blank is used)
  I     INTEGER   2D    4A    5
  N     INTEGER   2D    5A
  MAX   constant  1:1D  4
  20    label     4     6D
```

Rows go variables, constants, routines, then common blocks, namelists, and structures,
alphabetically within each, then labels by number. A mention on a line of an `INCLUDE` file
has its include depth first, so `1:1D` is that file's line 1, included at depth 1, as
the source lines above show it. The mentions are in the order the source has them. A name from a text library's module has a row only if the program uses it.
A statement function's dummy argument, a program unit's own name, and a record's field
have none. `/CROSS_REFERENCE` without `/LIST` is only `%FORT-I-NOLISTING`.

`CDEC$ TITLE 'string'` and `CDEC$ SUBTITLE 'string'` set the heading's first field and
its second line's, by the manual's section 10.3.3: a directive takes effect on the page
*after* the one it's on, the last of each kind on a page winning, and one without a
string changes nothing. So a directive on a program's first line doesn't head page 1. With no
`TITLE` a page's title is its program unit's name.

**Run-time checks.** `/CHECK` asks the compiled code to look out for what's wrong:

| Keyword | What's checked | What happens |
| --- | --- | --- |
| `BOUNDS` | Each subscript against its dimension, and `1 <= first <= last <= length` for each substring | The `INDEX` instruction's trap, `%SYSTEM-F-SUBRNG` |
| | An adjustable array's bounds at each entry point defining it, an upper below its lower being wrong | `%FOR-F-ADJARRDIM` |
| | A Fortran 90 array section's first and last subscripts, once before its assignment's loops, and each of a vector subscript's values | `%SYSTEM-F-SUBRNG` |
| | Two arrays' extents in one Fortran 90 array assignment, where they weren't known to be equal when compiling, and an array constructor's values against the section it is stored in | `%FOR-F-NOTCONFOR` (FORTRAN error number 300) |
| | An assumed-shape dummy's argument, at each entry point: a class NCA or class A descriptor of the dummy's rank, nothing else | `%FOR-F-BADARRDESC` ((FORTRAN error number 303) |
| `OVERFLOW` | Integer arithmetic, each unit's entry masks setting the IV bit | `%SYSTEM-F-INTOVF` |
| `POINTERS` | A Fortran 90 pointer's target, where it is used: the pointer must be associated (a pointer nullified, deallocated, or never assigned isn't) | `%FOR-F-NOTASSOC`, "pointer is not associated" ((FORTRAN error number 311) |
| | An allocatable array's element, the whole array (an argument, an output list's item), or its bounds (`SIZE`, `LBOUND`, `UBOUND`), where it is used: the array must be allocated | `%FOR-F-UNALLOCATED`, "allocatable array is not allocated" ((FORTRAN error number 312) |
| `UNDERFLOW` | Floating arithmetic, each entry point setting the PSW's FU bit | `%SYSTEM-F-FLTUND_F`, not a quiet zero |

The keywords also come as `NOBOUNDS` and so on, with `ALL` and `NONE`, cut short if you
like, in order: `/CHECK=(ALL,NOBOUNDS)`. `/CHECK` alone is `ALL`, and `/NOCHECK`, the
default, is `NONE`. Each unit keeps its own checks, so a routine compiled without
`OVERFLOW` doesn't trap, even called from one compiled with it.

An array has no upper bound to check in an assumed-size last dimension, or in a dummy
argument's last dimension of `(1)`, the way FORTRAN-66 wrote `(*)`: only the lower is
checked. The checks run where the subscript would be computed, so the second operand of
a `.AND.` that isn't reached isn't checked. `/OPTIMIZE` takes a check away only if it
can show the value is in range. A value that will fail is still checked, and one that
is never used too, so a program compiled both ways fails the same. It may check a value
once where the source asks twice, or before a loop whose first trip surely would. Under
`OVERFLOW`, the optimizer treats integer arithmetic as it does division, and code may run
a little slower for that as well as for the checks. A `DO` variable that passes the
integer limit when it steps after the last trip overflows like any other, and a shift
or bit function never does.

A subscript that is a constant outside its array's bounds is `%FORT-W-SUBSCRIPTRANGE`, with
or without `/CHECK`, since the program is surely wrong even if it never reaches the statement.

`POINTERS` tests the longword that holds the target's address (a pointer's own, or the POINTER
of an array pointer's or allocatable array's descriptor) where the place would be reached, so,
as for `BOUNDS`, `IF (ASSOCIATED (P) .AND. P%KEY .GT. 0)` and `DO WHILE (ASSOCIATED (Q))` work
as they read. Without it, a disassociated pointer's target is at address 0, an access
violation, and an array after `DEALLOCATE` may be read from the memory it gave back. What it
can't see is a pointer whose target has gone some other way: deallocated through another
pointer, or a routine's local variable after the routine returned. A pointer itself (in `=>`,
`NULLIFY`, `ALLOCATE`, `DEALLOCATE`, `ASSOCIATED`, or passed to a pointer dummy) isn't tested,
and neither is an assumed-shape dummy, whose actual argument was.

**Warnings.** `/WARNINGS` says what the compiler is to tell you, beyond errors, which it always does:

| Keyword | Default | What's said |
| --- | --- | --- |
| `GENERAL` | on | Its warnings and informational messages that no keyword below asks for |
| `DECLARATIONS` | off | `%FORT-W-UNDECLARED` for each name with no type of its own, the ones `IMPLICIT NONE` would refuse, and `HOSTHIDDEN` for each name an internal procedure declares (a dummy argument among them) that its host has too, which the procedure then can't reach |
| `UNUSED` | off | `%FORT-W-UNUSEDNAME` for a name only declared, `UNUSEDDUMMY` for a dummy argument never mentioned, `UNREAD` for a variable given a value that nothing reads, and `UNUSEDLABEL` for a label nothing refers to |
| `ALIGNMENT` | off | `%FORT-I-ALIGNFIELD` and `ALIGNCOMMON`, as `CDEC$ OPTIONS /WARN=ALIGNMENT` does from each unit's start |
| `ARGUMENT_CHECKING` | off | `%FORT-W-ARGTYPEW` and `ARGRANKW` for an argument, of a reference without an explicit interface to a routine of the same file, whose type, kind, or rank isn't its dummy argument's (the HP Fortran compiler's keyword; through an explicit interface these are errors) |

The keywords also come as `NOGENERAL` and so on, with `ALL` and `NONE`, cut short if you like, applied in
order to the default: `/WARNINGS=UNUSED` adds to it, and `/WARNINGS=(NONE,UNUSED)` shows only that.
`/WARNINGS` alone is `ALL`, and `/NOWARNINGS` is `NONE`. What isn't shown doesn't count: a compilation whose
only warnings were held back ends with a good `$STATUS`, and a listing doesn't have them either.

`UNUSEDNAME` means only declared, and isn't reported for a name in a
common block or an `EQUIVALENCE` list (a module's private variables are reported: no user can reach them), one an `INCLUDE` file declares, an `EXTERNAL` name that isn't a dummy
argument (naming a `BLOCK DATA` unit that way gets it linked), or one declared to type a statement function's
dummy argument or an implied DO's variable in `DATA` or an array constructor (under `IMPLICIT NONE` that
declaration is the variable's type). `UNREAD` goes by the order of the statements, not the order they run in, so a value read on
any line of the unit, or passed as an argument, counts as read; and it isn't reported for a dummy argument, a
function's value, a `DO` variable, or a name in a common block, an `EQUIVALENCE` list, or a `NAMELIST` group, or one
that is `VOLATILE`, a pointer, a `TARGET`, or from a `USE`, since something other than the unit's own statements
may read those. `HOSTHIDDEN` isn't reported for a generic interface, which extends its host's of the same name.
After an error nothing is reported as unused, since the statement in error may have been the use.
`DECLARATIONS` reports every name in an `INCLUDE` file too, used or not, in each unit including it, as
`IMPLICIT NONE` would refuse them: a program that relies on implicit typing and shares its common blocks that way
gets a great many.

**Conformance to a standard.** `/STANDARD` flags what a program does that a standard doesn't have, for a program
meant to move to another compiler. `F77` judges by FORTRAN-77 and `F90` by Fortran 90; with neither, each unit is
judged by its `/F90` setting: Fortran 90 for free form and `/F90`, FORTRAN-77 for `/NOF90`. Fortran 90 here takes
in Fortran 95, as `/F90` does: `FORALL`, `PURE`, `ELEMENTAL`, `NULL`, `CPU_TIME`, a masked `ELSEWHERE`, and the
`I0`, `B0`, `O0`, `Z0`, and `F0.d` edit descriptors are flagged only under FORTRAN-77, and the obsolescent and
deleted features are Fortran 95's. Each finding is
`%FORT-I-EXTENSION`, informational, naming the standard (`extension to Fortran 90: the BYTE statement`), so a flagged
program still compiles with a good `$STATUS`, and its code is the same:

| Keyword | What's flagged |
| --- | --- |
| `SYNTAX` | DEC's statements (`TYPE`, `STRUCTURE`, `BYTE`, ...), `*n` lengths on types other than `CHARACTER`, initial values in slashes in a type statement, Hollerith, DEC's octal and hexadecimal, and RADIX-50 constants, `Q` exponents, `.XOR.`, a sign straight after an operator, `%LOC` and its kin, record fields with `.`, null arguments, control list specifiers and word values the standard lacks, `READ (u'r)`, the `Q` and `$` edit descriptors, a descriptor with no width, a width of 0 on `E`, `D`, `G`, `L`, `A`, `EN`, or `ES`, variable format expressions, names with `$`, and DEC's intrinsic functions and subroutines. Under FORTRAN-77, also everything Fortran 90 added (`::` and attributes, kinds, modules, `USE`, derived types and `%`, `ALLOCATE`, pointers, `WHERE`, `SELECT CASE`, `EXIT`, `CYCLE`, construct names, sections, constructors, keyword arguments, defined operators, `==` and its kin, `"…"` constants, the `B`, `O`, `Z`, `EN`, and `ES` edit descriptors, its specifiers and intrinsics, and Fortran 95's `FORALL`, `PURE`, `ELEMENTAL`, `NULL`, `CPU_TIME`, and zero widths) and what it adopted from DEC (`DO WHILE`, `END DO`, a `DO` without a label, `IMPLICIT NONE`, `INCLUDE`, `NAMELIST`, `RECURSIVE`, names over six characters or with `_`) |
| `SOURCE_FORM` | Under FORTRAN-77: tabs in the first six columns, small letters outside constants and comments, `!` comments, debugging lines, a statement past column 72 (under `/EXTEND_SOURCE`), more than 19 continuation lines, and free source form, once per file. Under Fortran 90: a tab anywhere, debugging lines, past column 72, more than 19 continuation lines in fixed form or 39 in free form, and a free-form comment line over 132 characters |
| `OBSOLESCENT` | Under Fortran 90 only (on with `SYNTAX` unless named), Fortran 95's obsolescent features (its B.2), each `%FORT-I-OBSOLESCENT`: the arithmetic `IF`, the computed `GO TO`, an alternate return (a `*` dummy, `*label` in a `CALL`, `RETURN i`), loops sharing a terminal statement, a loop ending anywhere but at `END DO` or `CONTINUE`, a statement function, `DATA` among the executable statements, a `CHARACTER*(*)` function, the `CHARACTER*n` form of a length (not `CHARACTER*(*)`, nor `C*n` after a name), and fixed source form, once per file at its first statement; and the features Fortran 95 deleted (its B.1), each `%FORT-I-DELETED`, which govax still compiles: `ASSIGN`, the assigned `GO TO`, an assigned format (`PRINT K, X`), `PAUSE`, the `H` edit descriptor, a `REAL` or `DOUBLE PRECISION` `DO` variable, and a jump to `END IF` from outside its `IF` block |

The keywords also come as `NOSYNTAX`, `NOSOURCE_FORM`, and `NOOBSOLESCENT`, with `ALL` and `NONE`, cut short if you
like. `/STANDARD` alone, or with only `F77`, `F90`, and `NO` keywords, starts from `ALL`, and the default is
`/NOSTANDARD`; `/STANDARD=(NOSYNTAX,OBSOLESCENT)` looks for the obsolescent features alone.
`/WARNINGS=NOGENERAL` doesn't hold these back, since you asked for them.

Under `SYNTAX` an intrinsic function in a constant expression (a `PARAMETER`'s value, an initial value, a bound, a
kind, a `CASE` value) is judged too, though govax computes every function it can there, as VAX FORTRAN did:
FORTRAN-77 has no function in a constant expression, and Fortran 90 only an elemental one whose arguments and value
are `INTEGER` or `CHARACTER`, besides `REPEAT`, `TRIM`, and the inquiry and `SELECTED_` functions. So
`PARAMETER (N = CEILING(2.5))` is `extension to Fortran 90: a REAL argument to CEILING in a constant expression`.
Beyond that, what a program *means* isn't looked at: a non-integer subscript, `.AND.` of integers, and a character
variable beside a number in a common block aren't flagged, and neither is anything in a text library's
module. VAX FORTRAN's short spellings are: `FUNCTION F` for `FUNCTION F()`, `&s` for an alternate return's `*s`,
and a bare `X` for `1X` in a format.

**The object and the MACRO file.** `FORTRAN` writes the object module, as VAX FORTRAN does, so that `FORTRAN`, `LINK`,
`RUN` works as it does on VMS. The compiler writes MACRO-32, and the command assembles it with govax's MACRO as it goes,
writing the object MACRO would make of it but for its headers, which name the compiler (`GOVAX FORTRAN V1.0-n`) and the
command. The object is the source's name with type `OBJ`, in the default directory, unless `/OBJECT=file` says
otherwise; `/NOOBJECT` writes none.

`/MACRO` writes the MACRO-32 too, as a file to read ([section 5](#5-the-macro-file)) or to assemble by hand: the
source's name with type `MAR`, in the default directory, or the file `/MACRO=file` names, whatever the object is called.
`/NOMACRO` is the default, but for `/DEBUG` with the debugger's symbols, which writes the MACRO file whatever is said, since
the debugger reads it. `/NOOBJECT/MACRO` writes the MACRO file alone, and `/NOOBJECT` alone only compiles and reports.
A compilation with errors writes neither. The compiler's MACRO always assembles without a message; if it ever didn't,
that is the compiler's mistake, `%FORT-F-COMPILERBUG`, and nothing is written.

**Debugging.** `/DEBUG` says what the object holds for the debugger, by writing `.ENABLE DEBUG` or
`.DISABLE TRACEBACK` in the compiler's MACRO, so that a plain `MACRO` command on the MACRO file does the same. Debugger
records come with the MACRO file, which they number the lines of:

| Form | Debugger records | Traceback records | MACRO file |
| --- | --- | --- | --- |
| `/NODEBUG`, the default | no | yes | with `/MACRO` |
| `/DEBUG`, `/DEBUG=ALL` | yes | yes | yes |
| `/DEBUG=TRACEBACK` | no | yes | with `/MACRO` |
| `/DEBUG=SYMBOLS` | yes | no | yes |
| `/DEBUG=NONE`, `/DEBUG=NOTRACEBACK` | no | no | with `/MACRO` |

A list naming what's wanted means only that, as with MACRO's `/DEBUG`, and `NOSYMBOLS` or `NOTRACEBACK` alone takes from
the default. `/DEBUG` doesn't turn the optimizer off, so under `/OPTIMIZE`, the default, it gets `%FORT-I-DEBUGOPTIMIZE`:
a variable may be in a register, its home out of date. To debug, say both, as the DCL Dictionary's examples do, and link
with `/DEBUG` too, as [section 10](#10-debugging-a-compiled-program) shows.

**Traceback lines.** A traceback names each routine's FORTRAN line, the line of the statement that was running (for a
routine that called another, the call's), as VAX FORTRAN's did:

```text
%SYSTEM-F-ABORT, abort
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

TRACED          INNER                              14      00000047  00000673
TRACED          OUTER                               9      00000018  0000062B
TRACED          TRACED                              3      0000000F  0000060F
```

MACRO's traceback records carry no line numbers, so the compiler marks its MACRO file with a comment, `; TBT$ FORTRAN`,
and govax's MACRO, seeing it, gives the object a table of the FORTRAN lines in its traceback records; any other MACRO
reads the comment as a comment. Under `/DEBUG` the object's table is the MACRO file's, for the debugger, and a traceback
(`RUN/NODEBUG`) finds the FORTRAN line through the MACRO file's comments; an object compiled `/DEBUG` and linked without
it has no lines. `/DEBUG=NOTRACEBACK` writes no traceback records at all.

**FORTRAN-66.** `/NOF77` reads a program as FORTRAN-66 did where FORTRAN-77 changed the
meaning. The default is `/F77`:

| What | `/F77` | `/NOF77` |
| --- | --- | --- |
| A `DO` whose limits give no passes | Runs no times | Runs once |
| OPEN's default `STATUS=` | `'UNKNOWN'` | `'NEW'` |
| OPEN's default `BLANK=` | `'NULL'` | `'ZERO'` |
| `EXTERNAL SIN` | A routine of your own called `SIN` | The library's function; `EXTERNAL *SIN` is your own |

**Recursion.** `/RECURSIVE` makes every FUNCTION and SUBROUTINE of the compilation
recursive, as if each said `RECURSIVE`; never a main program or BLOCK DATA.
`/NORECURSIVE`, the default, leaves recursive only the routines that say so, and an
`OPTIONS /RECURSIVE` or `OPTIONS /NORECURSIVE` before a unit changes it for that unit.
The program means the same either way unless it reads a local variable it didn't set in
the same call, which FORTRAN-77 leaves undefined;
[section 12](#12-recursive-and-reentrant-routines) has the rules and their costs.

**Layout.** `/[NO]ALIGN` isn't in VAX FORTRAN V5.0, whose structures and common blocks
are always packed, and which is the default here. It comes from a later VAX
FORTRAN, by way of the HP Fortran manual's OPTIONS directive:

| Form | Meaning |
| --- | --- |
| `/NOALIGN`, `/ALIGN=NONE`, `/ALIGN=PACKED` | PACKED for both classes: any byte |
| `/ALIGN`, `/ALIGN=ALL`, `/ALIGN=NATURAL` | NATURAL for both classes |
| `/ALIGN=class=rule`, `/ALIGN=(class=rule,...)` | The rule for that class, packed for a class not named |

The classes are `RECORDS` (or `STRUCTURES`) and `COMMONS`, and the rules
`PACKED`, `NATURAL`, and for `COMMONS` only `STANDARD`. Keywords may be cut
short: `/ALIGN=RECO=NATU`. A **natural boundary** is an INTEGER's, LOGICAL's,
or REAL's length, at most 8; 16 for any COMPLEX; 1 for CHARACTER; for a
substructure or a union the largest of its fields', and for an array its
element's. `STANDARD` is the same, at most 4. A structure laid out by
`NATURAL` has a length that is a multiple of its boundary, so that a record
array's elements stay aligned, and a record of it in static storage is on that
boundary (an AUTOMATIC record only on a longword, all a stack frame's address
promises). A common block's program section is aligned as strictly as its names
need. The setting where a `STRUCTURE` or `COMMON` statement stands is the one
that lays it out, so a program may mix them with `CDEC$ OPTIONS` groups
([section 4](#4-source-lines)). Units that exchange records or share a
block must agree: a record argument of another layout is `RECORDARG`, and a
block declared alike but laid out differently the warning `COMMONLAYOUT`.

## 4. Source lines

A FORTRAN source is laid out in columns, from its days on punched
cards (the language manual's section 1.3). This is *fixed form*, every
file's but a `.F90` file's, whose free form is in [section 13](#13-fortran-90):

| Columns | Field |
| --- | --- |
| 1-5 | the statement label, 1 to 5 digits (blanks and leading zeros don't count) |
| 6 | the continuation indicator: anything but a blank or 0 makes the line part of the statement before it |
| 7-72 | the statement (to 132 with `/EXTEND_SOURCE`) |
| 73-80 | a sequence number, ignored (none with `/EXTEND_SOURCE`) |

A tab within the first six columns ends the label field
(*tab-format* lines): after it, a digit from 1 to 9 is the continuation
indicator, and anything else starts the statement. A C, `*`, or `!` in
column 1, or a blank line, is a comment; a `!` elsewhere starts a
comment to the end of the line, unless it's in a character or Hollerith
constant. A D in column 1 marks a debugging line, compiled with
`/D_LINES` and a comment otherwise. A statement may have 19
continuation lines, or as many as `/CONTINUATIONS=n` says (to 99).

`CDEC$` lines are compiler directives (`CDEC$` in columns 1 to 5, a blank or
tab in column 6, no continuation lines), which may stand anywhere, before a
unit or among its statements:

| Directive | What it does |
|---|---|
| `CDEC$ IDENT 'string'` | The object module's identification. A file is one module, so the file's first IDENT counts, and later ones are ignored. |
| `CDEC$ PSECT /block/ attr[,attr]...` | Changes a common block's program section (`//` for blank common): `LCL` or `GBL`, `[NO]WRT`, `[NO]SHR`, and `ALIGN=n`, a power of two from 0 (a byte) to 9 (a page). |
| `CDEC$ TITLE ['string']`, `CDEC$ SUBTITLE ['string']` | The listing's page headings ([section 3](#3-the-fortran-command)). |
| `CDEC$ OPTIONS /option[/option]...` ... `CDEC$ END OPTIONS` | A group of declarations with their own alignment (nesting to 100 levels). An option is `/[NO]ALIGN[=value]`, as on the command ([section 3](#3-the-fortran-command)), or `/WARN=[NO]ALIGNMENT`, an informational message for each field or common name not on its natural boundary, off unless asked for. A group changes only the classes it names, must be in one unit, after a `SUBROUTINE`, `FUNCTION`, or `BLOCK DATA` statement and before the executable statements, and can't begin or end inside a structure declaration. |

A string is at most 31 printable characters. Every unit of a file that names
a block must leave it with the same attributes (`%FORT-E-PSECTDIFFER`); a
store to a `NOWRT` block is an access violation when the program runs. FORTRAN
sees only one file, so for separately compiled files that disagree it is LINK
that warns, as VMS's does, and the block takes its attributes from the first
module that defines it, so the order of LINK's input can decide whether it is
writable (alignment excepted: the largest counts, and never conflicts):

```text
%LINK-W-MULPSC, conflicting attributes for psect BLK
	in module VNOWRT file DUA2:[000000]VNOWRT.OBJ;1
```

To keep them alike, put such a directive in an `INCLUDE` file with the block's
COMMON statement.

`INCLUDE 'file'` reads a file (type `.FOR` unless given) in the
statement's place. A file is found relative to the file that includes
it: on the host in its directory, on a volume on its device and in its
directory. Included files may include others, ten deep.

`INCLUDE '(module)'` reads a text library's module
(the user's manual's [section 6.5](MANUAL.md#fortran) makes one), found in the first of these that has it:

1. the libraries given with the source: `FORTRAN PROG+MYDEFS/LIBRARY`, in order
   (a library's type is `.TLB` by default);
2. the library or search list the logical name `FORT$LIBRARY` names;
3. `SYS$LIBRARY:FORSYSDEF.TLB`, if there is one: on the system volume,
   govax's modules below as a text library, which `LIBRARY/TEXT` can add
   modules to;
4. govax's internal built-in definition modules.

`INCLUDE 'lib(module)'` reads only that library, found as an INCLUDE file is.

The built-in modules let a program name what VMS defines without having VAX
FORTRAN's FORSYSDEF.TLB. Each holds the names of VMS's definition file of that
name, with their values, as `INTEGER*4` and `PARAMETER` statements:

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
| `$SECDEF`, `$PRCDEF`, `$PQLDEF`, `$LCKDEF`, `$ACCDEF`, `$BRKDEF`, `$OPCDEF` | Other services' flags and blocks |
| `$LIBCLIDEF`, `$LIBDCFDEF`, `$LIBDTDEF`, `$LIBVMDEF`, `$SMGDEF` | The run-time library's other constants |

A module costs a program only the time to read it: a constant makes no code or
storage, its lines stay out of the MACRO file without `/LIST`, and an `EXTERNAL`
in a text library's module (of any library, not only these) reaches the object
module only if the unit uses the name. An `EXTERNAL` statement in the program's
own files always does, used or not, since that's how a BLOCK DATA unit gets linked.

To read them, look in `SYS$LIBRARY:FORSYSDEF.TLB` on the system volume
(`LIBRARY/TEXT/EXTRACT=module`), or make the text library with
`go run ./internal/fortran/sysdef/mkforsysdef` in govax's source directory.
`FORT$LIBRARY` or `/LIBRARY` can name a changed copy.

An INCLUDE's lines appear in the MACRO file only with `/LIST`, as in
`INCLUDE 'limits/LIST'` or `INCLUDE '(TIMES)/LIST'`, and `/NOLIST`, the default,
leaves only comments naming the file ([section 5](#5-the-macro-file)). A
file must itself be listed for an INCLUDE in it to list anything.

`FORTRAN A+B` compiles the files as one source, one after the other, to one
object (and with `/MACRO` one MACRO file) named for `A`. A program unit can even run on from one into the next.

A problem with a line's layout is reported with the line and column;
after an error no object or MACRO file is written, and a fatal error (an INCLUDE
file that can't be read) stops the compilation:

```text
$ FORTRAN BAD
%FORT-E-BADLABEL, statement label field holds "X", which is not a label of 1 to 5 digits
  at line 2 of DUA1:[WORK]BAD.FOR;1
    X   Y = 2
  --^
%FORT-F-INCLOPEN, can't read the INCLUDE file 'NOWHERE': SYSTEM-W-NOSUCHFILE, File DUA1:[WORK]NOWHERE.FOR not found
  at line 5 of DUA1:[WORK]BAD.FOR;1
        INCLUDE 'NOWHERE'
  --------------^
%DCL-E-FORERRORS, 2 error(s) compiling DUA1:[WORK]BAD.FOR;1; no object or MACRO file written
```

## 5. The MACRO file

`FORTRAN/MACRO` writes the compiler's MACRO-32 as a file, which the
command otherwise assembles without keeping, and `/DEBUG` writes it for
the debugger ([section 3](#3-the-fortran-command)). The MACRO file is
meant to be read beside the program it came from. It
starts with what made it, and holds every line of the source as a
comment, with its number, just before the instructions it became, so
comments and declarations appear where they are in the source. Comments name
each INCLUDE file where it starts and ends, and with `/LIST` on the INCLUDE
its lines are there too, each with its include depth before the number.
For this program and its INCLUDE file,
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

`FORTRAN/NOOPTIMIZE/MACRO` writes this `SQUARES.MAR`, the compiler's plain code, which the optimizer's output
([section 9](#9-what-optimize-does)) is an improvement on:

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

Each source line's prefix is one tab stop wide, so tab-format lines keep
their layout. What to look for in the code:

- **The module** is named for the file's first program unit (here the
  PROGRAM statement's name; a main program without one is named
  `file$MAIN`, as section 4.12 of the language manual says), and `.END`
  names the main program, the image's transfer address. Each program
  unit is a routine, a `.ENTRY` with its register save mask, called by
  `CALLS` under the VAX calling standard.
- **Storage is static.** Each routine's variables, arrays, and the
  compiler's cells are in the `$LOCAL` program section, named
  `routine.name` (`SQUARES.I`), so the debugger can
  name them ([section 10](#10-debugging-a-compiled-program)); constants, descriptors, and I/O control blocks are in
  `$PDATA`, read-only; the code is in `$CODE`. The compiler's own names
  have a `$`: `$Cn` a DO loop's count, `$Sn` its step, `$Tn` a
  temporary, `$Kn` and `$Fn` constants, `$Dn` descriptors, `$IOn` I/O
  control blocks, `$Xn` part of an expression set aside, and `$n` a
  label. FORTRAN's label 10 is `SQUARES.L10`. A name longer than MACRO's
  31 characters becomes a numbered one, `.$Nn`, listed in the storage
  map.
- **Common blocks** come first in the file, each once, as long as the
  longest declaration of it in the file, and holding every unit's initial
  values: a program section of the block's name (blank common's is
  `$BLANK`), overlaid, so that LINK starts every module's part at one
  place. A unit's names in it are assignments, `STORE.TOTAL =
  SHARED.$BASE+4`, as are names that EQUIVALENCE overlays, and take no room.
- **Initial values** are in the storage itself: `.LONG`, `.WORD`, `.BYTE`,
  and `.ASCII`, with `.BLKB` for the gaps. A floating value is in
  hexadecimal, its source spelling in the comment; items in a row with one
  value are a repetition, `.LONG 0[1000]`.
- **Dummy arguments** are reached through the argument list:
  `ISQ.N = 4` names N's offset, and `@ISQ.N(AP)` is N.
- **A DO loop** computes its iteration count first, skips the body if
  it is zero or less, and counts down at the end (section 5.3.1.1 of
  the manual); the variable ends one step past its last value.
- **Every branch reaches** however far its target is: a conditional
  branch is the opposite condition's byte branch around a `BRW`.

## 6. FTNRTL, the run-time library

FTNRTL.EXE holds the routines compiled programs call (I/O, STOP, and so
on). It is a shareable image written in MACRO-32, its sources in
`internal/ftnrtl` (`mar/*.mar` and the options file `ftnrtl.opt`), and
built into govax, so it is always there; the system volume has a copy in
`SYS$SHARE` and its sources in `SYS$SOURCES`. RUN and LINK look for it as
for any shareable image (a logical name `FTNRTL`, `SYS$SHARE:FTNRTL.EXE`,
the host library directory) and take govax's built-in one last, so `LINK`
resolves its routines with no options file. Its routines are named
`FTN$...`, and its transfer vector keeps each at a fixed offset, so a
program linked against one FTNRTL runs with any later one.

It has these routines, which MACRO programs can call too:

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
| `FTN$READ_KF(icb, unit, format, key, keyid, match)`, `FTN$READ_KU(icb, unit, key, keyid, match)` | Start a keyed READ (`key` a descriptor, `keyid` by value, -1 with no KEYID=, when the unit goes on with its last; `match` by value: 0 KEY= or KEYEQ=, 1 KEYGE=, 2 KEYGT=, 3 KEYNXT=, 4 KEYNXTNE=, 5 KEYLE=, 6 KEYLT=): until indexed files, OPEDEFREQ or NOTIMP |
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

The routines from `FTN$LEN` on are those of intrinsic functions MTHRTL hasn't,
for a program that passes the function's name as an argument; a reference to
the function is written in line.

A list-directed statement writes `SYS$OUTPUT`, with FORTRAN carriage
control: each record begins with a blank (a new line at the terminal),
and holds at most 80 bytes after it. A number's field begins with a blank of its
own, which at a record's start is that carriage control; a text has none, so
one that starts a record gets a blank first. These layouts are those of VMS's
FORTRAN run-time library, checked against it. Each value is in its type's format (the
*Language Reference Manual*'s Table 7-1): a LOGICAL\*2 or \*4 as ` T` or
` F` (L2), a LOGICAL\*1 or BYTE as an integer in 5 columns (I5), an
INTEGER\*2 in 7 columns (I7), an INTEGER\*4 in 12 (I12), a REAL as
`1PG15.7E2`, a REAL\*8 as `1PG24.16E2` (`1PG24.15E3` in G_floating), a
REAL\*16 as `1PG43.33E4`, a COMPLEX as its two parts in `1PG14.7E2`
(`1PG23.16E2` for COMPLEX\*16, `1PG23.15E3` in G_floating, `1PG42.33E4` for
Fortran 90's `COMPLEX(16)`) between `(`, `,`, and `)`, and text as itself. `1PG15.7E2` shows 7 significant digits: a magnitude from 0.1
up to 10\*\*7 in fixed-point form, followed by 4 blanks; any other, zero
included, with an exponent. The wider formats are the same with their own
digits, and an exponent of 2, 3, or 4 digits:

```text
      PRINT *, 42, .TRUE., 'IT''S', 3.4, 0.25, 1234567.0, 1.0E-5, 0.0
         42 TIT'S   3.400000      0.2500000       1234567.      9.9999997E-06
 0.0000000E+00
```

(1.0E-5 shows as `9.9999997E-06` because the F_floating value nearest
it is just below it.) The same at REAL\*8:

```text
      PRINT *, 1D0/3D0, 1D16, 0D0
 0.3333333333333333      1.0000000000000000E+16  0.0000000000000000E+00
```
 A value that doesn't fit in what's left of the
record starts the next one: the first record above, at 78 bytes, had no
room for the last REAL. Only a text longer
than a record is split, filling as many records as it needs. With
`SYS$OUTPUT` a print file, such as a command procedure's `/OUTPUT=`
log, each record's carriage control becomes the record's print control
(a line, a blank line first, a new page, overprinting, a prompt), as a
terminal shows it, rather than a character of the record.

A COMPLEX value has no blanks inside it (the manual's 7.3.1.2), so each part's
field is written without its blanks, with one blank before the value, as
every other number's field begins with one:

```text
      PRINT *, (1.0, -1.5), (0.0, 0.08)
(1.000000,-1.500000) (0.0000000E+00,7.9999998E-02)
```

A list-directed READ or ACCEPT takes values separated by blanks, tabs, record
ends, and at most one comma between two. A comma with no value before it is a
null value, which leaves its item as it was; a slash ends the statement, leaving
the rest; `3*5` is three values and `3*` three nulls. A number goes to any
numeric item, truncated for an integer (14.6 is 14); `T`, `F`, `.T`, or `.F`, in
either case with anything after them, goes to a logical, as does a number;
`(re,im)` goes to a COMPLEX, as does a number alone, the real part; `'text'`
goes to a CHARACTER item, cut off or padded with blanks, and may run across
records. What can't start a value (`ABC`) is `%FOR-F-LISIO_SYN`; a value of the
wrong kind for its item, or a number too large for it, is `%FOR-F-INPCONERR`.
Either way the item keeps its value.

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
`@SYS$SOURCES:BUILDFTN`, which builds it and installs it in `SYS$SHARE`
as a new version (the user's manual's [Rebuilding FTNRTL and the macro
library](MANUAL.md#rebuilding-ftnrtl-and-the-macro-library)). Or build one of your
own elsewhere and point the logical name at it. With the 21 `.MAR` files
and `ftnrtl.opt` on your volume:

```text
$ MACRO FTN_VECTOR,FTN_CONTROL,FTN_UNITS,FTN_STATEMENT,FTN_FORMAT,FTN_EDIT
$ MACRO FTN_FLOAT,FTN_LISTOUT,FTN_LISTIN,FTN_NAMELIST,FTN_INTERNAL,FTN_OPEN
$ MACRO FTN_INQUIRE,FTN_POSITION,FTN_UNFORMATTED,FTN_DIRECT,FTN_RECORD
$ MACRO FTN_KEYED,FTN_INTRINSICS,FTN_SYSTEM,FTN_ALLOC
$ LINK/SHAREABLE=FTNRTL/NOSYSLIB FTNRTL/OPTIONS
$ DEFINE FTNRTL DUA1:[WORK]FTNRTL.EXE
```

## 7. Differences from VAX FORTRAN

**What isn't there.** These parts of VAX FORTRAN V5.0, or of its compiler, govax leaves out:

| What | What happens |
| --- | --- |
| `DICTIONARY` | `%FORT-E-NOTIMPL`: there is no Common Data Dictionary |
| Files on the host, for a running program | A program's RMS reaches only mounted volumes; the compiler itself reads and writes either |
| Object modules from the compiler | The command assembles the compiler's MACRO-32 with govax's MACRO; the object is MACRO's but for its headers |
| The debugger's FORTRAN language | It reads compiled names from the MACRO file, and its language stays MACRO ([section 10](#10-debugging-a-compiled-program)) |
| Parallel directives | `CPAR$` lines are comments, and `NWORKERS` is 1 |
| Threads, HP Fortran's `/REENTRANCY` and `NON_RECURSIVE` | A RECURSIVE routine is safe under ASTs and handlers; there are no threads to be safe under, and `OPTIONS /NORECURSIVE` exempts a unit from `/RECURSIVE` |
| Output identical to VAX FORTRAN's | Object code, messages, and listings are govax's own, by design |
| HP Fortran's `/CONVERT` qualifier and `OPTIONS /CONVERT` | VAX FORTRAN had neither; OPEN's `CONVERT=` and the logical name `FOR$CONVERTnnn` give a unit its conversion ([section 2](#2-what-the-compiler-accepts)), the name without recompiling |
| A few corners of Fortran 90 | `%FORT-E-NOTIMPL` where each stands; [section 13](#13-fortran-90)'s "What Fortran 90 isn't here" lists them |

What a program can see of the optimizer is in [section 9](#9-what-optimize-does).

**Choices.** Where the manuals at hand don't settle a rule, govax makes a choice.
No VAX FORTRAN compiler was available to check these, though many rest on VMS's
FORTRAN run-time library, which could be run:

- `/CONTINUATIONS` allows 0 to 99, and 19 without it (39 in free form, [section 13](#13-fortran-90)).
- `/NOCHECK` is the default. The manuals at hand don't state VAX FORTRAN's, which
  may have had `OVERFLOW` on: a program that counts on that says `/CHECK=OVERFLOW`.
  What a check does when it fails, a dummy's `(1)` being open-ended, and
  `/CHECK=UNDERFLOW` being a severe condition are govax's choices. So are `POINTERS`, its one
  keyword for pointers and allocatable arrays, and its conditions, FOR numbers 311 (`NOTASSOC`) and
  312 (`UNALLOCATED`), with their texts.
- `/WARNINGS`: of the keywords, only `DECLARATIONS` is in the manuals at hand (`ARGUMENT_CHECKING` is
  the HP Fortran compiler's). `UNUSED` and `ALIGNMENT`, the default, what `/WARNINGS` alone means, what
  each message says, and `HOSTHIDDEN` and `UNREAD`, with the names each leaves out, are govax's.
  `/WARNINGS=NONE` gives only what each unit starts with, so a source's own
  `CDEC$ OPTIONS /WARN=ALIGNMENT` still gets its messages.
- `/STANDARD`: the manuals at hand give `SYNTAX` and `SOURCE_FORM` and no more. What's flagged comes from the
  language manual's blue print, FORTRAN-77's own rules, and for `F90` the Fortran 90 standard (its numbered syntax
  rules, section 3's source form, chapter 13's intrinsic procedures, and B.2's obsolescent features), with Fortran
  95's additions and its obsolescent and deleted lists, as the HP Fortran manual gives them; `F77`, `F90`,
  `OBSOLESCENT`, the standard each unit gets by default, and the messages are govax's. No keyword covers what a
  program means but the few things `OBSOLESCENT` and a constant expression's intrinsic functions need it for, nor
  does any OPTIONS statement take it.
- The debugger: its language stays MACRO, unlike VAX FORTRAN's, which wrote debugger records of its own language, and
  what it knows of a variable it reads from the MACRO file, so it needs that file as it does for source lines.
  `$LINEn`, the layouts, the messages about subscripts and pointers (`NOTALLOC`, `NOTASSOC`), and a break at a
  routine stopping after its entry code are govax's.
- A traceback's line numbers come from a table govax's MACRO writes when the MACRO file says it was compiled
  (a `; TBT$ FORTRAN` comment after `.IDENT`); VMS's MACRO, assembling the same file, writes none, so its
  traceback shows no lines ([section 3](#3-the-fortran-command)).
- `/NOF77`: the four rules are the manual's. A dummy's name in EXTERNAL staying the dummy is govax's choice.
- `/DEBUG`: the keywords are as remembered of VAX FORTRAN's and as MACRO's own, the manuals at hand giving none.
  `/DEBUG` with the debugger's symbols writing the MACRO file, even with `/NOMACRO`, is govax's, since its debugger
  reads that file.
- In a tab-format line, the tab stands for the columns before column 7,
  so the statement still ends at column 72 (or 132).
- A line whose first nonblank character is `!` is a comment line, and
  doesn't end a statement whose continuation lines follow.
- Lines aren't padded with blanks to column 72: a character constant
  continued from a short line goes straight on to the next.
- `CPAR$` lines (parallel directives) are comments.
- INCLUDE files are found relative to the including file, ten deep at
  most, and modules in the order [section 4](#4-source-lines) gives. The
  language manual gives INCLUDE's forms and its `/NOLIST` default; the rest is
  in a User Manual not at hand, as is which file `A+B`'s output is named for.
- `FTN$STOP` and `FTN$PAUSE` write to `SYS$OUTPUT`.
- The file statements' rules that VMS's run-time library applies when the
  program runs (a keyword's text, OPEN's combinations, RECL's need) are checked
  at compile time too where the values are constants (`%FORT-E-KEYCHOICE`,
  `OPENCONFLICT`, `NEEDRECL`, `RECORDUNIT`, `RECORDFORM`, `KEYEDREC`,
  `USEROPENNAME`); INQUIRE by both a unit and a file is an error, where VMS's
  library answers for the file.
- `CONVERT=` follows VMS 7.1's FORTRAN run-time library, which a probe ran (each
  conversion's pairs, what a failure does, `FOR$CONVERTnnn`'s rules, a keyed READ's key
  value going to RMS unconverted, so its bytes are the program's and not the file's).
  govax's own choices: a RECORD's or a derived type's object is its bytes, unconverted,
  as VMS's library writes a RECORD (gfortran converts each component); FLOCONFAI's user
  PC is always the failing item's call, where VMS's library sometimes gave 0; and
  `FOR$CONVERTnnn` is read, and a bad value refused, for a formatted unit too, which
  VMS's runs showed only with a good value.
- REWIND, BACKSPACE, and ENDFILE leave a unit with no current record for
  REWRITE or DELETE, as the language manual says any statement does; VMS's
  runs showed it only after a WRITE and a DELETE by number.
- The statements without a unit, and a unit `*`, use VMS's default units
  -1 to -4 (-1 for PRINT and `WRITE (*,...)`, -2 for TYPE, -3 for ACCEPT,
  -4 for `READ f` and `READ (*,...)`); which statement uses which isn't
  known from VMS.
- An I/O error is signaled when its statement ends, after the statement's
  items (and any function they call) have run; VMS's run-time library may
  signal it sooner.
- A FORMAT's groups may nest 8 deep inside its own parentheses (VMS takes
  8 and refuses 16), and a comma is optional around an H constant, as it
  is around a character constant.
- At `PAUSE`, DCL's `DEBUG` is govax's console `DEBUG` (as at any
  `LIB$PAUSE`), not the VMS debugger attached to the program.
- Where one file holds both a routine and a reference to it, the
  compiler checks them against each other: a FUNCTION's type, a
  SUBROUTINE called and not referenced as a function, the number of
  arguments, and that alternate return specifiers are in the places of the
  routine's `*`s. VAX FORTRAN compiled each unit alone and couldn't.
- An alternate return specifier has no longword in the argument list
  (`CALL CHECK(A, B, *10, *20, C)` is `CALLS #3`), and the number RETURN i
  chooses comes back in R0, 0 from a plain RETURN; a MACRO routine a FORTRAN
  program calls with specifiers does the same. The language manual doesn't
  say how VAX FORTRAN laid these out.
- A statement function's actual argument is assigned to a temporary of its
  dummy argument's type and length, as an assignment would, unless it is a
  constant or a variable of that very type and length, which is used where it
  is; so a CHARACTER one is cut or padded to the dummy's length, and the value
  to the function's. The language manual doesn't say. A dummy argument named
  for a `CHARACTER*(*)` name is an error (`%FORT-E-STMTFUNCLEN`), FORTRAN-77's
  rule.
- Changing a DO loop's control variable inside the loop is an error
  (the manual forbids it; govax checks the loop's own statements).
- `.TRUE.` is the longword -1 and `.FALSE.` 0 (only bit 0 counts); on
  LOGICAL values `.AND.`, `.OR.`, and `.NOT.` work bit by bit, as they
  do on INTEGERs.
- A name only declared, never used, is a variable, and gets storage.
- A program unit's name names nothing else in its file: with a main
  program called TEXT, TEXT can't be a variable or dummy argument of
  another unit in the file (`%FORT-E-BADUSE`), which FORTRAN-77 seems to
  allow in a unit that doesn't refer to the program.
- A COMPLEX\*8 product is computed in line, as
  `(ac - bd, ad + bc)` with each product and sum rounded to F_floating, since
  MTHRTL has no routine for it; a COMPLEX\*16 product calls `OTS$MULCD_R3`
  (or `OTS$MULCG_R3`), and a COMPLEX quotient `OTS$DIVC`, `OTS$DIVCD_R3`,
  or `OTS$DIVCG_R3`. The routines work the same way, an instruction at a
  time: `(ac - bd, ad + bc)`, and for a quotient `c*c + d*d`, then
  `(ac + bd)` and `(bc - ad)` each divided by it, with c and d first scaled
  by a power of two so the sum of squares can't overflow or underflow. (On
  VMS 7.1, `OTS$MULCG_R3` and `OTS$DIVCG_R3` give the same bits.) So a
  part can differ from the exactly rounded value in its last bit. A
  quotient by a REAL or INTEGER, whose imaginary part is a constant 0.0,
  divides each part instead, as a REAL quotient is rounded. A constant
  expression's product or quotient is computed the same way, so it has the
  value the program would compute.
- A power is computed by MTHRTL's `OTS$` routines (`OTS$POWJJ`, `OTS$POWRJ`,
  `OTS$POWDD`, `OTS$POWCJ`, and the rest), but for an INTEGER or REAL base
  with a constant exponent from 1 to 8, which is multiplied out in line:
  `X**2` is `X*X`. Either way, and in a constant expression too, a power to an
  INTEGER exponent is repeated squaring, rounded at each product, and for a
  negative exponent the product of the squares' reciprocals,
  so `X**7` is `(X * X**2) * X**4`, each product rounded, and
  `2.0 ** (-127)` is in range though `2.0 ** 127` isn't. A positive power has
  VMS's exact bits. A negative one can differ from VMS's routine in its last bit
  (70 of 192 values tried), whose method couldn't be found. A COMPLEX power is
  always called, its products and quotients computed as the routines
  above compute them. An INTEGER\*2 to an
  INTEGER\*2 power (or to a small constant) is an INTEGER\*2, so with `I2` at
  10, `I2**5` wraps to -31072; in line, an INTEGER power that overflows wraps,
  where the routine signals `SS$_INTOVF`. A REAL\*4 and a REAL\*8 are
  computed by `OTS$POWRD` or `OTS$POWDR` in D_floating, and both in G_floating
  under `/G_FLOATING`, which has no such routine. Zero to a power of zero or
  less is an error in a constant expression, and `MTH$_UNDEXP` when the
  program runs. MIN, MAX, MOD, DIM, IAND, IOR, and IEOR need arguments of
  one kind.
- An intrinsic function's arguments must be of one kind (but CMPLX's two),
  and a generic name selects by the highest of their types, as in a mixed
  operation: `MAX(I2, 5)` is IMAX0, an INTEGER\*2, since the constant fits a
  word, and `MAX(I2, J)` with J an INTEGER\*4 is JMAX0. A specific name for
  INTEGER\*2 arguments takes an INTEGER constant that fits one (`IIABS(5)`), but
  no other argument of another type. LOGICAL arguments are taken only where
  Table D-3 lists them (ZEXT, CHAR).
- IIBITS, IIBCLR, and IISHFTC return an INTEGER\*4, as Table D-3 prints them,
  computing in a word and sign-extending it: with `I2` at -1, `IBCLR(I2, 0)` is
  the INTEGER\*4 -2. IIBSET returns an INTEGER\*2, and BITEST a LOGICAL\*2.
- The intrinsic functions that choose a value (ABS, MAX, MIN, DIM, SIGN) are
  computed before the statement that uses them, as a function's call is, so in
  `IF (I .NE. 0 .AND. MAX(10/I, 1) .GT. 2)` the quotient is computed even when
  `I` is 0. MOD of INTEGERs is `X - (X/Y)*Y`, which a zero Y ends with the
  divide-by-zero trap. ISHFT by a constant count is written in line, a count
  of the integer's width or more giving 0.
- A generic intrinsic function's name passed as an argument is its specific
  name for the default integer, or else for a REAL\*4 (`IABS` is JIABS, `INT`
  JINT), by `/[NO]I4`. JZEXT and IZEXT passed read a word whatever they are
  given, so a passed JZEXT given an INTEGER\*4 loses its high word; CHAR passed
  reads a byte. SIZEOF can't be passed (`%FORT-E-NOTPASSABLE`).
- Variables are placed in `$LOCAL` at their natural alignment, at most
  a longword's: a `LOGICAL*1` or a CHARACTER variable anywhere, an
  `INTEGER*2` on a word, the rest on a longword.
- An integer constant from -32768 to 32767 beside an INTEGER\*2 or a
  shorter logical is a word, as the language manual's 2.2.1.1 says, so with
  `I2` at 100, `J = I2*1000` wraps to -31072. Two constants are computed in
  the default integer, so `30000+30000` is 60000. Two LOGICAL\*1s or BYTEs in
  arithmetic are an INTEGER\*2; a LOGICAL beside an INTEGER takes that
  INTEGER's length.
- A constant assigned to a short variable may have the variable's unsigned
  range too (`B = 255` in a BYTE is -1); past that it is an error.
- A letter given a type by two IMPLICIT rules is an error.
- A common block's names have no gaps between them, whatever their types.
  In `$LOCAL`, an EQUIVALENCE group goes on the boundary of its strictest
  member, the others where the lists put them.
- The standard's rules the manual doesn't state are errors: a dummy argument
  or function result in COMMON or EQUIVALENCE, a name in two blocks, two blocks
  associated, DATA for a dummy argument, a function result, or blank common.
- DATA may initialize a named common block in any unit, not only BLOCK DATA,
  though a BLOCK DATA unit may initialize only names in common blocks.
- Blank common's program section is `$BLANK`, and an unnamed BLOCK DATA's name
  is `file$DATA`, so a file holds at most one.
- An EXTERNAL name is a reference in the object module whether or not code
  uses it, so LINK reports one that nothing defines. A name the same file
  defines is left out, since MACRO refuses a `.EXTRN` of its own routine.
- A character or Hollerith constant may initialize a LOGICAL item as it may a
  number, and INTEGER and LOGICAL constants initialize each other's items, as
  assignment converts them. A REAL literal for a `REAL*8` item is rounded from
  its exact value: `DATA D /0.1/` is 0.1 in D_floating.
- A REAL literal in a REAL\*8 expression or assigned to a REAL\*8 keeps its
  exact value, as the manual's 2.3.1.2 says of a literal in a higher-precision
  expression: `D = 0.1` is 0.1D0, not the REAL\*4 value widened.
- `FUNCTION F*8(X)`, a length with no type keyword, gives the length to
  the type F has from its first letter (here `REAL*8`).
- Without `/CHECK=OVERFLOW`, integer overflow isn't detected (the result
  wraps); an integer division by zero always ends the program with the VAX's
  divide-by-zero trap.
- A constant passed as an argument is read-only: a routine that assigns
  to its dummy argument gets an access violation.
- Without `/CHECK=BOUNDS`, a substring's bounds that aren't constants aren't
  checked when the program runs: a substring past its
  variable's end reaches the bytes after it, and one whose last position is
  before its first moves or compares the characters an unsigned word of its
  length says, so `S(5:4)` is empty but `S(5:3)` is 65535 characters long.
  Nor is a substring of a passed-length dummy argument checked against its
  length when compiling, but for a constant bound less than 1 or a first
  position after the last.
- A character constant passed as an argument is passed by descriptor. VAX
  FORTRAN's compiler and linker together pass one given to a numeric dummy
  argument as a Hollerith constant, wherever the routine is. govax's LINK can't,
  so that happens only when the file holds the routine; otherwise a routine with
  a numeric dummy argument is given the descriptor (`%REF('ABCD')` says which is
  meant). The file's routine is also checked: a Hollerith constant can't go to
  its CHARACTER dummy argument (`%FORT-E-HOLLCHAR`).
- A procedure's `%DESCR`, and a CHARACTER function passed by default, is a class
  S descriptor of data type `DSC$K_DTYPE_ZEM`, its length the function's, or 0 for
  any other procedure; the manuals don't give these. An EXTERNAL name that a
  type statement or IMPLICIT makes CHARACTER is taken for a CHARACTER function,
  even if it is a subroutine, by caller and dummy alike.
- `%DESCR` of an assumed-size array describes its first element, as passing a
  CHARACTER one does.
- A CHARACTER array passed whole is described by a class A descriptor, and an
  assumed-size one by its first element's class S descriptor (a routine reads
  only the length and the address of either). A concatenation longer than
  65535 characters isn't reported.
- List-directed output's records hold 80 bytes after their carriage
  control; values follow one another with no blanks between them but
  their fields' own; a text that doesn't fit begins a new record; zero
  is written with an exponent (`0.0000000E+00`). `PRINT *` and `WRITE
  (*,*)` both write `SYS$OUTPUT`. All of this is VMS's library's.
- List-directed input takes what the language manual refuses, as VMS's
  library does: a number alone for a COMPLEX item, and a number for a
  LOGICAL item (`1` stores 1). `0*7` stores the 7, then is
  `%FOR-F-LISIO_SYN`.
- A formatted record written to a unit holds 133 bytes with its carriage
  control, and one read holds 199 (`%FOR-F-OUTSTAOVE`, `%FOR-F-INPRECTOO`), the
  limits VMS's library showed writing a file and reading a procedure's data.
  At a terminal a READ takes as much of a line as the unit's record holds, 133
  characters by default, as VMS's library did: a longer line is
  `%FOR-F-ERRDURREA` with `-RMS-W-TNS`, and what is left of it is the next
  READ's line.
- Without OPEN, a blank in a numeric input field is a zero (BLANK='ZERO', the
  language manual's default with no OPEN), so `1 2` under I3 is 102; BN and BZ
  in the FORMAT change it.
- Units 5 and 6 at a terminal may each be read and written; elsewhere a READ
  of unit 6 is `%FOR-F-ERRDURREA`, as VMS's library gave, and a WRITE of unit 5
  is what RMS allows SYS$INPUT. Reading unit 6 at a terminal wasn't checked on
  VMS.
- A `+` record after a line that ended starts a new line at govax's terminal,
  where VMS's would overprint the line before ([section 2](#2-what-the-compiler-accepts)).
- Namelist input to an array follows the language manual; VMS's library
  couldn't be made to read one from MACRO, so it is unconfirmed.
- ERRSNS reports every I/O error since its last call, those taken by ERR=,
  END=, or IOSTAT= too; whether VMS's library saves those wasn't checked.
- Structures: "the same structure" for an aggregate assignment is the same
  declaration, even if another is declared alike. A map's field names share their
  structure's level, so they must differ from the other maps' and the structure's.
  A union may have one map, and a map no fields; a structure must declare something.
  A field named like an operator (`EQ`, `TRUE`) gets a warning.
- Records: a record in `$LOCAL` is on the boundary its length gives it, at most a
  longword (under `NATURAL`, its structure's). A record may go only to a dummy
  record of its form, not even to a byte array, and a dummy record takes only such a
  record; an argument by `%VAL` or `%DESCR`, as `%VAL(%LOC(R))`, isn't compared. Forms
  are compared across one file's units only. `(R)` in parentheses is an error, not
  a copy. A record longer than 65,535 bytes can't be an I/O item (`RECORDIOSIZE`),
  and one overlapping itself through a union moves in no defined order. Identical
  initial values may be repeated by other units of a file (`DATATWICE` otherwise).
- Typeless constants: bits that are a reserved operand are an error (`BADTYPELESS`)
  in an expression, where only a move keeps them. An octal or hexadecimal constant
  can't be a CHARACTER value (`NOCHARVALUE`). A PARAMETER's constant with nonzero
  digits past its type is an error, where DATA's is cut as section 4.3 says.
- AUTOMATIC: a name's EQUIVALENCE group is all in the frame, and can't have a member
  in a block, SAVE, STATIC, or with an initial value. A SAVE with no list leaves
  AUTOMATIC names in the frame. Both AUTOMATIC and STATIC are allowed in a main
  program. A variable given to `ASSOCIATEVARIABLE=` is the program's to keep alive;
  one in the frame gets the warning `ASSOCFRAME` (ours).
  A frame too large for the stack with paging off ends the image with `SS$_ACCVIO`
  and no message; with paging on the stack grows.
- Recursion ([section 12](#12-recursive-and-reentrant-routines)), none of it in VAX
  FORTRAN V5.0 and all of it from the HP Fortran manual, read for its DEC dialect:
  - The manual's 5.17 says the local variables of recursive subprograms are saved by
    default, and its 5.3 that they are automatic. govax follows 5.3.
  - A recursive function's own name with an argument list is a call, with or without
    `RESULT`, as Fortran 90 has it for a scalar result. gfortran refuses that without
    `RESULT` ("refers to the result variable"), so a program meant for both should use
    `RESULT`.
  - An EQUIVALENCE group is static if any member must be, and otherwise in the frame
    whole.
  - A frame variable is on a longword at most, whatever `/ALIGN` asks: CALLS leaves SP on
    a longword, and the VAX doesn't fault on unaligned data.
  - Frame variables aren't cleared at entry, and `/CHECK` doesn't look for one read
    before it's set.
  - `ASSOCFRAME`, the warning for an associated variable in the frame, is govax's.
  - A run-time library statement unwound by a handler ([section 8](#8-calling-vms-from-fortran)) is told apart from
    a new one on the same unit by its frame, and a recursive routine called again after
    the unwind gets the same frames: a statement on that unit from deeper than the gone
    one, before any statement at its depth or above, is `RECIO_OPE`. Nothing in the
    frames tells the two activations apart.
  - In the debugger, a DEPOSIT to a register of an outer call level goes where the RET
    will restore it from (VMS's run didn't settle it); an outer level's SP and PSL can't
    be changed.
- Fortran 90 ([section 13](#13-fortran-90)). There was never a VAX Fortran 90 to ask,
  so where the standard leaves a choice to the processor, govax chose, and its run-time
  library's side of every choice is FTNRTL's own:
  - Kinds are byte sizes (`REAL(8)`, `INTEGER(2)`), as DEC's later compilers numbered them.
    INTEGER(1) and COMPLEX(16) are added types; REAL(8) is D or G by `/G_FLOATING`.
  - Arrays at run time are VMS's class NCA descriptors, and a module file is Fortran text
    of govax's own form (`NAME.F90$MOD`), with the search order and the stamp that ties a
    module's users to the module they were compiled against. A module's variables are
    static whatever SAVE says.
  - Every pointer starts disassociated, and storage ALLOCATE makes with pointers in it is
    cleared, as Fortran 95 has it (Fortran 90 says undefined). COMMON may be reached by any
    pointer; ASSOCIATED of a zero-sized target is false.
  - ALLOCATE and DEALLOCATE with STAT= stop at their first failing object. A zero-sized
    allocation takes a block of 8 bytes. An unwind past a routine leaves its heap blocks
    allocated until its next entry.
  - FOR numbers 301 to 312 and their condition names (`ALREADYALLOC`, `NOTALLOC`,
    `BADARRDESC`, `BADDEALLOC`, `BADREPEAT`, the I/O statement conditions 306 to 310,
    `NOTASSOC`, `UNALLOCATED`) are govax's, as is `%DEBUG-W-NOTALLOC`.
  - A null argument (`CALL S(A,,B)`) through an explicit interface passes 0, as an absent
    OPTIONAL argument does.
  - RANDOM_NUMBER's first seed is 1234567; DATE_AND_TIME's zone is the logical name
    `SYS$TIMEZONE_DIFFERENTIAL`, a positive one written without a `+`.
  - In I/O: BLANK= is 'NULL' under `/F90` for an internal file and a unit no OPEN
    described, though INQUIRE answers 'ZERO' for such a unit; STATUS='REPLACE' gives the
    new file the erased one's version when it was the highest; units 6 and `*` are
    distinct, so a record left open on one isn't continued by the other; a record left
    open on a unit other than a terminal stays open across a terminal READ.
  - `/STANDARD=F90`, OBSOLESCENT, `/WARNINGS`' HOSTHIDDEN and UNREAD, and `/CHECK=POINTERS`
    are govax's, with every message's text.
- Directives: a file is one module, so the first IDENT is the file's, where VAX
  FORTRAN made a module per unit. `ALIGN=` takes a number as written, not a
  PARAMETER's name. Choosing a PSECT attribute two ways for one block is an error,
  though the manual forbids only LCL with GBL.
- `/ALIGN` isn't V5.0's. Its grammar is the HP manual's, and what that manual leaves
  to its *User Manual* is govax's: every boundary but those it states, COMPLEX on an
  octaword by the author's choice past its "up to 64-bit"; a union's length isn't
  rounded up, only a structure's; a packed structure as a field of a natural one goes
  on its largest field's boundary; an AUTOMATIC record is only on a longword; a
  `CDEC$ PSECT ALIGN=` smaller than a block's layout needs is an error; `/WARN=ALIGNMENT`
  is off by default, where the HP compiler's is on; a group can't begin or end inside a
  structure declaration, and may come before a main program's first statement.

## 8. Calling VMS from FORTRAN

A FORTRAN routine follows VMS's calling standard, so a system service or an RTL
routine is called as any other routine is: as a function for its status, or with
CALL if the status doesn't matter. `testdata/fortran/vmstour.for` is one program
that does all of what follows, and the excerpts here are from it.

**Definitions.** `INCLUDE '($SSDEF)'` and its neighbors ([section 4](#4-source-lines)) give VMS's names
their values, and `INCLUDE '($SYSSRVNAM)'` declares each service as an INTEGER\*4
function. An RTL routine's name you declare yourself. With `IMPLICIT NONE`, or when
the name's first letter would make it REAL, you must; `L` is a safe start for
`LIB$` and `S` isn't.

**Arguments.** A numeric argument goes by reference and a CHARACTER one by descriptor,
which is what most services want. `%VAL` passes a value, `%REF` a CHARACTER's address,
`%DESCR` a descriptor, and `%LOC` is an address as a number. An argument left out
is a longword of 0, in a function reference as in a CALL. A status's low bit says
whether it succeeded, which is all `.NOT.` tests in an INTEGER:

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

A service govax doesn't have is still there to link against. Calling one signals
`SS$_UNSUPPORTED` and `%GOVAX-E-NOTIMPL` with its name, as a missing RTL routine does.
`$SNDJBC(W)` and `$GETQUI(W)` work the batch queues (the user's manual's [6.7 Batch queues](MANUAL.md#67-batch-queues)),
with `$QUIDEF`, `$SJCDEF`, and `$JBCMSGDEF` for their codes and statuses.

**Strings.** The `STR$` routines write any class of descriptor. A CHARACTER variable is a
fixed string, padded with blanks or cut, and cutting it is the warning `STR$_TRU`. Those
that give a string a new length, `STR$APPEND` and `STR$PREFIX`, can't use a fixed string
at all, and signal `STR$_ILLSTRCLA`. A position off the string is no failure: the
routine uses the nearest that makes sense and returns the success `STR$_ILLSTRPOS` or
`STR$_ILLSTRSPE`. A character passed to `STR$DUPL_CHAR` goes by `%REF`.

The arithmetic routines, `STR$ADD`, `MUL`, `DIVIDE`, `RECIP`, and `ROUND`, work on
decimal numbers of any length, each passed as three arguments: a sign (0 or 1; only its
low bit counts), the power of ten its digits are multiplied by, and the digits, a string
read up to its first character that isn't a digit. A result comes back the same way.
`STR$ADD`, `MUL`, and `RECIP` give their digits without leading zeros, their trailing
zeros moved into the exponent: -1000 plus .0002 is sign 1, exponent -4, and digits
`9999998`, and 999 plus 1 is digits `1` and exponent 3. `STR$DIVIDE`'s seventh argument is
the digits wanted after the decimal point and its eighth 1 to round or 0 to truncate;
`STR$ROUND` keeps a number of significant digits; `STR$RECIP`'s second number is a
precision limit, the quotient's last place the first power of ten below it. A CHARACTER
variable takes a shorter result right-justified, with zeros before it. A zero divisor
signals `STR$_DIVBY_ZER`:

```fortran
      CHARACTER*20 C
      INTEGER CSIGN, CEXP, STATUS, STR$DIVIDE
C     22 / 7 to six places, rounded: 3142857 times 10**-6,
C     C '00000000000003142857'.
      STATUS = STR$DIVIDE(0, 0, '22', 0, 0, '7', 6, 1, CSIGN, CEXP, C)
```

Each rule is VMS 7.1's, from a probe of its routines (`testdata/str113`), but one: a
precision limit of zero, from which VMS's `STR$RECIP` never returns, is `LIB$_INVARG`.

**Condition handlers.** A handler is an INTEGER\*4 function of the signal array and the
mechanism array, set with `CALL LIB$ESTABLISH(name)` and an `EXTERNAL name`. It's for the
routine that established it and what that calls. The value it returns, `SS$_CONTINUE` or
`SS$_RESIGNAL`, says what happens next, unless it unwinds:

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

`$UNWIND` to the mechanism's depth goes on in the establisher just after the call that
failed, here at `OPENED = 1`. One more goes to the establisher's caller, so `OPENED`
returns, and its value is the R0 the handler left. A handler is called again, with
`SS$_UNWIND`, for each frame the unwind removes. `LIB$SIG_TO_RET` as a handler does the
same without any of this, and the routine returns the condition as its status.

Of FTNRTL's errors with no `ERR=` or `IOSTAT=`, a handler can go on from `INPCONERR`,
which is signaled at its item, so the statement goes on with the item 0 or unchanged
by its edit descriptor; and from `OUTCONERR` and `FORVARMIS`, signaled when the statement
ends. FTNRTL stops for the others, as VMS's library does: a handler can unwind, but if it
continues, the image ends with the condition's message and status. A statement unwound
from is gone, a record it began isn't written, and the unit is free again. During a
statement, a handler's or an AST's statement on the same unit is `RECIO_OPE`, which stops;
that includes a function in a PRINT's list that PRINTs. On another unit or an internal
file it works.

`LIB$FIXUP_FLT` replaces a reserved floating operand and restarts the instruction.
`LIB$INT_OVER`, `LIB$DEC_OVER`, and `LIB$FLT_UNDER` turn their traps on or off for the
calling routine alone, from then on. `LIB$SIG_TO_STOP` makes a condition one that can't be
continued.

**AST routines.** An AST routine is a SUBROUTINE. Its one argument is the AST parameter
**by value**, where a dummy argument expects an address, so `%LOC(PARAM)` is how to read
it. A routine can't name itself in an EXTERNAL statement, so one that sets its own timer
again gets its address from elsewhere, and uses `%VAL`:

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

An AST can arrive between any two instructions, so a variable both sides use should be
`VOLATILE`, as `TICKS` is here. **FORTRAN's variables are static:** if an AST routine calls a
routine the interrupted code was in the middle of, the two share its variables and
the compiler's temporaries, and overwrite each other. Declaring the routine `RECURSIVE`
gives each call its own of both ([section 12](#12-recursive-and-reentrant-routines));
`AUTOMATIC` alone gives each call its own variables, but not its temporaries.
FTNRTL itself is safe to call from an AST, holding ASTs off while its own lists change.

**Exit handlers.** `$DCLEXH` takes a block of four longwords or more: a 0 for VMS's own use,
the routine's address, the number of arguments the routine gets, and the address where VMS
puts the status, which is the first of them, then any others of your own. The routine is called as the image ends,
with that status by reference, the last declared first:

```fortran
      EXITBLOCK(1) = 0
      EXITBLOCK(2) = %LOC(ATEXIT)
      EXITBLOCK(3) = 1
      EXITBLOCK(4) = %LOC(EXITVALUE)
      CALL CHECK(SYS$DCLEXH(EXITBLOCK))
```

FTNRTL closes units with an exit handler of its own, declared when a program first uses a
unit. So one declared before that runs after the units are closed, and one declared after
it finds them open.

**System subroutines.** Appendix D of the language manual, with `ERRSNS` ([section 2](#2-what-the-compiler-accepts)):

| Name | What it does |
| --- | --- |
| `CALL DATE(buf)` | 9 bytes, ` 1-NOV-26`, the day with a leading blank; `buf` a variable, array, element, or substring of any type |
| `CALL TIME(buf)` | 8 bytes, `hh:mm:ss` |
| `CALL IDATE(m, d, y)` | Month, day, and the year's last two digits, all INTEGER\*2 or all INTEGER\*4 |
| `CALL EXIT[(status)]` | Ends the program, closing units; SS\$_NORMAL without a status |
| `y = SECNDS(x)` | REAL\*4: the seconds since midnight less x, plus a day if that's negative |
| `y = RAN(seed)` | REAL\*4, from an INTEGER\*4 seed it changes; `MTH$RANDOM` |
| `CALL MVBITS(m, i, len, n, j)` | Moves `len` bits from position `i` of `m` to position `j` of `n`; other bits stay. Fortran 90's intrinsic subroutine since Phase 108: `m` any integer expression of `n`'s kind, the arguments by keyword too (`FROM`, `FROMPOS`, `LEN`, `TO`, `TOPOS`), and on arrays an element at a time |

A routine of your own with one of these names wins, and so does an `EXTERNAL` statement
naming it.

**DCL's command routines.** `CLI$PRESENT`, `CLI$GET_VALUE`, `CLI$DCL_PARSE`, and
`CLI$DISPATCH` let a program ask about the command that ran it (a verb `SET COMMAND` added
to the process) or parse commands of its own by a table `SET COMMAND/OBJECT` made, as the
OpenVMS Utility Routines manual describes them; `INCLUDE '($CLIMSGDEF)'` has the statuses
they return (`CLI$_PRESENT`, `CLI$_ABSENT`, `CLI$_COMMA`, ...). Declare them `INTEGER` and
the table `EXTERNAL`, as the manual's Example 4-1 does, which runs on govax as printed:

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

`CLI$DISPATCH` calls the function the command's verb names (its `ROUTINE` clause), which
asks about the command with `CLI$PRESENT` and `CLI$GET_VALUE`. A command `CLI$DCL_PARSE`
refuses is signaled as a warning, its message shown, and returned. HELP SET COMMAND
describes SET COMMAND, and `SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]` has a complete example, in
PL/I.

The choices govax made where no VAX FORTRAN was at hand to ask are in the phase's document
(`docs/planning/PHASE-83 - FORTRAN and VMS.md`). The ones you're likely to meet: a second declaration of
a name a module declares is `DUPDECL` or `DUPATTR`, so don't declare a service you also get
from `$SYSSRVNAM`; a name used both as a function and in a CALL in one unit is `BADUSE`; and
the system subroutines' arguments are checked when compiling (`SYSARG`, `SYSCOUNT`), by the
language manual's types.

## 9. What /OPTIMIZE does

`/OPTIMIZE` is the default. The program prints what it would have printed, in
fewer instructions and fewer references to memory, and the image is smaller:

| Program | `/NOOPTIMIZE` | `/OPTIMIZE` | Instructions | Data reads, before and after |
|---|---:|---:|---:|---|
| Matrix multiply, 60 by 60 | 3,101,599 | 696,690 | −77.5% | 2,976,136 to 563,788 |
| Sieve, ten times | 5,785,872 | 3,051,278 | −47.3% | 3,544,696 to 317,074 |
| Sort and dot product on dummy arguments | 6,876,884 | 1,856,936 | −73.0% | 6,797,633 to 1,356,287 |
| A game of DUNGEON | 6,167,851 | 4,073,361 | −34.0% | 5,150,508 to 2,945,233 |

A program spending its time in input and output gains less, its time being in
FTNRTL. These programs are in `testdata/opt84/kernels`, but for DUNGEON.

`MEAN`, from [section 1](#1-a-first-program), compiled `/NOOPTIMIZE`, runs
six instructions on each trip of its loop:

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

And by default, two:

```text
	.ENTRY	MEAN,^M<R6,R7,R8,R9>
;    9        REAL A(*)
;   10        MEAN = 0
	CLRF	R7
;   11        DO 10 I = 1, N
	MOVL	@MEAN.N(AP),R9		; DO 10's limit
	MOVL	#1,MEAN.I
	CMPL	#1,R9
	BGTR	MEAN.$1
	MOVL	MEAN.I,R6
	MOVL	MEAN.A(AP),R8
;   12     10 MEAN = MEAN + A(I)
MEAN.L10:				; DO 10's body
	ADDF2	-4(R8)[R6],R7
	AOBLEQ	R9,R6,MEAN.L10
	MOVL	R6,MEAN.I
MEAN.$1:
;   13        MEAN = MEAN / N
;   14        END
	CVTLF	@MEAN.N(AP),R0		; the function's value
	DIVF3	R0,R7,R0
	RET
```

What the passes did, each named in the MACRO file's header:

- **The storage map says where things went.** `MEAN` is in R7 throughout. I is in R6
  and A's address in R8 only for the loop, and the map says so:

  ```text
  ; Storage map for MEAN, a REAL function
  ;   A     REAL (*)  argument 1  @MEAN.A(AP)
  ;   N     INTEGER   argument 2  @MEAN.N(AP)
  ;   MEAN  REAL      R7          R7
  ;   I     INTEGER   $LOCAL+4    MEAN.I
  ;   R9 is $L1: DO 10's limit
  ;   R6 is $R1: I, during a loop
  ;   R8 is $R2: A's address
  ;
  ```

  The compiler's own names gain `$Ln`, a DO loop's limit, `$Hn` a value computed
  before a loop, `$Un` a value a block uses twice, and `$Rn` a register's contents.
- **A variable in a register is out of date in memory** until the loop ends, when
  it is written back on each way out. This matters in the debugger: during the
  loop, `EXAMINE MEAN.I` shows I's value before the loop; `EXAMINE R6` shows it
  now. The source lines stay in order in the file, so an instruction moved before a
  loop or to its bottom says where it came from: `; from line 17`. To debug a
  routine by its variables, compile it `/NOOPTIMIZE`.
- **DO loops close with `AOBLEQ`,** `ACBL`, or `SOBGTR` on the variable, a test at
  the top of a loop moves to its bottom, and an index a multiplication computes is
  kept in a register and stepped. So is the address of an element of an assumed-shape
  dummy or an array pointer, A0 plus the subscript times the stride: in `V = V + W`
  of two such dummies each trip is four instructions, not six:

  ```text
  S.$15:					; array (line 4), dimension 1's body
  	ADDF2	(R8),(R7)
  	ADDL2	S.$B1+20,R7
  	ADDL2	S.$B2+20,R8
  	AOBLEQ	R9,R6,S.$15
  ```

- **Fortran 90's array statements share loops.** Array assignments one after another
  of the same shape are one nest of loops when each reads the arrays the others write
  only at the same element, or not at all: `A = B + 1.0` then `C = A * 2.0` is one loop
  of three instructions a trip, not two of two. A WHERE construct's assignments are one
  nest testing the mask once at each element, when none of them changes what the mask
  reads. Not under `/CHECK=BOUNDS`, whose checks come before each statement's own loops.
  "The same shape" is as the compiler sees it: extents of the same constant, of the same
  bounds' text, or of the same array. Two allocatable arrays have bounds only the program
  knows, so `B = A + 1.0` then `A = B * 2.0` on them keeps two loops.
  `testdata/fortran90`'s `optfuse.f90` and `optstride.f90` measure them. Not done yet: an
  assignment whose two sides may overlap in a way only the program can know
  (`A(I:I+999) = A(J:J+999) + 1.0`) goes through a temporary rather than choosing its loop's
  direction when it runs, and `A = F(X)` of an array-valued function goes through the
  function's temporary and a copy rather than into A.

**What the optimizer takes the language at its word on.** A correct program prints
the same both ways. A program breaking these rules can print something different
with `/OPTIMIZE`, or differently from one version to the next:

- **A dummy argument changed through another name,** which the standard forbids:
  two dummies given the same variable, or a dummy and the COMMON variable passed to it.
- **A subscript outside its array.** `A(I)` is taken to be somewhere in A, not in the
  array after it in COMMON. A constant subscript's place is exact.
- **A Fortran 90 pointer pointing only where the standard lets it:** at a TARGET or a
  part of one, at memory ALLOCATE made, or at another pointer's target, of its own type.
  A store through a pointer is taken to leave every variable without TARGET alone (one
  in COMMON aside), and every TARGET of a type it can't point into
  ([section 13](#13-fortran-90), "Pointers").
- **The control variable changed in its DO's range,** which section 5.3.1 forbids. Where
  a call could do it, or another name, the loop keeps its count and does what it
  always did.
- **A DO limit of the largest integer known only at run time.** One step past it wraps,
  so `DO I = N-2, N` with N 2147483647 never ends under `/OPTIMIZE`, where it ends
  under `/NOOPTIMIZE`. A constant limit like that is safe. A range too wide for a count,
  `DO I = -2000000000, 2000000000`, goes the other way: `/OPTIMIZE` runs it as
  the manual's formula says, and `/NOOPTIMIZE`'s count overflows, so it doesn't run.

**What only VOLATILE can say.** The optimizer can't see an AST routine or a handler
coming. A variable an AST routine changes needs VOLATILE, or to be in COMMON and read across
a call; so does one a condition handler reads after a fault in a loop, or one read after an
unwind from a call in a loop. A loop with no call in it, waiting for an AST to change
a variable, never ends without VOLATILE (section 4.16 of the language manual).

Faults aren't moved onto paths that had none: a division or a reserved floating
operand leaves a loop only if the first trip was sure to reach it. So one can only
come sooner, before a store on that first trip. Two identical operations in a statement
may become one, so a handler can be called once where it would have been called twice.
A store whose value can fault stays, even if nothing reads it.

Output through real VAX MACRO is unconfirmed: the optimizer's branch lengths are held
to govax's MACRO's, and real MACRO won't lengthen a branch that doesn't reach.

## 10. Debugging a compiled program

Compile with `/DEBUG` and `/NOOPTIMIZE`, and link with `/DEBUG`, and `RUN` starts in the debugger
(the rest of what it does is in the user's manual's [chapter 12](MANUAL.md#12-the-debugger)). Here is a small program:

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

- **Recursion.** In a recursive unit a bare name is the innermost activation's, and `SET SCOPE n` (or
  `SET SCOPE/CURRENT n`, or `n\NAME`) reaches the one at call level `n`. Stopped in the fourth call of
  `testdata/dbg89`'s recursive `FACT`, where `K` is ten times `N`:

  ```
  DBG> EXAMINE K
  DBG89F\FACT.K:  10
  DBG> SET SCOPE 3
  DBG> EXAMINE N
  DBG89F\FACT.N:  4
  DBG> EXAMINE 2\K
  DBG89F\FACT.K:  30
  ```

- **Names.** A bare name is the variable of the routine the program is in, and `UNIT.NAME` is a unit's from anywhere.
  In an internal procedure a name it doesn't have is its host's, even one in a recursive host's frame, and in a module
  procedure its module's; a module's variable is `MODULE.NAME`, or bare where the program uses it. After `SET SCOPE n` a
  bare name is the routine's at call level `n`, so a name that routine lacks is `%DEBUG-E-NOSYMBOL`.
  A dummy argument is found through its routine's active call, so from a routine with no such call it's
  `%DEBUG-W-NOTACTIVE`. A register's name is the register, so `EXAMINE R1` isn't your variable `R1`, and `EXAMINE U.R1` is.
- **Types.** Each is shown as what it is: a REAL as a number, a LOGICAL as `.TRUE.` or `.FALSE.`, a COMPLEX as `(re,im)`, and
  CHARACTER as text. A qualifier still decides, as `EXAMINE/HEXADECIMAL/LONGWORD X` does.
- **Records.** A derived type's object, or a DEC record, is shown a component at a time, each by its own type, and a
  component is named as FORTRAN names it: `PT%X` for a derived type (or `PT.X`), `D.TIME.H` for a DEC record, with
  subscripts anywhere along the way, `S%P(2)%Y`. A component of an array of records is that component of every element,
  `PTS%Y`. `DEPOSIT PT%X = 9.5` reads the value as the component's type; a whole record takes no `DEPOSIT`. Stopped in a subroutine `WALK` of a program `GEO` that uses a module `SHAPES` (the MACRO
  module is named for the file's first unit), its dummy `Q(:)` given `PTS(1:5:2)`:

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
- **Pointers.** A pointer is what it points to: `EXAMINE P` shows its target, an array pointer its target's elements (a
  section's too, by its descriptor's strides), and `DEPOSIT P = 1.5` changes the target. A pointer not associated is
  `%DEBUG-W-NOTASSOC`. A pointer component is followed when named (`HEAD%NEXT%KEY`), and in a record shown whole is shown
  as `pointer to` an address, or `pointer, not associated`, since a record may point to itself. A pointer dummy is the
  caller's pointer.
- **Subscripts.** `M(2,1)` uses FORTRAN's bounds and order, and an array named alone is all its elements, but
  an assumed-size array's first only. An adjustable array's bounds are its current ones, and so are Fortran 90's
  allocatable, automatic, and assumed-shape arrays', read from their descriptors; an assumed-shape dummy given a section
  shows the section's elements, by the descriptor's strides, and an allocatable array not allocated is
  `%DEBUG-W-NOTALLOC`. A section is its elements, first subscript varying fastest: `V(2:5)`, `M(1:2,1)`, `V(1:9:2)`,
  and `V(:3)` or `M(2,:)` with a bound left out for the array's (an assumed-size array's last upper bound must be
  given). `S(2:4)` of a CHARACTER scalar is a substring, and `NAMES(1:2)(1:3)` a substring of each element. A
  subscript is read in the input radix: under the default, hexadecimal, `V(10)` is `V(16)`, which is why the session starts
  with `SET RADIX DECIMAL`. `V[1]` keeps MACRO's meaning, a zero-based element of the label.
- **Breaks at routines.** `SET BREAK SUB` stops at `SUB`'s first statement, after the code that starts it (copying an
  assumed-shape dummy's descriptor, filling in an ENTRY's dummies), so its dummy arguments can be read at once; an ENTRY
  point's stops at the statement after its ENTRY statement. The break is still `at routine SUB`. A MACRO routine's stops
  past its entry mask, as always.
- **Statements.** `UNIT.$LINEn` is the first instruction of FORTRAN line `n`, or `$LINEn` in that routine; an included file's
  lines have no such label. A stop shows the FORTRAN line above the MACRO line, and `break at` may name another label at the
  same place, as above. `STEP` goes to the next FORTRAN line, and `STEP/INSTRUCTION` to the next instruction. Lines are
  FORTRAN's everywhere else too: `%LINE 40` is line 40's first instruction (`SET BREAK %LINE 40`), `SET BREAK/LINE` stops
  at each FORTRAN line, SHOW CALLS's line column is the FORTRAN line, and `TYPE 33:35` and `EXAMINE/SOURCE` show the
  FORTRAN source, read from the file the MACRO file says it was compiled from, or from the MACRO file's comments if that
  file can't be found. Only the MACRO line under a stop keeps its number in the MACRO file.
- **Expressions.** Within one a name stands as a MACRO label does: under `EVALUATE` for what it holds (`EVALUATE I + 1`), and
  elsewhere for its address. A component or an element may stand too (`EVALUATE D.TIME.H + 1`, `EVALUATE M(2,3) + 1`,
  `S%P(2)%X`); the arithmetic is on the longword it holds, as for a MACRO label's data, so a REAL's is its bits.
  `SET WATCH V(2)` watches that element.
- **What it needs.** All this comes from a table the compiler writes in the MACRO file under `/DEBUG`, as comments, so keep the
  file where the object says it is, as you must to see source lines. Without it, or without `/DEBUG`, the debugger knows only
  what MACRO's records say: `EXAMINE SQUARES.I` is a longword, and a dummy's symbol is its place in the argument list.
- **The optimizer.** `/DEBUG` changes no instruction, so a bug doesn't go away when you debug it, but under `/OPTIMIZE` a variable
  may be in a register. A variable there throughout is read from it, and one in a register only during a loop gets a
  line saying which, and what it holds, since the debugger can't tell whether the program is in that loop.

## 11. A large program, and a real VMS

**DUNGEON.** R. M. Supnik's FORTRAN version of the game, V3.2A, is about 11,600 lines of VAX
FORTRAN: tab-format source, some 490 PARAMETER statements, COMMON and EQUIVALENCE, octal
constants and edit descriptors, direct-access and unformatted files. It isn't part of govax,
since its files say commercial use is prohibited, but if you have the kit, it builds with the
commands in its own documentation, with one addition. VAX FORTRAN has no ITIME, and the kit's
`VMSSUBR.FOR`, which supplied one, may be missing; govax's `testdata/dungeon86/vmssubr.for` will
do. The kit's data file `dtext` is binary, so it comes in as fixed-length records (the user's manual's [COPY](MANUAL.md#copy)):

```text
$ COPY "dindx"/HOST DINDX.DAT
$ COPY "dtext"/HOST DTEXT.DAT/BINARY/RECORD_FORMAT=FIXED/RECORD_SIZE=80
$ FORT/NOCHECK/CONT=40 DUNGEON.F,GAME.F,GDT.F,PARSER.F,SUBR.F
$ FORT/NOCHECK/CONT=40 ROOMS.F,VERBS.F,OBJECTS.F,TIMEFNC.F,VMSSUBR.FOR
$ LINK DUNGEON,GAME,GDT,PARSER,SUBR,-
_$ ROOMS,VERBS,OBJECTS,TIMEFNC,VMSSUBR
$ RUN DUNGEON
```

Here the sources and `DPARAM.FOR` have been copied to the default directory on a volume too. They, the
objects, and the image may instead all be on the host, with the data on a volume named by the logical
names `DINDX` and `DTEXT`. SAVE then reports that it can't reach its file, since a running program's
files are on volumes ([section 7](#7-differences-from-vax-fortran)).

`/CONT=40` is needed: three of its statements have more than 19 continuation lines. Scripted games
printed the same lines on a gfortran build of the same source, some 48,000 lines over 22 games, and
one game prints the same bytes in every mode of govax, paging on and off, with and without the
optimizer, on a volume and from the host.

**Running on VMS.** The compiler's output is MACRO-32, and FTNRTL's sources are too, so a program
compiled by govax runs on a real VMS with no FORTRAN compiler there. Take the program's `.MAR` file
(`FORTRAN/MACRO` writes it),
FTNRTL's `.MAR` files, and `ftnrtl.opt` to the VAX. There, assemble FTNRTL's modules as in
[section 6](#6-ftnrtl-the-run-time-library), and link them without `/NOSYSLIB`, since VMS's LINK
finds LIBRTL and MTHRTL in IMAGELIB. Make sure no logical name `FTNRTL` is defined at that point: VMS's
LINK would take it for the options file. VMS's LINK has to be told about the library, in an options
file (here `PROG.OPT`) holding the line `FTNRTL/SHAREABLE`:

```text
$ LINK/SHAREABLE=FTNRTL FTNRTL/OPTIONS
$ DEFINE FTNRTL DEV:[DIR]FTNRTL.EXE
$ MACRO PROG
$ LINK PROG,PROG/OPTIONS
$ RUN PROG
```

VMS 7.1 did this for every program in govax's `testdata/fortran` directory, the ones on indexed files
and the recursive ones among them, compiled with and without the optimizer and `/RECURSIVE`, with no
message from its MACRO or LINK, and for DUNGEON, built the usual way and `/RECURSIVE`, whose log of a
game, a save, and a restore is the same to the byte as govax's both ways. The programs print what they
print on govax, but for SECNDS within a second of
its argument, and whether a timer's AST came before a loop began, by timing; the last bits of `OTS$`
negative powers and MTHRTL's complex functions; and, compiled `/RECURSIVE`, two programs that read what
a local held at an earlier call, or where the stack put a record, which FORTRAN-77 leaves undefined.
`testdata/ftn86/README.md` has the procedure, which the tests hold to VMS's log.

## 12. Recursive and reentrant routines

VAX FORTRAN V5.0's subprograms can't refer to themselves, directly or through
others (its manual's section 6.2), and each has one copy of its variables, which a
second call while the first is running would share. govax adds what a later DEC
FORTRAN added, from the HP Fortran manual (5.3, 8.5.1.1, 8.5.2.1, 13.3): a
routine that may be active more than once at a time, each activation with storage
of its own. It may be entered again by calling itself, directly or through other
routines, or by an AST routine or condition handler that calls it while the main
line is in it.

**Saying so.** `RECURSIVE` goes on the FUNCTION or SUBROUTINE statement, before or
after a function's type:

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

With a main program that prints `FACT(10)`, calls `COUNT(3, ' ')`, and prints `CALLS`:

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

Each activation of COUNT has its own N, I, and copy of the concatenation it passes
down. CALLS is in COMMON, so there is one CALLS for all of them. `INTEGER RECURSIVE FUNCTION`
is the same as `RECURSIVE INTEGER FUNCTION`. `/RECURSIVE` on the FORTRAN command makes every
FUNCTION and SUBROUTINE of the compilation recursive, and `OPTIONS /RECURSIVE` or
`/NORECURSIVE` does the same for one unit. A main program and a BLOCK DATA are never recursive.

**Calls and RESULT.** In a recursive routine, its own name, or one of its ENTRY names, used
with an argument list is a call. A CALL of a subroutine's own name is one too. Without
`RESULT`, a function's name without an argument list is its value, as in any function.
`RESULT(F)` after the argument list, as in FACT above, names another variable for the value,
which takes the header's type. The function's name is then only a call, and a type statement
for it is an error (`RESULTDECL`). An ENTRY statement may have a `RESULT` of its own. In a routine
that isn't recursive, a reference to itself is still `%FORT-E-RECURSIVE`.

**What each activation has.** A recursive routine's storage is in its stack frame, new at each
call, except for these, which every activation shares:

| Static, one copy for every activation | In the frame, one per activation |
| --- | --- |
| A variable named in SAVE, or every variable after a SAVE with no list | Every other variable and array of the routine |
| A variable with an initial value (DATA, a type statement, a structure's) | A function's value or RESULT variable, unless it goes through a hidden argument |
| A variable in COMMON | The compiler's temporaries, DO counts, descriptors, ENTRY's argument cells, and adjustable arrays' bounds |
| A variable named STATIC | A NAMELIST group's block, when the group has a frame variable |
| An EQUIVALENCE group with any member above | The rest of an EQUIVALENCE group |
| A FORMAT's parsed form, which FTNRTL keeps | |

A variable in the frame has no value at the start of each call, and keeps none
from the last call: a routine that reads one before setting it gets whatever the stack
held, which may differ between `/OPTIMIZE` and `/NOOPTIMIZE`. FORTRAN-77 already called that
undefined, unless the variable was SAVE'd, but a static variable used to keep its value
anyway, and some old programs count on that. Give such a variable SAVE. The storage map
shows where each name went:

```text
; Storage map for COUNT, a RECURSIVE subroutine
;   N      INTEGER        argument 1  @COUNT.N(AP)
;   PATH   CHARACTER*(*)  argument 2  @COUNT.PATH(AP)
;   I      INTEGER        R7          R7
;   CALLS  INTEGER        STATS+0     COUNT.CALLS
```

The routine's entry point reserves the frame with one instruction, `SUBL2 #28,SP ; this activation's own storage`, and
a frame variable is a displacement from FP (`COUNT.$D1(FP)`). Under `/OPTIMIZE`, as here, a
loop's variable may be in a register; the entry mask saves the caller's value of each
register the routine uses, so the register is each activation's own too.

**ASTs and handlers.** A recursive routine is reentrant as a whole. An AST routine or a
condition handler may call it while the code it interrupted is in the middle of it, even
in the middle of an expression or an I/O statement, and neither changes the other's storage
(`testdata/fortran/recurast.for` does this). `AUTOMATIC` alone isn't enough for that: it puts
the variables it names in the frame, but leaves the compiler's temporaries static
([section 8](#8-calling-vms-from-fortran)). What the activations share (SAVE, COMMON) is
still shared, so a variable both sides use should be VOLATILE.

**I/O in recursion.** A recursive routine may do any I/O. A function called from an I/O
statement's list may itself do I/O on another unit or an internal file, to any depth, but
not on the unit whose statement is in progress, which is `RECIO_OPE` at any depth. A
variable format expression is computed in the frame of the activation doing the I/O. A file's
associated variable (`ASSOCIATEVARIABLE=`, DEFINE FILE's) in the frame gets the warning
`%FORT-W-ASSOCFRAME`, since FTNRTL goes on storing in it until the file is closed, which may be
after the routine has returned. Give it SAVE, or close the file before the routine returns.

**How deep.** A recursion can go as deep as the user stack has room for
(the user's manual's [The user stack](MANUAL.md#the-user-stack)): about 10 MB with paging on, and 2 MB with paging off.
Each level takes the call frame's 24 bytes or more, the registers the entry mask saves, and
the routine's frame storage. A routine with a `REAL*8 A(100000)` local takes 800,000 bytes a
level, so 12 levels fit with paging on and 2 with it off. A call past the room, or a runaway
recursion, ends the image with no message and `$STATUS` `%X1000000C`.

**What it costs.** The code for a recursive routine is much like a static one's. Its entry
point has the one `SUBL2`, and a descriptor in the frame is written whole each time a statement
uses it, where a static routine's is built at assembly. A routine with variable format
expressions and a frame keeps R11 for them, and so has one register fewer. On the
optimizer's test programs (`testdata/opt84`), compiled `/RECURSIVE` against the usual way,
the instructions run differed by at most 0.6%, and some ran fewer instructions, since a value
stored in the frame that nothing reads before the routine returns can be left out.

**The debugger.** A bare name in a recursive routine is the innermost activation's. `SET SCOPE n`,
`SET SCOPE/CURRENT n`, and `n\NAME` reach the activation `n` call levels down, with its
variables, arguments, and registers ([section 10](#10-debugging-a-compiled-program)).

**On VMS.** The MACRO files of recursive routines assemble, link, and run on VMS 7.1 as they do
on govax ([section 11](#11-a-large-program-and-a-real-vms)). Two of govax's test programs
compiled `/RECURSIVE` print differently there, by reading what FORTRAN-77 leaves undefined.

## 13. Fortran 90

Fortran 90 (ISO/IEC 1539:1991) is compiled by the same compiler as VAX FORTRAN. It
joins VAX FORTRAN rather than replacing it: a Fortran 90 program may call VAX FORTRAN
routines and the other way round, DEC's extensions work in either, and an old program
compiles as it always has, to the same MACRO file. A program may use free source form and
Fortran 90's spellings, `::` declarations and kinds, the control constructs, arrays as values
(sections, array expressions and assignment, constructors, WHERE), internal procedures,
interface blocks, keyword, optional, and generic arguments and defined operators, derived
types, the I/O statements' new forms (nonadvancing records, the new specifiers and edit
descriptors, Fortran 90's NAMELIST), allocatable, automatic, and assumed-shape arrays and
array-valued functions, modules compiled together or apart, pointers, and the standard's
intrinsic procedures. It takes in Fortran 95 (ISO/IEC 1539-1:1997) too, a small revision whose
additions (FORALL, PURE and ELEMENTAL procedures, `NULL()`, default initialization, WHERE
inside WHERE, zero-sized arrays, a few intrinsics and edit descriptors) are compiled wherever
Fortran 90's are; [Fortran 95](#fortran-95) lists them and where each is described. The
compiler's tools know them all: `/STANDARD=F90` judges a program by
Fortran 90 and its obsolescent features, `/WARNINGS` reports a host's name hidden and a value
never read, listings and cross references go by scope, `/CHECK=POINTERS` looks for a pointer
not associated and an array not allocated ([section 3](#3-the-fortran-command)), the
debugger reads derived types, sections, and pointers
([section 10](#10-debugging-a-compiled-program)), and `/OPTIMIZE` steps through
assumed-shape arrays and fuses array assignments ([section 9](#9-what-optimize-does)).

What a program compiled here does is checked three ways: by programs whose output was worked
by hand from the standard (govax's `testdata/fortran90`, 128 programs and 6 of several files,
each run in every mode the compiler has), by gfortran building the same sources and printing
the same lines, and by VMS 7.1 assembling and linking the compiler's MACRO files and FTNRTL's
on a real VAX and running them. The largest program, fcalc, the calculator govax ships, is
described below as an example of a whole Fortran 90 program. A few corners of the language
aren't there yet; the last part of this section lists them, and [section 7](#7-differences-from-vax-fortran) lists the choices govax
made where the standard leaves one to the processor.

| To learn about | See |
| --- | --- |
| Free form, `/F90`, Fortran 90's spellings | [Source form and spellings](#source-form-and-spellings) |
| `::`, attributes, kinds, INTEGER(1), COMPLEX(16) | [Declarations and kinds](#declarations-and-kinds) |
| The new intrinsic functions and subroutines | [The intrinsic procedures](#the-intrinsic-procedures) |
| Programs that print the same everywhere | [Writing for any processor](#writing-for-any-processor) |
| Construct names, EXIT, CYCLE, SELECT CASE | [Control constructs](#control-constructs) |
| Sections, array expressions, constructors, WHERE, FORALL | [Arrays as values](#arrays-as-values) |
| Internal procedures, interfaces, generics, operators | [Procedures and interfaces](#procedures-and-interfaces) |
| TYPE, components, constructors | [Derived types](#derived-types) |
| Edit descriptors, OPEN's specifiers, ADVANCE=, NAMELIST | [Input and output](#input-and-output) |
| ALLOCATE, automatic and assumed-shape arrays | [Dynamic arrays](#dynamic-arrays) |
| MODULE, USE, module files | [Modules](#modules) |
| POINTER, TARGET, `=>` | [Pointers](#pointers) |
| FORALL, PURE, ELEMENTAL, `NULL()`, and the rest of Fortran 95 | [Fortran 95](#fortran-95) |
| A whole program in modules | [fcalc, a whole program](#fcalc-a-whole-program) |
| gfortran and a real VMS | [On gfortran and on VMS](#on-gfortran-and-on-vms) |
| What isn't there | [What Fortran 90 isn't here](#what-fortran-90-isnt-here) |

### Source form and spellings

**The source's form.** A file of type `.F90` is in *free form*; any other is in fixed form
([section 4](#4-source-lines)). `/SOURCE_FORM=FREE` or `FIXED` says which for the
files named on the command, whatever their types. A file an `INCLUDE` statement names
always has its own type's form, so a free-form program can include an old `.FOR` file, and
the other way round; a text library's module is fixed form. A name given without a type is
looked for as `.FOR`, then `.F90`.

**`/F90`.** A few texts mean one thing to VAX FORTRAN and another to Fortran 90. `/F90`
takes Fortran 90's reading of them: `"..."` is a character constant, where VAX FORTRAN reads
`"17` as an octal integer; `TYPE name` alone starts a derived type's definition, where
VAX FORTRAN reads it as an output statement; and `REAL(Z)` and `AIMAG(Z)` of a
`COMPLEX(8)` are `REAL(8)`, where VAX FORTRAN's `REAL` of a `COMPLEX*16` is a `REAL*4` and
its `AIMAG` takes only a `COMPLEX*8`. Everything else Fortran 90 adds needs no
qualifier, since VAX FORTRAN gives it no meaning. `/F90` is the default for a free-form
source, `/NOF90` for a fixed-form one, so an old `.FOR` file means what it always meant.
`OPTIONS /F90` or `OPTIONS /NOF90` before a unit changes it for that unit. From the host
shell, `govax fortran --f90`, `--no-f90`, and `--source-form free|fixed` are the same.

**Free form** (the standard's section 3.3) gives the columns no meaning:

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

- A line holds up to 132 characters, and a statement may start anywhere on it.
- `!` starts a comment, anywhere outside a character constant. A line that is blank, or
  only a comment, is a comment line, and may stand among a statement's continuation lines.
- `;` separates two statements on one line. One at a line's end is ignored.
- `&` as a line's last character (before any comment) continues the statement on the next
  line. If that line starts with `&` too, the statement goes on just after it, so a name, a
  number, or a character constant may be split; otherwise it goes on with the line's first
  character. A character constant split this way must have both `&`s, and the blanks after
  the second are part of it (`"two&` then `&  blanks"` is `two  blanks`).
- A statement may have 39 continuation lines, or as many as `/CONTINUATIONS=n` says.
- A label is the statement's first token, one to five digits, followed by a blank.
- A blank may not stand inside a name, a keyword, a constant, or an operator, and must stand
  between two names or keywords: `CALL SUB`, not `CALLSUB`. The keywords the standard writes
  as two words may have their blank or not: `GO TO` or `GOTO`, `END DO` or `ENDDO`, `ELSE IF`,
  `END IF`, `DOUBLE PRECISION`, `BLOCK DATA`, and so on.
- DEC's directives are written `!DEC$` at a line's start (after any blanks), where fixed form
  has `CDEC$`.

The compiler reports what breaks these rules where it stands:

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

Other messages are `MISSINGAMP` (a continued character constant without its second `&`),
`LONEAMP` (a line of only an `&`), `NOINITIAL` (an `&` starting a line that continues
nothing), `CONTNOLINE` (an `&` on a file's last line), `EMPTYSEMI` (a `;` with no statement
before it), `LABELBLANK`, `ZEROLABEL`, and `LINETOOLONG` (anything but blanks past column
132, fatal). One thing the standard forbids is read rather than reported: a name split by
an `&` with no `&` on the next line (`X = AB&` then `C`) is read as `ABC`, since the compiler
can't tell that two names were meant.

**Fortran 90's spellings**, in either form:

| Written | Means |
| --- | --- |
| `==`, `/=`, `<`, `<=`, `>`, `>=` | `.EQ.`, `.NE.`, `.LT.`, `.LE.`, `.GT.`, `.GE.` |
| `"it's"`, `'say "hi"'`, `"say ""hi"""` | Character constants between either mark (`"` under `/F90`), each doubled inside its own kind; in FORMAT statements too |
| `B'101'`, `O'17'`, `Z'1F'` | Binary, octal, and hexadecimal constants, typeless as DEC's `'17'O` and `'1F'X` are, anywhere a typeless constant may be (the standard has them only in DATA) |
| `END PROGRAM name`, `END SUBROUTINE name`, `END FUNCTION name`, `END BLOCK DATA name` | END, the kind and name optional, but each the unit's own (`ENDKIND`, `ENDNAME`, `ENDNONAME`) |

A program may be of both forms, each file compiled on its own and linked together, as
any FORTRAN program of several files is ([section 2](#2-what-the-compiler-accepts)).

### Declarations and kinds

**Declarations with `::`** (the standard's 5.1 and 5.2), in either form. A type
statement may list attributes before a `::` and give each name a value after `=`:

```fortran
integer, parameter :: n = 4, m = n * 3      ! constants
character*(*), parameter :: title = "tallies"
real, dimension(n), save :: weights = 0.25   ! one value for every element
integer :: counts(n) = 0, total
real, external :: sum4
```

The attributes are PARAMETER, DIMENSION, SAVE, EXTERNAL, INTRINSIC, and DEC's VOLATILE,
AUTOMATIC, and STATIC, each doing what its statement does; INTENT and OPTIONAL, which say
what a routine does with a dummy argument and whether a call may leave it out (below,
with internal procedures and interface blocks); TARGET and POINTER (below, with pointers);
and ALLOCATABLE (below, with allocatable arrays).
PUBLIC and PRIVATE belong in a module (`NOTINMODULE`). Each has its statement too, with `::` or without: `DIMENSION ::
Z(3)`, `SAVE :: TOTAL`, `INTENT(IN) :: A, B`, `OPTIONAL :: Q`, `TARGET :: T(4)`, `POINTER ::
P`. A value
given with `=` is a constant expression stored as an assignment would store it (so `REAL ::
X = 'AB'` is `INITTYPE`, where DATA would take it), a scalar value fills a whole array,
and it gives the name SAVE. DEC's values in slashes stay legal without `::`, and are
`SLASHINIT` with it. Two attributes that can't go together (`ATTRPAIR`, `ATTRCONFLICT`),
one given twice (`ATTRTWICE`), and INTENT or OPTIONAL on a name that isn't a dummy
argument (`ATTRDUMMY`) are errors.

**Kinds** (the standard's 4.3 and 5.1.1). A type may be given a *kind* in parentheses
after its keyword, where VAX FORTRAN writes a length after a `*`; a kind is the number of
bytes, so each kind but `INTEGER(1)` and `COMPLEX(16)` is a type VAX FORTRAN already has:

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

A kind is any constant integer expression, so a PARAMETER may name it, and a constant may
have one after an underscore, its digits or a constant's name:

```fortran
integer, parameter :: dp = 8, short = 2
integer(short) :: small = 30000_short
real(kind=dp) :: y = 1.1_dp        ! read as 1.1D0, not 1.1 widened
logical(2) :: flag = .true._2
character(kind=1, len=*), parameter :: title = 1_'kinded'
real(kind=dp) function area(r)    ! and in IMPLICIT: implicit real(8) (a-h, o-z)
```

A real constant with a kind is read at that kind's precision, so `1.1_8` is `1.1D0`; one
with a `D` or `Q` exponent has its type already, and can't have a kind (`KINDEXPONENT`). A
kind the type doesn't have is `NOSUCHKIND` (`REAL(3)`), and `DOUBLE PRECISION` and the other
types that name one length take none (`NOKIND`). DEC's lengths go on working beside kinds,
and a length after an entity's name replaces the statement's kind or length (`REAL(8) ::
X*4`). A `CHARACTER` length of zero (`CHARACTER(LEN=0)`, `CHARACTER*0`, or any length
less than 1) is a string with no characters and no storage: assigning to it does nothing,
and it prints, joins, and compares as `''`. A `PARAMETER` of length zero takes none of its
value. A derived type's component may have length zero too, taking no room in the record,
and so may a function's value, by its FUNCTION statement or a type statement, and IMPLICIT
`CHARACTER*0`'s names.
Under `/NOF90` such a length is still `BADCHARLEN`, as in VAX FORTRAN. A length that isn't
constant (`CHARACTER(LEN=N)` with `N` a dummy argument) is described below, under
"Automatic arrays".

**INTEGER(1).** `INTEGER(1)`, which may also be written `INTEGER*1`, is a signed byte. An
operation on two of them is done in a byte (`ADDB3`, `MULB3`, `CMPB`, ...); beside a wider
integer or a real, as in any mixed operation, the byte is converted to the other's type, and
an integer constant without a kind is a default `INTEGER`, so `I + 5` is an `INTEGER`. The
generic functions of `INTEGER(1)` arguments (`ABS`, `MOD`, `MAX`, `IAND`, `ISHFT`, ...) are
done in `INTEGER*2` and give an `INTEGER(1)`; `INT` gives the default integer, and a specific
name (`IIABS`) its own type. `BYTE` is still `LOGICAL*1`, as in VAX FORTRAN, and a `LOGICAL*1`
in arithmetic is still an `INTEGER*2`. List-directed output writes an `INTEGER(1)` as `I5`,
as it writes a `BYTE`.

**COMPLEX(16).** `COMPLEX(16)`, which may also be written `COMPLEX*32`, is a complex value
of two `REAL(16)` parts, H_floating, 32 bytes. Its sums, differences, products, negations,
comparisons (`==`, `/=`), and conversions to and from the other numeric types are written in
line with the H instructions, and its quotient is FTNRTL's `FTN$DIVCH`, the manual's formula
an instruction at a time; a constant expression is folded the same way, so it has the value
the code would compute. A complex constant is `COMPLEX(16)` if a part has the kind 16,
`(1.0_16, 0.0)`; a part written `1.0Q0` still makes a `COMPLEX*16`, as in VAX FORTRAN, and so
does a `REAL(16)` beside a `COMPLEX(4)` or `COMPLEX(8)` in an operation, where the standard
would give `COMPLEX(16)`: write `CMPLX(X, KIND=16)` for that. Of the intrinsic functions,
`INT`, `REAL` (whose result is a `REAL(16)`, the real part, as the standard has it),
`DBLE`, `QEXT`, `CMPLX` (with `KIND=16` to make one), `DCMPLX`, `AIMAG`, and `CONJG` take a
`COMPLEX(16)`, and so do `ABS`, `SQRT`, `EXP`, `LOG`, `SIN`, and `COS`, which call FTNRTL's
`FTN$CHABS` to `FTN$CHCOS` (built on MTHRTL's H_floating routines, MTHRTL having no H
complex routines). A power `Z**N` with `N` a constant from 1 to 8 is written in line, the
products of `Z`'s squares; any other `INTEGER` power calls `FTN$CHPOWJ`, which multiplies
the same way, so the two give the same value, and a power to a `COMPLEX` (or `REAL`) one
calls `FTN$CHPOW`, `EXP(Y * LOG(Z))`. `MERGE`, `SUM`, `PRODUCT`, `DOT_PRODUCT`, and `MATMUL`
take `COMPLEX(16)` values too. It goes in
I/O lists of every kind as the other complex types do: in a format, each part takes an edit
descriptor of its own (`'(2F10.4)'`); list-directed, each part is `1PG42.33E4` without its
blanks, a field of up to 86 bytes, which a record of its own holds whole, longer than the
usual 81 (VMS's FORTRAN had no `COMPLEX*32`; govax's choice); in a NAMELIST group; and
unformatted, its 32 bytes. Every generic intrinsic that takes a `COMPLEX` takes a
`COMPLEX(16)`; a specific name of another complex type, `CSIN` or `DREAL`, given one is
`%FORT-E-BADARG`, as any other wrong type is.

### The intrinsic procedures

**The kind and inquiry functions** (the standard's 13.7.1 and 13.13). `KIND(X)` is the kind
of `X`'s type, and `SELECTED_INT_KIND(R)` and `SELECTED_REAL_KIND(P, R)` the kind of least
range or precision that holds `R` decimal digits of range and `P` of precision, or -1 (no
such precision), -2 (no such range), or -3 (neither); of values not constant they are
computed when the program runs. The numeric model's inquiries ask
about a type, never a value: `HUGE`, `TINY`, `EPSILON`, `DIGITS`, `PRECISION`, `RANGE`,
`RADIX`, `MINEXPONENT`, `MAXEXPONENT`, and `BIT_SIZE`. Each is answered when compiling, so
it may name a kind in a declaration or give a PARAMETER its value, and the answers are the
VAX's formats', not IEEE's:

| Kind | `DIGITS` | `MINEXPONENT`, `MAXEXPONENT` | `HUGE` | `TINY` | `EPSILON` | `PRECISION` | `RANGE` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `INTEGER(1)` | 7 | | 127 | | | | 2 |
| `INTEGER(2)` | 15 | | 32767 | | | | 4 |
| `INTEGER(4)` | 31 | | 2147483647 | | | | 9 |
| `REAL(4)`, F | 24 | -127, 127 | 1.70141173E38 | 2.93873588E-39 | 1.19209290E-7 | 6 | 38 |
| `REAL(8)`, D | 56 | -127, 127 | 1.70141183E38 | 2.93873588E-39 | 2.77555756E-17 | 16 | 38 |
| `REAL(8)`, G | 53 | -1023, 1023 | 8.98846567E307 | 5.56268465E-309 | 2.22044605E-16 | 15 | 307 |
| `REAL(16)`, H | 113 | -16383, 16383 | 5.94865748E4931 | 8.40525786E-4933 | 1.92592994E-34 | 33 | 4931 |

`RADIX` is 2, and `BIT_SIZE` 8, 16, or 32, of the argument's own kind. An integer or logical
constant without a kind is of the default kind, so `KIND(0)` is 2 under `/NOI4`. D_floating's
range is F's, so without `/G_FLOATING` a request for more than 38 digits of range is kind 16,
H: the common `SELECTED_REAL_KIND(15, 307)`, meaning "double precision" on an IEEE machine,
is `REAL(16)` here, correct but slower; compile such a program `/G_FLOATING`, where it is
`REAL(8)`.

`INT`, `NINT`, `REAL`, `CMPLX`, `AINT`, `ANINT`, and the new `LOGICAL` take a `KIND`, the
kind of their result: `INT(X, KIND=2)`, `REAL(N, 8)`, `CMPLX(X, Y, KIND=8)`, `LOGICAL(L, 1)`.
These functions, and the kind and inquiry functions, take their arguments by keyword too,
by the standard's names: `SELECTED_REAL_KIND(R=40)`, `INT(A=X, KIND=1)`. An argument
without a keyword can't follow one with (`KEYWORDORDER`); an unknown keyword is
`KEYWORDNAME`, one given twice `KEYWORDTWICE`, and a required argument left out
`MISSINGARG`. Every other intrinsic function takes keywords too, by the standard's names
(`IAND(I=5, J=3)`, `INDEX(STRING=S, SUBSTRING='A')`); a program's own procedures take them
through an explicit interface. Under `/NOF90` these new names are a program's own functions,
as in VAX FORTRAN, unless an `INTRINSIC` statement names them.

**The character functions** (the standard's 13.13). `LEN_TRIM(S)` is `S`'s length less its
trailing blanks, and `TRIM(S)` is `S` without them, a value of a length known only when the
program runs: it may be assigned, joined, printed, compared, or passed to a
`CHARACTER*(*)` dummy. `ADJUSTL(S)` and `ADJUSTR(S)` move `S`'s leading blanks to its end,
or its trailing blanks to its start, and `REPEAT(S, N)` is `N` copies of `S` one after
another (an `N` below 0, or a value past 65,535 characters, is `%FOR-F-BADREPEAT`).
`SCAN(S, SET)` is where in `S` a character of `SET` first is, `VERIFY(S, SET)` where a
character not in it first is, and `INDEX(S, T)` where `T` first starts; each takes `BACK=`
to look from the end instead, and gives 0 for none. Of constants they are computed when
compiling, so they may give a `PARAMETER` its value; `LEN_TRIM`, `TRIM`, and `SCAN` and
`VERIFY` of one constant character are a few instructions in line, and the rest call
FTNRTL. All but `TRIM` and `REPEAT` work on arrays an element at a time. `ACHAR` and
`IACHAR` are `CHAR` and `ICHAR`, the VAX's characters being ASCII.

**The numeric functions** (the standard's 13.13). `CEILING(A)` and `FLOOR(A)` are the
least integer not less than a `REAL` `A` and the greatest not greater, of the default
`INTEGER` kind, or with Fortran 95's `KIND=` of that kind (`CEILING(X, KIND=2)` an
`INTEGER*2`; under `/NOF90` too), written in line (a truncation, then 1 added or taken away when that moved
the value the wrong way). `MODULO(A, P)` is `A - FLOOR(A/P)*P`, the remainder with `P`'s
sign where `MOD`'s has `A`'s: `MODULO(-8, 5)` is 2 and `MOD(-8, 5)` -3. It is `MOD`'s
remainder with `P` added when the signs differ, in line for `INTEGER`s, through MTHRTL's
`MTH$AMOD` and its kind for `REAL`s; a `P` of 0 divides by zero as `MOD`'s does. Of
constants all three are computed when compiling, in a `PARAMETER` too (of `REAL`
arguments as well, as VAX FORTRAN allows `NINT` there, though the standard's
initialization expressions take only `INTEGER` ones), and all three work on arrays.

**The model's functions** (the standard's 13.7.1). Each VAX format is the standard's model
of a real number exactly, `0.1f × 2**e` with the hidden bit the model's first digit, so
`EXPONENT(X)` (the exponent, of the default `INTEGER` kind, 0 for 0), `FRACTION(X)`,
`SCALE(X, I)`, `SET_EXPONENT(X, I)`, `SPACING(X)`, `RRSPACING(X)`, and `NEAREST(X, S)` are
exact changes to a value's fields: `EXPONENT` and `FRACTION` are written in line, the
others call FTNRTL's routine for `X`'s format, `FTN$SCALE_F` to `FTN$NEAREST_H`. A `REAL(8)`
is D_floating (56 digits, F's range) or under `/G_FLOATING` G_floating (53 digits, exponents
from -1023 to 1023), so `SPACING(3D0)` is 2\*\*-54 or 2\*\*-51; `TINY` is the least value, the VAX
having no denormalized numbers: `NEAREST(0.0, 1.0)` is `TINY(1.0)`, `SPACING(0.0)` is
`TINY(1.0)`, and `NEAREST(TINY(1.0), -1.0)` is 0. A `SCALE` or `SET_EXPONENT` below the range
is 0; past it, or `NEAREST(HUGE(X), 1.0)`, is a floating overflow, `SS$_FLTOVF_F`, which a
handler sees as from any instruction. Of constants all seven are computed when compiling.

**TRANSFER** (the standard's 13.13.108). `TRANSFER(SOURCE, MOLD)` is `SOURCE`'s bytes, as
memory holds them, taken as a value of `MOLD`'s type: a scalar if `MOLD` is one, else an
array of rank one with as few elements as hold all of `SOURCE`, or with `SIZE=` elements.
Only `MOLD`'s type and rank matter, never its value. Where the result is longer than
`SOURCE`, the rest of it (which the standard leaves undefined) is zero. The bytes are the
VAX's, so `TRANSFER(1.0, 0)` is 16512 (^X4080, F_floating's 1.0), `TRANSFER('ABCD', 0)` is
^X44434241, and `TRANSFER(1.0D0, (/ 0 /))` is `(/ 16512, 0 /)`. They are moved as bytes,
never as `MOLD`'s floating type, so bits that are a reserved operand pass through
`TRANSFER`, and an assignment of it to a `REAL` variable, without a fault (a later
computation with them faults, as on any VAX). Of constants it is computed when compiling, so
it may give a `PARAMETER` its value; otherwise the bytes are moved by MOVC3, or by LIBRTL's
`OTS$MOVE5` when a length is known only when the program runs or is past 65,535 bytes. A
`MOLD` of a `CHARACTER` length of zero, or of one known only when the program runs, isn't
implemented yet.

**The clock and random numbers** (the standard's 13.13.27, 13.13.83, 13.13.84, and
13.13.105), four intrinsic subroutines under `/F90`, each argument optional but
`RANDOM_NUMBER`'s, and each taking keywords. `CALL DATE_AND_TIME(DATE, TIME, ZONE, VALUES)`
gives `DATE` the local date as `CCYYMMDD`, `TIME` the time as `hhmmss.sss`, `ZONE` the
difference from UTC as `+hhmm` or `-hhmm`, each as an assignment would (cut short, or
blanks after), and `VALUES` eight integers: the year, month, day, the difference in minutes,
the hour, minute, second, and millisecond (the VAX's clock counts hundredths, so the
milliseconds are a multiple of 10). The difference is the logical name
`SYS$TIMEZONE_DIFFERENTIAL`, which govax defines in the system table at startup from the
host's, as seconds east of UTC with a sign, as VMS writes it (`-18000` for five hours west);
a process may define its own. If it isn't a number, `ZONE` is blanks and `VALUES(4)` is
`-HUGE(0)`.

`CALL SYSTEM_CLOCK(COUNT, COUNT_RATE, COUNT_MAX)` counts the system time's hundredths of a
second: the rate is 100, the maximum `HUGE` of the arguments' kind, and the count the
hundredths modulo the maximum plus 1. With the quantum clock (`vax.hardware.clock` false)
the system time is the emulated one, so the counts follow the instructions run.

`CALL RANDOM_NUMBER(HARVEST)` gives a `REAL` of any kind, or each element of an array of one
in array element order, a number from 0 up to but not including 1, drawn by MTHRTL's
`MTH$RANDOM` (the generator `RAN` uses) on a seed FTNRTL keeps, so a seed gives the same
sequence on every host; `vax.runtime.random` makes it unpredictable, as it does `RAN`'s.
A `REAL` is one draw's 24 bits; a `REAL(8)` joins three draws, a `REAL(16)` five, cut to the
format's digits, so no number rounds up to 1. `CALL RANDOM_SEED(SIZE=N)` says the seed is 1
integer (2 for `INTEGER*2`, the seed's two words, low first), `PUT=` sets it from an array,
`GET=` gives it to one, and `CALL RANDOM_SEED()` sets it back to the one every image
starts with, 1234567. The standard takes one argument at most.

The integer arguments of all four are of the default kind by the standard; govax takes
`INTEGER*2` or `INTEGER*4`, all of one length in a call. FTNRTL's routines are
`FTN$DATE_AND_TIME`, `FTN$SYSTEM_CLOCK`, and `FTN$RANDOM_SEED` (each with a `_W` form for
`INTEGER*2`), and `FTN$RANDOM_F` to `FTN$RANDOM_H`.

`CALL CPU_TIME(TIME)` (Fortran 95's 13.14.33, a fifth subroutine under `/F90`) gives a
`REAL` scalar of any kind the process's CPU time in seconds, VMS's JPI$\_CPUTIM: it counts
in steps of 10 ms from the process's start, not the image's, so only the difference between
two calls means anything, as the standard says. FTNRTL's routines are `FTN$CPU_TIME_F` to
`FTN$CPU_TIME_H`, by `TIME`'s format.

A substring whose upper bound is below its lower, `S(I:I-1)`, has no characters, whatever
its bounds are, and `/CHECK=BOUNDS` checks a substring's bounds only when it isn't empty;
under `/NOF90` such a substring is an error when its bounds are constants, as in VAX
FORTRAN. A constant may have a substring too, a named one's or an element's of an array
constant (`C(2:4)`, `MONTHS(M)(1:3)`): with constant bounds it is itself a constant, usable
where a constant is; it is never a variable, so it can't be assigned or given to an
`INTENT(OUT)` dummy. Under `/NOF90` a constant can't have a substring, as in VAX FORTRAN.

### Writing for any processor

A program that names its kinds by what it needs rather than
by a size prints the same on govax and on an IEEE machine. Give each unit its kinds as
PARAMETERs, put the kind on every constant, and say `KIND=` on every conversion:

```fortran
integer, parameter :: wp = selected_real_kind(p=12)   ! REAL(8) here and on IEEE
integer, parameter :: ik = selected_int_kind(9)
real(wp) :: pi
integer(ik) :: n
pi = 4 * atan(1.0_wp)
n = nint(pi * 1.0e8_wp, kind=ik)
```

Ask for precision only, as here, unless the program needs a range: a range past 38 is
`REAL(16)` without `/G_FLOATING` (above). `testdata/fortran90/precise.f90` is such a
program, with Newton's method, Simpson's rule, and complex roots; it prints the same lines
under gfortran.

### Control constructs

**Control constructs** (the standard's 8.1): construct names, DO with no loop control,
EXIT and CYCLE, and SELECT CASE, in either source form and under either `/F90` setting.

*Construct names.* A DO loop, a block IF, or a SELECT CASE construct may be named: a name
and a colon before its first statement, and the same name after its END (`END DO OUTER`,
`END IF TEST`, `END SELECT PICK`). ELSE IF, ELSE, and CASE may repeat the name, after their
own text (`ELSE IF (X > 0) THEN TEST`, `CASE (1) PICK`, `CASE DEFAULT PICK`). A construct
named at its start must be named at its end (`MISSINGNAME`), and no statement in it may give
another name (`WRONGNAME`). A name may name only one construct in a unit (`DUPCONSTRUCT`),
and nothing else there: not a variable, a constant, a procedure, a statement function, a
namelist group, or the unit (`NAMECLASH`); a COMMON block may share it. A named DO with a
label must end at an END DO naming it (`NAMEDEND`). The cross reference lists construct
names with the lines that name them.

*DO with no loop control*, `DO` alone or `DO 10`, runs until something leaves it: EXIT, a
GO TO out of it, RETURN, or STOP. *EXIT* leaves a loop, going on after its END DO; *CYCLE*
goes on to its next pass (a counted DO's variable stepped and its count tested, a DO
WHILE's test, a DO with no control's first statement). Each belongs to the innermost loop
around it, or to the loop it names, which may be any loop around it: `EXIT OUTER` leaves
every loop inside OUTER too, and `CYCLE OUTER` abandons them. A loop's variable keeps the
value it had when EXIT left it. In a DO ending at a labeled statement other than END DO,
CYCLE passes over that statement, as the standard says. `IF (X < 0) EXIT` and `IF (X < 0)
CYCLE` are a single branch. Outside every loop either is `NOTINLOOP`; a name that isn't an
enclosing loop's `NOLOOPNAME`, or `NOTALOOP` if it names an IF or SELECT CASE; neither may
end a labeled DO (`DOTERM`).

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

*SELECT CASE* chooses one block by the value of an INTEGER, CHARACTER, or LOGICAL
expression, computed once:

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

Each CASE lists values and ranges: `v`, `low:high`, `low:` (everything from low up), and
`:high`. A value is a constant expression of the selector's type: for CHARACTER any length,
compared as a CHARACTER relation compares (the shorter padded with blanks, in ASCII order);
for INTEGER any kind, compared by value. A LOGICAL selector is chosen by `.TRUE.` and
`.FALSE.` alone. `CASE DEFAULT`, which may stand anywhere among the CASEs, takes every value
no other takes; with no match and no DEFAULT, nothing runs and the program goes on after
END SELECT. A GO TO may jump to a labeled END SELECT from inside its construct, never into
the construct from outside (`INTOBLOCK`), and a CASE statement is no target.

The compiler checks what the standard asks: a selector of another type (`CASEEXPR`), a value
that isn't a constant expression (`CASEVALUE`) or is of another type (`CASETYPE`), a range of
LOGICAL values (`CASERANGE`), a second DEFAULT (`TWODEFAULT`), a statement between SELECT
CASE and the first CASE (`CASEFIRST`), a CASE outside any SELECT CASE (`NOSELECT`), a
construct with no END SELECT (`NOENDSELECT`), and above all two ranges that one value could
match (`CASEOVERLAP`). A range that can never match, empty or out of the selector's kind's
reach, is a warning (`CASENEVER`). A `BYTE` (`LOGICAL*1`) selector is LOGICAL, as the
standard has it, so a number can't select it (`CASEBYTE`): declare it `INTEGER(1)`.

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

What the construct becomes depends on its values, and only its speed depends on it, since
no two ranges overlap. A LOGICAL construct is one branch. An INTEGER one is a `CASEL` table
when it has at least four tests (a test for each value, two for each range with both ends)
packed densely enough (no more slots than four times the tests), a binary search when it has
eight tests or more, and otherwise a chain of comparisons in the order the cases are
written, so put the commonest first. A CHARACTER one is a chain, or a binary search from eight
tests. Under `/DEBUG` the dispatch is the SELECT CASE line's code; a CASE line has none.

*Jumps to END IF.* As Fortran 90 allows, a GO TO may now jump to an END IF from any block of
its IF construct, and from outside it, where VAX FORTRAN allowed only the last block. This
holds under `/NOF90` too: it accepts programs that were refused, and changes none that
compiled.

### Arrays as values

**Arrays as values** (the standard's 6.2, 7.1.4, 7.5.1.5, and 7.5.3). A whole array, or a
*section* of one, may stand in an expression or an assignment wherever a scalar may, and
the operation applies to each element:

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

- *Sections*: a subscript may be a triplet, `low:high:stride`, with any part left out (`A(:, J)`
  is column J, `A(N:1:-1)` is A backward, `A(1:N:2)` every other element), or a *vector
  subscript*, an INTEGER array whose values are the subscripts (`A(IV)`, `A(2, (/ 1, 5, 3 /))`).
  A section of a CHARACTER array may end in a substring, `C(:)(2:4)`. Only the subscripts a
  section uses need be within the array's bounds.
- *Expressions and assignment*: two arrays in one operation must have the same shape (the
  number of dimensions and the extent of each), checked when compiling where the extents are
  constants (`NOTCONFORM`); a scalar goes with any array, as if it were an array of the other's
  shape. A comparison of arrays is a LOGICAL array. An assignment to an array takes the right
  side element by element, a scalar right side given to every element. The right side acts as
  if computed whole before any element changes, so `score(2:n) = score(1:n-1)` shifts the
  array, as above. The compiler gets this by running the loop the right way (here backward),
  and where no direction will do, by computing the right side into a temporary array first,
  of whatever size the statement needs (`A(1:N) = A(N:1:-1)` with N a variable): up to 64 KB
  on the user stack, given back at the statement's end, and past that from the heap
  (`LIB$GET_VM`, through FTNRTL's `FTN$GET_TEMP`), given back the same way. A vector
  subscript in the target that reads the target's own array (`IV(IV) = 0`) is copied first,
  as the standard asks. An array as an argument to a program's own procedure is still
  only a whole array's name, as in VAX FORTRAN.
- *Constructors and constants*: `(/ 1, 2, 3 /)` and `(/ (I * I, I = 1, N) /)` are rank-one
  arrays, their values all of one type and length (`CONSTRUCTTYPE`, `CONSTRUCTLEN`); a
  CHARACTER constructor whose first value's length is known only when the program runs (a
  variable's, an array's, or a concatenation of them) has that length, each later value made
  that length as an assignment would. One of a size known only when the program runs is
  counted, then built, wherever it stands. A
  PARAMETER may be an array (`INTEGER, PARAMETER :: P(3) = (/ 2, 3, 5 /)`), of rank 2 or
  more by `RESHAPE` (`RESHAPE((/ 1, 2, 3, 4 /), (/ 2, 2 /))`), and an initial value given with
  `=` may be an array of the variable's shape. A vector subscript with a value twice may not
  be assigned to; if it is a constant, that is `MANYONE`.
- *Zero-sized arrays*: under `/F90`, a dimension declared with its upper bound below its
  lower, `REAL A(0)` or `B(5:1)`, is empty (the standard's 5.1.2.4.1), and so is its array:
  SIZE is 0, LBOUND and UBOUND of the empty dimension are 1 and 0 (the compiler keeps it as
  `(1:0)`, which its storage map and module files show), it takes no storage in `$LOCAL`,
  COMMON, or a record, an assignment, output list, or implied DO over it does nothing, and no
  subscript is in its bounds. It may be a PARAMETER, a component, or have an initial value.
  Without `/F90` it is VAX FORTRAN's `%FORT-E-BOUNDORDER`. An automatic, adjustable, or
  allocatable array may have no elements either way.
- *Intrinsic functions*: every elemental function (all of FORTRAN-77's, as `SQRT(A)`,
  `MAX(A, 0.0)`, `ABS(A - B)`, and `MERGE(T, F, MASK)`) takes arrays, each element computed in
  turn. SUM, PRODUCT, MAXVAL, MINVAL, ALL, ANY, and COUNT reduce an array, with `MASK=` and a
  `DIM=` (one known only at run time on an array of rank 2 or more chooses among the
  dimensions then, and under `/CHECK=BOUNDS` one out of range is `%FOR-F-NOTCONFOR`); an
  empty array's SUM is 0, its PRODUCT 1,
  its MAXVAL the most negative number, and its MINVAL the most positive. MAXLOC and MINLOC
  give the first extreme's subscripts, each counted from 1, or zeros if none. With Fortran
  95's `DIM=` (under `/NOF90` too) each is a reduction along that dimension, of the rank
  below the array's: `MAXLOC(M, DIM=1)` of `M(2, 3)` is three places, each column's
  greatest's row (a scalar of an array of rank 1), and a `DIM=` known only at run time
  chooses among the dimensions then; without a keyword, a second argument that is
  `LOGICAL` is the `MASK`, as in Fortran 90 (`MAXLOC(M, M < 8)`). DOT_PRODUCT, MATMUL (matrix by matrix, vector by matrix, matrix by vector),
  and TRANSPOSE are written in line; SIZE, SHAPE, LBOUND, and UBOUND answer for any array.
  The transformational functions SPREAD, CSHIFT, EOSHIFT (with `BOUNDARY=`, or 0, `.FALSE.`, or
  blanks), PACK (with `VECTOR=`, and a scalar `MASK`), UNPACK, and RESHAPE (of any values,
  with `PAD=` and `ORDER=`) are computed into a temporary before the statement's loops, of a
  size known only at run time if need be:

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

  SHIFT and BOUNDARY may be arrays of the rank below ARRAY's, a line each. SPREAD's, CSHIFT's,
  and EOSHIFT's `DIM=` must be a constant, and RESHAPE's `ORDER=` too (`NOTIMPL` otherwise);
  RESHAPE's SHAPE must have a size known when compiling (`BADRESHAPE`).
  Under `/NOF90` these names are a program's own unless an INTRINSIC statement names them.
- *WHERE*: `WHERE (mask) A = expr`, or a construct of WHERE, assignments, an optional
  ELSEWHERE and its assignments, and END WHERE, assigns only the elements where the mask is
  true (false after ELSEWHERE). The mask is computed once, at the WHERE, and nothing is
  computed for an element that isn't assigned. Only assignments of the mask's shape, and WHEREs,
  may stand inside (`WHEREBODY`, `WHERETARGET`). Fortran 95's forms (under `/NOF90` too) are a
  WHERE statement or construct inside a WHERE's or ELSEWHERE's block, any number of `ELSEWHERE
  (mask)` blocks before the plain ELSEWHERE (`ELSEWHEREORDER` after it), and a construct name,
  `NAME: WHERE (mask)`, which ELSEWHERE may and END WHERE must repeat. Each statement is done in
  turn where its control mask holds: the mask of each block around it true, and every mask
  before its block in the same construct false. Each mask is computed once, when its statement
  is reached (a masked ELSEWHERE's after the block before it has run), and only where its own
  control mask holds, so a nested mask may divide by what the outer one tested:

  ```fortran
  where (x /= 0.0)
    where (1.0 / x > 0.4) y = 1.0 / x     ! 1/X only where X isn't 0
  elsewhere (x < -1.0)
    y = -1.0
  elsewhere
    y = 0.0
  end where
  ```
- *FORALL* (Fortran 95's 7.5.4; under `/NOF90` too): `FORALL (I = 1:N, J = 1:N, mask) target
  = expr` assigns the target for every tuple of the indexes' values (each `lower:upper` or
  `lower:upper:stride`, a stride never zero, `FORALLSTRIDE`) for which the mask, if there is one,
  is true. It keeps an array assignment's rule: every bound and stride is computed first, then
  the mask for every tuple, then every value, and only then is anything stored, so
  `FORALL (I = 2:N) V(I) = V(I-1)` shifts V by one place. The indexes are the statement's own,
  scalar INTEGER names (`FORALLINDEX`, `FORALLTWICE`) that leave the unit's variables of those
  names alone; a bound or stride can't use one (`FORALLBOUND`), and the assignment can't change
  one (`FORALLSET`). The mask is a scalar LOGICAL (`FORALLMASK`), and a function referenced
  anywhere in the statement must be declared PURE (`FORALLPURE`). The target may be an array at
  each tuple (`FORALL (I = 1:N) A(I,:) = B(:,I)`). Where nothing the value or the mask reads
  may be what another tuple writes (or only the very element the target names), the tuples are
  done one after another, as nested DO loops; otherwise the mask and the values go into
  temporaries of the index set's shape first. The statement may be a pointer assignment
  (`FORALL (I = 1:N) R(I)%P => T(I)`, or `=> NULL()`) or a defined assignment by a PURE
  subroutine. Every value and every target's subscripts are computed for all tuples before
  anything is stored, as for an assignment, whatever the statement's kind: `FORALL (I = 1:3)
  R(I+1)%P => R(I)%P` gives each pointer the target its neighbor had, and `FORALL (I = 1:5)
  IV(IV(I)) = 10*I` finds every target from IV as it was.

  The FORALL construct, `FORALL (header)` ... `END FORALL`, optionally named as a DO is, is its
  statements one after another, each done for every tuple before the next begins: assignments,
  pointer assignments, WHERE statements and constructs, and nested FORALL statements and
  constructs (`FORALLBODY` for anything else; `NOFORALL`, `NOENDFORALL`). A nested FORALL adds
  indexes of its own, which can't repeat an outer one's (`FORALLOUTER`); its bounds and mask may
  use the outer indexes, so `FORALL (J = 1:I)` inside `FORALL (I = 1:N)` walks a triangle. The
  header is computed once: a mask that a later statement of the construct may change is
  computed for the whole index set into a temporary first, so in

  ```fortran
  forall (i = 1:n, a(i) > 0)
    a(i) = -a(i)
    b(i) = a(i)                ! where A(I) was positive, not where it is now
  end forall
  ```

  B is set where A was positive as the FORALL began. A nested FORALL's bounds are computed when
  it is reached, for each outer tuple, and kept, though its statements change what they read. A
  WHERE in a FORALL does each of its assignments for every tuple before the next. A jump into
  the construct is `INTOBLOCK`. One form is not yet compiled (`NOTIMPL`): a WHERE of more than one
  assignment whose assignments change what its masks read and overlap what they assign.

  ```fortran
  forall (i = 1:n, j = 1:n, a(i,j) /= 0.0) b(i,j) = 1.0 / a(i,j)
  forall (i = 1:3, j = 1:3) m(i,j) = m(j,i)          ! a transpose in place
  forall (i = 1:4)
    forall (j = 1:n, j > i) r(i,j) = 10.0*i + j
    where (r(i,:) == 0.0) r(i,:) = -1.0
  end forall
  ```

  A cross reference gives each FORALL index a row of its own, `I  INTEGER FORALL index`, after
  the unit's variable of the name if it has one, with the mentions of every FORALL whose index
  has that name. An index has no storage the debugger can name, so `EXAMINE I` shows the
  unit's variable I, which the FORALL leaves alone. A STEP goes a statement of a construct at a
  time, each done for every tuple; a header whose bounds are constants has no code of its own,
  so the first stop is at the statement after it.
- *I/O lists*: a section, an array expression, or a constructor in an output list is written,
  and a section in an input list read, in array element order. A section of a variable (with no
  vector subscript), an assumed-shape array, and an array pointer's target go to FTNRTL as one
  item, by a class NCA descriptor it walks; anything else goes an element at a time, with the
  same records. `READ *, N, A(1:N)` uses the N it has just read. A section may be an internal
  file or ENCODE's or DECODE's buffer, its elements its records one after another: used where it
  is if they are, else through a copy, put back after a WRITE or ENCODE; one with a vector
  subscript can't (`VECTORFILE`).
- *Checks*: under `/CHECK=BOUNDS` a section's first and last subscripts, and each value of a
  vector subscript, are checked as subscripts are, and two shapes that weren't known when
  compiling are compared when the program runs: a difference is `%FOR-F-NOTCONFOR`, "array
  shapes do not conform".

What the compiled loops look like is in FORTRAN-INTERNALS.md's section 27. Each statement is
its own loop, the leftmost subscript varying fastest; `/OPTIMIZE` gives it registers and closes
it with `SOBGTR` or `AOBLEQ`, as it does a DO loop.

### Procedures and interfaces

**Internal procedures** (the standard's 12.1.2.2). A main program or a subprogram may end
with CONTAINS and one or more FUNCTIONs or SUBROUTINEs, its *internal procedures*, each
ending with `END FUNCTION` or `END SUBROUTINE`. An internal procedure uses its host's
variables, arrays, constants, NAMELIST groups, and structures by their names (*host
association*), unless its own declarations declare the name. A name the host uses anywhere,
in its executable statements too, is the host's: if neither declares I and both have a `DO
I`, there is one I, and the internal procedure changes its host's loop variable. The implicit
rules are the host's, changed by the internal procedure's own IMPLICIT statements. An
internal procedure can be called only by its host and the host's other internal procedures,
and can't be an actual argument (`INTERNALARG`). Its name may be an external procedure's of
the same file, which it hides in its host. In the MACRO file it is `HOST.NAME`, entered at a
local label. A RECURSIVE host's, or an AUTOMATIC one's, internal procedures reach the
activation that called them.

**Interface blocks** (12.3). `INTERFACE ... END INTERFACE` describes procedures defined
elsewhere, each by an *interface body*: its FUNCTION or SUBROUTINE statement, its
declarations, and its END. A body's name is a dummy argument of the unit, which it makes a
dummy procedure, or else an external procedure, which may then be passed without an EXTERNAL
statement. A body sees nothing of the unit around it: its names, and the kinds and bounds in
its declarations, are its own. A procedure has one explicit interface in a unit: a type
statement or EXTERNAL for a body's name is `INTERFACEDECL`. A body for a procedure the same
file defines must agree with the definition (`INTERFACEDIFF` names the first difference).

**Explicit interfaces.** A reference to an internal procedure, or to a procedure with an
interface body, is checked against its interface: the number of arguments (`ARGCOUNT`), each
argument's type and kind (`ARGTYPE`), its rank (`ARGRANK`; an array element may go to an
array dummy), a CHARACTER length where both are known (`ARGLENGTH`), and a variable for an
INTENT(OUT) or INTENT(INOUT) dummy (`NOTDEFINABLE`). A FUNCTION's type is its interface's,
whatever the caller's IMPLICIT rules say. A call through an implicit interface to a
procedure of the same file is checked for counts as it always was; `/WARNINGS=ARGUMENT_CHECKING`
also warns of its types and ranks.

**Keyword and OPTIONAL arguments** (12.4.1, 5.1.2.6). Through an explicit interface, a call
may give arguments by their dummies' names, after those given by position, in any order:
`CALL REPORT(VALUE=Y, LABEL='distance')`. A dummy declared OPTIONAL may be left out, and
`PRESENT(A)` asks whether it was given, in the procedure or its internal procedures. Each
mistake has its message: `KEYWORDNAME`, `KEYWORDTWICE`, `KEYWORDORDER`, `MISSINGARG` for a
dummy that isn't OPTIONAL left out, `KEYWORDNOINTERFACE` for a keyword with no explicit
interface, `NOTOPTIONAL` for PRESENT of anything else, and `EXPLICITREQ` for a call
through an implicit interface to a procedure of the file that has an OPTIONAL dummy. An
argument left out is passed as VMS passes one, a 0 in the argument list, and an OPTIONAL
dummy passed on while absent is absent in its turn. A routine also takes a shorter list than
its dummies, as VMS's convention allows: a MACRO or FORTRAN-77 caller may leave its last
OPTIONAL arguments out, and PRESENT says they are absent.

**INTENT** (5.1.2.3). INTENT(IN), INTENT(OUT), and INTENT(INOUT) say what a procedure does
with a dummy, and change no code. An INTENT(IN) dummy given a value, by an assignment, a DO,
a READ, ASSIGN, or a specifier like IOSTAT=, or passed through an explicit interface to an
INTENT(OUT) or INTENT(INOUT) dummy, is `INTENTIN`. An INTENT(OUT) dummy used on a line before
any line that may give it a value, an actual argument counting as one, draws the warning
`INTENTOUTREF`.

**Generic names** (12.3.2.1, 14.1.2.4). `INTERFACE name` with several bodies makes the name
stand for all of them. A reference by it is to the one whose dummies its arguments fit
exactly in type, kind, and rank, chosen when compiling; by keyword too. The specifics keep
their own names, by which they may be called as well. Two specifics must both be functions or
both subroutines (`GENERICMIX`), and the standard's rule must tell them apart (`GENERICAMBIG`):
one has a dummy, not OPTIONAL, that the other has nothing in the place of, both at its
position and by its name. A generic name may be an intrinsic function's, which it extends: a
reference no specific fits is the intrinsic's, but a specific taking what the intrinsic takes
is `GENERICINTRINSIC`. A reference no specific fits is `GENERICNONE`:

```text
%FORT-E-GENERICNONE, no specific procedure of the generic name SWAP takes a REAL and an INTEGER
  at line 23 of DUA1:[WORK]BAD.F90;1
    call swap(x, n)
  -------^
```

A generic name in a host is generic in its internal procedures, and a block there adds
specifics of their own, tried first.

**Defined operators and assignment** (7.1.3, 7.5.1.3). `INTERFACE OPERATOR(.DIST.)` lists
functions of one or two INTENT(IN) operands, none OPTIONAL. `A .DIST. B` calls the one its
operands fit. A unary defined operator binds more tightly than any other operator, and a
binary one more loosely, so `1.0 + X .DIST. Y - 2.0` is `(1.0 + X) .DIST. (Y - 2.0)`. With a
RECORD named A, `A.B.C` is still the field reference, and with A an object of a derived type
too when B is a component of a type defined there; otherwise it is A `.B.` C. An interface
may extend an intrinsic operator (`OPERATOR(+)`, `OPERATOR(//)`, `OPERATOR(<=)`, which is
`.LE.`) only to operands Fortran gives it no meaning for (`DEFOPINTR` otherwise). A meaning
only VAX FORTRAN gives, such as `.AND.` of INTEGERs or `.XOR.`, a block may take over: the
block's function is called when it fits, and VAX FORTRAN's meaning applies when none does.
`INTERFACE ASSIGNMENT(=)` lists subroutines of two dummies, the first INTENT(OUT) or
INTENT(INOUT) and the second INTENT(IN), for assignments Fortran doesn't define: with one for
a CHARACTER variable and a LOGICAL value, `W = .TRUE.` is `CALL S(W, (.TRUE.))`. The values
and operands are scalars of FORTRAN's types or of derived types. A derived type has no
operators of its own: `P == Q` for two of its objects means what an `INTERFACE OPERATOR(==)`
block says, and is an error (`NODERIVEDOP`) without one; and an `INTERFACE ASSIGNMENT(=)` for
a derived type takes every assignment of that type, `P = POINT(1.0, 2.0)` too. An interface
body has no host, so it defines the type again; only a SEQUENCE type's two definitions, with
the same name and components, are one type.

**PURE procedures** (Fortran 95's 12.6; under `/NOF90` too). `PURE` before FUNCTION or
SUBROUTINE, beside RECURSIVE and a type in any order, says the procedure has no side effects
a caller could see, and the compiler holds it to that. Every dummy argument says its INTENT,
and a function's says IN; a pointer or a dummy procedure need not (`PUREINTENT`). What it may
not do is `NOTPURE`, which says what and why:

```text
%FORT-E-NOTPURE, TOTAL, a variable of the module STATS, can't be given a value in a PURE procedure
  at line 11 of DUA1:[WORK]STATS.F90;1
        total = total + x
  ------^
```

A PURE procedure saves no local and gives none an initial value (by `=`, `=> NULL()`, or
DATA), and has no SAVE without a list. It never gives a value to, allocates, nullifies, or
points at a variable of a common block, a module, or its host, nor passes one to an
INTENT(OUT), INTENT(INOUT), or pointer dummy. Neither such a variable nor an INTENT(IN) dummy
(any dummy, for a PURE function) is changed through a pointer component (`X%P = 1`), made a
pointer's target (a structure constructor's pointer component's too), or assigned whole to a
variable of a type with a pointer component, which would copy its pointers; a variable
EQUIVALENCEd with one in a common block is in the block, a global too. Its internal
procedures are PURE themselves. It has no STOP, PAUSE, or external I/O (READ or
WRITE of a unit, PRINT, TYPE, ACCEPT, OPEN, CLOSE, INQUIRE, and the positioning statements);
an internal file, ENCODE, and DECODE are its own. Every procedure it references must be
declared PURE by an explicit interface: one of its module's or a module's it uses, an
internal procedure, an interface body, or itself. Every intrinsic function is PURE, and of
the intrinsic subroutines MVBITS; the system routines (DATE, RAN, SECNDS, ...) aren't. An
interface body that says PURE for a procedure the file defines without it is
`INTERFACEDIFF`, and a procedure not declared PURE given to a dummy procedure whose
interface says PURE is `PUREACTUAL`. A module's file carries PURE, and a cross reference
says it after the procedure's type (`SQ  INTEGER function, PURE from OPS`), as it says
ELEMENTAL for an elemental one.

A PURE function with an explicit interface the declarations have already given (a module
procedure, or an interface body before the declaration), neither internal nor a dummy, may
give an automatic array's bound or a CHARACTER length, a *specification function*; it is
called at each entry, as other such bounds are computed. The standard also forbids one that
is recursive; govax allows it, since `/RECURSIVE` makes every procedure recursive:

```fortran
subroutine show(n)
  use sizes                          ! PURE INTEGER FUNCTION WIDTH(N)
  integer, intent(in) :: n
  character(len=width(n)) :: s
  integer :: w(width(n) - 1)
```

**ELEMENTAL procedures** (Fortran 95's 12.7; under `/NOF90` too). `ELEMENTAL` before
FUNCTION or SUBROUTINE says the procedure is written for scalars and may be referenced with
arrays, as the elemental intrinsic functions are. It is PURE too, and held to PURE's rules.
Its dummy arguments are scalars, not pointers or dummy procedures, with no alternate return,
and a function's value is a scalar, not a pointer (`ELEMDUMMY`, `ELEMRESULT`,
`ELEMRETURN`); it can't also be RECURSIVE (`ELEMRECURSIVE`). A dummy argument may be in a
local's bound or CHARACTER length only as an inquiry function's argument (`LEN(C)`,
`BIT_SIZE(N)`), since the procedure runs once per element (`ELEMBOUND`). A reference needs an explicit
interface (`EXPLICITELEMENTAL` without one). Through one, any argument may be an array, a
section, or an array expression; the arrays must conform, and the reference is made once for
each element, each array argument's element there and each scalar argument as it is:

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

A function's reference with arrays is an array value of their shape, anywhere an array
expression may be; with none it is an ordinary reference. A subroutine's CALL with arrays is
a call for each element in array element order, and an actual given to an INTENT(OUT) or
INTENT(INOUT) dummy must then be an array (`ELEMOUT`). A generic name or operator chooses an
elemental specific for arrays only when no specific fits them exactly. An elemental
subroutine of an `INTERFACE ASSIGNMENT(=)` block assigns arrays element by element, in an
array assignment or a WHERE (where any other defined assignment is `WHEREDEFINED`), its
value computed whole before the target changes; an elemental function of an `INTERFACE
OPERATOR` block makes an elemental operator. A module's file carries ELEMENTAL.

### Derived types

**Definitions, components, and constructors** (the standard's 4.4). A *derived type* is a
type the program defines, a list of named components, each of any type, a derived type
among them. `TYPE name ... END TYPE` defines it, `TYPE(name)` declares its objects, `%`
selects a component, and the type's name used as a function, a *structure constructor*,
makes a value from one value for each component in order:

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

Assignment copies a whole object, and an object in a formatted list is its components in
turn (`c%centre` is two REALs). A derived type is laid out on DEC's STRUCTURE machinery
([section 2](#2-what-the-compiler-accepts)). Unlike a STRUCTURE, its components are
naturally aligned by default ([section 3](#3-the-fortran-command), "Layout"), packed
only when `/NOALIGN` or an `/ALIGN=RECORDS=PACKED` is given; a `SEQUENCE` type is laid out
as a STRUCTURE is, packed by default, as COMMON and EQUIVALENCE need, and two definitions of one SEQUENCE
type with the same components, in two units, are one type. `PRIVATE` in a module's type hides
its components outside the module (below). A type's name lives among a unit's other names, so
a variable can't share it (`TYPECLASH`). Under `/NOF90` `TYPE name` alone is still the old
output statement, and `A.B` is a RECORD's field; `%` works under both.

**Derived types as arguments and values** (4.4.2, 12.5.2.2). An object of a derived type goes
by reference to a dummy of its own type, and nowhere else: to another type, to a number, or
from a RECORD of the same layout is `TYPEARG`. The same rule holds between two units of one
file, each with its own definition: two definitions of a type's name are one type only if
both have SEQUENCE and the same components, and otherwise the call is `SEPARATEARG`, or for a
function's value `SEPARATEFUNC`, each naming the two definitions' lines. A function may be of a
derived type, by `TYPE(POINT) FUNCTION F`, a type statement, RESULT, or IMPLICIT; its header
may name a type its own body defines. A value of up to 8 bytes comes back in R0, or R0 and
R1, as the Calling Standard returns any value that size, so a MACRO routine can return one
too; a longer value goes through a hidden first argument, the address of a place for it, as
a COMPLEX\*16's does. An entry point of such a function has its type (`ENTRYDERIVED`). A
statement function may be of a derived type, its dummies too: `MID(P, Q) = POINT((P%X + Q%X) /
2, (P%Y + Q%Y) / 2)`.

**Arrays of derived types and components with rank** (6.1.2, 7.5.1.5). With `PATH` an array
of POINTs, `PATH%X` is the X of every element, an array of PATH's shape; `PATH(2:9:2)%Y` takes
a section's; `T%COORD(1:2)` is a section of an array component, and `B%C%X` takes its rank from
the array component C. Only one part of a reference may be an array (`MULTIRANK`: `PATH%XS`
with XS an array component). Each is an array like any other, in assignments, WHERE,
expressions, intrinsic functions, and I/O lists, its elements a type's size apart. A STRUCTURE's
records take the same forms: `RA.A` is every record's A, and `R.B(2:4)` is a section of the
array field B, where VAX FORTRAN read it as a substring and refused it, unless B is CHARACTER
and not an array. Arrays of a type, and of records, are assigned whole, as sections, and from
one object (`Q = P`, every element), and an array constructor may hold objects of a type,
`(/ POINT(1.0, 2.0), P /)`. MERGE, SPREAD, CSHIFT, EOSHIFT (given a BOUNDARY, which a
derived type has no default for), PACK, UNPACK, RESHAPE, TRANSPOSE, and the inquiries take
arrays of any type. An array PARAMETER of a type, an array's initial value, and a structure
constructor's array component (`POLY(3, V * 2.0)`, or one value for every element) are there
too.

**Arrays of derived types as arguments, and dynamic ones.** `PATH%X`, `PATH(2:6:2)%Y`, or a
whole array component `T%COORD` given to an assumed-shape dummy (`REAL :: V(:)`) is passed by a
descriptor whose stride is the type's size, so the procedure works on the components where
they are, with no copy. Given to an explicit-shape or assumed-size dummy (`REAL :: V(N)`), which
needs its elements one after another, it is copied into a temporary first and copied back after
the call, unless the dummy is INTENT(IN). A vector subscript's component (`PATH(IV)%X`) and a
constant's are values, passed in a temporary and never copied back. Arrays of a type go the same
ways: whole or as a section to an assumed-shape dummy of the type by descriptor, and to an old
dummy in place when the section is contiguous, else by a copy. Allocatable arrays, automatic
arrays, assumed-shape dummies, and array-valued functions may all be of a derived type, and the
same holds for a STRUCTURE's records (`RECORD /ITEM/ RB(:)` with ALLOCATABLE RB).

**Derived types in COMMON, EQUIVALENCE, and DATA.** An object of a SEQUENCE type may be in a
common block or an EQUIVALENCE list, whose units see its components in the order written; any
other type's object may not (`%FORT-E-NOSEQUENCE`), nor may a component alone be equivalenced
(`EQUIVCOMPONENT`). An object of a type whose components are all INTEGER, LOGICAL, REAL, DOUBLE
PRECISION, COMPLEX, or CHARACTER of the default kinds shares storage with any such object, numbers
and characters together as VAX FORTRAN allows; an object of any other SEQUENCE type (one with an
INTEGER\*2 component, say) shares storage only with objects of its own type (`EQUIVTYPE`). DATA
gives a whole object a structure constructor of constants, and a component a value of its type:

```fortran
type(pair) :: origin, corners(2), edge
data origin / pair(0, 0) /, corners / 2*pair(1, 2) /
data edge%first, edge%second / 4, 5 /
```

A STRUCTURE's record stays out of DATA and EQUIVALENCE, as before.

**Default initialization** (Fortran 95; the HP Fortran manual's 3.3.1 and 3.3.2). A component
may give the value every object of its type starts with: `= constant` (an array component takes
one value for every element, or an array of its shape), and for a pointer component `=> NULL()`.
A component of a type with defaults has its type's, unless it gives its own. When an object
starts with its defaults depends on where it is: a main program's and a module's objects, and a
subprogram's SAVE'd ones, once, as initial values; a subprogram's other objects, its INTENT(OUT)
dummy arguments, and its function value at **every call**, so a local doesn't keep what the last
call left (default initialization implies no SAVE); and what ALLOCATE makes, when it makes it.
An initial value the declaration gives, `TYPE(COUNTER) :: C = COUNTER('tally', 5)`, replaces the
defaults. So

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

prints ` count  9`: CALLS is 1 at every call, KEPT counts to 3. An object of such a type may not
be in a common block, named in DATA, or be an assumed-size INTENT(OUT) dummy argument
(`%FORT-E-DEFAULTINIT`); a component's value between slashes, a STRUCTURE's form, is
`COMPSLASH`. A module's file carries the defaults, so a unit compiled apart gets the same. They
are compiled under `/NOF90` too. (A derived type's object may be named in SAVE, as a STRUCTURE's
record may not.)

**Derived types in I/O lists and NAMELIST groups** (9.4.2, 9.8). In a formatted,
list-directed, or internal file statement an object of a derived type is its components in
order, each an item of its own: a component of a derived type is taken apart in turn, an array
component is every element of it, and an array of a type is each element's components, element
by element. So with `T` a TAG of a CHARACTER\*4 NAME, a POINT AT, and INTEGER MARKS(3),
`WRITE (*, '(1X, A, 2F5.1, 3I3)') T` prints ` ABCD  3.0  4.0  1  2  3`, and a READ fills the
components the same way. A constructor or a function's value may be an output item. In an
unformatted statement an object is its bytes, padding included, however long. A STRUCTURE's
record stays out of formatted lists (`AGGREGATEIO`), as before.

A NAMELIST group may hold a scalar object of a derived type. Output writes each component on a
line of its own, named by its designator:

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

(Fortran 90's form, described below; a VAX FORTRAN unit's statement writes ` $GRP`, `'ABCD'`,
and ` $END`.)

Input names a component (`P%X = 9.0`, `T%AT%Y = 5.5`, `T%MARKS(2) = 7`) or a whole object or
component of a derived type, whose values go to its components in order (`P = 1.25, 2.5`,
`T%AT = , 9.0`), nulls leaving a component as it was; a value past the last component is
`FOR-F-TOOMANVAL`. An array of a derived type, or an array component of one, is an entity for
each component, every element's: `PTS%X` is each element's X, written on one line in array
element order, and input may name an element's component (`PTS(2)%X = 5.0`), a component of
every element or of a section (`PTS%Y = 3*0.5`, `PTS(1:3:2)%X = 2*9.0`), or the objects whole,
element by element (`PTS = 1.0, 2.0, 3.0`). Sections in names are described under "List-directed
and namelist I/O" below.

All of it together:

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

with SWAPR, SWAPI, and DIST as external procedures in the same file, prints:

```text
swapped   4.000  2  1
distance   3.0  2  1
```

How a host is reached, how OPTIONAL arguments are passed, and how a generic reference is
resolved are in FORTRAN-INTERNALS.md's section 28.

### Input and output

**Edit descriptors** (the standard's 10.5). A format may have Fortran 90's B, EN, and ES:
`Bw` and `Bw.m` edit an integer in binary as O and Z do in octal and hexadecimal; `ESw.d[Ee]` is
scientific notation, one digit before the point, and `ENw.d[Ee]` engineering notation, an
exponent that is a multiple of 3 and one to three digits before the point, both ignoring the
scale factor and reading as F does. G edits an INTEGER, LOGICAL, or CHARACTER item as Iw, Lw, or
Aw, `d` not used, as well as a REAL. `r/` ends `r` records. So

```fortran
write (*, '(1x, es10.3, en12.3, b8.8)') 12345.6, 12345.6, 37
write (*, '(1x, "|", g6.1, "|", g3.1, "|", g8.1, "|")') 42, .true., 'ABC'
```

prints

```text
 1.235E+04  12.346E+0300100101
|    42|  T|     ABC|
```

Fortran 95's zero widths, `I0`, `B0`, `O0`, `Z0`, and `F0.d` (and `I0.m`'s forms), write
a value in the fewest columns that hold it: no blanks, and never asterisks. `F0.d` leaves out
the 0 before the point unless it is the only digit, as gfortran does:

```fortran
print '(1x, "[", i0, "] [", z0, "] [", i0.4, "] [", f0.3, "] [", f0.2, "]")', -7, 255, 5, -0.5, 3.14159
```

prints

```text
[-7] [FF] [0005] [-.500] [3.14]
```

`I0.0` of zero is one blank. A value the record's room can't hold makes the record too long,
`%FOR-F-OUTSTAOVE`, as any field past its end does. One difference from gfortran: a negative
value that shows only zeros has no minus sign (`F0.2` of -0.001 is `.00`, gfortran's `-.00`), the
rule every F field here keeps from VMS's FORRTL. In a VAX FORTRAN unit a zero width is still a
field of no columns, which no value fits: nothing is written there, and the statement fails with
`%FOR-E-OUTCONERR` after its record, as VMS's FORRTL does.

These, and quotation marks around a format's text, are read in a `/F90` unit's FORMAT
statements and in its statements' formats, constant or held in a variable (which FTNRTL reads
when the program runs). A VAX FORTRAN unit's run-time format refuses them, as VMS's FORRTL
does, and an old program's FORMAT statements are read as before. A `/F90` unit's statements
also take the standard's BLANK='NULL' for an internal file and a unit no OPEN described, so a
blank in a number read there is nothing (`'12 3'` by I5 is 123, and 12030 after BZ), where VAX
FORTRAN's default, which its statements keep, is ZERO. How FTNRTL tells the two kinds of
statement apart, and how a nonadvancing record (below) is kept, are in FORTRAN-INTERNALS.md's
section 34.

**OPEN and INQUIRE's new specifiers** (the standard's 9.3.4 and 9.6). OPEN takes
`ACTION=` (`'READ'`, `'WRITE'`, or `'READWRITE'`, the default), `POSITION=` (`'ASIS'`, the
default, `'REWIND'`, or `'APPEND'`), `DELIM=` (`'APOSTROPHE'`, `'QUOTE'`, or `'NONE'`, the
default), `PAD=` (`'YES'`, the default, or `'NO'`), and `STATUS='REPLACE'`, each a constant
checked when compiling or a value FTNRTL checks when the program runs. `ACTION='READ'` is
READONLY's access, but CLOSE may still delete the file; a WRITE of such a unit is
`FOR-F-WRIREAFIL` (47), and a READ of an `ACTION='WRITE'` unit `FOR-F-REAWRIFIL`, "read from a
file opened ACTION='WRITE'", govax's own, FOR number 306. `POSITION='APPEND'` is DEC's
`ACCESS='APPEND'` for a sequential unit, and is only for sequential access; `DELIM=` and `PAD=`
only for a formatted file; reading only can't make a file or append to one (each
`%FORT-E-OPENCONFLICT`, or `FOR-F-INCOPECLO` when the program runs). `STATUS='REPLACE'` needs
`FILE=` (`%FORT-E-NEEDFILE`): the file's highest version, if there is one, is deleted, and a new
file made with its name, which takes the version deleted when that was the highest. An OPEN of
a connected unit's own file may change `DELIM=` and `PAD=`, as it may `BLANK=`. `PAD=` is
formatted input's, and `DELIM=` list-directed and namelist output's (both below).

INQUIRE answers `ACTION=`, `POSITION=`, `READ=`, `WRITE=`, `READWRITE=`, `DELIM=`, and `PAD=` as
the HP Fortran manual's 12.5 does: for a unit with no file, `ACTION=`, `POSITION=`, and `DELIM=`
are `'UNDEFINED'`, `READ=`, `WRITE=`, and `READWRITE=` `'UNKNOWN'`, and `PAD=` `'YES'`;
`DELIM=` is `'UNDEFINED'` for an unformatted unit and `POSITION=` for a direct or keyed one.
`POSITION=` is where the OPEN put the file, or `'REWIND'` after a REWIND statement.
`INQUIRE (IOLENGTH=N) list` gives `N` the length an unformatted record of the list's items
would have, in RECL='s units for an unformatted file, longwords, rounded up: so with `X` a
REAL and `C` a CHARACTER\*8 array of 20, `INQUIRE (IOLENGTH=N) X, C` gives 41, a RECL= for
`OPEN (..., ACCESS='DIRECT', FORM='UNFORMATTED', RECL=N)`. The compiler adds up the items'
bytes, with no call: a section's, an allocatable array's, or a passed-length dummy's when
the program runs, and nothing in the list is evaluated but what says how long it is.

**Nonadvancing I/O** (the standard's 9.2.1.3, 9.4.1.7 to 9.4.1.9, and 10.6.1.1). A formatted
sequential READ or WRITE with a format of its own, on a unit rather than an internal file, may
say `ADVANCE='NO'`: it ends without ending its record, and the next formatted statement on the
unit going the same way, advancing or not, goes on with it. Any other statement may not
(`%FORT-E-ADVANCEFORM`). `ADVANCE=` may be any CHARACTER value, `'YES'` or `'NO'` in either
case: a constant is checked when compiling, and another value when the program runs, anything
else then being `FOR-F-BADADVANCE`, "ADVANCE= value is neither YES nor NO", FOR number 308. Where
a statement starts in a record is its left tab limit, from which T counts columns and past which
TL goes no further back, so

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

A record left open is ended, written if it was being written and passed if it was being read,
by any other statement on its unit (a list-directed one too), and by CLOSE, REWIND, BACKSPACE,
ENDFILE, and the image's end. A READ at the terminal first writes each record left open at the
terminal as a prompt, as the `$` edit descriptor does, so

```fortran
write (*, '(A)', advance='NO') ' Your name? '
read (*, '(A)') name
```

asks before it waits; what the program writes after it starts a new record.

On input, `SIZE=n` gives `n` the characters the statement's data edit descriptors took from the
record, and a field that runs past the record's end, with no comma ending it first, is the end
of record: the item is edited from the field padded with blanks, the statement ends, and the
record is done. `EOR=label` goes to the label then, `IOSTAT=` is `-2` (an end of file is `-1`),
and with neither the image ends with `FOR-F-EORDURREA`, "end-of-record during read", FOR number
307. `SIZE=` and `EOR=` are only for a READ with `ADVANCE=` (`%FORT-E-ADVANCENEEDED`), and
neither, nor `END=`, for a WRITE. A nonadvancing statement on a unit with keyed access is
`FOR-F-NONADVUNIT` (309).

`PAD=`'s padding is Fortran 90's for its statements: a field an advancing READ of a `/F90` unit
finds cut short by the record's end is padded with blanks to its width, which BZ makes zeros,
so `'123'` read by `(BZ, I5)` is 12300, where a VAX FORTRAN statement reads 123, as VMS's does.
On a `PAD='NO'` unit such a field is an error, `FOR-F-RECTOOSHO` (310), and a nonadvancing READ's
end of record pads nothing but what A always pads.

**List-directed and namelist I/O** (the standard's 10.8 and 10.9). A `/F90` unit's list-directed
READ takes a character value between quotation marks as well as apostrophes (`"say ""hi"""`),
or undelimited, ended by a blank, a comma, a slash, or the record's end, apostrophes and all
(`ISN'T_BOB'S`); a VAX FORTRAN unit's still takes only apostrophes, as VMS's does. List-directed
output to a unit opened with `DELIM='APOSTROPHE'` or `DELIM='QUOTE'` delimits its character
values, doubling the delimiter inside them, so that a READ \* takes them back:

```fortran
open (10, file='LIST.DAT', delim='APOSTROPHE')
write (10, *) 'it''s', 7, 'ab'
```

writes ` 'it''s'           7 'ab'`. A delimited value longer than what is left of a record goes
on in the next record's first column, without the blank that starts the others; without
`DELIM=`, with `'NONE'`, and on an internal file, character values are written as they are.

A `/F90` unit's namelist output is Fortran 90's: ` &GRP`, each name and its values, and ` /`,
its character values undelimited unless the unit says `DELIM=` (such a value can't be read back
by a NAMELIST READ, as the HP Fortran manual warns). Its namelist input reads every column, with
no carriage control, finds the group at the first character of a record that isn't a blank (`&`
or `$` and the group's name, so `&GRP` in column 1, as other compilers write it), ends at a slash
as well as at `$` or `&`, and takes character values between quotation marks too. A `!` outside
a character value starts a comment, Fortran 95's, which runs to the record's end:

```text
! the options
&GRP I=5, NM="a/b", ! the name
 X=2.5 /
```

A VAX FORTRAN unit's namelist statements read and write VMS's ` $GRP` ... ` $END`, with
apostrophes around text as before, but for `DELIM='QUOTE'` (quotation marks) and
`DELIM='NONE'` (none).

A `/F90` unit's namelist input takes sections in names, with or without a stride, their elements
in array element order: `X(3:4) = 2*1.5`, `K(2:6:2) = 7, 8, 9`, `K(5:1:-2) = 1, 2, 3`,
`M(2,:) = 3*6`, and `C(1:3:2)(2:3) = 'XY', 'ZW'` (a substring of each element). A name of one
element, every subscript given, keeps VMS's rule: its values go to that element and the ones
after it in its array, so `K(5) = 1, 2` sets K(5) and K(6), and `VS(1)%V(2) = 2*4` V(2) and V(3)
of VS(1); but `VS%V(1) = 5, 6` is a section, every element's V(1). A section out of bounds or
with a stride of 0 is `FOR-F-INVREFVAR`, and an empty one takes no value. A VAX FORTRAN unit's
name can't have a section, as VMS's can't.

### Dynamic arrays

**Allocatable arrays** (the standard's 5.1.2.4.3, 5.2.6, and 6.3). An array declared
ALLOCATABLE, with a colon for each of its dimensions, has a rank and nothing more until
ALLOCATE gives it bounds, which may be any INTEGER values the program computes;
DEALLOCATE gives its memory back, and ALLOCATED says which it is now. Allocated, it is an
array like any other, by elements, whole, or in sections, and SIZE, LBOUND, UBOUND, and
SHAPE answer for the bounds it was given:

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

An upper bound below its lower gives a dimension no elements, an array that is still
allocated. The ALLOCATABLE statement gives the attribute too (`ALLOCATABLE :: G(:, :)`),
and the colons may come from DIMENSION. An allocatable array can't be a dummy argument or
a function's value (`ALLOCDUMMY`), nor be in COMMON, EQUIVALENCE, DATA, or a NAMELIST
group (`ALLOCATTR`); colons on any other array are `DEFERREDNOTALLOC`. A bound in
ALLOCATE may not use an array the same statement allocates (`ALLOCSELF`).

The array is its descriptor, class NCA, which FTNRTL's `FTN$ALLOCATE` fills in with
memory from LIB$GET_VM (FORTRAN-INTERNALS.md will describe it). Allocating an array that
is allocated is `%FOR-F-ALREADYALLOC`, deallocating one that isn't `%FOR-F-NOTALLOC`
(govax's own conditions, FOR numbers 301 and 302), and running out of memory VAX
FORTRAN's `%FOR-F-INSVIRMEM` (also an array past 2,147,483,647 bytes); each is severe,
ending the program. With `STAT=`, naming an INTEGER variable or array element, the
statement goes on instead: it stores 0 when every object worked, and otherwise the FOR
number of the first failure (301, 302, or 41), leaving that object and those after it as
they were:

```fortran
  allocate (a(n), b(n), stat=ist)
  if (ist /= 0) then
    print *, 'no room:', ist, allocated(a), allocated(b)
  end if
```

A subprogram's own allocatable arrays that aren't saved (by SAVE, with their names or with
none, or STATIC) are deallocated, if allocated, at each of its returns: RETURN, END, an
alternate return (its number computed first), whichever entry point it was called by. So
each call finds them unallocated, and a recursive procedure's levels each have their own.
A main program's last as long as it does, a SAVE'd one keeps its elements from call to
call, and a host's array that an internal procedure allocates is the host's, freed at the
host's return. A routine left by an unwind (a condition handler's `SYS$UNWIND`, or
`LIB$SIG_TO_RET`) runs none of that code, so each entry point also marks the arrays
unallocated: the unwound call's memory is lost, but the next call allocates them again
without `%FOR-F-ALREADYALLOC`.

**Automatic arrays** (the standard's 5.1.2.4.1 and 7.1.6.2). A subprogram's own array may
have bounds that aren't constants, computed each time it is entered from its dummy
arguments, variables in common blocks, a host's variables, and the inquiry functions SIZE,
LBOUND, UBOUND, and LEN of those, with MAX, MIN, MOD, ABS, INT, NINT, DIM, and SIGN. Its
elements are made on the stack then and given back at the return, so each call, and each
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

An upper bound below the lower gives a dimension no elements. The inquiry functions may
be used in an adjustable array's bounds too (`REAL B(SIZE(A))` for a dummy `B`). An automatic array can't be in COMMON, EQUIVALENCE, DATA, or a NAMELIST group, nor
be named by SAVE or STATIC (`AUTOATTR`); a SAVE with no list leaves it alone. Its bounds
can't ask about another automatic or allocatable array (`BOUNDREF`), and a main program's
arrays must still have constant bounds (`ADJNOTDUMMY`). Under ENTRY, each entry point makes
the automatic arrays whose bounds use only its own dummy arguments. The storage is the
user stack's (2 MB with paging off), and an array too large for it ends the program as a
runaway recursion does, with no message.

**CHARACTER lengths that aren't constant** (the standard's 5.1.1.5). A length, written
`CHARACTER(LEN=N)` or `CHARACTER*(N)`, may be made of what an automatic array's bounds
may be, and is computed in the same way, each time the subprogram is entered; it doesn't
change if `N` does later, and one less than 0 is 0. A dummy argument with such a length is
the first `N` characters of its actual argument (which must have at least that many), and
`LEN` of it is `N`; the subprogram's own names with one are automatic objects, made on the
stack as automatic arrays are, alone or as arrays of either kind of bounds:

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

prints `[*  RESULTS*  ]` for `call frame('RESULTS', 3)`: each pad is three characters, its
first an asterisk. Such a name is passed to another routine by a descriptor of its length, so a
passed-length dummy (`CHARACTER*(*)`) gets `N`. It can't be in COMMON, EQUIVALENCE, DATA,
or a NAMELIST group, nor be named by SAVE or STATIC (`AUTOLENATTR`), and a main program's
names must have constant lengths (`LENNOTDUMMY`). `LEN` of a whole array or a section is its
elements' length. Such names stand in array expressions as any CHARACTER array does: an
assignment through a temporary, `MERGE`, a concatenation (each element's built in a dynamic
string, freed at once), and a CHARACTER function's value (called once, before the
statement's loops). A function's value may have such a length too (below,
"Array-valued functions").

**Assumed-shape dummy arguments** (the standard's 5.1.2.4.2 and 12.4.1.1). A dummy array
declared with a colon for each dimension, `A(:, :)`, takes its shape from its actual
argument: a whole array of any kind, or a section, with any steps, backward too. Its lower
bounds are its own, 1 or as declared (`A(0:, :)`, a constant or a specification
expression of the routine's dummies), never the actual's, and its upper bounds follow from
the actual's extents. Changing an element changes the caller's:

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

The actual argument goes by a class NCA descriptor (the OpenVMS Calling Standard's 5.7),
whose strides in bytes say where each element is, so the caller must know the dummy is
assumed-shape: a procedure with one can be referenced only through an explicit interface,
its own as an internal procedure, an interface block's, or a recursive procedure's own
(`EXPLICITREQ` for a procedure of the same file without one). The actual must be an array
of the dummy's rank (`ARGRANK`; an element won't do), not an assumed-size array
(`NOSHAPE`), and of the dummy's CHARACTER length where both are known (`ARGLENGTH`); a
`CHARACTER(LEN=*)` one takes the actual's. A substring of each element, `C(2:4)(2:3)`, is
described where it is too. Any other array value, an expression (`A * 2.0`, `SQRT(A)`, a
constructor), a section with a vector subscript (`A(IV)`), or an array in parentheses
(`(A)`), is computed into a temporary of the calling statement's, on the stack or past 64
KB the heap, and that is passed; nothing is copied back, so such a dummy mustn't be
changed (INTENT(OUT) or INTENT(INOUT) draws `NOTDEFINABLE`). A generic name chooses a
specific with an assumed-shape dummy for any of these. A MACRO caller builds the descriptor
itself, class NCA, or class A, whose multipliers the entry turns into strides: each entry
point copies it, with the dummy's own bounds, into a descriptor of the routine's, and under
`/CHECK=BOUNDS` refuses anything else, or a descriptor of another rank, with
`%FOR-F-BADARRDESC`. Inside, an assumed-shape array is used as any other: by element, whole, by
section, with SIZE, LBOUND, UBOUND, SHAPE, and the reductions, and passed on to another
assumed-shape dummy whole or as a section; an I/O list takes it as one item, by its descriptor.
An OPTIONAL one may be left out, and passed on to another OPTIONAL dummy is left out there
too (so is an OPTIONAL explicit-shape one); an ENTRY may have one. Not there yet: a
CHARACTER array expression whose length is known only when the program runs and isn't made
of variables, arrays, and concatenations of them, as such an argument. Under `/DEBUG` the
debugger reads such a dummy through its descriptor ([section 10](#10-debugging-a-compiled-program)).

**Sections and expressions to other dummies.** A dummy that isn't assumed-shape, an
explicit-shape or assumed-size array, or any dummy of a routine with no interface, takes
the address of its actual's first element and finds the rest one after another (sequence
association), as every FORTRAN-77 array dummy does. A section or an array expression may
be passed to one:

```fortran
      CALL TOTAL(A(:, J), N, T)       ! a column: passed where it is
      CALL TOTAL(A(J, :), M, T)       ! a row: through a temporary
      CALL TOTAL(A(:, 1) * 2.0, N, T) ! an expression: through a temporary
```

A section whose elements are already one after another (the whole of each dimension up to
one taken by a step of 1, then single subscripts: `A(:, J)`, `A(2:5, J)`) is passed where it
is. Any other is copied into a temporary of the calling statement's (on the stack, or past
64 KB the heap), which is passed, and copied back when the call returns, unless the dummy
is `INTENT(IN)`; a function reference's copy back is done before the rest of its
statement. An expression, a section with a vector subscript, or an array in parentheses
is copied in only, as for an assumed-shape dummy. An assumed-shape array, or a section of
one, is tested when the program runs: if its strides say its elements are one after
another after all, it is passed where it is, else through a temporary. A CHARACTER one
goes by a class A descriptor of whichever is passed. An assumed-shape array may be a
run-time format, an internal file, or ENCODE's or DECODE's buffer the same way, copied back
after a WRITE or ENCODE. Not there yet: a section, an expression, or an assumed-shape array
given to `%REF`, `%DESCR`, `%LOC`, or a system subroutine (DATE, IDATE, ...).

**Array-valued functions** (the standard's 12.5.2.2 and 12.3.1.1). A function's value may
be an array: its name (or its `RESULT` variable) given dimensions, in its type statement,
a `DIMENSION` statement, or with `DIMENSION=`. Inside the function the value is an array
like any other, assigned whole or an element at a time; a function whose value has no
`RESULT` variable can't name itself to recurse, since `F(N - 1)` is then an element:

```fortran
function cross(a, b)
  real :: a(3), b(3), cross(3)
  cross(1) = a(2) * b(3) - a(3) * b(2)
  cross(2) = a(3) * b(1) - a(1) * b(3)
  cross(3) = a(1) * b(2) - a(2) * b(1)
end function
```

A caller must know the value is an array, so a reference needs an explicit interface: an
interface body, as for `CROSS` here, or the function being internal, or a recursive
function's reference to itself; one of the file's functions referenced without one is
`EXPLICITVALUE`, and an interface body that gives its value another rank or extent
`INTERFACEDIFF`. Its value is then an array expression of that shape: assigned (even to the
function's own argument, `Z = UNIT(Z)`), in an elemental operation, a reduction, `MATMUL`,
a WHERE mask, an output list, or an actual argument of any kind of dummy. Each reference is
called once, before its statement's loops, its value into a temporary of the calling
statement's whose address the call passes as a hidden first argument, as a `REAL*16`
function's place is passed (a class A descriptor of it for a CHARACTER value). A CHARACTER
value's length must be known (`STARARRAY` for `CHARACTER*(*)`).

A value's bounds may be specification expressions, as an automatic array's are (above):
the function's dummies, `SIZE` of an assumed-shape one, its common blocks, its host's
variables. Only the function can work them out, so it makes the value itself:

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

The hidden first argument is then a class NCA descriptor of the caller's, its `POINTER` 0,
and the function, as it is entered, computes the bounds, takes the storage from the heap
(FTNRTL's `FTN$GET_TEMP`, at least 8 bytes, so that a value of no elements has an address
too), and fills the descriptor in: `POINTER`, `ARSIZE`, `A0`, the strides, and the bounds,
the elements one after another. The caller reads the value through it and gives the storage
back with `FTN$DEALLOCATE` at the end of the statement, which calls the function once
however the value is used; a value passed to an assumed-shape dummy goes by that descriptor,
and to any other dummy by its `POINTER`, with no copy. A program in MACRO may call such a
function the same way and give the block back with `LIB$FREE_VM` of `ARSIZE` bytes (8 if
less). A statement left by an unwind leaves its block allocated; the next statement to use
the descriptor's cell gives it back.

A CHARACTER value's length may be a specification expression too, `CHARACTER(LEN=N*LEN(C))
REP`, scalar or array, and the function makes that value the same way. An array's element
length is its class NCA descriptor's first word. A scalar is the Calling Standard's dynamic
text: the caller passes a class D descriptor, the function gets the string with
`LIB$SGET1_DD`, and the caller gives it back with `LIB$SFREE1_DD` at the end of the
statement. `LEN` of such a reference calls the function.

A function whose value is an array, or one it makes, may have ENTRY statements. Every entry
point's value is then the function's own variable, so each must be declared alike: the same
rank, extents, bounds as written, and length (`ENTRYVALUE` otherwise). And an entry point must
have every dummy argument the value's bounds or length use, or it couldn't make the value
(`ENTRYMAKE`):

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

**Modules** (the standard's 11.3). A `MODULE` holds data, types, constants, interfaces, and
procedures for the units that `USE` it. Its specification part may hold declarations, types,
interface blocks, PARAMETERs, COMMON, EQUIVALENCE, DATA, NAMELIST, SAVE, IMPLICIT, USE, and
PUBLIC and PRIVATE, but no executable statement, statement function, ENTRY, FORMAT, or automatic
object (`%FORT-E-MODSTMT` for a statement, a message of its own for the rest); after `CONTAINS` come its *module procedures*, which see the
module's names as an internal procedure sees its host's, and may have internal procedures of
their own:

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

A module's variables keep their values for the whole run, with or without SAVE, and under
`/RECURSIVE` too: they are a program section of their own, `$MOD$SHAPES`, laid out and
initialized as a common block is, which every user's object contributes to. A module procedure
is a global routine named `MODULE.PROCEDURE` (`SHAPES.DIST`), so it never meets an external
routine or another module's procedure of the same name; a program in MACRO may call it by that
name. A name past MACRO's 31 characters is shortened to its first 22, `$`, and 8 hexadecimal
digits made from the whole name, the same in the module and every user; the listing gives both.

**USE.** `USE SHAPES` gives a unit every public entity of the module; `USE SHAPES, R => RADIUS`
gives them all with RADIUS called R here; `USE SHAPES, ONLY: POINT, STEPS => MOVES` gives only
those listed, by a name, a rename, or a generic name, `OPERATOR(op)`, or `ASSIGNMENT(=)`.
Several USEs of one module in a unit are joined: one without ONLY gives everything. USE statements
come first in a unit, before IMPLICIT; IMPLICIT doesn't come with a module. A name a USE gives
is the unit's own: it hides a host's name of the same spelling, and the unit may not declare it
again (no type statement, DIMENSION, DATA, or SAVE of it, `%FORT-E-USEATTR`; no COMMON or
EQUIVALENCE, `%FORT-E-USECOMMON`), though it may put it in a NAMELIST group. A module may use
other modules and pass on what they give it; a unit may use a module in a main program, a
subprogram, a module procedure, an internal procedure, or an interface body, which is how an
interface body reaches a module's types. A module may not use itself, directly or through
others (`%FORT-E-MODCYCLE`), and in one file a module comes before its users
(`%FORT-E-MODLATER`).

**One name from two modules.** Two USEs may give one local name. If both reach the same entity
(module M passes on J's X, and the unit uses both J and M), it is one name. If they reach
different entities, the unit may still compile, as long as it never uses the name:

```text
%FORT-E-USEAMBIG, N can't be referenced here: the modules A and B each give an entity of that name
  at line 10 of DUA1:[WORK]AMB.F90;1
    print *, n
  -----------^
```

A rename or an ONLY list settles it. Generic names are different: generic names (or operators)
of one name from several modules become one generic name, whose specific procedures must all be
told apart by their arguments in the unit that joins them (`%FORT-E-GENERICAMBIG` at the USE).

**PUBLIC and PRIVATE** (5.1.2.2, 5.2.3, 4.4.1), only in a module. Every name of a module is
public unless the module says `PRIVATE` alone, which makes its default private; then
`PUBLIC :: list` and `PRIVATE :: list` (or the attributes, `REAL, PRIVATE :: SCALE`) set names
one by one, a generic name or `OPERATOR(op)` among them, and a name the module itself has from
another module, which it then passes on or keeps to itself. A private name is the module's and
its procedures' alone (`%FORT-E-ONLYPUBLIC` for one in a user's ONLY list). A private specific
procedure of a public generic name is still called through the generic name, as `SHIFT_BOTH`
is above. A public entity may not be of a private type, nor a public module procedure have an
argument or value of one (`ACCESSTYPE`, `ACCESSPROC`). `TYPE, PRIVATE :: T` makes a type
private; a `PRIVATE` statement inside a public type's definition makes its components private:
users may declare, assign, and pass its objects, but not name a component or use its
constructor (`%FORT-E-COMPPRIVATE`).

**Generic names and operators from modules.** An `INTERFACE name`, `INTERFACE OPERATOR(op)`, or
`INTERFACE ASSIGNMENT(=)` block in a module names its module procedures with
`MODULE PROCEDURE`; a user may do the same for module procedures it uses, to make generic names
of its own. Interface bodies in a module describe external procedures, as anywhere else.

**Module files and separate compilation.** Compiling a module writes its *module file*, `NAME.F90$MOD`, a Fortran text of what its users may reach,
in the default directory (where the object goes) or in the one `/MODULE=directory` names;
a module file that would come out no different is left as it is, so its date (or on a volume
its version) says when the module last changed for its users. No module file is written by a
compilation with an error; one is with `/NOOBJECT`. A `USE` finds a module earlier in the same
compilation, or else its module file: in the `/MODULE` directory (or the default directory),
then the first source's directory, then each directory of `/MODULE_PATH=(directory,...)` or,
without it, each translation of the logical name `FORT$MODULES`; on the host a file's name is
tried in the case of the source's type, then the other; and last, govax's definition modules
(below). A module is compiled before its users, and `%FORT-E-MODNOTFOUND` names every file it
looked for:

```text
$ FORTRAN SHAPES
$ FORTRAN/MODULE_PATH=([LIB]) PROG
$ LINK PROG,SHAPES
```

**Definition modules to USE.** Each of govax's definition modules
([section 4](#4-source-lines)'s table) is also a module, named `STARLET_` and the
definition module's name without its `$`: `USE STARLET_SSDEF` gives what `INCLUDE '($SSDEF)'`
does, and ONLY and renames work as for any module. No file holds them: when no directory has a
module file of the name, the compiler makes the module's text from the definition module. They
have no object to link.

```fortran
program now
  use starlet_ssdef
  use starlet_syssrvnam, only: sys$gettim
  integer :: status, time(2)
  status = sys$gettim(time)
  if (status /= ss$_normal) call lib$signal(%val(status))
end program now
```

A module's external procedures are among what its users reach, those with only an `EXTERNAL`
statement or attribute (`INTEGER, EXTERNAL :: TWICE`) as well as those with interface bodies.

A user's object refers to the module's *stamp*, a global symbol `$MOD$NAME.nnnnnnnn` of its
module file's digest, which the module's object defines when it has variables or procedures.
Linked with the object of a module since compiled from a changed source, the user's old object
is LINK's undefined symbol, naming the stamp: compile the user again. A module and its users
must agree on `/G_FLOATING` when the module has a REAL\*8 or COMPLEX\*16 entity
(`%FORT-E-MODFORMAT`).

In a listing a module has a storage map of its variables, each in the module's section
`$MOD$NAME` as a common block's are, and a module procedure's map and cross reference are
headed `MODULE.PROCEDURE`, with a line naming its global name if that had to be shortened
(MACRO's names have 31 characters). A user's map and cross reference say where each
use-associated name came from, and its cross reference has a row for each module its `USE`
statements name. A name a `USE` of a whole module gave, and the unit never mentions, has no
row, as a text library's name doesn't; one an `ONLY` list or a rename names has one:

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

`SPARE` has no row: `PROG` never mentions it.

A name a module passes on from another says that too (`from SHAPES, defined in GEOM`).
`/WARNINGS=UNUSED` doesn't report a module's public names, which are its users', nor what a
`USE` of a whole module gave; it does report a name an `ONLY` list or rename asked for and
nothing uses.

The rest of Fortran 90's procedures are in the listing too. A generic name is `generic`,
and `OPERATOR(.PLUS.)` and `ASSIGNMENT(=)` are rows of their own (`operator`,
`assignment`), defined by their `INTERFACE` statements, or by a `USE` (`from SHAPES`), and
used wherever an operation or an assignment calls one of their procedures. That call is the
operator's use, not the procedure's: a specific procedure that a unit reaches only through
a generic name or an operator has no row there. A module procedure, like an internal one,
is defined in its host's cross reference on its `FUNCTION` or `SUBROUTINE` line. Each
name's attributes follow its type, in the map and the cross reference (`REAL, ALLOCATABLE
(:)`, `REAL array, INTENT(IN), OPTIONAL`), and the map gives the address of an allocatable
array, an automatic array, or an array pointer as `descriptor at $LOCAL+24`, since what is
stored there is the descriptor and not the elements. An internal or module procedure's
cross reference lists the names it uses from its host, marked `from PROBE` the way a
`USE`'s names are marked `from SHAPES`:

```text
Cross reference for PROBE.SHOW              (D defined, A assigned, a blank is used)
  I      INTEGER from PROBE                64A
  LINE   INTEGER from PROBE                65A  65   67
  W      REAL array, INTENT(IN), OPTIONAL  62D  63D  64   67
  SIZE   intrinsic                         63
```

The host's own cross reference also includes those lines, because they mention its names.

### Pointers

**Pointers** (the standard's 5.1.2.7, 5.1.2.8, 6.3.2, 7.5.2, and 13.13.13). A variable with
the POINTER attribute holds not a value but where one is: it *points at* a variable, its
*target*, and wherever a value or a variable is wanted (in an expression, on the left of
`=`, in an I/O list, as an internal file, or as an actual argument) it stands for that
target. `P => T` makes T the target; `NULLIFY (P)` makes P point at nothing
(*disassociated*); `ASSOCIATED(P)` says whether P points at anything, `ASSOCIATED(P, T)`
whether at T, and `ASSOCIATED(P, Q)` whether P and the pointer Q point at the same thing:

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

prints `7 2 T F`. A target must be a variable with the TARGET attribute, an element, a
substring, or a component of one, or another pointer, whose target is taken (`NOTTARGET`
otherwise), of the pointer's type, kind, and rank, and for CHARACTER of its length when both
lengths are constants (`POINTERTYPE`); an expression or a function's value is no target
(`NOTTARGET`, `POINTERFUNC`). `=>`, NULLIFY, and ASSOCIATED take a pointer itself
(`NOTPOINTER` for anything else). A pointer may be in a module or in COMMON, may be
AUTOMATIC, VOLATILE, or SAVE'd, and may point at a record of a derived type, whose components
are then reached through it (`PP%X`); its only initial value is `NULL()`, by `=>` or DATA
(below), and it may not be in a NAMELIST group or EQUIVALENCE (`POINTERATTR`). TARGET excludes POINTER, and POINTER
excludes ALLOCATABLE.

A pointer is its target's address, a longword, or for CHARACTER a descriptor of its target's
length and address; so `P => N` is a `MOVAL`, `P = 5` a `MOVL #5,@P`, and a pointer passed
to an ordinary dummy argument passes its target, at no cost. **Every pointer starts
disassociated**: a static one's storage starts at zero, and one in a stack frame (a RECURSIVE
or AUTOMATIC unit's) is cleared each time its routine is entered. Fortran 90 leaves a
pointer's status undefined until something sets it; govax's is Fortran 95's rule, a choice,
and a program that relies on it may act differently elsewhere. A pointer whose target was a
routine's local variable becomes meaningless when that routine returns, as the standard
says, and nothing catches its use. The debugger doesn't show pointers yet, and a pointer's
row of the storage map says `INTEGER, POINTER`.

An **array pointer** is declared with a colon for each dimension, `REAL, POINTER :: V(:)`,
`INTEGER, POINTER :: Q(:, :)` (`POINTERSHAPE` for any other bound): its shape, bounds, and
elements are its target's, which may be a whole array, a section, or another array pointer:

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

prints `1 4 120`, then `20 50 80 110`. A pointer to a whole array, or to a whole array
component (`T%COORD`), has that array's bounds; one to a section, or to a component of an
array of records (`PATH%X`), has bounds from 1, the section's extents (the standard's
5.1.2.4.3). The target's rank must be the pointer's (`POINTERTYPE`), and a section with a
vector subscript is no target (`VECTORTARGET`). `P => P(N:1:-1)` is allowed, and reverses
P. `ASSOCIATED(P, T)` is true when P points at exactly T's elements in T's order (`P =>
A(:N)` is associated with A when N is A's upper bound), and never for a target with no
elements. An array pointer is an array everywhere else: its elements, sections, and whole
value in expressions, assignments, WHERE, and I/O lists; LBOUND, UBOUND, SIZE, and SHAPE; as
an actual argument to an assumed-shape dummy, which gets its descriptor, or to an
explicit-shape one, which gets its elements one after another (copied there and back when
they aren't). An array assignment whose two sides may meet through a pointer (`A = P`, with P
perhaps pointing into A) is computed into a temporary first.

An array pointer is a class NCA descriptor of its target, as an allocatable array is (above),
and `=>` fills it in; nothing is copied. Its target may be a section, so its elements are
found through every dimension's stride, as an assumed-shape dummy's are.

ALLOCATE of a pointer gives it a new target of its own, a scalar (`ALLOCATE (P)`, no bounds)
or an array with the bounds given (`ALLOCATE (V(0:N))`); whatever the pointer pointed at
before is left as it was, so ALLOCATE of a pointer already associated is no error (keep the
old target through another pointer, or it is lost). DEALLOCATE of a pointer gives its target
back and leaves it disassociated; the target must be one ALLOCATE made, and the whole of it.
DEALLOCATE of a disassociated pointer is `%FOR-F-NOTALLOC` (FOR number 302), and of a pointer
to anything else (a TARGET variable, an allocatable array, part of an allocated target, a
target already given back through another pointer) `%FOR-F-BADDEALLOC`, "the pointer's target
was not made by ALLOCATE, or is not the whole of it" (FOR number 304, govax's own; the
standard leaves this undefined, and most compilers don't check it). STAT= works as for
allocatable arrays. Growing an array is a matter of pointers:

```fortran
allocate (bigger(2 * n))
bigger(1:n) = v
deallocate (v)
v => bigger
```

A derived type may have **pointer components**, `INTEGER, POINTER :: P` or `TYPE(NODE),
POINTER :: NEXT` in its definition, of any type in scope, the type being defined among them:
that is how a linked list or a tree is made.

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

prints `30 20 10 F`. A reference goes through each pointer component on its way, so
`HEAD%NEXT%VALUE` is the VALUE of the node HEAD's NEXT points at; such a component is a
pointer like any other in `=>`, NULLIFY, ASSOCIATED, ALLOCATE, and DEALLOCATE
(`ALLOCATE (HEAD%NEXT)`), and stands for its target everywhere else, an actual argument to an
ordinary dummy among them (a recursive routine walking a tree takes `T%LEFT` as its node). A
structure constructor gives a pointer component a target (a TARGET variable or a part of one,
or a pointer), never a value, so a constructor of such a type is never a constant, and
intrinsic assignment of a record copies its pointers, not their targets. No pointer component
may follow a part of a reference that has a rank: `NODES(:)%NEXT` names no array
(`POINTERRANKED`). An object of a type with a pointer component, at any depth, can't be an
item of an I/O list, in a NAMELIST group or EQUIVALENCE, or given an initial value
(`POINTERPART`); its components that aren't pointers can. A pointer component is laid out as a
pointer variable is, on a longword boundary in a naturally aligned type, and the storage map
shows it `TYPE(NODE), POINTER`.

Pointer components start disassociated too: storage ALLOCATE makes for a type with pointers in
it (a pointer's target, or an allocatable array's elements) is cleared, and so are the
pointers of records in a stack frame, and of an automatic array's, at each entry. Fortran 90
and 95 leave them undefined, and gfortran doesn't clear them, so a program that relies on it
may not be portable as they are unique to govax Fortran.

A pointer component may be an **array pointer**, its shape deferred, `INTEGER, POINTER ::
V(:)` or `TYPE(NODE), POINTER :: KIDS(:)` (a tree whose nodes point at an array of their
children). It is an array pointer in every way a named one is: `H%V => A(2:9:3)`, `H%V(I)`,
`H%V(1:3)`, `SUM (H%V)`, `SIZE (H%V)` and the other inquiries, `ALLOCATE (H%V(0:N))` (the
bounds in the reference's list), DEALLOCATE, NULLIFY, ASSOCIATED, and `H%V` as an actual
argument to an assumed-shape or an explicit-shape dummy. `T%KIDS(2)%KEY` is a field of one
record it points at, and `T%KIDS%KEY` the array of every one's. Its storage in the record is
its descriptor, as a named array pointer's is (20 bytes and 12 for each dimension), which
intrinsic assignment of the record copies, and the storage map shows it `INTEGER, POINTER (:)`.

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

A dummy argument may be a pointer, `REAL, POINTER :: A(:)`, a **pointer dummy**. Its actual
argument must then be a pointer to the same type, kind, and rank, and the same length when both
are constants (`POINTERARG`), and the routine is given that pointer itself: what it does to its
dummy, `=>`, NULLIFY, ALLOCATE, or DEALLOCATE, it does to the caller's pointer. That is how a
routine grows a caller's array or adds a node to a caller's list:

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

`CALL PUSH (LIST, 5)` puts a node at the front of LIST, and `CALL PUSH (LIST%NEXT, 7)` one after
its first. A pointer dummy may be OPTIONAL, but has no INTENT; a `CHARACTER(LEN=*)` one has its
actual's declared length. A routine with a pointer or a TARGET dummy can be called only through
an explicit interface, a module's, an internal procedure's, or an interface block's
(`EXPLICITREQ`), and an interface block must say POINTER and TARGET where the routine does
(`INTERFACEDIFF`). What the routine is given is the address of the caller's own pointer, its
longword or its descriptor, so nothing is copied in or back.

A function's value may be a pointer, `REAL, POINTER :: LARGEST` in the function: a **pointer
result**. Inside the function it is a pointer like any other, given its association by `=>`,
ALLOCATE, or NULLIFY; it starts each call disassociated, so a function that gives it none returns
a pointer to nothing. The caller is given the association, not a value: where a reference stands
in an expression, an argument, or an output list, it stands for the target, and `P => F(X)` makes
P point where the function's value does.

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

prints `7.000000       14.00000`: BIG pointed at the 9.0, which became 0.0. A function whose value
is a pointer can be called only through an explicit interface (`EXPLICITPOINTER`), and an
interface block must say POINTER where the function does (`INTERFACEDIFF`); an ENTRY in such a
function is a pointer of the same type (`ENTRYVALUE`). ASSOCIATED takes such a reference as
either argument: `ASSOCIATED (LARGEST ())` asks whether it points anywhere. A scalar pointer's address comes back in
R0, a CHARACTER one's descriptor in R0 and R1, and an array pointer's descriptor through a hidden
first argument, the address of a class NCA descriptor of the caller's, which the function fills
in. An array assignment whose value is reached through a pointer function, `X(4:6) = EVENS(X)`,
goes through a temporary, the function's value perhaps being part of X.

**NULL()**, Fortran 95's, is a disassociated pointer: of the type, kind, and rank of the
pointer it is given to, so it may stand only where a pointer's value goes (`NULLPLACE`
anywhere else). `P => NULL()` is `NULLIFY (P)`; `INTEGER, POINTER :: P => NULL()` and
`DATA P /NULL()/` give P that initial value (anything else after a declaration's `=>` is
`POINTERINIT`, and in DATA for a pointer `POINTERATTR`), which, as any initial value, gives P
the SAVE attribute, so it is static even in a RECURSIVE unit; a structure constructor's
`NULL()` leaves its pointer component disassociated, `NODE(5, NULL())`; and a pointer dummy
given `NULL()` gets a disassociated pointer of its own kind, which the routine may change, the
caller keeping nothing of it.

```fortran
type(node), pointer :: head => null()
...
head = node(1, null())
call walk(null(), count)    ! COUNT is 0
```

Its one argument, MOLD, a pointer of any association status, says which kind of pointer is
meant; where the context says too, they must agree (`POINTERTYPE`). The place MOLD is needed
is a generic name's reference, `CALL DESCRIBE (NULL (Q))`, when the generic's specifics differ
only in their pointer dummies: without MOLD, `NULL()` fits each of them (`NULLMOLD`). Under
`/NOF90` NULL is the intrinsic only where a pointer's value goes, and elsewhere a name of the
program's, as VAX FORTRAN had it. Every pointer already starts disassociated in govax (above),
so `=> NULL()` costs nothing; it is what makes a program say so in Fortran 95's terms, and
other compilers need it.

**What TARGET is for.** A pointer may point only at a TARGET, a part of one, memory
ALLOCATE made, or another pointer's target, and only at a value of its own type. So
under `/OPTIMIZE` a store through a pointer is taken to change only those: a TARGET of the
pointer's type (or a record holding a component of that type, or the other way round),
anything sharing a TARGET's storage by EQUIVALENCE, another pointer's target of such a
type, and anything in COMMON, which another unit may have declared a TARGET. A module's
variables are judged by their own attributes. Every other variable, and every dummy
argument without TARGET (which the standard forbids changing through a pointer while it
is the dummy), may stay in a register across the store:

```fortran
integer, pointer :: p
integer :: k
...
do i = 1, n
  p = p + k        ! K stays in a register; were it a TARGET, it couldn't
end do
```

A CHARACTER pointer may point at any length's text, so every CHARACTER TARGET is in
reach of one. Any call may change any pointer's target.

### Fortran 95

Fortran 95 (ISO/IEC 1539-1:1997) is a small revision of Fortran 90: a few new statements and
procedures, rules made explicit, and some old features named obsolescent or deleted. govax
compiles its additions in the same compiler and under the same `/F90` setting; nothing about a
Fortran 90 or VAX FORTRAN program changes. Each addition is described with the part of the
language it belongs to:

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

FORALL, PURE, ELEMENTAL, the new forms of WHERE, `END INTERFACE`'s name, default
initialization, the intrinsics' new keywords, and `NULL()` where a pointer's value goes are
compiled under `/NOF90` too, so a fixed-form VAX FORTRAN unit may use them; VAX
FORTRAN gave none of those texts a meaning. Zero-sized arrays, zero widths, and namelist
comments are only Fortran 90's, under `/F90`: to VAX FORTRAN `A(5:1)` is `BOUNDORDER`, `I0` a
field too narrow for any value (`OUTCONERR`), and a `!` in namelist input `SYNERRNAM`, and a
program compiled `/NOF90` still gets those answers. `CPU_TIME`, like Fortran 90's other intrinsic
subroutines, is intrinsic under `/F90` or by an `INTRINSIC` statement. `/STANDARD=F90` judges a
program by Fortran 90 with Fortran 95's additions, so it flags none of them;
`/STANDARD=F77` flags each as an extension.

A word the compiler doesn't know before `FUNCTION` or `SUBROUTINE`, as in Fortran 2008's
`IMPURE ELEMENTAL SUBROUTINE S(X)`, is `%FORT-E-UNRECPREFIX`, and the rest of the line is still
read as the header, so the unit and its other prefixes are kept and only that line is wrong.

`testdata/fortran90/modules/colony` uses Fortran 95's additions together: Conway's Life on a
torus, its cells a type with default values, set by an elemental defined assignment from a
letter, stepped by an ELEMENTAL function of the whole board, counted by PURE functions inside
FORALL, and reported through a WHERE in a WHERE, MAXLOC with `DIM=`, `I0`, and `F0.2`, each
colony read as a NAMELIST group with comments. gfortran `-std=f95` prints what govax prints.

### fcalc, a whole program

fcalc, the calculator in the user's manual's [section 6.6](MANUAL.md#fcalc-a-calculator), is govax's example of a whole
Fortran 90 program: about 11,000 lines in 15 modules and a main program, each file one unit,
written for a reader learning Fortran 90 and numerical programming, and commented so. Its
sources are on the system volume in `SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]`, with the procedure
that builds it, `BUILDFCALC.COM` (the user's manual's [Appendix E](MANUAL.md#appendix-e-customizing-the-system-from-source)).
Each module is compiled before the modules that USE it, since compiling one writes the module
file, `NAME.F90$MOD`, that a later one reads:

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

The build is the three commands for each file, then one LINK:

```text
$ FORTRAN/G_FLOATING FCPLATFORM
$ ...                              ! and so on, FCKINDS through FCALC
$ LINK/EXECUTABLE=FCALC FCALC,FCPLATFORM,FCKINDS,FCMESSAGES,FCVALUES,-
_$ FCARRAYS,FCLEXER,FCTREE,FCSYMBOLS,FCFUNCS,FCPOLY,FCMATRIX,FCEVAL,-
_$ FCNUMERIC,FCPLOT,FCSTATE
```

`/G_FLOATING` matters: fcalc's kind, `SELECTED_REAL_KIND(15, 300)`, is REAL\*8 in G_floating,
IEEE double's twin; under D_floating, whose REAL\*8 reaches only 1E38, the same request is
REAL\*16, H_floating, twice the size and slower. Every operation and function checks its operands before the machine
could overflow, divide by zero, or meet a reserved operand, and treats a value below the
smallest as zero, so the VAX, which traps where an IEEE machine gives an infinity, and gfortran
on an IEEE host compute the same values, shown to 12 digits by default.

fcalc was built in every mode govax's compiler has (`/OPTIMIZE` both ways, `/RECURSIVE` both
ways, both paging modes, `/CHECK=ALL`, and `/DEBUG`), and each build printed the same output
for each of its eleven test scripts. `/LIST/CROSS_REFERENCE`, `/STANDARD=F90`, and
`/WARNINGS=ALL` were run on every module; the few messages left are each deliberate: VMS
extensions in `FCPLATFORM`, internal procedures declaring locals of their own that hide a
host's name, and a variable read only to throw away the rest of a line too long. A debugger session breaks in
its evaluator at each level of a user function's recursion, and examines expression trees
through their pointers (`FN%BODY%KID%OP`).

### On gfortran and on VMS

**gfortran.** A Fortran 90 program that keeps to the standard and names its kinds by what it
needs ([Writing for any processor](#writing-for-any-processor)) compiles under gfortran too,
`-std=f95`, and prints the same lines but where the standard leaves a choice to the processor.
Every program of `testdata/fortran90` but those unque to govax (those calling VMS, or testing what only
govax chooses) was built so, and so was fcalc, with only `FCPLATFORM.F90` changed (its twin for
gfortran, which has no LIB$GET_FOREIGN, is `internal/fcalc/src/gfortran/fcplatform.f90`): every
line of every script and every file it writes is the same, built plainly, optimized, and with
every run-time check gfortran has and its traps on.

**VMS.** A Fortran 90 program goes to a real VMS as a FORTRAN-77 one does
([section 11](#11-a-large-program-and-a-real-vms)): take its `.MAR` files and FTNRTL's
sources, and build FTNRTL and the program with VMS's MACRO and LINK. No Fortran 90 compiler is
needed there, and none existed for the VAX; module files stay behind, since they matter only to
the compiler. VMS 7.1 did this for every program of `testdata/fortran90`, compiled with and
without the optimizer and `/RECURSIVE`, and for fcalc in four builds, under VMS's own LIBRTL,
MTHRTL, and RMS: every program built with no message, and every run printed what govax's prints,
fcalc's eleven scripts and the files they wrote among them. fcalc was the first program to run
all of FTNRTL's Fortran 90 code (ALLOCATE, pointers, nonadvancing and namelist I/O, the new
intrinsics) on a real VAX. `testdata/f90r/README.md` has the procedure.

### What Fortran 90 isn't here

What Fortran 90 has that the compiler doesn't compile draws `%FORT-E-NOTIMPL` where it stands,
naming what it is:

```text
%FORT-E-NOTIMPL, a CHARACTER pointer whose length isn't constant is not implemented yet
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

Without `/CHECK=POINTERS` ([section 3](#3-the-fortran-command)) a disassociated pointer's
target is at address 0, and using it is an access violation. Fortran 95's additions are all
there ([Fortran 95](#fortran-95)); what later standards added is not, among it procedure
pointers, bounds remapping (`P(1:N) => A`), and IMPURE (`%FORT-E-UNRECPREFIX`).
