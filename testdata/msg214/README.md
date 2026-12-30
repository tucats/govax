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

Not run yet.
