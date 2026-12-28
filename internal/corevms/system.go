package corevms

import (
	"sync/atomic"
	"time"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/hostdiag"

	"github.com/tucats/govax/internal/cpu"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lck"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/symbiont"
	"github.com/tucats/govax/internal/vm"
)

// System is the state one emulated VAX/VMS system has once, however many
// processes run on it (docs/planning/PHASE-43 - processes.md): the machine (one
// CPU, one physical memory), the tables of system services and RTL shims, the
// devices and mounted volumes, the mailboxes, common event flag clusters,
// and OPCOM's state, the system's clock, boot time, and node name, and
// the process table.
//
// On VMS this is what lives in system space (S0) and is the same in every
// process: the I/O database, the mailbox and event-flag-cluster lists,
// the system's time. A process's own state (its channels, open files,
// event flags, ASTs, heap, ...) is in its Environment, and every
// Environment points to the one System it runs on.
//
// The console builds a System on each INIT, VMINIT, and ZERO, since they
// make a new machine; the device and mount tables it's given are the
// console's own, which outlive the machine.
type System struct {
	mem *vm.Memory
	cpu *registers.CPU

	// shims and services are the LIB$/CRTL shim and SYS$ service
	// registries the XFC$SHIM and XFC$P1VECTOR selectors dispatch
	// through (shim.go, service.go). They're the same for every process,
	// so they're built once per System.
	shims    *ShimTable
	services *ServiceTable

	// Devices is Phase 09's device table (internal/io), injected rather
	// than owned here: the console and every process see the same table,
	// and it outlives an INIT/VMINIT/ZERO.
	Devices *iodev.DeviceTable

	// Mounts is docs/planning/PHASE-22 - ODS2.md's device-name ->
	// mounted-ODS-2-volume table (internal/rms.MountTable), injected the same
	// way Devices is: it's owned by internal/console's Console (constructed
	// once, alongside Devices — a MOUNT command's effect must still be visible
	// after a later VMInit/Zero rebuilds this System from scratch).
	Mounts *rms.MountTable

	// hostOpeners is the table of host file openers for a system with no
	// mount table (HostOpeners).
	hostOpeners hfs.Openers

	// EventFlagClusters is the system-wide table of common event flag
	// clusters $ASCEFC creates and associates (eventflags.go). A process's
	// own event flags and associations are in its Process.
	EventFlagClusters *CommonEventFlags

	// Mailboxes are the mailboxes $CREMBX has created (mailbox.go). Like
	// common event flag clusters they're in system memory on VMS, so
	// INIT/VMINIT/ZERO start with none.
	Mailboxes *MailboxTable

	// Sections are the global sections $CRMPSC has created (gblsec.go),
	// system state like the mailboxes.
	Sections *GlobalSections

	// auth is the authorization file: the accounts and the rights
	// database's identifiers (authorization.go, users.go, rights.go).
	auth authorization

	// queues is the session's queue manager, nil for none (queues.go).
	queues *QueueManager

	// batch are the executing batch jobs' processes, by entry number;
	// jobEnds each job's last end, numbered by endSeq, for SYNCHRONIZE;
	// syncWaits the $SNDJBC SYNCHRONIZE_JOBs not yet complete (batch.go).
	batch map[int]*batchRun

	// jobsCompleted counts the batch jobs whose processes this System
	// has ended (CompletedJobs).
	jobsCompleted uint64
	jobEnds       map[int]jobEnd
	endSeq        uint64
	syncWaits     []*syncWait

	// PrintHost is how the printers reach the host, and printing and
	// printers the print jobs printing now and each printer queue's
	// symbiont (printjobs.go).
	PrintHost PrintHost
	printing  map[int]*printRun
	printers  map[string]*symbiont.Printer

	// directs are the commands printing direct writes to the printers
	// (printdirect.go).
	directs []*directRun

	// keptProfiles are the disks' security profiles that have been
	// changed, by device name, kept for a drive made afterwards as
	// VMS$OBJECTS.DAT keeps them; templates are the DEVICE class's
	// templates, nil for VMS's as shipped (devprofile.go).
	keptProfiles map[string]iodev.SecurityProfile
	templates    []deviceTemplate

	// alarms and audits are SET AUDIT's events (audit.go), nil until
	// set or read: VMS 7.1's as shipped.
	alarms, audits *auditEvents

	// alarming is set while an alarm is sent, so that an alarm a check
	// raises while it is written isn't sent too (devalarm.go).
	alarming bool

	// consoleUser is the process logged in at a console that isn't a
	// session's (a single-user govax's process 1), which owns the
	// console's terminal however late STARTUP.COM defines it
	// (OwnConsoleTerminal).
	consoleUser *Environment

	// sectionFiles counts the sections using each file (filesec.go).
	sectionFiles map[PageSource]*sectionFile

	// pageFile is the page file, once it's open, and pageFileState how
	// far the System has got with opening it (pagefile.go).
	pageFile      *PageFile
	pageFileState pageFileState

	// mpwStuck is how many frames the modified page writer last passed
	// over because it can't write them (mpw.go).
	mpwStuck int

	// reclaimStuck is how many frames the reclaimer's writing last passed
	// over (reclaim.go).
	reclaimStuck int

	// pageFileFull is set when the writer found the page file full, and
	// cleared when a block is freed; pageFileFullTold once the console
	// has been told, which it is once per page file. memoryOut is set
	// when a fault failed for want of a frame, and cleared by the next
	// fault resolved; the console is told each time it's set
	// (pagefile.go's exhaustion notices).
	pageFileFull     bool
	pageFileFullTold bool
	memoryOut        bool

	// PageCounts are the system's paging counts: its page faults by kind,
	// and what the modified page writer and the reclaimer have done
	// (accounting.go).
	PageCounts PageCounts

	// Locks is the lock database (internal/lck, Phase 47): every
	// resource and lock $ENQ and RMS have made, system state too.
	Locks *lck.Manager

	// Operator is OPCOM's state: each operator terminal's classes, the
	// outstanding operator requests, and the operator log (opcom.go).
	Operator *operatorState

	// alarmQueue is the security alarms the SSH listener posted
	// (alarm.go).
	alarmQueue alarmQueue

	// reportQueue is the operator's reports the listeners posted
	// (report.go).
	reportQueue reportQueue

	// HostReports makes the reports of the host's locks (hostreport.go);
	// nil for none, a test's system unless the test asks.
	HostReports *hostdiag.Reporter

	// hostTasks is the work the host's goroutines have posted for the
	// machine to do (hosttask.go).
	hostTasks hostTaskQueue

	// ConsoleLog, if not nil, is given OPCOM's messages for the console
	// when the system has no console terminal: a headless system's
	// standard output (opcom.go).
	ConsoleLog func(text string)

	// ConsoleReturns says the console is a terminal like the others, a
	// multiuser system's in docs/planning/PHASE-185 - console logins.md:
	// its session's LOGOUT logs it out, and its line goes back to the
	// console's login dialog (consoleline.go). False is Phase 184's
	// console, whose LOGOUT is the system's shutdown, and single-user
	// govax's.
	ConsoleReturns bool

	// idleConsole is the console's writer while no one is logged in
	// there (SetIdleConsole), as a Terminal with no line.
	idleConsole *Terminal

	// KnownFiles is the known file list INSTALL keeps and the image
	// activator reads (knownfiles.go; docs/planning/PHASE-94 -
	// privileges.md, Decision 9).
	KnownFiles *KnownFileList

	// Clock returns the current system time in VMS format (100ns units
	// since 17-Nov-1858), what $SETIMR's timers run on. NewSystem sets it
	// to the host clock; the console replaces it with its Engine's
	// SystemTime, the time base the interval clock also uses (timers.go).
	Clock func() uint64

	// BootTime is when the system "booted", in VMS time: $GETSYI's
	// SYI$_BOOTTIME. NewSystem sets it to Clock's time; the console
	// resets it after rebinding Clock, so it's the time of the INIT,
	// VMINIT, or ZERO that built this System.
	BootTime uint64

	// NodeName is the system's node name ($GETSYI's SYI$_NODENAME), the
	// prefix of its full device names: GOVAX from NewSystem, and the
	// console's (vax.node.name, or the host's short name) from
	// SetNodeName (hostname.go).
	NodeName string

	// HostName is the node's TCP/IP host name, which LIB$GET_HOSTNAME
	// gives: NewSystem sets it to the host's name up to its first "."
	// (hostLabel), and SetNodeName to the node name. Empty is a VMS with
	// no TCP/IP stack, as VMS 7.1 was on the probes' VAX.
	HostName string

	// ProcessSettings are the multiprocessing settings
	// (procsettings.go). NewSystem sets the defaults; the console
	// replaces them with the vax.process.* settings
	// (SetProcessSettings, which also gives the scheduler its quantum).
	ProcessSettings ProcessSettings

	// HostRequiresSYSPRV is the configuration key vax.sysprv.host
	// (hostaccess.go): true makes every use of a host file need SYSPRV.
	// NewSystem leaves it false; the machine sets it from the key.
	HostRequiresSYSPRV bool

	// HostLocked is the configuration key vax.multiuser.host, negated
	// (hostaccess.go): true closes the host to every process of a remote
	// job (Environment.RemoteOrigin), whatever its privileges. NewSystem
	// leaves it false; the machine sets it from the key, whose default,
	// false, locks the host. It means nothing without remote logins.
	HostLocked bool

	// RemoteUnprivileged is the configuration key
	// vax.multiuser.unprivileged (remoteprivilege.go): true refuses the
	// remote login of an account that holds a privilege that controls
	// the system, or whose UIC is in a system group.
	// NewSystem leaves it false; the machine sets it from the key.
	RemoteUnprivileged bool

	// GovaxVersion is govax's build version ("1.3-1779"), for what names
	// govax's own tools: a library LBR$OPEN creates names its librarian
	// with it (buildver.Librarian), as LIBRARY/CREATE does. NewSystem
	// leaves it "" (no version); the machine sets it from
	// Machine.BuildVersion, which cmd/govax gives it.
	GovaxVersion string

	// FConfigRequiresSYSPRV is the configuration key vax.sysprv.fconfig
	// (hostaccess.go): true makes F$CONFIG need SYSPRV. NewSystem leaves
	// it false; the machine sets it from the key.
	FConfigRequiresSYSPRV bool

	// FConfigKeySet is whether the configuration gives vax.sysprv.fconfig
	// at all. When it doesn't, a multiuser system makes F$CONFIG need
	// SYSPRV anyway (ConfigAllowed; docs/SECURITY.md, finding S1-10):
	// the configuration names host paths, which its users needn't see.
	// The machine sets it.
	FConfigKeySet bool

	// Sysgen holds the system parameters (sysgen.go). NewSystem sets
	// the defaults; the console replaces them with the vax.sysgen.*
	// settings (SetSysgen).
	Sysgen Sysgen

	// ActivateImage activates image in env's process, a process $CREPRC
	// created, at its startup (startup.go): it loads the image and the
	// shareable images it needs into the process's P0 and returns the
	// address of a procedure that runs it. The procedure calls the
	// image's main routine (after a $HIBER when hibernate is set), then
	// $EXIT with what it returned, as RUN's IMAGE$INIT driver does. The
	// console installs it, since image activation is the console's and
	// corevms can't import the console; nil means created processes
	// can't start.
	ActivateImage func(env *Environment, image string, hibernate bool) (uint32, error)

	// Interpreter is the command interpreter a process created to run one
	// (LIB$SPAWN's, or $CREPRC's of LOGINOUT) runs instead of an image
	// (cliprocess.go, docs/planning/PHASE-48 - LIB_SPAWN.md). The console
	// installs it, as it does ActivateImage; nil means such processes can't
	// start.
	Interpreter CommandInterpreter

	// ProcessDeleted, if set, is called when a process has been deleted
	// (DeleteProcess), for what the console keeps for each process (its
	// image state) to go too.
	ProcessDeleted func(env *Environment)

	// TraceName, if set, names a PC in env's main image for the
	// traceback dump (traceback.go): exact says the PC is a fault's, not
	// a return address. The console installs it, from the image's debug
	// symbol table; nil, or a PC the table doesn't describe, leaves the
	// dump's columns blank.
	TraceName func(env *Environment, pc uint32, exact bool) TraceName

	// FindImageSymbol, if set, is LIB$FIND_IMAGE_SYMBOL's image
	// activator (imagesymbol.go): it activates the shareable image file
	// in env's process, if this image hasn't already, and looks symbol up
	// in it. Image activation is the console's, so the console installs
	// it; nil means no image can be activated during a run.
	FindImageSymbol func(env *Environment, file, defaultSpec, symbol string) (ImageSymbol, error)

	// ASTExit, if set, returns the address of EXE$ASTRET, the AST exit
	// in system space (ast.go's ASTExitStub), or 0 while it isn't in
	// memory. The console installs it; nil, or 0, has an AST routine
	// return straight to the SYS$CLRAST P1-vector entry.
	ASTExit func() uint32

	// sched is the scheduler (schedule.go): every process in procs is
	// in it, by PID. It only decides anything while the engine has the
	// System installed as its scheduling hook.
	sched *sched.Scheduler

	// engine is the engine the System is the scheduling hook of
	// (InstallScheduler), or nil when the scheduler isn't in use; then
	// waiting services spin as they always have (waits.go).
	engine *cpu.Engine

	// waiters counts the processes waiting in the scheduler (those with
	// Environment.waiting set), so the scheduler skips testing them
	// when there are none.
	waiters int

	// idleSpinning is set while every process waits with no timer due to
	// end a wait, the waiters retrying their services (idle.go), so the
	// SET DEBUG PROCESS trace notes that only once.
	idleSpinning bool

	// BusyTime reads the busy-time meter: how long the machine has spent
	// running instructions, in VMS time units (cpu.Engine.BusyTime). CPU
	// time is charged from it (showsys.go). Set it with SetBusyTime; nil
	// in a System with no engine, which charges system time.
	BusyTime func() uint64

	// busyPause stops that meter over a host wait and returns what
	// starts it again (PauseBusy); nil when the meter needs no pausing.
	busyPause func() func()

	// lastCharge is the busy time at which CPU time was last charged to
	// the process the CPU held (showsys.go's accountTime), and
	// chargedTime everything charged to any process since the boot: the
	// rest of the uptime is the null process's.
	lastCharge, chargedTime uint64

	// procs is the process table: every process's Environment by its
	// PID's index, and which one is current (proctable.go).
	procs *processTable

	// s0 is the pool of S0 pages new processes' page tables, stacks, and
	// PCBs come from (s0pool.go); nil until the console's VMINIT.
	s0 *S0Pool

	// sharedP1 is the P1 pages every process maps onto the same physical
	// pages: the P1 vector's (ShareP1, addrspace.go).
	sharedP1 []sharedPage

	// reading are the terminals with reads in their queues, in the
	// order they came to have one (terminal.go).
	reading []*Terminal

	// writing are the driven terminals with $QIO writes waiting to be
	// queued, in the order they came to have one (outq.go).
	writing []*Terminal

	// terminals are the System's terminal devices' Terminals, by device
	// name ("TTA0"; termobj.go).
	terminals map[string]*Terminal

	// idleUnits are the Terminals standing for terminal devices with no
	// line, made at a channel's first read or write (idleTerminal,
	// termobj.go), by device name.
	idleUnits map[string]*Terminal

	// logins are the interactive logins' limit and terminal units
	// (interactive.go).
	logins loginTable

	// loginQueue is the logins a network listener asked for (PostLogin).
	loginQueue loginQueue

	// idle is the idle timeout (idlelogout.go).
	idleLogout idleTimeout

	// announcement is SYS$ANNOUNCE's text, for the listener (announce.go).
	announcement atomic.Pointer[string]

	// consoleName is the console terminal's device name, "" for the
	// default, TTA0 (SetConsoleDevice, termobj.go).
	consoleName string

	// interruptNoted is set when an interrupt key is typed at a terminal
	// in the table (Terminal.Interrupt), from any goroutine, and cleared
	// by the look that offers it (offerInterrupts).
	interruptNoted atomic.Bool

	// wakeup is signalled (Wake) when something outside the machine may
	// have ended a wait: a line has keys or hangs up, a driven terminal's
	// output drains, an interrupt key is typed, a host program ends. The
	// idle wait on the host's clock (idle.go's idleHost) and the wait for
	// a key on the instruction-count clock (waitForTerminalInput) select
	// on it.
	wakeup chan struct{}

	// frozenRead is set while ReadLineFrozen waits (frozen.go).
	frozenRead bool

	// IdleHook, when set, is the system loop's (dclshell's RunSystem):
	// idle calls it when no process is computable, before it waits, and
	// on the host's clock after each wake-up. It may type at terminals (a
	// test harness does), and it returns true when the loop is to stop:
	// idle then returns no process, and the scheduler's caller gets
	// ErrNoComputableProcess.
	IdleHook func() bool

	// idleRetries counts the idle loop's rounds of retryWaiters, for
	// tests that hold an idle system to its rate (IdleRetries).
	idleRetries atomic.Uint64

	// idleNow is set while the machine waits in the host with no process
	// to run (markIdle), and idleNotify, if set, is called each time such
	// a wait begins: the script engine's view of the machine from another
	// goroutine (Idle, SetIdleNotify; docs/planning/PHASE-165 - terminal
	// scripts.md, Decision 9).
	idleNow    atomic.Bool
	idleNotify atomic.Pointer[func()]

	// shutdown is set once a multiuser system is to shut down
	// (RequestShutdown, shutdown.go). Any goroutine may set it, a
	// signal's among them; the system loop reads it.
	shutdown atomic.Bool

	// StopImage, if set, makes the image env's command interpreter runs
	// (or a command DCL runs in Go that stands for one, MOUNT waiting for
	// an operator) exit with status, as $FORCEX does, and reports true;
	// false if env runs none. STOP/QUEUE/ENTRY's job goes on when it
	// does, and is deleted otherwise (settleJobs). It is called while the
	// queue database is being changed, so it may not reach it. The
	// machine sets it to its Hooks.StopImage.
	StopImage func(env *Environment, status uint32) bool

	// Volumes is the mount engine the volume services, $MOUNT and
	// $DISMOU, call (volumeservices.go); nil until the console sets it, when
	// both return SS$_UNSUPPORTED.
	Volumes VolumeServices

	// Reels loads and unloads the tape drives for the host, out of band
	// (hosttask.go): a terminal script's ATTACH REEL and DETACH REEL. Nil
	// until the console sets it.
	Reels HostReels

	// VaultConfig is the vault's configuration (vaultconfig.go): the
	// zero value, no vault, until the machine sets it from cmd/govax's.
	VaultConfig VaultConfig

	// volumeWaits are the processes' silent waits for volumes in drives
	// (vaultneed.go), which the vault serves.
	volumeWaits []*VolumeWait

	// VaultLoader loads drives for the vault (vault.go): the console's.
	// Nil, with no vault, until the console sets it.
	VaultLoader VaultLoader

	// vault is the vault's state (vault.go): what it has seen and when.
	vault vaultState

	// TerminalAttention, if set, is offered an interrupt key typed at a
	// terminal t (Terminal.Interrupt): it returns true if something took
	// it (a process's Ctrl/C or Ctrl/Y AST, or a command interpreter).
	// Unset, the key goes to the ASTs enabled for it (AttentionAt). The
	// machine sets it to its Hooks.HandleAttention.
	TerminalAttention func(t *Terminal, key byte) bool

	// TerminalStatus, if set, is called when Ctrl/T is typed at a driven
	// terminal whose DCL has SET CONTROL=T (Terminal.SetControlT), in
	// place of the status line (ctrlt.go): a test's hook.
	TerminalStatus func(t *Terminal)

	// intrusions is the listeners' break-in database, nil without
	// listeners (intrusion.go).
	intrusions IntrusionDatabase

	// nodeShutdown is a SYSMAN SHUTDOWN NODE's shutdown, and
	// shutdownMinute its countdown's minute, 0 for a real one
	// (nodeshutdown.go).
	nodeShutdown   nodeShutdownState
	shutdownMinute time.Duration
}

// NewSystem returns a new System driving cpu and mem, sharing devices and
// mounts with whatever else (the console) also uses them. Mailbox devices
// left in the device table by a previous System are removed: their
// messages were in that machine's memory.
func NewSystem(cpu *registers.CPU, mem *vm.Memory, devices *iodev.DeviceTable, mounts *rms.MountTable) *System {
	sys := &System{
		mem:      mem,
		cpu:      cpu,
		wakeup:   make(chan struct{}, 1),
		shims:    NewShimTable(),
		services: NewServiceTable(),
		Devices:  devices,
		Mounts:   mounts,

		EventFlagClusters: NewCommonEventFlags(),
		Mailboxes:         NewMailboxTable(),
		Sections:          NewGlobalSections(),
		Locks:             lck.NewManager(),
		Operator:          newOperatorState(),
		KnownFiles:        NewKnownFileList(),
		Clock:             wallClock,
		NodeName:          nominalNodeName,
		HostName:          hostLabel(),
		ProcessSettings:   DefaultProcessSettings(),
		Sysgen:            DefaultSysgen(),
		procs:             newProcessTable(),
		sched:             sched.New(DefaultProcessQuantum),
	}

	// The tape labels RMS writes are dated by the system's clock, as the
	// ACP's are (tapeToday), even when a test sets it.
	if mounts != nil {
		mounts.Clock = sys.now
	}

	// Every device the table makes gets its security profile from its
	// class's template (devprofile.go).
	sys.watchDevices()

	// A volume marked for dismount stays mounted while an image installed
	// from it is known (knownfiles.go; internal/rms's marked.go).
	if mounts != nil {
		mounts.SetDismountHold(sys.imagesInstalledOn)
	}

	// Deadlock detection (internal/lck's deadlock.go) measures its waits
	// by the system clock, which tests may replace.
	sys.Locks.Now = func() uint64 { return sys.Clock() }
	sys.Locks.DeadlockWait = lck.DefaultDeadlockWait

	// The pager (filesec.go) brings in the pages of file sections, and
	// every demand-zero page. With paging on, the System also breaks a
	// reused frame's tie to the page it held (workingset.go's BreakTie).
	mem.SetPager(sys)

	// In created space, a user-mode access below P1's low end expands the
	// user stack (userstack.go).
	mem.SetStackExpander(sys.expandUserStack)

	if db := mem.Paging(); db != nil {
		db.SetTieBreaker(sys)
	}

	sys.installReclaimer()

	sys.BootTime = sys.Clock()
	sys.lastCharge = sys.busyNow()
	sys.removeStaleMailboxes()

	registerShims(sys.shims)
	registerServices(sys.services)

	return sys
}
