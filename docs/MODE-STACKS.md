# Per-mode stacks after VMINIT

This note describes where VMINIT (INITIALIZE/MEMORY, `internal/machine/vminit.go`) puts the
stack of each VAX access mode, and why. It was written on 2026-09-28,
when the executive and supervisor stacks got their own protected pages,
and revised on 2026-12-28, when the supervisor stack moved to P1, where
VMS has it (`planning/PHASE-210 - DCL in supervisor mode.md`).
Revisit it if a program needs more stack, if the kernel and executive
stacks move to P1 too, or if process 1's kernel stack's protection is
tightened.

## Background

The VAX has a separate stack for each access mode (kernel, executive,
supervisor, user) and one for interrupts. The stack pointer of every mode
the CPU isn't running in is kept in a processor register: `KSP`, `ESP`,
`SSP`, `USP`, and `ISP`. When the CPU changes mode (`CHMx`, `REI`, an AST
delivered in another mode, `$CMKRNL`/`$CMEXEC`), it saves `SP` in the old
mode's register and loads the new mode's. So each mode's code needs a
stack that it may write under memory management. A page's protection code
says which modes may read and write it. `EW`, for instance, lets kernel
and executive mode write the page and no other mode touch it.

## The layout

VMINIT writes VMS V1's system service vector at S0's start (six pages;
`docs/planning/PHASE-72 - legacy images.md`), builds the page tables in S0 space
after it, and then lays out the kernel, executive, and interrupt
stacks in S0 right after them, in this order (addresses
increasing):

| Region | Size | Protection | Initial stack pointer |
| --- | --- | --- | --- |
| Kernel stack | `/KSP` pages (STARTUP.COM asks for 20; grammar default 4) | `URKW` (S0's default) | `KSP` = its last longword |
| Guard page | 1 page | `NA` (no access) | — |
| Executive stack | `/ESP` pages, default **8** | `EW` | `ESP` = its last longword |
| Interrupt stack | `/ISP` pages (default 4) | `URKW` (S0's default) | `ISP` = its last longword |

The other two stacks are in P1, the process's own region:

| Region | Where | Size | Protection, owner | Initial stack pointer |
| --- | --- | --- | --- | --- |
| Guard page | `7FFE9600` | 1 page | `KR`, kernel | — |
| Supervisor stack | `7FFE9800` to `7FFED800` | `/SSP` pages, default **32**, ending at `7FFED800` whatever the size | `URSW`, supervisor | `SSP` = `7FFED800`, its high end |
| User stack | below `7FE00000` | The image's (LINK's `STACK=`, 20 pages by default), growing as it is used | `UW`, user | `USP` = `7FE00000` |

The addresses and the size of the supervisor stack are VMS 7.1's (the
probe `testdata/mode210`, case P1). Both P1 stacks are demand-zero
pages, which take memory only when touched.

The kernel, executive, and interrupt stacks are S0 virtual addresses,
used with memory management on. (Until 2026-11-11 the
interrupt stack was addressed physically: taking it turned `MAPEN` off,
and leaving it for any other stack turned `MAPEN` on, which no VAX does;
Phase 92 made `MAPEN` change only by `MTPR`.)

Stacks grow down, so each guard page sits just below its stack. A push
past the bottom of the executive or supervisor stack lands on the guard
page and takes an access-violation fault, instead of silently writing the
top of the stack below.

The defaults apply both to the VMINIT command (the `/ESP` and `/SSP`
qualifiers in `internal/bootdata/files/console.dcl` default to 8 and 32)
and to Go callers of `Console.VMInit` passing 0 pages (the constants
`defaultModeStackPages` and `corevms.SupervisorStackPages`).

## The supervisor stack

The supervisor stack belongs to the command interpreter. DCL runs in
supervisor mode, on VMS and in govax, and the image that DCL runs is in
user mode. In a session or a subprocess, the few instructions that lead
to DCL run on this stack (`internal/dclshell/subcli.go`). The stack
pointer of the DCL command loop is 20 bytes below the high end of the
stack. The 5 longwords above that address hold the exit control block of
the DCL termination handler, and the Ctrl/Y AST of DCL is delivered
below it. A CHMS that the image executes pushes the frame of its trap at
the same place, for the change mode handler of DCL.

In process 1 of a single-user govax, DCL is the console, which is Go
code and needs no such instructions. Once the microkernel has
initialized, the CPU is in supervisor mode while the console reads
commands, and SP is the high end of this stack
(`internal/bootdata/files/kernel.asm`, `EXE$INITIALIZE`). A routine that
the CALL command of the console runs uses this stack. If an image is
stopped in the middle of its run, the routine uses the stack of the
image, and the image has its registers again when the routine returns
(`internal/machine/imagecall.go`). The trap of a CHMS from an image is
pushed here too, for the change mode handler that RUN declares
(`declareConsoleChangeMode`, `internal/machine/run.go`).

While an image runs in user mode on the user stack, the stack pointer of
DCL remains in `SSP`. Four properties of the stack follow from its
owner.

- **It is in P1, so each process has its own.** S0 is the same in
  every process, and a supervisor stack there could be reached by any
  process's supervisor-mode code. In P1 the same address names a
  different page in each process.
- **User mode can read it and can't change it.** The pages are `URSW`
  and belong to supervisor mode. A PTE records the mode that owns its
  page, and `$SETPRT`, `$CRETVA`, `$DELTVA`, and a section mapped over a
  page refuse, with SS$_PAGOWNVIO, a page that a more privileged mode
  owns than the mode they are asked for. VMS 7.1 answers the same
  (`testdata/mode210`, case S1).
- **It outlives every image.** Image rundown deletes P1 below the user
  stack's top, `7FE00000`, and nothing above it.
- **A search for a condition handler does not leave it.** A condition
  that is raised in supervisor mode is offered only to the handlers in
  frames on this stack. The search does not follow a saved FP into the
  user stack, so a handler of the image is never called in supervisor
  mode.

The guard page below it may be read by kernel mode only and belongs to
kernel mode. It is a page that exists. With paging on, a page of P1 that
was never created has the all-zero PTE, which `$CRETVA` from user mode
may replace with a page of the program's own; a guard like that would
be none. On VMS the page below the supervisor stack is the executive
stack's last, which supervisor mode can't write either.

The pages of a supervisor stack are part of the address space from its
start: `corevms.InitialPTE` gives them their PTEs when VMINIT writes
process 1's P1 table and when `BuildAddressSpace` writes any other
process's (`corevms/regions.go`, "The supervisor stack"). They are not
charged against the paging file quota. With paging on, a page of the
stack joins the working set when it is first touched, like any page.

A P1 table too small to reach `7FFE9600` (fewer than 181 pages, which
only tests of bare machines ask for) leaves `SSP` pointing at no page,
as a table of fewer than 4,097 pages leaves `USP`. Such a machine can't
run supervisor-mode code that uses its stack.

## Other processes' stacks (Phase 43)

VMINIT's stacks are process 1's (the console's). Every other process gets
its own kernel and executive stacks, because a process
switched out in the middle of a system service leaves its frames on its
own kernel stack. `corevms.System.BuildStacks`
(`internal/corevms/stacks.go`) takes them from the S0 pool
(`corevms/s0pool.go`) as one run, laid out as VMINIT lays process 1's:

| Region | Size | Protection |
| --- | --- | --- |
| Kernel stack | 4 pages | `KW` |
| Guard page | 1 page | `NA` |
| Executive stack | 8 pages | `EW` |

That is 13 pages: the sizes are INITIALIZE/MEMORY's defaults
(`corevms`'s `newKernelStackPages` and `newModeStackPages`), whatever
process 1's were given; STARTUP.COM's 20-page kernel stack is process
1's alone. The process's supervisor stack and user stack are in
its own P1, at the same addresses as process 1's
(`corevms.SupervisorStackTop`, `0x7FFED800`, and `corevms.UserStackTop`,
`0x7FE00000`): P1 is private, so the same address names a different page
in each process. Its supervisor stack is always 32 pages. **The interrupt
stack is shared**: interrupts belong to no process.

A new process's kernel stack is kernel-only (`KW`), as VMS's is, unlike
process 1's (below). S0 is shared by every process, so a kernel stack
that user mode could read would show one process's kernel frames to
every other, and only process 1 needs to read its own: the console
builds its CALL frame there, while every other process starts its image
from its user stack.

In a process that runs DCL, both stack pointers return to their initial
values each time an image ends (`corevms.ResumeInterpreter`). An image
can end while one of its routines runs in kernel or executive mode, for
example when its debugger ends it. The frames of that routine are then
abandoned, and the next image starts with both stacks empty.

Each process also has a pool page for its hardware PCB (the 96 bytes
`LDPCTX` loads its registers from), kernel-only (`KW`), which PCBB names
by physical address. Process 1 gets its PCB page the first time it needs
one (`System.EnsurePCB`), since VMINIT's layout has no room for it.

When the pool hands pages out again, `AllocateS0` puts their protection
back to `URKW`, so a freed stack's guard pages don't follow its pages to
their next owner.

## Why

Before the change of 2026-09-28, the executive and supervisor stacks were in S0 but
had S0's default protection, `URKW`: every mode could read them, but only
kernel mode could write them. So any executive- or supervisor-mode code
faulted on its first push once memory management was on. `$CMEXEC`'s
routine was the first to hit this (docs/planning/PHASE-26 - more system services.md subtask 26), and its
fixture had to set up a stack of its own. Also, a Go caller passing 0
pages for them (as most tests did) put `ESP` and `SSP` at the kernel
stack's own top, so the modes would have shared one stack.

## Deliberately unchanged

- **Process 1's kernel stack keeps `URKW`.** The console's CALL, RUN, and the
  acceptance tests build the frame that calls a program on the kernel
  stack. A program that drops to user mode (with `REI`) and then returns
  from its main routine executes that final `RET` in user mode, reading
  the frame, which needs user read access. `KW` would be the VMS
  protection; changing it needs the console to build that frame
  somewhere user mode can read, or to return differently.
- **No guard page below the kernel or interrupt stack.** The C source
  (`console_vminit.c`) installs `PTE$K_NONE` guard pages below each
  privileged stack through its `setpte` mini-parser; govax now does so
  for the executive and supervisor stacks only. A kernel stack overflow
  still runs into the page tables below it.
- **The kernel and executive stacks in S0, not P1.** VMS keeps every
  per-process stack in P1. govax keeps these two in S0, process 1's
  where VMINIT lays them out and other processes' in the S0 pool, which
  VMINIT maps eagerly, so they never page-fault. Only kernel- and
  executive-mode code can write them, and at govax that code is the
  microkernel's and Go's. The supervisor stack is different: it is the
  stack of code that runs for a user, so it is in P1.

## Where it's tested

- `internal/machine/vminit_test.go`: `TestVMInit_modeStacks` (the default
  sizes, each page's protection and owner, the guard pages, and which
  modes can read and write each stack) and `TestVMInit_modeStackSizes`
  (explicit sizes, and a supervisor stack too large for P1).
- `internal/dcl/parse_test.go`: the grammar's defaults.
- `internal/console/stacks_test.go`: another process's stacks
  (`TestBuildStacks`: layout, protections, pointers, the PCB page, and
  protections reset when the pool reuses the pages), process 1's PCB
  page, a new process's initial PCB, and `TestSupervisorStackInP1`
  (process 1's supervisor stack and a new process's, with paging on and
  off: the PTEs, two stacks at one address, each mode's access, and the
  three services' refusals).
- `internal/console/memconfig_test.go`: `vax.memory.ssp` sizes process
  1's supervisor stack.
- `internal/multitest/mode210oracle_test.go`: `TestMode210Oracle`. In
  case S1 of the probe, a program in user mode asks the questions of the
  stack that VMS 7.1 answered, and govax must answer the same.
- `internal/console/mode210_test.go`: `TestConsoleSupervisor210`. The
  console of a single-user govax is in supervisor mode at the high end of
  the supervisor stack, before and after each image, and the image runs
  in user mode on the user stack.
- `testdata/asm/cmkrnl.asm` runs a `$CMEXEC` routine on VMINIT's own
  executive stack, with memory management on.
