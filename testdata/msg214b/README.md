# The Phase 214 probe of the message services and SET MESSAGE

This is the second probe of
`docs/planning/PHASE-214 - message utility.md`. The first,
`testdata/msg214`, brings back the files that MESSAGE and LINK make.
This one asks how VMS 7.1 behaves: where `$GETMSG` finds the text of a
condition value and in what order, what an image's messages are worth
after the image has ended, what `SET MESSAGE` does with a file and
with its four field qualifiers, and how a message pointer finds its
file.

| File | What it holds |
| ---- | ------------- |
| `msg214b.probe` | The probe: its script, the files it sends, the files it brings back (`*.OBJ`, `*.MAP`, `*.EXE`), its capture |
| `msg214b.script` | The cases, in the script language |
| `msg214b.com` | The VMS side's setup, run by S00: the message modules, the message files, the shareable image, MB214 linked eight ways, and a foreign command for each image |
| `mb214.mar` | MB214, the probe program: a foreign command that asks `$GETMSG`, `$PUTMSG`, `LIB$SIGNAL`, or `$EXIT` about one value (its opening comment lists the operations and its output's lines) |
| `mbshrdef.mar`, `mbfordef.mar` | One symbol each, assembled before MB214 to make the two variants that need another image |
| `mbs214.mar`, `mbshr.opt` | MBSHR.EXE, a shareable image of one routine that is linked with BA's messages |
| `mb2.opt` | The options that link MB2 with MBSHR.EXE |
| `ba.msg` | The messages: facility MSGA (1001), seven messages, one of each severity |
| `bb.msg` | The same facility with other texts for messages 1 and 2, and a message 9 |
| `bo.msg` | A text of the probe's own for `RMS$_FNF` |
| `vax/` | What VMS answered: the capture and the files brought back |

## The program's images

MB214 names no message symbol. It takes the value on its command line,
in hexadecimal, so one source serves every case.

| Command | The image |
| ------- | --------- |
| `MB0` | MB214 alone, with no messages |
| `MB1` | With BA's module and BB's, BA's first |
| `MB1R` | With BB's module and BA's, BB's first |
| `MB2` | With MBSHR.EXE, which holds BA's module. MB2 has none of its own |
| `MBO` | With BO's module |
| `MBP` | With a pointer to `PROBE_DIR:BAFILE.EXE` |
| `MBQ` | With a pointer to `MSG214PF.EXE` by name only, which the manual says is looked for in SYS$MESSAGE |
| `MBF` | With VMS's FORTRAN library (it names `FOR$IO_END`), and no messages |

The message files are `BAFILE.EXE`, `BBFILE.EXE`, and `BOFILE.EXE`,
each one object module linked alone with `/SHAREABLE`.

The values, all in facility MSGA, which is `BE9` in a value (1001 with
the customer bit):

| Name | Value | Severity |
| ---- | ----- | -------- |
| ONE | `0BE9800A` | error |
| TWO | `0BE98012` | error, two FAO arguments |
| THREE | `0BE98018` | warning |
| FOUR | `0BE98021` | success |
| FIVE | `0BE9802B` | informational |
| SIX | `0BE98034` | severe |
| USER | `0BE9803A` | error, user value 200 |
| NINE | `0BE9804A` | error, only in BB |

`GETMSG`'s line shows the four bytes at `outadr` as one longword, which
the program sets to `FFFFFFFF` before the call. The low byte is byte 0.
`OUT 00C80000` is a user value of 200 and an FAO count of 0.

## What the cases ask

| Cases | What they ask |
| ----- | ------------- |
| S00 | The setup, `SYS$MESSAGE`, and the message flags of a new process as `F$ENVIRONMENT` and `F$GETJPI` report them |
| G01 to G06 | `$GETMSG`: each combination of flags, `outadr`, the value with each severity and with control bits, a value that no place has, one value in two modules of an image |
| P01 to P05 | `$PUTMSG`: with and without an FAO count, too few and too many arguments, each combination of the vector's flags, each severity, a value that no place has |
| S01, S02 | `LIB$SIGNAL` of each severity, and of a value that no place has |
| X01, X02 | An image exits with its own condition. What DCL shows then, and what `F$MESSAGE($STATUS)` shows afterwards |
| H01, H02 | A program with no messages that is linked with a shareable image that has them, and a shareable image that `LIB$FIND_IMAGE_SYMBOL` activates while the program runs |
| M01 to M08 | `SET MESSAGE` with a file: found by `F$MESSAGE` and by an image with no messages, a second file, an image's text against the file's, `/DELETE`, a system message's text replaced, files that it may refuse, a subprocess, the file specification's defaults |
| Q00 to Q12 | The field qualifiers, one and several at a time. Each case shows a utility's message, DCL's own, `F$MESSAGE`, `$GETMSG` and `$PUTMSG` with no flags and with all four, a signal, an image's exit, `F$ENVIRONMENT("MESSAGE")`, and `F$GETJPI("","MSGMASK")`. Then whether one command keeps the last one's fields, and what a subprocess inherits |
| R01 to R03 | Where VMS keeps the messages of its own libraries: `F$MESSAGE` of a FOR, PLI, MTH, OTS, STR, and LIB value with no image running, `$GETMSG` from a program with and without FORRTL, and the files `SHRIMGMSG` and `PLIMSG` in SYS$MESSAGE under SET MESSAGE |
| T01 to T04 | Pointers: the file found, gone and back, in SYS$MESSAGE by name only, replaced by another, and against the process message file |
| Z99 | Everything put back, and the directory |

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[MSG214B]`, gets the object
  modules, the images, and the maps.
- **One file on the system disk, for one case.** T03 copies a message
  file to `SYS$MESSAGE:MSG214PF.EXE`, twice, and deletes every version
  at the end of the case. The script's CLEANUP deletes it too, however
  the run ends. If a run is killed outright, delete the file by hand:
  `DELETE SYS$MESSAGE:MSG214PF.EXE;*`.
- The process's message flags and its message file, which the M and Q
  cases set. Each case puts them back, and so does CLEANUP. They are
  the process's own and are gone when it logs out.
- The process's symbols (`ST`, `MB0` to `MBF`), the logical name
  `MBSHR` in its table, and its terminal's width, 132, until it logs
  out.
- Three subprocesses, each of one command (cases M07 and Q10).

The probe needs no privilege that SYSTEM doesn't have. Writing to
SYS$MESSAGE is the reason that it runs as SYSTEM.

Case Q06 turns all four message fields off. For that case the session
shows blank lines, or nothing, where messages would be. The case turns
them on again before it ends.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/msg214b

Both probes of the phase run in one sitting, in either order:

    go run ./cmd/govax probe --connection simh testdata/msg214 testdata/msg214b

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings the files back into `vax/`. The
session is `vax/msg214b.capture`. `govax probe --check
testdata/msg214b` loads it all without running anything.

The run has 47 cases and types about 500 commands. Allow twenty minutes
beside the boot and the shutdown.

The script continues after a case that VMS answers unexpectedly (`SET
FAILURE CONTINUE`). If S00's setup fails to build an image, the cases
that use it show `%DCL-W-ACTIMAGE` and the rest still run.

A dry run at govax (`--connection govax`, on a copy of the directory)
goes through all 47 cases. Until govax has MESSAGE and SET MESSAGE,
only MB0 and MBF are built there. MB214 itself was checked that way:
its operations work at govax on the system's own messages.

## VMS's answers

Run 2026-12-30 on VMS V7.1 (node SIMVAX), all 47 cases. The capture and
the files are in `vax/`. In brief:

**`$GETMSG`** (G01 to G06). The four flag bits select the fields as
the manual says, and flags of 0 mean the process's own (Q01 to Q08).
OUTADR's second byte is the FAO count and its third the user value. A
value's severity bits are not part of the search: one message answers
all eight, the last three as `?`. The control bits are ignored. A
value that no place has is `SS$_MSGNOTFND` (`%X621`) with
`%NONAME-E-NOMSG, Message number 0BE9800A`. A value with bit 15 clear
is a system message whatever its facility: `%X0BE9000A` is
`%NONAME-E-ACCVIO`. When two modules of one image define a value, the
module that was linked first answers.

**`$PUTMSG`** (P01 to P05). A vector of the value alone prints the text
with its FAO directives unformatted. With an FAO count in the vector
the arguments are used, whatever the count says (0, 1, 2, and 3 print
alike). The text alone starts with a capital letter. `$PUTMSG` of a
value that no place has prints the NOMSG line and returns success.

**LIB$SIGNAL and `$EXIT`** (S01, S02, X01, X02). A signal prints as
`$PUTMSG` does, and a severe one ends the image with the value and
`STS$M_INHIB_MSG`. DCL prints an image's final warning, error, or
severe status, and nothing for a success, an informational, or a value
with the inhibit bit. At the next prompt `F$MESSAGE` of the value is
NOMSG.

**Shareable images** (H01, H02). A program linked with a shareable
image that has messages finds them, and so does a program after
LIB$FIND_IMAGE_SYMBOL activates the image.

**SET MESSAGE with a file** (M01 to M08). `$STATUS` is `%X10000001`.
The file serves `F$MESSAGE`, DCL's report of an image's final status,
and every image's `$GETMSG`. A second file replaces the first. An
image's own sections come before the file, and the file before the
system's messages: BOFILE replaces the text of `RMS$_FNF` for TYPE and
for DCL, and the image MBO replaces it for itself only. `/DELETE`
with no file in effect succeeds. A file that is not there is
`%RMS-E-FNF` alone on the line (`%X10018292`), and the file that was
in effect is gone. A file that is not a message file (a command
procedure, an object module, a program, a pointer program, MBSHR.EXE
with its code and its messages) is `%SYSTEM-F-IVSECIDCTL`
(`%X100002E4`). `/DELETE` with a file is `%CLI-E-CONFQUAL`. A wildcard
is `%RMS-F-WLD`. The default file type is `.EXE` and the default
directory is the process's, not SYS$MESSAGE (T03). A subprocess does
not inherit the file.

**SET MESSAGE's field qualifiers** (Q00 to Q12). `JPI$_MSGMASK` is 15
at the start: 8 the facility, 4 the severity, 2 the identification, 1
the text. Each qualifier changes its own bit and keeps the rest, and
`F$ENVIRONMENT("MESSAGE")` shows all four. The mask shapes `$GETMSG`
with flags of 0, `$PUTMSG`, LIB$SIGNAL, DCL's own messages, and DCL's
report of an image's status. `F$MESSAGE` and `$GETMSG` with flags of
15 are not changed. A line after the first begins with `-` only when
the facility is shown, and with `%` otherwise. With the text off, its
FAO arguments and the lines that belong to it go too (the
`\NOSUCHVERB\` line). With every field off nothing prints. A
subprocess inherits the mask.

**The libraries' messages** (R01 to R03). `F$MESSAGE` and `$GETMSG` in
a program with no library find the texts of FOR, PLI, MTH, OTS, STR,
and LIB values: on VMS 7.1 they are the system's messages, in no
library image.

**Pointers** (T01 to T04). A pointer's file serves the image as its own
section does. A file that is not there is no error: the value is
NOMSG, and the next run finds the file when it is back. A pointer with
a name only is looked for in SYS$MESSAGE. The pointer's file comes
before the process's message file.
