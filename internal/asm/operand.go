package asm

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/vaxfloat"
	"github.com/tucats/govax/internal/vmserrors"
)

// addrFixup/dispFixup/branchFixup pick the fixup kind matching a scale (1,
// 2, or 4 bytes), for the three K_ADDR_*/K_DISP_*/K_BRANCH_* families.
func addrFixup(scale int) fixupKind {
	switch scale {
	case 1:
		return fixAddrB
	case 2:
		return fixAddrW
	default:
		return fixAddrL
	}
}

// signedFixup is addrFixup for a MACRO-dialect displacement mode field:
// a signed byte or word, or a longword.
func signedFixup(scale int) fixupKind {
	switch scale {
	case 1:
		return fixSignedB
	case 2:
		return fixSignedW
	default:
		return fixAddrL
	}
}

func dispFixup(scale int) fixupKind {
	switch scale {
	case 1:
		return fixDispB
	case 2:
		return fixDispW
	default:
		return fixDispL
	}
}

func branchFixup(scale int) fixupKind {
	switch scale {
	case 1:
		return fixBranchB
	case 2:
		return fixBranchW
	default:
		return fixBranchL
	}
}

// storeScaled writes value at addr using the given byte width (1, 2, or 4).
func (a *Assembler) storeScaled(addr uint32, value uint32, scale int) error {
	switch scale {
	case 1:
		return a.cur.img.storeByte(addr, byte(value))

	case 2:
		return a.cur.img.storeWord(addr, uint16(value))

	case 4:
		return a.cur.img.storeLongword(addr, value)
	}

	return vmserrors.New(vmserrors.GOVAX_BADSCALE, scale)
}

// assembleOperand assembles one instruction operand at the current deposit
// location, matching asm_operand(). inst/opIndex identify the operand's
// access kind, data type (int/float short-literal interpretation) and
// scale (byte width) from the instruction table.
func (a *Assembler) assembleOperand(c *cursor, inst *cpu.Instruction, opIndex int) error {
	// The cross reference marks a symbol in an operand that's read,
	// written, modified, or branched to (MOVL BASE,R5, MOVL #10,BASE,
	// BSBW PUTCH), but not one in an operand that's only an address
	// (MOVAB BANNER,R0, MOVC3's source and destination): real MACRO's
	// listing of testdata/mar/forth.mar. Unconfirmed: a field operand's
	// base (INSV, EXTV), treated as an address.
	if access := inst.Access[opIndex]; access != cpu.AccessAddress && access != cpu.AccessVarField {
		defer a.xrefOperandMark()()
	}

	return a.assembleOperandRec(c, inst, opIndex, false)
}

// assembleOperandRec is assembleOperand's recursive core: parsingIndex is
// true only for the recursive call that parses an operand's base address
// after a "[Rx]" index prefix has already been detected and encoded (see
// the lookahead block below) which stops that recursive call from scanning
// for (and re-encoding) its own index prefix.
func (a *Assembler) assembleOperandRec(c *cursor, inst *cpu.Instruction, opIndex int, parsingIndex bool) error {
	access := inst.Access[opIndex]
	scale := inst.Scale[opIndex]

	// A literal on a floating operand is a floating value, in that
	// operand's format; on any other operand it's an integer. Each operand
	// has its own type: CVTLF's source is an integer, EMODF's extension
	// byte too.
	isFloat := inst.DataType[opIndex].IsFloat()

	// The operand syntax for indexed mode is "BASE[Rx]": the index appears
	// textually after the base, but its addressing-mode byte must be
	// written to memory before the base operand's own encoding. So: look
	// ahead (without consuming) for a "[" before the next comma/end; if
	// found, write the index byte now, then recurse to parse the whole
	// operand text (including the trailing "[Rx]", which the recursive
	// call's main loop below just skips over once it gets there) as the
	// base operand.
	if !parsingIndex {
		var indexMode byte

		save := c.pos
		foundIndex := false
		indexPos := 0

		for !c.atEnd() && c.peek() != ',' {
			// A character constant's text is not operand syntax: the
			// "[" of #^A/[/ starts no index, and the "," of #^A/,/ ends
			// no operand.
			if end, ok := asciiConstantEnd(c.s, c.pos); ok {
				c.pos = end

				continue
			}

			if c.peek() == '[' {
				c.next()

				indexPos = c.pos

				reg, err := a.register(c, 0)
				if err != nil {
					return err
				}

				indexMode = 0x40 | byte(reg)
				foundIndex = true

				break
			}

			c.next()
		}

		c.pos = save

		if foundIndex {
			indexLoc := a.cur.loc

			if err := a.emitByte(indexMode); err != nil {
				return err
			}

			a.listJoin()

			before := a.lastFixup
			baseAddr := a.pc()

			if err := a.assembleOperandRec(c, inst, opIndex, true); err != nil {
				return err
			}

			if err := a.checkIndexBase(c, indexMode, baseAddr, indexPos, indexLoc); err != nil {
				return err
			}

			// Real MACRO stacks an operand's value before its index
			// byte too (TABLE[R2] is STA_PB, then 42 EF, then STO_LD),
			// so the index byte joins the bytes stored after the stack
			// program.
			if f := a.lastFixup; f != before && f != nil && (f.prefix > 0 || f.kind == fixPICR) {
				f.prefix++
			}
			// The recursive call above parses the base ("(Rn)", "@#addr",
			// a displacement mode, ...); most of its own code paths
			// return as soon as the base itself is fully consumed,
			// leaving the trailing "[Rx]" text this function's own
			// lookahead already turned into a byte still unconsumed in
			// the cursor. Skip over it here, once, regardless of which
			// base-mode branch the recursive call actually took, rather
			// than teaching each one individually to check for it (the
			// issue this replaces: only the few branches that happened to
			// fall through to the "already at '['" special case below
			// consumed it; every other base mode -- e.g. "(Rn)[Rx]",
			// exercised for real by internal/bootdata/files/kernel.asm's own
			// EXE$DISPATCH -- silently left it in place, corrupting
			// whatever operand parsing came next).
			c.skipBlanks()

			if c.peek() == '[' {
				c.next()

				for !c.atEnd() && c.peek() != ']' && c.peek() != ',' {
					c.next()
				}

				if c.peek() == ']' {
					c.next()
				}
			}

			return nil
		}
	}

	c.skipBlanks()

	if c.atEnd() || c.peek() == ',' {
		return nil
	}

	if c.peek() == '[' {
		// The index prefix for this operand was already encoded above;
		// just skip over the "[Rx]" text.
		c.next()

		for !c.atEnd() && c.peek() != ']' && c.peek() != ',' {
			c.next()
		}

		if c.peek() == ']' {
			c.next()
		}

		return nil
	}

	// OP_IM: implicit immediate, e.g. CHMK/XFC's operand — requires the
	// "#" notation, then behaves like OP_BR minus the PC-relative offset
	// conversion.
	if access == cpu.AccessImmediate {
		if c.peek() != '#' {
			return vmserrors.New(vmserrors.GOVAX_NEEDHASH)
		}

		c.next()
	}

	if access == cpu.AccessBranch || access == cpu.AccessImmediate {
		return a.assembleBranchOrImplicit(c, access, scale)
	}

	ch := c.next()

	// "#value": short literal (S^#n) if it fits and isn't forward
	// referenced, else immediate literal (I^#n) — decided once the value
	// is known, but the '#' and value are only parsed here, once.
	constant := litNone

	var (
		litValue      uint32       // the short-literal value/table-index (int or float)
		litWide       octa         // an integer literal's value at full width
		litFloat      floatLiteral // the parsed float, valid when isFloat
		litWasForward bool
	)

	// valuePos is where a literal's value starts, where an error in its
	// mode is listed.
	valuePos := c.pos

	if ch == '#' {
		loc := a.pc()
		fx := addrFixup(scale)

		if !isFloat {
			v, wasForward, err := a.immediateValue(c, loc, fx, scale)
			if err != nil {
				return err
			}

			litWide, litWasForward = v, wasForward
			litValue = uint32(v.lo)

			if !v.fitsShortLiteral() {
				litValue = 64 // doesn't fit, whatever its low longword
			}
		} else {
			f, err := a.floatOperand(c, inst.DataType[opIndex].FloatFormat())
			if err != nil {
				return err
			}

			litFloat = f

			if lit, ok := f.shortLiteral(); ok {
				litValue = uint32(lit)
			} else {
				litValue = 0xFFFFFFFF
			}
		}

		// Only a read operand can be a literal (the architecture
		// manual's table 8-5): an address or field operand takes the
		// immediate form, and a written one neither. MACRO-32 keeps a
		// written operand's literal short, reporting its mode as illegal
		// (errors.lis's MOVL R0, #1 stores 01).
		illegal := access != cpu.AccessRead
		if a.dialect == DialectMACRO {
			illegal = access == cpu.AccessAddress || access == cpu.AccessVarField
		}

		if litWasForward || litValue >= 64 || illegal {
			constant = litImmediate

			if litWasForward {
				// The fixup we just queued assumed the value starts right
				// at `loc` (the short-literal layout); since this turns
				// out to need a leading 0x8F mode byte first, shift it
				// forward by one byte.
				a.lastFixup.location++
				a.lastFixup.prefix = 1
			}
		} else {
			constant = litShort
		}
	}

	// S^#literal: either just decided above, or spelled out explicitly.
	if constant == litShort || (ch == 'S' && c.peek() == '^') {
		end := c.pos

		if constant == litShort {
			c.pos = valuePos
		}

		illegal := modeAllowed("Literal", inst, opIndex, parsingIndex)
		err := a.recoverable(illegal)
		c.pos = end

		if err != nil {
			return err
		}

		if constant != litShort {
			c.next() // '^'

			if c.next() != '#' {
				return vmserrors.New(vmserrors.GOVAX_BADSHORTLIT)
			}

			if !isFloat {
				// An expression like any other literal; the reference
				// tool read only hex digits here, whatever the radix.
				endMark := a.xrefOperandMark()
				v, err := a.exprNoForward(c)

				endMark()

				if err != nil {
					return err
				}

				// Real MACRO stores a value too big for a short literal
				// as the byte it truncates to (DATATRUNC), and goes on.
				if v >= 64 {
					if err := a.recoverable(vmserrors.New(vmserrors.GOVAX_SHORTRANGE)); err != nil {
						return err
					}
				}

				litValue = v
			} else {
				f, err := a.floatOperand(c, inst.DataType[opIndex].FloatFormat())
				if err != nil {
					return err
				}

				lit, ok := f.shortLiteral()
				if !ok {
					return vmserrors.New(vmserrors.GOVAX_BADSHORTFLOAT)
				}

				litValue = uint32(lit)
			}
		}

		if err := a.emitByte(byte(litValue)); err != nil {
			return err
		}

		// Real MACRO stores a literal whose mode it reports as illegal
		// through the linker's stack (STA_UB 1, STO_LI, errors.obj), so
		// its listing marks it as the linker's.
		if illegal != nil {
			a.listStack(litValue)
		}

		return nil
	}

	// Rn / AP / FP / SP / PC: register mode.
	if ch == 'R' || ch == 'S' || ch == 'A' || ch == 'F' || ch == 'P' {
		save := c.pos

		if reg, err := a.register(c, ch); err == nil {
			if err := a.recoverable(modeAllowed("Register", inst, opIndex, parsingIndex)); err != nil {
				return err
			}

			// PC as a register operand is UNPREDICTABLE (the
			// architecture manual, 8.2.1), an error real MACRO reports
			// at the register (ILLREGHERE) and assembles past.
			if reg == 15 && a.dialect == DialectMACRO {
				end := c.pos
				c.pos = save - 1
				err := a.recoverable(vmserrors.New(vmserrors.GOVAX_PCREGISTER))
				c.pos = end

				if err != nil {
					return err
				}
			}

			mode := byte(0x50) | byte(reg)
			if err := a.emitByte(mode); err != nil {
				return err
			}

			return nil
		}

		c.pos = save
	}

	// -(Rn): autodecrement. Any other leading '-' starts a negative
	// value, e.g. the displacement in "-4(FP)".
	if ch == '-' && c.peekAt(blankRun(c)) == '(' {
		c.skipBlanks()
		c.next()

		reg, err := a.register(c, 0)
		if err != nil {
			return err
		}

		if err := a.emitByte(byte(0x70) | byte(reg)); err != nil {
			return err
		}

		c.skipBlanks()

		if c.next() != ')' {
			return vmserrors.New(vmserrors.GOVAX_BADMODE)
		}

		return nil
	}

	// @(Rn)+ / @(Rn): autoincrement deferred, or (with no "+") the
	// zero-displacement byte-deferred form.
	if ch == '@' && c.peek() == '(' {
		c.next()

		reg, err := a.register(c, 0)
		if err != nil {
			return err
		}

		c.skipBlanks()

		if c.next() != ')' {
			return vmserrors.New(vmserrors.GOVAX_BADMODE)
		}

		mode := byte(0x90)

		hasPlus := c.peek() == '+'
		if !hasPlus {
			mode = 0xB0
		} else {
			c.next()
		}

		mode |= byte(reg)

		if err := a.emitByte(mode); err != nil {
			return err
		}

		if mode >= 0xB0 {
			if err := a.emitByte(0); err != nil {
				return err
			}
		}

		return nil
	}

	// (Rn) / (Rn)+: register deferred, or autoincrement.
	if ch == '(' {
		reg, err := a.register(c, 0)
		if err != nil {
			return err
		}

		c.skipBlanks()

		if c.next() != ')' {
			return vmserrors.New(vmserrors.GOVAX_BADMODE)
		}

		mode := byte(0x60)

		if c.peek() == '+' {
			mode = 0x80

			c.next()
		}

		if err := a.emitByte(mode | byte(reg)); err != nil {
			return err
		}

		return nil
	}

	// I^#constant: immediate literal, either just decided above via "#",
	// or spelled out explicitly.
	if constant == litImmediate || (ch == 'I' && c.peek() == '^') {
		if err := a.recoverable(modeAllowed("Immediate", inst, opIndex, parsingIndex)); err != nil {
			return err
		}

		if constant != litImmediate {
			c.next() // '^'

			if c.next() != '#' {
				return vmserrors.New(vmserrors.GOVAX_BADIMMLIT)
			}
		}

		if err := a.emitByte(0x8F); err != nil {
			return err
		}

		if isFloat {
			if constant != litImmediate {
				f, err := a.floatOperand(c, inst.DataType[opIndex].FloatFormat())
				if err != nil {
					return err
				}

				litFloat = f
			}

			if litFloat.raw {
				return a.storeFloatBits(inst.DataType[opIndex].FloatFormat(), litFloat.bits)
			}

			return a.storeImmediateFloat(inst.DataType[opIndex].FloatFormat(), litFloat.value)
		}

		if constant != litImmediate {
			loc := a.pc()

			v, deferred, err := a.immediateValue(c, loc, addrFixup(scale), scale)
			if err != nil {
				return err
			}

			if deferred {
				a.lastFixup.prefix = 1
			} else if scale <= 4 {
				// Real MACRO stores an explicit I^# value through the
				// linker's stack, constant or not: the value, then the
				// mode byte, then the store (testdata/mar/list's
				// binary.mar). A fixup with a constant does that (see
				// completeFixup).
				a.queueFixup(loc, addrFixup(scale), constNode(uint32(v.lo)))
				a.lastFixup.prefix = 1
			}

			litWide = v
		}

		return a.storeImmediateInt(scale, litWide)
	}

	// @#address: absolute.
	if ch == '@' && c.peek() == '#' {
		c.next()

		if err := a.emitByte(0x9F); err != nil {
			return err
		}

		return a.storeAddrValue(c)
	}

	deferred := byte(0)
	if ch == '@' {
		deferred = 0x10
		ch = c.next()
	}

	// @(Rn): byte-displacement-deferred with an implied zero displacement
	// (no explicit displacement given at all).
	if deferred != 0 && ch == '(' {
		reg, err := a.register(c, 0)
		if err != nil {
			return err
		}

		mode := byte(0xB0) | byte(reg)

		if c.next() != ')' {
			return vmserrors.New(vmserrors.GOVAX_BADMODE)
		}

		if err := a.emitByte(mode); err != nil {
			return err
		}

		if err := a.emitByte(0); err != nil {
			return err
		}

		return nil
	}

	// B^address / B^displacement(Rn): byte relative [deferred].
	if ch == 'B' && c.peek() == '^' {
		c.next()

		return a.assembleDisplacement(c, deferred, 1)
	}
	// W^address / W^displacement(Rn): word relative [deferred].
	if ch == 'W' && c.peek() == '^' {
		c.next()

		return a.assembleDisplacement(c, deferred, 2)
	}
	// L^address / L^displacement(Rn): long relative [deferred].
	if ch == 'L' && c.peek() == '^' {
		c.next()

		return a.assembleDisplacement(c, deferred, 4)
	}
	// G^address: general mode.
	if ch == 'G' && c.peek() == '^' {
		c.next()

		return a.generalOperand(c, deferred)
	}

	// Fallback: a bare value or symbol, with no size prefix. As in
	// MACRO-32, "address" is relative mode (PC + displacement), "@address"
	// is relative deferred, and "value(Rn)"/"@value(Rn)" is displacement
	// [deferred] mode. The reference tool assembled a bare address as
	// absolute (@#) and ignored a leading "@" entirely; see
	// docs/DEVIATIONS.md.
	c.pos-- // put back `ch`; the value parser needs the whole token.

	return a.assembleBareOperand(c, deferred)
}

// checkIndexBase checks an indexed operand whose index prefix is
// indexMode and whose base operand specifier starts at baseAddr. An
// autoincrement, autodecrement, or autoincrement deferred base whose
// register is the index register's is UNPREDICTABLE (the architecture
// manual, 8.2.4), an error real MACRO reports at the index register
// (ILLINDXREG) and assembles past. indexPos is where the index register
// is written in the statement, which the listing marks, and indexLoc the
// index prefix's location, where the listing shows the error.
func (a *Assembler) checkIndexBase(c *cursor, indexMode byte, baseAddr uint32, indexPos int, indexLoc uint32) error {
	if a.dialect != DialectMACRO {
		return nil
	}

	mode := a.cur.img.loadByte(baseAddr)

	switch mode >> 4 {
	case 7, 8, 9:
	default:
		return nil
	}

	if mode&0x0F != indexMode&0x0F {
		return nil
	}

	save := c.pos
	c.pos = indexPos

	defer func() { c.pos = save }()

	return a.recoverableAt(vmserrors.New(vmserrors.GOVAX_INDEXBASE, cpu.RegisterName(int(mode))), indexLoc)
}

// ASM_LIT_NONE/SHORT/IMMEDIATE local flag.
type litKind int

const (
	litNone litKind = iota
	litShort
	litImmediate
)

// modeAllowed reports whether an operand may use literal, immediate, or
// register mode, by the architecture manual's tables 8-5 and 8-6: a
// literal can only be read; an immediate operand can be read, or be an
// address or a field's base (writing one is UNPREDICTABLE); a register
// can't be an address; and none of the three can be indexed. A VAX would
// take a reserved addressing mode fault (or worse) on any of these, so
// they're errors. mode names the mode for the message.
//
// One exception: CALLG's argument list may be a register, whose value is
// the list's address. That's eVAX's, not the VAX's, but govax's own
// kernel.asm depends on it (docs/DEVIATIONS.md, "Register mode used where
// OP_AD/OP_VA access is required"), and govax's CPU implements it.
func modeAllowed(mode string, inst *cpu.Instruction, opIndex int, indexed bool) error {
	var allowed bool

	access := inst.Access[opIndex]

	switch mode {
	case "Literal":
		allowed = access == cpu.AccessRead
	case "Immediate":
		allowed = access == cpu.AccessRead || access == cpu.AccessAddress || access == cpu.AccessVarField
	default:
		allowed = access != cpu.AccessAddress || (inst.Name == "CALLG" && opIndex == 0)
	}

	switch {
	case indexed:
		return vmserrors.New(vmserrors.GOVAX_MODEACCESS, mode, "an indexed")
	case allowed:
		return nil
	}

	what := map[cpu.AccessKind]string{
		cpu.AccessRead:     "a read",
		cpu.AccessWrite:    "a written",
		cpu.AccessModify:   "a modified",
		cpu.AccessAddress:  "an address",
		cpu.AccessVarField: "a field",
	}[access]

	return vmserrors.New(vmserrors.GOVAX_MODEACCESS, mode, what)
}

// immediateValue reads a literal's integer value for an operand of scale
// bytes. A quadword's or octaword's literal is read at full width when
// it's a single unsigned number, as .QUAD and .OCTA read one. Anything
// else, a negative number included, is an expression evaluated in 32 bits
// and zero-extended: VAX MACRO assembled the Phase 35 probe's MOVO #-1 as
// ^XFFFFFFFF followed by zeros (testdata/insn35), and the MACRO manual's
// .QUAD example calls a symbol's value "32-bit, zero-extended". (Phase 28
// sign-extended it, by analogy with a longword; see docs/DEVIATIONS.md.)
// A forward reference is reported as deferred; its fixup patches the low
// longword, and its high bits are zero.
func (a *Assembler) immediateValue(c *cursor, loc uint32, fx fixupKind, scale int) (octa, bool, error) {
	defer a.xrefOperandMark()()

	if scale >= 8 {
		save := c.pos
		c.skipBlanks()
		negative := c.peek() == '-'
		c.pos = save

		if !negative {
			if v, ok := a.wideLiteral(c); ok {
				return v, false, nil
			}
		}
	}

	v, deferred, err := a.exprValue(c, loc, fx)
	if err != nil {
		return octa{}, false, err
	}

	return octa{lo: uint64(v)}, deferred, nil
}

// storeImmediateInt writes an I^# immediate literal's integer data: 1, 2,
// or 4 bytes, or a quadword or octaword.
func (a *Assembler) storeImmediateInt(scale int, value octa) error {
	switch scale {
	case 8:
		if err := a.emitLongword(uint32(value.lo)); err != nil {
			return err
		}

		return a.emitLongword(uint32(value.lo >> 32))

	case 16:
		return a.emitOcta(value)

	default:
		return a.emitScaled(uint32(value.lo), scale)
	}
}

// floatLiteral is a floating operand's literal: a number, converted to
// the operand's format, or (raw) bits taken as they are.
type floatLiteral struct {
	value vaxfloat.Value
	bits  vaxfloat.Bits
	raw   bool
}

// floatOperand reads a floating operand's literal for format f. A number
// (digits, ".", or a sign first) is converted to the format. Anything
// else, a symbol or an expression, is used as the floating bits
// themselves, unconverted: the MACRO manual's immediate mode, note 3
// ("Symbols are not converted"). Its 32-bit value is zero-extended to the
// operand's size, as VAX MACRO stored MOVD #PI and MOVH #PI
// (testdata/insn35/asm).
func (a *Assembler) floatOperand(c *cursor, f vaxfloat.Format) (floatLiteral, error) {
	defer a.xrefOperandMark()()

	c.skipBlanks()

	if ch := c.peek(); isDigit(ch) || ch == '.' || ch == '+' || ch == '-' {
		v, err := a.parseFloat(c)

		return floatLiteral{value: v}, err
	}

	v, err := a.exprNoForward(c)
	if err != nil {
		return floatLiteral{}, err
	}

	bits := vaxfloat.Bits{Lo: uint64(v)}
	value, _ := vaxfloat.Unpack(f, bits) // a reserved operand has no value, and isn't a literal

	return floatLiteral{value: value, bits: bits, raw: true}, nil
}

// shortLiteral returns the short literal for l, if there is one. For raw
// bits that means bits that are exactly a literal's value in the format
// (the manual: the assembler "tries to convert the internal
// representation of the value to a short floating literal").
func (l floatLiteral) shortLiteral() (byte, bool) {
	if l.raw && l.value.IsZero() {
		return 0, false
	}

	return vaxfloat.FindShortLiteral(l.value)
}

// storeFloatBits writes bits as a format f immediate's data, unconverted.
func (a *Assembler) storeFloatBits(f vaxfloat.Format, bits vaxfloat.Bits) error {
	longwords := []uint32{uint32(bits.Lo), uint32(bits.Lo >> 32), uint32(bits.Hi), uint32(bits.Hi >> 32)}

	for _, l := range longwords[:f.Size()/4] {
		if err := a.cur.img.storeLongword(a.pc(), l); err != nil {
			return err
		}

		a.advanceData(4)
	}

	return nil
}

// storeImmediateFloat writes value in format f (4, 8, or 16 bytes): an
// I^# immediate's data, or one item of .F_FLOATING, .D_FLOATING,
// .G_FLOATING, or .H_FLOATING. A value too large for the format is
// GOVAX_FLOATRANGE; one too small is stored as zero.
func (a *Assembler) storeImmediateFloat(f vaxfloat.Format, value vaxfloat.Value) error {
	bits, err := vaxfloat.Pack(f, value)
	if errors.Is(err, vaxfloat.ErrOverflow) {
		return vmserrors.New(vmserrors.GOVAX_FLOATRANGE)
	}

	return a.storeFloatBits(f, bits)
}

// storeAddrValue parses an absolute address's 4-byte value and writes it,
// used by the "@#address" case.
func (a *Assembler) storeAddrValue(c *cursor) error {
	loc := a.pc()

	value, deferred, err := a.exprValue(c, loc, fixAddrL)
	if err != nil {
		return err
	}

	// The 0x9F mode byte comes before the address, and real MACRO stores
	// it after the address's stack program.
	if deferred {
		a.lastFixup.prefix = 1
	}

	return a.emitLongword(value)
}

// assembleBranchOrImplicit handles an OP_BR (branch displacement) or OP_IM
// (implicit immediate) operand: a bare value/expression stored directly at
// the current location, sized by scale — no addressing-mode byte at all.
// For OP_BR, the parsed value names the branch's absolute destination and
// is converted to a PC-relative displacement before storing.
func (a *Assembler) assembleBranchOrImplicit(c *cursor, access cpu.AccessKind, scale int) error {
	var fx fixupKind
	if access == cpu.AccessBranch {
		fx = branchFixup(scale)
	} else {
		fx = fixAddrL
	}

	loc := a.pc()

	value, deferred, err := a.exprValue(c, loc, fx)
	if err != nil {
		return err
	}

	switch {
	case access != cpu.AccessBranch:

	case !deferred && a.dialect == DialectMACRO && a.cur.relocatable:
		// A branch to an absolute address from a relocatable psect: only
		// the linker knows the distance.
		a.queueFixup(loc, fx, constNode(value))

		value = 0

	default:
		// For a forward reference, value is the placeholder, and its
		// fixup overwrites the result.
		value = value - a.pc() - uint32(scale)
	}

	if err := a.emitScaled(value, scale); err != nil {
		return err
	}

	return nil
}

// fitsSigned reports whether v fits in a size-byte signed field.
func fitsSigned(v int64, size int) bool {
	switch size {
	case 1:
		return v >= -128 && v <= 127
	case 2:
		return v >= -32768 && v <= 32767
	}

	return v >= -2147483648 && v <= 2147483647
}

// sizeModeBase maps a displacement size (1, 2, 4) to the high nibble of its
// addressing-mode byte: byte (A), word (C) or longword (E) displacement.
func sizeModeBase(size int) byte {
	switch size {
	case 1:
		return 0xA0
	case 2:
		return 0xC0
	}

	return 0xE0
}

// assembleBareOperand assembles an operand given as a bare expression,
// optionally "@"-deferred and optionally followed by "(Rn)": relative
// [deferred] mode, or displacement [deferred] mode from Rn. Its
// displacement size is chosen as MACRO-32 chooses it (see
// relativeOperand and registerDisplacement).
func (a *Assembler) assembleBareOperand(c *cursor, deferred byte) error {
	return a.displacementOperand(c, deferred, 0)
}

// assembleDisplacement handles the B^/W^/L^ operand forms: "X^address"
// (relative: the mode byte's register field is PC, and the stored value is
// the distance from the end of the displacement to address) or
// "X^displacement(Rn)" (the value itself, added to Rn), each optionally
// "@"-deferred. size is the displacement field's byte width.
//
// The reference tool stored the target address itself for "X^address",
// rather than a displacement to it, and a forward reference's fixup was
// off by the displacement's own size; both are fixed here.
func (a *Assembler) assembleDisplacement(c *cursor, deferred byte, size int) error {
	return a.displacementOperand(c, deferred, size)
}

// displacementOperand reads a relative or displacement mode operand's
// expression and optional "(Rn)", and assembles it with a displacement
// of size bytes, or, when size is 0, the size MACRO-32 would choose. In
// the MACRO dialect, .ENABLE ABSOLUTE makes relative mode absolute mode.
func (a *Assembler) displacementOperand(c *cursor, deferred byte, size int) error {
	x, err := a.exprTop(c, &exprState{allowForward: true})
	if err != nil {
		return err
	}

	c.skipBlanks()

	if c.peek() == '(' {
		c.next()

		r, err := a.register(c, 0)
		if err != nil {
			return err
		}

		c.skipBlanks()

		if c.next() != ')' {
			return vmserrors.New(vmserrors.GOVAX_BADMODE)
		}

		return a.registerDisplacement(x, deferred, byte(r), size)
	}

	if deferred == 0 && a.dialect == DialectMACRO && a.enabled&enableAbsolute != 0 {
		return a.absoluteOperand(x)
	}

	return a.relativeOperand(x, deferred, size)
}

// knownTarget reports whether x, a relative operand's target, is known
// now, and if so its location in the current section. In the console
// dialect that's any constant. In the MACRO dialect it's only a label
// already defined in the same psect (the MACRO manual, §5.2.1), or one
// plus or minus a constant (START+2: real MACRO gives MOVAB START+2,R0 a
// word displacement, as it does MOVAB START,R0;
// docs/planning/PHASE-41 - symbolic disassembly.md, subtask 1). Anything else,
// even an absolute address, depends on where the linker puts the psect.
func (a *Assembler) knownTarget(x exprVal) (uint32, bool) {
	if a.dialect == DialectConsole {
		return x.v, x.known()
	}

	if x.known() {
		return 0, false
	}

	if sect, offset, ok := x.x.simpleRelocatable(); ok && sect == a.cur {
		return offset, true
	}

	return 0, false
}

// relativeOperand assembles relative [deferred] mode: the displacement
// from the end of the field to x. A known target (see knownTarget) gets
// the smallest displacement that holds it, and is finished here. Any
// other gets the default size: a longword in the console dialect, and
// .DEFAULT DISPLACEMENT's size in the MACRO dialect, where the linker
// finishes it.
func (a *Assembler) relativeOperand(x exprVal, deferred byte, size int) error {
	loc := a.pc() + 1 // the mode byte comes first; the displacement follows it.

	target, known := a.knownTarget(x)
	if !known {
		if size == 0 {
			size = 4
			if a.dialect == DialectMACRO {
				size = a.defaultDisp
			}
		}

		if err := a.emitByte(sizeModeBase(size) | deferred | 0x0F); err != nil {
			return err
		}

		if err := a.emitScaled(0, size); err != nil {
			return err
		}

		a.queueFixup(loc, dispFixup(size), x.tree())
		a.lastFixup.prefix = 1

		return nil
	}

	var disp uint32

	if size == 0 {
		for _, size = range []int{1, 2, 4} {
			disp = target - (loc + uint32(size))
			if fitsSigned(int64(int32(disp)), size) {
				break
			}
		}
	} else {
		disp = target - (loc + uint32(size))
		if !fitsSigned(int64(int32(disp)), size) {
			return vmserrors.New(vmserrors.GOVAX_DATARANGE, "displacement", int32(disp))
		}
	}

	if err := a.emitByte(sizeModeBase(size) | deferred | 0x0F); err != nil {
		return err
	}

	return a.emitScaled(disp, size)
}

// registerDisplacement assembles displacement [deferred] mode from
// register reg. A known value gets the smallest displacement that holds
// it (in the MACRO dialect, 0 is register deferred mode instead). An unknown one (a forward reference, or in the MACRO dialect a
// relocatable or external value) gets a longword in the console dialect
// and a word in the MACRO dialect (the MACRO manual, §5.1.6), finished
// once it's known or by the linker. In the MACRO dialect a byte or word
// displacement is signed, as real MACRO stores it (STO_SW, in
// docs/planning/PHASE-27 - MACRO32 objects.md subtask 11's log); a longword is
// STO_L.
func (a *Assembler) registerDisplacement(x exprVal, deferred, reg byte, size int) error {
	loc := a.pc() + 1

	if !x.known() {
		if size == 0 {
			size = 4
			if a.dialect == DialectMACRO {
				size = 2
			}
		}

		if err := a.emitByte(sizeModeBase(size) | deferred | reg); err != nil {
			return err
		}

		if err := a.emitScaled(0, size); err != nil {
			return err
		}

		kind := addrFixup(size)
		if a.dialect == DialectMACRO {
			kind = signedFixup(size)
		}

		a.queueFixup(loc, kind, x.x)
		a.lastFixup.prefix = 1

		return nil
	}

	value := x.v

	// A known displacement of 0, its size not given, is register deferred
	// mode in the MACRO dialect: real MACRO assembles FAB$B_BID(R2), with
	// FAB$B_BID 0, as (R2) (VMS 7.1: testdata/lib58's object).
	if size == 0 && value == 0 && deferred == 0 && a.dialect == DialectMACRO {
		return a.emitByte(0x60 | reg)
	}

	if size == 0 {
		for _, size = range []int{1, 2, 4} {
			if fitsSigned(int64(int32(value)), size) {
				break
			}
		}
	} else if !fitsSigned(int64(int32(value)), size) && (size == 4 || value>>(8*uint(size)) != 0) {
		// A displacement may be written signed or as its unsigned bit
		// pattern (e.g. B^0FF(R1)).
		return vmserrors.New(vmserrors.GOVAX_DATARANGE, "displacement", int32(value))
	}

	if err := a.emitByte(sizeModeBase(size) | deferred | reg); err != nil {
		return err
	}

	return a.emitScaled(value, size)
}

// absoluteOperand assembles absolute mode (@#address) for the address x.
func (a *Assembler) absoluteOperand(x exprVal) error {
	if err := a.emitByte(0x9F); err != nil {
		return err
	}

	if x.known() {
		return a.emitLongword(x.v)
	}

	loc := a.pc()

	if err := a.emitLongword(0); err != nil {
		return err
	}

	a.queueFixup(loc, fixAddrL, x.x)
	a.lastFixup.prefix = 1

	return nil
}

// generalOperand assembles G^address, general mode (the MACRO manual,
// §5.2.5): five bytes, which the linker makes relative mode for a
// relocatable address and absolute mode for an absolute one (STO_PICR).
// In the MACRO dialect the linker decides even for an address already
// known to be absolute, as real MACRO leaves it (STA_LW + STO_PICR, in
// docs/planning/PHASE-27 - MACRO32 objects.md subtask 11's log). In the console
// dialect, where every address is absolute, it's absolute mode.
func (a *Assembler) generalOperand(c *cursor, deferred byte) error {
	if deferred != 0 {
		return vmserrors.New(vmserrors.GOVAX_BADMODE)
	}

	x, err := a.exprTop(c, &exprState{allowForward: true})
	if err != nil {
		return err
	}

	if a.dialect == DialectConsole {
		return a.absoluteOperand(x)
	}

	loc := a.pc()

	if err := a.emitBytes(0, 0, 0, 0, 0); err != nil {
		return err
	}

	a.queueFixup(loc, fixPICR, x.tree())

	return nil
}

// asciiConstantEnd reports whether the text of s at pos starts a
// character constant, ^A and then the characters between two of the same
// delimiter (^A/[/), and if so returns the position after the closing
// delimiter. A constant with no closing delimiter is not one: the
// expression parser reports it.
func asciiConstantEnd(s string, pos int) (int, bool) {
	if pos+2 >= len(s) || s[pos] != '^' || (s[pos+1] != 'A' && s[pos+1] != 'a') {
		return 0, false
	}

	delimiter := s[pos+2]

	closing := strings.IndexByte(s[pos+3:], delimiter)
	if closing < 0 {
		return 0, false
	}

	return pos + 3 + closing + 1, true
}
