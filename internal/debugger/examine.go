package debugger

import (
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the debugger's EXAMINE command in its /INSTRUCTION form
// (docs/planning/PHASE-42.md, subtask 9; the data forms are subtask 10's, in
// data.go), and the display modes and radix it follows.
//
// The VMS debugger's EXAMINE shows what is at a location. With
// /INSTRUCTION that is the machine instruction there, laid out as
//
//	DBGDIS\START\%LINE 47:  MOVL     L^DBGDIS\COUNT,R0
//
// the location (named from the program's debug symbols), a colon, and the
// instruction with its operands named. The same layout is what govax's
// console DISASSEMBLE gives, so this command asks the console to print it.

// radixNames maps each radix keyword SET RADIX takes to its value. The
// VMS debugger accepts the whole word or any abbreviation of it.
var radixNames = []struct {
	name  string
	radix int
}{
	{"DECIMAL", 10},
	{"HEXADECIMAL", 16},
	{"OCTAL", 8},
	{"BINARY", 2},
}

// parseRadix turns a SET RADIX keyword (DECIMAL, DEC, HEXADECIMAL, HEX, OCTAL,
// BINARY, or one of their abbreviations; or 2, 8, 10, 16 as govax's console
// takes them) into a radix, or 0 if it isn't one.
func parseRadix(word string) int {
	word = strings.ToUpper(strings.TrimSpace(word))

	switch word {
	case "2":
		return 2
	case "8":
		return 8
	case "10":
		return 10
	case "16":
		return 16
	}

	if word == "" {
		return 0
	}

	for _, r := range radixNames {
		if strings.HasPrefix(r.name, word) {
			return r.radix
		}
	}

	return 0
}

// evalWhole evaluates text, one whole address or value expression, in the
// debugger's input radix. A number with no prefix (^D, ^X, ^O, ^B) is read
// in it, so "SET RADIX DECIMAL" makes "EXAMINE 100" decimal.
func (d *Debugger) evalWhole(text string) (uint32, error) {
	if places, ok, err := d.pliPlaces(text); ok {
		if err != nil {
			return 0, err
		}

		return places[0].addr, nil
	}

	if places, ok, err := d.fortranPlaces(text); ok {
		if err != nil {
			return 0, err
		}

		return places[0].addr, nil
	}

	v, err := d.Machine.EvalWholeIn(d.inputRadix, text)
	if err != nil {
		// A PL/I routine as PL/I names it: INNER, BEGIN%16, OUTER\INNER.
		if entry, ok := d.pliRoutineAddress(text); ok {
			return entry, nil
		}
	}

	return v, err
}

// symbolRadix is the radix the offsets in a symbolic name are written in
// (GLIMIT+589 in decimal, GLIMIT+24D in hexadecimal): the debugger's
// output radix when it is decimal, and hexadecimal otherwise.
func (d *Debugger) symbolRadix() int {
	if d.outputRadix == 10 {
		return 10
	}

	return 16
}

// locationText and instructionAt are the machine's names for a location
// and its instruction, offsets in the debugger's radix (symbolRadix).
func (d *Debugger) locationText(pc uint32) string {
	return d.Machine.LocationTextIn(pc, d.symbolRadix())
}

func (d *Debugger) instructionAt(pc uint32) string {
	return d.Machine.InstructionTextIn(pc, d.symbolRadix())
}

// bindExamine binds EXAMINE, and SET MODE, SET RADIX, and CANCEL RADIX,
// which change how it shows things.
func (d *Dispatcher) bindExamine() {
	g := d.Grammar

	g.Bind("EXAMINE", func(id int64, r *dcl.Result) error { return d.examine(r) })
	g.Bind("DEPOSIT", func(id int64, r *dcl.Result) error { return d.deposit(r) })
	g.Bind("EVALUATE", func(id int64, r *dcl.Result) error { return d.evaluate(r) })
	g.Bind("SYMBOLIZE", func(id int64, r *dcl.Result) error { return d.symbolize(r) })
	g.Bind("SET_MODE", func(id int64, r *dcl.Result) error { return d.Debugger.setMode(r.String("WORDS")) })
	g.Bind("SET_RADIX", func(id int64, r *dcl.Result) error { return d.setRadix(r) })
	g.Bind("CANCEL_RADIX", func(id int64, r *dcl.Result) error {
		d.Debugger.inputRadix, d.Debugger.outputRadix = d.Debugger.languageRadix, d.Debugger.languageRadix

		return nil
	})
}

// examine runs EXAMINE[/qualifiers] [location[,location...]]: the machine
// instructions at the locations with /INSTRUCTION or /OPERANDS, else the
// data there (data.go).
func (d *Dispatcher) examine(r *dcl.Result) error {
	dbg := d.Debugger

	if err := dbg.Machine.RequireInit(); err != nil {
		return err
	}

	// /OPERANDS describes an instruction's operands, so it implies
	// /INSTRUCTION (dbgdis.dlg: EXAMINE/OPERANDS .PC).
	operandsGiven := r.Present("OPERANDS") && !r.Defaulted("OPERANDS")

	if !r.Present("INSTRUCTION") && !operandsGiven {
		return d.examineData(r)
	}

	opts := dbg.instructionOptions()
	opts.Constants = r.Present("CONSTANTS")
	opts.Shareable = r.Present("SHAREABLE")

	// /OPERANDS[=FULL] for this command, /NOOPERANDS to turn the session's
	// mode off for it.
	// (A qualifier with a default is always "present"; Defaulted says it was
	// left out.)
	if operandsGiven {
		switch {
		case r.Negated("OPERANDS"):
			opts.Operands = machine.OperandsOff
		case strings.HasPrefix("FULL", strings.ToUpper(r.String("OPERANDS"))) && r.String("OPERANDS") != "":
			opts.Operands = machine.OperandsFull
		default:
			opts.Operands = machine.OperandsBrief
		}
	}

	locations := strings.TrimSpace(r.String("LOCATION"))
	if locations == "" {
		// With no location, the instruction after the last location
		// shown: EXAMINE/INSTRUCTION .PC, then EXAMINE/INSTRUCTION, shows
		// the next instruction (testdata/legacy72's dun72.dlg).
		if cur := dbg.examined; cur.inRegs {
			return dbg.registerInstructionAt(cur.regAt+1, opts)
		}

		next := dbg.Machine.DepositAddr
		if cur := dbg.examined; cur.set {
			next = cur.addr + cur.size
		}

		return dbg.disassemble(next, next, opts)
	}

	items, err := splitList(locations)
	if err != nil {
		return err
	}

	for _, item := range items {
		// A register's contents are decoded as an instruction, as VMS's
		// debugger does (scope.go's examineRegisterInstruction).
		if done, err := dbg.examineRegisterInstruction(item, opts); done || err != nil {
			if err != nil {
				return err
			}

			continue
		}

		start, end, isRange := item, "", false

		if lo, hi, ok := splitRange(item); ok {
			start, end, isRange = lo, hi, true
		}

		first, err := dbg.evalWhole(start)
		if err != nil {
			return err
		}

		last := first

		if isRange {
			if last, err = dbg.evalWhole(end); err != nil {
				return err
			}
		}

		// A range's start typed as a line (%LINE 85) names the first
		// instruction by that line, as the debugger does.
		opts.StartLine = strings.Contains(strings.ToUpper(start), "%LINE")

		if err := dbg.disassemble(first, last, opts); err != nil {
			return err
		}
	}

	return nil
}

// disassemble shows the instructions from first through last, and makes
// the last one shown the current location: "." is that instruction, and
// the next EXAMINE with no location goes on from the one after it.
func (d *Debugger) disassemble(first, last uint32, opts machine.DisassembleOptions) error {
	shown, next, err := d.Machine.DisassembleRange(first, last, opts)

	// An error before any instruction was shown leaves the location as
	// it was.
	if err == nil || next != first {
		d.examined = examineState{addr: shown, size: next - shown, set: true}
		d.Machine.DepositAddr = next
	}

	return err
}

// instructionOptions are how EXAMINE/INSTRUCTION lays instructions out by
// the session's modes (SET MODE [NO]SYMBOLIC, [NO]OPERANDS) and radix.
func (d *Debugger) instructionOptions() machine.DisassembleOptions {
	return machine.DisassembleOptions{
		Symbolic: d.symbolic,
		Numeric:  !d.symbolic,
		Operands: d.operands,
		Radix:    d.symbolRadix(),
		Decimal:  d.outputRadix == 10,
	}
}

// splitList splits a comma-separated list of locations at the commas that
// aren't inside parentheses or quotes. A list of one is returned as itself.
func splitList(text string) ([]string, error) {
	var (
		items []string
		depth int
		quote bool
		start int
	)

	for i := 0; i < len(text); i++ {
		switch ch := text[i]; {
		case ch == '"':
			quote = !quote
		case quote:
		case ch == '(' || ch == '[':
			depth++
		case ch == ')' || ch == ']':
			depth--
		case ch == ',' && depth == 0:
			items = append(items, strings.TrimSpace(text[start:i]))
			start = i + 1
		}
	}

	items = append(items, strings.TrimSpace(text[start:]))

	for _, item := range items {
		if item == "" {
			return nil, vmserrors.New(vmserrors.CLI_NEEDEXPR)
		}
	}

	return items, nil
}

// splitRange splits "start:end" at its colon, one that isn't inside
// parentheses or quotes. ok is false for an item that isn't a range.
func splitRange(item string) (start, end string, ok bool) {
	depth := 0
	quote := false

	for i := 0; i < len(item); i++ {
		switch ch := item[i]; {
		case ch == '"':
			quote = !quote
		case quote:
		case ch == '(' || ch == '[':
			depth++
		case ch == ')' || ch == ']':
			depth--
		case ch == ':' && depth == 0:
			return strings.TrimSpace(item[:i]), strings.TrimSpace(item[i+1:]), true
		}
	}

	return "", "", false
}

// setRadix runs SET RADIX [/INPUT|/OUTPUT] radix. With no qualifier it sets
// both the radix numbers are typed in and the one they are shown in. (govax
// shows only the offsets in symbolic names in the output radix so far.)
func (d *Dispatcher) setRadix(r *dcl.Result) error {
	radix := parseRadix(r.String("RADIX"))
	if radix == 0 {
		return vmserrors.New(vmserrors.DBG_SYNTAX, strings.ToUpper(strings.TrimSpace(r.String("RADIX"))))
	}

	both := !r.Present("INPUT") && !r.Present("OUTPUT")

	if both || r.Present("INPUT") {
		d.Debugger.inputRadix = radix
	}

	if both || r.Present("OUTPUT") {
		d.Debugger.outputRadix = radix
	}

	return nil
}
