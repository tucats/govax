# Phase 197 — Tapes: the plan, tape containers, and the drives

**Status:** planned 2026-12-20 and reviewed by the author the same day
(every question answered: "The review (2026-12-20)", written into Part
B). This doc holds the tape program's plan (Parts A to C) and Phase
197's own subtasks. The program runs from Phase 197 to Phase 203; each later phase
gets its own doc when it starts.

The author's request (2026-12-20): virtual tape support in govax, the
tape container being simh's `.tap` image (`docs/planning/TAPE-FORMAT.md`,
a clean-room specification), and VMS on the author's simh VAX the
benchmark for everything above the format. In the author's words, the
work involves:

1. VMS devices that emulate tape drives, MU-class at a minimum.
2. A driver for the MU devices that implements the container format,
   and the API through which `$QIO` and the other services manipulate a
   tape, from the VMS documentation as well as TAPE-FORMAT.md.
3. Probes of how VMS and RMS use the format on simh. The objective is
   byte-for-byte compatibility with simh's `.tap` files, so they can be
   used to exchange data.
4. VAX programs that allocate a drive, request a mount, write and read a
   tape, and dismount and detach correctly.
5. govax's DCL and RMS on tape as on the simh VAX: COPY to a tape, and
   DIRECTORY of a tape, working as they do there.
6. BACKUP's tape operations as documented and as simh's VMS does them,
   including incremental backups, the files' backup dates updated, and
   incremental save sets written to tape.
7. Documentation for the user, likely a new manual,
   `docs/USING-TAPES.md`, covering every user-facing part, with a
   user's version of TAPE-FORMAT.md.

The author asked for the phases to be shaped as our phase design
process shapes them, with as many subtasks as a phase needs, each one
non-breaking when committed.

## Goal

A govax system has tape drives, `MUA0:` to `MUA3:`. A `.tap` file goes
in a drive as a container goes in a disk drive (Phase 191), and from
then on the tape behaves as it does on VMS 7.1 on simh: `$QIO`'s
logical and physical functions, INITIALIZE and MOUNT of ANSI-labeled
volumes and of foreign ones, RMS's sequential files on tape, COPY,
DIRECTORY, TYPE, and BACKUP, with volume sets and incremental backups.
A tape written by govax is read by VMS on simh, and the reverse; for the
same sequence of operations, the two `.tap` files are identical byte
for byte, apart from what two systems can't share (dates, and fields a
probe masks).

### The milestone (when the program is done)

One terminal script, run against govax and against VMS on simh through
the usual connections:

1. INITIALIZE a tape, MOUNT it, COPY a few text and binary files to
   it, DIRECTORY it (brief and /FULL), COPY them back and DIFFERENCES
   them, DISMOUNT/UNLOAD.
2. A week of backups: BACKUP/IMAGE/RECORD of a volume to a tape, then
   two BACKUP/RECORD .../SINCE=BACKUP incrementals to the same tape,
   then BACKUP/INCREMENTAL restores of the set into an empty container,
   and a check that the result equals the volume.
3. A save set that doesn't fit on one reel: the capacity reached, the
   next volume asked for, the next reel attached, and the set read back
   across both.
4. The tapes swapped: those govax wrote read on simh, those simh wrote
   read on govax, and simh's `ATTACH -V -L` scan of govax's tapes clean.

The milestone's captures from both systems are held together by a
multitest oracle, and the tapes from both by a byte comparison with
masks.

## Sources

- `docs/planning/TAPE-FORMAT.md`: the `.tap` format, simh's operations
  on it, its drives' state, and how simh's VAX controllers use it
  (Appendix C, the key points). Written by the "dirty" side of a
  Chinese wall: **the clean side, govax, never opens simh's source**,
  and settles what the document leaves open by experiment.
- *VSI OpenVMS I/O User's Reference Manual*, chapter 3, "Magnetic Tape
  Drivers" (the functions, their modifiers and statuses, `$MTDEF`'s
  characteristics, the IOSB, logical end-of-volume detection), and
  chapter 1's magnetic tape parts (the FIB on a tape: FIB$V_REWIND,
  FIB$V_CURPOS, FIB$W_CNTRLFUNC's REWINDFIL, REWINDVOL, POSEND,
  NEXTVOL, SPACE, CLSEREXCP; the tape attributes ATR$C_BLOCKSIZE and
  the HDR1 ones). Text: `community_2026/vsi-openvms-io-user-s-reference-manual.txt`.
- *Guide to OpenVMS File Applications* (7.3), 1.3, "Magnetic Tape
  Concepts": the ANSI layout (Figures 1–6 to 1–10), VOL1, VOL2, HDR1
  to HDR4, EOF and EOV labels, file names and generation numbers,
  Julian dates, record formats F and D, padding with `^`, block and
  record lengths, HDR2's implementation-dependent field and HDR3's RMS
  attributes. Text: `vms-file-applications-7.3.txt`.
- *HP OpenVMS System Management Utilities Reference Manual A–L*, chapter
  7, BACKUP: save sets on tape (17 characters, no directory or version),
  BACKUP mounting tapes foreign itself, /LABEL, /REWIND, /DENSITY,
  /INITIALIZE, /TAPE_EXPIRATION, /RELEASE_TAPE, the label prompts
  (QUIT, NEW, OVERWRITE), multivolume save sets and their labels, and
  the incremental examples (/RECORD, /SINCE=BACKUP, /INCREMENTAL).
  Text: `VMS SYSAdmin I.txt` (and `VMS SYSAdmin II.txt`, M–Z).
- The DCL Dictionary (7.3-1): INITIALIZE, MOUNT, DISMOUNT, ALLOCATE,
  COPY, DIRECTORY, SHOW DEVICE on tape. The *OpenVMS User's Manual*
  (`OVMS_731_USERS.txt`): tapes from a user's view.
- ANSI X3.27-1978, the labeled-tape standard: we have no copy. The File
  Applications guide and VMS's own tapes stand in for it.
- VMS's output on the author's simh VAX (VAX 8600, TQ controller,
  `MUA0:` a TU81): the probes below.

The four text extracts named above were made for this survey and saved
beside their PDFs in the corpus.

---

# Part A — The survey (first pass, 2026-12-20)

## A.1 What govax has today

Nothing of tapes but names:

- `vmsdef` has `$DCDEF`'s DC$_TAPE and the tape DT$_ codes (TU81 among
  them), `$IODEF`'s tape functions and modifiers (IO$_SKIPFILE,
  IO$_WRITEOF, IO$M_REVERSE, ...), `$FIBDEF`'s tape fields
  (FIB$C_REWINDVOL, FIB$V_CURPOS), ATR$C_BLOCKSIZE, `$SSDEF`'s
  ENDOFTAPE, ENDOFVOLUME, TAPEPOSLOST, DEV$M_SQD, the FAB's tape FOP
  bits (POS, RWO, ...), and MOUNT's tape messages (ILLANSIBS, VOLOERR,
  NOVOLACC, TAPEPOSLOST). **`$MTDEF` and `$MT2DEF` are missing**: the
  MT$ characteristics and densities.
- `io`'s device classes have no tape class or tape types.
- Phase 192's device templates include TAPE (owner SYSTEM, S:RWPL,
  O:RWPL, G:R), so a tape drive's profile is ready.
- `mountrtl` (`$MOUNT`) knows MNT$_BLOCKSIZE, RECORDSIZ, and UCS as a
  tape's items and refuses them (ILLOPT), as it refuses a tape mount.
- BACKUP accepts the tape qualifiers on a disk save set (Phase 196) and
  changes nothing for them. It writes XOR redundancy groups
  (`/GROUP_SIZE`, default 10), has `/RECORD` (backup dates set) and the
  `/BACKUP` date kind for /SINCE and /BEFORE. It has no `/IMAGE`, no
  `/INCREMENTAL`, and no `/SINCE=BACKUP` keyword.

## A.2 The seams a tape fits

- **Drives.** `corevms/drives.go` gives a system the first eight units
  of every disk controller from the start (`D[A-Z][A-Z][0-7]`), empty
  until a container is attached, a record made when something first
  names one. Tape drives fit the same pattern: `MU[A-Z][0-7]`, of which
  govax would have `MUA0:` to `MUA3:` as the author's simh does.
- **Containers.** Phase 191's attachment model is a pack in a drive:
  SYSMAN CONTAINER ATTACH, DETACH, and SHOW, `--attach`, MOUNT/CONTAINER,
  `containers.json` (the one way through the host lock), OPER, the
  operators told of each attach. A reel of tape is the same idea; the
  file is a `.tap` instead of a disk image. The attachments live in
  rms's mount table (`rms/attach.go`).
- **The driver.** `corevms/qio.go`'s `ioDrivers` maps a device class to
  a function table (terminal, mailbox, disk, null). The tape's is a
  new table. The disk driver's ACP functions call into rms, which owns
  the medium (`rms/acp.go` over `ods2`); a tape's should too, so that
  one owner holds the tape's position.
- **Device security.** Phase 192's check (`deviceAccess`) and its
  function table (a read R, a write W, a physical function PHY_IO)
  extend to the tape functions; logical I/O to a foreign-mounted tape
  needs no privilege (the I/O manual, 3.3).
- **The mount engine.** `dclcmd`'s MountVolume, reached by `$MOUNT`
  through `corevms.VolumeServices`, VMOUNT.EXE and DISMOUNT.EXE the
  commands. Tape mounts (labeled and foreign) and their items go there.
- **RMS.** `Session.Locate` decides host or volume. A tape is a third
  kind of place: a file-oriented, sequential device, whose files are
  found by their labels.
- **Probes.** `govax probe` builds a container exchange and the
  connection attaches it in simh before the boot (`attach rq1 %1`).
  Tape probes need the same for tapes (a `.tap` given to simh's `tq0`
  and fetched afterwards), and a way to change reels in mid-run, which
  in simh means stopping at `sim>` (Ctrl/E, which only a connection's
  own blocks may type), `attach tq0 FILE`, and `continue`.

## A.3 The layers of a tape, from the manuals

```text
  DCL: COPY, DIRECTORY, TYPE, INITIALIZE, MOUNT, BACKUP      (Phases 199-202)
  RMS: sequential files, blocking F and D, $SEARCH           (Phase 200)
  the tape ACP (VMS's MTAACP): labels, files by name,        (Phase 199)
      IO$_CREATE/ACCESS/DEACCESS/ACPCONTROL, volume sets
  the magtape driver: logical and physical blocks,           (Phase 198)
      tape marks, skips, rewind, EOT, sense and set mode
  the tape unit: position, BOT/EOF/EOT/LOST, write lock      (Phase 198)
  the .tap container: records, tape marks, EOM, gaps         (Phase 197)
```

BACKUP sits beside RMS, not on it: the manual says BACKUP mounts a tape
foreign and does its own label processing, so it needs the driver and
the label codec, not the ACP.

## A.4 What the format leaves to the probes

TAPE-FORMAT.md's §11 item 11: everything above records and tape marks.
That is: the labels VMS writes and their fields, how many tape marks end
a file, a volume, and a volume set, what INITIALIZE leaves on a tape (the
File Applications guide says VMS "create[s] an empty file when a volume
is initialized"), RMS's blocking and HDR3's attribute encoding, what
DIRECTORY shows of a tape, BACKUP's labels, block size, and layout, and
what each operation does to the file's tail. Each phase's probe settles
its layer, and its tapes become the next phase's fixtures.

---

# Part B — Decisions (proposed)

Each is a proposal for the review; the questions in Part C ask about the
ones that are the author's to make.

1. **SIMH format only.** govax reads and writes SIMH-format images. It
   reads gap and half-gap words and the error flag (images from
   elsewhere may have them) and never writes them. E11 and the other
   formats are out (TAPE-FORMAT.md §11 item 1, Appendix C item 7).
2. **The tail: as simh does it** (TAPE-FORMAT.md §5, option (a)). A
   write in the middle of a tape leaves the bytes after it in place, and
   attaching a tape scans it and sets an end-of-data mark at the first
   EOM marker, end of file, or malformed object. This is what keeps
   govax's file byte-identical to simh's after the same operations,
   which the author's objective asks for. govax's own host tool (subtask
   197.8) can show and drop a stale tail. *(Question 1: agreed.)*
3. **The position is a byte offset**, BOT being 0, as simh models it
   (§11 item 4), so positions in a probe compare.
4. **Drives: MUA0: to MUA3:, TU81s on a TMSCP controller**, the author's
   simh's, from the start, empty until a reel is attached. Their
   `$GETDVI`, SHOW DEVICE, and DEVDEPEND answers come from the probe of
   simh's. *(Question 2: four TU81s, no other controllers.)* Revised by
   the author's note on subtask 4 (2026-12-20): the drives are defined
   by STARTUP.COM with DEFINE/DEVICE, not made on the fly as a disk
   drive is the first time something names it (Phase 191's `FindDrive`),
   so an administrator may define more, fewer, or none; a drive must be
   defined before a reel can be attached to it. STARTUP.COM is govax's
   and is replaced when govax refreshes the system volume, so the count
   is a configuration key, `vax.tape.drives` (0 to 16, default 4),
   which STARTUP.COM reads with F$CONFIG, as it reads the printers'
   keys; drives of other kinds a site defines in SYSTARTUP_VMS.COM.
5. **Capacity and EOT as simh's TU81 by default**: 188,743,680 bytes of
   file position, metadata included; writes past it succeed and report
   EOT. A configuration key gives the default, and an attach may name
   its own. *(Question 4: agreed.)*
6. **A reel is a container**, attached by Phase 191's machinery:
   SYSMAN CONTAINER ATTACH MUA0 FILE.TAP (with /READ_ONLY for a write
   lock, `MT$M_HWL`), `--attach MUA0=FILE.TAP`, `containers.json`, OPER,
   the host lock. DETACH is unloading the reel. A file that doesn't
   exist is made, blank, only when asked: CONTAINER ATTACH's /CREATE,
   `--attach`'s own form of it, and `govax tape create`; otherwise the
   attach fails as for a missing disk container. *(Question 3.)*
7. **One owner of a tape: rms.** The tape unit (position, flags, the
   open `.tap`) lives in rms's mount table beside the disks; the tape
   ACP and RMS's tape files are rms's; corevms's tape driver decodes
   `$QIO` and calls rms, as the disk driver does. A leaf,
   `internal/tapeimage`, is the format; a leaf, `internal/ansilabel`,
   is the labels. Neither knows anything of the VAX.
8. **BACKUP does its own labels**, through the tape unit, as VMS's
   BACKUP does (it mounts tapes foreign), sharing `ansilabel` with the
   ACP.
9. **Volume sets: the operator changes reels.** When a write reaches
   EOT, the ACP or BACKUP ends the volume (EOV labels), asks as VMS asks
   (OPCOM's mount request, or BACKUP's own prompt), and the operator
   attaches the next `.tap` and replies. One file per volume, as simh
   has it. As a convenience, chiefly for a single-user govax where the
   user is the operator, govax can step a reel's name to the next
   (`WEEKLY_01.TAP` → `WEEKLY_02.TAP`), attaching it, and making it
   blank only when asked. *(Question 5.)*
10. **Fixtures**: tapes VMS wrote in a probe hold only the probe's own
    data and are small; they are committed under the probe's
    `testdata` directory *(Question 9)*. A tape holding VMS's own files is never
    committed (the licensed-files rule).
11. **The oracles compare tapes too.** Each probe leaves its `.tap`
    files beside its captures; the oracle runs the probe at govax,
    compares the captures, and compares the tapes byte for byte under
    named masks (dates in labels and save-set headers, the system's
    name, ...).
12. **BACKUP complete.** Phase 202 adds BACKUP/IMAGE (save and
    restore) and the rest of what the manual's incremental examples
    use, /DELETE, /FAST, and /JOURNAL among them, with the aim of
    every qualifier VMS 7.1's BACKUP has that a tape or a volume set
    touches. *(Question 6.)*
13. **`govax tape`**, a host subcommand: list, check, and create
    reels (Phase 197), and later list a tape's ANSI files, extract them
    to the host, and build a labeled tape from host files (Phase 203).
    *(Question 7.)*
14. **The simh VAX is the author's and govax's to configure**: if it
    has no `MUA0:`, its configuration is fixed so that it does (the TQ
    enabled, a TU81), and a probe's connection may stop the VAX at
    `sim>` to attach and detach reels. *(Question 8.)*
15. **Clean room.** TAPE-FORMAT.md and experiments, never simh's source;
    DIGITAL's and VSI's manuals and VMS's output, never VMS's sources,
    as for the rest of govax. What neither settles is logged as
    unconfirmed.

---

# Part C — The phases

| Phase | Topic | The author's items |
|-------|-------|--------------------|
| 197 | The plan, tape containers, the drives, tape probes | 1, 3 |
| 198 | The magtape driver: `$QIO`'s logical and physical functions, foreign mounts | 2, 3, 4 |
| 199 | ANSI volumes: labels, INITIALIZE, MOUNT, the tape ACP | 2, 3, 4 |
| 200 | RMS and DCL on tape: sequential files, COPY, DIRECTORY, TYPE, volume sets | 5 |
| 201 | BACKUP to and from tape, multivolume save sets | 6 |
| 202 | Image and incremental backup: /IMAGE, /SINCE=BACKUP, /INCREMENTAL | 6 |
| 203 | The milestone, USING-TAPES.md, the security review, close-out | 7 |

## Rules for every commit

- Every subtask leaves `go build ./...`, `go vet ./...`, and `go test
  ./...` passing, and changes nothing a user had before except what it
  adds. A drive or command that isn't finished refuses as VMS would for
  a missing feature (ILLIOFUNC, ILLOPT, ...), never half-works.
- A new binary decoder (the `.tap` image, the labels, a save set read
  from tape) is held to Survey 2's rules (SECURITY.md, Appendix C):
  every length checked before it's used, a fuzz test.
- Each phase's probe is run on the author's simh VAX before the phase's
  code that it settles; its oracle lands with that code.
- `build -i` after each commit, and its `buildver.txt` committed.

## Phase 197 — subtasks (this phase)

1. **The plan**: this doc, the author's review, PLAN.md's index row and
   the program's summary. (done 2026-12-20)
2. **`internal/tapeimage`**, a leaf: the SIMH format over a host file
   (an `io.ReaderAt`/`io.WriterAt`). Objects; read forward (the
   trailing length checked, the error flag reported) and in reverse;
   gaps and both half-gaps skipped; EOM markers and a partial word at
   the end as EOM; write a record (pad 0), a tape mark, an EOM marker;
   space by records and files; the attach scan and its end-of-data
   mark; "position not updated"; capacity and EOT; the write lock; the
   tail left in place. Tests: TAPE-FORMAT.md §4's dumps and §11 item 9's
   vectors, round trips, a fuzz test of the reader. (done 2026-12-20)
3. **`$MTDEF` and `$MT2DEF`** in `vmsdef`, and the tape class and
   types in `internal/io` (DeviceClassTape, TU81, TK50, TA81, ...). The
   class and types: (done 2026-12-20). `$MTDEF` isn't in the definition
   files `vmsdef/gen` reads (STARLET.OLB has no module for it), so its
   values come as `$TRMDEF`'s and `$MNTDEF`'s did, from VMS's MACRO in
   the probe (tp197), into `ProbedDefinitions`; that part follows the
   probe. (done 2026-12-20)
4. **The drives**: `MUA0:` to `MUA3:` as starting drives (`FindDrive`),
   empty; their `$GETDVI` items (DEVCLASS, DEVTYPE, DEVCHAR, DEVCHAR2,
   DEVDEPEND, DEVBUFSIZ, ...), SHOW DEVICE (brief, /FULL) and `F$GETDVI`
   as tp197 shows simh's, their profile from the TAPE template, and
   ALLOCATE and DEALLOCATE (a unit, and the generic forms as VMS takes
   them). **author's note** Let's have the devices be created in the
   STARTUP.COM using DEFINE/DEVICE, such that an administrator could
   decide to change the number of devices or simply not define any at
   all. Devices would not be created on the fly, but have to have been
   defined before they can have a container attached, etc. (done
   2026-12-20: STARTUP.COM defines `vax.tape.drives` of them, 4 by
   default; see the log.)
5. **Reels in drives**: a `.tap` as a container in a tape drive. rms's
   mount table holds a tape attachment (an open `tapeimage`), SYSMAN
   CONTAINER ATTACH, DETACH, and SHOW take tape drives, `--attach
   MUA0=FILE.TAP`, /NOWRITE as the write lock (CONTAINER ATTACH's own,
   which the govax connection's TAPE_LOAD types), `containers.json` and
   the host lock as Phase 191 has them, the operators told. /CREATE makes a blank reel (Decision 6). A
   loaded, unmounted drive's `$GETDVI` and SHOW DEVICE answers. (done
   2026-12-20; DISMOUNT's unload, which takes the reel out as simh's
   does, goes with MOUNT of a tape, Phase 199; see the log.)
6. **Tape probes**: `govax probe` and the connections learn tapes. A
   probe names tapes to give VMS (blank, or a fixture) and to fetch
   afterwards; a connection attaches them (simh's `tq0`, from an
   argument, as `%1` is the disk exchange) and, for a reel change in
   mid-run, a connection block the script calls (Ctrl/E, `attach`,
   `continue`, back at DCL). The built-in govax connection does the same
   with `--attach`; multitest's `RunProbe` gives govax the same tapes.
   SCRIPTING.md updated. (done 2026-12-20: the connection's procedures
   TAPE_LOAD and TAPE_UNLOAD load reels for the probe's LOAD lines and
   for a script, at simh by Ctrl/E and at govax by SYSMAN, rather than
   simh's arguments and `--attach`; see the log.)
7. **The probe tp197** on simh (the author's run): empty and loaded
   drives, SHOW DEVICE, `$GETDVI` and `F$GETDVI`, ALLOCATE; and a first
   sweep of what VMS writes, kept as fixtures for the later phases'
   design (INITIALIZE; MOUNT; COPY of a text file and a binary file;
   DIRECTORY/FULL; a small BACKUP save set), each tape fetched. Its
   oracle, `TestTP197Oracle`, holds govax's drives to it. (done
   2026-12-20: two runs; the oracle comes with subtasks 4 and 5.)
8. **`govax tape`**, a host subcommand: `list` (each object, record
   sizes and counts, tape marks, the end of data, a stale tail: what
   simh's `ATTACH -V -L` shows), `check` (well-formed or not, and
   where), `create` (a blank reel). Later phases add the labels to
   `list`. *(Question 7.)*
   And `trim` (the stale tail dropped, Decision 2). (done 2026-12-20)
9. **The documents and close-out**: USERS-GUIDE.md (the drives, CONTAINER
   ATTACH of a reel), HELP (SYSMAN CONTAINER, the configuration keys),
   VAX-VMS-INTERNALS.md (a tape section begun), the progress log.
   (done 2026-12-20)

## Later phases — the subtasks as now seen

Each later phase has a draft doc of its own, written 2026-12-20 to
reserve its number, holding these subtasks until the phase starts:
[198](PHASE-198%20-%20magtape%20driver.md),
[199](PHASE-199%20-%20ANSI%20tape%20volumes.md),
[200](PHASE-200%20-%20RMS%20and%20DCL%20on%20tape.md),
[201](PHASE-201%20-%20BACKUP%20on%20tape.md),
[202](PHASE-202%20-%20image%20and%20incremental%20backup.md), and
[203](PHASE-203%20-%20tapes%20milestone.md). The lists below are as
the plan first saw them; the drafts carry the review's changes.

### Phase 198 — The magtape driver

1. The tape unit in rms: position, BOT, EOF, EOT, LOST, the serious
   exception, density, volume valid, over `tapeimage`.
2. The driver's function table: IO$_READLBLK, READPBLK, READVBLK
   (forward and IO$M_REVERSE; overrun's partial data and full count;
   noise blocks under 14 bytes skipped), IO$_WRITELBLK, WRITEPBLK,
   WRITEVBLK (under 14 bytes BADPARAM, at most 65,535), IO$_WRITEOF.
3. IO$_SKIPRECORD and IO$_SKIPFILE (counts in the IOSB, a tape mark's
   plus one, logical end-of-volume detection and SS$_ENDOFVOLUME),
   IO$_REWIND, IO$_UNLOAD and REWINDOFF, IO$_AVAILABLE, IO$_PACKACK,
   IO$_DSE and IO$M_ERASE (an EOM marker and a rewind, as simh's TQ
   erase), IO$_FLUSH.
4. IO$_SENSEMODE, SENSECHAR, SETMODE, SETCHAR (density only at BOT), the
   IOSB's second longword, DVI$_DEVDEPEND kept current.
5. EOT and capacity: the EOT status on writes and tape marks past it, a
   read's normal status there, TMSCP's serious exception and what clears
   it, position lost after a bad record or EOM.
6. Who may: the functions' privileges (LOG_IO, PHY_IO) and the drive's
   L and P bits through Phase 192's table; a function on a tape not
   mounted (the manual's "device not mounted" or "invalid volume").
7. MOUNT/FOREIGN of a tape (and `$MOUNT` with MNT$M_FOREIGN on a tape),
   DISMOUNT with /UNLOAD and /NOUNLOAD, SHOW DEVICE of a foreign tape,
   the drive's state after an unload.
8. The probe drv198: a MACRO-32 program run on simh doing every function
   and modifier, its IOSBs logged, its tape fetched; `TestDRV198Oracle`
   runs it at govax and compares the logs and the tapes byte for byte.
   The round trip: govax's tapes scanned clean by simh's `ATTACH -V -L`,
   and read by the same program there.
9. The documents.

### Phase 199 — ANSI volumes: labels, INITIALIZE, MOUNT, the tape ACP

1. `internal/ansilabel`, a leaf: VOL1, VOL2, HDR1 to HDR4, EOF1 to EOF4,
   EOV1 to EOV4, read and written; Julian dates (`cyyddd`); generation
   and version numbers both ways; ANSI and VMS file names (17
   characters, the quoted forms, HDR4); HDR2's fields and its
   implementation-dependent field; HDR3's RMS attributes in hex, from
   VMS's tapes; VOL2's owner and protection. A fuzz test.
2. INITIALIZE of a tape: the volume label and the empty file VMS writes,
   /DENSITY, /PROTECTION and /OWNER_UIC (VOL2), /LABEL=(OWNER_IDENTIFIER,
   VOLUME_ACCESSIBILITY), the first file's expiration and
   /OVERRIDE=EXPIRATION, the drive's protection.
3. MOUNT of a labeled tape: the label read and checked (INCVOLLABEL),
   /BLOCKSIZE (ILLANSIBS), /RECORDSIZE, /OVERRIDE=(ACCESSIBILITY,
   EXPIRATION, IDENTIFICATION, OWNER_IDENTIFIER), /PROTECTION, /[NO]HDR3,
   /[NO]UNLOAD, /[NO]WRITE, NOVOLACC and NOFILACC; `$MOUNT`'s tape items
   taken; DISMOUNT; SHOW DEVICE/FULL and `F$GETDVI` of a mounted tape.
4. The tape ACP's file functions: IO$_CREATE (at the end of the volume
   set, at BOT with FIB$V_REWIND, at FIB$V_CURPOS), IO$_ACCESS (a name,
   wildcards, version 0, FIB$V_REWIND), virtual blocks within a file
   section, IO$_DEACCESS's trailer labels, IO$_MODIFY (a no-op, the
   user-label attributes BADATTRIB), the attributes read and written.
5. IO$_ACPCONTROL's tape functions: REWINDFIL, REWINDVOL, POSEND,
   NEXTVOL, SPACE, CLSEREXCP.
6. The probe ans199 and `TestANS199Oracle` (captures and tapes).
7. The documents.

### Phase 200 — RMS and DCL on tape

1. `Session.Locate`'s tape branch; `$CREATE`, `$OPEN`, `$CLOSE` of a
   tape file through the ACP; the FAB's tape options (FOP's POS, RWO,
   RWC, NEF; BLS), XABDAT's dates in HDR1, the XABs a tape file has;
   `$DISPLAY`.
2. Records in blocks: F (padded as VMS pads), D for variable records
   (the ASCII record control word, `^` padding), and what VMS writes for
   VFC, stream, and undefined records (HDR3); `$PUT`, `$GET`, `$READ`,
   `$WRITE`, `$REWIND`; spanning as the probe shows.
3. `$SEARCH` and `$PARSE` on a tape (wildcards, the tape's order,
   versions), and the refusals of what a tape can't do (`$ERASE`,
   `$RENAME`, `$EXTEND`, ...), with VMS's statuses.
4. DCL: COPY to and from a tape (host files too), DIRECTORY (brief,
   /SIZE, /DATE, /FULL, /TOTAL as VMS shows a tape), TYPE (TYPE.EXE and
   the Go fallback), CREATE, APPEND, DELETE, RENAME, PURGE refused as
   VMS refuses them, OPEN/READ/WRITE, `F$SEARCH`, `F$FILE_ATTRIBUTES`.
5. Volume sets for RMS files: EOT, EOV labels, the next volume asked for
   (OPCOM's request, MOUNT/ASSIST), the next reel's checks, a file read
   across volumes.
6. FORTRAN and PL/I programs opening tape files (FTNRTL and PLIGRTL over
   RMS): a check of each.
7. The probe rms200 and `TestRMS200Oracle` (captures and tapes).
8. The documents.

### Phase 201 — BACKUP to and from tape

1. The survey of VMS's BACKUP tapes (from tp197 and bck201): the labels
   BACKUP writes, its default block size, the record format, the end of
   a save set, the XOR blocks on tape.
2. A save to tape: BACKUP mounting the tape itself and writing its
   labels; /LABEL, /REWIND and /NOREWIND (a save set appended after the
   last), /INITIALIZE, /DENSITY, /TAPE_EXPIRATION, /PROTECTION and
   /OWNER on a tape, /BLOCK_SIZE's limits, /RELEASE_TAPE,
   /IGNORE=LABEL_PROCESSING; the label checks and prompts (NOTANSI, a
   wrong label's QUIT, NEW, OVERWRITE), /[NO]ASSIST.
3. Restore, /LIST, and /COMPARE from tape: a save set found by name,
   `MUA0:` alone and wildcards (every save set on the tape), /REWIND on
   input, /SELECT; a bad block (the error flag) repaired from its XOR
   group, as VMS repairs one.
4. Multivolume save sets: EOT, EOV labels, BACKUP's prompts
   (READYWRITE, the label asked for), the next label's rule, the
   operator's reel change, a set read across volumes and its checks.
5. The probe bck201 and `TestBCK201Oracle` (captures and tapes, with
   masks).
6. The documents.

### Phase 202 — Image and incremental backup

1. `/SINCE=BACKUP` (each file's revision date against its own backup
   date), with /RECORD as it is.
2. BACKUP/IMAGE save of a volume, to tape or a disk save set, with
   /RECORD.
3. BACKUP/IMAGE restore to an attached container: the volume
   initialized from the save set (and /NOINITIALIZE), its files and
   directories as saved.
4. BACKUP/INCREMENTAL restore: an image save set and its incrementals,
   newest first, files deleted since the image left out, as VMS does.
5. The qualifiers the manual's incremental examples use and govax lacks
   (/DELETE after a save, /FAST, /JOURNAL: which are in, from the
   review).
6. The probe inc202 (an image, two incrementals, a restore) and its
   oracle.
7. The documents.

### Phase 203 — The milestone, USING-TAPES.md, close-out

1. `docs/USING-TAPES.md`: tapes from a user's view, every part (drives
   and reels, INITIALIZE and MOUNT, files on tape, BACKUP and an
   incremental schedule, programming tapes with `$QIO`, exchanging tapes
   with simh), and the format told for a user.
2. USERS-GUIDE.md's chapters pointed at it, HELP, VAX-VMS-INTERNALS.md's
   tape section finished, MACRO32-MANUAL.md's tape example.
3. `govax tape` finished: the labels and files on a tape listed, its
   files extracted to the host, and a labeled tape built from host
   files (Decision 13); the reel-stepping convenience (Decision 9) if
   no phase before has needed it.
4. The milestone script and its oracle (above).
5. The security review, an appendix of SECURITY.md: tapes at a remote
   terminal under the host lock, `containers.json`, the decoders'
   fuzzing.
6. Close-out: PLAN.md's summary, the follow-up list.

## Probes

| Probe | Phase | What it settles |
|-------|-------|-----------------|
| tp197 | 197 | The drives as VMS shows them, empty and loaded; first tapes of INITIALIZE, COPY, BACKUP as fixtures |
| drv198 | 198 | Every driver function's IOSB and its effect on the `.tap`; foreign mounts; the round trip |
| ans199 | 199 | INITIALIZE's and MOUNT's labels, messages, and checks; the ACP's functions |
| rms200 | 200 | RMS's blocking and HDR3; COPY, DIRECTORY, TYPE; refusals; a volume set |
| bck201 | 201 | BACKUP's tapes, prompts, multivolume sets, XOR repair |
| inc202 | 202 | /IMAGE, /SINCE=BACKUP, /INCREMENTAL |

Each runs on the author's simh VAX by `govax probe` (subtask 197.6). A
probe that needs a second user needs TESTER created first (the simh VAX
was rebuilt 2026-12-20).

## Questions for the review

1. **The tail policy** (Decision 2). I propose simh's: write in place,
   leave the old bytes after the last write, and scan at attach for the
   end of data. That is what makes the files byte-identical after the
   same operations. The other choice is truncating after the last
   object written: cleaner files, but they differ from simh's whenever
   a tape is reused. Is simh's way right?
2. **Which drives.** I propose MUA0: to MUA3: as TU81s, the author's
   simh's TQ. VMS on simh also has MSA0: (TS11) and MTA0: (TU77 on
   Massbus), and real VAXes had MKA (SCSI TZ drives). Only MU, or
   others too, perhaps later?
3. **Attaching a reel that doesn't exist.** simh makes an empty file
   when the file is missing. govax could do the same, or make one only
   when asked (`SYSMAN CONTAINER ATTACH MUA0 NEW.TAP /CREATE`, and
   `govax tape create`), so that a mistyped name isn't a blank tape. I
   lean to "only when asked". Which?
4. **Capacity.** TU81's 188,743,680 bytes by default, a configuration
   key for the default, and a qualifier on the attach for one reel?
5. **Changing reels in a volume set.** The operator attaches the next
   file and replies (OPCOM, or BACKUP's prompt). Should govax also offer
   a convenience, such as a reel name with a number that it steps
   (`WEEKLY_01.TAP` → `WEEKLY_02.TAP`, made blank when asked), for a
   single-user govax where the user is the operator?
6. **BACKUP/IMAGE.** Incremental backup in the manual's form starts from
   an image save set, and govax has no /IMAGE at all, so Phase 202 adds
   it: save and restore. Is that in scope, and are /DELETE, /FAST, and
   /JOURNAL wanted with it?
7. **`govax tape`.** A host subcommand to list, check, and create
   reels (and later list their ANSI files). Is it wanted, and should it
   also extract a tape's files to the host, or build a labeled tape
   from host files (as simh's `-F ANSI-VMS` does)?
8. **The simh side.** Is the author's simh configured with the TQ
   enabled (MUA0: a TU81)? May the tape probes' connection stop the VAX
   at `sim>` (Ctrl/E) to change reels in mid-run, the only way simh
   attaches a file to a running VAX?
9. **Fixtures.** Commit the `.tap` files VMS wrote in the probes (only
   the probes' data, small) under `testdata`?
10. **Run-through.** As in recent phases: go subtask to subtask,
    committing each, and stop at a phase's end or when the author is
    needed (a probe run on simh, a hands-on check)?

## The review (2026-12-20)

The author answered every question the same day:

1. The tail: simh's way, agreed (Decision 2).
2. Four TU81s, MUA0: to MUA3: (Decision 4).
3. A missing reel is made only when asked (Decision 6).
4. Capacity as proposed (Decision 5).
5. The reel-stepping convenience, agreed (Decision 9).
6. BACKUP/IMAGE and the rest: "let's try to be complete" (Decision 12).
7. `govax tape`, with extraction and building: "a good addition"
   (Decision 13).
8. If the simh VAX has no `MUA0:`, its configuration is fixed so it
   does; govax's probes have complete control of it, `sim>` included
   (Decision 14).
9. Commit the `.tap` fixtures (Decision 10).
10. Proceed subtask by subtask through the phase, committing each, and
    stop at the phase's end or when the author is needed.

## Where things stand

Phase 197 is done (2026-12-20): every subtask, the drives and reels
held to tp197 by `TestTP197Oracle` (S01, D01, D02). Phase 198, the
magtape driver, is next, from its draft doc. What Phase 197 leaves for
it and the later phases:

- **Phase 198**: `$QIO` to a tape drive (ILLIOFUNC until then);
  DEVDEPEND's changes once a reel is read (tp197: %X4C0 becomes
  %X8105C0, 6250 bpi, BOT, and bit 23, unnamed) and DEVBUFSIZ's (2048
  unmounted, 512 mounted foreign); MOUNT/FOREIGN, and a mount of an
  empty tape drive, which on VMS waits without a message or a request
  (tp197's U02; how long, and what INITIALIZE of one does, are its
  probe's questions); the capacity's configuration key (Decision 5;
  `rms.DefaultTapeCapacity` until then).
- **Phase 199**: MOUNT and INITIALIZE of a labeled tape (refused until
  then: NOTFILEDEV, and INITFAIL with "a tape reel holds no Files-11
  volume"); DISMOUNT's unload taking the reel out of the drive, as
  simh's did (U01); a mounted tape's SHOW DEVICE lines and CONTAINER
  SHOW's volume label (VOL1's, "(none)" until then).
- **Unconfirmed**, for the probes: a disk's DEVLOCKNAM (govax gives
  its full name, as a tape drive's); VOLCOUNT 1 for a mounted disk;
  density names other than 1600 and formats other than Normal-11;
  what sets "no-unload on dismount"; whether LIB$GETDVI writes
  DEVLOCKNAM as F$GETDVI does.
- tp197's cases after D02 (D03 to U02) join `tp197Run` as the phases
  that do them land; B03's BACKUP/LIST and U02's waits aren't
  compared.

## Progress log

### 2026-12-20

- Read TAPE-FORMAT.md, the I/O manual's chapter 3 and chapter 1's tape
  parts, the File Applications guide's 1.3, and BACKUP's chapter in the
  System Management Utilities manual. Saved text extracts of the I/O
  manual, both System Management Utilities volumes, and the OpenVMS
  User's Manual beside their PDFs in the corpus.
- Surveyed govax for the seams: the drives, the containers, the driver
  table, device security, the mount engine, RMS's Locate, BACKUP, and
  the probe connections (Part A).
- Wrote the plan (Parts B and C) and the questions for the review.
- The author's review: every question answered (above), written into
  Part B. PLAN.md's index rows and the program's summary added, and,
  at the author's request, draft docs for Phases 198 to 203 written to
  reserve their numbers. Subtask 1 done.
- Subtask 2: `internal/tapeimage`, a leaf. A `Tape` over a `Medium`
  (`io.ReaderAt` and `io.WriterAt`: an `*os.File`, or the package's
  in-memory `Buffer`) keeps the position as a byte offset and an end of
  data, which `Open`'s attach scan (`Walk`) sets at the first
  end-of-medium marker, end of file, or malformed object, and which
  writes ending beyond it move. Reads forward and in reverse, single and
  counted spaces over records and files (with logical end-of-tape
  detection), writes of records, tape marks, and end-of-medium markers,
  capacity and EOT, the write lock, and simh's "position not updated"
  retry. Statuses are the package's own. Choices the format left open,
  unconfirmed until a probe or simh says otherwise: `WriteEOM` sets the
  end of data to the position at once (simh reaches the same state at
  the next read, which no file byte shows); a reverse space skipped by
  the retry idiom reports one record of length 0; an invalid object met
  after skipping a gap leaves the position past the gap, at the object.
  Tests: §4's four dumps, §11 item 9's vectors (an empty tape, a lone
  tape mark, odd sizes, 65,535 and 65,536 bytes, flagged, mismatched,
  cut-off, reserved, partial-word images, gaps and both half-gap cases
  laid out as §6.3 draws them), writes in the middle, spacing, a random
  round trip, a host file, `TestLeaf`, and `FuzzTape` (41 million runs
  in a minute, no failure).
- Subtask 3, first part: `io.DeviceClassTape` (DC$_TAPE, 2, named
  "tape") and the tape types by their DT$_ codes, within the class (a
  code listed once: RV20 for RV80's, TF30 for TF85's). `$MTDEF` isn't
  in STARLET.OLB (`gen -n -prefix 'MT$'` found no module), so its
  values wait for the probe.
- **The order changes.** What needs no answers from VMS comes first:
  subtask 8 (`govax tape`), then 6 (tapes in probes), then 7 (tp197,
  written and handed to the author to run, with `$MTDEF`'s values among
  its cases). Subtasks 4 and 5 (the drives and reels) and the rest of
  3 follow the run, held to its answers.
- The author's note on subtask 4: the drives are defined in STARTUP.COM
  by DEFINE/DEVICE, not made on the fly; Decision 4 revised.
- Subtask 8: `govax tape` (`cmd/govax/tape.go`) with `list` (objects,
  runs of same-size records joined unless `--all`, where the data ends
  and why, the stale bytes after it, totals, and record sizes as simh's
  `-L` sums them), `check` (an invalid object is not well-formed, exit
  status 1; an end-of-medium marker with stale bytes after it is, as
  simh accepts it; gaps and flagged records noted), `create` (an empty
  file, 0600, an existing one refused without `--replace`), and `trim`
  (the file cut at the end of its data, a marker included). USERS-GUIDE.md's
  subcommand table, usage, and an example run on govax.
- The author confirmed the simh VAX's drives: MUA0: to MUA3:, each a
  TU81 (`SHOW DEVICE MU`), and `SHOW DEVICE/FULL MUA0:` of an empty
  drive: "Magtape SIMVAX$MUA0:, device type TU81, is online,
  file-oriented device, available to cluster, error logging is
  enabled"; owner UIC [SYSTEM], protection S:RWPL,O:RWPL,G:R,W, default
  buffer size 2048, density 1600, format Normal-11, and "Volume status:
  no-unload on dismount, odd parity". simh's configuration attaches no
  tape and sets nothing for TQ: its defaults are these drives. tp197
  records the same, and more, as its oracle's cases.
- Subtask 6: tapes in probes. A probe file's `TAPE name [FROM "fixture"]
  [AS "host"]` is a reel the run makes in the root's exchange directory
  (`exchange/PROBE-NAME.tap`), blank or a copy of the fixture, and
  copies to AS once the run has ended, every byte (a stale tail and
  all), then deletes (`Probe.MakeReels`, `FetchReels`,
  `internal/termscript/reels.go`); a reel that can't be copied is kept,
  `%GOVAX-E-PROBEREEL`. `LOAD name ON "MUAn:" [LOCKED]` loads it in the
  probe's own steps (after probe in's LOGIN; out at probe out's end). A
  script names a reel `<$TAPE_name>`, a global as `<$EXCHANGE>` is.
  **A change from the subtask's text:** a reel is loaded by two
  procedures the connection defines, `TAPE_LOAD unit file [LOCKED YES]`
  and `TAPE_UNLOAD unit`, for the probe's LOADs and for a script's
  reel changes alike, rather than simh's command-line arguments and
  govax's `--attach`. Arguments would have meant the author's
  configuration file taking a `%2` for each drive and the probe's reels
  fixed at the boot; the procedures need no change to simh's
  configuration and work in mid-run. simh's (the library's and the
  author's copy in the root's connections, with the author's leave):
  Ctrl/E, `ATTACH [-R] TQn file` or `DETACH TQn`, `CONTINUE`. govax's:
  `MCR SYSMAN CONTAINER ATTACH[/NOWRITE] MUAn: "file"` and `CONTAINER
  DETACH`, which work once subtask 5 lets CONTAINER take a tape drive;
  until then a govax probe with a LOAD fails at its TAPE_LOAD, and no
  probe has one. `manual`'s ask the person at the VAX. A procedure the
  connection file defines is the connection's (`Statement.fromConn`),
  so it may type the key the connection forbids (simh's Ctrl/E) even
  when the script calls it; the script's own Ctrl/E is still refused.
  multitest's `RunProbe` makes and brings back the reels as `govax
  probe` does. Tests: termscript's `probetape_test.go` (the lines and
  their errors, the steps, the forbidden key, a run at a fake simh, the
  reels), cmd/govax's `TestProbeRunHostTapes` (a reel written on by a
  host program and brought back). SCRIPTING.md's section 13 has
  "Tapes".
- The width lint (`lint.go`) leaves out a line the connection's lines
  type, as it does the probe's steps: govax's TAPE_LOAD types SYSMAN's
  CONTAINER ATTACH with a reel's whole host path, wider than the screen.
- Subtask 7, written: `testdata/tp197` (README.md). Its cases: S00 and
  S01 (`TPVAL.MAR`, `$MTDEF`'s and `$MT2DEF`'s values for the I/O
  manual's names, with V, M, and S beside each); D01 to D03 (a loaded
  and an empty drive's `F$GETDVI` items and SHOW DEVICE/FULL by
  `TP197D.COM`, MUA0:'s profile, ALLOCATE of a drive, of `MU:`, and
  `/GENERIC TU81`, MOUNT of a blank reel by a label and foreign); I01
  and I02 (INITIALIZE, MOUNT by the label, by a wrong one, with
  /OVERRIDE=IDENTIFICATION, DIRECTORY of an empty volume); F01 to F03
  (COPY to a tape of variable, undefined, variable binary, and fixed
  records and a name over 17 characters, DIRECTORY/FULL of the tape,
  COPY back and DIFFERENCES, TYPE from the tape, DISMOUNT/NOUNLOAD);
  B01 and B02 (two BACKUP save sets on a reel mounted foreign, each
  listed); U01 (DISMOUNT's unload); W01 (a write-locked reel with no
  labels: MOUNT by a label, foreign, INITIALIZE). Four reels: FIRST,
  FILES, and SAVESET blank, brought back to `vax/`; NOTANSI a copy of
  `fixtures/notansi.tap`, written by hand from TAPE-FORMAT.md. Handed to
  the author to run on simh.
- tp197's first run (the author's, 2026-12-20): every case but B02
  passed. B02's BACKUP had no /LABEL, so BACKUP wanted a volume labelled
  for the save set's name, refused SAVE01, and asked an operator through
  OPCOM, which the script couldn't answer; it timed out and interrupted
  BACKUP. What the run showed for subtasks 3 to 5: `$MTDEF`'s values
  (S01); an empty drive answers F$GETDVI and SHOW DEVICE as a loaded
  one does ("online"), until a MOUNT or INITIALIZE tries it; DEVDEPEND
  is %X4C0 (density 1600, format Normal-11) until the tape is first
  read, then %X8105C0 (6250, BOT, and bit 23, which no name of the
  manual's covers); a DISMOUNT without /NOUNLOAD has simh take the reel
  out (the probe's DETACH afterwards: "Unit not attached"); a text file
  sent to the exchange is Stream_LF at VMS. The probe revised: B02 with
  /LABEL, B03 (the same append with /NOASSIST, its question at the
  terminal, answered QUIT), U02 (MOUNT and INITIALIZE of the unloaded
  drive and of MUA2:, never loaded), and TP197V.TXT, a variable-length
  text file made by CONVERT/FDL, copied to the tape and back. Handed back
  for a second run.
- tp197's second run (the author's, 2026-12-20), its capture and reels
  committed: 16 cases, 14 passed. B03's question came at the terminal
  under /NOASSIST and QUIT ended it, nothing written; its second
  command, BACKUP/LIST of the save set never written, asked an operator
  for a volume labelled TP197C and waited (the probe's mistake, kept as
  a finding). U02's MOUNT/NOASSIST/FOREIGN of the drive U01 unloaded
  waited, without a message or a request, until Ctrl/Y 60 seconds
  later: a tape drive with no reel doesn't refuse a mount as govax's
  empty disk drive does (MEDOFL). MUA2:'s mounts and INITIALIZE, which
  didn't run, and how long VMS waits, go to Phase 198's probe. The
  reels: FIRST (INITIALIZE's labels and its empty file), FILES (six
  files: Stream_LF and variable text, undefined, variable binary, and
  fixed records, a long name split across HDR1 and HDR4), SAVESET (two
  save sets, 8192-byte blocks). Subtask 7 done; no third run.
- Subtask 3, second part: `$MTDEF` and `$MT2DEF` from tp197's S01
  (`testdata/tp197/defined.txt`, 28 names) into `ProbedDefinitions`,
  `defmodules.go` (FORTRAN's and PL/I's definition modules), and govax's
  system macros (mkdefs; the macro library and FORSYSDEF and PLIGSYSDEF
  regenerated). `TestMTDEFValues` spot-checks them and reads tp197's two
  DEVDEPEND values by them. TPVAL.MAR assembled, linked, and run at govax
  prints S01's 28 lines exactly.
- Subtask 4, the drives. STARTUP.COM defines MUA0: to MUA3: with
  DEFINE/DEVICE, TU81s with tp197's values (DEVCHAR %X0C444038,
  DEVCHAR2 %X2221, DEVDEPEND %X4C0, DEVDEPEND2 %X104, a 2048-byte
  buffer, owner [1,4], media TU81 and MU); how many is
  `vax.tape.drives` (Decision 4, revised: STARTUP.COM is replaced at a
  refresh, so an edit there wouldn't last), 0 to 16, default 4, in
  `configKeys` and HELP CONFIGURATION KEYS. DEFINE/DEVICE's /DEVTYPE
  learned the magtapes' types (TE16 to TZ30, VMS's DT$_ codes).
  F$GETDVI and `$GETDVI` learned four items tp197 asked for: MEDIA_ID
  (the media name and type packed as DIGITAL packs them: TU81 and MU
  are %X6D695051), DEVLOCKNAM (the full device name; F$GETDVI writes
  its bytes in hexadecimal last first, a new item form, FormHexBytes),
  VOLNUMBER, and VOLCOUNT; a tape drive's STS is %X10, on line, loaded
  or empty. SHOW DEVICE gives a tape drive the disk's brief layout
  (the volume's columns, the node in the name) under a heading of its
  own, and a /FULL of its own ("Magtape ...", with its density and
  format from DEVDEPEND's $MTDEF fields, and "Volume status:
  no-unload on dismount, odd parity."). The profile (the TAPE
  template's S:RWPL,O:RWPL,G:R,W), SHOW SECURITY, and ALLOCATE (a
  unit, MU:, /GENERIC TU81) needed nothing new. A scratch run of D01
  and D02's commands matched VMS's capture but for the node, a PID, and
  the 80-column heading's wrap that the oracles already allow.
  `TestTapeDrives` (dclcmd), `TestGetdvi_tapeDrive` and `TestMediaID`
  (corevms), and multitest's `TestTapeDriveCount` (2 drives, and none).
  Unconfirmed, and left for the probes of Phases 198 and 199: a disk's
  DEVLOCKNAM (here its full name, as a tape drive's); VOLCOUNT 1 for a
  mounted disk; the density names other than 1600, and formats other
  than Normal-11; what makes "no-unload on dismount"; a mounted tape's
  brief and /FULL lines.
- Subtask 5, reels in drives. A reel is an attachment of rms's mount
  table, as a disk's container is (`rms/tapeattach.go`): `AttachOptions`
  says `Tape` (and `Capacity`, `DefaultTapeCapacity`, simh's TU81's
  188,743,680 bytes, until Phase 198's key), the open file is wrapped in
  a `tapeimage.Tape` (the attach scan finds the end of the good data),
  any size is a reel and an empty file a blank one, and
  `MountTable.Tape` is the drive's reel for the driver; a mount or
  INITIALIZE of a Files-11 volume in a tape drive is refused
  (`errTapeNotVolume`; MOUNT says NOTFILEDEV) until Phase 199. `Create`
  makes a missing reel, empty and owner-only (`createOwnerOnly`); a
  reel that exists is used as it is, and a disk's container is never
  made (`errCreateDisk`). dclcmd's `containerDrive` tells a tape drive
  by its class; a tape drive's name (MU, MS, MT, MK, MF) that names no
  device is NOSUCHDEV, never made (the author's note), and
  ContainerRequest's `Create` for a disk drive is the new
  `CREATEDISK` (SYSMAN's and MOUNT's, appended so no number moves);
  NODISK now reads "is not a disk or tape drive". SYSMAN's CONTAINER
  ATTACH has /CREATE; SHOW and DETACH needed nothing new; OPER, the host
  gate, containers.json, and OPCOM apply as to a disk. The command
  line's `--attach` and `--attach-nowrite` take tape drives, held until
  STARTUP.COM has defined them (`dclcmd.TapeDriveName`), and
  `--attach-create` makes the reel. A loaded drive answers `$GETDVI`
  and SHOW DEVICE as an empty one does, as VMS 7.1's did (D01).
  `TestTP197Oracle` (multitest) runs tp197 at govax, the govax
  connection's TAPE_LOAD and TAPE_UNLOAD attaching each reel by SYSMAN,
  and holds S01, D01, and D02 to VMS's capture (`tp197Run`; later
  phases add cases), carriage returns dropped as mnt191's oracle drops
  them (the CR after SHOW DEVICE's 80-column heading). Tests: rms's
  `TestTapeAttach_*`, SYSMAN's `TestContainerReels`, cmd/govax's
  `TestRun_attachTape`. HELP (SYSMAN's CONTAINER, HELP SYSMAN) and
  USERS-GUIDE.md's "Containers in drives" and options table updated.
- Subtask 9, the documents: USERS-GUIDE.md (the startup steps name the
  printers and the tape drives; "Containers in drives" has tape drives
  and reels; the options table `--attach-create`), HELP (SYSMAN's
  CONTAINER ATTACH /CREATE and tape drives, HELP SYSMAN, HELP
  CONFIGURATION KEYS' "Tape drives", DEFINE /DEVICE's /DEVTYPE),
  VAX-VMS-INTERNALS.md's 8.9 "Tapes" (8.1's tape drives; the old 8.9
  is 8.10), tp197's README, PLAN.md's row and summary. At the author's
  review, subtask 5's SYSMAN help and USERS-GUIDE.md's tape bullet were
  rewritten to STYLE-GUIDE.md (chained clauses split, possessives and
  "makes"/"takes" replaced), and CREATEDISK's text became "!AS is not a
  tape drive - omit /CREATE": the old one gave no instruction after its
  " - " and ran past 80 columns. Phase 197 done.
