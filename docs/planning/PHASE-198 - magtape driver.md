# Phase 198 — The magtape driver

**Status:** started 2026-12-20. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). This doc's survey, decisions, and subtasks were written when the
phase started, from the I/O manual, tp197's capture and reels, and the
code Phase 197 left.

## Goal

`$QIO`'s logical and physical functions on a tape drive, as VMS 7.1's
driver for a TU81 on simh's TQ gives them: reads forward and in reverse,
writes, tape marks, skips, rewinds and unloads, sense and set mode, EOT
and capacity, position lost; who may issue each; MOUNT/FOREIGN of a tape
and DISMOUNT/UNLOAD. A VAX program can allocate a drive, mount a tape
foreign, write and read it, and dismount and unload it (the author's
items 2 to 4).

## Survey

### What the I/O manual says (chapter 3, Appendix A.3)

- **Functions.** Logical: READLBLK, WRITELBLK, WRITEOF, SKIPFILE,
  SKIPRECORD, REWIND, REWINDOFF, UNLOAD, SENSEMODE, SETMODE, FLUSH.
  Physical: READPBLK, WRITEPBLK, SENSECHAR, SETCHAR, PACKACK,
  AVAILABLE, DSE. Virtual: READVBLK and WRITEVBLK, which become logical
  on a tape mounted foreign, and the ACP's functions (Phase 199).
  "Foreign-mounted devices do not require privileges to perform logical
  and virtual I/O requests." A logical or virtual function to a volume
  not mounted returns "device not mounted" or "invalid volume".
- **Blocks** are 14 to 65,535 bytes. A write under 14 bytes is "a bad
  parameter status for the QIO request". A read never sees a block
  under 14 bytes: "noise blocks ... are completely ignored by the
  driver".
- **Reads.** A tape mark, forward or reverse, is ENDOFFILE with a count
  of 0, and so is a reverse read at BOT. A block larger than the buffer
  is DATAOVERUN: the buffer gets the first part (in reverse, the last
  part, at the top of the buffer), and the count is the block's whole
  size. At or past EOT a read's status is still SS$_NORMAL.
- **Writes and WRITEOF** at or past EOT, or entering it, return
  ENDOFTAPE, the block written. IO$M_ERASE on WRITELBLK and WRITEPBLK
  erases from the position to past EOT and rewinds (TMSCP), as IO$_DSE
  does.
- **Skips.** P1 is a signed count (at most 32,767). The IOSB's count is
  the blocks or files skipped, unsigned; a SKIPRECORD ended by a tape
  mark counts it ("plus 1"). SKIPFILE ends at BOT in reverse, and a
  reverse SKIPFILE leaves the tape before the tape mark. **Logical
  end-of-volume:** a forward skip that meets two tape marks in a row
  stops between them with SS$_ENDOFVOLUME and the count before the
  second; another skip there does nothing and returns ENDOFVOLUME with
  0; a READLBLK there reads the second mark (ENDOFFILE) and moves past
  it. A forward SKIPRECORD that *starts* between two marks stops at
  once too.
- **Sense and set mode.** SENSEMODE (LOG_IO) and SENSECHAR (PHY_IO)
  return the characteristics in the IOSB's second longword, and, given
  P1 and P2 (8 or 12), in a buffer: the class, type, and buffer size;
  the characteristics; and, with 12, the extended characteristics.
  SETMODE (LOG_IO) and SETCHAR (PHY_IO) take a buffer of 8 bytes (or
  12); SETCHAR's first longword sets the type and buffer size. Density
  only changes at BOT. The manual's sequence is sense, modify, set.
- **PACKACK** sets volume valid and "must be the first function issued
  when a volume is placed in a magnetic tape drive" (INITIALIZE and
  MOUNT issue it). **AVAILABLE** clears it and rewinds, without
  unloading. **REWINDOFF** and **UNLOAD** rewind and unload.
- **The IOSB**: the status, the count (bytes, or blocks or files
  skipped), and the device-dependent characteristics, DEVDEPEND.
- **Statuses** (A.3): ABORT, CANCEL, CTRLERR, DATACHECK, DATAOVERUN,
  DEVOFFLINE, DRVERR, ENDOFFILE, ENDOFTAPE, ENDOFVOLUME, FORMAT,
  ILLIOFUNC, MEDOFL, NONEXDRV, NORMAL, OPINCOMPL, PARITY, SERIOUSEXCP,
  TIMEOUT, UNSAFE, VOLINV, WRITLCK.

### What TAPE-FORMAT.md says the TQ does (§§7–9)

One write is one record; a tape mark one tape mark; TMSCP's erase an
end-of-medium marker and a rewind. Reads ask for at most 65,536 bytes.
A record carrying the error flag, an invalid record, and the end of
medium are each a TMSCP error that marks the position lost. Writes past
the capacity succeed with EOT, and one that ends there raises a serious
exception. LEOT detection is the double-tape-mark rule. An unload
detaches the reel (TAPE-FORMAT says so of the TS; tp197's U01 showed it
of the TQ).

### What tp197 showed (its capture and reels)

- **DEVDEPEND.** %X4C0 (1600 bpi, Normal-11) until the drive has read
  a reel; %X8105C0 (6250, BOT, bit 23) mounted foreign at BOT; with a
  write-locked reel %X8905C0 (MT$M_HWL too); %X8004C0 after the unload
  (1600 again, bit 23 kept, no BOT). Bit 23 has no name in the manual.
- **DEVCHAR.** %X0C444038 (ODV, IDV, ELG, AVL, FOD, SQD, SDI, DIR)
  never mounted; %X0DCC4021 mounted foreign (FOR, ALL, MNT, REC; SDI and
  DIR gone); %X0FCC4021 write-locked (SWL); %X0C444038 again after a
  labeled mount's dismount, %X0C444021 after a foreign one's.
- **DEVBUFSIZ** 2048, 512 mounted foreign (and after its dismount).
- **DEVSTS** 0 never used; %X38 once used and mounted, or dismounted
  with the reel in; %X18 after the unload; %X2038 with a write-locked
  reel mounted. Its bits' names are unknown.
- **STS** %X10 dismounted; %X1C10 mounted foreign (ONLINE, DEADMO,
  VALID, UNLOAD).
- **MOUNT/FOREIGN** of a blank reel:
  `%MOUNT-I-MOUNTED,  mounted on _SIMVAX$MUA0:` (an empty label, two
  spaces); of a write-locked one,
  `%MOUNT-I-WRITELOCK, volume is write locked` first. `F$GETDVI`: MNT,
  FOR, ALL TRUE, LOGVOLNAM `TAPE$`, VOLNUMBER 1, VOLCOUNT 0, REFCNT 2,
  TRANSCNT 1, MOUNTCNT 1, the owner's PID. SHOW DEVICE/FULL: "allocated,
  deallocate on dismount, mounted foreign, [software write-locked,]
  record-oriented device", the volume lines (label `"      "`, relative
  volume 0, record size 0, transaction count 1, mount status Process,
  mount count 1, ACP process name `""`), and "Volume status:
  beginning-of-tape, [write-locked,] odd parity." A tape mounted without
  /NOUNLOAD loses "no-unload on dismount".
- **MOUNT by a label** of a blank or unlabeled reel: NOTLABELMT (Phase
  199's). INITIALIZE of a write-locked reel: `%INIT-F-WRITLCK`.
- **DISMOUNT** without /NOUNLOAD takes the reel out of the drive.
  MOUNT/FOREIGN of the emptied drive waited, with no message and no
  operator request, for 60 seconds until Ctrl/Y (U02).

### What govax has (Phase 197)

`internal/tapeimage` (the format, positions, reads both ways, spaces
with LEOT, writes, EOM markers, capacity and EOT, the write lock);
rms's reels in drives (`rms/tapeattach.go`, `MountTable.Tape`); the
drives MUA0: to MUA3: from STARTUP.COM with tp197's values; `$MTDEF` and
`$MT2DEF`; SHOW DEVICE/FULL of an unmounted drive. `$QIO` to a tape
drive is ILLIOFUNC (no driver), MOUNT of one NOTFILEDEV, `$MOUNT`'s
MNT$M_FOREIGN ILLOPT. `corevms/qio.go`'s `ioDrivers` maps a class to a
function table; `qioaccess.go` holds who may (Phase 192); the disk
driver's logical I/O asks LOG_IO or PHY_IO in the driver
(`disklogical.go`).

### What the manual and tp197 leave to drv198

The statuses and IOSB contents of everything above as the TQ gives
them: a write under 14 bytes (R0 or IOSB), a record with the error
flag, a read at the end of the data (blank tape included), the noise
blocks, a record over 65,535 bytes, position lost and what clears it,
EOT on writes and tape marks, a read there, the serious exception if it
shows at all; SKIPRECORD's count with a tape mark in each direction;
SENSEMODE's buffer; SETMODE's density away from BOT; DEVDEPEND's EOF
and EOT bits as each operation leaves them; logical and physical
functions on a drive not mounted and on one without PACKACK; IO$_UNLOAD
from a program, and the mount afterwards; who may issue each function
with no privileges, against the drive's L and P bits; SHOW DEVICE (brief
and /FULL) of a foreign tape in each state; DISMOUNT/UNLOAD and
/NOUNLOAD; `TAPE$`, defined or not; and Phase 197's questions: how long
MOUNT, INITIALIZE, and a `$QIO` wait on an empty drive, and whether a
reel loaded meanwhile lets them go on.

## Decisions

The program's are Phase 197's Part B. This phase's own:

1. **The tape unit is rms's** (Part B, Decision 7): `rms.TapeUnit`, one
   per tape drive, made the first time anything names the drive's unit,
   outliving its reels. It holds what a TMSCP drive holds: volume
   valid, the density, the EOF, EOT, BOT, and LOST conditions the last
   operation left, and the reel (the attachment's `tapeimage.Tape`),
   whose position is the reel's own. Its operations take and return
   govax's own terms (`TapeResult`: what happened, a count, the data);
   VMS's statuses are the driver's.
2. **The driver is corevms's `tapedriver.go`**, a function table in
   `ioDrivers` for DC$_TAPE. It decodes each `$QIO`, calls the unit, and
   turns the result into an IOSB: the status, the count, and DEVDEPEND,
   which it keeps current on the device record after every function,
   with DEVSTS (`$GETDVI`, SHOW DEVICE, and F$GETDVI read them there).
3. **The manual first, the probe to settle.** Where the manual gives a
   status, govax gives it from the start; where it doesn't, govax makes
   the TQ's likeliest choice and logs it as unconfirmed, until drv198's
   run settles it. Those choices: a write under 14 bytes is $QIO's R0
   BADPARAM, nothing written; a read at the end of the data, or of a
   record with the error flag or an invalid one, is SS$_PARITY with
   LOST set (the TQ's data error, as an MSCP disk's data error is
   PARITY), a flagged record's data delivered; a read's buffer under 14
   bytes is BADPARAM as a write's is;
   while LOST, every function but REWIND, REWINDOFF, UNLOAD, AVAILABLE,
   PACKACK, and the sense functions is SS$_TAPEPOSLOST; a record over
   65,536 bytes, which the TQ won't read (TAPE-FORMAT.md §9), is
   SS$_FORMAT with LOST; noise blocks are skipped by reads and counted
   by skips; a SKIPRECORD stopped by a tape mark is SS$_ENDOFFILE, by
   EOT SS$_ENDOFTAPE, and by BOT SS$_NORMAL; a reverse SKIPFILE counts
   the BOT it stops at as a file, as the manual's words have it.
   *(Settled by drv198, mostly otherwise: a lost position refuses
   nothing, a long record is CTRLERR, noise blocks are records, a read's
   buffer of 0 bytes is NORMAL, skips cross the logical end and EOT, and
   a reverse SKIPFILE doesn't count BOT; see the progress log's
   subtask 8. A record with the error flag stays unconfirmed.)*
4. **Volume valid.** A logical or virtual function to a drive with no
   mounted volume is SS$_DEVNOTMOUNT; a physical one before a PACKACK
   (volume not valid) is SS$_VOLINV, and to an empty drive SS$_MEDOFL.
   MOUNT/FOREIGN makes the volume valid as its PACKACK does; an unload
   (IO$_UNLOAD, REWINDOFF, DISMOUNT's) and AVAILABLE end it.
   *(Settled by drv198 otherwise: until a PACKACK a logical function is
   VOLINV and a physical one MEDOFL, reel or not, and both work on a
   valid drive not mounted; see the progress log's subtask 8.)*
5. **An unload takes the reel out**, as simh's TQ did in tp197's U01:
   the attachment is detached and the drive is empty afterwards. The
   container list and the host lock aren't asked: the reel leaves,
   nothing is opened. Unlike SYSMAN's CONTAINER DETACH, an unload tells
   the operators nothing, as VMS's says nothing (and the probe's
   console, an operator's terminal, would show what VMS's didn't).
6. **Capacity** (Part B, Decision 5): `vax.tape.capacity`, in millions
   of bytes as simh's `SET TQn CAPACITY=m` counts them, 0 for no EOT,
   unset for the TU81's 188,743,680 bytes; and SYSMAN's CONTAINER
   ATTACH `/CAPACITY=m` for one reel. The probe sets simh's to 1 for
   its EOT cases, through a CAPACITY argument to the connections'
   TAPE_LOAD.
7. **The serious exception isn't modelled** until drv198 shows it: VMS's
   driver clears TMSCP's serious exception with the next command, so a
   program sees only the status of the command that raised it.
8. **A foreign mount is a tape mount in rms's mount table**
   (`MountTable.MountTapeForeign`, its Ownership as a disk's), so that
   the mount engine's kinds, allocation, and dismount apply to it. The
   device record takes tp197's values (DEVCHAR's FOR, MNT, ALL, REC,
   SWL; DEVBUFSIZ 512; STS's VALID, UNLOAD, DEADMO); a labeled mount is
   Phase 199's.
9. **An empty tape drive refuses a mount at once** (MEDOFL, or with
   /ASSIST the operators' request), as an empty disk drive does, until
   drv198 says how long VMS waits and whether a reel loaded meanwhile
   lets the mount go on; then the author decides whether govax waits.
   *(Settled 2026-12-20: VMS's MOUNT/FOREIGN waited, silently, past 120
   seconds, and went on when a reel was loaded (Y02); the author chose
   to wait as VMS does. See the progress log's last entry.)*

## Subtasks

1. **The tape unit in rms** (`rms/tapeunit.go`): the unit per drive,
   volume valid, density, the BOT, EOF, EOT, and LOST conditions, over
   `tapeimage`; reads both ways with overrun and noise blocks, writes,
   tape marks, skips with logical end-of-volume, rewind, unload (the
   reel detached), erase; DEVDEPEND as the unit gives it. Tests.
   (done 2026-12-20)
2. **The driver's function table** (`corevms/tapedriver.go`):
   IO$_READLBLK, READPBLK, READVBLK (forward and IO$M_REVERSE; overrun's
   partial data and full count; noise blocks), IO$_WRITELBLK,
   WRITEPBLK, WRITEVBLK (under 14 bytes BADPARAM, at most 65,535),
   IO$_WRITEOF; the IOSB with DEVDEPEND; the device record kept current.
   (done 2026-12-20)
3. **Positioning and the volume**: IO$_SKIPRECORD and IO$_SKIPFILE
   (counts, a tape mark's plus one, logical end-of-volume and
   SS$_ENDOFVOLUME), IO$_REWIND, IO$_UNLOAD and REWINDOFF,
   IO$_AVAILABLE, IO$_PACKACK, IO$_DSE and IO$M_ERASE, IO$_FLUSH.
   (done 2026-12-20)
4. **Sense and set**: IO$_SENSEMODE, SENSECHAR, SETMODE, SETCHAR
   (density only at BOT, SETCHAR's type and buffer size), the buffer's
   8 and 12 bytes, DVI$_DEVDEPEND kept current. (done 2026-12-20)
5. **EOT, capacity, and position lost**: the EOT status on writes and
   tape marks at or past it, a read's normal status there,
   `vax.tape.capacity` and CONTAINER ATTACH/CAPACITY, position lost
   after a bad record or the end of the data and what clears it.
   (done 2026-12-20)
6. **Who may**: the functions' privileges (LOG_IO, PHY_IO) and the
   drive's L and P bits through Phase 192's table; a function on a tape
   not mounted, or not valid.
   (done 2026-12-20)
7. **MOUNT/FOREIGN of a tape** (and `$MOUNT` with MNT$M_FOREIGN on a
   tape), DISMOUNT with /UNLOAD and /NOUNLOAD, SHOW DEVICE (brief and
   /FULL) and `F$GETDVI` of a foreign tape, the drive's state after an
   unload.
   (done 2026-12-20)
8. **The probe drv198**: DRV198.MAR, a program that takes a function
   and its arguments a line at a time and writes R0 and the IOSB; the
   script's cases doing every function and modifier on fixtures and
   blank reels; the reels brought back. Run at govax first, then on
   simh by the author; `TestDRV198Oracle` holds govax to the capture
   and the reels byte for byte, and the code is brought to what VMS
   did. The round trip: a reel govax wrote loaded at simh (its attach
   scan clean in the capture) and read by the same program.
   (done 2026-12-20)
9. **The documents**: USERS-GUIDE.md (tapes mounted foreign, DISMOUNT,
   CONTAINER ATTACH/CAPACITY), HELP, VAX-VMS-INTERNALS.md's tape
   section, MACRO32-MANUAL.md's example if one fits, the drv198 README,
   PLAN.md.
   (done 2026-12-20)

## Probe

`drv198`, run on the author's simh VAX by `govax probe` (Phase 197,
subtask 6); its captures and its `.tap` files are committed in
`testdata/drv198`, and its oracle compares both (Phase 197, Decision
11). Unlike Phase 197's, it is written after the code it tests has a
first form from the manual, so that it can be run at govax before the
author runs it on simh: a probe that fails on its own mistakes costs a
run.

## Where things stand

Done 2026-12-20. The driver, MOUNT/FOREIGN, and DISMOUNT of a tape
match VMS 7.1's drv198 captures and reels, but for Y02. The follow-ups:

- **Unconfirmed:** a record with the error flag (Decision 3: PARITY
  with LOST), which simh's TQ can't play (`testdata/simh/tqflag`); the
  one operation that a mount refused for its /BLOCKSIZE counts; an
  empty drive's MOUNT/FOREIGN/NOASSIST failing at once, and a batch
  job's waiting (drv198 waited only with /ASSIST, interactively); how
  long VMS waits (past 120 seconds; govax waits an hour, as an assisted
  mount's wait does, then MEDOFL).
- **simh's defects**: `testdata/simh/tqeof` and `tqflag` are reports
  for simh's developers, the author's to send.
- **/PROCESSOR** without /FOREIGN requires OPER and has no other effect,
  as govax has no ACPs.
- **INITIALIZE of a reel**, labeled tapes, and READVBLK and WRITEVBLK
  through the tape ACP are Phase 199's.

## Progress log

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.

### 2026-12-20 (from Phase 197's tp197)

- For this phase's probe, from tp197's second run: a MOUNT/FOREIGN of
  a tape drive with no reel (its reel taken out by DISMOUNT's unload)
  waited with no message and no operator request until Ctrl/Y 60
  seconds later. Ask, timed on purpose: MOUNT by a label and foreign of
  a drive never loaded (MUA2:), INITIALIZE of one, a `$QIO` to one, and
  how long each waits; and whether loading a reel while it waits lets
  it go on.
- Also from tp197: DEVDEPEND is %X4C0 before the tape is first read and
  %X8105C0 after (density 6250, BOT, and bit 23, which the manual
  names nothing for); the default buffer size is 2048 unmounted and 512
  mounted foreign.

### 2026-12-20 (the phase starts)

- Read the I/O manual's chapter 3 and Appendix A.3 again, tp197's
  capture for the foreign mounts, the write-locked reel, and the
  unload, and the code: `ioDrivers`, the disk driver's block I/O,
  `qioaccess.go`, the mount engine (`dclcmd/mount.go`, `mountrtl`), and
  rms's attachments. Wrote the survey, Decisions 1 to 9, and the
  subtasks, revised from the draft: the probe moves after the code's
  first form (subtask 8), so that it runs at govax before simh.
- Subtask 1: `rms/tapeunit.go`. `MountTable.TapeUnit` makes a drive's
  unit the first time it is asked for, keyed as the attachments are;
  the reel is whatever the drive holds when an operation starts. The
  unit keeps volume valid, a "used" mark (VMS 7.1's DEVDEPEND bit 23
  and DEVSTS bits stayed once a reel had been acknowledged), the
  density (the drive's PE 1600, GCR 6250 once a reel is acknowledged,
  as tp197 showed for every reel), EOF, and LOST; BOT, EOT, and the
  write lock come from the reel. Its operations give a `TapeResult`
  (an outcome of the unit's own, a count, the record whole): reads
  both ways passing over noise blocks, overrun, a flagged record's
  data error, a format error over 65,536 bytes, the end of the data
  losing the position; writes and tape marks; skips counting a tape
  mark as one more, logical end-of-volume for both skips
  (`tapeimage.Tape.BetweenTapeMarks`, new), a forward SKIPRECORD
  stopping at EOT, a reverse SKIPFILE counting BOT; rewind (which
  finds a lost position), AVAILABLE, PACKACK, unload (the reel
  detached whatever is mounted, `detachReel`), erase (an EOM marker and
  a rewind), and density only at BOT. Tests: `tapeunit_test.go`.
- Subtask 2: `corevms/tapedriver.go`, DC$_TAPE's table in `ioDrivers`:
  the three reads and three writes and IO$_WRITEOF. One gate
  (`tapeUnit`) decides who may and whether the tape is mounted as the
  function needs: a physical function asks PHY_IO (`ruleTapePhysical`),
  a logical one LOG_IO or PHY_IO (`ruleTapeLogical`) unless the tape is
  mounted foreign, and logical and virtual ones need the mount
  (DEVNOTMOUNT) and, to write, a writable one (WRITLCK); the unit's
  refusals are MEDOFL, VOLINV, TAPEPOSLOST, and WRITLCK. Reads place a
  reverse block at the top of the buffer and keep an overrun's first
  (or, in reverse, last) part. Every completion brings the device
  record up to date (`updateTapeDevice`) and puts DEVDEPEND in the
  IOSB: an untouched drive keeps STARTUP.COM's values; from its first
  PACKACK on, the density, bit 23, and BOT, EOF, EOT, LOST, and HWL;
  DEVSTS's %X18, %X20, and %X2000 as tp197 showed them.
  `UpdateTapeDevice` does the same for MOUNT's PACKACK and DISMOUNT's
  unload (subtask 7). rms has the foreign mount's record
  (`rms/tapemount.go`: `MountTapeForeign`, `TapeMounted`,
  `DismountTape`), kept apart from the disks' mounts, which are
  Files-11 volumes. Tests: `tapedriver_test.go`.
- Subtask 3: SKIPRECORD and SKIPFILE (P1's low word a signed count;
  the statuses NORMAL, ENDOFFILE for a tape mark, ENDOFVOLUME,
  ENDOFTAPE, PARITY past the data; the counts unsigned), REWIND (which
  finds a lost position), UNLOAD and REWINDOFF (the reel out, quietly:
  Decision 5 revised, since VMS tells no operator of an unload and the
  probe's console would show govax's notice), AVAILABLE and PACKACK
  (physical), DSE and a logical or physical write with IO$M_ERASE (an
  erase, nothing written), FLUSH (nothing to wait for), RETENSION
  refused as ILLIOFUNC in R0 (unconfirmed). An erase with the position
  lost is refused, as Decision 3 lists. Tests in `tapedriver_test.go`.
- Subtask 4: SENSEMODE and SENSECHAR (DEVDEPEND in the IOSB; a buffer
  of 8 or 12 bytes, p2 0 meaning 8: the class, type, and buffer size,
  DEVDEPEND, and DEVDEPEND2 as the manual's "identical to
  DVI$_DEVDEPEND2"), SETMODE and SETCHAR (the density only at BOT, a
  density a TU81 doesn't record BADPARAM in the IOSB, even parity and
  the TU81-Plus's caching ignored; SETCHAR's type and buffer size).
  Unconfirmed: the lengths but 8 and 12, the third longword's
  "densities the drive supports", BADPARAM for NRZI.
- Subtask 5: EOT on writes and tape marks, a read's normal status
  there, a forward SKIPRECORD stopped there, and position lost and the
  rewind that ends it came with subtasks 1 to 3. New here: the
  capacity. `vax.tape.capacity` (millions of bytes, 0 for none, unset
  for the TU81's; in `configKeys` with `ParseTapeCapacity`, and HELP
  CONFIGURATION KEYS), read when a reel is attached
  (`defaultTapeCapacity`); SYSMAN's CONTAINER ATTACH `/CAPACITY=m`
  (`sysman.AttachRequest`, which replaces ContainerAttach's list of
  arguments; `ContainerRequest.Capacity`; IVCAPACITY for a value that
  isn't one), with SYSMAN's HELP; `rms.NoTapeCapacity` for a reel with
  no end. Tests: SYSMAN's `TestContainerReelCapacity`, dclcmd's
  `TestParseTapeCapacity`.
- Subtask 6: who may. The privileges were the driver's gate from
  subtask 2 (`tapeUnit`: PHY_IO for a physical function, LOG_IO or
  PHY_IO for a logical one unless the tape is mounted foreign, asked
  before the mount; DEVNOTMOUNT, VOLINV, and MEDOFL after). New here:
  the drive's profile, through Phase 192's `qioAccessNeeded`: a tape's
  reads (virtual, logical, physical, either way) ask R and its writes
  and tape marks W, as `$QIO`'s R0, SS$_NOPRIV; rewind, skips, sense
  and set, and the rest ask nothing, as the System Services manual's
  `$QIO` says ("read or write access is generally required"). The L
  and P bits are asked nothing, as a disk's are (Phase 192's D01);
  *unconfirmed* until drv198, with what an erase (IO$_DSE,
  IO$M_ERASE) asks: govax asks W of a WRITELBLK with IO$M_ERASE and
  nothing of DSE. Tests: `TestTapeDriver_profile` (a stranger at
  (W:RWPL), (W:R), and (W:), and BYPASS) and
  `TestTapeDriver_privileges`.
- Subtask 7: MOUNT/FOREIGN and DISMOUNT of a tape. The engine sends a
  tape drive to `dclcmd/tapemount.go` (`mountTape`, `dismountTape`)
  before its disk checks. A foreign mount: DEVALLOC and DEVMOUNT as a
  disk's; MEDOFL at once for an empty drive (Decision 9); the device's
  protection (MOUNT's NOPRIV); `rms.MountTapeForeign` (the mount's
  Ownership now kept as a disk volume's, `checkOwnership`); the device
  record changed as tp197 showed (DEV$M_MNT, FOR, REC, SWL for a
  mount that can't write, DIR and SDI cleared; DEVBUFSIZ 512 or
  /BLOCKSIZE; OPCNT up 24); a private mount allocates the drive, to be
  deallocated at the dismount; MOUNT's logical name defined
  (`SetTapeMountName`) and deleted at the dismount; `%MOUNT-I-MOUNTED,
   mounted on ...`, WRITELOCK first for a locked reel. Without
  /FOREIGN the reel's first block is read: no VOL1, NOTLABELMT (new,
  `MOUNT_NOTLABELMT`, %X107201DC by MEDOFL's rule); a VOL1 reel is
  ILLOPT until Phase 199. DISMOUNT unloads the reel (the drive left
  empty, record-oriented, its buffer size the mount's, as tp197's
  U01), or rewinds it for DISMOUNT/NOUNLOAD or MOUNT/NOUNLOAD.
  `$GETDVI` (corevms `getdvi.go`): STS's VALID, UNLOAD (not for
  /NOUNLOAD), DEADMO (private); REFCNT one more for the mount;
  MOUNTCNT, TRANSCNT, VOLNUMBER 1; LOGVOLNAM TAPE$. SHOW DEVICE/FULL:
  "mounted foreign", "software write-locked", "record-oriented
  device", the volume's rows, and the volume status from DEVDEPEND
  (beginning-of-tape, write-locked; "no-unload on dismount" unless
  mounted to unload); the brief line "Mounted" with the labeled
  tape's columns. /FOREIGN, /BLOCKSIZE, and /DENSITY in CONSOLE.DCL,
  the console's binding, VMOUNT.PLI (MNT$M_FOREIGN, MNT$_BLOCKSIZE,
  MNT$_DENSITY), and `$MOUNT`: `checkMountItems` takes FOREIGN, and a
  foreign mount's BLOCKSIZE and DENSITY, on a tape drive
  (`VolumeServices.TapeDrive`), a disk's FOREIGN still ILLOPT. HELP
  MOUNT and DISMOUNT tell the qualifiers. tp197's D03 and W01 join
  `TestTP197Oracle`'s cases, matching VMS's capture as they stand.
  Tests: dclcmd's `TestTapeForeignMount`,
  `TestTapeForeignMountQualifiers`, `TestTapeLabeledMount`,
  `TestParseTapeDensity`; mountrtl's `TestMountServiceForeignTape`.
  *Unconfirmed*, for drv198: how the 24 operations divide between the
  refused labeled mount and the foreign one (tp197 had both each
  time); the brief SHOW DEVICE line of a foreign tape; whether a
  logical name given takes TAPE$'s place in LOGVOLNAM, and whether
  TAPE$ is defined; a foreign tape's /SYSTEM, /GROUP, and /SHARE
  mounts (govax: system and group leave the drive unallocated, shared
  as private); /DENSITY=800 on a TU81 (govax: BADPARAM); the words for
  EOF, EOT, and position lost in "Volume status:"; the status of
  /FOREIGN with /QUOTA or /PROCESSOR (govax: CONFQUAL); and whether a
  DISMOUNT of another job's foreign tape asks what a disk's does.
- Subtask 8 begun: the probe `testdata/drv198` (README.md). DRV198.MAR
  takes a command a line at a time (ASSIGN, DEASSIGN, PRIV by
  `$SETPRV`, and each function by its `$IODEF` name with its modifiers
  and values) and writes R0, the IOSB, and a read's buffer. The
  fixtures are `odd.tap` (noise blocks, a flagged record, records of
  70,000, 65,535, and 65,536 bytes), which `mkfixtures` writes from
  TAPE-FORMAT.md without tapeimage, and `round.tap`, which DRV198
  wrote at govax. The 31 cases cover every function and modifier on
  SCRATCH, ODD, ROUND, ERASE, and SHORT (capacity 1,000,000 bytes, for
  EOT), the privileges, MUA0:'s L and P bits, the mount qualifiers and
  the unconfirmed points above, IO$_UNLOAD and REWINDOFF from a
  program, and the empty MUA2: (Y01 to Y03, a reel loaded while VMS
  waits). The connections' TAPE_LOAD takes CAPACITY (simh's `SET TQn
  CAPACITY=m` before the ATTACH; govax's CONTAINER ATTACH/CAPACITY;
  manual asks), documented in SCRIPTING.md. Every case passed at govax
  (`--connection govax`, a scratch HOME) after two fixes to the probe
  itself: X01 ends with two tape marks so that X02's skips stop at the
  logical end of the volume, and G03's second job is a detached
  process through LOGINOUT, since the probe's govax has no queue
  manager. MOUNT/PROCESSOR is not a govax qualifier (IVQUAL), which
  the run will compare with VMS's answer. `govax tape list` now says
  "record of 1 byte". Next: the author's run on simh, then
  `TestDRV198Oracle`.
- drv198's first run on simh (the author's, 2026-12-20) passed S00 to
  R02, then stopped in K01. A SKIPRECORD after the two tape marks that
  end SCRATCH's data stopped simh itself ("Unexpected internal error
  ... TQ0 which returned 66 - I/O error", `sim>`), a defect of simh's
  when a forward space starts at the end of the file with no EOM
  marker. TAPE-FORMAT.md's section 9 records it. Reads there are safe
  (position lost). The script now never spaces forward past a reel's
  last tape mark: K01 loses that SKIPRECORD, K02 writes a guard after
  the logical end of the volume, and X01, X02, and L01 skip exact
  counts of files. The README's "The first run" lists what that run's
  cases showed govax doing otherwise (VOLINV and MEDOFL before a
  PACKACK, reverse reads at the start of the buffer, a SKIPRECORD
  that doesn't stop at the logical end, the label and logical name
  of a foreign mount, 12 operations for it, DEVDEPEND's density). The
  probe passes at govax again; the second run is the author's.
- drv198's second run on simh passed S00 to L01, then stopped in O01:
  reading the record with the error flag stopped simh with the same
  internal I/O error. TAPE-FORMAT.md's section 9 notes it against its
  claim of a data error, and `testdata/simh` now holds a reproducer
  and a report for simh's developers for each defect (`tqeof`,
  `tqflag`). ODD lost its flagged record; its long records moved to a
  new fixture, LONG, read by Q01, the last case, with Z01's erases just
  before it, so that another simh stop costs nothing else. The third
  run is `--from O01` with its own capture, `vax/drv198b.capture`; the
  second run's capture keeps S00 to L01, and its `scratch.tap` is
  SCRATCH's. A record with the error flag stays unconfirmed: govax's
  PARITY with LOST is Decision 3's choice, which no probe on this simh
  can settle. That run's findings for the driver (noise blocks
  delivered as records, SKIPFILE stopping at the logical end and not
  counting BOT, DCL's CONFLICT for /QUOTA and /PROCESSOR with /FOREIGN,
  SZTOOBIG, a second job's DISMOUNT refused) are in the README.
- Subtask 8 finished: `TestDRV198Oracle` (multitest) runs the whole
  probe at govax, a multiuser system named SIMVAX, and holds every case
  but S00 to VMS's two captures (the third run's for the cases from
  O01) and the reels to VMS's byte for byte. Only Y02 differs (below).
  The masks cover what each system makes its own: PIDs, times, the job
  table's name (`LNM$JOB_` and an address), the $STATUS another job's
  DISMOUNT left (VMS's %X7FFEC964 is an address in P1 space, not a
  condition value; F$MESSAGE still found DEVNOTMOUNT's text), a failed
  sense's buffer (left as it was), and the operator's loading of a reel,
  simh's console stop and ATTACH against govax's SYSMAN, both "(a reel
  loaded)". What VMS did and govax now does:
  - **Validity.** Until a PACKACK, after an AVAILABLE, and after an
    unload, a logical function is VOLINV and a physical one (IO$_NOP
    too, now in the table) MEDOFL, reel or not, the IOSB carrying
    DEVDEPEND; a physical transfer's MEDOFL clears BOT in its IOSB. A
    PACKACK of an empty drive is MEDOFL; READVBLK of a drive not
    mounted is R0's NOPRIV. Logical functions work on a drive not
    mounted once it is valid. DEVSTS's %X20 says the reel has been
    acknowledged since it was loaded (an AVAILABLE leaves it), and STS's
    VALID follows the unit's validity.
  - **Density.** DEVDEPEND shows 1600 for an untouched drive and after
    every sense; 6250 after a SETMODE or SETCHAR (whatever density it
    asks), MOUNT/FOREIGN (any /DENSITY, 800 too), and the first record
    read or written at BOT after a PACKACK makes the volume valid
    (`TapeDensitySensed`, `TapeDensitySet`). An unload keeps it.
  - **BOT** shows only once an operation meets it: REWIND, AVAILABLE, a
    PACKACK that makes the volume valid, a reverse operation stopped by
    it; not after a reverse read that leaves the tape there (Q01), nor
    after an erase, which rewinds (Z01).
  - **Transfers.** A read or write of 0 bytes is NORMAL with a count of
    0, decided before the drive is looked at; 1 to 13 bytes is R0's
    BADPARAM. A reverse read puts the record at the buffer's start in
    forward order, an overrun its first bytes. Noise blocks are records.
    A record over 65,535 bytes is CTRLERR with the count's low 16 bits,
    the tape left before it and the position lost. A lost position
    refuses nothing: a read at the end of the data is %X01F4 again.
  - **Skips.** SKIPRECORD crosses the second tape mark at the logical
    end (EOF, counting it) and isn't stopped by EOT; a reverse SKIPFILE
    stopped at BOT doesn't count it; SKIPFILE leaves EOF clear.
  - **Other functions.** REWIND with IO$M_RETENSION is the IOSB's
    ILLIOFUNC, not R0's; SENSEMODE with a P2 of 4 or 8 writes 8 bytes;
    SETMODE sets the default buffer size, SETCHAR the type as well. A
    mount /NOWRITE refuses writes, WRITEOF, and DSE with R0's WRITLCK,
    whatever the function's kind.
  - **Who may.** A physical function needs PHY_IO, or LOG_IO on a tape
    mounted foreign (X01, `ruleTapePhysicalForeign`). On a foreign tape,
    a process with neither needs the drive's L access for a logical
    function; P gives nothing without PHY_IO (X02).
  - **MOUNT/FOREIGN** is always private: /SYSTEM, /GROUP, and /SHARE are
    ILLOPT, and VMOUNT no longer sends MNT$M_SYSTEM for /FOREIGN in a
    single-user govax. The label given is the volume's name (VOLNAM,
    MOUNTED's message, the brief line, the full display's "Volume
    label"). The logical name given, or TAPE$, is defined in LNM$JOB as
    `SIMVAX$MUA0:` (no underscore), and LOGVOLNAM is that name. The
    brief line has a second line, "foreign" (and "wrtlck"). /BLOCKSIZE=10
    is taken, over 65,534 is `%MOUNT-F-SZTOOBIG` (new, %X1072817C).
    /QUOTA and /PROCESSOR with /FOREIGN are DCL's CONFLICT (CONSOLE.DCL's
    PROCESSOR, carried to VMOUNT's MNT$_PROCESSOR).
  - **DISMOUNT** of another job's private tape is DEVNOTMOUNT, whatever
    the caller's privileges (G03).
  - **Operation counts.** A foreign mount counts 12; one refused for
    /SYSTEM, /GROUP, or /SHARE 2 (G01); one refused for /BLOCKSIZE 1
    (*unconfirmed*: the one count G01's last reading and L01's first
    left over, with G02's SZTOOBIG the only candidate); DISMOUNT/NOUNLOAD
    2 (M01), and 3 when it unloads (O06, the reel unloaded already).
  - **INITIALIZE** of an empty tape drive is `%SYSTEM-F-MEDOFL` (Y03),
    an empty disk drive's still `%INIT-F-MEDOFL` (mnt191's Q02).
  - **SHOW DEVICE/FULL** wraps a hyphenated word after its hyphen when
    that part fits in 80 columns ("file-" ending a line), for disks too
    (vol148's display was already so); "write-locked" comes before
    "position lost" in the volume status.
  Y02 stays in `drv198Differ`: VMS 7.1's MOUNT/FOREIGN of an empty
  drive waited for a reel and went on when one was loaded, where
  govax's refuses at once with MEDOFL (Decision 9, the author's to
  settle). A record with the error flag stays *unconfirmed* (Decision 3;
  simh can't play one). HELP MOUNT tells it: /BLOCKSIZE's limit and
  SZTOOBIG, /DENSITY's 800, a foreign tape's label, private mount,
  TAPE$, and access, and /PROCESSOR (OPER, no other effect on govax).
- Subtask 9: the documents. USERS-GUIDE.md: MOUNT's format with
  /FOREIGN, /BLOCKSIZE, /DENSITY, and /PROCESSOR; "Tapes mounted
  foreign" (an example run at govax, the label, the private mount,
  TAPE$, the qualifiers, access, the unload, an empty drive);
  CONTAINER ATTACH/CAPACITY and `vax.tape.capacity`; `$MOUNT`'s
  foreign tape items. HELP: MOUNT (reviewed against STYLE-GUIDE.md,
  its chained sentences split), DISMOUNT (another job's foreign tape),
  SYSMAN (/CAPACITY). VAX-VMS-INTERNALS.md's 8.9: the tape unit, the
  driver and its gate, transfers, the density and BOT, MOUNT/FOREIGN;
  8.1 and 8.10 count the tape driver. MACRO32-MANUAL.md: "Reading and
  writing a tape" (TAPES.MAR, run at govax) and `$MTDEF` among the
  definitions. The drv198 README's oracle section, PLAN.md, CLAUDE.md.
- Decision 9 settled, at the author's word: MOUNT/FOREIGN of an empty
  tape drive waits for a reel, as VMS 7.1's did in Y02, silently, no
  operator asked, and mounts it when a reel is attached
  (`dclcmd/tapemount.go`'s `waitForReel`, over `assist.go`'s
  `MountWait`, which carries a tape drive now, and the wait loop both
  share, `waitMount`). `$MOUNT` waits the same way, in the calling
  process. Ctrl/Y gives the wait up, $STATUS kept. It doesn't wait, and
  fails with MEDOFL, with /NOASSIST (unconfirmed), at a single-user
  console (nothing could attach a reel meanwhile, as for an empty disk
  drive), and without /FOREIGN (Phase 199). mountTape's qualifier checks
  now come before the empty drive's, so a mount that would be refused
  isn't kept waiting first. At govax, loading the reel while MOUNT
  holds the terminal needed an out-of-band way, as simh's Ctrl/E is:
  termscript's ATTACH REEL and DETACH REEL (`reelload.go`, a
  `ReelLoader` terminal), which corevms's ScriptTerminal carries out as
  a host task (`hosttask.go`: `PostHostTask`, run by the machine in
  `pollEvents`) through `System.Reels`, the console's `hostReels`, a
  trusted attach as `--attach`'s (`dclcmd.AttachReel`, `DetachReel`).
  The govax connection's TAPE_LOAD and TAPE_UNLOAD use them, so nothing
  is typed and no OPCOM message is written, and the oracle drops simh's
  console lines instead of matching govax's SYSMAN. Y02's script waits
  10 seconds now, not 120, before loading the reel. `TestDRV198Oracle`
  holds every case; `TestTapeMountWaits` (multitest) holds /NOASSIST,
  Ctrl/Y, and the wait; termscript's `TestReelStatements` the
  statements. USERS-GUIDE.md, HELP MOUNT, VAX-VMS-INTERNALS.md 8.9,
  SCRIPTING.md section 13, the drv198 README, PLAN.md, and CLAUDE.md
  tell it.
