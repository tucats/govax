# Phase 173 — profile roots

**Status:** planned 2026-12-12, from the author's request below; done
2026-12-12 (build 1.2-1595), ahead of Phase 172; subtask 6, a root
deleted with its profile, added and done the same day (build
1.2-1596); subtask 7, `config copy`, the same (build 1.2-1597). The author's
hands-on checks are listed at the end.

The author's request (2026-12-12): the system container, the queue
manager's files, and the authorization file all live in `~/.govax`, so
two govax systems one user runs collide there, whatever profile each
uses. Let each profile (`--profile`) select a *root* for its system: a
new configuration key, `vax.root`, names a host directory that holds the
default system container, the queue file, SYSUAF, and anything else that
had `~/.govax` as its home (gopackages keeps the profiles themselves in
`~/.govax`, and they stay there). A profile with no `vax.root` uses
`~/.govax/PROFILE_root/` (the profile's name, then `_root`), or the
equivalent under the user's home directory on Windows, which govax makes
if it isn't there: the default profile's root is
`~/.govax/default_root/`. On the first run after this is built, if govax
makes the default profile's root and the queue file, SYSUAF, and the
system container are in `~/.govax`, they are moved into the root. Each
time govax makes a root it says so as it starts:

```text
%GOVAX-I-ROOT, host root directory is "/Users/me/.govax/default_root"
```

Usually `vax.root` isn't set and every profile's root is
`~/.govax/PROFILE_root/`; the key is for storing a system elsewhere.
Document it in USERS-GUIDE.md and VAX-VMS-INTERNALS.md, following the
style guide. The author added that a new profile then makes a test
system with no danger to the default system's disk and settings, which
the documents should say, and which Claude's own ad-hoc runs may use in
place of scratch areas.

## Goal

Each profile a system of its own: `govax --profile test` boots a fresh
system volume, authorization file, and queue file in
`~/.govax/test_root/`, and nothing it does reaches the default
profile's. An existing user's files move once, untouched, into
`~/.govax/default_root/`.

## Survey (2026-12-12)

What lives in `~/.govax` today, and who names it:

| File | Default named by | Its key |
|---|---|---|
| `govax-system.dsk` (and `.old`, `--system-initialize`'s) | `dclcmd.DefaultSystemFile` | `vax.default.system.file` |
| `sysuaf.json` (and `.lock`) | `uaf.DefaultPath` | `vax.authorization.file` |
| `qman.json` (and `.lock`, `.manager`) | `jobqueue.DefaultPath` | `vax.queue.file` |
| `ssh_host_ed25519_key` (and `.pub`) | `cmd/govax/listener.go`'s `defaultHostKeyFile` | `vax.multiuser.hostkey` |
| `history.txt`, `debug_history.txt`, `asm_history.txt` | `cmd/govax/stats.go`'s `historyFilePath` | none |
| `govax.json`, the profiles | gopackages (`settings.ProfileDirectory`) | — |

Every one of them is resolved in `cmd/govax` (`run` and the helpers it
calls), before the console boots: `ensureAuthorizationFile`,
`ensureQueueFile`, `systemVolume`, `hostKeyFile`, `historyFilePath`.
Every subcommand but `config` and `script --command` goes through `run`.
`dclcmd.MountSystemVolume` falls back to `DefaultSystemFile` when given
no file, but only `cmd/govax` calls it without one.

gopackages' `settings.ProfileName` is the active profile's name
(`default` unless `--profile` names another), set before govax's action
runs; `settings.ProfileDirectory` is `.govax`.

Other host places govax uses, and why they stay as they are:

- **The printers' queue directories** default to the host's temporary
  directory, `govax-lpaN-queue` (Phase 161, Decision 4), shared by every
  govax on the host. A file's name there is its queue's and its own,
  with `_2`, `_3` added if one is already there (Decision 6), so two
  systems don't overwrite each other's files, but each sees the other's
  failed prints. Raised with the author (question 1): each default
  directory carries the profile's name (Decision 7).
- **EDIT/HOST's scratch files** are in `vax.editor.scratch` or the
  temporary directory, each with a name of its own: no collision.
- **The default volume** (`vax.default.volume.file`) has no default;
  a profile that names one names its own.
- **The page file** is a file on the system volume, so it is per root
  already.
- **Test processes** (`internal/testproc`) and multitest use temporary
  directories of their own.

## Decisions

**Decision 1 — what the root holds.** The defaults of everything in the
survey's table but the profiles: the system container, the
authorization file, the queue file, the SSH host key, and the prompt
histories kept on the host. A key that names a file (`vax.queue.file`,
...) still wins over the root, and its meaning is unchanged: a leading
`~/` the home directory, a relative path from the working directory.
The lock files beside each file follow it, since they are made beside
it. *(Changed by the author's answer to question 2: a relative path is
from the root; Decision 8.)*

**Decision 2 — where the root is.** `vax.root` if set: a leading `~/` is
the home directory, and a relative path is from the profile directory
(`~/.govax`), so the root doesn't move with the working directory.
Otherwise `~/.govax/PROFILE_root`, with any character in the profile's
name other than a letter, a digit, `-`, `_`, and `.` made `_`, so a
profile's name can't reach another directory. On a host whose file
names ignore case (macOS, Windows), profiles `Test` and `test` share a
root; that is the host's rule, not govax's.

**Decision 3 — made when needed.** Each start (every subcommand that
boots a system) makes the root if it isn't there, with its parents,
mode 0700 (it holds the password hashes), and says so with
`%GOVAX-I-ROOT`, the root's full host path in double quotes as the
style guide names a host file. A root that can't be made, or a file
where the directory should be, stops govax with `%GOVAX-F-ROOTFAIL` and
the reason. govax makes the root even when every key names its own
file, since the histories are there.

**Decision 4 — the move.** When govax makes the *default* profile's
root (wherever `vax.root` puts it), each of the survey's files that the
profile took by default — its key not set — and that is in `~/.govax`
is moved into the root, with `%GOVAX-I-ROOTMOVED` for each. Only the
default profile: before this phase every profile used these files, and
the default profile is the one whose system they are. Another profile
starts with a new system. A move is a rename, or a copy and a delete
when the root is on another file system. One that fails is
`%GOVAX-W-ROOTNOTMOVED` with RMS's reason, and govax goes on, the file
left where it was (the root's own made new, as for a new user).
`govax-system.dsk.old` moves with its container. The lock files beside
the moved files (`sysuaf.json.lock`, `qman.json.lock`,
`qman.json.manager`) are empty and are deleted, not moved.

**Decision 5 — not while an older govax runs.** A govax built before
this phase may be running on those files. Before it moves anything,
govax tries the locks such a session holds: the system container's
(`hostlock`, Phase 87 Decision 7) and the queue manager's
(`qman.json.manager`). If either is held, it makes no root and stops
with `%GOVAX-F-ROOTBUSY`, so the move happens whole on a later start.
Two new govax sessions starting at once take a lock of their own,
`~/.govax/root.lock`, around making a root and the move, so one makes
it and the other finds it made. (On Windows `hostlock` locks nothing;
the check is Unix's.)

**Decision 6 — tests.** `cmd/govax`'s TestMain names a root of its own
(`rootOverride`, beside its `authorizationFile` and `queueFile`), so no
test makes or moves anything in the author's `~/.govax`; a child run as
govax (`asGovax`) takes its home directory as its root, so two runs
that share a home share their histories, as now. The root's rules are
tested as functions over directories a test makes.

**Decision 7 — the printers' queue directories** (the author's answer
to question 1). A printer's default queue directory carries the
profile's name, `govax-PROFILE-lpaN-queue` in the host's temporary
directory (`govax-default-lpa0-queue` for the default profile's LPA0:),
the name made safe as a root's is (Decision 2), so two profiles' print
files never meet. They stay in the temporary directory, not the root.

**Decision 8 — relative paths from the root** (the author's answer to
question 2: there are few enough installations that the change is
worth its incompatibility). A relative host path in a configuration key
that names a file or directory of the system's is from the root rather
than the working directory, so a profile's own files stay together:
`vax.default.system.file`, `vax.authorization.file`, `vax.queue.file`,
`vax.multiuser.hostkey`, `vax.default.volume.file`,
`vax.printer.lpaN.queue` and `vax.printer.default.queue`,
`vax.editor.scratch`, and `vax.startup.procedure` when it names a host
file. A leading `~/` is still the home directory. The command line's
paths (`--system-file`, `--mount`, a subcommand's files) are still from
the working directory, as a shell's are, and so are the search paths
`vax.path` and `vax.library`, which find a user's files.

**Decision 9 — a root goes with its profile** (the author's request
after the phase was done, 2026-12-12). `govax config remove NAME` is
gopackages' command, so gopackages gains a hook an application
registers (`settings.OnDeleteProfile`, `app.App.OnDeleteProfile`,
v0.1.7): `DeleteProfile` calls it with the profile's name and a copy of
its items before it deletes the profile, its lock not held, and an
error from it stops the delete. govax's hook deletes the profile's root
if it is in its default place (`vax.root` not set), with
`%GOVAX-I-ROOTDELETED`; keeps a root `vax.root` names, which is a place
the user chose and may hold other things (`%GOVAX-I-ROOTKEPT`); refuses
while a session holds the root's system container or queue manager
lock, wherever the profile's keys put them (`%GOVAX-F-ROOTBUSY`), under
`root.lock` so that no start makes it meanwhile; and stops the delete
with `%GOVAX-E-ROOTNOTDEL` if the root can't be deleted, so that the
remove can be done again. Files other keys name outside the root are
kept. The printers' queue directories, in the temporary directory, are
left to the host's cleaning.

**Decision 10 — a profile copied from another** (the author's request,
2026-12-12). `govax -p NEW config copy OLD` gives NEW a copy of OLD's
settings, so a new profile can start from a curated one. It is
gopackages' (`settings.CopyProfile`, `config copy`, v0.1.8): the active
profile's items are replaced by a copy of OLD's, its name and
description kept, nothing but the settings copied; a profile with
settings of its own is replaced only with `--force` (so a slip of `-p`
can't overwrite a curated profile), and a profile can't be copied onto
itself. An application's `CopyHook` (`OnCopyProfile`, the author's
choice of design) sees the items first and returns those to store.
govax's leaves out `vax.root` (the two would be one system) and a key
naming one of the system's own files (`vax.default.system.file`,
`vax.authorization.file`, `vax.queue.file`, `vax.multiuser.hostkey`,
`vax.default.volume.file`) by an absolute path or one from `~/`, which
the copy would share; each with `%GOVAX-I-NOTCOPIED`. A relative path is
copied, since it is from the new root; `none` too. Keys naming things
two systems may share (a printer's queue directory, the editor's
scratch directory, a startup procedure, `vax.path`) are copied.

## Questions for the author

1. Should the printers' default queue directories
   (`$TMPDIR/govax-lpaN-queue`) move under the root too, or carry the
   profile's name, so that two systems' failed prints don't share a
   directory? *(Answered 2026-12-12: carry the profile's name, staying
   in the temporary directory; Decision 7.)*
2. Should a relative path in the file keys (`vax.queue.file`,
   `vax.default.volume.file`, ...) be from the root, rather than from the
   working directory as now? It would make a profile's own files easy to
   keep together, but changes the meaning of a setting someone has.
   *(Answered 2026-12-12: from the root; Decision 8.)*

## Subtasks

1. The plan: this document and PLAN.md's row (done 2026-12-12).
2. `vax.root`: the root found and made, `%GOVAX-I-ROOT` and
   `%GOVAX-F-ROOTFAIL`; the defaults of the system container, the
   authorization file, the queue file, the host key, and the histories
   in it; the key in `configKeys` and HELP CONFIGURATION KEYS; tests
   (done 2026-12-12).
3. The move: the default profile's files moved from `~/.govax`
   (Decisions 4 and 5), `ROOTMOVED`, `ROOTNOTMOVED`, `ROOTBUSY`; tests
   (done 2026-12-12).
4. Relative paths from the root, and the printers' queue directories
   named for the profile (Decisions 7 and 8, the author's answers)
   (done 2026-12-12).
5. The documents: USERS-GUIDE.md (configuration, the system volume,
   looking after the data, test systems with a profile of their own),
   VAX-VMS-INTERNALS.md, the help files, CLAUDE.md, and PLAN.md's
   summary (done 2026-12-12).
6. A root deleted with its profile (Decision 9): the hook in
   gopackages, tagged v0.1.7 and pushed; govax on it, with
   `cmd/govax/rootdelete.go`, ROOTDELETED, ROOTKEPT, ROOTNOTDEL; tests;
   the documents (done 2026-12-12).
7. A profile copied from another (Decision 10): `config copy` and its
   hook in gopackages, tagged v0.1.8 and pushed; govax on it, with
   `cmd/govax/rootcopy.go` and NOTCOPIED; tests; the documents (done
   2026-12-12).
8. A server profile, at the author's request: `vax.multiuser.port` and
   `vax.multiuser.headless`, defaults for `--multiuser` and
   `--headless`, so that `govax --profile server` starts a server
   (`multiuserFromConfig` in `cmd/govax/multiuser.go`); tests; HELP
   CONFIGURATION KEYS, HELP GOVAX MULTIUSER, and USERS-GUIDE.md's "A
   server profile" (done 2026-12-12).

## Progress log

- **2026-12-12** — Planned from the author's request and the survey;
  subtask 1 done.
- **2026-12-12** — Subtask 2: `cmd/govax/root.go` finds the root
  (`rootPath`), makes it under a lock in the profile directory
  (`makeRoot`, `root.lock`), and records it (`hostRoot`); `run` calls
  `ensureRoot` before the authorization file. The defaults became names
  (`dclcmd.SystemFileName`, `uaf.DefaultName`, `jobqueue.DefaultName`)
  that `cmd/govax` puts in the root; `MountSystemVolume` with no file is
  now NOSYSVOL ("no container is named"), since only `cmd/govax` relied
  on the old default. The five messages are in `vmserrors`'s table.
  `cmd/govax`'s TestMain gives the tests a temporary root, and a child
  run as govax its home directory. A run with `HOME` a scratch directory
  and `--profile alpha` made `alpha_root` with its container and SYSUAF,
  and said ROOT once. The author answered both questions the same day;
  the answers are Decisions 7 and 8 and a new subtask 4.
- **2026-12-12** — Subtask 3: `cmd/govax/rootmove.go`. `rootFiles` is
  the survey's table; `rootSource.files` takes those the default profile
  took by default and that are in `~/.govax`, `hold` tries the system
  container's and the queue manager's locks (ROOTBUSY, and no root,
  when either is held), and `move` renames each (a copy and a delete
  when the rename fails, as across file systems), deleting its empty
  lock files. A first draft's ROOTNOTMOVED showed Go's text in a
  `-GOVAX-I-REASON` line (`rms.ExplainOwn` turns a host error RMS has no
  condition for into a Reason); `rms.Explain` gives RMS's condition, and
  `rootFailure` does the same. Checked by hand with `HOME` a scratch
  directory holding an old-style `.govax` (a container, SYSUAF, its lock
  file, a history): the first start said ROOT and three ROOTMOVED and
  ran on the moved files; the second said nothing.
- **2026-12-12** — Subtask 4: `hfs.FromRoot` is the one rule for a host
  path a key gives ("~/" the home directory, a relative path from the
  root, none from the working directory when there is no root, as for
  a test's console). `cmd/govax` takes each of its keys' paths through
  it (`fromRoot`): the authorization and queue files, the host key, the
  system container (`--system-file` still from the working directory,
  and `none` still none), the default volume, and a host startup
  procedure (which had no "~/" before). The machine carries the root
  and the profile's name (`HostRoot`, `Profile`) to the printers
  (`hostprint.Place`, in `corevms.PrintHost`) and to dclcmd's Context
  (`vax.editor.scratch`). A printer's default queue directory is
  `hostprint.DefaultQueueName`: `govax-PROFILE-lpaN-queue`, or the old
  name with no profile. The profile's name in a file's name is made
  safe by `profileFileName`, which `rootName` now uses too.
- **2026-12-12** — Subtask 5: USERS-GUIDE.md's chapter 4 has "The root
  directory of a profile", with "A test system" (the author's addition:
  a new profile is a safe, separate system) and "Files from an earlier
  govax"; the key tables say a relative path is from the root and give
  the new defaults, and every example and passage that named a file in
  `~/.govax` names it in the root. The first-start example under "The
  root directory of a profile" is build 1.2-1595's output (the path
  `/Users/me`). VAX-VMS-INTERNALS.md's 11.1 describes the root, its
  lock, the move, and how the machine carries it (and now names
  `configKeys`, not the long-gone `validConfigs`); its SYSUAF and queue
  file passages point there. README.md, DEVIATIONS.md's SYSUAF entry,
  CLAUDE.md, and PLAN.md follow. RELEASE.md's mention of
  `~/.govax/govax-system.dsk` is the earlier release's, and stays.

- **2026-12-12** — Subtask 6, at the author's request after the phase
  was done: gopackages' `settings.DeleteProfile` calls a registered
  `DeleteHook` first (`delete_test.go` there; committed as "settings: a
  hook an application registers for a profile's delete", tagged v0.1.7,
  pushed with the author's leave); govax is on v0.1.7, and `main`
  registers `deleteProfileRoot`. Checked by hand with `HOME` a scratch
  directory: `scratch`'s root deleted with ROOTDELETED before
  gopackages' "Configuration scratch deleted"; `big`, with `vax.root`
  set, kept with ROOTKEPT.

- **2026-12-12** — The author's hands-on check of the new build (the
  checks at the end of this document): it all worked as described.

- **2026-12-12** — Subtask 7, at the author's request: gopackages'
  `settings.CopyProfile` and `config copy NAME [--force]`, with
  `OnCopyProfile` (`copy_test.go` there; the first draft of the test
  wrote a key with `Set`, which also makes it a session-wide override
  that `Exists` sees, so the test reads the profile's own `Items`);
  committed as "config: copy, a profile's settings from another, with a
  hook", tagged v0.1.8, pushed. govax is on v0.1.8, and `main`
  registers `copyProfileSettings`. Checked by hand with `HOME` a
  scratch directory: a default profile with a prompt, a quantum,
  `vax.root`, and `~/work.dsk` copied to `testing` with two NOTCOPIED
  (the root and the work volume) and the other two keys; a second copy
  refused without `--force` and done with it; a copy onto itself and of
  a missing profile refused with gopackages' messages.

- **2026-12-12** — Subtask 8, at the author's request: two keys that
  let a profile be a server. `vax.multiuser.port` (0 to 65535), when
  the command line has no `--multiuser`, starts a multiuser system
  listening there at `vax.multiuser.address`; `vax.multiuser.headless`
  true makes a multiuser system headless when the command line has no
  `--headless` (`--headless=false`, which gopackages' boolean options
  accept, overrides it). Choices the request left open: the keys apply
  only to `consoleCmd`'s run, and not with a command or a subcommand,
  `--script`, or a run limit, which ask for a single run; the headless
  key is ignored for port 0, so `--multiuser 0` reaches a server
  profile's system at its console, for maintenance with no listener;
  a refusal of a system the key made names it (`vax.multiuser.port is
  2222: --multiuser needs a terminal: ...`); a bad port in a profile
  edited by hand stops govax rather than being ignored. `config copy`
  copies the keys: two profiles on one port is a listener's error, not
  a shared system. Checked by hand with `HOME` a scratch directory: a
  `server` profile with both keys started headless with no options,
  logged its listener, and shut down on SIGTERM; `--headless=false`
  with standard input not a terminal was refused, naming the key; a
  DCL command on the command line ran single-user.

## Where things stand

The phase is done. Left for later, none of it needed now:

- ~~`govax config remove PROFILE` deletes a profile but not its root.~~
  *(Done in subtask 6: Decision 9.)*
- On Windows `hostlock` locks nothing, so Decision 5's checks (another
  session on the old files, two starts at once) are Unix's alone; and a
  file open in an older session can't be renamed there, which is
  ROOTNOTMOVED, the file left where it was.
- A move across file systems (a `vax.root` on another disk for the
  default profile) copies the container whole, so a sparse container
  takes its full size there.

## Hands-on checks by the author

*(Done by the author 2026-12-12: all worked as described.)*

1. With no govax running, start the new build once with the default
   profile (`govax`): ROOT, then a ROOTMOVED for each of your files in
   `~/.govax` (the container, its `.old`, `sysuaf.json`, `qman.json`,
   the host key and its `.pub`, the three histories); your volume,
   accounts, queues, and history are all there; `~/.govax` keeps only
   `govax.json` and `root.lock`.
2. Start it again: no ROOT, no ROOTMOVED.
3. With an older govax running on the old files, start the new one
   first (on a copy of `~/.govax` if you'd rather): ROOTBUSY, nothing
   made or moved.
4. `govax --profile scratch`: a new system in `~/.govax/scratch_root`;
   `govax config remove scratch` deletes the profile and the directory
   (ROOTDELETED); with that session still running, ROOTBUSY and
   nothing deleted.
5. `govax --multiuser 2222` once moved: the same host key fingerprint
   as before, so no SSH client warns.
6. Print a file on LPA0: with no queue key set: the queue directory is
   `$TMPDIR/govax-default-lpa0-queue`.

