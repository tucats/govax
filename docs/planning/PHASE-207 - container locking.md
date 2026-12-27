# Phase 207 — Container locking and host diagnostics

**Status:** planned and reviewed 2026-12-27. Under way.

## Goal

1. **One writer.** No two govax processes write one container (a disk's
   or a reel's image) at the same time, and none reads one while another
   writes it, on macOS, Linux, and Windows.
2. **The operator can find out why.** When govax refuses something
   because of a lock on the host, the user sees a message fit for any
   user, and the person at the host's console is told the rest: which
   file, and which process holds it. (The author's request, 2026-12-27.)

## Non-goals

- Two sessions sharing a volume for writing, as a VAXcluster does.
- Stopping other programs. The locks are advisory on macOS and Linux:
  simh, `cp`, and `rm` take no notice of them.
- Host file commands aimed at a container's own path (DELETE/HOST, COPY
  over it). They are host file access, which the host gate governs.
- Logging every host failure. This phase builds the facility and sends
  it what locks refuse; other sources can follow.

## Survey (2026-12-27)

### Two writers damage a volume at once

`rms.MountTable.Attach` refuses one container in two drives
(`InUseError`), but it looks only at its own mount table, so another
process isn't seen. In a trial, two mount tables mounted one new RX33
container for writing and created files in turn. After one file each,
every later create by the first failed ("index-file bitmap
inconsistency"). Each session keeps the bitmaps and headers in memory
and writes its own idea of them.

### What is locked today

`internal/hostlock` is an exclusive `flock`, by path. These use it:

| Lock | Held | When another holds it |
| --- | --- | --- |
| System volume's container | while mounted for writing | mounted read-only, `%MOUNT-I-SYSREADONLY` |
| Queue manager (`.manager` beside the queue file) | while the manager runs | `%JBC-E-QMANNOTSTARTED` |
| SYSUAF's and the queue file's `.lock` | for one change | waits, with no limit and no message |
| A profile's root (made, moved, deleted) | for the operation | waits, or `%GOVAX-F-ROOTBUSY` |

Every other container is unprotected: the default volume (which profiles
can share), `--mount`, `--attach`, SYSMAN's CONTAINER ATTACH,
MOUNT/CONTAINER, and the vault's disks and reels. On Windows
`lock_other.go` locks nothing, so not even the system volume is
protected (Phase 87's follow-up).

### What opens a container

Nearly everything goes through `rms.openAttachment`, whose open file
lives as long as the attachment. These don't:

| Path | Does |
| --- | --- |
| `rms.InitializeContainerWith` (INITIALIZE/CONTAINER) | truncates and formats an existing file |
| `rms.RepairContainer`, `AnalyzeContainer` (`govax analyze --disk-structure`) | writes, reads |
| `govax tape create --replace`, `trim` | truncates |
| `govax tape list`, `check` | reads |
| `tapehost.Build` with replace | truncates, before it attaches |
| `exchange.Build` (`govax probe`) | deletes and makes again |
| `vault.Delete`; `vault.FirstFile` | deletes; reads a reel's first labels |
| `--system-initialize` | renames to `.old` |

### What a trial lock showed

A `flock` was put on the attachment's own open file, exclusive when
writable and shared when write-locked, and the whole test suite run
(browser tests off).

- **The system volume locks itself out.** `openSystemContainer` locks
  the file through one open file and `Attach` opens another, and two
  open files conflict even in one process. Its lock has to become the
  attachment's.
- **Unlock before closing.** With only a close, the lock outlives it
  while a child process being started has a copy of the descriptor. With
  four goroutines starting processes, 2,676 of 20,000 attempts to take
  the lock again were refused; with an unlock before the close, none.
  This made `TestTapeBuildFilesExtract` fail in full runs only.
- **The rest of the failures were eight tests**, all expected:
  - three are about a second session's read-only system volume, which
    reads beside a writer by design (Phase 87, Decision 7);
  - four want `InUseError`, which names the drive, where the lock
    refused first: the mount table must be asked before the lock;
  - `TestSharing_flush` reads a volume through a second mount table to
    see what `$FLUSH` wrote.

### How a lock's refusal looks

With one session running on a profile, a second one's `START/QUEUE/MANAGER`
gives

```text
%JBC-E-QMANNOTSTARTED, queue manager could not be started
```

and nothing more, while its `SHOW QUEUE/MANAGER` says `running, on
BABYGRAND::`. INITIALIZE/QUEUE, START/QUEUE, and SUBMIT fail the same
way. All of them reach `System.startHere`, which knows the reason and
drops it. The manager's quiet start at boot drops it there too.

What govax has for telling an operator doesn't fit as it is:

- `PostOperatorReport` (`corevms/report.go`) can be called from any
  goroutine and handles an idle or missing console, but with someone
  logged in there it sends an OPCOM message of class NETWORK. That
  reaches every terminal enabled for the class, remote ones included.
- `OPERATOR.LOG` is on the system volume, where remote users with
  privilege can read it. And in the commonest case, a second session,
  the volume is read-only, so the log can't be written at all.
- `consoleNotice` writes to process 1's terminal, which isn't always the
  console.

`flock` doesn't say who holds a lock, so a holder has to leave its name
somewhere.

## Decisions

### Locks

1. **The attachment holds the lock**, on its own open file, from
   `openAttachment` until `Detach`, `endMount`, or `DetachAll`. Writable
   takes an exclusive lock, write-locked a shared one: many readers, or
   one writer. Every way of attaching gets it with no code of its own.
   A volume mounted read-only in a writable drive keeps the exclusive
   lock, because the drive can still be written.
2. **The order of the checks** is: the file, this mount table
   (`InUseError`, naming the drive), then the lock (a new
   `rms.LockedError`).
3. **hostlock grows** `TryLockFile(f *os.File, mode)`, with `Shared` and
   `Exclusive`, and an unlock that always comes before the close.
   `TryLock` and `Wait` stay.
4. **A busy container is refused**, for reading or writing, with
   `%MOUNT-F-BUSY` (`-SYSMAN-E-BUSY`), "container !S is in use by another
   govax session". INUSE stays for a drive of this system. The default
   volume gives its usual warning with that reason, and govax starts
   without it. It isn't quietly mounted read-only: a reader that caches
   a directory another session is changing gets wrong answers, not just
   old ones. (Question 1.)
5. **The system volume keeps today's exception.** A second session can't
   run without it, so it reads beside the writer, with no lock, through
   an attach option only `MountSystemVolume` sets. `Attach` reports
   `LockedError`, and `MountSystemVolume` then asks for the unlocked
   read. A container it creates or renames stays locked across the
   change, so that two sessions starting together still can't both make
   one.
6. **MOUNT/CONTAINER/NOWRITE attaches write-locked**, so that two
   sessions can read one container. Today it attaches for writing
   whatever the mount asks.
7. **The other paths** take the same locks: exclusive before a truncate,
   format, repair, rename, or delete; shared to read. `vault.FirstFile`
   takes none, since the reel may be in this system's own drive.
8. **The vault and the reel stepper** treat a busy container as a load
   that failed: the request stays with the operator and the user's
   message says the container is in use.
9. **Windows** uses `LockFileEx` from `golang.org/x/sys/windows`, already
   a dependency. Its locks are mandatory: they block other handles'
   reads and writes of the locked bytes. So govax locks one byte far past
   any container's end.
10. **A file system without locks** (some network shares) doesn't stop
    an attach: govax attaches the container unlocked and says so on the
    host's console (Decision 12). (Question 2.)

### Host diagnostics

11. **Two audiences, two messages.** The user's message never has a
    process ID, a profile, or a host path the user didn't type. VMS's
    messages stay as they are, `QMANNOTSTARTED` included. The rest goes
    only to the host's side.
12. **One facility**, `System.HostDiagnostic`, callable from any
    goroutine and sent by the machine, as `PostOperatorReport` is. It
    writes to two places:
    - **the console**, OPA0: or TTA0:, on rows of their own through the
      terminal's driver, whether or not anyone is logged in there; a
      headless system's event log if there is no console. It isn't an
      OPCOM message: no other terminal gets it, whatever classes it has
      enabled, and `OPERATOR.LOG` doesn't either;
    - **a host log**, `govax-host.log` in the profile's root, each line
      with the time and process ID, mode 0600, appended, and started
      again (the old one kept as `.old`) past 1 MB.

    ```text
    %GOVAX-I-HOSTLOCK, "/Users/me/.govax/default_root/qman.json.manager" is locked
    -GOVAX-I-REASON, the queue manager cannot run in this session
    -GOVAX-I-HOLDER, held by process 4321, profile default, since 27-DEC-2026 15:29
    ```

    (The names and texts are drafts, for STYLE-GUIDE.md's rules.)
13. **Holders leave their name.** A session that takes a lock writes a
    small file in `~/.govax/holders`, named for the locked file's
    identity (device and inode) and the process: process ID, host name,
    profile, kind of command, path, mode, time. It's deleted with the
    lock. It is only read after a lock is refused and never decides
    anything, so one left by a crash does no harm; a process that no
    longer exists is skipped. With none found (another host user's
    govax, another program), the message says the holder isn't known. It
    never holds the command line.
14. **No flood.** A remote user who repeats SUBMIT mustn't fill the
    console. Each locked file is reported once until its holder changes
    or the lock is obtained; repeats only add to a count in the log.
15. **One-shot commands** (`govax run`, `govax link`) write the log
    only, so that their output stays as it is. (Question 4.)
16. **Long waits are told too.** `hostlock.Wait` reports a lock still
    held after 5 seconds, once. The session is stopped while it waits,
    and today nothing says why. This one is written straight to the
    host log and standard error, since the machine can't run.
17. **Sources in this phase:** the queue manager, containers, the system
    volume's SYSREADONLY, ROOTBUSY, and long waits.

## Questions for the author

Answered 2026-12-27: the author agreed with every recommendation, and
will run the Windows check.

1. **A container in use: refuse, or mount read-only?** Recommended:
   refuse (Decision 4). The cost is that a second session has no default
   volume while the first runs; today it gets one and may damage it.
2. **A file system with no locks: attach anyway?** Recommended: yes,
   with the diagnostic. Refusing would stop containers on such shares
   from working at all.
3. **Is the console plus a host log right**, kept apart from OPCOM and
   `OPERATOR.LOG` (Decision 12)? In a multiuser system, whoever is logged
   in at OPA0: sees the console's messages, SYSTEM or not. Recommended:
   accept that, since the console is the host's own terminal.
4. **One-shot commands: log only?** Recommended: yes. The alternative is
   standard error.
5. **Can you run the Windows check?** Subtask 6's code can be compiled
   here, but it needs a run on Windows: two sessions, one container.

## Subtasks

1. **hostlock**: `TryLockFile`, shared locks, unlock before close, the
   errors that mean "no locks here"; tests with child processes. (done 2026-12-27)
2. **Host diagnostics**: `HostDiagnostic`, the host log, the holders'
   files, the repeat rule. (done 2026-12-27)
3. **The queue manager and the other existing locks** report through it;
   long waits. (done 2026-12-27)
4. **Attachments**: the lock in `openAttachment`, `LockedError`, the BUSY
   messages, the system volume moved to the attachment's lock,
   MOUNT/CONTAINER/NOWRITE. (done 2026-12-27)
5. **The other paths**: INITIALIZE/CONTAINER, `govax analyze`, `govax
   tape`, `govax probe`, the vault, reel stepping. (done 2026-12-27)
6. **Windows**: `LockFileEx`. (done 2026-12-27)
7. **Security review**: what a remote user can learn or cause; a survey
   entry in SECURITY.md. (done 2026-12-27)
8. **Documents**, the author's hands-on check, the close-out. (done 2026-12-27)

Subtasks 2 and 3 don't depend on container locks and could be done alone.

## Tests

- Two mount tables in one process stand for two sessions, since two open
  files conflict; a few tests use a real child process, one killed with
  its lock held.
- Each pair of reader and writer, for a disk and a reel, through every
  way of attaching; each path of the survey's table against a held
  container, which must be unchanged afterwards.
- A release while child processes start.
- The queue manager refused: the user's text as today; the console and
  the log have the holder; a remote terminal enabled for every OPCOM
  class sees nothing; fifty SUBMITs give one report.
- The eight tests the trial found: seven pass unchanged, and
  `TestSharing_flush` reads through the unlocked option.

No VMS probe is needed: a host lock has no counterpart on VMS.

## Documents to update

USERS-GUIDE.md (containers, multiple sessions, batch's QMANNOTSTARTED,
the host log), USING-TAPES.md, DISK-DEVICES.md, SECURITY.md,
VAX-VMS-INTERNALS.md, HELP, the `doc.go` files of hostlock, rms, and
corevms, and Phase 87's follow-up marked resolved.

## Risks

- **Workflows that share a container today** will be refused, such as
  two sessions reading one that is attached for writing. The message has
  to make the remedy plain: attach it `/NOWRITE` in both.
- **Network file systems** differ. On Linux, NFS is believed to want the
  file open for writing before it gives an exclusive lock; attachments
  do that, but `hostlock.TryLock` opens for reading only. To be checked
  in subtask 1.

## Progress log

- 2026-12-27: the survey, with a trial lock run against the whole suite
  and then removed; this plan.
- 2026-12-27: the author's review: the recommendations accepted, and the
  Windows check to be the author's (subtask 6).
- 2026-12-27: subtask 1. `TryLockFile`, `Mode`, `Unsupported`. The
  holders' records (Decision 13) went into hostlock too
  (`holders.go`: `SetProcess`, `Holders`), and the long wait's report
  (`OnLongWait`), since every lock passes through it. They are settings
  of the process, made once by cmd/govax: host locks belong to the
  process as well. A file is opened for writing to be locked where the
  host allows it, for the network file systems that want that; none was
  at hand to check it on.
- 2026-12-27: subtasks 2 and 3. `internal/hostdiag` makes and logs the
  reports; `corevms/hostreport.go` shows them (`System.ReportHostLock`
  and its fellows, in place of one `HostDiagnostic`);
  `cmd/govax/hostreport.go` sets them up. What differs from the
  decisions:
  - A repeat is reported again after five minutes (Decision 14), so that
    an operator who tries later is told again.
  - ROOTBUSY names the holder on its own second line: whoever reads it is
    at the host, and there may be no root to log in.
  - The holder's line gives the profile and host only when they aren't
    this session's.
  - A session's end now lets the queue manager's lock go itself, so that
    its record goes too.
  - The author suggested gopackages' logging (2026-12-27). As it is, it
    can't be the host log: it prints to standard output with no file
    given, and empties the file it opens, which two sessions share. Its
    options are used: `--log host` logs every lock taken and released,
    and `--log-file` gets a copy of the log. Both were hidden before.
- 2026-12-27: subtask 4. The lock is `attachment.lock`, taken by
  `MountTable.claim` before anything else of the file is read; the error
  is `rms.ContainerBusyError` (rms had a `LockedError`), the messages
  BUSY. The system volume's second session attaches with
  `AttachOptions.BesideWriter`; `MountTable.Hold`, which held its lock,
  is gone. Checked with real processes: a second session's
  `--mount-write`, `--mount`, `--attach`, and MOUNT/CONTAINER of a
  container the first has are refused, the holder named in the log and,
  in a session, on the console. A report made before STARTUP.COM's
  INITIALIZE/MEMORY is carried to the new System. multitest passes in
  both modes but for `TestMNT193Oracle`'s known G03 (FLAKY-TESTS.md).

- 2026-12-27: subtask 5. `hostlock.Guard` runs a change of a whole file
  (a truncation, a deletion) under its exclusive lock, and the other
  paths go through it or `rms.lockContainer`. INITIALIZE/CONTAINER of a
  container in use is refused with INIT-F-BUSY, or INIT-F-INUSE, naming
  the drive, when this session has it; it wrote over either before.
  VAULT DELETE's refusal is GOVAX-E-VAULTBUSY. A busy reel of the vault's
  or of a stacker's series is a failed load, the operators told that it
  is in use. `govax tape trim` keeps one lock from reading the tape to
  shortening it. The vault's look at a reel's first file (`FirstFile`)
  takes no lock: it only advises, and the load after it does lock.
  `rms`'s crash-safety test analyzed a volume while it was mounted, which
  is refused now, and so analyzes a copy.

- 2026-12-27: subtask 6, but for the check on Windows. `lock_windows.go`
  locks one byte far past the end of the file, since Windows keeps other
  open files from reading or writing a locked byte. The file is opened
  with `FILE_SHARE_DELETE`, which `os.OpenFile` doesn't ask for: without
  it a locked file couldn't be renamed or deleted, as `Guard`, the
  system volume's replacement, and the profile roots do. It passes `go
  vet` and builds for amd64 and arm64; it hasn't run. The author's check
  is hostlock's tests, then two sessions with one container.

- 2026-12-27: subtask 6 checked by the author on Windows (arm64):
  hostlock's tests pass, and two sessions with one container behave as
  on macOS, a killed session's lock gone with it.

- 2026-12-27: subtask 7, SECURITY.md's Survey 5 (Appendix F) and
  section 4.4. It found that a report was compared with the last by the
  path as typed, so one file could be reported any number of times by
  spelling it in new ways, and that INITIALIZE/CONTAINER's look at its
  own session's drives, for a host without locks, wasn't on the command's
  path. Both are fixed. multitest's `TestLockSecurity207` holds what two
  remote users see.

- 2026-12-27: subtask 8, the documents: USERS-GUIDE.md ("Containers and
  other govax sessions" and the host log, in section 4), USING-TAPES.md,
  VAX-VMS-INTERNALS.md, SECURITY.md, HELP and SYSMAN's HELP, the `doc.go`
  files, CLAUDE.md, and PLAN.md. DISK-DEVICES.md needed nothing.

- 2026-12-27: the close-out. Every package passes, multitest in both
  modes and its browser tests in Chrome, but for webline's
  `TestHalfOpenFlood`, once under load (FLAKY-TESTS.md). Build 1.3-1885.
- 2026-12-27: the author's hands-on check passed: a single-user session
  holding a container, the system volume, and the queue manager beside a
  multiuser one; the reports at OPA0:, only `QMANNOTSTARTED` at an SSH
  login, the container mounted once the first session let it go, and the
  host log. The phase is closed.

## Where things stand

The phase is done (2026-12-27), with the author's hands-on check. What is
left for later:

- **A network file system** was never at hand: that one without locks is
  used with `NOLOCK`'s warning, and that NFS grants an exclusive lock on a
  file open for writing, are by the code and the manuals only.
- **The locks bind govax alone.** SIMH, `cp`, and `rm` don't ask for them.
- **A second session can't read a container beside its writer**, the
  system volume excepted. `AttachOptions.BesideWriter` would allow it, at
  the risk of reading a volume that is changing; no one has asked for it.
- **Other systems than macOS, Linux, the BSDs, and Windows** lock nothing
  (`lock_other.go`), and don't say so.
