package corevms

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/message/section"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/paging"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmheap"
	"github.com/tucats/govax/internal/vmserrors"
)

// Environment is one VAX process's view of the system: the state VMS
// keeps per process — its Process record (identity, quotas, privileges,
// event flags, ASTs; process.go), channels, RMS file table, default
// directory, heap, timers, and queued I/O — plus a pointer to the System
// it runs on, which holds what every process shares (system.go:
// the machine, the service and shim registries, devices, mounts,
// mailboxes, common event flag clusters, OPCOM, the clock). See
// docs/planning/PHASE-43 - processes.md. It is created by the console
// (internal/console), not a package-level singleton, matching this project's
// state model (docs/planning/PLAN.md).
type Environment struct {
	// *System is embedded: Go "promotes" an embedded struct's fields and
	// methods, so env.Mailboxes, env.Devices, env.Clock, env.mem, and
	// the rest read and write the System's own fields, exactly as they
	// did when they were the Environment's. Every Environment of one
	// System shares them; env.System names the System itself.
	*System

	// tapeWaits are the process's waits for volumes of tape sets, by
	// drive (tapevolume.go).
	tapeWaits map[string]*TapeVolumeWait

	// openJob is the job $SNDJBC's CREATE_JOB opened, which ADD_FILE adds
	// to and CLOSE_JOB enters (sndjbc.go); nil when none is open.
	openJob *JobRequest

	// openJobPrint says the open job's queue prints (a printer or generic
	// queue), and openJobFiles is CREATE_JOB's file options, made to each
	// file ADD_FILE adds before its own (sndjbcprintjob.go).
	openJobPrint bool
	openJobFiles func(*jobqueue.File)

	// pendingSync is the SYNCHRONIZE_JOB a $SNDJBCW waits for (sndjbc.go).
	pendingSync *syncWait

	// quiContexts are $GETQUI's contexts, one per access mode (getqui.go):
	// an image's, user mode's, and DCL's F$GETQUI, supervisor mode's.
	quiContexts [4]*quiContext

	// KeepP0 makes image rundown leave P0's pages, and the sections
	// mapped there, where they are (DeleteP0): the machine sets it while a debugger session holds the
	// image, whose memory VMS's debugger still shows after the image has
	// exited (testdata/dbgcmd's errors.dlg). The next image's activation
	// deletes them.
	KeepP0 bool

	// OnUnhandled, when set, is told of every condition no handler
	// continued, after the catch-all has shown its message and before it
	// acts (ends the image, or lets the program continue). If it returns
	// true the program is paused there, for a debugger to look at, and
	// carries on with the catch-all's action when it next runs. See
	// condition.go's catchAll.
	OnUnhandled func(UnhandledCondition) bool

	// OnSignal, when set, is told of every condition as its dispatch to
	// the program's handlers begins, whether or not a handler will go on
	// to handle it (the VMS debugger's SET BREAK/EXCEPTION). The dispatch
	// is already set up; the program is at SYS$SRCHANDLER's stub, and
	// carries on into the handler search whenever it next runs. See
	// condition.go's startDispatch.
	OnSignal func(UnhandledCondition)

	// Logicals is the process's view of the logical-name database
	// (internal/lnm, Phase 25): its own process directory and process
	// table, and the system directory's tables (system, group, and job
	// tables) every process shares. Process 1's is the console's, injected
	// so the console's DEFINE and SHOW LOGICAL work on it; a subprocess
	// gets a new view of its owner's (NewSubprocess,
	// docs/planning/PHASE-45 - create and delete process.md).
	Logicals *lnm.Database

	// loginUndone says the process's login was taken back (UndoLogin).
	loginUndone bool

	// Session is the console's rms.Session, whose default directory
	// SYS$CREATE/SYS$OPEN resolve a spec in (docs/planning/PHASE-25 - logical
	// names.md); nil means the master file directory.
	Session *rms.Session

	// securityContexts are the contexts $GET_SECURITY and $SET_SECURITY
	// have handed the process, by handle (getsecurity.go).
	securityContexts map[uint32]*securityContext

	// files is internal/rms's own "internal file index" table — unlike
	// Mounts, this really is one-per-process state (a
	// freshly opened file has no business surviving a VMInit/Zero that
	// wipes the address space the FAB/RAB describing it lived in), so
	// NewEnvironment builds a fresh one on every call rather than taking
	// it as a constructor parameter, the same way Phase 10's now-removed
	// ifiFiles/nextIFI fields used to be constructed fresh each time.
	files *rms.FileTable

	// RegionSize holds the P0/P1/S0 region high-water marks (index 0/1/2),
	// the Go-native replacement for get_region_size/set_region_size's
	// indirection through a VAX memory cell addressed by an EXE$P0_RGN-
	// style symbol (see docs/planning/PHASE-10 - RTL simulators.md's open
	// questions) — this phase's allocator (memory.go) and Phase 13's image
	// loader both read/write it directly.
	RegionSize [3]uint32

	// Space is the process's address space: its P0 and P1 page tables
	// (addrspace.go). Process 1's is VMINIT's tables (the console sets it
	// after VMINIT); a new process's is built by BuildAddressSpace. Nil
	// before VMINIT has run, when there are no page tables.
	Space *ProcessSpace

	// Stacks is the process's kernel, executive, supervisor, and user
	// stacks and its hardware PCB (stacks.go). Process 1's are VMINIT's;
	// a new process's are built by BuildStacks. Nil before VMINIT.
	Stacks *ProcessStacks

	channels    []*channel
	nextChannel uint32

	// output and errorOutput are where SYS$OUTPUT's and SYS$ERROR's
	// records go when they name a mailbox, NL:, or a file (outfile.go):
	// PutOutput writes SYS$OUTPUT's, and a condition's message both
	// (msgout.go).
	output, errorOutput processOutput

	// input is SYS$INPUT as the image's own file, while it has one (outfile.go).
	input *inputFile

	// sectionPages are the pages of the process's address space mapped
	// to global sections (gblsec.go), which image rundown unmaps.
	sectionPages map[uint32]bool

	// pageFileCharges are the pages of the process charged against its
	// job's PGFLQUOTA, by address, and chargeDB the PFN database the set
	// was made for (pgflquota.go).
	pageFileCharges map[uint32]bool
	chargeDB        *paging.Database

	// procSections is the process section table: the private file
	// sections the process has mapped (filesec.go), indexed by the
	// process section table index their pages' PTEs hold. A nil entry is
	// free.
	procSections []*processSection

	// ws is the process's working set list, with paging on (workingset.go;
	// made at its first use), and wsDB the PFN database it was made for:
	// a VMINIT that builds a new one starts the list afresh.
	ws   *paging.WorkingSet
	wsDB *paging.Database

	// Process is the emulated VMS process this Environment runs images in:
	// its PID, username, UIC and quota state (process.go,
	// docs/planning/PHASE-26 - more system services.md). Built fresh by
	// NewEnvironment.
	Process *Process

	// terminal is the process's terminal (termobj.go), or nil if it has
	// none: what DECC$GETS/EXE$INPUT/EXE$READ's console line reading
	// (input.go), a terminal $QIO, and RMS's terminal reads read, and
	// where non-RMS console writes go (print.go, file.go); RMS's open
	// files are files, an internal/rms FileTable. A subprocess shares its
	// owner's.
	terminal *Terminal

	// noTerminal says the process was made with no terminal at all
	// (CreateRequest's NoTerminal): no terminal device is its own, not
	// even the console's that a terminal in no table stands for.
	noTerminal bool

	// imageData is the data an RTL package keeps for the running image
	// (ImageData): what LIBRTL.EXE keeps in the image's own P0 space on
	// VMS, so ImageRundown forgets it.
	imageData map[any]any

	// imageMessages are the message sections of the process's activated
	// images, in the order that $GETMSG searches them
	// (imagemessages.go). The image activator sets them, and they go
	// when the image's rundown finishes.
	imageMessages []section.Entry

	// messagePointer reads the message file that a pointer among
	// imageMessages names, and pointerFiles are the files read so far,
	// by the pointer's file specification (imagemessages.go, "Message
	// pointers"). A file that could not be read is there too, with no
	// entries. pointerFiles go whenever imageMessages are replaced.
	messagePointer MessagePointerReader
	pointerFiles   map[string][]section.Entry

	// pointerBytes counts the bytes of the files in pointerFiles, which
	// MaxPointerFiles limits.
	pointerBytes int64

	// imageMessagesEnded says that imageMessages are an ended image's,
	// kept between EndImageRundown and FinishImageRundown for the
	// report of the image's final status.
	imageMessagesEnded bool

	// endedImageData is the ended image's imageData, between
	// EndImageRundown and FinishImageRundown: its RTL packages' own
	// rundown, which a CLI runs once it has shown the image's status.
	endedImageData map[any]any

	// heapPages is the image's page pool, which LIB$GET_VM_PAGE and
	// the zones take P0 pages from (memory.go), and defaultHeap and
	// stringHeap the zones the RTL makes for itself, the default zone
	// and the string zone (vmzone.go), each made at its first use.
	heapPages   *vmheap.PagePool
	defaultHeap *heapZone
	stringHeap  *heapZone

	// zones are the image's zones by zone ID (the two above and those
	// LIB$CREATE_VM_ZONE made), and zoneControl the private zone their
	// control blocks are in (vmzone.go).
	zones       map[uint32]*heapZone
	zoneControl *vmheap.Zone

	// vmCounts is the image's heap statistics (VMStatistics), and cHeaps
	// the C library's heaps (memory.go's CAllocate), by CHeap.
	vmCounts VMCounts
	cHeaps   [cHeapCount]*vmheap.Zone

	// jsbCall is set while a JSB routine's shim runs (JSBShim), and
	// jsbSP is SP as the JSB left it, the return address on top: a
	// routine reached by JSB has no frame, so a condition it signals is
	// raised in its caller's (signal).
	jsbCall bool
	jsbSP   uint32

	// inLibrary is set while a routine runs that its library's image
	// reached, through the image's stub and XFC$RTLSHIM or XFC$RTLJSB
	// (RTLShim, RTLJSBShim), rather than through govax's own stubs in
	// system space: a condition the routine raises as its own failure is
	// then raised in the library (signal; docs/planning/PHASE-175 - RTL
	// images.md, B.12).
	inLibrary bool

	// stubCondition is a condition the running routine left for its
	// stub to raise (SignalFromStub), set until RTLShim or RTLJSBShim
	// hands it to the stub.
	stubCondition *stubCondition

	// openFiles/nextFID back exe_open/close/read/write's raw file-descriptor
	// shims (file.go) — a synthetic descriptor space (starting past the
	// conventional 0/1/2 stdin/stdout/stderr numbers, matching a real
	// process's own next-available-fd convention) rather than real host
	// file descriptors, since Go doesn't expose files as bare ints.
	openFiles map[uint32]*hfs.File
	nextFID   uint32

	// CommandLine is the text of the command that ran the current image,
	// after its verb: what LIB$GET_FOREIGN returns. A foreign command
	// sets it (internal/console's RunOptions.CommandLine); RUN leaves it
	// empty, as RUN takes no parameters.
	CommandLine string

	// Common is the text of the process's common area, which
	// LIB$PUT_COMMON writes and LIB$GET_COMMON reads (internal/librtl's
	// common.go): storage that "remains defined across multiple image
	// activations in a process", so ImageRundown leaves it. A process
	// starts with it empty, a subprocess too (unconfirmed: docs/planning/PHASE-57,
	// "The common area"). VMS keeps the area in the process's P1 space;
	// govax keeps it here, since programs reach it only through the two
	// routines.
	Common string

	// timers is the process's $SETIMR timer queue (timers.go).
	timers []*timerRequest

	// waitDeadline is when the process's current wait runs out, in
	// system time (an RMS record lock wait with RAB$V_TMO); 0 for none.
	// It isn't a timer request (no $CANTIM, no JPI$_TQCNT), but idling
	// moves time to it as to one, and it ends the wait (timers.go).
	waitDeadline uint64

	// attentionASTs are the CTRL/C and CTRL/Y AST requests enabled on
	// the process's terminal channels (ctrlast.go).
	attentionASTs []attentionAST

	// pendingIO are the $QIO requests a driver has kept to complete
	// later, and qiowWaits the $QIOWs waiting for theirs (qio.go).
	pendingIO []*ioRequest
	qiowWaits []qiowWait

	// enqWaits are the $ENQWs waiting for their requests (enq.go).
	enqWaits []enqWait

	// waitingPC is the P1-vector address of a service currently waiting
	// (ErrWait), so SystemService traces only its first attempt; 0 when
	// no service is waiting.
	waitingPC uint32

	// pendingWait is what the service now running said it waits for,
	// before returning ErrWait (waitOn), and waiting the wait the
	// process is in, in the scheduler (waits.go); nil when it isn't.
	pendingWait *waitCondition
	waiting     *waitCondition

	// retried is the wait the process was in when the idle loop made it
	// computable only to try the wait again (retryWaiters), until the
	// process next has the CPU; nil otherwise. The process is shown in
	// that wait meanwhile, not as computable (shownState).
	retried *waitCondition

	// Deleted is set when the process has been deleted (DeleteProcess,
	// delete.go): its image ended, or it couldn't start. It's out of the
	// process table and the scheduler; the Environment is left for its
	// creator's Go code (and tests) to look at, its ExitStatus among
	// the rest.
	Deleted bool

	// deletePending is set when the process has been marked for deletion
	// but not yet deleted: by another process's $DELPRC, or because it
	// waits for its subprocesses to be deleted first (delete.go). The
	// scheduler deletes it the next time it gives it the CPU (switchTo).
	deletePending bool

	// suspended is set while $SUSPND has the process suspended
	// (suspend.go).
	suspended bool

	// Startup is what a process $CREPRC created still has to do before
	// it runs its image: define its SYS$ names and activate the image
	// (creprc.go). It's nil for process 1 and once the process has
	// started.
	Startup *ProcessStartup

	// startupInput is the input's name Startup gave the process, kept
	// once it has started (LoginCommandFile).
	startupInput string

	// spawn is set for a subprocess LIB$SPAWN created: what it tells its
	// parent when it ends; spawnWait is the subprocess a LIB$SPAWN of
	// this process waits for (spawn.go).
	spawn     *spawnCompletion
	spawnWait *Environment

	// sharedInput is set for a subprocess LIB$SPAWN created with
	// CLI$M_NOWAIT and no input-file, whose SYS$INPUT is its creator's
	// terminal: an interrupt key typed there aborts it
	// (AbortSharedInput).
	sharedInput bool

	// batch is set for a batch job's process: its job (batch.go); and
	// batchLog is the log file's name its SYS$OUTPUT was opened by.
	batch    *batchRun
	batchLog string

	// session is the terminal an interactive login's master logged in
	// on (interactive.go), nil for any other process: when the process is
	// deleted, the job controller frees the unit and hangs up the line
	// (completeInteractive).
	session *Terminal

	// awaitingTerminal is set while the process has given its job's
	// terminal away (a waiting SPAWN, or ATTACH) and waits for it to come
	// back; attachWait while that wait is an ATTACH's (attach.go).
	awaitingTerminal, attachWait bool

	// SpawnNotice, if set, is called when this process's LIB$SPAWN has
	// made a subprocess, before it runs: the console's SPAWN says so
	// then, as DCL's does.
	SpawnNotice func(child *Environment, wait bool)

	// CLI is the process's command interpreter, nil if it has none:
	// process 1's is the console's DCL, and a process LIB$SPAWN or
	// $CREPRC of LOGINOUT created gets one when its CLI starts
	// (cliprocess.go). LIB$SPAWN and the LIB$ CLI routines need one, as
	// VMS's do (LIB$_NOCLI).
	CLI CLI

	// cpuTime is the CPU time the process has used, in VMS time units
	// (showsys.go's accountTime).
	cpuTime uint64
}

// NewEnvironment returns an Environment for a new VAX process running on
// sys, with the logical-name database logicals (shared with the console),
// and adds it to sys's process table, which gives it its PID: the first
// process on a System is process 1, PID 00000301 (proctable.go). The
// first process is also the current one. The process is a detached one,
// the master process of a job of its own (job.go); NewSubprocess makes a
// process in another's job. The process gets a terminal of its own
// (termobj.go), in no System's table, made of consoleIn and consoleOut,
// or none if both are nil: consoleOut is where non-RMS console writes
// (print.go, file.go) and the internal/rms package's own TTA0: special
// case go, and consoleIn is where DECC$GETS/EXE$INPUT read from. Process 1
// is made on the console's Terminal instead (NewEnvironmentOn). It fails
// with SS$_NOSLOT when the process table is full.
func NewEnvironment(sys *System, logicals *lnm.Database, consoleIn io.Reader, consoleOut io.Writer) (*Environment, error) {
	return NewEnvironmentOn(sys, logicals, streamTerminal(consoleIn, consoleOut))
}

// NewEnvironmentOn is NewEnvironment for a process on terminal, a
// Terminal the caller made (System.NewConsoleTerminal), or none (nil).
func NewEnvironmentOn(sys *System, logicals *lnm.Database, terminal *Terminal) (*Environment, error) {
	env := newEnvironment(sys, logicals, terminal)

	if err := sys.addProcess(env); err != nil {
		return nil, err
	}

	env.Process.Job = newJob(env.Process.PID)

	if terminal != nil && terminal.owner == nil {
		terminal.owner = env.Process.Job
	}

	// The process logs in as SYSTEM, the one account govax has
	// (sysgen.go): its quotas, with the configuration's PQL parameters
	// laid over them.
	sys.Sysgen.LoginQuotas(env.Process, SystemAccount())
	env.setJobTableQuota()

	return env, nil
}

// newEnvironment builds a process's Environment, on terminal (nil for
// none), not yet in the process table and in no job.
func newEnvironment(sys *System, logicals *lnm.Database, terminal *Terminal) *Environment {
	var out io.Writer
	if terminal != nil {
		out = terminal.out
	}

	env := &Environment{
		System:      sys,
		Logicals:    logicals,
		files:       rms.NewFileTable(out),
		Process:     NewProcess(),
		terminal:    terminal,
		output:      processOutput{name: "SYS$OUTPUT"},
		errorOutput: processOutput{name: "SYS$ERROR"},
		openFiles:   map[uint32]*hfs.File{},
		nextFID:     3,
	}

	// The process is on its terminal's device: its JPI$_TERMINAL, SHOW
	// PROCESS's Terminal:, and the process-permanent files it opens
	// (OpenTerminalFiles). A terminal in no table stands for the
	// console's (ownTerminalDevice).
	if sys != nil {
		env.Process.Terminal = env.ownTerminalDevice() + ":"
	}

	return env
}

// rmsContext bundles this Environment's memory/CPU/mount-table/file-table/
// logical-name-table/console-output into the self-contained *rms.Context
// every internal/rms handler function expects (see internal/rms/context.go's
// own doc comment on why that package can't just take *Environment
// directly: this package imports internal/rms, so the reverse import would
// make the two packages depend on each other, which Go refuses to build).
// Called fresh by each rms.go wrapper closure rather than cached in the
// struct, since it's cheap to build and this keeps Environment itself free
// of a field whose only reader is this one method.
func (env *Environment) rmsContext() *rms.Context {
	return &rms.Context{
		Mem:       env.mem,
		CPU:       env.cpu,
		Mounts:    env.Mounts,
		Files:     env.files,
		Logicals:  env.Logicals,
		Session:   env.Session,
		Console:   env.consoleOut(),
		ConsoleIn: env.consoleReader(),
		NodeName:  env.NodeName,
		Devices:   env,

		AwaitTerminal:       env.AwaitTerminal,
		TerminalDone:        env.TerminalDone,
		ExpireTerminal:      env.ExpireTerminal,
		ReadTerminal:        env.ReadTerminalRecord,
		TerminalWidth:       env.TerminalWidth,
		TerminalItems:       env.TerminalItems,
		AwaitTerminalOutput: env.awaitTerminalOutput,

		CountIO: func(buffered, direct uint32) {
			env.Process.BufferedIO += buffered
			env.Process.DirectIO += direct
		},

		Locks:     env.Locks,
		PID:       env.Process.PID,
		AwaitLock: env.awaitLock,

		AwaitTapeVolume: env.awaitTapeVolume,
		Waker:           lockWaker{env},
		Clock:           env.Clock,
		CanLock:         func() bool { return env.remainingLocks() > 0 },
		FileQuota:       env.openFileQuota,

		AssignFileChannel: env.assignFileChannel,
		Credentials:       env.Credentials,

		SubmitBatch: env.submitClosed,
		PrintFile:   env.printClosed,
	}
}

// submitClosed enters a file a $CLOSE with FAB$V_SCF closed as a batch job
// in SYS$BATCH, as the process's own, deleted after the job if delete is
// set (rms's fop.go).
func (env *Environment) submitClosed(spec string, delete bool) error {
	_, err := env.SubmitJob(JobRequest{Queue: "SYS$BATCH", Files: []string{spec}, Priority: -1, Delete: delete})

	return err
}

// printClosed enters a file a $CLOSE with FAB$V_SPL closed as a print
// job in SYS$PRINT, as the process's own, deleted once printed if delete
// is set (rms's fop.go).
func (env *Environment) printClosed(spec string, delete bool) error {
	_, err := env.SubmitJob(JobRequest{
		Queue: "SYS$PRINT", Files: []string{spec}, Priority: -1, Print: true, Restart: true,
		FileSets: []func(*jobqueue.File){func(f *jobqueue.File) { f.Delete = delete }},
	})

	return err
}

// UseSession gives env's process s as its RMS session, the one its DCL
// utilities work through, with the process's credentials for their
// accesses (docs/planning/PHASE-93 - file protection.md, Decision 2).
func (env *Environment) UseSession(s *rms.Session) {
	env.Session = s

	if s != nil {
		s.Credentials = env.Credentials
		s.PID = env.Process.PID
		s.HostAccess = func() bool { return env.HostAllowed() == 0 }
		s.VolumeReach = env.VolumeReach
		s.Terminals = env
		s.Printers = env
	}
}

// readArgs reads a VAX argument list off ap: an argument count, then that
// many longword arguments, as CALLS and CALLG leave them. The count is the
// first longword's low byte: the procedure calling standard reserves the
// other three bytes, and RET and VMS's change mode dispatcher look only at
// the byte.
func readArgs(cpu *registers.CPU, mem *vm.Memory, ap uint32) ([]uint32, error) {
	first, err := mem.LoadLongword(cpu, ap)
	if err != nil {
		return nil, err
	}

	argc := first & 0xFF
	argv := make([]uint32, argc)

	for n := uint32(0); n < argc; n++ {
		v, err := mem.LoadLongword(cpu, ap+(n+1)*4)
		if err != nil {
			return nil, err
		}

		argv[n] = v
	}

	return argv, nil
}

// argListReadable reports whether the current mode may read the whole
// argument list at ap: its count longword, then the longwords the count's
// low byte says follow. It is the check VMS's change mode dispatcher makes
// with PROBER before it calls a service (*VAX/VMS Internals and Data
// Structures*, 9.3.1), and like PROBER it reads only the pages'
// protection, bringing none of them in. govax's services run in the
// caller's mode, so the current mode is the caller's.
func argListReadable(cpu *registers.CPU, mem *vm.Memory, ap uint32) bool {
	if !mem.ProbeAccess(cpu, ap, vm.AccessRead) || !mem.ProbeAccess(cpu, ap+3, vm.AccessRead) {
		return false
	}

	count, err := mem.LoadByte(cpu, ap)
	if err != nil {
		return false
	}

	last := ap + 4*uint32(count) + 3
	if last < ap { // the list would run past the top of the address space
		return false
	}

	// The list's other pages, after the count's (at most two more: 255
	// longwords are 1,020 bytes).
	for page := ap&^(pageSize-1) + pageSize; page != 0 && page <= last; page += pageSize {
		if !mem.ProbeAccess(cpu, page, vm.AccessRead) {
			return false
		}
	}

	return true
}

// callHandler invokes fn(env, argv), recovering a panic into an error.
// Real VAX system services/shims never bounds-check argc against what a
// handler expects to index (the C source has no equivalent concept — an
// under-supplied argument list just reads whatever garbage was on the
// native argv array), so every handler here indexes argv directly the same
// way. In Go that turns "garbage in" into a slice-bounds panic instead, and
// a bug in one handler (or a genuinely malformed calling program supplying
// too few arguments) shouldn't be able to crash the whole process — this is
// the one safety net at the dispatch boundary that keeps every handler free
// to index its own expected arguments without its own recover().
func callHandler(fn func(*Environment, []uint32) (uint32, error), env *Environment, argv []uint32) (r0 uint32, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = vmserrors.New(vmserrors.LIB_PANIC, fmt.Sprintf("%v", p))
		}
	}()

	return fn(env, argv)
}

// Shim implements cpu.SystemServices' RTL half (XFC$SHIM): dispatch a LIB$/
// CRTL shim call by numeric code, with its argument list read from AP —
// matching shim()'s own argc/argv-from-registers.AP marshaling.
//
// A routine that calls back into the program (ShimTable.RegisterCallback)
// runs on a goroutine of its own, and the XFC its callback returns to
// continues it, whatever R0 holds then: R0 is the callback's result
// (callback.go).
func (env *Environment) Shim(code uint32) (uint32, bool, error) {
	if call := env.returningShimCall(); call != nil {
		r0, err := env.resumeShimCall(call, env.cpu.GPR(registers.R0))

		return r0, true, err
	}

	fn, ok := env.shims.Lookup(code)
	if !ok {
		return 0, false, nil
	}

	argv, err := readArgs(env.cpu, env.mem, env.cpu.GPR(registers.AP))
	if err != nil {
		return 0, true, err
	}

	if env.shims.CallsBack(code) {
		r0, err := env.startShimCall(env.shims.entries[code].name, fn, argv)
		env.enterWait(errors.Is(err, ErrWait))

		return r0, true, err
	}

	r0, err := callHandler(fn, env, argv)
	env.enterWait(errors.Is(err, ErrWait))

	return r0, true, err
}

// JSBShim implements cpu.SystemServices' XFC$JSBSHIM: run the JSB
// routine registered under code on the registers R0 to R7, which it
// changes in place. The XFC has popped the code, so SP is as the JSB left
// it: the return address on top. While it runs, a signal it raises is
// dispatched as its caller's (jsbCall). If it started a condition
// dispatch, the registers are the dispatch's and aren't put back.
func (env *Environment) JSBShim(code uint32) (bool, error) {
	fn, ok := env.shims.LookupJSB(code)
	if !ok {
		return false, nil
	}

	return env.runJSB(fn)
}

// runJSB runs the JSB routine fn on the registers R0 to R7, as JSBShim
// describes.
func (env *Environment) runJSB(fn JSBShimFunc) (bool, error) {
	var regs JSBRegisters

	for i := range regs {
		regs[i] = env.cpu.GPR(registers.Reg(i))
	}

	conditions := len(env.Process.conditions)
	env.jsbCall, env.jsbSP = true, env.cpu.GPR(registers.SP)

	err := callJSB(fn, env, &regs)

	env.jsbCall = false

	// A routine that raised a condition, or left one for its stub
	// (SignalFromStub), set the registers it means the handlers to see
	// in the CPU itself.
	if len(env.Process.conditions) == conditions && env.stubCondition == nil {
		for i, r := range regs {
			env.cpu.SetGPR(registers.Reg(i), r)
		}
	}

	env.enterWait(errors.Is(err, ErrWait))

	return true, err
}

// callJSB is callHandler for a JSB routine: a panic becomes an error.
func callJSB(fn JSBShimFunc, env *Environment, regs *JSBRegisters) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = vmserrors.New(vmserrors.LIB_PANIC, fmt.Sprintf("%v", p))
		}
	}()

	return fn(env, regs)
}

// HasShim reports whether code has a registered ShimFunc, without
// invoking it — for a diagnostic caller (SHOW SHIM, internal/console) that
// wants to know whether a numeric dispatch code is live, not run it.
func (env *Environment) HasShim(code uint32) bool {
	return env.shims.Has(code)
}

// SystemService implements cpu.SystemServices' RTL half (XFC$P1VECTOR):
// dispatch a SYS$ system-service call whose calling instruction is at pc,
// with its argument list read from AP — matching call_service's own
// pc-to-name lookup (p1vector.go) and argc/argv-from-registers.AP marshaling.
func (env *Environment) SystemService(pc uint32) (uint32, bool, error) {
	entry, ok := lookupP1Vector(pc)
	if !ok {
		return 0, false, nil
	}

	fn, ok := env.services.Lookup(entry.Name)
	if !ok {
		// A real entry of the vector with no routine behind it
		// (missingservice.go).
		r0, err := env.missingService(entry.Name)

		return r0, true, err
	}

	// A service reached by something other than CALLS/CALLG (the AST exit,
	// SYS$CLRAST) has no argument list: AP is whatever the interrupted
	// code had.
	var (
		argv []uint32
		err  error
	)

	if env.services.ReadsArgs(entry.Name) {
		ap := env.cpu.GPR(registers.AP)

		// An argument list the caller's mode can't read is SS$_ACCVIO,
		// returned before the service runs, as VMS's change mode
		// dispatcher returns it.
		if !argListReadable(env.cpu, env.mem, ap) {
			if env.cpu.DebugEnabled(registers.DebugServices) {
				fmt.Fprintf(env.cpu.DebugWriter(), "DEBUG(SERVICES): %s, argument list at %08X can't be read, returns %08X\n",
					entry.Name, ap, uint32(ssAccVio))
			}

			return ssAccVio, true, nil
		}

		if argv, err = readArgs(env.cpu, env.mem, ap); err != nil {
			return 0, true, err
		}
	}

	// Too few arguments are refused before the service runs (argcount.go).
	if min, ok := serviceMinArgs[entry.Name]; ok && env.services.ReadsArgs(entry.Name) && len(argv) < min {
		return ssInsfArg, true, nil
	}

	r0, err := callHandler(fn, env, argv)

	// A service that fails in a mode with system service failure
	// exceptions enabled signals SS$_SSFAIL (changemode.go).
	signaled := err == nil && env.failureException(entry.Name, entry.Addr, r0)

	// A waiting service is called again until its wait is satisfied
	// (ErrWait); only its first attempt is traced. With the scheduler,
	// the process waits in it meanwhile (waits.go).
	waiting := errors.Is(err, ErrWait)
	env.enterWait(waiting)

	var call *CallRequest

	retry := waiting && env.waitingPC == pc

	if waiting {
		env.waitingPC = pc
	} else {
		env.waitingPC = 0
	}

	// DBG_SERVICES: this port's table-driven service dispatch (see
	// docs/planning/PHASE-17 - SET and SHOW.md sub-phase 4) gives every SYS$ call
	// a single choke point, unlike the C source's switch-based call_service.
	if env.cpu.DebugEnabled(registers.DebugServices) && !retry {
		args := make([]string, len(argv))
		for i, a := range argv {
			args[i] = fmt.Sprintf("%08X", a)
		}

		result := fmt.Sprintf("returns %08X", r0)

		switch {
		case waiting:
			result = "waits"
		case errors.As(err, &call):
			result = fmt.Sprintf("calls %08X", call.Routine)
		case errors.Is(err, ErrExit):
			result = fmt.Sprintf("exits with status %08X", r0)
		case signaled:
			result += ", signals SS$_SSFAIL"
		}

		fmt.Fprintf(env.cpu.DebugWriter(), "DEBUG(SERVICES): %s( %s ), %s\n",
			entry.Name, strings.Join(args, ", "), result)
	}

	return r0, true, err
}
