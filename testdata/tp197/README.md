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
- `TP197T.TXT` — a text file: lines of 0 to 200 characters. The
  exchange makes it Stream_LF at VMS.
- `TP197V.FDL` — SETUP converts TP197T.TXT by it into TP197V.TXT:
  variable-length records with carriage-return carriage control, VMS's
  usual text file.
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
| FILES | blank | MUA0:, after I02 | `vax/files.tap`: an ANSI volume with six files (F01) |
| SAVESET | blank | MUA0:, after F03 | `vax/saveset.tap`: two save sets (B01, B02), and whatever B03 leaves |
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
| F01 | a reel initialized and mounted; the files' attributes on disk; COPY to it of TP197T.TXT (Stream_LF text), TP197V.TXT (variable-length text), TP197B.BIN (undefined), TPVAL.OBJ (variable-length binary), TPVAL.EXE (fixed 512), and TP197T.TXT under a name longer than 17 characters; DIRECTORY and DIRECTORY/FULL of the tape |
| F02 | COPY back from the tape of the two text files, the undefined one, and the image, each copy compared with DIFFERENCES, the copies' attributes (DIRECTORY/FULL), TYPE of a file on the tape |
| F03 | DISMOUNT/NOUNLOAD: the drive after it, its reel still in it |
| B01 | a reel initialized and mounted foreign; BACKUP of two files to a save set with /REWIND/LABEL; BACKUP/LIST of it |
| B02 | a second save set written after the first, the volume's label given (/LABEL); BACKUP/LIST of each |
| B03 | a save set appended with no /LABEL, /NOASSIST: BACKUP's question at the terminal, answered QUIT |
| U01 | DISMOUNT, which unloads the reel; the drive after it |
| U02 | MOUNT, by a label and foreign, and INITIALIZE of the drive U01 unloaded and of MUA2:, never loaded; SHOW DEVICE MU |
| W01 | a write-locked reel with no labels in MUA1:: its items, MOUNT by a label (refused), MOUNT/FOREIGN, INITIALIZE (refused) |

If BACKUP asks at the terminal what to do with a tape ("specify
option"), the case notes the question in the capture and answers QUIT.

## The first run (2026-12-20)

The author's first run, of a version without B03, U02, and TP197V,
passed every case but B02, whose BACKUP had no /LABEL: BACKUP wanted a
volume labelled for the save set's name, refused SAVE01
(`%BACKUP-W-MOUNTERR, volume 1 on _SIMVAX$MUA0 was not mounted because
its label does not match the one requested`), and asked an operator
through OPCOM (`specify option (QUIT, NEW tape or OVERWRITE tape)`), a
request the script couldn't answer; it timed out and interrupted
BACKUP. B02 now gives /LABEL, and B03 asks the question at the
terminal. That run also showed:

- an empty drive answers `F$GETDVI` and SHOW DEVICE as a loaded one
  does, until a MOUNT or INITIALIZE tries it;
- DEVDEPEND's density is 1600 until the tape is first read, 6250
  afterwards;
- a DISMOUNT without /NOUNLOAD has simh take the reel out of the drive
  (the probe's own `DETACH TQ0` afterwards: "Unit not attached");
- a text file sent to the exchange is Stream_LF at VMS, so TP197V.TXT
  was added for VMS's usual text file.

## The second run (2026-12-20)

The capture (`vax/tp197.capture`) and the reels are the second run's,
the script as it stands. Every case passed but two, each recovered by
Ctrl/Y, and each a finding:

- **B03**: BACKUP/NOASSIST asked its question at the terminal, as
  hoped (`specify option (QUIT, NEW tape or OVERWRITE tape)`, then the
  prompt `BACKUP> `), and QUIT ended it (`%BACKUP-F-ABORT, operator
  requested abort on fatal error`), nothing written. The case's second
  command then listed TP197C.BCK, the save set QUIT never wrote:
  BACKUP/LIST, with /ASSIST, asked an operator through OPCOM for a
  volume labelled for it (`Please mount volume TP197C in device
  _SIMVAX$MUA0:`, `BACKUP requests: Saveset TP197C.BCK, Volume number
  01, for read`), and waited until the Ctrl/Y.
- **U02**: MOUNT/NOASSIST/FOREIGN of MUA0:, its reel taken out by U01's
  unload, neither failed nor asked anyone: it waited, with nothing
  written, until the Ctrl/Y 60 seconds later. The case's other
  commands (MUA2:, never loaded, by a label and foreign, and its
  INITIALIZE) didn't run; Phase 198's probe asks them, and how long
  VMS waits.

The oracle compares neither case's waiting command.

The capture is `vax/tp197.capture`; the reels are `vax/*.tap`. The
oracle, multitest's `TestTP197Oracle`, runs the probe at govax (the
govax connection's TAPE_LOAD attaching each reel by SYSMAN's CONTAINER
ATTACH) and holds the cases its `tp197Run` lists to the capture: S01,
D01, and D02, the drives and ALLOCATE, and from Phase 198 D03 and W01,
the foreign mounts. S00 is each system's own setup
and isn't compared. The reels and the rest of the cases are the later
phases' (199 to 201) to hold govax to, each adding its cases to the
list.
