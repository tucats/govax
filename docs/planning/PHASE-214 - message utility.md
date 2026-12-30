# Phase 214 — The Message utility, message sections, and SET MESSAGE

**Status:** planned 2026-12-30, at the author's request, and done the
same day: subtasks 1 to 13, with the two probes run by the author at
the simh VAX. The author added FTNRTL and PLIGRTL to the phase while
the plan was being written ("The author's request") and answered "yes
to all" to the plan's questions ("The author's answers"). The author's
hands-on check passed the same day, with files that govax made used at
the simh VAX ("The author's hands-on check" below), which finished the
phase. "Where things stand" is the follow-up list.

## Goal

A library or a program on govax defines its own messages the way a VMS
program does: in a message source file, compiled by the MESSAGE command,
linked into the image. The message services find the text there.

1. **The MESSAGE command.** `MESSAGE file` compiles a message source
   file (`.MSG`) into an object module, as the VMS Message utility does:
   the same source language, the same qualifiers, the same global
   symbols.
2. **Message sections in images.** LINK puts the compiled messages in
   the image. When the image is activated, `$GETMSG` searches its
   message sections first, and the sections of each shareable image
   that it is linked with.
3. **SET MESSAGE.** `SET MESSAGE file` gives the process a message file
   of its own, which is searched second. `SET MESSAGE/NOFACILITY` and
   the other three qualifiers choose the fields of a message that the
   process displays.
4. **The search order of VMS.** `$GETMSG`, `$PUTMSG`, `LIB$SIGNAL`,
   `F$MESSAGE`, and DCL at the end of an image all find a message in
   the same three places, in the VMS order: the image, the process
   message file, the system message file.
5. **Compatible files.** A message source file that govax compiles
   also compiles on VMS, with the same condition values. An image that
   VMS linked with a message section shows its messages on govax.

### The milestone

The messages of JSONRTL and HFSRTL are written as message source files.
`go generate` compiles them with the new utility and links them into
`JSONRTL.EXE` and `HFSRTL.EXE`. The hand-written tables
`vmsdef.jsonMessages` and `vmsdef.hfsMessages` are removed.

- A program that is linked with either library shows the library's
  messages through `$PUTMSG` and `LIB$SIGNAL`, with nothing but the
  link to make that happen.
- DCL shows the message of a status that such an image exits with.
- `SET MESSAGE SYS$MESSAGE:JSONMSG` makes the JSON messages available
  to `F$MESSAGE` and to DCL when no image that holds them is running.
- The sources ship with the libraries, and the build procedures run
  MESSAGE. The JSON sources still build on the simh VAX, now with the
  VMS Message utility compiling the same `.MSG` file.

### The FORTRAN and PL/I libraries

After the milestone, and part of the phase: the run-time messages of
FTNRTL (the FOR facility, 72 messages) and of PLIGRTL (the PLI
facility, 129 messages) are written as message source files, compiled
by the same utility, and linked into `FTNRTL.EXE` and `PLIGRTL.EXE`.
The tables `vmsdef.forMessages` and `vmsdef.pliMessages` are removed.
Wherever one of the two libraries produces a message's text by any
other means, it is changed to use the message services, where that is
possible.

## Non-goals

- **The system message file as a file.** The texts of the system
  facilities (SYSTEM, RMS, CLI, LIB, and the rest) stay in `vmsdef`,
  which stands for `SYS$MESSAGE:SYSMSG.EXE`. Nothing in this phase
  builds a SYSMSG.EXE.
- **The messages of the Go utilities.** BACKUP, MOUNT, ANALYZE, and the
  other commands that Go code runs keep their texts in `vmsdef`. On VMS
  each has a message section in its image or a file in SYS$MESSAGE.
  Moving them is possible once this phase is done, and is not part of
  it.
- **The compilers' own messages.** The FORTRAN and PLI commands are Go
  commands, and their diagnostics (the FORT and PLIG facilities) stay
  where they are, as the other Go utilities' do. The libraries that
  compiled programs run with are in the phase.
- **Message languages.** VMS has a default message language for a
  process (`CTL$GB_DEFLANG` in the Internals book). The 1993 manual
  gives the Message utility no qualifier for it. govax has one
  language.
- **Help Message** (`HELP/MESSAGE`, the MSGHLP database).

## The author's request (2026-12-30)

In short: the JSON library showed that govax needs a proper VMS-style
message facility, so that a library can add its own messages to the
ones that a program can expect. Today govax "cheats" by pulling such
messages into its internal tables. A user who creates a new shareable
library should be able to include messages in it. The author has
little experience with how this works on VMS, and asked for a phase
that surveys it, finds what documentation is needed, probes the simh
VAX, and then provides a mechanism that suits govax. The milestone is
the one above: JSONRTL's and HFSRTL's messages as VMS message files,
compiled with the new MESSAGE utility, available by linking the
libraries, shown by `$PUTMSG` and `LIB$SIGNAL` as VMS shows them, with
SET MESSAGE for DCL's reporting of image completion.

**Added the same day**, while the plan was being written: "PL/I and
FORTRAN runtime library messages should be constructed using the new
MESSAGE compiler and integrated into the RTL files so message output
from them is generated via the VMS message mechanisms where possible."
The first draft of this plan had those two libraries as a follow-up.
They are now in the goal, in Decision 19, and in subtask 10.

## Survey (2026-12-30)

### S.1 How messages work on VMS

A condition value is a longword: a severity in bits 0 to 2, a message
number in bits 3 to 15, a facility number in bits 16 to 27, and control
bits above. Bit 15 marks a message that belongs to its facility, and
bit 27 a facility that is not DIGITAL's. A message is the text that
goes with a value, shown as `%FACILITY-S-IDENT, text`.

VMS keeps messages in three places, and `$GETMSG` searches them in this
order (the System Services manual; section 30.2.1 of *VAX/VMS Internals
and Data Structures*; the DCL Dictionary under SET MESSAGE):

1. **The message sections of the running image.** A program's messages
   are compiled into an object module and linked into the image, or
   into a shareable image that the program is linked with. The image
   activator makes each message section known to `$GETMSG` when it
   activates the image, and image rundown forgets them.
2. **The process message file.** `SET MESSAGE file` maps a message file
   into the process, where it stays until `SET MESSAGE/DELETE` or
   another SET MESSAGE with a file. A process has at most one: a new
   file replaces the old one.
3. **The system message file**, `SYS$MESSAGE:SYSMSG.EXE`, mapped into
   system space when the system starts.

If no place has the message, `$GETMSG` returns `SS$_MSGNOTFND` and a
stand-in text.

The consequence that matters most to a user: a program's own messages
are found **while the program runs**. After it exits, its sections are
gone. `F$MESSAGE` of its exit status then finds nothing, unless SET
MESSAGE has named a file that holds the message. That is what SET
MESSAGE's file parameter is for.

**Making the messages** (the 1993 *Command Definition, Librarian, and
Message Utilities Manual*, part 3):

```
$ MESSAGE TESTMSG              ! TESTMSG.MSG to TESTMSG.OBJ
$ LINK TEST+TESTMSG            ! the messages are in TEST.EXE
```

The object module holds the message data and a global symbol for each
message, whose value is the condition value. A program names the symbol
(`EXTERNAL MSG_SYNTAX`) and LINK resolves it.

**A message file** for SET MESSAGE is the same object module linked
alone as a shareable image. The manual calls it a nonexecutable message
file:

```
$ MESSAGE/NOSYMBOLS COBOLMSG
$ LINK/SHAREABLE=SYS$MESSAGE:COBOLMF COBOLMSG.OBJ
```

**A message pointer** lets an image name a message file in place of
holding the text. `MESSAGE/FILE_NAME=COBOLMF` writes an object module
that has the symbols and the file's name and no text. `$GETMSG` maps
the named file from SYS$MESSAGE the first time that it needs a message
from it (section 30.2.1.3 of the Internals book). The texts can then
change without a relink.

### S.2 The message source language

The 1993 manual defines it completely. The statements:

| Statement | What it does |
|---|---|
| `.TITLE modname [title]` | The object module's name, and the listing's title |
| `.IDENT string` | The object module's identification |
| `.FACILITY name,number [/PREFIX=p] [/SHARED] [/SYSTEM]` | Starts a facility. The name has up to 9 characters. The number is 1 to 2047. |
| `.SEVERITY level` | The severity of the definitions that follow: SUCCESS, INFORMATIONAL, WARNING, ERROR, SEVERE, or FATAL |
| `.BASE number` | The message number of the next definition. Numbers start at 1 and may not exceed 4095. |
| `name <text> [/FAO_COUNT=n] [/IDENTIFICATION=id] [/USER_VALUE=n] [/severity]` | A message definition. The text is delimited by angle brackets or quotation marks, has up to 255 bytes, and stays on one line. |
| `.LITERAL symbol[=value],...` | Global symbols with values from expressions |
| `.PAGE` | A page break in the listing |
| `.END` | Ends the facility's messages |

- The message symbol is the prefix followed by the definition's name.
  The default prefix is the facility name and an underscore, or the
  facility name and `$_` with `/SYSTEM`. The prefix and the name
  together have at most 31 characters.
- Without `/SYSTEM`, the utility sets the customer bit (bit 27) in each
  value. Without `/SHARED`, it sets the facility-specific bit (bit 15).
  Both qualifiers are "reserved for use by Digital".
- `.FACILITY` also defines `name$_FACILITY`, the facility number.
- Expressions have the radix operators `^X`, `^O`, and `^D`, symbols,
  `+ - * /`, the shift operator `@`, and parentheses.
- A comment starts with an exclamation point. A statement other than
  `.TITLE` and a message's text may continue on the next line after a
  hyphen.
- `/USER_VALUE` is a number from 0 to 255 that `$GETMSG` returns in the
  third byte of its `outadr` argument. govax's `$GETMSG` stores 0
  there today, because no message that it has defines one.

The command's qualifiers are `/FILE_NAME=file`, `/LIST[=file]`,
`/OBJECT[=file]`, `/[NO]SYMBOLS`, and `/[NO]TEXT`. Several input files
separated by commas or plus signs are compiled as one. The default file
type is `.MSG`.

**The milestone's two files fit the language as it stands.** The JSON
facility is `0xFF9`, which is 2041 with the customer bit: `.FACILITY
JSON,2041 /PREFIX=JSON$_`. HFS is `0xFFE`, which is 2046. Each message
keeps the value that it has today, so no program, definition library,
or document changes.

### S.3 The documents: what is on hand, and what is missing

On hand, and enough for everything that a user sees:

| Document | What it settles |
|---|---|
| *OpenVMS Command Definition, Librarian, and Message Utilities Manual* (AA-PV6DA-TK, May 1993), part 3 | The source language, the command and its qualifiers, pointer files, the worked examples |
| *OpenVMS DCL Dictionary* 7.3-1, SET MESSAGE | The command, its five qualifiers, the search order, "the old file is removed and the new file is added" |
| VSI system services text, `$GETMSG` and `$PUTMSG` | The search order, `outadr`'s four bytes, the stand-in text |
| *VAX/VMS Internals and Data Structures*, sections 9.4, 21.1, 21.3, 30.2, and appendix B.1.29 | How the activator registers message sections, how SET MESSAGE maps a file, how `$GETMSG` searches a section, the privileged library vector's layout |
| VSI *Linker Utility Manual* | The VEC program section attribute; `ISD$M_VECTOR`, "a vectored section, either a message section or a privileged library vector"; LINK sets PROTECT with it |

Missing, and no manual that the project may use has it, as far as this
survey found:

- **The layout of a message section**: the bytes of the vector, the
  index, the facility names, and the message records. The Internals
  book says only that the section has an index that `$GETMSG` searches
  with a binary search, and that an indirect section holds a file
  specification where the text would be.
- **What the object module looks like**: the program sections that the
  utility writes, their names and attributes, and how the symbols are
  defined.
- **The listing's format**, and the utility's own diagnostics.

These come from the probe (S.5). No VMS source and no definition
library is needed for them, and none is to be opened.

Worth finding, not required: the *OpenVMS Programming Concepts Manual*
(its condition-handling chapter has a section on the Message utility
and on signaling with one's own messages), and an older *VAX/VMS
Message Utility Reference Manual*, if the author has one, for anything
that the 1993 edition dropped.

One caution about the Internals book. Its text describes "VAX/VMS
Version 3.0" mechanisms in section 30.2, and VMS 7.1 may differ in
detail (the count of 41 sections, the P1 vector's form). govax copies
none of those details blindly: what a program can see is probed.

### S.4 What govax has today

**The lookup.** Every message text is in a Go map in `internal/vmsdef`.
`vmsdef.LookupMessage` tries eighteen maps in turn: the generated
system file, the utilities' tables, and govax's own facilities, the
last two of which are `hfsMessages` and `jsonMessages`. There is no
other place.

| Who asks | Through |
|---|---|
| `$GETMSG`, `$PUTMSG`, and everything above them (`LIB$SIGNAL`'s last-chance output, `LIB$SYS_GETMSG`, traceback, the debugger) | `corevms/message.go`'s `messageFor`, three callers |
| `F$MESSAGE`, and DCL's text for a status | `dclshell/dclstatus.go`'s `messageParts` and `statusText` (the latter through `Environment.StatusText` when a process has one) |
| Go commands, for their own messages | `vmsdef.LookupMessage` and `vmsdef.FormatMessage` directly (BACKUP, SYSMAN, AUTHORIZE, RMS's cause lines, `hfs.Error`) |

So the service path has one function to change. The Go commands are a
separate matter (S.6).

**The message flags.** `$GETMSG` and `$PUTMSG` honor the four flag bits
that a caller passes. A caller that passes none gets all four, always.
There is no process default: `F$ENVIRONMENT("MESSAGE")` returns the
constant `/FACILITY/SEVERITY/IDENTIFICATION/TEXT`, `JPI$_MSGMASK` is
defined and unanswered, and `SET MESSAGE` is not in the grammar (it is
`%DCL-W-IVKEYW`).

**LINK.** The VEC program section attribute is read, sorted last among
a cluster's sections, and marks its image section protected
(`link/pass2.go`, held to `testdata/link82`'s C29). LINK does not set
`ISD$V_VECTOR` (bit 17) in the image section descriptor. ANALYZE/IMAGE
already names that bit when it prints a descriptor.

**The image activator** (`machine/image.go`) reads each image section
descriptor of the main image and of every shareable image, and keeps an
image control block for each. It keeps no notion of a vectored section.
The control blocks are dropped at image rundown, which is where a list
of message sections belongs.

**Building the libraries.** `rtlbuild.Build` assembles the MACRO
modules that an options file names and links them. JSONRTL is built by
`internal/jsonrtl/mkjsonrtl`, and HFSRTL with the other shim images by
`internal/rtlimage`. A message module would be one more object module
in each link, from a compiler that Go code can call at `go generate`
time.

**The FORTRAN and PL/I libraries.** FTNRTL signals the `FOR$_`
conditions and PLIGRTL the `PLI$_` conditions. Both are VAX code, and
both already report through `LIB$SIGNAL` and `$PUTMSG`
(`plirtl_condition.mar` builds message vectors itself). Their texts
are `vmsdef.forMessages` (72, VMS 7.1's texts as its `$GETMSG`
returned them, `testdata/for80`) and `vmsdef.pliMessages` (129, the
numbers and FAO counts from `testdata/pli127`, most texts govax's
own). So the text is the only thing that moves: once `$GETMSG`
searches the libraries' sections, the libraries need no change to show
a message. FOR is facility 24 and PLI is facility 30, DIGITAL's
numbers, with the customer bit clear. Their source files therefore
need `.FACILITY`'s `/SYSTEM` qualifier.

**Definitions.** The `JSON$_` and `HFS$_` values are constants in
`vmsdef` (`jsondefs.go`, `hfsdefs.go`). From them come `$JSONDEF` and
`$HFSDEF` in the system macro library, FORSYSDEF, and PLIGSYSDEF. VMS
has both forms too (`$LIBDEF` and the symbols of a message module), so
both stay. They must not be able to disagree.

**The system volume** has no `SYS$MESSAGE` and no `[SYSTEM.SYSMSG]`
directory.

**DEVIATIONS.md** lists the gap in two entries: Phase 26's
"`$GETMSG`/`$PUTMSG` simplifications" and Phase 174's note that
`R08.COM`'s `SET MESSAGE/NOFACILITY` is refused. Phase 213's doc names
"a message file" as a non-goal for the same reason.

### S.5 What the probe must settle

The documents leave these open. Each is a case, or a group of cases,
for the simh VAX. The probes use only message files of govax's own
writing, compiled and linked by the VMS tools.

**The files that the utility and LINK make** (probe `msg214`):

- The object module from a small source: ANALYZE/OBJECT, and the file
  itself brought back. Its program sections, their attributes, the
  symbols, and the identification.
- The image from `LINK main+msg`, and the message file from
  `LINK/SHAREABLE msg`: the full map, ANALYZE/IMAGE (which flags the
  section has), and the files brought back. The layout of the section
  is read from these files and from DUMP.
- The same for `/NOSYMBOLS`, `/NOTEXT`, and `/FILE_NAME`.
- A source that uses every statement and qualifier of S.2, with a
  listing: the values of the symbols, `name$_FACILITY`, `.LITERAL`
  with each operator, `.BASE`, `/IDENTIFICATION`, `/USER_VALUE`, two
  facilities in one file, `/SYSTEM` and `/SHARED`.
- Sources with errors, one to a case: the utility's diagnostics, its
  exit status, and whether an object module is written. The limits: a
  facility name of 10 characters, a number of 0 and of 2048, a message
  number over 4095, a text of 256 bytes, a symbol of 32 characters, a
  message with no severity, a duplicate name.

**The services and DCL** (probe `msg214b`, a program in MACRO-32 that
is a foreign command, as the recent probes are):

- `$GETMSG` for a message of the image, with each combination of
  flags, and what `outadr` receives.
- `$PUTMSG` and `LIB$SIGNAL` with FAO arguments, and a message with
  none.
- The image exits with one of its own conditions. What DCL shows then,
  and what `F$MESSAGE($STATUS)` shows afterwards. This settles whether
  DCL shows the exit status while the image's sections are still
  known.
- A shareable image that holds the messages, and a main program linked
  with it that holds none.
- The same value defined in two places with different texts: two
  modules of one image, the image and the process file, the process
  file and the system file. Which one wins.
- `SET MESSAGE file`: a file that is not there, a file that is not an
  image, an image with no message section, an executable image that
  has one. A second file. `/DELETE`, and `/DELETE` with none in
  effect.
- The four field qualifiers: on DCL's own messages, on a utility's, on
  `$PUTMSG` with no flags, on `F$MESSAGE`, on an image's exit. All of
  facility, severity, and identification suppressed (the manual says
  that `$PUTMSG` then capitalizes the text). `/NOTEXT` alone.
  `F$ENVIRONMENT("MESSAGE")` and `F$GETJPI("","MSGMASK")` after each.
- What a subprocess inherits from SPAWN: the flags, the file, both,
  or neither.
- A value whose facility a section names and whose message number it
  lacks: which facility name the stand-in text shows.
- Where VMS keeps the messages of its own run-time libraries.
  `F$MESSAGE` of a FOR, PLI, MTH, OTS, STR, and LIB value at DCL with
  no image running, and `$GETMSG` of the same values from a program
  that is linked with FORRTL and from one that is not. This says
  whether a FORTRAN program's exit status still has its text once the
  program is gone, which govax then copies (Decision 19).

**Pointer files** (the same probe or a third, `msg214c`): an image with
a pointer to a file in SYS$MESSAGE and to one elsewhere, the target
missing, the target replaced between two runs.

A second round is likely, as it was for most phases: the first shows
the format, and questions come from reading it.

### S.6 What makes this harder on govax than on VMS

**Go commands are not images.** On VMS, TYPE is an image, and its
messages come through `$PUTMSG` from its own sections. On govax many
commands are Go code that formats a line and writes it. About 130
places write a `%FAC-S-IDENT` line directly (73 in `dclcmd`), besides
the failures that travel as `vmserrors` values and are shown by DCL.
Two things follow.

- *The field qualifiers.* The DCL Dictionary's own example is TYPE's
  message under `SET MESSAGE/NOIDENTIFICATION`. For govax to match, a
  Go command's message must pass through the process's flags. The
  failures that DCL shows have one place where that can happen. The
  lines that commands print themselves do not, yet.
- *The HFS messages.* Go code reports `HFS$_ISDIR` (the Go TYPE's
  fallback, `hfs.Error`). When the table leaves `vmsdef`, that code
  still needs the text. It stands for an image that would be linked
  with HFSRTL.

PLAN.md's candidate phase "Go commands on an image's footing" is the
full answer to both. This phase needs a smaller one (Decisions 9 and
12).

**A service is Go inside one instruction.** VMS's `$GETMSG` walks a
vector in P1 and searches sections in the process's memory. govax's
rule (CLAUDE.md, the machine) is that a service does not follow lists
in a program's memory without bounds, and does not need to touch
pages that may fault. A message section is read-only data that is
known completely when the image is activated, so it can be read once,
then.

**Files that anyone can supply.** A message section arrives in an
image, or in the file that SET MESSAGE names, and Go code parses it.
That is the subject of SECURITY.md's Survey 2: every size, count, and
offset is checked, and the parser is fuzzed.

## Proposed decisions

### The utility

1. **MESSAGE is a Go command**, as MACRO, LINK, and LIBRARY are: a
   method of `dclcmd.Context`, a verb in CONSOLE.DCL, and `govax
   message` on the host's command line. It is not an image.
2. **A package of its own, `internal/message`**, plain Go that knows
   nothing of the machine, DCL, or RMS: the source language (parser,
   expressions, diagnostics), the compiled messages, the object module
   writer, and the listing. `go generate` calls it for the four libraries'
   message files, and `dclcmd` calls it for the command.
3. **The source language is the 1993 manual's, whole**: every statement
   and qualifier of S.2, with the limits that the manual gives and the
   diagnostics that the probe shows. Where neither settles a rule,
   govax chooses and the phase doc logs it as unconfirmed.
4. **The object module is ordinary object language** that govax's LINK
   reads with no special case: the program sections that the VMS
   utility writes, by the same names and attributes, with the same
   global symbols. A module that VMS compiled links on govax. A module
   that govax compiled is sent to the VAX in a later probe round and
   linked there.

### The format

5. **A message section is byte for byte what VMS makes of the same
   source**, so that a VMS image's messages show on govax and a govax
   message file works under SET MESSAGE on VMS. The layout is written
   down in `docs/planning/MESSAGE-FORMAT.md`, a clean-room
   specification as TAPE-FORMAT.md is, from the probe's files and
   nothing else.
6. **One reader and one writer, `internal/message/section`**, a leaf:
   bytes to a table of messages and back. Every size and offset is
   checked against the section's length. It is fuzzed, and its tests
   are the probe's sections.

### LINK and the activator

7. **LINK marks a vectored section** (`ISD$V_VECTOR`) where VMS's LINK
   does, which the probe's ANALYZE/IMAGE shows. A message object
   linked alone with `/SHAREABLE` gives a message file. Nothing else
   in LINK is expected to change.
8. **The activator reads message sections once, when it activates an
   image**, from the image's bytes, into a list that the image's
   control block holds: the main image's, then each shareable image's,
   in activation order, and those of an image that
   `LIB$FIND_IMAGE_SYMBOL` activates later. Image rundown drops the
   list with the control blocks. The section is mapped as any image
   section is, so a program that looks at its own address space sees
   it, but `$GETMSG` reads the list, not the memory.

   govax builds no vector of JSB instructions in P1. A program that
   reads `CTL$GL_GETMSG` finds nothing there. This is a difference from
   VMS that no documented interface shows, and DEVIATIONS.md gets it.

### The lookup

9. **One function finds a message for a process**, in
   `corevms/message.go`: the image's sections, the process message
   file, the system tables of `vmsdef`. `messageFor` calls it, and so
   does DCL (`messageParts`, through the process's environment), so
   `$GETMSG`, `$PUTMSG`, `LIB$SIGNAL`, traceback, the debugger,
   `F$MESSAGE`, and DCL's report of an image's end agree.

   A Go command that reports a condition of a library that it stands
   linked with (HFS, for TYPE's fallback and `hfs.Error`) finds the
   text in the compiled section of that library, which is embedded in
   govax with the library's image. No hand-written table is left.
10. **`$GETMSG` returns the user value** in `outadr`, from the message
    that it found.
11. **Pointer files are in the phase**, after the milestone: `MESSAGE
    /FILE_NAME`, the indirect section, and `$GETMSG` opening the named
    file the first time that a message needs it. The file is opened
    with the process's own access and never with an installed image's
    privileges. The second half of that sentence is govax's choice,
    and is unconfirmed until a probe or a manual says what VMS does.

### SET MESSAGE

12. **The message flags are the process's**, kept in `corevms` beside
    its other process-permanent state: SET MESSAGE's four qualifiers
    change them, `$PUTMSG` and `$GETMSG` use them when a caller passes
    no flags, `$GETJPI`'s `JPI$_MSGMASK` and `F$ENVIRONMENT("MESSAGE")`
    report them. Whether SPAWN copies them is what the probe shows.

    For Go commands: the failures that DCL shows pass through one
    formatter, which applies the flags. The lines that a Go command
    writes itself are taken through the same formatter where one
    change does many (`Context`'s message helpers), and the remainder
    is listed in DEVIATIONS.md under "Go commands on an image's
    footing". The subtask counts both before it starts.
13. **The process message file is parsed, not mapped.** SET MESSAGE
    opens the file through RMS with the process's access, checks that
    it is an image with a message section, reads the section with
    Decision 6's reader, and keeps the table with the process. A new
    file replaces it, and `/DELETE` removes it. Nothing is added to
    P1, and `CTL$GL_PPMSG` stays zero. The difference goes in
    DEVIATIONS.md with Decision 8's.
14. **`SYS$MESSAGE` exists**: `[SYSTEM.SYSMSG]` on the system volume,
    the logical name defined at startup, the default place of a
    pointer's file as the manual says.

### The milestone's libraries

15. **`JSONMSG.MSG` and `HFSMSG.MSG` are the definitions.** Each is
    compiled by `go generate`, and its object module is linked into
    its library after the library's other sections, so that no offset
    in a transfer vector moves and GSMATCH stays as it is. Each is
    also linked alone as `SYS$MESSAGE:JSONMSG.EXE` and `HFSMSG.EXE`,
    for SET MESSAGE.
16. **The constants in `vmsdef` stay, held to the source.** A test
    compiles each `.MSG` file and compares every symbol's value with
    the `vmsdef` constant of the same name, and the reverse. `$JSONDEF`
    and `$HFSDEF` are generated from the constants as they are now.
17. **The sources ship and build.** `JSONMSG.MSG` joins the JSON
    sources in `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]`, and
    BUILDJSONRTL.COM runs MESSAGE. `HFSMSG.MSG` joins HFSRTL's sources
    in SYS$SOURCES. The JSON sample programs gain a path that signals
    a JSON condition, so that a reader sees the message appear.
18. **After an image ends, its messages are gone, as on VMS.** A JSON
    status in `$STATUS` shows as `%NONAME-E-NOMSG` to `F$MESSAGE`
    unless SET MESSAGE has named `JSONMSG`. Today govax shows the text
    always. This is the one behavior that a user loses, and it is what
    the request asks for. If the probe shows that VMS does otherwise,
    govax does what VMS does.

### The FORTRAN and PL/I libraries

19. **`FTNMSG.MSG` and `PLIGMSG.MSG`, on the footing of Decisions 15 to
    17.** Each is compiled by `go generate` and linked into its
    library with the transfer vector and GSMATCH unchanged. Each
    facility directive has `/SYSTEM`, because FOR (24) and PLI (30)
    are DIGITAL's numbers. The values, identifications, FAO counts,
    and texts are today's, and the tests that hold the tables to the
    probes (`testdata/for80`, `testdata/pli127`, `testdata/pli137`)
    hold the compiled files in their place. The sources ship in
    SYS$SOURCES with the libraries' other sources, and the BUILD
    procedures run MESSAGE.

    The subtask first lists every place where either library, or Go
    code on its behalf, writes a message's text without the message
    services, and moves each one that can move. What cannot move is
    logged with its reason.

    Whether a FOR or PLI value has its text when no image is running
    follows the probe (S.5). If VMS finds it then, govax's system
    tables keep those facilities too, built from the same compiled
    file, so that there is still one definition.

### Security

20. **A review subtask, with SECURITY.md updated.** What it covers: the
    section reader against hostile bytes; SET MESSAGE's file under the
    access checks and the host lock; a pointer's file (Decision 11);
    and the limits of what a message file can do. By design it can
    replace the text of any message for its own process, system
    messages included. It reaches no other process, and it cannot
    change a condition's value or severity.

## Testing

- **The probes' oracles.** Each probe has a multitest oracle
  (`TestMsg214Oracle`, `TestMsg214bOracle`) that runs the same script
  at govax and lists its known differences, failing when one comes to
  match. The oracles run with VMS's own images of the probe programs
  too, which holds Decision 5 from the VMS side.
- **Byte comparisons.** For each source of the probe, govax's section
  equals the section in VMS's image. Object modules are compared by
  what they define and hold, not byte for byte, unless the probe shows
  that byte equality is within reach.
- **A random test**, `TestMessageRandom214`: message sources generated
  at random within the language's limits, compiled, linked, and looked
  up through `$GETMSG`, against a model that is a Go map built from the
  same generated definitions.
- **Fuzzing** of the section reader and of the source parser.
- **The milestone's tests**: the JSON and HFS conditions shown by a
  program in each of MACRO-32, FORTRAN, and PL/I through `LIB$SIGNAL`;
  the existing oracles that show an HFS or JSON message unchanged;
  `TestGuideExamples` for whatever JSON-LIBRARY.md gains.
- **The author's hands-on check**, with a checklist: the JSON sources
  built on the simh VAX with the VMS Message utility; a message file
  that govax built used by SET MESSAGE on VMS; a message library of
  the author's own at govax, from source to `LIB$SIGNAL`.

## Subtasks

The order puts the probe first, because the format decides the rest,
and the milestone before the parts that it does not need.

1. **The probes written**: `testdata/msg214` (the utility's files) and
   `testdata/msg214b` (the services and DCL), with their sources,
   scripts, and READMEs. *Stop: the author runs both at the simh VAX.*
   (done 2026-12-30: written, and run by the author the same day)
2. **The format**: `docs/planning/MESSAGE-FORMAT.md` from the probe's
   files; `internal/message/section`, held to VMS's sections and
   fuzzed. (done 2026-12-30)
3. **The source language**: `internal/message`'s parser, expressions,
   and diagnostics, held to the probe's symbol values and messages.
   (done 2026-12-30)
4. **The object module and the command**: the writer, `dclcmd`'s
   MESSAGE with its qualifiers and listing, the verb in CONSOLE.DCL,
   `govax message`, `HELP MESSAGE`. (done 2026-12-30)
5. **LINK and ANALYZE**: vectored sections, a message file from
   `LINK/SHAREABLE`, ANALYZE/IMAGE and /OBJECT of both as VMS shows
   them. (done 2026-12-30)
6. **The activator and the lookup**: the image's message list, the
   search order in one function, `outadr`'s user value, DCL at an
   image's end. VMS's images of the probe run at govax. (done
   2026-12-30)
7. **The message flags**: SET MESSAGE's four qualifiers, the process's
   mask, `$GETJPI`, `F$ENVIRONMENT`, the formatter for Go commands,
   SPAWN. (done 2026-12-30)
8. **The process message file**: `SET MESSAGE file`, `/DELETE`,
   `SYS$MESSAGE`. (done 2026-12-30)
9. **The milestone**: the two `.MSG` files, the libraries rebuilt with
   them, the tables removed from `vmsdef`, the built-in sections for
   Go commands, the shipped sources and build procedures, the sample
   programs. (done 2026-12-30)
10. **FTNRTL and PLIGRTL** (Decision 19): the two `.MSG` files, the
    libraries rebuilt, `forMessages` and `pliMessages` removed, the
    survey of texts that the libraries write by other means. (done
    2026-12-30)
11. **Pointer files**: `/FILE_NAME`, the indirect section, `$GETMSG`'s
    first use of the file. Its probe cases, and a second round at the
    VAX if the first left questions (*a stop if so*), with govax's own
    object module and message file sent to VMS. (done 2026-12-30; no
    second round: what the first left open is listed in the log and
    changes nothing that a user sees, and govax's own modules go to
    VMS in the hands-on check)
12. **The random test and the security review**, with SECURITY.md.
    (done 2026-12-30)
13. **The documents**: USERS-GUIDE.md (MESSAGE, SET MESSAGE, and a
    worked example from source to signal), MACRO32-MANUAL.md and the
    FORTRAN and PL/I manuals (naming a message symbol, linking the
    module), JSON-LIBRARY.md, VAX-VMS-INTERNALS.md (how govax finds a
    message), `HELP SET MESSAGE`, DEVIATIONS.md (the Phase 26 and
    Phase 174 entries closed, the new differences entered), PLAN.md,
    CLAUDE.md. *Stop: the author's hands-on check.* (done 2026-12-30,
    the hands-on check passed the same day)

## Questions for the author's review

Each has a recommendation. "Yes to all" starts subtask 1.

1. **Learning the format from VMS's output.** The layout of a message
   section is in no manual on hand. The plan reads it from files that
   the VMS Message utility and LINK make from govax's own probe
   sources: the object module, the image, DUMP's and ANALYZE's output.
   These are data, and no VMS code or VMS-supplied message file is
   read. *Recommended: yes.* It is the method that gave govax the
   object language and the image format.
2. **No mapping in P1** (Decisions 8 and 13). govax keeps the image's
   sections and the process file as tables in Go, and leaves
   `CTL$GL_GETMSG` and `CTL$GL_PPMSG` alone. *Recommended: yes.* The
   alternative, VMS's P1 vector and a merged image for SET MESSAGE,
   costs P1 layout work and gives a user nothing that they can see.
3. **Messages gone after the image ends** (Decision 18), for JSON and
   HFS both. *Recommended: yes, as VMS does it*, with
   `SYS$MESSAGE:JSONMSG.EXE` and `HFSMSG.EXE` supplied for SET
   MESSAGE. The alternative is to leave the two libraries' texts in
   the system tables as well, which keeps today's behavior and keeps
   the cheat.
4. **Pointer files in this phase** (Decision 11). *Recommended: yes*,
   after the milestone. They are a third of the utility's manual, and
   the reader for them is small once the section format is known.
5. **How far the field qualifiers reach into Go commands** (Decision
   12). *Recommended:* DCL's display of failures and the commands'
   shared helpers in this phase, the rest listed as a difference. The
   alternative is every one of about 130 places, which is the
   candidate phase's work.
6. **A look at FORRTL's header.** To learn how VMS's own FORTRAN
   library carries its messages (a section, or a pointer to a file in
   SYS$MESSAGE), the probe could run ANALYZE/IMAGE on
   `SYS$SHARE:FORRTL.EXE` and keep the report of its image sections.
   That is the structure of a VMS image, read by a VMS tool, and no
   code. *Recommended: yes*, as Phases 175 and 193 allowed for their
   images. Without it, the behavior cases of S.5 still say what a user
   sees, which is all that govax must match.
7. **The pace.** *Recommended:* subtask to subtask on main, a commit
   each, stopping at the probe runs and at the hands-on check, as in
   Phases 211 to 213.

## The author's answers (2026-12-30)

"Yes to all, start subtask 1."

1. The section's layout is learned from the files that the VMS MESSAGE
   and LINK make from govax's own probe sources.
2. No mapping in P1. The image's sections and the process file are
   tables in Go.
3. A library's messages are gone when no image that holds them runs, as
   on VMS, with message files in SYS$MESSAGE for SET MESSAGE.
4. Pointer files are in the phase, after the milestone.
5. The field qualifiers reach DCL's display of failures and the Go
   commands' shared helpers. The rest is a listed difference.
6. The probe may keep ANALYZE/IMAGE's report of FORRTL.EXE.
7. Subtask to subtask on main, a commit each, stopping at the probe
   runs and at the hands-on check.

## Progress log

### 2026-12-30

Planned. The survey read part 3 of the 1993 utilities manual, the DCL
Dictionary's SET MESSAGE, the system services text for `$GETMSG`, and
the Internals book's sections on message files, merged activation, and
the privileged library vector, and then govax's lookup, LINK, the
activator, the library builds, and DCL. Findings that shaped the plan:

- The 1993 manual is in the author's documents and defines the source
  language completely. No further manual is required.
- No document gives a message section's layout. The probe does.
- govax's service path reaches the tables through one function, and
  DCL through one more.
- LINK already sorts and protects a VEC program section and lacks only
  the descriptor's flag.
- The milestone's facility numbers (2041 and 2046 under the customer
  bit) are within the utility's range, so every `JSON$_` and `HFS$_`
  value is kept.

The author then added the FORTRAN and PL/I run-time libraries. Both
already report through `LIB$SIGNAL` and `$PUTMSG`, so their texts move
and their code stays. The plan gained Decision 19, subtask 10, and a
probe case for where VMS keeps its own libraries' messages.

**Subtask 1: the probes written.** Two probe directories, each with
its README, checked by `govax probe --check` and by a dry run at govax
on a copy.

- `testdata/msg214` (74 cases) brings back files. It compiles `ma.msg`
  five ways, three larger sources, and 40 sources of one question each
  (`e01.msg` to `e40.msg`: the manual's limits, mistakes, and the forms
  that the manual leaves open). It links message files, programs with
  messages, and programs with pointers, each with a full map and
  ANALYZE/IMAGE's report. Case V01 keeps ANALYZE/IMAGE's report of
  FORRTL.EXE.
- `testdata/msg214b` (47 cases) asks about behavior, through MB214, a
  MACRO-32 foreign command that takes a condition value in hexadecimal
  and asks `$GETMSG`, `$PUTMSG`, `LIB$SIGNAL`, or `$EXIT` about it.
  Because it names no message symbol, one source is linked eight ways:
  with message modules in both orders, with a shareable image that
  holds them, with pointers, with VMS's FORTRAN library, and with
  nothing.

Choices made while writing them:

- **The pointer cases are in these two probes**, not in a third, so
  that one sitting answers them. Subtask 11 then needs a second round
  only for what the first leaves open.
- **One case writes to the system disk.** T03 copies a message file to
  `SYS$MESSAGE:MSG214PF.EXE`, because the manual says that a pointer
  with a file name only is looked for there. The case deletes it, and
  so does the script's CLEANUP.
- **MB214 was run at govax** on the system's own messages, which
  checks its parsing and its calls before the VAX sees it. That run
  showed one difference already: with the vector's flags asking for
  the text alone, govax's `$PUTMSG` writes "invalid argument(s)" with a
  lowercase first letter, where the manual says that `$PUTMSG`
  capitalizes it. Case P03 asks VMS.
- **Each probe brings back its files by wildcard** (`*.OBJ`, `*.EXE`,
  and the rest), so that a case added later needs no change to the
  probe file.

**The probes run.** The author ran both at the simh VAX (VMS V7.1):
74 and 47 cases, every case passed, 155 and 28 files brought back.
Each README's "VMS's answers" has the findings by case. What they
change in the plan:

- **The format is settled** (Decision 5). The objects, the images, and
  ANALYZE's reports show every byte of a section of 3, 25, and 300
  messages, of two facilities, and of both kinds of pointer. Subtask 2
  writes it down.
- **The vector** (Decisions 7 and 8). An image's vectored section
  starts with 16 bytes of the utility's (type 2 in its first longword),
  then one self-relative longword for each module's section in link
  order, then a zero. The activator needs only that list. With two
  modules that define one value, the first linked answers (G06), which
  is the list's order.
- **The search order** is as Decision 9 has it, with one addition: a
  pointer's file answers in its image's place, before the process's
  file (T04).
- **`$GETMSG`'s OUTADR** (Decision 10): the FAO count is byte 1 and
  the user value is byte 2.
- **The mask** (Decision 12): bits 8, 4, 2, and 1 for the facility,
  the severity, the identification, and the text. A later line begins
  with `-` only when the facility is shown. `F$MESSAGE` ignores the
  mask. A subprocess inherits the mask and not the file.
- **The process's file** (Decision 13): the default is the process's
  directory and `.EXE`, not SYS$MESSAGE. A SET MESSAGE that fails
  leaves no file in effect. VMS refuses with `SS$_IVSECIDCTL` every
  file but a message file linked alone. govax accepts a shareable
  image whose first image section is a message vector and refuses the
  rest with that status; whether VMS takes a file with a second
  section is unconfirmed.
- **The libraries' messages** (Decision 19). VMS 7.1 finds FOR, PLI,
  MTH, OTS, STR, and LIB texts with no library image, and FORRTL.EXE
  has no vectored section: they are the system's messages. govax
  therefore links FTNMSG and PLIGMSG into the libraries, as the author
  asked, and also keeps their compiled sections among the system's
  messages, so that `F$MESSAGE` of a FOR value answers at the DCL
  prompt as it does on VMS.
- **The utility has its own facility**, MESSAGE (151), and its own
  messages: SYMTOOLNG, BADVALUE, NOMSGS, NOSEVER, DUPMSG, CONFFAC,
  SHARCONF (numbers 1 to 7), DUPSYM (11), and the shared SYNTAX and
  SEARCHFAIL. govax's command reports with the same values and texts.
- **`$PUTMSG`** uses the FAO arguments whenever the vector has an FAO
  count, whatever the count says, and capitalizes a text that stands
  alone. Both go to subtask 6.

Open after the run, for a second round if one is made (subtask 11):

- `/SHARED` with a customer's facility number is
  `%MESSAGE-E-SHARCONF`, so `mt.msg` did not compile and the two
  images of three modules were not linked. What `/SHARED` accepts is
  not known. govax gives SHARCONF for `/SHARED` with a facility number
  that is not 0, which is unconfirmed.
- The greatest `/FAO_COUNT`. The manual says 0 to 255, and VMS
  refuses 255. govax accepts 0 to 254, unconfirmed.
- A module's name when two sources both have a title.
- Whether VMS's LINK and `$GETMSG` take an object module and a message
  file that govax wrote.
- The order in which `$GETMSG` searches an image that has a message
  module and a pointer module, which are two vectors (subtask 5).
- Pointer files (subtask 11's log): a second look for a file that was
  not found, a pointer inside a pointer's file or the process message
  file, the test of a pointer's file, and the access and the logical
  names that an installed image's pointer is followed with.

**Subtask 2: the format.** `docs/planning/MESSAGE-FORMAT.md` is the
specification: the message section (header, index blocks, records,
facility table), the pointer section, the vector in an image, and the
object module that carries them. `internal/message/section` is its
reader and writer, a leaf: `Parse`, `Section.Bytes`, `Section.Lookup`,
`Pointer`, `ReadVector`, `Read`, and `BuildVector`.

- **Held to VMS's bytes.** The tests read the section of every object
  module and image that the probes brought back (40 message sections,
  5 pointers, the vectors of 10 images) and write each again. Every
  one comes back byte for byte. That covers one block and two levels
  of index, two facilities, a message with no facility, an empty text,
  message number 4095, and facility numbers 0, 1, and 2047.
- **Two facts that the survey did not expect.** A section stores no
  severity: the index keys are the values with bits 0 to 2 clear, and
  `$GETMSG` takes the severity from the value it is asked about. And
  bytes 4 to 7 of a record are OUTADR's four bytes as they stand.
- **A VMS quirk kept.** A text of 256 bytes is stored whole with a
  count byte of 0 (E06). The writer does the same so that the bytes
  match, and the reader reads an empty text.
- **The reader's checks** are section 6 of the format document. One
  came from the tests' own design: an index whose blocks name one
  empty block again and again would cost 63 to the seventh power
  visits, so the reader counts the blocks that it reads against the
  section's size. `FuzzParse` and `FuzzRead` ran clean.
- **Unconfirmed:** the index of more than 3,969 messages (govax adds a
  level), and the limit of 41 sections in a vector, which is the
  Internals book's number for an image.

The rules for a module's name, which subtask 4 follows, are from cases
C07, C08, C11, E30, and E35: the name that `.TITLE` gives, and the
last one when there are several; with no `.TITLE`, the source file's
name; with more than one source file, the object file's name, whatever
the titles say. The version is `.IDENT`'s, the last one, or `0`.

**Subtask 3: the source language.** `internal/message` compiles
message sources: `Compile` takes the source files of one command and
gives a `Result` with the symbols, the section, every line and
statement, the diagnostics, and the status that the command ends with.
The package is plain Go and writes no file. The object module and the
command are subtask 4's.

- **Held to VMS's listings.** `TestVMSListings` compiles every source
  of the probe and compares the body of the listing with VMS's, line
  for line: 47 listings (MA, MF, ML, MT, the three of two sources or
  no title, and E01 to E40). That holds each value that a line shows,
  each diagnostic's text, the line that it follows, and the column of
  its marker.
- **Held to VMS's objects.** `TestVMSObjects` compares the symbols, in
  the object module's order, and the bytes of the section with the 27
  object modules that VMS wrote. Every section is equal byte for byte.
- **One known difference**, which the listing test lists and checks:
  E36's facility number `(1@10)-13` is 13 on VMS and 1011 on govax.
  The same forms give the expected values in `.BASE` and `.LITERAL`
  on VMS, so the rule is not known. It is a question for the second
  round.
- **A listing line is cut at 133 bytes**, which is 93 bytes of the
  source after the 40 columns of the value and the line number (E05
  to E08, E27, E39).
- **Rules that govax chose**, each unconfirmed, held by
  `compile_test.go`:
  - `@` binds tighter than `*` and `/`, which bind tighter than `+`
    and `-`; a sign belongs to its operand. The probe shows only that
    `2+3*4` is 14.
  - A slash starts a qualifier when the word after it abbreviates one
    of the statement's qualifiers, and divides otherwise.
  - Division by zero is `BADVALUE`.
  - The first closing delimiter ends a text. A text of more than 256
    bytes is `BADVALUE`.
  - A `.FACILITY` statement that is refused still cancels the
    severity and the prefix of the facility before it.
  - A facility's `fac$_FACILITY` symbol keeps its first value when the
    name is used again.
  - The command's status is the worst diagnostic's, and the first of
    them among equals. The probe has one case of two (E32).
  - A diagnostic in a continued statement is shown after the line of
    the word that it names.
- `FuzzCompile` ran clean: no source makes the compiler panic, every
  diagnostic names a line of the source, and an accepted source's
  section can be written.

**Subtask 4: the object module and the command.**

- **The object module** (`internal/message`'s `object.go`,
  `Result.Object`). The writer builds the records itself, since their
  packing is the Message utility's and not MACRO's: the program
  sections in one record, the symbols last defined first in records of
  2,048 bytes at most, and the text in pieces of 128 bytes.
  `TestVMSObjectFiles` writes the module of every compilation of the
  probe (35 files: text and symbols, `/NOSYMBOLS`, `/NOTEXT`, both,
  the two pointers, ML's 300 messages in three text records) with
  VMS's time and compiler name, and each file is VMS's byte for byte.
- **The listing** (`Result.Listing`). The page heading is the module's
  name, the title, the time, the compiler, and the page number, and
  under it the source's revision date and specification. The name is
  the source file's until a `.TITLE`, and a `.TITLE` shows from the
  next page on. A page has 60 lines with its heading, and the first
  page 59. A new source file and `.PAGE` each start a page.
  `TestVMSListingFiles` holds 51 whole listings to VMS's files, with
  VMS's times and command lines.
- **The command** (`dclcmd`'s `message.go`, the verb in CONSOLE.DCL).
  `/[NO]OBJECT[=file]`, `/[NO]LIST[=file]`, `/[NO]SYMBOLS`,
  `/[NO]TEXT`, `/FILE_NAME=file`, `/VAX`, and `/HOST` on a source.
  `/FILE_NAME` with `/TEXT` is the grammar's DISALLOW, which gives
  VMS's `%DCL-W-CONFLICT` (C05). What the terminal shows and what
  `$STATUS` is left are VMS's for C01 to C12, A04, E32, E38, and E39
  (console's `TestMessageCommand`), and the files that each form
  writes are VMS's (dclcmd's `TestMessageFiles`, `TestMessageErrors`).
  A compilation with nothing wrong leaves `%X00000001`. Sources with
  no message leave an empty object file, as on VMS.
- **F$MESSAGE** names the facility: `vmsdef.MessageFacility` (151) is
  among the facilities whose names the system knows, so the shared
  messages have their text (`%MESSAGE-F-SYNTAX, error parsing '!AS'`)
  and the utility's own are `%MESSAGE-E-NOMSG`, as on VMS.
- **`govax message`** is the subcommand, with `--object`,
  `--no-object`, `--list`, `--list-file`, `--no-symbols`, `--no-text`,
  and `--file-name`. **`HELP MESSAGE`** has the command, the source
  statements, and the qualifiers.
- **Differences from VMS**, for DEVIATIONS.md in subtask 13:
  - The sources may not be named with wildcards, which VMS allows.
  - The listing is not written by default in a batch job.
  - A source that is found and can't be read is the utility's OPENIN,
    which is unconfirmed. A source that is not found is SEARCHFAIL, as
    on VMS (C06).
- **Unconfirmed:** the three lines that end a listing count against
  the page's length as other lines do; `/FILE_NAME` with `/NOTEXT` is
  a pointer module (the manual's example).
- **For subtask 5:** LINK refuses the module today, since it does not
  know the `STO_PIRR` command that stores the longword of the vector.
  *(Done in subtask 5.)*

**Subtask 5: LINK and ANALYZE.**

- **What LINK lacked** was small, since Phase 82 gave it sections of
  VEC program sections for privileged shareable images:
  - `TIR$C_STO_PIRR` (`pass2.go`'s `storePIRR` and
    `relativeReference`), the command that stores each module's
    longword of the message vector. The Linker manual gives the rule.
    The top of the stack is a data item's address, and the longword
    under it is where the reference is made from, with -1 for the
    location that is stored into. The linker stores the distance
    between them. An absolute item is stored as it is.
  - `ISD$V_VECTOR` (bit 17) in the descriptor of a section of VEC
    program sections, beside `ISD$V_PROTECT`, which it had.
- **The images are VMS's.** Console's `TestLink214Oracle` builds what
  both probes built: `testdata/msg214`'s cases A, F, and L, and
  `testdata/msg214b`'s MSG214B.COM but for MBF, which takes VMS's
  FORTRAN library. It runs MESSAGE, MACRO, LIBRARY, LINK, and ANALYZE
  at govax, and it compares 71 files with VMS's:
  - 18 object modules, record for record.
  - 21 images, byte for byte but for the link time, the linker's name,
    and an identification that comes from the link time. They are a
    message file with and without symbols, the larger sources' files
    (ML's 300 messages), a program with one message module, with two
    in each order, with each kind of pointer, and with the symbols
    alone, a message module alone as a program, the module from an
    object library, a shareable image that holds a transfer vector and
    a message module, and a program linked with that image.
  - 15 full maps and 17 reports of ANALYZE/OBJECT and ANALYZE/IMAGE,
    line for line with the times and the tools' names masked.
  - L10's `%LINK-W-USRTFR` and its `$STATUS`, `%X10648268`.
- **Two faults in the map**, both found by the second probe's maps:
  - The heading of the symbol table's long columns is filled out to
    132 columns with blanks. govax wrote it without them, and no
    fixture had been compared (`testdata/tb70`'s maps have the blanks
    too).
  - A protected section of a shareable image is shown `P-` in the map
    of an image that is linked with it (MB2.MAP's `MBSHR_002`), though
    the image has no descriptor for the section.
    `link.SharedSection.Protected` carries the flag.
- **ANALYZE/IMAGE** shows one line more for a section that holds a
  pointer: `indirect message section filename: PROBE_DIR:MAFILE`
  (`anl`'s `messageFiles`). The probe has one pointer in an image.
  That each of several has a line is unconfirmed. ANALYZE/OBJECT
  needed no change.
- **`vmsimage.Image.Messages`**: the reader follows each image section
  that is marked as a vector to its message sections
  (`messageVectors`, over `internal/message/section`, which stays a
  leaf). A vector of another kind is passed over. Subtask 6's
  activator reads the same field. The tests read VMS's own images.
- **An image may have two vectors.** A pointer module's program
  sections are writable (`MSGPTR$...`), so a program that is linked
  with a pointer module and a message module has a read-only section
  of messages and a writable section with the pointer, each with a
  vector of its own (`link`'s `TestLinkMessageOrder`). The probe has
  no such image, so the order in which `$GETMSG` searches the two is
  a question for the second round.
- **Tests:** `internal/link`'s `message_test.go` (a message file, the
  order of two modules, a pointer, `STO_PIRR`'s cases),
  `internal/vmsimage`'s `messages_test.go`, and `internal/anl`'s image
  fixtures, which now include the probe's ten images with reports.

**Subtask 6: the activator and the lookup.**

- **The image's messages** (`machine`'s `imagemessages.go`,
  `ICB.Messages`). The activator reads an image's message sections from
  the image file when it loads the image, through
  `vmsimage.Image.Messages`. It gives the process the sections of every
  image on its list, the main image's first, each time the list changes
  (`ImageProcess.noteMessages`): an image loaded, an image that
  LIB$FIND_IMAGE_SYMBOL activated, a failed activation taken off, and
  the list emptied for the next image.
- **One lookup** (`corevms`'s `imagemessages.go`,
  `Environment.findMessage`). It searches the image's sections in
  order, and then the system's messages. The process message file goes
  between them in subtask 8. `$GETMSG`, `$PUTMSG`, a signal's report,
  traceback, the debugger, and DCL's report of a status all reach it
  through `messageFor`, which is now the process's. `F$MESSAGE` asks
  `Environment.FindMessage`.
- **`$GETMSG`'s `outadr`** has the user value in its third byte.
  `vmsdef.Message` has the field `UserValue`.
- **The messages last until the image's rundown finishes.**
  `EndImageRundown` keeps them and `FinishImageRundown` drops them, so
  a CLI's report of the image's final status has the image's own text
  and `F$MESSAGE` at the next prompt has none (X01). A subprocess's CLI
  already reported between the two. Process 1's RUN did not: the
  machine ran the image down whole and then reported. It now ends the
  rundown, reports, and finishes (`Machine.endImageRundown`,
  `finishImageRundown`, `statusReported`).
- **Four rules that the probe corrected:**
  - **An unknown facility's shared message.** A value with bit 15
    clear is the system's message of that number, and a facility that
    nothing names is NONAME: `%X0BE9000A` is `%NONAME-E-ACCVIO` (G05).
    `vmsdef`'s `sharedMessage` gave no message for such a facility.
    The rule also settles Phase 211's one kept difference, `$GETMSG`
    of `%X08000004`, which is `%NONAME-F-NORMAL` on VMS and now on
    govax (`TestSvc211Oracle`'s list is empty).
  - **`$PUTMSG`'s FAO arguments** for a facility other than SYSTEM and
    RMS (P02, S01). With no longword after the value, the text is
    shown as it is written. With one, the count says where the next
    message is and does not limit the arguments: a text that takes two
    printed both with a count of 0, 1, 2, and 3. govax reads on into
    the rest of the vector and into the caller's memory after it, 128
    longwords at most (`maxFAOParameters`).
  - **A line of text alone begins with a capital letter** in what
    `$PUTMSG` writes, each line of it (P03, Q05). `$GETMSG` returns
    the text as it is written.
  - **LIB$FIND_IMAGE_SYMBOL returns the activation's reason**,
    `RMS$_FNF`, when its `LIB$_ACTIMAGE` signal is continued (H02).
    govax returned `LIB$_ACTIMAGE`. Phase 158's probe had a handler
    that unwound, which shows the signal's value either way.
- **`LIBRARY/LIST/NAMES`** fills the terminal's width when `/WIDTH`
  gives none: four names on a line at 132 columns (the first probe's
  L11). govax filled 80.
- **The oracles** (multitest):
  - `TestMsg214bOracle` runs the second probe at govax twice. "built"
    is a single-user govax that compiles and links everything, the
    probe in process 1. "vms" is a multiuser govax where the probe
    runs in the console's session with VMS's own message files,
    shareable image, and programs (`vax/*.exe`). In both, cases G01 to
    G06, P01 to P05, S01, S02, X01, X02, H01, H02, and M01 match VMS
    line for line. H02's address and the system disk's name are
    normalized. The cases of the later subtasks are listed as
    differences (M02 to M08, Q00 to Q12, R01 to R03, T01 to T04), and
    the test fails when one comes to match.
  - `TestMsg214Oracle` runs the first probe at govax: 74 cases of
    MESSAGE, LINK, LIBRARY, RUN, and ANALYZE. Two differ: L04, whose
    image has a pointer (subtask 11), and V01, which is ANALYZE of
    VMS's FORRTL.EXE.
- **Tests:** `corevms`'s `imagemessages_test.go` (the search by VMS's
  answers, and the rundown) and new cases of `TestPutmsg`.
- **For DEVIATIONS.md in subtask 13:** the search reads the list and
  not the process's memory, and govax has no vector in P1 (Decision
  8).

### 2026-12-30: Subtask 7, the message flags

SET MESSAGE's four field qualifiers work, and the second probe's cases
Q00 to Q10 and Q12 match VMS line for line in both runs of
`TestMsg214bOracle`. Q11 gives a file with a qualifier and waits for
subtask 8.

- **The mask** (`corevms`'s `messagemask.go`). A process has a message
  mask: 8 the facility, 4 the severity, 2 the identification, 1 the
  text. `Environment.MessageMask` and `SetMessageMask` read and change
  it. The process keeps the fields that are off, so a new process shows
  all four with nothing to initialize. `$GETMSG` with flags of 0 and
  `$PUTMSG` of a vector whose flags are 0 use the mask. A caller that
  gives flags is given those fields. A signal's message and the
  traceback's first line use the mask too. `JPI$_MSGMASK` reports it,
  and `F$GETJPI` has the keyword MSGMASK.
- **Three rules of `$PUTMSG` that the Q cases showed:**
  - A line after the first begins with "-" only when the facility is
    shown. Otherwise it begins with "%": `%E-FNF, file not found`
    under `%W-SEARCHFAIL, ...` (Q01).
  - A message of which the mask selects nothing is not written. With
    all four fields off, no line appears (Q06).
  - With the mask at 0, `$GETMSG` with flags of 0 returns a length of
    0 and `SS$_NORMAL` (Q06).
- **SPAWN** gives the subprocess its creator's mask (Q10,
  `corevms`'s `Spawn`). A process that `$CREPRC` makes starts with all
  four (unconfirmed: the probe has no such case).
- **The shaper** (`vmserrors`'s `shape.go`, `Shape`). It takes lines of
  messages that have every field and returns them with the fields that
  a mask selects, by the rules above. It also drops the line that
  continues a message's text (` \NOSUCHVERB\`) when the text is off,
  and it gives each line a capital when only the text is shown. A line
  that is not a message is kept as it is. `TestShape`'s cases are VMS's
  lines, and `FuzzShape` checks that it never adds text.
- **The count that Decision 12 asks for.** govax's Go code writes a
  message as text in these places:
  - *DCL's display of a command's failure*, `"%" + err.Error()`: 11
    places in `dclshell`, 4 in `console`, and 5 in `cmd/govax`'s
    console loop. All 20 now call `Interpreter.FailureText`, which
    applies the mask. So does `consoletest.System.Run`.
  - *A command's own message lines*, a `Printf` whose format begins
    with `%%`: 134 in `dclcmd` and 25 in `dclshell`. Each package has
    one `Printf` (`Context.Printf`, `Interpreter.Printf`), and each now
    shapes a format that begins with `%%` when the mask is not 15. The
    rule goes by the format and not by the output, so a line of a file
    or a symbol's value that looks like a message is never changed.
    DCL's two ACTIMAGE displays, which wrote to the output directly,
    go through the shaper as well.
  - *Not reached:* DUMP's messages in its output file (1), the
    console's own operator messages (`%GOVAX-...`, `%SYSTEM-S-HALT`:
    11 in `machine`, 3 in `console`), the debugger's (20), and the
    utilities that run in place of an image and write for themselves
    (AUTHORIZE, SYSMAN, DISKQUOTA, EDT, HELP). They show every field
    whatever the mask. Subtask 13 lists them in DEVIATIONS.md under
    "Go commands on an image's footing".
- **`StatusText` keeps every field.** The debugger and the activation
  messages take its line apart. DCL shapes what it shows from it
  through `FailureText`.
- **The command** (`console.dcl`'s `set_message`, `dclshell`'s
  `setmessage.go`). Each qualifier changes its own bit, and SET MESSAGE
  with none changes nothing (Q09). `F$ENVIRONMENT("MESSAGE")` gives the
  mask as the qualifiers. `HELP SET MESSAGE` and the lexicals' help
  describe the fields. The file parameter and `/DELETE` are subtask
  8's.
- **Tests:** `vmserrors`'s `TestShape`, `TestCapitalize`, and
  `FuzzShape`; `corevms`'s `messagemask_test.go` (`$GETMSG`, `$PUTMSG`,
  and a signal under each mask); `dclshell`'s `setmessage_test.go`
  (the command, DCL's own messages, DIRECTORY, COPY, SHOW SYMBOL, TYPE
  as an image, F$MESSAGE, and SPAWN, on a whole system).
- **Unconfirmed:** that the traceback's first line follows the mask,
  and what the mask does to the debugger's messages.

### 2026-12-30: Subtask 8, the process message file

`SET MESSAGE file` and `SET MESSAGE/DELETE` work. The second probe's
cases M02 to M08 and Q11 match VMS line for line in both runs of
`TestMsg214bOracle`, so every M and Q case matches. The differences
left are the R cases (subtask 10) and the T cases (subtask 11).

- **The file with the process** (`corevms`'s `processmessages.go`).
  `Process.messageFile` holds the file's message vector as SET MESSAGE
  read it. `Environment.SetMessageFile` replaces it, and nil takes it
  away. `findMessage` searches the image's sections, then the file,
  then the system's messages. A subprocess starts with none (M07).
- **The command** moved to `dclcmd` (`setmessage.go`,
  `Context.SetMessage`), where the file is read through RMS with the
  process's read access. The console binds it. One command may give a
  file and field qualifiers (Q11). Its rules, from the M cases:
  - The default type is EXE, and the default directory is the
    process's.
  - Success is `%X10000001`: the status has `STS$M_INHIB_MSG` set.
  - A file replaces the one in effect. The old file goes first: after
    a SET MESSAGE whose file is not there, the process has none (M05).
  - `/DELETE` with no file in effect succeeds (M03). `/DELETE` with a
    file is `%CLI-E-CONFQUAL` and changes nothing (M06).
  - A wildcard is `%RMS-F-WLD` (M06).
  - A failure is its condition's message alone, with no line that
    names the file: `%RMS-E-FNF, file not found`.
- **What a message file is** (`messageFileEntries`). VMS accepted the
  three files that LINK/SHAREABLE made of a message module alone. It
  refused, each with `%SYSTEM-F-IVSECIDCTL`, a command procedure, an
  object module, a program with no messages, a program with a message
  section, a program with a pointer, and a shareable image whose
  message section follows a section of code. govax's rule is that the
  image's first image section is a message section that holds
  messages. It agrees with all nine files. Which test VMS makes is
  unconfirmed, and so is VMS's answer for a shareable image whose
  message section comes first with code after it. govax accepts that
  one.
- **`SYS$MESSAGE`** (Decision 14) is `SYS$SYSROOT:[SYSMSG]`:
  `[SYSTEM.SYSMSG]` is the nineteenth directory of the system volume,
  and STARTUP.COM defines the name. It is empty until subtask 9 puts
  the libraries' message files there.
- **The "vms" run sends BA.OBJ**, which M06 gives to SET MESSAGE. The
  run had sent only VMS's images.
- **Unconfirmed:** whether a field qualifier takes effect when the
  file of the same command fails (govax: it does); whether the file in
  effect goes when the new one is a wildcard (govax: it does); the
  message for a file that the process may not read (govax:
  `%RMS-E-PRV`).
- **For DEVIATIONS.md in subtask 13:** a command that Go carries out
  puts its messages together from the system's texts, so a process
  message file that replaces a system message's text changes TYPE's
  line (an image) and not COPY's. USERS-GUIDE.md's SET MESSAGE says
  so.
- **Tests:** `corevms`'s `TestProcessMessageFile` (the search order);
  `dclcmd`'s `TestMessageFileEntries` (VMS's nine files) and
  `FuzzMessageFileEntries`; `dclshell`'s `TestSetMessageFile` (message
  files that govax's MESSAGE and LINK make, every rule above, a file
  in SYS$MESSAGE, and a file that the process may not read).
- **Documents:** `HELP SET MESSAGE`, USERS-GUIDE.md's "SET MESSAGE" and
  its table of system directories, VAX-VMS-INTERNALS.md's table.

### 2026-12-30: Subtask 9, the milestone

The messages of JSONRTL and HFSRTL are now message source files. The
Message utility compiles each, the module is linked into its library,
and no table of govax's holds the texts.

- **The sources.** `internal/jsonrtl/src/jsonmsg.msg` (facility JSON,
  2041, six messages) and `internal/rtlimage/src/hfsmsg.msg` (facility
  HFS, 2046, three messages). Each has `/PREFIX=JSON$_` or `HFS$_`, so
  the symbols are the names that programs already use. The Message
  utility sets the customer bit, so the facility fields are `FF9` and
  `FFE`, and every value is what it was.
- **The build** (`internal/rtlbuild`). An object that an options file
  names is assembled from `NAME.mar`, or, when there is no such source,
  compiled from `NAME.msg` by `internal/message`. `rtlbuild.MessageFile`
  links the message module alone, as LINK/SHAREABLE does. Each options
  file names its message module last (Decision 15): the message section
  follows the code, no address moves, and GSMATCH is unchanged
  (JSONRTL 1,0; HFSRTL 1,1). JSONRTL.EXE grew from 14 to 15 blocks and
  HFSRTL.EXE from 4 to 5.
- **The message files.** `go generate` writes `jsonmsg.exe` and
  `hfsmsg.exe` beside the libraries, stamped by the rule of Phase 195.
  `rtlimage.Library` gained `Messages`, which names a library's source.
  The system volume has `SYS$MESSAGE:JSONMSG.EXE` and `HFSMSG.EXE`,
  `HFSMSG.MSG` in SYS$SOURCES, and `JSONMSG.MSG` with JSONRTL's
  sources. SET MESSAGE accepts both files.
- **The build procedures.** BUILDJSONRTL.COM and BUILDHFSRTL.COM run
  MESSAGE, link the module into the library, and link it alone as the
  message file. BUILDJSONRTL's INSTALL copies the message file to
  SYS$MESSAGE. BUILDHFSRTL always copies it, as it does the library.
  `TestBuildProcedure` builds JSONRTL and JSONMSG.EXE at a govax and
  compares the sections with the committed images.
- **The tables are gone from `vmsdef`** (`jsonMessages`,
  `hfsMessages`), and so are the two facility names. The constants stay
  (Decision 16). `TestConstantsMatchSource`, in `jsonrtl/build` and in
  `vmsdef`, compiles each source and compares every symbol with the
  constant of the same name, and the reverse. It also checks that the
  committed images hold the messages of the source.
- **Go commands** (Decision 9). `vmsdef.LookupMessage`, the lookup that
  Go code uses for its own lines, also looks in the message section of
  the HFSRTL.EXE that govax embeds. `vmsdef.SystemMessage`, the last
  place that the message services look, does not. Whatever shows an
  `hfs.Error` therefore has the text: RMS's cause lines, COPY, the Go
  TYPE. No Go code raises a JSON condition, so only HFS is read. (As
  committed, a package `internal/libmsg` read the section and
  registered a lookup with `vmsdef`. Subtask 10 moved the reader into
  `vmsdef`'s `imagemessages.go` and removed the package and the
  registry: every package that `vmsdef` needs for it is a leaf, and a
  registry is one more thing that a package can forget.)
- **Decision 18 holds.** With no image and no process message file,
  `F$MESSAGE(%X0FF9801A)` is `%NONAME-E-NOMSG, Message number
  0FF9801A`. After `SET MESSAGE SYS$MESSAGE:JSONMSG` it is
  `%JSON-E-WRONGTYPE, JSON item is not of the requested type`. A
  program's exit status still shows its text, because DCL reports it
  while the image's sections are held (subtask 6).
- **The sample programs.** JSONDEMO in MACRO-32, Fortran, and PL/I
  ends with a new step: the document, an object, is asked for an
  integer, and `$PUTMSG` displays the status. The report gained two
  lines, the same in each language: "A status and its message:" and
  `%JSON-E-WRONGTYPE, JSON item is not of the requested type`.
  `$PUTMSG` was chosen over `LIB$SIGNAL`, because a signal's traceback
  lines differ by language and the three reports must be the same. The
  PL/I program ends the heading's line with a PUT SKIP before the
  call, so that the line is written first.
- **Documents:** JSON-LIBRARY.md's "The messages" (in section 5), its
  report, and its list of sources; the directory's README.TXT. The
  rest is subtask 13's.
- **Tests:** `vmsdef`'s `TestHFSMessages`, `TestMessageImages`, and
  `TestConstantsMatchSource`; `rtlimage/build`'s
  `TestCommittedMessageFiles`; `jsonrtl/build`'s `TestCommittedImage`
  (both images) and `TestConstantsMatchSource`; the samples' tests and
  multitest's `TestJSONTerminal213` with the new lines.
- **Unconfirmed:** the name that VMS shows for a shared message (bit
  15 clear) in a facility that only a message section names. govax's
  system lookup has no name for JSON or HFS now, so such a value is
  NONAME's unless a section in the search has the message itself.

### 2026-12-30: Subtask 10, FTNRTL and PLIGRTL

The messages of the FOR and PLI facilities are message source files
too, compiled and linked into FTNRTL.EXE and PLIGRTL.EXE.

- **The survey** (Decision 19's first step). Neither library writes a
  message's text itself. FTNRTL reports every condition with
  `LIB$STOP` or `LIB$SIGNAL`, and PLIGRTL with `LIB$SIGNAL`,
  `LIB$STOP`, and `SYS$PUTMSG`. No source of either library holds a
  message's text, and no Go code writes a `%FOR-` or `%PLI-` line.
  Nothing had to move.
- **The sources.** `internal/ftnrtl/mar/ftnmsg.msg` (facility FOR, 24,
  72 messages) and `internal/plirtl/mar/pligmsg.msg` (facility PLI, 30,
  129 messages). Each facility directive has `/SYSTEM`. The bodies were
  written out of the two tables by a script, so each number, name,
  severity, FAO count, and text is what it was. FOR's numbers have
  gaps, which `.BASE` gives (1, 17, 59, 66, 93, 262, 300). PLI's begin
  at 0, by `.BASE 0`. Whether VMS's Message utility takes `.BASE 0` is
  unconfirmed: VMS's own PLI messages begin at 0, and the probe did not
  try the directive.
- **The libraries.** Each options file names its message module last.
  GSMATCH is unchanged (FTNRTL 1,33; PLIGRTL 1,47). FTNRTL.EXE grew
  from 95 to 108 blocks and PLIGRTL.EXE from 79 to 95. BUILDFTN.COM and
  BUILDPLIGRTL.COM run MESSAGE, and the sources ship in SYS$SOURCES.
  Neither library has a message file in SYS$MESSAGE: the system's
  messages have both facilities, so SET MESSAGE would add nothing.
- **The system's messages** (the second half of Decision 19). VMS 7.1
  finds a FOR or PLI text with no image running (R01), so the two
  facilities stay among govax's system messages. `forMessages` and
  `pliMessages` are gone from `vmsdef`. `systemLookup` reads the
  compiled sections out of the two embedded images
  (`imagemessages.go`, `SystemMessageImages`), so each source file is
  the one definition. The two images are read once, the first time
  that a facility-specific FOR or PLI value is looked up.
- **`libmsg` folded into `vmsdef`.** `vmsdef` imports `section`,
  `vmsimage`, `rtlimage`, `ftnrtl`, and `plirtl`, all leaves, and reads
  the sections itself: `ImageMessageSections`, `SectionMessage`. The
  package `internal/libmsg` and `RegisterLibraryMessages` of subtask 9
  are gone, and `hfs` imports only `vmsdef` and `hostpath` again.
- **The compiled sections were compared with the tables** before the
  tables went: every code, identification, text, and FAO count equal,
  and no earlier table of the lookup shadowing any of them.
- **Tests.** `vmsdef`'s `TestSystemMessageSources` compiles each source
  and holds every symbol, severity included, to VMS's symbol of the
  same name (`LibrarySymbols`), or to the list of govax's thirteen own
  FOR conditions. Every PLI$_ symbol of VMS's is defined. It also holds
  each library's section to its source and `SystemMessage` to both.
  `TestFORMessages` and `TestPLIMessagesAsVMS`, which hold the texts
  and counts to the probes (`testdata/for80`, `testdata/pli127`), read
  the compiled sections now. sysvol's `TestBuildProcedureModules`
  counts MESSAGE among a procedure's modules. console's
  `TestSystemFTNRTL` and `TestSystemPLIRTL` run both procedures.
- **The older VMS rounds.** Four rounds build a library from its
  sources as VMS did: `testdata/ftn86`, `f90r`, and `vms88` (FTNRTL)
  and `pli137` (PLIGRTL). Each one's files now copy the message source
  to the exchange volume and run `MESSAGE` before the LINK, so the next
  run at the VAX builds the library with its messages. The generators
  (`gen.go` in three of them) tell a message source from a MACRO
  module, and `vms88`'s two files were changed by hand. `pli137`'s
  generator also writes MOUNT as the committed files have it; its
  files were not regenerated beyond the message lines, because a
  regeneration adds the nine corpus programs of Phase 205, which are
  the next round's. The console tests that replay the rounds allow the
  step that VMS's logs lack: VMS's MESSAGE leaves `%X00000001` in
  `$STATUS`, where MACRO and LINK leave `%X10000001`
  (`rtlBuiltCleanly`, `ftn86Statuses`). `TestFTNRTL` and `TestPLIRTL`
  compile the message source with MESSAGE.
- **The R cases of the probe** keep their place in the oracle's list,
  with their true reasons. R01: govax answers as VMS does for the FOR,
  MTH, OTS, STR, and LIB values, and its PLI text is its own (VMS's
  "PL/I ERROR condition." ends with a period; Phase 119's Decision
  16). R02 runs MBF.EXE, which is linked with VMS's FORRTL. R03 names
  SHRIMGMSG and PLIMSG, VMS's own files.
- **Found, not changed:** VMS 7.3's symbols have FOR$_FLOUNDEXC and
  FOR$_VECALIGNEXC at numbers 300 and 301, where govax has NOTCONFOR
  and ALREADYALLOC of its own (Phases 109 and 110). FTNRTL raises
  FOR$_NOTFOD and FOR$_NOBACK (`^X00188844`, `^X0018884C`, numbers 264
  and 265), which have no text: VMS's texts for those numbers were
  never probed. Both go to DEVIATIONS.md in subtask 13.

### 2026-12-30: Subtask 11, pointer files

A message pointer in an image leads to its file.

- **The search** (`corevms/imagemessages.go`, "Message pointers").
  `findMessage` walks the image's list as before. At a pointer it
  searches the pointer's file, read the first time that a value is not
  found before the pointer. The file therefore stands where the pointer
  stands, before the process message file, as VMS has it (T04). The
  list of files read is kept with the image's sections and goes with
  them, so the file still serves DCL's report of the image's final
  status (T01's `MBP X`).
- **The reader** (`machine/imagemessages.go`, `readMessagePointer`).
  The image activator gives each process a reader with the list of its
  sections. The reader finds the file on the mounted volumes with the
  default `SYS$MESSAGE:.EXE`, the highest version
  (`rms.FindMessageFile`, T03), and reads it whole. The file must be a
  message file by SET MESSAGE's rule, which moved to
  `vmsimage.MessageFileEntries` so that both use one definition.
- **A missing file is no error** (T02). The reader returns nothing for
  a file that is not there, that the process may not read, or that is
  not a message file, and the value then has no message. Nothing is
  told to the user.
- **Access** (Decision 11). The file is read with the process's own
  credentials: `Environment.OwnCredentials` are the process's
  credentials without the privileges that only the running image gave
  it. For an image installed with privileges, only executive- and
  kernel-mode logical names lead to the file, as they lead to the
  image's shareable images. So an installed image with READALL shows a
  user nothing of a file that the user could not read, and a user's
  logical name does not choose the file that a privileged image reads.
  multitest's `TestMessagePointer214Access` holds both rules: each rule
  was taken out in turn, and the test failed each time.
- **The probe.** T01 to T04 of `msg214b` and L04 of `msg214` match VMS
  and are off the oracles' lists of differences, in the run with
  govax's own images and in the run with VMS's.
- **Tests.** corevms's `TestMessagePointers` (the order, the one read
  for each list of images, a missing file, the rundown) and
  `TestOwnCredentials`.
- **HELP.** MESSAGE's `/FILE_NAME` says when the file is read, that a
  missing file is no error, and whose access reads it.
- **Unconfirmed**, govax's choices, none seen by the probe:
  - Whether VMS looks again for a file that it did not find, within one
    run of an image. govax asks once for each list of images.
  - Whether VMS follows a pointer that is inside a pointer's file, or
    in the process message file. govax follows neither: only an image's
    own pointers are followed, so a lookup opens at most one file for
    each pointer of the image.
  - Whether VMS's test of a pointer's file is its test of SET MESSAGE's
    file. govax uses one rule for both.
  - Which access VMS opens the file with in an installed image, and
    whether a user-mode logical name leads a privileged image to the
    file. Decision 11 chose the safe answer for both.
  - Whether a user-mode logical name leads a plain image to another
    file. govax follows it, as RMS does for any file that the process
    opens.
- **No second round at the VAX.** The open rules above are edge cases
  that the safe choice settles. They are added to the second-round
  questions, to be asked if a later round runs for another reason.
  The other half of the subtask's second round, govax's own object
  module and message file read by VMS, is in the checklist of the
  hands-on check (subtask 13).

### 2026-12-30: Subtask 12, the random test and the security review

- **`TestMessageRandom214`** (`internal/message/random_test.go`). Each
  case makes one to five message source files at random: facilities
  from a pool of four numbers, `.SEVERITY`, `.BASE`, names of 1 to 20
  characters in either case, `/FAO_COUNT`, `/USER_VALUE`,
  `/IDENTIFICATION`, a severity qualifier, texts of every printable
  character in either delimiter, texts of up to 255 characters, and
  trailing comments. The modules go into the program, into a shareable
  image that the program calls, behind a pointer whose file is in
  SYS$MESSAGE, and into the process message file. MESSAGE and LINK
  build them, and a MACRO program asks `$GETMSG` for every defined
  value, with a severity and control bits of the lookup's own, and for
  values that nothing defines. The model is the list of generated
  definitions, searched in order. It predicts the line, the status
  (`SS$_BUFFEROVF` for a line that the buffer cuts short), and the
  longword at OUTADR. A case is its seed (`GOVAX_MSG_SEED`,
  `GOVAX_MSG_RANDOM`). 4,000 cases ran: 8,482 modules, 58,043 lookups,
  759 lines cut short. An ordinary run has 60.
- **What the random test found.** No fault of govax's in the path. Two
  faults of the model, each a rule worth knowing:
  - *An image's own messages come before its pointers' files*, whatever
    the order of the LINK command. A message module's program sections
    are read-only and a pointer module's are writable, so they are two
    image sections with a vector each, the read-only one first. This is
    the second-round question of subtask 5, still unconfirmed on VMS.
  - *Facility 2047 with the customer's bit is GOVAX*, which the
    system's messages have, so a value there that no module defines
    has the system's text.
- **LINK and a symbol that two modules define.** Two message modules
  that name one facility both define `name$_FACILITY`, and govax's LINK
  refuses the second definition ("is defined more than once"), whatever
  its value. The test gives each facility a name of its own. What
  VMS's LINK does is on no record that govax may use: the manuals at
  hand do not say, and no probe has linked such modules (`msg214b`
  compiled its second module `/NOSYMBOLS`). It is a question for the
  hands-on check, and an entry for DEVIATIONS.md in subtask 13. Until
  then a facility in two source files is compiled as one module
  (`MESSAGE A+B`), or all but one module with `/NOSYMBOLS`.
- **The security review** is SECURITY.md's Survey 9 (Appendix J): ten
  findings, three fixed.
  - **S9-1 (High).** The reader parsed a message section once for each
    vector entry that named it, in each vector of an image, and copied
    a record's text for each index entry that named the record. A
    crafted file could cost thousands of times its size.
    `section.Reader` now reads all the vectors of one file: one parse
    for each section, a budget of the file's own size for the sections
    together, and names and texts that share one copy of the section's
    bytes. Found by reading, and not built at full size.
  - **S9-2 (Medium).** A message file had no limit of size. It has
    one now, `vmsimage.MaxMessageFile`, 4,096 blocks, checked before
    the file is read (`rms.ReadRawFileUpTo`). SET MESSAGE answers
    `SS$_VASFULL` for a larger file, which is unconfirmed. The files of
    one image list's pointers share one such budget
    (`corevms.MaxPointerFiles`).
  - **S9-3 (Medium).** A text of the process message file is formatted
    with the `$FAO` arguments of the image that shows it, so its
    directives read that image's memory. While an image installed with
    privileges runs, the process message file is not searched
    (`findMessage`). DCL's report of the image's final status, after
    rundown, uses the file again. Whether VMS does the same is
    unconfirmed, and the rule is in the questions for the hands-on
    check.
  - The rest are notes with tests: the pointer's file and whose access
    reads it (S9-4, subtask 11), SET MESSAGE under the access checks
    and the host lock, with one answer for a host file whether it is
    there or not (S9-5), what a pointer's text can find (S9-6), a
    process message file reaching no other process (S9-7), the design
    that a file can replace any text for its process (S9-8, accepted),
    the search reading govax's list and not memory (S9-9), and the
    fuzzers (S9-10).
- **Tests.** section's `TestReaderSharesSections`, `TestReaderBudget`,
  `TestParseSharesText`; vmsimage's `TestMessageVectorsRepeated`; rms's
  `TestFindMessageFile`, `TestReadRawFileUpTo`; corevms's
  `TestProcessMessageFilePrivilegedImage` and the budget in
  `TestMessagePointers`; multitest's `TestMessageSecurity214Files`,
  `TestMessageSecurity214Processes`, and
  `TestMessageSecurity214Privileged`. The fuzzers ran 15 to 20 seconds
  each with no finding.
- **HELP.** SET MESSAGE has the limit and the rule for an image that is
  installed with privileges. MESSAGE's `/FILE_NAME` has the logical
  names of such an image and the limit of the pointers' files.
- **For the hands-on check** (subtask 13's checklist): what VMS's LINK
  says of two message modules of one facility, and whether an image
  installed with privileges is shown the texts of the process message
  file.

### 2026-12-30: Subtask 13, the documents

- **USERS-GUIDE.md.** A new section, "MESSAGE", in section 6.5: the
  command, a message source file, a program that signals two of its
  messages, the source statements, the qualifiers, errors in a source,
  message files and pointers, and the differences from VMS. Its
  example, WIDGET.MSG and ORDER.MAR, goes from the source to the signal
  and to DCL's report of the final status. "SET MESSAGE" gained the
  pointers' place in the search, the limit of 4,096 blocks, and the
  rule for an image that is installed with privileges. `govax message`
  is in the table of subcommands, which had left it out.
- **MACRO32-MANUAL.md.** "Messages of a program or a library", in
  section 10: a shareable image, GAUGESHR, with a message module of its
  own, the message symbols made universal, and a program that signals
  the status that the library returned.
- **FORTRAN-MANUAL.md** (section 8, "Messages of your own": an EXTERNAL
  name and `%VAL(%LOC(name))`) and **PLI-MANUAL.md** (section 12.3:
  GLOBALREF VALUE and `%INCLUDE LIB$SIGNAL`), each with a program that
  signals WIDGET's messages. **JSON-LIBRARY.md** points to the MESSAGE
  section.
- **Every example was run** at a scratch govax of this build, in one
  procedure, and each line of output in the four manuals is a line of
  that run.
- **VAX-VMS-INTERNALS.md.** "The text of a message" in section 10.7:
  the three places and their order, the sections of an image and the
  activator's part, pointers, why the search reads lists and not
  memory, and the three rules that protect the system. Two lines in
  section 10.10, and three rows in the map of the source.
- **DEVIATIONS.md.** A Phase 214 entry at the head of "System
  services": the known differences (wildcards in MESSAGE's sources, FOR
  numbers 300 and 301, `FOR$_NOTFOD` and `FOR$_NOBACK` without text),
  what is kept by choice, and every unconfirmed rule of the log. The
  Phase 26 entry's sentence and the Phase 174 entry's item are marked
  resolved, and the line in "Features that are missing" is replaced by
  the one feature that is still missing.
- **A stale reason found.** `TestRUN174Oracle` still listed R10's two
  pieces as "govax has no SET MESSAGE". The messages agree with VMS's
  since subtask 7. The pieces still differ, by where the prompt falls
  between them, and the reason says that now.
- **The workaround corrected.** Subtask 12's note for two message
  modules of one facility named `/NOSYMBOLS` as a way around LINK's
  refusal. A module compiled so defines none of its messages' symbols,
  so the program's references to them fail. The one way is one module,
  `MESSAGE A+B`. VMS's help text has LINK's MULDEF message
  (`testdata/msg157`), with no severity and no rule for equal values,
  so the question stays in the hands-on check.
- **PLAN.md** has the summary and **CLAUDE.md** the map: the phase,
  `internal/message`, the lookup in `corevms`, the rule for a file that
  govax opens for an image without the program's asking, Survey 9, and
  the `message` subcommand.

### 2026-12-30: The hands-on check

- **The author's hands-on check** passed the same day, at the simh VAX,
  with the files that govax made used there ("The author's hands-on
  check"). It finished the phase.
- **What the check did not record.** Steps 8 to 10 ask how VMS answers
  where govax has a rule of its own. The author's report gives no
  answers to them, so those rules stay marked unconfirmed here, in
  DEVIATIONS.md, and in SECURITY.md, and the questions are in "Where
  things stand".
- **Finding numbers corrected.** The rule for an image installed with
  privileges is SECURITY.md's S9-3. Step 9 below and DEVIATIONS.md
  called it S9-1, and DEVIATIONS.md gave S9-3 with S9-2 for the limits
  on size, which are S9-2 alone.

## The author's hands-on check

**Result (2026-12-30):** the author completed the check at the simh VAX
successfully, and that included using there the files that were
generated on govax (step 7). The author reported no finding. The
report does not say what VMS answered to the questions of steps 8 to
10, which stay open ("Where things stand").

The oracles hold govax to VMS's answers, and the tests build and run
every example. What they cannot do is run VMS on files that govax
made, ask VMS the two questions that the probes left out, or judge
whether the manuals serve someone who writes a message file for the
first time. Each step at govax has the answer that a scratch govax
gave 2026-12-30.

**At govax**

1. **From source to signal.** Follow USERS-GUIDE.md's "MESSAGE"
   section with its two files, WIDGET.MSG and ORDER.MAR:
   `MESSAGE/LIST WIDGET`, `MACRO ORDER`, `LINK ORDER,WIDGET`,
   `RUN ORDER`. The run shows `%WIDGET-I-SHIPPED, 3 widgets shipped`,
   `%WIDGET-E-NOSTOCK, no widgets of type SPROCKET are in stock` with a
   traceback, and DCL's `%WIDGET-E-NOSTOCK, no widgets of type !AS are
   in stock`. `$STATUS` is `%X0801800A`, and `F$MESSAGE` of it
   afterwards is `%NONAME-E-NOMSG, Message number 0801800A`. Is the
   section enough to write a message file of your own from?
2. **A message file.** `LINK/SHAREABLE=WIDGETMSG WIDGET`, `SET MESSAGE
   WIDGETMSG`, and `WRITE SYS$OUTPUT F$MESSAGE(%X0801800A)` gives the
   NOSTOCK text. `SET MESSAGE/NOFACILITY/NOSEVERITY/NOIDENTIFICATION`
   and `RUN ORDER` show the texts alone (`No widgets of type SPROCKET
   are in stock`).
   `SET MESSAGE/DELETE` and
   `SET MESSAGE/FACILITY/SEVERITY/IDENTIFICATION/TEXT` put things back.
3. **A pointer.** The five commands of "Message files and pointers"
   and `RUN ORDER` give the output of step 1. After
   `DELETE SYS$MESSAGE:WIDGETMSG.EXE;*` the run shows
   `%NONAME-I-NOMSG, Message number 0801801B` and
   `%NONAME-E-NOMSG, Message number 0801800A`.
4. **The other languages.** ORDERF of FORTRAN-MANUAL.md's section 8,
   ORDERP of PLI-MANUAL.md's section 12.3, and the GAUGE library of
   MACRO32-MANUAL.md's "Messages of a program or a library", each with
   the output that its manual shows.
5. **The libraries' messages.** `SET MESSAGE SYS$MESSAGE:JSONMSG` and
   `WRITE SYS$OUTPUT F$MESSAGE(%X0FF9800A)` give `%JSON-E-SYNTAX, text
   is not valid JSON`. `HELP MESSAGE` and `HELP SET MESSAGE` read well.

**At the simh VAX**

6. **The JSON sources with VMS's Message utility.** Copy
   `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]` to the VAX as in Phase 213's
   check, and run `@BUILDJSONRTL`, which now compiles JSONMSG.MSG with
   `MESSAGE` and links the module into the library. JSONDEMO with a
   file that is not JSON should end with `%JSON-E-SYNTAX, text is not
   valid JSON`, from VMS's `$PUTMSG`.
7. **govax's files read by VMS.** Take WIDGET.OBJ and WIDGETMSG.EXE of
   steps 1 and 2, as govax made them, to the VAX with ORDER.MAR. There,
   `SET MESSAGE WIDGETMSG` and `WRITE SYS$OUTPUT
   F$MESSAGE(%X0801800A)` should give the NOSTOCK text, and
   `MACRO ORDER`, `LINK ORDER,WIDGET`, `RUN ORDER` should give the
   lines of step 1 (the traceback's addresses may differ).
   `ANALYZE/OBJECT WIDGET` and `ANALYZE/IMAGE WIDGETMSG` should report
   no error.
8. **Two message modules of one facility.** With these two files,
   `MESSAGE WA`, `MESSAGE WB`, and `LINK ORDER,WA,WB`:

   ```text
           .FACILITY       WIDGET,1 /PREFIX=WIDGET_
           .SEVERITY       ERROR
   NOSTOCK         <no widgets of type !AS are in stock>/FAO_COUNT=1
           .END
   ```

   ```text
           .FACILITY       WIDGET,1 /PREFIX=WIDGET_
           .SEVERITY       INFORMATIONAL
           .BASE           3
   SHIPPED         <!UL widget!%S shipped>/FAO_COUNT=1
           .END
   ```

   govax refuses the link: `%DCL-E-LINKING, linking ORDER.EXE` and
   `-GOVAX-I-REASON, DUA0:[SYSTEM.SYSMGR]WB.OBJ;1: WIDGET$_FACILITY is
   defined more than once`. What does VMS's LINK say, and does
   `RUN ORDER` then show both messages? If VMS links them, govax's
   LINK should take two definitions of one value too, a follow-up.
9. **The process message file under a privileged image.** As SYSTEM,
   with HOLDS.MAR and MINE.MSG:

   ```text
           .TITLE  HOLDS   Display a message with an argument of the image
           .PSECT  DATA,NOEXE,WRT,LONG
   HELD:   .ASCIC  /what the image holds/
   VEC:    .LONG   3                       ; three longwords follow
           .LONG   ^X0BEA800A              ; MSGB_ONE: facility 1002, message 1
           .LONG   1                       ; one FAO argument
           .ADDRESS HELD
           .PSECT  CODE,EXE,NOWRT
           .ENTRY  START,^M<>
           $PUTMSG_S MSGVEC=VEC
           MOVL    #^X0BEA800A,R0
           RET
           .END    START
   ```

   ```text
           .TITLE  MINE
           .FACILITY MSGB,1002 /PREFIX=MSGB_
           .SEVERITY ERROR
   ONE     <my file reads: !AC>/FAO_COUNT=1
           .END
   ```

   `MACRO HOLDS`, `LINK/NOTRACEBACK HOLDS`, `MESSAGE MINE`,
   `LINK/SHAREABLE MINE`, `SET MESSAGE MINE`, `RUN HOLDS`. govax shows
   `%MSGB-E-ONE, my file reads: what the image holds` and then DCL's
   `%MSGB-E-ONE, my file reads: !AC`. Then `INSTALL ADD
   dev:[dir]HOLDS.EXE/PRIVILEGED=(READALL)` and `RUN HOLDS` again.
   govax shows `%NONAME-E-NOMSG, Message number 0BEA800A` for the
   image's line and the same DCL line as before: the image is not
   shown the file's text (S9-3). Which does VMS show? govax keeps its
   rule whatever the answer, and the answer goes in SECURITY.md and
   DEVIATIONS.md. `INSTALL REMOVE` the image afterwards.
10. **If convenient**, the pointer questions of the log ("Subtask 11,
    pointer files"): with the pointer build of step 3 on the VAX, does
    a second message in one run look for a missing file again, and
    does a pointer inside the process message file lead anywhere?

## Where things stand

The phase is finished: subtasks 1 to 13 are done, the probes are run,
and the author's hands-on check passed 2026-12-30, with files that
govax made used at the simh VAX. Open:

- Three questions of the hands-on check whose answers are not
  recorded. None of them blocks anything.
  - Whether the VMS LINK accepts two message modules of one facility
    (step 8). If it does, govax's LINK should accept two definitions of
    one value too.
  - Whether VMS shows an image installed with privileges the texts of
    the process message file (step 9). govax keeps its rule whatever
    the answer.
  - Whether VMS looks again for a pointer's missing file, and whether
    it follows a pointer inside the process message file (step 10).
- The second-round questions that the log lists (2026-12-30, "Open
  after the run"), and the unconfirmed rules, which DEVIATIONS.md's
  Phase 214 entry gathers.
- Wildcards in the sources of the MESSAGE command.
- FOR numbers 300 and 301, and the texts of `FOR$_NOTFOD` and
  `FOR$_NOBACK`, which a probe of VMS's FORTRAN library would give.
