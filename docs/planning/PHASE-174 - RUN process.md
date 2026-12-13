# Phase 174 — RUN (Process): detached processes and subprocesses

**Status:** planned 2026-12-12, from the author's request below. Part A
(the survey), Part B (decisions), and Part C (subtasks) written
2026-12-12; the author settled the scope and the single-user exit the
same day (the progress log). The probe (subtask 2) was run on the
author's simh VAX, and its answers (subtask 3, A.7) changed Part B, all
2026-12-12. Implemented 2026-12-12 and 2026-12-13 (subtasks 4 to 9); the
author's hands-on check passed 2026-12-13 (subtask 10). **Done
2026-12-13.**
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
  (`PRC$M_IMGDMP`) is accepted and writes nothing, where VMS writes
  `image.DMP` (B.11).
- **One node.** `/ON` and CANCEL's `node::` have only govax's own node
  to name, and VMS 7.1 with no cluster refuses even that (B.12).
- **A priority above 31** is refused, where VMS 7.1 crashed (B.3).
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

### A.7 What the probe settled (2026-12-12)

The second run (`testdata/run174/vax/run174.raw`, the processes'
reports and logs in `vax/files/`) answered A.6. VMS 7.1 on SIMVAX,
SYSTEM at OPA0: with every privilege. Its PQL_D values are those
`quotas.go` already has.

**A caution about `$STATUS` at the console.** The script's `ST` symbol
wrote `F$FAO("STATUS %X!XL", $STATUS)`. `$STATUS` is a string symbol
(`SHOW SYMBOL` shows `"%X00000001"`), and F$FAO passes a string to a
numeric directive by its address. So every `STATUS %X7FFEC964` line in
the console's log is the address of DCL's string, not a status, and
R08.COM's line is the same. The TESTER batch job used `SHOW SYMBOL
$STATUS`, and its values are the real ones.

1. **The streams.** RUN passes `/INPUT`, `/OUTPUT`, and `/ERROR` to
   `$CREPRC` as strings. In the new process each is a plain logical
   name in LNM$PROCESS_TABLE, executive mode, its value the string as
   typed (`"D01.LOG"`), not an opened file (D01, S04). TT is defined as
   the input's value (`"NL:"`). SYS$COMMAND is not defined. A stream
   that isn't given is not defined at all, TT with it (D02, S03). A
   file is made only when something writes to the name: D01.ERR was
   never made, and F24.ERR holds the ACCVIO and its traceback. With
   SYS$OUTPUT not defined, LIB$PUT_OUTPUT succeeds and makes a file
   named `SYS$OUTPUT.` in the default directory. The run left one
   version of it, 2 blocks, after several such processes. TESTER's
   T02 got `RMS-E-PRV` from LIB$PUT_OUTPUT, as if it opened SYSTEM's
   existing file rather than making a new version (unconfirmed which).
   `/OUTPUT` of 63 and of 64 characters were both taken (D06A, D06B),
   so DCL has no 63-character limit.
2. **Identity.** Detached processes (D01, D02, NONAME):
   - Their owner is 0 and their master PID is their own. MODE is 0
     (OTHER), JOBTYPE 0, and the terminal is "".
   - They have the creator's user name, account, UIC, base priority 4,
     and current privileges.
   - JPI$_STS is `%X00140009` and STS2 is 0.
   - JPI$_CREPRC_FLAGS is `%X240`, `PRC$M_DETACH` with `PRC$M_NOUAF`.
     RUN sets NOUAF unless `/AUTHORIZE` is given.
   - They have no SYS$LOGIN, SYS$LOGIN_DEVICE, or SYS$SCRATCH.
     SYS$DISK is the creator's device (`"DUA1:"`, executive mode), and
     the default directory is the creator's (`[RUN174]`).

   `/UIC=[200,201]`, `/UIC=TESTER`, and `/UIC=[TESTER]` all gave UIC
   `%X00800081` with the user name still SYSTEM, and a detached process
   (owner 0, MODE 0) whose flags are `%X40`: a uic argument makes the
   process detached without `PRC$M_DETACH` (D17–D19).

   A RUN subprocess (S03, S04) has its creator as owner and master,
   MODE 3 and JOBTYPE 3 (INTERACTIVE, the creator's), and flags `%X40`.
   It has the job table's SYS$LOGIN, SYS$LOGIN_DEVICE, and SYS$SCRATCH,
   and the same stream rules as a detached process.

   SHOW SYSTEM lists both. A subprocess has an `S` in the last column
   and a detached process has nothing there. SHOW USERS counts the
   subprocess ("Subprocess 1") and leaves the detached process out.
   SHOW USERS/FULL shows it `(subprocess of 0000010F)`. SHOW PROCESS/ID
   of either shows a blank "Terminal:" and "Default file spec:  Not
   available". SHOW PROCESS/SUBPROCESSES lists the subprocess under its
   creator (R09). F$GETJPI of the batch job's detached process gives
   MODE OTHER.
3. **Privileges, priority, flags.**
   - `/PRIVILEGES` starts from the creator's current set (SAME) unless
     NOSAME is named. Named privileges are added and NO-privileges are
     taken out. So `=(TMPMBX,NETMBX)` from SYSTEM gave every privilege
     (D13), `=(SAME,NOOPER)` all but OPER (D12), and `=NOSAME` none
     (D11). `$CREPRC` then limits the set to the creator's authorized
     privileges without SETPRV. TESTER's `=(OPER,TMPMBX)` gave TMPMBX
     and NETMBX (T02).
   - `/PRIORITY=2` gave base 2 and `/PRIORITY=8` base 8 from SYSTEM
     (D14, D15; JPI$_PRI shows base + 1). TESTER's `/PRIORITY=8` was
     lowered to its own base 4 without a message, for a detached
     process and a subprocess alike (T02, T04P).
   - The flags (D16) are `/NORESOURCE_WAIT` `PRC$M_SSRWAIT`,
     `/SERVICE_FAILURE` `PRC$M_SSFEXCU`, `/NOSWAPPING` `PRC$M_PSWAPM`,
     and `/NOACCOUNTING` `PRC$M_NOACNT`. Together they give flags
     `%X24F` and JPI$_STS `%X00148619`, with PSWAPM, SSFEXCU, SSRWAIT,
     and NOACNT set.
   - With `/SERVICE_FAILURE`, DETINFO's first failing service (the
     `$TRNLNM` of an undefined SYS$INPUT) raised an exception that
     ended the process. D16.TXT stops there, after JPI$_IMAGNAME.
     Their positive forms give the default flags (D16B).
   - TESTER is refused `/NOSWAPPING`, `/NOACCOUNTING`, and `/TRUSTED`
     with `%RUN-F-CREPRC` and `-SYSTEM-F-NOPRIV` (T04).
4. **Quotas.**
   - With none given, a detached process has PQL_D's quotas (ASTLM 24,
     BIOLM 18, DIOLM 18, FILLM 16, ENQLM 128, TQLM 8, PRCLM 8,
     PGFLQUOTA 16400, CPULIM 0). Its working set sizes are PQL_D's plus
     4 (DFWSCNT 516, WSQUOTA 1028, WSEXTENT 16404). JPI$_BYTLM is
     PQL_DBYTLM less 384 (7808), and each BYTLM below is likewise 384
     under the value given.
   - With DETACH, QBIG's values stand (D26: ASTLM 900, BYTLM 899616).
   - Without DETACH and CMKRNL, each is lowered to the creator's (D27:
     ASTLM 50, BYTLM 32384). TESTER's QBIG, likewise, gave its own
     (T02: ASTLM 40, FILLM 300, PRCLM 2, PGFLQUOTA 32768).
   - A subprocess's QBIG gives the creator's (S29).
   - `/TIME_LIMIT=0:01:00` gives CPULIM 6000, detached (D26) and as a
     subprocess of a creator with no limit (S30).
   - QLOW, every quota at 1 or 0, made the process (PROC_ID) in both
     runs, but it wrote no report (D28, T03). At PQL_M's minimums
     (FILLM 2, BYTLM 1024) DETINFO couldn't make its file, so the
     minimums are applied and too small for it. That fits `quotas.go`'s
     raise to PQL_M, unconfirmed beyond that.
   - `/JOB_TABLE_QUOTA` showed nothing (L04).

   That is the rule `resolveQuotas` has. The 384 (and LOGINOUT's 512)
   is for subtask 5 to check against govax's JPI$_BYTLM.
5. **RUN's own words.**
   - `$STATUS` (from the batch job) after a successful RUN is
     `%X00000001`, not CLI$_PROC_ID's value. After `%RUN-F-CREPRC` it
     is `%X10C0801C`: RUN$_CREPRC is `%X00C0801C` (facility `%XC0`,
     message 3, fatal), with the inhibit bit set.
   - PARSEFAIL's value isn't known, since only the console showed it
     and its `ST` line was the address.
   - In a procedure, RUN writes the same lines (R10). With SET MESSAGE
     /NOFACILITY/NOSEVERITY/NOIDENTIFICATION, PROC_ID's text alone is
     shown, "Identification of created process is 0000011D",
     capitalized as other messages are.
   - An image that isn't there is refused before any process is made:
     `%RUN-F-PARSEFAIL, error parsing NOSUCH` with `-RMS-E-FNF, file
     not found`. A wildcard is PARSEFAIL with `-LIB-E-NOWILD, no
     wildcard permitted`.
   - A 16-character name is `%RUN-F-CREPRC, process creation failed`
     with `-SYSTEM-F-IVLOGNAM, invalid logical name`.
   - A name in use is CREPRC with `-SYSTEM-F-DUPLNAM, duplicate name`,
     detached or subprocess (R08).
   - `/UIC=[1,2,3]` is `%DCL-W-DIRECT, invalid directory syntax - check
     brackets and other delimiters` with the echo line `\[1,2\`.
   - `/NODETACHED` is `%DCL-W-NOTNEG, qualifier or keyword not
     negatable - remove "NO" or omit` with the echo line `\NODETACHED\`.
   - `/DEBUG` with `/DETACHED` is taken and changes nothing (D07D:
     flags `%X240`).
   - `/MAILBOX=9999`, naming no mailbox, is taken (D07M).
   - RUN/DETACHED with no file prompts `_File:`.
   - RUN/DETACHED with no `/PROCESS_NAME` makes a process with no name,
     which DETINFO wrote as NONAME.TXT.
   - `/PRIORITY=32` crashed VMS in the first run (the progress log).
6. **LOGINOUT.**
   - Without `/AUTHORIZE` (L01, L04, T05N), LOGINOUT runs DCL on the
     input file. F$MODE is OTHER, MODE OTHER, JOBTYPE 0.
     - The process has the creator's user name and UIC, RUN's quotas
       (PQL_D's), and the creator's privileges and default directory.
       JPI$_MAXDETACH is the creator's (T05N shows TESTER's 2).
     - The job table is empty: no SYS$LOGIN. No login procedure ran:
       the only global symbols are `$RESTART`, `$SEVERITY`, and
       `$STATUS`.
     - SYS$INPUT, SYS$OUTPUT, SYS$ERROR, and SYS$COMMAND are
       process-permanent files on the input's device (shown as
       `_SIMVAX$DUA1:`), SYS$OUTPUT at supervisor and executive mode.
       TT is the input's string (`"RUN174_DIR:LOGIN174.COM"`).
     - Verify is off. At the input's end, DCL logs out with the long
       report ("SYSTEM job terminated at ..." and "Accounting
       information:").
     - `/ERROR` is ignored: no L04.ERR, and SYS$ERROR is the output.
   - With `/AUTHORIZE` (T05, TESTER, without IMPERSONATE), the process
     is TESTER's login without a password, as a batch job's is.
     - It has the UAF's quotas (BYTLM 32768 less 512, FILLM 300, PRCLM
       2, TQLM 40, ...), privileges, priority, and default directory
       (`SYS$SYSDEVICE:[TESTER]`, with SYS$DISK to match).
     - The job table has SYS$LOGIN, SYS$LOGIN_DEVICE, and SYS$SCRATCH.
       F$MODE is OTHER, and the streams and logout report are as
       above.
     - Running it as the creator's own user needs no privilege.
   - SYSTEM's L02 and L03 (`/AUTHORIZE`, then with `/UIC=[200,201]`
     and QBIG) made processes but left no log in `[RUN174]`. Their
     `/OUTPUT` was a bare L02.LOG. With `/AUTHORIZE` the default
     directory is the UAF's (SYSTEM's `SYS$SYSROOT:[SYSMGR]`), so the
     logs were most likely made there (unconfirmed: the author can look
     for SYS$MANAGER:L02.LOG and L03.LOG). T05 named RUN174_DIR:
     explicitly and was found.
   - As a RUN subprocess (L05), LOGINOUT's DCL has F$MODE INTERACTIVE
     and JOBTYPE 3, shares the creator's job table and pooled quotas,
     and has verify on (the log echoes each command). It writes no
     logout report at its end.
7. **Scheduling.**
   - `/DELAY` alone: one call, then the process hibernates again
     (HIB) until STOP (A01). This is the recall loop, `/DELAY` or not.
     STOP runs no exit handler.
   - `/INTERVAL=0:00:03` (I02): the first call at once, then one every
     3 seconds on the same second's fraction. The count goes on in
     image memory, so there is no reactivation. CANCEL I02 stops the
     calls, and the process stays HIB.
   - SS$_ABORT returned from the third call (E03) ends the process. Its
     exit handler runs with status `%X2C`, and no message is written
     anywhere (E03.LOG and E03.ERR were never made). `$EXIT` from the
     third call (X04) ends it the same way, with status 1.
   - `/SCHEDULE` with an absolute time now (S05A) gave one call, then
     HIB. `/SCHEDULE=TOMORROW` made a hibernating subprocess.
     `/SCHEDULE=+0:00:06` is `%DCL-W-VALREQ, missing qualifier or
     keyword value - supply all required values`, so no combination
     time.
   - `/DELAY=0:00:04/INTERVAL=0:00:03` as a subprocess (I06): four
     calls 3 seconds apart, the first after the delay.
   - `/DELAY=XYZ` is `%DCL-W-IVDTIME, invalid delta time - use
     DDDD-HH:MM:SS.CC format` with the echo line `\0 X\`, refused before any
     process is made.
   - `/INTERVAL=0` makes the process, which was called once (H08B).
   - The scheduling qualifiers without `/DETACHED` make subprocesses.
8. **CANCEL's words.**
   - CANCEL alone (the current process, no wakeups) is silent.
   - `CANCEL NOSUCH` is `%SYSTEM-W-NONEXPR, nonexistent process`.
   - CANCEL `/IDENTIFICATION=`, of a name, and of a subprocess are
     silent, and the process stays HIB (H07).
   - `node::HOLD` is NONEXPR for SIMVAX itself and for FOO alike.
   - TESTER's CANCEL/IDENTIFICATION of SYSTEM's process is
     `%SYSTEM-F-NOPRIV, insufficient privilege or object protection
     violation`, `$STATUS` `%X00000024`.
   - TESTER's CANCEL HOLD by name is NONEXPR, `$STATUS` `%X000008E8`,
     since names are looked up in the caller's group (T07).
9. **MAXDETACH** (T06, TESTER at 2, no privileges). TM1 and TM2 were
   made. TM3 is `%RUN-F-CREPRC` with `-SYSTEM-F-EXPRCLM, exceeded
   process limit`. A subprocess, TM4, was made, and after STOP of the
   two, TM5 was made. The count is the user's detached processes alive
   now. The batch job and T02 (already gone) didn't count.
10. **Outliving the creator** (T02 case). TESTER's detached TOUT went
    on ticking after the batch job ended (8 calls, still HIB). Its
    subprocess TSUB ended with the job after 3 calls.
11. **The rest.**
    - `/DUMP` on an image that faults (F24) writes the same ACCVIO and
      traceback to SYS$ERROR as F25 without it, plus a dump,
      `DETINFO.DMP` (397 blocks), in the default directory. VMS writes
      no message about the dump.
    - `/ON`, naming SIMVAX itself or FOO, is `%RUN-F-CREPRC` with
      `-SYSTEM-F-NOSUCHNODE, remote node is unknown` on a system with no
      cluster.
    - `/TRUSTED` without `/DETACHED` made a subprocess with
      `PRC$M_TCB` (D20, flags `%X20040`). With it (D21), flags are
      `%X20240` and JPI$_STS2 is `%X10`. TESTER is refused with NOPRIV
      (T04).

## Part B — decisions

These were the plan until the probe answered A.6. Subtask 3
(2026-12-12) changed them to A.7's answers, each change marked
"(A.7)".

1. **RUN (Process) is DCL's, written in Go, over `CreateProcess`.**
   RUN's grammar gains RUN (Process)'s qualifiers. A RUN with any of
   them (but RUN (Image)'s `/DEBUG` and govax's `/INIT`, `/EXECUTE`,
   and `/HOST`) builds a `CreateRequest` and calls the DCL process's
   `env.CreateProcess` from Go, as VMS's DCL calls `$CREPRC`. That is
   one path for process 1 and for every CLI process, as SPAWN's
   `env.Spawn` is in a CLI process. `/DEBUG` with a process qualifier
   is accepted and ignored (A.7). The image is looked up first (`.EXE`
   the default type, then govax's built-in images as RUN finds them).
   A failure is `%RUN-F-PARSEFAIL, error parsing NAME` with RMS's
   status, and a wildcard is PARSEFAIL with `-LIB-E-NOWILD`, before any
   process is made (A.7). The process gets the file name as typed, as
   VMS passes it.
2. **Subprocess or detached, as the Dictionary says.** `/DETACHED` or
   `/UIC` makes a detached process, anything else a subprocess.
   `/UIC` without `/DETACHED` sets no `PRC$M_DETACH`: the uic argument
   alone makes the process detached, as `$CREPRC` already does. The
   process keeps the creator's user name (A.7). `/NODETACHED` is
   `%DCL-W-NOTNEG` (the grammar's non-negatable qualifier). RUN sets
   `PRC$M_NOUAF` unless `/AUTHORIZE` is given, for every image (A.7).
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
   qualifiers PRC$M_HIBER. `resolveQuotas` already applies the rules
   the probe showed (A.7, 4). Whether its "DETACH" test should also
   accept CMKRNL, as the manuals say, is checked in subtask 5, along
   with JPI$_BYTLM's 384 under the value given.
   - `/PRIVILEGES` starts from the creator's current set unless NOSAME
     is named, adds each named privilege, and removes each NO-name.
     `$CREPRC`'s rule then limits the set to the authorized set
     without SETPRV (A.7).
   - `/PRIORITY` above the creator's base without ALTPRI is lowered to
     it without a message, as `$CREPRC` does now (A.7).
   - **A priority above 31 is an error** (the author, 2026-12-12).
     `$CREPRC` refuses a baspri above 31 with SS$_BADPARAM, rather than
     taking its low five bits, so RUN shows `%RUN-F-CREPRC, process
     creation failed` with `-SYSTEM-F-BADPARAM, bad parameter value`.
     That gives one rule, in `$CREPRC`, for DCL and for a program
     alike, and no process is made. VMS 7.1 crashed on it, so there is
     no answer to copy. A priority above 31 is a deliberate difference,
     logged in DEVIATIONS.md, and the message is govax's choice
     (unconfirmed).
4. **The streams are logical names, not files** (A.7, 1). `/INPUT`,
   `/OUTPUT`, and `/ERROR` are passed as typed, with no length limit
   of DCL's own (`$CREPRC`'s descriptor rules apply). The new process
   has each as a logical name in its process table, executive mode,
   with the string as its value. TT is the input's value when `/INPUT`
   is given. SYS$COMMAND is not defined. A stream not given is not
   defined, TT with it.
   - Nothing is opened for the process. A program that writes to
     SYS$OUTPUT or SYS$ERROR opens the name through RMS as any file,
     so a file appears only when it is written to.
   - With SYS$OUTPUT undefined, LIB$PUT_OUTPUT's open makes
     `SYS$OUTPUT.` in the default directory, as VMS's did. Subtask 5
     checks that govax's LIB$PUT_OUTPUT and RMS do the same, and
     whether a second process opens the existing file (T02's RMS-E-PRV)
     or makes a new version (unconfirmed).
   - What `$CREPRC` gives a detached process today (the creator's
     Terminal, Decision 9) goes.
   - The default directory and SYS$DISK are the creator's. A detached
     process has no SYS$LOGIN, SYS$LOGIN_DEVICE, or SYS$SCRATCH. A
     subprocess sees its job table's.
5. **LOGINOUT.** `RUN/DETACHED` of LOGINOUT starts the CLI as `$CREPRC`
   of LOGINOUT does today, reading `/INPUT`, writing `/OUTPUT`, with
   `/ERROR` and `/UIC` ignored, as the VSI pages say. With `/AUTHORIZE`
   (DETACH required) the job logs in as a batch job does, minus the
   queue: the creator's user name, its UAF record's quotas,
   privileges, priority, SYS$LOGIN, restrictions, and login procedures.
   The RUN quota qualifiers are ignored. Without it, the quotas are
   PQL_D's and the profile isn't loaded. Which login procedures run
   then is the probe's (A.6, 6).
   **(A.7)** As the probe showed:
   - With or without `/AUTHORIZE`, F$MODE is OTHER, the streams are
     process-permanent files on the input (SYS$OUTPUT at supervisor and
     executive mode), and TT is the input's string. SYS$COMMAND is
     SYS$INPUT, and SYS$ERROR is the output (`/ERROR` ignored).
   - Verify is off. At the input's end, the long logout report is
     written.
   - Without `/AUTHORIZE`: the creator's user name, UIC, privileges,
     and default directory, RUN's quotas, an empty job table, and no
     login procedure (not SYLOGIN, not LGICMD).
   - With `/AUTHORIZE`: the UAF's quotas, privileges, priority, and
     default directory, SYS$LOGIN and its kin in the job table, and the
     login procedures as a batch job runs them. It needs no privilege
     when the user is the creator's own, and `/UIC` doesn't change the
     user. A relative `/OUTPUT` is opened in the UAF's default
     directory, since LOGINOUT opens it after setting it (L02,
     unconfirmed).
   - As a RUN subprocess, LOGINOUT's DCL is INTERACTIVE with verify
     on, in its creator's job, and writes no logout report.
6. **The hibernate-and-recall loop** (the Internals book's step 22).
   For a process created with `PRC$M_HIBER`, the image driver
   (`buildDriver`) calls `$HIBER`, calls the image, and, when the image
   returns a success status, calls `$HIBER` and the image again. The
   image's LIB$INITIALIZE runs once, and no exit handler runs. A
   failure status from RET calls `$EXIT` with it. `$EXIT` and `$FORCEX`
   end the process as they do now. This holds for every `PRC$M_HIBER`
   process, `$CREPRC`'s too, so a program that used the flag gets VMS's
   behavior. **(A.7)** `/DELAY` alone loops too: one call, then HIB
   until STOP or a wakeup. An error status or `$EXIT` ends the process,
   with its exit handlers and no message, since a detached process has
   no DCL to write one.
7. **The scheduling qualifiers**: after creating the process, RUN calls
   `$SCHDWK` for its PID. `daytim` is `/DELAY`'s delta or `/SCHEDULE`'s
   time, or now for `/INTERVAL` alone, and `reptim` is `/INTERVAL`'s.
   Times are DCL's delta and absolute forms (SUBMIT/AFTER's parser).
   **(A.7)** DCL checks the times before any process is made:
   - A bad delta is `%DCL-W-IVDTIME, invalid delta time - use
     DDDD-HH:MM:SS.CC format` with its echo line.
   - `/SCHEDULE` takes an absolute time or TODAY, TOMORROW, and so on,
     but not a combination time (`+0:00:06` is `%DCL-W-VALREQ`).
   - `/INTERVAL=0` makes the process and calls it once (reptim 0, no
     repeat).
   - The first call of `/INTERVAL` alone comes at once, then one each
     interval, timed from that first call.
   - A `$SCHDWK` failure after creation, if one can happen, deletes the
     process and reports its status (unconfirmed).
8. **CANCEL** is a new verb over `$CANWAK`: `CANCEL [process-name]`,
   `/IDENTIFICATION=pid` (overriding the name), the current process with
   neither, and GROUP or WORLD through `mayAffect`. **(A.7)** A
   success is silent, even when the process had no wakeups. A name not
   in the caller's group is `%SYSTEM-W-NONEXPR, nonexistent process`,
   `$STATUS` `%X000008E8`. Another user's process without the privilege
   is `%SYSTEM-F-NOPRIV, ...`, `$STATUS` `%X00000024`. A `node::`
   prefix is NONEXPR for every node, govax's own too, as on VMS 7.1
   with no cluster. The debugger's CANCEL commands are unaffected
   (`debug.dcl`).
9. **A detached process belongs to no terminal.** RUN's detached
   processes (and `$CREPRC`'s, unless the job controller passes a
   terminal for a login) get no `Terminal` object. Their creator's
   hang-up, logout, or Ctrl/Y doesn't reach them, and a read or write
   of TT fails as on VMS: **(A.7)** TT isn't defined unless `/INPUT`
   gives it, and it is then the input's name. They last until their
   image ends, STOP, `$DELPRC`, or SHUTDOWN, and in multiuser govax they
   outlive their creator's session. A RUN subprocess is in its
   creator's job and is deleted with it, as a `$CREPRC` subprocess is.
10. **MAXDETACH** is enforced in `CreateProcess`: a detached process
    whose creator lacks DETACH and CMKRNL fails with SS$_EXPRCLM when
    the user (by user name) already has MAXDETACH detached processes. A
    MAXDETACH of 0 is no limit. **(A.7)** What counts is the user's
    detached processes alive now, not its batch or interactive jobs nor
    subprocesses. The failure is `%RUN-F-CREPRC` with
    `-SYSTEM-F-EXPRCLM, exceeded process limit`. Process 1 and the job
    controller's logins don't count. A LOGINOUT process without
    `/AUTHORIZE` carries its creator's MAXDETACH (T05N).
11. **`/DUMP`** sets `PRC$M_IMGDMP`, which is kept, shown in SHOW
    PROCESS and F$GETJPI as VMS shows it, and writes no dump.
    **(A.7)** VMS writes `image.DMP` in the default directory, with no
    message, and the fault's messages go to SYS$ERROR as without
    `/DUMP`. govax has nothing to read a dump with, so it writes none.
    The deviation is logged in DEVIATIONS.md.
12. **`/ON`** **(A.7)**: on VMS 7.1 with no cluster, every node, its
    own too, is `%RUN-F-CREPRC` with `-SYSTEM-F-NOSUCHNODE, remote node
    is unknown`. govax is a one-node system with no cluster, so it does
    the same. The plan's "own node creates locally" is dropped, by the
    "match VMS" rule.
13. **`/TRUSTED`** **(A.7)** doesn't need `/DETACHED`: without it the
    subprocess gets `PRC$M_TCB` too. The privilege it needs is checked
    by `$CREPRC` (TESTER: NOPRIV). It sets JPI$_STS2's `%X10` and
    changes nothing else in govax (no auditing).
14. **Messages** **(A.7)**:
    - `%RUN-S-PROC_ID, identification of created process is nnnnnnnn`
      (CLI$_PROC_ID's text, with RUN as the facility), `$STATUS`
      `%X00000001`.
    - `%RUN-F-CREPRC, process creation failed` with `$CREPRC`'s status
      as its second line. `$STATUS` is RUN$_CREPRC with the inhibit
      bit, `%X10C0801C`. RUN$_CREPRC, `%X00C0801C`, goes into `vmsdef`
      with the RUN facility (`%XC0`) and its text.
    - `%RUN-F-PARSEFAIL, error parsing !AS` with RMS's (or LIB$'s)
      status on the second line. Its value isn't known, so govax
      gives it RUN's message 2 (`%X00C08014`), unconfirmed.
    - With SET MESSAGE's parts off, these are shown as other DCL
      messages are.
    - CANCEL's are SYSTEM's (Decision 8). DCL's syntax messages
      (NOTNEG, DIRECT, IVDTIME, VALREQ) come from the grammar as they
      do now.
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
   batch job, and a README (done 2026-12-12).
3. **The probe's answers**: A.6 settled in a new A.7, Part B adjusted,
   the messages' values recorded (done 2026-12-12).
4. **RUN (Process) for subprocesses**: the grammar, the qualifiers into
   a `CreateRequest` (Decisions 1 to 4), one path for process 1 and CLI
   processes, `%RUN-S-PROC_ID` and `%RUN-F-CREPRC`, the flags and their
   privileges. Tests in `dclshell` (DETINFO assembled and run under
   govax, its report held to VMS's for the subprocess cases). (done 2026-12-12)
5. **Detached processes**: `/DETACHED` and `/UIC`, no terminal
   (Decision 9), MAXDETACH (Decision 10), the quota rule's privileges,
   `/TRUSTED`, `/ON`, `/DUMP`, and the single-user exit's notice
   (Decision 15). Tests held to DETINFO's detached reports; a
   multitest case where a user's detached process outlives the user's
   logout. (done 2026-12-12)
6. **LOGINOUT**: `/AUTHORIZE` and `/NOAUTHORIZE` (Decision 5), held to
   the probe's logs. (done 2026-12-12)
7. **Scheduling and CANCEL**: the hibernate-and-recall loop in the
   driver (Decision 6), `/DELAY`, `/SCHEDULE`, `/INTERVAL` (Decision
   7), the CANCEL verb (Decision 8), held to TICK's files and the
   probe's log. (done 2026-12-12)
8. **The oracle**: the probe's raw log replayed case by case
   (`TestRUN174Oracle`, the multitest pattern of earlier phases), with
   each differing case listed with its reason, and the list checked
   for stale entries. (done 2026-12-12)
9. **Docs**: USERS-GUIDE.md (RUN (Process), CANCEL, a server in
   SYSTARTUP_VMS.COM, the "no RUN/DETACH" lines removed), HELP RUN and
   HELP CANCEL, VAX-VMS-INTERNALS.md (detached processes, the hibernate
   loop), DEVIATIONS.md, PLAN.md's summary, CLAUDE.md. (done 2026-12-13)
10. **The author's hands-on check**: a checklist (a detached server
    started in SYSTARTUP_VMS.COM, a detached procedure as a user over
    SSH that outlives the session, `/INTERVAL` and CANCEL at a real
    terminal), with the result logged. (done 2026-12-13)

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
    finds it or as garbage, which the rerun will show again. *(Wrong:
    it is the address of `$STATUS`'s string, which the probe's `ST`
    gave F$FAO. See subtask 3's entry and A.7.)*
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
  - **A web explanation of `%X7FFEC964`**, which the author found.
    *(False, 2026-12-12: the author judged it an AI summary whose cited
    VSI page says no such thing. The value was the probe's own error,
    the address of `$STATUS`'s string. See the next entry and A.7.)*
    It said: on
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

- Subtask 2 done: the author's second run (2026-12-12), with SYS$BATCH
  started, went through all 39 cases. Its log is
  `testdata/run174/vax/run174.raw`. `copyout.cmd` brought the
  processes' reports and logs to `vax/files/`, each at its one version.
- Subtask 3 done: A.7 has the answers, and Part B's changes are marked
  "(A.7)".
  - **`$STATUS` at the console was the probe's mistake.** `ST` gave
    `F$FAO`'s `!XL` the string `$STATUS`, and F$FAO passes a string by
    its address. So `%X7FFEC964` was DCL's string's address every time,
    and the web explanation above is false. The TESTER job's `SHOW
    SYMBOL $STATUS` shows RUN's real values: `%X00000001` after
    PROC_ID, and `%X10C0801C` (RUN$_CREPRC, inhibited) after CREPRC.
    The README says so. A later probe that shows `$STATUS` writes it
    with `WRITE SYS$OUTPUT $STATUS`.
  - The plan's changes:
    - A priority above 31 is `%RUN-F-CREPRC` with
      `-SYSTEM-F-BADPARAM`, refused in `$CREPRC` (the author's rule;
      the message is govax's choice).
    - The streams are logical names, never opened files, and are left
      undefined when not given.
    - `/ON` is NOSUCHNODE for every node.
    - `/TRUSTED` works without `/DETACHED`.
    - `/UIC` makes a detached process without `PRC$M_DETACH`.
    - `PRC$M_NOUAF` is set by default.
    - `/DEBUG` is ignored.
    - DCL checks the image (PARSEFAIL) and the times (IVDTIME, VALREQ)
      before any process is made.
    - CANCEL is silent on success and NONEXPR for any `node::`.
    - MAXDETACH counts only live detached processes.
    - LOGINOUT's two forms are as the logs show.
    - `/DUMP` writes nothing, where VMS writes `image.DMP` (a logged
      deviation).
  - Open, unconfirmed:
    - PARSEFAIL's value (govax's choice, `%X00C08014`).
    - Whether L02's and L03's logs are in SYS$MANAGER (the author can
      look: `DIRECTORY SYS$MANAGER:L0*.LOG`).
    - Whether a second LIB$PUT_OUTPUT to an undefined SYS$OUTPUT opens
      the first one's file.
    - JPI$_BYTLM's 384 (512 for LOGINOUT) under the quota given.

- Subtask 4 done (2026-12-12): RUN (Process) for subprocesses.
  - `console.dcl`'s RUN has every RUN (Process) qualifier. Any of them
    sends RUN to `dclshell`'s `RunProcess` (`runprocess.go`), which builds
    a `CreateRequest` and calls the DCL process's `CreateProcess`, one
    path for process 1 and every CLI process.
  - `CreateRequest` gained `NoTerminal` (a process with no terminal at
    all, `ownTerminalDevice` giving none) and `LogicalStreams` (the SYS$
    names plain logical names, executive mode, TT the input's, nothing
    opened, `startup.go`'s `defineStreamNames`, SYS$DISK moved to
    executive mode). RUN sets both. A program's `$CREPRC` and LIB$SPAWN
    still open process-permanent files, as before: whether VMS's
    `$CREPRC` of an image does what RUN's does is likely (the
    Internals book's step 12) but left for a later phase, since every
    `$CREPRC` test writes to its creator's terminal.
  - A process with no terminal and SYS$OUTPUT undefined writes to
    `SYS$OUTPUT.` in its default directory (`outfile.go`), opened at its
    end when it exists, as `openRecordFile` opens any output file: so a
    second process writes after the first, the likelier reading of T02's
    RMS-E-PRV (unconfirmed).
  - `$CREPRC` refuses a baspri above 31 with SS$_BADPARAM (Decision 3).
    It no longer takes the low five bits.
  - A created process has its creator's `LastLogin` (so JPI$_MAXDETACH).
  - `$GETJPI` answers JPI$_STS (RES, INQUAN, PHDRES, and bit 20 always,
    with PSWAPM, SSFEXCU, SSRWAIT, and NOACNT as the process has them)
    and JPI$_STS2 (`%X10` for PRC$M_TCB). The progress log's question
    about JPI$_MAXDETACH's code: vmsdef's tables, generated from VMS
    7.3's definition files, have codes for MAXDETACH, MAXJOBS, SHRFILLM,
    and LAST_LOGIN_I and _N, so those moved to `jpiItemsByName`. LOGIN_
    FAILURES, LOGIN_FLAGS, and UAF_FLAGS have none and stay named only.
  - `vmsdef` has the RUN facility (192), RUN$_CREPRC (`%X00C0801C`), and
    RUN$_PARSEFAIL (`%X00C08014`, govax's number), and GOVAX-I-DETACHED.
  - `/NODETACHED` is VMS's `%DCL-W-NOTNEG` with its echo line. The grammar
    takes `/DETACHED` as negatable and RUN refuses the negation, through
    `dcl.Result.Typed`. Making every govax grammar's refusal NOTNEG broke
    the `dcl` package's tests of govax's own NONEGATE, so it waits.
  - DCL's segment of a delta time with a field that isn't a number is the
    text without its last two characters, which fits round 2's `X` and
    `AB:CD` and this probe's `XYZ` (`\0 X\`).
  - `/SCHEDULE` reads DCL's absolute times and day words, and a
    combination time is `%DCL-W-VALREQ`, as VMS 7.1 showed.
  - SHOW SYSTEM marks a subprocess's line with `S` in a last column, as
    VMS 7.1 did (usr144's log and R09).
  - HELP RUN has a Process topic and every qualifier.
  - Tests: `dclshell`'s `TestRun174Subprocesses` assembles DETINFO and
    TICK under govax and holds DETINFO's reports from RUN subprocesses
    (S03, S04, D07M, D20, S30) to VMS's, the PIDs, the current priority
    (VMS's was a step higher, boosted by I/O), and the pooled quotas and
    job table names (the creator's account) masked. S29's quotas are
    held to the creator's. `TestRun174Messages` has RUN's refusals and
    `$STATUS`.

- Subtask 5 done (2026-12-12): detached processes.
  - `/DETACHED` and `/UIC` already made detached processes through
    subtask 4's path. DETINFO's reports from them match VMS 7.1's (D01,
    D02, NONAME, D06A, D06B, D07D, D11–D16B, D17–D19, D21, D26, D27) but
    for the keys any two systems differ in and JPI$_BYTLM (below).
  - The privileges: `$CREPRC`'s quotas above the creator's need DETACH
    or CMKRNL (the manuals' rule, now with CMKRNL, `ruleCreprcIndependent`).
    MAXDETACH is checked in `CreateProcess` before the name: a detached
    process (not the job controller's) whose creator lacks DETACH and
    CMKRNL (`ruleCreprcMaxDetach`) fails with SS$_EXPRCLM when the user
    has MAXDETACH live detached processes (`System.DetachedProcesses`:
    no owner, a detached job, not process 1 or the job controller).
    `PRC$M_TCB` needs DETACH (`ruleCreprcTrusted`; TESTER's NOPRIV).
  - Probe rules the reports showed, now govax's:
    - JPI$_AUTHPRI is the new process's base priority, not the higher
      of it and the creator's: D14's `/PRIORITY=2` gave AUTHPRI 2. It
      fits Phase 45's child at 6 as well.
    - A default working set given (`/WORKING_SET`) isn't held to the
      creator's without DETACH, only to the new process's working-set
      quota: D27, S29, and T02 gave DFWSCNT 1004 for 1000. One not
      given is still held to the creator's, which SPAWN's tests (Phase
      63) rely on; VMS's rule there is unconfirmed, since the probe's
      creator had the PQL default.
    - LIB$PUT_OUTPUT in a process with no terminal returns the status
      of a SYS$OUTPUT file it couldn't make (D06A's and D06B's
      RMS$_FNM, a name of 59 characters, more than ODS-2's 39), where a
      process with a terminal still writes the line there instead
      (`outfile.go`'s `noteOpenFailure`, `recdevice.go`'s `putRecord`).
      A.7's reading of D06A ("taken") is corrected: RUN took the name,
      and RMS refused it.
  - Known differences, for the oracle's list and DEVIATIONS.md:
    - JPI$_BYTLM: VMS's is the quota less 384 (LOGINOUT's less 512);
      govax's is the quota. The cause is unknown (perhaps the buffered
      I/O byte count charged for the image's channels).
    - QLOW (D28, T03): VMS's process, at PQL_M's minimums, wrote no
      report; govax's writes one, since govax charges no FILLM or
      BYTLM for open files.
    - `/DUMP` writes no `DETINFO.DMP` (Decision 11).
  - `/ON` is NOSUCHNODE for this node and another (D22, D23), and a
    detached process's fault goes to its `/ERROR` file with the
    traceback, byte for byte VMS's (F24, F25), with or without `/DUMP`.
  - The single-user exit (Decision 15): `cmd/govax`'s `confirmEnd`
    writes `%GOVAX-I-DETACHED, n detached process(es) stopped` when
    govax ends with detached processes, after any batch jobs' notice;
    a session read from a pipe or a one-shot command says so too.
  - Decision 9 is RUN's: only RUN's processes get no terminal
    (`NoTerminal`). A program's `$CREPRC` of a detached process still
    has its creator's terminal, as before, until the later phase that
    gives `$CREPRC` RUN's logical streams.
  - Tests: `dclshell`'s `TestRun174Detached` (the reports),
    `TestRun174Faults` (`/ON`, F24, F25), `TestRun174Unprivileged`
    (T01–T06 from a creator with TMPMBX and NETMBX and MAXDETACH 2:
    NOPRIV for another UIC, `/NOSWAPPING`, `/NOACCOUNTING`, and
    `/TRUSTED`; the priority, privileges, and quotas lowered; EXPRCLM
    for the third detached process and not for a subprocess; a stopped
    one no longer counted); multitest's `TestRun174Outlives` (a
    detached process alive after its user's logout, the subprocess
    gone); `cmd/govax`'s `TestRun_endWithDetached`.

- Subtask 6 done (2026-12-12): LOGINOUT.
  - RUN finds LOGINOUT by its name (`corevms.IsLoginout`), as `$CREPRC`
    does: govax has no LOGINOUT.EXE.
  - A LOGINOUT process's DCL whose SYS$INPUT is a file (a
    process-permanent file on a volume or the host;
    `Environment.LoginCommandFile`) runs the file as a command procedure
    at level 0 (`dclbatch.go`'s `runLoginFile`), as VMS 7.1's did: its
    loop and continued lines worked (L01, L05). Verify is off in a
    detached process and on in a subprocess. At the file's end a
    detached process writes the long logout report and a subprocess
    none; a LOGOUT writes it either way (probe4's `$CREPRC` subprocess).
    F$ENVIRONMENT("INTERACTIVE") is FALSE there (L05, whose mode was
    INTERACTIVE). `$RESTART` is "FALSE". The file is the executive-mode
    SYS$INPUT itself, the procedure's entry (so an image reads the data
    lines after its command), with no supervisor-mode SYS$INPUT, as L01
    showed. A mailbox or NL: input is still read a line at a time.
  - RUN's LOGINOUT has TT the input's string and SYS$DISK in executive
    mode (`startup.go`, `sysDiskExecutive`), and `/ERROR` is ignored, its
    SYS$ERROR the output's (L04: no L04.ERR).
  - `/AUTHORIZE` (`CreateRequest.Authorize`, a detached LOGINOUT only):
    `BeginLogin` of the creator's user before the process is made (a
    refusal is `$CREPRC`'s status, govax's choice), then `LogIn`: the
    account's quotas, privileges, priority, and rights. The process
    keeps its name. Its DCL sets the home and runs the login procedures
    (`CLIStartup.Authorized`, `startSession`, as a batch job's), then
    its input. A relative `/INPUT` or `/OUTPUT` is the home's
    (`inHome`; L02's log, unconfirmed). It needs no privilege, the user
    being the creator's own (T05).
  - A procedure's SYS$INPUT names the physical device: a procedure
    reached through a logical name (`@RUN174_DIR:X`) showed
    `_GOVAX$SYS$SYSDEVICE:`, where VMS shows the device
    (`_SIMVAX$DUA1:`). Fixed in `dclppf.go` for every procedure.
  - Known differences, for the oracle's list: JPI$_BYTLM (512 under the
    quota for LOGINOUT); SHOW PROCESS/QUOTAS shows the limits where VMS
    shows what remains (TQ 7 of 8, open files 14 of 16); `$STATUS` after
    SHOW PROCESS is `%X00030001`, VMS's `%X10000001`; SHOW LOGICAL/JOB
    of an empty table shows no `%SHOW-S-NOTRAN`; the job table's
    attributes lack `no_alias`.
  - Found, not fixed: `COPY SYS$INPUT file` in a procedure is
    `%DCL-E-AMBIGUOUS` in govax, at any level (TYPE SYS$INPUT works).
    A follow-up.
  - Tests: `dclshell`'s `TestRun174Loginout` (L01, L04, L05 held to
    VMS's logs, normalized), `TestRun174Authorize` (SYSTEM's
    `/AUTHORIZE`: the UAF's quotas, home, job table, report),
    `TestRun174LoginData` (data lines read from the input file).

- Subtask 7 done (2026-12-12): scheduling and CANCEL.
  - The hibernate-and-recall loop (Decision 6) is `machine/run.go`'s
    `recallLoop`, after the image's first call in the driver of a
    process made with PRC$M_HIBER: `BLBC R0` out to the driver's `$EXIT`
    (a failure status ends the process, its exit handlers run), else
    `$HIBER`, `CLRL R0`, the main program's call again, and back. The
    image's LIB$INITIALIZE runs once, and its static data stays from
    call to call, so TICK's count goes on (I02's calls 1, 2, 3, ...).
    It holds for a program's `$CREPRC` with PRC$M_HIBER too:
    `TestCreprc_startupHibernates` now expects the child back in HIB
    after its wake and its line, not deleted.
  - `/DELAY`, `/SCHEDULE`, and `/INTERVAL` were subtask 4's
    `runWakeup` and `ScheduleWakeup`; with the loop they give VMS's
    behavior: A01 one call then HIB; I02 a call at once and one each
    interval; E03's SS$_ABORT and X04's `$EXIT` at the third call end
    the process, the exit handler writing status `%X2C` and 1, and
    nothing written to E03's streams; S05A's `/SCHEDULE` of now one
    call; I06, a subprocess, its calls after the delay; H08B's
    `/INTERVAL=0` one call.
  - CANCEL is a console verb (`console.dcl`, `runprocess.go`'s
    `cancelCommand`): by name in the caller's group or by
    `/IDENTIFICATION`, the current process with neither, through
    STOP's `stopTarget` (NONEXPR, NOPRIV) and `CancelWakeups`. A success
    says nothing and leaves `$STATUS` 1, and a `node::` name is NONEXPR.
    HELP CANCEL is new. The debugger's CANCEL commands are debug.dcl's.
    At the `$` prompt a debugger CANCEL of one word (CANCEL TB) now
    parses as a process name (`debugger`'s `TestGrammarSplit`).
  - Tests: `dclshell`'s `TestRun174Scheduling` (A01, I02, E03, X04,
    S05A, I06, H08B at 1-second intervals, the gaps checked, CANCEL's
    end of the calls, the process left HIB, CANCEL's words and
    `$STATUS`); `TestRun174Unprivileged` gains T07 (CANCEL of another
    UIC's process: NOPRIV by PID, NONEXPR by name).
  - The tests now wait for a process to be gone before reading what it
    wrote (`run174Wait`): under a loaded host, process 1's loan of the
    CPU after a command can end before the process does, and L05's log
    was once read half written.

- Subtask 8 done (2026-12-12): the oracle.
  - multitest's `TestRUN174Oracle` (`run174oracle_test.go`) types the
    probe's script at a multiuser govax's console, set up as the VAX
    was (RUN174.COM run from `DUA1:[SYSTEM]`, TESTER [200,201] with
    TMPMBX and NETMBX, SYS$BATCH started, the node SIMVAX), and holds
    each SEND's piece to `vax/run174.raw`'s, all 39 cases, in about 23
    seconds. 390 of the 445 pieces are VMS's; the 49 that differ are
    listed with their reasons, and a listed piece that matches now is
    an error. Six more are timing (`run174Timing`, not compared): how
    many calls I02, TOUT, and TSUB had made when TYPE looked.
  - The scheduling cases run at a fifth of the probe's times (RUN's
    intervals and delays, the batch job's WAITs), and their SLEEPs are
    DCL WAITs typed at the console, uncompared: the system loop's clock
    counts instructions and jumps to the next timer whenever every
    process waits, so a SLEEP waited out at an idle prompt took the
    clock through every timer to come and woke HOLD half an hour early;
    during a WAIT the clock follows the host's. The replay's keys wait
    for the terminal's read too (`oracleReplay.armed`): under a loaded
    host a command's output could still be draining with the machine
    idle.
  - Found and fixed:
    - A RUN process's image named without a directory wasn't found in
      a multiuser system: the image activator looked through process
      1's session, the job controller's, not the new process's
      (`machine`'s `ImageProcess.mainSession`). Single-user govax hid
      it, process 1 being the user. Every RUN (Process) of DETINFO in
      the replay was deleted at its start; multitest's
      `TestRun174OwnImage` holds it.
    - SHOW PROCESS/SUBPROCESSES, the job's process tree (corevms's
      `SubprocessReport`, HELP SHOW PROCESS): R09, H05, Z99.
    - SHOW PROCESS's User Identifier names the UIC as the rights
      database does ([SYSTEM]; [200,1] with no identifier), looked up
      in the viewer's view: VMS showed HOLD's as [SYSTEM], govax [1,4].
    - A job table's directory entry has NO_ALIAS (L05's SHOW
      LOGICAL/FULL).
  - The differences, beyond those of subtasks 5 and 6: no SYSGEN (S00);
    SET MESSAGE (R10, DEVIATIONS.md's Phase 26 entry); VMS's audit
    alarm for the UAF's change (T00); and VMS's login gave TESTER
    PQL_M's working-set minimums (WSQUOTA 1024, WSEXTENT 16400,
    WSDEFAULT 512) where its account had less, where govax's login
    gives the account's values (T01's reports), for DEVIATIONS.md. The
    rest are the VAX's: its system processes, SYSTEM's home and
    quotas, the rights identifier PROT93 for group 200, TESTER's
    record.

### 2026-12-13

- Subtask 9 done (2026-12-13): the docs.
  - USERS-GUIDE.md: RUN (Process) in 6.6 (subprocesses and detached
    processes, the qualifiers by group, LOGINOUT with and without
    `/AUTHORIZE`, the scheduling qualifiers, with a TICKER example run
    on govax), "Starting a server at boot" (SYSTARTUP_VMS.COM and a
    LOGINOUT server with its logout report), CANCEL, SHOW
    PROCESS/SUBPROCESSES; the lists of what govax doesn't do lose
    RUN/DETACH (and ANALYZE/DISK_STRUCTURE, done in Phase 163).
  - HELP RUN and HELP CANCEL (subtasks 4 and 7) checked against the
    code; HELP SHOW PROCESS has `/SUBPROCESSES` (subtask 8).
  - VAX-VMS-INTERNALS.md: RUN (Process), detached processes and
    MAXDETACH, the image found through the process's own session, the
    hibernate-and-recall loop in the driver.
  - DEVIATIONS.md: a Phase 174 entry (priority above 31, `/DUMP`'s
    missing dump, JPI$_BYTLM, FILLM and BYTLM uncharged and QLOW, the
    login's PQL_M minimums, `$STATUS` after RUN, SET MESSAGE, a
    program's `$CREPRC` terminal, the unconfirmed rules, `COPY
    SYS$INPUT`'s AMBIGUOUS); Phase 51's NO_ALIAS item marked resolved
    in part.
  - Found and fixed: SHOW LOGICAL/FULL put NO_ALIAS after TABLE in a
    directory entry's attributes; VMS showed `[kernel,no_alias,table]`
    (`dclcmd`'s `printLogicalEntry`).
  - PLAN.md: the index row and a summary; CLAUDE.md's phase list.

- Subtask 10 begun (2026-12-13): the author's checklist, below.
  - First, the startup server under test: multitest's
    `TestRun174StartupServer` boots a multiuser system whose
    SYSTARTUP_VMS.COM runs a LOGINOUT server (a procedure counting its
    passes in a system logical name); ALICE, logging in afterwards,
    sees the count rise and SERVER in SHOW SYSTEM, and the server, its
    user SYSTEM, is still there after her logout. multitest's
    `Options.BootFiles` writes the volume's files before STARTUP.COM
    runs.

  - A dry run of the checklist (C at a single-user console, A's boot)
    found two things. The seeded SYSTARTUP_VMS.COM ends with `$ exit`,
    so A.1 says to add the RUN before it. And APPEND of a host file
    was OPENIN over RMS$_FNF, whatever the output: rms's
    `ReadSelectedFiles`, under APPEND and SEARCH, looked only on
    volumes. A host path without a wildcard is now read as a text
    file, Stream_LF as COPY makes its copy (`RecordFormatOf` says so of
    a host output too); APPEND/NEW_VERSION to or from the host copies
    with the host's side given, and names a host output in quotes as
    typed. `dclcmd`'s `TestAppendHostFiles`; USERS-GUIDE.md's APPEND
    says so.

#### The author's checklist

Each part runs on a profile of its own, `run174`, so the default
profile's system isn't touched (`govax config remove` with `-p run174`
takes it away afterwards). Note in each step what differed from what's
expected.

**A. A server started at boot.**

1. `govax -p run174` (the first start makes the profile's system). At
   the `$` prompt, `EDIT SYS$MANAGER:SERVER.COM` and enter:

   ```text
   $ count = 0
   $ loop:
   $ count = count + 1
   $ define/system/nolog server_count 'count'
   $ wait 0:00:02
   $ goto loop
   ```

   Then `EDIT SYS$MANAGER:SYSTARTUP_VMS.COM` and add, before its last
   line, `$ exit`:

   ```text
   $ run/detached/process_name=SERVER -
         /input=sys$manager:server.com/output=sys$manager:server.log -
         sys$system:loginout
   ```

   LOGOUT.
2. `govax -p run174` again. Expected: `%RUN-S-PROC_ID, identification
   of created process is 00000302` (or so) among the startup's lines;
   SHOW SYSTEM lists SERVER (state LEF or HIB); `SHOW LOGICAL
   SERVER_COUNT` twice, ten seconds apart, rises by about 5.
3. LOGOUT. Expected: `%GOVAX-I-DETACHED, 1 detached process stopped`
   as govax ends, without a question.
4. `govax -p run174 --multiuser 2222`. Expected: SERVER in the
   console's SHOW SYSTEM, and SERVER_COUNT still rising after the
   console has sat idle for a minute (about 30 more).

**B. A user's detached procedure over SSH that outlives the session**
(on the multiuser system of A.4).

5. At the console, add an account with a password (USERS-GUIDE.md's
   "Running a multiuser system", step 3), SMITH say, and log in from
   another window with `ssh -p 2222 smith@localhost`, choosing the new
   password the first login asks for.
6. As SMITH, `CREATE JOB.COM` with:

   ```text
   $ write sys$output "Job started at ", f$time()
   $ wait 0:02:00
   $ write sys$output "Job ended at ", f$time()
   ```

   (Ctrl/Z to end it), then

   ```text
   $ RUN/DETACHED/AUTHORIZE/PROCESS_NAME=SMITH_JOB/INPUT=JOB.COM/OUTPUT=JOB.LOG SYS$SYSTEM:LOGINOUT
   ```

   Expected: `%RUN-S-PROC_ID`; SHOW SYSTEM lists SMITH_JOB. LOGOUT,
   and close the SSH window.
7. Within the two minutes: the console's SHOW SYSTEM still lists
   SMITH_JOB; log in again as SMITH over SSH and SHOW SYSTEM lists it
   too. After the two minutes: SMITH_JOB is gone, and `TYPE JOB.LOG`
   shows what SYLOGIN.COM and SMITH's LOGIN.COM write, if anything, then
   both lines two minutes apart, then `SMITH job terminated at ...` and
   the accounting report.
8. At the console, `MCR AUTHORIZE` and `MODIFY SMITH/MAXDETACH=1`. As
   SMITH, run the RUN of step 6 twice, the second with
   `/PROCESS_NAME=SMITH_JOB2`. Expected: the second is `%RUN-F-CREPRC`
   with `-SYSTEM-F-EXPRCLM, exceeded process limit`. `STOP SMITH_JOB`.

**C. `/INTERVAL` and CANCEL at a real terminal** (the console, as
SYSTEM, single-user or multiuser).

9. Copy the probe's TICK and build it:

   ```text
   $ COPY "<checkout>/testdata/run174/tick.mar" TICK.MAR
   $ MACRO TICK
   $ LINK TICK
   $ DEFINE/SYSTEM RUN174_DIR 'F$ENVIRONMENT("DEFAULT")'
   ```

   TICK appends `TICK name call n at hh:mm:ss.cc` to
   `RUN174_DIR:name.TXT` at each call, n counted in its own memory.
10. `RUN/DETACHED/INTERVAL=0:00:05/PROCESS_NAME=TICKA TICK`. Expected:
    `TYPE TICKA.TXT` every few seconds shows call 1 at once and one
    call more every 5 seconds, n rising by one each time (the image
    called again, not activated again); SHOW SYSTEM shows TICKA HIB
    between calls.
11. `CANCEL TICKA`: nothing displayed. Fifteen seconds later TICKA.TXT
    has no new lines and SHOW SYSTEM still shows TICKA HIB. `STOP
    TICKA`, and it's gone.
12. `CANCEL NOSUCH`: `%SYSTEM-W-NONEXPR, nonexistent process`. `CANCEL`
    alone: nothing.
13. `RUN/DETACHED/DELAY=0:00:10/PROCESS_NAME=TICKB TICK`: no TICKB.TXT
    for ten seconds, then one call, and TICKB stays HIB. `STOP TICKB`.
14. `RUN/DETACHED/INTERVAL=0:00:03/PROCESS_NAME=EXIT3 TICK` (a name
    beginning with E makes the third call return SS$_ABORT): after
    three calls EXIT3 is gone, and EXIT3.TXT's last line is `TICK
    EXIT3 exit handler status 0000002C count 3`.
15. Over SSH as SMITH, a subprocess (TICK.EXE copied to SMITH's
    directory first):

    ```text
    $ DEFINE/JOB RUN174_DIR 'F$ENVIRONMENT("DEFAULT")'
    $ RUN/INTERVAL=0:00:05/PROCESS_NAME=SMITH_T TICK
    ```

    Expected: SHOW
    PROCESS/SUBPROCESSES shows SMITH and SMITH_T beneath it;
    SMITH_T.TXT grows; LOGOUT, and the console's SHOW SYSTEM no longer
    lists SMITH_T (a subprocess is deleted with its job).

- Subtask 10 done (2026-12-13): the author ran the checklist, A
  (the server started at boot, single-user and multiuser), B (SMITH's
  detached job over SSH outliving the session, MAXDETACH), and C
  (TICK's `/INTERVAL`, CANCEL, `/DELAY`, the E name's abort, a
  subprocess deleted with its job), at real terminals: everything
  worked as the checklist expected. The phase is done.

## Where things stand

- The phase is done (2026-12-13).
- `COPY SYS$INPUT` in a procedure (subtask 6), a follow-up
  (DEVIATIONS.md's Phase 174 entry).
