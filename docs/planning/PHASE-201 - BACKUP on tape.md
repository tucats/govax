# Phase 201 — BACKUP to and from tape

**Status:** started 2026-12-21. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). This doc's survey, decisions, and subtasks were written when the
phase started, from the System Management Utilities manual's BACKUP
chapter, tp197's `saveset.tap` and capture, and the code Phases 196 to
200 left.

## Goal

BACKUP's save sets on tape as VMS 7.1's BACKUP writes them: its labels,
blocks, and XOR groups; the tape qualifiers doing what they say; its
label checks and its questions at the terminal or the operator's;
restore, list, and compare from tape; save sets that span reels (the
author's item 6).

## Survey

### What the manual says (*System Management Utilities* A–L, chapter 7)

- **BACKUP mounts a tape itself**, foreign ("BACKUP mounts magnetic
  tapes automatically as foreign devices", /PHYSICAL), and does its own
  label processing. An output specifier on a tape is always a save set
  (/SAVE_SET isn't needed); so is an input one.
- **Block size**: 2048 to 65,535 bytes, "BACKUP may adjust this value
  according to the constraints of the BACKUP format" (the example:
  10,000 becomes 10,240, "the next multiple of 512"); 8192 by default on
  tape, 32,256 on disk. /BLOCK_SIZE overrides MOUNT/BLOCK_SIZE.
- **The volume label.** /LABEL gives one to six characters, or a list
  of them (longer ones truncated). Without it BACKUP takes the first six
  characters of the save set's name. A continuation volume with no
  label of its own takes the first four characters of the previous
  volume's label and the volume's number (AAAABB, AAAA02, AAAA03), or of
  the last label in the list.
- **The match rule.** The volume's label is padded to six with blanks;
  its first four characters must equal the label's, or end with
  underscores, the label then matching what comes before them (ABN_
  matches ABN, not ABNE); a fifth or sixth character that is a digit
  isn't compared; otherwise the fifth and sixth must match. Any label
  of a list may match.
- **/REWIND on output** rewinds and initializes: a tape with no volume
  label gets the label; one whose label matches, and is expired, is
  initialized with the same label, writing /TAPE_EXPIRATION, /PROTECTION,
  and /BY_OWNER to the volume header (by default: expiring today, no
  protection, the process's UIC). **/NOREWIND**, the default, checks the
  label and writes the save set after the last on the tape, the logical
  end of tape; a tape whose last save set continues on another volume
  can't be appended to. Continuation volumes are initialized, after
  the same checks. "Always specify /REWIND when the output tape has a
  non-ANSI or non-ISO label or when the output tape has never been
  initialized."
- **The questions.** A label that doesn't match: `%BACKUP-W-MOUNTERR,
  volume 'number' on 'device' was not mounted because its label does
  not match the one requested`, then `Specify option (QUIT, NEW tape or
  OVERWRITE tape)` and the prompt `BACKUP>`; an unexpired tape, the same
  with `its expiration date is in the future`. QUIT aborts and unloads
  (`%BACKUP-F-ABORT, operator requested abort on fatal error`); NEW
  unloads and asks for another (`%BACKUP-I-READYWRITE, mount volume
  'volume-number' on _'device-name': for writing`, `Enter "YES" when
  ready:`); OVERWRITE ignores the mismatch or the date and goes on
  (initializing with /REWIND). They go to the terminal with /NOASSIST,
  else to operators enabled for TAPES and CENTRAL; with no operator, the
  user is told. /NOASSIST has no effect in a batch job. An operator's
  reply is written to SYS$OUTPUT, and "if a volume is placed in the
  requested drive, no additional operator response is necessary."
- **/IGNORE=LABEL_PROCESSING** writes without checking the label or the
  expiration date. **/EXACT_ORDER** takes the labels in the order given,
  keeps a tape's own label when no /LABEL is given, refuses a volume
  already used (`Specify option (QUIT or NEW tape)`), asks for a label
  when the list runs out (`Specify EXACT_ORDER label (up to 6
  characters)`), offers `USE loaded tape` (`%BACKUP-W-EXLABEER`), and
  can't go with /IGNORE=LABEL_PROCESSING or a label of more than six
  (`%BACKUP-F-INVQUAVAL`).
- **/DENSITY** needs /REWIND (it initializes); **/RELEASE_TAPE**
  dismounts and unloads after the save (before /RECORD's or /DELETE's
  work); **/REWIND on input** rewinds before looking for the save set,
  /NOREWIND (the default) looks from the tape's position on. A list of
  devices (`MSA0:TEST.SAV,MSA1:`) alternates drives for a multivolume
  set, the save set's name with the first only.
- **Continuation**: at the end of a reel, `%BACKUP-I-RESUME, resuming
  operation on volume 2` and READYWRITE; a listing or restore asks for
  each volume in turn.

### What VMS's reel shows (tp197's `saveset.tap`, B01 and B02)

```text
VOL1SAVE01 ...3                        (INITIALIZE's; B01's MOUNT/FOREIGN)
HDR1TP197.BCK        SAVE0100010001000100026354026354 000000DECVMSBACKUP
HDR2F0819208192                     M             00
tape mark
3 blocks of 8192 (two data blocks, then their XOR block: a group of 2)
tape mark
EOF1TP197.BCK        SAVE0100010001000100026354026354 000003DECVMSBACKUP
EOF2F0819208192                     M             00
tape mark
HDR1TP197B.BCK       SAVE0100010002000100026354026354 000000DECVMSBACKUP
HDR2 ... tape mark, 2 blocks (a data block and its XOR block), tape mark
EOF1 ... 000002 ..., EOF2, tape mark, tape mark
```

- The save set is an ANSI file: its name in HDR1's file identifier, the
  volume's label as the file set, section 1, the file's sequence number
  (1, 2), generation 1, the creation and expiration dates the day of
  the save ("026354", so expiring today, as the manual says), the block
  count in EOF1, system code `DECVMSBACKUP`. HDR2: record format F, the
  block and record lengths the block size, form control `M`, buffer
  offset 00. No HDR3 or HDR4.
- Each record is one save set block, as on disk; the last block is the
  last group's XOR block. Two tape marks after the last EOF2 end the
  volume's data, as RMS's files end it (Phase 199).

### What govax has (Phases 69, 139, 196, 197 to 200)

- `internal/backup` writes and reads save set blocks over an
  `io.Writer` and an `io.ReaderAt`; the reader repairs a damaged block
  from its XOR group and checks CRCs; the writer makes groups and XOR
  blocks. A disk save set is a file of fixed records of the block size.
- `dclcmd`'s BACKUP saves, restores, lists, compares, and verifies disk
  save sets through rms (`CreateSaveSet`, `OpenSaveSet`), and accepts the
  tape qualifiers on a disk save set as VMS does (bck196's F07, F08:
  /RELEASE_TAPE is BADQUAL, the others change nothing). A save set on a
  tape drive is refused: `%BACKUP-F-NOSAVESET` (the device isn't a
  file device, so the name isn't taken as a save set).
- The tape unit (`rms.TapeUnit`: read, write, tape marks, skips, rewind,
  unload, EOT), the label codec (`ansilabel`: VOL1, HDR1 to HDR4, EOF,
  EOV), MOUNT/FOREIGN, and Phase 200's operator requests for a tape
  volume through OPCOM (`corevms/tapevolume.go`), with REPLY's
  /INITIALIZE_TAPE and /BLANK_TAPE.

### What the manual and tp197 leave to the probe

The VOL1 that BACKUP writes on /REWIND (owner and accessibility
fields); whether BACKUP leaves the tape mounted after a save (W01, W08);
its exact messages, prompts, and $STATUS values; what it does with a
blank reel and with one that isn't ANSI, with and without /REWIND; the
block size's rounding and limits on tape; EOV labels and the
continuation volume's labels and checks; what a listing does with no
save set named, a wildcard, or a save set not on the tape; how a
damaged block is reported and repaired; how an OPCOM request is
satisfied when the reel is loaded. bck201 asks each.

## Decisions

1. **rms owns BACKUP's tape I/O** (Phase 197, Decision 7): a new
   `rms/tapesaveset.go` mounts the drive foreign for the command (when
   it isn't mounted), checks and writes labels with `ansilabel`, finds a
   save set by name, and gives dclcmd an `io.Writer` of blocks (each a
   tape record) and a reader of a save set's blocks, as
   `CreateSaveSet`/`OpenSaveSet` do for a disk. dclcmd chooses by the
   save set's device: a tape drive is always a save set.
2. **The blocks are `internal/backup`'s, unchanged.** A save set read
   from tape is gathered into memory and handed to `backup.Read`, as a
   disk save set is, so the XOR repair and CRC checks are the same code.
3. **BACKUP's questions** are asked where VMS asks them: at the
   terminal with /NOASSIST (and its answers read there, QUIT, NEW,
   OVERWRITE, YES), else through OPCOM to TAPES and CENTRAL operators,
   with Phase 200's request machinery; in a batch job always OPCOM. A
   request is satisfied when the reel is loaded or the operator
   replies. Where no one can answer (no operator, no terminal), the
   command fails as VMS's does (from the probe).
   *(As carried out: the request goes to the TAPES operators alone, as
   Phase 200's do; with none enabled, an interactive BACKUP asks at the
   terminal and a batch job's quits (ABORT). The probe had an operator
   for every request, so both are unconfirmed. A request ends when the
   operator replies; a reel loaded meanwhile doesn't answer it.)*
4. **The label rules are the manual's**, carried out in one place (the
   match, the default from the save set's name, the continuation's
   label, the expiration check), unit tested from the manual's table.
5. **The XOR fixture is damaged, not flagged.** simh stops when VMS
   reads a record with the error flag (`testdata/simh`'s tqflag), so
   bck201's damaged reel has a changed byte, which BACKUP's CRC finds.
   govax also repairs a block read with the error flag (a data error),
   which can't be held to VMS: unconfirmed.
   *(The fourth run showed the fixture tests nothing: tp197's save set
   was written without block CRCs, so neither VMS nor govax notices the
   changed byte, and R03's DIFFERENCES of a file of undefined record
   format compared no records. A fixture from a save set written /CRC
   would test the repair; a follow-up.)*
6. **CHECKSUM** is not this phase's: VMS 7.1 has the command but the
   7.3-1 DCL Dictionary doesn't document it, so its algorithm would need
   a probe of its own. Found while writing bck201; a candidate phase
   (PLAN.md's "CHECKSUM", with VSI's DCL Dictionary as its reference,
   the author agreeing 2026-12-21). The tape's own checks against bit
   rot, the block CRCs and XOR blocks, are this phase's (Decision 5).

## Subtasks

1. The survey, decisions, and the probe bck201, run at govax for its
   flow and ready for the author's run on simh. (done 2026-12-21)
2. A save to tape: `rms/tapesaveset.go`, BACKUP mounting the tape and
   writing its labels (HDR1, HDR2, EOF1, EOF2, the tape marks), the save
   set after the last (/NOREWIND) or at the start (/REWIND, with VOL1),
   held first to tp197's B01 and B02. (done 2026-12-21)
3. The label checks and BACKUP's questions: the match rule, the default
   label, expiration, QUIT, NEW, OVERWRITE, a blank or non-ANSI reel,
   /IGNORE=LABEL_PROCESSING, /EXACT_ORDER, /NOASSIST and OPCOM.
   (done 2026-12-21)
4. The tape qualifiers: /LABEL lists, /TAPE_EXPIRATION, /PROTECTION and
   /BY_OWNER in VOL1, /DENSITY, /BLOCK_SIZE's rounding and limits on
   tape, /RELEASE_TAPE. (done 2026-12-21; /LABEL's later labels are the
   continuation volumes', subtask 6)
5. Restore, /LIST, and /COMPARE from tape: a save set found by name,
   the drive alone and wildcards, /REWIND and /NOREWIND on input,
   /SELECT; the damaged block repaired. (done 2026-12-21; the damaged
   block went unnoticed, the save set having no CRCs: see the log)
6. Multivolume save sets: EOT, EOV labels, RESUME and READYWRITE, the
   continuation's label and checks, the reel change at the terminal and
   through OPCOM, a set read across volumes. (done 2026-12-21)
7. `TestBCK201Oracle`: the probe run at govax, its captures and reels
   held to VMS's with masks. (done 2026-12-21; W08 differs, VMS's
   BACKUP having failed with an ACCVIO)
8. The documents: USERS-GUIDE.md's BACKUP section, HELP BACKUP,
   VAX-VMS-INTERNALS.md's tape section, PLAN.md, CLAUDE.md.
   (done 2026-12-21)

## Probe

`testdata/bck201` (its README has the cases and reels), run on the
author's simh VAX by `govax probe --connection simh testdata/bck201`.
Its cases: S00; W01 to W10, writing (blank, appended, default label,
NEW, expiration, protection and density, block sizes, non-ANSI,
user-mounted, /RELEASE_TAPE, /EXACT_ORDER); R01 to R03, reading
(listings, restore and compare, the damaged block); M01 to M04, a save
set across two reels, at the terminal and in a batch job through
OPCOM. Its captures and reels are committed in `testdata/bck201/vax`,
and its oracle compares both (Phase 197, Decision 11).

## Where things stand

Done 2026-12-21. BACKUP saves to tape, mounting it foreign, with
/REWIND or after the last save set; asks about a reel that won't do,
at the terminal with /NOASSIST, else through the TAPES operators;
carries out the tape qualifiers; lists, restores, and compares save
sets on tape; and runs a save set from reel to reel, written and read,
the next reel asked for at the terminal or through OPCOM. The probe
bck201 (four runs on the author's simh, the fourth passing all 18
cases) holds govax by multitest's `TestBCK201Oracle`, every case but
W08 (VMS's BACKUP failed with an ACCVIO there) and every reel. HELP
BACKUP, USERS-GUIDE.md's BACKUP section, and VAX-VMS-INTERNALS.md's
section 8.9 describe it. The author's hands-on check passed
2026-12-22.

Follow-ups:

- VMS splits a file's data records where its extents meet (MV.BCK's
  block 68, at BIG1.DAT's VBN 922), which a save from govax's volumes
  doesn't.
- A /CRC save set fixture, to test the repair of a damaged block
  (Decision 5).
- In a single-user system the next reel can't be loaded while BACKUP
  waits at its prompt, nothing else running, but by a script's ATTACH
  REEL.
- Unconfirmed rules, each a probe case: the buffer size of BACKUP's
  own mount for a read; the density after an appended save; /LABEL on
  the input; the loose label match past the first volume.

## Progress log

### 2026-12-21 (the phase starts)

- The author's hands-on check (2026-12-22): a save to a blank reel
  and OVERWRITE, SHOW DEVICE after it, the listing and restore, QUIT,
  a save set across two reels at the terminal and through a TAPES
  operator, and HELP BACKUP's Tapes topic, passed.
- Subtask 8: the documents. HELP BACKUP (a "Tapes" subtopic under
  Description, and each tape qualifier as it now works, /RELEASE_TAPE
  no longer refused for a save to tape; two examples), USERS-GUIDE.md's
  BACKUP section (a **Tapes** passage: naming, the label check and its
  questions, a save set across reels with a transcript from
  `TestBackupAcrossReels`, reading), VAX-VMS-INTERNALS.md's 8.9 (BACKUP
  on a tape: its own labels and blocks, the carried block, the reel
  check), PLAN.md's summary, and CLAUDE.md. The phase is done.

- Subtask 7: `TestBCK201Oracle` (multitest), the whole probe run at
  govax in some 15 seconds, every case but S00 compared with VMS's
  capture after masks, and every reel, up to its end of data, labels
  and tape marks byte for byte and each save set block by its shape.
  What the first runs found, and fixed:
  - **The drive after BACKUP.** BACKUP moves the tape through rms, not
    the driver, so SHOW DEVICE and `$GETDVI` showed the drive as the
    mount had left it (BOT, the mount's buffer size). BACKUP now brings
    the drive's record up to date when it ends, as MOUNT does. VMS's
    record settled what it should show: BACKUP's own mount makes the
    buffer size the save set's block size (8192 after W01, mounted or
    unloaded; a MOUNT/FOREIGN the user made keeps its 512, W08); the
    density is PE 1600 after a BACKUP that wrote nothing (QUIT, a
    refused OVERWRITE: BACKUP senses the drive after reading the
    labels) and GCR 6250 after one that wrote (it sets the drive once
    it knows where the save set goes, rms's `saveSetPlace`); the drive
    reports neither BOT after BACKUP has read the labels nor EOF after
    a save.
  - **A foreign volume's owner.** SHOW DEVICE gave /BY_OWNER's UIC to
    a labeled volume only; VMS showed [200,201] for BACKUP's foreign
    mount too (W05), as `$GETDVI`'s OWNUIC already did.
  - **NEW and OVERWRITE's mount.** The reel loaded after NEW keeps the
    first mount's logical name (VMS's LOGVOLNAM stayed TAPE$WEEKLY with
    MONTHL mounted, W03), where a save set's next volume gets its own
    (TAPE$MV0002, M01); after OVERWRITE writes a new label, the mount
    and the drive take it (VOLNAM OTHER).
  - **The drive alone.** `BACKUP/LIST MUA1:/REWIND` lists the first save
    set the search finds, not every one (R01); a wildcard lists every
    one. Subtask 5 had read it otherwise, and HELP and the guide said so.
  - **The script at govax.** A govax SYNC waits for a read of the
    terminal: AFTERNEW now waits for quiet at govax (BACKUP waiting for
    a reel after NEW reads nothing), and M04 types its SUBMIT without
    waiting for DCL's prompt, since at govax the job's first request to
    the operator came before it and SYNC passed over it. Each is under
    `IF TARGET GOVAX`.
  - **Masks.** rms200b's, then: the version of VMS in a listing (V7.1
    against govax's V7.3) and the CPU ID that govax leaves out; the
    listed files' creation times (when each system's disk got them);
    simh's console where it echoed CONTINUE twice; the line end after
    NEW, which went with simh's console; and the prompt that ends a
    case, which VMS's capture gave the step after M04.
  - **W08** is listed in `bck201Differ`: VMS's BACKUP failed with an
    ACCVIO on the tape that the user had mounted labeled, having moved
    it, where govax refuses the tape with DEVMOUNT and leaves it at
    BOT. VMS's reel kept 352 stale bytes past its end of data from that
    BACKUP, which the reel comparison now leaves out.
  - multitest's `GOVAX_LIVE_CAPTURE=FILE` writes a script's capture as
    it goes, which found M04's stall (the oracle's own capture comes
    only at the end).

- Subtask 6: save sets across reels, held to VMS's M01 to M04: their
  reels by backup's `TestVolumesAcrossReels` (MV.BCK read across
  mv1.tap and mv2.tap and written again, every block VMS's but the
  extent split below) and rms's `TestTapeSaveSetAcrossReels` (both
  reels again byte for byte), their transcripts by dclcmd's
  `TestBackupAcrossReels` (the save, both listings, the restore, and
  the compare at the terminal) and multitest's
  `TestBackupAssistVolumes201` (the switch through OPCOM).
  - **Where a volume ends.** The reels were a million bytes; block 122
    was the first write past that (the end-of-tape marker), and VMS
    wrote one more, block 123, a redundancy block ending its short
    group early: the XOR of block 122 and of the block BACKUP had made
    after it, which it then wrote on volume 2 as block 125, its header
    given volume 2 and its new number. Volume 2 begins with block 124,
    the summary record alone, the volume's number in its header and no
    file named there, which begins a new group (124 to 133, XOR 134).
    Its short last group, 201 to 206, has no redundancy block, in both
    VMS's save sets across reels (MV.BCK and AS.BCK), where every
    single-volume save set's does: `backup.Writer`'s `carry` and
    `Close` do the same (why, unconfirmed). Blocks now go out as
    they're made, only the COPIED reports waiting for the buffers, and
    every report is made as a volume ends: BIG1.DAT's COPIED came
    before RESUME.
  - **The labels.** Volume 1 ends `TM EOV1 EOV2 TM TM`, its block count
    the volume's; volume 2's HDR1 is section 2 of the same file set
    (MV0001), sequence 1, and its EOF1 counts its own 83 blocks
    (`rms.TapeSaveSetWriter`, `BeginTapeSaveSet`, `EndVolume`,
    `BeginVolume`; `WriteTapeSaveSet` is over it).
  - **The switch at the terminal** (M01): RESUME, `%MOUNT-F-VOLINV,
    volume is not software enabled` for the drive BACKUP had just
    unloaded, READYWRITE, `Enter "YES" when ready: `; after YES,
    MOUNTED MV0002, MOUNTERR for volume 2 and its question, and after
    OVERWRITE, LBLOVRWRITE, a blank line, `%BACKUP-W-DENSITY,
    MUA1:[]MV.BCK; does not support specified density - default used`,
    and MOUNTED again; $STATUS DENSITY's, %X10A38280. govax gives
    DENSITY for any volume after the first (the probe gave no
    /DENSITY; why VMS warned, unconfirmed). Any answer at the prompt
    tries the mount again; Ctrl/Z is ABORT (unconfirmed, both).
  - **Through OPCOM** (M04): `%MOUNT-I-OPRQST, Please mount volume
    AS0002 in device _SIMVAX$MUA1:` with `BACKUP requests: Saveset
    AS.BCK, Volume number 02, write ENABLED`, the same two lines to the
    operators; when the reel was loaded, MOUNTED, then RQSTDON, and the
    operators told "Request 2 was satisfied."; then volume 2's question
    through them as volume 1's. A read's request says "write DISABLED"
    (unconfirmed: the probe's read in the batch job began at volume 2).
  - **The next label** is /LABEL's next, else the last label's first
    four characters and the volume's number (MV0001, MV0002), the
    manual's rule. The manual's match rule is carried out too
    (`backupLabelMatches`: MARK12 for MARK, MAR_ for MAR, the digits of
    the fifth and sixth not compared), and any label of a /LABEL list
    takes the first volume; no case of the probe tells either from an
    exact match (unconfirmed for 7.1).
  - **Reading across reels** (M02, M03): a section ending at EOV labels
    goes on. What the reel held is used first, a listing's files (BIG2's
    line too, its attributes on volume 1) and the files a restore or a
    compare has whole (BIG1.DAT's CREATED before RESUME); then RESUME,
    VOLINV, READYREAD, the prompt, MOUNTED as the reel's own label, and
    a listing shows a blank line and the volume's summary, `Save set:
    MV.BCK, volume 2`. A reel that doesn't begin with the save set's
    next section is unloaded and asked for again (unconfirmed). Each
    volume's damaged blocks are rebuilt from its own groups
    (`backup.ReadVolumes`).
  - **A later volume alone** (M02, M04's job): `%BACKUP-W-NOT1STVOL,
    MUA1:[000000]MV.BCK; is not the start of a save set`, a blank line,
    the summary of volume 2, no files, and no Total line; $STATUS
    %X10A383F8. A listing of no files leaves out its Total line.
  - **The buffer count** a save set on tape records is VMS's: 39 for
    8192-byte blocks, 31 for 10240, 149 for 2048, 5 for 65024 (every
    reel of tp197 and bck201), where govax wrote the disk's rule, 32 for
    8192. `backup.TapeBuffersFor` is 327,680 bytes over the block size
    and 144, a rule fitted to the four (any overhead from 137 to 151
    fits).
  - **The extent split.** MV.BCK's block 68 holds BIG1.DAT's VBNs 915
    to 929 in two records, split at 922, where VMS's other blocks hold
    one: presumably where the file's extents met on the simh disk. A
    save set doesn't record extents, and govax's save writes one
    record; a follow-up.
  - Two leftovers of Phase 200 that golangci-lint found in
    `tapevolume.go` are gone: `onTapeVolume`, no longer called, and an
    unused wait result.

- Subtask 5: listings, restores, and compares of save sets on tape
  (`backuptape.go`'s `saveSetInputs` and `tapeInputs` over
  `rms.ReadTapeSaveSets`), held to R01, R02, and the first run's blank
  reel by dclcmd's `TestBackupFromTape`, and to tp197's reel by rms's
  `TestReadTapeSaveSets`.
  - An input on a tape drive is a save set, /SAVE_SET or not. BACKUP
    mounts the tape foreign as the reel's own label (`MOUNTED BCK001`,
    `MOUNTED  mounted` for a blank reel), unless it is mounted, and
    leaves it mounted; a listing's heading goes out before the MOUNTED.
  - /REWIND searches from the volume's first file, no /REWIND from
    where the tape is, forward only: R01's A1.BCK after A2.BCK's
    listing was `%BACKUP-F-OPENIN, error opening MUA1:[000000]A1.BCK; as
    input`, `-SYSTEM-W-NOSUCHFILE, no such file`, %X10A3800C, as
    NOSUCH.BCK was. The tape is left past the save set read.
  - The drive alone or a wildcard lists every save set that matches,
    each listing ending with its blank line; a name lists the first by
    it. A restore or a compare takes the first that matches (for a
    wildcard unconfirmed). The input's /LABEL isn't checked
    (unconfirmed).
  - A blank reel is LABELERR and NOTANSI, a blank name shown as ".",
    "MUA1:[000000].;" (the first run).
  - R03's damaged block: VMS said nothing, listing or restoring, /NOCRC
    or not. The save set (tp197's) has no block CRCs, its headers' CRC
    field 0, so nothing could notice the changed byte, which govax reads
    into TP197B.BIN's data; R03's DIFFERENCES found no difference only
    because the file's record format is undefined. govax says nothing
    either. Decision 5's note has the follow-up.

- Subtask 4: the tape qualifiers on a save to tape (`backuptape.go`'s
  `tapeOptions`), held to W04 to W06 and W09 by dclcmd's
  `TestBackupTapeOptions`.
  - /BLOCK_SIZE: a value outside 2048 to 65535 is VMS's INVQUAVAL,
    "value '2047' invalid for /BLOCK_SIZE qualifier", %X10A38064, for
    disk and tape alike (govax's own BLOCKSIZE message is gone); on
    tape the size is rounded up to a whole number of 512-byte blocks,
    at most 65024 (10000 gave 10240, 65535 gave 65024).
  - /TAPE_EXPIRATION is HDR1's and EOF1's expiration date
    (`rms.TapeSaveSetWrite.Expires`). Run 2's $STATUS of %X00030001
    after that save wasn't repeated in run 4 (%X10000001), so it was
    chance and govax gives the usual status. A value DCL's time can't
    read is INVQUAVAL (unconfirmed).
  - /PROTECTION on a volume begun anew writes VOL1's protected form
    (accessibility "1", DECFILE11A, standard 4) and a VOL2 with the
    owner (/BY_OWNER's UIC, else the process's) and protection, the
    system and owner always read and write, as INITIALIZE/PROTECTION
    does; the save set's HDR1 keeps a blank accessibility (W05's
    prot.tap). The mount's VPROT stays the device's, as VMS's did.
  - /BY_OWNER with a UIC is the volume's owner while BACKUP's mount
    stands: OWNUIC [200,201]. A foreign mount now keeps /OWNER_UIC
    (MNT$_OWNER) as its volume owner (`mountTape`), and DVI reports a
    tape's volume owner foreign or labeled (`deviceOwner`).
  - /DENSITY is DEFAULT, 800, 1600, or 6250, else INVQUAVAL
    (unconfirmed), and changes nothing more: VMS took /DENSITY=1600 on
    an appended save set without a word, and simh's TU81 reports 6250
    after any write at BOT.
  - /RELEASE_TAPE dismounts the tape and unloads the reel after the
    save, the drive deallocated (W09: MNT and ALL FALSE, simh's DETACH
    found the unit empty). VMS's SHOW DEVICE still said "is online" and
    "no-unload on dismount" there, its state not yet caught up: for the
    oracle (subtask 7). Any other operation, or a disk save set, is
    BADQUAL still (a restore or listing from tape unconfirmed).

- The fourth run of bck201 at the simh VAX passed all 18 cases; its
  capture and reels are committed in `testdata/bck201/vax` (kept also
  in the exchange's `bck201-run4`), the record the oracle (subtask 7)
  holds govax to. What it adds:
  - W03: OVERWRITE without /REWIND doesn't begin the reel anew. On the
    non-ANSI reel loaded after NEW, MONTHLY.BCK's OVERWRITE was
    followed by `%BACKUP-F-LABELERR, error in tape label processing on
    MUA1:[000000]MONTHLY.BCK;` and `-BACKUP-F-NOTANSI, tape is not
    valid ANSI format`, $STATUS %X10A3810C, with no LBLOVRWRITE: the
    answer lets BACKUP go on past the label, appending, and the append
    found no ANSI volume. That append's search is what halted simh on
    an empty reel in the first and third runs. The drive stayed
    mounted foreign, MONTHL, density 1600.
  - W03's OTHER.BCK/REWIND: LBLOVRWRITE pads the new label to six
    characters, "new label is OTHER  " (the label's space, then the
    message's).
  - M02: a listing from volume 2 alone (MOUNTED MV0002, NOT1STVOL,
    "Save set: MV.BCK, volume 2", no files, $STATUS %X10A383F8), and
    from volume 1 across both: the files, then RESUME, `%MOUNT-F-VOLINV,
    volume is not software enabled`, `%BACKUP-I-READYREAD, mount volume
    2 on _SIMVAX$MUA1: for reading`, `Enter "YES" when ready: `, then
    MOUNTED MV0002 and volume 2's summary. Subtask 6's.
  - govax follows W03 now (`settleReel`): OVERWRITE without /REWIND
    appends, a reel that isn't ANSI failing with LABELERR and NOTANSI
    (`notANSI`; the writer's own refusal, `rms.ErrTapeNotANSI`, gives
    the same) before any file is read, the tape left mounted;
    LBLOVRWRITE pads the old label to 12 characters and the new to 6.
    On a labeled reel of another label, OVERWRITE without /REWIND
    appends to that volume (unconfirmed).

- Subtask 3, second part: /ASSIST, the default, puts BACKUP's question
  to the operators (`backuptape.go`'s `askOperators`), held to M04's
  record by multitest's `TestBackupAssist201`,
  `TestBackupAssistCancel201`, and `TestBackupAssistNew201`.
  - The user is told MOUNTERR and its reason, then `%BACKUP-I-OPERASSIST,
    operator assistance has been requested`; the request, to TAPES
    (corevms's `TapeRequest`), carries MOUNTERR, the reason, and the
    question. The reply is shown, `%BACKUP-I-OPREPLY, operator reply is
    "OVERWRITE"`, and acted on as the terminal's answer is: QUIT, NEW,
    OVERWRITE, or an abbreviation.
  - Govax's choices (unconfirmed): REPLY/PENDING waits on; REPLY/ABORT
    is QUIT (OPREPLY with its text, then ABORT); a reply that isn't an
    answer is shown and the question asked anew, a new request; Ctrl/Y
    and EXIT give the request up, "Request n was canceled", and leave
    $STATUS as it was, as MOUNT's does (`Backup` now keeps $STATUS for
    `errMountCanceled`, which NEW's wait for a reel could already
    return); a forced exit ends BACKUP with its status. With no TAPES
    operator, an interactive BACKUP asks at the terminal, and a batch
    job's quits; the single-user console always asks at the terminal.
  - OPERASSIST's and OPREPLY's texts are VMS 7.1's (M04), their codes
    govax's (0x1FE8, 0x1FE7).
  - A test showed LBLOVRWRITE wrapping at 80 columns as VMS's did, and
    $STATUS %X10000001 after the save, as W03's.

- The third run of bck201 at the simh VAX (kept in the exchange's
  `bck201-run3`) stopped in W03, at simh's empty-reel defect again.
  - W03's NEW: VMS unloads the reel itself (simh's DETACH found the
    unit empty), says nothing, and waits. Once a reel is loaded it
    mounts it (`%MOUNT-I-MOUNTED, MONTHL mounted`, the label the
    name's first six characters) and checks it as before, asking the
    question again for a reel that isn't BACKUP's. govax's NEW
    (`settleReel`: dismount and unload, then wait for a reel) does the
    same.
  - The MONTHLY save, the reel still mounted from WEEKLY2's, printed no
    MOUNTED before its MOUNTERR, as govax's `mountForBackup` does.
  - LBLOVRWRITE's line is 81 columns; the terminal wrapped it ("WEEKL",
    "Y "). BACKUP writes it as one line.
  - OVERWRITE without /REWIND on the empty reel loaded after NEW halted
    simh (`%SIM-ERROR: Unexpected internal error while processing event
    for TQ1 which returned 66 - I/O error`), as the first run's listing
    without /REWIND on an empty reel did; W01's OVERWRITE of an empty
    reel, with /REWIND, works. NEWREEL is now a copy of tp197's
    non-ANSI fixture, which VMS asks the same question about.

- Subtask 3, first part: the reel checked and BACKUP's question at the
  terminal (`backuptape.go`'s `settleReel`).
  - A reel whose label isn't the one asked for (an unlabeled reel's
    never is) gets MOUNTERR, then "its label does not match the one
    requested". To begin a reel anew (/REWIND), one whose first file
    hasn't expired gets "its expiration date is in the future".
    MOUNTERR's line ends with a space, as VMS 7.1's did.
  - The question follows, at "BACKUP> ": "specify option (QUIT, NEW
    tape or OVERWRITE tape)", or "(QUIT or NEW tape)" for an unexpired
    reel.
  - QUIT dismounts the tape, unloading the reel, and ends with ABORT.
  - OVERWRITE gives LBLOVRWRITE (the old label `NON-ANSI` padded to 12
    characters, the line ending with a space and a blank line), then
    MOUNTED again, and begins the reel anew.
  - NEW unloads the reel and waits for the next, as MOUNT/FOREIGN
    waits, then mounts and checks it. The third run will show what
    VMS says.
  - /IGNORE=LABEL_PROCESSING checks nothing and mounts the reel as its
    own label, writing the one asked for (W04).
  - /EXACT_ORDER without /LABEL takes the reel's label (W10); with
    /IGNORE=LABEL_PROCESSING it is INCONQUALS (VMS's code, %X10A380E4).
  - Unconfirmed: an abbreviated answer is taken; any other answer gets
    the question again; with no terminal (a batch job with /NOASSIST)
    or at Ctrl/Z the answer is QUIT; an overwritten labeled reel's
    LBLOVRWRITE names its label as it is.
  - The questions go to the terminal whatever /ASSIST says until the
    second part, which asks the operators through OPCOM (/ASSIST, the
    default, interactive and in batch: M04, the first run's W05).
  - `TestBackupTapeQuestions` covers each answer.
- Subtask 2, a save to tape. `rms/tapesaveset.go` writes a save set on
  a reel as VMS 7.1's BACKUP did:
  - With /REWIND: VOL1 (and VOL2 for a protected volume), then the
    save set as the volume's first file.
  - Without it: after the volume's last file, its sequence number the
    next.
  - Each file: HDR1 and HDR2, a tape mark, a record a block, a tape
    mark, EOF1 (the block count) and EOF2, and the tape marks that end
    the volume.

  `ScanTapeSaveSets` reads the reel's labels and files.
  `TestWriteTapeSaveSetAsVMS` writes tp197's two save sets again from
  their blocks and makes `saveset.tap` byte for byte.

  In dclcmd, `backuptape.go` handles the BACKUP side:
  - An output on a tape drive (`MUA1:A1.BCK`, or through `TAPE$`) is a
    save set without /SAVE_SET, its default block size 8192.
  - BACKUP mounts the tape foreign itself, private, as the label it
    asks for, printing `%MOUNT-I-MOUNTED`, and leaves it mounted. A
    tape already mounted foreign is used without a message.
  - The label asked for is /LABEL's, else the save set name's first
    six characters. Unconfirmed: that the type isn't part of it.
  - A reel whose label isn't that one gets MOUNTERR and its reason,
    then ABORT, as for a QUIT. Subtask 3 asks the question.
  - A user's labeled mount is refused with DEVMOUNT. Unconfirmed:
    VMS 7.1 failed with an ACCVIO (W08).

  `saveSaveSet`'s filling of the save set is now `fillSaveSet`, shared
  by both outputs. `TestBackupSaveToTape` covers W01's, W02's, and
  W05's shapes. vmsdef has VMS's ABORT (%X10A3819C) and MOUNTERR
  (govax's code, VMS's text).

  Left for subtask 4: /BLOCK_SIZE=65535 rounds up to 65536, clipped to
  65535, where VMS 7.1 gave 65024 (W06).
- The second run of bck201 at the simh VAX: 16 cases passed, W03 and
  M02 recovered, each by the script's expectation (fixed for a third
  run; this run's capture and reels are the root's
  `exchange/bck201-run2`). What VMS 7.1's BACKUP did:
  - OVERWRITE of a blank reel: `%BACKUP-I-LBLOVRWRITE, volume label
    NON-ANSI overwritten, new label is BCK001` (the label 6 characters,
    padded: `NON-ANSI     `), then `%MOUNT-I-MOUNTED` again; tp197's
    reel that isn't ANSI is the same (W07).
  - A save set appended to the reel W01 left mounted (W02) writes no
    MOUNTED message; after the reel is loaded again (W09) it does.
    *(Corrected 2026-12-21: this said "a reel not mounted"; W01's
    mount was still in place.)*
  - W04: the first save with /TAPE_EXPIRATION ends with $STATUS
    %X00030001. Over the unexpired reel, MOUNTERR's question is
    "specify option (QUIT or NEW tape)", without OVERWRITE; with
    /IGNORE=LABEL the save goes over it.
  - W06: /BLOCK_SIZE=2047 and 65536: `%BACKUP-F-INVQUAVAL, value
    '2047' invalid for /BLOCK_SIZE qualifier`, %X10A38064.
  - W10: a label out of order with /EXACT_ORDER is MOUNTERR (QUIT,
    NEW, OVERWRITE); without /LABEL, /EXACT_ORDER keeps the tape's
    label; with /IGNORE=LABEL: `%BACKUP-F-INCONQUALS, qualifier
    /EXACT_ORDER contradicts qualifier /IGNORE=LABEL`, %X10A380E4.
  - W08: the ACCVIO again, so a VMS 7.1 defect, not chance.
  - W03: after NEW, nothing for two minutes: no READYWRITE. BACKUP
    seems to unload the reel and wait for a volume without asking. The
    third run loads the next reel at once (AFTERNEW).
  - R01: a listing without /REWIND from past the save set wanted:
    `%BACKUP-F-OPENIN, error opening MUA1:[000000]A1.BCK; as input`,
    `-SYSTEM-W-NOSUCHFILE, no such file`, %X10A3800C (the search goes
    forward only); simh didn't halt this time, the reel not empty.
  - R02: /COMPARE against the changed copy: `%BACKUP-E-VERIFYERR,
    verification error for block 1 of ...`, %X10A38272.
  - M01 and M03: at a reel's end BACKUP unloads it, then
    `%BACKUP-I-RESUME, resuming operation on volume 2`,
    `%MOUNT-F-VOLINV`, and READYWRITE (READYREAD when reading); the
    second blank reel is MOUNTERR and OVERWRITE again, and then
    `%BACKUP-W-DENSITY, MUA1:[]MV.BCK; does not support specified
    density - default used`, the save's $STATUS %X10A38280.
  - M02: listing from the second reel gives `%BACKUP-W-NOT1STVOL,
    MUA1:[000000]MV.BCK; is not the start of a save set`, that
    volume's summary, and the end: no request for volume 1 (M04's
    listing too, %X10A383F8). The third run lists from volume 1 across
    both as well.
  - M04: the batch job's questions through OPCOM, answered by REPLY
    (`%BACKUP-I-OPREPLY, operator reply is "OVERWRITE"`); the request
    for AS0002 satisfied by loading the reel (`%MOUNT-I-RQSTDON,
    operator request canceled; mount completed successfully`).
- bck201 reworked for the second run, by the first's lessons: every
  BACKUP command says /NOASSIST but M04's batch job; each blank reel's
  first save set answers OVERWRITE (ASKED, or FINISH's new ANSWER);
  the reel is loaded again after each QUIT; FINISH ends an OPCOM
  request ("Please mount volume", "operator assistance has been
  requested") with Ctrl/Y; ASK fails a case that gets a request instead
  of a question; the batch job's operator answers a blank reel's
  MOUNTERR request OVERWRITE (WANTS), SERVE taking six requests. W02's
  OVERWRITE moved to W03's NEWREEL, so that BLANK1 keeps the save sets
  R01 and R02 read. The script's own WATCH "%SIM-ERROR:" went (the
  connection's HALTED stands). The first run's capture and reels are in
  the root's `exchange/bck201-run1`.
- The first run of bck201 at the simh VAX went wrong from W01 on, by
  the script's assumptions, not simh's; what VMS did is worth keeping
  (the capture is kept outside `vax/` for the analysis):
  - A blank reel (an empty `.tap`) isn't labelled by BACKUP's own
    mount: `%MOUNT-I-MOUNTED, BCK001 mounted on _SIMVAX$MUA1:` (the
    label asked for), then `%BACKUP-W-MOUNTERR, volume 1 on
    _SIMVAX$MUA1 was not mounted because its label does not match the
    one requested` and "specify option (QUIT, NEW tape or OVERWRITE
    tape)", with `/REWIND` (W03) and without it (W01). OVERWRITE is the
    answer that labels it.
  - QUIT gives `%BACKUP-F-ABORT, operator requested abort on fatal
    error`, $STATUS %X10A3819C, and unloads the reel: simh's next
    `DETACH TQ1` said "Unit not attached", and W07's next BACKUP
    `/REWIND` got `%MOUNT-F-VOLINV, volume is not software enabled`,
    then `%BACKUP-I-READYWRITE, mount volume 1 on _SIMVAX$MUA1: for
    writing` and `Enter "YES" when ready:`.
  - Without /NOASSIST, the question goes to OPCOM
    (`%BACKUP-I-OPERASSIST, operator assistance has been requested`,
    the MOUNTERR text and options in the request), and so does a mount
    request: `%MOUNT-I-OPRQST, Please mount volume BCK001 in device
    _SIMVAX$MUA1:` / `BACKUP requests: Saveset A1.BCK, Volume number
    01, write ENABLED` (for a listing, "for read"; the label asked for
    when none is given is the save set's name to six characters, `NA
    `). The terminal waits; Ctrl/Y cancels it, and the next command
    shows `%MOUNT-I-OPRQSTCAN, operator request canceled`.
  - BACKUP to a labelled reel the user mounted (W08, not foreign):
    `%SYSTEM-F-ACCVIO, access violation, reason mask=00, virtual
    address=00000028`, $STATUS %X1000000C: VMS 7.1's BACKUP fails so.
    Mounted /FOREIGN, the save and the listing succeed.
  - `BACKUP/LIST` of a blank reel: `%MOUNT-I-MOUNTED,  mounted` (no
    label), `%BACKUP-F-LABELERR, error in tape label processing on
    MUA1:[000000].;`, `-BACKUP-F-NOTANSI, tape is not valid ANSI
    format`, $STATUS %X10A3810C.
  - Then `BACKUP/LIST/NOASSIST MUA1:A1.BCK` (no /REWIND) on that empty
    reel halted simh: `%SIM-ERROR: Unexpected internal error while
    processing event for TQ1 which returned 66 - I/O error`, the VAX
    at `sim>`. A simh defect, for `testdata/simh`.
- A gap in govax's probe runner, found there: the simh connection's
  `WATCH "%SIM-ERROR:" STOP` stopped the script, but the run's ends
  (probe out, the exchange's dismount, DISCONNECT's LOGIN) still typed
  at what was now simh's `sim>`, each waiting out its timeout before
  the hang-up. Fixed: `WATCH "text" HALTED`, a STOP that says the
  target no longer runs. Where it trips (any statement: a script, a
  probe's steps, a CLEANUP) the session is marked halted, and nothing
  more is typed at the target: CLEANUP, probe out, the dismount, the
  scripts and probes after it, and DISCONNECT are skipped, each noted
  in the capture, and the connection's new `HALTED … END HALTED` block
  runs in DISCONNECT's place (simh's: a Return at `sim>`, Ctrl/E if
  the VAX turns out to be running, EXIT). A WATCH … HALTED needs a
  HALTED block, and a HALTED block such a WATCH. The library's
  simh.connection and the author's own (`simh.connection.pre201` kept)
  use it; `TestConnectionHalted`, `TestProbeRunHalted`, the errors in
  `TestConnectionErrors`; SCRIPTING.md section 12 and the probe order.
- Subtask 1: read Phase 197's plan for this phase, Phase 200's
  follow-ups, the manual's BACKUP chapter on tapes (/ASSIST,
  /BLOCK_SIZE, /DENSITY, /EXACT_ORDER, /IGNORE, /INITIALIZE, /LABEL,
  /RELEASE_TAPE, /REWIND on input and output, /SAVE_SET, the element
  lists), tp197's `saveset.tap` (dumped above) and README, and
  `internal/backup` and dclcmd's BACKUP. Wrote the survey and decisions,
  and the probe bck201: the script, its data maker BCK201M.COM, the
  batch job BCK201J.COM, the queue cleaner, and the damaged reel's maker
  (`mkfixtures`, from tp197's VMS reel, one byte changed in a data
  block). `govax probe --check` passes at both connections. A run at
  govax showed two things: the data maker's 500-byte records were
  TKNOVF (WRITE's item is 255 at most, VMS 7.3's rule, dcl50's F10), so
  the records are 250 bytes, twice as many; and govax has no CHECKSUM
  (Decision 6), dropped from S00. A govax run writes its reels into
  `vax/` (the probe's TAPE ... AS); they were deleted, `vax/` being for
  VMS's.

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
