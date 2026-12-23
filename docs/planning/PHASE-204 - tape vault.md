# Phase 204 — The vault: an automated operator for tapes

**Status:** planned 2026-12-22, from a design discussion with the
author, who accepted its recommendations ("go with your
recommendations") and asked for a sample backup procedure besides.
Done 2026-12-22; the author's hands-on check went well 2026-12-23,
and S4-2 was fixed the same day.

## Goal

A vault: a host directory of reels, and an operator that answers
govax's requests for them. With the vault on, a weekly image backup and
daily incremental backups in a batch queue run unattended. BACKUP, MOUNT,
and RMS make their requests through OPCOM as they do now. The vault
reads each one and loads the reel from the vault's directory into the
drive, or creates a new reel when the requester is writing. It then
answers the request as an operator would, and the vault's directory
slowly grows with the reels the backups wrote.

To the VAX's software, the vault is just an operator. It loads reels
with the same attach that SYSMAN's CONTAINER ATTACH uses, and it
answers with the replies that REPLY gives. No VMS command gets a new
qualifier.

## Survey

What govax has (2026-12-22):

- **Every request for a volume is made in Go**, by code that knows
  exactly what it wants. There are four kinds:
  1. MOUNT's operator-assisted mount of a disk (`dclcmd/assist.go`,
     Phase 191): "Please mount volume LABEL in device _NODE$DUA3:",
     sent to the DISKS and DEVICES operators (`containerClasses`).
     Answers: REPLY/TO with no text (anything but SUBSTITUTE is
     BADREPLY), or any change in the drive, which retries the mount
     ("Request n was satisfied."). *A tape's mount makes no request*
     (found in subtask 4): an empty tape drive is waited on silently,
     as VMS 7.1's MOUNT waited on simh (`dclcmd/tapemount.go`'s
     `waitForReel`, testdata/drv198's Y02), until the drive changes. A
     BACKUP mount of a reel that waits (`mountForBackup`) is that wait
     too.
  2. BACKUP's next reel (`dclcmd/backupvolumes.go`'s `requestReel`,
     Phase 201): the same first line, then "BACKUP requests: Saveset
     AS.BCK, Volume number 02, write ENABLED" (DISABLED for a read), to
     the TAPES operators. A change in the drive satisfies it. A reply
     is shown, and the mount is tried again.
  3. RMS's volume sets (`corevms/tapevolume.go`, Phase 200): "MOUNT
     relative volume 2 (RMS202) on _NODE$MUA1:", "REMOUNT ...", "MOUNT
     new ...", to TAPES. These need a reply: REPLY/TO (with the label as
     its text for a REMOUNT or a MOUNT NEW), REPLY/INITIALIZE_TAPE, or
     REPLY/BLANK_TAPE. The label may be empty, for a set mounted with
     one label.
  4. BACKUP's question about a reel (`dclcmd/backuptape.go`'s
     `askAboutReel`): MOUNTERR when the label is wrong or the reel
     hasn't expired, then "specify option (QUIT, NEW tape or OVERWRITE
     tape)". This takes judgment.
- **The stacker** (Phase 203; `rms/reelstep.go`, `dclcmd/reelstep.go`)
  is already a simple automated operator: it loads the next reel of a
  series when one is unloaded, and a volume set's switch takes that reel
  as the operator's answer. The vault does the same, except that it
  chooses the reel by label and owner, on request.
- **An unload ends the attachment** (`rms.TapeUnit.Unload`,
  `detachReel`): the reel's file is closed and the drive is empty. A
  reel goes back to the vault when it is unloaded (DISMOUNT, a volume
  set's switch, BACKUP's next volume), with nothing more to do.
- **Host tasks and the system's timers.** `System.pollEvents` runs
  between processes' turns, during a command's wait too
  (`dclshell.CommandWait`'s `waitUntil` calls `PollEvents`), and it runs
  the host tasks and the job controller's `/AFTER` times. The idle loop
  moves the quantum clock to the next timer `nextTimer` knows of. A
  vault action due at a time is one more such timer, which keeps the
  tests deterministic.
- **Single-user govax** refuses requests that nobody could answer: the
  console's assisted mount fails at once ("OPRQST" and "NOOPR";
  `assist.go`'s `ask`, `tapemount.go`'s `waitForReel`), a volume set's
  wait is `Unanswerable`, and BACKUP asks at the terminal. With the
  vault on, a request it can serve is answerable.
- **Coverage.** `operatorCovered(classes)` asks whether a terminal is
  enabled for the classes. Without one, MOUNT says NOOPR (BATCHNOOPR in
  a batch job, which fails), BACKUP asks at the terminal, and
  `TapeRequest` makes no request.
- **Creating a reel.** `rms.MountTable.InitializeTape` writes a new
  ANSI volume over the reel in a drive (INITIALIZE's engine). An attach
  with `Create` makes an empty reel file (SYSMAN's /CREATE).
  `internal/tapehost` mounts a reel on the host in a mount table of its
  own, with no VAX.
- **BACKUP's next label** is the first four characters of the last
  label and the volume's number in two digits (`rms.NextVolumeLabel`):
  a daily `DY1222` that runs onto a second reel asks for `DY1202`, the
  label of the reel from December 2. Real VMS does the same; an operator
  would notice.
- **Industry terms.** A disk-backed store that presents its files as
  tapes is a *virtual tape library* (VTL), whose *robot* mounts them. A
  *vault* in the backup trade is offsite storage, and DEC's SLS and
  MDMS used the word that way. "Library" is heavily used in govax
  already (`vax.library`, LIBRARY, LBR, the RTLs), so the name here is
  "vault".

## Decisions

1. **The name is the vault.** The command line's `--vault PATH` and
   the configuration key `vax.vault.path` turn it on. With neither, or
   with the value `none`, there is no vault. The command line wins over
   the key: `--vault none` turns off a vault the key gives, and any
   other value is the vault for this run only. A relative path is from
   the profile's root (`hfs.FromRoot`), as other keys' paths are.
2. **The vault is govax's, not a VAX process.** OPCOM is Go-side in
   govax, and the vault needs the host's files, which belong to the host
   user's configuration, as `--attach`'s do. The vault's loads are
   trusted attaches in that sense: neither the requester's privileges
   nor `containers.json` nor the host lock is asked. The requester
   never names a host path; the vault makes the path from the
   requester's username and a label it has checked (Decision 3).
3. **The directory has one subdirectory for each user**:
   `PATH/SYSTEM/VBG035.TAP` (and `.DSK` for a disk, Decision 12), in
   upper case. Neither a username nor a label may be split at `_`,
   since both can contain one. The vault serves only labels and
   usernames made of A–Z, 0–9, `_`, `$`, and `-`. A label with any other
   character (ANSI's a-characters include `/`, `:`, `<`, `*`) is left to
   a human operator. The suffixes are govax's own, `.TAP` and `.DSK`;
   `containerkind` tells a reel from a disk by the file's bytes in any
   case. Directories are made when first needed, readable only by the
   host user.
4. **A request carries what it needs** (`corevms.VaultNeed`) alongside
   its text: the drive, the label, whether the requester will write,
   whether a missing reel may be created, how the vault is to answer,
   and the save set and volume, for BACKUP. The vault reads that, never
   the text, and the requester is the process that made the request. A
   request with no need (REQUEST, `$SNDOPR`, BACKUP's question) is
   never the vault's. *(Added in subtask 4.)* A tape's mount, which
   asks no operator, says its need as a silent wait instead
   (`corevms.VolumeWait`): the vault serves the waits as it serves
   requests, and, where Decision 7 would abort a request, gives a wait
   up, so that the mount fails with MEDOFL as it would have without
   waiting. With a person enabled for TAPES, the vault tells them about
   a wait it can't serve, and leaves it.
5. **What the vault does:**

   | Request | The reel is in the vault | No such reel |
   |---|---|---|
   | MOUNT, labeled or /FOREIGN | load it, REPLY/TO with no text | left to a human |
   | BACKUP save, first volume | load it | create it, initialized with the label |
   | BACKUP save, a later volume | load it, unless it holds another save set (Decision 9) | create it |
   | BACKUP restore, list, or compare, any volume | load it | left to a human |
   | RMS MOUNT or REMOUNT | load it, REPLY/TO with the label | create it when the set is written, answered by REPLY/BLANK_TAPE with the label |
   | BACKUP's QUIT, NEW, or OVERWRITE question | never the vault's | — |

   A reel the vault creates is initialized as `INITIALIZE MUAn: label`
   would initialize it, so BACKUP's label check passes, and the reel has
   no file to be unexpired. The vault never answers OVERWRITE: whether
   to overwrite a reel that hasn't expired is a person's decision. A
   label that is empty (a set mounted with one label) is
   `rms.NextVolumeLabel`'s from the volume before it, as the stacker
   does.
6. **Creating reels** is governed by `vax.vault.create`: `write`, the
   default, creates reels only for the writes the table names, and
   `never` creates none. MOUNT never creates a reel, since the request
   doesn't say whether the requester will write. The VAULT command
   creates one on purpose (Decision 11).
7. **When the vault can't serve a request** (no such reel, a label it
   doesn't serve, a reel attached elsewhere, the user's limit reached,
   a drive holding a reel that the vault didn't load):
   - with a person enabled as an operator for the request's classes,
     the request is left for them, and the vault tells them why in a
     message ("Message from user VAULT on NODE", then "VAULT has no reel
     VBG035 for user SYSTEM");
   - with no person enabled, the vault aborts the request, REPLY/ABORT
     with the same text. MOUNT then fails with OPRABORT, BACKUP with
     ABORT, and an RMS service with SS$_ABORT. A batch job ends cleanly,
     and the log says why.

   Because the vault covers the requests it might serve, a batch job's
   MOUNT no longer fails at once with BATCHNOOPR. The abort keeps such a
   job from waiting forever.

   *(Refined in subtask 5.)* The console is an operator for every class
   by default, so "a person enabled" would almost always be true. A
   person is an operator terminal enabled for the classes with someone
   logged in at it, other than the requester's own terminal, whose
   process is the one waiting (`vaultPerson`): an idle multiuser
   console, a headless system's, and a single-user console's own MOUNT
   have none. And `vax.vault.fallback` chooses: `operator`, the
   default, as above; `abort`, every request the vault can't serve
   aborted, for a system meant to run unattended with people logged
   in.
8. **What the vault looks like.** Its replies come from the operator
   `_NODE$VAULT:` ("request 3 was completed by operator _SIMVAX$VAULT:").
   Its messages come "from user VAULT on NODE", with its loads ("VAULT
   loaded reel VBG035 of user SYSTEM in _SIMVAX$MUA0:") and creations
   ("VAULT created reel W52F02 for user SYSTEM in _SIMVAX$MUA0:") among
   them. Its answers: REPLY/TO with no text for MOUNT's request (any
   text would be BADREPLY), with the label for BACKUP's next reel
   (shown as "operator reply is "W52F02"") and a volume set's, and
   REPLY/BLANK_TAPE with the label for a volume set's new reel; a
   silent wait gets no answer, the drive's change waking it. Every message and reply goes to OPERATOR.LOG, as any
   operator's does. REPLY/STATUS doesn't list the vault: it's no
   terminal. The vault waits `vax.vault.delay` seconds (1 by default) on
   the system's clock before it acts, so that a program sees a request
   answered after a moment, not at once. Tests set the delay to 0.
9. **The collision guard.** For a save set's volume after the first,
   the vault refuses a reel in the vault whose first file is another
   save set: the label rule above would otherwise have BACKUP begin
   December 2's reel anew. The vault treats the refusal as Decision 7
   does ("VAULT reel DY1202 of user SYSTEM holds save set DY1202.BCK").
   This is the operator's judgment, not BACKUP's, so nothing VMS shows
   changes. A first volume isn't guarded: a weekly rotation that reuses
   labels is normal, and the expiration date protects those reels.
10. **Who may use a reel.** Only the user whose subdirectory holds it.
    A privileged process (a SYSTEM batch job restoring another user's
    tape) gets no other user's reel in this phase: labels collide across
    users, and which user's reel was meant needs a way to say so.
    Privileged reach is a follow-up. A drive's own protection (S3-5,
    tape drives closed to users outside the system group) is still the
    site's to open.
11. **The VAULT command**, govax's own verb (not a VMS command, so it
    adds no qualifier to one): `VAULT SHOW [label]` lists the user's
    reels (label, size, the first file, when it was last written),
    `VAULT CREATE label [/LOG]` creates and initializes a reel, and
    `VAULT DELETE label [/LOG]` deletes one that isn't loaded. *(Subtask
    8: no /CAPACITY, since every load gives a reel the vault's capacity,
    Decision 13, so a reel's own would not last past its first load.)* Each acts on
    the user's own reels. `VAULT SHOW/USER=name` and `/ALL` need OPER.
    No other privilege is needed, since the vault, not the user, owns
    the host files. A procedure that MOUNTs a new tape creates it first
    with VAULT CREATE.
12. **Disks**: a disk in the vault (`.DSK`) answers MOUNT's assisted
    mount on a disk drive, as a reel answers one on a tape drive. The
    vault never creates a disk, since no request asks for one and a disk
    needs a size and a type. Creating disks is a follow-up.
13. **Limits.** `vax.vault.limit`, the most reels or disks each user
    may have in the vault (100 by default; 0 for no limit), bounds what
    the vault creates on the host's disk, as S3-3 bounded the stacker's
    blank reels. `vax.vault.capacity` is a created reel's capacity (by
    default `vax.tape.capacity`'s), and the capacity the vault loads
    each of its reels with, created or not, so that a reel's end of
    tape is where it was when it was written.
14. **The vault's reels are marked** (`rms.Attachment`'s `Vault`).
    Before loading a reel, the vault unloads a reel it loaded earlier
    that is in the drive and not mounted. A reel anyone else loaded is
    left there, and the request goes to Decision 7.
15. **A sample backup procedure**, `SYS$EXAMPLES:VAULT_BACKUP.COM`, at
    the author's request: a weekly image backup with /RECORD and daily
    incremental backups with /SINCE=BACKUP. Its labels never collide:
    a set name of four characters and the volume's number of two. It
    submits itself again for the next day, and runs unattended through
    the vault. Its comments teach the strategy.

16. **BACKUP's first reel is waited for** *(added in subtask 4)*: a
    save, restore, listing, or compare on an empty tape drive waits for
    the reel as MOUNT/FOREIGN does (`waitForReel`), where it failed at
    once (OPENOUT and MEDOFL). The DCL Dictionary's BACKUP /ASSIST
    "allows operator or user intervention if a request to mount a
    magnetic tape fails"; how VMS 7.1's BACKUP waits is unconfirmed (no
    probe loaded an empty drive), and govax's waits as its MOUNT does.
    The console of a single-user system still fails at once, as MOUNT
    does there, unless the vault is on (subtask 5). A read's wait names
    the label BACKUP would write the save set under (/LABEL, else the
    save set name's first six characters), which a read's mount doesn't
    check.

No probe of VMS: the vault is govax's, and the requests and replies it
uses are the ones VMS's were held to in Phases 191, 200, and 201.

## Subtasks

1. The survey, decisions, and subtasks. (done 2026-12-22)
2. `internal/vault`, a leaf: the directory's layout and name rules
   (fuzzed), finding, listing, and counting a user's reels and disks,
   the limit, and a reel's first file (by its HDR1, through
   `ansilabel`). (done 2026-12-22)
3. The configuration: `--vault`, `vax.vault.path`, `.create`, `.delay`,
   `.limit`, `.capacity` (`audit.go`, HELP CONFIGURATION KEYS), the
   console giving the System its vault. (done 2026-12-22)
4. Requests carry their needs (Decision 4): MOUNT's assisted mount,
   BACKUP's first and later volumes, RMS's volume sets, with no change
   in what anyone sees; tests that each path's need is right; a tape's
   silent wait (`VolumeWait`) and BACKUP's first reel waited for
   (Decision 16). (done 2026-12-22)
5. The vault in corevms: its delayed actions among the system's
   timers, the loader the console gives it (attach, unload, create and
   initialize), its replies and messages, coverage and single-user
   waits, and Decision 7's fallback; MOUNT of a reel in the vault.
   (done 2026-12-22)
6. BACKUP through the vault: first and later volumes saved, created
   when missing, restored and listed across volumes; the collision
   guard; the limit. (done 2026-12-22)
7. RMS volume sets through the vault. (done 2026-12-22)
8. The VAULT command. (done 2026-12-22)
9. Disks in the vault. (done 2026-12-22)
10. The sample backup procedure and the milestone: a week of backups
    in a batch queue with no operator, on reels small enough to need
    second volumes, restored and compared (a multitest). (done 2026-12-22)
11. Documents: USING-TAPES.md's section on the vault, USERS-GUIDE.md
    (the options, the keys, VAULT), HELP VAULT, VAX-VMS-INTERNALS.md;
    the security review, SECURITY.md's Survey 4. (done 2026-12-22)
12. Close-out: PLAN.md, CLAUDE.md, the follow-up list, the author's
    hands-on check. (done 2026-12-22; the hands-on check 2026-12-23)

## Where things stand

Done 2026-12-22, with the author's hands-on check (below) on
2026-12-23. The
vault serves MOUNT's assisted mounts of tapes and disks, BACKUP's
first and later volumes for saves, restores, listings, and compares,
and RMS's volume sets. It creates reels for writes, guards against a
save set running onto another, leaves what it can't serve to a person
or aborts it, and has the VAULT command. The sample procedure runs a
week of backups unattended (`TestVaultBackupWeek204`).

Follow-ups:

- **S4-2, a shared drive.** *(Done 2026-12-23: the vault's holds.)*
- **Privileged reach** (Decision 10): a way for a privileged process
  (SYSTEM restoring another user's tape) to name whose reel it means.
- **Disks the vault creates** (Decision 12): a size and a type would
  have to come from somewhere (VAULT CREATE/DISK, say, as govax's own
  verb may take qualifiers).
- **VAULT for operators**: `VAULT DELETE` and `VAULT CREATE` of another
  user's reels with OPER, as SHOW has; removing a departed user's
  reels (S4-4) is now a host task.
- **Unconfirmed rules**: how VMS 7.1's BACKUP waits for its first reel
  on an empty drive (Decision 16); the wrong-volume message naming the
  refused reel when a set is mounted with one label (subtask 7).
- **The MNT193 flake** came back in subtask 10's full run (case G03,
  COM where VMS has LEF) and passed alone; FLAKY-TESTS.md has it.

### The author's hands-on check

On a scratch profile (`govax --profile vaulttest ...`), with
`vax.vault.path` set or `--vault DIR`, `vax.vault.delay` left at 1:

1. As a user with access to MUA0: (SYSTEM, or after `SET SECURITY
   /CLASS=DEVICE/PROTECTION=W:RWLP MUA0:`): `VAULT CREATE TST001/LOG`,
   then `VAULT SHOW`. The reel is listed, 456 bytes, no first file.
2. `MOUNT MUA0: TST001` with the drive empty: after about a second the
   vault loads it, the console shows the vault's message, and MOUNT
   mounts it. Copy a file there, `DISMOUNT MUA0:`, `VAULT SHOW` again:
   the first file is named.
3. `BACKUP [...]*.*;* MUA0:BIG.BCK/SAVE_SET/REWIND/LABEL=BIG` with
   `vax.vault.capacity` small (say 1000000) and enough files to need
   two reels: BIG and BIG02 are created and listed by `VAULT SHOW`;
   `BACKUP/LIST MUA0:BIG.BCK/REWIND` reads both back without anyone
   loading a reel.
4. On a single-user console, `MOUNT MUA0: NOSUCH`: no one else could
   answer, so the vault aborts it ("VAULT has no reel NOSUCH for user
   ..." and OPRABORT). On a multiuser system, logged in at the console
   (an operator for every class) and by SSH or the web as another
   user, the same MOUNT from the second login stays for the console,
   with the vault's message saying why, and the console's `REPLY/ABORT`
   ends it. With `vax.vault.fallback` abort, it ends at once.
5. Submit `SYS$EXAMPLES:VAULT_BACKUP.COM` to a batch queue as a
   privileged user (it resubmits itself for 01:00 tomorrow) and read its
   log, `VAULT_BACKUP.LOG` in the account's login directory, after it
   runs: one backup, its reel in `VAULT SHOW`. Delete the next job
   (`SHOW QUEUE`, `DELETE/ENTRY`) when done.
6. On the host, the vault's directory: a subdirectory per user, mode
   0700, the reels 0600.

## Progress log

### 2026-12-22

- The design discussed with the author and the survey above made.
  The author accepted the recommendations: the name "vault",
  `--vault PATH|none` and `vax.vault.*`, the needs read rather than the
  texts, reels created only for writes, an abort when no person can
  answer, owner-only reels, the collision guard in this phase, drives'
  protection left to the site, and existing disks served. The author
  also asked for a sample backup procedure (Decision 15).
- Subtask 2: `internal/vault`. `Vault` over the directory: `UserDir`,
  `Path`, `Find`, `Prepare` (directories made 0700), `List`, `Users`,
  `Room` (the limit), and `Delete` (regular files only). `ValidUser` and
  `ValidLabel` are Decision 3's rules; `FuzzPath` holds every path that
  `Path` gives to the user's subdirectory and one file of the kind's
  type. `FirstFile` reads a reel's VOL1, HDR1, and HDR4 for the volume's
  label, its first file's name, and its file set. `TestLeaf` allows only
  `tapeimage` and `ansilabel` among govax's packages.
- Subtask 3: the configuration. `corevms.VaultConfig` (the directory,
  Create, Delay, Limit, Capacity) is what a System carries
  (`System.VaultConfig`), from the machine's `Vault`, which cmd/govax
  sets from `dclcmd.ReadVaultConfig`: `--vault` when given, else
  `vax.vault.path`, either from the profile's root; "none" or empty is
  no vault. The other keys are read with their defaults (write, 1
  second, 100, vax.tape.capacity's), and a value that isn't valid stops
  the run rather than being ignored. The keys are in `audit.go`'s
  `configKeys` with validators and under HELP CONFIGURATION KEYS' new
  "The vault".
- Subtask 4: needs. `corevms.VaultNeed` (Kind: VaultMount,
  VaultBackupVolume, VaultVolumeSet; the drive, the label, Write,
  Create, the save set and volume, Remount) rides on the request
  (`operatorRequest.need`): `MountRequest` and `TapeRequest` take it,
  BACKUP's question passing nil; RMS's volume-set request computes its
  own (`TapeVolumeWait.vaultNeed`, an empty label for a write given
  `newLabel`'s, as the stacker gives one). `System.OutstandingRequests`
  lists the requests with their needs and users. Found on the way: a
  tape's MOUNT asks no operator at all; it waits silently, as VMS
  7.1's did on simh. So the silent wait says its need too
  (`Environment.WaitForVolume`, a `VolumeWait` that `MountWait` holds
  in its `assistance` and ends with it, or that a process's deletion
  ends), and the vault can give one up (`GiveUp`), the mount failing as
  it would have (Decision 4's addition). And BACKUP's first mount of a
  reel didn't wait at all: a save to an empty drive failed with OPENOUT
  and MEDOFL, so no vault could have served a first volume. It now
  waits as MOUNT/FOREIGN does (Decision 16); `mountForBackup` takes the
  need in place of its `wait` flag (`backupTape.backupNeed`). The
  vault's reel reader joins corevms's `hostAccessReasons`. Multitest's
  `TestVaultNeeds204` holds each need: BACKUP's save and listing, MOUNT
  of a tape, given up and failing with MEDOFL, and a disk's assisted
  mount with its request.
- Subtask 5: the vault. `corevms/vault.go`: `pollVault`, run among
  `pollEvents`' looks, sees each request with a need and each silent
  wait, and serves it once `vax.vault.delay` has passed on the system's
  clock since it was seen; `nextVaultTime` joins `nextTimer`, so an idle
  machine's quantum clock moves on to it (a one-second delay costs a
  test nothing). `vaultServe` finds the user's container
  (`internal/vault`), refuses a busy drive, creates a reel for a write
  that may have one (`vaultCreate`: the limit, the user's directory,
  then the loader), applies the collision guard (`vaultGuard`, over
  `vault.FirstFile`), loads, tells the operators, and answers
  (Decision 8). `vaultRefuse` is Decision 7, as refined: `vaultPerson`
  and `AbortAlways`. Answers go through `answerRequestBy`, REPLY's
  `answerRequest` with the operator's name given. The loader is the
  console's (`vaultLoader`, `machine.Hooks.Vault`, `System.VaultLoader`)
  over dclcmd's `vault.go`: `VaultDriveState`, `VaultLoad`, and
  `VaultCreateReel`, each a trusted `AttachContainer` marked
  `Vault` (`rms.AttachOptions.Vault`, `Attachment.Vault`), the reel
  created and initialized by `MountTable.InitializeTape`, or left blank
  for a volume set, and deleted again if it can't be made whole. Each of the vault's reels is loaded with `vax.vault.capacity`, as it
  was created with it (Decision 13).
  Coverage: `MountRequestCoveredFor` and `TapeRequestCoveredFor` count
  the vault for a need it serves (`VaultServes`); the single-user
  refusals (`assist.go`'s `ask`, `waitForReel`, `TapeVolumeWait.
  Unanswerable`) and BACKUP's choice of prompt or request
  (`loadNextReel`) let such a request be made. `vax.vault.fallback`
  (`operator` or `abort`) joins the keys. multitest's `Options.Vault`
  boots a system with one. Tests: multitest's `TestVaultMount204`
  (MOUNT served, the message, DISMOUNT returning the reel, another
  user's reel refused), `TestVaultFallback204` (left to CAROL, who
  loads it; given up with no one; `abort`), and dclcmd's
  `TestVaultConsoleMount` (the single-user console's MOUNT served, with
  a one-second delay; a missing reel given up at once).
- Subtask 6: BACKUP through the vault, with no operator. What subtask 5
  built carried it: no code changed, only tests. multitest's
  `TestVaultBackup204` saves to a label the vault hasn't (the reel
  created and initialized), then saves a file of 2.2 million bytes on
  reels of a million, the vault creating W52G02 and W52G03 in answer to
  BACKUP's requests (`%BACKUP-I-OPREPLY, operator reply is "W52G02"`,
  then `%MOUNT-I-RQSTDON`, as a person's answer gives, and the DENSITY
  warning VMS gave for each new reel in bck201), lists the save set
  across the three reels and restores from them, DIFFERENCES finding the
  file as it was. `TestVaultBackupGuards204`: December 22's daily run
  onto a second volume, DY1202 by BACKUP's rule, finds December 2's
  reel of that label and the guard refuses it; with no operator the
  request is aborted, and BACKUP ends as at a person's REPLY/ABORT
  (`%BACKUP-F-ABORT`, the vault's text the reply it shows, December 2's
  reel untouched). At `vax.vault.limit` a new save's first reel isn't
  created and the mount fails with MEDOFL.
- Subtask 7: RMS's volume sets through the vault. multitest's
  `TestVaultVolumeSet204`: a set mounted as RMS201,RMS202, a file copied
  past the end of RMS201, the vault creating RMS202 blank and answering
  as REPLY/BLANK_TAPE does, then the file copied back, a REMOUNT of
  RMS201 and a MOUNT of RMS202 each answered with the label, the file
  as it was. A set mounted with one label, RMS301, asks for its second
  volume with none ("MOUNT new relative volume 2 ()"): `vaultNeed` now
  gives a read the label `newLabel` gives a write, BACKUP's rule, so
  that the vault reads back the RMS302 it made (govax's choice, as the
  write's was). A request made again because a reel was refused has no
  need (`need.Trouble`), so the vault, which would load the same reel,
  leaves it to a person: the test's wrong RMS402 is loaded once, and
  CAROL loads the right reel and replies. The refusal's notice, for a
  request with no label, names the reel refused ("RMS402 not on
  _GOVAX$MUA1:", unconfirmed) where it had named nothing.
- Subtask 8: the VAULT command, `dclcmd/vaultcmd.go`, CONSOLE.DCL's
  `verb vault` with the keywords SHOW, CREATE, and DELETE
  (`vault_actions`), bound in console's dispatch.go. VAULT SHOW's table
  gives each reel's or disk's label, kind, bytes, when it was last
  written, a reel's first file ("(no files)", "(not labeled)"), and the
  drive it is in (`MountTable.AttachedTo`); /USER of another user and
  /ALL need OPER (SS$_NOPRIV). VAULT CREATE initializes the reel in a
  drive of a mount table of its own (`createVaultReel`), as tapehost
  builds one (only cmd/govax may import tapehost), so no drive of the
  system's is used; it counts toward the limit but needs no
  `vax.vault.create`, the user naming the reel. VAULT DELETE leaves a
  reel in a drive. govax's messages NOVAULT, VAULTNONE, VAULTEXISTS,
  VAULTNOTFOUND, VAULTLOADED, VAULTLIMIT, VAULTNAME, VAULTCREATED, and
  VAULTDELETED (`vmserrors/codes_vax.go`). HELP VAULT
  (`help/vault.hlp`), its example's sizes from a run. Tests: dclcmd's
  `TestVaultCommand` (single-user: CREATE, a MOUNT of the new reel and
  a file copied to it, SHOW, DELETE refused and done, the limit, names,
  no vault) and multitest's `TestVaultCommand204` (OPER for /USER and
  /ALL, CAROL's own subdirectory).
- Subtask 9: disks in the vault. What subtask 4 wired (the disk's need
  in `assistedMount`) and subtask 5 served carried it, with no code
  changed. multitest's `TestVaultDisk204`: MOUNT DUA3: SCR191, the drive
  empty, is the assisted mount, and the vault loads ALICE's SCR191.DSK;
  DISMOUNT unloads it (the vault's disks go back as its reels do), and
  a second MOUNT loads it again; a label the vault hasn't is refused
  ("VAULT has no disk NODISK for user ALICE"), with no operator the
  request aborted, MOUNT ending with OPRABORT, and no disk created;
  VAULT SHOW lists the disk, its first file "-".
- Subtask 10: the sample backup procedure and the milestone.
  `SYS$EXAMPLES:VAULT_BACKUP.COM` (`bootdata/files/examples`, shipped
  by sysvol): P1 the disk, P2 the drive, P3 the queue. In batch it first
  submits itself for TOMORROW+01:00, so a failed night doesn't end the
  cycle. Sundays are BACKUP/IMAGE/RECORD to FUL1 to FUL5 (the Sunday's
  number in the month), other nights BACKUP/RECORD/SINCE=BACKUP to IMON
  to ISAT, each with /REWIND and /LABEL=set01, the save set named for
  its first reel (FUL401.BCK), so that a restore's BACKUP asks the vault
  for that reel by default (BACKUP's label is the save set name's first
  six characters). /IGNORE=INTERLOCK saves files open for writing, the
  job's own log among them, which BACKUP otherwise leaves out with
  ACCONFLICT (the milestone's first run found it). A warning's status
  is not a failure: the procedure tests the severity. Its comments
  teach the rotation (grandfather-father-son), how the vault serves
  it, the labels, and a rebuild.
  The milestone, multitest's `TestVaultBackupWeek204`: the procedure
  submitted as BACKUPS (BYPASS, OPER, VOLPRO, LOG_IO, SYSPRV) to a
  batch queue, eight nights with no operator, the day's changes made
  between them (files written, NOTE.TXT replaced, GONE.TXT deleted, a
  second big file), reels of a million bytes; each night's log
  complete, a reel for every set and a second for the first night's
  save and the image; then, as BACKUPS, the last image restored to a
  new disk in DUA2 and the incrementals since it, newest first, and
  ALICE's directory and files compared with DUA1's. A night's job runs
  between two of RunUntil's looks (its DCL and BACKUP are Go), so the
  first run saw about 72 nights for each one it waited for:
  `System.CompletedJobs`, the count of batch jobs ended, is the mark,
  and RunUntil looks before an idle system's clock moves on to the next
  job, so the day's work falls between nights. The week starts on the
  host's weekday; any start holds one Sunday and reuses the first
  night's set on the eighth.
- Subtask 11: the documents and the security review. USING-TAPES.md's
  new section 9, "The vault" (the later sections renumbered): turning
  it on and its keys, a MOUNT served, a save across two created reels,
  the listing, VAULT SHOW, volume sets, whose reels, the fallback,
  disks, and the sample procedure, its examples from a run at a
  single-user console. USERS-GUIDE.md: `--vault` among the global
  options, "The vault" among the configuration keys, a paragraph in
  "Files on a tape", `#### VAULT` in 6.2, and the places that said a
  single-user console's request could never be answered.
  VAX-VMS-INTERNALS.md's 8.9 gained "The vault" (needs, volume waits,
  `pollVault` among the events and timers, the loader, coverage).
  SECURITY.md's Survey 4 (Appendix E), folded into 3.2, 4.1, and 7:
  S4-1, a reel in the vault could have no end (`vax.tape.capacity` 0),
  fixed: `vax.vault.capacity` takes 1 or more, and `VaultReelCapacity`
  gives every load and create a finite capacity, a TU81's at the last;
  the limit times the capacity is guidance. S4-2, on a shared drive
  one user's request can take out another's freshly loaded reel, open
  (labels keep data from crossing). S4-3, an account named VAULT,
  accepted; S4-4, a departed user's name, accepted; S4-5 and S4-6, the
  host files and whose reels, sound (multitest's
  `TestVaultDriveProtection204`: a drive the user may not use refuses
  MOUNT and BACKUP before any request); S4-7, subtask 7's fix of a
  refused reel loaded again.
- Subtask 12: the close-out. PLAN.md's summary and index row, CLAUDE.md's
  phase list and architecture map, the follow-up list above, and the
  author's hands-on checklist; `build -i`.

### 2026-12-23

- The author's hands-on check (the checklist above) went well.
- S4-2 fixed, at the author's request. The survey had it half right:
  besides another user's request taking out a reel the vault had just
  loaded, another user's MOUNT already waiting on the drive woke for
  the new reel and failed on its label (INCVOLLABEL), and a BACKUP's
  first-reel wait would have mounted it foreign. Now a reel the vault
  loads for a request is held for that process (`vaultHold`, by drive)
  until a volume is mounted from it, the process ends, or the hold's
  time passes (`VaultConfig.Hold`, a minute by default; no key sets it,
  it is for tests, whose clock is real time). A request for a held
  drive from another process is put off, looked at each time and due
  on an idle machine when the hold runs out; a waiting mount ignores a
  change that is a reel held for another (`VaultHeldForAnother`,
  asked by dclcmd's `MountWait`). rms marks a container once a volume
  is mounted from it (`Attachment.Used`), so the loader's drive states
  tell fresh (loaded, never mounted) from idle (mounted and dismounted)
  and mounted, a foreign disk mount now counted as mounted (it was
  idle, so the vault could have taken a disk mounted foreign out of
  its drive). A request refused because the vault's own reel is
  mounted says so ("VAULT cannot load _NODE$MUA1:, where a volume is
  mounted"). multitest's `TestVaultSharedDrive204` suspends ALICE once
  her MOUNT waits, so her reel sits unused, with CAROL's MOUNT waiting
  on the same drive: CAROL's MOUNT keeps waiting and her request is
  put off until ALICE, resumed, mounts; then CAROL's fails. With ALICE
  suspended past the hold, CAROL is served and ALICE's MOUNT fails
  rather than mounting CAROL's reel. Without either half of the fix
  the test fails. SECURITY.md's S4-2 is fixed; USING-TAPES.md and
  VAX-VMS-INTERNALS.md say how the hold works.
- Found on the way: multitest's `TestINC202Oracle` fails at N03 on any
  day but 2026-12-22, on the committed code too. Its clock starts at
  VMS's run (2026-12-22 06:47) while volume dates are the host's
  clock, so `/BACKUP/SINCE=TOMORROW` takes files backed up today.
  Not this phase's: govax's file dates should follow the system's
  clock, which needs ods2 API; offered to the author as a task of its
  own. *(Done 2026-12-23: a volume's dates follow the system's clock,
  `rms/volclock.go` over ods2's `volume.Clock`; `TestINC202Oracle`
  passes on any day.)*
