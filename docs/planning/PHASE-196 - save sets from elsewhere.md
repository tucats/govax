# Phase 196: save sets from elsewhere

## Goal

The author's request (2026-12-20): a save set that came from somewhere
else (a kit downloaded from VSI's freeware site, a file brought in from
the host) should work in govax the way it works in VMS, and govax should
help put right one that VMS can't read. The case that started it was the
BLISS-32 V4.7 kit, BLS32047.A and .B. govax's BACKUP read the kit, but
the author's simh VAX (OpenVMS V7.1) called it unreadable.

The phase takes up PLAN.md's candidate "Kits from elsewhere", every item
in it:

1. **SET FILE/ATTRIBUTE=(keyword:value,...)**, as VMS 7.3-1's DCL
   Dictionary gives it: a file's record format, record sizes,
   organization, record attributes, and the rest, written into its
   header. This is the usual repair for a save set that lost its
   attributes in transit.
2. **What VMS's BACKUP does with a save set whose record attributes are
   wrong**, settled by a probe, and govax's BACKUP made to do the same,
   with a pointer to the repair.
3. **BACKUP/VERIFY**, the read-back check after a save or a restore.
4. **BACKUP/INTERCHANGE**, a save without what another system might not
   take.
5. **The command a save set records**, where a continued line joins,
   checked against VMS.
6. **The save set's size**: why govax's copy of the kit is smaller than
   VMS's original. The survey answers this one (below), and no change
   is planned.

The author also asked (2026-12-20) for any BACKUP extensions that would
make this kind of work easier. Question 2 offers the tape qualifiers
that kits' commands carry.

## Survey (2026-12-20)

### The case

- The kit's save sets were copied onto the author's `~/bliss.dsk` in
  `[BLISS_DISTRO]` as host files, by COPY/BINARY. DIRECTORY/FULL showed
  both as "Record format: Undefined, maximum 512 bytes". Their headers
  say block size 32256 and group size 10, written by BACKUP V6.0 on
  OpenVMS VAX V6.0 in October 1994.
- `[BLISS_DISTRO]REPACK.COM` (written this day, on the author's volume)
  restores each save set to its saved directories (`[*...]`, which
  gives `[BLISS32.V047...]`), saves the files again with govax's
  BACKUP (block size 32256, group size 10, the kit's comment, the input
  directories named as the kit's builder named them so that no
  directory file is saved), and renames the tree `[BLISS32_A...]` or
  `[BLISS32_B...]`. The new save sets list the same files under the
  same names as VMS's, as "Fixed length 32256 byte records". The
  author has since renamed the originals `BLS32047.A_OLD` and
  `.B_OLD`, and the new ones `BLS32047.A` and `.B`, to try on simh.
- Two govax gaps showed up while writing the procedure: BACKUP refused
  `/INTERCHANGE` and `/VERIFY` (IVQUAL, a warning, so a procedure
  without `ON WARNING` runs on past it).

### VMS has already answered the main question

Phase 69's second round of probes (`testdata/backup69/round2`) put
HOST.BCK on the exchange volume: a save set govax wrote to the host,
copied on by COPY/BINARY, so "Undefined, 512", exactly like the kit.
VMS V7.1 refused to list it and refused to restore it:

```text
$   BACKUP/LIST [SETS]HOST.BCK/SAVE_SET
Listing of save set(s)

%BACKUP-F-NOTSAVESET, DUA1:[SETS]HOST.BCK;1 is not a BACKUP save set
$   SHOW SYMBOL $STATUS
  $STATUS == "%X10A38104"
```

(`testdata/backup69/vax/round2/run2.log`, lines 694 to 699 and 1662 to
1665.) Phase 69's Decision 3 had chosen to read such a file anyway
(the block size comes from the first block's header), and round 2
listed VMS's refusal as a difference. So "unreadable" on the simh VAX
was almost certainly NOTSAVESET. What the probe hasn't shown is which
attribute VMS checks: the record format, FAT$W_MAXREC (MRS),
FAT$W_RSIZE (LRL), or more than one.

### What govax does today

- **The reader.** `dclcmd.ReadSaveSet` (`backupset.go`) reads any file
  whose first block is a save set block. It records
  `SaveSetInput.RecordsMatch` (`rms.SaveSetFile.RecordsMatch`: a host
  file, or fixed-length records of the block size), and nothing reads
  that field: it was left for this decision.
- **Files from the host.** COPY/BINARY from the host makes "Undefined,
  512" (`rms.createBinaryFileFromHost`), and so does a probe's BINARY
  SEND (`internal/exchange` calls the same Copy). COPY already has
  govax's own record qualifiers for a host source (`rms/copyformat.go`,
  Phase 86): `COPY/BINARY/RECORD_FORMAT=FIXED/RECORD_SIZE=32256
  "kit.a" [KIT]KIT.A` brings a downloaded save set in as VMS's BACKUP
  wrote it. That isn't documented as the way to bring in a save set.
- **SET FILE** (`console.dcl`'s `set_file`) takes `/PROTECTION`,
  `/OWNER_UIC`, `/EXPIRATION_DATE`, `/VERSION_LIMIT`,
  `/[NO]ERASE_ON_DELETE`, `/LOG`, and the file selection qualifiers.
  Each change goes through `rms.SecurityObject`
  (`rms/secobject.go`): `volume.UpdateHeader` hands over the header,
  record attributes included, so **no new `ods2` API is needed** for
  `/ATTRIBUTE`. `dclcmd/security.go`'s `change` revises the file once
  and says `%SET-I-MODIFIED` under `/LOG`.
- **`$QIO`'s `IO$_MODIFY`** writes `ATR$C_RECATTR`, the 32-byte record
  attribute area (`corevms/diskattr.go`, Phase 26), through
  `rms.ACPAttributes`. A probe program that rewrites a file's record
  attributes this way runs at govax as well as at VMS.
- **BACKUP's qualifiers** (`console.dcl`'s `backup` verb): no
  `/INTERCHANGE`, `/VERIFY`, `/LABEL`, `/[NO]ASSIST`, `/REWIND`,
  `/DENSITY`, or `/IGNORE=LABEL_PROCESSING` (the `backup_ignore` type has
  NOBACKUP and INTERLOCK only).
- **What a save takes.** A directory that a `[dir...]` search goes into
  is saved whatever the selection says (`backupsave.go`'s
  `saveFilter.takes`, from VMS's B69NONE.BCK and B69BYO.BCK). ACLs are
  saved (`internal/backup/writer.go`, ACLSEGMENT). `/COMPARE` exists
  (`backupcompare.go`), and VERIFYERR's text and code came from Phase
  69's probe.
- **The recorded command** (`recordedCommand`, `backupsave.go`): DCL's
  line, quotes taken away (`""` a quote), upper case outside quotes,
  each run of blanks made one. A continued line comes through as
  `.../GROUP_SIZE=10 /COMMENT=VAX BLISS-32 Binary Kit`. VMS V6.0 also
  dropped `/COMMENT`'s quotes, as the kit's own summary shows
  (`BACKUP/COMMENT=VAX BLISS-32 Binary Kit/INTERCHANGE/LOG/VERIFY ...`).
  Only the join of a continued line is unconfirmed.

### What the manuals say

- **SET FILE/ATTRIBUTE** (DCL Dictionary 7.3-1, SET FILE): keywords
  BKS, DEQ, EBK, FFB, FSZ, GBC, HBK, LRL, MRS (each with a value),
  ORG:IDX|REL|SEQ, RAT:BLK|CR|FTN|MSB|NONE|PRN,
  RFM:FIX|STM|STMCR|STMLF|UDF|VAR|VFC, and VRS, each mapped to its FAT$
  field. Example 5 shows `%SET-I-MODIFIED, ... MODIFIED` under `/LOG`.
  The qualifier came in OpenVMS 7.2, as I recall, so VMS 7.1 may well
  refuse it. The probe asks.
- **BACKUP/INTERCHANGE** (*System Management Utilities Reference
  Manual*, 7–58): "Directories not selected as files are not copied.
  Access control lists are not copied." The tape rules (8192-byte
  blocks, normal error recovery) and "/CONVERT for ODS-5" don't apply
  to govax.
- **BACKUP/VERIFY** (7–91): after a save or restore, a separate pass,
  announced by `%BACKUP-I-STARTVERIFY, starting verification pass`, then
  `%BACKUP-S-COMPARED, compared file` for each file under `/LOG`, and
  `%BACKUP-E-VERIFYERR, verification error for block n of file` for a
  difference. It doesn't work with `/NEW_VERSION`, and the manual
  doesn't give the message for that.

### What the save sets show

The kit's B (VMS) and govax's copy of it were dumped block by block
(the block and record headers, `internal/backup`'s layout):

- **Both have the same structure.** Block 1 starts with the summary
  record. File records are followed by VBN records. There is an XOR
  block after every 10 data blocks (VMS: 11, 22, 33, 37; govax: 11,
  22, 24), and the summary's attributes are padded to a multiple of 16
  bytes.
- **VMS packs less.** VMS V6.0 started a new block for most small
  files, left the rest of the block null, and wrote a separate VBN
  record for each extent of a file. govax fills each block. That
  makes VMS's B 37 blocks of 32256 bytes (2331 disk blocks) where
  govax's is 24 (1512). Both are valid, and Phase 69's round 2 showed
  VMS V7.1 listing, restoring, and comparing govax's packed save sets.
  **No change is planned** unless this phase's probe finds that VMS
  refuses a govax save set.
- **The summary.** govax writes a CPU ID of 0 and no node name (by
  design, Phase 69), and its device name is `_NODE$DUA1:` (Phase 188).
  VMS 7.1 read govax's sets that way in Phase 69.

### What only a probe can settle

1. Which attributes VMS's BACKUP checks, and what it says for each:
   UDF with MRS 512 (the download), UDF with MRS 32256, FIX 512, FIX
   with the wrong size, VAR, STMLF, and FIX with MRS and LRL
   disagreeing. Listing and restoring.
2. Whether VMS 7.1 VAX has SET FILE/ATTRIBUTE, and if it does, its
   messages, its access rule, and what it does to an open file.
3. Whether VMS lists, restores, and verifies a save set govax wrote,
   once its record attributes are right.
4. `/INTERCHANGE`'s effect on a tree with subdirectories and a file with
   an ACL (BACKUP/LIST/FULL of the save set). `/VERIFY`'s messages on a
   save and a restore, and with `/NEW_VERSION`.
5. The recorded command of a continued BACKUP line with a quoted,
   mixed-case `/COMMENT`.
6. Whether VMS accepts the tape qualifiers (`/LABEL`, `/NOASSIST`,
   `/IGNORE=LABEL_PROCESSING`, `/REWIND`, `/DENSITY`) for a disk save
   set, as the kit's builder used them (Question 2).

## Decisions (proposed 2026-12-20, for the author's review)

1. **SET FILE/ATTRIBUTE** takes every keyword in the Dictionary's
   table, with VMS's parsing (`keyword:value`, a list in parentheses,
   values decimal). It writes the header's record attribute area
   through a new `rms.SecurityObject` method over `volume.UpdateHeader`,
   revises the file once with the command's other changes, and says
   MODIFIED under `/LOG`. It needs write access to the file
   (unconfirmed, as SET FILE/EXPIRATION_DATE's rule is). A file open
   for writing is refused (SYSTEM-W-ACCONFLICT, as Example 7 shows for
   SET FILE without /SHARE; unconfirmed for /ATTRIBUTE). The
   values are written as given, without checking that they make sense
   together (VMS's manual gives no checks; it is a tool for repairing
   files). govax offers it even if VMS 7.1 VAX lacks it (Question 3).
2. **BACKUP refuses a volume save set whose records VMS refuses**, with
   VMS's NOTSAVESET and its status, by the rule the probe finds (case
   B). A host save set has no record attributes and is read as it is
   now. After NOTSAVESET, govax adds one line of its own naming the
   repair, for a file whose first block *is* a save set block (Question
   1):
   `-GOVAX-I-SAVESETATTR, the file is a save set of 32256-byte blocks
   stored as undefined records; SET FILE/ATTRIBUTE=(RFM:FIX,MRS:32256,LRL:32256)
   makes it one BACKUP can read`. This replaces Phase 69's Decision 3,
   which is to be marked "*(Resolved in Phase 196.)*", and takes
   HOST.BCK out of `TestBackup69Round2`'s differences.
3. **BACKUP/VERIFY** is a command qualifier on a save or a restore. It
   runs a second pass after the first, with `/COMPARE`'s engine:
   STARTVERIFY, then COMPARED under `/LOG`, and VERIFYERR for a
   difference, with VMS's codes from the probe. With `/NEW_VERSION` it
   says what VMS says (case D). On `/LIST` or `/COMPARE` it does what
   VMS does (probe).
4. **BACKUP/INTERCHANGE** on a save leaves out ACLs, and directories not
   selected as files: a directory that a `[dir...]` search only passes
   through. Elsewhere (a restore, a list) it is accepted and changes
   nothing, unless the probe shows otherwise. The tape rules don't
   apply.
5. **The recorded command** follows VMS's join of a continued line
   (case E).
6. **The tape qualifiers** (if Question 2 says so) are accepted on a
   disk save set and do what VMS does there, likely nothing, so that a
   kit's recorded command can be typed again at govax.
7. **No change to the save set's layout** (the survey's "VMS packs
   less").
8. **Bringing a save set in from the host** is documented in
   USERS-GUIDE.md's BACKUP section: `COPY/BINARY/RECORD_FORMAT=FIXED
   /RECORD_SIZE=32256`, or SET FILE/ATTRIBUTE afterwards, and how to
   check the block size with BACKUP/LIST first.
9. **The probe**, `testdata/bck196`, runs as SYSTEM on the author's
   simh VAX through `govax probe`. Its MACRO program SETFAT rewrites a
   file's record attributes through `IO$_ACCESS` and `IO$_MODIFY` with
   `ATR$C_RECATTR`. That is VMS's own interface (the I/O User's
   Reference Manual), so the cases don't depend on SET FILE/ATTRIBUTE
   existing on VMS 7.1. Its oracle is multitest's `TestBCK196Oracle`.
   The save sets it makes on VMS are fetched into `vax/` and held to
   govax's reader.

## Questions for the author

*The author accepted every recommendation (2026-12-20): 1 (a), 2 yes,
3 yes.*

1. **A save set VMS refuses: refuse it in govax too?** (a) Refuse with
   NOTSAVESET as VMS does, plus govax's SAVESETATTR line naming the
   repair (proposed: VMS's behavior, and govax still explains). (b) Read
   it, as now, with a warning that VMS won't. (c) Read it silently, as
   now (Phase 69's Decision 3).
2. **The tape qualifiers on a disk save set** (`/LABEL`, `/[NO]ASSIST`,
   `/IGNORE=LABEL_PROCESSING`, `/REWIND`, `/DENSITY`, and the rest of
   the manual's tape-only qualifiers)? Proposed: accept them as VMS
   does on disk (probe case F), so that a kit's recorded command can be
   typed again.
3. **SET FILE/ATTRIBUTE if VMS 7.1 VAX has no such qualifier?**
   Proposed: govax offers it anyway, as VMS 7.3's (govax's DCL follows
   7.1 and 7.3 already), noted in DEVIATIONS.md as a qualifier VMS 7.1
   lacks.

## Subtasks

1. Survey and plan (this doc). (done 2026-12-20)
2. The probe, `testdata/bck196`: FAT196.MAR (the plan's SETFAT) and
   its build, the procedures, the script, the `.probe`, and a README. A
   dry run at govax (`--connection govax`, on a copy), then the author's
   run on simh. (written 2026-12-20; the run on simh is to come)
3. VMS's answers folded into the decisions, and `TestBCK196Oracle`
   started, each difference listed against the subtask that removes it.
4. SET FILE/ATTRIBUTE: the grammar, `dclcmd`'s keyword list, the rms
   method, `/LOG`, refusals, HELP SET FILE, tests (dclcmd and rms).
5. BACKUP's record check (Question 1): NOTSAVESET by VMS's rule, the
   repair line, tests. Phase 69's Decision 3 marked resolved, and
   `TestBackup69Round2`'s HOST.BCK difference removed.
6. BACKUP/VERIFY on a save and a restore, tests.
7. BACKUP/INTERCHANGE, tests.
8. The tape qualifiers (Question 2), tests.
9. The recorded command's join (case E), tests.
10. BACKUP's summary names the device a save set was written on as
    VMS does, the physical device (`_SIMVAX$DUA0:`): govax records the
    name as typed or as a logical name gives it (`_NODE$SYS$SYSDEVICE:`,
    `_NODE$SYS$SYSROOT:`; found making G196.BCK, subtask 2).
11. BACKUP/LIST=NL: (a listing to a device that isn't a disk): govax
    refuses it with `%RMS-F-DEV` (found in subtask 2's dry run).
12. The oracle complete. Documents: USERS-GUIDE.md (BACKUP, SET FILE,
    bringing a save set in), HELP BACKUP and HELP SET FILE, DEVIATIONS.md,
    PLAN.md's summary, its candidate entry marked "taken up as Phase
    196", CLAUDE.md's phase list.
13. The author's hands-on check: the BLISS-32 kit installed by
    VMSINSTAL on the simh VAX from save sets govax made or repaired. (done 2026-12-20,
    from REPACK.COM's save sets)

## Progress log

### 2026-12-20 — Survey and plan

- The author asked (2026-12-20) for the candidate phase in full. The
  survey above began with the kit on `~/bliss.dsk`: REPACK.COM was
  written and run there, and the save sets were dumped and compared
  (VMS's B against govax's).
- Found that Phase 69's round 2 had already seen VMS refuse a save set
  stored as undefined 512-byte records (NOTSAVESET), so the cause of
  the simh VAX's "unreadable" is known. What's left to settle is
  which attribute VMS checks.
- Found that SET FILE/ATTRIBUTE needs no new `ods2` API, and that
  `$QIO`'s `IO$_MODIFY` already writes ATR$C_RECATTR at govax, so the
  probe's SETFAT program (FAT196) runs at both.
- Wrote the decisions and three questions. Paused for the author's
  review.

### 2026-12-20 — Plan accepted; subtask 2's probe written

- The author accepted every recommendation, and the phase runs subtask
  to subtask, stopping for the simh run and the hands-on check.
- Wrote `testdata/bck196`: FAT196.MAR (the plan's SETFAT; a foreign
  command over IO$_ACCESS and IO$_MODIFY with ATR$C_RECATTR, its
  values from the global symbols FAT_RFM, FAT_RAT, FAT_LRL, and FAT_MRS,
  so that it needs no parser), BCK196.COM (the setup), U196.COM (the
  tree and the housekeeping), MKG196.COM (G196.BCK made at govax), the
  script's 52 cases (A to F, the doc's six probe questions), and the
  README.
- The dry run at govax ran every case. FAT196 reads and writes the
  record attributes at govax as intended. Two govax bugs found, now
  subtasks 10 and 11: the summary's "Written on" device is the name as
  typed or a logical name's (`_BABYGRAND$SYS$SYSDEVICE:`), and
  BACKUP/LIST=NL: is `%RMS-F-DEV`. The cases for the qualifiers govax
  lacks failed as expected (IVQUAL, IVKEYW).
- Paused for the author's run on the simh VAX.

### 2026-12-20 — The kit installed on VMS (subtask 13)

- While the probe ran, the author installed the BLISS-32 V4.7 compiler
  on the simh VAX (OpenVMS V7.1, rebuilt from scratch this day) by
  VMSINSTAL from the save sets REPACK.COM made with govax's BACKUP
  (BLS32047.A and .B, fixed 32256-byte records). So govax's save set
  format is sound for VMS's BACKUP and VMSINSTAL, its tighter packing
  included (the survey's "VMS packs less"). The kit as downloaded
  failed only because of its record attributes (undefined, 512).
- The rebuilt simh VAX has no TESTER account, and nothing else that
  earlier probes left there. bck196 needs only SYSTEM. A later probe
  that needs a second user will recreate TESTER first.
