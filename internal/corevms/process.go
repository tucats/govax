package corevms

import (
	"slices"

	"github.com/tucats/govax/internal/message/section"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
)

// Process is the emulated VMS process an Environment runs images in: the
// identity and quota state system services read and update on behalf of
// "the calling process" (docs/planning/PHASE-26 - more system services.md).
// There is one Process per Environment; what every process shares is in the
// System (system.go). It holds what VMS keeps in a process's PCB and process
// header; what a job's processes share (VMS's JIB) is the Job it points to
// (job.go), and its scheduling state is the scheduler's (schedule.go). It has
// just the fields some implemented service needs, with a comment naming the VMS
// field each one stands in for. Later services that need more process state (quotas,
// privileges, a process name, ...) add it here rather than as loose
// Environment fields.
//
// A Process is rebuilt along with its Environment on INIT/VMINIT/ZERO,
// the emulated equivalent of logging in again.
type Process struct {
	// PID is the process ID (PCB$L_EPID). Stamped into a device's owner
	// by $ASSIGN and $ALLOC.
	PID uint32

	// Username is the account name (JIB$T_USERNAME), SYSTEM by default.
	Username string

	// Name is the process name (PCB$T_LNAME), what $GETJPI's prcnam
	// matches. Account is the UAF account field (JIB$T_ACCOUNT), and
	// Terminal the login terminal (PCB$T_TERMINAL). CLIName is the
	// command language interpreter's name. All describe a SYSTEM login on
	// the console terminal.
	Name     string
	Account  string
	Terminal string
	CLIName  string

	// ImageName is the file specification of the image the process is
	// running (JPI$_IMAGNAME): the full name the image activator found the
	// main image's file under, device, directory, name, type, and version
	// for a volume file, or the host path for a host file. Empty while no
	// image runs (DCL at its prompt, or a process between images): the
	// image activator sets it and ImageRundown clears it.
	ImageName string

	// imageFile says the running image's file is one of the job's open
	// files (quotause.go's outstandingFiles): VMS's image activator
	// opens the file and keeps it open while the image runs. An image on
	// the known file list isn't opened by the process (StartImage).
	imageFile bool

	// Owner is the PID of the process that created this one, if it's a
	// subprocess, or 0 for a detached process (PCB$L_OWNER).
	// SubprocessCount is how many subprocesses this process has created
	// that still exist (PCB$W_PRCCNT). Job is the job the process belongs
	// to (PCB$L_JIB): its own, for a detached process, or its owner's
	// (job.go).
	Owner           uint32
	SubprocessCount uint32
	Job             *Job

	// UIC is the process's user identification code (PCB$L_UIC), group
	// in the high word and member in the low word — [1,4] (SYSTEM) by
	// default. Its group names the logical-name group table and scopes
	// common event flag cluster names.
	UIC uint32

	// Working-set state (kept in the process header on VMS). WSLimit is
	// the current limit $ADJWSL adjusts, starting at WSDefault and reset
	// to it at image exit; $ADJWSL keeps it within [MinWSCount,
	// WSExtent]. With paging on, it's the size of the process's working
	// set list (workingset.go), which a page fault beyond it makes room
	// in; with paging off, it's kept only so the services that report or
	// adjust it behave as documented. WSAuth and WSAuthExt are the
	// values WSQuota and WSExtent were given when the process was
	// created: the most SET WORKING_SET may raise them to (PHD$W_WSAUTH,
	// WSAUTHEXT; never changed). All counts are in pages.
	WSLimit    uint32
	WSDefault  uint32 // UAF WSDEFAULT: the initial WSLimit
	WSQuota    uint32 // UAF WSQUOTA
	WSExtent   uint32 // UAF WSEXTENT: the most $ADJWSL can grow WSLimit to
	MinWSCount uint32 // SYSGEN MINWSCNT: the least $ADJWSL can shrink it to
	WSAuth     uint32 // the authorized WSQuota
	WSAuthExt  uint32 // the authorized WSExtent

	// WSAdjustOff is SET WORKING_SET/NOADJUST's (PCB$V_DISAWS): automatic
	// working set adjustment is off for the process. govax has no
	// automatic adjustment, so it's only kept and shown.
	WSAdjustOff bool

	// ASTLimit is the AST quota (UAF ASTLM, PCB$W_ASTCNT's starting
	// value): how many ASTs may be outstanding at once. A service that
	// requests one past the limit is refused (quotacharge.go), and
	// $GETJPI reports the limit and what is left of it (JPI$_ASTLM,
	// JPI$_ASTCNT).
	ASTLimit uint32

	// BufferedIOLimit and DirectIOLimit are the BIOLM and DIOLM quotas:
	// how many buffered and direct I/O requests may be outstanding at
	// once. CPULimit is the CPULM quota, the CPU time the process may
	// use, in 10-millisecond units, 0 meaning no limit. $CREPRC sets a
	// new process's from its creator's (creprc.go), and a login from the
	// account's. A $QIO past an I/O limit waits or is refused
	// (quotacharge.go's chargeIO), and a process that has used its CPU
	// limit is ended (batch.go's checkCPULimit).
	BufferedIOLimit, DirectIOLimit, CPULimit uint32

	// cpuDeducted is how much of its creator's CPU time limit the
	// process took when it was created (quotas.go's cpuLimit), to be
	// given back when it's deleted; 0 when the creator had no limit.
	cpuDeducted uint32

	// CreateFlags are the status flags ($CREPRC's stsflg, the PRC$M_
	// bits) the process was created with: $GETJPI's JPI$_CREPRC_FLAGS.
	// TerminationMailbox is the unit number of the mailbox that gets
	// the accounting message when the process is deleted (PCB$W_TMBU,
	// $CREPRC's mbxunt), 0 for none. Both are 0 for process 1.
	CreateFlags        uint32
	TerminationMailbox uint32

	// LoginTime is when the process was created, in VMS system time
	// (CTL$GQ_LOGIN): $GETJPI's JPI$_LOGINTIM, and the termination
	// message's ACC$Q_LOGIN. The process table sets it (addProcess), and
	// a login (LogIn) sets it again.
	LoginTime uint64

	// LastLogin is what $GETJPI reports of the account the process logged
	// in as (login.go): zero until LogIn.
	LastLogin LastLogin

	// Priority and BasePriority are the process's current and base
	// scheduling priorities (PCB$B_PRI, PCB$B_PRIB, as the user sees
	// them: 0-31, higher runs first). govax has one process and no
	// scheduler, so they're only reported ($GETJPI's JPI$_PRI, PRIB).
	Priority     uint32
	BasePriority uint32

	// AuthorizedPriority is the highest base priority the process may
	// set without the ALTPRI privilege (UAF PRIORITY, PCB$B_AUTHPRI):
	// $SETPRI lowers a higher request to it, and $GETJPI reports it
	// (JPI$_AUTHPRI).
	AuthorizedPriority uint32

	// The process's privilege masks (privilege.go), one bit per $PRVDEF
	// privilege: AuthorizedPrivileges, what it may enable (the UAF's,
	// PCB's AUTHPRIV); ProcessPrivileges, its permanent ones (PROCPRIV,
	// in the process header); CurrentPrivileges, the ones enabled now,
	// which services check (PCB$Q_PRIV); ImagePrivileges, the running
	// image's installed ones (always empty: govax installs nothing).
	AuthorizedPrivileges, ProcessPrivileges, CurrentPrivileges, ImagePrivileges uint64

	// Rights are the general identifiers the process holds besides its
	// UIC (the process rights list, PCB$L_ARB's): the environmental ones
	// its login gave it (INTERACTIVE and LOCAL for process 1) and any
	// granted to it. An access control list's identifier ACEs match
	// against them (Credentials; docs/planning/PHASE-93 - file
	// protection.md).
	Rights []security.Identifier

	// DefaultProtection is the protection a new file gets when nothing
	// else gives it one (PCB$L_DEFPROT on VMS, a protection mask whose set
	// bits deny): set at login from RMS_FILEPROT, copied to each process
	// the process creates, changed by $SETDFPROT and SET
	// PROTECTION/DEFAULT.
	DefaultProtection uint16

	// MaxSysGroup is the SYSGEN parameter MAXSYSGROUP as the process
	// sees it, copied in at login and creation as MinWSCount is: a UIC
	// group up to it is a system group, for every protection check.
	MaxSysGroup uint32

	// LocalEventFlags are event flag clusters 0 and 1 (flags 0-63), local
	// to the process. CommonClusters are the common event flag clusters
	// $ASCEFC associated with cluster numbers 2 and 3 (flags 64-127), nil
	// when not associated (eventflags.go).
	LocalEventFlags [2]uint32
	CommonClusters  [2]*EventFlagCluster

	// ResourceWaitDisabled is set when the process has turned resource
	// wait mode off with $SETRWM (PCB$V_SSRWAIT): a service that runs out
	// of a resource, such as a write to a full mailbox, then fails at
	// once instead of waiting for it. VMS starts every process with
	// resource wait mode enabled.
	ResourceWaitDisabled bool

	// SwappingDisabled is set while the process has turned its swap mode
	// off, with $SETSWM or $CREPRC's PRC$M_PSWAPM (PCB$V_PSWAPM): it may
	// not be swapped out of the balance set. govax never swaps a process,
	// so it's only recorded.
	SwappingDisabled bool

	// WakePending is the process's wakeup request flag (PCB$V_WAKEPEN):
	// set by $WAKE or an expiring $SCHDWK, consumed by the next $HIBER
	// (hibernate.go). It's a flag, not a count: several wakeups before a
	// $HIBER end just that one.
	WakePending bool

	// ast is the process's AST queue and per-mode AST state (the PCB's
	// AST fields; ast.go).
	ast astState

	// exitSP is SP at the image's first $EXIT, while it is exiting, and
	// exitMode the access mode whose exit handlers $EXIT is calling: the
	// caller's, then each more privileged mode's that has one, where
	// exitSP is that mode's stack pointer as $EXIT entered it (exit.go).
	exitSP   uint32
	exitMode registers.AccessMode

	// exitPending are the exit control blocks $EXIT has taken from
	// exitMode's list and not yet called, oldest first.
	exitPending []uint32

	// exitHandlers holds each access mode's declared exit control blocks
	// ($DCLEXH), by address, oldest first — the lists VMS heads at
	// CTL$GL_THEXIT and friends (exit.go). Kernel mode's is always empty.
	exitHandlers [4][]uint32

	// exiting is true from the image's first $EXIT to its rundown, while
	// its exit handlers run: the image startup's frame is VMS's no longer
	// then, so its traceback handler passes conditions by (traceback.go).
	exiting bool

	// exitDeletes is set when the exit that ends the image is the
	// process's end too (ExitDeletesProcess): $DELPRC of the process
	// itself, or $EXIT with nothing to call from executive or kernel
	// mode.
	exitDeletes bool

	// ExitStatus is the completion status of the last $EXIT, which VMS
	// saves in the process header.
	ExitStatus uint32

	// BufferedIO and DirectIO count the I/O operations completed for the
	// process (PHD$L_BIOCNT, PHD$L_DIOCNT; iocount.go).
	BufferedIO, DirectIO uint32

	// PageFaults counts the faults on the process's P0 and P1 pages the
	// pager resolved (PHD$L_PAGEFLTS; filesec.go's countFault), and
	// Faults the same faults by kind (accounting.go).
	PageFaults uint32
	Faults     FaultCounts

	// VolumesMounted counts the volumes the process has mounted, which
	// the accounting at its end shows as "Mounted volumes"
	// (testdata/mnt191's H03: a batch job that mounted one).
	VolumesMounted uint32

	// WSPeak is the most pages the process's working set has been seen
	// to hold (PHD$W_WSPEAK, JPI$_WSPEAK; accounting.go's
	// residentPages).
	WSPeak uint32

	// VirtualPeak is the most P0 and P1 pages the process has had at once
	// (JPI$_VIRTPEAK), noted as its regions change with VMS paging on
	// (regions.go).
	VirtualPeak uint32

	// PageFilePeak is the most pages the process has had charged against
	// its job's PGFLQUOTA at once (ACC$L_PGFLPEAK, LOGOUT's "Peak page
	// file size"; pgflquota.go).
	PageFilePeak uint32

	// putmsg holds the $PUTMSG calls whose action routine is running,
	// innermost last (an action routine may call $PUTMSG itself;
	// message.go).
	putmsg []*putmsgCall

	// messageOff holds the fields of a message that SET MESSAGE has
	// turned off for the process, as message flags (messagemask.go). It
	// is kept as what is off so that a new process, whose field is zero,
	// is shown all four.
	messageOff uint32

	// messageFile is the process message file, as the message vector
	// that SET MESSAGE read from it; nil when the process has none
	// (processmessages.go).
	messageFile []section.Entry

	// cmode holds the $CMKRNL/$CMEXEC calls whose routine is running,
	// innermost last (cmode.go).
	cmode []*cmodeCall

	// shimCalls holds the calls of routines that call back into the
	// program (ShimTable.RegisterCallback) whose callback is running,
	// innermost last, and runningShim the one whose Go code is running
	// now, if any (callback.go).
	shimCalls   []*shimCall
	runningShim *shimCall

	// conditions holds the conditions being dispatched to handlers,
	// innermost last: a handler may cause a condition of its own
	// (condition.go).
	conditions []*conditionDispatch

	// exceptionVectors are each access mode's primary, secondary, and
	// last-chance exception vectors (indexed by vectorPrimary, ...): the
	// condition handlers searched before and after the call frames, 0
	// when not set (CTL$AQ_EXCVEC on VMS; condition.go).
	exceptionVectors [4][3]uint32

	// changeModeHandlers are the CHMS and CHMU handlers $DCLCMH declared
	// (indexed by mode, supervisor and user; 0 none), and
	// compatibilityHandler the compatibility mode one, never called:
	// govax has no compatibility mode (CTL$GL_CMSUPR, CTL$GL_CMUSER, and
	// CTL$GL_CMHANDLR on VMS; changemode.go).
	changeModeHandlers   [4]uint32
	compatibilityHandler uint32

	// failureExceptions are each access mode's system service failure
	// exception mode, $SETSFM's (PCB$V_SSFEXC to PCB$V_SSFEXCU on VMS;
	// changemode.go).
	failureExceptions [4]bool

	// memoryLocks and workingSetLocks are the pages locked in memory
	// ($LCKPAG) and in the working set ($LKWSET), by address: what the
	// locking services report (pageprot.go). With paging on, the working
	// set list holds the locks too, and keeps the pages in.
	memoryLocks, workingSetLocks pageLocks
}

// The exception vectors of each access mode, as $SETEXV numbers them.
const (
	vectorPrimary    = 0
	vectorSecondary  = 1
	vectorLastChance = 2
)

// Default identity and quotas for the emulated process. The PID is the
// one the process table gives process 1 (proctable.go), which replaces it
// when the process is added to a System; it's nonzero, so "a process
// exists" can be told from a zero field. The username and UIC are the SYSTEM account's. The working-set
// numbers are nominal values in the range VMS 5 used for SYSTEM, not
// taken from any particular system's UAF or SYSGEN parameters.
const (
	nominalPID      = 0x00000301
	NominalUIC      = 0x00010004 // [1,4]
	nominalUsername = "SYSTEM"
	nominalName     = "SYSTEM"
	nominalAccount  = "SYSTEM"
	nominalTerminal = "TTA0:"
	nominalCLIName  = "DCL"

	// Working set values and the AST quota are the SYSTEM account's, as
	// $GETJPI reported them on a VMS 7.1 run (testdata/mp/probe1/vax).
	nominalWSDefault  = 512
	nominalWSQuota    = 1024
	nominalWSExtent   = 16400
	nominalMinWSCount = 20

	// The AST quota is the SYSTEM account's, ASTLM 50, as the VMS 7.1
	// and 7.3 runs reported it (testdata/mp/probe1/vax, probe5/vax);
	// the priority is VMS's default for an interactive user, base
	// priority 4 (SYSGEN DEFPRI). A $CREPRC child gets PQL_DASTLM, 24
	// (quotas.go).
	nominalASTLimit = 50
	nominalPriority = 4

	// The buffered and direct I/O quotas are nominal values in the range
	// VMS's SYSTEM account has. There is no CPU time limit.
	nominalBIOLM = 40
	nominalDIOLM = 40
)

// NewProcess returns the default emulated process: PID nominalPID, user
// SYSTEM (process name SYSTEM, account SYSTEM, terminal TTA0:, CLI DCL),
// UIC [1,4], with its working-set limit at its default, authorized for
// and holding every privilege, as the SYSTEM account is.
func NewProcess() *Process {
	return &Process{
		PID:        nominalPID,
		Username:   nominalUsername,
		Name:       nominalName,
		Account:    nominalAccount,
		Terminal:   nominalTerminal,
		CLIName:    nominalCLIName,
		UIC:        NominalUIC,
		WSLimit:    nominalWSDefault,
		WSDefault:  nominalWSDefault,
		WSQuota:    nominalWSQuota,
		WSExtent:   nominalWSExtent,
		MinWSCount: nominalMinWSCount,
		WSAuth:     nominalWSQuota,
		WSAuthExt:  nominalWSExtent,

		ASTLimit:        nominalASTLimit,
		BufferedIOLimit: nominalBIOLM,
		DirectIOLimit:   nominalDIOLM,
		Priority:        nominalPriority,
		BasePriority:    nominalPriority,

		AuthorizedPriority:   nominalPriority,
		AuthorizedPrivileges: allPrivileges,
		ProcessPrivileges:    allPrivileges,
		CurrentPrivileges:    allPrivileges,

		Rights:            slices.Clone(interactiveRights),
		DefaultProtection: DefaultFileProtection,
		MaxSysGroup:       security.DefaultMaxSysGroup,

		ast: newASTState(),
	}
}

// UICGroup returns the group half of the process's UIC.
func (p *Process) UICGroup() uint32 { return p.UIC >> 16 }

// UICMember returns the member half of the process's UIC.
func (p *Process) UICMember() uint32 { return p.UIC & 0xFFFF }

// optArg returns argv[i], or 0 when the argument list is too short to
// hold it — the VMS convention for an omitted trailing optional argument,
// which reads the same as one passed as 0.
func optArg(argv []uint32, i int) uint32 {
	if i < len(argv) {
		return argv[i]
	}

	return 0
}

// Status codes the process-control services return.
var ssNoPriv = vmsdef.Symbols["SS$_NOPRIV"]

// serviceSysAdjstk is SYS$ADJSTK: sets the saved stack pointer of an
// access mode less privileged than the caller's. The longword at newadr
// supplies the new value (or, when it is 0, the mode's current stack
// pointer does), the signed low word of adjust is added to it, and the
// result is both written back to newadr and loaded as that mode's stack
// pointer. acmode is maximized with the caller's mode, so asking for the
// caller's own mode or a more privileged one — including the default,
// kernel — is SS$_NOPRIV.
//
// The target mode is never the one executing, so its stack pointer is
// the saved copy in the KSP/ESP/SSP/USP privileged register, which is
// what gets loaded when the CPU next changes into that mode. The manual's
// SS$_ACCVIO for "a portion of the new stack segment cannot be written"
// isn't checked: govax doesn't probe the new stack, only newadr itself.
// In created space (VMS paging on), a new user stack pointer below P1's
// low end expands the user stack down to it first (expandStack, the
// book's 16.2.1.3), and a failure is the status of the page creation that
// failed ($CRETVA's: SS$_EXQUOTA, SS$_VASFULL), nothing changed.
func serviceSysAdjstk(env *Environment, argv []uint32) (uint32, error) {
	acmode, adjust, newadr := optArg(argv, 0), int16(optArg(argv, 1)), optArg(argv, 2)

	curMod := uint32(env.callerMode())
	mode := max(acmode&3, curMod)

	if mode == curMod {
		return ssNoPriv, nil
	}

	if newadr == 0 { // page 0 is never accessible on VMS
		return ssAccVio, nil
	}

	value, err := env.mem.LoadLongword(env.cpu, newadr)
	if err != nil {
		return ssAccVio, nil
	}

	if value == 0 {
		value = env.cpu.PR(registers.PrivReg(mode)) // KSP/ESP/SSP/USP == mode 0/1/2/3
	}

	value += uint32(int32(adjust))

	if mode == uint32(registers.User) {
		if st := env.expandStack(value); st != ssNormal {
			return st, nil
		}
	}

	if err := env.mem.StoreLongword(env.cpu, newadr, value); err != nil {
		return ssAccVio, nil
	}

	env.cpu.SetPR(registers.PrivReg(mode), value)

	return ssNormal, nil
}

// serviceSysAdjwsl is SYS$ADJWSL: adds the signed pagcnt to the process's
// working-set limit and returns the result through wsetlm. A limit pushed
// past WSEXTENT or below MINWSCNT is quietly clamped there, as the manual
// says ("no error condition is returned"). With pagcnt 0 (or omitted)
// nothing changes and the current limit is returned. wsetlm is optional;
// if it can't be written the status is SS$_ACCVIO, but the limit has
// changed all the same (VMS 7.1, testdata/pg63).
//
// With paging on, the working set list itself changes size
// (setWorkingSetLimit): a smaller limit takes the oldest pages over it
// out, and a limit can't go below MINWSCNT more than the pages locked in
// the working set.
func serviceSysAdjwsl(env *Environment, argv []uint32) (uint32, error) {
	pagcnt, wsetlm := int32(optArg(argv, 0)), optArg(argv, 1)
	p := env.Process

	limit := p.WSLimit

	// The limit changes before wsetlm is written: VMS 7.1 changed it, and
	// then returned SS$_ACCVIO, for a wsetlm it couldn't write
	// (testdata/pg63, round 2, B5).
	if pagcnt != 0 {
		limit = env.setWorkingSetLimit(int64(p.WSLimit) + int64(pagcnt))
	}

	if wsetlm != 0 {
		if err := env.mem.StoreLongword(env.cpu, wsetlm, limit); err != nil {
			return ssAccVio, nil
		}
	}

	return ssNormal, nil
}

// ImageRundown does the per-image cleanup VMS does when an image exits,
// for the state this package owns: it closes the files the image left
// open (CloseFiles), deassigns the channels the image
// assigned from user mode, then deallocates the devices it allocated in
// user mode, and disassociates its common event flag clusters (deleting
// temporary ones nobody else uses), cancels its outstanding $SETIMR
// timers and $SCHDWK wakeups, discards its queued user-mode ASTs, and
// forgets its user-mode exit handlers and change mode handler, the
// SYS$OUTPUT and SYS$ERROR files it made (closeImageOutput), and any
// $PUTMSG, $CMKRNL, or LIB$ routine left waiting for a routine it
// called, disables user-mode system service failure exceptions
// (cancelUserChangeMode), deletes P0 and the
// sections mapped there (DeleteP0, unless KeepP0 keeps them), resets the working-set limit to its default (resetWorkingSet),
// forgets the image's name (Process.ImageName), and forgets its heap (releaseHeap) and its RTL packages' data
// (ImageData), and clears the wake pending flag. These are the steps of
// VMS's rundown for user mode (VAX/VMS Internals and Data Structures,
// 21.3.1; docs/planning/PHASE-210 - DCL in supervisor mode.md sets the
// two lists side by side). The console calls it when an
// image started by RUN returns or exits (and does its own logical-name
// rundown alongside).
func (env *Environment) ImageRundown() {
	env.EndImageRundown()
	env.FinishImageRundown()
}

// EndImageRundown is ImageRundown but for its last step, the RTL
// packages' own rundown of the image's data (ImageData's
// ImageRundowner), which FinishImageRundown takes. A process's CLI shows
// a failed image's status between them, as VMS's DCL shows an image's
// status before the image is run down: a MOUNT that waited for an
// operator, stopped by STOP/QUEUE/ENTRY, wrote %JBC-F-JOBABORT, then
// its request's cancel, %MOUNT-I-OPRQSTCAN (testdata/mnt191's H02).
func (env *Environment) EndImageRundown() {
	// What an earlier image left, should no FinishImageRundown have
	// followed its EndImageRundown.
	env.FinishImageRundown()

	env.residentPages(env) // the working set's peak, before the image's pages go
	env.CloseFiles()
	env.deassignUserChannels()
	env.deallocateUserDevices()
	env.disassociateClusters()
	env.cancelTimers()
	env.dequeueUserLocks()
	env.flushUserASTs()
	env.cancelUserExitHandlers()
	env.cancelPutmsgCalls()
	env.closeImageOutput()
	env.cancelChangeModeCalls()
	env.cancelShimCalls()
	env.cancelConditions()
	env.cancelUserChangeMode()
	env.cancelPageLocks()
	if !env.KeepP0 {
		env.DeleteP0()
	}
	env.resetImagePrivileges()
	env.resetWorkingSet()
	env.qiowWaits = nil
	env.enqWaits = nil
	env.releaseHeap()
	env.endedImageData, env.imageData = env.imageData, nil
	env.imageMessagesEnded = true
	env.Process.ImageName = ""
	env.Process.imageFile = false

	// A wakeup that nothing took isn't the next image's (the book's
	// 21.3.1, step 23: rundown clears the wake pending flag).
	env.Process.WakePending = false
}

// FinishImageRundown runs down the data the RTL packages kept for the
// image EndImageRundown ended (ImageRundowner), once, and forgets the
// image's message sections. The sections outlive EndImageRundown so that
// a CLI's report of the image's final status has the image's own text
// for it, as VMS's DCL has: after the report, F$MESSAGE of the same
// value finds no message (testdata/msg214b's X01).
func (env *Environment) FinishImageRundown() {
	data := env.endedImageData
	env.endedImageData = nil

	if env.imageMessagesEnded {
		env.imageMessages, env.imageMessagesEnded = nil, false
		env.pointerFiles, env.pointerBytes = nil, 0
	}

	for _, v := range data {
		if r, ok := v.(ImageRundowner); ok {
			r.Rundown()
		}
	}
}

// The small process-control services (docs/planning/PHASE-26 - more system
// services.md subtask 30): $SETPRN, $SETPRI, $FORCEX, and $DELPRC. Each names
// its target process the usual way ([pidadr] ,[prcnam], processTarget). $DELPRC
// reaches any process (docs/planning/PHASE-45 - create and delete process.md,
// subtask 8), and so do $SETPRI and $FORCEX (subtask 9), with mayAffect's
// privilege rules; $SETPRN names only the caller.

// maxPriority is the highest scheduling priority: 0-15 are ordinary
// ("normal") priorities, 16-31 real-time ones.
const maxPriority = 31

// serviceSysSetprn is SYS$SETPRN:
//
//	SYS$SETPRN [prcnam]
//
// It gives the calling process the name prcnam (1-15 characters), which
// $GETJPI reports (JPI$_PRCNAM) and the services that take a prcnam
// argument match. With prcnam omitted the process has no name. SS$_IVLOGNAM
// for an empty or too-long name, SS$_ACCVIO if it can't be read, and
// SS$_DUPLNAM if another process in the caller's UIC group already has
// the name (names are unique within a group). Renaming a process to the
// name it has is no error.
func serviceSysSetprn(env *Environment, argv []uint32) (uint32, error) {
	prcnam := optArg(argv, 0)
	if prcnam == 0 {
		env.Process.Name = ""

		return ssNormal, nil
	}

	name, ok, err := strGet(env, prcnam, maxProcessNameLength)
	if err != nil {
		return ssAccVio, nil
	}

	if !ok {
		return ssIvLogNam, nil
	}

	return env.SetProcessName(name), nil
}

// SetProcessName gives the process the name name, $SETPRN's rule: 1 to 15
// characters (SS$_IVLOGNAM otherwise), not another process's in its UIC
// group (SS$_DUPLNAM). SET PROCESS/NAME is this, and so is $SETPRN with
// a name. It returns SS$_NORMAL or the refusal, the name unchanged.
func (env *Environment) SetProcessName(name string) uint32 {
	if name == "" || len(name) > maxProcessNameLength {
		return ssIvLogNam
	}

	if other, found := env.FindProcessName(env.Process.UICGroup(), name); found && other != env {
		return ssDuplNam
	}

	env.Process.Name = name

	return ssNormal
}

// serviceSysSetpri is SYS$SETPRI:
//
//	SYS$SETPRI [pidadr] ,[prcnam] ,pri [,prvpri]
//
// It sets the target process's base priority to pri (its low five bits,
// 0-31), storing the previous base priority at prvpri if that's given.
// The process holds ALTPRI, so it may raise its priority. Its current
// priority becomes the new base, in the scheduler too
// (sched.SetBasePriority), which then reschedules if that means another
// process should run: a process that lowers itself below a computable
// one gives it the CPU at the next instruction
// (docs/planning/PHASE-44 - scheduler.md, subtask 6). The book's Table 10-3
// lists a boost of 2 for "Set Priority"; govax doesn't apply it (unconfirmed).
// The target is picked by processTarget (SS$_NONEXPR, SS$_IVLOGNAM,
// SS$_ACCVIO); prvpri that can't be written is SS$_ACCVIO, with the priority
// unchanged.
func serviceSysSetpri(env *Environment, argv []uint32) (uint32, error) {
	target, st := env.processTarget(optArg(argv, 0), optArg(argv, 1), false)
	if st != 0 {
		return st, nil
	}

	if st := env.mayAffect(target); st != 0 {
		return st, nil
	}

	// The caller's privileges and authorized priority decide how high
	// the target's priority may be set; the target's own change.
	caller, p := env.Process, target.Process
	pri, prvpri := optArg(argv, 2)&maxPriority, optArg(argv, 3)

	// Without ALTPRI, no higher than the caller's authorized priority.
	if pri > caller.AuthorizedPriority && !env.holdsPrivilege(ruleSetpriAbove) {
		pri = caller.AuthorizedPriority
	}

	if prvpri != 0 {
		if err := env.mem.StoreLongword(env.cpu, prvpri, p.BasePriority); err != nil {
			return ssAccVio, nil
		}
	}

	p.BasePriority, p.Priority = pri, pri

	if err := env.sched.SetBasePriority(handle(target), int(pri)); err == nil {
		env.requestReschedule()
	}

	return ssNormal, nil
}

// exitEntryAddr is the SYS$EXIT P1-vector entry: a procedure whose XFC
// calls $EXIT with its argument list's first argument as the status.
var exitEntryAddr = p1VectorAddr("SYS$EXIT")

// serviceSysForcex is SYS$FORCEX:
//
//	SYS$FORCEX [pidadr] ,[prcnam] ,[code]
//
// It makes the target process call $EXIT with status code (0 if
// omitted), as VMS does: by queuing a user-mode AST whose routine is
// $EXIT itself — the SYS$EXIT vector entry — with code as its parameter,
// which is the first argument an AST routine gets, so $EXIT reads it as
// its status. The image then exits normally, exit handlers and all, as
// soon as a user-mode AST can be delivered: at once if the caller is in
// user mode with ASTs enabled, and not while user-mode ASTs are disabled
// or the CPU is in a more privileged mode. A forced exit already queued
// isn't queued again. The target is picked by processTarget.
func serviceSysForcex(env *Environment, argv []uint32) (uint32, error) {
	target, st := env.processTarget(optArg(argv, 0), optArg(argv, 1), false)
	if st != 0 {
		return st, nil
	}

	if st := env.mayAffect(target); st != 0 {
		return st, nil
	}

	env.ForceExit(target, optArg(argv, 2))

	return ssNormal, nil
}

// ForceExit makes target's image call $EXIT with status code, as $FORCEX
// does (without its privilege check): a user-mode AST whose routine is
// $EXIT, queued once, so the image exits, its user-mode exit handlers
// called, as soon as it can take a user-mode AST. DCL's STOP/IMAGE and
// STOP/EXIT=USER_MODE use it.
func (env *Environment) ForceExit(target *Environment, code uint32) {
	for _, a := range target.Process.ast.queue {
		if a.routine == exitEntryAddr && a.mode == uint32(registers.User) {
			return
		}
	}

	// A waiting target that can take the AST becomes computable at the
	// scheduler's next choice (waits.go).
	target.queueSystemAST(exitEntryAddr, code, uint32(registers.User))

	if target != env {
		env.requestReschedule()
	}
}

// serviceSysSetrwm is SYS$SETRWM (docs/planning/PHASE-26 - more system
// services.md subtask 37):
//
//	SYS$SETRWM [watflg]
//
// It sets the process's resource wait mode: watflg 0 (the default)
// enables it, so services wait for a resource they need (room in a full
// mailbox) to become available; 1 disables it, so they fail at once. It
// returns SS$_WASCLR if resource wait mode was enabled before, SS$_WASSET
// if it was disabled.
func serviceSysSetrwm(env *Environment, argv []uint32) (uint32, error) {
	status := uint32(ssWasClr)
	if env.Process.ResourceWaitDisabled {
		status = ssWasSet
	}

	env.Process.ResourceWaitDisabled = optArg(argv, 0)&1 != 0

	return status, nil
}

// serviceSysSetswm is SYS$SETSWM (docs/planning/PHASE-94 - privileges.md,
// Decision 7):
//
//	SYS$SETSWM [swpflg]
//
// It sets the process's swap mode: swpflg 0 (the default) enables it, so
// the process may be swapped out of the balance set, and 1 disables it.
// It needs PSWAPM, from every mode (SS$_NOPRIV; VMS 7.1 refused a
// kernel-mode caller too, testdata/priv94's case 270), and returns
// SS$_WASCLR if swapping was enabled before, SS$_WASSET if it was
// disabled. govax never swaps, so it only records the mode.
func serviceSysSetswm(env *Environment, argv []uint32) (uint32, error) {
	if st := env.requirePrivilege(ruleSetswm); st != 0 {
		return st, nil
	}

	status := uint32(ssWasClr)
	if env.Process.SwappingDisabled {
		status = ssWasSet
	}

	env.Process.SwappingDisabled = optArg(argv, 0)&1 != 0

	return status, nil
}

// serviceSysDelprc is SYS$DELPRC:
//
//	SYS$DELPRC [pidadr] ,[prcnam]
//
// It deletes the target process, picked by processTarget (SS$_NONEXPR,
// SS$_IVLOGNAM, SS$_ACCVIO). Deleting another process needs GROUP or
// WORLD unless it has the caller's UIC (mayAffect: SS$_NOPRIV). Unlike
// $FORCEX, no exit handlers run.
//
// With the caller as the target, the call doesn't return: the exit
// handlers are all forgotten, and the image ends (ErrExit, as $EXIT ends
// it) with status SS$_NORMAL. The process is then deleted (delete.go),
// whether it was created to run that image or runs a command
// interpreter, which doesn't get the process back (ExitDeletesProcess):
// a user's session ends when an image of it deletes its process, as on
// VMS. Process 1 isn't deleted: the console carries on with the same
// process, as after any image.
//
// Another process is marked for deletion (markForDeletion), and the
// service returns at once: the deletion happens in the target's own
// context, when the scheduler next gives it the CPU, and its
// subprocesses are deleted before it (VAX/VMS Internals and Data
// Structures, chapter 22). Marking a process already marked succeeds
// and does nothing more.
//
// Process 1, deleted by another process, isn't deleted either: its exit
// handlers are forgotten and its image is made to exit with SS$_NORMAL,
// as $FORCEX would make it (a user-mode AST calling $EXIT), so the
// console's run ends. Its subprocesses live on, as after any image of
// process 1's. That is govax's choice: on VMS the console's process
// would log out.
func serviceSysDelprc(env *Environment, argv []uint32) (uint32, error) {
	target, st := env.processTarget(optArg(argv, 0), optArg(argv, 1), false)
	if st != 0 {
		return st, nil
	}

	if st := env.mayAffect(target); st != 0 {
		return st, nil
	}

	if target == env {
		p := env.Process
		p.exitHandlers = [4][]uint32{}
		p.ExitStatus = ssNormal

		// The process ends, not only its image: a command interpreter
		// isn't given it back (ExitDeletesProcess).
		p.exitDeletes = !env.isProcessOne()

		return ssNormal, ErrExit
	}

	if target.isProcessOne() {
		target.forceDeletedExit()

		return ssNormal, nil
	}

	env.markForDeletion(target)

	return ssNormal, nil
}

// isProcessOne reports whether env is process 1, the console's: the
// process in the table's first slot.
func (env *Environment) isProcessOne() bool {
	return env.Process.PID&pidIndexMask == 1
}

// forceDeletedExit is another process's $DELPRC of process 1 (see
// serviceSysDelprc): its exit handlers are forgotten, and a $FORCEX-style
// user-mode AST to $EXIT, with SS$_NORMAL, is queued (once).
func (env *Environment) forceDeletedExit() {
	p := env.Process
	p.exitHandlers = [4][]uint32{}

	for _, a := range p.ast.queue {
		if a.routine == exitEntryAddr && a.mode == uint32(registers.User) {
			return
		}
	}

	// A waiting process 1 that can take the AST becomes computable at
	// the scheduler's next choice (waits.go).
	env.queueSystemAST(exitEntryAddr, ssNormal, uint32(registers.User))
	env.requestReschedule()
}

func registerProcessServices(t *ServiceTable) {
	t.Register("SYS$ADJSTK", serviceSysAdjstk)
	t.Register("SYS$ADJWSL", serviceSysAdjwsl)
	t.Register("SYS$SETPRN", serviceSysSetprn)
	t.Register("SYS$SETPRI", serviceSysSetpri)
	t.Register("SYS$FORCEX", serviceSysForcex)
	t.Register("SYS$DELPRC", serviceSysDelprc)
	t.Register("SYS$SETRWM", serviceSysSetrwm)
	t.Register("SYS$SETSWM", serviceSysSetswm)
	t.Register("SYS$CREPRC", serviceSysCreprc)
}
