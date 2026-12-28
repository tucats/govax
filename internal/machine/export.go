package machine

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/dbgsym"
	"github.com/tucats/govax/internal/disasm"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the surface the debugger (internal/debugger) reaches the
// console through. The debugger runs the program, but the console still
// owns what makes the machine a VMS one: image activation and rundown, the
// condition handling facility (CHF), the symbol tables and the loaded
// images' debug symbols, and the machine's lifetime. Like
// internal/corevms's export.go, the exported names the debugger needs and
// that have no other reason to be public are gathered here, so the
// boundary is visible in one place. (The engine, CPU, memory, output
// stream, and expression evaluator are exported fields and methods of
// Console already.)

// RequireInit reports the error a command gets when the machine hasn't
// been created yet (before INIT).
func (m *Machine) RequireInit() error { return m.requireInit() }

// LocationText is pc as STEP's "Stepped to" and a breakpoint's "Break at"
// show it: a symbolic name where the program has one, else the address
// in 8 hex digits.
func (m *Machine) LocationText(pc uint32) string { return m.locationText(pc, m.symbolRadix()) }

// LocationTextIn is LocationText with an offset in radix (16 or 10): the
// debugger's.
func (m *Machine) LocationTextIn(pc uint32, radix int) string { return m.locationText(pc, radix) }

// ExceptionName is the name of an exception (fault, trap, or interrupt)
// vector's code, as the console words it.
func (m *Machine) ExceptionName(code cpu.Exception) string { return exceptionName(code) }

// EvalWhole evaluates text, which must be one whole expression: anything
// left over after the expression is an error. It is how a command's
// address or value parameter becomes a number.
func (m *Machine) EvalWhole(text string) (uint32, error) {
	return m.EvalWholeIn(m.Radix, text)
}

// EvalWholeIn is EvalWhole with the radix a number without a prefix is read
// in: the debugger has a radix of its own (SET RADIX).
func (m *Machine) EvalWholeIn(radix int, text string) (uint32, error) {
	return m.EvalWholeMode(radix, text, false)
}

// EvalLocation is EvalWholeIn for the debugger's locations: a register's
// name is its register address (Evaluator.RegisterAddresses), and
// register says one was read, even when the evaluation failed.
func (m *Machine) EvalLocation(radix int, text string) (v uint32, register bool, err error) {
	ev := m.Evaluator()
	ev.Radix = radix
	ev.RegisterAddresses = true

	v, rest, err := ev.Eval(text)
	if err != nil {
		return 0, ev.RegisterUsed, debuggerSymbolError(err)
	}

	if extra := strings.TrimSpace(rest); extra != "" {
		if extra[0] == '.' || extra[0] == '(' {
			return 0, ev.RegisterUsed, vmserrors.New(vmserrors.DBG_MISOPEMIS, extra[:1])
		}

		return 0, ev.RegisterUsed, vmserrors.New(vmserrors.CLI_EXTRAPARAMETER, extra)
	}

	return v, ev.RegisterUsed, nil
}

// EvalDepositValue is the value of DEPOSIT's expression: EvalWholeMode's
// value, with a label in the code its longword contents (Evaluator.Labels).
func (m *Machine) EvalDepositValue(radix int, text string) (uint32, error) {
	ev := m.Evaluator()
	ev.Radix = radix
	ev.Value = true
	ev.Labels = true

	v, rest, err := ev.Eval(text)
	if err != nil {
		return 0, debuggerSymbolError(err)
	}

	if extra := strings.TrimSpace(rest); extra != "" {
		return 0, vmserrors.New(vmserrors.CLI_EXTRAPARAMETER, extra)
	}

	return v, nil
}

// EvalWholeMode is EvalWholeIn with the evaluator's Value mode chosen: true
// gives an expression's value, as EVALUATE shows it (a data label is its
// contents), and false its location, as EXAMINE and DEPOSIT take it (a
// data label is its address).
func (m *Machine) EvalWholeMode(radix int, text string, value bool) (uint32, error) {
	ev := m.Evaluator()
	ev.Radix = radix
	ev.Value = value

	v, rest, err := ev.Eval(text)
	if err != nil {
		return 0, debuggerSymbolError(err)
	}

	if extra := strings.TrimSpace(rest); extra != "" {
		// A blank ended the name, or a "(" MACRO's expressions don't have,
		// as VMS's debugger says of A .B and @N(AP) (testdata/dbg85's probe).
		if extra[0] == '.' || extra[0] == '(' {
			return 0, vmserrors.New(vmserrors.DBG_MISOPEMIS, extra[:1])
		}

		return 0, vmserrors.New(vmserrors.CLI_EXTRAPARAMETER, extra)
	}

	return v, nil
}

// debuggerSymbolError rewords an "undefined symbol" error of the
// expression evaluator the way the VMS debugger says it. The console's
// words are %CLI-E-UNDEFSYM, undefined symbol "X"; the debugger's are
// %DEBUG-E-NOSYMBOL, symbol 'X' is not in the symbol table (the probe's
// sessions show it for a name, a path name, and a %LINE alike). Any other
// error is returned as it is.
func debuggerSymbolError(err error) error {
	var ve vmserrors.VMSError

	if errors.As(err, &ve) && ve.Status == vmserrors.CLI_UNDEFSYM && len(ve.Arguments) > 0 {
		return vmserrors.New(vmserrors.DBG_NOSYMBOL, ve.Arguments[0])
	}

	return err
}

// ParseCall evaluates the parameters of a CALL command: the routine's
// address, and the arguments to pass it. In CALL's syntax the argument
// list "(a,b,...)" follows the routine either directly ("F(1,2)", part of
// the routine expression, which the evaluator leaves unconsumed in its
// remainder) or after a blank ("F (1,2)", which the grammar delivers as a
// separate parameter, arguments).
func (m *Machine) ParseCall(routine, arguments string) (addr uint32, args []uint32, err error) {
	addr, list, err := m.Evaluator().Eval(routine)
	if err != nil {
		return 0, nil, err
	}

	list = strings.TrimSpace(list + " " + arguments)
	if list == "" {
		return addr, nil, nil
	}

	if !strings.HasPrefix(list, "(") {
		return 0, nil, vmserrors.New(vmserrors.CLI_EXTRAPARAMETER, list)
	}

	args, list, err = m.callArguments(list[1:])
	if err != nil {
		return 0, nil, err
	}

	// Nothing may follow the argument list.
	if extra := strings.TrimSpace(list); extra != "" {
		return 0, nil, vmserrors.New(vmserrors.CLI_EXTRAPARAMETER, extra)
	}

	return addr, args, nil
}

// callArguments evaluates a CALL argument list, s being what follows its
// "(": expressions separated by commas, up to the closing ")". It returns
// the values and what follows the ")".
//
// Each argument is passed by value: the routine's argument list holds
// what the expression gives. That is what the VMS debugger's %VAL asks
// for, so an argument may be written "%VAL expression", as in VMS's
// "CALL FACT (%VAL 4)". A name's value is its address, so "CALL
// LIB$PUT_OUTPUT (MSG)" passes MSG by reference, VMS's default for a
// name. VMS's other forms (%REF, %DESCR, %ADDR, and a constant passed by
// reference in a temporary) aren't here.
func (m *Machine) callArguments(s string) ([]uint32, string, error) {
	var args []uint32

	ev := m.Evaluator()

	for {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, ")") {
			return args, s[1:], nil
		}

		if s == "" {
			return nil, "", vmserrors.New(vmserrors.CLI_INCOMPLETEARGS)
		}

		if len(args) > 0 {
			if !strings.HasPrefix(s, ",") {
				return nil, "", vmserrors.New(vmserrors.CLI_NEEDCOMMA)
			}

			s = s[1:]
		}

		s = trimValPrefix(s)

		v, rest, err := ev.Eval(s)
		if err != nil {
			return nil, "", err
		}

		args = append(args, v)
		s = rest
	}
}

// trimValPrefix takes a leading %VAL, in any case and followed by a
// blank or a parenthesis, off the argument that s starts with.
func trimValPrefix(s string) string {
	const val = "%VAL"

	t := strings.TrimSpace(s)
	if len(t) <= len(val) || !strings.EqualFold(t[:len(val)], val) {
		return s
	}

	if next := t[len(val)]; next != ' ' && next != '\t' && next != '(' {
		return s
	}

	return t[len(val):]
}

// ImageActive reports whether an image started by RUN is running, from its
// start until it exits (or the machine is reset).
func (m *Machine) ImageActive() bool { return m.imageActive }

// StatusText is a status value's message line, such as "%SYSTEM-S-NORMAL,
// normal successful completion".
func (m *Machine) StatusText(status uint32) string {
	if m.processOne == nil {
		return ""
	}

	return m.processOne.StatusText(status)
}

// RoutineEntry reports whether addr is the entry point of a routine in a
// loaded image's debug symbol table, one that starts with a two-byte entry
// mask (a CALLS/CALLG routine, as opposed to a JSB subroutine). The
// debugger sets a breakpoint "at routine X" *after* that mask: the mask is
// data (which registers the routine saves), not an instruction, so a stop
// there would be somewhere no instruction starts.
func (m *Machine) RoutineEntry(addr uint32) bool {
	prog := m.debugImageAt(addr)
	if prog == nil {
		// A routine of the library SET IMAGE made current, by its
		// global symbol table: SET BREAK MTH$SQRT stops past its entry
		// mask, "at routine MTH$SQRT" (testdata/rtl175's D02).
		_, ok := m.libraryEntryAt(addr)

		return ok
	}

	r, _, ok := prog.RoutineAt(addr)

	return ok && r.Address == addr && !r.NoCall
}

// RoutineExtent returns the first address and the size in bytes of the
// routine in a loaded image's debug symbol table that holds addr. ok is
// false where addr is in no routine the debugger knows. SET BREAK/RETURN
// uses it to know which RET instructions belong to a routine.
func (m *Machine) RoutineExtent(addr uint32) (start, size uint32, ok bool) {
	prog := m.debugImageAt(addr)
	if prog == nil {
		return 0, 0, false
	}

	r, _, found := prog.RoutineAt(addr)
	if !found {
		return 0, 0, false
	}

	return r.Address, r.Size, true
}

// LineStart reports whether pc is the first byte of a source line's code in
// a loaded image's line-number table. SET BREAK/LINE stops at each such
// address: the first instruction of every line the program runs.
func (m *Machine) LineStart(pc uint32) bool {
	prog := m.debugImageAt(pc)
	if prog == nil {
		return false
	}

	line, _, ok := prog.LineAt(pc)

	return ok && line.Address == pc
}

// DebugProgramAt returns the debug symbol table of the loaded image that
// holds addr, or nil when addr is in no image or its image has none. The
// debugger names data and registers' scopes from it.
func (m *Machine) DebugProgramAt(addr uint32) *dbgsym.Program { return m.debugImageAt(addr) }

// DebugPrograms returns the debug symbol table of each loaded image that
// has one, main image first.
func (m *Machine) DebugPrograms() []*dbgsym.Program {
	var out []*dbgsym.Program

	for _, icb := range m.debugImages().ICBList {
		if icb.Debug != nil {
			out = append(out, icb.Debug)
		}
	}

	return out
}

// ReadBytes reads n bytes of the machine's memory starting at virtual
// address addr, as the console's EXAMINE does: through kernel-mode
// translation, whatever mode the program last ran in. A page that can't
// be read is the debugger's %DEBUG-E-NOACCESSR for the first address that
// failed.
func (m *Machine) ReadBytes(addr, n uint32) ([]byte, error) {
	if err := m.requireInit(); err != nil {
		return nil, err
	}

	// n is often a size from the image's debug symbol table, which can say
	// anything: a byte of each page is read first, so a range past what the
	// program has fails at the first page it can't read before the buffer
	// for it is made (docs/SECURITY.md, S2-6).
	if n > 0 {
		last := uint64(addr) + uint64(n) - 1

		for p := uint64(addr); p <= last; p = p&^(vaxPageSize-1) + vaxPageSize {
			if _, err := m.loadSized(uint32(p), SizeByte); err != nil || p > 0xFFFFFFFF {
				return nil, vmserrors.New(vmserrors.DBG_NOACCESSR, uint32(p))
			}
		}
	}

	out := make([]byte, n)

	for i := range out {
		b, err := m.loadSized(addr+uint32(i), SizeByte)
		if err != nil {
			return nil, vmserrors.New(vmserrors.DBG_NOACCESSR, addr+uint32(i))
		}

		out[i] = byte(b)
	}

	return out, nil
}

// WriteBytes stores data into the machine's memory at virtual address
// addr, as DEPOSIT does (through kernel-mode translation, a byte at a
// time). It doesn't move the console's current deposit address.
//
// A page the program may read but not write (an image's code, linked
// NOWRT) is written anyway, as the VMS debugger's DEPOSIT writes it: the
// address is translated as a read, and the byte stored in the physical
// page it maps to. (The VMS debugger changes the page's protection for the
// write; govax leaves the protection as it is.) With paging on, the
// page's modify bit is set (markModified), so that the change outlives
// the page's leaving the working set: a read-only page of a mapped image
// would otherwise be clean, and read again from the image file once its
// frame went to another page (docs/planning/PHASE-66, question 3). A page that
// isn't there at all still fails, but for process 1's P0, whose missing
// pages are created first (ensureConsolePages).
//
// A process's debugger writes as its program does, in user mode
// (withDebugMode), and patches only what is the program's alone: a page
// it can read but not write is written as above if it is a private page
// of the process's own (its image's code, a shareable image mapped
// privately), and refused with %DEBUG-E-NOACCESSW if it is shared with
// other processes, as system space and a global section's pages are
// (docs/planning/PHASE-149 - debugger in any process.md, Decision 7), as
// is a page it can't read.
func (m *Machine) WriteBytes(addr uint32, data []byte) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	if err := m.ensureConsolePages(addr, uint32(len(data))); err != nil {
		return err
	}

	process := m.processDebugging()

	return m.withDebugMode(func() error {
		for i, b := range data {
			at := addr + uint32(i)

			err := m.Mem.StoreByte(m.CPU, at, b)
			if err == nil {
				continue
			}

			phys, readErr := m.Mem.ProbeTranslate(m.CPU, at, vm.AccessRead)

			switch {
			case process && (readErr != nil || m.sharedPage(at)):
				return vmserrors.New(vmserrors.DBG_NOACCESSW, at)
			case readErr != nil:
				return err
			}

			if err := m.Mem.StorePhysical(phys, []byte{b}); err != nil {
				return err
			}

			m.markModified(at)
		}

		return nil
	})
}

// sharedPage reports whether the page holding addr, in the process the
// CPU holds, may be mapped by other processes too: a page of system
// space, which every process shares, or one of a global section.
func (m *Machine) sharedPage(addr uint32) bool {
	const systemSpace = 0x80000000

	if addr >= systemSpace {
		return true
	}

	env := m.RunningProcess()

	return env != nil && env.GlobalSectionPage(addr)
}

// FormatPTE is a page table entry as EXAMINE/PTE shows it: the entry's
// value and its fields (valid, protection, modified, owner, and the
// physical address of its page frame).
func (m *Machine) FormatPTE(v uint32) string { return m.formatOne(0, SizePTE, v) }

// SetAccessMode switches the CPU to an access mode (kernel, executive,
// supervisor, or user), which also selects that mode's stack pointer; with
// interruptStack it switches to the interrupt stack instead, whatever the
// mode. It is SET MODE's access-mode half, which the debugger took over.
func (m *Machine) SetAccessMode(mode registers.AccessMode, interruptStack bool) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	m.Engine.SetModeStack(mode, interruptStack)

	return nil
}

// AccessModeName is the name of the CPU's current access mode (KERNEL,
// EXEC, SUPER, or USER), or "" before INIT has created the machine.
func (m *Machine) AccessModeName() string {
	if m.requireInit() != nil {
		return ""
	}

	return modeNames[m.CPU.PSL().CurMod()]
}

// ImageInfo describes one loaded image for the debugger's SHOW IMAGE.
type ImageInfo struct {
	// Name is the image's file name without directory, type, or version,
	// in upper case (DBGDIS for DUA0:[DIR]DBGDIS.EXE;1), as SHOW IMAGE
	// lists it.
	Name string

	// Base and End are the first and last addresses the image occupies.
	Base, End uint32

	// Main is true for the image RUN started, which SHOW IMAGE marks with
	// an asterisk.
	Main bool

	// Program is the image's debug symbol table, nil for an image linked
	// without one. An image whose symbols the debugger can use is one
	// that has one.
	Program *dbgsym.Program

	// File is the file the image was loaded from, as it was found (a
	// volume file's full specification, a host file's absolute path), and
	// Mapped whether it was mapped from it (with paging on) rather than
	// copied.
	File   string
	Mapped bool

	icb *ICB
}

// Images returns the loaded images, main image first, as the debugger's
// SHOW IMAGE lists them.
func (m *Machine) Images() []ImageInfo {
	out := make([]ImageInfo, 0)

	for _, icb := range m.debugImages().ICBList {
		// The image's first address is its lowest section's: the load
		// offset alone would include the unused page 0 below it.
		base := icb.Base

		first := true

		for _, isd := range icb.ISDList {
			// The user stack and global sections aren't part of the
			// image's own pages (imageLoad skips them too).
			if isdType(isd.Flags) == isdUsrStack || isd.Flags&isdGBL != 0 || isd.Pages == 0 {
				continue
			}

			if addr := icb.Base + uint32(isd.VPN)<<9; first || addr < base {
				base, first = addr, false
			}
		}

		file := icb.Spec.Name
		if file == "" {
			file = icb.File
		}

		out = append(out, ImageInfo{
			Name:    imageDisplayName(icb.File),
			Base:    base,
			End:     icb.End,
			Main:    icb.Flags&icbMain != 0,
			Program: icb.Debug,
			File:    file,
			Mapped:  icb.Mapped,
			icb:     icb,
		})
	}

	return out
}

// imageDisplayName reduces an image file specification to its bare name:
// the part after the last "]", ":", or "/", up to the first ".", in upper
// case.
func imageDisplayName(file string) string {
	if at := strings.LastIndexAny(file, "]:/"); at >= 0 {
		file = file[at+1:]
	}

	name, _, _ := strings.Cut(file, ".")

	return strings.ToUpper(name)
}

// SharedName names an address in a shareable image the program loaded, as
// the debugger's EXAMINE does: by a universal symbol, or SHARE$name+offset
// with the offset in radix (sharedSymbolizer).
func (m *Machine) SharedName(addr uint32, radix int) (string, bool) {
	return sharedSymbolizer{m: m, radix: radix}.Symbolize(addr)
}

// LanguageName is the name of the language a module's DST says it was
// written in, as the debugger shows it (MACRO).
func LanguageName(code uint32) string { return languageName(code) }

// HasSymbol reports whether the machine's symbol table (not the
// program's debug symbols) has a symbol matching name, which may contain
// the VMS wildcards; the assembler's predefined system symbols count, as
// they do in SHOW SYMBOL's listings.
func (m *Machine) HasSymbol(name string) bool {
	if lnm.HasWildcards(name) {
		return len(m.listSymbols(name, false)) > 0
	}

	if _, ok := m.Symbols.Find(name); ok {
		return true
	}

	_, ok := asm.BuiltinSymbol(name)

	return ok
}

// EntryMaskText describes the word at addr as a routine's entry mask, as
// the debugger's EXAMINE of a routine shows it ("entry mask ^M<R2,R3,R4>"),
// when addr is the start of a routine that is called (CALLS or CALLG), and
// so begins with one. A VAX routine starts with a 16-bit mask of the
// registers it saves; ok is false for any other address.
func (m *Machine) EntryMaskText(addr uint32) (text string, ok bool) {
	name, isEntry := m.entryAt(addr)
	if !isEntry {
		return "", false
	}

	dec := disasm.EntryMask(memByteReader{m: m}, addr, name)

	return dec.Format(disasm.Options{Style: disasm.StyleDebugger}), true
}

// ProcessOne is process 1, the console's own (nil before INIT), and
// ProcessOneLogicals its logical names, which outlive it.
func (m *Machine) ProcessOne() *corevms.Environment { return m.processOne }

// ProcessOneLogicals is process 1's logical-name database.
func (m *Machine) ProcessOneLogicals() *lnm.Database { return m.processOneLogicals }

// KernelPlaced says ASM has defined EXE$INITIALIZE, the microkernel's
// entry: from then on the console's ASM command refuses, and ASM is the
// debugger's.
func (m *Machine) KernelPlaced() bool { return m.kernelPlaced }

// TakeLimitStop returns the limit error (cpu.ErrInstructionLimitExceeded
// or ErrTimeLimitExceeded) that most recently stopped a run, recorded by
// ReportStop, and forgets it.
func (m *Machine) TakeLimitStop() error {
	err := m.limitStop
	m.limitStop = nil

	return err
}

// P1Stub is the address of env's stub for the P1 vector's routine name
// (SYS$EXIT, ...), and true; false if it has none.
func (m *Machine) P1Stub(env *corevms.Environment, name string) (uint32, bool) {
	return m.ImageState(env).p1Stub(name)
}

// StoreBytesIn writes data at addr in env's address space (process 1's
// for nil), with kernel access.
func (m *Machine) StoreBytesIn(env *corevms.Environment, addr uint32, data []byte) error {
	return m.ImageState(env).storeBytes(addr, data)
}

// OtherImageCount is the number of processes other than process 1 whose
// image state the machine keeps (ImageState).
func (m *Machine) OtherImageCount() int { return len(m.otherImages) }

// SetImageActive says whether an image process 1's RUN started is running
// (or stopped), whose return is its image exit (ImageActive): RUN sets
// it; a test may, to stand for RUN.
func (m *Machine) SetImageActive(on bool) { m.imageActive = on }

// DebuggedImageStatus returns the exit status of the image RUN started
// under the debugger, and whether it exited, which RUN, returned long
// before, didn't report; asking forgets it. The debugger's EXIT makes it
// RUN's status.
func (m *Machine) DebuggedImageStatus() (uint32, bool) {
	status, ended := m.imageStatus, m.imageEnded
	m.imageEnded = false

	return status, ended
}

// AsmSession is the ASM command's assembler session, nil until the first
// ASM after INIT or VMINIT; ResetAsmSession forgets it, so the next ASM
// starts a new one.
func (m *Machine) AsmSession() *asm.Assembler { return m.asmSession }

// ResetAsmSession forgets the ASM command's assembler session.
func (m *Machine) ResetAsmSession() { m.asmSession = nil }

// S0Free is the first S0 address past every region VMINIT reserves, where
// a live ASM session's S0 content starts.
func (m *Machine) S0Free() uint32 { return m.s0Free }

// markModified sets the modify bit of the current process's P0 or P1
// page at addr, which WriteBytes just wrote past its protection, with
// paging on; with it off a page never leaves memory, so nothing is
// needed.
func (m *Machine) markModified(addr uint32) {
	if m.Mem.Paging() == nil || addr >= 0x80000000 {
		return
	}

	_, _, pte, err := m.Mem.LookupPTE(m.CPU, addr)
	if err != nil || !pte.Valid() || pte.Modified() {
		return
	}

	pte.SetModified(true)
	_ = m.Mem.StorePTE(m.CPU, addr, pte)
}
