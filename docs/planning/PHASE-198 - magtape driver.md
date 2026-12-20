# Phase 198 — The magtape driver

**Status:** drafted 2026-12-20 with the tape program's plan, to reserve
the number; not started. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). When this phase starts, its survey and decisions are written
here, and the subtasks below are revised from what the phases before it
found.

## Goal

`$QIO`'s logical and physical functions on a tape drive, as VMS 7.1's
driver for a TU81 on simh's TQ gives them: reads forward and in reverse,
writes, tape marks, skips, rewinds and unloads, sense and set mode, EOT
and capacity, position lost; who may issue each; MOUNT/FOREIGN of a tape
and DISMOUNT/UNLOAD. A VAX program can allocate a drive, mount a tape
foreign, write and read it, and dismount and unload it (the author's
items 2 to 4).

## Survey

To be written when the phase starts, from the probe and the fixtures
the phases before it left.

## Decisions

The program's are Phase 197's Part B. This phase's own are written here
when it starts.

## Subtasks (draft)

1. The tape unit in rms: position, BOT, EOF, EOT, LOST, the serious
   exception, density, volume valid, over `tapeimage`.
2. The driver's function table: IO$_READLBLK, READPBLK, READVBLK
   (forward and IO$M_REVERSE; overrun's partial data and full count;
   noise blocks under 14 bytes skipped), IO$_WRITELBLK, WRITEPBLK,
   WRITEVBLK (under 14 bytes BADPARAM, at most 65,535), IO$_WRITEOF.
3. IO$_SKIPRECORD and IO$_SKIPFILE (counts in the IOSB, a tape mark's
   plus one, logical end-of-volume detection and SS$_ENDOFVOLUME),
   IO$_REWIND, IO$_UNLOAD and REWINDOFF, IO$_AVAILABLE, IO$_PACKACK,
   IO$_DSE and IO$M_ERASE (an EOM marker and a rewind, as simh's TQ
   erase), IO$_FLUSH.
4. IO$_SENSEMODE, SENSECHAR, SETMODE, SETCHAR (density only at BOT), the
   IOSB's second longword, DVI$_DEVDEPEND kept current.
5. EOT and capacity: the EOT status on writes and tape marks past it, a
   read's normal status there, TMSCP's serious exception and what clears
   it, position lost after a bad record or EOM.
6. Who may: the functions' privileges (LOG_IO, PHY_IO) and the drive's
   L and P bits through Phase 192's table; a function on a tape not
   mounted (the manual's "device not mounted" or "invalid volume").
7. MOUNT/FOREIGN of a tape (and `$MOUNT` with MNT$M_FOREIGN on a tape),
   DISMOUNT with /UNLOAD and /NOUNLOAD, SHOW DEVICE of a foreign tape,
   the drive's state after an unload.
8. The probe drv198: a MACRO-32 program run on simh doing every function
   and modifier, its IOSBs logged, its tape fetched; `TestDRV198Oracle`
   runs it at govax and compares the logs and the tapes byte for byte.
   The round trip: govax's tapes scanned clean by simh's `ATTACH -V -L`,
   and read by the same program there.
9. The documents.

## Probe

`drv198`, run on the author's simh VAX by `govax probe` (Phase 197,
subtask 6) before the code it settles; its captures and its `.tap` files
are committed in `testdata/drv198`, and its oracle compares both (Phase
197, Decision 11).

## Where things stand

Drafted; not started.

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
