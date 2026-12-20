# bck196: save sets from elsewhere

Phase 196's probe (`docs/planning/PHASE-196 - save sets from
elsewhere.md`, subtask 2): what VMS 7.1's BACKUP does with a save set
that came from somewhere else, and the BACKUP qualifiers a kit's
builder used.

- **Record attributes** (cases B). A save set copied in byte for byte
  (COPY/BINARY from the host, a probe's BINARY SEND, a download) is
  "undefined, maximum 512 bytes". Phase 69's round 2 saw VMS refuse one
  with NOTSAVESET (`testdata/backup69/round2`). These cases ask which
  attribute VMS checks. Copies of S.BCK, VMS's own save set of 32256-byte
  blocks, are given each record format (undefined, fixed, variable,
  stream_LF) with LRL and MRS right, wrong, and zero, then listed to NL:,
  so that only BACKUP's message and `$STATUS` show. B12 to B14 do the
  same with S8.BCK (8192-byte blocks). B15 and B16 restore and compare
  a "download", to see whether more than the listing refuses it.
- **SET FILE/ATTRIBUTE** (cases A): whether VMS 7.1 VAX has it (the
  DCL Dictionary 7.3-1 does; it came in 7.2, by recollection), and if
  it does, its messages for a repair, a keyword that isn't one, and a
  value too large.
- **A save set govax wrote** (cases C). G196.BCK is govax's save set of
  the same tree (8192-byte blocks, group size 10, its directories and
  A.TXT's ACL), sent byte for byte. C01 lists it as it arrives; C02
  gives it fixed 8192-byte records and lists it in full; C03 compares it
  with VMS's tree; C04 restores it, looks at the security of what came
  back, and compares B.DAT with VMS's.
- **/INTERCHANGE and /VERIFY** (cases D): a save of `[.T196...]*.TXT`
  without and with /INTERCHANGE (are the directories the search goes
  into saved, and the ACL?), /INTERCHANGE with the directories named,
  /VERIFY on a save and a restore and with /NEW_VERSION, each on a list,
  and /INTERCHANGE on a restore.
- **The recorded command** (cases E): a BACKUP typed on three lines
  with a quoted mixed-case /COMMENT, and one with runs of blanks, then
  listed to show the summary's command.
- **The tape qualifiers on a disk save set** (cases F): /LABEL,
  /[NO]ASSIST, /IGNORE=LABEL_PROCESSING and LABEL, /EXACT_ORDER,
  /RELEASE_TAPE, /BUFFER_COUNT, /REWIND, /NOREWIND, /DENSITY,
  /TAPE_EXPIRATION, /MEDIA_FORMAT, /INITIALIZE, one at a time, then
  BLS32047.A's command (the BLISS-32 kit's) with its qualifiers together.

## The files

- `bck196.probe` — the probe. It sends the procedures, FAT196's source,
  and G196.BCK (BINARY), and fetches VMS's save sets S.BCK, S8.BCK,
  D1.BCK to D4.BCK, E1.BCK, E2.BCK, and F20.BCK into `vax/` for govax's
  reader.
- `bck196.script` — the cases, at OPA0: as SYSTEM.
- `BCK196.COM` — the setup (S00): FAT196 assembled and linked, the
  symbols ST, U, and FAT196, the tree, and S.BCK and S8.BCK.
- `U196.COM` — the housekeeping: `U TREE` makes `[.T196...]` (A.TXT with
  an ACL entry, B.DAT of 300 lines, C.TXT and D.TXT in SUB1 and SUB2);
  `U FAT file r l m` runs FAT196 with record format r, LRL l, and MRS m;
  `U RAT file a` the record attributes byte; `U ZAP dir` deletes a tree.
- `FAT196.MAR` — FAT196, a foreign command: shows a file's record
  attributes (`#FAT before ...`, `#FAT after ...`) and changes those
  the global symbols FAT_RFM, FAT_RAT, FAT_LRL, and FAT_MRS give,
  through `$QIO` IO$_ACCESS and IO$_MODIFY with ATR$C_RECATTR on the
  file's ID. The record formats: 0 undefined, 1 fixed, 2 variable, 3
  VFC, 4 stream, 5 stream_LF, 6 stream_CR.
- `MKG196.COM` — makes G196.BCK at govax (not sent):
  `govax '@"testdata/bck196/MKG196.COM" "testdata/bck196"'`. The tree is
  made in `SYS$SYSDEVICE:[BCK196]` so that the save set names its files
  `[BCK196.T196...]`, as they are named in the probe's directory at VMS.
  G196.BCK's summary says it was written on `_node$SYS$SYSDEVICE:`, a
  logical name where VMS records the device: one of the phase's fixes.
- `G196.BCK` — the save set MKG196 made (govax 1.3-1783's BACKUP).

## Running it

```sh
govax probe --connection simh testdata/bck196
```

The run makes everything in the probe's directory on the exchange
volume, which is deleted afterwards. It changes nothing else on the
VAX. A dry run at govax (`--connection govax`, on a copy of this
directory, since it fetches into `vax/`) ran every case. The cases
govax can't do yet (/INTERCHANGE, /VERIFY, the tape qualifiers,
SET FILE/ATTRIBUTE, a listing to NL:) failed there as expected.

## VMS's answers

Run on the author's simh VAX (OpenVMS V7.1, BACKUP V6.2) on
2026-12-20: 52 cases, all run. `vax/bck196.capture` is the record and
`vax/*.bck` the save sets VMS made. The oracle is `internal/multitest`'s
`TestBCK196Oracle`, which runs the probe itself at govax.

- **SET FILE/ATTRIBUTE** (A). VMS 7.1 VAX has it. A repair says
  `%SET-I-MODIFIED, DUA1:[BCK196]A1.BCK;1 modified` and leaves
  `$STATUS` %X107781AB. A keyword that isn't one is DCL's
  `%DCL-W-IVKEYW` (%X00038060). `LRL:70000` is
  `%SET-E-SYNTAX, error parsing '70000'` (%X107710FA), and nothing is
  changed. `ORG:SEQ` with /LOG says MODIFIED.
- **Record attributes** (B). VMS's BACKUP reads only the record format
  and the record length (LRL, FAT$W_RSIZE). MRS is ignored: 0, 512, and
  the block size all read.
  - A record format other than fixed (undefined, variable, stream_LF):
    `%BACKUP-F-NOTSAVESET, DUA1:[BCK196]B01.BCK;1 is not a BACKUP save
    set` (%X10A38104), for a listing, a restore (B15), and a compare
    (B16) alike.
  - Fixed with LRL 0: `%BACKUP-F-OPENIN, error opening ... as input`,
    `-RMS-F-IRC, illegal record encountered; VBN or record number = 0`
    (%X10A3800C).
  - Fixed with LRL below the block size: `%BACKUP-E-INVBLKSIZE, invalid
    block size in save set`, then `%BACKUP-E-INVRECSIZ, invalid record
    size in save set` twice.
  - Fixed with LRL above the block size (B12): INVBLKSIZE, then
    `%BACKUP-E-INVRECTYP, invalid record type in save set`, INVRECSIZ,
    INVRECTYP, INVRECSIZ.
  - Both INVBLKSIZE forms leave %X10A382CA (message 0x1059, severity
    error; which of the three messages it is is unconfirmed).
- **A save set govax wrote** (C). As it arrives (undefined, 512) it is
  NOTSAVESET (C01). Given fixed 8192-byte records, VMS lists it (C02),
  restores it with A.TXT's ACL (C04), and DIFFERENCES finds B.DAT the
  same as VMS's. C03's compare reports `%BACKUP-E-VERIFYERR,
  verification error for block 40 of DUA1:[BCK196.T196]B.DAT;1`
  (%X10A38272): VMS's own B.DAT holds RMS's stale bytes after its end
  of file (byte 434 of block 40 on), where govax's file has zeros, and
  VMS's compare reads the whole last block. The record attributes are
  the same. The directories C04's restore created, BCK196.DIR and
  T196.DIR, took the protection the save set records for the files'
  directory, (RWE,RWE,RE,E), not their parent's.
- **/INTERCHANGE and /VERIFY** (D).
  - A save of `[.T196...]*.TXT` saves no directory file, with or
    without /INTERCHANGE (D01, D02): a directory file is saved only
    when the file name pattern matches it (D03, D04 save SUB1.DIR and
    SUB2.DIR).
  - /INTERCHANGE leaves out the ACL on a save (D02's save set has no
    ACLSEGMENT attribute) and on a restore (D09 restores D1.BCK's A.TXT
    without its ACL). D09's created directories got (RWE,RWE,RE,), not
    the recorded (RWE,RWE,RE,RWE).
  - /VERIFY on a save (D04): `%BACKUP-I-STARTVERIFY, starting
    verification pass`, then `%BACKUP-S-COMPARED, compared <file>` under
    /LOG for every file saved, directory files included. On a restore
    (D05), the files created are compared, not the directories. With
    /NEW_VERSION (D06), ;2 is created and ;1 compared, without error.
  - /VERIFY and /INTERCHANGE on a listing (D07, D08) are accepted and
    change nothing.
- **The recorded command** (E). E01, typed on three lines, records
  `BACKUP [.T196]A.TXT E1.BCK/SAVE_SET/BLOCK_SIZE=8192/COMMENT=Mixed
  Case,  two blanks, a "quote"`; E02 records
  `.../BLOCK_SIZE=8192/COMMENT=LOWER_CASE`. Runs of blanks become one,
  and blanks before a "/" go; quotes come off, a doubled quote is one,
  and text outside quotes is in upper case. The continuation prompt is
  written `<CR>_$ `, without the NUL DCL's `$ ` prompt has.
- **The tape qualifiers on a disk save set** (F). Accepted, and
  nothing said: /LABEL (on the output), /NOASSIST, /ASSIST,
  /IGNORE=LABEL_PROCESSING, /IGNORE=LABEL, and on the output /REWIND,
  /NOREWIND, /DENSITY=1600, /TAPE_EXPIRATION, /MEDIA_FORMAT=COMPACTION,
  and /INITIALIZE. /EXACT_ORDER after the verb is `%DCL-W-IVQLOC,
  invalid qualifier location - place after a parameter` (%X00038078):
  an output qualifier. /RELEASE_TAPE is `%BACKUP-F-BADQUAL, qualifier
  /RELEASE_TAPE is inconsistent with the operation type` (%X10A380EC).
  /BUFFER_COUNT=3 is `%BACKUP-I-BUFFQUAL, /BUFFER_COUNT qualifier
  obsolete - ignored`, and `$STATUS` stays %X10000001. F20, the kit's
  whole command with /COMMENT after the verb, /VERIFY, and
  /INTERCHANGE, was accepted.
- **Other.** The listing's buffer count follows the process's quotas
  (10 for 32256-byte blocks and 40 for 8192 in this run; Phase 69 saw
  8 and 32), so the oracle masks it. VMS's summary records the CPU ID
  register (040704D2) and the physical device (`_SIMVAX$DUA1:`).
