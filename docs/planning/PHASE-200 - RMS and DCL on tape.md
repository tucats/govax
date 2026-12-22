# Phase 200 — RMS and DCL on tape

**Status:** started 2026-12-20. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). This doc's survey, decisions, and subtasks were written when the
phase started, from the File Applications guide, the RMS reference
manual, tp197's capture and `files.tap`, and the code Phase 199 left.

## Goal

RMS's sequential files on a labeled tape, blocked as VMS blocks them,
and the DCL commands over them: COPY to and from a tape, DIRECTORY of a
tape, TYPE, DCL's OPEN, READ, and WRITE, the lexical functions, and the
refusals of what a tape can't do, as on VMS 7.1 on simh; a program's
RMS services on a tape file; volume sets for RMS files (the author's
item 5).

## Survey

### What the File Applications guide says (1.3.1.6, 2.2, 7.1, 9.2.9)

- **Record formats on tape.** Fixed-length records are blocked several
  to a block (Figure 1-11). Variable-length records are *D format*
  (X3.27 level 3): "a 4-byte decimal count field before the data field
  of each record", the count part of the record, which RMS takes off
  before returning the length (Figure 1-12: a 54-byte record is a
  50-byte one, the block padded after the last record). Stream and VFC
  are "OpenVMS system-dependent formats", not for interchange.
- **Sizes.** Variable records 4 to 9,999 bytes with the count (9,995 of
  data); fixed 1 to 65,534. ANSI wants blocks of 18 to 2048 bytes;
  MOUNT/BLOCKSIZE or FAB$W_BLS gives others. A file without HDR2 needs
  MOUNT/RECORDSIZE, else "each block will be considered a single
  record".
- **HDR2's form control** (position 37): `A` FORTRAN carriage control,
  `M` the record holds its own, space carriage return. HDR3 holds RMS's
  32 bytes of attributes, which "supersede" HDR2's.
- **Run-time options** (9.2.9): FAB$V_NEF (don't position to the end of
  file when a tape file is opened for a Put), FAB$V_POS (create at the
  current position, after the most recently closed file, overwriting
  what follows), FAB$V_RWO (rewind before the open or create, which then
  overwrites from the first file; takes precedence over POS), FAB$V_RWC
  (rewind at the close).
- **$CONNECT** puts the next record "at the end of a write-accessed
  ANSI magnetic tape file, unless the FAB$V_NEF option is set".
- **Sharing** (7.1): "Magnetic tape files cannot be shared because
  magnetic tape drives are sequentially operated devices."
- **Organizations** (Table 2-2): only sequential files on tape; relative
  and indexed files "are not compatible with magnetic tape operations",
  though a tape can carry them.

### What the RMS reference manual adds

- **FAB$W_BLS** (4.7): input for a tape file's create, 20 to 65,535 for
  an ANSI tape (rounded up to a multiple of 4, "for compatibility with
  RMS-11"), 0 for the mount's default; ignored otherwise. An open
  returns the device's buffer size.
- **FAB$W_MRS**: "For magnetic tape files, a value of 0 sets an
  effective maximum record size that is equal to the block size minus
  4."
- **XABPRO$B_MTACC**: HDR1's accessibility character, returned by
  $OPEN and $DISPLAY for a tape.
- **$ERASE**: "RMS does not allow you to delete files from magnetic
  tape volumes; they must be overwritten."
- **$NXTVOL**: the next volume of a volume set, for a tape file only.
- **$SPACE**: "intended primarily for use with magnetic tape files; the
  tape is skipped forward or backward the number of blocks" in
  RAB$L_BKT.
- **$REWIND**, **$GET**, **$PUT**: tape the sequential case. Which
  statuses VMS gives for $UPDATE, $DELETE, $TRUNCATE, $EXTEND,
  $RENAME, keyed access, and block I/O on a tape are not written down
  in one place: the probe's.

### What VMS's reel shows (tp197's `files.tap`, F01)

COPY wrote six files from a disk, a 2048-byte block each but the last
(the data records of `govax tape list`, dumped):

| File | Disk format | HDR2 | Blocks | What is in them |
| ---- | ----------- | ---- | ------ | --------------- |
| TP197T.TXT | Stream_LF | `D` 2048, record 2048 | 1 | D records, the LF kept in each: `0064TP197T.TXT ... (README.md).\n`; the block padded with `^` to 2048 |
| TP197V.TXT | VAR, CR | `D` 2048, record 204 | 1 | D records: `0063TP197T.TXT ...`; padded with `^` to 2048 |
| TP197B.BIN | UDF, 512 | `U` 2048, record 512, `M` | 1 | the four 512-byte records one after another, 2048 bytes |
| TPVAL.OBJ | VAR, none, longest 462 | `D` 2048, record 466, `M` | 1 | D records, binary data |
| TPVAL.EXE | FIX 512 | `F` 2048, record 512, `M` | 2 | 2048 and 1024 bytes: the last block short, not padded |
| TP197_A_LONGER_NAME.TXT | Stream_LF | as TP197T.TXT | 1 | the same, HDR4 holding `ME.TXT` |

So a variable-format block is always the full block size, padded with
`^`; a fixed-format one ends short; undefined records are packed like
fixed ones. HDR3 carries the disk file's attributes (`05` Stream_LF,
`02` VAR with `02` carriage return, ...), so the record format
DIRECTORY/FULL shows of the tape file is the disk file's. COPY of
TP197B.BIN back from the tape gave "Undefined, maximum 512 bytes,
longest 2048 bytes", four records read as one: a U block is one record.

DIRECTORY of the tape (F01): `Directory MUA0:[]`, names with `;1`,
"Total of 6 files."; /FULL shows File ID `(n,1,1)` (sequence, section,
relative volume), Size `1/1` (blocks used and allocated, in the tape's
blocks), Created at 00:00:00.00 of the label's day, Revised "None
specified", Expires the label's (none for most, the creation day for
the long name), "Version limit: 0", record attributes with
", Non-spanned", protection all RWED, Owner [SYSTEM]. COPY/LOG's
message names `MUA0:[]TP197T.TXT;1` (and `;0` for the file named on
the output side without a version). TYPE of a tape file types it.

### What govax has (Phases 197 to 199)

- The tape ACP in rms (`rms/tapeacp.go`): `TapeACPLookup` (by name,
  wildcard, or ID), `TapeACPAccess`, `TapeACPCreate` (at the end, at
  BOT with FIB$V_REWIND, at the current position), `TapeFile`'s `Read`,
  `Write`, `Deaccess`, `Attributes`; HDR2 and HDR3 from a create's
  attributes, attributes from HDR3 or HDR2; positioning
  (`tapecontrol.go`).
- RMS's two ways in (rms's doc.go): a program's services over
  `FileHandle` (open.go, create.go, get.go, put.go, ...; record devices
  through `RecordDevice`, recdevice.go), and the DCL utilities over
  `Session` and `FileLocation` (location.go, recordfile.go, copy.go,
  directory.go, type.go), which reach volumes through ods2. Neither
  knows a tape: a name on `MUA0:` is a volume name that resolves to no
  volume.

### What the manuals and tp197 leave to the probe

How D records are padded when a record doesn't fit (a new block, or
spanning; the manual says the span option is the default, and DIRECTORY
says "Non-spanned"); VFC on tape; stream records with other terminators
(Stream, Stream_CR); FORTRAN carriage control; the byte order and fields
of HDR3 as RMS fills them for each format; what $OPEN returns in the
FAB for a tape file (BLS, MRS, ALQ, DEV, SDC) and its XABs; versions on
a tape (two files of one name: DIRECTORY, `;0`, `;-1`); DIRECTORY's
qualifiers on a tape (/SIZE, /DATE, /OWNER, /TOTAL, /FULL's every line);
F$FILE_ATTRIBUTES' items; F$SEARCH and $SEARCH's order and wildcards;
COPY's and the refusals' messages (DELETE, RENAME, PURGE, APPEND, SET
FILE, CREATE/DIRECTORY, SET DEFAULT to a tape); $UPDATE, $DELETE,
$TRUNCATE, $EXTEND, $ERASE, $RENAME, keyed access, and block I/O on a
tape; NEF, POS, RWO, RWC; BLS rounded to 4; a file read past its end;
MOUNT/BLOCKSIZE and /RECORDSIZE as RMS uses them; DCL's OPEN/WRITE,
READ, APPEND of a tape file.

## Decisions

The program's are Phase 197's Part B. This phase's own:

1. **One tape record layer, in rms.** A tape file's records are
   `rms.TapeStream` (`rms/tapestream.go`): blocks of a `TapeFile`
   (Phase 199) cut into records and records packed into blocks by the
   file's format, as `files.tap` shows (D with its count, F and U
   packed, the variable block padded with `^`) and the probe settles.
   Both ways into RMS use it: a program's `FileHandle` gains a tape
   stream beside its record device, and the utilities' `Session` reads
   and writes through it.
2. **A tape is a third kind of place.** `FileLocation` gains `Tape`
   (the device is a tape drive with a labeled mount), so a command that
   takes a file name learns three sides: host, volume, tape. Each
   command that VMS lets use a tape (COPY, DIRECTORY, TYPE, APPEND's
   input, DCL's OPEN) gets a tape branch; the rest refuse as VMS does.
3. **The probe first.** Phase 199 took five runs on simh, most to find
   rules the manuals leave out. This phase writes its probe, rms200,
   as its second subtask and asks the author to run it while the code
   is written from the manuals and `files.tap`; the code is then
   brought to VMS's answers.
4. **Names on a tape.** A tape's directory is `[]`, as VMS shows it;
   a name's directory part must be absent or `[]` (others the probe's
   question), its version the ACP's (`;0` the latest, as Phase 199's
   lookups give). $SEARCH goes through the tape in its order, from the
   beginning.
5. **Volume sets are their own probe**, rms200b, after the main
   oracle: they need the operator (OPCOM's request answered by a reel
   loaded), which a probe with one login reaches only with care.
6. **FORTRAN and PL/I on tape are checked at govax only.** The simh VAX
   has neither compiler; their run-time libraries reach the tape through
   govax's RMS, which the probe holds to VMS.

## Subtasks

1. **The survey, decisions, and subtasks** (this doc). (done 2026-12-20)
2. **The probe rms200**: RMS200.MAR, a program that takes RMS services
   a line at a time (as ANS199 takes the ACP's) and writes the
   statuses, the FAB's and XABs' fields, and the records; the script's
   cases for COPY, DIRECTORY, TYPE, the refusals, DCL's OPEN, READ, and
   WRITE, the lexical functions, and the program's services; run at
   govax for the script's mechanics, then on simh by the author. (done
   2026-12-20, written and run at govax; the simh run is the author's)
3. **Tape records** (`rms/tapestream.go`): reading and writing records
   in a tape file's blocks, every format, held to `files.tap`. (done
   2026-12-20)
4. **The utilities on a tape**: `FileLocation.Tape`, the record files'
   reads and writes, COPY to and from a tape (host files too), TYPE's Go
   fallback. (done 2026-12-20)
5. **Names and DIRECTORY**: $PARSE and $SEARCH on a tape, DIRECTORY
   (brief and its qualifiers), F$SEARCH, F$PARSE. (done 2026-12-20;
   the services $PARSE and $SEARCH moved to subtask 6, with the rest of
   a program's RMS)
6. **A program's RMS on a tape**: $PARSE and $SEARCH, $CREATE, $OPEN, $CONNECT, $GET,
   $PUT, $FIND, $REWIND, $SPACE, $DISPLAY, $CLOSE, $READ and $WRITE,
   $NXTVOL's refusal until subtask 9; the FOP options; TYPE.EXE through
   it; DCL's OPEN, READ, WRITE; F$FILE_ATTRIBUTES. (done 2026-12-20,
   with most of subtask 8: `TestRMS200Oracle` built, every case and
   reel but C06's matching)
7. **The refusals**: what a tape can't do, with VMS's statuses and
   messages (the probe's). (done 2026-12-21)
8. **`TestRMS200Oracle`**: the capture and the reels held to VMS's,
   and the code brought to them. (done 2026-12-21: every case and the
   three reels, but C08 and B03, where VMS hung)
9. **Volume sets**: the probe rms200b, EOT on a labeled tape, EOV
   labels, the next volume asked for, the next reel's checks, a file
   read across volumes, $NXTVOL. In steps, by "Volume sets: the
   design" below:
   - 9a. The probe rms200b, run on simh. (done 2026-12-21: five runs,
     the fifth committed)
   - 9b. MOUNT of a set: the label list, the set in `TapeMount`
     (labels, the volume loaded, the file set identifier),
     `/INITIALIZE=CONTINUATION`, `/OVERRIDE=SET_IDENTIFICATION`.
     (done 2026-12-21)
   - 9c. The switch in rms: EOT on a write ending the volume (EOV
     labels, the reel unloaded), the next volume's checks and labels
     (`TapeNextVolume`), reading on at EOV, going back (REMOUNT),
     $NXTVOL; held to the probe's reels byte for byte.
     (done 2026-12-21)
   - 9d. The operator: the requests and messages through OPCOM, the
     answers (REPLY/TO with the label, /INITIALIZE_TAPE, /BLANK_TAPE,
     /ABORT), the waits, in a program's RMS service and in a command.
     (done 2026-12-21)
   - 9e. The utilities across the set: DIRECTORY (sizes summed, the
     walk from the start), COPY, TYPE. (done 2026-12-21)
   - 9f. `TestRMS200bOracle`. (done 2026-12-21)

   (done 2026-12-21)
10. **FORTRAN and PL/I**: a program of each writing and reading a tape
    file at govax. (done 2026-12-21)
11. **The documents**: USERS-GUIDE.md (tapes in COPY, DIRECTORY, TYPE,
    OPEN), HELP, VAX-VMS-INTERNALS.md's tape section, MACRO32-MANUAL.md
    (an RMS example on tape), the READMEs, PLAN.md, CLAUDE.md.
    **author's note** Be sure to review the Fortran and PL/I manuals
    for references to tape operations, which may be out of date. Keep
    the STYLE-GUIDE.md in mind as you write user-facing documentation. (done 2026-12-21)

## Probe

`rms200`, run on the author's simh VAX by `govax probe`; its capture
and its `.tap` files are committed in `testdata/rms200/vax`, and
`TestRMS200Oracle` compares both (Phase 197, Decision 11).

## Where things stand

Started 2026-12-20: the survey, decisions, and subtasks written; the
probe rms200 written and run at govax, ready for the author's run on
simh; tape records (`rms.TapeStream`) and the utilities on a tape
(COPY, TYPE's fallback), DIRECTORY, F$SEARCH, and F$PARSE done. The
author's simh run of rms200 is under way; its capture's C cases so far
are read in the log (2026-12-20, subtask 5). The run finished, and
subtasks 6 to 8, a program's RMS on a tape, the refusals, and
`TestRMS200Oracle`, are done: every case and reel matches VMS's, but
C08 and B03, where VMS hung. Subtask 10, FORTRAN and PL/I, is done.

Done 2026-12-21: subtask 9, volume sets, held to rms200b by
`TestRMS200bOracle`, and subtask 11, the documents. The author's
hands-on check of volume sets passed 2026-12-22. The follow-ups:

- rms200b's R02: VMS's job, stopped by STOP/QUEUE/ENTRY after its
  forward request was aborted, ended with JOBABORT though its procedure
  went on; govax's completes, as mnt191's H02 did at VMS. Perhaps its
  DISMOUNT waited behind the ACP, still waiting for the volume, and the
  job controller deleted the process. A probe would stop a job in that
  state and look at DISMOUNT and the job's end separately.
- rms200's C08 and B03, F$FILE_ATTRIBUTES where VMS 7.1 hung.
- In quantum-clock mode, a process waiting for an operator (a tape
  volume, MOUNT's assist) retries its service while the system idles,
  and the retries are charged as its CPU time (rms200b's W01 job: two
  hours). With the hardware clock the idle loop waits in the host. A
  wait for another process's answer could be told to the idle loop as
  a host wait, if the test harness's notion of idle allows it.
- DCL's READ of a file across a volume set (`rms/dcltape.go` has no
  wait of its own; a READ that needs the next volume fails).
- `$MOUNT`'s labeled tape items and volume sets (refused, as for a
  disk).
- A label on a PL/I END statement (`NV: END;`) is refused by govax's
  compiler; the 1983 manual's format for END shows none, so it is
  unconfirmed whether VAX-11 PL/I takes one.

## The R cases: a program's RMS at VMS 7.1 (the author's run)

What testdata/rms200's R01 to R07 showed, the rules subtask 6 and 7
carry out (RMS200's fields; "label date" is 00:00 of HDR1's day):

- **$CREATE**: success with FAB$L_STV the channel (VMS's %X50); RFM,
  RAT, MRS, FSZ as given; BLS the mount's block size, or FAB$W_BLS
  rounded up to even, at least 20 (38 gives 40, 10 gives 20), 65535
  refused; ORG 0, ALQ 0, DEQ 0; FOP as given; DEV and SDC %X0CCC4038;
  the resultant name `MUA1:[]A.DAT;0`; XABDAT's CDT and RDT the time
  of the create, EDT the XABDAT's (1-JAN-2030 kept) else 0, RVN 0;
  XABFHC left as it was (RMS200 showed the last open's values). A
  file whose longest record (FAT$W_RSIZE) or MRS passes what a block
  holds, or a block size past the largest, is RMS$_CRE over
  SS$_BADATTRIB (MRS 3000 in 2048; BLS 65535), and RMS$_IFI and
  RMS$_ISI follow for the FAB and RAB. ORG REL and IDX are RMS$_DEV.
  FOP CIF over a file that's there opens it (SS$_NORMAL, `;1`, the
  label's dates); over none it creates, RMS$_CREATED. FOP POS
  creates at the tape's position and RWO at the start, ending the
  volume there (R06: POS after a close with RWC left POS.DAT and
  EXP.DAT alone on the tape; R07: RWO.DAT alone).
- **$OPEN**: the name `;1`; RFM, RAT, MRS, FSZ from HDR3; BLS the
  file's block length; XABDAT's CDT the label's creation date, RDT 0,
  EDT the label's expiration (0 for none); XABFHC's EBK 1, FFB 0, HBK
  0, LRL HDR3's record size (a fixed file's its size; a program's
  variable file 0), MRZ its MRS; XABPRO's UIC the volume's owner
  ([1,4]), PRO 0, MTACC 32 (the accessibility, a space). A file not
  there is RMS$_FNF over SS$_NOSUCHFILE, the search from the tape's
  position leaving it there. FAC PUT opens at the file's end, a GET
  then RMS$_EOF (R04), writing past the end ending the volume there
  (C06's APPEND).
- **$DISPLAY** of a file being written: RAT with FAB$V_BLK added (2 to
  %X0A), the label's dates, EBK 1, XABPRO as $OPEN's (FAB$L_STV held
  no value: not imitated).
- **Records**: $GET to the end, then RMS$_EOF (STV 0) each time after;
  $REWIND to the file's first record; $FIND as a $GET without the
  record; a fixed file's short $PUT RMS$_RSZ; a variable record past
  the block less 4 RMS$_RSZ (2045 in 2048, 40 in 40); VFC and stream
  records come back without their control or terminators; a $GET of
  an undefined file is RMS$_EOF at once (UDF.DAT, two blocks: N=0;
  unexplained, imitated). $SPACE of a record stream is RMS$_IOP, BKT
  left as it was.
- **Block I/O** (FAC BIO): $READ gives the next block, RSZ its length,
  BKT 0; past the last, RMS$_EOF with RSZ 0; a buffer shorter than the
  block RMS$_RER over SS$_DATAOVERUN, RSZ 0, the block passed; $WRITE
  writes a block of RSZ bytes; a file open to read RMS$_FAC; a fixed
  file's blocks read by $GET give whole records only (512, 100, 2048
  gave five of 512).
- **The refusals**: $UPDATE and $TRUNCATE RMS$_CUR; $DELETE, $EXTEND,
  $ERASE, $RENAME RMS$_IOP; $FLUSH succeeds; $NXTVOL RMS$_EOF on a
  file read to its end.
- **$PARSE and $SEARCH**: the expanded name has the default directory
  where the name has none or `[]` (`MUA1:[RMS200]*.*;*`,
  `MUA1:[RMS200]S*.DAT;`), its own otherwise (`[FOO]`); $SEARCH's
  resultant names are `MUA1:[]NAME;1`, in the search order, ending
  RMS$_NMF over SS$_NOMOREFILES; nothing found RMS$_FNF over
  SS$_NOSUCHFILE.
- **DCL's OPEN/WRITE** made a VFC file with print control in blocks of
  512 (scratch.tap's DCL.TXT): DCL asks for FAB$W_BLS 512.

## Volume sets: what VMS 7.1 showed (rms200b)

What testdata/rms200b's runs showed of a file written across two
reels, the rules subtask 9 carries out. The first run's W01 was sound
(its capture and reels kept aside; the run's later cases were not, the
script matching a REPLY's acknowledgment as a job's end). The third
run's W01 to C01 were sound, its reels byte for byte the first run's;
its D01 and X01 replied to a REMOUNT and a MOUNT NEW without the label.
The fourth run, replying with the label, settled X01 to X03 (its
first five cases as the third's, set1 and set2 byte for byte the
same); its D01 aborted the second DIRECTORY's third request, so a
fifth run answered it, and added R02, a request aborted on purpose.
The fifth run is the one committed (`testdata/rms200b/vax/`), every
reel byte for byte the fourth's.

- **The end of a reel.** A file is written block after block until a
  write reports the end of the tape; that block is kept as data (the
  487th of 2048 on RMS201, beginning before the capacity of 1,000,000
  bytes and ending after it). Then a tape mark, EOV1 to EOV4 (the
  file's headers again, EOV1's block count this volume's, 000487), and
  two tape marks.
- **The next volume.** The tape ACP asks the TAPES operators through
  OPCOM, from the job's user:

      Request 1, from user SYSTEM on SIMVAX
      MOUNT relative volume 2 (RMS202) on _SIMVAX$MUA1:

  and waits; after `REPLY/TO=1` with the reel loaded, OPCOM tells
  `RMS202 mounted on _SIMVAX$MUA1:` as a message from the same user,
  some 14 seconds later. The program sees nothing of it: its $PUTs all
  succeed. SHOW DEVICE shows the new volume's label afterwards.
- **The next volume's labels.** RMS202, initialized beforehand, gets
  BIG.DAT's HDR1 to HDR4 again with section number 0002, the same file
  sequence number (0001), and the file set identifier RMS201, the
  set's first volume's label; then a tape mark and the rest of the
  data. Its EOF1 counts that section's blocks (113: 487 + 113 = 600
  records, one to a block). HDR2 and HDR3 are the first section's.
- **A file after it.** SMALL.DAT, created next, follows on RMS202 as
  file sequence 0002, section 0001: sequence numbers run on across the
  set, sections start again with each file.
- **The finished reel unloaded.** Before each request the ACP unloads
  the volume it has finished (the script, coming to take the reel out,
  found the drive empty every time): the operator only loads the next.
- **Reading across.** R01's GETALL of BIG.DAT read all 600 records
  (1,200,000 bytes, the sum the records were written with), the same
  MOUNT request at RMS201's end, then RMS$_EOF; SMALL.DAT, opened after
  it, was found on RMS202 with no request. The program sees nothing of
  the switch.
- **$NXTVOL.** One $GET (record 0), $NXTVOL (success), and the next
  $GET returns record 487, RMS202's first, after the same MOUNT
  request; the job's direct I/O count, 35 to R01's 636, shows the ACP
  went to the next volume without reading RMS201's blocks.
- **DIRECTORY across.** DIRECTORY/FULL from RMS201 lists BIG.DAT and
  SMALL.DAT, after the MOUNT request for RMS202: File ID (1,1,1) and
  (2,1,2), and BIG.DAT's size 600/600, its sections' blocks added
  (487 + 113); the rest as for a file on one volume.
- **Going back: REMOUNT.** The next DIRECTORY needs the set's start:
  the ACP unloads RMS202 and asks

      Request 5, from user SYSTEM on SIMVAX
      REMOUNT relative volume 1 (RMS201) on _SIMVAX$MUA1:

  The DCL Dictionary's REPLY: "If the request is 'REMOUNT' or 'MOUNT
  NEW', the label is required in the message text. If the request is
  'MOUNT', no label is needed." The script's `REPLY/TO=5 "rms200b"`,
  RMS201 loaded, was followed at once (the same hundredth) by request
  6, the same text; aborted, DIRECTORY ended with
  `%DIRECT-E-OPENIN, error opening MUA1:[]*.*;* as input`,
  `-RMS-E-FND, ACP file or directory lookup failed`,
  `-SYSTEM-F-ABORT, abort`. In the fourth run, `REPLY/TO=5 "RMS201"`
  was taken (no "mounted" message after it), and the DIRECTORY,
  having walked RMS201 again (65 seconds), asked for RMS202 once more,
  a plain MOUNT: a walk from the set's start needs every volume again.
  That third request, aborted by the script, left the job waiting,
  asking nothing, for the two minutes until STOP/QUEUE/ENTRY, the
  listing's "Directory MUA1:[]" written but no name: unlike an aborted
  REMOUNT, which failed the DIRECTORY at once. In the fifth run the
  third request was answered, and the DIRECTORY listed
  `BIG.DAT;1           SMALL.DAT;1` and `Total of 2 files.`: one MOUNT
  request for the first listing, a REMOUNT and a MOUNT for the second.
- **A request aborted.** R02 (fifth run): GETALL of BIG.DAT, its
  request for RMS202 answered with REPLY/ABORT. No $GET returned, no
  request came again in seven minutes (past OPCOM's five between
  repeats), and the job waited until STOP/QUEUE/ENTRY. The image then
  ended, and the procedure ran on (`%DCL-W-SKPDAT` for RMS200's data
  lines, then F$GETDVI's VOLNAM, RMS201) before the job ended
  "terminated with error status", `%JBC-F-JOBABORT`. So an aborted
  MOUNT for the next volume, going forward, leaves the process waiting
  (seen twice: R02, and the fourth run's D01); an aborted REMOUNT,
  going back (the third run's, a request asked again after a reply
  without the label), failed the DIRECTORY with SS$_ABORT. govax takes
  both as rules, unconfirmed past these cases: why VMS tells them
  apart isn't known.
- **COPY across.** `%COPY-S-COPIED, MUA1:[]BIG.DAT;1 copied to
  DISK$PROBES:[RMS200B]BIGCOPY.DAT;1 (600 records)`, 2347/2349 blocks
  on the disk, after the one MOUNT request; TYPE of SMALL.DAT next,
  with no request.
- **The wrong reel.** RMS399 loaded for "MOUNT relative volume 2
  (RMS302)" and a `REPLY/TO` without a label: some 13 seconds later a
  message from the job's user, `RMS302 not on _SIMVAX$MUA1:`, then,
  RMS399 unloaded and unchanged,

      Request 9, from user SYSTEM on SIMVAX
      MOUNT new relative volume 2 (RMS302) on _SIMVAX$MUA1:

  which, as a MOUNT NEW, needs the label in the reply: replied to
  without it (RMS302 loaded), it was asked again at once. STOP/QUEUE
  /ENTRY of the waiting job cancels the request (`Request 10 was
  canceled`), and the job ends "terminated with error status",
  `%JBC-F-JOBABORT, job aborted during execution`. A MOUNT NEW may
  also be answered with REPLY/INITIALIZE_TAPE (a scratch volume) or
  REPLY/BLANK_TAPE (a blank one, VOLPRO), the label as the text.
  govax's REPLY has neither qualifier yet.
- **MOUNT NEW answered (fourth run).** X01: `REPLY/TO=9 "RMS302"`
  with RMS302 loaded is taken; X02: RMS599 loaded again and
  `REPLY/INITIALIZE_TAPE=11 "RMS502"`; X03: the blank reel loaded
  again and `REPLY/BLANK_TAPE=13 "RMS602"`. Each job then finishes
  BIG.DAT, and no "mounted" message follows any of these replies (it
  follows only a plain MOUNT's). The second volume is the same in all
  three: VOL1 with the new label, the rest of the VOL1 as INITIALIZE
  writes it (no VOL2), then HDR1 to HDR4 with section 0002 and the
  first volume's label as the file set identifier, 113 blocks, EOF1 to
  EOF4, two tape marks. RMS599's old labels are simply written over;
  a reel refused (RMS399) is left unchanged.
- **A blank reel for a plain MOUNT.** A blank reel loaded for "MOUNT
  relative volume 2 (RMS602)": two messages from the job's user,
  `I/O error initializing volume on _SIMVAX$MUA1:` and `parity error`
  (simh's answer to a read of an empty image), then the MOUNT NEW
  request.

## Volume sets: the design

From rms200b's runs (above) and the DCL Dictionary's MOUNT and REPLY:
MOUNT's labels are "in ascending order according to relative volume
number", there may be more labels than drives, and at EOT "the system
requests the operator to mount the next volume ... The user is not
informed of this request"; `/INITIALIZE=CONTINUATION` lets the
operator give a blank reel (REPLY/BLANK_TAPE) a label MOUNT derives
from the first, "ABCD02, ABCD03, and so forth"; `/OVERRIDE=
SET_IDENTIFICATION` skips the check of a continuation volume's file
set identifier.

1. **The set is the mount's.** `TapeMount` gains the labels MOUNT was
   given, the relative volume loaded (1 at the mount), and the set's
   identifier (the first volume's label, HDR1's file set identifier).
   MOUNT checks the reel loaded against the first label only. A
   volume past the labels given is asked for with no label, "MOUNT
   new relative volume n () on ..." (unconfirmed: VMS's text), and
   takes the label the reply names; with `/INITIALIZE=CONTINUATION`
   its label is derived as the DCL Dictionary says (the first label's
   first four characters and the volume's number in two digits,
   unconfirmed for a label of other than four characters).
2. **rms switches, the caller asks.** rms knows the labels and the
   reels; corevms and dclcmd know the operator. When a volume ends (a
   write that reports EOT, a read that meets EOV1, $NXTVOL, or a
   search from the set's start with a later volume loaded) rms writes
   or skips what the volume needs (a tape mark, EOV1 to EOV4, two tape
   marks, as VMS writes them), unloads the reel, and returns a
   `*TapeVolumeNeeded` naming the request: MOUNT, MOUNT NEW, or
   REMOUNT, the relative volume, and the label. The caller asks the
   TAPES operators, waits, and gives rms the answer
   (`TapeNextVolume`), which checks the reel now loaded (VOL1's label;
   a continuation's HDR1, its section and file set identifier) and
   writes or reads the next section's headers. A reel refused is
   another `*TapeVolumeNeeded`, MOUNT NEW, with the message VMS sent
   first ("RMS302 not on _node$MUA1:"; for a blank reel "I/O error
   initializing volume on ..." and "parity error").
3. **The answers.** REPLY/TO completes a MOUNT; a REMOUNT or a MOUNT
   NEW needs the label as the reply's text, and without it is asked
   again at once. REPLY/INITIALIZE_TAPE (a MOUNT NEW) initializes the
   reel loaded with the label, after the expiration checks INITIALIZE
   makes; REPLY/BLANK_TAPE (VOLPRO) initializes it without reading it.
   After a plain MOUNT's answer the operators get "label mounted on
   ...", from the requester; after a MOUNT NEW's, nothing. REPLY/ABORT
   of a REMOUNT fails the service with SS$_ABORT; of a MOUNT going
   forward, the process waits on, for the drive to change (a reel
   loaded, then checked as an answer would be): VMS's job waited, and
   what it waited for is govax's choice (unconfirmed).
4. **The waits are the existing ones.** In a program, the RMS service
   ($PUT, $GET, $NXTVOL, $SEARCH, $OPEN) keeps its state in the file's
   handle and returns the scheduler's wait, called again when an
   answer comes or the drive changes, as a mailbox `$PUT` is. In a
   command (COPY, DIRECTORY, TYPE's fallback) the wait is
   `Context.Wait`, as an assisted mount's; Ctrl/Y and a forced exit
   end it as they end that mount. TYPE.EXE goes through the program's
   path.
5. **The rest is a file on one volume.** Sequence numbers run on
   across the set, sections start at 1 with each file, and a file's
   size is its sections' blocks added up (DIRECTORY's 600/600). The
   ACP's own `$QIO` functions (a program reading a tape file through
   IO$_READVBLK) don't switch volumes; they report the end of the
   volume as Phase 199 left it (a follow-up).
6. **A switch is a retry.** An rms function that needs another volume
   returns a `*TapeVolumeNeeded` having done nothing its caller sees,
   and is called again, unchanged, once `TapeNextVolume` has the
   volume: a command loops (asking, waiting, answering, calling again),
   and a program's service returns the scheduler's wait and is called
   again by the VAX. So a write that reports EOT ends the volume (EOV
   labels, the reel unloaded) and succeeds; it is the file's next write,
   its close, or $NXTVOL that returns the request, before doing
   anything (when VMS asks, right at EOT or at the next operation, is
   unconfirmed; the volumes come out the same). A read that meets EOV1
   unloads the reel and returns the request, the next block read after
   the switch. A scan of the set (DIRECTORY, a lookup) keeps what it has
   found in the ACP's state across the switch, and the scan called again
   goes on from there rather than from the start.
7. **Places are per volume.** A file's place is its relative volume and
   its index on that volume (a continuation section is index 1 of the
   volume after), and its ID's third part is the relative volume it
   starts on, as VMS gave SMALL.DAT (2,1,2). A file created on a
   continuation volume takes the set's identifier as its file set, and
   the sequence number after the last file's.

## Progress log

### 2026-12-20 (the phase starts)

- The author's hands-on check (2026-12-22): volume sets at a
  multiuser govax, the next volume asked for and given, passed.
- Subtask 11 finished (2026-12-21), and with it the phase. Volume sets
  are told where the documents named them as not yet supported:
  USERS-GUIDE.md's "Files on a tape" (the requests, the answers, the
  rules) and REPLY, HELP's MOUNT (the label list, /INITIALIZE, the
  Tapes subtopic) and REPLY (/INITIALIZE_TAPE, /BLANK_TAPE, a tape's
  /TO), and VAX-VMS-INTERNALS.md's 8.9 and 8.10. The author's note on
  the language manuals found two gaps in PLIGRTL, fixed: NEXT_VOLUME
  raised ERROR with RMS$_IOP whatever the file ("govax has no tapes")
  and now calls $NXTVOL (ERROR with RMS's status in a file's last
  section, RMS$_EOF, or for a disk file, RMS$_IOP); and ENVIRONMENT's
  tape options were ignored, where now BLOCK_SIZE sets FAB$W_BLS and
  CURRENT_POSITION, REWIND_ON_OPEN, and REWIND_ON_CLOSE set FAB$L_FOP's
  POS, RWO, and RWC (`plirtl_env.mar`'s table). dclcmd's `TestTapePLI`
  holds both (NEXT_VOLUME's RMS$_EOF, a file of 100 records in two
  blocks of 1024). PLI-MANUAL.md and FORTRAN-MANUAL.md say how a file
  on a tape is named and used; PLI-INTERNALS.md's old status line is
  marked resolved. PLAN.md and CLAUDE.md summarize the phase.
- Subtasks 9d, 9e, and 9f (2026-12-21): the operator, the utilities
  across the set, and `TestRMS200bOracle`, which holds govax to every
  case of VMS's run and to its nine reels byte for byte.
  - The operator (`corevms/tapevolume.go`). A volume a function needs
    is a `TapeVolumeWait` for the drive: the request to the TAPES
    operators ("Request n, from user SYSTEM on SIMVAX" / "MOUNT relative
    volume 2 (RMS202) on _SIMVAX$MUA1:", REMOUNT, MOUNT new, and before
    a second request the reason the reel was refused), the answers
    acted on (`Step`, `take`), and "RMS202 mounted on _SIMVAX$MUA1:"
    from the requester after a plain MOUNT's. REPLY/TO completes
    (a REMOUNT or MOUNT NEW without the label asks again);
    REPLY/INITIALIZE_TAPE and /BLANK_TAPE (new in CONSOLE.DCL, /BLANK_TAPE
    needing VOLPRO, `REPLY/BLANK_TAPE`'s rule) give the new volume the
    label in the reply; REPLY/ABORT of a REMOUNT fails the function
    (RMS$_FND, SS$_ABORT; `TapeAbandonSwitch`), of a MOUNT leaves the
    process waiting for a reel loaded, asking nothing (R02). A program's
    RMS service waits through `rms.Context.AwaitTapeVolume`
    (`env.waitOn`, the service called again: `ctx.onVolume` around
    every tape function in `rmstape.go`); a command through
    `Session.AwaitTapeVolume` (`dclcmd/tapevolume.go`, `Context.Wait`,
    Ctrl/Y and a forced exit ending it; `commandVolume` around each
    step of ReadTapeFile, WriteTapeFile, and `TapeFilesWaiting`, which
    DIRECTORY, COPY, TYPE, SEARCH, F$SEARCH, and the refusals use). An
    interactive single-user govax, with nobody to answer, fails the
    function at once. A process deleted ends its requests
    (`abandonTapeWaits`); an image's rundown closes its tape files.
  - The device after a switch: SHOW DEVICE and /FULL name the volume
    now loaded (`TapeMount.Loaded`; RMS202 in W01's log), and
    F$GETDVI's VOLNAM follows it (`UpdateTapeDevice`). DETACH REEL of
    a mounted drive whose reel the set took out is allowed.
  - A `$SEARCH` of a name without a wildcard stops at its first match,
    as a lookup does: C01's TYPE of SMALL.DAT, after COPY read BIG.DAT
    across to RMS202, asked for no volume.
  - Batch jobs: an ended job no SYNCHRONIZE has had is gone after two
    seconds (`jobEndLinger`, unconfirmed): each LOG's SYNCHRONIZE,
    seconds after its job's end, was NOSUCHENT.
  - One case differs (`rms200bDiffer`): R02's job, stopped by
    STOP/QUEUE/ENTRY after its request was aborted, "terminated with
    error status" JOBABORT at VMS, though its log, the same at govax,
    shows the procedure going on past the image (SKPDAT, F$GETDVI's
    RMS201) and stopping silently at DISMOUNT/NOUNLOAD, with no
    trailer. mnt191's H02, its procedure going on to EXIT, ended with
    success (its SYNCHRONIZE silent), as govax's R02 does. Perhaps
    VMS's DISMOUNT waited behind the tape ACP, still waiting for the
    aborted volume, and the job controller deleted the process;
    unconfirmed, and left as it is. A follow-up.
  - The probe at govax: the script's OPREPLY and STOPJOB wait for
    OPCOM's acknowledgment and the job's end, not DCL's prompt, since
    at govax a job goes on at once after a REPLY and its end came
    behind the mark; R02 waits 20 seconds after its abort at govax (`IF
    TARGET GOVAX`), not seven minutes (README.md). The oracle's masks:
    simh's console, blank lines, times, the jobs' accounting (in
    quantum-clock mode a process waiting for an operator retries its
    service, as MOUNT's does, and the retries are its CPU time: W01's
    job was charged two hours), and the probes' disk's name. The whole
    probe runs in about two minutes.
- Subtask 9c finished (2026-12-21), reading and walking across. A read
  that meets EOV1 after a section's data unloads the reel and returns
  the request (`sectionEnded`, `leaveSection`); `TapeNextVolume` then
  checks the reel's label and its first file's HDR1 (the next section
  of the same file, the set's identifier unless /OVERRIDE=SETID) and
  the read goes on in its data. `TapeFile.NextVolume` is $NXTVOL: a
  file read skips to its section's end (by tape marks, no blocks read,
  as N01's direct I/O count showed) and asks for the next volume, or is
  RMS$_EOF at the last section; a file written ends its volume; one
  opened to write and not written is at its end (rms200's R04 as
  before). The program's $NXTVOL calls it. Places are per volume
  (design item 7): `TapeFileInfo.Relative`, the ID's third part the
  relative volume a file starts on, the ACP's place carrying its volume
  (`tapePlace`, `acp.nextVolume`), a search's NAM$L_WCC the place's
  volume above its index (0 on a single volume, so nothing there
  changed). `walkSet` is every listing of a labeled tape now
  (`TapeFiles`, `$SEARCH`): from the place to the end of the set, then
  from its start back to the place, asking for each volume it needs,
  REMOUNT going back and MOUNT going forward, its state kept in the ACP
  across the switches; a file's blocks are its sections' added up; a
  lookup stops at the file's first section (BIG.DAT opened with no
  request, its blocks there the first section's: unconfirmed). A
  $SEARCH that goes on takes its first call's walk (`setListing`)
  rather than asking for the volumes again; a create forgets it. An
  access of a file on a volume not loaded asks for it. The ACP's own
  `$QIO` lookups stay on the volume loaded (design item 5). Tests:
  `TestTapeVolumeSetReadsAcross` (R01, 600 records, one request),
  `TestTapeVolumeSetNextVolume` (N01: record 487, counting from 0, after
  $NXTVOL), `TestTapeVolumeSetListing` (D01: BIG.DAT (1,1,1) 600 blocks,
  SMALL.DAT (2,1,2); the second listing REMOUNT then MOUNT), and
  `TestTapeVolumeSetLookups` (SMALL.DAT found forward with no request,
  BIG.DAT again a REMOUNT), all over VMS's own reels. The device's
  label after a switch, and the operator, are the callers' (9d).
- Subtask 9c in part, writing across (2026-12-21): `rms/tapeset.go`.
  A write that leaves the tape at EOT ends the volume (a tape mark,
  EOV1 to EOV4, EOV1 this volume's blocks, two tape marks) and unloads
  the reel; the file's next write, its close, or a flush returns a
  `*TapeVolumeNeeded` (MOUNT relative volume n, its label from
  `TapeMount.VolumeLabel`, else MOUNT NEW) until `TapeNextVolume`
  takes the answer: the reel loaded checked by its label, or
  initialized (REPLY/INITIALIZE_TAPE after the expiration check,
  REPLY/BLANK_TAPE without a read), then the file's headers again,
  section 2, the set's identifier its file set, and a tape mark. A
  reel refused is unloaded and MOUNT NEW asked, naming the trouble
  (the wrong volume, a blank reel, unexpired, write-locked). A file
  created on a later volume takes the set's identifier as its file
  set. `TapeStream` keeps a block whose write must wait, and a record
  once taken, so that a call made again after the switch neither loses
  the block nor takes the record twice. `TestTapeVolumeSetWritesAsVMS`
  (W01) and `TestTapeVolumeSetNewVolumes` (X01 to X03) write the
  probe's files through the ACP and a stream, answering as the script
  did, and every reel is VMS 7.1's byte for byte, the first time.
- Subtask 9b, MOUNT of a set (2026-12-21). CONSOLE.DCL's MOUNT takes
  its label as a list and `/INITIALIZE=CONTINUATION`; VMOUNT.PLI sends
  an MNT$_VOLNAM for each label (up to 16, govax's limit) and
  MNT$M_INIT_CONT; MOUNTSHR's item check takes several labels for a
  tape drive (a disk's stay NOTVOLSET, and several drives for one set
  are not yet supported); the request carries them
  (`MountQualifiers.Labels`, `InitializeContinuation`), from the
  service and the Go fallback alike. The labeled mount checks the reel
  against the first label and records the set in `rms.TapeMount`
  (`Labels`, `Relative`, `SetID`, `InitializeContinuation`,
  `OverrideSetID`, and `VolumeLabel(n)`, a continuation's label).
  rms200b's jobs' `MOUNT MUA1: RMS201,RMS202` now mounts RMS201.
  Tests: dclcmd's `TestTapeMountVolumeSet`, rms's
  `TestTapeMountVolumeLabel`, MOUNTSHR's item check's tape cases.
- rms200b's fifth run on simh (2026-12-21): 10 cases passed, every
  reel byte for byte the fourth run's. D01's second DIRECTORY, its
  three requests answered, listed both files; R02's aborted request
  left the job waiting, with no request asked again in seven minutes.
  The capture and reels are committed in `testdata/rms200b/vax/`
  (some 36 KB as git stores them), the data TestRMS200bOracle is to
  hold govax to. The probe's work on VMS is done; subtask 9's govax
  side is next.
- rms200b's fourth run on simh (2026-12-21): 9 cases passed. X01 to
  X03 settled the operator's answers to a MOUNT NEW, REPLY/TO with the
  label, REPLY/INITIALIZE_TAPE, and REPLY/BLANK_TAPE ("Volume sets"
  above); a blank reel's I/O error and parity error messages. D01's
  second DIRECTORY needed a third request (RMS202 again, after the
  REMOUNT), which SERVE aborted, and the job waited on. For a fifth
  run SERVE answers a third request and aborts a fourth, and R02
  aborts the request for RMS202 on purpose, waiting seven minutes, past
  OPCOM's five between a request's repeats, to see what VMS does next.
  `govax probe --check` passes for both connections, and the run at
  govax passes its 10 cases. The fourth run's capture and reels are
  kept aside for the fifth.
- rms200b's third run on simh (2026-12-21): 7 cases passed, W01 to C01
  sound (the reading, $NXTVOL, DIRECTORY, and COPY rules are in "Volume
  sets" above). D01's REMOUNT and X01's MOUNT NEW were replied to with
  `rms200b` for text, not the label the DCL Dictionary requires for
  them, and asked again at once. The script now replies with the
  label (LOADREPLY), and two cases are added for the operator's other
  answers to a MOUNT NEW: X02, a scratch reel (RMS599) and
  REPLY/INITIALIZE_TAPE, and X03, a blank reel and REPLY/BLANK_TAPE
  (SERVENEW). `govax probe --check` passes for both connections, and
  the run at govax passes its 9 cases, each job failing at MOUNT as
  before. The third run's capture and reels are kept aside, not
  committed, for the fourth run.
- A gap found by rms200b (2026-12-21): DELETE/ENTRY took no /LOG, which
  RMS200BQ.COM, the procedure that clears the probe's old jobs, gives.
  VMS 7.1's message for each job, from the author's console, is
  `%DELETE-I-DELETED, entry 10 aborting or deleted`. govax writes the
  same; the owner's /NOTIFY notice, "terminated with error status" and
  `%JBC-F-JOBDELETE`, was already VMS's. dclcmd's `TestDeleteEntryLog`,
  delete.hlp, and USERS-GUIDE.md's queue commands.
- Subtask 11, the documents, in part (2026-12-21, while the author runs
  rms200b): what is done now, volume sets told as not yet supported, to
  be finished with subtask 9.
  - USERS-GUIDE.md's "Files on a tape" (section 6.2, after MOUNT and
    DISMOUNT): how a tape's files differ from a disk's, an example run
    on govax, the commands that use them, those that refuse them with
    VMS 7.1's messages, and a program's RMS, FORTRAN, and PL/I; the
    sections on DIRECTORY, TYPE, COPY, CREATE, APPEND, and DCL's file
    I/O point to it, and MOUNT's labeled tapes no longer say the files
    aren't supported. Written to STYLE-GUIDE.md.
  - HELP: MOUNT's Tapes subtopic and the descriptions of COPY,
    DIRECTORY, TYPE, APPEND, CREATE, and OPEN.
  - VAX-VMS-INTERNALS.md's 8.9: records on a tape (`TapeStream` and
    the formats), the tape as a third kind of place, what a tape can't
    do, and the labels dated by the system's clock.
  - MACRO32-MANUAL.md: "A file on a tape with RMS", SQUARES, a file
    written with $CREATE and $PUT and read back with $OPEN and $GET,
    run on govax.
  - testdata/rms200/README.md: VMS's run and the two tests that hold
    govax to it; rms's package doc: the tape files.
  - Left for the phase's end: PLAN.md and CLAUDE.md, which summarize
    the finished phase, and volume sets wherever the documents name
    them.

- Subtask 9, the probe (2026-12-21): `testdata/rms200b`, VMS 7.1's
  RMS on a tape volume set, written for the author's run on simh. Each
  case is a batch job (`RMS200BJ.COM`, as SYSTEM) that mounts the set
  in MUA1: (`MOUNT MUA1: RMS201,RMS202`) and runs RMS200 or a command
  that crosses to the next volume, so that OPA0:, the operator's
  terminal, is free to answer the tape ACP: the script's SERVE waits
  for OPCOM's request, loads the reel asked for, and types
  `REPLY/TO=n`, then waits for the job's end, which `/NOTIFY` tells.
  MUA1: is loaded with a capacity of a million bytes, so that BIG.DAT,
  600 records of 2000 bytes, reaches the end of the reel. The cases:
  W01 writes BIG.DAT across RMS201 and RMS202 and SMALL.DAT after it;
  R01 reads both back; N01 is $NXTVOL; D01 DIRECTORY and
  DIRECTORY/FULL; C01 COPY to the disk and TYPE; X01 the wrong reel
  (RMS399) loaded first for a second set's next volume. Run at govax,
  the script's mechanics work (the queue made and started at govax
  only, the reels initialized, the jobs submitted, SERVE's notes, the
  logs typed); the volume set's MOUNT fails there with INCVOLLABEL, as
  govax doesn't know volume sets yet. Two things the run needed:
  - A connection's TAPE_UNLOAD of an empty drive (LOADSET's, before the
    first load) is no failure: DETACH REEL leaves an empty drive as it
    is, as simh's DETACH leaves a unit with nothing attached
    (`dclcmd.DetachReel`; multitest's `TestTapeMountWaits`).
  - JOB types the SUBMIT without waiting for DCL's prompt, since at
    govax the job may end before the prompt comes, and SERVE must see
    its notice; and SERVE waits for "terminated" as well as
    "completed", since `/NOTIFY` tells a job ending in an error as
    "terminated with error status".
  - The author's first run on simh stopped in SETUP: the script's
    WATCH for simh's "sim> " fired at the connection's own TAPE_LOAD,
    which stops the simulator on purpose (the WATCH is gone), and the
    rebuilt VAX had no queue database (`%JBC-E-JOBQUEDIS`): SETUP now
    makes it, and SYS$BATCH, at VMS when they're missing.
  - A connection may WATCH (the author's suggestion): `WATCH "text"
    STOP` or `FAIL` in a CONNECTION block is a watch kept from
    CONNECT's end to DISCONNECT's start, armed again wherever a
    script's watches are dropped (termscript's `TestConnectionWatch`).
    The simh connection watches for `%SIM-ERROR:`, which simh writes
    only for an error, so a script that loads reels, and can't watch
    for `sim> `, still stops at the simulator's trouble (SCRIPTING.md).
  - Left for the volume sets themselves: govax's MOUNT of a label list
    gives INCVOLLABEL with a reason about /CONTAINER, which doesn't
    fit.

- Subtask 10 (2026-12-21, ahead of subtask 9, which waits on the
  author's run of rms200b): FORTRAN and PL/I on a tape, held by
  dclcmd's `TestTapeFortran` and `TestTapePLI`. A FORTRAN program
  writes a formatted sequential file on a tape (FTNRTL's OPEN, WRITE,
  CLOSE), reads it to its end, and appends with ACCESS='APPEND'; the
  file is variable-length with FORTRAN carriage control, HDR2's 'A'. A
  PL/I program writes a RECORD file and a STREAM file, reads the first
  to its ENDFILE, and appends with ENV(APPEND). Both ran through RMS's
  tape services (subtask 6) without a change.

- Subtasks 7 and 8 (2026-12-21): C06's refusals, each as VMS 7.1 said
  it, and with them `TestRMS200Oracle` complete, its differ lists empty
  (C08 not run and B03 held to its interrupt, where VMS hung), all
  three reels byte for byte. Held to dclcmd's `TestTapeRefusals` too.
  - DELETE of a tape file: FILNOTDEL over RMS$_IOP for the file a
    lookup finds, %X109311F0; PURGE: FILNOTPUR over RMS$_IOP for each
    version past the newest of a name, %X10931230 (three V.TXT;1, two
    refused; which is kept, unconfirmed) (`rms/taperefuse.go`,
    `NotDeletedError.Reason`).
  - RENAME of a tape file: OPENIN over RMS$_IOP, the name the default
    directory's and the version found (`MUA0:[RMS200]F80.DAT;1`),
    %X1090109A; NOTRENAMED's $STATUS is RENAME's own message,
    %X1090800A (it was SS$_ABORT).
  - SET FILE/PROTECTION: PRONOTCHG and PROERR over LIB$_INVFILSPE,
    %X10778062, which makes PROERR SET's own message 12 (it was 3,
    unconfirmed); SET SECURITY: WRITEERR over SS$_NOSUCHFILE,
    %X107710D4 (`Context.tapeSecurity`).
  - CREATE/DIRECTORY on a tape: DIRNOTCRE over LIB$_INVFILSPE, and
    DIRNOTCRE's $STATUS for any failure is now the shared message in
    CREATE's facility, %X109112C2 (it was govax's own facility 7).
  - APPEND to a tape file writes after its end and ends the volume
    there (DCL's OPEN/APPEND, subtask 6's); its record format is the
    labels', the file not looked up again (`DCLFile.TapeRecordFormat`).
    APPEND from a tape reads it (`readSelectedTapeFiles`). INCOMPAT is
    a difference in carriage control, not in record format: T.TXT,
    Stream_LF with carriage return, appended to a variable file with
    carriage return said nothing, where sel139's variable and VFC
    print files were INCOMPAT (unconfirmed beyond those).
  - A name with no device is on the default's: after SET DEFAULT
    MUA0:[], DIRECTORY lists the tape (`TapeNameOf`).
  - CREATE of a file on a tape writes it after the last, variable with
    carriage return, no longest record, expiring the day it's made
    (`Session.WriteTapeText`; NEW.TXT on scratch.tap).
  - COPY to `MUA0:[X]V.TXT` writes V.TXT, the directory ignored, as
    before.
  - The labels RMS and the utilities write are dated by the system's
    clock (`MountTable.Clock`, which corevms's `NewSystem` sets), as
    the ACP's own functions' were; they had the host's, and the oracle,
    whose clock starts at VMS's run, failed when run after midnight.
    `TestRMSTapeRCases` starts its clock at the R cases' time too.

- Subtask 6: a program's RMS on a tape (`rms/rmstape.go`), DCL's OPEN,
  READ, and WRITE (`rms/dcltape.go`), and the lexical functions, held
  to the R cases by dclcmd's `TestRMSTapeRCases` (RMS200 run with each
  case's commands, the output held to the capture's) and to the whole
  run by multitest's `TestRMS200Oracle` (subtask 8's, built now: the
  probe run at govax, each case but S00 and S01 held to VMS's capture,
  and the three reels byte for byte). The services go through one
  table (`tapeRABServices`) over one record layer, `tapeRecords`, that
  a program's RAB and DCL's file share. What the run settled, beyond
  the R cases' rules above:
  - **Labels.** HDR2's D record length is the longest record, its
    fixed control, and the count, or the block for none, every D
    format (V.TXT 136, VFC.TXT 50, T.TXT 2048); its form control is
    FORTRAN's 'A', carriage return's ' ', else 'M'. A print file is
    ' ' for COPY's VFC.TXT and DCL's DCL.TXT and 'M' for a program's
    VFC.DAT, with the same HDR3 (`TapeCreate.PrintControlKept`; why,
    unconfirmed). HDR3's end-of-file block is 1 for RMS's files. A
    stream file with no carriage control is given carriage return
    (STM, STMLF, and STMCR.DAT's HDR3 say 02), as COPY gives a
    Stream_LF disk file with none, disk to disk too
    (`copyCarriageControl`). DCL's OPEN/WRITE takes the ACP's
    expiration, the day it's made.
  - **Blocks.** A fixed record doesn't straddle blocks: a block it
    doesn't fit is padded to the block size (FIX.DAT's 2048, 20
    records of 100 and 48 bytes, counted from where the stale data
    past R06's EXP.DAT sat; the padding's character unseen, taken to
    be the circumflex), the last left short. Undefined records don't
    straddle either, and each block is written from one buffer: the
    bytes past the records are the last block's (UDF.DAT's second
    block, 605 bytes then the first block's from 605 on).
  - **COPY from a tape** drops "no spanned records" (LONG.TXT's copy
    49 blocks), leaves a VFC file's control out of its longest
    record, writes undefined records as they come (ods2's writer
    took each to be the longest), and gives a file with a default
    extension whole extensions (TPVAL.EXE, 4 blocks, extend 20: 21
    allocated, the cluster's 20 rounded; `extendedAllocation`).
  - **RHB 0.** A $PUT to a VFC file with no RAB$L_RHB writes FSZ
    zeros as the control, and such a $GET leaves the control out, as
    VMS does (govax's old convention of the control in the record is
    gone; the PPF and sharing tests' fixtures pass it by RHB).
  - **Names.** $PARSE on a tape checks the device only and fills in
    the default directory; $SEARCH's names are `MUA1:[]NAME;1` from
    the tape's place around, then RMS$_NMF, or RMS$_FNF if nothing
    matched. A tape file's name without a period is shown quoted,
    `"NAME".;1` (`ansilabel.ShownName`), and matches `*.*` but not
    `A*.*`. A wildcard F$SEARCH stream on a tape ends when a lookup
    by name has happened since it began (`Session.TapeLookups`; C08,
    F01). F$FILE_ATTRIBUTES opens and closes the file, the tape left
    after it: ALQ 0, EOF 0, DID (4,4,0), BLS the block size; a
    wildcard is RMS$_WLD.
  - **DIRECTORY.** /FULL's name field is 30 wide, 42 past 19
    characters, and its file ID 19 wide on a tape (22 on a disk);
    /DATE=ALL keeps the dates after the revision date on one line,
    one wrap check before Expires. `/COLUMNS=n`, a gap found in F01,
    is carried out: the brief listing in n columns, others side by
    side with names cut to 18 and a "|" (unconfirmed), and it
    conflicts with /FULL, /ACL, and /SECURITY (CLI-W-CONFLICT).
  - **Not imitated.** A $CREATE's and $OPEN's FAB$L_STV, VMS's channel,
    and $DISPLAY's, what was on the stack: govax gives 0, and the
    oracle masks a success's STV.
  - **The hangs.** VMS hung in F$FILE_ATTRIBUTES in C08 and B03; the
    oracle runs C08's part VMS ran (`TestTapeFileAttributes` holds
    the rest), and holds B03 to VMS's record up to the interrupt
    (`rms200Hung`). C06 and C09, and scratch.tap's records from 182,
    are listed for subtask 7 (`rms200Differ`, `rms200ReelDiffer`;
    the reel differ list's -1 is the count of records).

- The author's run finished (22 cases: 20 passed; C08 and B03
  recovered, VMS's F$FILE_ATTRIBUTES hanging), committed with its
  three reels. What the reels settled: U.BIN's "longest 2048" is its
  block, three records of 512 packed into one block of 2048 and the
  rest zeros: an undefined file's last block is padded with zeros
  (`TapeStream.Flush`; a fixed file's is short, F80.DAT's 400; a D
  block's circumflexes). V.TXT;5 isn't on scratch.tap: C06's `APPEND
  V.TXT MUA0:V.TXT;1` found the V.TXT at sequence 13 and wrote past
  its end, and a write on a tape ends the volume there, so V.TXT;5
  (sequence 14) was gone, and `MUA0:[X]V.TXT` took its place; the
  `;1` C09 listed was the other V.TXT, not ;5 renumbered (subtask 7
  makes APPEND do so). DCL's OPEN/WRITE wrote DCL.TXT in blocks of 512,
  VFC with print control, where the mount's were 2048 (subtask 6). Every
  HDR1 on the reels has generation 1, version 0.

- From the F and B cases of the author's run: COPY to a tape refused at
  the create is OPENOUT, not WRITEERR, the output named with the
  default directory and its version (`TapeName.OpenSpec`,
  `TapeCreateError`): write locked, `-RMS-E-WLK` (F01); a longest
  record and its count past the block, `-RMS-E-CRE` over
  `-SYSTEM-F-BADATTRIB` (C01, B01), which the tape ACP's create now
  gives for any caller (`ErrTapeBadAttributes`, `tapeAttributesFit`:
  the FAT's record size at most what a block takes; fixed and
  undefined records' limits unconfirmed). "Erase before deletion" on
  COPY's disk copies from a tape has its rule: bit 1 of the record
  format, VAR, VFC, and Stream_CR marked, UDF, FIX, STM, and Stream_LF
  not, over thirteen files (C03, F01); likely the ACP's
  characteristics carrying FAT$B_RTYPE in their third byte
  (unconfirmed), copied (`tapeCopyCharacteristics`). Also seen, for
  the oracle: B02's /NOHDR3 file named past 17 characters keeps 17
  (`"A_LONG_FILE_NAME_".;1`, quoted, no dot), and once mounted with
  HDR3 again `A*.*` doesn't match it while `*.*;*` lists it; under
  /NOHDR3 a Stream_LF file reads back variable, "maximum 2044 bytes,
  longest 2044" from HDR2; F$FILE_ATTRIBUTES hung again (B03) after
  DVI. Tests: dclcmd's `TestTapeCopy` (the erase mark, write locked)
  and `TestTapeCopyRecordTooLong`.

- Subtask 5: names and DIRECTORY, from the C cases of the author's
  rms200 run, read as it went (the run not yet done). DIRECTORY of a
  tape (`rms/tapedirectory.go`): "Directory MUA0:[]", each file's facts
  from its labels (`tapeEntryAttributes`: HDR3's attributes, EOF1's
  blocks used and allocated, an empty file 0/0, the file ID
  (sequence,section,volume), no revision date, "Version limit: 0", all
  access, the owner VOL2's or the lister's). The listing's writer takes
  entries (`dirEntry`, `listEntries`) from a disk directory or a tape.
  VMS's search order (C02): a search starts at the file the tape is
  at, wraps round, and leaves the tape there; a lookup without a
  wildcard leaves it at the file found, a read after it
  (`TapeFiles`); a name's directory is ignored (`[000000]`, `[FOO]`
  list every file). Two layout rules C02 confirmed, for disks too
  (DEVIATIONS-RESOLVED.md had them unconfirmed): /FILE_ID's column is
  two spaces after the name, 19 wide; a field goes on a new line once
  the line has reached the terminal's width (80: the dates of
  /DATE=ALL past the second, then the owner and protection), not when
  the field would pass it (a 75-column /FILE_ID line took the
  protection, 96 in all). F$SEARCH searches a tape (`Session.Search`);
  F$PARSE takes a tape name by its syntax, the default directory filled
  in (VMS: `MUA0: [RMS200] T .TXT ;1`). COPY's OPENIN for a tape input
  not there names it `MUA0:[]M.TXT;`, its version as given
  (`NotFoundError.Tape`), as VMS did. Tests: rms's
  `TestTapeSearchParse` and the search order in `TestTapeFilesChosen`;
  dclcmd's `TestTapeDirectory`.

  What the capture showed for later subtasks, recorded here: COPY of a
  file whose longest record and count pass the block (M.TXT, 2045;
  BIG.DAT) is refused at the create, `COPY-E-OPENOUT` naming
  `MUA0:[RMS200]M.TXT;1` (the default directory, the input's version),
  `-RMS-E-CRE`, `-SYSTEM-F-BADATTRIB`, then NOTCOPIED, %X106710A2
  (subtask 7); COPY from a tape counts records too, and the disk copy
  keeps the tape file's creation date and loses "Non-spanned"; some
  disk copies got "Erase before deletion", which the originals hadn't,
  by no rule yet seen (V, VFC, SCR, FTN, E, LONG, N; not T, F80, S,
  SLF, U); U.BIN's copy back is "longest 2048" from 1536 bytes (the
  reel will tell whether the block is padded); `COPY T.TXT MUA0:V.TXT;5`
  said `;5` and DIRECTORY showed `;5` while the tape was mounted, `;1`
  after a remount (the reel's HDR1 to tell); `;-1`, `;2`, `;6` FNF.
  DELETE and PURGE are FILNOTDEL and FILNOTPUR over RMS$_IOP, the file
  named `MUA0:[]V.TXT;1`; RENAME on the tape OPENIN
  `MUA0:[RMS200]F80.DAT;1` over IOP, to it NOTSAMEDEV; APPEND to a tape
  file and from one both succeed; SET FILE/PROTECTION PRONOTCHG and
  PROERR over LIB-F-INVFILSPE; SET SECURITY WRITEERR over NOSUCHFILE;
  CREATE/DIRECTORY DIRNOTCRE over INVFILSPE; COPY to `MUA0:[X]V.TXT`
  succeeds; SET DEFAULT MUA0:[] is %X00030001 and SHOW DEFAULT
  `MUA0:[RMS200]`, DIRECTORY then listing the tape; CREATE of a tape
  file works; DCL's OPEN/WRITE, READ (EOF at the end), OPEN/APPEND,
  and OPEN/READ/WRITE all work. F$SEARCH of `MUA0:*.*;*` gave one
  file: F$FILE_ATTRIBUTES's open of it ended the search (not
  imitated; the oracle's to list). The second `L` hung on VMS inside
  F$FILE_ATTRIBUTES, and the case recovered.

- Subtask 4: the utilities on a tape. `FileLocation.Tape`, set by
  `Session.Side` for a name on a drive with a labeled mount
  (`Session.TapeNameOf`, `rms/tapefiles.go`, which splits it); the
  tape's files listed from its beginning with their attributes and
  EOF1's block counts (`MountTable.TapeACPFiles`) and chosen by a name
  (`Session.TapeFiles`); a file's records read and written
  (`ReadTapeFile`, `WriteTapeFile`) through the ACP and `TapeStream`.
  COPY's tape branch (`rms/tapecopy.go`, `Session.CopyTape`, reached
  from dclcmd's `copyFiles`): a tape on either side, a disk, the host,
  or a tape on the other, wildcards, /TEST and /CONFIRM; COPY/LOG counts
  records and names the tape file `MUA0:[]NAME.TYPE;v`, the input's
  version when the output takes its name and `;0` when it names the
  file (tp197's F01). A disk file's attributes go to HDR3 with the end
  of file reset (EFBLK 1, as VMS's files.tap has them,
  `tapeFileAttributes`); its undefined records go as 512-byte pieces
  ("4 records"); a disk file made from a tape file takes its format and
  attributes, the longest record its record size (tp197's "Undefined,
  maximum 512 bytes, longest 2048 bytes"). A host file goes as a copy
  from the host to a disk reads it (text by default, /BINARY 512-byte
  records). A record the tape's blocks can't hold is
  `COPY-E-WRITEERR` over RMS$_RSZ, then NOTCOPIED (`TapeWriteError`).
  TYPE's Go fallback types a tape file (`rms/tapetype.go`); the TYPE
  writers now read a `recordSource` (an ods2 Reader or records in
  memory, `typeRecords`). TYPE itself runs TYPE.EXE, whose RMS reaches
  the tape in subtask 6. Tests: rms's `TestTapeNameOf`,
  `TestTapeFilesChosen`, `TestTapeType`, `TestTapeCopyHost`,
  `TestTapeFileAttributes`; dclcmd's `TestTapeCopy`. Unconfirmed until
  the probe: COPY from a tape counting records; the "Non-spanned" a
  disk copy keeps from the ACP's attributes; a file the output names
  expiring the day it is made (files.tap's long name), one taking the
  input's name never; a name's directory on a tape ignored; a name
  without a version, or `;0`, choosing the first file of each name;
  the WRITEERR message; an input's name in the not-found message shown
  with the default directory (`MUA0:[R200]NOSUCH.TXT;`), which subtask
  5's `$PARSE` on a tape is to make `[]`.

- Subtask 3: `rms.TapeStream` (`rms/tapestream.go`), a tape file's
  records over its blocks (`TapeFile.Stream`): D records with their
  counts for variable, VFC, and the stream formats (the terminator kept
  in the record on the tape, taken off by Get and added by Put), a
  record that doesn't fit starting the next block, each D block padded
  with `^` to the block size; fixed records packed whole, the last
  block short, the padding a fixed block may end with skipped;
  undefined pieces packed, a block read back one record. Errors RSZ
  (`ErrTapeRecordSize`) and RER (`ErrTapeBadRecord`).
  `TestTapeStreamAsVMS` reads each of files.tap's six files into its
  records (TP197T.TXT's lines) and writes them back to VMS's blocks byte
  for byte; `TestTapeStreamBlocks` the rules above;
  `TestTapeStreamOnTape` a file written and read through the ACP.
  Unconfirmed until the probe: a fixed record size that doesn't divide
  the block (the block holds the whole records that fit), a fixed or
  undefined block under ANSI's 18 bytes (written as it is), and VFC's
  control area as the D record's first bytes.

- Subtask 2: the probe `testdata/rms200` (README.md). RMS200.MAR takes
  an RMS service a line (the FAB's settings kept between them) and
  writes the statuses, the FAB, NAM, and XABs, and the records;
  RMS200L.COM writes F$SEARCH's files with their F$FILE_ATTRIBUTES
  items and F$PARSE's fields. SETUP makes fourteen disk files of every
  record format with RMS200; the cases COPY them to SCRATCH and back,
  show the tape (DIRECTORY, TYPE, the lexical functions), try what a
  tape refuses and DCL's file I/O, read tp197's FILES write-locked,
  write BLOCKS with other block and record sizes and /NOHDR3, and take
  RMS200 through RMS002 (formats, BLS, names, refusals, block I/O, the
  FOP options, RWO last). Run at govax, every case passes (only the
  script is tried: govax's RMS refuses the tape throughout). The run
  found RMS200's own bug, FAC with several keywords (FIND changes the
  register FLAGS kept its table in), fixed. EXIT at the console, which
  the crashed program's EXIT reached, ends govax there by design
  (`vax.console.exit`), not a gap.

- The survey, decisions, and subtasks written (subtask 1), from the
  File Applications guide (1.3.1.6, the record formats, 9.2.9), the
  RMS reference manual (FAB$W_BLS, MRS, XABPRO$B_MTACC, $ERASE,
  $NXTVOL, $SPACE), tp197's F01 and `files.tap`, and Phase 199's code.

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
