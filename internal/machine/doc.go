// Package machine implements the emulated VAX as its operator sees it. It joins
// the processor, its memory, and the VMS system services into one [Machine], loads
// programs into that machine, and runs them.
//
// The lower packages each supply one part. Package internal/cpu executes
// instructions, internal/vm translates addresses, and internal/corevms supplies
// processes and system services. This package creates those parts, connects them,
// and lays out memory for them. It also contains the image activator, the run
// loops, and the operations on which console and debugger commands are built.
//
// # Relationship to other packages
//
// Package internal/console embeds a Machine and gives it a command line. The
// machine does not import the console, DCL (internal/dclshell), or the debugger
// (internal/debugger). It reaches them in three ways:
//
//   - [Hooks] is a set of functions for what belongs to the console: the output, the
//     default directory, $STATUS, terminal input, and Ctrl/Y. The console replaces
//     them. [NewMachine] supplies simple ones, so a machine works, and can be
//     tested, without a console.
//   - [Debugger] is the interface to the machine debugger, which cmd/govax installs.
//     Without a debugger, [Machine.Execute] and [Machine.Call] run the program with
//     no breakpoints, and [Machine.Step] reports an error.
//   - [ProcessStepper] is the interface to the debugger sessions of individual
//     processes.
//
// In the other direction, the engine calls the machine through interfaces that
// internal/cpu declares, such as cpu.SystemServices and cpu.ConsoleGuard. The
// embedded corevms.EngineHooks passes system services, ASTs, and exceptions to the
// process that is running. The console functions of the XFC instruction are in
// services.go.
//
// # Life of a machine
//
// A machine becomes usable in stages, each of which a console command starts:
//
//  1. INIT ([Machine.Init]) allocates physical memory and creates the processor and
//     engine. Virtual memory is off.
//  2. INITIALIZE/MEMORY ([Machine.VMInit], called VMINIT in the code) clears memory,
//     builds the page tables, reserves the stacks for each access mode, and turns on
//     virtual memory. The configuration or a qualifier selects whether VMS paging is
//     on.
//  3. ASM assembles the microkernel, kernel.asm from internal/bootdata, into system
//     space. The microkernel contains the parts of the system that are VAX code.
//  4. RUN loads an image and calls it.
//
// STARTUP.COM performs the first three stages when govax starts. Each INIT and each
// VMINIT creates a new corevms.System and a new process 1. The device table, the
// mount table, and the logical names of process 1 are not part of the VAX address
// space, so they survive.
//
// The VAX divides its address space into regions. P0 holds the program and grows
// up from address 0. P1 holds the stack and grows down from 7FFFFFFF hexadecimal.
// S0 starts at 80000000 and is shared by all processes. VMINIT fills the start of
// S0 as follows, and vminit.go describes the layout in detail:
//
//	system service vector for VMS V1 images
//	system page table, then the P0 and P1 page tables of process 1
//	kernel, executive, supervisor, and interrupt stacks
//	scratch page, shim stubs, system control block (SCB), string pool
//	free pages, which programs and process creation use
//
// # Image activation
//
// An image is an executable file that LINK produced. Its header describes sections
// of pages, and names the shareable images (libraries) that it calls. Activation
// places the sections in P0, does the same for each library, and then fixes up the
// addresses by which the images refer to each other. Finally, a small generated
// procedure, IMAGE$INIT, calls the entry point of the main image.
//
// Two loaders exist. With paging off, image.go copies the sections into memory.
// With paging on, imagemap.go maps the sections to the open file, and the pager
// reads each page when a program first touches it. Test a change to one loader
// against the other.
//
// The run-time libraries (LIBRTL, MTHRTL, and the others that internal/rtlimage
// builds) are ordinary shareable images. Most of their entry points are stubs, whose
// XFC instruction passes a key to the engine. The key combines the number of the
// library with the offset of the entry point, and rtlkeys.go binds each key to a Go
// routine. Two other kinds of stub are written into S0:
//
//   - shim.go writes a stub for each routine of [ShimTable]. The microkernel and
//     programs that the console assembles use these.
//   - unresolved.go writes a stub for each library routine that govax does not
//     implement. A program that calls one receives a NOTIMPL message, and a program
//     that only names one runs normally.
//
// # Running programs
//
// A run loop calls [Machine.BeginStep] and then [Machine.StepMachine] for each
// instruction. BeginStep lets the scheduler change processes, and StepMachine
// executes one instruction of the process that is running. The loops are RunPlain
// here, the machine debugger, and the system loop of internal/dclshell. When a run
// stops, [Machine.ReportStop] separates an expected end, such as HALT or Ctrl/C,
// from a failure.
//
// # Code organization
//
// The files fall into the following groups:
//
//   - machine.go, services.go, init_vax.go, vminit.go, and login.go create the
//     machine and its first process.
//   - image*.go, activate.go, shareable.go, shared.go, and the legacy*.go files
//     (images from VMS V1) activate images. The state for each process is an
//     [ImageProcess], in images.go.
//   - run.go and execute.go run programs.
//   - symbols.go, expr.go, exam.go, disasm.go, show.go, and set.go contain the
//     symbol table, the expression evaluator, and the operations of EXAMINE,
//     DEPOSIT, SHOW, and SET.
//   - asm.go contains the assembler session of the ASM command.
//   - debugger.go, debughooks.go, processdebug.go, the dbg*.go files, scope.go, and
//     source.go support the debugger. The exported names that only the debugger
//     needs are collected in export.go.
//   - sysgen.go and procsettings.go read the configuration keys for system
//     parameters and process limits.
//
// # Rules for maintainers
//
// The following rules apply to changes:
//
//   - Every BeginRun of the engine needs its EndRun, because CPU time is measured
//     between them. Wrap a wait for the host inside a run in PauseBusy, so that no
//     process is charged for it.
//   - In a multiuser system, only the operator may use the console functions of XFC.
//     [Machine.ConsoleClosed] reports that state. Consider docs/SECURITY.md before
//     you add a function that a VAX program can reach.
//   - Do not keep a pointer to the engine, the memory, or process 1 across a command,
//     because INIT and VMINIT replace them. Read the fields of the Machine each time.
//   - To add a routine to a run-time library, add it to the table of its own package,
//     such as internal/librtl. ShimTable joins those tables.
//
// # Testing
//
// The tests in this package use a Machine with no console. Tests that need DCL, the
// microkernel, or a system volume are in internal/console.
//
// # Further reading
//
// See docs/VAX-VMS-INTERNALS.md for the whole system, docs/MODE-STACKS.md for the
// stacks, and docs/planning/PHASE-175 - RTL images.md for the run-time libraries.
package machine
