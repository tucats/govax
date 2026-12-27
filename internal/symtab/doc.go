// Package symtab implements a symbol table that can be searched by name and by
// address.
//
// An assembler or an expression evaluator looks a symbol up by name. A
// disassembler or a debugger has an address and needs a name for it, such as
// START+2 for 00000402. The assembler (internal/asm), the console
// (internal/machine), and the debug symbols of an image (internal/dbgsym) all
// use this package, so one implementation serves both directions. It imports
// nothing from govax.
//
// # Symbols and flags
//
// A [Symbol] has a name, a 32-bit value, and a set of [Flags]. For most symbols
// the value is an address. For a Literal it is a constant, so code that searches
// by address must exclude literals. The flags use the following VAX terms:
//
//   - An Entry is the start of a procedure. The word at its address is a
//     register-save mask, not an instruction.
//   - A Psect is a program section, a named part of a program that the linker
//     collects from all its modules.
//   - A Permanent symbol survives when the temporary ones are cleared.
//
// # The table
//
// [Table] ignores case in names. [Table.Set] replaces a symbol of the same name.
// Two searches work by address. [Table.At] finds a symbol with exactly the given
// value, and [Table.Nearest] finds the closest one at or below it. Both accept a
// function that rejects unsuitable symbols. If several symbols have the same
// value, both return the first in order of name, so the result does not depend
// on the order of definition.
//
// The index by address is built at the first search after a change. Get returns a
// pointer to the symbol in the table. Do not change its Name or Value through
// that pointer, because the indexes would not follow. Call Set instead.
//
// A Table has no locks, and a search can build the index. Two goroutines
// therefore must not share a Table, even if both only read.
package symtab
