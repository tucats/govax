package machine

import (
	"fmt"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/disasm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmserrors"
)

// memByteReader adapts a live registers.CPU + vm.Memory pair to disasm.ByteReader,
// so the disassembler (Phase 11's, which Phase 41 moved from internal/asm
// to internal/disasm) can read instruction bytes straight out of the
// running VAX's memory. A translation/access fault
// reads back as 0 rather than aborting the whole disassembly — matching
// EXAMINE's per-unit error handling being about that one memory access,
// not the disassembler's own multi-byte instruction-length bookkeeping,
// which would otherwise be left inconsistent partway through decoding one
// instruction.
type memByteReader struct {
	m *Machine
}

func (r memByteReader) ByteAt(addr uint32) byte {
	b, err := r.m.Mem.LoadByte(r.m.CPU, addr)
	if err != nil {
		return 0
	}

	return b
}

// Disassemble implements DISASSEMBLE/NOSYMBOLIC, the console's own
// layout: DisassembleWith with no options.
func (m *Machine) Disassemble(start, end uint32) error {
	return m.DisassembleWith(start, end, DisassembleOptions{})
}

// DisassembleOptions are DISASSEMBLE's qualifiers
// (docs/planning/PHASE-41 - symbolic disassembly.md, subtask 11).
type DisassembleOptions struct {
	// Symbolic lays each instruction out as the VMS debugger's
	// EXAMINE/INSTRUCTION does, its location and operands named from the
	// loaded images' debug symbol tables and the console's symbols
	// (Decision 1). Without it, the layout is the console's own,
	// "ADDRESS: MNEMONIC operands", in the text the assembler reads back.
	Symbolic bool

	// Numeric lays the instructions out as Symbolic does, the VMS
	// debugger's way, but names no address: a location and an operand's
	// target are numbers (the debugger's SET MODE NOSYMBOLIC). It has no
	// effect with Symbolic.
	Numeric bool

	// Constants names a short literal or immediate that is exactly one
	// constant's value in the module holding the instruction (Decision
	// 5); Shareable shows a G^ reference to a shareable image by the
	// routine it calls (subtask 10). Neither is the debugger's display,
	// so both are off unless asked for.
	Constants bool
	Shareable bool

	// StartLine says the range's start was typed as a line (%LINE 85),
	// so its first instruction is named by the line, as the debugger
	// names it, even where a label is there too.
	StartLine bool

	// Operands adds a line to each instruction for every operand that
	// names a register or a memory location (EXAMINE/OPERANDS). Only the
	// symbolic layout has them.
	Operands OperandsMode

	// Radix is the radix a symbolic name's offsets are written in (10
	// or 16). Zero takes the console's own (symbolRadix); the debugger,
	// which has a radix of its own (Decision 8), sets it.
	Radix int

	// Decimal writes the debugger layout's numbers in decimal: the
	// operands (disasm.Options.Decimal) and a location nothing names.
	// The debugger sets it when its output radix is decimal.
	Decimal bool
}

// DisassembleWith implements DISASSEMBLE: decodes and prints instructions
// from start through end (at least one, starting at start, even if end <
// start).
func (m *Machine) DisassembleWith(start, end uint32, opts DisassembleOptions) error {
	_, _, err := m.DisassembleRange(start, end, opts)

	return err
}

// DisassembleRange is DisassembleWith, and also returns the address of the
// last instruction shown and the address after it, where the debugger's
// EXAMINE/INSTRUCTION with no location goes on from.
func (m *Machine) DisassembleRange(start, end uint32, opts DisassembleOptions) (last, next uint32, err error) {
	if err := m.requireInit(); err != nil {
		return 0, 0, err
	}

	if end < start {
		end = start
	}

	r := memByteReader{m: m}

	radix := opts.Radix
	if radix == 0 {
		radix = m.symbolRadix()
	}

	// The debugger's layout, with or without names; the console's own
	// layout only when neither is asked for.
	debuggerLayout := opts.Symbolic || opts.Numeric

	names := consoleSymbolizer{m: m, radix: radix, numeric: !opts.Symbolic}
	format := m.formatOptions(opts, names)

	pc := start

	for pc <= end {
		if !debuggerLayout {
			dec, err := m.decodeInstruction(r, pc)
			if err != nil {
				return last, pc, vmserrors.Wrap(vmserrors.CLI_DISASM, vmserrors.AsReason(err), pc)
			}

			m.Printf("%08X: %s\n", pc, dec.Format(format))
			last = pc
			pc += dec.Length

			continue
		}

		// An address the program can't read isn't shown as the HALT that
		// reading zeros decodes to (the debugger: %DEBUG-E-NOACCESSR).
		if _, err := m.ReadBytes(pc, 1); err != nil {
			return last, pc, err
		}

		dec, err := m.decodeAt(r, pc)
		if err != nil {
			return last, pc, vmserrors.Wrap(vmserrors.CLI_DISASM, vmserrors.AsReason(err), pc)
		}

		loc, ok := "", false
		if opts.StartLine && pc == start {
			loc, ok = names.lineName(pc)
		}

		if !ok {
			loc, ok = names.Symbolize(pc)
		}

		if !ok {
			loc = addressText(pc, opts.Decimal)
		}

		// Operands explained anywhere but at the PC are explained from the
		// registers as they are now, which the instruction won't see: VMS
		// 7.1 says so before each (testdata/dbg113's DBG113I).
		if opts.Operands != OperandsOff && pc != m.CPU.GPR(registers.PC) {
			m.Printf("%%%s\n", vmserrors.New(vmserrors.DBG_NOTCURPC))
		}

		m.Printf("%s\n", debuggerLine(loc, dec.Format(format)))

		if opts.Operands != OperandsOff {
			m.printOperands(dec, format, names, opts.Operands)
		}

		last = pc
		pc += dec.Length

		if strings.HasPrefix(dec.Mnemonic, "CASE") {
			pc = m.printCaseTable(r, dec, pc, names, opts.Decimal)
		}
	}

	return last, pc, nil
}

// addressText is an address nothing names, as the debugger's layout
// writes it: eight hexadecimal digits, or in decimal when its output radix
// is (unconfirmed: no probe line has an unnamed location in decimal).
func addressText(addr uint32, decimal bool) string {
	if decimal {
		return fmt.Sprintf("%d", addr)
	}

	return fmt.Sprintf("%08X", addr)
}

// formatOptions are the disassembler's options for opts: the debugger's
// style and names for DISASSEMBLE/SYMBOLIC, and the constant and fixup
// cell namers when asked for.
func (m *Machine) formatOptions(opts DisassembleOptions, names consoleSymbolizer) disasm.Options {
	var format disasm.Options

	if opts.Symbolic || opts.Numeric {
		format.Style = disasm.StyleDebugger
		format.Symbolizer = names
		format.Decimal = opts.Decimal
	}

	if opts.Constants {
		format.Constants = imageConstants{m: m}
	}

	if opts.Shareable {
		format.Cells = m
	}

	return format
}

// symbolRadix is the radix a symbolic name's offsets are written in: the
// console's radix when it's decimal, as the debugger's SET RADIX DECIMAL
// makes them (GLIMIT+589), and hexadecimal otherwise.
func (m *Machine) symbolRadix() int {
	if m.Radix == 10 {
		return 10
	}

	return 16
}

// debuggerLine lays out one EXAMINE/INSTRUCTION line as the debugger
// does: the location and a colon, then spaces to the next multiple of 8
// columns (a full 8 when the colon ends on one), then the instruction.
func debuggerLine(loc, text string) string {
	col := len(loc) + 1

	return loc + ":" + strings.Repeat(" ", 8-col%8) + text
}

// maxCaseEntries bounds the case table printed after a CASE instruction,
// whose limit could be as large as a longword: a table that long can't be
// real code (govax's choice).
const maxCaseEntries = 1024

// caseListed is the most branch displacements the debugger lists after a
// CASE instruction; past it, caseTooLong says so.
const (
	caseListed  = 20
	caseTooLong = "(more than 20 branch displacements)"
)

// CaseTooLong is the line the debugger writes after a CASE instruction in
// data, a register's bytes, whose limit says more than caseListed
// displacements follow; "" when it doesn't.
func CaseTooLong(data []byte) string {
	dec, err := disasm.Disassemble(byteSlice(data), 0)
	if err != nil || !strings.HasPrefix(dec.Mnemonic, "CASE") || len(dec.Operands) < 3 {
		return ""
	}

	limit := dec.Operands[2]
	if (limit.Mode == disasm.ModeLiteral || limit.Mode == disasm.ModeImmediate) && uint64(limit.Value)+1 > caseListed {
		return caseTooLong
	}

	return ""
}

// printCaseTable prints the displacement table that follows a CASEB,
// CASEW, or CASEL at table, as the debugger does: one line per entry, 16
// spaces and the destination (DBGDIS\START\%LINE 100), and returns the
// address after it. The table has limit+1 word entries; a limit that
// isn't a literal or immediate can't be known, so nothing is printed and
// the words that follow are decoded as instructions.
func (m *Machine) printCaseTable(r disasm.ByteReader, dec disasm.Decoded, table uint32, names consoleSymbolizer, decimal bool) uint32 {
	if len(dec.Operands) < 3 {
		return table
	}

	limit := dec.Operands[2]
	if limit.Mode != disasm.ModeLiteral && limit.Mode != disasm.ModeImmediate {
		return table
	}

	count := uint64(limit.Value) + 1
	if count > maxCaseEntries {
		count = maxCaseEntries
	}

	// A longer table isn't listed (VMS 7.1's, testdata/dbg113's DBG113I).
	if count > caseListed {
		m.Printf("%16s%s\n", "", caseTooLong)

		return table + 2*uint32(count)
	}

	pc := table

	for range count {
		disp := int16(uint16(r.ByteAt(pc)) | uint16(r.ByteAt(pc+1))<<8)
		dest := table + uint32(int32(disp))

		text, ok := names.Symbolize(dest)
		if !ok {
			text = addressText(dest, decimal)
		}

		m.Printf("%16s%s\n", "", text)

		pc += 2
	}

	return pc
}

// imageConstants is DISASSEMBLE/CONSTANTS's disasm.ConstantNamer: a
// constant of the module, in the loaded images' debug symbol tables, that
// holds the instruction.
type imageConstants struct {
	m *Machine
}

// Constant implements disasm.ConstantNamer.
func (n imageConstants) Constant(pc, value uint32) (string, bool) {
	if p := n.m.debugImageAt(pc); p != nil {
		return p.Constant(pc, value)
	}

	return "", false
}

// decodeInstruction wraps disasm.Disassemble with entry-mask detection: if pc
// is a routine's entry (see entryAt), the word there is a register-save
// mask, not an instruction, and is decoded as one. This scans
// the symbol table by PC for exactly this reason. Without this, a mask
// word like hello.asm's ".entry main, ^m<>" either misdecodes as a bogus
// opcode or, worse, as some unrelated real instruction.
//
// A CALLS or CALLG to an absolute address that is an entry point gets the
// routine's name, for the console's own layout; DISASSEMBLE/SYMBOLIC uses
// decodeAt, and names it as the debugger does.
func (m *Machine) decodeInstruction(r disasm.ByteReader, pc uint32) (disasm.Decoded, error) {
	instr, err := m.decodeAt(r, pc)
	if instr.IsMask {
		return instr, err
	}

	// A CALLS or CALLG to an absolute address that is an entry point
	// shows the routine's name.
	if instr.Mnemonic == "CALLS" || instr.Mnemonic == "CALLG" {
		if len(instr.Operands) > 1 && instr.Operands[1].Mode == disasm.ModeAbsolute {
			if name, ok := m.entryAt(instr.Operands[1].Target); ok {
				instr.Operands[1].Symbol = name
			}
		}
	}

	return instr, err
}

// decodeAt decodes the instruction at pc, or the register-save mask there
// when pc is a routine's entry (entryAt), with no operand named.
func (m *Machine) decodeAt(r disasm.ByteReader, pc uint32) (disasm.Decoded, error) {
	if name, ok := m.entryAt(pc); ok {
		return disasm.EntryMask(r, pc, name), nil
	}

	return disasm.Disassemble(r, pc)
}

// entryAt reports the name of the CALLS/CALLG routine whose entry (its
// register-save mask) is at pc: a console symbol flagged as an entry
// point (the ASM command's .ENTRY symbols, or SET/ENTRY's), else a
// routine in a loaded image's debug symbol table (Phase 41). The DST's
// routines are how the mask of a real VMS image's routine is found: RUN
// puts none of an image's names in the console's table. Both images
// linked /DEBUG and those linked with only traceback name their routines
// there. A JSB routine (dbgsym.Routine.NoCall) has no mask, so it isn't
// one.
func (m *Machine) entryAt(pc uint32) (string, bool) {
	if name, ok := m.Symbols.EntryAt(pc); ok {
		return name, true
	}

	for _, icb := range m.debugImages().ICBList {
		if icb.Debug == nil {
			continue
		}

		if r, _, ok := icb.Debug.RoutineAt(pc); ok && r.Address == pc && !r.NoCall {
			return r.Name, true
		}
	}

	return "", false
}

// symbolicSetting is the setting that gives DISASSEMBLE's default for
// /SYMBOLIC.
const symbolicSetting = "vax.disassemble.symbolic"

// symbolicDefault is whether DISASSEMBLE is /SYMBOLIC when the command
// doesn't say: the vax.disassemble.symbolic setting, or true when it
// isn't set, as the debugger's SET MODE SYMBOLIC is its default.
func symbolicDefault() bool {
	if settings.Get(symbolicSetting) == "" {
		return true
	}

	return settings.GetBool(symbolicSetting)
}

// SymbolicDefault is whether the debugger's instruction display names
// addresses from the debug symbols when nothing says otherwise: the
// vax.disassemble.symbolic setting, true when it isn't set. It seeds the
// debugger's SET MODE SYMBOLIC.
func SymbolicDefault() bool { return symbolicDefault() }
