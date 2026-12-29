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

## VMS's answers (the run of 2026-12-28)

All eighteen cases passed at the VAX. What VMS 7.1 answered, and what
govax does with it:

- **A01, A02: a Stream_LF file's carriage control.** Neither COPY nor
  OPEN/APPEND gives it. The file as it was sent already has carriage
  return carriage control to F$FILE_ATTRIBUTES, which opens it, though
  its header has none (DIRECTORY/FULL of such a file says "None",
  `testdata/dcl211`'s D211.MAR). RMS reports a stream file with no
  carriage control as one with carriage return. COPY's output has it
  because COPY gives its output what RMS said of the input, and a file
  that was open for writing has it in its header afterward, because RMS
  writes back the attributes it holds. govax's RMS does the same
  (`internal/rms/streamcc.go`).
- **A01, R01: revisions.** Every open for writing counts one, whether
  or not it writes; OPEN/READ counts none. COPY of two inputs into one
  output is one revision, where govax counted two; fixed.
- **T02 to T05: TYPE of a print file.** TYPE gives its output the
  record format and attributes of the file it types, and each record
  the two control bytes it had. The log of T02 and T03, itself a print
  file, has each typed record with its own bytes (`00 8D`, `01 00`,
  `02 8D`, `8C 8D`, `01 8C`, `00 00`, `03 8A`) among DCL's `01 8D`
  records. T04's `/OUTPUT` file and T05's file, which SYS$OUTPUT was
  defined as, are print files (VFC, two bytes, the input's maximum
  record size of 80) with the same records. govax's TYPE.EXE does the
  same (`internal/dclshr/src/type.pli`'s OPEN_OUTPUT and PUT_PRINT).
- **T01: at the terminal.** A record with nothing before it is written
  over the line before, which had ended with a carriage return alone
  (`01 8D second`, then `00 8D nothing before`). A form feed before a
  record sent nothing, the terminal's page being 0. govax's driven
  terminals do the same; a host terminal, which is written a line and
  then a newline, can't.
- **R01: a directory file.** Nothing done to its entries revises it: a
  file made, renamed in, out, or within, a version or a file deleted,
  DIRECTORY of it. A change of its protection and SET DIRECTORY each
  count one. govax agrees in all fifteen. Thirty more entries took 3
  more blocks on VMS and 5 on govax: ods2 splits a full block in half,
  and VMS fills each. Open (`docs/DEVIATIONS.md`, [Phase 139]).
- **M01 to M04: MACRO's lines.** The error's line goes to SYS$OUTPUT,
  and to SYS$ERROR too when SYS$ERROR is a terminal and SYS$OUTPUT is
  not. The summary and the command line go to SYS$ERROR alone, with a
  listing and without one. govax's MACRO is a Go command and doesn't
  see either name defined as a file; that is PLAN.md's candidate, "Go
  commands on an image's footing".
- **W01, W02: placement.** The probe was at fault twice. VMS's
  DUMP/OUTPUT made a new version of its output for each file of the
  wildcard, so the SEARCH after it showed the last file's place alone;
  and VMS 7.1's DUMP refused a list of files (`%DCL-W-NOLIST`), which
  the DCL Dictionary of 7.3-1 allows. What the two runs do show: the
  free blocks before and after are govax's to the block, the index
  file's pieces are where govax's are, and the 400th file begins 6
  blocks later than govax's in W01 (4510, govax 4504) and 5 blocks
  later in W02 (3312, govax 3307). `testdata/fil211b` asks each file's
  place again.

The dry run at govax, before the VAX run, found two faults, both fixed
then:

- govax's DUMP took one file with no wildcards. It takes a list, and
  each element may have wildcards, as the DCL Dictionary of 7.3-1 has
  it (`dclcmd.DumpList`, `rms.Session.EachDump`). VMS 7.1's takes
  wildcards but no list (W01).
- F211P's macro took its control bytes as `^X8D`. In a macro's
  argument a circumflex begins a delimited string, so the bytes are
  written in decimal.

## The oracle

`internal/multitest`'s `TestFil211Oracle` runs the probe at a
single-user govax and compares each case's output with VMS's, line for
line, once the times of day, the node's name, and the bold of SEARCH's
matches are taken out. The cases that differ for a reason on record are
in `fil211Differences`, each with its reason: R01, M02 to M04, W01, and
W02. The test fails when one of them comes to match.
