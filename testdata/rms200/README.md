# rms200: RMS and DCL on a labeled tape

Phase 200's probe (`docs/planning/PHASE-200 - RMS and DCL on tape.md`,
subtask 2). It asks VMS 7.1 to COPY files of every record format to a
labeled tape and back, to show the tape with DIRECTORY and TYPE, to
refuse what a tape can't do, to read and write a tape file with DCL's
OPEN, READ, and WRITE, and to answer F$SEARCH, F$FILE_ATTRIBUTES, and
F$PARSE about a tape's files. Then it asks for a program's RMS
services on a tape file, a service at a time: $CREATE, $OPEN, $GET,
$PUT, $REWIND, $SPACE, $DISPLAY, block I/O, the tape's FOP options, and
the services a tape refuses. VMS's answers, and the blocks it writes,
settle how govax's RMS reads and writes a tape.

The probe was written before govax's RMS knew tapes (Decision 3), so
that the author could run it while the code was written from the
manuals and tp197's `files.tap`. It was run at govax first only to try
the script.

The reels are tape images in simh's `.tap` format
(`docs/planning/TAPE-FORMAT.md`). They hold only the probe's own data,
so they may be committed.

## The files

- `rms200.probe` lists the script, the files sent, the reels, and the
  capture.
- `rms200.script` holds the cases, run at OPA0: as SYSTEM.
- `RMS200.MAR` is RMS200, the program that SETUP builds. It reads a
  command a line at a time after the prompt `RMS> ` and carries it out
  with an RMS service on its one FAB and RAB. After each service it
  writes the status and status value (`STS=%Xvalue STV=%Xvalue`); after
  a $CREATE, $OPEN, or $DISPLAY that succeeds, the FAB's fields, the
  resultant name, and the XABs' (XABDAT, XABFHC, and XABPRO but on a
  create); after a $GET, the record's size, sum, and first 64
  characters; after a $READ, the block's. Settings (RFM, RAT, FOP,
  FAC, ROP, ORG, MRS, BLS, FSZ, ALQ, DEQ, EXPIRE) are kept for the next
  $CREATE or $OPEN. The program's header lists every command.
- `RMS200L.COM` is `@RMS200L spec`: each file F$SEARCH finds, then its
  F$FILE_ATTRIBUTES items, a line each (`?` where one is refused), then
  F$PARSE's fields of its name.
- `RMS200T.TXT` is a text file, sent as it is (it arrives Stream_LF).
- `fixtures/files.tap` is tp197's `vax/files.tap`, which VMS 7.1
  wrote: the volume FILES1 with six files that COPY wrote.

SETUP makes the disk files the C and B cases copy, each with RMS200 in
its format: variable with carriage return (V.TXT), fixed 80 (F80.DAT),
VFC with print control (VFC.TXT), Stream, Stream_CR, and Stream_LF
(S.TXT, SCR.TXT, SLF.TXT), FORTRAN carriage control (FTN.TXT),
undefined (U.BIN), an empty file (E.TXT), 300 records (LONG.TXT),
records of 2044 bytes, a D record the size of a block (N.TXT), one of
2045 (M.TXT), and records of 3000 (BIG.DAT). The script's SETUP comment
gives each file's records.

## The reels

| Reel | Made as | In | Brought back to |
| ---- | ------- | -- | --------------- |
| SCRATCH | blank | MUA0: from the start (the probe's LOAD) | `vax/scratch.tap`: RMS001, with the C cases' files |
| FILES | a copy of `fixtures/files.tap` | MUA2:, write-locked, before F01 | not brought back; the fixture is never written |
| BLOCKS | blank | MUA3:, before B01 | `vax/blocks.tap`: BLK001, written with other block and record sizes |
| RMS | blank | MUA1:, before R01 | `vax/rms.tap`: RMS002, what RMS200 left, R07 having written over the rest |

## The setup

The built-in `simh` connection, or the author's copy of it, with
`TAPE_LOAD` and `TAPE_UNLOAD`, as for ans199. Nothing on the VAX needs
changing first; CLEANUP dismounts every drive and puts the default
directory back, however the run ends.

## Running it

    govax probe --connection simh testdata/rms200

The run asks for SYSTEM's password. It types some 600 commands and
should take 20 to 30 minutes.

At govax, the same probe runs with `--connection govax` (with `HOME`
set to a scratch directory, so that it is a system of its own). Give it
`--output` for the capture. Such a run also brings its reels back into
`vax/`, where they take the place of VMS's, so run it on a copy of the
directory.

## VMS's run and the oracle

The author ran the probe on simh's VAX with VMS 7.1, 2026-12-20: 22
cases, 20 passed. In C08 and B03, VMS hung in F$FILE_ATTRIBUTES, and
the RECOVER interrupted it. The capture is `vax/rms200.capture`, and
the reels are `vax/scratch.tap`, `vax/blocks.tap`, and `vax/rms.tap`.

Two tests hold govax to the run:

- multitest's `TestRMS200Oracle` runs the probe at govax, its clock
  starting at the time of VMS's run, and compares each case with VMS's
  capture and each reel with VMS's, byte for byte. C08, which VMS did
  not finish, isn't run at govax. Instead, rms's
  `TestTapeFileAttributes` holds govax to the part that VMS ran. B03
  is compared up to the point where VMS hung. The FAB$L_STV of a
  success, which on VMS was the channel, is masked.
- dclcmd's `TestRMSTapeRCases` runs RMS200 with each R case's commands
  and compares the output with the capture, as a faster check of a
  program's RMS on a tape.

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the probe's directory, SHOW DEVICE MU |
| S01 | the disk files' attributes (DIRECTORY/FULL); RMS200 itself: a command and a keyword it doesn't know, V.TXT read |
| C01 | INITIALIZE and MOUNT of SCRATCH; COPY/LOG of every disk file to the tape, `$STATUS` after each |
| C02 | DIRECTORY of the tape: brief, /FULL, /SIZE=ALL/DATE=ALL/OWNER/PROTECTION, /TOTAL, /COLUMNS=1/SIZE, /FILE_ID/SECURITY; names with `[]`, `;*`, `;0`, `%`, `[000000]`, `[FOO]`, and one not there |
| C03 | COPY of each file back to `[.BACK]`, DIRECTORY/FULL of the copies, DIFFERENCES with the originals; a wildcard COPY to `[.BACK2]` |
| C04 | TYPE of the tape's text files, a wildcard, and a file not there |
| C05 | versions: a second V.TXT, one given `;5`; COPY of `;0`, `;-1`, `;1`, `;2`, `;5`, `;6`, and none |
| C06 | DELETE, PURGE, RENAME (on the tape, and onto it), APPEND to and from a tape file, SET FILE and SET SECURITY, CREATE/DIRECTORY, a directory named on the tape, SET DEFAULT to the tape, CREATE of a tape file from the terminal |
| C07 | DCL's OPEN/WRITE, WRITE, CLOSE, OPEN/READ, READ to the end, OPEN/APPEND, OPEN/READ/WRITE of a tape file |
| C08 | `@RMS200L` of every file on the tape (F$SEARCH, F$FILE_ATTRIBUTES, F$PARSE), F$PARSE, F$SEARCH of a file not there |
| C09 | DISMOUNT/NOUNLOAD, MOUNT, a COPY to the tape mounted again, DIRECTORY |
| F01 | FILES, write-locked: DIRECTORY/FULL, `@RMS200L`, COPY of every file, TYPE, a COPY to it |
| B01 | MOUNT/BLOCKSIZE=512: files of each kind copied, DIRECTORY/FULL |
| B02 | MOUNT/NOHDR3: a long name and a fixed file copied; DIRECTORY/FULL then and after a mount with HDR3; TYPE |
| B03 | MOUNT/RECORDSIZE=80/BLOCKSIZE=800: a fixed and a variable file copied; DIRECTORY/FULL, `@RMS200L`, COPY back |
| R01 | RMS200 on RMS002: a $CREATE, $PUTs, $DISPLAY, $CLOSE; $OPEN, $GET to the end and past it, $REWIND, $FIND, $SPACE forward and back; an open of a file not there |
| R02 | the formats a program writes: fixed (a short record too), undefined, VFC, Stream, Stream_LF, Stream_CR, FORTRAN carriage control; records of 2044, 2045, and 10 bytes; MRS 3000; BLS 38, 10, and 65535; each read back; DIRECTORY/FULL |
| R03 | $PARSE and $SEARCH: `*.*;*`, `*.DAT`, `[]S*.DAT`, a name, `;0`, `[FOO]`, a name not there |
| R04 | $UPDATE, $DELETE, $TRUNCATE, $EXTEND, $FLUSH, $NXTVOL on an open file; $ERASE, $RENAME; relative and indexed creates; FOP SQO |
| R05 | block I/O: $READ of a variable and a fixed file, a short and a long buffer, a $WRITE of a file open to read; a file written by $WRITE, read by $GET |
| R06 | writing files that are there: FAC PUT on the last file and on one before it, FOP NEF, CIF, RWC at a close, POS, EXPIRE's expiration date; DIRECTORY/DATE=ALL |
| R07 | FOP RWO: a create from the start of the tape, over every file |
