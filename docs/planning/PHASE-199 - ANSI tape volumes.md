# Phase 199 — ANSI volumes: labels, INITIALIZE, MOUNT, the tape ACP

**Status:** done 2026-12-20. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). This doc's survey, decisions, and subtasks were written when the
phase started, from the File Applications guide, the I/O manual, the DCL
Dictionary, tp197's capture and reels, and the code Phase 198 left.

## Goal

ANSI-labeled tapes as VMS writes and reads them: the labels
(`internal/ansilabel`), INITIALIZE and MOUNT of a labeled tape with
their qualifiers and checks, and the tape ACP's file functions
(IO$_CREATE, IO$_ACCESS, IO$_DEACCESS, IO$_ACPCONTROL's positioning), so
a program can make and find files on a tape by name (the author's items
2 to 4).

## Survey

### What the File Applications guide says (1.3.1)

- **Layout.** A volume is `VOL1 [VOL2] HDR1 HDR2 [HDR3 HDR4] TM data TM
  EOF1 EOF2 [EOF3 EOF4] TM`, one such file after another, and two tape
  marks after the last file's trailer labels: the logical end of the
  volume. A double tape mark after a file's header labels is an empty
  file section. "OpenVMS systems create an empty file when a volume is
  initialized." A file continued on the next volume ends with EOV labels
  instead of EOF labels (volume sets are Phase 200's).
- **Labels** are 80 characters of ANSI "a" characters. Other labels than
  VOL1, VOL2, HDR1 to HDR4, EOF1 to EOF4, and EOV1 to EOV4 are ignored on
  input.
- **VOL1**: the volume identifier (6 characters, upper case, padded with
  spaces), the accessibility character, the implementation identifier
  ("DECFILE11A", written only when a VOL2 is), the owner identifier (14
  characters). **VOL2** holds VMS's volume protection and owner UIC,
  written only when INITIALIZE or MOUNT is given a protection. The
  system and the owner always have read and write access.
- **HDR1**: the file identifier (the first 17 characters of the name,
  the rest in HDR4), the file-set identifier (the first volume's label),
  the file section and sequence numbers, the generation number and
  generation version (from the file's version: version = (generation −
  1) × 100 + generation version + 1, so generation = (version − 1)/100 +
  1 and generation version the remainder), the creation and expiration
  dates (`cyyddd`: c a space for 19yy, `0` for 20yy), the accessibility
  character, the block count (in the trailer labels), the implementation
  identifier. By default a file expires the day it is created. The first
  file's expiration date is the volume's. ANSI names are quoted
  (`"AB2&D""FgHI*k4""#-M";2`), doubled quotes standing for one.
- **HDR2**: the record format (F, D, or U for other), the block length
  and record length (5 digits each), the implementation-dependent field
  (position 16 a space when the RMS attributes are in HDR3; position 37
  the form control: `A` FORTRAN, `M` none, a space CR), and the buffer
  offset length (positions 51 and 52).
- **HDR3**: RMS's 32 bytes of record attributes as 64 hexadecimal
  characters. It isn't written for INITIALIZE's empty file nor on a
  volume mounted /NOHDR3. **HDR4**: the rest of a long name.
- **Trailer labels** repeat the header labels with EOF or EOV for HDR and
  the block count of the file section in EOF1 and EOV1.

### What VMS's tapes show (tp197's reels)

`first.tap`, INITIALIZE's: `VOL1FIRST1` (position 80 "3", no
implementation identifier, no VOL2), `HDR1` with a blank file identifier,
file set FIRST1, section 1, **sequence 0**, generation 1, version 0,
created and expiring `026354` (2026-12-20), block count 0, `DECFILE11A`;
`HDR2F0000000000` with `00` at 51; two tape marks; `EOF1` and `EOF2`
alike; two tape marks. `files.tap`, six files COPY wrote: HDR1 to HDR4
before each, EOF1 to EOF4 after, a single tape mark between, two after
the last. Their fields settle what the guide leaves out:

- HDR1's fields are at the X3.27 positions: identifier 5–21, file set
  22–27, section 28–31, sequence 32–35, generation 36–39, generation
  version 40–41, created 42–47, expires 48–53, accessibility 54, block
  count 55–60, system code 61–73.
- A file COPY gave no expiration date shows a space and `00000`, the long-named one
  its creation date (which of COPY's paths does which is Phase 200's).
- HDR2's form control is a space for CR, `M` for none; the record format
  D for variable and for Stream_LF (HDR3 carries the real one), U for
  undefined, F for fixed. Block length 02048, record length the file's
  maximum (00000 for INITIALIZE's file).
- **HDR3** is the 32 bytes as eight little-endian longwords, each in 8
  hexadecimal digits: `00C80202` is RTYPE 02 (variable), RATTRIB 02
  (CR), RSIZE %XC8. HIBLK is 0 and EFBLK 1 (high word first, as ODS-2
  keeps them) on every file.
- **HDR4**: position 5 a space, the rest of the name from 6 (62
  characters, so a name of 17 + 62 = 79), and at 68–69 two digits, the
  length of that rest (`06` for `ME.TXT`, `00` without).
- EOF1's block count is the data blocks: 1 for 2,048 bytes, 2 for 3,072
  written as 2,048 and 1,024.

### What VMS showed of INITIALIZE and MOUNT (tp197's I01, I02)

- INITIALIZE MUA0: FIRST1 of a blank reel: no output; the drive's
  operation count up 18 (from 26 to 44: D03's foreign mount left 24,
  its DISMOUNT/NOUNLOAD 2 more); DEVBUFSIZ 2048 again, DEVCHAR as D03's
  dismount left it (%X0C444021, record-oriented).
- MOUNT/NOASSIST MUA0: FIRST1: `%MOUNT-I-MOUNTED, FIRST1 mounted on
  _SIMVAX$MUA0:`. The drive: DEVCHAR %X0CCC4038 (mounted, allocated,
  directory-structured as never mounted, not record-oriented), DEVBUFSIZ
  2048, STS %X1C10, VPROT `SYSTEM=RWED, OWNER=RWED, GROUP=RWED,
  WORLD=RWED`, VOLNAM FIRST1, LOGVOLNAM `TAPE$FIRST1`, VOLNUMBER 1,
  REFCNT 2, TRANSCNT 1, MOUNTCNT 1, OPCNT up 13. SHOW DEVICE/FULL:
  "allocated, deallocate on dismount, mounted, file-oriented device",
  Dev Prot `S:RWPL,O:RWPL,G:RWPL,W:RWPL`, the volume rows (label
  `"FIRST1"`, relative volume 1, record size 0, transaction count 1,
  mount status Process, mount count 1, ACP process name `"MUA0AACP"`),
  the density, and "Volume status: beginning-of-tape, subject to mount
  verification, odd parity." The brief line: `Mounted alloc 0 FIRST1 0 1
  1`.
- DIRECTORY and DIRECTORY/FULL of the empty volume: `%DIRECT-W-NOFILES,
  no files found` (Phase 200's).
- MOUNT by a wrong label: `%MOUNT-F-INCVOLLABEL, incorrect volume label`;
  /OVERRIDE=IDENTIFICATION with no label mounts it.

### What the I/O manual says of the tape ACP (chapter 1)

- **IO$_CREATE** with IO$M_CREATE creates a file at the end of the
  volume set, or at BOT with FIB$V_REWIND ("any data currently on the
  tape is overwritten"), or at the current position with FIB$V_CURPOS
  ("if the tape is not positioned at the end of a file, FIB$V_CURPOS
  creates a file at the next file position"), the name (p2) written into
  the header labels, p5's attributes written, and with IO$M_ACCESS the
  file opened. Without IO$M_CREATE nothing happens.
- **IO$_ACCESS** looks a name up from the current position, or from BOT
  with FIB$V_REWIND; version 0 finds the first file of the name met;
  wildcards with FIB$V_WILD and FIB$L_WCC; negative versions aren't
  allowed. IO$M_CREATE creates what isn't found. p3 and p4 return the
  name found, p5 reads attributes. FIB$V_UPDATE positions a file opened
  for write at its start, clear at its end.
- **IO$_DEACCESS** closes the file: "trailer labels are written for a
  magnetic tape file that was opened for write". **IO$_MODIFY** "returns
  success, but no action is performed."
- **IO$_ACPCONTROL** with FIB$W_CNTRLFUNC: REWINDFIL, REWINDVOL, POSEND,
  NEXTVOL, SPACE (FIB$L_CNTRLVAL blocks, negative backward), CLSEREXCP.
  "These functions clear serious exceptions." The manual's example
  (MAGNETIC_TAPE.MAR) writes a file, SPACEs 0 blocks, reads it in
  reverse, and deaccesses it: "the magtape ACP does not allow the
  reading of a file that has been written until one of three events
  occurs: the file is deaccessed, rewound, or backspaced."
- **Attributes** a tape has: ATR$C_ASCNAME (the 17-character identifier
  on a tape), ATR$C_BLOCKSIZE, ATR$C_BUFFER_OFFSET, ATR$C_HDR1_ACC,
  ATR$C_RECATTR, ATR$C_USERLABEL, ATR$C_ENDLBLAST, and the dates.

### What the DCL Dictionary says (INITIALIZE, MOUNT)

- **INITIALIZE** of a tape: a label of up to 6 characters (quoted for
  "a" characters); VOLPRO needed but for a blank tape or one that allows
  the caller W access and wasn't protected; it always reads the volume
  first (VOLINV for a blank tape that can't be read). /DENSITY,
  /ERASE (a DSE first), /INTERCHANGE (no VOL2), /LABEL=(OWNER_IDENTIFIER:
  "14 characters", VOLUME_ACCESSIBILITY:"c"), /OVERRIDE=(ACCESSIBILITY,
  EXPIRATION, OWNER_IDENTIFIER), /OWNER_UIC (written only with a
  protection), /PROTECTION (the VMS label; only R and W count, S and O
  always RW).
- **MOUNT** of a tape: a label of 0 to 6 characters, the logical name
  `TAPE$label` by default; /BLOCKSIZE (2048 by default, 512 foreign;
  20 to 65,532 for RMS), /RECORDSIZE, /[NO]HDR3, /OVERRIDE=
  (ACCESSIBILITY, EXPIRATION, IDENTIFICATION, OWNER_IDENTIFIER, SETID),
  /OWNER_UIC, /PROTECTION, /[NO]UNLOAD, /[NO]WRITE, /INITIALIZE=
  CONTINUATION, /MULTI_VOLUME (foreign). The accessibility check: a
  volume written to ANSI version 3 needs /OVERRIDE=ACCESSIBILITY for any
  character but a space. VOLPRO or the volume's owner for /OVERRIDE=
  ACCESSIBILITY and EXPIRATION, /OWNER_UIC, /PROTECTION.
- `$MOUNT`'s tape items: MNT$_BLOCKSIZE, MNT$_RECORDSIZ, MNT$M_NOHDR3,
  MNT$M_NOLABEL, MNT$M_OVR_* flags.

### What govax has (Phases 197 and 198)

`tapeimage`; `rms.TapeUnit` (the drive: valid, density, BOT, EOF, EOT,
LOST, reads both ways, writes, marks, skips, rewind, unload, erase);
`rms.TapeMount`, the foreign mount only; corevms's magtape driver, whose
READVBLK and WRITEVBLK are logical functions on a foreign tape and refused
on a labeled one; MOUNT/FOREIGN and DISMOUNT of a tape
(`dclcmd/tapemount.go`), MOUNT without /FOREIGN reading the first block
(NOTLABELMT, or ILLOPT for a VOL1 reel); INITIALIZE of a tape drive
refused (INITFAIL). The disk ACP's $QIO decoding (`diskdriver.go`: the
FIB, attribute lists, result names) and rms's ACP (`rms/acp*.go`) are
the pattern.

### What the manuals and tp197 leave to ans199

VOL2's layout and VOL1's owner field with a protection; who may
INITIALIZE and MOUNT a protected volume, and the messages; the
accessibility and owner identifier checks and their messages; the
expiration check (`FILNOTEXP`?) and where it is made (INITIALIZE, MOUNT
/OVERRIDE=EXPIRATION, a create over an unexpired file); /BLOCKSIZE's
lower bound (ILLANSIBS says 18); MOUNT/NOHDR3's labels; the tape ACP's
file IDs, statuses, and result names; what a read past a file's end
returns; reading a file being written; a create in the middle of a
volume (what it overwrites); ACPCONTROL's statuses and positions; the
attributes a tape file gives (RECATTR from HDR2 when there's no HDR3,
ASCNAME, the dates); the operation counts.

## Decisions

The program's are Phase 197's Part B. This phase's own:

1. **`internal/ansilabel` is a leaf** (Part B, Decision 7): a type per
   label kind (Volume1, Volume2, Header1, Header2, Header3, Header4, the
   trailer labels being headers with another kind), each parsed from and
   formatted to 80 bytes; Julian dates; versions and generations; ANSI
   and VMS file names. It is held to Survey 2's rules: every field read
   from a fixed position of a record checked to be 80 bytes, numbers
   parsed digit by digit, a fuzz test. HDR3 is its 32 bytes, encoded as
   tp197 shows; what they mean is RMS's (Phase 200).
2. **The labeled volume is rms's** (Part B, Decision 7): a labeled
   mount is a `TapeMount` with its VOL1 and VOL2 (`rms/tapevolume.go`);
   INITIALIZE's labels are written there; the tape ACP
   (`rms/tapeacp.go`) is a file on a channel over the unit, which knows
   the tape by files: which file the tape is in or before, whether in its
   header labels, data, or trailer labels. Corevms's tape driver decodes
   the ACP's `$QIO`s, as its disk driver does, and calls rms.
3. **The manual first, the probe to settle**, as in Phase 198: where
   neither the manuals nor tp197 says, govax makes the likeliest choice,
   logged as unconfirmed, until ans199's run. Those choices are made in
   the subtasks and listed in the progress log.
4. **VOL2 and the owner field** (unconfirmed until ans199): INITIALIZE
   /PROTECTION writes VOL2 (positions 5–12 the owner UIC and 13–16 the
   protection mask, each in hexadecimal), VOL1's implementation
   identifier `DECFILE11A`, and position 80 `3`; /INTERCHANGE writes no VOL2. MOUNT reads the same.
   These are govax's own until the probe shows VMS's. *ans199 showed
   VMS's otherwise* (VOL1 and HDR1 accessibility `1`, label version `4`,
   `VOL2D%C000200A00200` for one protection and owner); ans199b showed
   what it encodes, and govax writes and reads it so (subtask 8).
   *(Resolved in subtask 8.)*
5. **The labeled mount's device record** is tp197's I02: DEVCHAR as
   never mounted with MNT and ALL (DIR and SDI kept, REC clear),
   DEVBUFSIZ 2048 or /BLOCKSIZE, the volume's protection (all RWED
   without a VOL2), VOLNAM the label, `TAPE$label` defined in the job's
   table, relative volume 1, ACP process name `MUA0AACP`, "subject to
   mount verification", 13 operations.
6. **The ACP's file ID** is (file sequence number, file section number,
   relative volume number) (unconfirmed), so that IO$_ACCESS's FID names
   a file on the tape as a disk's names a header.
7. **Volume sets are Phase 200's**: EOT on a labeled tape's write,
   EOV labels, NEXTVOL, the next volume's mount, /INITIALIZE=
   CONTINUATION. Until then the ACP writes on past EOT as the driver does,
   and NEXTVOL is refused (SS$_ILLIOFUNC, unconfirmed).
8. **No user labels**: ATR$C_USERLABEL and ATR$C_ENDLBLAST are
   SS$_BADATTRIB, as IO$_MODIFY's are, until a probe asks for them.

## Subtasks

1. **`internal/ansilabel`**, a leaf: VOL1, VOL2, HDR1 to HDR4 (EOF and
   EOV as their trailers), read and written; Julian dates (`cyyddd`);
   generation and version numbers both ways; ANSI and VMS file names (17
   characters, the quoted forms, HDR4); HDR2's fields and its
   implementation-dependent field; HDR3's 32 bytes as tp197 shows them;
   VOL2's owner and protection (Decision 4). Held to tp197's reels. A
   fuzz test. (done 2026-12-20)
2. **INITIALIZE of a tape** (`rms/tapevolume.go`, `dclcmd`): the volume
   read first (VOL1 and the first HDR1: protection, owner, accessibility,
   the first file's expiration, /OVERRIDE), VOLPRO's rule, the labels
   and the empty file written as tp197's first.tap, /DENSITY, /ERASE,
   /INTERCHANGE, /LABEL=(OWNER_IDENTIFIER, VOLUME_ACCESSIBILITY),
   /PROTECTION and /OWNER_UIC (VOL2), the drive's protection, `$INIT_VOL`
   untouched (a candidate phase). (done 2026-12-20)
3. **MOUNT of a labeled tape**: the labels read and checked
   (INCVOLLABEL, NOVOLACC for accessibility, VOLOERR for the owner
   identifier, the protection), /OVERRIDE=(ACCESSIBILITY, EXPIRATION,
   IDENTIFICATION, OWNER_IDENTIFIER), /BLOCKSIZE (ILLANSIBS),
   /RECORDSIZE, /[NO]HDR3, /PROTECTION, /OWNER_UIC, /[NO]UNLOAD,
   /[NO]WRITE; `$MOUNT`'s tape items; DISMOUNT; SHOW DEVICE (brief and
   /FULL), `F$GETDVI`, and CONTAINER SHOW of a mounted tape (Decision 5). (done 2026-12-20)
4. **The tape ACP's file functions** (`rms/tapeacp.go`,
   `corevms/tapeacp.go`): IO$_CREATE (at the end of the volume, at BOT
   with FIB$V_REWIND, at FIB$V_CURPOS), IO$_ACCESS (a name, wildcards,
   version 0, FIB$V_REWIND, IO$M_CREATE), READVBLK and WRITEVBLK within a
   file section, IO$_DEACCESS's trailer labels, IO$_MODIFY (a no-op),
   the attributes read and written, the expiration check on a create. (done 2026-12-20)
5. **IO$_ACPCONTROL's tape functions**: REWINDFIL, REWINDVOL, POSEND,
   SPACE, CLSEREXCP; NEXTVOL refused (Decision 7). (done 2026-12-20)
6. **The probe ans199**: ANS199.MAR, a program that takes the ACP's
   functions a line at a time (as DRV198 takes the driver's) and writes
   R0, the IOSB, the FIB's fields, result names, and attributes; the
   script's cases for INITIALIZE, MOUNT, DISMOUNT, and the ACP on blank
   reels and fixtures; run at govax first, then on simh by the author. (done 2026-12-20)
7. **`TestANS199Oracle`**: the captures and the reels held byte for
   byte, and the code brought to what VMS did. (done 2026-12-20)
8. **The probe ans199b, VOL2**: INITIALIZE/PROTECTION with several
   protections and owners, its labels read back, to learn VMS's
   encoding of VOL2 and of VOL1's and HDR1's accessibility on a
   protected volume; then govax's INITIALIZE writes them and MOUNT reads
   them (prot.tap's records out of `ans199ReelDiffer`). (done 2026-12-20)
9. **The documents**: USERS-GUIDE.md (INITIALIZE and MOUNT of a labeled
   tape), HELP, VAX-VMS-INTERNALS.md's tape section, MACRO32-MANUAL.md
   if an example fits, the ans199 README, PLAN.md. (done 2026-12-20)

## Probe

`ans199`, run on the author's simh VAX by `govax probe` (Phase 197,
subtask 6); its captures and its `.tap` files are committed in
`testdata/ans199`, and its oracle compares both (Phase 197, Decision
11). As in Phase 198, it is written after the code it tests has a first
form from the manuals, so that it runs at govax before the author runs
it on simh.

## Where things stand

Done 2026-12-20. ANSI labeled tapes are written and read as VMS 7.1
does: INITIALIZE, MOUNT, and the tape ACP's file and positioning
functions, held to ans199 and ans199b by `TestANS199Oracle` and
`TestANS199bProbe`, every case and reel record matching. The follow-ups:

- **RMS and DCL on a labeled tape** (COPY, DIRECTORY, TYPE, `$CREATE`,
  `$OPEN`, records in blocks): Phase 200.
- **Volume sets** (EOT on a labeled tape, EOV labels, NEXTVOL, the next
  reel's mount, /INITIALIZE=CONTINUATION; Decision 7): Phase 200.
- **User labels** (ATR$C_USERLABEL, ATR$C_ENDLBLAST; Decision 8): only
  when a probe or a program asks for them.
- **Unconfirmed**: the HDR1 accessibility `1` of the ACP's own files on
  a protected volume; whether an accessibility-locked volume mounted
  /OVERRIDE=ACCESSIBILITY skips VOL2's access check; the order of
  INITIALIZE's and MOUNT's checks; which privileges pass INITIALIZE's
  NOBYPASS; that the ACP's file ID is (sequence, section, relative
  volume) (Decision 6). A later tape probe can settle each.
- **A MACRO-32 example** of the ACP's functions: left out of
  MACRO32-MANUAL.md, since Phase 200's RMS is how a program would
  use a tape's files; an RMS example belongs there after it.

## Progress log

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.

### 2026-12-20 (the phase starts)

- Read the File Applications guide's 1.3.1, the I/O manual's chapter 1
  (the ACP functions on a tape, Table 1.15, MAGNETIC_TAPE.MAR), the DCL
  Dictionary's INITIALIZE and MOUNT, tp197's I01 and I02, and its reels
  `first.tap` and `files.tap` field by field. Wrote the survey,
  Decisions 1 to 8, and the subtasks, revised from the draft: the
  probe comes after the code's first form (subtask 6), as in Phase 198,
  and its oracle is a subtask of its own.
- Subtask 1: `internal/ansilabel`, a leaf (`TestLeaf`). `Volume1`,
  `Volume2` (Decision 4's layout, govax's own), `Header1` to `Header4`
  (a `Kind` of HDR, EOF, or EOV, so the trailers share the types), each
  with `Format` (80 bytes) and `ParseX`; `Parse` and `Identify` for any
  record (`ErrSize`, `ErrUnknown` for a label VMS ignores, `FieldError`
  for a malformed field; a blank numeric field is 0). `Date` (the
  `cyyddd` form both ways, no date as a space and five zeros, leap
  years, `DateOf`, `Time`, `Before`); `Version` and `Generation` (the
  guide's formula inverted exactly, unconfirmed past version 1, since
  the guide's words for the inverse don't invert it); `SplitName`,
  `JoinName` (17 + 62 characters), `IsVMSName`, `ParseFileSpec` (VMS
  names with wildcards, quoted ANSI names of up to 17 characters with
  doubled quotation marks, a quoted VMS name taken as one, versions
  `;n`, `.n`, `;*`), `QuoteName`, and `SpecOf`, the name the ACP gives
  back (`NAME.TYPE;v`, `NAME.;v` without a type, `"ANSI";v`;
  unconfirmed). HDR3 is its 32 bytes as eight little-endian longwords in
  hexadecimal; HDR4 a space, the rest of the name, and its length at 68.
  Tests: every label on tp197's `first.tap` and `files.tap` parsed and
  formatted back byte for byte; INITIALIZE's labels written from fields;
  the files' names, block counts, record formats, and attributes; the
  guide's name examples (its `#` is a space); `FuzzParse` and
  `FuzzFileSpec`. The round trip found that INITIALIZE's empty file has
  **file sequence number 0**, where the guide implies 1 (COPY's first
  file on files.tap is 1).
- Subtask 2: INITIALIZE of a tape. `rms/tapevolume.go`:
  `ReadTapeLabels` (the reel acknowledged and rewound, its VOL1, a VOL2,
  and the first HDR1 read, other labels passed over, a blank reel's
  first read meeting the end of the data; rewound after) and
  `InitializeTape` (VOL1, VOL2 unless /INTERCHANGE, the empty file:
  HDR1 with sequence 0 expiring today, HDR2 F 0 0, two tape marks,
  EOF1, EOF2, two tape marks; an erase first for /ERASE; rewound),
  which writes tp197's `first.tap` byte for byte
  (`TestInitializeTapeAsVMS`). `dclcmd/tapeinit.go`: INITIALIZE of a
  tape drive (`InitializeDevice` takes `InitializeOptions` now, and
  CONSOLE.DCL's INITIALIZE its tape qualifiers, the label parameter
  renamed VOLUME_LABEL to free /LABEL): MTLBLLONG for a label over 6,
  the drive's protection (INIT-F-NOPRIV), WRITLCK, /DENSITY checked as
  MOUNT's, /LABEL's OWNER_IDENTIFIER and VOLUME_ACCESSIBILITY,
  /PROTECTION (the categories left out from the process's default
  protection, S and O always given RW) with /OWNER_UIC (the caller's
  UIC by default); 18 operations (tp197: 26 to 44); the drive's buffer
  size 2048 again (`TestTapeInitializeAfterForeign`). The volume read
  first unless /OVERRIDE=(ACCESSIBILITY,EXPIRATION): an accessibility
  character needs /OVERRIDE=ACCESSIBILITY (INIT-F-NOVOLACC); a VOL2
  the caller doesn't own, whose protection doesn't give write, needs
  VOLPRO (INIT-F-NOVOLPRO); a first file expiring after today needs
  /OVERRIDE=EXPIRATION (INIT-F-FILNOTEXP); those overrides need VOLPRO
  or the volume's ownership. *Unconfirmed*, for ans199: the three new
  INIT messages (`INIT_NOVOLACC`, `INIT_FILNOTEXP`, `INIT_MTLBLLONG`)
  and their order; the owner identifier, which govax never checks; an
  unlabeled reel needing nothing; /ERASE's operations; whether the
  overrides' privilege is asked when they aren't needed. HELP
  INITIALIZE's new Tapes subtopic tells it. Tests: dclcmd's
  `TestTapeInitialize`, `TestTapeInitializeQualifiers`,
  `TestTapeInitializeExpiration`; rms's `TestInitializeTapeProtected`,
  `TestReadTapeLabels`.
- Subtask 3: MOUNT of a labeled tape (`dclcmd/tapelabeled.go`). Without
  /FOREIGN, MOUNT reads the reel's labels (`ReadTapeLabels`): no VOL1 is
  NOTLABELMT; the label given must be VOL1's, exactly, or INCVOLLABEL
  (no VOLIDENT line, as tp197's I02), unless /OVERRIDE=IDENTIFICATION;
  /OVERRIDE=ACCESSIBILITY and EXPIRATION, /OWNER_UIC, and /PROTECTION
  need VOLPRO or the volume's ownership (NOPRIV); VOL1's accessibility
  character needs /OVERRIDE=ACCESSIBILITY (`MOUNT_ACCERR`); VOL2's
  protection needs read access (`MOUNT_NOVOLACC`), and without write
  access the mount is write-locked. `rms.TapeMount` keeps the labeled
  mount (`MountTapeLabeled`, `Labeled`): VOL1, the protection and owner
  (VOL2's or MOUNT's), the block and record sizes, NoHDR3, and
  OverrideExpiration, for the ACP. The drive's record is tp197's I02's
  (`TestTapeMountLabeledVolume`): DEVCHAR %X0CCC4038, DEVBUFSIZ 2048 or
  /BLOCKSIZE (ILLANSIBS under 18, SZTOOBIG over 65,534), RECSIZ
  /RECORDSIZE (BADPARAM over the block size), VPROT the volume's, VOLNAM
  and `TAPE$label`, 13 operations; DISMOUNT leaves DEVCHAR %X0C444038,
  as F03. SHOW DEVICE/FULL says "mounted", relative volume 1, ACP
  process name `"MUA0AACP"` (`tapeACPName`), and "subject to mount
  verification"; the brief line has no second line but "wrtlck";
  `$GETDVI`'s VPROT is the volume's; CONTAINER SHOW names a mounted
  tape's label and says "mounted". A tape is the job's own in a
  single-user session too (VMOUNT.PLI's `IS_TAPE`, `mountCommand`), and
  a labeled tape's MOUNT asks for a label as a disk's does
  (`MountNeedsLabel`, VMOUNT.PLI's `IS_DRIVE`; `$MOUNT` without one is
  BADPARAM). New: CONSOLE.DCL's MOUNT /RECORDSIZE and /[NO]HDR3,
  VMOUNT.PLI's MNT$_RECORDSIZ and MNT$M_NOHDR3, `MountItems.RecordSize`;
  `$MOUNT` takes BLOCKSIZE, RECORDSIZ, and DENSITY for any tape drive,
  and its OVR_ACCESS, OVR_EXP, OVR_VOLO, and OVR_SETID flags reach the
  engine as /OVERRIDE's keywords (only IDENT and LOCK did). A foreign
  mount takes /RECORDSIZE too. HELP MOUNT has a Tapes subtopic, /HDR3,
  /RECORDSIZE, and example 5. A labeled mount of an empty drive waits
  for a reel, as a foreign one does. VMOUNT.PLI asks a drive's class
  only when no container is given, since asking makes an unnamed drive
  an empty RX50 (`TestDeviceSecurity` caught it). *Unconfirmed*, for
  ans199: the order of the checks; ACCERR, NOVOLACC, ILLANSIBS as the
  statuses, at severity F; NOPRIV for the overrides and their privilege
  rule on a private mount; a VOL2 without write access write-locking the
  mount; /SYSTEM, /GROUP, /SHARE ILLOPT and /QUOTA CONFQUAL; the label
  prompt for a tape; the operations of a refused labeled mount (12);
  RECSIZ from /RECORDSIZE; the wait for a reel; the ACP name for other
  units; "subject to mount verification"'s place among "write-locked"
  and "position lost"; "wrtlck" on the brief line; the owner identifier
  never checked. Tests: dclcmd's `TestTapeMountLabeledVolume`,
  `TestTapeMountLabeledQualifiers`, `TestTapeMountLabeledProtection`;
  mountrtl's `TestMountServiceLabeledTape`.
- Subtask 4: the tape ACP's file functions. `rms/tapeacp.go`: the ACP
  keeps only the file the tape is at or before and the file accessed
  (one a volume, as VMS's magtape ACP allows), and finds the k-th file's
  header labels from BOT each time: past the volume labels for the
  first, past 3(k-1) tape marks otherwise, counted record by record
  (`skipMarks`), since the drive's file skip stops at two marks in a
  row, which INITIALIZE's empty file's data is. `TapeACPLookup` (a name,
  VMS or quoted ANSI, version 0 the first met, wildcards and their
  context, or an ID; from the current position on to the end and then
  round from the beginning, or from BOT with FIB$V_REWIND; INITIALIZE's
  empty file never matches), `TapeACPAccess` (a read, or a write over
  the data with FIB$V_UPDATE or after its end, the block count from its
  EOF1; the expiration check), `TapeACPCreate` (at the end of the
  volume, in place of INITIALIZE's empty file when it is all there is,
  at BOT with FIB$V_REWIND, at the current position with FIB$V_CURPOS;
  the expiration check of the file there; the sequence number one past
  the file before's), `TapeFile`'s `Read` (ENDOFFILE at the mark and
  after), `Write`, and `Deaccess` (a written file's trailers, EOF1 with
  its block count and copies of its other headers, the volume's two
  closing marks, the tape left between them), and the attributes (HDR3,
  or made from HDR2; the dates). A new file's labels are VMS's: HDR1
  with the volume's label as its file set, VMS's system code, no
  expiration date unless the attributes give one; HDR2 from the record
  attributes (F with the record size, D with the largest record plus
  4 or the block size, U with 512; A, space, or M for the carriage
  control); HDR3 the record attributes with no allocation (end of file
  block 1, byte 0); HDR4 for every file. `TestTapeACPWritesAsVMS`
  creates tp197's six files again from files.tap's names, attributes,
  and blocks on a volume INITIALIZE wrote the same day, and gets VMS's
  reel byte for byte. `corevms/tapeacp.go`: IO$_ACCESS, IO$_CREATE,
  IO$_DEACCESS, IO$_MODIFY (success, nothing done), and READVBLK and
  WRITEVBLK of the channel's file on a labeled tape (`channel.tape`,
  closed by $DASSGN), the FIB's REWIND, CURPOS, UPDATE, WRITE, and WILD
  with FIB$L_WCC, result names through p3 and p4, attributes through
  p5 with the disk's lists; statuses FILNOTEXP, NOSUCHFILE, ENDOFFILE,
  ACCONFLICT, BADFILENAME, ILLIOFUNC for a read of a file being written
  and for any ACP function on a tape mounted foreign, DEVNOTMOUNT
  without a mount. Found on the way: INITIALIZE's date took
  `vmsdef.GoTime`'s wall-clock fields as UTC and converted them to local
  time, a day early west of UTC in the evening; fixed, as in the ACP.
  *Unconfirmed*, for ans199: the lookup's wrap round; every status but
  ENDOFFILE; the file ID; HDR2 for undefined records (512) and for
  stream ones; the expiration check of only the file at the create's
  place; /NOHDR3 leaving out HDR3 and a short name's HDR4; HDR1's
  accessibility never checked; IO$_DEACCESS's attributes ignored; where
  a read file leaves the tape; the tape-only attributes (ATR$C_BLOCKSIZE
  and the rest) BADATTRIB. Tests: rms's `TestTapeACPWritesAsVMS`,
  `TestTapeACPReads`, `TestTapeACPCreates`; corevms's
  `TestTapeACPFunctions`, `TestTapeACPForeign`.
- Subtask 5: IO$_ACPCONTROL's tape functions. `rms/tapecontrol.go`:
  REWINDFIL (the file accessed back to its first block; with none, the
  tape at the current file's header labels), REWINDVOL (BOT, the first
  file the current position's), POSEND (between the two tape marks that
  end the volume, where a create at FIB$V_CURPOS adds a file; on a
  volume INITIALIZE wrote, at its empty file, which the create
  replaces), SPACE (the accessed file's blocks, both ways, stopping at
  its edges), CLSEREXCP (nothing to clear: govax's drive keeps no
  serious exception). A file written can't be read until it is
  deaccessed, rewound, or spaced (the manual's rule): `TapeFile`'s
  `writing` became `trailed`, true when the trailers on the tape are
  the file's, so a rewind or space of a file written first writes its
  trailers and comes back to the end of its data, and IO$_DEACCESS
  afterwards writes nothing (a write after a space back writes from
  there, and the trailers come at IO$_DEACCESS); a file opened for
  writing and not written gets no new trailers at IO$_DEACCESS (before,
  one opened with FIB$V_UPDATE lost its data). `corevms/tapecontrol.go`:
  the functions by FIB$W_CNTRLFUNC, FIB$L_CNTRLVAL signed, the blocks
  spaced in the IOSB's second word; NEXTVOL SS$_ILLIOFUNC (Decision 7).
  *Unconfirmed*, for ans199: SS$_ACCONFLICT for REWINDVOL and POSEND with
  a file accessed; SS$_FILNOTACC for SPACE with none; SS$_ENDOFFILE and
  the count for a space stopped at the file's edge; REWINDFIL with no
  file accessed; SS$_BADPARAM for the disk's functions on a tape; the
  count's sign. Tests: rms's `TestTapeACPSpace`,
  `TestTapeACPSpaceThenWrite`, `TestTapeACPPositions`; corevms's
  `TestTapeACPControl`.
- Subtask 6: the probe `testdata/ans199` (its README has the files, the
  reels, and the cases): ANS199.MAR, the ACP's functions a command at a
  time; ANS199D.COM, a drive's look; four reels (SCRATCH blank in MUA0:,
  FILES tp197's files.tap write-locked in MUA1:, PROT and ACCESS blank in
  MUA2: and MUA3:); 24 cases: INITIALIZE, MOUNT and its qualifiers, the
  ACP on SCRATCH (A01 to A11), on FILES (F01), a protected volume as a
  stranger, a group member, and the owner (P01 to P03), an owner
  identifier and an accessibility character (C01). All 24 passed at
  govax. The first run at govax found a gap: govax had no SET UIC, which
  the P and C cases use to be someone else (VMS 7.3-1's DCL Dictionary
  lists it as obsolete; the simh VAX's 7.1 has it). Now it does
  (`dclcmd/setuic.go`, CMKRNL by `CommandPrivilege("SET UIC")`,
  `corevms.SetProcessUIC`, the process's group table following; HELP
  SET UIC; USERS-GUIDE.md's protection section), held by dclcmd's
  `TestSetUIC` and probed by case S02. Fixing it found a defect: the
  rights database named the process's current UIC after its username,
  ahead of the authorization file's identifiers, so after SET UIC
  [300,300] F$USER said [SYSTEM]; the process's own entry is now the
  last, for an account the file lacks. *Unconfirmed*, for S02: SET UIC's
  status (%X10000001, as SET PROCESS), its messages for an unknown
  identifier (NOSUCHID) and a bad UIC, and SS$_NOPRIV without CMKRNL.
- The author's first simh run of ans199 (README.md, "The first run"):
  S00 to A03 ran, and A04 stopped simh, whose TQ failed when the ACP,
  looking up a file ID past the last file, spaced off the end of the
  data (the defect drv198 met; that lookup is gone). Before it, VMS
  refused every IO$_ACCESS ANS199 issued, and every IO$_CREATE with
  IO$M_ACCESS, with SS$_BADPARAM; a CREATE without a version was
  SS$_BADFILEVER; `CREATE F.DAT;7`, with neither, worked and returned
  no result name. ANS199 gained RESULT, ATRS, and FIBLEN, which leave
  out the result name's arguments, the attribute list, and the FIB's
  tail, and the new case B01 bisects with them; it runs alone first.
- The author's second simh run, B01 alone: every lookup was BADPARAM
  even without the result name, the attribute list, or the FIB past its
  file ID, so none of those is the cause; DEACCESS with no FIB was
  SS$_INSFARG (govax must refuse it the same way), and the create after
  it, with the file still open, spaced simh off the end. ANS199's
  DEACCESS passes the FIB, it gained /NOWRITE, /FINDFID, and DID, and
  B01 now tries the FIB's access bits and the lookup's forms. The first
  run's reel also showed version 7 written as generation 1, version 06,
  and an empty file's HDR3 with end-of-file block 0 (both for subtask
  7).
- The author's third simh run, B01 alone, found the BADPARAM: a lookup
  or open by name needs a nonzero FIB$W_DID; with (4,4,0) it worked and
  gave the result name. A lookup by file ID needs FIB$M_FINDFID
  (NOSUCHFILE without it, after going to the file, which is how the
  first run's file ID 3 crashed simh) and gives no result name; a create
  needs a version (BADFILEVER) and IO$M_ACCESS needs FIB$M_WRITE
  (BADPARAM); the IOSB's second longword is 0; record attributes gain
  FAT$M_NOSPAN; no expiration date means the creation date. ANS199
  starts with the directory ID (4,4,0), the A cases' creates give a
  version and FIB$M_WRITE, and the whole probe is ready for the
  author's run.
- The author's fourth run, the first of the whole probe, ended without
  a failure; `testdata/ans199/vax/first.capture` keeps it. The rules it
  showed are in the probe's README ("The fourth run"): versions required
  in lookups, the directory ID choosing a lookup by name, WCC left 1,
  R0's FILNOTACC, NOPRIV, and FILALRACC, the device's owner and
  protection from the volume, MOUNT's NOPRIV and FILACCERR. Most of A05
  to A11 met BADFILEVER, their names having no version, so the names now
  have versions, ANS199 shows the directory ID, and the probe is ready
  for a second whole run, whose capture the oracle will read.
- The author's fifth run, the second whole one, also ended without a
  failure; its capture and reels are the oracle's (README.md, "The
  fifth run"). Subtask 7 brought govax to it:
  - *Lookups* (`rms.TapeLookup`, `corevms/tapeacp.go`): the FIB's
    directory ID chooses a lookup by name (nonzero) or by file ID (0; a
    name with it is BADPARAM); a name needs a version (BADFILEVER), `;0`
    any, a negative one none; a wildcard without FIB$M_WILD, or no name,
    is BADFILENAME, each found only against a file (an empty volume's
    lookup is NOSUCHFILE); a wild lookup leaves WCC 1 and goes on after
    the current file, ending in NOMOREFILES with the file ID and WCC
    cleared, a plain one WCC 0; by file ID forward only, FINDFID over
    the tape; by name without REWIND wrapping round; the result name
    only for a lookup by name.
  - *Creates*: a version required; IO$M_ACCESS without FIB$M_WRITE is
    BADPARAM; no expiration check; no RECATTR means fixed, carriage
    return, records of the block size; HDR3 the attributes as given;
    HDR1's expiration the creation date unless the list gives
    ATR$C_EXPDATE (`TapeCreate.Expiration`: RMS's files on tp197's reel
    carry its 0); /NOHDR3 no HDR3 and no HDR4, the result name whole; a
    write-locked volume WRITLCK with the name stored; IO$_ACCESS!
    IO$M_CREATE SS$_CREATED, HDR1 without dates, undefined records of
    the block size; HDR2's record length for undefined records the
    largest record, else the block size.
  - *Attributes* (`corevms/tapeattr.go`, a table of its own beside the
    disk's): FAT$M_NOSPAN added; from HDR2 without an HDR3;
    ATR$C_BLOCKSIZE, HDR1_ACC, BUFFER_OFFSET, UIC, FPRO, FILNAM;
    USERLABEL and ENDLBLAST BADATTRIB after the lookup's stores.
  - *R0 and the IOSB*: DEVNOTMOUNT, FILALRACC, FILNOTACC, NOPRIV in R0
    as the README lists; DEACCESS without a FIB INSFARG; the ACP's
    IOSBs' second longword 0 (reads and writes keep the device's);
    MODIFY clearing the file and directory IDs, DEACCESS storing the
    file ID with relative volume 0.
  - *Control functions*: REWINDVOL and POSEND with a file open
    FILALRACC; SPACE's ENDOFFILE and BEGOFFILE, no count on failure;
    NEXTVOL and REWINDFIL with no file FILNOTACC.
  - *MOUNT and INITIALIZE*: /BLOCKSIZE up to 65,535; /QUOTA ILLOPT;
    /FOREIGN of a labeled reel keeps its label and TAPE$label; SET UIC's
    `$STATUS` CLI$_NORMAL; FILACCERR for an accessibility character
    (MOUNT and INITIALIZE, even SYSTEM's INITIALIZE),
    /OVERRIDE=ACCESSIBILITY without privileges; a stranger's MOUNT of a
    protected volume NOPRIV, INITIALIZE over it NOBYPASS; the drive's
    owner UIC and protection the volume's while it is mounted, execute
    and delete granted with VOL2's, /PROTECTION's as given,
    /OWNER_UIC's owner. MOUNT_ACCERR, MOUNT_NOVOLACC, and INIT_NOVOLACC
    are gone, for MOUNT_FILACCERR, INIT_FILACCERR, and INIT_NOBYPASS.
  - *Unconfirmed*: the values of MOUNT_FILACCERR, INIT_FILACCERR, and
    INIT_NOBYPASS (SS$'s under each facility; the capture shows only the
    texts); which privileges pass INITIALIZE over a protected volume
    (VOLPRO and BYPASS); that the drive's profile returns at DISMOUNT
    (it is the mount's, never stored on the device); the order of
    MOUNT's checks.
  - The oracle (multitest's `TestANS199Oracle`) compares every case
    and the reels record by record; `ans199ReelDiffer` lists prot.tap's
    VOL1, VOL2, HDR1, and EOF1, VMS's protected labels, for subtask 8.
    The rms and corevms tests follow the new rules; drv198's and
    tp197's oracles still pass. The full run's one failure,
    `TestWeb180Oracle`'s login timeout, passed alone (FLAKY-TESTS.md).
- Subtask 8's probe, `testdata/ans199b`: fourteen blank reels in
  MUA0: in turn, each initialized with a different /PROTECTION and
  /OWNER_UIC (every access alone, each category alone, owners [1,4],
  [377,1], and [37776,123456], an owner without a protection, an
  accessibility character, and the owner from SET UIC), mounted, its
  `OWNUIC` and `VPROT` written, and brought back to `vax/`, where its
  labels can be read. Multitest's `TestANS199bProbe` runs it at govax,
  in a system set up as ans199's (`newANS199System`, which
  `TestANS199Oracle` now shares), and passes; the comparison with VMS's
  run follows the author's run.
- The author's run of ans199b ended without a failure (its README, "The
  run"). VOL2 is `D%C` and two six-character fields, the world's access
  with the owner's group and the group's access with the owner's member:
  the number in six octal digits, the first offset by `0` (no read) or
  `A` (read), and a blank field for a category that may write. Only the
  group's and world's read and write are kept; a blank field reads back
  as RWED and its number as the mounter's. A protected volume's VOL1 has
  DECFILE11A, version 4, and accessibility 1 (or /LABEL's), its HDR1
  and EOF1 accessibility 1; 1 needs no override. govax now does all of
  it: `ansilabel.Volume2` (Format, ParseVolume2, `OwnerFor`, held to
  every reel by `TestVolume2`), `ProtectedVersion` and
  `ProtectedAccessibility`, rms's InitializeTape, MOUNT and INITIALIZE
  reading the owner through `OwnerFor` and passing a 1 volume without
  /OVERRIDE (`lockedTapeVolume`). `TestANS199bProbe` is ans199b's
  oracle; both oracles' differ lists are empty. *Unconfirmed*: that the
  ACP's own files on a protected volume get HDR1's accessibility 1
  (`TapeMount.Protected`; INITIALIZE's empty file has it), and that a
  volume whose VOL1 has another accessibility character, mounted
  /OVERRIDE=ACCESSIBILITY, also skips VOL2's access check (V13 showed
  only that the drive gets all access).
- Subtask 9, the documents: USERS-GUIDE.md (INITIALIZE of a tape, and
  MOUNT's **Labeled tapes**), HELP INITIALIZE Tapes and its tape
  qualifiers and HELP MOUNT /OVERRIDE and Tapes brought to subtask 7's
  and 8's rules (FILACCERR, NOBYPASS, NOPRIV, the accessibility `1`,
  VOL2's read and write), VAX-VMS-INTERNALS.md 8.9 (labels, VOL2,
  INITIALIZE and MOUNT, the tape ACP) and 8.10, ansilabel's doc.go,
  PLAN.md, and CLAUDE.md. No MACRO-32 example: an RMS one fits better
  after Phase 200. The phase is done.
