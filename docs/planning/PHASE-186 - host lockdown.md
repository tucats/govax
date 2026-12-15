# Phase 186 — Host lockdown: no host for remote logins

## Goal

A multiuser govax open to outside users should not let a compromised
login explore the host. Today the host is behind one gate: in a
multiuser system `vax.sysprv.host` is forced on, so any process with
SYSPRV may name host files (`COPY /etc/passwd`, `DIRECTORY /Users/`,
`TYPE` of a host path, `RUN` of a host image, `MOUNT` of a container
file, EDIT/HOST's host editor over SSH). A stolen password of an
account with SYSPRV is the host.

The author's request (2026-12-15): a configuration key,
**`vax.multiuser.host`**, false by default. While it is false, no
process that a remote login started may use the host at all, whatever
its privileges. Set true, such a process may, subject to
`vax.sysprv.host` (SYSPRV) as today. The out-of-box system gives
remote users no host access.

## The survey (2026-12-15)

**The gate.** Every host access a user or program can direct asks one
of two functions in `corevms/hostaccess.go`: `Environment.HostAllowed`
(RMS's `Session.Locate` through `Session.HostAccess`, EXE$OPEN and
HFSRTL's HFS$OPEN through `hfs.Context.MayUse`, RUN's image) and
`HostCommandAllowed` (SPAWN/HOST, EDIT/HOST's editor, MOUNT and
INITIALIZE/CONTAINER of a container file). `TestNoUncheckedHostAccess`
holds every `os.Open`, `os.Create`, and `exec.Command` in govax to the
gate or to a listed reason; the listed ones are the system's own files
(configured by the operator: the queue file, the UAF, the page file,
`vax.library`, the printers' commands) or test support. So one check
added to the two functions covers every host path a user can name.

**Who is remote.** A login's class is on its job (`corevms.Job.Class`:
`JobLocal` for the console's, `JobRemote` for SSH's and the web's).
But a remote user can start processes with no terminal: a subprocess
(SPAWN, `$CREPRC`), which shares the job; a detached process (RUN
/DETACH, `$CREPRC`, LOGINOUT /AUTHORIZE), a new job made by
`newDetachedProcess`; and a batch job (SUBMIT, `$SNDJBC`), whose
process the job controller makes from the queue entry, so it would
look like the system's. DCL's `Remote()` takes a process with no
terminal for the console (for host programs' terminal), which is not
the answer here.

**Messages.** The gate returns SS$_NOPRIV, which RMS reports as
RMS$_PRV and DCL as `%SYSTEM-F-NOPRIV`.

## Decisions

**D.1 The key.** `vax.multiuser.host`, a boolean, false by default,
read when a multiuser system starts (`console`'s `multiuser.go`, where
`HostRequiresSYSPRV` is forced on) into `System.HostLocked`. It means
nothing to single-user govax, which has no remote logins.

**D.2 The origin mark** (the author's answer, 2026-12-15: inherited
origin). A job is *remote* when a login at a remote terminal made it,
or a remote process made it:

- an interactive login at an SSH or web unit (`JobRemote`) is remote;
  the console's logins (`JobLocal`) are not;
- a subprocess shares its job, and so its mark;
- a detached process's new job takes its creator's mark
  (`newDetachedProcess`), whatever image it runs, LOGINOUT included;
- a batch job's process takes its queue entry's: SUBMIT and
  `$SNDJBC` record in the entry whether the submitter was local
  (`jobqueue.Job.Local`). An entry with no record (one from an older
  queue file) is remote: the default is no access.

Process 1, STARTUP, SYSTARTUP_VMS.COM, the console's sessions, and
what they start are local.

**D.3 The gate.** With `System.HostLocked` on, `HostAllowed` and
`HostCommandAllowed` refuse a remote process with SS$_NOPRIV before
any privilege is looked at. Otherwise they are as today:
`vax.sysprv.host` (forced on in a multiuser system) asks SYSPRV. The
refusal is the privilege refusal's, NOPRIV, so a remote user learns
nothing about the host from it; SET DEBUG PRIVILEGES traces it, naming
the key, for the operator.

**D.4 Every host path.** No path is special-cased: host names in any
command, `/HOST`, a default directory or logical name on the host,
RUN and EXE$OPEN of a host image, HFSRTL (TYPE.EXE's host files),
MOUNT and INITIALIZE/CONTAINER of a container, EDIT/HOST's editor,
and SPAWN/HOST (already refused at a remote terminal, now in a remote
batch job too). The operator's configured files (the queue file, the
printers, `vax.library`) stay the system's.

## Subtasks

1. **The plan**: this doc, the PLAN.md row.
2. **The mark**: `Job.remote`, set at interactive logins, inherited by
   detached processes, and carried by `jobqueue.Job.Local` to batch
   jobs; tests in corevms. (done 2026-12-15)
3. **The gate**: `vax.multiuser.host` (`configKeys`, HELP
   CONFIGURATION KEYS), `System.HostLocked`, the check in
   `HostAllowed` and `HostCommandAllowed`, the trace; tests in corevms.
4. **The sweep**: multitest tests of every path from a remote session
   with SYSPRV (COPY, DIRECTORY, TYPE, RUN of a host image, MOUNT of a
   container, SET DEFAULT, EDIT/HOST, a SUBMITted job, RUN/DETACH,
   SPAWN), the console allowed, the key true with and without SYSPRV,
   a browser session's refusal.
5. **The documents**: USERS-GUIDE.md (the multiuser security section
   and checklist, the key's row), VAX-VMS-INTERNALS.md's host access,
   CLAUDE.md.
6. **The author's hands-on check.**
7. **The close-out.**

## Where things stand

Planned 2026-12-15, the author's answers taken (D.2). Subtasks 1 and 2
done; subtask 3, the gate, is next.

## Progress log

### 2026-12-15

- Subtask 1 done: the survey and decisions above; the author chose
  the inherited origin (D.2) and a phase of its own.
- Subtask 2 done, the mark: `corevms.Job.remote` and
  `Environment.RemoteOrigin`; an interactive login's job is remote when
  its class is `JobRemote` (`startSession`), a detached process's job
  takes its creator's (`newDetachedProcess`, which LOGINOUT
  /AUTHORIZE and RUN /DETACHED use too), and a batch job's process
  takes its entry's (`startBatchJob`), which `SubmitJob` (SUBMIT,
  `$SNDJBC`'s CLOSE_JOB and ENTER_FILE) records as
  `jobqueue.Job.Local`, omitted from the JSON when false, so an older
  entry is remote. Test: corevms's `TestRemoteOriginInherited`; the
  logins and batch jobs are tested by behaviour in subtask 4.
