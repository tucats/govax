# Inside govax's VAX and VMS

## About this document

govax is a VAX computer and enough of the VAX/VMS operating system to run
real VMS programs, written in Go. This document explains how it works
underneath: how a VAX instruction is decoded and executed, how a virtual
address becomes a physical one, how VMS's paging, processes, I/O, and
files are made, and how a program running on the emulated VAX reaches
VMS's services, which govax writes in Go rather than in VAX code.

It's meant to be read in order, by someone who may know little of the VAX
or of VMS. Section 1 is a primer on both, enough for the rest. Section 2
lays out govax's packages, and section 3 the handful of structures at the
center of the machine. The sections after that take one subject each,
from the bottom up.

What it leaves out is the user's side of the system: DCL's commands,
command procedures, the FORTRAN compiler, MACRO, LINK, LIBRARY, BACKUP,
and the other utilities. Those are the user's manual's (`docs/USERS-GUIDE.md`),
and the compiler has its own tour (`docs/FORTRAN-INTERNALS.md`). This
document is about what a user-mode program stands on: the VAX it runs on
and the VMS it calls.

govax was built in phases, and each phase has a document in
`docs/planning/` (`PHASE-nn - topic.md`) recording what it set out to do, what it found,
what was decided, and a dated log of the work; `docs/planning/PLAN.md` indexes
them and summarizes the larger programs. Those are the history: where
this document says how something *is*, they say how it came to be and
what else was considered. Nothing here depends on them.

A few conventions. Numbers written `^X1F` or `0x1F` are hexadecimal, as
VMS and Go write them. A *longword* is 32 bits, a *word* 16, a *quadword*
64, and an *octaword* 128, the VAX's names. Source files are named by
their path under `internal/`, so `cpu/engine.go` is
`internal/cpu/engine.go`. Code excerpts are cut down from the source;
the file they come from has the whole of it, with comments that often go
further than this document does.

## Contents

- [1. A VAX and VMS in brief](#1-a-vax-and-vms-in-brief)
   - [1.1 The VAX](#11-the-vax)
   - [1.2 VMS](#12-vms)
- [2. The shape of govax](#2-the-shape-of-govax)
   - [2.1 The VAX](#21-the-vax)
   - [2.2 VMS's executive and file system](#22-vmss-executive-and-file-system)
   - [2.3 The run-time libraries](#23-the-run-time-libraries)
   - [2.4 The machine and the console](#24-the-machine-and-the-console)
   - [2.5 The seams](#25-the-seams)
- [3. The central structures](#3-the-central-structures)
   - [3.1 `registers.CPU`: the state](#31-registerscpu-the-state)
   - [3.2 `vm.Memory`: physical memory and translation](#32-vmmemory-physical-memory-and-translation)
   - [3.3 `cpu.Engine`: the processor in motion](#33-cpuengine-the-processor-in-motion)
   - [3.4 `machine.Machine`: the machine as its operator sees it](#34-machinemachine-the-machine-as-its-operator-sees-it)
   - [3.5 `corevms.System` and `corevms.Environment`: VMS](#35-corevmssystem-and-corevmsenvironment-vms)
   - [3.6 RMS's session and the mount table](#36-rmss-session-and-the-mount-table)
   - [3.7 One instruction's trip](#37-one-instructions-trip)
- [4. The instruction set](#4-the-instruction-set)
   - [4.1 The table](#41-the-table)
   - [4.2 Decoding: operand specifiers](#42-decoding-operand-specifiers)
   - [4.3 Executing](#43-executing)
   - [4.4 Between instructions](#44-between-instructions)
   - [4.5 When an instruction can't finish](#45-when-an-instruction-cant-finish)
   - [4.6 Changing mode](#46-changing-mode)
   - [4.7 Fidelity: how govax knows](#47-fidelity-how-govax-knows)
- [5. Memory: layout, translation, and faults](#5-memory-layout-translation-and-faults)
   - [5.1 Physical memory](#51-physical-memory)
   - [5.2 Page table entries](#52-page-table-entries)
   - [5.3 Translating an address](#53-translating-an-address)
   - [5.4 Making it fast: the TB, the STC, and the fetch window](#54-making-it-fast-the-tb-the-stc-and-the-fetch-window)
   - [5.5 The layout INITIALIZE/MEMORY builds](#55-the-layout-initializememory-builds)
   - [5.6 Process space: P0 and P1](#56-process-space-p0-and-p1)
   - [5.7 When a page isn't valid: the pager hook](#57-when-a-page-isnt-valid-the-pager-hook)
   - [5.8 What's VMS's and what isn't](#58-whats-vmss-and-what-isnt)
- [6. VMS paging](#6-vms-paging)
   - [6.1 The switch](#61-the-switch)
   - [6.2 The PFN database](#62-the-pfn-database)
   - [6.3 Working sets](#63-working-sets)
   - [6.4 A fault and an eviction](#64-a-fault-and-an-eviction)
   - [6.5 The modified page writer and the page file](#65-the-modified-page-writer-and-the-page-file)
   - [6.6 The reclaimer](#66-the-reclaimer)
   - [6.7 The paging file quota](#67-the-paging-file-quota)
   - [6.8 Global sections under the pager](#68-global-sections-under-the-pager)
   - [6.9 Reading more than one page](#69-reading-more-than-one-page)
   - [6.10 Images mapped, not copied](#610-images-mapped-not-copied)
   - [6.11 Address space that exists only where it's made](#611-address-space-that-exists-only-where-its-made)
   - [6.12 What govax's paging leaves out](#612-what-govaxs-paging-leaves-out)
- [7. Processes](#7-processes)
   - [7.1 Process 1 and the others](#71-process-1-and-the-others)
   - [7.2 The process table and PIDs](#72-the-process-table-and-pids)
   - [7.3 What a process owns](#73-what-a-process-owns)
   - [7.4 Switching the CPU](#74-switching-the-cpu)
   - [7.5 The scheduler](#75-the-scheduler)
   - [7.6 Waiting](#76-waiting)
   - [7.7 ASTs](#77-asts)
   - [7.8 Event flags, hibernation, timers, and suspension](#78-event-flags-hibernation-timers-and-suspension)
   - [7.9 How processes talk](#79-how-processes-talk)
   - [7.10 Making and ending a process](#710-making-and-ending-a-process)
   - [7.11 Processes that run DCL](#711-processes-that-run-dcl)
   - [7.12 The terminal, and lending the CPU](#712-the-terminal-and-lending-the-cpu)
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
   - [7.23 What's VMS's and what isn't](#723-whats-vmss-and-what-isnt)
- [8. I/O](#8-io)
   - [8.1 Devices](#81-devices)
   - [8.2 Channels](#82-channels)
   - [8.3 `$QIO`](#83-qio)
   - [8.4 Completion](#84-completion)
   - [8.5 The drivers](#85-the-drivers)
   - [8.6 The console's own way in](#86-the-consoles-own-way-in)
   - [8.7 SYS$INPUT, SYS$OUTPUT, and the process-permanent files](#87-sysinput-sysoutput-and-the-process-permanent-files)
   - [8.8 The host side](#88-the-host-side)
   - [8.9 Tapes](#89-tapes)
   - [8.10 What's VMS's and what isn't](#810-whats-vmss-and-what-isnt)
- [9. RMS and ODS-2](#9-rms-and-ods-2)
   - [9.1 The `ods2` module](#91-the-ods2-module)
   - [9.2 Mounted volumes](#92-mounted-volumes)
   - [9.3 From a service call to Go](#93-from-a-service-call-to-go)
   - [9.4 The control blocks](#94-the-control-blocks)
   - [9.5 Names](#95-names)
   - [9.6 Opening and closing](#96-opening-and-closing)
   - [9.7 Records](#97-records)
   - [9.8 Relative and indexed files](#98-relative-and-indexed-files)
   - [9.9 Sharing a file](#99-sharing-a-file)
   - [9.10 Blocks rather than records](#910-blocks-rather-than-records)
   - [9.11 Terminals, mailboxes, and process-permanent files](#911-terminals-mailboxes-and-process-permanent-files)
   - [9.12 Host files](#912-host-files)
   - [9.13 Who may do what to a file](#913-who-may-do-what-to-a-file)
   - [9.14 Disk quotas](#914-disk-quotas)
   - [9.15 Checking and repairing a volume](#915-checking-and-repairing-a-volume)
   - [9.16 What's VMS's and what isn't](#916-whats-vmss-and-what-isnt)
- [10. From VAX code to Go and back](#10-from-vax-code-to-go-and-back)
   - [10.1 XFC](#101-xfc)
   - [10.2 The system service vector](#102-the-system-service-vector)
   - [10.3 A service in Go](#103-a-service-in-go)
   - [10.4 Waiting, and calling VAX code](#104-waiting-and-calling-vax-code)
   - [10.5 The run-time libraries](#105-the-run-time-libraries)
   - [10.6 When a library routine calls the program](#106-when-a-library-routine-calls-the-program)
   - [10.7 Conditions](#107-conditions)
   - [10.8 How an image ends](#108-how-an-image-ends)
   - [10.9 DCL's parse, handed to a program](#109-dcls-parse-handed-to-a-program)
   - [10.10 What's VMS's and what isn't](#1010-whats-vmss-and-what-isnt)
- [11. Starting the system](#11-starting-the-system)
   - [11.1 The program and its console](#111-the-program-and-its-console)
   - [11.2 The system volume](#112-the-system-volume)
   - [11.3 The grammars, and the files govax reads as it starts](#113-the-grammars-and-the-files-govax-reads-as-it-starts)
   - [11.4 STARTUP.COM](#114-startupcom)
   - [11.5 INIT/VAX: a new machine](#115-initvax-a-new-machine)
   - [11.6 INITIALIZE/MEMORY: the address space](#116-initializememory-the-address-space)
   - [11.7 The microkernel](#117-the-microkernel)
   - [11.8 Devices](#118-devices)
   - [11.9 After STARTUP.COM](#119-after-startupcom)
   - [11.10 Running an image](#1110-running-an-image)
   - [11.11 What's VMS's and what isn't](#1111-whats-vmss-and-what-isnt)
- [12. A map of the source](#12-a-map-of-the-source)
   - [12.1 By subject](#121-by-subject)
   - [12.2 The tests that hold it to the VAX and to VMS](#122-the-tests-that-hold-it-to-the-vax-and-to-vms)
   - [12.3 Watching it run](#123-watching-it-run)
   - [12.4 Asking VMS: probes](#124-asking-vms-probes)

## 1. A VAX and VMS in brief

### 1.1 The VAX

The VAX ("Virtual Address eXtension") is the 32-bit computer DIGITAL
made from 1977, and VMS the operating system DIGITAL wrote for it. The
VAX's architecture is famously regular and famously rich: some 300
instructions, nearly all of whose operands can use any of a dozen
addressing modes.

**Registers.** There are sixteen 32-bit general registers, R0 to R15.
The last four have jobs: R12 is AP, the *argument pointer*, which
addresses a procedure's argument list; R13 is FP, the *frame pointer*,
which addresses its call frame; R14 is SP, the *stack pointer*; and R15
is PC, the *program counter*. Because PC is an ordinary register, the
addressing modes that work on registers work on it too, which is how
the VAX gets immediate operands and position-independent code.

Beside them are the *privileged registers*, reached only with the MTPR
and MFPR instructions (move to and from processor register) in kernel
mode: the stack pointer of each access mode, the page table registers,
the base of the system control block, and others, each with a number.

**The PSL.** The *processor status longword* is the CPU's state word. Its
low 16 bits are the PSW, which programs may change; its high 16 bits are
privileged:

```text
 31 30  29-28 27  26  25-24  23-22  21  20-16  15-8   7   6   5   4  3 2 1 0
 CM TP  MBZ  FPD  IS  CUR    PRV    MBZ  IPL   MBZ   DV  FU  IV  T  N Z V C
```

N, Z, V, and C are the *condition codes* (negative, zero, overflow,
carry), set by most instructions and tested by the conditional branches.
T is the trace bit, and DV, FU, and IV enable traps for decimal
overflow, floating underflow, and integer overflow. IPL is the
*interrupt priority level*, 0 to 31: an interrupt is taken only if its
level is above the CPU's. IS says the CPU is running on the interrupt
stack. CUR and PRV are the current and previous *access modes*.

**Access modes.** The VAX has four levels of privilege, from most to
least: kernel (0), executive (1), supervisor (2), and user (3). VMS runs
its innermost code in kernel mode, RMS (the file system's record layer)
in executive, the command language interpreter (DCL) in supervisor, and
programs in user mode. Each mode has its own stack, and memory
protection is by mode: a page can be readable by user mode and writable
only by kernel mode, say. A program moves inward only through the
*change mode* instructions (CHMK, CHME, CHMS, CHMU), which trap to a
handler the operating system chose, and moves outward with REI (return
from exception or interrupt), which refuses to move inward.

**The address space.** A virtual address is 32 bits, and its top two bits
choose one of four regions of a gigabyte each:

| Bits 31–30 | Region | Addresses | Use |
| --- | --- | --- | --- |
| 00 | P0 | `00000000`–`3FFFFFFF` | the *program region*: a process's program and data, growing up |
| 01 | P1 | `40000000`–`7FFFFFFF` | the *control region*: a process's stacks and VMS's per-process data, growing down |
| 10 | S0 | `80000000`–`BFFFFFFF` | the *system region*: the operating system, the same in every process |
| 11 | S1 | `C0000000`–`FFFFFFFF` | reserved; no VAX ever used it |

P0 and P1 together are the *process space*, private to each process; S0
is shared by all. Memory is divided into *pages* of 512 bytes, and each
region has a *page table*, an array of one *page table entry* (PTE) per
virtual page, saying whether the page is in memory (the valid bit), which
physical page holds it (the *page frame number*, PFN), and who may read
and write it (a four-bit protection code). The page table registers say
where each table is and how long: SBR and SLR for S0 (the system table
is addressed physically), P0BR and P0LR, P1BR and P1LR for the process
regions (whose tables are themselves in S0, addressed virtually). An
access to a page whose PTE isn't valid takes a *translation not valid*
fault, which is how the operating system pages: the fault's handler
brings the page in and lets the instruction run again. Mapping is on
only when the MAPEN register is 1; before that, addresses are physical.

**Instructions.** An instruction is an opcode of one byte (or two, for
the few with an `FD` prefix) followed by its *operand specifiers*, one
per operand, each a byte saying the addressing mode and register, and
sometimes a displacement or a constant after it:

```text
    ADDL3   #5, 8(R2), R3      ; R3 <- 5 + the longword at R2+8

    C1          ADDL3
    05          short literal 5 (mode 0)
    A2 08       byte displacement, R2, displacement 8 (mode A)
    53          register R3 (mode 5)
```

The instruction's operand types come from the opcode (ADDL3 has three
longword operands, read, read, and written), and the specifier says only
where each operand is. That separation is why one table can describe
the whole instruction set, as section 4 shows.

**Exceptions and interrupts.** When an instruction can't finish (a
memory fault, a reserved operand, a privileged instruction in user mode)
or an arithmetic condition must be reported, the CPU takes an
*exception*: it pushes the PSL and PC on the kernel (or interrupt)
stack, sometimes with parameters, and jumps to a handler whose address
it reads from the *system control block* (SCB), a page of vectors one
per kind of event, which the SCBB register locates. A *fault* backs PC up
so the instruction runs again once the cause is fixed; a *trap* lets PC
point past it. Interrupts from devices and clocks arrive the same way,
between instructions, when their IPL is above the CPU's.

**Procedure calls.** The VAX has a calling standard that its
instructions enforce. CALLS (or CALLG) takes an argument list and a
procedure's address; the procedure begins with a 16-bit *entry mask*
naming the registers it uses, which CALLS saves on the stack with the
caller's AP, FP, PC, and PSW, building a *call frame*; RET undoes it.
AP points at the argument list, a longword count followed by the
arguments, each usually an address. JSB and RSB are the light-weight
call, saving only PC.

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

**Processes and images.** VMS runs *processes*, each with its own P0 and
P1 space, its own stacks, quotas, privileges, logical names, and open
files. A process runs one *image* at a time: a program, read from an
`.EXE` file by the *image activator*, which maps its sections into P0,
links it to the *shareable images* it uses (the run-time libraries,
LIBRTL.EXE and the rest, which are themselves images), and calls its
transfer address. When the image ends, *image rundown* takes it away,
and the process goes on, usually to its command interpreter, DCL, which
lives in the process's P1 space and reads the next command.

**System services.** A program asks VMS for anything through *system
services*: `SYS$QIO` (queue an I/O request), `SYS$ASSIGN` (get a
channel to a device), `SYS$CRMPSC` (map a section), `SYS$EXIT`, and some
two hundred more. Each is reached by CALLS at a fixed address in the
*system service vector*, a page near the top of P1 that every process
has at the same address, so that a program linked on one version of VMS
runs on the next. A service returns a *status* in R0: a longword whose
low bit is set for success, whose low three bits are a *severity*
(warning, success, error, information, severe), and whose upper bits
name the facility and the message (`SS$_NORMAL` is 1, `SS$_ACCVIO` 12).

**Asynchronous events.** A service that starts something that finishes
later (an I/O, a timer) reports its end by an *event flag*, a bit the
program can wait on, by an *I/O status block* it fills in, or by an
*AST*, an asynchronous system trap: a call of a routine the program
named, made between two of its instructions whenever the event happens.

**Conditions.** VMS's errors and exceptions are *conditions*: a hardware
exception, or a status a program *signals* with LIB$SIGNAL, goes to the
*condition handlers* the program's procedures established in their call
frames, searched from the innermost frame out. A handler can continue the
program, *unwind* the stack to an outer frame, or *resignal* to the next.
If none does, the last chance is a handler VMS put there, which prints
the message (`%SYSTEM-F-ACCVIO, access violation, ...`) and, for an
error or severe condition, ends the image.

**Files.** VMS's disks hold the *ODS-2* file structure (*On-Disk
Structure* level 2, also called Files-11): a volume of 512-byte blocks
with an index file of file headers, a bitmap of free clusters, and
directories that are themselves files. Programs reach files through
*RMS*, the Record Management Services: a set of system services
(`SYS$OPEN`, `SYS$GET`, `SYS$PUT`, ...) that take control blocks in the
program's memory (the FAB, a file access block, and the RAB, a record
access block, with NAM and XAB blocks for names and attributes) and
read and write *records*: lines of text, fixed-length records, the
records of relative and indexed files. A file is named
`DUA1:[WORK.SUB]FILE.TYP;3`: a device, a directory path, a name, a type,
and a version.

**Logical names.** A *logical name* is a name defined to stand for
another, looked up when a file is named: `SYS$SYSTEM` stands for the
directory of system files, `SYS$OUTPUT` for wherever the process's
output goes. They live in tables (the process's, its job's, its
group's, the system's), searched in order, so a process can redirect
a name for itself alone.

That's the whole of what the rest of this document assumes.

## 2. The shape of govax

govax is a Go program, `cmd/govax`, and its work is in some forty
packages under `internal/`. Seen from the bottom, they make four layers:
the VAX itself; the machine as an operator sees it, with its console;
VMS's executive and file system, written in Go; and VMS's run-time
libraries, also in Go. Above those sit DCL and the user's tools, which
this document leaves out.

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

The rule between the layers is that a package imports only those below
it. The CPU knows nothing of VMS: when VAX code asks for a VMS service,
the CPU calls through an interface (`cpu.SystemServices`) that a higher
layer implements. Section 3 shows how those connections are made, and
section 10 how a call crosses them.

### 2.1 The VAX

| Package | What it is |
| --- | --- |
| `registers` | The CPU's state: the sixteen general registers, the privileged registers, and the PSL with its fields (`registers.go`, `psl.go`). Plain data, no behavior beyond reading and writing it. |
| `vm` | Physical memory and virtual memory: RAM as a byte slice, the ROM and NVRAM, page table entries (`pte.go`), translation (`translate.go`), the translation buffer (`tb.go`), the instruction-fetch window (`fetch.go`), another process's address space (`space.go`), the hook through which the operating system resolves page faults (`pager.go`), and the allocator of physical frames (`frames.go`). |
| `cpu` | The instruction engine (`Engine`): the instruction table (`instructions_table.go`, generated, with a handler for each opcode registered by the file that implements it), decoding (`decode.go`, `operand.go`), the step loop (`engine.go`), exceptions (`exception.go`, `handlefault.go`), interrupts and the clocks (`interrupt.go`, `clock.go`), ASTs (`ast.go`), the trace trap (`trace.go`), process context (`context.go`), the scheduling hook (`schedule.go`), and XFC, the opcode through which VAX code reaches Go (`xfc.go`). |
| `vaxfloat` | The VAX's four floating formats (F, D, G, H), with exact arithmetic that rounds as the hardware does; and the foreign formats LIBRTL's `CVT$CONVERT_FLOAT` converts them to and from (IEEE S, T, X; IBM short and long; CRAY). |
| `disasm` | The disassembler, which reads instructions through `cpu`'s table. |
| `io` | The device table: each device's name, class, type, and characteristics, as `$GETDVI` reports them. |

### 2.2 VMS's executive and file system

| Package | What it is |
| --- | --- |
| `corevms` | VMS in Go. A `System` is what every process shares (the service and shim tables, devices, mounts, mailboxes, global sections, the lock database, the scheduler, the page file), and an `Environment` is one process. Here are the system services (a file or two each: `qio.go`, `creprc.go`, `gblsec.go`, `enq.go`, ...), condition dispatch (`condition.go`), ASTs, event flags, timers, the process table and scheduler glue (`proctable.go`, `schedule.go`), the device drivers (`ttdriver.go`, `mbxdriver.go`, `nulldriver.go`, `diskdriver.go`, `tapedriver.go`), and VMS paging (`workingset.go`, `mpw.go`, `pagefile.go`, `globalpages.go`, ...). |
| `sched` | VMS's scheduling rules, as plain Go: process states, priorities and boosts, the queues, the choice of the next process. |
| `paging` | The page frame number database (one entry per physical page, with the free and modified lists), working set lists, and the page file's block map. |
| `lck` | The lock manager: resources and locks, the six lock modes, conversions, deadlock detection. |
| `lnm` | The logical name database: tables, directories, access modes, translation. |
| `rms` | RMS: the FAB, RAB, NAM, and XAB in VAX memory, name processing, sharing and record locks, and sequential, relative, and indexed files, over ODS-2 volumes (and host files). The only package that reads or writes a volume through `ods2`. |
| `isam` | The structure of indexed files on disk: buckets, keys, splits. |
| `hfs` | The host file layer: a host file open to read, write, append, or update, by records, bytes, or blocks; by-name operations (attributes, delete, rename, search, directories); the table that arbitrates every opener of a host file; the condition a host error means. It knows nothing of the VAX, and everything that touches a host file's content, RMS and HFSRTL alike, goes through it (section 9.12). |
| `ods2` | A separate Go module, `github.com/tucats/ods2`: ODS-2 volumes in host files ("containers"), with real index files, bitmaps, directories, and file headers. |
| `vmsdef` | VMS's own constants and tables: the symbols (`SS$_`, `RMS$_`, `IO$_`, ...), message texts, control block layouts, the system service vector's addresses, the run-time libraries' transfer vectors. |
| `vmsimage` | Reads an image file's header and sections. |
| `dbgsym` | Reads an image's debug symbol table (used by traceback and the debugger). |

### 2.3 The run-time libraries

VMS's run-time libraries are shareable images of VAX code. govax's are
shareable images too, in `SYS$SHARE`, with VMS's transfer vectors
(`rtlimage`), but most of their routines are Go: a program linked against
LIBRTL.EXE calls a routine through LIBRTL's transfer vector as it would
on VMS, and finds there a stub whose XFC hands the call to Go (section
10.5).

| Package | What it is |
| --- | --- |
| `rtlimage` | The library images themselves: each one's MACRO-32 sources (its transfer vector and stubs), options file, and build procedure, which ship in `SYS$SOURCES`, and the images built from them, which ship in `SYS$SHARE`. |
| `librtl` | LIBRTL.EXE's LIB$ and STR$ routines, and the C library routines a program may call. |
| `mthrtl` | MTHRTL.EXE, the mathematics library; its functions' arithmetic, which the PL/I compiler also folds constants with, is `mthrtl/mthfn`. |
| `lbrrtl` | LBRSHR.EXE, the librarian's routines. |
| `mountrtl` | MOUNTSHR.EXE's `$MOUNT` and DISMNTSHR.EXE's `$DISMOU`, the services VMS keeps in shareable images. |
| `hfsrtl` | HFSRTL, govax's own library (VMS has none like it): the `HFS$` routines that let a program open, read, write, search, and manage host files, over `hfs`. |
| `vmheap` | The heap's mechanisms beneath LIB$GET_VM and its zones. |
| `ftnrtl` | FTNRTL.EXE, the FORTRAN run-time library: unlike the others, real VAX code, written in MACRO-32, assembled and linked by govax, and carried inside it. |
| `plirtl` | PLIGRTL.EXE, the PL/I run-time library, built and carried as FTNRTL is. A PL/I program's ON-units are its blocks' condition handlers' work (section 10.7), and its GOTO out of a block is `$UNWIND`. |

### 2.4 The machine and the console

| Package | What it is |
| --- | --- |
| `machine` | The machine as its operator sees it: the engine, CPU, and memory together, INIT and INITIALIZE/MEMORY (which lays out the address space; the code still calls it VMINIT, its old name), the ROM, the shim stubs, the image activator (`activate.go`, `image.go`, `imagemap.go`), RUN, the run loop, the console's symbol table and expression evaluator, the interactive assembler's session. |
| `console` | The front end: a `Console` holds a `machine.Machine` and DCL's interpreter, and routes each line typed to DCL, the debugger, or the assembler. |
| `debugger` | The debugger, modeled on VMS's: the machine debugger (SYSDEBUG), and a debugger for each process with a command interpreter (section 7.22). |
| `asm` | The assembler, both the console's ASM (which assembles the microkernel into memory) and MACRO-32. |
| `bootdata` | Files built into govax: the microkernel's source (`files/kernel.asm`), STARTUP.COM, the grammars, govax's system macros, the help libraries. |
| `sysvol` | What the system volume holds, and how it's made and refreshed. |

The other packages (`dcl`, `dclshell`, `dclcmd`, `fortran`, `link`,
`obj`, `lbr`, `anl`, `backup`, `fdl`, `help`, `symtab`, and the rest)
are DCL, the tools, and their file formats.

### 2.5 The seams

Where a lower package needs something only a higher one can give, it
declares an interface, and the higher one implements it. These are the
joints of the whole system, and most of this document is about what
happens at one of them:

| Interface | Declared in | Implemented by | What crosses it |
| --- | --- | --- | --- |
| `cpu.SystemServices` | `cpu/services.go` | `machine.Machine` (with `corevms.EngineHooks`) | XFC: the console's I/O, system services, shims |
| `cpu.ASTSource` | `cpu/ast.go` | the same | an AST to deliver between instructions |
| `cpu.ExceptionDispatcher` | `cpu/handlefault.go` | the same | an exception for a program's condition handlers |
| `cpu.Scheduler` | `cpu/schedule.go` | `corevms.System` | the end of a process's time slice |
| `cpu.AttentionHandler` | `cpu/attention.go` | the machine | a Ctrl/C or Ctrl/Y typed at the terminal |
| `vm.Pager` | `vm/pager.go` | `corevms.System` | a fault on a page that isn't valid |
| `vm.FrameAllocator` | `vm/frames.go` | a bitmap, or `paging`'s database | a physical page wanted or given back |
| `corevms.CommandInterpreter` | `corevms/cliprocess.go` | DCL (`dclshell`) | a process that runs a command interpreter |

## 3. The central structures

Six structures hold nearly everything, and their relation is worth
learning before anything else:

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
           ├── Stacks    (its kernel, executive, supervisor stacks, its PCB)
           ├── Logicals  (its view of the logical name database)
           ├── Session   (its RMS session: default directory, mounts)
           └── files, channels, output, ...
```

### 3.1 `registers.CPU`: the state

`registers.CPU` (`registers/registers.go`) is the processor's state and
nothing else:

```go
type CPU struct {
    gpr [MaxReg + 1]uint32     // R0..R15
    pr  [MaxPrivReg + 1]uint32 // the privileged registers, by number
    psl PSL
    ...
}
```

Its methods read and write registers (`GPR`, `SetGPR`, `PR`, `SetPR`)
and the PSL (`PSL`, `SetPSL`), and `PSL` has methods for each field
(`CurMod`, `IPL`, `WithConditionCodes`, ...). The privileged registers
are named by their architectural numbers (`KSP` is 0, `PCBB` 16, `SCBB`
17, `ASTLVL` 19, `MAPEN` 56), so that MTPR and MFPR need no table. It
also keeps the *operand log*, the registers an instruction's operand
specifiers changed (an autoincrement's, say), so that a fault can put
them back before the instruction runs again (section 4).

### 3.2 `vm.Memory`: physical memory and translation

`vm.Memory` (`vm/memory.go`) owns the machine's RAM, a Go byte slice in
which `ram[n]` is physical address `n`, and the ROM and NVRAM beside it.
(While the memory architecture supports ROM and NVRAM in physical memory,
there are no user-accessible commands for loading ROM or NVRAM into the
physical memory.)
Everything that reads or writes emulated memory goes through its
methods: the decoder, the instruction handlers, the console's EXAMINE
and DEPOSIT, and every Go system service that reads an argument.

Its methods take the CPU as their first argument:

```go
func (m *Memory) LoadLongword(cpu *registers.CPU, addr uint32) (uint32, error)
func (m *Memory) StoreLongword(cpu *registers.CPU, addr uint32, v uint32) error
func (m *Memory) Translate(cpu *registers.CPU, addr uint32, access AccessType) (uint32, error)
```

because translation depends on the CPU's state: whether MAPEN is on,
where the page tables are (the page table registers), and the current
access mode (from the PSL), against which a page's protection is
checked. The memory doesn't keep a pointer to the CPU, and so one memory
could be read as any process's: `space.go`'s `LoadIn` and `StoreIn` take
a `vm.AddressSpace` (a process's four page table registers) in place of
the CPU's, which is how Go code reaches a process that isn't running.

The memory also keeps the *translation buffer*, a cache of recent
translations (`tb.go`), the *instruction-fetch window*, one page of
instruction stream translated once and then read directly (`fetch.go`),
the pager hook, and the frame allocator. A failed translation is a Go
error, `*vm.TranslationFault`, which the CPU turns into the VAX's
access-violation or translation-not-valid fault.

### 3.3 `cpu.Engine`: the processor in motion

`cpu.Engine` (`cpu/engine.go`) puts the two together with the
instruction table and runs instructions. Why three types and not one?
Because each is useful alone: `registers.CPU` is state that the console,
the debugger, and a process switch save and restore as a whole;
`vm.Memory` is read by Go code that runs no instructions at all; and the
engine's state (the instruction being executed, the interrupt queue, the
clocks, the hooks) belongs to neither. Its fields, cut down:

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

Its heart is `Step`, which runs one instruction. In outline:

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

Everything between instructions happens at the top: time, interrupts,
the scheduler, ASTs. Then the instruction is decoded into a `Decoded`
(the `Instruction` from the table and up to six resolved `Operand`s), PC
is moved past it, and its handler runs. A handler is an ordinary Go
function, `func(e *Engine, d *Decoded) error`, registered for its
opcodes by the file that implements it. Here is ADD, all six forms of it
(ADDB2, ADDB3, ADDW2, ..., ADDL3), from `cpu/integermath.go`:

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

A handler that can't finish returns a `*cpu.Fault` (an exception code
and its parameters), and `raise` puts PC back to the instruction's start
and delivers the exception through the SCB, as the VAX does (section 4).

Who calls `Step`? The machine's run loop (`machine/execute.go`), which
steps until the program it was asked to run finishes, a breakpoint or a
limit stops it, or the CPU halts.

### 3.4 `machine.Machine`: the machine as its operator sees it

`machine.Machine` (`machine/machine.go`) holds the engine, CPU, and
memory, and what the console keeps around them: the symbol table, the
radix, the state INITIALIZE/MEMORY computed, the image activator's state
for each process, and the debugger if one is installed. It is the
engine's `cpu.SystemServices`: XFC's selectors that belong to the console
(write a string to the terminal, read a character, run a console command)
it answers itself, through `Hooks`, what it asks of the console that runs
it; those that belong to a process (system services, shims, ASTs,
exceptions) it passes on through its embedded `corevms.EngineHooks` to
whichever process the CPU is running:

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

This one indirection is how a single engine serves many processes: the
CPU always runs the current process's code, and the services it calls
are always that process's.

### 3.5 `corevms.System` and `corevms.Environment`: VMS

A `corevms.System` (`corevms/system.go`) is VMS's system-wide state: the
tables of services and shims, the device table, the mount table, the
mailboxes, global sections, common event flag clusters, the lock
database, OPCOM, the clock, the scheduler and the process table, the S0
pool, and, with VMS paging on, the page file and the paging counts. One
is made when the machine is initialized (INIT, and again by
INITIALIZE/MEMORY), so a fresh machine has a fresh VMS. The device and
mount tables are the exception: they belong to the console and are
handed to each new System, because a mounted volume should outlast a
re-initialization of memory.

A `corevms.Environment` (`corevms/environment.go`) is one process, and
embeds its System, so that `env.Mailboxes` or `env.Locks` reads the
shared table directly (Go *promotes* an embedded struct's fields). What's
the process's own:

- `Process`: the process's identity and accounting, much of VMS's
  process control block and job information block: PID, name, user
  name, owner, quotas, privileges, its local event flags, its image's
  name (`corevms/process.go`).
- `Space`: its address space, a `ProcessSpace` that holds the four page
  table registers (`vm.AddressSpace`) and where its page tables are.
- `Stacks`: its kernel, executive, and supervisor stacks and its
  hardware PCB, the 96-byte block of registers LDPCTX loads.
- `Logicals`: its view of the logical name database (its own process
  table, and the shared job, group, and system tables).
- `Session`: its RMS session (its default directory and the mount
  table), and `files`, its open files.
- `channels`: the channels `$ASSIGN` gave it.

Process 1 is special: it's the console's process, whose address space and
stacks are the ones INITIALIZE/MEMORY lays out, and whose command
interpreter is the console's DCL. The others are made by `$CREPRC`,
LIB$SPAWN, and DCL's SPAWN, each with an address space and stacks taken
from the S0 pool (section 7).

### 3.6 RMS's session and the mount table

`rms.MountTable` (`rms/mount.go`) is the table of mounted volumes,
device name to an `ods2` volume opened on a container file, shared by
the console and every process, and of the containers in the drives
(`rms/attach.go`, section 9.2). `rms.Session` (`rms/session.go`) is what
one process's file operations need: the mount table, its logical names,
and its default directory. Section 9.7 follows a `$GET` from a program's
RAB to a block of a container.

### 3.7 One instruction's trip

To see the structures work together, follow a program's call of a system
service, `$ASSIGN`, from VAX code to Go and back:

1. The program executes `CALLS #4, @#SYS$ASSIGN`. SYS$ASSIGN is an
   address in the system service vector near the top of P1. The engine's
   CALLS handler builds a call frame and jumps there.
2. At that address the microkernel's assembly put a tiny procedure: an
   entry mask of 0 (save nothing), then `XFC #^X7A`, then RET. The engine
   decodes XFC, opcode `FC`, whose handler (`cpu/xfc.go`) reads the
   selector, `7A`, XFC$P1VECTOR.
3. That handler calls `e.services.SystemService(pc)` with the address of
   the vector entry. `services` is the `machine.Machine`, whose
   `EngineHooks` pass the call to the running `corevms.Environment`.
4. `Environment.SystemService` (`corevms/environment.go`) looks the
   address up in the vector's table (`vmsdef/p1vector.go`), finds the name
   `SYS$ASSIGN`, finds the Go function registered under it, reads the
   argument list from VAX memory at AP, and calls it.
5. The service, in Go, reads the device name through the argument's
   descriptor, finds the device in the System's device table, makes a
   channel in the Environment, writes the channel number to the address
   the program gave, and returns `SS$_NORMAL`.
6. Back in the XFC handler, R0 is set to the status, and the engine goes
   on to the next instruction, the vector's RET, which returns to the
   program.

Every one of govax's VMS services is reached this way, and section 10
takes the path apart, with what happens when a service must wait, call
back into VAX code, or end the image.

## 4. The instruction set

govax implements every instruction of the VAX architecture: 306 of them,
from HALT to the H_floating polynomial, 56 of which are two-byte opcodes
behind the `FD` prefix. This section follows an instruction from the
table that describes it, through decoding and execution, to what
happens when it can't finish, and ends with how govax knows it has the
instructions right.

### 4.1 The table

Everything the CPU knows about an opcode before it sees any operands is
one `cpu.Instruction` (`cpu/instruction.go`):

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

That's the VAX manual's *format line*, the line each instruction's page
begins with, in a struct. The manual writes ADDL3 as

```text
ADDL3 add1.rl, add2.rl, sum.wl
```

where each operand's two letters are its *access* (`r` read, `w` write,
`m` modify, `a` address, `v` bit-field base, `b` branch displacement) and
its *data type* (`b`, `w`, `l`, `q`, `o` for the integers of 1 to 16
bytes; `f`, `d`, `g`, `h` for the floating formats). The table has the
same: ADDL3 is three longword operands, read, read, and written.

The table, `cpu/instructions_table.go`, is generated, not written by
hand. Its generator (`cpu/gen`) read the C emulator govax was first
ported from and checked it against a second source, `cpu/gen/operands.go`,
every instruction's operands transcribed from the manual's format lines;
where they disagreed the manual won. `TestInstructionTableMatchesManual`
holds the table to that transcription still.

Two kinds of entry aren't in the manual. Eight placeholders (`RSVD_...`
and `EXT_...`) fill reserved opcodes, so that decoding one gives the
architecture's reserved-instruction fault. And XFC, opcode `FC`, which
the VAX reserved for a customer's own microcode, is govax's way out of
the emulated machine into Go: it takes one *implicit* byte, a selector,
which the manual has no letter for, so govax added `i`. Section 10 is
about XFC.

The table holds data only. Each instruction's behavior is a *handler*, a
Go function registered for its opcodes by the file that implements it,
in that file's `init` function (which Go runs once, when the program
starts):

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

So `integermath.go` has ADD, SUB, MUL, DIV, BIS, BIC, XOR; `movc.go` the
character moves; `fpu.go`, `floatmath.go`, `cvtfloat.go` the floating
instructions; `decimal*.go` and `editpc.go` packed decimal; `call.go`
CALLS, CALLG, RET, and REI; and so on, a file per family. An opcode with
no handler gets the reserved-instruction fault, and
`TestEveryInstructionImplemented` checks that only the placeholders are
left that way. The assembler and the disassembler read the same table,
so the three can't disagree about an instruction's operands.

### 4.2 Decoding: operand specifiers

`decodeInstruction` (`cpu/decode.go`) reads the opcode (a second byte if
the first is `FD` or above), looks it up, and then decodes one operand
per entry of the format, with `decodeOperand` (`cpu/operand.go`). Two
kinds of operand have no specifier byte: a branch displacement, a signed
1, 2, or 4 bytes added to the PC, and govax's implicit immediate. For
the rest, the specifier's high four bits are the *mode* and its low four
a register:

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

Immediate and absolute modes are just autoincrement on the PC: the PC
points at the bytes after the specifier, so `(PC)+` reads them and steps
past. That's the VAX's regularity at work, and the decoder keeps it:
mode 8 on the PC is decoded as an immediate, but it's the same idea.

Decoding resolves each operand to a `cpu.Operand`, which says where the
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

Here is `ADDL3 #5, 8(R2), R3` decoded, with R2 holding `00001000`:

```text
  bytes   C1  05  A2 08  53
          |   |   |      +-- operand 2: mode 5, R3        -> Register R3
          |   |   +--------- operand 1: mode A, R2, disp 8 -> Memory at 00001008
          |   +------------- operand 0: mode 0, literal 5  -> Immediate 5
          +----------------- opcode ADDL3: rl, rl, wl
```

A register, an address, or a value: that's all a handler needs.
`Operand.Load` and `Operand.Store` (`cpu/operandaccess.go`) read and
write each kind at its size, so `emulAdd` (section 3.3) never asks which
mode an operand used.

Decoding has side effects: autoincrement and autodecrement change their
registers as they're decoded, and a deferred mode reads memory, which
may fault. The decoder enforces the architecture's rules as it goes: a
short literal or an immediate can't be written (a *reserved addressing
mode* fault), indexed mode can't index itself, and an octaword in
registers, which spans four of them, can't start past R11. A register
operand where the instruction wants an address is allowed through to
the handler, which decides: CALLG uses the register's value as the
argument list's address, and govax's microkernel depends on that.

A note on speed. govax runs some 10 to 20 million VAX instructions a
second, and the decode path is most of where the time goes. A few
choices there are for speed alone: the `Decoded` is two buffers kept in
the engine and reused (so no instruction allocates memory), an `Operand`
is packed into 24 bytes, and the instruction stream is read through the
memory's *instruction-fetch window*, one page of code translated once
and then read straight from the RAM slice (section 5). None of this
changes what an instruction does.

### 4.3 Executing

Once decoded, the engine moves PC past the instruction and calls its
handler. Most handlers are short: load the operands, compute, set the
condition codes, store. The condition codes are where much of the care
goes; `cpu/condcodes.go` computes N, Z, V, and C for every size from a
result worked out in 64 bits, so that "did this byte add overflow?" is
asked the same way for every width.

The call instructions are the richest of the ordinary ones, and show the
style. CALLS's handler (`emulCall` and `buildCallFrame`, `cpu/call.go`)
does what the manual's description says, step by step:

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

which leaves the frame VMS's condition handling and its debugger walk:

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

RET reads it back, and after a CALLS removes the argument list too, by
the count longword's low byte: an argument list holds at most 255
arguments, and the procedure calling standard reserves the count's other
three bytes. The same `buildCallFrame` also delivers an AST
(section 7), which on VMS is a CALLG made between two instructions.

Beyond the integers, the instruction set has three families of its own,
each with a package or file that does the arithmetic:

- **Floating point.** The VAX has four formats: F (32 bits), D and G (64
  bits, D with more fraction, G with more exponent), and H (128 bits). They
  aren't IEEE formats, and their rounding (half away from zero) isn't
  IEEE's, so govax doesn't use Go's `float64` for them. `internal/vaxfloat`
  unpacks a value into an exact number (`math/big`), does the arithmetic
  exactly, and rounds once to the destination's format, reporting overflow,
  underflow, divide by zero, and the *reserved operand* (a value with the
  sign set and the exponent zero, which faults when used). `cpu/fpu.go` is
  the CPU's side, which moves bits between operands and that package. An
  operand's format comes from its data type in the table, never its size,
  since D and G are both 8 bytes.
- **Packed decimal.** Strings of up to 31 decimal digits, two to a byte,
  with a sign nibble (`-123` is the bytes `12 3D`), for COBOL and PL/I:
  move, compare, add, subtract, multiply, divide, shift, convert, and
  EDITPC's picture editing (`cpu/decimal.go`, `decimalmath.go`,
  `decimalconvert.go`, `editpc.go`).
- **Strings, bit fields, queues.** MOVC3 and MOVC5, CMPC, LOCC, SKPC,
  SCANC, MATCHC, MOVTC, CRC; variable-length bit fields (EXTV, INSV, FFS,
  ...), which may lie in registers; and the queue instructions, INSQUE and
  REMQUE and their interlocked forms. govax emulates one processor, so the
  interlocked ones are the plain ones done at once.

The long instructions don't model `PSL<FPD>`, the *first part done* bit
with which a real VAX lets a string move be interrupted and resumed
part way. Each reads all its sources, computes its result, and only then
writes, so if it faults it can run again from the start and get the same
answer.

### 4.4 Between instructions

The top of `Step` (section 3.3) is where the VAX's asynchronous events
are taken, in the architecture's order, before the next instruction is
decoded:

1. **Time.** In *quantum* mode (`vax.hardware.clock` false, the default
   everywhere but at an interactive console), the engine counts
   instructions, and every `quantum` of them is one emulated millisecond
   of system time (STARTUP.COM's `SET QUANTUM 1` makes each instruction
   a millisecond). Time is then a function of the
   instructions executed, and a program's timers expire at the same
   instruction every run, which makes govax deterministic and its tests
   repeatable. With `vax.hardware.clock` set, system time is the host's,
   read every 1,024 instructions (`cpu/clock.go`, `cpu/systime.go`). The
   time-of-year register, TODR, is computed from the system time whenever
   it's read, so the two always agree.
2. **Interrupts.** A device or software interrupt request
   (`Engine.Interrupt`, `cpu/interrupt.go`) is queued with its IPL, and
   admitted when its level is above the CPU's. Delivery goes through the
   SCB as an exception's does, on the stack its vector names (the
   microkernel's vectors all name the kernel stack). The interval
   clock, the software interrupt requests of MTPR to SIRR, and the console
   terminal's registers make interrupts. govax's own I/O doesn't: its
   device drivers are Go code that completes an I/O and reports it to the
   waiting process directly (section 8), so in practice a running govax
   takes almost no interrupts. The microkernel leaves the interval clock
   stopped.
3. **The scheduler.** When the current process's slice of instructions
   is spent, the scheduler may switch to another process (section 7).
4. **ASTs.** If an AST is due for the process in a mode it may be
   delivered to, it's delivered: the Go side pushes its argument list and
   the engine builds a CALLG frame for its routine (`cpu/ast.go`;
   section 7).
5. **The trace trap.** If the last instruction was traced, its trace
   fault comes now (`cpu/trace.go`). Tracing takes two PSL bits, T (trace
   enable) and TP (trace pending): at each instruction's start TP is
   copied from T, and a set TP makes the fault at the start of the *next*
   one. The two-step is what gives exactly one trace per instruction when
   the instruction faults and runs again, takes an arithmetic trap, or is
   followed by an interrupt, and govax follows the manual's rules for each.
   VMS signals the trace to the program as `SS$_TBIT`, so a program can
   trace itself.

### 4.5 When an instruction can't finish

A handler that meets an exception returns a `*cpu.Fault`:

```go
type Fault struct {
    Code Exception // its offset in the SCB: ExcAccessViol is 0x20, ...
    Args []uint32  // its parameters: an access violation's address and reason
    Trap bool      // taken after the instruction finished
}
```

and `Engine.raise` delivers it. The difference between a fault and a trap
is the whole of the VAX's restart model:

- A **fault** (an access violation, a reserved operand, a page not
  valid) means the instruction hasn't happened. The saved PC is the
  instruction's own, so that when the handler returns, it runs again. For
  that to work, its autoincrements and autodecrements must be undone: the
  CPU's *operand log* (`registers/operandlog.go`) recorded each register
  before a specifier changed it, and `undoOperands` puts them back, last
  first. So a program's handler can fix a reserved floating operand, or
  create the page that was missing, and continue.
- A **trap** (integer overflow, decimal overflow, divide by zero, a
  change-mode instruction) means it has: results stored, PC past it.
  Integer overflow traps only if `PSL<IV>` is set (a procedure's entry mask
  sets it with bit 14), and only for the instructions whose V means
  overflow, which the table marks (`TrapsOnOverflow`; `cpu/inttrap.go`).
  An integer divide by zero always traps.

`Engine.HandleFault` (`cpu/handlefault.go`) then does what the processor
does. It reads the exception's vector from the SCB at `SCBB + code`,
physically. Its bits 31:2 are the service routine's address, and its low
two bits say which stack: 0 the kernel stack (for a change-mode trap, the
stack of its mode, 4.6), unless the CPU is already on the interrupt stack,
where the event stays; 1 the interrupt stack, where an exception, though
not an interrupt, also raises IPL to 31.
Changing stacks never changes MAPEN: the interrupt stack is mapped like
the others (section 5.5). `HandleFault` clears T and TP in the new PSL,
switches stacks and modes, pushes the old PSL, the PC, and the
parameters, and jumps to the vector.

One vector value is govax's own. The microkernel fills most of the SCB's
exception vectors with `console$handler`, which is `FFFFFFFF`: "not
handled by VAX code". When `HandleFault` finds it, it offers the
exception to the program's VMS condition handlers through the
`cpu.ExceptionDispatcher` seam, which the Go side of VMS implements: it
builds the signal and mechanism arrays on the program's stack and starts
the search of its call frames, exactly where VMS's exception dispatcher
would (section 10). Only if the dispatcher can't take it (no program is
running, say) does the exception go back to the console, which reports it
and stops.

### 4.6 Changing mode

CHMK, CHME, CHMS, and CHMU are traps through their own SCB vectors, with
the instruction's operand (a code, conventionally the service's number) as
the parameter (`cpu/changemode.go`). The trap's mode is the instruction's
or the current one, whichever is more privileged, so a change-mode
instruction never moves outward: a CHMS from kernel mode stays in kernel
mode, on the kernel stack. One on the interrupt stack halts the processor. REI pops a PC and PSL and returns to
them, saving the old mode's stack pointer in its register and loading the
new mode's (`emulRei`, `cpu/call.go`). The previous-mode field of the PSL
is set as the architecture requires.

Since any code may execute REI, user mode included, REI is also a guard.
Before it changes anything it checks the PSL it popped against the one
the CPU has (`reiAllows`), and takes a reserved operand fault, with SP
and everything else as they were, if the new PSL would:

- move to a more privileged mode (REI only goes outward; inward takes
  CHMx, which goes only where the SCB's vectors say);
- raise IPL, or have an IPL above 0 outside kernel mode;
- set IS, the interrupt stack bit, when the CPU isn't on the interrupt
  stack now, or with IPL 0;
- record a previous mode more privileged than its current one;
- set a must-be-zero bit, or CM, compatibility mode, which govax doesn't
  implement.

So a user-mode program can't push a kernel-mode PSL and REI into kernel
mode. The microkernel's own REI into user mode at boot pushes a PSL with
both modes user, `^X03C00000`, for the same reason. `Engine.LoadContext`,
the Go scheduler's LDPCTX-and-REI (section 7), applies the same check to
the PSL in the process's PCB. Every change of mode empties the
translation buffer's notion of what the current mode may access
(`Memory.InvalidateProtection`), since the same page may be writable in
one mode and not in another.

VMS reaches its system services by CHMK and CHME. govax's don't: its
system service vector holds an XFC instead of a CHMK (section 10), and
the service runs in Go without the CPU changing mode at all. The
microkernel still installs a CHMK dispatcher for the single-user
console's own programs. It runs its routines (the console's I/O, a
halt, the end of govax) in kernel mode, on the caller's own argument
list, so a multiuser system keeps every process away from it: there a
CHMK or CHME, from any mode, leaves `SS$_ILLSER` in R0 and goes on, as
VMS answers a change-mode code that no service is behind (the
Internals book, 9.4.3; `Engine.changeModeIllser` in
`cpu/handlefault.go`). `$CMKRNL` and `$CMEXEC`, which call a program's own routine in an
inner mode, do change mode, but from Go: the service switches the CPU's
mode and stack itself, as REI would, and has the engine call the routine
there (`corevms/cmode.go`).

The other privileged instructions are here too: MTPR and MFPR
(`cpu/procreg.go`, with a table of which registers may be read and
written, and the side effects of writing one, such as TBIA flushing the
translation buffer or SIRR requesting a software interrupt), LDPCTX and
SVPCTX (`cpu/context.go`, a process's hardware context; section 7),
PROBER and PROBEW (which ask whether a mode could read or write an
address, without faulting: the less privileged of the mode operand and
PSL's previous mode, so that code in an inner mode checks its caller's
access), and HALT.

### 4.7 Fidelity: how govax knows

govax's instructions answer to three authorities, in order: what a real
VAX running VMS does, when that has been measured; DIGITAL's *VAX
Architecture Reference Manual*; and, where neither speaks, a reasonable
choice, written down. The C emulator govax was first ported from was the
starting point, not an authority: its fidelity was good but not perfect,
and where it disagreed with the manual, the finding went into
`docs/DEVIATIONS.md` and the manual's behavior into govax. That log
(and `docs/planning/DEVIATIONS-RESOLVED.md`, the entries since settled) is the record of
every place govax was found to differ from VAX/VMS, with the reason and
what was done.

The measurements come from *oracle tests*: a program run on a real VMS
system (OpenVMS V7.1 on the simh simulator's VAX 8600, a model with the
whole instruction set in its microcode), its output saved in the
repository, and a Go test that runs the same program on govax and
compares. For the instruction set:

- `testdata/insn35` is 567 cases of the floating, octaword, and packed
  decimal instructions, each one instruction run under a condition
  handler, recording the PSL, R0 to R11, the signal array if any, and the
  destination's bytes. `TestInsn35Oracle` (`internal/console`) holds every
  case to VMS's, field for field, but for the few fields it masks, each
  one of the differences listed below. The cases were chosen for the edges:
  rounding ties, the low bits of D_floating, reserved operands, overflow
  and underflow with and without their trap enables, invalid digits and
  signs, lengths 0 and 31.
- `testdata/lib53` runs 132 cases of LIBRTL's routines that are
  instructions (LIB$EMUL, LIB$INSQHI, LIB$MOVTC, ...), which govax writes
  with the CPU's own code, so they check it too.
- `testdata/trace73` checks the trace trap, and `testdata/tb70` the
  exceptions and traps as VMS reports them to a program.
- Beyond the probes, every program in the FORTRAN corpus and govax's run
  time library FTNRTL has been built by VMS's own MACRO and LINK and run
  there, giving govax's output (but for differences the tests list), and
  DUNGEON, a large FORTRAN game, plays a scripted game the same on both to
  the byte.

Below them are the `cpu` package's own unit tests, some seventy files,
which check instructions against the manual's descriptions, and the
table against its format lines.

What govax knowingly does differently:

- **`PSL<FPD>` isn't modeled.** The long instructions run whole or restart
  (section 4.3). EDITPC's aborts part way, which VMS reports with FPD set
  and its registers part way, report with neither.
- **CHMx skips two checks:** that it isn't executed on the interrupt
  stack, and that the new stack has room for the exception's frame.
- **No PDP-11 compatibility mode,** and no machine checks or power
  failures: govax's hardware doesn't fail.
- **One processor.** The interlocked instructions interlock nothing.
- **Choices where the manual says UNPREDICTABLE:** an octaword in R12 or
  above is a reserved addressing mode fault; DIVP's result with an
  invalid digit differs from the VAX 8600's.
- **The services aren't VAX code.** A program that traces itself through
  a system service or a LIBRTL routine sees govax's few stub
  instructions where VMS would show its own code (section 10).

## 5. Memory: layout, translation, and faults

This section is the VAX's memory as govax builds it: physical memory, the
page tables and how an address is translated through them, the caches
that make translation fast, the layout INITIALIZE/MEMORY gives the system
and the first process, and what happens when a page isn't there. VMS's
paging, which decides what happens to pages over time, is section 6. This
section is the mechanism it stands on, and, with paging off (the
default), the whole of memory management.

### 5.1 Physical memory

Physical memory is `vm.Memory`'s `ram`, a Go byte slice in which `ram[n]`
is physical address `n` (section 3.2). STARTUP.COM's `INIT/VAX` sizes it:
16384 pages, 8 MB, unless `vax.memory.size` says otherwise. A page of
physical memory is a *page frame*, or just a *frame*, named by its *page
frame number* (PFN): frame `n` is bytes `n*512` to `n*512+511`.

A `vm.FrameAllocator` hands frames out and takes them back
(`vm/frames.go`). With paging off it's a bitmap, one flag per frame,
handing out the lowest free frame; a frame given back is cleared at once,
so every frame handed out reads as zeros. With paging on it's VMS's PFN
database, which knows whose page each frame holds (section 6). Either way
frame 0 is never handed out: it's the first page of S0.

While MAPEN is 0, as it is from `INIT/VAX` until INITIALIZE/MEMORY turns
it on, there's no translation at all: every address is physical. Even with
mapping on, the processor reads a few structures by physical address, and
govax reads them the same way (`Memory.LoadPhysical` and
`StorePhysical`): the system page table (at SBR), the system control block
(at SCBB), and a process's hardware PCB (at PCBB).

Beside RAM are two more buffers, the console's ROM and NVRAM, each with a
physical base address beyond RAM's end. While the emulated hardware supports
ROM and NVRAM, there is currently no user-accessible mechanism for loading
these values into physical memory. Every physical access goes through `phys`
(`vm/memory.go`), which looks in RAM, then the ROM, then the NVRAM, and
reports a `*vm.PhysicalAddressError` for anything else. Nothing in govax's
VMS maps them.

### 5.2 Page table entries

A page table entry is a longword (`vm.PTE`, `vm/pte.go`):

```text
 31  30-27  26  25  24-23  22-21  20-0
  V  PROT   M   -   OWN    S      PFN
```

- **V**, valid: the page is in memory, in frame PFN. The rest of this
  list is about a valid PTE; an invalid one keeps PROT and OWN, and uses
  the other bits to say where the page is (section 5.7).
- **PROT**, the protection code: which access modes may read and write
  the page.
- **M**, modified: the hardware sets it on the first write to the page,
  so the operating system knows which pages must be written back.
- **OWN**, the owner: the access mode the page belongs to. The hardware
  ignores it; VMS's services check it, so that `$DELTVA` from user mode
  can't delete a page kernel mode made, say.
- **S**, two bits for the operating system's own use.
- **PFN**, the frame, 21 bits: up to a gigabyte of physical memory.

The protection code is four bits naming who may read and who may write.
Its names say it outright: `URKW` is "user read, kernel write". There are
fifteen:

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

Codes 2, 3, and 5 to 15 follow a formula: bits 3–2 are the least
privileged mode that may read, and bits 1–0, complemented, are how many
modes may write, counting out from kernel. (UW, code 4, is the exception,
in the place the formula would give a code that contradicted itself.) A
mode that may write may always read.
`Protection.allows` computes it, and the translation buffer keeps the
answer for every code and mode in a table (`protGrants`, `vm/tb.go`).

### 5.3 Translating an address

`Memory.Translate(cpu, addr, access)` (`vm/translate.go`) turns a virtual
address into a physical one for a read or a write in the CPU's current
mode, or fails with the fault the VAX would take. Here it is in order,
without the caches (section 5.4):

1. **Mapping off?** With MAPEN 0, the address is physical; return it.
2. **Split the address.** Bits 31–30 are the region, bits 29–9 the page
   number within it, bits 8–0 the byte within the page.
3. **Check the length.** Each region's length register bounds its page
   table. A P0 page must be below P0LR, and an S0 page below SLR. P1 grows
   down, so its table describes only its top pages, and P1LR is the
   lowest page it describes: a P1 page must be at or above P1LR. S1
   doesn't exist, and every S1 address fails this check. A failure is an
   access violation with the reason mask's *length* bit set.
4. **Find the PTE.** An S0 page's PTE is at `SBR + 4*page`, a physical
   address. A P0 page's is at `P0BR + 4*page`, but P0BR is an S0
   *virtual* address (the process page tables live in S0), so the PTE's
   own address must be translated first, through the system page table:
   the one recursion in the whole walk. P1 is the same, from P1BR, which
   is where P1's entry 0 *would* be; only the entries from P1LR up
   exist.
5. **Check the protection**, against the CPU's current mode, before the
   valid bit: an invalid PTE still has a protection, and when both checks
   would fail, the access violation takes precedence over the page fault.
6. **Valid?** If not, the page has to be brought in (section 5.7); if it
   can't be, the access is a *translation not valid* fault.
7. **Set M.** On a write to a page whose M is clear, set it in the PTE
   in memory.
8. **Answer:** `PFN*512 + offset`.

The recursion in step 4 is a read the processor makes on its own behalf,
and the VAX makes it as kernel mode, whatever mode the access is in (the
*VAX Architecture Reference Manual*: "fetch by system space translation
algorithm, including length and kernel mode access checks"). So a user
program's access to its own P0 goes through even when the page holding
its page table is one only kernel mode may read, as VMS's are; govax's
`translatePTE` makes the same kernel-mode read. If the PTE's own
reference fails (its S0 page is past SLR, no access even for kernel, or
not valid), the fault reports the original address, with the reason
mask's *PTE reference* bit set.

A walk through one, in process 1 after startup with paging off. A
user-mode program reads address `00000A10` for the first time (every
number hexadecimal):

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

A failed translation is a `*vm.TranslationFault`: its `Kind`
(`AccessViolation` for a length violation, `ProtectionViolation`,
`TranslationNotValid`), the address, and the reason mask (1 length
violation, 2 PTE reference, 4 a write). The CPU turns it into the VAX's
access violation (SCB offset `20`) or translation-not-valid fault (`24`),
with the mask and the address as its two parameters (section 4.5). govax's
VMS signals both to the program as `SS$_ACCVIO`, with the mask and the
address, as VMS does for a page that can't be made valid.

Not every reader of memory is an instruction, and `vm` has a door for
each kind:

| Method | For | How it differs |
| --- | --- | --- |
| `Translate`, `LoadLongword`, `StoreByte`, ... | instructions' operands, and Go code acting as the running process (a service reading its arguments) | the CPU's mode; the caches; an invalid page brought in |
| `ProbeTranslate` | Go code that mustn't grow the user stack: the debugger's reads, `$QIO`'s buffer checks | as `Translate`, without the stack expansion (section 6) |
| `ProbeAccess` | PROBER and PROBEW | reads the PTE's protection, and nothing more: an invalid page isn't brought in |
| `LookupPTE`, `StorePTE` | Go code that reads or changes a PTE: the services, the debugger's SHOW PAGE and SET PTE | the PTE itself, with no access check |
| `TranslateIn`, `LoadIn`, `StoreIn`, `LookupPTEIn`, `StorePTEIn` | Go code reaching a process that isn't running: a mailbox message copied into a waiting reader's buffer, an image put into a new process | another process's tables, named by a `vm.AddressSpace`; kernel mode; no caches |
| `LoadPhysical`, `StorePhysical` | the PCB, the SCB | no translation |

The console reads and writes memory in kernel mode, whatever mode the CPU
is in (`Machine.withKernelMode`, `machine/image.go`), which is how
EXAMINE, DEPOSIT, and the image loader reach pages a user program
couldn't.

An access that fits in one page is one translation. One that crosses a
page boundary, a longword at `000001FE` say, goes a byte at a time, each
byte translated on its own (`vm/storage.go`), so each page is checked.

### 5.4 Making it fast: the TB, the STC, and the fetch window

A walk is several memory reads, and nearly every instruction makes a
translation or three. Like the VAX, govax remembers recent answers. These
caches change only the speed: with them or without, every access gets
the same answer, as long as they're emptied whenever a PTE they might
hold changes.

**The translation buffer** (`vm/tb.go`) has 128 entries. A page's slot is
its region times 32 plus the low five bits of its page number, so each
region has 32 slots, and two pages with the same low bits take turns. An
entry holds the page number, the frame's address, the protection code,
the modify bit, and, worked out from the code, how much each of the four
modes may do. It hits when it holds the page and its grant for the
current mode lets the access through. One exception: a write to a page
whose M is still clear misses, so that the walk sets M in the PTE. The
entries are emptied by MTPR to TBIA (all of them) and TBIS (one), by
`StorePTE` for the page it changes, and at a process switch, which empties
only the P0 and P1 slots: S0 is the same in every process. A nonzero TBDR,
the TB disable register, stops lookups, though the walk still fills
entries.

**The sequential translation cache** (the STC) is a single slot in front
of the TB: the last page translated, and what the current mode may do
with it. Most accesses are to the page the last one used, and the STC
answers those with one comparison. It's emptied with the TB, at every
fault, and at every change of mode (`Memory.InvalidateProtection`, from
REI, CHMx, exception and interrupt delivery, and AST delivery). The
kernel-mode read of a process PTE (section 5.3) leaves it alone, since
what it holds is for the current mode.

**The instruction-fetch window** (`vm/fetch.go`) is a third, for the
instruction stream alone: one page of code, translated once, which the
decoder reads straight out of RAM until PC leaves the page. Data accesses
can't evict it. It's emptied with the STC, and before each instruction if
MAPEN or the mode isn't what it was when the window was filled
(`SyncFetchWindow`). It holds a physical address, not a copy, so code that
writes into itself is seen at once.

The debugger's SHOW TB shows the TB's entries and how often each cache
hit.

### 5.5 The layout INITIALIZE/MEMORY builds

`INITIALIZE/MEMORY` (still `VMInit` in the code, `machine/vminit.go`) makes
memory a VMS system's. STARTUP.COM runs it with paging off as

```text
$ initialize/memory /p0=16384 /p1=8192 /s0=8192 /ksp=20 /esp=8 /ssp=8 /isp=4
```

after `INIT/VAX` has made 8 MB of memory. It starts from scratch: a new
`vm.Memory` (so physical memory is all zeros), a new engine, a new
`corevms.System`, and the other processes ended. Then, with MAPEN still 0,
it builds the system page table, S0 page `n` mapping frame `n` for every
page of S0, each `URKW`. S0 is then the whole of physical memory, in
order, and anything the processor reads by physical address (the system
page table, the SCB) is at the same offset in S0. With paging off S0
therefore can't be bigger than physical memory. Then it lays out the rest
of S0 from its first page, sets the registers, and turns MAPEN on. The
result, from STARTUP.COM's sizes:

| S0 addresses | Pages | Protection | What |
| --- | --- | --- | --- |
| `80000000`–`80000BFF` | 6 | URKW | VMS V1's system service vector: a stub per service that jumps to its entry in the P1 vector, for images linked before VMS V4 (section 10) |
| `80000C00`–`80008BFF` | 64 | URKW | the system page table: SBR `00000C00`, SLR `2000` |
| `80008C00`–`80018BFF` | 128 | URKW | process 1's P0 page table: P0BR `80008C00`, P0LR `4000` |
| `80018C00`–`80020BFF` | 64 | URKW | process 1's P1 page table: P1BR `7F820C00`, P1LR `1FE000` |
| `80020C00`–`800233FF` | 20 | URKW | the kernel stack: KSP `800233FC` |
| `80023400`–`800235FF` | 1 | NA | a guard page |
| `80023600`–`800245FF` | 8 | EW | the executive stack: ESP `800245FC` |
| `80024600`–`800247FF` | 1 | NA | a guard page |
| `80024800`–`800257FF` | 8 | SW | the supervisor stack: SSP `800257FC` |
| `80025800`–`80025FFF` | 4 | URKW | the interrupt stack: ISP `80025FFC` |
| `80026000`–`800261FF` | 1 | URKW | `CONSOLE$SCRATCH`, where RUN builds the procedure that starts an image (section 11) |
| `80026200`–`800263FF` | 1 | URKW | the first page of shim stubs (section 10) |
| `80026400`–`800265FF` | 1 | URKW | the system control block: SCBB `00026400` |
| `80026600`–`800275FF` | 8 | UW | the string pool: string literals the console and debugger turn into descriptors (KW, cleared and unused, in a multiuser system) |
| `80027600`–`800289FF` | 10 | URKW | the microkernel, which STARTUP.COM's ASM puts here |
| `80028A00`–`803FFFFF` | 7867 | URKW | the S0 pool |

A stack grows down, so each stack pointer starts at its region's last
longword, and a guard page below the executive and supervisor stacks makes
an overflow fault rather than write over what's below. ISP, like the
others, is an S0 virtual address: the interrupt stack is mapped as every
other stack is, and taking it doesn't change MAPEN.

The S0 pool (`corevms/s0pool.go`) is where every later process's
system-space structures come from: its page tables, its kernel,
executive, and supervisor stacks, and a page for its hardware PCB. An
allocation is a run of whole pages, first fit from the pool's bottom,
recorded with the process it belongs to and what it's for, so that SHOW
MEMORY can list them and a process's deletion can give them all back. A
run handed out is cleared, and its pages' protection set back to URKW, so
that a stack's guard page doesn't follow its page to the next owner. At these sizes a
process needs 215 pages (a 192-page table area, 22 stack pages, and the
PCB's), so 36 processes fit beside process 1. The microkernel's own pages
are claimed from the pool's bottom as ASM deposits them (`ClaimS0`).

With paging on, INITIALIZE/MEMORY's regions cost virtual space, not
frames, and it sizes them for processes (`P0` 19456, `P1` 5120, `S0`
16384 pages, unless the configuration says otherwise): only its own
layout's pages get frames, and an S0 pool page has none (its PTE all
zeros, no access) until the pool hands it out. Section 6 has the rest.

Where govax's layout differs from VMS's, it's for the sake of a machine
that is also a console:

- VMS keeps each process's kernel, executive, and supervisor stacks in its
  P1 space. govax keeps process 1's where INITIALIZE/MEMORY lays them out
  and every other process's in the S0 pool, mapped always, so a stack
  never faults.
- Process 1's kernel stack is URKW, where VMS's is kernel-only. When the
  console CALLs code in kernel mode, it builds the call frame on the
  kernel stack, and code that drops to user mode with REI, as many of
  govax's test programs do, reads that frame with its last RET. (RUN,
  after the microkernel's initialization, is in user mode, and builds its
  frame on the user stack; section 11.10.) Every other process's kernel
  stack is kernel-only (KW), as VMS's is (`corevms/stacks.go`). S0 is
  shared by every process, so a kernel stack user mode could read would
  show one process's kernel frames to every other, and no other process
  needs to read its own: each image starts from its user stack.
- There's no guard page below the kernel and interrupt stacks.
- S0 holds console structures VMS doesn't have: the scratch page, the
  shim pages, the string pool. A multiuser system closes the string
  pool once process 1 is the job controller (`machine/stringpool.go`):
  every process would share it, so its pages are cleared and made
  kernel-only, and a quoted string in an expression is refused
  (`CLI_POOLCLOSED`).
- Most of S0 is readable from user mode, where VMS keeps much of it
  kernel-only: user-mode code runs the system service vectors, the shim
  and CLI stubs there, and a VAX's instruction fetch is a read. What
  holds one process's own state is closed to user mode: its hardware PCB
  and kernel stack are kernel-only, and its executive and supervisor
  stacks are EW and SW. Process 1's kernel stack is the exception above.

### 5.6 Process space: P0 and P1

Process 1's P0 and P1 page tables are the ones INITIALIZE/MEMORY built.
Every other process gets a *table area* from the S0 pool
(`System.BuildAddressSpace`, `corevms/addrspace.go`), laid out as VMS lays
out its own: P0's table at the area's bottom, growing up, and P1's at its
top, growing down, so that either region may grow into the room between
them (with paging on; with it off, each region keeps the size it was made
with).

Every page of a new process starts as `ProcessPTE` makes it: invalid,
with a frame of 0 (demand zero, section 5.7), UW, and owned by user mode.
P0's page 0 is the exception: no access, and owned by kernel mode, so that
a program following a null pointer faults rather than reading whatever is
at address 0.

P1, from STARTUP.COM's sizes, with paging off:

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

The system service vector is the one piece of P1 every process shares.
The microkernel's `.P1VECTOR` directive writes, at each service's fixed
VMS address, a tiny procedure: an entry mask of 0, `XFC #^X7A`, and RET
(section 10). Those pages are deposited once, in process 1, and every
later process's P1 maps the same frames (`ShareP1`, `mapShared`), so a
service called from any process runs the same three instructions. In
every process they're URKW and owned by kernel mode, as VMS maps its P1
system service vectors (*VAX/VMS Internals and Data Structures*, Table
26-4b), so no user-mode program can change them or delete them. With
paging on they're system pages, never paged.

VMS's P1 holds much more: the inner-mode stacks, the image I/O segment,
the command language interpreter's data, the channel table, the
per-process common area. In govax those are in S0 (the stacks) or in Go
(channels, RMS's internal structures, DCL), and a program can't tell, so
long as it reaches them through the services, as a VMS program must.

### 5.7 When a page isn't valid: the pager hook

When a translation finds a valid bit clear (after the protection check,
which an invalid PTE still answers), the page has to be brought in. The
invalid PTE says where it is, in one of the forms *VAX/VMS Internals and
Data Structures* gives (14.1.1), told apart by two bits, bit 26 (TYP0,
the modify bit's place) and bit 22 (TYP1, one of the software bits):

| TYP1 | TYP0 | Bits 21–0 | The page is |
| --- | --- | --- | --- |
| 0 | 0 | frame 0 | demand zero: its first touch gives it a frame of zeros |
| 0 | 0 | a frame | in transition: out of the working set, but still in that frame (paging on only) |
| 0 | 1 | a process section table index | a page of a section of a file this process mapped: the index names the file and block |
| 1 | 0 | a global page table index | a page of a global section, shared with other processes |
| 1 | 1 | a page file block | in the page file, at that block (paging on only) |

`vm/pager.go` reads and makes each form (`SectionPTE`, `GlobalPTE`,
`PageFilePTE`, `TransitionPTE`, `ValidPTE`, and the tests `SectionIndex`,
`GlobalIndex`, ...).

The hardware's part ends at the fault; what a page fault *does* is the
operating system's. In govax it's the `vm.Pager` seam (section 2.5):

```go
type Pager interface {
    // PageIn returns the PTE the faulting page should now have, valid
    // and pointing at a frame holding the page's contents, or false if
    // it can't be brought in (the access then faults).
    PageIn(f PageFault) (PTE, bool)
}
```

`Memory.pageIn` hands the fault to the installed pager, and writes the
PTE it returns back to the page table before the translation goes on. So
the instruction that touched the page never sees a fault: the page is
brought in between the walk's step 6 and step 7, and the access completes
as if the page had always been there. A real VAX takes the fault, VMS's
pager runs, and the instruction runs again; govax does the same work
without the round trip, since its pager is Go code that needs no
instructions to run. (A page the pager can't bring in, a section page it
can't read, say, is a real translation-not-valid fault.)

The pager is `corevms.System`, installed by each new `System`
(`corevms/system.go`); its `PageIn` is in `corevms/filesec.go`. With
paging off it does three things, by the PTE's form:

- **Demand zero:** take a free frame (which reads as zeros) and make the
  PTE valid with it. With paging off any invalid PTE that isn't a
  section's or a global page's is taken as demand zero.
- **A private section page:** read the page's block of its file into a
  new frame. `$CRMPSC` of a file opened with RMS's user file open leaves
  each page's PTE in the section form, pointing at an entry of the
  process's section table (the file, its first block, the first page);
  the first touch reads the block. A modified page is written back when
  it's unmapped or by `$UPDSEC`.
- **A global page:** find the section's page in the global page table,
  reading it from the section's file the first time any process touches
  it (or giving it zeros, for a section in the page file); after that
  every process mapping the section shares the frame.

Once in, with paging off, a page stays until it's deleted: nothing takes
it away. With paging on the pager does a great deal more (working sets,
soft faults, the page file, read clustering), and section 6 is about that.
Without a pager at all, as in `vm`'s own tests, `validatePage` treats every
invalid page as demand zero.

One more hook sits beside the pager: the *stack expander*
(`SetStackExpander`). A user-mode access just below P1's low end, a
stack growing past its pages, is a length violation, unless the expander
lowers P1LR to cover it first. That's paging's created address space,
section 6.

### 5.8 What's VMS's and what isn't

The hardware here is the VAX's: the PTE, the protection codes, the
translation walk and its order of checks, the faults and their
parameters, the TB's invalidation by TBIA, TBIS, and process switch. The
system above it is shaped like VMS's but simpler, and these are the
differences a program could notice:

- **No S1 region.** No VAX used it either.
- **The inner-mode stacks are in S0, not P1** (section 5.5). Process 1's
  are where INITIALIZE/MEMORY lays them out, and every other process's
  are a run of S0 pool pages, which get their frames when the process is
  made. Either way they never fault, with paging on or off. P1 holds the
  user stack, the system service vector, and what a program maps there
  (section 5.6).
- **Process 1's kernel stack is readable from user mode** (URKW), for
  the console's CALL frame (section 5.5). Every other process's is
  kernel-only, as on VMS. In a multiuser system process 1 is the job
  controller, and each user's session is a process of its own.
- **No guard page below the kernel and interrupt stacks.** An overflow of
  either writes over the pages below it. The executive and supervisor
  stacks have guard pages, so their overflow faults.
- **Most of S0 is readable from user mode**, where VMS keeps much of it
  kernel-only, since user-mode code runs the system service vectors and
  stubs there. A process's hardware PCB and privileged stacks are not,
  but for process 1's kernel stack (section 5.5).
- **S0 holds the console's own pages**: VMS V1's system service vector
  at its start, the scratch page, the shim pages, and the string pool,
  which a multiuser system closes.
- **A page fault completes the access** rather than restarting the
  instruction (section 5.7). A program can't see the difference, unless
  it counts faults: those are counted as VMS counts them, by the pager.
- **The caches are govax's sizes.** A real VAX's TB size varies by model;
  only a program timing itself could tell.

## 6. VMS paging

Section 5 ended with a page brought in on its first touch and kept until
it's deleted. That's all memory management needs while every process's
pages fit in physical memory, and it's how govax runs by default. VMS
does more: it gives each process a *working set*, a limited number of
pages it may hold in memory at once, and when a process touches a page
past that limit, VMS takes another of its pages away, keeping its
contents somewhere they can be fetched back from. So a program can use
more memory than its share of the machine, and many programs can share a
small one. This section is that machinery as govax builds it, from
*VAX/VMS Internals and Data Structures* (chapters 14 to 17, cited here as
"the book"), and checked against a VMS 7.1 VAX where a probe could show
the answer.

All of it is under one switch, and the subsections follow a page's life:
the record kept for each frame (6.2), the working set it lives in (6.3),
the fault that brings it in and the step that takes it out (6.4), the
writer that saves its contents and the file it saves them in (6.5), the
reclaimer that keeps frames free (6.6) and the quota that bounds the
file's use (6.7). Then the larger structures built on these: global
sections (6.8), reading several pages at once (6.9), images mapped rather
than copied (6.10), and address space that exists only where it's been
created (6.11). The last subsection lists what govax leaves out.

### 6.1 The switch

`vax.sysgen.paging.enable` turns paging on; it's off unless set.
INITIALIZE/MEMORY reads it (or its `/PAGING` and `/NOPAGING` override it),
and the choice lasts until the next INITIALIZE/MEMORY. With paging off
nothing in this section happens, and everything a program sees is section
5's. With paging on:

| | Paging off | Paging on |
| --- | --- | --- |
| Frames | a bitmap, lowest free first, cleared when freed | the PFN database: free and modified lists, each frame's owner and backing store (6.2) |
| A process's pages in memory | every valid page, until deleted | its working set, at most its limit (6.3) |
| Invalid PTE forms | demand zero, section, global | those, and transition and page file (5.7) |
| Modified pages | written back only when unmapped or by `$UPDSEC` | written by the modified page writer, to their files or the page file (6.5) |
| Running an image | copied into P0 | mapped: read page by page as it's touched (6.10) |
| P0LR and P1LR | the tables' full lengths, fixed | the pages that exist; services lengthen and shorten them (6.11) |
| INITIALIZE/MEMORY's regions | S0 fits in physical memory, every S0 page mapped | sized for processes; only its own layout's S0 pages have frames |

Paging's tuning comes from VMS's SYSGEN parameters. govax has no SYSGEN
command: each parameter is a configuration key named for it in lowercase
(`internal/machine/sysgen.go` reads them into a `corevms.Sysgen`, which
each new `System` gets with `SetSysgen`):

| Key `vax.sysgen.` | Default | What it governs |
| --- | --- | --- |
| `minwscnt` | 20 | the smallest working set limit (6.3) |
| `pql_dwsdefault`, `pql_dwsquota`, `pql_dwsextent` | 294, 588, 16400 | a created process's working set default limit, quota, and extent when its quota list names none; set, they're laid over process 1's account values too (512, 1024, 16400) |
| `pql_dpgflquota` | 16400 | the same for a job's paging file quota (process 1's account: 40960) (6.7) |
| `growlim` | 63 | past its quota, a working set grows only while more frames than this are free (6.3) |
| `tbskipwsl` | 8 | how many pages still in the TB replacement passes over (6.3) |
| `freelim`, `freegoal` | 32, 200 | the reclaimer wakes below the first and works up to the second (6.6) |
| `mpw_hilimit`, `mpw_lolimit` | 500, 32 | the modified page writer's thresholds (6.5) |
| `mpw_wrtcluster` | 120 | the most pages the writer writes at once (6.5) |
| `paging.file`, `paging.size`, `paging.defer` | the system volume's, 32768, false | the page file: its name, its size in blocks, and whether to wait for the first need to open it (6.5) |
| `gblsections`, `gblpages`, `gblpagfil` | 128, 4096, 4096 | the global section limits (6.8) |
| `pfcdefault` | 32 | how many pages a hard fault reads at once (6.9) |
| `virtualpagecnt` | P0 plus P1's sizes | a new process's P0 and P1 pages together (6.11) |

`paging.enable`, `paging.file`, `paging.size`, and `paging.defer` are
govax's own; VMS has no parameter for them. A `corevms.Sysgen`'s values
that start a process off (its working set sizes, its job's quota) are
copied into the process when it's made, so SET WORKING_SET changes one
process only.

One choice runs through all of it: govax's paging is **synchronous**. On
VMS a page read or write is an I/O request, and the faulting process
waits for it in the scheduler (the PFW state, "page fault wait"); the
modified page writer and the swapper are processes of their own. In govax
every page read and write completes inside the operation that needs it,
and the writer and the reclaimer are Go routines called at the right
moment. No process ever waits for paging, and nothing a program can see
depends on how long a disk takes.

### 6.2 The PFN database

VMS keeps a record for every frame of physical memory, indexed by its
frame number: the *PFN database* (the book's 14.2). govax's is
`paging.Database` (`internal/paging/database.go`), and with paging on it
is the frame allocator section 5.1 mentioned (`vm/frames.go`'s
`pagingFrames`). It's kept entirely in Go: VMS's lives in system memory,
but nothing a VAX program can do depends on its layout, so govax's is a
slice of records. Each record, a `paging.Entry`, says:

- **State**: `Active` (in use), `Free` (on the free page list), or
  `Modified` (on the modified page list).
- **Type**: a `ProcessPage` (a page of some process's P0 or P1), a
  `GlobalPage` (a global section's page, 6.8), or a `SystemPage` (one
  that's never paged).
- **Owner**, while the frame is *tied* to a virtual page: which page.
  For a process page, the process's PID and the page's address; for a
  global page, the section's serial number and the page's offset in it.
  No two frames of one type have the same owner.
- **Backing**: where the page's contents come from and go back to. Its
  `Kind` is `NoBacking`, `PageFile` (with a block, or 0 for "not
  written yet"), `SectionFile` (a process section table index and the
  file's block), or `GlobalSection` (a global page table index).
- **RefCount**, how many reasons there are to keep the frame active (a
  working set holding the page is one), and for a global page
  **ShareCount**, how many process PTEs are valid on it.
- **SavedModify**: the frame's contents differ from its backing store.
  The modify bit lives in each PTE, and a frame's PTE can come and go;
  the saved bit collects it, so the frame knows it must be written.

The two lists thread through the database (VMS's FLINK and BLINK arrays,
here two slices), so a frame can leave from the middle of a list in
constant time. A frame's life is five moves, each a method:

| Move | From | To | When |
| --- | --- | --- | --- |
| `Allocate` | the free list's head | active | a page needs a frame (only the free list gives frames: a modified one must be written first) |
| `Release` | active | the modified list's tail if its saved modify bit is set, else the free list's tail | the last reason to keep it goes, as when its page leaves a working set |
| `Reclaim` | either list | active | its page, in transition, is touched again: a soft fault, no I/O |
| `Cleaned` | the modified list | the free list's tail | the writer has written it |
| `Delete` | active, or either list | the free list's head | its page is deleted |

A frame `Release` sends to a list *keeps its contents and its tie*, and
a process page's PTE takes the transition form (5.7), naming the frame
(a global page's is different, 6.8). Only
`Delete` unties a frame, and puts it at the head, to be used first, since
nothing will ever fault it back.

So a frame released waits on the free list as long as it can, behind
every frame released before it, and the page it holds can be faulted back
cheaply all that time. When `Allocate` finally reuses it, the frame is
still tied to its old page, and that page's PTE must stop naming it. The
database can't do that itself (it knows no PTEs), so it calls a
`TieBreaker`, which is `corevms.System.BreakTie`
(`corevms/workingset.go`): it gives the old page's PTE the form that says
where the page's contents are now (`backingPTE`), a section table index,
a global page table index, or a page file block, so that the page's next
touch reads it back. A frame is cleared as it's handed out, unless the
caller fills it (`vm.FrameClaim.Fill`, for a page read from a file), since
on these lists frames keep their contents.

Every frame is claimed with a `vm.FrameClaim` saying whose page it is
(`corevms/frames.go`). Frames that are never paged are system pages, tied
to nothing: the S0 pages INITIALIZE/MEMORY lays out (`Reserve`, frame
`n` for S0 page `n`), the S0 pool's pages as the pool hands them out, the
pages of every process's page tables, and the frames of the P1 system
service vector, which every process maps (`MakeSystem` turns them into
system pages once process 1 has made them). So page tables never fault:
6.12 says how that differs from VMS.

`Database.Check` verifies the database's rules (each list's links agree
both ways, each frame is in exactly one place, no two tied frames share
an owner, the counts match), and the tests run it after every operation.

### 6.3 Working sets

A process's working set is the pages it holds valid in its page tables.
VMS keeps it as a list, the *working set list*, whose length is the
*working set limit*; govax's is `paging.WorkingSet`
(`internal/paging/workingset.go`), one per process, made at its first
use (`Environment.WorkingSet`, `corevms/workingset.go`). Each entry names
a page by its address and says whether it's a global page; the list
holds no frames or PTEs.

The list has two parts:

```text
  entries 0 .. dyn-1      locked pages ($LKWSET, $LCKPAG): never replaced
  entries dyn .. end      the dynamic part, a circular buffer
                          next = the entry filled most recently
                          next+1 (wrapping to dyn) = the oldest page
```

When a fault brings a page in, the pager calls `WorkingSet.Add` first.
If the list has an available entry the page may take, it takes it; if
not, the list *replaces* a page, which then leaves the working set. The
rules are the book's (15.4), "modified first-in, first-out", and `Add`
applies them in order, scanning from the oldest entry:

1. **Growth.** An available entry takes the page only if the set holds
   fewer pages than its limit and either it's below its *quota* or the
   free list holds more than GROWLIM frames. So a process grows past its
   quota toward its limit only while memory is plentiful.
2. **Pages the instruction is using are passed over** (below).
3. **Pages still in the translation buffer are passed over**, up to
   TBSKIPWSL of them: a page the TB still holds was used recently, and is
   worth keeping. Only for the process the CPU is running; the TB holds
   no one else's pages.
4. The first entry not passed over is reused, its page removed.

Three sizes bound the list (`paging.Bounds`): the **quota**, WSQUOTA,
above which growth needs free memory; the **extent**, WSEXTENT, the
largest the limit may be; and the **minimum**, MINWSCNT, the fewest
unlocked entries it keeps. The limit itself starts at WSDEFAULT.
`$ADJWSL` moves it within those bounds (`setWorkingSetLimit`,
which calls `WorkingSet.Resize`: a smaller limit removes the oldest pages
over it), image exit puts it back (`resetWorkingSet`, the book's
MMG$IMGRESET), and DCL's SET WORKING_SET sets the default, quota, and
extent within what the process is authorized (`setworkingset.go`).
`$LKWSET` and `$LCKPAG` move a page into the locked part (`Lock`, which
fails with `SS$_LKWSETFUL` if fewer than MINWSCNT unlocked entries would
be left), `$ULWSET` and `$ULKPAG` move it back, and `$PURGWS` removes a
range of pages (`RemoveRange`), all in `corevms/pageprot.go`.

**Instruction safety.** One VAX instruction can touch several pages: a
MOVC3 has a source and a destination, and a service written in Go may
translate an address, translate another, then copy between them. If the
second translation's fault took away the first page's frame, the copy
would go through a physical address that now holds another page. So `vm`
remembers which frames have been translated since the current
instruction began (`Memory.TranslatedThisInstruction`, a generation
number per frame that `BeginInstruction` moves on), and the working set
passes over such pages (`wsProtected`). If every page is in use that
way, as when the image activator touches a hundred pages in one call,
the list grows past its limit rather than replace one
(`WorkingSet.Over`), and comes back down at the next instruction
boundary: `enterWorkingSet` asks `Memory.AtNextInstruction` to call
`System.atInstructionBoundary`, which trims each such list
(`trimWorkingSets`).

### 6.4 A fault and an eviction

The pager is still `System.PageIn` (`corevms/filesec.go`), the `vm.Pager`
of section 5.7, and its order matters:

1. **Enter the working set** (`enterWorkingSet`). If the list is full, a
   page leaves it now (`evictPage`, below), before a frame is taken, as
   VMS's pager makes room first: a clean page leaving gives its frame to
   the free list, where the faulting page may take it.
2. **Resolve the fault** by the PTE's form (`resolveFault`):
   - **transition**: a *soft fault* (`softFault`). The frame is still
     tied to this page, on the free or modified list; `Reclaim` takes it
     back. No I/O.
   - **global page table index**: the section's page (6.8).
   - **process section table index**: read the block from the section's
     file into a new frame, its backing store that block. A
     copy-on-reference section's page instead becomes the process's own
     from this read: its backing store is the page file, and its saved
     modify bit is set, since its contents now exist only in memory.
   - **page file block** (not 0): a hard fault that reads the block back.
   - otherwise **demand zero**: a frame of zeros, backed by the page file
     and *effectively modified* (`effectivelyModified`), so that whenever
     it leaves the working set it goes to the modified list, to be saved.
3. **Count it** (`countFault`): in the process's `Faults`, by kind (free
   list, modified list, global valid, demand zero, read), and in
   `JPI$_PAGEFLTS`'s total, and in the system's `PageCounts`.
4. **On a hard fault, read the neighbors too** (`readCluster`, 6.9).

A fault the pager can't resolve (no frame free, a file that can't be
read) takes the page back out of the working set and is a real
translation-not-valid fault; the first such fault with no frame left
tells the console `%GOVAX-F-MEMEXHAUST`, with why the modified pages
couldn't make room (`noteFault`).

**Eviction** (`evictPage`) is a page leaving the working set while its
process keeps it. Its PTE becomes the transition form, keeping the frame
number, which also empties the page's TB entry; then
`Database.Release`, with the PTE's modify bit, sends the frame to a list.
A frame sent to the modified list may make three more things happen: a
page file block the page held goes back, since the block no longer
matches (`forgetPageFileBlock`); a read-only image page the debugger
wrote takes the page file as its backing store, so the change isn't lost
(`leaveReadOnlySection`); and the modified page writer may wake (6.5). A
global page leaves differently (6.8).

Here is one page's life, measured on govax with paging on and small
settings so that everything happens soon: a working set limit of 30,
MPW_HILIMIT 10, MPW_LOLIMIT 2, MPW_WRTCLUSTER 16, a 1000-block page file.
A program has an 80-page array in a demand-zero psect, at `00000200`; it
writes the first page, then the other 79, then reads the first page back
(every number hexadecimal):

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

Had the program touched the page between "79 pages later" and the
frame's reuse, the fault would have been soft: frame FD back off the
free list, no read. And the read back is clean: if the page leaves the
working set unmodified, its frame goes to the free list, since block 9
still holds its contents.

### 6.5 The modified page writer and the page file

A frame on the modified list can't be reused until it's written. VMS's
*modified page writer* writes them (the book's 15.5.2); govax's is
`corevms/mpw.go`. It wakes when the list holds more than MPW_HILIMIT
frames (`wakeModifiedPageWriter`, called by `evictPage` and the global
page's equivalent) and writes, oldest first, down to a cluster below
MPW_HILIMIT, never below MPW_LOLIMIT (`mpwGoal`). That stopping point is
VMS 7.1's as a probe measured it (`testdata/pg64`): the book and the
SYSGEN manual say the writer writes down to MPW_LOLIMIT, but the VAX
stopped one cluster below where it woke. Writing for the reclaimer (6.6)
goes down to MPW_LOLIMIT. Each frame written moves to the free list
(`Cleaned`), still holding its page.

Where a frame goes depends on its backing store:

- a **writable private file section**'s page (`$CRMPSC` with `SEC$M_WRT`,
  not copy-on-reference): back to its block of the file
  (`writeSectionCluster`);
- a **writable global file section**'s page: back to its block of the
  section's file (`writeGlobalCluster`);
- **everything else**, a demand-zero page, a private copy of a
  copy-on-reference page, a page-file section's page: to the **page
  file**, to a block allocated as it's written (`writePageFileCluster`).
  The block becomes the frame's backing store, and the PTE's when the
  frame is reused.

**Clusters.** One write takes up to MPW_WRTCLUSTER pages (the book's
15.5.2.2): a frame from the list, with its neighbors in the process's page
table, first below it, then above, as long as each is in transition in a
frame waiting on the modified list bound for the same place (a
*minicluster*, `miniCluster`). For the page file the writer first
allocates a run of blocks and fills it with as many miniclusters as fit,
taking each next one from the next frame on the list; blocks left over go
back.

**The page file** (`corevms/pagefile.go`) is a file of
`vax.sysgen.paging.size` blocks, one page per block: the file
`vax.sysgen.paging.file` names, on a mounted volume or the host, or with
none named the system volume's `[SYSTEM.SYSEXE]PAGEFILE.SYS`, VMS's
`SYS$SYSTEM:PAGEFILE.SYS` (`pageFileName`). As on VMS it's installed when
the system starts (`InstallPageFile`, which the console calls once
STARTUP.COM has run): created if missing, made the configured size if it
isn't, and held so no one else may read or write it, which also keeps its
volume from being dismounted. With `paging.defer` it's opened instead at
the writer's first need. Either way it's opened only at an instruction
boundary (`openWantedPageFile`), never inside a fault: creating a file
changes a volume's bitmap and directory, which an RMS service the fault
interrupted may be changing too. Its blocks are read and written straight
through the volume (`rms.PageFileStore`), never through RMS's record
layer, and never extend the file, so that a page fault in the middle of
an RMS call can use it.

Which blocks are in use is `paging.PageFileMap`
(`internal/paging/pagefile.go`), a bitmap kept in Go and empty each
session, with the book's allocation rule (14.5): the writer asks for a run
of contiguous blocks, at most the current *allocation size* (MPW_WRTCLUSTER
to begin with); the map takes the first free run that long from the
file's start, and when there's none, drops the size by 16 and looks again;
at 16 it takes the first free run however short. Freeing blocks that
leave a run long enough grows the size back by 8. When the file first
passes 65% and 90% full the console is told, `%SYSTEM-W-PAGEFRAG` and
`%SYSTEM-W-PAGECRIT`, as VMS tells the operator.

A page's block goes back when the page is deleted (`releasePageFileBlock`,
from `releasePTE`) or when it's written again after being read back
(`forgetPageFileBlock`, 6.4).

A page bound for the page file when there is none, or when it's full,
stays on the modified list until it's faulted back or deleted. VMS's
writer would wait for space; govax's tells the console once
(`%GOVAX-W-PAGEFILEFULL`) and remembers how many frames it couldn't write
(`mpwStuck`), so that it wakes again only when the list is that much past
MPW_HILIMIT, rather than walking the list in vain at every eviction.

### 6.6 The reclaimer

Every new page takes a frame from the free list, and pages leaving
working sets give frames back only when their contents are safe. If
processes keep their pages, the list runs down. On VMS the swapper
watches it: when the pager leaves fewer than FREELIM frames free, the
swapper wakes and works to bring the list back to FREEGOAL (the book's
17.1.1). govax's *reclaimer* (`corevms/reclaim.go`) does two of the
swapper's four things:

1. write modified pages down to MPW_LOLIMIT, so their frames move to the
   free list (`reclaimWrite`);
2. trim working sets: each process whose set holds more pages than its
   quota, which it grew past while memory was plentiful, loses its oldest
   pages down to the quota (`trimToQuota`, `WorkingSet.Shrink`), in the
   order of the book's selection table: suspended processes first, then
   those waiting for an event flag or hibernating, the computable ones
   last, and the process the CPU is running last of all
   (`reclaimOrder`);

then writes again, stopping whenever the free list reaches FREEGOAL. The
other two, outswapping process headers and whole processes, need a
swapper govax doesn't have.

The frame allocator wakes it (`vm.Memory.SetFreeLimit`): an allocation
that leaves fewer than FREELIM frames free calls `wakeReclaimer`, as does
a soft fault that takes a frame off the free list. It doesn't run there,
in the middle of a fault, but at the next instruction boundary, through
`Memory.AtNextInstruction`, where nothing is half-translated. One routine
serves the boundary for everything the pager defers:
`atInstructionBoundary` trims working sets left over their limits, opens
a wanted page file, and runs the reclaimer if the free list is low.

### 6.7 The paging file quota

A page whose contents may one day have to go to the page file (a
demand-zero page, a private copy of a copy-on-reference page) is charged
against its job's PGFLQUOTA when it's *created*, not when it's touched
(the book's 16.2.1.1), and the charge is given back when it's deleted
(`corevms/pgflquota.go`). The quota is pooled: every process of a job
draws on one count, `$GETJPI`'s `JPI$_PAGFILCNT` being what's left. A
service that creates pages (`$CRETVA`, `$EXPREG`, the heap's growth of
P0) creates them one at a time, charging each, and stops with
`SS$_EXQUOTA` when the quota runs out, keeping the pages before it. A
copy-on-reference section's pages are charged when they're mapped, an
image's writable and demand-zero sections and its user stack when it's
activated (6.10). Since every page that can hold contents only memory
holds is made one of these ways, a fault never charges.

govax keeps each process's charged pages as a set by address, so no page
is charged twice, and the job's total (`Job.PageFileCharged`). Image
rundown and `$DELTVA` refund through `releasePTE`, a process's deletion
refunds the rest (`refundAllPageFile`), and the most a process has had
charged is its peak, LOGOUT/FULL's "Peak page file size". With paging
off, nothing is charged.

### 6.8 Global sections under the pager

A global section is pages several processes map together (section 7 has
the services). With paging on, a page of a global file section, or of a
page-file section, is in one of three states, which the section's entry
in govax's global page table records (`corevms/globalpages.go`; the
book's 14.3.3):

- **valid**, in one or more processes' working sets: its frame is
  active, its share count the number of process PTEs valid on it;
- **in transition**: no working set holds it, but its frame is on the
  free or modified list, tied to the *global* page;
- **out**: no frame. Its contents are in its block of the section's file,
  or for a page-file section in a page file block, or nowhere yet: a
  page-file section's page never written is a global demand-zero page.

A process PTE for a global page holds the global page table index (GPTX)
until the process faults it, and then the frame, valid. When the page
leaves that process's working set its PTE gets the GPTX back, never a
transition form, since the frame isn't the process's; the process's
share goes (`Unshare`), its modify bit gathered into the frame's saved
modify bit, and the last share's going sends the frame to a list
(`evictGlobalPage`). So every fault on a global page comes through its
GPTX (`pageInSharedGlobal`): one valid elsewhere is a soft *global valid*
fault that adds a share; one in transition is a soft fault off its list;
one out is a hard fault, or for a page-file section's unwritten page a
demand-zero one. A copy-on-reference global section's fault gives the
process a private copy instead (6.4).

When a global page's frame is reused, its tie is broken in the global
page table (`loseGlobalFrame`); no process PTE changes, since none names
the frame. The writer writes a global file section's modified frames to
the file, a cluster of the section's successive pages at a time, and a
page-file section's to the page file. `$UPDSEC` follows the global page
table too: with UPDFLG 0 it writes every page of the section that has a
frame, modified or not, as VMS 7.1 did, and with UPDFLG 1 only the
modified ones (`updateGlobalPage`).

A page-file section made with paging on has no frames when it's made;
its pages count against GBLPAGFIL rather than the creator's quota. Every
section uses GBLPAGES at a page per page plus 2, rounded up to an even
number, and GBLSECTIONS one slot, in both paging modes. A deleted
page-file or copy-on-reference section leaves the name table at once but
keeps its entries, frames, and blocks on a pending list until the next
global section is created or an image runs down
(`ReleasePendingSections`), as VMS 7.1 was seen to hold them
(`testdata/pg65`).

### 6.9 Reading more than one page

Most of a disk read's cost is starting it, and programs tend to touch the
pages next to the one they just touched. So after a hard fault the pager
reads some neighbors with it, each put in the working set, valid
(`corevms/cluster.go`; the book's 15.5.1):

- **The scan.** Up from the faulting page first, adding each page in the
  same backing store, until the cluster is full or a page doesn't match;
  only if that added nothing, down by the same rule.
- **What matches.** A private section's page: a PTE holding the same
  process section table index. A page file page: a PTE holding the next
  block (the one before, scanning down). A global page: the next GPTX of
  the same section, for a page that's out.
- **How many.** The section's own cluster size (`$CRMPSC`'s pfc
  argument, or for an image section LINK's `CLUSTER=` option), or when
  that's 0, PFCDEFAULT; for the page file and page-file sections,
  PFCDEFAULT. The count includes the faulting page, and is at most 127.
- **Where it stops early**: a neighbor needs an available working set
  entry it may take by the growth rules (`WorkingSet.AddAvailable`); the
  cluster never takes a page out to make room. Nor does it read with no
  free frame.

So clustering helps a process whose working set has room. In 6.4's
example, the read back of the first page read nothing more, though its
three neighbors' PTEs held blocks A, B, and C: the working set was full.

A cluster is one fault: `JPI$_PAGEFLTS` counts one, `PageCounts.Faults.Read`
one read, and `PageCounts.PagesRead` every page read.

### 6.10 Images mapped, not copied

With paging off, RUN copies an image's sections into P0. With paging on
the image activator maps it, as VMS's does (the book's 21.1.1.3;
`machine/imagemap.go`'s `imageMap`):

- The image file is opened as a *page source*
  (`corevms/pagesource.go`): a volume file accessed through RMS with
  sharing for readers only (`rms.ACPFile`), or a host file
  (`HostPageSource`). It's held while any of its pages is mapped, so a
  program that tries to write a running image's file gets `RMS$_FLK`.
- The header is decoded in Go (`vmsimage.ReadImage`) and never written to
  P0.
- Each process-private section descriptor (ISD) becomes a private
  section of the image file (`Environment.MapImageSection`,
  `corevms/imagesec.go`), its PTEs holding the section's index. A
  writable section is copy-on-reference, charged against the quota as
  it's mapped; a read-only one stays backed by the file. An image
  section never writes back to the image file, and a block past the
  file's end reads as zeros (`zeroPastEnd`).
- Each demand-zero ISD becomes demand-zero pages
  (`CreateImagePages`), charged as `$CRETVA`'s are.
- The user stack is created below `UserStackTop` from the image's stack
  ISD, LINK's `STACK=` option, 20 pages by default
  (`CreateUserStack`, 6.11).
- The fixups run next, faulting in the pages they read and write; then
  each section gets its own protection, whatever form its PTEs are in.

Nothing else is read: a page of the image comes in when the program
touches it. Shareable images the main image names are mapped the same
way, privately to the process, at P0's high-water mark.

Image rundown (`Environment.DeleteP0`, `corevms/vaspace.go`) deletes
every P0 page, each frame released as `$DELTVA` releases it, and the P1
pages the image added (`deleteImageP1`), including the user stack but for
its live part. The sections go with their last pages, and the image file
with its last section. The working set limit goes back to its default
(`resetWorkingSet`), and global sections the rundown left pending are
released.

### 6.11 Address space that exists only where it's made

With paging off, P0LR and P1LR are set once, to the page tables' whole
lengths, and every page in them exists. With paging on, as on VMS, they
describe the pages that *exist* (the book's 14.1.1 and 16.2;
`corevms/regions.go`): P0LR is the number of P0 pages from page 0 up, and
P1LR the lowest P1 page. A process starts with no P0 pages at all, and a
P1 whose length reaches from `UserStackTop` (`7FE00000`) to the top, of
which only the pages from the P1 vector up exist. Touching a page past either
region's end is a length violation, an access violation with the reason
mask's length bit set.

The services that create pages, `$CRETVA`, `$EXPREG`, `$CRMPSC`, the
image activator, the heap's page pool, lengthen a region to cover each
page before writing its PTE (`coverPage`, `setRegionLength`); those that
delete a region's end pages, `$DELTVA`, `$CNTREG`, image rundown, shorten
it after (`contractRegions`). `setRegionLength` keeps the length in three
places: the process's `ProcessSpace`, the CPU's register while it's
current, and its hardware PCB's (which the next LDPCTX loads) while it
isn't. A page inside a region that nothing created has the all-zero PTE,
no access. `$GETJPI` reports the results as VMS does: `JPI$_FREP0VA`, the
first address past P0; `JPI$_FREP1VA`, the page below P1's low end;
`JPI$_FREPTECNT`, how many more pages the tables can describe; and
`JPI$_VIRTPEAK`, the most pages the process has had.

**The table area.** Each process's page tables are one *table area* in S0
(section 5.6), VIRTUALPAGECNT entries: P0's table from its bottom up,
P1's from its top down, so either region can grow into the room between.
Past that room is `SS$_VASFULL`. Process 1's area, at INITIALIZE/MEMORY's
paging defaults (P0 19456 pages, P1 5120), is 192 pages; a small image
needs perhaps 33 of them. So an area page has a frame only while it holds
an entry of a page that exists (`corevms/tablearea.go`):
`setRegionLength` backs the area pages a growing region reaches *before*
the length register lets the hardware read them, and gives back those a
shrinking region leaves *after*. An area page without a frame has the
all-zero S0 PTE, so a stray reference to it is an access violation, not
a fault. The S0 pool works the same way: a pool page gets a frame when
the pool hands it out, and gives it back when it's freed.

**The user stack** is the image's, as on VMS (`corevms/userstack.go`).
Activation creates its pages; when a program pushes past them, the access
just below P1's low end is a length violation, which `vm` offers to the
*stack expander* first (section 5.7's `SetStackExpander`).
`System.expandUserStack` creates the pages from P1's low end down to the
address (`expandStack`, the book's EXE$EXPANDSTK), each charged against
the quota, and the access goes on. Only a user-mode access expands the
stack, and only a real one: PROBEs and Go code that mustn't
(`ProbeTranslate`) don't. Nothing else limits it but the table area's
room and the quota, as on VMS: a stray user-mode reference far below the
stack creates pages rather than failing. One check stops that from
wasting the room P0 needs: a P1 creation the table area can't hold
whole creates nothing (`spaceHolds`), as VMS 7.1 answered.
`$ADJSTK` of the user stack expands it the same way.

INITIALIZE/MEMORY with paging on makes process 1's tables this way too:
P0LR 0, P1LR `UserStackTop`'s page, and `/P1` must be at least 4116
pages (the 4096 from `UserStackTop` to the top, and a 20-page stack), or
it fails with `P1TOOSMALL`. The console's DEPOSIT and ASM create the
process 1 pages they write (`Environment.EnsurePages`).

### 6.12 What govax's paging leaves out

What's here is VMS's paging as the book describes it and a VMS 7.1 VAX
showed it, but not all of it. A program could notice these:

- **Paging is synchronous** (6.1). No process enters VMS's page fault
  wait (PFW), collided page (COLPG), free page wait (FPG), or the
  modified page writer's waits (RWMPE, RWMPB). A full page file or
  exhausted memory fails a fault rather than making the process wait.
- **No swapper.** Processes are never outswapped, nor their process
  headers; the reclaimer only writes and trims (6.6).
- **No permanent part of the working set.** VMS's working set list holds
  the process header's pages, the page tables, and the kernel stack;
  govax's tables and stacks are system pages, never in a working set, so
  its working sets hold fewer pages than VMS's, and MINWSCNT is the
  floor where VMS's is higher. The probes' expected differences are
  mostly this.
- **Page tables are never paged**, and a table page with no frame is no
  access, not a fault.
- **No automatic working set adjustment.** VMS grows and shrinks a
  process's limit by its fault rate (PFRATL, PFRATH, WSINC, WSDEC);
  govax's moves only by `$ADJWSL`, image exit, and SET WORKING_SET.
- **One page file**, and no swap file.
- **Shareable images aren't installed** as global sections shared between
  processes; each process maps its own copy (6.10).
- **The PFN database, the working set lists, and the page file's map are
  in Go**, not in VAX memory, so a privileged program reading VMS's
  structures directly would find nothing there.
- **A fault completes the access** (section 5.7), with paging on as with
  it off; the counts a program can see are VMS's.

## 7. Processes

govax's VAX has one CPU, and VMS runs many processes on one CPU by taking turns:
each has its own registers, its own P0 and P1, and its own stacks, and
between two instructions the scheduler may put one away and bring
another back. govax does the same with the same pieces: a hardware
process control block per process, the VAX's context-switch semantics,
and VMS's scheduling rules from *VAX/VMS Internals and Data Structures*
(chapter 10, cited as "the book", as in section 6). What's different is
who does the work: VMS's scheduler is VAX code run by a software
interrupt; govax's is Go, called by the engine between instructions, and
so are the services processes use to wait for, signal, and talk to one
another.

The subsections go from what a process is (7.1 to 7.3) to how the CPU
moves between processes (7.4 to 7.6), then what a process can wait for
and be interrupted by (7.7, 7.8), how processes talk (7.9), how they're
made and ended (7.10, 7.11), and the console's place among them: the
terminal they share, and the keys typed at it (7.12, 7.13); then
privileges, accounts, and batch jobs (7.14 to 7.16), and users logged
in at terminals of their own (7.17).

### 7.1 Process 1 and the others

Every govax session has **process 1**, the console's. It's made with the
System (`corevms.NewEnvironment`), so it's the first process in the
table and has PID `00000301`. Its name, user name, and account are
`SYSTEM`; its base priority is 4, VMS's default for an interactive user;
its quotas are the SYSTEM account's (`corevms.SystemAccount`), with the
`vax.sysgen.pql_*` keys laid over them (section 6.1). Its address space
and stacks are the ones INITIALIZE/MEMORY laid out (section 5.5), and its
command interpreter is the console's DCL, which runs in Go between
machine runs. Process 1 is never deleted: an image it runs ends, and its
DCL goes on. In a multiuser system, process 1 boots the system the same
way and then becomes the job controller, `JOB_CONTROL`, which reads no
commands (7.18).

Every **other** process is made by a program or by DCL: `$CREPRC`,
LIB$SPAWN, or DCL's SPAWN (which calls LIB$SPAWN). Each gets an address
space, stacks, and a PCB from the S0 pool, runs an image or a command
interpreter, and is deleted when that ends (7.10).

All of this rests on one switch, `vax.process.scheduler`, on unless set
false. With it off, process 1 is the only process: `$CREPRC` and LIB$SPAWN
return `SS$_UNSUPPORTED`, and a service that must wait does so by running
its XFC instruction again and again (7.6). Two more keys tune it:

| Key | Default | What it governs |
| --- | --- | --- |
| `vax.process.scheduler` | true | whether processes other than process 1 exist |
| `vax.process.quantum` | 20000 | a quantum, in instructions (7.5) |
| `vax.process.preempt` | `all` | the modes in which a process may be preempted: `all` (VMS's rule), `user` (only user-mode code, so a service or supervisor-mode routine always finishes first), or `none` (processes switch only when one waits) |

They're read into a `corevms.ProcessSettings` (`corevms/procsettings.go`)
when the machine is initialized.

### 7.2 The process table and PIDs

VMS finds a process from its process ID through a table of pointers to
process control blocks, indexed by a small number, the *process index*.
The PID carries the index in its low bits and a *sequence number* above
it. Each slot has its own sequence number, which moves on each time a new
process takes the slot, so a deleted process's PID doesn't match the
slot's next occupant: a stale PID is told from a live one by comparing
the whole PID (the book's 20.1.3 and 20.1.4).

govax's table is `corevms/proctable.go`'s `processTable`, a fixed array of
`*Environment` by index. The PID's layout is govax's choice, in the shape
of VMS 7's *extended* PIDs, which pack both fields into 21 bits:

```text
   31          21 20                 8 7          0
  ┌──────────────┬────────────────────┬────────────┐
  │      0       │  sequence (13)     │ index (8)  │
  └──────────────┴────────────────────┴────────────┘
```

Index 0 is the *null process*'s and no process is given it, so there
are 255 slots. Every slot's sequence starts at 2, so a slot's first
process gets 3: process 1 is index 1, sequence 3, `00000301`. A new
process takes the next free index **after** the one the last new process
took, wrapping round, as VMS 7.3 did when a probe asked (the book's VMS
searched from the lowest index). Measured on govax, two subprocesses
spawned together, then a third after both had gone:

```text
00000301 SYSTEM          CUR      6 ...
00000302 KID             LEF      4 ...
00000303 KID2            LEF      4 ...
  (both log out)
00000301 SYSTEM          CUR      6 ...
00000304 KID3            LEF      4 ...
```

KID3 took index 4, not the freed 2. `System.FindProcess(pid)` looks the
index up and compares the whole PID; `FindProcessName` finds a process by
name, which is unique only within a UIC group.

**Jobs.** VMS groups processes into *jobs*: a detached process (one with
no owner, such as the one a user logs in to) and every subprocess under
it. A job shares one *job information block*, the JIB, which holds its
master process's PID and the *pooled* quotas all its processes draw on
together (the book's 20.1.1 and table 20-3). govax's is `corevms.Job`
(`corevms/job.go`): `MasterPID`, the subprocess limit and count (the PRCLM
quota: process 1's account allows 10, and an eleventh SPAWN fails with
`SS$_EXQUOTA`), the other pooled quotas, the page file charge of section
6.7, the job's logical name table, and which of its processes has the
terminal (7.12). Process 1 is the master of its own job, and so is every
detached process; a subprocess points at its creator's.

### 7.3 What a process owns

A process is a `corevms.Environment` (section 3.5), and what the CPU
needs to run it is three things, each built by `buildProcessMemory`
(`corevms/creprc.go`) from the S0 pool (`corevms/s0pool.go`), each run of
pages charged to the process's PID so its deletion can give it back:

1. **A table area** (`System.BuildAddressSpace`, section 5.6): its P0 and
   P1 page tables, with the P1 system service vector mapped. With paging
   off, the tables are the size of its creator's, and every entry is
   there; with paging on, the area holds `vax.sysgen.virtualpagecnt`
   entries, backed by frames only where the regions reach (section 6.11).
2. **Its privileged stacks** (`System.BuildStacks`, `corevms/stacks.go`),
   one run of 22 pages:

   ```text
     kernel stack       4 pages   KW
     guard page         1 page    NA
     executive stack    8 pages   EW
     guard page         1 page    NA
     supervisor stack   8 pages   SW
   ```

   These are INITIALIZE/MEMORY's default sizes, whatever process 1's
   were given (STARTUP.COM gives process 1 a 20-page kernel stack). A
   push past the executive or supervisor stack's bottom lands on its
   guard page and faults. The kernel stack is kernel-only, as VMS's is,
   unlike process 1's (section 5.5). Each process needs its own kernel
   stack because one switched out in the middle of a service leaves its
   frames there;
   only the interrupt stack is shared, since interrupts belong to no
   process. The user stack is in the process's own P1, with its top at
   `7FE00000` in every process.
3. **A hardware PCB**, a pool page of its own, kernel-only (KW). VMS keeps
   the PCB in the process header beside the page tables; a page apart is
   simpler. The PCBB register holds the PCB's *physical* address, since
   the instructions that use it run with the old process's mapping.

Process 1 starts with no PCB: INITIALIZE/MEMORY's layout has no room for
one, and the pool's first pages are the microkernel's. It gets one the
first time it's switched out (`System.EnsurePCB`).

Everything else a process has is Go: its `Process` record (identity,
quotas, privileges, priorities, event flags, its AST queue, its timers),
its channels, its RMS files and session, its logical name tables, and,
for a process that runs DCL, its DCL state. None of it is in VAX memory,
so a program can reach it only through the services, as a VMS program
must.

A process's identity, as protection sees it, is `Process.Credentials()`:
its UIC (SYSTEM's `[1,4]` for process 1; a created process's from
`$CREPRC`, a subprocess's its creator's), its rights identifiers (its
UIC's identifier, the environmental ones such as `INTERACTIVE`, and those
granted it), and its current privileges, of which `SET PROCESS/PRIVILEGES`
and `$SETPRV` turn on only those its authorized mask holds. A new process
inherits its creator's default file protection. The rule these feed is
section 9.13's.

### 7.4 Switching the CPU

The VAX defines what a process's registers look like at rest: the
**hardware process control block**, 96 bytes (the *VAX Architecture
Reference Manual*, chapter 6; `cpu/context.go`):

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

and gives the scheduler two instructions: SVPCTX saves the running
process's general registers, stack pointers, PC, and PSL into the PCB
PCBB names, leaving the CPU on the interrupt stack; LDPCTX loads a PCB,
with its page table registers, empties the TB's process entries, and
pushes the PC and PSL for the REI that follows. govax has both
instructions, for VAX code that wants them. Its own scheduler, being Go,
uses their Go halves, `Engine.SaveContext` and `Engine.LoadContext`, which
do the same work and LoadContext also the REI's, checking the PSL it
restores by REI's rules.

`System.switchTo` (`corevms/schedule.go`) is the whole switch, between two
instructions:

1. Point PCBB at the outgoing process's PCB (giving process 1 its PCB if
   it has none), and write its page table registers into the PCB with
   `SaveMemoryContext`. SVPCTX doesn't save them, since VMS writes them
   into the PCB whenever it changes them; govax's services change them in
   the CPU's registers, so the switch copies them first.
2. `SaveContext`: registers, stack pointers, PC, PSL. The CPU is now in
   kernel mode on the interrupt stack, belonging to no process.
3. Point PCBB at the incoming process's PCB and `LoadContext`: its
   address space (with the TB's process entries and the instruction-fetch
   window emptied, section 5.4), its registers, and the PC and PSL it
   resumes at.
4. Make it the System's current process, the one `EngineHooks.Running`
   gives (section 3.4): from the next instruction on, an XFC is this
   process's service call.
5. If the outgoing process was deleted, free its memory now that the CPU
   has left its stacks and tables (7.10). If the incoming one is marked
   for deletion, delete it now, in its own context; if it has never run,
   start it (7.10).

Because the switch happens only between instructions, an instruction is
never split by one. That's what makes the VAX's interlocked instructions
(BBSSI, BBCCI, ADAWI, INSQHI, REMQHI, ...) work between processes sharing
a global section: each runs whole.

### 7.5 The scheduler

**The rules** are in `internal/sched`, plain Go with no CPU in it, so they
can be tested alone. A process (a `sched.Handle`, its PID) has a base
priority and a current priority, 0 to 31; 0 to 15 are *normal*, 16 to 31
*real-time*. It's in one **state**, by VMS's own numbers (`sched/state.go`,
the book's Table 10-1), which `$GETJPI` and SHOW SYSTEM report:

| State | Meaning |
| --- | --- |
| CUR | current: the CPU is running it |
| COM | computable: ready, waiting only for the CPU |
| LEF | waiting for one of its own event flags ($WAITFR, a $QIOW, a terminal read) |
| CEF | waiting for a flag in a common event flag cluster |
| HIB | hibernating, until a $WAKE |
| SUSP | suspended, until a $RESUME |
| MWAIT | waiting for a resource; SHOW SYSTEM names which (RWMBX for room in a mailbox, RWAST, ...) |

The book's other states (the outswapped COMO, LEFO, HIBO, and SUSPO, and
the paging waits PFW, COLPG, and FPG) are defined but never entered:
govax doesn't swap, and its paging doesn't wait (section 6.1).

The computable processes wait in 32 first-in, first-out **queues**, one
per current priority. `Reschedule` puts the current process, if any, at
the back of its queue, takes the head of the highest non-empty one, and,
for a normal process above its base, lowers its priority by one first, so
a process that keeps the CPU drifts back to its base (the book's 10.3.3).

When an event ends a wait, `Ready` makes the process computable with a
**boost** by the event's class (`sched/boost.go`, the book's Table 10-3):

| Class | Boost | The event |
| --- | --- | --- |
| PRI$_NULL | 0 | none (a retry, a quantum's end) |
| PRI$_IOCOM | 2 | disk, mailbox, or other non-terminal I/O completing |
| PRI$_RESAVL, PRI$_TIMER | 3 | a resource available, a $WAKE, a $RESUME, a timer |
| PRI$_TOCOM | 4 | terminal output completing |
| PRI$_TICOM | 6 | terminal input completing |

The boost is added to the base priority; the current priority is kept if
it's already higher; and if the result is above 15, the base priority is
used, so a real-time process is never boosted and a normal one never
enters the real-time range. A newly computable process whose priority is
higher than **or equal to** the current one's preempts it (the book's
10.2.3, step 4): the current process goes to the back of the same queue,
behind the newcomer.

A normal process runs until it waits, is preempted, or uses its
**quantum**, after which it goes to the back of its queue, so processes of
equal priority take turns. A real-time process has no quantum end. VMS's
quantum is time; govax's is `vax.process.quantum` instructions, so
scheduling, like the clock in quantum mode (section 4.4), is the same on
every run.

**The engine's hook** (`cpu/schedule.go`) gives the rules their chance.
The engine holds a `cpu.Scheduler`, the System, and a count of
instructions left before it must call it; `Step` counts down, so most
instructions pay a decrement and a compare. When the count runs out, or
something asks for a decision now (`Engine.RequestReschedule`: a process
started waiting, or one became computable that should run), the next
`Step` calls `System.Schedule` with the instructions run and whether the
process may be preempted at this boundary (`Engine.Preemptible`): IPL
below 3, where VMS's rescheduling interrupt is taken; not on the interrupt
stack; and in a mode `vax.process.preempt` allows. A process that waits
gives the CPU up whatever those say.

`System.Schedule` (`corevms/schedule.go`) then:

1. charges the instructions to the current process's quantum, and the
   engine's busy time since the last call to its CPU time (`accountTime`).
   Busy time (`cpu.Engine.BusyTime`) moves only while instructions run:
   it is the instructions themselves at the quantum clock's rate, or,
   with the host's clock, the host's time spent inside a run. So
   `JPI$_CPUTIM` and SHOW SYSTEM's CPU column leave out the time nothing
   ran, which is the null process's (`System.NullTime`: the uptime less
   everything charged to processes);
2. looks at every process (`pollEvents`): expires each one's due timers,
   runs the lock manager's deadlock search if one is due, completes
   terminal reads whose lines have come (7.12), and tests every waiting
   process (`wakeWaiters`, 7.6);
3. if no reschedule is due, or one is but the process can't be preempted
   and isn't waiting, returns at once;
4. otherwise asks `sched.Reschedule` for the next process, idling if
   there's none (7.6), and switches to it (7.4), choosing again if the
   one chosen was deleted as it got the CPU;
5. returns how many instructions may run before the next call: the rest
   of the quantum, but no further than the next timer due in any process,
   so a timer ends its process's wait on time while another runs.

Two things hold the scheduler still. `Engine.FreezeScheduling` keeps the
CPU in the process that has it: the debugger's STEP freezes it, so a step
is one instruction of the process being debugged, and so does a nested
run (a condition handler the console calls). And `Engine.SwitchIfDue`
lets a run loop give the scheduler its turn before looking at the next
instruction, so a breakpoint test or the trace sees the process that will
run it.

### 7.6 Waiting

A service that can't finish yet (`$HIBER` with no wakeup pending,
`$WAITFR` on a clear flag, `$QIOW` on an I/O still pending) returns
`corevms.ErrWait`. The XFC instruction that called it doesn't complete:
its handler puts PC back to the XFC (`cpu/xfc.go`, `ErrServiceWait`), so
the call is made again later, and finishes then if the wait is over.
Without the scheduler, "later" is the next instruction, and the process
spins on its XFC, with interrupts, ASTs, and timers between tries.

With the scheduler, the service first says what it's waiting for
(`Environment.waitOn`, `corevms/waits.go`): a wait state, the boost class
of the event that will end it, and a Go function that reports whether it
has ended. `enterWait` hands that to the scheduler, which marks the process
waiting and asks for a reschedule; another process runs. A wait ends in
one of two ways:

- **Reported.** Code that makes an event happen reports it for the
  process it concerns (`reportEvent`, the book's SCH$RSE): an I/O request
  completing, a timer expiring, a Ctrl/C or Ctrl/Y AST, a flag set in a
  common cluster, a lock granted, room in a mailbox. If the process's test now
  says its wait is over, it becomes computable at once, boosted by the
  event's class, and may preempt the process that caused it.
- **Noticed.** Before every choice, `wakeWaiters` runs every waiting
  process's test. This catches whatever isn't reported, at the cost of a
  call per waiter per choice, which with a handful of processes is
  nothing. The multiuser system loop also calls it between its bursts of
  instructions, when it looks at the terminals (7.18). A process it
  wakes there may preempt, as a reported event's may: it asks the engine
  to call the scheduler at the next instruction boundary, rather than
  when the current process's quantum ends.

Either way, when the process next runs, its XFC runs again, and this time
the service completes. A waiting process that has an AST it could take
where it waits (by 7.7's rules, at the PSL saved in its PCB) is made
computable too; it takes the AST, whose routine returns to the XFC, and
the service runs again and waits again if it must, as on VMS (the book's
10.2.2.1).

The boosts govax gives the waits it can't trace to a reporter are its
choice: 3 for a wakeup or a resource, and 2, an I/O completion's, for an
event flag.

**Idling.** When no process is computable, VMS runs its null process
until an interrupt makes one so. In govax a wait ends without an
instruction running in two ways: time passes, or something outside the
machine happens (a key typed, a line hung up, a terminal's output sent,
a host program ending). Each of the latter raises the System's
*wake-up* (`System.Wake`), a channel any goroutine may signal. What
`System.idle` (`corevms/idle.go`) does with them depends on the clock.

With the host's clock (the interactive console's), it waits in one
place: a select on the wake-up and on a timer set for the next timer due
in any process, for 50 milliseconds at most. After each wake it tests the
waits; after the whole 50, every waiter is made to try its wait again
(`retryWaiters`), spinning once on its XFC, which keeps Ctrl/C and the
run's limits working. So an idle machine runs its waiters' tries at most
20 times a second, and the waiting is nobody's CPU time.

With the instruction-count clock, where time is counted in instructions,
it moves time to the next timer due (`Engine.IdleUntil`'s jump), expires
it, tests the waiters, and repeats, up to 64 timers. With no timer
pending, it waits a little in the host for a terminal line, or for a
wait on the host's time (DCL's WAIT, and process 1 lending the CPU:
7.12), testing the waits every 2 milliseconds for up to 50; after that,
every waiter tries again at once.

**CPU time and the null process.** On VMS the clock interrupt, every 10
milliseconds, adds a tick to the CPU time of the process it interrupted,
and when no process is computable the scheduler runs the null process,
which has process index 0, priority 0, and no address space of its own,
and so collects all the time nobody else used. govax measures instead of
sampling. The engine keeps a *busy time* (`Engine.BusyTime`,
`cpu/busy.go`) that moves only while instructions run. In quantum mode it
is the count of clock ticks that instructions made (an idle jump moves
the system time but not the busy time). With the host's clock it is a
stopwatch, started when a run begins (`BeginRun`), stopped when it ends
(`EndRun`), and paused over everything the host waits for or does on its
own account inside a run (`PauseBusy`): the scheduler's sleeps, a read of
the terminal, a console command an image asks for, a subprocess's DCL,
which is Go. `System.accountTime` charges the busy time since its last
call to the current process, at every scheduling call and whenever the
current process changes. A process's count restarts at its login, so the
boot's instructions, which run in process 1's context, aren't the
user's.

The null process is a record, not a process the scheduler chooses: its
time (`System.NullTime`) is the uptime less everything charged to
processes, deleted ones included, so the two always add up to the
uptime. That takes in the idle time, the time the prompt waits, the time
of commands that are Go code, and the boot. SHOW SYSTEM doesn't list
it, as VMS's doesn't; `govax --stats` shows both totals. In quantum mode, where the system
time counts instructions and so stands nearly still while the host
waits, DCL's WAIT moves the time on when it ends by the time it asked for
(or by the host time it took, if a Ctrl/Y ended it sooner), through
`IdleUntil` again, so that F$TIME after `WAIT 00:00:01` is a second
later, as on VMS.

### 7.7 ASTs

An **AST**, an asynchronous system trap, is a procedure call VMS makes on
a program's behalf, between two of its instructions, when something it
asked about happens: a timer ($SETIMR's astadr), an I/O completing, a lock
granted, a subprocess ending, or a $DCLAST. govax keeps each process's
pending ASTs in Go (`Process.ast`, `corevms/ast.go`), with VMS's per-mode
state: whether ASTs are enabled in each mode ($SETAST, PCB$B_ASTEN) and
whether one is running (PCB$B_ASTACT).

**When one is delivered.** At every instruction boundary the engine asks
the running process's `NextAST`. VMS keeps a process's ASTs in one queue
ordered by mode, kernel's first and oldest first within a mode, and its
AST delivery interrupt looks only at the queue's first AST (the book's
7.2.2 and 7.3.1). That AST, of mode m, is delivered only if:

- the CPU is in mode m or a less privileged one (a kernel-mode AST
  interrupts user code, switching the CPU into kernel mode to run it; a
  user-mode AST never interrupts kernel code);
- IPL is below 2 (IPL$_ASTDEL) and the CPU isn't on the interrupt stack;
- ASTs are enabled in mode m; and
- no AST of mode m is running already, so an AST routine is never
  interrupted by another of its own mode and needn't be reentrant.

If the first AST can't be delivered, none is: the ASTs behind it wait for
it. govax's list isn't kept in mode order, so `deliverableAST` finds the
head as VMS's queue would have it.

**The frame.** `NextAST` switches mode if the AST's is more privileged
(saving the current SP in its mode's register and taking the AST mode's),
then pushes six longwords that are both the routine's argument list and
what's needed to come back:

```text
  SP+0   5        argument count
  SP+4   astprm   the request's parameter
  SP+8   R0       the interrupted program's R0 and R1
  SP+12  R1
  SP+16  PC       where it was
  SP+20  PSL      and its status
```

The engine calls the routine as `CALLG (SP), routine` would, with the
return address `EXE$ASTRET`, a stub the machine places in S0 with the shim
stubs (`ASTExitStub`), as VMS's routine returns to its executive's
EXE$ASTRET (the book's 4.4.7), so a traceback shows the same PC. The stub
jumps to the `SYS$CLRAST` entry of the system service vector, whose
service (`serviceSysClrast`) pops the six longwords, puts back R0, R1, PC,
and PSL, and switches back to the interrupted mode, never to one more
privileged than the AST's, whatever the frame says. The interrupted
instruction stream goes on.

An AST routine may also never return: a condition handler can `$UNWIND`
out of it into the program it interrupted (section 10.7's unwinding goes
through each frame's RET, and the AST routine's RET is redirected like any
other). Nothing then passes through `SYS$CLRAST`, so the unwind itself
ends the AST: when the frame that receives control lies above the AST's
six longwords, the mode's AST is no longer running (`finishUnwind`), and
the next one is delivered at once, as VMS 7.1 does.

The PCB's ASTLVL field, which on a VAX tells REI when to request the AST
delivery interrupt, is always 4 ("none pending") in govax: delivery is the
engine's question at every boundary, not an interrupt. Image rundown
discards the image's pending user-mode ASTs and enables user-mode ASTs
again (`flushUserASTs`).

### 7.8 Event flags, hibernation, timers, and suspension

**Event flags** (`corevms/eventflags.go`) are 128 bits per process, in
four clusters of 32. Clusters 0 and 1 (flags 0 to 63) are the process's
own (`Process.LocalEventFlags`). Clusters 2 and 3 (64 to 127) are
*common* clusters, named and shared by the processes of a UIC group: a
process reaches one only after `$ASCEFC` associates it with cluster 2 or
3. A common cluster is a `corevms.EventFlagCluster` in the System's table,
temporary (gone with its last association) or permanent (until
`$DLCEFC`). A flag set in one, by any process, is reported to every
process associated with it (`postFlag`), so a waiter in CEF wakes at once.
`$WAITFR`, `$WFLAND`, and `$WFLOR` wait with a test of the cluster's
flags; `$SYNCH` waits for a flag and an I/O status block together.

**Hibernation** (`corevms/hibernate.go`) is one flag per process, "wake
pending". `$WAKE` sets it, in any process; `$SCHDWK` sets it later, from
the target's timer queue; `$HIBER` waits in HIB until it's set, then clears
it. Being a flag, two `$WAKE`s before a `$HIBER` end only that one.

**Timers** (`corevms/timers.go`): each process has its own list of
pending `$SETIMR` and `$SCHDWK` requests, by expiry time. The scheduler
expires every process's at each call (7.5) and limits each process's
budget so that none comes due late; the AST check expires the running
process's at each boundary too. An expired timer sets its flag, wakes, or
queues its AST, and reports the event with a timer's boost.

**Suspension** (`corevms/suspend.go`): `$SUSPND` puts a process in SUSP,
where it ignores every event, until `$RESUME`.

### 7.9 How processes talk

VMS gives processes four ways to cooperate, and govax has them all.

**Mailboxes** (`corevms/mailbox.go`, `mbxdriver.go`) are software devices
that hold messages: `$CREMBX` makes one, named `MBAn`, in the System's
device table, and any process may assign a channel to it by that name or a
logical name, if its protection mask allows. A write when a read is waiting
hands its message straight to the reader; otherwise the message is queued,
and a plain write stays pending until it's read. A write to a full mailbox
(past its buffer quota) waits in MWAIT for the resource RWMBX, unless the
process turned resource waits off ($SETRWM) or the write said
`IO$M_NORSWAIT`; each read that makes room reports the resource to the
writers waiting. Section 8 has the driver's details: the IOSB, attention
ASTs, end-of-file messages.

**Global sections** (`corevms/gblsec.go`) are pages several processes map,
each process's PTEs pointing at the same frames, so a store by one is seen
by the others at once (section 5.7, and section 6.8 under paging). A
section has a group or system name and a UIC protection mask, and lasts
until its last mapping goes (or, if permanent, until `$DGBLSC` and then
its last mapping). Processes coordinate their use of it with the other
three mechanisms, or with the interlocked instructions, which, as 7.4
says, a switch never splits.

**The lock manager** (`internal/lck`, with the services in
`corevms/enq.go`) is VMS's: a process asks for a lock on a *resource*, a
name the cooperating processes agree on, in one of six modes (NL, CR, CW,
PR, PW, EX), and each resource keeps granted, conversion, and waiting
queues, first in, first out, with the book's compatibility table, parent
locks and sub-resources, value blocks, and NOQUEUE (the book's chapter
13). Like `internal/sched`, `lck` knows nothing of processes but PIDs. It
reports what happens to a lock (granted, blocking another) as an event,
and the request's record in corevms carries it out in the owner's
process: the lock status block is written through the owner's address
space, its event flag set, its completion or blocking AST queued, and, if
it waits, it's made computable (`reportEvent`). A request that has waited
`DEADLOCK_WAIT` starts the book's deadlock search (`lck/deadlock.go`),
whose victim gets `SS$_DEADLOCK`. RMS's record locks and file sharing go
through the same database (section 9).

**Event flags and wakeups** (7.8) carry no data, but are often all two
processes need: a common cluster's flag, or a `$WAKE` of a hibernating
server.

### 7.10 Making and ending a process

**$CREPRC** (`corevms/creprc.go`) only checks its arguments and builds the
process; everything else happens in the new process when it first runs,
which is VMS's order too. `CreateProcess`:

1. checks the request: the status flags, the name's and strings' lengths,
   the quota list's codes, the privileges some requests need (DETACH or
   CMKRNL for a detached process with another UIC, or a batch or network
   one; NETMBX, PSWAPM, NOACNT), that a creator without DETACH has fewer
   detached processes alive than its account's MAXDETACH (SS$_EXPRCLM),
   and that no process of the new one's UIC group has its name;
2. works out its quotas (`resolveQuotas`, `corevms/quotas.go`): a
   subprocess's are held to its creator's, and the CPU time it gets is
   taken out of its creator's limit; a detached process created with the
   DETACH privilege gets what it asks for;
3. takes a slot in the table (7.2): a **subprocess**, without a UIC, joins
   its creator's job and counts against PRCLM; a **detached** process, with
   a UIC or `PRC$M_DETACH`, starts a job of its own, with a logical name
   table of its own;
4. builds its table area, stacks, and PCB (7.3), and writes the PCB the
   first switch loads: the stacks and page table registers, user mode, PC 0
   for now;
5. gives it its creator's default device and directory, its privileges
   (those asked for, limited to the creator's own without SETPRV), its base
   priority (no higher than the creator's without ALTPRI), and a
   `ProcessStartup` naming the image and its SYS$INPUT, SYS$OUTPUT, and
   SYS$ERROR.

`$CREPRC` returns with the process computable at its base priority, with
no boost (VMS's own runs gave a new process 2 or 3 above its base, which
fits no rule of the book's; govax adds none).

**Startup** (`corevms/startup.go`). The first time the scheduler switches
to the new process, `switchTo` calls `startProcess` instead of letting it
run its first instruction. In the new process's context (its address
space, its stacks), it opens the SYS$ names as process-permanent files
(section 8), has the machine activate the image in the process's P0 and
build its IMAGE$INIT driver (as RUN does; section 11), and calls the
driver in user mode on the process's user stack, on a frame whose return
address is the console's sentinel, `FFFFDEAF`. The image is found through
the new process's own RMS session, from the default directory it took
from its creator (`ImageProcess.mainSession`), not process 1's: in a
multiuser system process 1 is the job controller, whose default directory
is no user's. A process whose image
can't be activated (it doesn't exist, say) is deleted at once with that
failure's status, which its creator learns only from the termination
message, as on VMS: `$CREPRC` has already succeeded.

**RUN (Process)** (`dclshell/runprocess.go`) is DCL's way to `$CREPRC`.
With any of its process qualifiers, DCL's RUN builds a `CreateRequest`
from them (the streams, the name, the UIC, the priority, the privileges,
a quota list, the status flags) and calls `CreateProcess` in its own
process, as VMS's DCL calls the service; then it schedules the
process's wakeups with `$SCHDWK` (`ScheduleWakeup`) when it was asked
for `/DELAY`, `/SCHEDULE`, or `/INTERVAL`. Two things differ from a
program's `$CREPRC`. RUN's process gets no terminal and no
process-permanent files: `startProcess` defines `/INPUT`, `/OUTPUT`, and
`/ERROR` as plain logical names in its process table, executive mode, and
nothing is opened until the image writes, when RMS opens the name as any
file (`LogicalStreams`, `defineStreamNames`). And `SYS$SYSTEM:LOGINOUT`
names no image (govax's LOGINOUT is Go): its process runs DCL, which
reads the `/INPUT` file as a command procedure at level 0, writes to the
`/OUTPUT` file, and logs out at the file's end, after the login
procedures if RUN said `/AUTHORIZE` (`LogIn` with the creator's
authorization record, as a batch job logs in).

**Detached processes.** A process `$CREPRC` makes with a UIC or
`PRC$M_DETACH` is the master of a job of its own (7.2), with no owner.
Nothing ties it to its creator after `$CREPRC` returns: its creator's
logout, hang-up, or deletion deletes the creator's subprocesses (the
tree from its leaves up, below) but not it. It lasts until its image
ends, STOP or `$DELPRC`, or the system shuts down. A single-user govax,
whose end is process 1's logout, stops any that are left and says how
many; a multiuser govax's users' detached processes go on after they log
out (7.18).

**The hibernate-and-recall loop.** A process made with `PRC$M_HIBER`
starts by hibernating: its IMAGE$INIT driver calls `$HIBER` before the
image (11.10). When it is woken, the driver calls the main routine; when
the routine returns a success status, the driver calls `$HIBER` again,
then the main routine again, and so on, without activating the image a
second time (VAX/VMS Internals and Data Structures, the process creation
chapter's step 22). The image's static data keeps what the last call left
there, and its LIB$INITIALIZE routines ran once. A failure status ends
the loop with `$EXIT`, which runs the image's exit handlers and deletes
the process, as does a `$EXIT` from inside a call. This is how RUN's
`/INTERVAL` calls an image each interval: `$SCHDWK`'s repeating wakeup,
the timer queue (7.8), and this loop. CANCEL is `$CANWAK`, which empties
the queue, and the process is left hibernating.

**Deletion** (`corevms/delete.go`). A process that runs an image ends
when the image does: its `$EXIT`, or its return to the sentinel. Then
`DeleteProcess` runs, in the process's own context, the steps of the
book's 22.2.1 in order: image rundown (its RMS files closed, user-mode
channels deassigned, user-mode ASTs discarded); process rundown (every
channel, every allocated device, its locks); the unused CPU time given
back to its owner; the **termination message**, if the creator named a
mailbox (an 84-byte accounting record, `MSG$_DELPROC` and the `ACC$`
fields: final status, PID, times, counts; `corevms/termmsg.go`); a
LIB$SPAWN parent told (7.11); the terminal given back (7.12); and the
process taken out of the table, the scheduler, and its job. What the CPU
is still standing on, its page tables, stacks, and PCB, is freed by the
next `switchTo`, once the CPU holds another process; the scheduler chooses
one at once, since the deleted process has left it.

A process with subprocesses can't go before them: it marks each for
deletion and waits (MWAIT), and each, deleted in its own context, leaves
its owner's count; when the last has gone, the owner's deletion goes on.
A tree goes from its leaves up. **`$DELPRC`** of another process only
marks it (`deletePending`); its deletion runs the next time the scheduler
gives it the CPU, before anything else it would run, as VMS's special
kernel-mode AST does. `$FORCEX` instead queues the target an AST that
calls `$EXIT` with the given status.

### 7.11 Processes that run DCL

A process LIB$SPAWN creates, or `$CREPRC` creates with the image
`LOGINOUT.EXE`, runs a command interpreter rather than one image
(`corevms/cliprocess.go`). On VMS that's DCL; in govax it's the console's
own DCL (`internal/dclshell/subcli.go`): the same grammar and commands,
with each process its own DCL state (symbols, command levels, `$STATUS`,
default directory, logical names, open files). Only the commands that
work the machine (DEBUG, ASM, INITIALIZE/MEMORY, ...) are process 1's.

**LIB$SPAWN** (`corevms/spawn.go`) makes the subprocess as `$CREPRC`
does, and gives it more of its parent: a name (by default the parent's
user name and `_n`), its parent's SYS$INPUT, SYS$OUTPUT, and SYS$ERROR
unless others are named, its base priority and current privileges, and
copies of its DCL symbols and user- and supervisor-mode process logical
names. Unless `CLI$M_NOWAIT`, LIB$SPAWN doesn't return until the
subprocess is gone: the parent waits in LEF. At the end, the
subprocess's final status, event flag, and AST reach the parent directly
from Go (`completeSpawn`), where VMS's LIB$SPAWN would read a termination
mailbox; the parent can't tell.

**The CLI runs in the process.** DCL is Go, but a process runs only VAX
code, so the startup calls a small procedure in S0, the *CLI stub*, as it
would an image's driver:

```text
stub:   .WORD   0                   ; entry mask
loop:   MOVL    #cliShimCode, R0
        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND: the CLI, in Go
        PUSHL   R0                  ; the CLI's final status
        CALLS   #1, @#SYS$EXIT      ; logs out: deletes the process
        RET
args:   .LONG   0
ctrly:  .WORD   0                   ; the Ctrl/Y AST's entry mask
        MOVL    #cliShimCode, R0
        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND, in the AST
        RET
```

The interpreter for each such process runs on a goroutine of its own,
which takes turns with the engine: the shim hands it the CPU and waits
until it hands it back, so only one of the two ever runs. It hands the
CPU back:

- **after each command**, yielding (`Environment.Yield`): the process
  stays computable and goes to the back of its queue, and its XFC runs
  again, with the next command, when the scheduler next chooses it. So a
  SPAWN/NOWAIT procedure's commands interleave with process 1's. The
  exception is a command typed at a terminal, at command level 0: there
  the interpreter goes straight on to read the next command, as VMS's
  DCL does, and the read waits for the user. A yield counts as a
  quantum's end, so yielding there would cost a user the priority boost
  that the terminal read had just given them, and put them behind a
  computing process before they saw their prompt;
- **to wait**: for a command line from a terminal or mailbox not there
  yet, for a line a command reads from SYS$INPUT at the terminal
  (CREATE's, TYPE SYS$INPUT's, LINK's options: `dclcmd.Context`'s
  `ReadInput`, which is `subprocessCLI.readInput`; a Ctrl/Y ends that
  read, as it interrupts the image that reads on VMS), or for a WAIT's
  time. The shim returns `ErrWait`, and the process waits in the
  scheduler like any service;
- **to run an image**: RUN activates it in the process's P0, and the
  shim asks the engine to call its driver as an image's outermost call.
  When the image ends, the machine runs it down and puts the stub's
  registers back with PC at its MOVL, so the shim resumes the interpreter
  in the middle of the command (or procedure) that ran it;
- **to log out**, with the final status, which the stub passes to
  `$EXIT`.

LOGINOUT's CLI also echoes each command it reads from a file or a
mailbox (DCL's verify, on for a job that isn't interactive) and writes
LOGOUT's report when it ends, as VMS's did when a probe asked.

**The image a command would have run.** On VMS nearly every DCL command
runs an image, which JPI$_IMAGNAME names while it runs; govax carries most
of them out in Go, with no image. So that another process's WHAT, SHOW
SYSTEM, or F$GETJPI (and Ctrl/T) sees what VMS would show, the dispatcher
(`dispatchParsed`) gives the process, while such a command runs, the name
of the image VMS runs for it (`dclshell/imagname.go`: `pseudoImage`, from
the image VMS 7.1 was seen to run for each command), as a file in
SYS$SYSTEM, with the version VMS's IMAGNAME has only for an image it
doesn't install. A command VMS's DCL does itself (`isDCLOwn`) has none.

**A long command gives the CPU up.** A DCL command is Go code that runs
while the engine stands still in the shim, so nothing else runs until
it returns. On VMS a long COPY is an image, and its quantum ends like
any other's. govax gets the same effect from yield points: places in a
long command's loops where it may stop for a while (`dclcmd.Context`'s
`Yield`, which RMS's own loops reach through `rms.Session.Yielding`). At
a yield point, `Interpreter.CommandYield` gives the CPU up if another
process is computable and the command has run for a slice,
`vax.command.slice` milliseconds of the host's time (on the
instruction-count clock, every 64th yield point, so that a run is the
same every time). A subprocess's DCL hands back the same `yieldCommand`
it hands back after a command, and process 1 lends the CPU (7.12). The
yield goes through the scheduler's ordinary choice, so a boosted
process loses a priority each time, as at a quantum's end. Five rules
keep a yield safe:

- **What the command holds may change meanwhile.** Another process may
  write the same directory, so a loop that holds an open directory
  reads it again after a yield that gave the CPU up
  (`reopenDirectory`). The volume's bitmaps are shared among all of its
  users, so they need nothing.
- **A file updated whole is held.** LIBRARY reads a library, changes its
  copy, and writes the library back, yielding in between as it reads its
  input files. A second LIBRARY of the same library, run meanwhile, would
  read the old library, and whichever wrote last would lose the other's
  change. So an updater holds the file (`rms.Session.HoldForUpdate`) from
  reading it to just before writing it. The hold is the access that
  LBR$OPEN takes to update a library (`HoldFile`): nobody else may read
  or write the file through the file system or RMS, so LIBRARY, a
  program's LBR$ routines, and an RMS open all wait for each other. A
  host file has no such access and is held by its name, in the mount
  table every process shares. The hold is on the file's ID, and a
  rewrite (`RewriteRecordFile`: a temporary copy, the old file deleted,
  the new one written at its name and version) changes the ID, so the
  holder lets go just before it writes. The rewrite gives the CPU up at
  none of its steps, so nothing runs in between, and a reader of the
  whole file finds it as it was before the update or after it, never
  missing or half written. A reader of a library (LINK, LIBRARY/LIST)
  reads it as LBR$OPEN to read opens one (`rms.Session.ReadShared`):
  while another process holds it to update, the read is refused and the
  reader waits its turn, as VMS's LINK does; readers share a library
  with each other at once.
- **A file being written or read is open.** A command that makes a new
  file writes it in steps that may yield: a record file block by block,
  a COPY's output a buffer at a time. On VMS its writer is an image
  with the file open, and a reader opening it meanwhile is refused. So
  the creator holds the file from the moment it exists, with the access
  an RMS open to write with no sharing takes (FAC=PUT, SHR=NIL:
  `rms/newfile.go`), and lets it go when the file is written or the
  command unwinds. A command that reads a whole file (TYPE, SEARCH,
  COPY's input, MACRO's source, LINK's objects, RUN's image, `@`'s
  procedure, LIBRARY's input) takes part in the file's sharing as an RMS
  open to read would (`rms/readhold.go`), with the command's own
  sharing: most share the file with other readers only, while TYPE and
  SEARCH share it with writers too. A reader that another opener keeps
  out fails at once with RMS$_FLK, "file currently locked by another
  user", under its command's own message (MACRO's `OPENIN`, RUN's
  `IMGNAME`, ...), as VMS's commands do; none of them waits. The same
  process's own open (a DCL OPEN/WRITE, say) is another opener like any
  other's. DELETE and PURGE leave a file a writer has open, with
  RMS$_FLK; a file only read is deleted at once, its blocks freed when
  the last reader closes it.
- **A deletion unwinds the command.** If the process is deleted while
  it has given the CPU up, the hand-back unwinds the interpreter
  (`errCLIAborted`) through the command's deferred calls, which release
  its holds and claims and close its files.
- **A Ctrl/Y waits, except in a wait.** A Ctrl/Y is noted and acted on
  when the command ends, as for any DCL command. A command that has to
  wait for something another process does, as LIBRARY and LINK wait for
  a held library (up to two minutes, as VMS's LBR$OPEN waits), waits with
  `Interpreter.CommandWait` (`dclcmd.Context`'s `Wait`). WAIT uses the
  same loop: the process waits while the others run, until the command's
  test of whether it may go on reports true, the time is up, or a Ctrl/Y
  or Ctrl/C is typed. In a wait the command is at a safe point, so DCL
  acts on the key at once, as it does for an image it interrupts: it
  reads the Ctrl/Y level with the command paused, and CONTINUE lets the
  wait go on, while EXIT, STOP, or a command that runs an image end the
  command (its library unchanged, `$STATUS` `SS$_CONTROLY`). The key
  also aborts every subprocess spawned `/NOWAIT` that reads the same
  terminal (`System.AbortSharedInput`), as VMS's Ctrl/Y interrupts every
  process sharing the terminal.

**A compile runs beside the machine.** A compile is almost all
computation that touches nothing of the machine's, and a yield point
can't split it. So FORTRAN and PLI run the compiler and the MACRO
assembler on a goroutine of their own, the *work*
(`Interpreter.CommandOffload`, `dclshell/offload.go`), while the process
waits in LEF and the machine runs the others. When the work needs a
file (an `INCLUDE`, a module from a text library, the system macro
library), it asks for the *baton*: the call is handed to the process's
own DCL goroutine, which runs it when the process next has the CPU, so
RMS only ever runs where it always has. A subprocess's DCL waits by
handing back `yieldOffload`, whose shim waits with `WaitUntil` until
the work is done or has a call; process 1 lends the CPU with the same
test. The work's host time is charged to no process, as no DCL
command's is. If the process is deleted meanwhile, its DCL unwinds and
the work is abandoned: its next call for the baton fails without
running anything. Offloading needs the host's clock, since the work's
speed is the host's; on the instruction-count clock the compile runs
inline, as any command does.

### 7.12 The terminal, and lending the CPU

Every process reads a terminal. In single-user govax, every process
shares one terminal, the console, which is the standard input of govax.
A process that reads a line must not stop the others, so terminal reads
follow the rules in this section.

**Lines** (`corevms/line.go`). On VMS, a terminal device is the near end
of a line, and the terminal driver does not depend on what is at the far
end. In govax, a terminal (`corevms.Terminal`, in `termobj.go`) talks to a
`Line`. A line supplies the following:

- the keys that are typed, and a place to write output;
- the window size and the terminal type at the far end, when the far end
  reports them;
- a hang-up, which ends the reads of the terminal;
- a wake-up, which the line calls on its own goroutine when keys arrive.

The wake-up lets a machine that is idle until someone types look again at
once. It also clears the System's idle flag (`System.Idle`) at once, so
that a terminal script asking whether the session waits for input isn't
told yes by the wait the keys have just ended. The terminal that govax was started at is one kind of line
(`hostLine`, in cmd/govax). The scripted `VirtualLine` that tests use is
another. A line that also pushes each key as it is typed (`KeyLine`)
makes its terminal *driven*: govax then edits and echoes the keys itself,
as VMS's terminal driver does (8.5). The other lines deliver lines that
the host has already edited.

**Reads in turn** (`corevms/terminal.go`). Each terminal has a device
name, an input buffer, and a queue of reads. The System keeps a table of
terminals by device name, and the console is `TTA0`. Each process points
at its terminal, and a subprocess shares the terminal of its owner. Every
read of a terminal goes through the buffer of that terminal, whether it
is a terminal `$QIO`, an RMS `$GET`, or LIB$GET_INPUT. As a result,
nothing that one read takes ahead is lost to the next.

A read continues only when a whole line is there. Until then, the process
waits in LEF, and the test of its wait asks whether a line is there. The
front end answers that question without blocking, because the reader in
cmd/govax knows whether keys are waiting (`corevms.TerminalSource`). The
reads of a terminal are served in the order that they were made, as the
VMS terminal driver queues them. The prompt of a read is written when its
turn comes. A read of one terminal never waits behind a read of another.

The bytes are VMS's. A line read's prompt, as RMS writes one, comes after
a carriage return, or after a carriage return and a line feed when VMS's
driver would have the cursor away from the left margin. DCL's own prompt
has a NUL after that carriage return, so the terminal sees `\r\0$ `. A
`$QIO` read's prompt goes out as the program gave it. A line read that
ends its row (Return, or Ctrl/Z) leaves a carriage return owed, which
starts the next formatted write: the first line of a command's output
reaches the terminal as `\r` and the text (`corevms/driven.go`'s
`promptText`, `outq.go`'s `cursorState`). A script that cannot see when
DCL reads, such as one reaching govax over SSH, can therefore wait for
DCL's prompt by its bytes, as it would at VMS.

A `$QIO` read that must wait does not make the `$QIO` wait. The read joins
the queue, and the program continues. Before each scheduling choice, the
scheduler looks at every terminal that has reads (`serviceTerminals`).
When the line for a queued read arrives, the scheduler completes the read,
with the IOSB, event flag, and AST of any I/O.

**The holder of the terminal** (`corevms/attach.go`). The processes of a
job share the terminal, but one process *has* it. That process is the one
whose DCL reads what is typed, and the one that receives the control keys
(`Environment.Attached`). It is the master process of the job until one of
the following happens:

- A SPAWN that waits passes the terminal to the subprocess. The parent
  hibernates until the terminal comes back.
- An ATTACH (the DCL command, or LIB$ATTACH) passes the terminal to
  another process of the job that is waiting for it.

When the process that has the terminal is deleted, the terminal returns
to the parent. The holder is recorded on the job, not on the terminal,
because a job that has no terminal (a batch job) can still use ATTACH
among its processes. A terminal belongs to the job whose master process
was created on it, and the terminal finds the process that it is attached
to through that job (`Terminal.Attached`).

**Channels.** A `$QIO` on a channel to a terminal device goes to the
Terminal for that device, which the System finds in its table. The `$QIO`
does not go to the terminal of the caller. A terminal device that has no
Terminal, such as a TTA unit that no one has logged in on, has no line:
nobody is at it. The System gives such an *idle unit* a Terminal of its
own (`idleTerminal`) that nobody can type at and whose output goes
nowhere. So a write to it completes, a read waits for keys that never
come, and a timed read ends with SS$_TIMEOUT, as VMS's do. RMS and DCL's
OPEN can open an idle unit, and a WRITE to it goes nowhere. A terminal
that someone else is at can't be opened (SS$_DEVALLOC).

**Terminal names.** The terminal name of a process is the device name of
its Terminal. JPI$_TERMINAL and SHOW PROCESS report that name, and the
process-permanent files are opened on that device (`_GOVAX$TTA0:`). The
console is TTA0 unless the machine names it otherwise
(`Machine.SetConsoleDevice`). The console of a multiuser system is OPA0.
The logical names TT, SYS$INPUT, SYS$OUTPUT, SYS$ERROR, and SYS$COMMAND
follow the name of the console, and so does the name by which OPCOM
knows the console as an operator terminal (7.21).

RMS has no device classes of its own. It asks the process whether a
device is a terminal, and whether that terminal belongs to the process
(`rms.TerminalFinder`). `$OPEN` and `$CREATE` connect a file to the
terminal stream of the process only when the device is the terminal of
the process. `$RENAME` refuses every terminal.

**Interrupt keys.** A program enables a Ctrl/C or Ctrl/Y AST with
IO$_SETMODE and the IO$M_CTRLCAST or IO$M_CTRLYAST modifier. The request
belongs to a channel, and therefore to the terminal that the channel
reaches. A key that is typed at a terminal goes only to the ASTs that are
enabled on channels to that terminal (`System.AttentionAt`).

The keys that are typed at the console reach the engine, which offers
them to the processes while a program runs (`Machine.HandleAttention`).
If no process accepts a key, the run stops. A key that is typed at
another terminal is noted on its Terminal (`Terminal.Interrupt`, which
the goroutine that reads the line calls). The scheduler offers the key at
its next look. If no process accepts it, the key waits on the Terminal for
the command interpreter of the process that the terminal is attached to.

**Lending the CPU.** Process 1's DCL is Go that runs while the machine is
stopped, so without help a subprocess spawned with /NOWAIT would run only
during process 1's next RUN. On VMS the two take turns. So after each DCL
command, process 1 *lends* the CPU (`internal/dclshell/dcllend.go`,
`corevms/lend.go`): it yields in the scheduler (`LendCPU`), and the
console runs the machine until the scheduler chooses process 1 again, and
stops there, before process 1 runs an instruction (`ReclaimCPU` takes the
CPU back). A process of the same priority gets about a turn. Process 1's
own WAIT lends the CPU for its whole time, waiting in LEF on the host's
clock. At command level 0 the console lends it, waiting, until no other
process wants it or for 50 milliseconds of the host's time, so that a
SPAWN/NOWAIT DIRECTORY has finished by the next prompt; then, while the
prompt waits for a line, cmd/govax reads the terminal on a goroutine of
its own and the others go on running until the line comes
(`LendWhileReading`), the host waiting 10 milliseconds at a time when all
of them wait (`HostIdle`). Their output reaches the terminal through the
line editor a whole line at a time, so the line being typed is redrawn
below it.

Here's the trace SET DEBUG PROCESSES gives of that, measured on govax:
process 1 spawns `WAIT 00:00:00.20` with /NOWAIT, then runs its own
`WAIT 00:00:00.50`:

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

The subprocess always resumes at `80046409`, the XFC in its CLI stub in
S0: it runs no VAX code of its own, only DCL, waiting in the scheduler for
its WAIT's time. Process 1 resumes at `FFFFDEAF`, the sentinel: it runs
nothing at all while it lends the CPU, and the console stops the machine
as soon as the scheduler chooses it. When the subprocess's WAIT is over
its CLI logs out; the stub's `$EXIT` deletes it, and the CPU goes back to
process 1. SHOW SYSTEM meanwhile shows process 1, base priority 4, at 6:
its lending wait ended with a timer's boost of 3, less the one it lost
when it was chosen.

### 7.13 Ctrl/C and Ctrl/Y

A key typed at the host goes a long way to reach a process. In cmd/govax
(`cmd/govax/attention.go`), one goroutine reads the terminal for govax's
whole life, so a key is seen even while nothing reads; while a program
runs, the terminal's driver turns Ctrl/C into SIGINT and Ctrl/Y into
SIGQUIT, which govax catches. Either way the key becomes the engine's
*attention* key (`Engine.Attention`), and the next `Step` offers it to the
machine before running anything (`cpu/attention.go`). The offer goes, in
order:

1. **To a process's AST.** A program can ask the terminal driver for an
   AST on Ctrl/C or Ctrl/Y (`IO$_SETMODE!IO$M_CTRLCAST` or `CTRLYAST`), a
   one-shot request. `System.AttentionAny` (`corevms/ctrlast.go`) gives
   the key to the running process if it has such a request, otherwise to
   the others in PID order; a Ctrl/C with no Ctrl/C AST is taken by a
   Ctrl/Y AST, as on VMS. A process waiting (for a line, say) is woken to
   run it.
2. **Nowhere,** with SET NOCONTROL=Y in effect: the key is echoed and
   dropped.
3. **To a subprocess's DCL**, if the terminal is attached to one. If it's
   running an image, its DCL interrupts the image as VMS's does, with a
   user-mode AST to the CLI stub's `ctrly` routine; when the process
   takes it, the interpreter acts on the Ctrl/Y in the middle of the
   command that ran the image, the image paused beneath the AST. CONTINUE
   returns from the AST; DEBUG returns from it too, with the debugger
   armed to take the image at its next instruction (`ActivateResume`);
   EXIT, STOP, or a command that runs an image ends the image.
4. **To process 1's DCL**, in a command procedure: its ON CONTROL_Y, or
   the Ctrl/Y level, with the image paused.
5. **To process 1's DCL at its prompt**, for a Ctrl/Y while process 1
   runs an image of its own (`interruptsProcessOne`). Process 1's DCL
   runs on the engine's own goroutine, so it reads the Ctrl/Y level's
   lines inline, from the attention handler, with the image paused where
   the key stopped it (`interruptProcessOne`). DCL's own commands run and
   the level prompts again; CONTINUE returns, and the run goes on. DEBUG,
   EXIT, STOP, or a command that runs an image stops the run instead,
   noting what to do once the line that ran the image is over
   (`FinishInterrupt`): DEBUG starts the debugger on the paused image (or,
   if the Ctrl/Y came during the debugger's GO or STEP, is just back at
   DBG>); the others run the image down, ending any debugger session, and
   set `$STATUS` to `SS$_CONTROLY`.
6. **Otherwise the machine stops** (`cpu.ErrAttention`), and process 1's
   DCL prompts again; if the CPU was in another process, it stays there
   until the next run, or the debugger's EXIT, gives it back to process
   1. A Ctrl/Y never ends govax; only LOGOUT (or EXIT, with
   `vax.console.exit` on) does. If govax is stuck in its own code, so the
   first Ctrl/Y is never taken, a second one exits at once.

At govax's own `$ ` prompt, Ctrl/C and Ctrl/Y both cancel the line, as at
VMS's.

### 7.14 Privileges

A process's privileges are four 64-bit masks in its `Process` record, a
bit per privilege by `$PRVDEF`'s numbering: `AuthorizedPrivileges`
(AUTHPRIV, what it may turn on), `ProcessPrivileges` (PROCPRIV, what it
has between images), `ImagePrivileges` (IMAGPRIV, the running image's
installed ones), and `CurrentPrivileges` (CURPRIV, what it has now).
Only the current mask decides anything. Process 1 starts with every bit
of all but the image's set, and a created process gets its creator's
current mask, or the mask `$CREPRC` names, cut to the creator's unless
the creator holds SETPRV (7.10).

**The gate.** Every operation VMS guards with a privilege is a
`PrivilegeRule` in `corevms/privrules.go`, a package variable made by
`newRule`: the operation's name ("`$CREMBX` permanent", "a process in
another group"), the privileges it needs, all of them or any one, the
caller modes it exempts, the status it refuses with, and where the rule
came from (the System Services manual's page, a probe case run on VMS
7.1). A service doesn't look at the mask; it names a rule and asks:

```go
if st := env.requirePrivilege(ruleDelmbx); st != 0 {
    return st, nil
}
```

`requirePrivilege` judges by the caller's current mode (the CPU's PSL),
`requirePrivilegeAt` by a mode the caller passes (a service whose mode
argument decides, and DCL's commands, which ask from supervisor mode,
`dclMode`), and `holdsPrivilege` answers true or false for the services
whose answer to a missing privilege isn't a failure: `$SETPRI` and
`$CREPRC` lower a priority to the caller's base, `$CREPRC` cuts a mask, a
logical name at an inner mode is made at the caller's. All three come down
to `privilegeGranted`, which is a few lines: exempt by the caller's mode,
or holding the rule's bits, or refused. Each decision is a line of `SET
DEBUG PRIVILEGES`'s trace (`tracePrivileges`).

The point of one gate is that the coverage can be tested. Three tests do:
`TestNoUncheckedPrivileges` reads every Go file under `internal` and `cmd`
and fails if a function outside a short list of mask managers (`$SETPRV`,
image rundown, `$CREPRC`'s copy, JPI$_CURPRIV, the protection rule's
credentials) mentions `CurrentPrivileges`;
`TestEveryServiceHasPrivilegeRules` holds `serviceRules`, a map from every
registered service to the rules it can ask about, to the service table
both ways, so a new service must decide; and `TestEveryPrivilegeRuleUsed`
fails on a rule nothing names. DCL's commands that act in Go with no
service of their own (MOUNT, DISMOUNT, INITIALIZE/CONTAINER, INSTALL) ask
through `CommandPrivilege` with a name from `commandRules`; STOP and SET
PROCESS of another process through `MayAffect`, the same test `$DELPRC`
makes.

**Protection first.** Where VMS lets either an object's protection or a
privilege grant an operation, the protection is asked first, through
`internal/security`'s rule (9.13) with the process's credentials, which
carry its privileges, so BYPASS, SYSPRV, GRPPRV, and READALL count there.
A logical name table has an owner and protection (`lnm.Table`; the
system table `[1,4]` `(S:RWC,O:RWC,G:R,W:R)`, VMS 7.1's), so a process in
a system group writes the system table with no privilege, and only when
the protection refuses is SYSNAM, or GRPNAM for the group table, asked
(`lnmTableAccess`, `corevms/logicals.go`). Mailboxes, global sections, and
common event flag clusters are the same, through their own protections
(7.9).

**Another process.** `mayAffect` is VMS's rule for every service that
reaches another process (`$WAKE`, `$SUSPND`, `$SETPRI`, `$GETJPI`,
`$FORCEX`, `$DELPRC`, and the rest): its own UIC freely, GROUP or WORLD
for one in its group, WORLD for any other. Its system UIC gives process 1
nothing over other groups' processes; VMS 7.1 gave SYSTEM nothing either.

**Installed images.** The System keeps a known file list
(`corevms/knownfiles.go`, `KnownFileList`), an entry per installed image
by its physical name without the version (`KnownFileKey`) holding the
version installed, its privileges, and INSTALL's other attributes. The
image activator's last step, in both loaders, is
`Environment.StartImage`: it sets JPI$_IMAGNAME, and for an image on the
list at its installed version sets IMAGPRIV to the entry's privileges and
CURPRIV to PROCPRIV | IMAGPRIV. Image rundown's `resetImagePrivileges`
copies PROCPRIV back to CURPRIV and clears IMAGPRIV, which also takes away
whatever the image enabled temporarily with `$SETPRV`.
JPI$_IMAGNAME is then the entry's file, with no version, as VMS gives an
installed image's.

An image installed with privileges is trusted, so the activator won't let
an ordinary user change what it runs. Before it loads a shareable image
for such an image (`ImageProcess.findShareable`, which asks
`privilegedMain`), it looks for the file through a view of the logical
names that sees only executive- and kernel-mode names
(`lnm.Database.InnerModes`, `rms.Session.InnerModes`), never on the host
(`ImageLocator.VolumesOnly`), and it refuses a file that isn't itself on
the known file list (`Environment.KnownImage`): `machine.PrivInstallError`,
which DCL shows as ACTIMAGE, IMGNAME, and SS$_PRIVINSTALL. The images govax
emulates or carries built in count as known. INSTALL, for its part,
refuses privileges to an image linked with traceback, whose first transfer
address is SYS$IMGSTA (IMGTRACED).

**The host.** One rule is govax's alone: `ruleHostFile`, "host file:
open, create, or run", SYSPRV, asked only while `vax.sysprv.host` is on
(`System.HostRequiresSYSPRV`; `corevms/hostaccess.go`). A program's access
asks it from the program's mode through `HostAllowed`, DCL's commands
from supervisor mode through `HostCommandAllowed` (`commandRules`'
`HOST_FILE`); RMS asks through its session (9.12). The privileges are the
current ones at the moment of the access, so SET PROCESS/PRIVILEGES and an
installed image's IMAGPRIV count at once.

### 7.15 Accounts and logging in

An account is a `uaf.Record` (`internal/uaf`, a leaf package): a
username, owner, account name, UIC, device and directory, LGICMD, flags,
the authorized and default privilege masks, priority, every AUTHORIZE
quota, a password hash, the password's rules (lifetime, minimum,
pre-expiry, history), the account's expiration, and the last logins. The
records and the rights
identifiers (each a `uaf.Identifier` with its holders, by UIC, as VMS's
rights database keeps them) are a `uaf.File`, kept on the host as JSON
(`sysuaf.json` in the profile's root, section 11.1, or
`vax.authorization.file`). `uaf.Load` reads it
whole, refusing a field it doesn't know with the line; `uaf.Update` changes
it under a host lock, writing a temporary file and renaming it, so two
sessions sharing the file don't lose each other's changes. A password is an
Argon2id hash in its PHC string (`uaf.HashPassword`, `CheckPassword`), of
the password in capitals, since VMS's passwords ignore case.

**A password's life** (`uaf/expiry.go`, `newpassword.go`). A password
expires when its lifetime (`PasswordLifetime`, a VMS delta time) has
passed since `PasswordChanged`, or at once when it is pre-expired, which
AUTHORIZE's `/PASSWORD` makes it unless `/NOPWDEXPIRED` goes with it; a
pre-expired password with no lifetime never expires, as VMS 7.1 showed.
The account itself stops at `Expiration`. A new password the user
chooses is held to two checks, which SET PASSWORD and the change a
login forces share: `CheckPasswordForm` (the account's minimum, at most
32, the characters) and `CheckPasswordReuse` (not the password in use,
nor one in the history). VMS keeps the history list in a file of its
own; govax keeps it in the record, which no program can tell, since no
service reads either. Every entry of one account is a hash with the
same salt, so one Argon2id hash of a proposed password checks the whole
list, where a salt each would cost a hash an entry. `ChangePassword`
installs a chosen password: its entry added, the one it replaces dated,
the list held to `SYS$PASSWORD_HISTORY_LIMIT` and `_LIFETIME`
(`Environment.PasswordHistoryLimits`, 60 and 365 days by default), the
pre-expiry and the PWD_EXPIRED flag cleared. A password AUTHORIZE gives
has no entry: VMS 7.1 let the user choose it again.

The System holds the file (`corevms/authorization.go`): read again only
when its size or time changes, or kept in memory when there is no file, as
in the tests. `$CHECK_ACCESS`, `$CHKPRO`'s items, `F$IDENTIFIER`, and the
logins read it there.

**A login** is two steps. `System.BeginLogin` is LOGINOUT's check and
bookkeeping: the record (`LoginRecord` refuses one missing, DISUSER,
with a CLI other than DCL, expired, or flagged PWD_EXPIRED, as
`%LOGIN-F-...`, with the line VMS shows a terminal user for the last
two), the identifiers its UIC
holds, the time, written back as the last interactive or non-interactive
login, and a `Login` holding the record as it was before. Then
`Environment.LogIn` makes the process the account's: username and process
name, account, UIC (and the logical name tables' owner, `SetUIC`), the
authorized privileges and the defaults as process and current ones,
priority, the quotas govax's processes have (`LoginQuotas`, the
`vax.sysgen.pql_*` keys laid over them), the rights (INTERACTIVE and
LOCAL, or BATCH, then the identifiers held), and LOGINTIM. The machine
keeps the `Login`, so the process 1 an INITIALIZE/MEMORY makes is the same
account. Process 1 logs in once, after STARTUP.COM, as SYSTEM or the
account `--user` names; `cmd/govax` checks the account before anything
else runs. It asks for no password: whoever starts govax at the host may
be any account, and a password guards only remote logins.

**An expired password at login** (`dclshell/loginpassword.go`) is dealt
with after the welcome and the last logins' lines, before the login
procedures, as VMS's LOGINOUT does: within five days of expiry, a
warning; once expired, the user chooses a new one, with no old one
asked, each refusal asked again, and Ctrl/Y abandoning the login; with
DISFORCE_PWD_CHANGE, a last warning and PWD_EXPIRED set instead; with
LOCKPWD, the login ends. An abandoned login is taken back
(`Environment.UndoLogin`): its time isn't left as the last login. In a
session, DCL reads the passwords with a read that a Ctrl/Y ends
(`readLoginSecret`), unlike its other reads, which a Ctrl/Y starts
again. A batch job asks no password, so only `LoginRecord`'s refusals
touch it.

DCL's half is `dclshell`'s. `SetLoginDirectory` defines `SYS$LOGIN`,
`SYS$LOGIN_DEVICE`, and `SYS$SCRATCH` in the job table at executive mode,
the record's text untranslated, and makes the home the default directory,
with an executive-mode `SYS$DISK`. In a session, `RunLoginProcedures` then
runs the login procedures as VMS 7.1 nests them: it opens the account's
procedure (LGICMD, or `SYS$LOGIN:LOGIN.COM`) and runs it at level 1, and
before its first line, through the level's `before` hook, runs
`SYS$SYLOGIN:` above it at level 2; one that can't be opened is passed over
silently, and SYLOGIN then runs at level 1. A subprocess takes its owner's
account (7.10), as on VMS.

**AUTHORIZE** is `internal/authorize`: a grammar of its own
(`authorize.dcl`, parsed apart from the console's), commands that change
the File through `UpdateAuthorization`, and SHOW's and LIST's reports laid
out as VMS 7.1's. The file's profile is SYSUAF.DAT's, owner `[1,4]`,
`(S:RWE,O:RWE,G,W)`, held to `internal/security`'s rule with the process's
credentials, so only a system UIC or SYSPRV may use it. DCL runs it for
the verb `AUTHORIZE`, and for `MCR` or `RUN` of `SYS$SYSTEM:AUTHORIZE`,
which name no image: `builtinUtility` claims them.

### 7.16 Batch queues and jobs

On VMS two processes run the batch system: the queue manager, which
keeps the queue database and decides what runs, and the job controller,
which creates the processes that run it. govax has neither process: both
are Go code in the session, working on a database kept on the host. What
a user or a program sees, the commands, `$SNDJBC` and `$GETQUI`, and the
batch job itself, is VMS's.

**The database** is `internal/jobqueue`, a leaf package: a `Database` of
`Queue`s and `Job`s, the `Form`s (DEFAULT, number 0, always among them),
and the names `DEFINE/CHARACTERISTIC` gives
characteristic numbers (a queue keeps its characteristics as numbers,
which `$GETQUI`'s `QUI$_CHARACTERISTICS` returns as a 128-bit mask). A
queue is a batch queue, a printer queue on its printer, or a generic
printer queue; a print job keeps its form and print options, and each of
its files its own (copies, pages, header, flag pages). The database is
saved as JSON (`vax.queue.file`, or
`qman.json` in the profile's root; its format's version is 2, and a version 1 file,
which had batch queues alone, is read as version 2) and changed only through `Update`, which takes a
host lock, reads the file, applies a change, and writes it back, so two
sessions on one file never lose each other's work. Its rules are two
tables, `queueRules` and `jobRules`: a row per operation (start, pause,
stop, delete a queue; hold, release, alter, delete, abort, requeue a job)
and a column per state, each cell either what the operation does or the
`JBC$_` condition that refuses it. `NextJob` is the order jobs run in
(highest `/PRIORITY`, then on a printer queue the smallest, then first
submitted, in a started queue below its job limit, of the jobs the queue
suits: a printer queue's job waits for its form's stock to be mounted,
for the characteristics it asks for, for a lower-case printer if it is
`/LOWERCASE`, and for a size within `/BLOCK_LIMIT`, which
`PendingReasons` reports), `ReleaseDue` and `NextTime` are `/AFTER`'s clock, `Finish`
ends a job (retained by `/RETAIN`, or removed), and `Recover` and
`EndRuns` are what a session does about jobs another left running. The
package checks no access: that's `corevms`'s.

**The queue manager** is `corevms.QueueManager` (`queues.go`), the
session's, kept by the machine across the Systems INITIALIZE/MEMORY
makes. It runs here only while this session holds the database's manager
lock (`managerHere`, `startHere`); taking the lock recovers what the last
holder left (`recoverQueues`: queues as that holder left them, or all
stopped, as VMS's come back after a reboot, with `vax.queue.autostart`
false; executing jobs requeued if `/RESTART`, else ended `QUERESET`). `queueops.go` and `jobops.go` are
the operations, each checking privileges through the privilege gate
(7.14) and access through `internal/security`'s `CheckQueue` and
`CheckJob`, in VMS's order, before changing the database; `$SNDJBC`
(`sndjbc.go`) and DCL's queue commands both call them, and `$GETQUI`
(`getqui.go`) and `F$GETQUI` (`getquitext.go`) read the database as VMS's
items lay it out.

**The job controller** is `batch.go`. After every change to the
database, `settleJobs` starts what can start. A job starts as VMS's does:
`BeginLogin` checks the account as a non-interactive login (7.15), then
`$CREPRC`'s own code (7.10), called as the job controller
(`CreateRequest.jobController`, which may give anything), creates a
detached process named `BATCH_n` with the batch flag, the account's UIC,
`SYS$INPUT` NL:, and the log file as `SYS$OUTPUT` and `SYS$ERROR`,
created by the new process as its user, so the user's file protection
decides. `LogIn` makes it the account's, with the BATCH identifier
rather than INTERACTIVE and LOCAL, the queue's base priority, and the
job's or queue's CPU limit (`checkCPULimit` ends it `EXCPUTIM`). Its CLI
is DCL in batch mode (`dclshell/dclbatch.go`'s `runBatch`): the login
procedures, then each of the job's files at command level 0
(`Shell.batchBase`), its parameters P1 to P8, and LOGOUT's full report
at the end.

However the process ends, its deletion calls `completeBatchJob` (after it
has left the process table, so a requeued job's next run can take its
name): the job is finished in the database with the process's status,
`/NOKEEP`, `/DELETE`, and `/NOTIFY` are done (`/NOTIFY` writes to every
session logged in as the job's user, or in single-user govax to the
console), SYNCHRONIZE's waiters hear
(`dclshell/dclsync.go`), and the jobs settle again. An `/AFTER` time is a
timer like any other: the idle loop's `nextTimer` counts it, and
`pollQueueTimer`, from each scheduling call and from `HostIdle` (7.12),
releases what's due, so a job comes due at the prompt or during a WAIT.

**A session's end** can't leave a job's process running, since the
process goes with the session. `EndSessionJobs` ends this session's jobs
as a reboot ends VMS's: requeued to restart if `/RESTART`, else ended
`QUERESET`, and lets the manager's lock go; `cmd/govax` asks first at a
terminal. The next session's `ResumeQueueManager`, after STARTUP.COM,
starts the manager again if the database says it was started. A restarted
job begins with the file it was in, with `$RESTART` true and
`BATCH$RESTART` its last `SET RESTART_VALUE`.

**Printing** has no process either. On VMS a printer queue's job goes to
a *print symbiont*, a process that reads each file through RMS, lays it
out on the job's form, and writes it to the printer, whose driver folds
case, expands tabs, and cuts lines to the paper. govax's symbiont is the
package `internal/symbiont`, which knows nothing of RMS or the machine:
given a job (its files as readers of records, and the facts its flag,
burst, and trailer pages print), it returns the bytes VMS's symbiont and
driver sent the device, then those bytes as host text. When `settleJobs`
starts a print job, `startPrintJob` (`corevms/printjobs.go`) reads the
job's files as the job's owner, has the symbiont lay them out, and hands
each file's pages, one host file per copy, to the printer's host side,
`internal/hostprint`: the file is written in the printer's queue
directory and its command (`vax.printer.lpaN.command`) runs in the
background, so the session goes on while the host prints. Between
instructions, `pollPrintJobs` sees a command end and prints the next
file, or ends the job: a nonzero exit keeps the host file and ends the
job with `GOVAX-E-PRINTFAIL`, an OPCOM message telling the operators.
A *generic queue* holds jobs until `RouteGeneric`, called first by
`settleJobs`, moves each to an execution queue that is idle and suits
it. A started queue's symbiont holds its printer allocated
(`holdPrinters`), so a program's own writes to it need SHARE; such a
write goes through the same driver layer and prints when the program
closes the device (`printdirect.go`).

### 7.17 Interactive logins

On VMS, a user who presses Return at an idle terminal gets a process.
The terminal driver asks the job controller for one. The job controller
creates a detached process on the terminal, running LOGINOUT.EXE, with
the flag `PRC$M_INTER`. LOGINOUT asks for the username and password,
logs the process in, names it, and starts DCL, which reads commands from
the terminal until the user logs out (the book, section 23.2). govax
follows the same steps. Its job controller is Go code in process 1, as
for batch jobs (7.16), and a front end that has a line and a checked
login calls it (`corevms/interactive.go`).

**Terminal units.** A multiuser System has a set of terminal units,
TTA0 to TTA7, then TTB0, eight to a controller, as a DZ11 has eight
lines. There are as many units as `vax.multiuser.maxusers`
(`SetTerminalUnits`). The interactive limit, `F$GETSYI("IJOBLIM")`, is
apart from the units: it counts every interactive job, the console's
login among them, as VMS counts it, so it is one more than the units
until SET LOGINS/INTERACTIVE sets it. Each unit has a device
record from the start, so SHOW DEVICE lists every unit, as VMS lists
every line of its controllers. An idle unit has the record that VMS 7.1
showed for an idle line: online, no owner, and device type 0. The
console is `OPA0`, apart from the units. Single-user govax has no units.

**A login** (`System.StartInteractive`) runs these steps:

1. It checks the limits. With the interactive limit reached, the login
   is refused with `LOGIN-F-EXQUOTA`, or with `LOGIN-F-LOGDISABL` when
   the limit is 0, unless the account has OPER among its authorized
   privileges. With the MAXJOBS or MAXACCTJOBS of the account reached,
   it is refused with `USEREXC` or `ACNTEXC`.
2. It takes the lowest free unit, makes a `Terminal` on the line, and
   gives the device record the characteristics of a driven terminal (or
   the unit's changed permanent ones).
3. It creates the process as the job controller (`startLogin`, shared
   with batch jobs): detached, on the terminal, with `SYS$INPUT`,
   `SYS$OUTPUT`, and `SYS$ERROR` the terminal, the UIC of the account,
   and `PRC$M_INTER`.
4. It logs the process in (7.15) and names it with the username. If a
   process in the same UIC group already has that name, it uses the
   terminal name instead (`_TTA1:`), as step 10 of the book's
   description does.
5. It starts DCL as LOGINOUT's CLI. DCL writes the welcome (the logical
   name `SYS$WELCOME`, or govax's own line), the last-login lines, sets
   the home directory, runs the login procedures, and reads commands
   from the terminal (`dclshell/dclsession.go`).

**The class of a login.** A job records what kind of login made it
(`Job.Class`): local, remote, batch, or none, for a detached process.
The class decides what `$GETJPI` reports for every process of the job,
a subprocess included:

| Class | Rights | JPI$_JOBTYPE | JPI$_MODE |
|---|---|---|---|
| Local (the console) | INTERACTIVE, LOCAL | LOCAL (3) | INTERACTIVE |
| Remote (a network line) | INTERACTIVE, REMOTE | REMOTE (5) | INTERACTIVE |
| Batch | BATCH | BATCH (2) | BATCH |
| None (a detached process) | none | DETACHED (0) | OTHER |

The master process of an interactive job has CREPRC_FLAGS `%X400`
(`PRC$M_INTER`). A spawned subprocess has `%X1000` (`PRC$M_CLISPEC`).
SHOW USERS counts processes by these kinds, and never counts detached
ones.

**Interrupt keys at a terminal.** Ctrl/Y and Ctrl/C typed at a unit go
to the ASTs enabled on channels to that unit, and otherwise to the DCL
of the process that the terminal is attached to, which interrupts its
command as process 1's DCL does (7.13). Ctrl/T is noted, and its status
line is not yet supported.

**Logout.** However the master process of a session ends (LOGOUT, a
STOP, a hang-up), its deletion calls `completeInteractive`, after the
process has left the table. The Terminal leaves the System's table, the
unit gets the idle record again, and the line hangs up once its output
queue has drained, so the LOGOUT report reaches the user first. The unit
is free for the next login at once.

**Hang-up** (`corevms/hangup.go`). When a line hangs up, the System
notices at its next look at the terminals (`serviceHangUps`), before it
serves their reads. Every Ctrl/Y AST enabled on a channel to the
terminal is queued with SS$_HANGUP as its parameter. Every queued read
completes with SS$_HANGUP. The master process of the job that owns the
terminal is deleted with SS$_HANGUP as its final status, its
subprocesses first, a suspended one too. A read or write after the
hang-up also returns SS$_HANGUP.

**The test harness** (`internal/multitest`) logs users in on driven
virtual lines and types at each line from a script. A line is typed
when its terminal has a read armed and every process waits, so a run is
the same each time on the instruction-count clock.

### 7.18 A multiuser system

A multiuser govax is single-user govax with four pieces added, each
described in its own section. Follow one user's session through them:

- **A line** (7.19, 7.20). The SSH listener accepts a connection,
  checks the password against the authorization file and the break-in
  rules, and gives the connection one of the system's terminal units,
  TTA0 and up; the web listener gives a browser's WebSocket a unit
  TTW0 and up, and asks for the password in VMS's login dialog. The console's terminal, OPA0, is a line of the same kind, read
  from the host's keyboard (8.8).
- **A driver** (7.12, 8.5). Each unit's terminal driver edits and
  echoes what is typed, queues output, and turns Ctrl/C, Ctrl/Y, Ctrl/T,
  and Ctrl/O into what VMS makes of them. The single-user console uses
  the same driver, so a line is edited the same way in either mode.
- **A login** (7.17). The job controller creates an interactive process
  at the unit and runs LOGINOUT's steps in it: the account's checks,
  the password's expiration (7.15), the welcome, the login procedures,
  and DCL at the terminal (7.11).
- **The system around them** (this section). Process 1 gives up the
  console and becomes the job controller, a loop steps the machine for
  every process, the console is a terminal that users log in at in
  turn, and the operator, alone, can shut the system down. Messages pass
  between the operator and users as broadcasts and through OPCOM
  (7.21); a user's debugger stops only that user's program (7.22); and
  a user's plain MOUNT makes a volume private to their job (9.2).

What a session's process then does, it does as any process does: the
scheduler (7.5) shares the CPU among every session's images and DCL,
and the privileges and protection of 7.14 and 9.13 keep users' files
apart.

`govax --multiuser` runs govax as a system rather than as a console
(`cmd/govax/multiuser.go`). It boots as single-user govax does: process
1 runs STARTUP.COM, and the queue manager starts. Then four things
change.

**Process 1 becomes the job controller** (`Console.BecomeJobController`,
corevms's `BecomeJobController`). It takes the name `JOB_CONTROL`, gives
up the console's terminal (the Terminal leaves the System's table, and
its `JPI$_TERMINAL` is empty), and its job is marked as the controller's,
so `$GETJPI` reports it as a detached process (`JPI$_MODE` OTHER) and
SHOW USERS doesn't count it. On VMS, JOB_CONTROL is a detached process
that hibernates until a terminal or a queue needs it (the book, section
23.1). govax's job controller is Go code that the front ends call, so
process 1 only hibernates, for good: `System.Park` puts it in HIB with a
wait that only `ReclaimCPU` ends. The idle path's retries skip it.

**The main goroutine runs the system loop** (`Interpreter.RunSystem`,
`dclshell/runsystem.go`). In single-user govax, process 1's DCL drives
the machine: it runs commands and lends the CPU to the others between
them (7.12). A multiuser system has no such driver, because a session
waiting at a prompt or an INQUIRE must not stop the others. The loop
repeats these steps:

1. It looks at what happened outside the machine: keys, hang-ups, host
   programs (`PollEvents`, `pollHostJobs`).
2. It asks its caller whether to stop: a shutdown request, or, in the
   test harness, the end of the scripts.
3. It steps the engine 10,000 instructions, whichever process the
   scheduler chooses.
4. When no process is computable, the scheduler's idle path calls the
   loop's hook (`System.IdleHook`), which asks the caller again, and
   then waits for the wake-up or the next timer (7.6).

Nothing new hands the CPU over. Each session's DCL runs on a goroutine
of its own and is entered from the engine through its CLI's shim (7.11),
so whoever steps the engine runs every session's DCL too, one thing at a
time. A failure inside the loop (a HALT in kernel mode, a machine check)
is reported as a run's stop is, and govax exits with status 1.

**The console is a terminal like the others** (`System.ConsoleReturns`,
`corevms/consoleline.go`; `internal/consoledialog`). The host terminal
becomes a driven line (`cmd/govax/hostkeyline.go`): it is raw for the
system's life, with the host's output processing off, and its keys go
either to the govax terminal driver (8.5), which edits and echoes for
the session logged in there, or, while no one is, to the console's
login dialog. A VMS console is a terminal that users log in at and out
of in turn, and so is govax's:

- **No one is logged in at boot**, unless `--user` (or
  `GOVAX_DEFAULT_USER`) names an account, which is logged in at once,
  without a password (`System.StartConsoleSession`). The console writes
  nothing while it waits, as VMS's doesn't.
- **A Return starts VMS's login dialog** (`consoledialog.Dialog`, which
  runs `internal/logindialog`'s state machine on the line, as the web
  listener does at a browser's line, 7.20). Its tries are checked
  through the one break-in `Checker` that the listeners share, by the
  console's rules (`Checker.CheckConsole`, `corevms.CheckConsoleLogin`):
  an account with no password logs in without one, failures are counted
  for the terminal sources `_OPA0:` and `_OPA0:USERNAME`, and SYSTEM
  logs in even under evasion or with DISUSER set, as the Guide to
  System Security has it, with `%GOVAX-W-DISUSER` after its welcome.
  The dialog's goroutine may not touch the machine, so the login is
  posted (`System.PostConsoleLogin`) and the machine runs it, held to
  the interactive limit (`console.LoginAtConsole`).
- **LOGOUT, or a STOP of the session's process, gives the line back**
  rather than hanging it up (`ReturnableLine`): the session's process is
  deleted as at any terminal, the line's last output drains, and the
  dialog is told (`Released`) and waits for the next Return. Each login
  is an interactive process on the console's device rather than a unit,
  through the same steps as any other (7.17), and the interactive limit
  counts it.
- **While no one is logged in**, what the console is sent (OPCOM's
  messages, broadcasts to OPA0:, the shutdown's lines) goes to the
  dialog's writer (`System.SetIdleConsole`), which shows it on rows of
  its own, as VMS's console does.

With `vax.console.logout.shutdown` true the console is instead the one
session of `--user`'s account for the system's life, logged in at boot,
its LOGOUT the system's shutdown (below). STARTUP.COM defines the
console's device record by the name that `TT` translates to, so the
record is `OPA0` here, and the record stays when a session ends. The
machine's clock is always the host's.

**SET DEBUG's trace goes through the console's driver**
(`System.ConsoleMessages`, `corevms/consolemsg.go`). With the host's
output processing off, a trace line written straight to the host
terminal would end in a line feed with no carriage return. It would also
be written over a program's output, because a program's terminal write
("line feed, text, carriage return") leaves the cursor at the start of
the row its text is on. So once the operator's session starts, the CPU's
debug writer hands each complete line to OPA0's driver. The driver puts
the line on a new row unless the cursor is at the start of an empty one,
ends it with a carriage return and a line feed (a carriage return alone
after the last line), and shows a line being typed again below it. Until
something else is written, the driver remembers that the cursor is on
the message's row, and output that does not start with a line feed of
its own gets one first. So the next line is written below the message,
whether it is a program's write or DCL's ("text, carriage return, line
feed"), with no blank row between.

Every process's trace comes to that one console, so each line starts
with the PID of the process that was current when the line was begun,
or `00000000` when no process was:

```
00000302 DEBUG(DCL): parsing "WRITE SYS$OUTPUT \"HELLO\""
```

**Commands that work the machine are refused.** ASM,
INITIALIZE/MEMORY, INITIALIZE/VAX, and SET QUANTUM would run the machine
from one session's goroutine, which stops everyone else, or make the
system again, which deletes everyone else. Every session, the
operator's included, gets `%GOVAX-E-NOTMULTI` for them (`ProcessOneOnly`
asks `Interpreter.Multiuser`, which asks whether process 1 is the job
controller). RUN/DEBUG is not refused: the image runs under a debugger
session of the process's own, which runs on the process's command
interpreter and hands the CPU to the image an instruction at a time, so
that the other processes run while it waits at DBG>.

**Some commands are the operator's.** SET DEBUG, SET RADIX, and SET
EDITOR change govax itself or read what is every user's. DCL's dispatch refuses them with
`%GOVAX-E-NOTOPER` in every session but the console session
(`Interpreter.OperatorOnly`, `dclshell/operator.go`;
`Environment.IsConsoleSession`). Since any user may log in at the
console, they also need SYSPRV there (a privilege rule,
`CommandPrivilege("OPERATOR")`; `%GOVAX-E-OPERPRIV` otherwise). SET VERBOSE becomes each session's
own, kept in its Shell rather than the Machine.

**The host is the operator's too.** The system turns
`System.HostRequiresSYSPRV` on as process 1 becomes the job controller,
so a host file or program needs SYSPRV, whatever the configuration
says. A SPAWN/HOST program runs at the host's terminal, so it is
refused with `%GOVAX-E-NOTREMOTE` at any terminal but the console
(`Interpreter.Remote`). EDIT runs its editor at the user's own
terminal: `Interpreter.TerminalLender` returns the console's lender at
the console and, elsewhere, the line's (`Terminal.HostProgramRunner`),
if the line can run a host program. An SSH session with a pty can: its
line (`sshline.Line.RunHostProgram`) starts the editor on a host
pseudo-terminal (`internal/hostpty`) and relays, the client's keys to
the editor and the editor's output to the client, until it ends. Either
way the editor runs as offloaded work (`dclcmd.OffloadHostProgram`),
its process waiting in the scheduler while the others run, and a
process deleted meanwhile hangs the editor up (SIGHUP, then SIGKILL). A SPAWN/HOST/NOWAIT program belongs to
the DCL that started it (its Shell): only that DCL polls it and shows
its output, and the program is killed when that process logs out or is
deleted (`endShellHostJobs`). The system loop's own poll runs with
process 1's Shell, and so finds only process 1's programs.

**Room for the sessions.** Before the loop starts, `checkCapacity`
checks that the free pages of the S0 pool (5.5) hold a session for each
of `vax.multiuser.maxusers` users and the console. A session is what a
new process takes of the pool (`ProcessS0Pages`: page tables, stacks,
and PCB, 215 pages with STARTUP.COM's sizes) and a page for its CLI.

**Shutting down** (`corevms/shutdown.go`, `dclshell/shutdown.go`). The
operator shuts the system down with SYSMAN's SHUTDOWN NODE (below). The
console session's LOGOUT shuts it down at once only when
`vax.console.logout.shutdown` is true (`LogoutShutsDown`), as for a
system being tested, since it warns no one; otherwise LOGOUT only logs
the session out, and LOGOUT/SHUTDOWN is refused with
`%GOVAX-E-USESYSMAN`. Allowed, it needs SYSPRV among its current privileges (a
privilege rule, `CommandPrivilege("SHUTDOWN")`; `%GOVAX-E-SHUTPRIV`
otherwise), which is why govax starts a multiuser system only for a
console account authorized SYSPRV or SETPRV. It asks the operator
first, and a Yes sets the System's shutdown request: an atomic flag that also raises the wake-up.
So do the end of the console's input (its line hanging up, which for
any other session deletes the session) and SIGTERM or SIGHUP, which
arrive on goroutines of their own and touch nothing else of the
machine. The console session's DCL, if someone is logged in there,
then holds, with no prompt, in a wait that nothing ends
(`holdForShutdown`). The loop sees the request
and returns, and the main goroutine runs `Interpreter.ShutDown`:

1. Every other session is sent `%GOVAX-I-SHUTDOWN` and marked for
   deletion, and the loop runs again until they are gone, so that each
   line hangs up after its output has drained.
2. The batch jobs are ended, as single-user govax ends them (7.16), and
   every other process is deleted the same way.
3. Process 1, which is SYSTEM, runs the site's procedure
   `SYS$MANAGER:SYSHUTDWN.COM`, its output going to the console (to
   the dialog's writer while no one is logged in there). VMS's
   SHUTDOWN.COM runs a procedure of that name at the same point.
4. The console session, if any, is deleted last, with no LOGOUT
   report.

Each group gets 10 seconds of the host's time, after which what is left
is deleted at once (`DeleteNow`), so a process whose deletion never runs
can't keep govax from ending. Then `run`'s deferred calls close the
files and dismount the volumes, as for any session's end.

**SHUTDOWN NODE** (`internal/sysman`'s `shutdown.go`,
`dclshell/nodeshutdown.go`, `corevms/nodeshutdown.go`) is the other way
down, VMS's: SYSMAN, run by an operator at any terminal, checks the
command, and DCL makes the countdown a subprocess of the process that
asked (`SYSTEM_1`), as VMS's SHUTDOWN.COM runs in one. The subprocess
defines `SHUTDOWN$TIME` in the system table, warns every terminal at
once and each time the minutes left halve (12, 6, 3, 2, 1, 0), as
REPLY/ALL/SHUTDOWN/BELL warns them, and from 6 minutes sets the
interactive limit to 0 so that only operators log in. At 0 it sends the
audit server's alarm and OPCOM's word that the operator asked for the
shutdown, and asks for the shutdown above (`RequestNodeShutdown`),
which then tells the sessions nothing more and ends with the console's
`SYSTEM SHUTDOWN COMPLETE - use console to halt system`. Deleting the
subprocess (STOP, or its owner's logout) cancels the shutdown, as on
VMS. A minute of the countdown is the host's minute.

**The operator's reports** (`corevms/report.go`). With `--verbose`, the
web listener's refusals and events are reported to the operator as
govax's messages (`%GOVAX-W-WEBHOST`, ...). The listener's goroutines
post each one (`System.PostOperatorReport`), and the machine sends it
with the security alarms: an OPCOM message of the NETWORK class while
someone is logged in at the console, else at the waiting console, else
on standard output.

**The test harness** runs this way too (`multitest.Options.System`, or
the environment variable that `TestSystemMode` sets to run the whole
package again): process 1 becomes JOB_CONTROL, `RunSystem` steps the
machine, and its stop callback types each script's next line. The
console session runs on a virtual line named OPA0. With
`multitest.Options.ConsoleDialog` the console has its login dialog, as
cmd/govax runs it, on a driven line that a test types at
(`System.Console`).

### 7.19 Logins over SSH

VMS reaches its users through terminal lines: a serial line, a LAT or
TELNET session. govax reaches them through SSH. A connection becomes a
line, and from there a login is the one that 7.17 describes.

**The listener** (`internal/sshline`, the only package that imports
the `ssh` package). `cmd/govax` starts it once the system is up, at
the address and port that `--ssh` (or `vax.multiuser.ssh`) names, with the host key
(`sshline.LoadHostKey`, made on first use) and four functions of the
System's: the password check, the login, the banner, and, on a
headless system, the event log. Each connection runs on a goroutine of
its own and never touches the machine:

1. The SSH handshake and the password, within 60 seconds of the
   connection. At most 10 connections wait at this stage, and 3 from one
   address.
2. One session channel, with an optional `pty-req` (the terminal type
   and window size) and a `shell` request. Every other request is
   refused, a command (`exec`) included.
3. At `shell`, the connection becomes an `sshline.Line`, a `KeyLine`
   (8.5): the channel's data is pushed to the terminal driver as keys,
   and what the driver writes goes to the channel. A session with no pty
   is a script's: the line reports no echo (TT$M_NOECHO at login), and
   its LF ends a line as a CR does.
4. The connection's goroutine posts the login (`System.PostLogin`) and
   waits for the answer.

**The login is the machine's.** `PostLogin` queues the request and
raises the wake-up; the system loop serves the queue when it polls its
events (`serviceLogins`, as it starts batch jobs), with the
`BeginLogin` and `StartInteractive` of 7.17, as a remote login
(`JobRemote`). A refusal (`EXQUOTA`, `USEREXC`, the shutdown) goes back
to the connection, which writes it and closes with exit status 1. At
shutdown, `CloseLogins` refuses every request that waits and every
later one, so no connection waits forever.

**The password check** (`corevms.CheckRemoteLogin`) reads the
authorization file afresh for each try (its writes are whole-file
renames). It refuses an account that is DISUSER, has no password, is
AUTOLOGIN, has a CLI other than DCL, has expired, or is flagged
PWD_EXPIRED; an expired password passes, to be changed at the session's
terminal. When the listener starts and no
account would pass (`RemoteLoginPossible`), it warns
`%GOVAX-W-NOREMOTE`. Every path costs one Argon2id
check: an unknown or refused account is checked against a decoy hash,
so the time doesn't reveal which accounts exist. Checks run one at a
time across the server, and every refusal waits 2 seconds before its
reply.

**The break-in database** (`internal/breakin`'s `Checker`, made once
by `cmd/govax`'s `newChecker` and shared by every listener, so that a
guesser gains nothing by moving from SSH to the web terminal) follows
the rules of the *Guide to System Security* (section 5.7), with the
LGI_ system parameters (`vax.sysgen.lgi_*`). A source is the client's
address and the username. Each failure is recorded with an expiry of
LGI_BRK_TMO seconds from the first failure, extended by LGI_BRK_TMO for
each further failure: the source is a *suspect*. Past LGI_BRK_LIM
failures it is an *intruder*, in evasion for LGI_HID_TIM seconds times
a random factor from 1 to 1.5, and its expiry is moved to the evasion's
end, as VMS 7.1's was. During evasion, a try from the source is refused
before its password is checked, with the same reply and delay as a
wrong password. Failures for unknown usernames count against the
address alone, and their evasion refuses the whole address. A refused
account (DISUSER, for one) counts as a failure too, as VMS counts it.
With LGI_BRK_DISUSER, an evasion of an account's source also sets the
account's DISUSER flag in the authorization file. The database is a map
in memory, lost at shutdown.

The System is given the Checker as its intrusion database
(`System.SetIntrusionDatabase`, `corevms/intrusion.go`), the only way
the machine reaches it (`dclcmd/intrusion.go`): SHOW INTRUSION, which
needs SECURITY, lists its sources, each of class `NETWORK` and named
`address::USERNAME` (or `address::` for the unknown usernames), and
DELETE/INTRUSION_RECORD, which needs CMKRNL too, removes one, ending
its evasion.

**The account's count.** Apart from the sources, each failure for an
account that exists is counted in its authorization record
(`uaf.File.NoteLoginFailure`, which `cmd/govax`'s password check
calls, the file changed under its lock), as VMS's LOGINOUT counts it. The
account's next interactive login reports `N failures since last
successful login` after its last-login lines and clears the count,
unless the account has DISREPORT; F$GETJPI's `LOGIN_FAILURES` gives the
count that the login reported.

**Window changes and hang-ups.** A `window-change` request sets the
line's size and a flag that the System takes when it polls
(`serviceResizes`), so that a session waiting at its prompt gets its new
width and page length at once. The connection's end is the line's
hang-up (7.17). So is a client that answers none of 3 keep-alives
(`keepalive@openssh.com`, every 30 seconds). govax's own hang-up of
the line never waits on the client: it is called on the machine's
goroutine, so the exit status and the channel's close are written on a
goroutine of their own, and the connection is closed 2 seconds later
whatever the client has done (`sshline.Line.close`), which also ends
any output still waiting for a client that stopped reading. And so is
the idle timeout
(`corevms/idlelogout.go`): a terminal whose read has been armed, with no
key typed, for `vax.multiuser.idle` minutes of host time is written
`%GOVAX-W-IDLE` and closed. A running program never has an armed read,
so it is never idle.

**A host program at the line** (`sshline/relay.go`). EDIT at an SSH
terminal with a pty runs the editor on a host pseudo-terminal
(`internal/hostpty`), of the window's size, with the client's `TERM`.
While it runs, the pump writes the keys to the pseudo-terminal, not
the driver, and what the editor writes goes to the channel (7.18).

**A headless system** (`cmd/govax/headless.go`) has no console
session. The system loop runs until a signal requests the shutdown, and
the listener's events (logins, refusals, failures, evasion) are logged
to standard output with the time.

### 7.20 Logins from a browser

A VMS terminal that nobody is logged in at waits for a key. Return
starts LOGINOUT's dialog: the announcement, `Username:`, `Password:`,
and after a failure the terminal waits again. govax's web terminal is
such a terminal in a browser: a page with a VT100 on it, and a
WebSocket between the page and govax for the line.

**The listener** (`internal/webline`, the only package that imports
`net/http` and `crypto/tls`). `cmd/govax` starts it with `--web` (or
`vax.multiuser.web`) in a multiuser system.
It serves the page's files, which are embedded in govax, and one
upgrade, `/terminal`, to a WebSocket (`internal/websocket`, govax's
own RFC 6455). The upgrade is refused unless the request names a host
the server answers to and comes from the server's own page (or an
origin that `vax.web.origins` names), so that a page elsewhere can't
open a terminal with its visitor's browser. Off the loopback address the
server speaks HTTPS (`webline/certificate.go`). As for SSH, at most so
many connections wait before their login, a few from one address, each
for a limited time, and each connection runs on goroutines of its own
that never touch the machine. The refusals that usually mean the
configuration needs fixing (an unknown host, an origin, a failed TLS
handshake, read from the HTTP server's error log, and the limits) are
`webline.Problem`s, which the operator sees only with `--verbose`
(7.18's operator's reports) or in a headless system's log.

**A WebSocket as a line.** Each WebSocket is a `webline.Line`, a
`KeyLine` (8.5) as an SSH session is. The page's binary messages are
keys; its text messages are control, the screen's size above all
(`{"size":[80,24]}`, at the start and at each resize, which reaches
the unit as an SSH window change does). govax's binary messages are the
terminal's output. A session's end is a text message that says why
(`loggedout`, `refused`, `shutdown`) and the close frame (1000, 1008,
1001), from which the page tells its user what happened. The units are
TTW0 and up, from the pool that `vax.multiuser.maxusers` limits.

**The dialog before the login.** SSH carries the password in its own
protocol; a web line carries only keys, so govax asks for the password
as VMS does at a terminal. `internal/logindialog` is the dialog as a
state machine: keys in, bytes out, and a clock (`Dialog`'s `Key`,
`Tick`, `Verdict`, and `Deadline`), with the username edited as on a
hardcopy terminal (DEL shows what it erases between backslashes), held
to the probes of VMS 7.1's dialog. `webline/dialog.go` runs it on the
connection's goroutine. Return, or Ctrl/C, Ctrl/Y, or Ctrl/Z, starts
it; each try goes to the shared Checker (7.19), whose refusal is the
dialog's `User authorization failure`; after LGI_RETRY_LIM tries, or
LGI_RETRY_TMO seconds with no answer, the line is closed. The dialog
clears the password from memory after each check. Only a dialog that
succeeds reaches the machine: the connection posts the login
(`System.PostLogin`) as SSH's does, and from there it is 7.17's login.

**The page** (`internal/webline/static`) is plain JavaScript modules,
with no build step. Its VT100 (`static/vt100/`) takes the host's bytes
to a screen and its modes, and the keys to the codes a VT100 would
send; it is held to `internal/vtscreen`, Go's VT100 model, byte for
byte (`TestVT100CrossCheck`). The rest draws the screen, reads the
keyboard and the on-screen keypad, pastes, keeps the lines that scroll
off the screen's top to scroll back to (the page's, not the VT100's:
the core hands each one over, `Screen.scrolledOff`, and the view draws
kept lines in the screen's rows), and keeps the settings in the
browser's storage. The server's Content Security Policy lets the
page run only its own files. Leaving the page closes its WebSocket
(`pagehide`), which govax sees as the line's hang-up (7.17), even when
the browser keeps the page to go back to.

**Hang-ups and writes.** A WebSocket ping every 30 seconds, answered
or not, is the keep-alive, and each write to the browser has a deadline
of the keep-alive's limit; a write that fails closes the connection,
which is the line's hang-up. govax's own hang-up of the line never
waits on the browser: the state message and the close frame are written
on a goroutine of their own, and the connection is closed 2 seconds
later whatever the browser has done (`webline.Line.close`).

### 7.21 Broadcasts and the operator

A user at a terminal hears from the rest of the system through
*broadcasts*: the operator's REPLY, OPCOM's messages to an operator
terminal, the notice that a batch job or a subprocess has ended, the
shutdown warning, and Ctrl/T's status line. Each arrives whatever the
terminal is doing, including in the middle of a line that the user is
typing. This section follows a broadcast from its sender to the screen,
and then describes OPCOM, which carries messages the other way, from
users to the operators.

**A broadcast is a write that breaks through** (`corevms/broadcast.go`).
On VMS, the `$BRKTHRU` service writes the message to each terminal with
`IO$_WRITEVBLK` and three modifiers:

- `IO$M_BREAKTHRU`: a read in progress doesn't hold the write back;
- `IO$M_CANCTRLO`: Ctrl/O, if the user turned output off, is turned
  back on first, so that the message is seen;
- `IO$M_REFRESH`: after the message, the prompt and what has been typed
  of the line are written again, so that the user can go on typing.

The driver of a driven terminal (8.5) has all three, so
`System.breakThrough` is a driver write with the three options. An
ordinary write waits while a read has a key in its line. A breakthrough
write goes out at once, on a row of its own. Then the driver asks the
line editor (`ttline`) to redisplay the prompt and the line, and the
read goes on. The console of single-user govax isn't driven: the host
edits its lines, so a broadcast there is an ordinary write.

**Who sends to whom.** `$BRKTHRU`'s SNDTYP argument chooses the targets
(`breakthroughTargets`, `corevms/operator.go`): the caller's own
terminal, one named terminal, the terminals of one user's interactive
jobs, every interactive job's terminal, or every terminal. A target
that belongs to another user needs OPER, and so do the last two kinds.
A terminal unit with no session counts as reached. The I/O status block
counts the terminals reached in its first longword's high word, and the
terminals that refused the message in its second longword's high word.
Its status is SS$_DEVOFFLINE when no terminal was reached, and
SS$_NORMAL otherwise. Each terminal reached is one buffered I/O for the
sender, as each would be a `$QIO` of its own on VMS; a terminal that
refused the message is none.

**Who refuses a broadcast.** Each broadcast has a class: $BRKTHRU's
REQID, a BRK$C_ value such as GENERAL, QUEUE, or OPCOM. A terminal
refuses a broadcast when it is set NOBROADCAST (`TT$M_NOBRDCST` in its
device record), whatever the class, or when SET BROADCAST turned the
class off there. The classes that are off belong to the `Terminal`, as
NOBROADCAST does, so the sender checks each target's own setting. Each
session gets a new `Terminal`, so each login starts with every class
on, as on VMS.

**govax's own notices** (`System.notice`). The messages that govax
itself sends are breakthrough writes with one more rule: each starts on
a row of its own even when no line is being typed (`writeOpts.ownRow`).
If the cursor is in the middle of a row, such as after the prompt, the
driver writes CR LF first, and otherwise CR. This is how VMS 7.1's
messages looked in the probes. The notices and their classes are the
following:

| Notice | Class | Sent by |
| --- | --- | --- |
| REPLY's message | GENERAL, URGENT, or SHUTDOWN | `corevms/reply.go` |
| REPLY's notice to its sender | GENERAL | `corevms/reply.go` |
| OPCOM's message | OPCOM | `corevms/opcom.go` |
| SUBMIT/NOTIFY's job completion | QUEUE | `notifyJob`, `corevms/batch.go` |
| SPAWN/NOTIFY's subprocess completion | DCL | `completeSpawn`, `corevms/spawn.go` |
| Ctrl/T's status line | DCL | `corevms/ctrlt.go` |
| The shutdown warning | SHUTDOWN | `NotifySessions`, `corevms/shutdown.go` |

REPLY's message and OPCOM's message each end with a blank row, as VMS's
did.

**OPCOM** (`corevms/opcom.go`). On VMS, OPCOM is a process. `$SNDOPR`
sends it a message through a mailbox, and OPCOM writes the message to
the operator terminals with `$BRKTHRU`. govax has no OPCOM process.
`$SNDOPR`, REPLY's operator qualifiers, and REQUEST call Go code in the
caller's process, which keeps OPCOM's state in the System
(`System.Operator`):

- the classes the console is enabled for (every class but REPLY and
  SOFTWARE at first, kept across logins);
- the classes each other terminal is enabled for, from its
  REPLY/ENABLE until its session ends (`endOperator`);
- the requests that wait for an answer, each with its number;
- the state of the operator log file.

`opcomSend` writes a message, under OPCOM's banner and a bell, to every
terminal that is enabled for one of the message's classes, as a notice
of class OPCOM. A system with no console session (`--headless`) has no
terminal for the console's classes, so those messages go to
`System.ConsoleLog`, which is govax's standard output. Every message is
also written to `SYS$MANAGER:OPERATOR.LOG`, through process 1's RMS
session. The file is opened, appended to, and closed for each message,
so that a crash loses nothing. The first message after the system
starts creates a new version, which opens, as VMS's does, with
"Logfile has been initialized by operator" and the log's operator
status, written to the file alone. REPLY/LOG and /NOLOG close it, with
"Logfile was closed by operator". A multiuser shutdown
(`System.OperatorShutdown`, called by dclshell's `ShutDown` after the
site's SYSHUTDWN.COM) sends OPCOM's "shutdown was requested by the
operator", closes the log, and disables the console as an operator;
single-user govax's end (`CloseOperatorLog`) writes the closing record
to the file only.

**Requests.** REQUEST/REPLY creates a numbered request
(`Environment.Request`) and then waits as SYNCHRONIZE does, while the
other processes run. The operator's
REPLY/PENDING, /TO, or /ABORT (`corevms/opcomreply.go`) puts an answer
on the request, and REQUEST displays each answer as it arrives. REPLY/TO
and /ABORT end the wait. A Ctrl/C during the wait asks for another
message, and a Ctrl/Z there cancels the request. A request that no
operator terminal is enabled for is answered at once, "No operator
coverage".

**The interactive limit.** SET LOGINS/INTERACTIVE sets the limit that
the job controller checks at each login (7.17), apart from the number
of terminal units (`SetInteractiveLimit`, `corevms/interactive.go`). An
account that is authorized OPER passes it.

### 7.22 The debugger in a process

The debugger (`internal/debugger`) is one set of commands, modeled on
the VMS debugger, that works on one of two *targets* (`target.go`):

- **The machine target** is the emulated VAX as a whole: the CPU and
  memory in kernel mode, process 1's images, and a run loop that steps
  the whole machine, every process scheduled. Single-user govax's DEBUG
  and RUN/DEBUG use it, and so does SYSDEBUG.
- **A process target** is one process that has a command interpreter
  (a multiuser session, a subprocess, a batch job): its image's
  registers, its memory as the image can reach it, and its own images'
  symbols. RUN/DEBUG, or RUN of an image linked `/DEBUG`, in such a
  process gives it a debugger session of its own.

Every command is one piece of code for both targets. Where they differ,
the command asks the target: what one instruction is, whose CPU it is,
and how memory is read.

**Two kinds of session.** A session is the VMS debugger's or the
machine debugger's, whichever target it has. SYSDEBUG (or DEBUG/SYSTEM)
opens the machine debugger's, with the `SYSDBG>` prompt. Its session alone
has govax's commands about the machine itself (SHOW TB, SET PTE, SET
PROCESS, ASM, ...), which `classes.go` lists. Every other session,
single-user DEBUG's included, refuses them with `%DEBUG-E-SYNTAX` and a
second line naming SYSDEBUG. HELP follows suit: `DBG$HELP.HLB` has a
SYSDEBUG module with every command and a DEBUG module without the
machine's, which `go generate` derives from it (`internal/bootdata`'s
`dbghelp.go`), and each session reads its own.

**Running the image.** The machine target's run loop owns the engine:
GO calls `Step` until a breakpoint or the program's end. A process
target can't do that, because the scheduler runs every process. Its
session runs instead on the process's command interpreter, inside the
RUN command, and drives the image as a coroutine of the process
(`dclshell`'s `dbgprocess.go`, `machine`'s `processdebug.go`):

1. To run the image's next instruction, the session hands the CPU back
   to the engine. The engine runs the instruction when the scheduler
   gives the process the CPU, the other processes running meanwhile.
2. When the process is again at an instruction boundary in user mode
   (`AfterInstruction`), the engine hands the CPU back to the session,
   which checks its eventpoints and decides whether to go on.
3. At the `DBG>` prompt the session reads the terminal as DCL does at
   its own prompt. The process waits in the scheduler, its image
   stopped where it was, and other users' programs run.

Code in the inner modes (a system service, a shim) runs as part of the
instruction that called it, so STEP steps over a service as one
instruction, as the VMS debugger does.

**Eventpoints are checks, not patches.** A breakpoint isn't a BPT
instruction written into the program. Every kind of eventpoint
(breakpoints, tracepoints, watchpoints, STEP's stopping points) is a
check that the session makes at each instruction boundary of its own
process. A BPT written into a shareable image's page would stop every
process that runs that page. A check stops only the process whose
session set it, so two users can debug programs that share an image
without stopping each other.

**Memory with the process's protection.** A process target reads memory
in user mode, through the process's own page tables, so a page that the
image can't read (system space, for example) is `%DEBUG-E-NOACCESSR`.
DEPOSIT writes a page that the image can write. It also writes the
image's own private read-only pages, its code, as the VMS debugger does
when it patches a program. A shared page that the image can't write is
`%DEBUG-E-NOACCESSW`. The registers are the image's own. A DEPOSIT to the
PSL reaches only its low word, the PSW, which the program may change
itself, and a PSW that REI would refuse (any of bits 8 to 15 set) is
refused.

**The session's output** is the process's SYS$OUTPUT, written through its
command interpreter a line at a time. If the terminal can't take a line
yet, the process waits before it reads its next `DBG>` line, so the
output always precedes the prompt.

**SYSDEBUG in a multiuser system.** Only the operator, at the console
session and with CMKRNL, can give SYSDEBUG. The console session asks the
system loop for it (`dclshell`'s `sysdebug.go`). The loop stops stepping
the machine, takes the CPU back for process 1, which it had parked, and
runs the machine debugger there, its input and output at the operator's
terminal. While its `SYSDBG>` prompt waits, the whole machine stands
still: no process runs, and keys typed at other terminals wait. GO, STEP,
and CALL run the machine, every process scheduled, until the run stops.
At EXIT the console session's SYSDEBUG command completes, and the system
runs again.

**DEBUG after Ctrl/Y.** A program that Ctrl/Y interrupted at DCL's prompt
can be handed to a debugger with DEBUG (section 7.13). In a session or a
subprocess, DCL arms the process's debugger to take the image when the
Ctrl/Y AST returns to it. In single-user process 1, the debugger starts
on the paused image once the command that ran it has stopped.

### 7.23 What's VMS's and what isn't

- **The scheduler is Go**, called between instructions, not a software
  interrupt at IPL 3; ASTLVL and the AST delivery interrupt aren't used
  (7.7). A program sees the same choices, in instructions rather than time.
- **No swapping**, and no outswapped states; no paging waits (section 6).
- **The null process is a record, not a process**: idle time is spent
  moving the clock to the next timer or waiting in the host, and the
  record is charged whatever no process was (7.6). CPU time is measured,
  not sampled at clock ticks, and time spent servicing interrupts is the
  current process's.
- **No automatic priority or quantum adjustment** beyond the boosts and
  their decay; no IOTA charge for each wait.
- **DCL's commands are Go, not images** (7.11). A long one gives the
  CPU up at yield points, each slice of `vax.command.slice` counting as
  a quantum, and a compile runs on the host beside the machine. Neither
  is charged to the process as CPU time.
- **The process header, the PCB, the JIB, and the AST queue are in Go**
  (but for the hardware PCB, in a page of its own), so a privileged
  program reading VMS's structures directly finds nothing.
- **A new process gets no boost**, and a LIB$SPAWN parent hears of its
  subprocess's end directly, not through a mailbox (7.10, 7.11).
- **Every process's DCL is the console's**, in Go, on a goroutine of its
  own; there is no CLI image in P1, and LOGINOUT is a name, not an image.
- **At most 255 processes**, and the PID's layout is govax's choice in
  VMS 7's form (7.2).
- **Accounts without the rest of LOGINOUT** (7.15, 7.17): no access
  times, login failure counts, generated or secondary passwords, or
  password dictionary; the history list in the record, not a file of
  its own. The privilege checks are VMS 7.1's (7.14), but
  `$SETIME`, `$MOUNT`, `$DISMOU`, and the rights and UAF services aren't
  there to make theirs; the known file list lasts for the session, and of
  INSTALL's attributes only the privileges do anything (any entry makes a
  shareable image usable by a privileged image).
- **SSH and the web, not terminal lines** (7.19, 7.20): remote users
  log in with an SSH client, whose protocol asks for the password, or
  from a browser, where govax runs LOGINOUT's dialog itself before any
  process exists. Break-in evasion has VMS's rules, SHOW INTRUSION and
  DELETE/INTRUSION_RECORD show and change its database, and its events
  are security alarms (`corevms/alarm.go`); every source is of class
  NETWORK, since there are no terminal servers or dial-up lines.
- **Interactive logins without LOGINOUT's image** (7.17): the job
  controller and LOGINOUT are Go in process 1. A unit is free at once
  after a logout, where VMS keeps a dial-up line for 2 seconds.
  Out-of-band ASTs are accepted and never delivered.
- **No OPCOM process** (7.21): OPCOM's work is Go code in the process
  that asks for it, not a process that reads a mailbox. `$BRKTHRU` has
  no broadcast mailboxes (BRDCSTMBX) and none of its screen formatting.
- **No QUEUE_MANAGER process, and JOB_CONTROL only in name** (7.16,
  7.17, 7.18): in a multiuser system process 1 is named JOB_CONTROL and
  hibernates, but the job controller's work is Go code that runs for it;
  in single-user govax there is no such process. The batch system
  is Go code in the session that holds the queue database's lock, and its
  jobs end with the session that runs them, to be restarted by the next.
  Batch, printer, and generic printer queues; no server or terminal
  queues. The print symbiont is Go too (7.16), and a printer prints by
  running a host command.

## 8. I/O

A VMS program never touches a device's registers. It asks VMS for a
*channel* to a device by name (`$ASSIGN`), then hands `$QIO`, "queue I/O
request", a request on that channel: a function (read, write, sense
mode, ...), its parameters, and where to report the outcome. VMS checks
the request, builds an *I/O request packet* (IRP), and queues it to the
device's *driver*, VAX code that starts the device and returns. When the
device interrupts, the driver finishes the request, and VMS's I/O
postprocessing writes the outcome to the program's *I/O status block*,
sets its event flag, and queues its AST (the book's chapter 18, and the
*I/O User's Reference Manual*).

govax gives a program the same interface with the same results, and
does the work differently. Its devices are records in a Go table, its
drivers Go functions, and there is no hardware to wait for: almost every
request is done by the time `$QIO` returns, and the few that must wait (a
terminal read with no line typed yet, a mailbox read with no message)
are kept in Go until their event comes. No device interrupts, no IRPs,
no fork processes.

Four paths lead from a program to a device, and this section is about
the first three:

1. **`$QIO`** and the services around it (`$ASSIGN`, `$DASSGN`,
   `$CANCEL`, `$QIOW`, `$GETDVI`), on four drivers: terminal, null
   device, mailbox, and disk (8.1 to 8.5).
2. **RMS**, which most programs use instead: it reaches the terminal,
   mailboxes, and the null device through the same Go state the drivers
   use, and disk files through the `ods2` module directly (section 9).
   The files every process starts with, SYS$INPUT and SYS$OUTPUT among
   them, are RMS's *process-permanent files* (8.7).
3. **The console's own instructions**, the XFCs and the console
   terminal's registers, which the microkernel uses and no VMS program
   does (8.6).
4. **Paging I/O**, a section's or the page file's pages read and
   written by the pager, which never goes through `$QIO` (sections 5.7
   and 6.5).

Under all of it is the host: one terminal, standard input and output,
and container files holding the volumes (8.8).

### 8.1 Devices

VMS describes each device unit with a *unit control block*, the UCB: its
name, class and type, characteristics, owner, counts, and the
device-specific fields its driver keeps. govax's stand-in is
`io.Device` (`io/device.go`), a Go record with the fields `$GETDVI` and
SHOW DEVICES report, named after the UCB's: `DevClass`, `DevType`,
`DevChar` and `DevChar2` (UCB$L_DEVCHAR, the `DEV$M_` bits), `DevDepend`
and `DevDepend2`, `DevBufSize`, `OwnUIC`, `PID` (the process that has it
allocated, or the last to assign it), `RefCnt` (channels assigned),
`OpCnt` (operations completed), and a disk's geometry. Every device is in
one `io.DeviceTable`, which the machine owns and every process's
`corevms.System` shares (`System.Devices`).

Three things make devices:

- **STARTUP.COM** defines the terminal and the null device with DCL's
  DEFINE/DEVICE, with the values VMS 7.1 reported for its own:

  ```text
  $ define/device tta0/devclass=term/devtype=vt100/devbufsiz=80/devchar=201588743/ownuic=65540 -
          /devdepend=402690992/devdepend2=2030047232
  $ define/device nla0/devclass=mailbox/devtype=null/devchar=202702849/ownuic=65537/devbufsiz=512
  ```

  `201588743` is `^X0C040007`, a terminal's characteristics
  (record-oriented, carriage control, terminal, available, input,
  output), and `65540` is `[1,4]`, SYSTEM's UIC; the two DEVDEPEND
  values are a new driven terminal's characteristics, a VT100 of 24 lines
  (`^X180093B0`, `^X79001000`). The null device really
  is of class mailbox (160) and type 3 on VMS 7.1, which is why it's
  defined so, and why `$QIO` picks its driver by its type (8.3).
- **A disk drive** exists once a container is put in it, or, for the
  eight units 0 to 7 a controller has from the start, once it is named
  (`corevms.FindDrive`): an empty drive is a record of an RX50 with no
  size, on line and without `DEV$M_RCT`, as VMS 7.1 showed a drive never
  mounted since boot. A container put in a drive nothing has made yet
  gives it the type and media name of its size
  (`io.DiskTypeForBlocks`), so that ALLOCATE/GENERIC RD53 finds it; the
  first mount adds `DEV$M_RCT` and the volume's size, which stay after
  a DISMOUNT, as VMS's did. MOUNT defines the volume's label as the
  logical name `DISK$label`.
- **A tape drive** exists only when something defines it: STARTUP.COM
  defines TU81s, `MUA0:` up to as many as `vax.tape.drives` says (four
  unless it says otherwise), with the values VMS 7.1 gave simh's drives,
  and a site may define others in SYSTARTUP_VMS.COM. Unlike a disk
  drive, none is made because something names it or attaches a reel to
  it (8.9).
- **`$CREMBX`** defines a mailbox, `MBAn`, the next unit number free after
  the last one used, and removes it again when the mailbox is deleted
  (`corevms/mailbox.go`).

The class decides the driver: terminal (66), disk (1), tape (2), or
mailbox (160). A device of any other class, which DEFINE/DEVICE can
make, has no driver, and every `$QIO` to it is `SS$_ILLIOFUNC`.

**Names.** A program names a device as VMS lets it: `TTA0:`, `TT:`,
`SYS$OUTPUT`, `_DUA1:`, `GOVAX$DUA1:`. `Environment.deviceName`
(`corevms/devices.go`) translates the name through the process's logical
names, as RMS does, unless it starts with an underscore; drops a leading
node name (`GOVAX$`, the node's own); turns `NL` into `NLA0`; and refuses a
name that isn't letters, digits, and dollar signs (`SS$_IVDEVNAM`). A
well-formed name no device has is `SS$_NOSUCHDEV`. `TT` is a process
logical name, defined at startup as its terminal's device name; the four
SYS$ names lead to process-permanent files (8.7), whose equivalence
strings end in the device's name, which is what `$ASSIGN` finds.

**`$GETDVI`** (`corevms/getdvi.go`) answers its item list from the record,
a table of items by `DVI$_` name, with a few things added. A mounted
disk's characteristics get `DEV$M_MNT` and `DEV$M_SHR` (and `DEV$M_SWL`
if the volume is read-only), and its label, size, and free blocks come
from the volume. Its mount count is the number of mounts (9.2). Its
reference count is its channels, plus 1 for the mount and 1 for each
open file, plus 1 if it is allocated (any device's allocation counts); its transaction count is 1 and the
open files. `DVI$_LOGVOLNAM`, the `DISK$label` name, is reported as VMS
7.1 reported it: always for a system or group volume, but for a shared
or private one only to a job with exactly one mount of it. A mailbox's
`DVI$_DEVDEPEND` holds its count of waiting messages. Like
`$GETJPI`, it completes during the call, so `$GETDVI` and `$GETDVIW` are
the same service.

**`$ALLOC` and `$DALLOC`** mark a device for one process's use: `DEV$M_ALL`
in its characteristics, its PID and the access mode of the allocation.
Another process's `$ASSIGN` is then `SS$_DEVALLOC`, unless that process
holds the SHARE privilege. `$ALLOC` refuses in VMS 7.1's order: a device
another process has (`SS$_DEVALLOC`), a mounted one (`SS$_DEVMOUNT`),
one its profile gives no read, write, or control access (`SS$_NOPRIV`),
and one another process has a channel to (`SS$_DEVALLOC`; the null
device always counts as in use). An allocation is a reference, as the
book's 18.2.1 counts it, so `$GETDVI`'s reference count adds 1 for it
whatever the class; the record's `RefCnt` counts channels only. Image
rundown deallocates what the image allocated in user mode, and a
process's deletion everything it allocated; a device deallocated with
no channel left has no owner. A private MOUNT's allocation is in
executive mode (9.2).

**Protection.** Every device has a security profile, as VMS's ORB gives
one: an owner, a protection mask of four letters per category (R, W,
P, L: read, write, physical, logical), and an ACL, in the record's
`Security` field. Its owner is its own, not `OwnUIC`: a channel to a
terminal makes the assigner its `OwnUIC` but not the owner its
protection is checked against. A device takes its first profile from its
class's *template* (`corevms/devprofile.go`, `System.templateFor`):
VMS's eleven, DISK, TERMINAL, PRINTER, MAILBOX, and the rest, shown and
changed as SECURITY_CLASS objects. A disk's is [SYSTEM] and
`(S:RWPL,O:RWPL,G:R,W)`, a terminal's and a printer's
`(S:RWPL,O:RWPL,G,W)`; a mailbox's is its creator's UIC and `$CREMBX`'s
protection. A login makes the user the owner of their terminal, and
logout puts back the profile it had before. The disks' profiles and the
changed templates are written to `SYS$SYSTEM:VMS$OBJECTS.DAT` at each
change and read before STARTUP.COM (`corevms/objectsfile.go`).

One function asks a profile, `Environment.deviceAccess`
(`corevms/devaccess.go`), on top of `security.Check`, so that every
path asks alike and raises the same alarms; a test lists its callers
(`TestNoUncheckedDeviceAccess`). `$ASSIGN` asks it for a device that
isn't shareable (R, W, or control), `$ALLOC` for any; `$QIO` asks per
function from a table beside the drivers' (`corevms/qioaccess.go`: a
read wants R, a write W, a physical function P and `PHY_IO`), for a
terminal, a printer, and a mailbox; a disk's block I/O keeps its
privileges (`LOG_IO`, `PHY_IO`) alone, as VMS 7.1 did. SHOW SECURITY
wants R or control, and SET SECURITY control.

**Alarms.** When `deviceAccess` decides, it asks whether the decision is
an alarm (`System.wantsAlarm`, `corevms/devalarm.go`): the condition and
the access against SET AUDIT's `ACCESS` settings for the DEVICE class,
or, while ACL is enabled, against the profile's alarm ACEs. An alarm is
AUDIT$SERVER's OPCOM message of class SECURITY, with VMS 7.1's fields
(`objectAlarmHead`): the event and its information (`$ASSIGN`,
`$ALLOC`, `$GET_SECURITY`), the process, the object, and for a failure
its owner and protection. Mailboxes made and deleted (CREATE, DELETE)
and volumes mounted and dismounted (MOUNT) are alarms of their own. The
settings are `corevms/audit.go`'s tables, changed by SET AUDIT
(`auditset.go`) and kept in `SYS$MANAGER:VMS$AUDIT_SERVER.DAT`
(`auditfile.go`). A broadcast, an alarm among them, never waits at a
terminal's output queue, so one is dropped at a terminal whose queue
already holds 64 KB (`noticeBacklog`, `corevms/outq.go`), as VMS's
OPCOM gives up on a terminal whose write times out.

### 8.2 Channels

On VMS a channel is a *channel control block*, a CCB, in a table in the
process's P1 space, and the channel number is its offset in the table
(the book's 18.1.1). govax keeps a process's channels in Go, a list of
`corevms.channel` records on its `Environment`:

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

`$ASSIGN` (`serviceSysAssign`) finds the device, checks that another
process hasn't allocated it and, for a device that isn't shareable,
that its profile gives the process read, write, or control access
(8.1), and makes the channel: numbered 8 more than the last
one this process made, from the access mode given or the caller's,
whichever is less privileged, the device's reference count up by one.
The number goes back to the program in a word. A channel's mode guards
it: `$QIO`, `$CANCEL`, and `$DASSGN` from a more privileged mode than the
channel's are `SS$_NOPRIV`, so user-mode code can't use or release a
channel RMS assigned in executive mode.

`$DASSGN` (`releaseChannel`) undoes it all: the channel's pending
requests complete with `SS$_CANCEL`, its Ctrl/C and Ctrl/Y ASTs are
disarmed, a disk file accessed on it is closed, the device's count goes
down, and a temporary mailbox with no channels left is deleted. Image
rundown deassigns every channel assigned from user mode
(`deassignUserChannels`); process deletion, every channel.

### 8.3 `$QIO`

The call is

```text
SYS$QIO [efn] ,chan ,func [,iosb] [,astadr] [,astprm] [,p1] [,p2] [,p3] [,p4] [,p5] [,p6]
```

`func`'s low six bits are the *function code* (`IO$_READVBLK`,
`IO$_WRITEVBLK`, `IO$_SETMODE`, ...) and the bits above it *modifiers*
(`IO$M_NOECHO`, `IO$M_NOW`, ...); `p1` to `p6` mean what the function
says (for a read, `p1` is the buffer and `p2` its size). The *I/O status
block* is a quadword the outcome is written to:

```text
  word 0   the condition value: how the I/O went
  word 1   the transfer count
  long 1   the device's own information (a terminal read's terminator,
           a mailbox message's sender, ...)
```

`$QIO`'s own status, in R0, says only whether the request was *accepted*.
A read that meets the end of a file returns `SS$_NORMAL` in R0 and
`SS$_ENDOFFILE` in the IOSB.

`Environment.queueIO` (`corevms/qio.go`) is the body of both `$QIO` and
`$QIOW`, in VMS's order:

1. Clear the event flag (0 if none is named); a flag the process can't
   use is `SS$_ILLEFC` or `SS$_UNASEFC`.
2. Find the channel: `SS$_IVCHAN` for 0, `SS$_NOPRIV` for one that isn't
   assigned or belongs to a more privileged mode.
3. Clear the IOSB, if one is named: `SS$_ACCVIO` if it can't be written.
4. Look the function up in the device's driver: `SS$_ILLIOFUNC` if it has
   none.
5. Call the driver's function with an `ioRequest`: the channel, the
   function and modifiers, `p1` to `p6`, the efn, IOSB, and AST to
   complete with, the caller's access mode, the requesting process
   (`owner`), and the boost its completion carries (7.5).

A failure at steps 2 to 5 sets the event flag and returns the error,
with nothing written to the IOSB and no AST, as the *System Services
Reference Manual* says.

**The drivers** are a table, by device class, of tables by function code:

```go
var ioDrivers = map[iodev.DeviceClass]map[uint32]ioFunc{
	iodev.DeviceClassTT:      terminalFunctions,
	iodev.DeviceClassMailbox: mailboxFunctions,
	iodev.DeviceClassDisk:    diskFunctions,
}
```

with one exception, `driverFor`'s: a device of class mailbox and type 3 is
the null device, with its own table, `nullFunctions`. Adding a function is
adding a line to its driver's table.

A driver function returns one of four answers:

```go
type ioFunc func(env *Environment, req *ioRequest) (done ioStatus, reject uint32)
```

- **Done**: `reject` is 0 and `done` is the IOSB's contents. `queueIO`
  completes the request at once (8.4) and returns `SS$_NORMAL`.
- **Rejected**: `reject` is `$QIO`'s R0, usually `SS$_ACCVIO` for a
  buffer the caller can't read or write. Drivers check a buffer before
  doing anything (`Environment.accessible`, which probes every page it
  touches in the caller's mode), so a bad buffer consumes no input and
  writes no output.
- **Pending** (`ioPending`): the driver has kept the request, and will
  complete it later. It goes on the process's `pendingIO` list, and `$QIO`
  returns `SS$_NORMAL`.
- **Resource wait** (`ioResourceWait`): the request can't even start yet,
  a write to a full mailbox in resource wait mode. Nothing is queued;
  `$QIO` returns `corevms.ErrWait`, so its XFC runs again when the
  process next runs (7.6), and the request is made afresh.

None of VMS's I/O quotas (BIOLM, DIOLM, BYTLM, and the AST limit) is
charged, so `SS$_EXQUOTA` never comes from `$QIO`.

### 8.4 Completion

Whenever it happens, during the call or later, completing a request is
`Environment.completeIO`:

1. Count it: the device's `OpCnt` (UCB$L_OPCNT, SHOW DEVICE/FULL's
   "Operations completed"), and the requester's buffered or direct I/O
   count (`JPI$_BUFIO`, `JPI$_DIRIO`; a disk's and the null device's are
   direct, a terminal's and a mailbox's buffered, `corevms/iocount.go`).
   What reaches a terminal without a `$QIO` is counted where it is
   written, one buffered I/O a line, as VMS's own `$QIO` for it would
   be: a record RMS writes, a line DCL reads at its prompt, each line
   DCL or a command govax does in Go writes (a session's through
   `PutOutput`, the single-user console's in `console.TerminalOutput`),
   Ctrl/T's line when it is shown, and each terminal `$BRKTHRU` reaches.
2. Take it off the requester's pending list.
3. Write the IOSB: the status's low word, the count, the device's
   longword.
4. Set the event flag, reporting it to the scheduler with the request's
   boost.
5. Queue the AST, if one was named, in the mode the request was made
   from.
6. Report the event, so that a requester waiting for it becomes
   computable at once (7.6).

All of that belongs to the **requester**, which isn't always the process
the CPU is running. A write to a mailbox completes the read another
process has waiting; the scheduler's look at the terminal completes a
read whichever process is current. So the IOSB is written through the
requester's own page tables when it isn't current (`storeOwn`, with
`vm`'s `StoreIn`; section 5.3), and the event flag and the AST queue are
the requester's Go state.

**`$QIOW`** is `$QIO` and a wait in LEF until the request is done. A
request done during the call returns at once. One left pending waits as
every govax service waits (7.6): `ErrWait`, its XFC run again, until the
driver completes it. Since an AST routine can make a `$QIOW` of its own
while one is waiting beneath it, the waits are a stack on the
`Environment`, each entry the request and the frame pointer of the
`SYS$QIOW` call it belongs to; a call that comes round again finds its own
by its FP. `$SYNCH` waits for a flag and an IOSB together, for a program
that used `$QIO` and wants to wait later.

**`$CANCEL`** completes every request pending on a channel with
`SS$_CANCEL`, each with its IOSB, flag, and AST, and disarms the channel's
attention ASTs. A cancelled request is marked, and the driver holding it
drops it the next time it looks.

Here's all of it, measured on govax: a program that writes a line with
`$QIOW` and another with `$QIO` and an AST, reads a line with a prompt,
reads the null device, asks for a function no driver has (63), and passes
a message through a mailbox it creates. Each line of the program's own
report gives R0 and the IOSB's three fields:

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

The `$QIO` write was done during the call, so its user-mode AST was
already queued when the XFC finished, and the engine delivered it at the
next instruction boundary (7.7): "AST ran" comes before the line the
program printed after `$QIO` returned. The read's information longword is
its terminator, a carriage return (`0D`), and the terminator's size, 1.
`870` is `SS$_ENDOFFILE`, the null device's answer to every read. Function
63 was refused in R0 (`F4`, `SS$_ILLIOFUNC`), so the IOSB is as step 3
left it, cleared. The mailbox read's longword is the sender's PID,
process 1. (The reply `WORLD` came from a script, so nothing echoed it,
and the report follows the prompt on its line.)

### 8.5 The drivers

#### The terminal

The terminal driver (`corevms/ttdriver.go`) serves two kinds of
terminal, and every read of either goes through the buffer and the queue
of reads that the terminal's processes share (7.12):

- A **driven** terminal receives each key as it is typed, and govax is
  its whole terminal driver: it echoes, edits, and recalls, as VMS's
  driver does, and it sends the terminal's output through a queue of its
  own. "Driven terminals" below describes it. The console is one, at a
  host terminal, in single-user govax as in a multiuser system (8.8), and
  so is every terminal a user logs in at.
- A **host-edited** terminal receives whole lines that something else
  has already edited, or that no one edits. The console is one when its
  input isn't a terminal (a pipe, a file), and for a one-shot command
  whose output isn't the terminal, whose lines the host's terminal
  driver edits (8.8).

**Reads** (`IO$_READVBLK` and its logical, physical, and read-all forms;
`IO$_READPROMPT`, which writes `p5`/`p6`'s prompt first) collect
characters into `p1`'s buffer until a *terminator* comes (by default any
control character but backspace, tab, line feed, vertical tab, and form
feed: in practice Return or Ctrl/Z; `p4` may give a mask of its own), the
buffer is full, or the input ends (`SS$_ENDOFFILE`). The host delivers a
line ending in a newline where a terminal would send Return, so a newline
(or a `\r\n` pair) is read as one carriage return. The terminator isn't
counted in the transfer count, but is stored after the data when the
buffer has room, and reported in the IOSB's second longword: the
character in its low word, its size in its high word. `IO$M_CVTLOW`
raises lower case as it's stored, `IO$M_PURGE` throws away what was typed
ahead.

A read whose line isn't there yet doesn't wait in `$QIO`: it joins the
terminal's queue, pending, and the program goes on (7.12). The scheduler
completes it when its turn and its line have come (`serviceTerminal`),
whatever process is running then.

**Writes** (`IO$_WRITEVBLK` and its forms) send `p2` bytes from `p1`, with
`p4` the *carriage control*: either a FORTRAN carriage control character
in its low byte (`' '` a line, `'0'` a line after a blank one, `'1'` a new
page, `'+'` overprinting, `'$'` a prompt, the cursor left at its end), or a
*prefix* and *postfix* byte in its upper two (a count of line feeds, or a
control character), as an RMS print file's records have them. `p4` of 0
means the data has its own carriage returns and line feeds, and is sent as
it is.

VMS's convention for a line is a line feed before and a carriage return
after: the cursor rests at the start of the line just written. govax's
terminal is written a line at a time, each line followed by a newline,
the cursor resting at the start of the *next* line; that's how RMS's
records, DCL's output, and the host's own tools write. So the driver
doesn't send VMS's characters as they are: it translates the carriage
control into lines (`terminalText`, by RMS's rule for print files,
`rms.PrintTerminalText`). A prefix's first line feed is the newline
already written; a postfix's carriage return is the line's own newline;
a line with nothing after it is *open*, and the next line written starts
with a newline to end it. Whether the line is open is kept per process
(`rms.FileTable.LineOpen`), shared with RMS's own terminal output and
cleared by a read (the reply typed ends the line), so a `$QIO` line, a
LIB$PUT_OUTPUT line, a FORTRAN `$` prompt, and its reply sit on the screen
as they would on VMS. A program's own raw output leaves the line open
unless it ends in a line feed.

**Characteristics.** `IO$_SENSEMODE` returns the terminal's class, type,
page width, characteristics (`TT$M_` bits), and page length in an 8- or
12-byte buffer, and `IO$_SETMODE` sets them; they live in the device
record's `DevType`, `DevBufSize`, `DevDepend`, and `DevDepend2`, where
VMS keeps them in the UCB, so `$GETDVI` and SHOW DEVICE see a change.
Those are the terminal's *current* characteristics. VMS keeps a second,
*permanent* set, which `IO$_SENSECHAR` returns and `IO$_SETCHAR` sets
(with the current set, and only with LOG_IO or PHY_IO); govax keeps it in
the record's `Permanent`, taken from the current set before that first
changes. When a session ends, its terminal's current set returns to the
permanent one, so what a user set for a session is gone at the next
login. With `IO$M_TYPEAHDCNT`, sense mode returns how many characters
are typed ahead.
`IO$_SETMODE!IO$M_CTRLCAST` and `CTRLYAST` arm a one-shot Ctrl/C or Ctrl/Y
AST (7.13).

**What a host-edited terminal can't do.** govax doesn't own the host's
terminal: in its ordinary mode the host has already edited and echoed a
line before govax sees it. So `IO$M_NOECHO` can't hide what's typed, and
the modifiers for escape sequences, line editing, Ctrl/O, broadcast, and
associated mailboxes succeed and do nothing. `IO$M_TIMED` with a limit
of 0 seconds reads only what's typed ahead (the usual "anything there?"
poll). A longer limit is the whole read's, not the time between keys as
on VMS, since govax sees nothing until the host ends the line: at the
deadline the read takes what has come, with `SS$_TIMEOUT`.

#### Driven terminals

A terminal is driven when its `Line` also has `SetKeys` (the `KeyLine`
interface, `corevms/driven.go`): the line calls the function it is given
with each run of keys, on the line's own goroutine. `NewTerminalOn` then
gives the Terminal a driver (`drivenState`). Its lock covers what the
line's goroutine and the machine both touch: the type-ahead, the editor
of the read being typed, and the lines finished but not yet read. The
queue of reads stays the machine's, served by the scheduler as for any
terminal (7.12).

**The editor** is `internal/ttline`, a leaf package that knows nothing of
terminals, goroutines, or I/O. `ttline.New` starts a line from a read's
parameters (`Params`): the prompt, the most characters the buffer holds,
the terminators (the default set or the read's mask), echo, line
editing, insert or overstrike, escape sequences, uppercase conversion,
the width and the column the prompt starts in, and a recall list. Each
`Key` returns the bytes to echo and whether the line has ended; `Result`
is then the line, its terminator (a character, or a whole escape
sequence), and why it ended. With line editing on, the editing keys are
the User's Manual's (Ctrl/A, Ctrl/B, Ctrl/D, Ctrl/E, Ctrl/F, Ctrl/H,
Ctrl/J, Ctrl/R, Ctrl/U, Ctrl/V, Ctrl/X, DEL, the arrows, F12 to F14);
only Return, Ctrl/Z, and an escape sequence that is no editing key end
the line, and other control keys are ignored. With it off (or in a read
with `IO$M_NOECHO` or `IO$M_NOFILTR`), DEL, Ctrl/U, Ctrl/R, and Ctrl/X
edit and every other key is data or a terminator. The editor keeps the
screen's picture of the line, row by row, so that it can move the cursor
with backspaces and redraw the rest of a row after an insert; as on VMS,
once a line wraps onto a new row the cursor never goes back to the row
above. Every byte the editor echoes comes from one table (`echo.go`),
which was matched to what VMS V7.1 sent a VT100 in a probe of a real
console session (`testdata/tt143`, replayed by `corevms/probe143_test.go`): DEL as BS
SPACE BS, an insert as the rest of the row rewritten then `ESC [K` and
backspaces back, Ctrl/U and Ctrl/R as a redraw in place, and ` Exit `
in reverse video for Ctrl/Z.

**A read on a driven terminal.** When a read reaches the head of its
terminal's queue, where a host-edited terminal's read writes its prompt,
the driver *arms* the editor with the read's parameters, cancels Ctrl/O,
and gives the editor the type-ahead first. From then on, each key the
line pushes goes to the editor; when the line ends, the finished line
goes where the read paths already look for one. For a line read
(LIB$GET_INPUT, DCL) that is the terminal's input bytes, the line and a
newline, or Ctrl/Z, so those paths are unchanged. For a `$QIO` read, and
for RMS's `$GET` (a *record read*, `Environment.ReadTerminalRecord`), it
goes to the request itself, since its terminator may be a whole escape
sequence: the IOSB has the terminator's first character and its size,
or `SS$_BADESCAPE` or `SS$_PARTESCAPE`. A line editor's read drops an
escape sequence that isn't an editing key (PF1, say) unless the read
asked for escape sequences (`IO$M_ESCAPE`, SET TERMINAL/ESCAPE) or is
DCL's, as VMS's driver does. The modifiers become the
editor's parameters (`IO$M_NOECHO`, `TRMNOECHO`, `NOFILTR`, `ESCAPE`,
`CVTLOW`, a terminator mask, `IO$_TTYREADALL`), `IO$M_PURGE` empties the
type-ahead at the arm, and `IO$M_TIMED` limits the time between keys.
An *item-list read*, `IO$_READVBLK!IO$M_EXTEND` (`corevms/ttitemlist.go`),
says the same things through a list of `$TRMDEF` items instead of
modifiers and arguments: TRM$_MODIFIERS's bits, TRM$_PROMPT,
TRM$_TERM, TRM$_TIMEOUT, and three of its own, TRM$_INISTRNG (the line's
starting text), TRM$_ESCTRMOVR (room in the buffer kept for an escape
sequence that ends the read), and the modifiers NOEDIT and NORECALL.
TRM$_INIOFFSET counts from one: 0 echoes the prompt and the whole
starting text, n echoes the text from its nth character and no prompt,
the program having put the rest on the screen itself; a starting text
that fills the buffer ends the read at once. A read's own terminator
set (TRM$_TERM) is the whole set: with line editing on, a Return
outside it is data, echoed as a new line. Both reads become one
description (`qioRead`), carried out alike; an item-list read's IOSB
adds a status byte (all ones but where it has something to say) and, in
its last byte, how far the cursor was from the line's end
(`extendedBytes`). With TRM$_EDITMODE TRM$K_EM_RDVERIFY the read is a
form's field instead (`ttline/verify.go`): TRM$_INISTRNG is the field,
TRM$_PICSTRNG a mask of character classes for each position (0 for a
marker the user can't type in), and TRM$_INIOFFSET where typing starts
(the field's end when the list doesn't say), the field up to there
shown. Each key is checked as it is typed: one that passes is stored
and echoed, the cursor going on over markers; one that fails, or any
key once the field is full, ends the read, unechoed, as its terminator,
the IOSB's last byte its index in the field. ESC is such a key unless
the read takes escape sequences, and then the arrows can move: Right
goes past the last position to the field's end before it can end the
read. A position of class ANY takes Tab as data, and a Return typed
there neither ends the read nor is stored: it is echoed as a new line
and sends the cursor back to the field's first position. Fields are
left- or right-justified, may end as they fill (AUTO_TAB), and take
DELETE, the arrows, and Ctrl/A's insert mode as their modifiers allow;
a right-justified field takes neither the arrows nor Ctrl/A, and its
index is its last position's unless a character typed into the full
field ended the read. The status byte says whether AUTO_TAB filled the
field and which mode it ended in when the arrows or Ctrl/A were
allowed. A write that breaks through ends such a read with
SS$_OPINCOMPL. A
process's own line read can carry the same limit (DCL's
READ/TIME_OUT): when it runs out, the reader ends the edit, takes the
line as far as it was typed, and ends the row with CR LF. A
hang-up ends the line reads (the end of the input) and the `$QIO` reads
(`SS$_ABORT`). DCL's reads give the editor the session's recall buffer
(`internal/dclshell/recall.go`) and RECALL's text as the line's start;
every other read recalls the terminal's last line, as VMS's driver does.

**Keys that act at once**, whether a read is armed or not, never reach
the editor. Ctrl/C and Ctrl/Y are offered as interrupts (7.13); one that
is taken echoes Interrupt, empties the type-ahead, resets Ctrl/S and
Ctrl/O, and completes the `$QIO` reads with `SS$_CONTROLC` or
`SS$_CONTROLY`. The notice, Interrupt (or Output off for Ctrl/O), has a
row of its own and a blank row after it: VMS writes a record as a line
feed, the text, and a carriage return, so the next record or prompt
after a notice starts one row down. govax, which ends its lines with CR
LF instead, ends the notice with CR LF and *owes* the blank row
(`blankOwed`): the next formatted write, or a prompt that isn't a
record read's, pays it first. A notice starts with CR LF when the
cursor isn't at the left margin; at the margin it starts with the
carriage return a read left owed (`crOwed`: a timed read that ran out
there), or with nothing. Ctrl/O turns output off and on (doing nothing
while a read waits, which has turned it off already), Ctrl/S and Ctrl/Q hold
and release it (with TTSYNC), Ctrl/T goes to the status hook when DCL
has SET CONTROL=T, and Ctrl/X empties the type-ahead before the editor
sees it. Any other key with no read armed goes into the type-ahead,
4,096 characters, larger than VMS's; a key that finds it full is dropped
with a bell, and the next `$QIO` read returns `SS$_DATAOVERUN`.

**The output queue** (`corevms/outq.go`). Everything a driven terminal
sends, echo and writes alike, goes into one queue that a goroutine
drains to the line, outside the driver's lock, so a slow line never
stops the machine. Writes are formatted as they are queued: a newline
becomes CR LF, a tab becomes spaces to the next stop, a form feed
becomes line feeds to the top of the next page (unless the terminal has
MECHFORM, SET TERMINAL/FORM), and a character past the width starts a new
row with WRAP, unless the write has `IO$M_NOFORMAT` or the terminal is
PASTHRU. A write that ends a line with its own newline (a record's end,
as RMS, DCL, and the carriage control above write it) sends the carriage
return and *owes* the line feed (`lfOwed`): it goes first with the next
output, as VMS's "line feed, text, carriage return" sends the next
record's line feed. So LOGOUT's last line leaves the cursor on its row,
as VMS's does, and what comes next starts there with its own line feed;
a line given back to the console's dialog (7.18) drops the owed line
feed, and a hang-up sends it. The cursor's column is kept across writes and echo, so that a
read's prompt knows where it starts, and so is its row on the page,
counted by every line feed sent, which is how a form feed knows how many
line feeds reach the page's end. It
counts characters, not cursor moves: an escape sequence takes no column,
but one that moves the cursor (`ESC [5;1H`) isn't followed. A full-screen
program that addresses its rows therefore writes them unformatted, as
EDT's screen does (`Environment.WriteOutputRaw`), or the driver would
wrap a row where it believes column 80 is.
Once a read has a key in its line, a write waits until the read ends, as
the Internals book has it (section 19.4), unless it breaks through
(`IO$M_BREAKTHRU`) or the read echoes nothing. Who waits depends on the
writer: a `$QIO` write stays pending in the terminal's queue of writes;
RMS's `$PUT`, LIB$PUT_OUTPUT, DECC$PRINTF, and EXE$WRITE wait in LEF; a
writer that can't wait is held in the driver until the read ends. A
writer also waits while the queue is above 4,096 bytes, until it drains
below 1,024. Ctrl/S stops the drain, echo included, and Ctrl/Q starts it
again. Ctrl/O throws away queued and later writes, but not the echo,
until Ctrl/O again, the next read, a write with `IO$M_CANCTRLO`, or an
interrupt.

**Characteristics** (`corevms/termchars.go`). A driven terminal reads
its device record when a read is armed and at each write, so a SET
TERMINAL takes effect at the next one. It obeys NOECHO, LINE_EDITING,
INSERT, NOTYPE_AHEAD, the width, WRAP, LOWERCASE, MECHTAB, TTSYNC,
ESCAPE, and PASTHRU. A new driven terminal has the characteristics of
the User's Manual's SHOW TERMINAL example, a VT100 of 80 by 24 unless its
line reports a size, and a line that reports a new size (a resized
window) sets the width and page length again, which VMS has no way to
do. A login starts from those characteristics, as if SET
TERMINAL/INQUIRE had asked the terminal what it is, unless the unit's
permanent set has been changed (SET TERMINAL/PERMANENT): then from that
set, with the type, the size, and the display's characteristics of the
inquiry laid over it. Process 1's login in single-user govax makes the
same inquiry of the console, whose record STARTUP.COM's DEFINE/DEVICE
made 80 by 24. SET TERMINAL/INQUIRE makes it again: govax is the
terminal driver, so instead of sending the terminal an escape sequence
and reading its reply, it asks the line, which knows its window's size.

#### A Go program at a driven terminal: EDT

EDT, the editor, isn't a VAX image. It is Go (`internal/edt`), run by
the EDIT command on the goroutine of the process's command interpreter
(7.11), and it knows nothing of the machine, DCL, or RMS: the command
(`dclcmd/edt.go`) gives it a `Terminal` and a `FileSystem`. Yet a user
at a terminal sees what VMS's EDT does, key by key, so its terminal has
to behave as the terminal driver behaves for a VAX program. The
interpreter gives such a command a `dclcmd.CommandIO`
(`dclshell/commandio.go`), whose functions go through the process's
terminal, its queue of reads, and its output queue, like any program's
I/O.

**Lines.** In line mode EDT reads a line at its `*` prompt, as
LIB$GET_INPUT reads one: a synchronous read in the terminal's queue,
armed when its turn comes, the editor (`ttline`) echoing and editing
what is typed.

**Keys.** On the screen, VMS's EDT reads one key at a time, with no
echo, nothing filtered, and an escape sequence taken whole.
`Environment.ReadTerminalKey` (`corevms/keyread.go`) is such a read. It
joins the terminal's queue as a line read does, and when it is armed,
its parameters ask the editor for one key (`ttline.Params.Key`): the
first key typed ends the read, a character as the line's one
character, a control character (DEL among them) as its terminator, and
an escape sequence as a terminator whole. The key comes back as its
bytes, so EDT matches `ESC O P` (PF1) as it would match `a`. Ctrl/C,
Ctrl/Y, Ctrl/O, Ctrl/S, Ctrl/Q, and Ctrl/T stay the driver's, as for
any read. EDT takes Ctrl/C for itself (`Terminal.SetCommandCtrlC`), and
the driver then echoes ` Cancel ` instead of ` Interrupt `, as VMS's
driver did for EDT.

A key that hasn't been typed yet can't hold the CPU. The read returns
`ErrWait`, and the interpreter's goroutine hands the CPU back to the
engine (`readSessionCommandIO`), as a VAX program's read would wait in
the scheduler, until the key is there (`TerminalReadReady`), a Ctrl/Y,
a Ctrl/C that EDT took, or a hang-up. Meanwhile the other processes
run. A Ctrl/Y pauses EDT in its read, DCL takes the terminal, and
`CONTINUE` goes back to the read.

**Writes.** EDT's screen moves the cursor with escape sequences, which
the driver's column doesn't follow. If its rows were formatted, the
driver would wrap a row where it believes column 80 is, so the screen
is written unformatted (`Environment.WriteOutputRaw`), as a write with
`IO$M_NOFORMAT` is. Line mode's output is formatted as other output
is, a newline becoming CR LF.

**Only a driven terminal reads keys.** `Environment.KeyReads` is true
only for a terminal that govax drives. At a host-edited console (a
pipe, a file), EDT has no keys to read. It then reads a line and takes
the line's first character as the key, the rest left typed ahead.

**The size.** The screen is as large as the terminal's width and page
length in its device record, and a line that reports a new size (a
resized window, an SSH client's window-change request) sets them again
(see Characteristics above). EDT measures the terminal each time it
draws the screen, so it follows a resize at the next key.

#### The null device

`NLA0:` (`corevms/nulldriver.go`) is VMS's bit bucket. A read is
`SS$_ENDOFFILE` at once, the buffer untouched; a write needs a readable
buffer, discards it, and reports a transfer count of 0, as VMS 7.1's did;
set mode and end of file succeed and do nothing; sense mode is
`SS$_ILLIOFUNC`, again as on VMS 7.1. Its I/O counts as direct I/O. Any
number of processes may have it assigned, and it's the natural SYS$INPUT
and SYS$OUTPUT for a process with nothing to talk to.

#### Mailboxes

A mailbox (`corevms/mailbox.go`, its driver `mbxdriver.go`) holds whole
messages, not a stream of bytes, and pairs readers with writers:

- A **write** when a read is waiting hands its message straight to that
  read, and both complete. Otherwise the message is queued, and the write
  stays pending until someone reads it, so the writer learns its message
  arrived; with `IO$M_NOW` it completes at once.
- A **read** takes the oldest message, completing it and, if it waited,
  its write. With nothing queued, it stays pending until a write comes;
  with `IO$M_NOW` it completes at once with `SS$_ENDOFFILE`.

A read's IOSB has the message's length and the writer's PID; a write's
has the length and the reader's PID, or 0 for an `IO$M_NOW` write, which
finishes before anyone reads it (as VMS 7.3's did). `IO$_WRITEOF` sends an
end-of-file message, which a read gets as `SS$_ENDOFFILE`. A message longer
than the mailbox's largest is `SS$_MBTOOSML`; a read into a shorter buffer
gets `SS$_BUFFEROVF` and loses the rest. A write past the mailbox's buffer
quota waits for room in RWMBX (the resource wait of 8.3) unless the process
turned resource waits off or the write said `IO$M_NORSWAIT`, which get
`SS$_MBFULL`. Reads need read access by the mailbox's protection mask and
writes write access (`SS$_NOPRIV` otherwise); the system's own messages,
a termination message or OPCOM's reply, aren't checked.

A program that would rather be told than wait arms an *attention AST* with
`IO$_SETMODE`: `IO$M_READATTN` for a message no read is waiting for,
`IO$M_WRTATTN` for a read waiting on an empty mailbox, `IO$M_MB_ROOM_NOTIFY`
for room made. Each is delivered once, at once if its event has already
happened.

#### Disks

A program can read a file without RMS, block by block, through the disk
driver (`corevms/diskdriver.go`): `$ASSIGN` a channel to the disk, then
`IO$_ACCESS!IO$M_ACCESS` with a *file information block* (FIB) naming the
file by its file ID, or by a directory's ID and a name in `p2`; then
`IO$_READVBLK` and `IO$_WRITEVBLK` move the file's *virtual* blocks (block
1 is its first) into and out of `p1`'s buffer, `p3` the first block and
`p2` the byte count; then `IO$_DEACCESS`, or `$DASSGN`. `IO$_CREATE`,
`IO$_DELETE`, and `IO$_MODIFY` (to extend a file, or write its attributes)
take the same FIB, and every function may read or write an *attribute
list* in `p5` (the file's record attributes, dates, protection, ...,
`diskattr.go`). On VMS these are the functions of the disk's *ancillary
control process*, the file system that runs beside the driver; in govax
they're calls on `rms.MountTable`'s ACP routines, over `ods2` (section 9),
with ods2's errors turned into `SS$_` statuses by a table
(`acpStatuses`). The file accessed is kept on the channel (`channel.acp`),
shared with RMS's opens of it by the same sharing rules, so a program's
FIB$M_WRITE access conflicts with another's RMS `$OPEN` as it would on
VMS (`SS$_ACCONFLICT`).

`IO$_READLBLK` and `IO$_WRITELBLK` move the volume's *logical* blocks,
numbered from 0 across the whole disk with no files involved, and
`IO$_READPBLK` and `IO$_WRITEPBLK` its *physical* blocks, which on the
MSCP disks govax pretends to have are the same numbers
(`disklogical.go`). Going around the file system needs a privilege, which
`$QIO` checks before anything else: LOG_IO or PHY_IO for logical I/O,
PHY_IO for physical.

Every disk request completes during the call: the volume is a host file,
and reading it doesn't wait for anything govax could do something else
during. The disk must be mounted; govax has a disk's blocks only through
its mounted container.

### 8.6 The console's own way in

Beneath VMS is the console, and the microkernel (section 11) reaches it
three ways a VMS program never uses.

**XFCs.** XFC, opcode `FC`, which the VAX reserved for a customer's own
microcode, is govax's door from VAX code into Go, its selector byte
choosing what to do (`cpu/xfc.go`; section 4.1, and section 10 for the
rest). Four of the choices are the console's:

| Selector | Name | What it does |
| --- | --- | --- |
| 1 | `XFC$CONSOLE_WRITE` | write R0's low byte to the terminal |
| 2 | `XFC$CONSOLE_READ` | read one byte from the terminal into R0's low byte |
| 3 | `XFC$CONSOLE_CMD` | run the counted string R0 addresses as a console command line; R0 is 0 if it succeeded |
| 4 | `XFC$CONSOLE_PUT` | write the string R0's descriptor describes, in one write |

They go to the machine (`machine/services.go`), which writes to and reads
from the console's own streams, not through a device or a channel, and
they work in any mode, checked by the current mode's access to the string.
That is a single-user console's rule, where the console's user is the
host's. In a multiuser system the console is the operator's terminal (or
a headless system's log), and its command line runs as process 1, the
job controller, with every privilege. There the machine is a
`cpu.ConsoleGuard` whose `ConsoleClosed` is true once process 1 is the
job controller: `XFC$CONSOLE_CMD` is the privileged-instruction fault in
every mode, and the other three, with the two halts, are that fault in
every mode but kernel, as HALT is (`Engine.consoleRefusal` in
`cpu/xfc.go`), and so are `XFC$VMR` and `XFC$VMW`, which would tell a
program where system space lies in physical memory. A process sees
`SS$_OPCDEC`.
The microkernel's console output, `exe$put_one` in `kernel.asm`, is one
`XFC$CONSOLE_PUT` per string.

**The console terminal's registers.** The VAX architecture defines a
console terminal reached through four processor registers: RXCS and RXDB
to receive, TXCS and TXDB to transmit, each with an interrupt
(`EXC$CONREAD` and `EXC$CONWRITE`, at IPL 20). govax has them
(`cpu/procreg.go`): `MTPR` to TXDB writes the character to the console at
once, TXCS's ready bit is always set, and the transmit interrupt is
raised if TXCS enables it; `MFPR` of RXDB reads a byte from the console's
input then and there. The receive interrupt exists
(`Engine.DeliverConsoleByte`) but nothing raises it: input is read by the
processes from the shared terminal (7.12), never pushed at the CPU. The
microkernel still enables RXCS's interrupt and has a handler for it,
`exe$rx`, which never runs; its transmit handler only dismisses the
interrupt.

**CHMK.** The microkernel's own system calls, from before govax had VMS's
services, are `CHMK #n` with a table of eight routines (`exe$table`):
write a byte (an XFC), halt, read a byte (RXDB), the C library's read,
write, open, and close, and quit. No VMS program calls them.

### 8.7 SYS$INPUT, SYS$OUTPUT, and the process-permanent files

A VMS program that writes a line with LIB$PUT_OUTPUT doesn't name a
device: it writes to SYS$OUTPUT, whatever that leads to. On VMS, LOGINOUT
opens a process's SYS$INPUT, SYS$OUTPUT, SYS$ERROR, and SYS$COMMAND as
*process-permanent files*: files RMS opens for the process, not for an
image, which stay open from one image to the next until the process ends
(the *Guide to OpenVMS File Applications*, 6.6). DCL opens more of them: a
command procedure, its `/OUTPUT` file, and the files of its OPEN command.

govax does the same. Each process's RMS file table holds a table of
entries (`rms/ppf.go`, `rms.PermanentEntry`), each one open stream (the
terminal, a volume file, a mailbox, or the null device) with one position
and the access of the open that made it. A logical name leads to an entry
through an equivalence string of a special form: an escape, a zero byte,
the entry's *internal file index* as a word, then the device's name
(`lnm/ppf.go`):

```text
  1B 00 01 81 "_GOVAX$TTA0:"      IFI ^X8101: the terminal
```

`$TRNLNM` returns the string whole; SHOW LOGICAL shows only the device
name. Process startup (`corevms/ppfstart.go`) opens the entries: for
process 1, the terminal (`OpenTerminalFiles`), SYS$INPUT and SYS$COMMAND
sharing one entry and SYS$OUTPUT and SYS$ERROR another, the names defined
in executive mode as CONCEALED and TERMINAL; for a created process,
whatever its creator named, each a terminal, a mailbox or NL:, or a file,
each opened as an entry of the process's own, and TT defined as the
device its SYS$INPUT names.

An image's `$OPEN` of SYS$OUTPUT opens nothing: it's given an IFI marked
*indirect*, and every `$GET` and `$PUT` through it works on the entry's one
stream (`rms/ppfaccess.go`; section 9). Image rundown ends the indirect
accesses and closes none of the entries, so the next image finds them as
they were.

**Where a line goes.** LIB$PUT_OUTPUT is `Environment.PutOutput`
(`corevms/recdevice.go`), and what it does depends on what SYS$OUTPUT
translates to:

| SYS$OUTPUT leads to | The line goes |
| --- | --- |
| a process-permanent file (the usual case) | through the entry: the terminal, a procedure's `/OUTPUT` file, a subprocess's log, a mailbox (the write waits until it's read), or NL: |
| a mailbox or NL: the image's DCL named for it alone (`DEFINE/USER SYS$OUTPUT MBA3:`) | through a stream the process keeps open in executive mode, as RMS would |
| a file the image's DCL named for it alone (`DEFINE/USER SYS$OUTPUT X.LIS`) | into that file, made at the first line, held open by the image and closed at its rundown (`corevms/outfile.go`) |
| nothing that can be written | the terminal, as a line |

A condition's message goes the way `$PUTMSG` sends it, to SYS$ERROR and,
if different, SYS$OUTPUT (`corevms/msgout.go`). LIB$GET_INPUT reads
SYS$INPUT's entry the same way, which for a command procedure is the
procedure's own data lines.

### 8.8 The host side

Everything a govax session shows and reads passes through `cmd/govax`.

**Input at a terminal.** The host's terminal is the console's line, a
driven one (8.5; `cmd/govax/hostkeyline.go`'s `hostKeyLine`), whenever
govax is started at a terminal: as a multiuser system's console, as
single-user govax's, and for a one-shot command whose output is the
terminal too. The terminal is raw for the whole session, its output
processing off as well, since the driver sends each line's carriage
return itself; its control characters are first set to VMS's
(`cmd/govax/terminal_unix.go`'s `vmsTerminalMode`), so that a host
program the terminal is lent to (EDIT, SPAWN/HOST) gets the host's
ordinary mode with VMS's Ctrl/C, Ctrl/Y, and Ctrl/Z, and nothing
suspends govax. One goroutine, the line's pump, reads the keys for
govax's whole life, waiting with select(2), which takes nothing, so that
it can stop while a host program has the terminal, and hands each run
of keys to the driver, which edits and echoes them at once under the
terminal's lock, whether or not the machine is running. A Windows
console is set once to raw input with VT processing
(`cmd/govax/terminal_windows.go`), because a console read already
waiting keeps the mode it began in; its reader waits with
`WaitForMultipleObjects`, then reads key events and turns them into a
Unix terminal's bytes (`consolekeys.go`), so that the driver sees one
kind of terminal.

Single-user govax's process 1 stays the console's DCL, as it always
was. Its reads of the terminal are the same driver reads a session's
DCL makes; while one waits, process 1 lends the CPU to the other
processes, or, with none to run, waits on the host until the terminal's
pump or a timer wakes the System (`dclshell`'s `drivenread.go`). Its
keys reach the engine at once (`cpu.Engine.AttentionKey`) when no read
of the prompt is armed, so that a Ctrl/C stops a govax command such as
WAIT or DIRECTORY the moment it is typed, and the driver echoes them.
The prompts' recall buffers (DCL's `$`, the debugger's `DBG>`, the
assembler's `ASM>`) are read from history files at their first use and
added to as lines are read (`cmd/govax/history.go`).

**Input that isn't a terminal.** A pipe or a file, and a one-shot
command whose output isn't the terminal, are read by the pump in
`cmd/govax/attention.go` (`attentionStdin`), a byte at a time, so that
the lines after a command are left for what the command reads (a
procedure's INQUIRE). The console's reading loop (`console.RunLines`)
takes each line as it stands, with no prompt, editing, or echo. At a
terminal (the one-shot command's case), the host's terminal driver
edits the line, with VMS's keys: Ctrl/C raises SIGINT and Ctrl/Y
SIGQUIT, which govax catches (7.13), and Ctrl/Z is the end of file,
which the pump turns into VMS's Ctrl/Z character, echoing `*Exit*`. On
Windows the console's own line mode edits it. The pump is the corevms
terminal's `TerminalSource`: `Ready` says whether bytes are waiting,
which is how a process's read knows whether its line has come without
blocking the CPU (7.12).

**Output.** Every process's terminal output (the drivers', RMS's,
LIB$PUT_OUTPUT's, DCL's) goes to one writer, the console's output. At a
driven console that writer is the driver's (`console.TerminalOutput`):
what a process writes while a line is being typed breaks through it,
and the driver writes the prompt and the line again below. Otherwise it
writes straight to govax's standard output.

**Volumes** are host files too, the *containers* MOUNT names, holding an
ODS-2 volume block for block (section 9), except a RAM disk's, which is
held in govax's own memory and never reaches the host (section 9.2). And to govax's own commands, a
file name in quotes, or one with no volume to go to, names a host file
directly, read and written as a VMS file of its own record format; a
program's RMS reaches only volumes (section 9.12). A site can keep all of
this, and SPAWN/HOST's host programs, to processes holding SYSPRV
(`vax.sysprv.host`; 7.14, 9.12).

### 8.9 Tapes

A VAX's tapes were reels of half-inch tape in drives like the TU81, or
cartridges in a TK50. A tape is read and written in order: a *record*
of any size (a block of bytes the drive writes in one go, with a gap
after it), and *tape marks*, the drive's own separators, which divide
the tape into files. There are no block numbers: a drive knows only
where it is, and moves forward or back a record or a file at a time.
The beginning of the tape (BOT) and the end-of-tape marker (EOT), past
which a little tape remains, are what it can sense.

**Reels are host files** in simh's tape image format (`.tap`), the one
simh's VAX uses, so a tape moves between the two as a file. The format
is a sequence of 32-bit little-endian words and data: a record is its
length, its bytes (padded to an even count), and its length again, so
that the tape can be read backward; a tape mark is a length of 0; an
end-of-medium marker, `0xFFFFFFFF`, says the tape's data ends there.
`docs/planning/TAPE-FORMAT.md` is the format's description.

**`internal/tapeimage`** is the format, and nothing else: a `Tape` is a
reel in a drive, over any `io.ReaderAt` and `io.WriterAt` (a host file,
or a buffer in memory for the tests). It keeps the *position*, the byte
offset of the next object (0 is BOT), and the *end of data*, which
opening the reel finds by reading it from BOT to the first marker, the
end of the file, or an object that doesn't parse, as simh's attach
does. Reads, spaces, and writes move the position; a read past the end
of data is end of medium; a write ending past it moves it. A *capacity*
in bytes of file position plays EOT: past it, a write still succeeds
and reports the end of the tape, as a drive warns that the reel is
nearly out. A tenth of the capacity further, and at least a megabyte,
is the reel's *physical end* (`PhysicalEnd`): a write that would pass
it fails with nothing written, which the driver gives as
`SS$_ENDOFTAPE` with a count of 0. Without it, a program writing in a
loop would grow the host file until the host's disk was full. A reel opened write-locked refuses writes, as a reel without
its write ring does. The package imports nothing of govax's, and its
reader is fuzzed.

**A reel is a container in a drive** (9.2): SYSMAN's CONTAINER ATTACH,
or the command line's `--attach`, puts the host file in the drive as an
attachment of RMS's mount table (`rms/tapeattach.go`), held open until
it is detached, with the same rules for who may attach what
(`dclcmd/containers.go`). What differs: a tape drive must have been
defined (an attach to an undefined one is `SS$_NOSUCHDEV`); any file is
a reel, an empty one blank; a reel is made only when its attach asks
(`/CREATE`), so that a mistyped name isn't a blank tape; and the open
file is a `tapeimage.Tape`, which `MountTable.Tape` gives whoever moves
the reel, so that a reel has one position. A loaded drive answers
`$GETDVI` and SHOW DEVICE as an empty one does, on line, as VMS 7.1's
did until a program used the tape.

**The tape unit** (`rms.TapeUnit`, `rms/tapeunit.go`) is the drive's
state over the reel, one per drive: whether the volume is *valid*
(acknowledged since the reel was loaded), the density the drive
reports, and what the last operation met (BOT, a tape mark, EOT, or a
*lost position*). Each operation is a method that moves the reel and
returns an outcome: a record read, a tape mark met, BOT reached, a
record too long. The unit knows no VMS statuses. Its `State` gives
the drive's DEVDEPEND longword (`MT$M_BOT`, `MT$M_EOF`, `MT$M_EOT`,
`MT$M_LOST`, `MT$M_HWL`, the density and format), which a TU81
reported in every I/O status block.

**The driver** (`corevms/tapedriver.go`) is a function table like the
disk's (8.3). Each function passes one gate (`tapeUnit`), then calls
the unit and builds the IOSB: the status in the first word, the count
of bytes or of records and files skipped in the second, and DEVDEPEND
in the second longword. After every function it copies the drive's
state to the device record, where `$GETDVI` and SHOW DEVICE read it.
The gate decides, in order:

1. **Who may.** A logical function (READLBLK, WRITELBLK, WRITEOF, the
   skips, REWIND, UNLOAD, SENSEMODE, SETMODE) needs `LOG_IO` or
   `PHY_IO`. On a tape mounted foreign, logical (L) access to the drive
   allows it instead. A physical function (READPBLK, WRITEPBLK,
   SENSECHAR, SETCHAR, PACKACK, AVAILABLE, DSE, NOP) needs `PHY_IO`, or
   `LOG_IO` on a tape mounted foreign. A virtual function (READVBLK,
   WRITEVBLK) is a logical one on a tape mounted foreign, and
   `SS$_NOPRIV` on one not mounted. A refusal is the `$QIO`'s R0.
2. **Writing.** A tape mounted `/NOWRITE` refuses every function that
   writes, in R0, with `SS$_WRITLCK`.
3. **Validity.** Until a PACKACK makes the volume valid, and again after
   an AVAILABLE or an unload, a logical function completes with
   `SS$_VOLINV` and a physical one with `SS$_MEDOFL`, reel or no reel.
   A program that uses a tape it hasn't mounted issues IO$_PACKACK
   first, as MOUNT does.

A transfer of 0 bytes completes at once with a count of 0; one of 1 to
13 bytes, less than a TU81's shortest record, is `SS$_BADPARAM`. A read
of a record longer than the buffer is `SS$_DATAOVERUN`, with the
record's first bytes and its full length. A reverse read puts the record
at the start of the buffer, in forward order. A record over 65,535
bytes, which no TU81 could write, is `SS$_CTRLERR`, and the position is
lost. A lost position refuses nothing, but stays reported until a
rewind.

The density follows what VMS 7.1 showed on simh's TU81: a sense reports
1600 bits per inch, and a set, a foreign mount, or the first record
read or written at BOT after a PACKACK changes it to 6250. BOT shows in
DEVDEPEND only after an operation meets it, such as a REWIND or a
reverse skip that stops there.

**MOUNT/FOREIGN** (`dclcmd/tapemount.go`) acknowledges the reel, records
the mount in RMS's mount table as a private mount of the job, allocates
the drive, and defines the logical name (`TAPE$` without one). The
device record takes the values VMS's MOUNT gave: `DEV$M_FOR` and
`DEV$M_MNT`, record-oriented, the default buffer size from `/BLOCKSIZE`,
and the operations VMS's MOUNT counted. A foreign mount of an empty
drive waits for a reel, as VMS's did. It waits as an operator-assisted
disk mount does (`dclcmd/assist.go`'s `MountWait`, tested each time the
drive changes), but asks no operator.

**Labels.** A tape that VMS keeps files on is an *ANSI labeled* volume:
80-byte records at the start of the tape and around each file, which
name the volume and describe each file, so that any system can find
them:

```text
VOL1 [VOL2]  HDR1 HDR2 HDR3 HDR4 TM  data blocks  TM  EOF1 EOF2 EOF3 EOF4 TM
             HDR1 ...                TM  ...      TM  EOF1 ...            TM TM
```

VOL1 holds the volume's six-character label, an *accessibility
character* (a lock other systems are to respect), and an owner
identifier. HDR1 holds the file's first 17 characters of name, its
sequence number on the tape, its version, and its dates; HDR2 its
record format and sizes. HDR3 and HDR4 are VMS's own: RMS's record
attributes in hexadecimal, and the rest of a long name. EOF1 to EOF4
repeat the headers after the data, HDR1's block count filled in. Two
tape marks end the volume. VOL2 is VMS's too, written when INITIALIZE
gives the volume a protection: `D%C` and two six-character fields, the
world's access with the owner's group number and the group's access
with the owner's member number, each number in octal with its first
digit offset by `A` if the category may read; a category that may
write gets a blank field. So a VOL2 records only the group's and the
world's read and write, and the owner only as far as its fields
survive. **`internal/ansilabel`**, a leaf, is the labels: a type each
(`Volume1`, `Volume2`, `Header1` to `Header4`, the trailers being
headers of another kind), parsed from and formatted to exactly 80
bytes, with VMS's Julian dates and its versions as ANSI generations.
Its layouts are the ones on VMS 7.1's own reels; it is fuzzed, since a
label comes from a tape written anywhere.

**INITIALIZE and MOUNT** (`rms/tapevolume.go`, `dclcmd/tapeinit.go`,
`dclcmd/tapelabeled.go`). INITIALIZE reads the reel first, to see
whether it may write over it (the accessibility character, VOL2's
protection, the first file's expiration), then writes VOL1, VOL2, and
an empty file. MOUNT without `/FOREIGN` reads VOL1, VOL2, and the first
HDR1, checks them, and records a `rms.TapeMount`: the labels, the block
and record sizes, and whether the tape may be written. While the volume
is mounted, the drive's owner and protection are the volume's, which
the device's protection check (8.1) then applies, and the device record
takes the values VMS's labeled mount gave: mounted, directory
structured, not record-oriented.

**The tape ACP.** On VMS, a labeled tape's files are kept by the
*magnetic tape ancillary control process*, a process of its own (SHOW
DEVICE names it `MUA0AACP`) that carries out the file functions a
program asks of the drive: `IO$_CREATE`, `IO$_ACCESS`, `IO$_DEACCESS`,
`IO$_MODIFY`, and `IO$_ACPCONTROL`, with the same FIB and attribute list
as a disk's (8.5). govax has no ACP process: the driver's function table
sends those functions to `corevms/tapeacp.go`, which decodes the FIB
and the descriptors and calls `rms/tapeacp.go`, the files on a volume.
That keeps no picture of the tape: to reach the k-th file it rewinds
and spaces past the volume labels and 3(k−1) tape marks, since every
file is three tape marks long, so the drive's position stays the one
truth. One file is accessed at a time. A file's ID is its sequence
number, section number, and relative volume number, so that a lookup by
ID finds a file as a disk's finds a header.

The ACP's rules are many and surprising, and VMS 7.1's answers settle
them (testdata/ans199): a lookup by name needs the FIB's directory ID
nonzero (a tape has no directory, but VMS still refuses a lookup by
name with `SS$_BADPARAM` when it is 0), and a name needs a version; a
wildcard lookup goes on from the tape's position and wraps round; a
create goes at the end of the volume, at its beginning
(`FIB$V_REWIND`, which writes over everything), or at the current
position (`FIB$V_CURPOS`, which writes over the files after it). Once
a file is accessed, `IO$_READVBLK` and `IO$_WRITEVBLK` read and write
its next block, their block number ignored, and `IO$_DEACCESS` writes
the trailers of a file that was written. `IO$_ACPCONTROL`'s tape
functions (`rms/tapecontrol.go`) space within a file by
blocks, rewind to its start or the volume's, and go to the end of the
volume, for a create there.

**Records on a tape.** The ACP moves blocks; RMS turns them into
records. A tape file is always sequential, and its blocks hold whole
records in the file's format. **`rms.TapeStream`**
(`rms/tapestream.go`) cuts a file's blocks into records and packs
records into blocks, one layer that every way into a tape file uses:

- A variable-length file is ANSI's D format: each record is preceded by
  a four-digit count of its length, the count included, and the rest
  of a block is padded with circumflexes (`^`). The RMS record
  attributes in HDR3 say how the records were written, so a VFC
  record keeps its fixed control in the record, and a stream file's
  records go as D records too, without their terminators.
- A fixed-length file packs its records end to end. A record never
  spans two blocks: a block that the next record doesn't fit in is
  padded to the block size, and the last block is short.
- An undefined file packs its records the same way, each block
  written from one buffer, so the bytes past the records in a block are
  those that the previous block left there.

HDR2 and HDR3 carry what RMS needs to read the file back: the record
format, the record and block lengths, the carriage control (`A` for
FORTRAN, a space for carriage return), and RMS's own attributes in
hexadecimal. VMS 7.1's reels settled each value (testdata/rms200).

**A tape is a third kind of place.** A file specification names a host
file, a file on a volume, or, when its device is a tape drive with a
labeled mount, a file on a tape (`FileLocation.Tape`,
`rms/location.go`). Each command that VMS lets use a tape has a branch
for it: COPY (`rms/tapecopy.go`), DIRECTORY (`rms/tapedirectory.go`),
TYPE's built-in fallback (`rms/tapetype.go`), APPEND, CREATE, and DCL's
OPEN, READ, and WRITE (`rms/dcltape.go`). A program's RMS services
reach the same records: `$CREATE` and `$OPEN` on a tape give the
program's FAB a `tapeRecords` (`rms/rmstape.go`), and `$GET`, `$PUT`,
`$READ`, `$WRITE`, and the rest go through one table,
`tapeRABServices`, so DCL's files and a program's behave alike.
FTNRTL and PLIGRTL call those services, so FORTRAN and PL/I programs
use a tape with no code of their own.

What a tape can't do follows from its order. A new file goes after the
last one, since the ACP creates at the end of the volume; appending to
a file writes after its end, and a write ends the volume, so the files
after it are gone. A file can't be deleted, renamed, or rewritten:
`$DELETE`, `$RENAME`, `$ERASE`, and `$EXTEND` return `RMS$_IOP`,
`$UPDATE` and `$TRUNCATE` `RMS$_CUR`, and DELETE, PURGE, RENAME, SET
FILE, SET SECURITY, and CREATE/DIRECTORY report what VMS 7.1 reported
(`rms/taperefuse.go`, `dclcmd/security.go`). A search goes on from the
tape's position to the end and wraps around, as the ACP's wildcard
lookup does, and a file's resultant name is `MUA0:[]NAME;1`, since a
tape has no directories.

**Volume sets.** A file can run onto a second reel. A write that
reaches the end of the tape ends the volume where it is (a tape mark,
the EOV labels, two tape marks), unloads the reel, and returns a
`TapeVolumeNeeded` instead of finishing: the switch is a retry. The
caller asks the operators for the volume (`corevms/tapevolume.go`: a
request to the TAPES class through OPCOM, the answer taken by
`MountTable.TapeNextVolume`, which checks the new reel's labels and
writes the file's header labels again on it), then calls the function
again, which goes on where it was. A read that meets the EOV labels
after a section's data does the same. A program's RMS service waits
the way any service does (it returns `ErrWait` and is called again
when the operator has answered); a command waits in `Context.Wait`,
where Ctrl/Y ends it. A file's place is its relative volume and its
index on that volume, so a search of the set walks every volume,
asking for each, and a file ID's third part is the volume the file
starts on. The ACP's own `$QIO` functions stay on the reel that is
loaded; only RMS switches.

**BACKUP on a tape.** VMS's BACKUP doesn't use RMS or the ACP for a
tape. It mounts the tape foreign and writes the labels and the save
set's blocks itself, and govax does the same. `rms/tapesaveset.go`
writes a save set as one file of a volume (the labels that BACKUP
writes, then the blocks, each a record of the block size) and reads
one back by name. The save set's blocks are the same as on a disk
(`internal/backup`), with one difference: the writer hands each block to
the tape as soon as it is made, and asks the tape after each whether it
has passed the EOT marker (`backup.VolumeOutput`). When it has, the
writer ends the redundancy group early and carries the block that it has
already made over to the next volume, after a block that holds only the
save set's summary, as VMS does. The command
(`dclcmd/backupvolumes.go`) ends the volume, unloads the reel, and asks
for the next one, at the terminal or through OPCOM, before the writer
continues. Reading is the reverse: each volume's blocks are repaired
from their groups apart (`backup.ReadVolumes`), and a save set whose
trailer labels are EOV, not EOF, asks for the next section.

Before writing, BACKUP checks the reel (`dclcmd/backuptape.go`): its
label against the one required, and the expiration date of a file that
`/REWIND` would write over. Any trouble becomes a question with three
answers, QUIT, NEW, and OVERWRITE, asked at the terminal or of the TAPES
operators. The rules for a match, the next volume's label, and the
order of the messages are VMS 7.1's (testdata/bck201).

The labels that RMS writes are dated by the system's clock, not the
host's (`MountTable.Clock`), so that a test's run, whose clock starts
where VMS's did, writes the same reel as VMS.

A terminal script at govax loads a drive while MOUNT waits without
typing at the session (`ATTACH REEL`). The script's engine runs on a
goroutine of its own, and may not touch the machine, so it posts the
attach as a *host task* (`corevms/hosttask.go`), which the machine runs
the next time it looks at its events, between two processes' turns.

**Stackers.** A drive attached with `/STEP` has a *stepper*, a function
that the attachment carries (`rms/reelstep.go`). When the drive unloads
a reel, which DISMOUNT, `SET MAGTAPE/UNLOAD`, and a volume set's switch
all do through `TapeUnit.Unload`, the stepper attaches the next file of
the series in its place (`dclcmd/reelstep.go`): the same name with its
last number increased, checked against `containers.json` again if the
first reel came from there, and created blank with `/CREATE`, at most
99 times in one series (`maxStackerCreated`). The
volume wait then takes the reel that the stacker loaded as an
operator's reply, with no request made (`corevms/tapevolume.go`). Only
a forward request is served (`stackerServes`): a REMOUNT, for a volume
before the one loaded, goes to the operators, and so does a read that
finds a blank reel, since a blank reel may be initialized only for a
write. A reel that the wait refuses is unloaded, which steps again, up
to eight times before the operators are asked. When a switch is given
up (an aborted REMOUNT, or one that no one can answer), the drive may
hold a reel that isn't the mount's volume. The ACP marks the mount
*lost*, and the next function that reads or writes the tape asks for
its volume again (`readyMount`), leaving the other reel in the drive.

**The vault.** The vault is an operator made of Go, not a VAX process:
OPCOM is Go-side, so the vault reads the requests outstanding and
answers them there (`corevms/vault.go`). Each request for a volume
carries what it needs (`corevms.VaultNeed`): the drive, the label,
whether the volume is a disk, whether it will be written, and whether
a new reel may be made for it. MOUNT's assisted mount
(`dclcmd/assist.go`), BACKUP's first and later volumes
(`dclcmd/backuptape.go`, `backupvolumes.go`), and a volume set's
switch (`corevms/tapevolume.go`) each fill one in. A wait that makes no
request, MOUNT's for a reel in an empty tape drive, registers a
*volume wait* with its need instead (`corevms/vaultneed.go`), which the
vault can serve or give up, the mount then failing with MEDOFL.

The vault acts among the machine's events: `pollEvents` calls
`pollVault` between two processes' turns, which notes each request and
wait the first time it sees it, and serves it once `vax.vault.delay`
has passed on the system's clock. The next of those moments is one of
the timers that `nextTimer` gives an idle machine, so with
instruction-count time the clock moves on to it, as to any timer. To
serve a need, the vault finds the user's container
(`internal/vault`, which knows only the directory's layout and name
rules), creates a reel when the need allows, checks a later volume of
a save set against the reel's first file, and has the console load it
(`System.VaultLoader`, over `dclcmd/vault.go`). A load is a trusted
attach, as the command line's are, marked as the vault's
(`rms.Attachment.Vault`), so that the vault later takes out only its
own idle reels. A reel loaded for a request is held for the requesting
process (`vaultHold`) until a volume is mounted from it
(`rms.Attachment.Used`), the process ends, or a minute passes: another
process's request for the drive is put off meanwhile, and another
process's mount waiting on the drive doesn't take the new reel as its
own (`VaultHeldForAnother`, which dclcmd's `MountWait` asks). It then answers the request as REPLY would, from the
operator `_NODE$VAULT:` (`answerRequestBy`), or, for a wait, simply
lets the waiting MOUNT see the reel. A request it can't serve stays for
a person when one could answer it (`vaultPerson`), or is aborted.

Requests that the vault serves count as covered: a single-user
console's MOUNT, which would otherwise refuse to wait for an operator
who can't exist, makes its request when the vault would serve it
(`MountRequestCoveredFor`, `Environment.VaultServes`).

**Tapes on the host.** `govax tape files`, `extract`, `build`, and
`add` read and write labeled tapes without a machine
(`internal/tapehost`). Each mounts the reel in a mount table of its
own, in a drive that no system has, and runs rms's DIRECTORY and COPY
on it, so the tape is read and written by the same code as at DCL.
tapehost opens the host files that the host user names on govax's
command line, without the host gate that a VAX process's file access
asks, so no package but `cmd/govax` may import it.

### 8.10 What's VMS's and what isn't

- **No I/O hardware and no interrupts.** No device interrupts, IRPs, fork
  processes, or I/O postprocessing interrupt; drivers are Go functions,
  and most requests complete during `$QIO`.
- **The UCB, the CCB, and the IRP are Go records**, not in VAX memory, so
  a privileged program looking for VMS's I/O database finds none. Channel
  numbers are 8, 16, 24, ..., not offsets into a CCB table in P1.
- **Five drivers**: terminal, null, mailbox, disk, and tape (8.9). The
  tape ACP is Go, not a process, and its waits for a volume set's next
  reel are RMS's, not the ACP's.
- **No printer driver.** The line printers `LPA0:` to `LPA7:` are
  devices (11.8), and a program reaches one through RMS: COPY, DCL's
  OPEN/WRITE, and a `$CREATE` write to it as a record device, as to a
  mailbox (`corevms/recdevice.go`, `printdirect.go`), and its records
  are printed on the host when the file is closed (7.16). But no
  `$QIO` driver serves the class, so a program's own `$QIO` to a
  printer is `SS$_ILLIOFUNC`.
- **No network devices or associated mailboxes** (`$ASSIGN`'s mailbox
  name is kept and not used).
- **No I/O quotas** charged: BIOLM, DIOLM, BYTLM, and ASTLM never refuse a
  request.
- **A host-edited console** (8.5), when govax's input isn't a terminal
  or a one-shot command's output isn't: `IO$M_NOECHO` doesn't hide
  what's typed, a timed read's limit is the whole read's, and terminal
  output is the host's lines rather than VMS's line feeds and carriage
  returns. A driven terminal, the console at a terminal and every
  session's, does all of these as VMS does.
- **The console terminal's receive interrupt is never raised**; the
  registers work, polled.
- **EDT is Go, not an image.** It reads keys and writes its screen
  through the terminal's queues as a VAX program would (8.5), but no VAX
  code runs. While it runs, WHAT and `F$GETJPI` name the image VMS ran
  for it, EDT (7.11).

## 9. RMS and ODS-2

On VMS, a program's files go through two layers. **RMS**, the Record
Management Services, is what the program calls: it names a file, opens
it, and reads and writes *records* (lines of text, fixed-size entries,
keyed rows), keeping the details of how they're laid out in blocks to
itself. Beneath RMS is the **file system**, Files-11 On-Disk Structure
Level 2 (**ODS-2**): the disk's directories, file headers, and free-space
maps, which the disk's *ancillary control process* (the ACP, later the XQP)
maintains when RMS asks it through `$QIO` (section 8.5). On VMS, RMS is
VAX code that runs in executive mode in the program's own process, with
its buffers and internal structures in P1 space (the *Guide to OpenVMS
File Applications* describes what a program sees of it; the *OpenVMS RMS
Reference Manual* each service).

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
`ods2`. Everything else in govax that touches a volume, DCL's DIRECTORY
and COPY, LINK's libraries, the image activator, the page file, goes
through `rms` too, so there is one idea of what a volume holds and who
has a file open. A few packages import small pieces of `ods2` that hold
no volume: the on-disk UIC type, which a caller hands `rms` as a new
directory's owner; the error `rms` passes back for a bad directory name;
and the conversion of a VMS date to a time.

### 9.1 The `ods2` module

`github.com/tucats/ods2` is a separate Go module: a library for ODS-2
volumes held in host files, with a command-line tool of its own. It knows
nothing of the VAX, of FABs, or of govax. `go.mod` pins a tagged release;
a local `go.work` can put a sibling checkout in its place while both are
being changed.

**Containers.** A volume lives in a *container*, a host file whose bytes
are the disk's logical blocks, block 0 first (`diskimage`). A container can
also be a raw CD-ROM sector dump, which is read-only, or no file at all:
ods2's `MemoryImage` keeps the blocks in Go memory, the host's and not the
VAX's, in 64 KB chunks made by the first write of a block that isn't all
zeros, so an empty disk costs nothing and a block never written reads as
zeros. Every read and write of the volume is a whole 512-byte block of the
container, numbered by *logical block number* (LBN). Nothing above
`diskimage` can tell the kinds apart: a volume sees only a `Container`,
and is writable if its container has a `WriteBlock` method.

**Mounting** (`volume.Mount`) reads the *home block*, near the start of the
disk, which gives the volume's label, cluster size, and where its index
file is. The **index file**, INDEXF.SYS, holds a *file header* for every
file on the volume, one block each, by file number. Its own header sits at
a block the home block's fields locate directly, which breaks the circle:
from there the rest of INDEXF.SYS can be mapped like any file, and then any
other file's header found through it.

**The home block's copies.** The home block isn't one block. INITIALIZE
writes it into INDEXF.SYS's virtual blocks 2 through three times the
cluster factor: the rest of the boot block's cluster, the primary's
cluster, and the secondary's, so a volume whose primary is damaged can
still be mounted from another copy. Each copy records its own place
(its LBN and VBN), so the copies differ only there and in their
checksums. SET VOLUME changes the volume's settings (its label, owner,
protection, extension, retention, and the rest) through ods2's
`Device.UpdateHome`, which rereads the primary from the disk, applies
the change, and writes every copy, each keeping its own place. A copy
that isn't a valid home block where it lies is left as it is, so that
ANALYZE/DISK_STRUCTURE still sees the damage. The change also goes to
the mounted device's copy in memory, so the mount sees it at once.

**SECURITY.SYS**, file (10,10,0), the tenth reserved file VMS 7.3's
INITIALIZE makes, holds the volume's security profile: one block of
items (an owner, a protection code, ACEs, the label), led by a header
with the items' total length and an XOR check of the rest.
The home block keeps the owner and protection too, which an older VMS
read, so a change to either is written in both places. ods2 reads the
profile with `Volume.Profile` and writes it with `Volume.SetProfile`;
its decoder (`ondisk.DecodeVolumeProfile`) checks every length against
the block, and a block that doesn't decode is read as no profile at
all.

**A file** is named, at this level, by its *file ID* (FID): the file's
number in the index file, a sequence number bumped each time the slot is
reused (so a stale FID is caught), and a relative volume number. Its header
holds its attributes (the record attributes RMS needs, dates, owner,
protection, ACL) and its *map*: retrieval pointers, each a run of
contiguous logical blocks. `volume.File` has the header and the map
resolved into `Extents`, and its *virtual blocks* (VBNs, numbered from 1
within the file) are found by walking them:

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

A block the file has been given but never written reads as zeros, as VMS
guarantees, rather than as whatever a deleted file left there.

**Directories** are files too, of a special format: a sorted list of
names, each with its versions in descending order and each version's FID.
`volume.Directory` looks a name and version up, lists, inserts, and
removes; the master file directory, `[000000]`, is always file (4,4,0).

**Free space** is two bitmaps: BITMAP.SYS, a bit per cluster of the disk,
and the index file's own bitmap of header slots. ods2 reads each into
memory the first time something allocates. An allocation is written
back before anything uses it: `Extend` writes the storage bitmap before a
header maps the new blocks, and `CreateHeader` marks and writes a slot's
bit before the header goes in it, each bitmap writing only the blocks
that changed. A free waits for the caller's flush, which rms makes at the
end of each operation, and for `Volume.Dismount`. So a crash in the
middle can leave only blocks or a slot marked in use that no file has,
never a file whose blocks are marked free: space leaks, and nothing is
handed out twice. ANALYZE/DISK_STRUCTURE/REPAIR finds and reclaims the
leak (9.15).

**Records.** ods2's own `rms` package reads and writes records in a
sequential file's blocks by its record format (`odsrms.Reader`,
`odsrms.Writer`):

| Format | On disk |
| --- | --- |
| FIX, fixed length | each record its size in bytes, padded to a word |
| VAR, variable length | a word's length, the bytes, a pad byte to a word; a block's records end with `FFFF` |
| VFC, variable with fixed control | as VAR, the length counting the fixed control area (FAB$B_FSZ bytes) that leads the record |
| STM, STMLF, STMCR | bytes ending with CR LF, LF, or CR |
| UDF, undefined | bytes, with no records at all |

A *record's file address*, its RFA, is the VBN of the block holding its
first byte and that byte's offset in the block; govax keeps a sequential
record's position as its byte offset in the file, from which the RFA
follows.

Here is a small file govax made, two lines copied from the host into a VAR
file with carriage-return carriage control, as DCL's DUMP shows its one
block:

```text
Dump of file DUA1:[000000]PARTS.DAT;1 on 11-NOV-2026 12:37:58.69
File ID (11,1,0)   End of file block 1 / Allocated 1

Virtual block number 1 (00000001), 512 (0200) bytes

 00000000 FFFF3032 2D342F31 2054554E 000A0030 322D342F 3120544C 4F42000B ..BOLT 1/4-20...NUT 1/4-20...... 000000
 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 ................................ 000020
```

Read from the right: `000B`, a length of 11, then `BOLT 1/4-20` and a pad
byte; `000A`, 10, then `NUT 1/4-20`, even, so no pad; then `FFFF`, the end
of the block's records. The file is number 11 on the volume, its slot used
for the first time.

### 9.2 Mounted volumes

`rms.MountTable` (`rms/mount.go`) is the system's table of mounted
volumes: device name to an open `ods2` volume, with whether it was mounted
for writing. It's system state, shared by every process (`corevms.System`
holds it), and has no locking: one goroutine runs every process, switching
only between instructions (section 7), so no two operations on it ever
overlap.

**Dates.** A file's dates on a volume are the system's time, as on VMS:
the creation and revision dates in its header, a rename's revision, the
expiration date that retention sets, and INITIALIZE's dates. The
system's time is the table's `Clock` (`corevms` gives it `System.Clock`),
which runs apart from the host's under SET TIME, on the clock that
counts instructions, or in a test that starts its clock where a VMS run
did. `ods2` writes most of these dates itself, so each volume the table
mounts or initializes is given the clock (`rms/volclock.go`,
`volume.Volume.SetClock`), and what rms writes on a file is dated by the
file's device (`volume.Device.Now`). The commands that date what they
write, such as BACKUP's save sets and records, SET's revisions, and
LIBRARY, ask the process's clock (`dclcmd`'s `systemNow`). On the clock
that counts instructions, time stands still while govax carries out a
command in Go, so two commands in a row can give a file the same date,
where VMS's clock would have moved on; a file revised at the very time
of its backup is not "since" it, so a test lets time pass with WAIT.

**Containers in drives.** A container is to govax what a pack is to a
disk drive. The mount table keeps, beside the mounted volumes, each
drive's *attachment* (`rms/attach.go`): the container's name and host
path, the open host file, whether the drive is write-locked, and how
long it stays. A *standing* attachment (SYSMAN's CONTAINER ATTACH, or
govax's `--attach` and `--mount`) stays across DISMOUNT; a mount's own
(MOUNT/CONTAINER) goes with the dismount (`endMount`). The file is opened
when it is attached, after checking that it is a regular file (with
O_NONBLOCK, so that a named pipe can't make govax wait, and checked
again once open), and that open file is what a mount reads: a file
swapped on the host afterwards isn't the one mounted. One file can be
in one drive only, compared by its identity (`os.SameFile`), not its
name, and only in its own kind of drive: `internal/containerkind` reads
the file's first bytes for a Files-11 home block or a tape image's
records, and the attach refuses the other kind, or the other class
that `containers.json` gives the file. Who may attach which container is decided in one place,
`dclcmd/containers.go` (OPER, the root's `containers.json`, the host
gate), and each attach and detach is an OPCOM message
(`corevms/containernotice.go`).

**The services and the engine.** A mount is `$MOUNT`'s, and a dismount
`$DISMOU`'s, whoever asks: MOUNT and DISMOUNT are VAX programs,
`SYS$SYSTEM:VMOUNT.EXE` and `DISMOUNT.EXE` (PL/I, `internal/mountcmd`),
that read the command with the CLI$ routines, build the item list, call
the service, and exit with its status. The services are in shareable
images, MOUNTSHR.EXE and DISMNTSHR.EXE, as on VMS; their stubs run
`internal/mountrtl`, which decodes the item list into a
`corevms.MountItems` and calls the *mount engine* through the System's
`VolumeServices` (`corevms/volumeservices.go`). The engine is
`dclcmd`'s (`MountVolume`, `DismountVolume`), where the device checks,
the containers, and the alarms already were; the console sets it on
the System (`console/volumeservices.go`, a `dclcmd.Context` made from
the calling process's `Environment`, its `Service` set), so that
`mountrtl` never imports `dclcmd`. The engine writes the service's
messages, when `MNT$M_MESSAGE` asks, and returns a condition value with
the inhibit bit set once its message is out, so DCL writes nothing
more. The mounts govax makes itself (the system volume, the startup
volumes, `--attach`) call the engine directly, and the command's Go
handlers stay as the fallback where no image can run (process 1 of a
multiuser system, which runs `SYSHUTDWN.COM`, or a system volume
without the images), the same engine under both. `GOVAX$MOUNT_CONTAINER`,
govax's own MOUNTSHR entry, is MOUNT/CONTAINER's: no item code names a
host file, so a program's `$MOUNT` can't reach the host, and the
routine asks what CONTAINER ATTACH asks before the engine attaches the
container for that mount.

The engine mounts the volume in the drive's container on the
device name, `DUA1` say, after checking the label that `MNT$_VOLNAM`
gives against the volume's, with the logical name `DISK$label` (section
8.1). A drive with no container is empty: MOUNT
fails with `MOUNT-F-MEDOFL`, or without `MNT$M_NOASSIST` asks the
operators through OPCOM and waits for a container to be attached or a
reply (`dclcmd/assist.go`). That wait is a service's (section 7.6): the
engine returns a `MountPending` (`dclcmd.MountWait`), which `$MOUNT`
keeps on the `Environment` and returns `ErrWait` with its `Ready` as the
wait's test; each time the XFC runs again, `Next` takes the mount up
where it stopped. The process waits while the others run, Ctrl/Y
interrupts it, and an image's rundown or the process's deletion cancels
the request (OPRQSTCAN). An assisted mount needs TMPMBX or PRMMBX, for
the reply's mailbox. A new mount also asks the drive's security
profile for read or control access (`corevms/secobjects.go`'s device
objects, VMS's default `(S:RWPL,O:RWPL,G:R,W)` owned by [SYSTEM]). Device names are
compared after `normalizeDeviceName`, so `DUA1`, `dua1:`, `_DUA1:`, and
`_GOVAX$DUA1:` are one entry. `$DISMOU` refuses a volume a process has a
file open on (`FilesOpenError`, DISM's CANNOTDMT and USERFILES), and the
system volume (section 11) altogether; the page file's volume says so in
its refusal.

**Marked for dismount.** With `DMT$M_OVR_CHECKS` (DISMOUNT
/OVERRIDE=CHECKS), a volume with files open is *marked* instead
(`rms/marked.go`): its mounts and logical names go at once, but the
`ods2` volume stays open for the files already open on it.
`lookupVolumeToOpen` refuses a new open with `RMS$_DNR` (STV
`SS$_DEVNOTMOUNT`), every `$MOUNT` of it is DEVMOUNT, `$GETDVI` reports
DEV$M_DMT with a mount count of 0, and SHOW DEVICE says "Mounted
dismount". The close of its last file (the openers' count in
`rms/sharing.go`, which also gives SHOW DEVICE/FILES its list) runs the
dismount that was put off, with what a dismount does then: the private
device deallocated, the alarm raised.

A volume mounted read-only takes `$OPEN`s that only read; a `$CREATE`, or
an `$OPEN` asking to write, is `RMS$_PRV`.

**Volumes among users.** VMS mounts a volume in one of four ways, and
the way decides who may use it and where its `DISK$label` name goes: for
the system (MOUNT/SYSTEM, the system table), for a UIC group (/GROUP, the
group table), shareable (/SHARE, the job table of each job that mounts
it), or private to one job (no qualifier, the job table). Each mounted
volume carries an `rms.Ownership` (`rms/mountkind.go`), plain numbers that
`rms` keeps and doesn't interpret: the `MountKind`, the UIC group of a
group volume, the owning PID of a private one, and `Jobs`, one entry, the
job's master PID, for each MOUNT a job made. The mount count VMS reports,
UCB$L_MOUNTCNT, counts mounts, not jobs: a job that mounts a shared
volume twice counts twice. A system or group volume's own MOUNT counts
one more until a DISMOUNT takes it (`BaseGone`), so `MountCount` is
`len(Jobs)`, plus that one. `Join` adds a mount (MOUNT/SHARE, of any
volume but a private one), `Leave` removes one, `DropBase` the system or
group mount, and `LeaveAll` every mount a job made. The volume is
dismounted when its count reaches 0.

The decisions are corevms's and dclcmd's, which know about processes:

- **Reach.** Only a private volume is kept from anyone.
  `Environment.VolumeReach` (`corevms/volumes.go`) refuses a process
  outside the owner's process tree unless it holds SHARE, and RMS turns
  the refusal into `RMS$_DNR`, "device not ready, not mounted, or
  unavailable", with `SS$_DEVALLOC` as its STV (`rms/reach.go`). A
  tape's mount is ruled the same way: rms finds a tape for a process
  only through `lookupTape`, as it finds a disk only through
  `lookupVolume`, and `TestNoUncheckedVolumes` holds every other lookup
  of either to a named reason. A
  shared volume that the caller's job hasn't mounted is reached as a
  system volume is: the job table's `DISK$` name is a convenience, not a
  key, and the files' protection decides the rest (9.13).
- **Allocation.** A private MOUNT allocates the device to the job's
  master, in executive mode, so that image rundown leaves it, and the
  DISMOUNT that ends the volume deallocates it. SHOW DEVICE/FULL reports such a device as "deallocate
  on dismount".
- **Refusals.** MOUNT of a device another job's private volume holds is
  MOUNT's own `%MOUNT-F-DEVALLOC`, and of a device with any other volume,
  but for MOUNT/SHARE, `%MOUNT-F-DEVMOUNT`: facility 114, the layout VMS
  uses, not govax's.
- **DISMOUNT** removes one mount. If the caller's job has one, that goes,
  whatever the kind; otherwise the system or group mount goes, with
  SYSNAM or GRPNAM, which the privilege rules check
  (`ruleDismountSystem`, `ruleDismountGroup` in `corevms/privrules.go`).
  A shared volume with no mount of the caller's is `%DISM-W-CANNOTDMT`
  over `SS$_DEVNOTMOUNT`.
- **The job's end.** `dismountJobVolumes` runs when a process is
  deleted. For a job's master, it is `LeaveAll`, and the job's `DISK$`
  names go. A subprocess's own private volume isn't dismounted: it and
  its device pass to the master (`passVolumesToMaster`), as VMS 7.1 left
  them.

These rules were held to what VMS 7.1 did, case by case, by a probe of
two jobs and two users on a real VAX, which a test replays.

**RAM disks**, VMS's DECram names, `MDA0` and up, are volumes with a
`MemoryImage` for a container (`rms/ramdisk.go`). Their memory belongs to
the device, not to a mount, so the mount table keeps a second map, from
device to image: `DefineMemory` (DCL's `DEFINE/DEVICE MDA`) makes one,
holding every disk's defined size to `vax.ramdisk.limit`, and
`MountMemory` mounts it. Each mount is given a *view* of the image, a
container whose `Close` ends only the view, so `Volume.Dismount` closes it
as it would close a file and the blocks stay for the next mount, bitmaps
and all. The first mount initializes a view first, as `INITIALIZE` would a
file (`initializeOptions`, shared by both); a read-only mount's view is
wrapped so that it has no `WriteBlock`. The images are freed when the unit
is defined again and at the session's end (`ReleaseMemory`, after
`DismountAll`). The startup procedure govax supplies makes one, MDA0, for
SYS$SCRATCH.

### 9.3 From a service call to Go

A program calls an RMS service as it calls any system service,
`CALLS #1,G^SYS$OPEN` with a FAB's address in its argument list, and the
system service vector sends it into Go (section 10). corevms's service
table has one entry per RMS service (`corevms/rms.go`): `$CREATE`,
`$OPEN`, `$CONNECT`, `$DISCONNECT`, `$CLOSE`, `$GET`, `$PUT`, `$FIND`,
`$UPDATE`, `$DELETE`, `$TRUNCATE`, `$REWIND`, `$FLUSH`, `$FREE`,
`$RELEASE`, `$WAIT`, `$READ`, `$WRITE`, `$PARSE`, `$SEARCH`, `$DISPLAY`,
`$ERASE`, `$RENAME`, and `$EXTEND`. Each entry is a small wrapper around
`rms`'s handler, which has the same shape as a service with a different
first argument:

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

`rms` can't take a `corevms.Environment`: corevms imports `rms`, and Go
forbids an import cycle. So each call builds an `rms.Context`
(`rms/context.go`, filled by `Environment.rmsContext`): the process's
memory and CPU, its open files (`rms.FileTable`), its logical names, its
`rms.Session` (default directory), the mount table, and, as function
fields, what RMS needs of the rest of VMS: the shared terminal's queue
(`AwaitTerminal`), mailboxes and NL: (`Devices`), the lock database and the
process's PID, a way to wait for a record lock (`AwaitLock`), the clock, the
I/O counts, and a channel for a user file open (`AssignFileChannel`).

A handler reads the FAB or RAB, does its work, stores the status in the
block's STS (and STV), and returns the same status as R0: `storeStatus`
(`rms/status.go`) does both at once, so a program may check either. A Go
`error` is something else: a field the program's own memory can't supply
(a FAB on a page it can't read), which goes back through the service's XFC
instruction as that instruction's failure, an access violation as any
instruction would raise (section 10).

**Ill-formed calls.** "Every RMS service call requires an interface data
structure (FAB or RAB) which is writable in caller's mode and not currently
in use for another operation" (the manual's 2.4.1). Before a service runs,
`rmsBlockFault` checks its block (both FABs, for `$RENAME`): that the
caller's mode may write it for its whole length, by the page table entries'
protection as PROBEW tests it, so no page is brought in for the test;
that its identification byte, FAB$B_BID or RAB$B_BID, says it's the kind
the service takes (`$WAIT` takes either); and that its length byte isn't
less than the block's, 80 bytes for a FAB, 68 for a RAB. A block that fails
is `RMS$_FAB` or `RMS$_RAB`, or `RMS$_BLN` for the length. A block is *in
use* while a service on it waits (a terminal `$GET` with no line typed yet,
a record lock, a full mailbox), during which the process may take an AST,
and while an operation on it is `RMS$_PENDING`, until the `$WAIT` that
finishes it; another call on it is `RMS$_BUSY`, but for the waiting call
itself, run again from its own frame, and the `$WAIT`. RMS can't trust an
ill-formed call's block, so the status goes only in R0: nothing is stored
in the block, and no completion routine is called.

**Completion routines.** After the FAB or RAB, an RMS call may name an
*error* and a *success completion routine*, which RMS calls as an AST, with
the block's address as the AST parameter. For an operation that completes
during the call, the manual says the routine "executes prior to returning
control from the service call" (2.4.3). `rmsCompletion` queues the AST for
the routine the status chooses, in the caller's mode, as the service
finishes; the engine delivers it at the next instruction boundary, which is
still inside the service's vector entry, before its RET (section 7.7). The
service's R0 survives the AST.

**Asynchronous operations.** With FAB$V_ASY or RAB$V_ASY a program asks for
a service to return before its I/O is done, and `$WAIT`s for it later.
govax's RMS finishes every operation during the call, ASY or not, but one:
a `$PUT` to a mailbox, which on VMS too isn't done until the message has
been read. With ASY it returns `RMS$_PENDING`; `$WAIT` waits for the reader
and stores the real status, and the `$PUT`'s completion routine, remembered
until then, is called at the `$WAIT`.

**SET DEBUG RMS** prints each RMS call's control block as the service left
it (`rms/trace.go`). Here is a program reading PARTS.DAT (9.1) with
`$OPEN`, `$CONNECT`, `$GET` until it fails, and `$CLOSE`, printing each
record with LIB$PUT_OUTPUT:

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

The `$OPEN` filled in the file's organization (sequential, 0), record
format (VAR, 2), attributes (CR, 2), and allocation from its header, and
its IFI, 4. `$CONNECT` copied the IFI to the RAB's ISI. The third `$GET`
met the end of the file. `$CLOSE` cleared the IFI. The rest of this section
follows those calls through `rms`.

### 9.4 The control blocks

A program describes what it wants in blocks in its own memory, and RMS
reads and writes their fields there, by their VMS offsets:

| Block | What it is | govax's offsets |
| --- | --- | --- |
| FAB, file access block | one file: its name (FNA/FNS) and default name (DNA/DNS), the access wanted (FAC) and the sharing allowed (SHR), organization (ORG), record format (RFM), attributes (RAT), sizes (MRS, ALQ, DEQ, BKS, FSZ), options (FOP); RMS returns the IFI, STS, STV, and the device's characteristics (DEV, SDC) | `rms/fab.go`, from `vmsdef.FABFields` |
| RAB, record access block | one record stream on a FAB's file: the access mode (RAC: sequential, keyed, by RFA), options (ROP), the user buffer (UBF, USZ), the record buffer (RBF, RSZ), the key (KBF, KSZ, KRF), the RFA, a prompt; RMS returns the ISI, STS, STV, RFA, and RSZ | `rms/rab.go`, from `vmsdef.RABFields` |
| NAM, name block | name processing's results: the expanded and resultant strings and their buffers, the FID, the directory's ID (DID), the device's name (DVI), the FNB bits, the wildcard context (WCC), the related file (RLF) | `rms/nam.go` |
| XABs, extended attribute blocks | a chain from FAB$L_XAB: dates (XABDAT, XABRDT), protection (XABPRO), allocation (XABALL), the file header's characteristics (XABFHC), an indexed file's keys and summary (XABKEY, XABSUM) | `rms/xab.go`, `rms/indexedxab.go` |

Every field is read when a service needs it, through the process's page
tables in the current mode (`Context.loadByte`, `storeLongword`, ...), and
written back the same way; nothing about a FAB or RAB is kept in Go but
what its IFI or ISI names. A string RMS reads, a file name, is exactly
FNS bytes from FNA, never NUL-terminated.

The FAB and RAB's offsets were checked against VMS's own `$FABDEF` and
`$RABDEF` and are kept in `vmsdef`, where the console assembler's `.FAB`
and `.RAB` read them too, so the two can't disagree.

### 9.5 Names

A file name a program gives RMS is rarely complete. `PARTS.DAT` has no
device or directory; `SYS$LOGIN:NOTES` has a logical name for its device
and directory and no type; `[-]` is relative to wherever the program is.
*Name processing* turns it into the *expanded specification*, the
`DUA1:[000000]PARTS.DAT;` that names one place to look. govax has one name
processor (`rms/name.go`'s `expandNames`) for every service and for DCL's
utilities, which reach it through `logicals.go`'s `expandSpec`, so the same
name means the same file wherever it's typed.

A name is filled in from four sources, each supplying only the fields the
ones before it left out (the RMS manual's FAB$L_DNA and NAM$L_RLF):

1. the primary name, FAB$L_FNA, after its logical name is translated;
2. the default name, FAB$L_DNA, translated the same way;
3. the *related file*'s resultant string (NAM$L_RLF), for the device,
   directory, name, and type, or with FAB$V_OFP only the name and type;
4. the process's defaults: SYS$DISK's device and the default directory.

A relative directory (`[.SUB]`, `[-]`) applies to the directory the later
sources give. What no source gives stays empty: no name, a type of `.`, a
version of `;`. A field is checked as it's scanned (`scanFields`): letters,
digits, `$`, `_`, `-`, and the wildcards, names and types up to 39
characters, eight directory levels, each fault its own status (`RMS$_DEV`,
`RMS$_DIR`, `RMS$_FNM`, `RMS$_TYP`, `RMS$_VER`, `RMS$_SYN`).

**Logical names.** Only the leftmost part of a name is a candidate, the text
before its first colon, or the whole name when it has none, and only if
it's a name's characters. It's looked up through LNM$FILE_DEV in the
process's logical name tables (`lnm.Database.TranslateFileSpec`), and its
equivalence string takes its place; the result is looked at again from the
start, up to `LNM$C_MAXDEPTH` times, until nothing translates or the
equivalence was terminal. A field that both the program and the
translation give is an error, as VMS 7.1 has it. A name beginning with `_`
is physical and isn't translated.

- A **search list**, a name with several equivalence strings, makes several
  expanded names, one per element in order; `$OPEN` tries each until a
  file is found, and `$SEARCH` searches each in turn.
- A **concealed** name (`DEFINE/TRANSLATION=CONCEALED`) stays in what RMS
  shows: the expanded and resultant strings say `SYS$SYSDEVICE:` rather
  than `_DUA0:`, while the volume is found by the device behind it.
- A **rooted directory**, a concealed name translating to a device and a
  directory ending in a period, `_DUA0:[SYSTEM.]`, makes that directory
  look like a volume's master file directory: `SYS$SYSROOT:[SYSEXE]` is
  `[SYSTEM.SYSEXE]` on the disk, and `[-]` can't climb out of it. A name
  is kept as a device, a root, and a directory relative to the root
  (`parsedName`), joined only when the volume is searched (`volumeDir`).
- A **process-permanent file**'s name, SYS$INPUT and its kin (section 8.7),
  ends name processing: its equivalence string is an escape and an IFI, not
  a name, and the open goes to that file (`parsedName.Permanent`).

**The default directory** is the process's `rms.Session` (`rms/session.go`):
`Default`, the directory SET DEFAULT last set, and the logical name
SYS$DISK, which holds the default device, as on VMS. A new process gets a
copy of its creator's (`Session.ForProcess`).

**`$PARSE` and `$SEARCH`** (`rms/parse.go`, `search.go`) are name
processing on its own, with its results in a NAM, and the search for the
files that match. VMS searches two ways, and govax does both as VMS 7.3's
probe showed them: a name with no wildcard directory and no search list
keeps no context, NAM$L_WCC holding the position of the directory entry
last returned, so each `$SEARCH` starts again from the expanded string; a
wildcard directory (`[*]`, `[TEST...]`) or a search list keeps a context,
which `$PARSE` makes and the FileTable holds (`searchState`), WCC holding
its number. After the last match the status is `RMS$_NMF`, or `RMS$_FNF` if
nothing matched at all.

### 9.6 Opening and closing

**`$OPEN`** (`rms/open.go`'s `SysOpen`) goes in VMS's order:

1. Read FAC and SHR. A FAB asking for no access is opened for GET.
2. Check the NAM and the XAB chain, and FOP's options that refuse at once:
   FAB$V_PPF (for executive mode, which no program's call is), a user file
   open whose sharing lets others write without FAB$V_UPI, block I/O that
   lets others write.
3. With FAB$V_NAM, open by the NAM's FID, or its DID and name, skipping
   name processing.
4. Run name processing. For each expanded name in turn (more than one for a
   search list), stopping at the first that opens or fails for a reason
   other than not finding the file:
   - a process-permanent file: an *indirect* open (section 8.7), no file
     opened, the FAB given an IFI that names the permanent entry;
   - a mailbox or NL: (a `RecordDevice` stream, `rms/recdevice.go`);
   - the terminal, TTA0:;
   - otherwise a volume file: find the mounted volume (`RMS$_DNR` if the
     device holds none, `RMS$_DEV` if there's no such device), resolve the
     directory (`RMS$_DNF`), look the name and version up (`RMS$_FNF`; no
     version or `;0` is the highest, `;-1` the one below it), and open the
     file by its FID (`openFID`).
5. Fill in the FAB from the file's header (ORG, RFM, RAT, MRS, ALQ, ...),
   the NAM (expanded and resultant strings, FID, DID, DVI), and the XABs;
   store the IFI.

`openFID` is where the file is opened twice over, once for each layer of
sharing (9.9): `MountTable.claimOpen` adds the open to the file's list of
RMS openers if every opener's access and sharing allows it, and
`Volume.Access` adds it to the file system's accessors. Either can refuse,
`RMS$_FLK`, "file currently locked by another user". The result is a
`FileHandle` (`rms/ifi.go`) in the process's `FileTable`, under a new IFI.

**`$CREATE`** (`rms/create.go`) checks the FAB's organization, record
format, and sizes, and an indexed file's XABKEYs and XABALLs, in VMS's
order, then makes the file: the next version above the directory's highest
(or the one asked for; with FAB$V_MXV, whichever is higher), a header with
the record attributes, an entry in the directory (`Volume.CreateFileVersion`).
FAB$V_CIF opens a file that's already there instead; FAB$V_TMP and TMD make
one with no directory entry, deleted at its close with TMD.

**The file table.** A `FileHandle` is one open file: the shared
`volume.File` and the open's `volume.Access`, the FAC and SHR it was opened
with, its place among the RMS openers, its stream's state (9.7), its record
locks, and, for a relative or an indexed file, that organization's state.
`FileTable.Alloc` gives the lowest IFI not in use from 4 up (which IFIs
VMS's RMS hands an image's files no probe has recorded); a FAB whose IFI no
open gave out, never opened or already closed, is `RMS$_IFI`.

**`$CLOSE`** writes what the stream still holds to the volume (a `Writer`'s
last partial block) and the header's end of file and longest record; for a
file opened to write, it sets the revision date and count (from an XABRDT
the FAB names, or now and one more) and applies an XABPRO; then it ends the
file system access and the RMS claim, and clears the IFI. The header goes back to the disk with the last accessor's
deaccess; a file deleted while open is deleted then. At image rundown
`FileTable.Rundown` closes every file the image left open, its records
written, as VMS's RMS rundown does; the process-permanent files stay.

### 9.7 Records

**`$CONNECT`** (`rms/connect.go`) starts a record stream: it copies the
FAB's IFI to the RAB's ISI and *arms* the file for the access FAC asked for,
an `odsrms.Reader` for GET and an `odsrms.Writer` for PUT (both for both).
A relative or indexed file has no Reader or Writer; its stream is its own
organization's (9.8). govax keeps one stream per open file, so a second RAB
connected to the same FAB continues the first's stream rather than starting
another.

**The stream's context** (`rms/stream.go`) is what the *Guide to OpenVMS
File Applications* (8.6, Table 8-3) says a stream remembers between
operations, as two positions, byte offsets in the file:

- the **current record**, the one the last successful `$GET` or `$FIND`
  reached, which `$UPDATE`, `$DELETE`, and `$TRUNCATE` act on; any other
  operation, and any failure, leaves none;
- the **next record**, where a sequential `$GET` or `$FIND` reads: the
  first record after `$CONNECT` (the end of the file with RAB$V_EOF), the
  one after the current record after a `$GET`, the end of the file after a
  `$PUT`. A `$GET` right after a `$FIND` reads the record the `$FIND` found.

**`$GET`** (`rms/get.go`) takes the record RAB$B_RAC chooses (the next one;
with RAB$C_RFA the one at RAB$W_RFA) and copies it into the *user buffer*,
RAB$L_UBF, of RAB$W_USZ bytes, which `$GET` requires: without one it's
`RMS$_UBF` or `RMS$_USZ`, before any record is read. A record longer than
the buffer is cut to it with `RMS$_RTB`, a warning whose STV is the
record's whole size. RAB$W_RSZ gets the length stored, RAB$L_RBF the
buffer's address, and RAB$W_RFA the record's RFA.

So a `$GET` from the program in 9.3 goes like this:

1. The wrapper builds a Context and calls `rms.SysGet`, which reads the
   RAB's ISI, 4, and finds the FileHandle in the FileTable.
2. It isn't a terminal, a mailbox, or a relative or indexed file, so
   `locate` (`stream.go`) picks the next record's offset, takes a record
   lock if the stream locks records (9.9), and asks the handle's Reader for
   the record at that offset.
3. The Reader (ods2's `rms/reader.go`) needs block 1 of the file, and asks
   the `volume.File` for it: `ReadBlock` walks the extents to an LBN and
   reads that block of the container, one host `ReadAt` of 512 bytes.
4. The Reader takes the length word, 11, and the eleven bytes after it.
5. `storeRecordStatus` copies them into the program's buffer through its
   page tables, stores RSZ, RBF, and STS, and returns `RMS$_NORMAL` as R0.

**`$PUT`** (`rms/put.go`) writes RAB$W_RSZ bytes from RAB$L_RBF. On a
sequential file it goes at the end only, when the next record is the end
of the file; anywhere else it's `RMS$_NEF`, unless RAB$V_TPT cuts the file
off there first. The Writer frames the record by the format, keeps a
partial block in memory and writes each block as it fills; a file others
also have open is written through, each record on the disk with the end of
file moved past it before `$PUT` returns, so their streams see it.

The rest work on the current record: **`$FIND`** locates without copying;
**`$UPDATE`** rewrites the current record in place (the same length on a
sequential file; a stream file's record may change length, as on VMS);
**`$DELETE`** is `RMS$_IOP` on a sequential file, as on VMS; **`$TRUNCATE`**
ends the file at the current record; **`$REWIND`** starts the stream again;
**`$FLUSH`** writes what the stream holds. On a fixed-length sequential file
a program may also reach a record by its number (RAB$C_KEY, the number at
RAB$L_KBF; `rms/keyed.go`, `keyedput.go`).

### 9.8 Relative and indexed files

A **relative file** (`rms/relative.go`) is a row of numbered cells, one
record a cell, record 1 first. A program reaches a record by its number, or
in sequence, which passes over cells that hold none. Block 1 is the
prologue (the first data block, the maximum record number, the end of
file, a checksum); the cells follow in buckets of FAB$B_BKS blocks, each
cell a control byte (never used, a record, a deleted record) and room for
the largest record. No manual gives the layout; it was read from files VMS
7.1 made, and govax's are the same byte for byte. RMS reads and writes
the cells' blocks itself, through the `volume.File`, with no ods2 Reader.

An **indexed file** keeps its records in order of one or more keys, so a
program can ask for "the record whose part number is 1234". Its structure
is `internal/isam`'s, a package that knows nothing of RMS or of VAX memory:

- The file is divided into *buckets*, 1 to 63 blocks each, RMS's unit of
  I/O. The first blocks are the *prolog*: a *key descriptor* per key (where
  the key is in a record, its type, its root bucket) and an *area
  descriptor* per area (a set of buckets of one size).
- Each key has a tree of buckets: level 0 is the data level, and each level
  above it an index whose entries are "the highest key in that bucket
  below". Every level's buckets are also chained in key order, so reading
  in sequence never climbs the tree.
- Key 0, the primary key, keeps the records themselves in its level 0. Each
  alternate key keeps *SIDRs* there, a key value and pointers to the
  records having it.
- A record's RFA is the bucket it was first written into and an ID unique
  in that bucket, and never changes: when a split moves a record, the old
  bucket keeps an *RRV*, a record reference vector, saying where it went.
  That's why an alternate key's pointers, and an RFA a program kept, still
  work after the file grows.

`isam` finds, reads in order, adds (splitting full buckets, adding index
levels), updates, and deletes, on a `Blocks` interface. `rms/indexed.go` is
what RMS puts around it: a `$CREATE`'s FAB and XABKEYs and XABALLs checked in
VMS's order and turned into an `isam.Spec`, and the blocks isam reads and
writes, which are the volume file's. `indexedrecords.go` is the record
services on one: `$GET`, `$FIND`, `$PUT`, `$UPDATE`, `$DELETE`, and
`$REWIND` by key (RAB$B_KRF the key, KBF and KSZ its value, ROP's KGE and
KGT for "equal or greater" and "greater"), in sequence on the key of
reference, and by RFA. Only Prolog 3 files are read, by the author's
choice; an older prolog is `RMS$_PLV`.

### 9.9 Sharing a file

Several processes may have one file open at once, and RMS decides who may
do what with it in two layers, as VMS's does.

**RMS's rule** (`rms/sharing.go`) is the *Guide to OpenVMS File
Applications*' (7.1.2, Tables 7-3 and 7-4), by record operation: GET, PUT,
UPDATE, DELETE. An open *asks* for the operations its FAB$B_FAC names (GET
whenever it asks for any) and *allows* the others its FAB$B_SHR names (none
with FAB$V_NIL; with SHR 0, reading if it only reads and nothing if it
writes). A new opener may join if every operation it asks for is one each
current opener allows, and every operation each current opener has is one
it allows:

```go
// rms/sharing.go
func (a opener) compatible(b opener) bool {
	return a.access&^b.share == 0 && b.access&^a.share == 0
}
```

Each volume's entry in the mount table keeps every open file's list of
openers by FID (`claimOpen`).

**The file system's rule** (ods2's `volume.Access`) is coarser, as the ACP's
is: an accessor writes or doesn't, and may deny others reading or writing.
Every RMS open is also such an access, derived from its RMS access and
sharing (`accessMode`), and so is a program's own `IO$_ACCESS` through the
disk driver (section 8.5); this is the layer that arbitrates between the
two, `SS$_ACCONFLICT` for the `$QIO`.

While a file is accessed, every accessor shares one `volume.File`: one
header, one map, one end of file, as VMS's accessors share one *file
control block*. One process's appends and extensions are what the others
read, and a file deleted while open loses its directory entry at once but
keeps its blocks until its last accessor deaccesses it.

**Record locks** (`rms/recordlock.go`). In a file others may write (an SHR
with PUT, UPD, or DEL, and not FAB$V_UPI, which turns RMS's locking off),
RMS locks each record a stream reads, so another stream can't take it from
under it. The locks are real locks in the system's lock database (section
7.9's `lck`), as VMS's RMS takes them in VMS's lock manager: each stream's
record locks are sublocks of a null-mode lock on the file, named by its
volume and FID, the record's named by its RFA, taken in executive mode so
image rundown leaves them to the file's close. RAB$L_ROP says how:

| Option | Effect |
| --- | --- |
| (none) | exclusive: no other stream may lock the record |
| RAB$V_RLK | a write lock: others may still read it, without a lock |
| RAB$V_REA | a read lock: others may read-lock it too |
| RAB$V_NLK | no lock, only a query: `RMS$_RLK` if someone holds it exclusively |
| RAB$V_RRL | a locked record is read anyway, without a lock |
| RAB$V_WAT | wait for a locked record (`RMS$_OK_WAT`); with RAB$V_TMO, for at most RAB$B_TMO seconds (`RMS$_TMO`) |
| RAB$V_ULK | locks stay until `$FREE`, `$RELEASE`, or the close |

A refused lock is `RMS$_RLK`, and the record isn't consumed: the next `$GET`
tries it again. A waiting `$GET` waits as any service waits (section 7.6):
it returns `ErrWait`, its process waits in the scheduler, and the lock's
grant, delivered to the stream's notifier, makes it computable; the `$GET`
then runs again and finds the lock its own.

### 9.10 Blocks rather than records

A program that wants a file's blocks has three ways to them.

- **Block I/O** (`rms/blockio.go`): with FAB$V_BIO (or FAB$V_BRO and
  RAB$V_BIO), `$READ` and `$WRITE` move RAB$W_USZ or RAB$W_RSZ bytes of the
  file's virtual blocks from RAB$L_BKT, 0 meaning the block after the last.
  A read moves whole blocks, as far as the one holding the end of file, but
  its RAB$W_RSZ counts only the bytes before the end of file, so a file of
  20 bytes reads as 20. Reading needs FAB$V_GET too: BIO alone is
  `RMS$_FAC`. A record operation on such a stream is `RMS$_IOP`.
- **User file open** (`rms/ufo.go`): with FAB$V_UFO, `$OPEN` or `$CREATE`
  finds the file, checks access and sharing, and fills in the NAM and XABs,
  then steps aside: the file is left accessed on a new I/O channel, its
  number in FAB$L_STV, and the program reads and writes it with `$QIO`, or
  maps it with `$CRMPSC`. In govax the open's access moves from the file
  table to an `rms.ACPFile` (`rms/acp.go`), the same kind a disk
  `IO$_ACCESS` makes, which corevms puts on the channel.
- **The disk's `$QIO`** functions (section 8.5), on `rms/acp*.go`'s ACP
  routines: access by FID or by directory and name, read and write virtual
  blocks, create, delete, extend, and attributes, each over ods2, its errors
  turned into `SS$_` statuses.

### 9.11 Terminals, mailboxes, and process-permanent files

RMS reaches three things that aren't files:

- **The terminal** (`rms/terminal.go`, `rms/termrecord.go`), named TT:,
  TTA0:, or through a logical name: a `$GET` is one terminal read, its
  modifiers the RAB's options. RAB$V_PMT writes the prompt, RAB$L_PBF's
  RAB$B_PSZ bytes (at the left margin with no carriage return of its
  own); RAB$V_CVT upcases, RAB$V_RNE doesn't echo, RAB$V_RNF passes
  Ctrl/U, Ctrl/R, and DELETE through (each then ends the record, a
  terminator of the default set), RAB$V_PTA purges
  the type-ahead, and RAB$V_TMO limits the time between keys to
  RAB$B_TMO seconds, `RMS$_TMO` with what was typed when it runs out. On
  success RAB$L_STV is the read's IOSB's second longword (the
  terminator, its size in the high word), and RAB$W_RSZ is the data's
  length: a single-character terminator isn't stored, an escape sequence
  is, after the data. RMS reads into its own buffer, the larger of the
  user's and the terminal's width: a record longer than RAB$W_USZ is
  `RMS$_RTB`, RAB$L_STV the whole length, and the rest is lost; one that
  fills RMS's buffer is `RMS$_TNS`. A Ctrl/Z with nothing before it is
  `RMS$_EOF`; after text it ends the record, and the next `$GET` is
  `RMS$_EOF` at once. With RAB$V_ETO the RAB's options are set aside and
  the item list of the XABTRM in RAB$L_XAB's chain describes the read,
  as an item-list `$QIO`'s does (`rms/eto.go`; the driver turns it into
  the same read, `corevms`'s `TerminalItems`), RAB$L_STV the read's
  IOSB's second longword; with no XABTRM the `$GET` is `RMS$_XNF`, and
  a list the driver refuses is `RMS$_SYS`. It reads through the
  shared terminal's queue (section 7.12), so a process waits its turn. A `$PUT` writes a line, by
  the file's carriage control.
- **Mailboxes and NL:** (`rms/recdevice.go`), streams on the same Go state
  the mailbox and null drivers use (section 8.5): a `$PUT` is a message,
  done when it's read; a `$GET` takes one, `RMS$_EOF` at an end-of-file
  message, and NL: is always at its end.
- **Process-permanent files**, the files a process keeps from one image to
  the next (section 8.7). An image's `$OPEN` of SYS$OUTPUT opens nothing:
  its IFI is *indirect*, with the PPF bit set, and every `$GET` and `$PUT`
  through it works on the permanent entry's one stream
  (`rms/ppfaccess.go`, the guide's 6.6). `$DISPLAY` of one shows the file
  behind it; `$REWIND` is `RMS$_IOP`, `$ERASE` `RMS$_IFI`, and a `$GET` or
  `$FIND` of SYS$OUTPUT `RMS$_FAC`, as VMS 7.1's answers were. A file
  DCL's OPEN holds is reached the same way, through its logical name: a
  `$GET` goes on from where DCL's READ left off, a VFC record's fixed
  control going to RAB$L_RHB as for any VFC file, and an indexed file's
  `$OPEN` is `RMS$_ORG`, as VMS 7.1's TYPE of one showed.

### 9.12 Host files

A program's RMS reaches only volumes, the terminal, mailboxes, and NL:. A
name whose device has no volume mounted is `RMS$_DNR`, whatever files the
host has; a VMS program can't reach the host's file system by RMS.

govax's own commands can. DCL's utilities, MACRO, LINK, LIBRARY, and the
rest take file names a user types, which may mean the host
(`rms/location.go`'s `Session.Locate`, by the name's syntax):

1. a name given with `/HOST`, or with a `/` or `\` in it (which, typed,
   needs quotes), or a one-letter drive prefix (`C:`), is a host path;
2. a name in VMS's syntax, with a bracketed directory or a device or logical
   name of two or more characters before a colon, is a volume file (a
   logical name that leads to no mounted volume is an error, not a host
   file);
3. a name with no punctuation that is a logical name stands for its
   translation, as RMS takes it (`locateLogical`), placed by these rules,
   so that a default type the command adds as text, @'s `.COM`, goes on
   the translation and not on the logical name;
4. a bare name, `HELLO.MAR`, is a volume file when a SET DEFAULT onto a
   volume is in effect, and a host file otherwise.

`rms/recordfile.go` reads and writes records on either side
(`ReadRecordFile`, `CreateRecordFile`): a host file of text is lines; one of
an object module's records is ODS-2's own VAR layout, so its bytes are what
a copy of the volume file's blocks would be; an image is its blocks. COPY
gives a host file the record format the user names (`/RECORD_FORMAT` and its
companions; a host file can't say what records it holds).

Three things a program runs do reach the host: the `HFS$` routines of
HFSRTL, govax's host file library (`internal/hfsrtl`); the C library's
`open` and its kin through the console's `EXE$OPEN` shim; and RUN of an
image, which may be a host file. Every open of a host file's content, a
program's or a command's (RMS's whole-file reads and writes, COPY's host
output, BACKUP's save sets, DCL's OPEN, LIBRARY's hold on a library it
changes), goes through `internal/hfs`, the host file layer, and is one of
the file's openers in one table, the mount table's: they are arbitrated by
RMS's sharing rule, by host file identity (`hfs/sharing.go`), so a command
reading a host file a program writes gets `RMS$_FLK`, as for a volume
file. A command outside RMS reaches a host file only through RMS
(`Session.HostStat`, `ReadHostFile`, `HostContext`) or `hfs`. A file
written whole (`hfs`'s ModeWrite) is written to a temporary file beside
it and renamed over it at close, and its claim is on the new file, so the
old file's readers aren't in its way, as an old version's readers aren't
in a new version's creator's on a volume. The exceptions are what govax
reaches for itself (its configuration's files), SPAWN/HOST's input and
output, which the host program uses directly, and a running image's
file, which the image activator keeps open as a page source for as long
as a section maps it.

`hfs` also turns a host error into the RMS condition that means the same
thing (`hfs/status.go`): a missing file `RMS$_FNF`, or `RMS$_DNF` when
its directory is missing; permission `RMS$_PRV`; a full disk `RMS$_FUL`;
and so on, and `RMS$_DEV` when nothing matches. Only what RMS has no
condition for is the HFS facility's own (`HFS-E-ISDIR`, "file is a
directory"), so a program, TYPE.EXE, and the Go commands all show
`-RMS-E-FNF` for a missing host file, as for a volume file.

A message names a host file by its path in double quotes, as it may be
typed on a command line (`rms.QuoteHost`), so that it can't be taken for
a VMS file name. Under the message, the condition goes on a line of its
own, as VMS shows a second condition:

```text
%COPY-E-OPENIN, error opening "./notes.txt" as input
-RMS-E-FNF, file not found
```

A Go command builds those lines from the error it was given
(`rms.Session.Condition`, `rms.CauseLines`), and never shows the Go
error's own text. A failure that isn't about a file follows the same
form. govax's own message comes first, and the reason follows on a line
of its own, `-GOVAX-I-REASON, ...` (`vmserrors.Reason`). The
configuration key `vax.messages.cause` adds the Go error on a last line,
`-GOVAX-I-CAUSE, ...`, for debugging.

**Who may.** VMS has no host, so no VMS rule says who may reach it; with
the configuration key `vax.sysprv.host` true, govax's own rule is that
only a process holding SYSPRV may. It is one privilege rule (7.14), and
RMS reaches it as it reaches the process's credentials: `Environment.UseSession`
sets the session's `HostAccess`, a function over `Environment.HostAllowed`.
`Locate` is `Side`, the four rules above, then that question for a host
result; a refusal is a `*DeniedError` with `Host` set, so every command
that shows a volume file's protection refusal (`rms.IsDenied`; OPENIN or
OPENOUT, then `-RMS-E-PRV`) shows this one with no code of its own.
Callers fall into three kinds. One that opens what it places calls
`Locate`, one that makes a file `LocateOutput` (the same, with the
refusal marked as an output's), and one that only asks which side a name
is on, or refuses a host file whoever asks (DUMP, INSTALL, SET SECURITY),
calls `Side`, so a question is never refused. A path that reaches the
host without a name RMS places asks `Session.MayUseHost` or the gate
itself: `EXE$OPEN` and the `HFS$` routines (an `hfs.Context`'s
`MayUse`, `Environment.HostContext`), DCL's SPAWN/HOST, MOUNT, and
INITIALIZE/CONTAINER (`Environment.HostCommandAllowed`). ASM, which
falls back to the console's search path for a bare name, reads only the places
the configuration names when the process may not use the host
(`respath.Resolver.ReadConfigured`). `TestNoUncheckedHostAccess`
(`corevms/hostunchecked_test.go`) holds every function under `internal`
that opens, creates, or runs something on the host to a list, each with
its reason: it asks, or is handed a placed location, or it is a file govax
reaches for itself (the system volume, the authorization file, the page
file, the configured library directories, EDIT's editor and scratch copy).
RMS's own host context (`Session.hostContext`, and `HostContext` and
`HostStat` over it) carries the same question as its `MayUse`. A name
`Locate` placed has already passed it, but a command that only looks
at a host file without placing it (DIRECTORY's and DELETE's messages for
a host name, F$SEARCH's host search, F$FILE_ATTRIBUTES) is then refused
too. Otherwise, whether a refused process got "not found" or "not
supported" would tell it whether the file is there.
With the key off, nothing is asked and nothing is traced.

**A multiuser system's lock.** A multiuser system turns the key on
whatever the configuration says, and adds a second rule ahead of it
for the users who log in from outside. Each job carries an origin
mark, `Job.remote` (`Environment.RemoteOrigin`). An interactive login
at an SSH or web unit sets it (`startSession`, class `JobRemote`), and
the console's logins don't. A subprocess shares its job's mark, and a
detached process's new job copies its creator's (`newDetachedProcess`).
A batch job's process takes the mark of its queue entry, which
`SubmitJob` records as `jobqueue.Job.Local`; an entry with no record is
remote. With the configuration key `vax.multiuser.host` false, its
default, the machine sets `System.HostLocked`. `HostAllowed` and
`HostCommandAllowed` then ask `hostLocked` first, and a remote job's
process gets SS$_NOPRIV before any privilege is looked at. That is the
same status a missing SYSPRV gives, so the user learns nothing more.
`SET DEBUG PRIVILEGES` traces "HOST_FILE (needs vax.multiuser.host
true)". Every path above reaches one of the two functions, so the lock
needs no code of its own anywhere else.

### 9.13 Who may do what to a file

Every file and directory on a volume has a **security profile** in its
header: an owner UIC, a 16-bit protection code (four categories, SYSTEM,
OWNER, GROUP, and WORLD, each four bits, a set bit *denying* read, write,
execute, or delete), and an access control list of ACEs in the header's
ACL area. Three packages share the work of deciding whether a process may
do something to one.

**The rule** is `internal/security`, plain Go knowing nothing of files:
`Check(creds, profile, want)` takes a process's `Credentials` (its UIC,
its rights identifiers, its privileges, MAXSYSGROUP) and an object's
`Profile`, and returns a `Decision`: what the process has and what gave it.
It is the *Guide to System Security*'s sequence as VMS 7.1 was found to
apply it: the first identifier ACE the process holds every identifier of
decides (but for the SYSTEM and OWNER fields, which still count); with no
ACE, every category the process is in adds its field; SYSTEM and OWNER
get control, but never of an object owned by `[0,0]`; then BYPASS,
SYSPRV, GRPPRV, and READALL. Mailboxes, global sections, and common event
flag clusters use the same function (section 7.9). `CanChangeOwner` is
the rule for giving an object a new owner. `acetext.go` turns ACEs into
VMS's text and back, and `acledit.go` is the list editing the ACL services
share (a position, matching, adding, deleting).

**Which access each operation needs** is RMS's, `rms/access.go`: an open
for reading needs R on the file, one for writing R and W, an erase D; to
reach `[A.B]X.DAT` each directory on the way needs R or E (a lookup), a
wildcard search R (a listing), and a create, erase, or rename R and W on
the directory changed. The services (`$OPEN`, `$CREATE`, `$ERASE`,
`$RENAME`, `$SEARCH`, `$PARSE`, `$DISPLAY`) and the ACP's functions
(`IO$_ACCESS`, `IO$_CREATE`, `IO$_DELETE`, `IO$_MODIFY`) check there, and
the image activator asks for R or E. The DCL utilities find files with
ods2's own search and open them by file ID, so they go through
`rms/utilaccess.go` instead (`globChecked`, `openChecked`; a refusal is a
`DeniedError` each utility words its own way), and
`TestNoUncheckedAccess` keeps any new code from reaching ods2 around the
layer. A process with BYPASS is never refused, so its checks are skipped
unless `SET DEBUG PROTECTION` is tracing them.

**A new file's profile** is `newFileProfile`'s: the previous version's
protection, else the directory's default protection ACE's, else the
process's default (`Process.DefaultProtection`, from
`vax.sysgen.rms_fileprot` and `$SETDFPROT`); a XABPRO's owner and
protection over those; the directory's `OPTIONS=DEFAULT` ACEs copied in.

**The security services** reach the same profiles from a program. A file
as they see it is an `rms.SecurityObject` (`rms/secobject.go`, found by
name or by the channel it's accessed on), which knows whether its process
may read or change its profile. `$CHKPRO` (`corevms/chkpro.go`) checks a
profile the caller describes entirely by items; `$GET_SECURITY` and
`$SET_SECURITY` (`corevms/getsecurity.go`, with devices, volumes, logical
name tables, and security classes as objects in `secobjects.go`) read and
change a profile through items, a context carrying an ACL position from
call to call. `$PARSE_ACL`, `$FORMAT_ACL`, `$CHANGE_ACL`, and
`$CHECK_ACCESS` are SECURESHR.EXE's on VMS, so here they are a shareable
image's routines, `internal/securertl`, at the transfer vector offsets a
program linked on VMS holds.

**The volume's profile** comes first. Before any of a file's checks,
`may` asks the volume (`rms/volaccess.go`, `volumeAllows`): the file's R
or E needs the volume's R, its W the volume's W, and its D the volume's
D, and a new file or directory needs the volume's C as well (VMS's
fourth volume access, CREATE, in place of a file's execute). The check
is `security.Check` again, over the volume's owner and protection as the
mount sees them (a mount's own `/OWNER_UIC` or `/PROTECTION` replaces
the home block's) and the ACL from SECURITY.SYS, which the mount table
keeps by volume from the mount on. Volumes that govax's INITIALIZE makes
grant everything, protection 0, and then the check costs one
comparison. A BYPASS process skips it like the file's, so govax's own
work, which runs with BYPASS, is never stopped by a volume's
protection. Changing the profile is control of the volume (its owner,
the SYSTEM category, an ACE's CONTROL, or VOLPRO, which needs SYSNAM
too for a volume mounted for the whole system); SET VOLUME asks only
the protection code's control, as VMS 7.1 was found to.

### 9.14 Disk quotas

A volume can limit how many blocks each owner's files take. VMS keeps the
limits, and what each owner has, in one file, `[000000]QUOTA.SYS;1`,
a record of 32 bytes per owner, sixteen to a block:

| Offset | Field | What |
| --- | --- | --- |
| 0 | `DQF$L_FLAGS` | `DQF$V_ACTIVE` (bit 0) marks a record in use; a cleared one is a free slot |
| 4 | `DQF$L_UIC` | the owner: a UIC, or a general identifier's value |
| 8 | `DQF$L_USAGE` | the blocks the owner's files take now |
| 12 | `DQF$L_PERMQUOTA` | the permanent quota: how many it may take |
| 16 | `DQF$L_OVERDRAFT` | how far past the quota an open file may go |
| 20 | | reserved, 12 bytes of zeros |

The record for [0,0] holds the limits a new record takes by default. What
an owner is charged is every block its files' headers map, and one block
for each header; an extension header is charged to its primary header's
owner. ods2 keeps the file (`volume.QuotaFile`: find, add, modify, and
remove by a selector and a context, and `Rebuild`, which counts every
owner again from the headers, `CountOwnerUsage`).

**On and off.** A volume's quotas are on while its mount holds QUOTA.SYS
open (`rms/quota.go`). MOUNT opens it whenever a volume mounted for
writing has one, as VMS 7.1 did with or without `/QUOTA`; MOUNT/NOQUOTA
and DISKQUOTA DISABLE close it until ENABLE or the next mount; DISMOUNT
closes it. govax caches nothing: each change is written to its record's
block before the operation returns, so there is nothing for a crash to
lose and nothing for MOUNT to rebuild (VMS keeps a quota cache, and can
need a REBUILD after a crash).

**The keeper.** A file can take blocks in many places: a create, an
extend, a `$PUT` that grows a file, a directory growing as entries are
made, a copy, a restore, a file given another owner. Every one of them
ends in one of ods2's write paths, so that is where quotas are kept. An
ods2 `Device` has a `Quotas` field, a `QuotaKeeper`; while it is set,
every path that gives a file blocks or a header asks the keeper first
(`Charge`, with a `QuotaCharge`: its kind, the owner, the blocks, and who
asks), and every path that takes them back tells it (`Credit`). The
keeper grants all of a charge, some of it (an extend cut short), or none
(an error wrapping `volume.ErrDiskQuota`, which reaches the program as
`SS$_EXDISKQUOTA`); what isn't granted isn't allocated. ods2 knows
nothing of processes: who may pass a limit is the keeper's to decide.

rms's keeper, `quotaKeeper`, holds VMS 7.1's rules, as the probe found
them:

- A create must fit within the permanent quota.
- An extend of an open file past the quota is refused the first time,
  and the refusal marks the open: its later extends may use the
  overdraft, the last one cut to what is left. Each open starts unmarked.
- A file given to another owner is charged to it only if it fits;
  without room it is refused, unless the process holds EXQUOTA, when the
  owner changes and nothing is charged.
- EXQUOTA lifts every limit, and is still charged. A system UIC isn't
  exempt.
- An owner with no record can't be charged, so what it would take is
  refused, unless the process holds EXQUOTA.
- What can't be refused is charged and granted: an extension header for
  a file that is growing, a directory's growth, the quota file's own.

Who asks is a tag each operation gives ods2, a `QuotaRequester`: the
process's credentials and, for an open file, its overdraft mark. An
operation with no tag is govax's own work (the system volume's
building, say), charged but never refused.

**Three ways in, one set of rules.** rms's quota API
(`rms/quotaentry.go`) is the only way to the records, and each call
checks who may: one's own record needs no access to QUOTA.SYS and
another's needs read access; ADD, MODIFY, and REMOVE need write
access; CREATE, ENABLE, and DISABLE need SYSPRV, a system UIC, or the
volume's ownership. Three front ends call it:

- **SYSMAN** (`internal/sysman`), VMS's system management utility, in Go
  as AUTHORIZE is: `RUN SYS$SYSTEM:SYSMAN` and `MCR SYSMAN` run the Go
  utility in place of an image (`dclshell/authorize.go`'s
  `builtinUtilities`). It needs OPER, keeps a profile (default device and
  directory, privileges), and of VMS's commands has the frame (SHOW and
  SET ENVIRONMENT, PROFILE, DO, SPAWN, ATTACH, HELP) and DISKQUOTA.
  Its environment is always the local node.
- **DISKQUOTA**, VMS's older utility (`RUN SYS$SYSTEM:DISKQUOTA`, the
  `DISKQ>` prompt), the same engine with its own words.
- **`IO$_ACPCONTROL`**, for a VAX program (`corevms/diskquota.go`). The
  FIB's `FIB$W_CNTRLFUNC` names the function: `FIB$C_ENA_QUOTA`,
  `DSA_QUOTA`, `ADD_QUOTA`, `EXA_QUOTA`, `MOD_QUOTA`, `REM_QUOTA`. P2 is a
  transfer block laid out as a record, the entry to add or the owner to
  find; P3 and P4 receive the entry found (its length, and the record).
  `FIB$L_CNTRLVAL`'s `FIB$V_ALL_MEM` and `ALL_GRP` make the owner a
  wildcard, walked one entry a call with `FIB$L_WCC` holding the
  context: the record number of the entry just found, counting from 1,
  so the next call starts after it. The walk ends with
  `SS$_NODISKQUOTA`, the file's record count left in `FIB$L_WCC`, as on
  VMS. `MOD_QUOTA` changes what `FIB$V_MOD_PERM`, `MOD_OVER`, and
  `MOD_USE` say; a usage only on a volume the channel has locked against
  allocation (`FIB$C_LOCK_VOL`, until `FIB$C_UNLK_VOL` or `$DASSGN`),
  `SS$_ACCONFLICT` otherwise. `REM_QUOTA` of an entry still charged
  works, returning `SS$_OVRDSKQUOTA`, a success status that warns the
  blocks are now no one's to count; `ENA_QUOTA` names the quota file
  by its file ID in `FIB$W_FID`. The lock is a state of the
  mount (`rms/volumelock.go`) that the keeper enforces: a process's
  creates and extends are refused with `SS$_WRITLCK` while it is held.

SHOW QUOTA reads one record through the same API.

**Checking the usage.** A usage drifts if files change while quotas are
off. DISKQUOTA REBUILD counts every owner again; ANALYZE/DISK_STRUCTURE
checks it (9.15).

### 9.15 Checking and repairing a volume

ANALYZE/DISK_STRUCTURE (`internal/anldisk`) checks a volume the way VMS's
utility does: not through the file system, which trusts the structure,
but by reading the raw blocks and holding each structure to the others.
The engine knows nothing of RMS or DCL. It reads through a `Disk`, a block
reader its caller gives it: rms's mount table hands it a mounted volume's
container (after flushing ods2's caches, and with the process's access
checked), and the host command `govax analyze --disk-structure` a
container no one has mounted. It decodes with ods2's `ondisk` layouts.

It works in VMS's stages, and the order matters, because each stage
builds the picture the next judges by:

1. **The volume.** The home block (and its alternate), INDEXF.SYS's two
   headers, the index file's map and bitmap, BITMAP.SYS's storage control
   block. Without a home block or an index file header there is nothing
   to read, and the run ends.
2. **Quotas.** QUOTA.SYS's records are read, from the raw blocks. A
   volume without one is OPENQUOTA, and has nothing to check in stage 7.
3. **Headers.** Every header slot the index file holds is judged by its
   content (checksum, area offsets, file number) and by its bit. A valid
   header's map *claims* its clusters, a count per cluster. Its dates,
   characteristics, end of file, and extension chain are checked; an
   extension header no chain reaches is LOSTEXTHDR.
4. **The storage bitmap**, against the claims: a cluster marked
   allocated that no header claims is ALLOCCLR (a leak), a claimed one
   marked free ALLOCSET (the dangerous kind: it could be handed out
   again), one claimed twice MULTALLOC.
5. **Directories**, from the MFD down, depth first, a subdirectory walked
   as its entry is met. Each entry's FID must name a valid header with
   that sequence number (BADDIRENT), each record must parse (BADDIR),
   and each file's back link must name a directory that lists it
   (BACKLINK). A file found records the spec it was found by.
6. **Lost files**: a valid primary header no entry named is LOSTHEADER.
7. **Quota usage.** Each owner's files are counted as the keeper
   charges them (9.14), and each record held to its count: a usage that
   differs, or an owner of files with no record, is INCQUOTA. Its repair
   sets the usage, adding a record with [0,0]'s limits, and is the last
   `Apply` makes, after every file a repair deletes is gone.

Each finding is a `Finding`: VMS's ANALDISK identifier, its FAO
arguments, its second-line reasons, and the `Repair` that would mend
it. The messages are `vmsdef/anldisk.go`'s, held to VMS 7.1's output by
oracle tests that make the probe's damaged volumes again
(`anldisk/damage`, whose functions each make one kind of damage by
editing raw blocks).

**Repairing** is the same run with `Options.Repair`. As each finding is
made, the engine decides its repair (asking, under /CONFIRM) and changes
its own picture to match: a header it deletes stops claiming its
clusters, so stage 4 sees those clusters free and stage 5 sees an entry
naming nothing, as VMS's single pass does. The repairs collect in
`Report.Repairs`, each with the bytes it will write where it writes a
header. `Report.Apply` then carries them out through a `Writer`: rms's
`diskRepairer`, which goes through ods2's write paths (`UpdateHeader`,
the bitmaps, `Directory.Insert` and `Remove`, `DeleteHeader`,
`CreateDirectory`), so ods2's caches stay true. Stage 1's repairs are
raw block writes, made before ods2 mounts the volume, since a volume
with a bad home block can't be mounted. Lost files are entered in
[SYSLOST] last.

### 9.16 What's VMS's and what isn't

- **RMS is Go, not VAX code in executive mode.** There are no RMS
  structures in P1 space (no IFABs or IRABs, no I/O segment), no RMS
  buffers or global buffers, and no multiblock or multibuffer counts; RMS's
  share of the I/O counts (JPI$_BUFIO, JPI$_DIRIO) is a model fitted to one
  VMS run (`rms/iocount.go`).
- **Operations complete during the call**, with or without ASY, but for a
  `$PUT` to a mailbox. A pending `$PUT`'s status, and its completion
  routine, come at the `$WAIT`, not when the message is read. FAB$V_SYNCSTS
  and RAB$V_SYNCSTS (`RMS$_SYNCH`), from a later OpenVMS, aren't there.
- **Which status a second operation on a RAB with one pending gets** is
  unconfirmed: govax's is `RMS$_BUSY`, where VMS may give `RMS$_RSA`,
  "record stream currently active".
- **One stream per open file**: a second RAB on a FAB continues the first's
  stream, where VMS can keep several (FAB$V_MSE).
- **File protection is checked, but no volume's**: a file's and a
  directory's owner, code, and ACL are enforced (9.13); a volume's
  protection is kept and shown and decides nothing. Alarm and audit ACEs
  are kept and shown and do nothing, there being no auditing.
- **No network files** (a node name is `RMS$_SYN`), no journaling, no
  magnetic tape.
- **Indexed files are Prolog 3 only**, and the file system is a single
  volume: ods2 can mount a volume set, govax doesn't.
- **Frees are written at the end of an operation**, allocations at
  once (9.1). VMS keeps a free count in memory, which can drift from its
  bitmap; govax's free count is always the bitmap's, so ANALYZE's
  FREESPADRIFT comes only from the bitmap's own errors.
- **A program's RMS never reaches host files**; govax's commands do, and
  a program does through HFSRTL or `EXE$OPEN` (9.12). HFSRTL is govax's
  own: a program that calls it runs only on govax.
- **Volumes among users** follow VMS 7.1 (9.2), but a `DISK$label`
  name's value is the device's physical name, `_DUA2:`, where VMS's
  includes the node's (`SIMVAX$DUA2:`), and there is no SET VOLUME. An
  ordinary user's RAM disks, allocated to the job and released when it
  ends (or, if another job still has one mounted, with its last mount:
  `MountTable.ReleaseEndedMemory`), within a quota of blocks, are
  govax's own.
- **Disk quotas follow VMS 7.1** (9.14), without its quota cache (each
  change is written at once, so MOUNT has nothing to rebuild and
  `/CACHE=QUOTA` isn't there), on one node (SYSMAN's environment is
  always this one), and on one volume, never a set. The allocation lock
  refuses where VMS's might make a process wait.

## 10. From VAX code to Go and back

A program running on govax is VAX code, and almost everything it asks of
VMS is answered by Go: the system services, RMS, and most of the run-time
library routines. This section is about the crossing. A program never
knows it happens: it calls `SYS$ASSIGN` or `LIB$GET_EF` at the address a
VMS program would, with the argument list a VMS program would build, and
gets back the status and results VMS would give. In between, the engine
stops running instructions, a Go function reads the argument list out of
VAX memory, does the work, and writes its answers back.

The crossing goes the other way too. A Go service sometimes has to run
VAX code before it can finish: `$EXIT` calls the program's exit handlers,
the condition dispatcher calls its condition handlers, `LIB$FILE_SCAN`
calls its success routine for each file. And Go can end the program
altogether. This section takes each in turn: the instruction that
crosses (10.1), the system service vector (10.2), a service in Go (10.3),
waiting and calling back (10.4), the run-time libraries (10.5) and their
callbacks (10.6), conditions (10.7), and the image's end (10.8).

### 10.1 XFC

The VAX architecture reserved opcode `FC`, XFC, "Extended Function
Call", for a customer's own microcode: on a VAX without any, it takes the
*opcode-reserved-to-customers* fault through SCB vector `^X14`. govax
gives it a meaning. Its second byte, an implicit operand (section 4.1), is
a *selector*, and the engine's XFC handler (`cpu/xfc.go`) does what the
selector says:

| Selector | Name | What it does |
| --- | --- | --- |
| `01`–`04` | `XFC$CONSOLE_WRITE`, `_READ`, `_CMD`, `_PUT` | the console's I/O (section 8.6) |
| `05` | `XFC$JSBSHIM` | a run-time library routine reached by JSB, from the console's stubs (10.5) |
| `06` | `XFC$RTLSHIM` | a run-time library image's routine, by the key in R0 (10.5) |
| `07` | `XFC$RTLJSB` | the same for a routine reached by JSB, the key on the stack (10.5) |
| `78` | `XFC$QUIT_EMULATION` | end govax (kernel mode only) |
| `7A` | `XFC$P1VECTOR` | a system service (10.2) |
| `7B`, `7C` | `XFC$HALT_SILENT`, `XFC$HALT` | halt the CPU, quietly or with a message (kernel mode only in a multiuser system, section 8.6) |
| `7D` | `XFC$SHIM` | a run-time library routine reached by CALLS or CALLG, from the console's stubs (10.5) |
| `7E`, `7F` | `XFC$VMW`, `XFC$VMR` | translate the address in R0 for writing or reading, into R0, PSL<V> set if it can't be (kernel mode only in a multiuser system) |

Any other selector is the customer-reserved fault, as the architecture
suggests for "an unrecognized second byte of the instruction"; the
program's handlers see it as `SS$_OPCCUS` (10.7).

The engine itself knows nothing of VMS. Everything but the halts and the
translation goes through the `cpu.SystemServices` interface
(`cpu/services.go`), which `machine.Machine` implements: it answers the
console's selectors itself, and passes the services and the run-time
library routines, through its embedded `corevms.EngineHooks`, to whichever
process the CPU is running (section 3.4). So an XFC is a Go call, and
when it returns, the XFC instruction has one of five outcomes:

- **Done.** R0 is set to the status the Go side returned, and execution
  goes on at the next instruction. This is nearly every call.
- **Wait.** The Go side can't finish yet (`cpu.ErrServiceWait`). The
  handler puts PC back to the XFC, so the next `Step` runs it again;
  between tries, time moves, interrupts and ASTs are delivered, and with
  the scheduler the process waits in it (section 7.6).
- **Call.** The Go side needs a VAX procedure run first (a
  `cpu.ServiceCall`). The engine builds the procedure's call frame, with
  the XFC as its return address, and jumps to it; when the procedure's
  RET lands on the XFC, the Go side is called again (10.4).
- **Exit.** The image has ended (`cpu.ErrImageExit`): R0 is its status,
  and the engine unwinds to the frame that started it (10.8).
- **Fault.** The Go side met memory it couldn't reach: a `vm` translation
  fault, which `raise` turns into the access violation the XFC
  instruction itself takes, PC back at the XFC, as any instruction's
  would be (section 4.5). Any other Go error stops the run, and the
  console shows it: a defect in govax, not something a program can cause.

No mode changes along the way. A VMS program's service call changes mode
twice, into kernel or executive mode by CHMK or CHME and back by REI; in
govax the CPU stays in the caller's mode while the Go code runs, and the
service's reads and writes of the caller's memory are checked against
that mode's access, as VMS's services check them with PROBE.

### 10.2 The system service vector

VMS puts its services at fixed addresses in P1, eight bytes apart, from
`^X7FFEDE00` up: `SYS$ASSIGN` is `^X7FFEDE50` on every VMS since V4, and
a program linked on one version runs on the next because the address
never changes. `vmsdef.P1VectorTable` (`vmsdef/p1vector.go`) lists 312
entries, VMS's whole vector. The microkernel's `.P1VECTOR` directive
(section 5.6) writes the same procedure at each:

```text
SYS$ASSIGN:     entry mask ^M<>        ; 00 00
7FFEDE52:       XFC      #7A           ; FC 7A
7FFEDE54:       RET                    ; 04
```

(that is the debugger's `EXAMINE/INSTRUCTION` of the vector on govax).
A program's `CALLS #4,G^SYS$ASSIGN` builds its frame and lands on the XFC,
two bytes in. Where VMS's vector has a `CHMK #code`, govax's has the XFC,
and that's the whole of the difference a program could see.

The XFC's handler passes the vector entry's address, PC less 4, and
corevms finds the service's name by it (`lookupP1Vector`). Three entries
are different. `SYS$SRCHANDLER`, where the condition dispatcher sends a
program (10.7), is reached by a jump, not a call: its XFC is at the
entry's own address, with no entry mask before it. And `SYS$GL_ASTRET`
and `SYS$GL_COMMON` are data cells, longwords that share the vector to get
an address, inside their neighbors' procedures: `.P1VECTOR` defines their
symbols and writes nothing for them.

Images linked before VMS V4 call their services through an older vector,
in S0 from `^X80000000`, at the same offsets. govax keeps it too
(`machine/legacyvector.go`): at each offset an empty entry mask and a
`JMP @#` to the P1 entry's XFC, so the call is dispatched by the P1
address as any other (section 5.5's first row).

### 10.3 A service in Go

A service is a Go function of one shape (`corevms/service.go`):

```go
type ServiceFunc func(env *Environment, argv []uint32) (uint32, error)
```

`env` is the calling process (section 3.5), `argv` its argument list
already read out of memory, and the `uint32` the status for R0. Each
service is registered by name in the System's `ServiceTable`, by a
`register...Services` function in the file that implements it (122
services, from `registerCoreServices` to `registerRMSServices`). Here is
`$GETTIM`, whole (`corevms/vmstime.go`):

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

`optArg` gives 0 for an argument the list doesn't have, which is how VMS
reads an omitted optional argument. The time is written with the caller's
access, and an address the caller can't write is `SS$_ACCVIO`, returned:
a VMS service probes what it's given and returns that status, rather than
faulting. Statuses are VMS's own values, from `vmsdef.Symbols`
(`SS$_ACCVIO` is 12).

**The dispatch.** `Environment.SystemService` (`corevms/environment.go`)
does what VMS's change mode dispatcher does before a service runs (*VAX/VMS
Internals and Data Structures*, 9.3.1), then calls it:

1. It finds the entry by its address, and the service by the entry's name.
   An entry with no service behind it signals `SS$_UNSUPPORTED`, followed
   by `GOVAX-E-NOTIMPL` naming the service (`corevms/missingservice.go`):
   an error, not a severe one, so with no handler to take it the program
   goes on, the call returning `SS$_UNSUPPORTED`.
2. It checks that the caller's mode can read the whole argument list: the
   count longword, then as many longwords as its low byte says (the
   calling standard reserves the other three bytes). Like VMS's PROBER, it
   looks only at the pages' protection (`argListReadable`). A list that
   can't be read is `SS$_ACCVIO`, and the service isn't called.
3. It reads the list (`readArgs`), and for the services VMS was seen to
   count, checks there are enough (`serviceMinArgs`, `corevms/argcount.go`):
   `$ASSIGN` with three arguments is `SS$_INSFARG`, as on VMS 7.1, though
   its fourth is optional.
4. It calls the service through `callHandler`, which turns a Go panic into
   an error, so a service that indexes past a short `argv` stops the run
   with a message instead of taking govax down.
5. A service that waits is noted for the scheduler (`enterWait`; section
   7.6), and with `SET DEBUG SERVICES` the call is traced, once, however
   many times a wait makes it run.
6. A service that failed, in a mode that asked for system service failure
   exceptions, signals `SS$_SSFAIL` instead of simply returning (10.7).

One service, `SYS$CLRAST`, isn't called with an argument list at all
(`RegisterNoArgs`): an AST routine's RET reaches it (section 7.7), as
`SYS$SRCHANDLER` is reached by a jump. Neither reads AP.

**A run, traced.** Here is a program that calls `$GETTIM`, `LIB$GET_EF`,
and `$DCLEXH`; signals a warning with LIB$SIGNAL, which its handler
continues; makes an access violation, which the handler continues past;
calls `$GETTIM` with an argument list on page 0, which a program can't
read; and calls `$EXIT`, whose exit handler prints a line. It was run
with `SET DEBUG SERVICES` and `SET DEBUG EXCEPTIONS`:

```text
DEBUG(SERVICES): SYS$GETTIM( 00000200 ), returns 00000001
DEBUG(SERVICES): SYS$DCLEXH( 00000210 ), returns 00000001
DEBUG(EXCEPTION): LIB$SIGNAL, CONDITION=00000028  PC=00000439  SIGNAL=7FDFFFA0
DEBUG(EXCEPTION): condition handler 00000454, frame 7FDFFFD0, depth 0
DEBUG(SERVICES): SYS$SRCHANDLER(  ), calls 00000454
handler called
DEBUG(SERVICES): SYS$SRCHANDLER(  ), returns 00000001
DEBUG(EXCEPTION): SET, CODE=20  PC=00000439  PSL=03C00000  ARGC=2
DEBUG(EXCEPTION): ARGS = 00000004, 00000000
DEBUG(EXCEPTION): DISPATCH, CONDITION=0000000C  PC=00000439  SIGNAL=7FDFFFB8
DEBUG(EXCEPTION): condition handler 00000454, frame 7FDFFFD0, depth 0
DEBUG(SERVICES): SYS$SRCHANDLER(  ), calls 00000454
handler called
DEBUG(SERVICES): SYS$SRCHANDLER(  ), returns 00000001
DEBUG(SERVICES): SYS$GETTIM, argument list at 00000004 can't be read, returns 0000000C
DEBUG(SERVICES): SYS$EXIT( 00000001 ), calls 0000047C
in the exit handler
DEBUG(SERVICES): SYS$EXIT( 00000001 ), exits with status 00000001
```

`LIB$GET_EF` isn't in the trace: it isn't a system service but a shim
(10.5). The rest of this section explains the other lines: the handler
called from `SYS$SRCHANDLER` and its "returns 1", the continue (10.7), and
`$EXIT`'s two calls, one to run the exit handler and one to end (10.8).

### 10.4 Waiting, and calling VAX code

A service that must wait returns `corevms.ErrWait`, which `EngineError`
(`corevms/enginehooks.go`) turns into the engine's `cpu.ErrServiceWait`,
and the XFC runs again until the service no longer waits. Section 7.6 has
the rest: what the scheduler does with the process meanwhile, and how the
wait ends.

A service that needs VAX code run returns a `*corevms.CallRequest`
(`corevms/exit.go`): a procedure's entry mask address and an argument
list's, as for CALLG. `EngineError` makes it a `cpu.ServiceCall`, and the
engine's `callForService` (`cpu/exit.go`) builds the procedure's frame as
CALLG would, the saved PC the XFC's own address. When the procedure
returns, its RET puts PC on the XFC, and the next `Step` calls the service
again. R0 is left as the procedure set it.

That second call has to know it's a second call, and where it left off.
Each service that calls out keeps that in Go, and recognizes its return
by the registers the RET restored:

| Service | What it calls | How it knows the call has returned |
| --- | --- | --- |
| `$EXIT` | each exit handler, newest first | the process is exiting, and SP is where the first `$EXIT` had it |
| `SYS$SRCHANDLER` | each condition handler, `$UNWIND`'s cleanup calls | SP is the dispatch's arrays' (10.7) |
| `$CMKRNL`, `$CMEXEC` | the program's routine, in kernel or executive mode | FP is the service's stub's frame, and SP where the routine's frame was built |
| `$PUTMSG` | the program's action routine, for each message line | the same |
| the shims that call back | a routine the program passed (10.6) | FP, SP, PC, and mode the same as when the callback was made |

`$CMKRNL` and `$CMEXEC` are the one place a service changes mode: they
switch the CPU into the target mode and its stack before asking for the
call, and back when the routine returns (`corevms/cmode.go`), as AST
delivery does.

Two variants. A `Tail` call is the service's last act: the frame's saved
PC is the instruction after the XFC, so the procedure returns to the
service's caller with its own R0 as the result. `LIB$SHOW_TIMER` calls its
action routine this way, and `Environment.ExitFromShim` uses it to call
the `SYS$EXIT` entry from a shim. An `Image` call starts an image: its
frame's saved PC and FP are the console's sentinel, `^XFFFFDEAF`, so the
image's `$EXIT` unwinds to it and no further (10.8). The subprocess CLI
runs each command's image this way (section 7.11).

### 10.5 The run-time libraries

VMS's run-time libraries are shareable images of VAX code: LIBRTL.EXE
(the LIB$ and STR$ routines), MTHRTL.EXE (mathematics), LBRSHR.EXE (the
librarian's routines), DECC$SHR.EXE (the C library), and the rest. A
program linked against one calls its routines through the image's
*transfer vector*, a table of entry points at fixed offsets from the
image's start, so a later version of the library, its routines moved
about, still runs the programs linked against an earlier one.

govax's libraries are shareable images too, in `SYS$SHARE` where VMS's
are: LIBRTL, LIBRTL2, MTHRTL, LBRSHR, SECURESHR and SECURESHRP, HFSRTL
(govax's own host file library), DECC$SHR, CMA$TIS_SHR, and MOUNTSHR and
DISMNTSHR (the `$MOUNT` and `$DISMOU` services). govax's own
MACRO and LINK build them from MACRO-32 sources, which ship in
`SYS$SOURCES` with a build procedure for each (`internal/rtlimage`), and
`STARTUP.COM` installs them as VMS's startup installs VMS's. Each one's
transfer vector is VMS's: the same routines at the same offsets, under
the same GSMATCH. So an image linked on VMS against VMS's libraries runs
against govax's, and one linked on govax names them as VMS's LINK would.
What lies behind each entry is different: most routines are Go.

**The vector and the stub.** A routine's entry in the vector has VMS's
form, the routine's register mask and then a jump past the routine's own
mask, eight bytes in all:

```text
        .MASK   LIB$GET_EF              ; the routine's entry mask
        JMP     L^LIB$GET_EF+2          ; on to its first instruction
```

For a routine in Go, what it jumps to is a *stub*, made by one line of
the library's source, `$RTL_SHIM LIB$GET_EF,03B0`
(`src/rtlshim.mar`, the macros every library is built from):

```text
        .ENTRY  LIB$GET_EF,^M<>
        MOVL    #^X000103B0,R0          ; the key: library 1, offset ^X3B0
        XFC     #XFC$RTLSHIM            ; ^X06: run the routine
        RET                             ; R0 is its status
```

The *key* is the library's number in its high word (1 LIBRTL, 2 LIBRTL2,
3 MTHRTL, 4 LBRSHR, 5 SECURESHR, 6 SECURESHRP, 7 HFSRTL, 8 DECC$SHR, 9
CMA$TIS_SHR, 10 MOUNTSHR, 11 DISMNTSHR) and the routine's vector offset in its low word.
`XFC$RTLSHIM` runs the Go function bound to the key
(`corevms/rtlkey.go`; `machine/rtlkeys.go` binds every routine in
`machine.ShimTable` to its key), with the caller's argument list at AP;
the function's status comes back in R0, and RET returns to the caller.
The dispatch is `SystemService`'s with a key in place of an address, so
a routine can wait, call, or exit as a service can. A key no function
has, such as a routine govax hasn't written, runs one that signals
`SS$_UNSUPPORTED` and `GOVAX-E-NOTIMPL` with the routine's name.

**Three other kinds of stub.** A routine reached by JSB has its arguments
in R0, R1, ..., so its stub pushes the key, and `XFC$RTLJSB` (`07`) pops
it; the Go function (a `corevms.JSBShimFunc`) works on R0 to R7 in place,
and the stub returns by RSB. LIB$SIGNAL and LIB$STOP need their caller's
R0, which a handler sees in the mechanism array, so their stub pushes R0
before it loads the key. And MTHRTL raises its routines' conditions in
its own VAX code, as VMS's does: when MTH$SQRT's function finds a
negative argument, the XFC returns with PSL<V> set and the condition's
arguments pushed, and the stub calls the library's error routine,
`MTH$$SIGNAL`, which calls LIB$SIGNAL. A handler then sees MTHRTL's two
frames above the program's, as on VMS.

**Routines in VAX code.** A few routines are VAX code in the image, as
all of VMS's are: LIB$CALLG (`LIB_CALLG.MAR`), whose whole job is a
transfer of control; the C library's DECC$MAIN, strlen, strcpy, strcat,
calloc, exit, `_exit`, atexit, and the POSIX exits (`DEC_CRTL.MAR`); and
CMA$TIS_SHR's errno cells. To move another routine to VAX code, a user
deletes its line from the library's stubs module (`LIB_SHIMS.MAR`),
writes the routine in a module of its own, and runs the library's build
procedure (`BUILDLIBRTL.COM` gives the steps): the vector entry jumps to
whatever routine has the name.

**How a program finds it.** LINK turned the program's `CALLS
#1,G^LIB$GET_EF` into a call through a longword in the image's fixup
section, holding the routine's offset in LIBRTL's transfer vector. The
image activator maps LIBRTL into P0 after the program, as VMS's does,
and writes LIBRTL's base plus the offset into that longword
(`imageFixup`, `machine/image.go`). The program's code never changes, and
`LIB$FIND_IMAGE_SYMBOL` gives the same address.

**Where a condition is.** A routine in Go that meets a failure of its
own, an argument it can't reach or a string of a class it doesn't know,
raises the condition inside its library, as VMS's routine's own
instruction would (`corevms/signal.go`). The signal array's PC is the
stub's XFC, and for a routine called by CALLS or CALLG the condition's
frame is the stub's, one below the caller's. So the caller's handler sees
depth 1, and the traceback shows a row for the library with its module
and routine blank and its rel PC equal to its abs PC, as VMS shows a
library linked without traceback. A JSB routine has no frame: its
condition is its caller's frame's, with the library's PC. An argument
the routine can't reach is the hardware's `SS$_ACCVIO`, with the
translation fault's own reason mask and address (`librtl.memoryFault`);
if a handler continues, the routine returns `SS$_ACCVIO`. A service, as
10.3 said, returns it instead. (`testdata/rtl175` holds all of this to
VMS 7.1's own reports.)

**The console's stubs.** The console's own programs, the interactive
assembler's and the microkernel's, call the routines through stubs in
system space instead, twelve-byte procedures written at the first RUN
(`EnsureShims`, `machine/shim.go`): each loads the routine's *code*, its
number in `ShimTable`, into R0, and `XFC$SHIM` (`7D`) runs it, or pushes
it for `XFC$JSBSHIM` (`05`). Each stub's address is a console symbol,
`SHIM$<library>_<offset>` (`LIB$GET_EF`'s is `SHIM$LIBRTL_000003B0`). A
program's debugger session doesn't see these names: VMS's debugger
knows a library's names only from the library, once `SET IMAGE` sets it.
The codes say whose a routine is:

| Codes | Routines |
| --- | --- |
| 1 to about 150 | LIBRTL's and LIBRTL2's routines (`librtl.Routines`), the C library's and govax's own (`corevms.CRTLLinks`); 64 is DCL's `EXE$CLI_COMMAND`, the subprocess CLI's stub (section 7.11) |
| 1000, 2000 on | every LIBRTL entry govax lacks, CALL and JSB: a stub that signals NOTIMPL with its name (`librtl/missing.go`) |
| 3000 | the traceback handler, `EXE$TRACEBACK` (10.7) |
| 4000 on | MTHRTL's, 4000 plus the entry's offset over 8 (`internal/mthrtl`) |
| 5000 on | LBRSHR's, 5000 plus the entry's offset (`internal/lbrrtl`) |
| 6000 on | SECURESHR's, 6000 plus the entry's offset (`internal/securertl`) |
| 7000 on | HFSRTL's, 7000 plus the entry's offset (`internal/hfsrtl`) |
| 8000 on, 8500 on | MOUNTSHR's and DISMNTSHR's, the base plus the entry's offset (`internal/mountrtl`) |
| 10000 on | a routine of a library govax stands for that no table has, made on first use when an image's fixup names it, which signals NOTIMPL with the library and offset (`machine/unresolved.go`) |

EXE$ASTRET, the AST exit (section 7.7), takes a stub's slot after the
table's last.

**Libraries govax stands for.** VMS has run-time libraries govax has no
image of, FORRTL, VAXCRTL, BASRTL, and the rest (`runtimeLibraries`,
`machine/shareable.go`). A program linked against one finds no file: the
activator gives each fixup the console's stub, if govax has the routine,
or a NOTIMPL stub; an image linked against a *based* one, which LINK
placed at a fixed address, gets demand-zero pages there holding a
transfer vector of its own (`placeEmulated`, `machine/activate.go`). A
logical name of the library's name, defined to a real VMS image, is used
instead.

**FTNRTL and PLIGRTL.** FTNRTL.EXE, the FORTRAN run-time library, is VAX
code govax carries: MACRO-32 sources assembled and linked by govax's own
MACRO and LINK (`internal/ftnrtl`), found by the image locator last, and
calling LIBRTL's and MTHRTL's routines and the services as any program
does. PLIGRTL.EXE, the PL/I run-time library (`internal/plirtl`), is the
same kind of library.

### 10.6 When a library routine calls the program

Some LIB$ routines call procedures the program passes them:
`LIB$FILE_SCAN` its success routine for each file, `LIB$DELETE_FILE` its
confirm routine before each deletion, `LIB$TPARSE` its action routines,
`LIB$GET_VM` a zone's own get-page routine. Each callback is a
`CallRequest`, as in 10.4. But a routine like `LIB$DELETE_FILE` calls out
from the middle of a loop, from several places, and writing it as a state
machine re-entered after each callback would be hard to follow.

So a shim registered with `ShimTable.RegisterCallback` runs on a goroutine
of its own (`corevms/callback.go`), and a callback is a plain Go call,
`Environment.Callback(routine, args...)`, which returns the procedure's R0.
Behind it, the goroutine and the engine take turns over two channels:
`Callback` hands the dispatch its request and waits; the dispatch returns
the `CallRequest` to the engine; when the procedure's RET runs the stub's
XFC again, the dispatch hands the goroutine the R0 and waits for its next
request or its result. Only one of the two runs at a time, so the machine
stays deterministic and nothing needs a lock. The callback's argument
list goes on the stack below SP, in the stub's frame.

A stub's XFC chooses its routine by R0 (its key, or a console stub's
code), which the callback has just set to its own result, so the dispatch first looks for a routine waiting for a
callback whose stub frame this is: FP, SP, PC, and mode the same as when
the callback was made. Nothing else can execute that XFC with that frame;
a callback that calls the same routine again does so through a new frame.

A callback may never return: a condition handler may unwind past the
stub's frame, or the image may exit. The routine is then *abandoned*: its
pending `Callback` panics with a sentinel its goroutine recovers, so the
routine's own code needs no check, and the goroutine ends. `$UNWIND`
abandons the calls whose frames it removes, image rundown all of them.

### 10.7 Conditions

A condition reaches a program's handlers from three places: a hardware
exception, a routine that signals (LIB$SIGNAL and LIB$STOP, or a shim
signaling its own failure), and govax itself (a missing service or
routine). All three end in one mechanism, which runs in the program's own
mode and stack, as VMS's does (`corevms/condition.go`).

**An exception.** The microkernel sets the SCB vectors of the exceptions a
program can handle to `console$handler`, `FFFFFFFF`: the privileged and
customer-reserved instructions, reserved operand and addressing mode,
access violation, translation not valid, trace, breakpoint, arithmetic,
and CHMS and CHMU. `HandleFault` offers such an exception to the running
process's `DispatchException` (section 4.5), which turns it into a
condition by *VAX/VMS Internals and Data Structures*' Table 4-2:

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

**The dispatch.** `startDispatch` lays three blocks out on the current
stack, just as VMS's exception code leaves them:

```text
  SP →  argList:  2, sig, mech            the handlers' argument list
        mech:     4, frame, depth, R0, R1 the mechanism array
        sig:      n, condition, detail..., PC, PSL
```

records the dispatch on the process's stack of dispatches in progress, and
sets PC to `SYS$SRCHANDLER`. The program "returns" there, and that
entry's XFC runs `serviceSysSrchandler`, the search. It goes through the
mode's primary and secondary exception vectors (`$SETEXV`), then the call
frames from the condition's outward, each frame's handler at `0(FP)`, its
caller at `12(FP)`; each handler found is a `CallRequest` with the
mechanism array's frame and depth filled in. The handler's RET lands on
`SYS$SRCHANDLER`'s XFC again, with SP at the arrays, which is how the
search knows which dispatch it is continuing, and it acts on the
handler's R0. A program may also jump to `SYS$SRCHANDLER` itself with the
arrays and argument list laid out below SP, as VMS's own LIBRTL.EXE does
from its LIB$SIGNAL (the book's 4.2.2.2): with no dispatch of govax's at
that SP, the search takes them up as an exception's (`adoptDispatch`),
allowing for the longword VMS's leaves between the two arrays.

The handler's answers:

- **Low bit set (`SS$_CONTINUE`).** The program goes on: for an exception,
  at the signal array's PC (which a handler may change, as the traced
  program's did to skip its faulting MOVL), its condition codes from the
  array's PSL; for LIB$SIGNAL, by returning from LIB$SIGNAL; R0 and R1 from
  the mechanism array. The trace's "returns 00000001" is this.
- **Low bit clear (`SS$_RESIGNAL`).** The search goes on to the next frame.
- **A `$UNWIND` was called.** Each frame to be removed has its handler
  called once more with `SS$_UNWIND`, then each removed frame's saved PC
  is pointed at a RET, so the frames go one by one as their own RETs would
  take them (`corevms/unwind.go`). The depth counts the frames the search
  went through: for a condition raised inside another's handler, the
  frames from that handler's own up to the one that established it are
  removed but not counted, the search having passed over them (the book's
  4.4.5), so an explicit depth can't stop in that establisher. A language's
  run-time library that leaves a handler by a GOTO has to unwind in two
  steps, as PLIGRTL does: its own frames first, then, from inside the
  earlier handler, that condition's.

A handler that signals or faults starts a dispatch of its own on top of
the first, whose search passes over the frames the first already searched
(the book's 4.3.3). That holds for a run-time library routine
established as the handler itself: govax's routine is Go behind a stub,
and a signal of its own starts its search at the stub's own frame, whose
saved PC marks it as a handler the dispatcher called
(`corevms/signal.go`), not at the frame above, whose handler it is.

Two LIBRTL routines a handler calls end the handler in ways its own
return can't. LIB$SIM_TRAP turns a floating fault into the trap older
VAXes gave: it finishes the instruction with a reserved operand (or zero,
for an underflow) and signals the trap from the frame the fault happened
in, so the search starts over with that frame's handler. LIB$DECODE_FAULT
works out where the faulting instruction's operands are and calls the
program's action routine with them, then continues the program where the
routine says, runs the instruction again, resignals the fault to the next
handler, or signals another condition in its place. Each goes through a
`FaultContext` (`corevms/faultcontext.go`): it takes away the handler's
frames and whatever the handler called, the asking routine's own
included, and then resumes the program in the faulting frame, goes on with
the search as though the handler had resignaled, or starts a new dispatch
from the faulting frame. The registers the program gets are the ones the
routine gives, so no frame's saved registers need putting back.

**Change mode handlers.** VMS uses CHMK and CHME for its services and
leaves CHMS and CHMU to programs: a program, or a command interpreter in
supervisor mode, declares a *change mode handler* for the mode it calls
`$DCLCMH` from (`corevms/changemode.go`), and a CHMS then goes to the
supervisor-mode handler, a CHMU to the user-mode one. The engine asks the
running process for one before it dispatches the condition
(`cpu.ChangeModeDispatcher`), and delivers the trap to it as the hardware
delivers any: in the trap's mode, on its stack, the code on top, then the
PC of the next instruction and the PSL. The handler pops the code and
returns with REI. With no handler, the trap is the condition in the table
above, reported to the mode that executed the CHMx. Image rundown forgets
the user-mode handler; a supervisor-mode one lasts as long as the process.

**System service failure exceptions.** A program that would rather not
test every call's status can ask, with `$SETSFM`, for a failing service to
signal `SS$_SSFAIL` instead. VMS keeps a bit per access mode; `$SETSFM`
sets the caller's, `$CREPRC` with `PRC$M_SSFEXCU` starts a process with the
user-mode one set, and image rundown clears it. VMS raises the exception
in the exit path of the services that change mode, which RMS's reach too
when they fail: an error or severe status (a warning doesn't count) from a
mode whose bit is set (the book's 9.3.5 and 9.3.6.2). govax raises it in
`SystemService` after the service returns (`failureException`), except for
the services VMS runs in the caller's mode (`$FAO`, `$GETMSG`, `$PUTMSG`,
`$UNWIND`, and a few more), which never pass through that path. The signal
array is `SS$_SSFAIL`, the status, and the PC of the vector entry's RET and
the PSL; a handler that continues it has the service return, with R0 from
the mechanism array, the status unless the handler changed it. Unhandled,
`SS$_SSFAIL` is severe, and the catch-all ends the image.

**The end of the search.** When the frames run out (the frame whose saved
FP and PC are the console's sentinel), the *catch-all* acts: it writes the
condition's message where `$PUTMSG` writes it, and for a severe condition
(or any LIB$STOP) ends the image by calling the `SYS$EXIT` entry with the
condition, marked `STS$M_INHIB_MSG` so it isn't shown twice, as the
status; for any other condition the program continues. An image linked
with traceback has one frame more: RUN's driver puts the traceback handler,
`EXE$TRACEBACK` (shim code 3000, `corevms/traceback.go`), in its own frame,
as VMS's image startup does: for every warning, error, and severe
condition the program's handlers pass on, it writes the message with a
symbolic dump of the stack, then continues the program, or for a severe
condition ends the image. A frame that can't be read ends the search at the
last-chance vector instead, and an exception the user stack has no room to
report ends the image with no handler called (the book's 16.2.1.3).

Only if `DispatchException` can't take an exception at all (no condition
for it, the interrupt stack, no `SYS$SRCHANDLER` stub) does it go back to
the console, which reports it and stops the run.

### 10.8 How an image ends

RUN doesn't call an image's main routine directly. It writes a small
procedure, the *IMAGE$INIT driver*, and calls that from a frame whose saved
PC and FP are the sentinel (`buildDriver`, `machine/run.go`; section 11
has the rest):

```text
        .WORD   ^M<>
        MOVL    #EXE$TRACEBACK,(FP)     ; if the image was linked with traceback
        CALLS   #0,main                 ; the image's transfer address
        PUSHL   R0                      ; what main returned
        CALLS   #1,SYS$EXIT             ; is the image's status
        RET
```

So an image that returns from its main routine ends by `$EXIT` too, as on
VMS, whose image activator calls `$EXIT` with what main returned.
`$EXIT` (`serviceSysExit`) first calls the caller's mode's exit handlers,
one `CallRequest` each, the block removed from the list before its call;
when none are left it returns `ErrExit` with the status. The engine's
`exitImage` then follows the frames from FP to the sentinel frame and
executes its RET, which restores the registers RUN saved and reports
`cpu.ErrConsoleCallReturned`, as if the outermost procedure had returned.
R0 is the exit status.

The machine's run loop takes it from there (`ReportStop`,
`machine/execute.go`): the status becomes RUN's, and `$STATUS`, and the
machine runs the image down. `Environment.ImageRundown`
(`corevms/process.go`) does what VMS does at image exit for the state
corevms owns: it closes the files the image left open, deassigns its
user-mode channels and deallocates its devices, disassociates its event
flag clusters, cancels its timers and wakeups, dequeues its user-mode
locks, discards its pending user-mode ASTs, forgets its exit handlers, the
`$PUTMSG`, `$CMKRNL`, and library calls left waiting for a routine that
never returned, its condition dispatches and user-mode exception vectors,
and its page locks, deletes P0 (unless a debugger session holds the image)
and the image's P1 pages, resets its privileges and working set, and frees
its heap and its run-time libraries' per-image data. The machine deletes
the user-mode logical names (`DEFINE/USER_MODE`'s) too.

An image another process runs ends the same way, but `StepMachine` then
deletes the process, or, if its CLI ran the image, the CLI goes on
(section 7.11). An image that never exits (a HALT, Ctrl/C, Ctrl/Y, a
limit) is run down when the next image starts, as VMS runs it down when
the process next runs one (`EndAbandonedImage`).

### 10.9 DCL's parse, handed to a program

On VMS, DCL parses every command by its *command table*, a structure
the Command Definition Utility compiles from definition files, and a
program asks about the command that ran it through four routines:
`CLI$PRESENT` (was this qualifier, parameter, or keyword given?),
`CLI$GET_VALUE` (its values, one at a time), and, for a program that
reads commands of its own, `CLI$DCL_PARSE` and `CLI$DISPATCH`. VMS's
routines are a module of `STARLET.OLB`, `CLI$INTERFACE`, that asks DCL
through `SYS$CLI` with request blocks laid out in DCL's private format.

**One grammar model, two readers.** govax's DCL already parsed by a
grammar (`internal/dcl`): its own notation, the `.dcl` files of 11.3.
The command definition language (`.CLD`) is read into the same model by
a second reader, `dcl.ParseCLD`, so one parser serves both. A model
entry records which rules it follows where the two languages differ
(parameter positions across a syntax change, inherited definitions,
whether a prompt makes a parameter required), so the console's own
commands keep their behavior. The CLD reader also checks a file as the
Command Definition Utility does, and reports a fault as one of its
`%CDU-E-` messages with VMS's text and code.

**Each process keeps its last parse.** A parse is a `dcl.Result`: the
verb, each entity given, its values as typed, the separator after each
list element, the local qualifiers of each parameter value, and the
whole line. Each process's DCL (`dclshell.Interpreter`) keeps the last
one, a built-in command's too, until it parses the next. A grammar entry
can name an image (CLD's `IMAGE`, `.dcl`'s `/image=`) in place of a Go
handler; DCL then runs that image as `MCR` would, and the image's
process still holds the parse that ran it. An entry can have both. DCL
then looks for the image first, in `SYS$SYSTEM` with `MCR`'s defaults,
and runs it if the file is there, or calls the Go handler if it isn't.
A native program can therefore replace a command govax provides in Go,
and the Go code remains as the fallback.

MOUNT and DISMOUNT are two more (VMOUNT.EXE and DISMOUNT.EXE, over the
services: section 9.2). TYPE was the first: `CONSOLE.DCL`'s verb names
`SYS$SYSTEM:TYPE.EXE`, a PL/I program, and TYPE in Go stays bound to it
(`internal/dclshr`). A VAX program reaches only what RMS gives it, and
RMS gives it no host file, so the handler also runs for a command the
image can't carry out: `dcl.Result.NeedsHandler` says so when a
qualifier the grammar marks `/handler` is given (TYPE's `/HOST`), or a
`$file` parameter's value is a host file by RMS's rule for where a name
refers to (`rms.Session.Side`). The dispatcher (`dclshell`'s
`dcldispatch.go`) runs the image only when it is there and the command
doesn't need the handler.

TYPE.EXE's file handling is a shareable image of PL/I procedures,
`SYS$SHARE:DCLSHR.EXE`, behind a transfer vector in MACRO. Its routines
ask DCL for the file parameter and the selection qualifiers with the
CLI$ routines below, walk each list element with `$PARSE` and `$SEARCH`
(a NAM related to the previous element's, for sticky defaults), and
read each file's dates and owner through XABs on a `$OPEN`. DCLSHR is
also one of the images built into govax (`internal/builtinimage`), so
a TYPE.EXE whose `SYS$SHARE:DCLSHR.EXE` is gone still activates.

**The questions are answered in Go.** `dcl.Query` wraps a kept parse
and answers `Present(entity)` and `GetValue(entity)` with VMS's
statuses. It finds an entity by label or name, and a keyword by its path
(`STYLE.FORMAL`). For a list it keeps a cursor per parameter, and one
shared by the qualifiers and keyword paths, so that each `GetValue`
gives the next value (`CLI$_COMMA`, then `SS$_NORMAL`, then
`CLI$_ABSENT`). After a parameter value is fetched, a local qualifier
answers for that value (`CLI$_LOCPRES`). The process reaches it through
`Environment.CLI`'s `Command()`, an interface (`corevms.CommandQuery`)
so that `corevms` needn't import the parser.

**The routines are shims a program links.** govax's `CLI$INTERFACE`
module (`internal/bootdata`'s `clirtn.mar`) defines the four entries,
each a stub of the kind 10.5 describes, which reaches its shim in
`internal/librtl`. LINK offers this module before the system libraries
for these names, so a program linked with VMS's `STARLET.OLB` still gets
govax's routines, and govax needn't decode `SYS$CLI`'s request blocks.
The shims read the entity name's descriptor, ask the query, and write
the value through the caller's descriptor. A process with no DCL (one
`$CREPRC` made with an image) has no parse, and every routine returns
`CLI$_INVREQTYP`.

**A process's own commands.** `SET COMMAND` doesn't rebuild a table: it
adds an overlay to the process's DCL (`dclshell`'s `commandTable`), the
verbs it read, each with the grammar of the file that defined it, and
the system verbs it deleted. A command's verb is matched among the
overlay's names and the system's not replaced or deleted, by DCL's rule
for abbreviations, and then parsed by the grammar that owns it. The
system grammar, shared by every process, is never changed, and a
subprocess's new DCL starts without an overlay, as on VMS.

**A program's own table.** `SET COMMAND/OBJECT` writes an object module
whose global symbol addresses a table in govax's own format: the text
`GOVAXCLD`, a version, the number of routines, the length of the text,
a vector of the `ROUTINE` clauses' addresses (`.ADDRESS`, so LINK
relocates them to the program's routines), and the definitions as text,
with comments and layout removed. `CLI$DCL_PARSE` checks the header and
reads the text with the same CLD reader. The text keeps the table
readable with `DUMP`, and keeps the reader single.

`CLI$DCL_PARSE` is a shim that calls back (10.6): it may call the
program's prompt routine for the line and for each continuation, and
its parameter routine for a missing required parameter. A good parse is
kept as the image's own (`Environment.ImageData`), and the CLI$ routines
answer from it in place of DCL's until a call with neither a line nor a
prompt routine restores the command that ran the image. A refusal is
signaled as DCL would show it, the condition and then the part of the
line it concerns, and returned. `CLI$DISPATCH` finds the active entry's
routine in the vector and calls it with a `CallRequest` marked `Tail`:
the routine returns to the instruction after the stub's XFC, so its R0
is the shim's result without the shim running again, and the stub's RET
returns it to `CLI$DISPATCH`'s caller.

### 10.10 What's VMS's and what isn't

- **Services run in Go, in the caller's mode.** There's no change mode
  dispatcher, no kernel or executive stack in use during a service, and no
  inner-mode code a program could trace: a program that traces itself
  through a service sees the vector's XFC and RET. `$CMKRNL` and `$CMEXEC`
  do change mode, to run the program's routine.
- **Which services raise `SS$_SSFAIL`** is the Internals book's list of
  the services that change mode, with RMS's; services VMS added later are
  assumed to change mode too. Not checked on VMS.
- **A CHME or CHMK from a program** reaches no VMS dispatcher: a CHME's
  SCB vector isn't set, which stops the console, where VMS would return
  `SS$_ILLSER` for a code it doesn't know; a CHMK reaches the microkernel's
  own dispatcher (section 8.6).
- **No compatibility mode.** `$DCLCMH` keeps a compatibility mode handler,
  which nothing calls; and a call from kernel or executive mode is
  `SS$_IVSSRQ`, govax's choice where the manual says only that the service
  is for user and supervisor modes.
- **Most run-time library routines are Go**, so a program can't step into
  them past the stub's XFC. A condition one raises is in the library, at
  the stub's XFC, with one library frame where VMS's routine may have
  had several (LBR$INI_CONTROL: VMS's two, govax's one). A real library
  can be named instead (10.5).
- **The library images run only on govax.** Their stubs are XFCs, which
  a VAX reserves to customers, so on VMS each would fault. Their vectors
  and GSMATCH are VMS's, but their sizes and sections are their own.
- **Only the caller's mode's exit handlers run** at `$EXIT`: govax's
  images have no supervisor- or executive-mode ones.
- **A missing service or routine signals** `SS$_UNSUPPORTED` with
  `GOVAX-E-NOTIMPL`, where VMS would have the routine; the program runs up
  to the call.
- **Command tables are govax's own format.** A table VMS's Command
  Definition Utility made can't be read (`CLI$_INVREQTYP`), `SYS$CLI`
  doesn't decode VMS's request blocks, and `SET COMMAND/TABLE=` and
  `/OUTPUT=`, which write table images on VMS, are refused (10.9).
- **An image govax links that calls a `CLI$` routine runs only on
  govax.** The stubs LINK gives it (10.9) are XFCs, an opcode a VAX
  reserves to customers: VMS 7.1 activated such an image, and its first
  `CLI$PRESENT` stopped with `SS$_OPCCUS`. The same program's MACRO,
  assembled and linked on the VAX, takes VMS's `CLI$INTERFACE` and runs
  there. No other routine is a stub inside the image: LINK binds system
  services to VMS's vector addresses, and library routines to the
  shareable images that the image names.

## 11. Starting the system

A real VAX starts VMS from its console. The console program in the boot
ROM initializes the processor, finds a boot device, and loads VMB, the
primary bootstrap, which sizes memory and loads SYSBOOT; SYSBOOT reads the
SYSGEN parameters and loads the executive; the executive initializes
itself and creates the swapper and then a STARTUP process, which runs
`SYS$SYSTEM:STARTUP.COM` and, last, the site's `SYSTARTUP_VMS.COM`; only
then can anyone log in.

govax has most of the same pieces in a different order, because the console *is*
the program the user runs. The Go program starts first, with a console and
no machine; it mounts the system volume and reads its grammars; and then
process 1, the console's own process, runs `STARTUP.COM` as its login
command procedure. That procedure builds the VAX with console commands:
memory, the address space, the microkernel, and the initial devices. After it come the
page file, the user's own startup, and the user's commands. Each step
measured below is from a session started on a fresh system volume.

| Step | Where | What |
| --- | --- | --- |
| 1 | `cmd/govax` | the command line, the configuration profile, the terminal |
| 2 | `console.New`, `Console.Init` | a console, a DCL interpreter, and a 1 MB machine with no address space |
| 3 | `dclcmd.MountSystemVolume` | the system volume made or refreshed, mounted as `DUA0:`, and its logical names |
| 4 | `cmd/govax/grammarfiles.go` | the console's and the debugger's grammars |
| 5 | `cmd/govax` | the `--mount` volumes and the default volume |
| 6 | `STARTUP.COM` | the system names, `INIT/VAX`, `INITIALIZE/MEMORY`, the microkernel and its initialization, the devices, `SYSTARTUP_VMS.COM` |
| 7 | `Machine.StartPageFile` | the page file, with paging on |
| 8 | `vax.startup.procedure` | the user's own procedure, if one is configured |
| 9 | `Console.RunCommandLine`, the prompt | the one-shot command, or the user's commands |
| 10 | `Console.EndSession` | process 1's files closed, every volume dismounted |

A start on an existing system volume takes 20 to 30 ms on the development
machine; making the volume the first time adds about 190 ms.

### 11.1 The program and its console

`main` (`cmd/govax/main.go`) hands the command line to `tucats/gopackages`'s
`app-cli` package, which reads the options (`cmd/govax/grammar.go`), the
subcommand (`console` unless another is named), and the configuration
profile, a set of `vax.*` settings in `~/.govax/govax.json` (`--profile`
picks one). Every setting govax reads is listed in `configKeys` (`cmd/govax/audit.go`), and
`auditConfig` warns of a setting in the profile that isn't, which is
usually a misspelling. A subcommand other than `console` becomes a console
command: `govax run hello.exe` is the console's `RUN "hello.exe"`, left as
the *one-shot command* for step 9.

Each profile is a system of its own, whose host files are in the
profile's *root*: `vax.root`, or `~/.govax/PROFILE_root`
(`cmd/govax/root.go`). `run`'s first step, `ensureRoot`, finds it and
makes it if it isn't there, under a lock in `~/.govax` so that two
sessions starting at once don't both make it, and says so
(`%GOVAX-I-ROOT`). The root holds the defaults of the system volume's
container, the authorization file, the queue file, the SSH host key,
and the prompt histories (`dclcmd.SystemFileName`, `uaf.DefaultName`,
`jobqueue.DefaultName`, ...); a key that names one of them elsewhere
wins, and a relative path in such a key is from the root
(`hfs.FromRoot`). The machine carries the root and the profile's name
(`Machine.HostRoot`, `Profile`) to what reads a key's path later: the
printers, whose default queue directories carry the profile's name
(`hostprint.Place`), and EDIT/HOST's scratch directory. When it makes the
default profile's root, `ensureRoot` moves into it the files a govax
before roots kept in `~/.govax` itself (`cmd/govax/rootmove.go`), unless
a running govax still holds the system container's or the queue
manager's lock, when it stops before it makes anything
(`%GOVAX-F-ROOTBUSY`). A root goes with its profile: `main` registers
`deleteProfileRoot` with gopackages (`OnDeleteProfile`), which calls it
with the profile's settings before `govax config remove` deletes the
profile. It deletes a root in its default place, unless a session holds
its locks, keeps one that `vax.root` names, and stops the delete if it
fails (`cmd/govax/rootdelete.go`). Likewise `govax config copy`, which
copies one profile's settings into another, calls `copyProfileSettings`
(`OnCopyProfile`), which leaves out `vax.root` and a key that names one
of the system's files by a path that doesn't depend on the root, so that
the copy is a system of its own (`cmd/govax/rootcopy.go`).

`run` then makes the console (`console.New`), which is two things over one
machine: a `machine.Machine` (`NewMachine`, `machine/machine.go`) and DCL's
`dclshell.Interpreter`. The machine is made with its device table, its
mount table, its RMS session, and process 1's logical name database, with
its four process-permanent names already defined (SYS$INPUT, SYS$OUTPUT,
SYS$ERROR, SYS$COMMAND, each `_GOVAX$TTA0:`; section 8.7). These outlive
every machine `INIT` makes: a volume mounted, a logical name defined, or a
DCL symbol set before `INIT` is still there after it. The interpreter makes
process 1's DCL, its `Shell`, and puts DCL's hooks in the machine (where a
command's output goes, the default directory, `$STATUS`, Ctrl/Y). At a
terminal, `run` also puts the terminal in VMS's mode, so that Ctrl/C,
Ctrl/Y, and Ctrl/Z mean what they mean on VMS (`cmd/govax/attention.go`;
section 7.13).

Then it makes a small machine: `Console.Init(minimumVAXMemory)`, 2048
pages, 1 MB, with memory mapping off. It exists only so that commands that
need a machine work before `STARTUP.COM` makes the real one; the system
volume's mount, which comes next, is Go code that needs none.

### 11.2 The system volume

The system volume is govax's system disk: an ODS-2 volume in a container
file, by default `govax-system.dsk` in the profile's root, mounted on `DUA0:` with the
label `GOVAXSYS` every time govax starts. It holds what VMS's system disk
holds for the same purposes, in the same directories, as files a user can
read, edit, and rebuild with DCL's own commands
(`internal/sysvol/files.go`'s table, written out by `Files()`):

| Directory | Logical name | What |
| --- | --- | --- |
| `[SYSTEM.SYSEXE]` | SYS$SYSTEM | `TYPE.EXE`, the TYPE command; `PAGEFILE.SYS`, the default page file (made by the pager, not supplied) |
| `[SYSTEM.SYSMGR]` | SYS$MANAGER | `STARTUP.COM`, `SYSTARTUP_VMS.COM`, `SYLOGIN.COM`, `ADDUSER.COM`, the grammars `CONSOLE.DCL` and `DEBUG.DCL` |
| `[SYSTEM.SYSHLP]` | SYS$HELP | `HELPLIB.HLB`, `DBG$HELP.HLB`, `UAFHELP.HLB`, and their `.HLP` sources below it |
| `[SYSTEM.SYSLIB]` | SYS$LIBRARY, SYS$SHARE | `STARLET.MLB`, `FTNRTL.EXE`, `PLIGRTL.EXE`, `FORSYSDEF.TLB`, `PLIGSYSDEF.TLB` |
| `[SYSTEM.SOURCES]` | SYS$SOURCES | `KERNEL.ASM` and `SSDEF.ASM`, FTNRTL's, PLIGRTL's, and STARLET's sources, and the procedures that rebuild them |

On the fresh volume of the measurement, that was 124 files in 8
directories. Every file comes from govax itself: `internal/bootdata`'s
embedded files, `internal/ftnrtl`'s and `internal/plirtl`'s images and
sources, and the FORTRAN and PL/I definition libraries
(`internal/fortran/sysdef`, `internal/pli/sysdef`) build.

**Mounting it** is `dclcmd.Context.MountSystemVolume`
(`dclcmd/sysvolume.go`), which `run` calls before anything else, since it
needs no grammar: it's RMS's and `ods2`'s work in Go. In order:

1. It finds the container (`--system-file`, or `vax.default.system.file`,
   or the default), or makes one, an RD54 initialized with the label
   `GOVAXSYS` (`InitializeContainer`, as `INITIALIZE/CONTAINER` makes one).
   `--system-initialize` makes it again, keeping the old one as `FILE.old`.
   `--system-file none` means no system volume.
2. It takes a host lock on the container (`internal/hostlock`). A second
   govax session finds the lock held and mounts the volume read-only
   (`%MOUNT-I-SYSREADONLY`), so two sessions never write one volume.
3. It mounts the volume on its device (`--system-device`, `DUA0` by
   default; a controller alone, `DUA`, is its next free unit), checks the
   label, and marks it the system volume in the mount table
   (`MountTable.SetSystem`), which `DISMOUNT` then refuses.
4. It defines the system's names for it (`dclcmd/sysnames.go`), in the
   system table at executive mode, as VMS's boot defines its own:
   `SYS$SYSDEVICE` as `_DUA0:`, and `SYS$SYSROOT`, `SYS$COMMON`, and
   `SYS$SPECIFIC`, all three as the root `_DUA0:[SYSTEM.]`. Each is
   concealed and terminal, so a file reached through one is shown by the
   logical name, and `SYS$SYSROOT:[SYSEXE]` is the directory
   `[SYSTEM.SYSEXE]` (section 9.5 has rooted directories). VMS has a root
   per system, `[SYS0.]`; govax has one system and one root, and VMS's two
   halves of it are the same root.
5. On a volume mounted for writing, it brings the files up to date
   (`sysvol.Refresh`, `sysvol/populate.go`), unless the volume's refresh
   stamp says nothing has changed since the last time (below).

**The refresh** is how a newer govax gets its files onto an older volume
without losing the user's changes. Each file is either *supplied*, govax's
to keep current, or *seeded*, written once as a starting point and the
user's from then on (`SYSTARTUP_VMS.COM` and `SYLOGIN.COM` are the seeded files). The
volume keeps a manifest, `[SYSTEM]GOVAX$FILES.DAT`, with a SHA-256 digest of
each supplied file as govax last wrote it, and the refresh decides by
comparing three things, the file on the volume, the manifest's digest, and
this govax's copy:

- a supplied file that's missing is written;
- one that is already this govax's copy is left alone;
- one that matches the manifest's digest is govax's older copy, which the
  user hasn't touched, so the new copy is written as a new version, the
  old one kept below it;
- any other was changed by the user, and is never written: govax says so
  once per new copy, `%MOUNT-I-SYSKEPT`, and goes on with the user's;
- a seeded file is written only if it's missing and the manifest doesn't
  say it was made before, so one the user deleted stays deleted.

A help library is compared module by module, so the user's own module in
`HELPLIB.HLB` doesn't stop the rest of it from being refreshed. What a
refresh writes is logged in `[SYSTEM]GOVAX$UPDATE.LOG`.

**The refresh stamp** (`dclcmd/sysstamp.go`) saves the refresh where it
can't find anything to do. The refresh reads every file govax supplied
and govax's own copy of each, tens of milliseconds that a one-shot
command would pay at every start. It can find something to do only if
govax's files changed (another executable) or the volume did (a file the
user changed or deleted). A host file beside the container,
`govax-system.dsk.refreshed`, records the executable's identity (cmd/govax's
`executableIdentity`: version, build time, path, size, modification
time) and the container's size and modification time. A start that finds
the same identity and the container as recorded skips the refresh. The
stamp is deleted as soon as the volume is mounted for writing, and
`SystemStamp.Finish` writes it again after the session's volumes are
dismounted, only if nothing wrote to the volume since its refresh. The
test is two ways round: the mount table's count of the container's block
writes (`rms.MountTable.BlocksWritten`, kept across the container
leaving its drive) is unchanged, and so is the container's modification
time. A session that wrote to the volume, or that crashed, leaves no
stamp, so a supplied file the user deleted is still restored at the next
start. `--system-refresh` (`SystemVolume.Refresh`) refreshes whatever the
stamp says, and a system with no identity (the tests' own) refreshes at
every start and makes no stamp.

The refresh also gives every directory and file its owner and protection
(`sysvol/profile.go`): owner `[1,4]`, files (S:RWED,O:RWED,G:RE,W:RE),
directories the same without delete, so any account can read the system's
files and only SYSTEM can change them. Each profile it sets goes in the
manifest beside the digest (`OWNER=[1,4] PROTECTION=(...)`, a directory's
record holding nothing else), and a profile the manifest already records
isn't set again: an older volume is corrected once, and the user's later
`SET SECURITY` stays. A new version of a file takes its previous version's
protection (RMS's rule), so an update keeps it too; only a file made where
there was none gets govax's profile again. The `Volume` interface's
`SetProfile` is the RMS side, through the same `SecurityObject` code that
`SET SECURITY` uses.

Nothing about the system volume can stop govax from starting. A container
that can't be made, opened, or mounted, or has the wrong label, is
`%MOUNT-W-NOSYSVOL`, and govax goes on with no system volume, using its
built-in files: the startup procedure, kernel, grammars, and libraries
embedded in the program.

### 11.3 The grammars, and the files govax reads as it starts

Every console and debugger command is parsed by a grammar
(`internal/dcl`): `CONSOLE.DCL` for the console, whose verbs DCL and the
machine bind, and `DEBUG.DCL` for the debugger. govax reads them through
its *resolver* (`internal/respath`), which looks for a file by name in
four places: as the name is given, in the `--path` directories, on the
system volume (the names in `sysvol.Resolved`, opened through RMS by
`dclcmd.SystemFS`), and last in govax's embedded files. A host copy comes
first so a developer can try a changed grammar without touching the
volume. The volume's copy is the user's, and may be old or broken, so one
that doesn't parse, or lacks a command this govax binds, is
`%GOVAX-W-SYSGRAMMAR` and govax uses its own copy
(`cmd/govax/grammarfiles.go`).

With the grammars in place, `run` mounts the `--mount` and
`--mount-write` containers, then the configured default volume
(`vax.default.volume.*`), which it also makes the default device and
directory (`dclcmd/defvolume.go`).

### 11.4 STARTUP.COM

`Console.RunStartup` (`console/startup.go`) runs the system volume's
`STARTUP.COM` at command level 1, as a login command procedure runs before
a user's first command. It names the file by device and directory,
`DUA0:[SYSTEM.SYSMGR]STARTUP.COM`, so as not to depend on a logical name
it hasn't defined yet; with no system volume it runs govax's built-in copy.
It's an ordinary DCL procedure: a command that fails ends it, as DCL's
default `ON ERROR THEN EXIT` says, and its lines without a `$` are data for
whatever reads its input. What it does, in order (`SET VERIFY` and a second
run of it showed these lines):

```text
$ define/system/executive_mode sys$system  sys$sysroot:[sysexe]
   ...                         sys$manager, sys$help, sys$library,
                               sys$share, sys$sources
$ init/vax ^d16384
$ initialize/memory /p0=16384 /p1=8192 /s0=8192 -
     /ksp=20 /esp=8 /ssp=8 /isp=4
$ asm sys$sources:kernel.asm
$ set quantum 1
$ debug
go exe$initialize
%SYSTEM-S-INIT, Kernel initialized

exit
$ set debug nouserhalt
$ set radix dec
$ define/device tta0/devclass=term/devtype=vt100/devbufsiz=80/devchar=201588743/ownuic=65540
$ define/device nla0/devclass=mailbox/devtype=null/devchar=202702849/ownuic=65537/devbufsiz=512
$ if f$search("SYS$MANAGER:SYSTARTUP_VMS.COM") .nes. "" then -
        @sys$manager:systartup_vms
```

The rest of the file is comments and the DCL that chooses the values. The
system names are defined only when `SYS$SYSDEVICE` says there's a system
volume. The kernel is the volume's file, so an edited
`KERNEL.ASM` is the one that boots, or govax's built-in `kernel.asm` without
a volume. The memory's sizes are the procedure's
defaults unless the configuration's `vax.memory.*` settings name others
(read with govax's own lexical function `F$CONFIG`), and with
`vax.sysgen.paging.enable` set, P0, P1, and S0 are 0, which
`INITIALIZE/MEMORY` takes as its paging defaults. The sections below take
the steps in turn.

### 11.5 INIT/VAX: a new machine

`INIT/VAX ^d16384` is `Machine.Init` (`machine/init_vax.go`). It ends every
other process, then makes a new machine of the size asked for, rounded to
a whole number of pages: a new `registers.CPU`, with every register and the
PSL zero, a new `vm.Memory`, a new `cpu.Engine` (which reads the engine's
settings, the clock among them, as it's made; section 4.4), and a new VMS.

The new VMS is `newRTL` (`machine/machine.go`), and it's the same whenever
the machine is remade, by `INIT`, `INITIALIZE/MEMORY`, or `ZERO`. It closes
what the old process 1 left open, and the old page file, then makes a
`corevms.System` on the new CPU and memory, sharing the machine's devices
and mounts (section 3.5), and:

- registers the run-time libraries' routines in its shim table: LIBRTL's,
  MTHRTL's, and LBRSHR's (`librtl.Register`, `mthrtl.Register`,
  `lbrrtl.Register`; section 10.5);
- gives it the process settings (`vax.process.*`) and the SYSGEN parameters
  (`vax.sysgen.*`; section 6.1), and its hooks into the machine: the image
  activator for `$CREPRC`'s processes, the traceback's names, the AST exit
  stub;
- sets its clock to the engine's system time, and its boot time
  (`SYI$_BOOTTIME`) to now on that clock, and makes it the engine's
  scheduler if `vax.process.scheduler` is on (section 7.5);
- makes process 1's `corevms.Environment`, on the machine's logical name
  database, and opens the console terminal as its SYS$INPUT, SYS$OUTPUT,
  SYS$ERROR, and SYS$COMMAND, process-permanent files (section 8.7), as
  VMS's LOGINOUT does for a terminal's process.

`Zero` then clears the symbols and the memory-management registers, MAPEN
among them, and sets every stack pointer to the last longword of physical
memory. The machine is now a VAX with memory, a processor in kernel mode
at IPL 0, and no address space.

### 11.6 INITIALIZE/MEMORY: the address space

`INITIALIZE/MEMORY` (`Machine.VMInit`, `machine/vminit.go`) lays out the
address space section 5.5 describes. In order, it:

1. works out the regions' sizes (with paging off, regions given 0 share
   what physical memory is left; with paging on, they take the paging
   defaults) and refuses sizes that can't work: `P1TOOSMALL`,
   `VMTOOLARGE`, `S0TOOSMALL`;
2. ends the other processes and makes memory, the engine, and the
   `System` new again, so physical memory is all zeros, with `vm`'s frame
   allocator chosen by the paging mode (section 6.1);
3. with MAPEN still 0, writes VMS V1's system service vector at physical
   0 (section 10.2), then the system page table after it, S0 page `n`
   mapping frame `n`;
4. writes process 1's P0 and P1 page tables, every entry an invalid,
   user-owned page (with paging on, only P1's existing part; section 6.11);
5. lays out the stacks, the guard pages, the scratch page
   (`CONSOLE$SCRATCH`), the first shim page, the SCB (SCBB), and the
   string pool, and makes the rest of S0 the S0 pool;
6. sets the registers: SBR and SLR, P0BR to P1LR, the five stack pointers
   (KSP, ESP, SSP, and ISP to their stacks' tops, USP to
   `corevms.UserStackTop`, `7FE00000`), SP to KSP, and the PSL's current
   mode to kernel and its previous mode to user;
7. adopts those tables and stacks as process 1's (`AdoptAddressSpace`,
   `AdoptStacks`), and sets VIRTUALPAGECNT, every new process's table
   area, to process 1's unless the configuration names one;
8. turns MAPEN on, and empties the TB.

It also forgets the interactive assembler's session and that a microkernel
was placed: the memory they described is gone.

### 11.7 The microkernel

VMS's executive is VAX code: the scheduler, the pager, the system
services, the drivers. govax writes all of those in Go, and what's left
that must be VAX code is small enough to be assembled at every start from
its source, `SYS$SOURCES:KERNEL.ASM`: govax calls it the *microkernel*.
It has

- the exception and interrupt routines the SCB names, and the dispatcher
  for its own `CHMK` calls (section 8.6);
- `EXE$INITIALIZE`, below;
- a page of user-mode routines: the console output routines the
  microkernel's own messages use, a few C library routines, and LIB$CALLG,
  whose whole job is a CALLG (section 10.5);
- a table of `.SHIM` declarations, the shims' names and the shareable
  image offsets they stand for;
- writable data: the AST queue's head, the register save areas, the
  message texts, the C library's character table.

**Assembling into live memory.** The console's `ASM` command
(`Machine.Assemble`, `machine/asm.go`) assembles a file with
`internal/asm` in its console dialect, absolute rather than relocatable,
and then deposits the result straight into the machine's memory. One
assembler session lasts from one `INITIALIZE/MEMORY` to the next, so a file
assembled later can name an earlier one's labels. The session's P0 code
starts at `200`, its S0 code at the first page past `INITIALIZE/MEMORY`'s
layout (`s0Free`), and its SCB at SCBB. `kernel.asm` starts with
`.MICROKERNEL`, which enables the directives only a microkernel uses:

| Directive | What it does |
| --- | --- |
| `.MICROKERNEL` | marks the assembly as the microkernel's, enabling the rest |
| `.P1VECTOR` | writes the system service vector into P1 (`vmsdef.P1VectorTable`; section 10.2) and defines each service's name |
| `.REGION SYSTEM` / `P0` | switches between the session's S0 and P0 locations |
| `.SCB code, address` | stores a vector at SCBB + `code` (a stack can be named: `ISP` sets the vector's low bit) |
| `.SHIM name, code, library, offset` | writes a shim stub (or names a routine of code 0) and defines `SHIM$library_offset` (section 10.5) |
| `.CONSOLE command` | names a console command to run while assembling; govax's assembler accepts it and runs nothing |

`depositAsmImage` copies four parts of the assembly into memory: the P0
code; the S0 code, whose pages it first claims from the S0 pool's bottom
(`Environment.ClaimS0`); the SCB page; and the P1 vector, whose pages every
process then maps as its own (`Environment.ShareP1`, section 5.6). The
assembly's symbols join the console's symbol table, so `EXE$INITIALIZE`
and the rest can be named in commands; and once `EXE$INITIALIZE` is
defined the microkernel counts as placed (`Machine.KernelPlaced`), and
`ASM` is no longer a console command, but the debugger's.

The microkernel's last lines set its SCB:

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

`console$handler` is the value `FFFFFFFF`, which no routine can have: an
exception whose vector holds it goes to Go, where VMS's condition handling
takes it (section 10.7), and a stop at the console if nothing does (section
4.5). Every page of the microkernel keeps S0's protection, URKW: every
mode can read it, and so run its code, and only kernel mode can write it.
Its code, its user-mode routines, its data, and a spare buffer each start a
page of their own, so that each could have a protection of its own, as the
source once asked for with `.CONSOLE SET PAGE`; govax's assembler never ran
those lines, and they're gone.

**Initialization.** The microkernel's one run of its own is
`EXE$INITIALIZE`. `GO` is a debugger command, so `STARTUP.COM` starts the
debugger with `DEBUG` and gives it, as the procedure's data lines, `GO
EXE$INITIALIZE` and `EXIT`. The routine runs in kernel mode, as
`INITIALIZE/MEMORY` left the PSL:

```text
exe$initialize: tstl            @#exe$init_done ; If we've already done
                bneq            exe$init_exit   ; this, just return
                mtpr            #^X40,#VAX$PR_RXCS
                movl            #1, @#exe$init_done
                pushl           #^X03C00000       ; desired PSL
                pushal          @#exe$init_exit ; desired PC
                rei                             ; do it

exe$init_exit:  tstl            @#exe$verbose
                bneq            exe$printinitmsg
                brw             exe$silenthalt

exe$printinitmsg:
                pushal          @#exe$init_msg
                calls           #1, @#exe$put_output
                brw             exe$silenthalt
```

It enables the console receiver's interrupt (which nothing raises; section
8.6), notes that it has run, and leaves kernel mode the only way a VAX
can: it pushes a PSL and a PC and executes REI, which pops them. The PSL,
`03C00000`, is user mode with a previous mode of user and IPL 0, so
interrupts and ASTs can be taken from now on; REI saves SP as KSP and
loads SP from USP, the user stack's top. In user mode it writes its banner,
`%SYSTEM-S-INIT, Kernel initialized`, through `exe$put_output`, one
`XFC$CONSOLE_PUT` per string, and a blank line after it, unless the
console is quiet (a one-shot command), and then `exe$silenthalt` executes `XFC #XFC$HALT_SILENT`, which
stops the run without a message. The debugger's `EXIT` ends its session,
and `STARTUP.COM` goes on, with the processor in user mode, where it stays:
everything the user runs from here on starts in user mode.

The microkernel doesn't start the interval clock: govax keeps time itself
(section 4.4), and nothing needs the clock's interrupt.

Three console settings follow. `SET QUANTUM 1` sets the instructions per
emulated millisecond (section 4.4). `SET DEBUG NOUSERHALT` makes HALT
outside kernel mode a privileged instruction fault, as the architecture
has it: until then, so that a test program could stop the machine, a HALT
in any mode halted. `SET RADIX DEC` makes the console's numbers decimal.

### 11.8 Devices

The devices `STARTUP.COM` defines are the two VMS always has: `TTA0:`, the
console terminal, and `NLA0:`, the null device, each with the device
characteristics, buffer size, and owner VMS 7.1 showed for its own
(`DEFINE/DEVICE`, section 8.1). Then the line printers: `LPA0:` always,
and `LPA1:` to `LPA7:` each when one of its own `vax.printer.lpaN` keys is
set, read with `F$CONFIG`. Each is class `DC$_LP`, an LP11 with VMS 7.1's
characteristics for `LPA0:` but lower case (its `DEVDEPEND` holds the
`$LPDEF` bits, the page length in the top byte); SET PRINTER changes them
in the device record, with OPER, and SHOW PRINTER is the printer's SHOW
DEVICE/FULL. The disks are defined as they're mounted:
the system volume's `DUA0:` before `STARTUP.COM` ran, and any others by
`--mount` or `MOUNT`. Process 1's terminal names are already there, opened
by `newRTL`. A site that wants more devices defines them in
`SYSTARTUP_VMS.COM`, which `STARTUP.COM` runs last.

### 11.9 After STARTUP.COM

With the procedure done, `run` goes on in Go:

1. **The page file.** `Machine.StartPageFile` installs it, with paging on:
   the file `vax.sysgen.paging.file` names, or the system volume's
   `SYS$SYSTEM:PAGEFILE.SYS` if it's mounted for writing, made or resized
   to `vax.sysgen.paging.size` blocks, unless `vax.sysgen.paging.defer`
   leaves it for the pager's first need (section 6.5). From here on, each
   new `System` installs its own as it's made.
2. **The user's procedure.** If the configuration names one in
   `vax.startup.procedure`, it's run, a volume file or a host file by the
   name's form; one that isn't there is passed over without a message.
3. **The login.** `Console.LogIn` logs process 1 in as its account
   (section 7.15) and makes its home the default directory; at a
   terminal the banner says when the account last logged in. In a
   session, not for a one-shot command, `RunLoginProcedures` runs
   `SYS$SYLOGIN` and the account's own procedure.
4. **The one-shot command.** A command left on govax's command line
   (`Console.RunCommandLine`) is level 0's input in place of the terminal,
   and the session ends after it. The console is quiet for it: no banner,
   no kernel message.
5. **The prompt.** Otherwise govax reads the terminal, one line at a time,
   with the prompt of whichever reader has it: DCL's `$ `, the debugger's
   `DBG> ` (`SYSDBG> ` in SYSDEBUG's session, the machine debugger's), or
   the assembler's `ASM> `. While a line is typed, the other
   processes run (section 7.12).

A multiuser system (`--multiuser`) leaves the login, the one-shot
command, and the prompt out: after the queue manager starts, process 1
becomes the job controller, the operator logs in on OPA0, and the system
loop runs until the system shuts down (section 7.18).

The `--instruction-limit` and `--time-limit` options apply only from step
4, so a limit meant for a runaway program doesn't stop the system's own
start. When the session ends, `Console.EndSession` closes what process 1
left open and the mount table dismounts every volume, so that each
container has all its blocks, its bitmaps included; then it frees the RAM
disks, whose blocks were never anywhere else.

### 11.10 Running an image

`RUN` is where everything before it comes together. `Machine.Run`
(`machine/run.go`) does, for process 1:

1. **Ends what came before.** An image that was stopped and never exited
   (a breakpoint left, a Ctrl/C, a limit) is run down now
   (`EndAbandonedImage`), the CPU comes back to process 1 if a run left it
   in another, and the debugger forgets the old image's breakpoints.
2. **Activates in kernel mode.** The activation writes the image into
   pages a user-mode program could not write (the header, before the
   sections' protection is set), so the machine switches to kernel mode and
   its stack for it, and back afterward.
3. **Writes the console's stubs**, the first time (`EnsureShims`; section
   10.5), for the console's own programs and the libraries govax stands
   for.
4. **Activates the image** (`ImageProcess.ActivateImage`), below.
5. **Builds the IMAGE$INIT driver** (`buildDriver`), below.
6. **Calls the driver**, under the debugger if the image was linked
   `/DEBUG` or RUN said `/DEBUG`, and otherwise directly.

**Finding the image.** The main image is found by the rules MACRO and LINK
use (`rms.Session.Locate`): a VMS file specification, or a bare name while
the default directory is on a volume, is a volume file with the default
type `.EXE`; anything else, or a name with `/HOST`, is a host file, looked
for through the resolver. A shareable image is found by the image
activator's rules (`machine.ImageLocator` over `rms.ImageLocator`,
`rms/shareable.go`), in this order:

1. If govax stands for the image, one of VMS's run-time libraries it
   has no image of (FORRTL, VAXCRTL, BASRTL, and the rest:
   `machine.Emulated`), it has no file, and its routines are the
   console's stubs, unless a logical name of the image's name is defined.
   LIBRTL, MTHRTL, and govax's other library images are files in
   `SYS$SHARE`, found by the next rule.
2. `$PARSE`'s rules on the name with the default `SYS$SHARE:.EXE`, each
   element of a search list in turn.
3. A host file: in the host library directory (`vax.library`), then as
   given.
4. An image built into govax: `FTNRTL.EXE` or `PLIGRTL.EXE`.

So `DEFINE LIBRTL dua1:[mylib]librtl.exe` runs a program on another
LIBRTL, one rebuilt with a routine in VAX code, say, and a user's own
`FTNRTL.EXE` on SYS$SHARE comes before the built-in one. An image found nowhere is `ACTIMAGE` and `IMAGEFNF`; a run-time library
of VMS's that no shim stands for doesn't stop the activation, its routines
each a stub that signals NOTIMPL (section 10.5).

**Loading it.** With paging off, the *copying loader* (`loadImage`,
`machine/image.go`) reads the whole file, copies its header into P0 just
above the high-water mark to read it, and then copies each section to its
place (`loadSection`), demand-zero sections as pages of zeros, moving P0's
high-water mark past them. With paging on, the *mapping loader* decodes the
header in Go and maps each section (section 6.10). Either way the image
then gets an *image control block*, an `ICB`, with its base, its end, its
sections, and its transfer addresses: up to three, of which the first is
`SYS$IMGSTA` in P1 for an image linked with traceback, and the main
routine is the first that's in P0 (`mainTransferAddress`). The main image's
is defined as the console symbol `MAIN`. `finishLoad` reads the image's
ident and GSMATCH, its debug symbol table (for the debugger and the
traceback), and, if the image has a fixup section, its list of shareable
images, each of which is loaded the same way, from the list's end.

A shareable image the link placed at a fixed address goes there; others
go at P0's high-water mark (`imageBase`, `machine/activate.go`). Each is
checked against the GSMATCH its caller was linked with (`identMatches`), a
mismatch being `SHRIDMISMAT`.

**Fixing it up.** Once every image is loaded, `imageFixup` resolves each
image's fixups: each G^ cell, which the linker left holding an offset into
a shareable image, gets an address, the image's base plus the offset if
it's loaded (a library image's vector entry, for LIBRTL), the console's
stub `SHIM$image_offset` if govax stands for the image, or a NOTIMPL
stub; and each `.ADDRESS` cell is rebased by its image's base. Only
then does each section get its protection (`setImageProtection`), as VMS's
image activator changes a section's protection after its fixups, and the
process's `JPI$_IMAGNAME` become the image's file.

**The driver.** RUN doesn't call the main routine itself, but a small
procedure it writes at `CONSOLE$SCRATCH+8`, the IMAGE$INIT driver (section
10.8). For `HELLO.EXE`, a MACRO program linked with traceback,
`EXAMINE/INSTRUCTION` showed:

```text
80026008:       0000
8002600A:       MOVL     I^#80029714,(FP)
80026011:       CALLS    I^#00000000,@#HELLO
8002601C:       PUSHL    R0
8002601E:       CALLS    I^#00000001,@#SYS$EXIT
80026029:       RET
```

The first word is the entry mask, which saves no registers. The `MOVL`
puts the traceback handler, `EXE$TRACEBACK`, a shim stub, in the driver's
frame, where VMS's `SYS$IMGSTA` puts it for an image linked with traceback
(section 10.7). With `/INIT` in effect, as it is unless RUN's `/NOINIT`
turns it off, an image's transfer address in P0 before its last (its main
routine) is `LIB$INITIALIZE`'s, which LINK puts there when the program lists
routines in the program section `LIB$INITIALIZE` (VAX/VMS Internals and Data
Structures, Figure 21-8; the VMS Run-Time Library manual's chapter 7). A
shareable image's is its *initialization list*, `IHA$L_INISHR`, which LINK
writes, with the header flag `IHD$V_INISHR`, when a shareable image lists
routines; its transfer addresses are never called (VMS's own LIBRTL.EXE has
one, a module's leftover, which nothing may call). The
driver calls each image's, the shareable images' first, with the
initialization argument list, `start` the address of its entry in a copy
of the image's list after the driver's code: a shareable image's with
`start` alone, a main image's with the main program's six arguments, as
VMS 7.1 calls them. `LIB$INITIALIZE` (govax's own module, `internal/bootdata/files/libinit.mar`,
which LINK takes when there is no STARLET.OLB) calls each listed routine,
then the list's next entry, the main routine, and returns its status, so a
main image with one isn't called again. Without one, the driver calls the
main routine itself. Then `$EXIT` with what it returned. For a process
made to hibernate (`PRC$M_HIBER`), the driver calls `$HIBER` before the
image, and after the first call adds the recall loop (`recallLoop`): a
failure status branches to the `$EXIT`; otherwise `$HIBER`, `CLRL R0`,
the main routine's call again, and back (7.10). A shareable image has no main routine, whatever its transfer addresses, and isn't run:
DCL's `NOTFR`, and what its activation made goes. `RUN/NOEXECUTE` stops
before the call.

**The call.** `Machine.Call` has the engine build a CALLS frame for the
driver on the current stack (`Engine.CallEntry`, `cpu/call.go`), with a
saved PC and FP of `FFFFDEAF`, the console's sentinel, so that the
driver's last RET, or `$EXIT`'s unwinding (section 10.8), ends the run
rather than returning anywhere. Since `EXE$INITIALIZE`, the processor is in
user mode, so the current stack is the user stack. At `HELLO`'s first
instruction, under the debugger, the stack held the two frames:

```text
7FDFFFD0:       00000000    HELLO's frame: no handler
7FDFFFD4:       20000000    the entry mask and PSW; bit 29 says CALLS
7FDFFFD8:       7FDFFFFC    saved AP
7FDFFFDC:       7FDFFFE8    saved FP: the driver's frame
7FDFFFE0:       8002601C    saved PC: in the driver
7FDFFFE4:       00000000    HELLO's argument count
7FDFFFE8:       80029714    the driver's frame: EXE$TRACEBACK
7FDFFFEC:       20000000
7FDFFFF0:       00000000    saved AP
7FDFFFF4:       FFFFDEAF    saved FP: the sentinel
7FDFFFF8:       FFFFDEAF    saved PC: the sentinel
7FDFFFFC:       00000000    the driver's argument count
```

The user stack starts at `UserStackTop`, `7FE00000`, so the driver's
argument count is its first longword. The run loop then runs until the
image ends, and `$STATUS` becomes its exit status.

**Other processes.** A process `$CREPRC` makes activates its image the same
way when it first runs (`ActivateCreatedImage`), into its own P0, with the
driver in an S0 pool page of its own rather than the console's scratch page,
and, for a process created to hibernate, a call of `$HIBER` before the main
routine (section 7.10).

**An image activated later.** A running program can activate a shareable
image itself: `LIB$FIND_IMAGE_SYMBOL` takes a file name and a symbol, and
returns the symbol's value in that image, activating the image first if
the program hasn't yet. The routine is a shim (`librtl/fis.go`); the
activation is the console's, reached through a hook the machine installs,
`System.FindImageSymbol` (`machine/imagesymbol.go`). It is RUN's
activation for one more image: `loadImage` at P0's high-water mark, past
whatever the program's heap has taken, with the images it needs that
aren't active yet, then `imageFixup` and `setImageProtection` for the new
ones, which join the process's image list, where SHOW IMAGES and the
debugger see them. The file is found by the shareable image rules above,
with the routine's `image-name` argument as the default file
specification in place of `SYS$SHARE:.EXE`. Each name is activated once:
the process keeps a table of the names it was given, uppercased, so a
second call only looks the symbol up, and a logical name for a file already
active activates a second copy, as VMS 7.1 does. The symbol's value comes
from the image's global symbol table, read with LINK's own reader
(`link.ReadShareableImage`): a relocatable symbol is the image's base plus
its offset, a constant its value, so LIBRTL's routine gives its entry in
LIBRTL's transfer vector, as on VMS. For an image govax stands for, the
value is where a `G^` reference to the routine resolves, its stub. Before
it returns, the routine calls each new image's initialization routine, as
RUN's driver calls a shareable image's, through a callback (section 10.6).

### 11.11 What's VMS's and what isn't

- **No boot path.** There's no boot ROM program, VMB, SYSBOOT, SYSINIT, or
  STARTUP process: a Go program builds the machine, and process 1 runs
  `STARTUP.COM` as its login procedure, with console commands that a VMS
  startup procedure doesn't have (`INIT/VAX`, `INITIALIZE/MEMORY`, `ASM`).
- **A microkernel, not an executive.** What VMS's executive does is Go;
  the microkernel is the SCB, a few handlers, and a few routines, assembled
  from source at every start.
- **The processor's initial state.** `INIT/VAX` leaves the PSL zero:
  kernel mode, IPL 0, not on the interrupt stack. The architecture's
  processor initialization sets `041F0000`, kernel mode on the interrupt
  stack at IPL 31. The microkernel's initialization doesn't depend on the
  difference, but the console's `GO` and `CALL` of code before it does.
- **The microkernel's pages are all URKW.** Its code is writable by kernel
  mode, where VMS's executive code is read-only.
- **SYSGEN parameters come from the configuration** (`vax.sysgen.*`),
  read when a `System` is made; there's no SYSGEN utility or parameter
  file.
- **The authorization file is JSON on the host**, not an indexed file on
  the system volume, and LOGINOUT is Go (section 7.15).
- **One system root.** `SYS$SYSROOT`, `SYS$COMMON`, and `SYS$SPECIFIC` are
  the same root, `[SYSTEM.]`.
- **Installed images aren't shared.** INSTALL keeps a known file list,
  whose privileges count, but a shareable image is mapped privately into
  each process that uses it, never shared as global sections.
- **The run-time libraries are govax's own images.** Their vectors are
  VMS's, but most routines behind them are Go, reached by XFC (10.5), so
  they run only on govax. A logical name may name another image, VMS's
  own among them.
- **The system volume's refresh**, which keeps a user's changes while
  bringing govax's files up to date, is govax's own.
- **The copying loader** (paging off) writes an image's header into P0
  while it reads it; VMS reads it into a buffer of its own.
- **Initialization routines.** `LIB$INITIALIZE` is govax's own module,
  laid out differently from VMS's, so the init coroutine its routines get
  is at another offset. A main image's routines get no CLI coroutine,
  image header, or image file information: 0 for each.
- **A library govax stands for has no transfer vector in memory** unless
  the link placed the image (FORRTL, VAXCRTL, and the others it has no
  image of). `LIB$FIND_IMAGE_SYMBOL` gives such a routine's stub, so the
  distance between two of its routines isn't VMS's.

## 12. A map of the source

Section 2 listed the packages a layer at a time. This section is the
other way in: for each subject of sections 4 to 11, the files to open
first, in the order they're best read; then the tests that hold each
subject to the VAX or to VMS; then a few ways to watch the machine work.
Paths are under `internal/` unless they say otherwise, and `ods2/...` is
the separate `github.com/tucats/ods2` module.

Every package has a `doc.go` that says what the package is for and how
its files divide the work. It's the place to start in a package this map
doesn't cover.

### 12.1 By subject

**The instruction set** (section 4).

| File | What to read it for |
| --- | --- |
| `cpu/gen/operands.go`, `cpu/instructions_table.go` | the table: each opcode's name, operands, access kinds, and data types (generated; don't edit the table by hand) |
| `cpu/engine.go` | `Engine`, `NewEngine`, and `Step`: what happens between two instructions and in one |
| `cpu/decode.go`, `cpu/operand.go`, `cpu/operandaccess.go` | operand specifiers, and the `Operand` an instruction reads and writes through |
| `cpu/dispatch.go` | `Handler`, and how each file registers its instructions' handlers |
| `cpu/condcodes.go` | N, Z, V, and C |
| `cpu/mov.go`, `cpu/integermath.go`, `cpu/branch.go`, `cpu/call.go`, ... | the instructions, a family to a file; `call.go` is CALLS, CALLG, RET, and REI |
| `cpu/fpu.go`, `vaxfloat/` | the floating instructions and the formats beneath them |
| `cpu/decimal.go`, `cpu/decimalmath.go`, `cpu/editpc.go` | packed decimal |
| `registers/operandlog.go` | the operand log, which puts registers back when an instruction faults |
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
| `vm/translate.go` | a virtual address made physical, step by step, and the faults on the way |
| `vm/tb.go`, `vm/fetch.go` | the translation buffer and the instruction-fetch window |
| `vm/space.go` | another process's address space, reached without a context switch |
| `vm/pager.go`, `vm/frames.go` | the pager hook and the frame allocator: the two seams to VMS |
| `machine/vminit.go` | INITIALIZE/MEMORY's layout of S0, P0, and P1 |
| `corevms/addrspace.go`, `corevms/stacks.go`, `corevms/p1vector.go` | a process's address space, its mode stacks, and the P1 vector shared by all |
| `corevms/filesec.go` | file sections, and `PageIn`, the pager every fault reaches |

**VMS paging** (section 6).

| File | What to read it for |
| --- | --- |
| `paging/doc.go`, `paging/database.go`, `paging/list.go` | the PFN database and its free and modified lists |
| `paging/workingset.go` | one process's working set list and its replacement |
| `corevms/frames.go`, `corevms/workingset.go` | frames claimed with their owners; a fault, an eviction, a soft fault |
| `corevms/mpw.go`, `corevms/reclaim.go` | the modified page writer and the reclaimer |
| `paging/pagefile.go`, `corevms/pagefile.go`, `rms/pagefile.go` | the page file's block map, its use, and the file itself |
| `corevms/pgflquota.go` | PGFLQUOTA |
| `corevms/globalpages.go`, `corevms/gblsec.go` | global sections and their pages |
| `corevms/cluster.go` | read clustering |
| `machine/imagemap.go`, `corevms/imagesec.go`, `corevms/pagesource.go` | an image activated by mapping |
| `corevms/regions.go`, `corevms/tablearea.go`, `corevms/userstack.go` | created address space, the table area, and the user stack |
| `machine/sysgen.go`, `corevms/sysgen.go` | the `vax.sysgen.*` settings |

**Processes** (section 7).

| File | What to read it for |
| --- | --- |
| `corevms/system.go`, `corevms/environment.go`, `corevms/process.go`, `corevms/job.go` | what's shared, what's one process's, and the job |
| `corevms/proctable.go` | the process table and PIDs |
| `sched/` | VMS's scheduling rules in plain Go |
| `cpu/schedule.go`, `corevms/schedule.go` | the engine's hook and `switchTo`, where the CPU changes process |
| `corevms/waits.go`, `corevms/idle.go` | waiting, event reporting, and what happens with nothing to run |
| `cpu/ast.go`, `corevms/ast.go` | ASTs, the engine's half and VMS's |
| `corevms/eventflags.go`, `corevms/hibernate.go`, `corevms/suspend.go`, `corevms/timers.go` | event flags, hibernation, suspension, and timers |
| `corevms/mailbox.go`, `lck/`, `corevms/enq.go` | mailboxes and the lock manager |
| `corevms/creprc.go`, `corevms/startup.go`, `corevms/delete.go`, `corevms/termmsg.go` | a process made, started, and deleted |
| `corevms/spawn.go`, `corevms/cliprocess.go` | subprocesses, and processes that run DCL |
| `uaf/`, `corevms/authorization.go`, `corevms/login.go`, `dclshell/dcllogin.go`, `dclshell/dclloginproc.go`, `dclshell/loginpassword.go` | accounts, the authorization file, and a login, with its home, its password's expiry, and login procedures |
| `authorize/`, `dclshell/authorize.go` | AUTHORIZE |
| `jobqueue/`, `corevms/queues.go`, `corevms/queueops.go`, `corevms/jobops.go`, `security/queue.go` | the queue database, the queue manager, and queue protection |
| `corevms/batch.go`, `corevms/sndjbc.go`, `corevms/getqui.go`, `dclshell/dclbatch.go`, `dclshell/dclsync.go` | batch jobs started and ended, `$SNDJBC`, `$GETQUI`, DCL in a batch job, SYNCHRONIZE |
| `corevms/terminal.go`, `corevms/lend.go` | the shared terminal, and lending the CPU while DCL waits |
| `cpu/attention.go`, `corevms/ctrlast.go` | Ctrl/C and Ctrl/Y |

**I/O** (section 8).

| File | What to read it for |
| --- | --- |
| `io/device.go`, `corevms/devices.go` | the device table, and channels |
| `corevms/qio.go` | `$QIO`: the request, its driver, and its completion |
| `corevms/ttdriver.go`, `corevms/mbxdriver.go`, `corevms/nulldriver.go`, `corevms/diskdriver.go` | the drivers |
| `corevms/driven.go`, `corevms/outq.go`, `corevms/termchars.go`, `ttline/` | driven terminals: the active read, the output queue, the characteristics obeyed, and the line editor |
| `corevms/iocount.go` | the I/O counts |
| `cpu/xfc.go`, `machine/services.go` | the console's own XFCs |
| `lnm/ppf.go`, `rms/ppf.go`, `rms/ppfaccess.go`, `corevms/ppfstart.go` | process-permanent files |

**RMS and ODS-2** (section 9).

| File | What to read it for |
| --- | --- |
| `ods2/volume/volume.go`, `ods2/ondisk/` | a mounted volume, and the structures on the disk |
| `ods2/volume/access.go`, `ods2/volume/file.go` | an open file and its sharing counts |
| `rms/mount.go`, `rms/session.go`, `rms/context.go` | the mount table, a session, and what a service is given |
| `corevms/rms.go` | the services' connection from the vector to `rms` |
| `rms/fab.go`, `rms/rab.go`, `rms/nam.go`, `rms/xab.go` | the control blocks in VAX memory |
| `rms/name.go`, `rms/parse.go`, `rms/search.go`, `lnm/filespec.go` | names, logical names, `$PARSE`, and `$SEARCH` |
| `rms/open.go`, `rms/create.go`, `rms/close.go`, `rms/ifi.go` | opening and closing, and the open-file table |
| `rms/stream.go`, `rms/get.go`, `rms/put.go`, `rms/recordops.go` | records |
| `rms/relative.go`, `rms/indexed.go`, `rms/indexedrecords.go`, `isam/` | relative and indexed files |
| `rms/sharing.go`, `rms/recordlock.go` | sharing a file, and record locks |
| `rms/blockio.go`, `rms/ufo.go`, `rms/acp.go` | block I/O, user file open, and the ACP's file operations |
| `rms/location.go`, `rms/hostfile.go` | where a name points, host or volume |
| `security/check.go`, `security/acl.go`, `security/acetext.go`, `security/acledit.go` | the protection rule, ACEs, their text, and editing an ACL |
| `rms/access.go`, `rms/utilaccess.go`, `rms/secobject.go` | which access each operation needs, and a file as the security services see it |
| `corevms/chkpro.go`, `corevms/getsecurity.go`, `securertl/` | the security services |

**From VAX code to Go** (section 10).

| File | What to read it for |
| --- | --- |
| `cpu/xfc.go`, `cpu/services.go` | XFC, its selectors, and the interface it calls |
| `vmsdef/p1vector.go` | the system service vector |
| `machine/services.go`, `corevms/enginehooks.go` | the machine's and the process's halves of the engine's hooks |
| `corevms/service.go` | `ServiceTable`, `SystemService`, and the dispatch's steps |
| `corevms/vmstime.go` | `$GETTIM`, a short service to read whole |
| `corevms/changemode.go` | `$DCLCMH` and failure exceptions |
| `corevms/callback.go` | calling VAX code from Go |
| `corevms/shim.go`, `corevms/shimlink.go`, `machine/shim.go` | the shims and the console's stubs |
| `rtlimage/src/rtlshim.mar`, `rtlimage/src/lib_vector.mar`, `rtlimage/src/lib_shims.mar` | the library images' macros, and LIBRTL's transfer vector and stubs |
| `corevms/rtlkey.go`, `machine/rtlkeys.go` | a library image's keys and the routines bound to them |
| `librtl/routines.go`, `mthrtl/routines.go`, `lbrrtl/` | the run-time libraries' tables |
| `ftnrtl/mar/`, `plirtl/mar/` | FTNRTL and PLIGRTL, libraries in VAX code |
| `corevms/condition.go`, `corevms/signal.go`, `corevms/unwind.go` | conditions: the search, signals, unwinds |
| `corevms/traceback.go`, `corevms/excmsg.go`, `corevms/msgout.go` | traceback, the catch-all's dump, and where messages go |
| `corevms/exit.go` | `$EXIT`, exit handlers, and rundown |

**Starting the system** (section 11).

| File | What to read it for |
| --- | --- |
| `cmd/govax/main.go`, `cmd/govax/grammar.go` | the program, its options, and its subcommands |
| `console/console.go`, `console/startup.go` | the console made, and STARTUP.COM run |
| `sysvol/`, `dclcmd/sysvolume.go` | the system volume: what it holds, how it's mounted and refreshed |
| `bootdata/files/startup.com` | STARTUP.COM |
| `machine/init_vax.go`, `machine/vminit.go` | `INIT/VAX` and `INITIALIZE/MEMORY` |
| `bootdata/files/kernel.asm`, `machine/asm.go` | the microkernel, and ASM into live memory |
| `machine/run.go`, `machine/activate.go`, `machine/shareable.go`, `machine/image.go` | RUN, the image activator, and the copying loader |

### 12.2 The tests that hold it to the VAX and to VMS

Each package's unit tests sit beside its files. The tests that compare
govax with a real VAX running VMS are mostly in `console`'s tests, since
they need the whole machine; each reads a program and VMS's own output
from a directory under `testdata/`, whose `README.md` says how the run
on VMS was made.

| Subject | Test | `testdata/` |
| --- | --- | --- |
| every opcode has a handler | `TestEveryInstructionImplemented` (`cpu`) | |
| the instructions' results | `TestInsn35Oracle` | `insn35` |
| LIBRTL's instruction routines | `TestLib53Oracle` | `lib53` |
| processes, mailboxes, and the scheduler | `TestMilestone` and its variants | `mp` |
| working sets, the page file, sections, activation, address space | `TestPG63Oracle` to `TestPG67Oracle` | `pg63` to `pg67` |
| RMS's names and `$SEARCH` | `TestRMS3Oracle` | `mar/rms3` |
| relative files | `TestFor81RMSOracle` | `for81` |
| indexed files | `TestIdx88Oracle` | `idx88` |
| concealed and rooted names | `TestLnm91ServicesOracle` | `lnm91` |
| process-permanent files | `TestPPF71Oracle` | `ppf71` |
| conditions and traceback | `TestTB70Oracle` | `tb70` |
| the trace trap | `TestTrace73Oracle` | `trace73` |
| the system names | `TestSystemNames` | |
| a service's argument list out of reach | `TestServiceArgumentListOutOfReach` | |
| ill-formed RMS calls | `TestRMSIllFormedCalls` (`corevms`) | |

A difference from VMS that a test has found and govax keeps on purpose
is listed in the test, beside the comparison, with the reason; the
departures this document notes in each section's last part are the same
ones.

### 12.3 Watching it run

Reading the source goes faster beside a running machine. A few ways to
watch one:

- **`SET DEBUG SERVICES`** at the console traces each system service a
  program calls, with its arguments and status (not the shims), and
  **`SET DEBUG EXCEPTIONS`** each exception and signal and the handlers
  the condition search calls (section 10.3).
- **`SET DEBUG RMS`** traces RMS's services on a file.
- **`RUN/DEBUG`** stops a program at its first instruction under the
  debugger, where `EXAMINE/INSTRUCTION`, `STEP`, `SHOW CALLS`, and
  `SHOW REGISTERS` show the VAX's side of everything here.
- **`SHOW MEMORY`**, **`SHOW SYSTEM`**, and **`SHOW PROCESS`** report the
  frames, the page file, and the processes (sections 6 and 7).
- **`govax --stats`** prints the instruction, interrupt, and memory
  counts and, with paging on, the paging statistics when it ends; **`govax --cpu-profile FILE`**
  writes a Go CPU profile of a run.
- **A test** is often the shortest way into a mechanism: each `doc.go`
  and most files name the tests that exercise them, and `go test -run`
  with `-v` runs one alone.

### 12.4 Asking VMS: probes

When neither a manual nor an earlier run settles how VMS behaves, a
*probe* asks it: cases run on a real VMS (OpenVMS V7.1 on the simh VAX),
VMS's output kept in the repository, and an oracle test (12.2) that runs
the same cases on govax and compares. A probe is a directory under
`testdata/`, named for its subject (`testdata/exit175`,
`testdata/run174`), holding:

- `NAME.probe`, which says what the probe sends to VMS, which scripts it
  runs there, and what it brings back;
- its scripts, govax's terminal scripts (`termscript`, described in
  `SCRIPTING.md`), with VMS's capture of them under `vax/`, and the
  files brought back beside it;
- the programs it runs, in MACRO-32 (the VAX has MACRO and LINK but no
  compilers), and a DCL procedure that builds them there;
- a `README.md`: what the probe asks, how it was run, what the run
  changes on the VAX, what VMS answered, and which test replays it.

`govax probe DIR` runs one through a *connection*, a file of the same
language that says how to reach a VMS and leave it: start simh, boot,
and shut down (`simh.connection`, copied and changed for a developer's
machine), telnet to a VAX, or hand the keyboard to the person running
it (`manual`). The connection also says how files travel. Through a
container exchange govax builds an ODS-2 volume with the files sent, in
a directory named for the probe, through `internal/rms` and
`internal/exchange`; the connection attaches it (simh's configuration
file, given its host path), the probe mounts it and makes its directory
the default, and once simh has stopped govax copies the fetched files
off the volume and deletes it. Through a typed exchange the files are
typed into CREATE and back by TYPE, over any terminal. The run is one
flat list of statements, the connection's CONNECT, the probe's own
steps (the mount, the directory, the scripts, and their undoing),
and DISCONNECT, which `govax probe --check --expand` prints before
anything runs. Passwords are asked once, at the start, and held
encrypted in memory only (`internal/credential`).

A probe's script runs at govax as it does at VMS, since `SYNC` means
"this step is over" at both: at govax, when DCL reads the terminal; at
VMS, when DCL's prompt arrives. An oracle can therefore run the very
probe at govax, through govax's built-in `govax` connection
(multitest's `RunProbe`), and compare the two captures case by case
(`termscript.ReadRecord` gives either as its cases and, in each, what
came back after each command typed). `testdata/exit175`'s oracle,
`TestExit175Oracle`, is the model: it runs the probe at govax twice,
once as it stands and once with VMS's own image of its program sent in
its place, and compares each case's output with VMS's.

A wait that VMS doesn't meet is a finding, not a disaster: with `SET
FAILURE CONTINUE` the case is marked failed and the script goes on, a
`RECOVER` block puts VMS back in a known state, and when no one wrote
one, the keyboard goes to the person running the probe, who puts things
right and presses Ctrl/\ to go on. Whatever happens, the probe's own
steps put the volume away and the connection shuts VMS down, so simh
is never killed with a disk mounted.

Older probes were typed by a Python driver, `testdata/tt143/ttprobe.py`,
now retired. Their records, `.raw` logs with `#### CASE` and `#### SEND`
marker lines, stay where they are, and `ReadRecord` reads them as it
reads a capture, so their oracles go on as before; their READMEs keep
how they were run. `tools/ttconvert` turns such a script into the
script language.
