# Phase 159 — the WHAT utility

**Status:** planned 2026-12-09. The survey (subtask 1) done 2026-12-09,
and reviewed the same day ("The review"): every recommendation taken.
The probe (subtask 2) done 2026-12-09 in two rounds ("The probe's
results"). govax's groundwork (subtask 3) done 2026-12-09. WHAT itself
(subtask 4) done 2026-12-09. On the system volume, with the multiuser
tests (subtask 5), done 2026-12-09. WHAT on VMS (subtask 6) done
2026-12-09: built there from govax's compiler's MACRO, as govax's
WHAT.EXE can't run on a VAX. Documents and close-out (subtask 7) done
2026-12-09; the phase is done. The author's hands-on checks ("Hands-on
checks by the author") all passed, 2026-12-09.

The author's request (2026-12-09): write a new utility, WHAT, in PL/I,
its sources in the `SYS$EXAMPLES` area. It is an installed image, with
the privileges to see every user's processes, and a `.CLD` file that
defines the command:

```text
$ WHAT [/BATCH] [/INTERACTIVE] [/ALL] [/BY_USER] [/BY_PID]
```

It shows what each user on the system is running. `/ALL`, the default,
shows every process but JOB_CONTROL; `/BATCH` and `/INTERACTIVE` show only
batch or interactive processes. The output is sorted by PID by default
(`/BY_PID`); `/BY_USER` sorts by username, then PID. When both sort
qualifiers are given, the last one wins. (The request's prose also says
`/PIDS` and `/USERS`; this plan takes them to mean `/BY_PID` and
`/BY_USER`, the names its command line gives.)

The request's sample:

```text
$ WHAT
WHAT on BabyGrand at  9-DEC-2028 10:36:45, showing 3 users
PID      Term   User           Executing          CPU Time      Duration
00000302 OPA0   SYSTEM         PLIG            00:00:00.03    0 01:23:53
00000303 TTA2   TOM            (DCL)           00:00:01.14    0 00:48:55
00000304 TTA3  *TOM            WHAT            00:00:02.01    0 00:19:01
00000310 BATCH  SMITH          FCALC           00:00:05.39    0 00:04:45
00000304 TTA3   SMITH          TYPE            00:00:09.41    0 02:24:01
```

- "BabyGrand" is the host's name.
- The count is of the distinct usernames shown.
- Each process's line has its PID; its terminal, or `BATCH` for a batch
  job; a `*` before the username of the process running WHAT; the
  image it is running, or `(DCL)` for none; its CPU time as
  `HH:MM:SS.ff` (hundredths); and how long since it was created or
  logged in, as `D HH:MM:SS`.
- A command govax does in Go (PLI, DIRECTORY, ...) shows the image VMS
  would be running for it, though there is none: JPI$_IMAGNAME is to
  give a "pseudo-image" name while a Go command runs.

A system manager who wants WHAT adds it at startup: the SET COMMAND for
WHAT.CLD, and the INSTALL of the image with its privileges. VMS has no
such command, but WHAT.EXE, built on govax, should run on the author's
simh VAX too, installed there with its CLD, and give output of the same
form (one login only there; a batch job stands in for a second user).

## Goal

1. **JPI$_IMAGNAME for a Go command.** While a command that VMS runs as
   an image is done by govax in Go, the process's JPI$_IMAGNAME names the
   image VMS would run (`...[SYSEXE]DIRECTORY.EXE`, `...PLIG.EXE`), and
   Ctrl/T, F$GETJPI, and SHOW PROCESS see it, as they would on VMS. A
   DCL command of DCL's own (SET DEFAULT, WRITE, ...) leaves it empty,
   as VMS's DCL does.
2. **`SYS$EXAMPLES`**, the system logical name VMS 7.1 defines as
   `SYS$SYSROOT:[SYSHLP.EXAMPLES]` (the author, 2026-12-09), which govax
   lacks.
3. **WHAT.PLI**, the program, commented for a reader new to PL/I and to
   VMS as TYPE.PLI and LEDGER are, using only interfaces VMS 7.1 has, so
   the same image runs on both. **WHAT.CLD**, its command definition.
   **BUILDWHAT.COM**, which builds it on govax.
4. **On the system volume**: the sources in `SYS$EXAMPLES`, the image in
   `SYS$SYSTEM`, and commented-out lines in the site's startup and login
   procedures that show a manager how to turn WHAT on.
5. **Checked on VMS**: WHAT.EXE installed with WORLD on the simh VAX,
   its output's form and each column's source held to what VMS gives.

## Starting point

- **$GETJPI** (`internal/corevms/getjpi.go`) has every item WHAT needs:
  JPI$_PID, USERNAME (12 bytes, blank-padded), TERMINAL, IMAGNAME,
  CPUTIM (10 ms units), LOGINTIM, MODE, JOBTYPE, MASTER_PID, OWNER. A
  wildcard scan (PIDADR = -1) walks the process table in index order and
  answers SS$_NOPRIV for a process the caller may not see, going on past
  it at the next call, as VMS 7.1 did (priv94's cases 190–192); it ends
  with SS$_NOMOREPROC. Seeing another UIC group's processes needs WORLD
  (`mayAffect`), which an installed image's privileges give.
- **JPI$_IMAGNAME** is the main image's physical file specification,
  set by the activator (`Environment.StartImage`) and cleared at rundown
  (`process.go`); empty between images. A Go command sets nothing, so
  today a user compiling with PLI shows as at DCL.
- **Ctrl/T** (`corevms/ctrlt.go`) already shows IMAGNAME's file name in
  nine columns, `(DCL)` for none: WHAT's convention.
- **Which commands are images.** `dclshell`'s `dclOwnCommands`
  (`dclinput.go`) lists the commands VMS's DCL does itself, held to
  dcl50's probe; "every other command counts as an image", and
  `endUtility` already does an image's exit for one (user-mode logical
  names deleted). `imagesOfTheirOwn` (RUN, DEBUG) run a real image. That
  is exactly the line Goal 1 needs.
- **Installed images** (`corevms/knownfiles.go`, Phase 94): INSTALL
  ADD/PRIVILEGED gives an image IMAGPRIV and CURPRIV = PROCPRIV |
  IMAGPRIV while it runs; INSTALL needs CMKRNL; the list is in memory,
  so it is redone at each start (from SYSTARTUP_VMS.COM), as on VMS.
- **SET COMMAND** (`dclshell/setcommand.go`, Phase 142) adds a CLD's
  verbs to *the process's* table. `/TABLE` and `/OUTPUT`, which edit
  DCLTABLES on VMS, are refused: a command for every process is a
  CONSOLE.DCL verb. CLDs have DISALLOW, PLACEMENT, BATCH, and the rest
  (`internal/dcl/cld.go`, `disallow.go`).
- **The CLI$ routines** give an image the parse (CLI$PRESENT,
  CLI$GET_VALUE), and `$LINE`, the whole command as DCL keeps it
  (`internal/dcl/query.go`), as VMS 7.1 does (Phase 142's I03, I04).
- **PL/I's definitions** (`internal/pli/sysdef`): `$JPIDEF`, `$SYIDEF`,
  `$SSDEF`, `$LIBDEF` as %REPLACE modules, and ENTRY modules for
  SYS$GETJPIW, SYS$GETSYI, SYS$ASCTIM, SYS$GETTIM, LIB$GETJPI,
  LIB$GETSYI, LIB$SUB_TIMES, CLI$PRESENT, CLI$GET_VALUE.
  LIB$GET_HOSTNAME (Phase 158, from VSI's manual) has no ENTRY module,
  so WHAT.PLI declares it itself, as DCLSHR.INC declares
  STR$MATCH_WILD.
- **The node and host names.** SYI$_NODENAME is `GOVAX` (`getsyi.go`'s
  `nominalNodeName`); there is no configuration key for it.
  LIB$GET_HOSTNAME answers LIB$_NOHOSNAM, as VMS 7.1 did with no TCP/IP
  (Phase 158, V.15). Nothing in govax gives a program the host's name.
- **The pattern to follow**: `internal/dclshr` (Phase 154): PL/I sources
  in `src/`, a `build` package that compiles, assembles, and links in
  memory with fixed times, `mk...` for `go generate`, committed images
  with a `TestCommittedImage` check, a build procedure run on govax in a
  test, and `internal/sysvol` entries for the images and the examples
  directory.
- **Running govax's PL/I images on VMS**: `testdata/pli137` ran PCALC on
  the simh VAX with PLIGRTL assembled there and named by a logical name
  (VMS's LINK has to be told where PLIGRTL is; govax's finds it).

## Survey (subtask 1, 2026-12-09)

### S.1 What was read

- govax's code: `corevms`'s `getjpi.go`, `knownfiles.go`, `ctrlt.go`,
  `showusers.go`, `process.go`, `getsyi.go`; `dclshell`'s
  `dcldispatch.go`, `dclinput.go`, `setcommand.go`, `offload.go`;
  `librtl`'s `nodename.go`; `dcl`'s `query.go` and CLD support;
  `pli/sysdef`; `sysvol`'s `files.go`; `bootdata`'s `startup.com` and
  the CLI examples (LEDGER).
- Phase 154's doc (the native program's pattern), Phase 144's survey and
  `testdata/usr144` (VMS 7.1's $GETJPI answers for every process on the
  simh VAX), `testdata/mu151`, and `testdata/pli137`'s README.

### S.2 What was found

- **VMS's process list is long.** VMS 7.1's table (usr144's log) holds
  SWAPPER, CONFIGURE, IPCACP, ERRFMT, OPCOM, AUDIT_SERVER, JOB_CONTROL,
  QUEUE_MANAGER, SECURITY_SERVER, DNS$ADVER, LES$ACP_V30, REMACP,
  NET$ACP, ... before the console's process. Every one of them is MODE
  OTHER (JOBTYPE 0, detached); the console's is INTERACTIVE. On govax,
  JOB_CONTROL (the job controller's process) is MODE OTHER too
  (`jobClass`). So "every process but JOB_CONTROL" on govax and "every
  process of a user's job" on VMS are the same rule: leave out MODE
  OTHER (D.4).
- **A subprocess has no terminal** in JPI$_TERMINAL, even one spawned
  on its owner's terminal (VMS 7.1, mu151's T09, usr144's S03;
  `jpiTerminal`). Its MODE is its job's. A batch job's TERMINAL is
  empty.
- **IMAGNAME is a full specification** (`DUA1:[000000]LNM91.EXE;1`, or
  a host file's path for an image run from the host). WHAT shows its
  file name, as Ctrl/T's `statusImage` does: the text after the last
  `]`, `>`, `:`, or `/`, up to the first `.` or `;`, uppercased.
  `$FILESCAN` would do for a VMS specification but not for a host path,
  so WHAT takes the name apart itself, as Ctrl/T does.
- **Times.** CPUTIM is in 10 ms units, so `HH:MM:SS.ff` is arithmetic.
  LIB$SUB_TIMES of LOGINTIM from `$GETTIM` gives a delta time, which
  `$ASCTIM` writes as `dddd hh:mm:ss.cc`: WHAT drops the leading blanks
  and the `.cc` to get `D HH:MM:SS`. `$ASCTIM` of `$GETTIM` with its
  length cut to 20 gives the heading's ` 9-DEC-2026 10:36:45`; its
  leading blank for a day below 10 is the sample's double space after
  "at".
- **The sample's layout**, measured from its columns: PID 8 and a blank;
  the terminal in 6 (its colon dropped); a 1-column mark (`*` or blank);
  the username in 15; the image's name in 16; the CPU time right-aligned
  in 11; the duration right-aligned in 14. The heading line's words sit
  on the same columns ("CPU Time" and "Duration" right-aligned over
  theirs). The sample's last line repeats PID 00000304 and its fifth
  line has trailing blanks: taken as slips in the sample, not rules.
- **"Last one wins" can't come from CLI$PRESENT**, which says whether a
  qualifier is there, not where. VMS's CLD has no clause that orders two
  different qualifiers (DISALLOW forbids the pair). `$LINE`, which govax
  and VMS 7.1 both give an image, is the command as DCL kept it,
  uppercased: WHAT can look in it for the later of `/BY_U...` and
  `/BY_P...` (Question 3).
- **SET COMMAND in SYSTARTUP_VMS.COM wouldn't reach the users.** It
  adds the verb to the startup process's table only, on govax and on
  VMS alike (on VMS a site adds a verb for everyone by
  `SET COMMAND/TABLES=SYS$LIBRARY:DCLTABLES/OUTPUT=...` and reinstalling
  DCLTABLES, which govax refuses). The INSTALL belongs in
  SYSTARTUP_VMS.COM; the SET COMMAND belongs in SYLOGIN.COM, which every
  login and batch job runs (Question 5).
- **An installed privileged image and its shareable images.** On VMS,
  the activator of an image installed with privileges uses only
  executive-mode logical names to find its shareable images, and each
  of those must itself be installed, or the activation fails
  (SS$_PRIVINSTALL's text, "shareable images must be installed to run
  privileged image", `SS$_PRIVINSTALL`, in govax's message tables).
  WHAT.EXE calls
  PLIGRTL.EXE, so on the simh VAX PLIGRTL must be installed and its
  logical name defined /EXECUTIVE_MODE. govax's activator checks
  neither today (Question 7).
- **Without WORLD** (WHAT run but not installed) the scan answers
  SS$_NOPRIV for each process outside the user's group (and the group's,
  without GROUP). WHAT skips those and goes on, so an uninstalled WHAT
  shows what its user may see (Question 8).
- **A Go command's pseudo-image name** can be set where the dispatcher
  already knows a command is "an image" (`dispatchParsed`'s `!dclOwn`
  branch, beside `endUtility`), and cleared when the command ends, Ctrl/Y
  included. VMS names most images for their verbs (a CLD verb with no
  IMAGE clause runs `SYS$SYSTEM:verb.EXE`; Phase 142's I06), so the verb
  is the default name and a table holds the exceptions VMS has (the
  request's PLI as `PLIG`; others to be probed: MACRO, LIBRARY, HELP,
  SHOW, SET, PRINT and SUBMIT, ANALYZE, EDIT, ...). A command run while a
  real image runs (none in govax: a Go command never runs under an
  image) needs no rule.
- **Data races.** A process reads another's `Process.ImageName` during
  `$GETJPI`; the other sets it from its DCL goroutine. Both run only when
  their process holds the CPU (offloaded work never touches the process:
  `offload.go`), so the set and the read are on the scheduler's side of
  one CPU. Subtask 3 checks it under `-race` with two sessions.
- **The host's name.** The sample's "BabyGrand" is mixed case and longer
  than an SCSNODE name's six characters, so it is the host's name, which
  no govax interface gives a program today (Question 2).

## Proposed decisions

To be confirmed or changed at the review.

**D.1 The package.** `internal/what`, laid out as `internal/dclshr`:
`src/what.pli` and `src/what.cld`, `buildwhat.com`, `what.opt` (if LINK
needs one), the committed `what.exe`, `build/` and `mkwhat/` for
`go generate ./internal/what`, and a `TestCommittedImage` check. GSMATCH
is no concern (WHAT is a main image).

**D.2 Interfaces VMS 7.1 has, and nothing of govax's own** (Goal 3): the
CLI$ routines, SYS$GETJPIW, LIB$GETJPI, SYS$GETSYI, SYS$GETTIM,
SYS$ASCTIM, LIB$SUB_TIMES, LIB$GET_HOSTNAME, SYS$PUTMSG; PL/I's PUT for
output. No HFSRTL and no DCLSHR, so WHAT.EXE needs only PLIGRTL (and
LIBRTL) on the simh VAX.

**D.3 The scan.** WHAT walks `$GETJPIW` from PID -1 to SS$_NOMOREPROC,
asking each process for PID, USERNAME, TERMINAL, IMAGNAME, CPUTIM,
LOGINTIM, MODE, and MASTER_PID in one item list; SS$_NOPRIV and
SS$_SUSPENDED skip the process, SS$_NONEXPR (gone meanwhile) skips it.
It keeps the lines in a table (a `BASED` array, doubled and copied when
full, so no process table's size is built in; govax's holds 255, and
govax's $GETSYI has no SYI$_MAXPROCESSCNT to ask), sorts them, and
prints them.

**D.4 Which processes.** `/ALL` (the default) shows every process whose
MODE is INTERACTIVE or BATCH (NETWORK too, on VMS): every process of a
user's job, subprocesses included. That leaves out JOB_CONTROL on govax
and the system's detached processes on VMS (S.2). `/INTERACTIVE` shows
MODE INTERACTIVE, `/BATCH` MODE BATCH; both together show both, which
is `/ALL`. `/ALL` with either is a CLD DISALLOW: DCL's
`%CLI-W-CONFLICT`, before WHAT runs (Question 4).

**D.5 The columns** are the sample's (S.2's widths):

- **Term**: JPI$_TERMINAL without its colon; for a subprocess, its
  master's (a second `$GETJPIW` by MASTER_PID), so a user's subprocess
  sits on the user's terminal; `BATCH` for MODE BATCH; blank for none
  (Question 6). Cut to 6.
- **Mark**: `*` when the PID is WHAT's own (JPI$_PID of the caller).
- **User**: USERNAME, trailing blanks dropped.
- **Executing**: IMAGNAME's file name (S.2), cut to 15; `(DCL)` when
  IMAGNAME is empty.
- **CPU Time**: `HH:MM:SS.ff`, the hours widening past 99.
- **Duration**: now − LOGINTIM, `D HH:MM:SS`.

The heading is `WHAT on <host> at <dd-MMM-yyyy hh:mm:ss>, showing <n>
users` ("1 user" for one), then the column headings; `<n>` counts the
distinct usernames of the lines shown. With no lines, the heading and
`No processes selected` (unconfirmed wording; govax's own).

**D.6 Sorting.** `/BY_PID` (the default) sorts by PID; `/BY_USER` by
username, then PID. When both are present, WHAT looks in `$LINE` for
the later one (Question 3). The sort is a simple insertion sort in PL/I,
commented.

**D.7 The pseudo-image name** (Goal 1). In `dispatchParsed`, a command
that is not DCL's own and not one of `imagesOfTheirOwn` sets
`Process.ImageName` before its handler runs, and clears it when the
handler returns, by error, Ctrl/Y, or unwinding. The name is the one
`SYS$SYSTEM:<image>.EXE` would have on the system volume, as the
activator writes a real image's (`_DUA0:[SYSTEM.][SYSEXE]DIRECTORY.EXE`),
without a version, since there is no file (unconfirmed: govax's own);
with no system volume, `SYS$SYSTEM:<image>.EXE`. `<image>` is the verb's
name unless a table in `dclshell` (keyed by the grammar's syntax name,
as `dclOwnCommands` is) gives VMS's, from the probe (subtask 2). A
command that runs a real image (TYPE.EXE) is untouched: the activator
sets the name and rundown clears it. The known file list is not
consulted (a Go command has no privileges of its own).

**D.8 SYS$EXAMPLES.** STARTUP.COM defines
`SYS$EXAMPLES SYS$SYSROOT:[SYSHLP.EXAMPLES]`, /SYSTEM/EXECUTIVE_MODE, as
VMS 7.1 does. The existing examples' READMEs keep naming their
directories as `SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]` and so on: a
subdirectory can't be reached through a logical name that isn't a
rooted one.

**D.9 The files.**

- In `SYS$EXAMPLES` itself (Question 1): `WHAT.PLI`, `WHAT.CLD`,
  `BUILDWHAT.COM`, and `WHAT.TXT` (what WHAT is and how to turn it on;
  "README.TXT" would claim the whole directory).
- `SYS$SYSTEM:WHAT.EXE`, a supplied file like TYPE.EXE (rewritten when
  missing at start), but neither in CONSOLE.DCL nor installed: WHAT is
  off until the manager turns it on.
- `BUILDWHAT.COM` compiles and links WHAT in the current directory; with
  `INSTALL` as P1 it copies WHAT.EXE to SYS$SYSTEM, as BUILDPCALC does.

**D.10 Turning WHAT on.** SYSTARTUP_VMS.COM gains, commented out:

```text
$! $ INSTALL ADD SYS$SYSTEM:WHAT.EXE /PRIVILEGED=(WORLD)
```

and SYLOGIN.COM (written once, never replaced, so only a new volume's
gets it) gains, commented out:

```text
$! $ SET COMMAND SYS$EXAMPLES:WHAT
```

WHAT.CLD's IMAGE is `SYS$SYSTEM:WHAT`. USERS-GUIDE.md and WHAT.TXT show
both lines, and the simh VAX's equivalents (Question 5).

**D.11 Messages.** WHAT's own failures (a `$GETJPIW` status other than
those D.3 skips) are signalled with `$PUTMSG` in facility `WHAT`
unregistered, i.e. the system's message and status, then exit with it:
no message file of its own (unconfirmed: a site utility on VMS would
have one; WHAT's failures are VMS's conditions).

**D.12 Tests.**

- `internal/what`: the committed image; BUILDWHAT.COM run on govax and
  its image compared with the committed one.
- `multitest`: users at two terminals, a subprocess, and a batch job;
  WHAT run under each qualifier, installed and not; its lines checked
  with the times masked (CPU and duration as patterns, the clock fixed
  where the harness allows). The `*`, the user count, the order, and
  `(DCL)` against a Go command's pseudo-image (a PLI compile held at a
  baton, or a command paused at `/CONFIRM`).
- `corevms`/`dclshell`: IMAGNAME during a Go command (F$GETJPI from a
  second process, Ctrl/T's line), empty after it, empty for DCL's own
  commands, cleared after Ctrl/Y.

**D.13 Fidelity.** Two simh rounds (scripted with `ttprobe.py`, as the
memory's practice is): subtask 2 asks VMS what image each command govax
does in Go runs, and how an installed privileged image finds PLIGRTL;
subtask 6 runs WHAT.EXE there.

## Questions for the review

1. **Where the sources go.** In `SYS$EXAMPLES` itself (`WHAT.PLI`,
   `WHAT.CLD`, `BUILDWHAT.COM`, `WHAT.TXT`), as VMS's own examples sit
   there, so `SET COMMAND SYS$EXAMPLES:WHAT` works; or a subdirectory,
   `[SYSHLP.EXAMPLES.WHAT]` with a README.TXT, as PCALC, CLI, and DCLSHR
   are?
   **Recommendation:** `SYS$EXAMPLES` itself: the request names it, and
   the CLD is then reachable by a logical name in SYLOGIN.COM.
2. **The host name in the heading.** VMS gives a program the host's
   name only through TCP/IP (LIB$GET_HOSTNAME), which govax answers as
   VMS with no TCP/IP does (Phase 158). The options:
   - (a) LIB$GET_HOSTNAME gives the host's name, its first label
     (`BabyGrand`), as a VMS with TCP/IP would; WHAT falls back to
     SYI$_NODENAME on LIB$_NOHOSNAM, which is what the simh VAX gives.
     Phase 158's V.15 choice changes for flags 0 and 1.
   - (b) SYI$_NODENAME only: `GOVAX` here, the simh VAX's node there.
   - (c) a configuration key for the SCSNODE name, which (b) then shows.

   **Recommendation:** (a): govax's host does have TCP/IP, and WHAT
   still runs on a VMS without it. (c) is worth doing someday on its own.
3. **"The last one wins."** CLI$PRESENT can't tell order (S.2). The
   options: (a) WHAT finds the later of `/BY_U` and `/BY_P` in `$LINE`
   (each abbreviated to at least `BY_U`/`BY_P`, the negations `/NOBY_...`
   counted as absent); (b) DISALLOW the pair, a CONFLICT error; (c) one
   qualifier, `/SORT=BY_USER|BY_PID` (or `/SORT=USER|PID`), where DCL's
   own last-value rule applies.
   **Recommendation:** (a), as asked; it works on VMS too, and WHAT has no
   parameter or value that could hide a slash in `$LINE`. (c) is cleaner
   if the author doesn't mind the different syntax.
4. **`/ALL` with a filter.** `/BATCH /INTERACTIVE` together is the union
   (= `/ALL`). Should `/ALL /BATCH` be a DCL CONFLICT (D.4), or the
   filter win, or `/ALL` win?
   **Recommendation:** CONFLICT, by DISALLOW in WHAT.CLD: the command
   says two things, and DCL says so before WHAT runs.
5. **Where SET COMMAND goes.** The request puts it in SYSTARTUP; there it
   would add WHAT only to the startup process (S.2). The options: (a) the
   INSTALL in SYSTARTUP_VMS.COM and the SET COMMAND in SYLOGIN.COM
   (both commented out, D.10), on govax and VMS alike; (b) a CONSOLE.DCL
   verb with `/image=SYS$SYSTEM:WHAT.EXE`: since WHAT.EXE is a supplied
   file, WHAT would then always work, seeing only the user's group
   until installed; (c) support `SET COMMAND/TABLES/OUTPUT` for a
   system table.
   **Recommendation:** (a).
6. **A subprocess's and a detached process's terminal.** VMS gives a
   subprocess none. Should WHAT show its master's terminal (D.5), or
   blank, or something like `SUB`? A detached process of a user's (from
   `RUN/DETACHED`, MODE OTHER) isn't shown by D.4 at all; should `/ALL`
   show it (as `DET`) when its UIC is a user's?
   **Recommendation:** the master's terminal; detached processes stay
   out, as JOB_CONTROL does.
7. **Privileged images and uninstalled shareable images.** VMS refuses
   to activate an image installed with privileges whose shareable images
   aren't installed (SS$_PRIVINSTALL), and finds them by executive-mode
   logical names only. govax checks neither. Should this phase add both
   checks (VMS's rule, the memory's "match VMS by default"), with
   PLIGRTL, LIBRTL, and the other built-in images counted as installed,
   or log it in DEVIATIONS.md for a later phase?
   **Recommendation:** add them in subtask 3, after the probe (subtask 2)
   confirms the message and which images count, since WHAT is the first
   supplied image meant to be installed with privileges; built-in images
   count as installed, being the system's own.
8. **WHAT without its privilege.** An uninstalled WHAT sees only its
   group (S.2). Skip the others silently (D.3), or end with a line such
   as `(n processes not shown: no privilege)`?
   **Recommendation:** silently. VMS has no precedent (its SHOW is
   installed with WORLD), so this is govax's own choice either way; a
   line is cheap if the author prefers it.
9. **HELP WHAT.** A help topic in HELPLIB would describe a command most
   systems don't have. The options: no help (WHAT.TXT and
   USERS-GUIDE.md); or `WHAT.HLP` in SYS$EXAMPLES, which a manager
   adds with `LIBRARY/HELP/INSERT SYS$HELP:HELPLIB SYS$EXAMPLES:WHAT`
   when turning WHAT on.
   **Recommendation:** WHAT.HLP in SYS$EXAMPLES, its insertion shown with
   D.10's lines.
10. **Which pseudo-image names.** The request's PLIG for PLI implies
    VMS's names, not the verbs'. D.7 takes the verb's name by default and
    VMS's where the probe shows it differs, for every command govax does
    in Go (govax's own machine commands — EXAMINE, DEPOSIT, ASM, ... —
    by verb, unconfirmed, as VMS has none). Agreed? And should the
    specification carry a version (`;1`) to look like a real one?
    **Recommendation:** yes to the table; no version.

## The review (2026-12-09)

The author: "Take your recommendations on all ten."

1. The sources go in `SYS$EXAMPLES` itself: WHAT.PLI, WHAT.CLD,
   BUILDWHAT.COM, WHAT.TXT, WHAT.HLP.
2. LIB$GET_HOSTNAME gives the host's name (its first label); WHAT falls
   back to SYI$_NODENAME on LIB$_NOHOSNAM.
3. The later of `/BY_USER` and `/BY_PID` is found in `$LINE`.
4. `/ALL` with `/BATCH` or `/INTERACTIVE` is a DISALLOW in WHAT.CLD.
5. The INSTALL in SYSTARTUP_VMS.COM, the SET COMMAND in SYLOGIN.COM,
   both commented out.
6. A subprocess shows its master's terminal; detached processes stay out.
7. govax gets VMS's privileged-image activation rules in subtask 3, after
   the probe; the built-in images count as installed.
8. Processes WHAT may not see are skipped silently.
9. WHAT.HLP in SYS$EXAMPLES, its insertion shown with D.10's lines.
10. The pseudo-image name table, by verb unless VMS differs; no version.

## The probe's results

### Round 1 (2026-12-09, VMS V7.1 on the simh VAX; `testdata/what159/vax/`)

**V.1 The image each command runs** (part A, `w159w-vax.txt`). By
govax's syntax names; † marks an image that VMS gave a version (`;1`),
the rest having none (V.2):

| Image | Commands |
| ----- | -------- |
| `CREATE` † | CREATE, CREATE/DIRECTORY |
| `CREATEFDL` † | CREATE/FDL |
| `CONVERT` † | CONVERT |
| `DIRECTORY` | DIRECTORY |
| `DUMP` † | DUMP |
| `TYPE` | TYPE |
| `SEARCH` | SEARCH |
| `DIFF` † | DIFFERENCES |
| `COPY` | COPY, APPEND |
| `RENAME` | RENAME |
| `DELETE` | DELETE, PURGE |
| `BACKUP` † | BACKUP |
| `SUMSLP` † | EDIT/SUM |
| `EDT`, `TPU` | EDIT/EDT, EDIT/TPU |
| `MACRO32` † | MACRO |
| `LINK` | LINK |
| `ANALYZOBJ` † | ANALYZE/OBJECT, ANALYZE/IMAGE |
| `ANALYZRMS` † | ANALYZE/RMS_FILE |
| `LIBRARIAN` † | LIBRARY |
| `VMSHELP` | HELP |
| `CDU` | SET COMMAND |
| `INSTALL` | INSTALL ADD, LIST, REMOVE |
| `VMOUNT` † | MOUNT |
| `DISMOUNT` † | DISMOUNT |
| `INIT` † | INITIALIZE |
| `SHOW` | SHOW DEVICE, LOGICAL, MEMORY, SYSTEM, PROCESS, USERS, BROADCAST, TERMINAL, WORKING_SET |
| `SETSHOSECUR` | SHOW SECURITY, SHOW ACL, SET SECURITY, SET ACL |
| `SET` | SET LOGINS, WORKING_SET, PROTECTION (a file's), FILE, DIRECTORY, PROCESS, TERMINAL, BROADCAST |
| `QUEMAN` | INITIALIZE/QUEUE, SET QUEUE, STOP/QUEUE, START/QUEUE, SHOW QUEUE (and /CHARACTERISTICS, /MANAGERS), SHOW ENTRY, DEFINE/CHARACTERISTIC, DELETE/CHARACTERISTIC, DELETE/QUEUE, SYNCHRONIZE |
| `SUBMIT` | SUBMIT, PRINT |
| `REPLY` | REPLY |
| `REQUEST` | REQUEST |

No image (DCL's own): ASSIGN, DEASSIGN, SHOW TRANSLATION, DEFAULT,
TIME, SYMBOL, PROTECTION, SET CONTROL, SET DEFAULT, SET PROTECTION
/DEFAULT, WAIT, STOP, RECALL, CREATE/NAME_TABLE, ALLOCATE, DEALLOCATE.
Not asked: FORTRAN and PLI (not installed there: DCL-W-IVVERB; the
request's PLIG stands for PLI, and FORTRAN keeps its verb, unconfirmed);
SHOW VERSION (govax's own: DCL-W-IVKEYW); SET ENTRY and DELETE/ENTRY
(the probe's slip, asked again in round 2).

**V.2 The form of JPI$_IMAGNAME.**
`SIMVAX$DUA0:[SYS0.SYSCOMMON.][SYSEXE]SHOW.EXE`: the device as `node$device`, with no underscore; the
system root as a rooted directory and then the directory; and no
version for an image on the known file list (SHOW, SET, DIRECTORY, COPY,
... are installed on VMS), `;1` for one that isn't (CREATE, CONVERT,
MACRO32, ...; and W159J, a user's image). govax's activator writes the
version always (`StartImage`): a known image's name without it is
subtask 3's (D.7 as amended).

**V.3 govax's line between DCL's own commands and images**
(`dclOwnCommands`) differs from 7.1's in six commands:

- REQUEST and SYNCHRONIZE are images on VMS (REQUEST, QUEMAN); govax has
  them as DCL's own (SYNCHRONIZE since Phase 98, unprobed).
- CREATE/NAME_TABLE, ALLOCATE, DEALLOCATE, and RECALL are DCL's own on
  VMS; govax counts them as images.
- SET PROTECTION is SET.EXE for a file and DCL's own with /DEFAULT; govax
  has one syntax, all DCL's own.

The line also decides what a procedure does with the data lines after a
command (`dclinput.go`), so subtask 3 moves all six to VMS's side, with
a test of each. *(Subtask 3's oracle of part A found a seventh: SHOW
VERSION, which VMS's DCL does itself and govax had counted an image.)*

**V.4 Commands fast enough to miss.** W159W missed some of the three
runs (MOUNT's, BACKUP's, START/QUEUE's, SYNCHRONIZE's later ones, a
command failing at once), never all three of an image command's.

**V.5 The processes' items** (part C's W159J, `what159.raw`; no batch
job, V.7). Every one of VMS's own processes is MODE 0 (OTHER), JOBTYPE
0; SWAPPER has an empty USERNAME and a LOGINTIM of 0 (17-NOV-1858). The
console's process is MODE 3, TERMINAL `OPA0:`. A subprocess at DCL has
TERMINAL "", MODE 3 (its job's), its owner and master the login, and
LOGINTIM its creation, IMAGNAME "". The running image's IMAGNAME is
`SIMVAX$DUA0:[W159]W159J.EXE;1`. LIB$GET_HOSTNAME is LIB$_NOHOSNAM
(%X00158474), as Phase 158's V.15; SYI$_NODENAME is SIMVAX. D.4's rule
(leave out MODE OTHER) holds: WHAT there would show the login and its
subprocess.

**V.6 INSTALL refuses a traceback image /PRIVILEGED.** `%INSTALL-E-FAIL,
failed to CREATE entry for DISK$OPENVMS071:<W159>W159P.EXE`,
`-INSTALL-E-IMGTRACED, /TRACEBACK image cannot be a privileged,
execute_only, or resident image`. govax's INSTALL has no such check
(subtask 3), and WHAT.EXE must be linked /NOTRACEBACK (D.1, as
amended), as must anything installed with privileges. Every part B
case therefore ran W159P uninstalled; Question 7 waits for round 2.

**V.7 SET SECURITY takes one file on 7.1** (`*.EXE,W159B.COM` was
DCL-W-NOLIST), as govax's grammar already has it. That left W159B.COM
unreadable, and TESTER's batch job failed at login (an audit alarm, RMS-
E-PRV), so part C had no batch job: round 2.

### What round 1 changes

- **D.1**: BUILDWHAT.COM and the `build` package link WHAT /NOTRACEBACK
  (V.6).
- **D.7**: the table is V.1's. The specification is the system device,
  `[SYSTEM.][SYSEXE]` (govax's root and directory, as V.2's form), the
  image's name and `.EXE`, and `;1` only for the images VMS gave a
  version (†), as an uninstalled image's is. Subtask 3 also drops the
  version from a real known image's IMAGNAME (V.2) and moves V.3's six
  commands.
- **Subtask 3** gains INSTALL's IMGTRACED (V.6): ADD /PRIVILEGED,
  /EXECUTE_ONLY, or /RESIDENT of an image linked with traceback is
  refused with VMS's two messages.

### Round 2 (2026-12-09, `testdata/what159/vax/what159b.raw`)

**V.8 The queue entry commands** SET ENTRY, SHOW ENTRY, and DELETE/ENTRY
run QUEMAN, as SYNCHRONIZE does again (V.1's QUEMAN row gains them).

**V.9 An image installed with privileges, and its shareable image.**
W159P linked /NOTRACEBACK, the process without GROUP and WORLD:

| Case | W159P | W159S | W159S named by | Result |
| ---- | ----- | ----- | -------------- | ------ |
| B01 | not installed | not installed | supervisor-mode name | runs, seen=11 refused=8 |
| B02 | /PRIVILEGED=WORLD | not installed | supervisor-mode name | ACTIMAGE, IMAGEFNF |
| B03 | /PRIVILEGED=WORLD | not installed | executive-mode name | ACTIMAGE, IMGNAME, PRIVINSTALL |
| B04 | /PRIVILEGED=WORLD | /OPEN/SHARED | executive-mode name | runs, IMAGPRIV WORLD, seen=19 refused=0 |
| B05 | /PRIVILEGED=WORLD | /OPEN/SHARED | supervisor-mode name | ACTIMAGE, IMAGEFNF |
| B06 | /PRIVILEGED=WORLD | /OPEN/SHARED | names of both modes | runs, as B04 |
| B08 | /PRIVILEGED=WORLD | /OPEN/SHARED | no name | ACTIMAGE, IMAGEFNF |
| B07 | /OPEN (no privileges) | not installed | executive-mode name | runs, as B01 |

The messages, with `$STATUS`:

```text
%DCL-W-ACTIMAGE, error activating image W159S
-CLI-E-IMAGEFNF, image file not found SIMVAX$DUA0:[SYS0.SYSCOMMON.][SYSLIB]W159S.EXE;
$STATUS == "%X100388B2"

%DCL-W-ACTIMAGE, error activating image W159S
-CLI-E-IMGNAME, image file SIMVAX$DUA0:[W159]W159S.EXE;1
-SYSTEM-F-PRIVINSTALL, shareable images must be installed to run privileged image
$STATUS == "%X10002054"
```

So for an image installed with privileges, the activator looks for each
shareable image by executive-mode (or kernel-mode) logical names only,
falling back to `SYS$SHARE:name.EXE` (IMAGEFNF names that file when
neither has it), and refuses one it finds that isn't on the known file
list. B07 shows that the rule is the privileges', not the installation's.

**V.10 The batch job** (part C). TESTER's job's process (`BATCH_2`) is
MODE 2, JOBTYPE 2, TERMINAL "", its IMAGNAME W159H's, and its LOGINTIM
when the job started. Its subprocess (`TESTER_1`) is MODE 2 too, with the
job's process as master and owner. D.5's Term column is then `BATCH` for
both, which is what the request's sample shows for a batch job.

**V.11 Nothing else changed** from round 1's part C (V.5), but the PIDs
and times.

### What round 2 changes

- **Question 7's rule** (subtask 3), as V.9 says: for a main image with
  privileges from the known file list, shareable images are found by
  executive- and kernel-mode logical names only, then SYS$SHARE, and
  each must be a known file, else PRIVINSTALL with VMS's three lines.
  govax's emulated images (LIBRTL, MTHRTL, PLIGRTL when built in, ...;
  `internal/builtinimage`) count as known, as the review said. (PLAN.md's
  "Candidate phases" has the alternative the author raised on
  2026-12-09: the RTLs as real images in SYS$SHARE, installed by
  STARTUP.COM, which would end this exception without changing WHAT.) The
  supplied shareable images that are files in SYS$SHARE (PLIGRTL.EXE,
  FTNRTL.EXE, DCLSHR.EXE, ...) are installed by STARTUP.COM
  (`INSTALL ADD ... /OPEN/SHARED/HEADER_RESIDENT`), as VMS's startup
  installs its own, so an installed WHAT finds PLIGRTL; a site's own
  shareable image must be installed by the site, as on VMS.
- **D.10**: the lines that turn WHAT on, on the simh VAX, also install
  govax's PLIGRTL.EXE (WHAT.TXT says how) and define its logical name
  /SYSTEM/EXECUTIVE_MODE.

## Subtasks

1. **Survey** (this doc's S.1, S.2, decisions, and questions). (done
   2026-12-09)
2. **The VMS probe round** (`testdata/what159`, simh, ttprobe.py): the
   image each command govax does in Go runs on VMS 7.1 (Ctrl/T while each
   waits at a prompt or `/CONFIRM`, and F$GETJPI IMAGNAME from a batch
   job watching the login), for D.7's table; an image installed
   /PRIVILEGED=WORLD linked to an uninstalled shareable image, then an
   installed one, and by a user-mode logical name, then an executive-mode
   one (Question 7); LIB$GET_HOSTNAME there; JPI$_TERMINAL and LOGINTIM
   of the batch job and a subprocess. A README and an oracle test as
   usual. (done 2026-12-09: two rounds; the oracle tests come with the
   behavior they hold to the logs, in subtask 3)
3. **govax's groundwork.** `SYS$EXAMPLES` (D.8); the pseudo-image name
   (D.7) with V.1's table and tests (F$GETJPI from another process,
   Ctrl/T, SHOW PROCESS, Ctrl/Y), the `-race` check of S.2; a known
   image's IMAGNAME without its version (V.2); V.3's six commands moved
   to VMS's side of `dclOwnCommands`; LIB$GET_HOSTNAME per Question 2;
   INSTALL's IMGTRACED (V.6); the privileged-image activation rules
   (V.9) and STARTUP.COM's installs of the supplied shareable images.
   The oracles: part A's log against the table and `dclOwnCommands`,
   part B's cases replayed on govax, part C's items against W159J run on
   govax. (done 2026-12-09)
4. **WHAT itself**: `internal/what` (D.1), WHAT.PLI (D.2–D.6),
   WHAT.CLD, BUILDWHAT.COM, WHAT.HLP, `go generate`, the committed image,
   and `internal/what`'s tests. Any compiler or RTL bug found is fixed
   here. (done 2026-12-09)
5. **On the system volume, and the multiuser tests**: the `sysvol`
   entries (D.9), the startup and login procedures' lines (D.10),
   WHAT.TXT, and D.12's multitest cases. (done 2026-12-09)
6. **WHAT on VMS**: WHAT.EXE and PLIGRTL.EXE copied to the simh VAX
   (built there from `.MAR` if a copied image won't do, as pli137 did),
   installed, SET COMMAND, and run with the login and a batch job, each
   qualifier; the log kept in `testdata/what159/vax/`, with an oracle
   for the form (times masked). (done 2026-12-09)
7. **Documents and close-out**: USERS-GUIDE.md (WHAT, turning it on,
   IMAGNAME of a Go command, SYS$EXAMPLES), PLI-MANUAL.md (WHAT as an
   example of $GETJPI from PL/I), PLI-INTERNALS.md if the compiler
   changed, VAX-VMS-INTERNALS.md (the pseudo-image name; installed
   images' shareable images), DEVIATIONS.md, PLAN.md's summary,
   CLAUDE.md's phase list, and the author's hands-on checklist. (done
   2026-12-09)

## Hands-on checks by the author

What the automated tests can't reach. Each on a govax with its system
volume, started at a terminal (so on the host's clock), WHAT turned on
as `SYS$EXAMPLES:WHAT.TXT` says unless the step says otherwise.

1. **WHAT among real users.** `govax --multiuser`, with two users
   logged in over SSH. One edits a file (`EDIT`, the host's editor on a
   pseudo-terminal), the other compiles a PL/I program of some size.
   WHAT from each and from the console: every user's processes, each
   user's terminal by its name, `TPU` for the editor, `PLIG`
   for the compiler while it runs, `(DCL)` at the prompt, the caller's
   line marked, CPU times that grow by what a person would expect, and
   durations that match the logins. `/BY_USER`, `/BATCH` and
   `/INTERACTIVE` with a batch job running.
2. **Ctrl/T during a Go command** at a real terminal: `SET CONTROL=T`,
   then Ctrl/T during `CREATE X.TXT` (waiting for its lines) says
   `CREATE`, during a long `DIRECTORY [...]` says `DIRECTORY`, during
   `WAIT 00:00:20` says `(DCL)`.
3. **An older system volume.** Start this govax on a volume made by an
   earlier one: `GOVAX$UPDATE.LOG` records WHAT.EXE and the five
   `SYS$EXAMPLES` files written; SYLOGIN.COM and SYSTARTUP_VMS.COM lack
   WHAT's lines. Add them by hand from WHAT.TXT, restart, log in: WHAT
   works for an unprivileged user and shows every user.
4. **HELP WHAT**: after `LIBRARY/HELP/INSERT SYS$HELP:HELPLIB
   SYS$EXAMPLES:WHAT`, `HELP WHAT` and `HELP WHAT /BY_USER` read well at a
   terminal; at the next start (or after a govax upgrade), the topic is
   still there.
5. **Changing WHAT**, WHAT.TXT's path by hand: copy WHAT.PLI,
   BUILDWHAT.COM, and WHAT.CLD to a directory of your own, change the
   heading in WHAT.PLI, `@BUILDWHAT`, change the copy of WHAT.CLD's
   IMAGE to name your image, `SET COMMAND WHAT`: `WHAT` shows the new
   heading; `SET COMMAND SYS$EXAMPLES:WHAT` gives the system's back.
6. **WHAT.TXT's "WHAT on VMS" on the simh VAX**, by hand (round 3 ran
   the same build from a procedure): `PLI/MACRO=WHAT.MAR/NOOBJECT
   SYS$EXAMPLES:WHAT.PLI` on govax; WHAT.MAR, WHAT.CLD, and
   `SYS$SOURCES:PLIRTL_*.MAR` and `PLIGRTL.OPT` to the VAX; then
   WHAT.TXT's steps 2 to 5 as written. Optional: whether govax's own
   PLIGRTL.EXE, copied instead of built, runs WHAT there too (still
   untried).

## Out of scope

- A system-wide command table (SET COMMAND/TABLES/OUTPUT, an installed
  DCLTABLES).
- A message file for WHAT (D.11).
- `/OUTPUT`, `/USER=name`, `/CONTINUOUS`, or other qualifiers the
  request doesn't name.
- An SCSNODE configuration key (Question 2's (c)).

## Progress log

- **2026-12-09** — Planned from the author's request. Subtask 1, the
  survey: read `$GETJPI`'s items and wildcard scan, the known file list,
  Ctrl/T's image column, SET COMMAND's reach, the dispatcher's line
  between DCL's own commands and images, the CLI$ routines' `$LINE`,
  PL/I's definition modules, the node name routines, and usr144's VMS
  7.1 process table (S.1, S.2). Found: every process VMS 7.1 runs for
  itself, and govax's JOB_CONTROL, is MODE OTHER, which gives D.4's rule;
  a subprocess has no terminal of its own; "last one wins" is possible
  only through `$LINE`; SET COMMAND in SYSTARTUP_VMS.COM would reach no
  user; VMS's privileged-image activation needs installed shareable
  images, which govax doesn't check; no interface gives a program the
  host's name. The author confirmed (2026-12-09) that VMS 7.1 defines
  `SYS$EXAMPLES` as `SYS$SYSROOT:[SYSHLP.EXAMPLES]` (D.8). Ten questions
  wait for the review.

- **2026-12-09** — The review: every recommendation taken ("The
  review"). Subtask 2's probe written, `testdata/what159`: WHAT159.COM
  with W159W (part A: each command's image, by a subprocess watching the
  login's IMAGNAME under a job logical name naming the command, for
  about ninety commands: every one govax does in Go that VMS 7.1 has,
  and DCL's own as controls), W159P and W159S (part B: an image
  installed /PRIVILEGED=WORLD, its shareable image installed or not, by
  logical names of each mode), and W159J (part C: every process's
  items, with TESTER's batch job and its subprocess, and a subprocess of
  the login's). LIB$GET_HOSTNAME is asked again in W159J's heading,
  though Phase 158's V.15 settled it. Every program assembled, linked,
  and run on govax first; the dry run showed W159W working, and that on
  govax it can't see an image whose run fits in one quantum (VMS's disk
  waits let it in; each command runs three times). Unprobed, as too
  risky to run on the author's VAX: START/QUEUE/MANAGER and
  STOP/QUEUE/MANAGER (taken to run START/QUEUE's and STOP/QUEUE's
  image), SET PASSWORD (interactive), SET PROMPT (would break the
  script). Commands VMS lacks (AUTHORIZE as a verb, TIME, ASM, DEBUG
  and SYSDEBUG, SET QUANTUM, RADIX, DEBUG, VERBOSE, INITIALIZE/VAX,
  /CONTAINER, /MEMORY, DEFINE/DEVICE) keep their verbs' names
  (unconfirmed). The exchange volume is built; the run on the simh VAX
  is the author's.

- **2026-12-09** — Round 1 run by the author on the simh VAX. Part A
  gave every image command's image (V.1 to V.4); parts B and C were
  spoiled by the probe's own slips and a VMS rule worth having: INSTALL
  refuses /PRIVILEGED for a traceback image (V.6), and SET SECURITY took
  no list, so TESTER's batch job couldn't read its procedure (V.7).
  Round 2 written (`what159b.com`): part B /NOTRACEBACK with a case B08,
  part C with the batch job, and SET ENTRY, SHOW ENTRY, SYNCHRONIZE, and
  DELETE/ENTRY again; its exchange volume built.

- **2026-12-09** — Round 2 run by the author (V.8 to V.11): the queue
  entry commands run QUEMAN; an image installed with privileges finds
  its shareable images by executive-mode names or SYS$SHARE only, and
  each must be installed (PRIVINSTALL), the rule being the privileges'
  (B07); TESTER's batch job and its subprocess are MODE 2 with no
  terminal. Subtask 2 done; subtask 3 gains V.2's, V.3's, V.6's, and
  V.9's work and the oracles.

- **2026-12-09** — Subtask 3, govax's groundwork, done.
  - `SYS$EXAMPLES` (D.8) in STARTUP.COM, with `TestSystemNames`' case.
  - The pseudo-image name (D.7): `dclshell/imagname.go`, V.1's table
    (`vmsImageOf`, `uninstalledImages`), set by `dispatchParsed` for a
    command VMS runs as an image while it runs in Go. Tests: the table
    (`TestPseudoImage`, `TestPseudoImageSpec`); a session's Ctrl/T
    during CREATE, the operator's F$GETJPI of her IMAGNAME, none after
    CREATE, after Ctrl/Y, or during WAIT (`multitest`'s
    `TestPseudoImageName`, also under `-race`). With no system volume
    the name is `SYS$SYSTEM:CREATE.EXE;1` (govax's choice). SHOW PROCESS
    on VMS shows its own SHOW.EXE, so it was left to F$GETJPI.
  - **A bug found on the way, fixed here:** in a multiuser govax, a
    command done in Go that read its input at the terminal (CREATE, TYPE
    SYS$INPUT, LINK's SYS$INPUT options) read it with a blocking read that
    held up the whole system loop until the line came. Such a read now
    goes through the session's CLI (`dclcmd.Context.ReadInput`,
    `subprocessCLI.readInput`), which hands the CPU back while it waits
    and ends at Ctrl/Y, as the image's read does on VMS.
  - A known image's IMAGNAME has no version (V.2, `StartImage`); V.3's six
    commands moved, and SHOW VERSION with them (part A's oracle found it),
    with a test of the data line after each (`TestWhat159DCLOwnDataLines`).
  - LIB$GET_HOSTNAME (Question 2): `System.HostName`, the host's name up
    to its first ".", flags 0 and 1 alike (the parsable form of a bare
    label taken to be the same; unconfirmed); empty, it answers as Phase
    158's V.15. The lib158 oracles empty it, as VMS had no TCP/IP.
  - INSTALL's IMGTRACED (V.6): ADD /PRIVILEGED, /EXECUTE_ONLY, or
    /RESIDENT of an image whose first transfer address is SYS$IMGSTA, or
    linked /DEBUG, is refused with VMS's two lines, FAIL an error there
    (which header field VMS tests is unconfirmed). priv94's test now
    links PRIV94I /NOTRACEBACK, as PRIV94.COM did.
  - The privileged-image rule (V.9): `findShareable` looks for a
    privileged main image's shareable images through
    `lnm.Database.InnerModes(Executive)` and never on the host, and
    refuses one not on the known file list (`machine.PrivInstallError`:
    ACTIMAGE, IMGNAME, PRIVINSTALL, `$STATUS` %X10002054); emulated and
    built-in images count as known. STARTUP.COM installs FTNRTL, PLIGRTL,
    and DCLSHR /OPEN/SHARED/HEADER_RESIDENT.
  - The oracles: `TestWhat159ImageTableOracle` (part A: every probed
    command's image, or none, against the table and `isDCLOwn`, both
    rounds), `TestWhat159PrivilegedImageOracle` (part B: B01 to B08
    replayed, line for line), `multitest`'s
    `TestWhat159ProcessItemsOracle` (part C: W159J's heading and the
    login's, its subprocess's, the batch job's, and the job's
    subprocess's items).
  - Docs: USERS-GUIDE.md (startup's installs, INSTALL and IMGTRACED,
    installed images' shareable images, activation, Ctrl/T's image of a
    Go command, LIB$GET_HOSTNAME), HELP INSTALL, VAX-VMS-INTERNALS.md
    (7.11's read and pseudo-image name; installed images).

- **2026-12-09** — Subtask 4, WHAT itself, done.
  - `internal/what` (D.1): `src/what.pli`, `src/what.cld`,
    `src/what.hlp`, `src/buildwhat.com` (the build procedure beside the
    sources, all four going to SYS$EXAMPLES), the committed `what.exe`,
    `build/` and `mkwhat/` for `go generate ./internal/what`. The image
    is linked /NOTRACEBACK (V.6) and uses PLIGRTL and LIBRTL only.
  - WHAT.PLI (D.2–D.6), commented for a reader new to PL/I and VMS: the
    qualifiers by CLI$PRESENT, the later of `/BY_U...` and `/BY_P...`
    found in `$LINE`; the `$GETJPIW` scan from PID -1 with one item list,
    NOPRIV, NONEXPR, and SUSPENDED passed over, any other failure shown
    by `$PUTMSG` and exited with, marked shown (D.11); MODE OTHER left
    out, `/BATCH` and `/INTERACTIVE` by MODE, both together `/ALL`; a
    subprocess's terminal its master's (LIB$GETJPI by MASTER_PID), a
    batch job's `BATCH`; the image's name as Ctrl/T takes it apart; the
    host's name from LIB$GET_HOSTNAME, else SYI$_NODENAME; times by
    `$GETTIM`, LIB$SUB_TIMES, and `$ASCTIM`. **D.3 as built:** the rows
    are a linked list of BASED structures, each put at its place in the
    order as it is found (an insertion sort into the list), instead of
    an array doubled when full: no size is built in either way, and the
    list needs no copying.
  - WHAT.CLD: IMAGE `SYS$SYSTEM:WHAT`, NOPARAMETERS, every qualifier
    NONNEGATABLE, and `DISALLOW ALL AND BATCH`, `DISALLOW ALL AND
    INTERACTIVE` (D.4): `%DCL-W-CONFLICT`, as govax's DCL words VMS's.
  - No compiler or RTL bug was found. One trap of the language, worth a
    comment in the source: a LEAVE with no label leaves the DO group it is
    in, so in `IF ... THEN DO; ...; LEAVE; END;` it leaves the THEN's
    `DO;`, not the loop around it (*Programming in VAX-11 PL/I*, 14.7);
    govax has it right, and WHAT's backward scan for the image's name
    labels its loop.
  - Tests (`internal/what`): `TestCommittedImage`, `TestImageShape`
    (named WHAT, PLIGRTL, no traceback); a console with WHAT installed
    by SET COMMAND: the console alone under each qualifier,
    subprocesses at DCL and running a program (on the console's
    terminal), `/BATCH` with none, DCL's refusals (CONFLICT, NOTNEG,
    MAXPARM), the node name with no host name, WHAT installed
    /PRIVILEGED=WORLD, WHAT.HLP in a help library, and BUILDWHAT.COM
    (built image against the committed one, section for section,
    then installed and run). dclshr's section comparison moved to
    `consoletest.SameSections`, shared by both.
  - A scratch run with three users at three terminals (not kept;
    subtask 5's multitest cases replace it) showed the rest: an
    uninstalled WHAT run by ZED sees only ZED's process; installed with
    WORLD, every user's; `/BY_USER` sorts ALICE, SYSTEM, ZED; and the last
    of `/BY_PID` and `/BY_USER` wins either way round, abbreviated
    (`/BY_P/INTER/BY_U`) too.

- **2026-12-09** — Subtask 5, on the system volume and the multiuser
  tests, done.
  - `sysvol` (D.9): SYS$SYSTEM:WHAT.EXE, supplied; WHAT.PLI, WHAT.CLD,
    WHAT.HLP, BUILDWHAT.COM, and WHAT.TXT in SYS$EXAMPLES itself
    (`what.ExampleFiles`), each supplied, so a volume made before this
    phase gets them at its next start. `TestFileTable` names them.
  - WHAT.TXT (`internal/what/src/what.txt`): what WHAT is, its files, the
    three steps that turn it on (the INSTALL at each start, SET COMMAND in
    SYLOGIN.COM, the help inserted in HELPLIB once, which a newer govax's
    help refresh keeps, being the user's module), changing it, and running
    it on VMS: WHAT.EXE and govax's PLIGRTL.EXE copied there, PLIGRTL in
    SYS$SHARE (or elsewhere by an executive-mode logical name) and
    installed /OPEN/SHARED/HEADER_RESIDENT, WHAT /PRIVILEGED=(WORLD), as
    V.9's rule asks (unconfirmed until subtask 6 runs it there).
  - D.10's lines, commented out, each between `-- WHAT: begin --` and
    `-- WHAT: end --` marks as the other recipes are: SYSTARTUP_VMS.COM's
    INSTALL, SYLOGIN.COM's SET COMMAND. Both files are seeded, written
    once, so a volume made before this phase lacks them; WHAT.TXT says so.
  - `multitest.Options.SystemVolume`: a System booted from a system volume
    of its own, as `consoletest.NewSystem` is (`RunStartup` runs the
    volume's STARTUP.COM, and govax's own without one, as before).
  - `multitest`'s `TestWhat` (D.12): booted from the volume, SYLOGIN.COM's
    WHAT block uncommented (a new version), the operator running
    SYSTARTUP_VMS.COM's; ALICE at a terminal with a subprocess running
    SLEEPER, ZED in CREATE (a Go command: WHAT shows its pseudo-image,
    CREATE), TESTER's batch job at DCL. ALICE, before the install, sees
    only her two processes (one user); the operator, after it, every
    process under `/ALL`, `/BY_USER`, both sort qualifiers in each order,
    abbreviated, `/BATCH`, `/INTERACTIVE`, and `/ALL/BY_USER`; ALICE,
    WHAT now installed with WORLD, every process, her line marked. Times
    masked; the expected lines are made from the processes' own PIDs,
    terminals, and user names, sorted as WHAT should sort them (the batch
    job and the subprocess start in either order). Also under `-race`.
  - `internal/what`'s tests now use the volume's copies, and
    `TestWhatHelp` inserts WHAT.HLP into SYS$HELP:HELPLIB, as WHAT.TXT
    says, before HELP WHAT.

- **2026-12-09** — Subtask 6's probe, round 3 (`testdata/what159`'s
  `what159c.com`, `w159cb.com`, `w159ch.mar`, `w159c.opt`,
  `exchangec.cmd`, `what159c.script`; the README's "Round 3"): WHAT.EXE
  and PLIGRTL.EXE as govax built them, put where WHAT.TXT's "WHAT on VMS"
  says, then A01 (does VMS activate them), B01 and B02 (not installed,
  without GROUP and WORLD), C01 to C11 (installed as WHAT.TXT says, each
  qualifier, DCL's refusals), with a subprocess at DCL, one running
  W159CH, and TESTER's batch job running W159CH with a subprocess. Whether
  VMS 7.1 accepts govax's images was checked first: its own LINK records
  LIBRTL as LEQUAL 1,14 and MTHRTL as 129,32781 (`testdata/cli142/vax`'s
  maps), the idents govax's images ask for, and Phase 158's census found
  7.1's LIBRTL offsets 7.3's; govax-linked images have run under VMS's
  debugger (`testdata/dbg`). Still, if A01 fails the procedure builds
  both on the VAX from MACRO (PLIGRTL's sources; WHAT.MAR, govax's
  compiler's output) and goes on with those, so one run settles it. Run
  on govax first, both ways (the fallback forced), as a multiuser system
  booted from its volume with TESTER's account: both reach `W159CDONE`.
  The exchange volume is built; the run on the simh VAX is the author's.

- **2026-12-09** — Subtask 6 done: round 3 run on the simh VAX
  (`vax/what159c.raw`; the README's "What round 3 showed").
  - **govax's WHAT.EXE doesn't run on VMS.** ANALYZE/IMAGE passed both
    images and VMS activated them, but A01 stopped with
    %SYSTEM-F-OPCCUS at PC 21DD, inside WHAT.EXE: the stub of govax's
    CLI$PRESENT, which enters Go with XFC (Phase 142's Decision 6).
    Every image govax links that calls a CLI$ routine has the stubs
    (WHAT, TYPE, DCLSHR; not PLIGRTL, FTNRTL, FCALC, PCALC). The
    procedure's fallback built PLIGRTL from its MACRO sources and WHAT
    from WHAT.MAR on the VAX, with VMS's MACRO and LINK, and those ran.
    So D.1's "the same image runs on VMS" holds for the program, not the
    image: WHAT.TXT's "WHAT on VMS" now has the VAX build it (PLI/MACRO
    on govax, then MACRO and LINK there, PLIGRTL first), and
    DEVIATIONS.md's Phase 142 entry has the consequence. Whether govax's
    PLIGRTL.EXE, which has no stub, runs unchanged on VMS is still
    untried.
  - **WHAT's form is VMS's**, line for line from B01 to C11: the
    heading, the columns, the mark, a subprocess's and a batch job's
    terminals, `(DCL)`, both orders and the last of /BY_PID and
    /BY_USER winning, the filters, "No processes selected", the
    statuses, and DCL's three refusals. Not installed and without GROUP
    and WORLD it showed SYSTEM's processes alone; installed with WORLD,
    TESTER's job and subprocess too. The INSTALL steps WHAT.TXT gives
    worked as written, and with no TCP/IP the heading named the node.
  - **Three of govax's commands fixed to VMS's** (found beside WHAT):
    - SHOW QUEUE/FULL's times write the day in two places, as $ASCTIM
      does ("Submitted  9-DEC-2026"): `corevms.QueueTime`'s long form,
      also Holding until and Completed (`TestQueueTime`). The short form
      SUBMIT's messages use is unchanged (unconfirmed).
    - SUBMIT records each file with the device a concealed name hides,
      as NAM$V_NOCONCEAL writes it (`rms.JobFile`): VMS 7.1 showed
      `_SIMVAX$DUA0:[W159C]W159CB.COM;1` for a file submitted through
      SYS$SYSDEVICE. A file through a rooted name keeps the root's
      brackets (unconfirmed). $GETQUI's FILE_SPECIFICATION is the same
      name.
    - INSTALL LIST/FULL shows "Current / Maximum shared" only for an
      open entry; a shareable image has the column Lnkbl, after Prot's;
      and a /SHARED entry has "Global section count", its own shareable
      sections (ISD$K_SHRFXD and SHRPIC, not those of other images it
      maps): 3 for PLIGRTL as VMS counted, 1 for VMSRTL in
      `testdata/legacy72`'s log (`KnownFile.Linkable`, `GlobalSections`).
  - **The oracle**, `internal/multitest`'s `TestWhat159OnVMSOracle`:
    round 3's procedure on a multiuser govax booted from its system
    volume, DUA1 a scratch container holding the exchange volume's files
    (WHAT.EXE and PLIGRTL.EXE copied there from the system volume, then
    taken off it, as the procedure wants), every line from PROCESSES to
    PUT_BACK against VMS's log, with the times, CPU times, durations,
    PIDs (named by what each line shows), the day, the disk's name, and
    INSTALL LIST's headings evened out. On govax the procedure runs
    govax's images, so it goes from A01 to the part compared. Without
    the job file's fix, or with "Current / Maximum shared" for every
    entry, it fails. About 20 seconds.
  - Not differences: VMS's LINK echoes an options file under SET VERIFY,
    as govax's does; ANALYZE/IMAGE names the file through SYS$COMMON on
    VMS and SYS$SYSROOT on govax, whose system has one root (Phase 91's
    Decision 1); CPU times (DEVIATIONS.md's Phase 140 entry).
  - WHAT.TXT's opening, `internal/what`'s package comment, WHAT.PLI's
    header comment, and CLAUDE.md's map say the program, not the image,
    runs on VMS. WHAT.EXE is unchanged (comments only).

- **2026-12-09** — Subtask 7, documents and close-out, done.
  - USERS-GUIDE.md: "WHAT, who is running what" in 6.6 (the command,
    its columns and qualifiers, turning it on in three steps, changing
    it, WHAT on VMS), from a govax run on the host's clock; the system
    volume's table (WHAT.EXE, `SYS$EXAMPLES`), `SYS$EXAMPLES` among the
    names, the WHAT lines in SYSTARTUP_VMS.COM and SYLOGIN.COM (and
    their absence on an older volume), and Appendix E's row. Ctrl/T's
    image of a Go command was subtask 3's.
  - PLI-MANUAL.md's 12.8, "Asking about processes: $GETJPI and WHAT":
    an item list as a structure, the wildcard scan and its statuses,
    LIB$GETJPI, times as BIT(64) ALIGNED, and a table of what else
    WHAT.PLI shows. Its fragments were compiled and run on govax.
  - VAX-VMS-INTERNALS.md's 10.10: an image govax links that calls a
    CLI$ routine runs only on govax. (7.11's pseudo-image name and
    7.14's installed images were subtask 3's.) PLI-INTERNALS.md is
    unchanged: the compiler didn't change in this phase.
  - DEVIATIONS.md: "[Phase 159] WHAT, the image of a Go command, and
    installed images", with one open item found while writing it:
    **JPI$_IMAGNAME has no node name** (`_DUA1:[W159]W159J.EXE;1` where
    VMS 7.1 gives `SIMVAX$DUA0:[W159]W159J.EXE;1`), which the oracles
    even out and Phase 66's log says the other way. Phase 50's "govax's
    own commands count as images" is marked partly resolved.
  - PLAN.md: the row done, and "The WHAT utility (Phase 159)". CLAUDE.md's
    phase list names the phase.
  - **Found while writing the guide, fixed:** WHAT.TXT told a reader to
    try a changed WHAT with RUN, but RUN's own command has no /BATCH,
    so CLI$PRESENT signals CLI-F-SYNTAX (ENTNF), as on VMS. WHAT.TXT and
    the guide now have the reader point a copy of WHAT.CLD at the new
    image and SET COMMAND it (tried on govax).
  - **Checked, not a fault:** WHAT looked slow in a scripted govax (seconds
    between commands), but a script runs on the instruction-count
    clock, a millisecond an instruction; the whole script took 0.08 s,
    and on the host's clock WHAT's lines all fall in one second.
  - "Hands-on checks by the author" lists six checks for the author.

- **2026-12-09** — The author ran "Hands-on checks by the author": all
  six passed. Item 6's optional question, whether govax's own
  PLIGRTL.EXE, copied rather than built on the VAX, runs WHAT there, had
  no separate report, so it stays a follow-up below.

## Where things stand

The phase is done, and the author's hands-on checks passed (2026-12-09).

Follow-ups, outside the phase:

- **govax-linked images on VMS.** An image govax links that calls a
  CLI$ routine runs only on govax (DEVIATIONS.md's Phase 142 entry). For
  it to run unchanged on a VAX, govax's CLI$INTERFACE would ask through
  SYS$CLI as VMS's does, and SYS$CLI would decode VMS's request blocks: a
  phase of its own, if wanted.
- **govax's PLIGRTL.EXE on VMS, unchanged.** It has no XFC stub, but no
  round has run a program against it on the VAX; round 3's fallback built
  both images. (The hands-on checks' item 6 may settle it.)
- **JPI$_IMAGNAME's node name** (DEVIATIONS.md's Phase 159 entry): VMS
  writes `node$device:`, govax `_device:`. A change of the activator's
  recorded name, which known-file lookups and every IMAGNAME oracle read.
