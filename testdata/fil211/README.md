# The Phase 211 files probe: rules of files that govax chose without VMS's

This probe is subtask 17 of `docs/planning/PHASE-211 - deviations
round.md`. `docs/DEVIATIONS.md` lists rules of files that govax follows
by its own choice: a Stream_LF file's carriage control, TYPE of a print
file into a procedure's log, what counts as a revision, where MACRO
writes its summary, and where the file system puts a small file. The
probe asks VMS 7.1 each of them on the author's simh VAX.

| File | What it holds |
| ---- | ------------- |
| `fil211.probe` | The probe: its script, the files it sends, the blank disk it makes for DUA2:, its capture |
| `fil211.script` | The cases, in the script language |
| `fil211.com` | The VMS side's setup, run by S00 in the probe's directory: the terminal, the symbol `ST` (SHOW SYMBOL $STATUS), and F211P assembled, linked, and run |
| `f211p.mar` | F211P, which writes `F211P.PRN`: a print file (VFC records with two control bytes, `FAB$V_PRN`) of fourteen records, one for each pair of control bytes that the T cases ask about. Each record's text names its bytes |
| `f211s1.txt` to `f211s5.txt` | Five copies of a three-line text. The probe sends them as they are, so each arrives as a Stream_LF file with no carriage control |
| `f211a.com` | A01: the commands that copy or write a Stream_LF file, with the file's attributes after each |
| `f211t.com` | T02 and T03: the procedure that types the print file |
| `f211r.com` | R01: a directory file's and a file's revision counts after each operation |
| `f211m.mar` | M01 to M04: a MACRO source with one error |
| `f211w.com`, `f211w.fdl` | W01 and W02: a blank volume initialized, a run of 8-block files made on it, and each file's place shown |
| `vax/fil211.capture` | VMS's session, the capture `govax probe` writes |

## What the cases ask

| Case | Question | From |
| ---- | -------- | ---- |
| S00 | The starting point: the print file made, DUA2: loaded | |
| A01 | A Stream_LF file with no carriage control (RAT none), as a file sent from another system arrives. Its record format, record attributes, end of file, longest record, and revision count after each of: COPY alone; OPEN/APPEND, WRITE, and CLOSE; OPEN/APPEND and CLOSE with nothing written; APPEND to it; OPEN/READ; OPEN/READ/WRITE; COPY of two inputs into one output; APPEND/NEW_VERSION. Which of them gives the file carriage return carriage control? | [Phase 117] The SUMSLP close-out |
| A02, A03 | The header, the text, and the bytes of the file that OPEN/APPEND wrote to, and of COPY's output | the same |
| T01 | The print file's header and bytes, and TYPE of it at the terminal | [Phase 137] The PL/I milestone |
| T02, T03 | TYPE of the print file in a procedure whose output is a file (`@F211T/OUTPUT=file`), without and with SET VERIFY. The log is a print file too: which control bytes does each of its records get, and where do a form feed and extra line feeds go? | the same |
| T04, T05 | The same TYPE with `/OUTPUT=file`, and with `DEFINE/USER SYS$OUTPUT file` | the same |
| R01 | A directory file's revision count, end of file, and allocation after each of fifteen operations on it and in it: a file made, a second version, RENAME within, out of, and into it, a version and a file deleted, OPEN/WRITE, DIRECTORY, SET PROTECTION, SET DIRECTORY/VERSION_LIMIT, thirty files made and deleted. Then a file's revision count after COPY, APPEND, OPEN/APPEND, OPEN/READ, SET FILE/PROTECTION, RENAME, APPEND/NEW_VERSION, and OPEN/WRITE | [Phase 139] File selection |
| R02 | The directory removed | |
| M01 | MACRO of a source with an error, at the terminal, with a listing and with none: the error's lines and the summary | [Phase 113] The error-path close-out |
| M02, M03, M04 | The same with SYS$OUTPUT a file, with SYS$ERROR a file, and with each a file of its own. Which lines go to which? | the same |
| W01 | A blank volume of 21600 blocks, initialized with 16 headers and an index file that grows a block at a time. Four hundred files of 8 blocks are made on it, one at a time, by COPY/CONTIGUOUS. Where is each file put, and where do the index file's pieces go? | [Phase 113], "Where a small file is put" |
| W02 | The same with a thousand headers made beforehand, so the index file never grows | the same |
| Z99 | The session goes on, and the disk is unloaded | |

W01 and W02 gather data. If VMS's placement differs from govax's by a
rule that the two runs show, the fix is in `ods2`'s allocator, which
may be a phase of its own (Decision 8 of the phase doc).

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the capture is back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[FIL211]`, gets F211P's object
  and image, the print file, and the cases' files.
- **DUA2: is loaded with the run's own disk**, a blank file of 21600
  blocks that govax makes and deletes. The connection's DISK_LOAD puts
  it in simh's RQ2 as an RD51, so whatever was attached there is
  detached; nothing of yours is written. W01 and W02 each initialize
  it with the label F211W, mount it, fill it, and dismount it. Z99
  unloads it.
- The process's symbol `ST` and its terminal's width, 132, until it
  logs out.

Nothing on the system disk changes, and SYSTEM's own privileges are
enough.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/fil211

govax asks SYSTEM's password, builds the exchange volume and the disk,
boots, runs the cases, shuts down, and brings back the session as
`vax/fil211.capture`. `govax probe --check testdata/fil211` loads it
all without running anything. The connection must define DISK_LOAD and
DISK_UNLOAD, as the built-in `simh` and `manual` connections do
(`docs/SCRIPTING.md`, "Disks").

The run may take half an hour. W01 and W02 each make four hundred files
one command at a time and then dump four hundred headers; each has
thirty minutes before the script gives it up. It is one of four that
Phase 211 asks for at its second sitting, with `testdata/dcl211b`,
`testdata/tty211`, and `testdata/prt211`.

## govax's dry run (2026-12-28, before the VAX run)

The probe ran at govax through `TestFil211Oracle`: all eighteen cases
passed. What govax answered, to compare with VMS:

- **A01**: COPY's output has carriage return carriage control, and
  COPY's input is left as it was. OPEN/APPEND leaves the file's record
  attributes as they were, whether or not it writes; so does APPEND.
  Every one of them counts a revision but OPEN/READ. A file that
  APPEND/NEW_VERSION makes is at revision 1.
- **T02**: the log's records each have the control bytes `01 8D`. A
  record whose own control asks for more is written as extra records:
  an empty record for each extra line feed, a form feed as a byte of
  the text. Two records with no control at all are joined into one.
- **T04, T05**: the output file has variable-length records with
  carriage return carriage control, laid out the same way.
- **R01**: a directory's revision count changes only by SET PROTECTION
  and SET DIRECTORY, not by the files that come and go in it. Thirty
  more files grow it from 1 block to 6, and deleting them leaves the
  allocation at 6.
- **M02 to M04**: govax's MACRO writes its lines to the terminal
  whatever SYS$OUTPUT and SYS$ERROR are, and makes neither file. That
  is a difference on record already: MACRO is a Go command, not an
  image (`docs/planning/PLAN.md`, "Go commands on an image's footing").
- **W01**: the files go one after another from block 110, each 8
  blocks after the last. The index file grows once, by 1197 blocks at
  block 1035, when the 116th file needs a header; that file is put
  after the new piece, at block 2232, and the rest run on to block
  4504.
- **W02**: the index file never grows. The first 115 files go the same
  way, the 116th at block 1035, and the rest run on to block 3307.

The dry run found two faults, both fixed before the VAX run:

- govax's DUMP took one file with no wildcards. VMS's takes a list,
  and each element may have wildcards (DCL Dictionary, DUMP). govax's
  does now (`dclcmd.DumpList`, `rms.Session.EachDump`).
- F211P's macro took its control bytes as `^X8D`. In a macro's
  argument a circumflex begins a delimited string, so the bytes are
  written in decimal.

## The oracle

`internal/multitest`'s `TestFil211Oracle` runs the probe at a
single-user govax. Until `vax/fil211.capture` is here it only checks
that every case runs, and skips. With the capture it compares each
case's output with VMS's; the cases that differ for a reason on record
are listed in the test, each with its reason.
