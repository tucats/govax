package debugger

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/vmserrors"
)

// The commands that show or change the machine's own state: registers, the
// processor status longword, page tables, the translation buffer, the
// system control block, the stacks, and so on (docs/planning/PHASE-42 - debugger
// package.md, subtask 11). Before this subtask they were console commands; they
// are the debugger's now, since looking at the machine is what a debugger is
// for.
//
// Most are govax's own (the VMS debugger has no SHOW PTE or SHOW SCB, for
// example), and keep the syntax and output the console gave them, so each
// handler here just asks the machine (the Show*, Set*, and Clear*
// methods of machine.Machine, internal/machine). What changes is only that numbers they take are read
// in the debugger's input radix (hexadecimal unless SET RADIX says
// otherwise) rather than the console's.
//
// The VMS debugger's own commands among them are SHOW CALLS, SHOW STACK
// (stack.go), SHOW MODE, and SHOW RADIX (modes.go), and CANCEL MODE.

// bindMachine binds the machine-state SHOW, SET, and CANCEL commands.
func (d *Dispatcher) bindMachine() {
	g := d.Grammar
	c := d.Debugger.Machine

	// The SHOW commands that take nothing: each prints one table.
	for name, show := range map[string]func() error{
		"SHOW_QUANTUM": c.ShowQuantum,
		"SHOW_REG":     c.ShowRegisters,
		"SHOW_PSL":     c.ShowPSL,
		"SHOW_CPU":     c.ShowCPU,
		"SHOW_CLOCK":   c.ShowClock,
		"SHOW_BASE":    c.ShowBase,
		"SHOW_MEMORY":  c.ShowMemory,
		"SHOW_TB":      c.ShowTB,
		"SHOW_REGIONS": func() error { return c.ShowRegionsOf(c.ProcessOne()) },
		"SHOW_SHIM":    c.ShowShim,
		"SHOW_STRING":  c.ShowString,
		"SHOW_FAULT":   c.ShowFault,
		"SHOW_MODE":    d.Debugger.ShowMode,
		"SHOW_RADIX":   d.Debugger.ShowRadix,
	} {
		g.Bind(name, func(r *dcl.Result) error { return show() })
	}

	g.Bind("SHOW_INSTRUCTIONS", func(r *dcl.Result) error {
		return d.Debugger.Machine.ShowInstructions(
			r.Present("MODES"), r.Present("PROFILE"), r.Present("UNIMPLEMENTED"), r.Present("ALL"),
			r.String("OPCODE"),
		)
	})

	g.Bind("SHOW_PAGE", func(r *dcl.Result) error {
		address, err := d.Debugger.evalText(r.String("ADDRESS"))
		if err != nil {
			return err
		}

		// The console reads the expression in its own radix, so hand it the
		// value as a number with an explicit hexadecimal prefix.
		return c.ShowPage(fmt.Sprintf("^X%X", address), r.Present("WRITE"))
	})

	g.Bind("SHOW_SCB", func(r *dcl.Result) error {
		if r.Present("ALL") {
			return c.ShowSCBAll()
		}

		return c.ShowSCB()
	})

	g.Bind("SHOW_CALLS", func(r *dcl.Result) error { return d.Debugger.showCalls(r.String("COUNT")) })
	g.Bind("SHOW_STACK", func(r *dcl.Result) error { return d.Debugger.showStack(r.String("COUNT")) })

	// SHOW SP is the current stack; the others are each mode's own.
	for name, stack := range map[string]struct {
		kind    machine.StackKind
		current bool
	}{
		"SHOW_SP":  {machine.StackKSP, true},
		"SHOW_KSP": {machine.StackKSP, false},
		"SHOW_ESP": {machine.StackESP, false},
		"SHOW_SSP": {machine.StackSSP, false},
		"SHOW_USP": {machine.StackUSP, false},
		"SHOW_ISP": {machine.StackISP, false},
	} {
		g.Bind(name, func(r *dcl.Result) error {
			count, err := d.Debugger.optionalNumber(r.String("COUNT"))
			if err != nil {
				return err
			}

			return c.ShowStack(stack.kind, stack.current, count, r.Present("ALL"))
		})
	}

	// SET QUANTUM
	g.Bind("SET_QUANTUM", func(r *dcl.Result) error { return c.SetQuantum(int(r.Int("COUNT"))) })

	// SHOW R0, SHOW PC, SHOW IPL, ...: a register keyword with nothing
	// after it reaches the bare verb.
	g.Bind("SHOW", func(r *dcl.Result) error {
		return c.ShowRegisterOrPrivReg(r.Keyword("WHAT"))
	})

	g.Bind("SET_PSL", func(r *dcl.Result) error {
		for _, clause := range splitTop(r.String("FIELDS"), ',') {
			field, v, err := d.Debugger.fieldAssignment(clause, vmserrors.CLI_INVSETPSL)
			if err != nil {
				return err
			}

			if err := c.SetPSLField(field, v); err != nil {
				return err
			}
		}

		return nil
	})
	g.Bind("SET_PTE", d.setPTE)
	g.Bind("SET_FAULT_HISTORY", func(r *dcl.Result) error {
		return c.SetFaultHistory(int(r.Int("COUNT")))
	})
	g.Bind("SET_VM", func(r *dcl.Result) error { return c.SetVM(!r.Negated("WHAT")) })
	g.Bind("SET_BASE", func(r *dcl.Result) error {
		address, err := d.Debugger.evalText(r.String("ADDRESS"))
		if err != nil {
			return err
		}

		return c.SetBase(address)
	})

	g.Bind("CANCEL_MODE", func(r *dcl.Result) error { return d.Debugger.cancelMode() })
	g.Bind("CANCEL_TB", func(r *dcl.Result) error { return c.ClearTB() })
	g.Bind("CANCEL_SYMBOL", func(r *dcl.Result) error {
		switch {
		case r.Present("ALL"):
			return c.ClearSymbol("", true)
		case r.Present("TEMPORARY"):
			return c.ClearSymbolTemporary()
		case r.String("NAME") == "":
			return vmserrors.New(vmserrors.CLI_MISSINGPARAMETER, "symbol")
		}

		return c.ClearSymbol(r.String("NAME"), false)
	})
	g.Bind("CANCEL_STRINGS", func(r *dcl.Result) error { return c.ClearString() })

	g.Bind("CANCEL_INTERRUPT", func(r *dcl.Result) error {
		if r.Present("ALL") {
			return c.ClearAllInterrupts()
		}

		code, err := d.Debugger.optionalNumber(r.String("CODE"))
		if err != nil {
			return err
		}

		return c.ClearInterrupt(code)
	})
}

// evalText is evalWhole for a command's whole parameter, which may have
// blanks around it.
func (d *Debugger) evalText(text string) (uint32, error) {
	return d.evalWhole(strings.TrimSpace(text))
}

// optionalNumber is the value of a parameter that may be left out (a
// count, an interrupt number): 0 when it is.
func (d *Debugger) optionalNumber(text string) (uint32, error) {
	if strings.TrimSpace(text) == "" {
		return 0, nil
	}

	return d.evalText(text)
}

// showCalls runs SHOW CALLS [count]: a row per call frame, the VMS
// debugger's table (the console draws it). With no frame to show, as
// after the image has exited, it is %DEBUG-E-NOCALLS.
func (d *Debugger) showCalls(countText string) error {
	c := d.Machine

	if err := c.RequireInit(); err != nil {
		return err
	}

	if d.imageExited {
		return vmserrors.New(vmserrors.DBG_NOCALLS)
	}

	// The console reads the count in hexadecimal, so hand it the value
	// the debugger worked out in its own input radix.
	count, err := d.optionalNumber(countText)
	if err != nil {
		return err
	}

	text := ""
	if count != 0 {
		text = fmt.Sprintf("%X", count)
	}

	// A routine that the CALL command called ends the chain of frames:
	// the frame it was called on is the debugger's. Whether the rows
	// that follow are the debugger's table is asked before they are
	// shown.
	symbolic := len(d.callLevels()) > 0

	err = c.ShowCalls(text, true)
	if errors.Is(err, vmserrors.New(vmserrors.CLI_NOFRAMES)) {
		return vmserrors.New(vmserrors.DBG_NOCALLS)
	}

	if err != nil || !symbolic || count != 0 {
		return err
	}

	return d.showCallers()
}

// showCallers finishes SHOW CALLS at a stop inside a routine that the
// CALL command called: after the routine's own frames come a line that
// says so and the frames of the program that was stopped when CALL was
// typed, as VMS V7.1's debugger showed them (testdata/dbgcmd's
// call.dlg):
//
//	*DBGCMD          FACT                61               00000017         00000485
//	----- above routine called from DEBUG CALL command
//	*DBGCMD          START               33               00000002         00000402
//
// A CALL typed at such a stop has the same beneath it, innermost first.
// Nothing is added for a SHOW CALLS with a count (unconfirmed: VMS's
// was given none).
func (d *Debugger) showCallers() error {
	for n := len(d.openCalls) - 1; n >= 0; n-- {
		call := d.openCalls[n]
		if !call.program {
			continue
		}

		d.Machine.Printf("----- above routine called from DEBUG CALL command\n")

		if err := d.Machine.ShowCallsFrom(call.pc, call.fp); err != nil {
			return err
		}
	}

	return nil
}

// fieldAssignment splits one "field=value" clause of SET PSL or SET PTE
// at its first "=" and evaluates the value; a clause with no "=" is
// reported with status bad.
func (d *Debugger) fieldAssignment(clause string, bad uint32) (string, uint32, error) {
	field, value, ok := strings.Cut(clause, "=")
	if !ok {
		return "", 0, vmserrors.New(bad, clause)
	}

	v, err := d.evalText(value)
	if err != nil {
		return "", 0, err
	}

	return strings.TrimSpace(field), v, nil
}

// setPTE runs SET PTE address [TO address] field=value[,field=value...]
// (govax's own): the same changes to the page table entry of the page
// holding the address or, with TO, of every page from the first address
// through the second.
func (d *Dispatcher) setPTE(r *dcl.Result) error {
	dbg := d.Debugger
	text := strings.TrimSpace(r.String("CHANGES"))

	// The address is an expression that runs up to the first blank
	// outside parentheses; what follows is "TO address" and the changes.
	first, rest, _ := strings.Cut(text, " ")

	addr, err := dbg.evalText(first)
	if err != nil {
		return err
	}

	addrs := []uint32{addr}
	changes := strings.TrimSpace(rest)

	if word, tail, _ := strings.Cut(changes, " "); strings.EqualFold(word, "TO") {
		second, after, _ := strings.Cut(strings.TrimSpace(tail), " ")

		last, err := dbg.evalText(second)
		if err != nil {
			return err
		}

		changes = strings.TrimSpace(after)
		from, to := addr&^0x1FF, last&^0x1FF

		if to < from {
			return vmserrors.New(vmserrors.CLI_BADRANGE)
		}

		addrs = addrs[:0]
		for a := from; a <= to; a += 512 {
			addrs = append(addrs, a)
		}
	}

	if changes == "" {
		return vmserrors.New(vmserrors.CLI_BADSETSYNTAX, changes)
	}

	for _, a := range addrs {
		for _, clause := range splitTop(changes, ',') {
			if clause = strings.TrimSpace(clause); clause == "" {
				continue
			}

			field, v, err := dbg.fieldAssignment(clause, vmserrors.CLI_BADPTEFIELD)
			if err != nil {
				return err
			}

			if err := dbg.Machine.SetPTE(a, field, v); err != nil {
				return err
			}
		}
	}

	return nil
}
