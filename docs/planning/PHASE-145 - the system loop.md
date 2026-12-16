# Phase 145 — Multiuser: the system loop

**Status:** done 2026-12-06. Planned 2026-12-05; subtask 1, the survey,
reviewed by the author on 2026-12-06 ("The review"). The author's
hands-on checks went well (2026-12-06), and the one defect they found is
fixed (the progress log's last entry).

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 145 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, including what Phases 143 and 144 delivered, checks each
requirement below against it, settles the open questions, and rewrites the
requirements and subtasks as the phase's decisions before any other work
starts. Part A below is the survey. Part B, the decisions, replaces the
proposed requirements.

## Goal

`govax --multiuser` starts a system that runs on its own. Once the system
has booted, the main goroutine runs a loop that steps the engine while any
process is computable and otherwise waits for a wake-up or the next timer.
No session drives the machine, so no session's waiting can stop it.
Process 1 becomes the job controller, `JOB_CONTROL`. The operator's
session is an interactive process on `OPA0:`, the host terminal, like any
other user's. Logging out at the console shuts the system down after a
question. There is no network listener yet (Phase 147).

## Starting point

- **The wake-up** (Phase 141): `System.Wake` is a one-slot channel. Lines
  call it when keys arrive, and so does an interrupt key. The idle wait
  for a key (`waitForTerminalInput`) selects on it beside its 1 ms poll.
- **The console's name** (Phase 141): `Machine.SetConsoleDevice` names
  the console's Terminal and process-permanent names. STARTUP.COM still
  defines the device record as `tta0` (carried forward from Phase 141).
- **The host terminal as a line** (Phase 141): `hostLine` in cmd/govax,
  over `attentionStdin` and `promptOutput`; the console's Terminal uses it
  for its size, type, hang-up, and wake-up.
- **The line editor** (Phase 143) and **interactive processes** (Phase
  144), with `StartInteractive` and the multiuser test harness.
- **Today's turn-taking.** Process 1's DCL lends the CPU between its
  commands and while its prompt waits (`dclshell/dcllend.go`,
  `readCommandLine` in `cmd/govax/main.go`). In the debugger's prompt,
  INQUIRE, the pager, and EDIT, nobody runs (finding 1).

## Governing decisions (Phase 141)

- **Decision 3, the system loop.** The main goroutine steps the engine
  while any process is computable, and otherwise waits on one wake-up
  channel and the next timer, as the null process's time. Connections'
  goroutines raise the wake-up; they never touch the machine. The baton
  (one of the loop and the interpreters' goroutines runs at a time)
  stays.
- **Decision 4, process 1 and the console.** Process 1 boots the system
  as today, then becomes `JOB_CONTROL`: it creates interactive processes,
  owns what is the system's, never logs out, and hibernates. The
  operator's session is an interactive process on `OPA0:`, logged in as
  `--user`'s account.
- **Decision 9**: the scheduling rules do not change; the host's clock is
  always on in multiuser mode.
- **Decision 13, shutting down**: LOGOUT or the end of input at the
  console asks "This will shut down the system and log out *n* users.
  Shut down? (Y or N) [N]", then the existing question about batch jobs.
  SIGTERM and SIGHUP shut down without asking. Ctrl/Y at the console is
  an interrupt for the operator's process.
- **Decision 15, configuration**: `--multiuser [address:]port`, and the
  keys `vax.multiuser.maxusers` (default 8), `vax.multiuser.address`
  (default the loopback), `vax.multiuser.hostkey`, and
  `vax.multiuser.idle`. *(Superseded in Phase 187: `--multiuser` takes
  no value, `--ssh [address:]port` and `vax.multiuser.ssh` give the
  SSH listener, and `vax.multiuser.address` and `vax.multiuser.port`
  are retired.)*

## Sources

This phase is about govax's own structure, not VMS's behavior: no manual
or probe is needed for the loop, process 1's role, or the console's line.
What VMS shows of them is already settled. JOB_CONTROL is a detached,
hibernating process (Internals book, 23.1), and an interactive process's
attributes and texts come from Phase 144's probe. The shutdown's question
and notice are govax's own (Decision 13); VMS's SHUTDOWN.COM is a
procedure that govax does not imitate.

Read for the survey: `corevms/idle.go`, `lend.go`, `waits.go`
(`pollEvents`, `retryWaiters`), `terminal.go` (`waitForTerminalInput`),
`termobj.go`, `interactive.go`, `driven.go`; `dclshell/dcllend.go`,
`subcli.go`, `spawnhost.go`; `cmd/govax/main.go` (`run`,
`readCommandLine`, `confirmEnd`), `attention.go`, `hostline.go`,
`linediscipline.go`, `authorization.go`, `clockdefault.go`, `grammar.go`,
`audit.go`, `stats.go`; `internal/multitest`; STARTUP.COM;
gopackages' option parser (v0.1.5).

# Part A — The survey

## A.1 The idle path

When the scheduler finds no computable process it calls `System.idle`,
which, in order:

1. On the instruction-count clock, with a process waiting for the host's
   time (`hostTimedWaiter`), waits in the host for up to 50 ms
   (`hostWait`), testing the waits every 2 ms and moving the clock by the
   host's time, no further than the next timer.
2. Moves time on to the next timer, up to 64 times (`IdleUntil`: a jump on
   the instruction-count clock, a sleep of up to 50 ms on the host's).
3. With no timer, and a read of a terminal waiting, waits for a line for
   up to 50 ms (`waitForTerminalInput`): a select on `System.wakeup` and a
   1 ms timer, looping until a source is ready.
4. With no timer, `hostWait` again, then on the host's clock a 2 ms nap
   (`idleNap`).
5. Makes every waiting process computable (`retryWaiters`): each runs its
   service's XFC again, and the first is chosen.

**Findings.**

- **Only lines raise the wake-up.** `Wake` is called by a line's key or
  hang-up and by an interrupt key. A SPAWN/HOST/NOWAIT program's end is
  noticed by DCL's `pollHostJobs`, between commands and while process 1's
  prompt waits. A driven terminal's output drain does not wake anyone:
  a process waiting to write (`System.writing`) counts as waiting for the
  host's time, so step 4's `hostWait` polls it every 2 ms.
- **The idle machine spins.** With every process waiting and no timer,
  each pass of `idle` ends in `retryWaiters`, which runs every waiter's
  XFC again: on the host's clock about every 2 ms (step 4's nap), and
  on the instruction-count clock at once. For a multiuser system that is
  idle most of the time, that is hundreds of rounds a second of
  instructions that do nothing.
- **Step 3's poll.** The wait for a key already selects on the wake-up,
  but it also polls every millisecond, because the console's line before
  Phase 141 had no wake-up. Every line now has one (`hostLine`, the
  virtual lines, the driven terminal), so the poll is a fallback only.

## A.2 Who runs the machine today

Process 1's DCL runs on the main goroutine, between machine runs. It
lends the CPU (`dcllend.go`): `LendCPU` puts process 1 in a wait (LEF,
`hostTimed`, ASTs ignored) or makes it yield, and `lendCPU` steps the
engine (`BeginStep`, `StepMachine`, `ReportStop`) until the scheduler
chooses process 1 again. Three callers use this:

- `commandBoundary`, after each command (a yield);
- `LendWhileIdle`, after a command at level 0, up to 50 ms;
- `LendWhileReading`, while `readCommandLine`'s goroutine reads the
  prompt's line, with `HostIdle` waits of 10 ms when nothing runs.

The harness of Phase 144 (`multitest.System.Run`) adds a fourth,
`LendUntil`, with no time limit: it lends, calls `PollEvents`, types each
Line's next step, and lends again. It is already a system loop driven
from process 1's side, and it works with several sessions at once.

**The baton is already in place.** A session's DCL (a LOGINOUT process's
CLI, `subcli.go`) runs on a goroutine of its own and is entered from the
engine: the CLI stub's XFC calls the shim, which hands the CPU to the
interpreter and blocks until the interpreter hands it back (`cliYield`).
So whoever steps the engine drives every session's DCL as well, one thing
running at a time. The loop of Decision 3 needs no new handover. It
needs only to step the engine with process 1 out of the way.

**Findings.**

- **Process 1's lending wait is host-timed.** While process 1 lends, its
  wait makes `hostTimedWaiter` true, so `idle` takes the `hostWait`
  path and polls every 2 ms. That is right for a WAIT's time, and wrong for
  a process that is to hibernate for good.
- **`retryWaiters` would wake process 1.** It makes every waiter
  computable, process 1's lending wait among them, and the scheduler may
  then choose process 1, which ends a lending. In a loop where process 1
  must never run, the retry must pass it over.
- **The machine stops in five places**, even with lending (finding 1):
  the debugger's prompt, the interactive assembler's, INQUIRE and the
  pager at process 1's terminal, EDIT, and SPAWN/HOST. In multiuser mode,
  DEBUG and ASM are refused (Decision 4; B.6), and INQUIRE and the pager in
  a session read its terminal through the CLI's read, which waits in the
  scheduler. EDIT and SPAWN/HOST at the console still stop the machine
  while the host program runs. That is Phase 146's (fairness) and Phase
  147's (EDIT through a pseudo-terminal), and is logged here, not fixed.

## A.3 The console's terminal today

- At a prompt, readline reads the line, with the terminal in raw mode
  (`attentionStdin.rawMode`). Otherwise, on macOS and Linux the terminal
  is in its ordinary mode, which makes Ctrl/C and Ctrl/Y signals
  (`installKeySignals`). The Windows console stays raw for the whole
  session, and `lineDiscipline` edits a program's reads with
  `internal/ttline`.
- `attentionStdin`'s pump is the one reader of the terminal: it hands
  bytes on through a channel to readline's `promptReader` and to the
  programs' reads (`Console.In`), and calls the System's wake-up.
- `promptOutput` keeps what other processes write from garbling a line
  that readline is editing.
- `hostLine` is a `corevms.Line` over the two, but not a `KeyLine`: the
  console's Terminal is not driven. Its reads go through `Console.In`, and
  it asks the hostLine only for its size, type, hang-up, and wake-up.
- The prompt's history is kept in host files, one per mode
  (`history.go`).
- Ctrl/Y at the prompt ends govax (`aborted`), after `confirmEnd`'s
  question about executing batch jobs; a second Ctrl/Y while govax ends
  exits at once (`forceExit`).

**Finding.** A session's terminal is a driven Terminal: its keys arrive
raw through `KeyLine.SetKeys`, and govax's driver echoes and edits them
(Phase 143). For the console to be a session like the others, the host
terminal must be a `KeyLine`. It must be raw for the whole session, as
the Windows console already is, so that Ctrl/C and Ctrl/Y arrive as
bytes, and the pump must push its keys to the driver. readline,
`promptOutput`, the history files, and `lineDiscipline` are not used on
that path. `lendTerminal`, which gives a host program the terminal in
the host's ordinary mode and takes it back, still applies.

## A.4 Boot, login, and the console's device

`run` boots in this order: the authorization file and `checkLogin` (the
password, asked at the terminal or taken from `GOVAX_PASSWORD`, before
the machine exists; *no password since 2026-12-06, Phase 149's log*); the queue file; `console.New` and `Init`; the system
volume, the grammars, `--mount`, and the default volume; the run limits;
STARTUP.COM (INITIALIZE/VAX, INITIALIZE/MEMORY, the device records); the
page file; `vax.startup.procedure`; the queue manager (not for a one-shot
command); process 1's login as `--user` (`Console.LogIn`, with SYSTEM's
home from the default volume's directory); the banner's last-login line;
the login procedures; the one-shot command; and the prompt loop.

**Findings.**

- **The password needs nothing of the machine.** It is checked before
  boot, and the result is a username that may log in. A console session
  started after boot can be logged in with `BeginLogin` on that username,
  with no second question (open question 1).
- **SYSTEM's home is chosen in `Console.LogIn`**, from the default
  volume's directory when the account is SYSTEM. A session's home comes
  from its `InteractiveLogin`, so the console session needs the same
  choice made for it.
- **STARTUP.COM's device record is always TTA0.** The harness calls
  `SetConsoleDevice("OPA0")` before STARTUP.COM, so the logical name TT
  is `_OPA0:`. STARTUP.COM still defines `tta0`, and that record then
  becomes the first terminal unit when `SetInteractiveLimit` makes the
  units, while OPA0 has no device record at all. The procedure can take
  the console's name from TT, so that one STARTUP.COM serves both modes.
- **Process 1 is the job controller already** (`jobController` is slot
  1), and it owns the console Terminal. A session on OPA0 needs that
  Terminal, or a new one on the same device, owned by its own job.

## A.5 Commands only process 1 may give

`processOneCommands` (ASM, ASSEMBLE, DEBUG, INITIALIZE/MEMORY, whose old
name VMINIT is an alias, INITIALIZE/VAX, SET QUANTUM) and the machine's
GO and CALL (`Hooks.ProcessOneOnly`) are refused in any DCL that is not
process 1's, with `%VAX-E-NOTSUBPROC, ... is not available in a
subprocess`. Every session's DCL is a sub-CLI. So in multiuser mode,
where nobody's DCL is process 1's, all of them are refused already, in
every session, the operator's included, but with a message that gives
the wrong reason.

The other console commands that touch the machine (SET DEBUG's traces,
SAVE and LOAD, PRINT of memory, SET and SHOW of its state) are Phase
146's audit (finding 11).

## A.6 Host programs

SPAWN/HOST/NOWAIT's programs are kept on the Interpreter (`hostJobs`),
which every DCL shares, and `pollHostJobs` writes what they wrote through
whichever Shell is current. In process 1's DCL that is always process
1's. In multiuser mode, a session's DCL polls at its own command
boundaries, so a session sees its programs' output then. A program's
output that arrives while the session's prompt waits is not shown until
the next command. Moving the polling into the loop is Phase 146's
subtask 8. This phase raises the wake-up when a program ends (B.1), so
that the loop is not asleep when it does.

## A.7 Shutting down today

EXIT, LOGOUT, and Ctrl/Y in process 1 end govax. With batch jobs
executing, `confirmEnd` asks first at a terminal, or, without one, ends
them. Then `run`'s deferred calls close process 1's files (`EndSession`),
dismount every volume (`DismountAll`), and free the RAM disks, and
`printStats` writes the statistics.

**Finding (single-user too).** govax catches SIGINT and SIGQUIT (Ctrl/C
and Ctrl/Y in the terminal's ordinary mode) but not SIGTERM or SIGHUP. Go
ends the program on either at once, with no deferred call run, so the
volumes' pending writes never reach their containers. Closing the
terminal window sends SIGHUP. This is the same loss the memory notes for
a govax killed through a pipe.

## A.8 The command line and configuration

- **Options** are gopackages' (`cmd/govax/grammar.go`). gopackages v0.1.5
  has no option whose value may be left out: a string option always
  takes one, and a Boolean option takes one only in the `--name=value`
  form. So `--multiuser [address:]port`, with the port optional, cannot
  be written as one option without a change to gopackages.
- **The keys** are audited in `cmd/govax/audit.go` (`configKeys`), with
  their kinds and validators, and documented in `configuration.hlp`
  (`TestConfigKeysHaveHelp`).
- **The clock**: `defaultHardwareClock` makes the host's clock the default
  only for an interactive console, with `settings.SetDefault`, so a
  configured `vax.hardware.clock` wins.
- **The run limits** (`--instruction-limit`, `--time-limit`) apply to the
  one-shot command and the prompt (`ApplyRunLimits`).
- **Capacity** (finding 19). A process costs 231 pages of S0. With
  STARTUP.COM's sizes, 34 processes fit beside process 1. *(Subtask 6
  found the figure stale: 215 pages, 36 processes; see the log.)* The default of
  8 users fits, and each user may still have three subprocesses. Nothing
  checks the limit against the room today: `SetInteractiveLimit` makes
  the units whatever the number.

## A.9 Reports

`--stats` (`printStats`) reads the engine's counters and the System's
charged and null time. None of these assume one console, and they are
written once, at the end. SHOW SYSTEM lists every process in the table,
with its state. A session's master and JOB_CONTROL in HIB need only a
check with sessions logged in.

## A.10 Keeping single-user govax unchanged

Everything this phase adds is reached only with `--multiuser`, except two
things:

- the idle wait of B.1, which replaces the host's-clock naps and polls in
  both modes. On the instruction-count clock, where every oracle runs,
  `idle` stays as it is, and a test (subtask 2) shows it.
- the handling of SIGTERM and SIGHUP (B.7), a fix of A.7's finding that
  applies to both modes, subject to the review.

The two modes share the code below the front end: corevms, the sessions'
DCL, the line editor, and the step functions. They differ in who calls
them. Single-user govax keeps `run`'s prompt loop and process 1's
lending. Multiuser govax calls `RunSystem` after boot. The harness gains
a mode with no classic console, so that the loop is tested without a
terminal.

# Part B — Decisions

Reviewed by the author on 2026-12-06 (see "The review"). "D.n", here and in Part A,
names decision n. "Unconfirmed" marks a rule that no manual or probe
settles; each becomes an entry in DEVIATIONS.md when its subtask lands.
"govax's own" marks a rule that is govax's by design, with no VMS
counterpart to match.

1. **Wake-ups and the idle wait** (A.1; subtask 2). On the host's clock,
   when no process is computable, `idle` waits in one place: a select on
   `System.wakeup` and a timer set for the next timer's due time, at
   most `idleWaitLimit` (50 ms) away. Then it calls `pollEvents` and asks
   the scheduler again. Only after that wait does it fall back on
   `retryWaiters`, so the waiters' XFCs run at most 20 times a second
   instead of hundreds, and less often still once every wait that the
   survey finds needing a retry has an `over` test or a wake-up of its
   own. Subtask 2 lists those waits. The 1 ms poll of
   `waitForTerminalInput` and the 2 ms polls of `hostWait` and `idleNap`
   go on the host's clock, replaced by this wait. These raise the
   wake-up:

   - a line's keys and hang-up, and an interrupt key (as now);
   - a driven terminal's output drain, when a writer waits on it (so a
     waiting `$QIO` write no longer makes the system host-timed);
   - a SPAWN/HOST/NOWAIT program's end;
   - a shutdown request (D.7);
   - offloaded commands' ends, when Phase 146 adds them.

   A WAIT's time (a process waiting for the host's time) is a timer with
   a due time, not a poll. On the instruction-count clock nothing
   changes: `hostWait`, the jumps, and the retries stay as they are, and
   a test shows that a run's instruction count and output are the same.

2. **`RunSystem`** (A.2; subtask 3). The loop is
   `Interpreter.RunSystem(stop func() bool)` in dclshell, beside
   `lendCPU`, and the Console exposes it. Phase 141 named it
   `Machine.RunSystem`, but the loop reports stops with DCL's output and
   polls DCL's host programs, so it sits a layer above the machine's step
   functions, which it calls. It:

   - parks process 1 (D.3) and holds the engine (`BeginRun`, `EndRun`);
   - steps the engine while any process is computable; the scheduler's
     `idle` does the waiting (D.1), as the null process's time;
   - between bursts, calls `System.PollEvents` and `pollHostJobs`; the
     job controller's and the queue manager's polls are already inside
     `pollEvents` (`pollQueueTimer`, `settleJobs`);
   - returns when `stop` reports true, which the shutdown request (D.7)
     sets, and raises the wake-up so that an idle loop sees it.

   A stop of the engine inside the loop (a HALT in kernel mode, a machine
   check) is a system failure. It is reported on the console's line, as
   `ReportStop` reports one, and the system shuts down as by a signal
   (D.7). The run limits do not exist in this mode (D.5), and attention
   keys belong to terminals (Phase 144), so no other stop reaches the loop.
   The baton is unchanged (A.2). The harness's `Run` becomes a thin layer
   over `RunSystem`: it types the Lines' scripts from `stop`'s callback,
   so the tests of Phase 144 run under the loop with no lending.

3. **Process 1 as `JOB_CONTROL`** (A.2, A.4; subtask 4). In multiuser
   mode, after boot (STARTUP.COM, the page file, the startup procedure,
   the queue manager):

   - process 1 logs in as SYSTEM, whatever `--user` says, with no banner
     and no login procedures; its identity is the system's (D.4 of Phase
     141), and `--user` is the operator's session's (D.4 here);
   - it is renamed `JOB_CONTROL` (`SetProcessName`);
   - it gives up the console Terminal, which the operator's session
     takes; it has no terminal afterward, as VMS's JOB_CONTROL has none.
     Its process-permanent names are left as boot made them;
   - it is parked: `System.Park(env)` puts it in HIB, a wait that no
     test ends, that `wakeWaiters` and `retryWaiters` pass over, and that
     only `ReclaimCPU` ends. The wait is not host-timed (A.2's
     findings);
   - it still owns what is the system's: the batch jobs it starts, the
     interactive processes (`StartInteractive` creates them from it), the
     mounts govax makes, and the page file. SHOW SYSTEM shows it in HIB.

4. **The console session** (A.3, A.4; subtask 5). As soon as process 1
   is parked, the operator's session is started on `OPA0:`:

   - `StartInteractive` gains a way to name the device instead of taking
     a unit (working name `StartConsoleSession(line, login)`, one path
     with `StartInteractive`). The login is local (`JobLocal`), and it is
     not counted against `vax.multiuser.maxusers`, which counts the users
     besides the console (Phase 141, D.15). `checkLimits` passes over the
     console's session as it now passes over process 1;
   - the login is `BeginLogin(--user's account)`, after the password was
     checked before boot as today (open question 1); SYSTEM's home is
     chosen as `Console.LogIn` chooses it and passed in the
     `InteractiveLogin`;
   - its line is the host terminal as a `KeyLine` (`hostKeyLine`, working
     name): the terminal raw for the whole session on every host, Ctrl/C
     and Ctrl/Y as bytes; the pump pushes keys to the driver's keys
     function instead of its byte channel, and calls the hang-up function
     when its input ends. Output goes from the driver's queue straight to
     the host's standard output. readline, `promptOutput`, the history
     files, `lineDiscipline`, `confirmEnd`'s readline prompt, and
     `forceExit` are not used. `lendTerminal` still gives EDIT and
     SPAWN/HOST the terminal in its ordinary mode, and takes it back raw;
   - the session's DCL starts as any session's does (Phase 144, D.3): the
     welcome, the last-login lines, SYS$LOGIN and the default directory,
     the login procedures, then commands read through the driven
     Terminal, with the session's recall buffer in memory. The
     `govax <version>` line written before boot stays;
   - Ctrl/Y and Ctrl/C at the console are the session's interrupt keys
     (Phase 144, D.7). They never end govax;
   - STARTUP.COM defines the console's device record under the name TT
     translates to, `tta0` in single-user govax and `opa0` in multiuser
     mode, with the same characteristics. Single-user output is
     unchanged byte for byte. The harness's OPA0 then has its record, and
     TTA0 is a unit's idle record from the start.

5. **`--multiuser` and the configuration** (A.8; subtask 6).

   - `--multiuser [address:]port` is a string option. gopackages has no
     option with an optional value (A.8), so the value is required, and
     `0` means no listener: a console-only system, supported for trying
     a multiuser setup locally (open question 3). Until Phase 147 any
     port is checked (a number from 0 to 65535, an address that parses)
     and kept, and nothing listens. `--multiuser 0` is the one way to
     ask for a console-only system (the review).
   - The keys, each in `configKeys` with a validator and under HELP
     CONFIGURATION KEYS: `vax.multiuser.maxusers` (an integer, 1 to 254,
     default 8), `vax.multiuser.address` (a host address or name,
     default `127.0.0.1`), `vax.multiuser.hostkey` (a file name, default
     `~/.govax/ssh_host_ed25519_key`), and `vax.multiuser.idle` (whole
     minutes, 0 for none, the default). Phase 147 reads the last three;
     this phase validates and documents them.
   - The host's clock is forced for the run (`vax.hardware.clock` true,
     overriding the configuration, with no message).
   - Refused with `--multiuser`, with a message that names the option:
     `--instruction-limit`, `--time-limit`, a one-shot command, and
     standard input that is not a terminal (the review; a headless
     system, with no console session, is Phase 147's). The
     subcommands (`run`, `macro`, ...) do not have the option.
   - Capacity (finding 19): after STARTUP.COM, govax computes how many
     processes fit in the S0 pool's free pages (231 pages each, the
     figure `s0pool.go` documents, read from the pool, not a constant;
     215 in fact, subtask 6 found).
     If `maxusers + 1` (the users and the console) do not fit, govax
     stops with a message that names the key and how many fit, and
     USERS-GUIDE.md says how to make room (paging on, a larger S0 in
     STARTUP.COM's INITIALIZE/MEMORY). Subprocesses are not counted;
     they meet NOSLOT as today.

6. **Refusals** (A.5; subtask 7). In multiuser mode, `ProcessOneOnly`
   returns a new message, `%VAX-E-NOTMULTI, !S is not available in
   multiuser mode` (working text), in every session, the operator's
   included: ASM, ASSEMBLE, DEBUG, INITIALIZE/MEMORY (VMINIT),
   INITIALIZE/VAX, SET QUANTUM, GO, and CALL. RUN/DEBUG is refused the
   same way. An image linked /DEBUG runs without the debugger, as VMS
   runs one with /NODEBUG, until Phase 149 (the review). Each of these
   either works the machine from a session's goroutine, which would stop
   every other user, or makes the system again, which would delete them.
   So the answer to open question 2 differs from what the plan proposed:
   the operator's session may not give them either, until Phase 146's
   audit and Phase 149's SYSDEBUG decide which belong to the operator.

7. **Shutdown** (A.7; subtask 8).

   - **LOGOUT at the console** (any form) asks, through the console
     session's terminal, as INQUIRE reads: `This will shut down the
     system and log out n users. Shut down? (Y or N) [N]:`, followed by a space. *n* counts
     the interactive jobs, the operator's included, so "1 user" when the
     operator is alone (govax's own, the review; "1 user" singular).
     No, or anything else, returns to the prompt, the session unchanged.
     Yes, with batch jobs executing, asks the existing question (`End
     them and exit? (Y or N) [N]:`). No there also returns to the prompt.
   - **The end of the console's input** (its line hangs up: the host's
     standard input ends) is a shutdown without the questions, since no
     one can answer them. A Ctrl/Z at the console's prompt is not the end
     of input. It writes `Exit` and prompts again, as in any session
     (Phase 144).
   - **SIGTERM and SIGHUP** request a shutdown without the questions. A
     goroutine sets the request and raises the wake-up. A second signal
     while the shutdown runs exits at once, as `forceExit` does.
   - **The sequence**, run by the main goroutine when `RunSystem` returns:
     a notice written to every other session's terminal (`%GOVAX-I-SHUTDOWN,
     the system is shutting down`, working text; govax's own); each
     interactive process deleted with its subprocesses, the loop stepping
     until they are gone, so that their lines hang up after their output
     drains (Phase 144, D.12); the batch jobs ended as `confirmEnd` ends
     them; process 1, as SYSTEM, running SYS$MANAGER:SYSHUTDWN.COM (added
     at the author's request during subtask 10); the console session deleted last, with no LOGOUT report; then
     `run`'s deferred calls as today (files, volumes, RAM disks), `--stats`,
     and the exit.
   - **Exit status** (open question 4): 0 for a shutdown asked for (LOGOUT,
     the end of input, SIGTERM, SIGHUP); 1 for a system failure (D.2).
     govax's own.
   - **Single-user govax** (the review): SIGTERM and SIGHUP end it as
     EXIT does, without asking: batch jobs ended as with no terminal,
     volumes dismounted, exit status 0. This fixes A.7's finding, which
     loses the volumes' pending writes today.

8. **Reports** (A.9; subtask 9). `--stats` is written at the shutdown's
   end, on the host's standard output, unchanged. SHOW SYSTEM is held, by
   a harness test with users logged in, to list JOB_CONTROL in HIB, each
   session's master with its terminal state, and the null process's time.
   No change is expected; the subtask fixes what the test finds.

9. **Tests without a terminal** (A.10; subtasks 3, 5, 8). The harness
   gains `Options.System`: boot as `--multiuser` does (D.3's process 1),
   with no classic console and no lending, the scripts typed by
   `RunSystem`'s callback. The console session is tested on a driven
   virtual line named OPA0, standing in for the host terminal. Only
   `hostKeyLine` itself and the end-to-end `govax --multiuser` test need
   the host terminal, which `cmd/govax`'s scripted tests reach through
   a pseudo-terminal, or the author's hands-on checks reach otherwise.

## Answers to the open questions

1. **The operator's password.** It is asked at the terminal before boot,
   as today (`checkLogin`), since checking it needs nothing of the
   machine. The console session is then logged in with `BeginLogin` on
   that username, with no second question (D.4).
2. **The commands only process 1 may give.** In multiuser mode no
   session may give them, the operator's included, with a message that
   says why (D.6). Phase 146's audit and Phase 149 decide which return to
   the operator.
3. **A console-only system.** Supported, as `--multiuser 0` (D.5), for
   trying a multiuser setup locally and for this phase's tests.
4. **The exit status of a shutdown by signal.** 0, as for any shutdown
   that was asked for; 1 for a system failure (D.7).

## Questions for the review

1. **`--multiuser`'s value.** gopackages has no optional option values,
   so D.5 makes the port required, with `0` for console-only. The
   alternative is to add optional values to gopackages (a tagged
   release, as for ods2), so that a bare `--multiuser` is console-only.
   Is `--multiuser 0` acceptable?
2. **SIGTERM and SIGHUP in single-user govax.** D.7 fixes them in both
   modes: today either one kills govax with the volumes' writes lost. Is
   the single-user fix wanted in this phase?
3. **Standard input that is not a terminal.** D.5 refuses `--multiuser`
   without a terminal. The alternative is a headless system, with no
   console session, ended only by a signal, which suits a server started
   in the background once Phase 147 listens. Refuse now, and allow
   headless in Phase 147?
4. **"log out n users".** D.7 counts the operator: "log out 1 user" when
   the operator is alone. Or count only the others, with "log out 0
   users"?
5. **An image linked /DEBUG** runs without the debugger in multiuser mode
   until Phase 149 (D.6), rather than being refused. Agreed?

## The review (2026-12-06)

The author agreed with every proposal:

1. **`--multiuser 0`** is the console-only system, with the port
   required otherwise; gopackages is not changed (D.5).
2. **SIGTERM and SIGHUP** are handled in single-user govax too, in this
   phase (D.7, subtask 8).
3. **No terminal**: `--multiuser` is refused when standard input is not a
   terminal. A headless system is carried forward to Phase 147, whose
   doc lists it (D.5).
4. **"log out n users"** counts the operator (D.7).
5. **An image linked /DEBUG** runs without the debugger until Phase 149
   (D.6).

## Subtasks

Rewritten by the survey (2026-12-05) and confirmed by the review (2026-12-06); "D.n" is Part B's decision n. Each
is one commit, tested, with the docs it touches.

1. **Survey.** Read the idle loop (`corevms/idle.go`), lending
   (`dcllend.go`), `readCommandLine`, the boot sequence, and what Phases
   143 and 144 left. Decide how the loop and the existing single-user
   paths share code, so that single-user govax is unchanged. Settle the
   open questions. Rewrite the requirements as decisions. The author
   reviews the result. (done 2026-12-06)
2. **Wake-ups and the idle wait** (D.1). The one wait on the host's
   clock; the drain's, the host program's, and the shutdown's wake-ups;
   the list of waits that only a retry ends, each given an `over` or a
   wake-up; a test on the instruction-count clock showing that nothing
   moves, and one on the host's clock counting the retries of an idle
   system. (done 2026-12-06)
3. **`RunSystem`** (D.2, D.9). `System.Park`; the loop in dclshell; the
   harness's `Options.System` and its `Run` over the loop; Phase 144's
   harness tests run in both harness modes. (done 2026-12-06)
4. **Process 1 as `JOB_CONTROL`** (D.3). Its login as SYSTEM, its name,
   the console Terminal given up, parked; SHOW SYSTEM's line for it.
   (done 2026-12-06)
5. **The console session on `OPA0:`** (D.4). `StartConsoleSession`, the
   limits passing over it, SYSTEM's home; STARTUP.COM's record by TT's
   name; `hostKeyLine` and the raw terminal on Unix and Windows; the
   harness's OPA0 line. (done 2026-12-06)
6. **`--multiuser` and the configuration keys** (D.5). The option, the
   keys with validators and HELP, the forced clock, the refusals, the
   capacity check. (done 2026-12-06)
7. **What is refused once the system is up** (D.6). The message, the
   commands, RUN/DEBUG, and the /DEBUG image. (done 2026-12-06)
8. **Shutdown** (D.7). The questions, the end of input, the signals in
   both modes, the sequence, the exit status; tests with users logged in
   and a batch job executing. (done 2026-12-06)
9. **`--stats` and SHOW SYSTEM** with many sessions (D.8). (done 2026-12-06)
10. **Documents.** VAX-VMS-INTERNALS.md (the system loop, process 1's
    role), USERS-GUIDE.md (`--multiuser` and its keys, the console in
    multiuser mode, shutting down, making room for users), HELP
    CONFIGURATION KEYS, DEVIATIONS.md for what is unconfirmed, PLAN.md's
    summary. From Phase 143: USERS-GUIDE.md's SET TERMINAL (where it says
    "multiuser system will be") and HELP SET TERMINAL ("as the
    multiuser system's terminals") say that the multiuser console and
    sessions are driven terminals, now that they are; so do "Line
    editing" and HELP KEYS where they describe the console. Each follows `docs/planning/STYLE-GUIDE.md`. (done 2026-12-06)

## Tests

- The harness logs users in on virtual lines with no classic console,
  under `RunSystem`; Phase 144's harness tests pass in both modes.
- An idle system on the host's clock runs its waiters' retries at most
  20 times a second; on the instruction-count clock, a run's count and
  output are unchanged.
- The console session on a virtual OPA0 line: its welcome, a command,
  LOGOUT, the shutdown question answered No, then Yes.
- A shutdown with two users logged in and a batch job executing: the
  notice, the lines hung up, the job ended, the volumes dismounted.
- A shutdown requested as a signal does, in the middle of a command.
- Each refusal of D.5 and D.6, with its message.
- `govax --multiuser 0` end to end, through a pseudo-terminal where the
  test host has one: boot, a command, LOGOUT, the question, the exit
  status.
- Every existing oracle test unchanged.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- `govax --multiuser` at a real terminal: the operator's login, commands, and the shutdown question at LOGOUT.
- Shutdown by SIGTERM and SIGHUP (closing the terminal window), and Ctrl/Y at the console.
- The console's responsiveness while a batch job computes.
- The console's line editing in raw mode on macOS, Linux, and Windows (D.4).

## Out of scope

- The SSH listener (Phase 147).
- Fairness for long commands in Go, SPAWN/HOST/NOWAIT's polling in the
  loop, and the audit of the machine's commands (Phase 146).
- The debugger in multiuser mode (Phase 149).

## Where things stand

Every subtask is done (2026-12-06), and the author's hands-on checks
are recorded in the progress log. Carried
forward: a session's EDIT and SPAWN/HOST lend the host terminal (Phase
147), and SPAWN/HOST/NOWAIT's polling in the loop (Phase 146). The
gopackages bug found in subtask 6 (an option action's error dropped
when the default verb follows) is worked around in cmd/govax; its fix
needs a tagged gopackages release.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements. Phase 141 carried forward the
  STARTUP.COM device record and the remaining wake-up sources.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-05** — Subtask 1, the survey, drafted (Parts A and B). The
  sessions' DCL is already entered from the engine and hands the CPU
  back (A.2), so the loop needs no new baton: it steps the engine with
  process 1 parked, and Phase 144's harness, which lends from process 1,
  is its prototype. The idle machine spins: `retryWaiters` runs every
  waiter's XFC hundreds of times a second (A.1), which one wait on the
  wake-up and the next timer replaces on the host's clock (D.1). The
  console session needs the host terminal raw for the whole session and
  pushed to govax's driver (A.3, D.4). STARTUP.COM's device record moves
  to TT's name, which also fixes the harness's OPA0 without a record
  (A.4). Process 1's commands are already refused in every session,
  with the wrong reason (A.5); D.6 gives the reason and refuses them to
  the operator too, unlike the plan's proposal. Found: SIGTERM and
  SIGHUP kill single-user govax with the volumes' writes lost (A.7); D.7
  proposes the fix in both modes. Changes to the plan: the loop is in
  dclshell, not the machine (D.2); `--multiuser`'s port is required,
  `0` for console-only, since gopackages has no optional values (D.5).
  Five questions for the review.
- **2026-12-06** — The author reviewed the survey and agreed with every
  proposal ("The review"): `--multiuser 0` is the console-only system;
  the SIGTERM and SIGHUP fix covers single-user govax too; `--multiuser`
  without a terminal is refused, a headless system carried forward to
  Phase 147; "log out n users" counts the operator; an image linked
  /DEBUG runs without the debugger until Phase 149. Subtask 1 done.
- **2026-12-06** — Subtask 2, wake-ups and the idle wait. On the host's
  clock `idle` now waits in one place (`idleHost`): a select on the
  wake-up and a timer for the next timer due, 50 ms at most in all,
  testing the waits after each wake, then one round of `retryWaiters`.
  `idleNap` is gone; `hostWait` and `waitForTerminalInput` serve the
  instruction-count clock alone, whose path is unchanged (a test runs it
  100 times: one retry a call, no host wait, the clock standing). New
  wake-ups: Ctrl/C and Ctrl/Y at the console (the engine's attention key
  had none, so the wait would have run out its 50 ms), and a
  SPAWN/HOST/NOWAIT program's end. The drain already raised the wake-up
  when the queue fell below its low-water mark, and a write held by a
  started read is released by a key, which raises it, so no drain change
  was needed. The shutdown's wake-up comes with subtask 8. The waits that
  only a retry ended, surveyed: every `waitOn` caller's test changes
  either inside the machine (event flags, mailboxes, locks, $HIBER,
  I/O completion, a subprocess's deletion, the job controller's
  requests: tested at each choice), or by time (DCL's WAIT and
  SYNCHRONIZE in a session, LBR$OPEN's retry, a timed read, a lock's
  deadlock check: each has a deadline in `nextTimer`), or by the host
  through a wake-up (keys, hang-ups, the drain). Process 1's lending in
  single-user govax ends as soon as no other process is computable, so
  its line's arrival needs no wake-up of its own. No wait was found that
  only a retry ends, so none needed an `over` added. A test on the host's
  clock holds a hibernating process to at most one retry per 50 ms, and
  others show a wake-up and a timer each ending the wait at once.
  Found on the way: Phase 143's rename of MANUAL.md changed a comment
  in `testdata/fortran/average.for`, which moved `TestNoF90Unchanged`'s
  digests; the baseline was refreshed in a commit of its own.
- **2026-12-06** — Subtask 3, `RunSystem`. `Interpreter.RunSystem(stop)`
  (`dclshell/runsystem.go`) parks process 1 (`System.Park`: HIB, a wait
  no test, AST, or retry ends, only `ReclaimCPU`), holds the engine, and
  steps it in bursts of 10,000 instructions, polling the System's events
  and the host programs and asking `stop` between bursts. Asking only
  between bursts would not do for a harness that types when the machine
  is idle, since the scheduler's idle waits inside the step; so the
  System gained `IdleHook`, which `idle` calls before it waits (and on
  the host's clock after each wake-up): the loop's hook asks `stop`, and
  true makes `idle` return no process, which reaches the loop as
  `ErrNoComputableProcess`. The same error with no process left but
  process 1 has the loop wait on the wake-up (`System.IdleWait`). The
  loop polls before it first asks `stop`, so a line hung up while
  nothing ran is seen (two hang-up tests found it). Found: after a
  scheduler error the engine charged the same instructions again at its
  next call; it now charges none. The harness has `Options.System`, and
  `TestSystemMode` runs the package's tests again in that mode (the
  test binary with `GOVAX_MULTITEST_SYSTEM` set); `TestSystemModeLoop`
  sees process 1 in HIB from a session and has the CPU back after.
- **2026-12-06** — Subtask 4, process 1 as `JOB_CONTROL`.
  `Console.BecomeJobController` calls corevms's
  `Environment.BecomeJobController`: the name JOB_CONTROL, the console
  Terminal given up (out of the System's table, no longer its job's,
  JPI$_TERMINAL empty; the device record and the process-permanent names
  left as they were), and its job marked the controller's, so that
  `jobClass` no longer takes process 1's job for the console's local
  login: JPI$_MODE is OTHER, JPI$_JOBTYPE DETACHED, and SHOW USERS
  doesn't list it, as it lists no detached process. A change to D.3:
  process 1 is not logged in again as SYSTEM. It keeps the SYSTEM
  identity boot gave it, since `BeginLogin` would record a login on
  SYSTEM's account, and an operator logged in as SYSTEM would then read
  JOB_CONTROL's login in the welcome's last-login lines. In the harness,
  `Options.System` makes process 1 JOB_CONTROL; `SystemMode` lets a test
  say what differs. `TestShowUsersSessions` drops process 1's line in
  system mode, and `TestShowUsersOracle`, whose probe session is process
  1's, is skipped there. `TestSystemModeLoop` checks JOB_CONTROL's name,
  mode, and terminal from a session, and SHOW SYSTEM's line for it in
  HIB.
- **2026-12-06** — Subtask 5, the console session on `OPA0:`. corevms's
  `StartConsoleSession(line, login, home)` shares `StartInteractive`'s
  path (`startSession`): the console's device instead of a unit, a local
  login, and no limit looked at, since the operator logs in first and
  the interactive limit counts the users besides the console (govax's
  own). `checkLimits` passes over the console's session, and a session's
  end leaves the console's device record as STARTUP.COM made it, with no
  owner, where a unit's goes back to an idle unit's. The Console's
  `StartConsoleSession(line, username, systemHome)` chooses SYSTEM's home
  as `Console.LogIn` does, passing an empty home (the default directory
  left as it is) where single-user govax would leave the host's
  directory. STARTUP.COM defines the console's record under the name TT
  translates to, so single-user govax still gets TTA0's and the harness's
  OPA0 has one. `hostKeyLine` (cmd/govax) is the host terminal as a
  `KeyLine`: a pump pushes keys to the driver, holding those that come
  before it, and the end of the input hangs the line up; output goes
  straight to standard output. `hostKeyTerminal` sets the terminal raw for
  the session (`vmsTerminalMode`, then `rawTerminal`'s mode, which keeps
  output processing on Unix; the Windows console is raw already) and
  makes the `LendTerminal` that gives EDIT and SPAWN/HOST the host's mode
  and takes the terminal back raw. Subtask 6 wires it into `run`. The
  harness's `LoginConsole` starts the console session on a driven virtual
  line, and tests cover its welcome, its JPI items, SHOW USERS, its
  LOGOUT, and the limit passing over it; `hostKeyLine` has unit tests
  over a pipe. The real terminal's raw mode is the author's hands-on
  check, once subtask 6 lets `govax --multiuser` start.
- **2026-12-06** — Subtask 6, `--multiuser` and the configuration keys
  (`cmd/govax/multiuser.go`). `--multiuser [address:]port` is a string
  option, checked as it is parsed (a port from 0 to 65535, alone or
  after an IP address or host name). The four keys are in `configKeys`
  with validators and under HELP CONFIGURATION KEYS (helplib.hlb
  regenerated). `run` refuses `--multiuser` with a run limit, a command
  or subcommand, or standard input that isn't a terminal, before
  anything is asked; sets the console device to OPA0 before the machine
  is made; forces the host's clock with `settings.SetDefault`, whose
  value wins over the configuration's for the run and is never saved;
  gives process 1 no terminal input; and after the queue manager calls
  `runMultiuser`: the interactive limit, the capacity check, process 1
  made JOB_CONTROL, `hostKeyTerminal`, the console session as `--user`,
  and `RunSystem` until the operator's session is gone (subtask 8 adds
  the question and the shutdown). Found: a process costs 215 pages of
  the S0 pool, not the 231 `s0pool.go` and VAX-VMS-INTERNALS.md gave
  (new processes have 4 kernel stack pages; VMINIT's 20 are process
  1's), so 36 fit beside process 1, not 34; both corrected, and the
  check reads the figure from the pool's sizes (`ProcessS0Pages`), as
  D.5 asked. Found: gopackages v0.1.5 drops an option action's error
  when the default verb follows, so `--time-limit xyz` was silently
  ignored and a bad `--multiuser` value ran single-user govax; the two
  actions note their error (`optionError`) and `run` reports it first.
  The fix in gopackages itself is left for the author (it needs a tagged
  release). Found: raw mode kept the host's output processing, which
  doubled every line's return, since govax's driver sends it; the
  console's raw mode now turns it off (`noOutputProcessing`). A smoke
  run through a pseudo-terminal (`script`, with a scratch HOME so the
  author's files were untouched): the boot, the welcome, SHOW SYSTEM
  with JOB_CONTROL in HIB and SYSTEM on OPA0:, LOGOUT, exit status 0.
- **2026-12-06** — Subtask 7, what is refused once the system is up.
  `%VAX-E-NOTMULTI, !S is not available in multiuser mode` is the new
  message (appended to the VAX facility's codes, so none moves).
  `Interpreter.Multiuser` asks whether process 1 is the job controller
  (corevms's `IsJobController`), and `ProcessOneOnly` gives NOTMULTI
  then, before NOTSUBPROC, so every session, the operator's included,
  gets it for ASM (and ASSEMBLE, its abbreviation), DEBUG,
  INITIALIZE/MEMORY, INITIALIZE/VAX, and SET QUANTUM, and the machine's
  GO and CALL would get it through the machine's hook. In a session's
  DCL those two are never reached, since GO is GOTO's and GOSUB's
  abbreviation and CALL is DCL's subroutine call, and VMINIT isn't a
  verb there at all: VMINIT, GO, and CALL are process 1's console's
  alone. RUN/DEBUG is refused in `Interpreter.Run`. A session's RUN
  already ran every image through its CLI without the debugger, so an
  image linked /DEBUG needed no change; a test holds it to running to
  its end with no DBG> prompt. The refusals are tested from the
  operator's session and a user's, each session going on after them.
- **2026-12-06** — Subtask 8, shutdown. corevms's `shutdown.go` holds
  the request (`RequestShutdown`, an atomic flag and the wake-up, safe
  from any goroutine) and the sequence's parts: `NotifySessions`,
  `EndSessions`, `EndOtherProcesses`, `EndSession`, and their counts.
  The console session's LOGOUT (`consoleLogout`, dclshell's
  `shutdown.go`) asks D.7's question through its terminal, counting
  `InteractiveJobs`, then, with batch jobs executing, the existing
  `JOBSEXECUTING` message and question. A Yes to both sets the request,
  and the session's DCL holds (`holdForShutdown`, a new `yieldHold`:
  the process waits in LEF with nothing to end the wait) until the
  shutdown deletes it, so no prompt comes again and no LOGOUT report is
  written. The end of the console's input is a request too: the
  console's line, which `serviceHangUps` passed over, now asks for the
  shutdown when it is a console session's, and the session's DCL holds
  at the end of its input or in the middle of the question. The
  sequence is `Interpreter.ShutDown`, run by the main goroutine when
  `RunSystem` returns: the notice, each group deleted while `RunSystem`
  steps the machine again (10 seconds of the host's time at most per
  group, then `DeleteNow` for what is left: govax's choice, so that a
  process whose deletion never runs can't keep govax from ending), the
  batch jobs ended with `JOBSENDED` written on the console, and the
  console session last. `runMultiuser` waits up to a second for the
  console's line to hang up, so its last output is out before the
  terminal is put back. `RunSystem`'s stop is the request or the
  operator's process gone (another user's STOP leaves no one at the
  console). SIGTERM and SIGHUP are caught in both modes
  (`catchShutdownSignals`): in multiuser govax the first sets the
  request; in single-user govax it is `attentionStdin.terminate`, which
  stops a program as Ctrl/Y does (SET NOCONTROL=Y notwithstanding), ends
  the terminal's input for every reader (readline's prompt returns the
  end of the input), and makes the command loop end without asking, the
  batch jobs ended as with no terminal. A second signal exits at once
  with status 1, after the terminal is restored. A command procedure
  that has `ON CONTROL_Y` goes on until its command ends; the second
  signal is the way out (logged, not tested). Tests: the harness gains
  `ShutDown` and stops its loop on the request; `TestConsoleSession`
  answers No, then Yes; `TestShutdown` has two users and a batch job,
  the jobs' question answered No, then Yes, and checks the notice, the
  lines hung up, no LOGOUT reports, the job ended, and process 1 alone
  after; `TestShutdownInCommand` asks from another goroutine while an
  image loops; `TestShutdownConsoleHangUp`. In cmd/govax the test binary
  can run as govax itself (`asGovax`), at a pseudo-terminal opened on
  macOS and Linux (`openPTY`): `govax --multiuser 0` end to end (a
  command, LOGOUT answered No, then Yes, exit status 0), SIGTERM and
  SIGHUP in multiuser govax, and in single-user govax a directory made
  on a mounted container before the signal, found there afterward
  (without the signals caught the test fails, exit status -1). The
  notice's text and the order are govax's own (unconfirmed, nothing in
  VMS to hold them to).
- **2026-12-06** — Subtask 9, `--stats` and SHOW SYSTEM with many
  sessions. As D.8 expected, neither needed a change. A harness test
  (`TestShowSystemSessions`) logs the operator and three users in on the
  host's clock: SHOW SYSTEM lists five processes, JOB_CONTROL in HIB,
  the operator's CUR as it runs the command, and each user's LEF at its
  prompt; a WAIT of 0.3 seconds adds at least that to the null
  process's time, and the charged and null times add up to the uptime.
  (SHOW SYSTEM doesn't list the null process, as an earlier phase
  settled; its time is `--stats`'s.) The end-to-end test runs
  `govax --multiuser 0 --stats`: the statistics come after the
  shutdown, with the terminal's own output processing on again. Found:
  the harness took a script waiting behind a WAIT for a stuck session
  ("every process waits, with scripts left"); in system mode it now
  waits while a timer is pending (corevms's `TimerPending`).
- **2026-12-06** — Subtask 10, the documents. USERS-GUIDE.md gained "A
  multiuser system" at the end of section 3 (starting it, the console
  session, shutting down, making room for users, the commands not
  available), the four keys in section 4, `--multiuser` among the
  global options, SIGTERM and SIGHUP under the exit status, the
  multiuser console under the control keys and line editing, and SET
  TERMINAL's driven terminals now that they exist. Its examples were run
  on govax at a pseudo-terminal (the session's transcript, and the
  capacity message with `vax.multiuser.maxusers` 40: 36 sessions of 216
  pages). HELP SET TERMINAL, KEYS, and LOGOUT describe the multiuser
  console; HELP CONFIGURATION had the keys from subtask 6.
  VAX-VMS-INTERNALS.md has a new 7.18 (the old 7.18 is now 7.19), and
  7.1, 11.9, and 7.19's JOB_CONTROL bullet mention it. DEVIATIONS.md has
  a Phase 145 entry; PLAN.md the phase's summary. At the author's
  request, the shutdown now runs SYS$MANAGER:SYSHUTDWN.COM in process 1,
  as SYSTEM, once the other processes are gone and before the console
  session goes, its output on the console (`runSiteShutdown`; VMS's
  SHUTDOWN.COM runs a procedure of that name, which is why the name is
  SYSHUTDWN, not SYSHUTDOWN as asked). The system volume ships one
  holding only comments, as an ordinary file: a new govax replaces it
  only while it is unchanged (`TestShutdownSiteProcedure`). The author
  also asked for SYS$WELCOME (its text, or a file's with `@`, else
  govax's line): Phase 144 had done it (`dclsession.go`'s `welcome`,
  `TestWelcomeLogical`), and it applies to the console session too; the
  manual now describes it under "The console session".
- **2026-12-06** — The author's hands-on checks went well: the console
  stayed responsive while a batch job ran PI.MAR in a loop. They found
  one defect: `STOP/IDENTIFICATION=` of that batch job, typed at the
  console, ended govax at once. A session's DCL runs while the CPU is in
  the session's own process, stopped in its CLI's shim, but
  `StopProcess` deleted the target at once (`DeleteNow`) and then moved
  the CPU to process 1 (`ReturnToProcessOne`), here the parked
  JOB_CONTROL. The console session was deleted, which the system loop
  takes as a reason to shut down, so govax ended with status 0 and no
  message. In a session's or a subprocess's DCL, STOP now marks the
  process for deletion as `$DELPRC` does (corevms's `MarkForDeletion`),
  and the scheduler finishes the deletion; STOP of process 1 there is
  `SS$_NOPRIV`. The same flaw was in a spawned subprocess's STOP in
  single-user govax, which this fixes too. Process 1's own STOP is
  unchanged. `TestStopBatchJobFromConsole` holds it. Found while writing
  the test: in the harness the SYSTEM account's base priority is 0, so a
  computing batch job at 4 starves a console session there (the test's
  job lowers its own priority); a real SYSTEM account runs at 4.
- **2026-12-06** — The author noticed that on VMS a spawned subprocess
  isn't ended by EXIT at command level 0, only by LOGOUT. govax's EXIT
  there quit any subprocess's CLI: a spawned subprocess, a user's
  session, and a multiuser system's console session, whose EXIT would
  have shut the system down without the question. The DCL Dictionary
  (EXIT) says EXIT at command level 0 ends only a noninteractive process,
  such as a batch job. A CLI reading a terminal now only sets `$STATUS`;
  one whose input is a file still ends. Process 1's console keeps
  `vax.console.exit`. `TestExitAtLevelZero` holds it (a session and a
  subprocess spawned at its terminal); HELP EXIT and SPAWN and
  USERS-GUIDE.md's SPAWN section say so. Also fixed: the subtask 9
  test's check that the charged and null times add up to the uptime
  read three values on the host's clock a moment apart; it now allows a
  millisecond.

