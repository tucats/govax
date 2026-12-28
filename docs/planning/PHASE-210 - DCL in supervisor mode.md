# Phase 210 — DCL in supervisor mode

**Status:** proposed 2026-12-28, on the branch `phase-210-plan`, and
reviewed by the author the same day ("The review"). The author accepted
the recommendation and every proposed decision but one: the supervisor
stack moves to P1, where VMS has it (Decision 12). The survey (subtask
1) is done. The phase runs from subtask to subtask.

## Goal

A process's command interpreter is out of reach of the image that it
runs, by the same means that VMS uses: access modes and separate
stacks.

- DCL runs in supervisor mode, on the supervisor stack.
- An image runs in user mode, on a user stack that is created when the
  image is activated and deleted when it is run down.
- An image ends when `$EXIT` reaches the termination handler that DCL
  declared in supervisor mode. Nothing that ends an image reads the
  image's stack.
- DCL interrupts an image with a supervisor-mode AST.
- An image enters DCL only through the door that DCL opened for it.

Phase 209 defended the command interpreter against each kind of damage
as its random test found it. This phase removes the cause, which is
that the interpreter shares a mode and a stack with the image.

## Non-goals

- **System services stay Go inside one instruction, in the mode of the
  caller.** VMS enters a service with CHMK or CHME and runs it on the
  kernel or executive stack. In govax a service keeps its state in Go,
  where no program can reach it, so a change of mode would protect
  nothing. The cost would be every service called twice, as `$CMKRNL`
  is now.
- **RMS stays Go.** The same reasoning applies to executive mode.
- **Kernel mode.** A process with `CMKRNL` can still stop govax
  (SECURITY.md, S1-15).
- **The Go code of DCL.** A fault in a command that DCL carries out in
  Go is still a Go error. The barrier of Phase 209 (Decision 4) stays
  for those.
- **Protecting a program from itself.** The user stack is still the
  program's to ruin.
- **DCL as a VAX image.** DCL stays Go behind a stub.

## Recommendation

The author asked whether this is worth doing, for short-term stability,
for simpler code, and for the work that follows. In short: yes, in the
form of options B and then C below, and with open eyes about the first
few days.

### The three options

| | What is done | Cost |
| --- | --- | --- |
| A | Nothing but the one-line guard for today's finding (F1 below). The repairs of Phase 209 stay. | An hour. |
| B | The core: the stub in supervisor mode on the supervisor stack, the image in user mode on a stack of its own, `$EXIT` searching inward to DCL's termination handler, a true supervisor-mode Ctrl/Y AST, the repairs removed. Subtasks 2 to 8. | About the size of Phase 209. |
| C | B, then the parts that add fidelity more than protection: process 1 of single-user govax on the same footing, a probe round on VMS 7.1, the survey in SECURITY.md. Subtasks 9 to 11. | About half of B again. |

### Short-term stability

In the short term this phase costs stability before it adds any. The
known faults are closed today: 4,800 random programs ran clean at the
end of Phase 209. The phase rewrites how an image starts, how it ends,
and how Ctrl/Y reaches it. Those are the paths in which Phase 208 found
most of its races. A regression there is likely during the work.

Three things limit the risk.

- The safety net is unusually strong. `TestProcessAbuseRandom209`,
  `TestImageDamage209`, the oracles that end images in every way
  (`cond209`, `exit175`, `run174`, `mnt191`'s stopped jobs), and the
  EDT and debugger sessions all cross these paths.
- The branch is the switch. Nothing merges until the whole suite and
  the random test at several seeds pass. No configuration key selects
  the old behavior, so there is one path to maintain.
- Most of the machinery exists and is tested ("What already follows
  the VMS access modes" below). The phase connects parts more than it
  builds them.

### Code simplification against complexity

The line count stays about even. What changes is the kind of code.

Removed, because nothing needs them any more:

- `restoreUserStack`, the repair of the stack's pages at rundown.
- `saveCLIFrames` and `restoreCLIFrames`, the copy of the CLI's frames.
- The restore of SP, FP, AP, and the PSL's flags in `endCLIImage`.
- `astRequest.cli`, `cliActive`, `cliFrame`, and `rank`: a user-mode
  AST that follows a supervisor-mode AST's rules (15 lines of state and
  tests in `ast.go`, and a page of commentary).
- `imageP1Top`'s case for the CLI's frames.
- `cpu.ImageEnder`, `EndImageWithoutFrame`, and the frame walk of
  `exitImage`, for every process but those that the console's START
  and CALL run.
- LIB$PAUSE's tail call of the Ctrl/Y routine.

The names of these repairs (`restoreUserStack`, `saveCLIFrames`,
`restoreCLIFrames`, `imageP1Top`, `ImageEnder`, `EndImageWithoutFrame`,
`cliActive`, `cliFrame`) appear in 45 places outside the tests, and
most of those go. Each one is a repair with a paragraph that explains
which damage it undoes.

Added:

- An image's start as a change of mode (about what `enterASTMode`
  does, in the other direction).
- `$EXIT`'s search inward (which closes a DEVIATIONS.md entry open
  since Phase 26).
- Three more entries in the stub.
- A check in the shim that it was entered in supervisor mode.

The new code states a rule ("supervisor mode owns this") that the CPU
and memory system enforce, and that they already implement and test.
The old code lists the kinds of damage that someone thought of. A list
of that kind is never known to be complete. The survey for this
proposal found one more entry for it in ten minutes (F1). That is the
strongest argument for the phase: Phase 209 closed instances, and this
closes the class.

The complexity that the phase adds is real but small and local: one
more mode to keep in mind when reading the CLI's code, and the rule
that Go code which runs for the CLI in supervisor mode never touches
memory at an address that a program supplied (Decision 9).

### Future-proofing

This is where the phase pays most.

- **Every later feature that touches an image's end** stops asking
  what happens when the stack is gone. That question cost Phase 209
  four of its six subtask-5 fixes.
- **Origin marks** (PLAN.md's candidate) close the host "while a marked
  image or procedure runs" and need an exact answer to "when has the
  image ended". `$EXIT` reaching DCL's handler is that answer.
- **Installed images with privileges** (`WHAT.EXE` today, more later).
  VMS resets a privileged image's privileges when Ctrl/Y interrupts it
  (the Internals book's 23.3.5.1). That rule only means something when
  DCL's context is not the image's.
- **Security auditing and VMS's virtual terminals** (candidates) both
  hang state on the session that must outlive any image.
- **Fidelity that programs can see**: a new stack of zeros for each
  image (which removes the run-to-run variation behind Phase 209's
  report), supervisor-mode exit handlers, `JPI$_ASTACT` at the Ctrl/Y
  prompt, and CHMS from an image.

What the phase does not future-proof: DCL is still Go, so the
supervisor stack holds a frame or two and the "supervisor-mode code" is
a stub of some forty bytes. The phase gives each thing an owner. It
does not make govax's Go safer, and the barrier stays.

### The recommendation itself

Do B, then decide C's parts one at a time at B's end. Within C, process
1 of single-user govax (Question 1) is the one that I would do without
much hesitation, since the author's rule from Phase 152 is that
single-user govax differs from multiuser only where multiuser requires
it. Fix F1 now, on its own, whatever is decided about the rest
(Question 6).

The author accepted this on 2026-12-28, with two changes: the
supervisor stack moves to P1, and F1 is fixed inside the phase ("The
review").

## Why: what Phase 209 had to defend

| Phase 209's repair | The damage | What removes the need |
| --- | --- | --- |
| Image exit without its frame (Decisions 1, 2) | The frame that the image was called on is on the image's stack. | `$EXIT` ends the image by a change of mode. No frame is read. |
| Rundown repairs the stack's pages (22) | An image deleted or protected pages that the CLI's frames were on. | The CLI's frames are on the supervisor stack. The user stack is deleted at rundown. |
| The CLI keeps a copy of its frames (23) | An image wrote over the top of the stack. | The same. User mode can't write the supervisor stack. |
| The CLI clears the PSL's flags (24) | The image's T bit and trap enables were in the PSL that the stub ran on. | The supervisor has a PSL of its own. An image starts with a new one. |
| The Ctrl/Y AST by a supervisor AST's rules (28) | `$SETAST 0`, or a user-mode AST that never returned, made the image deaf. | A real supervisor-mode AST. |
| (not found by Phase 209: F1 below) | An image executes the CLI's own shim. | The shim asks the PSL which mode entered it. |

## Survey (subtask 1, 2026-12-28)

### The VMS model

From *VAX/VMS Internals and Data Structures*: 23.3 (command language
interpreters), 21.2 (image exit), 21.3 (rundown), 4.2.1 and 9.2.2
(change mode), 7.5 (Ctrl/Y), and Table 26-4 (P1 space).

**Who runs where.**

| Mode | Stack (P1, per process) | What runs there |
| --- | --- | --- |
| Kernel | 3 pages, `SRKW` | System services, entered by CHMK |
| Executive | 8 pages, `SREW` | RMS, entered by CHME |
| Supervisor | 16 pages at `7FFEBE00`, `URSW`, owner supervisor (VMS 7.1: 32 pages, `7FFE9800` to `7FFED800`; the probe's P1) | DCL |
| User | 20 pages by default, below the permanent part of P1 | The image |

**How DCL starts an image** (23.3.3).

1. It runs down any image that is still there (`SYS$RUNDWN`, user
   mode).
2. It declares its supervisor-mode termination handler. A handler is
   used once, so it is declared again for each image.
3. It activates the image (`SYS$IMGACT`), which creates the user stack.
4. It goes to user mode.
5. It clears FP, which ends the chain of frames.
6. It builds a first call frame on the user stack, with the catch-all
   handler in it and in the last chance vector.
7. It calls `SYS$IMGFIX`.
8. It builds the argument list on the user stack.
9. It calls the image at its first transfer address.
10. The instruction after that call calls `SYS$EXIT` with the image's
    R0. Whether an image ends by RET or by `$EXIT` makes no difference.

Steps 5 to 10 are code of DCL's that runs in user mode.

**How an image ends** (21.2, 23.3.4). `$EXIT` looks for termination
handlers from the caller's mode inward. It calls the user-mode
handlers in user mode. It then finds DCL's handler and calls it in
supervisor mode. With no handler in any mode, it deletes the process.
DCL's handler never returns to `$EXIT`. It closes the image's files,
calls `SYS$RUNDWN` for user mode, puts the supervisor stack pointer
back to a known value, and goes to the top of its command loop. So an
image's end depends on nothing that user mode can write.

**Rundown** (21.3.1) takes an access mode and works "for this mode and
all outer modes". For user mode it deassigns channels, deletes P0 and
the image's part of P1 (the user stack and any expansion below it),
resets the working set and privileges, deallocates devices, cancels
timers and wakeups, dequeues locks, removes pending ASTs, forgets the
change-mode-to-user handler, the termination handlers, and the
exception vectors, clears the AST active bit and sets the AST enable
bit, turns off system service failure exceptions, and deletes
user-mode logical names.

**Ctrl/Y** (23.3.5). The terminal driver delivers a supervisor-mode AST
that DCL declared. DCL reads the previous mode in the PSL. Supervisor
means that DCL itself was interrupted. User means that an image was.
DCL then keeps the image's context and reads commands. CONTINUE goes
back to the image. EXIT issues `$EXIT` from user mode, so the image's
exit handlers run. STOP runs the image down without them. Any command
that needs another image runs the interrupted one down first.

**Entering DCL from an image** (4.2.1.4, 9.2.2, Figure 23-3). DCL
declares a change-mode-to-supervisor handler when it starts. A CHMS
instruction traps to it on the supervisor stack, with the code, the PC,
and the PSL pushed there. The handler returns with REI. The CLI
callbacks (`SYS$CLI`, and LIB$PAUSE through it) arrive this way. A
handler that an image declares with `$DCLCMH` is user mode's, for CHMU.
It can't replace the supervisor's.

**What this gives VMS.** User mode can't write the supervisor stack,
can't delete or protect pages that supervisor mode owns, can't hold
back a supervisor-mode AST, and can't leave anything in the PSL that
DCL runs with. `$EXIT` and rundown work from system and supervisor
state alone.

### govax today

**Three kinds of process.**

| Process | Its command interpreter | Where an image's caller is |
| --- | --- | --- |
| Process 1 of single-user govax | The console's own loop, in Go. The CPU waits in user mode. | Nothing on any stack. `RUN` keeps the stack pointer (`restoreImageStack`). |
| A process with a CLI: every session of a multiuser system (the console's included), a SPAWN's subprocess, a batch job, a detached LOGINOUT | Go on a goroutine of its own, reached from the CLI stub (`dclshell/subcli.go`) | The stub's frame and argument list, at the top of the user stack, in user mode |
| A process with one image (`$CREPRC`, RUN/DETACH) | None | The frame that `startProcess` built on the user stack |

**The stub** is 40 bytes in a pool page in S0 that only kernel mode can
write. It runs in user mode. Its XFC enters the shim
`EXE$CLI_COMMAND` (shim code 64), which hands the CPU to the
interpreter's goroutine. To run an image the shim asks the engine for a
call (`CallRequest`, `Image`) whose frame's saved FP and PC are a
sentinel. The image ends when `cpu.exitImage` finds that frame and
returns from it, or, since Phase 209, when it doesn't find it and
`ImageEnder` allows the end anyway. `endCLIImage` then puts back SP,
FP, AP, PC, and the PSL's flags, runs the image down, and writes the
CLI's frames back.

**The image's driver** (`machine/run.go`, `buildDriver`) is already
what steps 5 to 10 of the VMS list are: a short procedure in a page of
S0 that user mode can read and not write, which sets the traceback
handler, calls LIB$INITIALIZE and the main program, and returns. It
ends with RET to the sentinel where VMS calls `SYS$EXIT`.

**What already follows the VMS access modes.** More than was expected:

- Every process has kernel, executive, and supervisor stacks of its
  own, with guard pages (`corevms/stacks.go`, MODE-STACKS.md). The
  supervisor stack is 8 pages, `SW`. Nothing uses it but a
  supervisor-mode AST or `$CMEXEC`'s neighbors in a test.
- `switchMode` changes mode and stack as the CPU does. AST delivery to
  an inner mode uses it and sets the previous mode (`enterASTMode`).
  The AST exit goes back by REI's rules (`cpu.REIAllows`).
- CHMS and CHMU are delivered to a handler that `$DCLCMH` declared, on
  the destination mode's stack, as the hardware delivers the trap
  (`cpu.ChangeModeDispatcher`, `corevms/changemode.go`). Without one
  they are the conditions SS$_CMODSUPR and SS$_CMODUSER. Rundown forgets
  the user-mode handler and keeps the supervisor's.
- Exit handlers are kept in a list for each mode (`$DCLEXH`,
  `$CANEXH`).
- Image rundown is already "for user mode": channels, devices, timers,
  locks, queued ASTs, exit handlers, the change mode handler, system
  service failure mode, logical names.
- 77 places in `corevms` read the CPU's mode (62 of them the caller's
  mode, since subtask 2 through one accessor, `callerMode`; the rest
  are the machinery's own), and the services that
  take an access mode maximize it with the caller's (`$ASSIGN`,
  `$ALLOC`, `$CRELNM`, `$ENQ`, `$SETIMR`, `$CRETVA`, `$DELTVA`,
  `$SETPRT`, `$CRMPSC`, `$SETEXV`, `$ADJSTK`, `$CREMBX`, the terminal
  driver's attention ASTs). A channel that an inner mode assigned
  refuses an outer mode's `$QIO` and `$DASSGN`.
- A page has an owner mode. `$DELTVA` and `$SETPRT` from user mode
  refuse a page that an inner mode owns.
- The barrier of Phase 209 already treats supervisor mode as the
  process's and not the system's (`machine/processfailure.go`).

**What doesn't.** These are the gaps that the phase closes.

| # | Gap | Where |
| --- | --- | --- |
| G1 | The stub runs in user mode on the user stack. A CLI process starts with a user-mode PSL. | `dclshell/subcli.go`, `corevms/startup.go` |
| G2 | An image is called as a procedure of the stub's, in the same mode, on the same stack, with the PSL as the last image left it. | `cliCommand`'s `yieldImage` |
| G3 | An image ends by RET from a frame on its own stack. | `cpu/exit.go` |
| G4 | `$EXIT` calls the handlers of the caller's mode only. | `corevms/exit.go`; DEVIATIONS.md, Phase 26 |
| G5 | The user stack outlives the image. With paging off its contents carry from one image to the next. | `corevms/userstack.go`; DEVIATIONS.md, Phase 209 |
| G6 | The Ctrl/Y AST is a user-mode AST with rules of its own. Its frame goes on the user stack, so an image with no stack left can't be interrupted, only ended. *(Done in subtasks 4 and 6.)* | `corevms/ast.go` |
| G7 | LIB$PAUSE enters DCL by calling the stub's Ctrl/Y routine as a user-mode procedure. | `dclshell/dclpause.go` |
| G8 | The shim doesn't ask who entered it (F1). | `cliCommand` |
| G9 | A mode entered by an AST keeps the interrupted PSL's flags (T, the trap enables). `switchMode` changes the mode field alone. *(Done: subtask 4 for an image's start and `$EXIT`'s search, subtask 6 for an AST.)* | `corevms/ast.go` |
| G10 | An exception in supervisor mode is dispatched on the supervisor stack, and the search for a handler follows saved frame pointers wherever they lead. An AST routine's frame has the interrupted image's FP as its saved FP, so a search that began in supervisor mode would go on into the image's frames and call the image's handlers in supervisor mode. Nothing runs in supervisor mode today that can fault. | `corevms/condition.go` |
| G11 | Go code reads and writes a program's memory by the current mode. There is no form that checks by the previous mode, as PROBER and PROBEW do for a service. | `vm`, `corevms` |
| G12 | Supervisor stacks are in S0, which every process maps. One process's supervisor-mode code could write another's supervisor stack. No unprivileged code runs in supervisor mode today. | MODE-STACKS.md |

The probe's dry run at govax (subtask 2, `testdata/mode210/README.md`)
added four, each a difference that a program or a user can see.

| # | Gap | Where it goes |
| --- | --- | --- |
| G13 | EXIT at the Ctrl/Y prompt of an interrupted image sets `$STATUS` and leaves the image as it was. VMS's EXIT ends the image there, with its exit handlers (the DCL Dictionary, EXIT; the probe's Y3). | Subtask 6 *(Done for a session and a subprocess; process 1 is subtask 9's.)* |
| G14 | An image is called with an empty argument list. VMS calls it with six arguments (the book's step 8: the transfer vector, the CLI's callback, the image header, the image file descriptor, the link flags, the CLI flags). | Subtask 4, as far as the six have a meaning at govax *(Done: the first and the fifth have values, the others are 0.)* |
| G15 | When an exit handler faults, the catch-all ends the image and the handlers still declared aren't called (the probe's E3). | None: VMS 7.1 answered the same. *(No gap.)* |
| G16 | `$ADJSTK` answers SS$_NOPRIV whatever the mode, the caller's own included (the probe's A1 to A3). | None: VMS 7.1 answered the same. *(No gap.)* |

VMS's answers (2026-12-28, the same README's "What VMS answered")
closed two of those and added three.

| # | Gap | Where it goes |
| --- | --- | --- |
| G17 | An exit handler that an exit handler declares is called next. VMS calls it last: `$EXIT` takes the list as it stands, calls those handlers, and then looks at the list again (E2). | Subtask 4, with `$EXIT`'s search *(Done.)* |
| G18 | STOP at the Ctrl/Y prompt keeps the `$STATUS` of the command before. VMS leaves `%X00000001` (Y1, Y2, Y4). | Subtask 6 *(Done.)* |
| G19 | CHMS from an image under DCL is SS$_CMODSUPR. On VMS it reaches DCL's change mode handler, which answers a code it doesn't know with CLI$_INVREQTYP in R0 and returns to the image (C1, C4). | Subtask 7 *(Done for a session and a subprocess; process 1 is subtask 9's.)* |

Three more answers bear on the decisions and are no gap of their own.
EXIT at the Ctrl/Y prompt gives the image's exit handlers the status
SS$_CLIFRCEXT (G13's detail). `JPI$_ASTACT` is 0 at the Ctrl/Y prompt
(Decision 8). `$EXIT` with no usable stack (X5) ends on VMS in two
failures that depend on what the stack held; govax's plain end with
the access violation's status stays, and the oracle of subtask 10
names the case as a difference.

### F1: an image can execute the CLI's own shim (probed 2026-12-28)

The CLI's shim is reached by `MOVL #64,R0` and `XFC #XFC$SHIM`. Any
user-mode code can execute those two instructions. A program that did
so, in an unprivileged user's session of a multiuser system:

```text
        MOVL    #64,R0
        .BYTE   ^XFC,^X7D
        MOVL    #1,R0
        RET
```

```text
$ RUN XSHIM
%NONAME-W-NOMSG, Message number 00000000
$ SHOW SYMBOL $STATUS
  $STATUS == "%X00000000"
```

The program's status should be 1, with no message. The shim took the
image's XFC for the stub's. It handed the CPU to the interpreter, which
was waiting for the image's end and concluded that the image had ended,
with a status that nothing had set. DCL then carried out the next
command lines while the image was still active, with no rundown.

In this run the session went on and the user logged out normally, and
the operator's session was undisturbed. The damage is to the user's
own session. It is still the same class as Phase 209's subtask 5: the
image drives the CLI's state. What a program could do with it on
purpose (run DCL's next command with an installed image's privileges
still in force, for instance) was not explored.

A guard that compares the XFC's PC with the stub's address closes it
today, in one line. In supervisor mode the guard is the PSL's current
mode, which a user-mode program can't forge.

### Who can see the difference

- **A program.** Its stack is new and zero at each image, with paging
  on or off. `$EXIT` runs supervisor-mode handlers. CHMS reaches DCL's
  handler (what DCL does with a code that isn't its own is a probe
  case). `$GETJPI` shows a supervisor-mode AST active at the Ctrl/Y
  prompt, if VMS does.
- **A user at a terminal.** Nothing, apart from a Ctrl/Y that now
  interrupts an image whose stack is gone.
- **Messages.** None changes. An image's faults still report a
  user-mode PSL (`03C00000`).
- **The operator of single-user govax.** With Question 1 answered yes,
  SHOW's display of the PSL at the `$` prompt reports supervisor mode
  after startup.

## Decisions

Proposed 2026-12-28 and accepted by the author the same day, Decision
12 as the author changed it.

1. **Scope: every process that has a CLI stub, and every process that
   runs one image.** Process 1 of single-user govax is Question 1.

2. **The stub runs in supervisor mode on the supervisor stack.** A
   process that starts a CLI gets a first PCB with a supervisor-mode
   PSL (current and previous mode supervisor) and SP at the top of its
   supervisor stack. The stub gains entries: the command loop, the
   termination handler, the Ctrl/Y AST routine, and the change mode
   handler. Each is a few instructions round the same XFC. The stub
   needs no call frame of its own, so nothing has to be restored when
   it is entered again.

3. **The shim asks the PSL who entered it.** `EXE$CLI_COMMAND` reached
   in any mode but supervisor does nothing and returns SS$_NOPRIV. This
   is F1's guard in its final form.

4. **An image starts as REI would start it.** The shim leaves the
   supervisor stack pointer where it is (in SSP), sets USP to the top
   of the new user stack, and changes to user mode with a PSL that is
   new: current and previous mode user, IPL 0, every flag clear. FP is
   0. The driver is then called on the user stack. The driver stays
   where it is, in a page of S0 that user mode can read and not write.

5. **The driver ends by calling `SYS$EXIT`** with the image's R0, as
   step 10 of the VMS list does. No sentinel frame is built in a
   process with a CLI or with one image. `cpu.exitImage`'s frame walk
   and `ImageEnder` remain for what the console's CALL and START run,
   and for process 1 until Question 1 is settled.

6. **`$EXIT` searches inward, as VMS's does.** When the caller's mode
   has no handler left, `$EXIT` looks at the next inner mode. DCL
   declares one supervisor-mode termination handler before each image.
   `$EXIT` reaches it by changing to supervisor mode with the stack
   pointer put back to the stub's known value, and calls the stub's
   termination entry, whose shim is `endCLIImage`. It never returns to
   `$EXIT`. With no handler in any mode the process is deleted, which
   is how a process with one image ends. LOGOUT calls `$EXIT` from
   supervisor mode with no handler declared, and the process is
   deleted. This closes G3 and G4 and the Phase 26 entry in
   DEVIATIONS.md.

7. **The user stack is the image's.** Activation creates it. Rundown
   deletes all of it, with the image's other P1 pages. With paging
   off, where P1's table is whole, rundown puts every page of the
   reserve that the image touched back to a demand-zero page. The next
   image finds zeros either way. `restoreUserStack`, the CLI's case in
   `imageP1Top`, and `saveCLIFrames` go.

8. **The Ctrl/Y AST is a supervisor-mode AST.** It is queued for
   supervisor mode, delivered on the supervisor stack by the code that
   delivers any inner-mode AST, and held back by nothing of user
   mode's. `astRequest.cli`, `cliActive`, `cliFrame`, and `rank` go.
   While DCL reads commands at the Ctrl/Y level it stays inside the
   AST's frame, as it does now, but the AST itself is over: VMS 7.1
   shows `JPI$_ASTACT` 0 at the Ctrl/Y prompt (the probe's Y1 to Y3),
   so the stub's Ctrl/Y entry clears supervisor mode's AST-active bit
   before DCL reads, and a second supervisor-mode AST can be delivered
   meanwhile. CONTINUE returns from the frame. STOP runs the
   image down from supervisor mode and goes to the command loop, with
   the stack pointer put back. No frame is unwound. EXIT leaves the AST
   to user mode at a call of `SYS$EXIT`, as `$FORCEX` does now. A mode
   that an AST or a change mode trap enters starts with flags of its
   own (G9).

9. **An image enters DCL in two ways, and only two.**
   - The callbacks that read or change DCL's own state (symbols, the
     control keys, the command to chain to, the foreign command line)
     stay Go in the image's context, in user mode. They use no stack,
     and they read and write the caller's buffers by the caller's own
     mode.
   - The callbacks that suspend the image and run DCL (LIB$PAUSE, and
     an attach or a wait that reads commands) enter by CHMS, through
     the change mode handler that the stub declares when it starts.
     The trap puts the image's PC and PSL on the supervisor stack, as
     the Ctrl/Y AST does, and the handler returns by REI.

   The rule that keeps this safe: Go code that runs for the CLI in
   supervisor mode never reads or writes memory at an address that a
   program supplied. With that rule G11 needs no new accessor, and G12
   stays harmless. Whether every callback should go through CHMS, as
   on VMS, is Question 3.

10. **A search for a handler never leaves its mode's stack** (G10).
    The stub's three instructions can't fault unless govax has a fault
    of its own, but the rule must hold before anything runs there. A
    condition raised in supervisor mode is offered to supervisor
    mode's vectors and to frames on the supervisor stack, and to no
    frame on another mode's stack. With no handler, the catch-all
    reports it and calls `$EXIT` from supervisor mode, which ends the
    process, or the barrier of Phase 209 acts for a Go error. An
    image's handler is never called in supervisor mode. How VMS
    bounds the search is not confirmed. DCL there has handlers of its
    own in its frames.

11. **What DCL does in Go, it does in supervisor mode.** While the
    interpreter runs, the PSL reports supervisor mode, so each read of
    the caller's mode that it reaches gives supervisor without a
    change to any of them. Subtask 2's census (below) found that this
    changes almost nothing, because DCL's Go already names its mode
    where a mode matters: `corevms`'s `dclMode` is supervisor, and
    ALLOCATE's device, DCL's logical names, its process-permanent
    files, and the privilege checks of its own commands
    (`CommandPrivilege`, `MayAffect`) are asked with it, whatever the
    PSL says. So a device that ALLOCATE allocated and a channel that
    DCL assigned outlast an image today, as on VMS. The commands that
    stand for an image (DIRECTORY, COPY, the compilers, and the rest
    of `dclcmd`) run in supervisor mode too, since they are Go and use
    no stack. Where a VMS image would have left something for its
    rundown, they clean up after themselves, as they do now
    (Question 4).

    **The census** (subtask 2, 2026-12-28). Every read of the caller's
    mode in `corevms` goes through `callerMode` (62 places; the CPU's
    own reads of its mode, in the change mode dispatcher, the callback
    frames, and the handler search, are not a caller's and stay as
    they were). With `GOVAX_MODE_CENSUS` naming a file, `callerMode`
    records each read that DCL's own Go reaches (the interpreter, or a
    callback run for an image), and leaves out a read made by a service
    that a program called. The suites of `corevms`, `dclshell`,
    `dclcmd`, `console`, and `multitest` reach five places, 2,944
    distinct call paths in all:

    | Read | Paths | Reached from | In supervisor mode |
    | --- | --- | --- | --- |
    | `HostAllowed` | 2,043 | Every command that names a host file | The same answer. No mode is exempt from SYSPRV or from the lock. The mode shows only in SET DEBUG PRIVILEGES' trace, which then says supervisor, as DCL's own checks do |
    | `requirePrivilege` | 479 | A session's start, the queue commands (START/QUEUE/MANAGER, INITIALIZE/QUEUE, SUBMIT), SET and SHOW AUDIT, RUN (Process), and a few file commands | The same answer. The rules exempt kernel and executive mode only (`exemptKernel`, `exemptInner`) |
    | `holdsPrivilege` | 356 | The queue commands, SYNCHRONIZE, RUN (Process), and F$GETQUI, where a missing privilege changes the result and doesn't refuse | The same answer |
    | `Spawn`'s `astMode` | 56 | SPAWN, and SYSMAN's SHUTDOWN NODE | The mode of a completion AST. DCL's SPAWN names no AST, so nothing is delivered in it. LIB$SPAWN from an image is a callback and reads user mode, as it must (subtask 7 keeps that true) |
    | `mayAffect` | 10 | RUN (Process), CANCEL | The same answer. No mode is exempt |

    The modes read were user, 1,700 times, and kernel, 1,223 times.
    Kernel is process 1 during STARTUP.COM, which runs before the
    console's session is in user mode. That is Question 1's subject and
    subtask 9's. No read in the census changes an answer when the mode
    becomes supervisor. What does change is what the image may do to
    what DCL made, which is the purpose: a channel or a logical name
    made with `dclMode` is already out of user mode's reach.

12. **The supervisor stack is in P1, where VMS has it** (the author's
    decision, in place of the proposal to leave it in S0). It is the 32
    pages from `7FFE9800` to `7FFED800`, `URSW`, owned by supervisor
    mode. That is where VMS 7.1 has it (the probe's P1 and S1): the
    first pointer `7FFED800` from `CTL$AL_STACK`, and the low end the
    executive stack's first pointer. Table 26-4 of the Internals book
    has an older VMS's 16 pages, which end at the system service
    vector, `7FFEDE00`. On 7.1 three pages lie between, which at govax
    are no pages at all with paging on, and ordinary pages of P1 with
    it off. Each process has its own stack, since P1 is private.
    That closes G12, and it is what a `SYS$CLI` entered wholly through
    CHMS would need later.
    - **Made with the address space.** The pages are part of P1's
      permanent part, like the pages of the vector: `InitialPTE` gives
      them a demand-zero PTE with that protection and owner, for
      process 1 (VMINIT) and for every other process
      (`BuildAddressSpace`). They are not charged to the paging file
      quota, as the other permanent pages are not.
    - **A guard below.** The page below the stack is one that only
      kernel mode may read, owned by kernel mode, with paging on or
      off. A push past the stack's low end is an access violation. On
      VMS the page there is the executive stack's, which supervisor
      mode can't write either. The guard is a page that exists, and
      not the all-zero PTE of a page that doesn't, because `$CRETVA`
      from user mode may create a page that doesn't exist, and a
      writable page under the stack would be no guard.
    - **Out of user mode's reach by the checks that exist.** `$DELTVA`,
      `$SETPRT`, and `$CRETVA` from user mode refuse a page that an
      inner mode owns (SS$_PAGOWNVIO). Image rundown deletes P1 below
      the user stack's top and nothing above it.
    - **S0 keeps the kernel and executive stacks**, which no
      unprivileged code reaches. `BuildStacks` allocates those two and
      their guard. VMINIT's layout loses the supervisor stack's pages,
      so what follows them in S0 moves down.
    - **The first stack pointer is the stack's high end**, `7FFED800`,
      as VMS's `CTL$AL_STACK` holds it.
    - **`/SSP` and `vax.memory.ssp`** go on sizing process 1's
      supervisor stack, which ends at `7FFED800` whatever its size.
      Their default becomes 32.
    - **Pageable.** With paging on, a supervisor stack page is in the
      working set once it is touched. A fault on it is the pager's, in
      Go, and needs no stack. Counts of a process's pages that tests
      hold may rise by one (Risks).

13. **Rundown is checked against the VMS list.** The 25 steps of
    21.3.1 are set beside `EndImageRundown`, and what is missing for
    user mode is added: the exception vectors, the AST active and
    enable bits, and whatever else the comparison finds.

14. **What stays from Phase 209.** The barrier (Decision 4 there), the
    search in parts, `$UNWIND`'s limit, the AST exit by REI's rules,
    the dispatcher's own cases, and the random test. What goes: its
    Decisions 22 and 23, the CLI's half of 24, the special rules of
    28, and, for processes with a CLI or one image, 1 and 2.

15. **The branch is the switch.** No key selects the old behavior.
    The phase merges when the suite and the random test pass.

## The review (2026-12-28)

The author read the proposal the day it was written and accepted the
recommendation: option B, then C's parts decided at B's end. The
answers to the questions below:

| Question | Answer |
| --- | --- |
| 1. Process 1 of single-user govax | Yes, as recommended: the last subtask of the code. |
| 2. The supervisor stack | **P1**, not S0: "It's more work, but I think builds better for future changes." Decision 12 is rewritten. |
| 3. CHMS for which callbacks | As recommended: those that suspend the image. |
| 4. Go commands that stand for images | As recommended: supervisor mode. |
| 5. A probe on the simh VAX | As recommended: yes, written in subtask 2. |
| 6. F1's guard | **In the phase**, not on `main` now. No one runs govax in earnest yet, so the exposure is theoretical. |
| 7. How to run the phase | As recommended: subtask to subtask, a commit for each, stopping at the probe's run, at B's end, and at the hands-on check. |

## Questions for the author

All seven were answered on 2026-12-28 ("The review").

1. **Process 1 of single-user govax.** Should the console's own DCL be
   on the same footing: supervisor mode at the `$` prompt after
   startup (`EXE$INITIALIZE`'s REI going to supervisor mode), `RUN`
   from supervisor mode starting the image in user mode on a new
   stack, and the image ending by `$EXIT` reaching a handler of the
   console's? `RUN` from kernel mode, which tests and the operator use
   before startup, would stay as it is, and so would START and CALL. I
   recommend yes, as the last subtask of the code, after the multiuser
   paths are proven. The risk is the number of console tests that
   look at the PSL or the stack pointer.
2. **The supervisor stack in S0 or in P1** (Decision 12). I recommend
   S0 now, and P1 only if Question 3 is answered "all of them".
3. **CHMS for which callbacks** (Decision 9). I recommend only those
   that suspend the image. The full VMS form sends every `SYS$CLI`
   request through CHMS, which needs the previous-mode accessors of
   G11 and makes G12 matter.
4. **Go commands that stand for images run in supervisor mode**
   (Decision 11). The other choice is to change to user mode round
   each of them, for a fidelity that nothing but `$GETJPI` from
   another process could see. I recommend supervisor mode.
5. **A probe on the simh VAX.** About a dozen cases that a program can
   see: a new stack of zeros after an image that filled its stack,
   CHMS and CHMU from an image under DCL with and without `$DCLCMH`,
   `$ADJSTK` and `$DELTVA` aimed at the supervisor stack, exit
   handlers that call `$EXIT` or declare another handler, and the PSW
   that an image starts with after one that left the T bit set.
   Wanted? I recommend yes, written in subtask 2 so that it can run
   while the work goes on.
6. **F1's guard now.** The one-line guard (the XFC's PC is the stub's)
   can go to `main` today, apart from the phase. Should it?
7. **How to run the phase.** Subtask to subtask with a commit for
   each, stopping at the probe, at B's end for the decision about C,
   and at the hands-on check?

## Subtasks

Option B is subtasks 2 to 8. Option C adds 9 to 11.

1. **Survey and proposal.** (done 2026-12-28)
2. **The census and the probe.** (done 2026-12-28) Every read of the caller's mode
   behind one accessor. A run of the suite that records which reads
   the interpreter reaches, and a table of what each gives in
   supervisor mode. The probe for VMS 7.1, written. F1's guard, in the
   form that works today (the XFC's PC is the stub's), with F1's
   program as its test. No change in behavior otherwise.
3. **The supervisor stack in P1** (done 2026-12-28) (Decision 12): the pages made with
   the address space, the guard, `BuildStacks` and VMINIT without an
   S0 supervisor stack, `/SSP`, and MODE-STACKS.md. Nothing runs on
   the stack yet but a supervisor-mode AST in a test.
4. **The stub in supervisor mode.** (done 2026-12-28) Decisions 2 to 6 together, since
   the stub's mode, an image's start, and an image's end can't change
   one at a time: the first PCB, the stub's entries, the shim's guard,
   the image's start as a change of mode, the driver's call of
   `SYS$EXIT`, `$EXIT`'s search inward, and the termination handler.
   A process with one image ends by `$EXIT` too.
5. **The user stack's life** (done 2026-12-28) (Decision 7), and the removal of
   `restoreUserStack`, `saveCLIFrames`, and the register and PSL
   restores.
6. **Ctrl/Y** (done 2026-12-28) (Decision 8): the supervisor-mode AST, CONTINUE, STOP,
   EXIT, and DEBUG at the Ctrl/Y level, a Ctrl/Y typed before the
   image began, an image with no stack interrupted, and the removal of
   the special AST rules.
7. **Entering DCL from an image** (done 2026-12-28) (Decisions 9 and 10): the change
   mode handler, LIB$PAUSE through CHMS, and the bound on a search for
   a handler in supervisor mode.
8. **Rundown against the VMS list, and the random test** (done 2026-12-28) (Decision
   13). `TestProcessAbuseRandom209` gains damage aimed at the CLI: the
   shim's XFC, CHMS and CHMU with random codes, `$DCLCMH` and
   `$DCLEXH`, `$ADJSTK`, `$SETPRT`, and `$DELTVA` aimed at the
   supervisor stack, stores at the address in SSP, and Ctrl/Y typed at
   random moments. Several seeds, paging on and off. The decision
   about C.
9. **Process 1 of single-user govax** (done 2026-12-28) (Question 1).
10. **The probe's answers** (done 2026-12-28), held by an oracle in multitest.
11. **Documents and the close-out** (done 2026-12-28; the author's
    hands-on check passed the same day). MODE-STACKS.md,
    VAX-VMS-INTERNALS.md (7.7, 7.11, 7.13, 7.23, 10.8, 10.10),
    DEVIATIONS.md (the Phase 26 entry and two bullets of the Phase 209
    entry), SECURITY.md (a survey: what an image can reach of its
    command interpreter, with F1 as its first finding), CLAUDE.md,
    PLAN.md, and a hands-on check for the author.
12. **A routine called while process 1's image is stopped** (done
    2026-12-28), asked for by the author after the close-out: the
    debugger's CALL, and SPAWN at the Ctrl/Y level, return to the
    image and no longer end it. Held to VMS's log of CALL
    (`testdata/dbgcmd`'s `call.dlg`) in both debuggers.

## Tests

Held as they are, and expected to pass unchanged:
`TestProcessAbuseRandom209`, `TestImageDamage209`,
`TestSearchLoop209`, `TestControlYDeaf209`, `TestImageExitRuinedStack`,
`TestProcessFailure209` and its neighbors, the oracles of `cond209`,
`exit175`, `run174`, and `rtl175`, and every session test of EDT and
the debugger.

New, by subtask:

- 2: a test for each row of the census whose answer changes; F1's
  program, refused.
- 3: the supervisor stack's pages, protection, owner, and guard in a
  new process and in process 1, with paging on and off; `$DELTVA`,
  `$SETPRT`, `$CRETVA`, and `$ADJSTK` from user mode refused there; a
  store from user mode refused; the pages gone with the process.
- 4: the PSL and the stack pointer at the stub and in the image; an
  image that ends by RET, by `$EXIT`, by a fault, and with FP and SP
  ruined, each leaving the supervisor's context exactly as it was;
  supervisor- and user-mode exit handlers in VMS's order; F1's
  guard by the PSL's mode.
- 5: a second image that reads its stack finds zeros, with paging on
  and off; an image that deleted or protected its stack is followed by
  a sound one, with no repair.
- 6: `TestControlYDeaf209`'s programs, and one with SP cleared, each
  interrupted, continued, and stopped.
- 7: LIB$PAUSE and CONTINUE; CHMS with a code that isn't DCL's;
  `$DCLCMH` from an image leaving the supervisor's handler alone; a
  condition forced in a supervisor-mode AST routine, with a handler in
  the image's frame that must not be called.
- 8: the random test's new damage.

## Risks

- **The supervisor stack's move** changes two things that tests may
  hold. VMINIT's S0 layout loses 8 pages and a guard, so S0 addresses
  after them move down (the interrupt stack, the pool, and so the
  shim stubs and `EXE$TRACEBACK`). With paging on, a process that has
  used its supervisor stack has one more page in its working set.
  Subtask 3 finds every test that holds either.
- **A P1 table too short for the stack.** A process whose P1 table
  doesn't reach 17 pages below the vector has no room. No
  configuration is known to make one so small. Subtask 3 checks, and
  refuses such a size where the tables are made.
- **The cutover of subtask 4** changes three things at once. The
  mitigation is the size of the net ("Short-term stability" above),
  and that each of the three is a rearrangement of code that exists.
- **The debugger in a process** (Phase 149) is given the CPU at the
  image's instruction boundaries, not through the stub, and reads
  commands while the CPU holds the image's user-mode context. That
  matches VMS, whose debugger is user-mode code. The census must show
  that nothing there assumes the stub's mode.
- **Waits in supervisor mode.** The stub's XFC waits (for a command
  line, a timer, a mailbox) with the PCB holding a supervisor-mode
  PSL. The scheduler and LDPCTX should not care. This is the first
  thing that subtask 4 tests.
- **User-mode ASTs that arrive with no image.** They wait until the
  process is in user mode again, as on VMS, and rundown removes them.
  Anything in govax that relied on one being delivered at the prompt
  would surface in subtask 4.
- **Flaky orderings.** Phase 208's lesson applies: every new pair of
  steps that a busy host could come between gets a forced test.

## Progress log

- 2026-12-28: the survey. The VMS model read from the Internals book
  (23.3, 21.2, 21.3, 4.2.1, 9.2.2, Table 26-4). govax's stub, image
  start and end, rundown, ASTs, change mode handlers, and mode stacks
  read. Most of the access-mode machinery was found in place, and
  twelve gaps listed (G1 to G12), of which G10 would become a way to
  supervisor mode for an image if the stub moved there without it.
  One fault found and probed with a
  throwaway test in multitest, which was not kept: an image that
  executes the CLI's shim makes DCL believe that the image has ended
  (F1). This proposal written, with a recommendation for options B and
  then C.

- 2026-12-28: the author's review. The recommendation and the
  decisions accepted, with the supervisor stack in P1 (Decision 12,
  rewritten after reading how govax makes a process's P1:
  `InitialPTE`, `BuildAddressSpace`, the permanent part from the
  vector up, and the owner checks of `$DELTVA`, `$SETPRT`, and
  `$CRETVA`) and F1 fixed inside the phase. A subtask added for the
  stack's move, and the rest renumbered.

- 2026-12-28: subtask 2. F1's guard: `EXE$CLI_COMMAND` answers
  SS$_NOPRIV unless the XFC that reached it is one of the stub's own
  two (`fromStub`), held by multitest's `TestShimDoor210`: the XFC in
  an image's code, with R0 kept and with R0 set to 1, and in an AST
  routine. The caller's mode behind `callerMode` in all of `corevms`,
  and the census (`corevms/modecensus.go`, `GOVAX_MODE_CENSUS`), whose
  table is in Decision 11: five places, and no answer that changes in
  supervisor mode, because DCL's Go names supervisor mode already where
  a mode matters. Decision 11's text was corrected to say so. The
  probe, `testdata/mode210`: MD210, one MACRO program with a case for
  each question; MP210, which reads `CTL$AL_STACK` on VMS; the script,
  25 cases, with the three that could cost the session last. It ran to
  its end at govax (`TestMode210DryRun`, which holds the probe itself
  until the oracle replaces it), and its answers there are in its
  README. They show Phase 209's state plainly: every image after K1
  finds K1's pattern in all 1,536 longwords of the stack below it. Four
  more gaps came out of the run (G13 to G16): EXIT at the Ctrl/Y prompt
  doesn't end the interrupted image, an image gets no argument list, an
  exit handler's fault loses the handlers still declared, and
  `$ADJSTK` refuses the caller's own mode. The address of the
  supervisor stack is the Internals book's, for an older VMS. What VMS
  7.1 has is the probe's case P1, and until it answers, `7FFEBE00` to
  `7FFEDE00` is unconfirmed.

- 2026-12-28: the probe's run on the author's simh VAX, 25 cases
  passed, the capture and VMS's image of MD210 in
  `testdata/mode210/vax`. The README's "What VMS answered" has each
  answer. Those that change the plan: the supervisor stack on VMS 7.1
  is 32 pages from `7FFE9800` to `7FFED800`, three pages short of the
  vector (Decision 12 rewritten); an image is called with six
  arguments from two frames, on a user stack of zeros every time, with
  a PSL of `03C00000`; user mode reads the supervisor stack and is
  refused every change of it, SS$_PAGOWNVIO; `JPI$_ASTACT` is 0 at the
  Ctrl/Y prompt (Decision 8 corrected: the AST is over before DCL
  reads); CHMS from an image is answered by DCL with CLI$_INVREQTYP
  and no condition (G19); a handler declared during the exit is
  called last (G17); STOP leaves `$STATUS` 1 (G18); and EXIT at the
  Ctrl/Y prompt runs the exit handlers with SS$_CLIFRCEXT. Two of the
  dry run's gaps were none (G15, G16: govax answered as VMS does).
  One flaw of the probe's own: C4's `RETURNED R0` shows the status of
  MD210's own write and not the CHMS's. C1 answers the question.

- 2026-12-28: subtask 3. Every process's supervisor stack is in its
  own P1 at VMS 7.1's address: 32 pages, `7FFE9800` to `7FFED800`,
  `URSW`, owned by supervisor mode, with a guard page below that only
  kernel mode may read (`corevms/regions.go`, "The supervisor stack":
  `SupervisorStackTop`, `SupervisorStackPages`, `supervisorStackPTE`).
  `InitialPTE` writes the pages for every new address space, and
  `InitialPTEFor` for process 1, whose stack `/SSP` and
  `vax.memory.ssp` size (default 32, at most the room below
  `7FFED800`). `BuildStacks` takes two sizes and allocates the kernel
  and executive stacks only: a new process takes 206 pages of the S0
  pool where it took 215. VMINIT's S0 layout lost the supervisor
  stack's nine pages, so the interrupt stack, the scratch page, the
  shim page, the SCB, the string pool, and the microkernel are nine
  pages lower. SSP starts at the stack's high end. Nothing else had to
  change: the owner checks of `$SETPRT`, `$CRETVA`, and `$DELTVA`
  already refuse the pages for user mode, and the pager already
  faults in a page whatever mode owns it. Tests: machine's
  `TestVMInit_modeStacks` and `TestVMInit_modeStackSizes`; console's
  `TestSupervisorStackInP1` (process 1's stack and a new process's, the
  PTEs, two stacks at one address, each mode's access, the three
  services' refusals) and `TestSupervisorASTOnP1Stack` (an AST for
  supervisor mode delivered there, pushing more than two pages), each
  with paging off and on; and the probe's S1 in `TestMode210DryRun`,
  which now answers as VMS 7.1 did, in both paging modes. Two tests
  that held the old layout's arithmetic were corrected
  (`TestCreprc_subprocess`, `TestVaxInitMemoryConfig`). MODE-STACKS.md,
  VAX-VMS-INTERNALS.md (5.5 and the process's creation), USERS-GUIDE.md,
  and HELP (INITIALIZE /MEMORY /SSP, `vax.memory.ssp`) say where the
  stack is. One choice of govax's own: a P1 table too small to reach
  the stack (fewer than 181 pages, which only tests of bare machines
  ask for) leaves SSP naming no page, as a small one leaves USP.

- 2026-12-28: subtask 4. In every process but process 1 of a
  single-user govax, DCL's stub runs in supervisor mode on the
  supervisor stack, an image starts as a change to user mode, and an
  image ends by `$EXIT`'s search inward. G1 to G4, G8, G14, and G17 are
  closed, and F1 is in its final form.
  - **The stub** (`dclshell/subcli.go`) has three entries round the
    same XFC: the command loop, the Ctrl/Y AST's routine, and the
    termination handler's. The loop has no call frame: FP is 0 and SP is
    `cliStackBase`, 20 bytes below the supervisor stack's high end. The
    five longwords above it are the exit control block of the
    termination handler, in memory that user mode reads and can't
    change. `saveCLIFrames`, `restoreCLIFrames`, and the CLI's saved SP,
    FP, and AP are gone.
  - **The shim's guard** (`fromStub`): the PSL must show supervisor
    mode off the interrupt stack, and the PC must be one of the stub's
    three XFCs, which also says which entry this is. Anything else is
    SS$_NOPRIV and changes nothing (Decision 3; `TestShimDoor210` as
    before).
  - **The process's start.** Decision 2 said "a first PCB with a
    supervisor-mode PSL". The mode is set instead by the process's
    startup, which already runs in the new process's context:
    `CommandInterpreter.Start` ends in `Environment.ResumeInterpreter`
    (`corevms/cliprocess.go`), which puts the CPU at the loop in
    supervisor mode with a PSL of `02800000`, the stub's SP, FP 0, and
    USP at the user stack's top. The same function is every return to
    DCL when an image has ended, so there is one place where "DCL's
    context" is made, and it uses nothing that the image left.
  - **An image's start** (`cpu.Engine.StartImage`; Decision 4): the old
    mode's SP is saved in its register, the PSL becomes `03C00000`, SP
    the user stack's top, FP and AP 0, and the driver is called there
    on a frame whose saved FP is 0. Its saved PC is
    `driver + corevms.ImageDriverReturn` (496), where the machine writes
    `PUSHL R0`, `CALLS #1,@#SYS$EXIT`, `HALT`: a program that returns
    from the driver's own frame has exited with R0. `ServiceCall` and
    `CallRequest` gained `Stack` and `Return` for it. A process created
    to run one image starts the same way (`startProcess`), with an empty
    argument list that `StartImage` pushes.
  - **The driver** calls the main program with six arguments (G14):
    the transfer address list, 0, 0, 0, the link flags, 0. The user
    stack above the main routine's frame is then the size of VMS's.
    Three oracles saw it: the traceback dumps' stack addresses now
    differ from VMS's by one constant, `D5400`, where console's
    `excmsgMatch` had two; FTN86's ALIGNR, a frame record's address
    modulo 16, matches VMS and left `ftn86VMSDifferences`; and
    `testdata/for114/vax/for114x-forrtl.txt`, a run of govax's own
    that prints a stack address, was written again (six lines, the
    address alone).
  - **`$EXIT`** (`corevms/exit.go`; Decision 6): the caller's mode's
    handlers, then each inner mode that has one, the CPU changed to that
    mode on its stack with a new PSL (`innerExitMode`,
    `nextExitHandler`). A mode's list is taken whole when `$EXIT` comes
    to it (`Process.exitPending`), so a handler declared during the exit
    is called after the others (G17, E2). The rule for a handler that
    calls `$EXIT` itself is kept, by mode (`exitMode`). With no handler
    in any mode `$EXIT` returns `ErrExit`.
  - **The end of an image.** DCL declares its termination handler
    before each image (`declareTermination`,
    `Environment.DeclareExitHandler`). Its shim returns `ErrExit` with
    the status, and `StepMachine` hands the process to `endCLIImage`,
    which calls `ResumeInterpreter`, cancels the handler if it wasn't
    used, ends supervisor mode's ASTs (`EndCLIASTs`), and runs the image
    down. `cpu.exitImage` looks for the console's frame only where an
    image is on one (`ImageEnder.ImageOnFrame`: process 1). A process
    with one image is deleted at `ErrExit`, and LOGOUT is the stub's
    `$EXIT` from supervisor mode with no handler declared.
  - **The T bit.** `$EXIT` clears T and TP. The need showed at once:
    `TestImageDamage209`'s XTBIT, whose exit handler returns with T set,
    carried the bit into the termination handler, a trace trap in
    supervisor mode. VMS 7.1 runs exit handlers untraced too (T1). T1
    counts 2 traps at govax now (16 before, 7 on VMS): VMS's five more
    are instructions of its own `$EXIT`, which at govax is one XFC.
  - **Pulled forward from subtask 6**, because the stub's mode left no
    way to keep it: DCL's Ctrl/Y AST is a plain supervisor-mode AST
    (`QueueCLIAST` is `queueAST` for supervisor mode). `astRequest.cli`,
    `rank`, `cliActive`, and `cliFrame` are gone, and LIB$PAUSE queues
    the same AST where it called the Ctrl/Y routine as a user-mode
    procedure (G7, until subtask 7's CHMS). An image with no stack is
    interrupted (Y2). Left for subtask 6: `JPI$_ASTACT` is 4 at the
    Ctrl/Y prompt where VMS shows 0, EXIT there runs no exit handler
    (G13), and STOP keeps the old `$STATUS` (G18).
  - **G9** is closed for an image's start, for DCL's return, and for
    the inner mode of `$EXIT`'s search, each with a PSL made for it. An
    AST's delivery still carries the interrupted PSL's flags
    (`switchMode`); that is subtask 6's.
  - **The process debugger**: a CALL at DBG> whose routine exits ends
    in supervisor mode, so the PSL that `ReportStop` puts back is
    followed by `InvalidateProtection`
    (`debugger/process_target.go`).
  - **Unconfirmed**: `$CANEXH` of a handler that `$EXIT` has already
    taken from the list answers SS$_NOHANDLER and the handler is still
    called. An image that returns from the driver's frame exits with R0
    (the book's step 10 says so of VMS; not probed).
  - **Tests.** cpu: `TestXfcShimImageCall` (the start from supervisor
    mode, the frame, an exit with the frame written over),
    `TestStartImageFails`. corevms: `TestServiceSysExit_searchesInward`,
    `_declaredDuringExit`, `_handlerExits`, `TestResumeInterpreter`, and
    the two CLI AST tests rewritten for supervisor mode. multitest:
    `TestStub210`, which reads a session's context (PSL `02800000`, SP,
    FP, AP, PC, USP) before and after each of nine programs that return,
    exit, fault, ruin FP and SP, write over the whole stack, end on a
    trace trap, and execute the stub's XFC, then a subprocess and
    LOGOUT, with paging off and on; and `TestMode210DryRun`'s `system`
    and `system-paging` runs, the probe in a multiuser session (its two
    older runs are process 1's, subtask 9's subject), which hold the
    image's start (`ENTRY PSL 03C00000 ARGS 6`, a last saved FP of 0)
    and E2's order. The full suite passes.
  - **The dry run against VMS's capture now**, in a session: `ENTRY
    FRAMES 1` (VMS 2: its image activator's frame), the stack pattern
    (subtask 5), T1's count, X5, Y1 to Y3 as above (subtask 6), and C1
    and C4 (subtask 7).
  - VAX-VMS-INTERNALS.md (7.7, 7.10, 7.11, 7.13, 10.4, 10.8, 10.10,
    and section 11's driver and stack), MODE-STACKS.md, and
    DEVIATIONS.md (the Phase 26 entry's two bullets, the Phase 209
    entry) say how it works now.

- 2026-12-28: subtask 5. The user stack is the image's (Decision 7; G5
  closed). `corevms/userstack.go`'s `resetUserStack` replaces
  `restoreUserStack`. In created space rundown already deleted the
  stack with the image's other P1 pages, and now all of it, since
  `imageP1Top` is `UserStackTop` for every process but process 1. With
  paging off rundown gives each page of the reserve that isn't as it
  began the PTE that it began with (`resetPage` with `ProcessPTE`: its
  frame and page file block released, demand-zero, `UW`, user mode's),
  which undoes a store, a `$DELTVA`, a `$SETPRT`, and a `$CRETVA` alike.
  The repair of Phase 209 is left for one case, `keepLiveStack`: the
  part of process 1's stack from its user stack pointer's page up, which
  holds the console's frame until subtask 9. The register and PSL
  restores went with subtask 4; `machine.ImageClearedPSL` is process 1's
  RUN alone. Tests: the probe's stack line in `TestMode210DryRun`, which
  now requires `STACK PATTERN 0 ZERO 1536` of every run, in a session
  and in process 1, paging off and on (before: the pattern of the image
  before in 20 of 22 runs with paging off); console's
  `TestUserStackPagingOff`, which reads zeros after a rundown at three
  depths of the reserve and what process 1 keeps; `TestImageDamage209`,
  `TestStub210`, and the random test as before. VAX-VMS-INTERNALS.md
  (5's user stack, 10.8), DEVIATIONS.md (the Phase 209 entry's first
  bullet, resolved), and SECURITY.md's S7-8 say so.

- 2026-12-28: subtask 6. Ctrl/Y at the DCL level (Decision 8; G6, G9,
  G13, and G18 closed for a session and a subprocess). The AST itself
  was made a plain supervisor-mode AST in subtask 4. This subtask is
  what DCL does inside it.
  - **The AST set aside.** When the Ctrl/Y AST is delivered, the shim
    calls `corevms.SetAsideCLIAST` before the interpreter reads:
    supervisor mode's AST-active flag is cleared, and the frame's
    address is kept (`subprocessCLI.astFrame`). `JPI$_ASTACT` is 0 at
    the Ctrl/Y prompt, as on VMS 7.1 (Y1 to Y3). The frame stays on the
    supervisor stack, which the image can't write.
  - **CONTINUE and DEBUG** call `ResumeCLIAST`, which makes the frame
    the running AST's again, and return through the AST exit.
  - **EXIT**, a command that runs another image, and a procedure's ON
    CONTROL_Y action let the image exit (`yieldExitImage`,
    `ExitFromCLIAST`). The frame's PC becomes the image driver's call
    of `$EXIT` (`ImageDriverReturn`), its R0 SS$_CLIFRCEXT, and its PSL
    user mode's with every flag clear. The AST's return is then the
    image's `$EXIT` in user mode: its exit handlers are called, and the
    search comes inward to DCL's termination handler, as for any exit.
    `$STATUS` stays as the command before left it. VMS 7.1 did all of
    this in Y3 (`EXITHANDLER status 00000980`, `$STATUS` %X00010001).
    The DCL Dictionary says the same of a command that runs an image.
  - **STOP** ends the image from the AST's shim, with no exit handler
    called (`yieldEndImage`, as before), and at command level 0 leaves
    `$STATUS` SS$_NORMAL, as VMS 7.1 did in Y1, Y2, and Y4
    (`controlYPrompt.stop`, `stopCommand`).
  - **G9 for an AST.** `enterASTMode` gives an inner mode a PSL of its
    own: the AST's mode, the interrupted mode as the previous mode, and
    the IPL. The interrupted PSL is in the frame and comes back with
    the AST's return. A traced image (T set) is interrupted with no
    trace trap in DCL's AST, and goes on traced after CONTINUE.
  - **Process 1 of a single-user govax** reads its Ctrl/Y level on the
    engine's goroutine, with no AST. Its STOP leaves SS$_NORMAL too.
    Its EXIT still runs the image down with no exit handler called:
    subtask 9's.
  - **Unconfirmed.** STOP at a procedure's Ctrl/Y level keeps `$STATUS`
    as Phase 50 chose, though the image it ends is no longer given its
    exit handlers. EXIT at an image whose stack pointer addresses no
    memory ends it at the access violation of its `$EXIT` call, with
    `$STATUS` kept (VMS's Y2 was answered with STOP). While a debugger
    session holds the image, EXIT ends it as STOP does, and the session
    reports the end. `ASTCNT` at the prompt is 50 at govax and 48 on
    VMS, as it was before this subtask. The cause hasn't been looked
    for.
  - **LIB$PAUSE's prompt in a session**, found here and left to
    subtask 7, where LIB$PAUSE enters DCL by CHMS and not by this AST.
    A session differs from VMS 7.1 (`testdata/lib57`'s interactive
    part) in three statuses that process 1 has right: after CONTINUE
    the image's end leaves 1 where VMS keeps the status of the command
    before (I1), after EXIT `$STATUS` is kept where VMS leaves 1 (I3),
    and after STOP in a procedure it is kept where VMS leaves 1 (I6).
    EXIT at a pause now lets the image exit, its exit handlers called,
    as EXIT at a Ctrl/Y's prompt does (unconfirmed for a pause: the
    probe's image declared no handler).
  - **Tests that held the old guess** that STOP keeps `$STATUS` now
    hold VMS's answer: console's `TestControlY_levelZero` (STOP's 1,
    and a new EXIT case for the kept status), multitest's
    `TestSessionControlYLevel` and `TestDrivenConsoleKeys`.
  - **Tests.** corevms: `TestNextASTNewPSL`, `TestSetAsideCLIAST` (set
    aside, resume, exit, and a frame that can't be written). multitest:
    `TestControlY210`, a session with paging off and on that interrupts
    an image with an exit handler and answers EXIT, STOP, RUN of
    another image, and CONTINUE then STOP; a traced image; an image
    with no stack; an exit handler that loops, interrupted again and
    stopped; and EXIT and ON CONTROL_Y in procedures; then reads DCL's
    context (PSL `02800000`, its stack pointer at its base, no AST
    active). `TestMode210DryRun` holds Y1 to Y4 to VMS's answers:
    `ASTACT 0` at the prompt, STOP's %X00000001 with no handler's line,
    EXIT's kept status, and, in a session, the handler's line with
    `00000980`.
  - VAX-VMS-INTERNALS.md (7.7, 7.11, 7.13), USERS-GUIDE.md (Control
    keys, Ctrl/Y in procedures), HELP (KEYS, EXIT, STOP), and
    DEVIATIONS.md (the Phase 50, 51, 149, and 209 entries' bullets,
    resolved) say how it works now.

- 2026-12-28: subtask 7. Entering DCL from an image (Decisions 9 and
  10; G7, G10, and G19 closed for a session and a subprocess).
  - **DCL's change mode handler.** The stub gains a fourth routine,
    `chms` (MOVL, the shim's XFC, `ADDL2 #4,SP`, REI: a trap enters it,
    so it has no entry mask), which the CLI declares as supervisor
    mode's change mode handler when it starts
    (`corevms.SetChangeModeHandler`). The engine already delivered a
    CHMS to a declared handler as the hardware does. `fromStub` knows
    the fourth XFC.
  - **G19.** A CHMS that a program executes is answered with
    CLI$_INVREQTYP in R0 and the program goes on, whatever the code
    (`changeModeRequest`). The probe's C1 and C4 are VMS's line for
    line in a session (`RETURNED R0 00038822`; C4's user-mode handler
    not called).
  - **LIB$PAUSE through CHMS** (G7). Its Go routine, in user mode,
    marks the request (`pauseRequested`) and returns a
    `corevms.ChangeModeRequest`. `EngineError` makes that a
    `cpu.ChangeModeTrap`, and `emulXfc` ends the XFC as `emulChmx` ends
    a CHMS: the trap's PC is the instruction after the XFC. The
    handler's shim hands the interpreter the CPU, with the image
    stopped beneath the trap's frame on the supervisor stack.
    CONTINUE returns by the handler's REI. EXIT rewrites the frame's PC
    and PSL (`ExitFromChangeMode`) so that the REI is the image's
    `$EXIT`. STOP ends the image there. The queued AST marked as a
    pause is gone. What makes a trap a pause is the mark, which only
    Go sets, in the instruction that takes the trap: a program's own
    CHMS with the same code is answered like any other. Nothing that
    an image supplied is read in supervisor mode (Decision 9's rule).
  - **Only LIB$PAUSE** (Question 3, as recommended). LIB$ATTACH and a
    waiting LIB$SPAWN give the terminal away and wait in the image's
    own mode. They read no commands in this process.
  - **LIB$PAUSE's statuses in a session** (owed from subtask 6) are
    VMS 7.1's (`testdata/lib57`): after CONTINUE at level 0 the image's
    end keeps `$STATUS` (I1), EXIT and STOP leave SS$_NORMAL (I2, I3),
    and STOP in a procedure does too (I6, which process 1 gains with
    it, since `stopCommand` is shared).
  - **G10.** `leftStack`: a condition raised in supervisor mode is
    searched for in frames between the user stack's top and
    `SupervisorStackTop` only, whatever FP it began with. The AST
    routine's saved FP and the change mode handler's FP are the
    image's.
  - **G9 for a change mode trap.** A handler that a process declared
    starts without the interrupted code's condition codes, trap
    enables, and FPD (`HandleFault`, `changeModeCleared`). Every other
    exception still clears T and TP only, which DEVIATIONS.md's new
    Phase 210 entry lists as a suspected difference from the
    architecture, to check against the Architecture Reference Manual.
  - **Process 1 of a single-user govax** has no stub: its LIB$PAUSE
    reads from its Go routine as before, and its CHMS is still
    SS$_CMODSUPR. Subtask 9's.
  - **Unconfirmed.** Which CHMS code VMS's callbacks use, and DCL's
    answer to a code or a request other than the probe's. That EXIT at
    a pause calls the image's exit handlers (lib57's image declared
    none).
  - **Tests.** cpu: `TestXfcChangeModeTrap` (the frame, the handler's
    PSL, TP kept for a traced XFC), `TestXfcChangeModeTrapNoHandler`.
    corevms: `TestLeftStack`,
    `TestSrchandler_supervisorModeLeavesUserFrames`,
    `TestSetChangeModeHandler` (a program's `$DCLCMH` neither sees nor
    replaces DCL's handler, and rundown keeps it),
    `TestExitFromChangeMode`, `TestEngineError_changeMode`. multitest:
    `TestPause210`, a session with paging off and on: a CHMS with the
    probe's code, with LIB$PAUSE's code, and with no stack; LIB$PAUSE
    answered with CONTINUE, STOP, EXIT, and another image's RUN, in a
    procedure, traced, and in a subprocess; then DCL's context.
    `TestMode210DryRun` holds C1 and C4.
  - VAX-VMS-INTERNALS.md (7.11's stub and "A CHMS from an image", 10.7's
    change mode handlers and the search's bound), MODE-STACKS.md, and
    DEVIATIONS.md (a Phase 210 entry: the phase's choices without a
    probe, the known differences, what process 1 still lacks).

- 2026-12-28: subtask 8. Rundown against the VMS list, and the random
  test (Decision 13). Option B is done with it.
  - **The list** (the book's 21.3.1, its 25 steps for user mode) beside
    `EndImageRundown` and what `endCLIImage` does round it:

    | Step | VMS | govax |
    | --- | --- | --- |
    | 1 | The power-fail AST is removed | No `$SETPFM`. |
    | 2, 25 | Resource wait mode on, then put back | Not changed by rundown. |
    | 3, 4, 5 | User rundown routines, image accounting, the P1 vectors of user-written services | None of these exist. |
    | 6, 8 | Channels deassigned by mode, the image's file last | `CloseFiles`, `deassignUserChannels`. |
    | 7 | P0 deleted, P1 below the permanent part deleted, the working set and the privileges reset | `DeleteP0`, the user stack (subtask 5), `resetWorkingSet`, `resetImagePrivileges`. |
    | 9 | Devices deallocated by mode | `deallocateUserDevices`. |
    | 10 | Timers and wakeups canceled | `cancelTimers`, every one: DCL holds none. |
    | 11 | Locks dequeued by mode | `dequeueUserLocks`. |
    | 12 | Common event flag clusters disassociated | `disassociateClusters`. |
    | 14 | The error log mailbox | None. |
    | 15, 22 | Pending ASTs removed by mode, ASTLVL made anew | `flushUserASTs`. |
    | 16 | Change mode handlers by mode | `cancelUserChangeMode`. Supervisor mode's, DCL's, stays. |
    | 17 | Termination handlers by mode | `cancelUserExitHandlers`. DCL's own is canceled by `endCLIImage` if `$EXIT` didn't call it. |
    | 18 | The exception vectors by mode, all three | `cancelConditions`. |
    | 19 | AST active cleared, AST enable set, by mode | `flushUserASTs`. Supervisor mode's by `EndCLIASTs`. |
    | 20 | System service failure exceptions off | `cancelUserChangeMode`. |
    | 21 | The compatibility mode handler | `cancelUserChangeMode`. |
    | 23 | Force exit pending and **wake pending** cleared | Force exit is the queued AST, which step 15 removes. **Wake pending was kept**: fixed. |
    | 24 | User-mode logical names deleted | `endCLIImage`, before `EndImageRundown`. |

    One step was missing: a `$WAKE` that an image never took ended the
    next image's `$HIBER` at once. `EndImageRundown` clears
    `WakePending`.
  - **Exits that DCL's handler doesn't see.** Setting the list beside
    the code showed three gaps that the list doesn't name, all about an
    image that ends in a way that passes the termination handler by.
    - `$EXIT` from executive or kernel mode. VMS's `$EXIT` deletes the
      process when no handler is left from the caller's mode inward
      (the book's 21.2.2, step 4), and a search that begins in
      executive mode never comes to supervisor mode. govax ended the
      image and gave the process back to DCL. It now deletes the
      process (`ExitDeletesProcess`, which `StepMachine` asks before
      `CLIImageEnded`). An unhandled condition in those modes goes the
      same way, since the catch-all calls `$EXIT` in the condition's
      mode: VMS's bugcheck, which deletes the process for executive
      mode and stops the system for kernel mode. govax deletes the
      process for either, after the report.
    - `$DELPRC` of the process itself ended the image only, and the
      session went on. An unprivileged program can call it. It deletes
      the process now, under the process's debugger too.
    - The kernel and executive stack pointers. An image ended inside
      its `$CMKRNL` or `$CMEXEC` routine left the routine's frames, and
      each such end moved KSP or ESP down for good (seen: `800411CC` to
      `80041164` after one). With the two fixes above only a debugger's
      end of such an image still comes back to DCL, and
      `ResumeInterpreter` now puts both pointers back to the process's
      first values, as it does SP and USP.

    Process 1 is as it was for all three (its image ends, the console
    goes on), which DEVIATIONS.md says.
  - **A supervisor-mode AST while an image is in an inner mode** isn't
    delivered (`deliverableAST`), as on VMS: a `$CMKRNL` routine that
    loops can't be interrupted with Ctrl/Y, only deleted from another
    process. Nothing to change.
  - **The random test.** `TestCLIAbuseRandom210`
    (`multitest/random210_test.go`), beside `TestProcessAbuseRandom209`,
    which stays as it is. Its programs (`random210Program`, 60 with
    paging off and 60 with it on) read the stub's address from DCL's
    exit control block, which user mode may read, and then: jump into
    and call the stub's four entries at any offset; declare them as
    exit handlers, AST routines, exception vectors, and change mode
    handlers, for every access mode; execute the shim's XFC; aim
    `$SETPRT`, `$DELTVA`, `$CRETVA`, `$ADJSTK`, and `$EXPREG` at the
    supervisor stack and its guard page; store there and point SP
    there; declare DCL's own exit control block and cancel it; execute
    CHMS with any code, with and without a stack, the other CHMx, and
    an REI to DCL's code with DCL's PSL; call LIB$PAUSE and `$FORCEX`;
    and set the T bit, the trap enables, and system service failure
    exceptions. One program in three loops until it is stopped, in its
    main routine, in an AST, in its exit handler in the middle of
    `$EXIT`, or in its condition handler in the middle of a search,
    and the user's Ctrl/Y finds it there. Others get a Ctrl/Y some way
    into their run. The user answers with STOP, EXIT, CONTINUE (then
    Ctrl/Y and STOP), a RUN of another image, or a command that leaves
    the image interrupted. Afterwards DCL's PSL, stack pointer, loop,
    and user stack pointer are what they were before the first
    program, a sound program runs, and the detached copies are gone.
  - **What the search found.** No fault of govax's. The test's own 120
    programs and 2,600 more (`GOVAX_ABUSE_RANDOM`, three searches as
    the generator grew), half with paging off and half with it on, each
    came back to DCL's prompt with DCL's context whole. What the search
    did find was in the test's script and its generator:
    - An image that the user leaves interrupted, or that paused itself,
      exits when a later command runs an image, and its exit handler
      may loop (program 1326, whose AST routine, which loops, was
      declared as an exit handler too). The user then sees a busy
      terminal at a command of their own, and interrupts and stops it
      as any other. So the script watches every line that it types, and
      ends each program with STOP, EXIT, or a RUN of another image
      before the next one: the three ways that DCL ends an image.
    - A routine that returns at once, declared as an exception vector's
      handler, answers "continue" to the same fault for ever (3041,
      3706: the PC at 00000001, an access violation each time). That
      is a program that never ends, on VMS as here, and costs the
      user's ten seconds of patience. The vectors get the handler that
      counts its calls, the stub, or a value that is no routine.
    - A Ctrl/Y typed "some way into the run" fell after the program's
      end nearly every time, since the programs end in a few
      milliseconds. The programs now take a while between their pieces
      (`delay`), and about one such key in three falls inside the run.

    A few in a thousand still need the user's patience, each looping
    in an exit handler of its own (1145, 1320, 1383). One (1573) ended
    by itself after twelve seconds: its secondary exception vector's
    handler fails a service with system service failure exceptions on,
    and so signals itself 67,806 deep, until the stack is used up, and
    the traceback shows every level.
  - **Tests.** corevms: `TestExitDeletesProcess`,
    `TestResumeInterpreter_innerStacks`,
    `TestImageRundown_clearsWakePending`. multitest:
    `TestProcessEnd210` (each of the five ends in a subprocess, under
    the debugger, and in the session itself, with the operator's
    session looking on), `TestCLIAbuseRandom210`.
  - VAX-VMS-INTERNALS.md (10.8: "An exit that ends the process", the
    wake flag in rundown's list, the inner stacks) and DEVIATIONS.md
    (the Phase 210 entry: a kernel-mode condition, `$FORCEX` of a
    process with no image, process 1 never deleted).

- 2026-12-28: subtask 9. Process 1 of single-user govax (Question 1;
  the author's go-ahead for subtasks 9 to 11 the same day).
  - **The console in supervisor mode.** `EXE$INITIALIZE`'s REI goes to
    supervisor mode (`02800000`), on process 1's supervisor stack in
    P1. The banner is written before the REI, in kernel mode. Written
    afterwards, it touched the stack's highest page, and five paging
    tests counted a page that no program had asked for. So the
    supervisor stack has no page in memory until the console first
    calls something on it. The console's CALL, START, and SPAWN run
    their routines in supervisor mode on that stack, 32 pages.
  - **RUN starts the image as a command interpreter does.** From any
    mode but kernel (`startsInUserMode`), `Machine.EnterRoutine` calls
    `cpu.Engine.StartImage`: user mode, a PSL made for the image, the
    top of the user stack, a frame whose saved FP is 0 and whose saved
    PC is the driver's own call of `$EXIT` (`ImageProcess.exitCall`).
    The console's stack pointer stays in SSP. The debugger starts the
    image the same way (`machineTarget.CallEntry`), and so do the
    tests' stand-in debuggers. RUN from kernel mode is as it was: a
    frame of the console's on the kernel stack, which the tests and
    the operator use before startup.
  - **The image's end reads nothing of the image's.** `$EXIT` finds no
    handler of the console's (the console is Go), `exitImage` asks the
    machine (`ImageOnFrame` false for such an image), and
    `restoreConsole` gives the console the CPU with
    `corevms.ResumeIn`: its mode, a new PSL, the stack pointer that
    RUN kept, USP at the user stack's top, and the inner stack
    pointers where the process began. An abandoned image (Ctrl/C, a
    HALT, a limit) is taken back the same way when the next RUN runs
    it down.
  - **The kept stack is gone.** `keepLiveStack`, `imageP1Top`, and
    `userStackPointer` are removed: image rundown deletes or resets
    the whole user stack in every process, process 1 included.
  - **Ctrl/Y.** EXIT at process 1's Ctrl/Y level, a command there that
    runs an image, and a procedure's ON CONTROL_Y let the image exit:
    the run goes on at the driver's call of `$EXIT` in user mode with
    SS$_CLIFRCEXT in R0 and a new PSL (`Machine.ForceImageExit`), and
    the exit handlers are called, as VMS 7.1 called them (Y3). STOP
    runs the image down with none called. An image under the debugger
    is run down by either, as before. `$STATUS` is as it was: kept
    after EXIT (`forcedExit`), SS$_NORMAL after STOP.
  - **LIB$PAUSE** in process 1 still reads the Ctrl/Y level from its
    Go routine, with no CHMS: the console has no stub to enter. EXIT
    there now calls `$EXIT` on the image's stack
    (`corevms.ExitRequest`), so the exit handlers are called, as in a
    session. With no stack to write the argument list on, the image
    ends with none called.
  - **A CHMS from process 1's image** is answered CLI$_INVREQTYP, as
    in a session and on VMS 7.1 (C1, C4). RUN declares a change mode
    handler for supervisor mode the first time that it starts an image
    in user mode (`declareConsoleChangeMode`): three instructions in an
    S0 pool page of process 1's (`MOVL #CLI$_INVREQTYP,R0`,
    `ADDL2 #4,SP`, `REI`). The handler is VAX code with no shim, so
    there is nothing of the image's for Go to read.
  - **Found on the way.**
    - RUN's deferred return to the caller's mode pulled a debugged
      image out of user mode when RUN returned at the debugger's first
      stop. It now runs only when the activation fails (`activating`).
    - The debugger's CALL at DBG> with an image stopped runs the
      routine on the image's stack, and the routine's return counts as
      the image's end. That is the machine debugger's old gap (the
      session oracle's `reasonCall`, a Future feature since Phase 42),
      and it is still open. With the image in user mode it left the
      console in user mode on the image's stack afterwards.
      `Machine.ReportStop` now gives the console its mode and stack
      back there too.
    - A console that a test puts in user mode (`scheduledConsole`)
      runs SPAWN's routine on the user stack, whose top page is then
      created and charged to the page file quota.
      `TestSubprocessPageFile` counts it.
  - **Tests that held the old rules** and were changed:
    `TestStackRundown` and `TestUserStackPagingOff` (the kept part of
    the stack), `TestLibPause_levelZero` and `TestAttach_pause` (EXIT
    at a pause calls the exit handler), and `TestMode210DryRun`
    (process 1's frames, Y3, C1, and C4 are now as a session's).
  - **Unconfirmed.** Nothing new of VMS's: process 1's rules are a
    session's, which the probe confirmed. govax's own: the console's
    CALL and START stay calls on the console's frame in the console's
    mode, and a routine that the console calls in supervisor mode can
    write the supervisor stack, as the operator's own code may.
  - **Tests.** console's `mode210_test.go`:
    `TestConsoleSupervisor210` (the console's PSL, SP, and USP after
    STARTUP.COM and after each image, an image that exits with its
    frames written over and one that ends with no stack, paging off
    and on), `TestConsoleCHMS210` (CLI$_INVREQTYP, and user mode can't
    write the handler), `TestConsoleControlYExit210` (EXIT, STOP, and
    RUN at the Ctrl/Y level; ON CONTROL_Y, STOP, and EXIT in a
    procedure), `TestConsoleAbandoned210`, `TestConsoleDebug210` (the
    first stop in user mode, EXIT at DBG>, and CALL's return).
    corevms: `TestResumeIn`, `TestExitRequest`. The whole suite passes.
  - VAX-VMS-INTERNALS.md (5.5, 6.10, 7.1, 7.11, 7.13, 10.8, 11.7,
    11.10), MODE-STACKS.md, DEVIATIONS.md (the Phase 209 and Phase 210
    entries), USERS-GUIDE.md and HELP (KEYS, EXIT: the exit handlers
    run at the console too).

- 2026-12-28: subtask 10. The probe's oracle. `TestMode210Oracle`
  (`multitest/mode210oracle_test.go`) takes the place of
  `TestMode210DryRun`, whose checks it holds line for line.
  - **What it compares.** The probe runs at govax as `govax probe`
    runs it. Each case's output (`Record.Settled`, so that keys typed
    ahead count with their case) becomes lines without control
    sequences, blank lines, and lone prompts, and each must be VMS's.
    SHOW TIME's answer is compared by its form, and so are the stack's
    contents and the registers of a condition's dump, which hold each
    system's own addresses. S00, the setting up, isn't compared.
  - **Five runs.** A single-user govax (process 1) and a session of a
    multiuser one, each with paging off and on, and a session that
    runs VMS's own image, `vax/md210.exe`, which VMS's LINK made
    against VMS's libraries. All five give the same answers.
  - **The listed differences**, each with its reason in the test
    (`mode210Differences`, `mode210WholeCases`) and in the probe's
    README. A listed difference that no longer differs, or that is met
    in no case, fails the test.
    - `ENTRY FRAMES 1`, where VMS shows 2: govax's driver is one
      procedure.
    - T1's `TBITS 2`, where VMS shows 7: govax's `$EXIT` is one
      instruction.
    - `ASTCNT 50`, where VMS shows 48: VMS's DCL has two ASTs
      outstanding while it reads commands. Which two, the probe
      doesn't show (the Ctrl/Y and out-of-band ASTs of its terminal
      would be a guess), nor what a process with no terminal shows.
      Left as it is, in DEVIATIONS.md, for a probe.
    - P1: MP210 is built only on VMS, so its line is missing and
      `$STATUS` is what S00's WRITE left.
    - X5, the whole case: `$EXIT` with no stack.
  - **What the oracle found.** Nothing new of govax's: the dry run's
    checks, subtask by subtask, had already brought every other line
    to VMS's. P1's `$STATUS` is the one line that the README's
    comparison by hand had missed.
  - The probe's README ("What changed in govax", "The oracle"),
    MODE-STACKS.md, and DEVIATIONS.md (ASTCNT).

- 2026-12-28: subtask 11. The documents and the close-out.
  - **SECURITY.md's Survey 8** (Appendix I), "what an image can reach
    of its command interpreter": the review of this phase's change as
    a survey, twelve findings. Six are fixed: S8-1 (F1, the shim's
    entry), S8-2 (DCL in user mode), S8-3 (what the stack held between
    images), S8-4 (the PSL's flags carried inward), S8-5 (a handler
    search that left the supervisor stack), S8-6 (the supervisor
    stacks in S0). Six are notes or accepted: the CHMS and LIB$PAUSE's
    mark, Ctrl/Y, a supervisor stack that user mode can read as on VMS
    7.1, callbacks in the image's mode, the single-user console, and
    the random test. The guide's sections 1.2, 2.2, and 7 and Appendix
    A's index carry the results. Survey 7's S7-8 now says that its
    repairs were replaced.
  - **PLAN.md**: the index row, a summary of the phase, the candidate
    entry marked done, and Phase 209's open item marked resolved.
  - **DEVIATIONS.md**: the Phase 26 entry's bullet about how an image
    ends no longer excepts process 1 (in subtask 10's commit).
  - **Checked and left as they are**: VAX-VMS-INTERNALS.md's 7.7,
    7.23, and 10.10, which subtasks 4 to 9 had already brought up to
    date; a search of the user documents for the old design's words
    found only Survey 7's S7-8.
  - **FLAKY-TESTS.md**: subtask 10's full run failed one test,
    webline's `TestBrowserReconnect`, whose Chrome didn't open its
    DevTools port in two minutes. It passes alone. Listed, not run to
    ground.
  - **The hands-on check** is the section below.

- 2026-12-28: the author's hands-on check of subtask 11's list was
  completed successfully, at build 1.3-1920.

- 2026-12-28: subtask 12, asked for by the author after the close-out.
  The machine debugger's CALL with an image stopped, the first item of
  "Where things stand", ended the image when the routine returned.
  - **The cause.** A routine that the console calls gets a frame whose
    RET ends the run (`cpu.Engine.CallEntry`), and the machine read
    that end as the image's whenever an image was active
    (`ReportStop`). CALL at DBG> called the routine on the stopped
    image's stack and kept nothing of the image's registers, so the
    return was "%DEBUG-I-EXITSTATUS" with the routine's R0 as the
    image's status, the image run down, and since subtask 9 the
    console given its mode back. A process's debugger already kept the
    registers (`processTarget`, Phase 149); the machine debugger
    never had.
  - **A second effect, found by its test.** SPAWN and ATTACH call the
    library's routines through the same door (`Machine.Call`). At the
    Ctrl/Y level of process 1, with an image interrupted, SPAWN ended
    that image: EXIT or CONTINUE afterwards found none.
  - **The fix** (`machine/imagecall.go`). A routine that is entered
    while process 1's image is in the middle of its run is called
    where the image stopped, with the image's registers and PSL saved
    (`callInImage`), and its return puts them back (`returnToImage`).
    The image's own start is the first routine entered after RUN
    (`imageStarting`, now set for every image). The rule is the same
    for an image that RUN called from kernel mode: while such a
    routine runs, the image isn't on a frame (`ImageOnFrame`), since
    the nearest frame of the console's is the routine's, so a called
    routine's `$EXIT` is the image's exit where it is
    (`EndImageWithoutFrame`), which forgets the saved registers.
  - **What VMS does**, from the log of the Phase 42 probe
    (`testdata/dbgcmd/vax/call.dlg`), which the session oracles replay:
    "value returned is", R0 as it was before the CALL (so the
    debugger puts R0 and R1 back once it has shown the value,
    `openCall`), a breakpoint inside the called routine, SHOW CALLS
    there with "----- above routine called from DEBUG CALL command"
    and the program's frames after it (`showCallers`,
    `Machine.ShowCallsFrom`), and GO to the routine's return. `%VAL`
    before an argument is accepted, since the log's calls are written
    with it and govax passes each argument by value anyway. Of the
    log's 17 commands, 11 differed and 1 does now: a name that no
    image defines is the evaluator's `%DCL-E-UNDEFSYM`, not
    `%DEBUG-E-NOSYMBOL`, as in every command.
  - **In a process's debugger**, two faults of the same family, found
    by writing the tests. EXIT at a stop inside a called routine ran
    no exit handlers and left the image, because "is the image
    active" answered no while a CALL was open: the target now
    answers "is the image still there" separately (`ImagePresent`).
    A called routine that called `$EXIT` was taken for one that
    returned, and the image went on after its exit handlers had run:
    the two ends are told apart by the mode that the CPU is left in
    (`exitedInCall`).
  - **Tests.** console's `TestConsoleCall210` (the registers and PSL
    before and after, a CALL inside a CALL, SHOW CALLS, GO to the
    image's own end, a called routine's `$EXIT`),
    `TestConsoleSpawnAtControlY210`, and `TestConsoleDebug210`'s EXIT
    from inside a called routine. The first two fail with the fix
    switched off. debugger's `TestSubprocessCall` (R0 as it was),
    `TestSubprocessCallExit`, `TestSubprocessCallQuit`, and both
    session oracles on `call.dlg`.
  - **Unconfirmed.** What VMS's SHOW CALLS with a count shows across
    the CALL's line (govax adds nothing for one), and what it shows
    for a CALL typed inside a called routine (govax repeats the line
    for each).
  - USERS-GUIDE.md ("Calling a routine"), the debugger's HELP (CALL),
    VAX-VMS-INTERNALS.md, MODE-STACKS.md, DEVIATIONS.md (the Phase 42
    entry's item 3), and Phase 42's Future features marked.
  - **Seen on the way, not this phase's:** RUN/DEBUG of an image that
    was linked /DEBUG and then copied from a host directory to the
    system volume ran with no debugger, where the same file run from
    the host stopped in it. It was so before this phase's first
    commit too. *(Fixed 2026-12-28, after the merge: the next entry
    but one.)*

- 2026-12-28: the author reviewed subtask 12 and asked for the merge.
  `phase-210-plan` was merged into main, a fast-forward, since main
  had no commit of its own after the branch began. Nothing is pushed.

- 2026-12-28, on main, at the author's request: RUN/DEBUG of an image
  copied to a volume.
  - **The cause.** The image had been copied with COPY and no
    `/BINARY`. Such a copy treats a host file as text. It added a line
    feed to the end of the file (3584 bytes became 3585) and wrote
    the file as Stream_LF. The image loaded and ran, since nothing of
    an image's sections is at the end of its file. Its global symbol
    table is there, though, and `dbgsym`'s reader read records from
    the table's first block to the end of the file. The one byte left
    over was half of a record's length word, the read failed, and the
    image had no debug symbols. RUN/DEBUG of an image with no symbols
    runs the image, as VMS does for one linked /NOTRACEBACK, and RUN
    told nobody why.
  - **The fix.** The reader reads as many records as the image header
    counts and no more (`obj.ReadCountedRecords`, `dbgsym`'s
    `gstRecords`), as `vmsimage` already read a shareable image's
    table. Nothing that follows the table is read, whether a pad or a
    line terminator.
  - **The silence.** RUN now tells of an image that was to run under
    the debugger and whose symbol table can't be read:
    `%DEBUG-W-NOSYMTAB, debugger not started, symbol table of NAME not
    readable`, in process 1 and in a subprocess
    (`machine.debugSymbolsUnread`, `ProcessImageWarning`). The Go
    error is the message's cause, shown with `vax.messages.cause`.
    The message is govax's. What VMS 7.1 says of such an image is
    unconfirmed.
  - **Left as it is.** COPY of a host image without `/BINARY` still
    writes a Stream_LF file with a line feed added. USERS-GUIDE.md
    tells the user that an image requires `/BINARY`.
  - **Tests.** obj's `TestReadCountedRecords`, dbgsym's
    `TestGlobalsWithTrailingBytes` (VMS's images and govax's, four
    tails, and files cut short), debugger's
    `TestRunDebugImageCopiedAsText`, `TestRunDebugUnreadableSymbols`,
    and `TestSubprocessRunDebugDamagedImages`. The ones that add a
    byte fail without the fix.
  - **Found on the way and fixed, a commit of its own:** RUN in a
    process with a command interpreter of its own (a subprocess, and
    so every session of a multiuser system) dropped `/HOST` after the
    file name. A bare name was then a file of the default directory,
    and with a default directory on a volume RUN ran the volume's
    image of that name, or found none. `subprocessRun` now carries the
    option to the activation (`machine.ActivateRunImage`). The host's
    gate is asked where the name is placed, as it is for a name with a
    "/" in it, so a remote user's `RUN X/HOST` is refused: multitest's
    `TestHost186Locked` has it among its routes. dclshell's
    `TestRunHostQualifier` runs two images of one name, one on the
    volume and one on the host, from process 1 and from a subprocess.
  - **A question answered on the way** (the author's): whether two
    RUNs at once can write over each other's driver at
    `CONSOLE$SCRATCH`, a page of S0. They can't. Only process 1 of a
    single-user govax builds its driver there. Every other process
    has an S0 pool page of its own for it, written from kernel mode
    only (`ImageProcess.driverAddress`), and process 1 of a multiuser
    system runs no image. A driver in P1 would be nearer to VMS. The
    idea is listed under "Where things stand".

- 2026-12-28, on main, at the author's word ("Go ahead and move the
  RUN driver to P1"): the image driver in P1.
  - **Where.** Every process's driver is at `7FFEDC00`
    (`corevms.ImageDriverPage`), the page just below the P1 vector and
    the highest of the three pages that VMS 7.1 has between the
    supervisor stack and the vector. P1 is each process's own, so the
    one address is a different page in each. Process 1's driver was
    at `CONSOLE$SCRATCH+8`, and every other process's in an S0 pool
    page of its own.
  - **The page.** It is part of each address space from the start
    (`InitialPTE`, `imageDriverPTE`): demand-zero, URKW, owned by
    kernel mode. An image runs its driver in user mode and can read
    it. `$SETPRT`, `$CRETVA`, and `$DELTVA` refuse the page,
    SS$_PAGOWNVIO, as they refuse the supervisor stack. It gets a
    frame at the process's first RUN, outlives every image, as
    everything above `UserStackTop` does, and goes with the address
    space. No S0 pool page is spent on a driver
    (`ImageProcess.driverAddress`; the `driver` field is gone).
  - **One layout.** Every driver starts at the page's first byte and
    has the return stub at `ImageDriverReturn`. Process 1 still gives
    its image the driver's own call of `$EXIT` to return to, as
    before.
  - **A P1 too small for the page** (INITIALIZE/MEMORY with a small
    `/P1` and paging off) can't RUN an image: `CLI-E-P1TOOSMALL`. Such
    a P1 has no supervisor stack either.
  - **`CONSOLE$SCRATCH`** stays, a page for code built by hand, which
    tests of the machine use. govax keeps nothing there.
    `CLI_NOSCRATCH` is signaled by nothing and keeps its number.
  - **What it cost.** One page of each process's working set while
    the process lives. Three console tests that counted frames after
    an image now tell P1's permanent part from an image's pages
    (`frameOwnerCounts.permanent`), and `TestShowImageFull_mapped`'s
    30-page working set holds 27 of the array's pages where it held
    28.
  - **Tests.** console's `TestSupervisorStackInP1` (the page's PTE
    with paging off and on, each mode's access, two processes' pages,
    the three services; it fails with the page owned by user mode),
    `TestActivateImageInAnotherProcess`; dclshell's
    `TestImageDriverPage` (a program that probes, protects, deletes,
    recreates, and writes its own driver, in process 1 and in a
    subprocess); multitest's `TestCLIAbuseRandom210` aims at the page
    too.
  - VAX-VMS-INTERNALS.md (the layout's tables, 10.8, section 11's
    listing and stack, rerun), SECURITY.md (S8-9).

## The author's hands-on check

What the tests can't see is how it feels at a keyboard: Ctrl/Y typed
by a person, a prompt that comes back, nothing odd on the screen. Use
a profile of its own, so that nothing of the default profile's is
touched, and a scratch directory that holds a copy of
`testdata/mode210/md210.mar`. Steps 1 to 6, 12, and 15 were run at
build 1.3-1919 from a script, and so were a SPAWN with step 5 and
`MD S1` at the console. The Ctrl/Y steps and the session's are what
the tests do (`TestConsoleControlYExit210`, `TestControlY210`,
`TestMode210Oracle`), typed by a program.

Setting up, at a single-user console (`govax --profile check210`):

```
$ MACRO MD210.MAR/HOST
$ LINK MD210.OBJ/HOST
$ COPY MD210.EXE/HOST SYS$LOGIN:MD210.EXE
$ MD :== $SYS$LOGIN:MD210
```

1. **The console's mode.** `SYSDEBUG`, `EXAMINE PSL`, `EXAMINE SP`,
   `EXIT`. CURMOD and PRVMOD are SUPER, and SP is `7FFED800`.
2. **An image's start.** `MD K0`. The first line is
   `ENTRY PSL 03C00000` (user mode), then a usage line and
   `EXITHANDLER status 00000001`.
3. **A new stack for each image.** `MD K1` (it fills the stack with a
   pattern), then `MD K0`: `STACK PATTERN 0 ZERO 1536`.
4. **No stack at exit.** `MD X5`, then `SHOW SYMBOL $STATUS`:
   `%X1000000C`, no message, and the prompt.
5. **CHMS.** `MD C1`: `RETURNED R0 00038822` (CLI$_INVREQTYP).
6. **The T bit.** `MD T1`, then `MD K0`: the second image starts with
   `ENTRY PSL 03C00000`.
7. **Ctrl/Y, CONTINUE, and EXIT.** `MD Y3`. At `LOOPING`, Ctrl/Y.
   `SHOW TIME` at the prompt, then `CONTINUE`: the image runs on.
   Ctrl/Y again, then `EXIT`: `EXITHANDLER status 00000980`.
8. **Ctrl/Y and STOP.** `MD Y3`, Ctrl/Y, `STOP`: no exit handler's
   line.
9. **Ctrl/Y at a program that holds ASTs back.** `MD Y1`, Ctrl/Y: the
   prompt comes. `STOP`.
10. **Ctrl/Y at a program with no stack.** `MD Y2`, Ctrl/Y: the prompt
    comes. `STOP`.
11. **Ctrl/Y and a command that runs an image.** `MD Y3`, Ctrl/Y,
    `MD K0`: the interrupted image's exit handler's line with
    `00000980`, then K0's lines.
12. **The debugger.** `RUN/DEBUG SYS$LOGIN:MD210`, `EXAMINE PSL` (USER),
    `GO`, `EXIT`. Then step 1 again: SUPER.
13. **A procedure.** A command procedure of four lines:
    `$ ON CONTROL_Y THEN GOTO DONE`, `$ MD Y3`,
    `$ WRITE SYS$OUTPUT "after"`, `$ DONE: WRITE SYS$OUTPUT "done"`.
    Ctrl/Y at `LOOPING`: the exit handler's line with `00000980`, then
    "done", and no "after".
14. **A subprocess.** `SPAWN`, then steps 2, 5, 7, and 8 there, and
    `LOGOUT`.
15. **Paging.** `govax --profile check210 config set
    vax.sysgen.paging.enable=true`, then steps 1 to 8 again.
16. **A session.** In a multiuser system (`--multiuser`, a login at the
    console or by SSH), steps 2 to 11 as an unprivileged user. Then
    `MD S1 7FFED800`, what user mode may do to the supervisor stack's
    highest page: `PROBE read 1 write 0`, and `$SETPRT`, `$CRETVA`,
    and `$DELTVA` each answer `000001EC` (SS$_PAGOWNVIO).
17. **Everyday use.** Whatever the author usually does: EDT, a
    FORTRAN or PL/I build and run, HELP, a batch job. Nothing should
    look different.

Steps 1 to 17 passed (the author, 2026-12-28). Subtask 12 adds two,
which the tests make and a person hasn't:

18. **CALL at DBG>.** The session of USERS-GUIDE.md's "Calling a
    routine", typed at a program of two routines linked /DEBUG and
    run from a host directory: `STEP`, `EXAMINE R0,R2`,
    `CALL TWICE (%VAL 21)`, `EXAMINE R0,R2` again (unchanged),
    `SET BREAK TWICE`, `CALL TWICE (4)`, `SHOW CALLS`, `GO`, then
    `CANCEL BREAK/ALL` and `GO`: the program runs to its own end.
19. **SPAWN at the Ctrl/Y level.** `MD Y3`, Ctrl/Y, `SPAWN`, `LOGOUT`
    in the subprocess, then `CONTINUE`: the image runs on. Ctrl/Y and
    `EXIT`: the exit handler's line with `00000980`.

## Where things stand

- The design is accepted. Subtasks 1 to 11 are done: every process
  with a command interpreter runs DCL in supervisor mode on the
  supervisor stack, process 1 of a single-user govax included,
  multitest's `TestMode210Oracle` holds govax to VMS 7.1's answers,
  and SECURITY.md's Survey 8 is the review. The author's hands-on
  check passed 2026-12-28. Subtask 12 (CALL and SPAWN with an image
  stopped) came after it, and its checks are at the end of the list
  above. The branch `phase-210-plan` was merged into main 2026-12-28,
  at the author's word, after subtask 12's full run of the tests
  passed (134 packages).
- `TestBrowserReconnect`'s Chrome that didn't start (FLAKY-TESTS.md)
  is no part of this phase, and is open.
- F1 is closed in its final form (Decision 3): the shim asks the PSL.
- Process 1 of a single-user govax keeps three things of its own. Its
  LIB$PAUSE reads the Ctrl/Y level from Go with no CHMS. Its change
  mode handler is three instructions that RUN writes. RUN from kernel
  mode, before the microkernel has initialized, still calls the image
  from a frame of the console's on the kernel stack.
- CALL's other argument forms (`%REF`, `%DESCR`, `%ADDR`) and the
  debugger's wording for an undefined name (`%DEBUG-E-NOSYMBOL`) are
  Phase 42's Future features still. The call levels that SET SCOPE
  and the register paths know end at a called routine's frame: only
  SHOW CALLS shows the program beneath it.
- RUN/DEBUG of a /DEBUG-linked image copied from the host to a volume
  ran with no debugger (the log's last item for subtask 12). Fixed
  2026-12-28 (the log's last entry).
- RUN's driver (the few instructions that call the image and then
  `$EXIT`) was in S0. It is in each process's own P1 since 2026-12-28
  (the log's last entry), at `7FFEDC00`.
- The probe has run (2026-12-28), and its answers are in
  `testdata/mode210/vax` and the README there. The oracle holds govax
  to them, but for five listed differences. Unconfirmed still: which
  two ASTs VMS's DCL has outstanding at its prompt (ASTCNT 48 of 50),
  that the supervisor stack reaches down to the executive stack's
  first pointer (the book's layout, 32 pages on 7.1), what the three
  pages between it and the vector are, which instruction of `$EXIT`
  leaves the T bit clear for the exit handlers (T1: 7 traps on VMS, 2
  at govax, whose `$EXIT` is one instruction and clears the bit), what
  `$CANEXH` answers for a handler that `$EXIT` has already taken, and
  that a return from the frame an image was started on is an exit with
  R0.
- `callerMode` is the one way that `corevms` reads a caller's mode. A
  new service uses it, so that the census sees it.
