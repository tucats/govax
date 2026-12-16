package machine

import (
	"time"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/vmserrors"
)

// SetRunLimits records govax's --instruction-limit and --time-limit
// options, the most instructions and the longest host time one run of the
// VAX may take (0 is no limit). They don't take effect at once: see
// ApplyRunLimits, and the fields' comment in machine.go on why.
func (m *Machine) SetRunLimits(instructions int, duration time.Duration) {
	m.instructionLimit = instructions
	m.timeLimit = duration
}

// ApplyRunLimits puts the limits SetRunLimits recorded onto the Engine,
// so every run from now on is held to them. govax calls it once the boot
// script is done, before the interactive prompt; RunCommandLine calls
// it before the one-shot command.
func (m *Machine) ApplyRunLimits() {
	if m.Engine != nil {
		m.Engine.SetLimits(m.instructionLimit, m.timeLimit)
	}
}

// ClearSymbol implements the debugger's CANCEL (or CLEAR) SYMBOL: a
// specific name, or every user symbol (/ALL). Its /TEMPORARY distinction
// is ClearSymbolTemporary, below.
func (m *Machine) ClearSymbol(name string, all bool) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	if all {
		m.Symbols.ClearAll()

		return nil
	}

	m.Symbols.Delete(name)

	return nil
}

// ClearSymbolTemporary implements the debugger's CANCEL SYMBOL/TEMPORARY.
func (m *Machine) ClearSymbolTemporary() error {
	if err := m.requireInit(); err != nil {
		return err
	}

	m.Symbols.ClearTemporary()

	return nil
}

// ClearString implements the debugger's CANCEL (or CLEAR) STRINGS: resets CONSOLE$STRINGPOOL
// back to CONSOLE$STRINGPOOL_BASE and zeroes the pool's backing
// storage — the write side of ShowString, requiring the
// same booted-microkernel symbols.
func (m *Machine) ClearString() error {
	if err := m.requireInit(); err != nil {
		return err
	}

	if m.stringPoolClosed {
		return errPoolClosed()
	}

	base, ok := m.Symbols.Get("CONSOLE$STRINGPOOL_BASE")
	if !ok {
		return vmserrors.New(vmserrors.CLI_NOSTRINGPOOL)
	}

	size, ok := m.Symbols.Get("CONSOLE$STRINGPOOL_SIZE")
	if !ok {
		return vmserrors.New(vmserrors.CLI_NOPOOLSIZE)
	}

	m.Symbols.Set("CONSOLE$STRINGPOOL", base, SymbolSystem)

	return m.Mem.Store(m.CPU, base, make([]byte, size))
}

// ClearTB implements CLEAR TB: a full translation-buffer flush plus a
// reset of its tries/hits/pflushes counters — tb_flush itself and the
// sequential translation cache's own try/hit counters are deliberately
// left alone.
func (m *Machine) ClearTB() error {
	if err := m.requireInit(); err != nil {
		return err
	}

	m.Mem.InvalidateTB()
	m.Mem.ResetTBCounters()

	return nil
}

// ClearInterrupt implements CLEAR INTERRUPT <id>. It removes every
// queued interrupt whose code matches id.
func (m *Machine) ClearInterrupt(code uint32) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	n := m.Engine.ClearInterrupt(cpu.Exception(code))

	plural := "s"
	if n == 1 {
		plural = ""
	}

	m.Printf("\tCleared %d pending interrupt%s\n", n, plural)

	return nil
}

// ClearAllInterrupts implements CLEAR INTERRUPT/ALL: empties the
// interrupt queue and cancels any immediately-pending interrupt.
func (m *Machine) ClearAllInterrupts() error {
	if err := m.requireInit(); err != nil {
		return err
	}

	n := m.Engine.ClearAllInterrupts()

	plural := "s"
	if n == 1 {
		plural = ""
	}

	m.Printf("\tCleared %d pending interrupt%s\n", n, plural)

	return nil
}
