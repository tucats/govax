# Per-mode stacks after VMINIT

This note describes where VMINIT (INITIALIZE/MEMORY, `internal/machine/vminit.go`) puts the
stack of each VAX access mode, and why. It was written on 2026-09-28,
when the executive and supervisor stacks got their own protected pages.
Revisit it if a program needs more stack, if the layout moves (to P1, as
VMS has it), or if process 1's kernel stack's protection is tightened.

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
after it, and then lays out the
privileged stacks in S0 right after them, in this order (addresses
increasing):

| Region | Size | Protection | Initial stack pointer |
| --- | --- | --- | --- |
| Kernel stack | `/KSP` pages (STARTUP.COM asks for 20; grammar default 4) | `URKW` (S0's default) | `KSP` = its last longword |
| Guard page | 1 page | `NA` (no access) | — |
| Executive stack | `/ESP` pages, default **8** | `EW` | `ESP` = its last longword |
| Guard page | 1 page | `NA` | — |
| Supervisor stack | `/SSP` pages, default **8** | `SW` | `SSP` = its last longword |
| Interrupt stack | `/ISP` pages (default 4) | `URKW` (S0's default) | `ISP` = its last longword |

The user stack is in P1 (`USP` = `0x7FE00000`), demand-paged, `UW`.

Every one of these stacks, the interrupt stack included, is an S0
virtual address, used with memory management on. (Until 2026-11-11 the
interrupt stack was addressed physically: taking it turned `MAPEN` off,
and leaving it for any other stack turned `MAPEN` on, which no VAX does;
Phase 92 made `MAPEN` change only by `MTPR`.)

Stacks grow down, so each guard page sits just below its stack. A push
past the bottom of the executive or supervisor stack lands on the guard
page and takes an access-violation fault, instead of silently writing the
top of the stack below.

The default of 8 pages applies both to the VMINIT command (the `/ESP` and
`/SSP` qualifiers in `internal/bootdata/files/console.dcl` default to 8)
and to Go callers of `Console.VMInit` passing 0 pages (the constant
`defaultModeStackPages`).

## Other processes' stacks (Phase 43)

VMINIT's stacks are process 1's (the console's). Every other process gets
its own kernel, executive, and supervisor stacks, because a process
switched out in the middle of a system service leaves its frames on its
own kernel stack. `corevms.System.BuildStacks`
(`internal/corevms/stacks.go`) takes them from the S0 pool
(`corevms/s0pool.go`) as one run, laid out as VMINIT lays process 1's:

| Region | Size | Protection |
| --- | --- | --- |
| Kernel stack | 4 pages | `KW` |
| Guard page | 1 page | `NA` |
| Executive stack | 8 pages | `EW` |
| Guard page | 1 page | `NA` |
| Supervisor stack | 8 pages | `SW` |

That is 22 pages: the sizes are INITIALIZE/MEMORY's defaults
(`corevms`'s `newKernelStackPages` and `newModeStackPages`), whatever
process 1's were given; STARTUP.COM's 20-page kernel stack is process
1's alone. The process's user stack is in
its own P1, with the same top as process 1's (`corevms.UserStackTop`,
`0x7FE00000`): P1 is private, so the same address names a different page
in each process. **The interrupt stack is shared**: interrupts belong to
no process.

A new process's kernel stack is kernel-only (`KW`), as VMS's is, unlike
process 1's (below). S0 is shared by every process, so a kernel stack
that user mode could read would show one process's kernel frames to
every other, and only process 1 needs to read its own: the console
builds its CALL frame there, while every other process starts its image
from its user stack.

Each process also has a pool page for its hardware PCB (the 96 bytes
`LDPCTX` loads its registers from), kernel-only (`KW`), which PCBB names
by physical address. Process 1 gets its PCB page the first time it needs
one (`System.EnsurePCB`), since VMINIT's layout has no room for it.

When the pool hands pages out again, `AllocateS0` puts their protection
back to `URKW`, so a freed stack's guard pages don't follow its pages to
their next owner.

## Why

Before this change, the executive and supervisor stacks were in S0 but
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
- **S0, not P1.** VMS keeps each process's inner-mode stacks in P1 space
  (per process). govax puts them in S0, process 1's where VMINIT lays
  them out and other processes' in the S0 pool, which VMINIT maps
  eagerly, so they never page-fault.

## Where it's tested

- `internal/machine/vminit_test.go`: `TestVMInit_modeStacks` (the default
  sizes, each page's protection, the guard pages, and which modes can
  write each stack) and `TestVMInit_modeStackSizes` (explicit sizes).
- `internal/dcl/parse_test.go`: the grammar's defaults.
- `internal/console/stacks_test.go`: another process's stacks
  (`TestBuildStacks`: layout, protections, pointers, the PCB page, and
  protections reset when the pool reuses the pages), process 1's PCB
  page, and a new process's initial PCB.
- `testdata/asm/cmkrnl.asm` runs a `$CMEXEC` routine on VMINIT's own
  executive stack, with memory management on.
