// Package cpu implements the VAX processor: it fetches, decodes, and
// executes instructions, and delivers the exceptions, interrupts, and
// scheduling events that happen around them.
//
// The central type is [Engine]. It joins a register file
// (internal/registers) and a memory (internal/vm) to the instruction table,
// and its [Engine.Step] method runs exactly one instruction. The run loops
// that call Step belong to other packages: internal/machine for a program
// that the console runs, internal/dclshell for a system of many processes,
// and internal/debugger for a program under the debugger.
//
// The package knows nothing of VMS or of the console. When VAX code needs
// either, it executes the XFC instruction, which calls out to Go through the
// [SystemServices] interface. internal/machine implements that interface, and
// passes most of it to internal/corevms.
//
// # The VAX instruction format
//
// A VAX instruction is a run of bytes of variable length. It begins with an
// opcode, which is one byte, or two bytes if the first is FD, FE, or FF. After
// the opcode comes one operand specifier for each operand. The high four bits
// of a specifier are the addressing mode and the low four bits are a register.
// Some modes are followed by a displacement, an address, or a constant. For
// example, when R2 holds 1000 (hexadecimal), ADDL3 #5, 8(R2), R3 is decoded
// as follows:
//
//	C1  05  A2 08  53
//	|   |   |      +-- mode 5, register R3:        the register R3
//	|   |   +--------- mode A, register R2, +8:    memory at 00001008
//	|   +------------- modes 0-3, short literal:   the constant 5
//	+----------------- the opcode of ADDL3
//
// Any operand of almost any instruction can use any mode, so decoding is
// separate from execution. The function that adds two longwords does not know
// which modes the instruction used.
//
// The VAX Architecture Reference Manual describes the operands of each
// instruction by a format line, such as "ADDL3 add1.rl, add2.rl, sum.wl".
// After the dot, the first letter is the access (r read, w write, m modify, a
// address, v bit-field base, b branch displacement). The second letter is the
// data type (b, w, l, q, o for integers of 1 to 16 bytes, and f, d, g, h for
// the floating formats). [AccessKind] and [DataType] are these two letters.
//
// # The instruction table
//
// The table holds one [Instruction] for each opcode: its name, the number of
// operands, and the access, data type, and size of each one. It is generated
// into instructions_table.go by the command in the gen directory, whose
// documentation explains how to change it. [Instructions] returns the table to
// other packages. The assembler (internal/asm) and the disassembler
// (internal/disasm) use the same table, so all three agree about operands.
//
// The table holds data only. The behavior of an instruction is a [Handler], a
// Go function that the init function of a source file registers with
// [Table.SetHandler]. An opcode without a handler takes the
// reserved-instruction fault. TestEveryInstructionImplemented checks that only
// the reserved opcodes and the prefix bytes have none.
//
// # One step
//
// Step does its work in the following order, which the architecture mostly
// dictates:
//
//  1. It checks the instruction and time limits of the run (limits.go), and
//     whether Ctrl/C or Ctrl/Y was typed (attention.go).
//  2. It advances the clock (clock.go, interrupt.go).
//  3. It delivers a pending interrupt (interrupt.go).
//  4. It calls the scheduler, if the current process has used its share of
//     instructions (schedule.go).
//  5. It delivers a pending AST, the VMS name for a call that a process
//     receives between two instructions (ast.go).
//  6. It takes the trace fault, if the last instruction was traced (trace.go).
//  7. It decodes the instruction into a [Decoded] (decode.go, operand.go),
//     and moves PC past it.
//  8. It calls the handler, and then checks for an integer overflow trap
//     (inttrap.go).
//
// Decoding resolves each specifier to an [Operand]: a register, a memory
// address, or an immediate value. A handler reads and writes operands through
// [Operand.Load] and [Operand.Store], which handle the sizes. A typical handler
// loads its operands, computes, sets the condition codes, and stores the
// result.
//
// # Condition codes
//
// Most instructions set four bits of the processor status longword (PSL): N
// (negative), Z (zero), V (overflow), and C (carry). The conditional branches
// test them. The exact rule differs from one instruction to another, and the
// manual states it for each. The helpers in condcodes.go cover the common
// cases for every operand size. Some instructions leave C unchanged, which is
// easy to miss.
//
// # Exceptions
//
// A handler or the decoder that cannot finish an instruction returns a
// [Fault], which holds an exception code and its parameters. An error from
// internal/vm, such as a translation failure, is converted to a Fault. The
// Trap field separates two kinds of exception:
//
//   - A fault means that the instruction has not happened. The saved PC
//     addresses the instruction itself, so that it runs again when the
//     exception handler returns. Step restores the condition codes and the
//     registers that autoincrement and autodecrement changed.
//   - A trap means that the instruction has finished. Its results are stored,
//     and the saved PC addresses the next instruction.
//
// [Engine.HandleFault] delivers the exception as the processor does. It reads
// the address of the VAX routine that handles the exception from the System
// Control Block (SCB), an array of vectors in physical memory that the code
// indexes. It then switches to the stack that the vector selects, pushes the
// PSL, the PC, and the parameters, and jumps to the routine.
//
// The vector value FFFFFFFF is a govax convention for "no VAX code handles
// this". The exception then goes to an [ExceptionDispatcher], through which
// internal/corevms starts the VMS search for a condition handler. If no
// dispatcher accepts it, Step returns a [ConsoleHandlerFault] to the run loop.
//
// The CHMK, CHME, CHMS, and CHMU instructions, which enter a more privileged
// access mode, are exceptions too (changemode.go). REI returns from any
// exception (call.go). Because user code can execute REI, reiAllows refuses a
// PSL that would increase the privilege of the caller. That check is part of
// the protection of the system.
//
// # The XFC instruction
//
// XFC (opcode FC) is reserved by the architecture for customers, and govax uses
// it as the door from VAX code into Go (xfc.go). The byte after the opcode is a
// selector. The selectors fall into the following groups:
//
//	7A              call a system service, named by the address of its vector
//	7D, 05          run a shim, a library routine written in Go, by its code
//	06, 07          run a routine of a run-time library image, by its key
//	01, 02, 03, 04  console: write a byte, read a byte, run a command, write a
//	                string
//	78, 7B, 7C      end govax, halt silently, halt
//	7E, 7F          translate a virtual address, for writing or for reading
//
// In the second and third rows, the first selector serves a routine that is
// called with CALLS, and the second serves one that is called with JSB.
//
// A service can answer in ways other than a status in R0. [ErrServiceWait]
// leaves PC at the XFC, so the service is called again at the next step, which
// is how a process waits. A [ServiceCall] asks the engine to call a VAX
// procedure first (exit.go). [ErrImageExit] ends the running image.
//
// Any program can execute XFC in user mode, so every selector is a security
// boundary. In a multiuser system, the services report
// [ConsoleGuard].ConsoleClosed as true, and the following rules apply:
//
//   - Selector 03, which runs a console command, is refused in every mode.
//   - The other console selectors, the two halts, and the two translations are
//     refused outside kernel mode. Selector 78 is refused there in any system.
//   - CHMK and CHME return the VMS status SS$_ILLSER, because the only code
//     behind those vectors is the dispatcher of the single-user console.
//
// The system services check their own callers, in internal/corevms. Findings
// S1-1 to S1-5 and S1-12 in docs/SECURITY.md give the reasons for these rules.
//
// # Clocks and time
//
// The engine keeps time in one of two modes, which the configuration key
// vax.hardware.clock selects:
//
//   - In quantum mode, time is a count of instructions. Every quantum of
//     instructions is one emulated millisecond, so timers expire at the same
//     instruction in every run. Tests depend on this.
//   - In hardware-clock mode, time is the clock of the host. Step reads that
//     clock only once in 1,024 instructions, because a read costs more than
//     most instructions.
//
// [Engine.SystemTime] is the time that programs see. [Engine.BusyTime] is a
// separate meter, from which VMS CPU time is charged (busy.go). It advances
// only while instructions run. In hardware-clock mode it is a stopwatch that
// [Engine.BeginRun] starts and [Engine.EndRun] stops.
//
// # Processes and scheduling
//
// The engine has one set of registers, and many processes take turns using
// them. The [Scheduler] interface is the hook through which internal/corevms
// decides whose turn it is. Schedule returns the number of instructions that
// can run before its next call. Until then the hook costs a decrement and a
// comparison for each instruction. [Engine.RequestReschedule] makes the call
// happen at the next instruction. To switch processes, the scheduler calls
// [Engine.SaveContext] and [Engine.LoadContext] (context.go), which use the
// hardware process control block of the VAX, as the SVPCTX and LDPCTX
// instructions do.
//
// # Files
//
// The files fall into the following groups:
//
//   - The engine: engine.go, decode.go, operand.go, operandaccess.go,
//     dispatch.go, instruction.go, limits.go.
//   - Events and exceptions: exception.go, handlefault.go, interrupt.go,
//     inttrap.go, trace.go, ast.go, attention.go, faultbreak.go,
//     faulthistory.go.
//   - The interfaces to the rest of govax: services.go, xfc.go, exit.go,
//     schedule.go, context.go, idle.go.
//   - Time: clock.go, systime.go, busy.go.
//   - Integer and control instructions, one file for each family: mov.go,
//     integermath.go, cmp.go, branch.go, loop.go, call.go, and similar names.
//   - Floating point: fpu.go, floatmath.go, cvtfloat.go, cmpfloat.go, emod.go,
//     poly.go. The arithmetic itself is in internal/vaxfloat.
//   - Packed decimal: decimal.go, decimalmath.go, decimalconvert.go, editpc.go.
//   - Strings, bit fields, and queues: movc.go, cmpc.go, locc.go, scanc.go,
//     matchc.go, movtc.go, crc.go, bitfield.go, bitbranch.go, queue.go.
//   - Privileged registers: procreg.go.
//
// # Rules for maintainers
//
// Changes to the package must keep the following rules:
//
//   - Report a VAX exception by returning a [Fault], never by a Go panic or
//     another error. Any other error stops the run loop.
//   - A handler that faults must leave the registers as they were. Step undoes
//     only the changes that the operand specifiers made. A long instruction
//     therefore reads all its sources and computes its result before it writes
//     anything, because govax does not model the FPD bit, with which a real VAX
//     resumes such an instruction.
//   - Take the floating format of an operand from its data type, never from its
//     size. D_floating and G_floating are both 8 bytes.
//   - Read the bytes of an instruction through the Fetch methods of vm.Memory,
//     and data through the Load methods.
//   - Call vm.Memory.InvalidateProtection whenever the access mode changes.
//   - Pair every [Engine.BeginRun] with an [Engine.EndRun]. Put a wait on the
//     host inside a run under [Engine.PauseBusy], or the running process is
//     charged for it.
//   - An Engine belongs to one goroutine. Only [Engine.Attention],
//     [Engine.AttentionKey], and the other methods that are documented as safe
//     can be called from another one.
//   - Do not allocate memory in Step or in decoding. docs/PERFORMANCE.md
//     explains the measurements behind the present structure.
//
// # Adding an XFC selector
//
// To add a selector, take the following steps:
//
//  1. Define its constant and its case in emulXfcSelector (xfc.go).
//  2. Add a method to [SystemServices], and implement it in internal/machine or
//     internal/corevms.
//  3. Decide who may use it from user mode in a multiuser system, and add it to
//     consoleRefusal if the answer is not "everyone".
//  4. Add its XFC$ symbol to internal/asm/builtins.go, so that MACRO source can
//     name it.
//
// # Testing
//
// The unit tests check instructions against the descriptions in the manual, and
// TestInstructionTableMatchesManual checks the table. The oracle tests compare
// govax with a VAX that runs VMS. The main one for this package is
// TestInsn35Oracle in internal/console, which replays the cases in
// testdata/insn35. TestSecurity1XFCConsole and TestSecurity1CHMK in
// internal/multitest hold the security rules.
//
// # Further reading
//
// Sections 3.3 and 4 of docs/VAX-VMS-INTERNALS.md describe the engine and the
// instruction set at length, with the known differences from a real VAX.
// Suspected differences are recorded in docs/DEVIATIONS.md.
package cpu
