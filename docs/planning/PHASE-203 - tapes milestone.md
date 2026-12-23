# Phase 203 — The milestone, USING-TAPES.md, close-out

**Status:** started 2026-12-22. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C).

## Goal

The tape program's milestone (Phase 197's Goal): one script run against
govax and VMS on simh, its captures and tapes held together;
`docs/USING-TAPES.md`, the user's manual for tapes with a user's account
of the `.tap` format; `govax tape` finished; the reel-stepping
convenience; the security review; the program's close-out (the
author's item 7).

## Survey

What the phases before it left (2026-12-22):

- **The tapes themselves** are done through Phase 202: the drives and
  reels (197), the magtape driver and foreign mounts (198), ANSI
  volumes and the tape ACP (199), RMS and DCL on tape with volume sets
  (200), BACKUP on tape across reels (201), image and incremental
  backup and SET MAGTAPE (202). Each is held to its probe by a
  multitest oracle: tp197, drv198, ans199 and ans199b, rms200 and
  rms200b, bck201, inc202, mag202.
- **The probe language** has what the milestone needs: blank reels and
  reels copied from fixtures (`TAPE name [FROM file] AS file`), blank
  disks (`DISK`), `TAPE_LOAD ... CAPACITY m` for a set across reels,
  `DISK_LOAD`, and files sent and fetched. simh's attach scan of a reel
  (`ATTACH -V -L`, TAPE-FORMAT.md section 10.2) had no way in: this
  phase gives TAPE_LOAD a SCAN argument (done, below).
- **`govax tape`** (`cmd/govax/tape.go`) lists a reel's records and tape
  marks, checks it, creates blank reels, and trims a stale tail. It
  knows nothing of labels or files. rms, on the other hand, works on
  host files with no VAX running (internal/exchange builds a session
  over a container that way), and its COPY of host files to and from a
  labeled tape is one function, `Session.CopyTape`. The host tool can
  call the same code, so a tape `govax tape build` writes is the tape
  COPY would write.
- **Volume sets in a single-user govax** can't be done today: a volume
  switch asks the TAPES operators, and in a single-user system nobody
  can answer, so an RMS operation fails at once; BACKUP's prompt is
  asked, but nothing can load the reel meanwhile but a script's ATTACH
  REEL. Decision 9's reel stepping was never built.
- **Documents.** `docs/USING-TAPES.md` doesn't exist. USERS-GUIDE.md
  covers tapes command by command (MOUNT and DISMOUNT, "Files on a
  tape", SET MAGTAPE, BACKUP); VAX-VMS-INTERNALS.md's section 8.9 covers
  the layers; MACRO32-MANUAL.md has two tape examples ("Reading and
  writing a tape", "A file on a tape with RMS"). SECURITY.md never
  mentions tapes.

## Decisions

1. **The milestone probe, `testdata/ms203`**, is Phase 197's four parts
   in one script: files to a labeled tape and back; a week of backups
   (an image save with /RECORD, two incremental saves on the same reel,
   and the image and incremental restores to a blank disk, compared
   with the volume); a save set across two reels; and a tape govax
   wrote (a fixture made by `govax tape build`) mounted, listed, and
   read on the VAX, attached with SCAN YES so that simh's scan of it is
   in the capture. The other direction, the tapes VMS wrote read on
   govax, is the oracle's own test: the reels the run brings back are
   attached to a govax and read there.
2. **`govax tape` finished over rms**, in a new package,
   `internal/tapehost`: a reel opened on the host as a drive of its
   own, through rms's mount table and a session. `govax tape files`
   lists a labeled tape's files as DIRECTORY/FULL does; `extract`
   copies them to a host directory; `build` initializes a reel and
   copies host files to it. Each is COPY's or DIRECTORY's code, so the
   rules (record formats, text and binary, a volume set's next reel)
   are the ones the VAX side has.
3. **Reel stepping is a stacker.** A reel attached with stepping
   (SYSMAN's CONTAINER ATTACH/STEP, the command line's
   `--attach-step`) is followed, when it is unloaded, by the next in
   its series: the last run of digits in its name counted up, its width
   kept (`WEEKLY_01.TAP`, `WEEKLY_02.TAP`), as a DEC tape loader loaded
   the next cartridge. The next file is made blank only with /CREATE;
   without it, a missing file ends the series. Each step is an attach
   by the one place that decides attaches (`dclcmd/containers.go`),
   with the rights of the process that asked for the stepping, so a
   step can reach nothing the first attach couldn't. An RMS volume
   switch that finds a reel the stacker loaded takes it as REPLY/TO's
   answer without asking the operators, and initializes a blank one it
   made with the label asked for, as REPLY/INITIALIZE_TAPE would;
   BACKUP still asks its question, which the user at the terminal
   answers. *(As built: a blank reel is answered as REPLY/BLANK_TAPE,
   which doesn't read it; a request with no label gets BACKUP's next
   label rule; and BACKUP, finding the next reel loaded, asks nothing
   but its label check. The stacker serves only forward requests: a
   REMOUNT, and a blank reel for a read, go to the operators. See the
   log.)*
4. **`docs/USING-TAPES.md`** is a user's manual, following
   STYLE-GUIDE.md, citing no phase numbers: tapes from a user's view,
   every part, and the `.tap` format told for a user.
5. **The security review is Survey 3**, an appendix of SECURITY.md:
   its findings numbered S3-n, fixed in the phase where they can be,
   folded into the guide.

## Subtasks

1. The survey, decisions, and subtasks; TAPE_LOAD's SCAN in every
   connection. (done 2026-12-22)
2. `internal/tapehost` and `govax tape files`, `extract`, and `build`.
   (done 2026-12-22)
3. Reel stepping (Decision 3). (done 2026-12-22)
4. The milestone probe `testdata/ms203` written, its fixture built by
   `govax tape build`, run at govax; handed to the author for the simh
   VAX. (done 2026-12-22; the author's run to come)
5. `docs/USING-TAPES.md`. (done 2026-12-22)
6. USERS-GUIDE.md's chapters pointed at it, HELP, VAX-VMS-INTERNALS.md's
   section 8.9 finished, MACRO32-MANUAL.md's tape examples checked. (done 2026-12-22)
7. The security review, SECURITY.md's Survey 3: tapes at a remote
   terminal under the host lock, `containers.json` and stepping, the
   decoders' fuzzing. (done 2026-12-22)
8. `TestMS203Oracle`, after the author's run, and the reels VMS wrote
   read on govax. (done 2026-12-22)
9. Close-out: PLAN.md's summary, CLAUDE.md, the follow-up list, the
   author's hands-on check. (done 2026-12-22)

## Probe

`ms203` (`testdata/ms203`), the milestone script, run on govax and on
the author's simh VAX; its captures and tapes are held together by
multitest's `TestMS203Oracle`.

## Where things stand

The phase is done (2026-12-22), and with it the tape program (Phases
197–203): the author's run of `testdata/ms203` passed on VMS 7.1,
govax matches it in every case, and each side reads the other's reels.
PLAN.md's summary and CLAUDE.md are written, and the author's hands-on
check of Phases 202 and 203 passed (2026-12-22).

Follow-ups, to carry into the close-out's list:

- Not yet supported: DCL's READ of a file across a volume set; `$MOUNT`
  of a tape or a volume set (MOUNT's own path does both); user labels
  (UHL and UTL).
- Unconfirmed, govax's own rules: the stacker's (it serves only forward
  requests, `stackerServes`; a blank reel answered as REPLY/BLANK_TAPE;
  a request with no label labelled by `NextVolumeLabel`, or answered
  with the reel's own VOL1 label when reading; at most 8 refused reels
  a wait; at most 99 blank reels a series); COPY of an empty labeled
  tape as SEARCHFAIL over `RMS$_FNF`; INITIALIZE of another user's
  mounted tape as `DEVMOUNT` rather than `DEVALLOC`; CONVERT's buffer
  for an undefined-format input (the longest record, else the maximum,
  as DIFFERENCES's).
- DEVIATIONS.md's Phase 203 entry: a vertical tab's four line feeds past
  the one run that fits them, a record's LF sent alone by VMS, and the
  form feed's CR.
- VMS read a reel govax wrote (ms203's G01), and govax read every reel
  VMS wrote in ms203, a volume restored from one held to VMS's own
  restore.

## Progress log

### 2026-12-22

- The author's hands-on check of Phases 202 and 203 passed: `govax
  tape build`, `files --full`, `add`, and `extract`, the reel then read
  on govax; a stacker carrying a BACKUP across reels without the
  operator, and DISMOUNT loading the next reel; another user's private
  tape refused (`RMS-E-DNR`, `DEVALLOC`); COPY of quoted host files
  into one; USING-TAPES.md and SECURITY.md's Appendix D read.
- Subtask 9: the close-out. PLAN.md's summary of the phase and its
  index row, CLAUDE.md's phase list and SECURITY.md's surveys, and
  "Where things stand" as the follow-up list. The author's hands-on
  check of Phases 202 and 203 follows.
- Subtask 8: the oracle. The author's run of `testdata/ms203` on simh
  passed all 11 cases. Their simh connection needed TAPE_LOAD's SCAN
  (subtask 1's) added to their copy; simh's scan of the GOVAX reel found
  it clean (19 records of 80, 1,536, and 2,048 bytes, 7 tape marks).
  `TestMS203Oracle` now holds govax's run to VMS's capture, case by
  case after inc202's masks, and govax's reels to VMS's by shape;
  `TestMS203VMSReels` restores VMS's WEEK at govax and holds the volume
  to VMS's own restore with BACKUP/IMAGE/COMPARE, restores MV.BCK across
  both reels through a stacker, and reads FILES on the host. Seven of
  the ten cases matched at once; the other three showed three gaps,
  fixed here:
  - INITIALIZE's owner name (W04). VMS 7.1's `INITIALIZE DUA2: MS203`
    by SYSTEM, no qualifiers, left the home block's owner name blank
    (source.dsk at offset 0x1E4, and the image save's volume record),
    though the DCL Dictionary says the default is your user name.
    govax now writes no owner name unless /USER_NAME gives one; the
    rule for /OWNER_UIC (Phase 202's) is the same rule. HELP
    INITIALIZE and USERS-GUIDE.md say so.
  - `$GET` of undefined records (F02, G01). The RMS manual's $GET says
    an undefined-format record is as long as the buffer, RAB$W_USZ.
    govax read such a file as records of its maximum record size, the
    last padded to it from the block. `$GET` now reads USZ bytes, the
    last record short at the end of file (`undefinedAt`); a `$FIND`
    reads the maximum record size. DIFFERENCES' and CONVERT's reader
    gives as its buffer the file's longest record, or its maximum
    record size when it records no longest: VMS's DIFFERENCES read the
    file of 1,300 bytes (maximum 512, no longest) as 512, 512, and 276,
    and its copy from tape (longest 2,048) as one record. Unconfirmed
    for CONVERT, which no probe has given an undefined-format file.
  - A vertical tab at the terminal (F02, G01). VMS 7.1 turned a VT in a
    written record into line feeds; govax sent it as it was. govax now
    sends four, each a row counted toward the page (`ttVerticalTabLines`),
    which fits the one run where the LF and VT crossed a page (29 line
    feeds, the form feed's a whole 24). DEVIATIONS.md's new Phase 203
    entry has what the records leave open: the count past that run, the
    record's LF sent alone by VMS, and the form feed's CR.

- The follow-up from COPY's quoted lists, done: concatenating host
  files. `COPY "/a","/b" ALL.TXT` copied the first by its name as
  messages show it, in quotes, which COPY then took for a VMS name
  (`RMS-F-FNM`). After that, the append had no output's name, since a
  host input's result names its output in `Dest` alone (`RMS-F-RER`).
  rms's `SearchedFile` now carries a host file's path (`Host`,
  `CopySource`), which both the concatenation and `/NOCONCATENATE`
  copy from, and the output's name falls back to `Dest`. The DCL
  reader took `V.TXT,"/path" X` as a qualifier at the slash inside the
  quotes: a bare token that stops inside quotes now runs on past the
  closing quote, as quotes inside a DCL parameter protect what they
  hold (`NODE"USER PASS"::F` too). The split at a separator comes
  first, so `PROMPT="vax$ "` is still a keyword and its value. dclcmd's
  `TestCopyConcatenateHostFiles`, dcl's `TestReadTypedValueQuotedList`'s
  new cases; USERS-GUIDE.md's COPY concatenation paragraph.
- Subtask 7 done: SECURITY.md's Appendix D, Survey 3, "tapes in a
  multiuser system", seven findings numbered by severity. S3-1 (High),
  another job's private tape. S3-2 (Medium), a reel's physical end.
  S3-3 (Low), a series' blank reels. Four Info findings: a stacker's
  authority, the drives' protection, a reel with no capacity
  (accepted), and the host-side tools and readers. The code's
  citations were renumbered to match. The guide carries the results in
  sections 1.3 (reels and stackers through the host lock), 2.2 (the
  tape drives), 2.3 (the tape template), 3.2 (`containers.json`'s
  reels, `vax.tape.capacity`), 4.1 (reel files 0600), and 7 (a reel
  without a capacity). The index and the contents list Appendix C,
  which the contents had lacked, and D. USERS-GUIDE.md, USING-TAPES.md,
  HELP CONFIGURATION KEYS, and VAX-VMS-INTERNALS.md describe the
  physical end, the series limit, and a private tape's refusals.
- Subtask 7: another job's private tape. The private-tape probe at
  first had an empty tape, so ALICE's DIRECTORY found nothing and the
  check passed. Once CAROL's tape held a file, ALICE listed it and typed
  it: MOUNT refused ALICE the drive (`DEVALLOC`), but DCL's file
  commands, F$SEARCH, F$FILE_ATTRIBUTES, and a program's RMS reached
  the files. The reach rule of Phase 148 (`Environment.VolumeReach`)
  asked only disks' mounts, and rms's tape lookups never asked it. Now
  `VolumeReach` rules a tape's mount by its owner too. rms finds a tape
  for a process only through `lookupTape`, as it finds a disk through
  `lookupVolume`, and the Session's tape methods that take a device ask
  `reachTape`. `TestNoUncheckedVolumes` holds rms to it: a tape lookup
  (`TapeMounted`, `labeledMount`, `readyMount`, `TapeACP...`) outside
  the check is named with its reason. ALICE's tries now end as a private
  disk's do: `-RMS-E-DNR`, with `-SYSTEM-W-DEVALLOC` where the utility
  shows the STV. The probe's twelve tries are each held to their
  refusal; without the fix, seven of them reach CAROL's file. The
  channel paths (`$QIO` to the drive, the tape ACP's functions) were
  already closed, since `$ASSIGN` refuses another job's allocated drive.
  INITIALIZE says `DEVMOUNT` where VMS may say `DEVALLOC` first
  (unconfirmed: no probe had two users at one drive).
- Subtask 7, the review's fixes and probes. A reel's file had no
  physical end: a drive with a capacity wrote on past its EOT for as
  long as a program went on writing, so a user who could mount a drive
  could fill the host's disk. A reel now has one (`tapeimage`'s
  `PhysicalEnd`): its capacity and a tenth more, at least a megabyte.
  A write past it fails with nothing written, the driver's
  `SS$_ENDOFTAPE` with a count of 0 (rms's `TapeEOT`), as a real
  drive's tape runs off its reel. A series with `/CREATE` made a blank
  reel at every DISMOUNT without limit, the number widened past 99; it
  now creates at most 99 (`maxStackerCreated`, dclcmd/reelstep.go), the
  operators told why the series ended. multitest's `tapesec203_test.go`
  probes what a remote user can do: a series a remote operator started
  from the container list goes on after that operator logs out, each
  step reading the list again and ending at a name it lacks;
  with the host locked, `/STEP` and `/CREATE` by host path are refused
  even with SYSPRV, and no file is made; and an unprivileged user can't
  mount a drive by the TAPE template's protection, nor reach a labeled
  tape another user has mounted, even with the drive open to the world.
  The decoders were fuzzed (tapeimage's `FuzzTape`, ansilabel's
  `FuzzParse` and `FuzzFileSpec`, backup's `FuzzRead`). `FuzzFileSpec`'s
  check refused a relative version (`0;-1`), which Phase 200 made
  legal; the check was wrong, not the parser, and the case is a seed.
- Subtask 6: USERS-GUIDE.md points to USING-TAPES.md beside its list of
  manuals, at the tape bullet of "Containers in drives", and at "Files
  on a tape"; HELP GOVAX has a Tapes topic (the help library
  regenerated); VAX-VMS-INTERNALS.md's section 8.9 has two new
  paragraphs, stackers (the stepper, `stackerServes`, a lost mount)
  and tapes on the host (`internal/tapehost`, imported only by
  cmd/govax). MACRO32-MANUAL.md's two tape examples, TAPES and SQUARES,
  ran at govax exactly as printed, and now stay so: dclcmd's
  `TestManualTapeExamples` reads each program and its session from the
  manual, types the session, and holds every command's output to the
  manual's.
- Subtask 5: `docs/USING-TAPES.md`, the user's manual for tapes, written
  to STYLE-GUIDE.md and citing no phases: tapes in govax, tape images
  told for a user (records, tape marks, the end of the data, capacity,
  `govax tape list` of a labeled reel), the drives, loading and
  unloading, labeled tapes, programs, volume sets and REPLY, stackers,
  foreign tapes and SET MAGTAPE, a week of backups on one reel, `govax
  tape` on the host, exchanging reels with SIMH (from the simh
  connection's TAPE_LOAD and TAPE-FORMAT.md's section 10.3), and what
  is not yet supported (DCL's READ across a set, `$MOUNT` of a tape,
  user labels). Every example was run at govax (node GOVAX) but SIMH's
  `sim>` commands. Gathering them found the gaps fixed above (COPY of an
  empty tape and of a quoted list, `govax tape extract`'s directory and
  messages, the stacker's backward requests). Each link resolves. It
  says only that govax's reels match VMS's record for record: VMS
  mounting a reel govax wrote is ms203's G01, still to run.
- A stacker bug, found writing USING-TAPES.md's examples: after a file
  was written across two stacked reels, DIRECTORY's search wrapped
  around to the set's first volume (REMOUNT), and the stacker answered
  by stepping forward, taking each blank reel as a new volume to
  initialize for a read, which failed ("I/O error initializing
  volume", "parity error"): ten blank reels were made before the
  operators were asked. The stacker now serves only what a sequential
  loader can: no REMOUNT, and a blank reel only for a volume wanted
  for writing (`TapeVolumeNeeded.Write`, set for a write's switch;
  corevms's `stackerServes`). Unconfirmed, govax's own rule.
  After a switch given up, the drive held a reel that wasn't the
  mount's volume, and the next TYPE or COPY failed with RMS-F-DEV or
  BADFILESPEC: the ACP now marks the mount lost (`tapeACP.lost`), and
  the next function asks for its volume again (`readyMount`), leaving
  the stranger's reel in the drive. DIRECTORY, TYPE (TYPE.EXE,
  DCLSHR.EXE rebuilt), and COPY report the failure as VMS 7.1's
  DIRECTORY did after a REMOUNT aborted, RMS$_FND over SS$_ABORT, the
  file named `MUA0:[]NAME.TYPE;`: RMS$_FND joins the statuses whose
  STV the utilities show (`secondaryShown`, dclfiles.pli).
  `TestContainerStepBackward`; USERS-GUIDE.md's stacker paragraphs.
- `govax tape extract` creates its directory when it doesn't exist
  (it failed with rms's "destination must be a directory"), and a
  missing reel, a missing file to add, and a `--select` that matches
  nothing are reported in plain words, the host's own error for a
  file (`TestTapeHostFailures`).
- Two gaps in COPY, found gathering USING-TAPES.md's examples. A
  wildcard COPY from a labeled tape with no files reported a disk's
  name over `RMS$_DNR` (`MUA1:[SYSMGR]*.*;`); it is now SEARCHFAIL
  naming `MUA0:[]*.*;` over `RMS$_FNF`, as TYPE's search
  (`TestTapeCopyEmpty`; unconfirmed, VMS's COPY of an empty tape not
  probed). And `COPY "a","b" []`, a list of quoted host files, was
  MAXPARM or IVQUAL: the DCL reader ended the value at the closing
  quote. A quoted string with a comma after it now continues the value,
  its quotes kept, and COPY unquotes each element as DCL unquotes one
  value (`dcl`'s `TestReadTypedValueQuotedList`, dclcmd's
  `TestCopyQuotedHostList`). Concatenating host files into one output
  (`COPY "/a","/b" ALL.TXT`) still searches them as volume files, as
  it did unquoted: a follow-up.
- Subtask 4: the milestone probe, `testdata/ms203`. Eleven cases in
  four parts (README.md): F01 and F02, files to a labeled reel and
  back; W01 to W05, a week of backups on one reel (inc202's volume
  maker and changes, sent from there) restored to a blank disk on
  Thursday; M01 and M02, a save set across two reels of a million
  bytes (bck201's data maker); G01, `fixtures/govax.tap`, built by
  `govax tape build` and `add` (`mkfixtures`), loaded with SCAN YES,
  mounted read-only on MUA2:, listed, typed, copied back, and
  compared. Its labels follow VMS's own for such files (HDR2
  `D0204802048` for text, as COPY wrote TP197T.TXT; `F0204800512` for
  the binary). multitest's `TestMS203Oracle` runs it at govax (11 of
  11 cases pass, in about two seconds) and reads the reels govax wrote
  on the host through `tapehost`: FILES's files the bytes sent, GOVAX
  unchanged. A mistake of mine found by the run and fixed in the
  script: `DIFFERENCES [.F02]X X` compares a file with itself, since
  the second specification is defaulted from the first, on VMS as on
  govax; the comparisons name the original first. MS203B.BIN, sent as
  undefined 512-byte records, comes back from the tape as one 2,048-byte
  record padded with zeros, as VMS 7.1 wrote U.BIN (rms200), so
  F02's DIFFERENCES of it finds one difference at govax; F02 lists it
  in full so that VMS's run shows its own. Handed to the author:
  `govax probe --connection simh testdata/ms203`.
- Subtask 3: reel stepping. rms carries a stepper on a reel's
  attachment (`rms/reelstep.go`, `AttachOptions.Step`), called by
  `detachReel` once the reel is out, so every unload steps: IO$_UNLOAD,
  DISMOUNT, SET MAGTAPE/UNLOAD, and a volume set's switch.
  `NextReelName` counts up the last run of digits in the file's name,
  its width kept (not the directory's or the type's digits). dclcmd
  makes the stepper (`dclcmd/reelstep.go`) in `AttachContainer`, the
  one place, from the attach that asked: a trusted series stays
  trusted, a listed one looks each next name up in the list read again
  (failing closed), and a path series, having passed OPER and the host
  gate once, only changes the number in the file's name. Without
  Create a missing file ends the series. The operators (DISKS,
  DEVICES, and TAPES) are told of each reel loaded and of a series'
  end (`ContainerStepped`, `ContainerSeriesEnded`, govax's words).
  SYSMAN's CONTAINER ATTACH/STEP, SHOW's "stepping", STEPDISK and
  NOSERIES in both facilities; `--attach-step` and
  `--attach-step-create`, refused for a disk drive too.
  `TapeVolumeWait` takes a stacker's reel (`ReelStacked`) at once,
  nobody asked, which works in a single-user govax. Three things the
  decision didn't foresee, settled while testing (unconfirmed, govax's
  own choices): a blank reel is answered as REPLY/BLANK_TAPE (the
  INITIALIZE_TAPE answer reads the reel first, and a blank one reads
  as an I/O error); a request with no label (a set mounted with one
  label, written past its end) labels the blank reel by BACKUP's rule,
  now `rms.NextVolumeLabel`, shared (SET1, SET102); and a request with
  no label read past the first volume replies with the reel's own VOL1
  label, as an operator reads it off the reel, the set's identifier
  still checked. A refused stacker reel is unloaded and the next taken,
  at most 8 times a wait, and never past a write-locked refusal, so a
  /CREATE series on a write-locked drive can't make reels without end.
  A gap fixed on the way: a wait whose stacker reel was refused asked
  the operators and then waited forever in a single-user govax, since
  the "nobody can answer" check came only before the first step; both
  waits (dclcmd's and corevms's) check after each step now. BACKUP
  across reels needs no prompt with a stacker: its mount of the next
  volume finds the reel loaded (checked at a scratch govax; the label
  check still asks OVERWRITE of a blank reel). Tests: sysman's
  `TestContainerStepRefused`, `TestContainerStepDismount`,
  `TestContainerStepVolumeSet` (1.2 MB copied to a /CAPACITY=1 series
  and back, no operator asked either way), rms's `TestNextReelName`
  and `TestNextVolumeLabel`, cmd/govax's `TestRun_attachTape`.
  USERS-GUIDE.md (the options table, "Files on a tape"'s stacker
  paragraphs, BACKUP's), SYSMAN's HELP.
- Subtask 2: `internal/tapehost` opens a reel on the host in a tape
  drive of its own mount table (MUA0:), acknowledges it as PACKACK
  does, and mounts its labeled volume as MOUNT does with the volume's
  own label; `Build` initializes a new reel first (a file replaced is
  emptied, since a write leaves what was after it). Listing is
  `Session.Directory`, copying `Session.CopyTape`, so nothing about
  tapes is new code. `govax tape files [--full]`, `extract [--select]
  FILE [DIR]`, `build [--binary] [--replace] FILE LABEL [HOST...]`, and
  `add` (not in the plan, but `build` alone can't make a tape of text
  and binary files) are `cmd/govax/tapehost.go`. Tested by building,
  adding, listing, and extracting, and by reading tp197's FILES1, the
  reel VMS 7.1's COPY wrote: its six files listed and TP197T.TXT
  extracted as the file sent. A gap fixed in COPY on the way: a copy
  from a tape to a host file named its source `NAME.TYPE;n`; it is
  `MUA0:[]NAME.TYPE;n` now, as VMS's COPY/LOG names a tape file
  (rms200's capture). USERS-GUIDE.md's command table, synopsis, and an
  example run on govax.
- Subtask 1: the survey, the decisions, and the subtasks. TAPE_LOAD
  takes SCAN YES in every connection: simh's attaches the reel with
  `-V -L`, so its attach scan lists the reel's records and tape marks
  and reports anything malformed; govax's and the manual connection
  accept it and change nothing. SCRIPTING.md's table says so.

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
