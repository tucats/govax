# tp197: tape drives, and a first sweep of what VMS writes on tapes

Phase 197's probe (`docs/planning/PHASE-197 - tapes plan and
containers.md`, subtask 7): VMS 7.1's tape drives as SHOW DEVICE,
`F$GETDVI`, and ALLOCATE show them, empty and loaded, mounted and not;
the values `$MTDEF` and `$MT2DEF` give; and a first sweep of what VMS
writes on a tape (INITIALIZE, MOUNT, COPY of a text file and of binary
ones, DIRECTORY, two BACKUP save sets), each reel brought back for the
later phases' design: the magtape driver (Phase 198), ANSI volumes
(199), RMS and DCL on tape (200), and BACKUP (201).

The reels are tape images in simh's `.tap` format
(`docs/planning/TAPE-FORMAT.md`), which govax reads and writes byte for
byte as simh does. They hold only the probe's own files, so they may be
committed.

## The files

- `tp197.probe` — the probe: the script, the files sent, the reels, the
  capture.
- `tp197.script` — the cases, at OPA0: as SYSTEM.
- `TPVAL.MAR` — TPVAL, built in SETUP: `NAME=%Xvalue` for each `$MTDEF`
  and `$MT2DEF` name in the I/O User's Reference Manual's magnetic tape
  chapter (tables 3.2, 3.3, 3.5, 3.6), with each bit's position, mask,
  and field size. govax's own `$MTDEF` is made from its output (S01).
- `TP197D.COM` — `@TP197D drive`: the drive's `F$GETDVI` items, a line
  each (`?` where F$GETDVI refuses one), then SHOW DEVICE/FULL.
- `TP197T.TXT` — a text file: lines of 0 to 200 characters.
- `tp197b.bin` — a binary file, sent as one (`BINARY`: an
  undefined-format file at VMS, its bytes as they are): four blocks, byte *i* being *i* mod 256 but each block's
  first, which is its number plus `%XB0`.
- `fixtures/notansi.tap` — a reel that isn't a VMS volume: one 80-byte
  record of text and two tape marks (`govax tape list` shows it).
  Written by hand, from TAPE-FORMAT.md's layout, when the probe was.

## The reels

| Reel | Made as | In | Brought back to |
| ---- | ------- | -- | --------------- |
| FIRST | blank | MUA0: from the start (the probe's LOAD) | `vax/first.tap`: INITIALIZE's labels (I01) after D03's foreign mount |
| FILES | blank | MUA0:, after I02 | `vax/files.tap`: an ANSI volume with five files (F01) |
| SAVESET | blank | MUA0:, after F03 | `vax/saveset.tap`: two save sets (B01, B02) |
| NOTANSI | a copy of `fixtures/notansi.tap` | MUA1:, write-locked, before W01 | not brought back; the fixture is never written |

The script changes reels between cases with the connection's
`TAPE_LOAD` and `TAPE_UNLOAD` (docs/SCRIPTING.md, section 13, "Tapes"):
at simh, Ctrl/E to `sim>`, `ATTACH TQn file` or `DETACH TQn`, and
`CONTINUE`.

## The setup

The built-in `simh` connection's, or the author's copy of it in
`~/.govax/default_root/connections/simh.connection`, which has
`TAPE_LOAD` and `TAPE_UNLOAD`: simh's VAX with the system disk on rq0
and the exchange on rq1 (`vax-xch.conf`). The tape drives are simh's
TQ as it comes, nothing in its configuration file: VMS's MUA0: to
MUA3:, a TU81 each, empty at the boot (the author's `SHOW DEVICE MU`,
2026-12-20). Nothing on the VAX needs changing first, and the probe
leaves nothing behind but its directory on the exchange volume: every
tape it mounts is dismounted and nothing stays allocated (CLEANUP), and
the reels are taken out at the end (the probe's own steps).

## Running it

    govax probe --connection simh testdata/tp197

The run asks for SYSTEM's password. It should take a few minutes.

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the probe's directory, SHOW DEVICE MU |
| S01 | TPVAL: `$MTDEF`'s and `$MT2DEF`'s values |
| D01 | MUA0: loaded with a blank reel and not mounted, MUA1: empty: their items and SHOW DEVICE/FULL; MUA0:'s profile |
| D02 | ALLOCATE of MUA1:, of `MU:` (the first free drive) with a logical name, and `/GENERIC TU81`; DEALLOCATE/ALL |
| D03 | MOUNT of the blank reel by a label (refused) and foreign; the drive mounted foreign |
| I01 | INITIALIZE of the blank reel; the drive after it |
| I02 | MOUNT by its label: the drive mounted, DIRECTORY and DIRECTORY/FULL of the empty volume; MOUNT by a wrong label, and with /OVERRIDE=IDENTIFICATION |
| F01 | a reel initialized and mounted; the files' attributes on disk; COPY to it of TP197T.TXT (variable-length text), TP197B.BIN (undefined), TPVAL.OBJ (variable-length binary), TPVAL.EXE (fixed 512), and TP197T.TXT under a name longer than 17 characters; DIRECTORY and DIRECTORY/FULL of the tape |
| F02 | COPY back from the tape of the text file, the undefined one, and the image, each copy compared with DIFFERENCES, the copies' attributes (DIRECTORY/FULL), TYPE of a file on the tape |
| F03 | DISMOUNT/NOUNLOAD: the drive after it, its reel still in it |
| B01 | a reel initialized and mounted foreign; BACKUP of two files to a save set with /REWIND/LABEL; BACKUP/LIST of it |
| B02 | a second save set written after the first; BACKUP/LIST of each |
| U01 | DISMOUNT, which unloads the reel; the drive after it |
| W01 | a write-locked reel with no labels in MUA1:: its items, MOUNT by a label (refused), MOUNT/FOREIGN, INITIALIZE (refused) |

If BACKUP asks what to do with a tape (its `BACKUP>` prompt), the case
notes the question in the capture and answers OVERWRITE.

The capture is `vax/tp197.capture`; the reels are `vax/*.tap`. The
oracle, multitest's `TestTP197Oracle`, holds govax's drives to the D
cases once they exist (subtasks 4 and 5); the reels and the rest of the
cases are the later phases' to hold govax to.
