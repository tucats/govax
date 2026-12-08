# Phase 146 — Multiuser: commands in Go

**Status:** planned 2026-12-05. Survey done and reviewed 2026-12-06.
Done 2026-12-06, the author's hands-on checks passed.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 146 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, including the system loop of Phase 145, checks each requirement
below against it, settles the open questions, and rewrites the
requirements and subtasks as the phase's decisions before any other work
starts.

## Goal

A long DCL command does not stop the other users. Commands that loop over
files or blocks give the machine up between operations; commands whose
work is pure computation run it with the machine given up; and the time
that any command holds the machine is measured and bounded. Every command
that reads or changes the machine or the host is classed and gated, so
that an ordinary user cannot reach what only the operator should.

## Starting point

- **A DCL command is Go**, run on its process's interpreter goroutine
  while the engine is stopped in that process's shim. Nothing else runs
  until it returns (Phase 141, section A.5).
- **Between commands, DCL yields**, so a procedure of short commands
  shares the machine well.
- **The system loop** (Phase 145) runs the machine whatever a session is
  doing, and takes a wake-up from offloaded work.
- **The compilers reach files only through an opener** that the command
  supplies (for example `fortranIncludes`), and the PL/I compiler knows
  nothing of the machine.
- **The host gate** (`vax.host.sysprv`, `corevms/hostaccess.go`), and the
  host programs, EDIT and SPAWN/HOST (`dclcmd/edit.go`,
  `dclshell/spawnhost.go`).
- **Settings** are the govax process's: SET PROMPT and SET EDITOR write
  the configuration for everyone (finding 12).

## Governing decisions (Phase 141)

- **Decision 7, commands in Go.** Nothing shared gains a lock. Instead:
  yield points between whole RMS operations (`Context.Yield`);
  offloading of pure computation, the process waiting as for I/O while a
  goroutine computes, with file access through an opener that takes the
  baton for each RMS call; and waits in the scheduler for reads and full
  output queues. Offloading is off on the instruction-count clock.
- **Decision 11, the host.** In multiuser mode, host files need SYSPRV
  whatever `vax.host.sysprv` specifies; SPAWN/HOST is refused on a remote
  terminal; EDIT on a remote terminal is for accounts with SYSPRV (Phase
  147 provides it); writing govax's configuration is the operator's.

# Part A — The survey

Read on 2026-12-06: `console/dispatch.go`, `console/cmdcontext.go`,
`console/setcommand.go`, `console/commands.go`, `dclshell/subcli.go`,
`dclshell/dcllend.go`, `dclshell/runsystem.go`, `dclshell/spawnhost.go`,
`dclshell/prompt.go`, `dclshell/interpreter.go`, `dclcmd/context.go`,
`dclcmd/page.go`, `dclcmd/edit.go`, `dclcmd/fortran.go`,
`corevms/lend.go`, `corevms/hostaccess.go`, `corevms/commandrules.go`,
`machine/set.go`, `machine/clear.go`, `debugger/machine.go`,
`cmd/govax/main.go`, `cmd/govax/multiuser.go`, and `console.dcl`'s verbs.

## A.1 How a command holds the machine

A session's DCL runs on its interpreter goroutine. The shim
(`cliCommand`) hands it the CPU with `cli.run`, under `PauseBusy`, and
waits for a `cliYield`. The kinds today are `yieldWait`, `yieldImage`,
`yieldLogout`, `yieldCommand`, `yieldTimer`, `yieldContinue`,
`yieldEndImage`, and `yieldHold`. After each command, `commandBoundary`
hands back `yieldCommand`, and the shim returns `env.Yield()`: the
process stays computable and goes to the back of its queue.

Process 1's DCL in single-user govax lends the CPU instead (`lendCPU`),
and only when `canLend` allows: not inside a machine run (an image's
`XFC$CONSOLE_CMD`), and not in the debugger's or the assembler's prompt.

Findings:

- **Mid-command yields already work.** `commandBoundary` is called
  between the lines of a command procedure. That is in the middle of
  the outer `@` command, so `handBack` from inside a command is already
  exercised. `useShell` is not nested across a yield: `cli.run` returns
  at the yield, and the next session's `run` swaps its own Shell in. A
  `dclcmd.Context` is built per command from the Shell's own objects
  (`Out`, `ContainerSession`, `RTL`), so it stays correct across a yield.
- **Deletion during a yield unwinds.** `handBack` panics
  `errCLIAborted` when the process was deleted meanwhile. A command
  that holds open RMS files across a yield must close them in `defer`s,
  or rely on the process's rundown to close them. Subtask 3 checks which.
- **Ctrl/Y during a DCL command is deferred.** It sets
  `cli.interrupted`, which is acted on when the command is done. On VMS,
  COPY, DIRECTORY, and the compilers are images, and Ctrl/Y interrupts
  them at once.
- **No `Context.Yield` exists**, and no command loop yields.

## A.2 How long commands take

A quick timing, before subtask 2's full table: every fcalc and pcalc
module was compiled `/OPTIMIZE` through `dclcmd`, on the development
machine (10–20 million VAX instructions a second; see the memory note on
host speed). Each figure is the whole command: reading, compiling,
assembling, and writing.

| Program | Fastest module | Typical | Slowest module |
|---|---|---|---|
| fcalc (16 modules, 11,000 lines of Fortran 90) | 2 ms | 20–90 ms | 212 ms (FCMATRIX) |
| pcalc (15 modules) | 3 ms | 15–50 ms | 85 ms (PCMATRIX, PCALC) |

So one ordinary compile already holds the machine for longer than a
person notices on a slow host. On a host four times slower than this one,
FCMATRIX would hold it for most of a second. The author pointed out
(2026-12-06) that this machine is unusually fast, so a time slice that
suits it must be adjustable for slower hosts (D.1).

## A.3 How a command could give the machine up

- **A yield point** is `handBack(yieldCommand)` in a session, and
  `lendCPU` in process 1, called from inside a command. It needs a hook
  on `dclcmd.Context`, because dclcmd knows nothing of DCL.
- **An offload** needs a new yield kind. The process waits in the
  scheduler while a goroutine computes. When the goroutine needs a file,
  it must run RMS code with the baton. The interpreter goroutine is the
  natural server for that request: it already owns the baton whenever
  its shim runs it. So the shim's wait test is "the work is done, or it
  has a request". A request makes the process computable, the shim runs,
  the interpreter goroutine runs the RMS call, and it hands back the
  wait again. RMS code then only ever runs on the interpreter goroutine.
- **The compilers' structure fits.** `compileFortran` reads its sources
  through RMS, calls `fortran.CompileAll` (pure, apart from the
  `Includes` and `Modules` openers), assembles the MACRO, and then writes
  the listing, modules, MACRO, and object through RMS. Only the middle
  (compile and assemble) moves to the goroutine. The openers become
  baton calls. The PL/I command has the same shape (`Opener: includes`).
- **Shared state inside the compilers** has not been audited for
  goroutines yet. Package-level caches and maps would race with another
  session's compile. `go test -race` on an offloaded compile beside a
  second compile finds them (subtask 4).

## A.4 Session I/O for commands (finding 13)

- **`Context.ReadReply`** is `Interpreter.ReadReply`, which reads
  `Interpreter.In`, the host's input. In multiuser mode `In` is an empty
  reader (`main.go`), so a session's TYPE/PAGE ends after its first
  screen, as at the end of input. In single-user govax, a subprocess's
  TYPE/PAGE reads process 1's console input. Both are wrong. The CLI
  already has the right read: `cli.readTerminal`, which INQUIRE and
  `/CONFIRM` use (`ConfirmPrompter`, `ParameterPrompter`).
- **The screen's size** (`Context.TerminalSize`) asks the host terminal
  through `c.Out`'s file descriptor. A session's `Out` is `cliOutput`,
  which has none, so a session always gets `vax.console.lines` or 24
  lines and an unknown width. The session's Terminal knows its size
  (`Terminal.Size`, and the device's page and width characteristics).
- **Echo** is already the session's own. A driven Terminal's line editor
  honours `TT$M_NOECHO` (`corevms/driven.go`). `Interpreter.TerminalEcho`
  is used only by process 1's `readTerminal`. Nothing to do here.
- **`LendTerminal`** is the Interpreter's, so every session lends the
  host terminal: a session at a virtual line running EDIT would take the
  console's keyboard. That is D.6's refusal.

## A.5 The machine's and the host's commands (finding 11)

Phase 42 moved the commands for the machine's state (registers, PTEs,
the SCB, stacks, EXAMINE and DEPOSIT) into the debugger, which Phase 145
refuses in multiuser mode. What is left in `console.dcl` that reads or
changes the machine, the host, or govax's configuration:

| Command | What it touches | Gate today |
|---|---|---|
| ASM, DEBUG, INITIALIZE/MEMORY, INITIALIZE/VAX, SET QUANTUM, GO, CALL, RUN/DEBUG | The machine itself | Refused in multiuser mode (Phase 145, D.6) |
| SET DEBUG (SET DBG) | The CPU's trace flags, for every process; traces go to the machine's output | None |
| SHOW DEBUG | Reads the flags | None |
| PRINT | Evaluates expressions that can read any address in kernel mode (`Machine.loadSized` under `withKernelMode`), S0 included. It prints only with SET VERBOSE on | None |
| SET RADIX, SHOW RADIX | `Machine.Radix`, shared by every session; PRINT's input radix | None |
| SET VERBOSE | `Machine.Verbose`, shared: MOUNT's reports and PRINT's output | None |
| TIME *command* | The engine's instruction count across the command, which includes other processes' instructions | None |
| SHOW MEMORY, SHOW MEMORY/FILES | Physical memory, the layout, the page files | None (open on VMS too) |
| SHOW VERSION, SHOW SHARE_PREFIX | govax's version, the share prefix | None |
| SET PROMPT | A session's prompt (Phase 144, D.5); the configuration only in process 1's DCL | Per session already |
| SET EDITOR | Writes `vax.editor.*` to the configuration, for everyone | None |
| F$CONFIG | Reads any configuration key | None |
| EDIT | Runs a host editor on a host scratch file, at the host terminal | None (the host gate is not asked) |
| SPAWN/HOST | A host program | `HostCommandAllowed` (SYSPRV when the gate is on) |
| MOUNT and INITIALIZE/CONTAINER of a container file | A host file | `HOST_FILE` rule |
| MOUNT, DISMOUNT, INSTALL, DEFINE/DEVICE MD | Volumes, images, RAM disks | `commandRules` (Phase 94) |
| AUTHORIZE | SYSUAF | The file's protection (Phase 95) |
| STOP, SET PROCESS | Other processes | `MayAffect` |
| Queue commands | The queue database | `queuesecurity.go` |
| A host file name anywhere | The host | `HostAllowed` (with the gate on) |

Findings:

- `System.HostRequiresSYSPRV` is read from `vax.host.sysprv` at boot
  (`machine.go`). Nothing forces it in multiuser mode.
- EDIT asks no gate at all, so with `vax.host.sysprv` on, an ordinary
  user can still run the host editor.
- `commandRules` is the place for new command gates: a table keyed by
  command, each with a `PrivilegeRule`.

## A.6 Settings and recall (findings 12 and 17)

- **SET PROMPT** is already per session (Phase 144, D.5). The operator's
  session in multiuser mode is a CLI too, so nothing writes
  `vax.console.prompt` in multiuser mode.
- **The recall buffer** of a session is its own, in memory (Phase 145,
  D.4). Finding 17 is done.
- **SET EDITOR** is the one command left that writes the configuration
  from any session.

## A.7 SPAWN/HOST/NOWAIT (finding 22)

`RunSystem` already calls `pollHostJobs` between bursts, and a program's
end raises the wake-up (Phase 145). But `hostJobs` belongs to the
Interpreter, not to a process. `pollHostJobs` writes through whichever
Shell is current, and in the loop that is process 1's. Process 1's `Out`
is the host's standard output, not the console session's Terminal. So a
session's program output goes past its terminal's output queue, and
would reach the console even for a session elsewhere. A session's own
command boundaries also poll every job, whoever started it. The jobs
need an owner, and the poll must write to the owner.

SPAWN/HOST that waits (and EDIT) at the console still stops the machine
while the host program runs (Phase 145, A.2).

## A.8 The measurements (subtask 2)

Measured on 2026-12-06 by `TestCommandTimes` (`internal/dclcmd/cmdtimes_test.go`),
which runs only when asked:

    GOVAX_CMDTIMES=1 go test ./internal/dclcmd -run TestCommandTimes -v -count=1

Each command runs through `dclcmd` on a 400,000-block volume, five times; the
figure is the median. A DCL command runs no VAX code, so its host time is the time
it holds the machine. The inputs:

- fcalc's 16 and pcalc's 15 modules.
- BIG.TXT: 40,000 lines of 64 characters, about 5,200 blocks. BIG2.TXT is the
  same file with one line in 500 changed.
- [TREE.D1] to [TREE.D10]: 100 small files each, 1,000 in all.
- [COPY]: one directory of 1,000 files.

"After" is with ods2 v0.1.35 (below). ★ marks a command over the 5 ms bar (D.1).

| Command | Before | After |
|---|---:|---:|
| FORTRAN/OPTIMIZE, each fcalc module | 2–200 ms, 13 of 16 ★ | the same |
| PLI/OPTIMIZE, each pcalc module | 4–132 ms, 14 of 15 ★ | the same |
| MACRO FCMATRIX.MAR, PCMATRIX.MAR | 33, 20 ms ★ | the same |
| LINK fcalc, pcalc (/MAP/FULL) | 51, 45 ms ★ | the same |
| LIBRARY/CREATE/OBJECT, 31 objects | 60 ms ★ | the same |
| LIBRARY/LIST/FULL/NAMES | 0.8 ms | the same |
| ANALYZE/OBJECT FCMATRIX (3.8 MB of output) | 23 ms ★ | the same |
| ANALYZE/IMAGE FCALC.EXE | 0.4 ms | the same |
| ANALYZE/RMS_FILE BIG.TXT | 0.0 ms | the same |
| DIFFERENCES BIG.TXT BIG2.TXT, and /SLP | 85, 86 ms ★ | the same |
| SUMSLP of BIG.TXT | 281 ms ★ | the same |
| CONVERT BIG.TXT, sequential | 115 ms ★ | the same |
| CONVERT/FDL BIG.TXT, indexed | 465 ms ★ | the same |
| COPY BIG.TXT | 6.8 ms ★ | the same |
| APPEND BIG2.TXT to a copy of BIG.TXT | 300 ms ★ | the same |
| TYPE BIG.TXT (2.7 MB, to a buffer) | 4.9 ms | the same |
| SEARCH BIG.TXT | 9.9 ms ★ | the same |
| DUMP BIG.TXT (10 MB of output) | 113 ms ★ | the same |
| SEARCH [TREE...], 1,000 files | 5.9 ms ★ | the same |
| DIRECTORY [TREE...], and /FULL | 0.4, 3.1 ms | the same |
| BACKUP [TREE...] to a save set | 8.6 ms ★ | the same |
| BACKUP restore of that save set to [REST...] | 374 ms ★ | 263 ms ★ |
| COPY [TREE...] into [COPY], 1,000 files | 942 ms ★ | 317 ms ★ |
| RENAME [COPY]\*.\*;\*, 1,000 files | 2,881 ms ★ | 501 ms ★ |
| PURGE [COPY], 1,000 of 2,000 files | 1,973 ms ★ | 192 ms ★ |
| DELETE [COPY]\*.\*;\*, 1,000 files | 676 ms ★ | 76 ms ★ |
| INITIALIZE/CONTAINER, 200,000 blocks | 0.4 ms | the same |
| MOUNT of a 200,000-block volume | 0.0 ms | the same |

SET FILE and SET SECURITY with wildcards were not timed. Each writes one header a
file, as PURGE does, so they are treated like PURGE.

Findings, from the table and from a CPU profile of the same run:

- **Nearly every command is over the bar.** The exceptions are DIRECTORY,
  LIBRARY/LIST, ANALYZE/IMAGE, ANALYZE/RMS_FILE, TYPE, INITIALIZE/CONTAINER (a
  sparse host file), and MOUNT (which reads lazily). These need nothing.
- **Most of the time is host I/O, not computation.** ods2 reads and writes one
  512-byte block per host call, and file data is not cached. In a FORTRAN compile,
  `fortran.CompileAll` is about 30% of the time; writing the MACRO, object, and
  listing through RMS is most of the rest. In PL/I, `pli.Compile` is about 20%.
  MACRO, LINK, and LIBRARY are almost all writes. DIFFERENCES, SUMSLP, CONVERT,
  APPEND, and DUMP are reads and writes, with little computation.
- **So offloading helps only the compilers.** An offload (D.3) frees the machine
  for the compile itself, about a quarter of the command. The reads and writes
  stay with the baton, and need yield points like any other command's. The table
  names FORTRAN and PL/I for D.3's offload, with the assembly of their MACRO
  inside it. MACRO, LINK, and LIBRARY get yield points between files and records
  instead: offloading them would free almost nothing.
- **Some single RMS calls are long.** A yield point between RMS calls cannot split
  these:
  - `rms.Session.Copy` of one file: 7 ms for BIG.TXT, growing with the file's size.
  - `CreateRecordFile`, which writes a whole file in one call: SUMSLP's output,
    and each compiler file through `writeCompilerFile`.
  - `ReadRecordFile` and `readInput`, which read a whole file: DIFFERENCES' inputs.

  D.2's last sentence covers them. Subtask 3 gives each one a form that yields
  every so many blocks or records.
- **Directories were quadratic.** ods2's `Directory.Insert` and `Remove` re-laid
  out every entry of a directory and rewrote every block on each call. Making n
  files in one directory therefore wrote about n²/30 blocks, and a single
  operation in a 1,000-file directory wrote about 30 blocks. At the author's
  request (2026-12-06), this was fixed in ods2 v0.1.35, which works as VMS
  does:
  - **Insert** writes only the one block where the entry sorts. A full block
    splits into halves. When the entry was added at the block's end (files made
    in order), the full block is kept as it was and the next block begins.
  - **Remove** changes one block, and drops it only when it is empty.

  The header is written only when the number of blocks in use changes. After the
  fix, one operation in a 1,000-file directory costs 0.08 to 0.5 ms, so a yield
  between files bounds these commands well. `tools/odscheck` found no problems
  in a volume after 1,500 random creates, 700 deletes, and 1,600 renames, and
  every govax test passes unchanged. A directory's blocks are no longer packed
  full, so a directory's used size can differ from before. That is VMS's own
  behavior, and no test or oracle depends on it.
- **What is left in the directory commands** is not directory writes:
  - Every lookup reads the whole directory, which a cache could avoid.
  - A file grows one block at a time, and each extension rewrites its header:
    about a third of all block writes in the run.

  Neither is in this phase. A change to how files extend would change their
  allocations, which DIRECTORY/SIZE=ALL shows and which oracles hold to VMS. Both
  are listed under "Where things stand".

# Part B — Decisions

Proposed by the survey (2026-12-06) and reviewed by the author on
2026-12-06 (see "The review"). "D.n" names
decision n. "Unconfirmed" marks a rule that no manual or probe settles;
each becomes a DEVIATIONS.md entry when its subtask lands. "govax's own"
marks a rule with no VMS counterpart.

1. **The time slice, and which commands need it** (A.2; open question
   1). A new configuration key, `vax.command.slice`: the longest a DCL
   command holds the machine before it yields at its next yield point,
   in milliseconds, from 1 to 1000, default 20. The key has a validator
   in `configKeys` and an entry under HELP CONFIGURATION KEYS, which
   tells the owner of a slow host to lower it. govax's own.
   Twenty milliseconds is a delay that a person typing does not notice
   on this machine. Because the slice is measured in the host's time, a
   slower host gets the same delay at the same setting, and less VAX
   work in it. Lowering the key there makes the switching finer.

   Subtask 2's measurement uses a stricter bar than the slice, so that
   slower hosts are covered: a command needs a yield point or an offload
   if, on a large input, it holds the machine for more than **5 ms** on
   this machine (a quarter of the default slice, for a host four times
   slower).

2. **`Context.Yield`** (A.1, A.3; subtask 3). `dclcmd.Context` gains
   `Yield func() error`, which the console fills from the interpreter.
   A command calls it between two whole RMS operations: between files,
   and every so many records or blocks within a large file. It does
   nothing, at no cost, when:

   - no other process is computable (so a single-user run with no
     subprocesses is unchanged byte for byte);
   - the command runs inside a machine run (an image's
     `XFC$CONSOLE_CMD`) or wherever `canLend` says no;
   - on the host's clock, less than the slice has passed since the
     command started or last yielded;
   - on the instruction-count clock, fewer than 64 calls have been made
     since the last yield. That keeps runs deterministic, and lets the
     multiuser harness test yields on that clock.

   Otherwise a session hands back `yieldCommand` (the process stays
   computable), and process 1 lends the CPU (`lendCPU`). A Ctrl/Y or
   Ctrl/C typed during the command is handled as today: noted, and acted
   on when the command is done (the review, Question 2). `Yield`'s error
   result is for a failure of the hand-back itself.
   The yield points go in COPY, APPEND, BACKUP, DIRECTORY, DELETE,
   PURGE, RENAME, SEARCH, DUMP, TYPE, SET FILE and SET SECURITY with
   wildcards, CONVERT, DIFFERENCES, ANALYZE/RMS_FILE, and
   INITIALIZE/CONTAINER, as subtask 2's table confirms. A single RMS call
   that is itself long (a helper that copies a whole file in one call)
   is split where the table finds one.

3. **Offloading** (A.3; subtask 4). `dclcmd.Context` gains
   `Offload func(work func()) error` and `Baton func(call func())`. The
   interpreter runs `work` on a new goroutine, then hands back a new
   kind, `yieldOffload`. The shim returns
   `env.WaitFor(done-or-request, 0)`, a wait in LEF that ends when the
   work is done or asks for the baton. Both raise the System's wake-up.
   A `Baton` call from the work sends its function to the interpreter
   goroutine, which runs it (it holds the baton then) and hands back the
   wait again. In process 1, `Offload` lends the CPU with the same test.

   - Offloading is off on the instruction-count clock (Decision 7): there
     `Offload` runs `work` inline and `Baton` calls directly, exactly as
     today.
   - The compile's host time is not charged to the process, as no DCL
     command's is today (`PauseBusy`). govax's own.
   - **Order:** PL/I first (plain Go, one opener), then FORTRAN (two
     openers: includes and modules), then MACRO's assembly, LINK, and
     LIBRARY as subtask 2's table names them. The assembly of a
     compiler's MACRO goes inside the same offload.
   - Each offloaded package passes `go test -race` with two compiles
     running at once. Package-level state that races is made per
     compile.

4. **Ctrl/Y during an offload** (open question 2; the review). The
   key does not end the wait. It is noted, as for any DCL command, and
   acted on when the command is done. The offload's wait tests only the
   work's end and its requests. The process's deletion is different: it
   ends the wait. The goroutine then runs on, unobserved. Its next
   `Baton` call returns an error without running anything, so a compile
   that still needs a file stops soon, and its result is dropped. A
   compile that needs no more files finishes in the background, using
   host time but nothing shared. govax's own.

5. **Session I/O** (A.4; subtask 5).

   - `ReadReply` in a CLI's DCL reads through `cli.readTerminal("")`,
     the session's Terminal, Ctrl/Z included. This also fixes single-user
     govax's subprocess TYPE/PAGE, which reads process 1's input today
     (a single-user change, logged when it lands).
   - `Context.ScreenSize` comes from the process's terminal, the
     device's page length and width (SET TERMINAL/PAGE and /WIDTH, which
     an SSH window will set in Phase 147). Process 1's console is
     unchanged.
   - Echo needs nothing (A.4).
   - `LendTerminal` is nil for a session whose terminal is not the
     console's line (D.6).

6. **The host** (A.5; subtask 7).

   - In multiuser mode, `System.HostRequiresSYSPRV` is forced on when
     the system comes up, whatever `vax.host.sysprv` says, with no
     message. The configuration is not changed.
   - EDIT asks `HostCommandAllowed`, as SPAWN/HOST does. That is a
     single-user change only when `vax.host.sysprv` is on.
   - On a terminal other than the console's line, SPAWN/HOST (with or
     without /NOWAIT) and EDIT are refused, whoever asks:
     `%VAX-E-NOTREMOTE, !AS is not available on a remote terminal`
     (working text). Phase 147 brings EDIT back there for SYSPRV,
     through a pseudo-terminal. Until Phase 147, "remote" means any
     session's line but the console's, the harness's lines included.
     *(Resolved in Phase 147: EDIT runs at an SSH terminal with a pty.)*

7. **The audit's gates** (A.5; open question 3; subtask 6). Three
   classes: the **operator's** (given only at the console, by the
   console session: D.8's definition), **privileged** (a rule in
   `commandRules`), and **open**. In single-user govax nothing changes.

   | Command | Class in multiuser mode | Why |
   |---|---|---|
   | SET DEBUG, SET DBG | Operator's | Traces every process; output goes to the console |
   | PRINT | Operator's | Reads any memory in kernel mode, other users' data included |
   | SET RADIX | Operator's | Only PRINT reads it |
   | SET EDITOR | Operator's | Writes the configuration |
   | ASM, DEBUG, INITIALIZE/MEMORY, INITIALIZE/VAX, SET QUANTUM, GO, CALL, RUN/DEBUG | Refused, as now | Phase 149 decides what returns to the operator |
   | SET VERBOSE | Open, made per session | It becomes the Shell's own, not the Machine's |
   | SHOW DEBUG, SHOW RADIX, SHOW MEMORY, SHOW VERSION, SHOW SHARE_PREFIX, SHOW EDITOR, TIME, F$CONFIG | Open | They reveal nothing of another user's data |
   | EDIT, SPAWN/HOST | D.6 | |
   | MOUNT, DISMOUNT, INSTALL, DEFINE/DEVICE MD, container files | Privileged, as now | Phase 148 adds the volume kinds |
   | AUTHORIZE, STOP, SET PROCESS, queues | As now | Already checked by VMS's rules |

   The operator's refusal is a new message, `%VAX-E-NOTOPER, !AS is the
   operator's: give it at the console` (working text). govax's own.

8. **The operator** (open question 3; subtask 6). In multiuser mode,
   "the operator" is the console session: the process logged in on
   `OPA0:` by `StartConsoleSession`, and its subprocesses. The
   alternative is the OPER privilege. The console is chosen because these
   commands either write to the host's console (traces) or change govax
   itself, and because whoever sits at the console already controls the
   govax process. govax's own (Question 3).

9. **SPAWN/HOST programs** (A.7; subtask 8; the review). SPAWN/HOST is
   govax's own, so the simplest behavior that is correct is the rule.
   A `hostJob` records the process that started it. Each DCL polls only
   its own jobs, at its command boundaries and before each prompt, as
   today, so a program's output appears at the owner's next command,
   through the owner's own output. The system loop no longer writes host
   output through process 1's Shell; it raises nothing but the wake-up it
   raises now. When the owner is deleted, its programs are killed, as
   `EndHostJobs` kills them at the end. Single-user govax is unchanged.
   SPAWN/HOST that waits, and EDIT, at the console still stop the
   machine while the host program runs; that is left for Phase 147, with
   EDIT's pseudo-terminal (the review, Question 6). *(Resolved in Phase
   147: both run offloaded.)*

10. **Fairness** (subtask 10). A harness test with two lines: user A
    runs a long COPY (yields, on the instruction-count clock) and then a
    compile (offloaded, the work held at a gate that the test controls,
    so that the timing is deterministic). User B types SHOW TIME
    meanwhile. B's command must complete before A's does, and B's delay
    must stay under a bound counted in instructions (COPY) or reached
    with A's work still held (compile).

## Answers to the open questions

1. **The threshold.** The slice, `vax.command.slice`, defaults to 20 ms
   and is adjustable for slow hosts. Measurement flags anything over
   5 ms on this machine (D.1).
2. **Ctrl/Y in an offloaded compile.** It waits for the command to
   end, as Ctrl/Y does for every DCL command today. Only the process's
   deletion abandons the computation, which stops at its next file
   request or at its end (D.4).
3. **Which machine commands are harmless.** The SHOW commands, TIME, and
   F$CONFIG are open. PRINT (which reads any memory), SET DEBUG,
   SET RADIX, and SET EDITOR are the operator's. SET VERBOSE becomes per
   session (D.7).
4. **Yields in single-user mode.** Yes. A yield does nothing unless
   another process is computable, so a run without subprocesses cannot
   move. On the instruction-count clock the yields are counted, and so
   deterministic. If an oracle with SPAWN/NOWAIT beside a long command
   moves, subtask 3 reports it for review (D.2).

## Questions for the review

1. **The slice.** Is `vax.command.slice`, in milliseconds with a default
   of 20, the right name and default? Is 5 ms on this machine the right
   bar for which commands need treatment?
2. **Interrupting a command.** D.2 and D.4 let Ctrl/Y and Ctrl/C end a
   long DCL command (COPY, a compile) at its next yield, or at once when
   it is offloaded, with no CONTINUE. Today the key waits until the
   command ends. Is ending the command right, in single-user govax too?
3. **Who is the operator.** D.8 makes it the console session. The
   alternative is any session with the OPER privilege. Which?
4. **PRINT and SET RADIX.** D.7 makes them the operator's. PRINT could
   instead read only the session's own address space in user mode, which
   would make it open. Is that worth doing now, or later with Phase 149's
   debugger?
5. **Host output at a prompt.** D.9 writes a SPAWN/HOST/NOWAIT
   program's output to its owner's terminal as it comes, redrawing a
   pending read around it. The alternative keeps today's behavior: the
   output appears at the owner's next command. Which?
6. **SPAWN/HOST and EDIT at the console** (D.9) wait in the scheduler
   rather than stopping the machine. Is this wanted in this phase, or
   left for Phase 147 with EDIT's pseudo-terminal?

## The review (2026-12-06)

The author's answers:

1. **The slice**: `vax.command.slice`, 20 ms by default, and the 5 ms
   bar, as proposed (D.1).
2. **Ctrl/Y** waits for a long command to end, as today. Neither a
   yield point nor an offload acts on it (D.2, D.4).
3. **The operator** is the console session, and only it, to start with
   (D.8).
4. **PRINT and SET RADIX** are the operator's (D.7).
5. **Host output** keeps today's behavior, appearing at the owner's
   next command. SPAWN/HOST has no VMS counterpart, so the simplest
   behavior to implement is the right one (D.9).
6. **SPAWN/HOST and EDIT at the console** go on stopping the machine
   until Phase 147 (D.9). *(Resolved in Phase 147.)*

## Subtasks

Rewritten by the survey (2026-12-06) and confirmed by the review
(2026-12-06). "D.n" is Part B's decision n. Each is one commit, tested,
with the docs it touches.

1. **Survey.** Read the command dispatch, the yields of `subcli.go`, and
   the system loop. Settle the open questions. Rewrite the requirements
   as decisions. The author reviews the result. (done 2026-12-06)
2. **Measure** (D.1). Each command of Phase 141's A.5 table, first two
   rows, on large inputs, timed on this machine. The table goes in this
   doc, with the commands over 5 ms marked. (done 2026-12-06)
3. **`vax.command.slice` and `Context.Yield`** (D.1, D.2). The key, its
   validator and HELP; the hook and its rules on both clocks; the yield
   points in the commands that subtask 2 names; the files closed on
   deletion during a yield. Tests: a yield in the middle of a large COPY
   with another user's command completing meanwhile; a Ctrl/Y during a
   long COPY acted on after it; every oracle unchanged. (done 2026-12-06)
4. **Offloading** (D.3, D.4). `yieldOffload`, `Offload`, and `Baton`;
   PL/I first, then FORTRAN, then the others that subtask 2 names; Ctrl/Y
   (acted on after the compile) and deletion during an offload; `-race` with two compiles at once; an
   offloaded compile that INCLUDEs a file, read through the baton while
   another process runs. (done 2026-12-06)
5. **Session I/O** (D.5). `ReadReply` and the screen size through the
   session's terminal; `LendTerminal` only at the console. (done 2026-12-06)
6. **The audit's gates** (D.7, D.8). The operator's commands and their
   message; SET VERBOSE per session; a test of each gate for the
   operator and for an ordinary user. (done 2026-12-06)
7. **The host** (D.6). The forced gate; EDIT's gate; the remote refusals.
   (done 2026-12-06)
8. **SPAWN/HOST programs** (D.9). Jobs with owners, each DCL polling
   its own; no host output through process 1's Shell in the loop;
   programs killed with their owner. (done 2026-12-06)
9. **The fairness test** (D.10). (done 2026-12-06)
10. **Documents.** USERS-GUIDE.md (which commands an ordinary user may
    give in multiuser mode, and why; `vax.command.slice` and slow hosts),
    HELP CONFIGURATION KEYS,
    VAX-VMS-INTERNALS.md (yields and offloading), DEVIATIONS.md for what
    is unconfirmed, PLAN.md's summary. Each follows
    `docs/planning/STYLE-GUIDE.md`. (done 2026-12-06)

Phase 141's "settings per session" subtask is gone: SET PROMPT and the
recall buffer were made per session by Phases 144 and 145 (A.6), and SET
EDITOR's gate is in subtask 6.

## Tests

- A yield point taken in the middle of a large COPY, with another user's
  command completing meanwhile.
- An offloaded compile that INCLUDEs a file, with the file read through
  the baton while another process runs.
- Ctrl/Y during a long COPY and during an offload, acted on after the
  command; a process deleted during an offload.
- Each gate of the audit, for the operator and for an ordinary user.
- Every existing oracle unchanged on the instruction-count clock.
- `go test -race` on every package that offloads.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- Responsiveness as a person sees it: typing commands in one session while another runs a long compile or COPY.
- The operator's commands refused in a second session, and accepted at the console.

## Out of scope

- Locks on shared structures (rejected by Decision 7).
- EDIT through a pseudo-terminal (Phase 147). *(Resolved in Phase 147.)*
- The debugger's commands (Phase 149).

## Where things stand

Every subtask is done (2026-12-06), and both of the author's hands-on checks
have passed (progress log).

Found in subtask 3, for later:

- A command that reads a whole file, changes it in memory, and writes it back
  (LIBRARY's update of a library) holds its copy across its yield points.
  LIBRARY takes no claim on the library, so a second LIBRARY of the same
  library by another user in between would be lost. On VMS, LIBRARIAN has the
  library open throughout. The fix is a claim on the library for the command.
  *(Resolved in Phase 155.)*
- DCL yields use no quantum, so a session boosted by its terminal read keeps
  its boost through a long command's yields: two such sessions take turns
  ahead of a process of lower priority. Subtask 9's fairness test is the place
  to look at it. *(Settled in subtask 9: each slice given up costs a priority,
  as a quantum's end does, so the boost wears off in six slices.)*

Follow-ups outside this phase, from A.8:

- ods2 extends a file one block at a time and rewrites its header each time.
  Extending by more would change files' allocations, which oracles hold to VMS,
  so it needs a probe of VMS's rule first.
- ods2 reads a whole directory for every lookup. A per-directory cache would cut
  the reads that remain in COPY, RENAME, and PURGE.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-06** — Subtask 1, the survey, drafted (Parts A and B). A
  quick timing of the fcalc and pcalc compiles (A.2) puts one module at
  2 to 212 ms on this machine. Mid-command yields can reuse the existing
  `yieldCommand` hand-back. Offloading needs a new yield kind, with the
  interpreter goroutine serving the work's file requests. Findings 12 and
  17 are already done (A.6). Found: a session's TYPE/PAGE reads the
  host's input (A.4); EDIT asks no host gate (A.5); SPAWN/HOST/NOWAIT
  output in the loop goes to process 1's output, not the owner's terminal
  (A.7); PRINT reads any memory in kernel mode (A.5). At the author's
  request, the time slice is a configuration key (`vax.command.slice`),
  with a default that suits this fast machine and room for slower hosts
  (D.1).
- **2026-12-06** — The author reviewed the survey. The slice and the
  5 ms bar stand. Ctrl/Y waits for a long command to end, as today, so
  D.2 and D.4 no longer act on it at a yield or in an offload. The
  console session is the only operator. PRINT and SET RADIX are the
  operator's. SPAWN/HOST/NOWAIT output keeps appearing at the owner's
  next command, each DCL polling only its own jobs. SPAWN/HOST and EDIT
  at the console are left for Phase 147. Subtask 1 done.
- **2026-12-06** — Subtask 2, the measurements (A.8). Added `TestCommandTimes`,
  which runs only with `GOVAX_CMDTIMES` set. Nearly every command is over the
  5 ms bar. A profile shows that most of each command's time is host block I/O,
  not computation: a compile's own work is 20–30% of it. So D.3's offload is for
  FORTRAN and PL/I only, and MACRO, LINK, and LIBRARY get yield points. Three
  kinds of single RMS call are long enough to need splitting: `Copy` of one file,
  `CreateRecordFile`, and `ReadRecordFile`.
- **2026-12-06** — In the same subtask, at the author's request, ods2's
  directory writes were fixed (ods2 v0.1.35, which go.mod now pins). Insert and
  Remove rewrote every block of a directory on each call. They now change the one
  block involved, as VMS does, and split or drop a block only when they must.
  RENAME of 1,000 files in one directory went from 2.9 s to 0.5 s, PURGE from
  2.0 s to 0.19 s, DELETE from 0.68 s to 0.08 s, and COPY from 0.94 s to 0.32 s.
  `tools/odscheck` passes a volume that went through 3,800 random operations;
  every govax test passes.
- **2026-12-06** — Subtask 3, `vax.command.slice` and the yield points.
  `dclshell/cmdyield.go` is the rule (`CommandYield`): nothing unless another
  process is computable and the command may give the CPU up, then on the host's
  clock once the slice has passed, and on the instruction-count clock every 64th
  yield point. A session hands back `yieldCommand`; process 1 lends the CPU.
  `dclcmd.Context.Yield` is it, as `func() bool` rather than D.2's
  `func() error`: a loop that holds a directory needs to know whether the CPU
  was given up, and the hand-back has no failure of its own. A long command
  starts with `defer c.yielding()()`, which lends the yield point to its RMS
  session (`rms.Session.Yielding`, `rms/yield.go`) for RMS's own loops: COPY,
  DELETE, PURGE, and RENAME between files, DIRECTORY between directories,
  SEARCH and APPEND between files, and every 128 blocks or records of one file
  in the volume-to-volume `Copy`, `CreateRecordFile`, `ReadRecordFile`,
  SEARCH's reads, and CONVERT's input. The commands' own loops yield between
  files (SET FILE and SET SECURITY, BACKUP's save, restore, and compare,
  LIBRARY's inserts, LINK's inputs), every 128 records (APPEND, CONVERT's
  output, DUMP), and between reading, working, and writing (MACRO, LINK,
  DIFFERENCES, SUMSLP, ANALYZE). ods2 shares a volume's bitmaps among all its
  users, but a directory's header is read when the directory is opened, so a
  loop that holds a directory opens it again after a yield point that gave the
  CPU up (`reopenDirectory`; `TestNoUncheckedAccess` names it). A deletion
  during a yield unwinds the command through its defers (`errCLIAborted`), which
  release RMS's claims and close the files it opened through RMS's services.
  The multitest harness gained `TypeWhen` and `HangUpWhen`, typed from inside
  process 1's lending test so that they land in the middle of a command, and
  `Run` offers a typed interrupt key at once. Tests (`multitest/yield_test.go`):
  BOB's DIRECTORY, typed with ALICE's COPY of 300 files, finds some of them;
  a Ctrl/Y typed during a procedure's COPY is acted on after the COPY, the
  procedure's next line not run; a session whose line drops mid-COPY is deleted,
  and BOB copies into the same directory after. Each fails with the yields
  disabled. Every other test is unchanged.
- **2026-12-06** — Subtask 4, offloading (`dclshell/offload.go`). FORTRAN's
  and PL/I's compiles, with the assembly of their MACRO, run on a goroutine of
  their own, the work, while the command's process waits in LEF: a session's
  DCL hands back `yieldOffload`, whose shim waits (`WaitUntil`) until the work
  is done or has a call for the baton, and process 1's DCL lends the CPU with
  the same test, or, with nothing to lend it to, waits in the host. The shape
  differs from D.3's: `Context.Offload` hands its work the baton as an argument
  (`func(work func(baton func(call func()) error))`), so there is no separate
  `Baton` field, and dclcmd's `withBaton` routes the openers through it: PL/I's
  and FORTRAN's include and module openers, FORTRAN's module search, and the
  system macro library MACRO's assembly reads. Outside an offload `withBaton`
  calls directly. A baton call after the process's deletion returns an error
  without running anything; the compile reports the file it couldn't read and
  stops, its result dropped. MACRO, LINK, and LIBRARY are not offloaded:
  subtask 2 found their time mostly RMS's, so they have yield points (A.8).
  Offloading needs the hardware clock; `Interpreter.OffloadAlways` turns it on
  for tests on the instruction-count clock, and `OffloadGate` holds the work so
  that a test can act while it waits. The multitest harness waits for host work
  (`System.HostWaitPending`) rather than calling a run with every process
  waiting a deadlock. Both compilers pass `go test -race` with two compiles
  and assemblies at once (`TestConcurrentCompiles` in `internal/pli` and
  `internal/fortran`); neither needed a change. Tests
  (`multitest/offload_test.go`): BOB's command runs to its end while ALICE's
  compile is held, and her compile then reads its `%INCLUDE` through the baton,
  links, and runs; a Ctrl/Y during a procedure's offloaded compile is acted on
  after it, the object made and the procedure's next line not run; a session
  whose line drops during the offload is deleted, the work writes nothing, and
  BOB's session goes on. Each fails with offloading off. Every other test is
  unchanged.
- **2026-12-06** — Subtask 5, session I/O (`dclshell/sessionio.go`). A
  session's or a subprocess's DCL gives its commands three things of its own
  terminal's. `ReplyPrompter` is the new `Context.AskReply`, which paging uses
  in place of `ReadReply`: it writes "Press RETURN to continue" and reads the
  reply at the terminal, as INQUIRE does (`readTerminal`), Ctrl/Z its end of
  file; a batch job's reads the end of file at once. `SessionScreen` is the
  screen size, the terminal's page length and width as SET TERMINAL/PAGE and
  /WIDTH leave them (`corevms.Terminal.ScreenSize`; a page under 2 lines takes
  the line's). `TerminalLender` is `LendTerminal` only at the console's line
  (`Terminal.IsConsole`): process 1, the operator's session, or a subprocess
  in single-user govax. Process 1's DCL is unchanged in all three. The one
  single-user change: a SPAWNed subprocess's TYPE/PAGE now reads its replies
  as INQUIRE in a subprocess does, from the shared terminal, not straight from
  process 1's input. Tests (`multitest/sessionio_test.go`): a session with
  SET TERMINAL/PAGE=5 sees four lines and the prompt per screen and the whole
  file after two Returns; a Ctrl/Z at the first prompt ends the display. Both
  fail without the change. Every other test is unchanged.
- **2026-12-06** — Subtask 6, the audit's gates (`dclshell/operator.go`). In a
  multiuser system SET DEBUG (and SET DBG), PRINT (and ECHO), SET RADIX, and
  SET EDITOR are the operator's: DCL's dispatch refuses them, after the parse,
  in every session but the console session (`Environment.IsConsoleSession`;
  only it, per the review, not its subprocesses), with
  `%VAX-E-NOTOPER, !AS is the operator's: give it at the console`
  (`VAX_NOTOPER`, govax's own). Process 1's DCL and every DCL of a
  single-user govax are the operator's. `VAX_NOTREMOTE`, subtask 7's, was
  added with it. SET VERBOSE is each session's own in a multiuser system
  (`Shell.verbose`, starting as the machine's): `CommandVerbose` gives
  MOUNT's `Context.Verbose` and PRINT its setting, PRINT now asking it before
  `Machine.PrintItems` (the old `Print`, ungated) rather than reading
  `Machine.Verbose` itself. The machine's flag stays for what is the
  machine's (a HALT's message, the assembler's), which the operator's session
  no longer changes in a multiuser system. Tests
  (`multitest/operator_test.go`): each operator's command is refused for
  ALICE with its name and allowed to the operator, the open commands working
  for both; ALICE's SET NOVERBOSE leaves the operator's PRINT printing and the
  operator's own silences it. Both fail without the gate. Every other test is
  unchanged.
- **2026-12-06** — Subtask 7, the host. `BecomeJobController` turns
  `System.HostRequiresSYSPRV` on, leaving `vax.host.sysprv` as it is. EDIT
  now asks `HostCommandAllowed` before it opens the file, as SPAWN/HOST does;
  in single-user govax that refuses EDIT, with SYSTEM-F-NOPRIV, only to a
  process without SYSPRV when `vax.host.sysprv` is on. At a terminal that
  isn't the console's (`Interpreter.Remote`, the opposite of subtask 5's
  `atConsole`; `Context.Remote` for EDIT) SPAWN/HOST, with or without
  /NOWAIT, and EDIT are refused before the host's gate is asked, whoever
  types them: `%VAX-E-NOTREMOTE, !AS is not available on a remote terminal`.
  A batch job has no terminal and isn't remote: its host programs are behind
  the gate alone, as before. Tests (`multitest/host_test.go`): ALICE and
  SYSTEM at users' lines are refused the three; the operator at the console,
  without SYSPRV, is refused SPAWN/HOST and EDIT with SYSTEM-F-NOPRIV. With
  the refusal taken out, the first test hangs in a host editor that has no
  input, which is what the refusal prevents. Every other test is unchanged.
- **2026-12-06** — Subtask 8, SPAWN/HOST programs (`dclshell/spawnhost.go`).
  A `hostJob` records its owner, the Shell of the DCL that started it.
  `pollHostJobs` looks only at the running DCL's own, so a program's output
  goes out through its owner's output, at the owner's next command or prompt.
  The system loop's poll, made with process 1's Shell, now sees only process
  1's own, and so no longer writes a session's program's output to the host.
  Process 1's wait at its prompt (`awaitLine`) waits on its own programs
  only. When a CLI ends, by LOGOUT or by its process's deletion, its programs
  are killed and finished up, their /INPUT and /OUTPUT files completed, with
  nothing more shown (`endShellHostJobs`, from `runInterpreter`'s exit);
  `EndHostJobs` still ends every one left as govax ends. In single-user govax
  this changes one thing: a SPAWNed subprocess's program is polled by the
  subprocess's DCL, not by whichever DCL runs. `Interpreter.HostJobsRunning`
  lets the harness wait for a program as it waits for an offload. Tests
  (`multitest/hostjob_test.go`): the operator's program's output is shown at
  the operator's next command, not at ALICE's, though ALICE's comes first; a
  program still running when the operator's session ends is killed (its
  process id checked on the host). Both fail without the change. Every other
  test is unchanged.
- **2026-12-06** — Subtask 9, the fairness test (`multitest/fairness_test.go`).
  ALICE runs a COPY of 300 files and then a PL/I compile; BOB types SHOW TIME
  during each; CAROL runs a DCL loop throughout, so that someone always wants
  the CPU (a command gives it up only then, and the harness looks at the
  scripts only when it does). During the COPY, BOB's command is done within
  128 of ALICE's files of his typing it (64 yield points per slice, at least
  one per file, and twice that for room), well before the COPY ends; during
  the compile, it is done while ALICE's work is still held at its gate. With
  the yields disabled, BOB waits for the whole COPY. On the boost left from
  subtask 3: a yield that gives the CPU up puts the process back in its queue,
  and the next choice of it lowers its priority by one, as at a quantum's end
  (`sched.Reschedule`), so a session's terminal-read boost wears off one step
  per slice (10, 9, 8, 7, 6 over ALICE's COPY) and nothing renews it. That is
  VMS's rule with a slice for a quantum; the test holds the sequence to it.
  Found and fixed on the way: an interactive session's process was scheduled
  at base priority 0. `startLogin` created it through $CREPRC with no base
  priority, and `LogIn` set the account's priority (4) in the process record,
  which SHOW PROCESS reads, but not in the scheduler, so a batch job (which
  sets its queue's) or a created process at 4 would have run ahead of every
  session. `startLogin` now sets the scheduler's base to the account's, as
  batch.go already did for a queue's (`TestSessionBasePriority`). Every
  other test is unchanged.
- **2026-12-06** — Subtask 10, the documents. USERS-GUIDE.md's "A multiuser
  system" gained three sections: "Commands for the operator" (the four commands,
  `%VAX-E-NOTOPER`, the SHOW commands open to everyone, SET VERBOSE per
  session), "Host programs and the host's gate" (the forced gate,
  `%VAX-E-NOTREMOTE`, SPAWN/HOST/NOWAIT's owner), and "Long commands" (yield
  points, `vax.command.slice` on a slower host, compiles in the background,
  Ctrl/Y). `vax.command.slice` is in the machine's key table, and EDIT and "Who
  may use host files" name EDIT's gate. HELP: CONFIGURATION's slice entry no
  longer names a compile among the commands it governs; PRINT, SET DEBUG, SET
  EDITOR, and SET RADIX name the operator's rule; SET VERBOSE, its per-session
  setting; EDIT and SPAWN /HOST, the gate, the remote refusal, and a /NOWAIT
  program's owner. VAX-VMS-INTERNALS.md: 7.11 describes yield points and
  offloading, 7.18 the operator's commands and the host, 7.19 the deviation.
  DEVIATIONS.md has a Phase 146 entry, and the Phase 145 entry's refused
  commands point to it. PLAN.md has the phase's summary. Phase 146 done.
- **2026-12-06** — The author's hands-on checks. The operator's commands
  (PRINT, SET RADIX, SHOW RADIX) worked at the console of `govax --multiuser 0`
  as expected. Responsiveness did not: with a `SPAWN/NOWAIT COPY` of 3,600
  files running, `SHOW TIME` typed at the console echoed at once but answered
  only when the COPY was done, a second or two later. The cause: a yield point
  gave the CPU up only if another process was already computable, and process
  1, lending the CPU while it waits for the console's line, is in a wait that
  only the scheduler's look before a choice tests. With the COPY alone,
  nothing chose, so the typed line was never seen. A multiuser session typing
  while another's COPY ran alone would have waited the same way. Subtask 9's
  fairness test missed it because CAROL's loop was always computable. Fixed:
  when the slice is up and nothing is computable, `CommandYield` has the System
  look first (`PollEvents`: typed lines, waits that are over, timers), as the
  scheduler does before each choice. `TestTypingDuringLoneCopy` (BOB types
  during ALICE's COPY, nothing else running) fails without the fix. The
  responsiveness check is to be run again.
- **2026-12-06** — The author ran the responsiveness check again with the fix:
  `SHOW TIME` typed during the `SPAWN/NOWAIT COPY` of 3,600 files answered at
  once. Both hands-on checks have passed.
