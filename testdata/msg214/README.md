# The Phase 214 probe of the Message utility: the files that it makes

This is the first probe of
`docs/planning/PHASE-214 - message utility.md`. The manuals define the
message source language and the MESSAGE command. None of them gives
the layout of a message section, the form of the object module that
MESSAGE writes, the format of its listing, or the text of its
diagnostics. The probe compiles message sources of govax's own with the
VMS 7.1 MESSAGE, links the object modules with the VMS LINK, and brings
back every file that results. govax's utility and its section reader
are written from those files.

No VMS message file and no VMS code is read. The one look at a VMS
image is case V01, which keeps ANALYZE/IMAGE's report of the image
sections of `SYS$SHARE:FORRTL.EXE`, to show whether VMS's FORTRAN
library carries a message section or a pointer. The author allowed it
(question 6 of the phase's plan).

The second probe, `testdata/msg214b`, asks how the message services
and SET MESSAGE behave.

| File | What it holds |
| ---- | ------------- |
| `msg214.probe` | The probe: its script, the files it sends, the files it brings back (`*.OBJ`, `*.LIS`, `*.ANL`, `*.MAP`, `*.EXE`), its capture |
| `msg214.script` | The cases, in the script language |
| `msg214.com` | The VMS side: with no parameter, the terminal and the symbol `ST`; with `E nn`, source `Enn.MSG` compiled with a listing and its object module analyzed |
| `ma.msg` | The smallest source: one facility, three messages |
| `mf.msg` | Every statement and qualifier of the language, in valid forms |
| `mt.msg` | Five facilities, with `/SYSTEM` and `/SHARED` |
| `mg.msg` | A source with no `.TITLE` and no `.IDENT` |
| `ml.msg` | 300 messages, each text a different length |
| `e01.msg` to `e40.msg` | One question each: a limit, a mistake, or a form that the manual leaves open. The second line of each says what it asks |
| `mn214.mar` | MN214, a main program that names MA's three message symbols and exits with the first |
| `vax/` | What VMS answered: the capture and the files brought back |

## What the cases ask

| Cases | What they ask |
| ----- | ------------- |
| S00 | The VMS version, whether `SYS$SYSTEM:MESSAGE.EXE` is there, and the names of the files in SYS$MESSAGE |
| C01 to C12 | The command: the files that it writes by default, `/LIST`, `/OBJECT`, `/NOOBJECT`, `/FILE_NAME` with `/TEXT`, a source that is not there, two sources in one command, `/NOSYMBOLS` with `/NOTEXT`, `/VAX`, a source with no title |
| A01 to A05 | `ma.msg` compiled five ways: the default, `/NOSYMBOLS`, `/NOTEXT`, a pointer to a file in a directory, a pointer to a file by name only. Each with a listing and ANALYZE/OBJECT's report |
| F01 to F03 | The three larger sources, the same way |
| L01, L02 | A message file: the object module linked alone with `/SHAREABLE`, with and without symbols |
| L03 to L07 | MN214 linked with the message module, with each pointer, with the `/NOTEXT` module, and with three message modules. Each is run, which shows what DCL makes of an image that exits with its own condition |
| L08, L09 | Message files of the larger sources, and one from three modules |
| L10 | A message module linked alone as a program, and run |
| L11 | The message module taken from an object library |
| V01 | ANALYZE/IMAGE's report of FORRTL.EXE |
| E01 to E40 | The sources with one question each |
| Z99 | The directory, with sizes |

Each LINK writes a full map, and each image has ANALYZE/IMAGE's report.
After each run of a program the script shows `F$MESSAGE` of the same
value, which says whether the text outlives the image.

`MSGA_ONE`, the value that MN214 exits with, is `%X0BE9800A`: facility
1001 with the customer bit (`BE9`), the facility-specific bit, message
1, severity error.

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[MSG214]`, gets every file
  that the cases make.
- The process's symbol `ST` and its terminal's width, 132, until it
  logs out.

Nothing on the system disk changes. The probe needs no privilege.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/msg214

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings the files back into `vax/`. The
session is `vax/msg214.capture`. `govax probe --check testdata/msg214`
loads it all without running anything.

The run has 74 cases and types about 200 commands. Allow ten minutes
beside the boot and the shutdown.

The script continues after a case that VMS answers unexpectedly (`SET
FAILURE CONTINUE`), because an unexpected answer is a finding. If
MESSAGE itself is missing, S00 shows it and every case after it fails
quickly.

A dry run at govax (`--connection govax`, on a copy of the directory)
goes through all 74 cases. Until govax has the command, each MESSAGE
is `%DCL-W-IVVERB` there.

## VMS's answers

Run 2026-12-30 on VMS V7.1 (node SIMVAX), all 74 cases. The files are in
`vax/`. `docs/planning/MESSAGE-FORMAT.md` is the specification written
from them, and the phase doc's log has the findings in full. In brief:

**The command.** The processor names itself `Message T02-12`. `MESSAGE
MA` writes MA.OBJ and no listing. `/NOOBJECT/LIST` writes the listing
alone. `MA+MG` and `MG,MA` both make one module. `/FILE_NAME` with
`/TEXT` is DCL's `%DCL-W-CONFLICT`. A source that is not there is
`%MESSAGE-F-SEARCHFAIL` with `-RMS-E-FNF`. `/VAX` is accepted. A
successful run ends with `$STATUS` 1 and prints nothing. A run with
errors prints each line in error with its number, the message under
it, and a count line, and writes no object module. Its `$STATUS` is the
worst error's value with `STS$M_INHIB_MSG` (`%X1097800A` for SYMTOOLNG,
and in E32, with a syntax error and then a missing severity,
`%X109710FC` for SYNTAX).

**The module's name.** `.TITLE`'s name, and with no `.TITLE` the
source file's name. With two sources the name is the object file's
(C07, C08), whichever source has the title. The second of two titles
or idents wins. With no `.IDENT` the version is `0`.

**The object module** (A01 to A05). The symbols are absolute and
global, written last defined first, with `facility$_FACILITY` (the
number, with the customer bit) last. The text is four program
sections: `MSG$AAAAAAAAAAA` (16 bytes, overlaid), `MSG$AAAAAAAAAAB` (a
longword, concatenated, that the linker fills with the distance to the
section), `MSG$AAAAAAAAAAC` (a zero longword, overlaid), and
`MSG$SECTION`. All four are `PIC,REL,RD,VEC,NOEXE,NOWRT`. A pointer
module has `MSGPTR$AAAAAAAA`, `MSGPTR$AAAAAAAB`, `MSGPTR$AAAAAAAC`, and
`MSGPTR$SECTION` instead, the same but writable, and the section is 8
bytes and the file specification as a counted string. `/NOTEXT` writes
the symbols only, `/NOSYMBOLS` the sections only.

**The section.** A 40-byte header, an index of 8-byte entries in
blocks of 512 bytes at most (63 entries; ML's 300 messages make a root
block of five entries over five blocks), the message records in order
of their values, and the facility table. A record keeps the
identification (15 characters at most, where the symbol may have 31),
the FAO count, the user value, and the text.

**The image.** LINK gathers the `VEC` sections into one image section
with `ISD$V_VECTOR` and `ISD$V_PROTECT` set. A message object linked
alone with `/SHAREABLE` is a three-block image of that one section. As
a program it is `%LINK-W-USRTFR`, and RUN says `%DCL-E-NOTFR`.

**After the image.** RUN of MAMAIN ends with `%MSGA-E-ONE, the first
message`. `F$MESSAGE` of the same value at the next prompt is
`%NONAME-E-NOMSG, Message number 0BE9800A`: the text does not outlive
the image. A pointer to MAFILE gives the text. A pointer to a file
that is not there, and the `/NOTEXT` module, give NOMSG.

**FORRTL.EXE** (V01) has four image sections and none is a vector: VMS
7.1's FORTRAN library carries no messages of its own.

**The sources with one question** (E01 to E40):

| Case | VMS's answer |
| ---- | ------------ |
| E01, E08 | A facility name of 10 characters, a symbol of 32: `%MESSAGE-E-SYMTOOLNG, symbol name too long`. A symbol of 31 is accepted (E07) |
| E02, E40 | Facility numbers 0, 1, and 2047 are accepted |
| E03, E04, E16 | Facility number 2048, `.BASE 4096`, `/USER_VALUE=256`: `%MESSAGE-E-BADVALUE, illegal qualifier value`. A user value of 255 is accepted |
| E15 | `/FAO_COUNT=256` and `=255` are both BADVALUE. The greatest count that is accepted is not known |
| E05, E06 | A text of 255 bytes is stored. A text of 256 bytes is accepted, and stored whole with a count byte of 0 |
| E09 | A message with no severity in effect: `%MESSAGE-E-NOSEVER, severity unspecified, ERROR used` |
| E10 | A name defined twice: `%MESSAGE-E-DUPSYM, duplicate symbol definition` |
| E11 | A message before any facility is accepted: facility 0, no customer bit, no prefix, and no row in the facility table |
| E12, E30 | No `.END`, no `.TITLE`, and no `.IDENT` are all accepted |
| E13, E14 | A record's name is cut to 15 characters. An `/IDENTIFICATION` of 10 is kept whole |
| E17 to E19, E21, E23, E32 | An open text, an unknown directive, qualifier, symbol, or severity, a facility with no number: `%MESSAGE-F-SYNTAX, error parsing 'x'`, where x is the word in error |
| E20 | Two severity qualifiers: the last wins |
| E22, E29 | One number twice: `%MESSAGE-E-DUPMSG, message code 0BF2802A already assigned to FIVE_A` |
| E24 to E28, E33 to E36 | Lower case, either delimiter, continuation, spaces, FAO directives with no count, short keywords, an empty text, two titles, an expression as the facility number: accepted |
| E31 | The number after 4095 is 0 |
| E37 | A definition after `.END` is read: NOSEVER |
| E38 | Comments only: `%MESSAGE-E-NOMSGS, no messages defined`, and an empty object file |
| E39 | A facility number under a second name: `%MESSAGE-E-CONFFAC, facility definition conflicts with previous definition`. One name with two numbers is accepted |

**What the run did not answer.** `mt.msg` did not compile: `/SHARED`
with facility numbers 1006 and 1007 is `%MESSAGE-E-SHARCONF, /SHARED
conflicts with facility number`. Cases L07 and L09, which link MT's
module, made no image, so the probe has no file of three message
modules (the second probe's MB1 has two). What `/SHARED` needs, and
the greatest `/FAO_COUNT`, are open.
