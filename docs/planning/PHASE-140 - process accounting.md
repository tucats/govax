# Phase 140 — Process accounting and the null process

**Status:** done 2026-12-03. Planned the same day at the author's request;
the author answered the three open questions (decisions 4, 6, and 10),
approved the plan, and left STARTUP.COM's `SET QUANTUM 1` to this phase's
judgment (it stays; see the progress log).

## Goal

A process's CPU time (`LOGOUT/FULL`'s "Charged CPU time", `JPI$_CPUTIM`,
SHOW SYSTEM's CPU column, the termination message, the batch CPU limit) is
the time the machine spent running that process, and nothing else. Time in
which no process runs belongs to a null process, as on VMS, where "all CPU
time not used by any other process in the system will be used by the null
process" (*VAX/VMS Internals and Data Structures*, 1.3.3.4).

Today, with the host's clock, process 1 is charged for nearly all of the
session: the time the prompt waits for a line, and the time govax's own Go
code spends on a command.

Two modes, as the author asked (2026-12-03):

- **Deterministic** (`vax.hardware.clock` off): CPU time is counted in
  instructions, the same every run, for tests.
- **Real** (`vax.hardware.clock` on, the author's interactive setting): CPU
  time is the host's time spent running the process's instructions.

## Part A — The survey

### A.1 What the Internals book says

- **The null process** (1.3.3.4, 10.1.2, 20.1.3). It is part of the system
  image, with a PCB and a static process header assembled into it
  (`SCH$GL_NULLPCB`), and is not made by $CREPRC. It has no P0 or P1 space
  and runs wholly in kernel mode. It is always computable, at priority 0,
  the lowest, so the scheduler chooses it exactly when nothing else can
  run. It holds process index 0 of the PCB vector, and an empty slot of the
  vector points to its PCB. It cannot be deleted (chapter 22).
- **Charging** (11.2.1). The hardware clock interrupts every 10 ms. If it
  interrupted a process (the stack it left was not the interrupt stack),
  that process's `PHD$L_CPUTIM` and quantum are incremented. "The check ...
  prevents a process from being charged for CPU time that the system was
  using to service interrupts." So VMS's figure is a count of 10 ms samples,
  not a measurement.
- **Where the figure goes.** `PHD$L_CPUTIM` starts at zero and is checked
  against `PHD$L_CPULIM` (table 20-1); it is the termination message's CPU
  time (table 22-1); `CTL$GL_ICPUTIM` holds its value when the image
  started, for the image's own accounting (appendix A.3).

### A.2 What govax does today

`System.accountTime` (`internal/corevms/showsys.go`) charges the current
process the *system time* that passed since the last charge
(`sys.lastCharge`). It is called from the scheduling hook
(`System.Schedule`) and from `System.CPUTime`. Four places declare a span
nobody's by setting `lastCharge` to now after it: the scheduler's idle jump
and `hostWait` (`idle.go`), `HostIdle` (`lend.go`), and `InstallScheduler`.
With the scheduler off, `CPUTime` is simply the clock less the boot time.

Slot 0 of the process table is already kept free for the null process
(`proctable.go`), but nothing is there, and idle time is counted nowhere.

The two clocks (`internal/cpu/systime.go`):

- Quantum mode: system time is the boot time plus one millisecond per
  `vax.quantum` instructions (20), plus the scheduler's idle jumps
  (`Engine.IdleUntil`). It stands still while the prompt waits.
- Hardware mode: system time is the host's time.

### A.3 What was measured (2026-12-03)

A session of `SHOW TIME`, three seconds at the prompt, `SHOW SYSTEM`,
`LOGOUT/FULL`, with no system volume:

| Mode | Charged CPU time | Elapsed time | Instructions run |
|---|---|---|---|
| Hardware clock | 0 00:00:02.98 | 0 00:00:02.98 | 45 |
| Quantum clock | 0 00:00:00.04 | 0 00:00:00.00 | 45 |

- **Hardware clock.** Every moment is process 1's. The prompt's wait is a
  plain wait for the line when there is no other process to lend the CPU to
  (`LendWhileReading` goes straight to `awaitLine`), so `HostIdle` is never
  reached, and process 1 is "current" throughout. The time of a command run
  in Go (SHOW, DIRECTORY, a compile) is charged the same way.
- **Quantum clock.** Idle time costs nothing, since the clock stands still,
  but 40 ms are charged before the first command, where 45 instructions are
  worth 2 ms; and CPU time exceeds elapsed time, which no VMS system shows.
  The 40 ms are unexplained: subtask 2 finds them (an idle jump whose time
  was charged, or the boot's instructions, is the guess).

### A.4 Who reads CPU time

All through `System.CPUTime` or `env.cpuTime`, in VMS time units:
`JPI$_CPUTIM` (`getjpi.go`) and F$GETJPI; SHOW SYSTEM and SHOW PROCESS
(`showsys.go`); `LOGOUT/FULL` (`logout.go`); the termination message's
`ACC$L_CPUTIM` (`termmsg.go`); the batch CPU limit (`batch.go`,
`checkCPULimit`); the CPU quota a subprocess gives back (`delete.go`);
LIB$INIT_TIMER and its family (`librtl/timers.go`), and so FORTRAN's and
PL/I's CPU time routines. None needs a new unit.

### A.5 Where the host waits or works during a run

The places a run (the engine stepping) stops in the host, each of which
must not be charged to a process in real mode:

- the scheduler's idling: `Engine.IdleUntil`'s sleep, `hostWait`,
  `waitForTerminalInput` (`corevms/idle.go`, `terminal.go`);
- `HostIdle`'s callers: the prompt's lending, WAIT, SYNCHRONIZE
  (`dclshell/dcllend.go`, `dclwait.go`, `dclsync.go`);
- a terminal read that blocks in the host: scheduler off, or an input that
  is not a `TerminalSource`;
- the debugger's prompt and the interactive assembler's, when a run is
  stopped inside one;
- SPAWN/HOST's wait for a host program, and EDIT's host editor;
- `XFC$CONSOLE_CMD`: a console command run by an image, Go code inside a
  run.

Runs begin at six `Engine.BeginRun` calls (`machine/execute.go`,
`dclshell/dcllend.go`, `debugger/runcontrol.go`, `debugger/step.go`). There
is no matching "run ended" call.

## Decisions

Proposed; each is the author's to change.

1. **CPU time is read from a meter of its own, not from system time.** The
   engine keeps a *busy time* (`cpu.Engine`), in VMS time units, that only
   moves while it runs instructions. `accountTime` charges the busy time
   since the last charge to the current process. System time, timers,
   `$GETTIM`, and the scheduler's quantum (counted in instructions) are
   untouched, so AST and timer delivery do not change.
2. **Deterministic mode: busy time is the instruction count** at the
   quantum clock's rate (one millisecond per `vax.quantum` instructions).
   A shim or a service costs the one instruction that called it. Idle jumps
   move system time only, so they can no longer be charged by mistake, and
   the `lastCharge` resets go.
3. **Real mode: busy time is a stopwatch on the host's monotonic clock**,
   running from a run's start to its stop and paused over every host wait
   in A.5. It is read where it is read today (each scheduling call, a
   switch, a `CPUTime` read), so no instruction pays for it. Time in the
   Go code a running image calls (LIBRTL's shims, RMS, a system service) is
   the process's, as the executive's time for a process is on VMS.
4. **Outside a run the stopwatch is stopped.** So the prompt's wait and
   DCL commands run in Go charge no process: this is the author's stated
   objective ("time spent executing VAX instructions"). VMS charges a
   process for DIRECTORY's CPU time, but govax does not charge a Go
   command's host time (the author, 2026-12-03): there is no knowing what
   to charge, and it would make all real time CPU time again, SPAWN/HOST
   above all, whose host program may do nothing but wait. The same holds
   for `XFC$CONSOLE_CMD` inside a run: the meter is paused over it.
5. **The null process is a record in slot 0, not a schedulable process.**
   `System` holds it: name `NULL`, PID 00000000, priority 0, and its CPU
   time. It has no `Environment` (no address space, as VMS's has no P0 or
   P1), and it is not in the scheduler's queues: the scheduler finding
   nothing computable *is* the null process running, as now. Its time is
   the uptime less everything charged to processes, living or deleted, so
   the two always sum to the uptime, in both modes.
6. **The null process stays out of what VMS 7.1 leaves it out of.** SHOW
   SYSTEM (whose layout follows the author's VMS 7.1 output, which begins
   at SWAPPER), wildcard `$GETJPI`, and `Processes()` do not list it, and no
   service can name, delete, or signal it. It is shown by `--stats` (process
   time and null time), by the SET DEBUG PROCESS trace, and by
   `System.NullTime` for tests. (The author, 2026-12-03: no VMS system
   they have used shows it in SHOW SYSTEM, so govax does not.)
7. **A process's CPU time starts at zero when it is created** and gets only
   what runs in its context. The boot's instructions, run before process 1
   exists, are the null process's. CPU time never exceeds elapsed time; a
   test holds that.
8. **The scheduler off** (`vax.process.scheduler`): the same meter, charged
   to process 1 at each read, replacing "the clock less the boot time".
9. **Deviations logged, not fixed:** VMS samples at 10 ms and govax
   measures; VMS charges no process for interrupt service and govax charges
   the current one; a waiting process's retries of its service (a few
   instructions each time the scheduler looks) are charged to it. (With
   the host's clock the retries are now a few instructions every 2 ms:
   subtask 7's `idleNap`.)

10. **The hardware clock is the interactive console's default** (the
    author, 2026-12-03). `vax.hardware.clock`, when no profile sets it, is
    on for the `console` subcommand reading a terminal, and stays off
    everywhere else (a piped or one-shot console, `govax run`, a machine a
    test builds), so scripted runs stay deterministic. A test that needs
    the deterministic clock where the default is now on sets the key off
    itself. (The author confirmed this reading of "interactive" the same
    day.)

## Subtasks

One commit each, tested, then stop for review.

1. **The busy-time meter** (`internal/cpu`) (done 2026-12-03). `Engine.BusyTime`; the
   instruction count in quantum mode; in hardware mode a stopwatch with
   `BeginRun`'s start, a new `EndRun` at each run's exit (the six sites in
   A.5), and `PauseBusy`/resume. The host clock is injectable for tests.
   Tests: both modes, nested pauses, a run that ends by an error.
2. **Charging and the null record** (`internal/corevms`) (done 2026-12-03). `accountTime` on
   the meter; the total charged, kept across process deletion; the null
   record and `NullTime`; the scheduler-off path; the four `lastCharge`
   resets removed. Find and fix A.3's 40 ms. Tests: `TestCPUTime` rewritten;
   CPU time at most elapsed time; process time plus null time equals uptime;
   a deleted process's time is not lost.
3. **Pausing over host waits** (done 2026-12-03). Each site in A.5 audited and paused, with a
   test per site that a wait of known length charges nothing (the host
   clock injected, no sleeping in tests). `XFC$CONSOLE_CMD` is paused over
   (decision 4).
4. **Several processes** (done 2026-12-03). A switch charges the outgoing process up to the
   switch; subprocess CLIs and batch jobs; the CPU quota returned at
   deletion and the batch CPU limit still act on the right figure. Tests in
   both modes: two compute-bound processes share the time, a hibernating
   one gets none.
5. **Reporting** (done 2026-12-03). `--stats` lines for process and null time; the SET DEBUG
   PROCESS trace's idle line. SHOW SYSTEM does not change (decision 6).
6. **The console's default clock** (decision 10) (done 2026-12-03). `cmd/govax` turns the
   hardware clock on for an interactive console when the key is unset;
   `HELP CONFIGURATION KEYS` and MANUAL.md say so; every test the new
   default reaches sets the key off where it needs the quantum clock.
7. **End to end** (done 2026-12-03). Console tests: a hardware-clock session that waits at
   the prompt reports CPU time far below elapsed time; a compute loop
   reports CPU time close to elapsed time (a tolerance, not a figure); the
   quantum-clock session's figures are exact. The consumers of A.4 checked
   once each.
8. **Documents and close-out** (done 2026-12-03). MANUAL.md's `LOGOUT/FULL` examples (2.x and
   the batch section) rerun; VAX-VMS-INTERNALS.md's scheduling section
   (`accountTime`, "system time, not instructions") and a passage on the
   null process; DEVIATIONS.md (decision 9); HELP if a display changes;
   PLAN.md's summary; "Where things stand" here.

## Progress log

- **2026-12-03.** Planned. Survey done: the Internals book's sections on
  the null process and the clock's charging read; govax's charging traced;
  both modes measured (A.3); the readers of CPU time and the host's waits
  listed. The author answered the open questions: a Go command's host
  time is charged to no process (decision 4); SHOW SYSTEM does not list the
  null process (decision 6); the interactive console's clock defaults to
  the hardware clock (decision 10, subtask 6).
- **2026-12-03, subtask 1.** `internal/cpu/busy.go`: `Engine.BusyTime`,
  in VMS time units. On the quantum clock it is a count of the
  milliseconds `tickQuantum` ticked (`busy.ticks`, beside `clockTicks`,
  which idle jumps also move), so it has the clock's millisecond grain and
  costs nothing an instruction. On the hardware clock it is a stopwatch
  that runs while a run is open and no pause is, both counted, since runs
  nest (an image's console command running another image). `BeginRun`
  opens a run; the new `EndRun` closes it, deferred at the six `BeginRun`
  sites; `Engine.Run` is a run of its own. `PauseBusy` returns its resume.
  `SetBusyClock` gives tests a host clock they move by hand, and
  `SetHardwareClock` picks the mode. Nothing reads the meter yet:
  `accountTime` still charges system time (subtask 2), and no host wait is
  paused over (subtask 3). Tests: `busy_test.go`.
- **2026-12-03, subtask 2.** `accountTime` charges busy time, not system
  time: `System.BusyTime`, which the machine sets to the engine's meter
  beside `Clock` (`SetBusyTime`); a System with no meter (a test's, with no
  engine) charges system time as before. The scheduler-off special case
  ("the clock less the boot time") is gone. `chargedTime` totals what
  every process was charged, deleted ones included; `NullTime` is the
  uptime less that, and `NullProcess` the record (NULL, PID 0, priority 0).
  The null process is in no table, so nothing lists or finds it.
  - `SetCurrent`, the first process's creation, and a process's removal
    charge the time up to that moment first, so a change of the current
    process can't move time between processes.
  - The four `lastCharge` resets are gone. Three were host waits, now
    pauses of the meter, done here and not in subtask 3 so that no commit
    charges them: `Engine.IdleUntil`'s sleep, `hostWait`, `HostIdle`, and
    `waitForTerminalInput`. Subtask 3 has the rest of A.5.
  - **A.3's 40 ms** were the boot's instructions. They run in process 1's
    context before anyone logs in, and its login time is noted after
    them, so CPU time exceeded elapsed time. `LogIn` now restarts the
    process's accounting (`restartAccounting`): what it was charged before
    becomes the null process's (decision 7). Seen on the way and not
    looked into: those 45 instructions ticked the quantum clock 45 times,
    not twice, so the boot runs at a millisecond an instruction; subtask
    7's exact figures will show the rate a program gets.
  - Found and fixed: SHOW SYSTEM showed a CPU time of zero as
    `17-NOV-1858 00:00:00.00` (a zero delta time has no negative form). It
    never came up while process 1 was charged from the boot.
  - Measured again (A.3's session, two seconds at the prompt): hardware
    clock, CPU 0.00 and elapsed 1.99; quantum clock, 0.00 and 0.00.
  - VAX-VMS-INTERNALS.md's scheduling step 1 says busy time now. Tests:
    `TestCPUTime` (rewritten, both with and without the scheduler),
    `TestNullTime`, `TestLoginRestartsAccounting`, `TestSystemLayout`'s
    zero line.
- **2026-12-03, subtask 3.** Each of A.5's sites, looked at:
  - *The scheduler's idling and `HostIdle`*: paused in subtask 2.
  - *A terminal read that blocks in the host.* Every process reads the
    terminal through one shared buffer (`System.terminalReader`), so the
    buffer now fills through `unchargedReader`, whose `Read` pauses the
    meter: one place for $QIO reads, RMS's $GET, LIB$GET_INPUT, and the
    input shims, whether the scheduler is on or not. `XFC$CONSOLE_READ`
    (`Machine.ConsoleReadByte`), which reads the input directly, pauses
    too.
  - *`XFC$CONSOLE_CMD`* (`Machine.ConsoleCommand`): paused over. The
    command may be RUN, a run inside the pause, which showed the meter of
    subtask 1 to be wrong: a pause held every run. Now a pause belongs to
    the run it began in. `BeginRun` sets the open pauses aside
    (`busyMeter.outer`) and starts unpaused; `EndRun` brings them back and
    drops the ended run's own; a resume called late, or from inside a
    nested run, finds its own level.
  - *A subprocess's CLI.* Not in A.5, found here: a subprocess's DCL is
    Go, run from its shim (`cliCommand`) inside the run that lends it the
    CPU, so its commands, SPAWN/HOST and EDIT among them, were the
    subprocess's busy time. The shim pauses while the interpreter has
    its turn (`cli.run`); an image the CLI runs is called by the engine
    after the shim returns, outside the pause.
  - *SPAWN/HOST and EDIT's host editor*: DCL commands, so they run
    outside a run (process 1), under `XFC$CONSOLE_CMD`'s pause, or under
    the CLI shim's. Nothing of their own to pause.
  - *The debugger's prompt and the interactive assembler's*: not inside
    a run. A run that stops returns from the debugger's run loop, whose
    `EndRun` is deferred, and the console reads the next command.
  - `System.PauseBusy` is the engine's, for code with a System and no
    engine (`SetBusyTime` now takes both). Tests, on clocks moved by hand:
    `TestTerminalReadUncharged`, `TestIdleWaitsUncharged`
    (`corevms/busypause_test.go`), `TestConsoleServicesUncharged`
    (`machine/busypause_test.go`), `TestPauseBusy`'s nested runs; and
    `TestSchedulerIdleUncharged`, on the host's clock, which fails with
    `IdleUntil`'s pause taken out. The CLI shim's pause has no unit test:
    by hand, a subprocess running `SPAWN/HOST sleep 2` and `LOGOUT/FULL`
    reported CPU 0.00, elapsed 2.00 on the hardware clock. Subtask 7
    makes that an end-to-end test.
  - Left as it is: a process that waits with no timer, no terminal read,
    and no host-timed wait (a lone $HIBER) is retried by the scheduler
    without a sleep (`idle`'s `retryWaiters`), and those instructions are
    its CPU time, on VMS none. Decision 9 covers it; subtask 7 measures it.
- **2026-12-03, subtask 4.** An audit and tests; no charging code
  changed.
  - *Switches.* The current process changes in three places, all of which
    charge first (subtask 2): `SetCurrent` (which `switchTo`, `SwitchCPU`,
    and `ReclaimCPU` go through), the first process's creation, and a
    process's removal. `Schedule` charges at every call besides.
  - *Subprocess CLIs and batch jobs.* A batch job's process is a CLI's,
    so subtask 3's pause in the CLI shim covers both; `LogIn` restarts a
    job's accounting at its login, as it does process 1's. It follows
    that a batch job's CPU limit counts the images it runs and not its
    DCL commands, which are Go (decision 4).
  - *The CPU quota returned at deletion and the batch CPU limit* read
    `env.cpuTime` after `accountTime`, so they follow the meter with no
    change.
  - **The quantum clock's rate is a millisecond an instruction**, which
    answers subtask 2's open question. STARTUP.COM's `set quantum 1`
    (before it runs the microkernel) sets the engine's clock quantum, and
    nothing sets it back, so `vax.quantum`, whose help says "Default 20",
    only holds until then. In deterministic mode a program's CPU time is
    therefore its instruction count in milliseconds: a million
    instructions are 1000 seconds. That is how system time has run in
    this mode all along, and this phase leaves it; whether STARTUP.COM
    should set it, or the help should say so, is the author's to decide.
  - Tests: `TestCPUTime_sharedQuantumClock` and
    `TestCPUTime_sharedHardwareClock` (`console/cputime_test.go`): two
    counting processes and a suspended one run 40,000 instructions; the
    two are charged halves, the third nothing, the charges add up to the
    busy time, and the busy time is exact (the hardware test's host clock
    moves a microsecond an instruction). `TestQuotaAndLimitUseCPUTime`
    (`corevms`): a batch job that ran 100 and waited 50,000 is not ended
    by its limit of 150 until it has run 150, and gives back the 250 of
    its 400 it didn't use.
- **2026-12-03, the quantum clock's rate.** The author: `set quantum 1`
  was an early step toward deterministic timekeeping for tests, and may
  change if this phase needs it to. It doesn't, and stays. Tried: with the
  line out of STARTUP.COM, three tests that go by the clock's rate fail
  (`TestFortranPrograms`' sysroutines, `TestFTN86Procedure`,
  `TestFTN86Oracle`), and MANUAL.md, VAX-VMS-INTERNALS.md, and
  PERFORMANCE.md all describe the millisecond an instruction. Deterministic
  mode is the tests' mode once the interactive console defaults to the
  hardware clock (subtask 6), so its CPU figures need only be repeatable.
  `HELP CONFIGURATION KEYS` now says what STARTUP.COM does to `vax.quantum`,
  as MANUAL.md did.
- **2026-12-03, subtask 5.** `--stats` ends its CPU section with
  "Process CPU Time" (`ChargedTime`) and "Null Process Time" (`NullTime`),
  which add up to the uptime on the system's clock; MANUAL.md's `--stats`
  row says so. A session of `SHOW TIME` and a second at the prompt on the
  hardware clock: process 0s, null 992.599ms. The SET DEBUG PROCESS
  trace's idle line gives the null process's time so far (`IDLE for n ms;
  NULL has had m ms`). SHOW SYSTEM is unchanged (decision 6). Test:
  `TestRun_statsProcessTime` (`cmd/govax`).
- **2026-12-03, subtask 6.** `defaultHardwareClock`
  (`cmd/govax/clockdefault.go`): when `vax.hardware.clock` is not set, an
  interactive console gets `true`, for the run only (`settings.SetDefault`,
  nothing written to the configuration file). `run` calls it before the
  machine is made, since the engine reads the key once. "Interactive" is
  standard input a terminal (`term.IsTerminal`) and no command on the
  command line: a script, a pipe, a one-shot command, and the subcommands
  built on one keep the instruction-count clock. A key the configuration
  sets, either way, is kept.
  - No test needed the key set off: every test's console reads an
    injected reader or is built without `cmd/govax`, so none is
    interactive. `TestRun_scriptKeepsInstructionClock` holds that.
    `TestDefaultHardwareClock` holds the rule.
  - By hand, at a pseudo-terminal with the key unset (`SHOW TIME`, two
    seconds, `LOGOUT/FULL`): CPU 0.00, elapsed 3.81, so the host's clock;
    the same through a pipe, elapsed 0.00.
  - MANUAL.md (the key's row and "Time") and `HELP CONFIGURATION KEYS`
    describe the default.
- **2026-12-03, subtask 7.**
  - **A lone $HIBER was charged all of its time** on the host's clock:
    200 ms of 200 measured. With no timer, no terminal read, and no wait
    for the host's time, the scheduler had nothing to sleep until, and
    tried the wait again at once, without end; the tries are
    instructions, so CPU time (and a host core). Fixed, since the phase's
    goal is exactly this figure: `idleNap` (`corevms/idle.go`) sleeps
    `hostWaitPoll` (2 ms) in the host, as the null process's time, before
    each round of tries, with the host's clock only. The nap is short
    because the run's limits are looked at between instructions. On the
    quantum clock nothing changes: a wait there is counted in
    instructions, and the tests go by the count.
  - Tests in `console/cputime_test.go`, the hardware clock's on the
    host's own clock with wide margins: `TestCPUTime_timerWait` (a 300 ms
    $SETIMR wait: under 50 ms charged, over 250 ms the null process's),
    `TestCPUTime_compute` (a loop for 200 ms: at least eight tenths
    charged, and no more than passed), `TestCPUTime_loneHibernate` (under
    a tenth), `TestCPUTime_subprocessHostProgram` (a LOGINOUT job running
    `SPAWN/HOST sleep 0.4`: under 100 ms; it fails with the CLI shim's
    pause taken out; skipped on Windows, which has no `sleep`), and
    `TestCPUTime_everyReport` (the quantum clock: 5,000 instructions are
    5.00 seconds in F$GETJPI's CPUTIM, SHOW SYSTEM, and LOGOUT/FULL
    alike, and charged plus null is the uptime).
  - Tests in `cmd/govax/clockdefault_test.go`, whole sessions:
    `TestRun_accountingHardwareClock` (SHOW TIME, a 0.4 s WAIT, SHOW
    SYSTEM, LOGOUT/FULL: at most 0.05 charged, at least 0.40 elapsed) and
    `TestRun_accountingInstructionClock` (the same with a one-second
    WAIT: exactly 0.00 and 1.00).
  - A.4's readers not checked here have tests of their own that pass
    unchanged: the termination message (`termmsg_test.go`), the quota
    returned and the batch limit (subtask 4), LIB$INIT_TIMER's family
    (`librtl/timers_test.go`).

- **2026-12-03, subtask 8.** The documents.
  - MANUAL.md: what "Charged CPU time" counts, after the LOGOUT/FULL
    example. The batch example's job was run again on a scratch volume
    (the same three-line BUILD.COM, parameters, and queue): its
    accounting line is now 0.00 and 0.00 where the manual had 0.01 and
    0.01, the other figures as printed. The interactive example's 0.05 of
    44.20 was not rerun (it is a session on the author's volume) and
    still reads as such a session would.
  - VAX-VMS-INTERNALS.md: a passage on CPU time and the null process in
    the scheduling section, `idleNap` in "Idling", the clock's default,
    and the "No null process" difference reworded.
  - DEVIATIONS.md: the Phase 140 entry (decision 9, and decisions 4 and 5
    as they differ from VMS). PLAN.md: the index row and the summary.
    CLAUDE.md: the meter in `internal/cpu`'s line, accounting in
    `internal/corevms`'s.

## Where things stand

The phase is done. What it left:

- **Interrupt service time** is the current process's (DEVIATIONS.md).
- **On the instruction-count clock a waiting process's retries are its CPU
  time**, with no pause between them; the hardware clock's are a few
  instructions every 2 ms.
- **`$SETIMR`'s CPU-time flag** (a timer on the process's CPU time,
  `timers.go`'s `timerCPUTime`) is still not implemented; the meter would
  now give it the right clock.
- **The CPU limit is enforced for batch jobs only**, as before, and counts
  the images a job runs, not its DCL commands.
- **The interactive LOGOUT/FULL example in MANUAL.md** was not rerun.
- **The CLI shim's and `IdleUntil`'s pauses** are held by tests on the
  host's own clock, with margins, not on a clock moved by hand.
