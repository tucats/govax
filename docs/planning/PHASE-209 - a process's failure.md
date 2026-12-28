# Phase 209 — A process's failure is its own

**Status:** opened 2026-12-27 from a bug report. Subtask 1, the fix for
the report, is done. The rest is planned here and awaits the author's
review of the decisions.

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

### Proposed, for the author's review

4. **A Go error in a process's service ends that process's image, not
   the system.** VMS draws the same line. A bugcheck in user or
   supervisor mode is not fatal to the system: the image ends with
   `SS$_BUGCHECK`. A bugcheck in kernel or executive mode is fatal.
   The barrier goes where every step passes (`machine.StepMachine`). An
   error that isn't one of the engine's known stops, raised while a
   process's code runs in user or supervisor mode, ends the image with
   `SS$_BUGCHECK`. The Go error's text goes to the operator and the host
   log, never to the user, as Phase 207's host diagnostics do.
   *Recommended.* It closes the whole class, the returns not yet probed
   included.
5. **In single-user govax, process 1 keeps today's behavior** for such
   an error: the run stops and the console shows the text. A developer
   at the console wants to see it. *Recommended*, but the author may
   prefer one rule for both.
6. **The known cases get VMS's answer of their own** rather than the
   barrier's, where one is known. `SYS$SRCHANDLER` with nothing being
   dispatched, and condition arrays that can no longer be read or
   written, become the last chance handler's exit. The barrier is for
   what is left.
7. **A handler that can't be called** ends the frame search, and the
   last chance handler acts, as for a frame that can't be read. Logged
   as unconfirmed against VMS until a probe says otherwise.

## Questions for the author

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
   image; the operator's report.
3. **Condition dispatch's own cases** (Decisions 6 and 7):
   `SYS$SRCHANDLER` reached cold, arrays that can't be read or written,
   a handler that can't be called. A probe if the author wants one.
4. **The rest of the survey**: `ConsoleHandlerFault` in another process,
   the libraries' shims, the debugger's stops; each of corevms's "can't
   happen" returns either reached by a test or shown unreachable.
5. **A random test**: programs that damage their own stack and registers
   at random and then exit, fault, signal, or unwind, run in a multiuser
   system that must stay up.
6. **Documents and the close-out**: SECURITY.md's survey, 
   VAX-VMS-INTERNALS.md (how an image ends), CLAUDE.md, PLAN.md.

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

## Documents to update

SECURITY.md (a survey and its findings), VAX-VMS-INTERNALS.md if it
describes image exit by the frame, CLAUDE.md's phase list and the cpu
and corevms notes, PLAN.md's index and summary.

## Progress log

- 2026-12-27: the report investigated. The pointer traced to a saved
  frame pointer left on the stack. The halt traced to `exitImage`, and
  reproduced in a multiuser system with three instructions. Subtask 1
  done as Decisions 1 to 3. The reported program now ends with
  `%X1000000C` (SS$_ACCVIO, its message marked as shown) in place of the
  halt. The second and third findings recorded, and this plan written.

## Where things stand

- Subtask 1 is done. Subtasks 2 to 6 await the author's answers above.
- **Still open, and exploitable by any user of a multiuser system:**
  `JMP G^SYS$SRCHANDLER` stops the system (the second finding). Subtask
  2 or 3 closes it.
- The report's program still prints its ERROR message thousands of times
  before it ends (the third finding, subtask 3).
- Unconfirmed against VMS: what the search does about a handler that
  can't be called (Decision 7).
