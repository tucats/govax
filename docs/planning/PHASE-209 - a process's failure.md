# Phase 209 — A process's failure is its own

**Status:** opened 2026-12-27 from a bug report, and done 2026-12-28,
with the author's hands-on check ("A hands-on check" below). The
author reviewed the plan on 2026-12-27 and accepted Decisions 4 to 7 and
the four questions.

## Goal

Nothing that an unprivileged program does to itself stops the system.
A program that writes over its own stack, jumps into the middle of a
system service vector, or hands a service memory that isn't there loses
its own image, as on VMS. The other processes, and in a multiuser
system the other users, go on.

## Non-goals

- Kernel mode. A process with `CMKRNL` can still halt govax (SECURITY.md,
  S1-15, accepted).
- Protecting a program from itself. The user stack stays writable by the
  program that owns it.
- A machine check or a failure of govax's own (a Go panic outside any
  process's service, an I/O error on the page file). Those remain system
  failures.

## The report (2026-12-27, build 1.3-1885)

A PL/I program asked `LIB$GET_VM` for 12,000,000 bytes, which failed
(`LIB$_INSVIRMEM`, 1409556). The program reported the status and then
used the pointer anyway, storing 127 in each of 12,000,000 bytes. Most
runs ended as expected:

```text
%PLI-F-ERROR, PL/I ERROR condition
-PLI-W-VAXCOND, PL/I VAXCONDITION condition, value 0000000C
%SYSTEM-F-ACCVIO, access violation, reason mask=04, virtual address=00008129, PC=00000864, PSL=03C000A0
```

Some runs took the whole multiuser system down instead:

```text
%PLI-F-ERROR, PL/I ERROR condition
%SYSTEM-S-HALT, cpu halted at PC = 7FFEDF44 in process 00000302
%SYSTEM-F-OPCDEC, opcode reserved to Digital fault at PC=7F7F7F81, PSL=03C00000
  Improperly handled condition, image exit forced.
...
govax: the system has failed: GOVAX-S-HALTED, CPU halted
```

The author asked three questions. Is critical memory open to user-mode
writes? Is the unwind after the access violation at fault? Why does an
OPCDEC stop govax at all?

## Survey (2026-12-27)

### Where the pointer came from

`LIB$GET_VM` leaves its `base-address` argument alone when it fails, as
it does on VMS. The pointer `P` is an automatic variable that the
program never set, at `-12(FP)` in the frame of `TEST`. It holds
whatever an earlier use of the stack left in that longword. Two values
were seen:

| Value of `P` | What it is | Result |
| --- | --- | --- |
| `00008128` | An address in the image's read-only memory | The first store faults. The run ends with the traceback, as in the first listing. |
| `7FDFFFE8` | A saved frame pointer, the address of the call frame that the image was started on | The stores succeed. They write over the top of the user stack. |

The second value is 32 bytes above the frame of `TEST`. In the debugger,
just before the loop:

```text
FP = 7FDFFFC8
7FDFFFBC:  7FDFFFE8     P, never set
7FDFFFC8:  00005928     TEST's frame: its handler, PLIG$MAIN_HANDLER
7FDFFFD4:  7FDFFFE8     saved FP
7FDFFFE8:  80029720     the image's outermost frame: the traceback handler
7FDFFFF4:  FFFFDEAF     saved FP, the sentinel
7FDFFFF8:  FFFFDEAF     saved PC, the sentinel
```

A process's user stack isn't cleared between images, so the value in
that longword depends on what the process ran before. That is why the
failure came and went.

### No protection was broken

The loop wrote from `7FDFFFE9` upwards. Everything that it changed
belongs to the program:

- The rest of the user stack, to its top at `7FE00000`.
- With paging off, the pages from `7FE00000` to `7FFEDDFF`. These are
  demand-zero pages of the process's own P1, which govax keeps nothing
  in. With paging on they don't exist, and the first store past the
  stack's top faults.

A MACRO probe that writes upwards from `7FE00000` faults at `7FFEDE00`,
the first byte of the system service vector, which user mode can't
write. So the first answer is no. Nothing of the system's was written.
The damage was to the program's own call frames, and on VMS the same
program does the same damage to itself.

### What failed: image exit read the user stack

govax starts an image on a call frame whose saved FP and PC are a
sentinel (`cpu.SentinelReturn`). The frame is on the image's own stack.
When the image ended, `cpu.Engine.exitImage` followed the saved frame
pointers from FP until it found that frame, and executed its RET. When
it found no such frame, it returned `ErrHalted`. Its comment said why:
a program that START ran has no frame to return to.

Every way that an image ends comes through `exitImage`:

| The image ends by | Path |
| --- | --- |
| `$EXIT`, or the outermost RET | `emulXfcP1Vector` |
| The catch-all handler ("Improperly handled condition, image exit forced") | `$EXIT`, as above |
| An exception with no user stack left to report it on | `HandleFault`, `lastChanceExit` |
| The CLI ending an image at Ctrl/Y | the shim's XFC |

The program had written `7F` over the sentinel frame. Each ending
therefore found nothing and halted the CPU. In single-user govax that
is a HALT message and an image left active. In a multiuser system the
system loop treats a HALT as a system failure (`dclshell.RunSystem`),
and every session is lost.

So the second answer is partly yes. The condition handling behaved, up
to the point where the image had to end. The third answer is that the
OPCDEC was not what stopped govax. It was one more symptom. A handler
address of `7F7F7F7F` was called, the page there held zeros, and a zero
byte is HALT, which user mode may not execute. The halt that mattered
came afterwards, at `7FFEDF44`, which is `SYS$EXIT`'s XFC.

The smallest program that did it has three instructions, and needs no
privilege:

```text
        CLRL    FP
        PUSHL   #1
        CALLS   #1,G^SYS$EXIT
```

### The same class, a second way: a service's Go error

While probing the neighbours of the first fault, a second one turned up.
One instruction is enough:

```text
        JMP     G^SYS$SRCHANDLER
```

```text
the system stopped: rtl: SYS$SRCHANDLER reached at SP 7FDFFFAC with no condition being dispatched there
```

`serviceSysSrchandler` returns a Go error when it is reached with no
condition being dispatched. The engine passes on any error that isn't a
fault (`cpu.Engine.raise`), and the system loop fails on any error that
it doesn't know. `corevms` alone has about 27 returns of this kind
(`fmt.Errorf("rtl: ...")`), in condition dispatch, `$UNWIND`, AST
delivery, and `LIB$SIGNAL`. Each is written as "this can't happen", and
each depends on memory or registers that the program controls. A panic
inside a JSB shim is recovered into an error of the same kind
(`callJSB`, `LIB_PANIC`).

Two of them were probed and are harmless today: `LIB$SIGNAL` and
`LIB$STOP` with a caller's frame that can't be read end in an access
violation, as they should. The rest have not been probed one by one.

### A third finding: a handler that can't be called

When a frame's handler address is one that can't be called (its entry
mask can't be read), the fault is raised at `SYS$SRCHANDLER`'s XFC with
FP still the faulting procedure's. The new condition's search starts
from that frame again. It finds the same handlers, reaches the same bad
one, and faults again, until the user stack is used up. Each round
leaves 56 bytes of signal arrays behind.

With the report's program in single-user govax that was 37,436 rounds.
Each printed PL/I's two lines of ERROR message, 74,872 lines in all,
before the image ended.

VMS passes over the frames that an earlier search has examined when a
condition is raised during a search ("multiply active signals",
Internals book, 4.3.3). govax does so for a condition raised inside a
handler (`pastSearchedFrames`), which it recognizes by the handler's
call frame. Here there is no such frame, since the call itself failed.
What VMS does at this exact point is not confirmed. The expected end is
the last chance handler's "Improperly handled condition" report.

### Not yet surveyed

- A `ConsoleHandlerFault` in a process other than process 1: an
  exception that `DispatchException` declines (no condition value, the
  interrupt stack, no `SYS$SRCHANDLER` stub). `ReportStop` passes it to
  the console's own search, which was written for process 1.
- The run-time libraries' shims in `librtl` and the others, for Go
  errors of the same kind.
- The debugger's paths that stop on `ErrConsoleCallReturned`
  (`debugger/image.go`, `process_target.go`, `runcontrol.go`).

## Decisions

### Made in subtask 1

1. **An image ends without its frame.** `exitImage` still looks for the
   frame and returns from it when it can. When the frame is gone, or its
   RET can't be carried out, the engine asks its services whether an
   image is running that can be ended anyway (`cpu.ImageEnder`). If so,
   the image ends with `ErrConsoleCallReturned`, FP and PC as the RET
   would have left them.
2. **Whoever starts an image keeps what it needs.** The CLI of a
   subprocess, which is every session of a multiuser system, kept FP and
   AP from before the image's call and now keeps SP too
   (`dclshell.endCLIImage`). Process 1 already kept the stack pointer
   that RUN called the image with (`restoreImageStack`). A process with
   no CLI is deleted when its image ends.
3. **START is unchanged.** A program that the console's START ran, with
   no image active, still halts at `$EXIT`. `EndImageWithoutFrame`
   reports false for it.

### Accepted by the author, 2026-12-27

4. **A Go error in a process's service ends that process's image, not
   the system.** VMS draws the same line. A bugcheck in user or
   supervisor mode is not fatal to the system: the image ends with
   `SS$_BUGCHECK`. A bugcheck in kernel or executive mode is fatal.
   The barrier goes where every step passes (`machine.StepMachine`). An
   error that isn't one of the engine's known stops, raised while a
   process's code runs in user or supervisor mode, ends the image with
   `SS$_BUGCHECK`. The Go error's text goes to the operator and the host
   log, never to the user, as Phase 207's host diagnostics do.
   It closes the whole class, the returns not yet probed included.
   The Internals book describes the VMS rule (8.2.2.1): a fatal bugcheck
   from user or supervisor mode ends the image with `SS$_BUGCHECK`, the
   CLI takes the next command, a process that runs a single image is
   deleted, and such a bugcheck never shuts the system down.
5. **In single-user govax, process 1 keeps today's behavior** for such
   an error: the run stops and the console shows the text. A developer
   at the console wants to see it.
6. **The known cases get VMS's answer of their own** rather than the
   barrier's, where one is known. `SYS$SRCHANDLER` with nothing being
   dispatched, and condition arrays that can no longer be read or
   written, become the last chance handler's exit. The barrier is for
   what is left.
7. **A handler that can't be called** ends the frame search, and the
   last chance handler acts, as for a frame that can't be read. Logged
   as unconfirmed against VMS until a probe says otherwise.

### Made in subtask 2

8. **The barrier is in `machine.StepMachine`**, which every run loop
   steps through, after the engine has returned. An error counts as a
   failure when the CPU is in user or supervisor mode, off the interrupt
   stack, the process is not process 1, and the error is not one of the
   engine's own stops (`engineStop`: an image's end, a halt, the
   attention key, a limit, a fault breakpoint, an exception with no
   handler in the vectors, nothing computable).
9. **A halt that a service asked for is a failure in a multiuser
   system.** `SYS$CLI` asks the machine to halt for a request that it
   doesn't know. HALT and the XFC halts already fault outside kernel
   mode there (S1-2), so a halt that arrives from an outer mode can only
   be a service's. Single-user govax still halts.
10. **No exit handlers.** VMS calls `$EXIT`, which runs them. govax ends
    the image without them, as it does for an exception that has no
    stack to be reported on. What failed may be the state that calling
    them needs.
11. **The status is not marked as shown.** The user sees the VMS text,
    `%SYSTEM-F-BUGCHECK, internal consistency failure`, from DCL.
12. **The operator's report is a host report** (Phase 207's channel):
    the console and `govax-host.log`, never OPCOM or another terminal.
    It is `%GOVAX-E-PROCFAIL`, a reason line with the outcome and the
    mode, and the Go error on a `-GOVAX-I-CAUSE` line.
13. **One kind of failure of one user is reported once in five
    minutes.** The kind is the cause with its numbers left out, so the
    same failure at another stack pointer is the same kind. A user who
    has had eight kinds reported has any further kind counted together.
    A program in a loop can fill neither the console nor the reporter's
    memory.

### Made in subtask 3

14. **An error in the search goes to the last chance handler**, as VMS
    7.1 does it (`testdata/cond209`), which confirms Decision 7 and
    settles Decision 6. An exception at `SYS$SRCHANDLER` itself is such
    an error: the call of a handler whose address can't be read. No
    frame is searched for it. The last chance vector's handler is
    called, its answer ignored, and the catch-all's action follows: the
    access violation's message, the dump, the image's end with its exit
    handlers run. `SYS$SRCHANDLER` reached with no dispatch at the stack
    pointer signals the same access violation, address 0.
15. **The dispatcher's other returns carry their fault.** A condition's
    arrays that can't be read or written any more are an access
    violation at `SYS$SRCHANDLER`, so Decision 14 covers them. No stack
    left for `$EXIT`'s argument list, or for LIB$SIGNAL's arrays, ends
    the image as no stack to report a condition does (`lastChanceExit`).
16. **A signal array is read by a bounded count.** A handler can store
    any count; more than 256 longwords, or fewer than 3, is an array the
    catch-all can't use, and an error in the search.
17. **`SYS$CLI`'s unknown request is answered `CLI$_INVREQTYP`**, where
    it had asked the machine to halt. No service asks for a halt now.
18. **The barrier's tests make a service fail** (`System.ReplaceService`),
    since no program is known to reach one of govax's own errors now.
19. **The oracle runs with paging on and with it off.** VMS's stack
    grows to any P1 address below it; govax's does with paging on, and
    there every case matches. With paging off two cases differ, by
    design, and the test says how.

### Made in subtask 4

20. **A debugged process's failure reaches its session as the image's
    end.** A process's debugger session is told of each step's result
    before the barrier sees it, and had shown the user the Go text. The
    barrier acts first (`debuggedFailure`): the image is ended with
    `SS$_BUGCHECK`, the operator told, and the session shown the exit
    status.
21. **The libraries' errors stay with the barrier.** A library routine
    signals a memory error on its arguments as `SS$_ACCVIO`
    (`librtl`'s `memoryFault`); any other Go error is govax's own. They
    weren't read one by one: about a hundred returns pass an error on.
    The barrier holds whichever a program can reach, and subtask 5's
    random test looks for them.

### Made in subtask 5

22. **Image rundown repairs the user stack.** On VMS the user stack is
    the image's: made at activation, deleted at rundown, with DCL on the
    supervisor stack (the Internals book's 16.2.1.3 and 21.1.1.3). In
    govax one user stack serves the CLI and every image, so a page that
    an image deleted (`$DELTVA`) or protected (`$SETPRT`) was still so
    for the CLI, whose next instruction faulted and took the session
    with it. Rundown makes deleted pages again and restores the
    protection and owner of the rest (`restoreUserStack`). Contents are
    left as they are.
23. **The CLI keeps a copy of its own frames.** The stub's call frame
    and argument list are at the top of the user stack, above the stack
    pointer that an image starts with, where the image's stores can
    reach them. The CLI copies them when it runs an image and writes
    them back when the image ends (`saveCLIFrames`, at most 512 bytes).
    Its registers are put back before rundown, since rundown's own
    steps read the argument pointer.
24. **The CLI clears the PSL's flags when an image ends.** The T bit
    left set made the stub's next instruction a trace trap with no
    handler; the trap enables and FPD are the image's too. The low
    byte, FPD, and TP are cleared (`machine.ImageClearedPSL`). Process
    1's RUN clears the same bits when it starts an image: there the T
    bit that one image left was a trace trap at the next one's first
    instruction.
25. **A search for a handler is done in parts.** A chain of frames that
    loops is searched without end on VMS, which ends a search only at a
    saved FP of 0 (4.3.2). govax's search is Go inside one instruction,
    so it stopped every process. It now passes at most 128 frames with
    no handler (`searchSlice`) in one execution of the XFC, keeps its
    place, and comes back (`Environment.Again`: `ErrWait` with no wait
    and no yield). The process computes, the scheduler takes its
    quantum from it, and Ctrl/Y gets in. Yielding at each part was
    tried first and dropped: it made a deep search slow for no reason
    and gave the looping process less than its share to be stopped in.
26. **`$UNWIND` counts frames to a limit.** Its list of frames is
    govax's memory. A depth of 2^31 around a looped chain would have
    used all of the host's. More than 4,194,304 frames
    (`maxUnwindFrames`) is SS$_INSFRAME, before anything is unwound.
27. **An AST ends by REI's rules.** The saved PSL in an AST's frame is
    the program's to write, and the exit loaded it as it came but for
    the mode. IPL 31 from a user's program shut out its ASTs, and at the
    process's next turn LDPCTX refused the PSL, which stopped the
    system ("corevms: loading process"). The exit asks `cpu.REIAllows`,
    REI's own rule, and a refused PSL is a reserved operand fault.
28. **DCL's Ctrl/Y AST isn't the image's to hold back.** It was a
    user-mode AST, so `$SETAST 0`, or an AST routine that never
    returned, made a program deaf to Ctrl/Y, and with Decision 25 a
    program could then search forever with only another process able to
    stop it. VMS's is a supervisor-mode AST. govax's still runs in user
    mode, where the stub is, by a supervisor-mode AST's rules
    (`astRequest.cli`, `cliActive`): not held back by user mode's
    switch or a running user-mode AST, ahead of user-mode ASTs, and
    holding them back while it runs. Making it a true supervisor-mode
    AST would mean running the stub in supervisor mode on the
    supervisor stack, and with it every service that DCL's commands
    call: a phase of its own.
29. **A context that can't be loaded is still the system's failure.**
    `switchTo`'s LDPCTX error stops the system. With Decision 27 no
    program is known to put such a PSL in its PCB, and the PCB is in
    system space; a guard there would hide a fault of govax's.
30. **The random test stops what doesn't end.** A random program may
    loop or wait forever, as a user's may. The test types Ctrl/Y and
    STOP at a program that is still running after 10 seconds, or as
    soon as every process waits with no timer pending, and logs the
    program's name. That the program could be stopped is part of what
    is tested. A session that didn't come back to its prompt is the
    failure.

## Questions for the author

All four were answered yes on 2026-12-27.

1. Decision 4: `SS$_BUGCHECK` as the image's status, with the text told
   only to the operator. Agreed?
2. Decision 5: should single-user process 1 keep the raw error at the
   console?
3. Decision 7 needs a probe on the simh VAX to confirm (a frame whose
   handler longword is an address in no-access memory, then a fault).
   Is that probe wanted in this phase?
4. This is a denial of service that any logged-in user could cause. It
   belongs in SECURITY.md as a survey (Survey 7, "what a program can do
   to stop the system"), with subtask 1's fault and the second one as
   its first findings. Agreed?

## Subtasks

1. **Image exit with a ruined stack**: `cpu.ImageEnder`, `exitImage`,
   the machine's `EndImageWithoutFrame`, the CLI's stack pointer; tests
   in cpu, dclshell (process 1), and multitest (a multiuser system).
   (done 2026-12-27)
2. **The barrier** (Decisions 4 and 5): a process's Go error ends its
   image; the operator's report. (done 2026-12-27)
3. **Condition dispatch's own cases** (Decisions 6 and 7):
   `SYS$SRCHANDLER` reached cold, arrays that can't be read or written,
   a handler that can't be called. The probe `testdata/cond209`, run by
   the author on VMS 7.1, and its oracle. (done 2026-12-27)
4. **The rest of the survey**: `ConsoleHandlerFault` in another process,
   the libraries' shims, the debugger's stops; each of corevms's "can't
   happen" returns either reached by a test or shown unreachable.
   (done 2026-12-27; "The rest of the survey" below)
5. **A random test**: programs that damage their own stack and registers
   at random and then exit, fault, signal, or unwind, run in a multiuser
   system that must stay up. (done 2026-12-28; six faults found and
   fixed, Decisions 22 to 28)
6. **Documents and the close-out**: SECURITY.md's survey, 
   VAX-VMS-INTERNALS.md (how an image ends), CLAUDE.md, PLAN.md.
   (done 2026-12-28)

## The rest of the survey (subtask 4)

Every route by which an error from stepping a process is judged, and
what a program can make of it:

| Route | Finding |
| ----- | ------- |
| `Engine.Step`'s error in `StepMachine` | The barrier (subtask 2). |
| The same, for a process under its own debugger | Went to the session first, which showed the user the text; a halt was reported as the machine's. Fixed (Decision 20). |
| `ConsoleHandlerFault`, the console's own handler search (`machine/chf.go`) | Raised only when `DispatchException` declines. Every exception that the engine raises in user mode has a condition value, and a dispatch that can't be laid out in user mode ends the image (`lastChanceExit`). So it is reached from inner modes and the interrupt stack only, where a failure is the system's. Sound. |
| `ErrUnhandledVector`, `ErrNoExceptionHandler` | The same: the SCB's vectors are the system's. Sound. |
| `BeginStep`: the scheduler (`System.Schedule`, `switchTo`) | Its errors are about PCBs and the process table, in system space. A process that can't be started is deleted (`startProcess`), which is no error. Sound, with one exception that subtask 5 found: a PSL that LDPCTX refuses reached a PCB from an AST's frame (Decision 27; Decision 29 for the route itself). |
| AST delivery (`enterASTMode`) | Its error carries the fault, raised as the process's access violation; with no stack, the image ends (`TestDispatchRuined209`'s XAST). VMS's condition is SS$_ASTFLT (DEVIATIONS.md). |
| A halt asked for by a service | None asks now (Decision 17); one that did would be the process's failure in a multiuser system (Decision 9). |
| A Go panic in a service or library routine | Recovered where the routine is called (`corevms`'s `callHandler`, `callJSB`), as an error, which the barrier takes. Host memory running out is not a panic and is fatal: counts read from a program's memory must be bounded (Decision 16; SECURITY.md's Survey 2). |
| The libraries' routines | Decision 21. |
| A routine that waits after calling the program back (`corevms/callback.go`, "can't wait after calling back") | A Go error; whether a program can arrange it wasn't settled. The barrier's. |

## Tests

- `cpu`: `TestImageExitWithoutFrame`, `TestImageExitFrameFoundNotAsked`,
  `TestImageExitFrameCannotReturn`.
- `dclshell`: `TestImageExitRuinedStackProcessOne`. Three programs end
  with their stacks ruined in process 1. Each leaves its own status, no
  active image, and the stack pointer where RUN had it, and a sound
  program runs after each.
- `multitest`: `TestImageExitRuinedStack`. Four programs in an
  unprivileged user's session of a multiuser system, with the operator
  logged in. The system stays up, both sessions go on, and the user logs
  out afterwards, although the CLI's own frame is on the stack that the
  programs wrote over.

Each of the last two fails without the fix, with the report's
`GOVAX-S-HALTED`.

Subtask 2:

- `hostdiag`: `TestProcessFailed` (the report's lines, the repeats
  counted, another user and another kind reported apart),
  `TestProcessFailedKinds` (500 causes that each name something new give
  nine reports), `TestFailureKind`.
- `multitest`: `TestProcessFailure209`. `JMP G^SYS$SRCHANDLER` and a
  `SYS$CLI` request that the service doesn't know each end with
  `%SYSTEM-F-BUGCHECK` at the user's terminal. The operator's console has
  one report for each, though the first ran four times, and the user is
  shown none of the Go text. `TestProcessFailure209Detached`: the same
  in a detached process, which is deleted.
- `dclshell`: `TestProcessFailure209SingleUser`. Process 1 shows the raw
  error and the next image runs. A subprocess that SPAWN made gets
  `SS$_BUGCHECK`.

Subtask 3:

- `multitest`: `TestCond209Oracle`. The probe run at govax and held to
  VMS's capture, with paging on (all 14 cases) and off (X3 and X4
  differ as expected). `TestDispatchRuined209`: seven programs that
  ruin the dispatcher's state on their own stacks (a signal array's
  count of -1 and of 0, the arrays' page made no-access, a jump into
  LIB$SIGNAL, LIB$ESTABLISH with a bad frame, an AST with no stack, an
  unwind of a thousand frames); each ends with a condition of its own,
  and the operator hears nothing. `TestImageExitRuinedStack`'s XFAULT
  now reports once.
- `corevms`: `TestSrchandler_noDispatch`,
  `TestSrchandler_handlerCannotBeCalled`,
  `TestSrchandler_searchErrorLastChance`,
  `TestServiceSysCliUnknownRequest`.

Subtask 4:

- `multitest`: `TestProcessFailure209Debugged`. Two images run under
  the debugger of the user's own process, one to its end and one
  stepped into its failure. Each session shows `%DEBUG-I-EXITSTATUS`
  with `SS$_BUGCHECK`, the user is shown none of the Go text, and the
  operator has both reports.

Subtask 5:

- `multitest`: `TestProcessAbuseRandom209`. Random MACRO programs, each
  made from its number alone (so a failure names a program that can be
  made again): a setup (a handler in the frame, an exit handler, a
  last chance or secondary handler, an AST, ASTs disabled), damage (the
  frame's longwords, runs of the stack, FP, AP, SP, the stack's pages
  protected or deleted, `$ADJSTK`), an ending (`$EXIT`, RET, a
  fault of each kind, LIB$SIGNAL and LIB$STOP, a jump into a service
  or a library, a privileged instruction, a change mode, an XFC, a call
  through a bad argument list, `$UNWIND`, a recursion), and a handler
  that answers at random and damages the signal and mechanism arrays,
  the frames, and the pages. An unprivileged user runs them one after
  another at a remote terminal, every fourth as a detached process too,
  with paging on and with it off. The system must stay up, each program
  must come back to the prompt, nothing of govax's own text may be
  shown, the operator must hear nothing, no process may be left, and a
  sound program must run afterwards. 80 programs by default, in about
  5 seconds. `GOVAX_ABUSE_SEED` and `GOVAX_ABUSE_RANDOM` choose others,
  and `GOVAX_ABUSE_KEEP` keeps the sources, the transcript, and the name
  of the program that is running.
- `multitest`: `TestImageDamage209`, the first five faults as programs
  written out, with paging on and off: the stack's page deleted and
  protected, a recursion to the stack's end, the stack written over to
  its top, the T bit, an unwind of 2^31 frames round a loop, a forged
  PSL in an AST's frame, and a fault after a fault. `TestSearchLoop209`:
  a search round a looped chain, during which the operator's commands
  are carried out, ended by Ctrl/Y and STOP. `TestControlYDeaf209`:
  three programs that are deaf to a user-mode AST, each interrupted and
  stopped, and one interrupted and continued to its own end.
- `corevms`: `TestSrchandler_frameLoop`, `TestUnwind_frameLoop`,
  `TestServiceSysClrastRefusesPSL`,
  `TestServiceSysClrastLowersButNeverRaises`, `TestCLIASTNotHeldBack`,
  `TestCLIASTOrder`.

## Documents updated

- SECURITY.md: Survey 7, Appendix H, "programs that damage their own
  process", findings S7-1 to S7-12 (nine fixed, one accepted, two
  informational), folded into sections 1.2, 2.2, and 7 and the index.
- VAX-VMS-INTERNALS.md: 7.7 (an AST's exit, the command interpreter's
  AST), 7.11 and 10.8 (what the CLI and rundown restore), 7.13 (keys
  held for a command), 10.1 and 10.4 (a failure, `Again`), 10.7 (errors
  in the search, chains that never end), and how an image ends.
- USERS-GUIDE.md: the host log's report of a failed process.
- DEVIATIONS.md: two entries of unconfirmed rules.
- FLAKY-TESTS.md: `TestDrivenConsoleKeys`, under "Fixed".
- CLAUDE.md and PLAN.md.

What Phase 209 added to USERS-GUIDE.md, VAX-VMS-INTERNALS.md, and
SECURITY.md was revised to `STYLE-GUIDE.md` in subtasks 5 and 6.

## A hands-on check

*(Done 2026-12-28: the author ran the check, and it went successfully.)*

What the tests can't reach is a person at a real terminal. Each of
these should take a minute:

1. In a multiuser system, as an unprivileged user over SSH or the web
   terminal, run the report's PL/I program several times. Each run
   should end with the ERROR message, one "Improperly handled
   condition" report or a traceback, and the next prompt. The
   operator's console should show nothing.
2. In the same session, run a program that calls `SYS$SETAST(0)` and
   then loops. Ctrl/Y should bring `Interrupt` and the prompt, and STOP
   should end the program. CONTINUE in place of STOP should let it
   loop on, and a second Ctrl/Y should work again.
3. At the console of single-user govax, type `RUN` of a program that
   loops and press Ctrl/Y as fast as you can after Return, several
   times. Each should bring `Interrupt` and the prompt.

## Progress log

- 2026-12-27: the report investigated. The pointer traced to a saved
  frame pointer left on the stack. The halt traced to `exitImage`, and
  reproduced in a multiuser system with three instructions. Subtask 1
  done as Decisions 1 to 3. The reported program now ends with
  `%X1000000C` (SS$_ACCVIO, its message marked as shown) in place of the
  halt. The second and third findings recorded, and this plan written.
- 2026-12-27: the author's review: Decisions 4 to 7 and the four
  questions accepted, and the phase to run from subtask to subtask.
- 2026-12-27: subtask 2 as Decisions 8 to 13. `machine/processfailure.go`
  (`processFailure`, `engineStop`), `hostdiag.Reporter.ProcessFailed`,
  `corevms.System.ReportProcessFailure`, `GOVAX_PROCFAIL`,
  `cpu.Engine.InstructionPC`. The second finding is closed: `JMP
  G^SYS$SRCHANDLER` ends its own image. USERS-GUIDE.md's host log
  section and VAX-VMS-INTERNALS.md's 10.1 describe it. The tutorial had
  said of such an error that it is "not something that a program can
  cause", which was the mistaken belief behind the whole class.
- 2026-12-27: subtask 3's probe written, `testdata/cond209` (its
  README has the cases): CD209, whose logging handler shows each call
  the search makes, for a handler that can't be called (H1 to H6), a
  saved FP that names no frame (F1), `$EXIT` on a stack written over
  (X1, X2, X4), `SYS$SRCHANDLER` reached cold (S01, S02), and the
  report's store through a pointer never set (X3). It ran at govax, 15
  cases; the README's dry run records what govax did. H6 shows the
  third finding from inside: after the call of the bad handler faults,
  govax's search for that fault starts from the same frame, so the
  frame's good handler is called again and again at depth 0. Waiting
  for the author's run on the simh VAX.
- 2026-12-27: the author ran the probe: 15 cases in under a minute.
  VMS doesn't start the search over. The call of a handler that can't
  be read is an access violation that goes straight to the last chance
  handler; so does `SYS$SRCHANDLER` reached cold. And X3, the report's
  own case, gave on VMS the very lines of the report: the opcode fault
  at PC 7F7F7F81 and "Improperly handled condition, image exit forced",
  because VMS's stack grows down to the handler's address and the page
  is zeros. Subtask 3 done as Decisions 14 to 19. The third finding is
  closed: the report's program writes its ERROR message once and one
  last chance report, where it had written 37,436. Found on the way: a
  handler could store a count in the signal array that made the
  catch-all read four billion longwords (Decision 16); and five more of
  the dispatcher's returns for what couldn't happen were a program's to
  reach (`TestDispatchRuined209`). DEVIATIONS.md has the unconfirmed
  rules.

- 2026-12-27: subtask 4, the rest of the survey, by reading each route
  an error takes (the table above) and by trying the cases at a
  multiuser system. One fault found and fixed: a failure in a process
  under its own debugger showed the user govax's text and told the
  operator nothing (Decision 20). The ruined-stack programs and the
  jump to `SYS$SRCHANDLER` were tried under the debugger too: the
  session breaks on the unhandled exception, and the system runs on.

- 2026-12-28: subtask 5, the random test (Decision 30; "Tests" has
  what it makes and checks). Its first runs found no way to the
  barrier and no halt. They found six other faults, each fixed before
  the next run, and each now a program of its own in
  `TestImageDamage209`, `TestSearchLoop209`, or `TestControlYDeaf209`:
  - A stack page that a program deleted or protected was still so for
    the CLI, and the session was lost (Decision 22).
  - With paging on, a program that wrote over the stack to its top
    ruined the CLI's argument list, which the shim reads (Decision 23).
  - The T bit left set ended the session with a trace trap in the
    CLI's stub (Decision 24). In process 1 it made the next RUN fail
    once.
  - A looped chain of frames froze the whole system, in Go, for as
    long as anyone waited: found as a test child at 100% of a CPU for
    seven minutes, and by the goroutine dump that a SIGQUIT gave
    (Decision 25). Reading `$UNWIND` for the same loop found its
    unbounded list (Decision 26).
  - "corevms: loading process 00000303: cpu: exception 0x18" stopped
    the system: a PSL of 3BDFFFFC, stored by a handler in what
    happened to be an AST's frame, loaded at the AST's exit and refused
    by LDPCTX at the next switch (Decision 27). This one stopped the
    system for everyone, the phase's own subject.
  - A program that had disabled its ASTs and then searched round a
    loop couldn't be interrupted (Decision 28).

  After the last fix, 4,800 programs at six seeds (5000, 100, 2000,
  13000, 17000, 21000; 400 with paging on and 400 with it off at each)
  ran clean, in about 50 seconds a seed; one or two programs in each
  800 run until the test's Ctrl/Y and STOP. The messages that looked
  wrong and weren't: `PC=!XL, PSL=!XL` after a status with no
  arguments is DCL showing a message's text with its FAO directives,
  as VMS's does. DEVIATIONS.md has the choices that no probe settles.

  Found by the subtask's full runs, and not the phase's subject:
  multitest's `TestDrivenConsoleKeys` stalled once, a Ctrl/Y typed
  with its command's line lost at single-user govax's driven console
  when DCL's goroutine was slow between arming its prompt's read and
  forgetting the last command's keys. Forced with a sleep, fixed
  (`beginPrompt`, `Terminal.LinesRead`), and recorded in
  FLAKY-TESTS.md.

- 2026-12-28: subtask 6. SECURITY.md's Survey 7 (Appendix H): the
  report's question answered first (no write reached memory that isn't
  the program's own, S7-12), then the nine faults by what they cost
  (five could stop or stall the system for everyone, four cost only
  the program's user), the one route accepted (S7-10), and what the
  barrier covers for the rest (S7-11). The guide's sections 1.2, 2.2,
  and 7 follow it. A style pass over the phase's additions to the
  user's guide and the tutorial: possessives, colon chains, "says" and
  "goes on", counts as digits. The phase is done but for the author's
  hands-on check.
- 2026-12-28: the author's hands-on check, which went successfully. The
  phase is finished.

## Where things stand

- Every subtask is done, and the author's hands-on check with them
  (2026-12-28).
- No program is known to reach one of govax's own errors now; the
  barrier of subtask 2 stands for those not found, the libraries'
  among them (Decision 21).
- DCL's Ctrl/Y AST runs in user mode by a supervisor-mode AST's rules
  (Decision 28). A CLI that ran in supervisor mode on the supervisor
  stack, as VMS's does, would make Decisions 22 to 24 and 28
  unnecessary: the user stack would be the image's alone. It is a
  phase of its own, and a candidate.
- Decision 23 is the subprocess CLI's alone. Process 1 of single-user
  govax runs an image from the console's own loop, with no stub on the
  user stack, and its RUN keeps the registers (subtask 1).
  `TestImageDamage209`'s programs were tried there by hand: each ends
  as it does in a subprocess and a sound program runs afterwards, once
  RUN cleared the PSL's flags (Decision 24; the T bit's case is in
  dclshell's `TestImageExitRuinedStackProcessOne`). The random test
  runs in a multiuser system only.
- A context that LDPCTX refuses still stops the system (Decision 29).
- Under the debugger, GO after the break on an error in the search
  continues the first condition, which a user can repeat by hand; what
  VMS's debugger does there is unconfirmed.
- Running out of host memory isn't a panic and can't be recovered. A
  count read from a program's memory that sizes an allocation is the
  way there (Decision 16 was one); subtask 5's random test is the
  search for more.
- Unconfirmed against VMS, in DEVIATIONS.md's two Phase 209 entries:
  the address reported for `SYS$SRCHANDLER` reached cold, the
  dispatcher's faults other than the call of a handler, a ruined
  count, SS$_ASTFLT, `SYS$CLI`'s status from DCL's own callback; the
  repaired stack's contents, a looped chain's unwind, the fault at an
  AST's exit, JPI$_ASTACT at the Ctrl/Y prompt.
