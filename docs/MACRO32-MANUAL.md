# govax MACRO-32 User's Manual

This is the user's manual for MACRO-32 on govax. It describes the MACRO
command, the VAX MACRO language that the command assembles (statements,
expressions, addressing modes, directives, and macros), macro libraries
and the system macros, and how to link, run, and debug the programs that
you build. It is a companion to the [govax User's
Manual](USERS-GUIDE.md), which describes the rest of the system (DCL,
files and volumes, RUN, and the debugger's full command set), and to the
[govax FORTRAN User's Manual](FORTRAN-MANUAL.md) and the [govax PL/I
User's Manual](PLI-MANUAL.md), whose compilers write MACRO-32.

The govax `MACRO` command is a MACRO-32 assembler that behaves as VAX
MACRO does. It accepts the same source language and directives,
provides the same macro facility, writes the same object modules (byte
for byte), and produces the same listing layout. Its objects link on
VMS, and VMS's objects link on govax.

If MACRO-32 is new to you, read sections 1 and 3 first, and then the
example programs in section 8. If you already know the language, the
command reference (section 2), the directive tables (section 4), and the
differences from VAX MACRO (section 14) are the parts you need.

The examples in this manual were run on govax, and the output shown is
the output govax printed. Some output is shortened; `...` marks the
places. Dates, times, and version numbers will differ on your system.

## Contents

1. [A first program](#1-a-first-program)
2. [The MACRO command](#2-the-macro-command)
3. [The source language](#3-the-source-language)
4. [Directives](#4-directives)
5. [Macros and repeat blocks](#5-macros-and-repeat-blocks)
6. [Macro libraries](#6-macro-libraries)
7. [System macros](#7-system-macros)
8. [Programs by example](#8-programs-by-example)
9. [The listing](#9-the-listing)
10. [Linking](#10-linking)
11. [The librarian](#11-the-librarian)
12. [Running and debugging](#12-running-and-debugging)
13. [Mixing in other languages](#13-mixing-in-other-languages)
14. [Differences from VAX MACRO](#14-differences-from-vax-macro)

---

## 1. A first program

The following program, `HELLO.MAR`, writes a line to the terminal:

```asm
        .TITLE  HELLO   Hello, world
        .IDENT  /V1.0/

        .PSECT  DATA, WRT, NOEXE, LONG
MSG:    .ASCID  /Hello, world!/

        .PSECT  CODE, NOWRT, EXE, LONG
        .ENTRY  HELLO, ^M<>
        PUSHAQ  MSG
        CALLS   #1, G^LIB$PUT_OUTPUT
        RET

        .END    HELLO
```

Three commands build and run it. `MACRO` assembles the source into an
object module (`HELLO.OBJ`), `LINK` makes the object module into an
executable image (`HELLO.EXE`), and `RUN` runs the image:

```text
$ MACRO HELLO
$ LINK HELLO
$ RUN HELLO
Hello, world!
```

From the host's shell, the `govax` subcommands do the same with host
files:

```text
$ govax macro ./hello.mar && govax link ./hello.obj && govax run ./hello.exe
Hello, world!
```

### The program, line by line

- `.TITLE` names the module (`HELLO`) and supplies the title of the
  listing. `.IDENT` supplies the module's version, which appears in the
  linker map and in `ANALYZE` output.
- `.PSECT` begins a *program section*. The linker collects sections
  that have the same name from all of the modules in a link. The
  attributes describe the section: `WRT` (writable) and `NOEXE` for
  data, and `NOWRT` and `EXE` for code. `LONG` aligns the section on a
  longword boundary. Keeping code and data in separate sections lets
  the linker make the code read-only.
- `.ASCID` stores a string preceded by a *string descriptor*, the
  8-byte structure (length, type, class, address) that VMS routines
  accept for a string argument. `MSG` is the address of the descriptor.
- `.ENTRY HELLO, ^M<>` defines a procedure entry point. The first word
  of the procedure is the *entry mask*, which lists the registers (R2
  through R11) that the procedure uses. `CALLS` saves these registers
  and `RET` restores them. `^M<>` saves none. (R0 and R1 are scratch
  registers and are never saved.)
- `PUSHAQ MSG` pushes the address of the descriptor, which is the one
  argument to the routine.
- `CALLS #1, G^LIB$PUT_OUTPUT` calls the run-time library routine with
  one argument from the stack. `G^` (general addressing) lets the
  linker direct the call into a shareable image, which in this case is
  LIBRTL.
- `RET` returns. The status of the routine is in R0. `LIB$PUT_OUTPUT`
  left `SS$_NORMAL` (1) there, so the image exits with a success
  status.
- `.END HELLO` ends the source and names the *transfer address*, which
  is where the image starts executing.

### The VAX calling standard

Every program in this manual uses the VAX calling standard, so it is
worth reviewing:

- A caller pushes the arguments in reverse order and then executes
  `CALLS #n, routine`. (`CALLG arglist, routine` passes a prebuilt
  argument list instead.)
- In the called routine, `AP` (the argument pointer) points to the
  argument list. `(AP)` holds the argument count, `4(AP)` is the first
  argument, and `8(AP)` is the second.
- `FP` (the frame pointer) points to the call frame that `CALLS`
  built. `(FP)` is the routine's condition handler slot.
- A routine returns a value or a status in R0 (in R0 and R1 for a
  64-bit value). A status indicates success when its low bit is set, so
  the usual test is `BLBC R0, error` ("branch on low bit clear").
- Strings are passed by descriptor. Most other values are passed by
  reference (their address), and some are passed by value.

The routines a program calls are the VMS system services (`SYS$...`,
usually through the system macros of [section 7](#7-system-macros)) and
the run-time library routines (`LIB$...`, `STR$...`, `OTS$...`, and the
others that [Appendix B of the user's
manual](USERS-GUIDE.md#appendix-b-run-time-library-routines) lists).
They take their arguments and return their statuses exactly as they do
on VMS.

---

## 2. The MACRO command

```text
MACRO source[/UPDATE[=(file,...)]][{,|+}...][/HOST] [/OBJECT[=file] | /NOOBJECT]
      [/LIST[=file] | /NOLIST] [/LIBRARY=(mlb,...)] [/SHOW=(...) | /NOSHOW=(...)]
      [/CROSS_REFERENCE[=(...)]] [/DEBUG[=(...)] | /NODEBUG]
      [/ENABLE=(...)] [/DISABLE=(...)]
```

The default type of a source file is `.MAR`. A source file can be on a
mounted volume or on the host. govax decides which by the file name
rules described in [section 5 of the user's
manual](USERS-GUIDE.md#how-govax-decides-which-kind-a-name-is), and
`/HOST` after a file name makes it a host file. The object module and
the listing go to the same place as the source, unless `/OBJECT=` or
`/LIST=` names another.

Source files separated by commas are assembled separately, and each
produces its own object file and listing. An error in one file doesn't
prevent the next from being assembled, and the command completes with
the status of the last failure. Source files joined by `+` are
concatenated into a single input and produce one object file and one
listing, named after the first file. As with VMS MACRO:

- The listing numbers the lines of each file from 1, and each page
  heading names the file in which the page begins.
- The debugger records in the object module identify each file.
- An `.END` directive ends the assembly, so a file that follows it is
  not read.

Qualifiers that follow the MACRO verb apply to every source file.

| Qualifier | Meaning |
| --- | --- |
| `/OBJECT[=file]` | Write the object module (the default). It is named after the source file, with the type `.OBJ`. |
| `/NOOBJECT` | Check the source without writing an object module. |
| `/LIST[=file]` | Write a listing (`.LIS`) that contains the source with the generated code, the symbol table, the psect synopsis, and statistics ([section 9](#9-the-listing)). |
| `/SHOW=(...)`, `/NOSHOW=(...)` | Select listing options: `BINARY`, `CALLS`, `CONDITIONALS`, `DEFINITIONS`, `EXPANSIONS`. |
| `/CROSS_REFERENCE[=(...)]` | End the listing with a cross-reference of `SYMBOLS`, `MACROS`, `OPCODES`, `DIRECTIVES`, `REGISTERS`, or `ALL` (the default is symbols and macros). |
| `/DEBUG[=(...)]`, `/NODEBUG` | Select the information that the object module carries for the debugger: `TRACEBACK` (the default), `SYMBOLS`, `ALL` (the meaning of `/DEBUG` alone), or `NONE`. Use `/DEBUG` for source-line debugging. |
| `/ENABLE=(...)`, `/DISABLE=(...)` | Enable or disable assembler functions, as `.ENABLE` and `.DISABLE` do: `ABSOLUTE`, `DEBUG`, `GLOBAL`, `SUPPRESSION`, `TRACEBACK`, `TRUNCATION`, `VECTOR` ([section 4](#symbols-and-assembler-functions)). |
| `/LIBRARY` | Following a file in the list, identifies that file as a macro library (`.MLB`) to search before the system macro library: `MACRO PROG+MYMAC/LIBRARY`. This is the VMS form. With a value, `/LIBRARY=(...)` after the verb or after a file names the libraries to search. This form is unique to govax. |
| `/UPDATE[=(file,...)]` | Following a source file, applies the SLP edits in the update files to the source before assembling it, as `EDIT/SUM` would ([EDIT/SUM](USERS-GUIDE.md#editsum) in the user's manual). The source file itself is not changed. With no value, the update file has the name of the source file with the type `.UPD`. This qualifier is not allowed after the verb (`%DCL-W-IVQLOC`). |

As in VMS MACRO, `/LIST`, `/OBJECT`, and `/UPDATE` can follow a source
file and then apply to that file only. For example, `MACRO
A/LIST=A1,B/LIST=B1` produces two listings.

### Updating a source with /UPDATE

With `/UPDATE`, the listing shows the SUMSLP line numbers (`.1`, `.2`,
and so on for inserted lines). The first 16 columns of the binary field
show the audit trail of an inserted line, or `-n` on the first line
after n deleted lines, and the binary field is 20 columns wide. SUMSLP
warnings are listed before the lines they apply to and are counted as
warnings. If an update file can't be opened, MACRO displays
`%SUM-I-OPENIN` and the assembly continues. In the following example,
`HELLO.UPD` replaces line 3 of `HELLO.MAR` and marks it with the audit
trail `FIX1`:

```text
$ TYPE HELLO.UPD
-3,3,/FIX1/
MSG:    .ASCID  /Hello, VAX!/
/
$ MACRO HELLO/UPDATE/LIST
$ LINK HELLO
$ RUN HELLO
Hello, VAX!
$ TYPE HELLO.LIS
...
                                     0000     1         .TITLE  HELLO
                                 00000000     2         .PSECT  DATA, WRT, NOEXE, LONG
FIX1              00000008'010E0000' 0000    .1 MSG:    .ASCID  /Hello, VAX!/
                  2C 6F 6C 6C 65 48  0008
                     21 58 41 56 20  000E
-1                               00000000     4         .PSECT  CODE, NOWRT, EXE, LONG
                               0000  0000     5         .ENTRY  HELLO, ^M<>
...
```

### Errors and warnings

MACRO reports every error in the source, and names each undefined
symbol. As with VMS MACRO, each line with an error is displayed as the
listing shows it, followed by its messages. A `!` at the end of a
message stands under the column where the error was found. At the
terminal, the summary of the listing and the command line follow. When
the output goes to a file instead, as with `@PROC/OUTPUT=file`, they
follow only when there is no listing to hold them. `$STATUS` is `%X10000002`
after errors and `%X10000000` after warnings alone; the messages above
are the only ones displayed. The object module is still written, and
its end record indicates that the module contains errors. LINK rejects
such a module with `%LINK-E-ERRORS, compilation errors` and doesn't
create an image:

```text
$ MACRO LINES
                                 11  0002     4         BRB     FAR
%MACRO-E-BRDESTRANG, Branch destination out of range

There were 1 error, 0 warnings and 0 information messages, on lines:
    4 (1)

MACRO LINES
```

A source that ends without `.END` produces the warning
`%MACRO-W-MISSINGEND, Missing .END statement`, which follows the
location where the source ended. MACRO then supplies the `.END`.

MACRO also reports warnings, and the object module is written as it is
when there are no messages. Messages, warnings, and `.PRINT` lines are
displayed in source line order, as with VMS MACRO.

A register name used as a data item (`.LONG R1`, `.WORD R5`) is an
error, as in VMS MACRO:

- As the first item of a directive, it produces `DIRSYNX`. A zero is
  stored, and the directive ends.
- As a later item, it produces `DATALSTSYN`, and a zero is stored in
  its place.
- As an item of `.ADDRESS`, it produces `ADRLSTSYNX`, and nothing is
  stored.

A register name that follows an operator ends the item at that point
(`.LONG 4+R1` stores 4). The register is then treated as the next item
and produces the same messages.

### From the host: govax macro

`govax macro` runs the MACRO command on host files, for scripts and
makefiles. Its options mirror the qualifiers, and `govax macro --help`
lists them:

```text
govax macro [--object FILE | --no-object] [--list | --list-file FILE]
            [--show OPTS] [--no-show OPTS] [--cross-reference]
            [--cross-reference-kinds KINDS] [--enable FUNCS]
            [--disable FUNCS] [--debug OPTS | --no-debug]
            [--library MLB]... SOURCE...
```

For example, `govax macro --list --show expansions ./prog.mar` writes
`prog.obj` and a listing, `prog.lis`, that shows every line of each
macro expansion.

---

## 3. The source language

This section describes the VAX MACRO language as the govax assembler
accepts it. DIGITAL's *VAX MACRO and Instruction Set Reference Manual*
is the full definition, and govax follows it. Where govax differs,
[section 14](#14-differences-from-vax-macro) says so.

### Statements

A statement has four fields, each of them optional:

```text
label:  operator  operand, operand, ...   ; comment
```

- The **label** ends with a colon (two colons for a global label) and
  names the location where the statement's code or data begins.
- The **operator** is an instruction mnemonic (`MOVL`), a directive
  (`.LONG`), or the name of a macro.
- The **operands** are separated by commas. A directive or macro can
  also take operands separated by blanks.
- The **comment** begins with a semicolon and runs to the end of the
  line.

The fields are separated by blanks or tabs. By custom, labels begin in
column 1, operators in column 9, operands in column 17, and comments in
column 41, but the assembler doesn't require it. A line can hold a
label alone, a comment alone, or nothing.

A statement that ends with a hyphen (`-`), before any comment,
continues on the next line:

```asm
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, -
                P1=COUNT, P2=RESULT
```

Upper and lower case are the same everywhere except in the text of
strings: `movl`, `MOVL`, and `Movl` are one instruction, and `lower:`
defines the symbol `LOWER`.

A direct assignment statement gives a symbol a value instead of storing
anything:

```asm
COUNT = 10                              ; a local symbol
LIMIT == 100                            ; a global symbol, which the linker sees
```

### Symbols

A symbol is 1 to 31 characters long. It is made of the letters, the
digits, `$`, `_`, and `.`, and it doesn't begin with a digit. A longer
name produces `%MACRO-W-ILLSYMLEN` and is cut to 31 characters. Names
containing `$` are reserved by convention for DIGITAL's and VMS's own
symbols (`SS$_NORMAL`, `LIB$PUT_OUTPUT`), so a program's own symbols
usually don't use it.

There are three kinds of symbol:

- **Permanent symbols** are the instruction mnemonics, the directives,
  and the register names: `R0` through `R11`, `AP` (R12), `FP` (R13),
  `SP` (R14), and `PC` (R15).
- **User-defined symbols** are the labels and the symbols given values
  by direct assignment. A label's value is a location, which the linker
  relocates. An assigned symbol's value is whatever its expression
  gives. A symbol assigned with `=` can be assigned again later. A label
  can be defined only once. As in VAX MACRO, a second definition is
  `%MACRO-E-MULDEFLBL` on its own line and `%MACRO-E-SYMOUTPHAS,
  Symbol out of phase` on the first, and the label takes the second
  definition's value.
- **Macro names** are the names of the macros that the source defines
  or that the assembler finds in a library (section 5).

A symbol is **local** to the module unless it is made **global**:
defined with `::` or `==`, named by `.GLOBAL`, or defined by `.ENTRY`.
The linker sees only the global symbols. A symbol that the module uses
but doesn't define is an *external* reference, which the linker
resolves from another module, a library, or a shareable image. By
default (`.ENABLE GLOBAL`), every undefined symbol is taken to be
external. With `.DISABLE GLOBAL`, an undefined symbol is an error
unless `.EXTERNAL` names it.

### Local labels

A **local label** is a number from 1 to 65535 followed by `$`: `10$`,
`90$`. It can be used only within its *local label block*, so the same
labels can be used again in the next block. A block begins and ends
at:

- a user-defined label (`FACT:`, or an `.ENTRY` point),
- a `.PSECT` directive, and
- an `.ENABLE LOCAL_BLOCK` directive.

After `.ENABLE LOCAL_BLOCK`, a block is ended only by the next
`.ENABLE LOCAL_BLOCK`, or, once `.DISABLE LOCAL_BLOCK` is given, by a
user-defined label or a `.PSECT` again. `.SAVE_PSECT LOCAL_BLOCK` and
`.RESTORE_PSECT` let a macro store data in another psect without
ending the caller's block.

A local label that a block uses but never defines is
`%MACRO-E-UNDEFSYM`, reported on each line that uses the label. A label
that two lines use is two errors. The statement that ends the block is
still assembled, and the next block begins as usual. A local label
can't be an external reference.

Local labels from `30000$` to `65535$` are reserved for the labels that
the assembler creates for macros (see [Created local
labels](#created-local-labels)).

### The location counter

`.` (a period alone) is the *location counter*: the address within the
current psect at which the next byte will be stored. It can be used in
an expression, and assigned to move the location:

```asm
START = .                               ; the location here
        . = . + 16                      ; skip 16 bytes
LENGTH = . - START                      ; 16
```

### Numbers

Numbers are decimal by default. A radix operator selects another radix
for the number that follows it:

| Operator | Radix | Example | Value |
| --- | --- | --- | --- |
| `^D` | Decimal | `^D100` | 100 |
| `^X` | Hexadecimal | `^XFF` | 255 |
| `^O` | Octal | `^O17` | 15 |
| `^B` | Binary | `^B1010` | 10 |

A radix operator in front of an angle-bracketed expression applies to
every number in it: `^X<10+10>` is `^X20`. A number with a decimal
point or an exponent (`1.5`, `-2.0E3`) is a floating-point number. It
can be the operand of a floating-point data directive, or a literal
operand of a floating-point instruction (`MOVF #1.5, R0`).

Other unary operators give special values:

| Operator | Meaning | Example | Value |
| --- | --- | --- | --- |
| `^A` | ASCII: up to 4 characters between delimiters, the first in the low byte | `^A/AB/` | `^X4241` |
| `^M` | A register mask: `R0` to `R11`, and `IV` and `DV` (the integer and decimal overflow enables of an entry mask) | `^M<R2,R3>` | `^X0C` |
| `^C` | One's complement | `^C0` | `^XFFFFFFFF` |
| `+`, `-` | Plus and minus | `-1` | `^XFFFFFFFF` |

### Expressions

An expression combines numbers and symbols with operators:

| Operator | Meaning |
| --- | --- |
| `+`, `-`, `*`, `/` | Addition, subtraction, multiplication, and integer division. |
| `@` | Arithmetic shift: `A@B` shifts A left B bits, or right if B is negative. `1@4` is 16, and `-1@-1` is -1. |
| `&` | Logical AND. |
| `!` | Logical inclusive OR. |
| `\` | Logical exclusive OR. |

Binary operators are evaluated from left to right with no precedence,
so `1+2*3` is 9. Angle brackets group: write `1+<2*3>` to get 7.
Parentheses don't group in an expression; there they are
`%MACRO-E-ILLEXPR`, as in VAX MACRO, because parentheses belong to the
addressing modes.

An expression is evaluated to a 32-bit value. It is one of three kinds:

- **Absolute**: its value is known when the module is assembled (`3`,
  `COUNT*4`, or the difference between two labels in the same psect).
- **Relocatable**: its value is a location in a psect plus or minus a
  constant (`TABLE+8`). The linker supplies the final value.
- **External**: it uses a symbol that another module defines
  (`LIB$PUT_OUTPUT`, `SS$_NORMAL`). The linker supplies the value.

Some places need an absolute expression whose symbols are already
defined at that point: a repetition count, a conditional's argument, the
value passed with `\` to a macro. In other places, an expression can
refer forward to symbols that are defined later, or to external
symbols; the assembler leaves the value to the linker where it must.

### Addressing modes

An instruction's operands use the VAX addressing modes:

| Syntax | Mode |
| --- | --- |
| `R3` | Register |
| `(R3)` | Register deferred |
| `(R3)+`, `-(R3)`, `@(R3)+` | Autoincrement, autodecrement, autoincrement deferred |
| `#5`, `S^#5`, `I^#500` | Literal (short literal or immediate) |
| `8(R3)`, `@8(R3)`, `B^8(R3)` | Displacement, displacement deferred, displacement with an explicit size |
| `LABEL`, `@LABEL` | Relative (PC-relative), relative deferred |
| `@#^X200` | Absolute |
| `G^NAME` | General: relative or absolute, as the linker decides |
| `TABLE[R4]` | Indexed |

The assembler chooses the encoding:

- A literal `#n` from 0 to 63 is a *short literal*, stored in the
  operand's specifier byte. A larger value is an *immediate* operand,
  stored after the specifier in the size the instruction's operand
  needs. A floating-point literal that a short literal can represent
  (`#1.5`, `#0.5`, `#4.0`) is short too. `S^#` and `I^#` force one form
  or the other.
- A displacement (`8(R3)`) is stored in a byte, word, or longword, the
  smallest that holds it. `B^`, `W^`, and `L^` force a size.
- A relative operand (`LABEL`) refers to a location by its distance
  from the PC. If the label is already defined in the same psect, the
  assembler uses the smallest displacement that reaches it. Otherwise
  (a forward reference, another psect, or an external symbol) it uses a
  longword, or the size that `.DEFAULT DISPLACEMENT` sets.
- `G^` (general mode) leaves the choice between relative and absolute
  addressing to the linker. Use it for every reference to a symbol in a
  shareable image or in the system service vector: `CALLS #1,
  G^LIB$PUT_OUTPUT`.
- An indexed operand (`base[Rx]`) adds the index register, multiplied
  by the operand's size, to the base operand's address. The base is any
  mode except register, literal, and indexed.

A branch instruction's operand (`BRB 10$`, `BLBC R0, 90$`) is a branch
destination, stored as a byte or word displacement from the next
instruction. A destination too far for it is `%MACRO-E-BRDESTRANG`.
Use the word form (`BRW`) or a `JMP` to reach farther.

### Instructions

The assembler accepts the whole VAX instruction set: integer and
logical, the four floating-point formats (F, D, G, and H), packed
decimal, character string, bit field, queue, procedure call, and the
privileged instructions. A privileged instruction assembles, but
executing it in user mode raises a reserved instruction fault. The
vector instructions are not available
([section 14](#14-differences-from-vax-macro)).

---

## 4. Directives

A directive is an instruction to the assembler. Its name begins with a
period. This section groups the directives by purpose. The directives
for macros and repeat blocks are in [section 5](#5-macros-and-repeat-blocks),
and those for macro libraries in [section 6](#6-macro-libraries).

### Module identification

| Directive | Meaning |
| --- | --- |
| `.TITLE name [text]` | Names the module (up to 31 characters) and gives the listing's title (up to 40 characters of text). A module without `.TITLE` is named `.MAIN.`. |
| `.IDENT /string/` | The module's version, 1 to 31 characters between delimiters. The linker map and `ANALYZE/OBJECT` show it. |
| `.SUBTITLE text`, `.SBTTL text` | Names the part of the program that follows, for the page headings and the table of contents of the listing. |
| `.END [expression]` | Ends the source. The expression, in the module of the main program, is the *transfer address*, where the image starts. Lines after `.END` are not read. |

### Program sections

A program section, or *psect*, is a named part of the image. The
linker gathers each psect's contributions from every module into one
place, and the psect's attributes decide how it is gathered and what
the image's pages allow.

```text
.PSECT [name [,attribute ...] [,alignment]]
```

The first `.PSECT` for a name defines it, with the default attributes
changed by those listed. A later `.PSECT` with the same name continues
it, from where it left off. It can repeat the attributes, but not
change them. A module can define up to 254 psects.

| Attribute | Opposite | Meaning |
| --- | --- | --- |
| `CON` | `OVR` | Concatenated: the contributions of modules follow one another. `OVR` overlays them all at one address, as a FORTRAN common block is. |
| `REL` | `ABS` | Relocatable. An `ABS` psect only defines symbols and holds no code or data. |
| `LCL` | `GBL` | Local to its cluster. `GBL` psects with the same name share storage across clusters. |
| `NOSHR` | `SHR` | `SHR` can be shared among processes, in a shareable image. |
| `EXE` | `NOEXE` | Holds code. |
| `RD` | `NORD` | Readable. |
| `WRT` | `NOWRT` | Writable. Code is usually `NOWRT`, so that the linker can make it read-only. |
| `NOPIC` | `PIC` | `PIC` is position independent: it runs at any address, as a shareable image's code must. |
| `USR` | `LIB` | A user psect, or a library psect. |
| `NOVEC` | `VEC` | `VEC` holds a vector of privileged code, such as a user-written system service. |

The attributes in the first column are the defaults: a new psect is
`CON`, `REL`, `LCL`, `NOSHR`, `EXE`, `RD`, `WRT`, `NOPIC`, `USR`, and
`NOVEC`, with byte alignment. The alignment is `BYTE`, `WORD`, `LONG`,
`QUAD`, `PAGE` (512 bytes), or a number n for a boundary of 2^n bytes.

Code, data, or a label before the first `.PSECT` goes into the psect
`. BLANK .`, which has the default attributes. Symbols assigned before
that are absolute and are kept in `. ABS .`. A `.PSECT` with no name
continues `. BLANK .`.

| Directive | Meaning |
| --- | --- |
| `.SAVE_PSECT [LOCAL_BLOCK]`, `.SAVE` | Saves the current psect and location (and, with `LOCAL_BLOCK`, the local label block) on a stack of up to 31 entries. |
| `.RESTORE_PSECT`, `.RESTORE` | Returns to the psect and location that the last `.SAVE_PSECT` saved. |
| `.ALIGN alignment [,fill]` | Moves the location up to the alignment (a keyword or a power of two, no more than the psect's own alignment). With `fill`, the bytes skipped are set to it. |

### Data storage

| Directive | Stores |
| --- | --- |
| `.BYTE`, `.WORD`, `.LONG` | Each expression in a list, as a byte, word, or longword. A value too large for a byte or word is truncated, with the warning `%MACRO-W-DATATRUNC`. |
| `.SIGNED_BYTE`, `.SIGNED_WORD` | Each value as a signed byte or word, from -128 to 127 or -32768 to 32767. |
| `.QUAD`, `.OCTA` | 64-bit and 128-bit integers. |
| `.ADDRESS` | Each address in a list as a longword. The linker relocates it, even in a shareable image (see [Shareable images](#shareable-images)). |
| `.ASCII` | The text, with nothing added. |
| `.ASCIZ` | The text, followed by a zero byte. |
| `.ASCIC` | A count byte, followed by the text (a *counted string*, at most 255 characters). |
| `.ASCID` | A string descriptor, followed by the text. The descriptor's address field points at the text. |
| `.F_FLOATING`, `.FLOAT` | Each value in F_floating format. |
| `.D_FLOATING`, `.DOUBLE` | Each value in D_floating format. |
| `.G_FLOATING`, `.H_FLOATING` | Each value in G_floating or H_floating format. |
| `.PACKED decimal-string [,symbol]` | A packed decimal number of up to 31 digits with an optional sign. The symbol, if given, is set to the number of digits, which is the length operand that the decimal instructions take. |
| `.BLKB n`, `.BLKW n`, `.BLKL n`, `.BLKQ n`, `.BLKO n` | Reserves n bytes, words, longwords, quadwords, or octawords, without storing anything. |
| `.BLKA n`, `.BLKF n`, `.BLKD n`, `.BLKG n`, `.BLKH n` | Reserves n addresses or floating-point values of each format. |

A string directive takes its text between two identical delimiters,
any printing character that isn't in the text: `/Hello/`, `"x"`. Byte
values in angle brackets can come before, after, and between the
strings:

```asm
CRLF:   .ASCII  /Line one/<13><10>/Line two/
```

### Symbols and assembler functions

| Directive | Meaning |
| --- | --- |
| `.GLOBAL sym, ...` (`.GLOBL`) | Makes each symbol global: one the module defines is visible to the linker, and one it doesn't define is an external reference. |
| `.EXTERNAL sym, ...` (`.EXTRN`) | Declares each symbol to be defined in another module. Needed only with `.DISABLE GLOBAL`. |
| `.WEAK sym, ...` | Makes each symbol a weak reference or definition. A weak reference that no module resolves is 0, without a warning. |
| `.DEFAULT DISPLACEMENT, BYTE\|WORD\|LONG` | The displacement size of a relative operand whose target isn't already defined in the same psect. `LONG` unless changed. |
| `.ENABLE func, ...` (`.ENABL`), `.DISABLE func, ...` (`.DSABL`) | Turns assembler functions on and off. |

The functions that `.ENABLE` and `.DISABLE` control, with their short
forms, are:

| Function | Default | When enabled |
| --- | --- | --- |
| `ABSOLUTE` (`AMA`) | Off | Relative operands are assembled as absolute ones. |
| `DEBUG` (`DBG`) | Off | The object module carries the debugger's records: the symbols and the line number table. `MACRO/DEBUG` turns it on. |
| `GLOBAL` (`GBL`) | On | An undefined symbol is an external reference. When disabled, it is an error. |
| `LOCAL_BLOCK` (`LSB`) | | Starts a local label block that labels and `.PSECT` don't end (see [Local labels](#local-labels)). |
| `SUPPRESSION` (`SUP`) | Off | Symbols that are defined but never used are left out of the listing's symbol table. |
| `TRACEBACK` (`TBK`) | On | The object module carries the traceback records: module and routine names and line numbers. |
| `TRUNCATION` (`FPT`) | Off | Not supported; see [section 14](#14-differences-from-vax-macro). |
| `VECTOR` | Off | Not supported; see [section 14](#14-differences-from-vax-macro). |

### Procedures and transfer vectors

| Directive | Meaning |
| --- | --- |
| `.ENTRY name, mask` | Defines a global procedure entry point and stores the entry mask, a word that lists the registers that `CALLS` and `CALLG` save (`^M<R2,R3>`). The mask can't name R0, R1, AP, or FP. `IV` and `DV` in the mask enable integer and decimal overflow traps for the procedure. |
| `.MASK symbol [,expression]` | Reserves a word for the entry mask of a procedure named by symbol, which the linker fills in from that `.ENTRY` point, ORed with the expression. Used in a shareable image's transfer vector. |
| `.TRANSFER symbol` | Marks the location as symbol's entry in a transfer vector, so that programs that link against the shareable image call the vector instead of the routine itself. Symbol becomes global. |

[Shareable images](#shareable-images) shows a transfer vector.

### Conditional assembly

A conditional block is assembled only when its condition is met:

```text
.IF condition argument[,argument]
        ...statements...
.ENDC
```

| Condition (long and short) | Met when |
| --- | --- |
| `EQUAL`, `EQ` | The expression is zero. |
| `NOT_EQUAL`, `NE` | The expression is not zero. |
| `GREATER`, `GT` | The expression is greater than zero. |
| `LESS_THAN`, `LT` | The expression is less than zero. |
| `GREATER_EQUAL`, `GE` | The expression is zero or greater. |
| `LESS_EQUAL`, `LE` | The expression is zero or less. |
| `DEFINED`, `DF` | The symbol is defined. |
| `NOT_DEFINED`, `NDF` | The symbol isn't defined. |
| `BLANK`, `B` | The macro argument is empty. |
| `NOT_BLANK`, `NB` | The macro argument isn't empty. |
| `IDENTICAL`, `IDN` | The two macro arguments are the same text. |
| `DIFFERENT`, `DIF` | The two macro arguments are different text. |

The expression must be absolute, with its symbols defined at that
point. The last four conditions are meant for macros, where an argument
in angle brackets is the text of a macro argument:

```asm
        .IF BLANK <SIZE>                ; the call left SIZE out
        .IF IDENTICAL <MODE>,<FAST>
```

Within a conditional block, the subconditional directives assemble
part of the block by the condition's result:

| Directive | Assembles the statements that follow it if |
| --- | --- |
| `.IF_FALSE` (`.IFF`) | The condition was not met. |
| `.IF_TRUE` (`.IFT`) | The condition was met. |
| `.IF_TRUE_FALSE` (`.IFTF`) | Always. |

Conditional blocks can be nested. `.IIF` is a one-line conditional:

```asm
        .IIF DEFINED DEBUGGING, BPT     ; a breakpoint, in a debugging build
        .IIF LESS_EQUAL COUNT, .ERROR COUNT ; COUNT must be positive
```

### Messages

| Directive | Meaning |
| --- | --- |
| `.ERROR [expression] ; text` | Reports an error, `%MACRO-E-GENERR, Generated ERROR:` and the text of the comment. An expression that isn't zero is shown before the text, in decimal. The assembly counts it as an error. |
| `.WARN [expression] ; text` | Reports a warning, `%MACRO-W-GENWRN, Generated WARNING:` and the text, counted as a warning. |
| `.PRINT [expression] ; text` | Displays the expression's value and the text, without counting it as an error or a warning. |

These are mostly used in macros, to report a misused argument. With
`COUNT = 0`, the `.IIF` above produces:

```text
%MACRO-E-GENERR, Generated ERROR:  COUNT must be positive
```

With `N = 3`, `.PRINT N ; N is the count` displays `3  N is the
count`.

### Listing control

| Directive | Meaning |
| --- | --- |
| `.SHOW opts`, `.NOSHOW opts` (`.LIST opts`, `.NLIST opts`) | Turns listing options on and off: `BINARY` (`MEB`), `CALLS` (`MC`), `CONDITIONALS` (`CND`), `DEFINITIONS` (`MD`), `EXPANSIONS` (`ME`). |
| `.LIST`, `.NLIST` (and `.SHOW`, `.NOSHOW` without options) | Raises and lowers the listing level: below 0 nothing is listed, and above 0 every line is. |
| `.PAGE` | Starts a new page of the listing. |
| `.CROSS [sym, ...]`, `.NOCROSS [sym, ...]` | Turns the cross-reference on and off, for every symbol or for those named. |

[Section 9](#9-the-listing) describes the listing.

### Including a file

`.INCLUDE "file"` assembles the lines of another source file at that
point. The file's name is resolved as the source file's is, relative to
the source file's device and directory or host directory. `.INCLUDE` is
not part of VAX MACRO; on VMS, keep shared definitions in a macro
library instead (section 6).

---

## 5. Macros and repeat blocks

A *macro* is a named piece of source text with parameters. Where its
name appears as an operator, the assembler replaces the line with the
text, with the parameters replaced by the text that the line gives for
them, and assembles the result. Everything is text substitution: the
assembler doesn't care what an argument means until the expanded lines
are assembled. VMS's system macros (`$FAB`, `$QIOW_S`, `$EXIT_S`, ...)
are macros of exactly this kind ([section 7](#7-system-macros)).

### Defining and calling a macro

```text
.MACRO name [formal-argument, ...]
        ...the body...
.ENDM [name]
```

The formal arguments are names, separated by commas or blanks. The
body is every line up to the matching `.ENDM`. Nothing in it is
assembled when the macro is defined. A macro that has the name of an
instruction replaces the instruction.

```asm
; PRINT desc: writes the string that a descriptor describes.
        .MACRO  PRINT   DESC
        PUSHAQ  DESC
        CALLS   #1, G^LIB$PUT_OUTPUT
        .ENDM   PRINT

        PRINT   GREETING                ; PUSHAQ GREETING, CALLS ...
```

In the body, a formal argument's name is replaced wherever it appears
as a whole name, in either case, including in strings and comments. An
apostrophe (`'`) next to the name joins it to the text beside it and
disappears: with `TYPE` given as `L`, `MOV'TYPE` becomes `MOVL`.

Because names are replaced everywhere, choose formal argument names that
don't also appear in the body for another purpose. A macro whose formal
argument is `CTRSTR` and whose body calls `$FAO_S CTRSTR=CTRSTR` would
replace both names; call the argument `FMT` instead, and write
`$FAO_S CTRSTR=FMT`.

### Actual arguments

A call gives its *actual arguments* by position, by name (as *keyword
arguments*), or both:

```asm
        .MACRO  STORE   VALUE, WHERE=R0, SIZE=L
        MOV'SIZE        VALUE, WHERE
        .ENDM   STORE

        STORE   #5                      ; MOVL #5, R0
        STORE   #5, R3                  ; MOVL #5, R3
        STORE   #5, SIZE=W              ; MOVW #5, R0
        STORE   SIZE=B, VALUE=#1, WHERE=(R2) ; MOVB #1, (R2)
```

- Arguments are separated by commas, blanks, or tabs. Commas can leave
  an argument empty: `STORE ,R3` gives `VALUE` no text.
- `NAME=default` in the definition gives a formal argument a default,
  used when the call leaves the argument out or empty. Without a
  default, an omitted argument is empty.
- An argument that contains a comma, blank, or tab is enclosed in angle
  brackets, which are removed: `<A B C>` is the one argument `A B C`.
  Brackets can nest. `^` followed by any character uses that character
  as the delimiter instead: `^/A <B> C/` is `A <B> C`.
- `\symbol` passes the symbol's value, as decimal digits, instead of
  its name. With `N = 12`, `LABEL \N` passes `12`. The symbol must be
  absolute and already defined.

### Created local labels

A formal argument written `?NAME` is a *created local label*. When the
call doesn't give it, the assembler supplies a local label that no
other code uses (`30000$`, `30001$`, ...). A macro can then have labels
of its own, and be called many times in one local label block:

```asm
; CHECK: returns from the routine with R0 if R0 is a failure status.
        .MACRO  CHECK   ?OK
        BLBS    R0, OK
        RET
OK:
        .ENDM   CHECK
```

### Looking at the arguments

A macro can examine its arguments and choose, with conditional
assembly, what to generate:

| Directive or operator | Gives |
| --- | --- |
| `.NARG symbol` | Sets symbol to the number of positional arguments that the call gave, empty ones included and keyword ones not. |
| `.NCHR symbol, <string>` | Sets symbol to the number of characters in the string. |
| `.NTYPE symbol, operand` | Sets symbol to the operand's addressing mode, the specifier byte's mode (for `(R2)+`, `^X82`), or 0 for no operand. |
| `%LENGTH(string)` | The string's length: `%LENGTH(<ABCDE>)` is 5. |
| `%LOCATE(string1, string2)` | The position of string1 in string2, counting from 0, or string2's length if it isn't there: `%LOCATE(<D>,<ABCDEF>)` is 3. |
| `%EXTRACT(start, length, string)` | Part of the string: `%EXTRACT(2,3,<ABCDEF>)` is `CDE`. |

The string operators are replaced by their results in each expanded
line before the line is assembled, so a line can use a symbol that an
earlier line of the same expansion set.

### Ending and deleting macros

- `.MEXIT` ends the current expansion, as if its `.ENDM` had been
  reached. In a repeat block, it ends the repetitions too.
- `.MDELETE name, ...` deletes macro definitions, so that the memory
  they take is freed and a library's version can be loaded again.

A macro's body can define another macro. The inner definition takes
effect when the outer macro is called. An apostrophe that isn't next to
an argument name of the outer macro is left in place for the inner one.

### Repeat blocks

A *repeat block* is an unnamed macro that is expanded at once, a number
of times:

| Directive | Assembles its block |
| --- | --- |
| `.REPEAT count` (`.REPT`) ... `.ENDR` | count times (not at all if count is zero or less). The count must be absolute and defined. |
| `.IRP symbol, <list>` ... `.ENDR` | Once for each argument in the list, with symbol replaced by the argument. The list is read as a macro call's arguments are. |
| `.IRPC symbol, <string>` ... `.ENDR` | Once for each character of the string, with symbol replaced by the character. |

### A complete example

This program builds a table of squares and a list of names when it is
assembled, and prints them. It uses two macros, a keyword argument with
a default, `.REPEAT`, `.IRP`, `.IF`, and `.IIF`:

```asm
        .TITLE  SQUARES Macros, repeat blocks, and conditional assembly
        .IDENT  /V1.0/

COUNT = 5                               ; entries in the table of squares
HEADING = 1                             ; 1 to print a heading, 0 not to

        .IIF LESS_EQUAL COUNT, .ERROR COUNT ; COUNT must be positive

; PRINT desc: writes the string that a descriptor describes.
        .MACRO  PRINT   DESC
        PUSHAQ  DESC
        CALLS   #1, G^LIB$PUT_OUTPUT
        .ENDM   PRINT

; SHOW fmt, arg1, arg2: formats a line with $FAO and prints it.
; An argument left out is a zero.
        .MACRO  SHOW    FMT, ARG1=#0, ARG2=#0
        MOVL    #80, OUTDSC
        $FAO_S  CTRSTR=FMT, OUTLEN=OUTDSC, OUTBUF=OUTDSC, -
                P1=ARG1, P2=ARG2
        PRINT   OUTDSC
        .ENDM   SHOW

        .PSECT  DATA, WRT, NOEXE, LONG

; The table of squares, built by the assembler.
TABLE:
N = 1
        .REPEAT COUNT
        .LONG   N*N
N = N+1
        .ENDR

; Three counted strings, one for each name in the list.
NAMES:
        .IRP    PLANET, <Mercury, Venus, Earth>
        .ASCIC  /PLANET/
        .ENDR

HEAD:   .ASCID  /The assembler computed these squares:/
SQFMT:  .ASCID  /!2UL squared is !3UL/
NAMFMT: .ASCID  /Planet: !AC/
BUFFER: .BLKB   80
OUTDSC: .LONG   80
        .ADDRESS BUFFER

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  SQUARES, ^M<R2,R3>
        .IF NOT_EQUAL HEADING
        PRINT   HEAD
        .ENDC
        CLRL    R2                      ; the index into TABLE
10$:    ADDL3   #1, R2, R3              ; n is the index plus 1
        SHOW    SQFMT, ARG1=R3, ARG2=TABLE[R2]
        AOBLSS  #COUNT, R2, 10$
        MOVAB   NAMES, R2               ; the first counted string
        .REPEAT 3
        SHOW    NAMFMT, R2              ; ARG2 is left out
        MOVZBL  (R2)+, R3               ; step past the count
        ADDL2   R3, R2                  ; and the text
        .ENDR
        MOVL    #1, R0
        RET

        .END    SQUARES
```

```text
$ govax macro ./squares.mar && govax link ./squares.obj && govax run ./squares.exe
The assembler computed these squares:
 1 squared is   1
 2 squared is   4
 3 squared is   9
 4 squared is  16
 5 squared is  25
Planet: Mercury
Planet: Venus
Planet: Earth
```

Points to notice:

- `SHOW` names its first argument `FMT`, not `CTRSTR`, so that the
  keyword `CTRSTR=` of the `$FAO_S` call in its body is left alone.
- `N` is assigned with `=` and changed on each repetition, so each
  `.LONG N*N` stores the next square.
- `.IRP` replaces `PLANET` inside the string delimiters too, since an
  argument is replaced wherever its name appears.
- The `.REPEAT 3` in the code psect writes the same three instructions
  three times. A loop would be smaller, but the repeat block shows that
  macro calls can appear inside repeat blocks.

A listing shows each macro call. With `/SHOW=EXPANSIONS`, it also
shows the lines that each call generated (only the start of `SHOW`'s
expansion appears here; `$FAO_S` expands further):

```text
$ govax macro --list --show expansions ./squares.mar
...
                                     0015    55         SHOW    SQFMT, ARG1=R3, ARG2=TABLE[R2]
     000000D4'EF   00000050 8F   D0  0015               MOVL    #80, OUTDSC
                                     0020               $FAO_S  CTRSTR=SQFMT, OUTLEN=OUTDSC, OUTBUF=OUTDSC, -
                                     0020                       P1=R3, P2=TABLE[R2]
...
```

---

## 6. Macro libraries

A *macro library* (`.MLB`) holds macros that many programs share. Each
macro is a module of the library, keyed by the macro's name. When the
source uses a name that is neither an instruction, a directive, nor a
macro it has defined, MACRO looks for the name in its libraries, in
this order:

1. The libraries named by `.LIBRARY` directives, the last named first.
2. The libraries named on the command line (`PROG+MYMAC/LIBRARY`, or
   `/LIBRARY=(...)`), the last named first.
3. The system macro library, STARLET ([section 7](#7-system-macros)).

The first library that has the macro supplies its definition, which
then stays defined for the rest of the assembly.

| Directive | Meaning |
| --- | --- |
| `.LIBRARY /file/` | Adds a macro library to the search. The name is resolved relative to the source file, with the default type `.MLB`. |
| `.MCALL name, ...` | Defines each macro from the libraries at once, even one that is already defined or that has the name of an instruction. A name that no library has is an error. `.MCALL` is not needed for the libraries' macros to be found. |

### Building a macro library

A macro library is built from source files that contain macro
definitions, with `LIBRARY/MACRO`. Each `.MACRO` ... `.ENDM` in an input
file becomes one module:

```text
$ LIBRARY/CREATE/MACRO MYMAC MYMAC.MAR          ! a new library
$ LIBRARY/REPLACE/MACRO MYMAC NEWMACS.MAR       ! add or change some macros
$ LIBRARY/LIST MYMAC.MLB                        ! the macros it holds
$ LIBRARY/EXTRACT=PRINT/OUTPUT=SYS$OUTPUT MYMAC.MLB  ! display one
$ LIBRARY/DELETE=CHECK MYMAC.MLB                ! remove one
```

By default, the librarian removes comments and trailing blanks from the
macros it stores. `/NOSQUEEZE` keeps them. (A comment that ends with a
second semicolon survives the squeeze; the system macros use this to
keep the text of `.ERROR` messages.) [Section 11](#11-the-librarian)
describes the LIBRARY command in full. From the host, `govax library
--create --macro mymac.mlb mymac.mar` does the same as the first
command above.

`MACRO` doesn't wait for another process that is changing a macro
library. It reads the library either as it was before the change or as
it is after it, never partly changed.

### Example: terminal input, dynamic strings, and your own macros

This example reads a line with `LIB$GET_INPUT` into a *dynamic string*
(a class D descriptor, whose memory the run-time library manages). It
also uses two macros from a user-written macro library.

The macros are defined in `MYMAC.MAR`:

```asm
; MYMAC.MAR -- macros for MYMAC.MLB

; PRINT desc: writes the string a descriptor describes to SYS$OUTPUT.
        .MACRO  PRINT   DESC
        PUSHAQ  DESC
        CALLS   #1, G^LIB$PUT_OUTPUT
        .ENDM   PRINT

; CHECK: returns from the routine with R0 if R0 is a failure status.
        .MACRO  CHECK   ?OK
        BLBS    R0, OK
        RET
OK:
        .ENDM   CHECK
```

`?OK` makes `OK` a *created local label*. Each use of `CHECK` receives
a unique label (`30000$`, `30001$`, ...), so the macro can be used many
times within one routine.

The program is `GREET.MAR`:

```asm
        .TITLE  GREET   Ask for a name, and greet it
        .LIBRARY /MYMAC/                ; search MYMAC.MLB for macros

        $DSCDEF                         ; the descriptor codes, DSC$K_

        .PSECT  DATA, WRT, NOEXE, LONG
PROMPT: .ASCID  /What is your name? /
NAME:   .WORD   0                       ; a dynamic string descriptor:
        .BYTE   DSC$K_DTYPE_T           ;   text,
        .BYTE   DSC$K_CLASS_D           ;   dynamic, so LIB$GET_INPUT
        .LONG   0                       ;   gets the memory for it
CTRSTR: .ASCID  /Hello, !AS!!/
BUFFER: .BLKB   100
OUTDSC: .LONG   100
        .ADDRESS BUFFER

        .PSECT  CODE, NOWRT, EXE, LONG
        .ENTRY  GREET, ^M<>
        PUSHAQ  PROMPT                  ; LIB$GET_INPUT(NAME, PROMPT)
        PUSHAQ  NAME
        CALLS   #2, G^LIB$GET_INPUT
        CHECK                           ; RMS$_EOF if Ctrl/Z was typed
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, P1=#NAME
        CHECK
        PRINT   OUTDSC
        RET
        .END    GREET
```

Build the macro library first, and then the program:

```text
$ LIBRARY/CREATE/MACRO MYMAC MYMAC
$ LIBRARY/LIST MYMAC.MLB
Directory of MACRO library DUA1:[DEMO]MYMAC.MLB;1 on 20-OCT-2026 10:09:28
Creation date:  20-OCT-2026 10:09:28      Creator:  GOVAX Librarian V1.3-1779
...
CHECK
PRINT
$ MACRO GREET
$ LINK GREET
$ RUN GREET
What is your name? Ada Lovelace
Hello, Ada Lovelace!
```

Instead of using `.LIBRARY` in the source, you can name the library on
the command line. The VMS form is `MACRO GREET+MYMAC/LIBRARY`, and the
form unique to govax is `MACRO GREET/LIBRARY=MYMAC`. For a macro that
you use in only one program, define it in the source with `.MACRO` ...
`.ENDM`.

`$DSCDEF` comes from the system macro library (see [System
macros](#7-system-macros)). It defines the descriptor names of the
OpenVMS Calling Standard, such as `DSC$K_DTYPE_T` (14) and
`DSC$K_CLASS_D` (2).

---

## 7. System macros

The system macro library, STARLET, is searched last for every macro
that the source doesn't define (section 6). The STARLET library
supplied with govax was written for govax from DIGITAL's manuals and
checked against the output of VAX MACRO. Its macros generate the same
code that the VAX MACRO versions generate. It contains the following:

- **RMS**: `$FAB`, `$RAB`, `$NAM`, the XABs (`$XABALL`, `$XABDAT`,
  `$XABFHC`, `$XABITM`, `$XABKEY`, `$XABPRO`, `$XABRDT`, `$XABSUM`,
  `$XABTRM`), their `_STORE` forms, and the services `$OPEN`, `$CREATE`,
  `$CLOSE`, `$CONNECT`, `$DISCONNECT`, `$GET`, `$PUT`, `$FIND`,
  `$UPDATE`, `$DELETE`, `$TRUNCATE`, `$FLUSH`, `$FREE`, `$RELEASE`,
  `$REWIND`, `$READ`, `$WRITE`, `$SPACE`, `$WAIT`, `$PARSE`, `$SEARCH`,
  `$DISPLAY`, `$ERASE`, `$RENAME`, `$REMOVE`, `$ENTER`, `$EXTEND`,
  `$NXTVOL`.
- **System services**, in the `_S` form (arguments on the stack) and,
  for most services, in the plain form (an inline argument list) and
  the `_G` form (`CALLG`): `$ASSIGN_S`, `$DASSGN_S`, `$QIO_S`,
  `$QIOW_S`, `$EXIT_S`, `$HIBER_S`, `$FAO`, `$FAOL`, `$GETMSG`,
  `$PUTMSG`, `$ASCTIM`, `$BINTIM`, `$NUMTIM`, `$GETTIM`, `$SETIMR`,
  `$CANTIM`, `$SCHDWK`, `$WAKE`, `$SETEF`, `$CLREF`, `$READEF`,
  `$WAITFR`, `$WFLOR`, `$WFLAND`, `$ASCEFC`, `$DACEFC`, `$DLCEFC`,
  `$DCLAST`, `$SETAST`, `$DCLEXH`, `$CANEXH`, `$CREPRC`, `$DELPRC`,
  `$SUSPND`, `$RESUME`, `$FORCEX`, `$SETPRI`, `$SETPRN`, `$SETPRV`,
  `$GETJPI(W)`, `$GETSYI(W)`, `$GETDVI(W)`, `$CREMBX`, `$DELMBX`,
  `$ALLOC`, `$DALLOC`, `$CANCEL`, `$BRKTHRU(W)`, `$SNDOPR`, `$CRELNM`,
  `$DELLNM`, `$TRNLNM`, `$CRELNT`, `$CRELOG`, `$DELLOG`, `$TRNLOG`,
  `$EXPREG`, `$CRETVA`, `$DELTVA`, `$CNTREG`, `$ADJSTK`, `$ADJWSL`,
  `$SETPRT`, `$LCKPAG`, `$ULKPAG`, `$LKWSET`, `$ULWSET`, `$PURGWS`,
  `$CRMPSC`, `$MGBLSC`, `$DGBLSC`, `$UPDSEC(W)`, `$ENQ(W)`, `$DEQ`,
  `$GETLKI(W)`, `$CMKRNL`, `$CMEXEC`, `$SETEXV`, `$UNWIND`, `$SYNCH`,
  `$SETRWM`, `$ASCTOID`, `$IDTOASC`, `$CANWAK`, `$DCLCMH`, `$SETSFM`,
  `$SNDJBC(W)`, `$GETQUI(W)`, `$CREATE_UID`, `$MOUNT`, and `$DISMOU`.
- **Definitions**: `$ACCDEF`, `$ATRDEF`, `$BRKDEF`, `$CLIDEF`, `$DCDEF`,
  `$DEVDEF`, `$DMTDEF` (`$DISMOU`'s flags), `$DSCDEF`, `$DVIDEF`,
  `$FABDEF`, `$FIBDEF`, `$FORDEF`, `$IODEF`, `$JPIDEF`, `$JSONDEF` (the
  type codes and conditions of the JSON library, which [The JSON
  library](JSON-LIBRARY.md) describes), `$LCKDEF`,
  `$LIBDEF`, `$LKIDEF`, `$LNMDEF`, `$MNTDEF` (`$MOUNT`'s item codes and
  flags), `$MSGDEF`, `$NAMDEF`, `$PQLDEF`, `$PRCDEF`, `$PRTDEF`, `$PRVDEF`,
  `$PSLDEF`, `$RABDEF`, `$RMSDEF`, `$SECDEF`, `$SSDEF`, `$SYIDEF`,
  `$TRMDEF` (an item-list terminal read's items, modifiers, and
  character classes), `$MTDEF` (the magnetic tape driver's
  characteristics: the DEVDEPEND bits, densities, and formats), `$TTDEF`, `$QUIDEF`, `$SJCDEF`, `$JBCMSGDEF`, and
  the XAB definitions.

A system service macro's three forms differ in how they pass the
arguments:

```asm
        .PSECT  DATA, WRT, NOEXE, QUAD
NOW:    .BLKQ   1                       ; the time, as a quadword
GETARGS:
        $GETTIM TIMADR=NOW              ; plain: builds an argument list here

        .PSECT  CODE, NOWRT, EXE, LONG
        ...
        $GETTIM_S TIMADR=NOW            ; _S: pushes the arguments and CALLS
        $GETTIM_G GETARGS               ; _G: CALLG with the list
```

Each takes the service's arguments as keyword arguments, named as in
the *System Services Reference Manual*, and leaves the service's status
in R0. A few services, `$EXIT` among them, have only the `_S` form.
`$MOUNT` and `$DISMOU` are in shareable images, as on VMS
(`SYS$SHARE:MOUNTSHR.EXE` and `DISMNTSHR.EXE`), which LINK finds by
itself, so a program calls them as it calls any other service (the
[User's Guide](USERS-GUIDE.md#mounting-a-volume-from-a-program) has an
example).

If you have the VMS system macro library, govax can use it instead
(see [Using the VMS libraries](#using-the-vms-libraries)), and every VMS
system macro is then available.

### Symbols the linker supplies

The linker also knows symbols such as `SS$_NORMAL`, `RMS$_EOF`,
`IO$_WRITEVBLK`, and the FAB and RAB field offsets from the internal
symbol tables in govax. A module can refer to these symbols without
defining them, and the linker supplies their values, as VMS LINK does
from its system object library. (`$SSDEF`, `$RABDEF`, and the other
definition macros are also available if you prefer to define such
symbols in the module itself, where `.IF` and the other directives that
need defined values can use them.)

### Rebuilding the macro library

With a system volume, the macro library is
`SYS$LIBRARY:STARLET.MLB`, and its source is in `SYS$SOURCES`. To add
or change a macro, edit `SYS$SOURCES:STARLET.MAR` and rebuild the
library:

```text
$ @SYS$SOURCES:BUILDSTARLET
STARLET.MLB built and installed in SYS$LIBRARY
```

The next `MACRO` command uses the new version. A library built from
unchanged sources is identical, byte for byte, to the one that govax
supplies, except for its date. To return to the supplied version,
delete the versions that you created. See [Rebuilding FTNRTL, PLIGRTL,
and the macro
library](USERS-GUIDE.md#rebuilding-ftnrtl-pligrtl-and-the-macro-library)
in the user's manual.

### Using the VMS libraries

If you have a VAX/VMS system or distribution, you can use its library
files to make `MACRO` and `LINK` behave exactly as they do on VMS. Put
the files in a host directory and set `vax.library` to that directory,
or keep them on a volume and define `SYS$LIBRARY` and `SYS$SHARE` to
point to them:

| File | Used by | Without it |
| --- | --- | --- |
| The system macro library (the STARLET `.MLB` file) | `MACRO`, for every system macro | The STARLET library supplied with govax (described above) |
| The system object library, `STARLET.OLB` | `LINK`, for the modules of the system library | The govax tables of its symbols. Routines that the library holds as code (`BAS$`, ...) are not available. |
| `IMAGELIB.OLB` | `LINK`, to determine which shareable image defines each routine | The govax tables of the LIBRTL routines |
| `LIBRTL.EXE` and other shareable images | `LINK`, for routine offsets | The govax tables |

These files are copyrighted and are not part of govax. The project's
README lists them.

With a system volume, `SYS$LIBRARY` points to the govax macro library
on that volume, and `MACRO` finds it before it looks in the
`vax.library` directory. (The system volume has no `STARLET.OLB`,
`IMAGELIB.OLB`, or VMS shareable images, so `LINK` still finds those in
the `vax.library` directory.) To make `MACRO` use the VMS macro
library, either keep the library on a volume and put its directory
first in `SYS$LIBRARY`, in `SYS$MANAGER:SYSTARTUP_VMS.COM`:

```text
$ DEFINE/SYSTEM/EXECUTIVE_MODE SYS$LIBRARY DUA1:[VMS],SYS$SYSDEVICE:[SYSTEM.SYSLIB]
```

or start govax with `--system-file none`.

---

## 8. Programs by example

The programs in this section show the techniques that most MACRO
programs need: loops and recursion, formatting text, reading files
with RMS, reading and writing a tape with `$QIO` and with RMS, and
handling conditions. Each is complete and can be built
with `MACRO`, `LINK`, and `RUN`.

### Loops, recursion, and $FAO

This program prints a table of factorials. It demonstrates a loop with
local labels, a recursive procedure that takes an argument, and the
`$FAO_S` system service macro, which formats text in much the same way
that `printf` does.

```asm
        .TITLE  FACT    Print a table of factorials
        .IDENT  /V1.0/

; Prints N! for N = 1 to 10, formatting each line with $FAO.

        .PSECT  DATA, WRT, NOEXE, LONG
CTRSTR: .ASCID  /!2UL!! = !UL/          ; $FAO control string ("!!" is a "!")
BUFFER: .BLKB   80                      ; where $FAO formats a line
OUTDSC: .LONG   80                      ; descriptor of BUFFER
        .ADDRESS BUFFER
COUNT:  .LONG   0                       ; N
RESULT: .LONG   0                       ; N!

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  FACT, ^M<R2>
        MOVL    #1, R2                  ; N = 1
10$:    MOVL    R2, COUNT
        PUSHL   R2                      ; FACTORIAL(N)
        CALLS   #1, FACTORIAL
        MOVL    R0, RESULT
        MOVL    #80, OUTDSC             ; reset the buffer's length
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, -
                P1=COUNT, P2=RESULT
        BLBC    R0, 90$
        PUSHAQ  OUTDSC
        CALLS   #1, G^LIB$PUT_OUTPUT
        AOBLEQ  #10, R2, 10$            ; next N, through 10
        MOVL    #1, R0                  ; SS$_NORMAL
90$:    RET

; FACTORIAL(n): returns n! in R0, by recursion.
        .ENTRY  FACTORIAL, ^M<>
        MOVL    4(AP), R0               ; n
        CMPL    R0, #1
        BLEQ    20$                     ; 0! = 1! = 1
        SUBL3   #1, R0, -(SP)           ; FACTORIAL(n-1)
        CALLS   #1, FACTORIAL
        MULL2   4(AP), R0               ; times n
        RET
20$:    MOVL    #1, R0
        RET

        .END    FACT
```

```text
$ govax macro ./fact.mar && govax link ./fact.obj && govax run ./fact.exe
 1! = 1
 2! = 2
 3! = 6
 4! = 24
 5! = 120
 6! = 720
 7! = 5040
 8! = 40320
 9! = 362880
10! = 3628800
```

Points to notice:

- **Local labels** such as `10$` and `90$` are defined only between two
  ordinary labels (here, within `FACT`), so each routine can reuse the
  same local label names.
- `FACT` uses R2, so its entry mask, `^M<R2>`, saves and restores that
  register. `FACTORIAL` uses only R0, which doesn't need to be saved.
- `SUBL3 #1, R0, -(SP)` computes `n-1` directly onto the stack, where
  it becomes the argument for the recursive call.
- `$FAO_S` is a system service macro. The `_S` form pushes its
  arguments on the stack and calls `SYS$FAO`. `P1`, `P2`, and so on are
  the arguments for the directives and are pushed as longwords:
  `P1=COUNT` pushes the contents of `COUNT`. `OUTLEN=OUTDSC` causes
  `$FAO` to write the formatted length into the length word of the
  descriptor itself, which is a common VMS idiom.
- `AOBLEQ` ("add one and branch if less than or equal") is the VAX loop
  instruction.
- If `$FAO` fails, the routine returns its status. The control string
  must be valid. An unknown directive returns `SS$_BADPARAM`, and the
  image would exit with `%SYSTEM-F-BADPARAM`.

[Section 12](#12-running-and-debugging) runs this program under the
debugger.

### Reading a file with RMS

Programs read and write files through RMS. A program fills in a *file
access block* (FAB) and a *record access block* (RAB) and calls the
RMS services. The `$FAB` and `$RAB` macros build the blocks, and
`$OPEN`, `$CONNECT`, `$GET`, and `$CLOSE` call the services. Remember
that RMS works only on volume files, so run this example on a mounted
volume.

```asm
        .TITLE  LINES   Number the lines of a file
        .IDENT  /V1.0/

; Reads the file LINES.DAT a record at a time with RMS, and writes
; each record to the terminal with its line number in front.

        .PSECT  DATA, WRT, NOEXE, LONG

INFAB:  $FAB    FNM=<LINES.DAT>, -      ; the file to read
                FAC=<GET>               ; read access only
INRAB:  $RAB    FAB=INFAB, -            ; the record stream on it
                UBF=RECORD, -           ; where $GET puts a record
                USZ=RECSIZ              ; and how big that buffer is

RECSIZ = 132
RECORD: .BLKB   RECSIZ
LINENO: .LONG   0
CTRSTR: .ASCID  /!4UL  !AF/             ; line number, then counted text
OUTBUF: .BLKB   160
OUTDSC: .LONG   160
        .ADDRESS OUTBUF

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  LINES, ^M<R2>
        $OPEN   FAB=INFAB               ; open the file
        BLBS    R0, 5$
        BRW     90$                     ; (too far for a BLBC)
5$:     $CONNECT RAB=INRAB              ; and connect a stream to it
        BLBS    R0, 10$
        BRW     90$

10$:    $GET    RAB=INRAB               ; the next record
        BLBS    R0, 20$
        BRW     80$                     ; RMS$_EOF at the end
20$:    INCL    LINENO
        MOVZWL  INRAB+RAB$W_RSZ, R2     ; its length
        MOVL    #160, OUTDSC
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, -
                P1=LINENO, P2=R2, P3=#RECORD
        PUSHAQ  OUTDSC
        CALLS   #1, G^LIB$PUT_OUTPUT
        BRB     10$

80$:    CMPL    R0, #RMS$_EOF           ; the end of the file is success
        BNEQ    90$
        $CLOSE  FAB=INFAB
        MOVL    #1, R0
90$:    RET

        .END    LINES
```

```text
$ SET DEFAULT DUA1:[DEMO]
$ COPY "lines.mar"/HOST *
$ COPY "lines.dat"/HOST *
$ MACRO LINES
$ LINK LINES
$ RUN LINES
   1  The VAX-11/780 was announced in October 1977.
   2  It was the first VAX.
   3  Its successors ran VMS for decades.
$ RENAME LINES.DAT GONE.DAT
$ RUN LINES
%RMS-E-FNF, file not found
$ SHOW SYMBOL $STATUS
  $STATUS == "%X00018292"
```

Notes:

- When an operation fails, the program returns the RMS status. The
  exit status of the image is therefore the RMS error, and DCL displays
  its message.
- `RAB$W_RSZ` (the length of the record that `$GET` read) and
  `RMS$_EOF` are supplied by the linker from the govax tables of VMS
  symbols, so you don't need to define them. (`$RABDEF` and the other
  definition macros are also available if you prefer to define such
  symbols in the module itself.)
- The RMS macros and `$FAO_S` expand to a considerable amount of code,
  so a branch with a byte displacement (`BLBC`, `BRB`) across them can
  be out of range. The assembler reports this (`BRDESTRANG`). Branch
  around the code with `BRW`, as this example does.
- `!AF` formats counted text. It takes a length (`P2`) and an address
  (`P3`).

### Reading and writing a tape

A program reads and writes a tape mounted with `/FOREIGN` a block at
a time, through the magnetic tape driver. Each `IO$_WRITELBLK` writes
one record at the position of the tape, and `IO$_WRITEOF` writes a tape
mark, which ends a file. Each `IO$_READLBLK` reads the next record, or
completes with `SS$_ENDOFFILE` when it meets a tape mark. The second
word of the I/O status block is the length of the record, and the
second longword is the DEVDEPEND characteristics of the drive.

```asm
        .TITLE  TAPES   Write records to a tape and read them back
        .IDENT  /V1.0/

; Writes three records and a tape mark at the start of the tape that
; TAPE$ names, rewinds it, and reads the records back until the tape
; mark, displaying the length of each.

        $IODEF                          ; the I/O function codes
        $SSDEF                          ; the system statuses

        .PSECT  DATA, WRT, NOEXE, LONG

TAPE:   .ASCID  /TAPE$/                 ; the drive, by MOUNT's logical name
CHAN:   .BLKW   1                       ; the channel $ASSIGN assigns
IOSB:   .BLKQ   1                       ; status, count, and DEVDEPEND
SIZES:  .LONG   80, 512, 2048           ; the lengths of the records
BUFFER: .BLKB   2048
CTRSTR: .ASCID  /Record of !UL bytes/
ENDSTR: .ASCID  /Tape mark, DEVDEPEND %X!XL/
OUTBUF: .BLKB   80
OUTDSC: .LONG   80
        .ADDRESS OUTBUF

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  TAPES, ^M<R2,R3>
        $ASSIGN_S DEVNAM=TAPE, CHAN=CHAN
        BLBS    R0, 5$
        BRW     90$
5$:     BSBW    REWIND

        CLRL    R2                      ; the index of the next size
10$:    $QIOW_S CHAN=CHAN, FUNC=#IO$_WRITELBLK, IOSB=IOSB, -
                P1=BUFFER, P2=SIZES[R2]
        BSBW    CHECK
        AOBLSS  #3, R2, 10$
        $QIOW_S CHAN=CHAN, FUNC=#IO$_WRITEOF, IOSB=IOSB
        BSBW    CHECK
        BSBW    REWIND

20$:    $QIOW_S CHAN=CHAN, FUNC=#IO$_READLBLK, IOSB=IOSB, -
                P1=BUFFER, P2=#2048
        BLBC    R0, 90$
        CMPW    IOSB, #SS$_ENDOFFILE    ; the tape mark ends the file
        BEQL    30$
        MOVZWL  IOSB, R0
        BLBC    R0, 90$
        MOVZWL  IOSB+2, R3              ; the length of the record
        MOVL    #80, OUTDSC
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, P1=R3
        BSBW    SHOW
        BRB     20$

30$:    MOVL    #80, OUTDSC
        $FAO_S  CTRSTR=ENDSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, -
                P1=IOSB+4
        BSBW    SHOW
        MOVL    #SS$_NORMAL, R0
90$:    RET

; REWIND rewinds the tape, and CHECK returns from TAPES with the
; status of a $QIOW that failed, in R0 or in the IOSB.
REWIND: $QIOW_S CHAN=CHAN, FUNC=#IO$_REWIND, IOSB=IOSB
CHECK:  BLBC    R0, 95$
        MOVZWL  IOSB, R0
        BLBC    R0, 95$
        RSB
95$:    RET

SHOW:   PUSHAQ  OUTDSC
        CALLS   #1, G^LIB$PUT_OUTPUT
        RSB

        .END    TAPES
```

```text
$ MOUNT/FOREIGN MUA0:
%MOUNT-I-MOUNTED,  mounted on _GOVAX$MUA0:
$ MACRO TAPES
$ LINK TAPES
$ RUN TAPES
Record of 80 bytes
Record of 512 bytes
Record of 2048 bytes
Tape mark, DEVDEPEND %X008205C0
$ DISMOUNT MUA0:
```

Notes:

- `MOUNT/FOREIGN` without a logical name defines `TAPE$`, which the
  program assigns its channel by. A program that uses a tape it hasn't
  mounted needs the `LOG_IO` privilege, and must issue `IO$_PACKACK`
  before anything else, as `MOUNT` does.
- A `$QIOW` can fail in two places. R0 reports a request that the
  driver refused, such as a privilege that the process lacks. The IOSB
  reports the status of a function that the driver carried out.
  `CHECK` tests both.
- The DEVDEPEND longword has `MT$M_EOF` set after the tape mark, and
  shows the density, 6250 bits per inch (`MT$K_GCR_6250`), in its
  `MT$V_DENSITY` field. `$MTDEF` defines the names.
- `RET` in a subroutine reached by `BSBW` returns from the procedure
  that called it, because `RET` restores the stack from the frame
  pointer. `CHECK` uses this to return a failure from `TAPES` itself.

### A file on a tape with RMS

A labeled tape (one that `INITIALIZE` wrote and `MOUNT` mounted without
`/FOREIGN`) holds files, which a program reads and writes with the same
RMS calls that it uses for a sequential file on a disk. The following
program creates a file on a tape with `$CREATE` and `$PUT`, closes it,
and reads it back with `$OPEN` and `$GET`:

```asm
        .TITLE  SQUARES Write a file on a tape with RMS and read it back
        .IDENT  /V1.0/

; Writes SQUARES.DAT, five records, on the labeled tape that TAPE names,
; then opens it again and displays its records.

        .PSECT  DATA, WRT, NOEXE, LONG

FAB:    $FAB    FNM=<TAPE:SQUARES.DAT>, -  ; the file, on the tape
                FAC=<PUT>, -            ; written first
                RFM=VAR, RAT=CR         ; variable records, a text file
RAB:    $RAB    FAB=FAB, -
                RBF=RECORD, -           ; where $PUT finds a record
                UBF=RECORD, -           ; where $GET puts one
                USZ=RECSIZ

RECSIZ = 80
RECORD: .BLKB   RECSIZ
RECDSC: .LONG   RECSIZ
        .ADDRESS RECORD
N:      .LONG   0
SQUARE: .LONG   0
CTRSTR: .ASCID  /!UL squared is !UL/

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  SQUARES, ^M<R2>
        $CREATE FAB=FAB                 ; the file goes after the last one
        BSBW    CHECK
        $CONNECT RAB=RAB
        BSBW    CHECK

10$:    INCL    N                       ; N from 1 to 5
        MULL3   N, N, SQUARE
        MOVL    #RECSIZ, RECDSC
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=RECDSC, OUTBUF=RECDSC, -
                P1=N, P2=SQUARE
        MOVW    RECDSC, RAB+RAB$W_RSZ   ; the record's length
        $PUT    RAB=RAB
        BSBW    CHECK
        CMPL    N, #5
        BLSS    10$
        $CLOSE  FAB=FAB                 ; writes the file's trailer labels
        BSBW    CHECK

        MOVB    #FAB$M_GET, FAB+FAB$B_FAC  ; now read it
        $OPEN   FAB=FAB
        BSBW    CHECK
        $CONNECT RAB=RAB
        BSBW    CHECK
20$:    $GET    RAB=RAB
        BLBC    R0, 30$                 ; RMS$_EOF at the end
        MOVZWL  RAB+RAB$W_RSZ, RECDSC   ; the length of the record read
        PUSHAQ  RECDSC
        CALLS   #1, G^LIB$PUT_OUTPUT
        BRB     20$

30$:    CMPL    R0, #RMS$_EOF           ; the end of the file is success
        BNEQ    90$
        $CLOSE  FAB=FAB
        MOVL    #1, R0
90$:    RET

; CHECK returns from SQUARES with the status in R0 if it is an error.
CHECK:  BLBC    R0, 95$
        RSB
95$:    RET

        .END    SQUARES
```

```text
$ INITIALIZE MUA0: SCR001
$ MOUNT MUA0: SCR001 TAPE
%MOUNT-I-MOUNTED, SCR001 mounted on _GOVAX$MUA0:
$ MACRO SQUARES
$ LINK SQUARES
$ RUN SQUARES
1 squared is 1
2 squared is 4
3 squared is 9
4 squared is 16
5 squared is 25
$ RUN SQUARES
1 squared is 1
2 squared is 4
3 squared is 9
4 squared is 16
5 squared is 25
$ DIRECTORY MUA0:

Directory MUA0:[]

SQUARES.DAT;1       SQUARES.DAT;1

Total of 2 files.
$ DISMOUNT MUA0:
```

Notes:

- The third parameter of `MOUNT` defines `TAPE` as the logical name of
  the drive, which the file specification in the FAB uses. Without it,
  `MOUNT` defines `TAPE$SCR001`.
- `$CREATE` writes the new file after the last file on the tape. The
  second run writes a second `SQUARES.DAT;1`, because a tape can hold
  two files with the same name and version.
- `$CLOSE` writes the labels that end the file, so the program closes
  the file before it opens it again. The program uses the same FAB for
  both, and changes `FAB$B_FAC` from `PUT` to `GET` in between.
- A file on a tape is always sequential, and can't be changed in place:
  `$UPDATE`, `$DELETE`, and the other services that change a record or
  a file return an error. The USERS-GUIDE.md section [Files on a
  tape](USERS-GUIDE.md#files-on-a-tape) lists the rules.

### A condition handler

VMS reports errors such as access violations as *conditions*. A
procedure can intercept conditions by establishing a *condition
handler*, which it does by storing the address of the handler in its
call frame at `(FP)`. This program reads address 0, which is never
accessible. The handler intercepts the access violation and unwinds the
call, so `RISKY` returns to `MAIN` with `SS$_ACCVIO` in R0.

```asm
        .TITLE  HANDLER Catch an access violation with a condition handler
        $SSDEF                          ; SS$_ symbols

        .PSECT  DATA, WRT, NOEXE, LONG
CAUGHT: .ASCID  /Handler: caught an access violation, unwinding/
DONE:   .ASCID  /Main: back from RISKY, R0 = SS$_ACCVIO/

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  MAIN, ^M<>
        CALLS   #0, RISKY               ; returns with SS$_ACCVIO in R0
        CMPL    R0, #SS$_ACCVIO
        BNEQ    10$
        PUSHAQ  DONE
        CALLS   #1, G^LIB$PUT_OUTPUT
        MOVL    #SS$_NORMAL, R0
10$:    RET

; RISKY establishes HANDLER, then reads address 0.
        .ENTRY  RISKY, ^M<>
        MOVAB   HANDLER, (FP)           ; establish the condition handler
        CLRL    R1
        MOVL    (R1), R0                ; access violation
        RET

; HANDLER(signal-array, mechanism-array): for ACCVIO, unwind to RISKY's
; caller with the condition in R0; otherwise resignal.
        .ENTRY  HANDLER, ^M<>
        MOVL    4(AP), R0               ; the signal array
        CMPL    4(R0), #SS$_ACCVIO      ; its condition
        BNEQ    20$
        PUSHAQ  CAUGHT
        CALLS   #1, G^LIB$PUT_OUTPUT
        MOVL    8(AP), R0               ; the mechanism array
        MOVL    #SS$_ACCVIO, 12(R0)     ; R0 for the routine unwound to
        $UNWIND_S                       ; to RISKY's caller
        RET
20$:    MOVL    #SS$_RESIGNAL, R0
        RET
        .END    MAIN
```

```text
$ govax run ./handler.exe
Handler: caught an access violation, unwinding
Main: back from RISKY, R0 = SS$_ACCVIO
```

Without the handler (remove the `MOVAB` instruction), the access
violation is not handled by the program. The traceback handler then
ends the image and displays the message and a symbolic stack dump. The
dump lists the innermost call first, and each line gives the module,
routine, and PC of a frame (both relative to the routine and absolute):

```text
%SYSTEM-F-ACCVIO, access violation, reason mask=00, virtual address=00000000, PC=00000423, PSL=03C00004
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

HANDLER         RISKY                                      00000004  00000423
HANDLER         MAIN                                       00000009  00000409
```

The line column is filled in for an image that was linked with `/DEBUG`
([Traceback and debugging](#traceback-and-debugging)). An image linked
with `/NOTRACEBACK` has no traceback
handler, so the catch-all handler receives the condition. For a
condition that corresponds to a hardware exception (an access
violation, a reserved instruction or operand, or an arithmetic trap),
however the condition was raised, the catch-all handler follows the
message with the VMS "improperly handled condition" dump. The dump
shows the signal array beside ten longwords of the stack, starting at
the program's SP, followed by the registers at the time of the
exception. When the program is linked with `/NOTRACEBACK` and has no
handler, it prints:

```text
%SYSTEM-F-ACCVIO, access violation, reason mask=00, virtual address=00000000, PC=00000423, PSL=03C00004

  Improperly handled condition, image exit forced.

        Signal arguments              Stack contents

        Number = 00000005                00000000
        Name   = 0000000C                20000000
                 00000000                7FDFFFCC
                 00000000                7FDFFFB8
                 00000423                00000409
                 03C00004                00000000
                                         00000000
                                         20000000
                                         7FDFFFFC
                                         7FDFFFE8

        Register dump

        R0 = 00000000  R1 = 00000000  R2 = 00000000  R3 = 00000000
        R4 = 00000000  R5 = 00000000  R6 = 00000000  R7 = 00000000
        R8 = 00000000  R9 = 00000000  R10= 00000000  R11= 00000000
        AP = 7FDFFF64  FP = 7FDFFF24  SP = 7FDFFFA0  PC = 00000423
        PSL= 03C00004
```

For any other condition, only the message is displayed. The FP and AP
values shown are not those of the program. As on VMS, they show where
the frames that VMS itself builds below the condition arrays would be.

`LIB$SIGNAL` and `LIB$STOP` raise conditions that you define, and
`LIB$ESTABLISH`, `LIB$REVERT`, and `LIB$SIG_TO_RET` work as they do on
VMS.

### A program that traces itself

The *T bit* (trace, bit 4) of the PSL causes the processor to take a
*trace fault* after each instruction. VMS reports the fault to the
program as the condition `SS$_TBIT`. A program can use this to trace
itself: when it sets the T bit, a condition handler is called once for
each instruction. This program counts the instructions that a loop
executes:

```asm
        .TITLE  TRACER  Count the instructions a loop runs
        $SSDEF                          ; SS$_ symbols

        .PSECT  DATA, WRT, NOEXE, LONG
COUNT:  .LONG   0                       ; traces taken
SUM:    .LONG   0
FORMAT: .ASCID  /Sum !UL, !UL instruction!%S traced/
LINE:   .ASCID  /                                        /

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  MAIN, ^M<>
        MOVAB   TRACER, (FP)            ; the handler that takes SS$_TBIT
        MOVL    #5, R1
        BISPSW  #^X10                   ; set PSL<T>
        CLRL    R0                      ; the first instruction traced
10$:    ADDL2   R1, R0
        SOBGTR  R1, 10$
        BICPSW  #^X10                   ; clear PSL<T>: the last one traced
        MOVL    R0, SUM
        $FAO_S  CTRSTR=FORMAT, OUTLEN=LINE, OUTBUF=LINE, P1=SUM, P2=COUNT
        PUSHAQ  LINE
        CALLS   #1, G^LIB$PUT_OUTPUT
        MOVL    #SS$_NORMAL, R0
        RET

; TRACER(signal-array, mechanism-array): count SS$_TBIT and continue;
; resignal anything else.
        .ENTRY  TRACER, ^M<>
        MOVL    4(AP), R0               ; the signal array
        CMPL    4(R0), #SS$_TBIT        ; its condition
        BNEQ    20$
        INCL    COUNT
        MOVL    #SS$_CONTINUE, R0       ; go on at the next instruction
        RET
20$:    MOVL    #SS$_RESIGNAL, R0
        RET
        .END    MAIN
```

```text
$ govax run ./tracer.exe
Sum 15, 12 instructions traced
```

The twelve instructions are the `CLRL`, five each of `ADDL2` and
`SOBGTR`, and the `BICPSW`. The following rules are those of the VAX
architecture and of VMS:

- Tracing begins with the second instruction after the one that sets
  the T bit. The instruction that clears the T bit is the last one
  traced.
- The signal array for `SS$_TBIT` has no condition-specific arguments.
  The PC in the array is the address of the next instruction to
  execute, and the PSL has the T bit set. A handler that returns
  `SS$_CONTINUE` resumes execution at that PC. The handler can change
  the PC in the signal array to resume elsewhere, or clear the T bit
  (bit 4) in the saved PSL to stop tracing.
- Handlers and AST routines run untraced. The program's T bit is
  restored when they return.
- `CALLS` and `CALLG` save the T bit as clear in the call frame, and
  `RET` restores it. Tracing therefore stops at the `RET` of a routine
  that was called while tracing, unless a handler sets the T bit in the
  saved PSW of that frame.
- Integer overflow and the other arithmetic traps take precedence. The
  trace fault for the instruction follows the trap's handler.
- With no handler, `SS$_TBIT` is a severe condition and ends the image:
  `%SYSTEM-F-TBIT, T-bit pending trap at PC=00000409, PSL=03C00014`,
  followed by the traceback dump.
- If `LIB$SIGNAL` or `LIB$STOP` is called with the T bit set, the image
  ends with the message for the condition and with the condition as its
  status. Handlers are never called. This matches VMS 7.1.

Tracing through a system service or run-time library call differs from
VMS. The VMS routines are VAX code, so a traced program sees each of
their instructions (about 15 for a LIBRTL routine). Most govax routines
are Go code behind the library's vector entry and a stub, so the
program sees only four: the vector entry's `JMP`, and the stub's
`MOVL`, `XFC`, and `RET`. A service's vector entry produces three trace faults
on both systems, but at different offsets (`SYS$GETTIM+4` on govax and
`+6` on VMS, where the `CHMK` instruction is four bytes long).
[DEVIATIONS.md](DEVIATIONS.md) has the details.

The debugger steps a program from outside the emulated machine and
never uses the T bit, so you can debug a program that traces itself.

---

## 9. The listing

`/LIST` writes a listing in the same layout as VAX MACRO. Here is the
first page of `HELLO.LIS`:

```text
HELLO                           Fixture 9: hello, world                  20-OCT-2026 09:56:08  GOVAX MACRO V0.0-0          Page   1
V1.0                                                                     20-OCT-2026 09:56:08  DUA1:[HELLO]HELLO.MAR;1           (1)

                                     0000     1         .TITLE  HELLO   Fixture 9: hello, world
                                     0000     2         .IDENT  /V1.0/
                                     0000     3
                                 00000000     6         .PSECT  DATA, WRT, NOEXE, LONG
2C 6F 6C 6C 65 48 00000008'010E0000' 0000     7 MSG:    .ASCID  /Hello, world!/
               21 64 6C 72 6F 77 20  000E
                                     0015     8
                                 00000000     9         .PSECT  CODE, NOWRT, EXE, LONG
                               0000  0000    10         .ENTRY  HELLO, ^M<>
                   00000000'EF   7F  0002    11         PUSHAQ  MSG
              00000000'GF   01   FB  0008    12         CALLS   #1, G^LIB$PUT_OUTPUT
                                 04  000F    13         RET
                                     0010    14
                                     0010    15         .END    HELLO
```

The generated bytes appear on the left. They are read from right to
left, in the order the VAX stores them (lowest address on the right).
Next comes the offset of each line within its psect. An apostrophe
marks a value that the linker will relocate, and `G` marks a reference
to a global symbol. Then come the line number and the source line. A
direct assignment lists the value assigned, and a `.PSECT` lists the
psect's location. Later pages contain the symbol table, the psect
synopsis, and statistics.

### What the listing shows

Listing options decide which lines of macros and conditionals appear.
`/SHOW=(...)` and `/NOSHOW=(...)` set them for the whole assembly, and
the source's `.SHOW` and `.NOSHOW` change them from a point on. An
option that the command line names can't be changed by the source.

| Option (short form) | Lists | Default |
| --- | --- | --- |
| `CALLS` (`MC`) | Macro calls and repeat block directives | On |
| `DEFINITIONS` (`MD`) | Macro definitions and repeat block ranges | On |
| `CONDITIONALS` (`CND`) | Conditional directives, and the lines they leave out | On |
| `EXPANSIONS` (`ME`) | Every line of each macro expansion | Off |
| `BINARY` (`MEB`) | The lines of each expansion that store code or data | Off |

`.LIST` and `.NLIST` without options raise and lower a listing level.
At the starting level, the options decide what is shown; below it,
nothing is listed, and above it, every line is. A pair of `.NLIST` and
`.LIST` around a long table leaves it out of the listing.

`.SBTTL text` names the part of the program that follows. Each later
page's heading shows the text, and the listing's table of contents
lists it. `.PAGE` starts a new page.

### The symbol table and cross-reference

The symbol table lists every symbol with its value, its attributes, and
the number of its psect. The attributes are `R` for relocatable, `G`
for global, `X` for external, and `W` for weak. A symbol that the
module uses but doesn't define has `********` for its value:

```text
CHK              00000000 RG    02
LIB$PUT_OUTPUT   ********   X   02
NOTHERE          ********W GX   00
```

Local labels are not listed. With `.ENABLE SUPPRESSION`, symbols that are defined but never
used are left out.

`/CROSS_REFERENCE` ends the listing with a cross-reference: for each
symbol (and, with the keywords, each macro, opcode, directive, or
register), the lines on which it is defined and used. `.CROSS` and
`.NOCROSS` turn the cross-reference on and off for parts of the
source or for single symbols.

---

## 10. Linking

`LINK` combines object modules into an *image*. An image is either an
executable image, which `RUN` runs, or a shareable image, whose
routines other images call. The images and maps that `LINK` writes have
the same layout as those written by VMS LINK, so an image linked by
govax runs on VMS, and VMS object modules and libraries can be linked
in govax. An image runs on VMS only if VMS has every shareable image
that it was linked against. A MACRO program that calls only the system
services and the VMS run-time libraries (LIBRTL, MTHRTL, and the
others) runs on VMS as it was linked.

```text
LINK file[,...] [/EXECUTABLE[=file] | /SHAREABLE[=file] | /NOEXECUTABLE]
     [/MAP[=file] [/BRIEF | /FULL] | /NOMAP] [/[NO]TRACEBACK] [/DEBUG]
     [/SYMBOL_TABLE[=file]] [/[NO]SYSLIB] [/[NO]USERLIBRARY[=(tables)]]

file:   object[.OBJ]
        library/LIBRARY                  search an object or shareable image library
        library/INCLUDE=(module,...)     take these modules from a library
        object/SELECTIVE_SEARCH          take only the symbols referred to
        options/OPTIONS                  an options file (.OPT)
```

| Qualifier | Meaning |
| --- | --- |
| `/EXECUTABLE[=file]` | Write an executable image (the default). It is named after the first object file, with the type `.EXE`, and is written to the default directory. |
| `/SHAREABLE[=file]` | Write a shareable image instead. It is named as `/EXECUTABLE` would name the executable image, and `/EXECUTABLE` is ignored, as on VMS. |
| `/NOEXECUTABLE` | Link and report errors without writing an image. |
| `/MAP[=file]` | Write a link map (`.MAP`). `/BRIEF` produces a short map. `/FULL` adds the image sections and the contribution of each library. |
| `/TRACEBACK` | Start the image through `SYS$IMGSTA` and give it a debug symbol table built from the traceback records in the object modules (the default). With `/NOTRACEBACK`, the image starts at its own transfer address. |
| `/DEBUG` | Also include the debugger records from the object modules, and mark the image to start under the debugger. |
| `/SYMBOL_TABLE[=file]` | Also write the global symbols of the image as an `.STB` object file. |
| `/NOSYSLIB` | Don't search the system libraries. |
| `/NOUSERLIBRARY` | Don't search the libraries named by `LNK$LIBRARY`, `LNK$LIBRARY_1`, and so on. |

The simplest link command names one object file:

```text
$ LINK HELLO
```

A program made of several modules names them all. The main program's
module names the transfer address on its `.END`, and the other modules
end with a plain `.END`. The following commands link several object files with a
library, and with an options file:

```text
$ LINK MAIN,SUBS,DUA1:[LIB]MATHLIB/LIBRARY
$ LINK/EXECUTABLE=PROG/MAP/FULL MAIN,PROG/OPTIONS
```

From the host, `govax link` takes the qualifiers as options (`govax
link --help` lists them):

```text
govax link [--executable FILE | --no-executable] [--shareable]
           [--symbol-table FILE] [--debug] [--no-traceback]
           [--no-syslib] [--no-userlibrary]
           [--map | --map-file FILE] [--brief | --full]
           [--library OLB]... [--options OPT]... OBJECT...
```

For example, `govax link --map --full --options ./prog.opt ./prog.obj`.

### How symbols are resolved

Every global symbol that a module refers to must be defined by some
module. `LINK` searches for definitions in the following order:

1. The object modules that you named.
2. The libraries that you named with `/LIBRARY`.
3. The user libraries `LNK$LIBRARY`, `LNK$LIBRARY_1`, ...
   `LNK$LIBRARY_999`. These are logical names, which are searched in
   sequence until one is not defined.
4. The system libraries, if you have them: `IMAGELIB.OLB` (which
   identifies the shareable image that defines a routine) and
   `STARLET.OLB` (whose modules are added to the image).
5. The internal symbol tables in govax. These contain every LIBRTL
   routine and the other run-time routines that govax provides, in
   their shareable images; the STARLET symbols (`SS$_...`, `RMS$_...`,
   `IO$_...`, the FAB, RAB, and NAM offsets, and more); and the system
   services (`SYS$...`) at their addresses in the system service
   vector.

As a result, a call to `LIB$PUT_OUTPUT` or `SYS$QIOW`, or a reference
to `SS$_NORMAL`, links without any VMS files exactly as it does on VMS.

The command language routines (`CLI$PRESENT`, `CLI$GET_VALUE`,
`CLI$DCL_PARSE`, `CLI$DISPATCH`, and `CLI$NEXT_QUAL`) are an exception.
On VMS, LINK takes them from the module `CLI$INTERFACE` in
`STARLET.OLB`. govax supplies its own `CLI$INTERFACE` module and
searches it before the system libraries, so a program always uses the
govax routines, even if you have the VMS libraries. The map names the
module's file as `CLI$INTERFACE (built into govax)`.

A symbol that no module defines produces a warning. The symbol's value
is 0, each reference to it is reported, and the image is still written.
A program reaches a routine in a shareable image through a general-mode
operand (`CALLS #1, G^LIB$PUT_OUTPUT`) or an `.ADDRESS` directive, and
the image activator resolves the reference at run time.

In a shareable image, an address within the image that is stored by
anything other than `.ADDRESS` (for example, `.LONG LABEL`) can't be
adjusted for the address at which the image is eventually loaded. As
VMS LINK does, govax reports each such reference with
`%LINK-W-NONPICREF`, after one `%LINK-I-BASDUERRS, basing image due to
errors in relocatable references` message. The image is then linked to
run only at the address where it was linked. It is not position
independent and has no fixups for its own addresses.

### The map

`/MAP` writes a map in the VMS format. It contains the object modules,
the program sections and the contribution of each module to them, the
global symbols, and the image synopsis. `/BRIEF` keeps only the first
and last of these. For example:

```text
$ LINK/EXECUTABLE=MAIN3/MAP=MAIN3/BRIEF MAIN,MATHLIB/LIBRARY
$ TYPE MAIN3.MAP
                                             +------------------------+
                                             ! Object Module Synopsis !
                                             +------------------------+

Module Name     Ident              Bytes      File                                Creation Date      Creator
-----------     -----              -----      -----                               -------------      -------
MAIN            0                     198 DUA1:[SHR]MAIN.OBJ;1                 20-OCT-2026 09:59  GOVAX MACRO V0.0-0
ROUTINES        0                      18 DUA1:[SHR]MATHLIB.OLB;1              20-OCT-2026 09:59  GOVAX MACRO V0.0-0
...
                                                 +----------------+
                                                 ! Image Synopsis !
                                                 +----------------+

Virtual memory allocated:                         00000200 000007FF 00000600 (1536. bytes, 3. pages)
Stack size:                                             20. pages
...
User transfer address:                            00000414
Image type:                                       EXECUTABLE.
```

The full map's program section synopsis is the place to check the
`.PSECT` attributes of section 4: each psect appears once, with its
attributes, its size, and each module's contribution.

### Options files

An options file (`/OPTIONS`) supplies additional input files and
options to the linker, one per line. `!` begins a comment, and `-`
continues a line. In a command procedure, `SYS$INPUT/OPTIONS` reads the
options from the data lines that follow the `LINK` command. govax
supports every VAX LINK option except `UNSUPPORTED=`:

| Option | Meaning |
| --- | --- |
| `file/SHAREABLE` | Link against a shareable image. The image is located in the same way that `RUN` locates it. |
| `file/LIBRARY`, `/INCLUDE=`, `/SELECTIVE_SEARCH` | Same as on the command line. |
| `STACK=pages` | The initial size of the user stack (the default is 20). With paging on, the stack grows beyond this size automatically, as on VMS. With paging off, this option is ignored ([the user stack](USERS-GUIDE.md#the-user-stack) in the user's manual). |
| `IDENTIFICATION=id`, `NAME=name` | The ident and the name of the image. |
| `SYMBOL=name,value` | Define a global symbol. |
| `UNIVERSAL=name,...` | Make symbols visible to images that link against this shareable image. |
| `GSMATCH=ALWAYS\|EQUAL\|LEQUAL,major,minor` | The version match rule for a shareable image. |
| `CLUSTER=name[,base][,pfc][,file,...]` | Place the sections of the named files together, in order, and optionally at a specified address. |
| `COLLECT=cluster,psect,...` | Move program sections into a cluster. |
| `PSECT_ATTR=psect,attribute,...` | Change the attributes of a program section. |
| `BASE=address` | The base address of the image. |
| `DZRO_MIN=pages`, `ISD_MAX=count` | Control when writable zero-filled pages become demand-zero sections. |
| `PROTECT=YES\|NO`, `IOSEGMENT=pages` | Same as on VMS. |

### Object libraries

An *object library* (`.OLB`) holds object modules that many programs
use. `LINK` takes from a library only the modules that define symbols
the image still needs, so a library of routines adds to each image just
the routines that it calls. Build one with `LIBRARY`:

```text
$ MACRO ROUTINES
$ LIBRARY/CREATE/LOG MATHLIB ROUTINES
%LIBRAR-S-INSERTED, module ROUTINES inserted in DUA1:[SHR]MATHLIB.OLB;1
$ LINK MAIN,MATHLIB/LIBRARY
```

Each object module becomes one library module, named by its `.TITLE`,
and the library's index records each module's global symbols. When a
module changes, assemble it and replace it in the library with
`LIBRARY MATHLIB ROUTINES` (`/REPLACE` is the default). `/INCLUDE=` takes
named modules whether or not they are needed. A library that every link
should search can be named by `LNK$LIBRARY`:

```text
$ DEFINE LNK$LIBRARY DUA1:[SHR]MATHLIB.OLB
$ LINK MAIN
```

[Section 11](#11-the-librarian) describes the LIBRARY command.

### Shareable images

A shareable image is a library of routines and data that other images
call. It is linked once and used by many programs, as LIBRTL is. govax
links, uses, and runs shareable images as VMS does. The following is a
complete example.

A shareable image usually begins with a *transfer vector*, so that its
routines keep the same addresses from one version to the next. This is
`VECTOR.MAR`:

```asm
        .TITLE  VECTOR  Transfer vector for MYSHR
        .PSECT  VECTOR, PIC, SHR, NOWRT, EXE, QUAD
        .TRANSFER       DOUBLE          ; DOUBLE is a universal symbol
        .MASK           DOUBLE          ; its entry mask
        JMP             L^DOUBLE+2      ; and a jump past it
        .TRANSFER       SQUARE
        .MASK           SQUARE
        JMP             L^SQUARE+2
        .END
```

The routines are in `ROUTINES.MAR`:

```asm
        .TITLE  ROUTINES        Arithmetic routines for MYSHR
        .PSECT  $CODE, PIC, SHR, NOWRT, EXE, LONG
; DOUBLE(n): returns 2*n in R0
        .ENTRY  DOUBLE, ^M<>
        ADDL3   4(AP), 4(AP), R0
        RET
; SQUARE(n): returns n*n in R0
        .ENTRY  SQUARE, ^M<>
        MULL3   4(AP), 4(AP), R0
        RET
        .END
```

The options file for the shareable image, `MYSHR.OPT`, places the
vector first and sets the version match rule:

```text
! MYSHR.OPT -- options for the shareable image
CLUSTER=TRANSFER_VECTOR,,,VECTOR
GSMATCH=LEQUAL,1,1000
```

`MAIN.MAR` is a program that uses the shareable image:

```asm
        .TITLE  MAIN    Calls MYSHR's routines
        .PSECT  DATA, WRT, NOEXE, LONG
CTR:    .ASCID  /double(!UL) = !UL, square = !UL/
BUF:    .BLKB   80
DSC:    .LONG   80
        .ADDRESS BUF
        .PSECT  CODE, NOWRT, EXE, LONG
        .ENTRY  MAIN, ^M<R2,R3>
        PUSHL   #7
        CALLS   #1, G^DOUBLE
        MOVL    R0, R2
        PUSHL   #7
        CALLS   #1, G^SQUARE
        MOVL    R0, R3
        $FAO_S  CTRSTR=CTR, OUTLEN=DSC, OUTBUF=DSC, P1=#7, P2=R2, P3=R3
        PUSHAQ  DSC
        CALLS   #1, G^LIB$PUT_OUTPUT
        RET
        .END    MAIN
```

The options file for the program, `MAIN.OPT`, contains one line:
`MYSHR/SHAREABLE`.

Build and run the program as follows:

```text
$ MACRO VECTOR
$ MACRO ROUTINES
$ LINK/SHAREABLE=MYSHR VECTOR,ROUTINES,MYSHR/OPTIONS
$ MACRO MAIN
$ DEFINE MYSHR DUA1:[SHR]MYSHR.EXE
$ LINK MAIN,MAIN/OPTIONS
$ RUN MAIN
double(7) = 14, square = 49
```

Points to notice:

- The routines' psect is `PIC` and `SHR`, and refers to nothing by
  absolute address, so the image can be loaded anywhere.
- Each `.TRANSFER` names a vector entry, and `.MASK` reserves the word
  that the linker fills with the routine's entry mask. The `JMP`
  enters the routine just past its own mask (`+2`). A program that
  calls `DOUBLE` calls the vector, so the routines can move in a later
  version without relinking the programs.
- `MAIN` calls the routines with `G^`, so the linker can direct the
  calls into the shareable image.

The logical name `MYSHR` tells both `LINK` and `RUN` where to find the
image. (Without the logical name, both look in `SYS$SHARE`, which you
can define as a directory of shareable images.) At run time, the image
activator locates `MYSHR`, checks its `GSMATCH` values against the
values that `MAIN` was linked with, maps it into the memory of the
process, and connects the calls in `MAIN` to it.

`GSMATCH` determines which later versions of the shareable image a
program accepts:

- `ALWAYS` accepts any version.
- `EQUAL` requires the same major and minor ids.
- `LEQUAL` requires the same major id and a minor id that is at least
  as high as the one the program was linked with.

A mismatch stops the activation with `%SYSTEM-F-SHRIDMISMAT`. Without
`GSMATCH`, the ident is derived from the time of the link, so programs
must be relinked whenever the shareable image is relinked.

`LINK` can also search a *shareable image library* to find the images
that define symbols, so that programs don't need to name the images:

```text
$ LIBRARY/CREATE/SHARE SHRLIB MYSHR.EXE
$ DEFINE LNK$LIBRARY DUA1:[SHR]SHRLIB.OLB
$ LINK/EXECUTABLE=MAIN2 MAIN
$ RUN MAIN2
double(7) = 14, square = 49
```

A shareable image can't be run directly. As on VMS, `RUN MYSHR`
produces `%DCL-E-NOTFR`, "no transfer address".

### Messages of a program or a library

A program or a library can define conditions of its own, each with a
message that the system displays in the same form as its own messages.
The Message utility, the `MESSAGE` command, compiles a message source
file into an object module. The module defines a global symbol for each
message and holds the text. The
[MESSAGE](USERS-GUIDE.md#message) section of the user's guide describes
the source language and the command, with a program that signals its
own messages.

A MACRO program refers to a message symbol in the same way as to any
global symbol: it names the symbol in `.EXTERNAL` and uses it as a
value (`#WIDGET_NOSTOCK`). `LINK` resolves the reference from the
message object module, and the text goes into the image:

```text
$ MESSAGE WIDGET
$ MACRO ORDER
$ LINK ORDER,WIDGET
```

A shareable image can hold the messages of a library. Every program
that uses the library then has the messages while it runs, with no
message module of its own. The following is a complete example. The
message source file of the library is `GAUGE.MSG`:

```text
        .TITLE  GAUGEMSG  Messages of the gauge library
        .FACILITY       GAUGE,2 /PREFIX=GAUGE_
        .SEVERITY       WARNING
TOOHIGH         <the reading !SL is above the limit !SL>/FAO_COUNT=2
        .SEVERITY       ERROR
NOGAUGE         <there is no gauge !UL>/FAO_COUNT=1
        .END
```

The library has one routine, in `GAUGESHR.MAR`. The routine signals one
condition and returns the other as its status:

```asm
        .TITLE  GAUGESHR  The gauge library
        .EXTERNAL       GAUGE_TOOHIGH, GAUGE_NOGAUGE
;
; GAUGE_CHECK(gauge, reading) returns SS$_NORMAL, or one of the
; conditions of the library.  It signals GAUGE_TOOHIGH as well.
;
        $SSDEF
LIMIT = 100
        .PSECT  CODE,EXE,NOWRT,PIC,SHR
        .ENTRY  GAUGE_CHECK,^M<R2>
        MOVL    #GAUGE_NOGAUGE,R0
        CMPL    @4(AP),#3               ; gauges 1 to 3 exist
        BGTRU   10$
        MOVL    @8(AP),R2
        MOVL    #SS$_NORMAL,R0
        CMPL    R2,#LIMIT
        BLEQ    10$
        PUSHL   #LIMIT                  ; the FAO arguments
        PUSHL   R2
        PUSHL   #2
        PUSHL   #GAUGE_TOOHIGH
        CALLS   #4,G^LIB$SIGNAL         ; a warning: the caller continues
        MOVL    #GAUGE_TOOHIGH,R0
10$:    RET
        .END
```

The options file of the library, `GAUGESHR.OPT`, declares the routine
and the message symbols universal, so that a program can refer to them:

```text
UNIVERSAL=GAUGE_CHECK
UNIVERSAL=GAUGE_TOOHIGH,GAUGE_NOGAUGE
```

`READER.MAR` is a program that uses the library. It names no message
symbol. It signals the status that the library returned:

```asm
        .TITLE  READER  Check two gauges
        .PSECT  DATA,NOEXE,WRT,LONG
GAUGE:  .LONG   2
VALUE:  .LONG   140
NINE:   .LONG   9
        .PSECT  CODE,EXE,NOWRT
        .ENTRY  READER,^M<>
        PUSHAL  VALUE
        PUSHAL  GAUGE
        CALLS   #2,G^GAUGE_CHECK        ; gauge 2 reads 140
        PUSHAL  VALUE
        PUSHAL  NINE
        CALLS   #2,G^GAUGE_CHECK        ; there is no gauge 9
        PUSHL   NINE                    ; signal what the library returned
        PUSHL   #1
        PUSHL   R0
        CALLS   #3,G^LIB$SIGNAL
        MOVL    #1,R0
        RET
        .END    READER
```

The options file of the program, `READER.OPT`, contains one line:
`GAUGESHR/SHAREABLE`. Build the library with its messages, and then
build and run the program:

```text
$ MESSAGE GAUGE
$ MACRO GAUGESHR
$ LINK/SHAREABLE=GAUGESHR GAUGESHR,GAUGE,GAUGESHR/OPTIONS
$ MACRO READER
$ DEFINE GAUGESHR SYS$LOGIN:GAUGESHR
$ LINK READER,READER/OPTIONS
$ RUN READER
%GAUGE-W-TOOHIGH, the reading 140 is above the limit 100
%TRACE-W-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

                                                           00002236  00002236
READER          READER                                     00000015  00000415
%GAUGE-E-NOGAUGE, there is no gauge 9
%TRACE-E-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

READER          READER                                     00000039  00000439
```

Points to notice:

- The message module is linked into the shareable image, not into the
  program. When the image activator maps `GAUGESHR`, the messages of
  the library become available to the process, and they are removed
  when the program ends.
- The first message is signaled inside the library, and the second by
  the program. The system finds the text of both in the library.
- `$GETMSG` and `$PUTMSG` find the text in the same way, so a program
  can format a library status itself.
- After the program has ended, DCL no longer has the text of a library
  status. To supply DCL with the text, link the message module alone into a
  message file and name the file with `SET MESSAGE`
  ([SET MESSAGE](USERS-GUIDE.md#set-message)).

### Traceback and debugging

By default (`/TRACEBACK`), the image carries a debug symbol table built
from the traceback records in the object modules. The table contains
module names, routine names, and line numbers, which the debugger's
`SHOW CALLS` command uses. With `MACRO/DEBUG` and `LINK/DEBUG`, the
image also carries the full debugger records (every symbol, its type,
and the source line table), and `RUN` starts the image under the
debugger ([section 12](#12-running-and-debugging)).

The traceback records also provide the symbolic stack dump for a
failing program. When a warning, error, or severe condition is not
handled by any of the program's handlers, the message is followed by a
line for each call frame, from the innermost frame to the main
routine. Each line names the module, the routine, and, for an image
linked with `/DEBUG`, the listing line (see [A condition
handler](#a-condition-handler)). After a warning or an error, the
program continues. A severe condition ends the image. As on VMS:

- A PC that is more than 3FF bytes beyond the start of the preceding
  routine is identified by its psect instead of a routine name.
- Only PCs in the main image are identified. A PC in a shareable image
  or in LIBRTL has blank columns.

Under the debugger, an unhandled condition enters the debugger instead,
and no dump is displayed.

The message for a condition and its dump are written where the VMS
`$PUTMSG` service writes them: to `SYS$ERROR`, and also to `SYS$OUTPUT`
when the two names refer to different places. A success message is
written to `SYS$OUTPUT` only. If `SYS$OUTPUT` is a file that the
program itself has written to, none of these messages are written to
it. For example:

```text
$ DEFINE/USER_MODE SYS$OUTPUT FAIL.OUT
$ DEFINE/USER_MODE SYS$ERROR FAIL.ERR
$ RUN FAIL
```

After these commands, the message and the dump are in both files if
the program wrote nothing to `SYS$OUTPUT`, and only in `FAIL.ERR` if it
did. When `SYS$OUTPUT` is defined as a file in this way and the file
already exists, the program's output is appended to it, as the VMS
`LIB$PUT_OUTPUT` routine does. The file is created only if it doesn't
exist.

---

## 11. The librarian

`LIBRARY` creates and maintains libraries. A MACRO programmer uses
three kinds:

- **Macro libraries** (`.MLB`, created with `/MACRO`), which `MACRO`
  searches for macros ([section 6](#6-macro-libraries)).
- **Object libraries** (`.OLB`, the default), which `LINK` searches for
  modules ([Object libraries](#object-libraries)).
- **Shareable image libraries** (`.OLB`, created with `/SHARE`), which
  `LINK` searches for the shareable images that define symbols
  ([Shareable images](#shareable-images)).

The libraries have the same layout that the VMS librarian produces, so
they can be moved freely between govax and VMS. (LIBRARY also builds
text and help libraries, which [chapter 10 of the user's
manual](USERS-GUIDE.md#10-the-librarian) describes.)

```text
LIBRARY library [input[,...]]
        /CREATE[=(option:n,...)]  /INSERT  /REPLACE  /DELETE=(module,...)
        /EXTRACT=(module,...)  /OUTPUT=file  /LIST[=file]  /ONLY=(module,...)
        /FULL  /NAMES  /HISTORY  /WIDTH=n
        /DATA=REDUCE|EXPAND
        /MACRO  /OBJECT  /SHARE  /NOSQUEEZE  /SELECTIVE_SEARCH  /LOG
```

| Qualifier | Meaning |
| --- | --- |
| `/CREATE` | Create a new library (a new version, on a volume) and then insert any input files. `/CREATE=(BLOCKS:n,GLOBALS:n,HISTORY:n,KEYSIZE:n,MODULES:n)` specifies its sizes. `BLOCKS` is the number of blocks allocated to the file (100 by default), if the volume has room for them. |
| `/INSERT` | Insert modules. A module that already exists produces the warning `%LIBRAR-W-DUPMODULE` and is left unchanged. |
| `/REPLACE` | Replace modules that have the same names, and insert the rest. This is the default when you supply input files. |
| `/DELETE=(...)` | Delete modules. The wildcards `*` and `%` are allowed. A name that matches no module is `%LIBRAR-E-LOOKUPERR` with `-LBR-E-KEYNOTFND`, and the command stops; `/EXTRACT` reports it the same way. |
| `/EXTRACT=(...)` | Copy modules to `/OUTPUT=file`. The default output file has the name of the library and the type `.MAR` or `.OBJ`. `/OUTPUT=SYS$OUTPUT` displays a macro module. |
| `/LIST[=file]` | List the header and the modules of the library. `/FULL` adds idents, insertion times, and symbol counts. `/NAMES` lists the global symbols of each object module. `/HISTORY` lists the update history of the library: by itself, one line per change in place of the modules; with `/FULL`, after the modules, with the names of the modules each change affected. `/ONLY=(...)` lists only the modules named (`*` and `%` are allowed); a name that matches none is reported with `%LIBRAR-E-LOOKUPERR`, and the listing goes on. |
| `/DATA=REDUCE`, `/DATA=EXPAND` | Rewrite the library as a new version with a fresh layout, in the DCX data-reduced format or in the expanded format. A reduced library written by govax has an empty DCX map, so its records are stored without compression. VMS can read such a library, and govax can read reduced libraries written by VMS. |
| `/MACRO`, `/OBJECT`, `/SHARE` | The type of a new library. As on VMS, the default is an object library regardless of the file type. An existing library keeps its type. |
| `/NOSQUEEZE` | Keep the comments and trailing blanks in macros. By default they are removed. |
| `/SELECTIVE_SEARCH` | Mark the inserted object modules for selective search: LINK takes from them only the symbols that the image refers to. |
| `/LOG` | Report each module inserted, replaced, or deleted. |

If you type a command at the terminal that needs an input file and
specifies none, LIBRARY prompts for it (`_File:`), as on VMS. `/CREATE`,
`/DATA`, `/DELETE`, `/EXTRACT`, and `/LIST` need no input file.

The input files can be any of the following:

- Macro source files (`.MAR`), which produce one module for each macro.
- Object files (`.OBJ`), which produce one module for each object
  module.
- Shareable images (`.EXE`).

`LIBRARY` writes a new library in its entirety and changes an existing
library in place, as the VMS librarian does. An inserted or replaced
module is written to new data blocks, the data of a replaced or deleted
module is deleted, and the change is recorded in the update history of
the library, with one record for each kind of change
(`LIBRARY/LIST/HISTORY` displays the records). Whether new or changed,
the libraries match those written by VMS byte for byte, except for
times. The library is written only when every step has succeeded, so
an error leaves it unchanged. The VMS `/COMPRESS` qualifier is not
supported.

On a multiuser system, only one process at a time can change a library.
While one user's `LIBRARY` is changing a library, another user's
`LIBRARY` that changes the same library waits for the first to finish,
then makes its change to the library as the first left it. Commands
that only read a library (`LIBRARY/LIST`, `/EXTRACT`, and `LINK`) wait
for a change to finish as well, but readers don't wait for each other.
If the library isn't released within two minutes, as on VMS, the
command fails and leaves the library unchanged. `MACRO` doesn't wait:
it reads the library either as it was before a change or as it is
after it, never partly changed. The user's manual has the details
([The librarian](USERS-GUIDE.md#10-the-librarian)).

An object library, listed in full:

```text
$ LIBRARY/CREATE/LOG MATHLIB ROUTINES
%LIBRAR-S-INSERTED, module ROUTINES inserted in DUA1:[SHR]MATHLIB.OLB;1
$ LIBRARY/LIST/FULL/NAMES MATHLIB
Directory of OBJECT library DUA1:[SHR]MATHLIB.OLB;1 on 20-OCT-2026 10:10:06
Creation date:  20-OCT-2026 10:10:06      Creator:  GOVAX Librarian V1.3-1779
Revision date:  20-OCT-2026 10:10:06      Library format:   3.0
Number of modules:      1                 Max. key length:  31
Other entries:          2                 Preallocated index blocks:     49
Recoverable deleted blocks:      0        Total index blocks used:        2
Max. Number history records:      20      Library history records:        0

Module ROUTINES         Ident 0                Inserted 20-OCT-2026 10:10:06 2 symbols
DOUBLE                           SQUARE

$ LINK MAIN,MATHLIB/LIBRARY
$ LIBRARY/EXTRACT=ROUTINES/OUTPUT=COPY.OBJ MATHLIB
$ LIBRARY/DELETE=ROUTINES MATHLIB
```

A macro library:

```text
$ LIBRARY/CREATE/MACRO MYMAC MYMAC.MAR
$ LIBRARY/REPLACE/MACRO MYMAC NEWMACS.MAR      ! update some macros
$ MACRO PROG+MYMAC/LIBRARY
```

From the host, `govax library` takes the qualifiers as options:

```text
govax library [--create] [--insert | --replace] [--delete MODS]
              [--extract MODS] [--output FILE] [--list | --list-file FILE]
              [--full] [--names] [--macro | --object | --share]
              [--no-squeeze] [--selective-search] [--log]
              LIBRARY [INPUT...]
```

Programs can read and change libraries of every kind through the
`LBR$` routines ([Appendix B of the user's
manual](USERS-GUIDE.md#the-librarian-routines)).

### Analyzing objects and images

`ANALYZE/OBJECT` and `ANALYZE/IMAGE` describe object files and image
files, using the same wording and page layout as VMS `ANALYZE`. They
are useful for seeing exactly what the assembler or the linker
produced.

```text
ANALYZE/OBJECT file[,...] [/OUTPUT[=file]] [/INCLUDE=(module,...)]
               [/MHD] [/GSD] [/TIR] [/TBT] [/DBG] [/LNK] [/EOM]
ANALYZE/IMAGE  file[,...] [/OUTPUT[=file]] [/HEADER] [/FIXUP_SECTION]
```

`ANALYZE/OBJECT` displays each record of an object module, or of the
modules in an object library: headers, the global symbol directory,
every text and relocation command, traceback and debugger records, and
the end-of-module record. The record-type qualifiers limit the display
to the specified types of record. `ANALYZE/IMAGE` displays the header
of an image, its image sections, and its fixup section (the shareable
images that it uses and its references to them). Errors in a file are
flagged with `***` and are counted at the end of the report.

At the terminal, the report's last line says how many errors were
found, and `$STATUS` is a success status only if there were none. With
`/OUTPUT`, the report goes to the file, and a message gives each file's
count:

```text
$ ANALYZE/OBJECT/OUTPUT ROUTINES
%ANALYZE-I-ERRORS, DUA1:[SHR]ROUTINES.OBJ;1                               0 errors
```

```text
$ ANALYZE/OBJECT/GSD ROUTINES
Analyze Object File                          20-OCT-2026 10:10:06.53   Page 1
DUA1:[SHR]ROUTINES.OBJ;1
ANALYZ V07-04

This is an OpenVMS VAX object file
...
        1)  Entry Point Symbol and Mask Definition (GSD$C_EPM)
                data type: DSC$K_DTYPE_Z (0)
                ...
                entry mask: <>
                symbol: "DOUBLE"
```

From the host, use `govax analyze ./routines.obj` or `govax analyze
--image --header ./prog.exe`.

---

## 12. Running and debugging

### Running a program

`RUN` locates an image (with the default type `.EXE`), activates it
together with the shareable images that it uses, and starts it at its
transfer address:

```text
$ RUN HELLO
Hello, world!
```

When the image exits, `$STATUS` is set to its exit status, which is
either the value of R0 that its main routine returned or the status
that it passed to `$EXIT`. If the status indicates a failure, DCL
displays its message, so a program can simply return the status of the
operation that failed, as the RMS example in section 8 does. From the
host, `govax run ./hello.exe` runs an image, and any words after its
name are the command text that the image reads with
`LIB$GET_FOREIGN`. [The RUN
command](USERS-GUIDE.md#the-run-command) in the user's manual describes
RUN's qualifiers, and [Commands of your
own](USERS-GUIDE.md#commands-of-your-own) shows how a program can be
run as a DCL command of its own, with qualifiers and parameters that
it reads with `CLI$PRESENT` and `CLI$GET_VALUE`.

### Debugging a program

For source-line debugging, assemble with `/DEBUG` and link with
`/DEBUG`. `RUN` then starts the image under the debugger, stopped at
the first instruction of its main routine:

```text
$ MACRO/DEBUG FACT
$ LINK/DEBUG FACT
$ RUN FACT

         GOVAX DEBUG

%DEBUG-I-INITIAL, Language: MACRO, Module: FACT
DBG>
```

The debugger's commands, syntax, and output follow those of the VMS
debugger. In a MACRO program, it knows each label, routine, and data
symbol by its name, and each line by its listing line number (`%LINE
34`). Its input radix is hexadecimal, as on VMS for a MACRO module.

This session uses the factorial program from [section
8](#loops-recursion-and-fao). It stops in `FACTORIAL` when the argument
is 3, examines the state of the program, and steps:

```text
DBG> SET BREAK FACTORIAL WHEN (.(AP+4) EQL 3)
DBG> SHOW BREAK
breakpoint at routine FACT\FACTORIAL
   when (.(AP+4) EQL 3)
DBG> GO
 1! = 1
 2! = 2
break at routine FACT\FACTORIAL
    34:         MOVL    4(AP), R0               ; n
DBG> EVALUATE/DECIMAL .(AP+4)
3
DBG> SHOW CALLS
 module name     routine name      line                rel PC           abs PC
*FACT            FACTORIAL           34               00000002         00000466
*FACT            FACT                20               00000015         00000415
DBG> STEP
stepped to FACT\FACTORIAL\%LINE 35
    35:         CMPL    R0, #1
DBG> STEP
stepped to FACT\FACTORIAL\%LINE 36
    36:         BLEQ    20$                     ; 0! = 1! = 1
DBG> EXAMINE/INSTRUCTION .PC
FACT\FACTORIAL\%LINE 36:        BLEQ     FACT\FACTORIAL\%LINE 41
DBG> STEP/RETURN
stepped on return from FACT\FACTORIAL\%LINE 36 to FACT\FACTORIAL\%LINE 40
    40:         RET
DBG> EXAMINE/DECIMAL R0
FACT\FACTORIAL\%R0:     6
DBG> CANCEL BREAK/ALL
DBG> SET WATCH RESULT
DBG> GO
watch of FACT\RESULT at FACT\%LINE 21
    21:         MOVL    R0, RESULT
   old value: 00000002
   new value: 00000006
break at FACT\%LINE 22
    22:         MOVL    #80, OUTDSC             ; reset the buffer's length
DBG> CANCEL WATCH/ALL
DBG> GO
 3! = 6
 ...
10! = 3628800
%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'
DBG> EXIT
$
```

`RUN/DEBUG` runs an image linked without `/DEBUG` under the debugger
too, with only the module and routine names that its traceback records
give. [Chapter 12 of the user's manual](USERS-GUIDE.md#12-the-debugger)
describes every debugger command, and the machine debugger
(`SYSDEBUG`), which can also assemble instructions into memory.

---

## 13. Mixing in other languages

govax has no compilers other than MACRO, FORTRAN, and PL/I. (The
FORTRAN and PL/I compilers generate MACRO-32; see the [govax FORTRAN
User's Manual](FORTRAN-MANUAL.md) and the [govax PL/I User's
Manual](PLI-MANUAL.md).) Their object modules follow the VAX calling
standard, so a MACRO routine can call a FORTRAN or PL/I routine, and
be called by one, as on VMS. Link the modules together, and the
compiler's run-time library (FTNRTL or PLIGRTL) is found automatically.

The govax `LINK` command can also link object modules that were
compiled on a VAX (from FORTRAN, C, Pascal, or BASIC) with your MACRO
modules, provided that you have the libraries described in [Using the
VMS libraries](#using-the-vms-libraries). The resulting image runs if
govax provides the run-time routines that it calls ([Appendix B of the
user's manual](USERS-GUIDE.md#appendix-b-run-time-library-routines)).

---

## 14. Differences from VAX MACRO

govax's MACRO follows VAX MACRO, and VMS 7.1's MACRO in particular,
with these exceptions:

- **Directives not provided**: `.DEBUG`, `.EVEN`, `.ODD`, `.LINK`,
  `.OPDEF`, and `.REFn`. Each is `%MACRO-E-UNRECSTMT, Unrecognized
  statement`. (Use `.ALIGN WORD` for `.EVEN`.)
- **`.ENABLE TRUNCATION` and `.ENABLE VECTOR`** are not supported.
  Either one produces `%GOVAX-W-IGNORED, .ENABLE TRUNCATION is not
  supported and was ignored` (or `VECTOR`), and the assembly goes on
  with the function off. Floating-point constants are rounded, and the
  vector instructions are not available.
- **`.INCLUDE`** is unique to govax (section 4).
- **`/LIBRARY=(...)`** with a value is unique to govax. The VMS form,
  `PROG+MYMAC/LIBRARY`, works too.
- **The system macro library** supplied with govax lacks some of the
  VMS definition macros (`$STSDEF`, for example). You can use the VMS
  library instead ([Using the VMS libraries](#using-the-vms-libraries)).
- **A `;` inside angle brackets** in a macro call's arguments begins a
  comment, so `<A;B>` is not one argument.
- **The object module** names its language processor `GOVAX MACRO`,
  with govax's version.
- **Host files.** A source or object file can be a host file. An object
  module on the host is kept in the variable-length record layout that
  it has on a volume, and `COPY` copies `.OBJ` files as records.

[DEVIATIONS.md](DEVIATIONS.md) records these and the finer points of
object encoding that are still unconfirmed.
