# The Phase 155 second probe: a file another process is writing

These fixtures are `docs/planning/PHASE-155 - library updates.md`'s
subtask 8. The probe asks VMS (V7.1, the author's simh VAX) what DCL's
commands and the utilities do with a file that another process has open:

- a new version that process is still writing,
- an existing file it has open to update, and
- one it has open to read.

govax's whole-file writers and readers hold nothing while they work.
The phase's decisions 7 to 11 (the phase doc's S.6) settle how they
should take part. They rest on the File Applications guide's sharing
rules, and this probe checks those rules against VMS's commands.

The probe answers several questions:

- Which commands refuse such a file at once with RMS$_FLK, and with what
  message and `$STATUS`.
- Which commands share the file and read it.
- Whether any command waits.
- Whether DELETE and PURGE of an open file are refused, done, or put off
  until the file is closed.

It also checks the build chain. Can MACRO, LINK, RUN, and `@` use a
source, object, image, or procedure that another process is writing? A
FORTRAN compile writes its object file with the same RMS operations as
DCL's OPEN/WRITE does, so the probe's holder stands in for a compiler
that hasn't finished.

The VAX permits one login, so the second process is a subprocess. As in
`testdata/lbr155`, `SPAWN/NOWAIT` runs the holder, S155H.COM, which opens
the file with DCL's OPEN and keeps it open while the foreground runs
commands against it. Each holder is spawned `/INPUT=NL:`, so it doesn't
share the terminal, and nothing typed in the foreground reaches it. The
case ends it with `STOP`.

| File | What it holds |
| ---- | ------------- |
| `s155.com` | The VMS side's setup. It makes the directory `SYS$SYSDEVICE:[S155]` and copies the probe's files there. It assembles and links S155M, then copies its object file and image to `S155L.OBJ` and `S155X.EXE`. It makes `S155.TLB` (text, module ONE) and defines the symbol `TS` |
| `s155h.com` | The holder. `@S155H mode file` opens `file` and writes one record if the mode is a writer. It keeps the file open for half an hour and logs when it opened the file and with what `$STATUS`. The modes are listed below |
| `s155m.mar` | A program to assemble, link, and run |
| `s155c.com` | A procedure to run with `@` |
| `one.txt`, `rd.txt`, `upd.txt` | Text files: one to append and insert, and the files that R1 and U1 hold |
| `s155.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `vax/s155.raw` | VMS's bytes, once the probe is run |

The holder's modes:

| Mode | DCL's open |
| ---- | ---------- |
| `W` | `OPEN/WRITE`: a new version, sharing nothing |
| `WR` | `OPEN/WRITE/SHARE=READ` |
| `WW` | `OPEN/WRITE/SHARE=WRITE` |
| `RW` | `OPEN/READ/WRITE` of the highest version, sharing nothing |
| `R` | `OPEN/READ` |

## What the cases ask

Each case follows the same pattern:

1. It spawns a holder and waits three seconds for the holder to open its
   file.
2. It runs commands against the file. `TS` writes the time and
   `$STATUS` after each one, so the log shows how each command ended and
   whether it waited.
3. It stops the holder and waits three seconds.
4. It runs any commands listed for after the holder (a DIRECTORY to see
   what a DELETE did, or a DELETE to clear the held version away).
5. It types the holder's log.

| Case | Holder | Foreground | Asks |
| ---- | ------ | ---------- | ---- |
| S00 | none | `TS` | The starting point |
| W1 | `W NEWW.TXT` | DIRECTORY/SIZE=ALL/DATE, TYPE, COPY, APPEND to it, SEARCH, DIFFERENCES, LIBRARY/TEXT/INSERT, COPY a new version above it, TYPE (the new one), `DELETE NEWW.TXT;1`, DIRECTORY; after: DIRECTORY/SIZE=ALL | What each command does with a new file being written. Is DELETE of it refused, done, or put off until it is closed? |
| W2 | `WR SHRR.TXT` | TYPE, COPY, SEARCH, APPEND to it, `DELETE SHRR.TXT;1`; after: DIRECTORY/SIZE=ALL | Do readers share a writer that shares reading, and is a writer kept out? |
| W3 | `WW SHRW.TXT` | TYPE, COPY, APPEND to it | Does a writer that shares writing let them all in? |
| U1 | `RW UPD.TXT` | TYPE, COPY, LIBRARY/TEXT/INSERT, COPY a new version above it, PURGE, DIRECTORY; after: DIRECTORY/SIZE=ALL | An existing file opened to update, sharing nothing: do readers get in, and what does PURGE do with it? |
| R1 | `R RD.TXT` | TYPE, APPEND to it, COPY a new version above it, PURGE, DIRECTORY; after: DIRECTORY/SIZE=ALL | A reader that shares nothing: does another reader get in, is a writer kept out, and what does PURGE do? |
| M1 | `W S155M.MAR` | `MACRO S155M`; after: `DELETE S155M.MAR;2` | Does MACRO read a source that is still being written? |
| L1 | `W S155L.OBJ` | `LINK S155L`; after: `DELETE S155L.OBJ;2` | Does LINK read an object file that is still being written? This is the case of a FORTRAN compile that hasn't finished |
| X1 | `W S155X.EXE` | `RUN S155X`; after: `DELETE S155X.EXE;2` | Does RUN activate an image that is still being written? |
| C1 | `W S155C.COM` | `@S155C`; after: `DELETE S155C.COM;2` | Does `@` run a procedure that is still being written? |
| Z99 | none | DIRECTORY/SIZE=ALL/DATE, LIBRARY/TEXT/LIST, SHOW PROCESS/SUBPROCESSES | What is left: the versions, the library's modules, and no holders |

A command that might wait is allowed 400 seconds.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/shr155-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/shr155/exchange.cmd

   It writes `testdata/disks/shr155-exchange.dsk` (local only,
   gitignored).

2. Start simh behind the driver, with this probe's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/shr155/s155.script --log testdata/shr155/vax/s155.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/shr155-exchange.dsk

   S155.COM copies from `DUA1:`. If you attach another unit, change
   `DUA1:` in its COPY line.

3. Boot and log in at the console. Use any account that may create
   `SYS$SYSDEVICE:[S155]`; SYSTEM will do. Then set up:

        $ MOUNT DUA1: SHR155
        $ @DUA1:[000000]S155

   S155.COM ends with a DIRECTORY and SHOW TIME, at a `$ ` prompt, with
   the default `SYS$SYSDEVICE:[S155]`. Expect `%DELETE-W-SEARCHFAIL` the
   first time, because there is nothing to delete.

4. Press `Ctrl+\`. The script runs on its own, for a few minutes, or
   longer if VMS's commands wait. Don't type meanwhile: your keys are
   dropped (`Ctrl+\` stops the script). It ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again. Put things
   right by hand:

   - `STOP S155W1` (or the case's own name: `S155` followed by the case
     id) ends a holder.
   - `SHOW PROCESS/SUBPROCESSES` lists the holders.

   Then press `Ctrl+\` to go on with the next case, or give `--start id`
   before the `--` to begin at a particular case. Don't leave a case's
   holder running into the next case.

5. Remove what is left:

        $ SET DEFAULT SYS$LOGIN
        $ DELETE SYS$SYSDEVICE:[S155]*.*;*
        $ SET SECURITY/PROTECTION=(O:RWED) SYS$SYSDEVICE:[000000]S155.DIR
        $ DELETE SYS$SYSDEVICE:[000000]S155.DIR;
        $ DISMOUNT DUA1:

   Copy `testdata/shr155/vax/s155.raw` back with the repository.

## What VMS did

The author ran the probe on 2026-12-08 (`vax/s155.raw`). Nothing waited:
every refusal came at once, `-RMS-E-FLK, file currently locked by
another user` under the command's own message. The phase doc's decision
9 lists each message and `$STATUS`.

- **A new file being written, sharing nothing (W1).** DIRECTORY listed
  it, with 0 blocks used. TYPE, COPY, APPEND, SEARCH, DIFFERENCES, and
  LIBRARY/INSERT were refused. COPY made a new version above it at once,
  and TYPE read that version. `DELETE NEWW.TXT;1` was refused
  (`%DELETE-W-FILNOTDEL`), and both versions stayed.
- **Shared writers (W2, W3).** TYPE and SEARCH read the file. They found
  no records (SEARCH said `%SEARCH-I-NULLFILE`), because the holder's
  record wasn't yet written out. COPY and APPEND were refused under both
  holders, and DELETE was refused under /SHARE=READ.
- **An existing file open to update (U1).** TYPE, COPY, and LIBRARY's
  input were refused. COPY made a version above it, and PURGE of the
  held version was refused (`%PURGE-W-FILNOTPUR`).
- **A file open to read (R1).** TYPE read it, and APPEND was refused.
  COPY made a version above it. PURGE deleted the held version,
  `$STATUS` success, and it was gone from the next DIRECTORY.
- **The build chain (M1, L1, X1, C1).** MACRO, LINK, RUN, and `@` of a
  new version being written were all refused:
  - MACRO gave `%MACRO-E-OPENIN`, and LINK gave `%LINK-F-OPENIN`.
  - RUN gave `%DCL-W-ACTIMAGE` and `-CLI-E-IMGNAME`, naming the image
    by its physical device and without a version.
  - `@` gave `%DCL-E-OPENIN`, naming the file without a version.

  RUN and `@` ended with `$STATUS` RMS$_FLK.
- **What was left (Z99).** LIBRARY's refused insert put no module in
  the library, but it moved the library's revision date on. When STOP
  ended the shared writers, their records were lost (SHRR.TXT and
  SHRW.TXT have 0 blocks). The unshared writer's record was kept
  (NEWW.TXT;1). SHOW PROCESS/SUBPROCESSES listed no holders.

## What govax does before the probe

The script was run on govax on 2026-12-08, with a scratch volume as
`SYS$SYSDEVICE` (its SENDs piped to a console). These are govax's
answers before subtasks 9 and 10. Of them, only TYPE's and
DIFFERENCES' match VMS's ("What VMS did").

- **TYPE and DIFFERENCES** are openers. They refused a file held with no
  sharing at once with RMS$_FLK: TYPE gave `%TYPE-W-OPENIN` and
  `$STATUS` %X10951098 (W1, U1), and DIFFERENCES gave `%DIFF-F-OPENIN`
  and %X106C109C (W1). TYPE read a file held `/SHARE=READ` or
  `/SHARE=WRITE` (W2, W3), and one held to read (R1).
- **COPY's input, SEARCH, and LIBRARY/INSERT** take part in nothing:
  - COPY read every held file (W1, W2, W3, U1), including the record of
    a new version that wasn't closed yet.
  - LIBRARY/TEXT/INSERT inserted NEWW and UPD.
  - SEARCH gave RMS$_FNF for the new file (W1) and read the shared one
    (W2).
- **APPEND to a held file** gave `%APPEND-E-OPENOUT` over RMS$_FNF in
  every case (W1, W2, W3, R1), %X107110A2. It reports the wrong reason:
  APPEND to the same files with no holder works.
- **COPY to a new version** above a held file was done at once (W1, U1,
  R1).
- **DELETE and PURGE of a held file** were done, and the version was gone
  from the next DIRECTORY at once. This happened with `DELETE NEWW.TXT;1`
  and `DELETE SHRR.TXT;1` while the writer held them (W1, W2), and with
  PURGE of the version held to update or to read (U1, R1).
- **MACRO, LINK, RUN, and `@`** read the new version being written. Each
  read the holder's one record:
  - MACRO assembled it (`VAX-E-BADOPCODE`) and wrote `S155M.OBJ;2` (M1).
  - LINK called it not an object module (L1).
  - RUN gave `-IMGACT-F-BADHDR` (X1).
  - `@` ran it as a command (`%DCL-W-ABVERB`, C1).
- **SHOW PROCESS/SUBPROCESSES** is IVQUAL, as in `testdata/lbr155`.

No command waited.

Subtasks 9 and 10 made govax do as VMS did: every refusal above is now
VMS's, with its message, name, and `$STATUS`.

## The oracle test

`internal/multitest`'s `TestShr155Oracle` sets a multiuser govax up as
`s155.com` set the VAX up, types `s155.script` at its console, and holds
what govax sends to the log, one SEND at a time, with the times masked.
The WAITs of three seconds that let a holder open its file are half a
second, masked back to VMS's text. Its differences, each with its
reason, are `shr155Differences`: the places where VMS's log has a SEND's
output in a later piece, and govax's own (the block counts of a file
open to write, a shared writer's records, IMGNAME's node, SHOW
PROCESS/SUBPROCESSES), which DEVIATIONS.md's Phase 155 entry lists.
