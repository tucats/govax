package machine

import (
	"strings"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// Assemble implements the batch form of the ASM <filename> command:
// reads path and assembles it into the console's persistent ASM
// session (c.asmSession, created fresh on first use after each VMINIT —
// see machine.go's doc comment on why multiple ASM commands
// in a row must share one assembler: a later file can reference an earlier
// one's labels, e.g. hello.asm's "@#lib$put_output" resolving to
// kernel.asm's own .ENTRY lib$put_output once kernel.asm has been ASMed
// first). Deposits the resulting P0 and S0 bytes into live memory (requires
// INIT/VMINIT, exactly like RUN's own precondition), and merges the
// session's own symbols so far (asm.Assembler.Symbols -- labels, .ENTRY
// points, .SET values, excluding the fixed builtin set every assembly
// starts with) into Console.Symbols, the same table EXAMINE/DEPOSIT/CALL's
// expression evaluator consults, so a freshly assembled program's own
// labels are immediately usable by name.
//
// This is the batch "ASM <filename>" form. The bare, no-filename form that
// puts the console into interactive line-at-a-time assembler mode is
// AssembleBegin/AssembleInteractiveLine (docs/planning/PHASE-19 - ASM REPL.md); both
// forms share the same persistent asmSession, ensureAsmSession/depositAsmImage/
// mergeAsmSymbols helpers below, so a file assembled in one form can be
// continued in the other.
//
// Returns the assembler's own Entry() result, so asmCommand (commands.go)
// can replicate  "if ASM_ENTRY, push_command(CALL __ENTRY)" behavior: a
// program whose .END named an explicit start address is invoked
// immediately afterward, with no arguments, exactly as the reference
// tool's own post-command hook does.
func (m *Machine) Assemble(path string) (entryAddr uint32, hasEntry bool, err error) {
	if err := m.requireInit(); err != nil {
		return 0, false, err
	}

	// The file is a volume file or a host one, by consolefile.go's rules.
	src, err := m.readConsoleFile(path, true)
	if err != nil {
		return 0, false, err
	}

	a := m.ensureAsmSession()

	// .INCLUDE names (e.g. kernel.asm's own "ssdef.asm") are looked for
	// beside the file being assembled, on its side, volume or host
	// (includeReader), then through m.Paths' search directories and
	// built-in files (docs/planning/PHASE-15 - host system ux.md). This replaces
	// ensureAsmSession's directory-less default every call, so a session shared
	// across several ASM <file> commands always resolves .INCLUDE relative to
	// whichever file is being assembled.
	a.SetIncludeResolver(m.includeReader(src.loc))

	if _, err := a.Assemble(string(src.data)); err != nil {
		return 0, false, vmserrors.Wrap(vmserrors.CLI_ASSEMBLING, vmserrors.AsReason(err), src.name)
	}

	if err := m.depositAsmImage(a); err != nil {
		return 0, false, vmserrors.Wrap(vmserrors.CLI_DEPOSITING, vmserrors.AsReason(err), src.name)
	}

	m.mergeAsmSymbols(a)

	addr, ok := a.TakeEntry()

	return addr, ok, nil
}

// ensureAsmSession returns the console's persistent ASM session, lazily
// creating one on first use after each VMINIT/ZERO — see asmSession's own
// doc comment (machine.go) for why one Assembler is shared across every
// "ASM <file>"/interactive-mode command in a row.
func (m *Machine) ensureAsmSession() *asm.Assembler {
	if m.asmSession == nil {
		// Pass down the console's verbose flag to the assember
		m.asmSession = asm.New(m.Verbose)

		// vax.console.deposit is one shared "current address" register in
		// the reference tool -- EXAMINE/DEPOSIT/interactive-ASM all read
		// and advance the same field. This port tracks it as
		// Console.DepositAddr; seed a freshly created session from it
		// (rather than the assembler package's own hardcoded default)
		// so e.g. "DEP 4000" then a bare "ASM" starts assembling where the
		// user just pointed, matching the reference tool. Existing batch
		// "ASM <file>" behavior is unaffected when DepositAddr is still at
		// its post-VMINIT default, since that default already equals the
		// assembler's own (0x200).
		m.asmSession.SetOrigin(m.DepositAddr)
		// See s0Free's doc comment: the assembler's literal default S0
		// origin (0x80000000) collides with this live VM's own S0 page
		// table, which is mapped starting at that exact virtual address.
		m.asmSession.SetS0Origin(m.s0Free)
		// .SCB/.VECTOR compute their target address from the assembler's
		// own configured SCBB (pseudoSCB writes to 0x80000000+scbb+code),
		// which must match the live SCBB privileged register VMINIT set --
		// otherwise a kernel.asm .SCB entry lands at a physical address
		// the CPU's own exception dispatch never actually consults,
		// leaving every real exception vector reading whatever garbage
		// happens to be at the live SCBB instead.
		m.asmSession.SetSCBB(m.CPU.PR(registers.SCBB))
		// A directory-less default .INCLUDE resolver for interactive mode,
		// which has no "current file" of its own to bias the search with
		// (unlike Assemble's own per-file reader above): a bare name goes
		// to m.Paths, a VMS specification to its volume.
		m.asmSession.SetIncludeResolver(m.includeReader(rms.FileLocation{Host: true}))
	}

	return m.asmSession
}

// depositAsmImage stores everything a's assembled so far into live memory:
// the P0 program, any S0 data (.REGION), and the .SCB/.VECTOR page --
// shared by both the batch "ASM <file>" form and interactive-mode's own
// per-statement loop, since either can extend any of these regions.
func (m *Machine) depositAsmImage(a *asm.Assembler) error {
	if p0 := a.Bytes(); len(p0) > 0 {
		// With paging on, P0 has only the pages something created: the
		// program's are made now, P0 growing to hold them.
		if err := m.ensureConsolePages(a.Origin(), uint32(len(p0))); err != nil {
			return err
		}

		if err := m.storeBytes(a.Origin(), p0); err != nil {
			return err
		}
	}

	if s0 := a.BytesRange(a.S0Origin(), a.S0End()); len(s0) > 0 {
		// Those S0 pages are no longer free for new processes'
		// structures, and with paging on they get frames now: the pool's
		// pages have none until they're claimed.
		if err := m.processOne.ClaimS0(a.S0End()); err != nil {
			return err
		}

		if err := m.storeBytes(a.S0Origin(), s0); err != nil {
			return err
		}
	}

	// .SCB/.VECTOR poke a longword directly at 0x80000000+SCBB+code (see
	// pseudoSCB), a fixed address in VMINIT's own dedicated SCB page --
	// deliberately *below* S0Origin (kernel.asm's own code starts past the
	// SCB page, not inside it), so it falls outside the BytesRange above
	// and would otherwise sit forever in the assembler's own image buffer,
	// never reaching live memory. Depositing this page on every call is
	// harmless (idempotent) even when nothing has written a .SCB entry.
	scbb := 0x80000000 + m.CPU.PR(registers.SCBB)
	if scb := a.BytesRange(scbb, scbb+512); len(scb) > 0 {
		if err := m.storeBytes(scbb, scb); err != nil {
			return err
		}
	}

	// .P1VECTOR's trampolines live in P1 space (see internal/vmsdef's
	// fixed VMS addresses), well outside both the P0 range Bytes() returns
	// and the S0 range above — the same "fixed address outside the normal
	// regions" case the SCB page above is, just reported by the assembler
	// itself (P1VectorRange) rather than derived from a live register, since
	// .P1VECTOR's range isn't known ahead of time the way .SCB/.VECTOR's is.
	if base, end, ok := a.P1VectorRange(); ok {
		if p1 := a.BytesRange(base, end); len(p1) > 0 {
			if err := m.storeBytes(base, p1); err != nil {
				return err
			}

			// Every process maps these same physical pages as its own P1
			// vector (corevms.ShareP1), so they're written once, here.
			if err := m.processOne.ShareP1(base, end); err != nil {
				return err
			}
		}
	}

	return nil
}

// mergeAsmSymbols merges every symbol a has defined so far into
// Console.Symbols (the table EXAMINE/DEPOSIT/CALL's expression evaluator
// consults), so a freshly assembled label is immediately usable by name --
// shared by the batch and interactive-mode forms alike.
func (m *Machine) mergeAsmSymbols(a *asm.Assembler) {
	for _, s := range a.Symbols().All() {
		kind := SymbolUser
		if strings.ContainsRune(s.Name, '$') {
			kind = SymbolSystem
		}

		if s.IsEntry() {
			m.Symbols.SetEntry(s.Name, s.Value, kind)
		} else {
			m.Symbols.Set(s.Name, s.Value, kind)
		}

		if strings.EqualFold(s.Name, "EXE$INITIALIZE") {
			m.kernelPlaced = true
		}
	}
}

// InAssemblerMode reports whether a bare "ASM" command has put the console
// into interactive assembler-mode (docs/planning/PHASE-19 - ASM REPL.md) --
// Dispatcher.Dispatch consults this ahead of normal verb-table lookup, and the
// console's reading loop (console.PromptMode) consults it to switch to "ASM> ",
// both matching the reference tool.
func (m *Machine) InAssemblerMode() bool { return m.assemblerMode }

// AssembleBegin implements the bare "ASM" (no filename) command: puts the
// console into interactive assembler mode, matching console_asm's own
// isend(*p) branch. Every subsequent line reaching Dispatcher.Dispatch is
// handed to AssembleInteractiveLine instead of the normal command table
// until a bare or dotted END statement ends the mode.
func (m *Machine) AssembleBegin() error {
	if err := m.requireInit(); err != nil {
		return err
	}

	m.ensureAsmSession().BeginInteractive()
	m.assemblerMode = true

	return nil
}

// AssembleInteractiveLine assembles one line typed while InAssemblerMode is
// true, matching assemble()'s own role as console_dispatch's direct hand-off
// target while vax.console.assembler_mode is set. A statement error is
// returned for display but does *not* exit assembler mode -- matching the
// reference tool, where a typo stays correctable rather than dropping back
// to the ordinary command prompt. Once END/.END stops assembly, assembler
// mode is turned back off and any unresolved forward references are warned
// about (ASM_WARNFORWARD, on by default); entryAddr/hasEntry then report
// whether an entry address was named, exactly like Assemble's own
// TakeEntry-based return, so the caller can issue the same one-shot
// "CALL __ENTRY" the reference tool's post-command hook does.
func (m *Machine) AssembleInteractiveLine(line string) (done bool, entryAddr uint32, hasEntry bool, err error) {
	a := m.ensureAsmSession()

	done, err = a.AssembleLine(line)
	if err != nil {
		return false, 0, false, vmserrors.Wrap(vmserrors.CLI_ASSEMBLING, vmserrors.AsReason(err), "ASM")
	}

	if err := m.depositAsmImage(a); err != nil {
		return false, 0, false, vmserrors.Wrap(vmserrors.CLI_DEPOSITING, vmserrors.AsReason(err), "ASM")
	}

	m.mergeAsmSymbols(a)
	m.DepositAddr = a.Deposit()

	if !done {
		return false, 0, false, nil
	}

	m.assemblerMode = false

	if a.HasUnresolvedSymbols() {
		m.Printf("%%There are unresolved forward references\n")
	}

	entryAddr, hasEntry = a.TakeEntry()

	return true, entryAddr, hasEntry, nil
}

// AssembleLine is one line of interactive ASM (AssembleBegin's mode): it
// assembles the statement, and when a dotted or bare END ends the mode
// with an entry address, calls it, as ASM <file> does.
func (m *Machine) AssembleLine(line string) error {
	done, entryAddr, hasEntry, err := m.AssembleInteractiveLine(line)
	if err != nil {
		return err
	}

	if done && hasEntry {
		return m.Call(entryAddr, false)
	}

	return nil
}
