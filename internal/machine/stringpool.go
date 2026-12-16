package machine

import (
	"encoding/binary"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmserrors"
)

// The console's string pool in a multiuser system (docs/SECURITY.md,
// finding S1-12).
//
// VMINIT maps a few pages of system space, CONSOLE$STRINGPOOL, readable
// and writable by every access mode: the expression evaluator builds a
// string descriptor there for each quoted string in a console or
// debugger expression. The pool dates from before govax had DCL and
// users. In a multiuser system it is shared by every process: one user's
// program can read what the operator's expressions left there, or write
// a forged descriptor for another's, and it was the landing place the
// survey's chain of CHMK calls needed (S1-3). So a multiuser system
// closes it when process 1 becomes the job controller: its contents are
// cleared, its pages made kernel-only (no other mode may read or write
// them), and a quoted string in an expression is refused
// (CLI_POOLCLOSED). Single-user govax keeps it as it was.

// CloseStringPool closes the console's string pool (this file's opening
// comment). A machine with no pool (no VMINIT yet) has nothing to close.
// The pages' PTEs are changed through their physical addresses, as the
// pager's own changes are, and the translation buffer is flushed.
func (m *Machine) CloseStringPool() error {
	base, okBase := m.Symbols.Get("CONSOLE$STRINGPOOL_BASE")
	size, okSize := m.Symbols.Get("CONSOLE$STRINGPOOL_SIZE")

	m.stringPoolClosed = true

	if !okBase || !okSize || size == 0 {
		return nil
	}

	m.Symbols.Set("CONSOLE$STRINGPOOL", base, SymbolSystem)

	sbr := m.CPU.PR(registers.SBR)

	for off := uint32(0); off < size; off += 512 {
		pteAddr := sbr + ((base-0x80000000+off)>>9)*4

		raw := make([]byte, 4)
		if err := m.Mem.LoadPhysical(pteAddr, raw); err != nil {
			return err
		}

		pte := vm.PTE(binary.LittleEndian.Uint32(raw))

		// The page's contents go first, through its frame, whatever its
		// protection.
		if pte.Valid() {
			if err := m.Mem.StorePhysical(pte.PFN()<<9, make([]byte, 512)); err != nil {
				return err
			}
		}

		pte.SetProtection(vm.ProtKW)
		binary.LittleEndian.PutUint32(raw, uint32(pte))

		if err := m.Mem.StorePhysical(pteAddr, raw); err != nil {
			return err
		}
	}

	m.Mem.InvalidateTB()

	return nil
}

// StringPoolClosed reports whether CloseStringPool has closed the pool.
func (m *Machine) StringPoolClosed() bool { return m.stringPoolClosed }

// errPoolClosed is the refusal of a quoted string once the pool is closed.
func errPoolClosed() error { return vmserrors.New(vmserrors.CLI_POOLCLOSED) }
