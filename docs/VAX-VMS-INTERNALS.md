# Inside govax's VAX and VMS

## About this document

govax is a VAX computer and enough of the VAX/VMS operating system to run
real VMS programs, written in Go. This document explains how govax works
internally:

- how a VAX instruction is decoded and executed
- how a virtual address becomes a physical address
- how govax implements VMS paging, processes, I/O, and files
- how a program that runs on the emulated VAX reaches the VMS system
  services, which govax implements in Go and not in VAX code

The document is meant to be read in order, by a reader who may know little
about the VAX or about VMS. Section 1 is a primer on both, with enough
detail for the rest of the document. Section 2 describes the govax packages,
and section 3 describes the few structures at the center of the machine.
Each later section covers one subject, and the subjects are ordered from the
lowest layer up.

The document omits the user's side of the system: the DCL commands, command
procedures, the FORTRAN and PL/I compilers, MACRO, LINK, LIBRARY, BACKUP,
and the other utilities. Other documents cover those subjects:

- `docs/USERS-GUIDE.md`, the user's manual, covers the commands and the
  utilities.
- `docs/FORTRAN-INTERNALS.md` and `docs/PLI-INTERNALS.md` are tours of the
  two compilers.
- `docs/MACRO32-MANUAL.md` covers the MACRO-32 assembler.
- `docs/USING-TAPES.md` covers tapes as a user sees them.
- `docs/SCRIPTING.md` covers terminal scripts.
- `docs/SECURITY.md` covers how to run govax safely.

This document is about what a user-mode program depends on: the VAX that it
runs on and the VMS that it calls.

govax was built in phases, and each phase has a document in `docs/planning/`
(`PHASE-nn - topic.md`). A phase document records the goal of the phase,
what the work found, what was decided, and a dated log of the work.
`docs/planning/PLAN.md` indexes the phase documents and summarizes the
larger programs of work. Those documents are the history. This document
describes how something *is*, and the phase documents describe how it came
to be and what else was considered. Nothing in this document depends on
them.

This document uses the following conventions:

- Numbers written `^X1F` or `0x1F` are hexadecimal. The first form is the
  VMS notation, and the second is the Go notation.
- The sizes of data have their VAX names. A *longword* is 32 bits, a *word*
  is 16 bits, a *quadword* is 64 bits, and an *octaword* is 128 bits.
- Source files are named by their path under `internal/`, so `cpu/engine.go`
  is `internal/cpu/engine.go`.
- Code excerpts are shortened from the source. The source file has the
  complete code, with comments that often give more detail than this
  document does.

## Contents

- [1. A VAX and VMS in brief](#1-a-vax-and-vms-in-brief)
   - [1.1 The VAX](#11-the-vax)
   - [1.2 VMS](#12-vms)
- [2. The shape of govax](#2-the-shape-of-govax)
   - [2.1 The VAX](#21-the-vax)
   - [2.2 The VMS executive and file system](#22-the-vms-executive-and-file-system)
   - [2.3 The run-time libraries](#23-the-run-time-libraries)
   - [2.4 The machine and the console](#24-the-machine-and-the-console)
   - [2.5 The interfaces between layers](#25-the-interfaces-between-layers)
- [3. The central structures](#3-the-central-structures)
   - [3.1 `registers.CPU`: the state](#31-registerscpu-the-state)
   - [3.2 `vm.Memory`: physical memory and translation](#32-vmmemory-physical-memory-and-translation)
   - [3.3 `cpu.Engine`: the processor in motion](#33-cpuengine-the-processor-in-motion)
   - [3.4 `machine.Machine`: the machine as its operator sees it](#34-machinemachine-the-machine-as-its-operator-sees-it)
   - [3.5 `corevms.System` and `corevms.Environment`: VMS](#35-corevmssystem-and-corevmsenvironment-vms)
   - [3.6 The RMS session and the mount table](#36-the-rms-session-and-the-mount-table)
   - [3.7 The path of one instruction](#37-the-path-of-one-instruction)
- [4. The instruction set](#4-the-instruction-set)
   - [4.1 The instruction table](#41-the-instruction-table)
   - [4.2 Decoding: operand specifiers](#42-decoding-operand-specifiers)
   - [4.3 Executing](#43-executing)
   - [4.4 Events between instructions](#44-events-between-instructions)
   - [4.5 Exceptions: instructions that cannot finish](#45-exceptions-instructions-that-cannot-finish)
   - [4.6 Changing mode](#46-changing-mode)
   - [4.7 Fidelity to the VAX architecture](#47-fidelity-to-the-vax-architecture)
- [5. Memory: layout, translation, and faults](#5-memory-layout-translation-and-faults)
   - [5.1 Physical memory](#51-physical-memory)
   - [5.2 Page table entries](#52-page-table-entries)
   - [5.3 Translating an address](#53-translating-an-address)
   - [5.4 Fast translation: the TB, the STC, and the fetch window](#54-fast-translation-the-tb-the-stc-and-the-fetch-window)
   - [5.5 The layout that INITIALIZE/MEMORY builds](#55-the-layout-that-initializememory-builds)
   - [5.6 Process space: P0 and P1](#56-process-space-p0-and-p1)
   - [5.7 Invalid pages: the pager hook](#57-invalid-pages-the-pager-hook)
   - [5.8 Differences from VMS](#58-differences-from-vms)
- [6. VMS paging](#6-vms-paging)
   - [6.1 The paging switch](#61-the-paging-switch)
   - [6.2 The PFN database](#62-the-pfn-database)
   - [6.3 Working sets](#63-working-sets)
   - [6.4 A fault and an eviction](#64-a-fault-and-an-eviction)
   - [6.5 The modified page writer and the page file](#65-the-modified-page-writer-and-the-page-file)
   - [6.6 The reclaimer](#66-the-reclaimer)
   - [6.7 The paging file quota](#67-the-paging-file-quota)
   - [6.8 Global sections under the pager](#68-global-sections-under-the-pager)
   - [6.9 Reading more than one page](#69-reading-more-than-one-page)
   - [6.10 Mapped images](#610-mapped-images)
   - [6.11 Address space created on demand](#611-address-space-created-on-demand)
   - [6.12 Limits of govax paging](#612-limits-of-govax-paging)
- [7. Processes](#7-processes)
   - [7.1 Process 1 and the other processes](#71-process-1-and-the-other-processes)
   - [7.2 The process table and PIDs](#72-the-process-table-and-pids)
   - [7.3 The resources of a process](#73-the-resources-of-a-process)
   - [7.4 Switching the CPU](#74-switching-the-cpu)
   - [7.5 The scheduler](#75-the-scheduler)
   - [7.6 Waits](#76-waits)
   - [7.7 ASTs](#77-asts)
   - [7.8 Event flags, hibernation, timers, and suspension](#78-event-flags-hibernation-timers-and-suspension)
   - [7.9 Communication between processes](#79-communication-between-processes)
   - [7.10 Process creation and deletion](#710-process-creation-and-deletion)
   - [7.11 Processes that run DCL](#711-processes-that-run-dcl)
   - [7.12 The terminal and lending the CPU](#712-the-terminal-and-lending-the-cpu)
   - [7.13 Ctrl/C and Ctrl/Y](#713-ctrlc-and-ctrly)
   - [7.14 Privileges](#714-privileges)
   - [7.15 Accounts and logging in](#715-accounts-and-logging-in)
   - [7.16 Batch queues and jobs](#716-batch-queues-and-jobs)
   - [7.17 Interactive logins](#717-interactive-logins)
   - [7.18 A multiuser system](#718-a-multiuser-system)
   - [7.19 Logins over SSH](#719-logins-over-ssh)
   - [7.20 Logins from a browser](#720-logins-from-a-browser)
   - [7.21 Broadcasts and the operator](#721-broadcasts-and-the-operator)
   - [7.22 The debugger in a process](#722-the-debugger-in-a-process)
   - [7.23 Process quotas](#723-process-quotas)
   - [7.24 Differences from VMS](#724-differences-from-vms)
- [8. I/O](#8-io)
   - [8.1 Devices](#81-devices)
   - [8.2 Channels](#82-channels)
   - [8.3 `$QIO`](#83-qio)
   - [8.4 Completion](#84-completion)
   - [8.5 The drivers](#85-the-drivers)
   - [8.6 Direct paths to the console](#86-direct-paths-to-the-console)
   - [8.7 SYS$INPUT, SYS$OUTPUT, and the process-permanent files](#87-sysinput-sysoutput-and-the-process-permanent-files)
   - [8.8 The host side](#88-the-host-side)
   - [8.9 Tapes](#89-tapes)
   - [8.10 Differences from VMS](#810-differences-from-vms)
- [9. RMS and ODS-2](#9-rms-and-ods-2)
   - [9.1 The `ods2` module](#91-the-ods2-module)
   - [9.2 Mounted volumes](#92-mounted-volumes)
   - [9.3 The path from a service call to Go](#93-the-path-from-a-service-call-to-go)
   - [9.4 The control blocks](#94-the-control-blocks)
   - [9.5 Names](#95-names)
   - [9.6 Opening and closing](#96-opening-and-closing)
   - [9.7 Records](#97-records)
   - [9.8 Relative and indexed files](#98-relative-and-indexed-files)
   - [9.9 Sharing a file](#99-sharing-a-file)
   - [9.10 Block I/O](#910-block-io)
   - [9.11 Terminals, mailboxes, and process-permanent files](#911-terminals-mailboxes-and-process-permanent-files)
   - [9.12 Host files](#912-host-files)
   - [9.13 File access checks](#913-file-access-checks)
   - [9.14 Disk quotas](#914-disk-quotas)
   - [9.15 Checking and repairing a volume](#915-checking-and-repairing-a-volume)
   - [9.16 Differences from VMS](#916-differences-from-vms)
- [10. Calls between VAX code and Go](#10-calls-between-vax-code-and-go)
   - [10.1 XFC](#101-xfc)
   - [10.2 The system service vector](#102-the-system-service-vector)
   - [10.3 A service in Go](#103-a-service-in-go)
   - [10.4 Waits and calls to VAX code](#104-waits-and-calls-to-vax-code)
   - [10.5 The run-time libraries](#105-the-run-time-libraries)
   - [10.6 Library routines that call the program](#106-library-routines-that-call-the-program)
   - [10.7 Conditions](#107-conditions)
   - [10.8 Image exit](#108-image-exit)
   - [10.9 The DCL parse passed to a program](#109-the-dcl-parse-passed-to-a-program)
   - [10.10 Differences from VMS](#1010-differences-from-vms)
- [11. Starting the system](#11-starting-the-system)
   - [11.1 The program and its console](#111-the-program-and-its-console)
   - [11.2 The system volume](#112-the-system-volume)
   - [11.3 The grammars and the files that govax reads at startup](#113-the-grammars-and-the-files-that-govax-reads-at-startup)
   - [11.4 STARTUP.COM](#114-startupcom)
   - [11.5 INIT/VAX: a new machine](#115-initvax-a-new-machine)
   - [11.6 INITIALIZE/MEMORY: the address space](#116-initializememory-the-address-space)
   - [11.7 The microkernel](#117-the-microkernel)
   - [11.8 Devices](#118-devices)
   - [11.9 The steps after STARTUP.COM](#119-the-steps-after-startupcom)
   - [11.10 Running an image](#1110-running-an-image)
   - [11.11 Differences from VMS](#1111-differences-from-vms)
- [12. A map of the source](#12-a-map-of-the-source)
   - [12.1 By subject](#121-by-subject)
   - [12.2 The tests of fidelity to the VAX and to VMS](#122-the-tests-of-fidelity-to-the-vax-and-to-vms)
   - [12.3 Watching govax run](#123-watching-govax-run)
   - [12.4 Probes: questions for a real VMS](#124-probes-questions-for-a-real-vms)

## 1. A VAX and VMS in brief

### 1.1 The VAX

The VAX ("Virtual Address eXtension") is the 32-bit computer that DIGITAL
made from 1977, and VMS is the operating system that DIGITAL wrote for it.
The VAX architecture is known for being both regular and rich. It has about
300 instructions, and nearly every operand of every instruction can use any
of a dozen addressing modes.

**Registers.** The VAX has 16 general registers of 32 bits each, R0 to R15.
The last 4 have fixed uses:

- R12 is AP, the *argument pointer*, which addresses the argument list of a
  procedure.
- R13 is FP, the *frame pointer*, which addresses the call frame of the
  procedure.
- R14 is SP, the *stack pointer*.
- R15 is PC, the *program counter*.

Because PC is an ordinary register, the addressing modes that work on
registers work on PC too. That is how the VAX provides immediate operands
and position-independent code.

The VAX also has *privileged registers*, which a program reaches only with
the MTPR and MFPR instructions (move to and from processor register), and
only in kernel mode. The privileged registers include the stack pointer of
each access mode, the page table registers, and the base of the system
control block. Each privileged register has a number.

**The PSL.** The *processor status longword* holds the state of the CPU. Its
low 16 bits are the PSW, which a program may change. Its high 16 bits are
privileged:

```text
 31 30  29-28 27  26  25-24  23-22  21  20-16  15-8   7   6   5   4  3 2 1 0
 CM TP  MBZ  FPD  IS  CUR    PRV    MBZ  IPL   MBZ   DV  FU  IV  T  N Z V C
```

The fields have the following meanings:

- N, Z, V, and C are the *condition codes* (negative, zero, overflow,
  carry). Most instructions set them, and the conditional branches test
  them.
- T is the trace bit.
- DV, FU, and IV enable the traps for decimal overflow, floating underflow,
  and integer overflow.
- IPL is the *interrupt priority level*, from 0 to 31. An interrupt is taken
  only if its level is above the level of the CPU.
- IS indicates that the CPU is running on the interrupt stack.
- CUR and PRV are the current and previous *access modes*.

**Access modes.** The VAX has 4 levels of privilege. From the most
privileged to the least, they are kernel (0), executive (1), supervisor (2),
and user (3). VMS runs its innermost code in kernel mode, RMS (the record
layer of the file system) in executive mode, the command language
interpreter (DCL) in supervisor mode, and programs in user mode. Each mode
has its own stack, and memory protection depends on the mode. For example, a
page can be readable by user mode and writable only by kernel mode. A
program moves to a more privileged mode only through the *change mode*
instructions (CHMK, CHME, CHMS, CHMU), which trap to a handler that the
operating system chose. A program moves to a less privileged mode with REI
(return from exception or interrupt), which refuses to move to a more
privileged mode.

**The address space.** A virtual address is 32 bits long, and its top 2 bits
select one of 4 regions of 1 gigabyte each:

| Bits 31–30 | Region | Addresses | Use |
| --- | --- | --- | --- |
| 00 | P0 | `00000000`–`3FFFFFFF` | the *program region*: a process's program and data, growing up |
| 01 | P1 | `40000000`–`7FFFFFFF` | the *control region*: a process's stacks and the per-process data of VMS, growing down |
| 10 | S0 | `80000000`–`BFFFFFFF` | the *system region*: the operating system, the same in every process |
| 11 | S1 | `C0000000`–`FFFFFFFF` | reserved; no VAX ever used it |

P0 and P1 together are the *process space*, which is private to each
process. S0 is shared by all processes. Memory is divided into *pages* of
512 bytes, and each region has a *page table*, an array with one *page table
entry* (PTE) for each virtual page. A PTE holds the following information:

- whether the page is in memory (the valid bit)
- which physical page holds it (the *page frame number*, PFN)
- which access modes may read and write it (a 4-bit protection code)

The page table registers hold the address and the length of each table. SBR
and SLR describe the S0 table, which is addressed physically. P0BR and P0LR
describe the P0 table, and P1BR and P1LR describe the P1 table. The tables
of the two process regions are themselves in S0, and are addressed
virtually. An access to a page whose PTE isn't valid takes a *translation
not valid* fault. The operating system pages by means of this fault: the
fault handler brings the page into memory, and the instruction runs again.
Mapping is on only when the MAPEN register is 1. Until then, addresses are
physical.

**Instructions.** An instruction is an opcode of 1 byte (or 2 bytes, for the
few opcodes with an `FD` prefix), followed by its *operand specifiers*, one
for each operand. An operand specifier is a byte that specifies the
addressing mode and the register, sometimes followed by a displacement or a
constant:

```text
    ADDL3   #5, 8(R2), R3      ; R3 <- 5 + the longword at R2+8

    C1          ADDL3
    05          short literal 5 (mode 0)
    A2 08       byte displacement, R2, displacement 8 (mode A)
    53          register R3 (mode 5)
```

The opcode determines the types of the operands. ADDL3 has 3 longword
operands: the first 2 are read, and the third is written. The specifier
indicates only where each operand is. Because of that separation, one table
can describe the whole instruction set, as section 4 shows.

**Exceptions and interrupts.** The CPU takes an *exception* when an
instruction can't finish (because of a memory fault, a reserved operand, or
a privileged instruction in user mode), or when an arithmetic condition must
be reported. The CPU pushes the PSL and PC on the kernel stack (or the
interrupt stack), sometimes with parameters, and jumps to a handler. It
reads the address of the handler from the *system control block* (SCB), a
page of vectors with one vector for each kind of event. The SCBB register
holds the address of the SCB. A *fault* leaves PC at the start of the
instruction, so that the instruction runs again once the cause is corrected.
A *trap* leaves PC after the instruction. Interrupts from devices and clocks
arrive in the same way, between instructions, when their IPL is above the
IPL of the CPU.

**Procedure calls.** The VAX has a calling standard that its instructions
enforce. CALLS (or CALLG) receives an argument list and the address of a
procedure. The procedure begins with a 16-bit *entry mask* that names the
registers that the procedure uses. CALLS saves those registers on the stack
with the caller's AP, FP, PC, and PSW, which builds a *call frame*. RET
removes the call frame and restores what CALLS saved. AP points at the
argument list, which is a longword count followed by the arguments. Each
argument is usually an address. JSB and RSB are the lightweight call and
return, which save and restore only PC.

```text
    PUSHAL  BUFFER          ; argument 2: the address of BUFFER
    PUSHL   #10             ; argument 1: the value 10
    CALLS   #2, G^SUB       ; call SUB with 2 arguments
    ...
    .ENTRY  SUB, ^M<R2,R3>  ; SUB saves R2 and R3
    MOVL    4(AP), R2       ; the first argument
    MOVL    8(AP), R3       ; the second
    RET
```

### 1.2 VMS

**Processes and images.** VMS runs *processes*. Each process has its own P0
and P1 space, and its own stacks, quotas, privileges, logical names, and
open files. A process runs one *image* at a time. An image is a program,
which the *image activator* reads from an `.EXE` file. The image activator
maps the sections of the image into P0, links the image to the *shareable
images* that it uses, and calls its transfer address. The shareable images
include the run-time libraries, such as LIBRTL.EXE, which are themselves
images. When the image exits, *image rundown* removes it, and the process
continues. Usually the process returns to its command interpreter, DCL,
which resides in the P1 space of the process and reads the next command.

**System services.** A program makes every request to VMS through a *system
service*: `SYS$QIO` (queue an I/O request), `SYS$ASSIGN` (assign a channel
to a device), `SYS$CRMPSC` (map a section), `SYS$EXIT`, and about 200 more.
A program reaches each service with CALLS at a fixed address in the *system
service vector*, a few pages near the top of P1 that every process has at
the same address. Because the addresses are fixed, a program that is linked
on one version of VMS runs on the next version. A service returns a *status*
in R0. The status is a longword with the following parts:

- The low bit is set for success.
- The low 3 bits are a *severity* (warning, success, error, information, or
  severe).
- The upper bits identify the facility and the message.

For example, `SS$_NORMAL` is 1, and `SS$_ACCVIO` is 12.

**Asynchronous events.** Some services start an operation that finishes
later, such as an I/O request or a timer. Such a service can report the end
of the operation in any of 3 ways:

- by an *event flag*, a bit that the program can wait for
- by an *I/O status block*, which the service fills in
- by an *AST* (asynchronous system trap), a call of a routine that the
  program named, which VMS makes between two instructions of the program
  when the event happens

**Conditions.** VMS treats errors and exceptions as *conditions*. A
condition is a hardware exception, or a status that a program *signals* with
LIB$SIGNAL. VMS passes a condition to the *condition handlers* that the
procedures of the program established in their call frames, and it searches
the frames from the innermost frame outward. A handler can continue the
program, *unwind* the stack to an outer frame, or *resignal* the condition
to the next handler. If no handler continues or unwinds, the condition
reaches a last handler, which VMS established. That handler displays the
message (`%SYSTEM-F-ACCVIO, access violation, ...`) and, for a severe
condition, ends the image.

**Files.** A VMS disk holds the *ODS-2* file structure (*On-Disk Structure*
level 2, also called Files-11). An ODS-2 volume consists of 512-byte blocks,
with an index file of file headers, a bitmap of free clusters, and
directories that are themselves files. Programs reach files through *RMS*,
the Record Management Services, a set of system services (`SYS$OPEN`,
`SYS$GET`, `SYS$PUT`, ...). The RMS services use control blocks in the
memory of the program: the FAB (file access block) and the RAB (record
access block), with NAM and XAB blocks for names and attributes. The
services read and write *records*, which are lines of text, fixed-length
records, or the records of relative and indexed files. A file specification
such as `DUA1:[WORK.SUB]FILE.TYP;3` consists of a device, a directory path,
a name, a type, and a version.

**Logical names.** A *logical name* is a name that is defined to stand for
another name. VMS translates logical names when a program names a file. For
example, `SYS$SYSTEM` stands for the directory of system files, and
`SYS$OUTPUT` stands for the destination of the output of the process.
Logical names are held in tables that belong to the process, its job, its
group, and the system. VMS searches the tables in that order, so a process
can redefine a name for itself alone.

The rest of this document assumes no more about the VAX and VMS than this
section describes.

## 2. The shape of govax

govax is a Go program, `cmd/govax`. Most of its code is in about 95 packages
under `internal/`, and some of those have packages of their own beneath
them, for about 150 packages in all. From the lowest layer up, the packages
that this document describes form 4 layers:

- the VAX itself
- the VMS executive and file system, written in Go
- the VMS run-time libraries, also written in Go
- the machine as an operator sees it, with its console

DCL and the user's tools are above those layers, and this document omits
them.

```text
   cmd/govax ............... the host program: terminal, options, startup
       |
   console ................. the front end: routes each line to DCL, the
       |                     debugger, or the interactive assembler
   dclshell, dclcmd, dcl ... DCL and its commands (not in this document)
       |
   machine ................. the machine as the operator sees it: INIT,
       |                     INITIALIZE/MEMORY, RUN, the image activator,
       |                     the run loop
   librtl, mthrtl, lbrrtl .. the run-time libraries, in Go (shims)
   corevms ................. VMS's executive in Go: services, processes,
       |                     paging, I/O, conditions
   rms ..................... RMS, on ...
   ods2 (separate module) .. ODS-2 volumes in container files
       |
   cpu ..................... the instruction engine
   vm ...................... virtual memory
   registers ............... the CPU's registers and PSL
```

The rule between the layers is that a package imports only the packages
below it. The CPU knows nothing of VMS. When VAX code requests a VMS
service, the CPU calls through an interface (`cpu.SystemServices`) that a
higher layer implements. Section 3 shows how those connections are set up,
and section 10 shows how a call crosses them.

### 2.1 The VAX

| Package | What it is |
| --- | --- |
| `registers` | The state of the CPU: the 16 general registers, the privileged registers, and the PSL with its fields (`registers.go`, `psl.go`). Plain data, with no behavior beyond reading and writing it. |
| `vm` | Physical memory and virtual memory: RAM as a byte slice, the ROM and NVRAM, page table entries (`pte.go`), translation (`translate.go`), the translation buffer (`tb.go`), the instruction-fetch window (`fetch.go`), access to the address space of another process (`space.go`), the hook through which the operating system resolves page faults (`pager.go`), and the allocator of physical frames (`frames.go`). |
| `cpu` | The instruction engine (`Engine`): the instruction table (`instructions_table.go`, generated, with a handler for each opcode registered by the file that implements it), decoding (`decode.go`, `operand.go`), the step loop (`engine.go`), exceptions (`exception.go`, `handlefault.go`), interrupts and the clocks (`interrupt.go`, `clock.go`), ASTs (`ast.go`), the trace trap (`trace.go`), process context (`context.go`), the scheduling hook (`schedule.go`), and XFC, the opcode through which VAX code calls Go (`xfc.go`). |
| `vaxfloat` | The 4 VAX floating formats (F, D, G, H), with exact arithmetic that rounds as the hardware does, and the foreign formats that the LIBRTL routine `CVT$CONVERT_FLOAT` converts them to and from (IEEE S, T, X; IBM short and long; CRAY). |
| `disasm` | The disassembler, which reads instructions through the instruction table of `cpu`. |
| `io` | The device table: each device's name, class, type, and characteristics, as `$GETDVI` reports them. |

### 2.2 The VMS executive and file system

| Package | What it is |
| --- | --- |
| `corevms` | VMS in Go. A `System` holds what every process shares (the service and shim tables, devices, mounts, mailboxes, global sections, the lock database, the scheduler, the page file), and an `Environment` is one process. The package contains the system services (1 or 2 files each: `qio.go`, `creprc.go`, `gblsec.go`, `enq.go`, ...), condition dispatch (`condition.go`), ASTs, event flags, timers, the process table and the connection of the scheduler to the engine (`proctable.go`, `schedule.go`), the device drivers (`ttdriver.go`, `mbxdriver.go`, `nulldriver.go`, `diskdriver.go`, `tapedriver.go`), and VMS paging (`workingset.go`, `mpw.go`, `pagefile.go`, `globalpages.go`, ...). |
| `sched` | The VMS scheduling rules, as plain Go: process states, priorities and boosts, the queues, the choice of the next process. |
| `paging` | The page frame number database (one entry per physical page, with the free and modified lists), working set lists, and the block map of the page file. |
| `lck` | The lock manager: resources and locks, the 6 lock modes, conversions, deadlock detection. |
| `lnm` | The logical name database: tables, directories, access modes, translation. |
| `security` | The VMS protection rule, as plain Go: from the credentials of a process and the profile of an object (its owner, protection code, and access control list) to the kinds of access that the process has (sections 7.14 and 9.13). |
| `uaf` | The authorization file: the accounts that a user may log in to, and the rights identifiers that the accounts hold (section 7.15). |
| `jobqueue` | The queue database: the batch, printer, and generic queues, their jobs, and the forms (section 7.16). |
| `symbiont` | The print symbiont: the files of a print job laid out on its form, with flag, burst, and trailer pages, as the bytes that a VMS line printer received (section 7.16). |
| `ttline` | The line editing of the VMS terminal driver, as plain Go: from the keys typed at a terminal to the edited line and the bytes to echo (section 8.5). |
| `rms` | RMS: the FAB, RAB, NAM, and XAB in VAX memory, name processing, sharing and record locks, and sequential, relative, and indexed files, over ODS-2 volumes, host files, and labeled tapes. The only package that reads or writes a volume through `ods2`. |
| `isam` | The structure of indexed files on disk: buckets, keys, splits. |
| `hfs` | The host file layer: a host file open to read, write, append, or update, by records, bytes, or blocks; by-name operations (attributes, delete, rename, search, directories); the table that arbitrates every opener of a host file; the condition that corresponds to a host error. It knows nothing of the VAX, and every package that reads or writes the content of a host file, RMS and HFSRTL included, goes through it (section 9.12). |
| `ods2` | A separate Go module, `github.com/tucats/ods2`: ODS-2 volumes in host files ("containers"), with real index files, bitmaps, directories, and file headers. |
| `tapeimage` | Tape images in the SIMH format (`.tap` files), the reels that the tape drives hold: records, tape marks, and the position of the tape (section 8.9). |
| `ansilabel` | The labels of an ANSI-labeled tape (the volume, header, and trailer labels), parsed and formatted as VMS writes them (section 8.9). |
| `vault` | The vault, a host directory that holds each user's reels and disks by label, from which an automated operator loads them (section 8.9). |
| `vmsdef` | The constants and tables of VMS: the symbols (`SS$_`, `RMS$_`, `IO$_`, ...), message texts, control block layouts, the addresses of the system service vector, the transfer vectors of the run-time libraries. |
| `vmsimage` | Reads an image file's header and sections. |
| `dbgsym` | Reads an image's debug symbol table (used by traceback and the debugger). |

### 2.3 The run-time libraries

The VMS run-time libraries are shareable images of VAX code. The govax
run-time libraries are also shareable images in `SYS$SHARE`, with the same
transfer vectors as on VMS (`rtlimage`), but most of their routines are
written in Go. A program that is linked against LIBRTL.EXE calls a routine
through the LIBRTL transfer vector, as it does on VMS. The vector entry
leads to a stub whose XFC instruction passes the call to Go (section 10.5).

| Package | What it is |
| --- | --- |
| `rtlimage` | The library images themselves: for each image, the MACRO-32 sources (its transfer vector and stubs), the options file, and the build procedure, which ship in `SYS$SOURCES`, and the image built from them, which ships in `SYS$SHARE`. |
| `librtl` | The LIB$, STR$, OTS$, and CVT$ routines of LIBRTL.EXE, and the C library routines that a program may call. |
| `mthrtl` | MTHRTL.EXE, the mathematics library. The arithmetic of its functions, which the PL/I compiler also uses to fold constants, is in `mthrtl/mthfn`. |
| `lbrrtl` | LBRSHR.EXE, the routines of the librarian. |
| `securertl` | SECURESHR.EXE, the security services that VMS keeps in a shareable image: `$PARSE_ACL`, `$FORMAT_ACL`, `$CHANGE_ACL`, and `$CHECK_ACCESS` (section 9.13). |
| `mountrtl` | `$MOUNT` in MOUNTSHR.EXE and `$DISMOU` in DISMNTSHR.EXE, the services that VMS keeps in shareable images. |
| `hfsrtl` | HFSRTL, a library that only govax has: the `HFS$` routines that let a program open, read, write, search, and manage host files, over `hfs`. |
| `vmheap` | The heap mechanisms beneath LIB$GET_VM and its zones. |
| `ftnrtl` | FTNRTL.EXE, the FORTRAN run-time library: unlike the others, real VAX code, written in MACRO-32, assembled and linked by govax, and built into it. |
| `plirtl` | PLIGRTL.EXE, the PL/I run-time library, written and built as FTNRTL is. The condition handlers of the blocks of a PL/I program run its ON-units (section 10.7), and a GOTO out of a block uses `$UNWIND`. |

### 2.4 The machine and the console

| Package | What it is |
| --- | --- |
| `machine` | The machine as its operator sees it: the engine, CPU, and memory together, INIT and INITIALIZE/MEMORY (which lays out the address space, and which the code calls VMINIT, its earlier name), the ROM, the shim stubs, the image activator (`activate.go`, `image.go`, `imagemap.go`), RUN, the run loop, the symbol table and expression evaluator of the console, the session of the interactive assembler. |
| `console` | The front end: a `Console` holds a `machine.Machine` and the DCL interpreter, and routes each typed line to DCL, the debugger, or the assembler. |
| `debugger` | The debugger, modeled on the VMS debugger: the machine debugger (SYSDEBUG), and a debugger for each process with a command interpreter (section 7.22). |
| `asm` | The assembler: both the ASM command of the console (which assembles the microkernel into memory) and MACRO-32. |
| `bootdata` | Files built into govax: the source of the microkernel (`files/kernel.asm`), STARTUP.COM, the grammars, the govax system macros, the help libraries. |
| `sysvol` | The contents of the system volume, and how the volume is created and refreshed. |
| `sshline` | The SSH listener of a multiuser system: each connection is a terminal line (section 7.19). |
| `webline` | The web listener of a multiuser system: the HTTP server, the page with its VT100 emulator, and each WebSocket as a terminal line (section 7.20). |
| `forksafe` | A listener for both of them whose accepted connections no host program that govax starts can inherit. |
| `logindialog` | The VMS login dialog at a terminal, as plain Go: from the keys that a user types to the bytes that the terminal shows (sections 7.18 and 7.20). |
| `consoledialog` | The login dialog at the console of a multiuser system, which runs between sessions (section 7.18). |
| `breakin` | Break-in detection and evasion, shared by the listeners that check passwords (section 7.19). |

The other packages are DCL (`dcl`, `dclshell`, `dclcmd`), the compilers
(`fortran`, `pli`, `macgen`), the utilities and their file formats (`link`,
`obj`, `lbr`, `anl`, `backup`, `fdl`, `help`, `edt`, `symtab`, and others),
and support for the tests (`testproc`, `multitest`, `termscript`,
`vtscreen`, and others).

### 2.5 The interfaces between layers

When a lower package needs something that only a higher package can provide,
the lower package declares an interface, and the higher package implements
it. These interfaces are the points at which the layers connect, and most of
this document describes what happens at one of them:

| Interface | Declared in | Implemented by | What crosses it |
| --- | --- | --- | --- |
| `cpu.SystemServices` | `cpu/services.go` | `machine.Machine` (with `corevms.EngineHooks`) | XFC: the console's I/O, system services, shims |
| `cpu.ASTSource` | `cpu/ast.go` | the same | an AST to deliver between instructions |
| `cpu.ExceptionDispatcher` | `cpu/handlefault.go` | the same | an exception for a program's condition handlers |
| `cpu.ChangeModeDispatcher` | `cpu/handlefault.go` | the same | the address of the handler of a process for CHMS or CHMU |
| `cpu.ConsoleGuard` | `cpu/xfc.go` | `machine.Machine` | whether the console selectors of XFC are closed, as they are in a multiuser system |
| `cpu.Scheduler` | `cpu/schedule.go` | `corevms.System` | the end of a process's time slice |
| `cpu.AttentionHandler` | `cpu/attention.go` | the machine | a Ctrl/C or Ctrl/Y typed at the terminal |
| `vm.Pager` | `vm/pager.go` | `corevms.System` | a fault on a page that isn't valid |
| `vm.FrameAllocator` | `vm/frames.go` | a bitmap, or the PFN database of `paging` | a physical page requested or returned |
| `corevms.CommandInterpreter` | `corevms/cliprocess.go` | DCL (`dclshell`) | a process that runs a command interpreter |

## 3. The central structures

Nearly all of the state of govax is in 6 structures, and it is worth
learning how they are related before anything else:

```text
 console.Console
   ├── *machine.Machine ──────────────┐
   │     ├── CPU    *registers.CPU    │ the hardware
   │     ├── Mem    *vm.Memory        │
   │     ├── Engine *cpu.Engine ──────┘ (holds CPU, Mem, and the table;
   │     │                               its hooks point back up at the
   │     │                               Machine and the System)
   │     └── EngineHooks ─────────────> the running corevms.Environment
   └── *dclshell.Interpreter (DCL)

 corevms.System  (one per INIT or VMINIT; what all processes share)
   ├── mem, cpu  (the same Memory and CPU)
   ├── services, shims  (the tables XFC dispatches through)
   ├── Devices, Mounts, Mailboxes, Sections, Locks, EventFlagClusters
   ├── sched, the process table, the page file, the PFN database's users
   └── Environments, one per process:
         corevms.Environment
           ├── *System (embedded)
           ├── Process   (PID, name, quotas, privileges, event flags, ...)
           ├── Space     (its P0 and P1 page tables)
           ├── Stacks    (its four stacks' first pointers, its PCB)
           ├── Logicals  (its view of the logical name database)
           ├── Session   (its RMS session: default directory, mounts)
           └── files, channels, output, ...
```

### 3.1 `registers.CPU`: the state

`registers.CPU` (`registers/registers.go`) holds the state of the processor
and nothing else:

```go
type CPU struct {
    gpr [MaxReg + 1]uint32     // R0..R15
    pr  [MaxPrivReg + 1]uint32 // the privileged registers, by number
    psl PSL
    ...
}
```

Its methods read and write the registers (`GPR`, `SetGPR`, `PR`, `SetPR`)
and the PSL (`PSL`, `SetPSL`), and the `PSL` type has methods for each field
(`CurMod`, `IPL`, `WithConditionCodes`, ...). The privileged registers are
named by their architectural numbers (`KSP` is 0, `PCBB` is 16, `SCBB` is
17, `ASTLVL` is 19, and `MAPEN` is 56), so that MTPR and MFPR need no table.
The structure also keeps the *operand log*, a record of the registers that
the operand specifiers of the current instruction changed (by an
autoincrement, for example). With the log, a fault can restore those
registers before the instruction runs again (section 4).

### 3.2 `vm.Memory`: physical memory and translation

`vm.Memory` (`vm/memory.go`) owns the RAM of the machine, a Go byte slice in
which `ram[n]` is physical address `n`. It also owns the ROM and the NVRAM.
The memory architecture supports ROM and NVRAM in physical memory, but govax
has no user command that loads ROM or NVRAM into physical memory. Every part
of govax that reads or writes emulated memory goes through the methods of
`vm.Memory`: the decoder, the instruction handlers, the EXAMINE and DEPOSIT
commands of the console, and every Go system service that reads an argument.

Its methods accept the CPU as their first argument:

```go
func (m *Memory) LoadLongword(cpu *registers.CPU, addr uint32) (uint32, error)
func (m *Memory) StoreLongword(cpu *registers.CPU, addr uint32, v uint32) error
func (m *Memory) Translate(cpu *registers.CPU, addr uint32, access AccessType) (uint32, error)
```

The methods need the CPU because translation depends on the state of the
CPU:

- whether MAPEN is on
- where the page tables are (the page table registers)
- the current access mode (from the PSL), against which the protection of a
  page is checked

The memory doesn't keep a pointer to the CPU, so the same memory can be read
through the address space of any process. The `LoadIn` and `StoreIn` methods
in `space.go` accept a `vm.AddressSpace` (the 4 page table registers of a
process) and use it in place of the page table registers of the CPU. Go code
uses these methods to reach the memory of a process that isn't running.

The memory also keeps the following:

- the *translation buffer*, a cache of recent translations (`tb.go`)
- the *instruction-fetch window*, one page of the instruction stream that is
  translated once and then read directly (`fetch.go`)
- the pager hook
- the frame allocator

A failed translation is a Go error, `*vm.TranslationFault`, which the CPU
converts into the VAX access-violation fault or translation-not-valid fault.

### 3.3 `cpu.Engine`: the processor in motion

`cpu.Engine` (`cpu/engine.go`) combines the CPU and the memory with the
instruction table, and runs instructions. There are 3 types, and not one
type, because each is useful alone:

- `registers.CPU` is state that the console, the debugger, and a process
  switch save and restore as a whole.
- `vm.Memory` is read by Go code that runs no instructions at all.
- The state of the engine (the instruction being executed, the interrupt
  queue, the clocks, the hooks) belongs to neither of the other two.

The following excerpt shows the main fields of the engine:

```go
type Engine struct {
    cpu   *registers.CPU
    mem   *vm.Memory
    table *Table

    instructionPC uint32 // where the current instruction began
    halted        bool

    services   SystemServices // XFC's way out to Go
    astSource  ASTSource      // ASTs waiting to be delivered
    scheduler  Scheduler      // the end of a time slice
    schedLeft  int            // instructions left in it

    iqueue           []*queuedInterrupt // interrupts requested
    interruptPending bool
    hardwareClock    bool   // the host's clock, or a count of instructions
    clockTicks       uint64 // emulated milliseconds, in the latter mode
    ...
}
```

The central method of the engine is `Step`, which runs one instruction. In
outline:

```go
func (e *Engine) Step() error {
    // Instruction and time limits, and a Ctrl/C typed at the host.
    if err := e.checkLimits(); err != nil { return err }
    if err := e.checkAttention(); err != nil { return err }

    e.mem.BeginInstruction() // the pager may take last instruction's pages

    e.tickQuantum() // or poll the host's clock: time moves on

    if e.interruptPending { e.deliverPendingInterrupt() }

    if e.scheduler != nil && e.schedLeft <= 0 { e.schedule() } // maybe switch process
    e.schedLeft--

    if e.astSource != nil { e.deliverAST() } // an AST, between instructions

    e.instructionPC = e.cpu.GPR(registers.PC)
    if f := e.beginTrace(); f != nil { return e.raise(f) } // the trace trap

    dec := ...                                   // a reused buffer
    if err := decodeInstruction(e.cpu, e.mem, e.table, dec); err != nil {
        e.undoOperands(err)
        return e.raise(err)                      // a fault while decoding
    }
    e.cpu.SetGPR(registers.PC, dec.NextPC)

    handler := e.table.HandlerFor(dec.Instruction)
    if err := handler(e, dec); err != nil {
        e.undoOperands(err)
        return e.raise(err)                      // a fault while executing
    }
    return e.integerOverflowTrap(dec.Instruction)
}
```

Everything that happens between instructions happens at the start of `Step`:
the clocks advance, interrupts are delivered, the scheduler runs, and ASTs
are delivered. Then `Step` decodes the instruction into a `Decoded` (the
`Instruction` from the table and up to 6 resolved `Operand`s), moves PC past
the instruction, and runs the handler of the instruction. A handler is an
ordinary Go function, `func(e *Engine, d *Decoded) error`. The file that
implements a handler registers it for its opcodes. The following handler,
from `cpu/integermath.go`, implements all 6 forms of ADD (ADDB2, ADDB3,
ADDW2, ..., ADDL3):

```go
func emulAdd(e *Engine, d *Decoded) error {
    a, b, size, err := loadPair(e, d) // operands 0 and 1, at the operand size
    if err != nil {
        return err
    }
    result, v, c := addResult(a, b, size)
    setArithPSL(e.cpu, result, v, c, size) // N, Z, V, C
    return storeResult(e, d, result)       // the last operand
}
```

A handler that can't finish returns a `*cpu.Fault` (an exception code and
its parameters). The `raise` method then sets PC back to the start of the
instruction and delivers the exception through the SCB, as the VAX does
(section 4).

The run loop of the machine (`machine/execute.go`) calls `Step`. The loop
steps until the program that it was asked to run finishes, a breakpoint or a
limit stops it, or the CPU halts.

### 3.4 `machine.Machine`: the machine as its operator sees it

`machine.Machine` (`machine/machine.go`) holds the engine, the CPU, and the
memory. It also holds the state that the console keeps with them:

- the symbol table
- the radix
- the state that INITIALIZE/MEMORY computed
- the state of the image activator for each process
- the debugger, if one is installed

The `Machine` is the `cpu.SystemServices` of the engine. It answers the XFC
selectors that belong to the console (write a string to the terminal, read a
character, run a console command) itself, through `Hooks`, the set of
functions that the machine requires from the console that runs it. It passes
the requests that belong to a process (system services, shims, ASTs,
exceptions) through its embedded `corevms.EngineHooks` to the process that
the CPU is running:

```go
func (h EngineHooks) Running() *Environment {
    home := h.Home()              // process 1
    if cur := home.Current(); cur != nil {
        return cur                // the process whose context the CPU holds
    }
    return home
}

func (h EngineHooks) SystemService(pc uint32) (uint32, bool, error) {
    r0, handled, err := h.Running().SystemService(pc)
    return r0, handled, EngineError(err)
}
```

This one indirection allows a single engine to serve many processes. The CPU
always runs the code of the current process, and the services that the code
calls always belong to that process.

### 3.5 `corevms.System` and `corevms.Environment`: VMS

A `corevms.System` (`corevms/system.go`) holds the system-wide state of VMS:

- the tables of services and shims
- the device table and the mount table
- the mailboxes, the global sections, and the common event flag clusters
- the lock database
- OPCOM
- the clock
- the scheduler and the process table
- the S0 pool
- when VMS paging is on, the page file and the paging counts

govax creates a System when the machine is initialized (by INIT, and again
by INITIALIZE/MEMORY), so a new machine has a new VMS. The device table and
the mount table are the exception. They belong to the `machine.Machine` that
the console holds, and the machine passes them to each new System, because a
mounted volume should outlast a re-initialization of memory.

A `corevms.Environment` (`corevms/environment.go`) is one process. It embeds
its System, so that `env.Mailboxes` or `env.Locks` reads the shared table
directly (Go *promotes* the fields of an embedded struct). The following
fields belong to the process itself:

- `Process`: the identity and the accounting of the process (the PID, the
  name, the user name, the owner, the quotas, the privileges, the local
  event flags, and the name of the image), which is much of what VMS keeps
  in the process control block and the job information block
  (`corevms/process.go`).
- `Space`: the address space of the process, a `ProcessSpace` that holds the
  4 page table registers (`vm.AddressSpace`) and the location of the page
  tables.
- `Stacks`: the first stack pointer of each access mode of the process, the
  S0 pages of its kernel and executive stacks, and its hardware PCB, the
  96-byte block of registers that LDPCTX loads.
- `Logicals`: the view that the process has of the logical name database
  (its own process table, and the shared job, group, and system tables).
- `Session`: the RMS session of the process (its default directory and the
  mount table), and `files`, its open files.
- `channels`: the channels that `$ASSIGN` assigned to the process.

Process 1 is special. It is the process of the console. Its address space
and stacks are the ones that INITIALIZE/MEMORY lays out, and its command
interpreter is the DCL of the console. The other processes are created by
`$CREPRC`, by LIB$SPAWN, by the DCL commands SPAWN and RUN, by a login, and
by a batch job. Each of them has an address space and stacks that are
allocated from the S0 pool (section 7).

### 3.6 The RMS session and the mount table

`rms.MountTable` (`rms/mount.go`) is the table of mounted volumes. It maps a
device name to an `ods2` volume that is open on a container file, and the
console and every process share it. It is also the table of the containers
in the drives (`rms/attach.go`, section 9.2). `rms.Session`
(`rms/session.go`) holds what the file operations of one process need: the
mount table, the logical names of the process, and its default directory.
Section 9.7 follows a `$GET` from the RAB of a program to a block of a
container.

### 3.7 The path of one instruction

To see how the structures work together, follow the call of a system
service, `$ASSIGN`, from the VAX code of a program to Go and back:

1. The program executes `CALLS #4, @#SYS$ASSIGN`. SYS$ASSIGN is an address
   in the system service vector near the top of P1. The CALLS handler of the
   engine builds a call frame and jumps to that address.
2. At that address, the assembly of the microkernel placed a very small
   procedure: an entry mask of 0 (which saves no registers), then
   `XFC #^X7A`, then RET. The engine decodes XFC, opcode `FC`, and the XFC
   handler (`cpu/xfc.go`) reads the selector, `7A`, which is XFC$P1VECTOR.
3. The handler calls `e.services.SystemService(pc)` with the address of the
   vector entry. `services` is the `machine.Machine`, and its `EngineHooks`
   pass the call to the `corevms.Environment` of the running process.
4. `Environment.SystemService` (`corevms/environment.go`) looks up the
   address in the table of the vector (`vmsdef/p1vector.go`) and finds the
   name `SYS$ASSIGN`. It then finds the Go function that is registered under
   that name, reads the argument list from VAX memory at AP, and calls the
   function.
5. The service, in Go, reads the device name through the descriptor that the
   argument addresses, finds the device in the device table of the System,
   creates a channel in the Environment, writes the channel number to the
   address that the program supplied, and returns `SS$_NORMAL`.
6. The XFC handler sets R0 to the status, and the engine continues with the
   next instruction, the RET of the vector entry, which returns to the
   program.

Every VMS service of govax is reached in this way. Section 10 examines the
path in detail, and describes what happens when a service must wait, call
back into VAX code, or end the image.

## 4. The instruction set

govax implements every instruction of the VAX architecture. There are 306 of
them, from HALT to the H_floating polynomial. Of these, 56 are two-byte
opcodes behind the `FD` prefix, and 2 (BUGL and BUGW) are two-byte opcodes
behind the `FF` prefix. This section follows an instruction from the table
that describes it, through decoding and execution, to what happens when it
cannot finish. The section ends with the evidence that govax implements the
instructions correctly.

### 4.1 The instruction table

Everything that the CPU knows about an opcode before it sees any operands is
in one `cpu.Instruction` (`cpu/instruction.go`):

```go
type Instruction struct {
    Name         string
    Opcode       Opcode       // the FD prefix (or 0) and the opcode byte
    OperandCount int
    Scale        [6]int        // each operand's size in bytes
    Access       [6]AccessKind // read, write, modify, address, field, branch, ...
    DataType     [6]DataType   // byte, word, ..., F, D, G, H floating
    TrapsOnOverflow bool       // V means integer overflow (section 4.5)
}
```

This struct holds the *format line* of the VAX manual, which is the line
that begins the page of each instruction. The manual writes ADDL3 as

```text
ADDL3 add1.rl, add2.rl, sum.wl
```

Each operand has two letters. The first is its *access*: `r` read, `w`
write, `m` modify, `a` address, `v` bit-field base, or `b` branch
displacement. The second is its *data type*: `b`, `w`, `l`, `q`, or `o` for
the integers of 1 to 16 bytes, and `f`, `d`, `g`, or `h` for the floating
formats. The table holds the same information: ADDL3 has 3 longword
operands, which are read, read, and written.

The table, `cpu/instructions_table.go`, is generated, not written by hand.
Its generator (`cpu/gen`) read the table of the C emulator from which govax
was first ported, and checked it against a second source,
`cpu/gen/operands.go`, which holds the operands of every instruction as
transcribed from the format lines of the manual. Where the two sources
disagreed, the manual won. `TestInstructionTableMatchesManual` checks 93
entries of the table (the packed decimal, floating, and octaword
instructions, and the entries that the generator corrected) against a
separate transcription of their format lines, which the test file holds.

Two kinds of entry are not in the manual. First, 8 placeholders (`RSVD_...`
and `EXT_...`) fill reserved opcodes, so that a reserved opcode takes the
reserved-instruction fault of the architecture. Second, XFC, opcode `FC`,
which the VAX reserved for the microcode of a customer, is the instruction
through which VAX code leaves the emulated machine and calls Go. XFC has one
*implicit* byte, a selector. The manual has no letter for such an operand,
so govax added `i`. Section 10 describes XFC.

The table holds data only. The behavior of each instruction is a *handler*:
a Go function that the file implementing the instruction registers for its
opcodes. The file does this in its `init` function, which Go runs once, when
the program starts:

```go
func init() {
    reg := func(fn byte, h Handler) {
        instructionTable.SetHandler(instructionTable.Lookup(Opcode{Function: fn}), h)
    }
    for _, fn := range []byte{0x80, 0x81, 0xA0, 0xA1, 0xC0, 0xC1} { // ADDB2 ... ADDL3
        reg(fn, emulAdd)
    }
    ...
}
```

Each family of instructions has a file:

- `integermath.go` has ADD, SUB, MUL, DIV, BIS, BIC, and XOR.
- `movc.go` has the character moves.
- `fpu.go`, `floatmath.go`, and `cvtfloat.go` have the floating
  instructions.
- `decimal*.go` and `editpc.go` have packed decimal.
- `call.go` has CALLS, CALLG, RET, and REI.

The other families follow the same pattern. An opcode with no handler takes
the reserved-instruction fault, and `TestEveryInstructionImplemented` checks
that only the placeholders are left that way. The assembler and the
disassembler read the same table, so the three cannot disagree about the
operands of an instruction.

### 4.2 Decoding: operand specifiers

`decodeInstruction` (`cpu/decode.go`) reads the opcode, which has a second
byte if the first byte is `FD` or above. It looks the opcode up, and then
decodes one operand for each entry of the format, with `decodeOperand`
(`cpu/operand.go`). Two kinds of operand have no specifier byte: a branch
displacement, which is a signed byte or word that is added to the PC, and
the implicit immediate that govax added. For the other operands, the high 4
bits of the specifier are the *mode* and the low 4 bits are a register:

| Mode | Assembler | Meaning | With PC as the register |
| --- | --- | --- | --- |
| 0–3 | `S^#n` | short literal: the six bits are the value (0 to 63, or a floating value from 0.5 to 120) | |
| 4 | `base[Rx]` | indexed: another specifier follows, and Rx times the operand's size is added to its address | |
| 5 | `Rn` | register | |
| 6 | `(Rn)` | register deferred: the operand is at the address in Rn | |
| 7 | `-(Rn)` | autodecrement: Rn is decreased by the size, then used | |
| 8 | `(Rn)+` | autoincrement: Rn is used, then increased | `I^#n`, immediate: the value follows |
| 9 | `@(Rn)+` | autoincrement deferred: the longword at Rn is the address | `@#addr`, absolute |
| A, C, E | `B^d(Rn)`, `W^`, `L^` | displacement: Rn plus a byte, word, or longword that follows | relative to the PC: position-independent |
| B, D, F | `@B^d(Rn)`, ... | displacement deferred: the longword there is the address | relative deferred |

Immediate and absolute modes are autoincrement on the PC. The PC points at
the bytes after the specifier, so `(PC)+` reads them and moves past them.
This regularity is typical of the VAX, and the decoder keeps it: mode 8 on
the PC is decoded as an immediate, but the idea is the same.

Decoding resolves each operand to a `cpu.Operand`, which records where the
value is, not yet what it is:

```go
type Operand struct {
    Access AccessKind
    Kind   OperandKind   // OperandRegister, OperandMemory, or OperandImmediate
    Reg    registers.Reg // for a register operand
    Size   uint8         // 1, 2, 4, 8, or 16 bytes
    Addr   uint32        // for a memory operand: its virtual address
    Value  uint64        // for an immediate: the value (low 64 bits)
    High   uint64        // the high 64 bits of a 16-byte immediate
}
```

Here is `ADDL3 #5, 8(R2), R3` decoded, when R2 holds `00001000`:

```text
  bytes   C1  05  A2 08  53
          |   |   |      +-- operand 2: mode 5, R3        -> Register R3
          |   |   +--------- operand 1: mode A, R2, disp 8 -> Memory at 00001008
          |   +------------- operand 0: mode 0, literal 5  -> Immediate 5
          +----------------- opcode ADDL3: rl, rl, wl
```

A handler needs only a register, an address, or a value. `Operand.Load` and
`Operand.Store` (`cpu/operandaccess.go`) read and write each kind at its
size, so `emulAdd` (section 3.3) never asks which mode an operand used.

Decoding has side effects. Autoincrement and autodecrement change their
registers as they are decoded, and a deferred mode reads memory, which may
fault. The decoder enforces the rules of the architecture as it goes:

- A short literal or an immediate cannot be written. An attempt to write one
  is a *reserved addressing mode* fault.
- Indexed mode cannot index itself.
- An octaword in registers, which spans 4 of them, cannot start past R11.

A register operand where the instruction wants an address is passed through
to the handler, which decides what to do. CALLG uses the value of the
register as the address of the argument list, and the govax microkernel
depends on that.

A note on speed. govax runs some 10 to 20 million VAX instructions a second,
and most of that time is spent in the decode path. A few choices there are
for speed alone:

- The `Decoded` is two buffers that are kept in the engine and reused, so no
  instruction allocates memory.
- An `Operand` is packed into 24 bytes.
- The instruction stream is read through the *instruction-fetch window* of
  the memory: one page of code that is translated once and then read
  directly from the RAM slice (section 5).

None of these choices changes what an instruction does.

### 4.3 Executing

Once the instruction is decoded, the engine moves the PC past it and calls
its handler. Most handlers are short: they load the operands, compute, set
the condition codes, and store the result. The condition codes need much of
the care. `cpu/condcodes.go` computes N, Z, V, and C for every size from a
result that is worked out in 64 bits, so that the question "did this byte
add overflow?" is asked the same way for every width.

The call instructions are the richest of the ordinary instructions, and they
show the style. The handler of CALLS (`emulCall` and `buildCallFrame`,
`cpu/call.go`) does what the manual describes, step by step:

```go
// CALLS: push the argument count; it and the arguments are the list.
count, _ := d.Operands[0].Load(e.cpu, e.mem)
sp := e.cpu.GPR(registers.SP) - 4
e.mem.StoreLongword(e.cpu, sp, uint32(count))
newAP := sp
...
// The procedure's entry mask: which of R0-R11 to save.
mask, _ := e.mem.LoadWord(e.cpu, newPC)
if mask&0x3000 != 0 {
    return &Fault{Code: ExcReservedOp} // bits 13:12 must be zero
}
for n := 11; n >= 0; n-- { if mask&(1<<n) != 0 { push R[n] } }
push(PC); push(FP); push(AP)
// The PSW with T clear, the mask, and how SP was aligned, in one longword;
// then the trap enables the mask asks for take effect (IV, DV).
push(maskWord); push(0) // the condition handler slot
FP = SP; AP = newAP; PC = newPC + 2
```

The result is the frame that VMS condition handling and the VMS debugger
walk:

```text
            :                 :
   FP ->  | 0 (handler)       |   0(FP)  a condition handler, if one is set
          | mask | PSW        |   4(FP)
          | saved AP          |   8(FP)
          | saved FP          |  12(FP)  the caller's frame: a chain
          | saved PC          |  16(FP)  the return address
          | saved R2 ...      |  the registers the mask named
          | argument count    |  <- AP, for CALLS
          | arguments         |
```

RET reads the frame back. After a CALLS, RET removes the argument list too,
using the low byte of the count longword: an argument list holds at most 255
arguments, and the procedure calling standard reserves the other 3 bytes of
the count. The same `buildCallFrame` also delivers an AST (section 7), which
on VMS is a CALLG that is made between two instructions.

Beyond the integers, the instruction set has 3 families of its own, each
with a package or file that does the arithmetic:

- **Floating point.** The VAX has 4 formats: F (32 bits), D and G (64 bits,
  D with more fraction, G with more exponent), and H (128 bits). They are
  not IEEE formats, and their rounding (half away from zero) is not IEEE
  rounding, so govax does not use the Go `float64` type for them.
  `internal/vaxfloat` unpacks a value into an exact number (`math/big`),
  does the arithmetic exactly, and rounds once to the format of the
  destination. It reports overflow, underflow, divide by zero, and the
  *reserved operand* (a value with the sign set and the exponent zero, which
  faults when it is used). `cpu/fpu.go` is the CPU side, which moves bits
  between operands and that package. The format of an operand comes from its
  data type in the table, never from its size, because D and G are both 8
  bytes.
- **Packed decimal.** A packed decimal value is a string of up to 31 decimal
  digits, two to a byte, with a sign nibble (`-123` is the bytes `12 3D`).
  COBOL and PL/I use it. The instructions move, compare, add, subtract,
  multiply, divide, shift, and convert, and EDITPC does picture editing
  (`cpu/decimal.go`, `decimalmath.go`, `decimalconvert.go`, `editpc.go`).
- **Strings, bit fields, queues.** This family has the string instructions
  (MOVC3 and MOVC5, CMPC, LOCC, SKPC, SCANC, MATCHC, MOVTC, CRC), the
  variable-length bit fields (EXTV, INSV, FFS, ...), which may lie in
  registers, and the queue instructions, INSQUE and REMQUE and their
  interlocked forms. govax emulates one processor, so an interlocked form
  needs no interlock: it is the plain operation, done all at once.

The long instructions do not model `PSL<FPD>`, the *first part done* bit
with which a real VAX lets a string move be interrupted and resumed part
way. Each long instruction reads all its sources, computes its result, and
only then writes. If it faults, it can therefore run again from the start
and get the same answer.

### 4.4 Events between instructions

The top of `Step` (section 3.3) is where the asynchronous events of the VAX
are taken, in the order of the architecture, before the next instruction is
decoded:

1. **Time.** In *quantum* mode, the engine counts instructions, and every
   `quantum` instructions are one emulated millisecond of system time. (The
   `SET QUANTUM 1` command in STARTUP.COM sets `quantum` to 1, so that each
   instruction is one millisecond.) Quantum mode is in effect when
   `vax.hardware.clock` is false, which is the default everywhere except at
   an interactive console and in a terminal script (`--script`). Time is
   then a function of the instructions executed, and the timers of a program
   expire at the same instruction on every run. As a result, govax is
   deterministic and its tests are repeatable. When `vax.hardware.clock` is
   true, the system time is the local time of the host. The engine then
   looks at the host clock every 1,024 instructions, to tick the interval
   clock if it is running and to admit queued interrupts (`cpu/clock.go`,
   `cpu/systime.go`). The time-of-year register, TODR, is computed from the
   system time whenever it is read, so the two always agree.
2. **Interrupts.** A device or software interrupt request
   (`Engine.Interrupt`, `cpu/interrupt.go`) is queued with its IPL, and it
   is admitted when its level is above the IPL of the CPU. An interrupt is
   delivered through the SCB as an exception is, on the stack that its
   vector names. (The vectors of the microkernel all name the kernel stack.)
   Interrupts come from the interval clock, from the software interrupt
   requests of MTPR to SIRR, and from the registers of the console terminal.
   The I/O that govax itself does causes none: the govax device drivers are
   Go code that completes an I/O and reports it to the waiting process
   directly (section 8). In practice, therefore, a running govax takes
   almost no interrupts. The microkernel leaves the interval clock stopped.
3. **The scheduler.** When the current process has used up its slice of
   instructions, the scheduler may switch to another process (section 7).
4. **ASTs.** If an AST is due for the process, in a mode to which it may be
   delivered, it is delivered. The Go side pushes its argument list, and the
   engine builds a CALLG frame for its routine (`cpu/ast.go`, section 7).
5. **The trace trap.** If the last instruction was traced, its trace fault
   is taken now (`cpu/trace.go`). Tracing uses 2 PSL bits, T (trace enable)
   and TP (trace pending). At the start of each instruction, TP is copied
   from T, and a TP that is set causes the fault at the start of the *next*
   instruction. These two steps ensure exactly one trace for each
   instruction when the instruction faults and runs again, takes an
   arithmetic trap, or is followed by an interrupt. govax follows the rules
   of the manual for each case. VMS signals the trace to the program as
   `SS$_TBIT`, so a program can trace itself.

### 4.5 Exceptions: instructions that cannot finish

A handler that meets an exception returns a `*cpu.Fault`:

```go
type Fault struct {
    Code Exception // its offset in the SCB: ExcAccessViol is 0x20, ...
    Args []uint32  // its parameters: an access violation's address and reason
    Trap bool      // taken after the instruction finished
}
```

`Engine.raise` delivers the fault. The difference between a fault and a trap
is the whole of the VAX restart model:

- A **fault** (an access violation, a reserved operand, a page that is not
  valid) means that the instruction has not happened. The saved PC is the
  address of the instruction itself, so that the instruction runs again when
  the handler returns. For that to work, its autoincrements and
  autodecrements must be undone. The *operand log* of the CPU
  (`registers/operandlog.go`) recorded each register before a specifier
  changed it, and `undoOperands` restores them, last first. The condition
  codes are restored too, because the Go handler of the instruction may have
  set them before its store faulted. As a result, a condition handler in a
  program can fix a reserved floating operand, or create the page that was
  missing, and continue.
- A **trap** (integer overflow, decimal overflow, divide by zero, a
  change-mode instruction) means that the instruction has happened: its
  results are stored, and the PC is past it. Integer overflow traps only if
  `PSL<IV>` is set (the entry mask of a procedure sets it with bit 14), and
  only for the instructions whose V means overflow, which the table marks
  (`TrapsOnOverflow`, `cpu/inttrap.go`). An integer divide by zero always
  traps.

`Engine.HandleFault` (`cpu/handlefault.go`) then does what the processor
does. It reads the vector of the exception from the SCB at `SCBB + code`, by
physical address. Bits 31:2 of the vector are the address of the service
routine, and its low 2 bits select the stack. A value of 0 selects the
kernel stack (for a change-mode trap, the stack of its mode, section 4.6),
unless the CPU is already on the interrupt stack, in which case the event
stays there. A value of 1 selects the interrupt stack, and an exception
(though not an interrupt) that goes there also raises IPL to 31. Changing
stacks never changes MAPEN: the interrupt stack is mapped like the other
stacks (section 5.5). `HandleFault` builds a new PSL for the handler,
switches stacks and modes, pushes the old PSL, the PC, and the parameters,
and jumps to the vector.

The new PSL has none of the flags of the interrupted code. The condition
codes, the trap enables (DV, FU, and IV), T, TP, and FPD are all clear in
it, as the exception sequence of the architecture defines. The handler of
an exception therefore runs untraced, and it takes no overflow trap that
the program enabled for itself. The new PSL keeps only the IPL and the
interrupt stack flag, each changed as the vector says. Its previous mode
is the mode that the exception came from, and for an interrupt it is
kernel mode. The flags of the interrupted code are in the PSL that was
pushed, and REI restores them.

One vector value belongs to govax. The microkernel fills most of the
exception vectors of the SCB with `console$handler`, which is `FFFFFFFF` and
means "not handled by VAX code". When `HandleFault` finds this value, it
offers the exception to the VMS condition handlers of the program through
the `cpu.ExceptionDispatcher` interface, which the Go side of VMS
implements. The dispatcher builds the signal and mechanism arrays on the
stack of the program and starts the search of its call frames, exactly where
the VMS exception dispatcher would (section 10). Only if the dispatcher
cannot take the exception (for example, because no program is running) does
the exception go back to the console, which reports it and stops.

### 4.6 Changing mode

CHMK, CHME, CHMS, and CHMU are traps through their own SCB vectors, with the
operand of the instruction (a code, conventionally the number of the
service) as the parameter (`cpu/changemode.go`). The trap goes to the mode
that the instruction names or to the current mode, whichever is more
privileged, so a change-mode instruction never moves outward: a CHMS from
kernel mode stays in kernel mode, on the kernel stack. A change-mode
instruction on the interrupt stack halts the processor. REI pops a PC and a
PSL and returns to them. It saves the stack pointer of the old mode in its
register and loads the stack pointer of the new mode (`emulRei`,
`cpu/call.go`). The previous-mode field of the PSL is set as the
architecture requires.

Because any code may execute REI, user mode included, REI is also a guard.
Before it changes anything, it checks the PSL that it popped against the PSL
that the CPU has (`reiAllows`). It takes a reserved operand fault, with SP
and everything else unchanged, if the new PSL would do any of the following:

- move to a more privileged mode (REI only goes outward, and going inward
  requires CHMx, which goes only where the vectors of the SCB specify)
- raise IPL, or have an IPL above 0 outside kernel mode
- set IS, the interrupt stack bit, when the CPU is not on the interrupt
  stack, or with IPL 0
- record a previous mode that is more privileged than its current mode
- set a must-be-zero bit, or CM, compatibility mode, which govax does not
  implement

As a result, a user-mode program cannot push a kernel-mode PSL and REI into
kernel mode. For the same reason, the REI of the microkernel into user mode
at boot pushes a PSL with both modes user, `^X03C00000`.
`Engine.LoadContext`, which is the LDPCTX-and-REI of the Go scheduler
(section 7), applies the same check to the PSL in the PCB of the process.
Every change of mode empties the caches that record what the current mode
may access, which are the sequential translation cache and the
instruction-fetch window (`Memory.InvalidateProtection`, section 5.4),
because the same page may be writable in one mode and not in another.

VMS reaches its system services by CHMK and CHME. govax does not: its system
service vector holds an XFC instead of a CHMK (section 10), and the service
runs in Go without the CPU changing mode at all. The microkernel does
install a CHMK dispatcher, for the programs of the single-user console
itself. The dispatcher runs its routines (the console I/O, a halt, the end
of govax) in kernel mode, on the argument list of the caller, so a multiuser
system keeps every process away from it. In a multiuser system, a CHMK or
CHME from any mode leaves `SS$_ILLSER` in R0 and execution continues, which
is how VMS answers a change-mode code that no service is behind (section
9.4.3 of *VAX/VMS Internals and Data Structures*, `Engine.changeModeIllser`
in `cpu/handlefault.go`). `$CMKRNL` and `$CMEXEC`, which call a routine of
the program in an inner mode, do change mode, but from Go. The service
switches the mode and stack of the CPU itself, as REI would, and has the
engine call the routine there (`corevms/cmode.go`).

The other privileged instructions are implemented too:

- MTPR and MFPR (`cpu/procreg.go`). A table records which registers may be
  read and written, and the side effects of writing one, such as TBIA
  flushing the translation buffer or SIRR requesting a software interrupt.
- LDPCTX and SVPCTX (`cpu/context.go`), which load and save the hardware
  context of a process (section 7).
- PROBER and PROBEW, which ask whether a mode could read or write an
  address, without faulting. The mode that they test is the less privileged
  of the mode operand and the previous mode of the PSL, so that code in an
  inner mode checks the access of its caller.
- HALT.

### 4.7 Fidelity to the VAX architecture

The govax instructions answer to 3 authorities, in this order:

1. what a real VAX running VMS does, when that has been measured
2. the DIGITAL *VAX Architecture Reference Manual*
3. where neither settles a question, a reasonable choice that is written
   down

The C emulator from which govax was first ported was the starting point, not
an authority. Its fidelity was good but not perfect. Where it disagreed with
the manual, the finding went into `docs/DEVIATIONS.md` and the behavior that
the manual describes went into govax. That log, together with
`docs/planning/DEVIATIONS-RESOLVED.md` (the entries that have since been
settled), is the record of every place where govax was found to differ from
VAX/VMS, with the reason and what was done.

The measurements come from *oracle tests*. An oracle test has 3 parts: a
program that was run on a real VMS system, its output saved in the
repository, and a Go test that runs the same program on govax and compares
the output. The real system is OpenVMS V7.1 on the VAX 8600 that the simh
simulator emulates, a model with the whole instruction set in its microcode.
The oracle tests for the instruction set are the following:

- `testdata/insn35` is 567 cases of the floating, octaword, and packed
  decimal instructions. Each case is one instruction that is run under a
  condition handler, and it records the PSL, R0 to R11, the signal array if
  there is one, and the bytes of the destination. `TestInsn35Oracle`
  (`internal/console`) holds every case to the VMS result, field for field,
  except for the few fields that it masks. Each masked field is one of the
  differences listed below. The cases were chosen for the edges: rounding
  ties, the low bits of D_floating, reserved operands, overflow and
  underflow with and without their trap enables, invalid digits and signs,
  and lengths 0 and 31.
- `testdata/lib53` runs 132 cases of the LIBRTL routines that are
  instructions (LIB$EMUL, LIB$INSQHI, LIB$MOVTC, ...). govax implements
  these routines with the code of the CPU itself, so the cases check that
  code too.
- `testdata/trace73` checks the trace trap, and `testdata/tb70` checks the
  exceptions and traps as VMS reports them to a program.
- Beyond the probes, every program in the FORTRAN corpus has been built by
  the VMS MACRO assembler and linker and run on VMS, and so has FTNRTL, the
  govax run-time library for FORTRAN. On VMS they produce the same output as
  on govax (except for differences that the tests list). DUNGEON, a large
  FORTRAN game, plays a scripted game identically on both systems, to the
  byte.

Below the oracle tests are the unit tests of the `cpu` package, some 70
files, which check instructions against the descriptions in the manual, and
the table against its format lines.

govax knowingly differs in the following ways:

- **`PSL<FPD>` isn't modeled.** The long instructions run whole or restart
  (section 4.3). When EDITPC aborts part way, VMS reports the abort with FPD
  set and the registers part way, and govax reports it with neither.
- **CHMx skips one check:** that the new stack has room for the frame of the
  exception.
- **No PDP-11 compatibility mode,** and no machine checks or power failures:
  the govax hardware does not fail.
- **One processor.** The interlocked instructions interlock nothing.
- **Choices where the manual specifies UNPREDICTABLE:** an octaword in R12
  or above is a reserved addressing mode fault, and the result of DIVP with
  an invalid digit differs from the result on the VAX 8600.
- **The services aren't VAX code.** A program that traces itself through a
  system service or a LIBRTL routine sees the few stub instructions of govax
  where VMS would show its own code (section 10).

## 5. Memory: layout, translation, and faults

This section describes the memory of the VAX as govax builds it:

- physical memory
- the page tables, and how an address is translated through them
- the caches that make translation fast
- the layout that INITIALIZE/MEMORY creates for the system and the first
  process
- what happens when a page is not in memory

VMS paging, which decides what happens to pages over time, is the subject of
section 6. This section describes the mechanism that paging depends on. When
paging is off (the default), this mechanism is the whole of memory
management.

### 5.1 Physical memory

Physical memory is the `ram` field of `vm.Memory`, a Go byte slice in which
`ram[n]` is physical address `n` (section 3.2). The `INIT/VAX` command in
STARTUP.COM sets its size: 16,384 pages, which is 8 MB, unless
`vax.memory.size` specifies another size. A page of physical memory is a
*page frame*, or just a *frame*, and is named by its *page frame number*
(PFN): frame `n` is bytes `n*512` to `n*512+511`.

A `vm.FrameAllocator` hands out frames and takes them back (`vm/frames.go`).
When paging is off, the allocator is a bitmap, with one flag for each frame,
and it hands out the lowest free frame. A frame that is given back is
cleared at once, so every frame that is handed out reads as zeros. When
paging is on, the allocator is the VMS PFN database, which knows whose page
each frame holds (section 6). In both cases, frame 0 is never handed out,
because it is the first page of S0.

While MAPEN is 0, as it is from `INIT/VAX` until INITIALIZE/MEMORY turns it
on, there is no translation at all: every address is physical. Even when
mapping is on, the processor reads a few structures by physical address, and
govax reads them the same way (`Memory.LoadPhysical` and `StorePhysical`):

- the system page table (at SBR)
- the system control block (at SCBB)
- the hardware PCB of a process (at PCBB)

Beside RAM are two more buffers, the ROM and the NVRAM of the console, each
with a physical base address beyond the end of RAM. The emulated hardware
supports ROM and NVRAM, but govax has no command that loads either of them
into physical memory. Every physical access goes through `phys`
(`vm/memory.go`), which looks in RAM, then the ROM, then the NVRAM, and
reports a `*vm.PhysicalAddressError` for any other address. Nothing in the
govax VMS maps them.

### 5.2 Page table entries

A page table entry is a longword (`vm.PTE`, `vm/pte.go`):

```text
 31  30-27  26  25  24-23  22-21  20-0
  V  PROT   M   -   OWN    S      PFN
```

- **V**, valid: the page is in memory, in frame PFN. The rest of this list
  describes a valid PTE. An invalid PTE keeps PROT and OWN, and uses the
  other bits to record where the page is (section 5.7).
- **PROT**, the protection code: which access modes may read and write the
  page.
- **M**, modified: the hardware sets it on the first write to the page, so
  that the operating system knows which pages must be written back.
- **OWN**, the owner: the access mode that the page belongs to. The hardware
  ignores it. The VMS system services check it, so that, for example,
  `$DELTVA` from user mode cannot delete a page that kernel mode created.
- **S**, 2 bits for the use of the operating system.
- **PFN**, the frame, 21 bits: up to a gigabyte of physical memory.

The protection code is 4 bits that name who may read and who may write. The
name of a code states this directly: `URKW` is "user read, kernel write".
There are 15 codes:

| Code | Name | May read | May write |
| --- | --- | --- | --- |
| 0 | NA | no mode | no mode |
| 1 | — | reserved: the architecture leaves it unpredictable | |
| 2 | KW | kernel | kernel |
| 3 | KR | kernel | no mode |
| 4 | UW | every mode | every mode |
| 5 | EW | kernel, executive | kernel, executive |
| 6 | ERKW | kernel, executive | kernel |
| 7 | ER | kernel, executive | no mode |
| 8 | SW | kernel to supervisor | kernel to supervisor |
| 9 | SREW | kernel to supervisor | kernel, executive |
| 10 | SRKW | kernel to supervisor | kernel |
| 11 | SR | kernel to supervisor | no mode |
| 12 | URSW | every mode | kernel to supervisor |
| 13 | UREW | every mode | kernel, executive |
| 14 | URKW | every mode | kernel |
| 15 | UR | every mode | no mode |

Codes 2, 3, and 5 to 15 follow a formula: bits 3–2 are the least privileged
mode that may read, and bits 1–0, complemented, are the number of modes that
may write, counting outward from kernel. (UW, code 4, is the exception. It
occupies the place of a code that would contradict itself under the
formula.) A mode that may write may always read. `Protection.allows`
computes the answer, and the translation buffer keeps the answer for every
code and mode in a table (`protGrants`, `vm/tb.go`).

### 5.3 Translating an address

`Memory.Translate(cpu, addr, access)` (`vm/translate.go`) converts a virtual
address into a physical address for a read or a write in the current mode of
the CPU, or fails with the fault that the VAX would take. These are its
steps in order, without the caches (section 5.4):

1. **Mapping off?** If MAPEN is 0, the address is physical, and `Translate`
   returns it.
2. **Split the address.** Bits 31–30 are the region, bits 29–9 are the page
   number within the region, and bits 8–0 are the byte within the page.
3. **Check the length.** The length register of each region bounds its page
   table. A P0 page must be below P0LR, and an S0 page below SLR. P1 grows
   down, so its table describes only its top pages, and P1LR is the lowest
   page that the table describes: a P1 page must be at or above P1LR. S1
   does not exist, and every S1 address fails this check. A failure is an
   access violation with the *length* bit of the reason mask set.
4. **Find the PTE.** The PTE of an S0 page is at `SBR + 4*page`, a physical
   address. The PTE of a P0 page is at `P0BR + 4*page`, but P0BR is an S0
   *virtual* address, because the process page tables are in S0. The address
   of the PTE must therefore be translated first, through the system page
   table. This is the one recursion in the whole walk. P1 works the same
   way, from P1BR, which is where entry 0 of P1 *would* be. Only the entries
   from P1LR up exist.
5. **Check the protection**, against the current mode of the CPU, before the
   valid bit. An invalid PTE has a protection too, and when both checks
   would fail, the access violation takes precedence over the page fault.
6. **Valid?** If the PTE is not valid, the page must be brought in (section
   5.7). If it cannot be brought in, the access is a *translation not valid*
   fault.
7. **Set M.** On a write to a page whose M bit is clear, set the bit in the
   PTE in memory.
8. **Answer:** `PFN*512 + offset`.

The recursion in step 4 is a read that the processor performs on its own
behalf. The VAX performs it in kernel mode, regardless of the mode of the
access (the *VAX Architecture Reference Manual*: "fetch by system space
translation algorithm, including length and kernel mode access checks"). An
access by a user program to its own P0 therefore succeeds even when the page
that holds its page table is one that only kernel mode may read, as the page
table pages of VMS are. The govax `translatePTE` function performs the same
kernel-mode read. If the reference to the PTE itself fails (its S0 page is
past SLR, allows no access even to kernel mode, or is not valid), the fault
reports the original address, with the *PTE reference* bit of the reason
mask set.

The following example walks through one translation, in process 1 after
startup with paging off. A user-mode program reads address `00000A10` for
the first time (every number is hexadecimal):

```text
  address 00000A10: region 0 (P0), page 5, byte 010

  page 5 < P0LR (4000)                                     length is fine
  PTE address: P0BR + 4*5 = 80008C00 + 14 = 80008C14        an S0 address
    S0 page 46 < SLR (2000)
    its PTE, at SBR + 4*46 = 00000C00 + 118 = 00000D18:  F0000046
      valid, URKW, frame 46: kernel may read it           (step 5, as kernel)
    80008C14 is physical 00008C14
  the PTE at physical 00008C14:  21800000
    invalid, UW, owner user, frame 0: demand zero         (step 5: user may read)
  not valid: give it a frame (5.7), say frame n;
    the PTE becomes A1800000 + n
  physical address: n*512 + 010
```

A later write sets M, and the PTE becomes `A5800000 + n`.

A failed translation is a `*vm.TranslationFault`. It holds its `Kind`
(`AccessViolation` for a length violation, `ProtectionViolation`, or
`TranslationNotValid`), the address, and the reason mask (1 for a length
violation, 2 for a PTE reference, 4 for a write). The CPU converts it into
the access violation of the VAX (SCB offset `20`) or the
translation-not-valid fault (`24`), with the mask and the address as its two
parameters (section 4.5). The govax VMS signals both to the program as
`SS$_ACCVIO`, with the mask and the address, as VMS does for a page that
cannot be made valid.

Not every reader of memory is an instruction, and `vm` has methods for each
kind of reader:

| Method | For | How it differs |
| --- | --- | --- |
| `Translate`, `LoadLongword`, `StoreByte`, ... | the operands of instructions, and Go code acting as the running process (a service reading its arguments) | the mode of the CPU; the caches; an invalid page brought in |
| `ProbeTranslate` | Go code that must not grow the user stack: the debugger's reads, the buffer checks of `$QIO` | the same as `Translate`, without the stack expansion (section 6) |
| `ProbeAccess` | PROBER and PROBEW | reads the protection of the PTE, and nothing more: an invalid page is not brought in |
| `LookupPTE`, `StorePTE` | Go code that reads or changes a PTE: the services, the SHOW PAGE and SET PTE commands of the debugger | the PTE itself, with no access check |
| `TranslateIn`, `LoadIn`, `StoreIn`, `LookupPTEIn`, `StorePTEIn` | Go code that reaches a process that is not running: a mailbox message copied into the buffer of a waiting reader, an image loaded into a new process | the tables of another process, named by a `vm.AddressSpace`; kernel mode; no caches |
| `LoadPhysical`, `StorePhysical` | the PCB, the SCB | no translation |

The console reads and writes memory in kernel mode, regardless of the mode
that the CPU is in (`Machine.withKernelMode`, `machine/machine.go`). This is
how EXAMINE, DEPOSIT, and the image loader reach pages that a user program
cannot. The debugger of a process (section 7.22) is the exception: its
EXAMINE and DEPOSIT read and write in user mode, as its program does
(`withDebugMode`).

An access that fits in one page is one translation. An access that crosses a
page boundary (a longword at `000001FE`, for example) is done a byte at a
time, and each byte is translated separately (`vm/storage.go`), so each page
is checked.

### 5.4 Fast translation: the TB, the STC, and the fetch window

A walk requires several memory reads, and nearly every instruction requires
one or more translations. Like the VAX, govax remembers recent answers.
These caches change only the speed. With or without them, every access
receives the same answer, provided that they are emptied whenever a PTE that
they might hold changes.

**The translation buffer** (`vm/tb.go`) has 128 entries. The slot of a page
is its region times 32 plus the low 5 bits of its page number. Each region
therefore has 32 slots, and two pages with the same low bits share a slot,
each replacing the other. An entry holds the page number, the address of the
frame, the protection code, the modify bit, and, worked out from the code,
how much access each of the 4 modes has. An entry hits when it holds the
page and its grant for the current mode allows the access. There is one
exception: a write to a page whose M bit is clear misses, so that the walk
sets M in the PTE. The entries are emptied in the following ways:

- MTPR to TBIA empties all of them, and MTPR to TBIS empties one.
- `StorePTE` empties the entry of the page that it changes.
- A process switch empties only the P0 and P1 slots, because S0 is the same
  in every process.

A nonzero TBDR, the TB disable register, stops lookups, although the walk
continues to fill entries.

**The sequential translation cache** (the STC) is a single slot in front of
the TB. It holds the last page that was translated, and what the current
mode may do with it. Most accesses are to the same page as the access
before, and the STC answers those with one comparison. It is emptied when
the TB is emptied, at every fault, and at every change of mode
(`Memory.InvalidateProtection`, called from REI, CHMx, exception and
interrupt delivery, and AST delivery). The kernel-mode read of a process PTE
(section 5.3) neither uses nor fills it, because its contents apply to the
current mode.

**The instruction-fetch window** (`vm/fetch.go`) is a third cache, for the
instruction stream alone. It is one page of code, translated once, which the
decoder reads directly out of RAM until the PC leaves the page. Data
accesses cannot evict it. It is emptied when the STC is emptied, and also
before each instruction if MAPEN or the mode has changed since the window
was filled (`SyncFetchWindow`). It holds a physical address, not a copy, so
when code writes into itself, the change is seen at once.

The SHOW TB command of the debugger shows the entries of the TB and how
often each cache hit.

### 5.5 The layout that INITIALIZE/MEMORY builds

`INITIALIZE/MEMORY` (`VMInit` in the code, `machine/vminit.go`) builds the
memory layout of a VMS system. STARTUP.COM runs it with paging off as

```text
$ initialize/memory /p0=16384 /p1=8192 /s0=8192 /ksp=20 /esp=8 /ssp=32 /isp=4
```

after `INIT/VAX` has created 8 MB of memory. INITIALIZE/MEMORY starts from
scratch: it deletes every process except process 1, and creates a new
`vm.Memory` (so physical memory is all zeros), a new engine, and a new
`corevms.System`. Then, with MAPEN still 0, it builds the system page table.
S0 page `n` maps frame `n` for every page of S0, and each page is `URKW`. S0
is therefore the whole of physical memory, in order, and anything that the
processor reads by physical address (the system page table, the SCB) is at
the same offset in S0. For the same reason, S0 cannot be bigger than
physical memory when paging is off. INITIALIZE/MEMORY then lays out the rest
of S0 from its first page, sets the registers, and turns MAPEN on. With the
sizes from STARTUP.COM, the result is:

| S0 addresses | Pages | Protection | What |
| --- | --- | --- | --- |
| `80000000`–`80000BFF` | 6 | URKW | the VMS V1 system service vector: a stub for each service that jumps to its entry in the P1 vector, for images linked before VMS V4 (section 10) |
| `80000C00`–`80008BFF` | 64 | URKW | the system page table: SBR `00000C00`, SLR `2000` |
| `80008C00`–`80018BFF` | 128 | URKW | the P0 page table of process 1: P0BR `80008C00`, P0LR `4000` |
| `80018C00`–`80020BFF` | 64 | URKW | the P1 page table of process 1: P1BR `7F820C00`, P1LR `1FE000` |
| `80020C00`–`800233FF` | 20 | URKW | the kernel stack: KSP `800233FC` |
| `80023400`–`800235FF` | 1 | NA | a guard page |
| `80023600`–`800245FF` | 8 | EW | the executive stack: ESP `800245FC` |
| `80024600`–`80024DFF` | 4 | URKW | the interrupt stack: ISP `80024DFC` |
| `80024E00`–`80024FFF` | 1 | URKW | `CONSOLE$SCRATCH`, a page for code that is built by hand. govax itself keeps nothing there |
| `80025000`–`800251FF` | 1 | URKW | the first page of shim stubs (section 10) |
| `80025200`–`800253FF` | 1 | URKW | the system control block: SCBB `00025200` |
| `80025400`–`800263FF` | 8 | UW | the string pool: string literals that the console and debugger turn into descriptors (KW, cleared and unused, in a multiuser system) |
| `80026400`–`800277FF` | 10 | URKW | the microkernel, which the ASM command in STARTUP.COM puts here |
| `80027800`–`803FFFFF` | 7876 | URKW | the S0 pool |

A stack grows down, so each of these stack pointers starts at the last
longword of its region. A guard page below the executive stack turns an
overflow into a fault, so that the overflow does not write over the pages
below. ISP, like the other stack pointers, is an S0 virtual address: the
interrupt stack is mapped as every other stack is, and taking it does not
change MAPEN.

The other 2 stacks are in P1, as on VMS, where each process has its own
(section 5.6):

| P1 addresses | Pages | Protection, owner | What |
| --- | --- | --- | --- |
| below `7FE00000` | the size that the image asks for | UW, user | the user stack: USP `7FE00000` |
| `7FFE9600`–`7FFE97FF` | 1 | KR, kernel | a guard page |
| `7FFE9800`–`7FFED7FF` | 32 | URSW, supervisor | the supervisor stack: SSP `7FFED800` |
| `7FFEDC00`–`7FFEDDFF` | 1 | URKW, kernel | the image driver: the procedure that starts the image of the process (section 11) |
| `7FFEDE00` up | | URKW, kernel | the P1 system service vector (section 10) |

The supervisor stack is the stack of the command interpreter, which on VMS
runs in supervisor mode while the image that it runs is in user mode. Its
address and its size are those of VMS 7.1. Every mode can read the stack,
and only supervisor mode and the modes inside it can write it. The PTE of
each of its pages names supervisor mode as the owner of the page, and the
services that change a page for user mode (`$CRETVA`, `$DELTVA`, `$SETPRT`)
refuse a page that a more privileged mode owns, with SS$_PAGOWNVIO. A
program can therefore read the stack of its command interpreter, but cannot
write it, protect it, or delete it. SSP starts at the high end of the stack,
not at its last longword: a push subtracts first. `docs/MODE-STACKS.md` has
the details.

The page below the vector holds the *image driver*, the short procedure that
RUN writes to start an image (section 11). The driver stays in use while the
image runs, because the first frame of the image returns into it. Each
process therefore needs a driver of its own, and each process has one at the
same address, `7FFEDC00` (`corevms.ImageDriverPage`), in its own P1. No
process can reach the driver of another process. Every mode can read the
page, because the image executes the driver in user mode. Only kernel mode
can write the page, and kernel mode owns it, so the same services refuse it
with SS$_PAGOWNVIO. A program can therefore read its driver, but cannot
change it or delete it. The page is a demand-zero page that exists from the
creation of the address space. It receives a frame at the first RUN of the
process, and it is released with the address space. VMS has no such page:
its command interpreter, whose code is also in P1, calls the image.

The S0 pool (`corevms/s0pool.go`) supplies the system-space structures of
every later process: its page tables, its kernel and executive
stacks, and a page for its hardware PCB. An allocation is a run of whole
pages, taken first fit from the bottom of the pool. The pool records the
process that the run belongs to and its purpose, so that SHOW MEMORY can
list the runs and the deletion of a process can return all of its runs to
the pool. A run that is handed out is cleared, and the protection of its
pages is set back to URKW, so that the guard page of a stack does not follow
its page to the next owner. At these sizes, a process needs 206 pages (a
192-page table area, 13 stack pages, and the page of the PCB), so 38
processes fit beside process 1. The pages of the microkernel are claimed
from the bottom of the pool as ASM deposits them (`ClaimS0`).

When paging is on, the regions of INITIALIZE/MEMORY cost virtual space, not
frames, and INITIALIZE/MEMORY sizes them for processes: 19,456 pages for
`P0`, 5,120 for `P1`, and 16,384 for `S0`, unless the configuration
specifies other sizes. Only the pages of its own layout have frames. An S0
pool page has no frame (its PTE is all zeros, which allows no access) until
the pool hands it out. Section 6 describes the rest.

Where the govax layout differs from the VMS layout, the reason is that the
machine is also a console:

- VMS keeps the kernel, executive, and supervisor stacks of each process in
  its P1 space. govax keeps only the supervisor stack there. The kernel and
  executive stacks of process 1 are where INITIALIZE/MEMORY lays them out,
  and those of every other process are in the S0 pool. They are always
  mapped, so a kernel or executive stack never faults. Only kernel-mode and
  executive-mode code can write them, and in govax that code is the
  microkernel and Go. The supervisor stack serves code that runs for a
  user, so each process needs one that no other process can reach.
- The kernel stack of process 1 is URKW, where the VMS kernel stack is
  kernel-only. When the console CALLs code in kernel mode, it builds the
  call frame on the kernel stack. Code that drops to user mode with REI, as
  many of the govax test programs do, reads that frame with its last RET.
  (RUN, after the initialization of the microkernel, builds no frame of the
  console. It starts the image in user mode on the user stack, section
  11.10.) The kernel stack of every other process is kernel-only (KW), as on
  VMS (`corevms/stacks.go`).
  S0 is shared by every process, so a kernel stack that user mode could read
  would show the kernel frames of one process to every other process. No
  other process needs to read its own kernel stack, because each image
  starts from its user stack.
- There is no guard page below the kernel stack or the interrupt stack.
- S0 holds console structures that VMS does not have: the scratch page, the
  shim pages, and the string pool. A multiuser system closes the string pool
  once process 1 is the job controller (`machine/stringpool.go`). Every
  process would share the pool, so its pages are cleared and made
  kernel-only, and a quoted string in an expression is refused
  (`CLI_POOLCLOSED`).
- Most of S0 is readable from user mode, where VMS keeps much of it
  kernel-only. User-mode code runs the system service vectors and the shim
  and CLI stubs there, and an instruction fetch on a VAX is a read. The
  pages that hold the state of one process are closed to user mode: its
  hardware PCB and kernel stack are kernel-only, and its executive stack is
  EW. The kernel stack of process 1 is the exception described above.

### 5.6 Process space: P0 and P1

The P0 and P1 page tables of process 1 are the ones that INITIALIZE/MEMORY
built. Every other process receives a *table area* from the S0 pool
(`System.BuildAddressSpace`, `corevms/addrspace.go`). The area is laid out
as VMS lays out its own: the P0 table is at the bottom of the area and grows
up, and the P1 table is at the top and grows down, so that either region may
grow into the room between them. (The regions grow only when paging is on.
When paging is off, each region keeps the size that it was created with.)

Every page of a new process starts as `ProcessPTE` creates it: invalid, with
a frame of 0 (demand zero, section 5.7), UW, and owned by user mode. Page 0
of P0 is the exception. It allows no access and is owned by kernel mode, so
that a program that follows a null pointer faults and does not read whatever
is at address 0.

With the sizes from STARTUP.COM and with paging off, P1 is laid out as
follows:

```text
  7FFFFFFF  ┐
            │  unused
  7FFEDE00  ├─ the P1 system service vector: a few pages, URKW, owned by
            │  kernel mode, shared by every process
            │  unused
  7FE00000  ├─ the user stack's top, every process's USP; the stack grows
            │  down, with 1024 pages kept for it
  7FD80000  ├─ P1 expansion ($EXPREG of region 1, SEC$M_EXPREG sections)
            │  grows down from here
  7FC00000  ┘  P1's low end: P1LR is 1FE000
```

The system service vector is the one piece of P1 that every process shares.
The `.P1VECTOR` directive of the microkernel writes a tiny procedure at the
fixed VMS address of each service: an entry mask of 0, `XFC #^X7A`, and RET
(section 10). Those pages are deposited once, in process 1, and the P1 of
every later process maps the same frames (`ShareP1`, `mapShared`), so a
service that is called from any process runs the same two instructions. In
every process, the pages are URKW and owned by kernel mode, as VMS maps its
P1 system service vectors (*VAX/VMS Internals and Data Structures*, Table
26-4b), so no user-mode program can change them or delete them. When paging
is on, they are system pages, which are never paged.

The VMS P1 holds much more: the inner-mode stacks, the image I/O segment,
the data of the command language interpreter, the channel table, and the
per-process common area. In govax, those are in S0 (the stacks) or in Go
(channels, the internal structures of RMS, DCL). A program cannot tell the
difference, as long as it reaches them through the services, as a VMS
program must.

### 5.7 Invalid pages: the pager hook

When a translation finds a valid bit clear (after the protection check,
which an invalid PTE also answers), the page must be brought in. The invalid
PTE records where the page is, in one of the forms that section 14.1.1 of
*VAX/VMS Internals and Data Structures* defines. Two bits distinguish the
forms: bit 26 (TYP0, in the place of the modify bit) and bit 22 (TYP1, one
of the software bits):

| TYP1 | TYP0 | Bits 21–0 | The page is |
| --- | --- | --- | --- |
| 0 | 0 | frame 0 | demand zero: its first touch gives it a frame of zeros |
| 0 | 0 | a frame | in transition: out of the working set, but still in that frame (paging on only) |
| 0 | 1 | a process section table index | a page of a section of a file that this process mapped: the index names the file and block |
| 1 | 0 | a global page table index | a page of a global section, shared with other processes |
| 1 | 1 | a page file block | in the page file, at that block (paging on only) |

`vm/pager.go` reads and creates each form (`SectionPTE`, `GlobalPTE`,
`PageFilePTE`, `TransitionPTE`, `ValidPTE`, and the tests `SectionIndex`,
`GlobalIndex`, ...).

The role of the hardware ends at the fault. What a page fault *does* is the
responsibility of the operating system. In govax, that responsibility is
behind the `vm.Pager` interface (section 2.5):

```go
type Pager interface {
    // PageIn returns the PTE the faulting page should now have, valid
    // and pointing at a frame holding the page's contents, or false if
    // it can't be brought in (the access then faults).
    PageIn(f PageFault) (PTE, bool)
}
```

`Memory.pageIn` passes the fault to the installed pager, and writes the PTE
that the pager returns back to the page table before the translation
continues. The instruction that touched the page therefore never sees a
fault: the page is brought in between step 6 and step 7 of the walk, and the
access completes as if the page had always been there. On a real VAX, the
fault is taken, the VMS pager runs, and the instruction runs again. govax
does the same work without the round trip, because its pager is Go code that
needs no instructions to run. (A page that the pager cannot bring in, such
as a section page that it cannot read, is a real translation-not-valid
fault.)

The pager is `corevms.System`, which each new `System` installs
(`corevms/system.go`). Its `PageIn` method is in `corevms/filesec.go`. When
paging is off, it does one of 3 things, according to the form of the
PTE:

- **Demand zero:** it allocates a free frame (which reads as zeros) and
  makes the PTE valid, pointing at that frame. When paging is off, any
  invalid PTE that does not belong to a section or a global page is treated
  as demand zero.
- **A private section page:** it reads the block of the file that holds the
  page into a new frame. `$CRMPSC` of a file that was opened with the user
  file open option of RMS leaves the PTE of each page in the section form,
  pointing at an entry of the section table of the process (the file, its
  first block, the first page). The first touch reads the block. A modified
  page is written back when it is unmapped, or by `$UPDSEC`.
- **A global page:** it finds the page of the section in the global page
  table. The page is read from the file of the section the first time that
  any process touches it (or is given zeros, for a section in the page
  file). After that, every process that maps the section shares the frame.

When paging is off, a page that has been brought in stays until it is
deleted: nothing removes it. When paging is on, the pager does a great deal
more (working sets, soft faults, the page file, read clustering), which
section 6 describes. If there is no pager at all, as in the tests of `vm`
itself, `validatePage` treats every invalid page as demand zero.

One more hook is beside the pager: the *stack expander*
(`SetStackExpander`). A user-mode access just below the low end of P1 (a
stack that grows past its pages) is a length violation, unless the expander
first lowers P1LR to cover it. This expansion belongs to the address space
that is created on demand when paging is on (section 6).

### 5.8 Differences from VMS

The hardware in this section is the hardware of the VAX: the PTE, the
protection codes, the translation walk and its order of checks, the faults
and their parameters, and the invalidation of the TB by TBIA, TBIS, and a
process switch. The system above it has the shape of VMS but is simpler.
These are the differences that a program could notice:

- **No S1 region.** No VAX used it either.
- **The inner-mode stacks are in S0, not P1** (section 5.5). The stacks of
  process 1 are where INITIALIZE/MEMORY lays them out. The stacks of every
  other process are a run of S0 pool pages, which receive their frames when
  the process is created. In both cases they never fault, whether paging is
  on or off. P1 holds the user stack, the system service vector, and
  anything that a program maps there (section 5.6).
- **The kernel stack of process 1 is readable from user mode** (URKW), for
  the CALL frame of the console (section 5.5). The kernel stack of every
  other process is kernel-only, as on VMS. In a multiuser system, process 1
  is the job controller, and the session of each user is a process of its
  own.
- **No guard page below the kernel and interrupt stacks.** An overflow of
  either stack writes over the pages below it. The executive and supervisor
  stacks have guard pages, so an overflow of either one faults.
- **Most of S0 is readable from user mode**, where VMS keeps much of it
  kernel-only, because user-mode code runs the system service vectors and
  stubs there. The hardware PCB and the privileged stacks of a process are
  not readable from user mode, except for the kernel stack of process 1
  (section 5.5).
- **S0 holds the console's own pages**: the VMS V1 system service vector at
  its start, the scratch page, the shim pages, and the string pool, which a
  multiuser system closes.
- **A page fault completes the access** and does not restart the instruction
  (section 5.7). A program cannot see the difference unless it counts
  faults, and the pager counts faults as VMS counts them.
- **The caches have sizes that govax chose.** The TB size of a real VAX
  varies by model. Only a program that times itself could tell the
  difference.

## 6. VMS paging

Section 5 ended with a page that is brought in on its first touch and kept
until it is deleted. Memory management needs nothing more while the pages of
every process fit in physical memory, and govax runs that way by default.
VMS does more. It assigns each process a *working set*, a limited number of
pages that the process may hold in memory at once. When a process touches a
page past that limit, VMS removes another page of the process from memory
and keeps its contents in a place from which they can be fetched back. As a
result, a program can use more memory than its share of the machine, and
many programs can share a small machine. This section describes that
machinery as govax builds it. The design follows *VAX/VMS Internals and Data
Structures* (chapters 14 to 17, cited here as "the book"), and it was
checked against a VMS 7.1 VAX wherever a probe could show the answer.

One switch controls all of it. The first subsections follow the life of a
page:

- the record that is kept for each frame (section 6.2)
- the working set that the page lives in (section 6.3)
- the fault that brings the page in and the step that removes it (section
  6.4)
- the writer that saves the contents of the page and the file that holds
  them (section 6.5)
- the reclaimer that keeps frames free (section 6.6)
- the quota that limits the use of the file (section 6.7)

The later subsections describe the larger structures that are built on
these: global sections (section 6.8), reading several pages at once (section
6.9), images that are mapped instead of copied (section 6.10), and address
space that exists only where it has been created (section 6.11). The last
subsection lists what govax omits.

### 6.1 The paging switch

The `vax.sysgen.paging.enable` setting turns paging on. Paging is off unless
the setting is true. INITIALIZE/MEMORY reads the setting, and its `/PAGING`
and `/NOPAGING` qualifiers override it. The choice lasts until the next
INITIALIZE/MEMORY. When paging is off, nothing in this section happens, and
a program sees only what section 5 describes. The following table shows what
changes when paging is on:

| | Paging off | Paging on |
| --- | --- | --- |
| Frames | a bitmap, lowest free first, cleared when freed | the PFN database: free and modified lists, each frame's owner and backing store (6.2) |
| A process's pages in memory | every valid page, until deleted | its working set, at most its limit (6.3) |
| Invalid PTE forms | demand zero, section, global | those, and transition and page file (5.7) |
| Modified pages | written back only when unmapped or by `$UPDSEC` | written by the modified page writer, to their files or the page file (6.5) |
| Running an image | copied into P0 | mapped: read page by page as it's touched (6.10) |
| P0LR and P1LR | the tables' full lengths, fixed | the pages that exist; services lengthen and shorten them (6.11) |
| INITIALIZE/MEMORY's regions | S0 fits in physical memory, every S0 page mapped | sized for processes; only its own layout's S0 pages have frames |

The tuning of paging comes from the VMS SYSGEN parameters. govax has no
SYSGEN command. Instead, each parameter is a configuration key that has the
name of the parameter in lowercase. `internal/machine/sysgen.go` reads the
keys into a `corevms.Sysgen`, and each new `System` receives that structure
through `SetSysgen`:

| Key `vax.sysgen.` | Default | What it governs |
| --- | --- | --- |
| `minwscnt` | 20 | the smallest working set limit (6.3) |
| `pql_dwsdefault`, `pql_dwsquota`, `pql_dwsextent` | 294, 588, 16400 | a created process's working set default limit, quota, and extent when its quota list names none; when set, they also replace the account values of a process that logs in (the SYSTEM account of process 1: 512, 1024, 16400) |
| `pql_dpgflquota` | 16400 | the same for the paging file quota of a job (the SYSTEM account of process 1: 40960) (6.7) |
| `growlim` | 63 | past its quota, a working set grows only while more frames than this are free (6.3) |
| `tbskipwsl` | 8 | how many pages still in the TB that replacement skips (6.3) |
| `freelim`, `freegoal` | 32, 200 | the reclaimer wakes below the first and works up to the second (6.6) |
| `mpw_hilimit`, `mpw_lolimit` | 500, 32 | the modified page writer's thresholds (6.5) |
| `mpw_wrtcluster` | 120 | the most pages the writer writes at once (6.5) |
| `paging.file`, `paging.size`, `paging.defer` | the system volume's, 32768, false | the page file: its name, its size in blocks, and whether to wait for the first need to open it (6.5) |
| `gblsections`, `gblpages`, `gblpagfil` | 128, 4096, 4096 | the global section limits (6.8) |
| `pfcdefault` | 32 | how many pages a hard fault reads at once (6.9) |
| `virtualpagecnt` | P0 plus P1's sizes | a new process's P0 and P1 pages together (6.11) |

The `paging.enable`, `paging.file`, `paging.size`, and `paging.defer` keys
exist only in govax, because VMS has no parameter for them. Some values of a
`corevms.Sysgen` set the starting state of a process: its working set sizes
and the paging file quota of its job. These values are copied into the
process when it is created, so SET WORKING_SET changes one process only.

One choice affects all of it: govax paging is **synchronous**. On VMS, a
page read or write is an I/O request, and the faulting process waits for it
in the scheduler (in the PFW state, "page fault wait"). The modified page
writer and the swapper are separate processes. In govax, every page read and
write completes inside the operation that needs it, and the writer and the
reclaimer are Go functions that are called at the right moment. No process
ever waits for paging, and nothing that a program can see depends on how
long a disk operation takes.

### 6.2 The PFN database

VMS keeps a record for every frame of physical memory, indexed by the frame
number. These records are the *PFN database* (section 14.2 of the book). In
govax, the database is `paging.Database` (`internal/paging/database.go`).
When paging is on, it is the frame allocator that section 5.1 mentions
(`pagingFrames` in `vm/frames.go`). The database is kept entirely in Go. The
VMS database is in system memory, but nothing that a VAX program can do
depends on its layout, so the govax database is a slice of records. Each
record is a `paging.Entry`, which holds the following fields:

- **State**: `Active` (in use), `Free` (on the free page list), or
  `Modified` (on the modified page list).
- **Type**: a `ProcessPage` (a page of the P0 or P1 space of a process), a
  `GlobalPage` (a page of a global section, section 6.8), or a `SystemPage`
  (a page that is never paged).
- **Owner**, while the frame is *tied* to a virtual page: the page that the
  frame holds. For a process page, the owner is the PID of the process and
  the address of the page. For a global page, it is the serial number of the
  section and the offset of the page in the section. No two frames of one
  type have the same owner.
- **Backing**: where the contents of the page come from and go back to. Its
  `Kind` is `NoBacking`, `PageFile` (with a block, or 0 for "not written
  yet"), `SectionFile` (with a process section table index and the block in
  the file), or `GlobalSection` (with a global page table index).
- **RefCount**, the number of reasons to keep the frame active (a working
  set that holds the page is one reason). A global page also has
  **ShareCount**, the number of process PTEs that are valid on the frame.
- **SavedModify**: the contents of the frame differ from its backing store.
  The modify bit is in each PTE, and the PTE of a frame can come and go. The
  saved bit collects the modify bit, so that the frame records that it must
  be written.

The two lists are threaded through the database (the FLINK and BLINK arrays
of VMS are two slices here), so a frame can leave from the middle of a list
in constant time. The life of a frame consists of 5 moves, and each move is
a method:

| Move | From | To | When |
| --- | --- | --- | --- |
| `Allocate` | the free list's head | active | a page needs a frame (only the free list supplies frames: a modified one must be written first) |
| `Release` | active | the modified list's tail if its saved modify bit is set, else the free list's tail | the last reason to keep it goes, as when its page leaves a working set |
| `Reclaim` | either list | active | its page, in transition, is touched again: a soft fault, no I/O |
| `Cleaned` | the modified list | the free list's tail | the writer has written it |
| `Delete` | active, or either list | the free list's head | its page is deleted |

When `Release` sends a frame to a list, the frame *keeps its contents and
its tie*. The PTE of a process page changes to the transition form (section
5.7), which names the frame. The PTE of a global page is handled differently
(section 6.8). Only `Delete` unties a frame. It puts the frame at the head
of the free list, to be used first, because nothing can ever fault the frame
back.

As a result, a released frame waits on the free list as long as it can,
behind every frame that was released before it, and the page that it holds
can be faulted back cheaply during all that time. When `Allocate` finally
reuses the frame, the frame is still tied to its old page, and the PTE of
that page must stop naming the frame. The database cannot do that itself,
because it knows nothing of PTEs. Instead, it calls a `TieBreaker`, which is
`corevms.System.BreakTie` (`corevms/workingset.go`). `BreakTie` changes the
PTE of the old page to the form that indicates where the contents of the
page are now (`backingPTE`): a section table index, a global page table
index, or a page file block. The next touch of the page then reads the
contents back. A frame is cleared as it is handed out, unless the caller
fills it (`vm.FrameClaim.Fill`, for a page that is read from a file),
because frames on these lists keep their contents.

Every frame is claimed with a `vm.FrameClaim` that identifies the page that
the frame is for (`corevms/frames.go`). Frames that are never paged are
system pages, which are tied to nothing:

- the S0 pages that INITIALIZE/MEMORY lays out (`Reserve`, frame `n` for S0
  page `n`)
- the pages of the S0 pool, as the pool hands them out
- the pages of the page tables of every process
- the frames of the P1 system service vector, which every process maps
  (`MakeSystem` turns them into system pages after process 1 has created
  them)

Therefore page tables never fault. Section 6.12 describes how that differs
from VMS.

`Database.Check` verifies the rules of the database: the links of each list
agree in both directions, each frame is in exactly one place, no two tied
frames share an owner, and the counts match. The tests run it after every
operation.

### 6.3 Working sets

The working set of a process is the set of pages that the process holds
valid in its page tables. VMS keeps it as a list, the *working set list*,
and the length of the list is the *working set limit*. In govax, the list is
`paging.WorkingSet` (`internal/paging/workingset.go`). Each process has one,
which is created at its first use (`Environment.WorkingSet`,
`corevms/workingset.go`). Each entry names a page by its address and
indicates whether it is a global page. The list holds no frames or PTEs.

The list has 2 parts:

```text
  entries 0 .. dyn-1      locked pages ($LKWSET, $LCKPAG): never replaced
  entries dyn .. end      the dynamic part, a circular buffer
                          next = the entry filled most recently
                          next+1 (wrapping to dyn) = the oldest page
```

When a fault brings a page in, the pager calls `WorkingSet.Add` first. If
the list has an available entry that the page may use, the page uses it. If
not, the list *replaces* a page, and that page leaves the working set. The
rules are those of section 15.4 of the book, "modified first-in, first-out".
`Add` applies them in order, scanning from the oldest entry:

1. **Growth.** An available entry accepts the page only if the set holds
   fewer pages than its limit, and either the set is below its *quota* or
   the free list holds more than GROWLIM frames. As a result, a process
   grows past its quota toward its limit only while memory is plentiful.
2. **Pages that the instruction is using are skipped** (see "Instruction
   safety" below).
3. **Pages that are still in the translation buffer are skipped**, up to
   TBSKIPWSL of them. A page that the TB still holds was used recently, so
   it is worth keeping. This rule applies only to the process that the CPU
   is running, because the TB holds the pages of no other process.
4. The first entry that is not skipped is reused, and its page is
   removed.

Three sizes bound the list (`paging.Bounds`):

- the **quota**, WSQUOTA, above which growth needs free memory
- the **extent**, WSEXTENT, the largest value that the limit may have
- the **minimum**, MINWSCNT, the fewest unlocked entries that the list keeps

The limit itself starts at WSDEFAULT. The following operations change the
limit and its bounds:

- `$ADJWSL` moves the limit within those bounds (`setWorkingSetLimit`, which
  calls `WorkingSet.Resize`). A smaller limit removes the oldest pages over
  it.
- Image exit restores the limit to its default (`resetWorkingSet`,
  MMG$IMGRESET in the book).
- The DCL command SET WORKING_SET sets the default, the quota, and the
  extent, within the values that the process is authorized for
  (`setworkingset.go`).

The services in `corevms/pageprot.go` lock and remove pages:

- `$LKWSET` and `$LCKPAG` move a page into the locked part (`Lock`). A
  `$LKWSET` lock fails with `SS$_LKWSETFUL` if it would leave fewer than
  MINWSCNT unlocked entries.
- `$ULWSET` and `$ULKPAG` move the page back.
- `$PURGWS` removes a range of pages (`RemoveRange`).

**Instruction safety.** One VAX instruction can touch several pages. A MOVC3
has a source and a destination, and a service that is written in Go may
translate one address, translate another, and then copy between them. If the
fault of the second translation removed the frame of the first page, the
copy would go through a physical address that now holds another page. To
prevent this, `vm` remembers which frames have been translated since the
current instruction began (`Memory.TranslatedThisInstruction`: each frame
records the generation in which it was last translated, and
`BeginInstruction` starts a new generation). The working set skips the
pages in such frames (`wsProtected`). Every page may be in use in that way,
as when the image activator touches a hundred pages in one call. In that
case, the list grows past its limit instead of replacing a page
(`WorkingSet.Over`), and it returns to its limit at the next instruction
boundary. `enterWorkingSet` asks `Memory.AtNextInstruction` to call
`System.atInstructionBoundary`, which trims each such list
(`trimWorkingSets`).

### 6.4 A fault and an eviction

The pager is `System.PageIn` (`corevms/filesec.go`), the `vm.Pager` of
section 5.7. The order of its steps matters:

1. **Enter the working set** (`enterWorkingSet`). If the list is full, a
   page leaves it at this point (`evictPage`, described below), before a
   frame is allocated. The VMS pager makes room first in the same way,
   because a clean page that leaves returns its frame to the free list,
   where the faulting page may use it.
2. **Resolve the fault** according to the form of the PTE (`resolveFault`):
   - **transition**: a *soft fault* (`softFault`). The frame is still tied
     to this page, on the free or modified list, and `Reclaim` makes it
     active again. There is no I/O.
   - **global page table index**: the page of the section (section 6.8).
   - **process section table index**: the pager reads the block from the
     file of the section into a new frame, and that block is the backing
     store of the frame. A page of a copy-on-reference section instead
     becomes a private page of the process from this read. Its backing store
     is the page file, and its saved modify bit is set, because its contents
     now exist only in memory.
   - **page file block** (not 0): a hard fault that reads the block back.
   - otherwise **demand zero**: a frame of zeros, backed by the page file
     and *effectively modified* (`effectivelyModified`). Whenever such a
     frame leaves the working set, it therefore goes to the modified list,
     to be saved.
3. **Count it** (`countFault`). The fault is counted in the `Faults` of the
   process by kind (free list, modified list, global valid, demand zero,
   read), in the total that `JPI$_PAGEFLTS` returns, and in the `PageCounts`
   of the system.
4. **On a hard fault, read the neighbors too** (`readCluster`, section 6.9).

If the pager cannot resolve a fault (no frame is free, or a file cannot be
read), it removes the page from the working set again, and the fault is a
real translation-not-valid fault. The first such fault with no frame left
reports `%GOVAX-F-MEMEXHAUST` on the console, with the reason that the
modified pages could not make room (`noteFault`).

**Eviction** (`evictPage`) is a page leaving the working set while its
process keeps it. The PTE of the page changes to the transition form and
keeps the frame number. Storing the PTE also empties the TB entry of the
page. Then `Database.Release`, with the modify bit of the PTE, sends the
frame to a list. When a frame goes to the modified list, 3 more things can
happen:

- A page file block that the page held is freed, because the block no longer
  matches the page (`forgetPageFileBlock`).
- A read-only image page that the debugger wrote receives the page file as
  its backing store, so that the change is not lost
  (`leaveReadOnlySection`).
- The modified page writer may wake (section 6.5).

A global page leaves differently (section 6.8).

The following example shows the life of one page. It was measured on govax
with paging on and with small settings, so that everything happens soon: a
working set limit of 30, MPW_HILIMIT 10, MPW_LOLIMIT 2, MPW_WRTCLUSTER 16,
and a 1,000-block page file. A program has an 80-page array in a demand-zero
psect, at `00000200`. It writes the first page, then the other 79 pages, and
then reads the first page back. Every number is hexadecimal:

```text
  before the touch    PTE 21800000   invalid, UW, owner user, frame 0:
                                     demand zero (made at activation)
  written             PTE A58000FD   valid, modified, frame FD
                      frame FD: active, process page of PID 301 at 200,
                      backing page file block 0, saved modify set
                      (a demand-zero fault)
  79 pages later      PTE 218000FD   transition, frame FD
                      frame FD: on the free list, backing page file
                      block 9, saved modify clear
                      (it left the working set for the modified list;
                      the writer, woken past MPW_HILIMIT, wrote it to
                      block 9 in a cluster and moved it to the free list)
  frame FD reused     PTE 25C00009   page file form, block 9
                      (BreakTie, as Allocate took frame FD for another page)
  read back           PTE A18000CB   valid, not modified, frame CB
                      frame CB: backing page file block 9, saved modify
                      clear (a hard fault: one read)
```

If the program had touched the page between "79 pages later" and the reuse
of the frame, the fault would have been soft: frame FD would have come back
off the free list, with no read. The page that is read back is clean. If it
leaves the working set unmodified, its frame goes to the free list, because
block 9 still holds its contents.

### 6.5 The modified page writer and the page file

A frame on the modified list cannot be reused until it is written. On VMS,
the *modified page writer* writes such frames (section 15.5.2 of the book).
The govax writer is `corevms/mpw.go`. It wakes when the list holds more than
MPW_HILIMIT frames (`wakeModifiedPageWriter`, which `evictPage` and its
equivalent for a global page call). It writes the oldest frames first, until
the list is one cluster below MPW_HILIMIT, and never below MPW_LOLIMIT
(`mpwGoal`). That stopping point is the one that a probe measured on VMS 7.1
(`testdata/pg64`). The book and the SYSGEN manual state that the writer
writes down to MPW_LOLIMIT, but the VAX stopped one cluster below the point
where it woke. When the writer runs for the reclaimer (section 6.6), it
writes down to MPW_LOLIMIT. Each frame that is written moves to the free
list (`Cleaned`) and continues to hold its page.

The destination of a frame depends on its backing store:

- A page of a **writable private file section** (`$CRMPSC` with `SEC$M_WRT`,
  not copy-on-reference) goes back to its block of the file
  (`writeSectionCluster`).
- A page of a **writable global file section** goes back to its block of the
  file of the section (`writeGlobalCluster`).
- **Everything else** goes to the **page file**, to a block that is
  allocated as the page is written (`writePageFileCluster`): a demand-zero
  page, a private copy of a copy-on-reference page, or a page of a page-file
  section. The block becomes the backing store of the frame, and the PTE
  holds the block when the frame is reused.

**Clusters.** One write transfers up to MPW_WRTCLUSTER pages (section
15.5.2.2 of the book). A cluster starts with a frame from the list and adds
its neighbors in the page table of the process, first those below it and
then those above. A neighbor is added as long as its page is in transition
in a frame that waits on the modified list and is bound for the same place.
Such a run is a *minicluster* (`miniCluster`). For the page file, the writer
first allocates a run of blocks. It fills the run with as many miniclusters
as fit, and it starts each further minicluster at the next frame on the
list. Blocks that are left over are freed.

**The page file** (`corevms/pagefile.go`) is a file of
`vax.sysgen.paging.size` blocks, with one page in each block. The
`vax.sysgen.paging.file` key names the file, which is on a mounted volume or
on the host. If the key names no file, the page file is
`[SYSTEM.SYSEXE]PAGEFILE.SYS` on the system volume, which corresponds to
`SYS$SYSTEM:PAGEFILE.SYS` on VMS (`pageFileName`). A system volume that is
mounted read-only has no default page file. As on VMS, the file is installed
when the system starts (`InstallPageFile`, which the console calls after
STARTUP.COM has run). Installation creates the file if it is missing,
changes it to the configured size if it has another size, and holds it so
that no one else can read or write it. The hold also prevents the
dismounting of its volume. When `paging.defer` is true, the file is opened
instead when the writer first needs it. In both cases, the file is opened
only at an instruction boundary (`openWantedPageFile`), never inside a
fault. Creating a file changes the storage bitmap and a directory of its
volume, and an RMS service that the fault interrupted may be changing them
too. The blocks of the file are read and written directly through the volume
(`rms.PageFileStore`), never through the record layer of RMS, and these
operations never extend the file. As a result, a page fault in the middle of
an RMS call can use the page file. If the file cannot be opened, the console
receives `%GOVAX-W-NOPAGEFILE` once, and paging continues without a page
file.

`paging.PageFileMap` (`internal/paging/pagefile.go`) records which blocks
are in use. It is a bitmap that is kept in Go and is empty at the start of
each session. It follows the allocation rule of section 14.5 of the book.
The writer asks for a run of contiguous blocks, at most the current
*allocation size* (MPW_WRTCLUSTER at first). The map allocates the first
free run of that length, searching from the start of the file. When there is
no such run, the map reduces the allocation size by 16 and searches again.
At an allocation size of 16, it allocates the first free run, however short.
When freed blocks leave a free run that is long enough, the allocation size
grows back by 8. When the file first passes 65% full and then 90% full, the
console receives `%SYSTEM-W-PAGEFRAG` and `%SYSTEM-W-PAGECRIT`, as VMS
reports them to the operator.

The block of a page is freed when the page is deleted
(`releasePageFileBlock`, called from `releasePTE`), or when the page has
been read back and modified again and then leaves the working set
(`forgetPageFileBlock`, section 6.4).

A page that is bound for the page file stays on the modified list until it
is faulted back or deleted, if there is no page file or the file is full.
The VMS writer would wait for space. The govax writer reports a full file on
the console once (`%GOVAX-W-PAGEFILEFULL`). It also remembers how many
frames it could not write (`mpwStuck`), so that it wakes again only when the
list is that much past MPW_HILIMIT, instead of walking the list in vain at
every eviction.

### 6.6 The reclaimer

Every new page obtains a frame from the free list, and pages that leave
working sets return their frames only when their contents are safe. If
processes keep their pages, the list runs down. On VMS, the swapper watches
the list. When the pager leaves fewer than FREELIM frames free, the swapper
wakes and works to bring the list back to FREEGOAL (section 17.1.1 of the
book). The govax *reclaimer* (`corevms/reclaim.go`) does 2 of the 4 things
that the swapper does:

1. It writes modified pages down to MPW_LOLIMIT, so that their frames move
   to the free list (`reclaimWrite`).
2. It trims working sets. Each process whose set holds more pages than its
   quota (the set grew past the quota while memory was plentiful) loses its
   oldest pages down to the quota (`trimToQuota`, `WorkingSet.Shrink`). The
   processes are taken in the order of the selection table in the book:
   suspended processes first, then processes that are waiting for an event
   flag or hibernating, then the computable processes, and last of all the
   process that the CPU is running (`reclaimOrder`).

The reclaimer then writes again. It stops as soon as the free list reaches
FREEGOAL. The other two things, outswapping process headers and outswapping
whole processes, need a swapper, which govax does not have.

The frame allocator wakes the reclaimer (`vm.Memory.SetFreeLimit`). An
allocation that leaves fewer than FREELIM frames free calls `wakeReclaimer`,
and so does a soft fault that removes a frame from the free list. The
reclaimer does not run at that point, in the middle of a fault. It runs at
the next instruction boundary, through `Memory.AtNextInstruction`, where
nothing is half-translated. One routine serves the boundary for everything
that the pager defers: `atInstructionBoundary` trims the working sets that
are over their limits, opens a wanted page file, and runs the reclaimer if
the free list is low.

### 6.7 The paging file quota

Some pages have contents that may one day have to go to the page file: a
demand-zero page, or a private copy of a copy-on-reference page. Such a page
is charged against the PGFLQUOTA of its job when it is *created*, not when
it is touched (section 16.2.1.1 of the book), and the charge is returned
when the page is deleted (`corevms/pgflquota.go`). The quota is pooled:
every process of a job draws on one count, and the `JPI$_PAGFILCNT` item of
`$GETJPI` returns what is left. A service that creates pages (`$CRETVA`,
`$EXPREG`, the growth of P0 for the heap) creates them one at a time and
charges each one. When the quota runs out, the service stops with
`SS$_EXQUOTA` and keeps the pages that it created before that point. The
pages of a copy-on-reference section are charged when they are mapped. The
writable and demand-zero sections of an image, and its user stack, are
charged when the image is activated (section 6.10). Every page whose
contents can exist only in memory is created in one of these ways, so a
fault never charges. Section 7.23 describes the other quotas, whose counts
govax derives instead of keeping.

govax keeps the charged pages of each process as a set by address, so that
no page is charged twice, and it keeps the total of the job
(`Job.PageFileCharged`). Image rundown and `$DELTVA` refund through
`releasePTE`, and the deletion of a process refunds the rest
(`refundAllPageFile`). The largest number of pages that a process has had
charged is its peak, which LOGOUT/FULL displays as "Peak page file size".
When paging is off, nothing is charged.

### 6.8 Global sections under the pager

A global section is a set of pages that several processes map together
(section 7.9 introduces global sections). When paging is on, a page of a
global file section, or of a page-file section, is in one of 3 states. The
govax global page table records the state of each page
(`corevms/globalpages.go`, section 14.3.3 of the book):

- **valid**: the page is in the working set of one or more processes. Its
  frame is active, and its share count is the number of process PTEs that
  are valid on it.
- **in transition**: no working set holds the page, but its frame is on the
  free or modified list, tied to the *global* page.
- **out**: the page has no frame. Its contents are in its block of the file
  of the section, or, for a page-file section, in a page file block, or they
  are nowhere yet. A page of a page-file section that was never written is a
  global demand-zero page.

A process PTE for a global page holds the global page table index (GPTX)
until the process faults the page. After the fault, the PTE holds the frame
and is valid. When the page leaves the working set of that process, its PTE
receives the GPTX again, never a transition form, because the frame does not
belong to the process. The share of the process is removed (`Unshare`), and
its modify bit is collected into the saved modify bit of the frame. When the
last share is removed, the frame goes to a list (`evictGlobalPage`). As a
result, every fault on a global page comes through its GPTX
(`pageInSharedGlobal`):

- A page that is valid elsewhere takes a soft *global valid* fault, which
  adds a share.
- A page in transition takes a soft fault, which removes its frame from its
  list.
- A page that is out takes a hard fault, or, for an unwritten page of a
  page-file section, a demand-zero fault.

A fault on a page of a copy-on-reference global section creates a private
copy for the process instead (section 6.4).

When the frame of a global page is reused, its tie is broken in the global
page table (`loseGlobalFrame`). No process PTE changes, because none names
the frame. The writer writes the modified frames of a global file section to
the file, one cluster of successive pages of the section at a time. It
writes the modified frames of a page-file section to the page file.
`$UPDSEC` follows the global page table too. With UPDFLG 0, it writes every
page of the section that has a frame, modified or not, as VMS 7.1 did. With
UPDFLG 1, it writes only the modified pages (`updateGlobalPage`).

A page-file section that is created with paging on has no frames at its
creation. Its pages count against GBLPAGFIL, not against the quota of the
creator. In both paging modes, every section uses one GBLSECTIONS slot, and
it uses one GBLPAGES entry for each page plus 2, rounded up to an even
number. A deleted page-file or copy-on-reference section leaves the name
table at once. However, its entries, frames, and blocks stay on a pending
list until the next global section is created or an image is run down
(`ReleasePendingSections`), because VMS 7.1 was observed to hold them in the
same way (`testdata/pg65`).

### 6.9 Reading more than one page

Most of the cost of a disk read is in starting it, and programs tend to
touch the pages next to the page that they just touched. For that reason,
after a hard fault the pager reads some neighbors with the page, and each
neighbor is put in the working set, valid (`corevms/cluster.go`, section
15.5.1 of the book):

- **The scan.** The pager scans up from the faulting page first. It adds
  each page that is in the same backing store, until the cluster is full or
  a page does not match. Only if that scan added nothing does the pager scan
  down, by the same rule.
- **The pages that match.** A page of a private section matches a PTE that
  holds the same process section table index. A page file page matches a PTE
  that holds the next block (the previous block, in a downward scan). A
  global page matches the next GPTX of the same section, if that page is
  out.
- **The size of a cluster.** The cluster size is that of the section itself
  (the pfc argument of `$CRMPSC`, or for an image section the `CLUSTER=`
  option of LINK), or PFCDEFAULT when that size is 0. For the page file and
  for page-file sections, the size is PFCDEFAULT. The count includes the
  faulting page, and it is at most 127.
- **Early stops**: a neighbor needs an available working set entry
  that it may use by the growth rules (`WorkingSet.AddAvailable`). The
  cluster never removes a page to make room, and it does not read when no
  frame is free.

Clustering therefore helps a process whose working set has room. In the
example of section 6.4, the read back of the first page read nothing more,
although the PTEs of its 3 neighbors held blocks A, B, and C, because the
working set was full.

A cluster is one fault: `JPI$_PAGEFLTS` counts one fault,
`PageCounts.Faults.Read` counts one read, and `PageCounts.PagesRead` counts
every page that was read.

### 6.10 Mapped images

When paging is off, RUN copies the sections of an image into P0. When paging
is on, the image activator maps the image, as the VMS image activator does
(section 21.1.1.3 of the book, `imageMap` in `machine/imagemap.go`):

- The image file is opened as a *page source* (`corevms/pagesource.go`): a
  volume file that is accessed through RMS with sharing for readers only
  (`rms.ACPFile`), or a host file (`HostPageSource`). The file is held while
  any of its pages is mapped. A program that tries to write the volume file
  of a running image therefore receives `RMS$_FLK`.
- The header is decoded in Go (`vmsimage.ReadImage`) and is never written to
  P0.
- Each process-private image section descriptor (ISD) becomes a private
  section of the image file (`Environment.MapImageSection`,
  `corevms/imagesec.go`), and its PTEs hold the index of the section. A
  writable section is copy-on-reference and is charged against the quota as
  it is mapped. A read-only section stays backed by the file. An image
  section never writes back to the image file, and a block past the end of
  the file reads as zeros (`zeroPastEnd`).
- Each demand-zero ISD becomes demand-zero pages (`CreateImagePages`), which
  are charged as the pages that `$CRETVA` creates are.
- The user stack is created below `UserStackTop` from the stack ISD of the
  image, which the `STACK=` option of LINK sets. The default is 20 pages
  (`CreateUserStack`, section 6.11).
- The fixups run next and fault in the pages that they read and write. Then
  each section receives its own protection, regardless of the form of its
  PTEs.

Nothing else is read: a page of the image comes in when the program touches
it. The shareable images that the main image names are mapped in the same
way, privately to the process, at the high-water mark of P0.

Image rundown (`Environment.DeleteP0`, `corevms/vaspace.go`) deletes every
P0 page, and each frame is released as `$DELTVA` releases it. Rundown also
deletes the P1 pages that the image added (`deleteImageP1`), including the
user stack (section 10.8). Each section is deleted with its last page, and
the image file is released with its last section. The working set
limit returns to its default (`resetWorkingSet`), and the global sections
that the rundown left pending are released.

### 6.11 Address space created on demand

When paging is off, P0LR and P1LR are set once, to the full lengths of the
page tables, and every page in them exists. When paging is on, as on VMS,
they describe the pages that *exist* (sections 14.1.1 and 16.2 of the book,
`corevms/regions.go`). P0LR is the number of P0 pages from page 0 up, and
P1LR is the lowest P1 page. A process starts with no P0 pages at all. Its P1
length reaches from `UserStackTop` (`7FE00000`) to the top, but only the
pages from the P1 vector up exist. A touch of a page past the end of either
region is a length violation, which is an access violation with the length
bit set in the reason mask.

The services and components that create pages are `$CRETVA`, `$EXPREG`,
`$CRMPSC`, the image activator, and the page pool of the heap. Each
lengthens a region to cover a page before it writes the PTE of the page
(`coverPage`, `setRegionLength`). Those that delete the pages at the end of
a region are `$DELTVA`, `$CNTREG`, and image rundown. Each shortens the
region afterward (`contractRegions`). `setRegionLength` keeps the length in
3 places:

- the `ProcessSpace` of the process
- the register of the CPU, while the process is current
- the hardware PCB of the process (which the next LDPCTX loads), while the
  process is not current

A page inside a region that nothing created has the all-zero PTE, which
allows no access. `$GETJPI` reports the results as VMS does:

- `JPI$_FREP0VA` is the first address past P0.
- `JPI$_FREP1VA` is the page below the low end of P1.
- `JPI$_FREPTECNT` is the number of additional pages that the tables can
  describe.
- `JPI$_VIRTPEAK` is the largest number of pages that the process has had.

**The table area.** The page tables of each process are one *table area* in
S0 (section 5.6), of VIRTUALPAGECNT entries. The P0 table grows from the
bottom of the area up, and the P1 table grows from the top down, so either
region can grow into the room between them. An attempt to grow past that
room returns `SS$_VASFULL`. The area of process 1, at the paging defaults of
INITIALIZE/MEMORY (a P0 of 19,456 pages and a P1 of 5,120 pages), is 192
pages, and a small image needs perhaps 33 of them. For that reason, an area
page has a frame only while it holds an entry of a page that exists
(`corevms/tablearea.go`). `setRegionLength` backs the area pages that a
growing region reaches *before* the length register lets the hardware read
them, and it frees the area pages that a shrinking region leaves *after* the
length is reduced. An area page without a frame has the all-zero S0 PTE, so
a stray reference to it is an access violation, not a fault. The S0 pool
works in the same way: a pool page receives a frame when the pool hands the
page out, and returns the frame when the page is freed.

**The user stack** belongs to the image, as on VMS (`corevms/userstack.go`).
Activation creates its pages. When a program pushes past them, the access
just below the low end of P1 is a length violation, which `vm` offers to the
*stack expander* first (`SetStackExpander`, section 5.7).
`System.expandUserStack` creates the pages from the low end of P1 down to
the address (`expandStack`, EXE$EXPANDSTK in the book). Each page is charged
against the quota, and the access continues. Only a user-mode access expands
the stack, and only a real access: a PROBE instruction does not, and neither
does Go code that must not expand it (`ProbeTranslate`). As on VMS, nothing
else limits the expansion except the room in the table area and the quota. A
stray user-mode reference far below the stack creates pages instead of
failing. One check prevents such a reference from wasting the room that P0
needs: a P1 creation that the table area cannot hold completely creates
nothing (`spaceHolds`), which is how VMS 7.1 responded. `$ADJSTK` of the
user stack expands it in the same way. Image rundown deletes the stack, so
each image starts on a stack of zeros. With paging off, the pages of the
stack remain in the page table of P1, and image rundown resets each of them
to a demand-zero page (section 10.8).

INITIALIZE/MEMORY with paging on builds the tables of process 1 in this way
too: P0LR is 0, and P1LR is the page of `UserStackTop`. `/P1` must be at
least 4,116 pages (the 4,096 pages from `UserStackTop` to the top, and a
20-page stack), or the command fails with `P1TOOSMALL`. The console commands
DEPOSIT and ASM create the pages of process 1 that they write
(`Environment.EnsurePages`).

### 6.12 Limits of govax paging

govax implements VMS paging as the book describes it and as a VMS 7.1 VAX
showed it, but not all of it. A program could notice the following
differences:

- **Paging is synchronous** (section 6.1). No process enters the VMS page
  fault wait (PFW), collided page (COLPG), or free page wait (FPG) state, or
  the waits of the modified page writer (RWMPE, RWMPB). A full page file or
  exhausted memory fails a fault instead of making the process wait.
- **No swapper.** Processes are never outswapped, and neither are their
  process headers. The reclaimer only writes and trims (section 6.6).
- **No permanent part of the working set.** The VMS working set list holds
  the pages of the process header, the page tables, and the kernel stack. In
  govax, the tables and stacks are system pages, which are never in a
  working set. As a result, a govax working set holds fewer pages than the
  same working set on VMS, and its floor is MINWSCNT, where the VMS floor is
  higher. Most of the expected differences in the probes come from this.
- **Page tables are never paged**, and a reference to a table page with no
  frame is an access violation, not a page fault.
- **No automatic working set adjustment.** VMS grows and shrinks the limit
  of a process according to its fault rate (PFRATL, PFRATH, WSINC, WSDEC).
  In govax, the limit changes only through `$ADJWSL`, image exit, and SET
  WORKING_SET.
- **One page file**, and no swap file.
- **Shareable images aren't installed** as global sections that processes
  share. Each process maps its own copy (section 6.10).
- **The PFN database, the working set lists, and the page file's map are in
  Go**, not in VAX memory, so a privileged program that reads the VMS
  structures directly would find nothing there.
- **A fault completes the access** (section 5.7), whether paging is on or
  off. The counts that a program can see are the same as the VMS counts.

## 7. Processes

The VAX that govax emulates has one CPU, and VMS runs many processes on one
CPU by taking turns. Each process has its own registers, its own P0 and P1
regions, and its own stacks. Between two instructions, the scheduler may
save the state of one process and restore the state of another. govax does
the same with the same pieces: a hardware process control block for each
process, the context-switch semantics of the VAX, and the VMS scheduling
rules from *VAX/VMS Internals and Data Structures*. Chapter 10 of that book
has the rules, and this section cites it as "the book", as section 6 does.
The difference is in who does the work. The VMS scheduler is VAX code that a
software interrupt runs. The govax scheduler is Go code that the engine
calls between instructions. The services that processes use to wait for,
signal, and communicate with one another are Go code too.

The subsections cover the following topics, in order:

- what a process is (sections 7.1 to 7.3)
- how the CPU moves between processes (sections 7.4 to 7.6)
- what a process can wait for and be interrupted by (sections 7.7 and 7.8)
- how processes communicate (section 7.9)
- how processes are created and deleted (sections 7.10 and 7.11)
- the place of the console among the processes: the terminal that they
  share, and the keys typed at it (sections 7.12 and 7.13)
- privileges, accounts, and batch jobs (sections 7.14 to 7.16)
- users logged in at terminals of their own (section 7.17)
- a multiuser system: its logins over SSH and from a browser, its
  broadcasts, and its operator (sections 7.18 to 7.21)
- the debugger in a process (section 7.22)
- the quotas of a process and of its job (section 7.23)
- the differences from VMS (section 7.24)

### 7.1 Process 1 and the other processes

Every govax system starts with **process 1**, the process of the console. It
is created when the System is (`corevms.NewEnvironmentOn`, on the console's
terminal), so it is the first process in the table and has the PID
`00000301`. Its process name, user name, and account are `SYSTEM`. Its base
priority is 4, the VMS default for an interactive user. Its quotas are those
of the SYSTEM account (`corevms.SystemAccount`), and a `vax.sysgen.pql_*`
key that is set replaces the account's value (section 6.1). After
STARTUP.COM runs, process 1 logs in as SYSTEM or as the account that the
`--user` option names, and receives the identity, priority, and quotas of
that account (section 7.15). Its address space and stacks are the ones that
INITIALIZE/MEMORY laid out (section 5.5). Its command interpreter is the
console's DCL, which is Go code that runs between runs of the machine. Once
the microkernel has initialized (section 11.7), the CPU is in supervisor
mode on the supervisor stack of process 1 while that DCL reads commands.
Each image that DCL runs starts in user mode on the user stack (section
10.8). Process 1 is never deleted. When an image that it runs exits, its DCL
continues. In a multiuser system, process 1 boots the system in the same way
and then becomes the job controller, `JOB_CONTROL`, which reads no commands
(section 7.18).

Every **other** process is created by a program or by DCL, through
`$CREPRC`, LIB$SPAWN, the DCL SPAWN command (which calls LIB$SPAWN), or the
DCL RUN command with a process qualifier (section 7.10). The job controller
also creates a process for each batch job (section 7.16) and for each
interactive login (section 7.17). Each process receives an address space,
stacks, and a PCB from the S0 pool. It runs an image or a command
interpreter, and it is deleted when the image or the interpreter ends
(section 7.10).

All of this depends on one setting, `vax.process.scheduler`, which is on
unless it is set to false. When it is off, process 1 is the only process.
`$CREPRC` and LIB$SPAWN return `SS$_UNSUPPORTED`, and a service that must
wait does so by executing its XFC instruction repeatedly (section 7.6). The
scheduler has 2 more keys:

| Key | Default | What it governs |
| --- | --- | --- |
| `vax.process.scheduler` | true | whether processes other than process 1 exist |
| `vax.process.quantum` | 20000 | a quantum, in instructions (section 7.5) |
| `vax.process.preempt` | `all` | the modes in which a process may be preempted: `all` (the VMS rule), `user` (only user-mode code, so a service or supervisor-mode routine always finishes first), or `none` (processes switch only when one waits) |

The keys are read into a `corevms.ProcessSettings` structure
(`corevms/procsettings.go`) when the machine is initialized.

### 7.2 The process table and PIDs

VMS finds a process from its process ID (PID) through a table of pointers to
process control blocks. The table is indexed by a small number, the *process
index*. The PID holds the index in its low bits and a *sequence number*
above it. Each slot has its own sequence number, which is incremented each
time a new process occupies the slot. As a result, the PID of a deleted
process doesn't match the next occupant of the slot, and comparing the whole
PID distinguishes a stale PID from a live one (sections 20.1.3 and 20.1.4 of
the book).

The govax table is the `processTable` type in `corevms/proctable.go`, a
fixed array of `*Environment` indexed by process index. The layout of the
PID is a govax choice. It follows the form of the *extended* PIDs of VMS 7,
which pack both fields into 21 bits:

```text
   31          21 20                 8 7          0
  ┌──────────────┬────────────────────┬────────────┐
  │      0       │  sequence (13)     │ index (8)  │
  └──────────────┴────────────────────┴────────────┘
```

Index 0 belongs to the *null process*, and no process is assigned it, so
there are 255 slots. The sequence number of every slot starts at 2, so the
first process in a slot receives sequence 3. Process 1 has index 1 and
sequence 3, which is the PID `00000301`. A new process receives the next
free index **after** the index that the previous new process received,
wrapping around at the end of the table. VMS 7.3 did the same when a probe
tested it. (The VMS that the book describes searched from the lowest index.)
The following listing was measured on govax. Two subprocesses were spawned
together, and a third was spawned after both had been deleted:

```text
00000301 SYSTEM          CUR      6 ...
00000302 KID             LEF      4 ...
00000303 KID2            LEF      4 ...
  (both log out)
00000301 SYSTEM          CUR      6 ...
00000304 KID3            LEF      4 ...
```

KID3 took index 4, not the freed index 2. `System.FindProcess(pid)` looks up
the index and compares the whole PID. `FindProcessName` finds a process by
name. A process name is unique only within a UIC group.

**Jobs.** VMS groups processes into *jobs*. A job is a detached process (a
process with no owner, such as the process that a user logs in to) and every
subprocess under it. The processes of a job share one *job information
block*, the JIB. The JIB holds the PID of the master process of the job and
the *pooled* quotas that all processes of the job draw on together (section
20.1.1 and table 20-3 of the book). The govax equivalent is `corevms.Job`
(`corevms/job.go`), which holds the following:

- `MasterPID`
- the subprocess limit and count (the PRCLM quota)
- the other pooled quotas
- the page file charge that section 6.7 describes
- the logical name table of the job
- which process of the job holds the terminal (section 7.12)
- the class of login that created the job (section 7.17), and whether the
  job comes from a remote login (section 9.12)

The SYSTEM account allows 10 subprocesses, so when process 1 is logged in as
SYSTEM, an eleventh SPAWN fails with `SS$_EXQUOTA`. Process 1 is the master
of its own job, and so is every detached process. A subprocess points to the
job of its creator.

### 7.3 The resources of a process

A process is a `corevms.Environment` (section 3.5). The CPU needs 3 things
to run it. `buildProcessMemory` (`corevms/creprc.go`) builds each of them
from the S0 pool (`corevms/s0pool.go`). Each run of pages is charged to the
PID of the process, so that deleting the process can return the pages to the
pool.

1. **A table area** (`System.BuildAddressSpace`, section 5.6). The area
   holds the P0 and P1 page tables of the process, with the P1 system
   service vector mapped. When paging is off, the tables are the same size
   as the tables of the creator, and every entry is present. When paging is
   on, the area holds `vax.sysgen.virtualpagecnt` entries, and frames back
   only the parts that the regions reach (section 6.11).
2. **Its kernel and executive stacks** (`System.BuildStacks`,
   `corevms/stacks.go`), in one run of 13 pages:

   ```text
     kernel stack       4 pages   KW
     guard page         1 page    NA
     executive stack    8 pages   EW
   ```

   These are the default sizes of INITIALIZE/MEMORY, regardless of the sizes
   that process 1 was given. (STARTUP.COM requests a 20-page kernel stack
   for process 1.) A push past the bottom of the executive
   stack reaches the guard page of that stack and faults. The kernel stack
   is accessible only from kernel mode, as on VMS. The kernel stack of
   process 1 is the exception (section 5.5). Each process needs its own
   kernel stack, because a process that is switched out in the middle of a
   service leaves its frames there. Only the interrupt stack is shared,
   because interrupts belong to no process. The supervisor stack and the
   user stack are in the P1 region of the process. The table area of step 1
   already holds the 32 pages of the supervisor stack and the guard page
   below them, so the stack needs no allocation, and its top is at
   `7FFED800` in every process. The top of the user stack is at `7FE00000`
   in every process.
3. **A hardware PCB**, in a pool page of its own that only kernel mode can
   access (KW). VMS keeps the PCB in the process header, beside the page
   tables. A separate page is simpler. The PCBB register holds the
   *physical* address of the PCB, because the instructions that use it run
   with the mapping of the old process.

Process 1 starts with no PCB, because the layout of INITIALIZE/MEMORY has no
room for one, and the first pages of the pool belong to the microkernel.
Process 1 receives a PCB the first time it is switched out
(`System.EnsurePCB`).

Everything else that a process has is Go data:

- its `Process` record (identity, quotas, privileges, priorities, event
  flags, and AST queue)
- its timer queue
- its channels
- its RMS files and session
- its logical name tables
- its DCL state, for a process that runs DCL

None of this data is in VAX memory, so a program can reach it only through
the system services, as a VMS program must.

The identity of a process, as the protection checks see it, is
`Process.Credentials()`, which holds the following:

- The UIC of the process. For process 1 it is `[1,4]`, the UIC of SYSTEM,
  until a login changes it (section 7.15). A process that `$CREPRC` creates
  with a UIC has that UIC, and a subprocess has the UIC of its creator.
- The rights identifiers of the process. These are the identifier of its
  UIC, the environmental identifiers such as `INTERACTIVE`, and the
  identifiers that were granted to it.
- The current privileges of the process. `SET PROCESS/PRIVILEGES` and
  `$SETPRV` turn on only the privileges that the authorized mask of the
  process contains, unless the process holds SETPRV (section 7.14).

A new process inherits the default file protection of its creator. Section
9.13 describes the rule that uses these credentials.

### 7.4 Switching the CPU

The VAX defines the form in which the registers of a process are saved while
the process is not running: the **hardware process control block**, which is
96 bytes long (chapter 6 of the *VAX Architecture Reference Manual*,
`cpu/context.go`):

```text
  00  KSP      kernel stack pointer        40  AP
  04  ESP      executive                   44  FP
  08  SSP      supervisor                  48  PC
  0C  USP      user                        4C  PSL
  10  R0                                   50  P0BR
  ..  R1-R11                               54  P0LR (21:0), ASTLVL (26:24)
                                           58  P1BR
                                           5C  P1LR (21:0), PME (31)
```

The VAX also provides 2 instructions for a scheduler. SVPCTX saves the
general registers, stack pointers, PC, and PSL of the running process into
the PCB that PCBB points to, and leaves the CPU on the interrupt stack.
LDPCTX loads a PCB, including its page table registers, invalidates the
process entries of the TB, and pushes the PC and PSL for the REI instruction
that follows. govax implements both instructions, for VAX code that uses
them. The govax scheduler is Go code, so it uses the Go equivalents,
`Engine.SaveContext` and `Engine.LoadContext`. They do the same work, and
`LoadContext` also does the work of the REI: it checks the PSL that it
restores by the rules of REI.

`System.switchTo` (`corevms/schedule.go`) performs the whole switch, between
two instructions:

1. It points PCBB at the PCB of the outgoing process (after giving process 1
   a PCB if it has none), and writes the page table registers of that
   process into the PCB with `SaveMemoryContext`. SVPCTX doesn't save these
   registers, because VMS writes them into the PCB whenever it changes them.
   The govax services change them in the CPU registers, so the switch copies
   them first.
2. It calls `SaveContext`, which saves the registers, stack pointers, PC,
   and PSL. The CPU is then in kernel mode on the interrupt stack, and
   belongs to no process.
3. It points PCBB at the PCB of the incoming process and calls
   `LoadContext`, which loads the address space of that process, its
   registers, and the PC and PSL at which it resumes. Loading the address
   space invalidates the process entries of the TB and the instruction-fetch
   window (section 5.4).
4. It makes the incoming process the current process of the System, which is
   the process that `EngineHooks.Running` returns (section 3.4). From the
   next instruction on, an XFC instruction is a service call of this
   process.
5. If the outgoing process was deleted, it frees the memory of that process,
   because the CPU has left its stacks and tables (section 7.10). If the
   incoming process is marked for deletion, it deletes the process at once,
   in the context of that process. If the incoming process has never run, it
   starts the process (section 7.10).

Because a switch happens only between instructions, a switch never divides
an instruction. This is why the VAX interlocked instructions (BBSSI, BBCCI,
ADAWI, INSQHI, REMQHI, and the others) work between processes that share a
global section: each instruction runs to completion before another process
can run.

### 7.5 The scheduler

**The rules** are in `internal/sched`, which is plain Go code with no
dependency on the CPU, so the rules can be tested alone. The package
identifies a process by a `sched.Handle`, which is its PID. A process has a
base priority and a current priority, each from 0 to 31. Priorities 0 to 15
are *normal*, and priorities 16 to 31 are *real-time*. A process is in one
**state**. The states have the same numbers as on VMS (`sched/state.go`,
Table 10-1 of the book), and `$GETJPI` and SHOW SYSTEM report them:

| State | Meaning |
| --- | --- |
| CUR | current: the CPU is running it |
| COM | computable: ready, waiting only for the CPU |
| LEF | waiting for one of its own event flags ($WAITFR, a $QIOW, a terminal read) |
| CEF | waiting for a flag in a common event flag cluster |
| HIB | hibernating, until a $WAKE |
| SUSP | suspended, until a $RESUME |
| MWAIT | waiting for a resource; SHOW SYSTEM names which (RWMBX for room in a mailbox, RWAST, ...) |

The other states in the book are defined but never entered: the outswapped
states COMO, LEFO, HIBO, and SUSPO, and the paging waits PFW, COLPG, and
FPG. govax doesn't swap processes, and its paging never waits (section 6.1).

The computable processes wait in 32 first-in, first-out **queues**, one for
each current priority. `Reschedule` puts the current process, if there is
one, at the back of its queue. It then selects the process at the head of
the highest queue that isn't empty. If that process is a normal process
above its base priority, `Reschedule` first lowers its priority by 1. As a
result, a process that keeps the CPU returns gradually to its base priority
(section 10.3.3 of the book).

When an event ends a wait, `Ready` makes the process computable with a
priority **boost** that depends on the class of the event (`sched/boost.go`,
Table 10-3 of the book):

| Class | Boost | The event |
| --- | --- | --- |
| PRI$_NULL | 0 | none (a retry, a quantum's end) |
| PRI$_IOCOM | 2 | disk, mailbox, or other non-terminal I/O completing |
| PRI$_RESAVL, PRI$_TIMER | 3 | a resource available, a $WAKE, a $RESUME, a timer |
| PRI$_TOCOM | 4 | terminal output completing |
| PRI$_TICOM | 6 | terminal input completing |

The new priority is computed in 3 steps:

1. The boost is added to the base priority.
2. If the current priority is already higher, the current priority is kept.
3. If the result is above 15, the base priority is used.

Because of step 3, a real-time process is never boosted, and a normal
process never enters the real-time range. A newly computable process
preempts the current process when its priority is higher than **or equal
to** the priority of the current process (step 4 of section 10.2.3 of the
book). The current process then goes to the back of the same queue, behind
the new process.

A normal process runs until it waits, is preempted, or uses up its
**quantum**. At the end of its quantum it goes to the back of its queue, so
processes of equal priority take turns. The quantum of a real-time process
never ends. The VMS quantum is a length of time. The govax quantum is a
number of instructions, `vax.process.quantum`, so scheduling is the same on
every run, as the clock is in quantum mode (section 4.4).

**The engine's hook** (`cpu/schedule.go`) is the point at which the engine
calls the rules. The engine holds a `cpu.Scheduler`, which is the System,
and a count of the instructions that remain before it must call the
scheduler. `Step` decrements the count, so most instructions cost only a
decrement and a comparison. The next `Step` calls `System.Schedule` when the
count reaches zero, or when something requests a decision at once
(`Engine.RequestReschedule`). Such a request is made when a process starts
to wait, or when a process that should run becomes computable. `Step` passes
the number of instructions that ran, and whether the process may be
preempted at this instruction boundary (`Engine.Preemptible`). A process may
be preempted when all of the following are true:

- IPL is below 3, the level at which the VMS rescheduling interrupt is taken
- the CPU is not on the interrupt stack
- the CPU is in a mode that `vax.process.preempt` allows

A process that waits gives up the CPU regardless of these conditions.

`System.Schedule` (`corevms/schedule.go`) then does the following:

1. It charges the instructions to the quantum of the current process. It
   also charges the busy time of the engine since the previous call to the
   CPU time of that process (`accountTime`). Busy time
   (`cpu.Engine.BusyTime`) advances only while instructions run. In quantum
   mode, it is the instructions themselves, counted at the rate of the
   quantum clock. With the host clock, it is the host time that was spent
   inside a run. Therefore `JPI$_CPUTIM` and the CPU column of SHOW SYSTEM
   omit the time in which nothing ran. That time belongs to the null process
   (`System.NullTime`, which is the uptime less everything that was charged
   to processes). A batch job that has used its CPU time limit is marked for
   deletion at this point (`checkCPULimit`).
2. It polls for events (`pollEvents`). It expires the timers of every
   process that are due, runs the deadlock search of the lock manager if a
   search is due, completes the terminal reads whose lines have arrived
   (section 7.12), and tests every waiting process (`wakeWaiters`, section
   7.6). The same call also attends to events from outside the processes
   that later sections describe, such as hang-ups, logins, and the timer of
   the queue manager.
3. If no reschedule is due, it returns at once. It also returns at once if a
   reschedule is due but the current process can't be preempted and isn't
   waiting. In that case the scheduler is called again at the next
   instruction boundary.
4. Otherwise, it asks `sched.Reschedule` for the next process, and idles if
   there is none (section 7.6). It switches to the process that was chosen
   (section 7.4). If that process was deleted as it received the CPU, it
   chooses again.
5. It returns the number of instructions that may run before the next call.
   This is the rest of the quantum, but no more than the instructions until
   the next timer of any process is due. As a result, a timer ends the wait
   of its process on time, even while another process runs.

Two functions control when the scheduler runs. `Engine.FreezeScheduling`
keeps the CPU in the process that has it. The debugger's STEP command
freezes scheduling, so that a step is one instruction of the process that is
being debugged. A nested run, such as a condition handler that the console
calls, freezes scheduling too. `Engine.SwitchIfDue` lets a run loop call the
scheduler, if a call is due, before the loop examines the next instruction.
A breakpoint test or the trace then sees the process that executes that
instruction.

### 7.6 Waits

A service that can't finish at once returns `corevms.ErrWait`. Examples are
`$HIBER` when no wakeup is pending, `$WAITFR` on a clear flag, and `$QIOW`
on an I/O request that is pending. The XFC instruction that called the
service doesn't complete. Its handler sets the PC back to the XFC
(`cpu/xfc.go`, `ErrServiceWait`), so the call is made again later, and it
finishes then if the wait is over. Without the scheduler, "later" is the
next instruction. The process executes its XFC repeatedly, and interrupts,
ASTs, and timers are handled between the attempts.

With the scheduler, the service first records what it is waiting for
(`Environment.waitOn`, `corevms/waits.go`): a wait state, the boost class of
the event that ends the wait, and a Go function that reports whether the
wait has ended. `enterWait` passes this record to the scheduler, which marks
the process as waiting and requests a reschedule. Another process then runs.
A wait ends in one of 2 ways:

- **Reported.** The code that causes an event reports it for the process
  that it concerns (`reportEvent`, which is SCH$RSE in the book). Such
  events are the completion of an I/O request, the expiry of a timer, a
  Ctrl/C or Ctrl/Y AST, a flag set in a common cluster, a lock granted, and
  room made in a mailbox. If the test of the process then reports that its
  wait is over, the process becomes computable at once, with the boost of
  the event's class, and it may preempt the process that caused the event.
- **Noticed.** Before every choice, `wakeWaiters` runs the test of every
  waiting process. This finds every event that isn't reported. It costs one
  call for each waiting process at each choice, which is negligible with a
  small number of processes. The system loop of a multiuser system also
  calls `wakeWaiters` between its bursts of instructions, when it examines
  the terminals (section 7.18). A process that `wakeWaiters` wakes there may
  preempt the current process, as a process that a reported event wakes may.
  `wakeWaiters` asks the engine to call the scheduler at the next
  instruction boundary, instead of at the end of the current process's
  quantum.

In either case, when the process next runs, its XFC is executed again, and
this time the service completes. A waiting process is also made computable
when it has an AST that could be delivered where it waits. The rules of
section 7.7 decide this, applied to the PSL that is saved in the PCB of the
process. The AST is delivered, and the AST routine returns to the XFC. The
service then runs again and waits again if it must, as on VMS (section
10.2.2.1 of the book).

When govax can't trace the end of a wait to a reporter, the boost is a govax
choice: 3 for a wakeup or a resource, and 2 (the boost of an I/O completion)
for an event flag.

**Idling.** When no process is computable, VMS runs its null process until
an interrupt makes a process computable. In govax, a wait can end without an
instruction running in 2 ways: time passes, or something happens outside the
machine. Examples of the second are a key typed, a line hung up, the output
of a terminal sent, and a host program ending. Each of these outside events
raises the *wake-up* of the System (`System.Wake`), which is a channel that
any goroutine may signal. `System.idle` (`corevms/idle.go`) handles both,
and what it does depends on the clock.

With the host clock (the clock of the interactive console and of every
multiuser system), `idle` waits in one place. It selects on the wake-up and
on a host timer that is set for the next timer due in any process, for at
most 50 milliseconds. After each wake-up it tests the waits. After the whole
50 milliseconds, it makes every waiting process try its wait again
(`retryWaiters`). Each process executes its XFC once, which keeps Ctrl/C and
the limits of the run working. An idle machine therefore runs the attempts
of its waiting processes at most 20 times a second, and the time spent
waiting is charged to no process.

A retry is not an event, and nothing has ended the wait. The scheduler
holds a retried process as computable so that the process runs, but the
process remembers the wait it was in (`Environment.retried`). Until the
process next has the CPU, SHOW SYSTEM, `JPI$_STATE`, and `F$GETJPI` report
that wait (`shownState`, in `corevms/waits.go`). A process that runs before
the retried ones, such as the process of a user whose line has just been
typed, therefore sees them waiting, as it would on VMS.

With the instruction-count clock, time is counted in instructions. `idle`
advances the time to the next timer due (the jump of `Engine.IdleUntil`),
expires the timer, tests the waiting processes, and repeats, for up to 64
timers. If no timer is pending, it waits in the host for a terminal line,
for up to 50 milliseconds. When a process waits on the time of the host (the
DCL WAIT command, and process 1 lending the CPU, section 7.12), `idle`
doesn't jump. It waits in the host instead, and tests the waits every 2
milliseconds for up to 50, while the clock follows the host time as far as
the next timer. After that, every waiting process tries its wait again at
once.

**CPU time and the null process.** On VMS, the clock interrupt occurs every
10 milliseconds and adds a tick to the CPU time of the process that it
interrupted. When no process is computable, the scheduler runs the null
process, which has process index 0, priority 0, and no address space of its
own. The null process therefore collects all the time that no other process
used. govax measures CPU time instead of sampling it. The engine keeps a
*busy time* (`Engine.BusyTime`, `cpu/busy.go`) that advances only while
instructions run. In quantum mode, busy time is the count of the clock ticks
that instructions produced. (An idle jump advances the system time but not
the busy time.) With the host clock, busy time is a stopwatch. The stopwatch
starts when a run begins (`BeginRun`) and stops when the run ends
(`EndRun`). It is paused (`PauseBusy`) while the host waits, or does work of
its own, inside a run:

- the sleeps of the scheduler
- a read of the terminal
- a console command that an image requests
- the DCL of a subprocess, which is Go code

`System.accountTime` charges the busy time since its previous call to the
current process. It is called at every scheduling call and whenever the
current process changes. The CPU time of a process restarts at its login, so
the instructions of the boot, which run in the context of process 1, are not
charged to the user.

The null process is a record, not a process that the scheduler chooses. Its
time (`System.NullTime`) is the uptime less everything that was charged to
processes, including deleted processes, so the two always add up to the
uptime. The null time includes the idle time, the time that the prompt
waits, the time of commands that are Go code, and the boot. SHOW SYSTEM
doesn't list the null process, and neither does SHOW SYSTEM on VMS.
`govax --stats` shows both totals. In quantum mode, the system time counts
instructions, so it hardly advances while the host waits. For that reason,
when the DCL WAIT command ends, it advances the time by the interval that it
was asked for (or by the host time that it took, if a Ctrl/Y ended it
sooner), through `IdleUntil` again. F$TIME after `WAIT 00:00:01` is then a
second later, as on VMS.

### 7.7 ASTs

An **AST**, an asynchronous system trap, is a procedure call that VMS makes
on behalf of a program, between two of its instructions, when something that
the program asked about happens. Examples are a timer expiring (the astadr
argument of $SETIMR), an I/O request completing, a lock being granted, a
subprocess ending, and a $DCLAST request. govax keeps the pending ASTs of
each process in Go (`Process.ast`, `corevms/ast.go`), together with the
state that VMS keeps for each access mode: whether ASTs are enabled in the
mode ($SETAST, PCB$B_ASTEN) and whether an AST is running in it
(PCB$B_ASTACT).

**The time of delivery.** At every instruction boundary, the engine calls
`NextAST` for the running process. VMS keeps the ASTs of a process in one
queue that is ordered by mode, with kernel-mode ASTs first and the oldest
AST first within a mode. The VMS AST delivery interrupt examines only the
first AST in the queue (sections 7.2.2 and 7.3.1 of the book). That AST, of
mode m, is delivered only if all of the following are true:

- The CPU is in mode m or in a less privileged mode. A kernel-mode AST
  interrupts user code, and the CPU switches into kernel mode to run it. A
  user-mode AST never interrupts kernel code.
- IPL is below 2 (IPL$_ASTDEL), and the CPU isn't on the interrupt stack.
- ASTs are enabled in mode m.
- No AST of mode m is running already. An AST routine is therefore never
  interrupted by another AST of its own mode, and it does not need to be
  reentrant.

If the first AST can't be delivered, no AST is delivered, and the ASTs
behind it wait for it. The govax list isn't kept in mode order, so
`deliverableAST` finds the AST that would be at the head of the VMS queue.

**The frame.** If the mode of the AST is more privileged than the current
mode, `NextAST` switches to it: it saves the current SP in the stack pointer
register of the current mode and loads the stack pointer of the AST's mode.
It then pushes 6 longwords, which are both the argument list of the routine
and the state that is needed to return:

```text
  SP+0   5        argument count
  SP+4   astprm   the request's parameter
  SP+8   R0       the interrupted program's R0 and R1
  SP+12  R1
  SP+16  PC       where it was
  SP+20  PSL      and its status
```

The engine calls the routine as `CALLG (SP), routine` would, with
`EXE$ASTRET` as the return address. `EXE$ASTRET` is a stub that the machine
places in S0 with the shim stubs (`ASTExitStub`). On VMS, an AST routine
returns to EXE$ASTRET in the executive (section 4.4.7 of the book), so a
traceback shows the same return point on both systems. The stub jumps to the
`SYS$CLRAST` entry of the system service vector. The service
(`serviceSysClrast`) pops the 6 longwords, restores R0, R1, PC, and PSL, and
switches back to the interrupted mode. The interrupted instruction stream
then continues.

The 6 longwords are on the stack of the AST's mode, so a user-mode AST
routine can write over the saved PSL. VMS returns from an AST with an REI,
and REI refuses a PSL that the mode is not entitled to. The service applies
the same rules (`cpu.REIAllows`, section 4.6). It refuses a saved PSL that
names a mode more privileged than the mode of the AST, that has an interrupt
priority level above 0 outside kernel mode, or that has a must-be-zero bit
set. A refused PSL is a reserved operand fault, which is a condition of the
program. The AST is over in either case. Without the check, a program could
raise its own interrupt priority level to 31, and the CPU would then refuse
to load the context of the process at the next switch (section 7.4), which
stops the system.

An AST routine may also never return. A condition handler can call `$UNWIND`
to unwind out of the routine into the program that it interrupted. (The
unwinding that section 10.7 describes goes through the RET of each frame,
and the RET of the AST routine is redirected in the same way as any other.)
In that case nothing passes through `SYS$CLRAST`, so the unwind itself ends
the AST. When the frame that receives control lies above the 6 longwords of
the AST, `finishUnwind` marks the AST of that mode as not running, and the
next AST is delivered at once, as on VMS 7.1.

**The AST of the command interpreter.** DCL interrupts the image of its
process with an AST when Ctrl/Y is typed (section 7.13). On VMS, DCL is
supervisor-mode code and its AST is a supervisor-mode AST. A user-mode image
can't hold that AST back. `$SETAST` changes only the mode of its caller, and
a user-mode AST routine that never returns blocks only user-mode ASTs. A
user can therefore always interrupt a program of their own.

The govax DCL is Go code that is reached from a stub in S0, which runs in
supervisor mode (section 7.11). The AST of DCL is therefore an ordinary
supervisor-mode AST, and `QueueCLIAST` queues it for supervisor mode. The
rules of this section then apply to it as they apply to the AST of the VMS
DCL:

- The AST is ahead of every user-mode AST in the queue.
- The AST is delivered whether or not user-mode ASTs are enabled, and
  whether or not a user-mode AST routine is running. Each mode has its own
  switch and its own active flag.
- The CPU changes to supervisor mode and to the supervisor stack to run the
  AST. No part of the AST is on the stack of the image. An image whose stack
  pointer addresses no memory can therefore be interrupted.
- While the AST runs, the CPU is in supervisor mode, where no user-mode AST
  is delivered. The image is paused beneath the AST.
- An inner mode that is entered for an AST starts with a new PSL. The new
  PSL holds the mode of the AST and, as its previous mode, the mode that
  was interrupted. The condition codes, the trap enables, and the T bit of
  the interrupted code remain in the frame of the AST, and the return from
  the AST restores them. An image that runs with the T bit set therefore
  causes no trace trap in the AST of DCL.

A program that calls `$SETAST` to disable its ASTs and then loops can
therefore be interrupted from its own terminal.

DCL does not remain in its AST while it reads commands at the Ctrl/Y
prompt. When the AST is delivered, the shim first marks supervisor mode as
having no active AST (`SetAsideCLIAST`). The frame of the AST remains on
the supervisor stack, which user-mode code can't write. A process that
waits at the Ctrl/Y prompt therefore reports no active AST, as a process on
VMS 7.1 does (`JPI$_ASTACT` is 0). The command that ends the Ctrl/Y level
determines how the frame is used (section 7.13).

On a VAX, the ASTLVL field of the PCB tells REI when to request the AST
delivery interrupt. In govax the field is always 4 ("none pending"), because
the engine checks for an AST at every instruction boundary and uses no
interrupt. Image rundown discards the pending user-mode ASTs of the image
and enables user-mode ASTs again (`flushUserASTs`). When an image ends and
DCL resumes, DCL discards any supervisor-mode AST that is still queued and
marks no supervisor-mode AST as running (`EndCLIASTs`). The frame that an
AST left on the supervisor stack is abandoned with the image.

### 7.8 Event flags, hibernation, timers, and suspension

**Event flags** (`corevms/eventflags.go`) are 128 bits for each process, in
4 clusters of 32. Clusters 0 and 1 (flags 0 to 63) belong to the process
alone (`Process.LocalEventFlags`). Clusters 2 and 3 (flags 64 to 127) are
*common* clusters, which are named and are shared by the processes of a UIC
group. A process reaches a common cluster only after `$ASCEFC` associates
the cluster with cluster number 2 or 3. A common cluster is a
`corevms.EventFlagCluster` in a table of the System. A temporary cluster is
deleted with its last association. A permanent cluster lasts until `$DLCEFC`
marks it for deletion and its last association ends. When any process sets a
flag in a common cluster, the event is reported to every process that is
associated with the cluster (`postFlag`), so a process that waits in CEF
wakes at once. `$WAITFR`, `$WFLAND`, and `$WFLOR` wait with a test of the
flags of the cluster. `$SYNCH` waits for a flag and an I/O status block
together.

**Hibernation** (`corevms/hibernate.go`) is one flag for each process, "wake
pending". `$WAKE` sets the flag, in any process. `$SCHDWK` sets it later,
from the timer queue of the target process. `$HIBER` waits in the HIB state
until the flag is set, and then clears it. Because it is a flag and not a
count, two `$WAKE` calls before a `$HIBER` end only that one `$HIBER`.

**Timers** (`corevms/timers.go`). Each process has its own list of pending
`$SETIMR` and `$SCHDWK` requests, each with its expiry time. At each call,
the scheduler expires the due timers of every process (section 7.5). It also
limits the number of instructions before its next call, so that no timer
expires late. The AST check at each instruction boundary expires the timers
of the running process too. An expired `$SETIMR` request sets its event flag
and queues its AST, if it has one. An expired `$SCHDWK` request sets the
wake-pending flag. Either reports the event with the boost of a timer.

**Suspension** (`corevms/suspend.go`). `$SUSPND` stops a process until
`$RESUME`. A computable or running process goes into the SUSP state. A
waiting process keeps its wait state, as VMS 7.1 showed, but no event ends
its wait while it is suspended.

### 7.9 Communication between processes

VMS provides 4 ways for processes to cooperate, and govax has all of them.

**Mailboxes** (`corevms/mailbox.go`, `mbxdriver.go`) are software devices
that hold messages. `$CREMBX` creates a mailbox, named `MBAn`, in the device
table of the System. Any process may assign a channel to it by that name or
by a logical name, if the protection mask of the mailbox allows. When a read
is waiting, a write passes its message directly to the reader. Otherwise the
message is queued, and a write without `IO$M_NOW` remains pending until the
message is read. A write to a full mailbox (one whose buffer quota is used
up) waits in MWAIT for the resource RWMBX, unless the process turned off
resource waits ($SETRWM) or the write specified `IO$M_NORSWAIT`. Each read
that makes room reports the resource to the waiting writers. A temporary
mailbox is charged to the byte limit of the job that creates it, for as
long as the mailbox exists (section 7.23). Section 8 has
the details of the driver: the IOSB, attention ASTs, and end-of-file
messages.

**Global sections** (`corevms/gblsec.go`) are pages that several processes
map. The PTEs of each process point to the same frames, so a store by one
process is visible to the others at once (section 5.7, and section 6.8 when
paging is on). A section has a group name or a system name, and a UIC
protection mask. A temporary section lasts until its last mapping is
removed. A permanent section lasts until `$DGBLSC` marks it for deletion and
its last mapping is removed. Processes coordinate their use of a section
with the other 3 mechanisms, or with the interlocked instructions, which a
process switch never divides (section 7.4).

**The lock manager** (`internal/lck`, with the services in `corevms/enq.go`)
implements the rules of the VMS lock manager. A process requests a lock on a
*resource*, which is a name that the cooperating processes agree on, in one
of 6 modes (NL, CR, CW, PR, PW, EX). Each resource has granted, conversion,
and waiting queues, which are first in, first out. The package implements
the compatibility table of the book, parent locks and sub-resources, value
blocks, and NOQUEUE (chapter 13 of the book). Like `internal/sched`, the
`lck` package knows nothing about a process except its PID. It reports what
happens to a lock (it is granted, or it blocks another lock) as an event.
The record of the request in corevms carries out the event in the process
that owns the lock:

- It writes the lock status block through the address space of the owner.
- It sets the event flag of the request.
- It queues the completion AST or the blocking AST.
- If the owner is waiting, it makes the owner computable (`reportEvent`).

A request that has waited for the `DEADLOCK_WAIT` interval starts the
deadlock search that the book describes (`lck/deadlock.go`). The victim of
the search receives `SS$_DEADLOCK`. The record locks and file sharing of RMS
use the same lock database (section 9).

**Event flags and wakeups** (section 7.8) carry no data, but they are often
all that two processes need: a flag in a common cluster, or a `$WAKE` of a
hibernating server.

### 7.10 Process creation and deletion

**$CREPRC** (`corevms/creprc.go`) only checks its arguments and builds the
process. Everything else happens in the new process when it first runs,
which is also the order on VMS. `CreateProcess` does the following:

1. It checks the request:
   - the status flags
   - the lengths of the name and of the strings
   - the codes in the quota list
   - the base priority, which may not be above 31
   - the privileges that some requests need
   - the MAXDETACH limit of the account: a creator without DETACH or CMKRNL
     must have fewer detached processes alive than the limit (`SS$_EXPRCLM`)
   - the name: no process in the UIC group of the new process may have it

   The privileges are as follows. A detached process with another UIC needs
   DETACH or CMKRNL, and so does a batch or network process. A network
   process also needs NETMBX. A request to disable swapping needs PSWAPM, a
   request to disable accounting needs ACNT, and a trusted process needs
   DETACH.
2. It works out the quotas of the new process (`resolveQuotas`,
   `corevms/quotas.go`). The quotas of a subprocess are limited to those of
   its creator, and the CPU time that it receives is deducted from the limit
   of its creator. A detached process whose creator holds DETACH or CMKRNL
   receives the quotas that it requests.
3. It allocates a slot in the process table (section 7.2). A **subprocess**,
   which is created without a UIC, joins the job of its creator and counts
   against PRCLM. A **detached** process, which is created with a UIC or
   with `PRC$M_DETACH`, starts a job of its own, with its own job logical
   name table.
4. It builds the table area, stacks, and PCB of the process (section 7.3),
   and writes the PCB that the first switch loads: the stack pointers and
   page table registers, user mode, and a PC of 0 as a placeholder, because
   the startup of the process decides where the image starts.
5. It assigns to the process the default device and directory of its
   creator, its privileges (those requested, limited to the creator's own
   unless the creator holds SETPRV), its base priority (no higher than the
   creator's unless the creator holds ALTPRI), and a `ProcessStartup` record
   that names the image and its SYS$INPUT, SYS$OUTPUT, and SYS$ERROR.

When `$CREPRC` returns, the process is computable at its base priority, with
no boost. (In runs on VMS, a new process was 2 or 3 above its base priority,
which matches no rule in the book, so govax adds no boost.)

**Startup** (`corevms/startup.go`). The first time that the scheduler
switches to the new process, `switchTo` calls `startProcess` instead of
letting the process execute its first instruction. `startProcess` runs in
the context of the new process, with its address space and its stacks, and
does the following:

1. It opens the SYS$ names as process-permanent files (section 8).
2. It has the machine activate the image in the P0 region of the process and
   build its IMAGE$INIT driver, as RUN does (section 11).
3. It starts the image (`cpu.Engine.StartImage`). The CPU changes to user
   mode on the user stack of the process, with a new PSL. The driver is
   called there, on a frame whose saved FP is 0 (section 10.8).

A process that runs DCL has no image to start. The startup of such a process
puts the CPU in the CLI stub instead, in supervisor mode (section 7.11).

The image is found through the RMS session of the new process, from the
default directory that the process received from its creator
(`ImageProcess.mainSession`). The session of process 1 isn't used, because
in a multiuser system process 1 is the job controller, and its default
directory belongs to no user. If the image of a process can't be activated
(for example, because it doesn't exist), the process is deleted at once with
the status of that failure. Its creator learns of the failure only from the
termination message, as on VMS, because `$CREPRC` has already succeeded.

**RUN (Process)** (`dclshell/runprocess.go`) is the DCL command that calls
`$CREPRC`. When RUN has any of its process qualifiers, DCL builds a
`CreateRequest` from them (the streams, the name, the UIC, the priority, the
privileges, a quota list, and the status flags) and calls `CreateProcess` in
its own process, as the VMS DCL calls the service. When the command has
`/DELAY`, `/SCHEDULE`, or `/INTERVAL`, DCL then schedules the wakeups of the
process with `$SCHDWK` (`ScheduleWakeup`). Two things are particular to a
process that RUN creates:

- It has no terminal, and when it runs an image, it has no process-permanent
  files either. `startProcess` defines SYS$INPUT, SYS$OUTPUT, and SYS$ERROR
  as plain logical names in the process table, in executive mode, with the
  strings that `/INPUT`, `/OUTPUT`, and `/ERROR` supplied. Nothing is opened
  until the image writes, and RMS then opens the name as it opens any file
  (`LogicalStreams`, `defineStreamNames`).
- `SYS$SYSTEM:LOGINOUT` names no image, because the govax LOGINOUT is Go
  code. The process runs DCL instead. DCL reads the `/INPUT` file as a
  command procedure at level 0, writes to the `/OUTPUT` file, and logs out
  at the end of the input file. If RUN specified `/AUTHORIZE`, DCL first
  runs the login procedures (`LogIn` with the authorization record of the
  creator, as a batch job logs in).

**Detached processes.** A process that `$CREPRC` creates with a UIC or with
`PRC$M_DETACH` is the master of a job of its own (section 7.2), and has no
owner. Nothing connects it to its creator after `$CREPRC` returns. When the
creator logs out, is hung up, or is deleted, the subprocesses of the creator
are deleted (the whole tree, from its leaves up, as described below), but
the detached process is not. It lasts until its image exits, until STOP or
`$DELPRC` deletes it, or until the system shuts down. A single-user govax
ends when process 1 logs out. It then stops the detached processes that
remain and reports how many there were. In a multiuser govax, the detached
processes of a user continue after the user logs out (section 7.18).

**The hibernate-and-recall loop.** A process that is created with
`PRC$M_HIBER` starts by hibernating: its IMAGE$INIT driver calls `$HIBER`
before it calls the image (section 11.10). When the process is woken, the
driver calls the main routine. When the routine returns a success status,
the driver calls `$HIBER` again, then the main routine again, and so on,
without activating the image a second time (step 22 of the process creation
chapter of the book). The static data of the image keeps the values that the
previous call left there, and its LIB$INITIALIZE routines run only once. A
failure status ends the loop with `$EXIT`, which runs the exit handlers of
the image and deletes the process. A `$EXIT` from inside a call does the
same. This is how the `/INTERVAL` qualifier of RUN calls an image at each
interval: it combines the repeating wakeup of `$SCHDWK`, the timer queue
(section 7.8), and this loop. The CANCEL command is `$CANWAK`, which removes
the wakeups that are scheduled for the process and leaves the process
hibernating.

**Deletion** (`corevms/delete.go`). A process that runs an image ends when
the image does. The image ends at a call of `$EXIT`, which the image issues
itself or which the driver issues when the main routine returns. `$EXIT`
calls the exit handlers and then finds no handler left in any mode (section
10.8). `DeleteProcess` then runs in the context of the process, and performs the
steps of section 22.2.1 of the book in order:

1. It runs down the image. The RMS files of the image are closed, its
   user-mode channels are deassigned, and its user-mode ASTs are discarded.
2. It runs down the process. Every channel is deassigned, every allocated
   device is deallocated, and the locks of the process are released.
3. It returns the unused CPU time to the owner of the process.
4. It sends the **termination message**, if the creator named a mailbox. The
   message is an 84-byte accounting record (`corevms/termmsg.go`):
   `MSG$_DELPROC` and the `ACC$` fields, which hold the final status, the
   PID, times, and counts.
5. If the process holds the terminal, it returns the terminal (section
   7.12).
6. It notifies the LIB$SPAWN parent, if there is one (section 7.11).
7. It removes the process from the table, the scheduler, and its job.

The CPU is still using the page tables, stacks, and PCB of the process, so
the next `switchTo` frees them, once the CPU holds another process. The
scheduler chooses another process at once, because the deleted process has
been removed from the scheduler.

A process that has subprocesses can't be deleted before them. It marks each
subprocess for deletion and waits (in MWAIT). Each subprocess is deleted in
its own context and is removed from the subprocess count of its owner. When
the last subprocess has been deleted, the deletion of the owner continues. A
tree of processes is therefore deleted from its leaves up. **`$DELPRC`** of
another process only marks the process for deletion (`deletePending`). The
deletion runs the next time that the scheduler gives the process the CPU,
before anything else that the process would run, as the special kernel-mode
AST does on VMS. `$FORCEX` instead queues a user-mode AST to the target that
calls `$EXIT` with the given status.

### 7.11 Processes that run DCL

A process that LIB$SPAWN creates, or that `$CREPRC` creates with the image
`LOGINOUT.EXE`, runs a command interpreter instead of one image
(`corevms/cliprocess.go`). On VMS, that interpreter is DCL. In govax, it is
the same DCL that the console runs (`internal/dclshell/subcli.go`), with the
same grammar and the same commands. Each process has its own DCL state:
symbols, command levels, `$STATUS`, default directory, logical names, and
open files. Only the commands that operate the machine itself (ASM,
INITIALIZE/MEMORY, INITIALIZE/VAX, SET QUANTUM, GO, and CALL) are reserved
for process 1 (`processOneCommands`, `ProcessOneOnly`).

**LIB$SPAWN** (`corevms/spawn.go`) creates the subprocess as `$CREPRC` does.
It also passes the following from the parent to the subprocess:

- a name, which by default is the user name of the parent followed by `_n`
- the SYS$INPUT, SYS$OUTPUT, and SYS$ERROR of the parent, unless the call
  names others
- the base priority and the current privileges of the parent
- copies of the DCL symbols of the parent
- copies of the process logical names of the parent that are in user mode or
  supervisor mode

Unless the `CLI$M_NOWAIT` flag is set, LIB$SPAWN does not return until the
subprocess is deleted, and the parent waits in LEF. When the subprocess
ends, Go code delivers its final status, the event flag, and the AST to the
parent directly (`completeSpawn`). The VMS LIB$SPAWN reads a termination
mailbox instead, but the parent cannot tell the difference.

**The CLI runs in the process.** DCL is Go code, but a process runs only VAX
code. The startup of the process therefore puts the CPU in a few
instructions in S0, the *CLI stub* (`ResumeInterpreter`,
`corevms/cliprocess.go`). The stub runs in supervisor mode on the supervisor
stack of the process, as the VMS DCL does:

```text
stub:   .WORD   0
loop:   MOVL    #cliShimCode, R0
        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND: the CLI, in Go
        PUSHL   R0                  ; the CLI's final status
        CALLS   #1, @#SYS$EXIT      ; logs out: deletes the process
        RET
args:   .LONG   0                   ; an empty argument list
ctrly:  .WORD   0                   ; the Ctrl/Y AST's entry mask
        MOVL    #cliShimCode, R0
        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND, in the AST
        RET
term:   .WORD   0                   ; the termination handler's entry mask
        MOVL    #cliShimCode, R0
        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND: the image has ended
        RET
chms:   MOVL    #cliShimCode, R0    ; the change mode handler (no entry mask)
        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND: a CHMS
        ADDL2   #4, SP              ; remove the change mode code
        REI
```

The loop has no call frame. It runs with FP 0 and with the stack pointer at
a fixed address near the top of the supervisor stack (`cliStackBase`). DCL
therefore saves nothing while an image runs and restores nothing afterward.
The 5 longwords above that address hold the exit control block of the
termination handler, which is described below.

**Only the stub reaches the shim.** The page of the stub is in S0, where
every mode can execute it, and any program can execute the same two
instructions elsewhere. The shim therefore checks who entered it
(`fromStub`). The PSL must show supervisor mode, and the PC must be the
address of one of the 4 XFC instructions of the stub. An image cannot run
code of its own in supervisor mode, because a program enters an inner mode
only through the handlers of that mode, and the supervisor-mode handlers
belong to DCL. For an XFC in any other mode, the shim does nothing and
returns `SS$_NOPRIV`.

**A CHMS from an image.** The CHMS instruction is the way that the
architecture provides from user mode into supervisor mode. On VMS, the
callback routines of an image reach DCL through a CHMS, and DCL declares a
supervisor-mode change mode handler to receive the trap (section 10.7). The
stub declares its `chms` routine as that handler when it starts
(`SetChangeModeHandler`). A CHMS that an image executes therefore enters
the shim in supervisor mode. The trap pushes the change mode code, the PC,
and the PSL of the image on the supervisor stack. No part of DCL is on the
stack of the image.

One request arrives in this way, which is LIB$PAUSE. The Go routine behind
LIB$PAUSE runs in user mode, inside the XFC of the library entry. It marks
the request (`pauseRequested`) and returns a `ChangeModeRequest`. The
engine then ends that XFC in the same way that it ends a CHMS instruction
(`cpu.ChangeModeTrap`). The shim passes the CPU to the interpreter, which
reads commands at the Ctrl/Y level while the image is paused beneath the
frame of the trap. The command that ends the level has the same 3 effects
as after a Ctrl/Y (section 7.13):

- CONTINUE returns from the handler with REI, and LIB$PAUSE returns
  SS$_NORMAL to its caller.
- EXIT replaces the PC and the PSL in the frame of the trap
  (`ExitFromChangeMode`). The REI then returns to the call of `$EXIT` in the
  image driver, and the exit handlers of the image are called.
- STOP ends the image at once. No exit handler is called.

After EXIT or STOP at the prompt of a pause, `$STATUS` is SS$_NORMAL, as on
VMS 7.1.

The shim answers every other CHMS by its change mode code, as VMS 7.1
answered the codes that a probe tried (`unrequested`):

- For codes 2, 3, and 4 it puts SS$_ACCVIO in R0, and the handler returns to
  the image.
- For code 1 the image exits with SS$_NORMAL. The shim replaces the PC and
  the PSL in the frame of the trap, as EXIT at a pause does. On VMS the
  program did not continue and nothing was reported. Whether its exit
  handlers were called is not confirmed.
- For any other code it puts CLI$_INVREQTYP in R0, and the handler returns
  to the image.

The mark that identifies a pause is set by Go code, in the same instruction
that causes the trap. An image therefore cannot forge the mark by executing
a CHMS of its own. The shim reads the change mode code, which the CPU wrote
on the supervisor stack, and only compares it with constants. It reads
nothing else that the image supplied: not a register, and not memory.

Process 1 of a single-user govax has no stub, because its DCL is the
console, which runs between runs of the machine. Two things differ there:

- The Go routine of LIB$PAUSE reads the Ctrl/Y level directly, and no CHMS
  occurs. For CONTINUE, LIB$PAUSE returns SS$_NORMAL to its caller. For
  EXIT, the routine calls `$EXIT` on the stack of the image
  (`Environment.ExitRequest`), so the exit handlers of the image are called.
  STOP ends the image at once.
- RUN declares a change mode handler for supervisor mode the first time that
  it starts an image in user mode (`declareConsoleChangeMode`,
  `machine/run.go`). The handler is a few instructions in an S0 pool page.
  It compares the change mode code with 1 to 4 and gives the answers that
  the shim gives, then removes the code from the stack and returns with
  REI. A CHMS from an image therefore receives the same answer in every
  process.

The interpreter for each such process runs on a goroutine of its own, which
alternates with the engine. The shim hands the CPU to the interpreter and
waits until the interpreter hands it back, so only one of the two runs at a
time. The interpreter hands the CPU back in the following cases:

- **After each command**, the interpreter yields (`Environment.Yield`). The
  process stays computable and goes to the back of its queue. Its XFC runs
  again, with the next command, when the scheduler next chooses the process.
  As a result, the commands of a SPAWN/NOWAIT procedure interleave with the
  commands of process 1. The exception is a command that is typed at a
  terminal, at command level 0. There the interpreter continues directly to
  read the next command, as the VMS DCL does, and the read waits for the
  user. A yield counts as the end of a quantum. A yield at that point would
  therefore cost the user the priority boost that the terminal read had just
  given them, and would place them behind a computing process before they
  saw their prompt.
- **To wait**, the interpreter returns the CPU in 3 cases: when a command
  line from a terminal or a mailbox has not arrived, when a command reads a
  line from SYS$INPUT at the terminal, and for the time of a WAIT command.
  The commands that read lines from SYS$INPUT are CREATE, TYPE SYS$INPUT,
  and LINK for its options. They read through the `ReadInput` method of
  `dclcmd.Context`, which is `subprocessCLI.readInput`. A Ctrl/Y ends that
  read, as it interrupts the image that reads on VMS. The shim returns
  `ErrWait`, and the process waits in the scheduler as it does for any
  service.
- **To run an image**, RUN activates the image in the P0 space of the
  process. The shim then declares the termination handler of DCL
  (`declareTermination`), which is a supervisor-mode exit handler whose
  routine is `term`. The exit control block of the handler is at the top of
  the supervisor stack, in memory that an image can read but cannot change.
  The VMS DCL also declares its handler again before each image, because an
  exit handler is called only once. The shim then asks the engine to start
  the image (section 10.8). The CPU changes to user mode on the user stack,
  with a new PSL, and the driver of the image is called there. The stack
  pointer of DCL remains in the SSP register. No part of DCL is on the stack
  of the image or in the registers of the image.
- **When the image ends**, the `$EXIT` of the image calls the exit handlers
  of the image in user mode. `$EXIT` then changes to supervisor mode and
  calls `term` (section 10.8). The shim reports the end of the image, and
  the machine returns the process to DCL (`endCLIImage`). The CPU is placed
  at the MOVL of the loop, in supervisor mode, with a new PSL and the stack
  pointer of the loop. The mode, stack, registers, and PSL that the image
  left are not used. The image is then run down, and the shim resumes the
  interpreter in the middle of the command (or the procedure) that ran the
  image, with the status of the image. An image can also end without the
  handler. STOP after a Ctrl/Y, the end of a debugger session, and a failure
  in govax itself all end an image in this way. Such an image reaches the
  same code, and the handler is then cancelled.
- **To log out**, the interpreter returns the final status, which the stub
  passes to `$EXIT`. No exit handler is declared in any mode at that point,
  so the process ends (section 7.10).

The CLI of a LOGINOUT process also echoes each command that it reads from a
file or a mailbox, because DCL verification is on for a job that is not
interactive. When the CLI ends, it writes the LOGOUT report. A probe on VMS
showed both behaviors.

**The image a command would have run.** On VMS, nearly every DCL command
runs an image, and JPI$_IMAGNAME names that image while it runs. govax
carries out most commands in Go, with no image. WHAT, SHOW SYSTEM, or
F$GETJPI in another process, and Ctrl/T, must nevertheless show what VMS
would show. While such a command runs, the dispatcher (`dispatchParsed`)
therefore assigns to the process the name of the image that VMS runs for the
command (`pseudoImage`, in `dclshell/imagname.go`, which records the image
that VMS 7.1 was observed to run for each command). The name is a file in
SYS$SYSTEM. It has a version number only for an image that VMS does not
install, because the IMAGNAME of an installed image on VMS has none. A
command that the VMS DCL performs itself (`isDCLOwn`) has no image name.

**A long command gives up the CPU.** A DCL command is Go code that runs
while the engine is stopped in the shim, so nothing else runs until the
command returns. On VMS, a long COPY is an image, and its quantum ends as
the quantum of any other image does. govax obtains the same effect from
yield points, which are places in the loops of a long command where the
command may stop for a while. A command reaches a yield point through the
`Yield` method of `dclcmd.Context`, and the loops inside RMS reach one
through `rms.Session.Yielding`. At a yield point, `Interpreter.CommandYield`
gives up the CPU if another process is computable and the command has run
for a slice. A slice is `vax.command.slice` milliseconds of host time (20 by
default). On the instruction-count clock, the command gives up the CPU at
every 64th yield point instead, so that a run is the same every time. The
DCL of a subprocess hands back the same `yieldCommand` that it hands back
after a command, and process 1 lends the CPU (section 7.12). The yield goes
through the ordinary choice of the scheduler, so a boosted process loses one
priority level at each yield, as it does at the end of a quantum. Five rules
keep a yield safe:

- **The data that the command holds may change meanwhile.** Another process
  may write to the same directory. A loop that holds an open directory
  therefore reads the directory again after a yield that gave up the CPU
  (`reopenDirectory`). The bitmaps of the volume are shared among all of its
  users, so they need no such step.
- **A file updated whole is held.** LIBRARY reads a library, changes its
  copy, and writes the library back. It yields in between, as it reads its
  input files. A second LIBRARY command on the same library, run in the
  meantime, would read the old library, and the command that wrote last
  would destroy the change that the other made. An updater therefore holds
  the file (`rms.Session.HoldForUpdate`) from the time that it reads the
  file until just before it writes it. The hold is the access that LBR$OPEN
  requests to update a library (`HoldFile`). No one else may read or write
  the file through the file system or RMS, so LIBRARY, the LBR$ routines of
  a program, and an RMS open all wait for each other. A host file has no
  such access, so it is held by its name, in the mount table that every
  process shares. The hold is on the file ID, and a rewrite changes the file
  ID, so the holder releases the hold just before it writes. A rewrite
  (`RewriteRecordFile`) creates a temporary copy, deletes the old file, and
  writes the new file at the same name and version. The rewrite gives up the
  CPU at none of its steps, so nothing runs in between. A reader of the
  whole file finds the file as it was before the update or as it is after
  the update, never missing or half written. A reader of a library (LINK,
  LIBRARY/LIST) reads it as LBR$OPEN opens a library for reading
  (`rms.Session.ReadShared`). While another process holds the library for an
  update, the read is refused and the reader waits its turn, as the VMS LINK
  command does. Several readers can read a library at the same time.
- **A file being written or read is open.** A command that creates a new
  file writes it in steps that may yield: a record file is written block by
  block, and the output of a COPY is written one buffer at a time. On VMS,
  the writer is an image that has the file open, and a reader that opens the
  file in the meantime is refused. The creator therefore holds the file from
  the moment that the file exists, with the access that an RMS open for
  writing with no sharing requests (FAC=PUT, SHR=NIL: `rms/newfile.go`). The
  creator releases the file when the file is written or when the command
  unwinds. A command that reads a whole file participates in the sharing of
  the file as an RMS open for reading would (`rms/readhold.go`). Such
  commands are TYPE, SEARCH, COPY for its input, MACRO for its source, LINK
  for its objects, RUN for its image, `@` for its procedure, and LIBRARY for
  its input. Each command uses its own sharing: most share the file with
  other readers only, and TYPE and SEARCH share it with writers too. A
  reader that another opener keeps out fails at once with RMS$_FLK, "file
  currently locked by another user", under the message of its own command
  (`OPENIN` for MACRO, `IMGNAME` for RUN, and so on), as the VMS commands
  do. None of them waits. An open by the same process (a DCL OPEN/WRITE, for
  example) is another opener like any other. DELETE and PURGE leave a file
  that a writer has open, and report RMS$_FLK. A file that is only being
  read is deleted at once, and its blocks are freed when the last reader
  closes it.
- **A deletion unwinds the command.** If the process is deleted while it has
  given up the CPU, the hand-back unwinds the interpreter (`errCLIAborted`)
  through the deferred calls of the command, which release its holds and
  claims and close its files.
- **A Ctrl/Y waits, except in a wait.** A Ctrl/Y is noted, and DCL acts on
  it when the command ends, as it does for any DCL command. A command that
  must wait for something that another process does waits with
  `Interpreter.CommandWait` (the `Wait` method of `dclcmd.Context`). LIBRARY
  and LINK wait in this way for a held library, for up to 2 minutes, as the
  VMS LBR$OPEN routine waits. WAIT uses the same loop. The process waits
  while the other processes run, until the test that the command supplies
  reports that the command may continue, the time is up, or a Ctrl/Y or
  Ctrl/C is typed. In a wait, the command is at a safe point, so DCL acts on
  the key at once, as it does for an image that it interrupts. DCL reads the
  Ctrl/Y level with the command paused. CONTINUE lets the wait continue.
  EXIT, STOP, or a command that runs an image ends the command, with its
  library unchanged and `$STATUS` set to `SS$_CONTROLY`. The key also aborts
  every subprocess that was spawned with `/NOWAIT` and that reads the same
  terminal (`System.AbortSharedInput`), as a Ctrl/Y on VMS interrupts every
  process that shares the terminal.

**A compile runs beside the machine.** A compile is almost entirely
computation that touches nothing that belongs to the machine, and a yield
point cannot split it. FORTRAN and PLI therefore run the compiler and the
MACRO assembler on a goroutine of their own, the *work*
(`Interpreter.CommandOffload`, `dclshell/offload.go`), while the process
waits in LEF and the machine runs the other processes. When the work needs a
file (an `INCLUDE`, a module from a text library, the system macro library),
it asks for the *baton*: the call is handed to the DCL goroutine of the
process, which runs the call when the process next has the CPU. As a result,
RMS runs only where it has always run. The DCL of a subprocess waits by
handing back `yieldOffload`, and its shim waits with `WaitUntil` until the
work is done or has a call. Process 1 lends the CPU with the same test. The
host time of the work is charged to no process, as the host time of any DCL
command is charged to none. If the process is deleted in the meantime, its
DCL unwinds and the work is abandoned: the next call that the work makes for
the baton fails without running anything. Offloading needs the host clock,
because the speed of the work is the speed of the host. On the
instruction-count clock, the compile runs inline, as any command does.

### 7.12 The terminal and lending the CPU

Every process reads a terminal. In single-user govax, every process shares
one terminal, the console, which is the standard input of govax. A process
that reads a line must not stop the others, so terminal reads follow the
rules in this section.

**Lines** (`corevms/line.go`). On VMS, a terminal device is the near end of
a line, and the terminal driver does not depend on what is at the far end.
In govax, a terminal (`corevms.Terminal`, in `termobj.go`) talks to a
`Line`. A line supplies the following:

- the keys that are typed, and a place to write output
- the window size and the terminal type at the far end, when the far end
  reports them
- a hang-up, which ends the reads of the terminal
- a wake-up, which the line calls on its own goroutine when keys arrive

The wake-up lets a machine that is idle until someone types look again at
once. It also clears the idle flag of the System (`System.Idle`) at once.
Otherwise, a terminal script that asks whether the session is waiting for
input could be told yes because of the wait that the keys have just ended.
The terminal that govax was started at is one kind of line (`hostKeyLine`,
in cmd/govax). When the input of govax is a pipe or a file, or when a
one-shot command sends its output somewhere other than the terminal, the
line is a `hostLine` instead. The scripted `VirtualLine` that tests use is a
third kind. A line that also pushes each key as it is typed (`KeyLine`)
makes its terminal *driven*: govax then edits and echoes the keys itself, as
the VMS terminal driver does (section 8.5). A `hostKeyLine` is such a line.
The other lines deliver lines that the host has already edited.

**Reads in turn** (`corevms/terminal.go`). Each terminal has a device name,
an input buffer, and a queue of reads. The System keeps a table of terminals
by device name, and the console is `TTA0`. Each process points at its
terminal, and a subprocess shares the terminal of its owner. Every read of a
terminal goes through the buffer of that terminal, whether it is a terminal
`$QIO`, an RMS `$GET`, or LIB$GET_INPUT. As a result, nothing that one read
takes ahead is lost to the next.

A read continues only when a whole line is there. Until then, the process
waits in LEF, and the test of its wait asks whether a line is there. The
front end answers that question without blocking, because the reader in
cmd/govax knows whether keys are waiting (`corevms.TerminalSource`). The
reads of a terminal are served in the order that they were made, as the VMS
terminal driver queues them. The prompt of a read is written when its turn
comes. A read of one terminal never waits behind a read of another.

The bytes that reach the terminal are the same as on VMS. The prompt of a
line read, as RMS writes one, follows a carriage return, or a carriage
return and a line feed when the VMS driver would have the cursor away from
the left margin. The DCL prompt has a NUL after that carriage return, so the
terminal receives `\r\0$ `. When DCL writes its prompt again for a recalled
line, the prompt has three NULs and no carriage return of its own
(`redrawnPrompt` in `ttline/editor.go`). The debugger's prompt has eight
NULs, so the terminal receives `\r`, eight NULs, and `DBG> `. The first
prompt of a debugger session follows a carriage return and a line feed
instead, which leaves a blank row under the opening lines of the session.
The prompt of a `$QIO` read is written as the program supplied it. A line read that ends its row (with Return or Ctrl/Z)
leaves a carriage return owed, and that carriage return starts the next
formatted write. The first line of the output of a command therefore reaches
the terminal as `\r` followed by the text (`promptText` in
`corevms/driven.go`, `cursorState` in `outq.go`). A script that cannot see
when DCL reads, such as one that reaches govax over SSH, can therefore wait
for the bytes of the DCL prompt, as it would on VMS.

A `$QIO` read that must wait does not make the `$QIO` wait. The read joins
the queue, and the program continues. Before each scheduling choice, the
scheduler looks at every terminal that has reads (`serviceTerminals`). When
the line for a queued read arrives, the scheduler completes the read, with
the IOSB, event flag, and AST of any I/O.

**The holder of the terminal** (`corevms/attach.go`). The processes of a job
share the terminal, but one process *has* it. That process is the one whose
DCL reads what is typed, and the one that receives the control keys
(`Environment.Attached`). It is the master process of the job until one of
the following happens:

- A SPAWN that waits passes the terminal to the subprocess. The parent
  hibernates until the terminal comes back.
- An ATTACH (the DCL command, or LIB$ATTACH) passes the terminal to another
  process of the job that is waiting for it.

When the process that has the terminal is deleted, the terminal returns to
the parent. The holder is recorded on the job, not on the terminal, because
a job that has no terminal (a batch job) can still use ATTACH among its
processes. A terminal belongs to the job whose master process was created on
it, and the terminal finds the process that it is attached to through that
job (`Terminal.Attached`).

**Channels.** A `$QIO` on a channel to a terminal device goes to the
Terminal for that device, which the System finds in its table. The `$QIO`
does not go to the terminal of the caller. A terminal device that has no
Terminal, such as a TTA unit that no one has logged in on, has no line:
nobody is at it. The System assigns such an *idle unit* a Terminal of its
own (`idleTerminal`) that nobody can type at and whose output goes nowhere.
So a write to it completes, a read waits for keys that never come, and a
timed read ends with SS$_TIMEOUT, as on VMS. RMS and the DCL OPEN command
can open an idle unit, and a WRITE to it goes nowhere. A terminal that
someone else is at can't be opened (SS$_DEVALLOC).

**Terminal names.** The terminal name of a process is the device name of its
Terminal. JPI$_TERMINAL and SHOW PROCESS report that name, and the
process-permanent files are opened on that device (`_GOVAX$TTA0:` on a node
named GOVAX). The console is TTA0 unless the machine names it otherwise
(`Machine.SetConsoleDevice`). The console of a multiuser system is OPA0. The
logical names TT, SYS$INPUT, SYS$OUTPUT, SYS$ERROR, and SYS$COMMAND follow
the name of the console, and so does the name by which OPCOM knows the
console as an operator terminal (section 7.21).

RMS has no device classes of its own. It asks the process whether a device
is a terminal, and whether that terminal belongs to the process
(`rms.TerminalFinder`). `$OPEN` and `$CREATE` connect a file to the terminal
stream of the process only when the device is the terminal of the process.
`$RENAME` refuses every terminal.

**Interrupt keys.** A program enables a Ctrl/C or Ctrl/Y AST with
IO$_SETMODE and the IO$M_CTRLCAST or IO$M_CTRLYAST modifier. The request
belongs to a channel, and therefore to the terminal that the channel
reaches. A key that is typed at a terminal goes only to the ASTs that are
enabled on channels to that terminal (`System.AttentionAt`).

The keys that are typed at the console reach the engine, which offers them
to the processes while a program runs (`Machine.HandleAttention`). If no
process accepts a key, the run stops. A key that is typed at another
terminal is noted on its Terminal (`Terminal.Interrupt`, which the goroutine
that reads the line calls). The scheduler offers the key at its next look.
If no process accepts it, the key waits on the Terminal for the command
interpreter of the process that the terminal is attached to.

**Lending the CPU.** The DCL of process 1 is Go code that runs while the
machine is stopped. Without help, a subprocess that was spawned with /NOWAIT
would run only during the next RUN of process 1. On VMS, the two processes
take turns. After each DCL command, process 1 therefore *lends* the CPU
(`internal/dclshell/dcllend.go`, `corevms/lend.go`). Process 1 yields in the
scheduler (`LendCPU`), and the console runs the machine until the scheduler
chooses process 1 again. The console stops the machine there, before process
1 runs an instruction, and `ReclaimCPU` returns the CPU to process 1. A
process of the same priority receives about one turn. The WAIT command of
process 1 lends the CPU for its whole time, and process 1 waits in LEF on
the host clock.

At command level 0, the console lends the CPU and waits, until no other
process wants the CPU or until 50 milliseconds of host time have passed. As
a result, a SPAWN/NOWAIT DIRECTORY has finished by the next prompt. Then,
while the prompt waits for a line, the read of the prompt continues to lend
the CPU (`readDriven`, in `dclshell/drivenread.go`), and the other processes
run until the line arrives. When every other process waits, the host waits
for the wake-up of the System, which a key raises, for at most 50
milliseconds at a time (`HostIdle`). The output of the other processes goes
through the govax terminal driver, which holds a write from the first key of
a line until the line ends (section 8.5). A write therefore never lands in
the middle of a line that is being typed.

The following trace, which SET DEBUG PROCESSES produced on govax, shows the
lending. Process 1 spawns `WAIT 00:00:00.20` with /NOWAIT, and then runs its
own `WAIT 00:00:00.50`:

```text
DEBUG(PROCESS): SWITCH 00000301 -> 00000302, PC=80046409
DEBUG(PROCESS): SWITCH 00000302 -> 00000301, PC=FFFFDEAF
DEBUG(PROCESS): SWITCH 00000301 -> 00000302, PC=80046409
DEBUG(PROCESS): SWITCH 00000302 -> 00000301, PC=FFFFDEAF
DEBUG(PROCESS): SWITCH 00000301 -> 00000302, PC=80046409
DEBUG(PROCESS): 00000302's rundown closed 2 process-permanent file(s), error <nil>
DEBUG(PROCESS): 00000302 deleted, status 00000001
DEBUG(PROCESS): SWITCH 00000302 -> 00000301, PC=FFFFDEAF
```

The subprocess always resumes at `80046409`, which is the XFC in its CLI
stub in S0. It runs no VAX code of its own, only DCL, and it waits in the
scheduler for the time of its WAIT. Process 1 resumes at `FFFFDEAF`, the
sentinel. It runs nothing at all while it lends the CPU, and the console
stops the machine as soon as the scheduler chooses process 1. When the WAIT
of the subprocess is over, its CLI logs out, the `$EXIT` in the stub deletes
the process, and the CPU returns to process 1. In the meantime, SHOW SYSTEM
shows process 1, which has base priority 4, at priority 6: its lending wait
ended with a timer boost of 3, less the 1 that it lost when it was chosen.

### 7.13 Ctrl/C and Ctrl/Y

A key that is typed at the host passes through several layers before it
reaches a process. When govax runs at a terminal, the host terminal is the
driven line of the console (section 8.8). One goroutine in cmd/govax reads
the keys for the whole life of govax and pushes them to the govax terminal
driver, so a key is seen even while nothing reads. In single-user govax, the
driver passes a Ctrl/C or Ctrl/Y that is typed at the console to the engine
as soon as it is typed (`consoleKeyRoute`, in `dclshell/drivenread.go`).
When the input of govax is not a driven terminal, `cmd/govax/attention.go`
reads it instead, also on one goroutine. A one-shot command at a terminal
whose output goes elsewhere receives the keys as signals: the host terminal
driver turns Ctrl/C into SIGINT and Ctrl/Y into SIGQUIT, which govax
catches. In each of these cases, the key becomes the *attention* key of the
engine (`Engine.AttentionKey`), and the next `Step` offers it to the machine
before it runs anything (`cpu/attention.go`). The offer goes to the
following, in order:

1. **To the AST of a process.** A program can ask the terminal driver for an
   AST on Ctrl/C or Ctrl/Y (`IO$_SETMODE!IO$M_CTRLCAST` or `CTRLYAST`). The
   request is one-shot. `System.AttentionAt` (`corevms/ctrlast.go`) offers
   the key to the running process first, and then to the other processes in
   PID order. A process accepts the key if it has such a request on a
   channel to the terminal where the key was typed. A Ctrl/C that finds no
   Ctrl/C AST is taken by a Ctrl/Y AST, as on VMS. A process that is waiting
   (for a line, for example) is woken to run the AST.
2. **Nowhere,** when SET NOCONTROL=Y is in effect. The key is dropped. The
   front end drops a Ctrl/Y itself, before the offer is made: a driven
   console ignores the key without an echo (`consoleKeyRoute`), and the
   reader in `attention.go` echoes the key and does nothing else.
3. **To the DCL of a subprocess**, if the terminal is attached to a
   subprocess. If the subprocess is running an image, its DCL interrupts the
   image as the VMS DCL does, with an AST of its own to the `ctrly` routine
   of the CLI stub. The AST is a supervisor-mode AST, which the image can't
   hold back (section 7.7). When the AST is delivered, on the supervisor
   stack of the process, the interpreter acts on the Ctrl/Y in the middle of
   the command that ran the image, with the image paused beneath the AST.
   The command that ends the Ctrl/Y level determines what happens to the
   image:

   - CONTINUE marks the AST as active again (`ResumeCLIAST`) and returns
     from it, and the image continues where the key stopped it. DEBUG does
     the same, with the debugger armed to take control of the image at its
     next instruction (`ActivateResume`).
   - EXIT lets the image exit. DCL replaces the PC, the PSL, and the R0
     that the frame of the AST holds (`ExitFromCLIAST`), and then returns
     from the AST. The AST therefore returns to the last instructions of
     the image driver, in user mode, with SS$_CLIFRCEXT in R0. Those
     instructions call `$EXIT` with the status in R0 (section 10.8).
     `$EXIT` calls the exit handlers of the image and then the termination
     handler of DCL, as for any exit (section 7.10). A command that runs
     another image lets the paused image exit in the same way before the
     new image starts, and so does the ON CONTROL_Y action of a procedure.
     While a debugger session holds the image, EXIT ends the image as STOP
     does, and the session reports the end.
   - STOP ends the image at once. No exit handler of the image is called.

   EXIT leaves `$STATUS` as the previous command left it, with the bit that
   inhibits its message set if the status is a failure (`keptStatus`). STOP
   sets `$STATUS` to SS$_NORMAL. Both results match VMS 7.1.
4. **To the DCL of process 1**, in a command procedure. If the procedure
   has an ON CONTROL_Y action, the image exits first, and the action then
   runs. If there is none, DCL reads the Ctrl/Y level with the image paused.
   CONTINUE lets the image continue. EXIT, or a command that runs an image,
   lets the image exit. STOP runs the image down at once, and no exit
   handler is called. An image that exits in this way continues at the call
   of `$EXIT` in the image driver, in user mode, with SS$_CLIFRCEXT in R0
   and a new PSL (`Machine.ForceImageExit`). Its exit handlers are therefore
   called, as in every other process.
5. **To the DCL of process 1 at its prompt**, for a Ctrl/Y that is typed
   while process 1 runs an image of its own (`interruptsProcessOne`). The
   DCL of process 1 runs on the goroutine of the engine. It therefore reads
   the lines of the Ctrl/Y level inline, from the attention handler, with
   the image paused where the key stopped it (`interruptProcessOne`). The
   commands that DCL performs itself run, and the level prompts again.
   CONTINUE returns, and the run continues. DEBUG, EXIT, STOP, or a command
   that runs an image stops the run instead, and DCL notes what to do when
   the line that ran the image is finished (`FinishInterrupt`). DEBUG starts
   the debugger on the paused image. If the Ctrl/Y came during a GO or STEP
   of the debugger, the DBG> prompt simply returns. EXIT, and a command that
   runs an image, let the image exit as item 4 describes, and its exit
   handlers are called with SS$_CLIFRCEXT, as on VMS 7.1. STOP runs the
   image down, and no exit handler is called. An image that is under the
   debugger is run down by any of these commands with no exit handler
   called, and its debugger session ends. EXIT and a command that runs an
   image leave `$STATUS` as the Ctrl/Y level left it, with the bit that
   inhibits its message set if the status is a failure (`keptStatus`). STOP
   sets `$STATUS` to SS$_NORMAL.
6. **Otherwise the machine stops** (`cpu.ErrAttention`), and the DCL of
   process 1 prompts again. If the CPU was in another process, it stays
   there until the next run, or the EXIT command of the debugger, returns it
   to process 1. A Ctrl/Y never ends govax. Only LOGOUT does, or EXIT while
   `vax.console.exit` is true (the default). If govax is stuck in its own
   code, so that the first Ctrl/Y is never taken, a second Ctrl/Y ends govax
   at once.

At the `$ ` prompt of process 1, Ctrl/C and Ctrl/Y both cancel the line, as
they do at the VMS prompt.

**A key typed before the command starts.** A key can be typed after the
Return of a command line and before the command has started its image. The
terminal echoes Interrupt for that key, so the key belongs to that command,
and the image must not run as if nothing had been typed. Two rules would
otherwise lose the key. First, a run that begins forgets a pending Ctrl/C
(`Engine.BeginRun`), so that a Ctrl/C typed while nothing ran does not stop
the next command. Second, DCL forgets a key that was typed at its prompt
when it reads the line, because the driver has already started the line
again.

The driver records whether a read was armed when the key was typed
(`Terminal.KeyAtRead`). At the console of single-user govax, the route
gives a key typed with no read armed to the engine as a *held* key
(`Engine.HoldAttentionKey`). `BeginRun` keeps a held key, and the first
`Step` of the run stops for it. A held key that is still pending when DCL
begins its next prompt is forgotten there, before the read is armed
(`beginPrompt`, `dclshell/drivenread.go`). A key that is typed after that
and before the line of the prompt ends goes no further than the driver.
The route identifies such a key by the count of lines that the driver has
delivered (`Terminal.LinesRead`), which the driver changes under the same
lock that it handles a key under. The route and `beginPrompt` also share a
lock of their own, because the key is typed on the goroutine of the line
and DCL reads on another. A line and a Ctrl/Y that arrive together, as from
a script, are therefore always in the right order, and the Ctrl/Y stops the
image of that line. The reader of a console that
is not a driven terminal (`cmd/govax/attention.go`) holds each Ctrl/C in the
same way, and forgets a pending key before each command. If the command was typed at
the Ctrl/Y level and must wait for the paused image to end, DCL takes the
held key from the engine (`Engine.TakeHeldAttention`) and holds it again
when the command starts, so the rundown of the old image neither sees the
key nor forgets it. The DCL of a session or a subprocess notes such a key
as typed ahead (`noteInterrupt`, in `dclshell/dclcontroly.go`), when the
driver had no read armed and the line was typed but not yet read
(`Environment.TerminalLineTyped`). Reading the line keeps the note. A
command that DCL performs itself, such as WAIT, then ends at once, and an
image receives the Ctrl/Y AST as it starts.

This section describes a key that is typed at the console. A key that is
typed at the terminal of a session follows a path of its own, through the
driver of that terminal to the DCL of the session (section 7.17).

### 7.14 Privileges

The privileges of a process are four 64-bit masks in its `Process` record.
Each mask has one bit for each privilege, numbered as in `$PRVDEF`:

- `AuthorizedPrivileges` (AUTHPRIV): the privileges that the process may
  turn on
- `ProcessPrivileges` (PROCPRIV): the privileges that the process has
  between images
- `ImagePrivileges` (IMAGPRIV): the privileges that the running image was
  installed with
- `CurrentPrivileges` (CURPRIV): the privileges that the process has now

Only the current mask decides anything. Process 1 starts with every bit set
in all of the masks except the image mask. A created process receives the
current mask of its creator, or the mask that `$CREPRC` names. That mask is
limited to the privileges of the creator unless the creator holds SETPRV
(section 7.10).

**The gate.** Every operation that VMS guards with a privilege is a
`PrivilegeRule` in `corevms/privrules.go`, a package variable that `newRule`
creates. A rule holds the following:

- the name of the operation ("`$CREMBX` permanent", "a process in another
  group")
- the privileges that the operation needs, and whether it needs all of them
  or any one
- the caller modes that the rule exempts
- the status that a refusal returns
- the source of the rule (the page of the System Services manual, or a probe
  case that was run on VMS 7.1)

A service does not look at the mask. It names a rule and asks the gate:

```go
if st := env.requirePrivilege(ruleDelmbx); st != 0 {
    return st, nil
}
```

Three functions ask the gate:

- `requirePrivilege` judges by the current mode of the caller, which it
  reads from the PSL of the CPU.
- `requirePrivilegeAt` judges by a mode that its caller passes. A service
  whose mode argument decides uses it, and so do the DCL commands, which ask
  from supervisor mode (`dclMode`).
- `holdsPrivilege` answers true or false, for the services that do not fail
  when a privilege is missing. `$SETPRI` and `$CREPRC` lower a priority to
  the base priority of the caller, `$CREPRC` reduces a mask, and a logical
  name that is requested at an inner mode is created at the mode of the
  caller.

All three call `privilegeGranted`, which is a few lines long: the caller is
exempt by its mode, or it holds the bits of the rule, or it is refused. Each
decision is one line of the `SET DEBUG PRIVILEGES` trace
(`tracePrivileges`).

Because there is a single gate, its coverage can be tested. Three tests do
so:

- `TestNoUncheckedPrivileges` reads every Go file under `internal` and
  `cmd`. It fails if a function mentions `CurrentPrivileges`, unless the
  function is in a short list of mask managers (among them `$SETPRV`, image
  rundown, the copy in `$CREPRC`, JPI$_CURPRIV, and the credentials of the
  protection rule).
- `TestEveryServiceHasPrivilegeRules` compares `serviceRules`, a map from
  every registered service to the rules that it can ask about, with the
  service table in both directions. A new service must therefore decide
  which rules it asks.
- `TestEveryPrivilegeRuleUsed` fails if no code names a rule.

The DCL commands that act in Go, with no service of their own, ask through
`CommandPrivilege` with a name from `commandRules`. MOUNT, DISMOUNT,
INITIALIZE, INSTALL, REPLY, and SET AUDIT are examples. STOP and SET
PROCESS, when they act on another process, ask through `MayAffect`, which
applies the same test as `$DELPRC`.

**Protection first.** Where VMS lets either the protection of an object or a
privilege grant an operation, govax asks the protection first. It asks
through the rule of `internal/security` (section 9.13), with the credentials
of the process. The credentials carry the privileges of the process, so
BYPASS, SYSPRV, GRPPRV, and READALL count there. A logical name table has an
owner and a protection (`lnm.Table`). The system table is owned by `[1,4]`
and has the protection `(S:RWC,O:RWC,G:R,W:R)`, as on VMS 7.1. A process in
a system group therefore writes the system table with no privilege. Only
when the protection refuses does govax ask for SYSNAM, or for GRPNAM for the
group table (`lnmTableAccess`, `corevms/logicals.go`). Mailboxes, global
sections, and common event flag clusters work the same way, through their
own protections (section 7.9).

**Another process.** `mayAffect` is the VMS rule for every service that
reaches another process (`$WAKE`, `$SUSPND`, `$SETPRI`, `$GETJPI`,
`$FORCEX`, `$DELPRC`, and the others). A process may freely affect a process
that has the same UIC. It needs GROUP or WORLD for a process in its group,
and WORLD for any other process. The system UIC of process 1 grants it
nothing over the processes of other groups, and VMS 7.1 granted SYSTEM
nothing either.

**Installed images.** The System keeps a known file list
(`corevms/knownfiles.go`, `KnownFileList`). The list has an entry for each
installed image, under the physical name of the image without the version
(`KnownFileKey`). The entry holds the version that was installed, the
privileges of the image, and the other attributes that INSTALL sets. The
last step of the image activator, in both loaders, is
`Environment.StartImage`. It sets JPI$_IMAGNAME. For an image that is on the
list at its installed version, it also sets IMAGPRIV to the privileges of
the entry and CURPRIV to PROCPRIV | IMAGPRIV. At image rundown,
`resetImagePrivileges` copies PROCPRIV back to CURPRIV and clears IMAGPRIV,
which also removes any privilege that the image enabled temporarily with
`$SETPRV`. For an installed image, JPI$_IMAGNAME is the file of the entry,
with no version, as VMS reports the name of an installed image.

An image that is installed with privileges is trusted, so the activator does
not let an ordinary user change what the image runs. Before the activator
loads a shareable image for such an image (`ImageProcess.findShareable`,
which asks `privilegedMain`), it applies 3 restrictions:

- It looks for the file through a view of the logical names that sees only
  executive-mode and kernel-mode names (`lnm.Database.InnerModes`,
  `rms.Session.InnerModes`).
- It never looks on the host (`ImageLocator.VolumesOnly`).
- It refuses a file that is not itself on the known file list
  (`Environment.KnownImage`). The refusal is `machine.PrivInstallError`,
  which DCL displays as ACTIMAGE, IMGNAME, and SS$_PRIVINSTALL.

The images that govax emulates or has built in count as known. INSTALL
itself refuses privileges for an image that was linked with traceback, whose
first transfer address is SYS$IMGSTA (IMGTRACED).

**The host.** One rule exists only in govax: `ruleHostFile`, "host file:
open, create, or run", which needs SYSPRV. The rule is asked only while
`vax.sysprv.host` is on (`System.HostRequiresSYSPRV`, in
`corevms/hostaccess.go`). The setting is off by default, and a multiuser
system always turns it on (section 7.18). An access by a program asks the
rule from the mode of the program, through `HostAllowed`. The DCL commands
ask it from supervisor mode, through `HostCommandAllowed` (the `HOST_FILE`
entry of `commandRules`). RMS asks through its session (section 9.12). The
privileges are the current privileges at the moment of the access, so SET
PROCESS/PRIVILEGES and the IMAGPRIV of an installed image take effect at
once.

Before either function asks the rule, it refuses a process of a remote job
when the system is locked (`System.HostLocked`), regardless of the
privileges of the process. The system is locked unless `vax.multiuser.host`
is true. Section 9.12 describes the lock.

### 7.15 Accounts and logging in

An account is a `uaf.Record` (`internal/uaf`, a leaf package). The record
holds the following:

- a username, an owner, an account name, and a UIC
- a device and directory, and LGICMD
- flags, the authorized and default privilege masks, and a priority
- every AUTHORIZE quota
- a password hash, and the rules of the password (lifetime, minimum,
  pre-expiry, history)
- the expiration of the account, the last logins, and the count of failed
  logins

The records and the rights identifiers are a `uaf.File`. Each identifier is
a `uaf.Identifier` with its holders, by UIC, as the VMS rights database
keeps them. The file is kept on the host as JSON: `sysuaf.json` in the root
of the profile (section 11.1), or the file that `vax.authorization.file`
names. `uaf.Load` reads the whole file, and refuses a field that it does not
know, naming the line. `uaf.Update` changes the file under a host lock. It
writes a temporary file and renames it, so two sessions that share the file
do not lose the changes of each other. A password is stored as an Argon2id
hash in its PHC string (`uaf.HashPassword`, `CheckPassword`). The hash is of
the password in capitals, because VMS passwords ignore case.

**The life of a password** (`uaf/expiry.go`, `newpassword.go`). A password
expires when its lifetime (`PasswordLifetime`, a VMS delta time) has passed
since `PasswordChanged`. A pre-expired password expires at once. The
AUTHORIZE `/PASSWORD` qualifier marks a password as pre-expired unless
`/NOPWDEXPIRED` accompanies it. A pre-expired password that has no lifetime
never expires, as VMS 7.1 showed. The account itself stops at `Expiration`.
A new password that the user chooses must pass two checks, which SET
PASSWORD and the change that a login forces share:

- `CheckPasswordForm` checks the length (at least the minimum of the
  account, and at most 32) and the characters.
- `CheckPasswordReuse` refuses the password that is in use and, unless the
  account has the DISPWDHIS flag, any password in the history. Unless the
  account has the DISPWDDIC flag, it also refuses a password that is made
  from the username or that is in the password dictionary (`dictionary.go`).

VMS keeps the history list in a file of its own. govax keeps it in the
record, and no program can tell the difference, because no service reads
either. Every entry of one account is a hash with the same salt. One
Argon2id hash of a proposed password therefore checks the whole list, where
a separate salt for each entry would cost one hash per entry.
`ChangePassword` installs a password that the user chose. It adds an entry
for the new password, dates the entry of the password that it replaces,
limits the list by `SYS$PASSWORD_HISTORY_LIMIT` and `_LIFETIME`
(`Environment.PasswordHistoryLimits`, 60 entries and 365 days by default),
and clears the pre-expiry and the PWD_EXPIRED flag. A password that
AUTHORIZE assigns has no entry, because VMS 7.1 let the user choose such a
password again.

The System holds the file (`corevms/authorization.go`). It reads the file
again only when the size or the modification time of the file changes. When
there is no file, as in the tests, the System keeps the accounts in memory.
`$CHECK_ACCESS`, the items of `$CHKPRO`, `F$IDENTIFIER`, and the logins read
the file there.

**A login** is two steps. `System.BeginLogin` does the check and the
bookkeeping of LOGINOUT:

- It obtains the record. `LoginRecord` refuses an account that is missing,
  that has DISUSER, that has a CLI other than DCL, that has expired, or that
  is flagged PWD_EXPIRED. The refusal is a `%LOGIN-F-...` message. For the
  last two cases, it carries the line that VMS shows to a terminal user.
- It collects the identifiers that the UIC of the account holds.
- It writes the time back to the record as the last interactive or
  non-interactive login. An interactive login also clears the count of
  failed logins in the record.
- It returns a `Login` that holds the record as it was before.

A login at the console uses `BeginConsoleLogin`, which lets the SYSTEM
account log in even when it has DISUSER.

Then `Environment.LogIn` assigns the identity of the account to the process.
It sets the following:

- the username and the process name, the account, and the UIC (and the owner
  of the logical name tables, `SetUIC`)
- the authorized privileges, and the default privileges as the process
  privileges and the current privileges
- the priority
- the quotas that a govax process has (`LoginQuotas`, with the
  `vax.sysgen.pql_*` keys applied over them)
- the rights: INTERACTIVE and LOCAL (or INTERACTIVE and REMOTE for a login
  over the network, section 7.17), or BATCH, followed by the identifiers
  that the account holds
- LOGINTIM.

The machine keeps the `Login`, so the process 1 that an INITIALIZE/MEMORY
creates is the same account. Process 1 logs in once, after STARTUP.COM, as
SYSTEM or as the account that `--user` names. In single-user govax, the
`GOVAX_DEFAULT_USER` environment variable and the `vax.default.user` setting
also name the account, in that order, when `--user` is absent. `cmd/govax`
checks the account before anything else runs. It asks for no password:
whoever starts govax at the host may be any account, and a password guards
only remote logins.

**An expired password at login** (`dclshell/loginpassword.go`) is handled
after the welcome and the lines about the last logins, and before the login
procedures, as VMS LOGINOUT handles it. The cases are as follows:

- Within 5 days of the expiry, the login displays a warning.
- When the password has expired, the user chooses a new one. The login does
  not ask for the old password. It asks again after each refusal, and a
  Ctrl/Y abandons the login.
- With the DISFORCE_PWD_CHANGE flag, the login displays a last warning and
  sets PWD_EXPIRED instead.
- With the LOCKPWD flag, the login ends.

An abandoned login is undone (`Environment.UndoLogin`), so its time does not
remain as the last login. In a session, DCL reads the passwords with a read
that a Ctrl/Y ends (`readLoginSecret`), unlike its other reads, which a
Ctrl/Y starts again. A batch job is not asked for a password, so only the
refusals of `LoginRecord` affect it.

The DCL part of a login is in `dclshell`. `SetLoginDirectory` defines
`SYS$LOGIN`, `SYS$LOGIN_DEVICE`, and `SYS$SCRATCH` in the job table at
executive mode, with the text of the record untranslated. It also sets the
default directory to the home directory, with an executive-mode `SYS$DISK`.
In a session, `RunLoginProcedures` then runs the login procedures as VMS 7.1
nests them. It opens the procedure of the account (LGICMD, or
`SYS$LOGIN:LOGIN.COM`) and runs it at level 1. Before the first line of that
procedure, through the `before` hook of the level, it runs `SYS$SYLOGIN:`
above it at level 2. A procedure of the account that cannot be opened is
skipped silently, and SYLOGIN then runs at level 1. A subprocess uses the
account of its owner (section 7.10), as on VMS.

**AUTHORIZE** is `internal/authorize`. It has a grammar of its own
(`authorize.dcl`, parsed separately from the console grammar), commands that
change the File through `UpdateAuthorization`, and the SHOW and LIST
reports, which are laid out as on VMS 7.1. The file has the profile of
SYSUAF.DAT: owner `[1,4]` and protection `(S:RWE,O:RWE,G,W)`. The rule of
`internal/security` checks that profile against the credentials of the
process, so only a system UIC or a process with SYSPRV may use the file. DCL
runs AUTHORIZE for the verb `AUTHORIZE`, and for `MCR` or `RUN` of
`SYS$SYSTEM:AUTHORIZE`, which name no image: `builtinUtility` claims them.

### 7.16 Batch queues and jobs

On VMS, two processes run the batch system. The queue manager keeps the
queue database and decides what runs, and the job controller creates the
processes that run it. govax has neither process. Both are Go code in the
session, and they work on a database that is kept on the host. What a user
or a program sees is the same as on VMS: the commands, `$SNDJBC` and
`$GETQUI`, and the batch job itself.

**The database** is `internal/jobqueue`, a leaf package. A `Database` holds
the following:

- the `Queue`s and the `Job`s
- the `Form`s (DEFAULT, number 0, is always among them)
- the names that `DEFINE/CHARACTERISTIC` assigns to characteristic numbers.
  A queue keeps its characteristics as numbers, which the
  `QUI$_CHARACTERISTICS` item of `$GETQUI` returns as a 128-bit mask.

A queue is a batch queue, a printer queue on its printer, or a generic
printer queue. A print job keeps its form and its print options, and each of
its files keeps its own options (copies, pages, header, flag pages). The
database is saved as JSON, in the file that `vax.queue.file` names or in
`qman.json` in the root of the profile. The version of the format is 2. A
version 1 file, which had only batch queues, is read as version 2. The
database is changed only through `Update`, which acquires a host lock, reads
the file, applies a change, and writes the file back. Two sessions that use
one file therefore never lose the work of each other.

The rules of the database are two tables, `queueRules` and `jobRules`. Each
table has a row for each operation (start, pause, stop, and delete for a
queue; hold, release, alter, delete, abort, and requeue for a job) and a
column for each state. Each cell holds either what the operation does or the
`JBC$_` condition that refuses it. The other rules are these functions:

- `NextJob` chooses the job that a queue runs next. The queue must be
  started and below its job limit. Among the jobs that the queue suits, the
  job with the highest `/PRIORITY` runs first, then on a printer queue the
  smallest job, then the job that was submitted first. A job on a printer
  queue waits until the stock of its form is mounted, the queue has the
  characteristics that the job asks for, the printer prints lowercase if the
  job is `/LOWERCASE`, and the size of the job is within `/BLOCK_LIMIT`.
  `PendingReasons` reports why a job waits.
- `ReleaseDue` and `NextTime` keep the clock of `/AFTER`.
- `Finish` ends a job, which is retained as `/RETAIN` specifies, or removed.
- `Recover` and `EndRuns` handle the jobs that another session left running.

The package checks no access. `corevms` does that.

**The queue manager** is `corevms.QueueManager` (`queues.go`). It belongs to
the session, and the machine keeps it across the Systems that
INITIALIZE/MEMORY creates. It runs in a session only while that session
holds the manager lock of the database (`managerHere`, `startHere`). When a
session acquires the lock, it recovers what the last holder left
(`recoverQueues`). The queues come back as that holder left them, or, when
`vax.queue.autostart` is false, all stopped, as VMS queues come back after a
reboot. Executing jobs are requeued if they were submitted with `/RESTART`,
and otherwise they are ended with `QUERESET`. `queueops.go` and `jobops.go`
hold the operations. Before an operation changes the database, it checks
privileges through the privilege gate (section 7.14) and access through
`CheckQueue` and `CheckJob` of `internal/security`, in the order that VMS
checks them. `$SNDJBC` (`sndjbc.go`) and the DCL queue commands both call
these operations. `$GETQUI` (`getqui.go`) and `F$GETQUI` (`getquitext.go`)
read the database as the VMS items lay it out.

**The job controller** is `batch.go`. After every change to the database,
`settleJobs` starts the jobs that can start. A job starts as it does on VMS:

1. `BeginLogin` checks the account as a non-interactive login (section
   7.15).
2. The code of `$CREPRC` (section 7.10), called as the job controller
   (`CreateRequest.jobController`, which may grant anything), creates a
   detached process. The process is named `BATCH_n`, where n is the entry
   number of the job. It has the batch flag and the UIC of the account, and
   its `SYS$INPUT` is NL:. Its `SYS$OUTPUT` and `SYS$ERROR` are the log
   file. The new process creates the log file as its user, so the file
   protection of the user decides whether it can.
3. `LogIn` assigns the identity of the account to the process, with the
   BATCH identifier instead of INTERACTIVE and LOCAL, the base priority of
   the queue, and the CPU limit of the job or of the queue. `checkCPULimit`
   ends a process that reaches the limit, with `EXCPUTIM`.
4. The CLI of the process is DCL in batch mode (`runBatch`, in
   `dclshell/dclbatch.go`). It runs the login procedures, and then each file
   of the job at command level 0 (`Shell.batchBase`) with the parameters P1
   to P8. At the end, it writes the full LOGOUT report.

Regardless of how the process ends, its deletion calls `completeBatchJob`.
The call comes after the process has left the process table, so that the
next run of a requeued job can use its name. `completeBatchJob` does the
following:

- It finishes the job in the database with the status of the process.
- It prints the log of the job (`printLog`), unless the job has
  `/NOPRINTER`. The log goes to the queue that `/PRINTER` names, or else to
  SYS$PRINT, if that queue exists and is a queue that prints.
- It carries out `/NOKEEP` (for a log that was not printed), `/DELETE`, and
  `/NOTIFY`. `/NOTIFY` writes to every session that is logged in as the user
  of the job, or to the console in single-user govax.
- It informs the processes that wait in SYNCHRONIZE (`dclshell/dclsync.go`).
- It settles the jobs again.

An `/AFTER` time is a timer like any other. The `nextTimer` function of the
idle loop counts it. `pollQueueTimer`, which each scheduling call and
`HostIdle` (section 7.12) call, releases the jobs that are due. A job
therefore comes due at the prompt or during a WAIT.

**The end of a session** cannot leave the process of a job running, because
the process ends with the session. `EndSessionJobs` ends the jobs of this
session as a reboot ends the jobs of VMS: a job that was submitted with
`/RESTART` is requeued to restart, and any other job is ended with
`QUERESET`. `EndSessionJobs` then releases the manager lock. At a terminal,
`cmd/govax` asks first. After STARTUP.COM, the `ResumeQueueManager` call of
the next session starts the manager again if the database indicates that the
manager was started. A restarted job begins with the file that it was in,
with `$RESTART` true and with `BATCH$RESTART` set to its last
`SET RESTART_VALUE`.

**Printing** has no process either. On VMS, the job of a printer queue goes
to a *print symbiont*, a process that reads each file through RMS, lays it
out on the form of the job, and writes it to the printer. The printer driver
folds case, expands tabs, and truncates lines to the width of the paper. The
govax symbiont is the package `internal/symbiont`, which knows nothing of
RMS or the machine. It receives a job: the files of the job as readers of
records, and the facts that the flag, burst, and trailer pages print. It
returns the bytes that the VMS symbiont and driver sent to the device, and
then those bytes as host text.

A flag or trailer page is built in three parts (`symbiont/pages.go`). The
fixed parts are the borders, the paragraphs about the file and the job, and
the block letters that the page always has. The page is as long as the
fewest pages of the form that hold them. The optional parts, more block
letters and the Qualifiers lines of a trailer page, are added in order
while lines are free, and blank lines fill what is left. One routine,
`wrapWords`, fills every paragraph. It breaks the text at blanks, with each
line shorter than the form is wide. If that takes more lines than the text
needs at the full width, it cuts the text at the width instead, even in
the middle of a word.

When a print job starts, the form of the job becomes the mounted form of
its queue (`jobqueue`'s `mountJobForm`). A queue starts only a job whose
form has the stock of the mounted form, so the paper is the same.

When `settleJobs` starts a print job, `startPrintJob`
(`corevms/printjobs.go`) reads the files of the job as the owner of the job
and has the symbiont lay them out. It hands the pages of each file, as one
host file for each copy, to the host side of the printer,
`internal/hostprint`. The host file is written in the queue directory of the
printer, and the command of the printer (`vax.printer.lpaN.command`) runs in
the background, so the session continues while the host prints.
`pollPrintJobs`, which `pollQueueTimer` calls, detects that a command has
ended, and prints the next file or ends the job. A nonzero exit status keeps
the host file and ends the job with `GOVAX-E-PRINTFAIL`, and an OPCOM
message informs the operators.

A *generic queue* holds jobs until `RouteGeneric`, which `settleJobs` calls
before it starts any job, moves each job to a started printer queue that is
free to run it and suits it. The symbiont of a started queue holds its
printer allocated (`holdPrinters`), so a program needs SHARE to write to the
printer itself. Such a write goes through the same driver layer and is
printed when the program closes the device (`printdirect.go`).

### 7.17 Interactive logins

On VMS, a user who presses Return at an idle terminal receives a process.
The terminal driver asks the job controller for one. The job controller
creates a detached process on the terminal, running LOGINOUT.EXE, with the
flag `PRC$M_INTER`. LOGINOUT asks for the username and password, logs the
process in, names it, and starts DCL, which reads commands from the terminal
until the user logs out (section 23.2 of the book). govax follows the same
steps. Its job controller is Go code in process 1, as for batch jobs
(section 7.16), and a front end that has a line and a checked login calls it
(`corevms/interactive.go`).

**Terminal units.** A multiuser System has a set of terminal units, TTA0 to
TTA7, then TTB0, 8 to a controller, as a DZ11 has 8 lines. There are as many
units as `vax.multiuser.maxusers` specifies (`SetTerminalUnits`): 8 by
default, and at most 176, which fill the controllers TTA to TTV. A system
with a web listener has as many units again on a controller of their own,
TTW0, TTW1, and so on (`SetWebUnits`, section 7.20). The interactive limit,
`F$GETSYI("IJOBLIM")`, is separate from the units. It counts every
interactive job, including the login at the console, as VMS counts it, so it
is one more than `vax.multiuser.maxusers` until SET LOGINS/INTERACTIVE sets
it. Each unit has a device record from the start, so SHOW DEVICE lists every
unit, as VMS lists every line of its controllers. An idle unit has the
record that VMS 7.1 showed for an idle line: online, no owner, and device
type 0. The console of a multiuser system is `OPA0`, which is not one of the
units. Single-user govax has no units.

**A login** (`System.StartInteractive`) runs these steps:

1. It checks the limits. When the interactive limit is reached, the login is
   refused with `LOGIN-F-EXQUOTA`, or with `LOGIN-F-LOGDISABL` when the
   limit is 0, unless the account has OPER among its authorized privileges.
   When the MAXJOBS or MAXACCTJOBS limit of the account is reached, the
   login is refused with `USEREXC` or `ACNTEXC`.
2. It takes the lowest free unit (for a browser's line, the lowest free TTW
   unit), creates a `Terminal` on the line, and assigns the device record
   the characteristics of a driven terminal, or the permanent
   characteristics of the unit if they have been changed. If no unit is
   free, the login is refused with `LOGIN-F-EXQUOTA`.
3. It creates the process as the job controller (`startLogin`, shared with
   batch jobs). The process is detached and on the terminal. Its
   `SYS$INPUT`, `SYS$OUTPUT`, and `SYS$ERROR` are the terminal, its UIC is
   the UIC of the account, and its flag is `PRC$M_INTER`.
4. It logs the process in (section 7.15) and names it with the username. If
   a process in the same UIC group already has that name, it uses the
   terminal name instead (`_TTA1:`), as step 10 of the description in the
   book does. The device record of the unit then names the process and its
   UIC as the owner, and the security profile of the terminal has the user
   as its owner until the session ends (`loginProfile`, section 8.1).
5. It starts DCL as the CLI that LOGINOUT would run. DCL writes the welcome
   (the value of the logical name `SYS$WELCOME`, or a line that govax
   supplies) and the last-login lines, sets the home directory, runs the
   login procedures, and reads commands from the terminal
   (`dclshell/dclsession.go`).

**The class of a login.** A job records what kind of login created it
(`Job.Class`): local, remote, batch, or none, for a detached process. The
class decides what `$GETJPI` reports for every process of the job, a
subprocess included:

| Class | Rights | JPI$_JOBTYPE | JPI$_MODE |
|---|---|---|---|
| Local (the console) | INTERACTIVE, LOCAL | LOCAL (3) | INTERACTIVE |
| Remote (a network line) | INTERACTIVE, REMOTE | REMOTE (5) | INTERACTIVE |
| Batch | BATCH | BATCH (2) | BATCH |
| None (a detached process) | none | DETACHED (0) | OTHER |

The master process of an interactive job has CREPRC_FLAGS `%X400`
(`PRC$M_INTER`). A spawned subprocess has `%X1000` (`PRC$M_CLISPEC`). SHOW
USERS counts processes by these kinds, and never counts detached ones.

**Interrupt keys at a terminal.** Ctrl/Y and Ctrl/C typed at a unit go to
the ASTs enabled on channels to that unit, and otherwise to the DCL of the
process that the terminal is attached to, which interrupts its command as
the DCL of process 1 does (section 7.13). A key typed after the Return of a
command line, before DCL has read the line, interrupts that command
(section 7.13). After SET CONTROL=T, Ctrl/T
displays a status line for the process that the terminal is attached to
(section 7.21).

**Logout.** Whichever way the master process of a session ends (LOGOUT, a
STOP, or a hang-up), its deletion calls `completeInteractive` after the
process has left the process table. The Terminal leaves the System's table,
the unit has the idle record again, and the line hangs up once its output
queue has drained, so the LOGOUT report reaches the user first. The unit is
free for the next login at once.

**Hang-up** (`corevms/hangup.go`). When a line hangs up, the System notices
at its next look at the terminals (`serviceHangUps`), before it serves their
reads. Every Ctrl/Y AST enabled on a channel to the terminal is queued with
SS$_HANGUP as its parameter. Every queued read completes with SS$_HANGUP.
The master process of the job that owns the terminal is deleted with
SS$_HANGUP as its final status. Its subprocesses are deleted first,
including a suspended one. A read or write after the hang-up also returns
SS$_HANGUP.

**The test harness** (`internal/multitest`) logs users in on driven virtual
lines and types at each line from a script. A line is typed when its
terminal has a read armed and every process waits, so a run is the same each
time on the instruction-count clock.

### 7.18 A multiuser system

A multiuser govax is single-user govax with 4 pieces added, each
described in its own section. The following list follows one user's session
through them:

- **A line** (sections 7.19 and 7.20). The SSH listener accepts a
  connection, checks the password against the authorization file and the
  break-in rules, and assigns the connection one of the system's terminal
  units, TTA0 and up. The web listener assigns a browser's WebSocket a unit,
  TTW0 and up, and asks for the password in the VMS login dialog. The
  console terminal, OPA0, is a line of the same kind, read from the host's
  keyboard (section 8.8).
- **A driver** (sections 7.12 and 8.5). The terminal driver of each unit
  edits and echoes what is typed, queues output, and handles Ctrl/C, Ctrl/Y,
  Ctrl/T, and Ctrl/O as VMS does. The single-user console uses the same
  driver, so a line is edited the same way in either mode.
- **A login** (section 7.17). The job controller creates an interactive
  process at the unit and runs the steps of LOGINOUT in it: the checks of
  the account, the expiration of the password (section 7.15), the welcome,
  the login procedures, and DCL at the terminal (section 7.11).
- **The system around them** (this section). Process 1 gives up the console
  and becomes the job controller. A loop steps the machine for every
  process. The console is a terminal that users log in at in turn. Only the
  operator can shut the system down. Messages pass between the operator and
  users as broadcasts and through OPCOM (section 7.21). A user's debugger
  stops only that user's program (section 7.22). A user's plain MOUNT makes
  a volume private to their job (section 9.2).

From then on, the process of a session behaves as any process does. The
scheduler (section 7.5) shares the CPU among the images and the DCL of every
session, and the privileges and protection that sections 7.14 and 9.13
describe keep the files of different users apart.

`govax --multiuser` runs govax as a system rather than as a console
(`cmd/govax/multiuser.go`). A profile whose `vax.multiuser.default` is true
runs one without the option. The system boots as single-user govax does:
process 1 runs STARTUP.COM, and the queue manager starts. Then the following
things change.

**Process 1 becomes the job controller** (`Console.BecomeJobController`, and
`BecomeJobController` in corevms). It takes the name `JOB_CONTROL` and gives
up the console terminal: the Terminal leaves the System's table, and the
`JPI$_TERMINAL` of process 1 is empty. Its job is marked as the job of the
controller, so `$GETJPI` reports it as a detached process (`JPI$_MODE`
OTHER) and SHOW USERS doesn't count it. On VMS, JOB_CONTROL is a detached
process that hibernates until a terminal or a queue needs it (section 23.1
of the book). The govax job controller is Go code that the front ends call,
so process 1 only hibernates, for as long as the system runs: `System.Park`
puts it in HIB with a wait that only `ReclaimCPU` ends. The retries of the
idle path skip it.

**The main goroutine runs the system loop** (`Interpreter.RunSystem`,
`dclshell/runsystem.go`). In single-user govax, the DCL of process 1 drives
the machine: it runs commands and lends the CPU to the other processes
between them (section 7.12). A multiuser system has no such driver, because
a session that waits at a prompt or an INQUIRE must not stop the others. The
loop repeats these steps:

1. It looks at what happened outside the machine: keys, hang-ups, and host
   programs (`PollEvents`, `pollHostJobs`).
2. It asks its caller whether to stop. The caller answers yes for a shutdown
   request or, in the test harness, at the end of the scripts.
3. It steps the engine 10,000 instructions, in whichever process the
   scheduler chooses.
4. When no process is computable, the idle path of the scheduler calls the
   loop's hook (`System.IdleHook`), which asks the caller again, and then
   waits for the wake-up or the next timer (section 7.6).

The loop needs no new way to hand the CPU over. The DCL of each session runs
on a goroutine of its own and is entered from the engine through the shim of
its CLI (section 7.11). Whatever steps the engine therefore runs the DCL of
every session too, one thing at a time. A failure inside the loop (a HALT in
kernel mode, or a machine check) is reported in the same way as the stop of
a run, and govax exits with status 1.

**The console is a terminal like the others** (`System.ConsoleReturns`,
`corevms/consoleline.go`, and `internal/consoledialog`). The host terminal
becomes a driven line (`cmd/govax/hostkeyline.go`). It is raw for as long as
the system runs, with the host's output processing off. Its keys go to the
govax terminal driver (section 8.5), which edits and echoes for the session
that is logged in there, or, while no one is logged in, to the login dialog
of the console. A VMS console is a terminal that users log in at and out of
in turn, and so is the govax console:

- **No one is logged in at boot**, unless `--user` (or `GOVAX_DEFAULT_USER`)
  names an account. That account is logged in at once, without a password
  (`System.StartConsoleSession`). The console writes nothing while it waits,
  and neither does a VMS console.
- **A Return starts the VMS login dialog** (`consoledialog.Dialog`, which
  runs the state machine of `internal/logindialog` on the line, as the web
  listener does at the line of a browser, section 7.20). Each try is checked
  through the one break-in `Checker` that the listeners share, by the rules
  of the console (`Checker.CheckConsole`, `corevms.CheckConsoleLogin`). An
  account with no password logs in without one. Failures are counted for the
  terminal sources `_OPA0:` and `_OPA0:USERNAME`. SYSTEM logs in even under
  evasion or with DISUSER set, as the Guide to System Security specifies,
  and a SYSTEM login with DISUSER set is shown `%GOVAX-W-DISUSER` after its
  welcome. The goroutine of the dialog must not touch the machine, so the
  login is posted (`System.PostConsoleLogin`) and the machine runs it,
  subject to the interactive limit (`console.LoginAtConsole`).
- **LOGOUT, or a STOP of the session's process, returns the line** rather
  than hanging it up (`ReturnableLine`). The process of the session is
  deleted as at any terminal, the last output of the line drains, and the
  dialog is told (`Released`) and waits for the next Return. Each login is
  an interactive process on the console device rather than on a unit. It
  goes through the same steps as any other login (section 7.17), and the
  interactive limit counts it.
- **While no one is logged in**, what the console is sent (OPCOM messages,
  broadcasts to OPA0:, and the lines of the shutdown) goes to the writer of
  the dialog (`System.SetIdleConsole`), which shows it on rows of its own,
  as a VMS console does.

When `vax.console.logout.shutdown` is true, the console is instead one
session that lasts as long as the system. The account that `--user` or
`GOVAX_DEFAULT_USER` names, or SYSTEM if neither names one, is logged in at
boot, and its LOGOUT is the shutdown of the system (described below).
STARTUP.COM defines the device record of the console by the name that `TT`
translates to, so the record is `OPA0` here, and the record stays when a
session ends. The clock of the machine is always the host's clock.

**The SET DEBUG trace goes through the console's driver**
(`System.ConsoleMessages`, `corevms/consolemsg.go`). Because the host's
output processing is off, a trace line written straight to the host terminal
would end in a line feed with no carriage return. It would also be written
over a program's output, because a program's terminal write ("line feed,
text, carriage return") leaves the cursor at the start of the row that its
text is on. So once process 1 is the job controller, the CPU's debug writer
hands each complete line to the OPA0 driver while someone is logged in at
the console, and to the writer of the dialog while no one is. The driver
puts the line on a new row unless the cursor is at the start of an empty
one, ends it with a carriage return and a line feed (a carriage return alone
after the last line), and shows a line being typed again below it. Until
something else is written, the driver remembers that the cursor is on the
message's row, and output that does not start with a line feed of its own
receives one first. So the next line is written below the message, whether
it is a program's write or a DCL write ("text, carriage return, line feed"),
with no blank row between.

The trace of every process comes to that one console, so each line starts
with the PID of the process that was current when the line was begun, or
`00000000` when no process was:

```
00000302 DEBUG(DCL): parsing "WRITE SYS$OUTPUT \"HELLO\""
```

**Commands that work the machine are refused.** ASM, INITIALIZE/MEMORY,
INITIALIZE/VAX, SET QUANTUM, and the console's GO and CALL would either run
the machine from the goroutine of one session, which stops every other user,
or create the system again, which deletes every other user. Every session,
including the operator's session, receives `%GOVAX-E-NOTMULTI` for them.
`ProcessOneOnly` asks `Interpreter.Multiuser`, which asks whether process 1
is the job controller. RUN/DEBUG is not refused. The image runs under a
debugger session that belongs to the process (section 7.22). That session
runs on the command interpreter of the process and hands the CPU to the
image an instruction at a time, so that the other processes run while it
waits at DBG>.

**Some commands belong to the operator.** SET DEBUG, SET RADIX, and SET
EDITOR change govax itself or show what belongs to every user. The DCL
dispatcher refuses them with `%GOVAX-E-NOTOPER` in every session but the
console session (`Interpreter.OperatorOnly`, `dclshell/operator.go`, and
`Environment.IsConsoleSession`). Because any user may log in at the console,
the commands also need SYSPRV there. This is a privilege rule,
`CommandPrivilege("OPERATOR")`, and its refusal is `%GOVAX-E-OPERPRIV`. SET
VERBOSE becomes a setting of each session, kept in its Shell rather than in
the Machine.

**The host belongs to the operator too.** The system turns
`System.HostRequiresSYSPRV` on when process 1 becomes the job controller, so
a host file or a host program needs SYSPRV, regardless of the configuration.
A process of a remote job is refused the host regardless of its privileges,
unless `vax.multiuser.host` is true (section 9.12). A SPAWN/HOST program
runs at the host's terminal, so it is refused with `%GOVAX-E-NOTREMOTE` at
any terminal but the console (`Interpreter.Remote`). EDIT/HOST, or a bare
EDIT when `vax.editor.default` is HOST, runs a host editor at the user's own
terminal. `Interpreter.TerminalLender` returns the console's lender at the
console and, elsewhere, the lender of the line
(`Terminal.HostProgramRunner`), if the line can run a host program. An SSH
session with a pty can. Its line (`sshline.Line.RunHostProgram`) starts the
editor on a host pseudo-terminal (`internal/hostpty`) and relays the
client's keys to the editor and the editor's output to the client until the
editor ends. In both cases the editor runs as offloaded work
(`dclcmd.OffloadHostProgram`): its process waits in the scheduler while the
others run, and if the process is deleted meanwhile, the editor is hung up
(SIGHUP, then SIGKILL). A SPAWN/HOST/NOWAIT program belongs to the DCL that
started it (its Shell). Only that DCL polls the program and shows its
output, and the program is killed when that process logs out or is deleted
(`endShellHostJobs`). The system loop's own poll runs with the Shell of
process 1, and so finds only the programs of process 1.

**Room for the sessions.** Before the loop starts, `checkCapacity` checks
that the free pages of the S0 pool (section 5.5) can hold a session for each
of the `vax.multiuser.maxusers` users and one for the console. A session
uses what a new process uses of the pool (`ProcessS0Pages`: page tables,
stacks, and PCB, 206 pages with the sizes that STARTUP.COM sets) and 1 page
for its CLI.

**Shutting down** (`corevms/shutdown.go`, `dclshell/shutdown.go`). The
operator shuts the system down with the SHUTDOWN NODE command of SYSMAN
(described below). The LOGOUT of the console session shuts the system down
only when `vax.console.logout.shutdown` is true (`LogoutShutsDown`), as for
a system that is being tested, because that shutdown is immediate and warns
no one. Otherwise LOGOUT only logs the session out, and LOGOUT/SHUTDOWN is
refused with `%GOVAX-E-USESYSMAN`. When it is allowed, the LOGOUT needs
SYSPRV among the current privileges of the process (a privilege rule,
`CommandPrivilege("SHUTDOWN")`, whose refusal is `%GOVAX-E-SHUTPRIV`). For
that reason, govax starts such a system only for a console account that is
authorized SYSPRV or SETPRV. LOGOUT asks the operator first (LOGOUT/SHUTDOWN
does not ask), and a Yes sets the shutdown request of the System, an atomic
flag that also raises the wake-up. The end of the console's input sets the
request too (the console line hangs up, which for any other session deletes
the session), and so do SIGTERM and SIGHUP. Signals arrive on goroutines of
their own and touch nothing else of the machine. govax keeps them caught
until the process exits, past the end of the shutdown: a wrapper that
forwards one signal to a process group delivers it twice, and the second
may arrive after a short shutdown has finished, where the host's default
action would kill a govax that was about to exit with status 0. If someone is logged in at
the console, the DCL of the console session then holds, with no prompt, in a
wait that nothing ends (`holdForShutdown`). The loop sees the request and
returns, and the main goroutine runs `Interpreter.ShutDown`:

1. Every other session is sent `%GOVAX-I-SHUTDOWN` and marked for deletion,
   and the loop runs again until they are gone, so that each line hangs up
   after its output has drained.
2. The batch jobs are ended, as single-user govax ends them (section 7.16),
   and every other process is deleted in the same way.
3. Process 1, which is SYSTEM, runs the site procedure
   `SYS$MANAGER:SYSHUTDWN.COM`, unless SHUTDOWN NODE was given
   `/NOINVOKE_SYSHUTDOWN`. Its output goes to the console, or to the writer
   of the dialog while no one is logged in there. The VMS SHUTDOWN.COM runs
   a procedure of that name at the same point.
4. The console session, if there is one, is deleted last, with no LOGOUT
   report.

Each group is allowed 10 seconds of host time. After that, what is left is
deleted at once (`DeleteNow`), so a process whose deletion never runs can't
keep govax from ending. Then the deferred calls of `run` close the files and
dismount the volumes, as at the end of any session.

**SHUTDOWN NODE** (`shutdown.go` in `internal/sysman`,
`dclshell/nodeshutdown.go`, and `corevms/nodeshutdown.go`) is the other way
to shut down, and it is the VMS way. A user at any terminal who has SETPRV,
or the 8 privileges that the VMS SHUTDOWN.COM needs, gives the command to
SYSMAN, which checks it. DCL then creates a subprocess of the process that
asked, named as SPAWN names it (`SYSTEM_1` for SYSTEM), to run the
countdown. The VMS SHUTDOWN.COM runs in a subprocess too. The subprocess
does the following:

- It defines `SHUTDOWN$TIME` in the system table.
- It warns every terminal at once, and again each time the minutes left
  halve (12, 6, 3, 2, 1, 0), as REPLY/ALL/SHUTDOWN/BELL warns them.
- From 6 minutes, it sets the interactive limit to 0, so that only operators
  log in.
- At 0, it sends the alarm of the audit server and the OPCOM message that
  the operator requested the shutdown, and requests the shutdown described
  above (`RequestNodeShutdown`).

That shutdown then sends the sessions no further notice, and ends with the
console line `SYSTEM SHUTDOWN COMPLETE - use console to halt system`.
Deleting the subprocess (with STOP, or by the logout of its owner) cancels
the shutdown, as on VMS. A minute of the countdown is a minute of host time.

**The operator's reports** (`corevms/report.go`). When `--verbose` is given,
the refusals and events of the web listener are reported to the operator as
govax messages (`%GOVAX-W-WEBHOST`, ...). The goroutines of the listener
post each one (`System.PostOperatorReport`), and the machine sends it with
the security alarms. The report is an OPCOM message of the NETWORK class
while someone is logged in at the console. Otherwise it goes to the waiting
console, or, when the console has no terminal, to standard output.

**The test harness** runs in this way too (`multitest.Options.System`, or
the environment variable that `TestSystemMode` sets to run the whole package
again). Process 1 becomes JOB_CONTROL, `RunSystem` steps the machine, and
its stop callback types the next line of each script. The console session
runs on a virtual line named OPA0. When `multitest.Options.ConsoleDialog` is
set, the console has its login dialog, as cmd/govax runs it, on a driven
line that a test types at (`System.Console`).

### 7.19 Logins over SSH

VMS reaches its users through terminal lines: a serial line, or a LAT or
TELNET session. govax reaches them through SSH. A connection becomes a line,
and from there a login is the one that section 7.17 describes.

**The listener** (`internal/sshline`, the only package that imports the
`ssh` package). `cmd/govax` starts it once the system is up, at the address
and port that `--ssh` (or `vax.multiuser.ssh`) names. When only a port is
given, the listener listens at the loopback address. `cmd/govax` supplies
the listener with the host key (`sshline.LoadHostKey`, created on first use
in the file that `vax.multiuser.hostkey` names, or in a file in the
profile's root), the break-in Checker, which checks each password, and 3
functions: the login and the banner, which are the System's, and, on a
headless system, the event log. Each connection runs on a goroutine of its
own and never touches the machine:

1. The SSH handshake and the password come first, within 60 seconds of the
   connection. At most 10 connections wait at this stage, and at most 3 from
   one address. These are the defaults of `vax.multiuser.grace`,
   `vax.multiuser.pending`, and `vax.multiuser.pending.address`. A
   connection has LGI_RETRY_LIM tries at its password.
2. The client opens one session channel, with an optional `pty-req` (the
   terminal type and window size) and a `shell` request. Every other request
   is refused, including a command (`exec`).
3. At `shell`, the connection becomes an `sshline.Line`, which is a
   `KeyLine` (section 8.5): the data of the channel is pushed to the
   terminal driver as keys, and what the driver writes goes to the channel.
   A session with no pty is treated as a script: the line reports no echo
   (TT$M_NOECHO at login), and an LF ends a line as a CR does.
4. The goroutine of the connection posts the login (`System.PostLogin`) and
   waits for the answer.

**The machine performs the login.** `PostLogin` queues the request and
raises the wake-up. The system loop serves the queue when it polls its
events (`serviceLogins`, in the same way that it starts batch jobs), with
the `BeginLogin` and `StartInteractive` steps of section 7.17, as a remote
login (`JobRemote`). A refusal (`EXQUOTA`, `USEREXC`, or the shutdown) goes
back to the connection, which writes it and closes with exit status 1. At
shutdown, `CloseLogins` refuses every request that waits and every later
one, so no connection waits forever.

**The password check** (`corevms.CheckRemoteLogin`) reads the authorization
file again for each try (writes to the file are whole-file renames). It
refuses an account that is DISUSER, has no password, is AUTOLOGIN, has a CLI
other than DCL, has expired, or is flagged PWD_EXPIRED. An expired password
passes, and is changed at the terminal of the session. If no account would
pass when the listener starts (`RemoteLoginPossible`), the listener warns
with `%GOVAX-W-NOREMOTE`. Every path costs one Argon2id check: an unknown or
refused account is checked against a decoy hash, so the time taken doesn't
reveal which accounts exist. Checks run one at a time across both listeners,
and every refusal waits 2 seconds before its reply.

**The break-in database** (the `Checker` of `internal/breakin`) follows the
rules of the *Guide to System Security* (section 5.7), with the LGI_ system
parameters (`vax.sysgen.lgi_*`). `newChecker` in `cmd/govax` creates one
Checker, and both listeners and the console share it, so that a guesser
gains nothing by moving from SSH to the web terminal. The rules are these:

- A source is the address of the client and the username. An IPv6 client is
  counted by its /64 network.
- Each failure is recorded with an expiry of LGI_BRK_TMO seconds from the
  first failure, extended by LGI_BRK_TMO for each further failure. The
  source is then a *suspect*.
- After more than LGI_BRK_LIM failures, the source is an *intruder*. It is
  in evasion for LGI_HID_TIM seconds times a random factor from 1 to 1.5,
  and its expiry is moved to the end of the evasion, as on VMS 7.1.
- During evasion, a try from the source is refused before its password is
  checked, with the same reply and delay as a wrong password.
- Failures for unknown usernames count against the address alone, and their
  evasion refuses the whole address.
- A refused account (one that is DISUSER, for example) counts as a failure
  too, as VMS counts it.
- When LGI_BRK_DISUSER is set, an evasion of the source of an account also
  sets the DISUSER flag of the account in the authorization file.
- When `vax.multiuser.account.failures` is not 0, the failures of an account
  from every address are also counted together, and past that number the
  remote logins of the account are refused in the same way. VMS has no such
  rule, and 0 is the default.

The database is a map in memory, and is lost at shutdown.

The System is given the Checker as its intrusion database
(`System.SetIntrusionDatabase`, `corevms/intrusion.go`), which is the only
way that the machine reaches it (`dclcmd/intrusion.go`). SHOW INTRUSION,
which needs SECURITY, lists its sources. A source from a listener is of
class `NETWORK` and is named `address::USERNAME`, or `address::` for the
unknown usernames. A source at the console is of class `TERM_USER`
(`_OPA0:USERNAME`) or `TERMINAL` (`_OPA0:`), and the count of an account
from every address is of class `USERNAME`. DELETE/INTRUSION_RECORD, which
needs CMKRNL too, removes one source and ends its evasion.

**The account's count.** Separately from the sources, each failure for an
account that exists is counted in its authorization record, as the VMS
LOGINOUT counts it. The password check in `cmd/govax` calls
`uaf.File.NoteLoginFailure`, which changes the file under its lock. The next
interactive login of the account reports `N failures since last successful
login` after its last-login lines and clears the count, unless the account
has DISREPORT. The `LOGIN_FAILURES` item of F$GETJPI returns the count that
the login reported.

**Window changes and hang-ups.** A `window-change` request sets the size of
the line and a flag that the System reads when it polls (`serviceResizes`),
so that a session that waits at its prompt receives its new width and page
length at once. The end of the connection is the hang-up of the line
(section 7.17). A client that answers none of 3 keep-alives
(`keepalive@openssh.com`, every 30 seconds) is hung up too. When govax
itself hangs up the line, it never waits on the client. The hang-up is
called on the goroutine of the machine, so the exit status and the close of
the channel are written on a goroutine of their own, and the connection is
closed 2 seconds later regardless of what the client has done
(`sshline.Line.close`). Closing the connection also ends any output that
still waits for a client that stopped reading. The idle timeout
(`corevms/idlelogout.go`) is a hang-up as well: a terminal whose read has
been armed, with no key typed, for `vax.multiuser.idle` minutes of host time
is sent `%GOVAX-W-IDLE` and closed. One minute earlier it is sent a warning,
`%GOVAX-W-IDLEWARN`, as a broadcast of class URGENT, which leaves the read and
the line being typed as they were. The default, 0, means no timeout. A
program that computes or writes has no armed read, so it is never idle, and
the console is never closed.

**A host program at the line** (`sshline/relay.go`). EDIT/HOST at an SSH
terminal with a pty runs the editor on a host pseudo-terminal
(`internal/hostpty`) of the size of the window, with the `TERM` value of the
client. While the editor runs, the pump writes the keys to the
pseudo-terminal instead of to the driver, and what the editor writes goes to
the channel (section 7.18).

**A headless system** (`cmd/govax/headless.go`) has no console session. The
system loop runs until a signal requests the shutdown, and the events of the
listeners (logins, refusals, failures, and evasion) are logged to standard
output with the time.

### 7.20 Logins from a browser

A VMS terminal that nobody is logged in at waits for a key. Return starts
the LOGINOUT dialog: the announcement, `Username:`, and `Password:`. After a
failure, the terminal waits again. The govax web terminal is such a terminal
in a browser: a page with a VT100 on it, and a WebSocket between the page
and govax for the line.

**The listener** (`internal/webline`, the only package that imports
`net/http` and `crypto/tls`). `cmd/govax` starts it in a multiuser system,
at the address and port that `--web` (or `vax.multiuser.web`) names. It
serves the files of the page, which are embedded in govax, and one upgrade,
`/terminal`, to a WebSocket (`internal/websocket`, an implementation of RFC
6455 written for govax). The upgrade is refused unless the request names a
host that the server answers to (an IP address, `localhost`, the name of the
computer or of the address that the server listens at, or a name that
`vax.web.hosts` lists) and comes from the server's own page or from an
origin that `vax.web.origins` names. A page elsewhere therefore can't open a
terminal with the browser of its visitor. Off the loopback address the
server speaks HTTPS (`webline/certificate.go`), with the certificate that
`vax.web.certificate` and `vax.web.key` name, or with one that govax creates
in the profile's root. `vax.web.insecure` lets a server off the loopback
speak plain HTTP, for a server behind a proxy that speaks HTTPS to the
browsers, and `vax.web.proxy` names the proxies whose forwarding headers the
server believes. The limits before a login are the same as for SSH, set by
the same 3 keys and counted separately for each listener: only so many
connections may wait, only a few of them from one address, and each for a
limited time. Those limits count terminals. The server also counts every
connection that is not a terminal, from the accept, in all and from one
address (`webline/connlimit.go`, `vax.web.connections` and
`vax.web.connections.address`). It closes a connection past a limit at
once, because each connection holds a file descriptor of the process that
every session shares. A reply that takes more than 30 seconds to write is
given up. Each connection runs on goroutines of its own that never touch
the machine. Some refusals usually mean that the configuration needs fixing:
an unknown host, an origin that is not allowed, a failed TLS handshake (read
from the error log of the HTTP server), and the limits. These are
`webline.Problem` values, which the operator sees only with `--verbose` (the
operator's reports of section 7.18) or in the log of a headless system.

**A WebSocket as a line.** Each WebSocket is a `webline.Line`, which is a
`KeyLine` (section 8.5), as an SSH session is. The binary messages of the
page are keys. Its text messages are control messages, most importantly the
size of the screen (`{"size":[80,24]}`, sent at the start and at each
resize, which reaches the unit as an SSH window change does). The binary
messages from govax are the output of the terminal. The end of a session is
a text message that states the reason (`loggedout`, `refused`, or
`shutdown`) and then the close frame (1000, 1008, or 1001), from which the
page tells its user what happened. The units are TTW0 and up
(`SetWebUnits`), as many as `vax.multiuser.maxusers` specifies, and the
interactive limit counts browser and SSH logins together (section 7.17).

**The dialog before the login.** SSH carries the password in its own
protocol. A web line carries only keys, so govax asks for the password as
VMS does at a terminal. `internal/logindialog` is the dialog as a state
machine: keys in, bytes out, and a clock (the `Key`, `Tick`, `Verdict`, and
`Deadline` methods of `Dialog`). The username is edited as on a hardcopy
terminal (DEL shows what it erases between backslashes), and the dialog is
held to the probes of the VMS 7.1 dialog. `webline/dialog.go` runs it on the
goroutine of the connection. Return, Ctrl/C, Ctrl/Y, or Ctrl/Z starts it.
Each try goes to the shared Checker (section 7.19), and a refusal is the
`User authorization failure` of the dialog. After LGI_RETRY_LIM tries, or
LGI_RETRY_TMO seconds with no answer, the line is closed. The dialog clears
the password from memory after each check. Only a dialog that succeeds
reaches the machine: the connection posts the login (`System.PostLogin`) as
an SSH connection does, and from there the login is the one that section
7.17 describes.

**The page** (`internal/webline/static`) is plain JavaScript modules, with
no build step. Its VT100 (`static/vt100/`) turns the bytes from the host
into a screen and its modes, and turns keys into the codes that a VT100
would send. It is held to `internal/vtscreen`, the VT100 model in Go, byte
for byte (`TestVT100CrossCheck`). The rest of the page draws the screen,
reads the keyboard and the on-screen keypad, pastes, keeps the lines that
scroll off the top of the screen so that the user can scroll back to them,
and keeps the settings in the storage of the browser. The kept lines belong
to the page, not to the VT100: the core hands each one over
(`Screen.scrolledOff`), and the view draws kept lines in the rows of the
screen. They are held only in the memory of the page, and a logout clears
them, so that the next person at a shared browser can't read the session
before theirs. The Content Security Policy of the server lets the page run
only its own files. Leaving the page closes its WebSocket (`pagehide`),
which govax sees as the hang-up of the line (section 7.17), even when the
browser keeps the page to go back to.

**Hang-ups and writes.** The server sends a WebSocket ping every 30 seconds
as the keep-alive, and a browser that answers none of 3 pings in a row is
taken as gone. Each write to the browser has a deadline of the keep-alive's
limit, 90 seconds. A write that fails closes the connection, which is the
hang-up of the line. When govax itself hangs up the line, it never waits on
the browser: the state message and the close frame are written on a
goroutine of their own, and the connection is closed 2 seconds later
regardless of what the browser has done (`webline.Line.close`).

### 7.21 Broadcasts and the operator

A user at a terminal hears from the rest of the system through *broadcasts*:
the operator's REPLY, OPCOM messages to an operator terminal, the notice
that a batch job or a subprocess has ended, the shutdown warning, and the
status line of Ctrl/T. Each arrives regardless of what the terminal is
doing, including in the middle of a line that the user is typing. This
section follows a broadcast from its sender to the screen, and then
describes OPCOM, which carries messages the other way, from users to the
operators.

**A broadcast is a write that breaks through** (`corevms/broadcast.go`). On
VMS, the `$BRKTHRU` service writes the message to each terminal with
`IO$_WRITEVBLK` and 3 modifiers:

- `IO$M_BREAKTHRU`: a read in progress doesn't hold the write back.
- `IO$M_CANCTRLO`: Ctrl/O, if the user turned output off, is turned back on
  first, so that the message is seen.
- `IO$M_REFRESH`: after the message, the prompt and what has been typed of
  the line are written again, so that the user can continue typing.

The driver of a driven terminal (section 8.5) has all three, so
`System.breakThrough` is a driver write with the 3 options. An ordinary
write waits while a read has a key in its line. A breakthrough write goes
out at once, on a row of its own. Then the driver asks the line editor
(`ttline`) to redisplay the prompt and the line, and the read continues. A
terminal that isn't driven, which the console is when its input is not a
terminal (section 8.5), receives an ordinary write.

**Senders and receivers.** The SNDTYP argument of `$BRKTHRU` chooses the
targets (`breakthroughTargets`, `corevms/operator.go`): the caller's own
terminal, one named terminal, the terminals of one user's interactive jobs,
the terminal of every interactive job, or every terminal. A target that
belongs to another user needs OPER, and so do the last two kinds. A terminal
unit with no session counts as reached. The I/O status block counts the
terminals reached in the high word of its first longword, and the terminals
that refused the message in the high word of its second longword. Its status
is SS$_DEVOFFLINE when no terminal was reached, and SS$_NORMAL otherwise.
Each terminal reached is one buffered I/O for the sender, as each would be a
`$QIO` of its own on VMS. A terminal that refused the message adds nothing
to that count.

**Refused broadcasts.** Each broadcast has a class: the REQID argument
of $BRKTHRU, a BRK$C_ value such as GENERAL, QUEUE, or OPCOM. A terminal
refuses a broadcast when it is set NOBROADCAST (`TT$M_NOBRDCST` in its
device record), regardless of the class, or when SET BROADCAST turned the
class off there. The classes that are off belong to the `Terminal`, as
NOBROADCAST does, so the sender checks each target's own setting. Each
session has a new `Terminal`, so each login starts with every class on, as
on VMS. A driven terminal whose output queue is backed up past a limit
(`noticeBacklog`) is not written to either.

**Notices from govax itself** (`System.notice`). The messages that govax
itself sends are breakthrough writes with one more rule: each starts on a
row of its own even when no line is being typed (`writeOpts.ownRow`). If the
cursor is in the middle of a row, such as after the prompt, the driver
writes CR LF first, and otherwise CR. This is how the messages of VMS 7.1
looked in the probes. The notices and their classes are the following:

| Notice | Class | Sent by |
| --- | --- | --- |
| REPLY's message | GENERAL, URGENT, or SHUTDOWN | `corevms/reply.go` |
| REPLY's notice to its sender | GENERAL | `corevms/reply.go` |
| OPCOM's message | OPCOM | `corevms/opcom.go` |
| SUBMIT/NOTIFY's job completion | QUEUE | `notifyJob`, `corevms/batch.go` |
| SPAWN/NOTIFY's subprocess completion | DCL | `completeSpawn`, `corevms/spawn.go` |
| Ctrl/T's status line | DCL | `corevms/ctrlt.go` |
| The shutdown warning | SHUTDOWN | `NotifySessions`, `corevms/shutdown.go` |

The REPLY message and the OPCOM message each end with a blank row, as they
did on VMS.

**OPCOM** (`corevms/opcom.go`). On VMS, OPCOM is a process. `$SNDOPR` sends
it a message through a mailbox, and OPCOM writes the message to the operator
terminals with `$BRKTHRU`. govax has no OPCOM process. `$SNDOPR`, the
operator qualifiers of REPLY, and REQUEST call Go code in the caller's
process, which keeps the state of OPCOM in the System (`System.Operator`):

- the classes that the console is enabled for (every class but REPLY and
  SOFTWARE at first, kept across logins)
- the classes that each other terminal is enabled for, from its REPLY/ENABLE
  until its session ends (`endOperator`)
- the requests that wait for an answer, each with its number
- the state of the operator log file

`opcomSend` writes a message, under the OPCOM banner and a bell, to every
terminal that is enabled for one of the message's classes, as a notice of
class OPCOM. A system with no console session (`--headless`) has no terminal
for the console's classes, so those messages go to `System.ConsoleLog`,
which is the standard output of govax. Much of the text of a message is
chosen by a user with no privilege: the text of a request, a MOUNT comment,
a process name in a security alarm. The operator terminals belong to other
people, and the console is a terminal of the host. `opcomLines` therefore
replaces the control characters in every line before OPCOM sends or logs
it. A tab becomes a space, each other control character becomes `?`, and a
line feed remains a line break. Every message is also written to
`SYS$MANAGER:OPERATOR.LOG`, through the RMS session of process 1. The file
is opened, appended to, and closed for each message, so that a crash loses
nothing. The first message after the system starts creates a new version,
which opens, as the VMS log does, with "Logfile has been initialized by
operator" and the operator status of the log, written to the file alone.
REPLY/LOG and /NOLOG close it, with "Logfile was closed by operator", and
REPLY/LOG then starts a new version. A multiuser shutdown
(`System.OperatorShutdown`, which `ShutDown` in dclshell calls after the
site's SYSHUTDWN.COM) sends the OPCOM message "shutdown was requested by the
operator", closes the log, and disables the console as an operator. The end
of single-user govax (`CloseOperatorLog`) writes the closing record to the
file only.

**Requests.** REQUEST/REPLY creates a numbered request
(`Environment.Request`) and then waits as SYNCHRONIZE does, while the other
processes run. The operator's REPLY/PENDING, /TO, or /ABORT
(`corevms/opcomreply.go`) puts an answer on the request, and REQUEST
displays each answer as it arrives. REPLY/TO and /ABORT end the wait. A
Ctrl/C during the wait asks for another message, and a Ctrl/Z there cancels
the request. A request that no operator terminal is enabled for is answered
at once, "No operator coverage". MOUNT, BACKUP, and the switch of a tape
volume set make numbered requests of the same kind when they need a volume
in a drive (`corevms/mountrequest.go`, `corevms/tapevolume.go`). An operator
answers them with REPLY, and the vault answers them as an operator of its
own (sections 8.9 and 9.2).

**The interactive limit.** SET LOGINS/INTERACTIVE sets the limit that the
job controller checks at each login (section 7.17), separately from the
number of terminal units (`SetInteractiveLimit`, `corevms/interactive.go`).
An account that is authorized OPER passes it.

### 7.22 The debugger in a process

The debugger (`internal/debugger`) is one set of commands, modeled on the
VMS debugger, that works on one of two *targets* (`target.go`):

- **The machine target** is the emulated VAX as a whole: the CPU and memory
  in kernel mode, the images of process 1, and a run loop that steps the
  whole machine, every process scheduled. DEBUG and RUN/DEBUG in single-user
  govax use it, and so does SYSDEBUG.
- **A process target** is one process that has a command interpreter (a
  multiuser session, a subprocess, or a batch job): the registers of its
  image, its memory as the image can reach it, and the symbols of its own
  images. RUN/DEBUG, or RUN of an image linked `/DEBUG`, in such a process
  gives it a debugger session of its own.

Every command is one piece of code for both targets. Where they differ, the
command asks the target: what one instruction is, whose CPU it is, and how
memory is read.

**Two kinds of session.** A session is either a VMS debugger session or a
machine debugger session, regardless of its target. SYSDEBUG (or
DEBUG/SYSTEM) opens a machine debugger session, with the `SYSDBG>` prompt.
Only that session has the govax commands that work on the machine itself
(SHOW TB, SET PTE, SET PROCESS, ASM, ...), which `classes.go` lists. Every
other session, including the DEBUG session of single-user govax, refuses
them with `%DEBUG-E-SYNTAX` and a second line that names SYSDEBUG. HELP is
divided in the same way: `DBG$HELP.HLB` has a SYSDEBUG module that has every
command and a DEBUG module that omits the machine commands, which `go
generate` derives from it (`dbghelp.go` in `internal/bootdata`), and each
session reads its own module.

**Running the image.** The run loop of the machine target owns the engine:
GO calls `Step` until a breakpoint or the end of the program. A process
target can't do that, because the scheduler runs every process. Its session
runs instead on the command interpreter of the process, inside the RUN
command, and drives the image as a coroutine of the process (`dbgprocess.go`
in `dclshell`, and `processdebug.go` in `machine`):

1. To run the next instruction of the image, the session hands the CPU back
   to the engine. The engine runs the instruction when the scheduler gives
   the process the CPU, and the other processes run meanwhile.
2. When the process is again at an instruction boundary in user mode
   (`AfterInstruction`), the engine hands the CPU back to the session, which
   checks its eventpoints and decides whether to continue.
3. At the `DBG>` prompt the session reads the terminal as DCL does at its
   own prompt. The process waits in the scheduler, its image stopped where
   it was, and the programs of other users run.

Code in the inner modes (a system service, a shim) runs as part of the
instruction that called it, so STEP steps over a service as one instruction,
as the VMS debugger does.

**Eventpoints are checks, not patches.** A breakpoint isn't a BPT
instruction written into the program. Every kind of eventpoint (breakpoints,
tracepoints, watchpoints, and the stopping points of STEP) is a check that
the session makes at each instruction boundary of its own process. A BPT
written into a page of a shareable image would stop every process that runs
that page. A check stops only the process whose session set it, so two users
can debug programs that share an image without stopping each other.

**Memory with the process's protection.** A process target reads memory in
user mode, through the page tables of the process, so a page that the image
can't read (system space, for example) is `%DEBUG-E-NOACCESSR`. DEPOSIT
writes a page that the image can write. It also writes the image's own
private read-only pages, its code, as the VMS debugger does when it patches
a program. A shared page that the image can't write is `%DEBUG-E-NOACCESSW`.
The registers are the image's own. A DEPOSIT to the PSL reaches only its low
word, the PSW, which the program may change itself, and a PSW that REI would
refuse (any of bits 8 to 15 set) is refused.

**The session's output** is the SYS$OUTPUT of the process, written through
its command interpreter a line at a time. If the terminal can't accept a
line at once, the process waits before it reads its next `DBG>` line, so the
output always precedes the prompt.

**SYSDEBUG in a multiuser system.** Only the operator, at the console
session and with CMKRNL, can use SYSDEBUG. The console session asks the
system loop for it (`sysdebug.go` in `dclshell`). The loop stops stepping
the machine, takes the CPU back for process 1, which it had parked, and runs
the machine debugger there, with its input and output at the operator's
terminal. While its `SYSDBG>` prompt waits, the whole machine stands still:
no process runs, and keys typed at other terminals wait. GO, STEP, and CALL
run the machine, every process scheduled, until the run stops. At EXIT the
SYSDEBUG command of the console session completes, and the system runs
again.

**DEBUG after Ctrl/Y.** A program that Ctrl/Y interrupted at the DCL prompt
can be handed to a debugger with DEBUG (section 7.13). In a session or a
subprocess, DCL arms the debugger of the process to take the image when the
Ctrl/Y AST returns to it. In process 1 of single-user govax, the debugger
starts on the paused image once the command that ran it has stopped.

### 7.23 Process quotas

A VMS quota limits how much of one resource a process or a job can hold at
one time. Each quota has a *limit* and a *count*. The limit comes from the
account at login, or from the creator of the process. The count is the
amount that remains: it starts at the limit, and a service that finds the
count at 0 refuses the request or makes the process wait. ASTLM, BIOLM,
DIOLM, and the CPU limit belong to the process. The other quotas are
*pooled*: they belong to the job, and every process of the job draws on the
same count (section 7.2).

**Derived counts.** VMS keeps each count in a field of the PCB or of the JIB
(table 20-3 of the book). A service subtracts from the field when it
allocates the resource, and other code adds to the field when the resource
is returned: the delivery of an AST, the completion of an I/O request, the
close of a file. govax keeps the limits, but it keeps no such fields. It
computes a count when the count is needed, as the limit minus the resources
that are outstanding at that moment. The functions are in
`corevms/quotause.go`, one for each quota, and each one counts the Go
objects that hold the resource: the AST queue, the timer queue, the pending
I/O requests, the open file tables. A request can end in many ways
(completion, `$CANCEL`, `$DASSGN`, image rundown, the deletion of the
process, a failure), and a counter needs an increment on every one of them.
A derived count needs none: when the object is gone, its charge is gone. The
paging file quota and the subprocess count are the exceptions, and they keep
the counters that they already had (section 6.7, `corevms/job.go`).

The following table shows what govax counts against each quota, and what a
request receives when nothing remains.

| Quota | Owner | Outstanding resources that govax counts | At the limit |
| --- | --- | --- | --- |
| ASTLM | process | queued ASTs that a service charged; timer requests with an AST; pending `$QIO` requests with an AST; lock requests whose completion AST is still to come; enabled Ctrl/C, Ctrl/Y, and mailbox attention ASTs; scheduled wakeups | `SS$_EXQUOTA`, or `SS$_EXASTLM` from `$GETJPI`, `$GETDVI`, `$GETSYI`, `$GETQUI`, and `$SNDJBC` |
| BIOLM | process | pending `$QIO` requests to a terminal or a mailbox | a wait in RWAST, or `SS$_EXQUOTA` |
| DIOLM | process | pending `$QIO` requests to a disk or a tape | a wait in RWAST, or `SS$_EXQUOTA` |
| BYTLM | job | each temporary mailbox; 192 bytes for each open file; the bytes of each pending terminal read | `SS$_EXBYTLM` from `$CREMBX`; from `$QIO`, a wait in RWQUO or `SS$_EXQUOTA` |
| FILLM | job | files that RMS has open on a volume or a tape; files accessed on a channel; the image file of a running program; one file for the command procedures that DCL is running | `RMS$_ACC` with `SS$_EXQUOTA` in `FAB$L_STV`; `SS$_EXQUOTA` in the IOSB of an `IO$_ACCESS` |
| TQELM | job | timer requests; scheduled wakeups; temporary common event flag clusters; a WAIT command in progress | `SS$_EXQUOTA` |
| ENQLM | job | locks (`corevms/lockquota.go`) | `SS$_EXENQLM` |
| PGFLQUOTA | job | pages charged at creation (section 6.7) | `SS$_EXQUOTA` |
| PRCLM | job | subprocesses | `SS$_EXQUOTA` |
| CPULM | process | CPU time that the process has used | the process is deleted with `SS$_EXCPUTIM` |
| JTQUOTA | job | bytes of the names in the job logical name table | `SS$_EXLNMQUOTA` |

A temporary mailbox is charged its buffer quota plus 208 bytes, rounded up
to a multiple of 64 bytes, and `$CREMBX` requires 256 more bytes to remain.
A temporary mailbox and an open file reduce the limit as well as the count,
so the `JPI$_BYTLM` item can return less than the BYTLM value of the
account. A pending terminal read reduces only the count. A scheduled wakeup
uses one AST and one timer queue entry. An installed image, such as a DCL
command that is an image, does not count as an open file. These amounts are
the amounts that VMS 7.1 charged in a probe (`testdata/quo212`).

**One check for each quota.** A service asks for a resource through one
function for each quota (`corevms/quotacharge.go`): `chargeAST`,
`chargeTimer`, `chargeIO`, `chargeBytes`, and `chargeFile`. Each function
compares the request with the derived count, so a check and the count that
`$GETJPI` reports can't disagree. The table `quotaCharges` in the same file
lists every service that makes a check, the quota that it checks, and the
status that it returns. A test reads the source of `corevms` and fails if a
service calls a check that the table doesn't list
(`TestQuotaChargesRegistry`). RMS asks through a function that its caller
supplies (`rms.Context.FileQuota`), because `rms` knows nothing of
processes.

**Resource wait.** A `$QIO` request that finds no buffered or direct I/O
request left doesn't fail. The process waits until one of its own requests
completes. `chargeIO` records the wait as a resource wait (section 7.6) for
the resource RWAST, and `$QIO` returns `corevms.ErrWait`, so the XFC of the
service runs again when the wait ends (section 8.3). A terminal read or
write that needs more bytes than the job has left waits in the same way,
for the resource RWQUO. A process that has turned resource wait mode off
with `$SETRWM` receives `SS$_EXQUOTA` instead. Resource wait mode belongs
to the process, not to the image, so it stays off for the next program that
the process runs.

**The charges of DCL.** On VMS, DCL is a program in the process, and it
holds resources of its own. A process that has done nothing therefore shows
counts that are a little below its limits. The govax DCL is Go code and holds
none of these objects, so `corevms/quotastanding.go` subtracts the same
amounts:

- At a terminal, one AST for each control key that SET CONTROL has enabled.
  A new login has Ctrl/Y enabled, so its AST count is one less than ASTLM.
- In a process that has no terminal, one AST and one timer queue entry.
  Such a process is a batch job, or LOGINOUT in a detached process or in a
  subprocess that the RUN command creates.
- In any process that runs DCL, 128 bytes of the byte limit, except while a
  program of the user runs.

The amounts come from the VMS 7.1 captures. The reason for the first is
clear from the probe: an AST that is enabled on a terminal is charged until
it is delivered. The reasons for the other two are not known.

**The CPU limit and the job table.** At every scheduling call,
`checkCPULimit` (`corevms/batch.go`) compares the CPU time of the current
process with its limit, and ends a process that has reached the limit with
the `SS$_EXCPUTIM` status. Process 1 of single-user govax is exempt. The job
logical name table receives the JTQUOTA value of the job as its quota when
the quotas of the job are known (`lnm.Database.SetJobTableQuota`), and each
name in the table uses part of that quota.

**Where the counts appear.** The count items of `$GETJPI` (`JPI$_ASTCNT`,
`BIOCNT`, `DIOCNT`, `BYTCNT`, `FILCNT`, `TQCNT`, `ENQCNT`, and `PAGFILCNT`)
call the functions of `quotause.go`. The `F$GETJPI` lexical function and
the SHOW PROCESS/QUOTAS command read those items, so every display agrees
with the checks.

**Where govax differs from VMS.** The following table lists the known
differences. Exact agreement with the VMS charges is not a goal: a program
on govax meets each limit at the same request as on VMS in the cases that
the probe covers, and the cases below are the exceptions.

| Subject | VMS | govax |
| --- | --- | --- |
| A process in RWAST or RWQUO | no AST is delivered, and the process can't be deleted | ASTs are delivered, and Ctrl/Y, `$FORCEX`, and STOP end the wait |
| The wait for bytes | the state name is not confirmed | RWQUO |
| A request that completes during the call | charged until it completes | checked against the limit, but never holds a charge |
| The bytes of a terminal read | the buffer of the terminal driver, of a size that is not confirmed | the length of the read (P2) |
| An out-of-band AST on a terminal | charged against ASTLM | accepted, not kept, and not charged |
| A waiting SPAWN | holds 256 bytes of the byte limit | holds none |
| A subprocess that RUN creates | holds 64 bytes of the byte limit | holds none |
| The terminal read of DCL at its prompt | holds bytes of the byte count | holds none |
| The files of a utility that is Go code, such as COPY | counted against FILLM while the image runs | not counted |
| Host files opened through HFSRTL | not applicable | not counted |
| The end of a process at its CPU limit | an AST exits the image in each access mode, so exit handlers run | the process is deleted; process 1 is exempt |
| The size of a logical name in JTQUOTA | the size of the VMS name block | an estimate: 24 bytes, the name, and 5 bytes plus the text of each equivalence string, rounded up to 16 |
| The status of `$ENQ` without an AST left | not confirmed | `SS$_EXQUOTA` |
| An `$OPEN` without 192 bytes left | not confirmed | `RMS$_ACC` with `SS$_EXBYTLM` in `FAB$L_STV` |

### 7.24 Differences from VMS

- **Quota counts are derived, not kept** (section 7.23), and the table at
  the end of that section lists where the charges differ from VMS.
- **The scheduler is Go**, called between instructions, not a software
  interrupt at IPL 3. ASTLVL and the AST delivery interrupt aren't used
  (section 7.7). A program sees the same choices, measured in instructions
  rather than in time.
- **No swapping**, and no outswapped states. There are no paging waits
  either (section 6).
- **The null process is a record, not a process**. Idle time is spent moving
  the clock to the next timer or waiting in the host, and the record is
  charged the time that no process used (section 7.6). CPU time is measured,
  not sampled at clock ticks, and time spent servicing interrupts is charged
  to the current process.
- **No automatic priority or quantum adjustment** beyond the boosts and
  their decay, and no IOTA charge for each wait.
- **DCL commands are Go, not images** (section 7.11), except for a few
  that are VAX images, such as TYPE, MOUNT, and DISMOUNT (section 10.9). A
  long command gives up the CPU at yield points, and each slice of
  `vax.command.slice` milliseconds counts as a quantum. A compile runs on
  the host beside the machine. Neither is charged to the process as CPU
  time.
- **The process header, the PCB, the JIB, and the AST queue are in Go**
  (except for the hardware PCB, which is in a page of its own), so a
  privileged program that reads the VMS structures directly finds nothing.
- **A new process receives no boost**, and the parent of a LIB$SPAWN
  subprocess learns of the end of the subprocess directly, not through a
  mailbox (sections 7.10 and 7.11).
- **The DCL of every process is the DCL of the console**, in Go, on a
  goroutine of its own. There is no CLI image in P1, and LOGINOUT is a name,
  not an image.
- **At most 255 processes**, and the layout of the PID is a govax choice in
  the form that VMS 7 uses (section 7.2).
- **Accounts without the rest of LOGINOUT** (sections 7.15 and 7.17): there
  are no access times and no generated or secondary passwords, the password
  dictionary is a short list that only govax has, and the history list is in
  the record, not in a file of its own. The privilege checks are those of
  VMS 7.1 (section 7.14), but `$SETIME` and the rights and UAF services are
  not implemented, so their checks are absent. The known file list lasts for
  the session. Of the INSTALL attributes, only the privileges have an effect
  (any entry makes a shareable image usable by a privileged image).
- **SSH and the web, not terminal lines** (sections 7.19 and 7.20): remote
  users log in with an SSH client, whose protocol asks for the password, or
  from a browser, where govax runs the LOGINOUT dialog itself before any
  process exists. Break-in evasion follows the VMS rules, SHOW INTRUSION and
  DELETE/INTRUSION_RECORD show and change its database, and its events are
  security alarms (`corevms/alarm.go`). Every source that a listener records
  is of class NETWORK, because there are no terminal servers or dial-up
  lines.
- **Interactive logins without the LOGINOUT image** (section 7.17): the job
  controller and LOGINOUT are Go code in process 1. A unit is free at once
  after a logout, where VMS keeps a dial-up line for 2 seconds. Out-of-band
  ASTs are accepted and never delivered.
- **No OPCOM process** (section 7.21): the work of OPCOM is Go code in the
  process that asks for it, not a process that reads a mailbox. `$BRKTHRU`
  has no broadcast mailboxes (BRDCSTMBX) and none of the screen formatting
  of the VMS service.
- **No QUEUE_MANAGER process, and JOB_CONTROL only in name** (sections 7.16,
  7.17, and 7.18): in a multiuser system, process 1 is named JOB_CONTROL and
  hibernates, but the work of the job controller is Go code that runs on its
  behalf. In single-user govax there is no such process. The batch system is
  Go code in the session that holds the lock of the queue database, and its
  jobs end with the session that runs them, to be restarted by the next
  session. There are batch, printer, and generic printer queues, but no
  server or terminal queues. The print symbiont is Go too (section 7.16),
  and a printer prints by running a host command.

## 8. I/O

A VMS program never touches the registers of a device. It asks VMS for a
*channel* to a device by name (`$ASSIGN`). It then passes a request on that
channel to `$QIO`, "queue I/O request". The request specifies a function
(read, write, sense mode, and so on), the parameters of the function, and
where to report the outcome. VMS checks the request, builds an *I/O request
packet* (IRP), and queues it to the *driver* of the device. The driver is
VAX code that starts the device and returns. When the device interrupts, the
driver finishes the request. VMS I/O postprocessing then writes the outcome
to the *I/O status block* of the program, sets its event flag, and queues
its AST. Chapter 18 of the book (*VAX/VMS Internals and Data Structures*)
and the *I/O User's Reference Manual* describe all of this.

govax presents the same interface to a program, with the same results, but
does the work differently. Its devices are records in a Go table, and its
drivers are Go functions. There is no hardware to wait for, so almost every
request is complete by the time `$QIO` returns. The few requests that must
wait (a terminal read when no line has been typed, a mailbox read when there
is no message) are kept in Go until their event comes. govax has no device
interrupts, no IRPs, and no fork processes.

A program reaches a device by one of 4 paths. This section covers the first
three:

1. **`$QIO`** and the related services (`$ASSIGN`, `$DASSGN`, `$CANCEL`,
   `$QIOW`, `$GETDVI`), on 5 drivers: terminal, null device, mailbox, disk,
   and tape (sections 8.1 to 8.5, and section 8.9 for tapes).
2. **RMS**, which most programs use instead. RMS reaches the terminal,
   mailboxes, and the null device through the same Go state that the drivers
   use, and it reaches disk files through the `ods2` module directly
   (section 9). The files that every process starts with, SYS$INPUT and
   SYS$OUTPUT among them, are the *process-permanent files* of RMS (section
   8.7).
3. **The console's own instructions**: the XFCs and the registers of the
   console terminal. The microkernel uses them, and no VMS program does
   (section 8.6).
4. **Paging I/O**: the pager reads and writes the pages of a section or of
   the page file, and it never goes through `$QIO` (sections 5.7 and 6.5).

The host is beneath all of these paths: one terminal, standard input and
output, and the container files that hold the volumes (section 8.8).

### 8.1 Devices

VMS describes each device unit with a *unit control block*, the UCB. The UCB
holds the name of the unit, its class and type, its characteristics, its
owner, its counts, and the device-specific fields that its driver keeps. The
govax equivalent is `io.Device` (`io/device.go`), a Go record. Its fields
are the ones that `$GETDVI` and SHOW DEVICES report, and they are named
after the fields of the UCB:

- `DevClass` and `DevType`
- `DevChar` and `DevChar2` (UCB$L_DEVCHAR, the `DEV$M_` bits)
- `DevDepend` and `DevDepend2`
- `DevBufSize`
- `OwnUIC`
- `PID` (the process that has the device allocated or, for a device that is
  not shareable, the last process to assign it)
- `RefCnt` (the number of channels assigned)
- `OpCnt` (the number of operations completed)
- the geometry of a disk

Every device is in one `io.DeviceTable`. The machine owns the table, and
`corevms.System`, which all processes share, refers to it
(`System.Devices`).

Devices are created in the following ways:

- **STARTUP.COM** defines the terminal and the null device with the DCL
  command DEFINE/DEVICE, using the values that VMS 7.1 reported for its own
  devices:

  ```text
  $ console_device = f$trnlnm("TT") - "_" - ":"
  $ define/device 'console_device'/devclass=term/devtype=vt100/devbufsiz=80/devchar=201588743/ownuic=65540 -
          /devdepend=402690992/devdepend2=2030047232
  $ define/device nla0/devclass=mailbox/devtype=null/devchar=202702849/ownuic=65537/devbufsiz=512
  ```

  `201588743` is `^X0C040007`, the characteristics of a terminal
  (record-oriented, carriage control, terminal, available, input, output),
  and `65540` is `[1,4]`, the UIC of SYSTEM. The two DEVDEPEND values are
  the characteristics of a new driven terminal, a VT100 of 24 lines
  (`^X180093B0`, `^X79001000`). On VMS 7.1, the null device is of class
  mailbox (160) and type 3. STARTUP.COM defines it that way for that reason,
  and `$QIO` therefore selects its driver by its type (section 8.3).
  The first line obtains the name of the terminal from the logical name TT,
  which translates to TTA0 in single-user govax and to OPA0 in a multiuser
  system. STARTUP.COM also defines the line printers (section 11.8) and the
  tape drives, which are described below.
- **A disk drive** exists once a container is put in it (section 9.2). Every
  disk controller has 8 units, 0 to 7, from the start, and one of those
  drives also exists once it is named (`Environment.FindDrive`,
  `corevms/drives.go`). An empty drive is a record of an RX50 with no size,
  on line and without `DEV$M_RCT`, which is what VMS 7.1 showed for a drive
  that had never been mounted since boot. When a container is put in a drive
  that has no record, the drive receives the type and media name that match
  the size of the container (`io.DiskTypeForBlocks`), so that
  ALLOCATE/GENERIC RD53 finds it. The first mount adds `DEV$M_RCT` and the
  size of the volume, and both remain after a DISMOUNT, as they did on VMS.
  MOUNT defines the label of the volume as the logical name `DISK$label`.
- **A tape drive** exists only when something defines it. STARTUP.COM
  defines TU81 drives, starting at `MUA0:`, as many as the `vax.tape.drives`
  setting specifies (4 if the setting is absent), with the values that VMS
  7.1 reported for the drives of simh. A site can define others in
  SYSTARTUP_VMS.COM. Unlike a disk drive, a tape drive is never created
  because something names it or attaches a reel to it (section 8.9).
- **`$CREMBX`** defines a mailbox, `MBAn`, where n is the next free unit
  number after the last one used. It removes the device when the mailbox is
  deleted (`corevms/mailbox.go`).

The class determines the driver: terminal (66), disk (1), tape (2), or
mailbox (160). A device of any other class, which DEFINE/DEVICE can create,
has no driver, and every `$QIO` to it returns `SS$_ILLIOFUNC`.

**Names.** A program names a device in the forms that VMS accepts: `TTA0:`,
`TT:`, `SYS$OUTPUT`, `_DUA1:`, `GOVAX$DUA1:`. `Environment.deviceName`
(`corevms/devices.go`) processes the name in these steps:

1. It translates the name through the logical names of the process, as RMS
   does, unless the name starts with an underscore.
2. It removes a leading node name, which must be the name of this node
   followed by a dollar sign (`GOVAX$` on a node named GOVAX).
3. It converts `NL` to `NLA0`.
4. It refuses a name that contains anything other than letters, digits, and
   dollar signs (`SS$_IVDEVNAM`).

The node name is the value of the `vax.node.name` setting or, if that is not
set, the short name of the host computer in uppercase
(`corevms/hostname.go`). If the host supplies no usable name, the node is
GOVAX, as in the examples in this document. `$GETSYI`, LIB$GET_HOSTNAME,
SHOW SYSTEM, and full device names such as `_GOVAX$DUA1:` all use the node
name. A well-formed name that no device has returns `SS$_NOSUCHDEV`. `TT` is
a process logical name, defined at process startup as the device name of the
terminal of the process. The 4 SYS$ names lead to process-permanent files
(section 8.7). The equivalence strings of those names end in the name of the
device, and that name is what `$ASSIGN` finds.

**`$GETDVI`** (`corevms/getdvi.go`) answers its item list from the device
record, through a table of items by `DVI$_` name, and adds a few values:

- The characteristics of a mounted disk have `DEV$M_MNT` and `DEV$M_SHR`
  added (and `DEV$M_SWL` if the volume is read-only, or `DEV$M_DMT` if it is
  marked for dismount). Its label, size, and free blocks come from the
  volume.
- The mount count of a mounted disk is the number of mounts (section 9.2).
- The reference count of a device is the number of its channels, plus 1 if
  the device is allocated. A mounted disk adds 1 for the mount and 1 for
  each open file. The transaction count of a mounted disk is 1 plus the
  number of open files.
- `DVI$_LOGVOLNAM` is the logical name that MOUNT gave the volume, which is
  `DISK$label` unless the MOUNT command named another. It is reported as VMS
  7.1 reported it: always for a system or group volume, but for a shared or
  private volume only to a job that has exactly one mount of it.
- `DVI$_DEVDEPEND` of a mailbox holds its count of waiting messages.

Like `$GETJPI`, `$GETDVI` completes during the call, so `$GETDVI` and
`$GETDVIW` are the same service.

**`$ALLOC` and `$DALLOC`** mark a device for the use of one process.
`$ALLOC` sets `DEV$M_ALL` in the characteristics of the device, and records
the PID and the access mode of the allocation. An `$ASSIGN` by another
process then returns `SS$_DEVALLOC`, unless that process is a subprocess of
the holder or holds the SHARE privilege. `$ALLOC` refuses a device in the
order that VMS 7.1 used:

1. a device that another process has (`SS$_DEVALLOC`)
2. a mounted device (`SS$_DEVMOUNT`)
3. a device whose profile grants the process no read, write, or control
   access (`SS$_NOPRIV`)
4. a device that another process has a channel to (`SS$_DEVALLOC`), where
   the null device always counts as in use

An allocation is a reference, as section 18.2.1 of the book counts it. The
reference count that `$GETDVI` returns therefore adds 1 for an allocation,
regardless of the class, although the `RefCnt` of the record counts channels
only. Image rundown deallocates the devices that the image allocated in user
mode, and the deletion of a process deallocates everything that the process
allocated. A device that is deallocated when it has no channel left has no
owner. The allocation of a private MOUNT is in executive mode (section 9.2).

**Protection.** Every device has a security profile, as the object rights
block (ORB) of a VMS device provides one. The profile is an owner, a
protection mask of 4 letters per category (R, W, P, L: read, write,
physical, logical), and an ACL, and it is in the `Security` field of the
record. The owner in the profile is separate from `OwnUIC`: assigning a
channel to a terminal records the assigner as the `OwnUIC` of the terminal,
but not as the owner that its protection is checked against. A device
receives its first profile from the *template* of its class
(`corevms/devprofile.go`, `System.templateFor`). The templates are the 11
that VMS has (DISK, TERMINAL, PRINTER, MAILBOX, and the others), and they
are shown and changed as SECURITY_CLASS objects. They supply these profiles:

- A disk receives the owner [SYSTEM] and the protection
  `(S:RWPL,O:RWPL,G:R,W)`.
- A terminal and a printer receive the protection `(S:RWPL,O:RWPL,G,W)`.
- A mailbox receives the UIC of its creator and the protection that was
  given to `$CREMBX`.

At login, the user becomes the owner of the terminal, and logout restores
the profile that the terminal had before. The profiles of the disks and the
templates that have been changed are written to `SYS$SYSTEM:VMS$OBJECTS.DAT`
at each change, and are read before STARTUP.COM runs
(`corevms/objectsfile.go`).

One function checks a profile, `Environment.deviceAccess`
(`corevms/devaccess.go`), which is built on `security.Check`. Every path
therefore performs the same check and raises the same alarms, and a test
lists the callers of the function (`TestNoUncheckedDeviceAccess`). The
callers ask for the following access:

- `$ASSIGN` asks for R, W, or control access to a device that is not
  shareable.
- `$ALLOC` asks for the same access to any device.
- `$QIO` asks per function, from a table beside the driver tables
  (`corevms/qioaccess.go`): a read requires R and a write requires W. This
  check applies to a terminal, a mailbox, and a tape. A physical read or
  write of a terminal requires the `PHY_IO` privilege instead, regardless of
  the profile. Block I/O on a disk is governed by its privileges alone
  (`LOG_IO`, `PHY_IO`), as on VMS 7.1.
- SHOW SECURITY requires R or control access, and SET SECURITY requires
  control access.

**Alarms.** When `deviceAccess` reaches a decision, it asks whether the
decision calls for an alarm (`System.wantsAlarm`, `corevms/devalarm.go`).
The condition and the access are compared with the `ACCESS` settings of SET
AUDIT for the DEVICE class or, while ACL is enabled, with the alarm ACEs of
the profile. An alarm is an OPCOM message from AUDIT$SERVER, of class
SECURITY, with the fields that VMS 7.1 writes (`objectAlarmHead`): the event
and its information (`$ASSIGN`, `$ALLOC`, `$GET_SECURITY`), the process, the
object, and, for a failure, the owner and protection of the object. The
creation and deletion of a mailbox (CREATE, DELETE) and the mounting and
dismounting of a volume (MOUNT) raise alarms of their own. The settings are
the tables in `corevms/audit.go`. SET AUDIT changes them (`auditset.go`),
and they are kept in `SYS$MANAGER:VMS$AUDIT_SERVER.DAT` (`auditfile.go`). A
broadcast, which includes an alarm, never waits at the output queue of a
terminal. A broadcast is therefore dropped at a terminal whose queue already
holds 64 KB (`noticeBacklog`, `corevms/outq.go`), as VMS OPCOM abandons a
terminal when its write times out.

### 8.2 Channels

On VMS, a channel is a *channel control block*, a CCB, in a table in the P1
space of the process, and the channel number is the offset of the CCB in the
table (section 18.1.1 of the book). govax keeps the channels of a process in
Go, as a list of `corevms.channel` records on its `Environment`:

```go
type channel struct {
	Name    string             // the name it was assigned by
	Number  uint16             // 8, 16, 24, ...
	Class   iodev.DeviceClass
	Mode    uint32             // the access mode it was assigned from
	Device  *iodev.Device
	acp     *rms.ACPFile       // a disk file accessed on it, if any
	...
}
```

`$ASSIGN` (`serviceSysAssign`) finds the device and performs two checks.
First, another process must not have allocated the device. Second, if the
device is not shareable, its profile must grant the process read, write, or
control access (section 8.1). `$ASSIGN` then creates the channel:

- The channel number is 8 more than the number of the last channel that this
  process created.
- The access mode is the mode given or the mode of the caller, whichever is
  less privileged.
- The reference count of the device increases by 1.

The number is returned to the program in a word. The mode of a channel
protects it: `$QIO`, `$CANCEL`, and `$DASSGN` from a less privileged mode
than the mode of the channel return `SS$_NOPRIV`. User-mode code therefore
can't use or release a channel that RMS assigned in executive mode.

`$DASSGN` (`releaseChannel`) reverses all of this:

- The pending requests of the channel complete with `SS$_CANCEL`. A
  request that waits at a mailbox, and a read that waits at a terminal,
  complete with `SS$_ABORT`, as VMS 7.1 ends them.
- Its Ctrl/C and Ctrl/Y ASTs are disarmed.
- A disk file that is accessed on it is closed.
- The reference count of the device decreases.
- A temporary mailbox with no channels left is deleted.

Image rundown deassigns every channel that was assigned from user mode
(`deassignUserChannels`). Process deletion deassigns every channel.

### 8.3 `$QIO`

The call has this form:

```text
SYS$QIO [efn] ,chan ,func [,iosb] [,astadr] [,astprm] [,p1] [,p2] [,p3] [,p4] [,p5] [,p6]
```

The low 6 bits of `func` are the *function code* (`IO$_READVBLK`,
`IO$_WRITEVBLK`, `IO$_SETMODE`, and so on), and the bits above them are
*modifiers* (`IO$M_NOECHO`, `IO$M_NOW`, and so on). The meaning of `p1` to
`p6` depends on the function. For a read, `p1` is the buffer and `p2` is its
size. The *I/O status block* (IOSB) is a quadword that receives the outcome:

```text
  word 0   the condition value: how the I/O went
  word 1   the transfer count
  long 1   the device's own information (a terminal read's terminator,
           a mailbox message's sender, ...)
```

The status that `$QIO` itself returns in R0 indicates only whether the
request was *accepted*. A read that reaches the end of a file returns
`SS$_NORMAL` in R0 and `SS$_ENDOFFILE` in the IOSB.

`Environment.queueIO` (`corevms/qio.go`) is the body of both `$QIO` and
`$QIOW`. It follows the order of VMS:

1. It clears the event flag (flag 0 if none is named). A flag that the
   process can't use returns `SS$_ILLEFC` or `SS$_UNASEFC`.
2. It finds the channel. Channel 0 returns `SS$_IVCHAN`. A channel that
   isn't assigned, or that belongs to a more privileged mode, returns
   `SS$_NOPRIV`.
3. It clears the IOSB, if one is named. An IOSB that can't be written
   returns `SS$_ACCVIO`.
4. It looks the function up in the driver of the device. A function that the
   driver lacks returns `SS$_ILLIOFUNC`. It then checks the profile of the
   device and the privileges that the function requires (section 8.1), and a
   refusal returns `SS$_NOPRIV`.
5. It calls the driver function with an `ioRequest`. The request holds the
   channel, the function and modifiers, `p1` to `p6`, the event flag number,
   IOSB, and AST that complete the request, the access mode of the caller,
   the requesting process (`owner`), and the boost that the completion
   carries (section 7.5).

A failure at steps 2 to 5 sets the event flag and returns the error. Nothing
is written to the IOSB and no AST is queued, as the *System Services
Reference Manual* specifies.

**The drivers** are a table, by device class, of tables by function code:

```go
var ioDrivers = map[iodev.DeviceClass]map[uint32]ioFunc{
	iodev.DeviceClassTT:      terminalFunctions,
	iodev.DeviceClassMailbox: mailboxFunctions,
	iodev.DeviceClassDisk:    diskFunctions,
	iodev.DeviceClassTape:    tapeFunctions,
}
```

Section 8.9 describes the tape driver. There is one exception to the table,
in `driverFor`: a device of class mailbox and type 3 is the null device,
which has its own table, `nullFunctions`. To add a function, add a line to
the table of its driver.

A driver function returns one of 4 answers:

```go
type ioFunc func(env *Environment, req *ioRequest) (done ioStatus, reject uint32)
```

- **Done**: `reject` is 0, and `done` holds the contents of the IOSB.
  `queueIO` completes the request at once (section 8.4) and returns
  `SS$_NORMAL`.
- **Rejected**: `reject` is the R0 value of `$QIO`, usually `SS$_ACCVIO` for
  a buffer that the caller can't read or write. A driver checks a buffer
  before it does anything else (`Environment.accessible`, which probes every
  page that the buffer touches, in the mode of the caller). A bad buffer
  therefore consumes no input and writes no output.
- **Pending** (`ioPending`): the driver has kept the request, and completes
  it later. The request is added to the `pendingIO` list of the process, and
  `$QIO` returns `SS$_NORMAL`.
- **Resource wait** (`ioResourceWait`): the request can't start. The cases
  are a write to a full mailbox, a request from a process that has no
  buffered or direct I/O request left, and a terminal transfer that needs
  more bytes than the job has left, each in resource wait mode. Nothing is
  queued. `$QIO` returns `corevms.ErrWait`, so that its XFC is executed
  again when the process next runs (section 7.6), and the request is then
  made again from the start.

Before `$QIO` gives a request to its driver, it checks the I/O limit of the
process and, for a terminal transfer, the byte limit of the job
(`chargeIO`). A request with an AST checks the AST limit too. Section 7.23
describes the quotas and the wait.

### 8.4 Completion

A request completes either during the call or later. In both cases,
`Environment.completeIO` does the work:

1. It counts the operation. It increments the `OpCnt` of the device
   (UCB$L_OPCNT, "Operations completed" in SHOW DEVICE/FULL) and the
   buffered or direct I/O count of the requester (`JPI$_BUFIO`,
   `JPI$_DIRIO`). I/O to a disk, a tape, or the null device is direct, and
   I/O to a terminal or a mailbox is buffered (`corevms/iocount.go`).
   Terminal I/O
   that doesn't go through `$QIO` is counted where it happens, as one
   buffered I/O per line, because VMS would issue a `$QIO` for each such
   line. The following are counted this way:
   - a record that RMS writes
   - a line that DCL reads at its prompt
   - each line that is written by DCL or by a command that govax implements
     in Go (through `PutOutput` for a session, and in
     `console.TerminalOutput` for the single-user console)
   - the Ctrl/T line, when it is shown
   - each terminal that a `$BRKTHRU` reaches
2. It removes the request from the pending list of the requester.
3. It writes the IOSB: the low word of the status, the count, and the device
   longword.
4. It sets the event flag, and reports the flag to the scheduler with the
   boost of the request.
5. It queues the AST, if one was named, in the mode from which the request
   was made.
6. It reports the event, so that a requester that is waiting for it becomes
   computable at once (section 7.6).

All of that belongs to the **requester**, which isn't always the process
that the CPU is running. A write to a mailbox completes the read that
another process has waiting. When the scheduler examines the terminal, it
completes a read regardless of which process is current. The IOSB is
therefore written through the page tables of the requester when the
requester isn't current (`storeOwn`, with `StoreIn` of the `vm` package,
section 5.3), and the event flag and the AST queue are Go state that belongs
to the requester.

**`$QIOW`** is `$QIO` followed by a wait in LEF until the request is done. A
request that is done during the call returns at once. A request that is left
pending waits as every govax service waits (section 7.6): the service
returns `ErrWait`, and its XFC is executed again until the driver completes
the request. An AST routine can issue a `$QIOW` of its own while another
`$QIOW` is waiting beneath it. The waits are therefore a stack on the
`Environment`. Each entry holds the request and the frame pointer of the
`SYS$QIOW` call that it belongs to, and a call that is executed again finds
its own entry by its FP. `$SYNCH` waits for a flag and an IOSB together, for
a program that used `$QIO` and waits later.

**`$CANCEL`** completes every request that is pending on a channel, each
with its IOSB, flag, and AST, and disarms the attention ASTs of the
channel. The status is `SS$_CANCEL`. For a read or a write that waits at
a mailbox it is `SS$_ABORT`: the System Services manual gives a request
that is in progress that status, and VMS 7.1 ended a waiting mailbox
request with it. A read that waits at a terminal ends with `SS$_ABORT`
too. Its buffer holds what was typed before the cancel, the IOSB
counts those characters, and there is no terminator. The terminal
driver ends the row that the prompt and the typed characters are on, so
the next output starts on a new row. A cancelled request is marked, and
the driver that holds it drops it the next time that the driver
examines it.

The following output, measured on govax, shows all of this. The program does
the following:

- It writes a line with `$QIOW`, and another with `$QIO` and an AST.
- It reads a line with a prompt.
- It reads the null device.
- It requests a function that no driver has (63).
- It passes a message through a mailbox that it creates.

Each line of the report that the program writes shows R0 and the 3 fields of
the IOSB:

```text
channel to TT: 8
Hello from $QIOW
$QIOW write: R0 00000001, IOSB status 00000001 count 16 info 00000000
Hello from $QIO
AST ran, astprm 00001234
$QIO returned 00000001
$QIO write: R0 00000001, IOSB status 00000001 count 15 info 00000000
Name? $QIOW read: R0 00000001, IOSB status 00000001 count 5 info 0001000D
read WORLD
NL: read: R0 00000001, IOSB status 00000870 count 0 info 00000000
bad function: R0 000000F4, IOSB status 00000000 count 0 info 00000000
MBX read: R0 00000001, IOSB status 00000001 count 14 info 00000301
```

The `$QIO` write was done during the call. Its user-mode AST was therefore
already queued when the XFC finished, and the engine delivered it at the
next instruction boundary (section 7.7). That is why "AST ran" appears
before the line that the program printed after `$QIO` returned. The
information longword of the read holds its terminator, a carriage return
(`0D`), and the size of the terminator, 1. `870` is `SS$_ENDOFFILE`, the
answer of the null device to every read. Function 63 was refused in R0
(`F4`, `SS$_ILLIOFUNC`), so the IOSB is as step 3 left it, cleared. The
longword of the mailbox read is the PID of the sender, process 1. (The reply
`WORLD` came from a script, so nothing echoed it, and the report follows the
prompt on the same line.)

### 8.5 The drivers

#### The terminal

The terminal driver (`corevms/ttdriver.go`) serves two kinds of terminal.
Every read of either kind goes through the buffer and the queue of reads
that the processes at the terminal share (section 7.12).

- A **driven** terminal receives each key as it is typed, and govax is the
  whole terminal driver for it. govax echoes, edits, and recalls, as the VMS
  terminal driver does, and it sends the output of the terminal through a
  queue of its own. "Driven terminals" below describes this kind. The
  console is a driven terminal when it is at a host terminal, in single-user
  govax and in a multiuser system (section 8.8). Every terminal at which a
  user logs in is one too.
- A **host-edited** terminal receives whole lines that something else has
  already edited, or that nothing edits. The console is a host-edited
  terminal when its input isn't a terminal (a pipe or a file). It is also
  one for a one-shot command whose output isn't the terminal. In that case,
  the terminal driver of the host edits the lines (section 8.8).

**Reads** use `IO$_READVBLK`, its logical, physical, and read-all forms, or
`IO$_READPROMPT`, which first writes the prompt that `p5` and `p6` describe.
A read collects characters into the buffer at `p1` until one of the
following happens:

- A *terminator* arrives. By default, a terminator is any control character
  except backspace, tab, line feed, vertical tab, and form feed, which in
  practice means Return or Ctrl/Z. `p4` can supply a different mask.
- The buffer is full.
- The input ends (`SS$_ENDOFFILE`).

The host delivers a line that ends in a newline where a terminal would send
Return, so a newline (or a `\r\n` pair) is read as one carriage return. The
terminator isn't included in the transfer count. It is stored after the data
when the buffer has room, and it is reported in the second longword of the
IOSB: the character in the low word, and its size in the high word.
`IO$M_CVTLOW` converts lowercase letters to uppercase as they are stored,
and `IO$M_PURGE` discards the type-ahead.

A read whose line hasn't arrived doesn't wait in `$QIO`. It joins the queue
of the terminal as a pending request, and the program continues (section
7.12). The scheduler completes the read when its turn and its line have both
come (`serviceTerminal`), regardless of which process is running at that
time.

**Writes** (`IO$_WRITEVBLK` and its forms) send `p2` bytes from `p1`. `p4`
is the *carriage control*. It is either a FORTRAN carriage control character
in its low byte, or a *prefix* byte and a *postfix* byte in its upper 2
bytes. The FORTRAN characters are `' '` (a line), `'0'` (a line after a
blank line), `'1'` (a new page), `'+'` (overprinting), and `'$'` (a prompt,
which leaves the cursor at its end). A prefix or postfix byte is a count of
line feeds or a control character, as in the records of an RMS print file. A
`p4` of 0 means that the data contains its own carriage returns and line
feeds, and the data is sent unchanged.

The VMS convention for a line is a line feed before the text and a carriage
return after it, which leaves the cursor at the start of the line just
written. The govax terminal is written one line at a time, each line
followed by a newline, which leaves the cursor at the start of the *next*
line. RMS records, DCL output, and the tools of the host are all written
that way. The driver therefore doesn't send the VMS characters unchanged. It
translates the carriage control into lines (`terminalText`, which applies
the RMS rule for print files, `rms.PrintTerminalText`):

- The first line feed of a prefix is the newline that has already been
  written.
- The carriage return of a postfix is the newline of the line itself.
- A line with nothing after it is *open*, and the next line that is written
  starts with a newline to end it.

Whether the line is open is recorded for each process
(`rms.FileTable.LineOpen`). The record is shared with the terminal output of
RMS, and a read clears it, because the reply that is typed ends the line. As
a result, a `$QIO` line, a LIB$PUT_OUTPUT line, a FORTRAN `$` prompt, and
the reply to it appear on the screen as they would on VMS. Raw output from a
program leaves the line open unless the output ends in a line feed.

**Characteristics.** `IO$_SENSEMODE` returns the class, type, page width,
characteristics (`TT$M_` bits), and page length of the terminal in a buffer
of 8 or 12 bytes, and `IO$_SETMODE` sets them. They are stored in the
`DevType`, `DevBufSize`, `DevDepend`, and `DevDepend2` fields of the device
record, where VMS keeps them in the UCB, so `$GETDVI` and SHOW DEVICE see a
change. These are the *current* characteristics of the terminal. VMS keeps a
second, *permanent* set, which `IO$_SENSECHAR` returns and `IO$_SETCHAR`
sets. `IO$_SETCHAR` sets the current set too, and it requires LOG_IO or
PHY_IO. govax keeps the permanent set in the `Permanent` field of the
record, and copies it from the current set before the current set first
changes. When a session ends, the current set of its terminal returns to the
permanent set, so the changes that a user made for a session are gone at the
next login. With `IO$M_TYPEAHDCNT`, sense mode returns the number of
characters in the type-ahead. `IO$_SETMODE!IO$M_CTRLCAST` and `CTRLYAST` arm
a one-shot Ctrl/C or Ctrl/Y AST (section 7.13).

**The limits of a host-edited terminal.** govax doesn't own the terminal of
the host. In the ordinary mode of that terminal, the host has already edited
and echoed a line before govax sees it. `IO$M_NOECHO` therefore can't hide
what is typed, and the modifiers for escape sequences, line editing, Ctrl/O,
broadcast, and associated mailboxes succeed and do nothing. `IO$M_TIMED`
with a limit of 0 seconds reads only the type-ahead (the usual "anything
there?" poll). A longer limit applies to the whole read, not to the time
between keys as on VMS, because govax sees nothing until the host ends the
line. At the deadline, the read returns what has arrived, with
`SS$_TIMEOUT`.

#### Driven terminals

A terminal is driven when its `Line` also has a `SetKeys` method (the
`KeyLine` interface, `corevms/driven.go`). The line calls the function that
it receives through `SetKeys` with each run of keys, on the goroutine of the
line. `NewTerminalOn` then attaches a driver to the Terminal
(`drivenState`). The lock of the driver covers what the goroutine of the
line and the machine both use: the type-ahead, the editor of the read that
is being typed, and the lines that are finished but not yet read. The queue
of reads belongs to the machine alone, and the scheduler serves it as it
does for any terminal (section 7.12).

**The editor** is `internal/ttline`, a leaf package that knows nothing of
terminals, goroutines, or I/O. `ttline.New` starts a line from the
parameters of a read (`Params`):

- the prompt
- the largest number of characters that the buffer can hold
- the terminators (the default set, or the mask of the read)
- echo
- line editing
- insert or overstrike mode
- escape sequences
- uppercase conversion
- the width, and the column in which the prompt starts
- a recall list

Each call of `Key` returns the bytes to echo and whether the line has ended.
`Result` then returns the line, its terminator (a character, or a whole
escape sequence), and the reason that it ended.

When line editing is on, the editing keys are those of the *OpenVMS User's
Manual*: Ctrl/A, Ctrl/B, Ctrl/D, Ctrl/E, Ctrl/F, Ctrl/H, Ctrl/J, Ctrl/R,
Ctrl/U, Ctrl/V, Ctrl/X, DEL, the arrows, and F12 to F14. Only Return,
Ctrl/Z, and an escape sequence that isn't an editing key end the line, and
other control keys are ignored. When line editing is off (or in a read with
`IO$M_NOECHO` or `IO$M_NOFILTR`), DEL, Ctrl/U, Ctrl/R, and Ctrl/X edit, and
every other key is data or a terminator. With `IO$M_NOFILTR`, DEL, Ctrl/U,
and Ctrl/R are data too.

The editor keeps a picture of the line as it appears on the screen, row by
row, so that it can move the cursor with backspaces and redraw the rest of a
row after an insert. As on VMS, once a line wraps onto a new row, the cursor
never returns to the row above. Every byte that the editor echoes comes from
one table (`echo.go`). The table was matched to what VMS V7.1 sent to a
VT100 in a probe of a real console session (`testdata/tt143`, replayed by
`corevms/probe143_test.go`):

- DEL is echoed as BS SPACE BS.
- An insert rewrites the rest of the row, then sends `ESC [K` and the
  backspaces that return the cursor.
- Ctrl/U and Ctrl/R redraw the line in place.
- Ctrl/Z is echoed as ` Exit ` in reverse video.

**A read on a driven terminal.** When a read reaches the head of the queue
of its terminal, a host-edited terminal writes the prompt of the read. At
that point, the driver of a driven terminal *arms* the editor with the
parameters of the read, cancels Ctrl/O, and passes the type-ahead to the
editor first. From then on, each key that the line pushes goes to the
editor. When the line ends, the finished line goes to the place where the
read paths already look for one:

- For a line read (LIB$GET_INPUT, DCL), the finished line goes into the
  input bytes of the terminal, as the line and a newline, or as Ctrl/Z, so
  those paths are unchanged.
- For a `$QIO` read, and for the RMS `$GET` service (a *record read*,
  `Environment.ReadTerminalRecord`), the finished line goes to the request
  itself, because its terminator can be a whole escape sequence. The IOSB
  holds the first character of the terminator and its size, or the status
  `SS$_BADESCAPE` or `SS$_PARTESCAPE`.

The editor drops an escape sequence that isn't an editing key (PF1, for
example) unless the read asked for escape sequences (`IO$M_ESCAPE`, SET
TERMINAL/ESCAPE) or is a DCL read. The VMS driver does the same. The
modifiers become parameters of the editor (`IO$M_NOECHO`, `TRMNOECHO`,
`NOFILTR`, `ESCAPE`, `CVTLOW`, a terminator mask, `IO$_TTYREADALL`).
`IO$M_PURGE` empties the type-ahead when the read is armed, and `IO$M_TIMED`
limits the time between keys.

An *item-list read*, `IO$_READVBLK!IO$M_EXTEND` (`corevms/ttitemlist.go`),
specifies the same things through a list of `$TRMDEF` items instead of
modifiers and arguments: the bits of TRM$_MODIFIERS, TRM$_PROMPT, TRM$_TERM,
and TRM$_TIMEOUT. It also has 3 things of its own:

- TRM$_INISTRNG, the starting text of the line
- TRM$_ESCTRMOVR, room in the buffer that is reserved for an escape sequence
  that ends the read
- the modifiers NOEDIT and NORECALL

TRM$_INIOFFSET counts from 1. A value of 0 echoes the prompt and the whole
starting text. A value of n echoes the text from its nth character and no
prompt, because the program has put the rest on the screen itself. A
starting text that fills the buffer ends the read at once. The terminator
set of a read (TRM$_TERM) is the whole set: when line editing is on, a
Return that isn't in the set is data, and it is echoed as a new line. Both
kinds of read become one description (`qioRead`) and are carried out in the
same way. The IOSB of an item-list read adds a status byte (all ones, except
where it has something to report) and, in its last byte, the distance of the
cursor from the end of the line (`extendedBytes`).

With TRM$_EDITMODE set to TRM$K_EM_RDVERIFY, the read is a field of a form
instead (`ttline/verify.go`). TRM$_INISTRNG is the field. TRM$_PICSTRNG is a
mask of character classes for each position (0 for a marker, a position that
the user can't type in). TRM$_INIOFFSET is the position where typing starts
(the end of the field when the list doesn't specify it), and the field up to
that position is shown. Each key is checked as it is typed:

- A key that passes is stored and echoed, and the cursor moves on, over
  markers.
- A key that fails, or any key once the field is full, ends the read as its
  terminator, without being echoed. The last byte of the IOSB is the index
  of the cursor in the field.

ESC is a key that fails, unless the read accepts escape sequences. In that
case, the arrow keys can move the cursor: Right moves past the last position
to the end of the field before it can end the read. A position of class ANY
accepts Tab as data. A Return that is typed at such a position neither ends
the read nor is stored: it is echoed as a new line, and it sends the cursor
back to the first position of the field. Fields are left-justified or
right-justified, can end when they fill (AUTO_TAB), and accept DELETE, the
arrows, and the insert mode of Ctrl/A as their modifiers allow. A
right-justified field accepts neither the arrows nor Ctrl/A, and the index
that its IOSB reports is that of its last position, unless a character typed
into the full field ended the read. When the arrows or Ctrl/A were allowed,
the status byte indicates whether AUTO_TAB filled the field and the mode in
which the read ended. A write that breaks through ends a read-verify read
with SS$_OPINCOMPL.

A line read by a process can carry a time limit of the same kind as
`IO$M_TIMED` (the DCL command READ/TIME_OUT). When the time runs out, the
reader ends the edit, keeps the line as far as it was typed, and ends the
row with CR LF. A hang-up ends the line reads (as the end of the input) and
the `$QIO` reads (with `SS$_HANGUP`). DCL reads supply the editor with the
recall buffer of the session (`internal/dclshell/recall.go`), and with the
text of RECALL as the start of the line. Every other read recalls the last
line of the terminal, as the VMS driver does.

**Keys that act at once**, whether a read is armed or not, never reach the
editor. Ctrl/C and Ctrl/Y are offered as interrupts (section 7.13). An
interrupt that is taken echoes Interrupt, empties the type-ahead, resets
Ctrl/S and Ctrl/O, and completes the `$QIO` reads with `SS$_CONTROLC` or
`SS$_CONTROLY`. The notice, Interrupt (or Output off for Ctrl/O), has a row
of its own and a blank row after it. The reason is that VMS writes a record
as a line feed, the text, and a carriage return, so the next record or
prompt after a notice starts one row down. govax ends its lines with CR LF
instead, so it ends the notice with CR LF and *owes* the blank row
(`blankOwed`): the next formatted write, or the next prompt that isn't the
prompt of a record read, writes the blank row first. A notice starts with CR
LF when the cursor isn't at the left margin. At the margin, it starts with
the carriage return that a read left owed (`crOwed`: a line read that Return
ended, or a timed read that ran out there), or with nothing.

The other keys act as follows:

- Ctrl/O turns output off and on. It does nothing while a read waits,
  because the read has already cancelled Ctrl/O.
- Ctrl/S and Ctrl/Q hold and release output (with TTSYNC).
- Ctrl/T goes to the status hook when DCL has SET CONTROL=T.
- Ctrl/X empties the type-ahead before the editor sees it.

Any other key that arrives when no read is armed goes into the type-ahead.
The type-ahead holds 4,096 characters, which is more than the VMS type-ahead
holds. A key that finds the type-ahead full is dropped with a bell, and the
next `$QIO` read returns `SS$_DATAOVERUN`.

**The output queue** (`corevms/outq.go`). Everything that a driven terminal
sends, echo and writes alike, goes into one queue. A goroutine drains the
queue to the line, outside the lock of the driver, so a slow line never
stops the machine. Writes are formatted as they are queued:

- A newline becomes CR LF.
- A tab becomes spaces to the next stop of 8 columns, unless the terminal
  has MECHTAB.
- A form feed becomes line feeds to the top of the next page, unless the
  terminal has MECHFORM (SET TERMINAL/FORM).
- A character past the width starts a new row, when the terminal has WRAP.

A write isn't formatted when it has `IO$M_NOFORMAT` or the terminal is
PASTHRU.

A write that ends a line with its own newline (the end of a record, as RMS,
DCL, and the carriage control described above write it) sends the carriage
return and *owes* the line feed (`lfOwed`). The line feed goes first with
the next output, in the way that the VMS sequence "line feed, text, carriage
return" sends the line feed of the next record. The last line of LOGOUT
therefore leaves the cursor on its row, as it does on VMS, and the output
that comes next starts there with its own line feed. A line that is given
back to the console dialog (section 7.18) drops the owed line feed, and a
hang-up sends it.

The driver keeps the column of the cursor across writes and echo, so that
the prompt of a read knows where it starts. It also keeps the row of the
cursor on the page, which it counts by every line feed that is sent. That
count is how a form feed knows the number of line feeds that reach the end
of the page. The column counts characters, not cursor movements: an escape
sequence uses no column, but the driver doesn't follow a sequence that moves
the cursor (`ESC [5;1H`). A full-screen program that addresses its rows
therefore writes them unformatted, as the EDT screen does
(`Environment.WriteOutputRaw`). Otherwise the driver would wrap a row where
it believes column 80 to be.

Once a read has a key in its line, a write waits until the read ends, as
section 19.4 of the book describes, unless the write breaks through
(`IO$M_BREAKTHRU`) or the read echoes nothing. How the write waits depends
on the writer:

- A `$QIO` write stays pending in the queue of writes of the terminal.
- The RMS `$PUT` service, LIB$PUT_OUTPUT, DECC$PRINTF, and EXE$WRITE wait in
  LEF.
- The write of a writer that can't wait is held in the driver until the read
  ends.

A writer also waits while the queue holds more than 4,096 bytes, until the
queue drains below 1,024 bytes. Ctrl/S stops the drain, including the echo,
and Ctrl/Q starts it again. Ctrl/O discards queued and later writes, but not
the echo, until another Ctrl/O, the next read, a write with `IO$M_CANCTRLO`,
or an interrupt.

**Characteristics** (`corevms/termchars.go`). A driven terminal reads its
device record when a read is armed and at each write, so a SET TERMINAL
takes effect at the next read or write. The terminal obeys NOECHO,
LINE_EDITING, INSERT, NOTYPE_AHEAD, the width, WRAP, LOWERCASE, MECHTAB,
MECHFORM, TTSYNC, ESCAPE, and PASTHRU. A new driven terminal has the
characteristics of the SHOW TERMINAL example in the *OpenVMS User's Manual*:
a VT100 of 80 by 24, unless its line reports a size. A line that reports a
new size (a resized window) sets the width and page length again, which VMS
has no way to do. A login starts from those characteristics, as if SET
TERMINAL/INQUIRE had asked the terminal what it is. The exception is a unit
whose permanent set has been changed (SET TERMINAL/PERMANENT): a login there
starts from the permanent set, with the type, the size, and the display
characteristics of the inquiry laid over it. The login of process 1 in
single-user govax performs the same inquiry of the console, whose record the
DEFINE/DEVICE command in STARTUP.COM created as 80 by 24. SET
TERMINAL/INQUIRE repeats the inquiry. Because govax is the terminal driver,
it doesn't send the terminal an escape sequence and read the reply. Instead
it asks the line, which knows the size of its window.

#### A Go program at a driven terminal: EDT

EDT, the editor, isn't a VAX image. It is Go code (`internal/edt`), which
the EDIT command runs on the goroutine of the command interpreter of the
process (section 7.11). EDT knows nothing of the machine, DCL, or RMS: the
command (`dclcmd/edt.go`) supplies it with a `Terminal` and a `FileSystem`.
Even so, a user at a terminal sees what EDT on VMS shows, key by key, so the
terminal of EDT has to behave as the terminal driver behaves for a VAX
program. The interpreter supplies such a command with a `dclcmd.CommandIO`
(`dclshell/commandio.go`). The functions of the `CommandIO` go through the
terminal of the process, its queue of reads, and its output queue, as the
I/O of any program does.

**Lines.** In line mode, EDT reads a line at its `*` prompt as LIB$GET_INPUT
reads one. The read is a synchronous read in the queue of the terminal, and
it is armed when its turn comes. The editor (`ttline`) echoes and edits what
is typed.

**Keys.** On the screen, EDT on VMS reads one key at a time, with no echo,
with nothing filtered, and with an escape sequence taken whole.
`Environment.ReadTerminalKey` (`corevms/keyread.go`) is such a read. It
joins the queue of the terminal as a line read does. When it is armed, its
parameters ask the editor for one key (`ttline.Params.Key`), and the first
key that is typed ends the read:

- A character is returned as the one character of the line.
- A control character (DEL among them) is returned as the terminator.
- An escape sequence is returned whole, as the terminator.

The key comes back as its bytes, so EDT matches `ESC O P` (PF1) as it would
match `a`. Ctrl/C, Ctrl/Y, Ctrl/O, Ctrl/S, Ctrl/Q, and Ctrl/T remain with
the driver, as for any read. EDT handles Ctrl/C itself
(`Terminal.SetCommandCtrlC`), and the driver then echoes ` Cancel ` instead
of ` Interrupt `, as the VMS driver did for EDT.

A key that hasn't been typed can't hold the CPU. The read returns `ErrWait`,
and the goroutine of the interpreter hands the CPU back to the engine
(`readSessionCommandIO`), as the read of a VAX program would wait in the
scheduler. The goroutine waits until the key is there (`TerminalReadReady`),
or until a Ctrl/Y, a Ctrl/C that EDT took, or a hang-up. Meanwhile the other
processes run. A Ctrl/Y pauses EDT in its read, the terminal passes to DCL,
and `CONTINUE` returns to the read.

**Writes.** The EDT screen moves the cursor with escape sequences, which the
column of the driver doesn't follow. If the rows of the screen were
formatted, the driver would wrap a row where it believes column 80 to be.
The screen is therefore written unformatted (`Environment.WriteOutputRaw`),
as a write with `IO$M_NOFORMAT` is. The output of line mode is formatted as
other output is, with a newline becoming CR LF.

**Only a driven terminal reads keys.** `Environment.KeyReads` is true only
for a terminal that govax drives. At a host-edited console (a pipe, a file),
EDT has no keys to read. It then reads a line and uses the first character
of the line as the key, and it keeps the rest of the line as type-ahead.

**The size.** The screen is as large as the width and page length in the
device record of the terminal. A line that reports a new size (a resized
window, a window-change request from an SSH client) sets them again (see
Characteristics above). EDT measures the terminal each time it draws the
screen, so it follows a resize at the next key.

#### The null device

`NLA0:` (`corevms/nulldriver.go`) is the VMS bit bucket. Its functions
behave as follows:

- A read returns `SS$_ENDOFFILE` at once and leaves the buffer untouched.
- A write requires a readable buffer, discards the data, and reports a
  transfer count of 0, as on VMS 7.1.
- Set mode and end of file succeed and do nothing.
- Sense mode returns `SS$_ILLIOFUNC`, again as on VMS 7.1.

I/O to the null device counts as direct I/O. Any number of processes can
have it assigned, and it is the natural SYS$INPUT and SYS$OUTPUT for a
process that has nothing to communicate with.

#### Mailboxes

A mailbox (`corevms/mailbox.go`, with its driver in `mbxdriver.go`) holds
whole messages, not a stream of bytes, and pairs readers with writers:

- A **write** that arrives when a read is waiting passes its message
  directly to that read, and both complete. Otherwise the message is queued,
  and the write stays pending until a read receives the message, so that the
  writer learns that its message arrived. With `IO$M_NOW`, the write
  completes at once.
- A **read** receives the oldest message, and completes both itself and the
  write of that message, if the write was waiting. When nothing is queued,
  the read stays pending until a write arrives. With `IO$M_NOW`, it
  completes at once with `SS$_ENDOFFILE`.

The IOSB of a read holds the length of the message and the PID of the
writer. The IOSB of a write holds the length and the PID of the reader, or 0
for an `IO$M_NOW` write, which finishes before any process reads it (as on
VMS 7.3). `IO$_WRITEOF` sends an end-of-file message, which a read receives
as `SS$_ENDOFFILE`. A message that is longer than the largest message of the
mailbox returns `SS$_MBTOOSML`, and so does a read whose buffer is larger
than that size. A read into a buffer that is shorter than the message
returns `SS$_BUFFEROVF` and loses the rest. A write that exceeds the buffer
quota of the mailbox waits for room in RWMBX (the resource wait of section
8.3). If the process has turned resource wait mode off, or the write
specifies `IO$M_NORSWAIT`, the write returns `SS$_MBFULL` instead. A read
requires read access under the protection mask of the mailbox, and a write
requires write access (`SS$_NOPRIV` otherwise). The messages that the system
itself sends, such as a termination message or a reply from OPCOM, aren't
checked.

A program that prefers to be notified instead of waiting arms an *attention
AST* with `IO$_SETMODE`:

- `IO$M_READATTN` for a message that no read is waiting for
- `IO$M_WRTATTN` for a read that waits on an empty mailbox
- `IO$M_MB_ROOM_NOTIFY` for room that becomes available

Each AST is delivered once, and it is delivered at once if its event has
already happened.

#### Disks

A program can read a file without RMS, block by block, through the disk
driver (`corevms/diskdriver.go`). The steps are as follows:

1. `$ASSIGN` a channel to the disk.
2. Issue `IO$_ACCESS!IO$M_ACCESS` with a *file information block* (FIB) that
   names the file by its file ID, or by the ID of a directory and a name in
   `p2`.
3. Use `IO$_READVBLK` and `IO$_WRITEVBLK` to move the *virtual* blocks of
   the file (block 1 is its first) into and out of the buffer at `p1`. `p3`
   is the first block, and `p2` is the byte count.
4. Issue `IO$_DEACCESS`, or `$DASSGN` the channel.

`IO$_CREATE`, `IO$_DELETE`, and `IO$_MODIFY` (which extends a file or writes
its attributes) use the same FIB. Every function can read or write an
*attribute list* in `p5` (the record attributes, dates, protection, and
other attributes of the file, `diskattr.go`). `IO$_ACPCONTROL` carries the
disk quota functions (section 9.14). On VMS, these are the functions of the
*ancillary control process* of the disk, the file system that runs beside
the driver. In govax, they are calls to the ACP routines of
`rms.MountTable`, which use `ods2` (section 9), and a table (`acpStatuses`)
converts the ods2 errors to `SS$_` statuses. The file that is accessed is
kept on the channel (`channel.acp`). It is shared with the RMS opens of the
same file under the same sharing rules, so an access with FIB$M_WRITE by one
program conflicts with an RMS `$OPEN` by another, as it would on VMS
(`SS$_ACCONFLICT`).

`IO$_READLBLK` and `IO$_WRITELBLK` move the *logical* blocks of the volume,
which are numbered from 0 across the whole disk and involve no files.
`IO$_READPBLK` and `IO$_WRITEPBLK` move its *physical* blocks, which have
the same numbers on the MSCP disks that govax emulates (`disklogical.go`).
Bypassing the file system requires a privilege, which `$QIO` checks before
anything else: LOG_IO or PHY_IO for logical I/O, and PHY_IO for physical
I/O.

Every disk request completes during the call. The volume is a host file, and
a read of it never waits for anything during which govax could do other
work. The disk must be mounted, because govax has the blocks of a disk only
through its mounted container.

### 8.6 Direct paths to the console

The console lies beneath VMS, and the microkernel (section 11) reaches it in
3 ways that a VMS program never uses.

**XFCs.** XFC is opcode `FC`, which the VAX architecture reserved for a
customer's own microcode. In govax, XFC is the instruction through which VAX
code calls Go, and its selector byte chooses the operation (`cpu/xfc.go`,
section 4.1, and section 10 for the other selectors). The console has 4 of
the selectors:

| Selector | Name | What it does |
| --- | --- | --- |
| 1 | `XFC$CONSOLE_WRITE` | write the low byte of R0 to the terminal |
| 2 | `XFC$CONSOLE_READ` | read one byte from the terminal into the low byte of R0 |
| 3 | `XFC$CONSOLE_CMD` | run the counted string that R0 addresses as a console command line; R0 is 0 if it succeeded |
| 4 | `XFC$CONSOLE_PUT` | write the string that the descriptor at R0 describes, in one write |

These selectors go to the machine (`machine/services.go`), which writes to
and reads from the streams of the console itself, not through a device or a
channel. They work in any mode, and access to the string is checked in the
current mode. That is the rule of a single-user console, where the user of
the console is the user of the host. In a multiuser system, the console is
the terminal of the operator (or the log of a headless system), and its
command line runs as process 1, the job controller, with every privilege.
There the machine is a `cpu.ConsoleGuard` whose `ConsoleClosed` method
returns true once process 1 is the job controller, and the engine refuses
the selectors as follows (`Engine.consoleRefusal` in `cpu/xfc.go`):

- `XFC$CONSOLE_CMD` takes the privileged-instruction fault in every mode.
- The other 3 console selectors and the 2 halt selectors take that
  fault in every mode except kernel, as HALT does.
- `XFC$VMR` and `XFC$VMW` do too, because they would tell a program where
  system space lies in physical memory.

A process sees `SS$_OPCDEC`. The console output of the microkernel,
`exe$put_one` in `kernel.asm`, is one `XFC$CONSOLE_PUT` per string.

**The console terminal's registers.** The VAX architecture defines a console
terminal that is reached through 4 processor registers: RXCS and RXDB to
receive, and TXCS and TXDB to transmit. Each direction has an interrupt
(`EXC$CONREAD` and `EXC$CONWRITE`, at IPL 20). govax implements the
registers (`cpu/procreg.go`):

- An `MTPR` to TXDB writes the character to the console at once.
- The ready bit of TXCS is always set, and the transmit interrupt is raised
  if TXCS enables it.
- An `MFPR` of RXDB reads a byte from the console input at that moment.

The receive interrupt exists (`Engine.DeliverConsoleByte`), but nothing
raises it: the processes read input from the shared terminal (section 7.12),
and input is never pushed at the CPU. The microkernel nevertheless enables
the RXCS interrupt and has a handler for it, `exe$rx`, which never runs. Its
transmit handler only dismisses the interrupt.

**CHMK.** The microkernel has system calls of its own, which are older than
the VMS system services of govax. They are `CHMK #n` with a table of 8
routines (`exe$table`): write a byte (an XFC), halt, read a byte (RXDB), the
read, write, open, and close routines of the C library, and quit. No VMS
program calls them.

### 8.7 SYS$INPUT, SYS$OUTPUT, and the process-permanent files

A VMS program that writes a line with LIB$PUT_OUTPUT doesn't name a device.
It writes to SYS$OUTPUT, regardless of what that name leads to. On VMS,
LOGINOUT opens the SYS$INPUT, SYS$OUTPUT, SYS$ERROR, and SYS$COMMAND of a
process as *process-permanent files*. These are files that RMS opens for the
process, not for an image, and that stay open from one image to the next
until the process ends (section 6.6 of the *Guide to OpenVMS File
Applications*). DCL opens more of them: a command procedure, the `/OUTPUT`
file of the procedure, and the files that the OPEN command opens.

govax does the same. The RMS file table of each process holds a table of
entries (`rms/ppf.go`, `rms.PermanentEntry`). Each entry is one open stream
(the terminal, a volume file, a mailbox, or the null device), with one
position and the access of the open that created it. A logical name leads to
an entry through an equivalence string of a special form: an escape
character, a zero byte, the *internal file index* (IFI) of the entry as a
word, and then the name of the device (`lnm/ppf.go`):

```text
  1B 00 01 81 "_GOVAX$TTA0:"      IFI ^X8101: the terminal
```

`$TRNLNM` returns the whole string, and SHOW LOGICAL shows only the device
name. Process startup (`corevms/ppfstart.go`) opens the entries. For process
1, it opens the terminal (`OpenTerminalFiles`): SYS$INPUT and SYS$COMMAND
share one entry, SYS$OUTPUT and SYS$ERROR share another, and the names are
defined in executive mode with the CONCEALED and TERMINAL attributes. For a
created process, it opens what the creator named, each a terminal, a mailbox
or NL:, or a file. Each is opened as an entry that belongs to the new
process, and TT is defined as the device that its SYS$INPUT names.

When an image issues `$OPEN` for SYS$OUTPUT, nothing is opened. The image
receives an IFI that is marked *indirect*, and every `$GET` and `$PUT`
through that IFI works on the one stream of the entry (`rms/ppfaccess.go`,
section 9). Image rundown ends the indirect accesses and closes none of the
entries, so the next image finds them as they were.

**The destination of a line.** LIB$PUT_OUTPUT is `Environment.PutOutput`
(`corevms/recdevice.go`), and its action depends on the translation of
SYS$OUTPUT:

| SYS$OUTPUT leads to | The line goes |
| --- | --- |
| a process-permanent file (the usual case) | through the entry: the terminal, the `/OUTPUT` file of a procedure, the log of a subprocess, a mailbox (the write waits until it is read), or NL: |
| a mailbox or NL: that DCL named for the image alone (`DEFINE/USER SYS$OUTPUT MBA3:`) | through a stream that the process keeps open in executive mode, as RMS would |
| a file that DCL named for the image alone (`DEFINE/USER SYS$OUTPUT X.LIS`) | into that file, created at the first line, held open by the image and closed at its rundown (`corevms/outfile.go`) |
| nothing that can be written | the terminal, as a line |

The message of a condition goes where `$PUTMSG` sends it: to SYS$ERROR and,
if it is different, to SYS$OUTPUT (`corevms/msgout.go`). LIB$GET_INPUT reads
the entry of SYS$INPUT in the same way. For a command procedure, that entry
supplies the data lines of the procedure.

### 8.8 The host side

Everything that a session at the console shows and reads passes through
`cmd/govax`. A session over SSH or from a browser has a line of its own
(sections 7.19 and 7.20).

**Input at a terminal.** The terminal of the host is the line of the
console, and it is a driven line (section 8.5, `hostKeyLine` in
`cmd/govax/hostkeyline.go`), whenever govax is started at a terminal: as the
console of a multiuser system, as the console of single-user govax, and for
a one-shot command whose output is also the terminal. The terminal is raw
for the whole session. Its output processing is off as well, because the
driver sends the carriage return of each line itself. Before the terminal is
made raw, `vmsTerminalMode` (`cmd/govax/terminal_unix.go`) sets its control
characters to the VMS ones (Ctrl/C, Ctrl/Y, and Ctrl/Z) and turns off the
characters that would suspend govax. A host program to which the terminal is
lent (EDIT/HOST, SPAWN/HOST) receives the terminal as govax found it, in the
ordinary mode of the host.

One goroutine, the pump of the line, reads the keys for the whole life of
govax. It waits with select(2), which consumes nothing, so that it can stop
while a host program has the terminal. It hands each run of keys to the
driver, which edits and echoes them at once under the lock of the terminal,
whether or not the machine is running. A Windows console is set once to raw
input with VT processing (`cmd/govax/terminal_windows.go`), because a
console read that is already waiting keeps the mode in which it began. The
Windows reader waits with `WaitForMultipleObjects`, then reads key events
and converts them to the bytes of a Unix terminal (`consolekeys.go`), so
that the driver sees one kind of terminal.

In single-user govax, process 1 is the DCL of the console. Its reads of the
terminal are the same driver reads that the DCL of a session issues. While a
read waits, process 1 lends the CPU to the other processes. If there are
none to run, it waits on the host until the pump of the terminal or a timer
wakes the System (`drivenread.go` in `dclshell`). When no read of the prompt
is armed, a Ctrl/C or Ctrl/Y that is typed at the console reaches the engine
at once (`cpu.Engine.AttentionKey`), so that a Ctrl/C stops a govax command
such as WAIT or DIRECTORY at the moment it is typed, and the driver echoes
the key. The recall buffers of the prompts (`$` for DCL, `DBG>` for the
debugger, and `ASM>` for the assembler) are read from history files at their
first use, and each line that is read is added to them
(`cmd/govax/history.go`). The history files are host files in the root of
the profile (`history.txt`, `debug_history.txt`, and `asm_history.txt`).
When the `vax.console.history` setting is true, they are files in the login
directory of the account on a govax volume instead
(`cmd/govax/historyvol.go`).

**Input that isn't a terminal.** The pump in `cmd/govax/attention.go`
(`attentionStdin`) reads a pipe or a file, and also the input of a one-shot
command whose output isn't the terminal. The reading loop of the console
(`console.RunLines`) reads the input from the pump one byte at a time, so
that the lines after a command are left for the reads of the command (the
INQUIRE of a procedure, for example). The loop accepts each line as it
stands, with no prompt, editing, or echo. At a terminal (the case of the
one-shot command), the terminal driver of the host edits the line, with the
VMS keys. Ctrl/C raises SIGINT and Ctrl/Y raises SIGQUIT, both of which
govax catches (section 7.13). Ctrl/Z is the end of file, which the pump
converts to the VMS Ctrl/Z character and echoes as `*Exit*`. On Windows, the
line mode of the console edits the line. The pump is the `TerminalSource` of
the corevms terminal. Its `Ready` method reports whether bytes are waiting,
which is how the read of a process learns whether its line has arrived
without blocking the CPU (section 7.12).

**Output.** The terminal output of every process at the console (from the
drivers, RMS, LIB$PUT_OUTPUT, and DCL) goes to one writer, the output of the
console. At a driven console, that output goes to the driver of the
terminal, and `console.TerminalOutput` passes on what DCL and the commands
of the console write. The driver holds a write that arrives while a line is
being typed until the read ends (section 8.5). A broadcast breaks through,
and the driver then writes the prompt and the line again below it (section
7.21). At a console that isn't driven, the writer writes straight to the
standard output of govax.

**Volumes** are host files too. They are the *containers* that MOUNT names,
and each holds an ODS-2 volume block for block (section 9). The exception is
a RAM disk, which is held in the memory of govax and never reaches the host
(section 9.2). To the govax commands, a file name in quotes, or a file name
with no volume to go to, names a host file directly, and the file is read
and written as a VMS file with a record format of its own. The RMS services
of a program reach only volumes (section 9.12). A site can restrict all of
this, and the host programs of SPAWN/HOST, to processes that hold SYSPRV
(`vax.sysprv.host`, sections 7.14 and 9.12). In a multiuser system, a
process of a remote job is refused the host regardless of its privileges,
unless the `vax.multiuser.host` setting is true (section 9.12).

### 8.9 Tapes

The tapes of a VAX were reels of half-inch tape in drives such as the TU81,
or cartridges in a TK50. A tape is read and written in order. It holds
*records* and *tape marks*. A record is a block of bytes of any size that
the drive writes in one operation, with a gap after it. Tape marks are
separators that the drive itself writes, and they divide the tape into
files. A tape has no block numbers. A drive knows only where it is, and it
moves forward or backward one record or one file at a time. The drive can
sense two places: the beginning of the tape (BOT) and the end-of-tape marker
(EOT), past which a little tape remains.

**Reels are host files** in the simh tape image format (`.tap`). The simh
VAX uses the same format, so a tape moves between the two emulators as a
file. The format is a sequence of 32-bit little-endian words and data:

- A record is its length, its bytes (padded to an even count), and its
  length again, so that the tape can be read backward.
- A tape mark is a length of 0.
- An end-of-medium marker, `0xFFFFFFFF`, indicates that the data on the tape
  ends there.

The format also has erase gaps (words of `0xFFFFFFFE`), which govax skips
when it reads and never writes. `docs/planning/TAPE-FORMAT.md` describes the
format.

**`internal/tapeimage`** implements the format and nothing else. A `Tape` is
a reel in a drive. It works over anything that is both an `io.ReaderAt` and
an `io.WriterAt`: a host file, or a buffer in memory for the tests. A `Tape`
keeps the *position*, which is the byte offset of the next object (0 is
BOT). It also keeps the *end of data*. Opening the reel finds the end of
data by reading the reel from BOT to the first end-of-medium marker, the end
of the file, or the first object that is not well formed, as the simh attach
does. Reads, spaces, and writes move the position. A read at or past the end
of data reports end of medium, and a write that ends past the end of data
moves it.

A *capacity*, in bytes of file position, stands for EOT. At or past the
capacity, a write still succeeds, and the drive reports the end of the tape,
as a real drive warns that the reel is nearly finished. The *physical end*
of the reel (`PhysicalEnd`) is a tenth of the capacity further, and at least
1 MB further. A write that would pass the physical end fails, and nothing is
written. The driver reports that failure with the status `SS$_ENDOFTAPE` and
a count of 0. Without a physical end, a program that writes in a loop would
grow the host file until the host disk was full. A reel that is opened
write-locked refuses writes, as a real drive refuses to write on a reel
without its write ring. The package imports no other govax package, and its
reader is fuzzed.

**A reel is a container in a drive** (section 9.2). The SYSMAN command
CONTAINER ATTACH, or the `--attach` option of the command line, puts the
host file in the drive as an attachment in the RMS mount table
(`rms/tapeattach.go`). The file is held open until it is detached, and the
same rules decide who may attach what (`dclcmd/containers.go`). A reel
differs from a disk container in the following ways:

- A tape drive must already be defined. An attach to an undefined drive
  fails with `SS$_NOSUCHDEV`.
- A reel can be a file of any size, and an empty file is a blank reel. Only
  a file that plainly holds a disk volume, or that `containers.json` assigns
  to the disk class, is refused (section 9.2).
- A reel is created only when the attach asks for it (`/CREATE`), so that a
  mistyped name does not become a blank tape.
- The open file is a `tapeimage.Tape`. `MountTable.Tape` returns it to every
  caller that moves the reel, so that a reel has one position.
- A reel has a capacity. The `/CAPACITY` qualifier specifies it, or else the
  `vax.tape.capacity` setting. If neither does, the reel has the capacity
  that simh assigns to a TU81 reel, 188,743,680 bytes
  (`rms.DefaultTapeCapacity`). With a capacity of 0, the reel has no EOT and
  no physical end.

Until a drive first acknowledges a reel (through the PACKACK of a MOUNT or
of a program), the drive answers `$GETDVI` and SHOW DEVICE as an empty drive
does, on line, even when a reel is loaded. A VMS 7.1 drive did the same.

**The tape unit** (`rms.TapeUnit`, `rms/tapeunit.go`) is the state of the
drive over the reel, and each drive has one. It records whether the volume
is *valid* (acknowledged since the reel was loaded), the density that the
drive reports, and what the last operation met (BOT, a tape mark, EOT, or a
*lost position*). Each operation is a method that moves the reel and returns
an outcome, such as a record read, a tape mark met, BOT reached, or a record
too long. The unit knows no VMS status codes. From its `State`, the driver
builds the DEVDEPEND longword of the drive (`MT$M_BOT`, `MT$M_EOF`,
`MT$M_EOT`, `MT$M_LOST`, `MT$M_HWL`, the density and format), which a TU81
reported in every I/O status block.

**The driver** (`corevms/tapedriver.go`) is a function table like the
function table of the disk driver (section 8.3). Each function passes one
gate (`tapeUnit`), then calls the unit and builds the IOSB. The IOSB holds
the status in its first word, the count of bytes, or of records and files
skipped, in its second word, and DEVDEPEND in its second longword. After
every function, the driver copies the state of the drive to the device
record, where `$GETDVI` and SHOW DEVICE read it. The gate decides the
following, in order:

1. **Access.** A logical function (READLBLK, WRITELBLK, WRITEOF, the skips,
   REWIND, UNLOAD, SENSEMODE, SETMODE) needs `LOG_IO` or `PHY_IO`. On a tape
   mounted foreign, logical (L) access to the drive allows it instead. A
   physical function (READPBLK, WRITEPBLK, SENSECHAR, SETCHAR, PACKACK,
   AVAILABLE, DSE, NOP) needs `PHY_IO`, or `LOG_IO` on a tape mounted
   foreign. A virtual function (READVBLK, WRITEVBLK) is a logical one on a
   tape mounted foreign, and is refused with `SS$_NOPRIV` on a tape that is
   not mounted. `$QIO` returns a refusal in R0.
2. **Writing.** A tape mounted `/NOWRITE` refuses every function that
   writes, in R0, with `SS$_WRITLCK`.
3. **Validity.** Until a PACKACK makes the volume valid, and again after an
   AVAILABLE or an unload, a logical function completes with `SS$_VOLINV`
   and a physical one with `SS$_MEDOFL`, whether or not the drive holds a
   reel. A program that uses a tape that it has not mounted issues
   IO$_PACKACK first, as MOUNT does.

A transfer of 0 bytes completes at once with a count of 0. A transfer of 1
to 13 bytes, which is less than the shortest record of a TU81, fails with
`SS$_BADPARAM`. A read of a record that is longer than the buffer completes
with `SS$_DATAOVERUN`, the first bytes of the record, and the full length of
the record as the count. A reverse read puts the record at the start of the
buffer, in forward order. A record of more than 65,536 bytes, which is more
than the tape controller reads (VMS itself writes at most 65,535), completes
with `SS$_CTRLERR`, and the position is lost. A lost position refuses
nothing, but the drive reports it until a rewind.

The density follows what VMS 7.1 showed on the simh TU81. A sense reports
1600 bits per inch. A set, a MOUNT, or the first record read or written at
BOT after a PACKACK changes the density to 6250. BOT shows in DEVDEPEND only
after an operation meets it, such as a REWIND or a reverse skip that stops
there.

**MOUNT/FOREIGN** (`dclcmd/tapemount.go`) acknowledges the reel, records the
mount in the RMS mount table as a private mount of the job, allocates the
drive, and defines the logical name (`TAPE$` if the command names none). The
device record receives the values that the VMS MOUNT command gave it:
`DEV$M_FOR` and `DEV$M_MNT`, record-oriented, the default buffer size from
`/BLOCKSIZE` (512 bytes without the qualifier), and the number of operations
that the VMS MOUNT command counted. A foreign mount of an empty drive waits
for a reel, as on VMS. A labeled mount of an empty drive waits in the same
way. The mount waits as an operator-assisted disk mount does (`MountWait` in
`dclcmd/assist.go`, which is tested each time the drive changes), but it
sends no request to the operators. With `/NOASSIST`, or at the console of a
single-user system, where nothing else runs that could attach a reel, the
mount does not wait and fails with MEDOFL (unless the vault would serve it,
as described below).

**Labels.** A tape on which VMS keeps files is an *ANSI labeled* volume. It
has 80-byte records at the start of the tape and around each file. These
labels name the volume and describe each file, so that any system can find
the files:

```text
VOL1 [VOL2]  HDR1 HDR2 HDR3 HDR4 TM  data blocks  TM  EOF1 EOF2 EOF3 EOF4 TM
             HDR1 ...                TM  ...      TM  EOF1 ...            TM TM
```

The labels hold the following:

- VOL1 holds the 6-character label of the volume, an *accessibility
  character* (a lock that other systems are to respect), and an owner
  identifier.
- HDR1 holds the first 17 characters of the name of the file, its sequence
  number on the tape, its version, and its dates.
- HDR2 holds the record format and the sizes of the file.
- HDR3 and HDR4 are VMS extensions. HDR3 holds the RMS record attributes in
  hexadecimal, and HDR4 holds the rest of a long name.
- EOF1 to EOF4 repeat the headers after the data, and EOF1 adds the block
  count of the file.

Two tape marks end the volume. VOL2 is also a VMS extension, which is
written when INITIALIZE assigns the volume a protection. It holds `D%C` and
two 6-character fields. The first field holds the access of the world with
the group number of the owner, and the second field holds the access of the
group with the member number of the owner. Each number is in octal, and its
first digit is written as a letter, counted from `A` in place of `0`, if the
category may read. A category that may write has a blank field. As a result,
a VOL2 records only the read and write access of the group and of the world,
and it records each part of the owner only when the field of that part is
not blank.

**`internal/ansilabel`**, a leaf package, implements the labels. Each label
has a type (`Volume1`, `Volume2`, `Header1` to `Header4`), and a trailer is
a header of another kind. Each type is parsed from, and formatted to,
exactly 80 bytes, with Julian dates as VMS writes them and with VMS versions
as ANSI generations. Its layouts are the ones on reels that VMS 7.1 wrote.
The package is fuzzed, because a label comes from a tape that may have been
written anywhere.

**INITIALIZE and MOUNT** (`rms/tapevolume.go`, `dclcmd/tapeinit.go`,
`dclcmd/tapelabeled.go`). INITIALIZE reads the reel first, to see whether it
may write over the reel. It examines the accessibility character, the
protection in VOL2, and the expiration date of the first file. It then
writes VOL1, VOL2 if the volume has a protection, and an empty file. MOUNT
without `/FOREIGN` reads VOL1, VOL2, and the first HDR1, checks them, and
records an `rms.TapeMount`, which holds the labels, the block and record
sizes, and whether the tape may be written. While the volume is mounted, the
owner and protection of the drive are those of the volume, and the device
protection check (section 8.1) applies them. The device record receives the
values that a labeled mount gave it on VMS: mounted, directory structured,
and not record-oriented.

**The tape ACP.** On VMS, the files of a labeled tape are kept by the
*magnetic tape ancillary control process*. It is a separate process (SHOW
DEVICE names it `MUA0AACP`) that carries out the file functions that a
program asks of the drive: `IO$_CREATE`, `IO$_ACCESS`, `IO$_DEACCESS`,
`IO$_MODIFY`, and `IO$_ACPCONTROL`. These functions use the same FIB and
attribute list as the disk functions (section 8.5). govax has no ACP
process. The function table of the driver sends those functions to
`corevms/tapeacp.go`, which decodes the FIB and the descriptors and calls
`rms/tapeacp.go`, which implements the files on a volume. That code keeps no
model of the tape. To reach the k-th file, it rewinds and spaces past the
volume labels and 3(k−1) tape marks, because each file occupies 3 tape
marks. The position of the drive is therefore the only record of where the
tape is. One file is accessed at a time. The ID of a file is its sequence
number, section number, and relative volume number, so that a lookup by ID
finds a file as a lookup by ID on a disk finds a header.

The ACP has many rules, some of them surprising, and the answers of VMS 7.1
settle them (testdata/ans199):

- A lookup by name needs a nonzero directory ID in the FIB. A tape has no
  directory, but VMS still refuses a lookup by name with `SS$_BADPARAM` when
  the directory ID is 0. A name also needs a version.
- A wildcard lookup continues from the position of the tape and wraps
  around.
- A create writes the file at the end of the volume, at its beginning
  (`FIB$V_REWIND`, which writes over everything), or at the current position
  (`FIB$V_CURPOS`, which writes over the files after it).
- Once a file is accessed, `IO$_READVBLK` and `IO$_WRITEVBLK` read and write
  its next block, and their block number is ignored.
- `IO$_DEACCESS` writes the trailers of a file that was written.
- The tape functions of `IO$_ACPCONTROL` (`rms/tapecontrol.go`) space within
  a file by blocks, rewind to the start of the file or of the volume, and
  move to the end of the volume, for a create there.

**Records on a tape.** The ACP moves blocks, and RMS turns them into
records. A tape file is always sequential, and its blocks hold whole records
in the format of the file. **`rms.TapeStream`** (`rms/tapestream.go`) cuts
the blocks of a file into records and packs records into blocks. It is the
one layer that every path to a tape file uses, and it handles each record
format as follows:

- A variable-length file is in the ANSI D format. Each record is preceded by
  a 4-digit count of its length, which includes the count itself, and the
  rest of a block is padded with circumflexes (`^`). The RMS record
  attributes in HDR3 indicate how the records were written. A VFC record
  therefore keeps its fixed control area in the record, and the records of a
  stream file are written as D records too, each with its terminator kept in
  the record.
- A fixed-length file packs its records end to end. A record never spans two
  blocks. A block that the next record does not fit in is padded to the
  block size, and the last block is short.
- An undefined file packs its records the same way. Each block is written
  from one buffer, so the bytes after the records in a block are those that
  the previous block left there (zeros in the first block).

HDR2 and HDR3 carry what RMS needs to read the file back: the record format,
the record and block lengths, the carriage control (`A` for FORTRAN, `M`
when the records contain their own carriage control, a space for carriage
return), and the RMS attributes in hexadecimal. Reels that VMS 7.1 wrote
settled each value (testdata/rms200).

**A tape is a third kind of place.** A file specification names a host file,
a file on a volume, or, when its device is a tape drive with a labeled
mount, a file on a tape (`FileLocation.Tape`, `rms/location.go`). Each
command that VMS allows to use a tape has a branch for it: COPY
(`rms/tapecopy.go`), DIRECTORY (`rms/tapedirectory.go`), the built-in
fallback of TYPE (`rms/tapetype.go`), APPEND, CREATE, and the DCL commands
OPEN, READ, and WRITE (`rms/dcltape.go`). The RMS services of a program
reach the same records. `$CREATE` and `$OPEN` on a tape attach a
`tapeRecords` to the open file (`rms/rmstape.go`). `$GET` and `$PUT` read
and write its records, and the other record services (`$FIND`, `$REWIND`,
`$READ`, `$WRITE`, `$SPACE`, `$NXTVOL`, and the rest) go through one table,
`tapeRABServices`. As a result, a file that DCL opens and a file that a
program opens behave alike. FTNRTL and PLIGRTL call those services, so
FORTRAN and PL/I programs use a tape with no code of their own.

What a tape cannot do follows from the fact that it is written in order. A
new file goes after the last one, because the ACP creates at the end of the
volume. Appending to a file writes after its end, and a write ends the
volume, so the files after it are lost. A file cannot be deleted, renamed,
or rewritten. `$DELETE`, `$RENAME`, `$ERASE`, and `$EXTEND` return
`RMS$_IOP`, and `$UPDATE` and `$TRUNCATE` return `RMS$_CUR`. DELETE, PURGE,
RENAME, SET FILE, SET SECURITY, and CREATE/DIRECTORY report what VMS 7.1
reported (`rms/taperefuse.go`, `dclcmd/security.go`). A search continues
from the position of the tape to the end and wraps around, as the wildcard
lookup of the ACP does. The resultant name of a file is `MUA0:[]NAME;1`,
because a tape has no directories.

**Volume sets.** A file can continue onto a second reel. A write that
reaches the end of the tape succeeds, and its block stays on the volume. The
file then ends the volume where it is (a tape mark, the EOV labels, two tape
marks), unloads the reel, and records that a switch of volumes is pending.
The next write to the file, its close, or a `$NXTVOL` returns a
`TapeVolumeNeeded` and does nothing else: the switch is a retry. The caller
asks the operators for the volume, then calls the function again, which
continues where it stopped. The request goes to the TAPES class through
OPCOM (`corevms/tapevolume.go`). `MountTable.TapeNextVolume` receives the
answer, checks the labels of the new reel, and writes the header labels of
the file again on it. A read that meets the EOV labels after the data of a
section unloads the reel and returns a `TapeVolumeNeeded` in the same way.
An RMS service of a program waits in the way that any service does: it
returns `ErrWait` and is called again when the operator has answered. A
command waits in `Context.Wait`, where Ctrl/Y ends the wait. The place of a
file is its relative volume and its index on that volume. A search of the
set therefore visits every volume and asks for each one, and the third part
of a file ID is the volume on which the file starts. The `$QIO` functions of
the ACP stay on the reel that is loaded. Only RMS switches volumes.

**BACKUP on a tape.** The VMS BACKUP utility doesn't use RMS or the ACP for
a tape. It mounts the tape foreign and writes the labels and the blocks of
the save set itself, and govax does the same. `rms/tapesaveset.go` writes a
save set as one file of a volume (the labels that BACKUP writes, then the
blocks, each a record of the block size) and reads one back by name. The
blocks of the save set are the same as on a disk (`internal/backup`), with
one difference: the writer hands each block to the tape as soon as the block
is complete, and asks the tape after each block whether it has passed the
EOT marker (`backup.VolumeOutput`). When it has, the writer ends the
redundancy group early and carries the block that it has already built over
to the next volume, after a block that holds only the summary of the save
set, as VMS does. The command (`dclcmd/backupvolumes.go`) ends the volume,
unloads the reel, and asks for the next one, at the terminal or through
OPCOM, before the writer continues. Reading is the reverse. The blocks of
each volume are repaired from the redundancy groups of that volume alone
(`backup.ReadVolumes`), and a save set whose trailer labels are EOV, not
EOF, asks for the next section.

Before writing, BACKUP checks the reel (`dclcmd/backuptape.go`). It compares
the label of the reel with the label that is required, and it checks the
expiration date of a file that `/REWIND` would write over. Any problem
becomes a question with 3 answers, QUIT, NEW, and OVERWRITE, which is
asked at the terminal or of the TAPES operators. The rules for a match, the
label of the next volume, and the order of the messages are those of VMS 7.1
(testdata/bck201).

The labels that RMS writes are dated by the system clock, not the host clock
(`MountTable.Clock`). A test whose clock starts where the clock of a VMS run
started therefore writes the same reel as VMS did.

A terminal script that runs at govax can load a drive while MOUNT waits,
without typing at the session (`ATTACH REEL`). The script engine runs on a
goroutine of its own and may not touch the machine. It therefore posts the
attach as a *host task* (`corevms/hosttask.go`), which the machine runs the
next time it examines its events, between the turns of two processes.

**Stackers.** A drive that is attached with `/STEP` has a *stepper*, a
function that the attachment carries (`rms/reelstep.go`). DISMOUNT,
`SET MAGTAPE/UNLOAD`, and the switch of a volume set all unload a reel
through `TapeUnit.Unload`. When the drive unloads a reel, the stepper
attaches the next file of the series in its place (`dclcmd/reelstep.go`).
The next file has the same name with its last number increased by one. If
the first reel came from `containers.json`, the next name is checked against
that list again. With `/CREATE`, a file that does not exist is created
blank, at most 99 times in one series (`maxStackerCreated`). The volume wait
then accepts the reel that the stacker loaded as the reply of an operator,
with no request made (`corevms/tapevolume.go`). A stacker serves only a
forward request (`stackerServes`). A REMOUNT, which asks for a volume before
the one that is loaded, goes to the operators. So does a read that finds a
blank reel, because a blank reel may be initialized only for a write. A reel
that the wait refuses is unloaded, which steps the stacker again, up to 8
times before the operators are asked. When a switch is abandoned (an aborted
REMOUNT, or a request that no one can answer), the drive may hold a reel
that is not the volume of the mount. The ACP marks the mount as *lost*, and
the next function that reads or writes the tape asks for its volume again
(`readyMount`), leaving the other reel in the drive.

**The vault.** The vault is an operator that is Go code, not a VAX process.
OPCOM is Go code too, so the vault reads the outstanding requests and
answers them there (`corevms/vault.go`). The vault is on when the `--vault`
option of the command line, or else the `vax.vault.path` setting, names its
directory on the host. Each request for a volume carries what it needs
(`corevms.VaultNeed`): the drive, the label, whether the volume is a disk,
whether it is to be written, and whether a new reel may be created for it.
Three kinds of request fill in a need:

- the assisted mount of MOUNT (`dclcmd/assist.go`)
- the first and later volumes of BACKUP (`dclcmd/backuptape.go`,
  `backupvolumes.go`)
- the switch of a volume set (`corevms/tapevolume.go`)

A wait that sends no request, which is the wait of MOUNT for a reel in an
empty tape drive, registers a *volume wait* with its need instead
(`corevms/vaultneed.go`). The vault can serve a volume wait or abandon it.
When the vault abandons the wait, the mount fails with MEDOFL.

The vault acts among the events of the machine. Between the turns of two
processes, `pollEvents` calls `pollVault`, which notes each request and wait
the first time it sees it, and serves it once `vax.vault.delay` (1 second by
default) has passed on the system clock. The next of those moments is one of
the timers that `nextTimer` reports to an idle machine. When time is counted
in instructions, the clock therefore advances to that moment, as it advances
to any timer. To serve a need, the vault finds the container of the user
(`internal/vault`, which knows only the layout of the directory and the
rules for names), creates a reel when the need allows it, checks a later
volume of a save set against the first file of the reel, and has the console
load the container (`System.VaultLoader`, over `dclcmd/vault.go`). A load is
a trusted attach, as an attach from the command line is. It is marked as
belonging to the vault (`rms.Attachment.Vault`), so that the vault later
removes only its own idle reels. A reel that is loaded for a request is held
for the requesting process (`vaultHold`) until a volume is mounted from it
(`rms.Attachment.Used`), the process is deleted, or a minute passes. During
the hold, a request from another process for the drive is postponed, and a
mount of another process that waits on the drive does not treat the new reel
as its own (`VaultHeldForAnother`, which `MountWait` in dclcmd asks). The
vault then answers the request as REPLY would, from the operator
`_NODE$VAULT:` (`answerRequestBy`), or, for a wait, simply lets the waiting
MOUNT see the reel. A request that the vault cannot serve is left for a
person when one could answer it (`vaultPerson`), or else is aborted. When
`vax.vault.fallback` is `abort`, every such request is aborted.

Requests that the vault serves count as covered. The MOUNT of a single-user
console, which would otherwise refuse to wait for an operator who cannot
exist, sends its request when the vault would serve it
(`MountRequestCoveredFor`, `Environment.VaultServes`).

**Tapes on the host.** `govax tape files`, `extract`, `build`, and `add`
read and write labeled tapes without a machine (`internal/tapehost`). Each
command mounts the reel in a mount table of its own, in a drive that no
system has, and runs the DIRECTORY and COPY code of rms on it, so the tape
is read and written by the same code as at DCL. tapehost opens the host
files that the host user names on the govax command line, without the host
gate that the file access of a VAX process must pass. For that reason, no
package except `cmd/govax` may import it. `govax tape list`, `check`,
`create`, and `trim` work on the tape image alone, through `tapeimage`.

### 8.10 Differences from VMS

- **No I/O hardware and no interrupts.** govax has no device interrupts,
  IRPs, fork processes, or I/O postprocessing interrupt. Drivers are Go
  functions, and most requests complete during `$QIO`.
- **The UCB, the CCB, and the IRP are Go records**, not structures in VAX
  memory, so a privileged program that looks for the VMS I/O database finds
  none. Channel numbers are 8, 16, 24, ..., not offsets into a CCB table in
  P1.
- **Five drivers**: terminal, null, mailbox, disk, and tape (section 8.9).
  The tape ACP is Go code, not a process, and the waits for the next reel of
  a volume set belong to RMS, not to the ACP.
- **No printer driver.** The line printers `LPA0:` to `LPA7:` are devices
  (section 11.8), and a program reaches one through RMS. COPY, the DCL
  commands OPEN and WRITE, and a `$CREATE` write to a printer as a record
  device, as they write to a mailbox (`corevms/recdevice.go`,
  `printdirect.go`), and the records are printed on the host when the file
  is closed (section 7.16). However, no `$QIO` driver serves the class, so a
  `$QIO` that a program issues to a printer fails with `SS$_ILLIOFUNC`.
- **No network devices or associated mailboxes** (the mailbox name that
  `$ASSIGN` is given is kept and not used).
- **The I/O quotas are charged from derived counts** (section 7.23). Most
  govax requests complete during the `$QIO` call, so only a request that
  stays pending holds part of BIOLM, DIOLM, BYTLM, or ASTLM.
- **A host-edited console** (section 8.5), when the input of govax is not a
  terminal, or the output of a one-shot command is not. On such a console,
  `IO$M_NOECHO` does not hide what is typed, the limit of a timed read
  applies to the whole read, and terminal output is the lines of the host
  rather than the line feeds and carriage returns of VMS. A driven terminal,
  which is the console at a terminal and the terminal of every session, does
  all of these as VMS does.
- **The console terminal's receive interrupt is never raised**. The
  registers work, and they are polled.
- **EDT is Go, not an image.** It reads keys and writes its screen through
  the queues of the terminal as a VAX program would (section 8.5), but no
  VAX code runs. While it runs, WHAT and `F$GETJPI` name the image that VMS
  ran for it, EDT (section 7.11).

## 9. RMS and ODS-2

On VMS, the files of a program go through two layers. **RMS**, the Record
Management Services, is the layer that the program calls. RMS names a file,
opens it, and reads and writes *records* (lines of text, fixed-size entries,
keyed rows), and it hides the details of how the records are laid out in
blocks. Beneath RMS is the **file system**, Files-11 On-Disk Structure Level
2 (**ODS-2**): the directories, file headers, and free-space maps of the
disk. The *ancillary control process* of the disk (the ACP, later the XQP)
maintains them when RMS asks it through `$QIO` (section 8.5). On VMS, RMS is
VAX code that runs in executive mode in the process of the program, with its
buffers and internal structures in P1 space. The *Guide to OpenVMS File
Applications* describes what a program sees of RMS, and the *OpenVMS RMS
Reference Manual* describes each service.

govax keeps the same two layers and moves both into Go:

```text
   the program ............ FAB, RAB, NAM, XABs in its own memory
       |                    CALLS SYS$OPEN, SYS$GET, ...
       |                    (the system service vector: section 10)
   corevms/rms.go ......... the service table's entries for RMS
       |
   rms .................... name processing, open files, sharing, record
       |                    locks, sequential, relative, and indexed files
       |                    (isam: an indexed file's buckets and keys)
       |
   ods2 (its own module) .. volume: files, headers, directories, bitmaps
       |                    rms: records in a file's blocks
       |                    diskimage: 512-byte blocks of a container
       |
   the host ............... a container file, the disk's blocks in order
```

`internal/rms` is the only package that reads or writes a volume through
`ods2`. Everything else in govax that touches a volume goes through `rms`
too: the DCL commands DIRECTORY and COPY, the libraries of LINK, the image
activator, and the page file. As a result, govax has one view of what a
volume holds and of who has a file open. A few packages import small pieces
of `ods2` that hold no volume:

- the on-disk UIC type, which a caller passes to `rms` as the owner of a new
  directory
- the error that `rms` returns for a bad directory name
- the conversion of a VMS date to a time
- the on-disk layouts, with which ANALYZE/DISK_STRUCTURE decodes the blocks
  that `rms` reads for it (section 9.15)

### 9.1 The `ods2` module

`github.com/tucats/ods2` is a separate Go module: a library for ODS-2
volumes held in host files, with a command-line tool of its own. It knows
nothing of the VAX, of FABs, or of govax. `go.mod` pins a tagged release. A
local `go.work` file can put a sibling checkout in its place while both
modules are being changed.

**Containers.** A volume is kept in a *container*, a host file whose bytes
are the logical blocks of the disk, block 0 first (`diskimage`). A container
can also be a raw CD-ROM sector dump, which is read-only, or no file at all.
The ods2 `MemoryImage` type keeps the blocks in Go memory, which is memory
of the host and not of the VAX. It allocates the memory in 64 KB chunks,
each at the first write of a block in the chunk that is not all zeros. An
empty disk therefore costs nothing, and a block that was never written reads
as zeros. Every read and write of the volume is a whole 512-byte block of
the container, numbered by *logical block number* (LBN). Nothing above
`diskimage` can tell the kinds of container apart. A volume sees only a
`Container`, and the volume is writable if its container has a `WriteBlock`
method.

**Mounting** (`volume.Mount`) reads the *home block*, near the start of the
disk, which holds the label of the volume, its cluster size, and the
location of its index file. The **index file**, INDEXF.SYS, holds a *file
header* for every file on the volume, one block each, in order of file
number. The header of the index file itself is at a block that the fields of
the home block locate directly, which resolves the circular dependency. From
there, the rest of INDEXF.SYS can be mapped like any file, and the header of
any other file can then be found through it.

**The home block's copies.** The home block is not a single block.
INITIALIZE writes it into virtual blocks 2 through 3n of INDEXF.SYS, where n
is the cluster factor: the rest of the cluster of the boot block, the
cluster of the primary home block, and the cluster of the secondary home
block. A volume whose primary home block is damaged can therefore still be
mounted from another copy. Each copy records its own location (its LBN and
VBN), so the copies differ only in those fields and in their checksums. SET
VOLUME changes the settings of the volume (its label, owner, protection,
extension, retention, and the rest) through the ods2 method
`Device.UpdateHome`. The method rereads the primary home block from the
disk, applies the change, and writes every copy, each with its own location.
A copy that is not a valid home block at its location is left unchanged, so
that ANALYZE/DISK_STRUCTURE still sees the damage. The change is also
applied to the copy that the mounted device holds in memory, so the mount
sees it at once.

**SECURITY.SYS**, file (10,10,0), is the tenth reserved file that the VMS
7.3 INITIALIZE command creates. It holds the security profile of the volume:
one block of items (an owner, a protection code, ACEs, the label), preceded
by a header that holds the total length of the profile and an XOR check of
the rest. The home block holds the owner and the protection too, which an
older VMS read, so a change to either is written in both places. ods2 reads
the profile with `Volume.Profile` and writes it with `Volume.SetProfile`.
Its decoder (`ondisk.DecodeVolumeProfile`) checks every length against the
block, and rms treats a block that does not decode as no profile at all.

**A file** is named, at this level, by its *file ID* (FID): the number of
the file in the index file, a sequence number that is incremented each time
the slot is reused (so that a stale FID is detected), and a relative volume
number. The header of the file holds its attributes (the record attributes
that RMS needs, dates, owner, protection, ACL) and its *map*, a list of
retrieval pointers, each a run of contiguous logical blocks. A `volume.File`
holds the header, with the map resolved into `Extents`. The *virtual blocks*
of the file (VBNs, numbered from 1 within the file) are found by walking the
extents:

```go
// ods2's volume/file.go, cut down
func resolveExtentLBN(extents []ExtentLocation, vbn uint32) (uint32, error) {
	remaining := vbn
	for _, e := range extents {
		if remaining <= e.Count {
			return e.StartLBN + (remaining - 1), nil
		}
		remaining -= e.Count
	}
	return 0, fmt.Errorf("virtual block %d is beyond the end of the file", vbn)
}
```

A block that has been allocated to the file but never written reads as
zeros, as VMS guarantees, and not as the data that a deleted file left
there.

**Directories** are files too, in a special format: a sorted list of names,
each with its versions in descending order and the FID of each version.
`volume.Directory` looks up a name and version, lists entries, inserts them,
and removes them. The master file directory, `[000000]`, is always file
(4,4,0).

**Free space** is recorded in 2 bitmaps: BITMAP.SYS, which has a bit for
each cluster of the disk, and the bitmap of header slots that the index file
holds. ods2 reads each bitmap into memory the first time something
allocates. An allocation is written back before anything uses it. `Extend`
writes the storage bitmap before a header maps the new blocks, and
`CreateHeader` marks and writes the bit of a slot before the header is put
in the slot. Each bitmap writes only the blocks that changed. A deallocation
is written later, at the flush that rms performs at the end of each
operation, or at `Volume.Dismount`. The only damage that a crash in the
middle of an operation can therefore leave is blocks or a slot that are
marked in use but belong to no file. It never leaves a file whose blocks are
marked free. Space is lost, but nothing is allocated twice.
ANALYZE/DISK_STRUCTURE/REPAIR finds and reclaims the lost space (section
9.15).

**Records.** The `rms` package of ods2 reads and writes records in the
blocks of a sequential file according to its record format (`odsrms.Reader`,
`odsrms.Writer`):

| Format | On disk |
| --- | --- |
| FIX, fixed length | each record its size in bytes, padded to a word |
| VAR, variable length | a word's length, the bytes, a pad byte to a word; a block's records end with `FFFF` |
| VFC, variable with fixed control | as VAR, the length counting the fixed control area (FAB$B_FSZ bytes) that leads the record |
| STM, STMLF, STMCR | bytes ending with CR LF, LF, or CR |
| UDF, undefined | bytes, with no records at all |

A *record's file address*, its RFA, is the VBN of the block that holds its
first byte and the offset of that byte in the block. govax keeps the
position of a sequential record as its byte offset in the file, and derives
the RFA from that offset.

Here is a small file that govax created: two lines copied from the host into
a VAR file with carriage-return carriage control. The DCL command DUMP shows
its one block:

```text
Dump of file DUA1:[000000]PARTS.DAT;1 on 11-NOV-2026 12:37:58.69
File ID (11,1,0)   End of file block 1 / Allocated 1

Virtual block number 1 (00000001), 512 (0200) bytes

 00000000 FFFF3032 2D342F31 2054554E 000A0030 322D342F 3120544C 4F42000B ..BOLT 1/4-20...NUT 1/4-20...... 000000
 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 ................................ 000020
```

Read the dump from the right. `000B` is a length of 11, followed by
`BOLT 1/4-20` and a pad byte. `000A` is a length of 10, followed by
`NUT 1/4-20`, which is even, so no pad follows. `FFFF` marks the end of the
records in the block. The file is number 11 on the volume, and its slot is
in use for the first time.

### 9.2 Mounted volumes

`rms.MountTable` (`rms/mount.go`) is the system table of mounted volumes. It
maps a device name to an open `ods2` volume and records whether the volume
was mounted for writing. It is system state, shared by every process
(`corevms.System` holds it), and it has no locking. One goroutine runs every
process and switches only between instructions (section 7), so no two
operations on the table ever overlap.

**Dates.** The dates of a file on a volume are the system time, as on VMS:
the creation and revision dates in its header, the revision date of a
rename, the expiration date that retention sets, and the dates that
INITIALIZE writes. The system time is the `Clock` of the table (`corevms`
sets it from `System.Clock`). It runs apart from the host time under SET
TIME, on the clock that counts instructions, and in a test that starts its
clock where a VMS run started. `ods2` writes most of these dates itself, so
each volume that the table mounts or initializes is given the clock
(`rms/volclock.go`, `volume.Volume.SetClock`), and what rms writes on a file
is dated by the device of the file (`volume.Device.Now`). The commands that
date what they write, such as BACKUP for its save sets and records, SET for
its revisions, and LIBRARY, ask the clock of the process (`systemNow` in
`dclcmd`). On the clock that counts instructions, time stands still while
govax carries out a command in Go. Two commands in a row can therefore
assign the same date to a file, where the VMS clock would have advanced. A
file that is revised at the exact time of its backup is not "since" the
backup, so a test lets time pass with WAIT.

**Containers in drives.** A container is to govax what a pack is to a disk
drive. Beside the mounted volumes, the mount table keeps the *attachment* of
each drive (`rms/attach.go`): the name and host path of the container, the
open host file, whether the drive is write-locked, and how long the
attachment lasts. A *standing* attachment (the SYSMAN command CONTAINER
ATTACH, or the govax options `--attach` and `--mount`) stays across a
DISMOUNT. An attachment that belongs to a mount (MOUNT/CONTAINER) is removed
with the dismount (`endMount`). The file is opened when it is attached,
after a check that it is a regular file. It is opened with O_NONBLOCK, so
that a named pipe cannot make govax wait, and it is checked again once it is
open. That open file is what a mount reads, so a file that is swapped on the
host afterward is not the one that is mounted. One file can be in only one
drive, and files are compared by identity (`os.SameFile`), not by name. A
file also goes only in its own kind of drive. `internal/containerkind` reads
the first bytes of the file for a Files-11 home block or for the records of
a tape image, and the attach refuses a file of the other kind, or of the
other class that `containers.json` assigns to the file (`WrongKindError`).
The attachment also holds a lock on the open file (`internal/hostlock`),
exclusive if the drive can write and shared if it is write-locked, so that no
other govax process writes the container. A lock belongs to an open file, so
it lasts exactly as long as the attachment and ends if the process dies. The
code that changes a container that is in no drive (INITIALIZE/CONTAINER, the
repair of a volume, `govax tape`, VAULT DELETE) holds the same lock while it
works.

One place decides who may attach which container, `dclcmd/containers.go`
(OPER, the `containers.json` file in the root directory of the profile, the
host gate), and each attach and detach produces an OPCOM message
(`corevms/containernotice.go`).

**Reports to the host.** A lock that is refused concerns two people. The user
gets a message that says the container is in use, and nothing about the host.
The person who runs govax needs to know which file it is and which process has
it. The host does not say who holds a lock, so each govax process writes a
record of every lock it takes in `~/.govax/holders` and deletes it with the
lock. `System.ReportHostLock` (`corevms/hostreport.go`) has `internal/hostdiag`
make a report from those records. The report goes to the host log,
`govax-host.log` in the root of the profile, and to the console alone. It is
not an OPCOM message, which operators at remote terminals would also receive.

**The services and the engine.** Every mount is performed by `$MOUNT`, and
every dismount by `$DISMOU`, regardless of who asks. MOUNT and DISMOUNT are
VAX programs, `SYS$SYSTEM:VMOUNT.EXE` and `DISMOUNT.EXE` (PL/I,
`internal/mountcmd`). They read the command with the CLI$ routines, build
the item list, call the service, and exit with its status. The services are
in shareable images, MOUNTSHR.EXE and DISMNTSHR.EXE, as on VMS. The stubs of
those images run `internal/mountrtl`, which decodes the item list into a
`corevms.MountItems` and calls the *mount engine* through the
`VolumeServices` of the System (`corevms/volumeservices.go`). The engine is
in `dclcmd` (`MountVolume`, `DismountVolume`), where the device checks, the
containers, and the alarms already were. The console sets the engine on the
System (`console/volumeservices.go`, which creates a `dclcmd.Context` from
the `Environment` of the calling process, with its `Service` field set), so
that `mountrtl` never imports `dclcmd`. The engine writes the messages of
the service when `MNT$M_MESSAGE` asks for them, and it returns a condition
value with the inhibit bit set once its message has been written, so DCL
writes nothing more. The mounts that govax performs itself (the system
volume, the startup volumes, `--attach`) call the engine directly. The Go
handlers of the commands remain as the fallback where no image can run
(process 1 of a multiuser system, which runs `SYSHUTDWN.COM`, or a system
volume without the images), and both paths use the same engine.
`GOVAX$MOUNT_CONTAINER`, a MOUNTSHR entry that only govax has, carries out
MOUNT/CONTAINER. No item code names a host file, so the `$MOUNT` of a
program cannot reach the host, and the routine asks what CONTAINER ATTACH
asks before the engine attaches the container for that mount.

The engine mounts the volume that is in the container of the drive on the
device name, `DUA1` for example, with the logical name `DISK$label` (section
8.1). It first checks the label that `MNT$_VOLNAM` supplies against the
label of the volume. A drive with no container is empty. MOUNT then fails
with `MOUNT-F-MEDOFL`, or, without `MNT$M_NOASSIST`, asks the operators
through OPCOM and waits for a container to be attached or for a reply
(`dclcmd/assist.go`). That wait is the wait of a service (section 7.6). The
engine returns a `MountPending` (`dclcmd.MountWait`). `$MOUNT` keeps it on
the `Environment` and returns `ErrWait`, with the `Ready` method of the
pending mount as the test of the wait. Each time the XFC runs again, `Next`
continues the mount from where it stopped. The process waits while the
others run, Ctrl/Y interrupts it, and the rundown of an image or the
deletion of the process cancels the request (OPRQSTCAN). An assisted mount
needs TMPMBX or PRMMBX, for the mailbox of the reply. A new mount also asks
the security profile of the drive for read or control access (the device
objects of `corevms/secobjects.go`). The drive receives its profile from the
DISK template (section 8.1), which by default is `(S:RWPL,O:RWPL,G:R,W)`,
owned by [SYSTEM]. Device names are compared after `normalizeDeviceName`, so
`DUA1`, `dua1:`, `_DUA1:`, and `_GOVAX$DUA1:` are one entry. `$DISMOU`
refuses a volume on which a process has a file open (`FilesOpenError`, the
DISM messages CANNOTDMT and USERFILES), and it always refuses the system
volume (section 11). The refusal also reports a page file on the volume
(INSWPGFIL).

**Marked for dismount.** With `DMT$M_OVR_CHECKS` (DISMOUNT
/OVERRIDE=CHECKS), a volume with files open is *marked* instead
(`rms/marked.go`). Its mounts and logical names are removed at once, but the
`ods2` volume stays open for the files that are already open on it. A marked
volume behaves as follows:

- `lookupVolumeToOpen` refuses a new open with `RMS$_DNR` (STV
  `SS$_DEVNOTMOUNT`).
- Every `$MOUNT` of the volume fails with DEVMOUNT.
- `$GETDVI` reports DEV$M_DMT with a mount count of 0.
- SHOW DEVICE displays "Mounted dismount".

The close of the last file runs the postponed dismount, with everything that
a dismount does at that point: the private device is deallocated, and the
alarm is raised. The count of openers in `rms/sharing.go` identifies the
last close, and it also supplies the list of SHOW DEVICE/FILES.

A volume that is mounted read-only accepts each `$OPEN` that only reads. A
`$CREATE`, or an `$OPEN` that asks to write, fails with `RMS$_PRV`.

A disk can also be mounted foreign (MOUNT/FOREIGN). Nothing reads the pack
as a Files-11 volume while it is mounted that way, and the mount table keeps
the mount apart from the volumes (`rms/foreigndisk.go`). BACKUP/IMAGE and
BACKUP/PHYSICAL write their output to a disk that is mounted foreign.

**Volumes among users.** VMS mounts a volume in one of 4 ways. The way
decides who may use the volume and which table receives its `DISK$label`
name:

- for the system (MOUNT/SYSTEM, the system table)
- for a UIC group (/GROUP, the group table)
- shareable (/SHARE, the job table of each job that mounts it)
- private to one job (no qualifier, the job table)

Each mounted volume carries an `rms.Ownership` (`rms/mountkind.go`). It
holds plain numbers that `rms` keeps and does not interpret: the
`MountKind`, the UIC group of a group volume, the owning PID of a private
volume, and `Jobs`, which has one entry, the master PID of the job, for each
MOUNT that a job performed. The mount count that VMS reports,
UCB$L_MOUNTCNT, counts mounts, not jobs, so a job that mounts a shared
volume twice counts twice. The MOUNT that created a system or group volume
counts as one more until a DISMOUNT removes it (`BaseGone`), so `MountCount`
is `len(Jobs)`, plus that one. `Join` adds a mount (MOUNT/SHARE, of any
volume except a private one), `Leave` removes one, `DropBase` removes the
system or group mount, and `LeaveAll` removes every mount that a job
performed. The volume is dismounted when its count reaches 0.

The decisions belong to corevms and dclcmd, which know about processes:

- **Reach.** Only a private volume is kept from anyone.
  `Environment.VolumeReach` (`corevms/volumes.go`) refuses a process outside
  the process tree of the owner unless the process holds SHARE. RMS turns
  the refusal into `RMS$_DNR`, "device not ready, not mounted, or
  unavailable", with `SS$_DEVALLOC` as its STV (`rms/reach.go`). The same
  rule governs the mount of a tape. rms finds a tape for a process only
  through `lookupTape`, as it finds a disk only through `lookupVolume`, and
  `TestNoUncheckedVolumes` requires a named reason for every other lookup of
  either. A shared volume that the job of the caller has not mounted is
  reached as a system volume is. The `DISK$` name in the job table is a
  convenience, not a key, and the protection of the files decides the rest
  (section 9.13).
- **Allocation.** A private MOUNT allocates the device to the master process
  of the job, in executive mode, so that image rundown does not deallocate
  it. The DISMOUNT that ends the volume deallocates it. SHOW DEVICE/FULL
  reports such a device as "deallocate on dismount".
- **Refusals.** A MOUNT of a device that holds the private volume of another
  job fails with the MOUNT message `%MOUNT-F-DEVALLOC`. A MOUNT of a device
  that holds any other volume, unless it is a MOUNT/SHARE, fails with
  `%MOUNT-F-DEVMOUNT`. Both messages are in facility 114, with the layout
  that VMS uses, not the layout that govax uses for its own messages.
- **Labels.** The system volumes, the group volumes, and the shared
  volumes share one set of labels. A MOUNT/SYSTEM or MOUNT/GROUP of a
  volume whose label one of them has fails with `%MOUNT-F-VOLALRMNT`,
  except that two group volumes of different UIC groups may have one
  label (`MountTable.SameLabel`). A
  MOUNT/SHARE looks for its label before it looks at its device. If a
  system, group, or shared volume with the label is mounted on any
  device, the MOUNT joins that volume (`MountTable.ShareableLabel`,
  `joinSharedLabel` in dclcmd), and the device that the command named is
  not touched. A join gives the job its own `DISK$label` name in its job
  table. A private volume may have any label. A volume that is marked
  for dismount still refuses its label to a MOUNT/SYSTEM or MOUNT/GROUP,
  although its `DISK$label` name is deleted when it is marked. A
  MOUNT/SHARE does not join a marked volume.
- **DISMOUNT** removes one mount. If the job of the caller has a mount, that
  mount is removed, regardless of its kind. Otherwise the system or group
  mount is removed, which needs SYSNAM or GRPNAM. The privilege rules check
  for them (`ruleDismountSystem`, `ruleDismountGroup` in
  `corevms/privrules.go`). A shared volume on which the caller has no mount
  is refused with `%DISM-W-CANNOTDMT` over `SS$_DEVNOTMOUNT`.
- **The job's end.** `dismountJobVolumes` runs when a process is deleted.
  For the master process of a job, it calls `LeaveAll`, and the `DISK$`
  names of the job are deleted. The private volume of a subprocess is not
  dismounted. The volume and its device pass to the master process
  (`passVolumesToMaster`), as on VMS 7.1.

These rules were checked case by case against what VMS 7.1 did, by a probe
that used two jobs and two users on a real VAX. A test replays the probe.

**SET VOLUME.** SET VOLUME and SET SECURITY/CLASS=VOLUME change a mounted
volume through `MountTable.SetVolume` (`rms/setvolume.go`) and the profile
in SECURITY.SYS (`rms/volsecurity.go`). Section 9.1 describes how ods2
rewrites every copy of the home block, and section 9.13 describes who may
make the change. A volume that is mounted `/NOWRITE` refuses the change with
`SS$_WRITLCK`. The mount affects the change in the following ways:

- The home block that the mounted device holds in memory is the mount's view
  of the volume. The `/OWNER_UIC` and `/PROTECTION` qualifiers of a MOUNT
  change that view for one mount only. A SET VOLUME starts from the home
  block on the disk, not from the view, so the overrides of a mount never
  become permanent.
- SHOW DEVICE and the `DVI$_VOLNAM` item of `$GETDVI` show a new label at
  once (`CurrentLabel`). The `DISK$label` logical name, `DVI$_LOGVOLNAM`,
  and the names of the record locks of the open files keep the label that
  the volume was mounted with, as on VMS 7.1. The next mount uses the new
  label.
- Retention times take effect in the services that create, write, and read
  a file (section 9.6).
- Erase on delete takes effect in ods2. When the volume has the erase
  characteristic (INITIALIZE/ERASE, SET VOLUME/ERASE_ON_DELETE), or a file
  has its own (DELETE/ERASE, PURGE/ERASE, SET FILE/ERASE_ON_DELETE), ods2
  writes zeros over each block that a delete or a truncation frees.
- High-water marking changes only the characteristic in the home block.
  ods2 keeps a high-water mark for every file on every volume, and a read
  of a block at or past the mark returns zeros.

**RAM disks**, which have the VMS DECram names `MDA0` and up, are volumes
with a `MemoryImage` as their container (`rms/ramdisk.go`). The memory
belongs to the device, not to a mount, so the mount table keeps a second
map, from device to image. `DefineMemory` (the DCL command
`DEFINE/DEVICE MDA`) creates an image and keeps the total defined size of
all the disks within `vax.ramdisk.limit`. `MountMemory` mounts the image.
Each mount receives a *view* of the image, which is a container whose
`Close` ends only the view. `Volume.Dismount` therefore closes the view as
it would close a file, and the blocks, with the bitmaps and everything else,
stay for the next mount. The first mount initializes a view first, as
`INITIALIZE` would initialize a file (`initializeOptions`, which both
share). The view of a read-only mount is wrapped so that it has no
`WriteBlock`. The images are freed when the unit is defined again and at the
end of the session (`ReleaseMemory`, after `DismountAll`). The site startup
procedure that govax supplies, SYSTARTUP_VMS.COM, creates one RAM disk,
MDA0, for SYS$SCRATCH.

### 9.3 The path from a service call to Go

A program calls an RMS service as it calls any system service, with
`CALLS #1,G^SYS$OPEN` and the address of a FAB in its argument list, and the
system service vector transfers the call into Go (section 10). The corevms
service table has one entry for each RMS service (`corevms/rms.go`):
`$CREATE`, `$OPEN`, `$CONNECT`, `$DISCONNECT`, `$CLOSE`, `$GET`, `$PUT`,
`$FIND`, `$UPDATE`, `$DELETE`, `$TRUNCATE`, `$REWIND`, `$FLUSH`, `$FREE`,
`$RELEASE`, `$WAIT`, `$READ`, `$WRITE`, `$SPACE`, `$NXTVOL`, `$PARSE`,
`$SEARCH`, `$DISPLAY`, `$ERASE`, `$RENAME`, and `$EXTEND`. Each entry is a
small wrapper around the handler in `rms`, which has the same shape as a
service with a different first argument:

```go
// corevms/rms.go, cut down
t.Register(name, func(env *Environment, argv []uint32) (uint32, error) {
	if sts := env.rmsBlockFault(name, argv); sts != 0 {
		return sts, nil // an ill-formed call: R0 only
	}
	ctx := env.rmsContext()
	r0, err := fn(ctx, argv) // rms.SysOpen, rms.SysGet, ...
	env.noteRMSBlockUse(name, argv[0], r0, err)
	if err == nil {
		env.rmsCompletion(name, argv, r0)
	}
	return r0, err
})
```

`rms` cannot accept a `corevms.Environment`, because corevms imports `rms`
and Go forbids an import cycle. Each call therefore builds an `rms.Context`
(`rms/context.go`, filled in by `Environment.rmsContext`). The context holds
the following:

- the memory and CPU of the process
- its open files (`rms.FileTable`)
- its logical names
- its `rms.Session` (the default directory)
- the mount table
- as function fields, what RMS needs from the rest of VMS: the queue of the
  shared terminal (`AwaitTerminal`), mailboxes and NL: (`Devices`), the lock
  database and the PID of the process, a way to wait for a record lock
  (`AwaitLock`), the clock, the I/O counts, and a channel for a user file
  open (`AssignFileChannel`)

A handler reads the FAB or RAB, does its work, stores the status in the STS
field of the block (and the STV field), and returns the same status in R0.
`storeStatus` (`rms/status.go`) does both at once, so a program may check
either. A Go `error` means something else: a field that the memory of the
program cannot supply, such as a FAB on a page that the program cannot read.
The error goes back through the XFC instruction of the service as the
failure of that instruction, which is an access violation, as any
instruction would raise (section 10).

**Ill-formed calls.** "Every RMS service call requires an interface data
structure (FAB or RAB) which is writable in caller's mode and not currently
in use for another operation" (section 2.4.1 of the RMS manual). Before a
service runs, `rmsBlockFault` checks its block (both FABs, for `$RENAME`).
It performs 3 checks:

- The mode of the caller may write the block for its whole length. The check
  uses the protection in the page table entries, as PROBEW tests it, so no
  page is brought in for the test.
- The identification byte of the block, FAB$B_BID or RAB$B_BID, indicates
  the kind of block that the service requires (`$WAIT` accepts either).
- The length byte of the block is not less than the length of the block,
  which is 80 bytes for a FAB and 68 for a RAB.

A call whose block fails the first or second check returns `RMS$_FAB` or
`RMS$_RAB`, and a call whose block fails the length check returns
`RMS$_BLN`. A block is *in use* in two cases. The first is while a service
on it waits (a terminal `$GET` with no line typed, a record lock, a full
mailbox), during which an AST may be delivered to the process. The second is
while an operation on it is `RMS$_PENDING`, until the `$WAIT` that finishes
it. Another call on a block that is in use returns `RMS$_BUSY`. The
exceptions are the waiting call itself, when it runs again from its own
frame, and the `$WAIT`. RMS cannot trust the block of an ill-formed call, so
the status is returned only in R0: nothing is stored in the block, and no
completion routine is called.

**Completion routines.** After the FAB or RAB, an RMS call may name an
*error* and a *success completion routine*, which RMS calls as an AST, with
the address of the block as the AST parameter. For an operation that
completes during the call, section 2.4.3 of the RMS manual states that the
routine "executes prior to returning control from the service call".
`rmsCompletion` queues the AST for the routine that the status selects, in
the mode of the caller, as the service finishes. The engine delivers the AST
at the next instruction boundary, which is still inside the vector entry of
the service, before its RET (section 7.7). The R0 of the service survives
the AST.

**Asynchronous operations.** With FAB$V_ASY or RAB$V_ASY, a program asks a
service to return before its I/O is done, and waits for it later with
`$WAIT`. The govax RMS finishes every operation during the call, with or
without ASY, with one exception: a `$PUT` to a mailbox, which on VMS too is
not done until the message has been read. With ASY, that `$PUT` returns
`RMS$_PENDING`. `$WAIT` then waits for the reader and stores the real
status, and the completion routine of the `$PUT`, which is remembered until
then, is called at the `$WAIT`.

**SET DEBUG RMS** prints the control block of each RMS call as the service
left it (`rms/trace.go`). The following trace is of a program that reads
PARTS.DAT (section 9.1) with `$OPEN`, `$CONNECT`, `$GET` until it fails, and
`$CLOSE`, and that prints each record with LIB$PUT_OUTPUT:

```text
DEBUG(RMS): SYS$OPEN 00000200 name "PARTS.DAT" FAC 02 SHR 00 ORG 00 RFM 02 RAT 02 MRS 0 FOP 00000000 ALQ 1 IFI 0004, RMS$_NORMAL/S (00010001)
DEBUG(RMS): SYS$CONNECT 00000250 ISI 0004 (file, access 02) RAC 0 ROP 00000000 RSZ 0, RMS$_NORMAL/S (00010001)
DEBUG(RMS): SYS$GET 00000250 ISI 0004 (file, access 02) RAC 0 ROP 00000000 RSZ 11 "BOLT 1/4-20", RMS$_NORMAL/S (00010001)
BOLT 1/4-20
DEBUG(RMS): SYS$GET 00000250 ISI 0004 (file, access 02) RAC 0 ROP 00000000 RSZ 10 "NUT 1/4-20", RMS$_NORMAL/S (00010001)
NUT 1/4-20
DEBUG(RMS): SYS$GET 00000250 ISI 0004 (file, access 02) RAC 0 ROP 00000000 RSZ 0, RMS$_EOF/E (0001827A)
DEBUG(RMS): SYS$CLOSE 00000200 name "PARTS.DAT" FAC 02 SHR 00 ORG 00 RFM 02 RAT 02 MRS 0 FOP 00000000 ALQ 1 IFI 0000, RMS$_NORMAL/S (00010001)
```

The `$OPEN` filled in the organization of the file (sequential, 0), its
record format (VAR, 2), its attributes (CR, 2), and its allocation from the
file header, and it returned the IFI, 4. `$CONNECT` copied the IFI to the
ISI of the RAB. The third `$GET` met the end of the file. `$CLOSE` cleared
the IFI. The rest of this section follows those calls through `rms`.

### 9.4 The control blocks

A program describes what it wants in blocks in its own memory, and RMS reads
and writes the fields of those blocks there, at their VMS offsets:

| Block | What it is | Offsets in govax |
| --- | --- | --- |
| FAB, file access block | one file: its name (FNA/FNS) and default name (DNA/DNS), the access wanted (FAC) and the sharing allowed (SHR), organization (ORG), record format (RFM), attributes (RAT), sizes (MRS, ALQ, DEQ, BKS, FSZ), options (FOP); RMS returns the IFI, STS, STV, and the device's characteristics (DEV, SDC) | `rms/fab.go`, from `vmsdef.FABFields` |
| RAB, record access block | one record stream on a FAB's file: the access mode (RAC: sequential, keyed, by RFA), options (ROP), the user buffer (UBF, USZ), the record buffer (RBF, RSZ), the key (KBF, KSZ, KRF), the RFA, a prompt; RMS returns the ISI, STS, STV, RFA, and RSZ | `rms/rab.go`, from `vmsdef.RABFields` |
| NAM, name block | the results of name processing: the expanded and resultant strings and their buffers, the FID, the directory's ID (DID), the device's name (DVI), the FNB bits, the wildcard context (WCC), the related file (RLF) | `rms/nam.go` |
| XABs, extended attribute blocks | a chain from FAB$L_XAB: dates (XABDAT, XABRDT), protection (XABPRO), allocation (XABALL), the file header's characteristics (XABFHC), an indexed file's keys and summary (XABKEY, XABSUM); and, in the chain from RAB$L_XAB, the item list of a terminal read (XABTRM, section 9.11) | `rms/xab.go`, `rms/indexedxab.go`, `rms/eto.go` |

Every field is read when a service needs it, through the page tables of the
process in the current mode (`Context.loadByte`, `storeLongword`, ...), and
written back the same way. Nothing about a FAB or RAB is kept in Go except
what its IFI or ISI names. A string that RMS reads, such as a file name, is
exactly FNS bytes from FNA, and is never NUL-terminated.

The offsets of the FAB and the RAB were checked against the VMS definitions
`$FABDEF` and `$RABDEF`. They are kept in `vmsdef`, where the `.FAB` and
`.RAB` directives of the console assembler read them too, so the two cannot
disagree.

### 9.5 Names

A file name that a program passes to RMS is rarely complete. `PARTS.DAT` has
no device or directory. `SYS$LOGIN:NOTES` has a logical name for its device
and directory, and no type. `[-]` is relative to the directory where the
program is working. *Name processing* converts the name into the *expanded
specification*, such as `DUA1:[000000]PARTS.DAT;`, which names one place to
look. govax has one name processor, `expandNames` in `rms/name.go`, for
every service and for the DCL utilities, which reach it through `expandSpec`
in `logicals.go`. As a result, the same name means the same file wherever it
is typed.

A name is filled in from 4 sources. Each source supplies only the fields
that the sources before it omitted (see FAB$L_DNA and NAM$L_RLF in the RMS
manual):

1. the primary name, FAB$L_FNA, after its logical name is translated
2. the default name, FAB$L_DNA, translated in the same way
3. the resultant string of the *related file* (NAM$L_RLF), which supplies
   the device, directory, name, and type, or with FAB$V_OFP only the name
   and type
4. the process defaults: the device that SYS$DISK names and the default
   directory

A relative directory (`[.SUB]`, `[-]`) is applied to the process's default
directory, and not to a directory that the default name or the related file
supplies. A field that no source supplies stays empty: no name, a type of
`.`, and a version of `;`. Each field is checked as it is scanned
(`scanFields`). A field may contain letters, digits, `$`, `_`, `-`, and the
wildcards. A name or a type has at most 39 characters, and a directory has
at most 8 levels. A root may have 7 levels, and the directory below a root
may have 8 more. Each kind of error has its own status (`RMS$_DEV`,
`RMS$_DIR`, `RMS$_FNM`, `RMS$_TYP`, `RMS$_VER`, `RMS$_SYN`).

**Logical names.** Only the leftmost part of a name is a candidate for
translation: the text before the first colon, or the whole name when it has
no colon. It is a candidate only if it consists of the characters that a
logical name may have. RMS looks the candidate up through LNM$FILE_DEV in
the process's logical name tables (`lnm.Database.TranslateFileSpec`), and
the equivalence string replaces it. The result is then examined again from
the start, up to `LNM$C_MAXDEPTH` times, until nothing translates or the
equivalence string is terminal. A field that both the program and the
translation supply is an error, as on VMS 7.1. A name that begins with `_`
is a physical name and isn't translated.

Four kinds of logical name have rules of their own:

- A **search list** is a name with several equivalence strings. It produces
  several expanded names, one for each element, in order. `$OPEN` tries each
  name until a file is found, and `$SEARCH` searches each in turn.
- A **concealed** name (`DEFINE/TRANSLATION=CONCEALED`) stays in the strings
  that RMS returns. The expanded and resultant strings show `SYS$SYSDEVICE:`
  rather than `_DUA0:`, but the volume is found by the device that the name
  translates to.
- A **rooted directory** is a concealed name that translates to a device and
  a directory that ends in a period, such as `_DUA0:[SYSTEM.]`. That
  directory then looks like the master file directory of a volume:
  `SYS$SYSROOT:[SYSEXE]` is `[SYSTEM.SYSEXE]` on the disk, and `[-]` can't
  go above the root. RMS keeps a name as a device, a root, and a directory
  relative to the root (`parsedName`), and joins them only when it searches
  the volume (`volumeDir`).
- The name of a **process-permanent file**, such as SYS$INPUT (section 8.7),
  ends name processing. Its equivalence string is an escape character and an
  IFI, not a name, and the open goes to that file (`parsedName.Permanent`).

**The default directory** is kept in the process's `rms.Session`
(`rms/session.go`). It consists of `Default`, which is the directory that
SET DEFAULT last set, and the logical name SYS$DISK, which holds the default
device, as on VMS. A new process receives a copy of its creator's session
(`Session.ForProcess`).

**`$PARSE` and `$SEARCH`** (`rms/parse.go`, `search.go`). `$PARSE` is name
processing alone, with its results in a NAM. `$SEARCH` is the search for the
files that match. VMS searches in 2 ways, and govax does both in the way
that a probe of VMS 7.3 showed. In the first way, a name with no wildcard
directory and no search list keeps no context. NAM$L_WCC holds the position
of the directory entry that was last returned, so each `$SEARCH` starts
again from the expanded string. In the second way, a wildcard directory
(`[*]`, `[TEST...]`) or a search list keeps a context, which `$PARSE`
creates and the FileTable holds (`searchState`). NAM$L_WCC then holds the
number of the context. After the last match the status is `RMS$_NMF`. If
nothing matched at all, the status is `RMS$_FNF`.

### 9.6 Opening and closing

**`$OPEN`** (`SysOpen` in `rms/open.go`) works in the same order as VMS:

1. Read FAC and SHR. A FAB that asks for no access is opened for GET.
2. Check the NAM and the XAB chain, and the FOP options that are refused at
   once: FAB$V_PPF (which is for executive mode, and no program's call is in
   executive mode), a user file open whose sharing lets others write without
   FAB$V_UPI, and block I/O whose sharing does the same.
3. If FAB$V_NAM is set, open the file by the FID in the NAM, or by its DID
   and name, and skip name processing.
4. Run name processing. Then try each expanded name in turn (there is more
   than one for a search list). Stop at the first name that opens, or that
   fails for a reason other than a file, a directory, or a volume that isn't
   found. A name leads to one of the following:
   - A process-permanent file. The open is *indirect* (section 8.7): no file
     is opened, and the FAB receives an IFI that names the permanent entry.
   - A file on a labeled tape (section 8.9, `rms/rmstape.go`).
   - A mailbox or NL: (a `RecordDevice` stream, `rms/recdevice.go`).
   - The process's own terminal, such as TTA0:.
   - Otherwise, a file on a volume. RMS finds the mounted volume (`RMS$_DNR`
     if the device holds no volume, `RMS$_DEV` if there is no such device),
     resolves the directory (`RMS$_DNF`), looks up the name and version
     (`RMS$_FNF`), and opens the file by its FID (`openFID`). No version, or
     `;0`, means the highest version, and `;-1` means the one below it.
5. Fill in the FAB from the file's header (ORG, RFM, RAT, MRS, ALQ, ...),
   then the NAM (the expanded and resultant strings, FID, DID, and DVI) and
   the XABs, and store the IFI.

`openFID` opens the file twice, once for each layer of sharing (section
9.9). `MountTable.claimOpen` adds the open to the file's list of RMS
openers, if the access and sharing of every opener allow it. `Volume.Access`
adds it to the accessors of the file system. Either can refuse the open,
which then fails with `RMS$_FLK`, "file currently locked by another user".
The result is a `FileHandle` (`rms/ifi.go`) in the process's `FileTable`,
under a new IFI.

**`$CREATE`** (`rms/create.go`) checks the organization, record format, and
sizes in the FAB, and the XABKEYs and XABALLs of an indexed file, in the
same order as VMS. It then creates the file
(`Volume.CreateFileVersionWith`): a version number, a header with the record
attributes, and an entry in the directory. The version is the next one above
the highest in the directory, or the version that the name specifies. With
FAB$V_MXV, it is whichever of those two is higher. FAB$V_CIF opens a file
that already exists instead of creating one. FAB$V_TMP and FAB$V_TMD create
a file with no directory entry, and with FAB$V_TMD the file is deleted when
it is closed.

**The file table.** A `FileHandle` is one open file. It holds the following:

- the shared `volume.File` and the `volume.Access` of this open
- the FAC and SHR that the file was opened with
- the open's place among the RMS openers
- the state of its stream (section 9.7)
- its record locks
- for a relative or an indexed file, the state of that organization

`FileTable.Alloc` returns the lowest IFI from 4 up that is not in use. (No
probe has recorded which IFIs the VMS RMS assigns to the files of an image.)
A service that receives a FAB whose IFI no open assigned, because the FAB
was never opened or is already closed, returns `RMS$_IFI`.

**`$CLOSE`** does the following, in order:

1. It writes what the stream still holds to the volume (the last partial
   block of a `Writer`), and it writes the end of file and the longest
   record to the header.
2. For a file that was opened for writing, it sets the revision date and
   count, and applies an XABPRO. The date and count come from an XABRDT that
   the FAB names. Without one, the date is the current time and the count is
   one more than before.
3. It ends the file system access and the RMS claim, and clears the IFI.

The header is written back to the disk when the last accessor deaccesses the
file. A file that was deleted while it was open is deleted at that time. At
image rundown, `FileTable.Rundown` closes every file that the image left
open and writes its records, as the RMS rundown of VMS does. The
process-permanent files stay open.

On a volume that has retention times (SET VOLUME/RETENTION), these services
also maintain the expiration date of each file (`rms/retention.go`). A new
file expires at its creation time plus the maximum retention, and a file
that was written expires at its revision time plus the maximum. An open for
reading moves the date, to the time of the read plus the maximum, only when
the date is nearer than the minimum retention.

### 9.7 Records

**`$CONNECT`** (`rms/connect.go`) starts a record stream. It copies the IFI
of the FAB to the ISI of the RAB, and *arms* the file for the access that
FAC requested: an `odsrms.Reader` for GET, an `odsrms.Writer` for PUT, and
both when FAC requests both. A relative or an indexed file has no Reader or
Writer, because its stream belongs to its own organization (section 9.8).
govax keeps one stream for each open file, so a second RAB that is connected
to the same FAB continues the stream of the first RAB instead of starting
another.

**The stream's context** (`rms/stream.go`) is what a stream remembers
between operations, as section 8.6 of the *Guide to OpenVMS File
Applications* describes it (Table 8-3). govax keeps it as 2 positions, which
are byte offsets in the file:

- The **current record** is the record that the last successful `$GET` or
  `$FIND` reached. `$UPDATE`, `$DELETE`, and `$TRUNCATE` act on it. After
  any other operation, and after any failure, there is no current record.
- The **next record** is where a sequential `$GET` or `$FIND` reads. After
  `$CONNECT` it is the first record, or the end of the file with RAB$V_EOF.
  After a `$GET` it is the record after the current record. After a `$PUT`
  it is the end of the file. A `$GET` that immediately follows a `$FIND`
  reads the record that the `$FIND` found.

**`$GET`** (`rms/get.go`) reads the record that RAB$B_RAC selects: the next
record, or with RAB$C_RFA the record at RAB$W_RFA. It copies the record into
the *user buffer*, which is RAB$W_USZ bytes at RAB$L_UBF. `$GET` requires a
user buffer. Without one, it returns `RMS$_UBF` or `RMS$_USZ` before it
reads any record. A record that is longer than the buffer is truncated to
the size of the buffer, and `$GET` returns `RMS$_RTB`, a warning whose STV
is the whole size of the record. `$GET` stores the length that it copied in
RAB$W_RSZ, the address of the buffer in RAB$L_RBF, and the RFA of the record
in RAB$W_RFA.

A `$GET` from the program in section 9.3 therefore follows this path:

1. The wrapper builds a Context and calls `rms.SysGet`. `SysGet` reads the
   ISI in the RAB, which is 4, and finds the FileHandle in the FileTable.
2. The stream isn't a tape file, a terminal, a mailbox, or a relative or
   indexed file. `locate` (`stream.go`) therefore selects the offset of the
   next record and asks the handle's Reader for the record at that offset
   (steps 3 and 4). If the stream locks records (section 9.9), `locate` then
   locks the record that it read.
3. The Reader (`rms/reader.go` in ods2) needs block 1 of the file, and asks
   the `volume.File` for it. `ReadBlock` walks the extents to find an LBN
   and reads that block of the container, which is one host `ReadAt` of 512
   bytes.
4. The Reader reads the length word, which is 11, and the 11 bytes after it.
5. `storeRecordStatus` copies those bytes into the program's buffer through
   the process's page tables, stores RSZ, RBF, and STS, and returns
   `RMS$_NORMAL` as R0.

**`$PUT`** (`rms/put.go`) writes RAB$W_RSZ bytes from RAB$L_RBF. On a
sequential file, a record can be written only at the end, when the next
record is the end of the file. Anywhere else, `$PUT` returns `RMS$_NEF`,
unless RAB$V_TPT truncates the file at that point first. Truncation needs
FAB$V_TRN access, and without it `$PUT` returns `RMS$_FAC`. The Writer
frames the record according to the record format. It keeps a partial block
in memory and writes each block when the block fills. A file that other
openers also have open is written through: each record is on the disk, with
the end of file moved past it, before `$PUT` returns, so that the other
streams see the record.

The other record services work on the stream and its current record:

- **`$FIND`** locates a record without copying it.
- **`$UPDATE`** rewrites the current record in place. On a sequential file
  the new record must have the same length, except that a record of a stream
  file may change length, as on VMS.
- **`$DELETE`** returns `RMS$_IOP` on a sequential file, as on VMS.
- **`$TRUNCATE`** ends the file at the current record.
- **`$REWIND`** starts the stream again.
- **`$FLUSH`** writes what the stream holds.

On a sequential file of fixed-length records, a program may also reach a
record by its number (RAB$C_KEY, with the number at RAB$L_KBF;
`rms/keyed.go`, `keyedput.go`).

### 9.8 Relative and indexed files

A **relative file** (`rms/relative.go`) is a row of numbered cells. Each
cell holds one record, and the first cell is record 1. A program reaches a
record by its number, or in sequence, which skips the cells that hold no
record. Block 1 is the prologue, which holds the number of the first data
block, the maximum record number, the end of file, and a checksum. The cells
follow in buckets of FAB$B_BKS blocks. Each cell is a control byte (never
used, a record, or a deleted record) followed by room for the largest
record. No manual describes the layout. It was read from files that VMS 7.1
created, and the files that govax creates match them byte for byte. RMS
reads and writes the blocks of the cells itself, through the `volume.File`,
without an ods2 Reader.

An **indexed file** keeps its records in the order of one or more keys, so
that a program can ask for "the record whose part number is 1234". The
`internal/isam` package, which knows nothing of RMS or of VAX memory,
implements the structure of the file:

- The file is divided into *buckets* of 1 to 63 blocks each. A bucket is the
  unit of I/O for RMS. The first blocks are the *prolog*. It holds a *key
  descriptor* for each key (where the key is in a record, its type, and its
  root bucket) and an *area descriptor* for each area (a set of buckets of
  one size).
- Each key has a tree of buckets. Level 0 is the data level, and each level
  above it is an index whose entries mean "the highest key in that bucket
  below". The buckets of every level are also chained in key order, so
  reading in sequence never goes back up the tree.
- Key 0, the primary key, keeps the records themselves in its level 0. Each
  alternate key keeps *SIDRs* in its level 0. A SIDR is a key value and
  pointers to the records that have that value.
- A record's RFA is the bucket that the record was first written into and an
  ID that is unique in that bucket. The RFA never changes. When a split
  moves a record, the old bucket keeps an *RRV*, a record reference vector,
  which records where the record went. That is why the pointers of an
  alternate key, and an RFA that a program kept, still work after the file
  grows.

`isam` finds records, reads them in order, adds them (splitting full buckets
and adding index levels), updates them, and deletes them, all through a
`Blocks` interface. `rms/indexed.go` connects it to RMS. It checks the FAB,
XABKEYs, and XABALLs of a `$CREATE` in the same order as VMS and converts
them into an `isam.Spec`, and it supplies the blocks that isam reads and
writes, which are the blocks of the volume file. `indexedrecords.go` holds
the record services for an indexed file: `$GET`, `$FIND`, `$PUT`, `$UPDATE`,
`$DELETE`, and `$REWIND`. A record is reached in one of 3 ways:

- by key, where RAB$B_KRF is the key, KBF and KSZ specify its value, and the
  KGE and KGT options of ROP mean "equal or greater" and "greater"
- in sequence on the key of reference
- by RFA

govax reads only Prolog 3 files, by the author's choice. An open of a file
with an older prolog returns `RMS$_PLV`.

### 9.9 Sharing a file

Several processes may have one file open at once. RMS decides in 2 layers
what each of them may do with the file, as the VMS RMS does.

**The RMS rule** (`rms/sharing.go`) is the rule in section 7.1.2 of the
*Guide to OpenVMS File Applications* (Tables 7-3 and 7-4). It is stated in
terms of the record operations: GET, PUT, UPDATE, and DELETE. An open *asks*
for the operations that its FAB$B_FAC names, and for GET whenever it asks
for any operation. It *allows* other openers the operations that its
FAB$B_SHR names. With FAB$V_NIL it allows none. With an SHR of 0, it allows
reading if it only reads, and nothing if it writes. A new opener may join if
every operation that it asks for is one that each current opener allows, and
every operation that each current opener has is one that the new opener
allows:

```go
// rms/sharing.go
func (a opener) compatible(b opener) bool {
	return a.access&^b.share == 0 && b.access&^a.share == 0
}
```

The entry of each volume in the mount table keeps the list of openers of
every open file, by FID (`claimOpen`).

**The file system's rule** (`volume.Access` in ods2) is coarser, as the rule
of the VMS ACP is. An accessor either writes or doesn't, and it may deny
reading or writing to others. Every RMS open is also such an access, derived
from its RMS access and sharing (`accessMode`). So is a program's own
`IO$_ACCESS` through the disk driver (section 8.5). This layer arbitrates
between the two kinds of access, and a `$QIO` that it refuses returns
`SS$_ACCONFLICT`.

While a file is accessed, every accessor shares one `volume.File`, with one
header, one map, and one end of file, as the accessors on VMS share one
*file control block*. The other accessors therefore read what one process
appends and extends. A file that is deleted while it is open loses its
directory entry at once, but it keeps its blocks until its last accessor
deaccesses it.

**Record locks** (`rms/recordlock.go`). In a file that others may write, RMS
locks each record that a stream reads, so that no other stream can change or
delete the record while this stream holds it. Others may write the file when
the SHR of the open includes PUT, UPD, or DEL and does not include
FAB$V_UPI, which turns RMS locking off. The locks are real locks in the
system's lock database (the `lck` package, section 7.9), just as the VMS RMS
uses the VMS lock manager. The record locks of each stream are sublocks of a
null-mode lock on the file. The file's lock is named by the volume and the
FID, and each record's lock is named by its RFA. The locks are requested in
executive mode, so that image rundown leaves them for the close of the file.
RAB$L_ROP specifies how a record is locked:

| Option | Effect |
| --- | --- |
| (none) | exclusive: no other stream may lock the record |
| RAB$V_RLK | a write lock: others may still read it, without a lock |
| RAB$V_REA | a read lock: others may read-lock it too |
| RAB$V_NLK | no lock, only a query: `RMS$_RLK` if someone holds it exclusively |
| RAB$V_RRL | a locked record is read anyway, without a lock |
| RAB$V_WAT | wait for a locked record (`RMS$_OK_WAT`); with RAB$V_TMO, for at most RAB$B_TMO seconds (`RMS$_TMO`) |
| RAB$V_ULK | locks stay until `$FREE`, `$RELEASE`, or the close |

When a lock is refused, `$GET` returns `RMS$_RLK`, and the record isn't
consumed: the next `$GET` tries the same record again. A `$GET` that waits
for a lock waits as any service waits (section 7.6). It returns `ErrWait`,
and its process waits in the scheduler. When the lock is granted, the grant
is delivered to the stream's notifier, which makes the process computable.
The `$GET` then runs again and finds that it holds the lock.

### 9.10 Block I/O

A program that wants the blocks of a file can reach them in 3 ways:

- **Block I/O** (`rms/blockio.go`). With FAB$V_BIO, or with FAB$V_BRO and
  RAB$V_BIO, `$READ` and `$WRITE` transfer the virtual blocks of the file,
  starting at the block in RAB$L_BKT. A BKT of 0 means the block after the
  last transfer. `$READ` transfers RAB$W_USZ bytes, and `$WRITE` transfers
  RAB$W_RSZ bytes. A read transfers whole blocks, as far as the block that
  holds the end of file, but its RAB$W_RSZ counts only the bytes before the
  end of file, so a file of 20 bytes reads as 20 bytes. Reading needs
  FAB$V_GET as well: with BIO alone, `$READ` returns `RMS$_FAC`. A record
  operation on a block stream returns `RMS$_IOP`. `$SPACE` moves the
  position of a block stream by RAB$L_BKT blocks, forward or back, and
  stores the number of blocks that it skipped in RAB$L_STV. That service is
  intended mainly for files on tape (section 8.9).
- **User file open** (`rms/ufo.go`). With FAB$V_UFO, `$OPEN` or `$CREATE`
  finds the file, checks access and sharing, and fills in the NAM and the
  XABs. RMS then leaves the file to the program: the file stays accessed on
  a new I/O channel, whose number is in FAB$L_STV, and the program reads and
  writes it with `$QIO` or maps it with `$CRMPSC`. In govax, the access of
  the open moves from the file table to an `rms.ACPFile` (`rms/acp.go`), the
  same kind of access that a disk `IO$_ACCESS` creates, and corevms puts it
  on the channel.
- **The `$QIO` of a disk** functions (section 8.5), which call the ACP
  routines in `rms/acp*.go`. The functions access a file by FID or by
  directory and name, read and write virtual blocks, create, delete, and
  extend a file, and read and write its attributes. Each works through ods2,
  and each ods2 error is converted into an `SS$_` status.

### 9.11 Terminals, mailboxes, and process-permanent files

RMS reaches 3 things that aren't files:

- **The terminal** (`rms/terminal.go`, `rms/termrecord.go`), named TT:, by
  its device name (such as TTA0:), or through a logical name. A `$GET` is
  one terminal read, and the options of the RAB are its modifiers:
  - RAB$V_PMT writes the prompt, which is RAB$B_PSZ bytes at RAB$L_PBF. The
    prompt is written at the left margin, with no carriage return of its
    own.
  - RAB$V_CVT converts letters to uppercase.
  - RAB$V_RNE turns the echo off.
  - RAB$V_RNF passes Ctrl/U, Ctrl/R, and DELETE through to the program. Each
    of them then ends the record, as a terminator of the default set.
  - RAB$V_PTA purges the type-ahead buffer.
  - RAB$V_CCO cancels Ctrl/O.
  - RAB$V_TMO limits the time before the first key, and then between keys,
    to RAB$B_TMO seconds. When the time runs out, `$GET` returns `RMS$_TMO`
    with what was typed.

  On success, RAB$L_STV is the second longword of the read's IOSB: the
  terminator, with its size in the high word. RAB$W_RSZ is the length of the
  data. A terminator of a single character isn't stored in the buffer. An
  escape sequence is stored, after the data.

  RMS reads into a buffer of its own, whose size is the larger of the size
  of the user buffer and the width of the terminal. For a record that is
  longer than RAB$W_USZ, `$GET` returns `RMS$_RTB` with the whole length in
  RAB$L_STV, and the rest of the record is lost. For a record that fills the
  RMS buffer, `$GET` returns `RMS$_TNS`. A Ctrl/Z with nothing typed before
  it returns `RMS$_EOF`. After text, Ctrl/Z ends the record, and the next
  `$GET` returns `RMS$_EOF` at once.

  With RAB$V_ETO, the options of the RAB are ignored, and the item list of
  the XABTRM in the chain from RAB$L_XAB describes the read, as the item
  list of an item-list `$QIO` does (`rms/eto.go`). The driver converts the
  list into the same read (`TerminalItems` in `corevms`), and RAB$L_STV is
  again the second longword of the read's IOSB. If the chain has no XABTRM,
  `$GET` returns `RMS$_XNF`. If the driver refuses the item list, `$GET`
  returns `RMS$_SYS`.

  A `$GET` reads through the queue of the shared terminal (section 7.12), so
  a process waits its turn. A `$PUT` writes a line, according to the
  carriage control of the file.
- **Mailboxes and NL:** (`rms/recdevice.go`) are streams on the same Go
  state that the mailbox and null drivers use (section 8.5). A `$PUT` writes
  a message, and it is complete when the message is read. A `$GET` reads one
  message, and returns `RMS$_EOF` for an end-of-file message. A `$CLOSE`
  of a mailbox that was opened for `$PUT` sends an end-of-file message
  (`IO$_WRITEOF`) and doesn't wait for a reader, so the reader of a
  mailbox sees the end of each writer's file. NL: is always at its end
  of file.
- **Process-permanent files** are the files that a process keeps open from
  one image to the next (section 8.7). When an image calls `$OPEN` for
  SYS$OUTPUT, nothing is opened. The IFI that it receives is *indirect*,
  with the PPF bit set, and every `$GET` and `$PUT` through it works on the
  one stream of the permanent entry (`rms/ppfaccess.go`; section 6.6 of the
  *Guide to OpenVMS File Applications*). `$DISPLAY` of an indirect IFI shows
  the file behind it. `$REWIND` returns `RMS$_IOP`, `$ERASE` returns
  `RMS$_IFI`, and a `$GET` or `$FIND` of SYS$OUTPUT returns `RMS$_FAC`, as
  VMS 7.1 returned them. A file that the DCL OPEN command holds is reached
  in the same way, through its logical name. A `$GET` continues from where
  the DCL READ command stopped, and the fixed control of a VFC record goes
  to RAB$L_RHB, as for any VFC file. An `$OPEN` of an indexed file that DCL
  holds returns `RMS$_ORG`, as TYPE of such a file showed on VMS 7.1. govax
  refuses a relative file in the same way, which was not checked on VMS.

None of the three is a file, but `$OPEN` reports file attributes for each
of them, as VMS 7.1 does: a sequential organization, variable-length
records (`FAB$C_VAR`), and a maximum record size of 0. The record
attributes stay as the program set them. FAB$L_DEV holds the
characteristics of the device, with DEV$M_REC set. A program that opens
whatever file it is given, and then chooses between records and blocks by
the record format, therefore reads these devices by records.

A program can still connect a stream for block I/O (RAB$V_BIO) and call
`$READ` (`rms/deviceread.go`). The device has no blocks, so RMS asks the
driver for one read of RAB$W_USZ bytes:

- At the terminal, `$READ` returns a line, and RAB$L_STV is 0. A Ctrl/Z is
  a line of no characters, so `$READ` of a terminal never returns
  `RMS$_EOF`.
- At NL:, `$READ` returns `RMS$_EOF`.
- At a mailbox, the driver refuses a read that is longer than the largest
  message of the mailbox. `$READ` then returns `RMS$_SYS`, with
  `SS$_MBTOOSML` in RAB$L_STV.
- Through an indirect IFI, `$READ` returns `RMS$_IOP`.

A `$GET` of a message from a mailbox stores the PID of the writer in
RAB$L_STV. That value is the second longword of the read's IOSB, as the
terminator is for a terminal.

### 9.12 Host files

The RMS services that a program calls reach only volumes, tapes, the
terminal, mailboxes, and NL:. A name whose device has no volume mounted
returns `RMS$_DNR`, regardless of the files that the host has. A VMS program
can't reach the host's file system through RMS.

The commands that are part of govax can. The DCL utilities, MACRO, LINK,
LIBRARY, and the other commands accept file names that a user types, and
such a name may mean a host file. `Session.Locate` (`rms/location.go`)
decides by the syntax of the name:

1. A name that is given with `/HOST`, or that contains a `/` or a `\` (which
   must be typed in quotes), or that has a one-letter drive prefix (`C:`),
   is a host path.
2. A name in VMS syntax, with a bracketed directory, or with a device or
   logical name of 2 or more characters before a colon, is a file on a
   volume. A logical name that leads to no mounted volume is an error, not a
   host file.
3. A name with no punctuation that is a logical name stands for its
   translation, as RMS treats it (`locateLogical`), and the translation is
   placed by these rules. As a result, a default type that the command adds
   as text, such as the `.COM` that @ adds, is added to the translation and
   not to the logical name.
4. A bare name, such as `HELLO.MAR`, is a file on a volume when a SET
   DEFAULT to a volume is in effect, and a host file otherwise.

A name in VMS syntax whose device is a tape drive with a labeled mount is a
file on that tape (section 8.9). A name that is placed on the host has a
leading `~` replaced by the home directory, as a shell replaces it.
`internal/hostpath` holds that rule, and every part of govax that reads a
host path uses it.

`rms/recordfile.go` reads and writes records on either side
(`ReadRecordFile`, `CreateRecordFile`). The form of a host file depends on
its content:

- A host file of text is lines.
- A host file that holds the records of an object module has the VAR layout
  of ODS-2, so its bytes are the same as a copy of the blocks of the volume
  file.
- An image is its blocks.

COPY writes a host file in the record format that the user specifies with
`/RECORD_FORMAT` and the related qualifiers, because a host file can't
indicate what records it holds.

A program reaches the host in 3 ways:

- through the `HFS$` routines of HFSRTL, the host file library that only
  govax has (`internal/hfsrtl`)
- through `open` and the related routines of the C library, which use the
  console's `EXE$OPEN` shim
- through RUN of an image, which may be a host file

Every open of the content of a host file, by a program or by a command, goes
through `internal/hfs`, the host file layer. That includes the whole-file
reads and writes of RMS, the host output of COPY, the save sets of BACKUP,
the DCL OPEN command, and the hold that LIBRARY keeps on a library that it
changes. Each open is one of the file's openers in one table, which the
mount table holds. The openers are arbitrated by the RMS sharing rule, with
files matched by their host identity (`hfs/sharing.go`). A command that
reads a host file while a program writes it therefore receives `RMS$_FLK`,
as it would for a file on a volume. A command outside RMS reaches a host
file only through RMS (`Session.HostStat`, `ReadHostFile`, `HostContext`) or
through `hfs`. A file that is written whole (ModeWrite in `hfs`) is written
to a temporary file beside it, and the temporary file is renamed over it at
the close. The writer's claim is on the new file, so the readers of the old
file don't block it, just as on a volume the readers of an old version don't
block the creator of a new version.

Three kinds of host file are the exceptions, and are opened without `hfs`:

- the files that govax reads for itself (its configuration files)
- the input and output of SPAWN/HOST, which the host program uses directly
- the file of a running image, which the image activator keeps open as a
  page source for as long as a section maps it

`hfs` also converts a host error into the RMS condition that has the same
meaning (`hfs/status.go`). A missing file is `RMS$_FNF`, or `RMS$_DNF` when
its directory is missing. A permission error is `RMS$_PRV`, a full disk is
`RMS$_FUL`, and so on. An error that matches nothing is `RMS$_DEV`. Only an
error for which RMS has no condition receives a condition of the HFS
facility (`HFS-E-ISDIR`, "file is a directory"). As a result, a program,
TYPE.EXE, and the Go commands all show `-RMS-E-FNF` for a missing host file,
as they do for a file on a volume.

A message names a host file by its path in double quotes, as the path may be
typed on a command line (`rms.QuoteHost`), so that it can't be mistaken for
a VMS file name. The condition follows the message on a line of its own, as
VMS shows a second condition:

```text
%COPY-E-OPENIN, error opening "./notes.txt" as input
-RMS-E-FNF, file not found
```

A Go command builds those lines from the error that it was given
(`rms.Session.Condition`, `rms.CauseLines`), and never shows the text of the
Go error itself. A failure that isn't about a file follows the same form.
The govax message comes first, and the reason follows on a line of its own,
`-GOVAX-I-REASON, ...` (`vmserrors.Reason`). The configuration key
`vax.messages.cause` adds the Go error on a last line,
`-GOVAX-I-CAUSE, ...`, for debugging.

**Access to the host.** VMS has no host, so no VMS rule specifies who may
reach it. govax has a rule of its own: when the configuration key
`vax.sysprv.host` is true, only a process that holds SYSPRV may reach the
host. It is one of the privilege rules (section 7.14), and RMS reaches it in
the same way as it reaches the process's credentials:
`Environment.UseSession` sets the `HostAccess` of the session, which is a
function that calls `Environment.HostAllowed`. `Locate` calls `Side`, which
applies the 4 rules above, and then asks that question when the result is a
host file. A refusal is a `*DeniedError` with `Host` set. Every command that
shows a protection refusal for a file on a volume (`rms.IsDenied`: OPENIN or
OPENOUT, then `-RMS-E-PRV`) therefore shows this refusal too, with no code
of its own. Callers are of 3 kinds:

- A caller that opens what it places calls `Locate`.
- A caller that creates a file calls `LocateOutput`, which is the same
  except that it marks the refusal as the refusal of an output file.
- A caller that only asks which side a name is on, or that refuses a host
  file regardless of who asks (DUMP, INSTALL, SET SECURITY), calls `Side`,
  so a question is never refused.

A path that reaches the host without a name that RMS places asks
`Session.MayUseHost`, or asks the gate itself. `EXE$OPEN` and the `HFS$`
routines ask through the `MayUse` of an `hfs.Context`
(`Environment.HostContext`). The DCL commands SPAWN/HOST, MOUNT, and
INITIALIZE/CONTAINER ask `Environment.HostCommandAllowed`. ASM falls back to
the console's search path for a bare name. When the process may not use the
host, ASM reads only the places that the configuration names
(`respath.Resolver.ReadConfigured`). `TestNoUncheckedHostAccess`
(`corevms/hostunchecked_test.go`) checks every function under `internal`
that opens, creates, or runs something on the host against a list. The list
states the reason for each function: the function asks the gate, or it
receives a location that was already placed, or it reaches a file that govax
uses for itself (the system volume, the authorization file, the page file,
the configured library directories, and the editor and scratch copy of
EDIT). The host context of RMS itself (`Session.hostContext`, and
`HostContext` and `HostStat`, which use it) carries the same question as its
`MayUse`. A name that `Locate` placed has already passed the question. A
command that only looks at a host file without placing it is refused there
too: the messages of DIRECTORY and DELETE for a host name, the host search
of F$SEARCH, and F$FILE_ATTRIBUTES. Otherwise, a refused process could learn
whether a file exists from whether it received "not found" or "not
supported". When the key is off, nothing is asked and nothing is traced.

**A multiuser system's lock.** A multiuser system turns the key on
regardless of the configuration, and adds a second rule ahead of it for the
users who log in from outside. Each job carries an origin mark, `Job.remote`
(`Environment.RemoteOrigin`). An interactive login at an SSH or web unit
sets it (`startSession`, class `JobRemote`), and a login at the console
doesn't. A subprocess shares the mark of its job, and the new job of a
detached process copies the mark of its creator (`newDetachedProcess`). The
process of a batch job receives the mark of its queue entry, which
`SubmitJob` records as `jobqueue.Job.Local`. An entry with no record is
remote. When the configuration key `vax.multiuser.host` is false, which is
its default, the machine sets `System.HostLocked`. `HostAllowed` and
`HostCommandAllowed` then ask `hostLocked` first, and the process of a
remote job receives SS$_NOPRIV before any privilege is examined. That is the
same status that a missing SYSPRV produces, so the user learns nothing more.
`SET DEBUG PRIVILEGES` traces "HOST_FILE (needs vax.multiuser.host true)".
Every path above reaches one of the two functions, so the lock needs no code
of its own anywhere else.

**Privileged accounts and remote logins.** The lock examines the process
that asks for the host. It does not examine the files that a local process
runs. A console login runs the procedure that `SYS$SYLOGIN` names and then
the login procedure of the account, and each command runs an image from the
system volume. A remote user who can change one of those files, or a logical
name that finds one, therefore reaches the host at the next console login.
The configuration key `vax.multiuser.unprivileged` closes that route, and
the machine reads it into `System.RemoteUnprivileged`
(`corevms/remoteprivilege.go`). When the key is true, the rule
`RemoteRules.Refuses` refuses a remote login to 2 kinds of account. The
first holds, authorized or by default, a privilege in the mask
`RemoteWithheld`: the 13 privileges that the *Guide to System Security*
places in the category "All", with GRPNAM and GRPPRV. The second has a UIC
group of MAXSYSGROUP or lower, which gives system access to every file with
no privilege. The rule is applied in 3 places:

- The password check of the SSH and web listeners (`RemoteRules.Check`)
  returns the same refusal as for a disabled account, at the same cost.
- `StartInteractive` refuses a session of class `JobRemote` with
  LGI$_RESTRICT.
- `startBatchJob` refuses a job that a remote process submitted, and
  `$CREPRC` refuses a detached LOGINOUT that a remote process runs.

The login is refused, and not allowed without the privileges, because a
remote session writes the files of its own account. The console login of
the same account would then run them with every privilege that the account
holds. As a second defense, `LogIn` removes the `RemoteWithheld` privileges
from the authorized and default masks of every login of a remote job
(`withholdRemote`), so `$SETPRV` can't enable one. A console login is never
affected.

### 9.13 File access checks

Every file and directory on a volume has a **security profile** in its
header. The profile consists of an owner UIC, a 16-bit protection code, and
an access control list of ACEs in the ACL area of the header. The protection
code has 4 categories (SYSTEM, OWNER, GROUP, and WORLD) of 4 bits each, and
a set bit *denies* read, write, execute, or delete access. Three packages
share the work of deciding whether a process may perform an operation on a
file or a directory.

**The rule** is in `internal/security`, which is plain Go that knows nothing
of files. `Check(creds, profile, want)` accepts the `Credentials` of a
process (its UIC, its rights identifiers, its privileges, and MAXSYSGROUP)
and the `Profile` of an object. It returns a `Decision`: the access that the
process has, and what granted it. The function follows the sequence in the
*Guide to System Security*, as VMS 7.1 was found to apply it:

1. The first identifier ACE for which the process holds every identifier
   decides the access, except that the SYSTEM and OWNER fields still count.
2. If no ACE matches, each category that the process is in adds its field.
3. The SYSTEM and OWNER categories receive control access, but never to an
   object that `[0,0]` owns.
4. The privileges BYPASS, SYSPRV, GRPPRV, and READALL are applied last.

Mailboxes, global sections, and common event flag clusters use the same
function (section 7.9). `CanChangeOwner` is the rule for giving an object a
new owner. `acetext.go` converts ACEs to the text that VMS uses and back,
and `acledit.go` holds the list editing that the ACL services share (a
position, matching, adding, and deleting).

**The access that each operation needs** is decided by RMS, in
`rms/access.go`:

- An open for reading needs R access to the file. An open for writing needs
  R and W, and an erase needs D.
- To reach `[A.B]X.DAT`, each directory on the way needs R or E (a lookup).
- A wildcard search needs R access to the directory (a listing).
- A create, an erase, or a rename needs R and W access to the directory that
  it changes.

The services (`$OPEN`, `$CREATE`, `$ERASE`, `$RENAME`, `$SEARCH`, `$PARSE`,
`$DISPLAY`) and the ACP functions (`IO$_ACCESS`, `IO$_CREATE`, `IO$_DELETE`,
`IO$_MODIFY`) make their checks there, and the image activator asks for R or
E. The DCL utilities find files with the search that ods2 provides and open
them by file ID, so they go through `rms/utilaccess.go` instead
(`globChecked`, `openChecked`). There, a refusal is a `DeniedError`, which
each utility reports in its own words. `TestNoUncheckedAccess` prevents new
code from reaching ods2 without passing through this layer. A process with
BYPASS is never refused, so its checks are skipped unless
`SET DEBUG PROTECTION` is tracing them.

**A new file's profile** comes from `newFileProfile`. The protection is that
of the previous version of the file. If there is no previous version, it is
the protection in the directory's default protection ACE, and if there is no
such ACE, it is the process's default (`Process.DefaultProtection`, which
comes from `vax.sysgen.rms_fileprot` and `$SETDFPROT`). The owner and
protection of an XABPRO override those. The ACL comes from the previous
version, or else from the `OPTIONS=DEFAULT` ACEs of the directory.

**The security services** reach the same profiles from a program. To these
services, a file is an `rms.SecurityObject` (`rms/secobject.go`), which is
found by name or by the channel that the file is accessed on, and which
knows whether its process may read or change its profile. `$CHKPRO`
(`corevms/chkpro.go`) checks a profile that the caller describes entirely by
items. `$GET_SECURITY` and `$SET_SECURITY` (`corevms/getsecurity.go`) read
and change a profile through items, with a context that carries a position
in the ACL from call to call. Devices, volumes, logical name tables, and
security classes are objects for these two services as well
(`secobjects.go`). On VMS, `$PARSE_ACL`, `$FORMAT_ACL`, `$CHANGE_ACL`, and
`$CHECK_ACCESS` are in SECURESHR.EXE. In govax they are therefore routines
of a shareable image, `internal/securertl`, at the transfer vector offsets
that a program linked on VMS holds.

**The volume's profile** comes first. Before any of the checks of a file,
`may` asks the volume (`rms/volaccess.go`, `volumeAllows`). The R or E
access of a file needs the R access of the volume, its W needs the volume's
W, and its D needs the volume's D. A new file or directory needs the
volume's C as well (the fourth volume access on VMS is CREATE, in place of
the execute access of a file). The check is `security.Check` again. It uses
the owner and protection of the volume as the mount sees them (the
`/OWNER_UIC` or `/PROTECTION` of a mount replaces the value in the home
block) and the ACL from SECURITY.SYS, which the mount table keeps for each
volume from the time of the mount. A volume that the govax INITIALIZE
command creates grants everything, with protection 0, and then the check
costs one comparison. A process with BYPASS skips the volume check as it
skips the check of the file, so the work that govax does for itself, which
runs with BYPASS, is never stopped by the protection of a volume. Changing
the profile requires control of the volume: its owner, the SYSTEM category,
the CONTROL access of an ACE, or VOLPRO, which also needs SYSNAM for a
volume that is mounted for the whole system. SET VOLUME asks only for the
control that the protection code grants, as VMS 7.1 was found to do.

### 9.14 Disk quotas

A volume can limit the number of blocks that the files of each owner use.
VMS keeps the limits, and the usage of each owner, in one file,
`[000000]QUOTA.SYS;1`. The file has a record of 32 bytes for each owner, 16
records to a block:

| Offset | Field | What |
| --- | --- | --- |
| 0 | `DQF$L_FLAGS` | `DQF$V_ACTIVE` (bit 0) marks a record in use; a cleared one is a free slot |
| 4 | `DQF$L_UIC` | the owner: a UIC, or a general identifier's value |
| 8 | `DQF$L_USAGE` | the blocks the owner's files take now |
| 12 | `DQF$L_PERMQUOTA` | the permanent quota: how many it may take |
| 16 | `DQF$L_OVERDRAFT` | how far past the quota an open file may go |
| 20 | | reserved, 12 bytes of zeros |

The record for [0,0] holds the limits that a new record receives by default.
An owner is charged for every block that the headers of its files map, and
one block for each header. An extension header is charged to the owner of
its primary header. ods2 maintains the file (`volume.QuotaFile`). It finds,
adds, modifies, and removes records by a selector and a context, and its
`Rebuild` counts the usage of every owner again from the headers
(`CountOwnerUsage`).

**On and off.** The quotas of a volume are on while its mount holds
QUOTA.SYS open (`rms/quota.go`). MOUNT opens the file whenever a volume that
is mounted for writing has one, as VMS 7.1 did with or without `/QUOTA`.
MOUNT/NOQUOTA and DISKQUOTA DISABLE close it until ENABLE or the next mount,
and DISMOUNT closes it. govax caches nothing: each change is written to the
block of its record before the operation returns. A crash therefore loses
nothing, and MOUNT has nothing to rebuild. (VMS keeps a quota cache, and can
need a REBUILD after a crash.)

**The keeper.** A file can be given blocks in many places: a create, an
extend, a `$PUT` that grows a file, a directory that grows as entries are
added, a copy, a restore, or a change of a file's owner. Every one of them
ends in one of the ods2 write paths, so quotas are enforced there. An ods2
`Device` has a `Quotas` field, which is a `QuotaKeeper`. While the field is
set, every path that allocates blocks or a header to a file asks the keeper
first. It calls `Charge` with a `QuotaCharge`: the kind of charge, the
owner, the number of blocks, and the requester. Every path that frees blocks
or a header tells the keeper (`Credit`). The keeper grants all of a charge,
part of it (an extend that is truncated), or none of it. A refusal is an
error that wraps `volume.ErrDiskQuota`, which reaches the program as
`SS$_EXDISKQUOTA`. Blocks that aren't granted aren't allocated. ods2 knows
nothing of processes, so the keeper decides who may pass a limit.

The keeper in rms, `quotaKeeper`, applies the rules of VMS 7.1, as a probe
found them:

- A create must fit within the permanent quota.
- An extend of an open file past the quota is refused the first time, and
  the refusal marks the open. The later extends of a marked open may use the
  overdraft, and the last one is truncated to what is left. Each open starts
  unmarked.
- A file that is given to another owner is charged to the new owner only if
  it fits within that owner's quota. If it doesn't fit, the change is
  refused, unless the process holds EXQUOTA. In that case the owner changes
  and nothing is charged.
- EXQUOTA removes every limit, but the usage is still charged. A system UIC
  isn't exempt.
- An owner with no record can't be charged, so an allocation for that owner
  is refused, unless the process holds EXQUOTA.
- An allocation that can't be refused is charged and granted: an extension
  header for a file that is growing, the growth of a directory, and the
  growth of the quota file itself.

The requester is a tag that each operation passes to ods2, a
`QuotaRequester`. It holds the credentials of the process and, for an open
file, the overdraft mark of the open. An operation with no tag is work that
govax does for itself (building the system volume, for example). Such work
is charged but never refused.

**Three ways in, one set of rules.** The quota API of rms
(`rms/quotaentry.go`) is the only way to reach the records, and each call
checks whether the caller may make it. Reading one's own record needs no
access to QUOTA.SYS, and reading another owner's record needs read access.
ADD, MODIFY, and REMOVE need write access. CREATE, ENABLE, and DISABLE need
SYSPRV, a system UIC, or ownership of the volume. Three front ends call the
API:

- **SYSMAN** (`internal/sysman`) is the VMS system management utility,
  written in Go as AUTHORIZE is. `RUN SYS$SYSTEM:SYSMAN` and `MCR SYSMAN`
  run the Go utility in place of an image (`builtinUtilities` in
  `dclshell/authorize.go`). SYSMAN needs OPER, and it keeps a profile (a
  default device and directory, and privileges). Of the VMS commands, it has
  the frame (SHOW and SET ENVIRONMENT, PROFILE, DO, SPAWN, ATTACH, HELP),
  DISKQUOTA, and SHUTDOWN NODE (section 7.18). It also has CONTAINER, a
  command that only govax has (section 9.2). Its environment is always the
  local node.
- **DISKQUOTA** is the older VMS utility (`RUN SYS$SYSTEM:DISKQUOTA`, with
  the `DISKQ>` prompt). It is the same engine with its own wording.
- **`IO$_ACPCONTROL`** is the way in for a VAX program
  (`corevms/diskquota.go`). `FIB$W_CNTRLFUNC` in the FIB names the function:
  `FIB$C_ENA_QUOTA`, `DSA_QUOTA`, `ADD_QUOTA`, `EXA_QUOTA`, `MOD_QUOTA`, or
  `REM_QUOTA`. P2 is a transfer block that is laid out as a record. It holds
  the entry to add or the owner to find. P3 and P4 receive the entry that
  was found: its length, and the record. The functions have these rules:
  - `FIB$V_ALL_MEM` and `ALL_GRP` in `FIB$L_CNTRLVAL` make the owner a
    wildcard. Each call returns one entry, and `FIB$L_WCC` holds the
    context: the record number of the entry that was just found, counting
    from 1, so that the next call starts after it. The walk ends with
    `SS$_NODISKQUOTA`, and the record count of the file is left in
    `FIB$L_WCC`, as on VMS.
  - `MOD_QUOTA` changes the fields that `FIB$V_MOD_PERM`, `MOD_OVER`, and
    `MOD_USE` select. It changes a usage only on a volume that the channel
    has locked against allocation (`FIB$C_LOCK_VOL`, until `FIB$C_UNLK_VOL`
    or `$DASSGN`), and returns `SS$_ACCONFLICT` otherwise.
  - `REM_QUOTA` of an entry that is still charged succeeds. It returns
    `SS$_OVRDSKQUOTA`, a success status that warns that those blocks are no
    longer counted for any owner.
  - `ENA_QUOTA` names the quota file by its file ID in `FIB$W_FID`.

  The allocation lock is a state of the mount (`rms/volumelock.go`), and the
  keeper enforces it: while the lock is held, the creates and extends of a
  process are refused with `SS$_WRITLCK`.

SHOW QUOTA reads one record through the same API.

**Checking the usage.** A usage becomes inaccurate if files change while
quotas are off. DISKQUOTA REBUILD counts the usage of every owner again, and
ANALYZE/DISK_STRUCTURE checks it (section 9.15).

### 9.15 Checking and repairing a volume

ANALYZE/DISK_STRUCTURE (`internal/anldisk`) checks a volume in the way that
the VMS utility does. It doesn't go through the file system, which trusts
the structure. Instead, it reads the raw blocks and checks each structure
against the others. The engine knows nothing of RMS or DCL. It reads through
a `Disk`, a block reader that its caller supplies. The mount table of rms
supplies the container of a mounted volume, after it flushes the ods2 caches
and checks the process's access. The host command
`govax analyze --disk-structure` supplies a container that isn't mounted.
The engine decodes the blocks with the `ondisk` layouts of ods2.

The engine works in the same stages as the VMS utility. The order matters,
because each stage builds the information that the next stage judges by:

1. **The volume.** This stage checks the home block (and its alternate), the
   2 headers of INDEXF.SYS, the map and bitmap of the index file, and the
   storage control block of BITMAP.SYS. Without a home block or an index
   file header there is nothing to read, and the run ends.
2. **Quotas.** The records of QUOTA.SYS are read from the raw blocks. A
   volume without the file is reported as OPENQUOTA, and has nothing to
   check in stage 7.
3. **Headers.** Every header slot that the index file holds is judged by its
   content (checksum, area offsets, and file number). Its bit in the index
   file bitmap matters only for an invalid header, which is reported only
   when the bit marks the slot as in use. The map of a valid header *claims*
   its clusters, and the engine keeps a count for each cluster. The dates,
   characteristics, end of file, and extension chain of the header are
   checked. An extension header that no chain reaches is LOSTEXTHDR.
4. **The storage bitmap** is checked against the claims. A cluster that is
   marked allocated but that no header claims is ALLOCCLR (a leak). A
   claimed cluster that is marked free is ALLOCSET, which is the dangerous
   kind, because the cluster could be allocated again. A cluster that is
   claimed twice is MULTALLOC.
5. **Directories** are walked from the MFD down, depth first, and a
   subdirectory is walked when its entry is met. The FID of each entry must
   name a valid header with that sequence number (BADDIRENT), each record
   must parse (BADDIR), and the back link of each file must name a directory
   that lists the file (BACKLINK). For each file that it finds, the engine
   records the specification that the file was found by.
6. **Lost files**: a valid primary header that no entry named is LOSTHEADER.
7. **Quota usage.** The files of each owner are counted as the keeper
   charges them (section 9.14), and each record is compared with its count.
   A usage that differs, or an owner that has files but no record, is
   INCQUOTA. The repair sets the usage, and adds a record with the limits of
   [0,0] for an owner that has none. It is the last repair that `Apply`
   performs, after every file that a repair deletes is gone.

Each problem is a `Finding`: the ANALDISK message identifier that VMS uses,
its FAO arguments, the reasons on its second line, and the `Repair` that
would correct it. The message texts are in `vmsdef/anldisk.go`. Oracle tests
compare them with the output of VMS 7.1 by creating the probe's damaged
volumes again. The functions of `anldisk/damage` each create one kind of
damage by editing raw blocks.

**Repairing** is the same run with `Options.Repair`. As the engine reports
each finding, it decides the repair (and asks first, under /CONFIRM) and
updates its own record of the volume to match. A header that it deletes
stops claiming its clusters, so stage 4 sees those clusters as free and
stage 5 sees an entry that names nothing, as the single pass of the VMS
utility does. The repairs collect in `Report.Repairs`. A repair that writes
a header carries the bytes to write. `Report.Apply` then carries the repairs
out through a `Writer`. That is the `diskRepairer` of rms, which uses the
ods2 write paths (`UpdateHeader`, the bitmaps, `Directory.Insert` and
`Remove`, `DeleteHeader`, and `CreateDirectory`), so that the ods2 caches
stay correct. The repairs of stage 1 are raw block writes, which are made
before ods2 mounts the volume, because a volume with a bad home block can't
be mounted. Lost files are entered in [SYSLOST] last.

### 9.16 Differences from VMS

- **RMS is Go, not VAX code in executive mode.** There are no RMS structures
  in P1 space (no IFABs or IRABs, no I/O segment), no RMS buffers or global
  buffers, and no multiblock or multibuffer counts. The share of the I/O
  counts (JPI$_BUFIO, JPI$_DIRIO) that belongs to RMS comes from a model
  that was fitted to one VMS run (`rms/iocount.go`).
- **Operations complete during the call**, with or without ASY, except for a
  `$PUT` to a mailbox. The status of a pending `$PUT`, and its completion
  routine, are delivered at the `$WAIT`, not when the message is read. An
  operation on a tape file can also wait, for the operator, when a volume of
  a volume set ends (section 8.9).
  FAB$V_SYNCSTS and RAB$V_SYNCSTS (`RMS$_SYNCH`), which come from a later
  OpenVMS, are not supported.
- **The status of a second operation on a RAB that has one pending** is
  unconfirmed. govax returns `RMS$_BUSY`, where VMS may return `RMS$_RSA`,
  "record stream currently active".
- **One stream per open file**: a second RAB on a FAB continues the stream
  of the first RAB, where VMS can keep several streams (FAB$V_MSE).
- **File and volume protection are checked, but file access raises no
  alarm**: the owner, protection code, and ACL of a file, a directory, and a
  volume are enforced (section 9.13). Alarm and audit ACEs on a file are
  kept and shown, but they do nothing. govax raises security alarms for
  access to devices (section 8.1), not for access to files.
- **No network files** (a node name returns `RMS$_SYN`) and no journaling.
- **Indexed files are Prolog 3 only**, and the file system of a disk is a
  single volume: ods2 can mount a volume set, but govax doesn't.
- **Frees are written at the end of an operation**, and allocations at once
  (section 9.1). VMS keeps a free count in memory, which can differ from its
  bitmap. The free count of govax is always the count in the bitmap, so the
  FREESPADRIFT message of ANALYZE can come only from errors in the bitmap
  itself.
- **A program's RMS never reaches host files**. The govax commands do, and a
  program does through HFSRTL or `EXE$OPEN` (section 9.12). Only govax has
  HFSRTL, so a program that calls it runs only on govax.
- **Volumes among users** follow VMS 7.1 (section 9.2), with one difference:
  the value of a `DISK$label` name is the physical name of the device,
  `_DUA2:`, where the value on VMS includes the node name (`SIMVAX$DUA2:`).
  The RAM disks of an ordinary user are a feature that only govax has. A RAM
  disk is allocated to the job, within a quota of blocks, and is released
  when the job ends. If another job still has it mounted, it is released
  with its last mount (`MountTable.ReleaseEndedMemory`).
- **Disk quotas follow VMS 7.1** (section 9.14), with these differences.
  There is no quota cache: each change is written at once, so MOUNT has
  nothing to rebuild, and `/CACHE=QUOTA` is not supported. There is one
  node, so the SYSMAN environment is always the local node. Quotas apply to
  one volume, never to a volume set. The allocation lock refuses an
  allocation where the VMS lock might make a process wait.

## 10. Calls between VAX code and Go

A program that runs on govax is VAX code, and Go code answers almost
everything that the program asks of VMS: the system services, RMS, and most
of the run-time library routines. This section describes how control crosses
between the two. A program never knows that the crossing happens. It calls
`SYS$ASSIGN` or `LIB$GET_EF` at the address that a VMS program would use,
with the argument list that a VMS program would build, and it receives the
status and results that VMS would return. In between, the engine stops
running instructions, and a Go function reads the argument list out of VAX
memory, does the work, and writes its answers back.

The crossing also goes the other way. A Go service sometimes has to run VAX
code before it can finish:

- `$EXIT` calls the program's exit handlers.
- The condition dispatcher calls the program's condition handlers.
- `LIB$FILE_SCAN` calls its success routine for each file.

Go can also end the program altogether. This section covers each of these
subjects in turn:

- the instruction that crosses (section 10.1)
- the system service vector (section 10.2)
- a service in Go (section 10.3)
- waits and calls back to VAX code (section 10.4)
- the run-time libraries (section 10.5) and their callbacks (section 10.6)
- conditions (section 10.7)
- the end of the image (section 10.8)
- the DCL parse that a program reads (section 10.9)

### 10.1 XFC

The VAX architecture reserved opcode `FC`, XFC ("Extended Function Call"),
for microcode that a customer writes. On a VAX that has no such microcode,
XFC takes the *opcode-reserved-to-customers* fault through SCB vector
`^X14`. govax assigns the instruction a meaning. Its second byte, an
implicit operand (section 4.1), is a *selector*, and the engine's XFC
handler (`cpu/xfc.go`) does what the selector specifies:

| Selector | Name | What it does |
| --- | --- | --- |
| `01`–`04` | `XFC$CONSOLE_WRITE`, `_READ`, `_CMD`, `_PUT` | the console's I/O (section 8.6) |
| `05` | `XFC$JSBSHIM` | a run-time library routine reached by JSB, from the console's stubs (section 10.5) |
| `06` | `XFC$RTLSHIM` | a run-time library image's routine, by the key in R0 (section 10.5) |
| `07` | `XFC$RTLJSB` | the same for a routine reached by JSB, the key on the stack (section 10.5) |
| `78` | `XFC$QUIT_EMULATION` | end govax (kernel mode only) |
| `7A` | `XFC$P1VECTOR` | a system service (section 10.2) |
| `7B`, `7C` | `XFC$HALT_SILENT`, `XFC$HALT` | halt the CPU, quietly or with a message (kernel mode only in a multiuser system, section 8.6) |
| `7D` | `XFC$SHIM` | a run-time library routine reached by CALLS or CALLG, from the console's stubs (section 10.5) |
| `7E`, `7F` | `XFC$VMW`, `XFC$VMR` | translate the address in R0 for writing or reading, into R0, PSL<V> set if it can't be (kernel mode only in a multiuser system) |

Any other selector takes the customer-reserved fault, as the architecture
suggests for "an unrecognized second byte of the instruction". The program's
handlers see it as `SS$_OPCCUS` (section 10.7).

In a multiuser system, the console selectors belong to the operator (section
8.6). `XFC$CONSOLE_CMD` is refused in every mode, and `XFC$CONSOLE_WRITE`,
`XFC$CONSOLE_READ`, and `XFC$CONSOLE_PUT` run only in kernel mode, as the
halts and the two translation selectors do. A refused selector takes the
privileged-instruction fault, which a process sees as `SS$_OPCDEC`.

The engine itself knows nothing of VMS. Every selector except the halts and
the translation goes through the `cpu.SystemServices` interface
(`cpu/services.go`), which `machine.Machine` implements. The machine answers
the console selectors itself. It passes the services and the run-time
library routines, through its embedded `corevms.EngineHooks`, to the process
that the CPU is running (section 3.4). An XFC is therefore a Go call, and
when the call returns, the XFC instruction has one of 5 outcomes:

- **Done.** R0 is set to the status that the Go side returned, and execution
  continues at the next instruction. Nearly every call ends this way.
- **Wait.** The Go side can't finish yet (`cpu.ErrServiceWait`). The handler
  sets PC back to the XFC, so the next `Step` runs the XFC again. Between
  tries, time advances, and interrupts and ASTs are delivered. When the
  scheduler is in use, the process waits in the scheduler (section 7.6).
- **Call.** The Go side needs a VAX procedure to run first (a
  `cpu.ServiceCall`). The engine builds the procedure's call frame, with the
  address of the XFC as its return address, and jumps to the procedure. When
  the procedure's RET returns to the XFC, the Go side is called again
  (section 10.4).
- **Exit.** The image has ended (`cpu.ErrImageExit`). R0 holds its status,
  and the engine unwinds to the frame that started the image (section 10.8).
- **Fault.** The Go side met memory that it couldn't reach, which is a `vm`
  translation fault. The `raise` function turns the fault into the access
  violation that the XFC instruction itself takes, with PC back at the XFC,
  as for a fault of any instruction (section 4.5).
- **Failure.** Any other Go error is a defect in govax. It is a return that
  its author wrote for a case that was not supposed to happen. A program can
  sometimes arrange such a case, because the Go side works on arguments,
  registers, and a stack that the program controls. The machine therefore
  treats the error as VMS treats a bugcheck, by the access mode of the code
  that was running (`processFailure`, `machine/processfailure.go`). In user
  or supervisor mode, the image of the process ends with `SS$_BUGCHECK` as
  its status and its CLI continues, or the process is deleted if it has no
  CLI. The other processes are not affected. govax reports the text of the
  error to the console and the host log, and not to the user. A process
  whose image runs under its own debugger is treated the same way. The
  debugger session receives the end of the image and displays the status
  (`debuggedFailure`). A Go panic in a service or a library routine is
  recovered where the routine is called (`callHandler`,
  `corevms/environment.go`) and becomes such an error. In kernel or
  executive mode, and on the interrupt stack, the error stops the system.
  Process 1 of single-user govax is the exception. The run stops there and
  the console displays the error, because the person at that console is
  developing.

The access mode does not change during the call. A VMS program's service
call changes mode twice: into kernel or executive mode by CHMK or CHME, and
back by REI. In govax, the CPU stays in the caller's mode while the Go code
runs. The reads and writes that the service makes of the caller's memory are
checked against the access of that mode, as the VMS services check them with
PROBE.

### 10.2 The system service vector

VMS puts its services at fixed addresses in P1, 8 bytes apart, from
`^X7FFEDE00` up. `SYS$ASSIGN` is at `^X7FFEDE50` on every version of VMS
since V4, and a program linked on one version runs on the next because the
address never changes. `vmsdef.P1VectorTable` (`vmsdef/p1vector.go`) lists
312 entries, the whole VMS vector. The microkernel's `.P1VECTOR` directive
(section 5.6) writes the same procedure at each entry:

```text
SYS$ASSIGN:     entry mask ^M<>        ; 00 00
7FFEDE52:       XFC      #7A           ; FC 7A
7FFEDE54:       RET                    ; 04
```

This listing is the output of the debugger's `EXAMINE/INSTRUCTION` command
for the vector on govax. When a program executes `CALLS #4,G^SYS$ASSIGN`,
the instruction builds the call frame and continues at the XFC, 2 bytes
after the entry. Where the VMS vector has a `CHMK #code`, the govax vector
has the XFC. That is the only difference that a program could see.

The XFC handler passes the address of the vector entry, which is PC less 4,
and corevms finds the name of the service by that address
(`lookupP1Vector`). Three entries are different:

- `SYS$SRCHANDLER`, where the condition dispatcher sends a program (section
  10.7), is reached by a jump, not a call. Its XFC is at the entry's own
  address, with no entry mask before it.
- `SYS$GL_ASTRET` and `SYS$GL_COMMON` are data cells: longwords that share
  the vector only to get an address. They lie inside the procedures of their
  neighbors, so `.P1VECTOR` defines their symbols and writes nothing for
  them.

Images linked before VMS V4 call their services through an older vector, in
S0 from `^X80000000`, at the same offsets. govax keeps that vector too
(`machine/legacyvector.go`). At each offset it has an empty entry mask and a
`JMP @#` to the XFC of the P1 entry, so the call is dispatched by the P1
address like any other call (the first row of the table in section 5.5).

### 10.3 A service in Go

A service is a Go function of one shape (`corevms/service.go`):

```go
type ServiceFunc func(env *Environment, argv []uint32) (uint32, error)
```

`env` is the calling process (section 3.5), `argv` is its argument list,
already read out of memory, and the `uint32` is the status for R0. Each
service is registered by name in the `ServiceTable` of the System, by a
`register...Services` function in the file that implements the service.
There are 142 services, registered by the functions from
`registerCoreServices` to `registerQueueServices`. Here is the whole of
`$GETTIM` (`corevms/vmstime.go`):

```go
func serviceSysGettim(env *Environment, argv []uint32) (uint32, error) {
	timadr := optArg(argv, 0)
	if timadr == 0 { // page 0 is never accessible on VMS
		return ssAccVio, nil
	}

	if !env.storeQuad(timadr, env.Clock()) {
		return ssAccVio, nil
	}

	return ssNormal, nil
}
```

`optArg` returns 0 for an argument that the list doesn't have, which is how
VMS reads an omitted optional argument. The time is written with the
caller's access. For an address that the caller can't write, the service
returns `SS$_ACCVIO`, because a VMS service probes the addresses that it is
given and returns that status instead of faulting. The status values are the
VMS values, from `vmsdef.Symbols` (`SS$_ACCVIO` is 12).

**The dispatch.** `Environment.SystemService` (`corevms/environment.go`)
does what the VMS change mode dispatcher does before a service runs (section
9.3.1 of *VAX/VMS Internals and Data Structures*), and then calls the
service:

1. It finds the entry by its address, and the service by the entry's name.
   An entry with no service behind it signals `SS$_UNSUPPORTED`, followed by
   `GOVAX-E-NOTIMPL` naming the service (`corevms/missingservice.go`). The
   condition is an error, not a severe error. If no handler handles it, the
   program continues, and the call returns `SS$_UNSUPPORTED`.
2. It checks that the caller's mode can read the whole argument list: the
   count longword, and then as many longwords as the low byte of the count
   specifies. (The calling standard reserves the other 3 bytes.) Like the
   VMS PROBER check, it looks only at the protection of the pages
   (`argListReadable`). If the list can't be read, the call returns
   `SS$_ACCVIO`, and the service isn't called.
3. It reads the list (`readArgs`). For the services whose argument counts
   VMS was seen to enforce, it checks that the list has enough arguments
   (`serviceMinArgs`, `corevms/argcount.go`). For example, `$ASSIGN` with 3
   arguments returns `SS$_INSFARG`, as on VMS 7.1, although its fourth
   argument is optional.
4. It calls the service through `callHandler`, which turns a Go panic into
   an error. A service that indexes past the end of a short `argv` therefore
   stops the run with a message and does not bring govax down.
5. If the service failed, in a mode that asked for system service failure
   exceptions, it signals `SS$_SSFAIL` instead of simply returning (section
   10.7).
6. If the service waits, it notes the wait for the scheduler (`enterWait`,
   section 7.6). When `SET DEBUG SERVICES` is on, it traces the call once,
   regardless of how many times a wait causes the service to run.

One service, `SYS$CLRAST`, isn't called with an argument list at all
(`RegisterNoArgs`). The RET of an AST routine reaches it (section 7.7), as a
jump reaches `SYS$SRCHANDLER`. Neither service reads AP.

**A run, traced.** The following trace is of a program that does these
things in order:

1. It calls `$GETTIM`, `LIB$GET_EF`, and `$DCLEXH`.
2. It signals a warning with LIB$SIGNAL, and its handler continues.
3. It causes an access violation, and its handler continues past the
   faulting instruction.
4. It calls `$GETTIM` with an argument list on page 0, which a program can't
   read.
5. It calls `$EXIT`, and its exit handler prints a line.

The program was run with `SET DEBUG SERVICES` and `SET DEBUG EXCEPTIONS`:

```text
DEBUG(SERVICES): SYS$GETTIM( 00000200 ), returns 00000001
DEBUG(SERVICES): SYS$DCLEXH( 00000210 ), returns 00000001
DEBUG(EXCEPTION): LIB$SIGNAL, CONDITION=00000028  PC=00000439  SIGNAL=7FDFFF88
DEBUG(EXCEPTION): condition handler 00000454, frame 7FDFFFB8, depth 0
DEBUG(SERVICES): SYS$SRCHANDLER(  ), calls 00000454
handler called
DEBUG(SERVICES): SYS$SRCHANDLER(  ), returns 00000001
DEBUG(EXCEPTION): SET, CODE=20  PC=00000439  PSL=03C00000  ARGC=2
DEBUG(EXCEPTION): ARGS = 00000004, 00000000
DEBUG(EXCEPTION): DISPATCH, CONDITION=0000000C  PC=00000439  SIGNAL=7FDFFFA0
DEBUG(EXCEPTION): condition handler 00000454, frame 7FDFFFB8, depth 0
DEBUG(SERVICES): SYS$SRCHANDLER(  ), calls 00000454
handler called
DEBUG(SERVICES): SYS$SRCHANDLER(  ), returns 00000001
DEBUG(SERVICES): SYS$GETTIM, argument list at 00000004 can't be read, returns 0000000C
DEBUG(SERVICES): SYS$EXIT( 00000001 ), calls 0000047C
in the exit handler
DEBUG(SERVICES): SYS$EXIT( 00000001 ), exits with status 00000001
```

`LIB$GET_EF` isn't in the trace, because it is a shim (section 10.5), not a
system service. The rest of this section explains the other lines: the
handler that is called from `SYS$SRCHANDLER` and its "returns 1", the
continue (section 10.7), and the two calls of `$EXIT`, one to run the exit
handler and one to end the image (section 10.8).

### 10.4 Waits and calls to VAX code

A service that must wait returns `corevms.ErrWait`. `EngineError`
(`corevms/enginehooks.go`) turns that error into `cpu.ErrServiceWait` for
the engine, and the XFC runs again until the service no longer waits.
Section 7.6 describes the rest: what the scheduler does with the process in
the meantime, and how the wait ends.

A service can use the same return to do long work in parts.
`Environment.Again` (`corevms/lend.go`) returns `ErrWait` without a wait and
without giving up the CPU, so the XFC is the next instruction of the
process, and the service continues from the place that it recorded. The
search for a condition handler uses it for a chain of call frames that never
ends (section 10.7).

A service that needs VAX code to run returns a `*corevms.CallRequest`
(`corevms/exit.go`), which holds the address of a procedure's entry mask and
the address of an argument list, as for CALLG. `EngineError` converts it to
a `cpu.ServiceCall`, and the engine's `callForService` function
(`cpu/exit.go`) builds the procedure's frame as CALLG would, with the
address of the XFC as the saved PC. When the procedure returns, its RET sets
PC to the XFC, and the next `Step` calls the service again. R0 is left as
the procedure set it.

That second call has to know that it is a second call, and where the service
left off. Each service that calls out keeps that state in Go, and recognizes
the return of its procedure by the registers that the RET restored:

| Service | What it calls | How it knows the call has returned |
| --- | --- | --- |
| `$EXIT` | each exit handler, newest first | the process is exiting, and SP is where the first `$EXIT` had it |
| `SYS$SRCHANDLER` | each condition handler, and the cleanup calls of `$UNWIND` | SP is at the arrays of the dispatch (section 10.7) |
| `$CMKRNL`, `$CMEXEC` | the program's routine, in kernel or executive mode | FP is the frame of the service's stub, and SP is where the routine's frame was built |
| `$PUTMSG` | the program's action routine, for each message line | the same |
| the shims that call back | a routine that the program passed (section 10.6) | FP, SP, PC, and mode are the same as when the callback was made |

`$CMKRNL` and `$CMEXEC` are the one place where a service changes mode. They
switch the CPU into the target mode and onto its stack before they ask for
the call, and they switch back when the routine returns
(`corevms/cmode.go`), as AST delivery does.

There are two variants of the call. A `Tail` call is the last act of the
service. The saved PC of the frame is the instruction after the XFC, so the
procedure returns to the caller of the service with its own R0 as the
result. `LIB$SHOW_TIMER` calls its action routine this way, and
`Environment.ExitFromShim` uses a `Tail` call to call the `SYS$EXIT` entry
from a shim. An `Image` call does not return to the service. It starts an
image. The CPU changes to user mode on the user stack, and the driver of
the image is called there (section 10.8). The CLI of a process runs the
image of each command this way (section 7.11).

### 10.5 The run-time libraries

The VMS run-time libraries are shareable images of VAX code: LIBRTL.EXE (the
LIB$ and STR$ routines), MTHRTL.EXE (mathematics), LBRSHR.EXE (the librarian
routines), DECC$SHR.EXE (the C library), and others. A program linked
against a library calls its routines through the image's *transfer vector*,
a table of entry points at fixed offsets from the start of the image.
Because the offsets are fixed, a later version of the library, with its
routines in different places, still runs the programs that were linked
against an earlier version.

The govax libraries are shareable images too. They are in `SYS$SHARE`, where
VMS keeps its libraries:

- LIBRTL and LIBRTL2
- MTHRTL
- LBRSHR
- SECURESHR and SECURESHRP
- HFSRTL (a host file library that only govax has)
- DECC$SHR and CMA$TIS_SHR
- MOUNTSHR and DISMNTSHR (the `$MOUNT` and `$DISMOU` services)

The govax MACRO assembler and linker build them from MACRO-32 sources, which
ship in `SYS$SOURCES` with a build procedure for each library
(`internal/rtlimage`). `STARTUP.COM` installs the images, as the VMS startup
procedure installs the VMS libraries. The header of each image names, as its
linker identification, the govax build that last built it
(`internal/buildver`). The transfer vector of each library is the same as
the VMS one: the same routines at the same offsets, under the same GSMATCH.
An image linked on VMS against the VMS libraries therefore runs against the
govax libraries, and an image linked on govax names the libraries as the VMS
linker would name them. What lies behind each entry is different, because
most routines are Go.

**The vector and the stub.** A routine's entry in the vector has the VMS
form: the routine's register mask, and then a jump past the routine's own
mask, 8 bytes in all:

```text
        .MASK   LIB$GET_EF              ; the routine's entry mask
        JMP     L^LIB$GET_EF+2          ; on to its first instruction
```

For a routine in Go, the jump goes to a *stub*. One line of the library's
source creates the stub, `$RTL_SHIM LIB$GET_EF,03B0`. That line uses the
macros in `src/rtlshim.mar`, from which every library is built:

```text
        .ENTRY  LIB$GET_EF,^M<>
        MOVL    #^X000103B0,R0          ; the key: library 1, offset ^X3B0
        XFC     #XFC$RTLSHIM            ; ^X06: run the routine
        RET                             ; R0 is its status
```

The *key* holds the library's number in its high word and the routine's
vector offset in its low word. The libraries are numbered 1 LIBRTL, 2
LIBRTL2, 3 MTHRTL, 4 LBRSHR, 5 SECURESHR, 6 SECURESHRP, 7 HFSRTL, 8
DECC$SHR, 9 CMA$TIS_SHR, 10 MOUNTSHR, and 11 DISMNTSHR. `XFC$RTLSHIM` runs
the Go function that is bound to the key (`corevms/rtlkey.go`), with the
caller's argument list at AP. `machine/rtlkeys.go` binds every routine in
`machine.ShimTable` to its key. The function's status comes back in R0, and
RET returns to the caller. The dispatch works like that of `SystemService`,
with a key in place of an address, so a routine can wait, call, or exit as a
service can. A key that has no function, such as the key of a routine that
govax doesn't provide, runs a function that signals `SS$_UNSUPPORTED` and
`GOVAX-E-NOTIMPL` with the routine's name.

**Three other kinds of stub.** Some routines need a different stub:

- A routine that is reached by JSB has its arguments in R0, R1, and so on,
  so its stub pushes the key, and `XFC$RTLJSB` (`07`) pops it. The Go
  function (a `corevms.JSBShimFunc`) works on R0 to R7 in place, and the
  stub returns by RSB.
- LIB$SIGNAL and LIB$STOP need their caller's R0, which a handler sees in
  the mechanism array, so their stub pushes R0 before it loads the key.
- MTHRTL raises the conditions of its routines in its own VAX code, as the
  VMS MTHRTL does. When the function for MTH$SQRT finds a negative argument,
  the XFC returns with PSL<V> set and the condition's arguments pushed, and
  the stub calls the library's error routine, `MTH$$SIGNAL`, which calls
  LIB$SIGNAL. A handler then sees 2 MTHRTL frames above the program's frame,
  as on VMS.

**Routines in VAX code.** A few routines are VAX code in the image, as all
the VMS routines are:

- LIB$CALLG (`LIB_CALLG.MAR`), whose whole job is a transfer of control
- the C library's DECC$MAIN, DECC$CRTL_INIT, strlen, strcpy, strcat, calloc,
  exit, `_exit`, atexit, and the POSIX exits (`DEC_CRTL.MAR`)
- the errno cells of CMA$TIS_SHR

To move another routine to VAX code, a user deletes its line from the
library's stubs module (`LIB_SHIMS.MAR`), writes the routine in a module of
its own, adds that module to the build procedure and the options file, and
runs the build procedure. `BUILDLIBRTL.COM` lists the steps. The vector
entry jumps to whichever routine has the name.

**The path from a program to a routine.** LINK turned the program's
`CALLS #1,G^LIB$GET_EF` into a call through a longword in the image's fixup
section. That longword holds the routine's offset in the LIBRTL transfer
vector. The image activator maps LIBRTL into P0 after the program, as the
VMS image activator does, and writes the base address of LIBRTL plus the
offset into the longword (`imageFixup`, `machine/image.go`). The program's
code never changes, and `LIB$FIND_IMAGE_SYMBOL` returns the same address.

**The place of a condition.** A routine in Go may meet a failure of its own,
such as an argument that it can't reach or a string of a class that it
doesn't know. It raises the condition inside its library, as an instruction
of the VMS routine itself would (`corevms/signal.go`). The PC in the signal
array is the address of the stub's XFC. For a routine called by CALLS or
CALLG, the frame of the condition is the stub's frame, one below the
caller's frame. The caller's handler therefore sees depth 1, and the
traceback shows a row for the library with a blank module and routine and
with the rel PC equal to the abs PC, as VMS shows a library that was linked
without traceback. A JSB routine has no frame, so its condition belongs to
its caller's frame, with the library's PC. An argument that the routine
can't reach raises the hardware condition `SS$_ACCVIO`, with the reason mask
and address of the translation fault itself (`librtl.memoryFault`). If a
handler continues, the routine returns `SS$_ACCVIO`. A service, as section
10.3 said, returns the status instead of signaling. The probe
`testdata/rtl175` checks all of this against what VMS 7.1 reported.

**The console's stubs.** The console's own programs, which are those of the
interactive assembler and of the microkernel, call the routines through
stubs in system space instead. These stubs are 12-byte procedures that are
written at the first RUN (`EnsureShims`, `machine/shim.go`). Each stub loads
the routine's *code*, its number in `ShimTable`, into R0, and `XFC$SHIM`
(`7D`) runs the routine. The stub of a JSB routine pushes the code for
`XFC$JSBSHIM` (`05`) instead. The address of each stub is a console symbol,
`SHIM$<library>_<offset>` (the symbol for `LIB$GET_EF` is
`SHIM$LIBRTL_000003B0`). A program's debugger session doesn't see these
names, because the VMS debugger knows a library's names only from the
library itself, once `SET IMAGE` sets it. The codes show which library a
routine belongs to:

| Codes | Routines |
| --- | --- |
| 1 to about 310 | the LIBRTL and LIBRTL2 routines (`librtl.Routines`), the C library routines and the routines that only govax has (`corevms.CRTLLinks`); 64 is `EXE$CLI_COMMAND` of DCL, the subprocess CLI's stub (section 7.11) |
| 1000, 2000 on | every LIBRTL entry that govax lacks, CALL and JSB: a stub that signals NOTIMPL with its name (`librtl/missing.go`) |
| 3000 | the traceback handler, `EXE$TRACEBACK` (section 10.7) |
| 4000 on | the MTHRTL routines, 4000 plus the entry's offset over 8 (`internal/mthrtl`) |
| 5000 on | the LBRSHR routines, 5000 plus the entry's offset (`internal/lbrrtl`) |
| 6000 on | the SECURESHR routines, 6000 plus the entry's offset (`internal/securertl`) |
| 7000 on | the HFSRTL routines, 7000 plus the entry's offset (`internal/hfsrtl`) |
| 8000 on, 8500 on | the MOUNTSHR and DISMNTSHR routines, the base plus the entry's offset (`internal/mountrtl`) |
| 10000 on | a routine of a library that govax stands for and that no table has, created on first use when an image's fixup names it, which signals NOTIMPL with the library and offset (`machine/unresolved.go`) |

EXE$ASTRET, the AST exit (section 7.7), occupies the stub slot after the
last stub of the table. The CLI$ routines of section 10.9 have the codes 900
to 904.

**Libraries that govax stands for.** VMS has run-time libraries that govax
has no image of, such as FORRTL, VAXCRTL, and BASRTL (`runtimeLibraries`,
`machine/shareable.go`). A program linked against one of them finds no file.
The activator resolves each fixup to the console's stub, if govax has the
routine, or to a NOTIMPL stub. An image linked against a *based* library,
which LINK placed at a fixed address, receives demand-zero pages at that
address that hold a transfer vector of their own (`placeEmulated`,
`machine/activate.go`). If a logical name with the library's name is defined
as a real VMS image, that image is used instead.

**FTNRTL and PLIGRTL.** FTNRTL.EXE, the FORTRAN run-time library, is VAX
code that govax carries. Its MACRO-32 sources are assembled and linked by
the govax MACRO assembler and linker (`internal/ftnrtl`). The image locator
finds it last, and it calls the LIBRTL and MTHRTL routines and the system
services as any program does. PLIGRTL.EXE, the PL/I run-time library
(`internal/plirtl`), is the same kind of library.

### 10.6 Library routines that call the program

Some LIB$ routines call procedures that the program passes to them:

- `LIB$FILE_SCAN` calls its success routine for each file.
- `LIB$DELETE_FILE` calls its confirm routine before each deletion.
- `LIB$TPARSE` calls its action routines.
- `LIB$GET_VM` calls a zone's own get-page routine.

Each callback is a `CallRequest`, as in section 10.4. However, a routine
such as `LIB$DELETE_FILE` calls out from the middle of a loop, from several
places, and writing it as a state machine that is re-entered after each
callback would be hard to follow.

A shim that is registered with `ShimTable.RegisterCallback` therefore runs
on a goroutine of its own (`corevms/callback.go`), and a callback is a plain
Go call, `Environment.Callback(routine, args...)`, which returns the
procedure's R0. Behind that call, the goroutine and the engine take turns
over 2 channels:

1. `Callback` hands its request to the dispatch and waits.
2. The dispatch returns the `CallRequest` to the engine.
3. When the procedure's RET runs the stub's XFC again, the dispatch hands
   the R0 to the goroutine and waits for the goroutine's next request or its
   result.

Only one of the two runs at a time, so the machine stays deterministic and
nothing needs a lock. The argument list of the callback is placed on the
stack below SP, in the stub's frame. A routine that calls back only in some
cases is registered as a plain shim and moves itself to a goroutine when it
finds that it must call back (`Environment.RunCallingBack`). `LIB$GET_VM`
does so, because it calls a get-page routine only for a zone that was
created with one.

A stub's XFC chooses its routine by R0 (the stub's key, or the code of a
console stub), and the callback has just set R0 to its own result. The
dispatch therefore looks first for a routine that is waiting for a callback
and whose stub frame this is: one for which FP, SP, PC, and the mode are the
same as when the callback was made. Nothing else can execute that XFC with
that frame, because a callback that calls the same routine again does so
through a new frame.

A callback may never return, because a condition handler may unwind past the
stub's frame, or the image may exit. The routine is then *abandoned*: its
pending `Callback` panics with a sentinel that its goroutine recovers, so
the routine's own code needs no check, and the goroutine ends. `$UNWIND`
abandons the calls whose frames it removes, and image rundown abandons all
of them.

### 10.7 Conditions

A condition reaches a program's handlers from 3 places:

- a hardware exception
- a routine that signals (LIB$SIGNAL and LIB$STOP, or a shim that signals
  its own failure)
- govax itself (a missing service or routine)

All three end in one mechanism, which runs in the program's own mode and on
its own stack, as the VMS mechanism does (`corevms/condition.go`).

**An exception.** The microkernel sets the SCB vectors of the exceptions
that a program can handle to `console$handler`, `FFFFFFFF`. These are the
vectors for the privileged and customer-reserved instructions, reserved
operand and reserved addressing mode, access violation, translation not
valid, trace, breakpoint, arithmetic, and CHMS and CHMU. `HandleFault`
offers such an exception to the `DispatchException` method of the running
process (section 4.5), which converts it to a condition by Table 4-2 of
*VAX/VMS Internals and Data Structures*:

| SCB vector | Exception | Condition | Detail in the signal array |
| --- | --- | --- | --- |
| `10` | privileged or reserved instruction | `SS$_OPCDEC` | |
| `14` | customer-reserved instruction (an unknown XFC) | `SS$_OPCCUS` | |
| `18` | reserved operand | `SS$_ROPRAND` | |
| `1C` | reserved addressing mode | `SS$_RADRMOD` | |
| `20`, `24` | access violation; a page that can't be made valid | `SS$_ACCVIO` | the reason mask and the address |
| `28` | trace | `SS$_TBIT` | |
| `2C` | BPT | `SS$_BREAK` | |
| `34` | arithmetic | `SS$_INTOVF`, `SS$_FLTDIV_F`, ... by its type code | |
| `48` | CHMS, with no change mode handler | `SS$_CMODSUPR` | the change mode code |
| `4C` | CHMU, with no change mode handler | `SS$_CMODUSER` | the change mode code |

**The dispatch.** `startDispatch` lays out 3 blocks on the current stack,
exactly as the VMS exception code leaves them:

```text
  SP →  argList:  2, sig, mech            the handlers' argument list
        mech:     4, frame, depth, R0, R1 the mechanism array
        sig:      n, condition, detail..., PC, PSL
```

It then records the dispatch on the process's stack of dispatches in
progress, and sets PC to `SYS$SRCHANDLER`. The program "returns" there, and
the XFC of that entry runs `serviceSysSrchandler`, the search. The search
goes through the primary and secondary exception vectors of the mode
(`$SETEXV`), and then through the call frames outward from the frame of the
condition. In each frame, the handler is at `0(FP)` and the caller's frame
is at `12(FP)`. The search calls each handler that it finds through a
`CallRequest`, after it fills in the frame and depth of the mechanism array.
The handler's RET returns to the XFC of `SYS$SRCHANDLER` again, with SP at
the arrays, which is how the search knows which dispatch it is continuing.
The search then acts on the handler's R0.

**The search stays on the stack of its mode.** A condition that is raised
in an inner mode is searched for only in the frames on the stack of that
mode (`leftStack`). For kernel and executive mode, a saved FP that leads out
of S0 ends the search, in the same way as a saved FP of 0. For supervisor
mode, the search looks only at frames between the high end of the user stack
and the high end of the supervisor stack. The AST routine of DCL has the
frame of the interrupted image as its saved FP, and the change mode handler
of DCL runs with the FP of the image. Without this rule, a fault in either
routine would call the condition handlers of the image in supervisor mode.
Where VMS ends such a search is not confirmed.

A program may also jump to `SYS$SRCHANDLER` itself, with the argument list
and the arrays laid out on the stack at SP, as the LIB$SIGNAL of the real
VMS LIBRTL.EXE does (section 4.2.2.2 of the book). When govax has no
dispatch of its own at that SP, the search adopts the arrays as those of an
exception (`adoptDispatch`). It allows for the longword that the VMS routine
leaves between the two arrays.

The handler's answer decides what happens next:

- **Low bit set (`SS$_CONTINUE`).** The program continues. For an exception,
  it continues at the PC in the signal array, with its condition codes taken
  from the PSL in the array. A handler may change that PC, as the traced
  program's handler did to skip its faulting MOVL. For LIB$SIGNAL, the
  program continues by returning from LIB$SIGNAL. In both cases, R0 and R1
  come from the mechanism array. The "returns 00000001" in the trace is this
  answer.
- **Low bit clear (`SS$_RESIGNAL`).** The search continues with the next
  frame.
- **A `$UNWIND` was called.** The handler of each frame that is to be
  removed is called once more with `SS$_UNWIND`. Then the saved PC of each
  removed frame is pointed at a RET, so the frames are removed one by one,
  as their own RETs would remove them (`corevms/unwind.go`). The depth
  counts the frames that the search went through. For a condition raised
  inside the handler of another condition, the frames from that handler's
  own frame up to the frame that established the handler are removed but not
  counted, because the search skipped them (section 4.4.5 of the book). An
  explicit depth therefore can't stop in that establisher. A language's
  run-time library that leaves a handler by a GOTO has to unwind in two
  steps, as PLIGRTL does: first its own frames, and then, from inside the
  earlier handler, the frames of that condition.

A handler that signals or faults starts a dispatch of its own on top of the
first. The search of the new dispatch skips the frames that the first search
already examined (section 4.3.3 of the book). The same holds when a run-time
library routine is itself established as the handler. The govax routine is
Go behind a stub, and when the routine signals, the search starts at the
stub's own frame, whose saved PC marks it as a handler that the dispatcher
called (`corevms/signal.go`). It does not start at the frame above, whose
handler the routine is.

Two LIBRTL routines that a handler calls end the handler in ways that its
own return can't:

- LIB$SIM_TRAP turns a floating fault into the trap that older VAX
  processors took. It finishes the instruction with a reserved operand (or
  zero, for an underflow) and signals the trap from the frame in which the
  fault happened, so the search starts over with that frame's handler.
- LIB$DECODE_FAULT works out where the operands of the faulting instruction
  are and calls the program's action routine with them. It then continues
  the program where the routine specifies, runs the instruction again,
  resignals the fault to the next handler, or signals another condition in
  its place.

Each routine goes through a `FaultContext` (`corevms/faultcontext.go`). The
context removes the handler's frames and the frames of everything that the
handler called, including the frame of the routine that asked. It then
resumes the program in the faulting frame, continues the search as though
the handler had resignaled, or starts a new dispatch from the faulting
frame. The program receives the registers that the routine supplies, so the
saved registers of the removed frames do not need to be restored.

**Change mode handlers.** VMS uses CHMK and CHME for its services and leaves
CHMS and CHMU to programs. A program, or a command interpreter in supervisor
mode, declares a *change mode handler* with `$DCLCMH` for the mode from
which it calls the service (`corevms/changemode.go`). A CHMS then goes to
the supervisor-mode handler, and a CHMU goes to the user-mode handler.
Before the engine dispatches the condition, it asks the running process for
a handler (`cpu.ChangeModeDispatcher`). If there is one, the engine delivers
the trap to it as the hardware delivers any trap: in the trap's mode, on the
stack of that mode, with the code on top, followed by the PC of the next
instruction and the PSL. The handler pops the code and returns with REI. If
there is no handler, the trap is the condition in the table above, reported
to the mode that executed the CHMx. Image rundown forgets the user-mode
handler. A supervisor-mode handler lasts as long as the process.

A handler that a process declared starts with a PSL that has none of the
flags of the interrupted code. The condition codes, the trap enables, and
FPD remain in the saved PSL, and the REI of the handler restores them. The
DCL of a session declares its supervisor-mode handler when it starts
(section 7.11). A Go routine that runs for a program can also end its XFC as
a change mode trap (`ChangeModeRequest`). LIB$PAUSE enters DCL in this way.

**System service failure exceptions.** A program that prefers not to test
the status of every call can ask, with `$SETSFM`, for a failing service to
signal `SS$_SSFAIL` instead. VMS keeps one bit for each access mode.
`$SETSFM` sets the bit of the caller's mode, `$CREPRC` with `PRC$M_SSFEXCU`
starts a process with the user-mode bit set, and image rundown clears the
user-mode bit. VMS raises the exception in the exit path of the services
that change mode, which the RMS services also reach when they fail. It
raises the exception for an error or severe status (a warning doesn't count)
from a mode whose bit is set (sections 9.3.5 and 9.3.6.2 of the book). govax
raises the exception in `SystemService` after the service returns
(`failureException`). It does not raise it for the services that VMS runs in
the caller's mode (`$FAO`, `$GETMSG`, `$PUTMSG`, `$UNWIND`, and a few more),
which never pass through that path. The signal array holds `SS$_SSFAIL`, the
status, the PC of the RET of the vector entry, and the PSL. When a handler
continues the condition, the service returns with R0 from the mechanism
array, which is the status unless the handler changed it. If no handler
handles it, `SS$_SSFAIL` is severe, and the catch-all ends the image.

**The end of the search.** The frames run out at the frame whose saved FP
and PC are the console's sentinel. The *catch-all* then acts. It writes the
condition's message where `$PUTMSG` writes it. For a severe condition, or
for any LIB$STOP, it ends the image by calling the `SYS$EXIT` entry with the
condition as the status, marked `STS$M_INHIB_MSG` so that the message isn't
shown twice. For any other condition, the program continues. When the
condition that ends the image is one that a hardware exception raises, the
catch-all follows the message with the dump that VMS writes, headed
"Improperly handled condition, image exit forced": the signal array, 10
longwords of the stack, and the registers (`corevms/excmsg.go`).

An image linked with traceback has one more frame. The driver that RUN
builds puts the traceback handler, `EXE$TRACEBACK` (shim code 3000,
`corevms/traceback.go`), in its own frame, as the VMS image startup does.
For every warning, error, and severe condition that the program's handlers
pass on, the traceback handler writes the message with a symbolic dump of
the stack. It then continues the program, or, for a severe condition, ends
the image. A PC in code that the PL/I optimizer expanded in line has one
more row in the dump for each expanded call, as if the calls had been made
(`dbgsym/inline.go`).

The search runs in the mode of the program and reads the stack of the
program, which the program may have written over. The VMS rule is that the
last chance handler is called "in the event that any errors occur while
searching the stack" (section 4.3.2.3 of the book), and govax follows what
VMS 7.1 does in each case:

- A frame that can't be read ends the search at the last-chance vector, with
  the condition that was being searched for.
- A handler that can't be called, because its address can't be read, is an
  access violation in the search itself. The engine raises it at the XFC of
  `SYS$SRCHANDLER`, and `DispatchException` treats an exception at that
  address as an error in the search. No frame is searched for it. It goes to
  the handler of the last-chance vector, whose answer is ignored, and then
  to the catch-all. The catch-all displays the message of the access
  violation and the "improperly handled condition" dump, and ends the image.
  The handlers further out receive neither condition.
- A program that jumps to `SYS$SRCHANDLER` with nothing laid out on the
  stack receives the same access violation (`searchFailure`).
- The arrays of a dispatch are on the stack of the program too. If a handler
  makes their page inaccessible, or stores a count in the signal array that
  no signal array has, the search reports an error in the search in the same
  way.

Without this rule, a search that came to a bad handler would start again
for the access violation, from the same frame, come to the same handler,
and repeat until the stack was used up.

A handler that can be called and then faults is a different case. That
fault is a condition raised in a handler, and it is searched for in the
usual way.

The chain of saved FPs is also memory of the program, and a program can
make a chain that never ends. One frame that names itself as its caller,
with no handler, is enough. The VMS search ends only at a saved FP of 0, so
on VMS such a process searches for as long as its user allows, like any
process that computes without end. The govax search is Go code that runs
inside one instruction of the process, and a search that never returned
would stop every process in the system. The search therefore examines at
most 128 frames (`searchSlice`) in one execution of the XFC. It keeps its
place in the dispatch and returns `ErrWait` through `Environment.Again`, so
that the XFC is the next instruction of the process (section 10.4). Each
part counts against the quantum of the process as one instruction does.
Between two parts the scheduler can run another process, and an AST can be
delivered. Ctrl/Y therefore interrupts the search, even if the program
disabled its ASTs (section 7.7), and STOP ends the image.

`$UNWIND` follows the same chain to find the frames that it removes, and its
caller supplies the number of frames. The list of those frames is memory of
govax, not of the program, so the list has a limit (`maxUnwindFrames`, about
4 million frames). A request for more returns `SS$_INSFRAME`.

An exception that the user stack has no room to report ends the image with
no handler called (section 16.2.1.3 of the book). With paging enabled, the
user
stack grows down to any P1 address that user mode touches, as on VMS, so a
handler address that points below the stack names a new page of zeros, and
the handler "runs" a HALT, which is an opcode fault in user mode.

An exception goes back to the console, which reports it and stops the run,
only if `DispatchException` can't take it at all: when there is no condition
for it, when the CPU is on the interrupt stack, or when there is no
`SYS$SRCHANDLER` stub.

**The text of a message.** A condition value is a number, and `$GETMSG`
turns it into text: the facility, the severity, the name of the message, and
the text with its `$FAO` directives. `$PUTMSG`, the catch-all, the report by
DCL of the final status of an image, and `F$MESSAGE` all ask the same lookup
(`findMessage` in `corevms/imagemessages.go`), so they agree. The lookup
searches three places in order, as VMS does (section 30.2 of the book):

1. **The messages of the image that is running.** A program brings its
   messages with it. The Message utility (`internal/message`) compiles a
   message source file into an object module. The module holds a *message
   section*: a table of the messages, sorted by condition value, with the
   name, the text, and the `$FAO` argument count of each. LINK gathers the
   message sections of an image into one image section behind a *vector*,
   which is a list of offsets to the sections. A shareable image can have
   one too, so the messages of a library come with the library. When the
   image activator maps an image, it reads the vector from the image file
   (`vmsimage.ReadImage`) and adds the parsed sections to a list that the
   `Environment` of the process keeps (`noteMessages` in
   `machine/imagemessages.go`, `SetImageMessages`). The list is in the order
   of activation, and image rundown empties it.
2. **The process message file.** SET MESSAGE reads a *message file*, an
   image that holds a message vector and nothing else, and keeps its parsed
   sections with the process (`Process.messageFile`). The file serves DCL
   after an image has ended, when the messages of the image are gone.
3. **The messages of the system.** `vmsdef.SystemMessage` has the messages
   of VMS as generated tables. The messages of the FORTRAN and PL/I run-time
   libraries are among them, as they are on VMS. Those are not tables: they
   are message sections that the Message utility compiled from `FTNMSG.MSG`
   and `PLIGMSG.MSG`, linked into `FTNRTL.EXE` and `PLIGRTL.EXE`, and read
   out of the images that govax carries (`vmsdef/imagemessages.go`).

A value that no place has is displayed as the message NOMSG of the
facility NONAME, with the severity of the value and its number
(`%NONAME-E-NOMSG, Message number 0801800A`).

A message section can hold a *pointer* in place of messages: the
specification of a message file, which `MESSAGE/FILE_NAME` writes. The
lookup follows a pointer the first time that a value is not found in the
sections of the image. A reader that the image activator supplies
(`readMessagePointer`) finds the file through RMS, in `SYS$MESSAGE` unless
the pointer names another place, and the messages of the file are then
searched as part of step 1. The result is kept until the list of images
changes, including the result that the file could not be read. A missing
file is therefore no error, and the next run of the image looks for the file
again.

The lookup reads the lists that govax keeps, not the memory of the process.
The message sections are mapped with the image, as every image section is,
so a program that examines its own address space finds them. A program that
writes over them changes nothing that `$GETMSG` returns.

Three rules protect the system and the other users, because a message file
is a file from a user that govax parses:

- The file of a pointer is opened with the access of the user, never with
  the privileges of an installed image (`Environment.OwnCredentials`). For
  an image that is installed with privileges, only executive-mode and
  kernel-mode logical names lead to the file, as for the shareable images of
  such an image.
- While an image that is installed with privileges runs, step 2 is skipped.
  A message file of the user cannot change the text that a privileged
  program displays.
- A message file is read only if it has 4,096 blocks or fewer
  (`vmsimage.MaxMessageFile`), and the files of the pointers of one image
  can hold that much together. The parser (`message/section`) reads each
  section of a file once, however many entries of the vector name it, and
  refuses a vector whose sections would hold more bytes than the file has.

A Go command that composes a message of its own, such as COPY or DIRECTORY,
obtains the text from the system messages (`vmsdef.SystemMessage`, or
`vmsdef.LookupMessage` for a command that stands linked with HFSRTL). Such a
command does not search the process message file.

### 10.8 Image exit

RUN doesn't call an image's main routine directly. It writes a small
procedure, the *IMAGE$INIT driver* (`buildDriver`, `machine/run.go`), in the
driver page of the P1 of the process (section 5.5), and the image starts at
that procedure. Section 11 describes the rest of what
RUN does. The driver is as follows:

```text
        .WORD   ^M<>
        MOVL    #EXE$TRACEBACK,(FP)     ; if the image was linked with traceback
        CLRL    R0
        PUSHL   #0                      ; the CLI flags
        PUSHL   #flags                  ; the link flags of the image header
        PUSHL   #0                      ; the image file's information
        PUSHL   #0                      ; the image header
        PUSHL   #0                      ; the CLI's callback routine
        PUSHL   #list                   ; the transfer address list
        CALLS   #6,main                 ; the image's transfer address
        PUSHL   R0                      ; what main returned
        CALLS   #1,SYS$EXIT             ; is the image's status
        RET
```

The main routine receives the 6 arguments that VMS passes to an image
(VAX/VMS Internals and Data Structures, Figure 23-4). govax supplies a value
for the first argument and the fifth, and passes 0 for the others.

**How an image starts.** The engine starts an image as a change of mode
(`cpu.Engine.StartImage`). The engine does so when the CLI of a process runs
the image for a command, when the process was created to run that one
image, and when the console's DCL runs an image in process 1. The engine
does the following:

- It changes the CPU to user mode, with a PSL that is created for the image.
  The current mode and the previous mode are user, the IPL is 0, and every
  flag is clear (`03C00000`). The image inherits nothing from the PSL of the
  previous image or from the mode that started it.
- It sets SP to the top of the user stack and FP to 0. The stack pointer of
  the mode that started the image remains in the register of that mode (SSP,
  for DCL).
- It calls the driver. The saved FP of the frame of the driver is 0, so a
  search of the frames ends at the driver. The saved PC is an address at the
  end of the page of the driver, where 3 instructions call `$EXIT` with R0
  (`corevms.ImageDriverReturn`). Only a program that returns from the frame
  of the driver itself reaches that address. Such a program has exited with
  the value in R0, as an image that returns from its first procedure does
  on VMS. In process 1, the saved PC is the address of the call of `$EXIT`
  in the driver itself.

In one case the console calls the driver from a frame of its own. A RUN
command that is typed while the CPU is in kernel mode, before the
microkernel has initialized, calls the driver on the kernel stack. The saved
PC and FP of that frame are the sentinel, `FFFFDEAF` (section 11.10).

**`$EXIT`.** An image that returns from its main routine ends by `$EXIT`,
as on VMS, where the code that called the image calls `$EXIT` with the
value that the main routine returned. `$EXIT` (`serviceSysExit`,
`corevms/exit.go`) does the following:

1. It clears the T bit of the PSL. The exit handlers of an image that traced
   itself therefore run untraced, as they did on VMS 7.1.
2. It calls the exit handlers of the caller's mode, the newest first, each
   through one `CallRequest`. It removes the whole list first, and calls
   every handler that was on the list before it examines the list again. A
   handler that one of those handlers declares is therefore called after
   all of them, as on VMS 7.1. If an exit handler itself calls `$EXIT`, the
   exit continues with the new status, and the remaining handlers of that
   mode are not called, also as on VMS 7.1.
3. It searches inward. When the caller's mode has no handler left, `$EXIT`
   continues with the next more privileged mode that has a handler. The CPU
   changes to that mode and to the stack of that mode, with a new PSL, and
   the handler is called there.
4. When no mode has a handler left, it returns `ErrExit` with the status.
   The image, or the process, has ended.

Step 3 is how the end of an image reaches DCL. Before DCL runs an image, it
declares a supervisor-mode exit handler, its *termination handler* (section
7.11). The `$EXIT` of the image, which is called in user mode, calls the
exit handlers of the image and then calls the termination handler in
supervisor mode. The termination handler never returns to `$EXIT`. Its shim
reports the end of the image, and DCL resumes at its command loop. The end
of an image therefore depends on nothing that user mode can write. `$EXIT`
searches for no call frame and never reads the stack of the image. An image
that has overwritten its whole stack, or that has changed FP to any value,
ends as any other image does.

A process that was created to run one image has no handler in an inner
mode. Step 4 therefore ends the image, and the machine deletes the process
(section 7.10). A process that runs DCL ends the same way when DCL logs out,
because the CLI stub calls `$EXIT` in supervisor mode with no handler
declared.

**An exit that ends the process.** On VMS, `$EXIT` deletes the process when
it finds no handler in the mode of the caller or in a more privileged mode.
An image that runs under DCL usually ends without that step, because
`$EXIT` finds the termination handler. Two exits do not reach the
termination handler. For both, the machine deletes the process and does not
return it to DCL (`ExitDeletesProcess`):

- A `$EXIT` that is called in executive or kernel mode, for example by a
  routine that `$CMEXEC` or `$CMKRNL` called. The search starts at the mode
  of the caller and proceeds inward, so it never examines supervisor mode. A
  condition that no handler handles in one of those modes has the same
  result, because the catch-all handler calls `$EXIT` in the mode of the
  condition (section 10.7). On VMS, such a condition is a bugcheck. A
  bugcheck from executive mode deletes the process, and a bugcheck from
  kernel mode stops the system. govax reports the condition and deletes the
  process in both cases.
- A `$DELPRC` that a process issues for itself.

The session of the user ends there, as it ends when another process deletes
it. Process 1 is the exception. Its image ends, and the console continues.

**Process 1 of a single-user system.** The DCL of process 1 is the console,
which is Go code and declares no termination handler. When the `$EXIT` of
an image in process 1 finds no handler to call, the engine asks the machine
to end the image (`cpu.ImageEnder`, `EndImageWithoutFrame`). The machine
returns the CPU to the console (`restoreConsole`, `machine/run.go`). The
console receives a new PSL in its own mode, the stack pointer that RUN kept
when it started the image, and a user stack pointer at the top of the user
stack (`Environment.ResumeIn`). Nothing is read from the stack, the
registers, or the PSL of the image.

A program that the console called from a frame of its own ends differently.
Such a program is a routine that the CALL command ran, or an image that RUN
started from kernel mode. The engine's `exitImage` function follows the
frames from FP to the sentinel frame and executes the RET of that frame.
The RET restores the registers that the console saved and reports
`cpu.ErrConsoleCallReturned`, as if the outermost procedure had returned.
The frames are on a stack that the program can write. If `exitImage` finds
no frame to return from, or finds a frame whose RET can't be carried out,
the image ends anyway, and the stack pointer returns to the value that RUN
kept. Only a program that the START command of the console ran, with no
image beneath it, has nothing to return to. For that program the CPU halts.

A routine can also be called while the image of process 1 is stopped in the
middle of its run. The CALL command of the debugger calls one, and so do
SPAWN and ATTACH at the Ctrl/Y level, which call routines of the library.
The routine runs in the mode of the image and on the stack of the image,
below the frames that the image has there. Its frame is a sentinel frame,
so its RET also reports `cpu.ErrConsoleCallReturned`. That return is not
the end of the image. The machine saves the registers and the PSL of the
image before the call and restores them when the routine returns
(`machine/imagecall.go`). R0 and R1 keep the value of the routine for the
caller to read, and the debugger then restores those two registers as
well. If the routine calls `$EXIT`, the image exits. Its exit handlers run,
the saved registers are discarded, and the console receives the CPU as it
does at the end of any image. A debugger in another process keeps the
registers of its own image in the same way
(`debugger/process_target.go`).

A C program ends the same way. The `exit` and `_exit` routines of the C
library are VAX code in DECC$SHR (`DEC_CRTL.MAR`) that calls `SYS$EXIT` with
the status, where a status of 0 becomes `SS$_NORMAL`. The first call of
`atexit` declares one exit handler with `$DCLEXH`, and that handler calls
the registered routines, the last one registered first. The routines
therefore run after `exit`, after `_exit`, and after a return from the main
routine, as on VMS 7.1.

The machine's run loop continues from there (`ReportStop`,
`machine/execute.go`). The status becomes the status of RUN, and `$STATUS`,
and the machine runs the image down. `Environment.ImageRundown`
(`corevms/process.go`) does what VMS does at image exit for the state that
corevms owns:

- It closes the files that the image left open.
- It deassigns the image's user-mode channels and deallocates its devices.
- It disassociates its event flag clusters.
- It cancels its timers and wakeups.
- It dequeues its user-mode locks.
- It discards its pending user-mode ASTs.
- It forgets its user-mode exit handlers, and the `$PUTMSG`, `$CMKRNL`, and
  library calls that were left waiting for a routine that never returned.
- It forgets its condition dispatches, its user-mode exception vectors, and
  its page locks.
- It forgets its user-mode change mode handler and disables user-mode system
  service failure exceptions (section 10.7).
- It deletes P0 (unless a debugger session holds the image) and the image's
  P1 pages, the user stack among them.
- It resets its privileges and working set.
- It frees its heap and the per-image data of its run-time libraries.
- It clears the wake pending flag. A `$WAKE` that the image did not consume
  therefore does not end the `$HIBER` of the next image.

The machine also deletes the user-mode logical names (those that
`DEFINE/USER_MODE` created).

The user stack belongs to the image, as on VMS, where the image activator
creates the stack and image rundown deletes it. Nothing that an image does
to its stack outlasts the image. An image can write every longword of its
stack, delete the pages with `$DELTVA`, or change their protection with
`$SETPRT`. The next image still starts on a stack of zeros, as it did on
VMS 7.1. With paging on, image rundown deletes the pages of the stack with
the other P1 pages of the image, and the next activation creates new pages
(section 6.11). With paging off, the page table of P1 is complete, and the
pages that are reserved for the stack remain with the process. Image
rundown therefore resets each of those pages that has changed to its
initial PTE, which describes a demand-zero page that user mode can read and
write (`resetUserStack`, `corevms/userstack.go`).

In a process that runs DCL, nothing else of an image outlasts the image.
DCL is on the supervisor stack, which user mode can't write, and both DCL
and the next image start with a new PSL. When DCL resumes its command loop,
the kernel and executive stack pointers also return to their initial values
(`ResumeInterpreter`). An image that is ended while one of its routines runs
in kernel or executive mode, for example by its debugger, therefore leaves
no frames on those stacks.

Process 1 of a single-user system follows the same rules, although its DCL
is the console and has no CLI stub. The stack pointer of the console stays
in SSP while an image runs. The image starts with a new PSL, and the console
receives a new PSL when the image ends. Image rundown deletes or resets the
whole user stack. One case differs. An image that RUN calls from kernel mode
continues with the PSL of the console. RUN therefore clears the low byte of
the PSL (the condition codes, the T bit, and the trap enables), the FPD bit,
and the TP bit when it starts an image (`machine.ImageClearedPSL`), so that
a T bit from one image is not a trace trap in the next.

When an image of another process ends, `StepMachine` deletes the process,
unless the CLI of the process ran the image. In that case the CLI continues
(section 7.11). An image that never exits (because of a HALT, Ctrl/C,
Ctrl/Y, or a limit) is run down when the next image starts
(`EndAbandonedImage`), as VMS runs such an image down when the process next
runs one.

### 10.9 The DCL parse passed to a program

On VMS, DCL parses every command by its *command table*, a structure that
the Command Definition Utility compiles from definition files. A program
asks about the command that ran it through 4 routines:

- `CLI$PRESENT` reports whether a qualifier, parameter, or keyword was
  given.
- `CLI$GET_VALUE` returns its values, one at a time.
- `CLI$DCL_PARSE` and `CLI$DISPATCH` serve a program that reads commands of
  its own.

The VMS routines are a module of `STARLET.OLB`, `CLI$INTERFACE`, that asks
DCL through `SYS$CLI` with request blocks laid out in the private format of
DCL.

**One grammar model, two readers.** The govax DCL parses by a grammar
(`internal/dcl`), written in a notation of its own: the `.dcl` files of
section 11.3. A second reader, `dcl.ParseCLD`, reads the command definition
language (`.CLD`) into the same model, so one parser serves both. Where the
two languages differ, a model entry records which rules it follows
(parameter positions across a syntax change, inherited definitions, and
whether a prompt makes a parameter required), so the console's own commands
keep their behavior. The CLD reader also checks a file as the Command
Definition Utility does, and reports a fault as one of the `%CDU-E-`
messages of that utility, with the VMS text and code.

**Each process keeps its last parse.** A parse is a `dcl.Result`. It holds
the verb, each entity that was given, its values as typed, the separator
after each list element, the local qualifiers of each parameter value, and
the whole line. The DCL of each process (`dclshell.Interpreter`) keeps the
last parse, including the parse of a built-in command, until it parses the
next command. A grammar entry can name an image (`IMAGE` in CLD, `/image=`
in a `.dcl` file) in place of a Go handler. DCL then runs that image as
`MCR` would, and the image's process still holds the parse that ran it. An
entry can have both an image and a handler. DCL then looks for the image
first, in `SYS$SYSTEM` with the defaults of `MCR`, and runs it if the file
is there, or calls the Go handler if it isn't. A native program can
therefore replace a command that govax provides in Go, and the Go code
remains as the fallback.

MOUNT and DISMOUNT are two such commands (VMOUNT.EXE and DISMOUNT.EXE, which
call the services of section 9.2). TYPE was the first. Its verb in
`CONSOLE.DCL` names `SYS$SYSTEM:TYPE.EXE`, a PL/I program, and TYPE in Go
stays bound to the verb (`internal/dclshr`). A VAX program reaches only what
RMS provides, and RMS provides no host file to it, so TYPE.EXE reads a host
file with the HFSRTL routines (section 10.5). A command may also have a
qualifier that only the Go handler can carry out. The grammar marks such a
qualifier `/handler`, and `dcl.Result.NeedsHandler` reports when one is
given. No command in `CONSOLE.DCL` has such a qualifier. The dispatcher
(`dcldispatch.go` in `dclshell`) runs the image only when the image is there
and the command doesn't need the handler. Process 1 of a multiuser system
runs no image, so a command of this kind runs its Go handler there.

The file handling of TYPE.EXE is a shareable image of PL/I procedures,
`SYS$SHARE:DCLSHR.EXE`, behind a transfer vector written in MACRO. Its
routines ask DCL for the file parameter and the selection qualifiers with
the CLI$ routines described below. They walk each list element with `$PARSE`
and `$SEARCH` (with a NAM that is related to the NAM of the previous
element, for sticky defaults), and they read each file's dates and owner
through XABs on a `$OPEN`. DCLSHR is also one of the images built into govax
(`internal/builtinimage`), so a TYPE.EXE whose `SYS$SHARE:DCLSHR.EXE` is
missing still activates.

**The questions are answered in Go.** `dcl.Query` wraps a kept parse and
answers `Present(entity)` and `GetValue(entity)` with the VMS statuses. It
finds an entity by label or name, and a keyword by its path
(`STYLE.FORMAL`). For a list it keeps a cursor for each parameter, and one
cursor that the qualifiers and keyword paths share, so that each `GetValue`
returns the next value (`CLI$_COMMA`, then `SS$_NORMAL`, then
`CLI$_ABSENT`). After a parameter value is fetched, a local qualifier
answers for that value (`CLI$_LOCPRES`). The process reaches the query
through the `Command()` method of `Environment.CLI`, which is an interface
(`corevms.CommandQuery`) so that `corevms` does not need to import the
parser.

**The routines are shims that a program links.** The govax `CLI$INTERFACE`
module (`clirtn.mar` in `internal/bootdata`) defines the 4 entries. Each
entry is a stub like the console's stubs of section 10.5: it loads the
routine's code (900 to 903) into R0, and `XFC$SHIM` runs the shim in
`internal/librtl`. The module also defines `CLI$NEXT_QUAL`, a fifth entry of
the VMS module, whose shim signals as a routine that govax lacks. LINK
offers this module before the system libraries for these names, so a program
linked with the VMS `STARLET.OLB` still receives the govax routines, and
govax does not need to decode the request blocks of `SYS$CLI`. The shims
read the descriptor of the entity name, ask the query, and write the value
through the caller's descriptor. A process with no DCL (one that `$CREPRC`
created with an image) has no parse, and every routine returns
`CLI$_INVREQTYP`.

**A process's own commands.** `SET COMMAND` doesn't rebuild a table. It adds
an overlay to the DCL of the process (`commandTable` in `dclshell`). The
overlay holds the verbs that the command read, each with the grammar of the
file that defined it, and the system verbs that the command deleted. A
command's verb is matched among the names in the overlay and the system
names that are not replaced or deleted, by the DCL rule for abbreviations.
The command is then parsed by the grammar that owns the verb. The system
grammar, which every process shares, is never changed, and the new DCL of a
subprocess starts without an overlay, as on VMS.

**A program's own table.** `SET COMMAND/OBJECT` writes an object module
whose global symbol is the address of a table in a format that only govax
has. The table holds the following:

- the text `GOVAXCLD`
- a version
- the number of routines
- the length of the text
- a vector of the addresses of the `ROUTINE` clauses (`.ADDRESS` directives,
  so LINK relocates them to the program's routines)
- the definitions as text, with comments and layout removed

`CLI$DCL_PARSE` checks the header and reads the text with the same CLD
reader. Because the definitions are text, the table can be read with `DUMP`,
and there is only one reader.

`CLI$DCL_PARSE` is a shim that calls back (section 10.6). It may call the
program's prompt routine for the line and for each continuation, and the
program's parameter routine for a missing required parameter. A good parse
is kept as the image's own (`Environment.ImageData`), and the CLI$ routines
answer from it in place of the DCL parse, until a call with neither a line
nor a prompt routine restores the command that ran the image. A refusal is
signaled as DCL would show it, with the condition and then the part of the
line that it concerns, and is also returned. `CLI$DISPATCH` finds the
routine of the active entry in the vector and calls it with a `CallRequest`
marked `Tail`. The routine returns to the instruction after the stub's XFC,
so its R0 is the result of the shim without the shim running again, and the
stub's RET returns that R0 to the caller of `CLI$DISPATCH`.

### 10.10 Differences from VMS

- **Services run in Go, in the caller's mode.** There is no change mode
  dispatcher, no kernel or executive stack in use during a service, and no
  inner-mode code that a program could trace. A program that traces itself
  through a service sees the XFC and RET of the vector. `$CMKRNL` and
  `$CMEXEC` do change mode, to run the program's routine.
- **The services that raise `SS$_SSFAIL`** is decided by the list in the
  Internals book of the services that change mode, with the RMS services
  added. Services that VMS added later are assumed to change mode too. The
  list has not been checked on VMS.
- **A CHME or CHMK from a program** reaches no VMS dispatcher. In a
  single-user system, the SCB vector of CHME isn't set, so a CHME stops the
  console, where VMS would return `SS$_ILLSER` for a code that it doesn't
  know. A CHMK reaches the microkernel's own dispatcher (section 8.6). In a
  multiuser system, either instruction leaves `SS$_ILLSER` in R0, and the
  program continues (`cpu/handlefault.go`).
- **No compatibility mode.** `$DCLCMH` keeps a compatibility mode handler,
  which nothing calls. A call of `$DCLCMH` from kernel or executive mode
  returns `SS$_IVSSRQ`. That status is a govax choice, because the manual
  states only that the service is for user and supervisor modes.
- **Most run-time library routines are Go**, so a program can't step into
  them past the stub's XFC. A condition that such a routine raises is in the
  library, at the stub's XFC, with one library frame where the VMS routine
  may have had several (for LBR$INI_CONTROL, VMS has 2 frames and govax has
  1). A real library can be named instead (section 10.5).
- **The library images run only on govax.** Their stubs are XFCs, which a
  VAX reserves to customers, so on VMS each stub would fault. Their vectors
  and GSMATCH values are the VMS ones, but their sizes and sections are
  their own.
- **`$EXIT` is one instruction.** The VMS `$EXIT` runs in the caller's
  mode, on the caller's stack, as instructions that a program can trace. The
  govax `$EXIT` is Go code inside one XFC instruction. A program that traces
  itself into `$EXIT` therefore counts fewer trace traps than it counts on
  VMS. The two systems also differ for an image that has declared an exit
  handler and that calls `$EXIT` with a stack pointer that addresses no
  memory. In govax, the image ends with an access violation as its status,
  and the handler isn't called. VMS 7.1 reported an access violation in
  `$EXIT` itself and then a second fault, and called the handler with the
  status of the second fault.
- **A missing service or routine signals** `SS$_UNSUPPORTED` with
  `GOVAX-E-NOTIMPL`, where VMS would have the routine. The program runs up
  to the call.
- **The message lookup reads lists, not memory.** VMS maps the process
  message file into P1 and searches the message sections in the address
  space of the process. govax searches the sections that it parsed when it
  read each image file, and it adds nothing to P1 for SET MESSAGE (section
  10.7). The answers are the same for a program that does not write over
  its own message sections.
- **The process message file is not searched for an image that is installed
  with privileges**, and a message file has a size limit of 4,096 blocks.
  Both rules are govax rules, not VMS rules (section 10.7).
- **Command tables have a format that only govax uses.** A table that the
  VMS Command Definition Utility made can't be read (`CLI$_INVREQTYP`),
  `SYS$CLI` doesn't decode the VMS request blocks, and `SET COMMAND/TABLE=`
  and `/OUTPUT=`, which write table images on VMS, are refused (section
  10.9).
- **An image that govax links and that calls a `CLI$` routine runs only on
  govax.** The stubs that LINK supplies (section 10.9) are XFCs, an opcode
  that a VAX reserves to customers. VMS 7.1 activated such an image, and its
  first `CLI$PRESENT` stopped with `SS$_OPCCUS`. When the MACRO code of the
  same program is assembled and linked on the VAX, the image includes the
  VMS `CLI$INTERFACE` module and runs there. No other routine is a stub
  inside the image: LINK binds system services to the VMS vector addresses,
  and library routines to the shareable images that the image names.

## 11. Starting the system

A real VAX starts VMS from its console. The console program in the boot ROM
initializes the processor, finds a boot device, and loads VMB, the primary
bootstrap. VMB sizes memory and loads SYSBOOT. SYSBOOT reads the SYSGEN
parameters and loads the executive. The executive initializes itself,
creates the swapper, and then creates a STARTUP process. The STARTUP process
runs `SYS$SYSTEM:STARTUP.COM` and, last, the site's `SYSTARTUP_VMS.COM`.
Only then can anyone log in.

govax has most of the same pieces in a different order, because the console
*is* the program that the user runs. The Go program starts first, with a
console and no machine. It mounts the system volume and reads its grammars.
Then process 1, which is the console's own process, runs `STARTUP.COM` as
its login command procedure. That procedure builds the VAX with console
commands: memory, the address space, the microkernel, and the initial
devices. The page file, the user's own startup procedure, and the user's
commands come after it. The measurements below are from a session that was
started on a fresh system volume.

| Step | Where | What |
| --- | --- | --- |
| 1 | `cmd/govax` | the command line, the configuration profile, the terminal |
| 2 | `console.New`, `Console.Init` | a console, a DCL interpreter, and a 1 MB machine with no address space |
| 3 | `dclcmd.MountSystemVolume` | the system volume created or refreshed, mounted as `DUA0:`, and its logical names |
| 4 | `cmd/govax/grammarfiles.go` | the grammars of the console and the debugger |
| 5 | `cmd/govax` | the `--attach` and `--mount` containers and the default volume |
| 6 | `STARTUP.COM` | the system names, `INIT/VAX`, `INITIALIZE/MEMORY`, the microkernel and its initialization, the devices, the installed shareable images, `SYSTARTUP_VMS.COM` |
| 7 | `Machine.StartPageFile` | the page file, when paging is on |
| 8 | `vax.startup.procedure` | the user's own procedure, if one is configured |
| 9 | `Console.LogIn`, `Console.RunCommandLine`, the prompt | the login, then the one-shot command or the user's commands |
| 10 | `Console.EndSession` | the files of process 1 closed, every volume dismounted |

A start on an existing system volume takes 20 to 30 ms on the development
machine. Creating the volume the first time adds about 190 ms.

### 11.1 The program and its console

`main` (`cmd/govax/main.go`) passes the command line to the `app-cli`
package of `tucats/gopackages`. That package reads the options
(`cmd/govax/grammar.go`), the subcommand (`console` unless another is
named), and the configuration profile. A profile is a set of `vax.*`
settings in `~/.govax/govax.json`, and the `--profile` option selects one.
Before the options are read, `hostpath.ExpandArgs` (`internal/hostpath`)
replaces a leading `~` in a path on the command line with a home directory.
It also does so for a path that follows the `=` of an option, which a shell
does not expand. Every setting that govax reads is listed in `configKeys`
(`cmd/govax/audit.go`). `auditConfig` warns of a setting in the profile that
is not in the list, which is usually a misspelling.

The `run`, `macro`, `fortran`, `pli`, `link`, `library`, and `analyze`
subcommands each become a console command. For example,
`govax run hello.exe` becomes the console command `RUN "hello.exe"`, which
is kept as the *one-shot command* for step 9. The `tape`, `script`, and
`probe` subcommands, `analyze --disk-structure`, and the `config` subcommand
that gopackages supplies do not become console commands.

Each profile is a system of its own, and its host files are in the *root* of
the profile. The root is the directory that `vax.root` names, or
`~/.govax/PROFILE_root` when the setting is absent (`cmd/govax/root.go`).
`run` calls `ensureRoot` before it reads any of those files. `ensureRoot`
finds the root and, if the root does not exist, creates it and reports
`%GOVAX-I-ROOT`. It creates the root under a lock in `~/.govax`, so that two
sessions that start at the same time do not both create it. By default, the
root holds the following files (`dclcmd.SystemFileName`, `uaf.DefaultName`,
`jobqueue.DefaultName`, ...):

- the container of the system volume
- the authorization file
- the queue file
- the SSH host key
- the prompt histories

A key that names one of these files elsewhere takes precedence, and a
relative path in such a key is relative to the root (`hfs.FromRoot`). The
machine carries the root and the name of the profile (`Machine.HostRoot`,
`Profile`) to the code that reads the path of a key later. That code
includes the printers, whose default queue directories carry the name of the
profile (`hostprint.Place`), and the scratch directory of EDIT/HOST. The
list of the containers that may be attached, `containers.json`, is also read
from the root (section 9.2).

When `ensureRoot` creates the root of the default profile, it moves into the
root the files that an earlier govax, which had no roots, kept in `~/.govax`
itself (`cmd/govax/rootmove.go`). If a running govax holds the lock of the
system container or of the queue manager, `ensureRoot` stops before it
creates anything and reports `%GOVAX-F-ROOTBUSY`.

A root is deleted with its profile. `main` registers `deleteProfileRoot`
with gopackages (`OnDeleteProfile`), and gopackages calls it with the
settings of the profile before `govax config remove` deletes the profile.
The function treats the root as follows (`cmd/govax/rootdelete.go`):

- It deletes a root that is in its default place, unless a session holds its
  locks.
- It keeps a root that `vax.root` names.
- If the root is in use, or if it cannot be deleted, the function stops the
  deletion of the profile.

In the same way, `govax config copy`, which copies the settings of one
profile into another, calls `copyProfileSettings` (`OnCopyProfile`). That
function omits `vax.root`, and any key that names one of the system's files
by a path that does not depend on the root, so that the copy is a system of
its own (`cmd/govax/rootcopy.go`).

`run` then creates the console (`console.New`), which is two things over one
machine: a `machine.Machine` (`NewMachine`, `machine/machine.go`) and the
DCL `dclshell.Interpreter`. The machine is created with its device table,
its mount table, its RMS session, and the logical name database of
process 1. In that database, the 4 process-permanent names (SYS$INPUT,
SYS$OUTPUT, SYS$ERROR, and SYS$COMMAND) are already defined, each as the
console terminal, `_TTA0:`. `newRTL` later opens the terminal as
process-permanent files and defines the names again (sections 11.5 and 8.7).
These structures outlive every machine that `INIT` creates: a volume that
was mounted, a logical name that was defined, or a DCL symbol that was set
before `INIT` is still there after it. The interpreter creates the DCL of
process 1, its `Shell`, and installs the DCL hooks in the machine (where the
output of a command goes, the default directory, `$STATUS`, Ctrl/Y).

At a terminal, `run` also sets up the host terminal as a driven line: the
terminal is raw for the whole session, and the govax terminal driver edits
and echoes each line (`cmd/govax/drivenconsole.go`, sections 7.12 and 8.8).
When the input is a pipe or a file, or when the output of a one-shot command
is not the terminal, govax reads the input one line at a time, and Ctrl/C,
Ctrl/Y, and Ctrl/Z have the meanings that they have on VMS
(`cmd/govax/attention.go`, section 7.13).

`run` then creates a small machine with `Console.Init(minimumVAXMemory)`:
2,048 pages, which is 1 MB, with memory mapping off. This machine exists
only so that commands that need a machine work before `STARTUP.COM` creates
the real one. The mount of the system volume, which comes next, is Go code
that needs no machine.

### 11.2 The system volume

The system volume is the system disk of govax. It is an ODS-2 volume in a
container file, which by default is `govax-system.dsk` in the root of the
profile. govax mounts it on `DUA0:` with the label `GOVAXSYS` every time it
starts. The volume holds what a VMS system disk holds for the same purposes,
in the same directories. Its contents are files that a user can read, edit,
and rebuild with DCL commands. The table in `internal/sysvol/files.go`,
which `Files()` returns, lists them:

| Directory | Logical name | What |
| --- | --- | --- |
| `[SYSTEM.SYSEXE]` | SYS$SYSTEM | `TYPE.EXE`, the TYPE command; `VMOUNT.EXE` and `DISMOUNT.EXE`, the MOUNT and DISMOUNT commands; `WHAT.EXE`, `FCALC.EXE`, and `PCALC.EXE`; `PAGEFILE.SYS`, the default page file (created by the pager, not supplied) |
| `[SYSTEM.SYSMGR]` | SYS$MANAGER | `STARTUP.COM`, `SYSTARTUP_VMS.COM`, `SYLOGIN.COM`, `SYSHUTDWN.COM`, `ADDUSER.COM`, the grammars `CONSOLE.DCL` and `DEBUG.DCL` |
| `[SYSTEM.SYSHLP]` | SYS$HELP | `HELPLIB.HLB`, `DBG$HELP.HLB`, `UAFHELP.HLB`, `SYSMANHELP.HLB`, `DISKQUOTAHELP.HLB`, `EDTHELP.HLB`, their `.HLP` sources below it, and the example programs in `[SYSTEM.SYSHLP.EXAMPLES]` (SYS$EXAMPLES) |
| `[SYSTEM.SYSLIB]` | SYS$LIBRARY, SYS$SHARE | `STARLET.MLB`; the run-time library images `LIBRTL.EXE`, `LIBRTL2.EXE`, `MTHRTL.EXE`, `LBRSHR.EXE`, `SECURESHR.EXE`, `SECURESHRP.EXE`, `HFSRTL.EXE`, `DECC$SHR.EXE`, `CMA$TIS_SHR.EXE`, `MOUNTSHR.EXE`, and `DISMNTSHR.EXE`; `FTNRTL.EXE`, `PLIGRTL.EXE`, `DCLSHR.EXE`; `FORSYSDEF.TLB`, `PLIGSYSDEF.TLB` |
| `[SYSTEM.SYSMSG]` | SYS$MESSAGE | message files, which SET MESSAGE names |
| `[SYSTEM.SOURCES]` | SYS$SOURCES | `KERNEL.ASM` and `SSDEF.ASM`; the sources of FTNRTL, PLIGRTL, the run-time library images, and STARLET; the procedures that rebuild them |

`Files()` lists 334 files in the 19 directories of `sysvol.Directories`.
Every file comes from govax itself, from the following packages:

- `internal/bootdata`: the embedded startup procedures, grammars, help
  libraries and their sources, STARLET, and the microkernel
- `internal/ftnrtl` and `internal/plirtl`: the FTNRTL and PLIGRTL images and
  their sources
- `internal/rtlimage`: the run-time library images and their sources
- `internal/dclshr`, `internal/mountcmd`, `internal/what`, `internal/fcalc`,
  and `internal/pcalc`: the programs and their sources
- `internal/sysdeflib`: the FORTRAN and PL/I definition libraries, which
  `internal/fortran/sysdef` and `internal/pli/sysdef` build

Each image and library names the govax build that created it, an image in
its linker identification and a library as its librarian
(`internal/buildver`). A generator assigns a committed file a new version
only when the file changes, so a refresh of the system volume replaces an
image only when its contents differ. A release build keeps the embedded
files compressed in the executable (`internal/embedzip`).

**Mounting it** is the work of `dclcmd.Context.MountSystemVolume`
(`dclcmd/sysvolume.go`). `run` calls it before it reads the grammars,
because the mount needs no grammar: it is Go code in RMS and `ods2`. The
function works in this order:

1. It finds the container, which is the file that `--system-file` names, or
   `vax.default.system.file`, or the default. If the container does not
   exist, it creates one: an RD54 that is initialized with the label
   `GOVAXSYS` (`InitializeContainer`, the same as `INITIALIZE/CONTAINER`).
   The `--system-initialize` option creates the container again and keeps
   the old one as `FILE.old`. `--system-file none` means that there is no
   system volume.
2. It acquires a host lock on the container (`internal/hostlock`). A second
   govax session finds the lock held and mounts the volume read-only
   (`%MOUNT-I-SYSREADONLY`), so two sessions never write to one volume. This
   is the one container that is read without a lock while another session
   writes it.
3. It mounts the volume on its device, checks the label, and marks the
   volume as the system volume in the mount table (`MountTable.SetSystem`),
   so that `DISMOUNT` refuses it. The device is the one that
   `--system-device` names, or `DUA0` by default. A controller name alone,
   such as `DUA`, means the next free unit of that controller.
4. It defines the system's names for the volume (`dclcmd/sysnames.go`) in
   the system table at executive mode, as the VMS bootstrap defines its own
   names. `SYS$SYSDEVICE` is `_DUA0:`, and `SYS$SYSROOT`, `SYS$COMMON`, and
   `SYS$SPECIFIC` are all the root `_DUA0:[SYSTEM.]`. Each name is concealed
   and terminal, so a file that is reached through one is shown by the
   logical name, and `SYS$SYSROOT:[SYSEXE]` is the directory
   `[SYSTEM.SYSEXE]` (section 9.5 describes rooted directories). VMS has a
   root for each system, `[SYS0.]`, with a common half and a specific half.
   govax has one system and one root, and both halves are that root.
5. On a volume that is mounted for writing, it brings the files up to date
   (`sysvol.Refresh`, `sysvol/populate.go`), unless the refresh stamp of the
   volume indicates that nothing has changed since the last refresh
   (described below).

**The refresh** is how a newer govax puts its files on an older volume
without losing the user's changes. Each file is one of two kinds. A
*supplied* file belongs to govax, which keeps it current. A *seeded* file is
written once as a starting point and belongs to the user from then on
(`SYSTARTUP_VMS.COM` and `SYLOGIN.COM` are the seeded files). The volume
keeps a manifest, `[SYSTEM]GOVAX$FILES.DAT`, which holds a SHA-256 digest of
each supplied file as govax last wrote it. The refresh compares 3
things: the file on the volume, the digest in the manifest, and the copy in
this govax. It decides as follows:

- A supplied file that is missing is written.
- A supplied file that is already the same as the copy in this govax is left
  alone.
- A supplied file that matches the digest in the manifest is an older govax
  copy that the user has not changed. The new copy is written as a new
  version, and the old version is kept below it.
- Any other supplied file was changed by the user and is never written.
  govax reports it once for each new copy, with `%MOUNT-I-SYSKEPT`, and
  continues with the user's file.
- A seeded file is written only if it is missing and the manifest does not
  record that it was created before, so a seeded file that the user deleted
  stays deleted.

A help library is compared module by module, so a module of the user's own
in `HELPLIB.HLB` does not stop the rest of the library from being refreshed.
The refresh logs what it writes in `[SYSTEM]GOVAX$UPDATE.LOG`.

**The refresh stamp** (`dclcmd/sysstamp.go`) lets a start skip the refresh
when the refresh could find nothing to do. The refresh reads every file that
govax supplied and the copy of each in govax. That costs tens of
milliseconds, which a one-shot command would pay at every start. The refresh
can find something to do only in two cases: the files in govax changed (the
executable is a different one), or the volume changed (the user changed or
deleted a file). A host file beside the container,
`govax-system.dsk.refreshed`, records two things. The first is the identity
of the executable: its version, build time, path, size, and modification
time (`executableIdentity` in cmd/govax). The second is the size and
modification time of the container. A start that finds the same identity,
and the container as the stamp records it, skips the refresh.

The stamp is deleted as soon as the volume is mounted for writing.
`SystemStamp.Finish` writes it again after the session's volumes are
dismounted, but only if nothing wrote to the volume after its refresh. Two
tests decide that. The mount table's count of block writes to the container
must be unchanged (`rms.MountTable.BlocksWritten`, a count that is kept when
the container leaves its drive), and the size and modification time of the
container must be unchanged. A session that wrote to the volume, or that
crashed, leaves no stamp, so the next start still restores a supplied file
that the user deleted. The `--system-refresh` option
(`SystemVolume.Refresh`) refreshes the volume regardless of the stamp. A
system with no identity, such as the one that the tests create, refreshes at
every start and creates no stamp.

The refresh also assigns every directory and file its owner and protection
(`sysvol/profile.go`). The owner is `[1,4]`. The protection of a file is
(S:RWED,O:RWED,G:RE,W:RE), and the protection of a directory is the same
without delete access. As a result, any account can read the system's files,
and only SYSTEM can change them. Each profile that the refresh sets is
recorded in the manifest beside the digest, as
`OWNER=[1,4] PROTECTION=(...)`. The record of a directory holds nothing
else. A profile that the manifest already records is not set again, so an
older volume is corrected once, and a later `SET SECURITY` by the user stays
in effect. A new version of a file receives the protection of the previous
version, which is an RMS rule, so an update keeps the protection too. Only a
file that is created where there was none receives the govax profile again.
`SetProfile` in the `Volume` interface is the RMS side of this, and it uses
the same `SecurityObject` code that `SET SECURITY` uses.

Nothing about the system volume can stop govax from starting. If the
container cannot be created, opened, or mounted, or if it has the wrong
label, govax reports `%MOUNT-W-NOSYSVOL` and continues with no system
volume. It then uses its built-in files: the startup procedure, the
microkernel source, the grammars, and the libraries that are embedded in the
program.

### 11.3 The grammars and the files that govax reads at startup

Every console command and debugger command is parsed by a grammar
(`internal/dcl`). `CONSOLE.DCL` is the grammar of the console, and DCL and
the machine bind its verbs. `DEBUG.DCL` is the grammar of the debugger.
govax reads both through its *resolver* (`internal/respath`), which looks
for a file by name in 4 places, in this order:

1. the name as it is given
2. the directories that `--path` and the `vax.path` setting name
3. the system volume, for the names in `sysvol.Resolved`, which
   `dclcmd.SystemFS` opens through RMS
4. the files that are embedded in govax

A host copy comes first so that a developer can try a changed grammar
without changing the volume. The copy on the volume belongs to the user, and
it may be old or damaged. If that copy does not parse, or if it lacks a
command that this govax binds, govax reports `%GOVAX-W-SYSGRAMMAR` and uses
its built-in copy (`cmd/govax/grammarfiles.go`).

After the grammars are read, `run` handles the containers that the command
line names, in the order given. An `--attach` option puts a container in a
drive and does not mount its volume. A `--mount` or `--mount-write` option
also mounts the volume. A reel for a tape drive waits until `STARTUP.COM`
has defined the tape drives (section 11.9). `run` then mounts the configured
default volume (`vax.default.volume.*`) and sets it as the default device
and directory (`dclcmd/defvolume.go`).

### 11.4 STARTUP.COM

`Console.RunStartup` (`console/startup.go`) runs the `STARTUP.COM` of the
system volume at command level 1, in the way that a login command procedure
runs before a user's first command. It names the file by device and
directory, `DUA0:[SYSTEM.SYSMGR]STARTUP.COM`, so that it does not depend on
a logical name that is not defined at that point. If there is no system
volume, it runs the copy that is built into govax. `STARTUP.COM` is an
ordinary DCL procedure. A command that fails ends it, as the DCL default
`ON ERROR THEN EXIT` specifies, and its lines without a `$` are data for the
program that reads its input.

The following listing shows the commands of the procedure that act on the
system. `SET VERIFY` displayed them when the procedure was run a second time
in single-user govax with the default settings. The listing omits the
comments and the DCL that chooses values and tests conditions. A line that
begins with `...` stands for commands like the one above it, one for each
name that the line lists:

```text
$ define/system/executive_mode sys$system  sys$sysroot:[sysexe]
   ...                         sys$manager, sys$help, sys$library,
                               sys$share, sys$sources, sys$examples
$ define/system/executive_mode sys$sylogin "SYS$MANAGER:SYLOGIN"
$ init/vax ^d16384
$ initialize/memory /p0=16384 /p1=8192 /s0=8192 -
     /ksp=20 /esp=8 /ssp=32 /isp=4
$ asm sys$sources:kernel.asm
$ set quantum 1
$ debug
go exe$initialize
%SYSTEM-S-INIT, Kernel initialized

exit
$ set debug nouserhalt
$ set radix dec
$ define/device TTA0/devclass=term/devtype=vt100/devbufsiz=80/devchar=201588743/ownuic=65540 -
        /devdepend=402690992/devdepend2=2030047232
$ define/device nla0/devclass=mailbox/devtype=null/devchar=202702849/ownuic=65537/devbufsiz=512
$ define/device lpa0/devclass=lp/devtype=lp11/devbufsiz=132 -
        /devchar=134479875/devchar2=512/devdepend=1107296418/ownuic=65540
$ define/device mua0/devclass=tape/devtype=tu81/devbufsiz=2048 -
        /devchar=205799480/devchar2=8737/devdepend=1216/devdepend2=260 -
        /ownuic=65540/medianame=TU81/mediatype=MU
   ...                         mua1, mua2, mua3
$ install add sys$share:librtl/open/header_resident/shared
   ...                         librtl2
$ define/system/executive_mode mthrtl sys$share:mthrtl.exe
$ install add sys$share:mthrtl/open/header_resident/shared
   ...                         lbrshr, secureshrp, secureshr, mountshr,
                               dismntshr, hfsrtl, decc$shr, cma$tis_shr,
                               ftnrtl, pligrtl, dclshr
$ if f$search("SYS$MANAGER:SYSTARTUP_VMS.COM") .nes. "" then -
        @sys$manager:systartup_vms
```

The procedure has the following parts:

- **The system names.** The procedure defines the system names only when
  `SYS$SYSDEVICE` indicates that there is a system volume. `SYS$SYLOGIN`
  names the system login procedure, which DCL runs first at each login
  (section 7.15).
- **The machine.** The memory sizes are the defaults in the procedure unless
  the `vax.memory.*` settings name other sizes. The procedure reads the
  settings with `F$CONFIG`, a lexical function that only govax has. When
  `vax.sysgen.paging.enable` is true, P0, P1, and S0 are 0 unless they are
  configured, and `INITIALIZE/MEMORY` treats 0 as a request for its paging
  defaults. The microkernel is assembled from the file on the volume, so an
  edited `KERNEL.ASM` is the one that runs. Without a volume, it is the
  `kernel.asm` that is built into govax. Sections 11.5 to 11.7 describe
  these steps.
- **The devices** (section 11.8). The procedure defines the console terminal
  under the name that the logical name `TT` translates to, which is `OPA0`
  in a multiuser system. It then defines the null device, the line printer
  `LPA0:`, and the tape drives. It defines each of `LPA1:` to `LPA7:` only
  when the printer is configured, and as many tape drives as the
  `vax.tape.drives` setting specifies.
- **The installed images.** `INSTALL ADD` installs each shareable image that
  govax supplies in `SYS$SHARE`, if the image is on the volume. The VMS
  startup procedure installs the VMS libraries in the same way, and each VMS
  library has the qualifiers that the VMS procedure uses for it, so the
  qualifiers differ from one command to the next. The images must be
  installed because an image that is installed with privileges may use only
  installed shareable images (section 7.14). `MTHRTL` has a logical name as
  well, as on VMS, where a system with a vector processor may define the
  name as another image.
- **The site procedure.** `SYS$MANAGER:SYSTARTUP_VMS.COM` runs last. govax
  creates this file once and never replaces it, so it is the place for the
  commands of a site.

The `SYSTARTUP_VMS.COM` that govax creates has these commands:

```text
$ set noon
$ define/device/nolog mda0 /maxblock=40000
$ if $status then mount/nolog mda0: scratch
$ if f$getdvi("MDA0","MNT") then -
      set security/protection=(s:rwe,o:rwe,g:rwe,w:rwe) mda0:[000000]000000.dir
$ set on
```

They create a RAM disk, `MDA0:`, of 40,000 blocks (section 9.2), mount it
with the label SCRATCH, and make its top directory writable by every
account. The system login procedure, `SYLOGIN.COM`, then creates a directory
on that volume for each account that logs in, and defines `SYS$SCRATCH` as
that directory in the job table. The file also holds, as comments, the
commands that start the queue manager with a batch queue (`SYS$BATCH`) and a
print queue on `LPA0:` (`SYS$PRINT`), and the command that installs WHAT. A
site enables each group by removing the comment marks.

### 11.5 INIT/VAX: a new machine

`INIT/VAX ^d16384` calls `Machine.Init` (`machine/init_vax.go`). It deletes
every other process, then creates a new machine of the requested size,
rounded to a whole number of pages. The new machine has the following parts:

- a new `registers.CPU`, with every register and the PSL zero
- a new `vm.Memory`
- a new `cpu.Engine`, which reads the engine's settings, the clock among
  them, when it is created (section 4.4)
- a new VMS

`newRTL` (`machine/machine.go`) creates the new VMS, and it does the same
work whenever the machine is created again, by `INIT`, `INITIALIZE/MEMORY`,
or `ZERO`. It closes the files that the old process 1 left open, and the old
page file. It then creates a `corevms.System` on the new CPU and memory,
which shares the devices and mounts of the machine (section 3.5). Then it
does the following:

- It registers the routines of the run-time libraries in the shim table of
  the `System` (section 10.5): the routines of LIBRTL, MTHRTL, LBRSHR,
  SECURESHR, MOUNTSHR and DISMNTSHR, and HFSRTL (`librtl.Register`,
  `mthrtl.Register`, `lbrrtl.Register`, `securertl.Register`,
  `mountrtl.Register`, and `hfsrtl.Register`). It also binds the same
  routines to the keys of the library images (`bindRTLKeys`).
- It names the node (`nameNode`). The node name is the `vax.node.name`
  setting or, when the setting is absent, the short name of the host
  computer in uppercase (`corevms.HostNodeName`). `$GETSYI`,
  `LIB$GET_HOSTNAME`, SHOW SYSTEM, and full device names use it.
- It supplies the `System` with the process settings (`vax.process.*`) and
  the SYSGEN parameters (`vax.sysgen.*`, section 6.1), and its hooks into
  the machine: the image activator for the processes that `$CREPRC` creates,
  the names for the traceback, and the AST exit stub.
- When there is a system volume, it reads the security settings that are
  kept from one start to the next, `VMS$OBJECTS.DAT` and
  `VMS$AUDIT_SERVER.DAT` (`System.LoadSecurityFiles`, section 8.1), before
  `STARTUP.COM` defines the devices.
- It sets the clock of the `System` to the engine's system time, and the
  boot time (`SYI$_BOOTTIME`) to the present time on that clock. It installs
  the `System` as the scheduler of the engine if `vax.process.scheduler` is
  on (section 7.5).
- It creates the `corevms.Environment` of process 1 on the logical name
  database of the machine. It opens the console terminal as the
  process-permanent files SYS$INPUT, SYS$OUTPUT, SYS$ERROR, and SYS$COMMAND
  (section 8.7), as LOGINOUT does on VMS for the process of a terminal. The
  names then lead to the terminal by its full device name, which includes
  the node name: `_GOVAX$TTA0:` on a node named GOVAX.

`Zero` then clears the symbols and the memory-management registers, MAPEN
among them, and sets every stack pointer to the last longword of physical
memory. At this point, the machine is a VAX with memory, a processor in
kernel mode at IPL 0, and no address space.

### 11.6 INITIALIZE/MEMORY: the address space

`INITIALIZE/MEMORY` (`Machine.VMInit`, `machine/vminit.go`) lays out the
address space that section 5.5 describes. It does the following, in order:

1. It calculates the sizes of the regions and refuses sizes that cannot
   work, with `P1TOOSMALL`, `VMTOOLARGE`, or `S0TOOSMALL`. When paging is
   off, the regions that are given as 0 share the physical memory that is
   left. When paging is on, they receive the paging defaults.
2. It deletes the other processes and creates the memory, the engine, and
   the `System` again, so that physical memory is all zeros. The paging mode
   selects the frame allocator of `vm` (section 6.1).
3. While MAPEN is 0, it writes the system service vector of VMS V1 at
   physical address 0 (section 10.2), and the system page table after it, in
   which S0 page `n` maps frame `n`.
4. It writes the P0 and P1 page tables of process 1. Every entry is an
   invalid, user-owned page. When paging is on, only the part of P1 that
   exists receives such entries (section 6.11).
5. It lays out the kernel, executive, and interrupt stacks, the guard page,
   the scratch page (`CONSOLE$SCRATCH`), the first shim page, the SCB
   (SCBB), and the string pool, and assigns the rest of S0 to the S0 pool.
   (The supervisor stack is among the entries of the P1 table of step 4.)
6. It sets the registers: SBR and SLR, the registers from P0BR to P1LR, the
   5 stack pointers, SP, and the PSL. KSP, ESP, and ISP point to the
   tops of their stacks, SSP is `corevms.SupervisorStackTop`, `7FFED800`,
   and USP is `corevms.UserStackTop`, `7FE00000`. SP
   is KSP. The current mode in the PSL is kernel, and the previous mode is
   user.
7. It adopts those tables and stacks as the tables and stacks of process 1
   (`AdoptAddressSpace`, `AdoptStacks`). It sets VIRTUALPAGECNT, the size of
   the table area of every new process, to the size for process 1, unless
   the configuration names a value.
8. It turns MAPEN on and empties the TB.

`INITIALIZE/MEMORY` also discards the session of the interactive assembler
and the record that a microkernel was placed, because the memory that they
described has been cleared.

### 11.7 The microkernel

The VMS executive is VAX code: the scheduler, the pager, the system
services, and the drivers. govax implements all of those in Go. The part
that must be VAX code is small enough to be assembled at every start from
its source, `SYS$SOURCES:KERNEL.ASM`. govax calls this part the
*microkernel*. It contains the following:

- the exception and interrupt routines that the SCB names, and the
  dispatcher for the microkernel's own `CHMK` calls (section 8.6)
- `EXE$INITIALIZE`, which is described below
- a page of user-mode routines: the console output routines that the
  microkernel uses for its own messages, a few C library routines, and
  LIB$CALLG, which only executes a CALLG (section 10.5)
- a table of `.SHIM` declarations, which specify the names of the shims and
  the shareable image offsets that they stand for
- writable data: the head of the AST queue, the register save areas, the
  message texts, and the character table of the C library

**Assembling into live memory.** The console command `ASM`
(`Machine.Assemble`, `machine/asm.go`) assembles a file with `internal/asm`
in its console dialect, which is absolute and not relocatable. It then
deposits the result directly into the memory of the machine. One assembler
session lasts from one `INITIALIZE/MEMORY` to the next, so a file that is
assembled later can name the labels of an earlier file. In a session, P0
code starts at `200`, S0 code starts at the first page after the layout of
`INITIALIZE/MEMORY` (`s0Free`), and the SCB is at SCBB. `kernel.asm` starts
with `.MICROKERNEL`, which enables the directives that only a microkernel
uses:

| Directive | What it does |
| --- | --- |
| `.MICROKERNEL` | marks the assembly as the microkernel and enables the other directives |
| `.P1VECTOR` | writes the system service vector into P1 (`vmsdef.P1VectorTable`, section 10.2) and defines the name of each service |
| `.REGION SYSTEM` / `P0` | switches between the S0 and P0 locations of the session |
| `.SCB code, address` | stores a vector at SCBB + `code` (a stack can be named: `ISP` sets the low bit of the vector) |
| `.SHIM name, code, library, offset` | writes a shim stub (or names a routine of code 0) and defines `SHIM$library_offset` (section 10.5) |
| `.CONSOLE command` | names a console command to run while assembling; the govax assembler accepts it and runs nothing |

`depositAsmImage` copies 4 parts of the assembly into memory:

- the P0 code
- the S0 code, after it claims the pages for the code from the bottom of the
  S0 pool (`System.ClaimS0`)
- the SCB page
- the P1 vector, whose pages every process then maps as its own
  (`System.ShareP1`, section 5.6)

The symbols of the assembly are added to the symbol table of the console, so
`EXE$INITIALIZE` and the other labels can be named in commands. When
`EXE$INITIALIZE` is defined, the microkernel counts as placed
(`Machine.KernelPlaced`). From then on, `ASM` is a debugger command and not
a console command.

The last lines of the microkernel set its SCB:

```text
                .scb            exc$chmk,      exe$chmk
                .scb            exc$priv,      console$handler
                .scb            exc$accvio,    console$handler
                .scb            exc$resop,     console$handler
                .scb            exc$resaddr,   console$handler
                .scb            exc$tnv,       console$handler
                .scb            exc$tp,        console$handler
                .scb            exc$customer,  console$handler
                .scb            exc$bpt,       console$handler
                .scb            exc$chms,      console$handler
                .scb            exc$chmu,      console$handler
                .scb            exc$arith,     console$handler
                .scb            exc$interval,  exe$interval
                .scb            exc$software2, exe$deliver_ast
                .scb            exc$conwrite,  exe$tx
                .scb            exc$conread,   exe$rx
```

`console$handler` is the value `FFFFFFFF`, which cannot be the address of a
routine. An exception whose vector holds this value goes to Go, where the
VMS condition handling receives it (section 10.7). If no handler accepts the
condition, the run stops at the console (section 4.5). Every page of the
microkernel keeps the protection of S0, URKW: every mode can read the page,
and therefore run its code, and only kernel mode can write it. The code, the
user-mode routines, the data, and a spare buffer each start on a page of
their own, so that each could have a protection of its own. The source once
requested those protections with `.CONSOLE SET PAGE` lines, but the govax
assembler never ran the lines, and they have been removed.

**Initialization.** `EXE$INITIALIZE` is the only part of the microkernel
that runs on its own account. `GO` is a debugger command, so `STARTUP.COM`
starts the debugger with `DEBUG` and supplies `GO EXE$INITIALIZE` and `EXIT`
as data lines of the procedure. The routine runs in kernel mode, the mode in
which `INITIALIZE/MEMORY` left the PSL:

```text
exe$initialize: tstl            @#exe$init_done ; If we've already done
                bneq            exe$init_exit   ; this, just return
                mtpr            #^X40,#VAX$PR_RXCS
                movl            #1, @#exe$init_done
                bsbw            exe$init_say
                pushl           #^X02800000       ; desired PSL
                pushal          @#exe$init_halt ; desired PC
                rei                             ; do it

exe$init_exit:  bsbw            exe$init_say
exe$init_halt:  brw             exe$silenthalt

exe$init_say:   tstl            @#exe$verbose
                beql            _said
                pushal          @#exe$init_msg
                calls           #1, @#exe$put_output
                pushl           #^X0a                   ; LF
                calls           #1, @#exe$put_one
                pushl           #^X0d                   ; and CR
                calls           #1, @#exe$put_one
_said:          rsb
```

The routine enables the interrupt of the console receiver (which nothing
raises, as section 8.6 explains) and records that it has run. While it is
still in kernel mode, the routine writes its banner,
`%SYSTEM-S-INIT, Kernel initialized`, and a blank line after it. The banner
is written through `exe$put_output`, which executes one `XFC$CONSOLE_PUT`
for each string. The routine omits the banner when the console is quiet, as
it is for a one-shot command. It then leaves kernel mode in the only way
that a VAX can: it pushes a PSL and a PC and executes REI, which pops them.
The PSL, `02800000`, specifies supervisor mode, a previous mode of
supervisor, and IPL 0, so interrupts and ASTs can be taken from this point
on. REI saves SP as KSP and loads SP from SSP, the top of the supervisor
stack of process 1. Supervisor mode is the mode of a command interpreter
(section 7.11). Because the banner is written before the REI, no page of the
supervisor stack is in memory when the system starts. Then `exe$silenthalt`
executes `XFC #XFC$HALT_SILENT`, which stops the run without a message. The
debugger command `EXIT` ends the debugger session, and `STARTUP.COM`
continues with the processor in supervisor mode. The console's DCL reads
every later command in that mode, and each image that it runs starts in
user mode (section 11.10).

The microkernel doesn't start the interval clock, because govax keeps time
itself (section 4.4) and nothing needs the interrupt of the clock.

`STARTUP.COM` also changes 3 console settings. `SET QUANTUM 1`, which
comes before the debugger starts, sets the number of instructions in an
emulated millisecond (section 4.4). `SET DEBUG NOUSERHALT` turns a HALT
outside kernel mode into a privileged instruction fault, as the VAX
architecture specifies. Before this command, a HALT in any mode halts the
machine, so that a test program can stop it. `SET RADIX DEC` sets the radix
of the console to decimal.

### 11.8 Devices

`STARTUP.COM` first defines the two devices that VMS always has: the console
terminal and `NLA0:`, the null device. The console terminal is the device
that the logical name `TT` names, which is `TTA0:` in single-user govax and
`OPA0:` in a multiuser system. Each of the two has the device
characteristics, buffer size, and owner that VMS 7.1 showed for its own
device (`DEFINE/DEVICE`, section 8.1).

The procedure then defines the line printers. `LPA0:` is always defined.
Each of `LPA1:` to `LPA7:` is defined when one of its own `vax.printer.lpaN`
keys is set, which the procedure reads with `F$CONFIG`. Each printer has
class `DC$_LP` and is an LP11 with the characteristics that VMS 7.1 showed
for `LPA0:`, except that the lowercase characteristic is set. Its
`DEVDEPEND` holds the `$LPDEF` bits, with the page length in the top byte.
SET PRINTER, which requires OPER, changes the characteristics in the device
record, and SHOW PRINTER is SHOW DEVICE/FULL for the printer.

The procedure then defines the tape drives, which are TU81s from `MUA0:` up.
It defines as many as the `vax.tape.drives` setting specifies: 4 when the
setting is absent, and none when it is 0 (section 8.9).

The disks are not defined in `STARTUP.COM`. A disk drive is defined when a
container is put in it or a volume is mounted on it (section 8.1): `DUA0:`
for the system volume before `STARTUP.COM` runs, and the others by
`--attach`, `--mount`, or `MOUNT`. The terminal names of process 1 are
already defined, because `newRTL` opened them. A site that needs more
devices defines them in `SYSTARTUP_VMS.COM`, which `STARTUP.COM` runs last.

### 11.9 The steps after STARTUP.COM

When the procedure has finished, `run` continues in Go. It first puts the
reels that `--attach` named in the tape drives, which `STARTUP.COM` has
defined by this point. Then it performs the following steps:

1. **The page file.** When paging is on, `Machine.StartPageFile` installs
   the page file. The file is the one that `vax.sysgen.paging.file` names,
   or `SYS$SYSTEM:PAGEFILE.SYS` on the system volume if that volume is
   mounted for writing. The file is created or resized to
   `vax.sysgen.paging.size` blocks, unless `vax.sysgen.paging.defer` leaves
   that until the pager first needs the file (section 6.5). After this step,
   each new `System` installs its own page file when it is created.
2. **The user's procedure.** If `vax.startup.procedure` names a procedure,
   `run` runs it. The form of the name decides whether it is a volume file
   or a host file. A procedure that does not exist is skipped without a
   message. The procedure runs before the login, so it runs as SYSTEM
   regardless of the account that logs in.
3. **The login.** `Console.LogIn` logs process 1 in as its account (section
   7.15) and sets the default directory to the home of the account. In a
   session, but not for a one-shot command, the banner reports when the
   account last logged in, and `RunLoginProcedures` runs `SYS$SYLOGIN` and
   the account's own procedure.
4. **The one-shot command.** A command that was left on the govax command
   line (`Console.RunCommandLine`) is the input of command level 0 in place
   of the terminal, and the session ends after it. The console is quiet for
   a one-shot command: it displays no banner and no microkernel message.
5. **The prompt.** Otherwise, govax reads the terminal one line at a time,
   with the prompt of the reader that is active: `$ ` for DCL, `DBG> ` for
   the debugger (`SYSDBG> ` in a session of SYSDEBUG, the machine debugger),
   or `ASM> ` for the assembler. While a line is typed, the other processes
   run (section 7.12).

Before the login, in a session but not for a one-shot command, `run` also
starts the queue manager if the queue database records that it was running
(`Console.ResumeQueueManager`, section 7.16). A multiuser system
(`--multiuser`) then omits the login, the one-shot command, and the prompt.
Process 1 becomes the job controller, the console is the terminal OPA0, at
which users log in (an account is logged in there at the start only if
`--user` names one), and the system loop runs until the system shuts down
(section 7.18).

The `--instruction-limit` and `--time-limit` options apply only from step 4,
so a limit that is meant for a runaway program does not stop the start of
the system itself. When the session ends, `Console.EndSession` closes the
files that process 1 left open. The mount table then dismounts every volume,
so that each container holds all its blocks, including its bitmaps. Last,
`run` releases the memory of the RAM disks, whose blocks exist only in
memory.

### 11.10 Running an image

`RUN` uses everything that the earlier sections describe. `Machine.Run`
(`machine/run.go`) does the following for process 1:

1. **Ends what came before.** An image that was stopped and never exited
   (after a breakpoint, a Ctrl/C, or a limit) is run down at this point
   (`EndAbandonedImage`). The CPU returns to process 1 if a run left it in
   another process, and the debugger discards the breakpoints of the old
   image.
2. **Activates in kernel mode.** The activation writes the image into pages
   that a user-mode program cannot write (the header, before the protection
   of the sections is set). The machine therefore switches to kernel mode
   and the kernel stack for the activation, and switches back afterward.
3. **Writes the console's stubs** the first time that an image is run
   (`EnsureShims`, section 10.5). The stubs are for the console's own
   programs and for the libraries that govax stands for.
4. **Activates the image** (`ImageProcess.ActivateImage`), as described
   below.
5. **Builds the IMAGE$INIT driver** (`buildDriver`), as described below.
6. **Starts the driver**, under the debugger if the image was linked
   `/DEBUG` or if RUN specified `/DEBUG`, and otherwise directly.

**Finding the image.** The main image is found by the rules that MACRO and
LINK use (`rms.Session.Locate`). A VMS file specification, or a bare name
while the default directory is on a volume, names a volume file with the
default type `.EXE`. Anything else, or a name with `/HOST`, names a host
file. `findImage` (`machine/image.go`) looks for the host file as the name
is given, with `.exe` added when the name has no type, then in lowercase,
and then in any case. A shareable image is found by the rules of the image
activator (`machine.ImageLocator` over `rms.ImageLocator`,
`rms/shareable.go`), in this order:

1. If govax stands for the image, the image has no file, and its routines
   are the console's stubs, unless a logical name with the name of the image
   is defined. govax stands for the VMS run-time libraries that it has no
   image of: FORRTL, VAXCRTL, BASRTL, and others (`machine.Emulated`).
   LIBRTL, MTHRTL, and the other library images of govax are files in
   `SYS$SHARE`, which the next rule finds.
2. The rules of `$PARSE` are applied to the name with the default
   `SYS$SHARE:.EXE`, and each element of a search list is tried in turn.
3. A host file is tried: first in the host library directory
   (`vax.library`), then as the name is given.
4. An image that is built into govax is used (`internal/builtinimage`):
   `FTNRTL.EXE`, `PLIGRTL.EXE`, `DCLSHR.EXE`, or one of the run-time library
   images.

As a result, `DEFINE LIBRTL dua1:[mylib]librtl.exe` runs a program with
another LIBRTL, for example one that was rebuilt with a routine in VAX code.
A user's own `FTNRTL.EXE` in SYS$SHARE is found before the built-in one. An
image that no rule finds is reported with `ACTIMAGE` and `IMAGEFNF`. A VMS
run-time library that no shim stands for does not stop the activation: each
of its routines is a stub that signals NOTIMPL (section 10.5).

**Loading it.** When paging is off, the *copying loader* (`loadImage`,
`machine/image.go`) reads the whole file. It copies the header into P0, one
page above the high-water mark, in order to read it. It then copies each
section to its place (`loadSection`), writes demand-zero sections as pages
of zeros, and moves the high-water mark of P0 past them. When paging is on,
the *mapping loader* (`imageMap`, `machine/imagemap.go`) decodes the header
in Go and maps each section (section 6.10). In both cases, the image then
receives an *image control block*, an `ICB`, which holds its base, its end,
its sections, and its transfer addresses. An image has up to 3 transfer
addresses. For an image that is linked with traceback, the first is
`SYS$IMGSTA` in P1. The main routine is the last transfer address that is in
P0 (`mainTransferAddress`). The main routine of the main image is defined as
the console symbol `MAIN`. `finishLoad` reads the ident and GSMATCH of the
image, and its debug symbol table (for the debugger and the traceback). If
the image has a fixup section, `finishLoad` also reads its list of shareable
images and loads each one in the same way, starting from the end of the
list.

A shareable image that the link placed at a fixed address is loaded there.
The other shareable images are loaded at the high-water mark of P0
(`imageBase`, `machine/activate.go`). Each shareable image is checked
against the GSMATCH that its caller was linked with (`identMatches`), and a
mismatch is reported as `SHRIDMISMAT`.

**Fixing it up.** When every image is loaded, `imageFixup` resolves the
fixups of each image. The linker left each G^ cell holding an offset into a
shareable image, and the fixup replaces the offset with one of the following
addresses:

- the base of the shareable image plus the offset, if the image is loaded
  (for LIBRTL, this is an entry in the transfer vector of the library
  image)
- the console's stub `SHIM$image_offset`, if govax stands for the image
- a NOTIMPL stub, if the routine belongs to a VMS run-time library and govax
  does not have it

Each `.ADDRESS` cell also holds an offset into a shareable image, and it is
resolved in the same way. Only after the fixups does each section receive
its protection (`setImageProtection`), because the VMS image activator also
changes the protection of a section after its fixups. Last, the file of the
main image becomes the `JPI$_IMAGNAME` of the process.

**The driver.** RUN doesn't call the main routine itself. It calls a small
procedure, the IMAGE$INIT driver (section 10.8). RUN writes the driver at
`7FFEDC00`, the driver page of the P1 of the process
(`corevms.ImageDriverPage`, section 5.5). Every process has its driver at
that address, each in its own P1. For `HELLO.EXE`, a MACRO program that is
linked with traceback, `EXAMINE/INSTRUCTION` showed the following:

```text
7FFEDC00:       0000
7FFEDC02:       MOVL     I^#80028520,(FP)
7FFEDC09:       CLRL     R0
7FFEDC0B:       PUSHL    I^#00000000
7FFEDC11:       PUSHL    I^#010000A8
7FFEDC17:       PUSHL    I^#00000000
7FFEDC1D:       PUSHL    I^#00000000
7FFEDC23:       PUSHL    I^#00000000
7FFEDC29:       PUSHL    I^#7FFEDC48
7FFEDC2F:       CALLS    I^#00000006,@#HELLO
7FFEDC3A:       PUSHL    R0
7FFEDC3C:       CALLS    I^#00000001,@#SYS$EXIT
7FFEDC47:       RET
```

The first word is the entry mask, which saves no registers. The `MOVL` puts
the traceback handler, `EXE$TRACEBACK`, which is a shim stub, in the frame
of the driver. On VMS, `SYS$IMGSTA` puts the handler in the same place for
an image that is linked with traceback (section 10.7). The 6 `PUSHL`
instructions push the arguments of the main routine (section 10.8). The last
value pushed is the address of the transfer address list, which the driver
keeps after its code. The value `010000A8` is the link flags longword of
the image header.

The driver then calls the initialization routines if `/INIT` is in effect,
as it is unless the `/NOINIT` qualifier of RUN turns it off. In a main
image, a transfer address in P0 that comes before the last one (the main
routine) is the address of `LIB$INITIALIZE`. LINK puts it there when the
program lists routines in the program section `LIB$INITIALIZE` (VAX/VMS
Internals and Data Structures, Figure 21-8, and chapter 7 of the VMS
Run-Time Library manual). A shareable image has an *initialization list*,
`IHA$L_INISHR`, in its place. LINK writes the list, with the header flag
`IHD$V_INISHR`, when a shareable image lists routines. The transfer
addresses of a shareable image are never called. (The VMS LIBRTL.EXE has
one, which is left over from a module and which nothing may call.)

The driver calls the initialization routine of each image, the shareable
images first, with the initialization argument list. The first argument,
`start`, is the address of the routine's entry in a copy of the image's
list, which the driver keeps after its code. The driver calls the routine of
a shareable image with `start` alone, and the routine of a main image with
the 6 arguments of the main program, as VMS 7.1 does. `LIB$INITIALIZE` calls
each listed routine, then calls the next entry of the list, which is the
main routine, and returns the status of the main routine. The driver
therefore does not call the main routine of such an image again. If a main
image has no `LIB$INITIALIZE`, the driver calls the main routine itself. In
both cases, the driver then calls `$EXIT` with the status that was returned.
`LIB$INITIALIZE` is a module that only govax has,
`internal/bootdata/files/libinit.mar`, which LINK uses when there is no
STARLET.OLB.

For a process that is created to hibernate (`PRC$M_HIBER`), the driver calls
`$HIBER` before the image. After the first call of the image, it adds the
recall loop (`recallLoop`): a failure status branches to the `$EXIT`, and
any other status leads to `$HIBER`, `CLRL R0`, another call of the main
routine, and a branch back (section 7.10).

A shareable image has no main routine, regardless of its transfer addresses,
and it is not run. RUN reports the DCL error `NOTFR` and discards what the
activation created. `RUN/NOEXECUTE` stops before the call.

**The start.** In process 1, `Machine.Call` starts the driver as a command
interpreter starts an image (`Machine.EnterRoutine`, which calls
`cpu.Engine.StartImage`, section 10.8). The processor has been in supervisor
mode since `EXE$INITIALIZE`. It changes to user mode on the user stack, and
the stack pointer of the console stays in SSP. At the first instruction of
`HELLO`, under the debugger, the stack held the two frames:

```text
7FDFFFB8:       00000000    HELLO's frame: no handler
7FDFFFBC:       20000000    the entry mask and PSW; bit 29 says CALLS
7FDFFFC0:       7FDFFFFC    saved AP
7FDFFFC4:       7FDFFFE8    saved FP: the driver's frame
7FDFFFC8:       7FFEDC3A    saved PC: in the driver
7FDFFFCC:       00000006    HELLO's argument count
7FDFFFD0:       7FFEDC48    the transfer address list
7FDFFFD4:       00000000    the CLI's callback routine
7FDFFFD8:       00000000    the image header
7FDFFFDC:       00000000    the image file's information
7FDFFFE0:       010000A8    the link flags
7FDFFFE4:       00000000    the CLI flags
7FDFFFE8:       80028520    the driver's frame: EXE$TRACEBACK
7FDFFFEC:       00000000
7FDFFFF0:       00000000    saved AP
7FDFFFF4:       00000000    saved FP: the chain of frames ends here
7FDFFFF8:       7FFEDC3A    saved PC: the driver's call of SYS$EXIT
7FDFFFFC:       00000000    the driver's argument count
```

The user stack starts at `UserStackTop`, `7FE00000`, so the argument count
of the driver is the first longword on the stack. The saved PC of the frame
of the driver is the address of the `PUSHL R0` in the driver itself. A
program that returns from that frame therefore exits with the value in R0.
The run loop then runs until the image exits, and the exit status of the
image becomes `$STATUS`. When the image ends, the console receives its mode
and its stack pointer back (section 10.8).

A RUN command that is typed while the CPU is in kernel mode calls the driver
instead (`Engine.CallEntry`, `cpu/call.go`). The frame is on the kernel
stack, and its saved PC and saved FP are `FFFFDEAF`, the sentinel of the
console. The last RET of the driver, or the unwinding that `$EXIT` does
(section 10.8), then ends the run and returns nowhere.

**Other processes.** A process that `$CREPRC` creates activates its image in
the same way when it first runs (`ActivateCreatedImage`). The image goes
into the P0 of that process. The driver is in the driver page of the P1 of
that process, at the same address as the driver of process 1 and in a
different page. The image starts in the same way, as a change to user mode
on a frame whose saved FP is 0 (section 10.8). For a process that is created
to hibernate, the driver calls `$HIBER` before the main routine (section
7.10).

**An image activated later.** A running program can activate a shareable
image itself. `LIB$FIND_IMAGE_SYMBOL` accepts a file name and a symbol, and
returns the value of the symbol in that image. It activates the image first
if the program has not activated it. The routine is a shim
(`librtl/fis.go`). The console does the activation, which the routine
reaches through a hook that the machine installs, `System.FindImageSymbol`
(`machine/imagesymbol.go`). The activation is the RUN activation for one
more image:

1. `loadImage` loads the image at the high-water mark of P0, past the memory
   that the heap of the program has used, together with the images that it
   needs and that are not active.
2. `imageFixup` and `setImageProtection` process the new images.
3. The new images join the image list of the process, where SHOW IMAGES and
   the debugger see them.

The file is found by the shareable image rules above, with the `image-name`
argument of the routine as the default file specification in place of
`SYS$SHARE:.EXE`. Each name is activated once. The process keeps a table of
the names that it was given, in uppercase, so a second call with the same
name only looks the symbol up. A logical name for a file that is already
active activates a second copy, as VMS 7.1 does.

The value of the symbol comes from the global symbol table of the image,
which is read with the reader that LINK uses (`link.ReadShareableImage`).
The value of a relocatable symbol is the base of the image plus its offset,
and the value of a constant is the constant. For a routine of LIBRTL, the
result is therefore the entry of the routine in the LIBRTL transfer vector,
the same as on VMS. For an image that govax stands for, the value is the
address to which a `G^` reference to the routine resolves, which is its
stub. Before the routine returns, it calls the initialization routine of
each new image through a callback (section 10.6), as the RUN driver calls
the initialization routine of a shareable image.

### 11.11 Differences from VMS

- **No boot path.** There is no boot ROM program, VMB, SYSBOOT, SYSINIT, or
  STARTUP process. A Go program builds the machine, and process 1 runs
  `STARTUP.COM` as its login procedure, with console commands that a VMS
  startup procedure does not have (`INIT/VAX`, `INITIALIZE/MEMORY`, `ASM`).
- **A microkernel, not an executive.** The work of the VMS executive is done
  in Go. The microkernel is the SCB, a few handlers, and a few routines, and
  it is assembled from source at every start.
- **The processor's initial state.** `INIT/VAX` leaves the PSL zero: kernel
  mode, IPL 0, not on the interrupt stack. The processor initialization of
  the VAX architecture sets the PSL to `041F0000`: kernel mode on the
  interrupt stack at IPL 31. The initialization of the microkernel does not
  depend on the difference, but a console `GO` or `CALL` of code before that
  initialization does.
- **The microkernel's pages are all URKW.** Kernel mode can write the code
  of the microkernel, whereas the code of the VMS executive is read-only.
- **SYSGEN parameters come from the configuration** (`vax.sysgen.*`), and
  they are read when a `System` is created. There is no SYSGEN utility and
  no parameter file.
- **The authorization file is JSON on the host**, not an indexed file on the
  system volume, and LOGINOUT is Go (section 7.15).
- **One system root.** `SYS$SYSROOT`, `SYS$COMMON`, and `SYS$SPECIFIC` are
  the same root, `[SYSTEM.]`.
- **Installed images aren't shared.** INSTALL keeps a known file list, and
  the privileges in it take effect. However, a shareable image is mapped
  privately into each process that uses it, and it is never shared as global
  sections.
- **The run-time libraries are images that govax builds.** Their transfer
  vectors are the same as on VMS, but most of the routines behind the
  vectors are Go, reached by XFC (section 10.5), so the images run only on
  govax. A logical name can name another image, including a VMS image.
- **The system volume's refresh**, which keeps the user's changes while it
  brings the govax files up to date, exists only in govax.
- **The copying loader** (paging off) writes the header of an image into P0
  while it reads the header. VMS reads the header into a buffer of its own.
- **Initialization routines.** `LIB$INITIALIZE` is a module that only govax
  has. Its layout differs from the layout of the VMS module, so the init
  coroutine that its routines receive is at a different offset. The routines
  of a main image receive no CLI coroutine, image header, or image file
  information: each of these arguments is 0.
- **A library that govax stands for has no transfer vector in memory**
  unless the link placed the image. This applies to FORRTL, VAXCRTL, and the
  other libraries that govax has no image of. `LIB$FIND_IMAGE_SYMBOL`
  returns the stub of such a routine, so the distance between two routines
  of the library is not the same as on VMS.

## 12. A map of the source

Section 2 listed the packages one layer at a time. This section approaches
the source from the other direction. For each subject of sections 4 to 11,
it lists the files to open first, in the order in which they are best read.
It then lists the tests that compare each subject with the VAX or with VMS,
and a few ways to watch the machine work. Paths are under `internal/` unless
they begin with another top-level directory, such as `cmd/`, and `ods2/...`
is the separate `github.com/tucats/ods2` module.

Every package has a `doc.go` file that describes the purpose of the package
and how its files divide the work. Start there in a package that this map
does not cover.

### 12.1 By subject

**The instruction set** (section 4).

| File | What to read it for |
| --- | --- |
| `cpu/gen/operands.go`, `cpu/instructions_table.go` | the table: the name, operands, access kinds, and data types of each opcode (generated; don't edit the table by hand) |
| `cpu/engine.go` | `Engine`, `NewEngine`, and `Step`: what happens between two instructions and in one |
| `cpu/decode.go`, `cpu/operand.go`, `cpu/operandaccess.go` | operand specifiers, and the `Operand` that an instruction reads and writes through |
| `cpu/dispatch.go` | `Handler`, and how each file registers the handlers of its instructions |
| `cpu/condcodes.go` | N, Z, V, and C |
| `cpu/mov.go`, `cpu/integermath.go`, `cpu/branch.go`, `cpu/call.go`, ... | the instructions, one family in each file; `call.go` is CALLS, CALLG, RET, and REI |
| `cpu/fpu.go`, `vaxfloat/` | the floating instructions and the formats beneath them |
| `cpu/decimal.go`, `cpu/decimalmath.go`, `cpu/editpc.go` | packed decimal |
| `registers/operandlog.go` | the operand log, which restores registers when an instruction faults |
| `cpu/exception.go`, `cpu/handlefault.go` | faults, traps, and aborts, and the SCB sequence that takes them |
| `cpu/inttrap.go`, `cpu/trace.go` | the arithmetic traps and the trace trap |
| `cpu/interrupt.go`, `cpu/clock.go`, `cpu/systime.go` | interrupts, the interval clock, and the time of day |
| `cpu/changemode.go`, `cpu/procreg.go` | CHMK to CHMU, and MTPR and MFPR |
| `cpu/context.go` | the hardware PCB, LDPCTX, and SVPCTX |

**Memory** (section 5).

| File | What to read it for |
| --- | --- |
| `vm/memory.go` | `Memory`: RAM, the ROM and NVRAM, physical loads and stores |
| `vm/pte.go` | the page table entry and its forms, valid and not |
| `vm/translate.go` | the translation of a virtual address to a physical one, step by step, and the faults on the way |
| `vm/tb.go`, `vm/fetch.go` | the translation buffer and the instruction-fetch window |
| `vm/space.go` | the address space of another process, reached without a context switch |
| `vm/pager.go`, `vm/frames.go` | the pager hook and the frame allocator: the two interfaces to VMS |
| `machine/vminit.go` | the INITIALIZE/MEMORY layout of S0, P0, and P1 |
| `corevms/addrspace.go`, `corevms/stacks.go`, `corevms/p1vector.go` | the address space of a process, with the P1 vector that all processes share (`ShareP1`); its mode stacks; the lookup of a system service by its vector address |
| `corevms/filesec.go` | file sections, and `PageIn`, the pager that every fault reaches |

**VMS paging** (section 6).

| File | What to read it for |
| --- | --- |
| `paging/doc.go`, `paging/database.go`, `paging/list.go` | the PFN database and its free and modified lists |
| `paging/workingset.go` | the working set list of one process and its replacement |
| `corevms/frames.go`, `corevms/workingset.go` | frames claimed with their owners; a fault, an eviction, a soft fault |
| `corevms/mpw.go`, `corevms/reclaim.go` | the modified page writer and the reclaimer |
| `paging/pagefile.go`, `corevms/pagefile.go`, `rms/pagefile.go` | the block map of the page file, its use, and the file itself |
| `corevms/pgflquota.go` | PGFLQUOTA |
| `corevms/globalpages.go`, `corevms/gblsec.go` | global sections and their pages |
| `corevms/cluster.go` | read clustering |
| `machine/imagemap.go`, `corevms/imagesec.go`, `corevms/pagesource.go` | an image activated by mapping |
| `corevms/regions.go`, `corevms/tablearea.go`, `corevms/userstack.go` | created address space, the table area, and the user stack |
| `machine/sysgen.go`, `corevms/sysgen.go` | the `vax.sysgen.*` settings |

**Processes** (section 7).

| File | What to read it for |
| --- | --- |
| `corevms/system.go`, `corevms/environment.go`, `corevms/process.go`, `corevms/job.go` | what is shared, what belongs to one process, and the job |
| `corevms/proctable.go` | the process table and PIDs |
| `sched/` | the VMS scheduling rules in plain Go |
| `cpu/schedule.go`, `corevms/schedule.go` | the hook in the engine and `switchTo`, where the CPU changes process |
| `corevms/waits.go`, `corevms/idle.go` | waiting, event reporting, and what happens when nothing can run |
| `cpu/ast.go`, `corevms/ast.go` | ASTs: the half in the engine and the half in VMS |
| `corevms/eventflags.go`, `corevms/hibernate.go`, `corevms/suspend.go`, `corevms/timers.go` | event flags, hibernation, suspension, and timers |
| `corevms/mailbox.go`, `lck/`, `corevms/enq.go` | mailboxes and the lock manager |
| `corevms/creprc.go`, `corevms/startup.go`, `corevms/delete.go`, `corevms/termmsg.go` | a process created, started, and deleted |
| `corevms/spawn.go`, `corevms/cliprocess.go` | subprocesses, and processes that run DCL |
| `uaf/`, `corevms/authorization.go`, `corevms/login.go`, `dclshell/dcllogin.go`, `dclshell/dclloginproc.go`, `dclshell/loginpassword.go` | accounts, the authorization file, and a login, with its home, the expiry of its password, and login procedures |
| `authorize/`, `dclshell/authorize.go` | AUTHORIZE |
| `jobqueue/`, `corevms/queues.go`, `corevms/queueops.go`, `corevms/jobops.go`, `security/queue.go` | the queue database, the queue manager, and queue protection |
| `corevms/batch.go`, `corevms/sndjbc.go`, `corevms/getqui.go`, `dclshell/dclbatch.go`, `dclshell/dclsync.go` | batch jobs started and ended, `$SNDJBC`, `$GETQUI`, DCL in a batch job, SYNCHRONIZE |
| `corevms/terminal.go`, `corevms/lend.go` | the shared terminal, and lending the CPU while DCL waits |
| `cpu/attention.go`, `corevms/ctrlast.go` | Ctrl/C and Ctrl/Y |
| `corevms/printjobs.go`, `symbiont/`, `hostprint/` | print queues: a print job, its pages, and the printer on the host |
| `corevms/interactive.go`, `corevms/hangup.go`, `dclshell/dclsession.go` | interactive logins: a session at a terminal line, DCL in it, and a line that hangs up |
| `cmd/govax/multiuser.go`, `dclshell/runsystem.go`, `corevms/shutdown.go` | a multiuser system: its start, the system loop, and the shutdown |
| `corevms/consoleline.go`, `consoledialog/`, `logindialog/` | logins at the console of a multiuser system, and the login dialog |
| `sshline/`, `cmd/govax/listener.go`, `breakin/`, `corevms/intrusion.go` | logins over SSH, break-in detection, and the intrusion database |
| `webline/`, `websocket/`, `cmd/govax/weblistener.go`, `webline/static/vt100/` | logins from a browser: the web listener, WebSockets, and the VT100 of the page |
| `corevms/broadcast.go`, `corevms/opcom.go`, `corevms/reply.go`, `corevms/operator.go` | broadcasts, OPCOM, REPLY, and the operator services |
| `debugger/target.go`, `machine/processdebug.go` | the debugger in a process |

**I/O** (section 8).

| File | What to read it for |
| --- | --- |
| `io/device.go`, `corevms/devices.go` | the device table, and channels |
| `corevms/qio.go` | `$QIO`: the request, its driver, and its completion |
| `corevms/ttdriver.go`, `corevms/mbxdriver.go`, `corevms/nulldriver.go`, `corevms/diskdriver.go` | the drivers |
| `corevms/driven.go`, `corevms/outq.go`, `corevms/termchars.go`, `ttline/` | driven terminals: the active read, the output queue, the characteristics obeyed, and the line editor |
| `corevms/iocount.go` | the I/O counts |
| `cpu/xfc.go`, `machine/services.go` | the XFC selectors that belong to the console |
| `lnm/ppf.go`, `rms/ppf.go`, `rms/ppfaccess.go`, `corevms/ppfstart.go` | process-permanent files |
| `corevms/devprofile.go`, `corevms/devaccess.go`, `corevms/qioaccess.go`, `corevms/objectsfile.go` | device security: profiles and templates, the access check, what a `$QIO` asks, and `VMS$OBJECTS.DAT` |
| `corevms/audit.go`, `corevms/devalarm.go` | the SET AUDIT settings and device alarms |
| `corevms/ttitemlist.go`, `ttline/verify.go`, `corevms/keyread.go` | item-list reads, read-verify fields, and key reads |
| `edt/`, `dclcmd/edt.go` | EDT, a Go program at a driven terminal |
| `cmd/govax/hostkeyline.go`, `cmd/govax/drivenconsole.go`, `cmd/govax/attention.go` | the host side: the host terminal as a driven line, and input that is not a terminal |
| `tapeimage/`, `rms/tapeattach.go`, `rms/tapeunit.go`, `corevms/tapedriver.go` | tapes: the image file, a reel in a drive, the state of the drive, and the magtape driver |
| `ansilabel/`, `rms/tapevolume.go`, `rms/tapeacp.go`, `corevms/tapeacp.go` | labeled tapes: the labels, a mounted volume, and the tape ACP |
| `rms/tapestream.go`, `rms/rmstape.go`, `corevms/tapevolume.go` | the records of a tape file, RMS on tape, and volume sets |
| `vault/`, `corevms/vault.go`, `corevms/vaultneed.go`, `dclcmd/vault.go` | the vault and its automated operator |

**RMS and ODS-2** (section 9).

| File | What to read it for |
| --- | --- |
| `ods2/volume/volume.go`, `ods2/ondisk/` | a mounted volume, and the structures on the disk |
| `ods2/volume/access.go`, `ods2/volume/file.go` | an open file and its sharing counts |
| `rms/mount.go`, `rms/session.go`, `rms/context.go` | the mount table, a session, and what a service receives |
| `corevms/rms.go` | the connection of the services from the vector to `rms` |
| `rms/fab.go`, `rms/rab.go`, `rms/nam.go`, `rms/xab.go` | the control blocks in VAX memory |
| `rms/name.go`, `rms/parse.go`, `rms/search.go`, `lnm/filespec.go` | names, logical names, `$PARSE`, and `$SEARCH` |
| `rms/open.go`, `rms/create.go`, `rms/close.go`, `rms/ifi.go` | opening and closing, and the open-file table |
| `rms/stream.go`, `rms/get.go`, `rms/put.go`, `rms/recordops.go` | records |
| `rms/relative.go`, `rms/indexed.go`, `rms/indexedrecords.go`, `isam/` | relative and indexed files |
| `rms/sharing.go`, `rms/recordlock.go` | sharing a file, and record locks |
| `rms/blockio.go`, `rms/ufo.go`, `rms/acp.go` | block I/O, user file open, and the file operations of the ACP |
| `rms/location.go`, `rms/hostfile.go` | where a name leads, host or volume |
| `security/check.go`, `security/acl.go`, `security/acetext.go`, `security/acledit.go` | the protection rule, ACEs, their text, and editing an ACL |
| `rms/access.go`, `rms/utilaccess.go`, `rms/secobject.go` | which access each operation needs, and a file as the security services see it |
| `corevms/chkpro.go`, `corevms/getsecurity.go`, `securertl/` | the security services |
| `rms/attach.go`, `containerkind/`, `containerlist/`, `dclcmd/containers.go` | containers in drives, and who may attach one |
| `corevms/volumeservices.go`, `mountrtl/`, `console/volumeservices.go`, `mountcmd/` | `$MOUNT` and `$DISMOU`, the mount engine behind them, and the MOUNT and DISMOUNT images |
| `hfs/`, `hfsrtl/`, `hostpath/` | host files: the host file layer, HFSRTL, and host paths |
| `rms/quota.go`, `rms/quotaentry.go`, `corevms/diskquota.go`, `sysman/` | disk quotas |
| `anldisk/`, `vmsdef/anldisk.go` | checking and repairing a volume, and the ANALDISK messages |

**Calls between VAX code and Go** (section 10).

| File | What to read it for |
| --- | --- |
| `cpu/xfc.go`, `cpu/services.go` | XFC, its selectors, and the interface it calls |
| `vmsdef/p1vector.go` | the system service vector |
| `machine/services.go`, `corevms/enginehooks.go` | the halves of the engine's hooks that belong to the machine and to the process |
| `corevms/service.go`, `corevms/environment.go` | `ServiceTable`, and `Environment.SystemService` with the steps of the dispatch |
| `corevms/vmstime.go` | `$GETTIM`, a short service to read whole |
| `corevms/changemode.go` | `$DCLCMH` and failure exceptions |
| `message/`, `message/section/`, `dclcmd/message.go` | the Message utility, and the message section as bytes |
| `corevms/imagemessages.go`, `corevms/processmessages.go`, `machine/imagemessages.go`, `vmsimage/messagefile.go`, `dclcmd/setmessage.go` | where the text of a message is found: the sections of the images, pointers, and the process message file |
| `vmsdef/imagemessages.go` | the messages of the run-time libraries, read from their images |
| `corevms/callback.go` | calling VAX code from Go |
| `corevms/shim.go`, `corevms/shimlink.go`, `machine/shim.go` | the shims and the console's stubs |
| `rtlimage/src/rtlshim.mar`, `rtlimage/src/lib_vector.mar`, `rtlimage/src/lib_shims.mar` | the macros of the library images, and the LIBRTL transfer vector and stubs |
| `corevms/rtlkey.go`, `machine/rtlkeys.go` | the keys of a library image and the routines bound to them |
| `librtl/routines.go`, `mthrtl/routines.go`, `lbrrtl/`, `securertl/`, `mountrtl/`, `hfsrtl/` | the tables of the run-time libraries |
| `ftnrtl/mar/`, `plirtl/mar/` | FTNRTL and PLIGRTL, libraries in VAX code |
| `corevms/condition.go`, `corevms/signal.go`, `corevms/unwind.go` | conditions: the search, signals, unwinds |
| `corevms/traceback.go`, `corevms/excmsg.go`, `corevms/msgout.go` | traceback, the dump of the catch-all handler, and where messages go |
| `corevms/exit.go` | `$EXIT`, exit handlers, and rundown |

**Starting the system** (section 11).

| File | What to read it for |
| --- | --- |
| `cmd/govax/main.go`, `cmd/govax/grammar.go` | the program, its options, and its subcommands |
| `console/console.go`, `console/startup.go` | the console created, and STARTUP.COM run |
| `sysvol/`, `dclcmd/sysvolume.go`, `dclcmd/sysnames.go`, `dclcmd/sysstamp.go` | the system volume: what it holds, how it is mounted and refreshed, its logical names, and the refresh stamp |
| `bootdata/files/startup.com` | STARTUP.COM |
| `machine/machine.go`, `machine/init_vax.go`, `machine/vminit.go` | `NewMachine` and `newRTL`, `INIT/VAX`, and `INITIALIZE/MEMORY` |
| `bootdata/files/kernel.asm`, `machine/asm.go` | the microkernel, and ASM into live memory |
| `machine/run.go`, `machine/activate.go`, `machine/shareable.go`, `machine/image.go` | RUN, the image activator, and the copying loader |
| `cmd/govax/root.go`, `cmd/govax/rootmove.go`, `cmd/govax/rootdelete.go`, `cmd/govax/rootcopy.go` | the root of a profile |
| `cmd/govax/audit.go` | `configKeys`, every configuration key, and the audit of a profile |
| `respath/`, `cmd/govax/grammarfiles.go`, `bootdata/files/console.dcl`, `bootdata/files/debug.dcl` | the resolver and the grammars |
| `machine/imagesymbol.go`, `builtinimage/` | an image activated later, and the images built into govax |

### 12.2 The tests of fidelity to the VAX and to VMS

The unit tests of each package are beside its files. The tests that compare
govax with a real VAX running VMS are mostly in the tests of the `console`
package, because they need the whole machine. The oracles that need a driven
terminal, several users, or a terminal script are in `multitest`
(`TestExit175Oracle`, `TestRUN174Oracle`, and `TestMNT191Oracle`, for
example). Each test reads a program and the output of VMS from a directory
under `testdata/`. The `README.md` in that directory describes how the
program was run on VMS.

| Subject | Test | `testdata/` |
| --- | --- | --- |
| every opcode has a handler | `TestEveryInstructionImplemented` (`cpu`) | |
| the results of the instructions | `TestInsn35Oracle` | `insn35` |
| the LIBRTL instruction routines | `TestLib53Oracle` | `lib53` |
| processes, mailboxes, and the scheduler | `TestMilestone` and its variants | `mp` |
| working sets, the page file, sections, activation, address space | `TestPG63Oracle` to `TestPG67Oracle` | `pg63` to `pg67` |
| RMS names and `$SEARCH` | `TestRMS3Oracle` | `mar/rms3` |
| relative files | `TestFor81RMSOracle` | `for81` |
| indexed files | `TestIdx88Oracle` | `idx88` |
| concealed and rooted names | `TestLnm91ServicesOracle` | `lnm91` |
| process-permanent files | `TestPPF71Oracle` | `ppf71` |
| conditions and traceback | `TestTB70Oracle` | `tb70` |
| the trace trap | `TestTrace73Oracle` | `trace73` |
| the system names | `TestSystemNames` | |
| the argument list of a service out of reach | `TestServiceArgumentListOutOfReach` | |
| ill-formed RMS calls | `TestRMSIllFormedCalls` (`corevms`) | |
| RUN (Process) and detached processes | `TestRUN174Oracle` (`multitest`) | `run174` |
| the run-time library images, and image exit | `TestRTL175Oracle`, `TestExit175Oracle` (`multitest`) | `rtl175`, `exit175` |
| the login dialog | `TestWeb180Oracle` (`webline`), `TestOPA185Oracle` (`multitest`) | `web180`, `opa185` |
| timed reads and the `$GET` of a terminal | `TestRead189Oracle`, `TestGet190Oracle` (`multitest`) | `read189`, `get190` |
| containers, MOUNT, `$MOUNT`, and `$DISMOU` | `TestMNT191Oracle`, `TestMNT193Oracle` (`multitest`) | `mnt191`, `mnt193` |
| device security | `TestDEV192Oracle` (`multitest`) | `dev192` |
| SET VOLUME and volume protection | `TestVOL194Oracle` (`multitest`) | `vol194` |
| tapes: the image format, the driver, labels, and RMS | `TestTP197Oracle`, `TestDRV198Oracle`, `TestANS199Oracle`, `TestRMS200Oracle` (`multitest`) | `tp197`, `drv198`, `ans199`, `rms200` |
| EDT at a driven terminal | `TestEDT166Oracle` to `TestEDT171Oracle` (`multitest`) | `edt166` to `edt171` |

When a test has found a difference from VMS that govax keeps on purpose, the
test lists the difference beside the comparison, with the reason. These are
the same differences that the last part of each section of this document
describes.

### 12.3 Watching govax run

Reading the source is faster with a running machine beside it. The following
are a few ways to watch one:

- **`SET DEBUG SERVICES`** at the console traces each system service that a
  program calls, with its arguments and status (it does not trace the
  shims). **`SET DEBUG EXCEPTIONS`** traces each exception and signal, and
  the handlers that the condition search calls (section 10.3).
- **`SET DEBUG RMS`** traces the RMS services on a file.
- **`RUN/DEBUG`** stops a program at its first instruction under the
  debugger, where `EXAMINE/INSTRUCTION`, `STEP`, `SHOW CALLS`, and
  `SHOW REGISTERS` show the VAX side of everything that this document
  describes.
- **`SHOW MEMORY`**, **`SHOW SYSTEM`**, and **`SHOW PROCESS`** report the
  frames, the page file, and the processes (sections 6 and 7).
- **`govax --stats`** prints the instruction, interrupt, and memory counts
  when govax ends and, when paging is on, the paging statistics.
  **`govax --cpu-profile FILE`** writes a Go CPU profile of a run, and
  `PERFORMANCE.md` describes how to use it.
- **A test** is often the shortest way into a mechanism. Each `doc.go` and
  most files name the tests that exercise them, and `go test -run` with `-v`
  runs one test alone.

### 12.4 Probes: questions for a real VMS

When neither a manual nor an earlier run settles how VMS behaves, a *probe*
asks VMS. A probe consists of cases that are run on a real VMS (OpenVMS V7.1
on the simh VAX), the output of VMS, which is kept in the repository, and an
oracle test (section 12.2) that runs the same cases on govax and compares
the results. A probe is a directory under `testdata/`, named for its subject
(`testdata/exit175`, `testdata/run174`). The directory holds the following:

- `NAME.probe`, which specifies what the probe sends to VMS, which scripts
  it runs there, and what it brings back
- its scripts, which are govax terminal scripts (`termscript`, described in
  `SCRIPTING.md`), with the capture of each script on VMS under `vax/`, and
  the files that were brought back beside the captures
- the programs that it runs, in MACRO-32 (the VAX has MACRO and LINK but no
  compilers), and a DCL procedure that builds them there
- a `README.md`, which describes what the probe asks, how it was run, what
  the run changes on the VAX, what VMS answered, and which test replays it

`govax probe DIR` runs a probe through a *connection*. A connection is a
file in the same language, which specifies how to reach a VMS system and how
to leave it. A connection does one of the following:

- It starts simh, boots VMS, and shuts it down (`simh.connection`, which a
  developer copies and changes for their own machine).
- It connects to a VAX by telnet (`telnet.connection`).
- It hands the keyboard to the person who runs the probe (`manual`).

The connection also specifies how files travel. In a container exchange,
govax builds an ODS-2 volume that holds the files to send, in a directory
named for the probe, through `internal/rms` and `internal/exchange`. The
connection attaches the volume (the simh configuration file receives its
host path). The probe mounts the volume and sets its directory as the
default. When simh has stopped, govax copies the fetched files off the
volume and deletes it. In a typed exchange, the files are typed into CREATE
and brought back by TYPE, over any terminal.

The run is one flat list of statements: the CONNECT of the connection, the
probe's own steps (the mount, the directory, the scripts, and the steps that
undo them), and DISCONNECT. `govax probe --check --expand` prints the list
before anything runs. govax asks for passwords once, at the start, and holds
them encrypted, in memory only (`internal/credential`).

The script of a probe runs at govax in the same way as at VMS, because
`SYNC` means "this step is over" at both. At govax, the step is over when
DCL reads the terminal. At VMS, it is over when the DCL prompt arrives. An
oracle can therefore run the same probe at govax, through the built-in
`govax` connection (`RunProbe` in multitest), and compare the two captures
case by case. `termscript.ReadRecord` returns either capture as its cases,
and in each case the output that followed each typed command.
`TestExit175Oracle`, the oracle of `testdata/exit175`, is the model. It runs
the probe at govax twice: once as it stands, and once with the image that
VMS built of the program sent in place of the one that govax builds. It
compares the output of each case with the output of VMS.

A wait that VMS does not satisfy is a finding, and it does not end the
probe. With `SET FAILURE CONTINUE`, the case is marked as failed and the
script continues. A `RECOVER` block returns VMS to a known state. If the
script has no `RECOVER` block, the keyboard goes to the person who runs the
probe, who corrects the state and presses Ctrl/\ to continue. In every case,
the probe's own steps dismount the volume and the connection shuts VMS down,
so simh is never stopped with a disk mounted.

Older probes were typed by a Python driver, `testdata/tt143/ttprobe.py`,
which is retired. Their records are `.raw` logs with `#### CASE` and
`#### SEND` marker lines. The records stay where they are, and `ReadRecord`
reads them in the same way as a capture, so their oracles work unchanged.
The README of each older probe records how it was run. `tools/ttconvert`
converts a script of that kind into the script language.
