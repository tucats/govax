# inc202: image and incremental backup

Phase 202's probe (`docs/planning/PHASE-202 - image and incremental
backup.md`): VMS 7.1's BACKUP saving a volume whole and incrementally,
and restoring it, on the author's simh VAX (a VAX 8600, `MUA1:` a TU81
on the TQ, `DUA2:` and `DUA3:` RX33 disks on the RQ). It settles what
the manual leaves open:

- the image save set's records;
- which files an image save takes and how a restore lays them out
  (file IDs, placement, the volume's parameters);
- which files /SINCE=BACKUP takes in 7.1;
- how /INCREMENTAL treats files deleted and renamed since the image;
- /DELETE, /FAST, /JOURNAL and its file, /CONFIRM's question,
  /PHYSICAL's save set;
- BACKUP's copy and compare between disks;
- the refusals of qualifiers that don't go together;
- which of a later VMS's BACKUP qualifiers 7.1 takes.

## Files

- `inc202.probe` lists the script, the files sent, the disks and reels,
  and the files fetched.
- `inc202.script` holds the cases, run at OPA0: as SYSTEM.
- `INC202M.COM` makes the source volume's directories and files on the
  device P1 names, the same bytes on any system:
  - [A] holds text files, a file with an ACL, two versions of V.TXT, and
    BIG.DAT (120 records of 250 bytes);
  - [A.SUB] holds a text file;
  - [B] holds text files: one owned by [200,201], one marked NOBACKUP,
    and LOST.TXT, whose directory entry is removed (a lost file). [B]
    keeps 3 versions.
- `INC202C.COM` changes the source volume between the backups.
  - Round 1 adds a file and appends to another, deletes a file, renames
    one into another directory, makes a directory [C] with a file, and
    adds a version.
  - Round 2 appends to the new file, deletes [C] and its file, deletes
    a file and makes another in [A.SUB], and changes a file's
    protection and nothing else.
- `INC202V.COM` shows a volume: SHOW DEVICE/FULL, every file with its
  file ID, sizes, owner, and protection, then the files' revision and
  backup dates.

## The disks and reels

| Name | Made | What it is |
|------|------|------------|
| SOURCE | blank, 2400 blocks | `DUA2:` (simh's RQ2, an RX33): the volume backed up, initialized in V01 with a cluster of 2, 300 files at most, 60 headers, an extension of 8, 20 directories, owner [200,201], and a volume protection |
| TARGET | blank, 2400 blocks | `DUA3:` (RQ3, an RX33): the volume restored, copied, and physically restored; left holding R02's restore |
| FULL | blank | the image save set (label FULL01), the two incrementals, J01's save set |
| PHYS | blank | the physical save set (label PHYS01) |

Each is brought back into `vax/` after the run, with the image save set
I02 writes on disk (`full.bck`) and the journals J01 writes
(`inc202.bjl`, and `backup.bjl`, the default journal).

## The cases

| Case | What it asks |
|------|--------------|
| S00 | VMS's version, the two disks (not compared) |
| V01 | the source volume initialized with its parameters, mounted, its files made; the volume; BIG.DAT's header |
| I01 | an image save with /RECORD to a blank reel (OVERWRITE): /LOG's files; the listing /FULL; the backup dates recorded |
| I02 | an image save to a disk save set, without /RECORD; its listing |
| I03 | image saves refused: a file specification, /SINCE, /EXCLUDE, a target disk not mounted foreign, a directory as the output |
| N01 | round 1 of changes; an incremental with /RECORD/SINCE=BACKUP appended to FULL; its listing |
| N02 | round 2 of changes; a second incremental; its listing; the source after both |
| N03 | an incremental with nothing changed; /BACKUP with /BEFORE and /SINCE dates |
| N04 | /SINCE=BACKUP on a volume never saved with /RECORD, before and after one file is |
| D01 | /DELETE after a save; with /RECORD (refused?); with /VERIFY; in a restore (refused?) |
| F01 | /FAST: the whole volume and the order of its files; with /SINCE=BACKUP; in a restore (refused?) |
| J01 | /JOURNAL: saves to the reel and to disk in a named journal, one in the default journal; the listings, with /SELECT, /EXCLUDE, /SINCE, /BEFORE, and to a file |
| K01 | /CONFIRM: its question; Y, N, YES, NO, then Q; ALL on another save |
| Q01 | /TRUNCATE, /CONVERT, /ALIAS, /NOINCREMENTAL, /HEADER_ONLY, /FILES_SELECTED, /INPUT_FILES, /VOLUME, /IGNORE=ACCESSIBILITY, /OWNER_UIC, /INCREMENTAL, /INITIALIZE, /PHYSICAL on a listing: which VMS 7.1 takes |
| E01 | qualifiers that don't go together, or go with another operation |
| P01 | /PHYSICAL: a save to a blank reel, its listing, a restore to TARGET mounted foreign, a compare; refusals |
| C01 | an image copy from SOURCE to TARGET mounted foreign; an image compare; the copy |
| C02 | files copied to a directory; compared; a copy changed and compared again; a copy with /RECORD; a copy with /DELETE |
| R03 | an image restore with /NOINITIALIZE over TARGET initialized otherwise (cluster 3, 100 files, label OTHER); the incrementals oldest first; the volume |
| R01 | an image restore from FULL, initialized from the save set; the volume; BIG.DAT's header; an image compare |
| R02 | the incrementals newest first over R01's restore; the volume; its changed files typed; ANALYZE/DISK_STRUCTURE |
| R04 | files restored selectively from the image save set, on the reel and on disk; /INCREMENTAL refused with a file specification, /REWIND, files |
| U01 | DISMOUNT unloads a disk: the drive offline afterwards (SHOW DEVICE, F$GETDVI's AVL and MNT), INITIALIZE's MEDOFL and MOUNT/NOASSIST's; the disk put back and mounted again |

/INCREMENTAL takes no input save-set qualifier, /REWIND among them, so
the script loads FULL again before each incremental restore, to start
from the reel's beginning.

## How it was run

```text
govax probe --connection simh testdata/inc202
```

The connection must define TAPE_LOAD, TAPE_UNLOAD, DISK_LOAD, and
DISK_UNLOAD (SCRIPTING.md's "Disks"), and simh's RQ2 and RQ3 must be
free.

Run on the author's simh VAX (VMS 7.1) on 2026-12-22 by `govax probe
--connection simh inc202.probe`: 23 cases, 23 passed. `vax/` holds what
it brought back: the capture (`inc202.capture`), the reels (`full.tap`,
`phys.tap`), the disks as the run left them (`source.dsk`,
`target.dsk`), and the fetched save set and journals (`full.bck`,
`inc202.bjl`, `backup.bjl`).

Every disk is dismounted `/NOUNLOAD` but in U01: VMS's DISMOUNT
unloads a disk, and the drive stays offline until the disk is put back
(a first run, stopped at P01, found it; simh let go of the disk's file
at the unload, so U01's DISK_UNLOAD found the unit not attached).

## The oracle

multitest's `TestINC202Oracle` (`internal/multitest/inc202oracle_test.go`)
runs the probe at govax, a multiuser system dated as this run was, and
compares each case but S00 with `vax/inc202.capture` after its masks,
and the reels govax writes with `vax/full.tap` and `vax/phys.tap`: the
labels and tape marks byte for byte, each save set block by its
records' shape. `inc202Differ` lists the cases govax doesn't yet run as
VMS did, each with its reason. With `INC202_CASES` naming a directory,
each case's masked text is written there as ID.vms and ID.govax, with
the reels and disks govax wrote; `INC202_DUMP` names a file for govax's
capture; `INC202_ONLY` runs only the cases it names.

VMS's capture lost some bytes in I01's full listing (B.DIR's record
format through B1.TXT's record attributes); the oracle leaves that
stretch out of both sides.
