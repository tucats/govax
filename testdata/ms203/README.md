# ms203: the tapes milestone

Phase 203's probe (`docs/planning/PHASE-203 - tapes milestone.md`,
Decision 1): the tape program's four parts in one run, on the author's
simh VAX (VMS 7.1; `MUA1:` and `MUA2:` TU81s on the TQ, `DUA2:` and
`DUA3:` RX33 disks on the RQ). It is the program's end-to-end check, not
a survey of rules: the earlier probes (tp197, drv198, ans199, rms200,
bck201, inc202, mag202) settled those, and this one runs them together
as a user would.

- **F**, files to a labeled tape and back: a text file, a binary file,
  and a command procedure copied to a blank reel, listed in full, copied
  back and compared, one typed, and a file added to the volume.
- **W**, a week of backups: a volume made on a blank disk, Monday's
  image save with /RECORD, Tuesday's and Wednesday's incrementals on the
  same reel, and on Thursday the image restored to another blank disk,
  then the incrementals newest first, the volume shown, its changed
  files typed, and ANALYZE/DISK_STRUCTURE.
- **M**, a save set across two reels of a million bytes: BACKUP asking
  for the second at the terminal, the set listed and restored across
  both, the files compared.
- **G**, a tape govax wrote: `fixtures/govax.tap`, made on the host by
  `govax tape build` (`mkfixtures`), attached with simh's scan of it
  (TAPE_LOAD's SCAN YES, so that the capture shows simh's view of the
  tape's records), mounted on VMS, listed in full, typed, copied back,
  and compared with the files it was made from.

The other direction, tapes VMS wrote read on govax, is the oracle's: the
reels the run brings back are attached to a govax and read there.

## Files

- `ms203.probe` lists the script, the files sent, the disks and reels,
  and the capture.
- `ms203.script` holds the cases, run at OPA0: as SYSTEM.
- `fixtures/notes.txt` and `fixtures/data.bin` are the fixture's files,
  sent to VMS as `MS203T.TXT` and `MS203B.BIN` (binary, 512-byte
  records) for F01 and for G01's comparisons. `data.bin` is 1,300 bytes,
  each byte its offset modulo 256.
- `fixtures/govax.tap` is the fixture: volume GOVAX1, NOTES.TXT (lines
  of text, variable-length records) and DATA.BIN (512-byte fixed-length
  records). `mkfixtures` rebuilds it; a rebuilt fixture differs in its
  labels' dates alone.
- The script uses inc202's `INC202M.COM`, `INC202C.COM`, and
  `INC202V.COM` (the volume's maker, its two rounds of changes, and the
  look at a volume) and bck201's `BCK201M.COM` (BIG1.DAT and BIG2.DAT,
  2,800 records of 250 bytes each), sent from those directories.

## The disks and reels

| Name | Made | What it is |
|------|------|------------|
| SOURCE | blank, 2,400 blocks | `DUA2:` (simh's RQ2, an RX33): the week's volume, MS203 |
| TARGET | blank, 2,400 blocks | `DUA3:` (RQ3, an RX33): Thursday's restore |
| FILES | blank | F01 and F02's volume, MS203F |
| WEEK | blank | the week's save sets, MON.BCK, TUE.BCK, and WED.BCK, label WEEK01 |
| MV1, MV2 | blank | M01's save set MV.BCK across two reels, MV0001 and MV0002 |
| GOVAX | `fixtures/govax.tap` | G01's tape, mounted read-only, so it comes back unchanged |

Each is brought back into `vax/` after the run, with the capture,
`vax/ms203.capture`.

## The cases

| Case | What it does |
|------|--------------|
| S00 | VMS's version and the drives |
| F01 | INITIALIZE and MOUNT a blank reel; COPY a text file, a binary file, and a procedure to it; DIRECTORY/FULL |
| F02 | MOUNT/NOWRITE; COPY the files back and DIFFERENCES each; TYPE one; MOUNT again and add a file; DIRECTORY |
| W01 | Monday: INITIALIZE the source, make its files, BACKUP/IMAGE/RECORD to the WEEK reel (OVERWRITE the blank reel) |
| W02 | Tuesday: round 1 of changes, an incremental with /RECORD/SINCE=BACKUP added to the reel |
| W03 | Wednesday: round 2, a second incremental; the source volume |
| W04 | BACKUP/LIST of Monday's and Wednesday's save sets |
| W05 | Thursday: the image restored to the blank target, the incrementals newest first, the volume shown, files typed, ANALYZE/DISK_STRUCTURE |
| M01 | BIG1.DAT and BIG2.DAT saved across MV1 and MV2 (OVERWRITE each, YES for the second); the set listed across both |
| M02 | the set restored across both reels; DIFFERENCES of each file |
| G01 | the GOVAX reel loaded with SCAN YES, mounted read-only, DIRECTORY/FULL, TYPE, COPY back, DIFFERENCES with the originals |

## Running it

    govax probe --connection simh testdata/ms203

The connection must define TAPE_LOAD (with CAPACITY and SCAN),
TAPE_UNLOAD, DISK_LOAD, and DISK_UNLOAD, as the built-in simh
connection does, and simh's RQ2, RQ3, TQ1, and TQ2 must be free. The
run logs in as SYSTEM, whose password the operator types when asked.

At govax, `govax probe testdata/ms203` runs it through the built-in
govax connection, which ignores SCAN. Run a copy outside the tree, with
`inc202` and `bck201` beside it, so that govax's reels don't land in
`vax/`, which holds VMS's output only.

## The oracle

The author's run on 2026-12-22, VMS 7.1 on simh, passed all 11 cases,
and simh's scan of the GOVAX reel found it a clean image (19 records, 7
tape marks). `vax/` holds its capture and the disks and reels it
brought back. Two tests in multitest hold govax to the run:

- `TestMS203Oracle` runs the probe at govax, a multiuser system named
  SIMVAX and dated as the run was. It compares each case but S00 with
  VMS's capture after Phase 202's masks (`inc202Masks`), and the reels
  govax wrote with VMS's, their labels and tape marks byte for byte and
  each save set block by its shape. It reads FILES on the host and
  checks that GOVAX came back unchanged. Every case matches.
- `TestMS203VMSReels` reads the reels VMS wrote at a govax. FILES is
  read on the host. WEEK's save sets are restored as W05 restored them,
  to a blank disk, and BACKUP/IMAGE/COMPARE holds the volume to VMS's
  own restore, `target.dsk`. MV.BCK is restored across MV1 and MV2,
  with a stacker loading the second, and BIG1.DAT and BIG2.DAT are
  compared with the records BCK201M.COM writes.

`MS203_DUMP`, `MS203_CASES`, and `MS203_ONLY` write govax's capture,
write each case's masked text beside VMS's, and choose the cases to
run.
