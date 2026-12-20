# drv198: the magnetic tape driver, a function at a time

Phase 198's probe (`docs/planning/PHASE-198 - magtape driver.md`,
subtask 8). It asks VMS 7.1's magnetic tape driver for each `$QIO`
function and modifier, and records what each returns. It also covers
MOUNT/FOREIGN and DISMOUNT of a tape in the states that the driver
leaves. The cases run on blank reels and on reels made for the probe.
VMS's answers settle the choices that the phase doc's Decision 3 lists
as unconfirmed.

The probe was written after govax's driver had a first form from the
manual, so it was run at govax before the author ran it on simh. Every
case passed at govax on 2026-12-20, which means only that the script
works there. What govax answered is not what the oracle compares.

The reels are tape images in simh's `.tap` format
(`docs/planning/TAPE-FORMAT.md`). They hold only the probe's own data,
so they may be committed.

## The files

- `drv198.probe` lists the script, the files sent, the reels, and the
  capture.
- `drv198.script` holds the cases, run at OPA0: as SYSTEM.
- `DRV198.MAR` is DRV198, the program that SETUP builds. It reads a
  command a line at a time after the prompt `DRV> `, and issues each
  function as a `$QIOW` to the channel that its ASSIGN command
  assigned. After each one it writes R0 and the I/O status block:
  `R0=%Xvalue IOSB=%Xstatus N=count DEP=%Xdevdepend`. A read adds a
  line about the buffer, which is cleared before the read. A buffer of
  16 bytes or fewer is shown as its four longwords (`BUF=`). A larger
  one is shown as the sum of its bytes (`SUM=`), its first longword
  (`LO=`), and its last longword (`HI=`). The program's header lists
  its commands. PRIV disables privileges with `$SETPRV`, so one process
  can try each function with no privileges, with LOG_IO, and with
  PHY_IO.
- `DRV198D.COM` is `@DRV198D drive`, tp197's TP197D.COM under the
  probe's name. It writes the drive's `F$GETDVI` items, a line each,
  then SHOW DEVICE/FULL.
- `DRV198B.COM` is case G03's second job. `@DRV198B START` starts a
  detached process through LOGINOUT, which is a job of its own and
  needs no queue manager. That process dismounts MUA0: and writes the
  outcome to DRV198B.OUT, which the case types.
- `fixtures/odd.tap` and `fixtures/long.tap` are reels with what VMS
  never writes on a tape. `mkfixtures/main.go` writes them from
  TAPE-FORMAT.md's layout, without govax's tapeimage package (`go run
  ./testdata/drv198/mkfixtures`). Byte *i* of each record is its seed
  plus *i*, and two tape marks end each reel's data.
  - ODD has records of 80, 100, and 60 bytes. A noise block of 8 bytes
    follows the first, and a noise block of 1 byte follows the second.
    A tape mark and a record of 20 bytes follow. The seeds are `%X00`,
    `%XE0` (noise), `%X40`, `%XF0` (noise), `%X10`, and `%X30`.
  - LONG has records of 65,535 and 65,536 bytes, the longest that a
    `$QIO` can ask for and the longest that the TQ reads, then a tape
    mark. A record of 70,000 bytes, longer than the TQ reads, and a
    record of 20 bytes follow. The seeds are `%X05`, `%X06`, `%X00`,
    and `%X30`.

  Neither reel has a record with the error flag, because simh stops
  when VMS reads one (see the second run, below).
- `fixtures/round.tap` is a reel that govax wrote, for the round trip.
  DRV198 wrote it at govax on 2026-12-20, on a blank reel mounted
  foreign, with these commands:

      WRITELBLK 80 65
      WRITELBLK 81 97
      WRITELBLK 1000 0
      WRITEOF
      WRITELBLK 65535 7
      WRITELBLK 15 200
      WRITEOF
      WRITEOF

## The reels

| Reel | Made as | In | Brought back to |
| ---- | ------- | -- | --------------- |
| SCRATCH | blank | MUA0: from the start (the probe's LOAD) | `vax/scratch.tap` |
| ODD | a copy of `fixtures/odd.tap` | MUA1:, write-locked, before O01 | not brought back |
| ROUND | a copy of `fixtures/round.tap` | MUA1:, write-locked, before T01 | not brought back |
| SHORT | blank | MUA3:, its capacity 1,000,000 bytes, before E01 | `vax/short.tap` |
| WAIT | blank | MUA2:, in each Y case | not brought back |
| ERASE | blank | MUA1:, before Z01 | `vax/erase.tap` |
| LONG | a copy of `fixtures/long.tap` | MUA1:, write-locked, before Q01 | not brought back |

The script changes reels between cases with the connection's
`TAPE_LOAD` and `TAPE_UNLOAD` (docs/SCRIPTING.md, "Tapes"). The Y cases
call TAPE_LOAD inside the case, because loading a reel while VMS waits
for one is what they ask. A reel that a case unloads (O06's IO$_UNLOAD,
T01's REWINDOFF, Z01's and Q01's DISMOUNT) needs no TAPE_UNLOAD
afterwards.

The cases most likely to trip simh come last: Z01's erases, then Q01's
long records, the 70,000-byte record last of all. If simh stops in one
of them, every other case has run.

## The setup

The built-in `simh` connection, or the author's copy of it in
`~/.govax/default_root/connections/simh.connection`, which must have
`TAPE_LOAD`'s CAPACITY argument. For SHORT, TAPE_LOAD types `SET TQ3
CAPACITY=1` at `sim>` before the ATTACH. simh keeps that capacity for
TQ3 until it is set again or simh is restarted, so restart simh after
the run before using MUA3: for anything else.

The tape drives are simh's TQ as it comes: MUA0: to MUA3:, a TU81
each, empty at the boot. Nothing on the VAX needs changing first. The
probe leaves nothing behind but its directory on the exchange volume.
CLEANUP dismounts every tape the run mounted, puts MUA0:'s protection
back as tp197 found it, and deallocates everything. The probe's own
steps take SCRATCH out at the end.

## Running it

    govax probe --connection simh testdata/drv198

For the third run, only the cases from O01 on:

    govax probe --connection simh --from O01 \
        --output testdata/drv198/vax/drv198b.capture testdata/drv198

That run still loads SCRATCH and brings it back, blank, over
`vax/scratch.tap`, so the second run's copy is put back afterwards.

The run asks for SYSTEM's password. The Y cases wait for VMS: up to
2.5 minutes each for Y01 and Y03, and up to 4 minutes for Y02. With
them and the typing of some 600 commands at 50 milliseconds a key, the
run should take 20 to 30 minutes.

At govax, the same probe runs with `--connection govax` (with `HOME`
set to a scratch directory, so that it is a system of its own). Give it
`--output` for the capture. Such a run also brings its reels back into
`vax/`, where they take the place of VMS's, so delete them or restore
VMS's afterwards.

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the probe's directory, SHOW DEVICE MU |
| S01 | DRV198 itself: a command and a modifier it doesn't know, a device that the system doesn't have |
| V01 | SCRATCH loaded, not mounted, and never given a PACKACK: every function |
| V02 | PACKACK, the physical functions on the drive not mounted, then AVAILABLE and a physical read after it |
| M01 | MOUNT/FOREIGN with a label and a logical name, `F$GETDVI` (LOGVOLNAM), SHOW DEVICE, the logical names, DISMOUNT/NOUNLOAD; MOUNT/FOREIGN with neither, SHOW DEVICE and SHOW DEVICE/FULL. SCRATCH stays mounted through P01 |
| W01 | writes of 80, 81, 100, 14, 13, 1, 0, 65,535, and 200 bytes (WRITELBLK, WRITEVBLK, WRITEPBLK, and /DATACHECK), a tape mark, a record, two tape marks |
| R01 | reads forward of what W01 wrote, into buffers larger and smaller than the record, of 13 bytes, and of none; /INHRETRY and /DATACHECK; the tape marks and the end of the data; SHOW DEVICE/FULL after it |
| R02 | reads in reverse, from the logical end of the volume to BOT and past it, two into small buffers |
| K01 | SKIPRECORD forward to a tape mark and over the two tape marks at the logical end of the volume, then reads past them; back to BOT and at it; 0 and 32,767 |
| K02 | a guard written after the logical end of the volume (a tape mark, a record, eight tape marks); SKIPFILE forward to the logical end of the volume and again there; back one file at a time, to BOT and at it; 0 |
| P01 | SENSEMODE into 8, 12, and 4 bytes, SENSECHAR; SETMODE to 1600, 800, and 6250 bpi at BOT and to 1600 away from it; a buffer size of 2048; SETCHAR; SETMODE with 12 bytes; the drive's items after it |
| N01 | NOP, FLUSH, REWIND/NOWAIT, REWIND/RETENSION, and function code `%X3F` |
| X01 | the functions on the tape mounted foreign with no privileges, with LOG_IO, and with PHY_IO; writes after the second tape mark, then two tape marks, which leave three files; AVAILABLE with no privileges and with them, and the reads after it |
| X02 | MUA0:'s protection set to R, RL, RP, and RW for every category, each round a foreign mount, a read, a physical read, SENSECHAR, and a tape mark written with no privileges; no access at all; the protection put back |
| G01 | MOUNT/FOREIGN with /SYSTEM, /GROUP, and /SHARE |
| G02 | MOUNT/FOREIGN with /BLOCKSIZE of 2048, 10, and 70,000, /DENSITY of 800, 1600, and 6250, /QUOTA, and /PROCESSOR=UNIQUE |
| G03 | DISMOUNT of the tape by another job, a detached process |
| L01 | SHOW DEVICE/FULL at a tape mark; with the position lost, after 12 reads from the logical end of the volume over what is left of K02's guard and past the end of the data; and at BOT after a REWIND; the reads while the position is lost |

No case spaces forward past a reel's last tape mark, because simh
can't (see the first run, below). Each forward skip stops at a tape
mark that is there: a count of files that the reel has, or a
SKIPRECORD that ends at the next tape mark. K02's guard catches a
SKIPFILE that doesn't stop at the logical end of the volume.
| O01 | ODD read forward: the noise blocks, a record into 16 bytes, the tape marks, and past the end of the data; SHOW DEVICE/FULL |
| O02 | ODD skipped: whether SKIPRECORD counts the noise blocks, forward and back |
| O04 | ODD read in reverse, from the logical end of the volume to BOT and at it, the noise blocks into 16 bytes |
| O05 | writes, a tape mark, and DSE on the write-locked reel |
| O06 | IO$_UNLOAD from a program, the functions after it, the drive while still mounted, and DISMOUNT |
| T01 | ROUND, which govax wrote, read to its end (the attach scan in the capture is simh's view of it); REWINDOFF; DISMOUNT |
| E01 | 17 records of 65,535 bytes on SHORT, the sixteenth crossing the end of the tape, then two tape marks; SHOW DEVICE/FULL |
| E02 | reads across the end of the tape, reverse reads back over the tape marks, SKIPRECORD and SKIPFILE across it, a tape mark written past it |
| Y01 | MUA2:, empty: SENSEMODE, a read, and a physical read; PACKACK, with WAIT loaded after 30 seconds if it is still waiting; then PACKACK and a read with WAIT in |
| Y02 | MOUNT/FOREIGN of the empty MUA2:, with WAIT loaded after 120 seconds if it is still waiting; SHOW TIME before and after |
| Y03 | INITIALIZE of the empty MUA2:, with WAIT loaded after 30 seconds if it is still waiting; SHOW TIME before and after |
| Z01 | four records and three tape marks on ERASE; WRITELBLK/ERASE after two records, and the reads after it; DSE after one record, and the reads after it; DISMOUNT |
| Q01 | LONG: the records of 65,535 and 65,536 bytes read forward into 65,535 bytes and in reverse; then the 70,000-byte record read, the record after it read both ways, and a reverse space over the long record; SHOW DEVICE/FULL; DISMOUNT |

## The first run (2026-12-20)

The author's first run passed S00 to R02. In K01, a SKIPRECORD issued
after the two tape marks that end SCRATCH's data stopped simh itself:
`%SIM-ERROR: Unexpected internal error while processing event for TQ0
which returned 66 - I/O error`, then `sim>`. The case timed out, and
the author stopped the run. A forward space that starts at the end of
the file, where no end-of-medium marker is, is simh's defect
(TAPE-FORMAT.md, section 9). Reads there are safe: R01's two reads
past the end of the data each returned position lost. The script now
keeps every forward space inside the data. K01 lost its last
SKIPRECORD. K02 writes its guard. X01, X02, and L01 skip an exact
number of files.

That run's cases already showed several things govax does otherwise:

- Before a PACKACK, a logical function is VOLINV, and a physical one,
  NOP included, is MEDOFL. READVBLK is NOPRIV. After a PACKACK, the
  logical functions work on a drive that isn't mounted.
- A failed SENSEMODE or SENSECHAR still writes the buffer, with what
  looks like stale data, a system address among it.
- A write or read of 0 bytes succeeds and does nothing. The IOSB's
  second longword is 0.
- A reverse read puts the record at the start of the buffer, in its
  forward order. A reverse read into a smaller buffer gets the
  record's first bytes.
- A SKIPRECORD that starts between the two tape marks at the logical
  end of the volume spaces over the second, with ENDOFFILE and a count
  of 1.
- MOUNT/FOREIGN with a label keeps it as the volume label. A logical
  name given takes `TAPE$`'s place. Either name is in the job's table.
  The foreign mount alone counted 12 operations.
- DEVDEPEND's density reads 1600 after a SENSEMODE or a read, though
  a write's IOSB shows 6250.

## The second run (2026-12-20)

The author's second run passed every case from S00 to L01. In O01, the
read of a 512-byte record with the error flag stopped simh, as the
forward space had in the first run (`%SIM-ERROR: ... TQ1 which returned
66 - I/O error`). The recovery failed at `sim>`, the script handed the
author the keyboard, and the author ended simh. `testdata/simh/tqflag`
reproduces it.

ODD lost its flagged record, its long records moved to LONG, and their
reads to Q01, the last case. Z01 moved to just before it. The third run
runs only the cases from O01 on (`--from O01`), with its own capture,
`vax/drv198b.capture`. The second run's capture, `vax/drv198.capture`,
keeps S00 to L01, and its `vax/scratch.tap` is SCRATCH as L01 left it.

That run showed more of what govax does otherwise, among them:

- The noise blocks are records: a read returns 8 bytes, or 1, and the
  status is SS$_NORMAL.
- SKIPFILE does stop at the logical end of the volume, with
  ENDOFVOLUME and the count before it, and 0 when it starts there. A
  reverse SKIPFILE that stops at BOT doesn't count BOT as a file.
- MOUNT/FOREIGN with /QUOTA or /PROCESSOR is DCL's `%DCL-W-CONFLICT`.
  /BLOCKSIZE=70000 is `%MOUNT-F-SZTOOBIG`. /BLOCKSIZE=10 and
  /DENSITY=800 are accepted.
- Another job's DISMOUNT of a tape that this process mounted foreign
  fails, and the tape stays mounted.

## The oracle

Multitest's `TestDRV198Oracle` runs the probe at govax, a multiuser
system with the node name SIMVAX, and compares each case but S00 (each
system's own setup) with VMS's captures. Cases S00 to L01 are compared
with `vax/drv198.capture`, and O01 on with `vax/drv198b.capture`. The
reels that govax writes are compared with `vax/*.tap`, byte for byte.

Before the comparison, `drv198Masks` replaces what each system makes
its own:

- process IDs, the owner process ID, and the created process's ID;
- SHOW TIME's date and time;
- the name of the job's logical name table, `LNM$JOB_` and an address;
- the `$STATUS` that another job's DISMOUNT left in G03 (VMS's
  `%X7FFEC964` is an address in P1 space, not a condition value);
- the buffer of a sense that failed, which the driver leaves as it was;
- simh's console, where TAPE_LOAD and TAPE_UNLOAD stop the VAX to
  ATTACH or DETACH a reel. govax's connection loads its drives out of
  band (ATTACH REEL), and writes nothing, so the oracle drops simh's
  lines.

Every case matches. `drv198Differ` would list a case that differs, with
its reason, and the oracle fails when a listed case starts to match.

In Y02, VMS's run waited 120 seconds for MOUNT/FOREIGN of the empty
drive to end, and it was still waiting. The script now waits 10
seconds, which shows the wait as well and keeps the oracle's run short.
The reel is then loaded while MOUNT waits, which at govax is possible
only out of band.

To see govax's whole capture, set `DRV198_DUMP` to a file name, and
the oracle writes it there.
