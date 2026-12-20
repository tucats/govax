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

## Decisions (accepted 2026-12-20; revised from the probe the same day)

1. **SET FILE/ATTRIBUTE** takes every keyword in the Dictionary's
   table, with VMS's parsing (`keyword:value`, a list in parentheses,
   values decimal). It writes the header's record attribute area
   through a new `rms.SecurityObject` method over `volume.UpdateHeader`,
   revises the file once with the command's other changes, and says
   `%SET-I-MODIFIED, <file> modified` under `/LOG`, leaving `$STATUS`
   %X107781AB (probe A01, A04). A keyword that isn't one is DCL's
   IVKEYW (A02); a value too large for its field is `%SET-E-SYNTAX,
   error parsing '<value>'` (%X107710FA) and changes nothing (A03).
   It needs write access to the file (unconfirmed, as SET
   FILE/EXPIRATION_DATE's rule is). A file open for writing isn't
   refused, as none of SET FILE's other changes are at govax (VMS's
   Example 7 shows SYSTEM-W-ACCONFLICT for SET FILE without /SHARE;
   unconfirmed for /ATTRIBUTE, and left for a later look at /SHARE).
   The values are written as given, without checking that they make
   sense together (VMS's manual gives no checks; it is a tool for
   repairing files). HBK is taken and changes nothing: ods2's
   UpdateHeader keeps the allocation the header maps, as VMS's file
   system keeps it from a program's write of the attributes
   (unconfirmed for SET FILE). The RAT keywords one command gives are
   the record attributes together, `RAT:(CR,BLK)` and `RAT:CR,RAT:BLK`
   alike, NONE adding nothing (unconfirmed). VMS 7.1 VAX has
   the qualifier (probe A), so Question 3's DEVIATIONS.md note isn't
   needed.
2. **BACKUP refuses a volume save set whose records VMS refuses**, by
   VMS's rule (probe B). It reads the record format and the record
   length (LRL) only; MRS is ignored.
   - A record format other than fixed: `%BACKUP-F-NOTSAVESET, <file>
     is not a BACKUP save set` (%X10A38104), for a listing, a restore,
     and a compare alike.
   - Fixed with LRL 0: `%BACKUP-F-OPENIN, error opening <file> as
     input`, `-RMS-F-IRC, illegal record encountered; VBN or record
     number = 0` (%X10A3800C).
   - Fixed with LRL other than the block size: `%BACKUP-E-INVBLKSIZE`,
     then for LRL below it INVRECSIZ twice, for LRL above it INVRECTYP,
     INVRECSIZ, INVRECTYP, INVRECSIZ; `$STATUS` %X10A382CA either way
     (VMS's messages for the records it then reads, kept as a fixed
     sequence; which message owns the status is unconfirmed).
   A host save set has no record attributes and is read as it is now.
   After NOTSAVESET, OPENIN, or the LRL refusals, govax adds two lines
   of its own naming the repair, for a file that holds a save set, every
   block of it (Question 1; two lines, so that each keeps within 80
   columns, as STYLE-GUIDE.md asks):

       -GOVAX-I-SAVESETATTR, the file holds a save set of 32256-byte blocks
       -GOVAX-I-REPAIRATTR, SET FILE/ATTRIBUTE=(RFM:FIX,LRL:32256,MRS:32256) repairs it

   A file that isn't a save set is NOTSAVESET alone. This replaces Phase
   69's Decision 3, marked "*(Resolved in Phase 196.)*", and takes
   HOST.BCK out of `TestBackup69Round2`'s differences.
3. **BACKUP/VERIFY** is a command qualifier on a save or a restore. It
   runs a second pass after the first, with `/COMPARE`'s engine:
   `%BACKUP-I-STARTVERIFY, starting verification pass`, then
   `%BACKUP-S-COMPARED, compared <file>` under `/LOG`, and VERIFYERR
   (%X10A38272) for a difference. A save compares every file saved,
   directory files included; a restore compares the files it created,
   not the directories (probe D04, D05). With `/NEW_VERSION` the new
   versions are created and the old ones compared, without error, as
   VMS does (D06). On `/LIST` it is accepted and changes nothing (D07).
4. **BACKUP/INTERCHANGE** leaves out ACLs on a save (no ACLSEGMENT
   attribute) and on a restore (probe D02, D09). On a listing it is
   accepted and changes nothing (D08). Which directory files a save
   takes is not /INTERCHANGE's doing (Decision 10). The tape rules
   don't apply.
5. **The recorded command** is VMS's (probe E): runs of blanks become
   one, blanks before a "/" go, quotes come off with a doubled quote
   one, and text outside quotes is in upper case. The continuation
   prompt is written `<CR>_$ `, without the NUL DCL's `$ ` prompt has.
6. **The tape qualifiers** are accepted on a disk save set and change
   nothing, as VMS does (probe F): `/LABEL`, `/[NO]ASSIST`,
   `/IGNORE=(LABEL_PROCESSING,LABEL)` (with NOBACKUP and INTERLOCK),
   and on the output `/[NO]REWIND`, `/DENSITY`, `/TAPE_EXPIRATION`,
   `/MEDIA_FORMAT`, `/INITIALIZE`, and `/EXACT_ORDER` (an output
   qualifier only: after the verb it is DCL's IVQLOC). `/RELEASE_TAPE`
   is `%BACKUP-F-BADQUAL, qualifier /RELEASE_TAPE is inconsistent with
   the operation type` (%X10A380EC). `/BUFFER_COUNT` is
   `%BACKUP-I-BUFFQUAL, /BUFFER_COUNT qualifier obsolete - ignored`,
   leaving success. `/COMMENT` is taken after the verb as well as on
   the output (F20, the kit's command).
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

10. **A directory file is saved only when the file name pattern matches
    it** (probe D01 to D04): `[.T196...]*.TXT` saves no `.DIR` file,
    `[.T196...]*.*;*` saves SUB1.DIR and SUB2.DIR. govax saves every
    directory a `[dir...]` search passes through.
11. **A compare reads a file's whole last block**, past its end of file,
    as VMS's does (probe C03: VMS's VERIFYERR for block 40 of a file
    whose bytes after the end of file differ). A file govax writes has
    zeros there, so C03 stays a difference of the oracle; the rule is
    held by a unit test.
12. **A directory a restore creates takes the protection the save set
    records for the file's directory** (BACKUP's directory protection
    attribute), every directory created on the way, as C04 shows:
    (RWE,RWE,RE,E) from G196.BCK where the parent's would have given
    world RWE. With `/INTERCHANGE` the recorded protection isn't used,
    and the directories get (RWE,RWE,RE,), the process's default
    protection without delete (D09; one case each, so unconfirmed
    beyond them).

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
   run on simh. (done 2026-12-20)
3. VMS's answers folded into the decisions, and `TestBCK196Oracle`
   started, each difference listed against the subtask that removes it.
   (done 2026-12-20)
4. SET FILE/ATTRIBUTE: the grammar, `dclcmd`'s keyword list, the rms
   method, `/LOG`, refusals, HELP SET FILE, tests (dclcmd and rms).
   (done 2026-12-20)
5. BACKUP's record check (Question 1): NOTSAVESET by VMS's rule, the
   repair line, tests. Phase 69's Decision 3 marked resolved, and
   `TestBackup69Round2`'s HOST.BCK difference removed. (done 2026-12-20)
6. BACKUP/VERIFY on a save and a restore, tests. (done 2026-12-20)
7. BACKUP/INTERCHANGE, tests. (done 2026-12-20)
8. The tape qualifiers (Question 2), BADQUAL and BUFFQUAL, /COMMENT
   after the verb, tests. (done 2026-12-20)
9. The recorded command's join (case E), and the continuation prompt
   without its NUL, tests. (done 2026-12-20)
10. BACKUP's summary names the device a save set was written on as
    VMS does, the physical device (`_SIMVAX$DUA0:`): govax records the
    name as typed or as a logical name gives it (`_NODE$SYS$SYSDEVICE:`,
    `_NODE$SYS$SYSROOT:`; found making G196.BCK, subtask 2). (done 2026-12-20)
11. BACKUP/LIST=NL: (a listing to a device that isn't a disk): govax
    refuses it with `%RMS-F-DEV` (found in subtask 2's dry run). (done 2026-12-20)
12. The oracle complete. Documents: USERS-GUIDE.md (BACKUP, SET FILE,
    bringing a save set in), HELP BACKUP and HELP SET FILE, DEVIATIONS.md,
    PLAN.md's summary, its candidate entry marked "taken up as Phase
    196", CLAUDE.md's phase list. (done 2026-12-20)
13. The author's hands-on check: the BLISS-32 kit installed by
    VMSINSTAL on the simh VAX from save sets govax made or repaired. (done 2026-12-20,
    from REPACK.COM's save sets)
14. A directory file saved only when the pattern matches it (Decision
    10, probe D01), tests. (done 2026-12-20)
15. A compare reading the whole last block (Decision 11, probe C03), a
    unit test. (done 2026-12-20)
16. The protection of a directory a restore creates (Decision 12, probe
    C04, D09), tests. (done 2026-12-20)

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

### 2026-12-20 — VMS's answers; the oracle (subtasks 2 and 3)

- The author ran the probe on the simh VAX: 52 cases, all run, and the
  nine save sets fetched into `vax/`. The README's "VMS's answers" has
  them case by case; the decisions above are revised from them.
- VMS 7.1 VAX has SET FILE/ATTRIBUTE, so Question 3's answer needs no
  DEVIATIONS.md note. VMS's BACKUP checks the record format and LRL
  only, never MRS, and each wrong LRL has its own messages.
- VMS read govax's save set once its records were fixed: listed,
  restored with its ACL, and compared. Its one VERIFYERR (C03) is VMS's
  own file's stale bytes past its end of file, which VMS's compare
  reads.
- Four things the plan didn't foresee, now Decisions 10 to 12 and
  subtasks 14 to 16, plus the continuation prompt in subtask 9: govax
  saves directory files a pattern doesn't match; VMS's compare reads
  the whole last block; a restore's created directories take the
  recorded directory protection (the process default under
  /INTERCHANGE); and VMS writes `_$ ` with no NUL. /COMMENT after the
  verb (F20) went into subtask 8.
- `internal/multitest/bck196oracle_test.go`: `TestBCK196Oracle` runs
  the probe at govax and compares each case with VMS's capture, after
  masks for the times, the version, the CPU ID line, the node, the
  buffer count, and file IDs. S00 is left out. 49 cases differ for
  now, each listed with the subtasks that remove it and checked to
  still differ. C03 is the one permanent difference.
  `TestBCK196Diff` compares a saved capture (BCK196_GOT) without a run,
  writing each differing case's two texts to BCK196_OUT.
- The probe fetches save sets that govax can't make until subtasks 6
  to 8. multitest's new `System.FetchesMayBeMissing` logs such a fetch
  rather than failing, by `exchange.ErrNotOnVolume`.

### 2026-12-20 — SET FILE/ATTRIBUTES (subtask 4)

- The grammar: SET FILE's `/ATTRIBUTES` (and so `/ATTRIBUTE`), a list
  of the Dictionary's thirteen keywords. ORG, RAT, and RFM take keywords
  of their own types, so DCL says IVKEYW for `RFM:XYZ` as VMS did (A02).
  The numbers are strings that SET checks.
- `dcl.Result.KeywordValues`, new: a keyword-typed item's keywords by
  their full names, each with its values (a keyword value's full name,
  any other as typed), for a command that reads keywords with values of
  its own. Until now only `KeywordTexts`' raw text was there.
- `dclcmd/setfileattr.go`: the keyword table (field, and the largest
  number or the keyword values), read before any file is touched, so
  `LRL:70000` is `%SET-E-SYNTAX, error parsing '70000'`, `$STATUS`
  %X107710FA with the message shown, and nothing changes (A03).
  MODIFIED under /LOG is message 53, SET DIRECTORY's, and is the
  command's status, %X107781AB (A01, A04).
- `rms/recattr.go`: `SecurityObject.SetRecordAttributes`, a table of
  setters over `volume.UpdateHeader`, write access checked, named in
  `TestNoUncheckedAccess`'s list. No new ods2 API.
- HELP SET FILE: `/ATTRIBUTES`, its keywords, and the save set repair as
  an example. Tests: dcl's `TestKeywordValues`, dclcmd's
  `TestSetFileAttributes`. The oracle's A02 to A04 now match VMS; A01
  waits only on `/LIST=NL:` (subtask 11).

### 2026-12-20 — BACKUP's record check (subtask 5)

- `ReadSaveSet` still reads a save set's bytes, then refuses a volume
  file whose records VMS's BACKUP refuses: `*SaveSetRecordsError`, with
  the file's fixed-or-not, its LRL, and the save set's block size.
  `saveSetRecordsFailure` says VMS's messages for each form (NOTSAVESET;
  OPENIN with `-RMS-F-IRC` for LRL 0; INVBLKSIZE and the INVRECSIZ and
  INVRECTYP sequences), the status VMS left, then govax's two lines,
  SAVESETATTR and REPAIRATTR (govax's messages 9 and 10). INVRECSIZ took
  VMS's code 0x1059 (unconfirmed which of the three owns it); INVBLKSIZE
  and INVRECTYP have govax's codes. The listing, restore, and compare
  all refuse alike; the oracle's B15 and B16 now match VMS, its other B
  cases waiting only on `/LIST=NL:`. The oracle masks govax's two lines.
- Tests that brought VMS's save sets in by COPY/BINARY now give them
  fixed records of their block size: dclcmd's `newSaveSetContext`, and
  the console's backup oracles through a new helper, `saveSetCopy`, the
  repair Decision 8 documents. `TestSaveSetRecordsFailure` holds the
  four forms.
- `TestBackup69Round2` lost its special handling of HOST.BCK: govax's
  log is VMS's line for line once govax's two lines are taken out, and
  its ANALYZE finds twelve high-water notices, as VMS's did. Phase 69
  called HOST.BCK "fixed 512-byte records"; it was COPY/BINARY's
  undefined ones, so its NOTSAVESET is bck196's rule. Phase 69's
  Decision 3 and its "Left as it is" are marked resolved.
- A gap found on the way and fixed here: DIRECTORY of a list with an
  element whose directory doesn't exist, `[VHOST...]` in round 2's
  log, said nothing of it; VMS 7.1 writes OPENIN, `-RMS-E-DNF`, and
  `-SYSTEM-W-NOSUCHFILE` in its place and goes on. rms's `Directory`
  now asks `DirectoryOptions.Missing` for the text (dclcmd's OPENIN), and
  `DirectoryMissing` covers `[dir...]` as well as `[dir]`, so a missing
  tree alone is OPENIN rather than NOFILES (unconfirmed for a name alone;
  the log's was in a list). `$STATUS` after such a list is the
  listing's (unconfirmed). Test: dclcmd's `TestDirectoryMissingElement`.

### 2026-12-20 — BACKUP/VERIFY (subtask 6)

- `/VERIFY`, a command qualifier (`Verify` in `BackupCommand`), and
  `backupverify.go`: once a save or a restore has written everything,
  STARTVERIFY (VMS 7.1's text, govax's code 0x1FEC, shown with or
  without /LOG as STARTRECORD is), then each file through the compare
  engine (`compareFile`, compare's work less its skipping of directory
  files). A save reads its save set's bytes back and compares every
  file it wrote with the file it came from, directory files included
  (D04); header-only files are left out (unconfirmed). A restore
  compares the files it created by their saved names and versions, so
  `/NEW_VERSION` compares the old version (D05, D06). On a listing it
  changes nothing.
- The oracle's D04 to D06 match VMS; D07 waits on `/LIST=NL:`. HELP
  BACKUP describes `/VERIFY`. Test: dclcmd's `TestBackupVerify` (the
  messages and what is compared; VERIFYERR itself is the compare
  engine's, held by its tests and the backup69 oracles).

### 2026-12-20 — BACKUP/INTERCHANGE (subtask 7)

- `/INTERCHANGE`, a command qualifier (`Interchange` in
  `BackupCommand`): a save writes no ACL (the file's attributes copied
  without one), and a restore sets none (`rms.RestoreOptions.Interchange`,
  the file restored from a copy without its ACL). The directories a
  restore makes above a file under `/INTERCHANGE` take the process's
  default protection with delete denied to every category (D09's
  (RWE,RWE,RE,)); without it they still take what the parent passes on,
  until subtask 16. On a listing it changes nothing.
- The oracle's D03 matches VMS. D02 and D09 differ now only by the
  directory files govax saves where VMS doesn't (subtask 14: D1.BCK
  holds SUB1.DIR and SUB2.DIR at govax, which D09 restores with their
  saved protection); D08 waits on `/LIST=NL:`. HELP BACKUP describes
  `/INTERCHANGE`. Test: dclcmd's `TestBackupInterchange`.

### 2026-12-20 — The tape qualifiers (subtask 8)

- The grammar takes the tape qualifiers where VMS's BACKUP does:
  `/LABEL` and `/[NO]REWIND` on the input or the output; `/DENSITY`,
  `/TAPE_EXPIRATION`, `/MEDIA_FORMAT`, `/[NO]INITIALIZE`, and
  `/EXACT_ORDER` on the output only (so `/EXACT_ORDER` after the verb is
  DCL's IVQLOC, as F06 shows); `/[NO]ASSIST` after the verb; and
  `/IGNORE=LABEL_PROCESSING` (LABEL its abbreviation). None is carried
  past the parse. `/RELEASE_TAPE` and `/BUFFER_COUNT` are
  (`BackupCommand.ReleaseTape`, `.BufferCount`): `tapeQualifiers` ends
  the command with BADQUAL, severity F, before anything is done, or
  shows BUFFQUAL and goes on, the status untouched. BADQUAL's code is
  F07's $STATUS (message 0x101D); BUFFQUAL's is govax's.
- `/COMMENT` after the verb as well as the output (F20, the kit's
  command); the output's wins when both are given (unconfirmed).
- Every F case, F20 included, matches VMS, so the oracle no longer lets
  a fetch be missing: every save set the probe made on VMS is made at
  govax too. HELP BACKUP has an entry for each tape qualifier. Tests:
  dclcmd's `TestBackupTapeQualifiers`, console's
  `TestBackupCommandParse` (the kit's command).

### 2026-12-20 — The recorded command and the continued prompt (subtask 9)

- `recordedCommand` drops the blanks before a qualifier's "/" outside
  quotes, as VMS 7.1 recorded E1.BCK's and E2.BCK's commands; the rest
  of the rule (runs of blanks one, quotes off, upper case outside them)
  was there.
- A continued line's `_$ ` is written without the NUL before DCL's `$ `:
  at a driven console (`console/drivenloop.go`, a `PromptLine` while
  the dispatcher is continuing), at a user's terminal
  (`subprocessCLI.readCommand`), and at the Ctrl/Y level
  (`dclcontroly.go`). The oracle's E01 and E02 match VMS. Tests:
  dclcmd's `TestRecordedCommand` (E01 and E02's commands), multitest's
  `TestContinuedPrompt` (a user's terminal; the console's is E01).

### 2026-12-20 — The device in "Written on" (subtask 10)

- `rms.SaveSetOutput.Physical` is the device the save set's volume is
  mounted on, whatever logical name the output was named through, and
  the summary's "Written on" is its full name (`_GOVAX$DUA0:`), as
  `F$GETDVI`'s FULLDEVNAM gives it. `Device`, the name as typed, still
  names the save set in BACKUP's messages. Test: dclcmd's
  `TestBackupWrittenOn` (an output through SYS$SYSDEVICE and through a
  logical name of the user's own).

### 2026-12-20 — BACKUP/LIST=NL: (subtask 11)

- `writeDirectoryListing`, the writer BACKUP/LIST, DIRECTORY/OUTPUT, and
  SEARCH/OUTPUT share, takes a listing for the null device (NL:, NLA0:,
  `_NLA0:`) and keeps none of it; BACKUP's messages still go to
  SYS$OUTPUT. DIRECTORY no longer gives NL: a default name
  (`NL:DIRECTORY`). The oracle's A01, B01 to B14, C01, D07, and D08 now
  match VMS: the record check of subtask 5 shows in each as VMS's does.
  Test: dclcmd's `TestListingToNL`.
- What's left of the oracle's differences: C03 (permanent), C04
  (subtask 16), D01, D02, and D09 (subtask 14).

### 2026-12-20 — Directory files by the pattern (subtask 14)

- `SaveSearch`'s walk still goes into every subdirectory of a
  `[dir...]` search, but finds its directory file only when the name
  pattern matched it; a found one is `Walked`, saved whatever the file
  selection says, as before. `[.T196...]*.TXT` saves no `.DIR` file,
  `[.T196...]*.*;*` saves each. The oracle's D01, D02, and D09 match VMS
  (D09 restores D1.BCK, which no longer holds directory files). The
  console, dclcmd, rms, and multitest suites passed unchanged, the
  backup69 oracles among them.
  USERS-GUIDE.md's BACKUP section and HELP BACKUP say so. Test: rms's
  `TestSaveSearchDirectoryFiles`.
- What's left of the oracle's differences: C03 (permanent) and C04
  (subtask 16).

### 2026-12-20 — A compare's last block (subtask 15)

- `CompareFile` already compares each block whole, as the volume holds
  it, so the last block's bytes past the end of file are compared, as
  VMS's are. rms's `TestCompareWholeLastBlock` holds it: a file restored
  from b69.bck compares clean, and after only its bytes past the end of
  file are changed on the volume, its last block, and only that, is a
  difference. C03 stays a difference of the oracle (Decision 11).

### 2026-12-20 — The protection of a created directory (subtask 16)

- `makeDirectories` gives each directory a restore makes on the way to
  a file the protection the save set records for the file's directory
  (attribute 72, `DirProtection`), when the save set gives it
  (`backup.Attributes.Recorded`); under `/INTERCHANGE` the process's
  default less delete (subtask 7's); with none recorded, what the parent
  passes on (unconfirmed). The owner is still the parent's, as before.
  The oracle's C04 matches VMS, leaving C03, the permanent difference,
  the oracle's only one. The backup69 restore oracles (rms's
  `TestRestoreTreeOracle` among them) passed unchanged. USERS-GUIDE.md
  and HELP BACKUP say so. Test: rms's `TestRestoreDirectoryProtection`.

### 2026-12-20 — The documents and the close-out (subtask 12)

- USERS-GUIDE.md's BACKUP section: `/VERIFY` and `/INTERCHANGE` among
  the command qualifiers, the tape qualifiers, "Verifying",
  "Interchange", and "Bringing a save set in from the host" (its example
  run on govax: a save set copied in by COPY/BINARY, refused, repaired
  with SET FILE/ATTRIBUTE, and restored from); SET FILE/ATTRIBUTES in
  its SET FILE section; Appendix C's BACKUP item. HELP BACKUP says a
  save set on a volume is a file of fixed-length records and names the
  repair. DEVIATIONS.md had no BACKUP entry this phase touches: VMS's
  rules are followed, and govax's two extra lines after NOTSAVESET are
  in USERS-GUIDE.md's Appendix C. PLAN.md's index row, its summary, and
  the candidate entry; CLAUDE.md's phase list.
- The bck196 oracle's one remaining difference is C03, permanent
  (Decision 11).

## Where things stand

Done 2026-12-20. SET FILE/ATTRIBUTE as VMS 7.3-1's, every keyword;
BACKUP refusing a save set whose records VMS refuses, with VMS's
messages and govax's two lines naming the block size and the repair;
BACKUP/VERIFY and /INTERCHANGE; the tape qualifiers accepted on a disk
save set, BADQUAL and BUFFQUAL; /COMMENT after the verb; the recorded
command's blanks; the continued prompt without its NUL; the physical
device in "Written on"; listings to NL:; directory files saved by the
name pattern; created directories given the recorded protection; a
compare's whole last block held by a test. Held to `testdata/bck196`
by multitest's `TestBCK196Oracle`, whose only difference is C03 (a
file of VMS's own with stale bytes past its end of file). The BLISS-32
kit was installed on the simh VAX from save sets govax repacked.

The follow-up list:

- **Unconfirmed rules** (no probe case settles them): BUFFQUAL's,
  INVBLKSIZE's, and INVRECTYP's codes are govax's; `/COMMENT` given
  both after the verb and on the output takes the output's; `/VERIFY`
  leaves out a header-only (NOBACKUP) file; `/RELEASE_TAPE` is BADQUAL
  for every operation, not only a save; under `/INTERCHANGE` an
  `/OVERLAY` restore takes the overlaid file's own ACL away, as without
  it; a directory a restore creates for a file whose save set records
  no directory protection inherits from its parent.
- **The device in BACKUP's messages**: with the default on
  SYS$SYSDEVICE, govax's `/LOG` lines name files
  `SYS$SYSDEVICE:[KIT]TEXT.TXT;1`; which device name VMS's BACKUP shows
  there (the logical, `DUA0:`, or `_SIMVAX$DUA0:`) is a probe case.
- **TESTER** is gone from the author's rebuilt simh VAX; a probe that
  needs a second user recreates it first.

