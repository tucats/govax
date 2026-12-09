package asm

import "github.com/tucats/govax/internal/vmserrors"

// callFunction recognizes an expression function call — name already
// consumed, c positioned right after it — matching asm_function(). Reports
// matched=false (with value/err both zero) if name isn't a known function
// name, so the caller falls back to treating it as a plain symbol
// reference.
//
// Only the functions testdata/asm's fixtures actually use are implemented
// (DEFINED, VERBOSE); MKVALID/VMVALID are cheap to include for parity.
// asm_function()'s PMEMSIZE/LONG/WORD/BYTE/ULONG/UWORD/UBYTE/FILEEXISTS are
// omitted: the first needs a configurable memory size with no fixture that
// reads it, and the rest need live VAX memory or host filesystem access
// that has no meaning for a batch assembler with no attached machine.
func (a *Assembler) callFunction(name string, c *cursor) (value uint32, matched bool, err error) {
	switch name {
	case "DEFINED":
		return a.callDefined(c)
	case "VERBOSE":
		skipEmptyArgs(c)

		return boolToU32(a.verbose), true, nil
	case "MKVALID":
		skipEmptyArgs(c)

		return boolToU32(a.microkernel), true, nil
	case "VMVALID":
		skipEmptyArgs(c)

		return 1, true, nil
	}

	return 0, false, nil
}

// callDefined implements DEFINED("SYMBOL"): 1 if the named symbol is
// defined (with no pending forward references), 0 otherwise. DEFINED with
// no argument list after it is no call at all but a symbol of that name,
// as MACRO-32 has no such function: a PL/I program named DEFINED has a
// routine DEFINED, and .END DEFINED names it.
func (a *Assembler) callDefined(c *cursor) (uint32, bool, error) {
	before := c.pos
	c.skipBlanks()

	if c.peek() != '(' {
		c.pos = before

		return 0, false, nil
	}

	c.next()
	c.skipBlanks()

	if c.peek() != '"' {
		return 0, true, vmserrors.New(vmserrors.GOVAX_DEFQUOTE)
	}

	c.next()

	start := c.pos

	for !c.atEnd() && c.peek() != '"' {
		c.pos++
	}

	name := c.s[start:c.pos]

	if c.peek() == '"' {
		c.next()
	}

	c.skipBlanks()

	if c.peek() == ')' {
		c.next()
	}

	sym, ok := a.symbols.find(name)
	defined := ok && sym.defined()

	return boolToU32(defined), true, nil
}

// skipEmptyArgs consumes an optional "()" argument list for a zero-
// argument function call (VERBOSE, MKVALID, VMVALID all accept either
// "NAME" or "NAME()").
func skipEmptyArgs(c *cursor) {
	save := c.pos

	c.skipBlanks()

	if c.peek() != '(' {
		c.pos = save

		return
	}

	c.next()
	c.skipBlanks()

	if c.peek() == ')' {
		c.next()

		return
	}

	c.pos = save
}

func boolToU32(b bool) uint32 {
	if b {
		return 1
	}

	return 0
}
