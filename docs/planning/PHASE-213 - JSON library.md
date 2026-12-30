# Phase 213 — JSONRTL, a JSON library in MACRO-32

**Status:** planned 2026-12-30, at the author's request. The author
accepted every recommendation of the plan's questions the same day
("The author's answers" below) and said to run from subtask to subtask.
All ten subtasks were done 2026-12-30, and the author's hands-on check
passed the same day ("The author's hands-on check" below), with the
sources built and run on the simh VAX. Subtask 11, which the check
led to (a terminal and a mailbox as the file), was done the same day,
with its probe, `testdata/rms213`, run at the VAX and govax's RMS held
to it.

## Goal

A VAX program on govax can parse a JSON text and read what is in it,
through a small library of `JSON$` routines.

1. **The library.** `SYS$SHARE:JSONRTL.EXE`, a shareable image written
   in MACRO-32. It runs as VAX code, as FTNRTL does: no routine is a Go
   shim. A program calls `JSON$PARSE` once and then asks about the
   parsed items one at a time.
2. **Easy to call from three languages.** FORTRAN, PL/I, and MACRO-32
   call every routine with the declarations that each language's
   programmers already use for LIB$ routines. The definitions are
   supplied for each language (`$JSONDEF`).
3. **Syntax only.** The library accepts every text that RFC 8259 calls
   JSON and refuses every text that it does not. It checks nothing
   else. Whether the document has the right members is for the caller
   to find by navigating it.
4. **The sources as an example.** The library's sources, the procedure
   that builds it, and a sample program in each of MACRO-32, Fortran 95,
   and PL/I are on the system volume in a new subdirectory of
   SYS$EXAMPLES, `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]`.
5. **A guide.** `docs/JSON-LIBRARY.md` shows a VAX/VMS developer how to
   use the library: the routines, the conditions, linking, and a worked
   example in each language. Its examples are run on govax.

## Non-goals

- **Writing JSON.** No routine builds or formats a JSON text. A later
  phase could add that.
- **Changing a parsed document.** The items are read-only.
- **A schema, or any check beyond syntax.**
- **Character set conversion.** A string's bytes are returned as they
  are (Decision 9). Nothing converts between UTF-8 and the DEC
  Multinational character set.
- **A message file.** govax has no MESSAGE utility, and its images
  carry no message sections (DEVIATIONS.md, the Phase 26 entry). The
  texts of the `JSON$_` conditions are in `internal/vmsdef`, as the
  texts of the `HFS$_` conditions are. *(Taken up as Phase 214, planned
  2026-12-30.)*

## The author's specification (2026-12-30)

The author's request, in short. "Please refine these as needed to make
it easy to call from PL/I, Fortran, and of course MACRO-32."

| Routine | What the request says |
|---|---|
| `JSON$PARSE(string, item)` | Parses a string passed by descriptor. Stores a handle, an opaque pointer, in `item`, passed by reference. A parse error sets `item` to null and returns an error code. |
| `JSON$TYPE(item, type)` | Returns the item's type in a byte passed by reference: 0 invalid item pointer, 1 integer, 2 string, 3 boolean, 4 array, 5 object. |
| `JSON$INTEGER(item, value)` | Returns an integer item's value in a 32-bit integer. An error if the item is not an integer. |
| `JSON$STRING(item, value [, len])` | Returns a string item's value through a string descriptor, and its length in a 32-bit integer if `len` is passed. |
| `JSON$BOOLEAN(item, value)` | Returns a boolean item's value in a byte. |
| `JSON$ELEMENT(item, index, element)` | Returns an array's element as a new item. An error if the item is not an array or the index is invalid. |
| `JSON$MEMBER(item, key, element)` | Returns an object's member as a new item. An error if the item is not an object or the key is invalid. |

The image is `JSONRTL.EXE` in SYS$SHARE. The guide is
`docs/JSON-LIBRARY.md`. The source is in a new subdirectory of
SYS$EXAMPLES, with a sample program in PL/I, Fortran 95, and MACRO.

## Survey (2026-12-30)

*Checked* in the code and the manuals on 2026-12-30.

### S.1 How govax builds and ships a MACRO-32 library

FTNRTL and PLIGRTL are the models (`internal/ftnrtl`, `internal/plirtl`).
Each package holds the MACRO sources, a LINK options file, and the
committed image. `internal/rtlbuild` assembles and links them in
memory, reproducibly, and treats any assembler warning or linker
message as an error. A generator (`mkftnrtl`) writes the image under
`go generate`, and `TestCommittedImage` in the build package fails when
the image and the sources disagree. `internal/buildver` gives the
stamping rule. `rtlbuild.Library.MacroLibrary` lets the modules of a
library share a macro source of their own, which is searched before the
system macros.

Each library starts with a transfer vector, one entry for each routine
at an offset that never changes. A new routine goes at the end and
raises the minor number of GSMATCH.

An image reaches a running system three ways, and JSONRTL needs all
three:

- `internal/sysvol` copies it to SYS$SHARE and its sources to a
  directory of the system volume (`files.go`: `Directories`, and a
  loop per package). DCLSHR's sources are in
  `[SYSTEM.SYSHLP.EXAMPLES.DCLSHR]` with BUILDDCLSHR.COM and a
  README.TXT, the model for this phase's directory.
- `internal/builtinimage` carries the image inside govax, so that RUN
  and LINK find it when the volume has no copy. Its table gives a
  prefix for each image (`FTN$`, `PLIG$`, `DCL$`).
- A release build compresses the embedded files: a package that embeds
  files has `embed_files.go` and `embed_zip.go`, and an entry in the
  `targets` of `internal/embedzip/gen` (`TestTargetsComplete`).

A test runs the shipped build procedure in a whole system
(`internal/dclshr`'s `TestBuildProcedure`).

### S.2 How a program finds the library

LINK asks each built-in image about a name that starts with the image's
prefix (`dclcmd/linksource.go`, `builtinSource`), reading the image
that the locator finds: a logical name, SYS$SHARE, the host, and last
the built-in copy. So a row for JSONRTL with the prefix `JSON$` lets
`$ LINK PROGRAM` resolve the routines with no options file, as it
resolves FTN$ and HFS$ routines. A linked program records the image's
name and each entry's offset. The image activator finds JSONRTL the
same way at RUN.

LINK supports `UNIVERSAL=` (`internal/link/options.go`), so the image
can also export constants.

### S.3 How each language passes arguments

| | FORTRAN | PL/I | MACRO-32 |
|---|---|---|---|
| A number | by reference | by reference; a mismatched type passes a dummy argument, and the routine's result is lost | `PUSHAL` |
| A string | by descriptor, class S, fixed length | `CHARACTER(*)`: class S. `CHARACTER(*) VARYING`: class VS | any class |
| An omitted argument | `F(A,,B)` passes a longword 0; fewer arguments shorten the list | `OPTIONS(VARIABLE)`: the same two forms | a 0, or a shorter list |
| A handle | `INTEGER*4` | `POINTER` | `.LONG` |
| A function value | `INTEGER*4 JSON$PARSE`, R0 | `RETURNS(FIXED BINARY(31))` | R0 |
| A byte | `BYTE`, `LOGICAL*1` | `FIXED BINARY(7)`, `BIT(1) ALIGNED` | `.BYTE` |

Sources: FORTRAN-MANUAL.md ("Arguments"), PLI-MANUAL.md section 7.9.

Three facts shape the interface:

- **Omitted arguments come in two forms.** A routine with an optional
  argument tests the argument count and then tests the address for 0.
- **A fixed-length string cannot report its own length.** A FORTRAN
  `CHARACTER*40` result is padded with blanks, so `len` is how a
  FORTRAN program learns the length. A PL/I VARYING string and a MACRO
  dynamic string carry their length.
- **A declared width must match.** A longword written to a byte
  variable overruns it. A byte written to a longword variable leaves 3
  bytes unset. In PL/I, an argument whose type differs from the
  declared parameter is passed as a dummy, so the caller's variable is
  never written. The definitions that the phase ships therefore matter
  more than the width that is chosen.

### S.4 Definitions and messages

HFSRTL is the model for a library that govax adds to VMS
(`internal/vmsdef/hfsdefs.go`, `hfsmessages.go`, `defmodules.go`):

- Its constants and conditions are in `vmsdef`, in one family, and
  `DefinitionFamilies` makes them the module `$HFSDEF`. `go generate
  ./internal/bootdata` puts the macro in STARLET.MLB. FORSYSDEF.TLB
  gets a module that also declares each routine `INTEGER*4` and
  `EXTERNAL` (`internal/fortran/sysdef`). PLIGSYSDEF.TLB gets `$HFSDEF`
  and a module for each routine with its ENTRY declaration
  (`internal/pli/sysdef/hfs.go`).
- Its conditions have a facility number of their own, one that DIGITAL
  left for other software (bit 27 set). The numbers taken are GOVAX
  `0xFFF`, HFS `0xFFE`, FORT `0xFFD`, PLIG `0xFFC`, SMI `0xFFB`, and
  DISKQUOTA `0xFFA`.
- Where a failure means what a VMS condition means, HFSRTL returns the
  VMS condition. Its routines return a status and never signal.

### S.5 What a MACRO routine can call

Each of these is in LIBRTL on VMS 7.1 and is implemented in govax
(`internal/librtl`):

| Routine | Use |
|---|---|
| `LIB$CREATE_VM_ZONE`, `LIB$GET_VM`, `LIB$DELETE_VM_ZONE` | a zone for each parsed document, deleted in one call |
| `LIB$ANALYZE_SDESC` (and its JSB entry `_R2`) | the length and address of an input string of any class |
| `LIB$SCOPY_R_DX` | a result copied to a descriptor of any class: padded for class S, allocated for class D, the length set for class VS; `LIB$_STRTRU` when it truncates |
| `OTS$CVT_T_D` | a number's text converted to D_floating |

The instruction PROBER tests whether a caller's address can be read,
without a fault (`internal/cpu/misc.go`).

An image's user stack is 20 pages by default and grows on demand
(`corevms/userstack.go`).

### S.6 JSON, and what the request leaves open

RFC 8259 defines a JSON text as one value with optional white space
around it. A value is an object, an array, a number, a string, `true`,
`false`, or `null`. A number may have a fraction and an exponent. A
string may hold escapes, among them `\uXXXX`.

The request's interface cannot yet express every valid text, and a
caller cannot yet do everything that navigation needs:

1. **`null` has no type.** `[null]` is valid JSON, so the element needs
   a type code.
2. **Numbers that are not 32-bit integers.** `1.5`, `1E6`, and
   `3000000000` are valid JSON.
3. **No way to release a document.** A parse allocates memory.
4. **No count.** A caller cannot learn how many elements an array has
   except by asking for elements until one fails.
5. **No way to list an object's keys.** A caller that does not know the
   keys in advance cannot visit the members.
6. **No place for the position of a syntax error.**
7. **The index base** of `JSON$ELEMENT` is not stated.
8. **Duplicate keys**, which RFC 8259 allows, need a rule.
9. **`\uXXXX`** needs a rule for the bytes that it produces.
10. **A JSON file.** The request speaks of processing a JSON file, and
    `JSON$PARSE` takes a string. A descriptor limits a string to 65,535
    bytes, and a text file comes as records.

## Proposed decisions

### The library

1. **Pure MACRO-32, VAX code.** No XFC, no Go shim. The library calls
   only LIBRTL routines and (for `JSON$PARSE_FILE`) RMS services that
   VMS 7.1 has, so the sources also assemble and link on VMS. The
   package is `internal/jsonrtl`, laid out as `internal/ftnrtl` is:
   `src/`, `jsonrtl.opt`, `buildjsonrtl.com`, the committed
   `jsonrtl.exe`, `build/`, and `mkjsonrtl/`.
2. **Modules.** `json_vector.mar` (the transfer vector, with the guide
   to reading the sources), `json_parse.mar` (the parser),
   `json_text.mar` (strings and numbers), `json_query.mar` (the
   routines that read an item), `json_file.mar` (`JSON$PARSE_FILE`), and
   `jsonmac.mar`, the macros that the modules share: `$JSONDEF`, the
   public definitions, and `$JSNDEF`, the layout of an item. The
   sources are commented for a reader who is learning MACRO-32 and how
   a VMS library is written.
3. **Found without an options file.** A row in
   `builtinimage.Images`, prefix `JSON$`. GSMATCH is `LEQUAL,1,0`.
4. **The routines return a condition value and never signal**, as
   HFSRTL's do. Every routine is a function with a CALLS entry, so
   FORTRAN writes `STS = JSON$PARSE(TEXT, ITEM)`.
5. **Reentrant.** The image has no writable data. Each parse has its
   own memory, so two documents, or an AST and the main program, do not
   interfere.

### Memory and handles

6. **A zone for each document.** `JSON$PARSE` creates a VM zone and
   allocates every item, string, and table from it. `JSON$FREE` deletes
   the zone. Nothing else is allocated. A failed parse deletes its zone
   before it returns. (Subtask 5: the zone's extend size is fitted to
   the text, so that a small document takes a page or two.)
7. **An item is the address of a block** in that zone, a longword. The
   item that `JSON$ELEMENT`, `JSON$MEMBER`, or `JSON$PARSE` returns is
   passed back by reference: `INTEGER*4` in FORTRAN, `POINTER` in PL/I.
   An element's item is part of its document. It needs no release of
   its own, and it is invalid once the document is freed.
8. **An invalid item is detected, not trusted.** Every routine tests
   the handle before it uses it: 0 is refused; PROBER tests that the
   block can be read; and the block's first longword must be the
   block's own address combined with a fixed value. A handle that fails
   returns `JSON$_INVITEM`, never an access violation. The test cannot
   catch every stale handle after `JSON$FREE` (the memory may still be
   there), and the guide says so. `JSON$FREE` clears the caller's
   handle.

### What is parsed

9. **Strings are bytes.** A string item holds the bytes between the
   quotes, with the escapes decoded. Bytes of 128 and above pass
   through unchanged and are not checked as UTF-8. `\uXXXX` becomes the
   UTF-8 form of the character, so that an escaped character and the
   same character written directly give the same bytes. A surrogate
   pair becomes one character of 4 bytes. A surrogate with no partner
   becomes U+FFFD, as Go's decoder does. `\u0000` is a NUL byte: strings
   are counted, not terminated. An unescaped control character below 32
   is a syntax error, as RFC 8259 requires. (Question 5.)
10. **Numbers keep their text.** A number with no fraction and no
    exponent whose value fits in 32 bits is an integer item. Every
    other number is a real item. Each number item keeps the characters
    that were written, and `JSON$STRING` returns them, so a caller can
    convert a number that fits no VAX type by any means it likes.
    Nothing is refused for its size: `1E400` parses. (Question 3.)
11. **`null` is a type**, code 6. (Question 3.)
12. **Any value at the top level**, with white space on either side.
    Trailing blanks, such as those of a FORTRAN `CHARACTER` variable,
    are white space. An empty or blank string is a syntax error.
    Anything after the value but white space is a syntax error.
13. **Duplicate keys: the last one is the member.** `JSON$MEMBER`
    returns the last member with the key, which is the rule of Go's
    decoder and of JavaScript. `JSON$COUNT` and `JSON$KEY` still show
    every member that was written.
14. **Keys are compared byte for byte.** Case matters, and so do
    trailing blanks: a FORTRAN program passes `KEY(1:N)` or a constant.
15. **No recursion.** The parser keeps the open arrays and objects as a
    chain through the items themselves, so the depth of nesting is
    limited by memory and not by the stack. A program cannot make the
    parser overrun its stack with a deeply nested text.
16. **Limits.** A text passed to `JSON$PARSE` has at most 65,535 bytes,
    the limit of a descriptor. Memory is the only other limit
    (`LIB$_INSVIRMEM`).

### The interface

17. **Indexes start at 1**, as FORTRAN and PL/I subscripts and the
    positions of the STR$ routines do. (Question 2.)
18. **Outputs are longwords.** `type`, the boolean `value`, `count`,
    and `len` are 32-bit integers, as most output arguments of LIB$
    routines are. A FORTRAN program declares them `INTEGER` and
    `LOGICAL` with no length, and a PL/I program `FIXED BINARY(31)`. A
    boolean is written as 1 or 0. The request asks for bytes here.
    (Question 1.)
19. **Additions to the request**: `JSON$FREE`, `JSON$COUNT`,
    `JSON$KEY`, `JSON$REAL`, an optional `position` on `JSON$PARSE`,
    and `JSON$PARSE_FILE` (Question 4). `JSON$ELEMENT` also accepts an
    object, and returns the value of member `index`, so that
    `JSON$COUNT`, `JSON$KEY`, and `JSON$ELEMENT` visit an object in the
    order written.
20. **One table of definitions, with a copy for the sources.**
    `internal/vmsdef` has the `JSON$K_` type codes, the `JSON$_`
    conditions, their messages, and the list of routines, as it has
    HFSRTL's. From it come `$JSONDEF` in STARLET.MLB, FORSYSDEF.TLB (the
    constants and each routine as an `INTEGER*4` function), and
    PLIGSYSDEF.TLB (the constants, and a module with the ENTRY
    declaration of each routine). The library's own `jsonmac.mar`
    defines the same names, so that its source directory is complete
    without govax's STARLET. A test holds the two to each other.
21. **VMS conditions where they fit.** Success is `SS$_NORMAL`. A
    truncated result is `LIB$_STRTRU`. Memory is `LIB$_INSVIRMEM`, a
    wrong argument count `LIB$_WRONUMARG`, a bad descriptor
    `LIB$_INVSTRDES`, a file error the RMS condition. The JSON
    facility's own conditions are in the table below, facility number
    `0xFF9`, the next number below DISKQUOTA's.

## The refined interface

Every routine returns a condition value in R0. A string is passed by
descriptor and everything else by reference. An argument in brackets
may be omitted, by a 0 or by a shorter list.

| Routine | Effect |
|---|---|
| `JSON$PARSE(string, item [, position])` | Parses the text. Stores the document's root item in `item`. On an error, `item` is 0, and `position` receives the number of the character, from 1, at which the text stopped being JSON. |
| `JSON$PARSE_FILE(filespec, item [, line [, column]])` | Parses a text file of any length, its records joined by line ends (a stream's bytes as they are). A name with no type gets `.JSON`. Blanks at the end of the name are ignored (subtask 9). On a syntax error, `line` and `column` locate it, both from 1. |
| `JSON$FREE(item)` | Releases a document. `item` must be a root item. It is set to 0. |
| `JSON$TYPE(item, type)` | Stores the type code. For an invalid item, stores `JSON$K_INVALID` and returns `JSON$_INVITEM`. |
| `JSON$INTEGER(item, value)` | Stores the value of an integer item. |
| `JSON$REAL(item, value)` | Stores the value of a real or integer item as D_floating. `JSON$_NUMRANGE` if it does not fit. |
| `JSON$BOOLEAN(item, value)` | Stores 1 for `true` and 0 for `false`. |
| `JSON$STRING(item, value [, len])` | Copies the bytes of a string item, or the text of a number item, to `value`. `len` receives the whole length, even when `value` is shorter and the status is `LIB$_STRTRU`. |
| `JSON$COUNT(item, count)` | Stores the number of elements of an array or members of an object. |
| `JSON$ELEMENT(item, index, element)` | Stores the item of element `index` of an array, or of the value of member `index` of an object. |
| `JSON$KEY(item, index, key [, len])` | Copies the key of member `index` of an object, as `JSON$STRING` copies a string. |
| `JSON$MEMBER(item, key, element)` | Stores the item of the member of an object that has the key. `JSON$_NOMEMBER` if there is none. |

| Type code | Value | |
|---|---|---|
| `JSON$K_INVALID` | 0 | not an item |
| `JSON$K_INTEGER` | 1 | a number that is a 32-bit integer |
| `JSON$K_STRING` | 2 | |
| `JSON$K_BOOLEAN` | 3 | |
| `JSON$K_ARRAY` | 4 | |
| `JSON$K_OBJECT` | 5 | |
| `JSON$K_NULL` | 6 | added |
| `JSON$K_REAL` | 7 | added: any other number |

| Condition | Severity | Text (proposed) | Returned by |
|---|---|---|---|
| `JSON$_SYNTAX` | E | text is not valid JSON | the parse routines |
| `JSON$_INVITEM` | E | invalid JSON item | every routine that takes an item |
| `JSON$_WRONGTYPE` | E | JSON item is not of the requested type | the routines that read a value |
| `JSON$_BADINDEX` | E | index is outside the array or object | `JSON$ELEMENT`, `JSON$KEY` |
| `JSON$_NOMEMBER` | W | object has no member with that key | `JSON$MEMBER` |
| `JSON$_NUMRANGE` | E | number is outside the range of the requested type | `JSON$REAL` |

`JSON$_NOMEMBER` is a warning because a missing member is an answer
that a caller expects, as `STR$_NOMATCH` is. Its low bit is clear, so
`IF (.NOT. STS)` still takes it as a failure.

A FORTRAN caller, as the guide will show it:

```fortran
      INCLUDE '($JSONDEF)'
      INTEGER*4 STS, DOC, PORT, N
      STS = JSON$PARSE('{"host":"vax1","port":8080}', DOC)
      IF (.NOT. STS) CALL LIB$STOP(%VAL(STS))
      STS = JSON$MEMBER(DOC, 'port', PORT)
      STS = JSON$INTEGER(PORT, N)
      STS = JSON$FREE(DOC)
```

## An item's block

The layout is `$JSNDEF`'s, private to the library, and is settled in
subtask 2. The plan is six longwords:

| Field | Holds |
|---|---|
| `JSN$L_CHECK` | the block's address combined with a fixed value (Decision 8) |
| `JSN$B_TYPE` | the type code |
| `JSN$L_VALUE` | an integer's value, or 1 or 0 for a boolean |
| `JSN$L_LENGTH` | the length of a string or of a number's text; the count of an array or object |
| `JSN$L_DATA` | the address of the bytes, or of the table of an array or object |
| `JSN$L_LINK` | the parent while it is open, then the next element, until the table is built |

An array's table is a vector of item addresses, built when `]` is
read, so `JSON$ELEMENT` is one index. An object's table is a vector of
pairs, a key item and a value item. `JSON$MEMBER` compares keys from
the last pair to the first (Decision 13). The root's block is
preceded by the document's header, which holds the zone's identifier
for `JSON$FREE`.

## Testing

The library is govax's own, so no VMS output can hold it. Go's
`encoding/json` is the independent model for which texts are valid and
what they hold.

- **A dump program.** `JSONDUMP`, a MACRO program in the tests, parses
  each text of a file and writes the document back in a fixed form by
  calling every query routine. A Go test writes the same form from
  `encoding/json` (numbers read with `UseNumber`, classified by
  Decision 10's rule) and compares. One govax session runs a whole
  file of cases.
- **A corpus**, `testdata/json213`: valid and invalid texts written by
  hand from RFC 8259, each rule of the grammar and each escape, the
  integer boundaries, and the position of each error. Its README says
  what holds the expected output.
- **`TestJSONRandom213`**: random documents and random damage to them,
  compared with the model both for acceptance and for content
  (`GOVAX_JSON_SEED`).
- **Handles**: 0, an odd address, an address in no page, a block that
  is not an item, a freed document, and a non-root item given to
  `JSON$FREE`. Each returns `JSON$_INVITEM` and none faults.
- **Memory**: a loop of parses and frees leaves the process's virtual
  memory where it was. A failed parse leaves nothing.
- **Descriptors**: a result into a FORTRAN fixed string (padded), a
  PL/I VARYING string (class VS), and a MACRO dynamic string (class D).
  A truncated result. Both forms of an omitted argument.
- **The image**: `TestCommittedImage`, and `TestImage` for the vector's
  offsets and GSMATCH. `TestDefinitionsAgree` (Decision 20).
- **What ships**: `TestBuildProcedure` runs BUILDJSONRTL.COM on the
  system volume. `TestSamples` builds and runs the three sample
  programs and compares their output with expected text worked by hand.
  Each example in `docs/JSON-LIBRARY.md` is run by a test.

The tests are in `internal/jsonrtl` and its build package, over
`consoletest.System`, not in the console suite. No subtest runs over 30
seconds.

## Subtasks

1. **The plan** (this document): the survey, the decisions, the
   questions. *(done 2026-12-30)*
2. **The frame.** `internal/jsonrtl` with its vector, `jsonmac.mar`,
   the options file, the build package, the generator, and the
   committed image. `vmsdef`'s JSON definitions and messages, and
   `$JSONDEF` in STARLET.MLB. The rows in `builtinimage`, `sysvol`
   (SYS$SHARE only), and `embedzip/gen`. `JSON$TYPE` and `JSON$FREE`
   alone, and every other entry returning `JSON$_INVITEM`. A MACRO
   program links against the library with no options file and runs.
   *(done 2026-12-30)*
3. **The parser, scalars.** `JSON$PARSE` for numbers, strings, `true`,
   `false`, and `null`, with the zone and the handle check.
   `JSON$INTEGER`, `JSON$BOOLEAN`, `JSON$STRING`, `JSON$REAL`.
   `JSONDUMP` and the first of the corpus. *(done 2026-12-30)*
4. **Arrays and objects.** The parser's chain of open items and the
   tables. `JSON$COUNT`, `JSON$ELEMENT`, `JSON$MEMBER`, `JSON$KEY`. The
   error position. The rest of the corpus. *(done 2026-12-30, in one
   commit with subtask 3)*
5. **The random test and the hard cases**: handles, memory, the
   descriptor classes, omitted arguments, long texts.
   *(done 2026-12-30)*
6. **`JSON$PARSE_FILE`** (if Question 4 is accepted): RMS in MACRO-32,
   records of any length, `line` and `column`. *(done 2026-12-30)*
7. **FORTRAN and PL/I.** `$JSONDEF` in FORSYSDEF.TLB and PLIGSYSDEF.TLB
   and the ENTRY modules. A FORTRAN program and a PL/I program that
   call every routine, in the tests. *(done 2026-12-30)*
8. **The examples directory.** `[SYSTEM.SYSHLP.EXAMPLES.JSON]`: the
   library's sources, JSONRTL.OPT, BUILDJSONRTL.COM, README.TXT, a
   sample JSON file, and the three sample programs, `JSONDEMO.MAR`,
   `JSONDEMO.F90`, and `JSONDEMO.PLI`, each reading the same document
   and printing the same report. `TestBuildProcedure`, `TestSamples`.
   *(done 2026-12-30)*
9. **The guide.** `docs/JSON-LIBRARY.md`, by STYLE-GUIDE.md, with no
   phase numbers in its prose and every example run. A short section in
   USERS-GUIDE.md beside HFSRTL's, linking to it, and the rows of its
   table of the system volume. PLI-MANUAL.md and FORTRAN-MANUAL.md
   where they list the definition modules. *(done 2026-12-30)*
10. **Close-out.** CLAUDE.md's map (`internal/jsonrtl`), PLAN.md's
    summary, DEVIATIONS.md if anything is left open, the Linux run
    (`tools/dockertest/run.sh`), `build -i`, and the checklist for the
    author's hands-on check. *(done 2026-12-30)*
11. **A terminal and a mailbox as the file**, added after the hands-on
    check, which found that VMS reads both through `JSON$PARSE_FILE`
    and govax refused both. The library reads a record-oriented device
    by records, govax's `$OPEN` of a terminal reports the device's
    characteristics, and a probe, `testdata/rms213`, asks VMS what RMS
    does there. The author ran the probe, and govax's `$OPEN` and
    `$READ` of such a device now answer as VMS 7.1's. *(done
    2026-12-30)*

## Questions for the author's review

1. **Longwords or bytes?** The request returns the type and the
   boolean in a byte. Decision 18 proposes longwords for both, because
   `INTEGER` and `LOGICAL` in FORTRAN and `FIXED BINARY(31)` in PL/I
   are what a programmer writes without thinking, and a byte needs
   `BYTE` or `FIXED BINARY(7)` to be right. The case for bytes: a PL/I
   `BIT(1) ALIGNED` variable is a byte, so a byte is the only width
   that lets PL/I receive the boolean as a bit. Either way, the wrong
   declaration fails quietly (survey S.3). Which do you want?
2. **Is the first element 1 or 0?** Decision 17 proposes 1. JSON's own
   world (JavaScript, JSON Pointer) counts from 0.
3. **`null` and real numbers.** A parser that accepts all valid JSON
   needs a type for `null` (Decision 11). Real numbers could be left as
   "a number whose text `JSON$STRING` returns", without `JSON$REAL` and
   without D_floating. Decision 10 proposes both the type and
   `JSON$REAL`, D_floating only: a program compiled `/G_FLOATING`
   converts the text itself. Is that the right size for a simple
   library?
4. **`JSON$PARSE_FILE`.** It is not in the request, but the request
   speaks of processing a JSON file, and without it every caller writes
   the same loop that reads records into a buffer of at most 65,535
   bytes. I recommend it, as subtask 6. Leave it out if the library is
   to stay at parsing strings.
5. **`\uXXXX` as UTF-8** (Decision 9). The other choice is one byte for
   characters below 256, as the DEC Multinational set has them, and a
   substitute for the rest. UTF-8 keeps one rule for escaped and
   unescaped characters, and shows as two or more characters on a VT
   terminal.
6. **The additions** of Decision 19: `JSON$FREE`, `JSON$COUNT`,
   `JSON$KEY`, and the `position` argument. Any to drop or rename?
7. **A build on VMS.** Decision 1 keeps the sources to what VMS 7.1
   has. Do you want to assemble and link the library and the MACRO
   sample on the simh VAX as part of the hands-on check? It would also
   check govax's MACRO and LINK against the real ones. (The FORTRAN and
   PL/I samples can't run there: that VAX has neither compiler.)
8. **HELP.** The guide is a host document. README.TXT in the examples
   directory is what a user at the DCL prompt can read. Do you also
   want a HELP topic for the routines?
9. **How to proceed.** Subtask to subtask with a commit for each,
   stopping at the hands-on check, as in the last phases?

## The author's answers (2026-12-30)

"Accept all your recommendations and run subtask to subtask."

1. Longwords for the type, the boolean, the count, and the length.
2. The first element is 1.
3. `null` is a type, real numbers are a type, and `JSON$REAL` returns
   D_floating.
4. `JSON$PARSE_FILE` is in, as subtask 6.
5. `\uXXXX` becomes UTF-8.
6. `JSON$FREE`, `JSON$COUNT`, `JSON$KEY`, and the `position` argument
   stay, under those names.
7. The sources keep to what VMS 7.1 has. Building the library and the
   MACRO sample on the simh VAX is an item of the author's hands-on
   check.
8. Question 8 had no recommendation. No HELP topic in this phase:
   README.TXT in the examples directory is what a user at the DCL
   prompt reads. A HELP topic is a follow-up if the author wants one.
9. Subtask to subtask, a commit for each, stopping at the hands-on
   check.

## Progress log

### 2026-12-30

**Subtask 1, the plan.** The author's request and the survey above.
Nothing was built. Found along the way:

- LINK already resolves a built-in image's routines by prefix, so no
  options file is needed (S.2).
- `rtlbuild` already lets a library carry its own macros (S.1).
- Facility numbers `0xFFF` down to `0xFFA` are taken (S.4). `0xFF9` is
  proposed and is checked again in subtask 2.
- Unconfirmed, for subtask 2 to check: that LINK looks past a built-in
  image for a `JSON$_` or `JSON$K_` name that the image does not define
  and finds it in `vmsdef.GovaxDefinitions`; otherwise the image
  exports the constants with `UNIVERSAL=`.
- Unconfirmed, for subtask 3 to measure: the cost of a VM zone for each
  document, when a program parses many small texts.

**Subtask 2, the frame.** `internal/jsonrtl`: `src/jsonmac.mar`
(`$JSONDEF`, `$JSNDEF`), `src/json_vector.mar` (twelve entries of 8
bytes, `JSON$PARSE` at 0 to `JSON$PARSE_FILE` at 88, and the guide to
reading the sources), `src/json_query.mar`, `jsonrtl.opt`
(`GSMATCH=LEQUAL,1,0`), the build package and its generator, and the
committed image. `vmsdef` has `jsondefs.go` and `jsonmessages.go`
(facility `0xFF9`, checked free), the family `$JSONDEF`, and the
facility's name. `go generate` put `$JSONDEF` in the system macro
library and, with the constants only, in FORSYSDEF.TLB and
PLIGSYSDEF.TLB (the routines' declarations are subtask 7). The image is
a row of `builtinimage.Images`, a file of SYS$SHARE on the system
volume, and a target of `embedzip/gen`.

- **More than the plan asked.** `json_query.mar` has every query
  routine, not only `JSON$TYPE` and `JSON$FREE`: they are short, and
  writing them with the handle check settled the layout. `JSON$PARSE`
  and `JSON$PARSE_FILE` are stubs that return `JSON$_INVITEM`. Only
  `JSON$TYPE` is run so far. The others are tested in subtasks 3 and 4,
  when there is an item to give them.
- **The layout settled** (`$JSNDEF`). An item is 32 bytes: the check,
  the type, the document's header, the value, the length, the data, and
  the link. The plan's six longwords became seven: each item points at
  its document's header (`JSN$L_DOC`), and `JSON$FREE` clears the
  header's check before it deletes the zone, so every item of a freed
  document fails the handle check for as long as its memory stays in
  place. The header holds its own check, the zone, and the root.
- **LINK looks past the image for a constant** (the plan's first
  unconfirmed item): `builtinSource.Lookup` answers "not found" for a
  name that the image does not define, and the link goes on to
  `vmsdef.GovaxDefinitions`. No `UNIVERSAL=` is needed.
- **Tests.** The build package's `TestCommittedImage`, `TestImage` (each
  name of `vmsdef.JSONRoutines` at 8 times its index), and
  `TestDefinitionsAgree` (the macro file against `vmsdef`, and a message
  for each condition). `internal/jsonrtl`'s `TestFrame`: a MACRO program
  assembled and linked with no options file in a whole system gives
  `JSON$TYPE` the handle 0 and exits with the status, and DCL shows
  `%JSON-E-INVITEM, invalid JSON item`. A system starts in a quarter of
  a second, so the tests can afford one each.

**Subtasks 3 and 4, the parser.** One commit for both: the parser is one
loop, and a scalar at the top level and a scalar in an array take the
same path through it, so there was no honest halfway point.

- **`src/json_parse.mar`**: `JSON$PARSE` and the loop,
  `JSON$$PARSE_TEXT`, which subtask 6's file routine will call too. The
  loop keeps no stack of its own (Decision 15). While an array or an
  object is open, its items are a chain through `JSN$L_LINK`, newest
  first, and `JSN$L_VALUE` of the open container points at the one
  outside it. At the closing bracket the count is known, the vector is
  allocated, and the chain is walked once to fill the vector from its
  end. A text nested 10,000 deep costs memory and no stack.
- **`src/json_text.mar`**: strings and numbers. A string is read twice:
  once to find its closing quote and its decoded length, with the error
  position at the first character that is wrong, and once to decode it
  into a block of exactly that length. A number is scanned by RFC 8259's
  grammar, its text is kept, and its integer value is built with `EMUL`
  as it goes: a number with no fraction and no exponent that does not
  fit 32 bits becomes a real (Decision 10).
- **The error position** is the number of the first character that
  cannot be part of any valid text, counted from 1, and the length plus
  1 when the text ends too soon. That is the offset of Go's
  `json.SyntaxError` for a text with one more character after it, which
  is how the model gets its positions.
- **A defect of the assembler found and fixed**: `CMPB R0,#^A/[/` was
  refused (`BADREG`), because the look ahead for an index took the `[`
  in the character constant for one, and `#^A/,/` ended its operand at
  the comma. The look ahead now steps over a character constant
  (`internal/asm/operand.go`'s `asciiConstantEnd`;
  `TestCharacterConstantOperand`). Real MACRO-32 takes both.
- **The tests' harness** (`dump_test.go`). `testdata/jsondump.mar` is
  the dump program: for each text of a table it prints the status and
  the position, then walks the document with every query routine, one
  line a fact (an integer's value, its text, its D_floating longwords,
  a string's length and its bytes in hexadecimal, a container's count,
  each key, whether `JSON$MEMBER` gives back the same item for that key,
  the refusals at index 0 and count plus 1), and then frees it. The
  texts are a second module, `CASES`, that the test generates as `.BYTE`
  lines, so no text passes through DCL or a file's record format. The
  model writes the same lines from `encoding/json`'s tokens, with
  D_floating worked from the number's text as an exact fraction
  (`dFloating`). `TestModel` holds the model's lines to lines worked by
  hand, so that a mistake shared by the model and the program is not
  the only thing checked.
- **The tests.** `TestScalars` (71 texts), `TestCorpus` (the corpus,
  `testdata/json213`: 134 valid texts against the model; 118 invalid
  ones, each with its position worked by hand, checked against the
  model's position and then against the library's), and `TestRawBytes`
  (strings whose bytes are not UTF-8, which the model cannot judge,
  against lines worked by hand: the bytes come back as they went in,
  and a key of such bytes finds its member). Two of the corpus's
  hand-worked positions were wrong and the model caught them; the
  library agreed with the model from its first run.
- **The frame's other routines**, written in subtask 2 and first run
  here, needed no change.
- **A full run** after subtask 2 had two failures. Console's
  `TestLink_libraryLogicalNames` counts LINK's sources, and JSONRTL is
  one more: its counts are raised. Multitest's `TestBrowserEDT167Oracle`
  lost one of the page's modules to Chrome's `ERR_NETWORK_CHANGED`,
  passed alone, and is in FLAKY-TESTS.md.
- **Moved to subtask 5**: the cost of a zone for each document, measured
  with the memory test.

**Subtask 5, the random test and the hard cases.** Five tests, and two
changes to the library that they asked for.

- **`TestJSONRandom213`** (`random_test.go`). Text n is made from the
  seed n: a random document, with every escape, surrogates paired and
  not, integers within a few of 2**31 and 2**32, long fractions, and
  exponents past both ends of D_floating. A text with an even number is
  ASCII alone and is damaged one to three times (a byte taken out, put
  in, replaced, the text cut short, two bytes exchanged), since a
  damaged text needs a model and Go's decoder replaces bytes that are
  not UTF-8. Every text goes to the dump program and is held to the
  model, accepted or refused, with its position or its whole content. A
  run is 600 texts in 0.3 seconds. `GOVAX_JSON_SEED=n` starts at text n
  and `GOVAX_JSON_RANDOM=n` makes n texts. 60,000 texts from seed 1,000
  passed (35,200 of them JSON, 217,289 lines of items compared), and the
  library needed no change. The model did: an exponent of ten digits is
  JSON, and `big.Rat` refuses it, so `dFloating` settles such a number
  from its exponent alone.
- **`TestHandles`**. Ten routines are each given thirteen numbers that
  are not items: 0, an odd address, an even one that is no longword's,
  an address in no page of P0, `C0000000`, `FFFFFFFC`, 32 bytes of
  zeros, an item's bytes copied elsewhere, the copy with its check made
  right and no document, with a document in no page, and with a
  document of zeros, and the root and an element of a freed document.
  All 130 calls return `JSON$_INVITEM`. `JSON$FREE` of an element
  returns it too, and leaves the handle and the document as they were.
- **`TestMemory`**. Two thousand rounds of three documents, two held at
  a time and freed out of order, leave the first free address of P0
  (`JPI$_FREP0VA`) where it was. So do two thousand parses of a text
  that is wrong at its last character.
- **A zone fitted to its text** (the first change). The cost of a zone
  for each document, left to measure since subtask 1: in time, little
  (28 microseconds of the host for a parse and a free of `{"a":1}`,
  both zone calls included); in memory, too much. A zone takes its
  pages some at a time, 16 by default, so the smallest document held
  8,192 bytes, and a program that kept a thousand small documents would
  have used up its page file quota. `JSON$$PARSE_TEXT` now gives
  `LIB$CREATE_VM_ZONE` an extend size of one page and one more for each
  256 characters of the text, up to 64. `TestMemory` holds 4,000 small
  documents at once.
- **`TestNoMemory`**. The program takes every page that
  `LIB$GET_VM_PAGE` will give. With none left, `JSON$PARSE` returns
  `LIB$_INSVIRMEM` and no item. With 64 pages given back, arrays of 1,
  14, 27, and so on to 1,990 elements are parsed: 54 fit, the other 100
  are refused for memory with no item, the outcome changes once, and
  the largest array that fit fits again afterwards, so a parse that
  runs out part way gives back what it had. (A program whose first use
  of the run-time library's memory comes when none is left gets
  `LIB$_INSVIRMEM` from `LIB$CREATE_VM_ZONE` whatever is given back
  later; the test parses once first.)
- **`TestStrings`**. `JSON$STRING` and `JSON$KEY` into a fixed-length
  string of 16 (filled with blanks) and of 4 (`LIB$_STRTRU`, and `len`
  still 10), a varying string of 16 and of 4 (its length set), and a
  dynamic string (allocated, and made shorter by the next call); into a
  descriptor of no class (`LIB$_INVSTRDES`). `JSON$MEMBER` by a fixed,
  a varying, and a dynamic key, and by `name` with four blanks after
  it, which is no key (`JSON$_NOMEMBER`, element 0). `JSON$PARSE` of a
  varying and a dynamic text. The optional arguments left out both
  ways: a shorter list, and an address of 0. Every routine with one
  argument too few (`LIB$_WRONUMARG`), and eight calls with an item of
  the wrong type (`JSON$_WRONGTYPE`).
- **One variable as item and element** (the second change).
  `JSON$ELEMENT(item, 1, item)` is how a program walks down, and it
  failed with `JSON$_INVITEM`: the routine cleared the element before
  it read the item. `JSON$ELEMENT`, `JSON$MEMBER`, and `JSON$TYPE` now
  read the item first. `TestStrings` and `TestLongTexts` both pass one
  variable.
- **`TestLongTexts`**. A string of 65,533 bytes read into a dynamic
  string; arrays nested 30,000 deep, walked down 29,999 steps; an error
  at character 65,535 and one at 65,536, where a text of 65,535
  characters ends too soon; a number of 60,000 digits (a real,
  `JSON$_NUMRANGE` from `JSON$REAL`, its text whole from
  `JSON$STRING`); two keys of 30,000 bytes that differ in the last; and
  an array of 65,535 bytes against the model.
- **Where a process's memory ends**: a govax process has about 16,360
  pages for the library's pool (PGFLQUOTA). The largest of these
  documents, the array of 65,535 bytes, has 32,767 items of 32 bytes,
  a number's text for each, and a vector of 131,068 bytes: about 2,800
  pages.

**Subtask 6, `JSON$PARSE_FILE`.** `src/json_file.mar`:
`JSON$PARSE_FILE(filespec, item [, line [, column]])`.

- **RMS from a shared image.** The image has no writable data, so the
  FAB and the RAB are built in the routine's frame, 176 bytes with its
  other storage. The file is opened to read with others reading
  (`FAB$M_SHRGET`), and a name with no type gets `.JSON`.
- **Two ways to read**, which the plan did not foresee. The plan was
  `$GET`, a record a line. But a JSON file from another system is often
  one line, far longer than the 32,767 bytes of RMS's longest record,
  and `$GET` cannot return it. So the file is opened for records or
  blocks (`FAB$M_BRO`), and the stream is connected by what `$OPEN`
  says of its record format:
  - `STREAM_LF`, `UNDEFINED`, and fixed-length records of 512 bytes (a
    file copied block for block, before anyone sets its attributes) are
    read with `$READ`, 63 blocks at a time. Their bytes are the text.
    The zeros that fill the last block are dropped: a zero byte is
    nowhere valid in JSON, so dropping them at the end loses nothing.
  - Every other format is read with `$GET`. A line feed goes between
    one record and the next, and none after the last, so a text that
    ends too soon has its error one past the end of the last line and
    not on a line that the file does not have.
- **A byte order mark** (`EF BB BF`) at the start is passed over. RFC
  8259 lets a parser do so, files from other systems have one, and the
  column of an error on line 1 does not count it. `JSON$PARSE` does not
  pass one over: its text is the program's own.
- **The text's block** is 65,536 bytes from `LIB$GET_VM` and doubles
  whenever fewer than 32,768 are free, the text moving with `MOVC3`
  65,535 bytes at a time. It is freed before the routine returns,
  whatever happens. The parser already took a text of any length: it
  keeps addresses and longword lengths, and copies bytes in loops.
- **The line and the column** are counted only when there is an error:
  the line is 1 and the line feeds before the character, and the column
  is how far it is past the last of them, from 1. Both are 0 if the
  routine fails for another reason.
- **The status** is `JSON$PARSE`'s, or RMS's own for a file that cannot
  be opened or read (`RMS$_FNF`, `RMS$_DNF`); `RMS$_FNM` for a name of
  more than 255 characters, which a FAB cannot hold.
- **Host files are not reached.** A VAX program's RMS reads files on
  volumes only, in govax as on VMS. COPY brings a host file to a
  volume; the guide says what kind of file that makes (subtask 9).
- **Unconfirmed**, for the hands-on check's VMS build: that `$OPEN`
  with `FAB$M_BRO` is accepted for a terminal or a mailbox, as govax
  accepts it. If VMS refuses, the routine opens for `FAB$M_GET` alone
  and opens again for blocks when the format asks.
  *(Settled 2026-12-30: VMS 7.1 read a terminal and a mailbox through
  the routine at the author's simh VAX. "After the hands-on check"
  below.)*
- **Tests** (`file_test.go`). The dump program takes a case whose first
  byte is 1 as a file's name, calls `JSON$PARSE_FILE`, and prints the
  line and the column. `TestParseFile` holds 19 files to the model:
  files of records (among them 9,000 lines, whose error is on line
  9,003, and a file whose first two records are empty), fixed-length
  records of 20 bytes made by CONVERT, a `STREAM_LF` file made by
  CONVERT, and one line of 150,000 bytes as 512-byte records, as
  `STREAM_LF`, and as `UNDEFINED` (SET FILE/ATTRIBUTE), lines that end
  with CR LF, and a byte order mark; nine lines and columns are worked
  by hand as well. `TestParseFileErrors`: a file and a directory that
  are not there, a name of 300 characters, a descriptor of no class, one
  argument, the line and the column left out each way, and 200 rounds
  of a good file, a bad one, and a missing one that leave memory where
  it was. `TestParseFileInput`: SYS$INPUT in a command procedure, whose
  lines after RUN are the text.

**Subtask 7, FORTRAN and PL/I.** The declarations, and a program in
each language that calls every routine.

- **FORTRAN.** FORSYSDEF's `$JSONDEF` now declares each routine an
  `INTEGER*4` function in an `EXTERNAL` statement after its 15
  constants (`fortran/sysdef`'s `jsonRoutineLines`, from
  `vmsdef.JSONRoutines`), so a program under `IMPLICIT NONE` needs only
  `INCLUDE '($JSONDEF)'`.
- **PL/I.** PLIGSYSDEF has a module for each routine (`pli/sysdef`'s
  `json.go`), `%INCLUDE JSON$PARSE;` and so on, beside `$JSONDEF`'s
  `%REPLACE`s. Every routine with an optional argument is
  `OPTIONS(VARIABLE)`.
- **Which string a PL/I program passes** was the one thing to settle.
  The compiler passes a VARYING variable to a `CHARACTER(*)` parameter
  as a copy, with `%PLIG-W-DUMMYARG`, so a result written there would
  be lost. A string that a routine writes (`JSON$STRING`'s value,
  `JSON$KEY`'s key) is therefore declared `CHARACTER(*) VARYING`: the
  program passes a VARYING variable, by a class VS descriptor, and the
  routine sets its length, which is how a PL/I program wants a string
  of a length it does not know. A string that a routine reads (a text,
  a key, a file's name) is `CHARACTER(*)`: a constant or a fixed-length
  string, or a VARYING variable in parentheses, which makes it an
  expression and its copy silent. A fixed-length variable for a result
  draws the compiler's warning.
- **Tests.** `TestJSONCalls` in each compiler's `sysdef` package
  compiles calls of every routine with no message, and `TestJSONModules`
  holds two PL/I modules to their text and the list to the vector's
  order. `internal/jsonrtl`'s `TestFortran` (a Fortran 90 program in
  free form) and `TestPLI` each parse a text with an error and a file
  with an error, read a file's document member by member by type, a
  member by key and an element by index with one variable as item and
  element, a string too long for its variable (`LIB$_STRTRU`, by
  value), an integer as a real, a number's text, a missing member, a
  key with blanks after it, a wrong type, a bad index, and a freed
  item. Both print the same 20 lines, worked by hand, except where
  FORTRAN's fixed-length string shows its blanks.
- **Nothing in the library changed.** The descriptor classes were
  already tested from MACRO (`TestStrings`).

**Subtask 8, the examples directory.**
`SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]` holds 14 files
(`jsonrtl.ExampleFiles`, shipped by `sysvol`): the library's six
sources, JSONRTL.OPT, BUILDJSONRTL.COM, README.TXT, SAMPLE.JSON, the
sample program as JSONDEMO.MAR, JSONDEMO.F90, and JSONDEMO.PLI, and
JSONDEMO.COM. The examples are `internal/jsonrtl/examples/`.

- **BUILDJSONRTL.COM** is no longer a placeholder. It builds in the
  directory that it is in: the macro library from JSONMAC.MAR, the five
  modules, the link by JSONRTL.OPT; it deletes the objects and the macro
  library, and with INSTALL copies the image to SYS$SHARE.
  `TestBuildProcedure` runs it, compares the image's sections with the
  committed image's (`consoletest.SameSections`), and runs the MACRO
  sample with the installed copy.
- **The sample program** reads SAMPLE.JSON, three computer systems, and
  prints a report: two strings of the document, the count of an array,
  a line for each system (a string, an integer, a real, a boolean, an
  array of strings appended to the line, a member that only one system
  has, tested for with `JSON$_NOMEMBER`), a total of the reals, the keys
  and types of an object's members by index, and the sum of an array
  parsed from a text in the program. Each of the three programs uses
  all twelve routines and ends with the status of a call that fails, so
  DCL shows its message; a syntax error prints its line and column
  first. The three print the same 18 lines, which the tests hold in a
  list worked by hand (`TestSamples`, each built as README.TXT says to
  build one; `TestSampleProcedure`, JSONDEMO.COM, which builds and runs
  them in the default directory with the logical name SAMPLE defined in
  user mode for each run and leaves nothing behind).
- **What the three languages needed.** MACRO: macros for the three
  calls made most, fixed-length strings, a disk's name written into the
  rest of the line through a descriptor of the rest, the number's own
  text for "1.0", and the total by `MULD3` and `CVTRDL`. FORTRAN:
  internal procedures CHECK and TYPE_NAME, the line built in a
  CHARACTER variable, `json$string(disk, text(used+2:), length)`.
  PL/I: VARYING strings, `PUT EDIT`, and two findings: `SYS$EXIT` is
  declared a function, so `CALL SYS$EXIT` is `%PLIG-E-NOTSUBROUT` and
  the program assigns its value; and an integer with no blanks before
  it is `TRIM(CHARACTER(VALUE))`. Both are in the program's comments,
  and both go in the guide.
- **README.TXT** lists the routines in a line or two each, the files,
  and how to run the samples and build the library.
  `TestExampleFiles` holds its lists to the directory.
- **No defect of govax's** came up: the MACRO and FORTRAN programs ran
  as first written, apart from branch ranges.

**Subtask 9, the guide.** `docs/JSON-LIBRARY.md`, in 12 sections: a
first program, the concepts (items, types, status values, arguments,
documents), the JSON that is accepted, a reference section for each
routine, the conditions, a section for each language, files, memory and
limits, the sample programs, and the sources.

- **Every program in the guide is run.** A comment before a block
  (`<!-- example NAME.EXT -->`, `<!-- output NAME -->`,
  `<!-- file NAME.EXT -->`, `<!-- report -->`), which a rendered page
  does not show, marks what `internal/jsonrtl`'s `TestGuideExamples`
  reads from the guide itself: it writes the files, compiles and links
  each program with no message allowed, runs it, and compares what it
  prints with the block that the guide shows. The guide has six
  programs: the first program in Fortran, PL/I, and MACRO-32; FORTRAN's
  strings (a result that fits, `LIB$_STRTRU`, a key with blanks after
  it); a syntax error's position; and a program that prints a document
  of unknown structure by calling itself, in Fortran and in PL/I, both
  printing the same nine lines. `TestGuideFacts` holds the guide's
  tables to `vmsdef`: a section for each routine, each type code's
  value, each condition's value and message, and the samples' report.
  A changed output in the guide fails the test (tried).
- **A refinement the guide turned up.** A FORTRAN program that passed a
  file's name in a CHARACTER variable got `RMS$_FNM`: the variable's
  blanks went to RMS as part of the name. `JSON$PARSE_FILE` now drops
  the blanks at the end of the name before it judges the length, as
  `JSON$PARSE` takes a text's blanks for white space. `TestParseFileErrors`
  has three cases more (a name with blanks after it, a short name in a
  variable of 300, a name of blanks only, which is the file `.JSON`).
- **A host file.** A program's RMS reads no host file, so the guide
  says to COPY one to a volume. `TestParseFileFromHost` does that with
  a line of 70,000 characters: COPY makes a stream-LF file, which the
  routine reads by blocks.
- **STARTUP.COM installs JSONRTL**, as it installs FTNRTL, PLIGRTL,
  and DCLSHR, so that an image installed with privileges may use it
  (`TestStartupInstallsSharedImages`).
- **The other documents.** USERS-GUIDE.md: "The JSON library
  (JSONRTL)" after HFSRTL's section, with a table of the routines and a
  link to the guide; `JSONRTL.EXE` in the table of the system volume;
  a row in Appendix E's table of what is rebuilt from source; the
  startup list; the guide named beside the other manuals.
  FORTRAN-MANUAL.md and PLI-MANUAL.md name `$JSONDEF` where they name
  `$HFSDEF`, and MACRO32-MANUAL.md lists it among the definition
  macros. README.md names the guide. README.TXT in the examples
  directory was brought to STYLE-GUIDE.md's word choices.
- The guide's links were resolved against its headings, and its prose
  checked for the style guide's listed words and for semicolons.

**Subtask 10, the close-out.**

- **A session at a real govax**, a scratch system with a scratch home
  directory, ran the checklist's commands before the author does. It
  found one fault: JSONDEMO.COM deleted every version of JSONDEMO.OBJ
  and JSONDEMO.EXE in the default directory, and so a JSONDEMO that the
  user had built there by hand. It now deletes the versions that it
  made (`;0`), and `TestSampleProcedure` starts with files of those
  names and finds them untouched.
- **The documents.** CLAUDE.md (the phase, `internal/jsonrtl` in the
  map and in the `go generate` list, the guide among the documents) and
  PLAN.md (the row and "The JSON library"). DEVIATIONS.md has nothing
  new: the library is govax's own, so no behavior of VMS is at stake.
- **The runs.** `go vet ./...` is clean, and golangci-lint on the
  packages that the phase wrote or changed. The full `go test ./...`
  failed in one test, `TestMS203VMSReels` (multitest), with
  `-RMS-F-FUL, device full`: the test writes four files of about 1,380
  blocks to its system volume, an RD51 with some 5,650 blocks free
  before this phase, and the examples directory's 200 blocks and the
  image's 14 left 5,450, which is 62 too few. The fault was the test's
  margin, not a flake: it now deletes each wanted file once it has
  been compared, and needs three files' room. With that the suite
  passes on macOS, and on Linux (`tools/dockertest/run.sh`, all 136
  packages with tests).
- **The author's hands-on check** passed the same day, the sources
  built and run on the simh VAX included ("The author's hands-on
  check").

## The author's hands-on check

**Result (2026-12-30):** the author ran the check, step 7 included: the
content was copied to the simh VAX and run there. Everything ran
without error, as expected. The author reported no finding for the
sources, the samples, or the guide.

The tests run every routine and every program. What they cannot judge
is whether the guide and the samples serve a VAX/VMS developer who
meets the library for the first time. Each step has the answer that a
scratch govax gave 2026-12-30.

1. **The directory.** `DIRECTORY SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]`
   lists 14 files. `TYPE` its README.TXT: is it enough for a user at
   the DCL prompt who has not seen the guide? `INSTALL LIST
   SYS$SHARE:JSONRTL` shows the image `Open Hdr Shar`.
2. **The samples.** In a directory of your own on a volume,
   `@SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO`. It prints "JSONDEMO in
   MACRO-32:", "JSONDEMO in Fortran 90:", and "JSONDEMO in PL/I:", each
   followed by the same 18 lines (the guide's section 11 shows them),
   and leaves nothing in the directory. `@...JSONDEMO PLI` runs one.
3. **One sample by hand**, as README.TXT says: `COPY
   SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO.F90,SAMPLE.JSON []`,
   `FORTRAN JSONDEMO`, `LINK JSONDEMO`, `RUN JSONDEMO`. Then damage
   your copy of SAMPLE.JSON with EDT and run again:
   - the comma removed after `"updated": "1985-06-01"`: `SAMPLE.JSON is
     not JSON at line 4, column 3`, which is the next member's key, the
     first character that cannot follow, then `%JSON-E-SYNTAX, text is
     not valid JSON`;
   - the member "site" renamed: `%JSON-W-NOMEMBER, object has no member
     with that key`;
   - `"year": 1977` made `"year": "1977"`: the report's first two
     lines, then `%JSON-E-WRONGTYPE, JSON item is not of the requested
     type`;
   - the file deleted: `%RMS-E-FNF, file not found`.
4. **A JSON file of your own from the host.** `COPY "~/some.json"
   CONFIG.JSON` (DIRECTORY/FULL shows `Stream_LF`), then the program
   WALK.F90 or WALKP.PLI from section 6 or 7 of `docs/JSON-LIBRARY.md`,
   pasted into a file with EDT or copied from the host. It prints every
   value of the file, indented. A large file (megabytes, one long line)
   is worth a try for the time it takes.
5. **The library rebuilt.** `@SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]BUILDJSONRTL
   INSTALL` prints `JSONRTL.EXE built`, and `DIRECTORY
   SYS$SHARE:JSONRTL.EXE` shows versions 2 and 1. Run a sample again,
   then `DELETE SYS$SHARE:JSONRTL.EXE;2`.
6. **The reading.** `docs/JSON-LIBRARY.md` from the top, and the
   comments of JSONDEMO.MAR, JSONDEMO.F90, and JSONDEMO.PLI: is the
   level right, is anything missing that you looked for, and does the
   interface read well in each language (the PL/I rule for strings in
   section 7 is the one that needed the most explaining)? The sources
   of the library (JSON_PARSE.MAR first) are meant to be read too.
7. **Optional, at the simh VAX.** The library uses only VMS's routines
   (the LIB$ zone routines, `LIB$ANALYZE_SDESC`, `LIB$SCOPY_R_DX`,
   `OTS$CVT_T_D`, RMS), so its sources should build on VMS 7.1 with
   real MACRO and LINK. This is untried. Copy JSONMAC.MAR, the five
   JSON_*.MAR, JSONRTL.OPT, BUILDJSONRTL.COM, JSONDEMO.MAR, and
   SAMPLE.JSON there and run `@BUILDJSONRTL`. For the sample, make the
   macro library again (`LIBRARY/CREATE/MACRO JSONMAC JSONMAC`, which
   the procedure deletes), `MACRO JSONDEMO+JSONMAC/LIBRARY`, `DEFINE
   JSONRTL` as the image's full name, and `LINK JSONDEMO,SYS$INPUT/OPTIONS`
   with the line `JSONRTL/SHARE`. Whatever real MACRO or LINK refuses
   is a finding for the sources. One rule is unconfirmed there:
   `JSON$PARSE_FILE` opens with `FAB$M_BRO`, which VMS may refuse for
   a terminal or a mailbox as SYS$INPUT. *(Settled the same day:
   VMS read both. "After the hands-on check" below.)*

## After the hands-on check: a terminal and a mailbox (subtask 11)

The log of subtask 6 left one rule unconfirmed: whether VMS's `$OPEN`
takes `FAB$M_BRO` for a terminal or a mailbox. The author settled it at
the simh VAX (2026-12-30): JSONDEMO with the logical name SAMPLE
pointing to the terminal, the sample JSON typed in, ran without error,
and so did JSONDEMO reading the JSON through a mailbox.

**govax refused both.** The same session at a scratch govax ended in
`%RMS-F-IOP, operation invalid for file organization or device`. The
cause was not `FAB$M_BRO`, which govax's `$OPEN` and `$CONNECT` take:

- The library's FAB is zero but for its name and access, so
  `FAB$B_RFM` is 0, which is `FAB$C_UDF`, when `$OPEN` is called.
- govax's `$OPEN` of a terminal or a mailbox leaves `FAB$B_RFM` as it
  was given (for a terminal's process-permanent file that is VMS 7.1's
  own answer, `rms/ppfaccess.go`).
- The library took 0 for a file with no record format, asked for
  blocks (`RAB$M_BIO`), and govax's `$READ` refuses a device that has
  none.

What VMS did at the same point is not known from the author's runs:
either its `$OPEN` stored a record format, or its `$READ` reads a
terminal's line and a mailbox's message. Two fixes hold whichever it
is:

- **The library** asks what kind of device it has opened. `$OPEN`
  reports the device's characteristics in `FAB$L_DEV`, and a
  record-oriented device (`DEV$V_REC`: a terminal, a mailbox, the null
  device) is read by records whatever its record format
  (`json_file.mar`). The image changed, so the author's copy at the VAX
  is one change behind: the path that worked there is no longer the
  one that the library takes for these devices, though `$GET` of a
  terminal or a mailbox is the plainest RMS there is.
- **govax's RMS.** `$OPEN` of the process's terminal by its name
  (`TT:`) stored nothing in `FAB$L_DEV` and `FAB$L_SDC`, where the RMS
  Reference makes them outputs of every `$OPEN`. It stores the
  terminal's characteristics now, `0C040007`, the value that VMS 7.1
  reported for its console (`rms/open.go`). A mailbox, the null device,
  and a terminal opened as SYS$INPUT had theirs already.

**Tests.** `internal/jsonrtl`'s `TestParseFileDevices`: a mailbox with
three messages and an end of file, parsed by its logical name; what
`$OPEN` of `TT:` stores; and a terminal with nothing typed, which is a
text with nothing in it (a syntax error at line 1, column 1) and no
longer `RMS$_IOP`. multitest's `TestJSONTerminal213`: a user logs in,
builds JSONDEMO, defines SAMPLE as `TT:`, runs it, types SAMPLE.JSON's
lines and Ctrl/Z, and gets the report. It fails with `RMS$_IOP`
without the two fixes (tried). The guide's section 9 says how a
terminal and a mailbox are read.

**The probe**, `testdata/rms213` (its README has the cases): RM213, a
MACRO program, opens a mailbox, `NL:`, `TT:`, and SYS$INPUT as the
library does, shows each field of the FAB that `$OPEN` stored (a first
open with fields that no device has shows which are stored), and reads
three times by `$GET` or by `RAB$M_BIO` and `$READ`. At govax every
`$READ` of these devices is `RMS$_IOP`, and the record format is left
as given. multitest's `TestRMS213Oracle` runs the probe at govax and
will hold each case to VMS's capture; until the capture is there it
skips. `govax probe --check testdata/rms213` passes.

**The probe's run (2026-12-30).** The author ran it on VMS 7.1 at the
simh VAX: 10 cases, all passed, the capture `vax/rms213.capture`. Its
README lists every answer. Both of the two possibilities are true:

- **`$OPEN` stores the file attributes.** For a mailbox, `NL:`, `TT:`,
  and SYS$INPUT, VMS stored a record format of `FAB$C_VAR`, a sequential
  organization, a maximum record size of 0, and a fixed control size of
  0 (2 for SYS$INPUT), over whatever the FAB held, and left the record
  attributes alone. This is why the library worked at the VAX before
  its change: the format was not 0 after `$OPEN`, so it read by records.
  An older probe had seen the 2 for a mailbox (`testdata/mp/probe3`,
  3.1), but its FAB came from `$FAB`, whose default is the same value.
- **`$READ` reads the device.** At `TT:` it is a line, with a STV of 0,
  and Ctrl/Z is a line of no characters, never an end of file. At `NL:`
  it is `RMS$_EOF`. At the mailbox it is `RMS$_SYS` with `SS$_MBTOOSML`,
  the driver's answer to a read of 512 bytes from a mailbox of 256. At
  SYS$INPUT it is `RMS$_IOP`, as govax had it.
- `$GET` of a mailbox's message stores the writer's PID in `RAB$L_STV`.

**govax changed to match**, each answer as VMS's:

- `$OPEN` of a terminal by its name, of a record device, and of a
  process-permanent file stores the file attributes
  (`rms/recdevice.go`'s `storeDeviceFormat`, `ppfaccess.go`'s
  `indirectOpened`). `$CREATE` is as it was: the probe did not ask.
- `$READ` on a stream that was connected for blocks on a terminal or a
  record device (`rms/deviceread.go`): the terminal's line, the null
  device's end, the mailbox driver's refusal of a read longer than its
  largest message.
- `$GET` of a mailbox's message stores the writer's PID
  (`rms.SenderRecordDevice`, corevms's `recordDevice.Sender`).
- **TYPE.EXE** took a file of variable-length records with no carriage
  control for one whose records follow each other on a line, as VMS's
  TYPE shows such a file. A terminal, a mailbox, and SYS$INPUT report
  those attributes now, so TYPE of a procedure's data lines joined
  them (the full suite's `TestTypeImageOracles` found it). TYPE asks
  the FAB's device characteristics too: only a file-oriented device
  (`DEV$M_FOD`) is shown that way. The stream of a procedure's data
  lines, which is a file's, reports a carriage return a record at
  `$OPEN`, as `$DISPLAY` reports it.
- `internal/rms`'s `deviceread_test.go` has each rule as a unit test.
  `TestRMS213Oracle` holds every case to the capture with no listed
  difference. It takes out the channel number in `FAB$L_STV` after
  `$OPEN` (govax stores 0) and the PID, and compares IB whole, because
  its keys were typed ahead at the VAX.

The library keeps its own check of the device's characteristics. With
the record format stored it is no longer what decides, but at a
terminal a read by blocks never ends, so the check is worth its one
instruction.

Chosen without VMS, and unconfirmed: `$READ` of a mailbox with a
buffer that the mailbox allows (a message, then `RMS$_EOF` at the
end-of-file message); `$READ` of a terminal whose line is gone
(`RMS$_EOF`, so that a program's loop ends); `$WRITE` to any of these
devices (`RMS$_IOP`); and what `$CREATE` stores for them.

## Where things stand

All ten subtasks of the plan are done (2026-12-30), and the author's
hands-on check passed the same day, at govax and at the simh VAX.
Subtask 11 was done the same day, its probe run at the VAX and govax
held to it.

Follow-ups, none of them started:

- **A HELP topic** for the routines (Question 8), if the author wants
  one. README.TXT is what a user at the DCL prompt has now.
- **The library rebuilt at the VAX** with subtask 11's change, and
  JSONDEMO run there again with SAMPLE a terminal and a mailbox: the
  author's copy is the one before the change.
- **Host files.** `JSON$PARSE_FILE` reads volume files only, as any VAX
  program's RMS does. Reading a host file would need HFSRTL, which
  would tie the library to govax.
- **Whole numbers beyond 32 bits** are real items, read as D_floating
  or as their text. A routine that returns a quadword would be an
  addition at the end of the vector.
- **Writing JSON** was not asked for. The library only reads.
- **RELEASE.md** names the library when the next release's notes are
  written.
