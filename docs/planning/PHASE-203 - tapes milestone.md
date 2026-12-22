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
   answers.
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
3. Reel stepping (Decision 3).
4. The milestone probe `testdata/ms203` written, its fixture built by
   `govax tape build`, run at govax; handed to the author for the simh
   VAX.
5. `docs/USING-TAPES.md`.
6. USERS-GUIDE.md's chapters pointed at it, HELP, VAX-VMS-INTERNALS.md's
   section 8.9 finished, MACRO32-MANUAL.md's tape examples checked.
7. The security review, SECURITY.md's Survey 3: tapes at a remote
   terminal under the host lock, `containers.json` and stepping, the
   decoders' fuzzing.
8. `TestMS203Oracle`, after the author's run, and the reels VMS wrote
   read on govax.
9. Close-out: PLAN.md's summary, CLAUDE.md, the follow-up list, the
   author's hands-on check.

## Probe

`ms203` (`testdata/ms203`), the milestone script, run on govax and on
the author's simh VAX; its captures and tapes are held together by
multitest's `TestMS203Oracle`.

## Where things stand

Started 2026-12-22.

## Progress log

### 2026-12-22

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
