package machine

import (
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/govax/internal/vmsimage"
)

// RunDebug is RUN's /[NO]DEBUG choice: whether the image runs under the
// debugger.
type RunDebug int

const (
	// DebugDefault: no qualifier. The debugger starts if the image was
	// linked /DEBUG (its header's IHD$V_LNKDEBUG), as VMS starts it.
	DebugDefault RunDebug = iota

	// DebugOn: /DEBUG (also /STEP and /BREAK, govax's older spellings).
	// The debugger starts if the image has a debug symbol table, which
	// traceback alone provides.
	DebugOn

	// DebugOff: /NODEBUG. The image runs without the debugger.
	DebugOff
)

// RunOptions holds RUN's qualifiers: /[NO]INIT, /[NO]DEBUG (/STEP,
// /BREAK), /NOEXECUTE, and the file's /HOST. console_run read at most one,
// leading qualifier; the DCL grammar (docs/planning/PHASE-37 - DCL grammar.md)
// reads any combination (commands.go's runOptions).
type RunOptions struct {
	RunInits  bool     // /INIT (run each dependency's LIB$INITIALIZE); /NOINIT is the same as the zero value
	Debug     RunDebug // /[NO]DEBUG: run under the debugger (see RunDebug)
	NoExecute bool     // /NOEXECUTE: load and fix up, but don't transfer control
	// Host is an explicit /HOST after the file name: the image is a host
	// file whatever its name looks like (see readMainImage).
	Host bool

	// CommandLine is the text the image reads with LIB$GET_FOREIGN: a
	// foreign command's parameters (dclsym.go), or the text after the
	// file name on govax's own command line (RunCommandLine). RUN itself
	// takes no parameters, so it's empty for RUN.
	CommandLine string
}

// Run implements the RUN <filename> command: loads fn and its sharable-
// image dependencies (imageLoad), fixes them up (imageFixup), and
// transfers control to the main image's own entry point -- optionally
// calling each dependency's LIB$INITIALIZE entry point first -- via a small
// synthesized IMAGE$INIT driver procedure run through Console.Call.
func (m *Machine) Run(fn string, opts RunOptions) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	// A previous image that was stopped and never exited ends now, and
	// the CPU comes back to process 1 if a run left it in another.
	m.EndAbandonedImage()

	if err := m.ReturnToProcessOne(); err != nil {
		return err
	}

	// Nor does anything an earlier debugger session set carry over to
	// this image, whether or not it runs under the debugger: a plain
	// RUN's driver runs through the debugger's run loop too (Call).
	if m.Debugger != nil {
		m.Debugger.NewImage()
	}

	// Activation is the system's work, done in kernel mode whatever mode
	// the console is in. An error before the image starts leaves the
	// console in its own mode again. Once the image has started, the
	// mode is the image's: under a debugger RUN returns with the image
	// stopped at its first instruction, in user mode.
	savedMode := m.CPU.PSL().CurMod()
	m.Engine.SetModeStack(registers.Kernel, false)

	activating := true

	defer func() {
		if activating {
			m.Engine.SetModeStack(savedMode, false)
		}
	}()

	m.ResetICBList()

	if err := m.EnsureShims(); err != nil {
		return err
	}

	m.runHost = opts.Host
	m.processOne.CommandLine = opts.CommandLine

	main, err := m.ActivateImage(fn)
	if err != nil {
		return err
	}

	// The console's mode comes back here, before the driver is built
	// and run, not after: the image starts from the mode that RUN was
	// typed in (startsInUserMode).
	m.Engine.SetModeStack(savedMode, false)

	activating = false

	entry, _ := mainTransferAddress(main)

	driverAddr, ok, err := m.BuildImageInitDriver(main, opts.RunInits)
	if err != nil {
		return err
	}

	// An image with no transfer address (a shareable image) doesn't run:
	// DCL's NOTFR. What its activation made goes.
	if !ok {
		m.ResetICBList()

		return noTransfer(main, fn)
	}

	if opts.NoExecute {
		return nil
	}

	m.imageActive = true
	m.imageSP, m.imageMode = m.CPU.GPR(registers.SP), savedMode
	m.forgetImageCalls()

	// From any mode but kernel, the image starts in user mode on the
	// user stack (startsInUserMode). The driver's first entry is that
	// start (EnterRoutine).
	m.imageInUserMode = m.startsInUserMode(savedMode)
	m.imageStarting = true

	if m.imageInUserMode {
		if err := m.declareConsoleChangeMode(); err != nil {
			m.imageActive, m.imageInUserMode, m.imageStarting = false, false, false

			return err
		}
	}

	defer func() { m.imageStarting = false }()

	// The image starts with a PSW of its own, not with what the last
	// image's final instruction left: a T bit still set would be a trace
	// trap at this image's first instruction.
	m.CPU.SetPSL(m.CPU.PSL() &^ ImageClearedPSL)

	if !m.runsUnderDebugger(main, opts.Debug) {
		if err := debugSymbolsUnread(main, opts.Debug); err != nil {
			m.Printf("%%%s\n", err)
		}

		m.imageEnded = false
		if m.processOne != nil {
			m.processOne.Process.ExitStatus = ssNormal
		}

		// The image's rundown waits for the report of its final status
		// (endImageRundown), and finishes when this command is done,
		// however it ends.
		m.statusReported = true

		defer func() {
			m.statusReported = false
			m.finishImageRundown()
		}()

		if err := m.Call(driverAddr, false); err != nil {
			return err
		}

		return m.imageCompletion()
	}

	if m.Debugger == nil {
		return vmserrors.New(vmserrors.DBG_NOTAVAILABLE)
	}

	// The debugger stops the program at the main routine's first
	// instruction, which follows its two-byte entry mask.
	stopAt := entry + 2

	a := Activation{
		Kind:     ActivateImage,
		Addr:     &driverAddr,
		StopAt:   &stopAt,
		Language: "MACRO",
	}

	if m, ok := main.Debug.ModuleAt(entry); ok {
		a.Module = m.Name
		a.Language = languageName(m.Language)
	}

	return m.Debugger.Start(a)
}

// runsUnderDebugger decides whether RUN starts the debugger on the image
// main. An image with no debug symbol table (linked /NOTRACEBACK) runs
// without it, however RUN was asked, as the VMS debugger does for such an
// image (docs/planning/PHASE-42 - debugger package.md, subtask 1's probe).
// Otherwise /DEBUG starts it, /NODEBUG doesn't, and with neither it starts for
// an image linked /DEBUG.
func (m *Machine) runsUnderDebugger(main *ICB, choice RunDebug) bool {
	if main.Debug == nil {
		return false
	}

	switch choice {
	case DebugOn:
		return true
	case DebugOff:
		return false
	default:
		return main.LinkDebug && m.Debugger != nil
	}
}

// debugSymbolsUnread is the warning for an image that was to run under
// the debugger and can't: RUN/DEBUG named it, or it was linked /DEBUG and
// RUN didn't say /NODEBUG, and its debug symbol table couldn't be read
// (ICB.DebugErr). The image runs anyway, as one with no table does, but
// not silently: a user who asked for the debugger and got the program's
// whole run instead is told why. It returns nil for every other image.
// The error that readDebugSymbols kept is the warning's cause, which
// only the configuration key vax.messages.cause shows.
func debugSymbolsUnread(main *ICB, choice RunDebug) error {
	if main == nil || main.Debug != nil || main.DebugErr == nil {
		return nil
	}

	if choice == DebugOff || (choice == DebugDefault && !main.LinkDebug) {
		return nil
	}

	return vmserrors.Wrap(vmserrors.DBG_NOSYMTAB, main.DebugErr, imageDisplayName(main.File))
}

// languageName is the name the debugger shows for a module's source
// language, from the language code in the debug symbol table's module
// record. Only MACRO (code 0) is confirmed, by every image the Phase 41
// and 42 probes ran; govax's tools write no other kind. FORTRAN (code 1,
// docs/DEBUG-RECORDS.md, 4.5) is a VMS V1 FORTRAN image's (Phase 72,
// unconfirmed). Any other code is shown as UNKNOWN until a probe of a
// compiler's output settles it.
func languageName(code uint32) string {
	switch code {
	case 0:
		return "MACRO"
	case 1:
		return "FORTRAN"
	}

	return "UNKNOWN"
}

// ActivateImage loads fn and its sharable-image dependencies (imageLoad),
// fixes each up (imageFixup), and then gives every section's pages its
// protection (setImageProtection) -- only once every fixup is written,
// as VMS's image activator likewise changes a section's protection after
// fixing it up (the IAF's change-protection list). Returns the main
// image's ICB. Needs ensureShims to have run. The image goes into p's
// process, through its address space, whichever process is current. An
// activation that fails takes down what it made (ResetICBList), so a
// mapped image file it opened isn't left held (a DISMOUNT after
// testdata/link68's R3 found one).
func (p *ImageProcess) ActivateImage(fn string) (*ICB, error) {
	c := p.m

	main, err := p.imageLoad(fn, icbMain)
	if err != nil {
		p.ResetICBList()

		return nil, vmserrors.Wrap(vmserrors.CLI_ACTIVATE, rms.ExplainOwn(err, false), fn)
	}

	if c.CPU.DebugEnabled(registers.DebugImages) {
		c.Printf("Main image is %s\n", main.Name)
	}

	for _, dep := range p.ICBList {
		if err := p.imageFixup(dep); err != nil {
			p.ResetICBList()

			return nil, vmserrors.Wrap(vmserrors.CLI_FIXUP, rms.ExplainOwn(err, false), dep.Name)
		}
	}

	for _, icb := range p.ICBList {
		p.setImageProtection(icb, true)
	}

	// The image's name and, if it's an installed image, its privileges.
	// The image's file is one of the job's open files while it runs: a
	// job with none left of its open file limit can't run it.
	if env := p.process(); env != nil {
		if st := env.StartImage(main.Spec.Name); st != 0 {
			p.ResetICBList()

			return nil, vmserrors.Wrap(vmserrors.CLI_ACTIVATE, vmserrors.New(st), fn)
		}
	}

	return main, nil
}

// Process 1's image activation. RUN, the debugger, and the console's
// commands that show images (SHOW IMAGES, the symbol lookups) all work
// on process 1, the console's own; these name its ImageProcess's methods.

func (m *Machine) ActivateImage(fn string) (*ICB, error) { return m.images().ActivateImage(fn) }

func (m *Machine) imageLoad(fn string, flag uint32) (*ICB, error) {
	return m.images().imageLoad(fn, flag)
}

func (m *Machine) imageFixup(icb *ICB) error { return m.images().imageFixup(icb) }

func (m *Machine) ResetICBList() { m.images().ResetICBList() }

func (m *Machine) FindMainICB() *ICB { return m.images().FindMainICB() }

func (m *Machine) BuildImageInitDriver(main *ICB, runInits bool) (uint32, bool, error) {
	return m.images().BuildImageInitDriver(main, runInits)
}

// DefaultRunInits reports RUN's own default for whether to call the
// images' LIB$INITIALIZE (initTransfers) before any /INIT or /NOINIT
// qualifier overrides it: on, as VMS always calls it (docs/planning/
// PHASE-113 - Fortran errata.md, subtask 6). See commands.go's runOptions,
// which applies the qualifiers.
func (m *Machine) DefaultRunInits() bool {
	return true
}

// mainTransferAddress selects icb's main routine: the last of its
// transfer addresses that is in P0 (nonzero, below 0x3FFFFFFF). An image
// linked with traceback or /DEBUG has SYS$IMGSTA, in the P1 vector, as
// its first, and its main routine after it; LIB$INITIALIZE, when the image
// has initialization routines, comes between (initTransfers). A VMS V1
// image's first is its startup stub (LegacyStartup), which is passed over.
//
// A shareable image has no main routine, whatever transfer addresses its
// header has (VMS's LINK keeps a module's: LIBRTL's is LIB$EMODD's vector
// entry), so RUN of one is NOTFR, as of one without (testdata/link68's E7;
// VMS's answer for one with a transfer address is the probe round's).
func mainTransferAddress(icb *ICB) (uint32, bool) {
	if icb.Type == vmsimage.TypeShareable {
		return 0, false
	}

	p0 := p0Transfers(icb)
	if len(p0) == 0 {
		return 0, false
	}

	return p0[len(p0)-1], true
}

// p0Transfers are icb's transfer addresses in P0, in order: the image's own
// routines, not SYS$IMGSTA (in the P1 vector) or a VMS V1 image's startup
// stub.
func p0Transfers(icb *ICB) []uint32 {
	transfers := icb.Transfer[:3]
	if icb.LegacyStartup {
		transfers = transfers[1:]
	}

	var p0 []uint32

	for _, addr := range transfers {
		if addr == 0 {
			break
		}

		if addr < 0x3FFFFFFF {
			p0 = append(p0, addr)
		}
	}

	return p0
}

// initTransfers are the initialization routines RUN's driver calls for icb.
// A main image's are its transfer addresses before the program's own:
// LIB$INITIALIZE's, which LINK puts there when the image lists routines for
// it (internal/link/libinit.go). VMS's SYS$IMGSTA calls each transfer
// address in turn (VAX/VMS Internals and Data Structures, 21.1.3.2); govax's
// driver does. A shareable image's is its initialization list, IHA$L_INISHR,
// when its header sets IHD$V_INISHR (ICB.InitShare), as VMS 7.1's DECC$SHR
// has it, and nothing else: its transfer addresses are never called. VMS's
// LIBRTL.EXE has a transfer address, LIB$EMODD's vector entry, which LINK
// took from a module's .END and nothing calls; calling it faulted
// (docs/planning/PHASE-113 - Fortran errata.md, subtask 10).
func initTransfers(icb *ICB, shareable bool) []uint32 {
	if shareable {
		if icb.InitShare == 0 {
			return nil
		}

		return []uint32{icb.InitShare}
	}

	p0 := p0Transfers(icb)
	if len(p0) > 0 {
		p0 = p0[:len(p0)-1]
	}

	return p0
}

// clearR0 is CLRL R0.
var clearR0 = []byte{0xD4, 0x50}

// recallLoop is the driver's loop for a process made to hibernate
// (PRC$M_HIBER), after the image's first call: while the main program,
// at addr, returns a success status (the low bit of R0 set), the process
// hibernates again (a call of the SYS$HIBER stub at hiber) and, once
// woken, calls the main program again, as VMS's image startup does for
// such a process (VAX/VMS Internals and Data Structures, 21.1.3.2, and
// the phase 174 probe's A01, I02: the image's LIB$INITIALIZE once, its
// static data kept from call to call). A failure status falls out of the
// loop to the driver's $EXIT, which ends the process with it, its exit
// handlers run (E03). So:
//
//	LOOP: BLBC  R0, OUT
//	      CALLS #0, @#SYS$HIBER
//	      CLRL  R0
//	      CALLS #0, @#main
//	      BRB   LOOP
//	OUT:  ...
func recallLoop(hiber, addr uint32) []byte {
	body := EncodeCalls(0, hiber)
	body = append(body, clearR0...)
	body = append(body, EncodeCalls(0, addr)...)
	body = append(body, 0x11, byte(int8(-(3 + len(body) + 2)))) // BRB LOOP

	// BLBC R0, OUT: the displacement is from the next instruction, over
	// the body.
	return append([]byte{0xE9, 0x50, byte(len(body))}, body...)
}

// BuildImageInitDriver writes a small procedure in p's driver page, in
// the process's own P1 (corevms.ImageDriverPage; see driverAddress) (an
// empty entry mask, a MOVL of the traceback handler into its frame for
// an image linked with traceback, then a CALLS of each image's
// initialization routine (initTransfers) if runInits, then a final CALLS
// to main's own entry point, a call to $EXIT with main's status when the
// P1 vector is present, and a RET) and returns its address -- the Go
// equivalent of console_run's own assemble_direct-built IMAGE$INIT
// procedure. ok is false if main has no usable transfer address (RUN's
// ErrNoTransfer): no driver is written at
// all, since a procedure with LIB$INITIALIZE calls but no final RET would
// have nothing safe to fall through to. p.ICBList[1:] is main's dependency
// list in load order (id-0 self-references live only in each ICB's own
// SHRList, never in ICBList itself, so no filtering is needed here).
func (p *ImageProcess) BuildImageInitDriver(main *ICB, runInits bool) (uint32, bool, error) {
	return p.buildDriver(main, runInits, false)
}

// buildDriver is BuildImageInitDriver, with a call to $HIBER first when
// hibernate is set: for a process $CREPRC created with PRC$M_HIBER, which
// waits to be woken before its image runs (activateCreatedImage).
func (p *ImageProcess) buildDriver(main *ICB, runInits, hibernate bool) (uint32, bool, error) {
	c := p.m

	addr, ok := mainTransferAddress(main)
	if !ok {
		return 0, false, nil
	}

	driverAddr, err := p.driverAddress()
	if err != nil {
		return 0, false, err
	}

	code := []byte{0x00, 0x00} // entry mask: no registers saved

	// An image linked with traceback starts at SYS$IMGSTA, VMS's image
	// startup, which puts the traceback handler in its own frame before
	// calling the image: this frame is govax's (corevms/traceback.go).
	if main.Transfer[0] == imgstaAddr || main.LegacyStartup {
		handler, ok := c.Symbols.Get(tracebackHandler)
		if !ok {
			return 0, false, vmserrors.New(vmserrors.LIB_UNRESOLVED, tracebackHandler)
		}

		code = append(code, 0xD0, 0x8F) // MOVL I^#handler, (FP)
		code = append(code, byte(handler), byte(handler>>8), byte(handler>>16), byte(handler>>24))
		code = append(code, 0x6D)
	}

	// recall is the hibernate-and-recall loop of a process made to
	// hibernate (recallLoop), after the first call of the image.
	var recall []byte

	if hibernate {
		hiber, ok := p.p1Stub("SYS$HIBER")
		if !ok {
			return 0, false, fmt.Errorf("console: no SYS$HIBER stub for a process created to hibernate")
		}

		code = append(code, EncodeCalls(0, hiber)...)
		recall = recallLoop(hiber, addr)
	}

	// Each image's LIB$INITIALIZE (initTransfers), the shareable images'
	// (each one's IHA$L_INISHR) in the order they were activated, then the main image's, which calls the
	// main program itself; the main program alone if it has none.
	// LIB$INITIALIZE is called as the VMS Run-Time Library manual's 7.2 has
	// it, its first argument start: the address of its entry in a copy of
	// the image's initialization list, after the code in the driver's page,
	// so that it finds the main program as the list's next entry. The list
	// is CALLS's, on the stack, since LIB$INITIALIZE steps start along it.
	// As VMS 7.1 calls it (testdata/err113's INI113), a main image's gets
	// the main program's six arguments (start, the CLI coroutine, the image
	// header, the image file's information, the link flags, the CLI flags),
	// and a shareable image's start alone; LIB$INITIALIZE passes its list on
	// to each routine. govax has no CLI coroutine, header copy, or file
	// information to give (0 for each, and for the CLI flags); the link
	// flags are the header's.
	var vectors [][]uint32

	var mainVector []bool

	callsMain := false

	if runInits {
		images := append(slices.Clone(p.ICBList[1:]), main)

		for i, icb := range images {
			inits := initTransfers(icb, i < len(images)-1)
			if len(inits) == 0 {
				continue
			}

			if c.CPU.DebugEnabled(registers.DebugImages) {
				c.Printf("Preparing call to LIB$INITIALIZE %08X for image %s\n", inits[0], icb.Name)
			}

			// The list from LIB$INITIALIZE's entry on, ending in 0.
			vector := append(slices.Clone(inits), 0)
			if icb == main {
				vector = append(slices.Clone(inits), addr, 0)
				callsMain = true
			}

			vectors = append(vectors, vector)
			mainVector = append(mainVector, icb == main)
		}
	}

	// The vectors go after the code, whose length is known before their
	// addresses are: each call is the same length whatever they are.
	initCall := func(i int, at uint32) []byte {
		if !mainVector[i] {
			return append(encodePushl(at), EncodeCalls(1, vectors[i][0])...)
		}

		var b []byte
		for _, arg := range []uint32{0, main.LinkFlags, 0, 0, 0, at} {
			b = append(b, encodePushl(arg)...)
		}

		return append(b, EncodeCalls(6, vectors[i][0])...)
	}

	// mainCall calls the main program as VMS calls an image (VAX/VMS
	// Internals and Data Structures, 23.3.3, step 8; VMS 7.1 gave the
	// probe's image six arguments, testdata/mode210's ENTRY line): the transfer
	// address list at at, the CLI's callback, the image header, the image
	// file's information, the link flags, and the CLI flags. govax has a
	// value for the first and the fifth.
	mainCall := func(at uint32) []byte {
		b := slices.Clone(clearR0)
		for _, arg := range []uint32{0, main.LinkFlags, 0, 0, 0, at} {
			b = append(b, encodePushl(arg)...)
		}

		return append(b, EncodeCalls(6, addr)...)
	}

	afterCode := len(code)
	for i := range vectors {
		afterCode += len(initCall(i, 0))
	}

	if !callsMain {
		afterCode += len(mainCall(0))
	}

	afterCode += len(recall)

	if _, ok := p.p1Stub("SYS$EXIT"); ok {
		afterCode += 2 + len(EncodeCalls(1, 0))
	}

	afterCode++ // RET

	var data []byte

	for i, v := range vectors {
		at := driverAddr + uint32(afterCode+len(data))
		code = append(code, initCall(i, at)...)

		for _, entry := range v {
			data = binary.LittleEndian.AppendUint32(data, entry)
		}
	}

	// The main program starts with R0 clear, as VMS's log of a session
	// shows it at the main routine's first instruction (testdata/dbgcmd's
	// call.dlg), whatever called the driver left there: in a process
	// with a CLI, the CLI's own code. It is called with the six
	// arguments that LIB$INITIALIZE gets and passes on, the first the
	// address of its own entry in a list of the image's transfer
	// addresses, which ends in 0 (mainCall).
	if !callsMain {
		at := driverAddr + uint32(afterCode+len(data))
		code = append(code, mainCall(at)...)
		data = binary.LittleEndian.AppendUint32(data, addr)
		data = binary.LittleEndian.AppendUint32(data, 0)
	}

	code = append(code, recall...)

	// VMS's image activator calls $EXIT with whatever main returned, so
	// the image's exit handlers run (docs/planning/PHASE-26 - more system
	// services.md subtask 19). $EXIT doesn't return: it ends the image
	// (internal/corevms's exit.go). It needs the P1 vector's SYS$EXIT stub
	// in memory; without one, the driver just returns main's status.
	p.exitCall = 0

	if exit, ok := p.p1Stub("SYS$EXIT"); ok {
		p.exitCall = driverAddr + uint32(len(code))

		code = append(code, 0xDD, 0x50) // PUSHL R0
		code = append(code, EncodeCalls(1, exit)...)
	}

	code = append(code, 0x04) // RET

	if len(code) != afterCode {
		return 0, false, fmt.Errorf("console: the driver's code is %d bytes, not the %d its vectors were placed after", len(code), afterCode)
	}

	code = append(code, data...)

	// The driver has its page to itself, but for the page's last bytes,
	// which hold the instructions that the image's first frame returns
	// to (driverReturn).
	if room := corevms.ImageDriverReturn; len(code) > room {
		return 0, false, fmt.Errorf("console: the IMAGE$INIT driver needs %d bytes, more than its page's %d", len(code), room)
	}

	if err := p.storeBytes(driverAddr, code); err != nil {
		return 0, false, err
	}

	if exit, ok := p.p1Stub("SYS$EXIT"); ok {
		if err := p.storeBytes(driverAddr+corevms.ImageDriverReturn, driverReturn(exit)); err != nil {
			return 0, false, err
		}
	}

	return driverAddr, true, nil
}

// driverReturn is the code at the end of a driver's page, where the
// frame that an image was started on returns to
// (corevms.ImageDriverReturn): a call of $EXIT with R0, as the driver's
// own last instructions make, and a HALT, which is never reached, since
// $EXIT doesn't return.
//
//	PUSHL R0
//	CALLS #1, @#SYS$EXIT
//	HALT
//
// The driver calls $EXIT itself when the main program returns. Only a
// program that returns from the driver's frame, which it can reach by
// its frame pointer, comes here, and it has then exited with whatever
// R0 holds, as an image that returns from its first procedure has on
// VMS.
func driverReturn(exit uint32) []byte {
	code := []byte{0xDD, 0x50} // PUSHL R0
	code = append(code, EncodeCalls(1, exit)...)

	return append(code, 0x00) // HALT
}

// imgstaAddr is SYS$IMGSTA's P1-vector entry, an image's first transfer
// address when it was linked with traceback, and tracebackHandler the
// traceback handler's stub (corevms.CRTLLinks), which EnsureShims
// defines.
var imgstaAddr = vmsdef.LibrarySymbols["SYS$IMGSTA"]

// legacyStartupStub reports whether a V1 image's first transfer
// address, va (relative to its base), is its image startup stub: as
// VMS V1's linker made it for an image with traceback, a procedure
// with an empty entry mask that jumps past SYS$IMGSTA's entry mask in
// the old vector (JMP @#80000168+2). The stub is read from the image
// file, before any of the image is in memory.
func legacyStartupStub(img *vmsimage.Image, data []byte, va uint32) bool {
	b := img.At(data, va, 8)
	if b == nil {
		return false
	}

	const jmpAbsolute = 0x17 // JMP, then mode 9F: @#address

	return binary.LittleEndian.Uint16(b) == 0 && b[2] == jmpAbsolute && b[3] == 0x9F &&
		binary.LittleEndian.Uint32(b[4:]) == legacyImgsta+2
}

const tracebackHandler = "EXE$TRACEBACK"

// driverAddress is where p's IMAGE$INIT driver goes: the image driver's
// page of the process's own P1 (corevms.ImageDriverPage), the same
// address in every process. The driver stays in use while the image
// runs, since the image's first frame returns into it, so each process
// needs one of its own, and P1 is each process's own. The page is part
// of every address space from the start: every mode may read it, and so
// run it, and kernel mode alone may write it. It goes with the address
// space when the process is deleted.
//
// A P1 too small to hold the page (INITIALIZE/MEMORY with a small /P1)
// has no place for a driver, and RUN fails with CLI_P1TOOSMALL, as
// VMINIT refuses a P1 too small for what else it holds.
func (p *ImageProcess) driverAddress() (uint32, error) {
	// A P1 table that doesn't reach the page has no entry for it.
	if _, err := p.m.Mem.LookupPTEIn(p.m.CPU, p.space(), corevms.ImageDriverPage); err != nil {
		return 0, vmserrors.New(vmserrors.CLI_P1TOOSMALL)
	}

	return corevms.ImageDriverPage, nil
}

// p1Stub returns the address of the P1-vector entry for service name,
// if its stub is in memory: a procedure entry mask, then the XFC
// instruction (opcode 0xFC, selector 0x7A, XFC$P1VECTOR) that calls the
// service. The stubs are there once .P1VECTOR has been assembled, as
// kernel.asm does. It looks in p's P1, where every process maps the
// vector.
func (p *ImageProcess) p1Stub(name string) (uint32, bool) {
	for _, e := range vmsdef.P1VectorTable {
		if e.Name != name {
			continue
		}

		w, err := p.loadWord(e.Addr + 2)

		return e.Addr, err == nil && w == 0x7AFC
	}

	return 0, false
}

// encodePushl returns PUSHL #v's raw opcode bytes (0xDD, general-operand
// immediate-longword mode).
func encodePushl(v uint32) []byte {
	return []byte{0xDD, 0x8F, byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)}
}

// EncodeCalls returns CALLS #argc,@#target's raw opcode bytes (0xFB, an
// immediate-longword argument count, and an absolute (@#) target address).
func EncodeCalls(argc, target uint32) []byte {
	return []byte{
		0xFB,
		0x8F, byte(argc), byte(argc >> 8), byte(argc >> 16), byte(argc >> 24),
		0x9F, byte(target), byte(target >> 8), byte(target >> 16), byte(target >> 24),
	}
}

// ActivateCreatedImage is the System's ActivateImage hook (newRTL): the
// startup of a process $CREPRC created (docs/planning/PHASE-45 - create and
// delete process.md, subtask 5) activates the process's image into its own P0,
// as RUN activates one into process 1's, and builds its IMAGE$INIT driver,
// running LIB$INITIALIZE as RUN does by default. It returns the driver's
// address.
//
// The image is found as RUN finds a main image, by the console's default
// directory (ReadImage), which is the new process's own when, as always
// so far, process 1 created it. The name is never taken as a host file
// by /HOST: a $CREPRC image name is a file specification.
func (m *Machine) ActivateCreatedImage(env *corevms.Environment, image string, hibernate bool) (uint32, error) {
	return m.activateIn(env, image, false, hibernate)
}

// ActivateRunImage activates the image that RUN names in a process with
// a command interpreter of its own (a subprocess, a session), as
// ActivateCreatedImage activates a created process's, and returns its
// driver's address. host is RUN's /HOST after the file name: the image
// is a host file whatever its name looks like, as it is for process 1's
// RUN (RunOptions.Host). The host's gate is asked either way, where the
// name is placed (rms's Session.Locate): a process that may not use the
// host is refused a host image however it is named.
func (m *Machine) ActivateRunImage(env *corevms.Environment, image string, host bool) (uint32, error) {
	return m.activateIn(env, image, host, false)
}

// activateIn is ActivateCreatedImage and ActivateRunImage: image goes
// into the process of env, a host file by /HOST when host is true.
func (m *Machine) activateIn(env *corevms.Environment, image string, host, hibernate bool) (uint32, error) {
	if err := m.EnsureShims(); err != nil {
		return 0, err
	}

	// runHost is the machine's, and RUN in process 1 sets it too: it is
	// put back, so that one process's /HOST is never another's.
	savedHost := m.runHost
	m.runHost = host

	defer func() { m.runHost = savedHost }()

	p := m.ImageState(env)
	p.ResetICBList()

	main, err := p.ActivateImage(image)
	if err != nil {
		return 0, err
	}

	driver, ok, err := p.buildDriver(main, m.DefaultRunInits(), hibernate)
	if err != nil {
		return 0, err
	}

	if !ok {
		p.ResetICBList()

		return 0, noTransfer(main, image)
	}

	return driver, nil
}

// imageCompletion is what RUN reports when its image has run to its end
// ($EXIT): the image's status is the command's, as DCL makes it $STATUS,
// and a failure is returned, its message shown unless the image's status
// says it has been (STS$M_INHIB_MSG, as an unhandled condition's has).
// When the run stopped some other way (a HALT, a limit, CTRL/C), nothing
// is reported.
func (m *Machine) imageCompletion() error {
	if !m.imageEnded {
		return nil
	}

	m.imageEnded = false

	return m.Hooks.CommandStatus(m.imageStatus)
}

// ImageRundown does what VMS does at process 1's image exit. For logical names
// (User's Manual §11.3.5, §11.4) it deletes the user-mode names in the
// process table, such as those DEFINE/USER_MODE made for the image that
// just ended. The RTL's own per-image state (the files the image left
// open, user-mode device allocations, docs/planning/PHASE-26 - more system
// services.md) is cleaned up by Environment.ImageRundown.
func (m *Machine) ImageRundown() {
	m.endImageRundown()
	m.finishImageRundown()
}

// endImageRundown is ImageRundown but for its last step, which
// finishImageRundown takes (Environment.EndImageRundown). RUN reports its
// image's final status between the two, as VMS's DCL shows an image's
// status before the image is run down: the image's own message sections
// are still the process's then, so a status of the image's own has its
// text (testdata/msg214b's X01).
func (m *Machine) endImageRundown() {
	if n, err := m.processOneLogicals.Delete(lnm.ProcessTableName, "", lnm.User); err == nil && n > 0 {
		m.traceLogicals("image rundown deleted %d user-mode name(s)", n)
	}

	if m.processOne != nil {
		// A debugger session keeps the image's memory to examine after
		// its exit; the next image's activation deletes it (ResetICBList).
		m.processOne.KeepP0 = m.InDebugger()
		m.processOne.EndImageRundown()
		m.processOne.KeepP0 = false
	}
}

// finishImageRundown finishes the rundown that endImageRundown began. It
// does nothing when no rundown is waiting.
func (m *Machine) finishImageRundown() {
	if m.processOne != nil {
		m.processOne.FinishImageRundown()
	}
}

// EndAbandonedImage runs down an image RUN started that never
// exited: one a HALT, CTRL/C, CTRL/Y, or an instruction or time limit
// stopped, and that nothing resumed. On VMS such an image is run down
// when the next one starts (or the process logs out), closing the files
// it left open; RUN and EndSession do the same here. The console gets its
// mode and stack pointer back first (restoreConsole), so the next image
// doesn't start where this one stopped, perhaps at the stack's end.
func (m *Machine) EndAbandonedImage() {
	if m.imageActive {
		m.imageActive = false
		m.forgetImageCalls()
		m.restoreConsole()
		m.ImageRundown()
	}
}

// ForceImageExit makes process 1's image, which a Ctrl/Y has interrupted
// and which is still in the middle of its run, exit with status, as
// $EXIT ends one: its exit handlers are called. It reports whether the
// image now goes on to that exit. It is DCL's EXIT at the Ctrl/Y level,
// and a command there that runs another image (the DCL Dictionary,
// EXIT). VMS 7.1 called an image's exit handlers with SS$_CLIFRCEXT for
// it (testdata/mode210's Y3).
//
// The image goes on in user mode at its driver's call of $EXIT, with
// status in R0 and a PSL that is new, as a command interpreter's Ctrl/Y
// AST returns to that call in any other process. Whatever the image had
// on its stack stays there, and the call is made beneath it. An image
// whose stack pointer addresses no memory ends at that call's access
// violation. It is called at an instruction boundary, from the engine's
// check for an interrupt key.
//
// False means that nothing was changed, and the caller stops the image
// where it is and runs it down with no exit handler called: the image
// wasn't started in user mode (RUN from kernel mode), or isn't there now
// (a routine of its own runs in an inner mode), or runs under a
// debugger's session, which ends it itself.
func (m *Machine) ForceImageExit(status uint32) bool {
	if !m.imageActive || !m.imageInUserMode || m.InDebugger() || m.RunningProcess() != m.processOne {
		return false
	}

	exit := m.images().exitCall
	if psl := m.CPU.PSL(); exit == 0 || psl.IS() || psl.CurMod() != registers.User {
		return false
	}

	m.CPU.SetPSL(imageExitPSL)
	m.CPU.SetGPR(registers.R0, status)
	m.CPU.SetGPR(registers.PC, exit)

	return true
}

// imageExitPSL is the PSL that an image has at its driver's call of
// $EXIT when DCL makes it exit: current and previous mode user, and
// every flag clear.
const imageExitPSL = registers.PSL(uint32(registers.User)<<24 | uint32(registers.User)<<22)

// ImageClearedPSL is what Run clears in the PSL when process 1 starts an
// image: the PSW's low byte (the condition codes, T, and the trap enables
// IV, FU, and DV), FPD (bit 27), and TP (bit 30). These bits are any
// program's to set (BISPSW, or a RET whose frame holds them), and they
// end with the image. An image that starts in user mode starts with a
// PSL made for it (cpu.Engine.StartImage), and the console afterwards
// has one made for it too (restoreConsole). An image that RUN calls from
// kernel mode runs on with the console's PSL, so the bits are cleared
// here, or the next image would run on with what the last one left.
const ImageClearedPSL = registers.PSL(0xFF | 1<<27 | 1<<30)

// startsInUserMode reports whether RUN, typed with the CPU in mode,
// starts process 1's image in user mode on the user stack, as a command
// interpreter starts one (cpu.Engine.StartImage).
//
// It does from every mode but kernel. Once the system has started, the
// console's DCL is in supervisor mode on the supervisor stack, where
// VMS's DCL is. The image's stack is then its own. It begins at the user
// stack's high end with nothing of the console's on it, and it ends with
// the image. Nothing that ends the image reads it.
//
// In kernel mode, RUN calls the image on a frame of the console's, on
// the kernel stack, and the image runs in kernel mode (Call). That is
// the operator's RUN before the system has started, and a test's of a
// machine with no microkernel. The image's end is the return from that
// frame (cpu.Engine's exitImage). The same holds where there is no
// SYS$EXIT for the driver to call.
func (m *Machine) startsInUserMode(mode registers.AccessMode) bool {
	return mode != registers.Kernel && !m.CPU.PSL().IS() && m.processOne != nil && m.images().exitCall != 0
}

// consoleChangeMode is the code of the console's change mode handler for
// supervisor mode. It answers a CHMS by its code, as VMS 7.1's DCL
// answered nine of them (testdata/svc211's C cases; dclshell's
// unrequested has the list): status, CLI$_INVREQTYP, for most; SS$_ACCVIO
// for 2, 3, and 4; and for 1 the image's exit, with SS$_NORMAL, the REI
// returning in user mode to exit, the image driver's call of $EXIT.
//
//	        CMPL  (SP),#1         ; the change mode code
//	        BEQL  exit
//	        CMPL  (SP),#2
//	        BLSS  other
//	        CMPL  (SP),#4
//	        BGTR  other
//	        MOVL  #SS$_ACCVIO,R0
//	        BRB   out
//	other:  MOVL  #status,R0
//	out:    ADDL2 #4,SP           ; the change mode code
//	        REI
//	exit:   MOVL  #exit,4(SP)     ; the trap's PC
//	        MOVL  #psl,8(SP)      ; user mode, every flag clear
//	        MOVL  #1,R0
//	        BRB   out
//
// The code is the longword that the CHMS put on the supervisor stack. It
// is compared with constants; nothing else that the program supplied is
// read.
func consoleChangeMode(status, exit uint32) []byte {
	const userPSL = uint32(registers.User)<<24 | uint32(registers.User)<<22

	other := []byte{0xD0, 0x8F} // MOVL I^#status, R0
	other = binary.LittleEndian.AppendUint32(other, status)
	other = append(other, 0x50)

	out := []byte{
		0xC0, 0x04, 0x5E, // ADDL2 #4, SP
		0x02, // REI
	}

	leave := []byte{0xD0, 0x8F} // MOVL I^#exit, 4(SP)
	leave = binary.LittleEndian.AppendUint32(leave, exit)
	leave = append(leave, 0xAE, 0x04)
	leave = append(leave, 0xD0, 0x8F) // MOVL I^#psl, 8(SP)
	leave = binary.LittleEndian.AppendUint32(leave, userPSL)
	leave = append(leave, 0xAE, 0x08)
	leave = append(leave, 0xD0, 0x01, 0x50) // MOVL #1, R0

	// The tests, each branch counted from the byte after it.
	const (
		testsLen  = 3 + 2 + 3 + 2 + 3 + 2 // three CMPLs and their branches
		accvioLen = 3 + 2                 // MOVL #12, R0 and BRB out
	)

	afterTests := testsLen + accvioLen
	exitAt := afterTests + len(other) + len(out)

	code := []byte{
		0xD1, 0x6E, 0x01, // CMPL (SP), #1
		0x13, byte(exitAt - 5), // BEQL exit
		0xD1, 0x6E, 0x02, // CMPL (SP), #2
		0x19, byte(afterTests - 10), // BLSS other
		0xD1, 0x6E, 0x04, // CMPL (SP), #4
		0x14, byte(afterTests - 15), // BGTR other
		0xD0, 0x0C, 0x50, // MOVL #SS$_ACCVIO, R0
		0x11, byte(len(other)), // BRB out
	}

	code = append(code, other...)
	code = append(code, out...)
	code = append(code, leave...)

	// BRB out, backward from the byte after this instruction.
	back := (afterTests + len(other)) - (len(code) + 2)

	return append(code, 0x11, byte(int8(back)))
}

// cliInvalidRequest is CLI$_INVREQTYP, "invalid request type".
var cliInvalidRequest = vmsdef.LibrarySymbols["CLI$_INVREQTYP"]

// declareConsoleChangeMode gives process 1 the console's change mode
// handler for supervisor mode, if the process has none.
//
// On VMS a CHMS is how an image's callbacks reach DCL, which declares a
// change mode handler for supervisor mode. VMS 7.1's DCL answered a CHMS
// that a program executed itself with CLI$_INVREQTYP in R0, and the
// program went on (testdata/mode210's C1). A process's command
// interpreter declares such a handler in its stub (internal/dclshell's
// subcli.go). Process 1's interpreter is the console, in Go, with no
// stub, so its handler is a few instructions in a page of S0 that only
// kernel mode can write. The console's own callbacks don't come through
// it: LIB$PAUSE's routine reads the console's commands itself.
//
// Without a handler, a CHMS in process 1 is the condition SS$_CMODSUPR,
// as it is in a process with no command interpreter.
func (m *Machine) declareConsoleChangeMode() error {
	env := m.processOne
	if env == nil || env.ChangeModeHandler(registers.Supervisor) != 0 {
		return nil
	}

	page, err := env.AllocateS0(1, env.Process.PID, "console change mode handler")
	if err != nil {
		return err
	}

	exit := uint32(corevms.ImageDriverPage + corevms.ImageDriverReturn)

	if err := m.images().storeBytes(page, consoleChangeMode(cliInvalidRequest, exit)); err != nil {
		return err
	}

	env.SetChangeModeHandler(registers.Supervisor, page)

	return nil
}

// EnterRoutine enters the routine at addr for a run that the console
// starts: RUN's driver, CALL's routine, a routine that a debugger's
// session calls.
//
// The driver of an image that starts in user mode is entered as a
// command interpreter enters one (cpu.Engine.StartImage): the CPU leaves
// the console's mode for user mode, with the console's stack pointer
// kept in its mode's register, and the driver's frame is the first thing
// on the user stack. A return from that frame is the driver's own call
// of $EXIT.
//
// Any other routine is called on a frame of the console's
// (cpu.Engine.CallEntry), on the stack and in the mode that the CPU is
// in, with args as its arguments. Its RET ends the run.
//
// A routine that is called while process 1's image is stopped in the
// middle of its run (the debugger's CALL, SPAWN at the Ctrl/Y level) is
// called on the image's stack, and its return gives the image its
// registers back (imagecall.go).
func (m *Machine) EnterRoutine(addr uint32, args ...uint32) error {
	if m.imageStarting {
		m.imageStarting = false

		if m.imageInUserMode {
			return m.Engine.StartImage(addr, 0, corevms.UserStackTop, m.images().exitCall)
		}

		return m.Engine.CallEntry(addr, args...)
	}

	if m.inStoppedImage() {
		return m.callInImage(addr, args...)
	}

	return m.Engine.CallEntry(addr, args...)
}

// restoreConsole gives the console the CPU as RUN left it to start
// process 1's image, when the image has ended or is abandoned. If the
// CPU can't come back to process 1 (a nested run), nothing changes.
//
// After an image that started in user mode, the CPU is in the console's
// mode with a PSL that is new and the console's stack pointer, whatever
// mode and stack the image ended in, and the user stack pointer is at
// the user stack's high end (corevms's ResumeIn). Nothing that the image
// left in its registers, its PSL, or its stack counts.
//
// After an image that RUN called from kernel mode, the kernel stack
// pointer is the one that RUN called it with (imageSP). The CPU stays in
// the mode and on the stack it is in: SP is set if that is the kernel
// stack, else KSP, which SP becomes when the CPU next enters kernel
// mode.
func (m *Machine) restoreConsole() {
	if m.ReturnToProcessOne() != nil || m.RunningProcess() != m.processOne {
		return
	}

	if m.imageInUserMode {
		m.imageInUserMode = false
		m.processOne.ResumeIn(m.imageMode, cpu.SentinelReturn, m.imageSP, 0)

		return
	}

	if psl := m.CPU.PSL(); psl.CurMod() == m.imageMode && !psl.IS() {
		m.CPU.SetGPR(registers.SP, m.imageSP)
	} else {
		m.CPU.SetPR(registers.PrivReg(m.imageMode), m.imageSP)
	}
}

// traceLogicals is the logical-name database's Trace hook: it writes
// each line to the CPU's debug writer while SET DEBUG LOGICALS is on.
func (m *Machine) traceLogicals(format string, args ...any) {
	if m.CPU != nil && m.CPU.DebugEnabled(registers.DebugLogicals) {
		fmt.Fprintf(m.CPU.DebugWriter(), "DEBUG: LNM: "+format+"\n", args...)
	}
}
