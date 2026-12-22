# mag202: SET MAGTAPE

Phase 202's probe for SET MAGTAPE (`docs/planning/PHASE-202 - image and
incremental backup.md`, subtask 20), added at the author's request. It
records what VMS 7.1's SET MAGTAPE does to a foreign tape in a TU81:
each qualifier's messages and status, where each positioning leaves the
tape, and what SET MAGTAPE refuses. The DCL Dictionary gives the
qualifiers but none of the messages, and leaves open what a skip does
past the logical end of the volume, a negative block count, and two
options at once.

The probe was written before govax had SET MAGTAPE, and the author
ran it on the simh VAX on 2026-12-22 (13 cases, 13 passed). govax's
SET MAGTAPE was then written from its capture.

The reels are tape images in simh's `.tap` format
(`docs/planning/TAPE-FORMAT.md`). They hold only the probe's own data,
so they may be committed.

## The files

- `mag202.probe` lists the script, the files sent, the reels, and the
  capture.
- `mag202.script` holds the cases, run at OPA0: as SYSTEM.
- `DRV198.MAR` and `DRV198D.COM` are drv198's program and drive
  procedure (`testdata/drv198/README.md`), sent again. After each SET
  MAGTAPE, the script's WHERE runs DRV198 to read the next block of 16
  bytes and sense the drive: the BUF= line's first longword names the
  record the tape was at, and a tape mark reads as SS$_ENDOFFILE.

## The reels

- SCRATCH, blank, in MUA0: from the start. W01 mounts it foreign and
  writes three files with DRV198, every record 16 bytes, byte *i* its
  seed plus *i*: seeds `%X10`, `%X11`, `%X12` and a tape mark; `%X20`,
  `%X21` and a tape mark; `%X30` and two tape marks, the logical end of
  the volume. E01 writes another tape mark after the third file's.
- LABELED, blank, loaded in MUA1: for X02, which tries SET MAGTAPE on
  it loaded and not mounted, then initializes it as LBL202 and mounts
  it labeled.

## The cases

- S00: VMS's version and the tape drives.
- W01: SCRATCH mounted foreign and its files written, then read from
  BOT.
- R01: `/REWIND`, with `/LOG`, and at BOT already.
- K01, K02: `/SKIP=FILES:n` forward (0 to past the logical end) and
  backward (at a tape mark, inside a file, past BOT).
- K03: `/SKIP=BLOCK:n` and `/SKIP=RECORD:n`, across a tape mark, back,
  0, 32,767 and 32,768.
- K04: `/SKIP=END_OF_TAPE`, `/SKIP` with `/REWIND`, two options at once,
  and malformed options.
- E01: `/END_OF_FILE`, then the files read back.
- D01: `/DENSITY` away from BOT and at it, the TU81's densities and
  others.
- Q01: `/LOGSOFT`, `/MEDIA_FORMAT`, `/RETENSION`, `/FAST_SKIP`, and
  `/LOG` alone.
- X01: no privileges, a disk, a drive the system hasn't, a name that
  isn't a device. MUA1: is empty here and isn't named, since a `$QIO` to
  an empty drive waits for a reel (drv198's Y01).
- X02: a tape loaded and not mounted, and a labeled tape mounted.
- U01: `/UNLOAD`, the drive and the mount after it, and DISMOUNT.

## Running it

    govax probe --connection simh testdata/mag202

The connection must define TAPE_LOAD and TAPE_UNLOAD (the built-in simh
connection does). `vax/` holds what the run brings back: the capture
(`mag202.capture`) and the reels (`scratch.tap`, `labeled.tap`).

## The oracle

multitest's `TestMAG202Oracle` runs the probe at govax and compares
each case but S00 with VMS's capture, after bck201's masks (simh's
console, blank lines, the operation counts), and the reels govax wrote
with VMS's: SCRATCH byte for byte, LABELED by its labels' shapes. Every
case matches. `MAG202_DUMP=FILE` writes govax's capture, and
`MAG202_CASES=DIR` writes each case's masked text as `ID.vms` and
`ID.govax`.
