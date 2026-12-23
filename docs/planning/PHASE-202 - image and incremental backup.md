# Phase 202 — Image and incremental backup

**Status:** started 2026-12-22: the survey, decisions, and subtasks
written; the probe inc202 written, for the author's run on simh. The
tape program's plan, its decisions, and the author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C); its Decision 12 is this phase's charge.

## Goal

BACKUP complete for a volume and its schedule (the author's item 6;
Phase 197, Decision 12, "let's try to be complete"):

- BACKUP/IMAGE: a volume saved whole, to tape or to a disk save set;
  restored to a disk mounted foreign, initialized from the save set
  (or, with /NOINITIALIZE, from its own home block); compared.
- Incremental backup in the manual's form: BACKUP/RECORD
  .../SINCE=BACKUP saves, and BACKUP/INCREMENTAL restores of them over
  an image restore, newest first, files deleted since left out.
- The other qualifiers the manual's examples use, and every qualifier of
  VMS 7.1's BACKUP that a tape or a volume touches: /DELETE, /FAST,
  /JOURNAL (and BACKUP/LIST/JOURNAL), /CONFIRM, /PHYSICAL, and the
  rest the probe finds VMS 7.1 has.

## Survey

### What the manual says

The *HP OpenVMS System Management Utilities Reference Manual A–L*,
chapter 7 (`VMS SYSAdmin I.txt`), is the reference. It describes
OpenVMS 8.x's BACKUP; what VMS 7.1's BACKUP (V6.2) lacks of it is for
the probe to find (Q01).

**The kinds of operation (7.1).** An image backup saves every file of a
volume; the first backup of a disk must be one. An image restore
initializes the output disk and restores the whole volume; an image
copy initializes the output disk and copies a volume; an image compare
compares whole volumes. An incremental backup saves the files created
or modified since the last /RECORD backup; an incremental restore,
`/INCREMENTAL`, restores one. A physical operation copies, saves,
restores, or compares a volume's logical blocks, ignoring its
structure. File-selection qualifiers aren't allowed in an image save
or copy; files may be restored selectively from an image save set.

**/IMAGE (7–51).**

- Needs write access to INDEXF.SYS and BITMAP.SYS, or a write-locked
  input, and read access to every file. BACKUP opens the index file to
  synchronize with the file system.
- The input and output devices must differ, except that an image save
  may write a save set to a disk.
- A save takes every file, those marked for delete and lost files (no
  directory entry) too. A NOBACKUP file's attributes are saved but not
  its contents, unless /IGNORE=NOBACKUP. A file open for write by
  another user is left out, attributes and all, unless
  /IGNORE=INTERLOCK.
- A restore or copy initializes the output from the save set's volume
  summary record, unless /NOINITIALIZE, which keeps the output's own
  initialization data. Every file is restored. The output is mounted
  /FOREIGN. Files are stored contiguously, so their placement changes.
  The structure level can't change.
- With a volume set, the output must have as many volumes as the
  input.
- The example's /LOG lines are CREATED for each file, the reserved
  files among them ([000000]000000.DIR, BACKUP.SYS, CONTIN.SYS,
  CORIMG.SYS, VOLSET.SYS, ...).

**/INITIALIZE (7–55).** Valid only with /IMAGE in a restore or copy (and
for sequential-disk save sets, which govax hasn't). /INITIALIZE is the
default for an image restore. /NOINITIALIZE uses the data on the
output volume, which must be a Files-11 volume of the save set's
structure level. The storage bitmap is sized for the whole physical
volume.

**/INCREMENTAL (7–53).**

- Only a restore. The output names a device only. No input save-set
  qualifiers. /BY_OWNER=ORIGINAL is assumed. ODS-2 only.
- The procedure: an image restore of the newest image save set (which
  must have been written /IMAGE/RECORD); then the volume mounted
  file-structured; then the incremental save sets since, newest first.
  The manual says the result is right in any order, newest first being
  the quickest.

**/SINCE=BACKUP (7–87) and /BACKUP (7–17).** `/BACKUP` selects by the
backup date that /RECORD writes, and also takes files that have none.
`/SINCE=BACKUP` compares each file with its own backup date. Do an
image backup with /RECORD first; without one, an incremental saves
more than it must, to make a restore work. /NOINCREMENTAL's entry
(7–70) adds the version history: VMS 6.2 didn't save the files and
subdirectories under a modified directory, VMS 7.0 and 7.1 save all of
them, and /NOINCREMENTAL (7.2 on) turns that off.

**/RECORD (7–77).** Only in a save or copy, on ODS-2 or ODS-5. SYSPRV is
needed "to use the /RECORD qualifier on files". The date written is
the save set's creation time. /VERIFY failures aren't recorded. Not
with /DELETE, /COMPARE, or /PHYSICAL.

**/DELETE (7–33).** Only in a save or copy. The selected files are
deleted after every file has been processed. Files the user may not
delete aren't. With /VERIFY, files that fail aren't deleted. Not with
/PHYSICAL, /RECORD, or /COMPARE.

**/FAST (7–41).** A save's input is found by scanning the index file
for files that match, not by walking directories. It needs write
access to INDEXF.SYS, or a write-locked input. Ignored with /IMAGE,
which scans so anyway. Not in a restore.

**/JOURNAL (7–59).**

- A save writes a journal, SYS$DISK:[]BACKUP.BJL by default, file type
  .BJL. A journal that exists is appended to; an empty file starts it
  anew.
- `BACKUP/LIST/JOURNAL[=file]`, with no specifiers, lists it, to
  SYS$OUTPUT or /LIST's file. /BEFORE, /SINCE (the save set's creation
  time), /EXCLUDE, and /SELECT pick its files.
- The example's listing: "Listing of BACKUP journal", "Journal file
  _DB1:[SYSMGR]ARCH.BJL;1 ON 7-OCT-2002 00:45:43.01", "Save set
  WKLY.BCK, created on ...", "Volume number 1, volume label WKL101",
  then the files, indented.
- Not with /PHYSICAL.

**/PHYSICAL (7–73).**

- The specifiers are devices, and must differ.
- Fatal with /DELETE, /IMAGE, /INCREMENTAL, /JOURNAL, and /RECORD.
- The output disk is mounted /FOREIGN. The input is mounted /FOREIGN,
  or the user has LOG_IO or PHY_IO.
- Tapes are mounted foreign by BACKUP itself.
- A physical save set is read only by a physical operation, and a file
  save set only by a file operation.

**/CONFIRM (7–28).** An input file-selection qualifier. Each file is
asked about ("DISK$DEFAULT:[WONDER]CRE.LIS;1, copy? (Y or N): ", a
space after the colon), Y or YES processing it.

**The rest of the 8.x list.** /ALIAS, /CONVERT, /FILES_SELECTED,
/HEADER_ONLY, /INPUT_FILES, /NOINCREMENTAL, and /TRUNCATE are later
than VMS 7.1, or concern what govax hasn't (ODS-5, shelving).
/OWNER_UIC is /BY_OWNER's old name. /VOLUME picks one volume of a disk
volume set, which govax hasn't. The probe asks VMS 7.1 which of them
it takes (Q01).

### What govax has

- Phases 69, 139, 196, and 201: BACKUP saves, restores, lists, and
  compares files and save sets, on disk and tape.
  - /RECORD writes each saved file's backup date
    (`backupSave.record`).
  - /BACKUP is a date kind for /SINCE and /BEFORE
    (`dclcmd/selection.go`), with TODAY, TOMORROW, and YESTERDAY but
    no BACKUP keyword.
- No /IMAGE, /INCREMENTAL, /INITIALIZE, /DELETE, /FAST, /JOURNAL,
  /CONFIRM, or /PHYSICAL in console.dcl's BACKUP.
- `BackupOperationFor` refuses a command with no save set on either
  side (govax's NOSAVESET): BACKUP has no copy and no file-to-file
  compare.
- `internal/backup` reads records of type 1 (summary), 3 (file), and 4
  (VBN), and skips the rest. Types 2 (volume summary), 5 (physical
  volume attributes), and 6 (logical blocks) are an image or physical
  save's: named, never seen.
- ods2 v0.1.43:
  - `Initialize` takes `InitializeOptions` (label, owner, protections,
    cluster, maximum files, extension, headers, directories, index
    position).
  - `CreateHeader` takes the next free header. There's no way to give
    a file the number it had, which an image restore needs if VMS
    keeps file IDs (the probe will tell).
- `govax probe` gives VMS reels (TAPE) but no disks. An image restore
  needs a scratch disk on simh's VAX, mounted foreign.

### What the probe settles

- The image save set: the volume summary record's attributes, which
  files are saved and in what order (the reserved files, a lost file, a
  NOBACKUP file), and the listing of one (/LIST, /FULL).
- The image restore: the volume's parameters taken from the summary
  (label, cluster size, maximum files, headers, owner, protection) and
  with /NOINITIALIZE from the target; the file IDs, the placement
  (contiguous), the order of the files, the reserved files' sizes, and
  /LOG's lines.
- The incremental save: which files /SINCE=BACKUP takes in 7.1
  (directories modified, the files under them), with /RECORD on the
  image before it and without, and what its listing shows.
- The incremental restore: files deleted since the image taken away,
  renamed files, new directories, the order rule, and its messages.
- /DELETE, /FAST (the order of the files), /CONFIRM's prompt and
  answers, /JOURNAL's file (fetched as bytes) and its listing,
  /PHYSICAL's save set and its restore and compare, BACKUP copy and
  compare between disks (file and image), and the refusals of the
  qualifiers' combinations.
- Which of the 8.x qualifiers VMS 7.1 takes.

## Decisions

The program's are Phase 197's Part B. This phase's own:

1. **The probe first.** inc202 settles the formats that nothing else
   shows: the volume summary record, the image save's files, the
   journal file, the physical save set. The code that depends on them
   waits for its run. The selection rules, /CONFIRM, and /DELETE
   don't, and come first.
2. **A probe's disks.** A probe file gets DISK lines, as it has TAPE
   lines: `DISK name [FROM "fixture.dsk"] [AS "host.dsk"] [BLOCKS n]`,
   a blank disk of n blocks (zeros) or a copy of a fixture, brought back
   with AS. The connection loads one with DISK_LOAD unit file TYPE and
   takes it out with DISK_UNLOAD unit:
   - simh's: `SET RQn type` and `ATTACH RQn file` at sim>;
   - govax's: a new statement, `ATTACH DISK "DUA2:" "file" WRITE` (and
     `DETACH DISK`), out of band like ATTACH REEL.

   inc202's disks are RX33s, 2400 blocks (1.2 MB), small enough to
   commit as VMS left them (Phase 197, Decision 10), as DUA2: and
   DUA3: (simh's RQ2 and RQ3).
3. **The image save set as VMS writes it.** The volume summary record,
   the reserved files' records, and the order of the files follow the
   probe's save sets, read from their bytes as Phase 69's were.
4. **Image restore through ods2.** The target is initialized with
   ods2's `Initialize` from the volume summary (or its own home block),
   then the files are created contiguously in the save set's order.
   File IDs and placement follow what the probe shows. New ods2 API
   (a header given its file number, contiguous allocation) needs an
   ods2 tag, which needs the author's leave (Question 3).
5. **/INCREMENTAL as VMS does it.** The rule for deleted and renamed
   files comes from the probe's restores. The working guess: an
   incremental save set holds every directory whole, and a restore
   removes the files a restored directory no longer lists.
6. **Copy and file-to-file compare** (Question 1). An image copy is
   one of /IMAGE's four operations, and /DELETE, /RECORD, and
   /INITIALIZE apply to copies. So BACKUP's copy (files to files,
   volume to volume) and compare (files with files, volume with
   volume) are proposed for this phase. govax's NOSAVESET goes.
7. **/PHYSICAL** (Question 2): save, restore, copy, and compare of a
   volume's logical blocks, to tape or a disk save set, in VMS's
   physical save set format.
8. **The qualifiers VMS 7.1 hasn't.** Those the probe finds VMS 7.1
   doesn't take stay out of the grammar, so DCL refuses them as
   VMS's does (IVQUAL). /VOLUME, if VMS 7.1 takes it, is accepted and
   refused for want of disk volume sets ("not yet supported").
9. **The journal in VMS's format.** A BJL file is written as VMS's
   are, from the probe's fetched journals, so that VMS's BACKUP lists
   govax's journal and the reverse.
10. **Privileges as the manual gives them.** /IMAGE and /FAST need
    write access to the input's INDEXF.SYS (or a write-locked
    volume). /RECORD needs SYSPRV. /PHYSICAL's input needs a foreign
    mount, LOG_IO, or PHY_IO. The output of an image restore, image
    copy, or physical restore is a volume mounted foreign. The probe
    runs as SYSTEM, so the refusals' messages are govax's choice
    where it doesn't show them (unconfirmed).

## Questions for the author

1. **Copy operations.** Is BACKUP's copy (files to files, `BACKUP/IMAGE
   DUA2: DUA3:`) and disk-to-disk compare in this phase's scope
   (Decision 6), or a later one?
2. **/PHYSICAL.** In scope (Decision 7)?
3. **ods2.** May I tag and push ods2 for the image restore's new API
   (Decision 4), as earlier phases did?
4. **simh's disks.** inc202 puts RX33 disks in RQ2 and RQ3 (DUA2: and
   DUA3:) at sim>, as reels go in the TQ. Are RQ2 and RQ3 free in your
   simh configuration?

## The author's answers (2026-12-22)

1. Copy and disk-to-disk compare: in scope (Decision 6).
2. /PHYSICAL: in scope (Decision 7).
3. ods2 may be tagged and pushed for the new API (Decision 4).
4. The subtasks that don't depend on the probe go ahead while the
   author runs it on simh.

## Subtasks

1. The survey, decisions, and subtasks; the probe inc202 written. (done
   2026-12-22)
2. A probe's disks: DISK lines, ATTACH DISK and DETACH DISK, DISK_LOAD
   and DISK_UNLOAD in the built-in connections; inc202 checked with
   `govax probe --check` and run at govax. (done 2026-12-22)
3. /SINCE=BACKUP and the incremental save's selection (VMS 7.1's rule
   for modified directories); /RECORD's privilege. (done 2026-12-22;
   the privilege unconfirmed, below)
4. /CONFIRM and /DELETE. (done 2026-12-22)
5. /FAST. (done 2026-12-22)
6. /JOURNAL and BACKUP/LIST/JOURNAL. (done 2026-12-22)
7. Image save sets read and listed: the volume summary record, VMS's
   image save sets from the probe. (done 2026-12-22)
8. BACKUP/IMAGE save, to a disk save set and to tape, with /RECORD. (done 2026-12-22)
9. BACKUP/IMAGE restore, /INITIALIZE and /NOINITIALIZE; files restored
   selectively from an image save set; image compare. (done 2026-12-22)
10. BACKUP/INCREMENTAL restore. (done 2026-12-22)
11. Copy and compare between disks, files and volumes. (done 2026-12-22)
12. /PHYSICAL. (done 2026-12-22)
13. The remaining qualifiers VMS 7.1 has (Q01's answer), and the
    refusals of their combinations. (done 2026-12-22)
14. `TestINC202Oracle`, held to the probe's captures, reels, and disks.
    (done 2026-12-22)
15. The documents. (done 2026-12-22)
16. INITIALIZE of a disk with the volume's parameters: /CLUSTER_SIZE,
    /MAXIMUM_FILES, /HEADERS, /EXTENSION, /DIRECTORIES, /INDEX,
    /FILE_PROTECTION, and the rest of the DCL Dictionary's disk
    qualifiers (inc202's V01 at govax: IVQUAL on /CLUSTER_SIZE; govax
    had them only on INITIALIZE/CONTAINER). (done 2026-12-22)
17. DUMP/HEADER (and /FILE_HEADER), a file's header as VMS's DUMP shows
    it, held to inc202's V01 and R01 (govax's DUMP has no /HEADER).
    (done 2026-12-22)
18. DISMOUNT of a disk unloads it, as VMS's does: the drive offline
    afterwards (INITIALIZE's MEDOFL, MOUNT's operator request) until the
    disk is put back; /NOUNLOAD leaves it online. Held to inc202's U01.
    (The first run on simh, stopped at P01, found VMS's unload; govax's
    DISMOUNT left the drive online.) (done 2026-12-22)
19. SET FILE/REMOVE and SET FILE/ENTER, as the DCL Dictionary gives
    them: a directory entry removed with the file left (VMS's clears the
    header's back link: vax/source.dsk's LOST.TXT, (25,1), back link
    (0,0,0)), and one entered for a file. govax has neither; inc202's
    INC202M.COM makes its lost file with /REMOVE, which the oracle needs
    (found in subtask 8). (done 2026-12-22)
20. SET MAGTAPE, as the DCL Dictionary gives it (the author's request,
    2026-12-22): a foreign tape positioned from DCL, /SKIP=(BLOCK:n,
    FILES:n, RECORD:n, END_OF_TAPE), /REWIND, /UNLOAD, /END_OF_FILE, and
    /DENSITY, /LOG, /[NO]LOGSOFT, /MEDIA_FORMAT, /RETENSION, and
    /FAST_SKIP as VMS 7.1 takes them on a TU81, over Phase 198's driver
    functions. A probe, `testdata/mag202`, settles its messages and
    refusals on the author's simh VAX. (done 2026-12-22)

## Probe

`inc202` (`testdata/inc202`, its README.md), run on the author's simh
VAX by `govax probe` before the code it settles. Its captures, `.tap`
files, disks, and fetched save set and journal files are committed in
`testdata/inc202/vax`, and its oracle compares them (Phase 197,
Decision 11).

`mag202` (`testdata/mag202`, its README.md), SET MAGTAPE's, run on the
author's simh VAX (13 cases, 13 passed) before the command existed in
govax; `TestMAG202Oracle` compares its capture and reels.

## Where things stand

Started 2026-12-22. The probe inc202 ran on the author's simh VAX (23
cases, 23 passed), and `TestINC202Oracle` holds govax to it, every
case. Subtasks 1 to 20 are done; subtask 20, SET MAGTAPE, added at the
author's request, is held to its probe mag202 (13 cases) by
`TestMAG202Oracle`, every case and both reels. PLAN.md's summary and
CLAUDE.md's phase list are written (done 2026-12-22), and the
author's hands-on check passed (2026-12-22): the phase is done.

Follow-ups found on the way: govax's volume dates come from the host's
clock, not the system's (ods2 stamps with time.Now); VMS's allocator
places a new file after the last allocation where govax's takes the
first fit (source.dsk's S2.TXT and V.TXT;3); the disk save set's buffer
count follows the process's quotas on VMS (govax: 8 at 32256-byte
blocks, VMS 7.1 now 10).

SET MAGTAPE's unconfirmed rules, for a second probe if wanted: where
/END_OF_FILE leaves the tape (govax: between the two tape marks it
writes; mag202 only showed the reel), and whether VMS writes the second
mark in SET MAGTAPE or in the driver at the next rewind; /SKIP=FILES
with no count (govax: no movement); /SKIP=RECORDS as a keyword; /LOG's
messages for /LOGSOFT and /MEDIA_FORMAT; NORETENSION without /LOG; the
order of the setting functions; 833 bits per inch; another job's drive
(DEVALLOC). govax's operation counts on a tape trail VMS's by 4 at
mag202's D01, with every count from there to U01 matching; the
difference comes from earlier and is masked in every tape oracle.

## Progress log

### 2026-12-22 (the phase starts)

- The author's hands-on check passed: SET MAGTAPE's /SKIP, /REWIND,
  and /UNLOAD on a foreign tape; DISMOUNT unloading a disk (MEDOFL
  until it is attached again) and /NOUNLOAD keeping it; an image save
  with /RECORD, an incremental save with /SINCE=BACKUP, and both
  restored to a blank disk.

- Subtask 20: SET MAGTAPE (`dclcmd/setmagtape.go`, `corevms/magtape.go`,
  CONSOLE.DCL's `set_magtape`, HELP SET MAGTAPE, USERS-GUIDE.md's "SET
  MAGTAPE"), written from mag202's capture, which the author ran on the
  simh VAX (13 cases, 13 passed). Each qualifier is a driver function
  issued through corevms's `Magtape`, which goes through the driver's
  own gate and functions (`tapedriver.go`), so a skip ends where a
  program's would, the density follows the TU81's rule, and each
  function counts one operation. What VMS showed: /LOG's DEVSET1
  (`/REWIND`, `/UNLOAD`, `/END_OF_TAPE`), DEVSET2 (`/SKIP_FILES = n`,
  `/SKIP_RECORDS = n` for BLOCK and RECORD alike, `/DENSITY = n`), and
  EOFSET, $STATUS the first message's, %X10000001 without /LOG; a
  failure NOTSET with the driver's status under it (ENDOFFILE for a
  block skip at a tape mark, ENDOFVOLUME for a file skip at the logical
  end); END_OF_TAPE to the logical end, succeeding; a backward file skip
  ending past the mark, which SET does with a block skip forward after
  the driver's reverse skip, unless it reached BOT (success there); a
  count a word (32768 ran back from BOT); /SKIP before /REWIND;
  /RETENSION alone CONFLICT, with /REWIND NORETENSION then the rewind,
  $STATUS NORETENSION's; /FAST_SKIP and /DENSITY=DEFAULT not in 7.1;
  the refusals NOSUCHDEV, CLI's IVDEVTYPE, DEVNOTMOUNT, CLI's DEVNOTFOR,
  in that order; /UNLOAD leaving the tape mounted, VOLINV after it, and
  DISMOUNT then silent. /END_OF_FILE wrote two tape marks (VMS's reel
  had three after the third file's record); govax writes two and backs
  over one, leaving the tape between them (unconfirmed). VMS took
  /SKIP=BLOCKS:1, and a keyword is matched only by its abbreviations, so
  the keywords are BLOCKS and RECORDS. DCL's ONEVAL for a list of valued
  keywords names the second keyword's value on (`\1)\`), now the
  grammar engine's rule (`dcl`'s `valuedListSegment`). The new
  `TestSetMagtape` and `TestSetMagtapeLabeled` (dclcmd) hold the rules
  without the probe.

- Subtask 18 (the author's decision: match VMS): a plain DISMOUNT, or
  `$DISMOU` without DMT$M_NOUNLOAD, of a removable disk takes its
  container out of the drive once the volume is dismounted
  (`dclcmd/mount.go`'s `unloadDisk`, from `volumeGone`, a marked
  volume's last close, and a foreign disk's dismount), as simh let go
  of the RX33's file; the drive is then on line and available, no
  volume, and INITIALIZE and MOUNT are MEDOFL until a container is
  attached again, as U01 showed. DISMOUNT/NOUNLOAD, or a mount made
  /NOUNLOAD (SET VOLUME/NOUNLOAD too), leaves it. A fixed disk stays:
  mnt191's Z01 mounted an RD53 again after a plain DISMOUNT. Which
  types are removable is `iodev.RemovableMedia`: the RX33 confirmed, the
  RD53 confirmed fixed, the rest DEC's catalog (RX01, RX02, RX04, RX50,
  TU58, RK06, RK07, RL01, RL02, RP04 to RP06, RM03, RM05, RA60;
  unconfirmed), and a foreign disk's unload is unconfirmed. U01 left
  `inc202Differ`; the oracle passes with every case. Tests that remount
  an RX33-size container after DISMOUNT (dclcmd's, multitest's
  override191 and assist191, standing in for VMS's RD53, and cmd/govax's
  `TestRun_attach`) now dismount /NOUNLOAD, as inc202 did; the new
  `TestDismountUnloads` holds the rule. USERS-GUIDE.md, HELP DISMOUNT,
  and HELP MOUNT say so, and the image restore examples remount with
  /NOUNLOAD.

- Subtask 20 added at the author's request: SET MAGTAPE. Its probe,
  `testdata/mag202` (README.md), is written and runs through at govax
  (every SET MAGTAPE IVKEYW there): SCRATCH mounted foreign with three
  files DRV198 writes, each SET MAGTAPE followed by a read of the next
  block, every qualifier, the refusals, a labeled tape, and /UNLOAD.
  `TestMAG202Oracle` runs it; it goes to the author's simh VAX next.

- Subtask 15: the documents. USERS-GUIDE.md's BACKUP section had each
  subtask's part already; now a save from [000000...] is described as
  VMS's (the MFD saved, four reserved files as headers, the READERR
  example for BADBLK.SYS gone), the incremental save names the MFD and
  the recorded backup date, and INITIALIZE's /USER_NAME default is "none
  with /OWNER_UIC". HELP BACKUP has the same rule for [000000...] and
  examples of an image save with /RECORD, an incremental save, the
  image and incremental restores, and a physical save; HELP INITIALIZE
  the owner name. DEVIATIONS.md's "BACKUP of a file it can't read" has
  its question resolved in place (VMS saves only the headers).
  testdata/inc202's README describes the oracle. PLAN.md's summary and
  CLAUDE.md's phase list wait for the phase's end (subtask 18).

- Subtask 14: multitest's `TestINC202Oracle` runs the whole probe at
  govax, a multiuser system dated as VMS's run was, and holds each case
  but S00 to VMS's capture, and the reels govax wrote (full.tap,
  phys.tap) to VMS's, their labels and tape marks byte for byte, each
  save set block by its records' shape. It passes, with U01 listed as
  differing (subtask 18, the author's decision) and the probe's failure
  there, the disk still mounted when DISK_UNLOAD comes, expected with it
  (`inc202Failing`). Masked as the system's, not govax's: the XQP's
  extent and FCP cache figures in SHOW DEVICE/FULL; a disk save set's
  buffer count (10 at 32256-byte blocks here, 8 in the probes before
  the simh VAX's rebuild: the process's quotas, as bck196's oracle
  masks it); the journal's file ID on the login disk; a full listing's
  dates and DUMP/HEADER's checksum, govax's volume dates being the
  host's clock (below); and one stretch of I01's listing that VMS's
  capture lost (the serial line dropped B.DIR's record format through
  B1.TXT's record attributes). What the oracle found, fixed:
  - INITIALIZE/HEADERS=60 left INDEXF.SYS 70/70 on VMS 7.1, govax's
    19/70: an index file with more than the default 16 initial headers
    now ends at its allocation (ods2 v0.1.46, tagged and pushed); with
    16 the end of file still follows the reserved files' headers, as
    err113's RD51 showed. The rule fitting both is unconfirmed.
  - DIRECTORY's file ID column is 22 wide on a disk (19 on a tape).
  - A file save of [000000...] saves [000000]000000.DIR;1 whatever the
    selection, as the walked subdirectories are (N01, N03:
    `rms.SaveFile.Walked`).
  - A file save keeps only the headers of INDEXF.SYS, BITMAP.SYS,
    BADBLK.SYS, and BADLOG.SYS, as an image save does (F01, N04,
    HEADCOPIED); a restore of such a file (`backup.HeaderOnlyFile`)
    makes it with its allocation and no data, saying nothing, as VMS's
    restore of FAST.BCK did. console's `TestBackupSaveUnreadableFile`
    became `TestBackupSaveReservedHeaders`: BADBLK.SYS isn't read now.
  - /RECORD's backup date is in the save set: each file's record holds
    the date the pass gives it (I01's full listing).
  - BACKUP/LIST/JOURNAL ends with %X10000001 (J01); a new journal's
    default extension is 1 block (`rms.SaveSetOptions.Extend`).
  - INITIALIZE with /OWNER_UIC and no /USER_NAME leaves the volume's
    owner name blank, as VMS 7.1's home block and image save showed
    (source.dsk; I01, I02, Q01's "Owner:"); unconfirmed for /SYSTEM and
    /GROUP, which keep the user's name, as the Dictionary's default.
  - An image restore gives back the blocks initialization gave
    SECURITY.SYS and allocates them when its saved copy comes, among the
    last files: VMS 7.1's restored volume had A.DIR straight after the
    index file and BIG.DAT at LBN 80 (R01; govax's was 86, SECURITY.SYS
    in the way).
  - An image save's files no directory holds start a block of their own
    (FULL.BCK's LOST.TXT: block 7 on VMS's reel, govax packed it in 6).
  Found and left: govax's volume dates come from the host's clock, not
  the system's (ods2 stamps with time.Now, and BACKUP's backup date
  follows it so the two compare); VMS's allocator put two files the
  change rounds made past the last allocation (source.dsk: S2.TXT at LBN
  158 and V.TXT;3 at 182, govax's first-fit 88 and 172), the rest of the
  source volume matching block for block; the target can't be compared
  until U01's unload is decided, since govax's INITIALIZE DUA3: GONE
  succeeds there.

- Subtask 13: Q01's qualifiers, held to its answers byte for byte
  (`TestBackupLaterQualifiers`). VMS 7.1 took /TRUNCATE, /ALIAS,
  /NOINCREMENTAL, /IGNORE=ACCESSIBILITY, /OWNER_UIC, /INCREMENTAL,
  /INITIALIZE, and /PHYSICAL on a listing, and refused /CONVERT,
  /HEADER_ONLY, and /INPUT_FILES (IVQUAL), /FILES_SELECTED=X.LIS
  (NOVALU: the name is 7.1's, without a value), and /VOLUME=1 (BADQUAL,
  %X10A380EC). govax now has each in the grammar:
  - /TRUNCATE (the output's, or after the verb) is carried out: a
    restored sequential file gets the blocks its data uses, rounded to
    the volume's cluster, its highest block its own allocation
    (`rms.RestoreOptions.Truncate`); a directory keeps its own, and an
    overlaid file isn't shrunk. A copy takes it through its restore.
  - /OWNER_UIC is the output's /BY_OWNER by its later name.
  - /ALIAS, /FILES_SELECTED, and /IGNORE=ACCESSIBILITY are accepted,
    changing nothing (unconfirmed what each does in 7.1).
  - /VOLUME is BADQUAL on a listing, as VMS's, and in any operation but
    an image one (unconfirmed); an image operation's is GOVAX-E-NOTYET,
    for want of disk volume sets (Decision 8).
  E01's combinations were held by subtasks 4 to 11's tests already; the
  oracle (subtask 14) replays them.

- Subtask 12: BACKUP/PHYSICAL (`dclcmd/backupphysical.go`), held to
  P01. The physical save set (`backup/physical.go`): after the summary,
  a physical volume record (type 5), attributes 58 to 65: sectors per
  track, tracks, cylinders, total blocks, the media ID (%X25658021, an
  RX33 of type DU, packed as DVI$_MEDIA_ID: the packing moved from
  corevms to `io/mediaid.go`), the serial number (0), the device name,
  and the label blank-padded to 12; then logical block records (type
  6), every block from LBN 0, as many in a record as its block has room
  for (14 in the first block, 15 after). Written again from what was
  read, PHYS.BCK is VMS's byte for byte, redundancy blocks too
  (`TestPhysicalWriterAsVMS`). The listing adds "Physical save of
  volume" and its four lines; /FULL is the same, as VMS's was.
  - The save reads the disk through `rms.PhysicalInput` (a volume
    mounted Files-11, read under the file system, as P01's DUA2: was;
    or a foreign disk) records' worth at a time (`Writer.AddDisk`), and
    says COPIED for the disk once the save set is written. The restore
    and copy write through `rms.PhysicalOutput` (a foreign disk), then
    name the foreign mount for the volume now on it (`Restored`), and
    say CREATED for the disk. The compare is silent, as VMS's;
    a difference is VERIFYERR "for block n of DUA3:" (unconfirmed).
  - VMS's refusals, their codes from P01's $STATUS: INCONQUALS for
    /RECORD and /IMAGE (and govax's for /DELETE, /INCREMENTAL,
    /JOURNAL, the manual's list), PHYFILSPE %X10A380BC, PHYSET
    %X10A38144 (a restore of a physical save set without /PHYSICAL,
    checked in `saveSetInputs`), NONPHYSET %X10A3814C.
  - Unconfirmed, govax's: PHYSAMEDEV (one drive both input and output)
    and PHYSIZE (an output of another size than the disk saved or
    copied, the manual's "same type of device"); an output mounted
    Files-11 MOUNTFOR, as an image restore's; an input mounted Files-11
    without LOG_IO or PHY_IO OPENIN with NOPRIV (`MayDoLogicalIO`, the
    manual's rule); a disk another job mounted foreign OPENIN or
    OPENOUT with DEVALLOC, whatever the privileges; a save set on the
    input disk itself isn't refused; /VERIFY on a physical restore or
    copy compares again after STARTVERIFY; a copy's /LOG is CREATED for
    the output; the volume record's device name is ":" alone, as VMS
    7.1 wrote it.
  - A gap found: simh's disk images end with a block of metadata
    ("simh", the simulator, the drive type RX33, its sizes), so
    source.dsk and target.dsk are 2401 blocks of an RX33's 2400. govax
    counted the footer as the disk's last block: a physical restore saw
    a disk of the wrong size, and an image restore's INITIALIZE gave
    BADBLK.SYS two blocks where VMS's gave none, the known difference
    of subtasks 9 to 11. `containerkind.HasSimhFooter` finds it and the
    attach leaves it out, so it is never written; the restores' volumes
    now match VMS's BADBLK.SYS too.

- Subtask 11: BACKUP's copy and its compare of files with files
  (`dclcmd/backupcopy.go`), held to C01 and C02 byte for byte, and
  C01's volume file by file. Neither specifier a save set is now a copy
  (`BackupCopy`), or with /COMPARE a compare (`BackupCompareFiles`);
  govax's NOSAVESET is gone.
  - **A copy is a save and a restore at once**, as VMS's messages show:
    NOBACKUP for NOBAK.TXT came before the CREDIR of the first file
    (C02's /RECORD copy) and before every CREATED (C01). So the input
    is saved into a save set in memory, saying only what a save says
    without /LOG, and restored from it with the command's /LOG
    (`restoreFrom` and `imageRestoreFrom`, split out of the restores);
    /RECORD's and /DELETE's passes come last, and NOFILES is the
    save's. A [dir...] output carries what the input's "..." matched
    (unconfirmed; C02 copied to [dir]).
  - **The image copy** saves the volume as an image save and restores
    it as an image restore onto the output mounted foreign: C01's
    CREATED list and its volume came out as VMS's (BADBLK.SYS the
    known difference; *resolved in subtask 12*: simh's footer). The output is checked before the input is read
    (`imageCopyOutput`): a copy's mounted Files-11 is MOUNTFOR
    (unconfirmed), not mounted PARSE with DNR (I03); a compare's
    mounted foreign is MOUNTF11, VMS's C01, naming the input's label.
  - **The compare of files** saves the input the same way and holds
    each file up against the output's (`compare`): COMPARED names the
    output's file, VERIFYERR its differing blocks (C02). It says no
    NOBACKUP (unconfirmed: "data not copied" is a copy's). The image
    compare of two disks is `imageCompareFrom`, silent on a match.
  - Tests: `TestBackupImageCopy`, `TestBackupFileCopy` (VMS's
    DUA1:[INC202] as DUA0:[INC202]); the operation table's copy and
    compare rows. backup.hlp (the formats, the Description, /IMAGE) and
    USERS-GUIDE.md's "Copies"; the limitations bullet now names only
    physical operations.

- Subtask 10: BACKUP/INCREMENTAL's restore (`rms/increstore.go`,
  `dclcmd/backupincrestore.go`), held to R03 (oldest first) and R02
  (newest first) byte for byte, and the volumes after them file by
  file: file IDs, sizes, owners, protections, revision and backup
  dates, and R02's files typed.
  - **The rule** (unconfirmed as VMS's method; it gives both orders'
    results): a saved directory is applied when its backup date, the
    time of its save, is at least the volume's directory's backup date.
    An applied directory takes the saved backup date, deletes the
    entries the saved list lacks (INCDELETE), a subdirectory's files
    first, named under the parent's path ("DUA3:[000000.C]C1.TXT;1"),
    and creates a saved subdirectory missing from the volume (CREDIR).
    A missing directory under a directory not applied was deleted
    later: it and its files are passed over silently (R02's [C] and
    C1). A file missing from its directory is created; one there is
    replaced if its backup date is older (INC1's NEW.TXT was left after
    INC2's). A replacement's header is made before the old file is
    deleted, so it takes a new file ID: R02's CHG.TXT (26,1), then
    REN.TXT (23,2), and R03's file IDs all came out as VMS's with
    ods2's lowest-free allocation. I first read R02's MFD as left at
    the image's backup date and built a subtree-date rule for it; the
    listing I had read was the source's, and R02's MFD has INC2's date
    like the rest.
  - **Unsettled**, logged: a missing file in a directory that wasn't
    applied is created here; VMS may decide it by the newer directory's
    list, which govax doesn't keep. A directory made new gets new
    creation and revision dates (R03's [C] was deleted before the
    listing). No NOFILES when nothing is done. DELETEERR and OPENOUT
    with their reasons for a file that can't be deleted or made, the
    restore going on. The restore needs INDEXF.SYS's write access, as
    an image save does, else OPENOUT over NOPRIV naming it; checked
    before the save set is read. A disk mounted foreign is MOUNTF11.
    /INCREMENTAL with /LIST is ignored.
  - **The checks** (`incrementalCommand`): an output that isn't a
    device alone, or an input that isn't a save set, is INCFILSPE
    (R04, E01); with /IMAGE, INCONQUALS (E01). /REWIND on the input is
    taken. INCDELETE is VMS 7.1's text and severity, govax's code
    (0x1FDC). The grammar gained `/INCREMENTAL`.
  - Tests: `TestBackupIncrementalOldestFirst`,
    `TestBackupIncrementalNewestFirst` (with a third, silent restore of
    INC1.BCK, R04), `TestBackupIncrementalRefusals`, over VMS's reel
    `vax/full.tap`. backup.hlp's /INCREMENTAL, and USERS-GUIDE.md's
    "Incremental restores" (its example run on govax); its stale
    limitations bullet now names only image copies, physical
    operations, and file copies.

- Subtask 9: the image restore and compare, and MOUNT/FOREIGN of a
  disk, which the restore's output needs and govax refused (Phase 193's
  deviation, resolved).
  - **The foreign mount** (`rms/foreigndisk.go`,
    `dclcmd/foreigndisk.go`): a table of its own beside the volumes'
    mounts, so nothing that expects an open Files-11 volume finds one
    without; `$MOUNT` takes FOREIGN for a disk with no label. The mount
    is named for the label given or the home block's, as VMS's "OTHER
    mounted on _SIMVAX$DUA3:" (R03); it's private, DEV$M_MNT and
    DEV$M_FOR, DEV$M_SWL when read-only; SHOW DEVICE shows it as a
    foreign tape (unconfirmed for a disk); its files are DNR
    (unconfirmed); DISMOUNT leaves the container unless
    MOUNT/CONTAINER put it in. A RAM disk is ILLOPT (govax's).
  - **The restore** (`rms/imagerestore.go`,
    `dclcmd/backupimagerestore.go`): the pack initialized, from the
    volume summary with /INITIALIZE (the default; the maximum files
    INITIALIZE's default, VMS's 400 for the saved 300, R01), else from
    its own home block (R03), the creation date, record protection,
    access count, and retention set afterwards; the index file grown
    for every file number the file ID records cover, its end of file
    after the last one's header (R03's 74/75, R01's 70/70), EXTINDEXF
    when it grew; each file made at its saved file ID and sequence
    (ods2 v0.1.45's `NewFileHeader.Fid` and `GrowIndexFileFor`), its
    data as saved, so the directories restored verbatim name their
    files; the four header-only reserved files keep the new volume's,
    with the saved owner, protection, and dates, and the other reserved
    files are overlaid. CREATED, in the save set's order, matches R01
    and R03 byte for byte; the volumes match VMS's INC202V listings but
    for BADBLK.SYS (govax's INITIALIZE gives it two blocks, VMS's none;
    *resolved in subtask 12*: the container's last block was simh's
    footer, counted as the disk's) and the extent positions (BIG.DAT at LBN 86, VMS's 80); ANALYZE
    gives VMS's two findings. /INITIALIZE is a command and an output
    qualifier. Unconfirmed: the /NOINITIALIZE pack's headers
    (INITIALIZE's default, not its old index file's); MOUNTFOR, its
    text and code (0x101B, beside MOUNTF11's confirmed 0x101A);
    NOTIMGSET (govax's); another job's foreign disk refused as one
    with nothing mounted.
  - **The compare**: each saved file against the file of its name on a
    volume mounted Files-11, silent on a match (R01), directory files
    too; header-only and lost files skipped (unconfirmed). Foreign is
    MOUNTF11, VMS's text and code from C01.
  - R04's selective restores from an image save set already matched.

- Subtask 19: SET FILE/REMOVE and SET FILE/ENTER (`rms/fileentry.go`,
  `dclcmd/setfileentry.go`), in SET FILE's file loop, so wildcards, the
  file selection, and /CONFIRM work as for the other changes. /REMOVE
  needs R and W on the directory, as the ACP's IO$_DELETE does; a
  reserved file's entry is refused. The ACP itself now clears a file's
  back link when the entry removed (IO$_DELETE without IO$M_DELETE) is
  in the directory it names, as VMS 7.1's left LOST.TXT, and an enter
  gives a file with no back link the directory it's entered in
  (unconfirmed). That changed TestLib58Oracle's ORPHAN.TXT, removed with
  IO$_DELETE: VMS's LIB$FID_TO_NAME named it "[]ORPHAN.TXT;1" with
  SS$_NORMAL, so a file with no back link is now "[]" and its header's
  name, no error (ACPFileSpec; librtl's TestFidToNameBrokenBacklink,
  which held govax's own earlier choice, the name alone with NOSUCHFILE,
  follows). govax's choices, unconfirmed: the /LOG messages
  (SET-I-REMOVED, SET-I-ENTERED) and the failures' (SET-E-REMERR,
  SET-E-ENTERERR, each over its condition), SET's own numbers 150 to
  153; an alias's omitted name and type are the file's, its device and
  directory the default's; DCL's CONFLICT for /REMOVE with /ENTER or
  with a change to the file. Held by `TestSetFileRemoveEnter` and
  `TestSetFileRemoveLost` (the file removed is an image save's lost
  file, back link (0,0,0)).

- Subtask 8: BACKUP/IMAGE's save, to a disk save set and to tape, with
  /RECORD (`dclcmd/backupimage.go`, `rms/image.go`). The save set's
  first block has the summary, the volume summary, and the file ID
  record, then the files. What VMS 7.1's FULL.BCK showed, held to by
  `TestImageRecordsAsVMS` (VMS's three records written again from what
  was read, byte for byte) and `TestBackupImageSave` (govax's image save
  of vax/source.dsk: E01's log line for line, its volume summary
  FULL.BCK's byte for byte, and each file's records laid out as VMS laid
  out the same file's, flags and attribute types and sizes):
  - The summary of an image save has two attributes more: 16, the
    volume set's name (twelve blanks for a volume of its own; the home
    block's structure name), and 17, the number of volumes (1).
  - The file ID record (type 7) is the headers' sequence numbers by file
    number: two bytes of 1, a word of 1, a word of 1, a word of the
    header count (61), then the words (`backup.FileIDTable`). That the
    first byte is the RVN and the word before the count the first file
    number, and how a table too big for a block is divided (govax: by
    the block's room, a multiple of 8), are unconfirmed; so is a deleted
    header's number (govax gives the one its slot keeps).
  - The master file directory's record has no DIR_STATUS, and its data
    record no directory flag (its file record has one); a lost file's
    record has no directory attributes (71, 72, 74) and version limit 0
    (`Attributes.Lost`, `Writer.AddFile`).
  - Total blocks is the storage control block's volume size (2400;
    the container holds 2401 blocks); attribute 67 is the index
    bitmap's LBN (10, confirmed against the home block).
  - The walk is a [000000...]*.*;* save's (govax's already gave VMS's
    order); the lost files follow, found in the index file (in use, a
    primary header, not marked for delete, not found by the walk).
  - I03 at govax: IMGFILSPE for an input or output naming more than a
    device; /SINCE and /EXCLUDE ignored; an image copy to a drive with
    nothing mounted is PARSE over DNR, "DUA3:[INC202].;", the input's
    label as the directory (`TestBackupImageRefusals`). Image copies
    themselves are subtask 11's.
  - govax's choices, unconfirmed: /IMAGE with /DELETE is INCONQUALS
    (the probe didn't ask; a save would otherwise delete the volume);
    the manual's privilege rule (write access to INDEXF.SYS, or the
    volume mounted /NOWRITE) is asked first, and a refusal is OPENIN
    naming INDEXF.SYS over NOPRIV (`TestBackupImagePrivilege`); an
    input list of more than one device is IMGFILSPE.
  - VMS's SET FILE/REMOVE clears the header's back link (source.dsk's
    LOST.TXT); govax has no SET FILE/REMOVE, which inc202's procedures
    use: subtask 19.
  - Found: govax has no foreign mount of a disk, which image restores
    and copies need for their output (subtasks 9 and 11).

- Subtask 7: image save sets read and listed. The volume summary record
  (type 2, after the summary in block 1) is an attribute list
  (`backup/volsummary.go`), its types read from VMS's FULL.BCK (disk
  and reel, the same 22 attributes) against vax/source.dsk's home
  block: 20 structure level, 21 label, 22 owner name, 23 format
  ("DECFILE11B  "), 25 owner UIC, 26 volume protection, 27 file
  protection, 28 record protection (0xFE00), 29 characteristics, 30
  creation date, 31 windows, 32 the directory pre-access limit (the
  listing's "Access count", INITIALIZE's /ACCESSED, 3), 33 extension,
  34 cluster size, 35 reserved files (10), 36 total blocks, 39 maximum
  files, 40 the index file's header blocks (61: INDEXF.SYS's 70 blocks
  less the 9 before them; /HEADERS=60 rounded to the cluster), 41 the
  serial number, 67 a longword of 10 (the index bitmap's LBN, likely;
  unconfirmed), 76 and 77 the retention times, 88 a word of 1 (the
  volume's number; unconfirmed). The listing's image section
  (`writeImageSummary`) is I01's and I02's; govax lists VMS's FULL.BCK
  byte for byte as VMS did (`TestBackupListImage`). The incrementals on
  the reel have no volume record. What the probe showed of an image
  save, for subtask 8: the files in plain alphabetical order, depth
  first (000000.DIR, A.DIR and [A], B.DIR and [B], then BACKUP.SYS to
  VOLSET.SYS, since "." sorts before letters), 000000.DIR not walked
  again, a lost file last as "[]LOST.TXT;1"; INDEXF.SYS, BITMAP.SYS,
  BADBLK.SYS, and BADLOG.SYS saved header only (HEADCOPIED, no NOBACKUP
  notice), the other reserved files whole; file IDs with RVN 1;
  /SINCE and /EXCLUDE on an image save ignored (I03: everything saved,
  status 1); a file specification IMGFILSPE (%X10A380C4).

- Subtask 6: /JOURNAL and BACKUP/LIST/JOURNAL. The journal's format,
  read from VMS's two (`vax/inc202.bjl`, `vax/backup.bjl`; no manual
  has it), is `backup/journal.go`: a stream of bytes in a file of
  fixed-length 512-byte records, its end of file byte mid-block; each
  save a session of records, a type byte and data, each record after a
  byte that is its length XORed with the record before's (so the list
  reads from either end), a length of 0 ending the session; the
  journal (02 01), the save set (the time and NAME.TYPE), the volume
  (the 12-byte label, zeros on disk, and its number), and the
  directory (0 and its name) each opened and closed by the same record,
  each file (NAME.TYPE;V and a longword, bit 0 header only) inside its
  directory. The writer makes VMS's two journals byte for byte
  (`TestJournalAsVMS`); the reader is fuzzed. A save appends its session
  to the journal's highest version in place (`rms.AppendBytes`: the last
  block rewritten, the end of file byte moved, the revision date and
  count advanced, as VMS's showed "(2)") or makes version 1; directory
  files aren't journaled; JOURNAL is /LOG's alone. The listing
  (`dclcmd/backupjournal.go`) is J01's: /SELECT and /EXCLUDE choose
  files, /SINCE and /BEFORE save sets by their time, a save set with no
  file left out; VMS's INC202.BJL lists at govax as VMS listed it, times
  and all (`TestBackupJournalFromVMS`). With an input, /LIST/JOURNAL
  lists the save set (E01). Three gaps closed on the way: the grammar's
  `/unless=QUALIFIER` on a parameter (BACKUP/LIST/JOURNAL needs no
  input, BACKUP alone still does); /SELECT, /EXCLUDE, /SINCE, and
  /BEFORE after BACKUP's verb, standing for the input's, as VMS took
  them on the listing; and SET FILE/[NO]BACKUP, the file's NOBACKUP
  mark, which govax lacked (its /BACKUP was a date kind, which the DCL
  Dictionary's SET FILE hasn't; inc202 and backup69 both set the mark).
  Unconfirmed: the byte before a directory's name; a file spanning two
  reels (recorded on the first); what a restore or compare does with
  /JOURNAL (ignored); the messages for a journal that can't be made,
  written, or read (OPENOUT, WRITEERR, READERR, govax's codes for
  JOURNAL and WRITEERR); a record over 255 bytes (cut).

- The author's run of inc202 on simh (the second, with the disks
  dismounted /NOUNLOAD): 23 cases, 23 passed; its output committed in
  `testdata/inc202/vax`. U01: after a plain DISMOUNT, SHOW DEVICE still
  said Online and F$GETDVI's AVL TRUE, but INITIALIZE and
  MOUNT/NOASSIST were each MEDOFL; at sim>, DETACH RQ3 found the unit
  not attached: simh let go of the disk's file at VMS's unload, as its
  TQ does a reel's.
- Subtask 17: DUMP/HEADER, /FILE_HEADER, and /[NO]FORMATTED
  (`dclcmd/dumpheader.go`), and /BLOCKS=COUNT:0 for no blocks. The
  layout is VMS 7.1's (V01, R01): each value in column 43, the offsets
  in words, the name the identification area's 86 columns blank-padded.
  "Highest block written" is the header's high-water mark less one:
  BIG.DAT's header on VMS's own source.dsk holds 61, and VMS showed 60.
  govax's dump of target.dsk's BIG.DAT matches R01's line for line but
  the time of the dump. Unconfirmed: the words for the other record
  types, attributes, characteristics, and journal flags; the ACL's place
  and form; an extension header (only the primary is shown); and
  /NOFORMATTED's form.

- Subtask 5: /FAST, from the first run's F01. VMS 7.1's /FAST save of
  the volume saved the same files in the same order as one without it
  (alphabetical in each directory, each subdirectory walked at its
  entry), its NOBACKUP note before the COPIED lines as in any save of
  a small volume; with /SINCE=BACKUP the same as N03; and a restore took
  /FAST silently. govax takes /FAST and changes nothing
  (`TestBackupFast`). With /IMAGE (E01) it is image save's, subtask 8.

- Subtask 3: the incremental save (`dclcmd/backupincremental.go`), from
  the first run's N01 to N04. /SINCE=BACKUP takes a file whose date
  (the revision date by default) is later than its own backup date, or
  that has none. VMS 7.1's rule for modified directories, the manual's
  /NOINCREMENTAL text: a directory file the search finds whose date
  passes /SINCE brings in everything under the directory, the dates of
  its files not tested (N04: [F]A1.TXT, just recorded, saved again,
  F.DIR and the MFD having no backup date). VMS didn't revise a
  directory file when entries were added (N01: A.DIR's revision date
  stayed put when NEW.TXT was made), nor does govax; RENAME and SET
  SECURITY revise a file on both. /RECORD now records directory files
  too (N02's DIRECTORY/DATE=BACKUP: A.DIR's backup date INC2's); govax
  had left them out. The walked directories are saved whatever their
  dates, as before (N03: 000000.DIR, A.DIR, SUB.DIR, B.DIR with nothing
  changed). Unconfirmed: the rule with /CREATED, /EXPIRED, or /BACKUP
  dates (govax applies it with /MODIFIED only), and /RECORD without
  SYSPRV, which the manual says it requires: inc202 ran as SYSTEM, and
  govax keeps its rule, write access to each file recorded. A later
  probe's batch job as TESTER can settle it. ods2's RENAME clears the
  backup date, as a revision; inc202 neither confirms nor contradicts
  it.

- Subtask 4: BACKUP/CONFIRM and /DELETE on a save
  (`dclcmd/backupdelete.go`), from the first run's D01, K01, and E01.
  /CONFIRM asks "spec, copy? (Y or N): " of each file the save would
  take, NOBACKUP files too, before reading it; only Y or YES takes it,
  and Q and ALL are no, as VMS 7.1 took them (Q didn't end the save,
  nor ALL take the rest). The questions all come before the COPIED
  lines, as the Writer reports files when their blocks are written.
  /DELETE's pass follows /VERIFY's: STARTDELETE (VMS's text, govax's
  code), then each file deleted silently, even with /LOG. DCL refuses
  /DELETE/RECORD (\DELETE\) and /RECORD or /DELETE with /COMPARE
  (\COMPARE\), by two DISALLOW clauses with /conflict, as VMS 7.1's
  %X00038258. In a restore /DELETE is taken and changes nothing.
  Unconfirmed: directory files and NOBACKUP files are not deleted;
  DELETEERR, govax's message for a file the pass can't delete; /CONFIRM
  with no terminal takes nothing.

- The author's first run of inc202 on simh stopped at P01: N04's plain
  DISMOUNT DUA3: unloaded the disk, simh's drive stayed offline, and
  P01's MOUNT/FOREIGN asked the operator. The script now dismounts every
  disk /NOUNLOAD, and a last case, U01, records the unload; subtask 18
  makes govax's DISMOUNT unload a disk too. The run's cases through E01
  were good, and are kept in the scratchpad to work from until the
  second run's capture comes.

- Subtask 16: INITIALIZE of a disk takes the DCL Dictionary's disk
  qualifiers (`dclcmd/initdisk.go`): /CLUSTER_SIZE, /DATA_CHECK,
  /DIRECTORIES, /ERASE, /EXTENSION, /FILE_PROTECTION, /GROUP, /HEADERS,
  /[NO]HIGHWATER, /INDEX, /MAXIMUM_FILES, /OWNER_UIC, /PROTECTION,
  /[NO]SHARE, /STRUCTURE, /SYSTEM, /USER_NAME, /WINDOWS; /ACCESSED,
  /VERIFIED, and a diskette's /DENSITY are taken and change nothing.
  Before, a disk's INITIALIZE ignored /OWNER_UIC, /PROTECTION, and
  /ERASE, which only a tape's used. rms's `InitializeAttachedWith` takes
  an `rms.DiskInit`; ods2 v0.1.44's `InitializeOptions` gained
  `VolumeCharacteristics` and `WindowSize` (tagged and pushed). /ERASE
  writes zeros over the drive and sets the volume's ERASE attribute.
  The home block's owner name is now the user's name unless /USER_NAME
  gives one, as the Dictionary says. *(Resolved in Phase 203: VMS 7.1
  leaves it blank unless /USER_NAME gives one, testdata/ms203's W04.)* /SYSTEM asks a system UIC, then
  the new rule `INITIALIZE/SYSTEM` (SYSPRV). /STRUCTURE=1 and
  /BADBLOCKS are refused with govax's new `%GOVAX-E-NOTYET, ... is not
  yet supported`. Unconfirmed, to be checked against inc202 where it
  reaches them: the statuses for a value out of range or a bad user
  name (govax: BADPARAM) and for /SYSTEM refused (INIT-F-NOPRIV);
  whether /GROUP's protection applies without /NOSHARE (govax: always);
  /SYSTEM's MFD, which the Dictionary says lets only system processes
  make top-level directories (govax leaves the MFD as INITIALIZE always
  makes it); /FILE_PROTECTION's all-access code, which ods2 takes as
  its default (FA00). Tests: `dclcmd/initdisk_test.go`; HELP INITIALIZE's
  new Qualifiers subtopic and USERS-GUIDE.md's table.

- Subtasks 1 and 2: the probe inc202 (`testdata/inc202`, its
  README.md), 22 cases. A small volume made on a blank RX33 in DUA2:
  (INC202M.COM: text files, an ACL, versions, a NOBACKUP file, a lost
  file, a version limit) is saved whole with /RECORD to a reel (FULL)
  and to a disk save set, changed twice (INC202C.COM: added, appended,
  deleted, renamed, a directory made and deleted, a protection
  changed), an incremental appended after each; then restored to
  another blank RX33 in DUA3: with /NOINITIALIZE and the incrementals
  oldest first (R03), and again initialized from the save set with the
  incrementals newest first (R01, R02), which the disk is left holding.
  Around them: /DELETE, /FAST, /JOURNAL and its listings, /CONFIRM,
  /PHYSICAL (reel PHYS), an image copy and compare, file copies and
  compares, the refusals, and Q01's later qualifiers. INC202V.COM shows
  a volume (SHOW DEVICE/FULL, file IDs, sizes, owners, protections,
  dates). The run brings back both disks, both reels, the disk image
  save set, and both journals.
- Probes have disks (Decision 2): a probe file's DISK line, a blank
  disk of BLOCKS n or a copy of a fixture, `<$DISK_name>` to a script,
  made and brought back with the reels (`termscript/probe.go`,
  `reels.go`); ATTACH DISK and DETACH DISK, govax's out-of-band load
  (`termscript/diskload.go`, `corevms.ScriptTerminal`, console's
  `hostReels`, dclcmd's `AttachDisk` and `DetachDisk`); DISK_LOAD and
  DISK_UNLOAD in the built-in simh, govax, and manual connections, and
  appended to the author's own simh connection (its old copy kept as
  `simh.connection.pre202`; RQ2 and RQ3 are free in its configuration).
  multitest's `TestDiskLoad` loads a blank disk at a whole govax,
  initializes and mounts it, and takes it out. SCRIPTING.md's "Disks".
- inc202 checked with both connections (5,325 statements with simh's)
  and run at govax from a scratch copy: every case runs to its end,
  three recovered (the questions BACKUP/IMAGE, /CONFIRM, and /PHYSICAL
  would ask, which govax doesn't have), the rest IVQUAL where govax
  lacks a qualifier. Two gaps outside BACKUP showed up, now subtasks 16
  and 17: INITIALIZE of a disk refuses /CLUSTER_SIZE (and the other
  volume parameters, which govax had only on INITIALIZE/CONTAINER), and
  DUMP has no /HEADER. govax names an RX33 by its size, as VMS does.
- Subtask 1: the survey (the manual's chapter 7, govax's BACKUP and
  ods2), ten decisions, four questions for the author, and fifteen
  subtasks.

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
