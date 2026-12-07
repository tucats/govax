# Phase 141 — Multiuser: the plan, the survey, and terminals as objects

**Status:** planned and reviewed 2026-12-03; done 2026-12-05. The
program continues in Phases 143 to 151, each with its own doc.
The author agreed to every proposed answer in "Questions for the review",
with one change: EDIT is allowed on a remote terminal for accounts with
SYSPRV, through a pseudo-terminal ("The review"). Part A is the survey,
Part B the decisions, and Part C the phases of the program and their
subtasks. Phase 142 went to DCL API support, done meanwhile, so the
program's later phases are 143 to 151.

Two of the author's steers during the survey (2026-12-03) are built in:

- Process 1 need not stay special; the components and their relationship
  to the first process may be relayered (Decisions 3 and 4).
- The debugger's system, kernel, and privileged functions may move to a
  separate command, so that DEBUG works normally for regular users
  (Decision 12, Phase 149).

## Goal

`govax --multiuser <port>` runs a VMS system several people can log in to
at once. Each connects over the network, is authenticated against the
authorization file, and gets an interactive process of their own: the
account's UIC, privileges, quotas, and home directory, a terminal `TTcu:`,
SYS$SYLOGIN and LOGIN.COM run as VMS runs them, and DCL. The processes are
scheduled by the engine as VMS schedules them: one that computes loses the
CPU at its quantum's end, one that waits for its terminal or a timer gives
it up, and the others run meanwhile.

In this mode the terminal govax was started at is the operator's console,
`OPA0:`, not `TTA0:`. Logging out there shuts the system down for
everyone, after a question that says so. A configuration key sets how many
users may be logged in.

Without `--multiuser` nothing changes: govax is the single-console system
it is today, and nothing an oracle test sees moves.

### The milestone (when the program is done)

Four scripted users log in over SSH at once, as different accounts. Each
compiles, links, and runs a program; two exchange messages through a
mailbox; all append to one shared file under record locks; one runs a
CPU-bound image while another types commands, and the typing user's
commands come back promptly; one mounts a private volume, which is gone
when they log out; the operator broadcasts a message, lists the users, and
shuts down. The output of each session, the files, and the volume's
structure all check.

## Sources

- *VAX/VMS Internals and Data Structures*, chapter 23, "Interactive and
  Batch Jobs": the job controller and unsolicited terminal input (23.1),
  LOGINOUT for interactive jobs (23.2.1), logout (23.2.3), SPAWN and
  ATTACH; chapter 10 (scheduling) and chapter 22 (process deletion), as
  before.
- The OpenVMS 7.3-1 *DCL Dictionary*: MOUNT (`/SHARE`, `/GROUP`,
  `/SYSTEM`), DISMOUNT, ALLOCATE, REPLY, SHOW USERS, SHOW TERMINAL, SET
  TERMINAL, RECALL, LOGOUT.
- The *OpenVMS User's Manual* (`OVMS_731_USERS.pdf`): logging in, the
  terminal's line-editing keys, command recall.
- The *Guide to System Security*: login classes (local, dialup, remote,
  network, batch), break-in detection and evasion.
- The SSH protocol through `golang.org/x/crypto/ssh` (RFCs 4251 to 4254);
  no code but that package's.
- Probes on VMS 7.1/7.3 for what the manuals leave open (the list is in
  "Probes").

The clean-room rules hold as everywhere: no VMS source.

# Part A — The survey

## A.1 What VMS does, briefly

- **A login starts with unsolicited input.** A RETURN typed at a terminal
  nobody owns reaches the job controller, "the default owner of all
  otherwise unclaimed terminals", which creates a detached process whose
  SYS$INPUT, SYS$OUTPUT, and SYS$COMMAND are the terminal and whose image
  is LOGINOUT (Internals, 23.1.1 and figure 23-1).
- **LOGINOUT** asks for the username and password, checks them against
  the authorization file, gives the process the record's identity,
  privileges, and quotas, opens the process-permanent files, maps the CLI,
  and passes control to it. DCL then runs SYS$SYLOGIN and the account's
  login procedure (23.2.1).
- **Batch jobs are the same thing with a file for a terminal** (23.2.2).
  govax already does this half (Phase 98).
- **The terminal driver edits lines.** Echo, delete, recall, and the
  control keys are the driver's, done for every read of a terminal, not
  DCL's. Characters typed while no read is active wait in a type-ahead
  buffer and are echoed when a read takes them.
- **Volumes.** MOUNT's default is a private volume: "By default, a volume
  is not shareable, and the MOUNT command allocates the device on which it
  is mounted." `/SHARE` lets other users mount it too, `/GROUP` (GRPNAM)
  makes it the UIC group's, and `/SYSTEM` (SYSNAM) "makes the volume
  public; that is, available to all users of the system". A `/SHARE`
  volume "is not actually dismounted until all users who mounted it
  dismount it or log out"; a group or system volume "is dismounted even if
  other users are currently accessing it", by a user with GRPNAM or SYSNAM
  (DCL Dictionary, MOUNT and DISMOUNT).
- **The console** is `OPA0:`, the operator's terminal, where OPCOM's
  messages go.

## A.2 What govax has to build on

Most of a multiuser system is already there; the multiprocessing program
(Phases 43–48) and what followed it were built for one person.

- **Processes and scheduling.** `corevms.System` (shared) and
  `corevms.Environment` (per process) are separate. Each process has its
  own P0 and P1, stacks, and PCB; `internal/sched` has VMS's 32
  priorities, quantum (20,000 instructions, `vax.process.quantum`),
  boosts, and preemption at any instruction boundary. A wait puts a
  process in LEF, HIB, and so on, and the next computable one runs.
- **A whole DCL in any process.** Since Phase 50 a process that
  LIB$SPAWN or `$CREPRC` of LOGINOUT creates runs the console's own DCL
  (`dclshell/subcli.go`): its own `Shell` (symbols, levels, `$STATUS`,
  default directory, open files), command procedures, SPAWN, ATTACH,
  Ctrl/Y. The interpreter runs on a goroutine of its own that takes turns
  with the engine through a shim in S0, so only one of them ever runs.
- **A CLI already yields where it waits.** A subprocess's DCL hands the
  CPU back when its command line hasn't come (`yieldWait`), after every
  command (`yieldCommand`), for WAIT (`yieldTimer`), while it runs an
  image, and when its SYS$OUTPUT, a mailbox, is full (`cliOutput.flush`).
  INQUIRE, READ, parameter prompts, `/CONFIRM`, and HELP's prompts all go
  through `Interpreter.readTerminal`, which yields in a subprocess.
- **A login that isn't process 1's.** A batch job (`corevms/batch.go`,
  `dclshell/dclbatch.go`) is a detached process the job controller creates
  running LOGINOUT, logged in to the job's account (`BeginLogin`, `LogIn`),
  with a job of its own, SYS$LOGIN and the default directory set, the
  login procedures run, and LOGOUT's report at its end. An interactive
  session is this with a terminal in place of the files.
- **Terminal reads that don't block the machine.** A read of the terminal
  waits in the scheduler (`corevms/terminal.go`), in a queue, in the order
  the reads were made; `$QIO` reads pend and complete by event flag and
  AST. ATTACH moves the terminal among a job's processes
  (`corevms/attach.go`).
- **Accounts.** `internal/uaf`: records with UIC, privileges, quotas
  (MAXJOBS, MAXACCTJOBS, PRCLM among them), home, LGICMD, flags, and
  Argon2id password hashes; `uaf.CheckPassword`; AUTHORIZE. Phase 95 left
  "logins over a network" for this program, with the note that "an account
  with no password can't then be allowed in remotely".
- **Protection.** File protection and ACLs (Phase 93), privileges (94),
  the lock manager and record locks (47, 49), and the gate on host files
  (`vax.host.sysprv`, Phase 97).
- **CPU time** is charged to the process that ran (Phase 140); a command
  that is Go code charges nobody.
- **The pieces at the host's terminal.** `cmd/govax` has a pump that
  reads the terminal on one goroutine (`attention.go`), a line discipline
  for a terminal kept raw (`linediscipline.go`, for Windows: echo, DEL,
  Ctrl/U, Ctrl/Z, Ctrl/C, Ctrl/Y), and an output writer that keeps other
  processes' lines out of the line being typed (`promptout.go`). The
  prompt's editor is `github.com/ergochat/readline`.
- **SSH is already in the module graph.** `golang.org/x/crypto v0.59.0` is
  a direct dependency (for Argon2id), and its `ssh` package is pure Go.

## A.3 Assumptions that one console makes, and what each needs

This is the list the author asked for: what breaks, or must change, when
process 1 is not the only interactive process.

| # | Today | Where | What multiuser needs |
|---|---|---|---|
| 1 | The engine runs only when process 1's goroutine runs it: in RUN, or lending the CPU between its commands and while its prompt waits. In the debugger's or the assembler's prompt, in INQUIRE, in a pager's question, in EDIT, nobody runs. | `dclshell/dcllend.go`, `cmd/govax/main.go` (`readCommandLine`) | A loop that runs the machine whatever any one session is doing (Decision 3). |
| 2 | There is one terminal. Every process's `consoleIn` and `consoleOut` are the host's, one read queue (`System.terminalQueue`) orders all reads, and a channel assigned to any terminal device reads the console. "In govax every terminal is the console" (`operator.go`). | `corevms/terminal.go`, `ttdriver.go`, `input.go` | A terminal object per device: its line, read queue, type-ahead, output queue, holder (Decision 5, this phase's subtasks). |
| 3 | The terminal's name is a constant: `_TTA0:` (`machine.consoleTerminal`), `TTA0:` (`corevms.nominalTerminal`), `TTA0` (`rms.consoleDeviceName`, the device RMS treats as the console in `create.go`, `open.go`, `rename.go`), and STARTUP.COM's `define/device tta0`. | as named | The name comes from the process's terminal; RMS asks whether a device is a terminal, not whether it is TTA0; `OPA0` in multiuser mode. |
| 4 | Ctrl/C and Ctrl/Y are the engine's: one pending key (`Engine.attentionKey`), which stops the machine or goes to the process process 1's job's terminal is attached to. | `cpu/attention.go`, `dclshell/dclcontroly.go` | A key belongs to the terminal it was typed at and goes to that terminal's process, the machine running on. |
| 5 | Output is a host write that can block (`io.WriteString(env.consoleOut, ...)`). | `corevms/ttdriver.go` (`writeConsole`) | A write never blocks the machine: an output queue per terminal, drained by the connection's goroutine, with the writer waiting in the scheduler above a high-water mark, as a subprocess's DCL already waits for a full mailbox. |
| 6 | EXIT, LOGOUT, or Ctrl/Y in process 1 ends govax; the only question asked is about executing batch jobs (`confirmEnd`). | `cmd/govax/main.go` | A user's LOGOUT ends that user's process. At the console it is a shutdown, asked about first. |
| 7 | Every mount is the system's. MOUNT has `/WRITE` and `/LOG` only, needs SYSNAM, and nothing owns a mounted volume; all are dismounted when govax ends (`Mounts.DismountAll`). | `rms/mount.go`, `dclcmd/mount.go`, `console.dcl` | `/SYSTEM`, `/GROUP`, `/SHARE`, and the private default, an owner for each mount, and a private mount dismounted when its owner logs out (Decision 10). |
| 8 | INITIALIZE/VAX, INITIALIZE/MEMORY, and VMINIT make the System and process 1 again. | `machine` | Refused once the system is up in multiuser mode: they would delete every user. |
| 9 | Only process 1 logs in, once, at govax's start; its password is asked at the host's terminal before the machine boots. | `cmd/govax/authorization.go`, `console/login.go` | A login for each connection, checked at the connection (Decision 6), and the interactive login's process setup shared with the batch job's. |
| 10 | One debugger, the machine's. DEBUG, ASM, GO, CALL, STEP, and breakpoints are process 1's (`processOneCommands`, `VAX_NOTSUBPROC`); its EXAMINE and DEPOSIT reach any memory, the kernel's too. | `internal/debugger`, `machine/export.go` | A debugger a user can run on their own image, confined to it, and a separate privileged command for the machine's state (Decision 12). |
| 11 | The console's own commands for the machine (SET and SHOW of its state, SET DEBUG's traces, SAVE and LOAD, SET QUANTUM, PRINT of memory) need no privilege, and any process's DCL but for the six `processOneCommands` may use them. | `console/dispatch.go`, `console.dcl` | An audit: each is the operator's, needs a privilege, or is harmless (Phase 146). |
| 12 | Settings are the govax process's: SET PROMPT writes `vax.console.prompt` for everyone and for later sessions; SET EDITOR the same; a subprocess's prompt is fixed at `$ `. | `dclshell/prompt.go`, `dclcmd/edit.go` | The prompt is the session's. Writing govax's configuration is the operator's. |
| 13 | A pager's "press RETURN" reads process 1's input whoever asked (`Context.ReadReply` is `Interpreter.ReadReply`); the screen's size is the host terminal's (`page.go`'s `Fd`); `LendTerminal` and `TerminalEcho` are the host terminal's. | `console/cmdcontext.go`, `dclcmd/page.go` | Each goes through the session's terminal: its reads, its size (the SSH window's), its echo. |
| 14 | EDIT runs an editor on the host, and SPAWN/HOST a host program, at the host's terminal, as the person who started govax, with the machine stopped. | `dclcmd/edit.go`, `dclshell/spawnhost.go` | Neither can be given to a remote user as it is: a host editor is a host shell (Decision 11). |
| 15 | Host files are open to every process unless `vax.host.sysprv` is set. | `corevms/hostaccess.go` | On in multiuser mode, whatever the key says. |
| 16 | The operator's terminal is the console, enabled for every class; `$BRKTHRU` writes its message once, to the console; there is no REPLY and no SHOW USERS. | `corevms/operator.go` | Broadcasts reach each user's terminal; REPLY and SHOW USERS exist (Phase 150). *(Resolved in Phase 150.)* |
| 17 | The prompt's history is the account's file, one per mode. | `cmd/govax/history.go` | Two sessions of one account must not share a file being written; a remote session's recall is its own, in memory (Decision 8). |
| 18 | Nothing shared is synchronized: the mount table, the device table, logical names, RMS's file tables, ods2's volumes, and `System` are plain maps, because "govax runs all its processes on one engine, in one goroutine" (`rms/mount.go`). The `Interpreter` embeds the one `Shell` whose commands run now. | everywhere | Keep it so (Decision 7): one thing runs at a time. What a connection's goroutines touch is the terminal's queues and nothing else. |
| 19 | A process costs 231 pages of S0 (page tables, stacks, PCB): with STARTUP.COM's default sizes "34 processes fit beside process 1"; the process table holds 255. | `corevms/s0pool.go`, VAX-VMS-INTERNALS.md | The user limit is checked against what fits at boot, and the manual says how to make room (paging on, a larger S0). |
| 20 | Idle time is polled: the scheduler sleeps 1 or 2 ms and looks at the head of the one terminal queue (`waitForTerminalInput`), or the prompt's lending sleeps 10 ms (`promptPoll`). | `corevms/idle.go`, `dcllend.go` | One wake-up signal that a connection's goroutine raises when input comes, output drains, or the line hangs up (Decision 3). |
| 21 | The clock is the instruction count unless the session is interactive; run limits (`--instruction-limit`, `--time-limit`) stop the machine. | `cmd/govax/clockdefault.go` | The host's clock always; the limits refused with `--multiuser`. |
| 22 | SPAWN/HOST/NOWAIT's finished programs are noticed by process 1's loop (`pollHostJobs`). | `dclshell/spawnhost.go` | Noticed by the loop that runs the machine. |
| 23 | An interactive process says it is one in few places: `JPI$_MODE`, `F$MODE()`, the INTERACTIVE and LOCAL identifiers, `PRC$M_INTER`, and `JPI$_TERMINAL` all describe process 1 or come from constants. | `corevms/getjpi.go`, `login.go` | Each from the process's own login and terminal. |

## A.4 Scheduling and the terminal

The author's question: where does process scheduling meet the reading of
the terminal, and what must change for remote terminals?

**What works already.** A read of the terminal by an image (a `$QIO`,
RMS's `$GET`, LIB$GET_INPUT) or by a subprocess's DCL does not block the
host: the process waits in LEF with the terminal-input class, the
scheduler runs the others, and the wait's test (`lineReady`) asks the
input stream, a `TerminalSource`, whether a line is there. The boost a
process gets when its line comes is VMS's. So the scheduler's side needs
no new rule.

**The gaps.**

1. *One queue for one terminal.* `terminalQueue` gives the reads of every
   process to one terminal in order. With many terminals each has its own
   queue, and a read waits only behind reads of the same terminal.
2. *Who wakes the machine.* When every process waits, the idle loop
   polls. It looks only at the terminal at the head of the one queue. It
   must wait for any terminal, any timer, and anything else the host
   brings (an offloaded command's end, a host program's), on one signal,
   and without spinning: the retries of `retryWaiters` are instructions,
   which in a system that is mostly idle would be most of what runs.
3. *Who runs the machine.* Finding 1 of A.3. Today's arrangement works
   only while process 1's own DCL is at its command prompt.
4. *The line itself.* The host's terminal driver edits the console's
   lines (or readline does, at the prompt). A network connection delivers
   raw keys, so govax must be the terminal driver: echo, editing, recall,
   the control keys (A.6).
5. *Keys that interrupt.* Finding 4 of A.3.
6. *Output.* Finding 5 of A.3. A user who types Ctrl/S, or whose network
   is slow, must stop only their own process.
7. *Disk I/O never waits.* An RMS operation or a disk `$QIO` completes
   inside its service. On VMS it would put the process in a wait and let
   another run. Nothing breaks: a process that does I/O in a loop still
   loses the CPU at its quantum's end, 20,000 instructions later, a
   millisecond or two. The plan leaves this as it is (Decision 9).
8. *A Go routine is one instruction.* A LIBRTL shim or a service runs to
   its end with the machine stopped. All are short; the long work is DCL's
   commands (A.5).

## A.5 Commands that are Go code

The author's question: which long operations run in Go, and must they
take part in context switching, or should each user have their own
instances of the tools on their own threads?

**How it is.** A DCL command is Go. It runs on its process's interpreter
goroutine while the engine is stopped in that process's shim, and nothing
else runs until it hands the CPU back. Between commands a DCL yields, so a
command procedure of short commands shares the machine well. One long
command does not: it holds the machine for as long as it takes.

**Which are long.**

| Kind | Commands | Why long |
|---|---|---|
| Computation | FORTRAN, PLI, MACRO, LINK, LIBRARY (large), ANALYZE, DIFFERENCES, SUMSLP, CONVERT | Passes over a whole program in memory. |
| Many files or blocks | COPY, BACKUP, DIRECTORY and DELETE and PURGE of a tree, SEARCH, DUMP, TYPE of a large file, INITIALIZE/CONTAINER, MOUNT of a large volume | A loop over files or blocks. |
| Waiting for a person | HELP's prompts, AUTHORIZE, `/CONFIRM`, the pager, INQUIRE | Already yield in a subprocess, but for the pager (finding 13). |
| Waiting for the host | EDIT, SPAWN/HOST | A host program; not a remote user's (finding 14). |
| Waiting for time | WAIT, SYNCHRONIZE | Already wait in the scheduler. |

How long is not measured yet. The compilers are quick (a 1,500-line
Fortran module's front end ran in under a tenth of a second when tried on
2026-12-03, a failed compile, so not a figure to rely on); the measuring
is Phase 146's first subtask, and decides which commands get the
treatment below.

**Why not a thread for each user's tools.** It would need every structure
in finding 18 to be safe for several goroutines at once: RMS's tables, the
volumes in ods2 (another module), the lock manager, the logical names,
`System`. The whole design since Phase 43 rests on their not being so, and
the faults that would follow are the kind no test finds. The part of the
idea worth having is that a compile's *computation* touches none of them:
the PL/I compiler is "plain Go, knowing nothing of the machine", and both
compilers reach files only through an opener the command gives them
(`fortranIncludes`). Decision 7 takes that part.

## A.6 Line editing

The author's question: how would readline work for these terminals, and
should govax write its own, for VMS's simpler line editing?

- **readline is the wrong layer.** On VMS editing belongs to the terminal
  driver and applies to every read: an image's `$QIO`, INQUIRE, a
  program's ACCEPT, not only DCL's prompt. readline edits one prompt, in
  one goroutine of its own, with emacs's keys, for a terminal it expects
  to switch between raw and cooked. A remote line is always raw, so a
  program's read would have no editing at all unless govax supplies it.
- **govax already has a quarter of it.** `cmd/govax/linediscipline.go`
  does echo, DEL, Ctrl/U, Ctrl/Z, Ctrl/C, and Ctrl/Y for the Windows
  console's program reads.
- **VMS's editing is small.** The User's Manual's line-editing keys, to be
  checked there and each one's echo probed: DEL erases the character
  before the cursor; Ctrl/A switches between insert and overstrike;
  Ctrl/B and the up arrow recall the previous line, the down arrow the
  next; Ctrl/D and the left arrow move left, Ctrl/F and the right arrow
  right; Ctrl/H moves to the line's start and Ctrl/E to its end; Ctrl/J
  erases the word before the cursor; Ctrl/U erases from the line's start
  to the cursor; Ctrl/X discards the type-ahead and the line; Ctrl/R
  shows the line again. Outside the line: Ctrl/Z ends the input, Ctrl/C
  and Ctrl/Y interrupt, Ctrl/O turns output off and on, Ctrl/S and Ctrl/Q
  hold and release it, Ctrl/T shows a status line. There is no
  completion, no search, no kill ring.

So govax writes its own (Decision 8).

## A.7 SSH or TELNET

| | SSH | TELNET |
|---|---|---|
| Pure Go | `golang.org/x/crypto/ssh`, already a dependency | No library needed; the option negotiation (ECHO, SGA, NAWS, TTYPE) is a few hundred lines of govax's own |
| The password | Encrypted | In the clear on the network |
| Who the user is | Known before a process exists: the username and password are in the connection | Unknown until LOGINOUT's Username: and Password: dialogue, which govax doesn't have and would write |
| The window's size and terminal type | Sent (`pty-req`, `window-change`) | Negotiated (NAWS, TTYPE) |
| Clients | Every system has one | Rarely installed now; terminal emulators still speak it |
| Looks like VMS | The first thing seen is the welcome and `$` | The first thing seen is `Username:` |
| Cost to govax | A host key to keep; a listener that must resist password guessing | The login dialogue, its timeout, and its retry rules |

SSH is not problematic, and it is the safer of the two by a wide margin.
Both deliver the same thing to the rest of govax, a stream of raw keys in
and bytes out with a size and a type, so the choice is confined to one
package (Decision 1).

# Part B — Decisions

Proposed; each is the author's to change.

1. **SSH, by `golang.org/x/crypto/ssh`.** The listener is a package of its
   own (`internal/sshline`), the only importer of the `ssh` package, as
   `internal/rms` is ods2's only importer. It turns a connection into a
   `Line`: keys in, bytes out, the window's size and the terminal's type,
   and a hang-up. Everything else works on `Line`s. A TELNET listener, with
   LOGINOUT's Username: and Password: dialogue, would be a second maker of
   `Line`s; it is future work, not planned (see "Future work").

2. **The program is a mode, and it is staged behind it.** Without
   `--multiuser` every oracle and every test sees what it sees today. The
   groundwork (terminal objects, the line editor, interactive logins) is
   written so that the single console uses it where that changes nothing
   visible, and is tested on *virtual lines*: scripted `Line`s in the test's
   own process, fed when the machine is idle, so runs are deterministic on
   the instruction-count clock. Only the SSH package's own tests open a
   socket.

3. **A system loop runs the machine.** In multiuser mode, once the system
   has started, the main goroutine does one thing: it steps the engine
   while any process is computable, and otherwise waits, on one wake-up
   channel and the next timer, as the null process's time. No session
   drives the machine, so no session's waiting can stop it. Connections'
   goroutines raise the wake-up; they never touch the machine. The rule
   that exactly one of the loop and the interpreters' goroutines runs at a
   time (the *baton*, today's turn-taking) stays.

4. **Process 1 becomes the system's process, and the console is a session
   like any other.** In multiuser mode:

   - Process 1 boots the system exactly as today, as SYSTEM, on the main
     goroutine: STARTUP.COM, the page file, the configured startup
     procedure, the queue manager. Then it stops being a console. It is
     the job controller, named `JOB_CONTROL`, which it already is for
     batch jobs
     (`System.jobController` is slot 1): it creates the interactive
     processes, owns what is the system's, never logs out, and hibernates
     while the main goroutine runs the system loop.
   - The operator's session is an interactive process created on `OPA0:`
     as soon as the system is up, logged in as `--user`'s account (SYSTEM
     by default, its password asked at the terminal as today). It is the
     same kind of process as a remote user's, with the host's terminal as
     its `Line`. Its LOGOUT, or the end of its input, is a request to shut
     down (Decision 13).
   - So in this mode nobody's DCL is "process 1's DCL", and the
     special cases for it (`Interpreter.home`, the lending, the commands
     only it may give) are not reached. The author's phrase "logs out of
     process 1" becomes "logs out at the console".

   The alternative, keeping the classic console as process 1 and making it
   lend the CPU at every place it can wait, is less work at first and
   leaves two kinds of DCL session for good; with the author's word that
   process 1 need not be special, the plan takes the uniform one. It
   means the console in multiuser mode has no machine commands of its own
   until Phase 149, which the author accepted (the review).

5. **A terminal is an object.** `corevms.Terminal`, one per terminal
   device, held by the System: its device, its `Line`, its read queue (the
   present `terminalQueue`, per terminal), its type-ahead and input
   buffer, its output queue, its line editor and the read it is editing
   for, its pending interrupt key, the process that owns it, and its job's
   holder for ATTACH. A process has a terminal or none (`Environment`'s
   `consoleIn` and `consoleOut` become views of it). The single console is
   one Terminal named `TTA0`, behaving as today. Terminals are `TTcu:`,
   eight units to a controller as a DZ11 has (`TTA0`–`TTA7`, `TTB0`–...),
   made at boot for the configured number of users, and a login takes the
   lowest free unit. The console is `OPA0:`.

6. **Authentication happens at the connection.** The SSH password callback
   checks the account as LOGINOUT does (`corevms.LoginRecord`: there, not
   DISUSER, its CLI DCL) and its password (`uaf.CheckPassword`), reading
   the authorization file under its host lock, which needs nothing of the
   machine. Usernames are uppercased, as passwords already are. Refused:
   an account with no password; a login when the user limit, the
   account's MAXJOBS, or the process table is full (said in the banner,
   then the connection closes). Password guessing is slowed: one Argon2id
   check at a time (each takes 64 MB), a delay after a failure, three tries
   a connection, and an address refused for a while after repeated
   failures, the simple form of VMS's break-in evasion. Only password and
   keyboard-interactive authentication are offered; no public keys, no
   `exec` requests, no subsystems (SFTP), no forwarding. A session with no
   pty is a terminal without echo, which is how scripts and tests drive
   one. The host key is an Ed25519 key govax makes the first time
   (`~/.govax/ssh_host_ed25519_key`, mode 0600).

7. **Commands in Go: one at a time, with three ways to give the machine
   up.** Nothing shared gains a lock. Instead:

   - *Yield points.* A command that loops over files or blocks calls a
     yield hook between them (`Context.Yield`): the process stays
     computable and the others have a turn, as between two commands today.
     A yield is only ever between two whole RMS operations.
   - *Offloading.* A command's pure computation runs with the baton given
     up: the process waits, as for I/O, while the work runs on a goroutine
     that touches nothing shared, and the others run. When the work needs
     a file (an INCLUDE, a module, a library), it asks through the opener
     it already has, which takes the baton for that one RMS call and gives
     it up again. The compilers and LINK are the candidates; the
     measurements choose. Offloading is off on the instruction-count
     clock, where it would make runs differ, so tests of everything else
     stay deterministic.
   - *Waiting.* Reads and full output queues wait in the scheduler, as
     now.

   A long command that gets none of these stops the others for as long as
   it runs; the measurements say whether any is long enough to matter.

8. **govax's own line editor, `internal/ttline`.** A leaf package: a state
   machine from keys to an edited line and the bytes to echo, with VMS's
   keys (A.6), insert and overstrike, and recall. It has no goroutines and
   no I/O, so it is tested key by key. The Terminal runs it under the
   terminal's own lock, on the connection's goroutine, only while a read
   is active: keys typed with no read wait in the type-ahead unechoed and
   are edited and echoed when a read takes them, as on VMS. So echo is
   immediate even while the machine is busy. Ctrl/C, Ctrl/Y, Ctrl/O,
   Ctrl/S, Ctrl/Q, and Ctrl/T act at once, read or no read. It serves
   every read of the terminal, DCL's and a program's alike. DCL gives its
   reads its recall buffer, a session's own, kept in memory (the RECALL
   command with it). The console in single-user mode keeps readline for
   now (Question 7).

9. **Scheduling rules don't change.** Disk I/O still completes in its
   service. The quantum, priorities, and boosts are what they are. What
   changes is around the scheduler: the system loop, the wake-up, and a
   terminal for each wait. The host's clock is always on in multiuser
   mode.

10. **Volumes: VMS's four kinds.** MOUNT gains `/SYSTEM` (SYSNAM), `/GROUP`
    (GRPNAM), and `/SHARE`, and its default becomes VMS's, a private
    volume, which needs no privilege: the device is allocated to the
    mounting process, the label's logical name goes in its job's table,
    and the volume is dismounted when the process is deleted. A shared
    volume counts its mounters and goes when the last dismounts or logs
    out. A system volume's owner is the system (process 1, which never
    ends), a group volume's the group. DISMOUNT needs SYSNAM or GRPNAM for
    those, as the Dictionary says. What govax mounts itself (the system
    volume, `--mount`, the default volume, STARTUP.COM's) is `/SYSTEM`, so
    single-user sessions and existing startup procedures see no change:
    there MOUNT's default stays system-wide. ALLOCATE and DEALLOCATE come
    with it. Mounting a *host container file* stays a host access (SYSPRV
    in this mode), so an ordinary user's private volumes are RAM disks.

11. **The host is closed to ordinary users in this mode.** Host files need
    SYSPRV whatever `vax.host.sysprv` says. On a remote terminal
    SPAWN/HOST is refused, whoever asks. EDIT there is for accounts with
    SYSPRV only, since a host editor is a host shell and SYSPRV is already
    what reaches the host: govax runs the configured editor on a
    pseudo-terminal of the host's and relays the connection's keys and the
    editor's output between them, the terminal's line editing set aside
    meanwhile, the window's size and type passed on, and the session's
    process waiting in the scheduler, so the others run (the author's
    decision, the review). The pseudo-terminal is opened with
    `golang.org/x/sys`, already a dependency, with no cgo. If that proves
    too difficult (Windows' pseudo-console is a different mechanism, and
    may be left out or come later), the plan falls back to refusing EDIT
    on a remote terminal, which the author allowed for. Writing govax's
    configuration (SET EDITOR, a saved SET PROMPT) is the operator's.
    Accounts without SYSPRV edit with CREATE and their own tools until
    there is an editor in Go ("Future work").

12. **The debugger is split in two.** DEBUG (and RUN/DEBUG, and an image
    linked /DEBUG) becomes a debugger for the image in the process that
    asked, in any process: its own session, eventpoints, and modes; its
    EXAMINE and DEPOSIT made with the process's own access, in user mode,
    so they reach what the image could reach; STEP, GO, and breakpoints its
    own, the other processes running meanwhile. What works the machine
    (physical and system memory, page table entries, the PSL and the
    privileged registers, another process's context, the interactive
    assembler writing into the kernel, INITIALIZE, GO and CALL of bare
    addresses, SET QUANTUM, freezing the scheduler) moves to a separate
    command that needs CMKRNL and is given at the console, a verb of
    govax's own, `SYSDEBUG`. Until Phase 149 does this, DEBUG is not
    available in multiuser mode. *(Resolved in Phase 149.)*

13. **Shutting down.** LOGOUT or the end of input at the console asks:
    "This will shut down the system and log out *n* users. Shut down? (Y
    or N) [N]", and the existing question about executing batch jobs after
    it. Yes broadcasts a notice, deletes each interactive process (its
    connection closes), ends the batch jobs as today, dismounts every
    volume, stops the listener, and exits. A signal to govax (SIGTERM,
    SIGHUP) does the same without asking. Ctrl/Y at the console is an
    interrupt for the operator's process, as at any terminal, not govax's
    end.

14. **A lost connection deletes its process**, with its subprocesses, as
    VMS deletes the process of a terminal that hangs up; its final status
    is SS$_HANGUP. No disconnected (virtual) terminals to reconnect to.
    STOP/ID of a session's process closes its connection.

15. **Configuration.** `--multiuser [address:]port` on the command line.
    New keys, each in `validConfigs` and under HELP CONFIGURATION KEYS:
    `vax.multiuser.maxusers` (the most interactive users besides the
    console; default 8), `vax.multiuser.address` (the address to listen on;
    default the loopback, so a bare port admits only this computer's own
    users until the key or `--multiuser 0.0.0.0:2222` opens it),
    `vax.multiuser.hostkey` (the host
    key's file), `vax.multiuser.idle` (minutes before an idle connection is
    closed; default none).

16. **A remote login is an interactive, remote one**: `PRC$M_INTER`,
    `JPI$_MODE` interactive, the INTERACTIVE and REMOTE identifiers
    (the console's keeps LOCAL). The process's name is the username, or
    the terminal's name (`_TTA3:`) when that name is taken in the group.
    Both unconfirmed until probed.

# Part C — The phases

| Phase | Topic | What it delivers |
|---|---|---|
| 141 | The plan; terminals as objects | This document; `corevms.Terminal`; no behavior changes |
| 142 | *(DCL API support, done meanwhile; not part of this program)* | |
| 143 | The terminal driver's line editing | `internal/ttline`; output queues and flow control; virtual lines |
| 144 | Interactive processes | A login on a terminal, by the job controller; logout; hang-up; SHOW USERS |
| 145 | The system loop | Process 1 as the system's process; the console as a session on `OPA0:`; wake-ups; shutdown; `--multiuser` with no listener yet |
| 146 | Commands in Go | Measurements; yield points; offloading; the audit of machine and host commands; per-session settings |
| 147 | SSH | `internal/sshline`; authentication; limits; the keys; the manual |
| 148 | Volumes and devices among users | MOUNT's four kinds; ALLOCATE; dismount at logout |
| 149 | The debugger in any process | DEBUG per process; the privileged machine command |
| 150 | Operators and users | REPLY, `$BRKTHRU` to each terminal, OPCOM on `OPA0:`, SET LOGINS, SHOW TERMINAL, Ctrl/T |
| 151 | Milestone and close-out | The milestone; the VMS probe round; USERS-GUIDE.md, VAX-VMS-INTERNALS.md, DEVIATIONS.md |

Each later phase has its own doc (planned 2026-12-05), which refines its
entry below and begins with a survey of the code as it then is:
[143](PHASE-143%20-%20terminal%20line%20editing.md), [144](PHASE-144%20-%20interactive%20processes.md), [145](PHASE-145%20-%20the%20system%20loop.md), [146](PHASE-146%20-%20commands%20in%20Go.md), [147](PHASE-147%20-%20SSH.md), [148](PHASE-148%20-%20volumes%20among%20users.md), [149](PHASE-149%20-%20debugger%20in%20any%20process.md), [150](PHASE-150%20-%20operators%20and%20users.md), [151](PHASE-151%20-%20multiuser%20close-out.md). The order is by need: 141, 143, and 144 are groundwork testable on
the single console; 145 makes the mode; 146 makes it safe and fair; only
then does 147 open a port. 148 to 150 don't depend on each other.

## Rules for every commit

- Without `--multiuser`, nothing an oracle sees moves. A subtask that must
  change single-user behavior says so in its log and why.
- Each subtask is complete and tested, is one commit, and is marked "(done
  DATE)" here or in its phase's doc.
- Multiuser tests run on virtual lines and the instruction-count clock,
  in the package that owns the code or a new one, not in the console
  suite; they follow the suite's rules where they must be there
  (`t.Parallel()` or `testproc.Isolate`). Only `internal/sshline`'s tests
  listen, on the loopback, on a port the system picks.
- A connection's goroutine touches a Terminal's queues, under its lock,
  and raises the wake-up. It calls nothing else. `go test -race` runs on
  the packages that have such goroutines.
- A rule chosen without a manual or a probe is logged as unconfirmed in
  its phase's doc and listed in DEVIATIONS.md.
- What no automated test can confirm (a real terminal's display, a real
  SSH client, the Windows console, signals, timing as a person sees it)
  goes to the author, who offered (2026-12-05) to test any feature as an
  end user. The subtask's closing message gives a short checklist, and
  the result is logged in the phase doc. Each phase doc lists its
  "Hands-on checks by the author".

## Phase 141 — subtasks (this phase)

1. **This plan**, reviewed by the author; the answers to "Questions for
   the review" written into the decisions. (done 2026-12-03)
2. **`corevms.Terminal`** (`corevms/termobj.go`): the type, the System's
   table of them by device, and `Environment.terminal`. Process 1's is
   made with it, named for its device. `consoleIn`, `consoleOut`,
   `consoleReader`, and `writeConsole` read through it. No behavior
   change. (done 2026-12-05)
3. **The read queue per terminal**: `terminalQueue`, `terminalBuffers`,
   `promptTerminal`, `serviceTerminal`, `pruneTerminalQueue`, and
   `waitForTerminalInput` move onto the Terminal; the scheduler's poll
   services every terminal that has a read. A test with two terminals on
   scripted inputs: a read of one doesn't wait behind a read of the other.
   (done 2026-12-05)
4. **The holder per terminal**: ATTACH's `Job.terminal` and
   `Attached`/`giveTerminal`/`returnTerminal` work on the job's Terminal;
   a channel assigned to a terminal device reaches that device's Terminal,
   not the caller's console (`ttdriver.go`), and one that has no line is
   offline (unconfirmed: the status). (done 2026-12-05)
5. **The name from the terminal**: `machine.consoleTerminal`,
   `corevms.nominalTerminal`, and `rms.consoleDeviceName` give way to the
   process's terminal's name; RMS decides "is this the terminal" by device
   class through its session, not by the name `TTA0`. The process-permanent
   names, `TT`, `JPI$_TERMINAL`, SHOW PROCESS, and `$GETDVI` follow. With
   a test that boots the console as `OPA0` and checks each. (done 2026-12-05)
6. **The interrupt key per terminal**: Ctrl/C and Ctrl/Y are noted on the
   Terminal they were typed at and offered to its attached process; the
   engine's single key remains as the console's way to stop a run in
   single-user mode. `HandleAttention` takes the terminal. (done 2026-12-05)
7. **`Line`**: the interface a Terminal talks to (read what has come
   without waiting, write, size, type, hang up, the wake-up), the host
   terminal's implementation over `attentionStdin` and `promptOutput`, and
   the virtual line for tests. (done 2026-12-05)
8. **Documents**: VAX-VMS-INTERNALS.md's terminal section; PLAN.md's
   index and a "multiuser program" section started. (done 2026-12-05)

## Later phases — the subtasks as now seen

Each list is refined when its phase is planned.

**Phase 143 — line editing.** (1) `internal/ttline`: the editor, its keys,
insert and overstrike, word and line erase, redisplay, recall, the echo of
each, with a table-driven test per key. (2) The active read on a Terminal:
prompt, length, terminators, no-echo, type-ahead taken first; `$QIO`'s
read modifiers that bear on editing (`IO$M_NOECHO`, `IO$M_NOFILTR`,
`IO$M_PURGE`, `IO$M_TIMED`, terminator masks) mapped onto it. (3) The
output queue: carriage control as now, high and low water, the writer's
wait, Ctrl/S and Ctrl/Q, Ctrl/O. (4) SET TERMINAL's characteristics that
the editor obeys (`/ECHO`, `/WIDTH` and wrapping, `/LINE_EDITING`,
`/INSERT` or `/OVERSTRIKE`, `/TYPE_AHEAD`), and the size from the line. (5)
DCL's recall buffer and RECALL. (6) The Windows console's
`lineDiscipline` replaced by `ttline`, the first real use. (7) Probe: a
captured VMS session's echo for each key, replayed as the oracle.

**Phase 144 — interactive processes.** (1) `System.StartInteractive`:
the job controller creates a detached LOGINOUT process on a Terminal for a
`Login` already begun, by the batch job's path, the two sharing one
function. (2) The CLI's interactive start (`CLIStartup`): the welcome and
last-login lines, SYS$LOGIN and the default directory, the login
procedures, then commands from the terminal; the prompt the session's own
(SET PROMPT per Shell). (3) Limits: the user limit, MAXJOBS and
MAXACCTJOBS, a full process table, each with its message. (4) Logout:
LOGOUT's report, the process deleted, the Terminal free for the next
login. (5) Hang-up: the line's end deletes the process tree, SS$_HANGUP.
(6) The process's interactive attributes (finding 23, Decision 16). (7)
SHOW USERS. (8) A test harness, `internal/multitest`: a booted system with
N virtual lines and scripts, each line fed when the machine is idle; the
first tests have two users with the classic console still process 1,
lending the CPU.

**Phase 145 — the system loop.** (1) The wake-up channel, raised by
lines, host programs' ends, and offloads; the idle loop waits on it and
the next timer instead of polling, with the instruction-count clock's
behavior unchanged. (2) `Machine.RunSystem`: the loop of Decision 3, with
the job controller's and the queue manager's polls in it. (3) Process 1's
change of role after boot (Decision 4): its name, its state, what it
owns. (4) The console session on `OPA0:`: the host terminal as a `Line`,
edited by `ttline`; STARTUP.COM's terminal device by mode. (5)
`--multiuser` parsed, the keys of Decision 15, the clock forced, the run
limits and one-shot commands refused, the capacity check of finding 19.
(6) What is refused once the system is up: INITIALIZE/VAX,
INITIALIZE/MEMORY, VMINIT, and for now DEBUG and the machine's commands,
with a message that says why. (7) Shutdown (Decision 13), by LOGOUT, by
signal, and with batch jobs executing. (8) `--stats` and SHOW SYSTEM with
many sessions. At this phase's end `govax --multiuser` runs with the
console alone, and the test harness logs users in on virtual lines with no
classic console.

**Phase 146 — commands in Go.** (1) Measure: each command in A.5's first
two rows on large inputs, the time the machine is held; the list of those
over a threshold (proposed: 50 ms). (2) `Context.Yield` and the yield
points in the file commands. (3) Offloading: the yield kind, the wait, the
opener that takes the baton back, first for one compiler, then the others
the measurements name. (4) `Context.ReadReply`, the screen's size, and
echo control through the session's Terminal (finding 13). (5) The audit of
finding 11: every verb and qualifier in `console.dcl` that reads or
changes the machine, classed as the operator's, privileged, or open, and
gated. (6) Decision 11's refusals and the forced host gate. (7) Settings:
which SET commands write govax's configuration, and who may. (8)
SPAWN/HOST/NOWAIT's polling in the system loop. (9) A fairness test: one
user's long compile and another's commands, the second's delay bounded.

**Phase 147 — SSH.** (1) `internal/sshline`: the server, one session
channel a connection, `pty-req`, `window-change`, `shell`, the refusals.
(2) The host key. (3) Authentication and its limits (Decision 6); the
banner (SYS$ANNOUNCE, if defined). (4) Connection to login: a `Line`
handed to `StartInteractive`, the terminal's type and size from the pty.
(5) Idle timeout, keep-alives, and closing on logout, STOP, and shutdown.
(6) Tests with the package's own client over the loopback, with `-race`:
login, a wrong password, a full system, a hang-up in the middle of a
command, two users at once. (7) A security review of the listener and of
what an unprivileged remote account can reach, before the phase closes.
(8) EDIT on a remote terminal for accounts with SYSPRV (Decision 11): a
host pseudo-terminal opened without cgo, on macOS and Linux first; the
relay between it and the `Line`, with the terminal's editing bypassed and
restored; the window's size and its changes passed on; the process's wait;
the editor ended when the connection hangs up or the process is deleted;
the refusal without SYSPRV. Its first step is a spike that opens a
pseudo-terminal and runs `vi` through it: if that or the relay proves too
difficult, EDIT is refused on remote terminals instead, and the log says
so. (9) USERS-GUIDE.md: a section on running a multiuser system, adding users,
and connecting.

**Phase 148 — volumes and devices.** (1) The mount's owner and kind in
`rms.MountTable`; `/SYSTEM`, `/GROUP`, `/SHARE`, and the private default
in the grammar and MOUNT, with govax's own mounts `/SYSTEM`. (2) Who may
reach a private volume: the owner's job; the status for others. (3) The
label's logical name in the right table. (4) DISMOUNT's rules and
privileges; a shared volume's count. (5) Dismount at process deletion and
at hang-up, with files open. (6) ALLOCATE and DEALLOCATE, and SHOW
DEVICE's states. (7) RAM disks made by ordinary users, within a quota.
(8) Probe: the messages and SHOW DEVICE lines for each kind.

**Phase 149 — the debugger in any process.** (1) Survey: every debugger
command classed as the program's or the machine's. (2) A debugger session
per process, in that process's DCL: its state off the one `Debugger`. (3)
Running under it: STEP, GO, and eventpoints by the process's own trace
and breakpoint faults, the scheduler not frozen. (4) Memory access with
the process's protection. (5) The machine command, `SYSDEBUG`: the
machine's commands moved to it, CMKRNL, the console only, and what it
does to the other processes while it holds the machine. (6) The debugger's
oracle held throughout; single-user DEBUG keeps the machine's commands
through an alias or a mode, so no script breaks (to be decided in its
plan).

**Phase 150 — operators and users.** (1) `$BRKTHRU` to one terminal, a
user's, all users', every terminal; SET BROADCAST obeyed. (2) REPLY
(`/ALL`, `/USER`, `/TERMINAL`, `/BELL`, `/ENABLE` and `/DISABLE`, `/TO`).
(3) OPCOM's messages on `OPA0:` and on terminals REPLY enables. (4) SET
LOGINS/INTERACTIVE. (5) SHOW TERMINAL of any terminal; SHOW USERS/FULL.
(6) Ctrl/T's status line. (7) Batch jobs' `/NOTIFY` to the user's
terminal.

**Phase 151 — milestone and close-out.** (1) The milestone, as a test
over SSH and on virtual lines. (2) The VMS probe round and its oracles.
(3) Load: eight users, the response time of a short command while others
compute, and what `PERFORMANCE.md` should say. (4) USERS-GUIDE.md,
VAX-VMS-INTERNALS.md (a section on terminals, sessions, and the system
loop), HELP. (5) DEVIATIONS.md's entry for the program. (6) Each phase's
"Where things stand" gathered into the follow-up list.

## Probes

**A constraint on every probe (2026-12-05).** The author's simh VAX runs
VMS without a license, which permits one login at a time. A probe there
can use only what one session at the console can do: its own commands,
its subprocesses, a logout followed by a new login, and messages to its
own terminal. Anything that needs two logins at once, or a login at a
terminal other than the console, cannot be run. Those rules come from the
examples printed in the manuals (the DCL Dictionary, the User's Manual,
the Internals book, the *Guide to System Security*, VSI's pages). Each is
marked "from the manuals' examples" in its phase doc and listed as
unconfirmed in DEVIATIONS.md.

What one console session can settle on VMS 7.1 or 7.3, gathered here so
that one round can serve several phases:

- The echo, byte for byte, of each line-editing key, in insert and
  overstrike mode, at the end of a line and in its middle; recall;
  Ctrl/O, Ctrl/T, Ctrl/X (Phase 143).
- LOGOUT's text, and the text from a login to the first prompt, at the
  console (Phase 144).
- SHOW USERS and SHOW USERS/FULL with one user logged in; SHOW TERMINAL;
  `F$MODE()`, and `F$GETJPI` of TERMINAL, MODE, and the rights, at the
  console (Phases 144 and 150).
- MOUNT private, `/SHARE`, `/GROUP`, and `/SYSTEM` by one user: the
  messages, SHOW DEVICE's lines, DISMOUNT, and, by logging out and in
  again, what logout does to each (Phase 148).
- REPLY to the console's own user and terminal, and REPLY/ENABLE at the
  console; a broadcast to oneself, sent by a subprocess, arriving in the
  middle of a line being typed (Phase 150).

What only the manuals' examples can settle:

- A login at a terminal that is not the console, and its LOGOUT; a second
  login of the same account (its process name, Decision 16); a login
  refused by MAXJOBS or MAXACCTJOBS (Phase 144).
- `F$MODE()`, `F$GETJPI`, and the rights identifiers at a terminal that is
  not the console, and the INTERACTIVE and REMOTE identifiers of a remote
  login (Phase 144).
- What a process receives when its terminal hangs up (Phase 144).
- Another user's access to a private, shared, or group volume, and
  DISMOUNT of a volume by a user who did not mount it (Phase 148).
- REPLY's messages as another user's terminal displays them, and SHOW
  USERS with several users (Phase 150).

## Future work (not planned)

- **TELNET**, with LOGINOUT's Username: and Password: dialogue, for
  terminal emulators and for the look of a VMS login. A second maker of
  `Line`s; should listen on the loopback only.
- **An editor in Go** (EDT's line mode from its manual, or a small screen
  editor), so remote users without SYSPRV can edit, and those with it
  needn't leave the emulated system.
- **EDIT through a pseudo-terminal on Windows**, if Phase 147 leaves it
  out.
- **Disconnected terminals**: a lost connection's process kept, and
  reconnected at the next login (VMS's virtual terminals).
- **Public-key logins**, and SET PASSWORD's rules for expiry and
  lifetimes that Phase 95 left. *(SET PASSWORD was done in Phase 151; expiry
  and lifetimes are planned as Phase 153.)* *(Resolved in Phase 153 for
  expiry and lifetimes; public-key logins remain future work.)*
- **MAIL and PHONE.**
- **The single console on the same footing**: readline replaced by
  `ttline` there, and the classic console's DCL made a session, so that
  govax has one kind of DCL process in both modes (Question 7). *(Decided in Phase 151,
  subtask 8: the terminal is planned as Phase 152; the console's DCL as a
  session stays future work.)* *(Resolved in Phase 152 for the terminal.)*

## Questions for the review

1. **The address.** Should `--multiuser 2222` listen on every interface,
   or on the loopback until `vax.multiuser.address` (or
   `--multiuser 0.0.0.0:2222`) opens it? Proposed: the loopback.
2. **The console as a session** (Decision 4): in multiuser mode the
   operator at `OPA0:` is an ordinary interactive process and process 1 is
   the job controller. Agreed? And what should process 1 be called there
   (proposed: `JOB_CONTROL`)?
3. **The machine command's name** (Decision 12). VMS's nearest are
   ANALYZE/SYSTEM (which only looks) and XDELTA (which isn't a command).
   Proposed: a verb of govax's own; `SYSDEBUG` is the working name.
4. **Editing for remote users.** Until there is an editor in Go, is "no
   EDIT on a remote terminal" acceptable, or should the host's editor be
   offered to accounts with SYSPRV through a pseudo-terminal?
5. **SYSTEM over the network.** May SYSTEM log in remotely, if it has a
   password? Proposed: yes, as on VMS.
6. **Terminal names** (Decision 5): `TTcu:` with eight units a
   controller, the console `OPA0:`. Agreed?
7. **One footing for both modes.** Should the program end by moving the
   single-user console onto sessions and `ttline` too? Proposed: decide at
   the close-out, when the cost is known.
8. **TELNET**: future work as proposed, or dropped?
9. **The default user limit**: 8.
10. **Order.** Is the debugger (Phase 149) wanted before SSH (147), so the
    console never lacks DEBUG in a mode people can reach? Proposed: no,
    the order above.

## The review (2026-12-03)

The author agreed to every proposed answer, with one change (question 4).

1. **The address**: the loopback, until `vax.multiuser.address` or an
   address on the command line opens it.
2. **The console as a session**: agreed. Process 1 is `JOB_CONTROL` in
   multiuser mode.
3. **The machine command**: `SYSDEBUG`.
4. **Editing for remote users**: not the proposed refusal. EDIT is
   allowed on a remote terminal for accounts with SYSPRV, through a
   pseudo-terminal, "but we may have to change that plan if it becomes too
   difficult" (Decision 11; Phase 147's subtask 8, which begins with a
   spike and names the fallback).
5. **SYSTEM over the network**: allowed, if it has a password.
6. **Terminal names**: `TTcu:`, eight units a controller; the console
   `OPA0:`.
7. **One footing for both modes**: decided at the close-out.
8. **TELNET**: future work.
9. **The default user limit**: 8.
10. **Order**: as planned, SSH (147) before the debugger (149).

## Where things stand

Phase 141 is done: every subtask is finished. The program continues in
Phase 143 (line editing). Carried forward:

- **To Phase 145**: STARTUP.COM defines the console's device record as
  `tta0`; a console named OPA0 needs its record defined (the tests of
  subtask 5 define it themselves).
- **To Phase 143**: the Terminal still writes straight to its line
  (`Terminal.write`); the output queue, flow control, and echo are
  Phase 143's. Nothing reads a line's size or type yet.
- **To Phase 144**: a key no process takes waits on the Terminal
  (`TakeInterrupt`) for an interactive process's DCL to act on.
- **To Phase 145**: `System.Wake` exists and the idle wait selects on
  it, but nothing else raises it; the system loop's other wake-ups
  (host programs, offloads) are Phase 145's.

## Progress log

- **2026-12-03** — Survey and plan written at the author's request, with
  the author's two steers of the same day (process 1 need not be special;
  the debugger's privileged functions may move to a separate command).
- **2026-12-03** — Reviewed. The author agreed to the proposed answers to
  all ten questions but the fourth: EDIT on a remote terminal is to be
  allowed for accounts with SYSPRV through a pseudo-terminal, with leave to
  change that if it proves too difficult. Decisions 4, 11, 12, and 15,
  Phase 147's subtasks, and "Future work" were changed to match, and "The
  review" added. Subtask 1 is done.
- **2026-12-05** — Work begins. The plan's note that the program was not
  to be implemented is removed at the author's word, and its later phases
  renumbered 143 to 151, Phase 142 having gone to DCL API support.
- **2026-12-05** — Subtask 2: `corevms.Terminal` (`termobj.go`), a
  terminal device's name and the host streams its line is made of, with
  the buffer its input is read through. The System keeps a table of them
  by device name (`AddTerminal`, `Terminal`, which takes any spelling,
  `_TTA0:` or `tta0`); `NewConsoleTerminal` makes the console's, `TTA0`,
  and enters it. `Environment`'s `consoleIn`, `consoleInBuf`, and
  `consoleOut` fields are gone: a process has a `terminal`, or none, and
  `consoleIn()`, `consoleOut()`, `consoleReader`, and `writeConsole` read
  through it. Process 1 is made on the console's Terminal
  (`NewEnvironmentOn`, from DCL's `newProcessOne` and the machine's
  `NewProcessOne`); a subprocess or detached process `$CREPRC` makes shares
  its creator's Terminal object, where it used to copy the two streams.
  `NewEnvironment` and `NewSubprocess` keep their stream arguments, for
  the tests and callers that give a process streams of its own: those
  make a Terminal in no table. The input buffer is still the System's per
  stream (`terminalReader`), so Terminals on one stream share it; it moves
  onto the Terminal with the read queue in subtask 3. corevms's tests set a
  process's streams through two test helpers (`setConsoleIn`,
  `setConsoleOut`) that give it a Terminal of its own, as assigning the
  fields did. `TestTerminal_console` and `TestTerminal_none`. Nothing an
  oracle sees moves; the full suite passes.
- **2026-12-05** — Subtask 3: the read queue per terminal. A Terminal
  holds its input buffer (made at its first read, filling through
  `unchargedReader` as before) and its queue of reads; the System's
  per-stream `terminalBuffers` and its one `terminalQueue` are gone. The
  System keeps instead `reading`, the terminals that have reads in their
  queues, in the order they came to have one (`pushRead` and `removeRead`
  keep it), so the scheduler's look before each choice
  (`serviceTerminals`), the pruning of cancelled `$QIO` reads
  (`pruneTerminalQueues`), and the idle loop's wait for a key
  (`waitForTerminalInput`, now waiting for any of those terminals' inputs)
  touch those terminals and no others, and cost nothing when none reads.
  `promptTerminal` became `Terminal.promptHead`, and `serviceTerminal` and
  `dropTerminalRead` take the terminal. One change in what is shared: two
  Terminal objects on one input stream no longer share a buffer. In govax
  that never happens (every process of the console's job shares the
  console's Terminal object); corevms's tests that gave two processes one
  stream now give them one Terminal. `TestTerminal_twoTerminals`: two
  terminals on scripted inputs, each read's prompt written at once to its
  own terminal, a line at the second ending its read's wait while the
  first's goes on waiting, the idle wait seeing the second, and the list of
  terminals with reads following both. VAX-VMS-INTERNALS.md's 7.12 says a
  terminal is an object with its own queue. The full suite passes.
- **2026-12-05** — Subtask 4: the holder per terminal, and channels to
  their devices. *The holder.* The plan had the holder move onto the
  Terminal. It stays on the Job instead (`Job.terminal` renamed
  `Job.holder`), because a job with no terminal, a batch job, still has
  ATTACH among its processes, and in the multiuser system a terminal and a
  job are one to one anyway. What is new is the link from the terminal: a
  Terminal has an `owner`, the job of the first process made on it as a
  job's master (`NewEnvironmentOn`), cleared when that master is deleted
  (`endJob`), and `Terminal.Attached` is the process its owner's holder
  names, which is what subtask 6's interrupt keys need. A detached
  process `$CREPRC` makes still shares its creator's Terminal object and
  doesn't own it. *Channels.* A `$QIO` on a terminal channel reaches that
  device's Terminal (`channelTerminal`): the read, the prompt, the write,
  the type-ahead count, and the pending read's place (`queueTerminalRead`
  takes the Terminal, and the queue's prompts, service, and idle wait use
  the Terminal's own streams rather than the reading process's). A
  process on a terminal in no table (made from streams by
  `NewEnvironment` or `NewSubprocess`, as corevms's tests and the
  console's test processes are) has that terminal stand for the console's
  device, TTA0, as before. A terminal device with no Terminal is offline:
  a read or write is SS$_DEVOFFLINE as the `$QIO`'s status, sense and set
  mode still working on the device record (unconfirmed; DEVIATIONS.md's
  new Phase 141 entry). That is the one change single-user govax can see,
  and only for a terminal device DEFINE/DEVICE made beside TTA0. A process
  with no terminal that assigns TTA0 now reaches the console, where it read
  nothing and wrote nowhere before; no such process exists outside tests.
  `TestTerminal_channels` (TTA1's write, read, and queue its own; TTA2
  offline) and `TestTerminal_attached`. VAX-VMS-INTERNALS.md's 7.12 says
  both.
- **2026-12-05** — Subtask 5: the name from the terminal. The System
  knows its console's device name (`SetConsoleDevice`, `ConsoleDevice`;
  TTA0 by default), which `NewConsoleTerminal` names the console's
  Terminal for, OPCOM's operator terminal is, and a process on a terminal
  in no table stands for. A process's `Terminal` name is set from its
  Terminal when it is made (`newEnvironment`), so JPI$_TERMINAL, SHOW
  PROCESS, and the process-permanent files LOGINOUT's step opens
  (`OpenTerminalFiles`, and so `$GETDVI` of SYS$COMMAND) follow it.
  `machine.consoleTerminal` became the machine's `consoleDevice`, set by
  `Machine.SetConsoleDevice`, which defines process 1's process-permanent
  names anew and gives the name to each new System. `nominalTerminal`
  remains only as `NewProcess`'s default, which `newEnvironment`
  replaces. *RMS.* `rms.consoleDeviceName` is gone: RMS asks its
  DeviceOpener, when it is also a `TerminalFinder` (the Environment is),
  whether a device is a terminal (class DC$_TERM, or the process's own
  terminal, which STARTUP.COM may not have defined yet) and whether it is
  the process's own. `$OPEN` and `$CREATE` bind the console stream for
  its own terminal only; `$RENAME` is RMS$_IOP for any terminal (it was
  for TTA0 only). With nothing to ask, as in rms's own tests, the terminal
  is TTA0. Both rules are unconfirmed and listed in DEVIATIONS.md's Phase
  141 entry; single-user govax sees them only for a terminal device
  DEFINE/DEVICE made beside TTA0. `TestTerminal_consoleName` (corevms: a
  process on OPA0 and its JPI$_TERMINAL, SHOW PROCESS, `$GETDVI` of
  SYS$COMMAND, SYS$OUTPUT, and TT, OPCOM's terminal, and which devices
  are terminals and its own), `TestTerminalDevice_fromTheSystem` (rms), and
  `TestSetConsoleDevice` (machine: process 1 on OPA0 through two INITs).
  VAX-VMS-INTERNALS.md's 7.12 says where the name comes from. Nothing an
  oracle sees moves; the full suite passes.
- **2026-12-05** — Subtask 6: the interrupt key per terminal. A Terminal
  notes a Ctrl/C or Ctrl/Y typed at it (`Terminal.Interrupt`, safe from
  any goroutine: two atomics on the Terminal and a flag on the System,
  `interruptNoted`). The scheduler's look before each choice
  (`pollEvents`) offers each noted key once (`offerInterrupts`, in the
  order of the terminals' names, one atomic load when none was typed) to
  the System's `TerminalAttention`, which the machine sets to its
  `Hooks.HandleAttention`; a key nobody takes is left pending on the
  Terminal for the command interpreter of the process it is attached to
  (`PendingInterrupt`, `TakeInterrupt`), which Phase 144's interactive
  processes will read. A Ctrl/C or Ctrl/Y AST now remembers the Terminal
  its channel reaches, and a key goes only to the ASTs enabled on
  channels to the terminal it was typed at (`System.AttentionAt`, which
  replaces `AttentionAny`; `Environment.Attention` takes the terminal,
  nil for any). A process on a terminal in no table has its channels to
  the console's device reach the console's keys, as before.
  `Hooks.HandleAttention` takes the terminal: the engine's key stays the
  console's way to stop a run, and `Machine.HandleAttention`, the
  engine's handler, offers it as typed at the console's Terminal
  (`System.ConsoleTerminal`). DCL's `HandleAttention` acts on the
  console's keys as before and gives another terminal's only to its
  ASTs, no DCL reading another terminal yet. One change single-user govax
  could see: an AST enabled on a channel to a terminal device DEFINE/DEVICE
  made beside TTA0 no longer takes the console's keys, as on VMS, where
  a key goes to the terminal it was typed at. `TestTerminal_interrupts`
  (corevms, with `-race`: a key from another goroutine, TTA1's AST and not
  the console's, a key left pending once, the console's key reaching a
  process on a terminal in no table, the hook) and
  `TestHandleAttention_terminal` (machine). VAX-VMS-INTERNALS.md's 7.12
  says it. The full suite passes.
- **2026-12-05** — Subtask 7: `Line` (`corevms/line.go`), the connection a
  Terminal talks to: `io.Reader` and `io.Writer`, `Size`, `Type`,
  `HangUp`, and `SetWakeUp`, the function the line's own goroutine calls
  when keys come or it hangs up. "Read what has come without waiting" is
  `TerminalSource`'s `Ready`, which a Line implements when it can say
  (the host's and the virtual line do): a Line that can't (a script, a
  file) is read when a read comes, as such inputs always were, so `Ready`
  stays out of the interface rather than making every line claim to know.
  A Terminal is made on a Line (`NewTerminalOn`, `NewConsoleTerminalOn`);
  `NewTerminal`'s two streams become a stream line (`newStreamLine`,
  which is a TerminalSource only when its input is, and whose hang-up
  ends its reads). The Terminal's `in` and `out` are the line's two
  halves, nil where a stream was nil, so every nil check stands.
  `AddTerminal` gives the line the System's wake-up (`System.Wake`, a
  one-slot channel), which an interrupt key also raises, and the idle
  wait for a key (`waitForTerminalInput`) selects on it beside its 1 ms
  poll: a key ends the wait at once instead of within the millisecond.
  `VirtualLine`, exported for other packages' tests: `Feed`, `Output`,
  `TakeOutput`, `Resize`, `HungUp`; a read with nothing fed waits until
  something is or the line hangs up. In cmd/govax, `hostLine` is the host
  terminal over `attentionStdin` (keys, `Ready`, the hang-up as `Close`)
  and `promptOutput` (output, and the window's size through its `Fd`),
  with TERM as its type; the pump calls the wake-up for each key it
  delivers and when the input ends. The console's Terminal is on
  dclshell's `consoleLine`, whose keys and output are still `In` and
  `Out` as they are when read and written (tests replace them), and whose
  size, type, hang-up, and wake-up are the host line's
  (`Interpreter.HostLine`, set by main.go at a terminal). Nothing an
  oracle sees moves: nothing reads a size or type yet, and nothing hangs
  a line up. `TestVirtualLine`, `TestTerminal_line` (a stream line's
  readiness as before; a process on a virtual line waiting in the
  scheduler, and a feed from another goroutine ending the idle wait),
  `TestConsoleLine` (dclshell), and `TestHostLine` (cmd/govax); `go test
  -race` passes on corevms, dclshell, and cmd/govax. The full suite
  passes.
- **2026-12-05** — Subtask 8: the documents. VAX-VMS-INTERNALS.md's
  section 7.12, whose terminal paragraphs subtasks 3 to 7 had added, was
  rewritten to the style guide (`docs/planning/STYLE-GUIDE.md`): one idea
  a sentence, fewer possessives, lists for the holder's cases and a
  line's parts; its headings and code blocks are unchanged, and no fact
  changed. PLAN.md's index entry for this phase records what it did, and a
  new section, "The multiuser program", summarizes the program and this
  phase. Phase 141 is done.
- **2026-12-05** — The program's later phases planned, each in a doc of
  its own (Phases 143 to 151), at the author's request. Each doc links
  back here, refines its entry in "Later phases", and begins with a
  survey (subtask 1) that brings the plan up to date and settles the
  phase's requirements. PLAN.md's index lists them.
- **2026-12-05** — The author's note on probes: the simh VAX has no
  VMS license, so it permits one login at a time. "Probes" now separates
  what one console session can settle from what only the manuals'
  examples can, and Phases 143, 144, 148, 150, and 151 follow it. A rule
  from the manuals' examples is marked so in its phase doc and listed as
  unconfirmed in DEVIATIONS.md.
- **2026-12-05** — The author offered to test any feature as an end user
  where automated tests cannot confirm it. A rule for every commit says
  how such checks are handed over and recorded, and each later phase doc
  lists its "Hands-on checks by the author".
