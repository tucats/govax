// Package disasm implements the disassembler, which converts the bytes of VAX
// instructions back into text.
//
// internal/machine uses it for the DISASSEMBLE command of the console and for
// the instruction displays of the debugger, and internal/librtl uses it for the
// library routines that decode an instruction, such as LIB$DECODE_FAULT. The
// package only reads memory. It executes nothing and changes no registers.
//
// # The instruction format
//
// A VAX instruction is an opcode followed by operand specifiers. The opcode is
// one byte, or two bytes if the first is FD, FE, or FF. The high four bits of a
// specifier are an addressing mode, and the low four bits are a register (R0 to
// R11, AP, FP, SP, or PC). A displacement, an address, or an immediate value can
// follow the specifier. For example, C1 05 A2 08 53 is ADDL3 #5, 8(R2), R3.
//
// The number and the size of the operands depend on the opcode. The disassembler
// reads them from the instruction table of internal/cpu. The processor and the
// assembler (internal/asm) use the same table, so the three always agree.
//
// # Decoding
//
// Decoding and formatting are separate steps. [Disassemble] reads bytes through
// a [ByteReader] and returns a [Decoded] instruction. Each [Operand] in it keeps
// the parts of the specifier: the [Mode], the registers, the displacement, and
// the literal value. If the address that the operand refers to is known without
// running the program, the operand also has a Target.
//
// The first word of a VAX procedure is not an instruction. It is an entry mask,
// which lists the registers to save. The bytes do not reveal this, so the caller
// must know where procedures begin and call [EntryMask] there.
//
// [DisassembleWith] decodes an instruction whose operands the caller describes.
// It serves LIB$DECODE_FAULT, which lets a program define opcodes of its own.
//
// # Formatting
//
// There are two ways to convert a Decoded to text:
//
//   - [Decoded.String] writes the syntax that internal/asm accepts. Assembling
//     that text again produces the same bytes. TestRoundTripEveryInstruction in
//     internal/asm checks this for the whole table.
//   - [Decoded.Format] writes a chosen [Style]. StyleDebugger is the text of the
//     EXAMINE/INSTRUCTION command of the VMS debugger.
//
// The [Options] of Format can replace numbers with names. A [Symbolizer] names
// addresses, a [ConstantNamer] names literal values, and a [CellNamer] names the
// shareable image routine that an indirect call reaches. The package has no
// symbols of its own. internal/dbgsym and internal/machine supply these
// interfaces.
//
// # Files
//
// The files are disasm.go (decoding), operand.go (the parts of an operand),
// format.go (the assembler style), and symbolic.go (the debugger style and
// names).
//
// # Testing and further reading
//
// symbolic_test.go compares the debugger style with lines that the VMS debugger
// printed (testdata/dbg and testdata/legacy72). Section 4.2 of
// docs/VAX-VMS-INTERNALS.md has a table of the addressing modes. The design of
// the names is in docs/planning/PHASE-41 - symbolic disassembly.md.
package disasm
