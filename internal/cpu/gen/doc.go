// Command gen generates the VAX instruction table of internal/cpu, the file
// instructions_table.go.
//
// The table lists the name, opcode, and operands of every VAX instruction. The
// generator builds it from two sources, so that an error in one of them is
// found:
//
//   - instruction_table.h, the table of the C emulator eVAX, from which govax
//     was first ported. It supplies the names, the opcodes, and the operand
//     sizes and access kinds.
//   - operands.go, the operands of every instruction as transcribed from the
//     VAX Architecture Reference Manual. It also supplies the data types, which
//     the C table does not have. Its opening comment explains the notation of
//     the manual.
//
// The generator stops if the two sources disagree, unless one of its lists of
// exceptions names the instruction and gives the reason. These lists are
// knownTableFixes and fieldBases (main.go), and manualCorrections and
// missingInstructions (operands.go). It also stops if an entry of a list is no
// longer used, or if the C table does not have the expected layout.
//
// # Running the generator
//
// Do not edit instructions_table.go. Change operands.go or one of the lists,
// and then run the following command in internal/cpu:
//
//	go run ./gen -in ../../reference/eVAX/eVAX/Headers/instruction_table.h -out instructions_table.go
//
// Both options are required. The -in option names the C table, and -out names
// the file to write. The generator is not part of go generate, because the
// instruction set does not change.
//
// Afterward, run go test ./internal/cpu from the root of the repository.
// TestInstructionTableMatchesManual compares the table with a separate
// transcription of the manual. A new entry also needs a handler, which
// TestEveryInstructionImplemented checks.
package main
