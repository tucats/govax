# Phase 174 — RUN (Process): detached processes and subprocesses

**Status:** planned 2026-12-12, from the author's request below. Part A
(the survey), Part B (decisions), and Part C (subtasks) written
2026-12-12; the author settled the scope and the single-user exit the
same day (the progress log). The probe (subtask 2) is prepared and waits
for the author's simh run. Its answers (subtask 3) may change Part B.
"Where things stand", after the progress log, is the follow-up list.

The author's request (2026-12-12): add support for RUN/DETACHED to
govax. Create a new phase and plan it out following the model of other
phase documents. Don't start on implementation, but complete any survey
operations, ask any follow-up questions, and have a probe run before
the implementation subtasks start.

## Goal

DCL's RUN creates a process when it is given any of RUN (Process)'s
qualifiers, as VMS's does. With `/DETACHED` or `/UIC` the process is
detached: the master of a job of its own, with no terminal, that
outlives the process that made it. Otherwise it is a subprocess of the
creator's job. RUN shows `%RUN-S-PROC_ID, identification of created
process is pid`, and the new process runs its image with the SYS$INPUT,
SYS$OUTPUT, and SYS$ERROR it was given, and with the name, privileges,
priority, quotas, and status flags its qualifiers ask for, under VMS's
rules for each. `RUN/DETACHED SYS$SYSTEM:LOGINOUT /INPUT=file.COM`
runs a command procedure in a detached process, with the user's
authorization (`/AUTHORIZE`) or without it. `/DELAY`, `/SCHEDULE`, and
`/INTERVAL` make a process that hibernates until its wakeups come; a
process woken at intervals calls its image again each time, without
activating it again. The new CANCEL command cancels those wakeups. A
user's detached processes are limited to the authorization file's
MAXDETACH. A detached process made in SYSTARTUP_VMS.COM runs as a
server for as long as govax does.

## Part A — the survey (2026-12-12)

### A.1 The references

- *OpenVMS DCL Dictionary* 7.3-1 (`OVMS_731_dcl_dictionary-n-z.txt`,
  DCLII–70 to 79), **RUN (Process)**: "A subprocess is created if any of
  the qualifiers except the /UIC or the /DETACHED qualifier is
  specified"; the PID shown in SYS$OUTPUT; by default the creator's
  UIC, disk and directory defaults, privileges, and priority; the
  quotas (deductible `/TIME_LIMIT`; nondeductible `/AST_LIMIT`,
  `/EXTENT`, `/IO_BUFFERED`, `/IO_DIRECT`, `/MAXIMUM_WORKING_SET`,
  `/WORKING_SET`; pooled `/BUFFER_LIMIT`, `/ENQUEUE_LIMIT`,
  `/FILE_LIMIT`, `/PAGE_FILE`, `/QUEUE_LIMIT`, `/SUBPROCESS_LIMIT`;
  `/JOB_TABLE_QUOTA` for a detached process only); the detached
  process's quota rule (PQL_D defaults, limited by the creator's quotas
  and raised to PQL_M, any value with IMPERSONATE or CMKRNL); the
  scheduling qualifiers and the hibernate-and-recall rule for
  `/INTERVAL`; `/AUTHORIZE` (LOGINOUT with the UAF, IMPERSONATE
  required) and `/NOAUTHORIZE` (the default: PQL_D quotas);
  `/ACCOUNTING`, `/DUMP`, `/ERROR` (ignored for LOGINOUT), `/INPUT`,
  `/OUTPUT` (each "1 to 63 characters"), `/MAILBOX`, `/ON`,
  `/PRIORITY`, `/PRIVILEGES` (with `NOSAME`), `/PROCESS_NAME`,
  `/RESOURCE_WAIT`, `/SERVICE_FAILURE`, `/SWAPPING`, `/TRUSTED`, and
  `/UIC`; MAX_DETACH limiting a creator without IMPERSONATE or CMKRNL;
  five examples, with `%RUN-S-PROC_ID`'s text.
- The same Dictionary's **CANCEL** (DCLI–62 to 63): `CANCEL
  [[node::]process-name]` and `/IDENTIFICATION=pid`; no name means the
  current process; it cancels scheduled wakeups only, so a process
  running its image when CANCEL comes hibernates after it, until STOP;
  GROUP or WORLD for another user's process; three examples. **STOP**
  (DCLII, examples 3 and 4: STOP of a RUN subprocess by name). **SET
  PROCESS** (example 3: RUN/PROCESS_NAME then SET PROCESS/PRIORITY by
  name).
- VSI's *system services* pages (`VSI-system-services-1.txt`),
  **$CREPRC**: the quota list's steps; IMPERSONATE or CMKRNL for a
  detached process with another UIC; "If the image argument specifies
  SYS$SYSTEM:LOGINOUT.EXE, the UIC of the created process will be the
  UIC of the caller of $CREPRC, and the UIC parameter is ignored"; the
  termination message; and stsflg's options, among them `PRC$M_HIBER`,
  `PRC$M_IMGDMP` (the image dump `/DUMP` asks for), `PRC$M_NOUAF`
  ("Do not check authorization file if the process is detached and the
  image is SYS$SYSTEM:LOGINOUT.EXE", its older name `PRC$M_LOGIN`;
  restrictions such as DISUSER and expiration still hold), and
  `PRC$M_TCB` (`/TRUSTED`, IMPERSONATE required). **$SCHDWK** and
  **$CANWAK** (VMS 5.0's manual too).
- *VAX/VMS Internals and Data Structures*, 20.3, process creation in
  the new process's context: step 12 defines SYS$INPUT, SYS$OUTPUT,
  SYS$ERROR, TT, and SYS$DISK from what the creator passed; step 22
  calls the image, and "If the process was initially created with the
  hibernate flag, it is placed into hibernation before the image is
  called. When control is passed back to PROCSTRT following image
  termination, the hibernate flag is again checked. If no error
  occurred and the hibernate flag is set, the process is put back into
  the hibernate state ... it must use the RET instruction to return
  back to PROCSTRT rather than terminate with a call to SYS$EXIT".
  Step 21: an image PROCSTRT runs that asks for a CLI gets
  `CLI$_INVREQTYP`. Chapter 20 has the JIB a detached process gets
  (its pooled quotas, its master PID); 23.2, LOGINOUT.
- Earlier probes: `testdata/priv94`. Its TESTER log has
  `RUN/DETACH/PROCESS_NAME=PRIV94_DD` showing `%RUN-S-PROC_ID,
  identification of created process is 0000014D`, and `/UIC=[300,1]`
  without DETACH showing `%RUN-F-CREPRC, process creation failed` and
  `-SYSTEM-F-NOPRIV`. Its cases 203 to 226 settle `$CREPRC`'s
  privilege rules, which govax already has. `testdata/mp/probe4` and
  `probe5`: a `$CREPRC` of LOGINOUT, verify on, LOGOUT's report.
- `vmsdef`: `CLI$_PROC_ID` (`%X3FFF1`, "identification of created
  process is !XL", shown by DCL with the facility RUN), `SS$_EXPRCLM`
  ("exceeded process limit"), `SS$_NODETACH`, `PRC$M_*`,
  `JPI$_MAXDETACH`. CREPRC ("process creation failed") is in no table:
  the probe gives its value.

### A.2 What VMS does

**RUN's two commands.** RUN with no process qualifier runs the image
in the current process (RUN (Image)). With any process qualifier it
creates a process, shows its PID, and returns at once. The process is
deleted when its image completes. The creator doesn't wait for it, and
gets no word of its end, unless it named a termination mailbox.

**Subprocess or detached.** A subprocess is part of its creator's job:
its UIC and user name, its pooled quotas, a count against PRCLM, and
deleted with its creator. A detached process (`/DETACHED`, or `/UIC`
for another UIC, which needs IMPERSONATE or CMKRNL) is a job of its
own: its pooled quotas are its own (JIB), its owner PID is 0, it has no
terminal, it is counted against the user's MAXDETACH (unless the
creator has IMPERSONATE or CMKRNL), and it lasts until its image ends
or it is stopped, whatever its creator does. JPI$_MODE is OTHER and
the job type DETACHED. SHOW USERS doesn't count it, and SHOW SYSTEM
lists it.

**The streams.** `/INPUT`, `/OUTPUT`, and `/ERROR` are the equivalence
strings of the new process's SYS$INPUT, SYS$OUTPUT, and SYS$ERROR,
"interpreted within the context of the process you are creating".
The probe shows what the process has when they are omitted (A.6, 1).

**Quotas.** Each quota starts at its PQL_D parameter, takes the
qualifier's value, is raised to PQL_M, and (unless the creator has
IMPERSONATE or CMKRNL and the process is detached) is held to the
creator's own. A subprocess's pooled quotas are its job's, so the
pooled qualifiers do nothing for it. `/TIME_LIMIT` is deducted from a
subprocess's creator and returned at its deletion. A detached process
asking no limit has none, and a subprocess gets half its creator's.

**LOGINOUT.** `RUN/DETACHED SYS$SYSTEM:LOGINOUT /INPUT=x.COM
/OUTPUT=x.LOG` runs DCL in the process, reading x.COM. With
`/AUTHORIZE` LOGINOUT logs in the creator's user name with its UAF
record (its quotas, privileges, and login procedures, the record's
restrictions), and the RUN quota qualifiers are ignored. Without it
(`PRC$M_NOUAF`), the quotas are the PQL_D defaults and the security
profile isn't loaded. The `/UIC` is ignored for LOGINOUT, and so is
`/ERROR`.

**Scheduling.** `/DELAY`, `/SCHEDULE`, or `/INTERVAL` create the
process to hibernate before its image runs (`PRC$M_HIBER`), with a
wakeup scheduled: at the delay or the time, or at once for an interval
alone, repeating at the interval. A RET from the image with success
puts the process back into hibernation, and the next wakeup calls the
image again at its entry point, without activating it again and
without calling user-mode exit handlers. An error, `$EXIT`, or
`$FORCEX` ends it, with its exit handlers. CANCEL removes the wakeups
and leaves the process hibernating.

### A.3 What govax has

- **`$CREPRC`** (`corevms/creprc.go`, Phase 45; privileges Phase 94):
  subprocesses and detached processes, the PRC$M_ flags it checks, the
  privilege rules (DETACH or CMKRNL for another UIC, PSWAPM, ACNT, the
  SETPRV and ALTPRI cuts), process names qualified by the new group,
  SS$_DUPLNAM, the job's PRCLM (SS$_EXQUOTA), the termination mailbox
  (`termmsg.go`), and the new process's default device and directory
  (`inheritDefaults`). The quota rule (`quotas.go`'s `resolveQuotas`)
  has PQL_D from `vax.sysgen.*`, PQL_M, the creator's limit unless DETACH,
  and `/TIME_LIMIT`'s rules.
- **Detached jobs**: `newDetachedProcess` makes the master of a new job
  (`JobDetached`: MODE OTHER, job type DETACHED; `getjpi.go`), with its
  job logical name table. It gives the process **its creator's
  `Terminal`** object (`terminal == nil` uses `env.terminal`), though
  `Process.Terminal` is blank. A detached process RUN makes must not
  keep a tie to the creator's line, which may hang up (B.9).
- **LOGINOUT** (`cliprocess.go`, `startup.go`): `$CREPRC` of an image
  named LOGINOUT starts the CLI reading SYS$INPUT (`CLIStartup.Login`:
  verify on, LOGOUT's report). Batch jobs (`batch.go`) and interactive
  logins (`interactive.go`) have the UAF login: the record's quotas,
  privileges, SYS$LOGIN, the login procedures. `/AUTHORIZE` can follow
  them (B.5).
- **`PRC$M_HIBER`**: `machine/run.go`'s `buildDriver` calls `$HIBER`
  before the image. After the image it calls `$EXIT` with its status:
  there's no hibernate-and-recall loop (B.6).
- **`$SCHDWK`, `$CANWAK`, `$HIBER`, `$WAKE`** (`hibernate.go`): a
  wakeup is a timer on the target process (`target.timers`), so it
  outlives the process that scheduled it.
- **DCL**: RUN's grammar (`console.dcl`'s `verb run`) has `/HOST`,
  `/INIT`, `/DEBUG` (`/STEP`, `/BREAK`), and `/EXECUTE`, all govax's or
  RUN (Image)'s. RUN goes through `dclshell`'s `Interpreter.Run`, to
  the machine for process 1 and to `subprocessRun` in a CLI process.
  SPAWN (`spawncmd.go`) shows the two ways DCL makes a process: through
  LIB$SPAWN on the machine in process 1, and `env.Spawn` from Go in a CLI
  process. RUN (Process) can call `env.CreateProcess` from Go in both,
  as DCL calls `$CREPRC` (B.1). STOP (by name and `/IDENTIFICATION`),
  SHOW SYSTEM, SHOW PROCESS/SUBPROCESSES, and F$GETJPI all see created
  processes. There is **no CANCEL verb**.
- **MAXDETACH**: the UAF field is kept and shown (AUTHORIZE, SHOW
  PROCESS/QUOTAS, `JPI$_MAXDETACH`), but nothing enforces it.
  `job.go`'s comment says so.
- **SYSTARTUP_VMS.COM** is run by process 1 at every start
  (`internal/sysvol`, STARTUP.COM), where a site puts RUN/DETACHED.
  Process 1's DCL lends the CPU while its prompt waits (Phase 145), so a
  detached process runs in single-user govax too. In multiuser govax the
  system loop runs it.
- **Docs**: USERS-GUIDE.md says twice that there is no `RUN/DETACH`
  (152, 8241).

### A.4 Where govax may differ, by necessity or by choice

- **No process dumps.** govax has no ANALYZE/PROCESS_DUMP, so `/DUMP`
  (`PRC$M_IMGDMP`) is accepted and writes nothing (B.11).
- **One node.** `/ON` and CANCEL's `node::` have only govax's own node
  to name (B.12).
- **No accounting file.** VMS's description sends the user to the
  Accounting utility for a detached process's final status. govax has
  no ACCOUNTNG.DAT. The termination mailbox is the way to learn it.
- **Single-user exit.** In single-user govax, LOGOUT at the console ends
  govax and every process with it. On VMS a detached process outlives
  the logout. The author chose a notice (B.15).

### A.5 Messages to be added

`%RUN-S-PROC_ID` (CLI$_PROC_ID, shown with RUN as the facility),
`%RUN-F-CREPRC, process creation failed` with `$CREPRC`'s status on a
second line, and whatever CANCEL and RUN's own syntax checks show.
Their values come from the probe's `$STATUS` where govax's tables lack
them. govax's own `%GOVAX-I-DETACHED` (B.15).

### A.6 What the references leave open (the probe)

The probe (subtask 2) runs on the author's simh VAX, VMS 7.1, as a
ttprobe script, at the console as SYSTEM, with a TESTER batch job
([200,201], no privileges) for a creator without privileges. Two small
MACRO programs answer most questions from inside the new process.
DETINFO writes its PID, owner, master, user, UIC, mode, terminal,
priorities, privilege masks, status flags, quotas, image, default
directory, and the translations of SYS$INPUT, SYS$OUTPUT, SYS$ERROR,
SYS$COMMAND, TT, SYS$DISK, SYS$LOGIN, and SYS$SCRATCH to a file named
for its process name, and records what LIB$PUT_OUTPUT and
LIB$GET_FOREIGN return. TICK appends a line each time it is called,
with a count in its own memory, to show the hibernate-and-recall loop.

1. **The streams.** What SYS$INPUT, SYS$OUTPUT, SYS$ERROR, SYS$COMMAND,
   and TT are in a detached process and a RUN subprocess given none,
   given some, and given all three (and the tables and modes they're
   in). Whether LIB$PUT_OUTPUT succeeds with no `/OUTPUT`. Whether
   `/OUTPUT` of 64 characters is refused (the "1 to 63" limit).
2. **The process's identity.** A detached process's user name,
   account, and UIC, with and without `/UIC` (by number and by name);
   its owner and master PIDs; MODE and JOBTYPE; its terminal; its
   default directory, SYS$LOGIN, and SYS$SCRATCH. The same for a RUN
   subprocess. SHOW PROCESS, SHOW SYSTEM, SHOW USERS, SHOW
   PROCESS/SUBPROCESSES with each kind present.
3. **Privileges, priority, flags.** `/PRIVILEGES=NOSAME`,
   `=(SAME,NOOPER)`, `=(TMPMBX,NETMBX)`; `/PRIORITY` above and below
   the creator's, and the default; `/NORESOURCE_WAIT`,
   `/SERVICE_FAILURE`, `/NOSWAPPING`, `/NOACCOUNTING` in JPI$_STS; each
   refused as TESTER where it needs a privilege.
4. **Quotas.** A detached process's with none given (PQL_D), with each
   quota qualifier above the creator's (with DETACH and without), below
   PQL_M, and a subprocess's (pooled ignored? nondeductible held?);
   `/TIME_LIMIT`; `/JOB_TABLE_QUOTA`.
5. **RUN's own words.** `$STATUS` after a successful RUN; RUN in a
   command procedure; CREPRC's value; RUN/DETACHED of an image that
   doesn't exist (does DCL look for it first?); a duplicate name; a
   16-character name; `/PRIORITY=32`; a bad `/UIC`; a wildcard;
   `/DEBUG` with a process qualifier; RUN/DETACHED with no file (the
   prompt); `/MAILBOX` naming no mailbox; `/NODETACHED` alone.
6. **LOGINOUT.** `/NOAUTHORIZE` and `/AUTHORIZE` with a command
   procedure: which login procedures run, the quotas and privileges,
   SYS$LOGIN, F$MODE, the verify echo, the LOGOUT report; `/UIC` and
   `/ERROR` ignored?; LOGINOUT as a RUN subprocess; `/AUTHORIZE` as
   TESTER (IMPERSONATE).
7. **Scheduling.** `/DELAY` alone: after the image's RET, does the
   process hibernate again (the Internals book's rule) or end?
   `/INTERVAL`: the first call at once, then each interval; the count
   carried over (no reactivation); CANCEL leaves it hibernating; STOP
   then (no exit handler). An error status from RET, and `$EXIT`, at
   the third call: the process ends, its exit handler runs.
   `/SCHEDULE`, and `/DELAY` with `/INTERVAL`. As a subprocess too.
8. **CANCEL's words.** With no name (the current process), a name that
   isn't there, `/IDENTIFICATION`, a process with no wakeups, a
   `node::` name, another user's process without privilege; `$STATUS`
   after each.
9. **MAXDETACH.** TESTER given MAXDETACH 2: is a third detached process
   refused with EXPRCLM, and what does RUN show? Does the batch job
   itself count?
10. **Outliving the creator.** A TESTER batch job's RUN/DETACHED
    process ticks on after the job ends; its RUN subprocess is deleted
    with it.
11. **The rest.** `/DUMP` on an image that faults (a `.DMP`, a
    message?); `/ON` naming the node itself and another on a system
    with no cluster; `/TRUSTED` with and without `/DETACHED`.

## Part B — decisions

These are the plan until the probe answers A.6; where it differs,
subtask 3 changes them here and says so.

1. **RUN (Process) is DCL's, written in Go, over `CreateProcess`.**
   RUN's grammar gains RUN (Process)'s qualifiers. A RUN with any of
   them (but RUN (Image)'s `/DEBUG` and govax's `/INIT`, `/EXECUTE`,
   and `/HOST`) builds a `CreateRequest` and calls the DCL process's
   `env.CreateProcess` from Go, as VMS's DCL calls `$CREPRC`. That is
   one path for process 1 and for every CLI process, as SPAWN's
   `env.Spawn` is in a CLI process. What `/DEBUG` with a process
   qualifier does is the probe's (A.6, 5). The image name is passed as
   given, with `.EXE` the default type, and whether DCL checks it
   first is the probe's.
2. **Subprocess or detached, as the Dictionary says.** `/DETACHED` or
   `/UIC` makes a detached process, anything else a subprocess.
   `$CREPRC`'s privilege rules stand (DETACH, which VMS 7.1 names
   IMPERSONATE, or CMKRNL for another UIC). The defaults DCL fills in
   are the creator's base priority (an omitted baspri would be 0) and
   the creator's current privileges.
3. **The qualifiers map onto `$CREPRC`'s arguments**: the streams to
   input, output, and error; `/PROCESS_NAME` to prcnam; `/PRIVILEGES`
   to prvadr (SET PROCESS/PRIVILEGES' names, with `SAME` for the
   creator's current set and `NOSAME` for none); `/PRIORITY` to baspri;
   `/UIC` to uic (numeric or named, `uaf.ParseUIC` and the rights
   database); `/MAILBOX` to mbxunt; and each quota qualifier to its
   PQL$_ code (`/AST_LIMIT` ASTLM, `/BUFFER_LIMIT` BYTLM,
   `/ENQUEUE_LIMIT` ENQLM, `/EXTENT` WSEXTENT, `/FILE_LIMIT` FILLM,
   `/IO_BUFFERED` BIOLM, `/IO_DIRECT` DIOLM, `/JOB_TABLE_QUOTA`
   JTQUOTA, `/MAXIMUM_WORKING_SET` WSQUOTA, `/PAGE_FILE` PGFLQUOTA,
   `/QUEUE_LIMIT` TQELM, `/SUBPROCESS_LIMIT` PRCLM, `/TIME_LIMIT`
   CPULM, `/WORKING_SET` WSDEFAULT). The flags: `/NOACCOUNTING`
   PRC$M_NOACNT, `/DUMP` PRC$M_IMGDMP, `/NORESOURCE_WAIT`
   PRC$M_SSRWAIT, `/SERVICE_FAILURE` PRC$M_SSFEXCU, `/NOSWAPPING`
   PRC$M_PSWAPM, `/TRUSTED` PRC$M_TCB, `/DETACHED` PRC$M_DETACH,
   `/NOAUTHORIZE` PRC$M_NOUAF (LOGINOUT only), and the scheduling
   qualifiers PRC$M_HIBER. `resolveQuotas` already applies the rules.
   Whether its "DETACH" test should also accept CMKRNL, as the manuals
   say, is checked in subtask 5.
4. **The streams and their limits are the probe's** (A.6, 1). The plan:
   what's given is passed as given, 63 characters at most (DCL's limit,
   unconfirmed). Nothing given passes nothing, and the new process gets
   what `$CREPRC` gives it today. Subtask 3 replaces this with VMS's
   rules.
5. **LOGINOUT.** `RUN/DETACHED` of LOGINOUT starts the CLI as `$CREPRC`
   of LOGINOUT does today, reading `/INPUT`, writing `/OUTPUT`, with
   `/ERROR` and `/UIC` ignored, as the VSI pages say. With `/AUTHORIZE`
   (DETACH required) the job logs in as a batch job does, minus the
   queue: the creator's user name, its UAF record's quotas,
   privileges, priority, SYS$LOGIN, restrictions, and login procedures.
   The RUN quota qualifiers are ignored. Without it, the quotas are
   PQL_D's and the profile isn't loaded. Which login procedures run
   then is the probe's (A.6, 6).
6. **The hibernate-and-recall loop** (the Internals book's step 22).
   For a process created with `PRC$M_HIBER`, the image driver
   (`buildDriver`) calls `$HIBER`, calls the image, and, when the image
   returns a success status, calls `$HIBER` and the image again. The
   image's LIB$INITIALIZE runs once, and no exit handler runs. A
   failure status from RET calls `$EXIT` with it. `$EXIT` and `$FORCEX`
   end the process as they do now. This holds for every `PRC$M_HIBER`
   process, `$CREPRC`'s too, so a program that used the flag gets VMS's
   behavior. Whether `/DELAY` alone loops is the probe's (A.6, 7).
7. **The scheduling qualifiers**: after creating the process, RUN calls
   `$SCHDWK` for its PID. `daytim` is `/DELAY`'s delta or `/SCHEDULE`'s
   time, or now for `/INTERVAL` alone, and `reptim` is `/INTERVAL`'s.
   Times are DCL's delta and absolute forms (SUBMIT/AFTER's parser).
   A failure here (a bad time) deletes the process and reports
   `$SCHDWK`'s status (unconfirmed: what VMS does).
8. **CANCEL** is a new verb over `$CANWAK`: `CANCEL [process-name]`,
   `/IDENTIFICATION=pid` (overriding the name), the current process with
   neither, and GROUP or WORLD through `mayAffect`. Its messages are
   the probe's. A `node::` prefix naming the local node is accepted and
   any other is NONEXPR, as on a system with no cluster (unconfirmed).
   The debugger's CANCEL commands are unaffected (`debug.dcl`).
9. **A detached process belongs to no terminal.** RUN's detached
   processes (and `$CREPRC`'s, unless the job controller passes a
   terminal for a login) get no `Terminal` object. Their creator's
   hang-up, logout, or Ctrl/Y doesn't reach them, and a read or write
   of TT fails as on VMS (the probe says how). They last until their
   image ends, STOP, `$DELPRC`, or SHUTDOWN, and in multiuser govax they
   outlive their creator's session. A RUN subprocess is in its
   creator's job and is deleted with it, as a `$CREPRC` subprocess is.
10. **MAXDETACH** is enforced in `CreateProcess`: a detached process
    whose creator lacks DETACH and CMKRNL fails with SS$_EXPRCLM when
    the user (by user name) already has MAXDETACH detached processes. A
    MAXDETACH of 0 is no limit. What counts (detached processes only,
    not batch or interactive jobs) is the probe's (A.6, 9). Process 1
    and the job controller's logins don't count.
11. **`/DUMP`** sets `PRC$M_IMGDMP`, which is kept, shown in SHOW
    PROCESS and F$GETJPI as VMS shows it, and writes no dump. If the
    probe shows a message VMS writes when it dumps, govax writes none
    and the deviation is logged.
12. **`/ON`** naming govax's own node (`$GETSYI`'s node name) creates
    the process locally. Any other node fails as VMS 7.1 fails on a
    system with no cluster (the probe).
13. **`/TRUSTED`** needs `/DETACHED` and DETACH, as the Dictionary says.
    It sets `PRC$M_TCB`, which changes nothing else in govax (no
    auditing).
14. **Messages**: `%RUN-S-PROC_ID` with the PID, as `$STATUS`'s value
    the probe shows; `%RUN-F-CREPRC` with `$CREPRC`'s status as its
    second line, `$STATUS` the probe's. Neither is shown with SET
    MESSAGE's parts off any differently from other DCL messages. The
    CLI facility's missing values go into `vmsdef` as govax's own where
    the probe can't give them.
15. **The single-user exit** (the author's choice, 2026-12-12). When
    LOGOUT at a single-user console ends govax while detached processes
    run, govax writes `%GOVAX-I-DETACHED, !UL detached process!%S
    stopped` and exits without asking, so scripts and `--script` runs
    aren't held up. A multiuser console's logout already asks before
    its shutdown, which stops them as SHUTDOWN does.
16. **The termination mailbox, SHOW, and STOP** need nothing new: RUN's
    `/MAILBOX` reaches the existing `termmsg.go`, and STOP, SHOW
    SYSTEM, SHOW PROCESS, and F$GETJPI already see created processes.
    WHAT (Phase 159) keeps detached processes out, as Phase 159's
    question 6 decided.
17. **Not done**: ACCOUNTNG.DAT and the Accounting utility; process
    dumps and ANALYZE/PROCESS_DUMP; clusters (`/ON` to another node);
    the Alpha-only qualifiers.

## Part C — subtasks

1. The plan: this survey, decisions, and subtasks; PLAN.md's index
   (done 2026-12-12).
2. **The probe**, `testdata/run174`: DETINFO and TICK in MACRO, the
   LOGINOUT procedure, the TESTER batch job, the setup procedure, the
   exchange volume's command file, a ttprobe script (written by
   `genscript.py`) asking A.6's questions at the console and in the
   batch job, and a README. **Needs the author's simh run.** (Prepared
   2026-12-12.)
3. **The probe's answers**: A.6 settled in a new A.7, Part B adjusted,
   the messages' values recorded.
4. **RUN (Process) for subprocesses**: the grammar, the qualifiers into
   a `CreateRequest` (Decisions 1 to 4), one path for process 1 and CLI
   processes, `%RUN-S-PROC_ID` and `%RUN-F-CREPRC`, the flags and their
   privileges. Tests in `dclshell` (DETINFO assembled and run under
   govax, its report held to VMS's for the subprocess cases).
5. **Detached processes**: `/DETACHED` and `/UIC`, no terminal
   (Decision 9), MAXDETACH (Decision 10), the quota rule's privileges,
   `/TRUSTED`, `/ON`, `/DUMP`, and the single-user exit's notice
   (Decision 15). Tests held to DETINFO's detached reports; a
   multitest case where a user's detached process outlives the user's
   logout.
6. **LOGINOUT**: `/AUTHORIZE` and `/NOAUTHORIZE` (Decision 5), held to
   the probe's logs.
7. **Scheduling and CANCEL**: the hibernate-and-recall loop in the
   driver (Decision 6), `/DELAY`, `/SCHEDULE`, `/INTERVAL` (Decision
   7), the CANCEL verb (Decision 8), held to TICK's files and the
   probe's log.
8. **The oracle**: the probe's raw log replayed case by case
   (`TestRUN174Oracle`, the multitest pattern of earlier phases), with
   each differing case listed with its reason, and the list checked
   for stale entries.
9. **Docs**: USERS-GUIDE.md (RUN (Process), CANCEL, a server in
   SYSTARTUP_VMS.COM, the "no RUN/DETACH" lines removed), HELP RUN and
   HELP CANCEL, VAX-VMS-INTERNALS.md (detached processes, the hibernate
   loop), DEVIATIONS.md, PLAN.md's summary, CLAUDE.md.
10. **The author's hands-on check**: a checklist (a detached server
    started in SYSTARTUP_VMS.COM, a detached procedure as a user over
    SSH that outlives the session, `/INTERVAL` and CANCEL at a real
    terminal), with the result logged.

## Progress log

### 2026-12-12

- Subtask 1: the survey (Part A), from the DCL Dictionary's RUN
  (Process), CANCEL, STOP, and SET PROCESS; VSI's `$CREPRC`, `$SCHDWK`,
  and `$CANWAK` pages; the Internals book's process creation (the
  hibernate-and-recall rule) and LOGINOUT chapters; `testdata/priv94`'s
  RUN/DETACH lines; and a look at what govax has (`$CREPRC`, the quota
  rule, detached jobs and their terminal, LOGINOUT's CLI, the image
  driver's `$HIBER`, the wakeup services, DCL's two RUN paths, SPAWN's
  pattern, STOP, MAXDETACH unenforced, SYSTARTUP_VMS.COM). The
  decisions and subtasks.
- The author's answers (2026-12-12): the phase takes all of RUN
  (Process), every qualifier, the scheduling qualifiers and their loop,
  CANCEL, `/AUTHORIZE`, and MAXDETACH, with `/ON`, `/DUMP`, and
  `/TRUSTED` as far as a one-node govax can go. At a single-user
  console's LOGOUT, govax says how many detached processes it stops and
  exits without asking (Decision 15).
- Subtask 2, prepared: `testdata/run174` (its README has the steps).
  `genscript.py` writes `run174.script`, 39 cases for Phase 143's
  driver, about 15 minutes at the console as SYSTEM: the streams and
  identity (R01–R10), privileges, priority, flags, `/UIC`, `/TRUSTED`,
  `/ON`, `/DUMP` (P01–P07), quotas (Q01–Q04), LOGINOUT (L01–L05), the
  scheduling qualifiers and CANCEL (H01–H08), and a TESTER batch job
  (T00–T02) with MAXDETACH set to 2 for it and put back after (the
  script reads the old value with WAITRE and types it back with SENDF).
  DETINFO and TICK were assembled, linked, and run in the console's
  process under govax as a dry run (their reports as intended), and
  `exchange.cmd` builds the volume.
- The dry run showed that govax's `$GETJPI` refuses `JPI$_STS`,
  `JPI$_STS2`, and `JPI$_MAXDETACH` with SS$_BADPARAM: STS and STS2
  aren't implemented, and MAXDETACH is answered by name for F$GETJPI
  only (Phase 95's `jpiNamedItems`, whose codes no source had given).
  DETINFO's flag and MAXDETACH lines need them under govax. Subtask 5
  adds STS and STS2 (the PCB bits RUN's flags set). `vmsdef`'s
  generated tables now have a code for `JPI$_MAXDETACH` (`%X20E`),
  which Phase 95's comment predates. Subtask 5 checks where that code
  came from, and moves the named items to `jpiItemsByName` if it can
  be used.

- The author's first run (2026-12-12) stopped in R05 (SYS$BATCH wasn't
  started, and stopping the script to start it cut that case short),
  then **crashed VMS** in R07: `RUN/DETACHED/PROCESS_NAME=D07P
  /PRIORITY=32 DETINFO` bug-checked the system (`INVEXCEPTN, Exception
  while above ASTDEL or on interrupt stack`, current image
  `SYS$SYSTEM:RUNDET.EXE`). Its log is kept as
  `testdata/run174/vax/run174-crash.raw`. Three findings, for subtask 3:
  - VMS 7.1's RUN (Process) is an image, **RUNDET.EXE**, which DCL runs
    in the creator's process (it was the current image in the crash). A
    priority above 31 reaches `$CREPRC` unchecked, and VMS 7.1 VAX
    crashes on it. govax won't copy the crash: the decision on what
    govax does instead (refuse the value, or take its low five bits as
    `$CREPRC` does now) is subtask 3's, unconfirmed either way.
  - `$STATUS` after every RUN in R01 to R07 was `%X7FFEC964`, after a
    success and after a failure alike. That looks like a P1 address,
    not a condition value. RUNDET.EXE seems to leave `$STATUS` as it
    finds it or as garbage, which the rerun will show again.
  - RUN/DETACHED of an image that isn't there is refused before any
    process is made: `%RUN-F-PARSEFAIL, error parsing NOSUCH`. A
    16-character name is `%RUN-F-CREPRC` with `-SYSTEM-F-IVLOGNAM`.
    A detached process has MODE 0 (OTHER), owner 0, and no terminal. A
    RUN subprocess has MODE 3 and its creator as owner. LIB$PUT_OUTPUT
    succeeded in both with no `/OUTPUT`.
  The case is gone from the script (the generator says why), the
  exchange volume was rebuilt, and the probe is to be run again from
  the start with SYS$BATCH started first.
- The author, while the second run went on (2026-12-12):
  - **A priority above 31 is an error** shown to the user, not made
    to fit. Subtask 3 writes this into Decision 3. govax refuses
    `/PRIORITY=n` for n above 31 before any process is made, and
    `$CREPRC` of such a baspri refuses it too, rather than taking its
    low five bits. Subtask 3 chooses the message: DCL's
    `%CLI-W-IVVALU, invalid value syntax - see command documentation`
    (`CLI$_IVVALU`, in govax's tables), or `%RUN-F-CREPRC` with
    `-SYSTEM-F-BADPARAM`. VMS 7.1 has no answer to copy, since it
    crashed.
  - **A web explanation of `%X7FFEC964`**, which the author found: on
    VMS 7.1 RUN/DETACHED doesn't set a status in R0 when it creates the
    process, so `$STATUS` is whatever R0 held, a P1 (control region)
    stack or DCL address, the same every time. It is recorded here
    unconfirmed. It fits the successes, but the first run showed the
    same value after RUN's failures too (PARSEFAIL, and CREPRC with
    IVLOGNAM), so RUN may set no status at all. It also calls RUN
    built into DCL, where the bug-check named RUNDET.EXE as the current
    image. The second run's ST lines settle what VMS does. What govax
    does is subtask 3's: copy the constant (`%X7FFEC964`, VMS's by the
    "match VMS" rule), or leave `$STATUS` as the command before left
    it.

## Where things stand

- The probe waits for the author's second run on the simh VAX (subtask 2).
  Its answers come next (subtask 3); implementation starts after.
- `$GETJPI`'s JPI$_STS, STS2, and MAXDETACH under govax (the progress
  log, 2026-12-12), for subtask 5.
