# Phase 144 — Multiuser: interactive processes

**Status:** planned 2026-12-05. Subtask 1, the survey, reviewed by the
author on 2026-12-05 ("The review").

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 144 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, including what Phase 143 delivered, checks each requirement below
against it and against the manuals, settles the open questions, and
rewrites the requirements and subtasks as the phase's decisions before any
other work starts. Part A below is the survey; Part B, the decisions,
replaces the proposed requirements.

## Goal

A user logs in on a terminal and receives an interactive process of their
own, as VMS's job controller and LOGINOUT provide one. The process has
the account's identity, privileges, quotas, and home directory; it runs
SYS$SYLOGIN and the account's login procedure; and its DCL reads commands
from its terminal, edited by the line editor of Phase 143. LOGOUT ends the
process and frees the terminal. A lost line deletes the process and its
subprocesses. SHOW USERS lists the users.

All of it is tested on virtual lines. At this phase's end, the classic
console is still process 1 and still lends the CPU between its commands;
Phase 145 replaces that arrangement with the system loop.

## Starting point

- **Batch jobs are interactive logins with a file for a terminal.** The
  job controller creates a detached LOGINOUT process for a batch job
  (`corevms/batch.go`, `dclshell/dclbatch.go`), logged in by `BeginLogin`
  and `LogIn` (`corevms/login.go`), with SYS$LOGIN, the default
  directory, the login procedures, and LOGOUT's report.
- **A whole DCL runs in any process** (`dclshell/subcli.go`), on a
  goroutine of its own that takes turns with the engine.
- **Terminals** (Phase 141): a Terminal per device on a Line, its own
  read queue, an owner job (`Terminal.Attached`), interrupt keys noted on
  it, and a key that no AST takes left pending for the session's command
  interpreter (`Terminal.TakeInterrupt`).
- **Line editing** (Phase 143): `internal/ttline`, the active read, the
  output queue, and DCL's recall buffer.
- **Accounts** (`internal/uaf`): MAXJOBS, MAXACCTJOBS, PRCLM, LGICMD, the
  flags, and Argon2id password checks.

## Governing decisions (Phase 141)

- **Decision 4**, in part: interactive processes are created by the job
  controller, process 1, which already creates batch jobs.
- **Decision 5**: terminals are `TTcu:`, eight units to a controller,
  made at boot for the configured number of users, and a login takes the
  lowest free unit.
- **Decision 6**: authentication happens before the process exists. This
  phase starts from a `Login` that is already begun; Phase 147 does the
  checking at the connection.
- **Decision 14**: a lost connection deletes its process tree, with
  SS$_HANGUP as the final status. STOP/ID of a session's process hangs up
  its line.
- **Decision 16**: a remote login is interactive and remote
  (`PRC$M_INTER`, `JPI$_MODE`, the INTERACTIVE and REMOTE identifiers).
  Its process name is the username, or the terminal's name when that name
  is taken in the group. Both are unconfirmed, and no probe can settle
  them: the author's simh VAX permits one login, so they rest on the
  manuals' examples.

## Sources

- *VAX/VMS Internals and Data Structures*, chapter 23: unsolicited input
  and the job controller (23.1), LOGINOUT for interactive jobs (23.2.1),
  logout (23.2.3); chapter 22 for process deletion.
- The *Guide to System Security*: login classes and the identifiers.
- The *DCL Dictionary*: LOGOUT, SHOW USERS, `F$MODE`, `F$GETJPI`.
- The probes of Phase 141 ("Probes"), for the texts of a login and a
  logout at the console. A login at another terminal is settled from the
  manuals' examples, since the author's simh VAX permits one login.

Read for the survey:

- *VAX/VMS Internals and Data Structures*, sections 23.1, 23.1.1, 23.2.1,
  23.2.2, and 23.4 (the OCR text).
- The OpenVMS 7.3-1 *DCL Dictionary*: SHOW USERS (DCLII–429) and LOGOUT
  (DCLI–450).
- The OpenVMS 7.3 *System Messages and Recovery Procedures Reference
  Manual* (`OVMS_73_SYS_MES.PDF`): the LOGIN facility's messages.
- The OpenVMS VAX 6.0 *Guide to System Security*, sections 3.4 (login
  classes) and 5.4.1 (environmental identifiers).
- VSI's *OpenVMS I/O User's Reference Manual*, section 5.1.3 (dialup
  lines and hang-ups), with Phase 143's caveat that it describes VMS 8.x.
- What earlier probes already captured at the console of the author's
  VAX (OpenVMS V7.1): `testdata/uaf95/vax/terminal.log` (three logins and
  two LOGOUTs), `testdata/uaf95/vax/round3/uaf95i_uaf95_interactive.log`
  (an interactive user's F$MODE, SHOW PROCESS, and rights), and
  `testdata/bat98/vax/terminal.log` (a login after a reboot).

# Part A — The survey

## A.1 What VMS does: the Internals book

Chapter 23 of *VAX/VMS Internals and Data Structures* settles most of the
shape of an interactive login.

- **The job controller owns every unclaimed terminal** (23.1.1). Input at
  a terminal that no process owns goes to the job controller, which
  creates a process with these parameters (23.1.1): process name `_TTcu:`,
  UIC [1,4], image `SYS$SYSTEM:LOGINOUT.EXE`, SYS$INPUT, SYS$OUTPUT, and
  SYS$ERROR all `_TTcu:`, base priority DEFPRI, and all privileges.
  "All interactive jobs begin with a name indicating their input/output
  device and the image LOGINOUT."
- **LOGINOUT for an interactive job** (23.2.1) prompts for the username
  and password and checks the record. It then checks "the user or account
  job limit, the hourly restrictions, and the terminal types". If those
  pass "and the interactive job count has not been exceeded", the login
  succeeds and the announcement is written. It opens the
  process-permanent files, defines SYS$LOGIN and SYS$SCRATCH, maps the
  CLI, and sets the process's attributes from the record.
- **The process name** (23.2.1, step 10). "LOGINOUT attempts to change
  the process name from _TTcu: to the username. This attempt will fail if
  another process in the same group already has the same name. ... In the
  case of failure, the process will retain its name (_TTcu:), guaranteed
  to be unique for a given system." Phase 141's Decision 16 marked this
  rule unconfirmed; the book settles it.
- **The login procedures** (23.2.1, step 11). PROC0 is SYS$SYLOGIN's
  translation. PROC1 is LGICMD, or `LOGIN` when LGICMD is empty; `NL:`
  means none. DCL runs both before it reads its first command.
  `dclloginproc.go` already does this for process 1 and batch jobs.
- **A batch job is the same process with files** (23.2.2): no prompt, no
  announcement, different SYS$INPUT and SYS$OUTPUT, and the quotas held
  to the queue's values.
- **Logout** (23.4). LOGINOUT writes the logout message to SYS$OUTPUT,
  closes the process-permanent files, and calls `$EXIT`, which deletes
  the process.

## A.2 What VMS does: the probes already run

Earlier probes logged in at the console of the author's VAX (OpenVMS
V7.1), so the texts that Phase 141 listed as this phase's probe cases are
already captured.

- **The login text** (`testdata/uaf95/vax/terminal.log`). Before the
  `Username:` prompt the console shows SYS$ANNOUNCE (a tab, then "Welcome
  to OpenVMS (TM) VAX Operating System, Version V7.1", four trailing
  spaces) and a blank line. After the password come SYS$WELCOME (a tab and
  the same text, without the trailing spaces), the last-login lines (only
  the kinds that have happened), and the prompt. On the unlicensed system,
  `%LICENSE-I-NOLICENSE` and `%LOGIN-S-LOGOPRCON, login allowed from
  OPA0:` come between the password and SYS$WELCOME, for an account whose
  login would exceed the interactive limit.
- **LOGOUT's text**: `  UAF95        logged out at 15-NOV-2026
  17:21:19.70`, the username padded to 12. `corevms.LogoutReport` already
  writes this form.
- **The process** (`round3/uaf95i_uaf95_interactive.log`): `F$MODE()` is
  INTERACTIVE; SHOW PROCESS shows `Process name: "UAF95"`, `Terminal:
  OPA0:`, and `Devices allocated: SIMVAX$OPA0:`; the process rights are
  INTERACTIVE, LOCAL, and the account's own identifier.
- **The login process's name before the login**: an audit alarm for a
  failed login names `Process name: _OPA0:` and `Terminal name: OPA0:,
  _OPA0:`. This confirms 23.1.1's `_TTcu:`.

Not yet captured: SHOW USERS, `F$GETJPI` of CREPRC_FLAGS and JOBTYPE, and
SHOW DEVICE of an idle terminal unit (D.17).

## A.3 What VMS does: the other manuals

- **SHOW USERS** (DCL Dictionary 7.3-1). `SHOW USERS [username]`, with
  `/BATCH`, `/CLUSTER`, `/FULL`, `/HEADING`, `/INTERACTIVE`, `/NETWORK`,
  `/NODE`, `/OUTPUT`, `/PAGE`, `/SUBPROCESS`, and the paging qualifiers.
  A username is a prefix ("MAR" lists every user whose name begins with
  MAR) and takes `*` and `%`. With no match, "an informational message
  tells you that no processes were found". The example:

  ```
  OpenVMS User Processes at 12-MAY-2001 10:37 AM
  Total number of users = 4, number of processes = 14
  Username Node Interactive Subprocess Batch
  ```

  The Node column is a cluster's. Which qualifiers VMS 7.1 has, its
  heading's wording, and its column positions are the probe's to record
  (D.17).
- **LOGOUT** (DCL Dictionary). `/BRIEF` (the interactive default),
  `/FULL` (the batch default), and `/HANGUP`, which is for dialup lines.
  "If you turn the power off at your terminal or hang up your telephone
  connection without using the LOGOUT command, you remain logged in": VMS
  keeps the process of a terminal that is not a dialup line, or that has a
  virtual terminal. Phase 141's Decision 14 chose to delete it instead.
- **The LOGIN messages** (System Messages 7.3): `USEREXC, you are at
  maximum allowed processes for your user name` (MAXJOBS); `ACNTEXC, you
  are at maximum allowed processes for your account name` (MAXACCTJOBS);
  `EXQUOTA, maximum number of users exceeded - try again later` ("the
  installation-defined maximum number of users"); `LOGDISABL, logins are
  currently disabled`; `EXLICENSE` for a license's limit. Every LGI$_
  value is in `vmsdef`.
- **Login classes** (*Guide to System Security*, 3.4.1 and 5.4.1). The
  interactive classes are local, dialup, and remote, and each login gets
  the environmental identifier of its class. A remote login is one made
  over the network.
- **A hang-up** (I/O User's Reference Manual, 5.1.3.1). When a line hangs
  up, "all enabled Ctrl/Y and out-of-band ASTs are delivered; the Ctrl/Y
  AST P2 argument is overwritten with SS$_HANGUP. The I/O operation in
  progress is canceled, and the status value SS$_HANGUP is returned in the
  I/O status block. DCL is responsible for process deletion after Ctrl/Y
  is delivered. If the process is suspended, DCL cannot run, and therefore
  deletion cannot occur, until the process is resumed." Phase 143's
  Decision 8 completed a `$QIO` read at a hang-up with SS$_ABORT, for want
  of this rule.

## A.4 The batch job's path, and what an interactive login shares

`System.settleJobs` starts a job through `startBatchJob`
(`corevms/batch.go`), from process 1, the job controller:

1. `BeginLogin(user, false)` checks the account (`LoginRecord`: there, not
   DISUSER, CLI DCL), collects its identifiers, and notes the login's time
   in the record. A refusal ends the job with the LoginError's status.
2. `CreateProcess` with `jobController: true`: a detached process running
   LOGINOUT, with its UIC, name `BATCH_n`, `PRC$M_BATCH`, and SYS$INPUT and
   SYS$OUTPUT set. No privilege is asked of process 1, and the quotas are
   what the request asks.
3. `child.LogIn(l)` gives it the account's identity, privileges, quotas,
   rights (BATCH and the held identifiers), and login time.
4. The queue's priority and CPU limit are laid over the account's.
5. `child.Startup.CLI` is a `CLIStartup{Login: true, Batch: ...}`, which
   carries LGICMD and the home device and directory to DCL.

Steps 1 to 3 and the CLI hand-off are what an interactive login needs as
well. Step 4 and the `System.batch` bookkeeping are the batch job's own.

**Findings.**

- **The new process takes its creator's Terminal.** `newDetachedProcess`
  passes `env.terminal`, so a batch job's process holds process 1's
  console Terminal although its `Process.Terminal` is empty and its
  SYS$INPUT is a file. Nothing reads through it today. An interactive
  process needs a Terminal of its own, which it must own
  (`Terminal.owner`), so `CreateProcess` needs a way to be given one.
- **The rights.** `LogIn` gives an interactive login `interactiveRights`
  (INTERACTIVE and LOCAL) and any other `batchRights`. A remote login
  needs INTERACTIVE and REMOTE (Decision 16), so the login needs a class,
  not a bit.
- **The process name.** `LogIn` sets the name to the username without
  asking whether that name is taken in the group (step 10 of A.1).
  `startBatchJob` then overwrites it with `BATCH_n`.
- **Nothing counts jobs.** MAXJOBS and MAXACCTJOBS are kept in the record
  and reported by `$GETJPI`, but nothing enforces them. There is no
  interactive limit at all (no IJOBLIM, no SET LOGINS).

## A.5 The session's DCL

A LOGINOUT process runs the whole DCL (`dclshell/subcli.go`) on a
goroutine of its own. Most of what an interactive session needs is
already there:

- `OpenCommandInput` gives a LOGINOUT CLI whose SYS$INPUT is a terminal a
  `terminalInput`. Its reads go through the Terminal (`ReadLineWith`, with
  DCL's recall buffer), and so through a driven Terminal's editor (Phase
  143). Command lines ending in a hyphen continue.
- A login CLI that reads a terminal does not verify its commands, and its
  LOGOUT writes the brief report (`subcli.go`'s cliCommand: `LogoutReport`
  with interactive true).
- `processOneCommands` (ASM, DEBUG, INITIALIZE/MEMORY, INITIALIZE/VAX, SET
  QUANTUM) are refused in any DCL but process 1's, with VAX_NOTSUBPROC.

What is missing:

- **No banner, no home, no login procedures.** Only a batch CLI
  (`runBatch`) sets the login directory and runs `RunLoginProcedures`. A
  CLI that reads a terminal does neither, and writes no welcome or
  last-login lines.
- **The prompt.** `SET PROMPT` writes `vax.console.prompt`, govax's
  configuration, whichever DCL gives it. In a subprocess's DCL it changes
  process 1's prompt and later sessions', and not its own (`Prompt` returns
  `cli.prompt` there). This is finding 12 of Phase 141.
- **Single-console assumptions in DCL.** `attachedCLI` finds the process
  the terminal is attached to through `ProcessOne().Attached()`, and
  `HandleAttention` returns false for any terminal but the console's. Both
  assume one job at a terminal.
- **The four items "left for DCL on a driven terminal"** (DEVIATIONS.md,
  Phase 143): the re-prompt after an escape sequence that is no editing
  key, recall with line editing off, RECALL's message for no match, and
  Ctrl/Z after text. Phase 143 gave them to Phase 145, when the console
  becomes driven. A session on a driven virtual line is the first DCL to
  read a driven terminal, in this phase.

## A.6 Terminals and their units

- A Terminal is made with its Line (`NewTerminalOn`) and entered in the
  System's table by device name (`AddTerminal`). A channel to a terminal
  device that has no Terminal is offline (Phase 141, subtask 4).
- In single-user govax the console is TTA0, and STARTUP.COM defines its
  device record (`define/device tta0`). `SetConsoleDevice` can name it
  OPA0, as Phase 145 will; Phase 141's tests boot it so.
- Phase 141's Decision 5 makes the user terminals `TTcu:`, eight units to
  a controller, made at boot for the configured number of users. In this
  phase the classic console is still process 1. If it is TTA0, the user
  terminals cannot start at TTA0.
- A process's `Terminal` field, which JPI$_TERMINAL and SHOW PROCESS
  report, comes from its Terminal when the Environment is made. A process
  that `$CREPRC` made has none.
- The terminal is not allocated to the process: VMS's SHOW PROCESS listed
  `Devices allocated: SIMVAX$OPA0:` (A.2).

## A.7 Interrupt keys

Phase 141 left a key that no AST takes pending on the Terminal
(`TakeInterrupt`), for the session's command interpreter. Phase 143's
`offerInterrupts` ignores such a key, unechoed, at a driven terminal with
no attached process, and otherwise runs `drivenInterrupt`. What reaches
process 1's DCL today is `Interpreter.HandleAttention`, through the
machine's hook. Its tests of "the attached process" and "Ctrl/Y enabled"
are made against process 1's job and the console's Shell (A.5). Ctrl/T's
SET CONTROL=T reaches `Terminal.SetControlT` only from a driven terminal's
DCL, which no DCL was until now.

## A.8 Limits

- **The process table** holds 255 processes (`proctable.go`); a full table
  is SS$_NOSLOT from `CreateProcess`.
- **The S0 pool**: with STARTUP.COM's sizes, 34 processes fit beside
  process 1, or about 69 with paging on (`s0pool.go`). A process that does
  not fit is SS$_NOSLOT too (`buildProcessMemory`). Phase 145 checks the
  user limit against it at boot (finding 19).
- **The user limit** has no home until Phase 145's
  `vax.multiuser.maxusers`, and Phase 150's SET LOGINS/INTERACTIVE changes
  it. On VMS the limit is the SYSGEN parameter IJOBLIM, which SET LOGINS
  sets (the probe's log: "%SET-I-INTSET, login interactive limit = 64,
  current interactive value = 0"). SYI$_IJOBLIM is in `vmsdef`.
- **MAXJOBS and MAXACCTJOBS** (A.4). The AUTHORIZE utility's description
  of MAXJOBS, which is not among the manuals at hand, is the most
  interactive, batch, detached, and network processes the user may have
  at once, 0 being no limit; MAXACCTJOBS is the same across every user
  with the account name. Subprocesses count against PRCLM instead.

## A.9 Logout and hang-up

- **Logout.** LOGOUT in a LOGINOUT CLI already writes the report and ends
  the process. `DeleteProcess` deletes its subprocesses first and then
  clears `Terminal.owner` (`delete.go`). Nothing takes the Terminal out of
  the table, and nothing tells the line that the session is over.
- **Hang-up.** A line's hang-up ends the Terminal's reads: the line reads
  end of file, and a driven Terminal's armed read ends (a `$QIO` read with
  SS$_ABORT). Nothing deletes the process. A subprocess's DCL that reads
  end of file logs out, so a session on a line that hangs up at its prompt
  would log out with LOGOUT's report, not be deleted with SS$_HANGUP.
- **The process tree.** `markForDeletion` of a job's master deletes its
  subprocesses first (`awaitSubprocesses`), so deleting the tree needs no
  new mechanism.

## A.10 The process's attributes

`jobMode` (JPI$_MODE, F$MODE) and `jobType` (JPI$_JOBTYPE) say
INTERACTIVE and LOCAL only for process 1's job (`inConsoleJob`); every
other job that is not batch is OTHER and DETACHED. `CreateFlags` has no
`PRC$M_INTER`. The rights are A.4's. JPI$_TERMINAL is the process's
`Terminal` field (A.6). All of these must follow the process's own login
(finding 23 of Phase 141).

## A.11 The test harness

Phase 141's Decision 2 has multiuser tests run on virtual lines, on the
instruction-count clock, each line fed when the machine is idle. In this
phase process 1 is still the classic console, and the machine runs only
while process 1 lends the CPU (`dclshell/dcllend.go`): between its
commands, while its prompt waits (`LendWhileReading`), and in WAIT. A
harness can therefore run the machine by having process 1 lend the CPU
until the scripts are done, which is what Phase 145's system loop replaces.
Phase 143 gave driven virtual lines (`DrivenVirtualLine`), whose keys are
edited by the Terminal, and whose output can be taken as a transcript.

## A.12 What the probe found (subtask 2)

The probe (`testdata/usr144`, README.md) ran at the console of the
author's VAX (OpenVMS V7.1) on 2026-12-05; its log is
`vax/usr144.log`, and `vax/terminal.log` holds SHOW USERS, LOGOUT/FULL,
and a fresh login. The status hex in the log is meaningless
(`%X7FFEC964`; Phase 139 found why), but the message text after it is
right. The SET PROCESS/NAME cases show `%CLI-S-NORMAL` for every status
because the CALL that prints it resets `$STATUS`; their messages are
what count.

- **SHOW USERS** (cases U01–U18 and the terminal log). The heading is
  `      OpenVMS User Processes at  5-DEC-2026 22:07:47.67`, then `    Total
  number of users = 1,  number of processes = 1`, a blank line, and the
  column line ` Username     Interactive  Subprocess   Batch`. A count of 0
  is left blank, and a kind that a qualifier leaves out is `-`.
  Detached processes, the system's, are never counted. `/INTERACTIVE`
  counted the subprocess too (2 processes), while `/SUBPROCESS` and
  `/BATCH` count only their own kind. `/NOINTERACTIVE/NOSUBPROCESS` adds
  `Network` and `Detached` to the column line. `/NETWORK`, with no
  network users, shows the two heading lines and nothing else.
  `/NOHEADING` shows the user lines alone. A name, a prefix (`SYS`),
  and wildcards (`S%S*`) all match. No match gives `%SHOW-I-NOSUCHUSER,
  no processes found for user NOBODY` (status %X1078802B). `/NODE` and
  `/CLUSTER` change nothing on a single node. `/FULL`'s column line is
  ` Username Process Name    PID     Terminal`, one line per process,
  sorted by process name, with `OPA0:`, `(Batch)`, or `(subprocess of
  00000116)` in the terminal column. The exact spacing is in the log.
- **The processes** (J01, S03, S04). The console's interactive process
  has MODE INTERACTIVE, JOBTYPE 3 (LOCAL), CREPRC_FLAGS %X400
  (`PRC$M_INTER` alone), and TERMINAL `OPA0:`. A subprocess has
  INTERACTIVE and 3, its master's, and CREPRC_FLAGS %X1000
  (`PRC$M_CLISPEC`); its rights are its owner's. A batch job's process
  has BATCH, 2, and %X10. Every detached system process has OTHER and 0.
  A subprocess spawned with `/INPUT=NL:` has an empty TERMINAL, and SHOW
  PROCESS shows `Terminal:` with nothing after it; govax gives its
  owner's terminal. SHOW SYSTEM marks a subprocess `S` and a batch
  process `B` after the Pages column.
- **The limit** (J02, J03). `F$GETSYI("IJOBLIM")` is 64, and SET LOGINS
  with no qualifier writes `%SET-I-INTSET, login interactive limit = 64,
  current interactive value = 1`.
- **SET PROCESS/NAME** (N01–N13). An unquoted name is uppercased, and a
  quoted one keeps its case and spaces. A name taken in the group
  (another process's, or SWAPPER's) gives `%SET-E-NOTSET, error modifying
  process name` and `-SYSTEM-F-DUPLNAM, duplicate name`. A name of 16
  characters, or an empty one, gives NOTSET and `-SYSTEM-F-IVLOGNAM,
  invalid logical name`. `/NAME` with no value is `%DCL-W-VALREQ`. With
  a process named, or with `/IDENTIFICATION`, it is `%SET-F-OWNPROC, the
  NAME qualifier is only valid for your own process`. The name `_OPA0:`
  is accepted.
- **The terminals** (D01–D04). The VAX has 32 units, TTA0 to TTD7, four
  controllers of eight. SHOW DEVICE T lists each as `TTA0:  Online  0`.
  An idle unit has no owner PID, a reference count of 0, AVL true, ALL
  false, owner UIC [SYSTEM], DEVTYPE 0 (unknown) with a buffer size of
  80, DEVCHAR %X0C040007, DEVDEPEND %X180012A0, and DEVDEPEND2
  %X00001002. The console OPA0: has its process's PID, a reference count
  of 2, and type VT100. It shows under SHOW PROCESS's "Devices allocated"
  though its ALL is false: that list is the devices the process owns.
  SHOW DEVICE/FULL OPA0:'s text is in the log. D04 found no idle unit,
  because an idle unit's PID is "" and not 00000000, so no idle unit's
  /FULL text was captured.
- **The login and logout** (terminal log). As A.2, with one more rule:
  the last-login line pads a one-digit day with a space (`Saturday,
  5-DEC-2026 22:02`), where govax writes `05-DEC`. LOGOUT/FULL at a
  terminal writes the accounting block as a batch job's does (`Peak page
  file size`).
- **The end of the run.** The run's DELETE/QUEUE failed (QUENOTSTOP),
  because STOP/QUEUE/NEXT had not yet stopped the queue. `USR144_Q` may
  be left on the VAX (README.md).

# Part B — Decisions

Reviewed by the author on 2026-12-05 (see "The review"). "D.n", here
and in Part A, names decision n. "Unconfirmed" marks a rule that no
manual or probe settles; each becomes an entry in DEVIATIONS.md when the
subtask that implements it lands. "From the manuals' examples" marks a
rule that rests on a manual's example and no probe.

1. **`System.StartInteractive`** (A.1, A.4). It takes a Terminal, a begun
   `Login`, and the login's class (D.9), and does what the job controller
   and LOGINOUT do between them:

   - checks the limits (D.6); a refusal is a `LoginError`, and no process
     is made;
   - creates, from the job controller (process 1), a detached process
     running LOGINOUT, on the Terminal, with SYS$INPUT, SYS$OUTPUT, and
     SYS$ERROR the terminal (`_TTcu:`), its UIC the account's, and
     `PRC$M_INTER` (D.9);
   - logs it in (`LogIn`), and names it (D.10);
   - starts its CLI with `CLIStartup{Login: true, Interactive: ...}`,
     which carries what the session's DCL does first (D.3);
   - returns the process, or the refusal.

   The batch job's path and this one share one function,
   `jobController.startLogin(req, login)` (working name): `CreateProcess`
   as the job controller, `LogIn`, and the name. `CreateRequest` gains an
   unexported `terminal`, the Terminal the new process is on and its job
   owns; nil keeps today's behavior, the creator's Terminal, so batch jobs
   do not change (A.4's first finding is logged, not fixed: changing it
   could move a batch oracle for no gain). The caller, the harness now and
   the SSH listener in Phase 147, writes a refusal's message to the line
   and hangs it up.

2. **Terminal units** (open question 1, A.6). The System keeps a list of
   terminal units, `TTcu`, eight to a controller, made when the user limit
   is set (`System.SetInteractiveLimit`, D.6): a device record for each,
   of class terminal and type VT100 as the console's, owner [1,4], so that
   SHOW DEVICE and `$GETDVI` list them from the start, as VMS lists the
   lines of a DZ11. The Terminal object is made at login, on the
   connection's Line, and leaves the table when the session ends; a unit
   without one is offline to `$ASSIGN`, as Phase 141 decided. A login takes
   the lowest unit whose name has no Terminal and is not the console's.
   While the classic console is TTA0, the harness boots it as OPA0, as
   Phase 145 will, so the users' units start at TTA0. An idle unit's
   record is the probe's (A.12): SHOW DEVICE shows it `Online`, with no
   owner, a reference count of 0, DEVTYPE 0, a buffer size of 80, and
   VMS's DEVCHAR, DEVDEPEND, and DEVDEPEND2. A session's unit takes its
   Terminal's characteristics and type at login, its owner PID is the
   session's master, and its reference count counts the channels.

3. **The session's DCL start** (A.1, A.2, A.5). A LOGINOUT CLI started
   with `CLIStartup.Interactive` does, in order:

   - writes SYS$WELCOME (D.4) and the last-login lines
     (`LastLogin.LastLoginText`), as the probe's console showed them,
     with a one-digit day padded by a space (A.12), which fixes the line
     process 1 writes today too. No SYS$ANNOUNCE: that text precedes the `Username:` prompt, which an SSH
     login does not have (Phase 147 may show it as the SSH banner);
   - sets SYS$LOGIN, SYS$LOGIN_DEVICE, SYS$SCRATCH, SYS$DISK, and the
     default directory from the record (`setLoginDirectory`, as
     `runBatch` does);
   - leaves Ctrl/Y on and Ctrl/T off, as a LOGINOUT process's DCL starts
     today;
   - runs the login procedures (`RunLoginProcedures`: SYLOGIN, then LGICMD
     or LOGIN.COM, with `NL:` for none);
   - reads commands from the terminal, through the driven Terminal's
     editor, with the session's recall buffer, as a subprocess's DCL
     already does.

   `runBatch`'s first steps and this start become one routine, so the two
   kinds of login cannot drift apart.

4. **The welcome text** (open question 2). If SYS$WELCOME translates, its
   value is written (VMS also lets it name a file with `@`; govax takes
   the file form too, unconfirmed). Otherwise govax writes a tab and
   `Welcome to GOVAX 1.1-1338 Emulating OpenVMS 7.1`, the version being
   govax's build version (`cmd/govax/tools/buildver.txt`), which names no
   trademark (the author's choice, the review, question 1). The tab and
   the line's place follow the probe's console (A.2).

5. **The session's prompt** (A.5). SET PROMPT in any DCL but process 1's
   sets that Shell's prompt only, and writes no configuration. Process 1's
   SET PROMPT is unchanged. This changes a subprocess's SET PROMPT in
   single-user govax, which today changes the console's prompt instead of
   its own: a defect, fixed and logged.

6. **Limits** (A.8). `StartInteractive` refuses, in this order:

   | Check | Message | Source |
   |---|---|---|
   | The interactive limit: interactive jobs, not counting the console's, at `System.InteractiveLimit` | `%LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later` | System Messages; the limit is IJOBLIM's role |
   | MAXJOBS: the account's jobs (interactive, batch, and detached masters of its username) at the record's MAXJOBS, if not 0 | `%LOGIN-F-USEREXC, you are at maximum allowed processes for your user name` | System Messages; what counts, unconfirmed (A.8) |
   | MAXACCTJOBS: the same across the account name | `%LOGIN-F-ACNTEXC, you are at maximum allowed processes for your account name` | System Messages; unconfirmed (A.8) |
   | No free unit | EXQUOTA, as for the limit | govax's choice |
   | The process table or the S0 pool full (`CreateProcess`'s SS$_NOSLOT) | `%SYSTEM-F-NOSLOT, no PCB available` | govax's choice: VMS's job controller would fail the same `$CREPRC` |

   The LOGIN messages' texts are the manual's, carried by `LoginError` as
   DISUSER's is (`vmsdef` has their values but not their texts).
   `System.SetInteractiveLimit(n)` holds the limit, 8 by default as Phase
   141's review set it, until Phase 145 reads `vax.multiuser.maxusers` and
   Phase 150's SET LOGINS/INTERACTIVE changes it; F$GETSYI("IJOBLIM")
   reports it (VMS's default is 64, A.12; govax keeps the author's 8).
   The console's login is never refused by the limit (VMS's LOGOPRCON,
   A.2). Batch jobs keep their own limits and are not refused by
   MAXJOBS in this phase (unconfirmed whether VMS's job controller holds a
   batch job for it).

7. **Interrupt keys** (A.7). `HandleAttention` and the Ctrl/Y tests of
   DCL work per terminal: the process a terminal is attached to is found
   through that terminal's owner job (`Terminal.Attached`), and the Shell
   asked is that process's. A key that no AST takes and that is left
   pending on a session's Terminal is taken by that session's DCL
   (`TakeInterrupt`) and acted on as process 1's DCL acts on one: the
   Ctrl/Y level in a procedure, an interrupted image, a WAIT ended, and
   nothing after SET NOCONTROL=Y. Ctrl/C is Ctrl/Y when no Ctrl/C AST
   takes it. SET CONTROL=T in a session's DCL reaches its Terminal's
   `SetControlT`, so Ctrl/T is routed (its status line stays Phase 150's).
   Process 1's path does not change.

8. **The four driven-terminal items** (A.5) are taken in this phase, as
   subtask 6 (agreed on review, question 3): the session's DCL is the first to
   read a driven terminal. Phase 145 inherits the result for the console.

9. **The login's class and the process's attributes** (A.3, A.10). A
   `Login` gains a class: local, remote, batch (and, for completeness,
   dialup and network, unused). It decides:

   | Class | Rights | JPI$_JOBTYPE | JPI$_MODE, F$MODE |
   |---|---|---|---|
   | Local (process 1, the console) | INTERACTIVE, LOCAL | LOCAL | INTERACTIVE |
   | Remote (a virtual line, SSH) | INTERACTIVE, REMOTE | REMOTE | INTERACTIVE |
   | Batch | BATCH | BATCH | BATCH |

   The class is the job's, so a subprocess of a session has its master's
   mode and job type, as a subprocess of process 1's job has today. A
   detached process that `$CREPRC` made keeps OTHER and DETACHED. An
   interactive master's CREPRC_FLAGS are `PRC$M_INTER` alone, %X400
   (confirmed, A.12). A subprocess's are `PRC$M_CLISPEC`, %X1000, where
   govax gives 0 today: corrected in subtask 11, a single-user change
   that the probe confirms. JPI$_TERMINAL and SHOW PROCESS's `Terminal:`
   are the unit (`TTA0:`). The unit's owner is the session's master, so
   SHOW PROCESS lists it under "Devices allocated", as VMS's did (A.12).
   A subprocess's empty TERMINAL (A.12) was seen only for one spawned
   with `/INPUT=NL:`; govax keeps its owner's terminal, logged as
   unconfirmed. A
   virtual line is remote because SSH will be; the class is
   `StartInteractive`'s parameter, so a test may log a local one in.

10. **The process name** (A.1, step 10). The username, unless a process in
    the account's UIC group already has that name; then `_TTcu:`, the
    unit's name with its underscore and colon. From the Internals book,
    no longer unconfirmed; Decision 16's "terminal's name" was this.

    **SET PROCESS/NAME=string** (added on review): "Changes the name of
    the current process to a string of 1 to 15 characters" (DCL
    Dictionary, SET PROCESS), through `$SETPRN`'s code, which already
    refuses a name another process in the group has (SS$_DUPLNAM) and one
    of 0 or more than 15 characters (SS$_IVLOGNAM). A session's LOGIN.COM
    can then name its process, as VMS users often do. govax's SET PROCESS
    has a process-name parameter, /IDENTIFICATION, /PRIVILEGES,
    /PRIORITY, /SUSPEND, and /RESUME, but no /NAME. It is added to
    `console.dcl` for every DCL, process 1's too, with the probe's rules
    and messages (A.12): an unquoted name uppercased; NOTSET with
    DUPLNAM, or with IVLOGNAM for an empty name or one over 15
    characters; VALREQ with no value; and `%SET-F-OWNPROC` with a process
    name or `/IDENTIFICATION`.

11. **What only process 1 may do** (open question 4). A session's DCL
    refuses `processOneCommands` with VAX_NOTSUBPROC, as a subprocess's
    DCL does now. The rest of the console's machine and host commands
    stay open to it until Phase 146's audit. Sessions in this phase run
    only on test lines, so nothing is exposed.

12. **Logout** (A.9). The session's LOGOUT writes the brief report
    (`/FULL` the accounting too) and ends the process, as a LOGINOUT CLI
    does now. When the job's master is deleted, however it ends, the job
    controller's part (`completeInteractive`, as `completeBatchJob` is
    batch's) takes the Terminal out of the table, deallocates the unit,
    and hangs up the line, so the connection closes. The unit is free for
    the next login at once (VMS keeps a dialup line unavailable for 2
    seconds; govax does not).

13. **Hang-up** (A.3, A.9). When a session's line hangs up:

    - Ctrl/Y ASTs enabled on channels to the terminal are delivered with
      SS$_HANGUP as their P2 argument, and out-of-band ASTs are delivered
      (I/O manual 5.1.3.1);
    - every `$QIO` in progress on the terminal completes with SS$_HANGUP,
      in place of Phase 143's SS$_ABORT (Decision 8 there), and the
      other read paths see the end of the input;
    - the job's master is marked for deletion with final status SS$_HANGUP,
      which deletes the tree (`awaitSubprocesses`). VMS has DCL do this
      after the Ctrl/Y; govax's System does it at once, since govax's DCL
      is its own. A suspended process is deleted too, where VMS waits for
      a resume (govax's choice, agreed on review, question 4; logged);
    - no LOGOUT report is written: the line has gone.

    STOP/ID of a session's master, or a STOP of it by any means, is the
    process's deletion, which hangs up the line by Decision 12. A hang-up
    on the classic console (process 1's terminal) keeps today's behavior.

14. **SHOW USERS** (A.3, A.12). `SHOW USERS [username]` with `/BATCH`,
    `/INTERACTIVE`, `/SUBPROCESS`, `/NETWORK`, `/HEADING`, `/OUTPUT`,
    `/NODE` and `/CLUSTER` (accepted, the local node), and `/FULL`, in
    the probe's form, byte for byte (A.12). `/FULL` moves here from Phase
    150, since the probe captured it. `/PAGE` stays Phase 150's. A user's
    counts are its processes by kind: interactive masters, subprocesses,
    and batch masters. Detached processes are never listed (confirmed).
    The rules for the qualifiers, a blank for 0 and `-` for a kind left
    out, the extra columns of `/NOINTERACTIVE/NOSUBPROCESS`, and
    `/INTERACTIVE` counting subprocesses, are the probe's. Whether
    `/INTERACTIVE` counts every subprocess, or only those of interactive
    jobs, is unconfirmed: govax counts those of interactive jobs.

15. **The test harness, `internal/multitest`** (A.11). A package whose
    `New(t, Options)` boots a console with process 1 on OPA0, a
    configurable interactive limit, and a set of accounts (a test's own
    SYSUAF), and whose `Line(username)` logs a user in on a new driven
    virtual line (`BeginLogin`, then `StartInteractive`). A line is given
    a script: steps of keys to type, each sent when that line's terminal
    has an armed read and every process waits, so runs are the same on
    the instruction-count clock. `Run` has process 1 lend the CPU (an
    exported `LendUntil(over)` over `lendCPU`) until every script is done
    and its session has logged out or hung up, or an instruction budget
    runs out (the test fails). Each line keeps its transcript, the bytes
    it received. The harness's tests run under `go test -race`.

16. **Single-user govax** keeps every oracle as it is. The changes that
    reach it are D.5 (a subprocess's SET PROMPT), D.3's padded day in the
    last-login line, D.9's subprocess CREPRC_FLAGS, SET PROCESS/NAME and
    SHOW USERS (new commands), and D.7's restructuring of HandleAttention,
    whose single-console behavior the existing Ctrl/Y tests hold.

17. **The probe** (A.2, D.2, D.9, D.10, D.14). One console session on
    the author's VAX, early, as subtask 2, so that the phase can go on
    unattended after it (the review, question 2):
    SHOW USERS, with `/INTERACTIVE`, `/SUBPROCESS` while a SPAWN/NOWAIT
    runs, `/BATCH`, a username that matches and one that does not, and
    `/FULL` for Phase 150; `F$GETJPI("","CREPRC_FLAGS")`, `"JOBTYPE"`,
    `"TERMINAL"`, `"PRCNAM"`, and `"MODE"`, at the console and in a
    spawned subprocess; `F$GETSYI("IJOBLIM")`; SHOW DEVICE TT and SHOW
    DEVICE/FULL of an idle terminal unit, if the simh VAX has one (its DZ
    lines); SET PROCESS/NAME to a new name, to the name of a subprocess
    that SPAWN/NOWAIT/PROCESS= made, to a 16-character name, and to "",
    each followed by `F$GETJPI("","PRCNAM")` and `$STATUS`, and SHOW
    PROCESS after the rename. The login and logout texts need no new run
    (A.2).

## Answers to the open questions

1. **Terminal units.** Device records for every unit are made when the
   user limit is set; the Terminal object is made at login and removed at
   logout (D.2). SHOW DEVICE lists an idle unit from its record; the
   probe records VMS's line for one.
2. **The welcome text.** SYS$WELCOME if it is defined, otherwise VMS's
   line with govax's version (D.4). SYS$ANNOUNCE belongs before the
   `Username:` prompt, which an SSH login lacks.
3. **LOGINOUT's part and DCL's.** LOGINOUT's: the limits, the process,
   its identity, rights, class, and name (`StartInteractive`, D.1).
   DCL's: SYS$WELCOME, SYS$LOGIN and the default directory,
   the last-login lines, the login procedures, and LOGOUT's report (D.3).
   The welcome and the last-login lines are written by the CLI at its
   start, though VMS's LOGINOUT writes them, since the CLI writes the
   process's first output; no program can tell the difference.
4. **Process 1's commands.** Refused, as in a subprocess (D.11).

## The review (2026-12-05)

The author answered the four questions and added one item:

1. **The welcome line**: not VMS's, which names a trademark, but
   `Welcome to GOVAX <version> Emulating OpenVMS 7.1` (D.4).
2. **The probe**: yes, early in the phase, so that the author can then
   direct the rest of the phase to be finished unattended. It is subtask
   2 (D.17).
3. **The four driven-terminal items**: taken here (D.8, subtask 6).
4. **A suspended process at a hang-up**: deleted at once (D.13).
5. **SET PROCESS/NAME** (added): an interactive user names the process in
   LOGIN.COM, which is common practice. Added to D.10, subtask 11, and the
   probe.

## Subtasks

Rewritten by the survey and the review (2026-12-05); "D.n" is Part B's
decision n. After subtask 2 nothing waits on the author but the
hands-on checks.

1. **Survey.** Read the batch job's path, `login.go`, `subcli.go`, and
   what Phases 141 and 143 left. Decide where terminal units are made
   (at boot, or on demand) and where the user limit lives until Phase
   145's configuration keys exist. Settle the open questions. Rewrite the
   requirements as decisions, with unconfirmed rules marked. The author
   reviews the result. (done 2026-12-05)
2. **Probe** (D.17). The procedure and README in `testdata/usr144`, for
   one console session on the author's VAX; the
   author runs it and returns the log. Its findings are written into D.2,
   D.9, D.10, and D.14 before the subtasks that use them. (done
   2026-12-05)
3. **The test harness** (D.15). `internal/multitest`: process 1 on OPA0,
   driven virtual lines, scripts fed when the machine is idle,
   `LendUntil`, an instruction budget, and a transcript per line. Its own
   tests drive a LOGINOUT process that a test hook creates on a line,
   until subtask 4 gives `Line(username)`. `go test -race`. (done
   2026-12-05)
4. **`StartInteractive`** (D.1, D.2, D.10). The terminal units and their
   device records; the detached LOGINOUT process on its Terminal, owned
   by its job; the path shared with batch jobs; the process name; the
   harness's `Line(username)`. (done 2026-12-05)
5. **The CLI's interactive start** (D.3, D.4, D.5). SYS$WELCOME and the
   last-login lines, SYS$LOGIN and the default directory, the login
   procedures, commands from the terminal through the line editor, one
   routine with `runBatch`'s start; the session's prompt. (done
   2026-12-05)
6. **DCL on a driven terminal** (D.8). The four items DEVIATIONS.md left
   for it: the re-prompt after an escape sequence that is no editing key,
   recall with line editing off, RECALL's no-match message, and Ctrl/Z
   after text, each checked against the probe of Phase 143. (done
   2026-12-05)
7. **Interrupt keys in the session** (D.7). HandleAttention per terminal;
   the pending key taken by the session's DCL: the Ctrl/Y level, an
   interrupted image, Ctrl/C, SET NOCONTROL; SET CONTROL=T reaching the
   Terminal. (done
   2026-12-05)
8. **Limits** (D.6). `SetInteractiveLimit`, F$GETSYI("IJOBLIM"), and each
   refusal with its message and a test. (done 2026-12-05)
9. **Logout** (D.12). The job controller's part of the session's end: the
   Terminal out of the table, the unit deallocated, the line hung up. (done 2026-12-05)
10. **Hang-up** (D.13). The ASTs with SS$_HANGUP, `$QIO`s completed with
    SS$_HANGUP, the tree deleted with SS$_HANGUP; STOP/ID hanging up the
    line. (done 2026-12-05)
11. **The login's class, the process's attributes, and SET PROCESS/NAME**
    (D.9, D.10). The class on `Login` and the job; rights, JPI$_MODE,
    F$MODE, JPI$_JOBTYPE, `PRC$M_INTER`, JPI$_TERMINAL, and the terminal
    allocated; SET PROCESS/NAME in `console.dcl`, HELP, and a test of a
    LOGIN.COM that renames its session. (done 2026-12-05)
12. **SHOW USERS** (D.14), with `/FULL`, in the probe's form, in
    `console.dcl` and HELP, held to the probe's log by an oracle test. (done 2026-12-05)
13. **Documents.** VAX-VMS-INTERNALS.md (interactive jobs), USERS-GUIDE.md
    (SHOW USERS, SET PROCESS/NAME, LOGOUT at a remote terminal), HELP, and
    DEVIATIONS.md for each unconfirmed rule. Each follows
    `docs/planning/STYLE-GUIDE.md`. (done 2026-12-05)

## Tests

- Two users on virtual lines, with the classic console still process 1:
  each logs in, runs commands, and logs out, in interleaved order.
- A user who computes while another types: the typing user's prompt
  comes back within a bounded number of instructions.
- Each refusal of D.6.
- A hang-up in the middle of a command, and in the middle of an image's
  `$QIO` read; the process tree is gone afterward, and the read's IOSB
  holds SS$_HANGUP.
- A second login of one account: its process is named `_TTcu:`.
- A logout followed by a new login on the same unit.
- A LOGIN.COM that gives SET PROCESS/NAME, and one whose name is taken.
- `go test -race` on the harness.

## Probes

The author's simh VAX permits one login at a time (Phase 141, "Probes"),
so this phase's rules come from two places.

**From one console session on VMS:** the text from a login to the first
prompt, and LOGOUT's text; SHOW USERS with one user; `F$MODE()` and
`F$GETJPI` of TERMINAL, MODE, and the rights at the console. The survey
found the login and logout texts, `F$MODE()`, SHOW PROCESS, and the
rights already captured by earlier probes (A.2); subtask 2 runs the rest
(D.17).

**From the manuals' examples only:** a login at a terminal that is not the
console; a second login of the same account and its process name
(Decision 16); a login refused by MAXJOBS or MAXACCTJOBS; `F$MODE()`,
`F$GETJPI`, and the identifiers of a remote, interactive login; what a
process receives when its terminal hangs up. The survey (subtask 1) finds
each example, cites it in this doc, and marks the rule "from the manuals'
examples". It found more than examples: the Internals book settles the
process name (A.1), and the I/O User's Reference Manual what a hang-up
delivers (A.3). What rests on no source is marked unconfirmed in Part B. Where no example settles a rule, govax makes a reasonable
choice and logs it as unconfirmed. Each such rule is listed in
DEVIATIONS.md.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- The look of a login and LOGOUT on a virtual line's transcript, compared with what the author remembers of VMS, where the manuals' examples leave doubt.

The checklist, given to the author at the phase's end (2026-12-05):

1. **A session's transcript.** Run
   `MULTITEST_TRANSCRIPT=1 go test ./internal/multitest -run TestShowTranscript -v`.
   It prints ALICE's terminal: the welcome, SHOW USERS, SHOW PROCESS (with
   "Devices allocated"), SHOW USERS/FULL, and LOGOUT/FULL. Compare its
   look with a VMS session, where the probe could not show a second user.
2. **At your own console** (single-user govax, a scratch volume):
   `SHOW USERS`, `SHOW USERS/FULL`, `SHOW USERS SYS`, `SHOW USERS NOBODY`
   (`%SHOW-I-NOSUCHUSER`), and the same with a `SPAWN/NOWAIT ... WAIT
   00:01:00` running. The counts and columns should match VMS 7.1's.
3. **SET PROCESS/NAME** at the console: a new name, a quoted mixed-case
   one, one of 16 characters, and a LOGIN.COM that runs HELP SET PROCESS's
   third example; then `SET PROCESS/NAME=SYSTEM` to restore it.
4. **SHOW PROCESS** at the console: "Devices allocated" lists `OPA0:` (or
   `TTA0:`). Its node is govax's node name, as in `F$GETDVI`'s
   FULLDEVNAM, while the heading's node is the host's name, as before;
   say whether that difference bothers you.
5. **A subprocess's attributes**: `SPAWN WRITE SYS$OUTPUT
   F$GETJPI("","CREPRC_FLAGS")` shows 4096 (%X1000).

## Out of scope

- The SSH connection and the password check (Phase 147).
- The system loop and the console as a session (Phase 145).
- SHOW USERS/PAGE and broadcasts to a user's terminal (Phase 150).

## Where things stand

The phase is done (2026-12-05): subtasks 1 to 13. A user logged in at a
terminal of their own gets a process from the job controller, with the
welcome, the login procedures, and DCL reading the terminal. Logins are
held to the limits. A logout frees the unit and hangs up the line, and a
hang-up ends the session. A login is local or remote, with the rights,
mode, and job type that follow. SET PROCESS/NAME and SHOW USERS are
VMS 7.1's. `internal/multitest` tests it all with several users at once.
What waits: the author's hands-on checks (above), and what DEVIATIONS.md's
Phase 144 entry lists as unconfirmed. The console as a session, and the
system loop, are Phase 145's.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements. The test harness moved to subtask 2,
  so that the later subtasks are tested through it.
- **2026-12-05** — The author's simh VAX has no VMS license and permits
  one login at a time. The probes are split into what one console session
  can settle and what rests on the manuals' examples (Phase 141,
  "Probes").
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-05** — Subtask 1, the survey, drafted. The earlier probes had
  already captured the login and logout texts, F$MODE, SHOW PROCESS, and
  the rights of an interactive user at the console (A.2). The Internals
  book (23.2.1) settles the process name, which Decision 16 of Phase 141
  had left unconfirmed: the username, else `_TTcu:`. VSI's I/O manual
  (5.1.3.1) gives a hang-up's effects, SS$_HANGUP to the Ctrl/Y ASTs and
  the I/O in progress, which replaces Phase 143's SS$_ABORT (D.13). Found
  on the way: a subprocess's SET PROMPT changes govax's configuration and
  not its own prompt (D.5, a fix); a batch job's process holds process
  1's Terminal (logged, kept, D.1). Two changes to the plan: the four
  items Phase 143 left "for DCL on a driven terminal" come here (D.8,
  subtask 5), and a short probe for SHOW USERS and two `$GETJPI` items
  becomes subtask 11 (D.17), both subject to the review.
- **2026-12-05** — The author reviewed the survey. The welcome line is
  govax's own, `Welcome to GOVAX <version> Emulating OpenVMS 7.1`, which
  names no trademark (D.4). The probe moves early, to subtask 2, so that
  the rest of the phase can run unattended. The four driven-terminal items
  come here (D.8), and a suspended process is deleted at a hang-up
  (D.13), both as proposed. The author added SET PROCESS/NAME, for a
  LOGIN.COM that names its session (D.10, subtask 11); govax's SET PROCESS
  lacked /NAME, though `$SETPRN` has its rules. Subtasks renumbered (13).
  Subtask 1 done.
- **2026-12-05** — Subtask 2: the probe written, `testdata/usr144`
  (USR144.COM, its subprocess's and batch job's procedures, the exchange
  and copy-out scripts, README.md), and rehearsed on govax on a copy of
  the exchange volume: every case ran to `USR144 FINISHED`. The
  rehearsal showed two govax defects, for the subtask that touches SHOW
  DEVICE (4): `SHOW DEVICE/FULL` of a device it cannot find writes
  `%SYSTEM-W-NOSUCHDEV` but leaves `$STATUS` at `%X00030001`; and it
  cannot find a terminal by the full name `F$DEVICE` returns
  (`_GOVAX$TTA0:`). The probe waits for the author's run.
- **2026-12-05** — Subtask 2 done: the author ran the probe
  (`testdata/usr144/vax`). What it settles is A.12, and D.2, D.6, D.9,
  D.10, and D.14 now cite it. SHOW USERS/FULL comes into this phase
  from Phase 150, since the probe captured it. Two single-user
  corrections follow from it: the last-login line's day is padded with a
  space, not a zero (D.3, subtask 5), and a subprocess's CREPRC_FLAGS
  are %X1000 (D.9, subtask 11). The run's DELETE/QUEUE failed
  (QUENOTSTOP), so `USR144_Q` may be left on the VAX. USR144.COM now
  waits for the queue to stop before deleting it, and finds an idle unit
  by its empty PID, for a later run.
- **2026-12-05** — Subtask 3 done: `internal/multitest`. `New` boots a
  console on OPA0 with the scheduler on and adds the test's accounts;
  `Login(device, username)` makes a driven virtual line and its Terminal
  and logs the user in on it; `Type` queues a script; `Run` lends the CPU
  (`Interpreter.LendUntil`, a lending with no limit of the host's time)
  and types a Line's next line only when its terminal has a read armed
  (`Terminal.ReadArmed`, new) and no process is computable, under a
  host-time budget (a minute by default) in place of an instruction
  budget, which a lending has no count of. The test hook the plan named
  became a bare `System.StartInteractive` (D.1's core: a detached
  LOGINOUT process from the job controller, with PRC$M_INTER, on the
  Terminal its job then owns, logged in, its CLI LOGINOUT's) and
  `CreateRequest.terminal`; subtask 4 adds the units, the name, and the
  limits' place. Its tests: two users at once, each terminal showing only
  its own session and `F$GETJPI("","TERMINAL")` its unit; a script left
  after LOGOUT named; a login refused. They pass under `-race`.
- **2026-12-05** — Subtask 4 done. `System.SetInteractiveLimit(n)` makes
  n units, TTA0 to TTA7 and then TTB0, each with the probe's idle record
  (online, type 0, buffer 80, DEVCHAR %X0C040007, DEVDEPEND %X180012A0,
  DEVDEPEND2 %X00001002, owner [1,4]), the console's device left alone;
  single-user govax sets no limit and has no units, so no SHOW DEVICE
  oracle moved. `InteractiveLimit` is 8 until a limit is set.
  `StartInteractive(line, login)` now takes the line, not a Terminal: it
  takes the lowest free unit (none free is LOGIN-F-EXQUOTA), makes the
  unit's Terminal, gives the record a driven terminal's characteristics
  and the master's PID, and names the process the username or, taken in
  the group, `_TTcu:`. `startLogin` is the job controller's part that
  batch jobs now share (CreateProcess as the job controller, LogIn, the
  name and flags); the batch tests are unchanged. The harness's
  `Login(username)` (D.15's `Line`) takes the System's unit, and
  `Options.Limit` sets the limit. The class parameter of D.1 waits for
  subtask 11. Fixed on the way, from subtask 2's rehearsal and the probe:
  SHOW DEVICE of no device now leaves `$STATUS` at SS$_NOSUCHDEV; SHOW
  DEVICE finds a device by its full name, `_GOVAX$TTA1:`; and
  `F$GETDVI(...,"PID")` of a device no process owns is "", as VMS 7.1's
  idle unit was, not 00000000. A login refused for want of a unit has
  already noted its time in the account's record, since the harness
  calls `BeginLogin` first (unconfirmed whether VMS's LOGINOUT notes it
  before the job controller's checks; subtask 8 revisits the order).
  Seen, not this phase's: `TestNoF90Unchanged` (internal/fortran) fails
  at the phase's starting commit too.
- **2026-12-05** — Subtask 5 done. `CLIStartup.Interactive`
  (`InteractiveLogin`: LGICMD, home) starts a session's DCL
  (`dclshell/dclsession.go`): the welcome, SYS$WELCOME's text, or with
  `@` a file's lines (unconfirmed), else a tab and `Welcome to GOVAX
  <version> Emulating OpenVMS 7.1`; the last-login lines; then
  `startSession`, which `runBatch` now shares: the home, the interrupt
  keys (a session's Ctrl/Y on, Ctrl/T off; a batch job's both off), and
  the login procedures. `LastLoginText`'s day is padded with a space,
  as the probe's console showed, at process 1's banner too (no oracle
  had a one-digit day). SET PROMPT outside process 1 sets that DCL's
  prompt only and writes no setting (D.5). The harness gained
  `Options.Homes` (a scratch volume on DUA1 with each account's home)
  and `WriteFile`, named in `TestNoUncheckedHostAccess`'s reasons as
  test support. Tests: the session's start byte for byte through its
  LOGIN.COM's SET PROMPT, the next login's last-login line, and
  SYS$WELCOME's two forms.
- **2026-12-05** — Subtask 6 done, the four items from Phase 143's probe
  (`testdata/tt143`), each held to VMS's bytes by `multitest`'s
  `TestDCLOnDrivenTerminal`. A CLI's read (the editor's `CLIRecall`)
  takes escape sequences with line editing off as well as on: Up and
  Down recall from DCL's buffer (with no Ctrl/B echo when editing is
  off, as VMS wrote none), and any other sequence ends the line. The
  driver then starts a CLI's command read again on a new line, its
  prompt and the line so far written (A17, B03). A CLI's command ended
  by Ctrl/Z after text is given as a line, with no end of file after it
  (A21); Ctrl/Z on an empty line at a session's prompt writes Exit and
  prompts again, as DCL's EXIT at level 0, and only a hang-up ends a
  session's input (`Terminal.HungUp`, new). RECALL text that matches
  nothing is CLI$_UNDSYM with its segment when it names no verb and no
  symbol, else CMDNOTFND, govax's reading of VMS 7.1's RECALL ZZZ and
  RECALL RECALL, unconfirmed; `TestRecall_notFound` changed with it.
  DEVIATIONS.md's item is marked resolved.
- **2026-12-05** — Subtask 7 done. `HandleAttention` sends a key typed
  at a session's terminal, that no AST took, to the DCL of the process
  the terminal is attached to (`sessionAttention`, through
  `Terminal.Attached`): an image it runs is interrupted by its Ctrl/Y
  AST and ends, a command of DCL's own is noted (`interrupted`) and
  acted on after it, so a procedure's WAIT gives the Ctrl/Y level. A
  Ctrl/Y at the prompt drops the line and, as VMS 7.1 did (A22), the
  prompt comes again after a blank line, which the driver writes for a
  CLI's command read. After SET NOCONTROL=Y the key is ignored, neither
  echoed nor left pending (`Terminal.IgnoreInterrupt`, new). The DCL
  checks of "the attached process" (`dclTakesControlY`) ask the DCL's
  own terminal (`terminalCLI`), the console's for process 1 and its
  subprocesses as before. SET CONTROL=T and a session's start set the
  terminal's `SetControlT` (`ControlT`, new, reports it). The harness
  gained `Press`, keys typed while the session is busy (once every
  process waits, or after 200,000 instructions), and `System.PollEvents`
  so that what was typed is seen before the machine is taken to be idle.
  Unconfirmed: the echo of a Ctrl/Y typed with the cursor at the left
  margin (a blank line, then Interrupt), which no probe saw. Seen once,
  not this phase's: `TestFortranDungeonBothWays/opt` failed under the
  whole console suite and passed when run again.
- **2026-12-05** — Subtask 8 done. `StartInteractive` checks the limits
  first (`checkLimits`), in D.6's order, over the jobs' masters: the
  interactive jobs (PRC$M_INTER, process 1's not counted) at the limit is
  LOGIN-F-EXQUOTA; the username's jobs at a nonzero MAXJOBS is USEREXC;
  the account name's at a nonzero MAXACCTJOBS is ACNTEXC (what the two
  count, the AUTHORIZE description's, unconfirmed); then no free unit,
  EXQUOTA. A `$CREPRC` failure is returned with its message
  (`SYSTEM-F-NOSLOT, no PCB available`), the unit given back.
  `F$GETSYI("IJOBLIM")` (SYI$_IJOBLIM) reports `InteractiveLimit`, 8 in
  single-user govax. Tests: each refusal, and a login after the S0 pool
  is full (NOSLOT, its unit idle again).
- **2026-12-05** — Subtask 9 done. `StartInteractive` notes the session's
  terminal on its master (`Environment.session`); when the master is
  deleted, however it ends, `completeInteractive` (after
  `completeBatchJob` in the deletion) takes the Terminal out of the
  table, gives its unit the idle record again (no owner, type 0), and
  closes the line (`drivenState.closeLine`): the hang-up waits for the
  output queue to drain, so LOGOUT's report reaches the line first. The
  unit is free for the next login at once. LOGOUT and LOGOUT/FULL write
  the reports VMS 7.1's console showed (the layout held by a pattern,
  the counts being govax's). A session's master stopped from the
  console (STOP/IDENTIFICATION) takes its subprocess with it, frees the
  unit, and hangs up the line with no report. Tests: `TestLogout`,
  `TestStopSession`.
- **2026-12-05** — Subtask 10 done (`corevms/hangup.go`). The System
  looks for session terminals whose line has hung up at each poll,
  before it serves the terminals' reads (`serviceHangUps`): each Ctrl/Y
  AST enabled on a channel to the terminal is queued with SS$_HANGUP for
  its parameter, each `$QIO` read in its queue completes with SS$_HANGUP,
  and the owner job's master is marked for deletion with SS$_HANGUP for
  its final status, its subprocesses first, a suspended one too. A read
  or write after the hang-up gets SS$_HANGUP, in place of Phase 143's
  SS$_ABORT (its two tests changed; DEVIATIONS.md and Phase 143's
  Decision 8 marked). A session's DCL that reads the end of the input
  from a hung-up line asks the System to act at once
  (`SessionHungUp`) and waits for its deletion, so no LOGOUT report is
  written. Out-of-band ASTs are not delivered: govax's driver accepts
  IO$M_OUTBAND and keeps no such request (logged). The console's line
  is left as it was. The harness gained `PressHangUp`. Tests: corevms's
  `TestHangUp` (the AST's parameter, the IOSB, the master's status);
  `multitest`'s hang-up at the prompt with a subprocess, in a looping
  image, and of a suspended session.
- **2026-12-05** — Subtask 11 done. A job has a class (`Job.Class`:
  detached, local, remote, batch; process 1's job is local), set by
  `StartInteractive`'s new parameter and by the batch job's start. It
  decides JPI$_JOBTYPE (LOCAL 3, REMOTE 5, BATCH 2, DETACHED 0) and
  JPI$_MODE, a subprocess's being its master's, and a login's rights
  (`Login.Remote`: INTERACTIVE and REMOTE). The harness logs in remote
  logins, or local ones with `Options.Local`. A spawned subprocess's
  CREPRC_FLAGS are now PRC$M_CLISPEC, %X1000, as the probe's S03 found.
  SHOW PROCESS lists "Devices allocated", each device the process owns,
  allocated or a terminal (a session's unit, the console), by its full
  name, as the probe's did; VMS's "Devices mounted" list is not shown
  (logged as unconfirmed). SET PROCESS/NAME is in `console.dcl` for every
  DCL, through `$SETPRN`'s rule, now `Environment.SetProcessName`, with
  the probe's N cases' messages: NOTSET with DUPLNAM or IVLOGNAM, VALREQ,
  OWNPROC with a process named; an unquoted name upper case. SET's
  OWNPROC status value is govax's (unconfirmed; the message is VMS's).
  HELP SET PROCESS describes /NAME, with a LOGIN.COM's example, which the
  test runs. Tests: `multitest`'s `TestLoginClass` (remote and local,
  with a subprocess), `TestLoginShowProcess`, `TestSetProcessName`.
- **2026-12-05** — Subtask 12 done. SHOW USERS (`dclcmd/showusers.go`,
  over corevms's `UserProcesses`, which says what kind each process is:
  an interactive job's master, a subprocess, a batch job's master;
  detached jobs' processes left out) with every qualifier D.14 names.
  Its rules are the probe's: the heading, a count right-aligned at the
  end of its column, 0 a blank, "-" for a kind left out, the blanks and
  "-"s at a line's end dropped; `/INTERACTIVE` counting interactive
  jobs' subprocesses; kinds only turned off widening the column line
  with Network and Detached; `/FULL` a line per process, by username and
  process name, an interactive master's terminal padded to 9; a prefix
  or a pattern for the username, NOSUCHUSER (%X1078802B) for no match;
  `/NODE` and `/CLUSTER` accepted; `/OUTPUT` with SHOW.LIS's defaults
  (DCL Dictionary). Unconfirmed, and govax's choices: several users'
  order (by username), a username or process name longer than its /FULL
  column (a space kept after it), and a count of two digits
  (right-aligned). HELP SHOW USERS, and SHOW PROCESS's HELP updated.
  The Phase 150 doc's SHOW USERS/FULL items are marked resolved. Tests:
  `multitest`'s `TestShowUsersOracle`, which replays the probe's cases
  U01 to U18 at process 1 (SYSTEM at `OPA0:`) with a subprocess and a
  batch job waiting, byte for byte but the time, the PIDs mapped; and
  `TestShowUsersSessions`, with users logged in at terminals.
- **2026-12-05** — Subtask 13 done, and the phase. VAX-VMS-INTERNALS.md
  has a new section 7.17, interactive logins (units, the steps of a
  login, the classes, the keys, logout, hang-up, the harness), and its
  "What's VMS's and what isn't" (now 7.18) a bullet for them.
  USERS-GUIDE.md describes LOGOUT at a terminal of its own, SHOW
  PROCESS's devices, the rights of a remote login, SHOW USERS, and SET
  PROCESS/NAME, whose examples the tests run. HELP F$GETSYI names
  IJOBLIM. DEVIATIONS.md has a Phase 144 entry for the unconfirmed rules.
  PLAN.md has the phase's summary. `TestShowTranscript` prints a session
  for the author's checks, when `MULTITEST_TRANSCRIPT` is set.
- **2026-12-06** — The author ran the hands-on checklist: everything
  looked right. One question: `SPAWN WRITE SYS$OUPUT F$GETJPI("",
  "CREPRC_FLAGS")` wrote `%DCL-W-UNDFIL` twice, once in the subprocess
  and again after `%DCL-S-RETURNED`. The logical name was misspelled
  (SYS$OUPUT), so UNDFIL is right, and with SYS$OUTPUT the check showed
  4096 as expected. VMS repeats a spawned command's failure in the
  parent, as its SPAWN's status: `testdata/dcl50/vax/probe50t.log`
  (`SPAWN FROBNICATE`, IVVERB in both processes). No change. The
  hands-on checks are done.
