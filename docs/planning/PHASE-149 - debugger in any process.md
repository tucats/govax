# Phase 149 — Multiuser: the debugger in any process

**Status:** done 2026-12-06. Every subtask is done, and the author's
hands-on checks of subtasks 4, 6, and 7 have been made, the first's two
faults fixed. Single-user Ctrl/Y now interrupts as VMS's does (the
author's call, 2026-12-06), checked by hand too. DEBUG and SYSDEBUG now
have their own prompts, help, and commands in every mode (the author's
request, the same day), checked by hand.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 149 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, classes every debugger command, settles the open questions, and
rewrites the requirements and subtasks as the phase's decisions before any
other work starts.

This phase needs the multiuser mode of Phase 145. It does not depend on
Phases 148 or 150.

## Goal

DEBUG works for any user, in any process, on that user's own image, as
the VMS debugger does: its own session, eventpoints, and modes; EXAMINE
and DEPOSIT with the process's own access; STEP, GO, and breakpoints that
stop only that process while the others run. What works the machine as a
whole moves to a separate command, `SYSDEBUG`, which needs CMKRNL and is
given at the console. In single-user govax, no debugger script breaks.

## Starting point

- **One debugger, the machine's** (`internal/debugger`), reaching the
  machine through `machine/export.go`. DEBUG, ASM, GO, CALL, STEP, and
  breakpoints are process 1's (`processOneCommands`, `VAX_NOTSUBPROC`).
  EXAMINE and DEPOSIT reach any memory, including the kernel's (finding
  10).
- **Breakpoints, tracepoints, and watchpoints act only while process 1
  runs** (`Machine.RunningProcessOne`).
- **The debugger's output is held to VMS's logs** by
  `TestDebuggerSessionOracle`.
- **In multiuser mode, DEBUG is refused** (Phase 145).

## Governing decisions (Phase 141)

- **Decision 12, the debugger split in two.** DEBUG (and RUN/DEBUG, and
  an image linked /DEBUG) debugs the image in the process that asked, in
  any process: its own session, eventpoints, and modes; EXAMINE and
  DEPOSIT with the process's own access, in user mode; STEP, GO, and
  breakpoints its own, the other processes running meanwhile. Physical
  and system memory, page table entries, the PSL and the privileged
  registers, another process's context, the interactive assembler writing
  into the kernel, INITIALIZE, GO and CALL of bare addresses, SET QUANTUM,
  and freezing the scheduler move to `SYSDEBUG`, which needs CMKRNL and is
  given at the console (the review, question 3).
- **The review, question 10**: SSH (Phase 147) comes before this phase.

## The survey (subtask 1, 2026-12-06)

### How the debugger works now

- **One `Debugger`, installed once** (`debugger.Install`, from
  cmd/govax) as the machine's `machine.Debugger`. Its state (about 50
  fields: eventpoints, step defaults, display modes, radix, scope, the
  examined location, SET LOG and SET OUTPUT, the inputs being read) is
  the one session's. `New` also sets six of the machine's hooks to it:
  `OnUnhandled`, `OnSignal`, `DebugBuiltins`, `DebugRegister`,
  `DebugScoped`, and `DebugNames`. A second debugger would replace the
  first one's hooks.
- **The debugger drives the machine itself.** GO, STEP, and CALL call
  `runLoop` (`runcontrol.go`), which steps the whole machine one
  instruction at a time (`Machine.BeginStep`, `StepMachine`), with every
  process scheduled, and checks the eventpoints between instructions.
  The checks are made only when the CPU holds process 1 (`mine`). STEP is
  a synchronous sequence of these runs (`step.go`: `stepOnce`,
  `stepUnit`, `stepToClass`, `stepReturn`), with one-shot breakpoints for
  STEP/OVER and STEP/RETURN, and the traced-program handling of
  `traced.go` around them.
- **Four loops step the engine**, all through `BeginStep` and
  `StepMachine`: the debugger's `runLoop`, `stepOne` in `step.go`, the
  system loop (`dclshell/runsystem.go`'s `stepSystem`), and process 1's
  lending between commands (`dclshell/dcllend.go`). A per-process check
  placed in `BeginStep` and `StepMachine` reaches all four.
- **Memory** is read and written by `Machine.loadSized` and its
  companions inside `withKernelMode`: in kernel mode, through the current
  process's page tables. A page that can't be read is
  `%DEBUG-E-NOACCESSR`. `vm.Memory.ProbeAccess` already answers whether a
  mode may read or write a page.
- **Symbols** come from process 1's images only: `DebugPrograms`,
  `DebugProgramAt`, `LineStart`, and the symbolizer all use
  `Machine.images()`. Another process's images are in
  `Machine.ImageState(env)`, with their debug tables read the same way
  when the image is activated (`ActivateCreatedImage`).
- **Output** goes through `Machine.Printf` to `Hooks.Output()`, the
  output of the DCL running now. In a session, that is already the
  session's terminal.
- **A process with a CLI** (a multiuser session, a subprocess, a batch
  job) runs its DCL on a goroutine of its own, entered from the engine
  through the CLI shim's XFC (`subcli.go`). The engine is stopped in the
  shim while the DCL runs, so the DCL sees its own process as the
  current one: its registers in the CPU and its P0 and P1 space mapped.
  When the DCL must wait for input, the shim returns `ErrWait`, the
  process waits in the scheduler, and the others run. Ctrl/Y already
  uses this path: an AST enters the DCL in the middle of the command that
  ran the image, with the image paused beneath it (`resumeControlY`).
- **The refusals.** `processOneCommands` (ASM, DEBUG, INITIALIZE/MEMORY,
  INITIALIZE/VAX, SET QUANTUM) are `%VAX-E-NOTSUBPROC` in a subprocess
  and `%VAX-E-NOTMULTI` in every multiuser session. RUN/DEBUG is
  `%VAX-E-NOTMULTI` in a multiuser session (`Interpreter.Run`), and an
  image linked /DEBUG runs there without the debugger.
- **The oracle.** `TestDebuggerSessionOracle` replays 45 sessions from
  VMS 7.1 and 7.3 (`testdata/dbg`, `dbg85`, `dbg89`, `dbg113`, `dbgcmd`,
  `trace73`), each a VMS user process debugging its own image, so they
  are as much the process debugger's oracle as the machine debugger's.
  None of the listed differences (`expectedDifferences`) comes from the
  kernel-mode memory access.

### The commands, classed

Every verb, keyword, and qualifier of `debug.dcl`, classed as the
program's (in DEBUG and in SYSDEBUG) or the machine's (in SYSDEBUG, and in
single-user govax's DEBUG at the console). "VMS" marks the VMS debugger's
own commands; the rest are govax's own.

#### The program's commands

| Command | Forms and qualifiers | Notes |
|---|---|---|
| EXIT, QUIT | | VMS |
| HELP | topic | VMS |
| @file (INCLUDE) | | VMS |
| GO | [address] | VMS. In DEBUG the address is the process's own, in user mode. |
| CALL | routine [(args)]; /STEP (/BREAK, /DEBUG, /DBG) | VMS; /STEP is govax's own and harmless in a process. |
| STEP | /INSTRUCTION, /LINE, /INTO (/IN), /OVER, /RETURN, /BRANCH, /CALL, /[NO]SILENT, /[NO]SOURCE, count | VMS |
| SET BREAK | /AFTER, /TEMPORARY, /CALL, /BRANCH, /LINE, /EXCEPTION, /RETURN, /INSTRUCTION[=(opcodes)], WHEN, DO | VMS; **/FAULT is the machine's** |
| SET TRACE | /AFTER, /TEMPORARY, /CALL, /BRANCH, /LINE, /RETURN, /INSTRUCTION, WHEN, DO | VMS |
| SET WATCH | /AFTER, /TEMPORARY, WHEN, DO | VMS |
| SET STEP, SET LOG, SET OUTPUT | | VMS |
| SET SOURCE | /MODULE | VMS |
| SET MODE, SET RADIX (/INPUT, /OUTPUT), SET LANGUAGE, SET TYPE (/OVERRIDE) | | VMS |
| SET MODULE (/ALL), SET SCOPE (/MODULE, /CURRENT), SET IMAGE | | VMS |
| SHOW BREAK, TRACE, WATCH, STEP, LOG, OUTPUT, SOURCE | | VMS |
| SHOW IMAGE (/FULL), MODULE (/SHARE), SCOPE, TYPE (/OVERRIDE), LANGUAGE, MODE, RADIX | | VMS |
| SHOW SYMBOL | /ADDRESS, /TYPE, pattern [IN modules] | VMS; **/ALL and /SYSTEM are the machine's** (the machine's symbol table) |
| SHOW CALLS, SHOW STACK | count | VMS |
| SHOW REGISTERS, SHOW PSL | | govax's own; the process's R0–PC and PSL |
| SHOW R0 … R15, AP, FP, PC | | govax's own; the process's register |
| SHOW SP, SHOW USP | count, /ALL | govax's own; in DEBUG both are the user stack |
| CANCEL (CLEAR) BREAK | /ALL, /CALL, /BRANCH, /LINE, /EXCEPTION, /RETURN, /INSTRUCTION | VMS; **/FAULT is the machine's** |
| CANCEL TRACE, WATCH, SOURCE (/MODULE), RADIX, MODE, SCOPE, TYPE (/OVERRIDE) | | VMS |
| EXAMINE | every qualifier but /PTE: /SOURCE, /INSTRUCTION, /OPERANDS, the types, the radixes, /[NO]SYMBOLIC, /PSL, /PSW; /CONSTANTS and /SHAREABLE (govax's own) | VMS; **/PTE is the machine's** |
| DEPOSIT | every qualifier, /INSTRUCTION included | VMS |
| EVALUATE (/ADDRESS, /CONDITION_VALUE, the radixes), SYMBOLIZE, TYPE | | VMS |

#### The machine's commands

| Command | Forms and qualifiers | What it works |
|---|---|---|
| ASM (ASSEMBLE) | [file]; the interactive assembler | writes anywhere, the kernel too |
| SET PSL | field=value, … | the whole PSL: mode, IPL, IS |
| SET PTE (SET PAGE) | address [TO address] field=value, … | page table entries |
| SET FAULT HISTORY | count | the engine's fault history |
| SET VM, SET NOVM, SET MAPEN | | memory management on or off |
| SET BASE | address | the console's EXAMINE cursor |
| SET PROCESS | /VISIBLE, [pid or name] | another process's context |
| SET QUANTUM | count | the scheduler |
| SET BREAK/FAULT, CANCEL BREAK/FAULT | code | the engine's fault delivery, every process |
| SHOW CPU_STATUS, CLOCK, BASE | | the CPU, the privileged registers, the clock |
| SHOW MEMORY (VM) | /STATISTICS, /RUNTIME, /FULL | physical memory and the pools |
| SHOW STRING_POOL (STRINGS), SHIM | | the kernel's tables |
| SHOW TB (TRANSLATION_BUFFER), REGIONS, PAGE (PTE) | /READ, /WRITE | translation and page tables |
| SHOW SCB | /ALL | the system control block |
| SHOW EXCEPTIONS (FAULTS), INSTRUCTIONS | /MODES, /PROFILE, /UNIMPLEMENTED, /ALL | the engine's counters |
| SHOW QUANTUM, SHOW PROCESS (PROCESSES) | | the scheduler, every process |
| SHOW ISP, KSP, ESP, SSP | count, /ALL | the inner modes' stacks |
| SHOW P0BR … TBCHK | | each privileged register |
| SHOW SYMBOL/ALL, SHOW SYMBOL/SYSTEM | | the machine's symbol table |
| CANCEL INTERRUPT | /ALL, code | pending interrupts |
| CANCEL TB, CANCEL STRINGS, CANCEL SYMBOLS | /ALL, /TEMPORARY | the TB, the kernel's pool, the machine's symbols |
| EXAMINE/PTE | | page table entries |

Two of Decision 12's items aren't commands of their own. "GO and CALL of
bare addresses" is GO and CALL with no image beneath them, code that ASM
put in memory: only the machine debugger runs without an image, so it is
the machine's by that alone. "Another process's context" is SET PROCESS.

## Decisions

These settle the proposed requirements and the open questions. The
author accepted them on 2026-12-06 (see "The review").

1. **One debugger, two targets.** The commands and their state become a
   session (`Session`), and what the commands work on becomes a target:
   - **The machine target** is the present debugger: the CPU and memory
     in kernel mode, process 1's images, the run loop over the whole
     machine. Single-user DEBUG and SYSDEBUG use it.
   - **The process target** is one process with a CLI (a multiuser
     session, a subprocess, a batch job): its image's registers, its
     memory in user mode, its own images' symbols
     (`ImageState(env)`), and run control by resuming the process.
     DEBUG, RUN/DEBUG, and an image linked /DEBUG use it in every such
     process.

   Every command is one piece of code for both. The machine's commands
   (the second table) are bound only for the machine target. The six
   machine hooks that `New` sets are kept per target, and the machine
   calls the hooks of the process the CPU holds.

2. **Single-user govax keeps today's DEBUG (question 1).** Process 1's
   DEBUG, RUN/DEBUG, and image linked /DEBUG stay the machine debugger,
   both halves, unchanged, so no script breaks and the oracle needs no
   change. SYSDEBUG is accepted there too, as the same session, so the new
   verb works everywhere. In a single-user subprocess, DEBUG becomes the
   process debugger rather than `%VAX-E-NOTSUBPROC`. *(Revised
   2026-12-06, the author's call: single-user DEBUG keeps the machine
   target but is the VMS debugger, "pure", its machine commands refused
   as a process debugger's are; only SYSDEBUG, or DEBUG/SYSTEM, has
   them, at a SYSDBG> prompt. See the log.)*

3. **A machine command in DEBUG** is refused as the VMS debugger refuses
   a command that it doesn't have: `%DEBUG-E-SYNTAX` naming the word. A
   second line, govax's own, names the way in, as
   `%DEBUG-I-CONSOLECOMMAND` does for a console verb: a new
   `%DEBUG-I-SYSDEBUG, 'SHOW TB' is a SYSDEBUG command`.

4. **Eventpoints stay checks at the instruction boundary**, made for the
   process that set them. This changes requirement 3, which proposed the
   process's own trace and breakpoint faults, for these reasons:
   - Every eventpoint kind but the address breakpoint (/LINE, /CALL,
     /BRANCH, /INSTRUCTION, /RETURN, watchpoints, STEP/RETURN's wait, the
     traced-program handling) is already a boundary check, held to VMS
     by the oracle. Breakpoint instructions would replace only one kind,
     and the rest would stay checks anyway.
   - A BPT written into a shareable image's page, or into any shared
     page, would stop every process that runs it. A check stops only the
     process that set it.
   - Nothing that a user sees would differ.

   The check is one test per instruction when no process is being
   debugged. The process target stops only in user mode, as the VMS
   debugger does. Code in the inner modes (a system service, a shim) is
   stepped over as one instruction.

5. **The run control becomes a monitor.** GO, STEP (every unit, mode,
   and class), STEP/RETURN's pending returns, the traced-program
   handling, watchpoints, the signal and unhandled-condition breaks, and
   CALL's return become a state machine that is consulted before and
   after each instruction of its process. It returns "go on" or "stop
   here, and why". The machine debugger's run loop drives the same
   monitor ("step the machine until process 1's monitor stops"), so the
   oracle holds the one implementation. The monitor itself does no I/O.
   A tracepoint is a stop whose report the session prints, after which
   the program goes on.

   *(Revised in subtask 3, 2026-12-06: the run control stays the
   synchronous code it is, and runs as a coroutine of its process. See
   "Decision 5, revised" below.)*

6. **A stop is a hand-off to the process's CLI.** When the monitor of
   process P says stop, the stepping code (the system loop, process 1's
   lending, or the machine debugger's run loop) doesn't run P's
   instruction. It enters P's CLI with a "debugger" reason, the hand-off
   that Ctrl/Y's AST already makes, and leaves the image's registers in
   the CPU. The session reports the stop and reads DBG> commands from P's
   terminal, or from DBG$INPUT (in a batch job, SYS$INPUT, as on VMS).
   While it waits for a line, P waits in the scheduler with its PC where
   it stopped, and the others run. When P runs again, the check at that
   boundary enters the CLI again. GO and STEP arm the monitor and hand the
   CPU back. Ctrl/C while the program runs stops it at P's next boundary
   and returns to DBG>, as an open session's run does today (the VMS
   debugger's rule; not probed). Ctrl/Y goes to DCL as for any image.

7. **Memory access with the process's protection (requirement 4).** The
   process target reads in user mode, through P's page tables: a page that
   the image can't read is `%DEBUG-E-NOACCESSR`, as now. DEPOSIT writes a
   page that the image can write. It also writes the image's own private
   read-only pages (its code), as the VMS debugger does when it changes a
   page's protection to patch a program; a shared page (a global section,
   an installed image) that the image can't write is `%DEBUG-E-NOACCESSW`.
   The registers are the image's own. A DEPOSIT to the PSL that REI would
   refuse (a mode, an IPL, IS, or a reserved bit) is refused. Which
   message is used for that refusal is unconfirmed, and subtask 5 chooses
   it.

8. **SYSDEBUG (question 2).** It is a verb of console.dcl that needs CMKRNL
   (`%SYSTEM-F-NOPRIV`). In a multiuser system it is given only at the
   console (`%VAX-E-NOTOPER`, as for the other operator commands). In
   single-user govax it is process 1's (`%VAX-E-NOTSUBPROC` in a
   subprocess). In a multiuser system:
   - The console's SYSDEBUG asks the system loop to stop, as a shutdown
     does, and its process waits. The loop returns, process 1 takes the
     CPU back, and the machine debugger runs on process 1, as in
     single-user govax, with the console's terminal as its input and
     output.
   - **At its prompt, the machine is frozen.** No process runs, the
     terminals' input is queued, timers fall due late, and the idle limit
     (`vax.multiuser.idle`) doesn't count the time. This is a debugger
     that holds the machine, as XDELTA holds a VMS system. The other
     proposal, letting the system run between its commands, would change
     the state between one EXAMINE and the next.
   - **Its GO, STEP, and CALL run the machine** as single-user govax's
     do: every process is scheduled, the sessions' DCLs run, and the
     system loop's polls (terminal input, SSH logins, hang-ups) are made
     from the run loop. Its eventpoints are process 1's, as in
     single-user govax. SET PROCESS chooses the process to look at.
   - EXIT resumes the system loop, and the console's SYSDEBUG command
     completes.

9. **ASM is wholly SYSDEBUG's (question 3).** It writes anywhere, the
   kernel included, and the interactive assembler is the machine's. A
   program's code is patched with DEPOSIT/INSTRUCTION, the VMS debugger's
   way, which the process debugger has.

10. **GO address and CALL routine are the program's.** This refines
    Decision 12. The VMS debugger has both. In a process, they move the
    image's own PC, or call its own routine, in user mode, and need no
    privilege.

11. **DEBUG at the DCL prompt of a process** works as DEBUG/RESUME in the
    DCL Dictionary: after a Ctrl/Y has interrupted an image, it brings
    that image under the debugger, its registers read from beneath the
    Ctrl/Y AST. With no image interrupted, "no action occurs". Single-user
    process 1's DEBUG, which opens the machine debugger on the machine as
    it stands, is unchanged (Decision 2).

12. **The session's files are the process's.** @file, DBG$INPUT,
    DBG$HELP, SET LOG, and SET SOURCE's directories are found with the
    process's default directory and logical names (the `Console`
    interface's file functions, answered by the DCL of the session's
    process).

### Decision 5, revised (subtask 3, 2026-12-06)

The run control is not rewritten as a state machine. It stays the
synchronous code it is (`runLoop`, `stepUnit`, `stepOne`, STEP/OVER's
nested run, `deliverPendingTrace`'s), and the target supplies the few
things it asks of the machine (`Target`: take the CPU, begin and end a
run, freeze the others for a STEP, let a switch happen, execute the
next instruction, whose process the CPU holds, call a routine). The
machine target does what the code did. A process target runs the same
code on its process's command interpreter's goroutine, where the
session's commands run anyway, as a coroutine of the process:

- Its "execute the next instruction" hands the CPU back to the engine
  with a request that the process's next instruction run, and waits.
  The engine runs the process's instruction when the scheduler gives it
  the CPU, the other processes running meanwhile. Right after it, at
  the process's next boundary in user mode, the check in
  `Machine.StepMachine` hands the result back to the session, which
  goes on where it was (Decision 4: code in the inner modes is one
  step).
- A stop is the session going on to read DBG> commands, as now.
  Waiting for a line, it hands the CPU back with a wait; the process
  waits in the scheduler with its PC where it stopped, and the check at
  that boundary enters the session again when the process next runs
  (Decision 6).

Why: Decision 5's purpose was a run control that one process can drive
while the others run, and that the oracle holds as one implementation.
The coroutine gives both without rewriting about 1,500 lines that the
oracle and the run-control tests hold exactly (the step's nested runs,
the traced-program handling, STEP/OVER's ends that a break leaves set).
The run control isn't changed at all, so the risk that made subtask 3
"the phase's largest and riskiest step" goes. The cost is a hand-off
between two goroutines for each instruction a debugged process runs
under GO or STEP: a program under a process debugger runs slower than
the machine debugger's. If that matters, a later step can let the
engine side run the process freely while only address breakpoints are
set (the common case), handing off only at one of them. Nothing a user
sees differs.

## Subtasks

1. **Survey.** Read `internal/debugger`, `debug.dcl`, and
   `machine/export.go`. Class every command and qualifier in a table in
   this doc. Choose how single-user DEBUG keeps the machine's commands.
   Settle the open questions. The author reviews the result. (done
   2026-12-06)
2. **A session and its target** (Decisions 1–3). `Debugger` split into
   the session's state and a target interface, with the machine target as
   today's. Each machine command marked by its class and refused for a
   process target with the SYSDEBUG hint. The six machine hooks kept per
   target. Single-user behavior unchanged; the oracle held. (done
   2026-12-06)
3. **The run control behind the target** (Decision 5, revised). The run
   control's uses of the machine (take the CPU, begin and end a run,
   freeze the others for a STEP, a switch, the next instruction, whose
   process the CPU holds, a call) made the target's, the machine target
   doing what the code did. Single-user behavior unchanged; the oracle
   and every run-control test held. (done 2026-12-06)
4. **The process target** (Decisions 4, 6, 11 in part, 12). DEBUG,
   RUN/DEBUG, and an image linked /DEBUG in a CLI process. The check in
   `BeginStep` and `StepMachine`, the run control's coroutine on the
   CLI's goroutine (Decision 5, revised), the hand-off to the CLI, DBG> at the
   process's terminal or DBG$INPUT, Ctrl/C, the process's own symbols,
   and the refusals lifted. Tested first with a single-user subprocess
   and a batch job, then a multiuser session. (done 2026-12-06)
5. **Memory access with the process's protection** (Decision 7). Reads,
   writes, the code-patching rule, and the registers and PSL. (done
   2026-12-06)
6. **SYSDEBUG** (Decisions 8 and 9). The verb, the privilege and console
   checks, the system loop's stop and resume, the console's terminal as
   the session's I/O, and the run loop's polls in a multiuser system.
   (done 2026-12-06)
7. **DEBUG after Ctrl/Y** (Decision 11). The interrupted image's
   registers from beneath the AST, and CONTINUE or GO resuming it. The
   author wants it in this phase (the review, question 5). (done
   2026-12-06)
8. **Multiuser tests.** Two users debugging two images at once on
   virtual lines, with a third user unaffected. Every oracle session
   replayed in a session's process debugger. Protection: an ordinary
   user's EXAMINE of system space fails, and the operator's SYSDEBUG
   EXAMINE of the same address succeeds. (done 2026-12-06)
9. **Documents.** USERS-GUIDE.md (DEBUG in multiuser mode, SYSDEBUG),
   HELP for both, and the debugger's section in VAX-VMS-INTERNALS.md.
   Each follows `docs/planning/STYLE-GUIDE.md`. (done 2026-12-06)

## Tests

- `TestDebuggerSessionOracle` and every debugger test unchanged, through
  every subtask.
- The oracle's sessions replayed in a process debugger (a subprocess or
  a session), with the same expected differences, or fewer.
- An ordinary user's EXAMINE of system space fails with
  `%DEBUG-E-NOACCESSR`; the operator's SYSDEBUG EXAMINE of the same
  address succeeds.
- A breakpoint in one user's image stops only that process: another
  user's commands complete meanwhile, within the fairness bounds of
  `multitest/fairness_test.go`.
- A breakpoint in a shareable image that two users run stops only the
  user who set it.
- A machine command in DEBUG gives `%DEBUG-E-SYNTAX` and the SYSDEBUG
  hint.
- SYSDEBUG without CMKRNL, at a remote terminal, and in a subprocess is
  refused; at the console it freezes the system until EXIT.

## Questions for the author's review

1. **Eventpoints as boundary checks** (Decision 4), not the process's own
   BPT and trace faults as requirement 3 proposed. Agreed?
2. **SYSDEBUG freezes the system at its prompt** (Decision 8), and runs
   it during its GO, STEP, and CALL. Agreed, or should the system run
   between its commands?
3. **GO address and CALL routine stay in DEBUG** (Decision 10), confined
   to the process, refining Decision 12's "GO and CALL of bare
   addresses". Agreed?
4. **A single-user subprocess's DEBUG becomes the process debugger**
   (Decision 2), rather than staying refused. Agreed?
5. **DEBUG after Ctrl/Y** (Decision 11, subtask 7): in this phase, or
   future work?

## The review (2026-12-06)

The author agreed to every proposed answer:

1. **Eventpoints**: boundary checks, made per process (Decision 4).
2. **SYSDEBUG**: the system is frozen at its prompt and runs during its
   GO, STEP, and CALL (Decision 8).
3. **GO address and CALL routine** stay in DEBUG, confined to the
   process (Decision 10).
4. **A single-user subprocess's DEBUG** is the process debugger
   (Decision 2).
5. **DEBUG after Ctrl/Y** is in this phase (subtask 7).

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- DEBUG in an SSH session on a program of the user's own, with another session running meanwhile; SYSDEBUG at the console.

## Out of scope

- A debugger for another user's process (VMS's SET PROCESS in the
  debugger), unless the survey finds it small. The survey found that it
  isn't small: it needs a session to drive a monitor in a process other
  than its own.
- The kept debugger (DEBUG/KEEP, and the debugger's RUN and RERUN).
- SYSDEBUG's eventpoints in a process other than process 1 (SET PROCESS
  moving them).

## Where things stand

The phase is done. Subtasks 5–9 added DEBUG after Ctrl/Y, the
multiuser tests (and the process oracle, which found two bugs), DEBUG
and SYSDEBUG told apart in every mode (the SYSDBG> prompt, DBG$HELP's
two modules, DEBUG/SYSTEM), and the documents. The list of follow-ups
below is what is left for a later phase.

Subtasks 1–4 are done: the command classification and twelve
decisions, accepted in the author's review; a session and its target,
with the machine's commands refused for a process target; the run
control behind the target (Decision 5 revised: a coroutine of the
process, not a state machine); the process target, so that RUN/DEBUG and
an image linked /DEBUG run under the process's own debugger in a
subprocess, a session, and a batch job; memory access with the
process's protection; SYSDEBUG; DEBUG after Ctrl/Y, with Ctrl/Y at a
session's or subprocess's command level 0 now pausing the image, as on
VMS. The author's hands-on check found two faults, both fixed. Next:
subtask 8, the multiuser tests.

Follow-ups found in subtask 4, for later subtasks or a later phase:

- **No echo of DBG> commands read from a file.** A procedure's data
  lines and a batch job's file give the session its commands, but the
  output doesn't show `DBG> ` and the command, as a terminal's does.
  Unconfirmed what VMS's log shows; a probe could settle it. *(Resolved
  in Phase 151 for a procedure at a terminal: VMS's debugger reads the
  terminal, not the data lines. A batch job's file stays open.)*
- **Ctrl/C's message** is the machine debugger's: `%VAX-I-ATTENTION,
  execution interrupted at PC = ... in process ...`. VMS's debugger
  says something else (unconfirmed what). *(Resolved in Phase 151: it
  says nothing, and DBG> comes back.)*
- **A GO's speed.** Each instruction is a hand-off between the
  interpreter's goroutine and the engine's: a GO runs about 2.6 million
  instructions a second, against the machine debugger's 17 million. A
  fast path (the eventpoints checked on the engine's side, the
  interpreter's turn only at a stop) would close most of the gap.
- **SYS$INPUT a mailbox.** `readDebugLine` tries the process's
  SYS$INPUT first; a read that has to wait on a mailbox isn't handled.
- **CALL's "value returned" message** is missing in every session (the
  oracle's `reasonCall`), the process debugger's among them. *(Resolved
  in Phase 151.)*
- **SYSDEBUG's runs are untested by code.** GO, STEP, and CALL in a
  multiuser SYSDEBUG (process 1 has no program, so GO and STEP need an
  address), the polls made from its run loop, and Ctrl/C at the console
  stopping such a run were left to the author's hands-on check, which
  didn't report on them.
- **$STATUS after Ctrl/Y and EXIT or STOP at command level 0** is
  SS$_CONTROLY (`%X00000611`), as when Ctrl/Y ended the image there
  before subtask 7. Unconfirmed: VMS's LIB$PAUSE gives SS$_NORMAL in
  process 1 (testdata/lib57), and a probe of Ctrl/Y would settle it. *(Resolved in Phase 193: VMS 7.1 keeps `$STATUS`
  after Ctrl/Y and EXIT, testdata/mnt191's F01 and G01, and govax now
  does, in every process; STOP is taken to keep it too.)*
- **DEBUG after LIB$PAUSE** takes the same path as after Ctrl/Y (the
  pause is a tail call of the Ctrl/Y AST's routine), but no test makes
  it.
- **DEBUG at the Ctrl/Y level of a procedure** brings the image under
  the debugger too, which then reads its commands from SYS$INPUT, the
  procedure, as RUN/DEBUG in a procedure does. Untested.
- **The two kinds of DBG> recall differ in what they keep.** The
  single-user console's DBG> recalls the debugger's own history (cmd/govax's
  "debug" mode, `debug_history.txt` or `GOVAX$HISTORY_DEBUG.DAT`), kept
  between sessions and between runs of govax, as its `$` and ASM> keep
  theirs. A session's or a subprocess's debugger starts each session with
  none (`debugRecall`). (Checked 2026-12-06 at a pseudo-terminal, after an
  entry here wrongly said the console's was shared with `$`.)
- **A label in EXAMINE's output.** EXAMINE/BYTE of a MACRO routine's
  label (HERE, in START) names it from the data psect before it
  (`PROTECT\NAME+24B`), in the machine debugger as in a process's, where
  the break message names it `PROTECT\START\HERE`. Not this phase's;
  found writing subtask 5's test.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-06** — Subtask 1, the survey. Read the debugger (its state,
  dispatch, run control, and machine commands), `debug.dcl`,
  `machine/export.go` and the machine's stepping and memory access, and
  the CLI processes' hand-off (`subcli.go`, `runsystem.go`). Classed
  every command and qualifier; wrote Decisions 1–12 and rewrote the
  subtasks from them (seven became nine: the monitor is a step of its
  own, before any process uses it, and DEBUG after Ctrl/Y is new). Where
  this doc now differs from Phase 141's entry: requirement 3's "the
  process's own trace and breakpoint faults" became boundary checks
  (Decision 4), and Decision 12's "GO and CALL of bare addresses" is read
  as code without an image, leaving GO address and CALL routine to the
  process debugger as on VMS (Decision 10). Both are among the
  questions for the author's review.
- **2026-12-06** — The author's review: every proposed answer agreed,
  and DEBUG after Ctrl/Y (subtask 7) kept in this phase. Subtask 1 is
  done.
- **2026-12-06** — On the way, at the author's request from real-world
  use (not part of this phase's subtasks): logins and the multiuser
  console's account.
  1. A remote login to an account with no password was already refused
     (`corevms.CheckRemoteLogin`, `TestCheckRemoteLogin`'s NOPASS); no
     change.
  2. No password is asked at the console, single-user or multiuser:
     whoever starts govax may be any account (`checkLogin` keeps only
     LOGINOUT's account checks; `checkPassword` and `GOVAX_PASSWORD` are
     gone). This reverses Phase 95's Decision 6, "The password".
  3. A multiuser system's listener warns `%GOVAX-W-NOREMOTE, no remote
     logins are permitted until remote accounts have passwords` when no
     account could pass the remote check (`RemoteLoginPossible`). Only
     when it listens: `--multiuser 0` has no remote logins to warn of.
  4. `--multiuser` (not `--headless`, which has no console account)
     refuses a `--user` account authorized neither SYSPRV nor SETPRV
     (`checkConsoleAccount`), since it couldn't shut the system down.
  5. LOGOUT and LOGOUT/SHUTDOWN at a multiuser console need SYSPRV
     current (`ruleShutdown`, `CommandPrivilege("SHUTDOWN")`), else
     `%VAX-E-SHUTPRIV`, no question asked and the session kept. Read as
     the multiuser console's alone: single-user LOGOUT needs no
     privilege, so that any account can end its own govax; the end of
     the console's input and SIGTERM/SIGHUP shut down as before.
  `TestRemoteLoginPossible`, `TestCheckConsoleAccount`, `TestRun_password`
  (now: no password asked), `TestConsoleLogoutShutdown` (refused, then
  SET PROCESS/PRIVILEGES=SYSPRV), and the listener and headless
  end-to-end tests (the warning) hold it; checked by hand with a built
  govax as well. USERS-GUIDE.md, HELP LOGOUT, AUTHORIZE, and STARTUP,
  UAFHELP, VAX-VMS-INTERNALS.md, DEVIATIONS.md, and PLAN.md say so.
- **2026-12-06** — Subtask 2, a session and its target. The session is
  the `Debugger` type as it was (its state and commands; renaming it
  would touch every method and buy nothing), now with a `Target`
  (`target.go`): `Process()` (nil for the machine, whose process is
  process 1, whichever Environment that is after a VMINIT) and
  `System()`. `New` is `NewSession` on `MachineTarget()`, so single-user
  govax is unchanged.
  - **Each session binds a copy of the grammar** (`dcl.Grammar.
    WithOwnHandlers`), since `Bind` closures capture the session: two
    sessions on one grammar would otherwise replace each other's
    handlers. cmd/govax's check of a system volume's debug.dcl reads the
    session's copy (`Grammar.Bound` is new, for the class test).
  - **The classes** are two tables in `classes.go`: `machineCommands`
    (a syntax the machine has whole, or the qualifiers that make a
    program's command the machine's: SET and CANCEL BREAK/FAULT, SHOW
    SYMBOL/ALL and /SYSTEM, EXAMINE/PTE) and `programCommands`; bare
    SHOW of a register is the program's for R0 through PC
    (`programRegisters`) and the machine's for a privileged register.
    `TestCommandsClassed` holds every bound command to one class, so a
    command added later must be classed.
  - **The refusal** is made in `Dispatcher.Dispatch` after the parse, for
    a target that isn't the system: `%DEBUG-E-SYNTAX` naming the word as
    typed (the verb, the keyword after SET/SHOW/CANCEL, or the
    qualifier), then the new `%DEBUG-I-SYSDEBUG, 'SHOW TB' is a SYSDEBUG
    command`, which names the verb and keyword (and qualifier) as typed.
  - **The hooks** are `machine.DebugHooks` (the six of them, one struct),
    kept by process (`Machine.SetDebugHooks`; process 1's under nil). A
    condition goes to the hooks of the process it happened in
    (`routeConditions`, set on process 1's Environment at its creation
    and on another's when a session takes it). An expression's names are
    those of the session running a command (`FocusDebugger`, set by
    `Debugger.Dispatch`), so the machine debugger's names stay its own
    after SET PROCESS.
  `TestMachineCommandRefused` (a session on a stand-in target without
  the machine's commands), `TestMachineDebuggerHasMachineCommands`,
  `TestSessionsHaveTheirOwnBindings`, `TestCommandsClassed`, and
  `TestWithOwnHandlers` hold it; the oracle and every debugger, console,
  and cmd/govax test pass unchanged.
- **2026-12-06** — Subtask 3, the run control behind the target, with
  Decision 5 revised (see "Decision 5, revised"): the run control isn't
  rewritten as a state machine, but runs, unchanged, as a coroutine of
  the process it debugs, the target supplying what it asks of the
  machine. `Target` gained `TakeCPU` (was `ReturnToProcessOne` in
  `start`), `BeginRun` (the engine's `BeginRun`/`EndRun` in `goRun`,
  `callRun`, `stepRun`), `FreezeForStep` (`stepRun`'s
  `FreezeScheduling`), `BeginStep` and `StepMachine` (`runLoop`'s and
  `stepOne`'s), `Mine` (`RunningProcessOne`), and `CallEntry`
  (`callRun`'s). `MachineTarget` takes the machine now. The image's
  life cycle (`ImageActive`, `ReportStop`, the exit status, rundown)
  stays the machine's in this subtask; subtask 4 moves to the target
  what a process needs of it. The oracle (45 sessions) and every
  debugger, console, dclshell, multitest, and cmd/govax test pass
  unchanged.
- **2026-12-06** — Subtask 4, the process target. RUN/DEBUG, and RUN of
  an image linked /DEBUG, in a process with a command interpreter (a
  subprocess, a session, a batch job) run the image under a session of
  the process's own, which `machine.NewProcessDebugger` makes the first
  time (`dclshell`'s `debugSession`). The VAX-E-NOTMULTI refusal of
  RUN/DEBUG and the NOTSUBPROC refusal of DEBUG are gone; DEBUG at a
  process's DCL prompt does nothing, as DEBUG/RESUME with no image
  interrupted does (Decision 11; subtask 7 gives it an image).
  - **The coroutine** (Decision 5, revised). The session runs on the
    interpreter's goroutine, inside the RUN command. To run the image's
    next instruction it hands the CPU back (`yieldDebugStep`); the
    engine runs it when the scheduler gives the process the CPU, the
    other processes running meanwhile, and hands the CPU back to the
    interpreter once the process is at an instruction boundary in user
    mode (`ProcessStepper.AfterInstruction`, called by
    `Machine.StepMachine`; Decision 4's boundary). Waiting for a DBG>
    line, the interpreter hands the CPU back to wait, as at its own
    prompt, the process held with the image stopped where it was
    (`Environment.WaitAt`); `ProcessStepper.BeforeInstruction`, called
    by `Machine.BeginStep` for a debugged process, gives the interpreter
    its turn again when the process next runs.
  - **The target** (`debugger/process_target.go`) takes from the
    interpreter (`machine.ProcessDebugHost`) what the machine target
    takes from the machine: the image's start (the first GO hands the
    CPU back with the image's call, as RUN does), its steps, whether it
    is active, its status, its end (an image still running is unwound
    to its outermost frame, `Engine.EndImage`, and run down as any
    image a command ran), and RUN's status. `Target` gained
    `ReportStop`, `ImageActive`, `ImageStatus`, `EndImage`,
    `CommandStatus`, and `ExitRoutine` for this; the machine target's
    do what the code did. CALL with the image stopped saves the
    process's registers and puts them back when the routine returns.
  - **The program the session sees** is its process's: symbols, lines,
    and images come from the image state of the process whose session
    is running a command (`Machine.debugImages`, set with
    `FocusDebugger`).
  - **DBG>** is read as an image reads SYS$INPUT (a procedure's data
    lines, a batch job's file) or else at the process's terminal after
    the prompt; the end of the input is EXIT. Ctrl/C or Ctrl/Y typed
    during a run stops it at the next user-mode boundary, at DBG>.
  - **Held with nothing else to run.** In the system loop, a held
    process whose wait leaves no process computable is chosen again by
    the scheduler when its line comes (the scheduler idles inline, then
    picks it), so `holdDebugged` checks the process again rather than
    reporting it held alone; only with no scheduler, or scheduling
    frozen (`Engine.Scheduling`), is it an error. `TestSystemMode`'s run
    of `TestMultiuserDebugSessions` found it, BOB having logged out.
  - **The documents** that said DEBUG and RUN/DEBUG are refused in a
    session or a subprocess (USERS-GUIDE.md, HELP SPAWN,
    VAX-VMS-INTERNALS.md, DEVIATIONS.md's Phase 145 entry) now say what
    they do; subtask 9 writes the full text.
  `TestSubprocessRunDebug`, `TestSubprocessCall` (a CALL at a break, the
  image's registers put back), `TestMultiuserDebugImage`,
  `TestMultiuserDebugSessions` (ALICE at a breakpoint while BOB's run of
  the same program ends; Ctrl/C of a GO), and `TestBatchJobDebug` hold
  it; `TestSpawnDCL` and `TestMultiuserRefusals` changed with the
  refusals lifted. The oracle and every debugger, console, dclshell,
  multitest, corevms, cpu, and cmd/govax test pass.
- **2026-12-06** — Subtask 5, memory access with the process's
  protection (Decision 7).
  - **Reads** of a process's debugger are made in user mode
    (`Machine.withDebugMode`, used by `loadSized`, so by EXAMINE, the
    evaluator, and `ReadBytes`): a page the program can't read is
    `%DEBUG-E-NOACCESSR`, as it was for a page that isn't there. The
    system service vectors at 80000000, which are user-readable on VMS
    too, are read. The machine debugger's stay kernel mode.
  - **Writes** (`WriteBytes`, `Deposit`) are made in user mode too. A
    page the program can read but not write is patched, as the machine
    debugger patches it, when it is the process's own (its image's code,
    a shareable image, which govax maps privately); a page of system
    space or of a global section (`Environment.GlobalSectionPage`) is
    `%DEBUG-E-NOACCESSW, no write access to address !XL`, new, as is a
    page the program can't read. Its text follows NOACCESSR's
    (unconfirmed).
  - **The PSL.** DEPOSIT PSL changes only the PSW, as VMS 7.1's did, so
    the fields REI checks (the modes, IPL, IS) are SET PSL's, which is
    SYSDEBUG's. A process's debugger refuses a PSW with a must-be-zero
    bit (8 to 15) set: `%DEBUG-E-IVALOUTBNDS, value assigned is out of
    bounds at or near '100'`, govax's choice of message (unconfirmed).
  - **The focus is each process's own.** Subtask 4 left a fault: a
    process session's command sets the machine's focus (whose names,
    images, and now access mode) and puts it back at its end, but the
    command spans many turns of the interpreter, between which other
    processes run, another's session among them. Each interpreter now
    keeps its own `machine.DebugContext`, swapped in for each turn
    (`subprocessCLI.run`) and out after it, so the machine's focus
    between turns is the machine debugger's, as before the phase.
  `TestProcessMemoryProtection` holds it: process 1's hardware PCB
  (kernel-only) can't be read or written; 80000000 is read but not
  written; a global section mapped writable at one address and read-only
  at another is written through the first, the change seen through the
  second, and not written through the second; the image's code is
  patched; DEPOSIT PSL = 100 is refused. Every suite passes.
- **2026-12-06** — Subtask 6, SYSDEBUG (Decisions 8 and 9).
  - **The verb** is console.dcl's `SYSDEBUG`. `SysDebugAllowed` refuses
    it with `%VAX-E-NOTSUBPROC` in a single-user subprocess,
    `%VAX-E-NOTOPER` in a multiuser session other than the console's,
    and `%SYSTEM-F-NOPRIV` without CMKRNL (the new `SYSDEBUG` command
    rule, `ruleSysDebug`). In single-user process 1 it opens the machine
    debugger, as DEBUG does.
  - **At a multiuser console**, the console session's DCL asks the
    system loop for it (`CLISysDebug`) and waits (`yieldOffload`, until
    the session is done). The loop sees the request after the
    instruction that made it, or at once when idle; it ends its run,
    takes the CPU back for process 1 (`ReclaimCPU`), and runs the
    session (`runSysDebug`, then the console's `runSystemDebugger`);
    then it parks process 1 again and goes on, and the console's
    SYSDEBUG completes.
  - **The session's I/O** is the console session's terminal: its output
    through the terminal's driver (`UseOutput`), and each DBG> line read
    by `Environment.ReadLineFrozen`, which arms the read at the driver
    itself and waits in the host for the line, the driver editing and
    echoing it on the line's goroutine, no process scheduled
    meanwhile. The loop's idle hook is asked while it waits, as when
    the machine idles, so a test harness types there; multitest counts
    a frozen read as idle (`System.FrozenRead`). A Ctrl/C typed at DBG>
    is dropped.
  - **Frozen**: no process runs at DBG>; another user's line typed
    meanwhile is edited and echoed but runs only after EXIT. The idle
    limit doesn't count the time (`System.RestartIdleClocks`).
  - **The session's runs** make the loop's polls every 10,000
    instructions (`Machine.RunPoll`, called from the machine target's
    `StepMachine`), and Ctrl/C or Ctrl/Y at the console stops them
    (`sessionAttention`, `sysDebugging`).
  - Decision 9 needed nothing new: ASM stays refused in every session
    (NOTMULTI) and is SYSDEBUG's at DBG>.
  HELP SYSDEBUG is new, and USERS-GUIDE.md's operator's commands name
  it (subtask 9 writes the rest). `TestSysDebug` (NOPRIV, then the
  session: system space read, machine commands, SHOW PROCESS, EXIT;
  BOB's NOTOPER, and his line held until EXIT) and
  `TestSingleUserSysDebug` hold it; `TestSSHUnprivileged` now probes
  SYSDEBUG (NOTOPER) and RUN/DEBUG of the CMKRNL program (its own
  debugger, the program still refused). Every suite passes.
- **2026-12-06** — The author's hands-on check of subtasks 4 and 6, at
  an SSH session and the multiuser console. Verified: SYSDEBUG stops
  every other process's activity while at DBG>, and is refused without
  CMKRNL. Two faults, both fixed:
  - **Recall at a session's DBG> recalled DCL's commands.** The
    session's terminal reads went through the CLI's `readTerminal`,
    which gives the read DCL's recall buffer. A session now keeps its
    own (`subprocessCLI.debugRecall`, made empty as each session starts,
    as VMS's debugger, mapped for each image, starts with none;
    unconfirmed), and while `inDebugSession` is set every terminal read
    of the CLI's (its DBG> lines, HELP's responses) recalls it.
    `readDebugLine` adds each non-blank line typed.
  - **HELP in SYSDEBUG ended at its first prompt.** The debugger read
    HELP's responses through the console's DCL (`ReadHelpResponse`),
    which can't read a driven terminal with the machine frozen: the read
    failed at once, HELP ended, and the line typed for "Subtopic?" went
    to DBG>. While SYSDEBUG runs, the console's `ReadDebuggerReply` now
    reads at the operator's terminal as the DBG> lines are
    (`ReadLineFrozen`, which takes a recall list now). SYSDEBUG's DBG>
    lines recall the session's own lines (`Console.sysDebugRecall`);
    before, only the terminal's last line.
  `TestDebugRecall` and `TestSysDebugHelpAndRecall` hold them. Every
  suite passes; once, under the full suite's load,
  `TestShowSystemSessions`'s null-process time check failed, which
  passes alone with and without these changes (a timing flake, not
  investigated). The checklist's other items (EXAMINE of system space
  in a session, Ctrl/C during a session's GO, SYSDEBUG's GO, CALL, and
  Ctrl/C) weren't reported on.
- **2026-12-06** — Subtask 7, DEBUG after Ctrl/Y (Decision 11).
  - **Ctrl/Y at command level 0.** Until now a session's or
    subprocess's Ctrl/Y outside a procedure ended the image
    (SS$_CONTROLY), govax's choice, so there was never an interrupted
    image for DEBUG to take. It now does what VMS's DCL does: the Ctrl/Y
    AST's turn reads the Ctrl/Y level at command level 0, the image
    paused beneath the AST, by the rules LIB$PAUSE's level already had
    (`readControlYLevel(nil, true)` from `imageInterrupted`). DCL's own
    commands run with the image paused; CONTINUE resumes it; EXIT and
    STOP end it (SS$_CONTROLY); a command that runs an image ends it
    first, then runs; LOGOUT ends it with the session. Single-user
    process 1's keys at the console keep govax's meanings.
  - **DEBUG there** (`CLIDebug`) is DCL's own, not a command that runs
    an image (`leaveControlY`'s exception for a process's DEBUG). It
    marks the image for the debugger (`debugResume`) and ends the level
    as CONTINUE does. When the AST returns, `armResumedImage` makes the
    process debugged, its state `debugResumed`; `BeforeInstruction`
    waits until the process is back in the image (`backInImage`: user
    mode, no user-mode AST active, the PC below system space, where the
    CLI's stub is), then gives the session its turn. That turn resumes
    the RUN command that ran the image, which opens the session there
    (`debugCLIImage` with the new `machine.ActivateResume`): the banner,
    `%DEBUG-I-INITIAL` with the module the PC is in, if the image has
    debug symbols for it, and the DBG> prompt, nothing run. The
    registers are the image's own, put back from beneath the AST as it
    returned. GO, STEP, and breakpoints work as in any session; EXIT
    ends the image, RUN's status `%X10028009`.
  - **Docs.** USERS-GUIDE.md's control keys and multiuser DEBUG
    paragraphs, HELP KEYS, and HELP CONTINUE describe the Ctrl/Y level
    at the prompt and DEBUG there.
  `TestDebugAfterControlY` (Ctrl/Y, a WRITE with the image paused,
  CONTINUE; Ctrl/Y, DEBUG, SHOW CALLS, a breakpoint, R3 the image's
  count, EXIT) and `TestSessionControlYLevel` (a RUN at the Ctrl/Y level
  ends the paused image first; STOP) hold it;
  `TestSubprocessControlY_levelZero` now expects the Ctrl/Y level's
  prompt. Every suite passes but `TestShowSystemSessions`'s null-process
  check, under the full suite's load (2,865,726 units across a WAIT of
  0.3 seconds, the test wanting 3,000,000), the timing flake seen
  earlier today.
- **2026-12-06** — The author's hands-on check of subtask 7, in a
  multiuser session over SSH: RUN/NODEBUG of a counting loop, Ctrl/Y,
  SHOW TIME with the image paused, CONTINUE; Ctrl/Y, DEBUG
  (`%DEBUG-I-INITIAL`, module `.MAIN.`), EXAMINE R0, SHOW CALLS, GO;
  Ctrl/Y during GO (`%VAX-I-ATTENTION` in the session's process), and
  EXIT back to `$`. All as expected: verified.
- **2026-12-06** — Single-user Ctrl/Y as VMS's (the author's call: "I'd
  like single-user mode to act like VMS with respect to control-Y, and
  not bail out of govax"). Until now a Ctrl/Y at process 1's command
  level 0 ended govax, a choice logged in DEVIATIONS.md since
  2026-10-06; no external user depends on it.
  - **The keys** (`cmd/govax/attention.go`). At a prompt, Ctrl/Y cancels
    the line, as Ctrl/C does (readline gets a Ctrl/C). While a program
    runs, it is the engine's attention key and nothing more; a second
    Ctrl/Y while the first is still pending (govax stuck in its own code)
    exits at once, the one way out left for a hang. `abortRequested` is
    now only a signal's. The command loop forgets a key left from the
    last command (`forgetKeys`, `Engine.ForgetAttention`).
  - **Process 1's Ctrl/Y level at level 0** (`interruptsProcessOne`,
    `interruptProcessOne`). Process 1's DCL runs on the engine's
    goroutine, so the level is read inline from `HandleAttention`, the
    image paused where the key stopped it, by `readControlY`'s rules
    (the body `readControlYLevel` had). DCL's own commands run;
    CONTINUE returns and the run goes on. DEBUG, EXIT, STOP, or a
    command that runs an image stop the run (`cpu.ErrAttention`,
    reported quietly), noting what follows in `Shell.interruptEnd`; once
    the line that ran the image is over, `FinishInterrupt` acts: DEBUG
    starts the debugger on the paused image (`ActivateResume`), or, from
    a GO or STEP of the debugger's, is simply back at DBG>; the others
    end any debugger session, run the image down, and set `$STATUS` to
    SS$_CONTROLY. The console calls `FinishInterrupt` after a DBG> line
    too.
  - **Unconfirmed:** after a Ctrl/Y during the debugger's GO, DEBUG at
    the level returns to DBG> with the image where the key stopped it,
    and EXIT ends the session and the image; VMS would have the debugger
    take the Ctrl/Y itself (its own DBG> prompt). govax's choice.
  - **Docs.** USERS-GUIDE.md (control keys, leaving govax,
    `vax.console.exit`), HELP KEYS, VAX-VMS-INTERNALS.md's 7.13, and the
    four DEVIATIONS.md bullets that said Ctrl/Y ends govax, or ends a
    subprocess's image, marked resolved in place.
  `TestControlY_levelZero` (STOP, CONTINUE, a RUN at the level, DEBUG
  and then Ctrl/Y during GO with DEBUG and EXIT) and the cmd/govax key
  tests hold it; a pty run of single-user govax checked the same by
  hand.
- **2026-12-06** — The author's hands-on check of single-user Ctrl/Y, at
  the console: CONTINUE, DEBUG and DEBUG again after a Ctrl/Y during GO,
  EXIT with `$STATUS` `%X00000611`, and a typed line cancelled at the
  prompt. All as expected: verified.
- **2026-12-06** — DEBUG and SYSDEBUG told apart (the author's request:
  SYSDEBUG's prompt SYSDBG>, and HELP in DEBUG only the commands DEBUG
  has, from two modules of the one DBG$HELP.HLB; then, "Keeping DEBUG
  relatively 'pure' even in single-user mode is fine ... even
  single-user mode should use SYSDEBUG"; and DEBUG/SYSTEM as SYSDEBUG's
  synonym).
  - **Which session is which.** `machine.Activation.SysDebug`, set by
    SYSDEBUG's ActivateAttach (`startMachineDebugger(true)`), makes the
    session SYSDEBUG's (`Debugger.sysDebug`); End clears it, and DEBUG,
    RUN/DEBUG, DEBUG after Ctrl/Y, or a run's stop opens the VMS
    debugger's. The machine's commands are refused unless the session is
    SYSDEBUG's (Decision 2 revised): single-user DEBUG, though still on
    the machine target, refuses SHOW TB as a process's debugger does.
  - **The prompt.** `Debugger.Prompt` (`Machine.DebuggerPrompt` for the
    front ends): SYSDBG> for SYSDEBUG's session, DBG> otherwise; at the
    single-user terminal (cmd/govax) and the multiuser console's
    SYSDEBUG loop alike. DBG> and SYSDBG> share one recall history.
  - **The help.** DBG$HELP.HLB has two modules. SYSDEBUG's help,
    `files/dbghelp/sysdebug.hlp`, is the old DEBUG module, every command,
    written by hand; DEBUG's, `debug.hlp`, is generated from it by
    `go generate` (`bootdata.DebugHelpFromSysDebug`): the module renamed,
    and `bootdata.SysDebugTopics`' topics and qualifier paragraphs taken
    out. `TestHelpModules` holds that list to the debugger's own
    `machineCommands`, both ways, and every other verb to a topic in
    DEBUG; `TestDebugHelpFile` holds the committed debug.hlp to the
    generator. HELP reads SYSDEBUG's module in SYSDEBUG's session and
    DEBUG's otherwise, so its prompts name the module ("SYSDEBUG SET
    Subtopic?"). Shared text that named a machine command now says it
    is SYSDEBUG's. At `Topic?` both modules are listed, as any
    library's level-1 keys are.
  - **DEBUG/SYSTEM** (console.dcl's DEBUG, a /SYSTEM qualifier) is
    re-parsed as SYSDEBUG by DCL right after the parse, so it has
    SYSDEBUG's rules (CMKRNL, the operator's, not in a single-user
    subprocess) and session; the console's DEBUG binding checks /SYSTEM
    too.
  - **Tests.** The debugger's tests that give the machine's commands
    now use SYSDEBUG (`consoletest.SysDebugMode`, or `UseSysDebug` from
    the package's export_test.go where a test dispatches to the debugger
    directly); `TestMachineDebuggerHasMachineCommands` checks SYSDEBUG,
    DEBUG/SYSTEM, and DEBUG's refusals and prompts; the multiuser
    SYSDEBUG tests expect SYSDBG> and "SYSDEBUG GO Subtopic?".
  - **Docs.** HELP DEBUG (DEBUG/SYSTEM) and HELP SYSDEBUG,
    USERS-GUIDE.md's chapter 12 (the two forms, the machine commands
    SYSDEBUG's, the assembler's example at SYSDBG>, run on govax) and the
    operator's table, VAX-VMS-INTERNALS.md's prompt list.
  - **A flake.** `internal/sshline` once hit the test timeout in the
    full suite and once alone, the goroutine dump in a host-program
    relay test waiting on its child (`RunHostProgram`); 19 runs since,
    alone and four at once, all passed. Not related to the debugger;
    not investigated further.
- **2026-12-06** — The author's hands-on check of DEBUG and SYSDEBUG told
  apart, in single-user and multiuser govax: DEBUG's refusals and its
  HELP, SYSDEBUG's and DEBUG/SYSTEM's SYSDBG> prompt, machine commands,
  and full HELP, and DEBUG/SYSTEM refused outside the console session.
  All as expected: verified.
- **2026-12-06** — Subtask 8, the multiuser tests.
  - **The oracle in a process debugger.** `TestProcessDebuggerSessionOracle`
    (internal/debugger's process_oracle_test.go) replays every session
    of `TestDebuggerSessionOracle` in a multiuser session's own debugger:
    SYSTEM logged in on a driven line (so the probes' host images and
    sources can be read), RUN/DEBUG of the image, the script typed at
    the session's terminal, and the transcript cut at each `DBG> `
    echo into each command's output, compared with the same alignment
    and normalizing (`diffSession`, split out of `replaySession`). The
    terminal is SET TERMINAL/WIDTH=511, since VMS's logs are files with
    lines unbroken, and paging is on, as on VMS. The differences are
    the console oracle's, with one more: errors.dlg's #7, govax's
    CONSOLECOMMAND hint after a DCL verb at DBG>, which the console
    oracle's harness, with no DCL grammar, never gives. The harness's
    stack pattern takes 7FDxxxxx too, a session process's stack.
    Eight shards, each a child process.
  - **Two bugs it found.**
    - *A session's debugger output lost under load.* When the
      terminal couldn't take a line at once, the CLI's `flush` left it
      queued with the process marked waiting, and the debugger's read
      loop (`readTerminal`) ignored that and read on, never going back
      to the CLI's shim, which is where the wait is taken. The wait
      never ended, so every later line queued behind it and the session
      showed only its prompts and echoes. `readTerminal` now waits out
      a pending write (handing the CPU back, as its read does) before
      it reads. Seen only with several test binaries at once; with the
      fix, 12 such runs were clean.
    - *R0 at a session image's start.* The main program started with
      whatever the code that called the driver left in R0: 0 in process
      1, %X00000040 from a session's CLI; VMS's log (call.dlg) has 0.
      The image driver now clears R0 before it calls the main program
      (`clearR0`, internal/machine's run.go), in every process.
  - **Side by side.** `TestDebuggersSideBySide` (internal/multitest): in
    a multiuser system, ALICE and BOB each debug an image, each stopped
    at a breakpoint while the other stops and goes on; ALICE's is in a
    shareable image, SHR's BUMP (UNIVERSAL=, SET IMAGE SHR), which
    CAROL's undebugged run of the same main image goes through to its
    end, with her other commands, while ALICE waits there. ALICE's
    EXAMINE of the operator's hardware PCB is NOACCESSR, and the
    operator's SYSDEBUG EXAMINE of it reads it. The other Tests items
    were held by earlier subtasks' tests (`TestSysDebug`,
    `TestProcessMemoryProtection`, `TestMachineDebuggerHasMachineCommands`,
    `TestMultiuserDebugSessions`).
  Every suite passes.

- **2026-12-06 — subtask 9, the documents.**
  - **VAX-VMS-INTERNALS.md** has a new section 7.20, "The debugger in a
    process": the two targets, the two kinds of session (what SYSDEBUG's
    alone has, and DBG$HELP's two modules), the process debugger as a
    coroutine of its process, eventpoints as checks rather than BPTs,
    memory with the process's protection and DEPOSIT's rules, how a
    session's output reaches its terminal, multiuser SYSDEBUG freezing
    the machine, and DEBUG after Ctrl/Y (pointing to 7.13). The old 7.20
    is 7.21, and the package table's `debugger` row names both kinds.
  - **USERS-GUIDE.md**: a new "Debugging in a multiuser system" in
    chapter 12, its examples taken from `TestDebuggersSideBySide`'s
    transcript (a breakpoint in a shareable image, NOACCESSR for system
    space, and the operator's SYSDEBUG reading the same address); the
    multiuser chapter's DEBUG paragraph links to it; "three ways" to
    start the debugger is four; the console command table names
    DEBUG/SYSTEM; the system volume's table names SYSDEBUG.HLP. Most of
    chapter 12's DEBUG and SYSDEBUG text was written when the two were
    told apart, above.
  - **HELP**: DCL's DEBUG and SYSDEBUG were rewritten then too; the
    System_Volume topic and BUILDHELP.COM's header now name both of the
    debugger's help files, BUILDHELP.COM saying that a topic both have
    is changed in both.
  - internal/debugger's target.go comment no longer says only the
    machine target has the machine's commands.
  Every suite passes.
