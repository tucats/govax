package machine

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/hfsrtl"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/hostprint"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lbrrtl"
	"github.com/tucats/govax/internal/librtl"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/mountrtl"
	"github.com/tucats/govax/internal/mthrtl"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/securertl"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmserrors"
)

// minPhysMemory/physMemAlign match alloc_vax's own minimum (8K) and
// rounding (512-byte page) rules for the INIT command's requested memory
// size.
const (
	minPhysMemory = 8192
	physMemAlign  = 512
)

// Machine is the emulated system as the operator sees it: the CPU, its
// memory and engine, the console's symbol table and radix, the address
// space VMINIT lays out, the shim stubs, the images loaded in each
// process, and the hooks the debugger sets. Console embeds it, so its
// fields read as the console's (c.CPU, c.Symbols).
type Machine struct {
	// EngineHooks passes the engine's SYS$ services, shims, ASTs, and
	// exceptions to the running process (services.go).
	corevms.EngineHooks

	// Hooks are what the machine asks of the console that runs it.
	Hooks Hooks

	// Debugger is the machine debugger (internal/debugger), installed by
	// cmd/govax; see debugger.go. GO, CALL, STEP, and RUN of a debug
	// image start a session in it. Nil in a console built without it,
	// where the DEBUG command reports that it isn't available.
	Debugger Debugger

	// NewProcessDebugger, when set, makes a debugger session for a
	// process with a command interpreter, on host (processdebug.go). The
	// debugger installs it with the machine debugger.
	NewProcessDebugger func(host ProcessDebugHost) Debugger

	// RunPoll, when set, is called every so often while the machine
	// debugger runs the machine (PollRun): a multiuser system's SYSDEBUG
	// makes the system loop's polls there (terminal events, host
	// programs).
	RunPoll  func()
	runPolls int

	// ProcessSteps is the command interpreters' side of the process
	// debuggers: the checks at a debugged process's instruction
	// boundaries (processdebug.go). debugged are the processes whose
	// sessions run their images now (SetDebugged).
	ProcessSteps ProcessStepper
	debugged     map[*corevms.Environment]bool

	// PrintRunner runs the printers' host commands (docs/planning/
	// PHASE-161 - print queues.md, Decision 15): cmd/govax gives the
	// host's shell. Nil runs none, each command as if it succeeded, so a
	// console a test makes prints nothing unless it gives a runner (a
	// hostprint.Recorder, or a shell running a command that copies).
	PrintRunner hostprint.Runner

	// HostRoot is the profile's root directory, from which a relative
	// host path a configuration key gives is taken, and Profile the
	// profile's name, safe as a part of a file's name, which the
	// printers' default queue directories carry (docs/planning/PHASE-173
	// - profile roots.md): cmd/govax's. "" for each (a test's console)
	// takes a relative path from the working directory and names the
	// queue directories for no profile.
	HostRoot string

	// HostReports makes the reports of the host's locks (corevms's
	// hostreport.go), nil for none. Each System the machine makes has it.
	HostReports *hostdiag.Reporter
	Profile  string

	// NodeName is the node's name when the configuration key
	// vax.node.name gives none (docs/planning/PHASE-188 - node name.md):
	// cmd/govax gives the host's (corevms.HostNodeName). "" (a test's
	// console) keeps the System's own, GOVAX.
	NodeName string

	// BuildVersion is govax's build version ("1.3-1779"), which cmd/govax
	// gives it: each System the machine makes carries it
	// (corevms.System.GovaxVersion), for the libraries LBRSHR's LBR$OPEN
	// creates. "" (every test's) names no version.
	BuildVersion string

	// Vault is the vault's configuration (docs/planning/PHASE-204 - tape
	// vault.md), which each System the machine makes carries
	// (corevms.System.VaultConfig): cmd/govax's, from --vault and the
	// vax.vault.* keys. The zero value (every test's that doesn't set
	// it) is no vault.
	Vault corevms.VaultConfig

	Engine *cpu.Engine
	CPU    *registers.CPU
	Mem    *vm.Memory

	// AuthorizationFile is the authorization file's host path, which each
	// new System reads (corevms's authorization.go; docs/planning/PHASE-95
	// - authentication.md): cmd/govax's, made before Init. "" gives each
	// System one of its own in memory, as the tests have.
	AuthorizationFile string

	// QueueFile is the queue database's host path (internal/jobqueue;
	// docs/planning/PHASE-98 - batch queues.md, Decision 3), which each
	// new System is given: cmd/govax's, checked before Init. "" is none,
	// as the tests have.
	QueueFile string

	// queues is the session's queue manager, for QueueFile; made by the
	// first newRTL.
	queues *corevms.QueueManager

	// login is process 1's login (LogIn), given again to each new process
	// 1 so that a VMINIT doesn't make it SYSTEM again; nil until then.
	login *corevms.Login

	Symbols *SymbolTable

	Radix       int // 8, 10, or 16
	DepositAddr uint32

	// FieldDots is the expression evaluator's FieldDots, which the debugger
	// sets from its language.
	FieldDots bool

	// stringPoolClosed is true once a multiuser system has closed the
	// console's string pool (stringpool.go).
	stringPoolClosed bool

	Verbose bool

	VMInitValid bool // set by VMINIT (vminit.go); cleared by INIT/ZERO

	// paging is the paging mode the last VMINIT chose (VMInitPaging);
	// INIT and ZERO clear it. Each new System gets it in its Sysgen.
	paging bool

	// pageFileStarted is set once the system has started (StartPageFile:
	// STARTUP.COM has run), after which each new System installs its page
	// file as it's made.
	pageFileStarted bool

	// Regions holds the P0/P1/S0 region bookkeeping VMInit computes (index
	// 0/1/2, matching vax.h's own struct VMREGION array) — kept around
	// purely so a later SHOW MEMORY can display it, matching that struct's
	// own doc comment ("stored in the virtual machine so a SHOW VM command
	// can display them"). Not to be confused with RTL's own RegionSize
	// (corevms.Environment.RegionSize): that's SYS$EXPREG/image-activation
	// high-water-mark bookkeeping for SHOW REGIONS, an unrelated concept
	// that happens to share a name in the C source (see ShowRegions' own
	// doc comment in show.go).
	Regions [3]vmRegion

	// Devices is Phase 09's device table (internal/io) -- separate from
	// the vax_init-gated machine state above, matching the C source's own
	// devices global, which exists independent of alloc_vax and is never
	// reset by ZERO.
	Devices *iodev.DeviceTable

	// Mounts is docs/planning/PHASE-22 - ODS2.md's device-name ->
	// mounted-ODS-2-volume table (internal/rms.MountTable): which VAX device
	// names currently have a real disk-image container mounted on them,
	// populated by the console MOUNT/DISMOUNT commands
	// (internal/dclcmd/device.go). Built once, here, alongside Devices/Logicals
	// rather than by Init/Zero, since a mounted volume — like a defined device
	// or logical name — is operator/session state that has nothing to do with
	// the emulated VAX's own address space, and must survive an
	// INIT/ZERO/VMINIT that wipes that address space (see RTL's own doc comment
	// below for the contrast: RTL is recreated on every one of those, Mounts is
	// not). Injected into each new corevms.Environment the same way
	// Devices/Logicals already are (init.go, vminit.go).
	Mounts *rms.MountTable

	// sourceDirs is the debugger's SET SOURCE search list, and
	// sourceCache the source files read so far, by the file name the
	// debug symbol table gives (source.go).
	sourceDirs []string
	// moduleSourceDirs are SET SOURCE/MODULE's lists, by module name.
	moduleSourceDirs map[string][]string
	sourceCache      map[string][]string

	// instructionLimit and timeLimit are govax's --instruction-limit and
	// --time-limit options (SetRunLimits, misc.go). They are held here,
	// not set on the Engine at once, because the boot script (STARTUP.COM)
	// runs the microkernel's own initialization, which the limits mustn't
	// cut short. They go onto the Engine (cpu.Engine.SetLimits) just
	// before the command given on govax's command line runs
	// (RunCommandLine), and before the interactive prompt starts.
	instructionLimit int
	timeLimit        time.Duration

	// limitStop is the limit error (cpu.ErrInstructionLimitExceeded or
	// ErrTimeLimitExceeded) that most recently stopped a run, recorded by
	// ReportStop (execute.go), which shows the message and otherwise treats
	// the stop as benign. RunCommandLine clears it before the one-shot
	// command and reads it after, so a one-shot run cut short by a limit
	// fails, and govax exits nonzero.
	limitStop error

	// shimBase/shimsReady back Phase 13's SHIM$ stub synthesis (shim.go):
	// shimBase is the dedicated S0 page VMInit reserves for these stubs,
	// and shimsReady guards ensureShims so the table (and the SHIM$
	// symbols pointing into it) is only ever built once per VMInit, since
	// a G^ fixup performed on one RUN must still resolve to the same
	// address on a later RUN.
	shimBase   uint32
	shimsReady bool

	// unresolved are the stubs of run-time library routines govax lacks
	// (unresolved.go), made as fixups reach them; their codes are the
	// current System's, so a new System starts them again (newRTL).
	unresolved unresolvedStubs

	// s0Free is the first S0 virtual address past every region VMInit
	// itself reserves -- see vminit.go's own doc comment on why a live ASM
	// session's S0 content must start here rather than at the assembler's
	// literal default origin.
	s0Free uint32

	// asmSession is the ASM command's persistent assembler state (Phase 12,
	// asm.go): matching the reference tool's own vax.assembler being a
	// single session-wide object, multiple "ASM <file>" commands in a row
	// share one location counter and one symbol table, so a later file can
	// reference an earlier one's labels (e.g. testdata/asm/hello.asm's
	// "@#lib$put_output" resolving to internal/bootdata/files/kernel.asm's own
	// .ENTRY lib$put_output, once kernel.asm has been ASMed first in the
	// same session) exactly as STARTUP.COM's own boot sequence relies on.
	// Reset (nil, so the next ASM lazily creates a fresh one) by VMInit,
	// since its symbol table and deposit pointer would otherwise reference
	// a since-wiped address space.
	asmSession *asm.Assembler

	// assemblerMode is vax.console.assembler_mode (docs/planning/PHASE-19 - ASM
	// REPL.md): once a bare "ASM" command sets this, Dispatcher.Dispatch hands
	// every subsequent line straight to Console.AssembleInteractiveLine instead
	// of the normal verb table/DCL grammar. Reset alongside asmSession (see
	// above).
	assemblerMode bool

	// kernelPlaced is set once ASM has defined EXE$INITIALIZE, the
	// microkernel's entry; from then on the console's own ASM command
	// refuses, and ASM is the debugger's. Reset with asmSession.
	kernelPlaced bool

	// proc1Images is process 1's image state (images.go): its loaded-image
	// list (Phase 13's ICB list), activation symbols, and driver. Reset by
	// RUN itself (matching reset_icb_list, called at the start of every
	// RUN) rather than by Zero/Init, since a loaded image's memory
	// survives independently of the ICB bookkeeping describing it.
	// otherImages is every other process's (Phase 43), by Environment.
	proc1Images *ImageProcess
	otherImages map[*corevms.Environment]*ImageProcess

	// Paths is the search-path policy (docs/planning/PHASE-15 - host system ux.md)
	// every file-reading method on Console (Include, Assemble, imageLoad,
	// LoadROM, LoadNVRAM) resolves an unqualified name through: the name as
	// given, then each of Paths' own search directories, then its embedded
	// fallback. A nil Paths (the default for a Console built without main.go's
	// own startup wiring, e.g. most tests) makes every one of those methods
	// behave exactly as a plain os.ReadFile/os.Open — see
	// internal/respath's own doc comment.
	Paths *respath.Resolver

	// debugHooks are each debugger session's hooks (DebugHooks), by the
	// process it debugs: the machine debugger's under process 1's key,
	// nil, whichever Environment process 1 is after a VMINIT
	// (docs/planning/PHASE-149 - debugger in any process.md, Decision 1).
	// debugFocus is the process whose session is running a command now
	// (FocusDebugger), nil for process 1's.
	debugHooks map[*corevms.Environment]*DebugHooks
	debugFocus *corevms.Environment

	// processOne is process 1, the console's own (newRTL), and
	// processOneLogicals its logical names, which outlive it: made once,
	// by Console.New, and shared with process 1's DCL.
	processOne         *corevms.Environment
	processOneLogicals *lnm.Database

	// consoleDevice is the console terminal's device name, without an
	// underscore or a colon ("TTA0"), which each new System is given
	// (SetConsoleDevice): the terminal process 1 is made on.
	consoleDevice string

	// imageActive is set while an image process 1's RUN started is
	// running (or stopped at a breakpoint): the RET that ends its main
	// routine is its image exit, when user-mode logical names are run
	// down (see ImageRundown). imageStatus is the completion status of
	// the last image RUN ran to its end, and imageEnded says one did
	// (run.go). runHost is RUN's /HOST: the main image is a host file
	// (ReadImage).
	imageActive bool
	imageStatus uint32
	imageEnded  bool
	runHost     bool

	// statusReported says that RUN is running process 1's image and
	// reports its final status when it ends, so the last step of the
	// image's rundown waits for the report (endImageRundown).
	statusReported bool

	// imageSP and imageMode are process 1's stack pointer and access mode
	// when RUN called its image, so an image that never exits gets the
	// stack back at its rundown (EndAbandonedImage), as a returning one
	// gives it back by returning.
	imageSP   uint32
	imageMode registers.AccessMode

	// imageInUserMode says that RUN started process 1's image in user
	// mode on the user stack, with no frame of the console's beneath it
	// (startsInUserMode). imageStarting is set from RUN until the run's
	// first entry of a routine, which is the image's start, in user mode
	// or on a frame (EnterRoutine).
	imageInUserMode bool
	imageStarting   bool

	// imageCalls are what process 1's image had in its registers at each
	// routine that was called while the image was stopped, innermost
	// last (imagecall.go). The routine's return puts them back.
	imageCalls []imageCall
}

// Hooks are what the machine asks of the console that runs it, about
// the DCL whose command is running: process 1's, or a subprocess's
// (subcli.go). Console.New sets them all.
type Hooks struct {
	// Output is where the machine's messages go: the DCL's output.
	Output func() io.Writer

	// Session is the DCL's default directory, in which RUN finds a main
	// image (ReadImage) and the debugger a source file (findSource).
	Session func() *rms.Session

	// ProcessOneOnly is GOVAX_NOTSUBPROC for what in a subprocess's DCL,
	// and nil in process 1's.
	ProcessOneOnly func(what string) error

	// CommandStatus makes status, an image's completion status, the
	// command's ($STATUS), returning the failure to report, or nil for a
	// success.
	CommandStatus func(status uint32) error

	// ControlYTaken says a Ctrl/Y that stopped the run is a command
	// procedure's to act on (dclcontroly.go), so the stop is quiet.
	ControlYTaken func() bool

	// CLIImageEnded is told when env, a process other than process 1,
	// returns from its outermost call: if that was an image its CLI ran,
	// the CLI goes on (true); otherwise the process has ended.
	CLIImageEnded func(env *corevms.Environment) bool

	// NewProcessOne makes process 1 on a new System (newRTL), with its
	// terminal streams, logical names, and session.
	NewProcessOne func(sys *corevms.System) *corevms.Environment

	// ProcessOneStarted is told when process 1 has its process-permanent
	// files (OpenTerminalFiles): its CLI's step, which defines DCL's own
	// names for them. nil for none.
	ProcessOneStarted func(env *corevms.Environment)

	// ProcessDeleted is told of each process the System deletes.
	ProcessDeleted func(env *corevms.Environment)

	// Volumes is the mount engine $MOUNT and $DISMOU call
	// (corevms.VolumeServices), given to the System; nil for none.
	Volumes corevms.VolumeServices

	// Reels loads the tape drives for the host (corevms.HostReels),
	// given to the System; nil for none.
	Reels corevms.HostReels

	// Vault loads drives for the vault (corevms.VaultLoader), given to
	// the System; nil for none.
	Vault corevms.VaultLoader

	// Input is the terminal's input, for XFC$CONSOLE_READ.
	Input func() io.Reader

	// ConsoleCommand runs a command line a program gives
	// XFC$CONSOLE_CMD, returning 0 on success and 1 on failure.
	ConsoleCommand func(line string) uint32

	// RequestQuit ends the session, for XFC$QUIT_EMULATION.
	RequestQuit func()

	// HandleAttention is offered an attention key (Ctrl/C, Ctrl/Y) typed
	// at the terminal t: the console's, while the machine runs
	// (cpu.AttentionHandler), or another, at the scheduler's next look
	// (corevms.System.TerminalAttention). It returns true if it has dealt
	// with the key. The machine's own gives it to the ASTs enabled for it
	// on channels to t, the running process's first; a console key none
	// takes stops the machine, and another terminal's is left pending on
	// it.
	HandleAttention func(t *corevms.Terminal, key byte) bool

	// StopImage makes the image a process's command interpreter runs, or
	// a command that stands for one, exit with a status, reporting false
	// if it runs none: what STOP/QUEUE/ENTRY does (corevms's
	// System.StopImage).
	StopImage func(env *corevms.Environment, status uint32) bool

	// LibraryDir is the host directory of VMS's library files, where a
	// shareable image is looked for after the volumes (ImageLocator); nil
	// reads the vax.library setting.
	LibraryDir func() string
}

// defaultConsoleDevice is the console terminal's device name unless
// SetConsoleDevice gives another: the terminal process 1 is made on.
const defaultConsoleDevice = "TTA0"

// NewMachine returns a Machine with no CPU or memory yet (an INIT must
// make them), whose messages go to out. Process 1's logical names are
// made now, the standard VMS directories and tables for
// corevms.NominalUIC (the same UIC the RTL reports for the process) and
// the process-permanent terminal names, and outlive every INIT. Its
// Hooks are a machine's alone: no DCL, a default directory of its own,
// no terminal input. The console replaces them (Console.New).
func NewMachine(out io.Writer) *Machine {
	logicals := lnm.NewDatabase(corevms.NominalUIC)
	if err := logicals.DefineProcessNames("_" + defaultConsoleDevice + ":"); err != nil {
		// Only reachable if the fixed names above were invalid.
		panic(err)
	}

	mounts := rms.NewMountTable()
	session := rms.NewSession(mounts)
	session.Logicals = logicals

	c := &Machine{
		Symbols:            NewSymbolTable(),
		Radix:              16,   // alloc_vax's own default
		Verbose:            true, // CONSOLE_EXPAND | CONSOLE_VERBOSE default
		Devices:            iodev.NewDeviceTable(),
		Mounts:             mounts,
		processOneLogicals: logicals,
		consoleDevice:      defaultConsoleDevice,
	}

	logicals.Trace = c.traceLogicals
	c.EngineHooks = corevms.EngineHooks{Home: func() *corevms.Environment { return c.processOne }}
	c.Hooks = Hooks{
		Output:         func() io.Writer { return out },
		Session:        func() *rms.Session { return session },
		ProcessOneOnly: func(string) error { return nil },
		CommandStatus: func(status uint32) error {
			if status&1 != 0 {
				return nil
			}

			return vmserrors.ConditionError{Status: status, Text: fmt.Sprintf("image exit status %%X%08X", status)}
		},
		ControlYTaken: func() bool { return false },
		CLIImageEnded: func(*corevms.Environment) bool { return false },
		NewProcessOne: func(sys *corevms.System) *corevms.Environment {
			env, err := corevms.NewEnvironmentOn(sys, logicals, sys.NewConsoleTerminal(nil, out))
			if err != nil {
				panic(err) // the first process on a new System
			}

			env.UseSession(session)

			return env
		},
		Input: func() io.Reader { return nil },
		HandleAttention: func(t *corevms.Terminal, key byte) bool {
			return c.AttentionASTs(t, key)
		},
	}

	return c
}

// StartPageFile installs the page file as the system starts
// (corevms.System.InstallPageFile; docs/planning/PHASE-64 - page file.md, subtask
// 8): cmd/govax calls it once STARTUP.COM has run, before any of the
// user's commands, and from then on each new System (VMINIT, INIT, ZERO)
// installs its own as it's made. With no page file configured, it's the
// system volume's when that's mounted for writing (docs/planning/PHASE-87 -
// system volume.md, Decision 8).
func (m *Machine) StartPageFile() {
	m.pageFileStarted = true

	if m.processOne != nil {
		m.processOne.InstallPageFile()
	}
}

// SetConsoleDevice names the console terminal's device: name is a device
// name, with or without its underscore and colon ("OPA0", "_OPA0:"). The
// multiuser system's console is OPA0: (docs/planning/PHASE-141 -
// multiuser.md, Decision 5); single-user govax's is TTA0:. Process 1's
// process-permanent names (TT, SYS$INPUT, SYS$OUTPUT, SYS$ERROR,
// SYS$COMMAND) are defined anew for it, and the next System (an INIT and
// VMINIT) makes process 1 on a Terminal of that name, which its
// JPI$_TERMINAL, SHOW PROCESS, process-permanent files, and RMS's
// terminal follow. The device record itself is STARTUP.COM's, or the
// caller's (DefineDevice). An error is from defining the names: an
// invalid device name.
func (m *Machine) SetConsoleDevice(name string) error {
	device := strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(name, "_"), ":"))
	if device == "" {
		device = defaultConsoleDevice
	}

	if err := m.processOneLogicals.DefineProcessNames("_" + device + ":"); err != nil {
		return err
	}

	m.consoleDevice = device

	return nil
}

// ConsoleDevice is the console terminal's device name, without an
// underscore or a colon: "TTA0" unless SetConsoleDevice gave another.
func (m *Machine) ConsoleDevice() string { return m.consoleDevice }

// nameNode names sys's node, its SCSNODE and TCP/IP names alike:
// vax.node.name's name, else m.NodeName, else the System's own (GOVAX,
// and the host's name for LIB$GET_HOSTNAME). A name the key gives that isn't a node's
// (which "config set" refuses, and the startup's audit reports) is
// ignored.
func (m *Machine) nameNode(sys *corevms.System) {
	if value := strings.TrimSpace(settings.Get(corevms.NodeNameSetting)); value != "" {
		if _, ok := corevms.ParseNodeName(value); ok {
			sys.SetNodeName(value)

			return
		}
	}

	if m.NodeName != "" {
		sys.SetNodeName(m.NodeName)
	}
}

// newRTL returns a fresh System for the current CPU and memory, sharing
// the machine's devices and mounts, on the engine's system clock, and the
// RTL environment of its first process, process 1, made by the console
// (Hooks.NewProcessOne). The files the old process 1 left open are
// closed first, so what it wrote reaches the volumes (they outlive the
// machine), and so is the old System's page file, so that its volume can
// be dismounted.
func (m *Machine) newRTL() *corevms.Environment {
	if m.processOne != nil {
		m.processOne.CloseFiles()

		if err := m.processOne.ClosePageFile(); err != nil {
			fmt.Fprintf(m.Hooks.Output(), "%%GOVAX-W-PAGEFILE, page file not closed\n%s\n", rms.CauseLines(err, true))
		}
	}

	sys := corevms.NewSystem(m.CPU, m.Mem, m.Devices, m.Mounts)
	sys.SetConsoleDevice(m.consoleDevice)
	librtl.Register(sys.Shims())    // LIBRTL.EXE's routines (docs/planning/PHASE-34 - CREATE DIR.md)
	mthrtl.Register(sys.Shims())    // MTHRTL.EXE's (docs/planning/PHASE-77 - MTHRTL.md)
	lbrrtl.Register(sys.Shims())    // LBRSHR.EXE's (docs/planning/PHASE-90 - VMS help.md)
	securertl.Register(sys.Shims()) // SECURESHR.EXE's (docs/planning/PHASE-93 - file protection.md)
	mountrtl.Register(sys.Shims())  // MOUNTSHR.EXE's and DISMNTSHR.EXE's (docs/planning/PHASE-193 - mount services.md)
	hfsrtl.Register(sys.Shims())    // HFSRTL's, govax's own (docs/planning/PHASE-156 - host file system library.md)
	bindRTLKeys(sys.Shims())        // the same routines by key, for the images (rtlkeys.go)
	m.unresolved = unresolvedStubs{}

	// The old System's other processes are gone with it, and so is their
	// image state; process 1's is the console's and stays (images.go).
	m.otherImages = nil

	m.nameNode(sys)
	sys.GovaxVersion = m.BuildVersion
	sys.HostReports = m.HostReports

	if m.processOne != nil {
		sys.TakeHostReports(m.processOne.System)
	}

	sys.SetProcessSettings(processSettings())
	sys.SetSysgen(sysgenSettings(m.paging))
	sys.HostRequiresSYSPRV = settings.GetBool(corevms.HostSYSPRVSetting)
	sys.HostLocked = !settings.GetBool(corevms.MultiuserHostSetting)
	sys.RemoteUnprivileged = settings.GetBool(corevms.MultiuserUnprivilegedSetting)
	sys.FConfigRequiresSYSPRV = settings.GetBool(corevms.FConfigSYSPRVSetting)
	sys.FConfigKeySet = settings.Exists(corevms.FConfigSYSPRVSetting)
	sys.PrintHost = corevms.PrintHost{Settings: settings.Get, Runner: m.PrintRunner,
		Place: hostprint.Place{Root: m.HostRoot, Profile: m.Profile}}
	vmserrors.ShowCause(settings.GetBool(vmserrors.CauseSetting))
	sys.SetAuthorizationFile(m.AuthorizationFile)
	// The queue manager is the session's, kept across the Systems an
	// INITIALIZE/MEMORY makes, so that it keeps running (and keeps its
	// lock) through them.
	if m.queues == nil || m.queues.Path() != m.QueueFile {
		m.queues.Close()
		m.queues = corevms.NewQueueManager(m.QueueFile)
	}

	m.queues.SetAutostart(queueAutostart())

	sys.SetQueueManager(m.queues)

	// A manager this session already runs had its jobs' processes in the
	// old System, gone with it: they end as at a session's end.
	if err := sys.EndOrphanedJobs(); err != nil {
		fmt.Fprintf(m.Hooks.Output(), "%%GOVAX-W-QUEUES, batch jobs of the old system not ended\n%s\n", rms.CauseLines(err, true))
	}

	// The security settings kept across a boot on the system volume
	// (docs/planning/PHASE-192 - device security.md, Decisions 7 and 9):
	// VMS$OBJECTS.DAT's disk profiles and device templates, and
	// VMS$AUDIT_SERVER.DAT's alarms and audits, read as the System is
	// made, before STARTUP.COM defines its devices. One that can't be
	// read leaves its settings as shipped, and the operator is told.
	if device := m.Mounts.System(); device != "" {
		sys.LoadSecurityFiles(device, func(lines []string) {
			fmt.Fprintln(m.Hooks.Output(), strings.Join(lines, "\n"))
		})
	}

	// A process $CREPRC creates activates its image with the console's
	// image activator (docs/planning/PHASE-45 - create and delete process.md,
	// subtask 5).
	sys.ActivateImage = m.ActivateCreatedImage

	// $MOUNT and $DISMOU (MOUNTSHR's and DISMNTSHR's routines) call the
	// console's mount engine (docs/planning/PHASE-193 - mount services.md).
	sys.Volumes = m.Hooks.Volumes
	sys.Reels = m.Hooks.Reels
	sys.VaultConfig = m.Vault
	sys.VaultLoader = m.Hooks.Vault

	// An interrupt key typed at a terminal other than the console (the
	// engine's key is the console's) is offered as the console's is.
	sys.TerminalAttention = func(t *corevms.Terminal, key byte) bool { return m.Hooks.HandleAttention(t, key) }

	// A stopped batch job's image is made to exit, the job going on
	// (corevms's settleJobs).
	sys.StopImage = func(env *corevms.Environment, status uint32) bool {
		return m.Hooks.StopImage != nil && m.Hooks.StopImage(env, status)
	}

	// A deleted process's image state goes with it
	// (docs/planning/PHASE-45 - create and delete process.md, subtask 6), and
	// so does whatever the console keeps for it.
	sys.ProcessDeleted = func(env *corevms.Environment) {
		delete(m.otherImages, env)

		if m.Hooks.ProcessDeleted != nil {
			m.Hooks.ProcessDeleted(env)
		}
	}

	// The traceback dump names PCs from the main image's debug symbol
	// table only: VMS's left shareable images' PCs unnamed, though one
	// was linked with traceback (docs/planning/PHASE-70 - traceback.md).
	//
	// A PC in system space is the system's code on VMS, which rule 1
	// names from the image's last routine; in govax the only such code a
	// program's frames return to is EXE$ASTRET, the AST exit. The rest
	// of govax's S0 code there (shim stubs, kernel.asm's LIBRTL routines)
	// stands in for shareable images' code, which VMS has in P0, so it
	// gets their blank columns. So does a PC in a shareable image the
	// program activated: govax places one right after the image, where
	// rule 1 would name it from the image's last routine, VMS's further
	// off (TB70SHR at 24000), where it doesn't (unconfirmed for a
	// shareable image within the limit on VMS).
	sys.TraceName = func(env *corevms.Environment, pc uint32, exact bool) corevms.TraceName {
		unnamed := corevms.TraceName{Rel: pc}

		if pc >= maxP1 && pc != m.ASTExit() {
			return unnamed
		}

		icbs := m.ImageState(env).ICBList
		if len(icbs) == 0 {
			return unnamed
		}

		for _, icb := range icbs[1:] {
			if pc >= icb.Base && pc <= icb.End {
				return unnamed
			}
		}

		n := icbs[0].Debug.TraceName(pc, exact)
		routine, line := m.compilerTraceName(pc, exact, n)
		name := corevms.TraceName{Module: n.Module, Routine: routine, Rel: n.Rel, Line: line}

		// The rows of the calls PL/I's /OPTIMIZE expanded in line
		// around the PC, which the table names as they are to be
		// shown.
		for _, c := range n.Callers {
			name.Callers = append(name.Callers, corevms.TraceName{Module: c.Module, Routine: c.Routine, Rel: c.Rel, Line: c.Line})
		}

		return name
	}

	// LIB$FIND_IMAGE_SYMBOL activates a shareable image during a run
	// (imagesymbol.go).
	sys.FindImageSymbol = func(env *corevms.Environment, file, defaultSpec, symbol string) (corevms.ImageSymbol, error) {
		return m.ImageState(env).FindImageSymbol(file, defaultSpec, symbol)
	}

	// An AST routine returns to EXE$ASTRET in S0, as on VMS, once the
	// stubs are in place (docs/planning/PHASE-70 - traceback.md, subtask 9).
	sys.ASTExit = m.ASTExit

	// $SETIMR's timers run on the engine's system time, the same time
	// base as the interval clock (docs/planning/PHASE-26 - more system
	// services.md subtask 11).
	if m.Engine != nil {
		sys.Clock = m.Engine.SystemTime
		sys.BootTime = sys.Clock() // $GETSYI's SYI$_BOOTTIME: now, on that clock

		// CPU time is charged from the engine's busy time, which moves
		// only while instructions run (docs/planning/PHASE-140 - process
		// accounting.md).
		sys.SetBusyTime(m.Engine.BusyTime, m.Engine.PauseBusy)

		// With vax.process.scheduler on, the System is the engine's
		// scheduling hook (docs/planning/PHASE-44 - scheduler.md); off, the
		// engine has none and never pays for one.
		if sys.ProcessSettings.Scheduler {
			sys.InstallScheduler(m.Engine)
		}
	}

	env := m.Hooks.NewProcessOne(sys)
	m.processOne = env

	// The user process 1 logged in as is the new one's too, with no new
	// login recorded.
	if m.login != nil {
		env.LogIn(m.login)
		env.OwnConsoleTerminal()
	}

	// LOGINOUT's step: the console terminal as process 1's SYS$INPUT,
	// SYS$OUTPUT, SYS$ERROR, and SYS$COMMAND, process-permanent files
	// (docs/planning/PHASE-71 - process-permanent files.md, subtask 5). Defining
	// the names can fail only for a full process table of names.
	if err := env.OpenTerminalFiles(); err != nil {
		fmt.Fprintf(m.Hooks.Output(), "%%GOVAX-W-PPF, files of the terminal not opened\n%s\n", rms.CauseLines(err, false))
	}

	// Then the CLI's (DCL's own SYS$OUTPUT, and its command procedures'
	// files if it is running some: VMINIT in STARTUP.COM).
	if m.Hooks.ProcessOneStarted != nil {
		m.Hooks.ProcessOneStarted(env)
	}

	if m.pageFileStarted {
		env.InstallPageFile()
	}

	// A condition nobody handled goes to the debugger first, if there is
	// one that wants it (debughooks.go).
	m.routeConditions(env, nil)

	return env
}

// Paging reports whether the last VMINIT turned VMS paging on.
func (m *Machine) Paging() bool { return m.paging }

// Initialized reports whether an INIT command has allocated a machine yet
// (matching the C source's vax_init flag).
func (m *Machine) Initialized() bool { return m.Engine != nil }

// requireInit is the common guard nearly every command runs first.
func (m *Machine) requireInit() error {
	if !m.Initialized() {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	return nil
}

// requireKernelMode matches the handful of commands (VMINIT, INIT/ROM, ...)
// that additionally refuse to run outside kernel mode.
func (m *Machine) requireKernelMode() error {
	if m.CPU.PSL().CurMod() != registers.Kernel {
		return vmserrors.New(vmserrors.CLI_NOTKERNEL)
	}

	return nil
}

// withKernelMode runs fn with the CPU temporarily forced into kernel mode,
// restoring whatever mode was active before -- matching RUN's own identical
// save/force/restore around image loading (run.go's own comment: "must run
// ... in kernel mode regardless of the mode the console happened to be in").
// Console-driven memory access (EXAMINE/DEPOSIT, ASM's own code deposit,
// image loading, SHIM$ stub synthesis) is conceptually the operator's
// console reaching into memory directly, not an access made by whatever
// program the CPU was last running -- on real VAX hardware this is
// privileged/physical console access, independent of the halted program's
// own PSL. Without this, any of those console operations that touch S0
// (kernel-write-only) pages fail with a protection violation the moment a
// program has ever legitimately dropped the CPU to a non-kernel mode and
// then halted there (see kernel.asm's own EXE$INITIALIZE, which does
// exactly that as its normal, designed completion).
func (m *Machine) withKernelMode(fn func() error) error {
	return m.withMode(registers.Kernel, fn)
}

// withDebugMode runs fn, a debugger's read or write of memory, in the
// debugger's access mode: kernel for the machine debugger, the console's
// own access (withKernelMode), and user for a process's debugger, which
// reads and writes as its program does, with the program's protection
// (docs/planning/PHASE-149 - debugger in any process.md, Decision 7).
func (m *Machine) withDebugMode(fn func() error) error {
	if m.processDebugging() {
		return m.withMode(registers.User, fn)
	}

	return m.withMode(registers.Kernel, fn)
}

// withMode runs fn with the CPU's current mode (and its stack) mode, and
// puts the mode it had back.
func (m *Machine) withMode(mode registers.AccessMode, fn func() error) error {
	saved := m.CPU.PSL().CurMod()
	m.Engine.SetModeStack(mode, false)

	defer m.Engine.SetModeStack(saved, false)

	return fn()
}

// Evaluator returns an Evaluator bound to this console's symbol table,
// radix, and current deposit address.
func (m *Machine) Evaluator() *Evaluator {
	// A name the debugger knows is the session's that is running a
	// command (debughooks.go).
	hooks := m.focusedHooks()

	return &Evaluator{
		Symbols: m.Symbols, Radix: m.Radix, Here: m.DepositAddr, Mem: m.Mem, CPU: m.CPU,
		FieldDots: m.FieldDots,
		NoStrings: m.stringPoolClosed,
		Names:     hooks.Names,
		Hidden:    m.HiddenFromDebugger,
		Debug:     imageNames{m: m},
		Builtins:  hooks.Builtins,
		Register:  hooks.Register,
		Scoped:    hooks.Scoped,
		Load: func(addr uint32) (uint32, error) {
			v, err := m.loadSized(addr, SizeLongword)
			if err != nil {
				return 0, vmserrors.New(vmserrors.DBG_NOACCESSR, addr)
			}

			return v, nil
		},
		LoadSized: func(addr, size uint32) (uint32, error) {
			sz := SizeLongword

			switch size {
			case 1:
				sz = SizeByte
			case 2:
				sz = SizeWord
			}

			v, err := m.loadSized(addr, sz)
			if err != nil {
				return 0, vmserrors.New(vmserrors.DBG_NOACCESSR, addr)
			}

			return v, nil
		},
	}
}

// Printf writes to the console's output stream, matching the C source's
// direct printf calls.
func (m *Machine) Printf(format string, args ...any) {
	fmt.Fprintf(m.Hooks.Output(), format, args...)
}

// allocPhysMemory returns bytes normalized to alloc_vax's own minimum-size
// and 512-byte-alignment rules.
func allocPhysMemory(bytes uint32) uint32 {
	aligned := bytes &^ (physMemAlign - 1)
	if aligned < minPhysMemory {
		aligned = minPhysMemory
	}

	if aligned != bytes {
		aligned += physMemAlign
	}

	return aligned
}

// queueAutostart is vax.queue.autostart: whether the queue manager's start
// in a session brings each queue back as the last session left it. It is
// on unless the key is set false.
func queueAutostart() bool {
	if !settings.Exists(corevms.QueueAutostartSetting) {
		return true
	}

	return settings.GetBool(corevms.QueueAutostartSetting)
}
