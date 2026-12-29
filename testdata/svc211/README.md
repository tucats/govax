# The Phase 211 services probe: answers that govax chose without VMS's

This probe is subtask 11 of `docs/planning/PHASE-211 - deviations
round.md`. `docs/DEVIATIONS.md` lists answers that govax's system
services, RMS, LIBRTL, and DCL give by govax's own choice, because no
record showed VMS's. SV211, one MACRO-32 program of cases, asks VMS 7.1
each of them on the author's simh VAX.

| File | What it holds |
| ---- | ------------- |
| `svc211.probe` | The probe: its script, the files it sends (SVC211.COM, SV211W.COM, and the source), the files it brings back (SV211.EXE, SV211.MAP), its capture |
| `svc211.script` | The cases, in the script language: S00 runs SVC211.COM, then a case for each run |
| `svc211.com` | The VMS side's setup, run by S00 in the probe's directory: the terminal, the symbol `ST`, SV211 assembled and linked, the foreign command `SV`, and SV211.DAT, a text file of two lines |
| `sv211w.com` | The procedure that a subprocess runs for the `$FORCEX` cases: a wait with no image and then two images, or an image that hibernates and then another |
| `sv211.mar` | SV211, the probe program: a foreign command, `SV case [argument]` (its opening comment lists the cases and its output's lines) |
| `vax/svc211.capture` | VMS's session, the capture `govax probe` writes |
| `vax/sv211.exe`, `vax/sv211.map` | VMS's LINK's image of SV211 and its full map, brought back from the exchange volume |

## What the cases ask

Each group names the DEVIATIONS.md entry whose question it is. `ST`,
after each run, shows `$STATUS` and F$MESSAGE's text for it.

| Case | Question | Entry |
| ---- | -------- | ----- |
| T1 | `$ASCTIM` of 17-NOV-1988 12:34:56.78 with 0, 1, 49999, 50000, 50001, and 99999 units of 100 ns added; of 31-DEC-1988 23:59:59.99 with 99999 added, where rounding would change the year; and of the delta time 0 00:00:01.23 made longer by the same amounts. Are the hundredths cut or rounded? | [Phase 26] `$ASCTIM`/`$BINTIM` details |
| T2 | `$ASCTIM` and `$NUMTIM` of the last hundredth of the year 9999, of the second after it, and of the largest absolute time; `$BINTIM` of a year of five digits | the same |
| T3 | `$BINTIM` of strings that leave fields out (`--1989 0:0:0.0`, `-JAN-1989`, `15--`, `-FEB-`, `-- 12:00`, a date with no time, a time with fields left out), and of days that a month doesn't have. The time now is shown first: the fields left out come from it | the same |
| M1, M2 | A mailbox read, or write, left waiting, then `$CANCEL` of its channel: the I/O status block. SS$_CANCEL, or SS$_ABORT? | [Phase 26] Mailbox simplifications |
| M3, M4 | The same request, then `$DASSGN` of the channel | the same |
| M5 | A read on one channel; a second channel to the mailbox is canceled, then deassigned; then the first is deassigned. Which of the three ends the request? | the same |
| G1 | A temporary global page-file section is created and written, and its pages are deleted. `$MGBLSC` by name: is it there, with what was written? Then `$DGBLSC`, and `$MGBLSC` once more | [Phase 94] A temporary page-file section after its last mapping |
| G2 | One image creates the section, deletes its pages, and exits. The next maps it by name, then deletes it; a third looks for it | the same |
| G3 | One image creates the section and exits with it mapped. The next maps it by name | the same |
| G4 | A subprocess creates the section, deletes its pages, and is gone. The parent's image maps it by name | the same |
| F1 | `$OPEN` of a file by a FAB whose FAC is 0, `$CONNECT`, `$GET`: each status, and the FAC afterward (does RMS write the implied bit back?) | [2026-10-06] A FAB asking for no access, and LIB$GET_INPUT |
| F2 | `$CREATE` by a FAB whose FAC is 0, `$CONNECT`, `$PUT` | the same |
| F3 | `$CREATE` by a FAB whose FAC is GET alone, `$CONNECT`, `$PUT`. govax refuses the `$CREATE` with RMS$_PRV | the same |
| F9 | The files that F2 and F3 made, listed and typed | the same |
| F4 | `$OPEN` of SYS$INPUT, the terminal, by a FAB whose FAC is 0, `$CONNECT`, `$GET` of a typed line | the same |
| L1 | LIB$GET_INPUT at the terminal three times: a line, Ctrl/Z, a line. Before each call the string is filled with X and the length is ^X5555. What does the call that finds the end of the file leave in them? | the same |
| L2 | The same three calls with SYS$INPUT defined as a file of two lines. A prompt at the terminal means that the routine read the terminal anyway | the same |
| E0 | Two exit handlers, B declared first and A second: the order of their calls | [Phase 210] DCL in supervisor mode: choices without a probe |
| E1 | A, when it is called, calls `$CANEXH` for B, which is still to be called: the status, and is B called? | the same |
| E2 | A calls `$CANEXH` for itself | the same |
| E3 | A calls `$CANEXH` with an address of 0, for every handler | the same |
| E4 | B is canceled before the image exits, and canceled again | the same |
| X*value* | An image exits with the status *value*, twenty-two values: what DCL writes, and `$STATUS` afterward. VMS left `%X00038004` after an exit status of -1 (`testdata/exit175`'s E11); the values look for the rule | [Phase 175] The run-time libraries as images |
| FX1 | A subprocess's image hibernates, and `$FORCEX` names the process: the control. The subprocess's log shows `$STATUS` after each step | [Phase 210] DCL in supervisor mode: choices without a probe |
| FX2 | The subprocess is in DCL's WAIT, with no image, when `$FORCEX` names it. Does the image that it runs next exit at once, as on govax? | the same |
| C*code* | A CHMS with the code, nine codes, each in a subprocess: the condition that the program's handler sees, or R0 when the instruction comes back. VMS answered `^X1234` with CLI$_INVREQTYP | the same |
| Z99 | The session goes on | |

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[SVC211]`, gets the object,
  the image, its map, SV211.DAT, SV211F.TMP, and the two logs of the
  `$FORCEX` cases.
- The process's symbols `ST` and `SV`, and its terminal's width, 132,
  until it logs out.
- Four temporary global sections, `SV211_G1` to `SV211_G4`, in
  SYSTEM's group. Each case asks for its section's deletion; one that
  VMS keeps anyway goes when the system shuts down, at the run's end.
- Temporary mailboxes with the logical name `SV211_MBX` in the job's
  table, each gone with its image.
- Subprocesses: one for G4, two for the `$FORCEX` cases (`SV211S1`,
  `SV211S2`), and nine for the CHMS cases. Each ends by itself.

Nothing on the system disk changes. The program needs no privilege
that SYSTEM doesn't have (TMPMBX for the mailboxes).

**The CHMS cases** are the only ones that could cost more than their
own output. A CHMS goes to DCL's own change mode handler, and what
VMS's DCL does with a code that it doesn't know is the question. Each
runs in a subprocess, so the command interpreter that receives it is
the subprocess's, and they are the last cases of the script. If one
ends the subprocess, the parent's `ST` shows the status, and the script
goes on.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/svc211

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings back SV211.EXE and SV211.MAP into
`vax/`; the session is `vax/svc211.capture`. `govax probe --check
testdata/svc211` loads it all without running anything. Through the
built-in `manual` connection, you start and leave VMS yourself, as
`testdata/exit175/README.md` describes.

The run takes about six minutes: the mailbox cases wait two seconds
for each request, and the `$FORCEX` cases forty seconds between them.
It is one of three that Phase 211 asks for at one sitting, with
`testdata/mar211` and `testdata/dcl211`.

## govax's dry run (2026-12-28, before the VAX run)

The probe ran at govax (build 1.3-1932) through a test in multitest:
every case passed. What govax answered, to compare with VMS:

- **T1**: the hundredths are cut. Every sum showed `.78`, the delta
  times `.23`, and 23:59:59.99 stayed in 1988.
- **T2**: the last hundredth of 9999 as it is. For the second after
  it, `$ASCTIM` returned SS$_NORMAL with `1-JAN-**** 00:00:00.99`
  (DEVIATIONS.md says SS$_IVTIME, which is no longer so), and `$NUMTIM`
  gave the year 10000. The largest time: `31-JUL-****`, the year 31086.
  A year of five digits was SS$_IVTIME from `$BINTIM`.
- **T3**: a field left out of the date came from today's date
  (`--1989` gave 28-DEC-1989 on 28 December), and one left out of the
  time from the time now, the seconds and hundredths too (`-- 12:00`
  gave 12:00:15.03). The thirty-first of April and the twenty-ninth of
  February 1989 were SS$_IVTIME. A time alone (`12:00`) was a delta
  time.
- **M1 to M4**: the I/O status block was SS$_CANCEL (`0830`) in all
  four, with the event flag set.
- **M5**: the second channel's `$CANCEL` and `$DASSGN` left the first
  channel's read waiting; the first channel's `$DASSGN` ended it with
  SS$_CANCEL.
- **G1 to G4**: `$CRMPSC` returned SS$_CREATED, and every `$MGBLSC` and
  `$DGBLSC` after the pages were deleted, or after the image that
  mapped the section exited, was SS$_NOSUCHSEC (`0978`).
- **F1**: `$OPEN`, `$CONNECT`, and `$GET` succeeded, and the FAC stayed
  0. **F2**: `$CREATE`, `$CONNECT`, and `$PUT` succeeded, the FAC 0.
  **F3**: `$CREATE` was RMS$_PRV (`0001829A`). **F4**: the typed line
  was read.
- **L1 and L2**: at the end of the file the status was RMS$_EOF, the
  string still all X, and the length still ^X5555. In L2 the routine
  read the file's two lines, and no prompt was written (DEVIATIONS.md
  says that it reads the terminal, which is no longer so).
- **E0**: A, then B. **E1 and E2**: `$CANEXH` returned SS$_NOHANDLER
  (`08F8`), and B was still called. **E3**: SS$_NORMAL, and B was
  still called. **E4**: SS$_NORMAL, then SS$_NOHANDLER, and no handler
  was called.
- **X cases**: `$STATUS` was the image's status, every value. DCL wrote
  a message for each status that is not a success and has bit 28 clear.
- **FX1**: the hibernating image ended with `%SYSTEM-F-ABORT`, and the
  next image ran. **FX2**: the wait ended normally, the first image
  after it ended at once with `%SYSTEM-F-ABORT` and wrote nothing, and
  the second ran.
- **C cases**: R0 was CLI$_INVREQTYP (`00038822`) for every code, and
  no condition was raised.

## What VMS answered (2026-12-28)

The author ran the probe on the simh VAX (VMS 7.1). Every case passed.
`vax/svc211.capture` is the session; `vax/sv211.exe` and `vax/sv211.map`
are VMS's image of the program and its map.

VMS agreed with govax's dry run in T1, T2, G1 to G4, F1, F2, F4, E0 to
E4, FX1, FX2, and thirteen of the X cases. It differed in these, and
govax now does as VMS did:

| Cases | VMS's answer | govax before |
| ----- | ------------ | ------------ |
| T3 | A time alone, `12:00`, is SS$_IVTIME: a delta time needs its day count. Each field left out of an absolute time came from the time now, as on govax | A delta time of twelve hours |
| M1 to M5 | The I/O status block of a mailbox read or write that `$CANCEL` or `$DASSGN` ended is SS$_ABORT (`002C`) | SS$_CANCEL |
| F3 | `$CREATE` by a FAB whose FAC is GET alone succeeds, and so do `$CONNECT`, `$PUT`, and `$CLOSE`. The FAC stays GET | RMS$_PRV |
| L1, L2 | At the end of its input LIB$GET_INPUT makes the string empty (blanks, in a fixed-length one) and the length 0 | Left both as they were |
| X, bit 31 set | `$STATUS` is `%X00038000` with the status, negated and multiplied by four, set in it: `%XFFFFFFFF` leaves `%X00038004`, `%XFFFFFFFE` `%X00038008`, `%X80000000` `%X00038000`, `%X80000004` `%XFFFFFFF0`. DCL still writes the message of the image's own status when bit 28 is clear | `$STATUS` was the image's status |
| C1 | After a CHMS with the code 1 the program wrote nothing more, nothing was reported, and the subprocess ended | CLI$_INVREQTYP in R0 |
| C2, C3, C4 | R0 is SS$_ACCVIO (`0000000C`) | CLI$_INVREQTYP |

Two differences are left:

- **X08000004.** VMS's `$GETMSG` gives `%X08000004` SS$_NORMAL's name
  and text, `%NONAME-F-NORMAL, normal successful completion`, though
  `%X00000004` is NOMSG. One value doesn't show the rule, and govax
  says NOMSG. The oracle lists the case.
- **The FAB's STV.** After `$OPEN` and `$CREATE`, VMS's FAB$L_STV holds
  the channel that RMS assigned (`00000050`, and `00000040` for the
  terminal). govax's RMS assigns no channel and leaves 0. The oracle
  doesn't compare the field.

The G cases settle less than they seem to. VMS deleted the section with
its last mapping, in all four, as govax does. But `testdata/priv94`'s
cases 106 and 108, with the same flags, found the section still there
when `$DGBLSC` followed `$DELTVA` at once and the pages had never been
touched. DEVIATIONS.md keeps that entry open for those two cases.

For code 1 of the C cases, govax makes the image exit with SS$_NORMAL.
That VMS's image exited, with its exit handlers called, is not
confirmed: the probe's program declared none in that case.

## The oracle

`internal/multitest`'s `TestSvc211Oracle` runs the probe itself at
govax and holds every case but S00 and Z99 to `vax/svc211.capture`,
line for line. Two things are taken out first. The FAB's STV after an
`$OPEN` or a `$CREATE` is not compared. In T3, the times that hold the
clock's own fields are checked against each system's SHOW TIME by a
table of what each string leaves out (`svc211Fields`), which VMS's
capture is held to as well. `svc211Differences` lists the one case
that differs, and the test fails if it comes to match.
