// Package registers defines the register state of a VAX processor: the general
// registers, the privileged registers, and the processor status longword.
//
// The state is one struct, [CPU]. The package has no global state, so a test
// can create as many processors as it needs with [New]. A CPU holds state only.
// It executes nothing and has no memory. internal/cpu runs instructions on it,
// internal/vm reads it to translate addresses, and the console, the debugger,
// and the VMS services examine and change it.
//
// # General registers
//
// A VAX has sixteen 32-bit general registers. Programs use R0 to R11 freely,
// and by convention R0 returns the result of a call. The last four have special
// uses and names, which are constants of type [Reg]:
//
//	AP  R12  argument pointer: the argument list of the current procedure
//	FP  R13  frame pointer: the call frame of the current procedure
//	SP  R14  stack pointer
//	PC  R15  program counter: the address of the next instruction
//
// The names are aliases. AP and R12 are the same register.
//
// [CPU.GPR] and [CPU.SetGPR] read and write a general register. The register
// file also has room for the indexes from R16 to MaxReg, which the architecture
// does not define.
//
// # Privileged registers
//
// The operating system controls the processor through the privileged registers,
// which the MTPR and MFPR instructions reach by number. They include the
// addresses and lengths of the page tables (P0BR, P0LR, P1BR, P1LR, SBR, SLR),
// the switch for memory mapping (MAPEN), the addresses of the control blocks
// for the current process (PCBB) and for exceptions (SCBB), the interrupt level
// (IPL), and the clocks.
//
// [CPU.PR] and [CPU.SetPR] read and write the stored value and do nothing
// else. The effects of a write, such as emptying the translation buffer, and
// the checks on who can write are in internal/cpu (procreg.go).
//
// Five privileged registers hold stack pointers: KSP, ESP, SSP, and USP for the
// access modes, and ISP for interrupts. While the processor runs in a mode, the
// stack pointer of that mode is in SP, and its privileged register holds an old
// value. The two are exchanged only when the mode changes. Code that needs the
// stack pointer of the current mode must read SP.
//
// # The processor status longword
//
// [PSL] is a uint32 with methods for its fields. The low bits belong to the
// running program, and the high bits to the operating system:
//
//   - N, Z, V, and C are the condition codes, which most instructions set and
//     conditional branches test.
//   - T, IV, FU, and DV enable the trace fault and the arithmetic exceptions
//     for integer overflow, floating underflow, and decimal overflow.
//   - IPL is the interrupt priority level. An interrupt waits until its own
//     level is higher.
//   - CurMod and PrvMod are the current and previous access modes, and IS is
//     set while the processor uses the interrupt stack.
//   - TP, FPD, and CM record a pending trace, a partly done instruction, and
//     compatibility mode.
//
// An [AccessMode] is a privilege level. Kernel (0) is the most privileged,
// followed by Executive, Supervisor, and User (3). A smaller number means more
// privilege, so comparisons read in the opposite direction from the words.
//
// [CPU.PSL] returns a copy. To change a field, change the copy and store it:
//
//	psl := c.PSL()
//	psl.SetZ(true)
//	c.SetPSL(psl)
//
// # The operand log
//
// Decoding an operand such as (R1)+ changes a register before the instruction
// executes. If the instruction then faults, it must appear not to have
// happened. The CPU therefore keeps a small log (operandlog.go). The decoder
// calls [CPU.BeginOperands] for each instruction and [CPU.NoteOperandRegister]
// before each change, and [CPU.RestoreOperandRegisters] undoes the changes. New
// code that changes a register while it decodes an operand must log the change
// first.
//
// # Debug flags
//
// [DebugFlags] selects the trace output that SET DEBUG controls. The flags are
// here, although they are not VAX state, because nearly every layer already
// receives a CPU. A trace statement tests [CPU.DebugEnabled] and writes to
// [CPU.DebugWriter], which is never nil. The configuration keys that set the
// flags at startup are listed in debugConfig (internal/cpu/engine.go).
//
// # Concurrency
//
// A CPU has no locks. It belongs to the goroutine that runs its engine.
//
// # Further reading
//
// Section 3.1 of docs/VAX-VMS-INTERNALS.md describes the state of the
// processor, and docs/MODE-STACKS.md the stack of each access mode.
package registers
