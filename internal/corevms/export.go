package corevms

import (
	"errors"
	"fmt"
	"slices"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
)

// What an RTL package needs from the Environment
// (docs/planning/PHASE-34 - CREATE DIR.md, subtask 10). The routines of a
// shareable image like LIBRTL.EXE live in a package of their own
// (internal/librtl); the process they run in -- its CPU and memory, its call
// frames and condition dispatcher, its heap --
// stays here, and these methods are that package's way in. Each is the
// smallest operation a documented routine is built from, not the routine
// itself.

// CPU is the processor the process runs on.
func (env *Environment) CPU() *registers.CPU { return env.cpu }

// Memory is the process's address space.
func (env *Environment) Memory() *vm.Memory { return env.mem }

// Shims is the table of XFC$SHIM routines: an RTL package registers its
// routines here (the console does it for each new System). Because
// Environment embeds *System, env.Shims() reaches it too.
func (sys *System) Shims() *ShimTable { return sys.shims }

// Signal signals the condition whose argument list (condition value,
// argument count, FAO arguments) is argv, as LIB$SIGNAL does -- or
// LIB$STOP, with stop, which forces SEVERE and can't be continued. The
// running shim's stub must be a CallerR0Stub, which leaves the caller's R0
// on top of the stack. See signal.go.
func (env *Environment) Signal(argv []uint32, stop bool) (uint32, error) {
	kind := kindSignal
	if stop {
		kind = kindStop
	}

	r0, err := env.mem.LoadLongword(env.cpu, env.cpu.GPR(registers.SP))
	if err != nil {
		return 0, err
	}

	return env.signal(kind, argv, r0, false)
}

// SignalFailure signals the condition argv describes, as Signal does, for
// a routine that fails by signaling rather than by returning a status: an
// access violation in its own code, say, which on VMS is the hardware's
// exception. If a handler continues the condition, the routine returns
// status (in R0) to its caller. A routine its library's image reached
// raises the condition in the library (signal).
func (env *Environment) SignalFailure(argv []uint32, status uint32) (uint32, error) {
	return env.signal(kindSignal, argv, status, true)
}

// CallerPC returns the address the running shim's call returns to: the
// "user PC" a mathematics routine's condition message reports.
func (env *Environment) CallerPC() (uint32, error) {
	_, pc, _, err := env.callerState()

	return pc, err
}

// CallerFU reports whether the running shim's caller has floating
// underflow faults enabled (PSW bit FU, which a program sets with BISPSW).
// A mathematics routine's result too small to represent is an error only
// for a caller that asked to hear of it.
func (env *Environment) CallerFU() (bool, error) {
	_, _, maskPSW, err := env.callerState()

	return registers.PSL(maskPSW & 0xFFFF).FU(), err
}

// StopCondition marks the condition being dispatched whose signal array is at
// sig as one that can't be continued, as LIB$SIG_TO_STOP does; a condition with
// no dispatch in progress, an array the program made, is left alone.
func (env *Environment) StopCondition(sig uint32) {
	for _, d := range env.Process.conditions {
		if d.sig == sig {
			d.stopped = true
		}
	}
}

// CallerHandler returns the condition handler of the frame of the procedure
// that called the running shim. name is the routine's, for errors.
func (env *Environment) CallerHandler(name string) (uint32, error) {
	return env.callerHandler(name)
}

// SetCallerHandler makes handler (0 for none) the condition handler of the
// frame of the procedure that called the running shim, returning the one
// it replaces. name is the routine's, for errors.
func (env *Environment) SetCallerHandler(name string, handler uint32) (uint32, error) {
	return env.setCallerHandler(name, handler)
}

// ConditionToReturn turns the condition being handled into a return
// status, as LIB$SIG_TO_RET does: it stores the condition value as the
// mechanism array's R0 and unwinds to the caller of the procedure that
// established the handler. sig and mech are the handler's signal and
// mechanism array addresses. It returns SS$_NORMAL, SS$_NOSIGNAL when no
// condition is being handled, or $UNWIND's error status. See unwind.go.
func (env *Environment) ConditionToReturn(sig, mech uint32) (uint32, error) {
	return env.conditionToReturn(sig, mech)
}

// AllocateVM allocates size bytes of the image's default zone for
// LIBRTL's own blocks, returning the block's address, or 0 when P0 has
// no room. The zone is the one DECC$MALLOC and LIB$GET_VM's zone 0 use
// (memory.go).
func (env *Environment) AllocateVM(size uint32) (uint32, error) {
	z, err := env.defaultZone()

	return env.allocate(z, err, size), nil
}

// FreeVM frees the default zone's block that starts at addr, reporting
// false if no block starts there.
func (env *Environment) FreeVM(addr uint32) bool {
	_, ok := env.release(env.defaultHeap, addr)

	return ok
}

// AllocateString allocates size bytes of the image's string zone for a
// dynamic string's text, as AllocateVM does the default zone's. VMS 7.1
// counts it in LIB$STAT_VM's figures as a LIB$GET_VM of its bytes
// (testdata/lib59).
func (env *Environment) AllocateString(size uint32) (uint32, error) {
	z, err := env.stringZone()

	addr := env.allocate(z, err, size)
	if addr != 0 {
		env.vmCounts.Gets++
		env.vmCounts.Bytes += z.zone.Nominal(max(size, 1))
	}

	return addr, nil
}

// FreeString frees the string zone's block that starts at addr,
// reporting false if no block starts there. VMS 7.1 takes its bytes off
// LIB$STAT_VM's figures, but doesn't count the call (testdata/lib59).
func (env *Environment) FreeString(addr uint32) bool {
	n, ok := env.release(env.stringHeap, addr)
	if ok {
		env.vmCounts.Bytes -= n
	}

	return ok
}

// DefaultZoneID and StringZoneID return the IDs of the image's default
// zone and string zone (making them if the image hasn't allocated yet),
// or 0 when P0 has no room for them.
func (env *Environment) DefaultZoneID() uint32 {
	if z, err := env.defaultZone(); err == nil {
		return z.id
	}

	return 0
}

func (env *Environment) StringZoneID() uint32 {
	if z, err := env.stringZone(); err == nil {
		return z.id
	}

	return 0
}

// GetVMPages allocates n contiguous pages from the image's page pool
// for LIB$GET_VM_PAGE, returning the first one's address. The pages are
// P0's, so user-mode read/write whatever mode asks (the 5.0 LIB$ manual),
// and demand-zero until first touched. The error is vmheap.ErrBadSize
// for n of 0, or vmheap.ErrNoMemory when P0 has no room (memory.go).
func (env *Environment) GetVMPages(n uint32) (uint32, error) {
	return env.pagePool().Allocate(n)
}

// FreeVMPages returns n pages starting at addr to the image's page pool
// for LIB$FREE_VM_PAGE. The error is vmheap.ErrBadSize for n of 0, or
// vmheap.ErrBadAddress for pages that aren't all allocated (or an addr
// not on a page boundary, or a zone's pages); nothing is freed then.
func (env *Environment) FreeVMPages(n, addr uint32) error {
	return env.pagePool().Free(n, addr)
}

// PageStatistics returns LIB$STAT_VM's page figures for the image's page
// pool: the requests for pages it has satisfied, the frees it has taken,
// and the pages allocated now. A zone's areas count with the program's
// pages, since a zone without page routines of its own takes them as
// LIB$GET_VM_PAGE does (vmheap.PagePool's Calls). All are 0 before the
// image's first use of the pool.
func (env *Environment) PageStatistics() (gets, frees, pages uint32) {
	if env.heapPages == nil {
		return 0, 0, 0
	}

	gets, frees = env.heapPages.Calls()

	return gets, frees, env.heapPages.AllocatedPages()
}

// BlockSize returns the size of the default zone's block that starts at
// addr, as allocated (rounded up from what was asked for), and whether a
// block starts there.
func (env *Environment) BlockSize(addr uint32) (uint32, bool) {
	return blockSize(env.defaultHeap, addr)
}

// StringSize is BlockSize for the string zone: a dynamic string's
// storage is kept when it's big enough for a new value (LIB$SGET1_DD),
// so the RTL asks.
func (env *Environment) StringSize(addr uint32) (uint32, bool) {
	return blockSize(env.stringHeap, addr)
}

// WriteOutput writes s to the process's output stream (the console
// terminal, which SYS$OUTPUT names), as it is: a caller that wants a line
// ends s with a newline.
func (env *Environment) WriteOutput(s string) { env.writeConsole(s) }

// OutputDiscarded reports whether Ctrl/O is on at the process's
// terminal: what is written there now is thrown away (SS$_CONTROLO).
// False for a terminal that isn't driven.
func (env *Environment) OutputDiscarded() bool {
	t := env.terminal
	if t == nil || t.drv == nil {
		return false
	}

	t.drv.mu.Lock()
	defer t.drv.mu.Unlock()

	return t.drv.discard && !t.drv.hung
}

// WriteOutputRaw writes s to the process's terminal unformatted, as a
// write with IO$M_NOFORMAT is: no CR added before a LF, no tabs made
// spaces, no row wrapped at the width. A screen's writes need it: they
// move the cursor with escape sequences, which the driver's column
// doesn't follow (EDT's screen, docs/planning/PHASE-169 - EDT screen.md).
func (env *Environment) WriteOutputRaw(s string) {
	if env.terminal != nil {
		env.terminal.writeRaw(s)
	}
}

// ReadInputLine reads a line of at most maxLen bytes from SYS$INPUT, as
// LIB$GET_INPUT does. When SYS$INPUT leads to a process-permanent file
// that isn't the terminal, the line is its stream's next record, with no
// prompt (ppfstart.go); ok is false at its end, or when it can't be read.
// Otherwise it is readTerminalInput's.
func (env *Environment) ReadInputLine(prompt string, maxLen int) (line string, ok bool, err error) {
	return env.readPermanentLine("SYS$INPUT", prompt, maxLen, TerminalReadOptions{})
}

// TerminalReadOptions are what a command interpreter gives its reads of
// the terminal: its recall buffer, and a command RECALL put back
// (docs/planning/PHASE-143 - terminal line editing.md, Decisions 6 and
// 7).
type TerminalReadOptions struct {
	// Recall is the lines the read recalls (Ctrl/B, the arrows), the
	// oldest first: the CLI's recall buffer. Nil, a driven terminal
	// recalls its own last line.
	Recall []string

	// Initial is the text the line starts with. On a driven terminal it is
	// the editor's, to be edited; on one the host edits, it is written
	// after the prompt, and what is typed is added to its end (govax's
	// choice: the host's driver can't edit text it didn't read).
	Initial string

	// NoEcho reads without echoing what is typed, as IO$M_NOECHO does:
	// a password (SET PASSWORD). On a driven terminal the line isn't
	// kept for the terminal's own recall, and with no Recall the read
	// recalls nothing; Up and Down end it, as Return does (ttline). A
	// terminal the host edits echoes as the host's driver does.
	NoEcho bool

	// Command is DCL's read of a command line: on a driven terminal its
	// prompt is written as VMS's DCL writes one, with a NUL before it.
	// PlainPrompt writes the prompt as it is, with no carriage return
	// before it, as VMS writes a $QIO read's (SET PASSWORD's). Otherwise
	// a driven terminal writes a line read's prompt after a carriage
	// return, as RMS's prompts are written (docs/planning/PHASE-177 -
	// connections.md, subtask 3).
	Command, PlainPrompt bool

	// Debugger is the debugger's read of a command at DBG>: on a driven
	// terminal its prompt is written as VMS's debugger writes it, after
	// a carriage return and eight NULs (testdata/mu151). Lead, if not
	// empty, is written before the NULs in place of the carriage return:
	// CR LF before a session's first prompt, a blank row on the screen.
	Debugger bool
	Lead     string

	// Timed is a read with a time limit, as IO$M_TIMED makes a $QIO
	// read one: TimeLimit seconds may pass from the prompt to the first
	// key, and then between keys, before the read ends with the line as
	// far as it was typed and ErrReadTimeout (the I/O User's Reference
	// Manual, table 5.6). A TimeLimit of 0 reads only what was typed
	// ahead. On a terminal the host edits, the limit is the whole read's,
	// as for a $QIO read there; with the scheduler off there is none.
	// DCL's READ/TIME_OUT.
	Timed     bool
	TimeLimit int
}

// ErrReadTimeout is a timed line read's error (TerminalReadOptions.Timed)
// when its time ran out: the line returned with it is what was typed.
var ErrReadTimeout = errors.New("corevms: the terminal read's time ran out")

// readPermanentLine is ReadInputLine for name, SYS$INPUT or SYS$COMMAND,
// with opts for a read of the terminal.
func (env *Environment) readPermanentLine(name, prompt string, maxLen int, opts TerminalReadOptions) (line string, ok bool, err error) {
	if line, ok, handled, err := env.inputRecord(name, maxLen); handled {
		return line, ok, err
	}

	if line, ok, handled := env.inputFileRecord(name, maxLen); handled {
		return line, ok, nil
	}

	return env.readTerminalInput(prompt, maxLen, opts)
}

// readTerminalInput writes prompt to the process's output stream, then
// reads a line of at most maxLen bytes from its input stream (the
// terminal), as a terminal read does
// (readTerminalLine), without the line's terminator. ok is false at the
// end of the input: CTRL/Z typed on an empty line, or the end of the
// host's input. With the scheduler on, err is ErrWait while the line
// hasn't been typed, or another process's read comes first: the caller is
// called again (terminal.go); the prompt is written only once. opts are
// the read's recall and starting text (TerminalReadOptions).
func (env *Environment) readTerminalInput(prompt string, maxLen int, opts TerminalReadOptions) (line string, ok bool, err error) {
	driven := env.terminal != nil && env.terminal.drv != nil

	spec := readSpec{
		prompt: prompt, maxLen: maxLen, recall: opts.Recall, ownRecall: opts.Recall != nil,
		initial: opts.Initial, noEcho: opts.NoEcho,
		command: opts.Command, plainPrompt: opts.PlainPrompt,
		debugger: opts.Debugger, lead: opts.Lead,
	}
	if !driven {
		spec.prompt, spec.initial = prompt+opts.Initial, ""
	}

	if opts.Timed {
		spec.timed, spec.limit = true, uint64(max(opts.TimeLimit, 0))*vmsdef.TicksPerSecond
	}

	if err := env.awaitTerminal(spec, lineEnd); err != nil {
		return "", false, err
	}

	if spec.timed {
		if typed, expired := env.expireTerminalRead(maxLen, lineEnd); expired {
			env.countIO(false)

			return typed, true, ErrReadTimeout
		}
	}

	line, ok = readTerminalLine(env, maxLen)
	env.terminalDone()
	env.countIO(false)

	if !driven && ok {
		line = opts.Initial + line
	}

	return line, ok, nil
}

// AwaitTerminal and TerminalDone are awaitTerminal and terminalDone
// for a line read (lineEnd) by RMS's $GET of the terminal
// (rms.Context's hooks). A timed read (RAB$V_TMO) carries its limit as
// readTerminalInput's does, and ExpireTerminal ends it when the limit
// has run out.
func (env *Environment) AwaitTerminal(read rms.TerminalRead) error {
	spec := readSpec{prompt: read.Prompt, maxLen: read.MaxLen}
	if read.Timed {
		spec.timed, spec.limit = true, uint64(max(read.TimeLimit, 0))*vmsdef.TicksPerSecond
	}

	return env.awaitTerminal(spec, lineEnd)
}

func (env *Environment) TerminalDone() { env.terminalDone() }

// ExpireTerminal is rms.Context's: expireTerminalRead for RMS's timed
// $GET of the terminal.
func (env *Environment) ExpireTerminal(maxLen int) (typed []byte, expired bool) {
	line, expired := env.expireTerminalRead(maxLen, lineEnd)

	return []byte(line), expired
}

// TerminalReadReady reports whether env's line read of its terminal, one
// that readTerminalInput began and that returned ErrWait, may be read
// now: its turn has come and its line is there, or the terminal's input
// has ended. It is true too when env has no such read waiting, so that
// the read is begun again. For process 1's DCL in single-user govax,
// which runs no instructions of its own and so waits for its read itself
// (dclshell's readDriven), where another process's shim waits in the
// scheduler.
func (env *Environment) TerminalReadReady() bool {
	term := env.terminal
	if term == nil {
		return true
	}

	src, ok := env.consoleIn().(TerminalSource)
	if !ok {
		return true
	}

	i := slices.IndexFunc(term.queue, env.isSynchronousRead)
	if i < 0 {
		return true
	}

	if r := term.queue[0]; i == 0 && r.spec.key && term.drv != nil {
		return term.drv.hasResult(r)
	}

	// A timed read whose time has run out is read now, to end it.
	return i == 0 && (lineReady(env.consoleReader(), src, term.queue[0].spec.maxLen, lineEnd) || term.queue[0].expired())
}

// TerminalLineTyped reports whether the line of env's line read of its
// terminal has been typed and not yet taken: the read began and returned
// ErrWait, its turn has come, and its line, ended, is there. Unlike
// TerminalReadReady it is false when env has no read waiting. A command
// interpreter asks it when an interrupt key comes, to tell a key typed
// after the Return of a command line it hasn't read yet, which is that
// command's, from one typed while the line was still being typed.
func (env *Environment) TerminalLineTyped() bool {
	term := env.terminal
	if term == nil {
		return false
	}

	src, ok := env.consoleIn().(TerminalSource)
	if !ok {
		return false
	}

	if i := slices.IndexFunc(term.queue, env.isSynchronousRead); i != 0 {
		return false
	}

	// A read of single keys has no line.
	if term.queue[0].spec.key {
		return false
	}

	return lineReady(env.consoleReader(), src, term.queue[0].spec.maxLen, lineEnd)
}

// ClearPendingWait forgets the wait a read that returned ErrWait began,
// for a caller that waits for it itself and runs no instructions (process
// 1's DCL: TerminalReadReady), so that no later return to the machine
// takes the stale wait for its own.
func (env *Environment) ClearPendingWait() { env.pendingWait = nil }

// StatusText is the message line for a status value as the system shows
// it, such as "%SYSTEM-S-NORMAL, normal successful completion". A status
// with no message of its own is shown by its number, as $GETMSG shows it.
// The line has every field, whatever the process's message mask: its
// callers take it apart, or show it through ShapeMessage.
func (env *Environment) StatusText(status uint32) string {
	// STS$M_INHIB_MSG only says the message was already shown; it isn't
	// part of the message's identity.
	status &^= stsInhibitMsg

	lines := env.formatMessageVector([]uint32{status, 0}, nil, nil, defaultMessageFlags, "")
	if len(lines) == 0 {
		return fmt.Sprintf("%%SYSTEM-?-NOMSG, message number %08X", status)
	}

	return lines[0]
}

// SystemID is the CPU's system identification register (SYI$_SID), 0
// without a CPU: what BACKUP records as a save set's CPU ID.
func (s *System) SystemID() uint32 {
	if s.cpu == nil {
		return 0
	}

	return s.cpu.PR(registers.SID)
}

// ParseTime is $BINTIM's conversion of text to a VMS time, the fields an
// absolute time leaves out taken from the process's clock. ok is false
// for text $BINTIM would reject (SS$_IVTIME). The debugger's
// DEPOSIT/DATE_TIME uses it.
func (env *Environment) ParseTime(text string) (uint64, bool) {
	return parseVMSTime(text, env.Clock())
}

// VectorTime is the VMS time that $NUMTIM's seven numbers (year, month,
// day, hour, minute, second, hundredths) stand for, ok false for a field
// out of range: LIB$CVT_VECTIM's conversion (see vectorTime).
func VectorTime(fields [7]uint16) (uint64, bool) { return vectorTime(fields) }

// CallService runs the system service called name ("SYS$FAO") with the
// argument list argv, as a program's CALLS would reach it, and returns
// its status: the RTL's jacket routines (LIB$SYS_FAO, ...) call the
// service this way, as VMS's call it. The argument count isn't checked
// first (argcount.go): a jacket passes a whole list. It panics for a
// service govax doesn't implement, a mistake in the caller.
func (env *Environment) CallService(name string, argv []uint32) (uint32, error) {
	fn, ok := env.services.Lookup(name)
	if !ok {
		panic("corevms: CallService of unimplemented " + name)
	}

	return fn(env, argv)
}

// ImageData returns the data an RTL package keeps for the running image
// under key, made by calling create the first time it's asked for after
// the image starts. On VMS a shareable image's own data (LIBRTL's event
// flag and LUN pools, its static timer block) is in the image's P0
// pages, so each image starts with it fresh; here ImageRundown forgets
// it. key should be a value of a type private to the package, so no two
// packages' keys collide. A value with a Rundown method (ImageRundowner)
// has it called at image rundown, before it's forgotten: what it holds
// outside the image's memory (a file held open) goes then.
func (env *Environment) ImageData(key any, create func() any) any {
	if v, ok := env.imageData[key]; ok {
		return v
	}

	if env.imageData == nil {
		env.imageData = map[any]any{}
	}

	v := create()
	env.imageData[key] = v

	return v
}

// ImageRundowner is image data (ImageData) with something to give back at
// image rundown.
type ImageRundowner interface {
	Rundown()
}
